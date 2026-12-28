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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// decodeGetMetrics reads get_metrics' Render text: one MetricsResponse.
func decodeGetMetrics(t *testing.T, res *mcp.CallToolResult) renderMetricsResponse {
	t.Helper()
	if res.IsError {
		t.Fatalf("get_metrics: tool error %+v", res.Content)
	}
	if res.StructuredContent != nil {
		t.Fatalf("get_metrics sent structuredContent %v; Render's server sends text only", res.StructuredContent)
	}
	rendertest.AssertRenderMCPResult(t, "get_metrics", res)
	var out renderMetricsResponse
	rendertest.DecodeMCPText(t, res, &out)
	return out
}

// series flattens every metric entry's REST series, in order.
func (r renderMetricsResponse) series() []renderMetricSeries {
	var out []renderMetricSeries
	for _, m := range r.Metrics {
		out = append(out, m.Data...)
	}
	return out
}

// label is a REST series' value for one label field ("" when absent).
func (s renderMetricSeries) label(field string) string {
	for _, l := range s.Labels {
		if l.Field == field {
			return l.Value
		}
	}
	return ""
}

// TestMCPGetMetricsIsRendersMetricsResponse pins get_metrics to Render's MCP
// answer (w4/m378): {resourceId, timeRange, metrics:[{type, data}]}, one entry
// per requested type in the caller's spelling, each data equal to the REST
// endpoint's body for the same read.
func TestMCPGetMetricsIsRendersMetricsResponse(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst))
	cs := mcpSession(t, svc)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"cpu_usage", "memory_usage"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	rendertest.DecodeMCPText(t, res, &top)
	for _, key := range []string{"resourceId", "timeRange", "metrics"} {
		if _, ok := top[key]; !ok {
			t.Errorf("get_metrics text lacks %q: %s", key, rendertest.MCPText(t, res))
		}
	}
	if _, ok := top["series"]; ok {
		t.Errorf("get_metrics text still carries bex's series: %s", rendertest.MCPText(t, res))
	}

	got := decodeGetMetrics(t, res)
	if got.ResourceID != "web" || got.TimeRange != (renderTimeRange{}) {
		t.Errorf("resourceId/timeRange = %q/%+v, want web and the empty window the call left out", got.ResourceID, got.TimeRange)
	}
	if len(got.Metrics) != 2 || got.Metrics[0].Type != "cpu_usage" || got.Metrics[1].Type != "memory_usage" {
		t.Fatalf("metrics = %+v, want cpu_usage then memory_usage", got.Metrics)
	}
	for path, entry := range map[string]renderMetricData{"/v1/metrics/cpu?resource=web": got.Metrics[0], "/v1/metrics/memory?resource=web": got.Metrics[1]} {
		rest := seriesFrom(t, serveREST(svc, path).Body.Bytes())
		if len(rest) == 0 || !reflect.DeepEqual(entry.Data, rest) {
			t.Errorf("%s data = %+v, want REST's %+v", entry.Type, entry.Data, rest)
		}
		for _, s := range entry.Data {
			if s.label(LabelMetric) != "" {
				t.Errorf("%s series carries bex's metric label: %+v", entry.Type, s.Labels)
			}
		}
	}

	windowed, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"cpu_usage"},
		"startTime": "2026-07-01T00:00:00Z", "endTime": "2026-07-01T01:00:00Z",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if tr := decodeGetMetrics(t, windowed).TimeRange; tr.Start != "2026-07-01T00:00:00Z" || tr.End != "2026-07-01T01:00:00Z" {
		t.Errorf("timeRange = %+v, want the caller's window echoed", tr)
	}
}

// TestMCPGetMetricsLegacyResourceArrayAnswersOnePerResource: bex's legacy
// multi-id resource array gets one MetricsResponse per resource, in order.
func TestMCPGetMetricsLegacyResourceArrayAnswersOnePerResource(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5},
	}), nil, sampleApp("web"), sampleApp("api"), podWithLimits(webInst))
	cs := mcpSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web", "api"}, "metricTypes": []string{"cpu_usage"},
	}})
	if err != nil || res.IsError {
		t.Fatalf("get_metrics: %v %+v", err, res)
	}
	var got []renderMetricsResponse
	rendertest.DecodeMCPText(t, res, &got)
	if len(got) != 2 || got[0].ResourceID != "web" || got[1].ResourceID != "api" {
		t.Fatalf("get_metrics = %+v, want one response for web, then api", got)
	}
}

