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
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// requestLine is one request a fake request log holds.
type requestLine struct {
	host, code, path string
	seconds          float64
}

// filterKeeps reports whether a request filter keeps value: one of its values,
// or a `*` ending one, or none named.
func filterKeeps(filter []string, value string) bool {
	return len(filter) == 0 || slices.ContainsFunc(filter, func(f string) bool {
		prefix, wildcard := strings.CutSuffix(f, "*")
		return f == value || wildcard && strings.HasPrefix(value, prefix)
	})
}

// requestLogOf answers request reads over each service's lines, by App name,
// all at one step, as production's source labels them: counts, the median, or
// the lines per latency bucket.
func requestLogOf(at time.Time, lines map[string][]requestLine) metrics.RequestMetricsSource {
	return func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		type group struct{ code, host, bucket string }
		groups := map[group][]float64{}
		for _, l := range lines[req.App] {
			if !filterKeeps(req.StatusCodes, l.code) || !filterKeeps(req.Hosts, l.host) || !filterKeeps(req.Paths, l.path) {
				continue
			}
			var g group
			if strings.Contains(req.GroupBy, "status") {
				g.code = l.code
			}
			if strings.Contains(req.GroupBy, "host") {
				g.host = l.host
			}
			if req.LatencyBuckets {
				g.bucket = fmt.Sprint(l.seconds) // a bucket's bound: 1, 2 or 4 s
			}
			groups[g] = append(groups[g], l.seconds)
		}
		var out []metrics.MetricSeries
		for g, seconds := range groups {
			labels := map[string]string{}
			for name, v := range map[string]string{"code": g.code, "host": g.host, "bucket": g.bucket} {
				if v != "" {
					labels[name] = v
				}
			}
			value := float64(len(seconds))
			if req.Metric == metrics.MetricHTTPLatency && !req.LatencyBuckets {
				slices.Sort(seconds)
				value = seconds[(len(seconds)-1)/2]
			}
			out = append(out, metrics.MetricSeries{Labels: labels, Points: []metrics.MetricPoint{{Timestamp: at.Format(time.RFC3339), Value: value}}})
		}
		return out, nil
	}
}

// filterValuesOf lists the hosts and status codes of each service's lines, by
// App name, that a filter read keeps.
func filterValuesOf(lines map[string][]requestLine) metrics.HTTPFilterValuesSource {
	return func(_ context.Context, req metrics.HTTPFilterValuesRequest) (got metrics.HTTPFilterValues, _ error) {
		for _, l := range lines[req.App] {
			if (len(req.Hosts) == 0 || slices.Contains(req.Hosts, l.host)) && (len(req.StatusCodes) == 0 || slices.Contains(req.StatusCodes, l.code)) {
				got.Hosts, got.StatusCodes = append(got.Hosts, l.host), append(got.StatusCodes, l.code)
			}
		}
		return got, nil
	}
}

