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

// Only a build or publish Job's end wakes the App: its status on the way
// there, another kind of Job, and a Job that had already ended do not.
func TestPlaneJobEndedPassesOnlyABuildOrPublishJobsEnd(t *testing.T) {
	active := func(j *batchv1.Job) *batchv1.Job { j.Status.Active = 1; return j }
	for name, tc := range map[string]struct {
		old, cur *batchv1.Job
		want     bool
	}{
		"a build Job completing":        {planeJob("build"), planeJob("build", batchv1.JobSuccessCriteriaMet, batchv1.JobComplete), true},
		"a build Job failing":           {planeJob("build", batchv1.JobFailureTarget), planeJob("build", batchv1.JobFailureTarget, batchv1.JobFailed), true},
		"a publish Job completing":      {planeJob(publish.Component), planeJob(publish.Component, batchv1.JobComplete), true},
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
		if got := buildPodPushed.Update(event.UpdateEvent{ObjectOld: tc.old, ObjectNew: tc.cur}); got != tc.want {
			t.Errorf("%s: wakes = %t, want %t", name, got, tc.want)
		}
	}

	signing := func(statuses ...corev1.ContainerStatus) *corev1.Pod {
		p := pushingBuildPod(statuses...)
		p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: "sign"})
		return p
	}
	if buildPodPushed.Update(event.UpdateEvent{ObjectOld: signing(running), ObjectNew: signing(exited("push", 0))}) {
		t.Error("a signing build woke at its push; its image phase is the signature")
	}
	if !buildPodPushed.Update(event.UpdateEvent{ObjectOld: signing(exited("push", 0)), ObjectNew: signing(exited("push", 0), exited("sign", 0))}) {
		t.Error("a signing build did not wake at its signature")
	}

	other := pushingBuildPod(exited("push", 0))
	other.Labels[execution.LabelComponent] = publish.Component
	if buildPodPushed.Update(event.UpdateEvent{ObjectOld: pushingBuildPod(running), ObjectNew: other}) {
		t.Error("a pod that is not a build's woke the App")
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
