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
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// failedCronJob is a failed run of app whose Pod (when withPod) terminated as
// given. It is labeled like a real run so cronRuns lists it.
func failedCronJob(t *testing.T, r *AppReconciler, app *appv1alpha1.App, name, jobReason string, pod *corev1.Pod) {
	t.Helper()
	start := metav1.NewTime(time.Date(2026, time.October, 5, 5, 51, 0, 0, time.UTC))
	failed := metav1.NewTime(start.Add(25 * time.Second))
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, UID: types.UID(name + "-uid"), Labels: map[string]string{labelApp: app.Name}},
		Spec:       batchv1.JobSpec{BackoffLimit: new(int32(0))},
		Status: batchv1.JobStatus{StartTime: &start, Failed: 1, Conditions: []batchv1.JobCondition{{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: jobReason, LastTransitionTime: failed,
		}}},
	}
	if err := r.Create(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if pod != nil {
		pod.Name, pod.Namespace = name+"-pod", app.Namespace
		pod.Labels = map[string]string{batchv1.ControllerUidLabel: name + "-uid"}
		if err := r.Create(t.Context(), pod); err != nil {
			t.Fatal(err)
		}
	}
}

func terminatedPod(reason string, exit int32, memoryLimits ...string) *corev1.Pod {
	pod := &corev1.Pod{Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
		Name:  appContainerName,
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: reason, ExitCode: exit}},
	}}}}
	if len(memoryLimits) > 0 && memoryLimits[0] != "" {
		pod.Spec.Containers = []corev1.Container{
			{
				Name: "sidecar",
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")},
				},
			},
			{
				Name: appContainerName,
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memoryLimits[0])},
				},
			},
		}
	}
	return pod
}

func runNamed(t *testing.T, app *appv1alpha1.App, name string) appv1alpha1.CronRun {
	t.Helper()
	for _, run := range app.Status.Runs {
		if run.Name == name {
			return run
		}
	}
	t.Fatalf("run %s missing from status %+v", name, app.Status.Runs)
	return appv1alpha1.CronRun{}
}

// w4/m114 live closeout 2026-10-05: 19 failing runs (`exit 3`) reached
// `unsuccessful` within seconds, but no surface said why. A failed run now
// records its cause from the Job and its Pod — and on OOMKilled, the killed
// app container's actual memory limit (w22/m848).
func TestFailedCronRunRecordsWhyItFailed(t *testing.T) {
	cases := []struct {
		name            string
		jobReason       string
		pod             *corev1.Pod
		wantReason      string
		wantExit        *int32
		wantMemoryLimit string
	}{
		{name: "non-zero exit", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("Error", 3, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonNonZeroExit, wantExit: new(int32(3))},
		{name: "out of memory 512Mi", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137)), wantMemoryLimit: "512Mi"},
		{name: "out of memory 2Gi", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137, "2Gi"),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137)), wantMemoryLimit: "2Gi"},
		{name: "out of memory without limit", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137))},
		{name: "evicted", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: &corev1.Pod{
			Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name:      appContainerName,
				Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")}},
			}}},
			Status: corev1.PodStatus{Reason: "Evicted"},
		},
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "twelve-hour deadline", jobReason: batchv1.JobReasonDeadlineExceeded,
			wantReason: appv1alpha1.CronRunReasonDeadlineExceeded},
		{name: "pod already gone", jobReason: batchv1.JobReasonBackoffLimitExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, app, template := manualIntentFixture(t)
			failedCronJob(t, r, app, app.Name+"-29313831", tc.jobReason, tc.pod)
			reconcileManualIntent(t, r, app, template)
			run := runNamed(t, app, app.Name+"-29313831")
			if run.Status != appv1alpha1.CronRunFailed || run.FailureReason != tc.wantReason {
				t.Fatalf("run = %q reason %q, want Failed with %q", run.Status, run.FailureReason, tc.wantReason)
			}
			if (run.ExitCode == nil) != (tc.wantExit == nil) || (run.ExitCode != nil && *run.ExitCode != *tc.wantExit) {
				t.Fatalf("exit code = %v, want %v", run.ExitCode, tc.wantExit)
			}
			if run.MemoryLimit != tc.wantMemoryLimit {
				t.Fatalf("memory limit = %q, want %q", run.MemoryLimit, tc.wantMemoryLimit)
			}
		})
	}
}

