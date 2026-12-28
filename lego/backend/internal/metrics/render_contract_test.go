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
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w1/m155: Render's metrics contract on REST and MCP. At filing time REST
// aggregateBy=statusCode silently returned the single ungrouped series, eight
// Render /metrics paths were bare 404s, and MCP refused Render's metric names.

// groupedRequestSource answers http_requests with one series per status code
// when the query asks for the status breakdown, and one total otherwise —
// the shape the Prometheus and Loki sources produce (label `code`).
func groupedRequestSource(t *testing.T) RequestMetricsSource {
	t.Helper()
	return func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		point := []MetricPoint{{Timestamp: "2026-09-14T19:56:00Z", Value: 1}}
		if req.GroupBy != groupByStatus {
			return []MetricSeries{{Labels: map[string]string{}, Unit: unitCount, Points: point}}, nil
		}
		var out []MetricSeries
		for _, code := range []string{"200", "404", "501"} {
			out = append(out, MetricSeries{Labels: map[string]string{"code": code}, Unit: unitCount, Points: point})
		}
		return out, nil
	}
}

func seriesFrom(t *testing.T, body []byte) []renderMetricSeries {
	t.Helper()
	var series []renderMetricSeries
	if err := json.Unmarshal(body, &series); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return series
}

func TestRESTAggregateByStatusCodeBreaksRequestsDown(t *testing.T) {
	svc := newService(nil, groupedRequestSource(t), sampleApp("web"), podFor("web", webInst))

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=statusCode")
	if rec.Code != http.StatusOK {
		t.Fatalf("aggregateBy=statusCode = %d %s", rec.Code, rec.Body)
	}
	series := seriesFrom(t, rec.Body.Bytes())
	if len(series) != 3 {
		t.Fatalf("series = %d, want one per status code: %+v", len(series), series)
	}
	var codes []string
	for _, s := range series {
		codes = append(codes, labelValue(s.Labels, "statusCode"))
		if labelValue(s.Labels, "code") != "" {
			t.Errorf("series %+v still carries the source's code label", s.Labels)
		}
	}
	if strings.Join(codes, ",") != "200,404,501" {
		t.Errorf("statusCode labels = %v, want 200,404,501", codes)
	}

	// With no aggregateBy the series name their resource too, and with no
	// request log to read no host (w6/480).
	rec = serveREST(svc, "/v1/metrics/http-requests?resource=web")
	if got := seriesFrom(t, rec.Body.Bytes()); len(got) != 3 {
		t.Errorf("no aggregateBy = %d series, want 3", len(got))
	} else {
		assertEveryFields(t, "no aggregateBy", labelFields(got), "resource,statusCode")
	}
}

// A status code or method groups http_requests only. projectMetrics refuses
// any other pairing by name, MCP cannot express one, and REST ignores it per
// resource; GraphQL metrics collapsed every resource into one series labeled
// with an empty group instead. The working pairing is pinned by
// TestStatusCodeBreakdownLabelOnEverySurface below.
func TestGraphQLAggregateByNeedsRequests(t *testing.T) {
	svc, _ := projectFixture(t)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, by string }{
		{"CPU", "STATUS_CODE"},
		{"CPU", "METHOD"},
		{"ACTIVE_CONNECTIONS", "STATUS_CODE"},
		{"DISK_USAGE", "METHOD"},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
			`{ metrics(query: {filters: [{field: "PROJECT", values: ["prj-x"]}], name: %q, aggregateBy: [%q]}) { series { values { value } } } }`,
			tc.name, tc.by)})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "aggregateBy "+tc.by+" applies only to http_requests") {
			t.Errorf("%s by %s: errors=%v, want a refusal naming the rule", tc.name, tc.by, res.Errors)
		}
	}
}

