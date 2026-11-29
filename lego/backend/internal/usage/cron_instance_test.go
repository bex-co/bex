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

package usage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w4/m715 t006: REST GET /v1/usage, GraphQL usage, and MCP get_usage return
// identical totals, units, rates, and costs for cron_instance_seconds beside
// pre-cutover instance_seconds and cron_minimum_microusd.
func TestCronInstanceAcrossAdapters(t *testing.T) {
	cutover := pricing.Default.CronBilledFrom()
	if cutover.IsZero() {
		t.Fatal("the price sheet has no cronJob.billedFrom")
	}
	st := newMemUsageStore()
	put := func(id, kind, tier string, at time.Time, quantity int64) {
		t.Helper()
		if err := st.UpsertUsageHourly(context.Background(), store.HourlyRow{
			WorkspaceID: "tea-cron", ServiceID: id, ResourceKind: store.ResourceKindService,
			Kind: kind, Tier: tier, WindowStart: at, Quantity: quantity,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Transition-style month with pre-cutover instance_seconds, post-cutover
	// cron_instance_seconds, and a cron_minimum_microusd top-up row.
	put("crn-nightly", store.UsageKindInstanceSeconds, "standard", cutover, 3600)                    // 1.00 hr × $0.02397/hr = $0.02
	put("crn-nightly", store.UsageKindCronInstanceSeconds, "standard", cutover.Add(time.Hour), 6000) // 100.00 min × $0.000406/min = $0.04
	put("crn-nightly", store.UsageKindCronMinimumMicroUSD, "", cutover.Add(2*time.Hour), 635_427)    // $0.64 top-up

	svc := svcWithTenant(st, "tea-cron")
	svc.Base.Clock = clockAt(cutover.Add(12 * time.Hour))
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice"})

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/usage", nil).WithContext(ctx))
	if w.Code != http.StatusOK {
		t.Fatalf("REST: status %d: %s", w.Code, w.Body.String())
	}
	var rest usageResponse
	if err := json.NewDecoder(w.Body).Decode(&rest); err != nil {
		t.Fatal(err)
	}
	type line struct{ kind, tier, unit, rate, quantity, cost string }
	wantLines := []line{
		{store.UsageKindCronInstanceSeconds, "standard", "min", "0.000406", "100.00", "0.04"},
		{store.UsageKindCronMinimumMicroUSD, "", "USD", "1.00", "0.635", "0.64"},
		{store.UsageKindInstanceSeconds, "standard", "hr", "0.02397", "1.00", "0.02"},
	}
	var restLines []line
	for _, r := range rest.EstimatedCost.Resources {
		for _, c := range r.Charges {
			restLines = append(restLines, line{c.Kind, c.Tier, c.Unit, c.RateUSD, c.Quantity, c.CostUSD})
		}
	}
	if !reflect.DeepEqual(restLines, wantLines) {
		t.Fatalf("REST charge lines = %+v, want %+v", restLines, wantLines)
	}
	if rest.EstimatedCost.TotalUSD != "0.70" {
		t.Errorf("REST total = %s, want 0.70", rest.EstimatedCost.TotalUSD)
	}

	schema, err := buildTestSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ usage {
		estimatedCost { totalUsd resources { serviceId charges { kind tier unit rateUsd quantity costUsd } } } } }`})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", gql.Errors)
	}
	est := gql.Data.(map[string]any)["usage"].(map[string]any)["estimatedCost"].(map[string]any)
	if est["totalUsd"] != rest.EstimatedCost.TotalUSD {
		t.Errorf("GraphQL totalUsd = %v, want %s", est["totalUsd"], rest.EstimatedCost.TotalUSD)
	}
	var gqlLines []line
	for _, rawRes := range est["resources"].([]any) {
		r := rawRes.(map[string]any)
		for _, raw := range r["charges"].([]any) {
			c := raw.(map[string]any)
			gqlLines = append(gqlLines, line{c["kind"].(string), c["tier"].(string), c["unit"].(string),
				c["rateUsd"].(string), c["quantity"].(string), c["costUsd"].(string)})
		}
	}
	if !reflect.DeepEqual(gqlLines, wantLines) {
		t.Errorf("GraphQL charge lines = %+v, want REST's %+v", gqlLines, wantLines)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "usage-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "usage-test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	result, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_usage"})
	if err != nil || result.IsError {
		t.Fatalf("MCP get_usage: err=%v result=%+v", err, result)
	}
	rawMCP, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var viaMCP usageResponse
	if err := json.Unmarshal(rawMCP, &viaMCP); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viaMCP.EstimatedCost, rest.EstimatedCost) || !reflect.DeepEqual(viaMCP.Services, rest.Services) {
		t.Errorf("MCP differs from REST:\nREST: %+v %+v\nMCP: %+v %+v", rest.Services, rest.EstimatedCost, viaMCP.Services, viaMCP.EstimatedCost)
	}
}