// Kubernetes garbage-collects a terminal Job's Pod; the cause (and OOM memory
// limit) observed while it existed must survive in status rather than vanish on
// the next pass.
func TestFailedCronRunKeepsItsReasonAfterThePodIsGone(t *testing.T) {
	t.Run("non-zero exit", func(t *testing.T) {
		r, app, template := manualIntentFixture(t)
		name := app.Name + "-29313831"
		failedCronJob(t, r, app, name, batchv1.JobReasonBackoffLimitExceeded, terminatedPod("Error", 3))
		reconcileManualIntent(t, r, app, template)

		if err := r.Delete(t.Context(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name + "-pod", Namespace: app.Namespace}}); err != nil {
			t.Fatal(err)
		}
		reconcileManualIntent(t, r, app, template)
		run := runNamed(t, app, name)
		if run.FailureReason != appv1alpha1.CronRunReasonNonZeroExit || run.ExitCode == nil || *run.ExitCode != 3 {
			t.Fatalf("after the Pod is gone: reason %q exit %v, want NonZeroExit 3", run.FailureReason, run.ExitCode)
		}
	})
	t.Run("out of memory", func(t *testing.T) {
		r, app, template := manualIntentFixture(t)
		name := app.Name + "-29313832"
		failedCronJob(t, r, app, name, batchv1.JobReasonBackoffLimitExceeded, terminatedPod("OOMKilled", 137, "2Gi"))
		reconcileManualIntent(t, r, app, template)

		if err := r.Delete(t.Context(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name + "-pod", Namespace: app.Namespace}}); err != nil {
			t.Fatal(err)
		}
		reconcileManualIntent(t, r, app, template)
		run := runNamed(t, app, name)
		if run.FailureReason != appv1alpha1.CronRunReasonOOMKilled || run.ExitCode == nil || *run.ExitCode != 137 || run.MemoryLimit != "2Gi" {
			t.Fatalf("after the Pod is gone: reason %q exit %v memoryLimit %q, want OOMKilled 137 2Gi", run.FailureReason, run.ExitCode, run.MemoryLimit)
		}
	})
}

// A run that succeeded, or one a user canceled, carries no failure reason even
// if its Pod exited non-zero on the way down.
func TestOnlyFailedCronRunsCarryAReason(t *testing.T) {
	if reason, exit, limit := cronPodFailure(terminatedPod("Completed", 0, "512Mi")); reason != "" || exit != nil || limit != "" {
		t.Fatalf("exit 0 = (%q, %v, %q), want no failure", reason, exit, limit)
	}
	run := appv1alpha1.CronRun{Name: "x", Status: appv1alpha1.CronRunCanceled}
	r, _, _ := manualIntentFixture(t)
	r.observeCronRunFailure(t.Context(), &batchv1.Job{}, &run)
	if run.FailureReason != "" || run.ExitCode != nil || run.MemoryLimit != "" {
		t.Fatalf("canceled run = %+v, want no failure reason", run)
	}
}

func waitingCronPod(image, reason, msg string, created time.Time, pullSecret string) *corev1.Pod {
	var secrets []corev1.LocalObjectReference
	if pullSecret != "" {
		secrets = []corev1.LocalObjectReference{{Name: pullSecret}}
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(created)},
		Spec: corev1.PodSpec{
			ImagePullSecrets: secrets,
			Containers:       []corev1.Container{{Name: appContainerName, Image: image}},
		},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name:  appContainerName,
			Image: image,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason, Message: msg}},
		}}},
	}
}

