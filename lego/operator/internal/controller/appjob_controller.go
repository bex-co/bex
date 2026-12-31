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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// appjob_controller.go runs one-off jobs (w6/m998, render.com/docs/one-off-jobs):
// each AppJob bex-api writes becomes one Kubernetes Job in its App's namespace,
// built the way the App's cron runs and pre-deploy steps are, and its state is
// mirrored back onto the AppJob for bex-api to read.
//
// The Job is controlled by the App, as a cron job's manual run and a pre-deploy
// Job are, so the workload admission policy admits it under the App's own
// grammar (container policy, serving pool), and deleting the App deletes it.
// It is also owned, not controlled, by its AppJob; the AppJob's finalizer
// deletes it when the AppJob goes, which is how a job is canceled. Nothing the
// App's own reconcile does selects it: the Job carries no app.bex.co/app label
// (cron history and preemption list Jobs by it) and its pod has no revision
// label, so a redeploy, a suspend or a scale leave it running, as Render's do.

const (
	// appJobRetention is how long a finished AppJob stays. bex-api's job
	// record is the durable history; it reads the end within seconds.
	appJobRetention = 24 * time.Hour
	// appJobTTLSeconds reaps a finished Job and its pod after an hour, as a
	// pre-deploy Job's: the job's lines are in the log store by then.
	appJobTTLSeconds = 3600
	// appJobResync re-reads a job in flight even when no event arrives.
	appJobResync = time.Minute
	// appJobStartLimit is how long after its pod was scheduled a job may keep
	// failing to start, on its image's pull, on a variable whose Secret does
	// not exist or on a container that cannot be created, before it ends: a
	// pre-deploy step's 30 minutes. Counted from scheduling, so the wait for a
	// node is free. A registry's refusal ends the job sooner
	// (predeploy.PermanentPullFailure).
	appJobStartLimit = 30 * time.Minute
)

// createContainerError is the kubelet's Waiting reason for a container the
// runtime could not create, for example one whose image sets a USER that the
// image does not have. It aliases the canonical key in lego/types
// (v1alpha1), which the backend also reads.
const createContainerError = appv1alpha1.ReasonCreateContainerError

// uncreatedContainerAdvice is what the user can check when a one-off job or a
// cron run ends on createContainerError, or a service's rollout stalls on it.
const uncreatedContainerAdvice = "If the image sets a USER, check that the image has that user"

// AppJobReconciler reconciles AppJob objects.
type AppJobReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Apps builds the job's pod exactly as the App's own workloads are built.
	Apps *AppReconciler
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

func (r *AppJobReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// errAppJobNotRunnable marks a job that can never start. It ends Failed with
// the error's message rather than retrying.
var errAppJobNotRunnable = errors.New("job cannot run")

// +kubebuilder:rbac:groups=app.bex.co,resources=appjobs,verbs=get;list;watch;update;patch;delete
// +kubebuilder:rbac:groups=app.bex.co,resources=appjobs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=app.bex.co,resources=appjobs/finalizers,verbs=update

func (r *AppJobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	job := &appv1alpha1.AppJob{}
	if err := r.Get(ctx, req.NamespacedName, job); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !job.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.finalize(ctx, job)
	}
	if controllerutil.AddFinalizer(job, appv1alpha1.AppJobFinalizer) {
		if err := r.Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
	}
	switch {
	case job.Status.Phase.Terminal():
		// The status write can have succeeded before cleanup failed.
		if err := r.Apps.deleteAppJobConfig(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return r.expire(ctx, job)
	case job.Status.JobName == "":
		return r.start(ctx, job)
	default:
		return r.observe(ctx, job)
	}
}

// start creates the job's Kubernetes Job, after copying the configuration it
// runs with. A pass that fails after the Job was created finds it again: the
// copies are made once and the Job's create is idempotent by name.
func (r *AppJobReconciler) start(ctx context.Context, job *appv1alpha1.AppJob) (ctrl.Result, error) {
	app := &appv1alpha1.App{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: job.Spec.AppName}, app); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonServiceNotFound, "The job's service no longer exists.", nil)
		}
		return ctrl.Result{}, err
	}
	// The same boundary the App's own reconcile keeps (codex-security 2026-08
	// F11): an App outside its workspace's namespace runs nothing.
	if !r.Apps.canonicalNamespace(app) || !app.DeletionTimestamp.IsZero() ||
		(job.Spec.ConfigSnapshot && !job.OwnedByApp(app)) {
		return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonServiceNotFound, "The job's service no longer exists.", nil)
	}
	tmpl, image, err := r.Apps.appJobPodTemplate(ctx, app, job)
	if errors.Is(err, errProtectedSecretRef) {
		return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonProtectedSecretReference, "The job's service names a Secret that services and jobs may not use.", nil)
	}
	if errors.Is(err, errJobConfigPending) {
		// A submitter that died before committing the snapshot must never
		// leave a pending job (or its partial inputs) indefinitely.
		if r.now().Sub(job.CreationTimestamp.Time) < 2*time.Minute {
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonConfigUnavailable, "The job configuration was not saved.", nil)
	}
	if errors.Is(err, errAppJobNotRunnable) {
		return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonReleaseUnavailable, err.Error(), nil)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if !job.Spec.ConfigSnapshot {
		if err := r.Apps.snapshotAppJobConfig(ctx, job, &tmpl.Spec); err != nil {
			return ctrl.Result{}, err
		}
	}
	kj := appJobKubernetesJob(app, job, tmpl)
	if err := r.Create(ctx, kj); err != nil && !apierrors.IsAlreadyExists(err) {
		return ctrl.Result{}, fmt.Errorf("create job %s: %w", kj.Name, err)
	}
	job.Status.Phase = appv1alpha1.AppJobPending
	job.Status.JobName = kj.Name
	job.Status.Image = image
	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}
	logf.FromContext(ctx).Info("one-off job started", "job", job.Name, "app", app.Name, "tier", job.Spec.Tier)
	return ctrl.Result{RequeueAfter: appJobResync}, nil
}