// w6/480: what Render's http-requests and http-latency answered with and
// without aggregateBy, read live 2026-12-28 with the reference account's
// Render CLI login, read-only: with none, a series for each host and status
// code, labelled with both and the resource; a breakdown, what it names alone,
// two services' lines together. A path filter leaves the host alone, and
// http-latency in milliseconds. A blank host names a host no request has, or
// beside a path none at all, and a blank path every path (read live
// 2026-12-30, w6/503, w6/528). A Hobby workspace's requests name no host or
// path (read live 2026-12-30, w6/502): a breakdown by host is by its other
// value alone, no filter keeps one but a blank host, and http-latency is
// refused.
//
// Beside a path Render answers no request to a statusCode or host that some
// have. bex answers those that match both (ADR018 § Metrics).
func TestRenderMetricsRequestSeriesAreLabelledAsRendersLiveRead(t *testing.T) {
	const web, other = "srv-aaaaaaaaaaaaaaaaaaaa", "srv-bbbbbbbbbbbbbbbbbbbb"
	now := currentHour()
	webApp, otherApp := tenantWebApp("tea-a", web, "web"), tenantWebApp("tea-a", other, "other")
	lines := map[string][]requestLine{
		webApp.Name: {
			{"web.example.com", "200", "/", 1}, {"web.example.com", "200", "/", 1}, {"web.example.com", "200", "/api/users", 1},
			{"web.example.com", "503", "/api/users", 4}, {"www.example.com", "200", "/", 1}, {"www.example.com", "301", "/old", 1},
		},
		otherApp.Name: {{"other.example.com", "200", "/", 4}, {"other.example.com", "200", "/", 4}, {"other.example.com", "200", "/", 4}, {"other.example.com", "200", "/", 4}, {"other.example.com", "200", "/", 4}},
	}
	requestLog := requestLogOf(now.Add(-10*time.Minute), lines)
	counter := func(ctx context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		if strings.Contains(req.GroupBy, "host") {
			t.Errorf("Traefik's counter was asked for GroupBy %q, and it has no host", req.GroupBy)
		}
		return requestLog(ctx, req)
	}
	server := func(plan string, log metrics.RequestMetricsSource) (http.Handler, *Server) {
		return serverWith(t, &core.Base{
			Client: fakeClient(webApp.DeepCopy(), otherApp.DeepCopy()), Namespace: "default", Workspace: coretest.Workspaces{"tea-a"},
			Clock: func() time.Time { return now },
			Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
		}, Deps{APIKeys: newFakeKeyStore(), RequestMetrics: counter, RequestLogMetrics: log})
	}
	type renderSeries []struct {
		Labels []struct{ Field, Value string }
		Unit   string
		Values []struct{ Value float64 }
	}
	// render is each series as "field=value … = its one value", with ms after
	// one in milliseconds, sorted.
	render := func(series renderSeries) string {
		var out []string
		for _, s := range series {
			var labels []string
			for _, l := range s.Labels {
				labels = append(labels, l.Field+"="+l.Value)
			}
			slices.Sort(labels)
			value := fmt.Sprintf("%.4g", s.Values[0].Value)
			if s.Unit == "milliseconds" {
				value += "ms"
			}
			out = append(out, strings.Join(labels, " ")+" = "+value)
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	}
	pro, proServer := server(store.PlanPro, requestLog)
	hobby, hobbyServer := server(store.PlanHobby, func(ctx context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		if len(req.Hosts) > 0 || len(req.Paths) > 0 || strings.Contains(req.GroupBy, "host") {
			t.Errorf("below Pro the log was read by host or path: %+v", req)
		}
		return requestLog(ctx, req)
	})
	logDown, _ := server(store.PlanPro, func(context.Context, metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
		return nil, errors.New("loki: status 503")
	})
	onREST := func(h http.Handler, read string) string {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+read, testToken, "")
		var got renderSeries
		if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET %s = %d %s, want its series", read, rec.Code, rec.Body)
		}
		return render(got)
	}
	check := func(read, got string, want ...string) {
		t.Helper()
		slices.Sort(want)
		if got != strings.Join(want, "\n") {
			t.Errorf("%s =\n%s\nwant\n%s", read, got, strings.Join(want, "\n"))
		}
	}

	plain := []string{
		"host=web.example.com resource=" + web + " statusCode=200 = 3", "host=web.example.com resource=" + web + " statusCode=503 = 1",
		"host=www.example.com resource=" + web + " statusCode=200 = 1", "host=www.example.com resource=" + web + " statusCode=301 = 1",
	}
	hostless := []string{"resource=" + web + " statusCode=200 = 4", "resource=" + web + " statusCode=301 = 1", "resource=" + web + " statusCode=503 = 1"}
	byStatus := []string{"statusCode=200 = 4", "statusCode=301 = 1", "statusCode=503 = 1"}
	total := []string{" = 6"}
	byHost := []string{"host=web.example.com = 4", "host=www.example.com = 2"}
	webOnly, wwwOnly := "host=web.example.com resource="+web, "host=www.example.com resource="+web
	everyHost := []string{webOnly + " = 4", wwwOnly + " = 2"}
	for _, tc := range []struct {
		name string
		h    http.Handler
		read string
		want []string
	}{
		{"plain", pro, "http-requests?resource=" + web, plain},
		{"one status code", pro, "http-requests?statusCode=503&resource=" + web, plain[1:2]},
		{"by status code", pro, "http-requests?aggregateBy=statusCode&resource=" + web, byStatus},
		{"by host", pro, "http-requests?aggregateBy=host&resource=" + web, byHost},
		{"by both", pro, "http-requests?aggregateBy=host&aggregateBy=statusCode&resource=" + web, []string{
			"host=web.example.com statusCode=200 = 3", "host=web.example.com statusCode=503 = 1", "host=www.example.com statusCode=200 = 1", "host=www.example.com statusCode=301 = 1",
		}},
		{"plain with a path", pro, "http-requests?path=/&resource=" + web, []string{webOnly + " = 2", wwwOnly + " = 1"}},
		{"plain with a * path", pro, "http-requests?path=/api/*&resource=" + web, []string{webOnly + " = 2"}},
		{"by status code with a path", pro, "http-requests?path=/api/*&aggregateBy=statusCode&resource=" + web, []string{"statusCode=200 = 1", "statusCode=503 = 1"}},
		{"with a path and a status code", pro, "http-requests?path=/api/*&statusCode=503&resource=" + web, []string{webOnly + " = 1"}},
		{"with a path and a host", pro, "http-requests?path=/&host=www.example.com&resource=" + web, []string{wwwOnly + " = 1"}},
		{"with a path, a host and a status code", pro, "http-requests?path=/*&host=www.example.com&statusCode=301&resource=" + web, []string{wwwOnly + " = 1"}},
		{"with a blank host", pro, "http-requests?host=&resource=" + web, nil},
		{"with two blank hosts by status code", pro, "http-requests?host=&host=&aggregateBy=statusCode&resource=" + web, nil},
		{"with a blank host and a status code", pro, "http-requests?host=&statusCode=200&resource=" + web, nil},
		{"with a blank host and another", pro, "http-requests?host=&host=www.example.com&resource=" + web, plain[2:]},
		{"with a blank path", pro, "http-requests?path=&resource=" + web, everyHost},
		{"with a blank path by status code", pro, "http-requests?path=&aggregateBy=statusCode&resource=" + web, byStatus},
		{"with a blank path and another", pro, "http-requests?path=&path=/api/*&resource=" + web, []string{webOnly + " = 2"}},
		{"with two blank paths", pro, "http-requests?path=&path=&resource=" + web, nil},
		{"with a blank path and a status code", pro, "http-requests?path=&statusCode=503&resource=" + web, []string{webOnly + " = 1"}},
		{"with a blank path and a host", pro, "http-requests?path=&host=www.example.com&resource=" + web, []string{wwwOnly + " = 2"}},
		{"with a blank host and a path", pro, "http-requests?host=&path=/api/*&resource=" + web, []string{webOnly + " = 2"}},
		{"with a blank host and another and a path", pro, "http-requests?host=&host=www.example.com&path=/api/*&resource=" + web, []string{webOnly + " = 2"}},
		{"with a blank host and a blank path", pro, "http-requests?host=&path=&resource=" + web, everyHost},
		{"with a blank path and the log store down", logDown, "http-requests?path=&resource=" + web, []string{"resource=" + web + " = 6"}},
		{"plain below Pro", hobby, "http-requests?resource=" + web, hostless},
		{"by status code below Pro", hobby, "http-requests?aggregateBy=statusCode&resource=" + web, byStatus},
		{"by host below Pro", hobby, "http-requests?aggregateBy=host&resource=" + web, total},
		{"by host of two below Pro", hobby, "http-requests?aggregateBy=host&resource=" + web + "&resource=" + other, []string{" = 11"}},
		{"by both below Pro", hobby, "http-requests?aggregateBy=host&aggregateBy=statusCode&resource=" + web, byStatus},
		{"of a host below Pro", hobby, "http-requests?host=web.example.com&resource=" + web, nil},
		{"of a host and status code below Pro", hobby, "http-requests?host=web.example.com&statusCode=200&resource=" + web, nil},
		{"of a host by host below Pro", hobby, "http-requests?host=web.example.com&aggregateBy=host&resource=" + web, nil},
		{"of a path below Pro", hobby, "http-requests?path=/&resource=" + web, nil},
		{"of a path by status code below Pro", hobby, "http-requests?path=/*&aggregateBy=statusCode&resource=" + web, nil},
		{"of a blank host below Pro", hobby, "http-requests?host=&resource=" + web, hostless},
		{"of a blank host and another below Pro", hobby, "http-requests?host=&host=web.example.com&resource=" + web, hostless},
		{"of a blank path below Pro", hobby, "http-requests?path=&resource=" + web, nil},
		// Traefik's counter answers in the log's place, and has no host.
		{"plain with the log store down", logDown, "http-requests?resource=" + web, hostless},

		// Two services keep their own series, and share a breakdown's.
		{"plain of two", pro, "http-requests?resource=" + web + "&resource=" + other, append([]string{"host=other.example.com resource=" + other + " statusCode=200 = 5"}, plain...)},
		{"by status code of two", pro, "http-requests?aggregateBy=statusCode&resource=" + web + "&resource=" + other, []string{"statusCode=200 = 9", "statusCode=301 = 1", "statusCode=503 = 1"}},
		{"by host of two", pro, "http-requests?aggregateBy=host&resource=" + web + "&resource=" + other, append([]string{"host=other.example.com = 5"}, byHost...)},

		{"latency", pro, "http-latency?quantile=0.5&resource=" + web, []string{
			"host=web.example.com resource=" + web + " statusCode=200 = 1", "host=web.example.com resource=" + web + " statusCode=503 = 4",
			"host=www.example.com resource=" + web + " statusCode=200 = 1", "host=www.example.com resource=" + web + " statusCode=301 = 1",
		}},
		{"latency by status code", pro, "http-latency?quantile=0.5&aggregateBy=statusCode&resource=" + web, []string{"statusCode=200 = 1", "statusCode=301 = 1", "statusCode=503 = 4"}},
		{"latency by host of two", pro, "http-latency?quantile=0.5&aggregateBy=host&resource=" + web + "&resource=" + other, []string{
			"host=other.example.com = 4", "host=web.example.com = 1", "host=www.example.com = 1",
		}},
		// The median of web's four 1 s and other's five 4 s responses, not one of
		// each: the lines per latency bucket put it in the 4 s one's middle.
		{"latency by status code of two", pro, "http-latency?quantile=0.5&aggregateBy=statusCode&resource=" + web + "&resource=" + other, []string{
			"statusCode=200 = 3.422", "statusCode=301 = 0.917", "statusCode=503 = 3.668",
		}},
		{"latency with a path", pro, "http-latency?quantile=0.5&path=/api/*&resource=" + web, []string{webOnly + " = 1000ms"}},
		{"latency with a path by status code", pro, "http-latency?quantile=0.5&path=/api/*&aggregateBy=statusCode&resource=" + web, []string{"statusCode=200 = 1000ms", "statusCode=503 = 4000ms"}},
		{"latency with a path and a status code", pro, "http-latency?quantile=0.5&path=/api/*&statusCode=503&resource=" + web, []string{webOnly + " = 4000ms"}},
		{"latency with a path, one quantile twice", pro, "http-latency?quantile=0.5&quantile=0.5&path=/old&resource=" + web, []string{wwwOnly + " = 1000ms", wwwOnly + " = 1000ms"}},
		{"latency with a path by status code of two", pro, "http-latency?quantile=0.5&path=/*&aggregateBy=statusCode&resource=" + web + "&resource=" + other, []string{
			"statusCode=200 = 3422ms", "statusCode=301 = 917ms", "statusCode=503 = 3668ms",
		}},
		{"latency with a blank path", pro, "http-latency?quantile=0.5&path=&resource=" + web, []string{webOnly + " = 1000ms", wwwOnly + " = 1000ms"}},
		{"latency with a host", pro, "http-latency?quantile=0.5&host=www.example.com&statusCode=200&resource=" + web, []string{wwwOnly + " statusCode=200 = 1"}},
		{"latency with a blank host", pro, "http-latency?quantile=0.5&host=&resource=" + web, nil},
	} {
		check(tc.name+": GET "+tc.read, onREST(tc.h, tc.read), tc.want...)
	}

	// Below Pro http-latency is refused in Render's words, whatever it names,
	// beside bex's params.
	for _, query := range []string{"", "&host=web.example.com", "&path=/", "&aggregateBy=host", "&aggregationMethod=AVG"} {
		read := "/v1/metrics/http-latency?quantile=0.5&resource=" + web + query
		rec := do(t, hobby, http.MethodGet, read, testToken, "")
		var got struct {
			Message string
			Params  map[string]string
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusBadRequest ||
			got.Message != "query is not allowed for plan: Hobby" || got.Params["feature"] != "latencyMetrics" {
			t.Errorf("GET %s below Pro = %d %s, want Render's plan refusal", read, rec.Code, rec.Body)
		}
	}

	// MCP get_metrics relays REST's series.
	person := core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true}
	for _, tc := range []struct {
		srv  *Server
		args map[string]any
		want []string
	}{
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}}, plain},
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "statusCode"}, byStatus},
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "host"}, byHost},
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": ""}, nil},
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": ""}, everyHost},
		{proServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": "", "httpPath": "/api/*"}, []string{webOnly + " = 2"}},
		{proServer, map[string]any{"metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 0.5, "httpPath": "/api/*"}, []string{webOnly + " = 1000ms"}},
		{proServer, map[string]any{"metricTypes": []string{"http_latency"}, "httpLatencyQuantile": 0.5, "httpHost": ""}, nil},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}}, hostless},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}, "aggregateHttpRequestCountsBy": "host"}, total},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": "web.example.com"}, nil},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": "/*"}, nil},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpHost": ""}, hostless},
		{hobbyServer, map[string]any{"metricTypes": []string{"http_request_count"}, "httpPath": ""}, nil},
	} {
		tc.args["resourceId"] = web
		failed, body := callResult(t, mcpSessionIdentity(t, tc.srv, person), "get_metrics", tc.args)
		var got struct{ Metrics []struct{ Data renderSeries } }
		if err := json.Unmarshal([]byte(body), &got); failed || err != nil || len(got.Metrics) != 1 {
			t.Fatalf("get_metrics %v = isError %v %s, want its metric", tc.args, failed, body)
		}
		check(fmt.Sprintf("get_metrics %v", tc.args), render(got.Metrics[0].Data), tc.want...)
	}

	// GraphQL, which the dashboard's charts read, keeps the service's total, a
	// breakdown's resource and seconds.
	for query, want := range map[string][]string{
		`name: "HTTP_REQUESTS", filters: [%s]`:                                                                    {"RESOURCE=" + web + " = 6"},
		`name: "HTTP_REQUESTS", aggregateBy: ["STATUS_CODE"], filters: [%s]`:                                      {"RESOURCE=" + web + " STATUS_CODE=200 = 4", "RESOURCE=" + web + " STATUS_CODE=301 = 1", "RESOURCE=" + web + " STATUS_CODE=503 = 1"},
		`name: "HTTP_LATENCY", parameters: [{quantile: 0.5}], filters: [%s]`:                                      {"RESOURCE=" + web + " = 1"},
		`name: "HTTP_LATENCY", parameters: [{quantile: 0.5}], filters: [%s, {field: "PATH", values: ["/api/*"]}]`: {"RESOURCE=" + web + " = 1"},
	} {
		body, _ := json.Marshal(map[string]string{"query": `{ metrics(query: {` + fmt.Sprintf(query, `{field: "RESOURCE", values: ["`+web+`"]}`) + `}) { series { unit labels { field value } values { value } } } }`})
		rec := do(t, pro, http.MethodPost, "/graphql", testToken, string(body))
		var got struct {
			Data struct{ Metrics struct{ Series renderSeries } }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Data.Metrics.Series) == 0 {
			t.Fatalf("GraphQL %s = %s, want its series", query, rec.Body)
		}
		check("GraphQL "+query, render(got.Data.Metrics.Series), want...)
	}
	// Below Pro it refuses what the dashboard then disables.
	for _, query := range []string{`aggregateBy: ["HOST"], filters: [%s]`, `filters: [%s, {field: "HOST", values: ["web.example.com"]}]`, `filters: [%s, {field: "PATH", values: ["/*"]}]`} {
		body, _ := json.Marshal(map[string]string{"query": `{ metrics(query: {name: "HTTP_REQUESTS", ` + fmt.Sprintf(query, `{field: "RESOURCE", values: ["`+web+`"]}`) + `}) { series { unit } } }`})
		if rec := do(t, hobby, http.MethodPost, "/graphql", testToken, string(body)); !strings.Contains(rec.Body.String(), core.PlanFeatureRequiredCode) {
			t.Errorf("GraphQL %s below Pro = %s, want PLAN_FEATURE_REQUIRED", query, rec.Body)
		}
	}
}

// w6/527: the hosts, status codes and paths Render's filters/http and
// filters/path list, read live 2026-12-31 with the reference account's Render
// CLI login, read-only, on a running web service of its Hobby workspace and one
// of a workspace on a higher plan. On Hobby a request names no host and no
// path: filters/http lists the status codes alone, none beside a host filter
// but a blank one, and filters/path nothing, whatever it names. Above it a
// blank host alone keeps nothing, as in a request read. GraphQL, whose HOST and
// PATH controls the dashboard disables below Pro, lists the same.
func TestRenderFilterValuesNameNoHostOrPathBelowPro(t *testing.T) {
	const web, other, nowhere = "srv-aaaaaaaaaaaaaaaaaaaa", "srv-bbbbbbbbbbbbbbbbbbbb", "srv-cccccccccccccccccccc"
	now := currentHour()
	webApp, otherApp := tenantWebApp("tea-a", web, "web"), tenantWebApp("tea-a", other, "other")
	lines := map[string][]requestLine{
		webApp.Name:   {{"web.example.com", "200", "/", 1}, {"web.example.com", "503", "/api/users", 1}, {"www.example.com", "301", "/old", 1}},
		otherApp.Name: {{"other.example.com", "404", "/nope", 1}},
	}
	server := func(plan string, values metrics.HTTPFilterValuesSource, paths metrics.PathFilterSuggestionsSource) http.Handler {
		h, _ := serverWith(t, &core.Base{
			Client: fakeClient(webApp.DeepCopy(), otherApp.DeepCopy()), Namespace: "default", Workspace: coretest.Workspaces{"tea-a"},
			Clock: func() time.Time { return now },
			Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
		}, Deps{APIKeys: newFakeKeyStore(), HTTPFilterValues: values, PathFilterSuggestions: paths})
		return h
	}
	values := filterValuesOf(lines)
	paths := func(_ context.Context, req metrics.PathFilterSuggestionsRequest) ([]string, error) {
		var got []string
		for _, l := range lines[req.App] {
			got = append(got, l.path)
		}
		return got, nil
	}
	pro := server(store.PlanPro, values, paths)
	hobby := server(store.PlanHobby, func(ctx context.Context, req metrics.HTTPFilterValuesRequest) (metrics.HTTPFilterValues, error) {
		if len(req.Hosts) > 0 {
			t.Errorf("below Pro the log was read by host: %+v", req)
		}
		return values(ctx, req)
	}, func(context.Context, metrics.PathFilterSuggestionsRequest) ([]string, error) {
		t.Error("below Pro the log was read for paths")
		return nil, nil
	})
	noLog := server(store.PlanHobby, nil, nil)

	const (
		codes   = `{"filter":"statusCode","values":["200","301","503"]}`
		www     = `[{"filter":"statusCode","values":["301"]},{"filter":"host","values":["www.example.com"]}]`
		listed  = `["/","/api/users","/old"]`
		ofBoth  = `{"filter":"statusCode","values":["200","301","404","503"]}`
		badTime = `{"message":"end time must be after start time"}`
	)
	for _, tc := range []struct {
		plan string
		h    http.Handler
		read string
		want string
	}{
		{"Pro", pro, "filters/http?service=" + web, "[" + codes + `,{"filter":"host","values":["web.example.com","www.example.com"]}]`},
		{"Pro", pro, "filters/http?host=www.example.com&service=" + web, www},
		{"Pro", pro, "filters/http?host=&host=www.example.com&service=" + web, www},
		{"Pro", pro, "filters/http?host=&service=" + web, "[]"},
		{"Pro", pro, "filters/http?host=&statusCode=200&service=" + web, "[]"},
		{"Pro", pro, "filters/path?resource=" + web, listed},
		{"Pro", pro, "filters/path?path=/*&host=web.example.com&resource=" + web, listed},
		{"Hobby", hobby, "filters/http?service=" + web, "[" + codes + "]"},
		{"Hobby", hobby, "filters/http?service=" + web + "&service=" + other, "[" + ofBoth + "]"},
		{"Hobby", hobby, "filters/http?statusCode=503&service=" + web, `[{"filter":"statusCode","values":["503"]}]`},
		{"Hobby", hobby, "filters/http?statusCode=599&service=" + web, "[]"},
		{"Hobby", hobby, "filters/http?host=web.example.com&service=" + web, "[]"},
		{"Hobby", hobby, "filters/http?host=web.example.com&statusCode=200&service=" + web, "[]"},
		{"Hobby", hobby, "filters/http?host=web.example.com&service=" + web + "&service=" + other, "[]"},
		{"Hobby", hobby, "filters/http?host=&service=" + web, "[" + codes + "]"},
		{"Hobby", hobby, "filters/http?host=&host=web.example.com&service=" + web, "[" + codes + "]"},
		{"Hobby", hobby, "filters/http?host=&statusCode=200&service=" + web, `[{"filter":"statusCode","values":["200"]}]`},
		{"Hobby", hobby, "filters/path?resource=" + web, "[]"},
		{"Hobby", hobby, "filters/path?resource=" + web + "&resource=" + other, "[]"},
		{"Hobby", hobby, "filters/path?path=/*&resource=" + web, "[]"},
		{"Hobby", hobby, "filters/path?path=&resource=" + web, "[]"},
		{"Hobby", hobby, "filters/path?host=web.example.com&statusCode=200&path=/&resource=" + web, "[]"},
		{"Hobby with no log store", noLog, "filters/http?host=web.example.com&service=" + web, "[]"},
		{"Hobby with no log store", noLog, "filters/path?resource=" + web, "[]"},
		// The arguments and the resource are judged as on any plan.
		{"Hobby", hobby, "filters/http?host=web.example.com&startTime=2026-07-05T10:00:00Z&endTime=2026-07-05T09:00:00Z&service=" + web, badTime},
		{"Hobby", hobby, "filters/http?host=web.example.com&service=" + nowhere, `{"message":"not found: ` + nowhere + `"}`},
		{"Hobby", hobby, "filters/path?resource=" + web + "&resource=" + nowhere, `{"message":"not found"}`},
		{"Hobby", hobby, "filters/path?foo=1&resource=" + web, `{"message":"invalid filter parameter: foo is not a valid field"}`},
	} {
		rec := do(t, tc.h, http.MethodGet, "/v1/metrics/"+tc.read, testToken, "")
		got := strings.TrimSpace(rec.Body.String())
		if strings.HasPrefix(tc.want, "{") {
			var refusal struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal([]byte(got), &refusal)
			said, _ := json.Marshal(refusal)
			got = string(said)
		}
		if got != tc.want {
			t.Errorf("on %s GET %s = %d %s, want %s", tc.plan, tc.read, rec.Code, rec.Body, tc.want)
		}
	}

	for _, tc := range []struct {
		plan        string
		h           http.Handler
		query, want string
	}{
		{"Pro", pro, `metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + web + `"]}], outputFilters: ["STATUS_CODE", "HOST"]}) { values { field values } }`,
			`{"data":{"metricsFilters":{"values":[{"field":"STATUS_CODE","values":["200","301","503"]},{"field":"HOST","values":["web.example.com","www.example.com"]}]}}}`},
		{"Pro", pro, `metricsPathFilterSuggestions(query: {serviceIDs: ["` + web + `"], paths: ["*"]}) { paths }`, `{"data":{"metricsPathFilterSuggestions":{"paths":` + listed + `}}}`},
		{"Hobby", hobby, `metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + web + `"]}], outputFilters: ["STATUS_CODE", "HOST"]}) { values { field values } }`,
			`{"data":{"metricsFilters":{"values":[{"field":"STATUS_CODE","values":["200","301","503"]},{"field":"HOST","values":[]}]}}}`},
		{"Hobby", hobby, `metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + web + `"]}, {field: "HOST", values: ["web.example.com"]}], outputFilters: ["STATUS_CODE", "HOST"]}) { values { field values } }`,
			`{"data":{"metricsFilters":{"values":[{"field":"STATUS_CODE","values":[]},{"field":"HOST","values":[]}]}}}`},
		{"Hobby", hobby, `metricsPathFilterSuggestions(query: {serviceIDs: ["` + web + `"], paths: ["*"]}) { paths }`, `{"data":{"metricsPathFilterSuggestions":{"paths":[]}}}`},
	} {
		body, _ := json.Marshal(map[string]string{"query": "{ " + tc.query + " }"})
		if got := strings.TrimSpace(do(t, tc.h, http.MethodPost, "/graphql", testToken, string(body)).Body.String()); got != tc.want {
			t.Errorf("on %s GraphQL %s = %s, want %s", tc.plan, tc.query, got, tc.want)
		}
	}
}

// w6/539: what Render's filters/http and filters/path answer to a statusCode,
// host, path or scope that is odd, read live 2026-12-31 with the reference
// account's Render CLI login, read-only, on services of a workspace that
// filters by host and path and of its Hobby one. filters/http takes statusCode
// as http-requests and http-latency do, one integer. filters/path compares a
// request line's own text without case, and refuses none: a literal is the
// whole of it, `*` any run of characters, and a statusCode or host between
// slashes an expression. A blank path is `/`. Every read splits its scope and
// filters at their commas, and refuses a scope of two projects or
// environments, or of a blank one alone.
//
// Four of Render's answers are its own faults and stay out (ADR018 § Metrics):
// filters/path finds a `*` path and several paths anywhere in a path, and a
// `*` that ends a statusCode or host anywhere in it, reads a path between
// slashes as an expression, and answers a malformed expression with a 500.
func TestRenderFilterReadsTakeOddArgumentsAsRenderDoes(t *testing.T) {
	const web, small, nowhere = "srv-aaaaaaaaaaaaaaaaaaaa", "srv-bbbbbbbbbbbbbbbbbbbb", "srv-cccccccccccccccccccc"
	now := currentHour()
	webApp, smallApp := tenantWebApp("tea-a", web, "web"), tenantWebApp("tea-h", small, "small")
	lines := map[string][]requestLine{webApp.Name: {
		{"web.example.com", "200", "/", 1},
		{"web.example.com", "404", "/auth/login", 1},
		{"web.example.com", "304", "/app/auth/login", 1},
		{"www.example.com", "308", "/old/", 1},
	}}
	lines[smallApp.Name] = lines[webApp.Name]
	matches := func(pattern, value string) bool {
		return pattern == "" || regexp.MustCompile(pattern).MatchString(value)
	}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(webApp, smallApp), Namespace: "default", Workspace: coretest.Workspaces{"tea-a", "tea-h"},
		Clock: func() time.Time { return now },
		Plans: core.WorkspacePlanFunc(func(_ context.Context, workspace string) (string, error) {
			if workspace == "tea-h" {
				return store.PlanHobby, nil
			}
			return store.PlanPro, nil
		}),
	}, Deps{
		APIKeys:           newFakeKeyStore(),
		RequestLogMetrics: requestLogOf(now, lines),
		HTTPFilterValues:  filterValuesOf(lines),
		PathFilterSuggestions: func(_ context.Context, req metrics.PathFilterSuggestionsRequest) (got []string, _ error) {
			for _, l := range lines[req.App] {
				if matches(req.StatusPattern, l.code) && matches(req.HostPattern, l.host) && matches(req.PathPattern, l.path) {
					got = append(got, l.path)
				}
			}
			return got, nil
		},
	})
	// answer is a read's refusal, or else the values it lists.
	answer := func(read string) string {
		t.Helper()
		body := do(t, h, http.MethodGet, "/v1/metrics/"+read, testToken, "").Body.Bytes()
		var refusal struct{ Message string }
		if json.Unmarshal(body, &refusal) == nil {
			return refusal.Message
		}
		var paths []string
		if json.Unmarshal(body, &paths) == nil {
			return strings.Join(paths, " ")
		}
		var filters []struct{ Values []string }
		if err := json.Unmarshal(body, &filters); err != nil {
			t.Fatalf("GET %s = %s", read, body)
		}
		var values []string
		for _, f := range filters {
			values = append(values, f.Values...)
		}
		return strings.Join(values, " ")
	}
	check := func(read, want string) {
		t.Helper()
		if got := answer(read); got != want {
			t.Errorf("GET %s = %q, want %q", read, got, want)
		}
	}

	const (
		one     = "field statusCode only accepts one value"
		noParse = "invalid filter parameter: could not parse input for field statusCode" // a value that is not made of an id's characters is not repeated (ADR006)
	)
	parse := func(value string) string {
		return "invalid filter parameter: could not parse input " + value + " for field statusCode"
	}
	for value, want := range map[string]string{
		"404": "404", "0404": "404", "%252B404": "404",
		"599": "", "600": "", "99": "", "0": "", "-1": "", "9223372036854775807": "",
		"2xx": parse("2xx"), "2XX": noParse, "2e2": parse("2e2"), "0xC8": noParse, "bogus": parse("bogus"),
		"99999999999999999999": parse("99999999999999999999"),
		"":                     parse(""), "%20": noParse, "%2B404": noParse, "%20404": noParse, "404%20": noParse, "404.0": noParse, "4*": noParse,
		"404,200": one, "404,": one, ",": one, "404&statusCode=404": one, "&statusCode=404": one,
	} {
		for _, id := range []string{web, small} {
			listed := want
			if want == "404" && id == web {
				listed = "404 web.example.com"
			}
			check("filters/http?statusCode="+value+"&service="+id, listed)
		}
		if want == "404" || want == "" {
			continue
		}
		// Before the scope, beside a parameter Render refuses, and on the two
		// request reads.
		for _, read := range []string{
			"filters/http?service=" + nowhere, "filters/http?resolutionSeconds=5&service=" + web, "filters/http?region=oregon&service=" + web,
			"filters/http?foo=1&service=" + web, "filters/http?startTime=bogus&service=" + web,
			"http-requests?resource=" + web, "http-latency?quantile=0.5&resource=" + web,
		} {
			check(read+"&statusCode="+value, want)
		}
	}
	check("filters/http?statusCode=600&service="+nowhere, "not found: "+nowhere)

	const (
		all     = "/ /auth/login /app/auth/login /old/"
		byWeb   = "/ /auth/login /app/auth/login"
		badText = " filter: a /…/ value must be an RE2 regular expression (missing closing ])"
	)
	for query, want := range map[string]string{
		"":               all,
		"statusCode=404": "/auth/login", "statusCode=404,308": "/auth/login /old/", "statusCode=404&statusCode=bogus": "/auth/login",
		"statusCode=": all, "statusCode=,": all, "statusCode=,404": "/auth/login",
		"statusCode=4xx": "", "statusCode=bogus": "", "statusCode=600": "", "statusCode=0404": "", "statusCode=404%20": "", "statusCode=%252B404": "",
		"statusCode=40": "", "statusCode=4..": "", "statusCode=404|308": "",
		"statusCode=*": all, "statusCode=4*": "/auth/login", "statusCode=*04": "/auth/login /app/auth/login", "statusCode=4*4": "/auth/login",
		"statusCode=/4../": "/auth/login", "statusCode=/404|308/": "/auth/login /old/", "statusCode=/40/": "",
		"statusCode=/[/": "bad request: invalid statusCode" + badText,

		"host=web.example.com": byWeb, "host=WEB.example.com": byWeb, "host=": all, "host=,web.example.com": byWeb, "host=web.example.com,www.example.com": all,
		"host=web.*": byWeb, "host=*.example.com": all, "host=/WEB.*/": byWeb, "host=/web/": "", "host=web": "", "host=web.example.com:443": "", "host=//": "",
		"host=/[/": "bad request: invalid host" + badText,

		"path=": "/", "path=&path=": "/", "path=,": "/", "path=/": "/", "path=,/auth/login": "/ /auth/login",
		"path=/auth/login": "/auth/login", "path=/AUTH/login": "/auth/login", "path=auth/login": "/auth/login", "path=%20": "", "path=/auth/log": "",
		"path=/auth/*": "/auth/login", "path=*/login": "/auth/login /app/auth/login", "path=*": all,
		"path=/auth/log,/nope": "", "path=/auth/login,/old/": "/auth/login /old/", "path=/old/": "/old/", "path=/[/": "",

		"path=/auth/login&host=www.example.com": "", "path=/auth/*&statusCode=4*&host=/web.*/": "/auth/login",
	} {
		check("filters/path?resource="+web+"&"+query, want)
		if !strings.HasPrefix(want, "bad request") {
			check("filters/path?resource="+small+"&"+query, "")
		}
	}

	const (
		twoProjects     = "querying metrics for multiple projects is not supported"
		twoEnvironments = "querying metrics for multiple environments is not supported"
		blank           = "a project or environment is required"
	)
	for _, read := range []string{"cpu?", "http-requests?", "bandwidth?", "bandwidth-sources?", "active-connections?", "filters/application?", "filters/http?", "filters/path?"} {
		for query, want := range map[string]string{
			"project=prj-a&project=prj-b":                            twoProjects,
			"project=prj-a,prj-a":                                    twoProjects,
			"project=prj-a,&region=":                                 twoProjects,
			"environment=evm-a,evm-b":                                twoEnvironments,
			"environment=evm-a,evm-b&project=prj-a,prj-b":            twoProjects,
			"environment=evm-a,evm-b&resource=" + nowhere:            twoEnvironments,
			"project=&resource=" + nowhere:                           blank,
			"environment=":                                           blank,
			"project=&region=&resource=" + web:                       "the region filter must name a region",
			"project=&environment=&endTime=2026-07-05T09:00:00Z":     blank,
			"resource=" + web + "," + nowhere:                        "not found: " + nowhere,
			"region=oregon,ohio&project=prj-a":                       "querying metrics for multiple regions is not supported",
			"project=prj-a,prj-b&region=oregon,ohio&resource=" + web: twoProjects,
		} {
			switch read {
			case "filters/http?":
				query = strings.Replace(query, "resource=", "service=", 1)
			case "filters/path?":
				// It takes no window, names no missing resource, and reads a
				// blank project or environment as none.
				switch {
				case strings.Contains(query, "endTime"):
					continue
				case strings.HasPrefix(want, "not found"), query == "project=&resource="+nowhere:
					want = "not found"
				case want == blank:
					want = "at least one serviceID, project, or environment is required"
				}
			}
			check(read+query, want)
		}
	}
	for _, scope := range []string{"project=prj-a,prj-b", "project=&resource=" + web} {
		check("cpu?resolutionSeconds=5&"+scope, "resolutionSeconds must be >= 30")
		check("cpu?startTime=bogus&"+scope, "invalid filter parameter: could not parse input bogus for field startTime")
		check("http-requests?aggregateBy=bogus&"+scope, "field aggregateBy has invalid value: bogus")
		check("http-latency?quantile=2&"+scope, "quantile must be between 0 and 1")
	}
	check("cpu?instance=bogus&project=&resource="+web, blank)
}
