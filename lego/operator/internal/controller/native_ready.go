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

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

// nativeReadyImage is the ready copy a native build made now starts from
// (build.NativeReadyDaemonSet, w33/m984): the image that DaemonSet keeps, once
// every build node holds it. While a new one is pulled, it is the one before,
// whose pod stays on each node until the new one's is ready, so a moved pin
// slows no build. When the nodes hold no one copy (a node that has just
// joined), and wherever there is no such DaemonSet, it is empty and the build
// starts as it did before there was one: the copy saves a build time, so
// nothing about it may hold one back or fail it.
func (r *AppReconciler) nativeReadyImage(ctx context.Context, builder string) string {
	if builder != build.BuilderNative {
		return ""
	}
	var ds appsv1.DaemonSet
	if err := r.Get(ctx, client.ObjectKey{Namespace: platformNamespace, Name: build.NativeReadyDaemonSet}, &ds); err != nil {
		if !apierrors.IsNotFound(err) {
			logf.FromContext(ctx).Error(err, "reading the native builds' ready copy; the build starts without it")
		}
		return ""
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(platformNamespace), client.MatchingLabels(ds.Spec.Template.Labels)); err != nil {
		logf.FromContext(ctx).Error(err, "reading which build nodes hold the native builds' ready copy; the build starts without it")
		return ""
	}
	return heldByEveryNode(&ds, pods.Items)
}

// heldByEveryNode is the copy that each node ds runs on has a ready pod for,
// the one ds names now before any other, or "".
func heldByEveryNode(ds *appsv1.DaemonSet, pods []corev1.Pod) string {
	nodes := map[string]map[string]bool{}
	for i := range pods {
		pod := &pods[i]
		if image := readyCopy(pod.Spec.Volumes); image != "" && podReady(pod) && pod.DeletionTimestamp.IsZero() {
			if nodes[image] == nil {
				nodes[image] = map[string]bool{}
			}
			nodes[image][pod.Spec.NodeName] = true
		}
	}
	all, held := int(ds.Status.DesiredNumberScheduled), ""
	for image, on := range nodes {
		if all > 0 && len(on) >= all && (held == "" || image == readyCopy(ds.Spec.Template.Spec.Volumes)) {
			held = image
		}
	}
	return held
}

// readyCopy is the ready copy among a pod's volumes, or "".
func readyCopy(volumes []corev1.Volume) string {
	for _, v := range volumes {
		if v.Name == build.NativeReadyVolume && v.Image != nil {
			return v.Image.Reference
		}
	}
	return ""
}
