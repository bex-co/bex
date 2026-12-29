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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func objectIn(ws, name string, labels map[string]string) metav1.ObjectMeta {
	l := map[string]string{core.LabelTenant: ws}
	for k, v := range labels {
		l[k] = v
	}
	return metav1.ObjectMeta{Name: name, Namespace: ws, Labels: l}
}

func kubeWith(objects ...client.Object) client.Reader {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
}

// TestK8sListerStreamsServicesAndDatastoresButNeverStaticSites: Render "does
// not emit logs for static sites" (ADR129 D2), so a static site is not a
// resource a line can belong to, and each type reads as its Render type word.
func TestK8sListerStreamsServicesAndDatastoresButNeverStaticSites(t *testing.T) {
	app := func(name, typ string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: objectIn("tea-a", name, map[string]string{core.LabelAppID: "srv-" + name, core.LabelServiceName: "pub-" + name}),
			Spec:       appv1alpha1.AppSpec{Type: typ},
		}
	}
	kube := kubeWith(
		app("web", appv1alpha1.TypeWebService), app("legacy", ""), app("pserv", appv1alpha1.TypePrivateService),
		app("worker", appv1alpha1.TypeBackgroundWorker), app("cron", appv1alpha1.TypeCronJob), app("site", appv1alpha1.TypeStaticSite),
		app("carrier", appv1alpha1.TypeBuildSource),
		&appv1alpha1.Database{ObjectMeta: objectIn("tea-a", "dpg-1", nil), Spec: appv1alpha1.DatabaseSpec{Name: "main-db"}},
		&appv1alpha1.KeyValue{ObjectMeta: objectIn("tea-b", "red-1", nil), Spec: appv1alpha1.KeyValueSpec{Name: "cache"}},
	)

	dir, err := K8sLister{Client: kube}.Resources(context.Background())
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
	if got, want := dir["tea-b"]["keyvalue/red-1"], (Resource{ID: "red-1", Slug: "cache", Type: "keyvalue"}); got != want {
		t.Errorf("tea-b's Key Value = %+v, want %+v", got, want)
	}
}

