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
	"net/http"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestWebhookNoOpUpdatesSkipPostgresWrite verifies against real PostgreSQL that
// empty ({}) and identical-value webhook updates across MCP, REST, GraphQL,
// SetEnabled, and PGStore.UpdateWebhookEndpoint execute zero SQL UPDATEs
// (proving both updated_at and tuple xmin stay unchanged) while preserving
// latest-delivery projections, authorization refusals, and genuine writes.
func TestWebhookNoOpUpdatesSkipPostgresWrite(t *testing.T) {
	svc, st, tenantID := webhookPGService(t)
	svc.Authz = manageChecker{admin: "admin-1"}

	adminCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "admin-1", Method: "session"})
	viewerCtx := core.WithIdentity(t.Context(), core.Identity{Subject: "viewer-1", Method: "session"})
	delegatedCtx := core.WithIdentity(t.Context(), core.Identity{
		Subject: "admin-1", Method: "oauth2", ClientID: "third-party", Human: true, CanonicalScopes: core.ScopeWrite,
	})

	ep, err := svc.Create(adminCtx, CreateRequest{
		Name:       "qa-wh",
		URL:        "https://example.com/qa-hook",
		EventTypes: []string{TypeBuildEnded, TypeDeployEnded},
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Record one delivered attempt so latest-delivery projection is non-empty on no-op reads.
	sentAt := time.Now().UTC().Truncate(time.Microsecond)
	d := store.WebhookDelivery{
		ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID,
		EventID: ids.New(ids.Event), EventType: TypeDeployEnded, Payload: "{}", NextAttemptAt: sentAt,
	}
	if _, err := st.EnqueueWebhookDeliveries(adminCtx, []store.WebhookDelivery{d}, sentAt, "noop-pg", 0); err != nil {
		t.Fatalf("EnqueueWebhookDeliveries: %v", err)
	}
	if done, err := st.CompleteWebhookAttempt(adminCtx, store.WebhookAttemptCompletion{
		AttemptID: d.ID, StatusCode: 200, CompletedAt: sentAt, NextAttemptAt: sentAt, Delivered: true,
	}); err != nil || !done {
		t.Fatalf("CompleteWebhookAttempt = (%v, %v)", done, err)
	}

	baseline := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	baselineRFC := baseline.Format(time.RFC3339)
	pinBaseline := func() string {
		t.Helper()
		var xmin string
		if err := st.Pool.QueryRow(adminCtx,
			`UPDATE webhook_endpoints SET updated_at = $2 WHERE id = $1 RETURNING xmin::text`,
			ep.ID, baseline,
		).Scan(&xmin); err != nil {
			t.Fatalf("pin baseline updated_at: %v", err)
		}
		return xmin
	}
	rowState := func() (time.Time, string) {
		t.Helper()
		var updatedAt time.Time
		var xmin string
		if err := st.Pool.QueryRow(adminCtx,
			`SELECT updated_at, xmin::text FROM webhook_endpoints WHERE id = $1`,
			ep.ID,
		).Scan(&updatedAt, &xmin); err != nil {
			t.Fatalf("read row state: %v", err)
		}
		return updatedAt.UTC(), xmin
	}

	xmin0 := pinBaseline()
	gql := webhookGraphQLAs(t, adminCtx, svc)
	mcpClient := webhookMCPClient(t, adminCtx, svc)

	assertUnchanged := func(label string) {
		t.Helper()
		gotAt, gotXmin := rowState()
		if !gotAt.Equal(baseline) || gotXmin != xmin0 {
			t.Fatalf("%s: row mutated: updated_at=%v xmin=%s, want updated_at=%v xmin=%s",
				label, gotAt, gotXmin, baseline, xmin0)
		}
	}

	// 1. Empty {} updates across MCP, REST, GraphQL, and direct store patch.
	if res, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_webhook_endpoint", Arguments: map[string]any{"id": ep.ID},
	}); err != nil || res.IsError {
		t.Fatalf("MCP empty update: err=%v res=%+v", err, res)
	}
	assertUnchanged("MCP empty update")

	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, `{}`, nil); rr.Code != http.StatusOK {
		t.Fatalf("REST empty PATCH = %d %s", rr.Code, rr.Body.String())
	}
	assertUnchanged("REST empty PATCH")

	gqlEmpty := gql(`mutation { updateWebhookEndpoint(id:"` + ep.ID + `") { updatedAt latestStatus } }`)["updateWebhookEndpoint"].(map[string]any)
	if gqlEmpty["updatedAt"] != baselineRFC || gqlEmpty["latestStatus"] != DeliveryDelivered {
		t.Fatalf("GraphQL empty update = %+v, want updatedAt=%q latestStatus=%q", gqlEmpty, baselineRFC, DeliveryDelivered)
	}
	assertUnchanged("GraphQL empty update")

	if direct, err := st.UpdateWebhookEndpoint(adminCtx, tenantID, ep.ID, store.WebhookEndpointPatch{}); err != nil ||
		!direct.UpdatedAt.Equal(baseline) || direct.LatestAttemptStatus != DeliveryDelivered {
		t.Fatalf("PGStore empty patch = (%+v, %v)", direct, err)
	}
	assertUnchanged("PGStore empty patch")

	// 2. Identical-value updates across REST, GraphQL, MCP, delegated echo, and SetEnabled.
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID,
		`{"name":"  qa-wh  ","url":"https://example.com/qa-hook","enabled":true,"eventFilter":["deploy_ended","build_ended","deploy_ended"]}`, nil); rr.Code != http.StatusOK {
		t.Fatalf("REST identical PATCH = %d %s", rr.Code, rr.Body.String())
	}
	assertUnchanged("REST identical PATCH")

	gqlIdentical := gql(`mutation { updateWebhookEndpoint(id:"` + ep.ID + `", name:"qa-wh", url:"https://example.com/qa-hook", enabled:true, eventTypes:["deploy_ended","build_ended"]) { updatedAt latestStatus } }`)["updateWebhookEndpoint"].(map[string]any)
	if gqlIdentical["updatedAt"] != baselineRFC || gqlIdentical["latestStatus"] != DeliveryDelivered {
		t.Fatalf("GraphQL identical update = %+v, want updatedAt=%q latestStatus=%q", gqlIdentical, baselineRFC, DeliveryDelivered)
	}
	assertUnchanged("GraphQL identical update")

	if res, err := mcpClient.CallTool(adminCtx, &mcp.CallToolParams{
		Name: "update_webhook_endpoint",
		Arguments: map[string]any{
			"id": ep.ID, "name": "qa-wh", "url": "https://example.com/qa-hook",
			"enabled": true, "eventTypes": []string{TypeDeployEnded, TypeBuildEnded},
		},
	}); err != nil || res.IsError {
		t.Fatalf("MCP identical update: err=%v res=%+v", err, res)
	}
	assertUnchanged("MCP identical update")

	delegatedEcho, err := svc.Update(delegatedCtx, "", ep.ID, UpdateRequest{URL: ptr.To("https://example.com/qa-hook")})
	if err != nil || delegatedEcho.URL != RedactedURL(ep.URL) || delegatedEcho.Secret != "" || delegatedEcho.UpdatedAt != baselineRFC {
		t.Fatalf("delegated unchanged URL = (%+v, %v)", delegatedEcho, err)
	}
	assertUnchanged("delegated unchanged URL")

	if got, err := svc.SetEnabled(adminCtx, "", ep.ID, true); err != nil || got.UpdatedAt != baselineRFC || got.LatestStatus != DeliveryDelivered {
		t.Fatalf("no-op SetEnabled(true) = (%+v, %v)", got, err)
	}
	assertUnchanged("no-op SetEnabled(true)")
	checkWebhookIntervals(t, st, ep.ID, 1, 1)

	// 3. Refused calls leave the row untouched.
	if rr := webhookRESTAs(t, viewerCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, `{}`, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer empty PATCH = %d, want 403", rr.Code)
	}
	if rr := webhookRESTAs(t, delegatedCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, `{"url":"https://other.example/hook"}`, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("delegated URL change = %d, want 403", rr.Code)
	}
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/whk-missing000000000000", `{}`, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("missing ID empty PATCH = %d, want 404", rr.Code)
	}
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, `{"url":"http://insecure.example"}`, nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("invalid URL PATCH = %d, want 400", rr.Code)
	}
	assertUnchanged("after refused calls")

	// 4. Genuine change writes and advances updated_at + xmin.
	if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, `{"name":"QA-WH"}`, nil); rr.Code != http.StatusOK {
		t.Fatalf("case-change PATCH = %d %s", rr.Code, rr.Body.String())
	}
	gotAt, gotXmin := rowState()
	if !gotAt.After(baseline) || gotXmin == xmin0 {
		t.Fatalf("genuine rename did not update row: updated_at=%v xmin=%s (baseline=%v xmin0=%s)", gotAt, gotXmin, baseline, xmin0)
	}

	// 5. Switch to all-events + manual disable, pin baseline, verify repeated [] / null / SetEnabled(false) are no-ops.
	if _, err := svc.Update(adminCtx, "", ep.ID, UpdateRequest{EventTypes: ptr.To([]string{})}); err != nil {
		t.Fatalf("set all-events: %v", err)
	}
	if _, err := svc.SetEnabled(adminCtx, "", ep.ID, false); err != nil {
		t.Fatalf("manual disable: %v", err)
	}
	xmin0 = pinBaseline()
	for _, body := range []string{`{"eventFilter":[]}`, `{"eventFilter":null}`, `{"enabled":false}`} {
		if rr := webhookRESTAs(t, adminCtx, svc, http.MethodPatch, "/v1/webhooks/"+ep.ID, body, nil); rr.Code != http.StatusOK {
			t.Fatalf("REST %s = %d %s", body, rr.Code, rr.Body.String())
		}
		assertUnchanged("REST " + body)
	}
	if got, err := svc.SetEnabled(adminCtx, "", ep.ID, false); err != nil || got.UpdatedAt != baselineRFC {
		t.Fatalf("repeat manual SetEnabled(false) = (%+v, %v)", got, err)
	}
	assertUnchanged("repeat manual SetEnabled(false)")
	checkWebhookIntervals(t, st, ep.ID, 0, 1)
}
