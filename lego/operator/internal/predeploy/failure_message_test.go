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

package predeploy

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m149: a failed pre-deploy command is explained by its exit code, OOM kill,
// or deadline. At filing time an immediate `exit 3` closed its deploy with
// "BackoffLimitExceeded: Job has reached the specified backoff limit".

const jobUID = types.UID("0b7d2c1e-job-gen-3")

func failedJob(reason string) *batchv1.Job {
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "predeploy-web-gen-3", Namespace: "tea-ws", UID: jobUID},
		Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: reason,
			Message: "Job has reached the specified backoff limit",
		}}},
	}
}

func jobPod(uid types.UID, namespace string, state corev1.ContainerState) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "predeploy-web-gen-3-" + string(uid)[:4], Namespace: namespace,
			Labels: map[string]string{batchv1.ControllerUidLabel: string(uid)},
		},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: containerName, State: state}}},
	}
}

func terminated(code int32, reason string) corev1.ContainerState {
	return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason}}
}

func TestFailureMessageNamesTheExitCode(t *testing.T) {
	job := failedJob("BackoffLimitExceeded")
	cl := fakeClient(job, jobPod(jobUID, job.Namespace, terminated(3, "Error")))

	got := FailureMessage(context.Background(), cl, job, nil)
	if want := "The pre-deploy command exited with code 3; check the pre-deploy logs"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
	if strings.Contains(got, "BackoffLimitExceeded") {
		t.Fatalf("message %q leaks the Job controller's condition", got)
	}
}

func TestFailureMessageOutOfMemory(t *testing.T) {
	job := failedJob("BackoffLimitExceeded")
	cl := fakeClient(job, jobPod(jobUID, job.Namespace, terminated(137, "OOMKilled")))

	if got, want := FailureMessage(context.Background(), cl, job, nil),
		"The pre-deploy command ran out of memory (exit code 137); check the pre-deploy logs"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

// A real timeout keeps the timeout wording, with its window named.
func TestFailureMessageDeadlineNamesTheWindow(t *testing.T) {
	job := failedJob(batchv1.JobReasonDeadlineExceeded)
	cl := fakeClient(job, jobPod(jobUID, job.Namespace, terminated(137, "Error")))

	if got, want := FailureMessage(context.Background(), cl, job, nil),
		"The pre-deploy command did not finish within its 30-minute window; check the pre-deploy logs"; got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

// With the pod gone (TTL-reaped), never started, or belonging to another Job —
// including an earlier Job of the same name — there is no exit code to report;
// the message still never falls back to Kubernetes text.
func TestFailureMessageWithoutATerminatedPod(t *testing.T) {
	job := failedJob("BackoffLimitExceeded")
	waiting := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}}
	for name, cl := range map[string]client.Client{
		"no pod":                       fakeClient(job),
		"waiting":                      fakeClient(job, jobPod(jobUID, job.Namespace, waiting)),
		"other namespace":              fakeClient(job, jobPod(jobUID, "bex-build", terminated(3, "Error"))),
		"same-named Job's earlier pod": fakeClient(job, jobPod("9f1e-earlier-run", job.Namespace, terminated(3, "Error"))),
	} {
		if got, want := FailureMessage(context.Background(), cl, job, nil), "The pre-deploy command failed; check the pre-deploy logs"; got != want {
			t.Errorf("%s: message = %q, want %q", name, got, want)
		}
	}
}

// pullWaiting is the kubelet's wait on an image that does not exist.
func pullWaiting(reason string) corev1.ContainerState {
	return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason,
		Message: `rpc error: code = NotFound desc = failed to pull and unpack image "docker.io/x/y:nope": not found`}}
}

// w8/m44: a pre-deploy Job whose image cannot be pulled failed only when its
// 30-minute deadline ran out, as "did not finish … check the pre-deploy logs"
// for a command that never started. A failed Job whose pod is stuck on the
// pull names the pull instead, whatever the Job's own reason.
func TestFailureMessageNamesAFailingImagePull(t *testing.T) {
	for _, reason := range []string{"ImagePullBackOff", "ErrImagePull"} {
		job := failedJob(batchv1.JobReasonDeadlineExceeded)
		got := FailureMessage(context.Background(), fakeClient(job, jobPod(jobUID, job.Namespace, pullWaiting(reason))), job, nil)
		if !strings.HasPrefix(got, appv1alpha1.TerminalStallText(UnnamedPullFailure(""))) || !strings.Contains(got, "never ran") ||
			strings.Contains(got, "check the pre-deploy logs") || strings.Contains(got, "did not finish") {
			t.Errorf("%s: message = %q", reason, got)
		}
	}
}

