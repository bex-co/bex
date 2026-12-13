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

package registrycreds

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// authz_order_test.go pins the authorize-before-judging contract for the
// registry-credential adapters: REST, GraphQL and MCP judged the registry
// enum, the host and expiresAt (400s naming the bad argument) before their
// verbs authorized, so a caller the verb would refuse — a viewer on a
// create/update/preview, a nonmember on a list — read the 400 instead of
// the authz refusal. An authorized caller still reads today's 400s
// unchanged. The heads are deferred-audit heads (projects' pattern): a
// denial writes its one row at once, an allowed head stays silent and the
// verb records the row.
func authzOrderService(t *testing.T) (*Service, string, context.Context, context.Context) {
	t.Helper()
	svc, _, _ := newTestService()
	svc.Workspace = credentialWorkspaces{}
	svc.Authz = credentialRoles{}
	admin := core.WithIdentity(context.Background(), core.Identity{Subject: "admin", Method: "session"})
	row, err := svc.Create(admin, CreateRequest{OwnerID: "tea-a", Host: "ghcr.io", Username: "registry-user", Secret: "fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	reader := core.WithIdentity(context.Background(), core.Identity{Subject: "reader", Method: "session"})
	return svc, row.ID, admin, reader
}

func TestRegistryCredAdaptersAuthorizeBeforeJudgingArguments(t *testing.T) {
	svc, id, admin, reader := authzOrderService(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	mustRefuse := func(cell string, rec *httptest.ResponseRecorder, judge string) {
		t.Helper()
		if rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), judge) {
			t.Errorf("%s: denied caller read the argument's 400 (%d %s), want the authz refusal", cell, rec.Code, rec.Body.String())
		}
		if rec.Code < 400 {
			t.Errorf("%s: denied caller = %d, want a refusal", cell, rec.Code)
		}
	}
	mustJudge := func(cell string, rec *httptest.ResponseRecorder, judge string) {
		t.Helper()
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), judge) {
			t.Errorf("%s: authorized caller = %d %s, want the %q 400 unchanged", cell, rec.Code, rec.Body.String(), judge)
		}
	}

	// REST create: bad registry enum, then bad expiresAt.
	createBody := `{"registry":"NOPE","host":"ghcr.io","username":"u","authToken":"t"}`
	mustRefuse("REST create registry", rest(reader, http.MethodPost, "/v1/registrycredentials", createBody), "must be one of")
	mustJudge("REST create registry", rest(admin, http.MethodPost, "/v1/registrycredentials", createBody), "must be one of")
	expiryBody := `{"registry":"GITHUB","host":"ghcr.io","username":"u","authToken":"t","expiresAt":"bogus"}`
	mustRefuse("REST create expiresAt", rest(reader, http.MethodPost, "/v1/registrycredentials", expiryBody), "expiresAt")
	mustJudge("REST create expiresAt", rest(admin, http.MethodPost, "/v1/registrycredentials", expiryBody), "expiresAt")

	// REST patch: bad registry enum, then bad expiresAt.
	mustRefuse("REST patch registry", rest(reader, http.MethodPatch, "/v1/registrycredentials/"+id, `{"registry":"NOPE"}`), "must be one of")
	mustJudge("REST patch registry", rest(admin, http.MethodPatch, "/v1/registrycredentials/"+id, `{"registry":"NOPE"}`), "must be one of")
	mustRefuse("REST patch expiresAt", rest(reader, http.MethodPatch, "/v1/registrycredentials/"+id, `{"expiresAt":"bogus"}`), "expiresAt")
	mustJudge("REST patch expiresAt", rest(admin, http.MethodPatch, "/v1/registrycredentials/"+id, `{"expiresAt":"bogus"}`), "expiresAt")

	// REST list: a nonmember naming a bad type filter — whether as the sole
	// ownerId or alongside an allowed one.
	mustRefuse("REST list type", rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId=tea-foreign&type=NOPE", ""), "must be one of")
	mustRefuse("REST list second ownerId type", rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId=tea-a&ownerId=tea-foreign&type=NOPE", ""), "must be one of")
	mustJudge("REST list type", rest(admin, http.MethodGet, "/v1/registrycredentials?type=NOPE", ""), "must be one of")

	schema := testSchema(svc)
	gql := func(ctx context.Context, query string) string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		raw, _ := json.Marshal(res)
		return string(raw)
	}
	gqlRefuse := func(cell string, ctx context.Context, query, judge string) {
		t.Helper()
		body := gql(ctx, query)
		if strings.Contains(body, judge) {
			t.Errorf("%s: denied caller read the argument's 400 (%s), want the authz refusal", cell, body)
		}
	}
	gqlJudge := func(cell string, ctx context.Context, query, judge string) {
		t.Helper()
		if body := gql(ctx, query); !strings.Contains(body, judge) {
			t.Errorf("%s: authorized caller = %s, want the %q refusal unchanged", cell, body, judge)
		}
	}

	createGQL := `mutation { createRegistryCredential(registry: "NOPE", host: "ghcr.io", username: "u", authToken: "t") { id } }`
	gqlRefuse("GraphQL create registry", reader, createGQL, "must be one of")
	gqlJudge("GraphQL create registry", admin, createGQL, "must be one of")

	updateGQL := `mutation { updateRegistryCredential(id: "` + id + `", expiresAt: "bogus") { id } }`
	gqlRefuse("GraphQL update expiresAt", reader, updateGQL, "expiresAt")
	gqlJudge("GraphQL update expiresAt", admin, updateGQL, "expiresAt")

	previewGQL := `{ validateRegistryCredentialUpdate(id: "` + id + `", replaceWithNew: {registryType: "NOPE", host: "ghcr.io", username: "u", authToken: "t"}) { valid } }`
	gqlRefuse("GraphQL preview registry", reader, previewGQL, "must be one of")
	gqlJudge("GraphQL preview registry", admin, previewGQL, "must be one of")

	mcpCall := func(ctx context.Context, tool string, args map[string]any) string {
		t.Helper()
		ctx = core.WithWorkspace(ctx, "tea-a")
		server := mcp.NewServer(&mcp.Implementation{Name: "registry-authz-order", Version: "0"}, nil)
		svc.RegisterMCP(server)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(result)
		return string(raw)
	}
	mcpCreate := map[string]any{"registry": "NOPE", "host": "ghcr.io", "username": "u", "authToken": "t"}
	if body := mcpCall(reader, "create_registry_credential", mcpCreate); strings.Contains(body, "must be one of") {
		t.Errorf("MCP create registry: denied caller read the argument's 400 (%s), want the authz refusal", body)
	}
	if body := mcpCall(admin, "create_registry_credential", mcpCreate); !strings.Contains(body, "must be one of") {
		t.Errorf("MCP create registry: authorized caller = %s, want the registry 400 unchanged", body)
	}
	mcpUpdate := map[string]any{"id": id, "expiresAt": "bogus"}
	if body := mcpCall(reader, "update_registry_credential", mcpUpdate); strings.Contains(body, "expiresAt") {
		t.Errorf("MCP update expiresAt: denied caller read the argument's 400 (%s), want the authz refusal", body)
	}
	if body := mcpCall(admin, "update_registry_credential", mcpUpdate); !strings.Contains(body, "expiresAt") {
		t.Errorf("MCP update expiresAt: authorized caller = %s, want the expiresAt 400 unchanged", body)
	}
}