// observe mirrors the Kubernetes Job's state onto the AppJob.
func (r *AppJobReconciler) observe(ctx context.Context, job *appv1alpha1.AppJob) (ctrl.Result, error) {
	kj := &batchv1.Job{}
	key := client.ObjectKey{Namespace: job.Namespace, Name: job.Status.JobName}
	err := r.Get(ctx, key, kj)
	if apierrors.IsNotFound(err) {
		// Past the cache before calling it lost: the pass after start() can
		// run before the cache has seen the Job it created.
		err = r.Apps.buildPlaneClient().Get(ctx, key, kj)
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, r.end(ctx, job, appv1alpha1.AppJobFailed, appv1alpha1.AppJobReasonJobLost, "The job's run was removed before it finished.", nil)
		}
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels{appv1alpha1.LabelJob: job.Name}); err != nil {
		return ctrl.Result{}, err
	}
	seen := observeAppJob(kj, pods.Items, r.now(), job.Spec.Kind == appv1alpha1.AppJobKindShell)
	if seen.phase.Terminal() {
		return ctrl.Result{}, r.end(ctx, job, seen.phase, seen.reason, seen.message, &seen)
	}
	if seen.unconfiguredPod != nil {
		variable, err := r.missingVariable(ctx, seen.unconfiguredPod)
		if err != nil {
			return ctrl.Result{}, fmt.Errorf("read the variables of job %s: %w", job.Name, err)
		}
		if variable != "" {
			return ctrl.Result{}, r.stop(ctx, job, kj, appv1alpha1.AppJobReasonConfigUnavailable, fmt.Sprintf(
				"The job could not start: its environment variable %s refers to a Postgres or Key Value that does not provide it. "+
					"Point the variable at one that exists, then create the job again.", variable), &seen)
		}
	}
	if seen.uncreatedPod != nil {
		return ctrl.Result{}, r.stop(ctx, job, kj, appv1alpha1.AppJobReasonContainerCreateFailed,
			"The job could not start: its container could not be created. "+uncreatedContainerAdvice+", then create the job again.", &seen)
	}
	pullFailed := seen.failedPullPod != nil
	if pullFailed && seen.pullTransient {
		retrying, err := r.pullRetrying(ctx, seen.failedPullPod)
		if err != nil {
			return ctrl.Result{}, fmt.Errorf("list the image pulls of job %s: %w", job.Name, err)
		}
		pullFailed = !retrying
	}
	if pullFailed {
		return ctrl.Result{}, r.stop(ctx, job, kj, appv1alpha1.AppJobReasonImagePullFailed, r.Apps.appJobPullFailure(ctx, seen.failedPullPod, seen.failedPull), &seen)
	}
	before := job.Status.DeepCopy()
	// Never back to Pending: the pod is read from the cache, which can lag or
	// lose an evicted pod before the Job concludes.
	if seen.phase != appv1alpha1.AppJobPending {
		job.Status.Phase = seen.phase
	}
	if seen.startedAt != nil && job.Status.StartedAt == nil {
		job.Status.StartedAt = seen.startedAt
	}
	if seen.podName != "" {
		job.Status.PodName = seen.podName
	}
	if !equalAppJobStatus(before, &job.Status) {
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{RequeueAfter: appJobResync}, nil
}

