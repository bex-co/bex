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
	"bytes"
	"context"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/types/credpw"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A store's password authority is an immutable Secret, and a changed password
// is never written under a name an earlier authority had (w22/m1113). A
// node's kubelet stops watching a Secret once it reads it as immutable, and
// serves its cached copy to every new pod on that node that names the Secret
// for as long as any pod there still does. Deleting `<id>-auth` and creating
// it again with a new password therefore handed a new auth proxy pod the old
// password wherever the old proxy pod still ran, and the store had no ready
// proxy until a person replaced the pods (w22/097: production's `twenty-redis`
// for 86 minutes). A name no kubelet has seen cannot be served stale.
//
// A store keeps `<id>-auth` until its password changes. The one change the
// operator makes, keyValuePasswordUnheld's replacement, writes the new
// password to keyValueSuccessorAuthorityName, which status.credentialSecretName
// and every pod template then name, and retireKeyValueAuthorities deletes the
// earlier one once nothing names it.

// labelKeyValueAuthority marks each of a store's password authorities with the
// store's name, so the earlier ones can be listed and retired, and a delete
// audit can check that none is left.
const labelKeyValueAuthority = "app.bex.co/keyvalue-authority"

// keyValueAuthoritySuffixLength is how many hex digits of the retired
// password's revision name its successor: 40 bits, so no two authorities of
// one store share a name.
const keyValueAuthoritySuffixLength = 10

// keyValueAuthorityName is the authority a store has had since it was created.
func keyValueAuthorityName(kv *appv1alpha1.KeyValue) string { return kv.Name + "-auth" }

// keyValueSuccessorAuthorityName names the authority that replaces one holding
// password. It is a function of the password it replaces, so a pass that stops
// after creating it, before the status records it, finds the same Secret on
// the next pass instead of minting a second password. The suffix is a prefix
// of that password's revision, which status.credentialRevision already
// published while it ran.
func keyValueSuccessorAuthorityName(kv *appv1alpha1.KeyValue, password []byte) string {
	revision := strings.TrimPrefix(appv1alpha1.KeyValueCredentialRevision(password), "sha256:")
	return keyValueAuthorityName(kv) + "-" + revision[:keyValueAuthoritySuffixLength]
}

// reconcileKeyValueAuthority returns the store's password authority, written
// if missing (from seed, the legacy connection Secret's password, when there
// is one), and replaced by a successor when replaceKeyValueAuthority says so.
func (r *KeyValueReconciler) reconcileKeyValueAuthority(ctx context.Context, kv *appv1alpha1.KeyValue, seed []byte, intent keyValueIntent) (*corev1.Secret, error) {
	auth, err := r.currentKeyValueAuthority(ctx, kv)
	if err != nil {
		return nil, err
	}
	if err := r.writeKeyValueAuthority(ctx, kv, auth, seed); err != nil {
		return nil, err
	}
	return r.replaceKeyValueAuthority(ctx, kv, auth, intent)
}

// currentKeyValueAuthority is the authority this pass starts from: the
// successor the status records while it exists, else `<id>-auth`, which
// writeKeyValueAuthority creates when it is missing.
func (r *KeyValueReconciler) currentKeyValueAuthority(ctx context.Context, kv *appv1alpha1.KeyValue) (*corev1.Secret, error) {
	auth := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: keyValueAuthorityName(kv), Namespace: kv.Namespace}}
	recorded := kv.Status.CredentialSecretName
	if !strings.HasPrefix(recorded, keyValueAuthorityName(kv)+"-") {
		return auth, nil
	}
	err := r.secretClient().Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: recorded}, &corev1.Secret{})
	switch {
	case err == nil:
		auth.Name = recorded
	case !apierrors.IsNotFound(err):
		return nil, err
	}
	return auth, nil
}

// writeKeyValueAuthority reads the authority, or creates it with seed (the
// legacy connection Secret's password) or, without one, a new password of
// Render's shape. An existing authority's password never changes: the Secret
// is immutable. Only its label is added, on a store created before w22/m1113.
func (r *KeyValueReconciler) writeKeyValueAuthority(ctx context.Context, kv *appv1alpha1.KeyValue, auth *corev1.Secret, seed []byte) error {
	_, err := controllerutil.CreateOrUpdate(ctx, r.secretClient(), auth, func() error {
		if auth.Data == nil {
			auth.Data = map[string][]byte{}
		}
		if len(auth.Data[kvPasswordKey]) == 0 {
			if len(seed) > 0 {
				auth.Data[kvPasswordKey] = bytes.Clone(seed)
			} else {
				password, err := credpw.Generate()
				if err != nil {
					return err
				}
				auth.Data[kvPasswordKey] = []byte(password)
			}
		}
		auth.Data["username"] = []byte(kvDefaultUser)
		auth.Immutable = new(true)
		metav1.SetMetaDataLabel(&auth.ObjectMeta, labelKeyValueAuthority, kv.Name)
		return controllerutil.SetControllerReference(kv, auth, r.Scheme)
	})
	return err
}

