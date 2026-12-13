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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type countingCredentialStore struct {
	*fakeStore
	updateCalls int
}

func (c *countingCredentialStore) UpdateRegistryCredential(ctx context.Context, workspaceID, id, name, username string, expiresAt *time.Time, write func(context.Context) error) (store.RegistryCredential, error) {
	c.updateCalls++
	return c.fakeStore.UpdateRegistryCredential(ctx, workspaceID, id, name, username, expiresAt, write)
}

type countingSecretKV struct {
	*fakeSecretKV
	putCalls int
}

func (c *countingSecretKV) Put(ctx context.Context, path string, data map[string]string) error {
	c.putCalls++
	return c.fakeSecretKV.Put(ctx, path, data)
}

type rcAdminChecker struct{ admin string }

func (a rcAdminChecker) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	return relation == core.RelCanView || subject == "user:"+a.admin, nil
}

func registryMCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestRegistryCredentialNoOpUpdatesPreserveUpdatedAtAcrossSurfaces(t *testing.T) {
	svc, st, kv := newTestService()
	countingStore := &countingCredentialStore{fakeStore: st}
	countingKV := &countingSecretKV{fakeSecretKV: kv}
	svc.Store = countingStore
	svc.Secret = countingKV
	svc.Authz = rcAdminChecker{admin: "admin-1"}

	adminCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "admin-1", Method: "session"})
	viewerCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "viewer-1", Method: "session"})

	expiry := time.Date(2030, 6, 15, 12, 0, 0, 0, time.UTC)
	created, err := svc.Create(adminCtx, CreateRequest{
		Host:      "ghcr.io",
		Name:      "qa-rc",
		Username:  "qauser",
		Secret:    "qa-dummy-token-value",
		ExpiresAt: &expiry,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if countingKV.putCalls != 1 {
		t.Fatalf("Create putCalls = %d, want 1", countingKV.putCalls)
	}

	baseline := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	baselineRFC := baseline.Format(time.RFC3339)
	pinBaseline := func() {
		row := st.rows[created.ID]
		row.UpdatedAt = baseline
		st.rows[created.ID] = row
	}
	pinBaseline()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := testSchema(svc)
	mcpClient := registryMCPClient(t, adminCtx, svc)

	restPatch := func(ctx context.Context, id, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/v1/registrycredentials/"+id, strings.NewReader(body)).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	gqlUpdate := func(ctx context.Context, query string) *graphql.Result {
		t.Helper()
		return graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
	}
	assertNoWrite := func(label string, wantUpdates, wantPuts int) {
		t.Helper()
		if countingStore.updateCalls != wantUpdates {
			t.Fatalf("%s: UpdateRegistryCredential calls = %d, want %d", label, countingStore.updateCalls, wantUpdates)
		}
		if countingKV.putCalls != wantPuts {
			t.Fatalf("%s: Secret.Put calls = %d, want %d", label, countingKV.putCalls, wantPuts)
		}
		if got := st.rows[created.ID].UpdatedAt; !got.Equal(baseline) {
			t.Fatalf("%s: stored UpdatedAt = %v, want %v", label, got, baseline)
		}
	}

	// 1. Empty {} updates across Service, REST, GraphQL, and MCP perform ZERO store writes and keep UpdatedAt.
	v, err := svc.Update(adminCtx, created.ID, UpdateRequest{})
	if err != nil || v.UpdatedAt != baselineRFC {
		t.Fatalf("Service empty Update = (%+v, %v), want updatedAt=%q", v, err, baselineRFC)
	}

	rr := restPatch(adminCtx, created.ID, `{}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("REST empty PATCH = %d %s", rr.Code, rr.Body.String())
	}
	var wire credentialWire
	if err := json.Unmarshal(rr.Body.Bytes(), &wire); err != nil || wire.UpdatedAt != baselineRFC {
		t.Fatalf("REST empty PATCH wire = (%+v, %v), want updatedAt=%q", wire, err, baselineRFC)
	}

	res := gqlUpdate(adminCtx, `mutation { updateRegistryCredential(id:"`+created.ID+`") { id updatedAt } }`)
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL empty updateRegistryCredential: %v", res.Errors)
	}
	if got := res.Data.(map[string]any)["updateRegistryCredential"].(map[string]any)["updatedAt"]; got != baselineRFC {
		t.Fatalf("GraphQL empty updateRegistryCredential updatedAt = %v, want %q", got, baselineRFC)
	}

	mcpRes, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_registry_credential", Arguments: map[string]any{"id": created.ID},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP empty update_registry_credential: err=%v res=%+v", err, mcpRes)
	}
	rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
	if err := json.Unmarshal(rawMCP, &wire); err != nil || wire.UpdatedAt != baselineRFC {
		t.Fatalf("MCP empty update wire = (%+v, %v), want updatedAt=%q", wire, err, baselineRFC)
	}
	assertNoWrite("after empty updates", 0, 1)

	// 2. Identical-value updates (including whitespace-trimmed name/username, equivalent timezone offset, and matching REST registry).
	sameOffset := expiry.In(time.FixedZone("UTC+8", 8*3600))
	for _, tc := range []struct {
		name string
		req  UpdateRequest
	}{
		{"same name", UpdateRequest{Name: ptr.To("qa-rc")}},
		{"trimmed name", UpdateRequest{Name: ptr.To("  qa-rc  ")}},
		{"same username", UpdateRequest{Username: ptr.To("qauser")}},
		{"trimmed username", UpdateRequest{Username: ptr.To("  qauser  ")}},
		{"same expiresAt UTC", UpdateRequest{ExpiresAtSet: true, ExpiresAt: &expiry}},
		{"same expiresAt offset", UpdateRequest{ExpiresAtSet: true, ExpiresAt: &sameOffset}},
		{"all metadata identical", UpdateRequest{Name: ptr.To("qa-rc"), Username: ptr.To("qauser"), ExpiresAtSet: true, ExpiresAt: &sameOffset}},
	} {
		got, err := svc.Update(adminCtx, created.ID, tc.req)
		if err != nil || got.UpdatedAt != baselineRFC {
			t.Fatalf("Service identical %s = (%+v, %v), want updatedAt=%q", tc.name, got, err, baselineRFC)
		}
	}
	if rr := restPatch(adminCtx, created.ID,
		`{"registry":"GITHUB","name":"qa-rc","username":"qauser","expiresAt":"2030-06-15T20:00:00+08:00"}`); rr.Code != http.StatusOK {
		t.Fatalf("REST identical PATCH = %d %s", rr.Code, rr.Body.String())
	} else if err := json.Unmarshal(rr.Body.Bytes(), &wire); err != nil || wire.UpdatedAt != baselineRFC {
		t.Fatalf("REST identical PATCH wire = (%+v, %v), want updatedAt=%q", wire, err, baselineRFC)
	}
	res = gqlUpdate(adminCtx,
		`mutation { updateRegistryCredential(id:"`+created.ID+`", name:"qa-rc", username:"qauser", expiresAt:"2030-06-15T20:00:00+08:00") { updatedAt } }`)
	if len(res.Errors) > 0 || res.Data.(map[string]any)["updateRegistryCredential"].(map[string]any)["updatedAt"] != baselineRFC {
		t.Fatalf("GraphQL identical update = (%+v, %v), want updatedAt=%q", res.Data, res.Errors, baselineRFC)
	}
	if mcpRes, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_registry_credential",
		Arguments: map[string]any{
			"id": created.ID, "name": "qa-rc", "username": "qauser", "expiresAt": "2030-06-15T20:00:00+08:00",
		},
	}); err != nil || mcpRes.IsError {
		t.Fatalf("MCP identical update: err=%v res=%+v", err, mcpRes)
	}
	assertNoWrite("after identical updates", 0, 1)

	// 3. Authorization, missing-ID, and field-validation errors still fire with zero writes.
	if _, err := svc.Update(viewerCtx, created.ID, UpdateRequest{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer empty Update = %v, want ErrForbidden", err)
	}
	if rr := restPatch(viewerCtx, created.ID, `{}`); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer REST empty PATCH = %d, want 403", rr.Code)
	}
	if _, err := svc.Update(adminCtx, "rgc-missing000000000000", UpdateRequest{}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing ID empty Update = %v, want ErrNotFound", err)
	}
	if _, err := svc.Update(adminCtx, created.ID, UpdateRequest{Name: ptr.To("   ")}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("blank name Update = %v, want ErrBadRequest", err)
	}
	if _, err := svc.Update(adminCtx, created.ID, UpdateRequest{Username: ptr.To("")}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty username Update = %v, want ErrBadRequest", err)
	}
	if _, err := svc.Update(adminCtx, created.ID, UpdateRequest{Secret: ptr.To("")}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty secret Update = %v, want ErrBadRequest", err)
	}
	if rr := restPatch(adminCtx, created.ID, `{"registry":"DOCKER"}`); rr.Code != http.StatusBadRequest {
		t.Fatalf("mismatched registry PATCH = %d, want 400", rr.Code)
	}
	assertNoWrite("after refused updates", 0, 1)

	// 4. Genuine metadata changes still write and advance UpdatedAt.
	renamed, err := svc.Update(adminCtx, created.ID, UpdateRequest{Name: ptr.To("qa-rc-v2")})
	if err != nil || renamed.Name != "qa-rc-v2" || renamed.UpdatedAt == baselineRFC {
		t.Fatalf("genuine rename = (%+v, %v), want Name=qa-rc-v2 and UpdatedAt > %q", renamed, err, baselineRFC)
	}
	if countingStore.updateCalls != 1 || countingKV.putCalls != 1 {
		t.Fatalf("after rename: updateCalls=%d putCalls=%d, want 1, 1", countingStore.updateCalls, countingKV.putCalls)
	}

	// Clearing a non-nil expiry is a real change; clearing an already-nil expiry is a no-op.
	pinBaseline()
	cleared, err := svc.Update(adminCtx, created.ID, UpdateRequest{ExpiresAtSet: true, ExpiresAt: nil})
	if err != nil || cleared.ExpiresAt != "" || cleared.UpdatedAt == baselineRFC {
		t.Fatalf("clear non-nil expiry = (%+v, %v)", cleared, err)
	}
	if countingStore.updateCalls != 2 {
		t.Fatalf("after clear expiry: updateCalls=%d, want 2", countingStore.updateCalls)
	}
	pinBaseline()
	if rr := restPatch(adminCtx, created.ID, `{"expiresAt":""}`); rr.Code != http.StatusOK {
		t.Fatalf("REST repeat clear expiry = %d %s", rr.Code, rr.Body.String())
	} else if err := json.Unmarshal(rr.Body.Bytes(), &wire); err != nil || wire.UpdatedAt != baselineRFC {
		t.Fatalf("REST repeat clear expiry wire = (%+v, %v), want updatedAt=%q", wire, err, baselineRFC)
	}
	assertNoWrite("after repeat clear expiry", 2, 1)

	// 5. Rotating authToken with unchanged metadata still writes OpenBao, calls UpdateRegistryCredential, and advances UpdatedAt.
	rotated, err := svc.Update(adminCtx, created.ID, UpdateRequest{Secret: ptr.To("rotated-token-value")})
	if err != nil || rotated.UpdatedAt == baselineRFC {
		t.Fatalf("secret rotation = (%+v, %v), want UpdatedAt > %q", rotated, err, baselineRFC)
	}
	if countingStore.updateCalls != 3 || countingKV.putCalls != 2 {
		t.Fatalf("after rotation: updateCalls=%d putCalls=%d, want 3, 2", countingStore.updateCalls, countingKV.putCalls)
	}
	if sec, _ := kv.Get(adminCtx, secretPath(core.DefaultTenant, created.ID)); sec["password"] != "rotated-token-value" {
		t.Fatalf("stored secret after rotation = %q, want rotated-token-value", sec["password"])
	}
}
