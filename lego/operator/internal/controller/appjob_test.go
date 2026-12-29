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
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestObserveAppJob pins how a one-off job's status reads its Kubernetes Job
// and pod (w6/m998): Render's pending → running → succeeded|failed, timed by
// the app container, with the failure named in the owner's terms.
func TestObserveAppJob(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	started := metav1.NewTime(now.Add(-90 * time.Second))
	finished := metav1.NewTime(now.Add(-5 * time.Second))
	pod := func(state corev1.ContainerState) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(now.Add(-10 * time.Minute))},
			Status:     corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: appContainerName, State: state}}},
		}
	}
	podWithMemory := func(state corev1.ContainerState, limit string) corev1.Pod {
		p := pod(state)
		if limit != "" {
			p.Spec.Containers = []corev1.Container{{
				Name: appContainerName,
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)},
				},
			}}
		}
		return p
	}
	evictedPod := func(msg string) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(now.Add(-10 * time.Minute))},
			Status: corev1.PodStatus{
				Phase:   corev1.PodFailed,
				Reason:  podReasonEvicted,
				Message: msg,
			},
		}
	}
	failedJob := func(reason string) *batchv1.Job {
		return &batchv1.Job{Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: reason, LastTransitionTime: finished,
		}}}}
	}
	running := corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: started}}
	exited := func(code int32, reason string) corev1.ContainerState {
		return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason, StartedAt: started, FinishedAt: finished}}
	}
	const ephemeralEvict = "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi."
	overlongEvict := strings.Repeat("a", appv1alpha1.EvictionMessageMaxLength+40)
	cases := []struct {
		name           string
		job            *batchv1.Job
		pods           []corev1.Pod
		phase          appv1alpha1.AppJobPhase
		reason         string
		exit           *int32
		memoryLimit    string
		evictionReason string
		started        bool
		finished       bool
		pullFailed     bool
	}{
		{name: "no pod yet is pending", job: &batchv1.Job{}, phase: appv1alpha1.AppJobPending},
		{name: "a pulling pod is pending", job: &batchv1.Job{}, pods: []corev1.Pod{pod(corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}})}, phase: appv1alpha1.AppJobPending},
		{name: "a running command is running from its start", job: &batchv1.Job{Status: batchv1.JobStatus{Active: 1}}, pods: []corev1.Pod{pod(running)}, phase: appv1alpha1.AppJobRunning, started: true},
		{name: "an exit the Job controller has not concluded is still running", job: &batchv1.Job{}, pods: []corev1.Pod{pod(exited(0, "Completed"))}, phase: appv1alpha1.AppJobRunning, exit: new(int32(0)), started: true, finished: true},
		{
			name: "a zero exit succeeded",
			job: &batchv1.Job{Status: batchv1.JobStatus{CompletionTime: &finished, Conditions: []batchv1.JobCondition{{
				Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
			}}}},
			pods: []corev1.Pod{podWithMemory(exited(0, "Completed"), "512Mi")}, phase: appv1alpha1.AppJobSucceeded, exit: new(int32(0)), started: true, finished: true,
		},
		{name: "a non-zero exit failed", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{podWithMemory(exited(1, "Error"), "512Mi")}, phase: appv1alpha1.AppJobFailed, reason: appv1alpha1.CronRunReasonNonZeroExit, exit: new(int32(1)), started: true, finished: true},
		{name: "an out-of-memory kill failed with container memory limit", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{podWithMemory(exited(137, "OOMKilled"), "512Mi")}, phase: appv1alpha1.AppJobFailed, reason: appv1alpha1.CronRunReasonOOMKilled, exit: new(int32(137)), memoryLimit: "512Mi", started: true, finished: true},
		{name: "an evicted pod failed with bounded kubelet message", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{evictedPod("  " + ephemeralEvict + "  ")}, phase: appv1alpha1.AppJobFailed, reason: appv1alpha1.CronRunReasonEvicted, evictionReason: ephemeralEvict, finished: true},
		{name: "an overlong eviction message is bounded", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{evictedPod(overlongEvict)}, phase: appv1alpha1.AppJobFailed, reason: appv1alpha1.CronRunReasonEvicted, evictionReason: appv1alpha1.BoundEvictionMessage(overlongEvict), finished: true},
		{name: "30 days failed with the deadline", job: failedJob(batchv1.JobReasonDeadlineExceeded), phase: appv1alpha1.AppJobFailed, reason: appv1alpha1.CronRunReasonDeadlineExceeded, finished: true},
		{
			name:  "an image that can never be pulled is reported",
			job:   &batchv1.Job{},
			pods:  []corev1.Pod{pod(corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "InvalidImageName", Message: "bad ref"}})},
			phase: appv1alpha1.AppJobPending, pullFailed: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			seen := observeAppJob(c.job, c.pods, now, false)
			if seen.phase != c.phase || seen.reason != c.reason || (seen.failedPullPod != nil) != c.pullFailed {
				t.Fatalf("observed %+v", seen)
			}
			if seen.memoryLimit != c.memoryLimit || seen.evictionReason != c.evictionReason {
				t.Fatalf("memoryLimit=%q evictionReason=%q, want %q %q", seen.memoryLimit, seen.evictionReason, c.memoryLimit, c.evictionReason)
			}
			if (seen.exitCode == nil) != (c.exit == nil) || (c.exit != nil && *seen.exitCode != *c.exit) {
				t.Fatalf("exit code = %v, want %v", seen.exitCode, c.exit)
			}
			if c.started != (seen.startedAt != nil) || (c.started && !seen.startedAt.Equal(&started)) {
				t.Fatalf("startedAt = %v", seen.startedAt)
			}
			if c.finished != (seen.finishedAt != nil) || (c.finished && !seen.finishedAt.Equal(&finished)) {
				t.Fatalf("finishedAt = %v", seen.finishedAt)
			}
		})
	}
}