// TestMCPGetMetricsStatusCodeBreakdownIsRESTs: aggregateHttpRequestCountsBy
// statusCode labels each series statusCode, as REST's aggregateBy does, never
// the sources' code, and the data equals REST's body.
func TestMCPGetMetricsStatusCodeBreakdownIsRESTs(t *testing.T) {
	svc := newService(nil, groupedRequestSource(t), sampleApp("web"), podFor("web", webInst))
	cs := mcpSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "statusCode",
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeGetMetrics(t, res)
	rest := seriesFrom(t, serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=statusCode").Body.Bytes())
	if len(got.Metrics) != 1 || len(rest) != 3 || !reflect.DeepEqual(got.Metrics[0].Data, rest) {
		t.Fatalf("MCP data = %+v, want REST's %+v", got.Metrics, rest)
	}
	for _, s := range got.series() {
		if s.label("statusCode") == "" || s.label("code") != "" {
			t.Errorf("series labels = %+v, want statusCode and no code", s.Labels)
		}
	}
}

// breakdownSource answers every request read, count or latency, in the shape
// its group-by asks for (one series per status code or host, else one total),
// and records each read it is asked for.
func breakdownSource(asked *[]RequestMetricsRequest) RequestMetricsSource {
	return func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		*asked = append(*asked, req)
		point := []MetricPoint{{Timestamp: "2026-09-14T19:56:00Z", Value: 1}}
		var out []MetricSeries
		switch req.GroupBy {
		case groupByStatus:
			for _, code := range []string{"200", "500"} {
				out = append(out, MetricSeries{Labels: map[string]string{sourceStatusCodeLabel: code}, Points: point})
			}
		case groupByHost:
			for _, host := range []string{"a.example", "b.example"} {
				out = append(out, MetricSeries{Labels: map[string]string{groupByHost: host}, Points: point})
			}
		default:
			out = append(out, MetricSeries{Labels: map[string]string{}, Points: point})
		}
		return out, nil
	}
}