// stop fails a job that cannot start, whose Kubernetes Job would otherwise hold
// it pending until its 30-day deadline.
func (r *AppJobReconciler) stop(ctx context.Context, job *appv1alpha1.AppJob, kj *batchv1.Job, reason, message string, seen *appJobObservation) error {
	if err := r.Delete(ctx, kj, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	return r.end(ctx, job, appv1alpha1.AppJobFailed, reason, message, seen)
}

// end records a terminal phase and drops the configuration copies, which only
// a run that has not started yet could read.
func (r *AppJobReconciler) end(ctx context.Context, job *appv1alpha1.AppJob, phase appv1alpha1.AppJobPhase, reason, message string, seen *appJobObservation) error {
	job.Status.Phase = phase
	job.Status.Reason = reason
	job.Status.Message = message
	if seen != nil {
		if job.Status.StartedAt == nil {
			job.Status.StartedAt = seen.startedAt
		}
		job.Status.ExitCode = seen.exitCode
		job.Status.MemoryLimit = seen.memoryLimit
		job.Status.EvictionReason = seen.evictionReason
		job.Status.FinishedAt = seen.finishedAt
	}
	if job.Status.FinishedAt == nil {
		now := metav1.NewTime(r.now())
		job.Status.FinishedAt = &now
	}
	if err := r.Status().Update(ctx, job); err != nil {
		return err
	}
	return r.Apps.deleteAppJobConfig(ctx, job)
}

// expire deletes a finished AppJob once its retention has passed.
func (r *AppJobReconciler) expire(ctx context.Context, job *appv1alpha1.AppJob) (ctrl.Result, error) {
	finished := job.CreationTimestamp.Time
	if job.Status.FinishedAt != nil {
		finished = job.Status.FinishedAt.Time
	}
	if wait := finished.Add(appJobRetention).Sub(r.now()); wait > 0 {
		return ctrl.Result{RequeueAfter: wait}, nil
	}
	return ctrl.Result{}, client.IgnoreNotFound(r.Delete(ctx, job))
}

// finalize stops the job's run and lets its AppJob go. A job deleted before
// it finished was canceled: its status says so for the moment it remains.
func (r *AppJobReconciler) finalize(ctx context.Context, job *appv1alpha1.AppJob) error {
	if !controllerutil.ContainsFinalizer(job, appv1alpha1.AppJobFinalizer) {
		return nil
	}
	kj := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: job.Namespace, Name: job.Name}}
	// Background: the Job goes now and the garbage collector stops its pod
	// (the API's default for a batch/v1 Job would orphan the pod).
	if err := r.Delete(ctx, kj, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete job %s: %w", kj.Name, err)
	}
	if !job.Status.Phase.Terminal() {
		if err := r.end(ctx, job, appv1alpha1.AppJobCanceled, appv1alpha1.AppJobReasonCanceled, "The job was canceled.", nil); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	} else if err := r.Apps.deleteAppJobConfig(ctx, job); err != nil {
		return err
	}
	controllerutil.RemoveFinalizer(job, appv1alpha1.AppJobFinalizer)
	return client.IgnoreNotFound(r.Update(ctx, job))
}

func equalAppJobStatus(a, b *appv1alpha1.AppJobStatus) bool {
	return a.Phase == b.Phase && a.StartedAt.Equal(b.StartedAt) && a.PodName == b.PodName
}

// appJobObservation is what the Kubernetes Job and its pod show.
type appJobObservation struct {
	phase                       appv1alpha1.AppJobPhase
	reason, message             string
	memoryLimit, evictionReason string
	startedAt                   *metav1.Time
	finishedAt                  *metav1.Time
	exitCode                    *int32
	podName                     string
	// failedPull is the app container of failedPullPod, whose image can never
	// be pulled or still could not be after appJobStartLimit; the pod is nil
	// otherwise.
	failedPullPod *corev1.Pod
	failedPull    corev1.ContainerStatus
	// pullTransient says failedPull may still succeed on a retry, so one that
	// is running must not be cut (pullRetrying).
	pullTransient bool
	// unconfiguredPod still waits, appJobStartLimit after it was scheduled, on
	// configuration the kubelet cannot resolve; nil otherwise.
	unconfiguredPod *corev1.Pod
	// uncreatedPod still waits, appJobStartLimit after it was scheduled, on a
	// container the runtime cannot create, which the kubelet retries for as
	// long as the pod lives; nil otherwise. A container that was created and
	// could not start has ended (StartError), as the pod never restarts it.
	uncreatedPod *corev1.Pod
}

