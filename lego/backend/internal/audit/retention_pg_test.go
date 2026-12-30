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
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w6/498: a log keeps its rows for a year, past the 90 days the sweep keeps the
// rest. Past them a row stays in its log without its client address and user
// agent, and a row no log lists is deleted. A deleted account is anonymized in
// every row kept.
func TestPGAuditLogKeepsItsRowsPastNinetyDays(t *testing.T) {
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
	now := time.Now().UTC().Truncate(time.Second)
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}, Plans: st, Clock: func() time.Time { return now }}, Store: st}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	callerCtx := core.WithIdentity(ctx, core.Identity{Subject: "admin-1", Method: "session"})
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }

	workspace := func(name string) string {
		t.Helper()
		ws, err := st.CreateTenant(ctx, name, store.PlanPro)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, ws.ID) })
		return ws.ID
	}
	live, deleted := workspace("ws-audit-retention-live"), workspace("ws-audit-retention-deleted")
	org := ids.New(ids.Organization)
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name, primary_workspace_id, audit_visible_from) VALUES ($1, 'audit retention', $2, $3)`, org, live, ago(400)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org) })
	if err := st.DeleteTenant(ctx, deleted); err != nil {
		t.Fatal(err)
	}

	const person = "identity-audit-retention"
	session := ids.New(ids.AgentSession)
	var recorded []string
	for _, row := range []struct {
		name, resource string
		days           int
	}{
		{"live-366", core.WorkspaceObject(live), 366},
		{"live-364", core.WorkspaceObject(live), 364},
		{"live-100", core.WorkspaceObject(live), 100},
		{"live-89", core.WorkspaceObject(live), 89},
		{"org-100", core.OrganizationObject(org), 100},
		{"default-100", core.WorkspaceObject(core.DefaultTenant), 100},
		{"deleted-100", core.WorkspaceObject(deleted), 100},
		{"deleted-89", core.WorkspaceObject(deleted), 89},
		{"session-100", core.AgentSessionObject(session), 100},
		{"session-89", core.AgentSessionObject(session), 89},
	} {
		id := "aud-498-" + row.name
		recorded = append(recorded, id)
		if err := st.Record(ctx, core.AuditEvent{ID: id, Verb: "apps.Create", Resource: row.resource, Outcome: core.AuditAllowed, At: ago(row.days),
			Caller: person, CallerMethod: "session", SourceIP: "203.0.113.7", UserAgent: "curl/8.7.1"}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM audit_events WHERE id = ANY($1)`, recorded) })
	var sessions []string
	for _, days := range []int{100, 89} {
		id := ids.New(ids.SSHSession)
		sessions = append(sessions, id)
		if err := st.StartSSHSession(ctx, store.SSHSessionAudit{ID: id, Subject: person, WorkspaceID: live, ServiceID: ids.New(ids.Service),
			InstanceID: "srv-retention", RemoteAddress: "203.0.113.7:22", StartedAt: ago(days)}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM ssh_sessions WHERE id = ANY($1)`, sessions) })

	svc.purge(ctx)

	stored := func(query string, args ...any) []string {
		t.Helper()
		rows, err := pool.Query(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			out = append(out, id)
		}
		return out
	}
	want := []string{"aud-498-default-100", "aud-498-deleted-89", "aud-498-live-100", "aud-498-live-364", "aud-498-live-89", "aud-498-org-100", "aud-498-session-89"}
	if got := stored(`SELECT id FROM audit_events WHERE id = ANY($1) ORDER BY id COLLATE "C"`, recorded); !slices.Equal(got, want) {
		t.Errorf("after the sweep the rows are %v, want %v", got, want)
	}
	if got := stored(`SELECT id FROM ssh_sessions WHERE id = ANY($1)`, sessions); !slices.Equal(got, sessions[1:]) {
		t.Errorf("after the sweep the SSH sessions are %v, want the one of 89 days, %v", got, sessions[1:])
	}

	// Each list as [row, caller, source_ip, user_agent].
	type listed struct{ id, caller, ip, agent string }
	rest := func(query string) (rows []listed, refusal string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/owners/"+live+"/audit-logs?"+query, nil).WithContext(callerCtx))
		if rec.Code != http.StatusOK {
			return nil, rec.Body.String()
		}
		var page []struct {
			AuditLog struct {
				ID       string              `json:"id"`
				Actor    struct{ ID string } `json:"actor"`
				Metadata map[string]string   `json:"metadata"`
			} `json:"auditLog"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, row := range page {
			for _, key := range []string{"source_ip", "user_agent"} {
				if value, sent := row.AuditLog.Metadata[key]; sent && value == "" {
					t.Errorf("GET ?%s: %s has an empty metadata.%s, want it left out", query, row.AuditLog.ID, key)
				}
			}
			rows = append(rows, listed{strings.TrimPrefix(row.AuditLog.ID, "aud-498-"), row.AuditLog.Actor.ID, row.AuditLog.Metadata["source_ip"], row.AuditLog.Metadata["user_agent"]})
		}
		return rows, ""
	}
	gql := func() (rows []listed) {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: callerCtx,
			RequestString: `{ auditLogs(ownerId:"` + live + `") { id actor sourceIp userAgent } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL: %v", res.Errors)
		}
		for _, item := range res.Data.(map[string]any)["auditLogs"].([]any) {
			row := item.(map[string]any)
			text := func(field string) string {
				value, _ := row[field].(string)
				return value
			}
			rows = append(rows, listed{strings.TrimPrefix(text("id"), "aud-498-"), text("actor"), text("sourceIp"), text("userAgent")})
		}
		return rows
	}
	window := func(from, to int, more string) string {
		return url.Values{"startTime": {ago(from).Format(time.RFC3339)}, "endTime": {ago(to).Format(time.RFC3339)}}.Encode() + more
	}
	check := func(when, caller string) {
		t.Helper()
		year := listed{id: "live-364", caller: caller}
		old := listed{id: "live-100", caller: caller}
		recent := listed{"live-89", caller, "203.0.113.7", "curl/8.7.1"}
		for _, tc := range []struct {
			query string
			want  []listed
		}{
			{window(110, 88, ""), []listed{recent, old}},
			{window(365, 300, ""), []listed{year}},
			// The dashboard's CSV export asks for bex's events too.
			{window(110, 88, "&includeBexEvents=true&limit=1000"), []listed{recent, old}},
			{window(365, 300, "&includeBexEvents=true&limit=1000"), []listed{year}},
		} {
			if got, refusal := rest(tc.query); refusal != "" || !slices.Equal(got, tc.want) {
				t.Errorf("%s: GET ?%s = %v %s, want %v", when, tc.query, got, refusal, tc.want)
			}
		}
		if got := gql(); !slices.Equal(got, []listed{recent, old, year}) {
			t.Errorf("%s: GraphQL lists %v, want %v", when, got, []listed{recent, old, year})
		}
	}
	check("after the sweep", person)
	begins := fmt.Sprintf("(earliest available: %s)", ago(364).Format(time.DateOnly))
	if rows, refusal := rest(window(400, 370, "")); !strings.Contains(refusal, begins) {
		t.Errorf("a window before the log = %v %s, want a refusal naming %s", rows, refusal, begins)
	}

	marker := "deleted:" + ids.New(ids.Owner)
	if err := st.CleanupAccountSubject(ctx, person, marker); err != nil {
		t.Fatal(err)
	}
	check("after the account's deletion", marker)
}
