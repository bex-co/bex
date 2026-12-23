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
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var (
	cronContainerStartT0     = time.Date(2026, time.December, 13, 10, 0, 0, 0, time.UTC)
	cronContainerJobStart    = metav1.NewTime(cronContainerStartT0)
	cronContainerRunStart    = metav1.NewTime(cronContainerStartT0.Add(3 * time.Minute))
	cronContainerRunFinished = metav1.NewTime(cronContainerStartT0.Add(4 * time.Minute))
)

// w35/m934 t001: a run waiting 3 minutes for a node records no container start
// while pending, captures running.startedAt once executing, keeps the 12-hour
// Job activeDeadlineSeconds untouched, and preserves ContainerStartedAt after
// Pod and Job GC.
func TestCronRunContainerStartWaitsForNodeAndSurvivesGC(t *testing.T) {
	t0 := cronContainerStartT0
	r, app, _ := manualIntentFixture(t)
	app.Spec.RunAt = ""
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace, UID: "cj-uid"}}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-wait-1", Namespace: app.Namespace, UID: "job-wait-1",
			Labels: map[string]string{labelApp: app.Name},
		},
		Spec:   batchv1.JobSpec{BackoffLimit: new(int32(0)), ActiveDeadlineSeconds: new(cronRunActiveDeadlineSeconds)},
		Status: batchv1.JobStatus{StartTime: &cronContainerJobStart, Active: 1},
	}
	_ = controllerutil.SetControllerReference(cron, job, r.Scheme)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-wait-1-pod", Namespace: app.Namespace,
			Labels: map[string]string{batchv1.ControllerUidLabel: string(job.UID)},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			Conditions: []corev1.PodCondition{{
				Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable,
			}},
		},
	}
	if err := r.Create(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(t.Context(), pod); err != nil {
		t.Fatal(err)
	}

	// Pass 1: Job started at 10:00, Pod unschedulable (waiting for node).
	obs, err := r.observeCronRuns(t.Context(), app, cron, t0.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = obs.runs
	run := runNamed(t, app, job.Name)
	if run.StartedAt != t0.Format(time.RFC3339) || run.ContainerStartedAt != "" || !run.ContainerStartTracked || run.EffectiveStartedAt() != "" {
		t.Fatalf("while waiting for node: got %+v, want Job StartedAt=%s, empty ContainerStartedAt, ContainerStartTracked=true", run, t0.Format(time.RFC3339))
	}
	var liveJob batchv1.Job
	if err := r.Get(t.Context(), types.NamespacedName{Name: job.Name, Namespace: app.Namespace}, &liveJob); err != nil {
		t.Fatal(err)
	}
	if liveJob.Spec.ActiveDeadlineSeconds == nil || *liveJob.Spec.ActiveDeadlineSeconds != cronRunActiveDeadlineSeconds {
		t.Fatalf("activeDeadlineSeconds = %v, want %d", liveJob.Spec.ActiveDeadlineSeconds, cronRunActiveDeadlineSeconds)
	}

	// Pass 2: Node arrives at 10:03, app container transitions to Running.
	pod.Status.Phase = corev1.PodRunning
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name:  appContainerName,
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: cronContainerRunStart}},
	}}
	if err := r.Status().Update(t.Context(), pod); err != nil {
		t.Fatal(err)
	}
	obs, err = r.observeCronRuns(t.Context(), app, cron, t0.Add(3*time.Minute+15*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = obs.runs
	run = runNamed(t, app, job.Name)
	wantContainerStart := cronContainerRunStart.UTC().Format(time.RFC3339)
	if run.StartedAt != t0.Format(time.RFC3339) || run.ContainerStartedAt != wantContainerStart || !run.ContainerStartTracked {
		t.Fatalf("while running: got %+v, want StartedAt=%s ContainerStartedAt=%s", run, t0.Format(time.RFC3339), wantContainerStart)
	}

	// Pass 3: Container finishes at 10:04 (1 minute runtime).
	pod.Status.Phase = corev1.PodSucceeded
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: appContainerName,
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			StartedAt: cronContainerRunStart, FinishedAt: cronContainerRunFinished, ExitCode: 0,
		}},
	}}
	if err := r.Status().Update(t.Context(), pod); err != nil {
		t.Fatal(err)
	}
	job.Status.Active = 0
	job.Status.Succeeded = 1
	job.Status.CompletionTime = &cronContainerRunFinished
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: cronContainerRunFinished,
	}}
	if err := r.Status().Update(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	obs, err = r.observeCronRuns(t.Context(), app, cron, t0.Add(4*time.Minute+5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = obs.runs
	run = runNamed(t, app, job.Name)
	if run.Status != appv1alpha1.CronRunSucceeded || run.ContainerStartedAt != wantContainerStart || run.FinishedAt != cronContainerRunFinished.UTC().Format(time.RFC3339) {
		t.Fatalf("after completion: got %+v", run)
	}

	// Pass 4: Pod and Job are GC'd; ContainerStartedAt survives in retained status.
	if err := r.Delete(t.Context(), pod); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	obs, err = r.observeCronRuns(t.Context(), app, cron, t0.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = obs.runs
	run = runNamed(t, app, job.Name)
	if run.ContainerStartedAt != wantContainerStart || !run.ContainerStartTracked {
		t.Fatalf("after GC: ContainerStartedAt lost: %+v", run)
	}
}

func TestCronRunContainerStartFastRunReadsTerminated(t *testing.T) {
	r, app, _ := manualIntentFixture(t)
	app.Spec.RunAt = ""
	pod := &corev1.Pod{
		Status: corev1.PodStatus{
			Phase: corev1.PodSucceeded,
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "sidecar", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{StartedAt: cronContainerJobStart}}},
				{Name: appContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{StartedAt: cronContainerRunStart, FinishedAt: cronContainerRunFinished}}},
			},
		},
	}
	completedCronJob(t, r, app, "nightly-fast", pod)
	obs, err := r.observeCronRuns(t.Context(), app, &batchv1.CronJob{}, r.nowCron())
	runs := obs.runs
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = runs
	run := runNamed(t, app, "nightly-fast")
	want := cronContainerRunStart.UTC().Format(time.RFC3339)
	if run.ContainerStartedAt != want || !run.ContainerStartTracked {
		t.Fatalf("fast run = %+v, want ContainerStartedAt=%s from app container only", run, want)
	}
}

