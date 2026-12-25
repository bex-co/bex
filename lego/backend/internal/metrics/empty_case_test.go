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

// empty_case_test.go is w6/m110/t005's parity guard: REST, GraphQL and MCP all
// funnel through MetricsWithQuantiles, so a populated query is identical across
// them by construction — but the EMPTY case is assembled separately on each
// surface, and a nil slice marshals to `null` while an allocated one marshals
// to `[]`. The dashboard's "No data in range" state reads a list, so the two
// must not disagree.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEmptySeriesShapeMatchesAcrossSurfaces pins REST and MCP to the same empty
// shape. Regression for w6/m110/t005: MCP returned {"series":null} where REST
// returned [].
func TestEmptySeriesShapeMatchesAcrossSurfaces(t *testing.T) {
	var none []MetricSeries // what every surface accumulates when nothing matches

	restJSON, err := json.Marshal(toRenderMetrics(none))
	if err != nil {
		t.Fatalf("marshal REST: %v", err)
	}
	if got := string(restJSON); got != "[]" {
		t.Errorf("REST empty series = %s, want []", got)
	}

	mcpJSON, err := json.Marshal(renderMetricData{Type: "cpu_usage", Data: toRenderMetrics(none)})
	if err != nil {
		t.Fatalf("marshal MCP: %v", err)
	}
	if got := string(mcpJSON); got != `{"type":"cpu_usage","data":[]}` {
		t.Errorf(`MCP get_metrics empty entry = %s, want data [] — a nil slice marshals to null and diverges from REST (w6/m110/t005)`, got)
	}
	dsJSON, err := json.Marshal(datastoreMetricsResult{Series: metricSeriesOrEmpty(none)})
	if err != nil {
		t.Fatalf("marshal MCP get_datastore_metrics: %v", err)
	}
	if got := string(dsJSON); got != `{"series":[]}` {
		t.Errorf(`MCP get_datastore_metrics empty series = %s, want {"series":[]}`, got)
	}
}

// TestNonEmptySeriesRoundTripsUnchanged is the control: the nil-coalescing must
// not disturb a populated result on either surface.
func TestNonEmptySeriesRoundTripsUnchanged(t *testing.T) {
	series := []MetricSeries{{Unit: "bytes", Points: []MetricPoint{}}}

	if got := len(toRenderMetrics(series)); got != 1 {
		t.Errorf("REST populated series = %d entries, want 1", got)
	}
	if got := len(metricSeriesOrEmpty(series)); got != 1 {
		t.Errorf("MCP populated series = %d entries, want 1", got)
	}
}

// w37/m927 (w34-routine/479): a project, environment or region scope with
// nothing to read answers empty, but only after refusing what a read of one
// of its resources refuses. Each probe below is refused alike for the service
// named alone, through a project that holds it, and through an empty project.

// scopeService is service "web" in workspace tea-a; its project, prj-x, holds
// it, or nothing when empty.
func scopeService(empty bool) *Service {
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{webInst: {CPUCores: 0.5}}),
		func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) { return nil, nil },
		sampleApp("web"), podWithLimits(webInst))
	projects := fakeProjects{workspace: "tea-a"}
	if !empty {
		projects.resources = []savedsearch.Resource{{ID: "web", Name: "web", Type: appv1alpha1.TypeWebService}}
	}
	svc.Projects = projects
	return svc
}

// scopes are the three ways a probe names its resources, as REST query
// parameters, a GraphQL filter and MCP arguments.
var scopes = []struct {
	name  string
	empty bool
	rest  string
	gql   string
	mcp   map[string]any
}{
	{"the service", false, "resource=web", `{field: "RESOURCE", values: ["web"]}`, map[string]any{"resourceId": "web"}},
	{"its project", false, "project=prj-x", `{field: "PROJECT", values: ["prj-x"]}`, map[string]any{"project": "prj-x"}},
	{"an empty project", true, "project=prj-x", `{field: "PROJECT", values: ["prj-x"]}`, map[string]any{"project": "prj-x"}},
}