// TestMCPGetMetricsScopesEachArgumentToRendersReads (w3/096): Render's MCP
// server sends aggregateHttpRequestCountsBy to its request-count read only, and
// httpHost/httpPath to its request-count and latency reads only
// (render-mcp-server pkg/metrics/repo.go, commit c6b8bb1). A call that also asks
// for cpu, memory and latency therefore breaks down http_request_count alone,
// and every other type answers what it answers alone. REST reads one metric per
// request and keeps refusing the breakdown and the filters by name elsewhere.
func TestMCPGetMetricsScopesEachArgumentToRendersReads(t *testing.T) {
	mixedTypes := []string{"cpu_usage", "memory_usage", "http_request_count", "http_latency"}
	newSvc := func() (*Service, *[]RequestMetricsRequest) {
		var asked []RequestMetricsRequest
		svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
			webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
		}), breakdownSource(&asked), sampleApp("web"), podWithLimits(webInst))
		svc.RequestLogMetrics = breakdownSource(&asked)
		return svc, &asked
	}
	call := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) renderMetricsResponse {
		t.Helper()
		args["resourceId"] = "web"
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return decodeGetMetrics(t, res)
	}
	// alone is each type's answer in a call that names it and nothing else.
	alone := func(t *testing.T, cs *mcp.ClientSession, metricType string) []renderMetricSeries {
		t.Helper()
		return call(t, cs, map[string]any{"metricTypes": []string{metricType}}).Metrics[0].Data
	}

	for _, by := range []string{"host", "statusCode"} {
		t.Run("aggregateHttpRequestCountsBy="+by, func(t *testing.T) {
			svc, asked := newSvc()
			cs := mcpSession(t, svc)
			got := call(t, cs, map[string]any{"metricTypes": mixedTypes, "aggregateHttpRequestCountsBy": by})
			if len(got.Metrics) != len(mixedTypes) {
				t.Fatalf("metrics = %+v, want one entry per type", got.Metrics)
			}
			for _, req := range *asked {
				want := groupByStatusHost // the plain read's (w6/480)
				if req.Metric == MetricHTTPRequests {
					want = map[string]string{"host": groupByHost, "statusCode": groupByStatus}[by]
				}
				if req.GroupBy != want {
					t.Errorf("%s read carried GroupBy %q, want %q; the argument reaches the request count alone", req.Metric, req.GroupBy, want)
				}
			}
			rest := seriesFrom(t, serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy="+by).Body.Bytes())
			if len(rest) != 2 || !reflect.DeepEqual(got.Metrics[2].Data, rest) {
				t.Errorf("http_request_count = %+v, want REST's breakdown %+v", got.Metrics[2].Data, rest)
			}
			for _, i := range []int{0, 1, 3} {
				if want := alone(t, cs, mixedTypes[i]); len(want) == 0 || !reflect.DeepEqual(got.Metrics[i].Data, want) {
					t.Errorf("%s = %+v, want its answer alone %+v", mixedTypes[i], got.Metrics[i].Data, want)
				}
			}
		})
	}

	t.Run("httpHost and httpPath", func(t *testing.T) {
		svc, asked := newSvc()
		cs := mcpSession(t, svc)
		got := call(t, cs, map[string]any{"metricTypes": mixedTypes, "httpHost": "a.example", "httpPath": "/x"})
		filtered := map[string]bool{}
		for _, req := range *asked {
			if reflect.DeepEqual(req.Hosts, []string{"a.example"}) && reflect.DeepEqual(req.Paths, []string{"/x"}) {
				filtered[req.Metric] = true
			}
		}
		if !filtered[MetricHTTPRequests] || !filtered[MetricHTTPLatency] {
			t.Errorf("filtered reads = %v, want the request count and the latency", filtered)
		}
		for _, i := range []int{0, 1} {
			if want := alone(t, cs, mixedTypes[i]); len(want) == 0 || !reflect.DeepEqual(got.Metrics[i].Data, want) {
				t.Errorf("%s = %+v, want its answer alone %+v", mixedTypes[i], got.Metrics[i].Data, want)
			}
		}
	})

	t.Run("REST still refuses them on cpu", func(t *testing.T) {
		svc, _ := newSvc()
		for _, query := range []string{"aggregateBy=host", "host=a.example", "path=/x"} {
			if rec := serveREST(svc, "/v1/metrics/cpu?resource=web&"+query); rec.Code != http.StatusBadRequest {
				t.Errorf("REST cpu %s = %d %s, want 400", query, rec.Code, rec.Body)
			}
		}
		// Render's REST http-latency takes aggregateBy=host (w6/351).
		if rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0.95&aggregateBy=host"); rec.Code != http.StatusOK {
			t.Errorf("REST latency aggregateBy=host = %d %s, want 200", rec.Code, rec.Body)
		}
	})
}

// TestMCPGetMetricsRejectsEmptyMetricTypes guards w5/200: empty metricTypes: []
// previously skipped the per-metric read loop, bypassing resource authorization
// and returning 200 {metrics: []} instead of Render's "at least one metric type
// must be specified" refusal. Unknown metric types on a foreign resource must
// still be denied by resource authorization rather than leaking or bypassing it.
func TestMCPGetMetricsRejectsEmptyMetricTypes(t *testing.T) {
	ownApp := sampleApp("web")
	ownApp.Labels = map[string]string{core.LabelTenant: "tea-own", core.LabelAppID: "srv-own"}
	foreignApp := sampleApp("foreign")
	foreignApp.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-foreign"}

	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5},
	}), nil, ownApp, foreignApp, podWithLimits(webInst))
	svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject("tea-own"): true}}
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-own", members: map[string]bool{"tea-own": true}}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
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
	t.Cleanup(func() { _ = cs.Close() })

	callErrText := func(t *testing.T, tool string, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s %v: protocol error: %v", tool, args, err)
		}
		if !res.IsError {
			t.Fatalf("%s %v: want tool error (isError=true), got success %+v", tool, args, res.Content)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return sb.String()
	}

	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
	}{
		{name: "authorized resource", tool: "get_metrics", args: map[string]any{"resourceId": "srv-own", "metricTypes": []string{}}},
		{name: "unauthorized foreign resource", tool: "get_metrics", args: map[string]any{"resourceId": "srv-foreign", "metricTypes": []string{}}},
		{name: "nonexistent resource", tool: "get_metrics", args: map[string]any{"resourceId": "srv-doesnotexist", "metricTypes": []string{}}},
		{name: "datastore metrics empty list", tool: "get_datastore_metrics", args: map[string]any{"resourceId": "dpg-doesnotexist", "metricTypes": []string{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Render's sentence alone, with no "bad request: " (w5/207).
			if got, want := callErrText(t, tc.tool, tc.args), "at least one metric type must be specified"; got != want {
				t.Errorf("%s error = %q, want %q", tc.tool, got, want)
			}
		})
	}

	// Render's handler judges the metric types before it reads anything (w6/329).
	t.Run("unknown metric on foreign resource answers the metric refusal", func(t *testing.T) {
		got := callErrText(t, "get_metrics", map[string]any{"resourceId": "srv-foreign", "metricTypes": []string{"not_a_metric"}})
		if !strings.Contains(got, "invalid metric type") {
			t.Errorf("unknown metric on foreign resource = %q, want the metric refusal", got)
		}
	})

	t.Run("unknown metric on authorized resource fails cleanly", func(t *testing.T) {
		got := callErrText(t, "get_metrics", map[string]any{"resourceId": "srv-own", "metricTypes": []string{"not_a_metric"}})
		const want = "invalid metric type: not_a_metric. Must be one of: cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage"
		if got != want {
			t.Errorf("unknown metric on own resource = %q, want %q", got, want)
		}
	})
}

