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
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/418: Render looks up every resource a /metrics read names before it
// counts them. Read live 2026-12-25 with the reference account's Render CLI
// login, read-only: 50 or 51 ids that exist nowhere, alone, after 40 that
// exist or among them, answer 404 `not found: <the first>`; a service named
// 51 times, or 40 then 60 repeats, read once; beside a project or
// environment, 51 ghosts are the first one's 404, a resource of another
// project its own 404, and a service it holds named 51 times 400 `too many
// resources in scope (max 50, got 51)`. bandwidth-sources counts repeats
// alone too, `too many resources requested (max 30, got 31)`, after the
// same lookups. What Render answers for 51 distinct resources named alone
// was not read (no workspace holds them): bex refuses them in
// bandwidth-sources' words.
func TestRenderMetricsResourceCapCountsAfterLookup(t *testing.T) {
	const (
		ws      = "tea-cli"
		prj     = "prj-c185th5c2rvvnhbfilt0"
		prjMany = "prj-c185th5c2rvvnhbfilt1"
		inScope = "too many resources in scope (max 50, got 51)"
	)
	now := time.Now().UTC().Truncate(time.Hour)
	ts := now.Add(-10 * time.Minute).Format(time.RFC3339)

	// web and 50 more services of the workspace, all running.
	var (
		svcIDs []string
		objs   []client.Object
	)
	for i := range 51 {
		id := ids.New(ids.Service)
		app := conformApp(fmt.Sprintf("svc-%02d", i), id)
		app.Namespace = ws
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Labels[core.LabelTenant] = ws
		svcIDs, objs = append(svcIDs, id), append(objs, app)
	}
	web, others := svcIDs[0], svcIDs[1:]
	ghost := func(i int) string { return fmt.Sprintf("srv-d%019d", i) }
	ghosts := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = ghost(i)
		}
		return out
	}
	many := make([]savedsearch.Resource, 51)
	for i := range many {
		many[i] = savedsearch.Resource{ID: fmt.Sprintf("srv-many%016d", i), Type: appv1alpha1.TypeWebService}
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(objs...), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
		Clock: func() time.Time { return now },
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.2}}}}, nil
		},
		RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.AppID}, Unit: "count", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 5}}}}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: ws, byProject: map[string][]savedsearch.Resource{
		prj:     {{ID: web, Type: appv1alpha1.TypeWebService}},
		prjMany: many,
	}}

	read := func(path string, resources []string, extra string) (int, string, string) {
		t.Helper()
		q := url.Values{"resource": resources}.Encode()
		if extra != "" {
			q = strings.TrimPrefix(q+"&"+extra, "&")
		}
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+path+"?"+q, testToken, "")
		var body struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, body.Code
	}
	expect := func(label, path string, resources []string, extra string, status int, msg string) {
		t.Helper()
		got, gotMsg, code := read(path, resources, extra)
		wantCode := ""
		if strings.HasPrefix(msg, "too many resources") {
			wantCode = metrics.TooManyResourcesCode
		}
		if got != status || gotMsg != msg || code != wantCode {
			t.Errorf("%s %s = %d %q code %q, want %d %q code %q", path, label, got, gotMsg, code, status, msg, wantCode)
		}
	}
	// readsAs pins that resources answer 200 with what once answers.
	readsAs := func(label, path string, resources, once []string, extra string) {
		t.Helper()
		q := func(r []string) string {
			return strings.TrimSuffix("/v1/metrics/"+path+"?"+url.Values{"resource": r}.Encode()+"&"+extra, "&")
		}
		got, want := do(t, h, http.MethodGet, q(resources), testToken, ""), do(t, h, http.MethodGet, q(once), testToken, "")
		if got.Code != http.StatusOK || want.Code != http.StatusOK || got.Body.String() != want.Body.String() {
			t.Errorf("%s %s = %d %.200s, want 200 as %d %.200s", path, label, got.Code, got.Body, want.Code, want.Body)
		}
	}

	for _, path := range []string{"cpu", "memory", "http-requests"} {
		// Every resource named alone is looked up before any is counted.
		expect("51 ghosts", path, ghosts(51), "", http.StatusNotFound, "not found: "+ghost(0))
		expect("50 ghosts", path, ghosts(50), "", http.StatusNotFound, "not found: "+ghost(0))
		expect("40 services then 11 ghosts", path, append(slices.Clone(svcIDs[:40]), ghosts(11)...), "", http.StatusNotFound, "not found: "+ghost(0))
		expect("25 services, a ghost, 25 more", path, slices.Concat(svcIDs[:25], ghosts(1), svcIDs[25:50]), "", http.StatusNotFound, "not found: "+ghost(0))
		// A resource named twice is read once, and counts once.
		readsAs("web 51 times", path, slices.Repeat([]string{web}, 51), []string{web}, "")
		readsAs("40 services then 60 repeats", path, append(slices.Clone(svcIDs[:40]), slices.Repeat([]string{web}, 60)...), svcIDs[:40], "")
		readsAs("50 services then web again", path, append(slices.Clone(svcIDs[:50]), web), svcIDs[:50], "")
		expect("51 services", path, svcIDs, "", http.StatusBadRequest, "too many resources requested (max 50, got 51)")
		// Beside a project, every value counts once each is found.
		expect("web 51 times in its project", path, slices.Repeat([]string{web}, 51), "project="+prj, http.StatusBadRequest, inScope)
		readsAs("web 50 times in its project", path, slices.Repeat([]string{web}, 50), []string{web}, "project="+prj)
		expect("51 ghosts in a project", path, ghosts(51), "project="+prj, http.StatusNotFound, "not found: "+ghost(0))
		expect("another project's service then 50 ghosts", path, append([]string{others[0]}, ghosts(50)...), "project="+prj, http.StatusNotFound, "not found: "+others[0])
		expect("a project of 51", path, nil, "project="+prjMany, http.StatusBadRequest, inScope)
	}

	// Instances alone name their services, each looked up first too.
	instances := make([]string, 51)
	for i := range instances {
		instances[i] = "instance=" + ghost(i) + "-z0001"
	}
	expect("51 instances of 51 ghosts", "cpu", nil, strings.Join(instances, "&"), http.StatusNotFound, "not found: "+ghost(0))
	expect("web's instance then 51 instances of 51 ghosts", "cpu", nil, "instance="+web+"-z0000&"+strings.Join(instances, "&"), http.StatusNotFound, "not found: "+ghost(0))

	// bandwidth-sources counts every value, repeats included, once each is
	// found.
	bw := "bandwidth-sources"
	readsAs("30 services", bw, svcIDs[:30], svcIDs[:30], "")
	expect("31 services", bw, svcIDs[:31], "", http.StatusBadRequest, "too many resources requested (max 30, got 31)")
	expect("web 31 times", bw, slices.Repeat([]string{web}, 31), "", http.StatusBadRequest, "too many resources requested (max 30, got 31)")
	expect("30 services then one again", bw, append(slices.Clone(svcIDs[:30]), web), "", http.StatusBadRequest, "too many resources requested (max 30, got 31)")
	expect("31 ghosts", bw, ghosts(31), "", http.StatusNotFound, "not found: "+ghost(0))
	expect("30 services then a ghost", bw, append(slices.Clone(svcIDs[:30]), ghost(0)), "", http.StatusNotFound, "not found: "+ghost(0))
	expect("a ghost then 30 services", bw, append([]string{ghost(0)}, svcIDs[:30]...), "", http.StatusNotFound, "not found: "+ghost(0))
	expect("web 31 times in its project", bw, slices.Repeat([]string{web}, 31), "project="+prj, http.StatusBadRequest, "too many resources requested (max 30, got 31)")

	// GraphQL metrics and MCP get_metrics read the same way.
	gql := func(resources []string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{
			"query":     `query($r: [String!]!) { metrics(query: {filters: [{field: "RESOURCE", values: $r}], name: "CPU"}) { series { unit } } }`,
			"variables": map[string]any{"r": resources},
		})
		return do(t, h, http.MethodPost, "/graphql", testToken, string(body)).Body.String()
	}
	mcpRead := func(resources []string) string {
		t.Helper()
		list, _ := json.Marshal(resources)
		return mcpTool(t, h, testToken, "get_metrics", fmt.Sprintf(`{"workspaceId":%q,"resource":%s,"metricTypes":["cpu_usage"]}`, ws, list)).Body.String()
	}
	if got := gql(slices.Repeat([]string{web}, 51)); strings.Contains(got, `"errors"`) {
		t.Errorf("GraphQL metrics of web 51 times = %.300s, want its series", got)
	}
	if got := gql(svcIDs); !strings.Contains(got, `"code":"too_many_resources"`) {
		t.Errorf("GraphQL metrics of 51 services = %.300s, want too_many_resources", got)
	}
	if got := gql(ghosts(51)); strings.Contains(got, "too_many_resources") || !strings.Contains(got, `"errors"`) {
		t.Errorf("GraphQL metrics of 51 ghosts = %.300s, want the first one's refusal", got)
	}
	if got := mcpRead(slices.Repeat([]string{web}, 51)); strings.Contains(got, `"isError":true`) {
		t.Errorf("MCP get_metrics of web 51 times = %.300s, want its series", got)
	}
	if got := mcpRead(svcIDs); !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "too_many_resources") {
		t.Errorf("MCP get_metrics of 51 services = %.300s, want too_many_resources", got)
	}
	if got := mcpRead(ghosts(51)); strings.Contains(got, "too_many_resources") || !strings.Contains(got, `"isError":true`) {
		t.Errorf("MCP get_metrics of 51 ghosts = %.300s, want the first one's refusal", got)
	}
}

