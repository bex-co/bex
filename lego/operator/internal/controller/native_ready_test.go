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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

// A native build is given the ready copy only while every build node holds the
// one the DaemonSet names now, and nothing else about the DaemonSet, its
// absence included, reaches the build (w33/m984).
func TestANativeBuildIsGivenTheReadyCopyOnceEveryBuildNodeHoldsIt(t *testing.T) {
	const image = "ghcr.io/bex-co/bex-cnb-run@sha256:0000000000000000000000000000000000000000000000000000000000000001"
	held := appsv1.DaemonSetStatus{ObservedGeneration: 4, DesiredNumberScheduled: 3, UpdatedNumberScheduled: 3, NumberReady: 3}
	for name, tc := range map[string]struct {
		builder string
		change  func(*appsv1.DaemonSet)
		want    string
	}{
		"every node holds it":             {build.BuilderNative, func(*appsv1.DaemonSet) {}, image},
		"a Dockerfile build":              {build.BuilderDockerfile, func(*appsv1.DaemonSet) {}, ""},
		"a node still pulls it":           {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Status.NumberReady = 2 }, ""},
		"a node holds the copy before":    {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Status.UpdatedNumberScheduled = 1 }, ""},
		"the new pin was not seen yet":    {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Generation = 5 }, ""},
		"no build node":                   {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Status = appsv1.DaemonSetStatus{ObservedGeneration: 4} }, ""},
		"no such DaemonSet":               {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Name = "another" }, ""},
		"one of that name somewhere else": {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Namespace = "default" }, ""},
		"a DaemonSet with no copy":        {build.BuilderNative, func(ds *appsv1.DaemonSet) { ds.Spec.Template.Spec.Volumes = nil }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			ds := &appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{Name: build.NativeReadyDaemonSet, Namespace: platformNamespace, Generation: 4},
				Status:     held,
			}
			ds.Spec.Template.Spec.Volumes = []corev1.Volume{{Name: build.NativeReadyVolume, VolumeSource: corev1.VolumeSource{
				Image: &corev1.ImageVolumeSource{Reference: image},
			}}}
			tc.change(ds)
			cl := fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(client.Object(ds)).Build()
			r := &AppReconciler{Client: cl}
			if got := r.nativeReadyImage(context.Background(), tc.builder); got != tc.want {
				t.Errorf("image = %q, want %q", got, tc.want)
			}
		})
	}
}
