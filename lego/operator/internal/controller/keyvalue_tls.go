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
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	kvTLSFinalizer     = "app.bex.co/kv-tls-cleanup"
	annotKVTLSIdentity = "app.bex.co/kv-tls-identity"
)

type keyValueTLSIdentity struct {
	Host           string `json:"host"`
	Issuer         string `json:"issuer"`
	CertificateUID string `json:"certificateUID,omitempty"`
}

func keyValueTLSName(kv *appv1alpha1.KeyValue) string { return kv.Name + "-kv-tls" }

// Every managed lifetime reserves cleanup, including a legacy store whose
// public flag was already withdrawn. This never grants a backup purge duty.
func (r *KeyValueReconciler) ensureKeyValueTLSFinalizer(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	changed := controllerutil.AddFinalizer(kv, kvTLSFinalizer)
	// Configuration is only an initial fallback. Replacing a recorded issuance
	// identity here would lose proof of a legacy Secret during a domain/issuer
	// migration, before cert-manager has reconciled the new Certificate spec.
	if kv.Spec.Public && r.KvDomain != "" && r.ClusterIssuer != "" {
		identity, err := r.keyValueTLSIdentity(kv)
		if err != nil {
			return err
		}
		if kv.Annotations[annotKVTLSIdentity] == "" {
			raw, _ := json.Marshal(identity)
			if kv.Annotations == nil {
				kv.Annotations = map[string]string{}
			}
			kv.Annotations[annotKVTLSIdentity] = string(raw)
			changed = true
		}
	}
	if changed {
		return r.Update(ctx, kv)
	}
	return nil
}

func (r *KeyValueReconciler) keyValueTLSIdentity(kv *appv1alpha1.KeyValue) (keyValueTLSIdentity, error) {
	identity := keyValueTLSIdentity{}
	if raw := kv.Annotations[annotKVTLSIdentity]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &identity); err != nil {
			return identity, fmt.Errorf("invalid KeyValue TLS cleanup identity")
		}
	} else if r.KvDomain != "" && r.ClusterIssuer != "" {
		identity.Host = kv.Name + "." + r.KvDomain
		identity.Issuer = r.ClusterIssuer
	}
	return identity, nil
}

// Cleanup observes the producer absent before touching its output, then
// observes that exact output absent before releasing the lifetime obligation.
func (r *KeyValueReconciler) reconcileKeyValueTLSCleanup(ctx context.Context, kv *appv1alpha1.KeyValue) (bool, error) {
	if !canonicalNamespace(&kv.ObjectMeta) || kv.UID == "" {
		return false, fmt.Errorf("refusing KeyValue TLS cleanup without canonical namespace and lifetime UID")
	}
	terminating, err := namespaceDeletionOwnsLocalCleanup(ctx, r.secretClient(), kv.Namespace)
	if err != nil {
		return false, err
	}
	if terminating {
		return true, nil
	}
	identity, err := r.keyValueTLSIdentity(kv)
	if err != nil {
		return false, err
	}
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certManagerCertificateGVK)
	key := client.ObjectKey{Namespace: kv.Namespace, Name: keyValueTLSName(kv)}
	reader := cmp.Or(r.APIReader, client.Reader(r.Client))
	if err := reader.Get(ctx, key, cert); err == nil {
		if changed, err := r.rememberKeyValueTLSCertificate(ctx, kv, cert); err != nil || changed {
			return false, err
		}
		return false, deleteKeyValueTLSObject(ctx, r.Client, cert)
	} else if !apierrors.IsNotFound(err) {
		return false, err
	}
	secret := &corev1.Secret{}
	if err := r.secretClient().Get(ctx, key, secret); apierrors.IsNotFound(err) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	if err := validateKeyValueTLSSecret(kv, secret, identity); err != nil {
		return false, err
	}
	return false, deleteKeyValueTLSObject(ctx, r.secretClient(), secret)
}

