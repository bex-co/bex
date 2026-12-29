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

package sniproxy

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"

	"github.com/bex-co/bex/lego/operator/internal/pintest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestTheViewsReadTheCRDContract (w6/150): every field a routing view decodes
// is a field of the CRD, at the same JSON path and of the same kind. A routed
// field renamed or retyped in lego/types/v1alpha1 fails here until the view
// follows it, and that change then rolls the proxies, as it must.
func TestTheViewsReadTheCRDContract(t *testing.T) {
	if GroupVersion != appv1alpha1.SchemeGroupVersion {
		t.Errorf("GroupVersion = %v, want the CRDs' %v", GroupVersion, appv1alpha1.SchemeGroupVersion)
	}
	if tenantLabel != appv1alpha1.LabelTenant {
		t.Errorf("tenantLabel = %q, want %q", tenantLabel, appv1alpha1.LabelTenant)
	}
	for _, pair := range []struct{ view, crd any }{
		{KeyValue{}, appv1alpha1.KeyValue{}},
		{KeyValueList{}, appv1alpha1.KeyValueList{}},
		{Database{}, appv1alpha1.Database{}},
		{DatabaseList{}, appv1alpha1.DatabaseList{}},
	} {
		view, crd := reflect.TypeOf(pair.view), reflect.TypeOf(pair.crd)
		if view.Name() != crd.Name() {
			t.Errorf("view %s registers kind %q, the CRD's is %q", view, view.Name(), crd.Name())
		}
		for _, problem := range pintest.Mismatches(view.Name(), view, crd) {
			t.Error(problem)
		}
	}
}

// TestTheViewsDecodeWhatTheAPIServerSends: a CRD object as the API server
// sends it, with fields no proxy reads set too, decodes through the proxy's
// scheme into exactly the routed fields.
func TestTheViewsDecodeWhatTheAPIServerSends(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	decoder := serializer.NewCodecFactory(scheme).UniversalDeserializer()
	decode := func(t *testing.T, sent runtime.Object, into runtime.Object) {
		t.Helper()
		raw, err := json.Marshal(sent)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := decoder.Decode(raw, nil, into); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}
	meta := metav1.ObjectMeta{Name: "red-d4abcdefghijklmnopqr", Namespace: "ws-a", Labels: map[string]string{"a": "b"}}
	own := []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}

	t.Run("KeyValue", func(t *testing.T) {
		var got KeyValue
		decode(t, &appv1alpha1.KeyValue{
			TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "KeyValue"},
			ObjectMeta: meta,
			Spec: appv1alpha1.KeyValueSpec{
				Name: "cache", Plan: "starter", Public: true, InternalAuth: true, MaxmemoryPolicy: "noeviction",
				IPAllowList: own, EnvironmentIPAllowList: []string{"198.51.100.0/24"},
				WorkspaceIPAllowList: []string{"192.0.2.0/24"},
			},
			Status: appv1alpha1.KeyValueStatus{ExternalHost: "red-x.kv.example", Username: "default", Phase: "Running"},
		}, &got)
		want := KeyValue{
			TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "KeyValue"},
			ObjectMeta: meta,
			Spec: KeyValueSpec{
				Plan: "starter", Public: true, IPAllowList: []IPAllowEntry{{CIDR: "203.0.113.0/24"}},
				EnvironmentIPAllowList: []string{"198.51.100.0/24"}, WorkspaceIPAllowList: []string{"192.0.2.0/24"},
			},
			Status: KeyValueStatus{ExternalHost: "red-x.kv.example"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("decoded\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("Database", func(t *testing.T) {
		var got Database
		decode(t, &appv1alpha1.Database{
			TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "Database"},
			ObjectMeta: meta,
			Spec: appv1alpha1.DatabaseSpec{
				Name: "orders", Plan: "basic-256mb", Public: true, Pooler: true, HighAvailability: true,
				ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east"}},
				Parameters:   map[string]string{"work_mem": "8MB"}, IPAllowList: own,
				EnvironmentIPAllowList: []string{"198.51.100.0/24"}, WorkspaceIPAllowList: []string{"192.0.2.0/24"},
			},
			Status: appv1alpha1.DatabaseStatus{ExternalHost: "dpg-x.db.example"},
		}, &got)
		want := Database{
			TypeMeta:   metav1.TypeMeta{APIVersion: "app.bex.co/v1alpha1", Kind: "Database"},
			ObjectMeta: meta,
			Spec: DatabaseSpec{
				Plan: "basic-256mb", Public: true, Pooler: true, ReadReplicas: []DatabaseReadReplica{{Name: "east"}},
				IPAllowList:            []IPAllowEntry{{CIDR: "203.0.113.0/24"}},
				EnvironmentIPAllowList: []string{"198.51.100.0/24"}, WorkspaceIPAllowList: []string{"192.0.2.0/24"},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("decoded\n%+v\nwant\n%+v", got, want)
		}
	})
}