// replaceKeyValueAuthority returns the authority that replaces auth when its
// password is not Render's shape and no client can hold it (w22/m1092), and
// auth itself otherwise. The successor is a new Secret under a new name; auth
// stays until retireKeyValueAuthorities finds nothing naming it.
func (r *KeyValueReconciler) replaceKeyValueAuthority(ctx context.Context, kv *appv1alpha1.KeyValue, auth *corev1.Secret, intent keyValueIntent) (*corev1.Secret, error) {
	if credpw.Shaped(auth.Data[kvPasswordKey]) || !keyValuePasswordUnheld(kv, intent.plan) {
		return auth, nil
	}
	successor := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: keyValueSuccessorAuthorityName(kv, auth.Data[kvPasswordKey]), Namespace: kv.Namespace,
	}}
	if err := r.writeKeyValueAuthority(ctx, kv, successor, nil); err != nil {
		return nil, err
	}
	return successor, nil
}

// retireKeyValueAuthorities deletes the store's earlier authorities once
// nothing reads them. It waits until the status already records current, so a
// pass that stops after a delete never leaves the status naming a Secret that
// is gone. It keeps every authority that the StatefulSet's or the proxy's pod
// template names (a template held or not yet written), or that any pod of the
// store names: a running pod's container restarts read its env again, and a
// kubelet serves the old copy only to pods that name it. Pods of other
// workloads never name an authority, and a suspended store has no pods.
//
// An earlier authority that cannot go yet costs nothing: the next pass tries
// again, and the store serves either way, so a failure is only logged.
func (r *KeyValueReconciler) retireKeyValueAuthorities(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, current string) {
	if err := r.deleteUnnamedKeyValueAuthorities(ctx, kv, sts, current); err != nil {
		logf.FromContext(ctx).Error(err, "retiring the Key Value's earlier password authority", "namespace", kv.Namespace, "name", kv.Name)
	}
}

func (r *KeyValueReconciler) deleteUnnamedKeyValueAuthorities(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet, current string) error {
	if kv.Status.CredentialSecretName != current {
		return nil
	}
	var authorities metav1.PartialObjectMetadataList
	authorities.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("SecretList"))
	if err := r.secretClient().List(ctx, &authorities, client.InNamespace(kv.Namespace),
		client.MatchingLabels{labelKeyValueAuthority: kv.Name}); err != nil {
		return err
	}
	var earlier []metav1.PartialObjectMetadata
	for _, authority := range authorities.Items {
		if authority.Name != current && metav1.IsControlledBy(&authority, kv) {
			earlier = append(earlier, authority)
		}
	}
	if len(earlier) == 0 {
		return nil
	}
	named, err := r.keyValueSecretsInUse(ctx, kv, sts)
	if err != nil {
		return err
	}
	for _, authority := range earlier {
		if named[authority.Name] {
			continue
		}
		secret := &corev1.Secret{ObjectMeta: authority.ObjectMeta}
		if err := r.secretClient().Delete(ctx, secret, client.Preconditions{UID: &secret.UID}); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// keyValueSecretsInUse lists the Secrets the store's pod templates and pods
// name.
func (r *KeyValueReconciler) keyValueSecretsInUse(ctx context.Context, kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet) (map[string]bool, error) {
	named := map[string]bool{}
	podSpecSecretNames(&sts.Spec.Template.Spec, named)
	if r.InternalProxyImage != "" {
		proxy := &appsv1.Deployment{}
		err := r.Get(ctx, client.ObjectKey{Namespace: kv.Namespace, Name: keyValueInternalProxyName(kv)}, proxy)
		if err != nil && !apierrors.IsNotFound(err) {
			return nil, err
		}
		podSpecSecretNames(&proxy.Spec.Template.Spec, named)
	}
	for _, selector := range []client.MatchingLabels{{labelKeyValue: kv.Name}, {labelKeyValueInternalProxy: kv.Name}} {
		var pods corev1.PodList
		if err := r.List(ctx, &pods, client.InNamespace(kv.Namespace), selector); err != nil {
			return nil, err
		}
		for i := range pods.Items {
			podSpecSecretNames(&pods.Items[i].Spec, named)
		}
	}
	return named, nil
}

// podSpecSecretNames adds to named every Secret spec reads: env values,
// envFrom sources and volumes, its init containers' included.
func podSpecSecretNames(spec *corev1.PodSpec, named map[string]bool) {
	for _, containers := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
		for _, c := range containers {
			for _, env := range c.Env {
				if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
					named[env.ValueFrom.SecretKeyRef.Name] = true
				}
			}
			for _, from := range c.EnvFrom {
				if from.SecretRef != nil {
					named[from.SecretRef.Name] = true
				}
			}
		}
	}
	for _, volume := range spec.Volumes {
		if volume.Secret != nil {
			named[volume.Secret.SecretName] = true
		}
		if volume.Projected != nil {
			for _, source := range volume.Projected.Sources {
				if source.Secret != nil {
					named[source.Secret.Name] = true
				}
			}
		}
	}
}
