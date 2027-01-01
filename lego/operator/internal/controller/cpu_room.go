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
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/types/tiers"
)

// +kubebuilder:rbac:groups="",resources=pods/resize,verbs=patch

const (
	cpuRoomInterval = 15 * time.Second
	// cpuRoomReturnPasses is how many passes in a row a node must have room
	// before its instances get their limit back: a minute, so that a cron run
	// each minute on a nearly full node does not move them twice a run.
	cpuRoomReturnPasses = 4
)

// cpuRoomMin is the CPU a node must have left that no pod requests for the
// instances on it to use more than their plan's. Measured on an 8-CPU node
// whose every instance computes without a pause (ADR053 § What a plan's CPU is
// worth): with 1 CPU left or more each paid instance gets 99 to 100% of its
// plan's, with half a CPU 98 to 99%, and with none 92 to 98%, because the
// kernel cannot give back at once what an idle moment lent.
var cpuRoomMin = resource.MustParse("1")

// CPURoom keeps a busy Free instance from taking CPU a paid one on its node is
// due (w8-routine/m1009). An instance starts under its tier's CPU limit, above the
// plan's CPU (tiers.ComputeTier.CPULimit). While its node has less than
// cpuRoomMin left unrequested, it runs on the plan's CPU once it has started,
// and gets the limit back when there is room. The limit is changed in the
// running pod, which restarts nothing.
type CPURoom struct {
	// Client is the manager's cached client.
	Client client.Client

	// roomy counts the passes in a row each node has had room for. An operator
	// that has just started counts from none, which only delays a return.
	roomy map[string]int
}

func (c *CPURoom) NeedLeaderElection() bool { return true }

