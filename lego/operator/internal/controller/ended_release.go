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
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Names the ReplicaSet to stop, where a Deployment's strategy can name only a
// number of instances, and grants no way to change what one runs.
// +kubebuilder:rbac:groups=apps,resources=replicasets/scale,verbs=update

// stopEndedRelease stops the instances of a release that ended before it served
// (releaseEnded) and that the rolling update leaves beside the one that serves.
// Kubernetes removes an old instance only while enough others are available, so
// with the served release down a canceled one (w8-routine/641) or a failed one
// (w8-routine/646) ran on, its lines in the same log, for as long as that lasted.
//
// It takes away nothing that answers requests. An ended release that may have
// answered one (mayAnswer) is left whole to the rolling update, which keeps it
// until the served release, or a newer one, is ready: with the served release
// down it is all the service has.
//
// halted ends the pass until the Deployment controller has seen what this one
// wrote, so that a newer release rolls only then. Nothing of the halted pass's
// release decision is stored: a later one takes it again. Behind a failed release
// that is still the newest nothing waits, and the pass goes on to its hold
// (actHoldVerdict), which keeps the served release going.
func (r *AppReconciler) stopEndedRelease(ctx context.Context, app *appv1alpha1.App) (res ctrl.Result, halted bool, err error) {
	canceled, _ := canceledReleaseGeneration(app)
	failed, _ := failedReleaseGeneration(app)
	if !releaseHasServed(app) || !app.RollsDeployment() ||
		(max(canceled, failed) <= successfulReleaseGeneration(app) && !overridesInFlight(app)) {
		return ctrl.Result{}, false, nil
	}
	dep := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKeyFromObject(app), dep); err != nil {
		err = client.IgnoreNotFound(err)
		return ctrl.Result{}, err != nil, err
	}
	template := dep.Spec.Template.Labels[labelRevision]
	if serving := app.Status.ServingNetwork; serving != nil && serving.Revision != template {
		// The Services stayed with an ended release that alone answered. Once the
		// served one does they follow it, whatever a newer release waits for.
		if err := r.restoreServedRouting(ctx, app); err != nil {
			return ctrl.Result{}, true, err
		}
	}
	ended, err := r.endedReplicaSets(ctx, app, dep)
	if err != nil {
		return ctrl.Result{}, true, err
	}
	if len(ended) == 0 {
		return ctrl.Result{}, false, nil
	}
	again := ctrl.Result{RequeueAfter: settledReleaseRequeue}
	held := failedRolloutOverServed(app)
	if releaseEnded(app, template) {
		// The Deployment still rolls it, and would start it again. The Services
		// never left the served release: one they were moved to has answered.
		if held || !servedGivesWay(app, dep, time.Now()) {
			return ctrl.Result{}, false, nil
		}
		restored, _, err := r.restoreServedTemplate(ctx, app, dep, specReplicas(dep))
		return again, restored || err != nil, err
	}
	if dep.Status.ObservedGeneration < dep.Generation {
		return again, !held, nil // its status update brings the next pass
	}
	for i := range ended {
		rs := &ended[i]
		err := r.stopReplicaSet(ctx, rs)
		switch {
		case apierrors.IsConflict(err):
			// It changed since it was read, perhaps because an instance turned
			// ready: a pass that reads it again decides.
			r.wakeApp(client.ObjectKeyFromObject(app))
		case err != nil && !apierrors.IsNotFound(err):
			// Any other refusal is never worth the release that waits.
			logf.FromContext(ctx).Error(err, "stop the instances of a release that ended before it served", "app", app.Name, "replicaSet", rs.Name)
			continue
		}
		halted = !held
	}
	return again, halted, nil
}

// servedGivesWay reports that the newer release app has adopted, written over an
// ended one, would take the served release's instances. Kubernetes makes room by
// removing the oldest instances that are not available, and with the served
// release down those are its own, so the ended release would outlive them. The
// served template goes back first: the ended release then makes the room, and the
// served one can still recover beside the newer.
//
// Not when the newer release would wait for it there (actStartServed): a deploy
// that a cancel lets go starts at once. Nor for a disk, whose rollout stopped the
// served instance to begin with.
func servedGivesWay(app *appv1alpha1.App, dep *appsv1.Deployment, now time.Time) bool {
	f := releaseObservation{dep: dep}.facts(app)
	return f.newer && app.Spec.Disk == nil && !f.unavailableSince.IsZero() && (f.ready || f.servedBudgetSpent(now))
}

