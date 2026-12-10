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
	"strconv"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// A request source that echoes the quantile it saw as the point value, so a test
// can map each returned series back to the percentile that produced it.
func echoQuantileSource(calls *[]float64) RequestMetricsSource {
	return func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		*calls = append(*calls, r.Quantile)
		return []MetricSeries{{Unit: unitSeconds, Points: []MetricPoint{{Value: r.Quantile}}}}, nil
	}
}

// TestNormalizeQuantiles: the closed range checkQuantileRange accepts is kept,
// 0 and 1 included (w34-routine/547), deduplicated and sorted; out-of-range
// entries and NaN are dropped for Metrics' own check to refuse.
func TestNormalizeQuantiles(t *testing.T) {
	got := normalizeQuantiles([]float64{0.99, 0.5, 0.9, 0.5, 0, 1, 1.5, -0.2, 1, math.NaN()})
	if fmt.Sprint(got) != fmt.Sprint([]float64{0, 0.5, 0.9, 0.99, 1}) {
		t.Errorf("normalizeQuantiles dedup+sort+range = %v, want [0 0.5 0.9 0.99 1]", got)
	}
	if len(normalizeQuantiles(nil)) != 0 {
		t.Error("nil quantiles should normalize to empty")
	}
}

// TestMetricsWithQuantilesFanOut is t001's core: http_latency with several
// quantiles reads each once and tags every series; a single quantile (or any
// other metric) stays byte-identical to Metrics — no fan-out, no quantile label.
func TestMetricsWithQuantilesFanOut(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))

	// Several percentiles (unsorted, with a dup): one deduped, sorted series each.
	out, err := svc.MetricsWithQuantiles(context.Background(), MetricQuery{
		App: "web", Metric: MetricHTTPLatency, Quantiles: []float64{0.99, 0.5, 0.9, 0.5},
	})
	if err != nil {
		t.Fatalf("multi: %v", err)
	}
	want := []float64{0.5, 0.9, 0.99}
	if len(out) != len(want) {
		t.Fatalf("want %d overlaid series, got %d", len(want), len(out))
	}
	for i, qs := range out {
		if !qs.HasQuantile || qs.Quantile != want[i] {
			t.Errorf("series %d: HasQuantile=%v Quantile=%v, want %v", i, qs.HasQuantile, qs.Quantile, want[i])
		}
		if qs.Labels["quantile"] != strconv.FormatFloat(want[i], 'g', -1, 64) {
			t.Errorf("series %d: quantile label = %q, want %v", i, qs.Labels["quantile"], want[i])
		}
		if qs.Points[0].Value != want[i] {
			t.Errorf("series %d: source read quantile %v, series value = %v", i, want[i], qs.Points[0].Value)
		}
	}
	if len(calls) != len(want) {
		t.Errorf("source should be read once per quantile, got %d reads", len(calls))
	}

	// No Quantiles: single path — the default quantile echoed, no quantile label.
	calls = nil
	out, err = svc.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency})
	if err != nil || len(out) != 1 {
		t.Fatalf("single: err=%v len=%d", err, len(out))
	}
	if !out[0].HasQuantile || out[0].Quantile != defaultQuantile {
		t.Errorf("single latency should echo the default quantile, got %v", out[0].Quantile)
	}
	if _, tagged := out[0].Labels["quantile"]; tagged {
		t.Error("single-quantile series must not carry a quantile label")
	}
	if len(calls) != 1 || calls[0] != defaultQuantile {
		t.Errorf("single latency should read the default quantile once, got %v", calls)
	}

	// A lone explicit quantile is still the single path (no label, that quantile).
	calls = nil
	out, _ = svc.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency, Quantiles: []float64{0.9}})
	if len(out) != 1 || out[0].Quantile != 0.9 {
		t.Errorf("lone quantile: %+v", out)
	}
	if _, tagged := out[0].Labels["quantile"]; tagged {
		t.Error("lone quantile must not carry a label")
	}
	if len(calls) != 1 || calls[0] != 0.9 {
		t.Errorf("lone quantile should read 0.9 once, got %v", calls)
	}

	// A non-latency metric ignores Quantiles entirely — one read, no quantile echo.
	var reqCalls []RequestMetricsRequest
	nonLatency := newService(nil, func(_ context.Context, r RequestMetricsRequest) ([]MetricSeries, error) {
		reqCalls = append(reqCalls, r)
		return []MetricSeries{{Points: []MetricPoint{{Value: 1}}}}, nil
	}, sampleApp("web"))
	out, _ = nonLatency.MetricsWithQuantiles(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPRequests, Quantiles: []float64{0.5, 0.9}})
	if len(out) != 1 || out[0].HasQuantile {
		t.Errorf("non-latency should not fan out or echo a quantile: %+v", out)
	}
	if len(reqCalls) != 1 {
		t.Errorf("non-latency should read once regardless of Quantiles, got %d reads", len(reqCalls))
	}
}

