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
	"slices"
	"time"
	"unicode/utf8"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cronRunTransientPullTimeout bounds how long a cron run's Pod may keep
// retrying a transient registry error (429 rate limit, 5xx, network timeout,
// or bare backoff), or a container the runtime cannot create, before the run
// fails with CronRunReasonImagePullFailed instead of
// hanging until the 12-hour execution deadline (w35/m932). Render
// retries throttled pulls without publishing a bound; 10 minutes gives
// transient blips room to clear while freeing the next scheduled slot.
const cronRunTransientPullTimeout = 10 * time.Minute

// cronFailureMessageMaxBytes bounds CronRun.FailureMessage in App.status.runs
// so an unusually long kubelet message cannot bloat status while every
// formatted DeployReason sentence fits untruncated.
const cronFailureMessageMaxBytes = 1024

// cronPullCheck is the image-pull / container-config observation for one
// active cron run Job.
type cronPullCheck struct {
	failed       bool
	message      string
	image        string
	requeueAfter time.Duration
}

// listCronJobPods lists the Pods belonging to job by its controller-uid label
// (not the Job name, so a recreated Job can never borrow an earlier run's Pod).
func (r *AppReconciler) listCronJobPods(ctx context.Context, job *batchv1.Job) ([]corev1.Pod, error) {
	if job == nil || job.UID == "" {
		return nil, nil
	}
	var pods corev1.PodList
	if err := r.buildPlaneClient().List(ctx, &pods, client.InNamespace(job.Namespace),
		client.MatchingLabels{batchv1.ControllerUidLabel: string(job.UID)}); err != nil {
		return nil, err
	}
	return pods.Items, nil
}

// cronPodContainerStartedAt returns the earliest observed start time of the
// app container across pods (running.startedAt or terminated.startedAt,
// RFC3339 UTC), or "" when the container has not started (w35/m934).
func cronPodContainerStartedAt(pods []corev1.Pod) string {
	var earliest time.Time
	for i := range pods {
		for _, cs := range pods[i].Status.ContainerStatuses {
			if cs.Name != appContainerName {
				continue
			}
			var started time.Time
			switch {
			case cs.State.Running != nil && !cs.State.Running.StartedAt.IsZero():
				started = cs.State.Running.StartedAt.Time
			case cs.State.Terminated != nil && !cs.State.Terminated.StartedAt.IsZero():
				started = cs.State.Terminated.StartedAt.Time
			}
			if !started.IsZero() && (earliest.IsZero() || started.Before(earliest)) {
				earliest = started
			}
		}
	}
	if earliest.IsZero() {
		return ""
	}
	return earliest.UTC().Format(time.RFC3339)
}

// observeCronRunContainerStartFromPods captures the run's app container start
// time from pods and marks ContainerStartTracked when this operator has
// authoritatively observed whether the container started (w35/m934). A
// newly-settled JobComplete with no Pods remaining (e.g. Pod GC'd before first
// sight) leaves ContainerStartTracked false so readers fall back to StartedAt.
func observeCronRunContainerStartFromPods(run *appv1alpha1.CronRun, pods []corev1.Pod) {
	if run.ContainerStartedAt == "" {
		run.ContainerStartedAt = cronPodContainerStartedAt(pods)
	}
	if run.ContainerStartedAt != "" {
		run.ContainerStartTracked = true
		return
	}
	if run.StartedAt == "" {
		return
	}
	if run.Status == appv1alpha1.CronRunRunning ||
		run.Status == appv1alpha1.CronRunCanceled ||
		run.FailureReason == appv1alpha1.CronRunReasonImagePullFailed ||
		len(pods) > 0 {
		run.ContainerStartTracked = true
	}
}

// checkCronPodsPullFailure inspects a Job's active Pods for a permanent
// image-pull failure (past predeploy.ImagePullGrace, or immediate for
// InvalidImageName), an unresolved container configuration
// (CreateContainerConfigError past predeploy.ImagePullGrace), a container the
// runtime still cannot create cronRunTransientPullTimeout after its Pod was
// scheduled (CreateContainerError), or a transient
// pull failure that has exhausted cronRunTransientPullTimeout. Unschedulable
// Pods waiting for a node pool to scale from zero have no pull/config Waiting
// state and are never failed here.
func (r *AppReconciler) checkCronPodsPullFailure(ctx context.Context, pods []corev1.Pod, fallbackImage string, now time.Time) cronPullCheck {
	var wait time.Duration
	for i := range pods {
		check := r.cronPodPullFailure(ctx, &pods[i], fallbackImage, now)
		if check.failed {
			return check
		}
		if check.requeueAfter > 0 && (wait == 0 || check.requeueAfter < wait) {
			wait = check.requeueAfter
		}
	}
	return cronPullCheck{requeueAfter: wait}
}

