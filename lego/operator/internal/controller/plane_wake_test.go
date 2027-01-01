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
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
)

func planeLabels(component string) map[string]string {
	return map[string]string{labelApp: "web", execution.LabelComponent: component, execution.LabelAppNamespace: "tea-w1"}
}

func planeJob(component string, conditions ...batchv1.JobConditionType) *batchv1.Job {
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "j", Namespace: "bex-build", Labels: planeLabels(component)}}
	for _, c := range conditions {
		job.Status.Conditions = append(job.Status.Conditions, batchv1.JobCondition{Type: c, Status: corev1.ConditionTrue})
	}
	return job
}

// Only the end of a build, a publish or an image pass wakes the App: its status
// on the way there, another kind of Job, and a Job that had already ended do not.
func TestPlaneJobEndedPassesOnlyTheEndOfAJobTheAppWaitsOn(t *testing.T) {
	active := func(j *batchv1.Job) *batchv1.Job { j.Status.Active = 1; return j }
	for name, tc := range map[string]struct {
		old, cur *batchv1.Job
		want     bool
	}{
		"a build Job completing":        {planeJob("build"), planeJob("build", batchv1.JobSuccessCriteriaMet, batchv1.JobComplete), true},
		"a build Job failing":           {planeJob("build", batchv1.JobFailureTarget), planeJob("build", batchv1.JobFailureTarget, batchv1.JobFailed), true},
		"a publish Job completing":      {planeJob(publish.Component), planeJob(publish.Component, batchv1.JobComplete), true},
		"an image pass completing":      {planeJob(publish.ImagesComponent), planeJob(publish.ImagesComponent, batchv1.JobComplete), true},
		"an image pass failing":         {planeJob(publish.ImagesComponent), planeJob(publish.ImagesComponent, batchv1.JobFailed), true},
		"a build Job's pod starting":    {planeJob("build"), active(planeJob("build")), false},
		"success criteria met, not yet": {planeJob("build"), planeJob("build", batchv1.JobSuccessCriteriaMet), false},
		"an ended Job's later update":   {planeJob("build", batchv1.JobComplete), planeJob("build", batchv1.JobComplete), false},
		"a cache purge Job ending":      {planeJob("cache-purge"), planeJob("cache-purge", batchv1.JobComplete), false},
	} {
		if got := planeJobEnded.Update(event.UpdateEvent{ObjectOld: tc.old, ObjectNew: tc.cur}); got != tc.want {
			t.Errorf("%s: wakes = %t, want %t", name, got, tc.want)
		}
	}
	if planeJobEnded.Create(event.CreateEvent{Object: planeJob("build", batchv1.JobComplete)}) {
		t.Error("a Job listed already ended woke the App; the poll covers a restart")
	}
}

func pushingBuildPod(statuses ...corev1.ContainerStatus) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "bex-build", Labels: planeLabels("build")},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "buildkit"}, {Name: "push"}, {Name: "cache-save"}}},
		Status:     corev1.PodStatus{ContainerStatuses: statuses},
	}
}

func exited(name string, code int32) corev1.ContainerStatus {
	return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
		ExitCode: code, FinishedAt: metav1.Now(),
	}}}
}

// A build succeeds when its push exits 0, while cache-save may run on (the Job
// is Complete only after it), so that exit is what wakes the App.
func TestBuildPodPushedPassesOnlyThePushsSuccess(t *testing.T) {
	running := corev1.ContainerStatus{Name: "push", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	for name, tc := range map[string]struct {
		old, cur *corev1.Pod
		want     bool
	}{
		"the push exiting 0":        {pushingBuildPod(running), pushingBuildPod(exited("push", 0)), true},
		"the push starting":         {pushingBuildPod(), pushingBuildPod(running), false},
		"the build phase exiting 0": {pushingBuildPod(), pushingBuildPod(exited("buildkit", 0), running), false},
		"the push failing":          {pushingBuildPod(running), pushingBuildPod(exited("push", 1)), false},
		"cache-save after the push": {pushingBuildPod(exited("push", 0)), pushingBuildPod(exited("push", 0), exited("cache-save", 0)), false},
	} {
		if got := planePodDone.Update(event.UpdateEvent{ObjectOld: tc.old, ObjectNew: tc.cur}); got != tc.want {
			t.Errorf("%s: wakes = %t, want %t", name, got, tc.want)
		}
	}

	signing := func(statuses ...corev1.ContainerStatus) *corev1.Pod {
		p := pushingBuildPod(statuses...)
		p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: "sign"})
		return p
	}
	if planePodDone.Update(event.UpdateEvent{ObjectOld: signing(running), ObjectNew: signing(exited("push", 0))}) {
		t.Error("a signing build woke at its push; its image phase is the signature")
	}
	if !planePodDone.Update(event.UpdateEvent{ObjectOld: signing(exited("push", 0)), ObjectNew: signing(exited("push", 0), exited("sign", 0))}) {
		t.Error("a signing build did not wake at its signature")
	}

	// w41/021: an attempt that read its Managed OIDC tokens failing wakes the
	// App, so the copy it read goes before the Job's next attempt mounts it.
	reading := func(phase corev1.PodPhase, statuses ...corev1.ContainerStatus) *corev1.Pod {
		p := pushingBuildPod(statuses...)
		p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "managed-oidc", MountPath: "/managed-oidc"}}
		p.Status.Phase = phase
		return p
	}
	kitRunning := corev1.ContainerStatus{Name: "buildkit", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	if !planePodDone.Update(event.UpdateEvent{ObjectOld: reading(corev1.PodRunning, kitRunning), ObjectNew: reading(corev1.PodFailed, exited("buildkit", 1))}) {
		t.Error("an attempt that read its tokens failing did not wake the App")
	}
	if planePodDone.Update(event.UpdateEvent{ObjectOld: reading(corev1.PodPending), ObjectNew: reading(corev1.PodFailed)}) {
		t.Error("an attempt that failed before it read its tokens woke the App")
	}
	if planePodDone.Update(event.UpdateEvent{ObjectOld: reading(corev1.PodFailed, exited("buildkit", 1)), ObjectNew: reading(corev1.PodFailed, exited("buildkit", 1))}) {
		t.Error("a spent attempt's later update woke the App again")
	}

	other := pushingBuildPod(exited("push", 0))
	other.Labels[execution.LabelComponent] = "cache-purge"
	if planePodDone.Update(event.UpdateEvent{ObjectOld: pushingBuildPod(running), ObjectNew: other}) {
		t.Error("a pod that is neither a build's nor a publish's woke the App")
	}
}