// TestRESTMultiQuantileLatency: repeated ?quantile= params overlay one labeled
// series per percentile; a single quantile stays byte-identical (no label).
func TestRESTMultiQuantileLatency(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))

	var series []renderMetricSeries
	_ = json.Unmarshal(serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0.5&quantile=0.9&quantile=0.99").Body.Bytes(), &series)
	if len(series) != 3 {
		t.Fatalf("percentile All should overlay 3 series, got %d", len(series))
	}
	for _, s := range series {
		if labelValue(s.Labels, "quantile") == "" {
			t.Errorf("overlaid series should carry a quantile label: %+v", s.Labels)
		}
	}

	series = nil
	_ = json.Unmarshal(serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0.9").Body.Bytes(), &series)
	if len(series) != 1 {
		t.Fatalf("single quantile => 1 series, got %d", len(series))
	}
	if labelValue(series[0].Labels, "quantile") != "" {
		t.Error("single-quantile series must not carry a quantile label")
	}
}

// TestGraphQLMultiQuantileLatency: several `parameters` entries overlay a series
// per percentile, each echoing its own quantile back through its one
// `parameters` object.
func TestGraphQLMultiQuantileLatency(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 0.9}, {quantile: 0.99}]}) { series { parameters { quantile } values { value } } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any)
	if len(list) != 3 {
		t.Fatalf("percentile All should overlay 3 series, got %d", len(list))
	}
	seen := map[float64]bool{}
	for _, item := range list {
		params, ok := item.(map[string]any)["parameters"].(map[string]any)
		if !ok {
			t.Fatalf("each series echoes its quantile in one parameters object, got %#v", item.(map[string]any)["parameters"])
		}
		seen[params["quantile"].(float64)] = true
	}
	for _, q := range []float64{0.5, 0.9, 0.99} {
		if !seen[q] {
			t.Errorf("missing overlaid quantile %v (got %v)", q, seen)
		}
	}
}

func labelValue(labels []renderMetricLabel, field string) string {
	for _, l := range labels {
		if l.Field == field {
			return l.Value
		}
	}
	return ""
}

// An out-of-range percentile is refused on every surface that takes a
// quantile list, not just REST's ?quantile= (w4/480's TestRESTLatencyQuantileRange
// is the REST side). GraphQL `parameters` and MCP `quantiles` used to clear
// the list before Metrics saw it, so normalizeQuantiles dropped an invalid
// entry and answered the default percentile with a 200; the raw list now
// rides along to Metrics' post-authorization range check, so projectMetrics
// inherits the refusal through the same verb. A valid entry still reads.
func TestQuantileListRangeRefusedOnEverySurface(t *testing.T) {
	svc, _ := projectFixture(t)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"2", "-1"} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
			`{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", parameters: [{quantile: %s}]}) { series { values { value } } } }`, bad)})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "quantile") {
			t.Errorf("GraphQL quantile=%s: errors=%v, want a refusal naming quantile", bad, res.Errors)
		}
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", parameters: [{quantile: 0.5}]}) { series { parameters { quantile } } } }`})
	if len(res.Errors) > 0 {
		t.Errorf("GraphQL quantile=0.5: errors=%v, want the series", res.Errors)
	}
	if _, err := svc.projectMetrics(context.Background(), ProjectMetricQuery{
		Project: "prj-x", Metric: MetricHTTPLatency, Quantiles: []float64{2},
	}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "quantile") {
		t.Errorf("projectMetrics quantiles=[2]: err=%v, want a bad request naming quantile", err)
	}
	result, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"http_latency"}, "quantiles": []any{2.0},
	}})
	if err != nil || !result.IsError || !strings.Contains(rendertest.MCPText(t, result), "invalid httpLatencyQuantile") {
		t.Errorf("MCP quantiles=[2]: err=%v result=%+v, want Render's refusal sentence", err, result)
	}
}

