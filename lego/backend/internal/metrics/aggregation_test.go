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
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w6/m1168: Render's REST aggregationMethod collapses a read's series into one
// with no labels (restAggregation); MCP's cpuUsageAggregationMethod is the
// same parameter on its cpu read, and GraphQL's is the dashboard's own.

func TestCPUUsageQueryIsThePlainMean(t *testing.T) {
	const m = `namespace="tea-x"`
	for step, lookback := range map[time.Duration]int64{time.Minute: 60, 5 * time.Minute: 300} {
		got := resourceUsageQuery(MetricCPU, m, step)
		want := fmt.Sprintf(`sum by (pod) (max by (pod, container) (%s))`, cadvisorRate(`container_cpu_usage_seconds_total{namespace="tea-x"}`, lookback))
		if got != want {
			t.Errorf("cpu at a %s step = %s, want the plain mean %s", step, got, want)
		}
	}
}

// aggregationFixture serves cpu and memory from a ranged source: web's two
// instances and api's one, at three minutes before the fixed clock.
//
//	        t0   t1   t2
//	web-1   0.2  0.6
//	web-2   0.4  0.2  0.8
//	api-1        1.0
func aggregationFixture(t *testing.T) (svc *Service, at func(int) string) {
	t.Helper()
	svc = newService(nil, nil, sampleApp("web"), sampleApp("api"),
		podWithLimitsFor("web", "web-1"), podWithLimitsFor("web", "web-2"), podWithLimitsFor("api", "api-1"))
	at = func(i int) string { return fixedClock().Add(time.Duration(i-3) * time.Minute).Format(time.RFC3339) }
	svc.ResourceMetricsRange = func(_ context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		unit := resourceUnit(req.Metric)
		if req.App == "api" {
			return []MetricSeries{{Labels: map[string]string{"instance": "api-1"}, Unit: unit, Points: []MetricPoint{{Timestamp: at(1), Value: 1}}}}, nil
		}
		return []MetricSeries{
			{Labels: map[string]string{"instance": "web-1"}, Unit: unit, Points: []MetricPoint{{Timestamp: at(0), Value: 0.2}, {Timestamp: at(1), Value: 0.6}}},
			{Labels: map[string]string{"instance": "web-2"}, Unit: unit, Points: []MetricPoint{{Timestamp: at(0), Value: 0.4}, {Timestamp: at(1), Value: 0.2}, {Timestamp: at(2), Value: 0.8}}},
		}, nil
	}
	return svc, at
}

// wantCollapsed fails unless series is one series with no labels holding want
// at the timestamps at names.
func wantCollapsed(t *testing.T, what string, series []renderMetricSeries, at func(int) string, want ...float64) {
	t.Helper()
	if len(series) != 1 || len(series[0].Labels) != 0 || len(series[0].Values) != len(want) {
		t.Fatalf("%s = %+v, want one series with no labels and %d values", what, series, len(want))
	}
	for i, v := range series[0].Values {
		if v.Timestamp != at(i) || math.Abs(v.Value-want[i]) > 1e-9 {
			t.Errorf("%s value %d = %+v, want %v at %s", what, i, v, want[i], at(i))
		}
	}
}