// An image that keeps failing to pull ends its job 30 minutes after its pod was
// scheduled, on the first attempt that fails from then on. A pull that is only
// slow never does, nor does back-off, under which the next attempt may already
// be downloading.
func TestAppJobPullLimit(t *testing.T) {
	const (
		rateLimited = `failed to pull and unpack image "docker.io/acme/job:v1": unexpected status from HEAD request to https://registry-1.docker.io/v2/acme/job/manifests/v1: 429 Too Many Requests`
		unavailable = `failed to resolve reference "ghcr.io/acme/job:v1": unexpected status from HEAD request to https://ghcr.io/v2/acme/job/manifests/v1: 503 Service Unavailable`
		timedOut    = `failed to resolve reference "registry.example/job:v1": failed to do request: Head "https://registry.example/v2/job/manifests/v1": dial tcp 192.0.2.1:443: i/o timeout`
		bareBackOff = `Back-off pulling image "docker.io/acme/job:v1"`
	)
	scheduled := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, reason, message string
		createdBefore, after  time.Duration
		unscheduled           bool
		ended                 bool
	}{
		{name: "429 at 29 minutes", reason: "ErrImagePull", message: rateLimited, after: 29 * time.Minute},
		{name: "429 at 30 minutes", reason: "ErrImagePull", message: rateLimited, after: 30 * time.Minute, ended: true},
		{name: "503 at 29 minutes", reason: "ErrImagePull", message: unavailable, after: 29 * time.Minute},
		{name: "503 at 30 minutes", reason: "ErrImagePull", message: unavailable, after: 30 * time.Minute, ended: true},
		{name: "timeout at 29 minutes", reason: "ErrImagePull", message: timedOut, after: 29 * time.Minute},
		{name: "timeout at 30 minutes", reason: "ErrImagePull", message: timedOut, after: 30 * time.Minute, ended: true},
		{name: "an attempt that failed after a bare back-off at 29 minutes", reason: "ErrImagePull", message: bareBackOff, after: 29 * time.Minute},
		{name: "an attempt that failed after a bare back-off at 30 minutes", reason: "ErrImagePull", message: bareBackOff, after: 30 * time.Minute, ended: true},
		{name: "bare back-off past the limit waits for its next attempt", reason: imagePullBackOff, message: bareBackOff, after: 34 * time.Minute},
		{name: "back-off naming its cause past the limit waits too", reason: imagePullBackOff, message: bareBackOff + ": ErrImagePull: " + rateLimited, after: 34 * time.Minute},
		{name: "a slow first pull at 24 hours", reason: "ContainerCreating", after: 24 * time.Hour},
		{name: "created 31 minutes ago, scheduled 5 minutes ago", reason: "ErrImagePull", message: rateLimited, createdBefore: 26 * time.Minute, after: 5 * time.Minute},
		{name: "not known to be scheduled", reason: "ErrImagePull", message: rateLimited, after: 24 * time.Hour, unscheduled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "job-1-pod", CreationTimestamp: metav1.NewTime(scheduled.Add(-tc.createdBefore))},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: tc.reason, Message: tc.message}},
				}}},
			}
			if !tc.unscheduled {
				pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(scheduled)}}
			}
			seen := observeAppJob(&batchv1.Job{}, []corev1.Pod{pod}, scheduled.Add(tc.after), false)
			if seen.phase != appv1alpha1.AppJobPending || (seen.failedPullPod != nil) != tc.ended || seen.pullTransient != tc.ended {
				t.Fatalf("observed %+v, want ended %v", seen, tc.ended)
			}
		})
	}
}