// PullFailure fails a pending Job fast once its pod has waited on a failing
// pull past the grace window, and never a pod that is pulling slowly, one
// still inside the window, or another Job's pod.
func TestPullFailureAfterGrace(t *testing.T) {
	job := failedJob("")
	job.Status.Conditions = nil
	now := time.Date(2026, 9, 26, 7, 8, 0, 0, time.UTC)
	pod := func(state corev1.ContainerState, age time.Duration, uid types.UID) *corev1.Pod {
		p := jobPod(uid, job.Namespace, state)
		p.CreationTimestamp = metav1.NewTime(now.Add(-age))
		return p
	}
	for name, tc := range map[string]struct {
		pod  *corev1.Pod
		fail bool
	}{
		"backoff past grace":        {pod(pullWaiting("ImagePullBackOff"), 2*time.Minute, jobUID), true},
		"err pull past grace":       {pod(pullWaiting("ErrImagePull"), 91*time.Second, jobUID), true},
		"backoff inside grace":      {pod(pullWaiting("ImagePullBackOff"), 30*time.Second, jobUID), false},
		"slow pull, still creating": {pod(corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}}, 5*time.Minute, jobUID), false},
		"running":                   {pod(corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}, 5*time.Minute, jobUID), false},
		"transient registry error":  {pod(corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: "503 Service Unavailable"}}, 5*time.Minute, jobUID), false},
		"another Job's pod":         {pod(pullWaiting("ImagePullBackOff"), 5*time.Minute, "9f1e-earlier-run"), false},
	} {
		got := PullFailure(context.Background(), fakeClient(job, tc.pod), job, now, nil)
		if (got != "") != tc.fail {
			t.Errorf("%s: PullFailure = %q, want fail=%v", name, got, tc.fail)
		}
		if tc.fail && !strings.HasPrefix(got, "image pull failed: ") {
			t.Errorf("%s: message = %q", name, got)
		}
	}
}

func TestPermanentPullFailureClassification(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		message   string
		permanent bool
	}{
		{"failed to resolve reference: 404 Not Found", true},
		{"MANIFEST_UNKNOWN: manifest unknown", true},
		{"unauthorized: authentication required", true},
		// Docker Hub's answer for a repository that does not exist, as captured
		// on production (w8/131).
		{"Back-off pulling image \"docker.io/library/qa532-no-such-image-zzz:latest\": ErrImagePull: failed to pull and unpack image \"docker.io/library/qa532-no-such-image-zzz:latest\": failed to resolve reference \"docker.io/library/qa532-no-such-image-zzz:latest\": pull access denied, repository does not exist or may require authorization: server message: insufficient_scope: authorization failed", true},
		// GHCR's answer for a missing/private repository, captured live
		// (w4/392): the same 403 with or without a credential.
		{`Back-off pulling image "ghcr.io/bex-co/qa-v6n2-missing:1": ErrImagePull: failed to authorize: failed to fetch oauth token: unexpected status from GET request to https://ghcr.io/token?scope=repository%3Abex-co%2Fqa-v6n2-missing%3Apull&service=ghcr.io: 403 Forbidden`, true},
		{"denied: requested access to the resource is denied", true},
		{"Back-off pulling image example.org/web:missing", false},
		{"429 Too Many Requests", false},
		{"toomanyrequests: Too Many Requests", false},
		{"503 Service Unavailable", false},
		{"dial tcp: i/o timeout", false},
	} {
		t.Run(tc.message, func(t *testing.T) {
			w := &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: tc.message}
			if got := PermanentPullFailure(w, now.Add(-90*time.Second), now); got != tc.permanent {
				t.Fatalf("permanent=%v, want %v", got, tc.permanent)
			}
			if PermanentPullFailure(w, time.Time{}, now) {
				t.Fatal("unknown pod age failed early")
			}
		})
	}
}

