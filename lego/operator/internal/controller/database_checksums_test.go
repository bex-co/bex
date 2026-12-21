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
	"cmp"
	"context"
	"maps"
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// storedCluster reconciles the Database's Cluster once and returns the
// Cluster the fake API server then holds.
func storedCluster(t *testing.T, r *DatabaseReconciler, db *appv1alpha1.Database, p clusterParams) *unstructured.Unstructured {
	t.Helper()
	reconcileStoredCluster(t, r, db, p)
	live := &unstructured.Unstructured{}
	live.SetGroupVersionKind(cnpgClusterGVK)
	if err := r.Get(context.Background(), client.ObjectKeyFromObject(db), live); err != nil {
		t.Fatal(err)
	}
	return live
}

// initdbDataChecksums is the Cluster's recorded bootstrap.initdb.dataChecksums,
// nil when the key is absent.
func initdbDataChecksums(cluster *unstructured.Unstructured) any {
	value, _, _ := unstructured.NestedFieldCopy(cluster.Object, "spec", "bootstrap", "initdb", "dataChecksums")
	return value
}

// A new database runs with data checksums on every major, as Render's 17
// reference database does (w6/294): CloudNativePG passes --data-checksums to
// a 13-17 initdb and nothing to an 18 or 19 one, whose initdb turns them on
// by default. The second pass is the reconcile of the Cluster the first one
// created: it keeps the record.
func TestANewDatabaseIsInitializedWithDataChecksums(t *testing.T) {
	for _, version := range append(permittedPostgresVersions(t), "") {
		t.Run("version "+cmp.Or(version, "unset"), func(t *testing.T) {
			db, p := localeDatabase()
			db.Spec.Version, p.version = version, version
			scheme := publicationScheme()
			r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build(), Scheme: scheme}
			for pass := 1; pass <= 2; pass++ {
				if got := initdbDataChecksums(storedCluster(t, r, db, p)); got != true {
					t.Fatalf("pass %d: bootstrap.initdb.dataChecksums = %#v, want true", pass, got)
				}
			}
		})
	}
}

// A database created before w6/294 runs without data checksums, and turning
// them on takes the server stopped (pg_checksums --enable). So its Cluster,
// which records no dataChecksums, never gains the key: the reconcile writes
// nothing to it, and CloudNativePG has nothing to roll. An in-place upgrade
// keeps the record too, as CloudNativePG's upgrade Job keeps the source's
// checksum state.
func TestAnExistingClusterKeepsTheDataChecksumsItWasInitializedWith(t *testing.T) {
	for _, version := range []string{"13", "17"} {
		t.Run("version "+version, func(t *testing.T) {
			db, p := localeDatabase()
			db.Spec.Version, p.version = version, version
			scheme := publicationScheme()
			r := &DatabaseReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(db).Build(), Scheme: scheme}

			saved := renderInitdb
			renderInitdb = maps.Clone(saved)
			delete(renderInitdb, "dataChecksums")
			before := storedCluster(t, r, db, p)
			renderInitdb = saved
			if got := initdbDataChecksums(before); got != nil {
				t.Fatalf("the operator before w6/294 recorded dataChecksums %#v", got)
			}

			after := storedCluster(t, r, db, p)
			if got := initdbDataChecksums(after); got != nil {
				t.Errorf("an existing Cluster gained bootstrap.initdb.dataChecksums %#v", got)
			}
			if after.GetResourceVersion() != before.GetResourceVersion() || !reflect.DeepEqual(after.Object["spec"], before.Object["spec"]) {
				t.Errorf("the reconcile rewrote an existing Cluster (resourceVersion %s -> %s)", before.GetResourceVersion(), after.GetResourceVersion())
			}

			db.Spec.Version, p.version, p.runningVersion = appv1alpha1.DefaultPostgresVersion, appv1alpha1.DefaultPostgresVersion, version
			if got := initdbDataChecksums(storedCluster(t, r, db, p)); got != nil {
				t.Errorf("the upgrade to %s gave the Cluster bootstrap.initdb.dataChecksums %#v", appv1alpha1.DefaultPostgresVersion, got)
			}
		})
	}
}