// TestTheReplicaLabelsAreTheOperators: pg-sni-proxy names each replica's
// public labels as the operator names the Services behind them, legacy names
// that need a digest included, and meters its egress under the replica's
// public id, the one bex-api reads its bandwidth by (w6/261).
func TestTheReplicaLabelsAreTheOperators(t *testing.T) {
	const db = "dpg-d4abcdefghijklmnopqr"
	for _, replica := range []string{
		"a", "east", "reader-a", "Reports_EU", "reports_eu", "1st", "",
		strings.Repeat("x", 63-len(db+"-ro-")), strings.Repeat("x", 40),
	} {
		if got, want := ReadReplicaServiceName(db, replica), appv1alpha1.ReadReplicaServiceName(db, replica); got != want {
			t.Errorf("replica %q: service label %q, the operator's Service is %q", replica, got, want)
		}
		if got, want := ReadReplicaPoolerName(db, replica), appv1alpha1.ReadReplicaPoolerName(db, replica); got != want {
			t.Errorf("replica %q: pooler label %q, the operator's Pooler is %q", replica, got, want)
		}
		if got, want := ReadReplicaID(db, replica), appv1alpha1.ReadReplicaID(db, replica); got != want {
			t.Errorf("replica %q: metered id %q, its public id is %q", replica, got, want)
		}
	}
}

// TestAReplicasKeyIsTheOperators (w6/m1160): pg-sni-proxy decodes a
// replica's key from the Database CR and names its labels by it as the
// operator does, its name when it has none.
func TestAReplicasKeyIsTheOperators(t *testing.T) {
	for _, replica := range []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b", Key: "a"}, {Name: "Reports EU", Key: "reports"}} {
		raw, err := json.Marshal(replica)
		if err != nil {
			t.Fatal(err)
		}
		var decoded DatabaseReadReplica
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if got, want := decoded.IDKey(), replica.IDKey(); got != want {
			t.Errorf("replica %+v: pg-sni-proxy's key %q, the operator's %q", replica, got, want)
		}
	}
}

// TestDeepCopyObjectSharesNothing: the informer cache hands each reader a deep
// copy, so a copy must share no slice or map with the cached object.
func TestDeepCopyObjectSharesNothing(t *testing.T) {
	meta := func() metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: "x", Labels: map[string]string{"a": "b"}, Finalizers: []string{"f"}}
	}
	kv := KeyValue{ObjectMeta: meta(), Spec: KeyValueSpec{
		IPAllowList: []IPAllowEntry{{CIDR: "203.0.113.0/24"}}, EnvironmentIPAllowList: []string{"198.51.100.0/24"},
		WorkspaceIPAllowList: []string{"192.0.2.0/24"},
	}}
	db := Database{ObjectMeta: meta(), Spec: DatabaseSpec{
		ReadReplicas: []DatabaseReadReplica{{Name: "east"}}, IPAllowList: []IPAllowEntry{{CIDR: "203.0.113.0/24"}},
		EnvironmentIPAllowList: []string{"198.51.100.0/24"}, WorkspaceIPAllowList: []string{"192.0.2.0/24"},
	}}
	scribble := func(m *metav1.ObjectMeta, cidrs []IPAllowEntry, lists ...[]string) {
		m.Labels["a"], m.Finalizers[0], cidrs[0].CIDR = "changed", "changed", "changed"
		for _, list := range lists {
			list[0] = "changed"
		}
	}
	for _, tc := range []struct {
		name     string
		original runtime.Object
		mutate   func(runtime.Object)
	}{
		{"KeyValue", &kv, func(o runtime.Object) {
			c := o.(*KeyValue)
			scribble(&c.ObjectMeta, c.Spec.IPAllowList, c.Spec.EnvironmentIPAllowList, c.Spec.WorkspaceIPAllowList)
		}},
		{"KeyValueList", &KeyValueList{Items: []KeyValue{kv}}, func(o runtime.Object) {
			c := &o.(*KeyValueList).Items[0]
			scribble(&c.ObjectMeta, c.Spec.IPAllowList, c.Spec.EnvironmentIPAllowList, c.Spec.WorkspaceIPAllowList)
		}},
		{"Database", &db, func(o runtime.Object) {
			c := o.(*Database)
			c.Spec.ReadReplicas[0].Name = "changed"
			scribble(&c.ObjectMeta, c.Spec.IPAllowList, c.Spec.EnvironmentIPAllowList, c.Spec.WorkspaceIPAllowList)
		}},
		{"DatabaseList", &DatabaseList{Items: []Database{db}}, func(o runtime.Object) {
			c := &o.(*DatabaseList).Items[0]
			c.Spec.ReadReplicas[0].Name = "changed"
			scribble(&c.ObjectMeta, c.Spec.IPAllowList, c.Spec.EnvironmentIPAllowList, c.Spec.WorkspaceIPAllowList)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := json.Marshal(tc.original)
			if err != nil {
				t.Fatal(err)
			}
			copied := tc.original.DeepCopyObject()
			if !reflect.DeepEqual(copied, tc.original) {
				t.Fatalf("copy %+v differs from %+v", copied, tc.original)
			}
			tc.mutate(copied)
			if after, _ := json.Marshal(tc.original); !bytes.Equal(before, after) {
				t.Errorf("changing the copy changed the original:\n%s\nwas\n%s", after, before)
			}
		})
	}
}