func TestCronRunContainerStartImagePullFailureRecordsNone(t *testing.T) {
	r, app, _ := manualIntentFixture(t)
	app.Spec.RunAt = ""
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace, UID: "cj-pull-uid"}}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-pull-fail", Namespace: app.Namespace, UID: "job-pull-fail",
			Labels: map[string]string{labelApp: app.Name},
		},
		Status: batchv1.JobStatus{StartTime: &cronContainerJobStart, Active: 1},
	}
	_ = controllerutil.SetControllerReference(cron, job, r.Scheme)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-pull-fail-pod", Namespace: app.Namespace,
			CreationTimestamp: cronContainerJobStart,
			Labels:            map[string]string{batchv1.ControllerUidLabel: string(job.UID)},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "docker.io/acme/job:missing"}}},
		Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  appContainerName,
				Image: "docker.io/acme/job:missing",
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
					Reason:  "ImagePullBackOff",
					Message: `Back-off pulling image "docker.io/acme/job:missing": manifest unknown`,
				}},
			}},
		},
	}
	if err := r.Create(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(t.Context(), pod); err != nil {
		t.Fatal(err)
	}

	obs, err := r.observeCronRuns(t.Context(), app, cron, cronContainerStartT0.Add(predeploy.ImagePullGrace+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = obs.runs
	run := runNamed(t, app, job.Name)
	if run.Status != appv1alpha1.CronRunFailed || run.FailureReason != appv1alpha1.CronRunReasonImagePullFailed {
		t.Fatalf("pull-failed run = %+v, want Failed/ImagePullFailed", run)
	}
	if run.ContainerStartedAt != "" || !run.ContainerStartTracked || run.EffectiveStartedAt() != "" {
		t.Fatalf("pull-failed run container start = %+v, want empty tracked container start", run)
	}
}

func TestCronRunContainerStartCancelPreservesOrClearsStart(t *testing.T) {
	t0 := cronContainerStartT0
	r, app, _ := manualIntentFixture(t)
	app.Spec.RunAt = ""

	waitingJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-cancel-wait", Namespace: app.Namespace, UID: "job-cancel-wait",
			Labels: map[string]string{labelApp: app.Name},
		},
		Status: batchv1.JobStatus{StartTime: &cronContainerJobStart, Active: 1},
	}
	runningJob := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-cancel-run", Namespace: app.Namespace, UID: "job-cancel-run",
			Labels: map[string]string{labelApp: app.Name},
		},
		Status: batchv1.JobStatus{StartTime: &cronContainerJobStart, Active: 1},
	}
	runningPod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "nightly-cancel-run-pod", Namespace: app.Namespace,
			Labels: map[string]string{batchv1.ControllerUidLabel: string(runningJob.UID)},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{
				Name:  appContainerName,
				State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: cronContainerRunStart}},
			}},
		},
	}
	if err := r.Create(t.Context(), waitingJob); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(t.Context(), runningJob); err != nil {
		t.Fatal(err)
	}
	if err := r.Create(t.Context(), runningPod); err != nil {
		t.Fatal(err)
	}

	if err := r.recordCanceledCronJob(t.Context(), app, waitingJob, t0.Add(2*time.Minute).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if err := r.recordCanceledCronJob(t.Context(), app, runningJob, t0.Add(3*time.Minute+45*time.Second).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}

	waitRun := runNamed(t, app, waitingJob.Name)
	if waitRun.ContainerStartedAt != "" || !waitRun.ContainerStartTracked || waitRun.EffectiveStartedAt() != "" {
		t.Fatalf("canceled-while-waiting = %+v, want empty tracked container start", waitRun)
	}
	execRun := runNamed(t, app, runningJob.Name)
	want := cronContainerRunStart.UTC().Format(time.RFC3339)
	if execRun.ContainerStartedAt != want || !execRun.ContainerStartTracked {
		t.Fatalf("canceled-after-start = %+v, want ContainerStartedAt=%s", execRun, want)
	}

	raced := appv1alpha1.CronRun{
		Name:                  "nightly-raced",
		StartedAt:             t0.Format(time.RFC3339),
		ContainerStartedAt:    want,
		ContainerStartTracked: true,
		FinishedAt:            t0.Add(2 * time.Minute).Format(time.RFC3339),
		Status:                appv1alpha1.CronRunCanceled,
	}
	dropStartAfterCancel(&raced)
	if raced.ContainerStartedAt != "" || !raced.ContainerStartTracked || raced.EffectiveStartedAt() != "" {
		t.Fatalf("dropStartAfterCancel(raced) = %+v, want ContainerStartedAt cleared and tracked kept", raced)
	}
}

