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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/m924: Render makes filtering request metrics by host or path, and
// grouping them by host, Pro-and-higher features
// (render.com/docs/service-metrics; its dashboard disables Host, Path and
// Group by Host below Pro). On Hobby GraphQL, the dashboard's read, refuses
// them with PLAN_FEATURE_REQUIRED requestFilters, and REST and MCP answer as
// Render's REST does (w6/502): a filter keeps no request, so nothing is read,
// and a breakdown by host is the total. No host or path is listed to filter by,
// on GraphQL either (w6/527). The scope may name the service, a project holding
// it or an empty project. Status-code filters and the other breakdowns stay
// open, and Pro is unchanged.

const requestFiltersRefusal = "bad request: request metrics by host or path require the Pro plan or higher; this workspace is on Hobby"

// planScopeService is scopeService in a workspace on plan, its service
// labelled with that workspace and its request-log store wired, counting the
// request reads that reach a source.
func planScopeService(plan string, empty bool, reads *int) *Service {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: "tea-a"}
	count := func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
		*reads++
		return nil, nil
	}
	svc := newService(staticResourceMetrics(map[string]PodResourceUsage{webInst: {CPUCores: 0.5}}), count, app, podWithLimits(webInst))
	svc.RequestLogMetrics = count
	svc.PathFilterSuggestionsSource = func(context.Context, PathFilterSuggestionsRequest) ([]string, error) {
		*reads++
		return nil, nil
	}
	svc.HTTPFilterValuesSource = func(context.Context, HTTPFilterValuesRequest) (HTTPFilterValues, error) {
		*reads++
		return HTTPFilterValues{}, nil
	}
	projects := fakeProjects{workspace: "tea-a"}
	if !empty {
		projects.resources = []savedsearch.Resource{{ID: "web", Name: "web", Type: appv1alpha1.TypeWebService}}
	}
	svc.Projects = projects
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
	return svc
}

func TestRequestFiltersFollowThePlan(t *testing.T) {
	gated := map[string]refusal{
		"GraphQL HOST":        gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "HOST", values: ["web.onbex.co"]}]}) { series { unit } } }`),
		"GraphQL PATH":        gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "PATH", values: ["/api/*"]}]}) { series { unit } } }`),
		"GraphQL aggregateBy": gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["HOST"], filters: [%s]}) { series { unit } } }`),
	}
	empty := map[string]refusal{
		"REST host":              restRefusal("/v1/metrics/http-requests", "host=web.onbex.co"),
		"REST path":              restRefusal("/v1/metrics/http-requests", "path=/api/*"),
		"REST host beside codes": restRefusal("/v1/metrics/http-requests", "statusCode=500&host=web.onbex.co"),
		"MCP httpHost":           mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": "web.onbex.co"}),
		"MCP httpPath":           mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": "/api/*"}),
		"REST filters/path":      restRefusal("/v1/metrics/filters/path", "path=/api/*&host=web.onbex.co"),
		"REST filters/http host": restRefusal("/v1/metrics/filters/http", "host=web.onbex.co&statusCode=200"),
		"GraphQL HOST values":    gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s], outputFilters: ["HOST"]}) { values { field } } }`),
	}
	open := map[string]refusal{
		"REST statusCode":               restRefusal("/v1/metrics/http-requests", "statusCode=500"),
		"REST aggregateBy host":         restRefusal("/v1/metrics/http-requests", "aggregateBy=host"),
		"REST aggregateBy statusCode":   restRefusal("/v1/metrics/http-requests", "aggregateBy=statusCode"),
		"REST blank host and path":      restRefusal("/v1/metrics/http-requests", "host=&path="),
		"GraphQL STATUS_CODE":           gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "STATUS_CODE", values: ["500"]}]}) { series { unit } } }`),
		"GraphQL aggregateBy METHOD":    gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["METHOD"], filters: [%s]}) { series { unit } } }`),
		"MCP aggregate by host":         mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "host"}),
		"MCP aggregate by statusCode":   mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "statusCode"}),
		"REST filters/http":             restRefusal("/v1/metrics/filters/http", "statusCode=200"),
		"MCP host on bandwidth and cpu": mcpRefusal(map[string]any{"metricTypes": []string{"bandwidth_usage", "cpu_usage"}, "httpHost": "web.onbex.co"}),
	}
	for i, scope := range scopes {
		t.Run(scope.name, func(t *testing.T) {
			for name, probe := range gated {
				reads := 0
				if got := probe(t, planScopeService("hobby", scope.empty, &reads), i); !strings.Contains(got, strings.TrimPrefix(requestFiltersRefusal, "bad request: ")) {
					t.Errorf("Hobby %s = %q, want the requestFilters refusal", name, got)
				}
				if reads != 0 {
					t.Errorf("Hobby %s reached a request source %d times", name, reads)
				}
				if got := probe(t, planScopeService("pro", scope.empty, &reads), i); got != "" {
					t.Errorf("Pro %s refused with %q", name, got)
				}
			}
			for name, probe := range empty {
				reads := 0
				if got := probe(t, planScopeService("hobby", scope.empty, &reads), i); got != "" || reads != 0 {
					t.Errorf("Hobby %s = %q and reached a request source %d times, want an answer of nothing read", name, got, reads)
				}
				if got := probe(t, planScopeService("pro", scope.empty, &reads), i); got != "" || !scope.empty && reads == 0 {
					t.Errorf("Pro %s = %q and reached a request source %d times, want its read", name, got, reads)
				}
			}
			for name, probe := range open {
				reads := 0
				if got := probe(t, planScopeService("hobby", scope.empty, &reads), i); got != "" {
					t.Errorf("Hobby %s refused with %q, want it open on every plan", name, got)
				}
			}
		})
	}
}

// The refusal is the coded one GraphQL gives every plan gate.
func TestRequestFiltersRefusalIsCoded(t *testing.T) {
	reads := 0
	schema, err := gqlSchema(planScopeService("hobby", false, &reads))
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["HOST"], filters: [{field: "RESOURCE", values: ["web"]}]}) { series { unit } } }`})
	if len(res.Errors) != 1 || res.Errors[0].Message != requestFiltersRefusal ||
		res.Errors[0].Extensions["code"] != core.PlanFeatureRequiredCode || res.Errors[0].Extensions["feature"] != "requestFilters" {
		t.Errorf("GraphQL = %+v, want PLAN_FEATURE_REQUIRED requestFilters", res.Errors)
	}
	if reads != 0 {
		t.Errorf("a refused read reached a request source %d times", reads)
	}
}

// Render's MCP server answers a Hobby http_latency with an empty series
// (w37/m897), and a host or path does not change that: latency's own gate is
// judged first, so the call keeps its other series.
func TestMCPHobbyLatencyWithAHostStaysEmpty(t *testing.T) {
	reads := 0
	svc := planScopeService("hobby", false, &reads)
	call, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics",
		Arguments: map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage", "http_latency"}, "httpPath": "/api/*"}})
	if err != nil || call.IsError {
		t.Fatalf("get_metrics = %v %q", err, rendertest.MCPText(t, call))
	}
	var got renderMetricsResponse
	if err := json.Unmarshal([]byte(rendertest.MCPText(t, call)), &got); err != nil || len(got.Metrics) != 2 ||
		got.Metrics[1].Type != "http_latency" || len(got.Metrics[1].Data) != 0 {
		t.Fatalf("get_metrics = %s (%v), want cpu_usage and an empty http_latency", rendertest.MCPText(t, call), err)
	}
}
