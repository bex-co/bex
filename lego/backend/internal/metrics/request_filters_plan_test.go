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
	"net/http"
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
// Group by Host below Pro). Every surface refuses them on Hobby with
// PLAN_FEATURE_REQUIRED requestFilters, whether the scope names the service,
// a project holding it or an empty project; status-code filters and the other
// breakdowns stay open, and Pro is unchanged.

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
	svc.PathFilterSuggestionsSource = func(context.Context, PathFilterSuggestionsRequest) ([]string, error) { return nil, nil }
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
		"REST host":              restRefusal("/v1/metrics/http-requests", "host=web.onbex.co"),
		"REST path":              restRefusal("/v1/metrics/http-requests", "path=/api/*"),
		"REST aggregateBy host":  restRefusal("/v1/metrics/http-requests", "aggregateBy=host"),
		"GraphQL HOST":           gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "HOST", values: ["web.onbex.co"]}]}) { series { unit } } }`),
		"GraphQL PATH":           gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "PATH", values: ["/api/*"]}]}) { series { unit } } }`),
		"GraphQL aggregateBy":    gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["HOST"], filters: [%s]}) { series { unit } } }`),
		"MCP httpHost":           mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": "web.onbex.co"}),
		"MCP httpPath":           mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": "/api/*"}),
		"MCP aggregate by host":  mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "host"}),
		"REST host beside codes": restRefusal("/v1/metrics/http-requests", "statusCode=500&host=web.onbex.co"),
	}
	open := map[string]refusal{
		"REST statusCode":               restRefusal("/v1/metrics/http-requests", "statusCode=5xx"),
		"REST aggregateBy statusCode":   restRefusal("/v1/metrics/http-requests", "aggregateBy=statusCode"),
		"REST blank host and path":      restRefusal("/v1/metrics/http-requests", "host=&path="),
		"GraphQL STATUS_CODE":           gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", filters: [%s, {field: "STATUS_CODE", values: ["500"]}]}) { series { unit } } }`),
		"GraphQL aggregateBy METHOD":    gqlRefusal(`{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["METHOD"], filters: [%s]}) { series { unit } } }`),
		"MCP aggregate by statusCode":   mcpRefusal(map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "statusCode"}),
		"REST filters/path":             restRefusal("/v1/metrics/filters/path", "path=/api/*&host=web.onbex.co"),
		"GraphQL metricsFilters HOST":   gqlRefusal(`{ metricsFilters(query: {type: "HTTP", filters: [%s], outputFilters: ["HOST"]}) { values { field } } }`),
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
			for name, probe := range open {
				reads := 0
				if got := probe(t, planScopeService("hobby", scope.empty, &reads), i); got != "" {
					t.Errorf("Hobby %s refused with %q, want it open on every plan", name, got)
				}
			}
		})
	}
}

// The refusal is the coded one each surface gives every plan gate: REST's
// code and params, GraphQL's error and MCP's code prefix.
func TestRequestFiltersRefusalIsCoded(t *testing.T) {
	reads := 0
	svc := planScopeService("hobby", false, &reads)

	rec := serveREST(svc, "/v1/metrics/http-requests?resource=web&path=/api/*")
	var body struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Params  map[string]any `json:"params"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusBadRequest ||
		body.Code != core.PlanFeatureRequiredCode || body.Message != requestFiltersRefusal ||
		body.Params["feature"] != "requestFilters" || body.Params["plan"] != "hobby" || body.Params["requiredPlan"] != "pro" {
		t.Errorf("REST = %d %s, want 400 PLAN_FEATURE_REQUIRED requestFilters", rec.Code, rec.Body)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {name: "HTTP_REQUESTS", aggregateBy: ["HOST"], filters: [{field: "RESOURCE", values: ["web"]}]}) { series { unit } } }`})
	if len(res.Errors) != 1 || res.Errors[0].Message != requestFiltersRefusal ||
		res.Errors[0].Extensions["code"] != core.PlanFeatureRequiredCode || res.Errors[0].Extensions["feature"] != "requestFilters" {
		t.Errorf("GraphQL = %+v, want PLAN_FEATURE_REQUIRED requestFilters", res.Errors)
	}

	call, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics",
		Arguments: map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage", "http_request_count"}, "httpHost": "web.onbex.co"}})
	if err != nil || !call.IsError || !strings.HasPrefix(rendertest.MCPText(t, call), core.PlanFeatureRequiredCode) {
		t.Errorf("MCP = %v %q, want the whole call refused with PLAN_FEATURE_REQUIRED", err, rendertest.MCPText(t, call))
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
