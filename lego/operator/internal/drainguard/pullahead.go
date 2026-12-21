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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/placement"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Pulling ahead of a move (w9/m1194). A disk service cannot overlap two
// instances, so the drain takes it down, and what its new instance still has to
// fetch is downtime: on a node the roll has just added, that is the whole image,
// behind the pulls of everything else that moved there. So drain-guard tells the
// operator which node is about to be drained (placement.MovingFromAnnotation),
// the operator pulls the instance's images onto the node it will move to
// (disk_prepull.go), and the hold lasts until that pull has ended.
//
// It only ever shortens an outage: no pull, a failed one or a slow one ends the
// wait, and the drain goes on as it would without.
const (
	// pullStartBound is how long the operator has to start a pull and the
	// scheduler to place it.
	pullStartBound = 15 * time.Second
	// pullBound is how long a pull may hold the drain. The largest pull of a
	// built image new to its node on production took 48.9 s (w6/m595), and a
	// pull can wait behind others.
	pullBound = 90 * time.Second
)

// pullsAhead gives the operator notice for each of disks, the disk services
// with a Ready instance on node, and names those whose images are still being
// pulled elsewhere. A failure costs a service its pull, never the roll its drain.
func (r *Reconciler) pullsAhead(ctx context.Context, node string, disks []appsv1.Deployment) []string {
	var pulling []string
	for i := range disks {
		key := client.ObjectKeyFromObject(&disks[i])
		wait, err := r.pullAhead(ctx, node, &disks[i])
		if err != nil {
			logf.FromContext(ctx).Error(err, "draining a disk service without its images pulled ahead", "deployment", key)
		}
		if wait {
			pulling = append(pulling, key.String())
		}
	}
	return pulling
}

func (r *Reconciler) pullAhead(ctx context.Context, node string, dep *appsv1.Deployment) (bool, error) {
	from, noticed := placement.ReadMovingFrom(dep.Annotations)
	if from != node {
		before := dep.DeepCopy()
		metav1.SetMetaDataAnnotation(&dep.ObjectMeta, placement.MovingFromAnnotation, placement.MovingFrom(node, r.now()))
		if err := r.Workload.Patch(ctx, dep, client.MergeFrom(before)); err != nil {
			if apierrors.IsNotFound(err) {
				return false, nil
			}
			return false, fmt.Errorf("give notice of the move: %w", err)
		}
		logf.FromContext(ctx).Info("asked for a disk service's images on the node it will move to", "deployment", client.ObjectKeyFromObject(dep))
		return true, nil
	}
	waited := r.now().Sub(noticed)
	if waited >= pullBound {
		return false, nil
	}
	var pods corev1.PodList
	if err := r.Workload.List(ctx, &pods, client.InNamespace(dep.Namespace),
		client.MatchingLabels{appLabel: dep.Name, componentLabel: appv1alpha1.ComponentDiskPrePull}); err != nil {
		return false, fmt.Errorf("list the pull's pods: %w", err)
	}
	// An older pod is a deploy's.
	i := slices.IndexFunc(pods.Items, func(p corev1.Pod) bool { return !p.CreationTimestamp.Time.Before(noticed) })
	if i < 0 || pods.Items[i].Spec.NodeName == "" {
		return waited < pullStartBound, nil
	}
	return pullRunning(&pods.Items[i]), nil
}

// pullRunning reports a pull that has neither ended nor failed. The kubelet
// retries a failed one for as long as the pod is there.
func pullRunning(pod *corev1.Pod) bool {
	if pod.DeletionTimestamp != nil || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
		return false
	}
	return !slices.ContainsFunc(pod.Status.ContainerStatuses, func(c corev1.ContainerStatus) bool {
		return c.State.Waiting != nil && (c.State.Waiting.Reason == "ErrImagePull" || c.State.Waiting.Reason == appv1alpha1.ReasonImagePullBackOff)
	})
}