// observeAppJob reads a job's state from its Kubernetes Job and pods: Running
// once its command started, then Succeeded on a zero exit and Failed on any
// other end. Its run is timed by the app container, as Render times a job
// from its command's start (and bills it from there).
func observeAppJob(kj *batchv1.Job, pods []corev1.Pod, now time.Time, shell bool) appJobObservation {
	seen := appJobObservation{phase: appv1alpha1.AppJobPending}
	var terminated *corev1.ContainerStateTerminated
	for i := range pods {
		for _, cs := range pods[i].Status.ContainerStatuses {
			if cs.Name != appContainerName {
				continue
			}
			switch {
			case cs.State.Terminated != nil:
				terminated = cs.State.Terminated
				seen.startedAt = startedOrNil(terminated.StartedAt)
			case cs.State.Running != nil:
				seen.podName = pods[i].Name
				seen.phase = appv1alpha1.AppJobRunning
				seen.startedAt = startedOrNil(cs.State.Running.StartedAt)
			case cs.State.Waiting != nil && predeploy.PermanentPullFailure(cs.State.Waiting, pods[i].CreationTimestamp.Time, now):
				seen.failedPullPod, seen.failedPull = &pods[i], cs
			case cs.State.Waiting != nil && pullPastLimit(&pods[i], cs.State.Waiting, now):
				seen.failedPullPod, seen.failedPull, seen.pullTransient = &pods[i], cs, true
			case cs.State.Waiting != nil && cs.State.Waiting.Reason == createContainerConfigError && pastStartLimit(&pods[i], now):
				seen.unconfiguredPod = &pods[i]
			case cs.State.Waiting != nil && cs.State.Waiting.Reason == createContainerError && pastStartLimit(&pods[i], now):
				seen.uncreatedPod = &pods[i]
			}
		}
	}
	if terminated != nil {
		seen.exitCode = new(terminated.ExitCode)
		seen.finishedAt = startedOrNil(terminated.FinishedAt)
		if seen.startedAt == nil {
			seen.startedAt = seen.finishedAt
		}
	}
	switch {
	case execution.JobHasCondition(kj, batchv1.JobComplete):
		seen.phase = appv1alpha1.AppJobSucceeded
		if seen.finishedAt == nil {
			seen.finishedAt = kj.Status.CompletionTime
		}
	case execution.JobHasCondition(kj, batchv1.JobFailed):
		seen.phase = appv1alpha1.AppJobFailed
		appJobFailure(kj, pods, shell, &seen)
		if seen.finishedAt == nil {
			seen.finishedAt = &metav1.Time{Time: execution.JobFailedAt(kj)}
		}
	case terminated != nil:
		// The container ended and the Job controller has not concluded yet:
		// still running, as far as the job's status goes.
		seen.phase = appv1alpha1.AppJobRunning
	}
	return seen
}

// pastStartLimit reports that pod was scheduled appJobStartLimit or more ago.
func pastStartLimit(pod *corev1.Pod, now time.Time) bool {
	scheduled := boundAt(pod)
	return !scheduled.IsZero() && now.Sub(scheduled) >= appJobStartLimit
}

// pullPastLimit reports a pull attempt of pod's app container that failed
// appJobStartLimit or more after the pod was scheduled.
//
// Only ErrImagePull says an attempt has just ended: the kubelet shows it until
// it next looks at the pod, 10 to 15 seconds later, and then ImagePullBackOff
// until the next attempt has failed too. That attempt may be downloading the
// image, and the pod's events cannot rule it out: the kubelet's recorder allows
// a pod 25 events of a type and then one per 5 minutes, back-off spends them,
// and the attempt's Pulling event is usually dropped. A job in back-off at the
// limit therefore ends with its next failed attempt, which the kubelet starts
// at most 5 minutes after the last.
func pullPastLimit(pod *corev1.Pod, w *corev1.ContainerStateWaiting, now time.Time) bool {
	return w.Reason == "ErrImagePull" && pastStartLimit(pod, now)
}

// missingVariable names the first variable of pod's app container whose Secret,
// or that Secret's key, does not exist, and is "" when every one resolves. The
// kubelet's waiting reason alone does not say so: it is the same when the
// kubelet failed to read a Secret that exists, which its next try may do.
func (r *AppJobReconciler) missingVariable(ctx context.Context, pod *corev1.Pod) (string, error) {
	secrets := r.Apps.uncachedSecretClient()
	for i := range pod.Spec.Containers {
		if pod.Spec.Containers[i].Name != appContainerName {
			continue
		}
		for _, env := range pod.Spec.Containers[i].Env {
			if env.ValueFrom == nil || env.ValueFrom.SecretKeyRef == nil {
				continue
			}
			ref := env.ValueFrom.SecretKeyRef
			if ref.Optional != nil && *ref.Optional {
				continue
			}
			var secret corev1.Secret
			err := secrets.Get(ctx, client.ObjectKey{Namespace: pod.Namespace, Name: ref.Name}, &secret)
			if client.IgnoreNotFound(err) != nil {
				return "", err
			}
			if _, found := secret.Data[ref.Key]; err != nil || !found {
				return env.Name, nil
			}
		}
	}
	return "", nil
}

