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
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

func TestGetMetricsArgsAliasPolicy(t *testing.T) {
	res := float64(30)
	legacy := float64(60)
	qRender := 0.9
	qLegacy := 0.5
	host, path := "render.example", "/render"

	args := getMetricsArgs{
		Resolution:          &res,
		ResolutionSeconds:   &legacy,
		HTTPLatencyQuantile: &qRender,
		Quantile:            &qLegacy,
		HTTPHost:            &host,
		Host:                "legacy.example",
		HTTPPath:            &path,
		Path:                "/legacy",
	}
	if got, err := args.resolution(); err != nil || got != 30*time.Second {
		t.Errorf("resolution() = %v, %v, want 30s", got, err)
	}
	if args.quantile() != 0.9 {
		t.Errorf("quantile() = %v, want 0.9", args.quantile())
	}
	if scope, _, err := args.read(); err != nil || !slices.Equal(scope.hosts, []string{host}) || !slices.Equal(scope.paths, []string{path}) {
		t.Errorf("host/path = %q/%q, %v, want render spellings", scope.hosts, scope.paths, err)
	}

	legacyOnly := getMetricsArgs{Resource: []string{"a", "b"}, ResolutionSeconds: &legacy, Quantile: &qLegacy, Host: "h", Path: "/p"}
	if got, err := legacyOnly.resolution(); err != nil || got != 60*time.Second || legacyOnly.quantile() != 0.5 {
		t.Errorf("legacy-only merge failed: res=%v err=%v q=%v", got, err, legacyOnly.quantile())
	}
}

func TestParseMCPCPUAggregation(t *testing.T) {
	// AVG is a method, which collapses the series as REST's does; empty is
	// none, as Render's MCP server then sends REST none.
	for in, want := range map[string]string{"": "", "AVG": "AVG", "avg": "AVG", "MAX": "MAX", " min ": "MIN"} {
		got, err := parseMCPCPUAggregation(in)
		if err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	_, err := parseMCPCPUAggregation("p99")
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "cpuUsageAggregationMethod") {
		t.Errorf("p99: %v, want ErrBadRequest naming the parameter", err)
	}
}

func TestRequestGroupBy(t *testing.T) {
	got, err := requestGroupBy("aggregateHttpRequestCountsBy", "statusCode")
	if err != nil || got != "status" {
		t.Fatalf("statusCode = %q, %v; want status", got, err)
	}
	if got, err := requestGroupBy("aggregateHttpRequestCountsBy", "host"); err != nil || got != groupByHost {
		t.Errorf("host = %q, %v; want %q", got, err, groupByHost)
	}
	if _, err := requestGroupBy("aggregateHttpRequestCountsBy", "path"); !errors.Is(err, core.ErrBadRequest) ||
		!strings.Contains(err.Error(), "aggregateHttpRequestCountsBy") {
		t.Errorf("path: %v, want ErrBadRequest naming the parameter", err)
	}
}

func TestMCPGetMetricsRenderSpellings(t *testing.T) {
	var gotApp string
	var gotRes int64
	var gotHost, gotPath, gotGroupBy string
	var gotQuantile float64

	resourceSrc := func(_ context.Context, _, app string) ([]PodResourceUsage, error) {
		gotApp = app
		return []PodResourceUsage{{Pod: app + "-0", CPUCores: 0.1, MemoryBytes: 1024}}, nil
	}
	requestSrc := func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		gotQuantile = req.Quantile
		gotRes = int64(req.Resolution.Seconds())
		gotHost, gotPath, gotGroupBy = "", "", req.GroupBy
		if len(req.Hosts) > 0 {
			gotHost = req.Hosts[0]
		}
		if len(req.Paths) > 0 {
			gotPath = req.Paths[0]
		}
		return []MetricSeries{{Unit: "requests", Points: []MetricPoint{{Value: 1}}}}, nil
	}
	svc := newService(resourceSrc, requestSrc, sampleApp("web"))
	svc.RequestLogMetrics = requestSrc // host/path-filtered path (w5/m58)
	cs := mcpSession(t, svc)
	ctx := context.Background()

	result, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":                "web",
			"resource":                  []string{"ignored-legacy"},
			"metricTypes":               []string{MetricCPU},
			"resolution":                float64(30),
			"resolutionSeconds":         float64(60),
			"cpuUsageAggregationMethod": "AVG",
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("get_metrics resourceId: err=%v result=%+v", err, result)
	}
	if gotApp != "web" {
		t.Errorf("resourceId preference: app=%q, want web", gotApp)
	}

	result, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":                   "web",
			"metricTypes":                  []string{MetricHTTPRequests},
			"resolution":                   float64(30),
			"resolutionSeconds":            float64(60),
			"httpHost":                     "render.example",
			"host":                         "legacy.example",
			"httpPath":                     "/api",
			"path":                         "/legacy",
			"aggregateHttpRequestCountsBy": "statusCode",
		},
	})
	if err != nil || result.IsError {
		raw, _ := json.Marshal(result)
		t.Fatalf("get_metrics http args: err=%v result=%s", err, raw)
	}
	if gotRes != 30 || gotHost != "render.example" || gotPath != "/api" || gotGroupBy != "status" {
		t.Errorf("request merge: res=%d host=%q path=%q groupBy=%q", gotRes, gotHost, gotPath, gotGroupBy)
	}

	result, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":          "web",
			"metricTypes":         []string{MetricHTTPLatency},
			"httpLatencyQuantile": 0.9,
			"quantile":            0.5,
			"resolution":          float64(30),
		},
	})
	if err != nil || result.IsError {
		raw, _ := json.Marshal(result)
		t.Fatalf("get_metrics latency quantile: err=%v result=%s", err, raw)
	}
	if gotQuantile != 0.9 {
		t.Errorf("httpLatencyQuantile preference = %v, want 0.9", gotQuantile)
	}

	result, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":                "web",
			"metricTypes":               []string{MetricCPU},
			"cpuUsageAggregationMethod": "MAX",
		},
	})
	// This fixture serves cpu from the metrics-server snapshot only, which is
	// no refusal: its points collapse as a ranged read's do
	// (TestRESTAggregationMethodCollapsesTheSnapshotSource).
	if err != nil || result.IsError {
		raw, _ := json.Marshal(result)
		t.Fatalf("cpuUsageAggregationMethod=MAX on the snapshot source: err=%v result=%s", err, raw)
	}

	result, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resourceId":                   "web",
			"metricTypes":                  []string{MetricHTTPRequests},
			"aggregateHttpRequestCountsBy": "host",
		},
	})
	if err != nil || result.IsError {
		raw, _ := json.Marshal(result)
		t.Fatalf("aggregateHttpRequestCountsBy=host: err=%v result=%s", err, raw)
	}
	if gotGroupBy != groupByHost {
		t.Errorf("host breakdown reached the source as GroupBy=%q, want %q", gotGroupBy, groupByHost)
	}
}

