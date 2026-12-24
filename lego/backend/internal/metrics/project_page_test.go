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
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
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

// w2/m852: GraphQL `metrics` answers the queries Render's project Service
// Metrics page sends, as docs/render-artifacts/project-observability.md §
// Queries records them.

// renderMetricsDocument is the page's GraphQL document, verbatim.
const renderMetricsDocument = `
  query metrics($query: MetricsQueryInput!) {
    metrics(query: $query) {
      series {
        unit
        labels {
          field
          value
        }
        parameters {
          quantile
        }
        values {
          time
          value
        }
      }
    }
  }
`

// The page fixture's resources, by name.
var pageIDs = map[string]string{
	"web":  "srv-c185th5c2rvvnhbfilt0",
	"cron": "srv-c185th5c2rvvnhbfilug",
	"site": "srv-c185th5c2rvvnhbfilv0",
	"api":  "srv-c185th5c2rvvnhbfilvg",
	"pg":   "dpg-c185th5c2rvvnhbfiltg",
	"kv":   "red-c185th5c2rvvnhbfiltg",
}

const pageOtherEnv = "evm-c185th5c2rvvnhbfilv0"

// pageNames rewrites a comma list of the fixture's names, each with "/i" for
// one of its instances, as keys answers them: ids, sorted.
func pageNames(names string) string {
	if names == "" {
		return ""
	}
	parts := strings.Split(names, ",")
	for i, n := range parts {
		name, inst, _ := strings.Cut(n, "/")
		parts[i] = pageIDs[name]
		if inst != "" {
			parts[i] += "/" + inst
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// pageFixture is a project of a web service with a disk and two instances, a
// cron job, a static site, a Postgres and a Starter Key Value, in one environment,
// plus a private service (api) in another; each source answers a fixed value
// per instance.
func pageFixture(t *testing.T) *Service {
	t.Helper()
	app := func(name, typ string) *appv1alpha1.App {
		a := sampleApp(name)
		a.Spec.Type = typ
		a.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelAppID: pageIDs[name]}
		return a
	}
	web := app("web", appv1alpha1.TypeWebService)
	web.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	pg := sampleDatabase(pageIDs["pg"], false)
	pg.Labels = map[string]string{core.LabelTenant: "tea-a"}
	kv := sampleKeyValue(pageIDs["kv"])
	kv.Labels = map[string]string{core.LabelTenant: "tea-a"}
	kv.Spec.Plan = "starter" // a Free Key Value is in memory, with no disk (w5/m855)
	svc := newService(nil, nil, web, app("cron", appv1alpha1.TypeCronJob), app("site", appv1alpha1.TypeStaticSite),
		app("api", appv1alpha1.TypePrivateService), pg, kv)

	ts := func(i int) string { return fixedClock().Add(time.Duration(i-2) * time.Minute).Format(time.RFC3339) }
	points := func(v float64) []MetricPoint {
		return []MetricPoint{{Timestamp: ts(0), Value: v}, {Timestamp: ts(1), Value: 2 * v}}
	}
	svc.ResourceMetricsRange = func(_ context.Context, req ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		var out []MetricSeries
		for i := range map[string]int{"web": 2, "cron": 1, "api": 1}[req.App] {
			out = append(out, MetricSeries{Labels: map[string]string{"instance": fmt.Sprintf("%s-%d", req.App, i)}, Points: points(float64(i + 1))})
		}
		return out, nil
	}
	svc.RequestMetrics = func(_ context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		if req.GroupBy == groupByStatus {
			return []MetricSeries{
				{Labels: map[string]string{"code": "200"}, Points: points(3)},
				{Labels: map[string]string{"code": "500"}, Points: points(1)},
			}, nil
		}
		return []MetricSeries{{Points: points(4)}}, nil
	}
	svc.DiskUsage = func(_ context.Context, req DiskUsageRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: unitBytes, Points: points(1 << 20)}}, nil
	}
	svc.DBConnections = func(_ context.Context, req DBConnectionsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Cluster + "-1"}, Unit: unitCount, Points: points(12)}}, nil
	}
	svc.KeyValueStats = func(_ context.Context, req KeyValueStatsRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-0"}, Points: points(7)}}, nil
	}
	svc.DatastoreResource = func(_ context.Context, req DatastoreResourceRequest) ([]MetricSeries, error) {
		return []MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: resourceUnit(req.Metric), Points: points(0.25)}}, nil
	}
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "pro", nil })
	svc.Projects = fakeProjects{workspace: "tea-a", resources: []savedsearch.Resource{
		{ID: pageIDs["web"], Name: "web", Type: appv1alpha1.TypeWebService, EnvironmentID: projectEnv},
		{ID: pageIDs["cron"], Name: "cron", Type: appv1alpha1.TypeCronJob, EnvironmentID: projectEnv},
		{ID: pageIDs["site"], Name: "site", Type: appv1alpha1.TypeStaticSite, EnvironmentID: projectEnv},
		{ID: pageIDs["api"], Name: "api", Type: appv1alpha1.TypePrivateService, EnvironmentID: pageOtherEnv},
		{ID: pageIDs["pg"], Name: "pg", Type: savedsearch.KindPostgres, EnvironmentID: projectEnv},
		{ID: pageIDs["kv"], Name: "kv", Type: savedsearch.KindKeyValue, EnvironmentID: projectEnv},
	}}
	return svc
}

