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
	"math"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestMCPEmptyScopeValidation guards w34-routine/033: MCP get_metrics scoped to
// an empty project/environment (or one whose resources are all filtered out by
// keep or skipped per metric) must still enforce unknown metricTypes, window
// bounds, step/point budgets, quantile range and count checks, and resolution
// bounds — matching REST /v1/metrics/* and GraphQL metrics — while keeping
// Hobby http_latency empty on valid arguments per Render MCP (w37/m897).
func TestMCPEmptyScopeValidation(t *testing.T) {
	const (
		ws       = "tea-empty-scope"
		prjEmpty = "prj-empty"
		evmEmpty = "evm-empty"
		pgID     = "dpg-pgonly11111111111111"
	)
	fixedNow := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	newScopedMCP := func(t *testing.T, plan string, resources []savedsearch.Resource) *mcp.ClientSession {
		t.Helper()
		pg := sampleDatabase(pgID, false)
		pg.Namespace = ws
		pg.Labels = map[string]string{core.LabelTenant: ws}

		ownApp := sampleApp("web")
		ownApp.Namespace = ws
		ownApp.Labels = map[string]string{core.LabelTenant: ws, core.LabelAppID: "srv-own"}
		foreignApp := sampleApp("foreign")
		foreignApp.Namespace = "tea-other"
		foreignApp.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-foreign"}

		svc := newService(
			staticResourceMetrics(map[string]PodResourceUsage{webInst: {CPUCores: 0.25}}),
			func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
				return []MetricSeries{{Unit: unitSeconds, Points: []MetricPoint{{Value: 0.1}}}}, nil
			},
			ownApp, foreignApp, pg, podWithLimits(webInst),
		)
		svc.Clock = func() time.Time { return fixedNow }
		svc.MaxQueryHours = 720
		svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject(ws): true}}
		svc.Workspace = multiWorkspaceResolver{defaultTenant: ws, members: map[string]bool{ws: true}}
		svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })
		svc.DatastoreResource = func(_ context.Context, _ DatastoreResourceRequest) ([]MetricSeries, error) {
			return []MetricSeries{{Unit: unitCores, Points: []MetricPoint{{Value: 0.1}}}}, nil
		}
		svc.Projects = fakeProjects{workspace: ws, resources: resources}

		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		st, ct := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, st, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return cs
	}

	callErr := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil {
			t.Fatalf("protocol error for %v: %v", args, err)
		}
		if !res.IsError {
			t.Fatalf("get_metrics(%v) succeeded with %q, want error", args, rendertest.MCPText(t, res))
		}
		return rendertest.MCPText(t, res)
	}

	callEmpty := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("valid empty-scope query %v failed: err=%v text=%q", args, err, rendertest.MCPText(t, res))
		}
		var got []renderMetricsResponse
		if err := json.Unmarshal([]byte(rendertest.MCPText(t, res)), &got); err != nil {
			t.Fatalf("decode %q: %v", rendertest.MCPText(t, res), err)
		}
		if len(got) != 0 {
			t.Errorf("got %d responses, want empty []", len(got))
		}
	}

	proCS := newScopedMCP(t, "pro", nil)
	tooManyQuantiles := spreadQuantiles(maxAnswerPoints/60 + 1) // of the default hour's 60 points each

	for _, tc := range []struct {
		name      string
		args      map[string]any
		wantSub   string
		wantExact string
	}{
		{
			name:      "empty project unknown metric",
			args:      map[string]any{"project": prjEmpty, "metricTypes": []string{"bogus_metric"}},
			wantExact: "invalid metric type: bogus_metric. Must be one of: " + renderMCPMetricTypesList,
		},
		{
			name: "empty project inverted window",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
				"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-01-01T00:00:00Z",
			},
			wantSub: "end time must be after start time",
		},
		{
			name: "empty environment inverted window",
			args: map[string]any{
				"environment": evmEmpty, "metricTypes": []string{"cpu_usage"},
				"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-01-01T00:00:00Z",
			},
			wantSub: "end time must be after start time",
		},
		{
			name: "empty project future start with omitted end",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
				"startTime": "2099-01-01T00:00:00Z",
			},
			wantSub: "end time must be after start time",
		},
		{
			name: "empty project clamped 720h window exceeds point budget at default 60s resolution",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
				"startTime": "2020-01-01T00:00:00Z", "endTime": "2026-11-25T00:00:00Z",
			},
			wantSub: "raise resolutionSeconds",
		},
		{
			name: "empty project httpLatencyQuantile > 1",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"http_latency"},
				"httpLatencyQuantile": 5.0,
			},
			wantExact: "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0",
		},
		{
			name: "empty project legacy quantile < 0",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
				"quantile": -0.1,
			},
			wantExact: "invalid httpLatencyQuantile: -0.100000. Must be between 0.0 and 1.0",
		},
		{
			name: "empty project quantiles array out of range",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"http_latency"},
				"quantiles": []float64{0.5, 5.0},
			},
			wantExact: "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0",
		},
		{
			name: "empty project quantiles array exceeds maxAnswerPoints",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"http_latency"},
				"quantiles": tooManyQuantiles,
			},
			wantSub: "18334 quantiles over this window and step answer 1100040 points; the limit is 1100000",
		},
		{
			name: "empty project negative resolution",
			args: map[string]any{
				"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
				"resolution": -1,
			},
			wantSub: "resolution must be a number of at least 30",
		},
		{
			name: "explicit resource quantiles array out of range",
			args: map[string]any{
				"resourceId": "srv-own", "metricTypes": []string{"http_latency"},
				"quantiles": []float64{5.0},
			},
			wantExact: "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := callErr(t, proCS, tc.args)
			if tc.wantExact != "" && got != tc.wantExact {
				t.Errorf("got %q, want exact %q", got, tc.wantExact)
			}
			if tc.wantSub != "" && !strings.Contains(got, tc.wantSub) {
				t.Errorf("got %q, want substring %q", got, tc.wantSub)
			}
		})
	}

	// Valid empty-scope queries still return [] (including a >720h window with a
	// coarse resolution that fits within the point budget after capStart, w6/m869,
	// and boundary percentiles 0 and 1, w34-routine/547).
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"valid cpu_usage empty project", map[string]any{"project": prjEmpty, "metricTypes": []string{"cpu_usage"}}},
		{"valid http_latency Pro empty project", map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 0.95}},
		{"valid http_latency boundary quantiles 0 and 1", map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}, "quantiles": []float64{0, 1}}},
		{"valid cpu_usage empty environment", map[string]any{"environment": evmEmpty, "metricTypes": []string{"cpu_usage"}}},
		{"valid long window clamped within point budget", map[string]any{
			"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
			"startTime": "2020-01-01T00:00:00Z", "endTime": "2026-11-25T00:00:00Z", "resolution": 300,
		}},
		{"valid bandwidth_usage with 30s resolution uses endpoint step", map[string]any{
			"project": prjEmpty, "metricTypes": []string{"bandwidth_usage"}, "resolution": 30,
		}},
		// Render reads a bandwidth window's whole hours, so one shorter than a
		// minute is no refusal (w6/317).
		{"valid bandwidth_usage window shorter than 60s", map[string]any{
			"project": prjEmpty, "metricTypes": []string{"bandwidth_usage"},
			"startTime": "2026-11-25T11:59:30Z", "endTime": "2026-11-25T12:00:00Z",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			callEmpty(t, proCS, tc.args)
		})
	}

	// A resource the caller may not read answers its out-of-range quantiles,
	// which Render judges before the resource (w6/329).
	t.Run("foreign resource quantiles array answers the quantile refusal", func(t *testing.T) {
		got := callErr(t, proCS, map[string]any{
			"resourceId": "srv-foreign", "metricTypes": []string{"http_latency"},
			"quantiles": []float64{5.0},
		})
		if !strings.Contains(got, "invalid httpLatencyQuantile") {
			t.Errorf("foreign resource = %q, want the quantile refusal", got)
		}
	})

	// A quantile that is out of range is refused before a missing project,
	// and a window after it (w6/329).
	t.Run("missing project answers a bad quantile before the lookup", func(t *testing.T) {
		got := callErr(t, proCS, map[string]any{
			"project": "prj-missing", "metricTypes": []string{"http_latency"},
			"httpLatencyQuantile": 5.0,
		})
		if !strings.Contains(got, "invalid httpLatencyQuantile") {
			t.Errorf("missing project = %q, want the quantile refusal", got)
		}
		got = callErr(t, proCS, map[string]any{
			"project": "prj-missing", "metricTypes": []string{"http_latency"},
			"endTime": "2020-01-01T00:00:00Z",
		})
		if strings.Contains(got, "end time must be after start time") {
			t.Errorf("missing project leaked window validation: %q", got)
		}
	})

	// Hobby workspace (w37/m897 scope update): valid http_latency on an empty or
	// postgres-only scope returns [] (matching Render MCP's empty latency series),
	// while malformed arguments — including bad quantiles, inverted/future
	// windows, over-budget windows, and invalid path wildcards — still fail.
	t.Run("hobby workspace keeps valid empty http_latency empty and rejects malformed args", func(t *testing.T) {
		hobbyEmptyCS := newScopedMCP(t, "hobby", nil)
		callEmpty(t, hobbyEmptyCS, map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}})
		callEmpty(t, hobbyEmptyCS, map[string]any{"environment": evmEmpty, "metricTypes": []string{"http_latency"}})
		callEmpty(t, hobbyEmptyCS, map[string]any{"project": prjEmpty, "metricTypes": []string{"cpu_usage"}})
		callEmpty(t, hobbyEmptyCS, map[string]any{"project": prjEmpty, "metricTypes": []string{"cpu_usage", "http_latency"}, "httpPath": "/api/*"})

		for _, tc := range []struct {
			name    string
			args    map[string]any
			wantSub string
		}{
			{
				name:    "hobby empty project bad quantile",
				args:    map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 5.0},
				wantSub: "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0",
			},
			{
				name:    "hobby empty project bad quantiles array",
				args:    map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}, "quantiles": []float64{0.5, 5.0}},
				wantSub: "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0",
			},
			{
				name: "hobby empty project inverted window",
				args: map[string]any{
					"project": prjEmpty, "metricTypes": []string{"http_latency"},
					"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-01-01T00:00:00Z",
				},
				wantSub: "end time must be after start time",
			},
			{
				name: "hobby empty project future start with omitted end",
				args: map[string]any{
					"project": prjEmpty, "metricTypes": []string{"http_latency"},
					"startTime": "2099-01-01T00:00:00Z",
				},
				wantSub: "end time must be after start time",
			},
			{
				name: "hobby empty project over point budget",
				args: map[string]any{
					"project": prjEmpty, "metricTypes": []string{"http_latency"},
					"startTime": "2020-01-01T00:00:00Z", "endTime": "2026-11-25T00:00:00Z",
				},
				wantSub: "raise resolutionSeconds",
			},
			{
				name: "hobby empty project invalid path wildcards",
				args: map[string]any{
					"project": prjEmpty, "metricTypes": []string{"http_latency"},
					"httpPath": "/*/*/*/*/*/*/*/*/*",
				},
				wantSub: "wildcard",
			},
			{
				name: "hobby explicit resource future start on http_latency",
				args: map[string]any{
					"resourceId": "srv-own", "metricTypes": []string{"http_latency"},
					"startTime": "2099-01-01T00:00:00Z",
				},
				wantSub: "end time must be after start time",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := callErr(t, hobbyEmptyCS, tc.args)
				if !strings.Contains(got, tc.wantSub) {
					t.Errorf("got %q, want substring %q", got, tc.wantSub)
				}
			})
		}

		// Postgres-only project filtered to 0 resources for http_latency returns []
		// on Hobby when valid, and still rejects bad quantiles.
		hobbyPGOnlyCS := newScopedMCP(t, "hobby", []savedsearch.Resource{
			{ID: pgID, Name: pgID, Type: savedsearch.KindPostgres, Region: "oregon"},
		})
		callEmpty(t, hobbyPGOnlyCS, map[string]any{"project": prjEmpty, "metricTypes": []string{"http_latency"}})
		got := callErr(t, hobbyPGOnlyCS, map[string]any{
			"project": prjEmpty, "metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 5.0,
		})
		if got != "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0" {
			t.Errorf("hobby postgres-only bad quantile = %q", got)
		}
	})

	// Project whose resources are all filtered out by keep (e.g. static site queried
	// for cpu_usage) still validates time windows and quantiles.
	t.Run("filtered-to-empty project validates window and quantile", func(t *testing.T) {
		siteOnlyCS := newScopedMCP(t, "pro", []savedsearch.Resource{
			{ID: "srv-site1111111111111111", Name: "site", Type: appv1alpha1.TypeStaticSite},
		})
		got := callErr(t, siteOnlyCS, map[string]any{
			"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
			"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-01-01T00:00:00Z",
		})
		if !strings.Contains(got, "end time must be after start time") {
			t.Errorf("filtered-to-empty inverted window = %q", got)
		}
		got = callErr(t, siteOnlyCS, map[string]any{
			"project": prjEmpty, "metricTypes": []string{"cpu_usage"},
			"httpLatencyQuantile": 5.0,
		})
		if got != "invalid httpLatencyQuantile: 5.000000. Must be between 0.0 and 1.0" {
			t.Errorf("filtered-to-empty bad quantile = %q", got)
		}
	})
}

