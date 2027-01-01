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
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w3-routine/379: an invite's row names the invited person by email. Once they
// delete their account it names them by their usr- id on REST and GraphQL, from
// the moment the deletion is accepted, and never by the marker stored over the
// email.
func TestPGInviteRowNamesADeletedPersonByTheirUsrID(t *testing.T) {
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
	ws, err := st.CreateTenant(ctx, "ws-audit-deleted-target", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(ctx, ws.ID) })

	const person, email = "identity-audit-deleted-target", "deleted-target@example.test"
	invite := ids.New(ids.Invite)
	if err := st.Record(ctx, core.AuditEvent{ID: "aud-379-invite", Verb: core.AuditVerbMemberInvited, Resource: core.WorkspaceObject(ws.ID),
		Target: core.InviteTarget(invite), TargetName: email, Outcome: core.AuditAllowed, At: time.Now().UTC().Add(-time.Hour),
		Caller: "identity-audit-inviter", CallerMethod: core.MethodSession}); err != nil {
		t.Fatal(err)
	}

	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}, Plans: st}, Store: st, UserIDs: st}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	callerCtx := core.WithIdentity(ctx, core.Identity{Subject: "admin-1", Method: core.MethodSession})
	check := func(when, want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/owners/"+ws.ID+"/audit-logs?includeBexEvents=true", nil).WithContext(callerCtx))
		var page []struct {
			AuditLog struct{ Metadata map[string]string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page) != 1 {
			t.Fatalf("%s: REST = %d %s, want one row", when, rec.Code, rec.Body)
		}
		if got := page[0].AuditLog.Metadata["targetName"]; got != want {
			t.Errorf("%s: REST metadata.targetName = %q, want %q", when, got, want)
		}
		coretest.AssertNoIdentityLeak(t, when+": REST", json.RawMessage(rec.Body.Bytes()))

		res := graphql.Do(graphql.Params{Schema: schema, Context: callerCtx, RequestString: `{ auditLogs(ownerId:"` + ws.ID + `") { targetName resource } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: GraphQL: %v", when, res.Errors)
		}
		rows := res.Data.(map[string]any)["auditLogs"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["targetName"] != want {
			t.Errorf("%s: GraphQL = %v, want one row with targetName %q", when, rows, want)
		}
		coretest.AssertNoIdentityLeak(t, when+": GraphQL", res.Data)
	}

	check("before", email)
	deletion, err := st.BeginAccountDeletion(ctx, person, email, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM account_deletions WHERE subject = $1`, person) })
	own, err := st.OwnerIDForSubject(ctx, person)
	if err != nil {
		t.Fatal(err)
	}
	check("while the deletion is pending", ids.UserPublicID(own))
	if err := st.CleanupAccountSubject(ctx, person, deletion.DeletedMarker); err != nil {
		t.Fatal(err)
	}
	check("after the deletion", ids.UserPublicID(own))
}
