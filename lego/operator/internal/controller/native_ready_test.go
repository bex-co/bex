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
	"fmt"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

// A native build is given the ready copy that every build node holds: the one
// the DaemonSet names now or, while that one is pulled, the one before, so a
// moved pin slows no build. Nothing else about the DaemonSet, its absence
// included, reaches the build (w33/m984).
func TestANativeBuildIsGivenTheReadyCopyEveryBuildNodeHolds(t *testing.T) {
	const (
		repository = "ghcr.io/bex-co/bex-cnb-run@sha256:"
		before     = repository + "0000000000000000000000000000000000000000000000000000000000000001"
		now        = repository + "0000000000000000000000000000000000000000000000000000000000000002"
	)
	type copies map[string]string // a node's copies, by the state of their pods
	const ready, pulling, going = "ready", "pulling", "going"
	for name, tc := range map[string]struct {
		builder string
		nodes   []copies
		change  func(*appsv1.DaemonSet)
		want    string
	}{
		"every node holds it":                {nodes: []copies{{now: ready}, {now: ready}, {now: ready}}, want: now},
		"a Dockerfile build":                 {builder: build.BuilderDockerfile, nodes: []copies{{now: ready}, {now: ready}, {now: ready}}},
		"the new pin was not seen yet":       {nodes: []copies{{before: ready}, {before: ready}, {before: ready}}, want: before},
		"every node pulls the new one":       {nodes: []copies{{before: ready, now: pulling}, {before: ready, now: pulling}, {before: ready, now: pulling}}, want: before},
		"every node has both":                {nodes: []copies{{before: ready, now: ready}, {before: ready, now: ready}, {before: ready, now: ready}}, want: now},
		"the one before is on its way out":   {nodes: []copies{{before: going, now: ready}, {before: going, now: ready}, {before: going, now: ready}}, want: now},
		"one node has only the new one":      {nodes: []copies{{now: ready}, {before: ready, now: pulling}, {before: ready, now: pulling}}},
		"a node that has just joined pulls":  {nodes: []copies{{now: ready}, {now: ready}, {now: pulling}}},
		"a node that has just joined, empty": {nodes: []copies{{now: ready}, {now: ready}, {}}},
		"no build node":                      {},
		"a pod of a node no longer wanted":   {nodes: []copies{{now: ready}}, change: func(ds *appsv1.DaemonSet) { ds.Status.DesiredNumberScheduled = 0 }},
		"no such DaemonSet":                  {nodes: []copies{{now: ready}}, change: func(ds *appsv1.DaemonSet) { ds.Name = "another" }},
		"one of that name somewhere else":    {nodes: []copies{{now: ready}}, change: func(ds *appsv1.DaemonSet) { ds.Namespace = "default" }},
	} {
		t.Run(name, func(t *testing.T) {
			labels := map[string]string{"app": build.NativeReadyDaemonSet}
			volumes := func(image string) []corev1.Volume {
				return []corev1.Volume{{Name: build.NativeReadyVolume, VolumeSource: corev1.VolumeSource{
					Image: &corev1.ImageVolumeSource{Reference: image},
				}}}
			}
			ds := &appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{Name: build.NativeReadyDaemonSet, Namespace: platformNamespace},
				Status:     appsv1.DaemonSetStatus{DesiredNumberScheduled: int32(len(tc.nodes))},
			}
			ds.Spec.Template.Labels = labels
			ds.Spec.Template.Spec.Volumes = volumes(now)
			if tc.change != nil {
				tc.change(ds)
			}
			objects := []client.Object{ds}
			for i, node := range tc.nodes {
				for image, state := range node {
					pod := &corev1.Pod{
						ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("native-ready-%d-%s", i, image[len(image)-1:]), Namespace: platformNamespace, Labels: labels},
						Spec:       corev1.PodSpec{NodeName: fmt.Sprintf("node-%d", i), Volumes: volumes(image)},
					}
					if state != pulling {
						pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
					}
					if state == going {
						pod.DeletionTimestamp, pod.Finalizers = &metav1.Time{Time: time.Now()}, []string{"bex.co/test"}
					}
					objects = append(objects, pod)
				}
			}
			r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).WithObjects(objects...).Build()}
			if got := r.nativeReadyImage(context.Background(), cmp.Or(tc.builder, build.BuilderNative)); got != tc.want {
				t.Errorf("image = %q, want %q", got, tc.want)
			}
		})
	}
}