func TestInvalidImageNameFailsOnlyTheOwningPreDeployJob(t *testing.T) {
	job := failedJob(batchv1.JobReasonDeadlineExceeded)
	const message = `Failed to apply default image tag "docker.io/team/APP:latest": invalid reference format: repository name must be lowercase`
	waiting := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "InvalidImageName", Message: message}}
	now := time.Now()
	for _, tc := range []struct {
		name      string
		uid       types.UID
		namespace string
		container string
		created   time.Time
		fail      bool
	}{
		{"new pod", jobUID, job.Namespace, containerName, now, true},
		{"no age needed", jobUID, job.Namespace, containerName, time.Time{}, true},
		{"earlier Job", "9f1e-earlier-run", job.Namespace, containerName, now, false},
		{"other namespace", jobUID, "other-workspace", containerName, now, false},
		{"other container", jobUID, job.Namespace, "sidecar", now, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := jobPod(tc.uid, tc.namespace, waiting)
			pod.CreationTimestamp = metav1.NewTime(tc.created)
			pod.Status.ContainerStatuses[0].Name = tc.container
			cl := fakeClient(job, pod)
			got := PullFailure(context.Background(), cl, job, now, nil)
			if !tc.fail {
				if got != "" {
					t.Fatalf("unrelated pod failed the Job: %q", got)
				}
				return
			}
			want := "image reference is invalid: " + message + "; the pre-deploy command never ran"
			if got != want {
				t.Fatalf("pending Job message = %q, want %q", got, want)
			}
			if got := FailureMessage(context.Background(), cl, job, nil); got != want {
				t.Fatalf("failed Job message = %q, want %q", got, want)
			}
		})
	}
}

// w8/172, w32/091: a program the runtime could not launch names itself instead
// of pointing at logs that cannot exist, and every StartError wording reads
// back through IsPreDeployCouldNotLaunch so the deploy log closes it with
// Render's `==> Exited with status 128`.
func TestFailureMessageNamesTheProgramThatNeverStarted(t *testing.T) {
	job := failedJob("BackoffLimitExceeded")
	for name, tc := range map[string]struct {
		runtimeMsg string
		wantSub    string
	}{
		"missing program":    {`failed to create containerd task: exec: "/bin/sh": stat /bin/sh: no such file or directory`, `"/bin/sh" does not exist in this image`},
		"not on PATH":        {`failed to create containerd task: exec: "release": executable file not found in $PATH`, `"release" does not exist in this image`},
		"permission denied":  {`failed to create containerd task: exec: "./migrate": permission denied`, `"./migrate" is not executable in this image`},
		"other exec failure": {`failed to create containerd task: exec: "./migrate": exec format error`, `could not execute "./migrate"`},
		"unrecognized error": {`failed to create containerd task: unknown`, `could not launch its program`},
	} {
		state := corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: 128, Reason: "StartError", Message: tc.runtimeMsg,
		}}
		got := FailureMessage(context.Background(), fakeClient(job, jobPod(jobUID, job.Namespace, state)), job, nil)
		if !strings.Contains(got, tc.wantSub) || strings.Contains(got, "check the pre-deploy logs") {
			t.Errorf("%s: message = %q, want %q", name, got, tc.wantSub)
		}
		if !appv1alpha1.IsPreDeployCouldNotLaunch(got) || appv1alpha1.IsPreDeployWindowExceeded(got) {
			t.Errorf("%s: message %q classified launch=%v window=%v, want true/false",
				name, got, appv1alpha1.IsPreDeployCouldNotLaunch(got), appv1alpha1.IsPreDeployWindowExceeded(got))
		}
	}
	// A 30-minute deadline classifies as window exceeded only, never launch.
	deadline := FailureMessage(context.Background(), fakeClient(failedJob(batchv1.JobReasonDeadlineExceeded)), failedJob(batchv1.JobReasonDeadlineExceeded), nil)
	if !appv1alpha1.IsPreDeployWindowExceeded(deadline) || appv1alpha1.IsPreDeployCouldNotLaunch(deadline) {
		t.Errorf("deadline %q classified window=%v launch=%v, want true/false",
			deadline, appv1alpha1.IsPreDeployWindowExceeded(deadline), appv1alpha1.IsPreDeployCouldNotLaunch(deadline))
	}
}

