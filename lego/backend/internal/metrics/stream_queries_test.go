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
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func streamNames(qs []StreamQuery) string {
	var names []string
	for _, q := range qs {
		names = append(names, q.Name)
	}
	return strings.Join(names, ",")
}

// TestStreamServiceQueriesAreScopedToTheServiceAndItsKind pins that no read of
// the metrics stream can select another workspace's pods or routers, and that
// HTTP and disk reads exist only for a web service with routers or a disk.
func TestStreamServiceQueriesAreScopedToTheServiceAndItsKind(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}}
	qs := StreamServiceQueries(app, []string{"tea-a-web-x"})
	for _, q := range qs {
		if q.Query == "" {
			continue
		}
		if q.HTTP {
			if !strings.Contains(q.Query, `router=~`) || !strings.Contains(q.Query, "tea-a-web-x") {
				t.Errorf("%s is not scoped to the service's routers: %s", q.Name, q.Query)
			}
		} else if !strings.Contains(q.Query, `namespace="tea-a"`) {
			t.Errorf("%s is not scoped to the workspace's namespace: %s", q.Name, q.Query)
		}
	}
	for _, q := range qs {
		// The network counters live on the pod-level row (container=""), so a
		// container!="" matcher would read nothing (production, w6/m1003 t004).
		if strings.Contains(q.Name, ".network.") && (strings.Contains(q.Query, `container!=""`) || !strings.Contains(q.Query, `interface="eth0"`)) {
			t.Errorf("%s must read the pod-level eth0 row: %s", q.Name, q.Query)
		}
	}
	names := streamNames(qs)
	for _, want := range []string{"cpu.limit", "cpu.time", "memory.limit", "memory.usage", "memory.rss", "memory.cache",
		"network.transmit.bytes", "network.receive.bytes", "http.requests.total", "http.requests.latency"} {
		if !strings.Contains(names, "render.service."+want) {
			t.Errorf("missing %s in %s", want, names)
		}
	}
	if strings.Contains(names, ".disk.") {
		t.Errorf("a service without a disk reads disk metrics: %s", names)
	}
	if got := streamNames(StreamServiceQueries(app, nil)); strings.Contains(got, ".http.") {
		t.Errorf("a service with no routers reads HTTP metrics: %s", got)
	}
	app.Spec.Type = appv1alpha1.TypeBackgroundWorker
	if got := streamNames(StreamServiceQueries(app, []string{"r"})); strings.Contains(got, ".http.") {
		t.Errorf("a worker reads HTTP metrics: %s", got)
	}
	app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "d", MountPath: "/d", SizeGB: 3}
	disk := StreamServiceQueries(app, nil)
	if got := streamNames(disk); !strings.Contains(got, "disk.capacity") || !strings.Contains(got, "disk.usage") {
		t.Errorf("a service with a disk lacks disk metrics: %s", got)
	}
}

// TestStreamServiceQueriesTreatUntypedServiceAsWeb pins that an App without a
// type streams the same HTTP reads as a web service with the same routers.
// The empty type is the legacy spelling of web_service: the operator serves it
// at the public edge (isWebService), the exporter resolves its routers
// (K8sWorkloads), and the charts draw its HTTP series (chartsResource), so the
// stream must not drop them.
func TestStreamServiceQueriesTreatUntypedServiceAsWeb(t *testing.T) {
	web := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}}
	untyped := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec: appv1alpha1.AppSpec{}}
	routers := []string{"tea-a-web-x"}
	if streamNames(StreamServiceQueries(web, routers)) != streamNames(StreamServiceQueries(untyped, routers)) {
		t.Errorf("untyped streams %s, web streams %s",
			streamNames(StreamServiceQueries(untyped, routers)), streamNames(StreamServiceQueries(web, routers)))
	}
	if got := streamNames(StreamServiceQueries(untyped, routers)); !strings.Contains(got, "http.requests.total") {
		t.Errorf("an untyped service with routers reads no HTTP metrics: %s", got)
	}
	if got := streamNames(StreamServiceQueries(untyped, nil)); strings.Contains(got, ".http.") {
		t.Errorf("an untyped service with no routers reads HTTP metrics: %s", got)
	}
}
