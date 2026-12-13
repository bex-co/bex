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

package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type countingEndpointStore struct {
	*fakeEndpointStore
	updateCalls     int
	setEnabledCalls int
}

func (c *countingEndpointStore) UpdateWebhookEndpoint(ctx context.Context, tenantID, id string, patch store.WebhookEndpointPatch) (store.WebhookEndpoint, error) {
	c.updateCalls++
	return c.fakeEndpointStore.UpdateWebhookEndpoint(ctx, tenantID, id, patch)
}

func (c *countingEndpointStore) SetWebhookEndpointEnabled(ctx context.Context, tenantID, id string, enabled bool, reason string) (store.WebhookEndpoint, error) {
	c.setEnabledCalls++
	return c.fakeEndpointStore.SetWebhookEndpointEnabled(ctx, tenantID, id, enabled, reason)
}

func TestWebhookNoOpUpdatesPreserveUpdatedAtAcrossSurfaces(t *testing.T) {
	svc, fake := newTestService()
	counting := &countingEndpointStore{fakeEndpointStore: fake}
	svc.Store = counting
	svc.Authz = manageChecker{admin: "admin-1"}

	adminCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "admin-1", Method: "session"})
	viewerCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "viewer-1", Method: "session"})
	delegatedCtx := core.WithIdentity(t.Context(), core.Identity{
		Subject: "admin-1", Method: "oauth2", ClientID: "third-party", Human: true, CanonicalScopes: core.ScopeWrite,
	})

	created, err := svc.Create(adminCtx, CreateRequest{
		Name:       "qa-wh",
		URL:        "https://example.com/qa-hook",
		EventTypes: []string{TypeBuildEnded, TypeDeployEnded},
		Enabled:    false,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	baseline := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	baselineRFC := baseline.Format(time.RFC3339)
	row := fake.rows[created.ID]
	row.UpdatedAt = baseline
	fake.rows[created.ID] = row

	schema := webhookGraphQLSchema(t, svc)
	mcpClient := webhookMCPClient(t, adminCtx, svc)

	gqlUpdatedAt := func(ctx context.Context, query string) string {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", query, res.Errors)
		}
		data := res.Data.(map[string]any)
		for _, v := range data {
			return v.(map[string]any)["updatedAt"].(string)
		}
		t.Fatalf("GraphQL %s returned no field", query)
		return ""
	}
	assertBaseline := func(label string) {
		t.Helper()
		if got := fake.rows[created.ID].UpdatedAt; !got.Equal(baseline) {
			t.Fatalf("%s: stored UpdatedAt = %v, want %v", label, got, baseline)
		}
		if got := gqlUpdatedAt(adminCtx, `{ webhookEndpoint(id:"`+created.ID+`") { updatedAt } }`); got != baselineRFC {
			t.Fatalf("%s: GraphQL updatedAt = %q, want %q", label, got, baselineRFC)
		}
	}

	// 1. Empty {} updates across Service, REST, GraphQL, and MCP perform ZERO UpdateWebhookEndpoint calls.
	v, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{})
	if err != nil || v.UpdatedAt != baselineRFC {
		t.Fatalf("Service empty Update = (%+v, %v), want updatedAt=%q", v, err, baselineRFC)
	}
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+created.ID, `{}`, nil); rr.Code != http.StatusOK {
		t.Fatalf("REST empty PATCH = %d %s", rr.Code, rr.Body.String())
	}
	if got := gqlUpdatedAt(adminCtx, `mutation { updateWebhookEndpoint(id:"`+created.ID+`") { updatedAt } }`); got != baselineRFC {
		t.Fatalf("GraphQL empty updateWebhookEndpoint updatedAt = %q, want %q", got, baselineRFC)
	}
	if res, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_webhook_endpoint", Arguments: map[string]any{"id": created.ID},
	}); err != nil || res.IsError {
		t.Fatalf("MCP empty update_webhook_endpoint: err=%v res=%+v", err, res)
	}
	if counting.updateCalls != 0 {
		t.Fatalf("empty updates called UpdateWebhookEndpoint %d times, want 0", counting.updateCalls)
	}
	assertBaseline("after empty updates")

	// 2. Identical-value updates across Service, REST, GraphQL, and MCP preserve UpdatedAt.
	for _, tc := range []struct {
		name string
		req  UpdateRequest
	}{
		{"same name", UpdateRequest{Name: ptr.To("qa-wh")}},
		{"trimmed name", UpdateRequest{Name: ptr.To("  qa-wh  ")}},
		{"same url", UpdateRequest{URL: ptr.To("https://example.com/qa-hook")}},
		{"same eventTypes canonical", UpdateRequest{EventTypes: ptr.To([]string{TypeBuildEnded, TypeDeployEnded})}},
		{"same eventTypes unsorted+dup", UpdateRequest{EventTypes: ptr.To([]string{TypeDeployEnded, TypeBuildEnded, TypeDeployEnded})}},
		{"same enabled", UpdateRequest{Enabled: ptr.To(false)}},
	} {
		got, err := svc.Update(adminCtx, "", created.ID, tc.req)
		if err != nil {
			t.Fatalf("Service identical %s: %v", tc.name, err)
		}
		if got.UpdatedAt != baselineRFC {
			t.Fatalf("Service identical %s advanced UpdatedAt to %q, want %q", tc.name, got.UpdatedAt, baselineRFC)
		}
	}
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+created.ID,
		`{"name":"qa-wh","url":"https://example.com/qa-hook","enabled":false,"eventFilter":["deploy_ended","build_ended"]}`, nil); rr.Code != http.StatusOK {
		t.Fatalf("REST identical PATCH = %d %s", rr.Code, rr.Body.String())
	}
	if got := gqlUpdatedAt(adminCtx,
		`mutation { updateWebhookEndpoint(id:"`+created.ID+`", name:"qa-wh", url:"https://example.com/qa-hook", enabled:false, eventTypes:["deploy_ended","build_ended"]) { updatedAt } }`); got != baselineRFC {
		t.Fatalf("GraphQL identical updateWebhookEndpoint updatedAt = %q, want %q", got, baselineRFC)
	}
	if res, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_webhook_endpoint",
		Arguments: map[string]any{
			"id": created.ID, "name": "qa-wh", "url": "https://example.com/qa-hook",
			"enabled": false, "eventTypes": []string{TypeDeployEnded, TypeBuildEnded},
		},
	}); err != nil || res.IsError {
		t.Fatalf("MCP identical update_webhook_endpoint: err=%v res=%+v", err, res)
	}
	assertBaseline("after identical updates")

	// Delegated caller echoing the unchanged URL succeeds with redacted view and unchanged UpdatedAt.
	redacted, err := svc.Update(delegatedCtx, "", created.ID, UpdateRequest{URL: ptr.To("https://example.com/qa-hook")})
	if err != nil {
		t.Fatalf("delegated same-URL Update: %v", err)
	}
	if redacted.URL != RedactedURL("https://example.com/qa-hook") || redacted.Secret != "" || redacted.UpdatedAt != baselineRFC {
		t.Fatalf("delegated same-URL Update = %+v, want redacted URL, empty secret, updatedAt=%q", redacted, baselineRFC)
	}
	assertBaseline("after delegated same-URL update")

	// 3. Authorization, missing-ID, and validation errors still fire.
	if _, err := svc.Update(viewerCtx, "", created.ID, UpdateRequest{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer empty Update = %v, want ErrForbidden", err)
	}
	if rr := webhookRESTAs(t, viewerCtx, svc, http.MethodPatch, "/v1/webhooks/"+created.ID, `{}`, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer REST empty PATCH = %d, want 403", rr.Code)
	}
	if _, err := svc.Update(delegatedCtx, "", created.ID, UpdateRequest{URL: ptr.To("https://other.example/hook")}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("delegated URL change = %v, want ErrForbidden", err)
	}
	if _, err := svc.Update(adminCtx, "", "whk-missing000000000000", UpdateRequest{}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing ID empty Update = %v, want ErrNotFound", err)
	}
	if _, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{Name: ptr.To("   ")}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("blank name Update = %v, want ErrBadRequest", err)
	}
	if _, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{URL: ptr.To("http://insecure.example/hook")}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("http URL Update = %v, want ErrBadRequest", err)
	}
	if _, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{EventTypes: ptr.To([]string{"not_an_event"})}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("unknown eventType Update = %v, want ErrBadRequest", err)
	}
	assertBaseline("after refused updates")

	// 4. Genuine changes still write and advance UpdatedAt; all-events [] / null no-op stays stable.
	renamed, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{Name: ptr.To("qa-wh-v2")})
	if err != nil {
		t.Fatalf("genuine rename: %v", err)
	}
	if renamed.Name != "qa-wh-v2" || renamed.UpdatedAt == baselineRFC {
		t.Fatalf("genuine rename = %+v, want Name=qa-wh-v2 and UpdatedAt > %q", renamed, baselineRFC)
	}

	// Switch to all-events, backdate UpdatedAt, and confirm [] / null are no-ops.
	if _, err := svc.Update(adminCtx, "", created.ID, UpdateRequest{EventTypes: ptr.To([]string{}), Enabled: ptr.To(true)}); err != nil {
		t.Fatalf("switch to all-events+enabled: %v", err)
	}
	row = fake.rows[created.ID]
	row.UpdatedAt = baseline
	fake.rows[created.ID] = row
	for _, body := range []string{`{"eventFilter":[]}`, `{"eventFilter":null}`, `{"enabled":true}`} {
		rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+created.ID, body, nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("REST %s = %d %s", body, rr.Code, rr.Body.String())
		}
		var wire endpointWire
		if err := json.Unmarshal(rr.Body.Bytes(), &wire); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := svc.SetEnabled(adminCtx, "", created.ID, true); err != nil || got.UpdatedAt != baselineRFC {
		t.Fatalf("no-op SetEnabled(true) = (%+v, %v), want updatedAt=%q", got, err, baselineRFC)
	}
	assertBaseline("after all-events and SetEnabled(true) no-ops")
}