// TestMCPGetMetricsUnscopedDedupeAndCap pins w9/m800/t001 (w31/521): unscoped
// MCP get_metrics routes through openMetricRead so duplicate resource ids
// execute one read and return one object, > 50 resources return
// too_many_resources with zero backend reads, and missing resourceId /
// metricTypes refusals still fire first with Render's exact sentences.
func TestMCPGetMetricsUnscopedDedupeAndCap(t *testing.T) {
	var reads int
	resourceSrc := func(_ context.Context, _, app string) ([]PodResourceUsage, error) {
		reads++
		return []PodResourceUsage{{Pod: app + "-0", CPUCores: 0.2, MemoryBytes: 1024}}, nil
	}
	over, apps := distinctApps(maxMetricResources + 1)
	svc := newService(resourceSrc, nil, append(apps, sampleApp("web"))...)
	cs := mcpSession(t, svc)
	ctx := context.Background()

	// Duplicate resource ids deduplicate to one response object and one read.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resource":    []string{"web", "web"},
			"metricTypes": []string{"cpu_usage"},
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("duplicate resource get_metrics = err %v result %+v", err, res)
	}
	if reads != 1 {
		t.Errorf("duplicate [web, web] executed %d backend reads, want 1", reads)
	}
	var one renderMetricsResponse
	rendertest.DecodeMCPText(t, res, &one)
	if one.ResourceID != "web" || len(one.Metrics) != 1 || one.Metrics[0].Type != "cpu_usage" {
		t.Errorf("duplicate [web, web] decoded = %+v, want single web cpu_usage response", one)
	}

	// 51 resources, each found and counted once, refuse with
	// too_many_resources before any backend read (w6/418).
	reads = 0
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_metrics",
		Arguments: map[string]any{
			"resource":    over,
			"metricTypes": []string{"cpu_usage"},
		},
	})
	if err != nil || !res.IsError || !strings.Contains(rendertest.MCPText(t, res), TooManyResourcesCode) {
		t.Fatalf("51 resources get_metrics = err %v text %q, want %s", err, rendertest.MCPText(t, res), TooManyResourcesCode)
	}
	if reads != 0 {
		t.Errorf("51 resources executed %d backend reads, want 0", reads)
	}

	// A missing resourceId and missing metricTypes keep Render's exact ordering and wording (w9/m801, w31/510).
	for _, args := range []map[string]any{
		{"metricTypes": []string{"cpu_usage"}},
		{"resource": []string{"   "}, "metricTypes": []string{"cpu_usage"}},
		{"project": "   ", "metricTypes": []string{"cpu_usage"}},
	} {
		res, err = cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_metrics",
			Arguments: args,
		})
		if err != nil || !res.IsError || rendertest.MCPText(t, res) != "resourceId parameter error: required parameter not present: resourceId" {
			t.Errorf("missing resourceId(%v) = %v %q", args, err, rendertest.MCPText(t, res))
		}
	}
	// A blank one is a resource that exists nowhere (w6/527), unless bex's own
	// arguments name what to read, and Render's handler judges the rest of the
	// call first.
	const nowhere = "failed to get metrics: failed to fetch cpu_usage metrics: API returned status 404"
	for _, tc := range []struct {
		args map[string]any
		want string // "" when it reads
	}{
		{map[string]any{"resourceId": ""}, nowhere},
		{map[string]any{"resourceId": "   ", "project": "   ", "resource": []string{" "}}, nowhere},
		{map[string]any{"resourceId": "", "metricTypes": []string{}}, "at least one metric type must be specified"},
		{map[string]any{"resourceId": "", "metricTypes": []string{"cpu_usage", "nope"}}, "invalid metric type: nope. Must be one of: " + renderMCPMetricTypesList},
		{map[string]any{"resourceId": "", "startTime": "x"}, `invalid startTime format, expected RFC3339: parsing time "x" as "2006-01-02T15:04:05Z07:00": cannot parse "x" as "2006"`},
		{map[string]any{"resourceId": "", "resource": []string{"web"}}, ""},
		{map[string]any{"resourceId": "", "resource": []string{"nope"}}, "NOT_FOUND: service not found"},
	} {
		if tc.args["metricTypes"] == nil {
			tc.args["metricTypes"] = []string{"cpu_usage"}
		}
		res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: tc.args})
		if err != nil || res.IsError != (tc.want != "") || tc.want != "" && rendertest.MCPText(t, res) != tc.want {
			t.Errorf("get_metrics %v = %v %q, want %q", tc.args, err, rendertest.MCPText(t, res), tc.want)
		}
	}
	// Padded valid resourceId trims cleanly and succeeds.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resourceId": " web ", "metricTypes": []string{"cpu_usage"}},
	})
	if err != nil || res.IsError {
		t.Errorf("padded resourceId = err %v text %q, want success", err, rendertest.MCPText(t, res))
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resourceId": "web", "metricTypes": []string{}},
	})
	if err != nil || !res.IsError || rendertest.MCPText(t, res) != "at least one metric type must be specified" {
		t.Errorf("empty metricTypes = %v %q", err, rendertest.MCPText(t, res))
	}
}

