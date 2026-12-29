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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/482: what a /metrics read that names resources by both `resource` and
// `service` answers, read live 2026-12-29 with the reference account's Render
// CLI login, read-only, on two web services and a Postgres of one project, on
// every read below:
//
//   - named alone, the two narrow each other: what both name, `[]` when
//     nothing is;
//   - beside the project or environment that holds them, they add up;
//   - bandwidth and bandwidth-sources answer each `service` value alone, and
//     each value of both beside a project or environment;
//   - filters/path answers one of the two, nearly always the one the query
//     starts to name later, beside a project too.
//
// Every resource named is found first, but on filters/path.
func TestRenderMetricsReadNamingAServiceAndAResource(t *testing.T) {
	const (
		web     = "srv-aaaaaaaaaaaaaaaaaaaa"
		other   = "srv-bbbbbbbbbbbbbbbbbbbb"
		foreign = "srv-cccccccccccccccccccc" // another workspace's
		nowhere = "srv-c185th5c2rvvnhbfiltj"
		prj     = "prj-c185th5c2rvvnhbfilt0"
		evm     = "evm-c185th5c2rvvnhbfilt0"
	)
	now := currentHour().Add(30 * time.Minute)
	one := func(labels map[string]string) ([]metrics.MetricSeries, error) {
		return []metrics.MetricSeries{{Labels: labels, Points: []metrics.MetricPoint{{Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339), Value: 2}}}}, nil
	}
	_, pg := censusDatastore("tea-a", "main", now.Add(-24*time.Hour))
	_, pg2 := censusDatastore("tea-a", "second", now.Add(-24*time.Hour))
	webApp, otherApp := tenantWebApp("tea-a", web, "web"), tenantWebApp("tea-a", other, "other")
	podOf := func(app *appv1alpha1.App, id string) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-6f7d9c-x2x7k", Namespace: app.Namespace, Labels: map[string]string{core.PodLabelApp: app.Name, core.LabelAppID: id}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("2Gi"),
			}}}}},
		}
	}
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(webApp, otherApp, tenantWebApp("tea-b", foreign, "api"), podOf(webApp, web), podOf(otherApp, other), pg, pg2), Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"}, Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return one(map[string]string{"instance": req.App + "-6f7d9c-x2x7k"})
		},
		RequestMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			if req.GroupBy != "" {
				return one(map[string]string{req.GroupBy: "200"})
			}
			return one(map[string]string{})
		},
		DatastoreResource: func(context.Context, metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			return one(nil)
		},
		PostgresGauges: func(context.Context, metrics.PostgresGaugeRequest) ([]metrics.MetricSeries, error) {
			return one(map[string]string{metrics.LabelDatabaseName: "app"})
		},
		DiskUsage:     func(context.Context, metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) { return one(nil) },
		DBConnections: func(context.Context, metrics.DBConnectionsRequest) ([]metrics.MetricSeries, error) { return one(nil) },
		PathFilterSuggestions: func(_ context.Context, req metrics.PathFilterSuggestionsRequest) ([]string, error) {
			return []string{"/" + req.App}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: "tea-a", envProj: map[string]string{evm: prj}, byProject: map[string][]savedsearch.Resource{
		prj: {
			{ID: web, Type: appv1alpha1.TypeWebService, EnvironmentID: evm},
			{ID: other, Type: appv1alpha1.TypeWebService, EnvironmentID: evm},
			{ID: pg.Name, Type: savedsearch.KindPostgres, EnvironmentID: evm},
			{ID: pg2.Name, Type: savedsearch.KindPostgres, EnvironmentID: evm},
		},
	}}

	get := func(read string) (int, string) {
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+read, testToken, "")
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	// answer is what a read answers: each series, instance or path.
	answer := func(read string) []string {
		t.Helper()
		status, body := get(read)
		var entries []json.RawMessage
		if err := json.Unmarshal([]byte(body), &entries); status != http.StatusOK || err != nil {
			t.Errorf("GET %s = %d %s, want its answer", read, status, body)
		}
		out := []string{}
		for _, entry := range entries {
			var filter struct{ Values []json.RawMessage }
			if strings.HasPrefix(read, "filters/application") && json.Unmarshal(entry, &filter) == nil {
				for _, value := range filter.Values {
					out = append(out, string(value))
				}
				continue
			}
			out = append(out, string(entry))
		}
		return out
	}
	refuses := func(read string, status int, message string) {
		t.Helper()
		got, body := get(read)
		var refusal struct{ Message string }
		_ = json.Unmarshal([]byte(body), &refusal)
		if got != status || refusal.Message != message {
			t.Errorf("GET %s = %d %s, want %d %q", read, got, body, status, message)
		}
	}
	// answers pins that a read answers what naming each of ids alone does.
	answers := func(path, query string, ids ...string) {
		t.Helper()
		want := []string{}
		for _, id := range ids {
			want = append(want, answer(path+"resource="+id)...)
		}
		got := answer(path + query)
		if strings.HasPrefix(path, "filters/application") { // it lists its instances sorted
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			t.Errorf("GET %s%s = %v, want what %v answer: %v", path, query, got, ids, want)
		}
	}
	both := func(resources, services string) string {
		var query []string
		for _, id := range strings.Fields(resources) {
			query = append(query, "resource="+id)
		}
		for _, id := range strings.Fields(services) {
			query = append(query, "service="+id)
		}
		return strings.Join(query, "&")
	}

	services, datastores := [2]string{web, other}, [2]string{pg.Name, pg2.Name}
	scopes := []string{"project=" + prj + "&", "environment=" + evm + "&"}
	for path, of := range map[string][2]string{
		"cpu?": services, "memory?": services, "cpu-limit?": services, "memory-limit?": services,
		"http-requests?": services, "http-latency?quantile=0.5&": services, "instance-count?": services, "filters/application?": services,
		"disk-usage?": datastores, "disk-capacity?": datastores, "active-connections?": datastores, "postgres-database-size?": datastores,
	} {
		a, b := of[0], of[1]
		third := pg.Name
		if of == datastores {
			third = web
		}
		if first, second := answer(path+"resource="+a), answer(path+"resource="+b); len(first) == 0 || len(second) == 0 || slices.Equal(first, second) {
			t.Fatalf("%s answers %v and %v, want each its own", path, first, second)
		}
		answers(path, both(a, a), a)
		answers(path, both(a, b))
		answers(path, both(b, a))
		answers(path, both(a+" "+b, a), a)
		answers(path, both(a+" "+b, b), b)
		answers(path, both(a, a+" "+b), a)
		answers(path, both(a+" "+b, b+" "+a), a, b)
		answers(path, both(third, a))
		answers(path, both(a, third))
		answers(path, both(a+" "+third, third), third)
		for _, scope := range scopes {
			answers(path, scope+both(a, a), a)
			answers(path, scope+both(a, b), a, b)
			answers(path, scope+both(b, a), b, a)
			answers(path, scope+both(a+" "+b, a), a, b)
			answers(path, scope+both(third, a), third, a)
			answers(path, scope+both(a, third), a, third)
			refuses(path+scope+both(a, nowhere), http.StatusNotFound, "not found: "+nowhere)
		}
		refuses(path+both(a, nowhere), http.StatusNotFound, "not found: "+nowhere)
		refuses(path+both(nowhere, a), http.StatusNotFound, "not found: "+nowhere)
		refuses(path+both(a, foreign), http.StatusForbidden, "forbidden")
		refuses(path+both(a, b)+"&startTime="+now.Format("2006-01-02T15:04:05Z")+"&endTime="+now.Add(-time.Hour).Format("2006-01-02T15:04:05Z"), http.StatusBadRequest, "end time must be after start time")
	}
	// A Postgres with no read replica has no lag, whichever names it.
	for _, query := range []string{"service=" + pg.Name, both(pg.Name, pg.Name), both(pg.Name, pg2.Name)} {
		answers("replication-lag?", query)
	}
	// A service named by its name, bex's own form, is the one its id names.
	for _, path := range []string{"cpu?", "http-requests?", "filters/application?"} {
		answers(path, both("web", web), web)
		answers(path, both(web+" "+other, "web"), web)
	}
	// A breakdown adds up what the read is of, and its arguments are judged
	// though it is of nothing.
	answers("http-requests?aggregateBy=statusCode&", both(web+" "+other, web), web)
	answers("cpu?aggregationMethod=AVG&", both(web, other))
	refuses("cpu?aggregationMethod=NOPE&"+both(web, other), http.StatusBadRequest, "CPU does not support aggregation method NOPE")
	refuses("cpu?instance=bogus&"+both(web, other), http.StatusBadRequest, "invalid instance id: bogus")
	refuses("cpu?instance="+nowhere+"-abcde&"+both(web, other), http.StatusNotFound, "not found: "+nowhere)
	refuses("http-latency?"+both(web, other), http.StatusBadRequest, "required parameter [quantile] not present")

	for _, path := range []string{"bandwidth?", "bandwidth-sources?"} {
		answers(path, both(web, web), web)
		answers(path, both(web, other), other)
		answers(path, both(web+" "+other, web), web)
		answers(path, both(web, other+" "+web), other, web)
		answers(path, both(pg.Name, web), web)
		refuses(path+both(web, nowhere), http.StatusNotFound, "not found: "+nowhere)
		refuses(path+both(nowhere, web), http.StatusNotFound, "not found: "+nowhere)
		for _, scope := range scopes {
			answers(path, scope+both(web, web), web, web)
			answers(path, scope+both(web, other), web, other)
			answers(path, scope+both(web+" "+other, web), web, other, web)
		}
	}
	answers("bandwidth-sources?", both(web, pg.Name))
	answers("bandwidth-sources?", scopes[0]+both(pg.Name, web), web)
	refuses("bandwidth?"+both(web, pg.Name), http.StatusNotFound, "not found: service: "+pg.Name)
	refuses("bandwidth?"+scopes[0]+both(pg.Name, web), http.StatusNotFound, "not found: "+pg.Name)
	refuses("bandwidth?"+scopes[1]+"resource="+pg.Name, http.StatusNotFound, "not found: "+pg.Name)

	for _, scope := range append(scopes, "") {
		missing := "not found"
		if scope != "" {
			missing += ": " + nowhere
		}
		answers("filters/path?", scope+"resource="+web+"&service="+other, other)
		answers("filters/path?", scope+"service="+other+"&resource="+web, web)
		answers("filters/path?", scope+"service="+web+"&resource="+web+"&service="+other, web)
		answers("filters/path?", scope+"resource="+nowhere+"&service="+web, web)
		answers("filters/path?", scope+"resource=&service="+web, web)
		refuses("filters/path?"+scope+"resource="+web+"&service="+nowhere, http.StatusNotFound, missing)
	}
}
