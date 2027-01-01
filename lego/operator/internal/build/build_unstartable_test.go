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

package build

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A build pod placed on a node whose container never starts — its image
// permanently refused, its reference invalid, or its container still not
// creatable past the grace — fails the build with that cause instead of
// reading Building until the Job's 120-minute deadline reaps it as a
// generic timeout, as cron runs (#731), one-off jobs (#702), services
// (#744) and pre-deploy steps (#746) already do for theirs.
func unstartableJob(t *testing.T, o Options) (*batchv1.Job, *corev1.Pod) {
	t.Helper()
	job := verdictJob(o)
	job.UID = "build-job"
	pod := verdictPod(job)
	pod.UID = "pod-1"
	pod.OwnerReferences = []metav1.OwnerReference{*metav1.NewControllerRef(job, batchv1.SchemeGroupVersion.WithKind("Job"))}
	return job, pod
}

// boundPod places pod on its node at since and ages its creation to createdAgo.
func boundPod(pod *corev1.Pod, createdAgo, boundAgo time.Duration) *corev1.Pod {
	now := time.Now().UTC()
	pod.CreationTimestamp = metav1.NewTime(now.Add(-createdAgo))
	if boundAgo > 0 {
		pod.Status.Conditions = []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionTrue,
			LastTransitionTime: metav1.NewTime(now.Add(-boundAgo)),
		}}
	}
	return pod
}

func waitingOn(pod *corev1.Pod, job *batchv1.Job, name, reason, message string) *corev1.Pod {
	cs := corev1.ContainerStatus{
		Name: name,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
			Reason: reason, Message: message,
		}},
	}
	if slices.ContainsFunc(job.Spec.Template.Spec.InitContainers, func(c corev1.Container) bool { return c.Name == name }) {
		pod.Status.InitContainerStatuses = append(pod.Status.InitContainerStatuses, cs)
	} else {
		pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses, cs)
	}
	return pod
}