func TestRESTAggregationMethodCollapsesTheSeriesAcrossInstancesAndResources(t *testing.T) {
	svc, at := aggregationFixture(t)
	for _, metric := range []string{"cpu", "memory"} {
		read := func(query string) []renderMetricSeries {
			t.Helper()
			rec := serveREST(svc, "/v1/metrics/"+metric+"?"+query)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s?%s = %d %s", metric, query, rec.Code, rec.Body)
			}
			return seriesFrom(t, rec.Body.Bytes())
		}
		both := "resource=web&resource=api&aggregationMethod="
		// At each timestamp, of the series present there.
		wantCollapsed(t, metric+" MAX", read(both+"MAX"), at, 0.4, 1, 0.8)
		wantCollapsed(t, metric+" max", read(both+"max"), at, 0.4, 1, 0.8)
		wantCollapsed(t, metric+" MIN", read(both+"MIN"), at, 0.2, 0.2, 0.8)
		wantCollapsed(t, metric+" AVG", read(both+"AVG"), at, 0.3, 0.6, 0.8)
		// One instance's values exactly: not a reduction within each step.
		apiAt := func(int) string { return at(1) }
		for _, method := range []string{"AVG", "MIN", "MAX"} {
			wantCollapsed(t, metric+" api "+method, read("resource=api&aggregationMethod="+method), apiAt, 1)
		}
		// NONE and a blank value answer every series with its labels.
		for _, query := range []string{both + "NONE", both, "resource=web&resource=api"} {
			series := read(query)
			if len(series) != 3 {
				t.Errorf("%s?%s = %+v, want the three instances' series", metric, query, series)
			}
			for _, ser := range series {
				if labelValue(ser.Labels, "resource") == "" {
					t.Errorf("%s?%s series %+v lost its resource label", metric, query, ser)
				}
			}
		}
	}
}

func TestMCPCPUUsageAggregationMethodAnswersWhatRESTAnswers(t *testing.T) {
	svc, at := aggregationFixture(t)
	for _, method := range []string{"AVG", "MIN", "MAX"} {
		res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
			"resourceId": "web", "metricTypes": []string{"cpu_usage", "memory_usage"}, "cpuUsageAggregationMethod": method,
		}})
		if err != nil {
			t.Fatal(err)
		}
		got := decodeGetMetrics(t, res)
		if len(got.Metrics) != 2 {
			t.Fatalf("MCP %s metrics = %+v, want cpu_usage and memory_usage", method, got.Metrics)
		}
		rest := seriesFrom(t, serveREST(svc, "/v1/metrics/cpu?resource=web&aggregationMethod="+method).Body.Bytes())
		if !reflect.DeepEqual(got.Metrics[0].Data, rest) {
			t.Errorf("MCP cpu_usage %s = %+v, want REST's %+v", method, got.Metrics[0].Data, rest)
		}
		wantCollapsed(t, "MCP cpu_usage "+method, got.Metrics[0].Data, at, map[string][]float64{
			"AVG": {0.3, 0.4, 0.8}, "MIN": {0.2, 0.2, 0.8}, "MAX": {0.4, 0.6, 0.8},
		}[method]...)
		// Render's MCP server sends it to the cpu read alone.
		if len(got.Metrics[1].Data) != 2 {
			t.Errorf("MCP memory_usage beside cpu %s = %+v, want both instances' series", method, got.Metrics[1].Data)
		}
	}
	// Omitted, Render's server sends REST none: every instance's series.
	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resourceId": "web", "metricTypes": []string{"cpu_usage"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeGetMetrics(t, res); len(got.series()) != 2 {
		t.Errorf("MCP cpu_usage with no method = %+v, want both instances' series", got.series())
	}
}

// GraphQL's aggregationMethod is Render's dashboard's, its Aggregation
// control (w2/m852): it reduces a resource's instances and keeps the resource.
func TestGraphQLAggregationMethodStaysTheDashboards(t *testing.T) {
	svc, _ := aggregationFixture(t)
	var series []renderMetricSeries
	decodeGraphQLSeries(t, svc, `metrics(query: {filters: [{field: "RESOURCE", values: ["web", "api"]}], name: "CPU", aggregationMethod: "MAX"})`, "labels { field value }", &series)
	if len(series) != 2 {
		t.Fatalf("GraphQL CPU MAX = %+v, want one series per resource", series)
	}
	for _, ser := range series {
		if labelValue(ser.Labels, "aggregate") != "MAX" || labelValue(ser.Labels, filterFieldResource) == "" {
			t.Errorf("GraphQL CPU MAX series %+v, want each resource's instances reduced", ser)
		}
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "CPU", aggregationMethod: "P99"}) { series { unit } } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "aggregationMethod must be one of NONE|MIN|AVG|MAX|SUM|QUANTILE") {
		t.Errorf("GraphQL unknown method errors = %v, want the dashboard's refusal", res.Errors)
	}
}

