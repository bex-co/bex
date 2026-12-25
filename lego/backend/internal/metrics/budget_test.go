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

package metrics

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// codex r7 #13 / w4/029 #14 — the window is judged in the SHARED service,
// and every adapter checks the same fan-out budget before its read loop (the
// resource/metric arrays exist only adapter-side), so REST, GraphQL, and MCP
// reject the same bad request identically, before any Prometheus/Loki work.
// A window longer than MaxQueryHours is clamped, not refused (w6/m869,
// long_window_test.go).

const (
	budgetWindowStart = "2026-01-01T02:00:01Z"
	budgetWindowEnd   = "2026-01-01T00:00:00Z" // inverted
)

// round-5 finding 2: window ÷ resolution is capped so a 1s step across the full
// query window cannot force millions of per-series backend evaluation points.
func TestCheckPointBudget(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	over := start.Add(time.Duration(maxPointsPerSeries+1) * time.Second)
	if err := checkPointBudget(start, over, time.Second); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("over-budget (1s step): want ErrBadRequest, got %v", err)
	}
	at := start.Add(time.Duration(maxPointsPerSeries) * time.Second)
	if err := checkPointBudget(start, at, time.Second); err != nil {
		t.Fatalf("at-budget must pass, got %v", err)
	}
	// A wide (30-day) window stays in budget at a coarse resolution.
	wide := start.Add(720 * time.Hour)
	if err := checkPointBudget(start, wide, 5*time.Minute); err != nil {
		t.Fatalf("30d @ 5m (8640 pts) must pass, got %v", err)
	}
}

// budgetService builds a Service whose sources fail the test if any backend
// read happens — every case below must be refused before backend work.
func budgetService(t *testing.T, objs ...client.Object) *Service {
	t.Helper()
	svc := newService(
		func(_ context.Context, _, _ string) ([]PodResourceUsage, error) {
			t.Error("resource source consulted for an over-budget request")
			return nil, nil
		},
		func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
			t.Error("request source consulted for an over-budget request")
			return nil, nil
		},
		append([]client.Object{sampleApp("web"), sampleDatabase("db", false)}, objs...)...)
	svc.DiskUsage = func(_ context.Context, _ DiskUsageRequest) ([]MetricSeries, error) {
		t.Error("disk source consulted for an over-budget request")
		return nil, nil
	}
	return svc
}

func mcpSession(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("MCP server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("MCP client connect: %v", err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func TestInvertedWindowRefusedAcrossAllAdapters(t *testing.T) {
	svc := budgetService(t)
	start, _ := time.Parse(time.RFC3339, budgetWindowStart)
	end, _ := time.Parse(time.RFC3339, budgetWindowEnd)

	// Service (the shared seam every adapter calls).
	if _, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Start: start, End: end}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("Metrics inverted-window error = %v, want ErrBadRequest", err)
	}
	// The datastore sibling authorizes the resource first and still refuses an
	// inverted window before touching any backend; a nonexistent resource gets
	// ErrNotFound instead of ErrBadRequest.
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "db", Metric: MetricDisk, Start: start, End: end}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("DatastoreMetrics inverted-window error = %v, want ErrBadRequest", err)
	}
	if _, err := svc.DatastoreMetrics(context.Background(), DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "db-missing", Metric: MetricDisk, Start: start, End: end}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("DatastoreMetrics nonexistent + inverted-window error = %v, want ErrNotFound", err)
	}

	// REST.
	rec := serveREST(svc, "/v1/metrics/cpu?resource=web&startTime="+budgetWindowStart+"&endTime="+url.QueryEscape(budgetWindowEnd))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "end time must be after start time") {
		t.Errorf("REST inverted window = %d %q, want 400 with a range message", rec.Code, rec.Body.String())
	}

	// GraphQL.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU", start: "` + budgetWindowStart + `", end: "` + budgetWindowEnd + `"}) { series { unit } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "end time must be after start time") {
		t.Errorf("GraphQL inverted-window errors = %v, want a range refusal", res.Errors)
	}

	// MCP.
	cs := mcpSession(t, svc)
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web"}, "metricTypes": []string{MetricCPU},
		"startTime": budgetWindowStart, "endTime": budgetWindowEnd,
	}})
	if err != nil || !result.IsError {
		t.Errorf("MCP inverted window = err %v isError %v, want a tool error", err, result != nil && result.IsError)
	}
}