// proxyCommands are the two SNI proxies' packages, from the module root.
var proxyCommands = []string{"./cmd/kv-sni-proxy", "./cmd/pg-sni-proxy"}

// proxyBexPackages are the bex packages the SNI proxies may link. Each one
// rolls both DaemonSets, and closes every external client still open an hour
// later, whenever its code changes (ADR021 § 10): add one only when the
// proxies cannot route without it.
var proxyBexPackages = []string{
	"github.com/bex-co/bex/lego/operator/internal/sniproxy",
	"github.com/bex-co/bex/lego/types/env",
	"github.com/bex-co/bex/lego/types/netutil",
	"github.com/bex-co/bex/lego/types/proxyproto",
	"github.com/bex-co/bex/lego/types/sockbuf",
	"github.com/bex-co/bex/lego/types/tiers/connlimit",
}

// TestACRDFieldEditLeavesBothProxiesByteIdentical (w6/150): neither SNI proxy
// links lego/types/v1alpha1, so a field added to the KeyValue and Database
// specs leaves both binaries byte-identical, and the deploy keeps both pins
// (scripts/ops/operator-pins.sh logs "kept"). Since w6/154 neither links
// lego/types/tiers either.
func TestACRDFieldEditLeavesBothProxiesByteIdentical(t *testing.T) {
	t.Parallel()
	b := pintest.NewBuilder(t, filepath.Join("..", ".."), proxyCommands...)
	for _, command := range proxyCommands {
		for _, dep := range b.Links(command) {
			if !slices.Contains(proxyBexPackages, dep) {
				t.Errorf("%s links %s: each edit there would roll it (ADR021 § 10)", command, dep)
			}
		}
	}

	// The synthetic edit: one field more in each spec, through a build overlay
	// so the tree stays as it is.
	types := b.PackageDir("github.com/bex-co/bex/lego/types/v1alpha1")
	field := "\tSyntheticW6150 string `json:\"syntheticW6150,omitempty\"`\n"
	overlay := b.Overlay("crd", map[string][][2]string{
		filepath.Join(types, "keyvalue_types.go"): {{"type KeyValueSpec struct {\n", "type KeyValueSpec struct {\n" + field}},
		filepath.Join(types, "database_types.go"): {{"type DatabaseSpec struct {\n", "type DatabaseSpec struct {\n" + field}},
	})
	before, after := b.Build("before", ""), b.Build("after", overlay)
	for name, was := range before {
		if is := after[name]; is != was {
			t.Errorf("/%s changed with a field no proxy reads (%x → %x): the deploy would move its pin", name, was, is)
		}
	}
}

// TestACatalogEditLeavesBothProxiesByteIdentical (w6/154): both SNI proxies
// size their routes from tiers/connlimit and link nothing else of the tiers
// catalog, so a compute tier or serving pool edit in tiers.yaml, or any edit to
// package tiers, leaves both binaries byte-identical and the deploy keeps both
// pins. An edit to a connection limit still changes both, so it reaches the
// routes with the proxies' next roll.
func TestACatalogEditLeavesBothProxiesByteIdentical(t *testing.T) {
	t.Parallel()
	b := pintest.NewBuilder(t, filepath.Join("..", ".."), proxyCommands...)
	catalog := b.PackageDir("github.com/bex-co/bex/lego/types/tiers")
	limits := b.PackageDir("github.com/bex-co/bex/lego/types/tiers/connlimit")
	catalogEdit := b.Overlay("catalog", map[string][][2]string{
		// The free compute tier's CPU, and pro-plus's serving pool.
		filepath.Join(catalog, "tiers.yaml"): {
			{"      renderPlan: free\n      cpu: 100m\n", "      renderPlan: free\n      cpu: 200m\n"},
			{"      servingPool: xl\n", "      servingPool: xxl\n"},
		},
		filepath.Join(catalog, "tiers.go"): {{"\nfunc mustLoad(", "\nfunc syntheticW6154() {}\n\nfunc mustLoad("}},
	})
	limitEdit := b.Overlay("limit", map[string][][2]string{
		filepath.Join(limits, "connlimit.go"): {{"\t\"starter\":   250,\n", "\t\"starter\":   300,\n"}},
	})
	before, afterCatalog, afterLimit := b.Build("before", ""), b.Build("catalog", catalogEdit), b.Build("limit", limitEdit)
	for name, was := range before {
		if is := afterCatalog[name]; is != was {
			t.Errorf("/%s changed with a catalog edit no route reads (%x → %x): the deploy would move its pin", name, was, is)
		}
		if afterLimit[name] == was {
			t.Errorf("/%s did not change with a connection limit: its routes would keep the old figure", name)
		}
	}
}
