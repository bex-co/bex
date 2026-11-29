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
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/event"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestGenerationOrDeletionPredicate(t *testing.T) {
	p := generationOrDeletionPredicate{}
	old := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Generation: 1}}

	t.Run("admits spec generation changes", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Generation = 2
		if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("generation change was filtered")
		}
	})

	t.Run("filters status-only updates", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Status.Phase = appv1alpha1.PhaseRunning
		if p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("status-only update was admitted")
		}
	})

	t.Run("admits deletion timestamp without generation change", func(t *testing.T) {
		updated := old.DeepCopy()
		now := metav1.Now()
		updated.DeletionTimestamp = &now
		if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("deletion update was filtered")
		}
	})

	t.Run("admits registry credential rotation annotation edge", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Annotations = map[string]string{annotRotateRegistryCreds: "true"}
		if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("registry credential rotation request was filtered")
		}
	})

	// w8/265: the cancel stamp starts the settle at once.
	t.Run("admits a cancel stamp and a survivor change", func(t *testing.T) {
		for _, key := range []string{appv1alpha1.AnnotationCanceledReleaseGeneration, appv1alpha1.AnnotationSurvivingReleaseGeneration} {
			updated := old.DeepCopy()
			updated.Annotations = map[string]string{key: "2"}
			if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
				t.Fatalf("%s stamp was filtered", key)
			}
			if p.Update(event.UpdateEvent{ObjectOld: updated, ObjectNew: updated.DeepCopy()}) {
				t.Fatalf("an unchanged %s was admitted", key)
			}
		}
	})

	// w7/m429: a plan change relabels the builds kept, and the pass carries
	// the count into the registry's retention.
	t.Run("admits a change of the builds kept", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Labels = map[string]string{appv1alpha1.LabelKeptBuilds: "30"}
		if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("a kept-builds change was filtered")
		}
		if p.Update(event.UpdateEvent{ObjectOld: updated, ObjectNew: updated.DeepCopy()}) {
			t.Fatal("an unchanged kept-builds label was admitted")
		}
	})

	t.Run("filters unrelated annotation updates", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Annotations = map[string]string{"example.com/noise": "changed"}
		if p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("unrelated annotation update was admitted")
		}
	})

	t.Run("admits explicit scale to an already-saved count", func(t *testing.T) {
		updated := old.DeepCopy()
		updated.Annotations = map[string]string{appv1alpha1.AnnotationReleaseConfigScaled: "1"}
		if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
			t.Fatal("historical runtime scale was filtered")
		}
		if p.Update(event.UpdateEvent{ObjectOld: updated, ObjectNew: updated.DeepCopy()}) {
			t.Fatal("unchanged scale marker queued another reconcile")
		}
	})

	// w4/755: switching between owner and platform suspension changes only
	// annotations, which changes whether the route keeps Rndr-Id and originServer.
	t.Run("admits a platform-suspension annotation flip on a suspended App", func(t *testing.T) {
		suspended := old.DeepCopy()
		suspended.Spec.Suspended = true
		platform := suspended.DeepCopy()
		platform.Annotations = map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"}
		if !p.Update(event.UpdateEvent{ObjectOld: suspended, ObjectNew: platform}) {
			t.Fatal("platform-suspension mark was filtered")
		}
		if p.Update(event.UpdateEvent{ObjectOld: platform, ObjectNew: platform.DeepCopy()}) {
			t.Fatal("unchanged platform-suspension mark queued another reconcile")
		}
		if !p.Update(event.UpdateEvent{ObjectOld: platform, ObjectNew: suspended}) {
			t.Fatal("cleared platform-suspension mark was filtered")
		}
	})
}

func TestGenerationDeletionOrFinalizerPredicate(t *testing.T) {
	p := generationDeletionOrFinalizerPredicate{}
	old := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Generation: 4, Finalizers: []string{"existing"}}}

	updated := old.DeepCopy()
	updated.Finalizers = append(updated.Finalizers, dbFinalizer)
	if !p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: updated}) {
		t.Fatal("finalizer-only update was filtered")
	}
	if slices.Equal(old.Finalizers, updated.Finalizers) {
		t.Fatal("test did not change finalizers")
	}

	statusOnly := old.DeepCopy()
	statusOnly.Status.Phase = appv1alpha1.DBPhaseReady
	if p.Update(event.UpdateEvent{ObjectOld: old, ObjectNew: statusOnly}) {
		t.Fatal("status-only update was admitted")
	}
}