func TestRESTAggregationMethodCollapsesADatastoresCPU(t *testing.T) {
	const pgID = "dpg-c185th5c2rvvnhbfiltg"
	svc := newService(nil, nil, sampleDatabase(pgID, false))
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)
	rec := serveREST(svc, "/v1/metrics/cpu?resource="+pgID+"&aggregationMethod=MAX")
	if rec.Code != http.StatusOK {
		t.Fatalf("REST datastore cpu MAX = %d %s", rec.Code, rec.Body)
	}
	if series := seriesFrom(t, rec.Body.Bytes()); len(series) != 1 || len(series[0].Labels) != 0 {
		t.Errorf("REST datastore cpu MAX = %+v, want one series with no labels", series)
	}
	if len(asked) != 1 {
		t.Fatalf("datastore reads = %+v, want one cpu read", asked)
	}
	if q := promDatastoreResourceQuery(asked[0]); strings.Contains(q, "max_over_time") {
		t.Errorf("datastore cpu query = %s, want the plain mean, not the most inside a step", q)
	}
}

// The datastore reads and the request reads take their methods as Render's
// do (w6/m1168): postgres-database-size collapses its series as cpu does;
// disk-usage, disk-capacity and replication-lag keep each resource's series,
// as Render kept its one Postgres's; http-requests' SUM and http-latency's one
// value answer the series unchanged.
func TestRESTDatastoreAndRequestReadsTakeTheirMethodsAsRendersDo(t *testing.T) {
	const pgA, pgB = "dpg-c185th5c2rvvnhbfiltg", "dpg-c185th5c2rvvnhbfilug"
	at := func(i int) string { return fixedClock().Add(time.Duration(i-3) * time.Minute).Format(time.RFC3339) }
	sizes := map[string][2][]float64{pgA: {{10, 30}, {20, 5}}, pgB: {{40}, {}}}
	svc := newService(nil, groupedRequestSource(t), sampleApp("web"), sampleDatabase(pgA, false), sampleDatabase(pgB, false))
	svc.PostgresGauges = func(_ context.Context, req PostgresGaugeRequest) ([]MetricSeries, error) {
		var out []MetricSeries
		for i, db := range []string{"app", "postgres"} {
			ser := MetricSeries{Labels: map[string]string{LabelDatabaseName: db}, Unit: unitBytes}
			for j, v := range sizes[req.Cluster][i] {
				ser.Points = append(ser.Points, MetricPoint{Timestamp: at(j), Value: v})
			}
			if len(ser.Points) > 0 {
				out = append(out, ser)
			}
		}
		return out, nil
	}
	svc.DiskUsage = staticDiskUsage([]MetricSeries{{Labels: map[string]string{"instance": "pg-1"}, Unit: unitBytes, Points: []MetricPoint{{Timestamp: at(0), Value: 5}}}})
	read := func(path string) []renderMetricSeries {
		t.Helper()
		rec := serveREST(svc, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		series := seriesFrom(t, rec.Body.Bytes())
		// A pod this fixture names no UID of reads a new instance id each
		// time; the series are the same.
		for _, ser := range series {
			for i := range ser.Labels {
				if ser.Labels[i].Field == "instance" {
					ser.Labels[i].Value = "?"
				}
			}
		}
		return series
	}

	sizeOf := "/v1/metrics/postgres-database-size?resource=" + pgA + "&resource=" + pgB + "&aggregationMethod="
	wantCollapsed(t, "database size MAX", read(sizeOf+"MAX"), at, 40, 30)
	wantCollapsed(t, "database size MIN", read(sizeOf+"MIN"), at, 10, 5)
	wantCollapsed(t, "database size AVG", read(sizeOf+"AVG"), at, 70.0/3, 17.5)
	if got := read(sizeOf + "NONE"); len(got) != 3 {
		t.Errorf("database size NONE = %+v, want each database's series", got)
	}

	for path, method := range map[string]string{
		"/v1/metrics/disk-usage?resource=" + pgA:             "AVG",
		"/v1/metrics/disk-capacity?resource=" + pgA:          "MAX",
		"/v1/metrics/replication-lag?resource=" + pgA:        "AVG",
		"/v1/metrics/http-requests?resource=web":             "SUM",
		"/v1/metrics/http-latency?resource=web&quantile=0.5": "bogus",
	} {
		plain := read(path)
		if got := read(path + "&aggregationMethod=" + method); !reflect.DeepEqual(got, plain) {
			t.Errorf("GET %s with %s = %+v, want the series as without it: %+v", path, method, got, plain)
		}
	}
	if got := read("/v1/metrics/disk-usage?resource=" + pgA + "&aggregationMethod=MAX"); len(got) != 1 || labelValue(got[0].Labels, "resource") != pgA {
		t.Errorf("disk-usage MAX = %+v, want its one series with its resource label", got)
	}
}

func TestHostBreakdownReadsTheRequestLogStoreOnly(t *testing.T) {
	counterCalled := false
	counter := func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		counterCalled = true
		return []MetricSeries{{Points: []MetricPoint{{Value: 9}}}}, nil
	}
	svc := newService(nil, counter, sampleApp("web"), podFor("web", webInst))
	var lokiAsked RequestMetricsRequest
	lokiErr := error(nil)
	svc.RequestLogMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		lokiAsked = req
		if lokiErr != nil {
			return nil, lokiErr
		}
		return []MetricSeries{
			{Labels: map[string]string{"host": "a.example"}, Points: []MetricPoint{{Value: 3}}},
			{Labels: map[string]string{"host": "b.example"}, Points: []MetricPoint{{Value: 4}}},
		}, nil
	}

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=host")
	if rec.Code != http.StatusOK {
		t.Fatalf("aggregateBy=host = %d %s", rec.Code, rec.Body)
	}
	if lokiAsked.GroupBy != groupByHost {
		t.Errorf("Loki GroupBy = %q, want host", lokiAsked.GroupBy)
	}
	series := seriesFrom(t, rec.Body.Bytes())
	if len(series) != 2 || labelValue(series[0].Labels, "host") != "a.example" || labelValue(series[1].Labels, "host") != "b.example" {
		t.Errorf("series = %+v, want one per host labelled host", series)
	}

	// A Loki failure is an error, never the host-less counter.
	lokiErr = errors.New("loki down")
	if rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&aggregateBy=host"); rec.Code < 500 {
		t.Errorf("host breakdown with Loki down = %d, want a server error", rec.Code)
	}
	if counterCalled {
		t.Error("host breakdown fell back to the Traefik counter")
	}
	// The ungrouped count keeps its counter fallback.
	if rec := serveREST(svc, "/v1/metrics/http-requests?resource=web"); rec.Code != http.StatusOK || !counterCalled {
		t.Errorf("ungrouped count with Loki down = %d (counter called %v), want the counter fallback", rec.Code, counterCalled)
	}

	// Render's live http-latency breaks latency down by host too (read
	// 2026-12-23, w6/351), from the same store.
	lokiErr, lokiAsked = nil, RequestMetricsRequest{}
	if rec := serveREST(svc, "/v1/metrics/http-latency?resource=web&quantile=0.95&aggregateBy=host"); rec.Code != http.StatusOK || lokiAsked.Metric != MetricHTTPLatency || lokiAsked.GroupBy != groupByHost {
		t.Errorf("latency aggregateBy=host = %d %s, asked %+v; want the request-log store's latency by host", rec.Code, rec.Body, lokiAsked)
	}
}

