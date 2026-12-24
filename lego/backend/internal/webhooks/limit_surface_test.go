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
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the pagination limit contract of the webhook
// delivery list across GraphQL and MCP (matching REST's OpenAPI limitParam
// 1..100 check): omitted keeps the default page, valid 1..100 pages as asked,
// and out-of-range values (<= 0 or > 100) fail with ErrBadRequest.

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

func TestOutOfRangeDeliveryLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc, endpointID := seedThreeDeliveries(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client := webhookMCPClient(t, ctx, svc)

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ webhookDeliveries(endpointId: %q, limit: %d) { id } }`, endpointID, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		mcpRes, err := client.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_webhook_deliveries",
			Arguments: map[string]any{"id": endpointID, "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(mcpRes.Content)
		if !mcpRes.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP limit=%d isErr=%v content=%s, want %q", bad, mcpRes.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	if got := countGraphQLDeliveries(t, svc, endpointID, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d deliveries, want 1", got)
	}
	if got := countMCPDeliveries(t, svc, map[string]any{"id": endpointID, "limit": 1}); got != 1 {
		t.Errorf("MCP limit 1 returned %d deliveries, want 1", got)
	}
	if got := countGraphQLDeliveries(t, svc, endpointID, `, limit: 100`); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d deliveries, want 3", got)
	}
	if got := countMCPDeliveries(t, svc, map[string]any{"id": endpointID, "limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d deliveries, want 3", got)
	}
	// A zero is every delivery up to the first 1000, as REST reads it
	// (core.ZeroFirstThousand, w6/m1164).
	if got := countRESTDeliveries(t, svc, endpointID, "?limit=0"); got != 3 {
		t.Errorf("REST limit=0 returned %d deliveries, want 3", got)
	}
	if got := countGraphQLDeliveries(t, svc, endpointID, `, limit: 0`); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d deliveries, want 3", got)
	}
	if got := countMCPDeliveries(t, svc, map[string]any{"id": endpointID, "limit": 0}); got != 3 {
		t.Errorf("MCP limit 0 returned %d deliveries, want 3", got)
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
