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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// localeDatabase is a fresh Free Database as bex-api writes it, and the
// params Reconcile passes for it.
func localeDatabase() (*appv1alpha1.Database, clusterParams) {
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-locale", Namespace: "default", UID: "uid-dpg-locale"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "locale", Plan: "free", Version: "18"},
	}
	plan, gb := resolvePlan(db.Spec)
	return db, clusterParams{
		name: db.Name, namespace: db.Namespace, plan: plan, storageGB: gb, version: db.Spec.Version,
		dbname: db.Spec.EffectiveDatabaseName(db.Name), owner: db.Spec.EffectiveDatabaseUser(db.Name),
	}
}

// storedInitdbLocale reconciles the Database's Cluster once and returns the
// collation and character type its stored bootstrap.initdb carries, "" when
// the key is absent.
func storedInitdbLocale(t *testing.T, r *DatabaseReconciler, db *appv1alpha1.Database, p clusterParams) (collate, ctype string) {
	t.Helper()
	spec, _ := reconcileStoredCluster(t, r, db, p)
	collate, _, _ = unstructured.NestedString(spec, "bootstrap", "initdb", "localeCollate")
	ctype, _, _ = unstructured.NestedString(spec, "bootstrap", "initdb", "localeCType")
	return collate, ctype
}

// A new database is initialized as Render's are (w8-routine/m983): text
// sorts, folds case and matches ILIKE and citext under en_US.UTF8. Without
// the keys CloudNativePG's webhook defaults both to C, and initdb runs with
// C, which every bex database had until then.
func TestANewDatabaseIsInitializedWithRendersLocale(t *testing.T) {
	db, p := localeDatabase()
	scheme := publicationScheme()
	r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build(), Scheme: scheme}

	// The second pass is the reconcile of a Cluster that exists: it keeps
	// what the first one created.
	for pass := 1; pass <= 2; pass++ {
		if collate, ctype := storedInitdbLocale(t, r, db, p); collate != "en_US.UTF8" || ctype != "en_US.UTF8" {
			t.Fatalf("pass %d: bootstrap.initdb localeCollate/localeCType = %q/%q, want en_US.UTF8/en_US.UTF8", pass, collate, ctype)
		}
	}
}

// initdb fixes a cluster's collation and character type, and its text
// indexes are ordered by them, so a database created before m983 keeps the C
// its Cluster recorded. A reconcile never writes Render's locale over it, as
// a whole-spec projection (no previous projection recorded) would.
func TestAnExistingClusterKeepsTheLocaleItWasInitializedWith(t *testing.T) {
	for _, tc := range []struct {
		name   string
		initdb map[string]any
		want   string
	}{
		// CloudNativePG's webhook defaulted both keys when it admitted the
		// Cluster.
		{"defaulted to C", map[string]any{"database": "dpg_locale", "owner": "dpg_locale_user", "encoding": "UTF8", "localeCollate": "C", "localeCType": "C"}, "C"},
		// A Cluster that carries neither key gains neither.
		{"no locale recorded", map[string]any{"database": "dpg_locale", "owner": "dpg_locale_user"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, p := localeDatabase()
			existing := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
				"metadata": map[string]any{"name": db.Name, "namespace": db.Namespace},
				"spec":     map[string]any{"instances": int64(1), "bootstrap": map[string]any{"initdb": tc.initdb}},
			}}
			existing.SetGroupVersionKind(cnpgClusterGVK)
			scheme := publicationScheme()
			r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, existing).Build(), Scheme: scheme}

			for pass := 1; pass <= 2; pass++ {
				if collate, ctype := storedInitdbLocale(t, r, db, p); collate != tc.want || ctype != tc.want {
					t.Fatalf("pass %d: bootstrap.initdb localeCollate/localeCType = %q/%q, want %q/%q", pass, collate, ctype, tc.want, tc.want)
				}
			}
		})
	}
}
