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

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
)

// The App reconciler reads a build and a publish without waiting
// (ADR060 D1): it requeues every buildObserveRequeue (5 s) while a build runs
// and every publish.ObserveInterval (3 s) while a publish does, so it learned
// that either had finished up to a poll late, which was most of the seconds a
// static site took from the end of its build command to live (w37/m1139).
// These watches enqueue the App the moment a build pod has pushed its image
// (build.PushedImage, which is when a build succeeds), the moment a publish
// pod has stored the revision (publish.Stored, which is when a publish
// succeeds: its Job turns Complete only once the kubelet has torn the pod
// down, w37/045) and the moment a build or publish Job ends. A build attempt
// that read its Managed OIDC tokens and failed wakes it too, so the copy that
// attempt read goes before the Job's next attempt mounts it (w41/021). The
// polls stay, as the backstop for a missed event. Nothing short of those wakes
// the App: a Job or pod status change on the way there reconciles nothing.
//
// Both kinds come from the manager's cache, whose Job and Pod informers other
// watches already keep cluster-wide, so these cost no informer of their own.

// planeObjectApp maps a build or publish Job, or a build pod, to its App: the
// app label names it, and the app-namespace label its namespace when the
// object runs in the build namespace (execution.PodLabels).
func planeObjectApp(_ context.Context, obj client.Object) []reconcile.Request {
	labels := obj.GetLabels()
	name := labels[labelApp]
	if name == "" {
		return nil
	}
	namespace := cmp.Or(labels[execution.LabelAppNamespace], obj.GetNamespace())
	return []reconcile.Request{{NamespacedName: client.ObjectKey{Namespace: namespace, Name: name}}}
}

// isPublishObject reports whether obj is a publish Job or its pod.
func isPublishObject(obj client.Object) bool {
	return obj.GetLabels()[execution.LabelComponent] == publish.Component
}

// wakesOnJobEnd reports whether job is one the App waits on to end: a build
// Job, a publish Job or an image pass, which another may have to follow.
func wakesOnJobEnd(job client.Object) bool {
	return build.IsBuildObject(job) || isPublishObject(job) || job.GetLabels()[execution.LabelComponent] == publish.ImagesComponent
}

func jobEnded(job *batchv1.Job) bool {
	return execution.JobHasCondition(job, batchv1.JobComplete) || execution.JobHasCondition(job, batchv1.JobFailed)
}

// planeJobEnded passes the update that ends a Job the App waits on
// (wakesOnJobEnd).
var planeJobEnded = predicate.Funcs{
	CreateFunc:  func(event.CreateEvent) bool { return false },
	DeleteFunc:  func(event.DeleteEvent) bool { return false },
	GenericFunc: func(event.GenericEvent) bool { return false },
	UpdateFunc: func(e event.UpdateEvent) bool {
		old, okOld := e.ObjectOld.(*batchv1.Job)
		cur, ok := e.ObjectNew.(*batchv1.Job)
		return okOld && ok && wakesOnJobEnd(cur) && !jobEnded(old) && jobEnded(cur)
	},
}

// planePodDone passes a build pod's update that finishes its image phase or
// fails it after it read its Managed OIDC tokens, and a publish pod's that
// finishes its last step.
var planePodDone = predicate.Funcs{
	CreateFunc:  func(event.CreateEvent) bool { return false },
	DeleteFunc:  func(event.DeleteEvent) bool { return false },
	GenericFunc: func(event.GenericEvent) bool { return false },
	UpdateFunc: func(e event.UpdateEvent) bool {
		old, okOld := e.ObjectOld.(*corev1.Pod)
		cur, ok := e.ObjectNew.(*corev1.Pod)
		switch {
		case !okOld || !ok:
			return false
		case build.IsBuildObject(cur):
			return (!build.PushedImage(old) && build.PushedImage(cur)) ||
				(!build.SpentManagedOIDC(old) && build.SpentManagedOIDC(cur))
		case isPublishObject(cur):
			return !publish.Stored(old) && publish.Stored(cur)
		}
		return false
	},
}