// w6/459: Render reads a resource once however often a /metrics read names it.
// Read live 2026-12-28 with the reference account's Render CLI login,
// read-only: its running web service named 101 and 200 times answers cpu (400
// times too) and http-latency as named once. bandwidth and bandwidth-sources
// answer the series of each value named, in order, a repeat's again, beside an
// environment too, and of each `service` alone where both are named. bex reads
// the store once for each resource either way.
func TestRenderMetricsReadsAResourceOnceHoweverOftenNamed(t *testing.T) {
	const (
		ws  = "tea-cli"
		prj = "prj-c185th5c2rvvnhbfilt0"
	)
	now := currentHour().Add(30 * time.Minute)
	ts := now.Add(-10 * time.Minute).Format(time.RFC3339)
	web, other := ids.New(ids.Service), ids.New(ids.Service)
	webApp, otherApp := tenantWebApp(ws, web, "web"), tenantWebApp(ws, other, "other")

	// other's traffic is twice web's.
	reads := 0
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(webApp, otherApp), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
		Clock: func() time.Time { return now },
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			reads++
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-1"}, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.2}}}}, nil
		},
		RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			reads++
			value := float64(1 << 20)
			if req.AppID == other {
				value *= 2
			}
			return []metrics.MetricSeries{{Labels: map[string]string{"resource": req.AppID}, Points: []metrics.MetricPoint{{Timestamp: ts, Value: value}}}}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: ws, byProject: map[string][]savedsearch.Resource{
		prj: {{ID: web, Type: appv1alpha1.TypeWebService}, {ID: other, Type: appv1alpha1.TypeWebService}},
	}}

	// read answers a read's series and how often it read the store.
	read := func(path string, resources ...string) ([]any, int) {
		t.Helper()
		reads = 0
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+path+url.Values{"resource": resources}.Encode(), testToken, "")
		var series []any
		if err := json.Unmarshal(rec.Body.Bytes(), &series); rec.Code != http.StatusOK || err != nil || len(series) == 0 {
			t.Fatalf("GET %s of %d values = %d %.300s, want its series", path, len(resources), rec.Code, rec.Body)
		}
		return series, reads
	}
	for _, path := range []string{"cpu?", "http-latency?quantile=0.5&"} {
		once, onceReads := read(path, web)
		for _, n := range []int{101, 200} {
			got, gotReads := read(path, slices.Repeat([]string{web}, n)...)
			if !reflect.DeepEqual(got, once) || gotReads != onceReads {
				t.Errorf("%s of web %d times = %d series after %d reads, want %d after %d, as once", path, n, len(got), gotReads, len(once), onceReads)
			}
		}
	}
	for _, path := range []string{"bandwidth?", "bandwidth-sources?", "bandwidth?project=" + prj + "&", "bandwidth-sources?project=" + prj + "&"} {
		ofWeb, webReads := read(path, web)
		ofOther, otherReads := read(path, other)
		// A service named by its name, bex's own form, is one more value.
		values := map[string][]any{web: ofWeb, other: ofOther, "web": ofWeb}
		cases := [][]string{{web, other, web}, {other, web, web}}
		if !strings.Contains(path, "project") {
			cases = append(cases, []string{"web", other, web, "web"})
			if path == "bandwidth?" {
				cases = append(cases, slices.Repeat([]string{web}, 101), slices.Repeat([]string{web, other}, 100))
			}
		}
		for _, named := range cases {
			var want []any
			for _, value := range named {
				want = append(want, values[value]...)
			}
			wantReads := webReads
			if slices.Contains(named, other) {
				wantReads += otherReads
			}
			if got, gotReads := read(path, named...); !reflect.DeepEqual(got, want) || gotReads != wantReads {
				t.Errorf("%s of %d values from %v = %d series after %d reads, want each value's in order, %d after %d", path, len(named), named[:3], len(got), gotReads, len(want), wantReads)
			}
		}
		for _, resource := range []string{web, other} {
			if got, _ := read(path+"service="+web+"&", resource); !reflect.DeepEqual(got, ofWeb) {
				t.Errorf("%s of service web and a resource = %v, want web's series once", path, got)
			}
		}
	}

	// GraphQL metrics and MCP get_metrics answer each resource once, bandwidth
	// too: Render's dashboard and its MCP server name none twice.
	repeated, _ := json.Marshal(slices.Repeat([]string{web}, 101))
	for _, name := range []string{"CPU", "HTTP_LATENCY", "BANDWIDTH"} {
		body, _ := json.Marshal(map[string]any{
			"query":     `query($r: [String!]!) { metrics(query: {filters: [{field: "RESOURCE", values: $r}], name: "` + name + `"}) { series { unit } } }`,
			"variables": map[string]any{"r": json.RawMessage(repeated)},
		})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		if strings.Contains(rec.Body.String(), `"errors"`) || strings.Count(rec.Body.String(), `"unit"`) != 1 {
			t.Errorf("GraphQL %s of web 101 times = %.300s, want its one series", name, rec.Body)
		}
	}
	got := mcpTool(t, h, testToken, "get_metrics", fmt.Sprintf(`{"workspaceId":%q,"resource":%s,"metricTypes":["cpu_usage","http_latency","bandwidth_usage"]}`, ws, repeated)).Body.String()
	if strings.Contains(got, `"isError":true`) || strings.Count(got, `\"resourceId\"`) != 1 {
		t.Errorf("MCP get_metrics of web 101 times = %.300s, want web's answer once", got)
	}
}
