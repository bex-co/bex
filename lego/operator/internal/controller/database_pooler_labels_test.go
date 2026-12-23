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
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A database's PgBouncer pods carry the environment and region its instances
// do: a new Pooler's from birth, a running one's in place, with its template
// as it was, since a template change drops every pooled connection.
func TestPoolerPodsFollowTheirDatabasesEnvironment(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const ns = "tea-a"
	for _, tc := range []struct {
		name string
		born map[string]string // the database's labels when its Pooler is created
	}{
		{"created in an environment", map[string]string{labelEnvironment: "evm-a", labelNetworkIsolation: "evm-a"}},
		{"created in none", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: ns, UID: "db-uid", Labels: tc.born},
				Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Pooler: true},
			}
			if tc.born != nil {
				regionAnnotated(db, "oregon")
			}
			pod := func(name, pooler, owner string) *corev1.Pod {
				return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
					Name: name, Namespace: ns, UID: types.UID(name), Labels: map[string]string{cnpgPoolerNameLabel: pooler},
					OwnerReferences: []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: owner, Name: "owner", UID: "owner", Controller: new(true)}},
				}}
			}
			running := pod("running", poolerName(db.Name), kindReplicaSet)
			others := []*corev1.Pod{pod("other-database", "dpg-b-pooler", kindReplicaSet), pod("other-owner", poolerName(db.Name), "StatefulSet")}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, running, others[0], others[1]).Build()
			r := &DatabaseReconciler{Client: cl, Scheme: scheme}
			cluster := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{}}}
			cluster.SetGroupVersionKind(cnpgClusterGVK)
			reconcile := func() *unstructured.Unstructured {
				t.Helper()
				if _, err := r.reconcilePooler(ctx, db, cluster); err != nil {
					t.Fatal(err)
				}
				live, ok := liveObject(t, cl, cnpgPoolerGVK, ns, poolerName(db.Name))
				if !ok {
					t.Fatal("no Pooler")
				}
				return live
			}
			podLabels := func(p *corev1.Pod) map[string]string {
				t.Helper()
				got := &corev1.Pod{}
				if err := cl.Get(ctx, client.ObjectKeyFromObject(p), got); err != nil {
					t.Fatal(err)
				}
				return got.Labels
			}

			created := reconcile()
			template, _, _ := unstructured.NestedStringMap(created.Object, "spec", "template", "metadata", "labels")
			if template[labelEnvironment] != tc.born[labelEnvironment] || template[labelRegion] != regionOf(db) {
				t.Errorf("a new Pooler's template labels = %v, want the database's environment and region", template)
			}
			if _, ok := template[labelNetworkIsolation]; ok {
				t.Error("the template carries the isolation label, so a toggle would have to roll PgBouncer")
			}

			for _, env := range []string{tc.born[labelEnvironment], "evm-b", ""} {
				db.Labels = map[string]string{labelEnvironment: env}
				if live := reconcile(); live.GetResourceVersion() != created.GetResourceVersion() {
					t.Errorf("environment %q: the Pooler was rewritten, which rolls PgBouncer", env)
				}
				got := podLabels(running)
				if got[labelEnvironment] != env || got[labelRegion] != regionOf(db) || got[cnpgPoolerNameLabel] != poolerName(db.Name) {
					t.Errorf("environment %q: running pod labels = %v", env, got)
				}
				for _, other := range others {
					if got := podLabels(other); len(got) != 1 {
						t.Errorf("%s pod was relabelled: %v", other.Name, got)
					}
				}
			}
		})
	}
}

// Holding the labels of an existing Pooler neither adds a template nor drops
// what its template already has.
func TestHoldPoolerLabelsKeepsAnExistingTemplate(t *testing.T) {
	want := map[string]string{labelEnvironment: "evm-b", labelRegion: "oregon"}
	existing := func(template map[string]any) *unstructured.Unstructured {
		live := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"template": template}}}
		live.SetResourceVersion("7")
		return live
	}
	spec := map[string]any{}
	holdPoolerLabels(spec, existing(map[string]any{"spec": map[string]any{}}), want)
	if _, ok := spec["template"]; ok {
		t.Errorf("an unlabelled Pooler gained a template: %v", spec)
	}
	holdPoolerLabels(spec, existing(map[string]any{
		"spec":     map[string]any{"priorityClassName": "kept"},
		"metadata": map[string]any{"labels": map[string]any{labelEnvironment: "evm-a"}},
	}), want)
	if class, _, _ := unstructured.NestedString(spec, "template", "spec", "priorityClassName"); class != "kept" {
		t.Errorf("the live template was not kept: %v", spec)
	}
	if got, _, _ := unstructured.NestedStringMap(spec, "template", "metadata", "labels"); len(got) != 1 || got[labelEnvironment] != "evm-a" {
		t.Errorf("held template labels = %v, want the live ones", got)
	}
}
