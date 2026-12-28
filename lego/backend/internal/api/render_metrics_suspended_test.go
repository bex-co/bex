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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/479: a suspended service's instance-count, read live 2026-12-28 with the
// reference account's Render CLI login, read-only, on web services suspended
// for days and months: one series labelled resource alone, 0 at each step it
// is suspended through and its instances at each step it ran, alone, beside a
// running one and in their project's read. The account has no private service
// or worker, which bex answers as a web service.
//
// The source is production's, over a Prometheus that holds each service's pods
// and answers what a query asks of them. TestInstanceCountOnPrometheus
// evaluates the query itself.
func TestRenderMetricsCountASuspendedServicesInstances(t *testing.T) {
	const (
		web     = "srv-aaaaaaaaaaaaaaaaaaaa"
		stopped = "srv-bbbbbbbbbbbbbbbbbbbb" // suspended 40 minutes ago
		asleep  = "srv-cccccccccccccccccccc" // suspended long ago
		young   = "srv-dddddddddddddddddddd" // created and suspended 20 minutes ago
		private = "srv-eeeeeeeeeeeeeeeeeeee" // suspended long ago
		worker  = "srv-ffffffffffffffffffff" // suspended long ago
		cron    = "crn-dddddddddddddddddddd"
		prj     = "prj-c185th5c2rvvnhbfilt0"
	)
	now := currentHour()
	service := func(id, name, typ string, suspended bool, age time.Duration) *appv1alpha1.App {
		app := tenantWebApp("tea-a", id, name)
		app.Spec.Type, app.Spec.Suspended = typ, suspended
		app.CreationTimestamp.Time = now.Add(-age)
		return app
	}
	const day = 24 * time.Hour
	apps := []*appv1alpha1.App{
		service(web, "web", appv1alpha1.TypeWebService, false, day),
		service(stopped, "stopped", appv1alpha1.TypeWebService, true, day),
		service(asleep, "asleep", appv1alpha1.TypeWebService, true, day),
		service(young, "young", appv1alpha1.TypeWebService, true, 20*time.Minute),
		service(private, "private", appv1alpha1.TypePrivateService, true, day),
		service(worker, "worker", appv1alpha1.TypeBackgroundWorker, true, day),
		service(cron, "job", appv1alpha1.TypeCronJob, false, day),
	}
	// How long ago each step is, and how many of a service's pods report in it.
	steps := []time.Duration{50 * time.Minute, 30 * time.Minute, 10 * time.Minute}
	reported := map[string][]int{"web": {1, 1, 1}, "stopped": {2, 0, 0}, "job": {0, 1, 0}}
	// away is the step whose nodes no one scraped.
	away := -1
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.FormValue("query")
		i := slices.IndexFunc(apps, func(a *appv1alpha1.App) bool { return strings.Contains(query, `pod=~"`+a.Name+`-`) })
		if i < 0 {
			t.Errorf("Prometheus was asked %s, want one service's pods", query)
			return
		}
		pods, zero := reported[strings.TrimPrefix(apps[i].Name, "tea-a-")], strings.Contains(query, ` or 0 * (min(max_over_time(up{job="kubernetes-cadvisor"}`)
		var values []string
		for step, ago := range steps {
			switch {
			case step == away:
			case pods != nil && pods[step] > 0:
				values = append(values, fmt.Sprintf(`[%d,"%d"]`, now.Add(-ago).Unix(), pods[step]))
			case zero:
				values = append(values, fmt.Sprintf(`[%d,"0"]`, now.Add(-ago).Unix()))
			}
		}
		var series string
		if len(values) > 0 {
			series = `{"metric":{},"values":[` + strings.Join(values, ",") + `]}`
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[%s]}}`, series)
	}))
	defer prom.Close()

	base := &core.Base{
		Client:    fakeClient(apps[0], apps[1], apps[2], apps[3], apps[4], apps[5], apps[6]),
		Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a"},
		Clock:     func() time.Time { return now },
		Plans:     proPlan(),
	}
	h, srv := serverWith(t, base, Deps{ResourceMetricsRange: metrics.NewPrometheusResourceSource(prom.URL, nil)})
	var held []savedsearch.Resource
	for _, app := range apps {
		held = append(held, savedsearch.Resource{ID: app.Labels[core.LabelAppID], Type: app.Spec.Type})
	}
	srv.Metrics.Projects = &round9Projects{workspace: "tea-a", byProject: map[string][]savedsearch.Resource{prj: held}}

	type restSeries []struct {
		Labels []struct{ Field, Value string }
		Values []struct {
			Timestamp time.Time
			Value     float64
		}
		Unit string
	}
	// line is a service's series: its steps, in minutes ago, and their counts.
	lines := func(series restSeries) []string {
		out := []string{}
		for _, s := range series {
			if len(s.Labels) != 1 || s.Labels[0].Field != "resource" || s.Unit != "unitless" {
				t.Errorf("series %+v, want the resource label alone and unitless", s)
				continue
			}
			line := s.Labels[0].Value
			for _, v := range s.Values {
				line += fmt.Sprintf(" %.0fm:%g", now.Sub(v.Timestamp).Minutes(), v.Value)
			}
			out = append(out, line)
		}
		return out
	}
	counts := func(query string, want ...string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/instance-count?"+query, testToken, "")
		var series restSeries
		if err := json.Unmarshal(rec.Body.Bytes(), &series); rec.Code != http.StatusOK || err != nil {
			t.Errorf("instance-count?%s = %d %s, want its series", query, rec.Code, rec.Body)
			return
		}
		if got := lines(series); !slices.Equal(got, want) {
			t.Errorf("instance-count?%s = %q, want %q", query, got, want)
		}
	}
	const (
		one  = " 50m:1 30m:1 10m:1"
		zero = " 50m:0 30m:0 10m:0"
	)
	counts("resource="+web, web+one)
	counts("resource="+stopped, stopped+" 50m:2 30m:0 10m:0")
	counts("resource="+asleep, asleep+zero)
	counts("service="+asleep, asleep+zero)
	counts("resource="+young, young+" 10m:0")
	counts("resource="+private, private+zero)
	counts("resource="+worker, worker+zero)
	counts("resource=" + cron)
	counts("resource="+web+"&resource="+asleep, web+one, asleep+zero)
	counts("project="+prj, web+one, stopped+" 50m:2 30m:0 10m:0", asleep+zero, young+" 10m:0", private+zero, worker+zero)

	// MCP get_metrics relays REST's array.
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true})
	failed, body := callResult(t, cs, "get_metrics", map[string]any{"resourceId": asleep, "metricTypes": []string{"instance_count"}})
	var relayed struct{ Metrics []struct{ Data restSeries } }
	if err := json.Unmarshal([]byte(body), &relayed); failed || err != nil || len(relayed.Metrics) != 1 {
		t.Errorf("get_metrics = isError %v %s, want its metric", failed, body)
	} else if got := lines(relayed.Metrics[0].Data); !slices.Equal(got, []string{asleep + zero}) {
		t.Errorf("get_metrics = %q, want %q", got, asleep+zero)
	}

	// GraphQL INSTANCES, which the dashboard's Total Instances draws, counts
	// alike, and keeps a cron job's runs, which are no line at 0 between them.
	charts := func(id, want string) {
		t.Helper()
		query, _ := json.Marshal(map[string]string{"query": `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + id + `"]}], name: "INSTANCES"}) { series { values { value } } } }`})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(query))
		if got := strings.TrimSpace(rec.Body.String()); got != `{"data":{"metrics":{"series":[`+want+`]}}}` {
			t.Errorf("GraphQL INSTANCES of %s = %s, want %s", id, got, want)
		}
	}
	charts(stopped, `{"values":[{"value":2},{"value":0},{"value":0}]}`)
	charts(asleep, `{"values":[{"value":0},{"value":0},{"value":0}]}`)
	charts(cron, `{"values":[{"value":1}]}`)

	// Where the monitoring was away the count is a gap, whatever ran.
	away = 1
	counts("resource="+web, web+" 50m:1 10m:1")
	counts("resource="+asleep, asleep+" 50m:0 10m:0")
	charts(asleep, `{"values":[{"value":0},{"value":0}]}`)
}