func observeUnstartable(t *testing.T, o Options, cl client.Client) Observation {
	t.Helper()
	o.Client = cl
	obs, err := EnsureBuild(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return obs
}

// TestEveryBuildStepContainerFailsWhenItCannotBeCreated is the class guard
// for the container-create chain (#702, #731, #744, #746): it enumerates
// every container every build Job variant creates — init and main, signed
// or not — and fails the build on any one of them left Waiting on
// CreateContainerError past the grace, so a step nobody handled cannot be
// added silently.
func TestEveryBuildStepContainerFailsWhenItCannotBeCreated(t *testing.T) {
	native := cacheOpts()
	native.Builder, native.Runtime, native.BuildCommand, native.StartCommand = BuilderNative, "python", "pip install -r requirements.txt", "gunicorn app:app"
	signed := cacheOpts()
	signed.SignKeySecret = "signing"
	variants := map[string]Options{"dockerfile": cacheOpts(), "native": native, "signed": signed}

	checked := 0
	for vname, o := range variants {
		spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
		names := []string{}
		for _, c := range append(append([]corev1.Container{}, spec.InitContainers...), spec.Containers...) {
			names = append(names, c.Name)
		}
		if len(names) == 0 {
			t.Fatalf("%s: BuildJob creates no containers to guard", vname)
		}
		for _, name := range names {
			checked++
			job, pod := unstartableJob(t, o)
			pod = boundPod(pod, 12*time.Minute, 11*time.Minute)
			pod = waitingOn(pod, job, name, appv1alpha1.ReasonCreateContainerError, "connection refused on the node's runtime socket")
			obs := observeUnstartable(t, o, fakeClient(job, pod))
			if obs.Phase != PhaseFailed || obs.Fault != FaultInfra {
				t.Errorf("%s step %q CreateContainerError past grace: %+v, want failed/infra", vname, name, obs)
				continue
			}
			if !strings.Contains(obs.Message, "could not be created") {
				t.Errorf("%s step %q: message %q does not name the cause", vname, name, obs.Message)
			}
			if strings.Contains(obs.Message, "runtime socket") {
				t.Errorf("%s step %q: message %q leaks the kubelet's text", vname, name, obs.Message)
			}
		}
	}
	if checked == 0 {
		t.Fatal("guard checked no containers")
	}
}

func TestBuildContainerCreateGraceAndScheduling(t *testing.T) {
	o := cacheOpts()
	cases := []struct {
		name       string
		createdAgo time.Duration
		boundAgo   time.Duration // 0 = never scheduled
	}{
		{"within the grace", 6 * time.Minute, 5 * time.Minute},
		{"never scheduled", 30 * time.Minute, 0},
	}
	for _, tc := range cases {
		job, pod := unstartableJob(t, o)
		pod = boundPod(pod, tc.createdAgo, tc.boundAgo)
		pod = waitingOn(pod, job, "buildkit", appv1alpha1.ReasonCreateContainerError, "still refused")
		if obs := observeUnstartable(t, o, fakeClient(job, pod)); obs.Phase == PhaseFailed {
			t.Errorf("%s: %+v, want the build undecided", tc.name, obs)
		}
	}
}

func TestBuildFailsOnPermanentPullRefusal(t *testing.T) {
	o := cacheOpts()
	cases := []struct {
		name        string
		reason      string
		message     string
		createdAgo  time.Duration
		wantFailed  bool
		wantCauseIn string
	}{
		{"manifest unknown past grace", "ErrImagePull", `Failed to pull image "x": manifest unknown`, 2 * time.Minute, true, "could not be pulled"},
		{"denied past grace", appv1alpha1.ReasonImagePullBackOff, "403 Forbidden", 2 * time.Minute, true, "could not be pulled"},
		{"invalid reference at once", appv1alpha1.ReasonInvalidImageName, "parse error", 5 * time.Second, true, "image reference is invalid"},
		{"permanent refusal within grace", "ErrImagePull", "manifest unknown", 30 * time.Second, false, ""},
		{"transient refusal ages out", "ErrImagePull", "429 Too Many Requests", 30 * time.Minute, false, ""},
		{"bare backoff ages out", appv1alpha1.ReasonImagePullBackOff, "", 30 * time.Minute, false, ""},
		{"still creating", "ContainerCreating", "", 30 * time.Minute, false, ""},
	}
	for _, tc := range cases {
		job, pod := unstartableJob(t, o)
		pod = boundPod(pod, tc.createdAgo, tc.createdAgo)
		pod = waitingOn(pod, job, clonePhase, tc.reason, tc.message)
		obs := observeUnstartable(t, o, fakeClient(job, pod))
		if tc.wantFailed {
			if obs.Phase != PhaseFailed || obs.Fault != FaultInfra || !strings.Contains(obs.Message, tc.wantCauseIn) {
				t.Errorf("%s: %+v, want failed/infra naming %q", tc.name, obs, tc.wantCauseIn)
			}
		} else if obs.Phase == PhaseFailed {
			t.Errorf("%s: %+v, want the build undecided", tc.name, obs)
		}
	}
}

func TestUnstartableBuildVerdictSurvivesPodCleanup(t *testing.T) {
	ctx := context.Background()
	o := cacheOpts()
	job, pod := unstartableJob(t, o)
	pod = boundPod(pod, 12*time.Minute, 11*time.Minute)
	pod = waitingOn(pod, job, pushContainer, appv1alpha1.ReasonCreateContainerError, "refused")
	cl := fakeClient(job, pod)
	failed := observeUnstartable(t, o, cl)
	if failed.Phase != PhaseFailed {
		t.Fatalf("past grace: %+v, want failed", failed)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
		t.Fatal(err)
	}
	if job.Spec.Parallelism == nil || *job.Spec.Parallelism != 0 || job.Spec.ActiveDeadlineSeconds == nil || *job.Spec.ActiveDeadlineSeconds != 1 {
		t.Fatalf("failed build can still replace pods: %+v", job.Spec)
	}
	if err := cl.Delete(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if again := observeUnstartable(t, o, cl); again.Phase != PhaseFailed || again.Message != failed.Message || !again.FinishedAt.Equal(failed.FinishedAt) {
		t.Fatalf("a later reconcile lost the terminal verdict: %+v, want %+v", again, failed)
	}
}

func TestPushedImageWinsOverUnstartableSibling(t *testing.T) {
	o := cacheOpts()
	job, pod := unstartableJob(t, o)
	pod = boundPod(pod, 12*time.Minute, 11*time.Minute)
	pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses,
		corev1.ContainerStatus{Name: pushContainer, State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, FinishedAt: metav1.NewTime(time.Now().Add(-time.Minute))},
		}})
	pod = waitingOn(pod, job, cacheSavePhase, appv1alpha1.ReasonCreateContainerError, "refused")
	if obs := observeUnstartable(t, o, fakeClient(job, pod)); obs.Phase != PhaseSucceeded {
		t.Fatalf("%+v, want succeeded once the image is pushed", obs)
	}
}
