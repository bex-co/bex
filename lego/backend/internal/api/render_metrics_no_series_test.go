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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/455: what a /metrics read answers for a resource its metric has no
// series for. Read live 2026-12-27 and 2026-12-28 with the reference
// account's Render CLI login, read-only, on a running and a suspended
// Postgres, running and suspended cron jobs, static sites, a running web
// service and the project holding one of each:
//
//   - a Postgres has no requests, response times, autoscaling targets, status
//     codes or hosts: 200 `[]`, whatever valid filters the read carries, and a
//     service beside it keeps its own;
//   - its instance-count is a series labelled resource alone, 1 while it runs
//     and 0 while it is suspended, in its project's read too, and a cron job
//     and a static site have none;
//   - filters/path finds no cron job, as no Postgres: `not found`, and
//     `not found: <id>` beside the project or environment that holds it;
//   - filters/path reads one of `resource` and `service` alone when both are
//     sent, the one the query starts to name later (w6/482).
//
// The account has no Key Value, which bex answers as a Postgres.
func TestRenderMetricsReadsOfAResourceWithNoSeries(t *testing.T) {
	const (
		web     = "srv-aaaaaaaaaaaaaaaaaaaa" // tea-a's
		site    = "srv-dddddddddddddddddddd" // tea-a's static site
		cron    = "crn-dddddddddddddddddddd" // tea-a's
		oldCron = "srv-eeeeeeeeeeeeeeeeeeee" // tea-a's cron job from before w35/m936
		outside = "crn-eeeeeeeeeeeeeeeeeeee" // tea-a's, in no project
		other   = "srv-cccccccccccccccccccc" // tea-c's, whose member the caller is too
		foreign = "srv-bbbbbbbbbbbbbbbbbbbb" // tea-b's, whose member the caller is not
		nowhere = "srv-c185th5c2rvvnhbfiltj"
		prj     = "prj-c185th5c2rvvnhbfilt0"
		evm     = "evm-c185th5c2rvvnhbfilt0"
		key     = "key-a" // an API key of tea-a the caller made
	)
	now := currentHour()
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	kv, pg := censusDatastore("tea-a", "main", now.Add(-24*time.Hour))
	_, asleep := censusDatastore("tea-a", "asleep", now.Add(-24*time.Hour))
	asleep.Spec.Suspended = true
	// Made half an hour ago, inside the hour a read covers.
	_, young := censusDatastore("tea-a", "young", now.Add(-30*time.Minute))
	service := func(tenant, id, name, typ string) *appv1alpha1.App {
		app := tenantWebApp(tenant, id, name)
		app.Spec.Type = typ
		return app
	}
	var (
		mu    sync.Mutex
		asked []string // the apps whose paths the log store was read for
	)
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(pg, asleep, young, kv,
			service("tea-a", web, "web", appv1alpha1.TypeWebService),
			service("tea-a", site, "site", appv1alpha1.TypeStaticSite),
			service("tea-a", cron, "job", appv1alpha1.TypeCronJob),
			service("tea-a", oldCron, "old-job", appv1alpha1.TypeCronJob),
			service("tea-a", outside, "outside", appv1alpha1.TypeCronJob),
			service("tea-c", other, "api", appv1alpha1.TypeWebService),
			service("tea-b", foreign, "api", appv1alpha1.TypeWebService)),
		Namespace:   "default",
		Workspace:   coretest.Members{"client-1": {"tea-a", "tea-c"}, key: {"tea-a"}},
		KeyCreators: coretest.KeyCreators{key: "client-1"},
		KeyGrants:   &grantStore{grants: map[string]core.KeyGrant{key: core.AllKeyGrant()}},
		Clock:       func() time.Time { return now },
		Plans:       proPlan(),
	}, Deps{
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Points: []metrics.MetricPoint{{Timestamp: ago(10 * time.Minute), Value: 2}}}}, nil
		},
		RequestMetrics: func(context.Context, metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Points: []metrics.MetricPoint{{Timestamp: ago(10 * time.Minute), Value: 7}}}}, nil
		},
		// How many instances of the datastore run, as Prometheus answers it.
		DatastoreResource: func(_ context.Context, req metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			if req.Metric != metrics.MetricInstanceCount || req.Namespace != "default" {
				t.Errorf("a datastore read of %+v, want its instance count alone", req)
			}
			running := 1.0
			if req.Resource == asleep.Name {
				running = 0
			}
			return []metrics.MetricSeries{{Points: []metrics.MetricPoint{{Timestamp: ago(40 * time.Minute)}, {Timestamp: ago(10 * time.Minute), Value: running}}}}, nil
		},
		HTTPFilterValues: func(_ context.Context, req metrics.HTTPFilterValuesRequest) (metrics.HTTPFilterValues, error) {
			if core.IsDatastoreResource(req.App) {
				t.Errorf("the request logs were read for the datastore %s", req.App)
			}
			if !strings.HasSuffix(req.App, "web") {
				return metrics.HTTPFilterValues{}, nil
			}
			return metrics.HTTPFilterValues{Hosts: []string{"web.example.com"}, StatusCodes: []string{"200"}}, nil
		},
		PathFilterSuggestions: func(_ context.Context, req metrics.PathFilterSuggestionsRequest) ([]string, error) {
			mu.Lock()
			defer mu.Unlock()
			asked = append(asked, req.App)
			if !strings.HasSuffix(req.App, "web") {
				return nil, nil
			}
			return []string{"/dash/*"}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: "tea-a", envProj: map[string]string{evm: prj}, byProject: map[string][]savedsearch.Resource{
		prj: {
			{ID: pg.Name, Type: savedsearch.KindPostgres, EnvironmentID: evm},
			{ID: kv.Name, Type: savedsearch.KindKeyValue, EnvironmentID: evm},
			{ID: web, Type: appv1alpha1.TypeWebService, EnvironmentID: evm},
			{ID: site, Type: appv1alpha1.TypeStaticSite, EnvironmentID: evm},
			{ID: cron, Type: appv1alpha1.TypeCronJob, EnvironmentID: evm},
		},
	}}

	get := func(query string) (int, string) {
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	answers := func(query, want string) {
		t.Helper()
		if code, body := get(query); code != http.StatusOK || body != want {
			t.Errorf("GET /v1/metrics/%s = %d %s, want 200 %s", query, code, body, want)
		}
	}
	refuses := func(query string, status int, msg string) {
		t.Helper()
		code, body := get(query)
		var answer struct{ Message string }
		_ = json.Unmarshal([]byte(body), &answer)
		if code != status || answer.Message != msg {
			t.Errorf("GET /v1/metrics/%s = %d %s, want %d %q", query, code, body, status, msg)
		}
	}
	// counts reads an instance-count: each series' labels and values.
	counts := func(query string, want ...string) {
		t.Helper()
		code, body := get(query)
		var series []struct {
			Labels []struct{ Field, Value string }
			Values []struct{ Value float64 }
		}
		if err := json.Unmarshal([]byte(body), &series); code != http.StatusOK || err != nil {
			t.Errorf("GET /v1/metrics/%s = %d %s, want its series", query, code, body)
			return
		}
		got := []string{}
		for _, s := range series {
			var line string
			for _, l := range s.Labels {
				line += l.Field + "=" + l.Value
			}
			for _, v := range s.Values {
				line += fmt.Sprintf(" %g", v.Value)
			}
			got = append(got, line)
		}
		if !slices.Equal(got, want) {
			t.Errorf("GET /v1/metrics/%s = %q, want %q", query, got, want)
		}
	}

	// A Postgres's requests, response times and targets, whatever it is
	// doing, and with every valid filter; an argument it refuses it refuses
	// of a service too.
	inverted := "&startTime=" + now.Format("2006-01-02T15:04:05Z") + "&endTime=" + now.Add(-time.Hour).Format("2006-01-02T15:04:05Z")
	for _, id := range []string{pg.Name, asleep.Name, kv.Name} {
		for _, path := range []string{"http-requests?", "http-latency?quantile=0.5&", "cpu-target?", "memory-target?"} {
			answers(path+"resource="+id, "[]")
			answers(path+"service="+id, "[]")
			refuses(path+"resource="+id+inverted, http.StatusBadRequest, "end time must be after start time")
			refuses(path+"resource="+id+"&resource="+nowhere, http.StatusNotFound, "not found: "+nowhere)
			refuses(path+"resource="+id+"&instance="+web+"-abcde", http.StatusBadRequest, "invalid filter for query name")
		}
		answers("http-requests?resource="+id+"&statusCode=200&aggregateBy=host&host=example.com&path=/x", "[]")
		answers("http-latency?quantile=0.5&quantile=0.9&resource="+id+"&statusCode=200", "[]")
		refuses("http-latency?resource="+id, http.StatusBadRequest, "required parameter [quantile] not present")
		refuses("http-requests?resource="+id+"&aggregationMethod=NOPE", http.StatusBadRequest, "HTTP_REQUESTS does not support aggregation method NOPE")

		answers("filters/http?service="+id, "[]")
		answers("filters/http?service="+id+"&statusCode=200&host=example.com", "[]")
		answers("filters/http?service="+id+"&service="+web, `[{"filter":"statusCode","values":["200"]},{"filter":"host","values":["web.example.com"]}]`)
		refuses("filters/http?service="+id+inverted, http.StatusBadRequest, "end time must be after start time")
		refuses("filters/http?service="+id+"&service="+nowhere, http.StatusNotFound, "not found: "+nowhere)
	}
	answers("http-requests?project="+prj+"&resource="+pg.Name, "[]")
	answers("filters/http?project="+prj+"&service="+pg.Name, "[]")
	for _, id := range []string{cron, oldCron, site} {
		answers("filters/http?service="+id, "[]")
	}
	counts("http-requests?resource="+pg.Name+"&resource="+web, "resource="+web+" 7")

	// Its instance count, from its creation on, beside a service's and in its
	// project's; none of a cron job's or a static site's.
	counts("instance-count?resource="+pg.Name, "resource="+pg.Name+" 0 1")
	counts("instance-count?resource="+asleep.Name, "resource="+asleep.Name+" 0 0")
	counts("instance-count?resource="+young.Name, "resource="+young.Name+" 1")
	counts("instance-count?resource="+kv.Name, "resource="+kv.Name+" 0 1")
	for _, id := range []string{cron, oldCron, site} {
		counts("instance-count?resource=" + id)
		refuses("instance-count?resource="+id+inverted, http.StatusBadRequest, "end time must be after start time")
		refuses("instance-count?resource="+id+"&resource="+nowhere, http.StatusNotFound, "not found: "+nowhere)
		refuses("instance-count?resource="+id+"&aggregationMethod=NOPE", http.StatusBadRequest, "INSTANCES does not support aggregation method NOPE")
	}
	counts("instance-count?resource="+pg.Name+"&resource="+web+"&resource="+cron+"&resource="+site, "resource="+pg.Name+" 0 1", "resource="+web+" 2")
	for _, scope := range []string{"project=" + prj, "environment=" + evm} {
		counts("instance-count?"+scope, "resource="+pg.Name+" 0 1", "resource="+kv.Name+" 0 1", "resource="+web+" 2")
		counts("instance-count?"+scope+"&resource="+pg.Name, "resource="+pg.Name+" 0 1")
		counts("instance-count?" + scope + "&resource=" + cron)
	}
	refuses("instance-count?resource="+pg.Name+inverted, http.StatusBadRequest, "end time must be after start time")
	refuses("instance-count?resource="+pg.Name+"&instance="+pg.Name+"-abcde", http.StatusBadRequest, "invalid filter for query name")

	// filters/path finds no cron job.
	paths := `["/dash/*"]`
	answers("filters/path?resource="+web, paths)
	answers("filters/path?resource="+site, "[]")
	for _, id := range []string{cron, oldCron, outside, pg.Name, kv.Name} {
		refuses("filters/path?resource="+id, http.StatusNotFound, "not found")
		refuses("filters/path?service="+id, http.StatusNotFound, "not found")
		refuses("filters/path?resource="+web+"&resource="+id, http.StatusNotFound, "not found")
		refuses("filters/path?resource="+other+"&resource="+id, http.StatusNotFound, "not found")
		refuses("filters/path?resource="+id+"&statusCode=bogus", http.StatusNotFound, "not found")
		for _, scope := range []string{"project=" + prj, "environment=" + evm} {
			refuses("filters/path?"+scope+"&resource="+id, http.StatusNotFound, "not found: "+id)
			refuses("filters/path?"+scope+"&resource="+web+"&resource="+id+"&resource="+nowhere, http.StatusNotFound, "not found: "+id)
			refuses("filters/path?"+scope+"&resource="+nowhere+"&resource="+id, http.StatusNotFound, "not found: "+nowhere)
			refuses("filters/path?"+scope+"&region=frankfurt&resource="+id, http.StatusNotFound, "not found: "+id)
		}
	}
	answers("filters/path?project="+prj, paths)
	answers("filters/path?project="+prj+"&resource="+web, paths)

	// It reads no service named before a resource: one of nothing, one the
	// caller may read and one they may not answer the same bytes, and the log
	// store is read for the resource alone.
	mu.Lock()
	asked = nil
	mu.Unlock()
	for _, id := range []string{nowhere, foreign, other, site, cron, pg.Name, ""} {
		answers("filters/path?service="+id+"&resource="+web, paths)
		answers("filters/path?project="+prj+"&service="+id+"&resource="+web, paths)
		refuses("filters/path?service="+id+"&resource="+nowhere, http.StatusNotFound, "not found")
		refuses("filters/path?service="+id+"&resource=", http.StatusNotFound, "not found")
		refuses("filters/path?service="+id+"&resource="+foreign, http.StatusForbidden, "forbidden")
	}
	refuses("filters/path?service="+web+"&resource="+cron, http.StatusNotFound, "not found")
	refuses("filters/path?project="+prj+"&service="+web+"&resource=", http.StatusNotFound, "not found: ")
	refuses("filters/path?project="+prj+"&service="+web+"&resource="+foreign, http.StatusNotFound, "not found: "+foreign)
	mu.Lock()
	if slices.ContainsFunc(asked, func(app string) bool { return app != core.CRName("tea-a", "web") }) {
		t.Errorf("the log store was read for %v, want the resource named alone", asked)
	}
	mu.Unlock()
	keyID := core.Identity{Subject: key, ClientID: key, Method: core.MethodOAuth2}
	if status, _ := restAs(t, srv, keyID, http.MethodGet, "/v1/metrics/filters/path?service="+web+"&resource="+other, ""); status != http.StatusForbidden {
		t.Errorf("an API key's read of another workspace's resource after a service of its own = %d, want 403", status)
	}
	// Every other read takes both.
	refuses("cpu?service="+nowhere+"&resource="+web, http.StatusNotFound, "not found: "+nowhere)
	refuses("filters/application?service="+nowhere+"&resource="+web, http.StatusNotFound, "not found: "+nowhere)

	// MCP get_metrics relays REST's answers, as Render's server does, and
	// GraphQL keeps its own.
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true})
	args := map[string]any{"resourceId": pg.Name, "metricTypes": []string{"http_request_count", "http_latency", "cpu_target", "memory_target", "instance_count"}}
	failed, got := callResult(t, cs, "get_metrics", args)
	var relayed struct {
		Metrics []struct {
			Type string
			Data []json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(got), &relayed); failed || err != nil || len(relayed.Metrics) != 5 {
		t.Fatalf("get_metrics of a Postgres = isError %v %s, want its five metrics", failed, got)
	}
	for i, m := range relayed.Metrics {
		want := 0
		if m.Type == "instance_count" {
			want = 1
		}
		if m.Data == nil || len(m.Data) != want {
			t.Errorf("get_metrics' metric %d of a Postgres = %+v, want %d series", i, m, want)
		}
	}
	args = map[string]any{"resourceId": cron, "metricTypes": []string{"instance_count"}}
	if failed, got := callResult(t, cs, "get_metrics", args); failed || !strings.Contains(got, `"data":[]`) {
		t.Errorf("get_metrics of a cron job = isError %v %s, want no series", failed, got)
	}
	for query, want := range map[string]string{
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + pg.Name + `"]}], name: "HTTP_REQUESTS"}) { series { unit } } }`:           "is not served for Postgres " + pg.Name,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + pg.Name + `"]}], name: "INSTANCES"}) { series { unit } } }`:               "is not served for Postgres " + pg.Name,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ["` + pg.Name + `"]}], outputFilters: ["HOST"]}) { values { field } } }`: "HTTP filters apply to services, not Postgres " + pg.Name,
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + cron + `"]}], name: "INSTANCES"}) { series { unit } } }`:                  `"series":[{`,
		`{ metricsPathFilterSuggestions(query: {serviceIDs: ["` + cron + `"]}) { paths } }`:                                                      `"paths":[]`,
	} {
		body, _ := json.Marshal(map[string]string{"query": query})
		if got := do(t, h, http.MethodPost, "/graphql", testToken, string(body)).Body.String(); !strings.Contains(got, want) {
			t.Errorf("GraphQL %s = %s, want %q", query, got, want)
		}
	}
}
