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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// deliveries_authz_order_test.go pins the delivery-list authz invariant: an
// endpoint's deliveries read scopes (and authorizes) before judging the
// limit, window or status, the way the deploy and jobs lists do. An
// unauthorized caller naming a bad argument reads the authz refusal, never
// the argument's 400. REST, GraphQL and MCP share the one Service verb, so
// all three adapters scope first.

// denyAllWebhooks refuses every relation on every object: the unauthorized
// caller for these cells. The MCP transport carries no Go context identity
// to the handler, so the MCP cell denies through the checker.
type denyAllWebhooks struct{}

func (denyAllWebhooks) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// deniedDeliveriesService seeds one endpoint with one delivery, then refuses
// every relation: the unauthorized caller for these cells.
func deniedDeliveriesService(t *testing.T) (*Service, string) {
	t.Helper()
	svc, _ := newTestService()
	created, err := svc.Create(context.Background(), CreateRequest{
		Name: "primary", URL: "https://events.example/h",
		EventTypes: []string{TypeDeployEnded}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.Base.Authz = denyAllWebhooks{}
	return svc, created.ID
}

// allowedDeliveriesService is the same endpoint with authorization
// unenforced, so the rejection under test can only come from the argument's
// own guard.
func allowedDeliveriesService(t *testing.T) (*Service, string) {
	t.Helper()
	svc, _ := newTestService()
	created, err := svc.Create(context.Background(), CreateRequest{
		Name: "primary", URL: "https://events.example/h",
		EventTypes: []string{TypeDeployEnded}, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, created.ID
}

// TestDeliveriesScopeBeforeJudgingArguments is the invariant through all
// three surfaces: denied + bad argument => the authz refusal, never the
// argument's 400.
func TestDeliveriesScopeBeforeJudgingArguments(t *testing.T) {
	svc, id := deniedDeliveriesService(t)
	ctx := context.Background()

	if rec := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+id+"/events?sentAfter=yesterday", ""); rec.Code == http.StatusBadRequest {
		t.Errorf("denied REST events(bad sentAfter) = 400, want the authz refusal, not the argument's")
	}
	if rec := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+id+"/events?status=bogus", ""); rec.Code == http.StatusBadRequest {
		t.Errorf("denied REST events(bad status) = 400, want the authz refusal, not the argument's")
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`, limit: -1`, `, sentAfter: "yesterday"`, `, status: "bogus"`} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `{ webhookDeliveries(endpointId: "` + id + `"` + args + `) { id } }`,
		})
		if len(res.Errors) == 0 {
			t.Fatalf("denied webhookDeliveries(%s): want an error, got none", args)
		}
		if msg := res.Errors[0].Message; strings.Contains(msg, "limit must be") || strings.Contains(msg, "sentAfter") || strings.Contains(msg, "sentBefore") || strings.Contains(msg, "status must be") {
			t.Errorf("denied webhookDeliveries(%s) error = %q, want the authz refusal, not the argument's", args, msg)
		}
	}

	cs := webhookMCPClient(t, ctx, svc)
	for _, args := range []map[string]any{
		{"id": id, "limit": -1},
		{"id": id, "sentAfter": "yesterday"},
		{"id": id, "status": "bogus"},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_webhook_deliveries", Arguments: args})
		if msg := mcpCallText(res, err); !strings.Contains(msg, "forbidden") && !strings.Contains(msg, "not found") {
			t.Errorf("denied list_webhook_deliveries(%v) = %q, want the authz refusal, not the argument's", args, msg)
		}
	}

	// Control: the same caller with valid arguments is still refused.
	if rec := webhookREST(t, svc, http.MethodGet, "/v1/webhooks/"+id+"/events", ""); rec.Code < 400 {
		t.Errorf("denied valid REST events = %d, want a refusal", rec.Code)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	allowed, allowedID := allowedDeliveriesService(t)
	if rec := webhookREST(t, allowed, http.MethodGet, "/v1/webhooks/"+allowedID+"/events?sentAfter=yesterday", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized REST events(bad sentAfter) = %d %s, want 400", rec.Code, rec.Body.String())
	}
	if rec := webhookREST(t, allowed, http.MethodGet, "/v1/webhooks/"+allowedID+"/events?status=bogus", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized REST events(bad status) = %d %s, want 400", rec.Code, rec.Body.String())
	}
}

func mcpCallText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return "isError: " + sb.String()
	}
	return sb.String()
}