// pullRetrying reports whether pod's events say its app container is being
// pulled again. After an attempt that took over ten minutes to fail the
// kubelet's back-off starts afresh, and it retries while the pod still shows
// ErrImagePull.
func (r *AppJobReconciler) pullRetrying(ctx context.Context, pod *corev1.Pod) (bool, error) {
	// Never the cached client, which would watch every event in the cluster
	// (health_check_result.go).
	var events corev1.EventList
	if err := cmp.Or(r.Apps.APIReader, client.Reader(r.Client)).List(ctx, &events, client.InNamespace(pod.Namespace),
		client.MatchingFields{"involvedObject.name": pod.Name}); err != nil {
		return false, err
	}
	return pullNewest(events.Items, pod), nil
}

// pullNewest reports whether events show a pull of pod's app container that
// started after the last failure. Their times are whole seconds, so an attempt
// whose start and failure tie is over.
func pullNewest(events []corev1.Event, pod *corev1.Pod) bool {
	var started, failed time.Time
	for _, e := range events {
		if !eventNames(e, pod, appContainerName) {
			continue
		}
		at := eventLastSeen(e)
		switch {
		case e.Reason == "Pulling" && at.After(started):
			started = at
		case (e.Reason == "Failed" || e.Reason == "BackOff") && at.After(failed):
			failed = at
		}
	}
	return started.After(failed)
}

// appJobPullFailure says why a job's image could not be pulled, with the cause
// a deploy of the same image names (pullFailureMessage), as the outcome of a
// job that has ended.
func (r *AppReconciler) appJobPullFailure(ctx context.Context, pod *corev1.Pod, cs corev1.ContainerStatus) string {
	cause := cs.State.Waiting.Message
	if cs.State.Waiting.Reason != reasonInvalidImageName {
		cause = r.pullFailureMessage(ctx, pod, cs)
	}
	return "The job's image could not be pulled: " + strings.TrimPrefix(appv1alpha1.TerminalStallText(cause), appv1alpha1.ImagePullStallFailed+": ")
}

// appJobFailure explains a failed job in the service owner's terms, in a
// cron run's vocabulary (cronPodFailure), capturing container memoryLimit on
// OOMKilled and the bounded kubelet eviction message on Evicted (w38/m1052).
func appJobFailure(kj *batchv1.Job, pods []corev1.Pod, shell bool, out *appJobObservation) {
	if execution.JobFailedReason(kj) == batchv1.JobReasonDeadlineExceeded {
		out.reason = appv1alpha1.CronRunReasonDeadlineExceeded
		if shell {
			out.message = "The ephemeral shell ran for 24 hours and was stopped."
			return
		}
		out.message = "The job ran for 30 days and was stopped, as a one-off job is."
		return
	}
	for i := range pods {
		switch r, exit, mem := cronPodFailure(&pods[i]); r {
		case appv1alpha1.CronRunReasonOOMKilled:
			out.reason, out.message, out.memoryLimit = r, "The job ran out of memory.", mem
			return
		case appv1alpha1.CronRunReasonEvicted:
			out.reason, out.message, out.evictionReason = r, "The job's instance was evicted.", evictionMessage(&pods[i])
			return
		case appv1alpha1.CronRunReasonNonZeroExit:
			out.reason, out.message = r, fmt.Sprintf("The command exited with status %d.", *exit)
			return
		}
	}
	out.reason, out.message = "Failed", "The job failed before its command ran."
}

func startedOrNil(t metav1.Time) *metav1.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// appJobKubernetesJob is the Kubernetes Job a one-off job runs as. It never
// retries (a command that ran halfway may not be safe to run again, as for a
// pre-deploy step), stops after Render's 30 days, and is controlled by the App
// (see the file comment) and owned by its AppJob.
func appJobKubernetesJob(app *appv1alpha1.App, job *appv1alpha1.AppJob, tmpl corev1.PodTemplateSpec) *batchv1.Job {
	deadline := appv1alpha1.AppJobDeadlineSeconds
	if job.Spec.Kind == appv1alpha1.AppJobKindShell {
		deadline = appv1alpha1.AppJobShellDeadlineSeconds
	}
	backoff := int32(0)
	ttl := int32(appJobTTLSeconds)
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.Name,
			Namespace: job.Namespace,
			Labels: map[string]string{
				appv1alpha1.LabelJob:       job.Name,
				appv1alpha1.LabelComponent: appv1alpha1.ComponentJob,
			},
			OwnerReferences: []metav1.OwnerReference{
				{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: app.Name, UID: app.UID, Controller: new(true)},
				{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "AppJob", Name: job.Name, UID: job.UID},
			},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template:                tmpl,
		},
	}
}