// w3/080: one status breakdown, four surfaces, each naming the code as
// Render's same surface does: statusCode on REST and MCP (Render's aggregateBy
// value), STATUS_CODE on GraphQL metrics and projectMetrics (the
// MetricQueryFilter value Render's dashboard reads the label by). None
// answers the sources' code; GraphQL metrics did until w3/080.
func TestStatusCodeBreakdownLabelOnEverySurface(t *testing.T) {
	svc, _ := projectFixture(t)
	ctx := context.Background()

	// codesUnder joins each series' value for field, and fails on a series that
	// carries the source's code or the other surface's spelling.
	codesUnder := func(surface, field, other string, series []renderMetricSeries) string {
		t.Helper()
		var codes []string
		for _, s := range series {
			if labelValue(s.Labels, "code") != "" || labelValue(s.Labels, other) != "" {
				t.Errorf("%s series labels = %+v, want %s and neither code nor %s", surface, s.Labels, field, other)
			}
			codes = append(codes, labelValue(s.Labels, field))
		}
		return strings.Join(codes, ",")
	}

	rest := seriesFrom(t, serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=statusCode").Body.Bytes())
	if got := codesUnder("REST", "statusCode", "STATUS_CODE", rest); got != "200,500" {
		t.Errorf("REST aggregateBy=statusCode codes = %q, want 200,500", got)
	}

	res, err := mcpSession(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "statusCode",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := codesUnder("MCP", "statusCode", "STATUS_CODE", decodeGetMetrics(t, res).series()); got != "200,500" {
		t.Errorf("MCP aggregateHttpRequestCountsBy=statusCode codes = %q, want 200,500", got)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{
		metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_REQUESTS", aggregateBy: ["STATUS_CODE"]}) { series { labels { field value } } }
		projectMetrics(query: {project: "prj-x", name: "HTTP_REQUESTS", groupBy: "STATUS_CODE"}) { series { labels { field value } } }
	}`})
	if len(gql.Errors) > 0 {
		t.Fatalf("gql: %v", gql.Errors)
	}
	var data struct {
		Metrics        struct{ Series []renderMetricSeries }
		ProjectMetrics struct{ Series []renderMetricSeries }
	}
	if raw, err := json.Marshal(gql.Data); err != nil || json.Unmarshal(raw, &data) != nil {
		t.Fatalf("decode %+v: %v", gql.Data, err)
	}
	if got := codesUnder("GraphQL metrics", "STATUS_CODE", "statusCode", data.Metrics.Series); got != "200,500" {
		t.Errorf("GraphQL metrics aggregateBy STATUS_CODE codes = %q, want 200,500", got)
	}
	if got := codesUnder("GraphQL projectMetrics", "STATUS_CODE", "statusCode", data.ProjectMetrics.Series); got != "200,500" {
		t.Errorf("GraphQL projectMetrics groupBy STATUS_CODE codes = %q, want 200,500", got)
	}
}

// labelFields is a series' label fields, sorted and comma-joined.
func labelFields(series []renderMetricSeries) []string {
	out := make([]string, 0, len(series))
	for _, s := range series {
		fields := make([]string, 0, len(s.Labels))
		for _, l := range s.Labels {
			fields = append(fields, l.Field)
		}
		sort.Strings(fields)
		out = append(out, strings.Join(fields, ","))
	}
	return out
}

// w3/087: Render's GraphQL MetricResultLabel.field is its MetricQueryFilter
// enum, and its dashboard finds a series' labels by it, so GraphQL names a
// series' resource, instance, host, method and status code RESOURCE, INSTANCE,
// HOST, METHOD and STATUS_CODE on metrics, datastoreMetrics and projectMetrics
// alike. The labels the enum has no value for (quantile, aggregate, direction,
// degraded_sources) are Bex extensions and keep their names. REST and MCP keep
// the lowercase names Render's REST uses, and label a service's instance
// series service as well, which GraphQL leaves out (w6/405), and a breakdown's
// with what it is broken down by alone (w6/480). REST labels no series with its
// quantile, as Render's does (w6/419).
func TestGraphQLMetricLabelNames(t *testing.T) {
	svc, _ := projectFixture(t)
	point := []MetricPoint{{Timestamp: fixedClock().Format(time.RFC3339), Value: 1}}
	statusOrTotal := svc.RequestMetrics
	requests := func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		switch {
		case req.Metric == MetricBandwidth:
			return []MetricSeries{{Labels: map[string]string{LabelDegradedSources: "direct"}, Unit: unitBytes, Points: point}}, nil
		case req.GroupBy == groupByMethod:
			return []MetricSeries{{Labels: map[string]string{groupByMethod: "GET"}, Unit: unitCount, Points: point}}, nil
		case req.GroupBy == groupByHost:
			return []MetricSeries{{Labels: map[string]string{groupByHost: "a.example"}, Unit: unitCount, Points: point}}, nil
		}
		return statusOrTotal(ctx, req)
	}
	svc.RequestMetrics, svc.RequestLogMetrics = requests, requests

	stores := newService(nil, nil, sampleDatabase("pg", false))
	stores.DatastoreActivity = func(context.Context, DatastoreActivityRequest) ([]MetricSeries, error) {
		return []MetricSeries{
			{Labels: map[string]string{LabelResource: "pg", "instance": "pg-1", LabelDirection: directionRead}, Unit: unitBytes, Points: point},
			{Labels: map[string]string{LabelResource: "pg", "instance": "pg-1", LabelDirection: directionWrite}, Unit: unitBytes, Points: point},
		}, nil
	}

	web := `filters: [{field: "RESOURCE", values: ["web"]}]`
	for _, tc := range []struct {
		name     string
		svc      *Service
		graphql  string // a query whose one field answers [MetricSeries] or {series}
		rest     string // the same read on REST, "" where REST has none
		gql, raw string // each series' label fields on GraphQL and REST
	}{
		{"per-instance CPU", svc, `metrics(query: {` + web + `, name: "CPU"})`, "/v1/metrics/cpu?resource=web", "INSTANCE,RESOURCE", "instance,resource,service"},
		{"replica aggregate", svc, `metrics(query: {` + web + `, name: "CPU", aggregateAllMethod: "AVG"})`, "/v1/metrics/cpu?resource=web&aggregateAllMethod=AVG", "RESOURCE,aggregate", "aggregate,resource"},
		{"status code breakdown", svc, `metrics(query: {` + web + `, name: "HTTP_REQUESTS", aggregateBy: ["STATUS_CODE"]})`, "/v1/metrics/http-requests?resource=web&aggregateBy=statusCode", "RESOURCE,STATUS_CODE", "statusCode"},
		{"host breakdown", svc, `metrics(query: {` + web + `, name: "HTTP_REQUESTS", aggregateBy: ["HOST"]})`, "/v1/metrics/http-requests?resource=web&aggregateBy=host", "HOST,RESOURCE", "host"},
		{"method breakdown", svc, `metrics(query: {` + web + `, name: "HTTP_REQUESTS", aggregateBy: ["METHOD"]})`, "", "METHOD,RESOURCE", ""},
		{"percentile overlay", svc, `metrics(query: {` + web + `, name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 0.9}]})`, "/v1/metrics/http-latency?resource=web&quantile=0.5&quantile=0.9", "RESOURCE,quantile", "resource"},
		{"degraded bandwidth", svc, `metrics(query: {` + web + `, name: "BANDWIDTH"})`, "/v1/metrics/bandwidth?resource=web", "RESOURCE,degraded_sources", "degraded_sources,resource,service"},
		{"datastore read and write", stores, `datastoreMetrics(query: {resource: "pg", name: "NETWORK_ACTIVITY"})`, "/v1/metrics/network-activity?resource=pg&kind=database", "INSTANCE,RESOURCE,direction", "direction,instance,resource"},
		{"project by resource", svc, `projectMetrics(query: {project: "prj-x", name: "CPU"}) { series`, "", "RESOURCE", ""},
		{"project by status code", svc, `projectMetrics(query: {project: "prj-x", name: "HTTP_REQUESTS", groupBy: "STATUS_CODE"}) { series`, "", "STATUS_CODE", ""},
		{"project percentiles", svc, `projectMetrics(query: {project: "prj-x", name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 0.9}]}) { series`, "", "RESOURCE,quantile", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var series []renderMetricSeries
			decodeGraphQLSeries(t, tc.svc, tc.graphql, "labels { field value }", &series)
			assertEveryFields(t, "GraphQL", labelFields(series), tc.gql)

			if tc.rest == "" {
				return
			}
			rec := serveREST(tc.svc, tc.rest)
			if rec.Code != http.StatusOK {
				t.Fatalf("REST %s = %d %s", tc.rest, rec.Code, rec.Body)
			}
			assertEveryFields(t, "REST", labelFields(seriesFrom(t, rec.Body.Bytes())), tc.raw)
		})
	}

	// MCP keeps REST's names, as Render's MCP server forwards REST's series.
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}}, "instance,resource,service instance,resource,service"},
		{map[string]any{"resourceId": "web", "metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "host"}, "host"},
	} {
		res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: tc.args})
		if err != nil || res.IsError {
			t.Fatalf("MCP get_metrics %v: %v %s", tc.args, err, mustJSON(res.Content))
		}
		if got := strings.Join(labelFields(decodeGetMetrics(t, res).series()), " "); got != tc.want {
			t.Errorf("MCP get_metrics %v label fields = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// TestGraphQLSeriesParametersRenderShape is w3/095: Render's GraphQL answers a
// series' parameters as one MetricResultParameters object, {quantile}, with
// quantile null where the series has none. Its dashboard names a latency line
// `p${(e.parameters.quantile?.toFixed(2) ?? "").slice(2)}`; renderLatencyName is
// that expression, so a list-shaped parameters fails to decode here.
func TestGraphQLSeriesParametersRenderShape(t *testing.T) {
	svc, _ := projectFixture(t)
	stores := newService(nil, nil, sampleDatabase("pg", false))
	stores.DatastoreActivity = func(context.Context, DatastoreActivityRequest) ([]MetricSeries, error) {
		point := []MetricPoint{{Timestamp: fixedClock().Format(time.RFC3339), Value: 1}}
		return []MetricSeries{{Labels: map[string]string{LabelResource: "pg", LabelDirection: directionRead}, Unit: unitBytes, Points: point}}, nil
	}

	web := `filters: [{field: "RESOURCE", values: ["web"]}]`
	for _, tc := range []struct {
		name    string
		svc     *Service
		graphql string // a query whose one field answers [MetricSeries] or {series}
		want    string // the distinct Render line names, sorted; "null" for no quantile
	}{
		{"default percentile", svc, `metrics(query: {` + web + `, name: "HTTP_LATENCY"})`, "p95"},
		{"picked percentile", svc, `metrics(query: {` + web + `, name: "HTTP_LATENCY", parameters: [{quantile: 0.9}]})`, "p90"},
		{"percentile overlay", svc, `metrics(query: {` + web + `, name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 0.99}]})`, "p50,p99"},
		{"no percentile", svc, `metrics(query: {` + web + `, name: "CPU"})`, "null"},
		{"datastore", stores, `datastoreMetrics(query: {resource: "pg", name: "NETWORK_ACTIVITY"})`, "null"},
		{"project percentiles", svc, `projectMetrics(query: {project: "prj-x", name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 0.9}]}) { series`, "p50,p90"},
		{"project without percentile", svc, `projectMetrics(query: {project: "prj-x", name: "CPU"}) { series`, "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var series []struct {
				Parameters *struct {
					Typename string   `json:"__typename"`
					Quantile *float64 `json:"quantile"`
				} `json:"parameters"`
			}
			decodeGraphQLSeries(t, tc.svc, tc.graphql, "parameters { __typename quantile }", &series)
			if len(series) == 0 {
				t.Fatalf("%s answered no series", tc.graphql)
			}
			names := map[string]bool{}
			for _, s := range series {
				if s.Parameters == nil || s.Parameters.Typename != "MetricResultParameters" {
					t.Fatalf("each series carries one MetricResultParameters object, got %s", mustJSON(series))
				}
				names[renderLatencyName(s.Parameters.Quantile)] = true
			}
			got := make([]string, 0, len(names))
			for name := range names {
				got = append(got, name)
			}
			sort.Strings(got)
			if strings.Join(got, ",") != tc.want {
				t.Errorf("Render line names = %v, want %s", got, tc.want)
			}
		})
	}
}

// decodeGraphQLSeries runs field, which answers [MetricSeries] or, ending in
// "{ series", {series}, selecting selection on each series, and decodes the
// series into out.
func decodeGraphQLSeries(t *testing.T, svc *Service, field, selection string, out any) {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	// metrics answers Render's MetricsResult, its series under series (w2/m852).
	if strings.HasPrefix(field, "metrics(") {
		field += " { series"
	}
	project := strings.HasSuffix(field, "{ series")
	query := "{ " + field + " { " + selection + " } }"
	if project {
		query += " }"
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
	if len(res.Errors) > 0 {
		t.Fatalf("gql %s: %v", query, res.Errors)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(mustJSON(res.Data)), &data); err != nil {
		t.Fatalf("decode %+v: %v", res.Data, err)
	}
	for _, raw := range data {
		if project {
			var answer struct{ Series json.RawMessage }
			if err := json.Unmarshal(raw, &answer); err != nil {
				t.Fatalf("decode %s: %v", raw, err)
			}
			raw = answer.Series
		}
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("decode the series of %s: %v in %s", query, err, raw)
		}
	}
}

// renderLatencyName is Render's `p${(quantile?.toFixed(2) ?? "").slice(2)}`,
// "null" where the series has no quantile.
func renderLatencyName(quantile *float64) string {
	if quantile == nil {
		return "null"
	}
	return "p" + strconv.FormatFloat(*quantile, 'f', 2, 64)[2:]
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// assertEveryFields fails unless there is a series and each one's label fields are want.
func assertEveryFields(t *testing.T, surface string, got []string, want string) {
	t.Helper()
	if len(got) == 0 {
		t.Fatalf("%s answered no series, want each labeled %s", surface, want)
	}
	for _, fields := range got {
		if fields != want {
			t.Errorf("%s series label fields = %v, want each %s", surface, got, want)
			return
		}
	}
}

// The Traefik counter has no host, so a host breakdown never falls back to it:
// with the request-log store unwired it is the host filter's 503.
func TestRESTAggregateByHostNeedsTheRequestLogStore(t *testing.T) {
	svc := newService(nil, groupedRequestSource(t), sampleApp("web"), podFor("web", webInst))

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=host")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "LOG_STORE_UNAVAILABLE") {
		t.Fatalf("aggregateBy=host without Loki = %d %s, want 503 LOG_STORE_UNAVAILABLE", rec.Code, rec.Body)
	}
}

// The metrics-server snapshot's one current point per instance collapses as a
// ranged read's points do (w6/m1168): Render's aggregationMethod combines the
// series a read answers, not the samples within a step.
func TestRESTAggregationMethodCollapsesTheSnapshotSource(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
		"web-2": {CPUCores: 0.25, MemoryBytes: 256 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst), podWithLimits("web-2"))

	for method, want := range map[string]float64{"AVG": 0.375, "MAX": 0.5, "MIN": 0.25} {
		rec := serveREST(svc, "/v1/metrics/cpu?resource=web&aggregationMethod="+method)
		if rec.Code != http.StatusOK {
			t.Fatalf("aggregationMethod=%s = %d %s, want 200", method, rec.Code, rec.Body)
		}
		series := seriesFrom(t, rec.Body.Bytes())
		if len(series) != 1 || len(series[0].Labels) != 0 || len(series[0].Values) != 1 || series[0].Values[0].Value != want {
			t.Errorf("aggregationMethod=%s on the snapshot source = %+v, want one series with no labels reading %v", method, series, want)
		}
	}
}

func TestRESTLimitPathsAreServed(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst))

	for path, metric := range map[string]string{"cpu-limit": MetricCPULimit, "memory-limit": MetricMemoryLimit} {
		rec := serveREST(svc, "/v1/metrics/"+path+"?resource=web")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
		}
		want, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: metric})
		if err != nil {
			t.Fatal(err)
		}
		got := seriesFrom(t, rec.Body.Bytes())
		if len(got) != len(want) || len(got) == 0 || got[0].Values[0].Value != want[0].Points[0].Value {
			t.Errorf("%s = %+v, want the Metrics verb's %+v", path, got, want)
		}
	}
}

func TestRESTFilterPathsUseRenderShapes(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
	svc.MetricsFilterValuesSource = func(_ context.Context, req MetricsFilterValuesRequest) ([]string, error) {
		if label := req.Label; label != "code" {
			t.Errorf("filter values label = %q, want code", label)
		}
		return []string{"200", "404"}, nil
	}

	var app []renderFilterValues
	rec := serveREST(svc, "/v1/metrics/filters/application?resource=web")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &app) != nil ||
		len(app) != 1 || app[0].Filter != "instance" || len(app[0].Values) != 1 {
		t.Fatalf("filters/application = %d %s, want [{filter: instance, values: [one instance]}]", rec.Code, rec.Body)
	}

	// A filter with no value is left out, as Render answers a service with no
	// host (w6/336).
	var httpFilters []renderFilterValues
	rec = serveREST(svc, "/v1/metrics/filters/http?resource=web")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &httpFilters) != nil ||
		len(httpFilters) != 1 || httpFilters[0].Filter != "statusCode" || strings.Join(httpFilters[0].Values, ",") != "200,404" {
		t.Fatalf("filters/http (Prom-only) = %d %s, want statusCode [200 404] alone", rec.Code, rec.Body)
	}
	// Cross-filtering with Loki unwired reports 503 LOG_STORE_UNAVAILABLE rather than silently ignoring the filter.
	if rec := serveREST(svc, "/v1/metrics/filters/http?resource=web&statusCode=404"); rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "LOG_STORE_UNAVAILABLE") {
		t.Errorf("narrowed filters/http without Loki = %d %s, want 503 LOG_STORE_UNAVAILABLE", rec.Code, rec.Body)
	}
	if rec := serveREST(svc, "/v1/metrics/filters/http?resource=web&statusCode=&statusCode=404"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("narrowed filters/http with leading empty statusCode without Loki = %d, want 503", rec.Code)
	}
	// With Loki wired, filters/http discovers real observed hosts and honors host/statusCode cross-filtering.
	svc.HTTPFilterValuesSource = func(_ context.Context, req HTTPFilterValuesRequest) (HTTPFilterValues, error) {
		switch {
		case slices.Equal(req.Hosts, []string{"api.example.com"}):
			return HTTPFilterValues{Hosts: []string{"api.example.com"}, StatusCodes: []string{"200", "404"}}, nil
		case slices.Equal(req.StatusCodes, []string{"5xx"}):
			return HTTPFilterValues{Hosts: []string{"err.example.com"}, StatusCodes: []string{"502"}}, nil
		default:
			return HTTPFilterValues{Hosts: []string{"api.example.com", "err.example.com"}, StatusCodes: []string{"200", "404", "502"}}, nil
		}
	}
	rec = serveREST(svc, "/v1/metrics/filters/http?resource=web")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &httpFilters) != nil ||
		len(httpFilters) != 2 || strings.Join(httpFilters[0].Values, ",") != "200,404,502" ||
		strings.Join(httpFilters[1].Values, ",") != "api.example.com,err.example.com" {
		t.Fatalf("filters/http with Loki = %d %s, want observed statusCodes and hosts", rec.Code, rec.Body)
	}
	rec = serveREST(svc, "/v1/metrics/filters/http?resource=web&host=api.example.com")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &httpFilters) != nil ||
		strings.Join(httpFilters[0].Values, ",") != "200,404" || strings.Join(httpFilters[1].Values, ",") != "api.example.com" {
		t.Fatalf("filters/http narrowed by host = %d %s, want statusCode [200 404] and host [api.example.com]", rec.Code, rec.Body)
	}
	rec = serveREST(svc, "/v1/metrics/filters/http?resource=web&statusCode=5xx")
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &httpFilters) != nil ||
		strings.Join(httpFilters[0].Values, ",") != "502" || strings.Join(httpFilters[1].Values, ",") != "err.example.com" {
		t.Fatalf("filters/http narrowed by statusCode = %d %s, want statusCode [502] and host [err.example.com]", rec.Code, rec.Body)
	}

	// Unwired Loki returns 503 for path filter suggestions instead of a silent [].
	rec = serveREST(svc, "/v1/metrics/filters/path?resource=web")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("filters/path without Loki = %d %s, want 503", rec.Code, rec.Body)
	}
	svc.PathFilterSuggestionsSource = func(_ context.Context, _ PathFilterSuggestionsRequest) ([]string, error) {
		return nil, nil
	}
	rec = serveREST(svc, "/v1/metrics/filters/path?resource=web")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("filters/path empty = %d %s, want []", rec.Code, rec.Body)
	}

	// Every filter read authorizes its resource: an unknown one is 404, never [].
	for _, path := range []string{"application", "http", "path"} {
		if rec := serveREST(svc, "/v1/metrics/filters/"+path+"?resource=nope"); rec.Code != http.StatusNotFound {
			t.Errorf("filters/%s unknown resource = %d, want 404", path, rec.Code)
		}
	}
}

func TestRESTDatastorePathsInferTheKindFromTheID(t *testing.T) {
	for resource, want := range map[string]string{
		"dpg-c185th5c2rvvnhbfiltg": DatastoreDatabase,
		"red-c185th5c2rvvnhbfiltg": DatastoreKeyValue,
		"srv-c185th5c2rvvnhbfiltg": DatastoreService,
		"crn-d0ibji4funbc73fd4h30": DatastoreService,
		"legacy-db-name":           DatastoreDatabase,
	} {
		if got := datastoreKindFor(resource); got != want {
			t.Errorf("datastoreKindFor(%q) = %q, want %q", resource, got, want)
		}
	}

	// A service, srv- or crn-, has no connections: Render answers it []
	// (read live 2026-12-22, w6/342), and an id that exists nowhere its
	// `not found: <id>`.
	for _, serviceID := range []string{"srv-c185th5c2rvvnhbfiltg", "crn-d0ibji4funbc73fd4h30"} {
		svc := newService(nil, nil, sampleApp(serviceID))
		rec := serveREST(svc, "/v1/metrics/active-connections?resource="+serviceID)
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Errorf("active-connections on %s = %d %s, want 200 []", serviceID, rec.Code, rec.Body)
		}
		missing := serviceID[:4] + "zzzzzzzzzzzzzzzzzzzz"
		rec = serveREST(svc, "/v1/metrics/active-connections?resource="+missing)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"not found: `+missing+`"`) {
			t.Errorf("active-connections on %s = %d %s, want 404 not found: <id>", missing, rec.Code, rec.Body)
		}
	}
}

