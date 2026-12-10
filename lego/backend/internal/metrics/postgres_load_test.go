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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func TestPostgresLoadSourceUsesOnlyTheRequestedWindow(t *testing.T) {
	start := time.Unix(1796857200, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if path, step, begin, end := r.URL.Path, q.Get("step"), q.Get("start"), q.Get("end"); path != "/api/v1/query_range" || step != "45" || begin != "1796857245" || end != begin {
			t.Errorf("load request = %s, want one 45-second bucket ending at the requested end", r.URL)
		}
		expression := q.Get("query")
		if !strings.Contains(expression, `in_recovery="false"`) || !strings.Contains(expression, `wait_event=""}[45s]`) {
			t.Errorf("load query = %s, want a primary observation count over 45 seconds", expression)
		}
		_, _ = fmt.Fprint(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"wait_event_type":"Lock","wait_event":"relation"},"values":[[1796857245,"0.5"]]}]}}`)
	}))
	defer server.Close()
	series, err := NewPrometheusPostgresGaugeSource(server.URL, server.Client())(context.Background(), PostgresGaugeRequest{
		Namespace: "tea-a", Cluster: "dpg-a", Metric: MetricDatabaseLoad, Start: start, End: start.Add(45 * time.Second), Resolution: time.Minute,
	})
	if err != nil || len(series) != 1 {
		t.Fatalf("load source = %+v, %v", series, err)
	}
	got := series[0]
	if got.Unit != unitUnitless || len(got.Labels) != 2 || got.Labels[LabelWaitEvent] != "relation" || got.Labels[LabelWaitEventType] != "Lock" {
		t.Errorf("load series identity = %+v", got)
	}
	if len(got.Points) != 1 || got.Points[0].Value != 0.5 {
		t.Errorf("load points = %+v, want one fractional wait count", got.Points)
	}
}

func TestPostgresLoadRangesCoverTheTrailingInterval(t *testing.T) {
	start := time.Unix(1796857200, 0)
	type span struct{ first, last, step int64 }
	for _, tc := range []struct {
		name       string
		start, end time.Time
		want       []span
	}{
		{"95 seconds", start, start.Add(95 * time.Second), []span{{60, 60, 60}, {95, 95, 35}}},
		{"fractional hour", start.Add(time.Millisecond), start.Add(time.Hour + time.Millisecond), []span{{61, 3541, 60}, {3600, 3600, 59}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ran []span
			for _, window := range postgresLoadRanges(PostgresGaugeRequest{Start: tc.start, End: tc.end, Resolution: time.Minute}) {
				ran = append(ran, span{window.Start.Unix() - start.Unix(), window.End.Unix() - start.Unix(), stepSeconds(window.Resolution)})
			}
			if !slices.Equal(ran, tc.want) {
				t.Errorf("ranges = %v, want %v", ran, tc.want)
			}
		})
	}
}

func TestPostgresLoadMergesTheTrailingBucketByWaitEvent(t *testing.T) {
	start := time.Unix(1796857200, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("step") {
		case "60":
			_, _ = fmt.Fprint(w, `{"status":"success","data":{"result":[{"metric":{"wait_event_type":"CPU","wait_event":"CPU"},"values":[[1796857260,"1"]]}]}}`)
		case "35":
			_, _ = fmt.Fprint(w, `{"status":"success","data":{"result":[{"metric":{"wait_event_type":"CPU","wait_event":"CPU"},"values":[[1796857295,"2"]]},{"metric":{"wait_event_type":"Lock","wait_event":"relation"},"values":[[1796857295,"0.5"]]}]}}`)
		default:
			t.Errorf("unexpected load bucket %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	read := NewPrometheusPostgresGaugeSource(server.URL, server.Client())
	all, err := read(context.Background(), PostgresGaugeRequest{
		Namespace: "tea-a", Cluster: "dpg-a", Metric: MetricDatabaseLoad, Start: start, End: start.Add(95 * time.Second), Resolution: time.Minute,
	})
	if err != nil || len(all) != 2 {
		t.Fatalf("load series = %+v, %v, want CPU and Lock", all, err)
	}
	want := map[string][]float64{"CPU": {1, 2}, "Lock": {0.5}}
	for _, series := range all {
		var points []float64
		for _, point := range series.Points {
			points = append(points, point.Value)
		}
		eventType := series.Labels[LabelWaitEventType]
		if !slices.Equal(points, want[eventType]) {
			t.Errorf("load %s = %v, want %v", eventType, points, want[eventType])
		}
		delete(want, eventType)
	}
	if len(want) != 0 {
		t.Errorf("missing wait types: %v", want)
	}
}

func TestPostgresLoadAveragesOnlyObservedSamples(t *testing.T) {
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	const fixture = `rule_files: []
evaluation_interval: 30s
tests:
  - interval: 30s
    input_series:
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",in_recovery="false"}'
        values: '0 0 0 _ 0'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",in_recovery="false",wait_event_type="CPU",wait_event="CPU"}'
        values: '_ 4 _ _ _'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-1",in_recovery="false",wait_event_type="Lock",wait_event="relation"}'
        values: '_ _ 2 _ _'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",in_recovery="true"}'
        values: '0 0 0 0 0'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a",pod="dpg-a-2",in_recovery="true",wait_event_type="CPU",wait_event="CPU"}'
        values: '99 99 99 99 99'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a-r-0123456789",pod="dpg-a-r-0123456789-1",in_recovery="true"}'
        values: '0 0 0 0 0'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-a",cnpg_io_cluster="dpg-a-r-0123456789",pod="dpg-a-r-0123456789-1",in_recovery="true",wait_event_type="CPU",wait_event="CPU"}'
        values: '_ _ 6 _ _'
      - series: 'cnpg_bex_postgres_load_active_sessions{job="cnpg-tenant-db-load",namespace="tea-b",cnpg_io_cluster="dpg-a",pod="dpg-a-1",in_recovery="false",wait_event_type="CPU",wait_event="CPU"}'
        values: '99 99 99 99 99'
    promql_expr_test:
`
	const cpu = `{wait_event="CPU",wait_event_type="CPU"}`
	const lock = `{wait_event="relation",wait_event_type="Lock"}`
	var rules strings.Builder
	rules.WriteString(fixture)
	for _, tc := range []struct {
		cluster, at string
		step        time.Duration
		samples     []promTestSample
	}{
		{"dpg-a", "30s", 30 * time.Second, []promTestSample{{cpu, 4}}},
		{"dpg-a", "1m", time.Minute, []promTestSample{{cpu, 2}, {lock, 1}}},
		{"dpg-a", "90s", 30 * time.Second, nil},
		{"dpg-a", "90s", time.Minute, []promTestSample{{lock, 2}}},
		{"dpg-a", "2m", 30 * time.Second, nil},
		{"dpg-a-r-0123456789", "1m", 30 * time.Second, []promTestSample{{cpu, 6}}},
	} {
		req := PostgresGaugeRequest{Namespace: "tea-a", Cluster: tc.cluster, Metric: MetricDatabaseLoad,
			ReadReplica: tc.cluster != "dpg-a", Resolution: tc.step}
		query, unit, err := promPostgresGaugeQuery(req)
		if err != nil || unit != unitUnitless {
			t.Fatalf("load query = %s, %v, %v", query, unit, err)
		}
		appendPromTestExpression(&rules, query, tc.at, tc.samples)
	}
	runPromtoolTests(t, promtool, rules.String())
}