// appJobPodTemplate is the pod a one-off job runs, built as the App's cron
// run is (cronPodSpec) and changed where Render's job differs from its service:
//
//   - the release: the image of the release spec.release names, launched the
//     way that release launches its own command;
//   - the configuration: the saved variables, groups and secret files
//     captured by the API, or startup copies for legacy jobs and shells;
//   - the plan: the job's own tier's resources and serving pool;
//   - no disk ("A one-off job cannot access its base service's persistent
//     disk"), no port, probe or Service label, and the send-only label a
//     pre-deploy step carries, since a job receives no traffic (w6/m640).
//
// Neither the App nor the job's saved configuration may name a Secret the
// App's own reconcile refuses (errProtectedSecretRef).
func (r *AppReconciler) appJobPodTemplate(ctx context.Context, app *appv1alpha1.App, job *appv1alpha1.AppJob) (corev1.PodTemplateSpec, string, error) {
	// Keep the saved service view for the service's own live OIDC decision.
	// The job's historical inputs must never change the service's binding.
	live := *app
	live.Status.ConfigSnapshotGeneration = 0
	live.Spec.Tier = job.Spec.Tier
	live.Spec.Disk = nil
	view := live.DeepCopy()
	if job.Spec.ConfigSnapshot {
		if err := r.loadAppJobConfig(ctx, job, view); err != nil {
			return corev1.PodTemplateSpec{}, "", err
		}
	}
	// After the load: a job waiting for its configuration comes back every
	// second, and this reads each Secret the App names.
	if err := r.rejectProtectedSecretRefs(ctx, app); err != nil {
		return corev1.PodTemplateSpec{}, "", err
	}
	image, launch, err := r.appJobRelease(ctx, app, job)
	if err != nil {
		return corev1.PodTemplateSpec{}, "", err
	}
	port := detectedServingPort(view, int(releaseRuntimeSpec(view).EffectivePort()))
	tmpl := r.cronPodSpec(view, image, port, r.appJobPodLabels(app, job), launch, r.imageProvenance(ctx, app, image).Commit)
	container := &tmpl.Spec.Containers[0]
	if job.Spec.Kind == appv1alpha1.AppJobKindShell {
		if err := r.shellPod(&tmpl, view, image, launch); err != nil {
			return corev1.PodTemplateSpec{}, "", err
		}
	} else {
		container.Command, container.Args = appJobLaunch(view, image, launch, job.Spec.Command)
	}
	renderAPIURL, err := r.renderAPIURLDefault(ctx, view)
	if err != nil {
		return corev1.PodTemplateSpec{}, "", err
	}
	container.Env = withRenderAPIURL(container.Env, renderAPIURL)
	tmpl.Spec.ImagePullSecrets = r.withLinkedSourcePullSecret(ctx, view, image, tmpl.Spec.ImagePullSecrets)
	oidc, err := r.managedOIDC(ctx, app, &live)
	if err != nil {
		return corev1.PodTemplateSpec{}, "", err
	}
	withManagedOIDCPod(&tmpl, view, oidc)
	// Settled again over the shell's volumes: a helper installed into an
	// emptyDir keeps the job off the overflow pool.
	execution.TolerateOverflow(&tmpl.Spec)
	return tmpl, image, nil
}

// shellPod turns the job's pod into an ephemeral shell instance (w6/m1000):
// the release's image and configuration, but bex's idle helper in place of the
// start command, so the pod stays up with nothing running and takes no traffic
// ("does not run your service's start command", render.com/docs/ssh). The
// helper is mounted as a service's pods mount it (carriesHelpers): the gateway
// execs the user's login shell, SFTP and port-forward relays through it, and
// `idle` needs no shell or sleep in the image. On native images, passing the
// helper directly as native-init's args still runs linkSecretFiles (preserving
// /etc/secrets symlinks in the service root) while skipping native-init's
// `<shell> -c` announce banner and extra bash wrapper (w38/001).
func (r *AppReconciler) shellPod(tmpl *corev1.PodTemplateSpec, app *appv1alpha1.App, image string, launch launchMode) error {
	if r.BackupHelperImage == "" {
		return fmt.Errorf("%w: this cluster has no helper image for a shell instance", errAppJobNotRunnable)
	}
	spec := &tmpl.Spec
	container := &spec.Containers[0]
	container.Command, container.Args = nil, nil
	idle := []string{appv1alpha1.SSHHelperPath, "idle"}
	if runsNativeEntrypoint(app, image, launch) {
		container.Args = idle
	} else {
		container.Command = idle
	}
	container.VolumeMounts = append(container.VolumeMounts, healthProbeMount(r.HealthProbeImageVolume))
	if r.HealthProbeImageVolume {
		spec.Volumes = append(spec.Volumes, healthProbeImageVolume(r.BackupHelperImage))
		return nil
	}
	spec.Volumes = append(spec.Volumes, healthProbeVolume())
	spec.InitContainers = append(spec.InitContainers,
		healthProbeInstallContainer(r.BackupHelperImage, healthProbeInstallResources(container.Resources)))
	return nil
}

