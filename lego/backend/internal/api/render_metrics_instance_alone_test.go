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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/387: Render's /metrics reads take an instance id as naming its
// resource. Read live 2026-12-24 with the reference account's Render CLI
// login, read-only, on its three running web services (one instance each), a
// suspended one, a static site, a cron job and an older Postgres whose id has
// bex's two parts: a read that names only an instance answers what the read
// of its resource with that instance answers, on cpu, memory, their limits,
// filters/application, disk-usage, disk-capacity and active-connections. Two
// instances of two services answer both, a region beside them is a region
// alone, and an instance of a resource that exists nowhere is that
// resource's 404 once the window and the aggregationMethod hold, the first
// named of two answering.
func TestRenderMetricsReadThatNamesOnlyAnInstanceReadsItsResource(t *testing.T) {
	const (
		ws          = "tea-cli"
		pg          = "dpg-c185th5c2rvvnhbfiltg"
		ts          = "2026-12-24T12:00:00Z"
		past        = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
		regionAlone = "filtering metrics by region requires a project or environment filter"
	)
	service := func(name, typ, tenant string) (*appv1alpha1.App, string) {
		kind := ids.Service
		if typ == appv1alpha1.TypeCronJob {
			kind = ids.CronJob
		}
		id := ids.New(kind)
		app := conformApp(name, id)
		app.Namespace = tenant
		app.Spec.Type = typ
		app.Labels[core.LabelTenant] = tenant
		return app, id
	}
	webA, a := service("web-a", appv1alpha1.TypeWebService, ws)
	webB, b := service("web-b", appv1alpha1.TypeWebService, ws)
	suspended, susp := service("web-s", appv1alpha1.TypeWebService, ws)
	suspended.Spec.Suspended = true
	site, static := service("site", appv1alpha1.TypeStaticSite, ws)
	job, cron := service("job", appv1alpha1.TypeCronJob, ws)
	other, theirs := service("theirs", appv1alpha1.TypeWebService, "tea-other")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pg, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	pod := func(app string) string { return app + "-6f7d9c-x2x7k" }
	instanceOf := func(id, app string) string { return ids.ServiceInstanceIDs(id, []string{pod(app)})[pod(app)] }
	a1, b1 := instanceOf(a, "web-a"), instanceOf(b, "web-b")
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(webA, webB, suspended, site, job, other, db), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": pod(req.App)}, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.2}}}}, nil
		},
		InstanceFilterValues: func(_ context.Context, req metrics.InstanceFilterValuesRequest) ([]string, error) {
			if req.Kind != "" {
				return nil, nil
			}
			return []string{pod(req.Resource)}, nil
		},
	})
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	expect := func(query string, status int, msg string) {
		t.Helper()
		if got, gotMsg, body := read(query); got != status || gotMsg != msg {
			t.Errorf("GET %s = %d %s, want %d %q", query, got, body, status, msg)
		}
	}
	// readsAs pins that query answers 200 with what named answers, and
	// returns it.
	readsAs := func(query, named string) string {
		t.Helper()
		status, _, body := read(query)
		wantStatus, _, want := read(named)
		if status != http.StatusOK || wantStatus != http.StatusOK || body != want {
			t.Errorf("GET %s = %d %s, want 200 as GET %s = %d %s", query, status, body, named, wantStatus, want)
		}
		return body
	}
	instancesOf := func(body string) []string {
		t.Helper()
		var series []struct {
			Labels []struct{ Field, Value string } `json:"labels"`
		}
		if err := json.Unmarshal([]byte(body), &series); err != nil {
			t.Errorf("decode %s: %v", body, err)
			return nil
		}
		var out []string
		for _, s := range series {
			for _, l := range s.Labels {
				if l.Field == "instance" {
					out = append(out, l.Value)
				}
			}
		}
		return out
	}

	for _, path := range []string{
		"cpu", "memory", "cpu-limit", "memory-limit",
		"filters/application", "disk-usage", "disk-capacity", "active-connections",
	} {
		q := path + "?"
		// An instance alone reads its resource with it; two instances of
		// two services both; two of one service that one; an id of no
		// instance of a service, a suspended one, a static site or a cron
		// job none.
		one := readsAs(q+"instance="+a1, q+"resource="+a+"&instance="+a1)
		two := readsAs(q+"instance="+a1+"&instance="+b1, q+"resource="+a+"&resource="+b+"&instance="+a1+"&instance="+b1)
		readsAs(q+"instance="+a1+"&instance="+a+"-abcde", q+"resource="+a+"&instance="+a1+"&instance="+a+"-abcde")
		switch path {
		case "cpu", "memory":
			if got := instancesOf(one); len(got) != 1 || got[0] != a1 {
				t.Errorf("GET %sinstance=%s = %s, want %s's series", q, a1, one, a1)
			}
			if got := instancesOf(two); len(got) != 2 {
				t.Errorf("GET %sinstance=%s&instance=%s = %s, want both series", q, a1, b1, two)
			}
		case "filters/application":
			if want := fmt.Sprintf(`[{"filter":"instance","values":[%q,%q]}]`, a1, b1); two != want {
				t.Errorf("GET %sinstance=%s&instance=%s = %s, want %s", q, a1, b1, two, want)
			}
		case "disk-usage", "disk-capacity", "active-connections":
			if one != "[]" || two != "[]" {
				t.Errorf("GET %sinstance=%s = %s and with %s %s, want [] as a web service with no disk", q, a1, one, b1, two)
			}
		}
		for _, id := range []string{a, susp, static, cron} {
			if status, _, body := read(q + "instance=" + id + "-abcde"); status != http.StatusOK || body != "[]" {
				t.Errorf("GET %sinstance=%s-abcde = %d %s, want 200 []", q, id, status, body)
			}
		}

		// Beside a region, a region alone.
		expect(q+"instance="+a1+"&region=oregon", http.StatusBadRequest, regionAlone)

		// An instance of a resource that exists nowhere is its 404, the
		// first named of two, once the window holds. An id of no instance's
		// shape answers first. One of a resource the caller may not read
		// answers as that resource named does.
		expect(q+"instance=a-b-c", http.StatusNotFound, "not found: a-b")
		expect(q+"instance=a-b-c&instance=x-y-z", http.StatusNotFound, "not found: a-b")
		expect(q+"instance=x-y-z&instance=a-b-c", http.StatusNotFound, "not found: x-y")
		expect(q+"instance="+a1+"&instance=x-y-z", http.StatusNotFound, "not found: x-y")
		gotStatus, _, got := read(q + "instance=" + theirs + "-abcde")
		if wantStatus, _, want := read(q + "resource=" + theirs); gotStatus != wantStatus || got != want || gotStatus < http.StatusBadRequest {
			t.Errorf("GET %sinstance=%s-abcde = %d %s, want its refusal as GET %sresource=%s = %d %s", q, theirs, gotStatus, got, q, theirs, wantStatus, want)
		}
		expect(q+"instance=a-b-c"+past, http.StatusBadRequest, "end time must be after start time")
		expect(q+"instance="+a1+past, http.StatusBadRequest, "end time must be after start time")
		expect(q+"instance=abc", http.StatusBadRequest, "invalid instance id: abc")
		expect(q+"instance=abc"+past, http.StatusBadRequest, "invalid instance id: abc")
		expect(q+"instance=", http.StatusBadRequest, "invalid instance id: ")
		expect(q+"instance="+a1+"&instance=", http.StatusBadRequest, "invalid instance id: ")
		expect(q+"instance=a-b-c&instance=abc", http.StatusBadRequest, "invalid instance id: abc")

		// A Postgres's instance is refused once every other instance's
		// resource is found (w6/371).
		ours := pg + "-abcde"
		expect(q+"instance="+ours, http.StatusBadRequest, "invalid instance ID "+ours)
		expect(q+"instance="+ours+"&instance="+a1, http.StatusBadRequest, "invalid instance ID "+ours)
		expect(q+"instance="+ours+"&instance=a-b-c", http.StatusNotFound, "not found: a-b")
	}
	// Its aggregationMethod answers before the instance's resource's 404.
	expect("cpu?instance=a-b-c&aggregationMethod=XX", http.StatusBadRequest, "CPU does not support aggregation method XX")
	expect("cpu?instance="+a1+"&aggregationMethod=XX", http.StatusBadRequest, "CPU does not support aggregation method XX")
	// Instances alone name their resources however many there are, as
	// Render's do: 33 of one service read as beside it, and 51 of 51
	// services as the read that names the 51 (w6/406; the bytes a read
	// takes, TestRenderMetricsInstanceBytesBound).
	var ofOne, ofMany, many string
	for i := range 33 {
		ofOne += fmt.Sprintf("&instance=%s-ab%03d", a, i)
	}
	for i := range 51 {
		ofMany += fmt.Sprintf("&instance=srv-x%02d-a", i)
		many += fmt.Sprintf("&resource=srv-x%02d", i)
	}
	for _, path := range []string{"cpu", "filters/application", "disk-usage"} {
		readsAs(path+"?"+ofOne[1:], path+"?resource="+a+ofOne)
		gotStatus, _, got := read(path + "?" + ofMany[1:])
		if wantStatus, _, want := read(path + "?" + many[1:] + ofMany); gotStatus != wantStatus || got != want {
			t.Errorf("GET %s?<51 instances of 51 services> = %d %s, want %d %s as with each named", path, gotStatus, got, wantStatus, want)
		}
	}
	// A read whose series have no instance refuses one, alone too, and a
	// read that names nothing is still refused as one.
	for _, path := range []string{"http-requests", "instance-count", "cpu-target", "bandwidth"} {
		expect(path+"?instance="+a1, http.StatusBadRequest, "invalid filter for query name")
	}
	for _, path := range []string{"cpu", "filters/application", "disk-usage"} {
		expect(path, http.StatusBadRequest, "must specify at least one required filter")
	}

	// GraphQL metrics and metricsFilters, whose Render counterpart is the
	// dashboard's, which names the RESOURCE beside an INSTANCE, keep
	// refusing a read of no RESOURCE, PROJECT or ENVIRONMENT in their own
	// words. MCP get_metrics requires resourceId, as Render's tool does.
	for _, query := range []string{
		`{ metrics(query: {filters: [{field: "INSTANCE", values: ["%s"]}], name: "CPU"}) { series { unit } } }`,
		`{ metricsFilters(query: {filters: [{field: "INSTANCE", values: ["%s"]}], outputFilters: ["INSTANCE"]}) { values { field values } } }`,
	} {
		body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(query, a1)})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		if !strings.Contains(rec.Body.String(), "filters must include a RESOURCE, PROJECT, or ENVIRONMENT entry") {
			t.Errorf("GraphQL %s = %s, want the read of no resource refused", query, rec.Body)
		}
	}
	args := fmt.Sprintf(`{"metricTypes":["cpu_usage"],"instance":[%q]}`, a1)
	if body := mcpTool(t, h, testToken, "get_metrics", args).Body.String(); !strings.Contains(body, `"isError":true`) || !strings.Contains(body, "required parameter not present: resourceId") {
		t.Errorf("MCP get_metrics %s = %s, want resourceId required", args, body)
	}
}
