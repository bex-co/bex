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

package drainguard

import (
	"context"
	"fmt"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/capi"
	"github.com/bex-co/bex/lego/operator/internal/placement"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DefaultSandboxMaxHold bounds the hold of a sandbox node, from its Machine's
// deletion: the 4 h an agent's turn may run in production
// (BEX_AGENT_TURN_TIMEOUT), then the 2 h an idle session's sandbox may stay open
// (idleTimeoutMinutes, 120 at most).
const DefaultSandboxMaxHold = 6 * time.Hour

// sandboxRecheck paces a held sandbox Machine: its hold lasts minutes to hours,
// and each look reads every node (steer.go).
const sandboxRecheck = 30 * time.Second

// sandboxPool reports a Machine of the sandbox pool. A sandbox cannot be
// started again elsewhere as an App can: a drain ends it, with the turn it runs
// and every file it has not delivered. So nothing is moved off such a node, and
// its hold waits for the sandboxes to end.
func (r *Reconciler) sandboxPool(m *unstructured.Unstructured) bool {
	return r.SandboxSelector != nil && r.SandboxSelector.Matches(labels.Set(m.GetLabels()))
}

// awaitSandboxes reports whether m's hold has a sandbox on node to wait for. It
// cordons node only once another node of the pool takes sandboxes. A rollout
// deletes a Machine after its replacement is Ready, but a MachineSet counts a
// Machine deleted by hand as one of its replicas until it is gone, and makes no
// other: cordoning that node would leave new sandboxes none for the whole hold.
func (r *Reconciler) awaitSandboxes(ctx context.Context, m *unstructured.Unstructured, node *corev1.Node) (bool, error) {
	running, err := r.sandboxesOnNode(ctx, node.Name)
	if err != nil {
		return false, err
	}
	replaced := node.Spec.Unschedulable
	if !replaced {
		if replaced, err = r.sandboxesFitElsewhere(ctx, m, running); err != nil {
			return false, err
		}
	}
	ends := "until no sandbox runs there"
	if !replaced {
		ends += "; it still takes new sandboxes, because no other node can"
	}
	r.announce(m, ends)
	if replaced && !node.Spec.Unschedulable {
		// Look again before releasing: the scheduler may have placed a sandbox
		// here just before the cordon.
		return true, r.cordon(ctx, node)
	}
	return len(running) > 0, nil
}

// sandboxesFitElsewhere reports a Ready node of another Machine of the pool, not
// being deleted, that would take every one of running.
func (r *Reconciler) sandboxesFitElsewhere(ctx context.Context, m *unstructured.Unstructured, running []corev1.Pod) (bool, error) {
	machines := capi.NewMachineList()
	if err := r.Machines.List(ctx, machines, client.MatchingLabelsSelector{Selector: r.SandboxSelector}); err != nil {
		return false, fmt.Errorf("list sandbox Machines: %w", err)
	}
	for i := range machines.Items {
		other := &machines.Items[i]
		name := capi.NodeOf(other)
		if other.GetName() == m.GetName() || other.GetDeletionTimestamp() != nil || name == "" {
			continue
		}
		var node corev1.Node
		if err := r.Workload.Get(ctx, client.ObjectKey{Name: name}, &node); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return false, err
		}
		if nodeReady(&node) && !node.Spec.Unschedulable && !slices.ContainsFunc(running, func(p corev1.Pod) bool {
			return !placement.NodeTakes(&node, p.Spec.Tolerations) || !placement.NodeMatches(&node, &p.Spec)
		}) {
			return true, nil
		}
	}
	return false, nil
}

func (r *Reconciler) sandboxesOnNode(ctx context.Context, node string) ([]corev1.Pod, error) {
	pods, err := r.podsOnNode(ctx, node, client.MatchingLabels{appv1alpha1.LabelRegime: appv1alpha1.RegimeSandbox})
	return slices.DeleteFunc(pods, func(p corev1.Pod) bool { return !runningSandbox(&p) }), err
}

// sandboxesWaitedFor names the sandboxes a node's hold waits for.
func (r *Reconciler) sandboxesWaitedFor(ctx context.Context, node string) ([]string, error) {
	running, err := r.sandboxesOnNode(ctx, node)
	names := make([]string, len(running))
	for i := range running {
		names[i] = running[i].Namespace + "/" + running[i].Name
	}
	return names, err
}

// runningSandbox reports the pod of a sandbox that has not ended. A suspended
// sandbox has no pod once its files are saved; until then its pod is their only
// copy (ADR042 D5) and counts. One being deleted does not, even when its paused
// container keeps the pod from ending.
func runningSandbox(pod *corev1.Pod) bool {
	return pod.Labels[appv1alpha1.LabelRegime] == appv1alpha1.RegimeSandbox && pod.DeletionTimestamp == nil &&
		pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed
}
