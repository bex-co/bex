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
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The replica cluster names the log shipper labels a replica's lines with
// (appv1alpha1.ReadReplicaClusterName).
var (
	replicaA = appv1alpha1.ReadReplicaClusterName("dpg-1", "a")
	replicaB = appv1alpha1.ReadReplicaClusterName("dpg-1", "b")
)

// TestK8sListerListsEachReadReplicaAsItsOwnResource: a read replica's lines
// carry its CNPG cluster's name, and the replica is a resource of its own,
// keyed by its id and named as the metrics stream names it (ADR129 D13).
func TestK8sListerListsEachReadReplicaAsItsOwnResource(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	db := &appv1alpha1.Database{
		ObjectMeta: objectIn("tea-a", "dpg-1", map[string]string{core.LabelServiceName: "main-db"}),
		Spec:       appv1alpha1.DatabaseSpec{ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}}},
	}
	dir, err := K8sLister{Client: client.Reader(fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build())}.Resources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Resource{
		"database/dpg-1":       {ID: "dpg-1", Slug: "main-db", Type: "postgres"},
		"database/" + replicaA: {ID: "dpg-1-ro-a", Slug: "main-db-a", Type: "postgres", Parent: "dpg-1"},
		"database/" + replicaB: {ID: "dpg-1-ro-b", Slug: "main-db-b", Type: "postgres", Parent: "dpg-1"},
	}
	if len(dir["tea-a"]) != len(want) {
		t.Errorf("tea-a = %+v, want %+v", dir["tea-a"], want)
	}
	for key, w := range want {
		if got := dir["tea-a"][key]; got != w {
			t.Errorf("%s = %+v, want %+v", key, got, w)
		}
	}
	for cluster, wantID := range map[string]string{"dpg-1": "dpg-1", replicaA: "dpg-1-ro-a", replicaB: "dpg-1-ro-b", "dpg-1-r-0000000000": "dpg-1"} {
		if r, ok := dir.resource("tea-a", map[string]string{"type": "app", "container": "postgres", "database": cluster}); !ok || r.ID != wantID {
			t.Errorf("a line of cluster %s = %+v (%v), want %s", cluster, r, ok, wantID)
		}
	}
}

// TestK8sListerKeepsARenamedReplicaUnderItsKey (w6/m1160): a replica renamed
// from "a" keeps "a" as its key, so its lines still come from the key's
// cluster and go out under the same id and slug; its new name names nothing.
func TestK8sListerKeepsARenamedReplicaUnderItsKey(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	db := &appv1alpha1.Database{
		ObjectMeta: objectIn("tea-a", "dpg-1", map[string]string{core.LabelServiceName: "main-db"}),
		Spec:       appv1alpha1.DatabaseSpec{ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "Reports EU", Key: "a"}}},
	}
	dir, err := K8sLister{Client: client.Reader(fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build())}.Resources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := dir["tea-a"]["database/"+replicaA], (Resource{ID: "dpg-1-ro-a", Slug: "main-db-a", Type: "postgres", Parent: "dpg-1"}); got != want {
		t.Errorf("renamed replica = %+v, want its key's %+v", got, want)
	}
	if renamed := appv1alpha1.ReadReplicaClusterName("dpg-1", "Reports EU"); dir["tea-a"]["database/"+renamed] != (Resource{}) {
		t.Errorf("the new name keys a resource: %+v", dir["tea-a"])
	}
}

func postgresLine(at time.Time, cluster, msg string) Entry {
	return Entry{Time: at, Line: msg, Labels: map[string]string{"type": "app", "database": cluster, "pod": cluster + "-1", "container": "postgres", "level": "info"}}
}

