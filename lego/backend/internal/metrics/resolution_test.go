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
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// w8/351: Render types resolutionSeconds as a number of at least 30 and its
// pinned client sends a float32, so a decimal or exponent spelling is a valid
// step, rounded to whole seconds; anything else is a named 400.
func TestParseTimeWindowResolutionIsRendersNumber(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		"60":   time.Minute,
		"60.0": time.Minute,
		"1e2":  100 * time.Second,
		"90.5": 91 * time.Second,
		"30":   30 * time.Second,
		"3e10": maxResolutionSeconds * time.Second, // beyond time.Duration: bounded
	} {
		_, _, got, err := parseTimeWindow(url.Values{"resolutionSeconds": {raw}})
		if err != nil || got != want {
			t.Errorf("resolutionSeconds=%q = %v, %v; want %v", raw, got, err, want)
		}
	}
	// Omitted keeps the service's default; sent empty (`?resolutionSeconds=`) is
	// refused as Render's OpenAPI gate refuses it (w2/m1039).
	if _, _, got, err := parseTimeWindow(url.Values{}); err != nil || got != 0 {
		t.Errorf("omitted resolutionSeconds = %v, %v; want the default (0)", got, err)
	}
	for _, raw := range []string{"", "abc", "29", "29.9", "0", "-60", "NaN", "Inf", "-Inf", "1e400", "60s"} {
		_, _, _, err := parseTimeWindow(url.Values{"resolutionSeconds": {raw}})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "resolutionSeconds must be a number of at least 30") {
			t.Errorf("resolutionSeconds=%q = %v; want the named 400", raw, err)
		}
	}
}

// Every REST metrics path shares parseTimeWindow: a decimal step answers what
// its whole-second spelling answers, and no refusal leaks a Go parser message.
func TestRESTMetricsResolutionSecondsAcceptsRenderNumbers(t *testing.T) {
	var got RequestMetricsRequest
	req := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{{Points: []MetricPoint{{Value: 42}}}}, nil
	}
	svc := newService(nil, req, sampleApp("web"), podWithLimits(webInst), sampleDatabase("pg", false))

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&resolutionSeconds=60.0")
	if rec.Code != http.StatusOK || got.Resolution != time.Minute {
		t.Fatalf("http-requests resolutionSeconds=60.0 = %d %s, step %v; want 200 at 1m", rec.Code, rec.Body, got.Resolution)
	}

	paths := map[string]string{"disk-usage": "pg", "active-connections": "pg"}
	for seg := range metricPaths {
		paths[seg] = "web"
	}
	for seg := range datastoreMetricPaths {
		paths[seg] = "pg"
	}
	for seg, resource := range paths {
		base := "/v1/metrics/" + seg + "?resource=" + resource + "&resolutionSeconds="
		if seg == "http-latency" {
			base = "/v1/metrics/" + seg + "?resource=" + resource + "&quantile=0.95&resolutionSeconds="
		}
		for spelling, whole := range map[string]string{"60.0": "60", "1e2": "100", "90.5": "91"} {
			want, rec := serveREST(svc, base+whole), serveREST(svc, base+spelling)
			if rec.Code != want.Code || rec.Body.String() != want.Body.String() {
				t.Errorf("%s resolutionSeconds=%s = %d %s; want %s's %d %s", seg, spelling, rec.Code, rec.Body, whole, want.Code, want.Body)
			}
		}
		for _, bad := range []string{"abc", "29", "NaN"} {
			rec := serveREST(svc, base+bad)
			if body := rec.Body.String(); rec.Code != http.StatusBadRequest || !strings.Contains(body, "resolutionSeconds must be a number of at least 30") || strings.Contains(body, "strconv") {
				t.Errorf("%s resolutionSeconds=%s = %d %s; want the named 400", seg, bad, rec.Code, body)
			}
		}
	}

	for bad, want := range map[string]string{
		"abc": "invalid filter parameter: could not parse input abc for field quantile",
		"NaN": "quantile must be a number between 0 and 1",
		"1.5": "quantile must be a number between 0 and 1",
	} {
		rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile="+bad)
		if body := rec.Body.String(); rec.Code != http.StatusBadRequest || !strings.Contains(body, want) || strings.Contains(body, "strconv") {
			t.Errorf("quantile=%s = %d %s; want the named 400", bad, rec.Code, body)
		}
	}
}