// A job whose variable reads a Secret, or a key, that does not exist ends 30
// minutes after its pod was scheduled and names the variable. One the kubelet
// only failed to read goes on.
func TestAppJobMissingVariable(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{appv1alpha1.AddToScheme, corev1.AddToScheme, batchv1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	scheduled := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	from := func(name, secret, key string, optional bool) corev1.EnvVar {
		return corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: key, Optional: &optional,
		}}}
	}
	present := from("CACHE_URL", "red-1-app", "uri", false)
	for _, tc := range []struct {
		name        string
		env         []corev1.EnvVar
		reason      string
		after       time.Duration
		unscheduled bool
		want        string
	}{
		{name: "missing Secret at 29 minutes", env: []corev1.EnvVar{from("DATABASE_URL", "dpg-1-app", "uri", false)}, after: 29 * time.Minute},
		{name: "missing Secret at 30 minutes", env: []corev1.EnvVar{{Name: "PORT", Value: "1"}, present, from("DATABASE_URL", "dpg-1-app", "uri", false)}, after: 30 * time.Minute, want: "DATABASE_URL"},
		{name: "missing key", env: []corev1.EnvVar{present, from("POOL_URL", "red-1-app", "pooler-uri", false)}, after: 30 * time.Minute, want: "POOL_URL"},
		{name: "every Secret exists", env: []corev1.EnvVar{present}, after: 24 * time.Hour},
		{name: "only an optional one is missing", env: []corev1.EnvVar{present, from("EXTRA", "dpg-1-app", "uri", true)}, after: 24 * time.Hour},
		{name: "not known to be scheduled", env: []corev1.EnvVar{from("DATABASE_URL", "dpg-1-app", "uri", false)}, after: 24 * time.Hour, unscheduled: true},
		{name: "still pulling its image", env: []corev1.EnvVar{from("DATABASE_URL", "dpg-1-app", "uri", false)}, reason: "ContainerCreating", after: 24 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appJob := &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"},
				Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobPending, JobName: "job-1"},
			}
			kj := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"}}
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1-pod", Labels: map[string]string{appv1alpha1.LabelJob: "job-1"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Env: tc.env}}},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
						Reason: cmp.Or(tc.reason, createContainerConfigError), Message: `secret "dpg-1-app" not found`,
					}},
				}}},
			}
			if !tc.unscheduled {
				pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(scheduled)}}
			}
			datastore := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "red-1-app"}, Data: map[string][]byte{"uri": []byte("redis://")}}
			c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(appJob).WithObjects(appJob, kj, pod, datastore).Build()
			now := scheduled.Add(tc.after)
			r := &AppJobReconciler{Client: c, Scheme: scheme, Apps: &AppReconciler{Client: c, Scheme: scheme}, Now: func() time.Time { return now }}
			result, err := r.observe(context.Background(), appJob)
			if err != nil {
				t.Fatalf("observe: %v", err)
			}
			jobErr := c.Get(context.Background(), client.ObjectKeyFromObject(kj), &batchv1.Job{})
			if tc.want == "" {
				if appJob.Status.Phase != appv1alpha1.AppJobPending || appJob.Status.Reason+appJob.Status.Message != "" || jobErr != nil || result.RequeueAfter != appJobResync {
					t.Fatalf("status = %+v, Job read %v, requeue %v; want the job left waiting", appJob.Status, jobErr, result.RequeueAfter)
				}
				return
			}
			if appJob.Status.Phase != appv1alpha1.AppJobFailed || appJob.Status.Reason != appv1alpha1.AppJobReasonConfigUnavailable ||
				!strings.Contains(appJob.Status.Message, "environment variable "+tc.want+" ") || strings.Contains(appJob.Status.Message, "-app") {
				t.Fatalf("status = %+v, want a failure naming %s and no Secret", appJob.Status, tc.want)
			}
			if appJob.Status.StartedAt != nil || !appJob.Status.FinishedAt.Time.Equal(now) || !apierrors.IsNotFound(jobErr) {
				t.Fatalf("startedAt %v, finishedAt %v, Job read %v; want never started, ended now, Job deleted", appJob.Status.StartedAt, appJob.Status.FinishedAt, jobErr)
			}
		})
	}
}