func TestMetricsFanOutBudget(t *testing.T) {
	// 51 services, each found and counted once, one past Render's cap of 50.
	overCap, apps := distinctApps(maxMetricResources + 1)
	svc := budgetService(t, apps...)

	// REST: > 50 resources hits Render's too_many_resources cap (50).
	v := url.Values{"resource": overCap}
	rec := serveREST(svc, "/v1/metrics/cpu?"+v.Encode())
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), TooManyResourcesCode) {
		t.Errorf("REST >50 resources = %d %q, want 400 %s", rec.Code, rec.Body.String(), TooManyResourcesCode)
	}

	// REST: the latency-percentile multiplier counts toward the fan-out budget
	// within the 50-resource cap (11 resources × 10 quantiles = 110 reads > 100).
	v = url.Values{}
	for i := 0; i < 11; i++ {
		v.Add("resource", "web")
	}
	for i := 1; i <= 10; i++ {
		v.Add("quantile", "0."+strings.Repeat("9", i))
	}
	rec = serveREST(svc, "/v1/metrics/http-latency?"+v.Encode())
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "limit") {
		t.Errorf("REST latency-quantile fan-out = %d %q, want 400", rec.Code, rec.Body.String())
	}

	// GraphQL: > 50 resources hits too_many_resources; 11 resources × 10 quantiles hits fan-out.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	overCapValues := `"` + strings.Join(overCap, `","`) + `"`
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: [` + overCapValues + `]}], name: "CPU"}) { series { unit } } }`})
	if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != TooManyResourcesCode {
		t.Errorf("GraphQL >50 resources errors = %v (ext %v), want %s", res.Errors, res.Errors[0].Extensions, TooManyResourcesCode)
	}
	elevenValues := strings.Repeat(`"web",`, 10) + `"web"`
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: [` + elevenValues + `]}], name: "HTTP_LATENCY", parameters: [{quantile:0.1},{quantile:0.2},{quantile:0.3},{quantile:0.4},{quantile:0.5},{quantile:0.6},{quantile:0.7},{quantile:0.8},{quantile:0.9},{quantile:0.99}]}) { series { unit } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "limit") {
		t.Errorf("GraphQL latency-quantile fan-out errors = %v, want a budget refusal", res.Errors)
	}

	// MCP: > 50 resources hits too_many_resources; 11 resources × 10 metricTypes hits fan-out.
	cs := mcpSession(t, svc)
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource":    overCap,
		"metricTypes": []string{MetricCPU},
	}})
	if err != nil || !result.IsError || !strings.Contains(rendertest.MCPText(t, result), TooManyResourcesCode) {
		t.Errorf("MCP >50 resources = err %v result %+v, want %s", err, result, TooManyResourcesCode)
	}

	resources := make([]string, 11)
	for i := range resources {
		resources[i] = "web"
	}
	result, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource":    resources,
		"metricTypes": []string{MetricCPU, MetricMemory, MetricInstanceCount, MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth, MetricCPUTarget, MetricMemoryTarget, MetricCPULimit, MetricMemoryLimit},
	}})
	if err != nil || !result.IsError {
		t.Errorf("MCP fan-out = err %v isError %v, want a tool error", err, result != nil && result.IsError)
	}
}

func TestLatencyQuantileBudget(t *testing.T) {
	svc := budgetService(t)
	quants := make([]float64, maxLatencyQuantiles+1)
	for i := range quants {
		quants[i] = float64(i+1) / float64(len(quants)+1)
	}
	if _, err := svc.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency, Quantiles: quants}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("quantile budget error = %v, want ErrBadRequest", err)
	}
}

// A malformed timestamp must surface as an error on the GraphQL and MCP
// adapters (as it always has on REST), never silently fall back to the
// default window and answer a window the caller did not ask for.
func TestMalformedWindowTimestampRejected(t *testing.T) {
	svc := budgetService(t)

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU", start: "yesterday-ish"}) { series { unit } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "RFC3339") {
		t.Errorf("GraphQL malformed start errors = %v, want an RFC3339 refusal", res.Errors)
	}

	cs := mcpSession(t, svc)
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web"}, "metricTypes": []string{MetricCPU}, "startTime": "yesterday-ish",
	}})
	if err != nil || !result.IsError {
		t.Errorf("MCP malformed start = err %v isError %v, want a tool error", err, result != nil && result.IsError)
	}
}