// cronPodPullFailure classifies one active cron run Pod's Waiting app container
// state against predeploy.PermanentPullFailure, CreateContainerConfigError,
// CreateContainerError and cronRunTransientPullTimeout.
func (r *AppReconciler) cronPodPullFailure(ctx context.Context, pod *corev1.Pod, fallbackImage string, now time.Time) cronPullCheck {
	if !pod.DeletionTimestamp.IsZero() {
		return cronPullCheck{}
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name != appContainerName || cs.State.Waiting == nil {
			continue
		}
		w := cs.State.Waiting
		created := pod.CreationTimestamp.Time
		image := cmp.Or(cs.Image, containerImage(pod, appContainerName), fallbackImage)
		switch w.Reason {
		case reasonInvalidImageName:
			msg := "image reference is invalid: " + w.Message
			if image != "" {
				msg = fmt.Sprintf("image reference is invalid: %s: %s", image, w.Message)
			}
			return cronPullCheck{failed: true, message: truncateCronFailureMessage(msg), image: image}
		case createContainerConfigError:
			if created.IsZero() {
				return cronPullCheck{}
			}
			if rem := created.Add(predeploy.ImagePullGrace).Sub(now); rem > 0 {
				return cronPullCheck{requeueAfter: rem}
			}
			msg := "container configuration cannot be resolved: " + w.Message +
				" — a referenced Secret or ConfigMap must exist in this service's own namespace and carry the referenced key. " +
				"A linked Postgres or Key Value provides its Secret once the instance is provisioned."
			return cronPullCheck{failed: true, message: truncateCronFailureMessage(msg), image: image}
		case createContainerError:
			// The kubelet's next try may pass: a container that starts on a new
			// node before the node has its seccomp profile waits like this for
			// some seconds. The run gets the bound of a pull that may pass,
			// from scheduling, so that the wait for that node does not use it up.
			scheduled := boundAt(pod)
			if scheduled.IsZero() {
				return cronPullCheck{}
			}
			if rem := scheduled.Add(cronRunTransientPullTimeout).Sub(now); rem > 0 {
				return cronPullCheck{requeueAfter: rem}
			}
			// The runtime's text can name the node's own paths, so it is logged.
			logf.FromContext(ctx).Info("a cron run's container could not be created", "pod", pod.Name, "image", image, "kubelet", w.Message)
			return cronPullCheck{failed: true, message: "The image was pulled, but the run's container could not be created. " + uncreatedContainerAdvice + ".", image: image}
		case "ErrImagePull", imagePullBackOff:
			if created.IsZero() {
				return cronPullCheck{}
			}
			if !predeploy.PermanentPullFailure(w, created, now) {
				deadline := cronRunTransientPullTimeout
				if predeploy.PermanentPullStatus(w.Message) {
					deadline = predeploy.ImagePullGrace
				}
				if rem := created.Add(deadline).Sub(now); rem > 0 {
					return cronPullCheck{requeueAfter: rem}
				}
			}
			withImage := cs
			withImage.Image = image
			return cronPullCheck{failed: true, message: truncateCronFailureMessage(appv1alpha1.TerminalStallText(r.pullFailureMessage(ctx, pod, withImage))), image: image}
		}
	}
	return cronPullCheck{}
}

// reconcileCronJobPullFailure evaluates one owned, unsettled cron Job for a
// terminal image-pull, container-config or container-create failure, persists
// the Failed run in App.status.runs before foreground-deleting the Job, and
// re-issues deletion on recovery if a prior pass crashed between recording and
// deleting.
func (r *AppReconciler) reconcileCronJobPullFailure(
	ctx context.Context,
	app *appv1alpha1.App,
	job *batchv1.Job,
	run *appv1alpha1.CronRun,
	pods []corev1.Pod,
	fallbackImage string,
	now time.Time,
) (requeue time.Duration, deleting bool, err error) {
	switch {
	case run.Status == appv1alpha1.CronRunFailed && run.FailureReason == appv1alpha1.CronRunReasonImagePullFailed:
		if err := r.stopFailedCronJob(ctx, app, job); err != nil {
			return 0, false, err
		}
		return 0, true, nil
	case run.Status == appv1alpha1.CronRunRunning && job.DeletionTimestamp.IsZero():
		check := r.checkCronPodsPullFailure(ctx, pods, fallbackImage, now)
		if !check.failed {
			return check.requeueAfter, false, nil
		}
		finished := now.UTC()
		if job.Status.StartTime != nil && finished.Before(job.Status.StartTime.Time) {
			finished = job.Status.StartTime.UTC()
		}
		run.Status = appv1alpha1.CronRunFailed
		run.FinishedAt = finished.Format(time.RFC3339)
		run.FailureReason = appv1alpha1.CronRunReasonImagePullFailed
		run.FailureMessage = check.message
		run.Image = check.image
		if run.StartedAt != "" {
			run.ContainerStartTracked = true
		}
		if err := r.recordFailedCronJob(ctx, app, *run); err != nil {
			return 0, false, err
		}
		if err := r.stopFailedCronJob(ctx, app, job); err != nil {
			return 0, false, err
		}
		return 0, true, nil
	}
	return 0, false, nil
}

