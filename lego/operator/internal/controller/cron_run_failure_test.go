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
	"encoding/json"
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
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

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

func disruptedPod(disruptionReason, termReason string, exit int32, memoryLimits ...string) *corev1.Pod {
	pod := terminatedPod(termReason, exit, memoryLimits...)
	pod.Status.Conditions = append(pod.Status.Conditions, corev1.PodCondition{
		Type:   corev1.DisruptionTarget,
		Status: corev1.ConditionTrue,
		Reason: disruptionReason,
	})
	return pod
}

func completedCronJob(t *testing.T, r *AppReconciler, app *appv1alpha1.App, name string, pod *corev1.Pod) {
	t.Helper()
	start := metav1.NewTime(time.Date(2026, time.October, 5, 5, 51, 0, 0, time.UTC))
	done := metav1.NewTime(start.Add(25 * time.Second))
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace, UID: types.UID(name + "-uid"), Labels: map[string]string{labelApp: app.Name}},
		Spec:       batchv1.JobSpec{BackoffLimit: new(int32(0))},
		Status: batchv1.JobStatus{StartTime: &start, CompletionTime: &done, Succeeded: 1, Conditions: []batchv1.JobCondition{{
			Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: done,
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

// w4/m114 live closeout 2026-10-05: 19 failing runs (`exit 3`) reached
// `unsuccessful` within seconds, but no surface said why. A failed run now
// records its cause from the Job and its Pod — and on OOMKilled, the killed
// app container's actual memory limit (w22/m848). w35/m933 reads
// DisruptionTarget first so API evictions, preemptions and taint-manager
// deletions read Evicted even when the container exited 0 or 143/137.
func TestFailedCronRunRecordsWhyItFailed(t *testing.T) {
	disruptedFalse := terminatedPod("Error", 3, "512Mi")
	disruptedFalse.Status.Conditions = []corev1.PodCondition{{
		Type: corev1.DisruptionTarget, Status: corev1.ConditionFalse, Reason: "EvictionByEvictionAPI",
	}}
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
		{name: "genuine SIGTERM exit 143 without disruption", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("Error", 143, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonNonZeroExit, wantExit: new(int32(143))},
		{name: "DisruptionTarget false still reports non-zero exit", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: disruptedFalse,
			wantReason: appv1alpha1.CronRunReasonNonZeroExit, wantExit: new(int32(3))},
		{name: "out of memory 512Mi", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137)), wantMemoryLimit: "512Mi"},
		{name: "out of memory 2Gi", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137, "2Gi"),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137)), wantMemoryLimit: "2Gi"},
		{name: "out of memory without limit", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: terminatedPod("OOMKilled", 137),
			wantReason: appv1alpha1.CronRunReasonOOMKilled, wantExit: new(int32(137))},
		{name: "evicted by kubelet", jobReason: batchv1.JobReasonBackoffLimitExceeded, pod: &corev1.Pod{
			Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name:      appContainerName,
				Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")}},
			}}},
			Status: corev1.PodStatus{Reason: "Evicted"},
		},
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "API eviction with SIGTERM exit 143", jobReason: batchv1.JobReasonBackoffLimitExceeded,
			pod:        disruptedPod("EvictionByEvictionAPI", "Error", 143, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "scheduler preemption with SIGKILL exit 137", jobReason: batchv1.JobReasonBackoffLimitExceeded,
			pod:        disruptedPod("PreemptionByScheduler", "Error", 137, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "taint-manager deletion with exit 0", jobReason: batchv1.JobReasonBackoffLimitExceeded,
			pod:        disruptedPod("DeletionByTaintManager", "Completed", 0, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "DisruptionTarget takes precedence over OOMKilled", jobReason: batchv1.JobReasonBackoffLimitExceeded,
			pod:        disruptedPod("EvictionByEvictionAPI", "OOMKilled", 137, "512Mi"),
			wantReason: appv1alpha1.CronRunReasonEvicted},
		{name: "PodFailurePolicy disruption survives pod GC", jobReason: batchv1.JobReasonPodFailurePolicy,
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

// w35/m933: a disrupted run whose container caught SIGTERM and exited 0 leaves
// its Kubernetes Job JobComplete, yet its Pod carries DisruptionTarget=True.
// The operator must reclassify it as Failed/Evicted, refuse to advance
// LastSuccessfulRunAt, and keep that verdict after Kubernetes deletes the Pod
// while the Job still exists.
func TestDisruptedExitZeroCronRunEndsEvictedAndStaysEvictedAfterPodGC(t *testing.T) {
	t.Run("disrupted exit 0 ends Failed/Evicted and survives pod GC", func(t *testing.T) {
		r, app, template := manualIntentFixture(t)
		name := app.Name + "-29313840"
		completedCronJob(t, r, app, name, disruptedPod("EvictionByEvictionAPI", "Completed", 0, "512Mi"))
		reconcileManualIntent(t, r, app, template)

		run := runNamed(t, app, name)
		if run.Status != appv1alpha1.CronRunFailed || run.FailureReason != appv1alpha1.CronRunReasonEvicted || run.ExitCode != nil {
			t.Fatalf("disrupted exit-0 run = %+v, want Failed/Evicted with nil exitCode", run)
		}
		if app.Status.LastSuccessfulRunAt != "" {
			t.Fatalf("LastSuccessfulRunAt = %q, want empty for evicted exit-0 run", app.Status.LastSuccessfulRunAt)
		}

		// After the Pod is garbage-collected while the JobComplete Job still sits
		// in the cluster, the next pass must keep Failed/Evicted and never flip
		// back to Succeeded.
		if err := r.Delete(t.Context(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name + "-pod", Namespace: app.Namespace}}); err != nil {
			t.Fatal(err)
		}
		reconcileManualIntent(t, r, app, template)
		after := runNamed(t, app, name)
		if after.Status != appv1alpha1.CronRunFailed || after.FailureReason != appv1alpha1.CronRunReasonEvicted || after.ExitCode != nil {
			t.Fatalf("after pod GC: run = %+v, want Failed/Evicted", after)
		}
		if app.Status.LastSuccessfulRunAt != "" {
			t.Fatalf("after pod GC: LastSuccessfulRunAt = %q, want empty", app.Status.LastSuccessfulRunAt)
		}
	})

	t.Run("undisrupted exit 0 still succeeds and advances LastSuccessfulRunAt", func(t *testing.T) {
		r, app, template := manualIntentFixture(t)
		name := app.Name + "-29313841"
		completedCronJob(t, r, app, name, terminatedPod("Completed", 0, "512Mi"))
		reconcileManualIntent(t, r, app, template)

		run := runNamed(t, app, name)
		if run.Status != appv1alpha1.CronRunSucceeded || run.FailureReason != "" || run.ExitCode != nil {
			t.Fatalf("normal exit-0 run = %+v, want Succeeded with no failure reason", run)
		}
		if app.Status.LastSuccessfulRunAt == "" {
			t.Fatal("LastSuccessfulRunAt empty after genuine success")
		}
	})

	t.Run("canceled run stays Canceled even if its Pod was disrupted", func(t *testing.T) {
		r, app, template := manualIntentFixture(t)
		name := app.Name + "-29313842"
		completedCronJob(t, r, app, name, disruptedPod("EvictionByEvictionAPI", "Completed", 0, "512Mi"))
		app.Spec.CancelRun = &appv1alpha1.CronRunCancellation{Name: name, RequestedAt: "2026-10-05T05:51:20Z"}
		persistManualIntent(t, r, app)
		reconcileManualIntent(t, r, app, template)

		run := runNamed(t, app, name)
		if run.Status != appv1alpha1.CronRunCanceled || run.FailureReason != "" {
			t.Fatalf("canceled run = %+v, want Canceled with no failure reason", run)
		}
	})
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
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).Build(), Registry: "zot.bex-registry.svc:5000"}
	const img = "docker.io/acme/nightly:gone"
	created := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

	t.Run("permanent 404 waits through pull grace then fails with Render cause", func(t *testing.T) {
		pod := waitingCronPod(img, "ImagePullBackOff", `Back-off pulling image "`+img+`": ErrImagePull: manifest unknown`, created, "")
		early := r.cronPodPullFailure(context.Background(), pod, "", created.Add(predeploy.ImagePullGrace-10*time.Second))
		if early.failed || early.requeueAfter != 10*time.Second {
			t.Fatalf("before grace = %+v, want retry in 10s", early)
		}
		got := r.cronPodPullFailure(context.Background(), pod, "", created.Add(predeploy.ImagePullGrace))
		code, _, ok := appv1alpha1.ParseDeployReason(got.message)
		if !got.failed || !ok || code != appv1alpha1.DeployReasonImageNotFound || got.image != img {
			t.Fatalf("at grace = %+v (code=%q ok=%v), want ImageNotFound for %s", got, code, ok, img)
		}
	})

	t.Run("401/403 with and without registry credential names Render cause", func(t *testing.T) {
		credPod := waitingCronPod(img, "ErrImagePull", "401 Unauthorized", created, "regcred")
		cred := r.cronPodPullFailure(context.Background(), credPod, "", created.Add(predeploy.ImagePullGrace))
		if code, _, ok := appv1alpha1.ParseDeployReason(cred.message); !cred.failed || !ok || code != appv1alpha1.DeployReasonImageCredential {
			t.Fatalf("credentialed 401 = %+v (code=%q)", cred, code)
		}
		anonPod := waitingCronPod(img, "ImagePullBackOff", "403 Forbidden", created, "")
		anon := r.cronPodPullFailure(context.Background(), anonPod, "", created.Add(predeploy.ImagePullGrace))
		if code, _, ok := appv1alpha1.ParseDeployReason(anon.message); !anon.failed || !ok || code != appv1alpha1.DeployReasonImageAccess {
			t.Fatalf("anonymous 403 = %+v (code=%q)", anon, code)
		}
	})

	t.Run("InvalidImageName fails immediately", func(t *testing.T) {
		pod := waitingCronPod("Bad/Image:TAG", appv1alpha1.ReasonInvalidImageName, "invalid reference format", created, "")
		got := r.cronPodPullFailure(context.Background(), pod, "", created)
		if !got.failed || !strings.Contains(got.message, "image reference is invalid") || got.image != "Bad/Image:TAG" {
			t.Fatalf("InvalidImageName = %+v, want immediate failure", got)
		}
	})
}

