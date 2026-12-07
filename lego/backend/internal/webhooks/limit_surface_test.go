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
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the explicit-zero limit contract of the webhook
// delivery list on all three surfaces. An omitted limit keeps the default
// page, but an explicit limit=0 is a degenerate page size and floors at one
// item everywhere — REST's `?limit=0` through core.PageParams.
//
// The GraphQL and MCP adapters used to be presence-blind: a bare
// gqlutil.Int / in.Limit read flowed into DeliveryFilter, whose store-side
// PageLimitOrAbsent answered the default page for an explicit zero,
// disagreeing with REST on the same input. The fake store below honors the
// same cap, so the page sizes under test are the adapters', not the fake's.

func seedThreeDeliveries(t *testing.T) (*Service, string) {
	t.Helper()
	svc, st := newTestService()
	created, err := svc.Create(context.Background(), CreateRequest{
		Name: "primary", URL: "https://events.example/h",
		EventTypes: []string{TypeDeployEnded}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sent := time.Date(2026, 8, 16, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		at := sent.Add(time.Duration(i) * time.Minute)
		st.deliveries[created.ID] = append(st.deliveries[created.ID], store.WebhookAttempt{
			ID: fmt.Sprintf("whd-%d", i), NotificationID: "whd-parent", EndpointID: created.ID,
			EventID: "evt-1", EventType: TypeDeployEnded, ServiceID: "srv-1",
			Status: store.WebhookAttemptDelivered, AttemptNumber: 1, StatusCode: http.StatusOK,
			Payload: `{"type":"deploy_ended"}`, SentAt: &at, CreatedAt: at,
		})
	}
	return svc, created.ID
}

func countRESTDeliveries(t *testing.T, svc *Service, endpointID, query string) int {
	t.Helper()
	rec := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+endpointID+"/events"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET events%s: status %d (%s)", query, rec.Code, rec.Body.String())
	}
	var page []DeliveryView
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode events%s: %v (%s)", query, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLDeliveries(t *testing.T, svc *Service, endpointID, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ webhookDeliveries(endpointId: "` + endpointID + `"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	deliveries, ok := res.Data.(map[string]any)["webhookDeliveries"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(deliveries)
}

func countMCPDeliveries(t *testing.T, svc *Service, args map[string]any) int {
	t.Helper()
	ctx := context.Background()
	client := webhookMCPClient(t, ctx, svc)
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_webhook_deliveries", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_webhook_deliveries(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out listDeliveriesResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_webhook_deliveries(%v): %v", args, err)
	}
	return len(out.Deliveries)
}

func TestExplicitZeroDeliveryLimitAgreesOnEverySurface(t *testing.T) {
	svc, endpointID := seedThreeDeliveries(t)
	if got := countRESTDeliveries(t, svc, endpointID, "?limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d deliveries, want the 1-item floor", got)
	}
	if got := countGraphQLDeliveries(t, svc, endpointID, `, limit: 0`); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d deliveries, want the 1-item floor", got)
	}
	if got := countMCPDeliveries(t, svc, map[string]any{"id": endpointID, "limit": 0}); got != 1 {
		t.Errorf("MCP limit 0 returned %d deliveries, want the 1-item floor", got)
	}
}

func TestOmittedDeliveryLimitKeepsTheDefaultPage(t *testing.T) {
	svc, endpointID := seedThreeDeliveries(t)
	if got := countRESTDeliveries(t, svc, endpointID, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d deliveries, want all 3 in the default page", got)
	}
	if got := countGraphQLDeliveries(t, svc, endpointID, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d deliveries, want all 3 in the default page", got)
	}
	if got := countMCPDeliveries(t, svc, map[string]any{"id": endpointID}); got != 3 {
		t.Errorf("MCP omitted limit returned %d deliveries, want all 3 in the default page", got)
	}
}