// A job whose container cannot be created ends 30 minutes after its pod was
// scheduled, as a job whose variable cannot be resolved does, instead of
// holding pending to its 30-day deadline. Within the limit, and while the pod
// is not known to be scheduled, it goes on waiting.
func TestAppJobContainerCreateFailure(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{appv1alpha1.AddToScheme, corev1.AddToScheme, batchv1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	scheduled := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name        string
		reason      string
		after       time.Duration
		unscheduled bool
		wantFailed  bool
	}{
		{name: "at 29 minutes", reason: createContainerError, after: 29 * time.Minute},
		{name: "at 30 minutes", reason: createContainerError, after: 30 * time.Minute, wantFailed: true},
		{name: "not known to be scheduled", reason: createContainerError, after: 24 * time.Hour, unscheduled: true},
		{name: "still pulling its image", reason: appv1alpha1.ReasonContainerCreating, after: 24 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appJob := &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"},
				Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobPending, JobName: "job-1"},
			}
			kj := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"}}
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1-pod", Labels: map[string]string{appv1alpha1.LabelJob: "job-1"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName}}},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
						Reason:  tc.reason,
						Message: `failed to create containerd container: no users found`,
					}},
				}}},
			}
			if !tc.unscheduled {
				pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(scheduled)}}
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(appJob).WithObjects(appJob, kj, pod).Build()
			now := scheduled.Add(tc.after)
			r := &AppJobReconciler{Client: c, Scheme: scheme, Apps: &AppReconciler{Client: c, Scheme: scheme}, Now: func() time.Time { return now }}
			result, err := r.observe(context.Background(), appJob)
			if err != nil {
				t.Fatalf("observe: %v", err)
			}
			jobErr := c.Get(context.Background(), client.ObjectKeyFromObject(kj), &batchv1.Job{})
			if !tc.wantFailed {
				if appJob.Status.Phase != appv1alpha1.AppJobPending || appJob.Status.Reason+appJob.Status.Message != "" || jobErr != nil || result.RequeueAfter != appJobResync {
					t.Fatalf("status = %+v, Job read %v, requeue %v; want the job left waiting", appJob.Status, jobErr, result.RequeueAfter)
				}
				return
			}
			if appJob.Status.Phase != appv1alpha1.AppJobFailed || appJob.Status.Reason != appv1alpha1.AppJobReasonContainerCreateFailed ||
				!strings.Contains(appJob.Status.Message, "could not start") || strings.Contains(appJob.Status.Message, "containerd") {
				t.Fatalf("status = %+v, want a create failure in the job's terms, with no kubelet text", appJob.Status)
			}
			if appJob.Status.StartedAt != nil || !appJob.Status.FinishedAt.Time.Equal(now) || !apierrors.IsNotFound(jobErr) {
				t.Fatalf("startedAt %v, finishedAt %v, Job read %v; want never started, ended now, Job deleted", appJob.Status.StartedAt, appJob.Status.FinishedAt, jobErr)
			}
		})
	}
}