type workspaceOnlyAuthz struct{ allowed string }

func (a workspaceOnlyAuthz) Check(_ context.Context, _, _, object string) (bool, error) {
	return object == core.WorkspaceObject(a.allowed), nil
}

// TestRESTListUnfilteredSpansReadableMemberWorkspaces pins ListForCaller's
// multi-workspace contract: an unfiltered GET /v1/registrycredentials skips a
// member workspace the caller cannot read (even their default one) instead of
// failing the whole list in authorizeList.
func TestRESTListUnfilteredSpansReadableMemberWorkspaces(t *testing.T) {
	svc, _, _ := newTestService()
	svc.Workspace = credentialWorkspaces{}
	svc.Authz = credentialRoles{}
	admin := core.WithIdentity(context.Background(), core.Identity{Subject: "admin", Method: "session"})
	rowB, err := svc.Create(admin, CreateRequest{OwnerID: "tea-b", Host: "ghcr.io", Username: "registry-user", Secret: "fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	svc.MemberWorkspaceIDs = func(context.Context, core.Identity) ([]string, error) {
		return []string{"tea-a", "tea-b"}, nil
	}
	// Default workspace tea-a is denied, while member workspace tea-b is readable.
	svc.Authz = workspaceOnlyAuthz{allowed: "tea-b"}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/registrycredentials", nil).WithContext(admin))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), rowB.ID) {
		t.Fatalf("unfiltered list = %d %s, want 200 containing %s", rec.Code, rec.Body.String(), rowB.ID)
	}
}
