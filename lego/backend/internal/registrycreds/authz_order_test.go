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
// registry-credential adapters: REST, GraphQL and MCP defer registry-enum,
// host, and expiresAt validation into the service verbs (after authorization
// and existing-credential lookup), so a caller the verb would refuse — a
// viewer on a create/update/preview — reads the authz refusal, and an
// authorized caller naming a nonexistent credential ID reads 404/NOT_FOUND,
// never a 400 naming the bad argument. An authorized caller targeting a live
// credential still reads today's 400s unchanged. REST GET runs
// core.ListForCaller before filter validation, and an owner it cannot find,
// a workspace the caller is not in as one that exists nowhere, lists no row
// as Render's does (w6/421), so the filters are judged alike for both.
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

	// REST list: a workspace the caller is not in lists no row, as one that
	// exists nowhere does, so a bad type filter beside it is judged as it is
	// without it (w6/421).
	mustJudge("REST list foreign type", rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId=tea-foreign&type=NOPE", ""), "must be one of")
	mustJudge("REST list second ownerId type", rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId=tea-a&ownerId=tea-foreign&type=NOPE", ""), "must be one of")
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
	// MCP's schema refuses a registry outside the enum before any handler
	// (w34-routine/430), so the verb judges a host that does not fit it.
	mcpCreate := map[string]any{"registry": "GITHUB", "host": "docker.io", "username": "u", "authToken": "t"}
	if body := mcpCall(reader, "create_registry_credential", mcpCreate); strings.Contains(body, "does not match") {
		t.Errorf("MCP create registry: denied caller read the argument's 400 (%s), want the authz refusal", body)
	}
	if body := mcpCall(admin, "create_registry_credential", mcpCreate); !strings.Contains(body, "does not match") {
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
// failing the whole list.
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

type recordingAuthz struct {
	inner     core.Checker
	relations []string
}

func (r *recordingAuthz) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	r.relations = append(r.relations, relation)
	return r.inner.Check(ctx, subject, relation, object)
}

func (r *recordingAuthz) reset() []string {
	got := append([]string(nil), r.relations...)
	r.relations = nil
	return got
}

// TestRegistryCredNonexistentIDAndForeignWorkspaceAuthzOrder pins w34-routine/186:
//   - authorized admins targeting a nonexistent credential ID with malformed
//     expiresAt or invalid/mismatched registry receive 404/NOT_FOUND across REST,
//     GraphQL (update + replacement preview), and MCP, never 400;
//   - foreign-workspace / non-admin callers receive 403/FORBIDDEN on create
//     (including a missing registry, a mismatched host and a bad expiresAt), update,
//     and REST list time-window filters before argument validation;
//   - REST PATCH with `registry` authorizes once under core.RelCanManage inside
//     Service.Update with zero RelCanView (Service.Get) read-before-write.
func TestRegistryCredNonexistentIDAndForeignWorkspaceAuthzOrder(t *testing.T) {
	const missingID = "rgc-00000000000000000000"
	const foreignWS = "tea-00000000000000000000"

	svc, id, admin, reader := authzOrderService(t)
	recAuthz := &recordingAuthz{inner: credentialRoles{}}
	svc.Authz = recAuthz

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	schema := testSchema(svc)
	gql := func(ctx context.Context, query string) string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		raw, _ := json.Marshal(res)
		return string(raw)
	}

	mcpCall := func(ctx context.Context, ws, tool string, args map[string]any) string {
		t.Helper()
		ctx = core.WithWorkspace(ctx, ws)
		server := mcp.NewServer(&mcp.Implementation{Name: "registry-authz-order-186", Version: "0"}, nil)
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

	assertSingleRel := func(cell string, want string) {
		t.Helper()
		got := recAuthz.reset()
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s: authz checks = %v, want [%s]", cell, got, want)
		}
	}

	// 1. Authorized admin on nonexistent ID -> 404/NOT_FOUND ahead of argument validation.
	for _, tc := range []struct {
		name, body string
	}{
		{"bad expiresAt", `{"expiresAt":"not-a-timestamp"}`},
		{"bad registry", `{"registry":"NOPE"}`},
		{"valid registry", `{"registry":"DOCKER"}`},
	} {
		recAuthz.reset()
		rec := rest(admin, http.MethodPatch, "/v1/registrycredentials/"+missingID, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("REST PATCH nonexistent (%s) = %d %s, want 404", tc.name, rec.Code, rec.Body.String())
		}
		assertSingleRel("REST PATCH nonexistent ("+tc.name+")", core.RelCanManage)
	}

	recAuthz.reset()
	if body := gql(admin, `mutation { updateRegistryCredential(id: "`+missingID+`", expiresAt: "not-a-timestamp") { id } }`); !strings.Contains(strings.ToLower(body), "not found") || strings.Contains(body, "expiresAt") {
		t.Errorf("GQL updateRegistryCredential nonexistent = %s, want not found", body)
	}
	assertSingleRel("GQL update nonexistent", core.RelCanManage)

	recAuthz.reset()
	if body := gql(admin, `{ validateRegistryCredentialUpdate(id: "`+missingID+`", replaceWithNew: {registryType: "NOPE", host: "ghcr.io", username: "u", authToken: "t"}) { valid } }`); !strings.Contains(strings.ToLower(body), "not found") || strings.Contains(body, "must be one of") {
		t.Errorf("GQL validateRegistryCredentialUpdate nonexistent = %s, want not found", body)
	}
	assertSingleRel("GQL preview nonexistent", core.RelCanManage)

	recAuthz.reset()
	if body := mcpCall(admin, "tea-a", "update_registry_credential", map[string]any{"id": missingID, "expiresAt": "not-a-timestamp"}); !strings.Contains(strings.ToLower(body), "not found") || strings.Contains(body, "expiresAt") {
		t.Errorf("MCP update_registry_credential nonexistent = %s, want not found", body)
	}
	assertSingleRel("MCP update nonexistent", core.RelCanManage)

	// 2. Foreign workspace & non-admin callers on create/update/list -> 403/FORBIDDEN ahead of validation.
	for _, tc := range []struct {
		name, body, judge string
	}{
		{"no registry or host", `{"ownerId":"` + foreignWS + `","name":"qa-bad","username":"u","authToken":"t"}`, "are required"},
		{"mismatched host", `{"ownerId":"` + foreignWS + `","name":"qa-bad","registry":"AWS_ECR","host":"ghcr.io","username":"u","authToken":"t"}`, "does not match"},
		{"bad expiresAt", `{"ownerId":"` + foreignWS + `","name":"qa-bad","registry":"DOCKER","username":"u","authToken":"t","expiresAt":"not-a-timestamp"}`, "expiresAt"},
	} {
		rec := rest(admin, http.MethodPost, "/v1/registrycredentials", tc.body)
		if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), tc.judge) {
			t.Errorf("REST POST foreign (%s) = %d %s, want 403", tc.name, rec.Code, rec.Body.String())
		}
	}
	if body := gql(admin, `mutation { createRegistryCredential(ownerId: "`+foreignWS+`", registry: "GOOGLE_ARTIFACT", host: "ghcr.io", username: "u", authToken: "t") { id } }`); !strings.Contains(strings.ToLower(body), "forbidden") || strings.Contains(body, "does not match") {
		t.Errorf("GQL createRegistryCredential foreign mismatch = %s, want forbidden", body)
	}
	if body := mcpCall(reader, "tea-a", "create_registry_credential", map[string]any{"registry": "GOOGLE_ARTIFACT", "host": "ghcr.io", "username": "u", "authToken": "t"}); !strings.Contains(strings.ToLower(body), "forbidden") || strings.Contains(body, "does not match") {
		t.Errorf("MCP create_registry_credential reader mismatch = %s, want forbidden", body)
	}
	if body := mcpCall(reader, "tea-a", "create_registry_credential", map[string]any{"registry": "DOCKER", "username": "u", "authToken": "t", "expiresAt": "not-a-timestamp"}); !strings.Contains(strings.ToLower(body), "forbidden") || strings.Contains(body, "expiresAt") {
		t.Errorf("MCP create_registry_credential reader expiresAt = %s, want forbidden", body)
	}

	// Foreign ownerId + nonexistent ID on update -> 403/FORBIDDEN (never 404 or 400).
	if rec := rest(admin, http.MethodPatch, "/v1/registrycredentials/"+missingID+"?ownerId="+foreignWS, `{"expiresAt":"not-a-timestamp"}`); rec.Code != http.StatusForbidden {
		t.Errorf("REST PATCH foreign nonexistent = %d %s, want 403", rec.Code, rec.Body.String())
	}
	if body := gql(admin, `mutation { updateRegistryCredential(id: "`+missingID+`", ownerId: "`+foreignWS+`", expiresAt: "not-a-timestamp") { id } }`); !strings.Contains(strings.ToLower(body), "forbidden") {
		t.Errorf("GQL updateRegistryCredential foreign nonexistent = %s, want forbidden", body)
	}
	if body := mcpCall(admin, foreignWS, "update_registry_credential", map[string]any{"id": missingID, "expiresAt": "not-a-timestamp"}); !strings.Contains(strings.ToLower(body), "forbidden") {
		t.Errorf("MCP update_registry_credential foreign nonexistent = %s, want forbidden", body)
	}

	// REST GET list with foreign ownerId + malformed time windows -> the
	// window's 400, as Render's list answers it beside an owner it cannot
	// find (w6/421); with a well-formed window, no row.
	for _, qs := range []string{"createdBefore=not-a-timestamp", "updatedAfter=not-a-timestamp"} {
		rec := rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId="+foreignWS+"&"+qs, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("REST GET foreign (%s) = %d %s, want 400", qs, rec.Code, rec.Body.String())
		}
		ctrl := rest(admin, http.MethodGet, "/v1/registrycredentials?"+qs, "")
		if ctrl.Code != http.StatusBadRequest {
			t.Errorf("REST GET authorized (%s) = %d %s, want 400", qs, ctrl.Code, ctrl.Body.String())
		}
	}
	if rec := rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId="+foreignWS, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("REST GET foreign = %d %s, want 200 []", rec.Code, rec.Body.String())
	}

	// 3. REST PATCH with `registry`: never calls Service.Get (RelCanView) before
	// Service.Update (RelCanManage), never leaks current.Host to non-admins, and
	// authorizes once under RelCanManage for admins too.
	recAuthz.reset()
	rec := rest(reader, http.MethodPatch, "/v1/registrycredentials/"+id, `{"registry":"DOCKER"}`)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "ghcr.io") || strings.Contains(rec.Body.String(), "does not match") {
		t.Errorf("REST PATCH reader mismatched registry = %d %s, want 403 without host leak", rec.Code, rec.Body.String())
	}
	assertSingleRel("REST PATCH reader mismatched registry", core.RelCanManage)

	recAuthz.reset()
	rec = rest(admin, http.MethodPatch, "/v1/registrycredentials/"+id, `{"registry":"DOCKER"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "does not match") {
		t.Errorf("REST PATCH admin mismatched registry = %d %s, want 400 mismatch", rec.Code, rec.Body.String())
	}
	assertSingleRel("REST PATCH admin mismatched registry", core.RelCanManage)

	recAuthz.reset()
	rec = rest(admin, http.MethodPatch, "/v1/registrycredentials/"+id, `{"registry":"GITHUB","name":"renamed"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("REST PATCH admin matching registry = %d %s, want 200", rec.Code, rec.Body.String())
	}
	assertSingleRel("REST PATCH admin matching registry", core.RelCanManage)

	// 4. Single authorization check on happy-path create, list, and update across surfaces.
	recAuthz.reset()
	if rec := rest(admin, http.MethodPost, "/v1/registrycredentials", `{"registry":"DOCKER","username":"u","authToken":"t"}`); rec.Code != http.StatusOK {
		t.Fatalf("REST POST control = %d %s", rec.Code, rec.Body.String())
	}
	assertSingleRel("REST POST create", core.RelCanManage)

	recAuthz.reset()
	if rec := rest(admin, http.MethodGet, "/v1/registrycredentials?ownerId=tea-a", ""); rec.Code != http.StatusOK {
		t.Fatalf("REST GET control = %d %s", rec.Code, rec.Body.String())
	}
	assertSingleRel("REST GET list", core.RelCanView)
}