// TestRenderAppMetricPathsAnswerForDatastores is w8/061 and w1/m180: Render
// scopes its cpu/memory/... paths to Postgres and Key Value too. cpu, memory
// and their limits answer from the datastore's own container (a Key Value's
// memory is its kv_memory series), and so does instance-count; bandwidth is
// Render's 404 for an id that is not a service (w6/318); every other path
// answers a datastore no series (w6/455), and a missing id is 404.
func TestRenderAppMetricPathsAnswerForDatastores(t *testing.T) {
	const kvID, pgID = "red-c185th5c2rvvnhbfiltg", "dpg-c185th5c2rvvnhbfiltg"
	svc := newService(nil, nil, sampleKeyValue(kvID), sampleDatabase(pgID, false))
	egressReads := 0
	svc.RequestMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		egressReads++
		return []MetricSeries{{Labels: map[string]string{}, Points: []MetricPoint{{Value: 512}}}}, nil
	}
	var asked KeyValueStatsRequest
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		asked = req
		return []MetricSeries{{Labels: map[string]string{}, Unit: unitBytes, Points: []MetricPoint{{Value: 4096}}}}, nil
	}
	var resources []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&resources)

	rec := serveREST(svc, "/v1/metrics/memory?resource="+kvID)
	got := seriesFrom(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(got) != 1 || got[0].Unit != unitBytes || got[0].Values[0].Value != 4096 || asked.Dimension != "memory" {
		t.Fatalf("Key Value memory = %d %s (asked %+v), want the kv_memory series", rec.Code, rec.Body, asked)
	}

	served := map[string]bool{"cpu": true, "memory": true, "cpu-limit": true, "memory-limit": true, "instance-count": true}
	for seg := range metricPaths {
		for _, id := range []string{kvID, pgID} {
			if seg == "memory" && id == kvID {
				continue
			}
			path := "/v1/metrics/" + seg + "?resource=" + id
			if seg == "http-latency" {
				path += "&quantile=0.95" // Render's REST requires it (w6/342)
			}
			rec := serveREST(svc, path)
			if seg == "bandwidth" {
				if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"not found: service: `+id+`"`) {
					t.Errorf("bandwidth on %s = %d %s, want Render's 404 for an id that is not a service", id, rec.Code, rec.Body)
				}
				continue
			}
			if served[seg] {
				if rec.Code != http.StatusOK || len(seriesFrom(t, rec.Body.Bytes())) != 1 {
					t.Errorf("%s on %s = %d %s, want the datastore container's series", seg, id, rec.Code, rec.Body)
				}
				continue
			}
			if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
				t.Errorf("%s on %s = %d %s, want 200 []", seg, id, rec.Code, rec.Body)
			}
		}
	}

	if egressReads != 0 {
		t.Errorf("the datastore paths read egress %d times, want none", egressReads)
	}

	for _, id := range []string{"red-zzzzzzzzzzzzzzzzzzzz", "dpg-zzzzzzzzzzzzzzzzzzzz"} {
		if rec := serveREST(svc, "/v1/metrics/memory?resource="+id); rec.Code != http.StatusNotFound {
			t.Errorf("memory on nonexistent %s = %d %s, want 404", id, rec.Code, rec.Body)
		}
		if rec := serveREST(svc, "/v1/metrics/cpu?resource="+id); rec.Code != http.StatusNotFound {
			t.Errorf("cpu on nonexistent %s = %d %s, want 404", id, rec.Code, rec.Body)
		}
	}
}

func TestMCPGetMetricsAnswersForDatastores(t *testing.T) {
	const kvID = "red-c185th5c2rvvnhbfiltg"
	svc := newService(nil, nil, samplePaidKeyValue(kvID))
	svc.KeyValueStats = func(context.Context, KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{}, Unit: unitBytes, Points: []MetricPoint{{Value: 4096}}}}, nil
	}
	var resources []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&resources)
	cs := mcpSession(t, svc)
	call := func(metricType string) *mcp.CallToolResult {
		t.Helper()
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "get_metrics",
			Arguments: map[string]any{"resourceId": kvID, "metricTypes": []string{metricType}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, metricType := range []string{"memory_usage", "cpu_usage", "cpu_limit", "memory_limit", "instance_count"} {
		if result := call(metricType); result.IsError {
			t.Fatalf("%s on a Key Value: %+v", metricType, result.Content)
		}
	}
	if len(resources) != 4 || resources[0].Container != keyValueContainer {
		t.Errorf("container reads = %+v, want cpu, both limits and the instance count from the valkey container", resources)
	}
	for _, metricType := range []string{"http_request_count", "http_latency", "cpu_target", "memory_target"} {
		if result := call(metricType); result.IsError || !strings.Contains(rendertest.MCPText(t, result), `"metrics":[{"type":"`+metricType+`","data":[]}]`) {
			t.Errorf("%s on a Key Value = %+v, want no series", metricType, result.Content)
		}
	}
}

func TestMCPGetMetricsAcceptsRenderMetricTypes(t *testing.T) {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
		// The kind refusal is judged after authorization, so the refused
		// service exists; an unknown id 404s instead.
	}), nil, sampleApp("web"), podWithLimits(webInst), sampleApp("srv-c185th5c2rvvnhbfiltg"))
	cs := mcpSession(t, svc)

	call := func(metricTypes ...string) *mcp.CallToolResult {
		t.Helper()
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "get_metrics",
			Arguments: map[string]any{"resourceId": "web", "metricTypes": metricTypes},
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for render, bex := range map[string]string{"cpu_usage": MetricCPU, "memory_usage": MetricMemory, "cpu_limit": MetricCPULimit} {
		renderResult, bexResult := call(render), call(bex)
		if renderResult.IsError || bexResult.IsError {
			t.Fatalf("%s/%s: isError render=%v bex=%v", render, bex, renderResult.IsError, bexResult.IsError)
		}
		gotResp := decodeGetMetrics(t, renderResult)
		got, want := gotResp.series(), decodeGetMetrics(t, bexResult).series()
		if len(got) == 0 || len(got) != len(want) || got[0].Values[0].Value != want[0].Values[0].Value {
			t.Errorf("%s = %+v, want the same series as %s %+v", render, got, bex, want)
		}
		if gotResp.Metrics[0].Type != render {
			t.Errorf("%s answered as type %q, want the requested name", render, gotResp.Metrics[0].Type)
		}
	}

	// Render's get_metrics reads a service's active connections through its
	// REST read, which answers [] (w6/342).
	none, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_metrics",
		Arguments: map[string]any{"resourceId": "srv-c185th5c2rvvnhbfiltg", "metricTypes": []string{"active_connections"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp := decodeGetMetrics(t, none); len(resp.Metrics) != 1 || resp.Metrics[0].Type != "active_connections" || resp.Metrics[0].Data == nil || len(resp.Metrics[0].Data) != 0 {
		t.Errorf("active_connections on a service = %+v, want its entry with no series", resp)
	}
	if result := call("not_a_metric"); !result.IsError {
		t.Error("an unknown metric type must still error")
	}
}

// TestDatastoreInstanceAndPercentageCrossSurfaceParity is w34/m589: REST,
// GraphQL metrics, and MCP get_metrics agree on datastore cpu/memory/limit
// instance filtering, percentage normalization, and replica aggregation for
// both Postgres and Key Value, and refuse unsupported combinations alike.
func TestDatastoreInstanceAndPercentageCrossSurfaceParity(t *testing.T) {
	const (
		pgID = "dpg-c185th5c2rvvnhbfiltg"
		kvID = "red-c185th5c2rvvnhbfiltg"
		ts   = "2026-11-23T12:00:00Z"
	)
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{
		webInst: {CPUCores: 0.5, MemoryBytes: 512 << 20},
	}), nil, sampleApp("web"), podWithLimits(webInst), sampleDatabase(pgID, true), samplePaidKeyValue(kvID))
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		switch req.Metric {
		case MetricCPU:
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitCores, Points: []MetricPoint{{Timestamp: ts, Value: 0.2}}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitCores, Points: []MetricPoint{{Timestamp: ts, Value: 0.6}}},
			}, nil
		case MetricCPULimit:
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitCores, Points: []MetricPoint{{Timestamp: ts, Value: 0.5}}},
				{Labels: map[string]string{"instance": req.Resource + "-2"}, Unit: unitCores, Points: []MetricPoint{{Timestamp: ts, Value: 1.0}}},
			}, nil
		case MetricMemoryLimit:
			return []MetricSeries{
				{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts, Value: float64(512 << 20)}}},
			}, nil
		default:
			return nil, nil
		}
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{
			{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: ts, Value: float64(256 << 20)}}},
		}, nil
	}

	cs := mcpSession(t, svc)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Key Value CPU filtered to replica 2 with percentage=true => 60% on REST, GraphQL, MCP.
	restRec := serveREST(svc, "/v1/metrics/cpu?resource="+kvID+"&instance="+kvID+"-2&percentage=true")
	if restRec.Code != http.StatusOK {
		t.Fatalf("REST kv cpu pct+instance = %d %s", restRec.Code, restRec.Body)
	}
	restSeries := seriesFrom(t, restRec.Body.Bytes())
	if len(restSeries) != 1 || restSeries[0].Unit != unitPercentage || !closeTo(restSeries[0].Values[0].Value, 60) {
		t.Fatalf("REST kv cpu pct+instance = %+v, want 1 series at 60%%", restSeries)
	}

	var gqlSeries []struct {
		Unit   string
		Labels []renderMetricLabel
		Values []struct{ Value float64 }
	}
	decodeGraphQLSeries(t, svc,
		`metrics(query: {filters: [{field: "RESOURCE", values: ["`+kvID+`"]}, {field: "INSTANCE", values: ["`+kvID+`-2"]}], name: "CPU", percentage: true})`,
		"unit labels { field value } values { value }", &gqlSeries)
	if len(gqlSeries) != 1 || gqlSeries[0].Unit != unitPercentage || !closeTo(gqlSeries[0].Values[0].Value, 60) ||
		labelValue(gqlSeries[0].Labels, "RESOURCE") != kvID || labelValue(gqlSeries[0].Labels, "INSTANCE") == "" {
		t.Fatalf("GraphQL kv cpu pct+instance = %+v, want 1 series at 60%% with RESOURCE & INSTANCE labels", gqlSeries)
	}

	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": kvID, "metricTypes": []string{"cpu_usage"}, "instance": []string{kvID + "-2"}, "percentage": true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	mcpGot := decodeGetMetrics(t, mcpRes)
	if len(mcpGot.Metrics) != 1 || len(mcpGot.Metrics[0].Data) != 1 ||
		mcpGot.Metrics[0].Data[0].Unit != unitPercentage || !closeTo(mcpGot.Metrics[0].Data[0].Values[0].Value, 60) {
		t.Fatalf("MCP kv cpu pct+instance = %+v, want 1 series at 60%%", mcpGot)
	}

	// 1b. A Postgres's series name no instance, so an id of one is refused
	// on REST, GraphQL and MCP, as Render's reads refuse it (w6/371).
	const pgRefusal = "invalid instance ID " + pgID + "-2"
	if rec := serveREST(svc, "/v1/metrics/cpu?resource="+pgID+"&instance="+pgID+"-2&percentage=true"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"`+pgRefusal+`"`) {
		t.Errorf("REST pg cpu instance = %d %s, want 400 %q", rec.Code, rec.Body, pgRefusal)
	}
	gqlPG := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + pgID + `"]}, {field: "INSTANCE", values: ["` + pgID + `-2"]}], name: "CPU", percentage: true}) { series { unit } } }`,
	})
	if len(gqlPG.Errors) == 0 || gqlPG.Errors[0].Message != pgRefusal {
		t.Errorf("GraphQL pg CPU INSTANCE: errors=%v, want %q", gqlPG.Errors, pgRefusal)
	}
	mcpPG, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": pgID, "metricTypes": []string{"cpu_usage"}, "instance": []string{pgID + "-2"}, "percentage": true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	var mcpPGText strings.Builder
	for _, c := range mcpPG.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			mcpPGText.WriteString(tc.Text)
		}
	}
	if !mcpPG.IsError || !strings.Contains(mcpPGText.String(), pgRefusal) {
		t.Errorf("MCP pg cpu_usage instance = %s, want the error %q", mcpPGText.String(), pgRefusal)
	}

	// 2. Postgres CPU percentage + AVG across both replicas: avg(40%, 60%) = 50% on REST, GraphQL, MCP.
	restAvg := seriesFrom(t, serveREST(svc, "/v1/metrics/cpu?resource="+pgID+"&percentage=true&aggregateAllMethod=AVG").Body.Bytes())
	var gqlAvg []struct {
		Unit   string
		Values []struct{ Value float64 }
	}
	decodeGraphQLSeries(t, svc,
		`metrics(query: {filters: [{field: "RESOURCE", values: ["`+pgID+`"]}], name: "CPU", percentage: true, aggregateAllMethod: "AVG"})`,
		"unit values { value }", &gqlAvg)
	mcpAvgRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": pgID, "metricTypes": []string{"cpu_usage"}, "percentage": true, "aggregateAllMethod": "AVG",
	}})
	if err != nil {
		t.Fatal(err)
	}
	mcpAvg := decodeGetMetrics(t, mcpAvgRes).series()
	if len(restAvg) != 1 || !closeTo(restAvg[0].Values[0].Value, 50) ||
		len(gqlAvg) != 1 || !closeTo(gqlAvg[0].Values[0].Value, 50) ||
		len(mcpAvg) != 1 || !closeTo(mcpAvg[0].Values[0].Value, 50) {
		t.Fatalf("AVG percentage mismatch: REST=%+v GraphQL=%+v MCP=%+v, want 50%%", restAvg, gqlAvg, mcpAvg)
	}

	// 3. Key Value memory with percentage=true => 50% (256Mi/512Mi) on REST, GraphQL, MCP.
	restKV := seriesFrom(t, serveREST(svc, "/v1/metrics/memory?resource="+kvID+"&percentage=true").Body.Bytes())
	var gqlKV []struct {
		Unit   string
		Values []struct{ Value float64 }
	}
	decodeGraphQLSeries(t, svc,
		`metrics(query: {filters: [{field: "RESOURCE", values: ["`+kvID+`"]}], name: "MEMORY", percentage: true})`,
		"unit values { value }", &gqlKV)
	mcpKVRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": kvID, "metricTypes": []string{"memory_usage"}, "percentage": true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	mcpKV := decodeGetMetrics(t, mcpKVRes).series()
	if len(restKV) != 1 || restKV[0].Unit != unitPercentage || !closeTo(restKV[0].Values[0].Value, 50) ||
		len(gqlKV) != 1 || gqlKV[0].Unit != unitPercentage || !closeTo(gqlKV[0].Values[0].Value, 50) ||
		len(mcpKV) != 1 || mcpKV[0].Unit != unitPercentage || !closeTo(mcpKV[0].Values[0].Value, 50) {
		t.Fatalf("KV memory pct mismatch: REST=%+v GraphQL=%+v MCP=%+v, want 50%%", restKV, gqlKV, mcpKV)
	}

	// 4. Unknown instance returns empty [] on all three surfaces (never
	// broadening). REST refuses an id of no instance's shape, as Render's
	// does (w6/342).
	if rec := serveREST(svc, "/v1/metrics/cpu-limit?resource="+kvID+"&instance="+kvID+"-zzzzz"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("REST unknown instance on cpu-limit = %d %s, want 200 []", rec.Code, rec.Body)
	}
	if rec := serveREST(svc, "/v1/metrics/cpu-limit?resource="+pgID+"&instance=nope"); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"invalid instance id: nope"`) {
		t.Errorf("REST malformed instance on cpu-limit = %d %s, want Render's 400", rec.Code, rec.Body)
	}
	var gqlEmpty []struct{ Unit string }
	decodeGraphQLSeries(t, svc,
		`metrics(query: {filters: [{field: "RESOURCE", values: ["`+pgID+`"]}, {field: "INSTANCE", values: ["nope"]}], name: "CPU_LIMIT"})`,
		"unit", &gqlEmpty)
	if len(gqlEmpty) != 0 {
		t.Errorf("GraphQL unknown instance on CPU_LIMIT = %+v, want []", gqlEmpty)
	}
	mcpEmptyRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": pgID, "metricTypes": []string{"cpu_limit"}, "instance": []string{"nope"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, mcpEmptyRes).series(); len(got) != 0 {
		t.Errorf("MCP unknown instance on cpu_limit = %+v, want []", got)
	}

	// 5. Mixed service + datastore RESOURCE array on GraphQL metrics works alongside REST.
	var gqlMixed []struct {
		Labels []renderMetricLabel
	}
	decodeGraphQLSeries(t, svc,
		`metrics(query: {filters: [{field: "RESOURCE", values: ["web", "`+pgID+`"]}], name: "CPU"})`,
		"labels { field value }", &gqlMixed)
	if len(gqlMixed) != 3 {
		t.Errorf("GraphQL mixed web + pg CPU series = %d, want 3 (1 web + 2 pg)", len(gqlMixed))
	}

	// 6. Percentage on a limit is refused by REST and GraphQL, which name one
	// metric per read. MCP sends it to the cpu and memory reads only, as
	// Render's server sends its type-specific arguments (w37/m926): the limit
	// beside a CPU percentage reads in cores.
	if rec := serveREST(svc, "/v1/metrics/cpu-limit?resource="+pgID+"&percentage=true"); rec.Code != http.StatusBadRequest {
		t.Errorf("REST cpu-limit percentage=true on pg = %d, want 400", rec.Code)
	}
	gqlErr := graphql.Do(graphql.Params{
		Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + pgID + `"]}], name: "CPU_LIMIT", percentage: true}) { series { unit } } }`,
	})
	if len(gqlErr.Errors) == 0 || !strings.Contains(gqlErr.Errors[0].Message, "percentage applies only to cpu and memory") {
		t.Errorf("GraphQL CPU_LIMIT percentage:true on pg: errors=%v, want the percentage refusal", gqlErr.Errors)
	}
	mixed, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": pgID, "metricTypes": []string{"cpu_usage", "cpu_limit"}, "percentage": true,
	}})
	if err != nil || mixed.IsError {
		t.Fatalf("MCP cpu_usage+cpu_limit percentage:true on pg = err:%v result:%+v, want both read", err, mixed)
	}
	units := map[string]string{}
	for _, m := range decodeGetMetrics(t, mixed).Metrics {
		for _, d := range m.Data {
			units[m.Type] = d.Unit
		}
	}
	if units["cpu_usage"] != unitPercentage || units["cpu_limit"] != unitCores {
		t.Errorf("MCP mixed percentage units = %v, want cpu_usage in %s and cpu_limit in %s", units, unitPercentage, unitCores)
	}
}

