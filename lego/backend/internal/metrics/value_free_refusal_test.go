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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// A metrics refusal names the argument and what it accepts, and never repeats
// the value sent (ADR006, w22/m1214; w34-routine/427 and the echo of 278).
// Each case sends the marker as one argument and must still answer a 400.
func TestMetricsRefusalsNeverEchoTheValue(t *testing.T) {
	ctx := context.Background()
	m := valueFreeMarker
	svc, _, _ := activityService(t, sampleApp("web"), sampleDatabase("pg", false), samplePaidKeyValue("cache"), diskService("disk-web"))
	project, _ := projectFixture(t)
	envDoc := savedsearch.Document{Version: savedsearch.Version, Filters: []savedsearch.Filter{
		{Field: savedsearch.FieldEnvironment, Operator: savedsearch.OpIs, Values: []string{"evm-other"}},
	}}

	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"cpuUsageAggregationMethod", func() error { _, err := parseMCPCPUAggregation(m); return err }},
		// Render's `<METRIC> does not support aggregation method <V>` repeats
		// the value upper-cased only when it is made of an id's characters in
		// one case (w6/m1168).
		{"REST aggregationMethod", func() error { return restAggregations["cpu"].refuse(m) }},
		{"REST aggregationMethod upper-cased", func() error { return restAggregations["cpu-limit"].refuse(strings.ToLower(m) + "_x") }},
		{"aggregateHttpRequestCountsBy", func() error { _, err := requestGroupBy("aggregateHttpRequestCountsBy", m); return err }},
		{"checkGroupBy", func() error { return checkGroupBy(MetricHTTPRequests, m) }},
		{"active connections on an unknown kind", func() error { _, err := activeConnectionsMetric(m, m); return err }},
		{"duplicate outputFilters", func() error { _, _, err := checkOutputFilters([]string{m, m}); return err }},
		{"service metric", func() error { _, err := svc.Metrics(ctx, MetricQuery{App: "web", Metric: m}); return err }},
		{"datastore kind", func() error {
			_, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: m, Resource: "pg", Metric: MetricDisk})
			return err
		}},
		{"empty-scope datastore kind", func() error { return svc.checkEmptyDatastoreRead(DatastoreMetricQuery{Kind: m}) }},
		{"Postgres metric", func() error {
			_, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreDatabase, Resource: "pg", Metric: m})
			return err
		}},
		{"Key Value metric", func() error {
			_, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreKeyValue, Resource: "cache", Metric: m})
			return err
		}},
		{"service disk metric", func() error {
			_, err := svc.DatastoreMetrics(ctx, DatastoreMetricQuery{Kind: DatastoreService, Resource: "disk-web", Metric: m})
			return err
		}},
		{"project metric", func() error {
			_, err := project.projectMetrics(ctx, ProjectMetricQuery{Project: "prj-x", Metric: m}, nil)
			return err
		}},
		{"project groupBy", func() error {
			_, err := project.projectMetrics(ctx, ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, GroupBy: m}, nil)
			return err
		}},
		{"GraphQL metrics name", func() error { _, err := metricsQueryInputFromArgs(map[string]any{"name": m}); return err }},
		{"GraphQL projectMetrics name", func() error { _, err := projectMetricsQueryFromArgs(map[string]any{"name": m}); return err }},
		{"GraphQL datastoreMetrics name", func() error {
			_, err := datastoreMetricsQueryInputFromArgs(map[string]any{"resource": "pg", "name": m})
			return err
		}},
		{"GraphQL aggregateBy", func() error {
			_, err := metricsQueryInputFromArgs(map[string]any{"name": "HTTP_REQUESTS", "aggregateBy": []any{"STATUS_CODE", m},
				"filters": []any{map[string]any{"field": filterFieldResource, "values": []any{"web"}}}})
			return err
		}},
		{"GraphQL aggregationMethod", func() error { return gqlAggregation(m, &MetricQuery{Metric: MetricCPU}) }},
		{"GraphQL RESOURCE_TYPE", func() error { _, err := gqlScopeNarrowing("", []string{"server", m}, nil); return err }},
		{"GraphQL ENVIRONMENT against filterDocument", func() error { return checkDocumentAgrees(envDoc, m, nil) }},
		// Render's `invalid instance id: <id>` repeats only an id's
		// characters (w6/336).
		{"instance id", func() error { return checkInstanceIDs([]string{m + "-x"}, nil) }},
		// Render's `could not parse input <v>` does too (w6/342).
		{"REST statusCode", func() error {
			_, _, err := parseMetricParams(httptest.NewRequest(http.MethodGet, "/v1/metrics/http-requests?statusCode="+m, nil))
			return err
		}},
		{"REST quantile", func() error {
			_, _, err := parseMetricParams(httptest.NewRequest(http.MethodGet, "/v1/metrics/http-latency?quantile="+m, nil))
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("err = %v, want ErrBadRequest", err)
			}
			if strings.Contains(strings.ToLower(err.Error()), strings.ToLower(m)) {
				t.Errorf("err = %q repeats the value sent", err)
			}
			var coded *core.CodedError
			if errors.As(err, &coded) {
				for k, v := range coded.Extensions() {
					if s, ok := v.(string); ok && strings.Contains(s, m) {
						t.Errorf("extensions[%s] = %q repeats the value sent", k, s)
					}
				}
			}
		})
	}
}

// The REST body of a datastore read names neither the kind nor the metric
// sent, in its error, its message or anywhere else, nor a resource named in
// other than an id's characters (w6/342).
func TestMetricsRESTRefusalsNeverEchoTheValue(t *testing.T) {
	svc, _, _ := activityService(t, sampleDatabase("pg", false), diskService("disk-web"))
	for _, path := range []string{
		"/v1/metrics/disk-usage?resource=pg&kind=" + valueFreeMarker,
		"/v1/metrics/active-connections?resource=pg&kind=" + valueFreeMarker,
		"/v1/metrics/cpu?resource=" + valueFreeMarker,
		"/v1/metrics/active-connections?resource=" + valueFreeMarker,
	} {
		rec := serveREST(svc, path)
		if rec.Code/100 != 4 || strings.Contains(rec.Body.String(), valueFreeMarker) {
			t.Errorf("GET %s = %d %s, want a refusal that does not repeat the value", path, rec.Code, rec.Body)
		}
	}
}