func TestCronPodPullFailureTransientAndConfig(t *testing.T) {
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).Build(), Registry: "zot.bex-registry.svc:5000"}
	const img = "docker.io/acme/nightly:gone"
	created := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

	t.Run("CreateContainerConfigError waits through pull grace then fails", func(t *testing.T) {
		pod := waitingCronPod(img, appv1alpha1.ReasonCreateContainerConfigError, `secret "missing-env" not found`, created, "")
		early := r.cronPodPullFailure(context.Background(), pod, "", created.Add(30*time.Second))
		if early.failed || early.requeueAfter != predeploy.ImagePullGrace-30*time.Second {
			t.Fatalf("before grace = %+v, want retry after remaining grace", early)
		}
		got := r.cronPodPullFailure(context.Background(), pod, "", created.Add(predeploy.ImagePullGrace))
		if !got.failed || !strings.Contains(got.message, `secret "missing-env" not found`) || got.image != img {
			t.Fatalf("at grace = %+v, want config error failure", got)
		}
	})

	t.Run("an error that may pass keeps retrying past pull grace until transient bound", func(t *testing.T) {
		host := appv1alpha1.DeployReasonParam{Name: "host", Value: "docker.io"}
		image := appv1alpha1.DeployReasonParam{Name: "image", Value: img}
		for _, tc := range []struct {
			name, kubelet, want string
		}{
			{"429 rate limit", "429 Too Many Requests: toomanyrequests", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryRateLimited, host, image)},
			{"503 unavailable", "503 Service Unavailable", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryUnavailable, host, image)},
			{"the platform's proxy", "proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed, image)},
			{"no cause", "unexpected status from GET request to https://cdn.example/x: 400 Bad Request", appv1alpha1.TerminalStallText(predeploy.UnnamedPullFailure(img))},
		} {
			t.Run(tc.name, func(t *testing.T) {
				pod := waitingCronPod(img, "ImagePullBackOff", tc.kubelet, created, "")
				atGrace := r.cronPodPullFailure(context.Background(), pod, "", created.Add(predeploy.ImagePullGrace+time.Minute))
				if atGrace.failed || atGrace.requeueAfter <= 0 {
					t.Fatalf("past pull grace = %+v, want still retrying", atGrace)
				}
				justBefore := r.cronPodPullFailure(context.Background(), pod, "", created.Add(cronRunTransientPullTimeout-time.Second))
				if justBefore.failed || justBefore.requeueAfter != time.Second {
					t.Fatalf("1s before transient bound = %+v, want retry in 1s", justBefore)
				}
				atBound := r.cronPodPullFailure(context.Background(), pod, "", created.Add(cronRunTransientPullTimeout))
				if !atBound.failed || atBound.message != tc.want {
					t.Fatalf("at transient bound = %+v, want %q", atBound, tc.want)
				}
			})
		}
	})

	t.Run("unschedulable or ContainerCreating pod never fails", func(t *testing.T) {
		pod := waitingCronPod(img, "ContainerCreating", "", created, "")
		if got := r.cronPodPullFailure(context.Background(), pod, "", created.Add(time.Hour)); got.failed || got.requeueAfter != 0 {
			t.Fatalf("ContainerCreating = %+v, want untouched", got)
		}
		unscheduled := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(created)}}
		if got := r.cronPodPullFailure(context.Background(), unscheduled, "", created.Add(time.Hour)); got.failed || got.requeueAfter != 0 {
			t.Fatalf("unschedulable = %+v, want untouched", got)
		}
	})
}