func (c *CPURoom) Start(ctx context.Context) error {
	ctx = logf.IntoContext(ctx, logf.FromContext(ctx).WithName("cpu-room"))
	ticker := time.NewTicker(cpuRoomInterval)
	defer ticker.Stop()
	for {
		if err := c.pass(ctx); err != nil && ctx.Err() == nil {
			logf.FromContext(ctx).Error(err, "sharing nodes' spare CPU; retrying next pass")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (c *CPURoom) pass(ctx context.Context) error {
	var pods corev1.PodList
	// Every pod of the cluster, only read: settle patches a copy.
	if err := c.Client.List(ctx, &pods, client.UnsafeDisableDeepCopy); err != nil {
		return fmt.Errorf("list pods: %w", err)
	}
	requested := map[string]resource.Quantity{}
	above := map[string][]cpuRoomInstance{}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Spec.NodeName == "" || podEnded(pod) {
			continue
		}
		sum := requested[pod.Spec.NodeName]
		sum.Add(podCPURequest(pod))
		requested[pod.Spec.NodeName] = sum
		if instance, ok := cpuRoomInstanceOf(pod); ok {
			above[pod.Spec.NodeName] = append(above[pod.Spec.NodeName], instance)
		}
	}
	roomy := make(map[string]int, len(above))
	var failures []error
	for name, instances := range above {
		var node corev1.Node
		if err := c.Client.Get(ctx, types.NamespacedName{Name: name}, &node); err != nil {
			if !apierrors.IsNotFound(err) {
				failures = append(failures, fmt.Errorf("get Node %s: %w", name, err))
			}
			continue
		}
		left := node.Status.Allocatable[corev1.ResourceCPU].DeepCopy()
		left.Sub(requested[name])
		if left.Cmp(cpuRoomMin) >= 0 {
			roomy[name] = min(c.roomy[name]+1, cpuRoomReturnPasses)
		}
		for _, instance := range instances {
			if err := c.settle(ctx, instance, roomy[name]); err != nil {
				failures = append(failures, err)
			}
		}
	}
	c.roomy = roomy
	return errors.Join(failures...)
}

// settle gives instance the limit its node has had room for, for roomy passes.
// One that is starting, or starting again after a crash, runs under the higher
// limit either way: its start is what the limit is for, and it is over soon.
func (c *CPURoom) settle(ctx context.Context, instance cpuRoomInstance, roomy int) error {
	want := instance.most
	switch {
	case !instance.started, roomy >= cpuRoomReturnPasses:
	case roomy == 0:
		want = instance.held
	default:
		return nil // room, but not for long
	}
	if instance.limit.Cmp(want) == 0 {
		return nil
	}
	pod := instance.pod
	resized := pod.DeepCopy()
	resized.Spec.Containers[instance.container].Resources.Limits[corev1.ResourceCPU] = want
	err := c.Client.SubResource("resize").Patch(ctx, resized, client.StrategicMergeFrom(pod))
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("resize Pod %s/%s: %w", pod.Namespace, pod.Name, err)
	}
	logf.FromContext(ctx).Info("changed a running instance's CPU limit",
		"pod", client.ObjectKeyFromObject(pod), "node", pod.Spec.NodeName, "from", instance.limit.String(), "to", want.String())
	return nil
}

// cpuRoomInstance is an App instance that runs under a CPU limit above its
// plan's CPU.
type cpuRoomInstance struct {
	pod       *corev1.Pod
	container int // the app container's index
	started   bool
	// limit is the app container's now, most the plan's highest (CPULimit),
	// and held the lowest it can be taken to: the plan's CPU and one
	// thousandth of a CPU, because with the request and the limit equal the pod
	// would be of another QoS class, and Kubernetes refuses such a resize.
	limit, most, held resource.Quantity
}

// cpuRoomInstanceOf reads pod as such an instance. ok is false for a pod that
// is being deleted and for any whose limit is its request: a paid plan's, and a
// Free one from a template older than the higher limit.
func cpuRoomInstanceOf(pod *corev1.Pod) (instance cpuRoomInstance, ok bool) {
	if pod.Labels[labelApp] == "" || !pod.DeletionTimestamp.IsZero() {
		return cpuRoomInstance{}, false
	}
	for i := range pod.Spec.Containers {
		c := &pod.Spec.Containers[i]
		if c.Name != appContainerName {
			continue
		}
		request, limit := c.Resources.Requests[corev1.ResourceCPU], c.Resources.Limits[corev1.ResourceCPU]
		if limit.Cmp(request) <= 0 {
			return cpuRoomInstance{}, false
		}
		tier, known := templateTier(corev1.PodTemplateSpec{Spec: pod.Spec})
		if !known {
			return cpuRoomInstance{}, false
		}
		held := request.DeepCopy()
		held.Add(resource.MustParse("1m"))
		return cpuRoomInstance{pod: pod, container: i, started: containerStarted(pod, c.Name),
			limit: limit, most: resource.MustParse(tiers.Compute.CPULimit(tier)), held: held}, true
	}
	return cpuRoomInstance{}, false
}

// containerStarted reports a container whose startup check has passed since it
// last started.
func containerStarted(pod *corev1.Pod, name string) bool {
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == name {
			return status.Started != nil && *status.Started
		}
	}
	return false
}

// podCPURequest is the CPU the scheduler counts for pod: its containers' and
// sidecars' sum, or a larger init container's.
func podCPURequest(pod *corev1.Pod) resource.Quantity {
	var sum, sidecars, most resource.Quantity
	for _, c := range pod.Spec.InitContainers {
		request := c.Resources.Requests[corev1.ResourceCPU].DeepCopy()
		if c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			sidecars.Add(request)
			request = sidecars.DeepCopy()
		} else {
			request.Add(sidecars)
		}
		if request.Cmp(most) > 0 {
			most = request
		}
	}
	sum.Add(sidecars)
	for _, c := range pod.Spec.Containers {
		sum.Add(c.Resources.Requests[corev1.ResourceCPU])
	}
	if most.Cmp(sum) > 0 {
		sum = most
	}
	sum.Add(pod.Spec.Overhead[corev1.ResourceCPU])
	return sum
}