// TestMCPGetMetricsRenderRefusalSentences guards w9/m799/t004 (w31/517):
// unknown metricTypes and out-of-range httpLatencyQuantile emit Render's exact
// bare sentences after resource authorization (for services and datastores),
// foreign resources still fail authorization first, legacy aliases stay valid,
// and REST keeps its own 400 text.
func TestMCPGetMetricsRenderRefusalSentences(t *testing.T) {
	ownApp := sampleApp("web")
	ownApp.Labels = map[string]string{core.LabelTenant: "tea-own", core.LabelAppID: "srv-own"}
	foreignApp := sampleApp("foreign")
	foreignApp.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-foreign"}
	const ownDBID = "dpg-c185th5c2rvvnhbfiltg"
	const foreignDBID = "dpg-c185th5c2rvvnhbfilth"
	ownDB := sampleDatabase(ownDBID, false)
	ownDB.Labels = map[string]string{core.LabelTenant: "tea-own"}
	foreignDB := sampleDatabase(foreignDBID, false)
	foreignDB.Labels = map[string]string{core.LabelTenant: "tea-other"}

	reqSrc := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: "requests", Points: []MetricPoint{{Value: 1}}}}, nil
	}
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 1024},
	}), reqSrc, ownApp, foreignApp, ownDB, foreignDB, podWithLimits(webInst))
	svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject("tea-own"): true}}
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-own", members: map[string]bool{"tea-own": true}}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	callErr := func(t *testing.T, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil {
			t.Fatalf("protocol error: %v", err)
		}
		if !res.IsError {
			t.Fatalf("get_metrics %v succeeded (%+v), want error", args, res.Content)
		}
		return rendertest.MCPText(t, res)
	}

	const wantUnknown = "invalid metric type: bogus_metric. Must be one of: cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage"
	for _, resID := range []string{"srv-own", ownDBID} {
		t.Run("unknown metric "+resID, func(t *testing.T) {
			if got := callErr(t, map[string]any{"resourceId": resID, "metricTypes": []string{"bogus_metric"}}); got != wantUnknown {
				t.Errorf("got %q, want %q", got, wantUnknown)
			}
		})
	}

	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{
			name: "service latency > 1",
			args: map[string]any{"resourceId": "srv-own", "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 1.5},
			want: "invalid httpLatencyQuantile: 1.500000. Must be between 0.0 and 1.0",
		},
		{
			name: "service cpu < 0",
			args: map[string]any{"resourceId": "srv-own", "metricTypes": []string{"cpu_usage"}, "httpLatencyQuantile": -0.1},
			want: "invalid httpLatencyQuantile: -0.100000. Must be between 0.0 and 1.0",
		},
		{
			name: "datastore cpu > 1",
			args: map[string]any{"resourceId": ownDBID, "metricTypes": []string{"cpu_usage"}, "httpLatencyQuantile": 1.5},
			want: "invalid httpLatencyQuantile: 1.500000. Must be between 0.0 and 1.0",
		},
		{
			name: "datastore active_connections < 0",
			args: map[string]any{"resourceId": ownDBID, "metricTypes": []string{"active_connections"}, "httpLatencyQuantile": -0.1},
			want: "invalid httpLatencyQuantile: -0.100000. Must be between 0.0 and 1.0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := callErr(t, tc.args); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}

	// A resource the caller may not read answers the same sentences: Render's
	// handler judges these arguments before it reads anything (w6/329).
	for _, tc := range []struct {
		name, want string
		args       map[string]any
	}{
		{"foreign service unknown metric", "invalid metric type: bogus_metric", map[string]any{"resourceId": "srv-foreign", "metricTypes": []string{"bogus_metric"}}},
		{"foreign service bad quantile", "invalid httpLatencyQuantile: 1.500000", map[string]any{"resourceId": "srv-foreign", "metricTypes": []string{"cpu_usage"}, "httpLatencyQuantile": 1.5}},
		{"foreign datastore unknown metric", "invalid metric type: bogus_metric", map[string]any{"resourceId": foreignDBID, "metricTypes": []string{"bogus_metric"}}},
		{"foreign datastore bad quantile", "invalid httpLatencyQuantile: 1.500000", map[string]any{"resourceId": foreignDBID, "metricTypes": []string{"cpu_usage"}, "httpLatencyQuantile": 1.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := callErr(t, tc.args); !strings.HasPrefix(got, tc.want) {
				t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}

	// Legacy bex aliases stay valid.
	for _, alias := range []string{MetricCPU, MetricMemory, MetricHTTPRequests, MetricBandwidth} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
			"resourceId": "srv-own", "metricTypes": []string{alias},
		}})
		if err != nil || res.IsError {
			t.Errorf("legacy alias %q = %+v, %v; want success", alias, res, err)
		}
	}

	// REST answers a foreign resource's bad quantile with the authorized
	// caller's 400 text, as Render's REST read judges it first (w6/329).
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/metrics/http-latency?resource=srv-own&quantile=1.5", nil).WithContext(ctx))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"quantile must be between 0 and 1"`) {
		t.Errorf("authorized REST quantile=1.5 = %d %s, want REST 400 text", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/metrics/http-latency?resource=srv-foreign&quantile=1.5", nil).WithContext(ctx))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"quantile must be between 0 and 1"`) {
		t.Errorf("foreign REST quantile=1.5 = %d %s, want REST 400 text", rec.Code, rec.Body)
	}
}