// The start of a pull counts as running until an event says it failed. Another
// pod's or another container's events say nothing about this one.
func TestPullNewest(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 30, 0, 0, time.UTC)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "job-1-pod", UID: "uid-1"}}
	event := func(reason string, ago time.Duration) corev1.Event {
		return corev1.Event{
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: pod.Name, UID: pod.UID, FieldPath: "spec.containers{" + appContainerName + "}"},
			Reason:         reason, LastTimestamp: metav1.NewTime(now.Add(-ago)),
		}
	}
	otherPod, sidecar := event("Failed", 0), event("Failed", 0)
	otherPod.InvolvedObject.UID, sidecar.InvolvedObject.FieldPath = "uid-0", "spec.containers{sidecar}"
	for _, tc := range []struct {
		name   string
		events []corev1.Event
		want   bool
	}{
		{"no events", nil, false},
		{"a retry since the failure", []corev1.Event{event("Pulling", time.Minute), event("Failed", 70*time.Second)}, true},
		{"a retry since the back-off", []corev1.Event{event("BackOff", 70*time.Second), event("Pulling", time.Minute)}, true},
		{"the attempt failed", []corev1.Event{event("Pulling", time.Minute), event("Failed", 30*time.Second)}, false},
		{"the attempt failed within its second", []corev1.Event{event("Failed", time.Minute), event("Pulling", time.Minute)}, false},
		{"back-off since the attempt", []corev1.Event{event("Pulling", time.Minute), event("BackOff", 30*time.Second)}, false},
		{"only other containers failed since", []corev1.Event{event("Pulling", time.Minute), otherPod, sidecar}, true},
	} {
		if got := pullNewest(tc.events, pod); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAppJobObservePersistsFailureMetadata pins w38/m1052: AppJobReconciler
// persists observed memoryLimit on OOMKilled and evictionReason on Evicted onto
// AppJob.Status when the backing Kubernetes Job fails.
func TestAppJobObservePersistsFailureMetadata(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	started := metav1.NewTime(now.Add(-time.Minute))
	finished := metav1.NewTime(now.Add(-time.Second))

	for _, tc := range []struct {
		name       string
		pod        corev1.Pod
		wantReason string
		wantExit   *int32
		wantMemory string
		wantEvict  string
	}{
		{
			name: "OOMKilled records memoryLimit and exitCode",
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1-pod", Labels: map[string]string{appv1alpha1.LabelJob: "job-1"}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{
					Name:      appContainerName,
					Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("2Gi")}},
				}}},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					Name:  appContainerName,
					State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled", StartedAt: started, FinishedAt: finished}},
				}}},
			},
			wantReason: appv1alpha1.CronRunReasonOOMKilled,
			wantExit:   new(int32(137)),
			wantMemory: "2Gi",
		},
		{
			name: "Evicted records evictionReason",
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1-pod", Labels: map[string]string{appv1alpha1.LabelJob: "job-1"}},
				Status: corev1.PodStatus{
					Phase:   corev1.PodFailed,
					Reason:  podReasonEvicted,
					Message: "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.",
				},
			},
			wantReason: appv1alpha1.CronRunReasonEvicted,
			wantEvict:  "Pod ephemeral local storage usage exceeds the total limit of containers 1Gi.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appJob := &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"},
				Spec:       appv1alpha1.AppJobSpec{AppName: "web", Command: "rake db:seed", Tier: "starter", Release: appv1alpha1.AppJobRelease{Generation: 1}},
				Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobRunning, JobName: "job-1"},
			}
			kj := &batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "job-1"},
				Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{
					Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded, LastTransitionTime: finished,
				}}},
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(appJob).WithObjects(appJob, kj, &tc.pod).Build()
			r := &AppJobReconciler{Client: c, Scheme: scheme, Apps: &AppReconciler{Client: c, Scheme: scheme}, Now: func() time.Time { return now }}
			if _, err := r.observe(context.Background(), appJob); err != nil {
				t.Fatalf("observe: %v", err)
			}
			var got appv1alpha1.AppJob
			if err := c.Get(context.Background(), types.NamespacedName{Namespace: "ns", Name: "job-1"}, &got); err != nil {
				t.Fatalf("get: %v", err)
			}
			if got.Status.Phase != appv1alpha1.AppJobFailed || got.Status.Reason != tc.wantReason ||
				got.Status.MemoryLimit != tc.wantMemory || got.Status.EvictionReason != tc.wantEvict {
				t.Fatalf("status = %+v", got.Status)
			}
			if (got.Status.ExitCode == nil) != (tc.wantExit == nil) || (tc.wantExit != nil && *got.Status.ExitCode != *tc.wantExit) {
				t.Fatalf("exitCode = %v, want %v", got.Status.ExitCode, tc.wantExit)
			}
		})
	}
}

