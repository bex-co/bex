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
	"slices"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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
	failedJob := func(reason string) *batchv1.Job {
		return &batchv1.Job{Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: reason, LastTransitionTime: finished,
		}}}}
	}
	running := corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: started}}
	exited := func(code int32, reason string) corev1.ContainerState {
		return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Reason: reason, StartedAt: started, FinishedAt: finished}}
	}
	cases := []struct {
		name       string
		job        *batchv1.Job
		pods       []corev1.Pod
		phase      appv1alpha1.AppJobPhase
		reason     string
		exit       *int32
		started    bool
		finished   bool
		pullFailed bool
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
			pods: []corev1.Pod{pod(exited(0, "Completed"))}, phase: appv1alpha1.AppJobSucceeded, exit: new(int32(0)), started: true, finished: true,
		},
		{name: "a non-zero exit failed", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{pod(exited(1, "Error"))}, phase: appv1alpha1.AppJobFailed, reason: "NonZeroExit", exit: new(int32(1)), started: true, finished: true},
		{name: "an out-of-memory kill failed", job: failedJob(batchv1.JobReasonBackoffLimitExceeded), pods: []corev1.Pod{pod(exited(137, "OOMKilled"))}, phase: appv1alpha1.AppJobFailed, reason: "OOMKilled", exit: new(int32(137)), started: true, finished: true},
		{name: "30 days failed with the deadline", job: failedJob(batchv1.JobReasonDeadlineExceeded), phase: appv1alpha1.AppJobFailed, reason: "DeadlineExceeded", finished: true},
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
			if seen.phase != c.phase || seen.reason != c.reason || seen.permanentPullFailure != c.pullFailed {
				t.Fatalf("observed %+v", seen)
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