// appJobRelease is the image a job runs and how that release launched its
// command, from the release's record. A record that is gone falls back to the
// image bex-api saw serve.
func (r *AppReconciler) appJobRelease(ctx context.Context, app *appv1alpha1.App, job *appv1alpha1.AppJob) (string, launchMode, error) {
	rec, err := r.readRuntimeConfigRecord(ctx, app, job.Spec.Release.Generation)
	switch {
	case err == nil:
		if image := appContainerImage(rec.template); image != "" {
			return image, rec.launch(app), nil
		}
	case !apierrors.IsNotFound(err):
		return "", launchUnknown, err
	}
	if job.Spec.Release.Image != "" {
		return job.Spec.Release.Image, launchUnknown, nil
	}
	return "", launchUnknown, fmt.Errorf("%w: the service's release %d is no longer available; create the job again", errAppJobNotRunnable, job.Spec.Release.Generation)
}

// appJobLaunch runs command the way the release runs its service's start
// command: as arguments to a native image's entrypoint (bash, as a native
// start command runs), as a Docker Command in place of the image's program,
// or through /bin/sh -c in place of a buildpack image's program.
func appJobLaunch(app *appv1alpha1.App, image string, launch launchMode, command string) (cmd, args []string) {
	switch {
	case runsNativeEntrypoint(app, image, launch):
		return nil, nativeStartArgs(command)
	case shellRunsStartCommand(app, image, launch):
		return shellCommand(command), nil
	}
	return legacyShellCommand(execution.KubernetesLiteral(command)), nil
}

// appJobPodLabels are the job pod's labels. app.bex.co/app and its UID tie it
// to its App for the workload admission policy and the log shipper; the
// component label keeps it out of the service's instances; the job label
// names its lines and its run; and it carries the network identity a cron
// run does (workspace, environment, region), send-only. It has no
// bex.co/app-id and no revision label, which the service's Services and
// rollout select.
func (r *AppReconciler) appJobPodLabels(app *appv1alpha1.App, job *appv1alpha1.AppJob) map[string]string {
	labels := map[string]string{
		labelApp:                      app.Name,
		execution.LabelAppUID:         string(app.UID),
		appv1alpha1.LabelComponent:    appv1alpha1.ComponentJob,
		appv1alpha1.LabelJob:          job.Name,
		execution.LabelPrivateNetwork: execution.PrivateNetworkSendOnly,
		appv1alpha1.LabelEgressAppID:  appIDOrName(app),
	}
	if ws := app.Labels[labelWorkspace]; ws != "" {
		labels[labelWorkspace] = ws
	}
	if env := app.Labels[labelEnvironment]; env != "" {
		labels[labelEnvironment] = env
	}
	if r.TenantSignKeySecret != "" {
		labels[execution.LabelVerifyImage] = execution.VerifyImageEnabled
	}
	return withRegion(labels, app)
}

var errJobConfigPending = errors.New("job configuration not yet available")

// loadAppJobConfig never takes a value from a mutable source, even on a retry:
// it reads the sources only to refuse a platform Secret. The record is
// written last. Verify every copy before using it, as missing group
// and file projections would otherwise be optional to the kubelet.
func (r *AppReconciler) loadAppJobConfig(ctx context.Context, job *appv1alpha1.AppJob, view *appv1alpha1.App) error {
	cl := r.uncachedSecretClient()
	get := func(name string) (*corev1.Secret, error) {
		var secret corev1.Secret
		err := cl.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: name}, &secret)
		if apierrors.IsNotFound(err) {
			return nil, errJobConfigPending
		}
		if err != nil {
			return nil, err
		}
		if !metav1.IsControlledBy(&secret, job) || secret.Immutable == nil || !*secret.Immutable || !secret.DeletionTimestamp.IsZero() {
			return nil, errJobConfigPending
		}
		return &secret, nil
	}
	record, err := get(job.ConfigSecretName())
	if err != nil {
		return err
	}
	var config appv1alpha1.AppJobConfig
	if json.Unmarshal(record.Data[appv1alpha1.AppJobConfigKey], &config) != nil {
		return errJobConfigPending
	}
	delete(view.Annotations, appv1alpha1.PendingEnvSecretAnnotation)
	delete(view.Annotations, appv1alpha1.PendingFilesSecretAnnotation)
	applyConfig := func() {
		view.Spec.Env, view.Spec.EnvFromSecret = config.Env, config.EnvFromSecret
		view.Spec.EnvFromSecrets, view.Spec.FilesFromSecrets = config.EnvFromSecrets, config.FilesFromSecrets
	}
	// The App may have changed since the job was created, so the Secrets the
	// job itself names are checked too, by the names they had before the
	// copies replaced them.
	applyConfig()
	if err := r.rejectProtectedSecretRefs(ctx, view); err != nil {
		return err
	}
	for _, name := range config.PinSources(job) {
		if _, err := get(name); err != nil {
			return err
		}
	}
	applyConfig()
	return nil
}