// TestADatastoresSlugIsANameAHeaderHoldsWhole: a Postgres or Key Value name is
// a free-form label, and a syslog hostname is printable ASCII with no space.
func TestADatastoresSlugIsANameAHeaderHoldsWhole(t *testing.T) {
	for name, want := range map[string]string{
		"orders-db": "orders-db", "Orders DB": "Orders-DB", "Orders  (EU) v2": "Orders-(EU)-v2",
		"données": "dpg-1", "заказы 2": "dpg-1", "": "dpg-1",
		" ": "dpg-1", " orders ": "orders", "a\nb": "a-b", "a\x1b[31m": "dpg-1",
		strings.Repeat("a", 255): strings.Repeat("a", 255), strings.Repeat("a", 300): "dpg-1",
	} {
		if got := datastoreSlug(name, "dpg-1"); got != want {
			t.Errorf("datastoreSlug(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestADatastoresLinesCarryItsNameAndItsID (w6/474): from the objects as
// bex-api creates them to the bytes each kind of destination receives, a
// Postgres's, a read replica's and a Key Value's line names it by its name, and
// still carries its id.
func TestADatastoresLinesCarryItsNameAndItsID(t *testing.T) {
	const db, kv, key = "dpg-dcnus9pjg4r7cb71flpg", "red-dcnut4hjg4r7cb71flrg", "analytics"
	kube := kubeWith(
		&appv1alpha1.Database{ObjectMeta: objectIn("tea-a", db, nil), Spec: appv1alpha1.DatabaseSpec{
			Name: "orders-db", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "Reports EU", Key: key}},
		}},
		&appv1alpha1.KeyValue{ObjectMeta: objectIn("tea-a", kv, nil), Spec: appv1alpha1.KeyValueSpec{Name: "cache"}},
	)
	src := fakeSource{"tea-a": {
		postgresLine(t0, db, "primary"),
		postgresLine(t0, appv1alpha1.ReadReplicaClusterName(db, key), "replica"),
		{Time: t0, Line: "kv", Labels: map[string]string{"type": "keyvalue", "keyvalue": kv, "pod": kv + "-0", "level": "info"}},
	}}
	// The message id holds 32 characters, so it cuts a read replica's id.
	const cut = db + "-ro-anal"
	for _, tc := range []struct {
		name, endpoint string
		want           []string
	}{
		{"syslog", "a.example.com:6514", []string{
			"<6>1 2026-12-12T10:00:00Z orders-db postgres-1 - " + db + " [tok] primary",
			"<6>1 2026-12-12T10:00:00Z orders-db-analytics postgres-1 - " + cut + " [tok] replica",
			"<6>1 2026-12-12T10:00:00Z cache keyvalue-0 - " + kv + " [tok] kv",
		}},
		{"coralogix", "syslog.eu2.coralogix.com:6514", []string{
			"<6>1 2026-12-12T10:00:00Z orders-db postgres-1 - " + db + ` [coralogix@1 private_key="tok" application_name="orders-db" subsystem_name="postgres"] primary`,
			"<6>1 2026-12-12T10:00:00Z orders-db-analytics postgres-1 - " + cut + ` [coralogix@1 private_key="tok" application_name="orders-db-analytics" subsystem_name="postgres"] replica`,
			"<6>1 2026-12-12T10:00:00Z cache keyvalue-0 - " + kv + ` [coralogix@1 private_key="tok" application_name="cache" subsystem_name="keyvalue"] kv`,
		}},
		// The token is the message id here, so the process id holds the id.
		{"launchdarkly", "syslog.observability.app.launchdarkly.com:34302", []string{
			"<6>1 2026-12-12T10:00:00Z orders-db tok " + db + " tok - primary",
			"<6>1 2026-12-12T10:00:00Z orders-db-analytics tok " + db + "-ro-analytics tok - replica",
			"<6>1 2026-12-12T10:00:00Z cache tok " + kv + " tok - kv",
		}},
		{"loggly", llEndpoint, []string{
			`{"level":"info","log":"primary","render_instance":"` + db + `-1","render_service":"orders-db"}`,
			`{"level":"info","log":"replica","render_instance":"` + db + `-ro-analytics-1","render_service":"orders-db-analytics"}`,
			`{"level":"info","log":"kv","render_instance":"` + kv + `-0","render_service":"cache"}`,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ca := newTestCert(t)
			r := newReceiver(t, ca, false)
			in, httpClient := newIntake(t, ca)
			settings := &fakeSettings{}
			settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: tc.endpoint, HasToken: true})
			f := newForwarder(ca, settings, fakeTokens{logstreams.SecretPath("tea-a", ""): "tok"}, nil, src,
				map[string]string{tc.endpoint: r.ln.Addr().String()}, prometheus.NewRegistry())
			f.Resources, f.HTTP = K8sLister{Client: kube}, httpClient
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f.Sync(ctx)
			t.Cleanup(f.Stop)
			f.tick(ctx, "tea-a", f.readFrom(t0.Add(-time.Second)))
			var got []string
			if providerOf(tc.endpoint) == nil {
				got = r.wait(t, len(tc.want))
			} else {
				in.waitFor(t, "every line", func(reqs []recorded) bool {
					got = nil
					for _, req := range reqs {
						got = append(got, strings.Split(strings.TrimSpace(req.body), "\n")...)
					}
					return len(got) >= len(tc.want)
				})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("received\n %s\nwant\n %s", strings.Join(got, "\n "), strings.Join(tc.want, "\n "))
			}
		})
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

// TestAReplicasSlugFitsAHeaderToo: its Postgres's name may fill a hostname by
// itself, and then the replica's id names it (w6/465).
func TestAReplicasSlugFitsAHeaderToo(t *testing.T) {
	dir, err := K8sLister{Client: kubeWith(&appv1alpha1.Database{
		ObjectMeta: objectIn("tea-a", "dpg-1", nil),
		Spec: appv1alpha1.DatabaseSpec{
			Name: strings.Repeat("a", 255), ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "Reports", Key: "analytics"}},
		},
	})}.Resources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var slugs []string
	for _, r := range dir["tea-a"] {
		slugs = append(slugs, r.Slug)
	}
	slices.Sort(slugs)
	if want := []string{strings.Repeat("a", 255), core.ReadReplicaID("dpg-1", "analytics")}; !slices.Equal(slugs, want) {
		t.Errorf("slugs = %q, want %q", slugs, want)
	}
}