// pageSeries is a series as the page reads it.
type pageSeries struct {
	Labels     []renderMetricLabel `json:"labels"`
	Parameters struct {
		Quantile *float64 `json:"quantile"`
	} `json:"parameters"`
	Values []struct {
		Time  string  `json:"time"`
		Value float64 `json:"value"`
	} `json:"values"`
}

func (s pageSeries) label(field string) string { return labelValue(s.Labels, field) }

// sendPageQuery sends Render's document with variables as JSON text, the way
// the page's client does, and answers the series or the first error.
func sendPageQuery(t *testing.T, svc *Service, variables string) ([]pageSeries, string) {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	var vars map[string]any
	if err := json.Unmarshal([]byte(variables), &vars); err != nil {
		t.Fatalf("variables %s: %v", variables, err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: renderMetricsDocument, VariableValues: vars, OperationName: "metrics"})
	if len(res.Errors) > 0 {
		return nil, res.Errors[0].Message
	}
	var data struct {
		Metrics struct{ Series []pageSeries }
	}
	if err := json.Unmarshal([]byte(mustJSON(res.Data)), &data); err != nil {
		t.Fatalf("decode %+v: %v", res.Data, err)
	}
	return data.Metrics.Series, ""
}

// pageVariables builds one chart's variables as the page's Z hook does:
// PROJECT, REGION, then RESOURCE_TYPE with the section's types, and the view's
// document beside them.
func pageVariables(types []string, input string) string {
	typed, _ := json.Marshal(types)
	window := `"start": "` + fixedClock().Add(-12*time.Hour).Format(time.RFC3339) + `", "end": "` + fixedClock().Format(time.RFC3339) + `"`
	return `{"query": {` + input + `, ` + window + `,
		"filters": [{"field": "PROJECT", "values": ["prj-x"]}, {"field": "REGION", "values": ["oregon"]}, {"field": "RESOURCE_TYPE", "values": ` + string(typed) + `}],
		"filterDocument": {"version": 1, "timeRange": {"relative": "12h"}, "filters": [], "display": {"aggregationMethod": "NONE", "requestGroupBy": "RESOURCE"}}}}`
}