// w35/m932: permanent pull failures fail after ImagePullGrace (immediately for
// InvalidImageName), CreateContainerConfigError fails after ImagePullGrace,
// transient pull failures retry until cronRunTransientPullTimeout, and
// non-pull Waiting states (e.g. ContainerCreating / unschedulable) never fail.
func TestCronPodPullFailureClassification(t *testing.T) {
	r := &AppReconciler{Registry: "zot.bex-registry.svc:5000"}
	const img = "docker.io/acme/nightly:gone"
	created := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

	t.Run("permanent 404 waits through pull grace then fails with Render cause", func(t *testing.T) {
		pod := waitingCronPod(img, "ImagePullBackOff", `Back-off pulling image "`+img+`": ErrImagePull: manifest unknown`, created, "")
		early := r.cronPodPullFailure(pod, "", created.Add(predeploy.ImagePullGrace-10*time.Second))
		if early.failed || early.requeueAfter != 10*time.Second {
			t.Fatalf("before grace = %+v, want retry in 10s", early)
		}
		got := r.cronPodPullFailure(pod, "", created.Add(predeploy.ImagePullGrace))
		code, _, ok := appv1alpha1.ParseDeployReason(got.message)
		if !got.failed || !ok || code != appv1alpha1.DeployReasonImageNotFound || got.image != img {
			t.Fatalf("at grace = %+v (code=%q ok=%v), want ImageNotFound for %s", got, code, ok, img)
		}
	})

	t.Run("401/403 with and without registry credential names Render cause", func(t *testing.T) {
		credPod := waitingCronPod(img, "ErrImagePull", "401 Unauthorized", created, "regcred")
		cred := r.cronPodPullFailure(credPod, "", created.Add(predeploy.ImagePullGrace))
		if code, _, ok := appv1alpha1.ParseDeployReason(cred.message); !cred.failed || !ok || code != appv1alpha1.DeployReasonImageCredential {
			t.Fatalf("credentialed 401 = %+v (code=%q)", cred, code)
		}
		anonPod := waitingCronPod(img, "ImagePullBackOff", "403 Forbidden", created, "")
		anon := r.cronPodPullFailure(anonPod, "", created.Add(predeploy.ImagePullGrace))
		if code, _, ok := appv1alpha1.ParseDeployReason(anon.message); !anon.failed || !ok || code != appv1alpha1.DeployReasonImageAccess {
			t.Fatalf("anonymous 403 = %+v (code=%q)", anon, code)
		}
	})

	t.Run("InvalidImageName fails immediately", func(t *testing.T) {
		pod := waitingCronPod("Bad/Image:TAG", appv1alpha1.ReasonInvalidImageName, "invalid reference format", created, "")
		got := r.cronPodPullFailure(pod, "", created)
		if !got.failed || !strings.Contains(got.message, "image reference is invalid") || got.image != "Bad/Image:TAG" {
			t.Fatalf("InvalidImageName = %+v, want immediate failure", got)
		}
	})
}

func TestCronPodPullFailureTransientAndConfig(t *testing.T) {
	r := &AppReconciler{Registry: "zot.bex-registry.svc:5000"}
	const img = "docker.io/acme/nightly:gone"
	created := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

	t.Run("CreateContainerConfigError waits through pull grace then fails", func(t *testing.T) {
		pod := waitingCronPod(img, appv1alpha1.ReasonCreateContainerConfigError, `secret "missing-env" not found`, created, "")
		early := r.cronPodPullFailure(pod, "", created.Add(30*time.Second))
		if early.failed || early.requeueAfter != predeploy.ImagePullGrace-30*time.Second {
			t.Fatalf("before grace = %+v, want retry after remaining grace", early)
		}
		got := r.cronPodPullFailure(pod, "", created.Add(predeploy.ImagePullGrace))
		if !got.failed || !strings.Contains(got.message, `secret "missing-env" not found`) || got.image != img {
			t.Fatalf("at grace = %+v, want config error failure", got)
		}
	})

	t.Run("transient 429 and 5xx keep retrying past pull grace until transient bound", func(t *testing.T) {
		for _, tc := range []struct {
			name, kubelet, wantCode string
		}{
			{"429 rate limit", "429 Too Many Requests: toomanyrequests", appv1alpha1.DeployReasonImageRegistryRateLimited},
			{"503 unavailable", "503 Service Unavailable", appv1alpha1.DeployReasonImageRegistryUnavailable},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pod := waitingCronPod(img, "ImagePullBackOff", tc.kubelet, created, "")
				atGrace := r.cronPodPullFailure(pod, "", created.Add(predeploy.ImagePullGrace+time.Minute))
				if atGrace.failed || atGrace.requeueAfter <= 0 {
					t.Fatalf("past pull grace = %+v, want still retrying", atGrace)
				}
				justBefore := r.cronPodPullFailure(pod, "", created.Add(cronRunTransientPullTimeout-time.Second))
				if justBefore.failed || justBefore.requeueAfter != time.Second {
					t.Fatalf("1s before transient bound = %+v, want retry in 1s", justBefore)
				}
				atBound := r.cronPodPullFailure(pod, "", created.Add(cronRunTransientPullTimeout))
				code, _, ok := appv1alpha1.ParseDeployReason(atBound.message)
				if !atBound.failed || !ok || code != tc.wantCode {
					t.Fatalf("at transient bound = %+v (code=%q ok=%v), want %s", atBound, code, ok, tc.wantCode)
				}
			})
		}
	})

	t.Run("unschedulable or ContainerCreating pod never fails", func(t *testing.T) {
		pod := waitingCronPod(img, "ContainerCreating", "", created, "")
		if got := r.cronPodPullFailure(pod, "", created.Add(time.Hour)); got.failed || got.requeueAfter != 0 {
			t.Fatalf("ContainerCreating = %+v, want untouched", got)
		}
		unscheduled := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(created)}}
		if got := r.cronPodPullFailure(unscheduled, "", created.Add(time.Hour)); got.failed || got.requeueAfter != 0 {
			t.Fatalf("unschedulable = %+v, want untouched", got)
		}
	})
}