func TestCronRunContainerStartLegacyTerminalAndDeadlineRuns(t *testing.T) {
	r, app, _ := manualIntentFixture(t)
	app.Spec.RunAt = ""
	legacyStart := "2026-10-05T05:51:00Z"
	app.Status.Runs = []appv1alpha1.CronRun{{
		Name:       "nightly-legacy",
		StartedAt:  legacyStart,
		FinishedAt: "2026-10-05T05:51:25Z",
		Status:     appv1alpha1.CronRunSucceeded,
		OrderedAt:  legacyStart,
	}}
	completedCronJob(t, r, app, "nightly-legacy", nil)

	unschedPod := &corev1.Pod{Status: corev1.PodStatus{Phase: corev1.PodPending}}
	failedCronJob(t, r, app, "nightly-deadline-wait", batchv1.JobReasonDeadlineExceeded, unschedPod)

	ranPod := &corev1.Pod{Status: corev1.PodStatus{
		Phase: corev1.PodFailed,
		ContainerStatuses: []corev1.ContainerStatus{{
			Name:  appContainerName,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{StartedAt: cronContainerRunStart, FinishedAt: cronContainerRunFinished}},
		}},
	}}
	failedCronJob(t, r, app, "nightly-deadline-ran", batchv1.JobReasonDeadlineExceeded, ranPod)

	obs, err := r.observeCronRuns(t.Context(), app, &batchv1.CronJob{}, r.nowCron())

	runs := obs.runs
	if err != nil {
		t.Fatal(err)
	}
	app.Status.Runs = runs

	legacy := runNamed(t, app, "nightly-legacy")
	if legacy.ContainerStartTracked || legacy.ContainerStartedAt != "" || legacy.EffectiveStartedAt() != legacyStart {
		t.Fatalf("legacy terminal run = %+v, want untracked fallback to Job start %s", legacy, legacyStart)
	}
	waitRun := runNamed(t, app, "nightly-deadline-wait")
	if waitRun.FailureReason != appv1alpha1.CronRunReasonDeadlineExceeded || waitRun.ContainerStartedAt != "" || !waitRun.ContainerStartTracked {
		t.Fatalf("deadline-while-waiting = %+v, want DeadlineExceeded with empty tracked container start", waitRun)
	}
	ranRun := runNamed(t, app, "nightly-deadline-ran")
	want := cronContainerRunStart.UTC().Format(time.RFC3339)
	if ranRun.FailureReason != appv1alpha1.CronRunReasonDeadlineExceeded || ranRun.ContainerStartedAt != want || !ranRun.ContainerStartTracked {
		t.Fatalf("deadline-after-start = %+v, want DeadlineExceeded with ContainerStartedAt=%s", ranRun, want)
	}
}