// TestGraphQLMetricsEmptyScopeQuantileValidation guards w34-routine/033:
// GraphQL metrics and projectMetrics must reject out-of-range (and oversized)
// quantile parameters on empty scopes and unreadable-only scopes while keeping
// authorization ahead of argument validation.
func TestGraphQLMetricsEmptyScopeQuantileValidation(t *testing.T) {
	const ws = "tea-gql-empty"
	fixedNow := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	newGQLService := func(allowedWS string, resources []savedsearch.Resource) *Service {
		web := sampleApp("web")
		web.Namespace = ws
		web.Labels = map[string]string{core.LabelTenant: ws, core.LabelAppID: "srv-web"}

		svc := newService(
			nil,
			func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
				return []MetricSeries{{Unit: unitSeconds, Points: []MetricPoint{{Value: 0.1}}}}, nil
			},
			web,
		)
		svc.Clock = func() time.Time { return fixedNow }
		svc.MaxQueryHours = 720
		svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject(allowedWS): true}}
		svc.Workspace = multiWorkspaceResolver{defaultTenant: allowedWS, members: map[string]bool{allowedWS: true}}
		svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "pro", nil })
		svc.Projects = fakeProjects{workspace: ws, resources: resources}
		return svc
	}

	svc := newGQLService(ws, nil)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	authedCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})

	for _, tc := range []struct {
		name    string
		query   string
		wantSub string
	}{
		{
			name:    "empty project HTTP_LATENCY quantile > 1",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty project HTTP_LATENCY quantile < 0",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: -0.1}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty environment HTTP_LATENCY quantile > 1",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "ENVIRONMENT", values: ["evm-empty"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty project HTTP_LATENCY mixed valid + invalid quantiles",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 5.0}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty project HTTP_LATENCY too many quantiles",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [` + gqlQuantiles(spreadQuantiles(maxAnswerPoints/60+1)) + `], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
			wantSub: "18334 quantiles over this window and step answer 1100040 points; the limit is 1100000",
		},
		{
			name:    "populated resource HTTP_LATENCY quantile > 1",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "RESOURCE", values: ["srv-web"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "populated resource HTTP_LATENCY mixed valid + invalid quantiles",
			query:   `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 0.5}, {quantile: 5.0}], filters: [{field: "RESOURCE", values: ["srv-web"]}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty project projectMetrics HTTP_LATENCY quantile > 1",
			query:   `{ projectMetrics(query: {project: "prj-empty", name: "HTTP_LATENCY", parameters: [{quantile: 5.0}]}) { series { unit } } }`,
			wantSub: "quantile must be between 0 and 1",
		},
		{
			name:    "empty project projectMetrics future start with omitted end",
			query:   `{ projectMetrics(query: {project: "prj-empty", name: "CPU", start: "2099-01-01T00:00:00Z"}) { series { unit } } }`,
			wantSub: "end time must be after start time",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := graphql.Do(graphql.Params{Schema: schema, Context: authedCtx, RequestString: tc.query})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.wantSub) {
				t.Errorf("%s: errors = %v, want substring %q", tc.name, res.Errors, tc.wantSub)
			}
		})
	}

	// Valid empty-project latency query on Pro still returns {series: []}.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       authedCtx,
		RequestString: `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 0.95}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("valid empty-project GraphQL metrics failed: %v", res.Errors)
	}
	metricsObj, ok := res.Data.(map[string]any)["metrics"].(map[string]any)
	if !ok {
		t.Fatalf("valid empty-project GraphQL metrics = %#v, want {series: []}", res.Data)
	}
	if list, ok := metricsObj["series"].([]any); !ok || len(list) != 0 {
		t.Errorf("valid empty-project GraphQL metrics.series = %#v, want []", metricsObj["series"])
	}

	// Project whose only listed resource is gone/unreadable still validates
	// quantiles after skipping it.
	t.Run("deleted-only project validates quantile", func(t *testing.T) {
		deletedOnly := newGQLService(ws, []savedsearch.Resource{
			{ID: "srv-deleted", Name: "deleted", Type: appv1alpha1.TypeWebService},
		})
		ds, err := gqlSchema(deletedOnly)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        ds,
			Context:       authedCtx,
			RequestString: `{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "quantile must be between 0 and 1") {
			t.Errorf("deleted-only project errors = %v, want quantile range bad request", res.Errors)
		}
	})

	// Unauthorized caller on a foreign project or resource still fails authz
	// before quantile validation (no 400 argument leak).
	t.Run("denied caller fails authz before quantile validation", func(t *testing.T) {
		deniedSvc := newGQLService("tea-nobody", nil)
		deniedSchema, err := gqlSchema(deniedSvc)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "PROJECT", values: ["prj-empty"]}]}) { series { unit } } }`,
			`{ metrics(query: {name: "HTTP_LATENCY", parameters: [{quantile: 5.0}], filters: [{field: "RESOURCE", values: ["srv-web"]}]}) { series { unit } } }`,
			`{ projectMetrics(query: {project: "prj-empty", name: "HTTP_LATENCY", parameters: [{quantile: 5.0}]}) { series { unit } } }`,
		} {
			res := graphql.Do(graphql.Params{Schema: deniedSchema, Context: authedCtx, RequestString: q})
			if len(res.Errors) == 0 || strings.Contains(res.Errors[0].Message, "quantile") {
				t.Errorf("denied %s: errors = %v, want authz refusal before quantile check", q, res.Errors)
			}
		}
	})
}