// A run whose container the runtime cannot create ends 10 minutes after its pod
// was scheduled. The kubelet's next try may pass, as one does on a new node
// that has no seccomp profile yet, and that pod had waited minutes for the
// node: neither the wait nor the 90-second pull grace may end its run.
func TestCronPodContainerCreateFailure(t *testing.T) {
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).Build(), Registry: "zot.bex-registry.svc:5000"}
	const img = "docker.io/acme/nightly:v1"
	created := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	scheduled := created.Add(6 * time.Minute)
	for _, tc := range []struct {
		name      string
		condition corev1.ConditionStatus
		state     *corev1.ContainerState
		at        time.Time
		want      time.Duration
		failed    bool
	}{
		{name: "first try on a new node", condition: corev1.ConditionTrue, at: scheduled.Add(5 * time.Second), want: predeploy.ContainerCreateGrace - 5*time.Second},
		{name: "past the pull grace", condition: corev1.ConditionTrue, at: scheduled.Add(predeploy.ImagePullGrace), want: predeploy.ContainerCreateGrace - predeploy.ImagePullGrace},
		{name: "a second before the bound", condition: corev1.ConditionTrue, at: scheduled.Add(predeploy.ContainerCreateGrace - time.Second), want: time.Second},
		{name: "at the bound", condition: corev1.ConditionTrue, at: scheduled.Add(predeploy.ContainerCreateGrace), failed: true},
		{name: "not known to be scheduled", condition: corev1.ConditionFalse, at: scheduled.Add(time.Hour)},
		{name: "running", condition: corev1.ConditionTrue, at: scheduled.Add(time.Hour),
			state: &corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(scheduled)}}},
		{name: "ended", condition: corev1.ConditionTrue, at: scheduled.Add(time.Hour),
			state: &corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "StartError", ExitCode: 128}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := waitingCronPod(img, createContainerError,
				`failed to create containerd container: cannot load seccomp profile "/var/lib/kubelet/seccomp/x.json"`, created, "")
			pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: tc.condition, LastTransitionTime: metav1.NewTime(scheduled)}}
			if tc.state != nil {
				pod.Status.ContainerStatuses[0].State = *tc.state
			}
			got := r.cronPodPullFailure(t.Context(), pod, "", tc.at)
			if got.failed != tc.failed || got.requeueAfter != tc.want {
				t.Fatalf("got %+v, want failed %v, requeue %v", got, tc.failed, tc.want)
			}
			if !tc.failed {
				return
			}
			if !strings.Contains(got.message, "The image was pulled") || !strings.Contains(got.message, predeploy.UncreatedContainerAdvice) || got.image != img {
				t.Errorf("failure = %+v, want the cause, what to check and the image", got)
			}
			if strings.Contains(got.message, "kubelet") || strings.Contains(got.message, "containerd") {
				t.Errorf("message %q carries the node's own text", got.message)
			}
		})
	}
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

