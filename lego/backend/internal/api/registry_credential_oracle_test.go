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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRegistryCredentialBindingConcealsForeignWorkspaceAcrossSurfaces pins
// w34-routine/175 across MCP, REST, GraphQL, and deploy-time pull-secret
// resolution: binding a registryCredentialId owned by another workspace must
// return the exact same 404 NOT_FOUND as a nonexistent id, even for a
// services:read_write / build_sources:read_write scoped API key on dryRun:true.
func TestRegistryCredentialBindingConcealsForeignWorkspaceAcrossSurfaces(t *testing.T) {
	ctx := context.Background()

	const (
		srvID     = "srv-oracle-web"
		bdsID     = "bds-oracle-img"
		ownID     = "rgc-own-ghcr-00000001"
		foreignID = "rgc-foreign-ghcr-0001"
		missingID = "rgc-00000000000000000000"
	)

	web := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      srvID,
			Namespace: "default",
			UID:       types.UID("uid-" + srvID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       srvID,
				core.LabelServiceName: "web",
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeWebService,
			Image: "ghcr.io/acme/app:1",
		},
	}
	carrier := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      bdsID,
			Namespace: "default",
			UID:       types.UID("uid-" + bdsID),
			Labels: map[string]string{
				core.LabelTenant:      "tea-a",
				core.LabelAppID:       bdsID,
				core.LabelServiceName: bdsID,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeBuildSource,
			Image: "ghcr.io/acme/base:1",
		},
	}

	rcStore := newFakeRCStore()
	now := time.Now().UTC()
	rcStore.rows[ownID] = store.RegistryCredential{
		ID: ownID, WorkspaceID: "tea-a", Name: "own-ghcr", Host: "ghcr.io", Username: "alice",
		CreatedAt: now, UpdatedAt: now,
	}
	rcStore.rows[foreignID] = store.RegistryCredential{
		ID: foreignID, WorkspaceID: "tea-b", Name: "foreign-ghcr", Host: "ghcr.io", Username: "mallory",
		CreatedAt: now, UpdatedAt: now,
	}
	secrets := newFakeRCSecretKV()
	_ = secrets.Put(ctx, "registry-credentials/tea-a/"+ownID, map[string]string{"password": "own-password"})
	_ = secrets.Put(ctx, "registry-credentials/tea-b/"+foreignID, map[string]string{"password": "foreign-password"})

	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	svcKey := keyOf("key-svc-rw")
	grants.set(svcKey.Subject, grantOf("services:read_write"))
	bdsKey := keyOf("key-bds-rw")
	grants.set(bdsKey.Subject, grantOf("build_sources:read_write"))

	base := &core.Base{
		Client:    fakeClient(web, carrier),
		Namespace: "default",
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
	}
	srv := NewServer(base, Deps{
		RegistryCredsStore: rcStore,
		Secrets:            secrets,
	})
	mux := srv.restHandler()
	gated := srv.withScopeClassREST(mux, mux)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	mcpSvc := mcpSessionIdentity(t, srv, svcKey)
	mcpBds := mcpSessionIdentity(t, srv, bdsKey)

	// Control from w34-routine/175: services:read_write key cannot list registry
	// credentials directly (zero workspaces:read grant).
	listRes, err := mcpSvc.CallTool(ctx, &mcp.CallToolParams{Name: "list_registry_credentials", Arguments: map[string]any{}})
	if err != nil || !listRes.IsError || !strings.Contains(listRes.Content[0].(*mcp.TextContent).Text, core.KeyPermissionDeniedCode) {
		t.Fatalf("control list_registry_credentials = err %v res %+v, want api_key_permission_denied", err, listRes)
	}

	// The refusal names neither id: one may be a secret pasted into the
	// wrong field (w22/m1215).
	const wantMsg = "registry credential not found"
	normalize := func(s, id string) string {
		return strings.ReplaceAll(s, id, "<id>")
	}

	// 1. MCP probes: nonexistent vs foreign id must answer identically.
	for _, tc := range []struct {
		name string
		cs   *mcp.ClientSession
		tool string
		args func(id string) map[string]any
	}{
		{
			name: "update_service dryRun",
			cs:   mcpSvc,
			tool: "update_service",
			args: func(id string) map[string]any {
				return map[string]any{"serviceId": srvID, "registryCredentialId": id, "dryRun": true}
			},
		},
		{
			name: "create_web_service dryRun",
			cs:   mcpSvc,
			tool: "create_web_service",
			args: func(id string) map[string]any {
				return map[string]any{
					"name": "probe-web", "runtime": "image", "image": "ghcr.io/acme/app:1",
					"registryCredentialId": id, "dryRun": true,
				}
			},
		},
		{
			name: "create_cron_job dryRun",
			cs:   mcpSvc,
			tool: "create_cron_job",
			args: func(id string) map[string]any {
				return map[string]any{
					"name": "probe-cron", "runtime": "image", "image": "ghcr.io/acme/app:1",
					"schedule": "0 * * * *", "registryCredentialId": id, "dryRun": true,
				}
			},
		},
		{
			name: "create_build_source",
			cs:   mcpBds,
			tool: "create_build_source",
			args: func(id string) map[string]any {
				return map[string]any{
					"name":  "probe-bds",
					"image": map[string]any{"imageUrl": "ghcr.io/acme/app:1", "registryCredentialId": id},
				}
			},
		},
		{
			name: "update_build_source",
			cs:   mcpBds,
			tool: "update_build_source",
			args: func(id string) map[string]any {
				return map[string]any{
					"buildSourceId": bdsID,
					"image":         map[string]any{"imageUrl": "ghcr.io/acme/app:2", "registryCredentialId": id},
				}
			},
		},
	} {
		t.Run("MCP/"+tc.name, func(t *testing.T) {
			call := func(id string) string {
				t.Helper()
				res, err := tc.cs.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args(id)})
				if err != nil || !res.IsError || len(res.Content) != 1 {
					t.Fatalf("%s(%s): err=%v res=%+v, want error", tc.tool, id, err, res)
				}
				text := res.Content[0].(*mcp.TextContent).Text
				want := core.NotFoundCode + ": " + wantMsg
				if text != want {
					t.Fatalf("%s(%s) = %q, want %q", tc.tool, id, text, want)
				}
				return normalize(text, id)
			}
			gotMissing := call(missingID)
			gotForeign := call(foreignID)
			if gotMissing != gotForeign {
				t.Fatalf("missing=%q != foreign=%q", gotMissing, gotForeign)
			}
		})
	}

	// Positive control: tea-a's own credential succeeds on dryRun with the same
	// services:read_write key (w34-routine/done/216).
	ownRes, err := mcpSvc.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_service",
		Arguments: map[string]any{"serviceId": srvID, "registryCredentialId": ownID, "dryRun": true},
	})
	if err != nil || ownRes.IsError {
		t.Fatalf("control own credential update_service dryRun = err %v res %+v, want success", err, ownRes)
	}

	// 2. REST probes: nonexistent vs foreign id must return identical 404 NOT_FOUND.
	restCall := func(id core.Identity, method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, id)))
		return rec
	}
	for _, tc := range []struct {
		name   string
		caller core.Identity
		method string
		target string
		body   func(id string) string
	}{
		{
			name:   "POST /v1/services dryRun",
			caller: svcKey,
			method: http.MethodPost,
			target: "/v1/services?dryRun=true",
			body: func(id string) string {
				return fmt.Sprintf(`{"name":"probe-rest","type":"web_service","ownerId":"tea-a","image":{"imagePath":"ghcr.io/acme/app:1","registryCredentialId":%q}}`, id)
			},
		},
		{
			name:   "PATCH /v1/services dryRun",
			caller: svcKey,
			method: http.MethodPatch,
			target: "/v1/services/" + srvID + "?dryRun=true",
			body: func(id string) string {
				return fmt.Sprintf(`{"image":{"imagePath":"ghcr.io/acme/app:1","registryCredentialId":%q}}`, id)
			},
		},
		{
			name:   "POST /v1/build-sources",
			caller: bdsKey,
			method: http.MethodPost,
			target: "/v1/build-sources",
			body: func(id string) string {
				return fmt.Sprintf(`{"ownerId":"tea-a","name":"probe-rest-bds","image":{"imageUrl":"ghcr.io/acme/app:1","registryCredentialId":%q}}`, id)
			},
		},
		{
			name:   "PATCH /v1/build-sources",
			caller: bdsKey,
			method: http.MethodPatch,
			target: "/v1/build-sources/" + bdsID,
			body: func(id string) string {
				return fmt.Sprintf(`{"image":{"imageUrl":"ghcr.io/acme/app:2","registryCredentialId":%q}}`, id)
			},
		},
	} {
		t.Run("REST/"+tc.name, func(t *testing.T) {
			probe := func(id string) string {
				t.Helper()
				rec := restCall(tc.caller, tc.method, tc.target, tc.body(id))
				var got struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusNotFound || got.Code != core.NotFoundCode || got.Message != wantMsg {
					t.Fatalf("%s %s (%s) = %d %s, want 404 NOT_FOUND %q", tc.method, tc.target, id, rec.Code, rec.Body.String(), wantMsg)
				}
				return normalize(rec.Body.String(), id)
			}
			gotMissing := probe(missingID)
			gotForeign := probe(foreignID)
			if gotMissing != gotForeign {
				t.Fatalf("missing=%q != foreign=%q", gotMissing, gotForeign)
			}
		})
	}

	// 3. GraphQL probes: nonexistent vs foreign id must return identical NOT_FOUND.
	for _, tc := range []struct {
		name   string
		caller core.Identity
		query  func(id string) string
	}{
		{
			name:   "createService dryRun",
			caller: svcKey,
			query: func(id string) string {
				return fmt.Sprintf(`mutation { createService(ownerId:"tea-a", name:"probe-gql", image:"ghcr.io/acme/app:1", registryCredentialId:%q, dryRun:true) { id } }`, id)
			},
		},
		{
			name:   "setImage",
			caller: svcKey,
			query: func(id string) string {
				return fmt.Sprintf(`mutation { setImage(id:%q, image:"ghcr.io/acme/app:1", registryCredentialId:%q) { id } }`, srvID, id)
			},
		},
		{
			name:   "setRegistryCredential",
			caller: svcKey,
			query: func(id string) string {
				return fmt.Sprintf(`mutation { setRegistryCredential(id:%q, registryCredentialId:%q) { id } }`, srvID, id)
			},
		},
		{
			name:   "createBuildSource",
			caller: bdsKey,
			query: func(id string) string {
				return fmt.Sprintf(`mutation { createBuildSource(ownerId:"tea-a", name:"probe-gql-bds", image:{imageUrl:"ghcr.io/acme/app:1", registryCredentialId:%q}) { id } }`, id)
			},
		},
		{
			name:   "updateBuildSource",
			caller: bdsKey,
			query: func(id string) string {
				return fmt.Sprintf(`mutation { updateBuildSource(id:%q, image:{imageUrl:"ghcr.io/acme/app:2", registryCredentialId:%q}) { id } }`, bdsID, id)
			},
		},
	} {
		t.Run("GraphQL/"+tc.name, func(t *testing.T) {
			probe := func(id string) string {
				t.Helper()
				out := graphqlDo(t, srv, tc.caller, tc.query(id))
				errs, _ := out["errors"].([]any)
				if len(errs) != 1 {
					t.Fatalf("%s(%s) = %v, want 1 error", tc.name, id, out)
				}
				e, _ := errs[0].(map[string]any)
				msg, _ := e["message"].(string)
				ext, _ := e["extensions"].(map[string]any)
				code, _ := ext["code"].(string)
				if code != core.NotFoundCode || msg != wantMsg {
					t.Fatalf("%s(%s) = code=%q msg=%q (full=%v), want NOT_FOUND %q", tc.name, id, code, msg, out, wantMsg)
				}
				return normalize(code+": "+msg, id)
			}
			gotMissing := probe(missingID)
			gotForeign := probe(foreignID)
			if gotMissing != gotForeign {
				t.Fatalf("missing=%q != foreign=%q", gotMissing, gotForeign)
			}
		})
	}

	// 4. Deploy-time pull-secret resolution matches too.
	for _, id := range []string{missingID, foreignID} {
		probe := web.DeepCopy()
		cred := id
		probe.Spec.RegistryCredentialID = &cred
		_, err := srv.Apps.DeployPullSecretPreparer().EnsurePullSecret(ctx, probe)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.NotFoundCode || err.Error() != wantMsg {
			t.Fatalf("EnsurePullSecret(%s) = %v, want 404 NOT_FOUND %q", id, err, wantMsg)
		}
	}
}