// TestAppJobLaunch pins that a job's command runs the way its service's start
// command runs: as a native image's bash arguments, as a Docker Command, or
// through /bin/sh -c in place of a buildpack image's program.
func TestAppJobLaunch(t *testing.T) {
	docker := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Image: "nginx:1"}}
	if cmd, args := appJobLaunch(docker, "nginx:1", launchUnknown, "echo hi"); !slices.Equal(cmd, []string{"echo", "hi"}) || args != nil {
		t.Fatalf("docker image launch = %q %q", cmd, args)
	}
	if cmd, args := appJobLaunch(docker, "nginx:1", launchUnknown, "echo hi && exit 1"); !slices.Equal(cmd, []string{"/bin/sh", "-c", "echo hi && exit 1"}) || args != nil {
		t.Fatalf("shell syntax launch = %q %q", cmd, args)
	}
	if cmd, args := appJobLaunch(docker, "registry.test/web@sha256:1", launchNativeArgs, "rake db:seed"); cmd != nil || !slices.Equal(args, nativeStartArgs("rake db:seed")) {
		t.Fatalf("native launch = %q %q", cmd, args)
	}
	if cmd, args := appJobLaunch(docker, "registry.test/web@sha256:1", launchImage, "rake db:seed"); !slices.Equal(cmd, []string{"/bin/sh", "-c", "rake db:seed"}) || args != nil {
		t.Fatalf("image CMD launch = %q %q", cmd, args)
	}
}

// TestRenamePodSecretsKeepsPrecedence pins that pointing a job's pod at its
// configuration copies keeps the envFrom and secret-file order, which is
// their precedence (groups first, the service's own last).
func TestRenamePodSecretsKeepsPrecedence(t *testing.T) {
	spec := &corev1.PodSpec{
		Containers: []corev1.Container{{EnvFrom: []corev1.EnvFromSource{
			{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "evg-1-env"}}},
			{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "web-env"}}},
		}, Env: []corev1.EnvVar{{Name: "DATABASE_URL", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "dpg-1-app"}, Key: "uri"}}}}}},
		Volumes: []corev1.Volume{{Name: secretFilesVolumeName, VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
			{Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "evg-1-files"}}},
			{Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "web-files"}}},
		}}}}},
	}
	names := podSecretNames(spec)
	if !slices.Equal(names, []string{"evg-1-env", "web-env", "evg-1-files", "web-files"}) {
		t.Fatalf("sources = %q (a datastore credential is read live, not copied)", names)
	}
	rename := map[string]string{}
	for _, n := range names {
		rename[n] = appJobConfigName("job-1", n)
	}
	renamePodSecrets(spec, rename)
	froms := spec.Containers[0].EnvFrom
	files := spec.Volumes[0].Projected.Sources
	if froms[0].SecretRef.Name != "job-1-evg-1-env" || froms[1].SecretRef.Name != "job-1-web-env" ||
		files[0].Secret.Name != "job-1-evg-1-files" || files[1].Secret.Name != "job-1-web-files" {
		t.Fatalf("renamed = %+v %+v", froms, files)
	}
	if spec.Containers[0].Env[0].ValueFrom.SecretKeyRef.Name != "dpg-1-app" {
		t.Fatal("a datastore credential must keep its live Secret")
	}
}