// appJobConfigName is the job's copy of a configuration source Secret.
func appJobConfigName(job, source string) string {
	name := job + "-" + source
	if len(name) <= 253 {
		return name
	}
	sum := sha256.Sum256([]byte(source))
	return job + "-" + hex.EncodeToString(sum[:8])
}

// snapshotAppJobConfig preserves the startup snapshot of shells and jobs
// accepted before the API started capturing configuration at creation.
func (r *AppReconciler) snapshotAppJobConfig(ctx context.Context, job *appv1alpha1.AppJob, spec *corev1.PodSpec) error {
	rename := map[string]string{}
	for _, source := range podSecretNames(spec) {
		rename[source] = appJobConfigName(job.Name, source)
	}
	cl := r.uncachedSecretClient()
	for source, name := range rename {
		err := cl.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: name}, &corev1.Secret{})
		if err == nil {
			continue // copied by an earlier pass: the values the job was created with
		}
		if !apierrors.IsNotFound(err) {
			return err
		}
		src := &corev1.Secret{}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: source}, src); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		copyOf := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: job.Namespace,
				Labels: map[string]string{appv1alpha1.LabelJob: job.Name},
			},
			Immutable: new(true),
			Data:      src.Data,
		}
		if err := controllerutil.SetControllerReference(job, copyOf, r.Scheme); err != nil {
			return err
		}
		if err := cl.Create(ctx, copyOf); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("copy %s for job %s: %w", source, job.Name, err)
		}
	}
	renamePodSecrets(spec, rename)
	return nil
}

// deleteAppJobConfig drops a job's configuration copies once it has ended.
func (r *AppReconciler) deleteAppJobConfig(ctx context.Context, job *appv1alpha1.AppJob) error {
	cl := r.uncachedSecretClient()
	var secrets metav1.PartialObjectMetadataList
	secrets.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("SecretList"))
	if err := cl.List(ctx, &secrets, client.InNamespace(job.Namespace), client.MatchingLabels{appv1alpha1.LabelJob: job.Name}); err != nil {
		return err
	}
	for i := range secrets.Items {
		if !metav1.IsControlledBy(&secrets.Items[i], job) {
			continue
		}
		secret := &corev1.Secret{ObjectMeta: secrets.Items[i].ObjectMeta}
		if err := cl.Delete(ctx, secret, client.Preconditions{UID: &secret.UID}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// podSecretNames lists the Secrets the pod reads as configuration, in order
// and without repeats: its envFrom sources and its secret-files projection. A
// single env var's secretKeyRef (a linked datastore's credential) is the
// datastore's, not the service's configuration, and is read live.
func podSecretNames(spec *corev1.PodSpec) []string {
	var out []string
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, c := range spec.Containers {
		for _, from := range c.EnvFrom {
			if from.SecretRef != nil {
				add(from.SecretRef.Name)
			}
		}
	}
	for _, v := range spec.Volumes {
		if v.Name != secretFilesVolumeName || v.Projected == nil {
			continue
		}
		for _, s := range v.Projected.Sources {
			if s.Secret != nil {
				add(s.Secret.Name)
			}
		}
	}
	return out
}

// renamePodSecrets points a pod's envFrom and secret-files sources at the
// renamed Secrets, keeping their order (and so their precedence).
func renamePodSecrets(spec *corev1.PodSpec, rename map[string]string) {
	for i := range spec.Containers {
		for j := range spec.Containers[i].EnvFrom {
			if ref := spec.Containers[i].EnvFrom[j].SecretRef; ref != nil {
				if to, ok := rename[ref.Name]; ok {
					ref.Name = to
				}
			}
		}
	}
	for i := range spec.Volumes {
		v := &spec.Volumes[i]
		if v.Name != secretFilesVolumeName || v.Projected == nil {
			continue
		}
		for j := range v.Projected.Sources {
			if s := v.Projected.Sources[j].Secret; s != nil {
				if to, ok := rename[s.Name]; ok {
					s.Name = to
				}
			}
		}
	}
}

// SetupWithManager sets up the controller with the Manager. The job's Job and
// pod carry its id in LabelJob, which maps their events back to it.
func (r *AppJobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&appv1alpha1.AppJob{}).
		Watches(&batchv1.Job{}, handler.EnqueueRequestsFromMapFunc(appJobRequests)).
		Watches(&corev1.Pod{}, handler.EnqueueRequestsFromMapFunc(appJobRequests)).
		Named("appjob").
		Complete(requeueConflicts(r))
}

func appJobRequests(_ context.Context, object client.Object) []reconcile.Request {
	name := object.GetLabels()[appv1alpha1.LabelJob]
	if name == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: object.GetNamespace(), Name: name}}}
}
