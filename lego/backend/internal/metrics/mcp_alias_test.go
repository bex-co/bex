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
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestGetMetricsArgsAliasPolicy(t *testing.T) {
	res := float64(30)
	legacy := float64(60)
	qRender := 0.9
	qLegacy := 0.5

	args := getMetricsArgs{
		Resolution:          &res,
		ResolutionSeconds:   &legacy,
		HTTPLatencyQuantile: &qRender,
		Quantile:            &qLegacy,
		HTTPHost:            "render.example",
		Host:                "legacy.example",
		HTTPPath:            "/render",
		Path:                "/legacy",
	}
	if got, err := args.resolution(); err != nil || got != 30*time.Second {
		t.Errorf("resolution() = %v, %v, want 30s", got, err)
	}
	if args.quantile() != 0.9 {
		t.Errorf("quantile() = %v, want 0.9", args.quantile())
	}
	if args.host() != "render.example" || args.path() != "/render" {
		t.Errorf("host/path = %q/%q, want render spellings", args.host(), args.path())
	}

	legacyOnly := getMetricsArgs{Resource: []string{"a", "b"}, ResolutionSeconds: &legacy, Quantile: &qLegacy, Host: "h", Path: "/p"}
	if got, err := legacyOnly.resolution(); err != nil || got != 60*time.Second || legacyOnly.quantile() != 0.5 {
		t.Errorf("legacy-only merge failed: res=%v err=%v q=%v", got, err, legacyOnly.quantile())
	}
}

func TestParseCPUAggregation(t *testing.T) {
	for in, want := range map[string]string{"": "", "AVG": "", "avg": "", "MAX": "MAX", " min ": "MIN"} {
		got, err := parseCPUAggregation("cpuUsageAggregationMethod", in)
		if err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	_, err := parseCPUAggregation("cpuUsageAggregationMethod", "p99")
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
	// This fixture serves cpu from the metrics-server snapshot only: one current
	// point, nothing to aggregate, so MAX is a named refusal here.
	if err == nil && !result.IsError {
		t.Fatal("cpuUsageAggregationMethod=MAX on the snapshot source should fail")
	}
	if result != nil && result.IsError {
		msg, _ := json.Marshal(result.Content)
		if !strings.Contains(string(msg), "metrics-server") {
			t.Errorf("MAX error should name the snapshot source, got %s", msg)
		}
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