// TestShellPodNativeLaunch pins w38/001: native ephemeral and cron shell pods
// invoke the ssh-helper directly as native-init's args (never via bash -c),
// so native-init still links /etc/secrets into the service root while skipping
// its `<shell> -c` announce banner and extra bash wrapper. Non-native images
// keep Command = [SSHHelperPath, "idle"].
func TestShellPodNativeLaunch(t *testing.T) {
	wantIdle := []string{appv1alpha1.SSHHelperPath, "idle"}
	cases := []struct {
		name       string
		app        *appv1alpha1.App
		image      string
		launch     launchMode
		wantNative bool
	}{
		{
			name: "native web service with unknown recorded launch",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "ns"},
				Spec: appv1alpha1.AppSpec{
					Repo: "https://github.com/acme/web", Runtime: "node", Builder: build.BuilderNative,
					StartCommand: "node server.js", Tier: "starter", FilesFromSecrets: []string{"web-files"},
				},
			},
			image:      "zot.test:5000/web@sha256:1",
			launch:     launchUnknown,
			wantNative: true,
		},
		{
			name: "native web service with recorded native-args launch",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "ns"},
				Spec: appv1alpha1.AppSpec{
					Repo: "https://github.com/acme/web", Runtime: "node", Builder: build.BuilderNative,
					StartCommand: "node server.js", Tier: "starter",
				},
			},
			image:      "zot.test:5000/web@sha256:1",
			launch:     launchNativeArgs,
			wantNative: true,
		},
		{
			name: "native cron job with recorded native-args launch",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "cron", Namespace: "ns"},
				Spec: appv1alpha1.AppSpec{
					Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *",
					Repo: "https://github.com/acme/cron", Runtime: "python", Builder: build.BuilderNative,
					StartCommand: "python job.py", Command: "python job.py", Tier: "starter",
					FilesFromSecrets: []string{"cron-files"},
				},
			},
			image:      "zot.test:5000/cron@sha256:2",
			launch:     launchNativeArgs,
			wantNative: true,
		},
		{
			name: "native cron job with unknown recorded launch",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "cron", Namespace: "ns"},
				Spec: appv1alpha1.AppSpec{
					Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *",
					Repo: "https://github.com/acme/cron", Runtime: "python", Builder: build.BuilderNative,
					StartCommand: "python job.py", Command: "python job.py", Tier: "starter",
				},
			},
			image:      "zot.test:5000/cron@sha256:2",
			launch:     launchUnknown,
			wantNative: true,
		},
		{
			name: "docker image service",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "img", Namespace: "ns"},
				Spec:       appv1alpha1.AppSpec{Image: "nginx:1", Tier: "starter"},
			},
			image:      "nginx:1",
			launch:     launchUnknown,
			wantNative: false,
		},
		{
			name: "dockerfile service with shell launch",
			app: &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "docker", Namespace: "ns"},
				Spec:       appv1alpha1.AppSpec{Repo: "https://github.com/acme/d", Runtime: "docker", Tier: "starter"},
			},
			image:      "zot.test:5000/docker@sha256:3",
			launch:     launchShell,
			wantNative: false,
		},
	}

	r := &AppReconciler{BackupHelperImage: "ghcr.io/bex-co/bex-operator@sha256:" + strings.Repeat("2", 64)}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpl := r.cronPodSpec(tc.app, tc.image, 10000, nil, tc.launch, "")
			if err := r.shellPod(&tmpl, tc.app, tc.image, tc.launch); err != nil {
				t.Fatalf("shellPod: %v", err)
			}
			c := tmpl.Spec.Containers[0]
			if tc.wantNative {
				if len(c.Command) != 0 {
					t.Fatalf("native shell Command = %q, want empty so native-init stays ENTRYPOINT", c.Command)
				}
				if !slices.Equal(c.Args, wantIdle) {
					t.Fatalf("native shell Args = %q, want %q (no bash -c wrapper or announce trigger)", c.Args, wantIdle)
				}
			} else {
				if !slices.Equal(c.Command, wantIdle) || len(c.Args) != 0 {
					t.Fatalf("non-native shell Command = %q Args = %q, want Command=%q Args=[]", c.Command, c.Args, wantIdle)
				}
			}
			if len(tc.app.Spec.FilesFromSecrets) > 0 {
				hasSecretsMount := slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool {
					return m.MountPath == secretFilesMountPath
				})
				if !hasSecretsMount {
					t.Fatalf("shell pod lost %s volume mount: %+v", secretFilesMountPath, c.VolumeMounts)
				}
			}
		})
	}
}
