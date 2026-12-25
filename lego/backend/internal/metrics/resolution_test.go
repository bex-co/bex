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

// w6/388: Render's live REST reads take resolutionSeconds as one base-10
// integer of 64 bits (read 2026-12-24): a decimal point, an exponent, a sign
// of + or a space does not parse, a second value is refused, and the step,
// a 64-bit count of nanoseconds that wraps as Render's does, is refused under
// 30 seconds. A step past maxResolutionSeconds is bounded.
func TestParseTimeWindowResolutionIsRendersInteger(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		"60":  time.Minute,
		"30":  30 * time.Second,
		"030": 30 * time.Second,
		// Wraps to 30.29 seconds, which Render reads.
		"18446744104":  30 * time.Second,
		"-18446744043": 31 * time.Second,
		"2147483648":   maxResolutionSeconds * time.Second,
	} {
		_, _, got, err := parseTimeWindow(url.Values{"resolutionSeconds": {raw}})
		if err != nil || got != want {
			t.Errorf("resolutionSeconds=%q = %v, %v; want %v", raw, got, err, want)
		}
	}
	// Omitted keeps the service's default.
	if _, _, got, err := parseTimeWindow(url.Values{}); err != nil || got != 0 {
		t.Errorf("omitted resolutionSeconds = %v, %v; want the default (0)", got, err)
	}
	const under30 = "resolutionSeconds must be >= 30"
	for raw, want := range map[string]string{
		"29": under30, "0": under30, "-0": under30, "-1": under30, "-60": under30,
		"9223372036854775807": under30, "-9223372036854775808": under30, "18446744074": under30,
		"":                     "invalid filter parameter: could not parse input  for field resolutionSeconds",
		"abc":                  "invalid filter parameter: could not parse input abc for field resolutionSeconds",
		"1e2":                  "invalid filter parameter: could not parse input 1e2 for field resolutionSeconds",
		"60s":                  "invalid filter parameter: could not parse input 60s for field resolutionSeconds",
		"60.0":                 "invalid filter parameter: could not parse input for field resolutionSeconds",
		"29.9":                 "invalid filter parameter: could not parse input for field resolutionSeconds",
		"+30":                  "invalid filter parameter: could not parse input for field resolutionSeconds",
		" 30":                  "invalid filter parameter: could not parse input for field resolutionSeconds",
		"NaN":                  "invalid filter parameter: could not parse input for field resolutionSeconds",
		"Inf":                  "invalid filter parameter: could not parse input for field resolutionSeconds",
		"99999999999999999999": "invalid filter parameter: could not parse input 99999999999999999999 for field resolutionSeconds",
		"60,60":                "field resolutionSeconds only accepts one value",
		"10,":                  "field resolutionSeconds only accepts one value",
	} {
		_, _, _, err := parseTimeWindow(url.Values{"resolutionSeconds": {raw}})
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != want {
			t.Errorf("resolutionSeconds=%q = %v; want 400 %q", raw, err, want)
		}
	}
	if _, _, _, err := parseTimeWindow(url.Values{"resolutionSeconds": {"60", "60"}}); err == nil || err.Error() != "field resolutionSeconds only accepts one value" {
		t.Errorf("resolutionSeconds twice = %v; want its one-value 400", err)
	}
}

// Every REST metrics path shares parseTimeWindow: each answers a step it
// takes and refuses one it does not in Render's sentence, never a Go parser
// message.
func TestRESTMetricsResolutionSecondsTakesRendersInteger(t *testing.T) {
	var got RequestMetricsRequest
	req := func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		got = r
		return []MetricSeries{{Points: []MetricPoint{{Value: 42}}}}, nil
	}
	svc := newService(nil, req, sampleApp("web"), podWithLimits(webInst), sampleDatabase("pg", false))

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&resolutionSeconds=60")
	if rec.Code != http.StatusOK || got.Resolution != time.Minute {
		t.Fatalf("http-requests resolutionSeconds=60 = %d %s, step %v; want 200 at 1m", rec.Code, rec.Body, got.Resolution)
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
		for bad, want := range map[string]string{
			"abc":  "invalid filter parameter: could not parse input abc for field resolutionSeconds",
			"60.0": "invalid filter parameter: could not parse input for field resolutionSeconds",
			"29":   "resolutionSeconds must be >= 30",
		} {
			rec := serveREST(svc, base+bad)
			if body := rec.Body.String(); rec.Code != http.StatusBadRequest || !strings.Contains(body, `"message":"`+strings.ReplaceAll(want, ">", `\u003e`)+`"`) || strings.Contains(body, "strconv") {
				t.Errorf("%s resolutionSeconds=%s = %d %s; want 400 %q", seg, bad, rec.Code, body, want)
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