// w35/m932: a scheduled run whose Pod is stuck in ImagePullBackOff past the
// pull grace is recorded Failed with CronRunReasonImagePullFailed and its Job
// is deleted; foreign Jobs and canceled runs are untouched.
func TestCronRunPullFailureDeletesOwnedJobAndKeepsReason(t *testing.T) {
	r, app, template := manualIntentFixture(t)
	now := time.Date(2026, 12, 13, 8, 5, 0, 0, time.UTC)
	r.cronNow = func() time.Time { return now }
	app.Spec.Image = "docker.io/acme/nightly:gone"
	app.Status.Image = app.Spec.Image
	app.Spec.RunAt = ""
	persistManualIntent(t, r, app)
	reconcileManualIntent(t, r, app, template)

	var cron batchv1.CronJob
	if err := r.Get(t.Context(), client.ObjectKey{Namespace: app.Namespace, Name: appv1alpha1.CronJobName(app.Name)}, &cron); err != nil {
		t.Fatal(err)
	}
	cron.UID = "cron-uid-1"
	if err := r.Update(t.Context(), &cron); err != nil {
		t.Fatal(err)
	}

	start := metav1.NewTime(now.Add(-2 * time.Minute))
	jobName := app.Name + "-29313900"
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: jobName, Namespace: app.Namespace, UID: "job-uid-1",
			Labels:          map[string]string{labelApp: app.Name},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(&cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
		},
		Status: batchv1.JobStatus{StartTime: &start},
	}
	if err := r.Create(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	pod := waitingCronPod(app.Spec.Image, "ImagePullBackOff", `Back-off pulling image: ErrImagePull: 404 Not Found`, start.Time, "")
	pod.Name, pod.Namespace = jobName+"-pod", app.Namespace
	pod.Labels = map[string]string{batchv1.ControllerUidLabel: string(job.UID)}
	if err := r.Create(t.Context(), pod); err != nil {
		t.Fatal(err)
	}

	// Also create a foreign Job sharing labelApp (no controller ownerRef): must never be deleted.
	foreign := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-foreign", Namespace: app.Namespace, UID: "foreign-uid", Labels: map[string]string{labelApp: app.Name}},
		Status:     batchv1.JobStatus{StartTime: &start},
	}
	if err := r.Create(t.Context(), foreign); err != nil {
		t.Fatal(err)
	}
	foreignPod := waitingCronPod(app.Spec.Image, "ImagePullBackOff", `404 Not Found`, start.Time, "")
	foreignPod.Name, foreignPod.Namespace = foreign.Name+"-pod", app.Namespace
	foreignPod.Labels = map[string]string{batchv1.ControllerUidLabel: string(foreign.UID)}
	if err := r.Create(t.Context(), foreignPod); err != nil {
		t.Fatal(err)
	}

	res, err := r.convergeCronRuntime(t.Context(), app, template)
	if err != nil {
		t.Fatal(err)
	}
	if err := updateStatusIfChanged(t.Context(), r.Client, app); err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter != time.Second {
		t.Errorf("requeueAfter = %v, want 1s while failed Job cleans up", res.RequeueAfter)
	}
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(job), &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("failed owned Job still exists: err=%v", err)
	}
	if err := r.Get(t.Context(), client.ObjectKeyFromObject(foreign), &batchv1.Job{}); err != nil {
		t.Fatalf("foreign Job was touched: err=%v", err)
	}

	run := runNamed(t, app, jobName)
	if run.Status != appv1alpha1.CronRunFailed || run.FailureReason != appv1alpha1.CronRunReasonImagePullFailed ||
		run.Image != app.Spec.Image || !strings.Contains(run.FailureMessage, app.Spec.Image) || run.FinishedAt == "" {
		t.Fatalf("failed run = %+v, want Failed/ImagePullFailed with image & message", run)
	}

	// Next reconcile after the Job is gone must retain the Failed record and its cause.
	reconcileManualIntent(t, r, app, template)
	after := runNamed(t, app, jobName)
	if after != run {
		t.Fatalf("after Job GC: run = %+v, want %+v", after, run)
	}
}
