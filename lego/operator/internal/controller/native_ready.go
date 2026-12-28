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
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

// nativeReadyImage is the ready copy a native build made now starts from
// (build.NativeReadyDaemonSet, w33/m984): the image that DaemonSet keeps, once
// every build node holds it. Until then (a new copy still being pulled, a node
// that has just joined), and wherever there is no such DaemonSet, it is empty
// and the build starts as it did before there was one: the copy saves a build
// time, so nothing about it may hold one back or fail it.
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
	if !everyNodeReady(&ds) {
		return ""
	}
	for _, v := range ds.Spec.Template.Spec.Volumes {
		if v.Name == build.NativeReadyVolume && v.Image != nil {
			return v.Image.Reference
		}
	}
	return ""
}

// everyNodeReady reports whether each node ds runs on has a ready pod of its
// current template.
func everyNodeReady(ds *appsv1.DaemonSet) bool {
	s := ds.Status
	return s.ObservedGeneration >= ds.Generation && s.DesiredNumberScheduled > 0 &&
		s.UpdatedNumberScheduled == s.DesiredNumberScheduled && s.NumberReady == s.DesiredNumberScheduled
}