// w35/m933: scheduled, manual, restored-over-cancel, and held-pending-build
// cron run pod templates all carry safe-to-evict=false, and upgrading a
// pre-m933 Running or Hibernated cron job updates its CronJob template in place
// without changing the release fingerprint or opening a deploy.
func TestCronRunSafeToEvictAndPreUpgradePaths(t *testing.T) {
	t.Run("scheduled and manual templates carry safe-to-evict=false", func(t *testing.T) {
		scheme := wakeScheme()
		app := activeApp("tea-cron-pin")
		app.UID = "cron-pin-uid"
		app.Spec.Type = appv1alpha1.TypeCronJob
		app.Spec.Tier = ""
		app.Spec.Expose = false
		app.Spec.Schedule = "*/5 * * * *"
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
			WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
		r := wakeReconciler(cl, scheme)
		nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
		reconcileTwice(t, r, nn)

		var cron batchv1.CronJob
		if err := cl.Get(t.Context(), nn, &cron); err != nil {
			t.Fatalf("CronJob: %v", err)
		}
		if got := cron.Spec.JobTemplate.Spec.Template.Annotations[safeToEvictAnnotation]; got != "false" {
			t.Fatalf("scheduled template safe-to-evict = %q, want \"false\"", got)
		}

		var live appv1alpha1.App
		if err := cl.Get(t.Context(), nn, &live); err != nil {
			t.Fatal(err)
		}
		live.Spec.RunAt = "2026-12-13T01:00:00Z"
		if err := cl.Update(t.Context(), &live); err != nil {
			t.Fatal(err)
		}
		reconcileTwice(t, r, nn)
		var manual batchv1.Job
		if err := cl.Get(t.Context(), types.NamespacedName{Namespace: nn.Namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, live.Spec.RunAt)}, &manual); err != nil {
			t.Fatalf("manual Job: %v", err)
		}
		if got := manual.Spec.Template.Annotations[safeToEvictAnnotation]; got != "false" {
			t.Fatalf("manual template safe-to-evict = %q, want \"false\"", got)
		}
	})

	t.Run("pre-m933 upgrade opens no deploy for Running or Hibernated cron jobs", func(t *testing.T) {
		for _, suspended := range []bool{false, true} {
			phase := appv1alpha1.PhaseRunning
			if suspended {
				phase = appv1alpha1.PhaseHibernated
			}
			scheme := wakeScheme()
			app := activeApp("tea-cron-upg")
			app.UID = "cron-upg-uid"
			app.Generation = 1
			app.Finalizers = []string{finalizer}
			app.Spec.Type = appv1alpha1.TypeCronJob
			app.Spec.Tier = ""
			app.Spec.Expose = false
			app.Spec.Schedule = "*/5 * * * *"
			app.Spec.Suspended = suspended
			id := desiredAppReleaseIdentity(app.Spec)
			app.Status = appv1alpha1.AppStatus{
				Phase:                      phase,
				ObservedGeneration:         1,
				ReleaseGeneration:          1,
				ActiveRevision:             "rev-1",
				Image:                      app.Spec.Image,
				ArtifactImage:              app.Spec.Image,
				ArtifactFingerprint:        id.artifact,
				ReleaseArtifactFingerprint: id.artifact,
				ReleaseFingerprint:         id.release,
				ReleaseSettingsFingerprint: releaseSettingsFingerprint(app.Spec),
			}
			r := &AppReconciler{Scheme: scheme, Mode: ModeKubernetes}
			legacyTmpl := r.cronPodSpec(app, app.Spec.Image, 0, map[string]string{labelApp: app.Name}, launchUnknown, "")
			delete(legacyTmpl.Annotations, safeToEvictAnnotation)
			legacyTmpl.Annotations = nil
			cj := &batchv1.CronJob{
				ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.CronJobName(app.Name), Namespace: app.Namespace},
				Spec: batchv1.CronJobSpec{
					Schedule: app.Spec.Schedule,
					Suspend:  new(suspended),
					JobTemplate: batchv1.JobTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{Labels: legacyTmpl.Labels},
						Spec:       batchv1.JobSpec{Template: legacyTmpl},
					},
				},
			}
			_ = controllerutil.SetControllerReference(app, cj, scheme)
			rawTmpl, _ := json.Marshal(legacyTmpl)
			rawSpec, _ := json.Marshal(appv1alpha1.ReleaseRecordSpec{Version: 1, SettingsFingerprint: releaseSettingsFingerprint(app.Spec)})
			rec := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(app.Name, 1), Namespace: app.Namespace},
				Data: map[string][]byte{
					appv1alpha1.ReleaseRecordPodTemplateKey: rawTmpl,
					appv1alpha1.ReleaseRecordSpecKey:        rawSpec,
				},
			}
			_ = controllerutil.SetControllerReference(app, rec, scheme)

			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, cj, rec).
				WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
			r = wakeReconciler(cl, scheme)
			nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}

			if _, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: nn}); err != nil {
				t.Fatalf("suspended=%v Reconcile: %v", suspended, err)
			}
			if _, err := r.reconcileSavedConfigurationStatus(t.Context(), reconcile.Request{NamespacedName: nn}); err != nil {
				t.Fatalf("suspended=%v saved config: %v", suspended, err)
			}
			var got appv1alpha1.App
			if err := cl.Get(t.Context(), nn, &got); err != nil {
				t.Fatal(err)
			}
			if got.Status.Phase != phase || got.Status.ReleaseGeneration != 1 || got.Status.ActiveRevision != "rev-1" ||
				got.Status.ReleaseFingerprint != id.release || got.Status.UndeployedChanges {
				t.Fatalf("suspended=%v upgrade mutated release state: %+v", suspended, got.Status)
			}
			var upgraded batchv1.CronJob
			if err := cl.Get(t.Context(), nn, &upgraded); err != nil {
				t.Fatal(err)
			}
			if v := upgraded.Spec.JobTemplate.Spec.Template.Annotations[safeToEvictAnnotation]; v != "false" {
				t.Fatalf("suspended=%v upgraded CronJob safe-to-evict = %q, want \"false\"", suspended, v)
			}
		}
	})

	t.Run("restored pre-m933 template and held pending-build template both carry safe-to-evict=false", func(t *testing.T) {
		scheme := wakeScheme()
		app := activeApp("tea-cron-restore")
		app.UID = "cron-restore-uid"
		app.Generation = 2
		app.Annotations = map[string]string{
			appv1alpha1.AnnotationReleaseGeneration:         "2",
			appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
		}
		app.Spec.Type = appv1alpha1.TypeCronJob
		app.Spec.Tier = ""
		app.Spec.Expose = false
		app.Spec.Schedule = "*/5 * * * *"
		app.Status = appv1alpha1.AppStatus{
			Phase:             appv1alpha1.PhaseRunning,
			ReleaseGeneration: 1,
			ActiveRevision:    "rev-1",
			Image:             app.Spec.Image,
		}
		r := &AppReconciler{Scheme: scheme, Mode: ModeKubernetes}
		legacyTmpl := r.cronPodSpec(app, app.Spec.Image, 0, map[string]string{labelApp: app.Name}, launchUnknown, "")
		delete(legacyTmpl.Annotations, safeToEvictAnnotation)
		legacyTmpl.Annotations = nil
		rawTmpl, _ := json.Marshal(legacyTmpl)
		rawSpec, _ := json.Marshal(appv1alpha1.ReleaseRecordSpec{Version: 1})
		rec := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(app.Name, 1), Namespace: app.Namespace},
			Data: map[string][]byte{
				appv1alpha1.ReleaseRecordPodTemplateKey: rawTmpl,
				appv1alpha1.ReleaseRecordSpecKey:        rawSpec,
			},
		}
		_ = controllerutil.SetControllerReference(app, rec, scheme)
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, rec).
			WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
		r = wakeReconciler(cl, scheme)
		if _, err := r.reconcileCronJob(t.Context(), app, app.Spec.Image, 0); err != nil {
			t.Fatalf("reconcileCronJob restore: %v", err)
		}
		var cj batchv1.CronJob
		if err := cl.Get(t.Context(), types.NamespacedName{Name: app.Name, Namespace: app.Namespace}, &cj); err != nil {
			t.Fatal(err)
		}
		if got := cj.Spec.JobTemplate.Spec.Template.Annotations[safeToEvictAnnotation]; got != "false" {
			t.Fatalf("restored CronJob safe-to-evict = %q, want \"false\"", got)
		}

		// Strip the annotation to simulate a pre-m933 CronJob held during a newer build.
		delete(cj.Spec.JobTemplate.Spec.Template.Annotations, safeToEvictAnnotation)
		if err := cl.Update(t.Context(), &cj); err != nil {
			t.Fatal(err)
		}
		held, _, err := r.holdPendingCronArtifact(t.Context(), app, reconcile.Result{}, true)
		if err != nil || !held {
			t.Fatalf("holdPendingCronArtifact = (%v, %v), want (true, nil)", held, err)
		}
		if err := cl.Get(t.Context(), types.NamespacedName{Name: app.Name, Namespace: app.Namespace}, &cj); err != nil {
			t.Fatal(err)
		}
		if got := cj.Spec.JobTemplate.Spec.Template.Annotations[safeToEvictAnnotation]; got != "false" {
			t.Fatalf("held CronJob safe-to-evict = %q, want \"false\"", got)
		}
	})
}