// endedReplicaSets lists dep's ReplicaSets that hold instances of a release that
// ended before it served, without those that may answer requests. One scaled to
// zero stays listed until the ReplicaSet controller, and so the Deployment
// controller, which shares its cache, has seen that.
func (r *AppReconciler) endedReplicaSets(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) ([]appsv1.ReplicaSet, error) {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return nil, nil
	}
	var sets appsv1.ReplicaSetList
	if err := r.List(ctx, &sets, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return nil, err
	}
	var ended []appsv1.ReplicaSet
	for i := range sets.Items {
		rs := &sets.Items[i]
		stopped := ptr.Deref(rs.Spec.Replicas, 1) == 0 && rs.Status.ObservedGeneration >= rs.Generation
		if stopped || !metav1.IsControlledBy(rs, dep) || !releaseEnded(app, rs.Spec.Template.Labels[labelRevision]) {
			continue
		}
		answers, err := r.mayAnswer(ctx, app, rs)
		if err != nil {
			return nil, err
		}
		if !answers {
			ended = append(ended, *rs)
		}
	}
	return ended, nil
}

// mayAnswer reports whether an instance of rs answers requests (a worker's does
// its work), or may have: one that is Ready, or has been since it started. An
// instance that failed a check, or restarted, answers again in seconds. One much
// younger than rs took the place of an instance that may have answered, on a node
// that was lost or drained.
//
// Through an image's rollout the Services can name the release they send to
// (privateServiceProjection). One they leave out answers nobody, ready or not.
//
// It reads past the cache, and after rs was read: an instance that has turned
// ready since is refused by the write that would stop it (stopReplicaSet), as
// soon as the ReplicaSet counts it.
func (r *AppReconciler) mayAnswer(ctx context.Context, app *appv1alpha1.App, rs *appsv1.ReplicaSet) (bool, error) {
	reader := cmp.Or(r.APIReader, client.Reader(r.Client))
	if app.Spec.InternallyAddressable() {
		svc := &corev1.Service{}
		if err := reader.Get(ctx, client.ObjectKeyFromObject(app), svc); client.IgnoreNotFound(err) != nil {
			return false, err
		}
		if pinned := svc.Spec.Selector[labelRevision]; pinned != "" && pinned != rs.Spec.Template.Labels[labelRevision] {
			return false, nil
		}
	}
	var pods corev1.PodList
	if err := reader.List(ctx, &pods, client.InNamespace(rs.Namespace), client.MatchingLabels(rs.Spec.Selector.MatchLabels)); err != nil {
		return false, err
	}
	return slices.ContainsFunc(pods.Items, func(pod corev1.Pod) bool {
		return podReadySinceStart(&pod) || pod.CreationTimestamp.Sub(rs.CreationTimestamp.Time) > firstInstancesWithin
	}), nil
}

// firstInstancesWithin bounds how long after a ReplicaSet its first instances are
// created, which takes its controller well under a second.
const firstInstancesWithin = 10 * time.Second

// podReadySinceStart reports whether the pod is Ready or has been since it
// started. The kubelet's first sync stamps Ready=False and startTime together, and
// only a change of Ready moves its time. podEverReady allows that first stamp half
// a minute, in which an instance can turn ready and fail a check.
func podReadySinceStart(pod *corev1.Pod) bool {
	ready := podReadyCondition(pod)
	if ready == nil {
		return false // no kubelet has started it
	}
	return ready.Status != corev1.ConditionFalse || pod.Status.StartTime == nil || ready.LastTransitionTime.After(pod.Status.StartTime.Time)
}

// stopReplicaSet scales rs to zero as it was read: a write to it since, such as
// the count of an instance that turned ready, makes this a conflict.
func (r *AppReconciler) stopReplicaSet(ctx context.Context, rs *appsv1.ReplicaSet) error {
	if ptr.Deref(rs.Spec.Replicas, 1) == 0 {
		return nil
	}
	scale := &autoscalingv1.Scale{ObjectMeta: metav1.ObjectMeta{Name: rs.Name, Namespace: rs.Namespace, UID: rs.UID, ResourceVersion: rs.ResourceVersion}}
	if err := r.SubResource("scale").Update(ctx, rs, client.WithSubResourceBody(scale)); err != nil {
		return err
	}
	logf.FromContext(ctx).Info("stopped the instances of a release that ended before it served", "replicaSet", rs.Name, "revision", rs.Spec.Template.Labels[labelRevision])
	return nil
}
