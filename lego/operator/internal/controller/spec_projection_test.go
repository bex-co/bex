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

package controller

import (
	"context"
	"reflect"
	"testing"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSpecProjectionDefaultsAndWithdrawnFields(t *testing.T) {
	object := &unstructured.Unstructured{Object: map[string]any{}}
	desired := map[string]any{
		"instances":    int64(2),
		"postgresql":   map[string]any{"parameters": map[string]any{"max_connections": "200"}},
		"plugins":      []any{map[string]any{"name": "barman", "parameters": map[string]any{"serverName": "source"}}},
		"managed":      map[string]any{"roles": []any{map[string]any{"name": "alice", "ensure": "present"}, map[string]any{"name": "bob", "ensure": "present"}}},
		"certificates": map[string]any{"serverAltDNSNames": []any{"old.example", "kept.example"}},
	}
	if err := projectUnstructuredSpec(object, desired); err != nil {
		t.Fatal(err)
	}
	// Admission supplies nested, top-level, and named-list-entry defaults.
	live := object.Object["spec"].(map[string]any)
	live["enablePDB"] = true
	live["postgresql"].(map[string]any)["parameters"].(map[string]any)["wal_level"] = "logical"
	live["managed"].(map[string]any)["roles"].([]any)[0].(map[string]any)["login"] = true
	before := object.DeepCopy()
	if err := projectUnstructuredSpec(object, desired); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Object, object.Object) {
		t.Fatal("unchanged desired spec lost admission defaults or changed JSON types")
	}
	next := runtime.DeepCopyJSONValue(desired).(map[string]any)
	delete(next, "plugins")
	delete(next["postgresql"].(map[string]any)["parameters"].(map[string]any), "max_connections")
	next["managed"].(map[string]any)["roles"] = []any{map[string]any{"name": "alice", "ensure": "absent"}}
	next["certificates"].(map[string]any)["serverAltDNSNames"] = []any{"kept.example"}
	next["instances"] = int64(1)
	if err := projectUnstructuredSpec(object, next); err != nil {
		t.Fatal(err)
	}
	live = object.Object["spec"].(map[string]any)
	if _, present := live["plugins"]; present {
		t.Fatal("disabled backup plugin lingered")
	}
	params := live["postgresql"].(map[string]any)["parameters"].(map[string]any)
	if _, present := params["max_connections"]; present {
		t.Fatal("withdrawn tenant parameter lingered")
	}
	if params["wal_level"] != "logical" || live["enablePDB"] != true || live["instances"] != int64(1) {
		t.Fatal("lost defaults or failed to apply changed intent")
	}
	roles := live["managed"].(map[string]any)["roles"].([]any)
	if len(roles) != 1 || roles[0].(map[string]any)["ensure"] != "absent" || roles[0].(map[string]any)["login"] != true {
		t.Fatal("role membership, intent, or defaults changed incorrectly")
	}
	names := live["certificates"].(map[string]any)["serverAltDNSNames"]
	if !reflect.DeepEqual(names, []any{"kept.example"}) {
		t.Fatal("removed certificate name lingered")
	}
	before = object.DeepCopy()
	if err := projectUnstructuredSpec(object, next); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Object, object.Object) {
		t.Fatal("changed projection did not converge")
	}
}

func TestSpecProjectionAdoptionAndInvalidHistory(t *testing.T) {
	object := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"obsolete": "value"}}}
	desired := map[string]any{"instances": int64(1)}
	if err := projectUnstructuredSpec(object, desired); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(object.Object["spec"], desired) {
		t.Fatal("legacy adoption failed to withdraw obsolete fields")
	}
	annotations := object.GetAnnotations()
	annotations[annotationProjectedSpec] = "invalid-json"
	object.SetAnnotations(annotations)
	before := object.DeepCopy()
	if err := projectUnstructuredSpec(object, desired); err == nil {
		t.Fatal("malformed ownership history must fail without changing spec")
	}
	if !reflect.DeepEqual(before.Object, object.Object) {
		t.Fatal("invalid history changed object")
	}
}

func TestUpsertOwnedPreservesDefaultedSpecs(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gvk      schema.GroupVersionKind
		spec     map[string]any
		defaults []string
		value    any
	}{
		{"pooler", cnpgPoolerGVK, poolerSpec("source", tiers.Postgres.Default()), []string{"pgbouncer", "parameters", "query_wait_timeout"}, "120"},
		{"scheduled-backup", cnpgScheduledBackupGVK, scheduledBackupSpec("source"), []string{"suspend"}, false},
		{"backup", cnpgBackupGVK, onDemandBackupSpec("source"), []string{"target"}, "prefer-standby"},
		{"middleware", traefikHTTPMiddlewareGVK, cidrMiddlewareSpec([]string{"10.0.0.0/8"}), []string{"ipAllowList", "ipStrategy", "depth"}, int64(0)},
		{"certificate", certManagerCertificateGVK, map[string]any{"secretName": "tls", "dnsNames": []any{"example.test"}}, []string{"privateKey", "rotationPolicy"}, "Always"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := runtime.NewScheme()
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			base := fake.NewClientBuilder().WithScheme(scheme).Build()
			rec := &writeRecorder{Client: base}
			owner := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "owner", Namespace: "test", UID: "owner-uid"}}
			run := func() error { return upsertOwned(ctx, rec, scheme, owner, tc.gvk, tc.name, tc.spec) }
			if err := run(); err != nil {
				t.Fatal(err)
			}
			object := &unstructured.Unstructured{}
			object.SetGroupVersionKind(tc.gvk)
			key := client.ObjectKey{Namespace: "test", Name: tc.name}
			if err := base.Get(ctx, key, object); err != nil {
				t.Fatal(err)
			}
			if err := unstructured.SetNestedField(object.Object, tc.value, append([]string{"spec"}, tc.defaults...)...); err != nil {
				t.Fatal(err)
			}
			if err := base.Update(ctx, object); err != nil {
				t.Fatal(err)
			}
			rec.reset()
			if err := run(); err != nil {
				t.Fatal(err)
			}
			if len(rec.writes) != 0 {
				t.Fatalf("redundant writes with admission defaults: %v", rec.writes)
			}
			// The no-write check must not mask drift in fields bex actually owns.
			if err := base.Get(ctx, key, object); err != nil {
				t.Fatal(err)
			}
			for key := range tc.spec {
				delete(object.Object["spec"].(map[string]any), key)
				break
			}
			if err := base.Update(ctx, object); err != nil {
				t.Fatal(err)
			}
			if err := run(); err != nil {
				t.Fatal(err)
			}
			if len(rec.writes) != 1 {
				t.Fatalf("owned spec drift should cause exactly one write: %v", rec.writes)
			}
		})
	}
}