// TestMCPGetMetricsMultiMetricMixedProject pins w9/m800/t002 (w31/425):
// project/environment-scoped multi-metric get_metrics computes a union
// resource-type predicate and skips inapplicable (resource, metricType) pairs
// on a mixed-kind project while still refusing unknown metricTypes (after
// scope authorization) and explicit incompatible resourceId calls.
func TestMCPGetMetricsMultiMetricMixedProject(t *testing.T) {
	const (
		ws      = "tea-mixed"
		prjID   = "prj-mixed"
		webID   = "srv-web11111111111111111"
		siteID  = "srv-site1111111111111111"
		pgID    = "dpg-pg111111111111111111"
		kvID    = "red-kv111111111111111111"
		webName = "mixed-web"
	)
	web := sampleApp(webName)
	web.Namespace = ws
	web.Labels = map[string]string{core.LabelTenant: ws, core.LabelAppID: webID}
	web.Spec.Type = appv1alpha1.TypeWebService

	site := sampleApp("mixed-site")
	site.Namespace = ws
	site.Labels = map[string]string{core.LabelTenant: ws, core.LabelAppID: siteID}
	site.Spec.Type = appv1alpha1.TypeStaticSite

	pg := sampleDatabase(pgID, false)
	pg.Namespace = ws
	pg.Labels = map[string]string{core.LabelTenant: ws}

	kv := sampleKeyValue(kvID)
	kv.Namespace = ws
	kv.Labels = map[string]string{core.LabelTenant: ws}

	resourceSrc := func(_ context.Context, _, app string) ([]PodResourceUsage, error) {
		return []PodResourceUsage{{Pod: app + "-0", CPUCores: 0.25, MemoryBytes: 128 << 20}}, nil
	}
	requestSrc := func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: "requests", Points: []MetricPoint{{Value: 5}}}}, nil
	}
	svc := newService(resourceSrc, requestSrc, web, site, pg, kv)
	svc.Workspace = multiWorkspaceResolver{defaultTenant: ws, members: map[string]bool{ws: true}}
	svc.DatastoreResource = func(_ context.Context, _ DatastoreResourceRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: "cpu", Points: []MetricPoint{{Value: 0.1}}}}, nil
	}
	svc.DBConnections = func(_ context.Context, _ DBConnectionsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: "connections", Points: []MetricPoint{{Value: 3}}}}, nil
	}
	svc.KeyValueStats = func(_ context.Context, _ KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: "connections", Points: []MetricPoint{{Value: 2}}}}, nil
	}
	svc.Projects = fakeProjects{
		workspace: ws,
		resources: []savedsearch.Resource{
			{ID: webID, Name: webName, Type: appv1alpha1.TypeWebService, Region: "frankfurt"},
			{ID: siteID, Name: "mixed-site", Type: appv1alpha1.TypeStaticSite},
			{ID: pgID, Name: pgID, Type: savedsearch.KindPostgres, Region: "frankfurt"},
			{ID: kvID, Name: kvID, Type: savedsearch.KindKeyValue, Region: "frankfurt"},
		},
	}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	callScoped := func(t *testing.T, metricTypes []string) map[string][]string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "get_metrics",
			Arguments: map[string]any{
				"project":     prjID,
				"metricTypes": metricTypes,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("get_metrics(%v) = err %v text %q", metricTypes, err, rendertest.MCPText(t, res))
		}
		var list []renderMetricsResponse
		rendertest.DecodeMCPText(t, res, &list)
		got := make(map[string][]string, len(list))
		for _, item := range list {
			types := make([]string, len(item.Metrics))
			for i, m := range item.Metrics {
				types[i] = m.Type
			}
			got[item.ResourceID] = types
		}
		return got
	}

	t.Run("cpu_usage + http_request_count", func(t *testing.T) {
		got := callScoped(t, []string{"cpu_usage", "http_request_count"})
		want := map[string][]string{
			webID:  {"cpu_usage", "http_request_count"},
			siteID: {"http_request_count"},
			pgID:   {"cpu_usage"},
			kvID:   {"cpu_usage"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("cpu_usage + active_connections", func(t *testing.T) {
		got := callScoped(t, []string{"cpu_usage", "active_connections"})
		want := map[string][]string{
			webID: {"cpu_usage"},
			pgID:  {"cpu_usage", "active_connections"},
			kvID:  {"cpu_usage", "active_connections"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("cpu_usage + memory_usage omits static_site", func(t *testing.T) {
		got := callScoped(t, []string{"cpu_usage", "memory_usage"})
		want := map[string][]string{
			webID: {"cpu_usage", "memory_usage"},
			pgID:  {"cpu_usage", "memory_usage"},
			kvID:  {"cpu_usage", "memory_usage"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("unknown metricType refused after project authz", func(t *testing.T) {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "get_metrics",
			Arguments: map[string]any{
				"project":     prjID,
				"metricTypes": []string{"cpu_usage", "bogus"},
			},
		})
		if err != nil || !res.IsError {
			t.Fatalf("bogus metricType succeeded: %v %+v", err, res)
		}
		want := "invalid metric type: bogus. Must be one of: " + renderMCPMetricTypesList
		if got := rendertest.MCPText(t, res); got != want {
			t.Errorf("got %q, want %q", got, want)
		}

		// An unknown metricType is refused before an unknown project, as
		// Render's handler judges the types before it reads anything (w6/329).
		res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "get_metrics",
			Arguments: map[string]any{
				"project":     "prj-missing",
				"metricTypes": []string{"cpu_usage", "bogus"},
			},
		})
		if err != nil || !res.IsError || rendertest.MCPText(t, res) != want {
			t.Errorf("missing project with an unknown metricType = %v %q, want %q", err, rendertest.MCPText(t, res), want)
		}
	})

	t.Run("instance_count counts a datastore's instances beside a service's", func(t *testing.T) {
		got := callScoped(t, []string{"instance_count"})
		want := map[string][]string{webID: {"instance_count"}, pgID: {"instance_count"}, kvID: {"instance_count"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	// Render's server relays the REST answer, [] for a Postgres's requests
	// (w6/455).
	t.Run("explicit resourceId answers no series of a metric it has none of", func(t *testing.T) {
		for _, args := range []map[string]any{
			{"resourceId": pgID, "metricTypes": []string{"cpu_usage", "http_request_count"}},
			{"project": prjID, "resource": []string{pgID}, "metricTypes": []string{"cpu_usage", "http_request_count"}},
		} {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
			if err != nil || res.IsError || !strings.Contains(rendertest.MCPText(t, res), `{"type":"http_request_count","data":[]}`) {
				t.Errorf("explicit %v = %v %q, want http_request_count's data empty", args, err, rendertest.MCPText(t, res))
			}
		}
	})
}
