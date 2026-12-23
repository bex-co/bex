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
	"net/http/httptest"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/egressquery"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m868: Outbound Bandwidth by traffic type, for services and datastores.

// Bytes each egress counter sends per bucket in stubEgressProm.
var stubEgressBytes = map[string]float64{
	"traefik_router_responses_bytes_total": 1000,
	"bex_websocket_egress_bytes_total":     200,
	"bex_app_direct_egress_bytes_total":    30,
	"bex_pg_proxy_egress_bytes_total":      4000,
	"bex_kv_proxy_egress_bytes_total":      500,
}

// stubEgressProm is a Prometheus whose every bucket of a bandwidth range read
// holds the bytes of each egress counter the query names, added up, so a
// composed read is the sum of its sources' reads. Health products read 1.
// It records every range query.
func stubEgressProm(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/api/v1/query" {
			_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[0,"1"]}]}}`))
			return
		}
		mu.Lock()
		queries = append(queries, q.Get("query"))
		mu.Unlock()
		var value float64
		for counter, bytes := range stubEgressBytes {
			if strings.Contains(q.Get("query"), counter+"{") {
				value += bytes
			}
		}
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		step, _ := strconv.ParseInt(q.Get("step"), 10, 64)
		var points []string
		for at := start; at <= end; at += step {
			points = append(points, fmt.Sprintf(`[%d,"%g"]`, at, value))
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(points, ","))
	}))
	t.Cleanup(ts.Close)
	return ts, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(queries)
	}
}

type gqlSeries struct {
	Labels []struct{ Field, Value string }
	Unit   string
	Values []struct {
		Time  string
		Value float64
	}
}

func (s gqlSeries) label(field string) string {
	for _, l := range s.Labels {
		if l.Field == field {
			return l.Value
		}
	}
	return ""
}

// gqlMetricSeries reads `metrics` for one resource and metric name over the
// last ten minutes, at a one-minute step.
func gqlMetricSeries(t *testing.T, svc *Service, resource, name string) []gqlSeries {
	t.Helper()
	end := time.Now().UTC().Truncate(time.Minute)
	return gqlMetricSeriesWindow(t, svc, resource, name, end.Add(-10*time.Minute), end, 60)
}

func gqlMetricSeriesWindow(t *testing.T, svc *Service, resource, name string, start, end time.Time, step int) []gqlSeries {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
		`{ metrics(query: {filters: [{field: "RESOURCE", values: [%q]}], name: %q, start: %q, end: %q, resolution: %d, aggregateBy: [], aggregationMethod: "NONE"}) { series { unit labels { field value } values { time value } } } }`,
		resource, name, start.Format(time.RFC3339), end.Format(time.RFC3339), step)})
	if len(res.Errors) > 0 {
		t.Fatalf("%s on %s: %v", name, resource, res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var out struct{ Metrics struct{ Series []gqlSeries } }
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out.Metrics.Series
}

func egressService(t *testing.T, objs ...client.Object) (*Service, func() []string) {
	t.Helper()
	ts, queries := stubEgressProm(t)
	svc := newService(nil, NewPrometheusRequestSource(ts.URL, ts.Client(), egressquery.NewReader(ts.URL, ts.Client())), objs...)
	return svc, queries
}

// Render's Outbound Bandwidth chart reads ENRICHED_BANDWIDTH and draws a line
// per TRAFFIC_SOURCE of the series labelled TRAFFIC_DIRECTION egress. A web
// service's three types are its HTTP, WebSocket and direct egress, and they add
// up, bucket by bucket, to the BANDWIDTH total, which keeps its one series.
func TestEnrichedBandwidthSplitsAServiceByTrafficType(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: "srv-web"}
	svc, _ := egressService(t, app, ingressFor("web", "web", "web.onbex.co"))

	byType := gqlMetricSeries(t, svc, "web", "ENRICHED_BANDWIDTH")
	var types []string
	sums := map[int]float64{}
	for _, ser := range byType {
		types = append(types, ser.label("TRAFFIC_SOURCE"))
		if ser.label("TRAFFIC_DIRECTION") != "egress" || ser.label("RESOURCE") != "srv-web" {
			t.Errorf("series labels = %+v, want TRAFFIC_DIRECTION egress and RESOURCE srv-web", ser.Labels)
		}
		for i, p := range ser.Values {
			sums[i] += p.Value
		}
	}
	if !slices.Equal(types, []string{"http", "websocket", "nat"}) {
		t.Fatalf("traffic types = %v, want http, websocket, nat", types)
	}
	if got := byType[0].Values[0].Value; got != 1000.0/bytesPerMiB {
		t.Errorf("http bucket = %v, want 1000 router bytes in MB", got)
	}

	total := gqlMetricSeries(t, svc, "web", "BANDWIDTH")
	if len(total) != 1 || total[0].label("TRAFFIC_SOURCE") != "" || len(total[0].Values) != len(sums) || len(sums) == 0 {
		t.Fatalf("BANDWIDTH = %+v, want one unlabelled series of %d buckets", total, len(sums))
	}
	for i, p := range total[0].Values {
		if p.Value != 1230.0/bytesPerMiB || sums[i] != p.Value {
			t.Errorf("bucket %d: types add up to %v, total reads %v, want both 1230 bytes in MB", i, sums[i], p.Value)
		}
	}
}

func TestGraphQLBandwidthReadsCompletedUTCHours(t *testing.T) {
	app := sampleApp("web")
	const pgID, kvID = "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"
	svc, queries := egressService(t, app, ingressFor("web", "web", "web.onbex.co"), sampleDatabase(pgID, false), samplePaidKeyValue(kvID))
	lastHour := svc.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	start, end := lastHour.Add(-2*time.Hour+11*time.Minute), lastHour.Add(42*time.Minute)
	for res, bytesPerMinute := range map[string]float64{"web": 1230, pgID: 4000, kvID: 500} {
		t.Run(res, func(t *testing.T) {
			total := gqlMetricSeriesWindow(t, svc, res, "BANDWIDTH", start, end, 3600)
			asked := len(queries())
			types := gqlMetricSeriesWindow(t, svc, res, "ENRICHED_BANDWIDTH", start, end, 3600)
			if again := queries()[asked:]; len(again) != 0 {
				t.Errorf("the traffic types' chart read ended hours the total already had: %q", again)
			}
			if len(total) != 1 || total[0].Unit != "MB" || len(total[0].Values) != 2 || len(types) == 0 {
				t.Fatalf("total = %+v; traffic sources = %+v", total, types)
			}
			for i, point := range total[0].Values {
				wantTime := lastHour.Add(time.Duration(i-2) * time.Hour).Format(time.RFC3339)
				var sum float64
				for _, source := range types {
					if source.Unit != "MB" || len(source.Values) != 2 || source.Values[i].Time != wantTime {
						t.Fatalf("invalid traffic source: %+v", source)
					}
					sum += source.Values[i].Value
				}
				if want := bytesPerMinute * 60 / bytesPerMiB; point.Time != wantTime || point.Value != want || sum != want {
					t.Errorf("hour %d: point = %+v, sum = %g, want %s = %g MB", i, point, sum, wantTime, want)
				}
			}
		})
	}
}

// A static site has HTTP responses only; a service with no public route has
// only the traffic it initiates.
func TestEnrichedBandwidthKeepsOnlyTheTypesAServiceHas(t *testing.T) {
	static := sampleApp("site")
	static.Spec.Type = appv1alpha1.TypeStaticSite
	worker := sampleApp("worker")
	svc, _ := egressService(t, static, ingressFor("site", "site", "site.onbex.co"), worker)
	for resource, want := range map[string][]string{"site": {"http"}, "worker": {"nat"}} {
		var got []string
		for _, ser := range gqlMetricSeries(t, svc, resource, "ENRICHED_BANDWIDTH") {
			got = append(got, ser.label("TRAFFIC_SOURCE"))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s traffic types = %v, want %v", resource, got, want)
		}
	}
}

// A Postgres's or Key Value's bandwidth is its public proxy's egress, the
// counter and matchers billing meters (usage's egressquery.Datastore call),
// and all of it is Service-Initiated. GraphQL answers it, as Render's
// datastore Network Metrics card reads it.
func TestDatastoreBandwidthIsItsProxyEgressOnGraphQL(t *testing.T) {
	const pgID, kvID = "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"
	svc, queries := egressService(t, sampleDatabase(pgID, false), samplePaidKeyValue(kvID))

	for id, want := range map[string]float64{pgID: 4000, kvID: 500} {
		series := gqlMetricSeries(t, svc, id, "ENRICHED_BANDWIDTH")
		if len(series) != 1 || series[0].label("TRAFFIC_SOURCE") != "nat" || series[0].label("TRAFFIC_DIRECTION") != "egress" ||
			series[0].label("RESOURCE") != id || series[0].Unit != "MB" || series[0].Values[0].Value != want/bytesPerMiB {
			t.Errorf("%s ENRICHED_BANDWIDTH = %+v, want one nat series of %v", id, series, want)
		}
		if total := gqlMetricSeries(t, svc, id, "BANDWIDTH"); len(total) != 1 || total[0].Unit != "MB" || total[0].Values[0].Value != want/bytesPerMiB {
			t.Errorf("%s BANDWIDTH = %+v, want %v", id, total, want)
		}
	}
	metered := egressquery.SumIncreases(egressquery.Datastore(pgID, "postgres", true), 60)
	if !slices.Contains(queries(), metered) {
		t.Errorf("Postgres reads = %q, want the metered proxy counter %q", queries(), metered)
	}
}

// Render's REST bandwidth reads answer no Postgres or Key Value (read live
// 2026-12-22, w6/318). /metrics/bandwidth refuses one as an id that is not a
// service, wherever it sits among the ids and after the window is judged, and
// MCP's bandwidth_usage, which Render's server forwards from REST, fails with
// that status. bandwidth-sources answers it no series, as Render answered a
// Postgres in the hour after it sent 8 MiB over its external URL.
func TestRESTBandwidthAnswersNoDatastore(t *testing.T) {
	const pgID, kvID = "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"
	svc, queries := egressService(t, sampleApp("web"), ingressFor("web", "web", "web.onbex.co"),
		sampleDatabase(pgID, false), samplePaidKeyValue(kvID))
	svc.Clock = func() time.Time { return sourcesNow }
	const window = "&startTime=2026-11-23T00:00:00Z&endTime=2026-11-23T02:11:06Z"
	message := func(rec *httptest.ResponseRecorder) string {
		var body struct{ Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body.Message
	}

	for path, store := range map[string]string{
		"/v1/metrics/bandwidth?resource=" + pgID:                            pgID,
		"/v1/metrics/bandwidth?resource=" + kvID + window:                   kvID,
		"/v1/metrics/bandwidth?resource=web&resource=" + pgID + window:      pgID,
		"/v1/metrics/bandwidth?resource=" + kvID + "&resource=web" + window: kvID,
	} {
		rec := serveREST(svc, path)
		if rec.Code != http.StatusNotFound || message(rec) != "not found: service: "+store {
			t.Errorf("%s = %d %s, want Render's 404 %q", path, rec.Code, rec.Body, "not found: service: "+store)
		}
	}
	if read := queries(); len(read) != 0 {
		t.Errorf("the refused reads queried Prometheus: %q", read)
	}
	// Render judges the window first, and an id that exists nowhere keeps
	// its own 404.
	if rec := serveREST(svc, "/v1/metrics/bandwidth?resource="+pgID+"&endTime=2020-01-01T00:00:00Z"); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty window on a Postgres = %d %s, want its 400", rec.Code, rec.Body)
	}
	if rec := serveREST(svc, "/v1/metrics/bandwidth?resource=dpg-zzzzzzzzzzzzzzzzzzzz"); rec.Code != http.StatusNotFound ||
		strings.Contains(message(rec), "service:") {
		t.Errorf("an unknown Postgres = %d %s, want the plain 404", rec.Code, rec.Body)
	}

	rec := serveREST(svc, "/v1/metrics/bandwidth-sources?resource="+pgID+window)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("bandwidth-sources on a Postgres = %d %s, want []", rec.Code, rec.Body)
	}
	rec = serveREST(svc, "/v1/metrics/bandwidth-sources?resource="+kvID+"&resource=web"+window)
	got := seriesFrom(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(got) == 0 {
		t.Fatalf("bandwidth-sources on a Key Value and a service = %d %s, want the service's series", rec.Code, rec.Body)
	}
	for _, series := range got {
		if res := labelValue(series.Labels, LabelResource); res == kvID || res == pgID {
			t.Errorf("bandwidth-sources answered a series for %s: %+v", res, series)
		}
	}

	cs := mcpSession(t, svc)
	const want = "failed to get metrics: failed to fetch bandwidth_usage metrics: bandwidth usage metrics API returned status 404"
	for _, id := range []string{pgID, kvID} {
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "get_metrics", Arguments: map[string]any{"resourceId": id, "metricTypes": []string{"bandwidth_usage"}},
		})
		if err != nil || !result.IsError || rendertest.MCPText(t, result) != want {
			t.Errorf("MCP bandwidth_usage on %s = %+v, %v, want the tool error %q", id, result, err, want)
		}
	}
}

// Render's /metrics/bandwidth answers no cron job either (read live
// 2026-12-22, w6/330): an explicit one is a 404 naming it as an id that exists
// nowhere is named, whatever id stands beside it, after the window is judged,
// and a project or environment read leaves cron jobs out. A cron job that kept
// its srv- id from before w35/m936 is answered the same. MCP's bandwidth_usage
// fails with that status. bandwidth-sources answers a cron job's egress, all
// of it nat, as Render's does for its running cron jobs, scoped or named.
func TestRESTBandwidthAnswersNoCronJob(t *testing.T) {
	const (
		webID    = "srv-c185th5c2rvvnhbfilt0"
		cronID   = "crn-c185th5c2rvvnhbfiltg"
		legacyID = "srv-c185th5c2rvvnhbfilug"
		pgID     = "dpg-c185th5c2rvvnhbfiltg"
		unknown  = "srv-zzzzzzzzzzzzzzzzzzzz"
	)
	app := func(name, id, typ string) *appv1alpha1.App {
		a := sampleApp(name)
		a.Spec.Type = typ
		a.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: id}
		return a
	}
	svc, queries := egressService(t, app("web", webID, appv1alpha1.TypeWebService), ingressFor("web", "web", "web.onbex.co"),
		app("cron", cronID, appv1alpha1.TypeCronJob), app("legacy", legacyID, appv1alpha1.TypeCronJob), sampleDatabase(pgID, false))
	svc.Clock = func() time.Time { return sourcesNow }
	svc.Projects = fakeProjects{workspace: "tea-a", resources: []savedsearch.Resource{
		{ID: webID, Name: "web", Type: appv1alpha1.TypeWebService, EnvironmentID: projectEnv},
		{ID: cronID, Name: "cron", Type: appv1alpha1.TypeCronJob, EnvironmentID: projectEnv},
		{ID: legacyID, Name: "legacy", Type: appv1alpha1.TypeCronJob, EnvironmentID: projectEnv},
		{ID: pgID, Name: "pg", Type: savedsearch.KindPostgres, EnvironmentID: projectEnv},
	}}
	const window = "&startTime=2026-11-23T00:00:00Z&endTime=2026-11-23T02:11:06Z"
	message := func(rec *httptest.ResponseRecorder) string {
		var body struct{ Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return body.Message
	}

	for path, want := range map[string]string{
		"/v1/metrics/bandwidth?resource=" + cronID:                                           "not found: " + cronID,
		"/v1/metrics/bandwidth?resource=" + cronID + window:                                  "not found: " + cronID,
		"/v1/metrics/bandwidth?resource=" + legacyID + window:                                "not found: " + legacyID,
		"/v1/metrics/bandwidth?resource=web&resource=" + cronID + window:                     "not found: " + cronID,
		"/v1/metrics/bandwidth?resource=" + cronID + "&resource=" + webID + window:           "not found: " + cronID,
		"/v1/metrics/bandwidth?resource=" + webID + "&resource=" + legacyID + window:         "not found: " + legacyID,
		"/v1/metrics/bandwidth?resource=" + cronID + "&resource=" + pgID + window:            "not found: " + cronID,
		"/v1/metrics/bandwidth?resource=" + pgID + "&resource=" + cronID + window:            "not found: service: " + pgID,
		"/v1/metrics/bandwidth?project=prj-x&resource=" + cronID + window:                    "not found: " + cronID,
		"/v1/metrics/bandwidth?environment=" + projectEnv + "&resource=" + legacyID + window: "not found: " + legacyID,
	} {
		if rec := serveREST(svc, path); rec.Code != http.StatusNotFound || message(rec) != want {
			t.Errorf("%s = %d %s, want Render's 404 %q", path, rec.Code, rec.Body, want)
		}
	}
	if read := queries(); len(read) != 0 {
		t.Errorf("the refused reads queried Prometheus: %q", read)
	}
	// An id that exists nowhere keeps its own 404, wherever it sits.
	for _, path := range []string{
		"/v1/metrics/bandwidth?resource=" + cronID + "&resource=" + unknown + window,
		"/v1/metrics/bandwidth?resource=" + unknown + "&resource=" + cronID + window,
	} {
		if rec := serveREST(svc, path); rec.Code != http.StatusNotFound || strings.Contains(message(rec), cronID) {
			t.Errorf("%s = %d %s, want the unknown id's 404", path, rec.Code, rec.Body)
		}
	}
	// Render judges the window first.
	for _, path := range []string{
		"/v1/metrics/bandwidth?resource=" + cronID + "&startTime=bogus",
		"/v1/metrics/bandwidth?resource=" + cronID + window + "&resolutionSeconds=10",
	} {
		if rec := serveREST(svc, path); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want the window's 400", path, rec.Code, rec.Body)
		}
	}
	// A scoped read answers the scope's web service alone.
	for _, scope := range []string{"project=prj-x", "environment=" + projectEnv} {
		rec := serveREST(svc, "/v1/metrics/bandwidth?"+scope+window)
		got := seriesFrom(t, rec.Body.Bytes())
		if rec.Code != http.StatusOK || len(got) != 1 || labelValue(got[0].Labels, LabelService) != webID {
			t.Errorf("%s = %d %s, want the web service's series alone", scope, rec.Code, rec.Body)
		}
	}

	for _, path := range []string{
		"/v1/metrics/bandwidth-sources?resource=" + cronID + window,
		"/v1/metrics/bandwidth-sources?resource=" + legacyID + window,
		"/v1/metrics/bandwidth-sources?project=prj-x" + window,
	} {
		rec := serveREST(svc, path)
		sources := map[string][]string{}
		for _, series := range seriesFrom(t, rec.Body.Bytes()) {
			res := labelValue(series.Labels, LabelResource)
			sources[res] = append(sources[res], labelValue(series.Labels, LabelTrafficSource))
		}
		for _, id := range []string{cronID, legacyID} {
			if !strings.Contains(path, "project=") && !strings.Contains(path, id) {
				continue
			}
			if !slices.Equal(sources[id], []string{"total", "nat"}) {
				t.Errorf("%s = %d %s, want %s's total and nat", path, rec.Code, rec.Body, id)
			}
		}
	}

	cs := mcpSession(t, svc)
	const want = "failed to get metrics: failed to fetch bandwidth_usage metrics: bandwidth usage metrics API returned status 404"
	for _, id := range []string{cronID, legacyID} {
		result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "get_metrics", Arguments: map[string]any{"resourceId": id, "metricTypes": []string{"bandwidth_usage"}},
		})
		if err != nil || !result.IsError || rendertest.MCPText(t, result) != want {
			t.Errorf("MCP bandwidth_usage on %s = %+v, %v, want the tool error %q", id, result, err, want)
		}
	}
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "get_metrics", Arguments: map[string]any{"project": "prj-x", "metricTypes": []string{"bandwidth_usage"}},
	})
	if err != nil || result.IsError {
		t.Fatalf("MCP bandwidth_usage on a project = %+v, %v", result, err)
	}
	var answered []struct{ ResourceID string }
	if err := json.Unmarshal([]byte(rendertest.MCPText(t, result)), &answered); err != nil || len(answered) != 1 || answered[0].ResourceID != webID {
		t.Errorf("MCP bandwidth_usage on a project answered %s, %v, want the web service alone", rendertest.MCPText(t, result), err)
	}
}

// A datastore read keeps every refusal a bandwidth read has: a step under a
// minute, an INSTANCE filter (before any store), and an unknown id.
func TestDatastoreBandwidthRefusals(t *testing.T) {
	const pgID = "dpg-c185th5c2rvvnhbfiltg"
	reads := 0
	svc := newService(nil, func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		reads++
		return nil, nil
	}, sampleDatabase(pgID, false), deleting(sampleDatabase("dpg-deleting000000000000", false)))
	end := time.Now().UTC()
	window := MetricQuery{Metric: MetricBandwidth, Start: end.Add(-time.Hour), End: end}
	for name, tc := range map[string]struct {
		q        MetricQuery
		resource string
		want     error
	}{
		"a 30-second step":   {MetricQuery{Metric: MetricBandwidth, Start: window.Start, End: end, Resolution: 30 * time.Second}, pgID, core.ErrBadRequest},
		"an instance filter": {MetricQuery{Metric: MetricBandwidth, Instances: []string{pgID + "-1"}}, pgID, core.ErrBadRequest},
		"an unknown id":      {window, "dpg-zzzzzzzzzzzzzzzzzzzz", core.ErrNotFound},
		"a deleting store":   {window, "dpg-deleting000000000000", core.ErrNotFound},
	} {
		if _, err := svc.datastoreAppMetric(context.Background(), tc.q, tc.resource); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if reads != 0 {
		t.Errorf("refused reads reached the source %d times", reads)
	}
	svc.RequestMetrics = nil
	if _, err := svc.datastoreAppMetric(context.Background(), window, pgID); !errors.Is(err, core.ErrMetricsUnavailable) {
		t.Errorf("no source: %v, want ErrMetricsUnavailable", err)
	}
}

// Render's page reads monthToDateBandwidth for a Postgres or Key Value too:
// its month-to-date egress is the proxy counter's, all of it NAT, and an
// attack window takes its hours off as it does a service's.
func TestMonthToDateBandwidthForADatastore(t *testing.T) {
	const pgID, kvID = "dpg-c185th5c2rvvnhbfiltg", "red-c185th5c2rvvnhbfiltg"
	const mib = 1 << 20
	pg := sampleDatabase(pgID, false)
	pg.Labels = map[string]string{core.LabelTenant: "tea-a"}
	svc := newService(nil, nil, pg, samplePaidKeyValue(kvID))
	var asked [][]egressquery.Spec
	svc.MonthToDateBandwidthSource = func(_ context.Context, specs []egressquery.Spec, since, _ time.Time) (BandwidthBytes, []string, error) {
		asked = append(asked, specs)
		if since.Hour() == 3 { // the attack window's hour
			return BandwidthBytes{NAT: 1 * mib}, nil, nil
		}
		return BandwidthBytes{NAT: 5 * mib}, []string{"postgres"}, nil
	}
	now := fixedClock()
	attackHour := time.Date(now.Year(), now.Month(), 1, 3, 0, 0, 0, time.UTC)
	windows := &attackWindowsFake{windows: []store.EgressAttackWindow{{WorkspaceID: "tea-a", StartsAt: attackHour, EndsAt: attackHour.Add(time.Hour)}}}
	svc.AttackWindows = windows

	got, err := svc.MonthToDateBandwidth(context.Background(), pgID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EgressBandwidthMB != 4 || got.NATEgressBandwidthMB != 4 || got.HTTPEgressBandwidthMB != 0 || got.WebsocketEgressBandwidthMB != 0 ||
		!slices.Equal(got.DegradedSources, []string{"postgres"}) {
		t.Errorf("Postgres month to date = %+v, want 4 MB, all NAT, postgres degraded", got)
	}
	if windows.workspaceID != "tea-a" || windows.serviceID != pgID {
		t.Errorf("attack windows read for %q/%q, want tea-a/%s", windows.workspaceID, windows.serviceID, pgID)
	}
	if want := egressquery.Datastore(pgID, "postgres", true); len(asked) != 2 || !slices.Equal(asked[0], want) || !slices.Equal(asked[1], want) {
		t.Errorf("Postgres specs = %+v, want the metered %+v", asked, want)
	}

	asked = nil
	if _, err := svc.MonthToDateBandwidth(context.Background(), kvID); err != nil || len(asked) != 1 ||
		!slices.Equal(asked[0], egressquery.Datastore(kvID, "key_value", true)) {
		t.Errorf("Key Value month to date: specs %+v, %v", asked, err)
	}
	if _, err := svc.MonthToDateBandwidth(context.Background(), "red-zzzzzzzzzzzzzzzzzzzz"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown Key Value: %v, want ErrNotFound", err)
	}
}

// The production month-to-date source files a datastore's proxy egress under
// NAT, from the same billed per-hour figure a service's sources use.
func TestMonthToDateBandwidthSourceFilesDatastoreEgressAsNAT(t *testing.T) {
	var mu sync.Mutex
	var got []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		mu.Lock()
		got = append(got, q)
		mu.Unlock()
		value := "1"
		if strings.Contains(q, "clamp_min(bex_pg_proxy_egress_bytes_total") {
			value = "3145728"
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"value":[0,%q]}]}}`, value)
	}))
	defer ts.Close()
	now := time.Date(2026, 11, 4, 10, 40, 0, 0, time.UTC)
	spec := egressquery.Datastore("dpg-one", "postgres", true)
	value, degraded, err := NewMonthToDateBandwidthSource(egressquery.NewReader(ts.URL, ts.Client()))(context.Background(), spec, now.Add(-30*time.Minute), now)
	if err != nil || value != (BandwidthBytes{NAT: 3145728}) || len(degraded) != 0 {
		t.Fatalf("datastore month source = %+v %v %v, want 3 MiB of NAT", value, degraded, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(got, egressquery.Health(spec[0], 1800)) {
		t.Errorf("queries %q do not judge the proxy's health", got)
	}
}

// TestDatastoreBandwidthIsTheMeteredEgressOnPrometheus runs the chart's read
// and the usage meter's hourly figure in Prometheus's own engine over a proxy
// counter: an hour of one-minute chart buckets adds up to what the hour bills,
// and another store's bytes are in neither.
func TestDatastoreBandwidthIsTheMeteredEgressOnPrometheus(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	spec := egressquery.Datastore("dpg-one", "postgres", true)
	chart := promQueryFor(RequestMetricsRequest{AppID: "dpg-one", DatastoreKind: "postgres", Metric: MetricBandwidth, Resolution: time.Minute})
	metered := egressquery.Billed(spec[0], 3600)
	var b strings.Builder
	b.WriteString("rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n")
	for _, s := range []struct{ series, values string }{
		{`bex_pg_proxy_egress_bytes_total{resource_id="dpg-one",resource_kind="postgres",instance="10.0.0.1:9100",pod="pg-proxy-a"}`, "0+1000x480"},
		{`bex_pg_proxy_egress_bytes_total{resource_id="dpg-two",resource_kind="postgres",instance="10.0.0.1:9100",pod="pg-proxy-a"}`, "0+777x480"},
		{`bex_kv_proxy_egress_bytes_total{resource_id="dpg-one",resource_kind="key_value",instance="10.0.0.2:9100",pod="kv-proxy-a"}`, "0+555x480"},
		{`up{job="bex-pg-proxy",instance="10.0.0.1:9100",pod="pg-proxy-a"}`, "1x480"},
	} {
		fmt.Fprintf(&b, "      - series: '%s'\n        values: '%s'\n", s.series, s.values)
	}
	b.WriteString("    promql_expr_test:\n")
	// 240 samples of 1000 bytes in the hour ending at 90m.
	for _, expr := range []string{fmt.Sprintf("sum_over_time((%s)[3600s:60s])", chart), metered} {
		fmt.Fprintf(&b, "      - expr: 'round(%s, 0.001)'\n        eval_time: 90m\n        exp_samples:\n          - labels: '{}'\n            value: 240000\n", strings.ReplaceAll(expr, "'", "''"))
	}
	runPromtoolTests(t, promtool, b.String())
}