// refusal reads a probe's answer as its error message, "" when it succeeded.
type refusal func(t *testing.T, svc *Service, scope int) string

func restRefusal(path, query string) refusal {
	return func(t *testing.T, svc *Service, scope int) string {
		t.Helper()
		rec := serveREST(svc, path+"?"+scopes[scope].rest+"&"+query)
		if rec.Code == http.StatusOK {
			return ""
		}
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET %s = %d %s, want 200 or 400", path, rec.Code, rec.Body.String())
		}
		var body struct{ Message string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Message == "" {
			t.Fatalf("GET %s body %s: %v", path, rec.Body.String(), err)
		}
		return body.Message
	}
}

// gqlRefusal runs query with the scope's filter in place of %s.
func gqlRefusal(query string) refusal {
	return func(t *testing.T, svc *Service, scope int) string {
		t.Helper()
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: strings.Replace(query, "%s", scopes[scope].gql, 1)})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}
}

func mcpRefusal(args map[string]any) refusal {
	return func(t *testing.T, svc *Service, scope int) string {
		t.Helper()
		call := map[string]any{}
		for k, v := range scopes[scope].mcp {
			call[k] = v
		}
		for k, v := range args {
			call[k] = v
		}
		res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: call})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			return ""
		}
		return rendertest.MCPText(t, res)
	}
}

