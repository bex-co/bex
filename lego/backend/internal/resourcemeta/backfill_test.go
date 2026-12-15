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

package resourcemeta

import (
	"context"
	"maps"
	"testing"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func backfillClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

func meta(name string, annotations map[string]string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: "tea-backfill", Annotations: annotations}
}

// TestBackfillRegionsAndDataCenters pins w10/m1020 t002: every existing
// service, Postgres and Key Value records the data center fsn1; one created
// without a region records oregon, the region it read back before the default
// moved, so its readback is unchanged; one that names a region keeps it; and
// a second run changes nothing.
func TestBackfillRegionsAndDataCenters(t *testing.T) {
	ctx := context.Background()
	unstampedApp := &appv1alpha1.App{ObjectMeta: meta("srv-legacy", nil)}
	staticSite := &appv1alpha1.App{ObjectMeta: meta("srv-static", map[string]string{"other": "kept"}), Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite}}
	staticSite.Labels = map[string]string{appv1alpha1.LabelEnvironment: "evm-backfill"}
	virginiaApp := &appv1alpha1.App{ObjectMeta: meta("srv-virginia", map[string]string{AnnotRegion: "virginia"})}
	unstampedDB := &appv1alpha1.Database{ObjectMeta: meta("dpg-legacy", nil)}
	ohioDB := &appv1alpha1.Database{ObjectMeta: meta("dpg-ohio", map[string]string{AnnotRegion: "ohio"})}
	unstampedKV := &appv1alpha1.KeyValue{ObjectMeta: meta("red-legacy", map[string]string{AnnotRegion: "mars"})}
	done := &appv1alpha1.KeyValue{ObjectMeta: meta("red-done", map[string]string{AnnotRegion: "frankfurt", AnnotDataCenter: "fsn1"})}
	appsBefore := []*appv1alpha1.App{unstampedApp.DeepCopy(), staticSite.DeepCopy(), virginiaApp.DeepCopy()}
	cl := backfillClient(t, unstampedApp, staticSite, virginiaApp, unstampedDB, ohioDB, unstampedKV, done)

	before := map[string]string{}
	for _, obj := range []client.Object{unstampedApp, staticSite, virginiaApp, unstampedDB, ohioDB, unstampedKV, done} {
		before[obj.GetName()] = ResourceRegion(obj)
	}

	patched, err := BackfillRegionsAndDataCenters(ctx, cl)
	if err != nil {
		t.Fatal(err)
	}
	if patched != 6 {
		t.Fatalf("patched = %d, want 6 (every resource but the one recording both)", patched)
	}

	want := map[string]string{
		"srv-legacy":   "oregon",
		"srv-static":   "oregon",
		"srv-virginia": "virginia",
		"dpg-legacy":   "oregon",
		"dpg-ohio":     "ohio",
		"red-legacy":   "oregon",
		"red-done":     "frankfurt",
	}
	check := func(obj client.Object) {
		t.Helper()
		if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
			t.Fatal(err)
		}
		annotations := obj.GetAnnotations()
		if got := annotations[AnnotRegion]; got != want[obj.GetName()] {
			t.Errorf("%s records region %q, want %q", obj.GetName(), got, want[obj.GetName()])
		}
		if got := ResourceRegion(obj); got != before[obj.GetName()] {
			t.Errorf("%s reads back %q after the backfill, %q before", obj.GetName(), got, before[obj.GetName()])
		}
		if got := annotations[AnnotDataCenter]; got != "fsn1" {
			t.Errorf("%s records data center %q, want fsn1", obj.GetName(), got)
		}
	}
	for _, obj := range []client.Object{&appv1alpha1.App{ObjectMeta: meta("srv-legacy", nil)}, &appv1alpha1.App{ObjectMeta: meta("srv-static", nil)},
		&appv1alpha1.App{ObjectMeta: meta("srv-virginia", nil)}, &appv1alpha1.Database{ObjectMeta: meta("dpg-legacy", nil)},
		&appv1alpha1.Database{ObjectMeta: meta("dpg-ohio", nil)}, &appv1alpha1.KeyValue{ObjectMeta: meta("red-legacy", nil)},
		&appv1alpha1.KeyValue{ObjectMeta: meta("red-done", nil)}} {
		check(obj)
	}
	var static appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-backfill", Name: "srv-static"}, &static); err != nil {
		t.Fatal(err)
	}
	if static.Annotations["other"] != "kept" {
		t.Errorf("the backfill dropped an unrelated annotation: %v", static.Annotations)
	}

	// The operator reconciles every service kind before and after exactly
	// this write and rolls none (lego/operator's
	// TestEveryAppBackfillIsReconciledBeforeAndAfter): the backfill writes
	// nothing else on an App (w10/m1180).
	others := func(annotations map[string]string) map[string]string {
		annotations = maps.Clone(annotations)
		delete(annotations, AnnotRegion)
		delete(annotations, AnnotDataCenter)
		return annotations
	}
	for _, was := range appsBefore {
		var now appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(was), &now); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(others(now.Annotations), others(was.Annotations)) || !maps.Equal(now.Labels, was.Labels) ||
			!equality.Semantic.DeepEqual(now.Spec, was.Spec) {
			t.Errorf("the backfill wrote more than the region and data center on %s: %+v -> %+v", was.Name, was.ObjectMeta, now.ObjectMeta)
		}
	}

	again, err := BackfillRegionsAndDataCenters(ctx, cl)
	if err != nil {
		t.Fatal(err)
	}
	if again != 0 {
		t.Fatalf("a second run patched %d resources, want 0", again)
	}
}