// recordFailedCronJob persists a Failed status.runs entry before deleting its
// backing Job so a crash or immediate GC after deletion never loses the run's
// failure reason, message or image. No-op once the run is already Failed.
func (r *AppReconciler) recordFailedCronJob(ctx context.Context, app *appv1alpha1.App, run appv1alpha1.CronRun) error {
	if idx := slices.IndexFunc(app.Status.Runs, func(existing appv1alpha1.CronRun) bool { return existing.Name == run.Name }); idx >= 0 && app.Status.Runs[idx].Status == appv1alpha1.CronRunFailed {
		return nil
	}
	return r.patchAppStatus(ctx, app, func(status *appv1alpha1.AppStatus) {
		if idx := slices.IndexFunc(status.Runs, func(existing appv1alpha1.CronRun) bool { return existing.Name == run.Name }); idx < 0 {
			status.Runs = append(status.Runs, run)
		} else {
			status.Runs[idx] = run
		}
	})
}

// stopFailedCronJob ends a cron Job whose image could not be pulled so its
// Pod stops retrying and the next scheduled slot can run on time. Only
// App-controlled manual Jobs are suspended first; bex-operator-workloads
// refuses patching a CronJob-controlled Job, so scheduled Jobs are deleted
// directly with foreground propagation (same boundary as cancelRequestedCronRun).
func (r *AppReconciler) stopFailedCronJob(ctx context.Context, app *appv1alpha1.App, job *batchv1.Job) error {
	if !job.DeletionTimestamp.IsZero() {
		return nil
	}
	if metav1.IsControlledBy(job, app) && !ptr.Deref(job.Spec.Suspend, false) {
		before := job.DeepCopy()
		job.Spec.Suspend = new(true)
		if err := r.buildPlaneClient().Patch(ctx, job, client.MergeFrom(before)); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	if err := r.buildPlaneClient().Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return nil
}

// manualFailedPullPending reports whether the current spec.runAt manual run
// already ended with CronRunReasonImagePullFailed while its foreground-deleted
// Job still exists, keeping the CronJob schedule paused until the Job finishes
// deleting so no scheduled slot overlaps its terminating Pod.
func (r *AppReconciler) manualFailedPullPending(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if app.Spec.RunAt == "" {
		return false, nil
	}
	for _, run := range app.Status.Runs {
		if run.Status != appv1alpha1.CronRunFailed || run.FailureReason != appv1alpha1.CronRunReasonImagePullFailed ||
			!isManualRunJob(app.Name, app.Spec.RunAt, run.Name) {
			continue
		}
		err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: run.Name}, &batchv1.Job{})
		if err == nil {
			return true, nil
		}
		if !apierrors.IsNotFound(err) {
			return false, err
		}
		return false, nil
	}
	return false, nil
}

func containerImage(pod *corev1.Pod, name string) string {
	for _, c := range pod.Spec.Containers {
		if c.Name == name {
			return c.Image
		}
	}
	return ""
}

func truncateCronFailureMessage(msg string) string {
	if len(msg) <= cronFailureMessageMaxBytes {
		return msg
	}
	cut := cronFailureMessageMaxBytes
	for cut > 0 && !utf8.RuneStart(msg[cut]) {
		cut--
	}
	return msg[:cut]
}

// applyCronJobRunPolicy sets the shared Job execution policy for both
// scheduled and manual cron runs: one execution only (backoffLimit=0, w8/028),
// Render's 12-hour limit (w5/m109), and a DisruptionTarget PodFailurePolicy
// (w35/m933) whose sole FailJob rule makes JobReasonPodFailurePolicy survive
// immediate Pod deletion after API eviction, preemption, or taint deletion.
func applyCronJobRunPolicy(spec *batchv1.JobSpec) {
	spec.BackoffLimit = new(int32(cronRunBackoffLimit))
	spec.ActiveDeadlineSeconds = new(cronRunActiveDeadlineSeconds)
	spec.PodFailurePolicy = &batchv1.PodFailurePolicy{
		Rules: []batchv1.PodFailurePolicyRule{{
			Action: batchv1.PodFailurePolicyActionFailJob,
			OnPodConditions: []batchv1.PodFailurePolicyOnPodConditionsPattern{{
				Type:   corev1.DisruptionTarget,
				Status: corev1.ConditionTrue,
			}},
		}},
	}
}

