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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Rendezvous after both requests have passed the service's plan check. A
// pre-insert list will see the same free slot twice, even on a single CPU.
type racingWebhookCreates struct {
	EndpointStore
	ready chan struct{}
}

func (s racingWebhookCreates) CreateWebhookEndpoint(ctx context.Context, tenantID, name, url, secret string, eventTypes []string, enabled bool, createdBy string, limit int) (store.WebhookEndpoint, error) {
	select {
	case s.ready <- struct{}{}:
	case <-s.ready:
	case <-ctx.Done():
		return store.WebhookEndpoint{}, ctx.Err()
	}
	return s.EndpointStore.CreateWebhookEndpoint(ctx, tenantID, name, url, secret, eventTypes, enabled, createdBy, limit)
}

func TestPGWebhookCreatePlanRace(t *testing.T) {
	for _, tc := range []struct {
		plan  string
		limit int
	}{{"hobby", 0}, {"pro", 1}, {"scale", 100}, {"enterprise", 100}} {
		t.Run(tc.plan, func(t *testing.T) {
			svc, st, id := webhookPGService(t)
			// Only for a hang: a busy machine takes over 15 seconds to seed 99
			// endpoints one by one.
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			ctx = core.WithIdentity(ctx, core.Identity{Subject: "admin", Method: "session"})
			if _, err := st.UpdateTenantPlan(ctx, id, tc.plan); err != nil {
				t.Fatal(err)
			}
			svc.Plans, svc.Authz = st, manageChecker{admin: "admin"}
			for i := 1; i < tc.limit; i++ {
				name := fmt.Sprintf("seed-%d", i)
				if _, err := svc.Create(ctx, CreateRequest{Name: name, URL: "https://example.com/" + name}); err != nil {
					t.Fatal(err)
				}
			}

			svc.Audit = st
			svc.Store = racingWebhookCreates{st, make(chan struct{})}
			results := make(chan *httptest.ResponseRecorder, 2)
			for _, name := range []string{"first", "second"} {
				go func() {
					body := fmt.Sprintf(`{"ownerId":%q,"name":%q,"url":"https://example.com/%s","eventFilter":[],"enabled":true}`, id, name, name)
					results <- webhookRESTAs(t, ctx, svc, http.MethodPost, "/v1/webhooks", body, nil)
				}()
			}
			responses := []*httptest.ResponseRecorder{<-results, <-results}
			svc.Store = st
			var created []string
			for _, rr := range responses {
				body := decodeObject(t, rr)
				switch rr.Code {
				case http.StatusCreated:
					created = append(created, body["id"].(string))
				case http.StatusBadRequest:
					params, _ := body["params"].(map[string]any)
					if body["code"] != PlanLimitCode || params["plan"] != tc.plan || (tc.limit > 0 && params["limit"] != float64(tc.limit)) {
						t.Errorf("REST plan refusal = %v", body)
					}
				default:
					t.Errorf("unexpected create HTTP %d", rr.Code)
				}
			}
			wantCreated := min(tc.limit, 1)
			if len(created) != wantCreated {
				t.Errorf("created %d, want %d", len(created), wantCreated)
			}
			var count int
			if err := st.Pool.QueryRow(ctx, "SELECT count(*) FROM webhook_endpoints WHERE tenant_id = $1", id).Scan(&count); err != nil || count != tc.limit {
				t.Errorf("stored %d, want %d: %v", count, tc.limit, err)
			}
			rows, err := st.ListAuditEvents(ctx, id, store.AuditFilter{Verbs: []string{"webhooks.Create"}})
			if err != nil || len(rows) != wantCreated {
				t.Fatalf("creation audit count = %d, %v, want %d", len(rows), err, wantCreated)
			}
			if len(rows) == 1 && (rows[0].Outcome != string(core.AuditAllowed) || len(created) != 1 || rows[0].Target != core.WebhookTarget(created[0])) {
				t.Error("creation audit does not identify the successful endpoint")
			}

			if tc.plan == "pro" {
				checkWebhookPlanRefusal(t, ctx, svc)
			}
		})
	}
}

func checkWebhookPlanRefusal(t *testing.T, ctx context.Context, svc *Service) {
	t.Helper()
	result := graphql.Do(graphql.Params{Schema: webhookGraphQLSchema(t, svc), Context: ctx,
		RequestString: `mutation { createWebhookEndpoint(name:"graphql", url:"https://example.com/graphql", eventTypes:[]) { id } }`})
	if len(result.Errors) != 1 {
		t.Fatalf("GraphQL errors = %v", result.Errors)
	}
	if ext := result.Errors[0].Extensions; ext["errorCode"] != PlanLimitCode || ext["plan"] != "pro" || ext["limit"] != 1 {
		t.Errorf("GraphQL plan refusal = %v", ext)
	}
	res, err := webhookMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{
		Name: "create_webhook_endpoint", Arguments: map[string]any{"name": "mcp", "url": "https://example.com/mcp", "enabled": true, "eventTypes": []string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	content, _ := json.Marshal(res.Content)
	if !res.IsError || !strings.Contains(string(content), PlanLimitCode) || !strings.Contains(string(content), "pro plan allows 1") {
		t.Fatalf("MCP create did not return the Pro plan refusal")
	}
}
