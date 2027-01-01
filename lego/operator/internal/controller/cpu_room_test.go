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
	"maps"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// roomPod is a running instance of a service on tier, on node. A limit other
// than "" replaces the template's.
func roomPod(name, tier, node string, started bool, limit string) *corev1.Pod {
	pod := admissionPod(project(projectionApp(func(a *appv1alpha1.App) { a.Name, a.Spec.Tier = name, tier }), webParams()))
	pod.GenerateName, pod.Name = "", name
	pod.Spec.NodeName, pod.Status.Phase = node, corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, Started: new(started)}}
	if limit != "" {
		pod.Spec.Containers[0].Resources.Limits[corev1.ResourceCPU] = resource.MustParse(limit)
	}
	return pod
}

func roomNode(name, cpu string) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{
		Allocatable: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu)}}}
}

// roomCluster is a cluster of objects and its CPURoom.
type roomCluster struct {
	t    *testing.T
	room *CPURoom
	// resized counts each pod's resizes.
	resized map[string]int
}

func newRoomCluster(t *testing.T, objects ...client.Object) *roomCluster {
	t.Helper()
	c := &roomCluster{t: t, resized: map[string]int{}}
	c.room = &CPURoom{Client: fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objects...).
		WithInterceptorFuncs(interceptor.Funcs{SubResourcePatch: func(ctx context.Context, cl client.Client, sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			var was, is corev1.Pod
			if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), &was); err != nil {
				return err
			}
			if err := cl.SubResource(sub).Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), &is); err != nil {
				return err
			}
			is.Spec.Containers[0].Resources.Limits[corev1.ResourceCPU] = was.Spec.Containers[0].Resources.Limits[corev1.ResourceCPU]
			if sub != "resize" || !equality.Semantic.DeepEqual(is.Spec, was.Spec) {
				t.Errorf("patched %s/%s with %+v, want only the app's CPU limit resized", obj.GetName(), sub, is.Spec)
			}
			c.resized[obj.GetName()]++
			return nil
		}}).Build()}
	return c
}

// pass runs n passes and returns every pod's app CPU limit after them.
func (c *roomCluster) pass(n int) map[string]string {
	c.t.Helper()
	for range n {
		if err := c.room.pass(c.t.Context()); err != nil {
			c.t.Fatal(err)
		}
	}
	var pods corev1.PodList
	if err := c.room.Client.List(c.t.Context(), &pods); err != nil {
		c.t.Fatal(err)
	}
	limits := map[string]string{}
	for _, pod := range pods.Items {
		limits[pod.Name] = pod.Spec.Containers[0].Resources.Limits.Cpu().String()
	}
	return limits
}

// A Free instance keeps the CPU above its plan while its node has a whole CPU
// nobody requested, and loses it on the next pass where there is less. One
// that starts, or starts again after a crash, has it either way, and no other
// pod's limit ever changes.
func TestFreeInstancesShareOnlyTheCPUNobodyRequested(t *testing.T) {
	done := roomPod("free-done", "free", "full", false, "")
	done.Status.Phase = corev1.PodSucceeded
	platform := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "log-shipper", Namespace: "monitoring"}, Spec: corev1.PodSpec{NodeName: "full",
		Containers: []corev1.Container{{Name: "alloy", Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("25m")}, Limits: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m")}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	cluster := newRoomCluster(t,
		// 4 CPU: 2 + 1 + 4 × 0.1 + 0.025 requested, 0.575 left.
		roomNode("full", "4"), roomPod("pro", "pro", "full", true, ""), roomPod("standard", "standard", "full", true, ""), platform, done,
		roomPod("free-busy", "free", "full", true, ""), roomPod("free-starting", "free", "full", false, ""),
		roomPod("free-crashed", "free", "full", false, "101m"), roomPod("free-older", "free", "full", true, "100m"),
		// 4 CPU: 2 + 0.5 + 0.1 requested, 1.4 left.
		roomNode("roomy", "4"), roomPod("pro-2", "pro", "roomy", true, ""), roomPod("starter", "starter", "roomy", true, ""),
		roomPod("free-idle", "free", "roomy", true, ""),
	)
	want := map[string]string{
		"pro": "2", "standard": "1", "log-shipper": "500m", "free-done": "400m",
		"free-busy": "101m", "free-starting": "400m", "free-crashed": "400m", "free-older": "100m",
		"pro-2": "2", "starter": "500m", "free-idle": "400m",
	}
	if limits := cluster.pass(1); !maps.Equal(limits, want) {
		t.Errorf("CPU limits = %v\nwant %v", limits, want)
	}
	cluster.pass(2)
	if want := map[string]int{"free-busy": 1, "free-crashed": 1}; !maps.Equal(cluster.resized, want) {
		t.Errorf("resizes over three passes = %v, want %v", cluster.resized, want)
	}
}

