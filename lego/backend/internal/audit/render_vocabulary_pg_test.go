/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w22/m903: REST's audit-log list answers only Render's events by default,
// and filters them in the store's query, so a page asked for two rows holds
// two while more exist and its cursor walks the log in both directions with
// no gap and no repeat, over a log where bex's own rows sit between Render's
// and share their timestamps. A row of an event Render documents but its
// enum lacks (UpdateAutoDeployEvent) is left out of the default with them
// (w22/060). includeBexEvents=true and GraphQL read every row in the same
// order.
func TestPGRESTPagesRendersEventsWithoutGapsOrRepeats(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	base := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	// An hour on, so REST's default window holds every row (w6/451).
	clock := func() time.Time { return base.Add(time.Hour) }
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}, Clock: clock}, Store: st}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	callerCtx := core.WithIdentity(ctx, core.Identity{Subject: "admin-1", Method: "session"})

	ws := ids.New(ids.Workspace)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, ws) })
	// Render's and bex's verbs interleaved, two and three to a timestamp, so
	// the keyset's id tie-break is crossed by a page boundary.
	verbs := []string{
		"apps.Create", "members.ResendInvite", "sandbox.CreateGroupCredential",
		"objectstorage.PutObject", "members.RevokeInvite", "projects.Create",
		"sandbox.UpdateGroupCredential", core.AuditVerbSetAutoDeploy, "objectstorage.GetObject",
		"sandbox.RestoreGroupCredential", "members.ResendInvite",
	}
	var all, render []string // oldest first
	for i, verb := range verbs {
		id := fmt.Sprintf("aud-m903-%s-%02d", ws, i)
		at := base.Add(time.Duration(i/2) * time.Second)
		if err := st.Record(ctx, core.AuditEvent{ID: id, Verb: verb, Resource: core.WorkspaceObject(ws), Outcome: core.AuditAllowed, At: at}); err != nil {
			t.Fatal(err)
		}
		all = append(all, id)
		if slices.Contains(renderEventVerbs, verb) {
			render = append(render, id)
		}
	}
	if len(render) == 0 || len(render) == len(all) {
		t.Fatalf("fixture holds %d of %d Render rows, want a mix", len(render), len(all))
	}

	page := func(query string) []auditLogWithCursor {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/owners/"+ws+"/audit-logs?limit=2&"+query, nil)
		mux.ServeHTTP(rec, req.WithContext(callerCtx))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST ?%s: %d %s", query, rec.Code, rec.Body)
		}
		var rows []auditLogWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	walk := func(query string) (got []string) {
		t.Helper()
		cursor := ""
		for range len(all) + 1 {
			rows := page(query + "&cursor=" + cursor)
			for _, row := range rows {
				got = append(got, row.AuditLog.ID)
			}
			if len(rows) < 2 {
				return got
			}
			cursor = rows[len(rows)-1].Cursor
		}
		t.Fatalf("?%s never ended", query)
		return nil
	}
	newestFirst := func(ids []string) []string {
		out := slices.Clone(ids)
		slices.Reverse(out)
		return out
	}

	if got := walk("direction=forward"); !slices.Equal(got, render) {
		t.Errorf("forward pages = %v, want Render's rows %v once each", got, render)
	}
	if got := walk("direction=backward"); !slices.Equal(got, newestFirst(render)) {
		t.Errorf("backward pages = %v, want %v once each", got, newestFirst(render))
	}
	if got := walk("direction=forward&includeBexEvents=true"); !slices.Equal(got, all) {
		t.Errorf("includeBexEvents=true pages = %v, want every row %v", got, all)
	}
	if got := walk("direction=backward&includeBexEvents=true"); !slices.Equal(got, newestFirst(all)) {
		t.Errorf("includeBexEvents=true backward pages = %v, want %v", got, newestFirst(all))
	}

	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: fmt.Sprintf(`{ auditLogs(ownerId: %q, direction: "forward") { id } }`, ws),
		Context:       callerCtx,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	var gqlIDs []string
	for _, row := range res.Data.(map[string]any)["auditLogs"].([]any) {
		gqlIDs = append(gqlIDs, row.(map[string]any)["id"].(string))
	}
	if !slices.Equal(gqlIDs, all) {
		t.Errorf("GraphQL ids = %v, want every row %v", gqlIDs, all)
	}
}