func (r *KeyValueReconciler) rememberKeyValueTLSCertificate(ctx context.Context, kv *appv1alpha1.KeyValue, cert *unstructured.Unstructured) (bool, error) {
	identity, err := r.keyValueTLSIdentity(kv)
	if err != nil {
		return false, err
	}
	if !metav1.IsControlledBy(cert, kv) {
		return false, fmt.Errorf("refusing foreign KeyValue TLS Certificate")
	}
	secretName, _, _ := unstructured.NestedString(cert.Object, "spec", "secretName")
	if secretName != keyValueTLSName(kv) || cert.GetUID() == "" {
		return false, fmt.Errorf("refusing ambiguous KeyValue TLS Certificate")
	}
	hosts, _, _ := unstructured.NestedStringSlice(cert.Object, "spec", "dnsNames")
	issuer, _, _ := unstructured.NestedString(cert.Object, "spec", "issuerRef", "name")
	kind, _, _ := unstructured.NestedString(cert.Object, "spec", "issuerRef", "kind")
	group, _, _ := unstructured.NestedString(cert.Object, "spec", "issuerRef", "group")
	if len(hosts) != 1 || !strings.HasPrefix(hosts[0], kv.Name+".") || issuer == "" || kind != "ClusterIssuer" || (group != "" && group != "cert-manager.io") {
		return false, fmt.Errorf("refusing ambiguous KeyValue TLS Certificate issuance identity")
	}
	// The owned producer records its actual historical domain/issuer even
	// if operator configuration changed before this legacy deletion.
	observed := keyValueTLSIdentity{Host: hosts[0], Issuer: issuer, CertificateUID: string(cert.GetUID())}
	if identity != observed {
		identity = observed
		raw, _ := json.Marshal(identity)
		if kv.Annotations == nil {
			kv.Annotations = map[string]string{}
		}
		kv.Annotations[annotKVTLSIdentity] = string(raw)
		if err := r.Update(ctx, kv); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

// copyKeyValueWildcardTLS makes the store's TLS Secret a copy of the platform's
// wildcard once its own certificate, if it has one, is due. certificate names
// the store's own cert-manager Certificate. Until the wildcard can be served
// the store waits as it does for its own certificate: the listener stays
// closed, or keeps the one it has.
func (r *KeyValueReconciler) copyKeyValueWildcardTLS(ctx context.Context, kv *appv1alpha1.KeyValue, certificate *unstructured.Unstructured, host string) error {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	err := wildcardTLS{
		secrets: r.secretClient(), scheme: r.Scheme, source: r.WildcardTLSSecret,
		uidLabel: execution.LabelKeyValueUID, roots: r.PublicCertRoots, now: now(),
	}.copyTo(ctx, kv, keyValueTLSName(kv), []string{host},
		func(ctx context.Context) error {
			if err := cmp.Or(r.APIReader, client.Reader(r.Client)).Get(ctx, client.ObjectKeyFromObject(certificate), certificate); err != nil {
				return client.IgnoreNotFound(err)
			}
			if !metav1.IsControlledBy(certificate, kv) {
				return fmt.Errorf("refusing foreign KeyValue TLS Certificate")
			}
			return deleteKeyValueTLSObject(ctx, r.Client, certificate)
		})
	if errors.Is(err, errWildcardUnavailable) {
		logf.FromContext(ctx).Info("wildcard certificate not copied", "name", kv.Name, "err", err)
		return nil
	}
	return err
}

// withdrawKeyValueWildcardTLS deletes a store's copy of the wildcard once no
// listener serves it, so the key that covers every store's host stays only
// where it is used. A store's own issued Secret is kept, as a later enable
// then needs no new order.
func (r *KeyValueReconciler) withdrawKeyValueWildcardTLS(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	if r.WildcardTLSSecret.Name == "" {
		return nil
	}
	secret, wildcard, err := holdsWildcardTLS(ctx, r.secretClient(), client.ObjectKey{Namespace: kv.Namespace, Name: keyValueTLSName(kv)})
	if err != nil || !wildcard || kv.UID == "" || secret.Labels[execution.LabelKeyValueUID] != string(kv.UID) {
		return err
	}
	return deleteKeyValueTLSObject(ctx, r.secretClient(), secret)
}

func deleteKeyValueTLSObject(ctx context.Context, cl client.Client, obj client.Object) error {
	if !obj.GetDeletionTimestamp().IsZero() {
		return nil
	}
	uid, rv := obj.GetUID(), obj.GetResourceVersion()
	return client.IgnoreNotFound(cl.Delete(ctx, obj, client.Preconditions{UID: &uid, ResourceVersion: &rv}))
}

func validateKeyValueTLSSecret(kv *appv1alpha1.KeyValue, secret *corev1.Secret, identity keyValueTLSIdentity) error {
	refuse := func() error {
		return fmt.Errorf("refusing foreign or unproven KeyValue TLS Secret; establish its lifetime and issuance provenance before cleanup")
	}
	if secret.Name != keyValueTLSName(kv) || secret.Namespace != kv.Namespace || secret.Type != corev1.SecretTypeTLS {
		return refuse()
	}
	if !ownedByThisKeyValueLifetime(kv, secret, identity) {
		return refuse()
	}
	if uid, labelled := secret.Labels[execution.LabelKeyValueUID]; labelled {
		if uid != string(kv.UID) || uid == "" {
			return refuse()
		}
		return nil
	}
	if !issuedForThisKeyValueLifetime(kv, secret, identity) {
		return refuse()
	}
	return nil
}

// ownedByThisKeyValueLifetime reports whether every owner reference names
// either this KeyValue's lifetime or the Certificate that issued the Secret.
// Legacy cert-manager outputs carry no owner reference at all, which passes.
func ownedByThisKeyValueLifetime(kv *appv1alpha1.KeyValue, secret *corev1.Secret, identity keyValueTLSIdentity) bool {
	for _, owner := range secret.OwnerReferences {
		if !ownerIsKeyValueLifetime(owner, kv) && !ownerIsIssuingCertificate(owner, secret.Name, identity) {
			return false
		}
	}
	return true
}

func ownerIsKeyValueLifetime(owner metav1.OwnerReference, kv *appv1alpha1.KeyValue) bool {
	return owner.APIVersion == appv1alpha1.SchemeGroupVersion.String() && owner.Kind == "KeyValue" && owner.Name == kv.Name && owner.UID == kv.UID
}

func ownerIsIssuingCertificate(owner metav1.OwnerReference, secretName string, identity keyValueTLSIdentity) bool {
	return owner.APIVersion == "cert-manager.io/v1" && owner.Kind == "Certificate" && owner.Name == secretName &&
		identity.CertificateUID != "" && string(owner.UID) == identity.CertificateUID
}

// issuedForThisKeyValueLifetime requires exact issuance metadata plus creation
// within this KeyValue lifetime; a name alone cannot authorize deleting a
// previous lifetime's private key.
func issuedForThisKeyValueLifetime(kv *appv1alpha1.KeyValue, secret *corev1.Secret, identity keyValueTLSIdentity) bool {
	if identity.Host == "" || identity.Issuer == "" || kv.CreationTimestamp.IsZero() || secret.CreationTimestamp.IsZero() ||
		secret.CreationTimestamp.Before(&kv.CreationTimestamp) {
		return false
	}
	required := map[string]string{
		"cert-manager.io/certificate-name": secret.Name,
		"cert-manager.io/alt-names":        identity.Host,
		"cert-manager.io/issuer-name":      identity.Issuer,
		"cert-manager.io/issuer-kind":      "ClusterIssuer",
	}
	for annotation, want := range required {
		if secret.Annotations[annotation] != want {
			return false
		}
	}
	if group := secret.Annotations["cert-manager.io/issuer-group"]; group != "" && group != "cert-manager.io" {
		return false
	}
	return true
}