// TestMCPAndGraphQLMetricsResolutionBounds guards w9/m799/t003 (w31/006):
//   - MCP get_metrics and get_datastore_metrics accept finite floats >= 30
//     (rounded to whole seconds, clamped at maxResolutionSeconds without
//     time.Duration overflow), reject < 30 / <= 0 / NaN / ±Inf, and advertise
//     non-nullable "type": "number" for get_metrics.resolution.
//   - GraphQL metrics and datastoreMetrics reject explicit <= 0 while preserving
//     1..29 s so dashboard 15 s and custom-range presets keep working.
func TestMCPAndGraphQLMetricsResolutionBounds(t *testing.T) {
	var gotReqStep, gotDatastoreStep time.Duration
	reqSrc := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		gotReqStep = r.Resolution
		return []MetricSeries{{Unit: "requests", Points: []MetricPoint{{Value: 1}}}}, nil
	}
	diskSrc := func(_ context.Context, r DiskUsageRequest) ([]MetricSeries, error) {
		gotDatastoreStep = r.Resolution
		return []MetricSeries{{Unit: "bytes", Points: []MetricPoint{{Value: 1}}}}, nil
	}
	svc := newService(nil, reqSrc, sampleApp("web"), podWithLimits(webInst), sampleDatabase("pg", false))
	svc.DiskUsage = diskSrc
	cs := mcpSession(t, svc)
	ctx := context.Background()

	// get_metrics.resolution schema must be non-nullable "number".
	tools, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var found bool
	for _, tool := range tools.Tools {
		if tool.Name != "get_metrics" {
			continue
		}
		found = true
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Properties map[string]struct {
				Type any `json:"type"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("unmarshal inputSchema: %v", err)
		}
		if got := schema.Properties["resolution"].Type; got != "number" {
			t.Errorf("get_metrics.resolution schema type = %#v, want non-nullable \"number\"", got)
		}
	}
	if !found {
		t.Fatal("get_metrics not registered")
	}

	// Direct helper checks for NaN and ±Inf (JSON cannot encode them, Go callers can).
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 29.9, 0, -1} {
		if _, err := parseResolutionSeconds("resolution", bad, minResolutionSeconds); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("parseResolutionSeconds(%v, 30) = %v, want ErrBadRequest", bad, err)
		}
	}

	// MCP get_metrics: float 60.5 -> 61s, 1e10 -> clamped, < 30 / <= 0 rejected.
	for _, tc := range []struct {
		key  string
		val  float64
		want time.Duration
	}{
		{"resolution", 60.5, 61 * time.Second},
		{"resolutionSeconds", 90.5, 91 * time.Second},
		{"resolution", 30, 30 * time.Second},
		{"resolution", 1e10, maxResolutionSeconds * time.Second},
	} {
		gotReqStep = 0
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
			"resourceId": "web", "metricTypes": []string{"http_request_count"}, tc.key: tc.val,
		}})
		if err != nil || res.IsError {
			t.Fatalf("get_metrics %s=%v = %+v, %v; want success", tc.key, tc.val, res, err)
		}
		if gotReqStep != tc.want {
			t.Errorf("get_metrics %s=%v reached source as %v, want %v", tc.key, tc.val, gotReqStep, tc.want)
		}
	}
	for _, key := range []string{"resolution", "resolutionSeconds"} {
		for _, bad := range []float64{1, 5, 29, 29.9, 0, -1} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
				"resourceId": "web", "metricTypes": []string{"http_request_count"}, key: bad,
			}})
			if err != nil || !res.IsError {
				t.Fatalf("get_metrics %s=%v = %+v, %v; want error", key, bad, res, err)
			}
			if text := rendertest.MCPText(t, res); !strings.Contains(text, key+" must be a number of at least 30") {
				t.Errorf("get_metrics %s=%v = %q, want >= 30 refusal", key, bad, text)
			}
		}
	}

	// MCP get_datastore_metrics: same >= 30 float and overflow contract.
	for _, tc := range []struct {
		val  float64
		want time.Duration
	}{
		{60.5, 61 * time.Second},
		{1e10, maxResolutionSeconds * time.Second},
	} {
		gotDatastoreStep = 0
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_datastore_metrics", Arguments: map[string]any{
			"resourceId": "pg", "metricTypes": []string{MetricDisk}, "resolution": tc.val,
		}})
		if err != nil || res.IsError {
			t.Fatalf("get_datastore_metrics resolution=%v = %+v, %v; want success", tc.val, res, err)
		}
		if gotDatastoreStep != tc.want {
			t.Errorf("get_datastore_metrics resolution=%v reached source as %v, want %v", tc.val, gotDatastoreStep, tc.want)
		}
	}
	for _, bad := range []float64{1, 5, 29, 0, -1} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_datastore_metrics", Arguments: map[string]any{
			"resourceId": "pg", "metricTypes": []string{MetricDisk}, "resolution": bad,
		}})
		if err != nil || !res.IsError || !strings.Contains(rendertest.MCPText(t, res), "resolution must be a number of at least 30") {
			t.Errorf("get_datastore_metrics resolution=%v = %+v, %v; want >= 30 refusal", bad, res, err)
		}
	}

	// GraphQL metrics: rejects <= 0, keeps 1/5/15/30 s for dashboard presets.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	end := time.Now().UTC().Truncate(time.Second)
	start := end.Add(-5 * time.Minute)
	for _, bad := range []int{0, -1} {
		q := fmt.Sprintf(`{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_REQUESTS", start: %q, end: %q, resolution: %d}) { series { unit } } }`,
			start.Format(time.RFC3339), end.Format(time.RFC3339), bad)
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "resolution must be a number of at least 1") {
			t.Errorf("GraphQL metrics resolution=%d errors = %v, want bad request", bad, res.Errors)
		}
	}
	for _, secs := range []int{1, 5, 15, 30} {
		gotReqStep = 0
		q := fmt.Sprintf(`{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_REQUESTS", start: %q, end: %q, resolution: %d}) { series { unit } } }`,
			start.Format(time.RFC3339), end.Format(time.RFC3339), secs)
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL metrics resolution=%d unexpected errors: %v", secs, res.Errors)
		}
		if want := time.Duration(secs) * time.Second; gotReqStep != want {
			t.Errorf("GraphQL metrics resolution=%d reached source as %v, want %v", secs, gotReqStep, want)
		}
	}
}