// TestMetricsWithQuantilesRejectsOutOfRangeQuantiles guards that
// MetricsWithQuantiles does not silently drop out-of-range Quantiles before
// checkQuantileRange runs, while still authorizing the resource first.
func TestMetricsWithQuantilesRejectsOutOfRangeQuantiles(t *testing.T) {
	ownApp := sampleApp("web")
	ownApp.Labels = map[string]string{core.LabelTenant: "tea-own", core.LabelAppID: "srv-own"}
	foreignApp := sampleApp("foreign")
	foreignApp.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-foreign"}

	reads := 0
	svc := newService(nil, func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		reads++
		return []MetricSeries{{Unit: unitSeconds, Points: []MetricPoint{{Value: 0.1}}}}, nil
	}, ownApp, foreignApp)
	svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject("tea-own"): true}}
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-own", members: map[string]bool{"tea-own": true}}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
	for _, qs := range [][]float64{{5.0}, {0.5, 0.9, 5.0}, {-0.1}, {math.NaN()}} {
		_, err := svc.MetricsWithQuantiles(ctx, MetricQuery{
			App: "srv-own", Metric: MetricHTTPLatency, Quantiles: qs,
		})
		var qe quantileRangeError
		if !errors.As(err, &qe) {
			t.Errorf("MetricsWithQuantiles(%v) = %v, want quantileRangeError", qs, err)
		}
	}
	if reads != 0 {
		t.Errorf("invalid Quantiles reached backend %d times, want 0", reads)
	}

	// Foreign app still fails authorization before quantile range validation.
	_, err := svc.MetricsWithQuantiles(ctx, MetricQuery{
		App: "srv-foreign", Metric: MetricHTTPLatency, Quantiles: []float64{5.0},
	})
	var qe quantileRangeError
	if err == nil || errors.As(err, &qe) {
		t.Errorf("foreign app MetricsWithQuantiles([5.0]) = %v, want authz refusal before quantile check", err)
	}
}