// keys is each series' RESOURCE, "/i" for a series of one of its instances
// (an INSTANCE label of that resource's), or its STATUS_CODE, sorted: what the
// page keys its lines by.
func keys(series []pageSeries) string {
	out := make([]string, 0, len(series))
	for _, s := range series {
		key := s.label(filterFieldResource)
		if inst := s.label(filterFieldInstance); inst != "" {
			if !strings.HasPrefix(inst, key+"-") {
				key += "/" + inst + "(not this resource's)"
			} else {
				key += "/i"
			}
		}
		if code := s.label(filterFieldStatusCode); code != "" {
			key = strings.TrimPrefix(key+"/"+code, "/")
		}
		out = append(out, key)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// Every chart the page draws, sent as the page sends it, answers its series
// labelled as the page reads them: per instance under Aggregation None, per
// resource under Min, Average and Max, requests per resource or per status
// code across the network section, and each section only its own kinds.
func TestRenderProjectMetricsPageQueries(t *testing.T) {
	svc := pageFixture(t)
	application := []string{"server", "cron_job"}
	network := []string{"server"}
	postgres := []string{"postgres"}
	redis := []string{"redis"}
	for _, tc := range []struct {
		chart string
		types []string
		input string
		want  string
	}{
		{"Memory, None", application, `"name": "MEMORY", "resolution": 30, "aggregationMethod": "NONE"`,
			pageNames("web/i,web/i,cron/i,api/i")},
		{"CPU, Average", application, `"name": "CPU", "resolution": 30, "aggregationMethod": "AVG", "aggregateBy": ["RESOURCE"]`, pageNames("web,cron,api")},
		{"Disk Usage, Max", application, `"name": "DISK_USAGE", "resolution": 30, "aggregationMethod": "MAX", "aggregateBy": ["RESOURCE"]`, pageNames("web")},
		{"Disk Usage, None", application, `"name": "DISK_USAGE", "resolution": 30, "aggregationMethod": "NONE"`, pageNames("web/i")},
		{"Total Requests by resource", network, `"name": "HTTP_REQUESTS", "resolution": 240, "aggregationMethod": "SUM", "aggregateBy": ["RESOURCE"]`, pageNames("site,web")},
		{"Total Requests by status code", network, `"name": "HTTP_REQUESTS", "resolution": 240, "aggregationMethod": "SUM", "aggregateBy": ["STATUS_CODE"]`, "200,500"},
		{"Response Times", network, `"name": "HTTP_LATENCY", "resolution": 240, "aggregationMethod": "QUANTILE", "parameters": [{"quantile": 0.9}], "aggregateBy": ["RESOURCE"]`, pageNames("site,web")},
		{"Outbound Bandwidth", network, `"resolution": 30, "name": "BANDWIDTH", "aggregationMethod": "NONE"`, pageNames("web,site,api")},
		{"Postgres Active Connections", postgres, `"resolution": 30, "aggregationMethod": "NONE", "name": "ACTIVE_CONNECTIONS"`, pageNames("pg/i")},
		{"Postgres Memory", postgres, `"resolution": 30, "aggregationMethod": "NONE", "name": "MEMORY"`, pageNames("pg/i")},
		{"Postgres CPU", postgres, `"resolution": 30, "aggregationMethod": "NONE", "name": "CPU"`, pageNames("pg/i")},
		{"Postgres Disk Usage", postgres, `"resolution": 30, "aggregationMethod": "NONE", "name": "DISK_USAGE"`, pageNames("pg/i")},
		{"Key Value Active Connections", redis, `"resolution": 30, "aggregationMethod": "NONE", "name": "ACTIVE_CONNECTIONS"`, pageNames("kv/i")},
		{"Key Value Memory", redis, `"resolution": 30, "aggregationMethod": "NONE", "name": "MEMORY"`, pageNames("kv/i")},
		{"Key Value CPU", redis, `"resolution": 30, "aggregationMethod": "NONE", "name": "CPU"`, pageNames("kv/i")},
	} {
		t.Run(tc.chart, func(t *testing.T) {
			series, errMsg := sendPageQuery(t, svc, pageVariables(tc.types, tc.input))
			if errMsg != "" {
				t.Fatalf("%s: %s", tc.chart, errMsg)
			}
			if got := keys(series); got != tc.want {
				t.Errorf("%s series = %s, want %s", tc.chart, got, tc.want)
			}
			for _, s := range series {
				if len(s.Values) == 0 {
					t.Errorf("%s: a series without values: %+v", tc.chart, s)
				}
			}
		})
	}

	// Response Times are read at the page's p90, each series saying so.
	series, _ := sendPageQuery(t, svc, pageVariables(network, `"name": "HTTP_LATENCY", "aggregationMethod": "QUANTILE", "parameters": [{"quantile": 0.9}], "aggregateBy": ["RESOURCE"]`))
	for _, s := range series {
		if s.Parameters.Quantile == nil || *s.Parameters.Quantile != 0.9 {
			t.Errorf("response time series quantile = %v, want 0.9", s.Parameters.Quantile)
		}
	}
	// A status code is added up across the section's web service and
	// static site: 3 and 1 requests each at the first point.
	series, _ = sendPageQuery(t, svc, pageVariables(network, `"name": "HTTP_REQUESTS", "aggregationMethod": "SUM", "aggregateBy": ["STATUS_CODE"]`))
	if len(series) != 2 || series[0].Values[0].Value != 6 || series[1].Values[0].Value != 2 || len(series[0].Labels) != 1 {
		t.Errorf("requests by status code = %+v, want 200 and 500 summed across two resources, labelled by code alone", series)
	}
	// Average reduces web's two instances (1 and 2 cores) to 1.5.
	series, _ = sendPageQuery(t, svc, pageVariables(application, `"name": "CPU", "aggregationMethod": "AVG", "aggregateBy": ["RESOURCE"]`))
	for _, s := range series {
		if s.label(filterFieldResource) == pageIDs["web"] && s.Values[0].Value != 1.5 {
			t.Errorf("web's average CPU = %v, want 1.5", s.Values[0].Value)
		}
	}
	// SUM adds them up.
	series, _ = sendPageQuery(t, svc, pageVariables(application, `"name": "CPU", "aggregationMethod": "SUM", "aggregateBy": ["RESOURCE"]`))
	for _, s := range series {
		if s.label(filterFieldResource) == pageIDs["web"] && s.Values[0].Value != 3 {
			t.Errorf("web's summed CPU = %v, want 3", s.Values[0].Value)
		}
	}
}

// A RESOURCE_TYPE filter narrows a PROJECT read in Render's spelling and in
// bex's; the same filterDocument scopes metrics and projectMetrics to the same
// resources; an unknown type, a contradiction between the two, and either one
// without a PROJECT or ENVIRONMENT are refused by name.
func TestMetricsResourceTypeAndFilterDocumentScope(t *testing.T) {
	svc := pageFixture(t)
	cpu := func(filters, extra string) ([]pageSeries, string) {
		return sendPageQuery(t, svc, `{"query": {"name": "CPU", "aggregationMethod": "AVG", "aggregateBy": ["RESOURCE"], "filters": [`+filters+`]`+extra+`}}`)
	}
	project := `{"field": "PROJECT", "values": ["prj-x"]}`
	for _, spelling := range []string{"postgres", "POSTGRES"} {
		series, errMsg := cpu(project+`, {"field": "RESOURCE_TYPE", "values": ["`+spelling+`"]}`, "")
		if errMsg != "" || keys(series) != pageIDs["pg"] {
			t.Errorf("RESOURCE_TYPE %s: %s %s, want the Postgres alone", spelling, keys(series), errMsg)
		}
	}
	// Services include a static site, which charts no CPU, and a private
	// service in the other environment.
	if series, errMsg := cpu(project+`, {"field": "RESOURCE_TYPE", "values": ["server"]}`, ""); errMsg != "" || keys(series) != pageNames("api,web") {
		t.Errorf("RESOURCE_TYPE server: %s %s, want web and api", keys(series), errMsg)
	}

	// The same document scopes both reads alike.
	for _, doc := range []string{
		`{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["server", "postgres"]}]}`,
		`{"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS_NOT", "values": ["SERVICE"]}]}`,
		`{"version": 1, "filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["` + projectEnv + `"]}, {"field": "RESOURCE", "operator": "IS_NOT", "values": ["` + pageIDs["pg"] + `"]}]}`,
	} {
		series, errMsg := cpu(project, `, "filterDocument": `+doc)
		if errMsg != "" {
			t.Fatalf("metrics with %s: %s", doc, errMsg)
		}
		var raw any
		_ = json.Unmarshal([]byte(doc), &raw)
		view, err := svc.projectMetrics(context.Background(), ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, FilterDocument: raw}, nil)
		if err != nil {
			t.Fatalf("projectMetrics with %s: %v", doc, err)
		}
		var charted []string
		for _, r := range view.Resources {
			if r.Status == ProjectResourceCharted {
				charted = append(charted, r.ID)
			}
		}
		slices.Sort(charted)
		if got := keys(series); got == "" || got != strings.Join(charted, ",") {
			t.Errorf("%s: metrics charts %s, projectMetrics %v", doc, got, charted)
		}
	}

	for _, tc := range []struct {
		name, filters, extra, want string
	}{
		{"unknown type", project + `, {"field": "RESOURCE_TYPE", "values": ["worker"]}`, "", "filters.RESOURCE_TYPE values must be one of server|cron_job|postgres|redis"},
		{"type without a project", `{"field": "RESOURCE", "values": ["` + pageIDs["web"] + `"]}, {"field": "RESOURCE_TYPE", "values": ["server"]}`, "", "narrow a PROJECT or ENVIRONMENT read"},
		{"document without a project", `{"field": "RESOURCE", "values": ["` + pageIDs["web"] + `"]}`, `, "filterDocument": {"version": 1, "filters": []}`, "narrow a PROJECT or ENVIRONMENT read"},
		{"another environment", project + `, {"field": "ENVIRONMENT", "values": ["` + projectEnv + `"]}`,
			`, "filterDocument": {"version": 1, "filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["` + pageOtherEnv + `"]}]}`, "name different environments"},
		{"no type in common", project + `, {"field": "RESOURCE_TYPE", "values": ["server"]}`,
			`, "filterDocument": {"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["redis"]}]}`, "keep no resource type in common"},
		{"every type excluded", project + `, {"field": "RESOURCE_TYPE", "values": ["postgres"]}`,
			`, "filterDocument": {"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS_NOT", "values": ["POSTGRES"]}]}`, "keep no resource type in common"},
		{"a log field in the document", project, `, "filterDocument": {"version": 1, "filters": [{"field": "LEVEL", "operator": "IS", "values": ["error"]}]}`, `"LEVEL" is not a field of a METRICS view`},
		{"a named resource the document leaves out", project + `, {"field": "RESOURCE", "values": ["` + pageIDs["pg"] + `"]}`,
			`, "filterDocument": {"version": 1, "filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["server"]}]}`, "does not belong to the requested scope"},
	} {
		if _, errMsg := cpu(tc.filters, tc.extra); !strings.Contains(errMsg, "bad request") || !strings.Contains(errMsg, tc.want) {
			t.Errorf("%s: error %q, want a bad request naming %q", tc.name, errMsg, tc.want)
		}
	}
}

// ACTIVE_CONNECTIONS answers for Postgres and Key Value only, and DISK_USAGE
// for every resource with a disk, as REST's routes of the same names read
// them; a named resource of another kind is refused, and one the caller
// cannot read is left out of a project read.
func TestActiveConnectionsAndDiskUsageByKind(t *testing.T) {
	svc := pageFixture(t)
	read := func(name, filters string) ([]pageSeries, string) {
		return sendPageQuery(t, svc, `{"query": {"name": "`+name+`", "aggregationMethod": "MAX", "aggregateBy": ["RESOURCE"], "filters": [`+filters+`]}}`)
	}
	project := `{"field": "PROJECT", "values": ["prj-x"]}`
	if series, errMsg := read("ACTIVE_CONNECTIONS", project); errMsg != "" || keys(series) != pageNames("pg,kv") {
		t.Errorf("project ACTIVE_CONNECTIONS = %s %s, want the Postgres and the Key Value", keys(series), errMsg)
	}
	// The cron job has no disk and the static site no volume: neither has a
	// Disk Usage series, empty or not.
	if series, errMsg := read("DISK_USAGE", project); errMsg != "" || keys(series) != pageNames("pg,kv,web") {
		t.Errorf("project DISK_USAGE = %s %s, want web, the Postgres and the Key Value", keys(series), errMsg)
	}
	// A service has no connections, as Render's REST answers it [] (w6/342).
	if series, errMsg := read("ACTIVE_CONNECTIONS", `{"field": "RESOURCE", "values": ["`+pageIDs["web"]+`"]}`); errMsg != "" || len(series) != 0 {
		t.Errorf("ACTIVE_CONNECTIONS of a service = %+v %q, want no series", series, errMsg)
	}
	if series, errMsg := read("DISK_USAGE", `{"field": "RESOURCE", "values": ["`+pageIDs["cron"]+`"]}`); errMsg != "" || len(series) != 0 {
		t.Errorf("DISK_USAGE of a service without a disk = %+v %q, want no series", series, errMsg)
	}
	if _, errMsg := sendPageQuery(t, svc, `{"query": {"name": "DISK_USAGE", "percentage": true, "filters": [{"field": "RESOURCE", "values": ["`+pageIDs["pg"]+`"]}]}}`); !strings.Contains(errMsg, "percentage applies only to cpu and memory") {
		t.Errorf("DISK_USAGE percentage: %q, want refused", errMsg)
	}

	// A Postgres the caller cannot read is absent, as it is from CPU.
	svc.Projects = fakeProjects{workspace: "tea-a", resources: append(slices.Clone(svc.Projects.(fakeProjects).resources),
		savedsearch.Resource{ID: "dpg-c185th5c2rvvnhbfil00", Name: "gone", Type: savedsearch.KindPostgres, EnvironmentID: projectEnv})}
	for _, name := range []string{"ACTIVE_CONNECTIONS", "DISK_USAGE", "CPU"} {
		series, errMsg := read(name, project)
		if errMsg != "" || strings.Contains(keys(series), "dpg-c185th5c2rvvnhbfil00") {
			t.Errorf("%s with an unreadable Postgres = %s %s, want it left out", name, keys(series), errMsg)
		}
	}
}

// GraphQL's aggregationMethod is Render's dashboard's: NONE keeps every
// instance, MIN, AVG, MAX and SUM reduce a resource's instances, QUANTILE is
// latency's; anything else, QUANTILE on another metric, and a method
// aggregateAllMethod contradicts are refused by name.
func TestGraphQLAggregationMethodIsRendersDashboards(t *testing.T) {
	svc := pageFixture(t)
	web := `{"field": "RESOURCE", "values": ["` + pageIDs["web"] + `"]}`
	ask := func(input string) ([]pageSeries, string) {
		return sendPageQuery(t, svc, `{"query": {"filters": [`+web+`], `+input+`}}`)
	}
	for method, want := range map[string]float64{"MIN": 1, "AVG": 1.5, "MAX": 2, "SUM": 3} {
		series, errMsg := ask(`"name": "MEMORY", "aggregationMethod": "` + method + `"`)
		if errMsg != "" || len(series) != 1 || series[0].Values[0].Value != want || series[0].label("aggregate") != method {
			t.Errorf("MEMORY %s = %+v %q, want one series at %v", method, series, errMsg, want)
		}
	}
	for _, method := range []string{"NONE", ""} {
		series, errMsg := ask(`"name": "MEMORY", "aggregationMethod": "` + method + `"`)
		if errMsg != "" || len(series) != 2 || series[0].label(filterFieldInstance) == "" {
			t.Errorf("MEMORY %q = %+v %q, want a series per instance", method, series, errMsg)
		}
	}
	if series, errMsg := ask(`"name": "HTTP_LATENCY", "aggregationMethod": "QUANTILE", "parameters": [{"quantile": 0.5}]`); errMsg != "" || len(series) != 1 {
		t.Errorf("HTTP_LATENCY QUANTILE = %+v %q", series, errMsg)
	}
	for input, want := range map[string]string{
		`"name": "CPU", "aggregationMethod": "QUANTILE"`:                                "aggregationMethod QUANTILE applies only to HTTP_LATENCY",
		`"name": "CPU", "aggregationMethod": "P99"`:                                     "aggregationMethod must be one of NONE|MIN|AVG|MAX|SUM|QUANTILE",
		`"name": "CPU", "aggregationMethod": "MIN", "aggregateAllMethod": "MAX"`:        "aggregationMethod MIN and aggregateAllMethod MAX disagree",
		`"name": "CPU_LIMIT", "aggregationMethod": "NONE", "aggregateAllMethod": "MAX"`: "",
	} {
		if _, errMsg := ask(input); want == "" && errMsg != "" || want != "" && !strings.Contains(errMsg, want) {
			t.Errorf("%s: %q, want %q", input, errMsg, want)
		}
	}
}

// metrics answers Render's MetricsResult: an empty read is an empty series
// list, never null, and the shape every Render metrics query selects.
func TestMetricsAnswersRendersMetricsResult(t *testing.T) {
	svc := pageFixture(t)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {name: "ACTIVE_CONNECTIONS", filters: [{field: "PROJECT", values: ["prj-x"]}, {field: "RESOURCE_TYPE", values: ["server"]}]}) { __typename series { unit } } }`})
	if len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	if got := mustJSON(res.Data); got != `{"metrics":{"__typename":"MetricsResult","series":[]}}` {
		t.Errorf("an empty read = %s, want an empty MetricsResult", got)
	}
}

// The bandwidth chart the page asks at a 30-second step reads each service at
// bex's minimum bucket instead of failing.
func TestPageBandwidthReadsAtTheMinimumStep(t *testing.T) {
	svc := pageFixture(t)
	var steps []time.Duration
	requests := svc.RequestMetrics
	svc.RequestMetrics = func(ctx context.Context, req RequestMetricsRequest) ([]MetricSeries, error) {
		steps = append(steps, req.Resolution)
		return requests(ctx, req)
	}
	if _, errMsg := sendPageQuery(t, svc, pageVariables([]string{"server"}, `"resolution": 30, "name": "BANDWIDTH", "aggregationMethod": "NONE"`)); errMsg != "" {
		t.Fatal(errMsg)
	}
	if len(steps) != 3 || slices.ContainsFunc(steps, func(d time.Duration) bool { return d != minBandwidthStep }) {
		t.Errorf("bandwidth steps = %v, want the three services read at %v", steps, minBandwidthStep)
	}
}

// sumByLabel adds a group's series up per value, labelled by the value alone,
// in the values' order; a series without the label is its own group.
func TestSumByLabel(t *testing.T) {
	point := func(ts string, v float64) []MetricPoint { return []MetricPoint{{Timestamp: ts, Value: v}} }
	got := sumByLabel("code", []QuantileSeries{
		{MetricSeries: MetricSeries{Labels: map[string]string{"code": "500", LabelResource: "a"}, Points: point("t1", 1)}},
		{MetricSeries: MetricSeries{Labels: map[string]string{"code": "200", LabelResource: "a"}, Points: point("t1", 2)}},
		{MetricSeries: MetricSeries{Labels: map[string]string{"code": "200", LabelResource: "b"}, Points: append(point("t1", 3), point("t2", 4)...)}},
	})
	if len(got) != 2 || !maps.Equal(got[0].Labels, map[string]string{"code": "200"}) || got[0].Points[0].Value != 5 || got[0].Points[1].Value != 4 || got[1].Points[0].Value != 1 {
		t.Errorf("sumByLabel = %+v", got)
	}
}

// A project's active connections and disk usage cover the same resources on
// GraphQL, REST and MCP: the Postgres and the Key Value for connections on all
// three, and every resource with a disk on GraphQL and REST (Render's MCP has
// no disk type).
func TestProjectConnectionsAndDiskAgreeAcrossSurfaces(t *testing.T) {
	svc := pageFixture(t)
	resources := func(series []renderMetricSeries) string {
		var out []string
		for _, s := range series {
			out = append(out, s.label(LabelResource))
		}
		slices.Sort(out)
		return strings.Join(slices.Compact(out), ",")
	}
	for name, path := range map[string]string{"ACTIVE_CONNECTIONS": "active-connections", "DISK_USAGE": "disk-usage"} {
		series, errMsg := sendPageQuery(t, svc, `{"query": {"name": "`+name+`", "filters": [{"field": "PROJECT", "values": ["prj-x"]}]}}`)
		if errMsg != "" {
			t.Fatal(errMsg)
		}
		var gql []string
		for _, s := range series {
			gql = append(gql, s.label(filterFieldResource))
		}
		slices.Sort(gql)
		rec := serveREST(svc, "/v1/metrics/"+path+"?project=prj-x")
		if rec.Code != http.StatusOK {
			t.Fatalf("REST %s = %d %s", path, rec.Code, rec.Body)
		}
		if got, want := resources(seriesFrom(t, rec.Body.Bytes())), strings.Join(slices.Compact(gql), ","); got != want {
			t.Errorf("%s: REST reads %s, GraphQL %s", name, got, want)
		}
	}

	res, err := mcpSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"project": "prj-x", "metricTypes": []string{"active_connections"},
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP: %v %s", err, mustJSON(res.Content))
	}
	var answers []renderMetricsResponse
	rendertest.DecodeMCPText(t, res, &answers)
	var mcpRead []string
	for _, a := range answers {
		if len(a.series()) > 0 {
			mcpRead = append(mcpRead, a.ResourceID)
		}
	}
	slices.Sort(mcpRead)
	if got := strings.Join(mcpRead, ","); got != pageNames("pg,kv") {
		t.Errorf("MCP active_connections reads %s, want the Postgres and the Key Value", got)
	}
}