// publishPod is a publish pod with bex's image: the site staged by an init
// container, then the variants step beside the upload (w37/045).
func publishPod(statuses ...corev1.ContainerStatus) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "bex-build", Labels: planeLabels(publish.Component)},
		Spec: corev1.PodSpec{
			InitContainers: []corev1.Container{{Name: "extract"}},
			Containers:     []corev1.Container{{Name: "variants"}, {Name: "upload"}},
		},
		Status: corev1.PodStatus{ContainerStatuses: statuses},
	}
}

// A publish succeeds when its last step exits 0, 2-3 s before the kubelet has
// torn its pod down and the Job reads Complete, so that exit is what wakes the
// App (w37/045). Its steps on the way there, and a failed upload, do not. The
// upload stores the variants once their step has ended, so it exits last; the
// two exits may reach the API in one status update.
func TestPlanePodDonePassesAPublishsLastStepExiting0(t *testing.T) {
	running := corev1.ContainerStatus{Name: "upload", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	encoding := corev1.ContainerStatus{Name: "variants", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}
	encoded := exited("variants", 0)
	for name, tc := range map[string]struct {
		old, cur *corev1.Pod
		want     bool
	}{
		"the upload exiting 0":                 {publishPod(running, encoded), publishPod(exited("upload", 0), encoded), true},
		"both steps' exits in one update":      {publishPod(running, encoding), publishPod(exited("upload", 0), encoded), true},
		"the upload starting":                  {publishPod(), publishPod(running, encoding), false},
		"the variants step exiting 0":          {publishPod(running, encoding), publishPod(running, encoded), false},
		"the upload exiting, the step running": {publishPod(running, encoding), publishPod(exited("upload", 0), encoding), false},
		"the variants step killed":             {publishPod(running, encoding), publishPod(exited("upload", 0), exited("variants", 137)), false},
		"the upload failing":                   {publishPod(running, encoded), publishPod(exited("upload", 1), encoded), false},
		"the pod's teardown after it":          {publishPod(exited("upload", 0), encoded), publishPod(exited("upload", 0), encoded), false},
		"a build pod's step named upload":      {pushingBuildPod(), pushingBuildPod(exited("upload", 0)), false},
	} {
		if got := planePodDone.Update(event.UpdateEvent{ObjectOld: tc.old, ObjectNew: tc.cur}); got != tc.want {
			t.Errorf("%s: wakes = %t, want %t", name, got, tc.want)
		}
	}
	// A retained copy restored in the store is one step, fetch.
	restore := func(statuses ...corev1.ContainerStatus) *corev1.Pod {
		p := publishPod(statuses...)
		p.Spec.InitContainers, p.Spec.Containers = nil, []corev1.Container{{Name: "fetch"}}
		return p
	}
	if !planePodDone.Update(event.UpdateEvent{ObjectOld: restore(), ObjectNew: restore(exited("fetch", 0))}) {
		t.Error("a restore's copy exiting 0 did not wake the App")
	}
}

// A Job or pod in the build namespace names its App's namespace in a label.
func TestPlaneObjectAppNamesTheAppsOwnNamespace(t *testing.T) {
	got := planeObjectApp(context.Background(), planeJob("build"))
	if len(got) != 1 || got[0].NamespacedName != (client.ObjectKey{Namespace: "tea-w1", Name: "web"}) {
		t.Fatalf("a build Job in the build namespace maps to %v, want tea-w1/web", got)
	}
	same := planeJob(publish.Component)
	same.Namespace = "tea-w1"
	delete(same.Labels, execution.LabelAppNamespace)
	if got := planeObjectApp(context.Background(), same); len(got) != 1 || got[0].Namespace != "tea-w1" {
		t.Fatalf("a publish Job in the App's own namespace maps to %v", got)
	}
	unnamed := planeJob("build")
	delete(unnamed.Labels, labelApp)
	if got := planeObjectApp(context.Background(), unnamed); len(got) != 0 {
		t.Fatalf("a Job naming no App maps to %v", got)
	}
}
