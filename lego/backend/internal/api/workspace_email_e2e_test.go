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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w39/m6 against real Postgres and OpenFGA: an Admin of a Hobby workspace sets
// its email over GraphQL, and GET /v1/owners, its ?email= filter, GET
// /v1/owners/{id} and GraphQL answer it. The billing email stays the owner's.
func TestWorkspaceEmailOnEverySurfaceE2E(t *testing.T) {
	dbURI, fgaURL := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)
	run := uniqueRunSuffix()
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)
	admin, developer := "admin-"+run, "developer-"+run
	ws, err := st.CreateWorkspace(ctx, "wsemail-"+run, store.PlanHobby, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
	if err := st.AddMember(ctx, developer, ws.ID, "developer"); err != nil {
		t.Fatal(err)
	}
	for subject, role := range map[string]string{admin: "admin", developer: "developer"} {
		if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+subject, role); err != nil {
			t.Fatal(err)
		}
	}
	resolver := tenancy.NewTenantService(st, roles)
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: checker, Workspace: resolver, KeyGrants: resolver}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st, MembersGranter: roles, MembersRevoker: roles,
		Identities: metadataIdentities{}, // <subject>@example.com
	})
	if srv.schema, err = srv.newSchema(); err != nil {
		t.Fatal(err)
	}
	mux := srv.restHandler()
	session := func(subject string) core.Identity { return core.Identity{Subject: subject, Method: core.MethodSession} }
	rest := func(path string, out any) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(core.WithIdentity(ctx, session(developer))))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	// expect reads the email on every surface, as a member who cannot set it.
	expect := func(email string) {
		t.Helper()
		var one struct{ Email string }
		if rest("/v1/owners/"+ws.ID, &one); one.Email != email {
			t.Errorf("GET /v1/owners/{id} email = %q, want %q", one.Email, email)
		}
		var list []struct{ Owner struct{ ID, Email string } }
		if rest("/v1/owners?email="+url.QueryEscape(email), &list); len(list) != 1 || list[0].Owner.ID != ws.ID || list[0].Owner.Email != email {
			t.Errorf("GET /v1/owners?email=%s = %+v", email, list)
		}
		want := fmt.Sprint(map[string]any{"email": email})
		out := graphqlDo(t, srv, session(developer), fmt.Sprintf(`{ workspace(id: %q) { email } workspaces { email } }`, ws.ID))
		data, _ := out["data"].(map[string]any)
		if fmt.Sprint(data["workspace"]) != want || fmt.Sprint(data["workspaces"]) != "["+want+"]" {
			t.Errorf("GraphQL = %v, want %s twice", out, want)
		}
		out = graphqlDo(t, srv, session(admin), fmt.Sprintf(`{ workspaceBillingEmail(workspaceId: %q) { email } }`, ws.ID))
		if got := fmt.Sprint(out["data"]); got != fmt.Sprintf("map[workspaceBillingEmail:map[email:%s@example.com]]", admin) {
			t.Errorf("billing email = %s, want the owner's", got)
		}
	}
	set := func(subject, email string) map[string]any {
		return graphqlDo(t, srv, session(subject), fmt.Sprintf(`mutation { setWorkspaceEmail(id: %q, email: %q) { email } }`, ws.ID, email))
	}

	expect(admin + "@example.com")
	if out := set(developer, "team@example.com"); graphqlCode(out) != "FORBIDDEN" {
		t.Fatalf("a developer sets it: %v", out)
	}
	if out := set(admin, "team@localhost"); out["errors"] == nil {
		t.Fatal("an invalid address was accepted")
	}
	for _, email := range []string{"team-" + run + "@example.com", admin + "@example.com"} {
		if out := set(admin, email); out["errors"] != nil {
			t.Fatal(out)
		}
		expect(email)
	}
}