func TestLokiHostBreakdownQuery(t *testing.T) {
	q := lokiRequestQueryFor(RequestMetricsRequest{Namespace: "tea-x", App: "web", Metric: MetricHTTPRequests, GroupBy: groupByHost, Resolution: time.Minute}, "")
	if !strings.HasPrefix(q, "sum by (request_host) (count_over_time(") || !strings.Contains(q, `request_host="RequestHost"`) {
		t.Errorf("host breakdown query = %s", q)
	}
}

func TestGraphQLHostBreakdownIsNotDropped(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
	var got string
	svc.RequestLogMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		got = req.GroupBy
		return []MetricSeries{{Labels: map[string]string{"host": "a.example"}, Points: []MetricPoint{{Value: 1}}}}, nil
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_REQUESTS", aggregateBy: ["HOST"]}) { series { unit } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	if got != groupByHost {
		t.Errorf("GraphQL HOST reached the source as %q, want host", got)
	}
	// Latency breaks down by host as REST's http-latency does (w6/351).
	got = ""
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field: "RESOURCE", values: ["web"]}], name: "HTTP_LATENCY", aggregateBy: ["HOST"]}) { series { unit } } }`})
	if len(res.Errors) > 0 || got != groupByHost {
		t.Errorf("GraphQL HTTP_LATENCY by HOST: errors %v, reached the source as %q; want host", res.Errors, got)
	}
}

// TestGroupByTheMetricLacksIsRefused is w37/m926 t002 (w34-routine/280): a
// breakdown the metric's series cannot carry, or one no surface knows, is a
// 400 on every read that would otherwise answer its ungrouped series with a
// 200, and no read reaches a store for it. The request breakdowns still read.
func TestGroupByTheMetricLacksIsRefused(t *testing.T) {
	const (
		pgID = "dpg-c185th5c2rvvnhbfiltg"
		kvID = "red-c185th5c2rvvnhbfiltg"
	)
	var groups []string
	requests := func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		groups = append(groups, req.GroupBy)
		return []MetricSeries{{Labels: map[string]string{"host": "a.example", "code": "200"}, Points: []MetricPoint{{Value: 1}}}}, nil
	}
	svc := newService(nil, requests, sampleApp("web"), podFor("web", webInst), sampleDatabase(pgID, false), samplePaidKeyValue(kvID))
	svc.RequestLogMetrics = requests
	var asked []DatastoreResourceRequest
	svc.DatastoreResource = recordingResourceSource(&asked)

	// REST: a service's and a datastore's non-request reads, by status code.
	for _, path := range []string{
		"/v1/metrics/cpu?resource=web&aggregateBy=statusCode",
		"/v1/metrics/bandwidth?resource=web&aggregateBy=statusCode",
		"/v1/metrics/cpu?resource=" + pgID + "&aggregateBy=statusCode",
		"/v1/metrics/memory?resource=" + kvID + "&aggregateBy=statusCode",
	} {
		rec := serveREST(svc, path)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "aggregateBy=statusCode applies only to http_requests") {
			t.Errorf("REST %s = %d %s, want 400 naming aggregateBy=statusCode", path, rec.Code, rec.Body)
		}
	}
	if len(asked) != 0 {
		t.Errorf("refused datastore breakdowns read the store: %+v", asked)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := func(name, resource, aggregateBy string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
			`{ metrics(query: {filters: [{field: "RESOURCE", values: [%q]}], name: %q, aggregateBy: [%s]}) { series { unit } } }`, resource, name, aggregateBy)})
	}
	for _, tc := range []struct{ name, resource, aggregateBy, want string }{
		// An unknown value used to be dropped, on any metric.
		{"CPU", "web", `"BOGUS"`, `aggregateBy[0] must be one of RESOURCE|INSTANCE|STATUS_CODE|METHOD|HOST`},
		{"HTTP_REQUESTS", "web", `"STATUS_CODE", "BOGUS"`, `aggregateBy[1] must be one of`},
		{"CPU", pgID, `"bogus"`, `aggregateBy[0] must be one of`},
		// One request breakdown per read: the second used to replace the first.
		{"HTTP_REQUESTS", "web", `"STATUS_CODE", "HOST"`, "not two"},
		// The datastore-only reads have no host axis either.
		{"ACTIVE_CONNECTIONS", pgID, `"HOST"`, "aggregateBy=host applies only to http_requests"},
		{"DISK_USAGE", pgID, `"HOST"`, "aggregateBy=host applies only to http_requests"},
	} {
		res := gql(tc.name, tc.resource, tc.aggregateBy)
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.want) {
			t.Errorf("GraphQL %s on %s aggregateBy [%s]: errors = %v, want %q", tc.name, tc.resource, tc.aggregateBy, res.Errors, tc.want)
		}
	}

	// The request breakdowns, and Render's RESOURCE and INSTANCE, still read.
	groups = nil
	for _, aggregateBy := range []string{`"STATUS_CODE"`, `"METHOD"`, `"HOST"`, `"RESOURCE", "STATUS_CODE"`, `"INSTANCE"`} {
		if res := gql("HTTP_REQUESTS", "web", aggregateBy); len(res.Errors) > 0 {
			t.Errorf("GraphQL HTTP_REQUESTS aggregateBy [%s]: %v", aggregateBy, res.Errors)
		}
	}
	if want := []string{groupByStatus, groupByMethod, groupByHost, groupByStatus, ""}; !reflect.DeepEqual(groups, want) {
		t.Errorf("request groupings reached the source as %q, want %q", groups, want)
	}
	for _, path := range []string{"/v1/metrics/http-requests?resource=web&aggregateBy=statusCode", "/v1/metrics/http-requests?resource=web&aggregateBy=host"} {
		if rec := serveREST(svc, path); rec.Code != http.StatusOK {
			t.Errorf("REST %s = %d %s, want 200", path, rec.Code, rec.Body)
		}
	}
	// A breakdown no parser names yet is refused, never read ungrouped.
	if err := checkGroupBy(MetricHTTPRequests, "instance"); err == nil || !strings.Contains(err.Error(), "aggregateBy must group by status code, method or host") {
		t.Errorf("checkGroupBy(http_requests, instance) = %v, want the unknown refusal", err)
	}
}

// TestLokiHostBreakdownOnLoki runs the per-host request count in the pinned
// Loki (BEX_TEST_LOKI_URL): lines for two request hosts come back as two
// series labelled with Render's `host`, each counting only its own lines.
func TestLokiHostBreakdownOnLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ns := fmt.Sprintf("m140-%d", time.Now().UnixNano())
	bucket := time.Now().Add(-5 * time.Minute).Truncate(time.Minute)

	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	var streams []stream
	for i, host := range []string{"a.example.com", "a.example.com", "a.example.com", "b.example.com"} {
		msg, _ := json.Marshal(map[string]any{
			"RequestHost": host, "RequestPath": "/", "RequestMethod": "GET", "DownstreamStatus": "200", "Duration": 1_000_000,
		})
		streams = append(streams, stream{
			Stream: map[string]string{"namespace": ns, "app": "web", "type": "request", "status": "200", "method": "GET"},
			Values: [][2]string{{strconv.FormatInt(bucket.Add(time.Duration(10+i)*time.Second).UnixNano(), 10), string(msg)}},
		})
	}
	body, _ := json.Marshal(map[string]any{"streams": streams})
	hc := &http.Client{Timeout: 10 * time.Second}
	resp, err := hc.Post(base+"/loki/api/v1/push", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	source := NewRecordedRequestMetricsSource(base, "", hc)
	totals := map[string]float64{}
	// Loki ingests asynchronously; poll briefly until both hosts are visible.
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		series, err := source(context.Background(), RequestMetricsRequest{
			Namespace: ns, App: "web", Metric: MetricHTTPRequests, GroupBy: groupByHost,
			Start: bucket, End: bucket.Add(2 * time.Minute), Resolution: time.Minute,
		})
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		totals = map[string]float64{}
		for _, s := range series {
			if _, leaked := s.Labels["request_host"]; leaked {
				t.Fatalf("series kept the store's request_host label: %v", s.Labels)
			}
			for _, p := range s.Points {
				totals[s.Labels["host"]] += p.Value
			}
		}
		if totals["a.example.com"] == 3 && totals["b.example.com"] == 1 {
			return
		}
	}
	t.Fatalf("per-host totals = %v, want a.example.com=3 b.example.com=1", totals)
}

// TestNoMetricsArgumentIsAcceptedWithoutEffect is w5/m140's guard against the
// class GraphQL's aggregationMethod and aggregateBy HOST belonged to: every
// field of the GraphQL MetricsQueryInput, and every query parameter Render's
// pinned OpenAPI declares on /metrics/cpu and /metrics/http-requests, must
// either change the parsed query or be refused. A new argument without a probe
// fails here until someone decides what it does.
// TestRepeatedHostPathValuesAreKept is w4/401 + w34/010: Render ORs repeated
// host and path values; both REST and GraphQL adapters must keep every value
// in order rather than silently dropping past the first. GraphQL ORs repeated
// status codes too, where Render's REST takes one (w6/342).
func TestRepeatedHostPathValuesAreKept(t *testing.T) {
	for _, tc := range []struct {
		url       string
		wantCodes []string
	}{
		{"/v1/metrics/http-requests?resource=web&path=/nf&path=/err&host=a.example.com&statusCode=500", []string{"500"}},
		{"/v1/metrics/http-requests?resource=web&path=/err&path=/nf&host=a.example.com&statusCode=0502", []string{"502"}},
	} {
		_, q, err := parseMetricParams(httptest.NewRequest(http.MethodGet, tc.url, nil))
		if err != nil {
			t.Fatalf("%s: %v", tc.url, err)
		}
		if len(q.Paths) != 2 || len(q.Hosts) != 1 || !reflect.DeepEqual(q.StatusCodes, tc.wantCodes) {
			t.Errorf("%s: paths=%v hosts=%v statusCodes=%v, want both paths, the host, and %v", tc.url, q.Paths, q.Hosts, q.StatusCodes, tc.wantCodes)
		}
	}
	gql := func(filters ...any) map[string]any {
		return map[string]any{"name": "HTTP_REQUESTS", "filters": filters}
	}
	in, err := metricsQueryInputFromArgs(gql(
		map[string]any{"field": "RESOURCE", "values": []any{"web"}},
		map[string]any{"field": "PATH", "values": []any{"/nf", "/err"}},
		map[string]any{"field": "HOST", "values": []any{"a.example.com", "b.example.com"}},
		map[string]any{"field": "STATUS_CODE", "values": []any{"4xx", "500", "502"}},
	))
	if err != nil {
		t.Fatalf("GraphQL multi host/path/statusCode: %v", err)
	}
	q := in.query
	if len(q.Paths) != 2 || len(q.Hosts) != 2 || !reflect.DeepEqual(q.StatusCodes, []string{"4xx", "500", "502"}) {
		t.Errorf("GraphQL paths=%v hosts=%v statusCodes=%v, want all values kept", q.Paths, q.Hosts, q.StatusCodes)
	}
}

func TestNoMetricsArgumentIsAcceptedWithoutEffect(t *testing.T) {

	t.Run("GraphQL MetricsQueryInput", func(t *testing.T) {
		probes := map[string]any{
			"start":              "2026-10-01T00:00:00Z",
			"end":                "2026-10-01T01:00:00Z",
			"name":               "MEMORY",
			"resolution":         300,
			"parameters":         []any{map[string]any{"quantile": 0.9}},
			"aggregateBy":        []any{"HOST"},
			"aggregationMethod":  "MAX",
			"aggregateAllMethod": "MAX",
			"percentage":         true,
			"filterDocument":     map[string]any{"version": 1, "filters": []any{}},
			"filters":            []any{map[string]any{"field": "RESOURCE", "values": []any{"other"}}},
		}
		baseline := func() map[string]any {
			return map[string]any{
				"name":    "CPU",
				"filters": []any{map[string]any{"field": "RESOURCE", "values": []any{"web"}}},
			}
		}
		base, err := metricsQueryInputFromArgs(baseline())
		if err != nil {
			t.Fatal(err)
		}
		for field := range metricsQueryInputType.Fields() {
			probe, ok := probes[field]
			if !ok {
				t.Errorf("MetricsQueryInput.%s has no probe: decide what it does and add one", field)
				continue
			}
			in := baseline()
			in[field] = probe
			got, err := metricsQueryInputFromArgs(in)
			if err == nil && reflect.DeepEqual(got, base) {
				t.Errorf("MetricsQueryInput.%s=%v is accepted and changes nothing", field, probe)
			}
		}
	})

	// A method a REST read takes changes its answer only where Render's
	// collapses the series. Every other is accepted without effect because
	// Render's own read answers its series unchanged under it (read live
	// 2026-12-24, w6/m1168): NONE everywhere, http-requests' SUM,
	// http-latency's any one value, and AVG, MIN and MAX on disk-usage,
	// disk-capacity and replication-lag.
	t.Run("REST aggregationMethod", func(t *testing.T) {
		two := []MetricSeries{
			{Labels: map[string]string{"instance": "a"}, Points: []MetricPoint{{Timestamp: "t0", Value: 1}}},
			{Labels: map[string]string{"instance": "b"}, Points: []MetricPoint{{Timestamp: "t0", Value: 2}}},
		}
		for path, agg := range restAggregations {
			methods := agg.methods
			if methods == nil {
				methods = []string{"BOGUS"}
			}
			for _, method := range methods {
				if err := agg.refuse(method); err != nil {
					t.Errorf("%s refuses %s, a method it takes: %v", path, method, err)
				}
				changed := !reflect.DeepEqual(agg.answer(method, two), two)
				if want := agg.collapse && method != aggregationNone; changed != want {
					t.Errorf("%s aggregationMethod=%s changes the series: %v, want %v", path, method, changed, want)
				}
			}
		}
	})

	t.Run("REST query parameters Render declares", func(t *testing.T) {
		raw, err := os.ReadFile("../api/openapi/render-public-api-1.json")
		if err != nil {
			t.Fatal(err)
		}
		var spec map[string]any
		if err := json.Unmarshal(raw, &spec); err != nil {
			t.Fatal(err)
		}
		// resolve follows a local JSON pointer ($ref "#/a/b~1c/0").
		resolve := func(ref string) any {
			var node any = spec
			for _, tok := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
				switch n := node.(type) {
				case map[string]any:
					node = n[tok]
				case []any:
					i, _ := strconv.Atoi(tok)
					node = n[i]
				}
			}
			return node
		}
		paramNames := func(path string) []string {
			item, _ := spec["paths"].(map[string]any)[path].(map[string]any)
			params, _ := item["parameters"].([]any)
			var names []string
			for _, p := range params {
				m, _ := p.(map[string]any)
				for ref, ok := m["$ref"].(string); ok; ref, ok = m["$ref"].(string) {
					m, _ = resolve(ref).(map[string]any)
				}
				names = append(names, m["name"].(string))
			}
			return names
		}
		probes := map[string]string{
			"startTime":         "2026-10-01T00:00:00Z",
			"endTime":           "2026-10-01T01:00:00Z",
			"resolutionSeconds": "300",
			"resource":          "other",
			"service":           "other",
			"project":           "prj-other",
			"environment":       "evm-other",
			"region":            "oregon",
			"instance":          "web-abc-1",
			"aggregationMethod": "MAX",
			"aggregateBy":       "host",
			"host":              "a.example.com",
			"path":              "/x",
		}
		for _, path := range []string{"/metrics/cpu", "/metrics/http-requests"} {
			names := paramNames(path)
			if len(names) == 0 {
				t.Fatalf("pinned spec declares no parameters on %s", path)
			}
			for _, name := range names {
				probe, ok := probes[name]
				if !ok {
					t.Errorf("%s ?%s has no probe: decide what it does and add one", path, name)
					continue
				}
				parse := func(query string) (any, MetricQuery, error) {
					return parseMetricParams(httptest.NewRequest(http.MethodGet, "/v1"+path+"?"+query, nil))
				}
				baseRes, baseQ, err := parse("resource=web")
				if err != nil {
					t.Fatal(err)
				}
				query := "resource=web&" + name + "=" + probe
				if name == "resource" || name == "service" {
					query = name + "=" + probe
				}
				res, q, err := parse(query)
				if err == nil && reflect.DeepEqual(res, baseRes) && reflect.DeepEqual(q, baseQ) {
					t.Errorf("%s ?%s=%s is accepted and changes nothing", path, name, probe)
				}
			}
		}
	})
}