func TestEmptyScopeRefusesWhatAResourceRefuses(t *testing.T) {
	ninePaths := "/*/*/*/*/*/*/*/*/*"
	probes := map[string]refusal{
		// REST: filters, the reads and a datastore read (479 repros 1 and 2).
		"REST filters/http statusCode":      restRefusal("/v1/metrics/filters/http", "statusCode=BOGUS"),
		"REST filters/http host length":     restRefusal("/v1/metrics/filters/http", "host="+strings.Repeat("h", maxHostPatternLen+1)),
		"REST filters/path statusCode":      restRefusal("/v1/metrics/filters/path", "statusCode=BOGUS"),
		"REST filters/path wildcards":       restRefusal("/v1/metrics/filters/path", "path="+ninePaths),
		"REST http-requests wildcards":      restRefusal("/v1/metrics/http-requests", "path="+ninePaths),
		"REST cpu blank instance":           restRefusal("/v1/metrics/cpu", "instance="),
		"REST cpu host":                     restRefusal("/v1/metrics/cpu", "host=evil.com"),
		"REST cpu statusCode":               restRefusal("/v1/metrics/cpu", "statusCode=500"),
		"REST cpu-limit aggregationMethod":  restRefusal("/v1/metrics/cpu-limit", "aggregationMethod=AVG"),
		"REST disk-usage aggregationMethod": restRefusal("/v1/metrics/disk-usage", "kind=service&aggregationMethod=SUM"),
		"REST bandwidth aggregationMethod":  restRefusal("/v1/metrics/bandwidth", "aggregationMethod=MAX"),
		"REST http-requests percentage":     restRefusal("/v1/metrics/http-requests", "percentage=true"),
		"REST instance-count instance":      restRefusal("/v1/metrics/instance-count", "instance=web-1"),
		"REST cpu future start":             restRefusal("/v1/metrics/cpu", "startTime=2099-01-01T00:00:00Z"),
		"REST disk kind":                    restRefusal("/v1/metrics/disk", "kind=bogus"),
		"REST disk-usage percentage":        restRefusal("/v1/metrics/disk-usage", "kind=service&percentage=true"),
		"REST disk-usage future start":      restRefusal("/v1/metrics/disk-usage", "kind=service&startTime=2099-01-01T00:00:00Z"),
		"REST filters/http future start":    restRefusal("/v1/metrics/filters/http", "startTime=2099-01-01T00:00:00Z"),
		// GraphQL metricsFilters and metrics (479 repros 3 and 4).
		"GraphQL metricsFilters duplicate output": gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s], outputFilters: ["HOST", "HOST"]}) { values { field } } }`),
		"GraphQL metricsFilters nine outputs":     gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s], outputFilters: ["A", "B", "C", "D", "E", "F", "G", "H", "I"]}) { values { field } } }`),
		"GraphQL metricsFilters statusCode":       gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s, {field: "STATUS_CODE", values: ["BOGUS"]}], outputFilters: ["HOST"]}) { values { field } } }`),
		"GraphQL metrics CPU statusCode":          gqlRefusal(`{ metrics(query: {name: "CPU", filters: [%s, {field: "STATUS_CODE", values: ["BOGUS"]}]}) { series { unit } } }`),
		"GraphQL metrics CPU host":                gqlRefusal(`{ metrics(query: {name: "CPU", filters: [%s, {field: "HOST", values: ["evil.com"]}]}) { series { unit } } }`),
		"GraphQL metrics CPU blank instance":      gqlRefusal(`{ metrics(query: {name: "CPU", filters: [%s, {field: "INSTANCE", values: [""]}]}) { series { unit } } }`),
		"GraphQL metrics DISK_USAGE percentage":   gqlRefusal(`{ metrics(query: {name: "DISK_USAGE", percentage: true, filters: [%s]}) { series { unit } } }`),
		"GraphQL metrics DISK_USAGE instance":     gqlRefusal(`{ metrics(query: {name: "DISK_USAGE", filters: [%s, {field: "INSTANCE", values: ["web-1"]}]}) { series { unit } } }`),
		"GraphQL metrics HTTP_LATENCY quantile":   gqlRefusal(`{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [%s]}) { series { unit } } }`),
		// MCP get_metrics (479 repro 5 & w34-routine/033).
		"MCP http_request_count wildcards": mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": ninePaths}),
		"MCP cpu_usage blank instance":     mcpRefusal(map[string]any{"metricTypes": []string{"cpu_usage"}, "instance": []string{""}}),
		"MCP http_latency host length":     mcpRefusal(map[string]any{"metricTypes": []string{"http_latency"}, "httpHost": strings.Repeat("h", maxHostPatternLen+1)}),
		"MCP http_latency quantile":        mcpRefusal(map[string]any{"metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 5.0}),
		"MCP cpu_usage inverted window":    mcpRefusal(map[string]any{"metricTypes": []string{"cpu_usage"}, "startTime": "2026-12-01T00:00:00Z", "endTime": "2026-01-01T00:00:00Z"}),
		"MCP cpu_usage future start":       mcpRefusal(map[string]any{"metricTypes": []string{"cpu_usage"}, "startTime": "2099-01-01T00:00:00Z"}),
	}
	for name, probe := range probes {
		t.Run(name, func(t *testing.T) {
			want := ""
			for i, scope := range scopes {
				got := probe(t, scopeService(scope.empty), i)
				if got == "" {
					t.Fatalf("%s answered, want it refused", scope.name)
				}
				if i == 0 {
					want = got
				} else if got != want {
					t.Errorf("%s refused with %q; %s with %q", scope.name, got, scopes[0].name, want)
				}
			}
		})
	}
}

// A refused instance selection is named as the call sent it (w34-routine/582):
// GraphQL's INSTANCE filter, and get_metrics' `instance` argument, whose blank
// entry is named by its index. REST refuses its own `instance` first, and
// answers ids of more bytes than a read takes in Render's words once its
// shape holds (TestRenderMetricsInstanceBytesBound, w6/406).
func TestInstanceRefusalsNameTheArgumentTheCallSent(t *testing.T) {
	// Ids of one byte more than a read takes in all (maxInstanceBytes).
	many := make([]string, maxInstanceBytes/8+1)
	for i := range many {
		many[i] = fmt.Sprintf("web-%04d", i)
	}
	list := func(instances []string) string {
		values, _ := json.Marshal(instances)
		return string(values)
	}
	graphQL := func(name string, instances []string) refusal {
		return gqlRefusal(`{ metrics(query: {name: "` + name + `", filters: [%s, {field: "INSTANCE", values: ` + list(instances) + `}]}) { series { unit } } }`)
	}
	getMetrics := func(metricType string, instances []string) refusal {
		return mcpRefusal(map[string]any{"metricTypes": []string{metricType}, "instance": instances})
	}
	const perInstance = " applies only to per-instance cpu/memory and connection metrics"
	for name, tc := range map[string]struct {
		call refusal
		want string
	}{
		"GraphQL blank":            {graphQL("CPU", []string{"web-1", ""}), "bad request: INSTANCE filter values must be non-empty"},
		"GraphQL too many":         {graphQL("CPU", many), "bad request: at most 16384 bytes of INSTANCE values per request"},
		"GraphQL as many":          {graphQL("CPU", many[1:]), ""},
		"GraphQL wrong metric":     {graphQL("HTTP_REQUESTS", []string{"web-1"}), "bad request: INSTANCE filter" + perInstance},
		"get_metrics blank":        {getMetrics("cpu_usage", []string{"", "web-1"}), "bad request: instance[0] must be non-empty"},
		"get_metrics blank second": {getMetrics("cpu_usage", []string{"web-1", ""}), "bad request: instance[1] must be non-empty"},
		"get_metrics too many":     {getMetrics("cpu_usage", many), "bad request: at most 16384 bytes of instance values per request"},
		"get_metrics as many":      {getMetrics("cpu_usage", many[1:]), ""},
		"get_metrics wrong metric": {getMetrics("http_request_count", []string{"web-1"}), "bad request: instance" + perInstance},
		"REST blank":               {restRefusal("/v1/metrics/cpu", "instance="), "invalid instance id: "},
		"REST wrong metric":        {restRefusal("/v1/metrics/http-requests", "instance=web-1"), "invalid filter for query name"},
	} {
		t.Run(name, func(t *testing.T) {
			for i, scope := range scopes {
				if got := tc.call(t, scopeService(scope.empty), i); got != tc.want {
					t.Errorf("%s refused with %q, want %q", scope.name, got, tc.want)
				}
			}
		})
	}
}

// The same reads without the bad argument still answer an empty project with
// nothing.
func TestEmptyScopeStillAnswersAValidRead(t *testing.T) {
	const empty = 2
	reads := map[string]refusal{
		"REST filters/http":  restRefusal("/v1/metrics/filters/http", "statusCode=5xx&host=example.com"),
		"REST filters/path":  restRefusal("/v1/metrics/filters/path", "path=/api/*"),
		"REST http-requests": restRefusal("/v1/metrics/http-requests", "path=/api/*&host=example.com&statusCode=500"),
		// No instance: a project read looks up the resource one names, and
		// answers 404 when it exists nowhere, as Render's does (w6/358).
		"REST cpu":                        restRefusal("/v1/metrics/cpu", "aggregationMethod=MAX&percentage=true"),
		"REST disk":                       restRefusal("/v1/metrics/disk", "kind=service"),
		"REST disk-usage":                 restRefusal("/v1/metrics/disk-usage", "startTime=1970-01-12T12:00:00Z"),
		"GraphQL metricsFilters":          gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s, {field: "STATUS_CODE", values: ["5xx"]}], outputFilters: ["HOST", "STATUS_CODE"]}) { values { field } } }`),
		"GraphQL metrics HTTP_REQUESTS":   gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "HOST", values: ["example.com"]}]}) { series { unit } } }`),
		"GraphQL metrics CPU":             gqlRefusal(`{ metrics(query: {name: "CPU", filters: [%s, {field: "INSTANCE", values: ["web-1"]}]}) { series { unit } } }`),
		"MCP get_metrics requests":        mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count", "cpu_usage"}, "httpPath": "/api/*", "cpuUsageAggregationMethod": "MAX"}),
		"MCP get_metrics cpu":             mcpRefusal(map[string]any{"metricTypes": []string{"cpu_usage"}, "instance": []string{"web-1"}}),
		"MCP get_metrics active conns":    mcpRefusal(map[string]any{"metricTypes": []string{"active_connections"}, "instance": []string{"dpg-1"}}),
		"REST active-connections no kind": restRefusal("/v1/metrics/active-connections", ""),
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			if got := read(t, scopeService(true), empty); got != "" {
				t.Fatalf("refused with %q, want an empty answer", got)
			}
		})
	}
}
