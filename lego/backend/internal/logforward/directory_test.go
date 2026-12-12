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

package logforward

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func objectIn(ws, name string, labels map[string]string) metav1.ObjectMeta {
	l := map[string]string{core.LabelTenant: ws}
	for k, v := range labels {
		l[k] = v
	}
	return metav1.ObjectMeta{Name: name, Namespace: ws, Labels: l}
}

// TestK8sListerStreamsServicesAndDatastoresButNeverStaticSites: Render "does
// not emit logs for static sites" (ADR129 D2), so a static site is not a
// resource a line can belong to, and each type reads as its Render type word.
func TestK8sListerStreamsServicesAndDatastoresButNeverStaticSites(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := func(name, typ string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: objectIn("tea-a", name, map[string]string{core.LabelAppID: "srv-" + name, core.LabelServiceName: "pub-" + name}),
			Spec:       appv1alpha1.AppSpec{Type: typ},
		}
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		app("web", appv1alpha1.TypeWebService), app("legacy", ""), app("pserv", appv1alpha1.TypePrivateService),
		app("worker", appv1alpha1.TypeBackgroundWorker), app("cron", appv1alpha1.TypeCronJob), app("site", appv1alpha1.TypeStaticSite),
		app("carrier", appv1alpha1.TypeBuildSource),
		&appv1alpha1.Database{ObjectMeta: objectIn("tea-a", "dpg-1", map[string]string{core.LabelServiceName: "main-db"})},
		&appv1alpha1.KeyValue{ObjectMeta: objectIn("tea-b", "red-1", nil)},
	).Build()

	dir, err := K8sLister{Client: client.Reader(kube)}.Resources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Resource{
		"app/web": {ID: "srv-web", Slug: "pub-web", Type: "web"}, "app/legacy": {ID: "srv-legacy", Slug: "pub-legacy", Type: "web"},
		"app/pserv": {ID: "srv-pserv", Slug: "pub-pserv", Type: "pserv"}, "app/worker": {ID: "srv-worker", Slug: "pub-worker", Type: "worker"},
		"app/cron": {ID: "srv-cron", Slug: "pub-cron", Type: "cron"}, "database/dpg-1": {ID: "dpg-1", Slug: "main-db", Type: "postgres"},
	}
	if len(dir["tea-a"]) != len(want) {
		t.Errorf("tea-a has %d resources, want %d: %+v", len(dir["tea-a"]), len(want), dir["tea-a"])
	}
	for key, w := range want {
		if got := dir["tea-a"][key]; got != w {
			t.Errorf("%s = %+v, want %+v", key, got, w)
		}
	}
	for _, never := range []string{"app/site", "app/carrier"} {
		if _, ok := dir["tea-a"][never]; ok {
			t.Errorf("%s is a resource a line can belong to", never)
		}
	}
	if got := dir["tea-b"]["keyvalue/red-1"]; got.ID != "red-1" || got.Type != "keyvalue" || got.Slug != "red-1" {
		t.Errorf("tea-b's Key Value = %+v", got)
	}
}

func TestLokiReadsAWorkspaceOldestFirstThroughItsOwnSelector(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[
			{"stream":{"type":"app","app":"web","level":"info"},"values":[["1700000000000000002","second"],["1700000000000000004","fourth"]]},
			{"stream":{"type":"app","app":"api","level":"error"},"values":[["1700000000000000001","first"],["1700000000000000003","third"]]}]}}`))
	}))
	defer srv.Close()
	l := &Loki{Base: srv.URL}
	start := time.Unix(0, 1700000000000000000)
	entries, err := l.Query(context.Background(), "tea-a", start, start.Add(time.Second), 3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("query") != Selector("tea-a") || got.Get("direction") != "forward" || got.Get("limit") != "3" ||
		got.Get("start") != strconv.FormatInt(start.UnixNano(), 10) {
		t.Errorf("query = %v", got)
	}
	var lines []string
	for _, e := range entries {
		lines = append(lines, e.Line)
	}
	if len(lines) != 3 || lines[0] != "first" || lines[1] != "second" || lines[2] != "third" {
		t.Errorf("entries = %v, want the three oldest, merged across streams", lines)
	}
	if entries[0].Labels["app"] != "api" || entries[0].Labels["level"] != "error" {
		t.Errorf("labels = %v", entries[0].Labels)
	}

	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer down.Close()
	if _, err := (&Loki{Base: down.URL}).Query(context.Background(), "tea-a", start, start.Add(time.Second), 3); err == nil {
		t.Error("a failing Loki read reported success")
	}
}

func TestInstanceIsThePodsSuffix(t *testing.T) {
	for pod, want := range map[string]string{"web-7d9f-x7k2p": "x7k2p", "dpg-1-1": "1", "single": "single", "": "0", "trailing-": "trailing-"} {
		if got := instanceOf(pod); got != want {
			t.Errorf("instanceOf(%q) = %q, want %q", pod, got, want)
		}
	}
}