// TestMetricsWithQuantilesCountAuthorizesFirst guards the sibling bound of
// the range check above: the points the percentiles would answer are judged
// only past authorization, so a foreign app naming more than maxAnswerPoints
// of them reads the authz refusal, never the count 400, and no backend read
// is spent on either.
func TestMetricsWithQuantilesCountAuthorizesFirst(t *testing.T) {
	ownApp := sampleApp("web")
	ownApp.Labels = map[string]string{core.LabelTenant: "tea-own", core.LabelAppID: "srv-own"}
	foreignApp := sampleApp("foreign")
	foreignApp.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: "srv-foreign"}

	reads := 0
	svc := newService(nil, func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
		reads++
		return []MetricSeries{{Unit: unitSeconds, Points: []MetricPoint{{Value: 0.1}}}}, nil
	}, ownApp, foreignApp)
	svc.Authz = selectiveAuthChecker{allowed: map[string]bool{core.WorkspaceObject("tea-own"): true}}
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-own", members: map[string]bool{"tea-own": true}}

	quants := spreadQuantiles(maxAnswerPoints/60 + 1) // of the default hour's 60 points each
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})

	_, err := svc.MetricsWithQuantiles(ctx, MetricQuery{
		App: "srv-foreign", Metric: MetricHTTPLatency, Quantiles: quants,
	})
	if err == nil || errors.Is(err, core.ErrBadRequest) {
		t.Errorf("foreign app MetricsWithQuantiles(%d quantiles) = %v, want authz refusal before count check", len(quants), err)
	}
	if reads != 0 {
		t.Errorf("unauthorized count-refused read reached backend %d times, want 0", reads)
	}

	_, err = svc.MetricsWithQuantiles(ctx, MetricQuery{
		App: "srv-own", Metric: MetricHTTPLatency, Quantiles: quants,
	})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "18334 quantiles over this window and step answer 1100040 points; the limit is 1100000") {
		t.Errorf("own app MetricsWithQuantiles(%d quantiles) = %v, want count ErrBadRequest", len(quants), err)
	}
	if reads != 0 {
		t.Errorf("count-refused read reached backend %d times, want 0", reads)
	}
}
