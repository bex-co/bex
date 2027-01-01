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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
)

// planResources is a paid plan's: what the container requests is its limit.
func planResources(cpu, memory string) corev1.ResourceRequirements {
	plan := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory)}
	return corev1.ResourceRequirements{Requests: plan, Limits: plan}
}

// w6/456: the unit of each /metrics series Render was read for, live
// 2026-12-27 and 2026-12-28 with the reference account's Render CLI login,
// read-only, on a running web service and a running Postgres. Its counts are
// unitless, broken down or not. MCP get_metrics relays REST's series, and
// GraphQL keeps count, by which the dashboard and the mobile app format a
// value.
func TestRenderMetricsUnitsAnswerRendersLiveRead(t *testing.T) {
	const web = "srv-aaaaaaaaaaaaaaaaaaaa"
	now := currentHour()
	at := now.Add(-10 * time.Minute)
	kv, pg := censusDatastore("tea-a", "main", now.Add(-24*time.Hour))
	app := tenantWebApp("tea-a", web, "web")
	// A service's limits are its running pods'.
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-6f7d9c-x2x7k", Namespace: app.Namespace, Labels: map[string]string{core.PodLabelApp: app.Name, core.LabelAppID: web}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Resources: planResources("1", "2Gi")}}},
	}
	// The sources are production's, over a Prometheus that answers every
	// query one instance's series, so each unit is the one they name.
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"pod":%q},"values":[[%d,"2"]]}]}}`, pod.Name, at.Unix())
	}))
	defer prom.Close()
	requests := func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		labels := map[string]string{}
		if req.GroupBy != "" {
			labels[req.GroupBy] = "a"
		}
		return []metrics.MetricSeries{{Labels: labels, Points: []metrics.MetricPoint{{Timestamp: at.Format(time.RFC3339), Value: 2}}}}, nil
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(app, pod, kv, pg), Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"}, Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys:              newFakeKeyStore(),
		RequestMetrics:       requests,
		RequestLogMetrics:    requests,
		ResourceMetricsRange: metrics.NewPrometheusResourceSource(prom.URL, nil),
		DatastoreResource:    metrics.NewPrometheusDatastoreResourceSource(prom.URL, nil),
		DiskUsage:            metrics.NewPrometheusDiskUsageSource(prom.URL, nil),
		DBConnections:        metrics.NewPrometheusDBConnectionsSource(prom.URL, nil),
		KeyValueStats:        metrics.NewPrometheusKeyValueStatsSource(prom.URL, nil),
	})

	type unitSeries []struct{ Unit string }
	answers := func(surface, read, body string, got unitSeries, want string) {
		t.Helper()
		if len(got) == 0 || slices.ContainsFunc(got, func(s struct{ Unit string }) bool { return s.Unit != want }) {
			t.Errorf("%s %s = %s, want series in %q", surface, read, body, want)
		}
	}
	for _, tc := range []struct{ read, resource, want string }{
		{"http-requests?", web, "unitless"},
		{"http-requests?aggregateBy=statusCode&", web, "unitless"},
		{"http-requests?aggregateBy=host&", web, "unitless"},
		{"http-latency?quantile=0.5&", web, "seconds"},
		{"instance-count?", web, "unitless"},
		{"cpu?", web, "cpu"},
		{"cpu?aggregationMethod=AVG&", web, "cpu"},
		{"cpu-limit?", web, "cpu"},
		{"memory?", web, "bytes"},
		{"memory-limit?", web, "bytes"},
		{"bandwidth?", web, "mb"},
		{"bandwidth-sources?", web, "mb"},
		{"instance-count?", pg.Name, "unitless"},
		{"active-connections?", pg.Name, "unitless"},
		{"cpu?", pg.Name, "cpu"},
		{"cpu-limit?", pg.Name, "cpu"},
		{"memory?", pg.Name, "bytes"},
		{"memory-limit?", pg.Name, "bytes"},
		{"disk-usage?", pg.Name, "bytes"},
		{"disk-capacity?", pg.Name, "bytes"},
		// The account has no Key Value, which bex answers as a Postgres, and
		// Render no db-connections, bex's own name for active-connections.
		{"instance-count?", kv.Name, "unitless"},
		{"active-connections?", kv.Name, "unitless"},
		{"db-connections?", pg.Name, "unitless"},
	} {
		read := tc.read + "resource=" + tc.resource
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+read, testToken, "")
		var got unitSeries
		if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
			t.Errorf("GET %s = %d %s, want its series", read, rec.Code, rec.Body)
			continue
		}
		answers("GET", read, rec.Body.String(), got, tc.want)
	}

	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true})
	for _, tc := range []struct{ metricType, resource, want string }{
		{"http_request_count", web, "unitless"},
		{"http_latency", web, "seconds"},
		{"instance_count", web, "unitless"},
		{"cpu_usage", web, "cpu"},
		{"memory_usage", web, "bytes"},
		{"instance_count", pg.Name, "unitless"},
		{"active_connections", pg.Name, "unitless"},
		{"active_connections", kv.Name, "unitless"},
	} {
		failed, body := callResult(t, cs, "get_metrics", map[string]any{"resourceId": tc.resource, "metricTypes": []string{tc.metricType}})
		var got struct{ Metrics []struct{ Data unitSeries } }
		if err := json.Unmarshal([]byte(body), &got); failed || err != nil || len(got.Metrics) != 1 {
			t.Errorf("get_metrics %s of %s = isError %v %s, want its metric", tc.metricType, tc.resource, failed, body)
			continue
		}
		answers("get_metrics", tc.metricType+" of "+tc.resource, body, got.Metrics[0].Data, tc.want)
	}

	for _, tc := range []struct{ name, resource string }{
		{"HTTP_REQUESTS", web}, {"INSTANCES", web}, {"ACTIVE_CONNECTIONS", pg.Name},
	} {
		query, _ := json.Marshal(map[string]string{"query": `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + tc.resource + `"]}], name: "` + tc.name + `"}) { series { unit } } }`})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(query))
		var got struct {
			Data struct{ Metrics struct{ Series unitSeries } }
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		answers("GraphQL", tc.name, rec.Body.String(), got.Data.Metrics.Series, "count")
	}
}