func TestMCPGetMetricsKeepsApplicableSeries(t *testing.T) {
	const pgID = "dpg-c185th5c2rvvnhbfiltg"
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-a"}
	resourceSrc := func(context.Context, ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Unit: unitCores, Points: []MetricPoint{{Value: 0.1}}}}, nil
	}
	requestSrc := func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		if req.Metric != MetricBandwidth || req.Resolution != time.Minute {
			return nil, errors.New("unexpected source call")
		}
		return []MetricSeries{{Unit: unitBytes, Points: []MetricPoint{{Value: 245}}}}, nil
	}
	svc := newService(nil, requestSrc, app, sampleDatabase(pgID, false))
	svc.ResourceMetricsRange = resourceSrc
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)
	cs := mcpSession(t, svc)

	for _, tc := range []struct {
		id    string
		types []string
		want  []int
	}{
		{"web", []string{"cpu_usage", "http_latency", "bandwidth_usage"}, []int{1, 0, 1}},
		{pgID, []string{"cpu_usage", "cpu_target", "memory_target", "instance_count", "http_latency"}, []int{1, 0, 0, 1, 0}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "get_metrics",
				Arguments: map[string]any{"resourceId": tc.id, "metricTypes": tc.types, "resolution": 30},
			})
			if err != nil || result.IsError {
				t.Fatalf("get_metrics: err=%v result=%s", err, rendertest.MCPText(t, result))
			}
			var got renderMetricsResponse
			raw := rendertest.MCPText(t, result)
			if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got.Metrics) != len(tc.types) {
				t.Fatalf("get_metrics: result=%s err=%v", raw, err)
			}
			for i, series := range got.Metrics {
				if series.Type != tc.types[i] || series.Data == nil || len(series.Data) != tc.want[i] {
					t.Errorf("metric %q: got %+v, want %d series", tc.types[i], series, tc.want[i])
				}
			}
		})
	}

	for _, tc := range []struct {
		id       string
		types    []string
		quantile float64
		want     string
	}{
		{"web", []string{"http_latency"}, 2, "invalid httpLatencyQuantile"},
		{pgID, []string{"unknown"}, 0.5, "invalid metric type"},
		{"dpg-missing", []string{"cpu_target"}, 0.5, "failed to fetch cpu_target metrics: API returned status 404"},
	} {
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "get_metrics",
			Arguments: map[string]any{"resourceId": tc.id, "metricTypes": tc.types, "httpLatencyQuantile": tc.quantile},
		})
		if err != nil || !result.IsError || !strings.Contains(rendertest.MCPText(t, result), tc.want) {
			t.Errorf("get_metrics(%s, %v): err=%v result=%+v, want %q", tc.id, tc.types, err, result, tc.want)
		}
	}
}