// observeCronRunFailure records why a terminal run failed — or reclassifies a
// JobComplete run whose Pod was disrupted and exited 0 on SIGTERM as
// Failed/Evicted (w4/m114, w35/m933). observeCronRuns calls it once, on the
// pass that first sees the run terminal, while the Job's Pod still exists, and
// carries the result forward from status: Kubernetes garbage-collects terminal
// Jobs and their Pods, so a later probe can only miss.
func (r *AppReconciler) observeCronRunFailure(ctx context.Context, job *batchv1.Job, run *appv1alpha1.CronRun) {
	if observeCronRunFailureFromJob(job, run) {
		return
	}
	pods, err := r.listCronJobPods(ctx, job)
	if err != nil {
		return
	}
	observeCronRunFailureFromPods(run, pods)
}

// observeCronRunFailureForPods applies Job-level failure reasons first, then
// inspects the already-listed Pods for disruption or container exit causes.
func observeCronRunFailureForPods(job *batchv1.Job, run *appv1alpha1.CronRun, pods []corev1.Pod) {
	if observeCronRunFailureFromJob(job, run) {
		return
	}
	observeCronRunFailureFromPods(run, pods)
}

// observeCronRunFailureFromJob handles cases resolved without inspecting Pods.
// Returns true when no Pod inspection is needed.
func observeCronRunFailureFromJob(job *batchv1.Job, run *appv1alpha1.CronRun) bool {
	if run.FailureReason != "" {
		return true
	}
	switch run.Status {
	case appv1alpha1.CronRunFailed:
		switch execution.JobFailedReason(job) {
		case batchv1.JobReasonDeadlineExceeded:
			run.FailureReason = appv1alpha1.CronRunReasonDeadlineExceeded
			return true
		case batchv1.JobReasonPodFailurePolicy:
			run.FailureReason = appv1alpha1.CronRunReasonEvicted
			return true
		}
		return false
	case appv1alpha1.CronRunSucceeded:
		// A process that caught SIGTERM during an API eviction, preemption, or
		// taint-manager deletion and exited 0 lets Kubernetes mark the Job
		// Complete even though its Pod carries DisruptionTarget=True. Probe the
		// Pod once on settlement so the run reports Failed/Evicted instead of
		// success and never advances LastSuccessfulRunAt.
		return false
	default:
		return true
	}
}

func observeCronRunFailureFromPods(run *appv1alpha1.CronRun, pods []corev1.Pod) {
	for i := range pods {
		if run.Status == appv1alpha1.CronRunSucceeded {
			if cronPodEvicted(&pods[i]) {
				run.Status = appv1alpha1.CronRunFailed
				run.FailureReason, run.ExitCode, run.MemoryLimit = appv1alpha1.CronRunReasonEvicted, nil, ""
				return
			}
			continue
		}
		if reason, exit, memoryLimit := cronPodFailure(&pods[i]); reason != "" {
			run.FailureReason, run.ExitCode, run.MemoryLimit = reason, exit, memoryLimit
			return
		}
	}
}

// podDisrupted reports whether Kubernetes marked pod as a disruption target
// (Eviction API, scheduler preemption, taint-manager deletion, or kubelet
// node-pressure eviction).
func podDisrupted(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// cronPodEvicted reports whether a run Pod was disrupted or evicted by kubelet.
func cronPodEvicted(pod *corev1.Pod) bool {
	return podDisrupted(pod) || pod.Status.Reason == podReasonEvicted
}

// cronPodFailure maps one run Pod onto the failure vocabulary, or "" when the
// Pod says nothing about a failure (still running, or exited 0 without a
// platform disruption). DisruptionTarget is read first so an API eviction,
// preemption, or taint-manager deletion reports Evicted even when the command
// exited 0 or 143/137 on SIGTERM (w35/m933). For an OOM-killed app container
// it also captures that container's memory limit ("512Mi", "2Gi") so later
// plan changes never rewrite historical OOM events (w22/m848).
func cronPodFailure(pod *corev1.Pod) (string, *int32, string) {
	if cronPodEvicted(pod) {
		return appv1alpha1.CronRunReasonEvicted, nil, ""
	}
	for _, cs := range pod.Status.ContainerStatuses {
		t := cs.State.Terminated
		if cs.Name != appContainerName || t == nil {
			continue
		}
		exit := t.ExitCode
		if t.Reason == containerReasonOOMKilled {
			return appv1alpha1.CronRunReasonOOMKilled, &exit, containerMemoryLimit(pod, appContainerName)
		}
		if exit != 0 {
			return appv1alpha1.CronRunReasonNonZeroExit, &exit, ""
		}
	}
	return "", nil, ""
}