// The line is a whole CPU: with exactly one left nothing is taken, with a
// thousandth less it is.
func TestCPURoomEndsBelowOneCPU(t *testing.T) {
	for cpu, want := range map[string]string{"3100m": "400m", "3099m": "101m"} {
		limits := newRoomCluster(t, roomNode("n", cpu), roomPod("pro", "pro", "n", true, ""), roomPod("free", "free", "n", true, "")).pass(1)
		if got := limits["free"]; got != want {
			t.Errorf("a node of %s with 2100m requested: free runs under %s, want %s", cpu, got, want)
		}
	}
}

// A node has to have room for a minute of passes before its instances get the
// limit back, so a short run on a nearly full node moves nothing twice.
func TestCPURoomReturnsTheLimitOnceTheNodeHasKeptIt(t *testing.T) {
	// 2 + 0.1 requested of 3.5 CPU; the run takes the 1.4 left to 0.9.
	run := roomPod("cron-run", "starter", "n", true, "")
	cluster := newRoomCluster(t, roomNode("n", "3500m"), roomPod("pro", "pro", "n", true, ""), roomPod("free", "free", "n", true, ""), run)
	expect := func(passes int, limit, when string) {
		t.Helper()
		if got := cluster.pass(passes)["free"]; got != limit {
			t.Fatalf("%s: free runs under %s, want %s", when, got, limit)
		}
	}
	remove := func(pod *corev1.Pod) {
		t.Helper()
		if err := cluster.room.Client.Delete(t.Context(), pod); err != nil {
			t.Fatal(err)
		}
	}
	expect(1, "101m", "while the run is on")
	remove(run)
	expect(cpuRoomReturnPasses-1, "101m", "just after the run")
	again := roomPod("cron-run-2", "starter", "n", true, "")
	if err := cluster.room.Client.Create(t.Context(), again); err != nil {
		t.Fatal(err)
	}
	expect(1, "101m", "in the next run")
	remove(again)
	expect(cpuRoomReturnPasses-1, "101m", "just after the next run")
	expect(1, "400m", "a minute after it")
	if got := cluster.resized["free"]; got != 2 {
		t.Errorf("resized %d times, want once down and once back", got)
	}
}

// podCPURequest counts a pod as the scheduler does.
func TestPodCPURequestCountsAsTheScheduler(t *testing.T) {
	container := func(cpu string, always bool) corev1.Container {
		c := corev1.Container{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu)}}}
		if always {
			c.RestartPolicy = new(corev1.ContainerRestartPolicyAlways)
		}
		return c
	}
	for _, tc := range []struct {
		name string
		spec corev1.PodSpec
		want string
	}{
		{"containers add up", corev1.PodSpec{Containers: []corev1.Container{container("100m", false), container("250m", false)}}, "350m"},
		{"a larger init container", corev1.PodSpec{InitContainers: []corev1.Container{container("500m", false)}, Containers: []corev1.Container{container("100m", false)}}, "500m"},
		{"a sidecar runs beside both", corev1.PodSpec{InitContainers: []corev1.Container{container("50m", true), container("500m", false)}, Containers: []corev1.Container{container("100m", false)}}, "550m"},
		{"a sidecar beside the containers", corev1.PodSpec{InitContainers: []corev1.Container{container("50m", true)}, Containers: []corev1.Container{container("100m", false)}}, "150m"},
		{"the runtime's overhead", corev1.PodSpec{Containers: []corev1.Container{container("100m", false)}, Overhead: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m")}}, "110m"},
	} {
		if got := podCPURequest(&corev1.Pod{Spec: tc.spec}); got.Cmp(resource.MustParse(tc.want)) != 0 {
			t.Errorf("%s: %s, want %s", tc.name, got.String(), tc.want)
		}
	}
}