// TestSpecProjectionSingleInstancePDBFlip pins the two enablePDB transitions a
// live CNPG Cluster goes through (w7/m90): a Cluster projected before the fix
// (no enablePDB recorded; CNPG defaulted it to true) is flipped to false by the
// next single-instance projection, and growing to HA withdraws the key so
// CNPG's default disruption protection returns for the standby.
func TestSpecProjectionSingleInstancePDBFlip(t *testing.T) {
	object := &unstructured.Unstructured{Object: map[string]any{}}
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	single := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user"})
	if single["enablePDB"] != false {
		t.Fatalf("single-instance projection enablePDB = %v, want false", single["enablePDB"])
	}
	preFix := runtime.DeepCopyJSONValue(single).(map[string]any)
	delete(preFix, "enablePDB")
	if err := projectUnstructuredSpec(object, preFix); err != nil {
		t.Fatal(err)
	}
	live := object.Object["spec"].(map[string]any)
	live["enablePDB"] = true // CNPG webhook default on the pre-fix estate
	live["postgresql"] = map[string]any{"parameters": map[string]any{"wal_level": "logical"}}

	if err := projectUnstructuredSpec(object, single); err != nil {
		t.Fatal(err)
	}
	live = object.Object["spec"].(map[string]any)
	if live["enablePDB"] != false {
		t.Fatalf("existing single-instance Cluster kept enablePDB = %v, want false", live["enablePDB"])
	}
	if live["postgresql"].(map[string]any)["parameters"].(map[string]any)["wal_level"] != "logical" {
		t.Fatal("flipping enablePDB wiped an unrelated admission default")
	}

	ha := cnpgClusterSpec(clusterParams{plan: plan, storageGB: gb, dbname: "d", owner: "d_user", highAvailability: true})
	if err := projectUnstructuredSpec(object, ha); err != nil {
		t.Fatal(err)
	}
	live = object.Object["spec"].(map[string]any)
	if v, present := live["enablePDB"]; present {
		t.Fatalf("growing to HA left enablePDB = %v, want key withdrawn so CNPG's default applies", v)
	}
	if live["instances"] != int64(2) {
		t.Fatalf("HA instances = %v, want 2", live["instances"])
	}
}

// The monitoring query list keeps what CNPG's webhook added and bex never
// projected (w3-routine/236), while bex's own membership follows intent: a
// withdrawn ConfigMap goes, a new one is added, and a list whose entries lack
// unique names is still replaced whole.
func TestSpecProjectionKeepsAdmittedMonitoringQueries(t *testing.T) {
	queries := func(names ...string) []any {
		list := make([]any, 0, len(names))
		for _, name := range names {
			list = append(list, map[string]any{"name": name, "key": "queries"})
		}
		return list
	}
	monitoring := func(list []any) map[string]any {
		return map[string]any{"monitoring": map[string]any{"customQueriesConfigMap": list}}
	}
	liveQueries := func(object *unstructured.Unstructured) []any {
		list, _, _ := unstructured.NestedSlice(object.Object, "spec", "monitoring", "customQueriesConfigMap")
		return list
	}
	object := &unstructured.Unstructured{Object: map[string]any{}}
	if err := projectUnstructuredSpec(object, monitoring(queries("db-monitoring"))); err != nil {
		t.Fatal(err)
	}
	// CNPG's webhook puts its default first.
	if err := unstructured.SetNestedSlice(object.Object, queries("cnpg-default-monitoring", "db-monitoring"),
		"spec", "monitoring", "customQueriesConfigMap"); err != nil {
		t.Fatal(err)
	}
	before := object.DeepCopy()
	if err := projectUnstructuredSpec(object, monitoring(queries("db-monitoring"))); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Object, object.Object) {
		t.Fatalf("unchanged intent rewrote the admitted list: %v", liveQueries(object))
	}

	if err := projectUnstructuredSpec(object, monitoring(queries("db-monitoring-v2"))); err != nil {
		t.Fatal(err)
	}
	if got, want := liveQueries(object), queries("cnpg-default-monitoring", "db-monitoring-v2"); !reflect.DeepEqual(got, want) {
		t.Fatalf("replacing bex's ConfigMap: %v, want %v", got, want)
	}

	unnamed := []any{map[string]any{"key": "queries"}}
	if err := projectUnstructuredSpec(object, monitoring(unnamed)); err != nil {
		t.Fatal(err)
	}
	if got := liveQueries(object); !reflect.DeepEqual(got, unnamed) {
		t.Fatalf("a list without unique names must stay atomic: %v", got)
	}
}
