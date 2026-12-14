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
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A linked service reads its Key Value's connection strings through a
// SecretKeyRef to the store's connection Secret `<id>` (resolveKeyValueRef in
// lego/backend/internal/apps/deploy.go). That Secret is immutable, and the Key
// Value operator writes it again under the same name when its data changes:
// Enable Internal Authentication puts the password into `uri`. A node's
// kubelet stops watching an immutable Secret and keeps serving its copy to new
// pods while any pod there names it, and the service's own old pods do. So the
// deploy after the change started pods that read the credential-free `uri` and
// failed on NOAUTH (w22/m1113 t003).
//
// Each release therefore reads its own copy, `<app>-<id>-r<gen>`, written when
// the release is dispatched: a name no kubelet has cached. The copy is one more
// per-release configuration snapshot: the App owns it, and it carries the
// generation label, so gcReleaseConfigSnapshots reclaims it with the release.
//
// Whether a template names a copy is decided by the copy's existence at the
// generation the App projects, not by a status field. A release dispatched
// before this change has no copy, so its template keeps naming `<id>` and the
// upgrade rolls no pod. A cancel that settles back on a served release
// projects what that release read.

// copyKeyValueLinks writes gen's copy of each Key Value connection Secret that
// env names, copy-once. A Secret no KeyValue controls, such as a database's
// credentials, keeps being read under its own name, and so does a missing one:
// the release then names it as every release did before.
func (r *AppReconciler) copyKeyValueLinks(ctx context.Context, app *appv1alpha1.App, env []appv1alpha1.EnvVar, gen int64) error {
	for _, source := range secretKeyRefSources(env) {
		src := &corev1.Secret{}
		if err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: source}, src); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		if owner := metav1.GetControllerOf(src); owner == nil || owner.Kind != "KeyValue" {
			continue
		}
		if err := r.createReleaseSnapshot(ctx, app, source, gen, src); err != nil {
			return fmt.Errorf("copy Key Value connection %s for generation %d: %w", source, gen, err)
		}
	}
	return nil
}

// keyValueLinkCopies maps each Secret app's env names through a SecretKeyRef
// to its copy at the generation app projects, for the Secrets that have one.
func (r *AppReconciler) keyValueLinkCopies(ctx context.Context, app *appv1alpha1.App) (map[string]string, error) {
	gen := app.Status.ConfigSnapshotGeneration
	if gen <= 0 {
		return nil, nil
	}
	var copies map[string]string
	for _, source := range secretKeyRefSources(app.Spec.Env) {
		name := appv1alpha1.AppReleaseSnapshotName(app.Name, source, gen)
		err := r.uncachedSecretClient().Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, &corev1.Secret{})
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if copies == nil {
			copies = map[string]string{}
		}
		copies[source] = name
	}
	return copies, nil
}

// secretKeyRefSources lists the Secrets env reads through SecretKeyRef, once each.
func secretKeyRefSources(env []appv1alpha1.EnvVar) []string {
	var out []string
	for _, e := range env {
		if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil {
			continue
		}
		if name := e.ValueFrom.SecretKeyRef.Name; name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// withKeyValueLinkCopies points each SecretKeyRef in env whose Secret has a
// copy at that copy.
func withKeyValueLinkCopies(env []corev1.EnvVar, copies map[string]string) []corev1.EnvVar {
	for i, e := range env {
		if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil {
			continue
		}
		name, ok := copies[e.ValueFrom.SecretKeyRef.Name]
		if !ok {
			continue
		}
		ref := e.ValueFrom.SecretKeyRef.DeepCopy()
		ref.Name = name
		env[i].ValueFrom = &corev1.EnvVarSource{SecretKeyRef: ref}
	}
	return env
}