// TestMultiValueStatusCodeFilteringAcrossSurfaces is w34/010: GraphQL
// STATUS_CODE passes every value through and returns the ORed union across
// both Loki and Prometheus paths, rejects any invalid member with 400 before
// touching a backend, and leaves single-value queries unchanged. REST takes
// one integer, as Render's live read does, and refuses a class or a second
// value in Render's sentences before touching a backend (w6/342).
func TestMultiValueStatusCodeFilteringAcrossSurfaces(t *testing.T) {
	samples := map[string]float64{"200": 10, "404": 3, "500": 2, "502": 4, "503": 1}
	pointTS := fixedClock().Format(time.RFC3339)

	// evalSource mirrors how PromQL `code=~` and LogQL `status=~` evaluate
	// codesMatcher(req.StatusCodes) as a full-string regex over observed codes.
	evalSource := func(recorded *[]RequestMetricsRequest) RequestMetricsSource {
		return func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
			*recorded = append(*recorded, req)
			var re *regexp.Regexp
			if pat := codesMatcher(req.StatusCodes); pat != "" {
				re = regexp.MustCompile("^(?:" + pat + ")$")
			}
			var sum float64
			for code, count := range samples {
				if re == nil || re.MatchString(code) {
					sum += count
				}
			}
			return []MetricSeries{{Labels: map[string]string{}, Unit: unitCount, Points: []MetricPoint{{Timestamp: pointTS, Value: sum}}}}, nil
		}
	}

	for _, backend := range []struct {
		name     string
		withLoki bool
	}{
		{"loki", true},
		{"prometheus", false},
	} {
		t.Run(backend.name, func(t *testing.T) {
			var promCalls, lokiCalls []RequestMetricsRequest
			svc := newService(nil, evalSource(&promCalls), sampleApp("web"))
			if backend.withLoki {
				svc.RequestLogMetrics = evalSource(&lokiCalls)
			}
			schema, err := gqlSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			lastCalls := func() *[]RequestMetricsRequest {
				if backend.withLoki {
					return &lokiCalls
				}
				return &promCalls
			}

			const oneValue = "field statusCode only accepts one value"
			for _, tc := range []struct {
				name        string
				restQuery   string
				restRefusal string
				gqlValues   string
				wantCodes   []string
				wantSum     float64
			}{
				{"single class unchanged", "statusCode=5xx", "invalid filter parameter: could not parse input 5xx for field statusCode", `["5xx"]`, []string{"5xx"}, 7},
				{"single exact unchanged", "statusCode=500", "", `["500"]`, []string{"500"}, 2},
				{"multi class OR", "statusCode=4xx&statusCode=5xx", oneValue, `["4xx", "5xx"]`, []string{"4xx", "5xx"}, 10},
				{"multi exact OR", "statusCode=500&statusCode=502", oneValue, `["500", "502"]`, []string{"500", "502"}, 6},
				{"mixed class and exact OR", "statusCode=4xx&statusCode=500&statusCode=502", oneValue, `["4xx", "500", "502"]`, []string{"4xx", "500", "502"}, 9},
			} {
				t.Run(tc.name, func(t *testing.T) {
					before := len(*lastCalls())
					rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&"+tc.restQuery)
					if tc.restRefusal != "" {
						if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"`+tc.restRefusal+`"`) || len(*lastCalls()) != before {
							t.Errorf("REST %s = %d %s, want 400 %q before any read", tc.restQuery, rec.Code, rec.Body, tc.restRefusal)
						}
					} else {
						if rec.Code != http.StatusOK {
							t.Fatalf("REST %s = %d %s", tc.restQuery, rec.Code, rec.Body)
						}
						restSeries := seriesFrom(t, rec.Body.Bytes())
						if len(restSeries) != 1 || len(restSeries[0].Values) != 1 || restSeries[0].Values[0].Value != tc.wantSum {
							t.Fatalf("REST %s = %+v, want sum %v", tc.restQuery, restSeries, tc.wantSum)
						}
						calls := *lastCalls()
						if got := calls[len(calls)-1].StatusCodes; !slices.Equal(got, tc.wantCodes) {
							t.Errorf("REST passed StatusCodes=%v, want %v", got, tc.wantCodes)
						}
					}

					var gqlSeries []struct {
						Values []struct{ Value float64 }
					}
					decodeGraphQLSeries(t, svc,
						`metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}, {field: "STATUS_CODE", values: `+tc.gqlValues+`}], name: "HTTP_REQUESTS"})`,
						"values { value }", &gqlSeries)
					if len(gqlSeries) != 1 || len(gqlSeries[0].Values) != 1 || gqlSeries[0].Values[0].Value != tc.wantSum {
						t.Fatalf("GraphQL %s = %+v, want sum %v", tc.gqlValues, gqlSeries, tc.wantSum)
					}
					calls := *lastCalls()
					if got := calls[len(calls)-1].StatusCodes; !slices.Equal(got, tc.wantCodes) {
						t.Errorf("GraphQL passed StatusCodes=%v, want %v", got, tc.wantCodes)
					}
				})
			}

			// REST reads a code with leading zeros as Render does, and one no
			// response carries matches nothing: [] with no read.
			before := len(*lastCalls())
			if rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&statusCode=0502"); rec.Code != http.StatusOK || seriesFrom(t, rec.Body.Bytes())[0].Values[0].Value != samples["502"] {
				t.Errorf("REST statusCode=0502 = %d %s, want 502's count", rec.Code, rec.Body)
			}
			for _, code := range []string{"999", "-1", "0", "99"} {
				rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&statusCode="+code)
				if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
					t.Errorf("REST statusCode=%s = %d %s, want 200 []", code, rec.Code, rec.Body)
				}
			}
			if got := len(*lastCalls()) - before; got != 1 {
				t.Errorf("REST reads = %d, want only statusCode=0502's", got)
			}
			for query, want := range map[string]string{
				"statusCode=500,502": oneValue,
				"statusCode=":        "invalid filter parameter: could not parse input  for field statusCode",
				"statusCode=%20200":  "invalid filter parameter: could not parse input for field statusCode",
				"statusCode=2e2":     "invalid filter parameter: could not parse input 2e2 for field statusCode",
			} {
				rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&"+query)
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"message":"`+want+`"`) {
					t.Errorf("REST %s = %d %s, want 400 %q", query, rec.Code, rec.Body, want)
				}
			}

			// Invalid member in a multi-value list must 400 without touching any backend.
			beforeProm, beforeLoki := len(promCalls), len(lokiCalls)
			if rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&statusCode=200&statusCode=bogus"); rec.Code != http.StatusBadRequest {
				t.Errorf("REST invalid second statusCode = %d %s, want 400", rec.Code, rec.Body)
			}
			res := graphql.Do(graphql.Params{
				Schema: schema, Context: context.Background(),
				RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}, {field: "STATUS_CODE", values: ["200", "bogus"]}], name: "HTTP_REQUESTS"}) { series { unit } } }`,
			})
			if len(res.Errors) == 0 {
				t.Error("GraphQL invalid second STATUS_CODE: want error, got none")
			}
			if len(promCalls) != beforeProm || len(lokiCalls) != beforeLoki {
				t.Errorf("invalid statusCode reached a backend: prom +%d loki +%d", len(promCalls)-beforeProm, len(lokiCalls)-beforeLoki)
			}
		})
	}
}

// TestMCPActiveConnectionsHonorsSharedFilters: MCP get_metrics routes
// active_connections around datastoreAppMetric (it builds its own query in
// activeConnections), so the shared percentage/instance/aggregate contract has
// to hold in that branch too — an answer in absolute counts to a percentage
// request, or every instance to an instance filter, is the wrong shape, and an
// unresolved selector must narrow to empty, never broaden.
func TestMCPActiveConnectionsHonorsSharedFilters(t *testing.T) {
	const (
		pgID = "dpg-c185th5c2rvvnhbfiltg"
		kvID = "red-c185th5c2rvvnhbfiltg"
		ts   = "2026-11-23T12:00:00Z"
	)
	svc := newService(nil, nil, sampleApp("web"), sampleDatabase(pgID, true), sampleKeyValue(kvID))
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		return []MetricSeries{
			{Labels: map[string]string{"instance": req.Cluster + "-1"}, Unit: unitCount, Points: []MetricPoint{{Timestamp: ts, Value: 10}}},
			{Labels: map[string]string{"instance": req.Cluster + "-2"}, Unit: unitCount, Points: []MetricPoint{{Timestamp: ts, Value: 30}}},
		}, nil
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		if req.Dimension != "connections" {
			t.Errorf("kv active_connections read dimension = %q, want connections", req.Dimension)
			return nil, nil
		}
		return []MetricSeries{
			{Labels: map[string]string{"instance": req.Resource + "-0"}, Unit: unitCount, Points: []MetricPoint{{Timestamp: ts, Value: 4}}},
			{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitCount, Points: []MetricPoint{{Timestamp: ts, Value: 6}}},
		}, nil
	}
	cs := mcpSession(t, svc)
	call := func(args map[string]any) (*mcp.CallToolResult, error) {
		return cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
	}

	// 1. A Postgres's series name no instance, so an instance of one is
	// refused, as Render's active-connections refuses it (w6/371).
	filtered, err := call(map[string]any{
		"resourceId": pgID, "metricTypes": []string{"active_connections"}, "instance": []string{pgID + "-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !filtered.IsError || len(filtered.Content) == 0 || !strings.Contains(filtered.Content[0].(*mcp.TextContent).Text, "invalid instance ID "+pgID+"-2") {
		t.Errorf("MCP active_connections Postgres instance = %+v, want Render's refusal", filtered.Content)
	}

	// 2. An unresolved instance narrows to empty — never broadens to all instances.
	unresolved, err := call(map[string]any{
		"resourceId": pgID, "metricTypes": []string{"active_connections"}, "instance": []string{"nope"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, unresolved).series(); len(got) != 0 {
		t.Errorf("MCP active_connections unresolved instance = %+v, want []", got)
	}

	// 3. Percentage has no connection-count denominator: the verb refuses it,
	// and MCP sends it to the cpu and memory reads only (w37/m926), so the
	// connections read in counts beside a CPU percentage.
	if _, err := svc.activeConnections(context.Background(), MetricQuery{Percentage: true}, pgID); !errors.Is(err, errPercentageNotApplicable) {
		t.Errorf("activeConnections percentage:true = %v, want the percentage refusal", err)
	}
	counts, err := call(map[string]any{
		"resourceId": pgID, "metricTypes": []string{"active_connections"}, "percentage": true,
	})
	if err != nil || counts.IsError {
		t.Fatalf("MCP active_connections percentage:true = err:%v result:%+v, want the counts", err, counts)
	}
	if got := decodeGetMetrics(t, counts).series(); len(got) != 2 || got[0].Unit != unitUnitless {
		t.Errorf("MCP active_connections percentage:true = %+v, want the 2 count series", got)
	}

	// 4. Replica aggregation applies to the per-instance connection series.
	avg, err := call(map[string]any{
		"resourceId": pgID, "metricTypes": []string{"active_connections"}, "aggregateAllMethod": "AVG",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, avg).series(); len(got) != 1 || got[0].Unit != unitUnitless || got[0].Values[0].Value != 20 {
		t.Errorf("MCP active_connections AVG = %+v, want 1 count series at 20", got)
	}

	// 5. A Key Value's instance filter narrows to the selected instance.
	kv, err := call(map[string]any{
		"resourceId": kvID, "metricTypes": []string{"active_connections"}, "instance": []string{kvID + "-0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, kv).series(); len(got) != 1 || got[0].Values[0].Value != 4 {
		t.Errorf("MCP kv active_connections instance filter = %+v, want the 1 series at 4", got)
	}
}

// renderMetricsTypes pins Render's MCP get_metrics enum
// (render-oss/render-mcp-server pkg/metrics/tools.go): every name maps to a
// metric id the Metrics verb or the datastore route knows, so dropping one is a
// test failure rather than a silent regression.
func TestEveryRenderMCPMetricTypeIsKnown(t *testing.T) {
	known := map[string]bool{
		MetricCPU: true, MetricMemory: true, MetricInstanceCount: true, MetricHTTPRequests: true,
		MetricHTTPLatency: true, MetricBandwidth: true, MetricCPULimit: true, MetricMemoryLimit: true,
		MetricCPUTarget: true, MetricMemoryTarget: true,
	}
	for _, name := range []string{
		"cpu_usage", "memory_usage", "http_request_count", "active_connections", "instance_count",
		"http_latency", "cpu_limit", "cpu_target", "memory_limit", "memory_target", "bandwidth_usage",
	} {
		if name == renderActiveConnections {
			continue
		}
		if !known[metricIDFor(name)] {
			t.Errorf("Render metric type %q maps to %q, which the Metrics verb does not serve", name, metricIDFor(name))
		}
	}
}