// w4/591: each verdict FailureMessage words itself parses back to its
// template and values, so the dashboard can word it in its own language,
// while every API keeps the English it has always returned.
func TestFailureMessageParsesAsItsTemplate(t *testing.T) {
	startError := func(runtimeMsg string) *corev1.ContainerState {
		return &corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: 128, Reason: "StartError", Message: "failed to create containerd task: " + runtimeMsg,
		}}
	}
	for name, tc := range map[string]struct {
		job    *batchv1.Job
		state  *corev1.ContainerState
		want   string
		code   string
		params []appv1alpha1.DeployReasonParam
	}{
		"window": {
			job:  failedJob(batchv1.JobReasonDeadlineExceeded),
			want: "The pre-deploy command did not finish within its 30-minute window; check the pre-deploy logs",
			code: appv1alpha1.DeployReasonPreDeployWindowExceeded, params: []appv1alpha1.DeployReasonParam{{Name: "minutes", Value: "30"}},
		},
		"out of memory": {
			job: failedJob("BackoffLimitExceeded"), state: new(terminated(137, "OOMKilled")),
			want: "The pre-deploy command ran out of memory (exit code 137); check the pre-deploy logs",
			code: appv1alpha1.DeployReasonPreDeployOutOfMemory, params: []appv1alpha1.DeployReasonParam{{Name: "code", Value: "137"}},
		},
		"exit code": {
			job: failedJob("BackoffLimitExceeded"), state: new(terminated(3, "Error")),
			want: "The pre-deploy command exited with code 3; check the pre-deploy logs",
			code: appv1alpha1.DeployReasonPreDeployExited, params: []appv1alpha1.DeployReasonParam{{Name: "code", Value: "3"}},
		},
		"no exit code": {
			job:  failedJob("BackoffLimitExceeded"),
			want: "The pre-deploy command failed; check the pre-deploy logs",
			code: appv1alpha1.DeployReasonPreDeployFailed,
		},
		"unrecognized start error": {
			job: failedJob("BackoffLimitExceeded"), state: startError("unknown"),
			want: "The pre-deploy command could not start: the container runtime could not launch its program; the program never ran, so there are no pre-deploy logs",
			code: appv1alpha1.DeployReasonPreDeployCouldNotLaunch,
		},
		// w3-routine/299: a start error that names its program.
		"missing program": {
			job: failedJob("BackoffLimitExceeded"), state: startError(`exec: "release": executable file not found in $PATH`),
			want: `The pre-deploy command could not start: the program "release" does not exist in this image; the program never ran, so there are no pre-deploy logs`,
			code: appv1alpha1.DeployReasonPreDeployProgramMissing, params: []appv1alpha1.DeployReasonParam{{Name: "program", Value: "release"}},
		},
		"program not executable": {
			job: failedJob("BackoffLimitExceeded"), state: startError(`exec: "./migrate": permission denied`),
			want: `The pre-deploy command could not start: the program "./migrate" is not executable in this image; the program never ran, so there are no pre-deploy logs`,
			code: appv1alpha1.DeployReasonPreDeployProgramNotExecutable, params: []appv1alpha1.DeployReasonParam{{Name: "program", Value: "./migrate"}},
		},
		"program not executed": {
			job: failedJob("BackoffLimitExceeded"), state: startError(`exec: "./migrate": exec format error`),
			want: `The pre-deploy command could not start: the container runtime could not execute "./migrate"; the program never ran, so there are no pre-deploy logs`,
			code: appv1alpha1.DeployReasonPreDeployProgramNotExecuted, params: []appv1alpha1.DeployReasonParam{{Name: "program", Value: "./migrate"}},
		},
	} {
		objs := []client.Object{tc.job}
		if tc.state != nil {
			objs = append(objs, jobPod(jobUID, tc.job.Namespace, *tc.state))
		}
		got := FailureMessage(context.Background(), fakeClient(objs...), tc.job, nil)
		if got != tc.want {
			t.Errorf("%s: message = %q, want %q", name, got, tc.want)
		}
		code, params, ok := appv1alpha1.ParseDeployReason(got)
		if !ok || code != tc.code || !slices.Equal(params, tc.params) {
			t.Errorf("%s: %q parses as %s %v (ok=%v), want %s %v", name, got, code, params, ok, tc.code, tc.params)
		}
	}
}