// TestRESTLatencyQuantileRange is w4/480: a quantile outside [0, 1] is a 400
// naming it, and an explicit 0 reaches the source as 0, not the p95 default.
func TestRESTLatencyQuantileRange(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))
	for _, bad := range []string{"2", "1.0000001", "-1"} {
		rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile="+bad)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "quantile") {
			t.Errorf("quantile=%s = %d %s, want 400 naming quantile", bad, rec.Code, rec.Body)
		}
	}
	calls = nil
	if rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0"); rec.Code != http.StatusOK {
		t.Fatalf("quantile=0 = %d %s", rec.Code, rec.Body)
	}
	if len(calls) != 1 || calls[0] != 0 {
		t.Errorf("source quantiles = %v, want [0]", calls)
	}
	calls = nil
	_ = serveREST(svc, "/v1/metrics/http-latency?resource=web")
	if len(calls) != 1 || calls[0] != defaultQuantile {
		t.Errorf("omitted quantile reached the source as %v, want the default", calls)
	}
}

// TestExplicitBoundaryPercentilesReadAsAsked is w37/m926 t003
// (w34-routine/547): an explicit percentile 0 reads the minimum on MCP as REST's
// quantile=0 does, and a percentile list keeps 0 and 1 on every surface,
// where MCP's 0 read p95 and a list dropped both. An omitted percentile still
// reads p95.
func TestExplicitBoundaryPercentilesReadAsAsked(t *testing.T) {
	var calls []float64
	svc := newService(nil, echoQuantileSource(&calls), sampleApp("web"))
	cs := mcpSession(t, svc)
	mcpValues := func(args map[string]any) map[string]float64 {
		t.Helper()
		args["resourceId"], args["metricTypes"] = "web", []string{"http_latency"}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for _, s := range decodeGetMetrics(t, res).series() {
			out[s.label("quantile")] = s.Values[0].Value
		}
		return out
	}

	// One percentile: MCP's explicit 0, under either spelling, reads what
	// REST's quantile=0 reads on the same bucket.
	restZero := restValueList(t, serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0").Body.Bytes())
	if len(restZero) != 1 || restZero[0] != 0 {
		t.Fatalf("REST quantile=0 = %v, want the p0 read", restZero)
	}
	for _, args := range []map[string]any{{"httpLatencyQuantile": 0.0}, {"quantile": 0.0}} {
		if got := mcpValues(args); fmt.Sprint(got) != fmt.Sprint(map[string]float64{"": restZero[0]}) {
			t.Errorf("MCP %v = %v, want REST quantile=0's %v", args, got, restZero)
		}
	}
	if got := mcpValues(map[string]any{}); fmt.Sprint(got) != fmt.Sprint(map[string]float64{"": defaultQuantile}) {
		t.Errorf("MCP with no percentile = %v, want p95", got)
	}

	// A list keeps its boundaries: one series per percentile, each tagged.
	want := map[string]float64{"0": 0, "0.5": 0.5, "1": 1}
	if got := mcpValues(map[string]any{"quantiles": []any{1.0, 0.0, 0.5}}); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("MCP quantiles [1, 0, 0.5] = %v, want %v", got, want)
	}
	var rest []renderMetricSeries
	_ = json.Unmarshal(serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0&quantile=0.5&quantile=1").Body.Bytes(), &rest)
	restByQuantile := map[string]float64{}
	for _, s := range rest {
		restByQuantile[labelValue(s.Labels, "quantile")] = s.Values[0].Value
	}
	if fmt.Sprint(restByQuantile) != fmt.Sprint(want) {
		t.Errorf("REST quantile=0&quantile=0.5&quantile=1 = %v, want %v", restByQuantile, want)
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		parameters string
		want       map[float64]float64
	}{
		{`[{quantile: 0}, {quantile: 0.5}, {quantile: 1}]`, map[float64]float64{0: 0, 0.5: 0.5, 1: 1}},
		{`[{quantile: 0}]`, map[float64]float64{0: 0}},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", parameters: ` +
			tc.parameters + `}) { series { parameters { quantile } values { value } } } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL parameters %s: %v", tc.parameters, res.Errors)
		}
		got := map[float64]float64{}
		for _, item := range res.Data.(map[string]any)["metrics"].(map[string]any)["series"].([]any) {
			s := item.(map[string]any)
			got[s["parameters"].(map[string]any)["quantile"].(float64)] = s["values"].([]any)[0].(map[string]any)["value"].(float64)
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("GraphQL parameters %s = %v, want %v", tc.parameters, got, tc.want)
		}
	}
}