// TestAReplicasOverrideAppliesToItsLinesOnly: a dropped replica sends nothing
// while its Postgres and its other replica still send; a replica with no
// override of its own follows its Postgres's, and only then the default.
func TestAReplicasOverrideAppliesToItsLinesOnly(t *testing.T) {
	dir := Directory{"tea-a": {
		"database/dpg-1":       {ID: "dpg-1", Slug: "db", Type: "postgres"},
		"database/" + replicaA: {ID: "dpg-1-ro-a", Slug: "db-a", Type: "postgres", Parent: "dpg-1"},
		"database/" + replicaB: {ID: "dpg-1-ro-b", Slug: "db-b", Type: "postgres", Parent: "dpg-1"},
	}}
	src := fakeSource{"tea-a": {
		postgresLine(t0, "dpg-1", "primary"), postgresLine(t0.Add(time.Second), replicaA, "replica-a"), postgresLine(t0.Add(2*time.Second), replicaB, "replica-b"),
	}}
	for _, tc := range []struct {
		name      string
		overrides []store.LogStreamSetting
		toA, toB  []string
	}{
		{"a dropped replica", []store.LogStreamSetting{{WorkspaceID: "tea-a", ResourceID: "dpg-1-ro-a", Setting: "drop"}},
			[]string{"primary", "replica-b"}, nil},
		{"a redirected replica", []store.LogStreamSetting{{WorkspaceID: "tea-a", ResourceID: "dpg-1-ro-b", Setting: "send", Endpoint: "b.example.com:6514"}},
			[]string{"primary", "replica-a"}, []string{"replica-b"}},
		{"a dropped Postgres, one replica sent back to the default", []store.LogStreamSetting{
			{WorkspaceID: "tea-a", ResourceID: "dpg-1", Setting: "drop"},
			{WorkspaceID: "tea-a", ResourceID: "dpg-1-ro-b", Setting: "send", Endpoint: "a.example.com:6514"},
		}, []string{"replica-b"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ca := newTestCert(t)
			ra, rb := newReceiver(t, ca, false), newReceiver(t, ca, false)
			settings := &fakeSettings{}
			settings.set(append([]store.LogStreamSetting{{WorkspaceID: "tea-a", Setting: "send", Endpoint: "a.example.com:6514"}}, tc.overrides...)...)
			f := newForwarder(ca, settings, nil, dir, src,
				map[string]string{"a.example.com:6514": ra.ln.Addr().String(), "b.example.com:6514": rb.ln.Addr().String()}, prometheus.NewRegistry())
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f.Sync(ctx)
			t.Cleanup(f.Stop)
			f.tick(ctx, "tea-a", t0.Add(-time.Second))
			for _, r := range []struct {
				name string
				rec  *receiver
				want []string
			}{{"a", ra, tc.toA}, {"b", rb, tc.toB}} {
				if len(r.want) > 0 {
					r.rec.wait(t, len(r.want))
				}
			}
			time.Sleep(50 * time.Millisecond)
			for _, r := range []struct {
				name string
				rec  *receiver
				want []string
			}{{"a", ra, tc.toA}, {"b", rb, tc.toB}} {
				got := r.rec.lines()
				if len(got) != len(r.want) {
					t.Errorf("receiver %s = %q, want the lines %q", r.name, got, r.want)
					continue
				}
				for i, msg := range r.want {
					if !strings.HasSuffix(got[i], " "+msg) {
						t.Errorf("receiver %s line %d = %q, want %q", r.name, i, got[i], msg)
					}
				}
			}
		})
	}
}

// TestADefaultWithNoEndpointStreamsNothing: Render's provider sets a default
// of `preview` alone, which bex stores with no endpoint (w22/m1041). It plans
// no sender and reads no workspace's lines.
func TestADefaultWithNoEndpointStreamsNothing(t *testing.T) {
	ca := newTestCert(t)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "drop"})
	f := newForwarder(ca, settings, nil, Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}},
		fakeSource{"tea-a": {appLine(t0, "web", "info", "one")}}, map[string]string{}, prometheus.NewRegistry())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	if n, _, _ := f.Health(); n != 0 {
		t.Errorf("a default with no endpoint holds %d senders, want none", n)
	}
	f.mu.RLock()
	_, polling := f.pollers["tea-a"]
	f.mu.RUnlock()
	if polling {
		t.Error("a default with no endpoint reads the workspace's lines")
	}
}
