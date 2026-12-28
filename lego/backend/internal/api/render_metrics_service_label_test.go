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
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/405: Render labels each instance's series of a web service service
// beside instance and resource. Read live 2026-12-25 about 14:10 to 14:20 UTC
// with the reference account's Render CLI login, read-only, on its three
// running web services, its three running cron jobs, its running Postgres and
// the two projects holding them: cpu, memory, cpu-limit and memory-limit
// answer each web service's instance series labelled instance
// (<srv>-<slug>), service (<srv>) and resource (<srv>), named alone or in a
// project, aggregationMethod=NONE too. A cron job's limit series carry
// instance and resource alone, a Postgres's resource alone, and so does
// instance-count; http-requests carries host, resource and statusCode, and
// an AVG, MIN or MAX on cpu or memory answers labels []. The reference
// account runs no private service or background worker, which bex labels as
// it does a web service, the other services that keep their instances
// running. GraphQL keeps the labels Render's dashboard reads.
func TestRenderMetricsLabelAServiceInstanceSeriesWithItsService(t *testing.T) {
	const (
		ws = "tea-cli"
		pg = "dpg-c185th5c2rvvnhbfiltg"
		ts = "2026-12-25T14:00:00Z"
	)
	prj := ids.New(ids.Project)
	var objects []client.Object
	service := func(name, typ string, kind ids.Kind) string {
		id := ids.New(kind)
		app := conformApp(name, id)
		app.Namespace = ws
		app.Spec.Type = typ
		app.Spec.Tier = "standard"
		app.Labels[core.LabelTenant] = ws
		if typ == appv1alpha1.TypeWebService {
			target := int32(60)
			app.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: &target}
		}
		objects = append(objects, app, &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-6f7d9c-x2x7k", Namespace: ws, Labels: map[string]string{core.PodLabelApp: name}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("1"), corev1.ResourceMemory: resource.MustParse("2Gi"),
			}}}}},
		})
		return id
	}
	web := service("web", appv1alpha1.TypeWebService, ids.Service)
	private := service("pserv", appv1alpha1.TypePrivateService, ids.Service)
	worker := service("worker", appv1alpha1.TypeBackgroundWorker, ids.Service)
	cron := service("job", appv1alpha1.TypeCronJob, ids.CronJob)
	// A cron job created before w35/m936 kept its srv- id: its type, not
	// its id, leaves the label out.
	oldCron := service("old-job", appv1alpha1.TypeCronJob, ids.Service)
	objects = append(objects, &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pg, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	})
	point := []metrics.MetricPoint{{Timestamp: ts, Value: 0.2}}
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(objects...), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			if req.Metric == metrics.MetricInstanceCount {
				return []metrics.MetricSeries{{Points: point}}, nil
			}
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.App + "-6f7d9c-x2x7k"}, Points: point}}, nil
		},
		DatastoreResource: func(_ context.Context, req metrics.DatastoreResourceRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Points: point}}, nil
		},
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prj, TenantID: ws, Name: "shop"}},
			services: map[string][]store.ProjectService{prj: {
				{ID: web, Name: "web", Type: appv1alpha1.TypeWebService},
				{ID: cron, Name: "job", Type: appv1alpha1.TypeCronJob},
			}},
		},
	})

	type series struct {
		Labels []struct{ Field, Value string }
	}
	// fields is each series' labels as field=value, sorted, with an
	// instance's slug cut.
	fields := func(answer []series) [][]string {
		out := [][]string{}
		for _, s := range answer {
			got := []string{}
			for _, l := range s.Labels {
				if strings.EqualFold(l.Field, "instance") {
					l.Value = l.Value[:strings.LastIndexByte(l.Value, '-')+1] + "<slug>"
				}
				got = append(got, l.Field+"="+l.Value)
			}
			out = append(out, got)
		}
		return out
	}
	rest := func(query string) [][]string {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var answer []series
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &answer) != nil {
			t.Fatalf("GET %s = %d %s, want 200 and its series", query, rec.Code, rec.Body)
		}
		return fields(answer)
	}
	labelled := func(id string) []string {
		return []string{"instance=" + id + "-<slug>", "resource=" + id, "service=" + id}
	}
	unlabelled := func(id string) []string { return []string{"instance=" + id + "-<slug>", "resource=" + id} }
	expect := func(surface, read string, got, want [][]string) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s %s = %v, want %v", surface, read, got, want)
		}
	}

	instanceReads := []string{"cpu", "memory", "cpu-limit", "memory-limit"}
	for _, path := range instanceReads {
		// A service whose instances keep running, named alone, by its
		// instance alone, with aggregationMethod=NONE: service beside
		// instance and resource.
		for _, id := range []string{web, private, worker} {
			expect("REST", path+" of "+id, rest(path+"?resource="+id), [][]string{labelled(id)})
		}
		expect("REST", path+" of NONE", rest(path+"?resource="+web+"&aggregationMethod=NONE"), [][]string{labelled(web)})
		instance := ids.ServiceInstanceIDs(web, []string{"web-6f7d9c-x2x7k"})["web-6f7d9c-x2x7k"]
		expect("REST", path+" of an instance alone", rest(path+"?instance="+instance), [][]string{labelled(web)})
		// A cron job's, whichever its id, instance and resource alone; a
		// Postgres's its resource alone; in one read, each its own.
		for _, id := range []string{cron, oldCron} {
			expect("REST", path+" of "+id, rest(path+"?resource="+id), [][]string{unlabelled(id)})
		}
		expect("REST", path+" of a service, a cron job and a Postgres", rest(path+"?resource="+web+"&resource="+cron+"&resource="+pg),
			[][]string{labelled(web), unlabelled(cron), {"resource=" + pg}})
		// A project's, each as named alone.
		got := rest(path + "?project=" + prj)
		expect("REST", path+" of a project", got, [][]string{labelled(web), unlabelled(cron)})
	}
	// A collapse names nothing; a read with no instance names no service.
	for _, method := range []string{"AVG", "MIN", "MAX"} {
		for _, path := range []string{"cpu", "memory"} {
			expect("REST", path+" "+method, rest(path+"?resource="+web+"&resource="+private+"&aggregationMethod="+method), [][]string{{}})
		}
	}
	for _, path := range []string{"instance-count", "cpu-target"} {
		expect("REST", path, rest(path+"?resource="+web), [][]string{{"resource=" + web}})
	}

	// MCP get_metrics answers REST's series.
	mcpRead := func(resource string, metricTypes ...string) map[string][][]string {
		t.Helper()
		args, _ := json.Marshal(map[string]any{"resourceId": resource, "metricTypes": metricTypes})
		raw := mcpTool(t, h, testToken, "get_metrics", string(args)).Body.String()
		if i := strings.Index(raw, "{"); i >= 0 {
			raw = raw[i:]
		}
		var rpc struct {
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		var answer struct {
			Metrics []struct {
				Type string
				Data []series
			}
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &rpc); err != nil || rpc.Result.IsError || len(rpc.Result.Content) != 1 ||
			json.Unmarshal([]byte(rpc.Result.Content[0].Text), &answer) != nil {
			t.Fatalf("MCP get_metrics %s = %s, want its metrics", args, raw)
		}
		out := map[string][][]string{}
		for _, m := range answer.Metrics {
			out[m.Type] = fields(m.Data)
		}
		return out
	}
	mcpTypes := []string{"cpu_usage", "memory_usage", "cpu_limit", "memory_limit"}
	for _, id := range []string{web, private, worker, cron, oldCron} {
		want := [][]string{labelled(id)}
		if id == cron || id == oldCron {
			want = [][]string{unlabelled(id)}
		}
		got := mcpRead(id, append(mcpTypes, "instance_count")...)
		for _, metricType := range mcpTypes {
			expect("MCP get_metrics", metricType+" of "+id, got[metricType], want)
		}
		// Render counts no cron job's instances (w6/455).
		count := [][]string{{"resource=" + id}}
		if id == cron || id == oldCron {
			count = [][]string{}
		}
		expect("MCP get_metrics", "instance_count of "+id, got["instance_count"], count)
	}

	// GraphQL keeps the labels the dashboard reads: INSTANCE and RESOURCE.
	for _, name := range []string{"CPU", "MEMORY", "CPU_LIMIT", "MEMORY_LIMIT"} {
		body, _ := json.Marshal(map[string]string{"query": `{ metrics(query: {filters: [{field: "RESOURCE", values: ["` + web + `"]}], name: "` + name + `"}) { series { labels { field value } } } }`})
		rec := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		var gql struct {
			Data struct {
				Metrics struct{ Series []series } `json:"metrics"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &gql); err != nil {
			t.Fatalf("GraphQL metrics %s = %s: %v", name, rec.Body, err)
		}
		expect("GraphQL metrics", name, fields(gql.Data.Metrics.Series), [][]string{{"INSTANCE=" + web + "-<slug>", "RESOURCE=" + web}})
	}
}
