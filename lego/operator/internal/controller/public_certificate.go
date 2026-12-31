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
	"crypto/x509"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Shared by the Database and Key Value public certificates (w4/m357): what a
// not-yet-Ready cert-manager Certificate is doing, and how long each public
// datastore has been waiting for one.

// certificateIssuance names a not-Ready Certificate's progress as a
// PublicCertificateReady reason and message. cert-manager records a failed
// attempt as Issuing=False/Failed with the ACME error in the message, then
// retries with exponential backoff (1h up to 32h); before w4/m357 every such
// failure read as "Issuing", so a rate-limited database looked merely slow.
// A failure left over from a previous generation (an older name set) is
// ignored, as certificateReady ignores a stale Ready.
func certificateIssuance(cert *unstructured.Unstructured) (reason, message string) {
	message, failed := certificateFailedAttempt(cert)
	switch {
	case !failed:
		return appv1alpha1.ReasonPublicCertificateIssuing, "waiting for the publicly trusted certificate to be issued"
	case acmeRateLimited(message):
		return appv1alpha1.ReasonPublicCertificateRateLimited, message
	}
	return appv1alpha1.ReasonPublicCertificateIssuanceFailed, message
}

// acmeRateLimited reports whether a failed attempt's text carries the ACME
// `rateLimited` problem.
func acmeRateLimited(text string) bool {
	return strings.Contains(text, "rateLimited")
}

// certificateFailedAttempt is the message of the Certificate's Issuing=False/
// Failed condition, which cert-manager writes when an attempt fails, for the
// Certificate's current generation.
func certificateFailedAttempt(cert *unstructured.Unstructured) (message string, failed bool) {
	conditions, _, _ := unstructured.NestedSlice(cert.Object, "status", "conditions")
	for _, raw := range conditions {
		c, ok := raw.(map[string]any)
		if !ok || c["type"] != "Issuing" || c["status"] != "False" || c["reason"] != "Failed" {
			continue
		}
		if observed, found, _ := unstructured.NestedInt64(c, "observedGeneration"); found && observed != cert.GetGeneration() {
			continue
		}
		message, _ = c["message"].(string)
		return message, true
	}
	return "", false
}

// reasonRenewalNotServed is a False PublicCertificateReady of a Key Value whose
// certificate was renewed while its running process still presents the expired
// one. bex-api reads it as pending: the operator retries every half minute.
const reasonRenewalNotServed = "RenewalNotServed"

// setKeyValuePublicCertificate reports a public Key Value's certificate as
// its PublicCertificateReady condition. The external TLS listener opens only
// once cert-manager has written the certificate (ADR021), so until then a
// public store has no external access at all, and bex-api tells the user so
// instead of presenting the store as reachable (w4/m357).
//
// Once the listener is open, the condition follows served, the certificate it
// presents, because that is the one clients verify: a renewal the store has not
// taken yet changes nothing while the previous certificate is valid, and does
// not hide its end date once it is not. served is nil on a pass that could not
// read it.
func (r *KeyValueReconciler) setKeyValuePublicCertificate(ctx context.Context, kv *appv1alpha1.KeyValue, public, listening bool, served *x509.Certificate) {
	if !public {
		meta.RemoveStatusCondition(&kv.Status.Conditions, appv1alpha1.ConditionPublicCertificateReady)
		return
	}
	cond := metav1.Condition{
		Type: appv1alpha1.ConditionPublicCertificateReady, Status: metav1.ConditionTrue,
		Reason:             appv1alpha1.ReasonPublicCertificateIssued,
		Message:            "the external endpoint serves a publicly trusted certificate",
		ObservedGeneration: kv.Generation,
	}
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certManagerCertificateGVK)
	key := client.ObjectKey{Namespace: kv.Namespace, Name: keyValueTLSName(kv)}
	switch {
	case !listening:
		cond.Status = metav1.ConditionFalse
		// A Certificate not in the cache yet reads as still issuing.
		issued := r.Get(ctx, key, cert) == nil && certificateReady(cert)
		if !issued && r.WildcardTLSSecret.Name != "" {
			// A read error reads as still issuing too.
			_, issued, _ = holdsWildcardTLS(ctx, r.secretClient(), key)
		}
		if issued {
			cond.Reason, cond.Message = "ListenerStarting", "the certificate is issued; the external TLS listener is opening"
		} else {
			cond.Reason, cond.Message = certificateIssuance(cert)
		}
	case served != nil && !now.After(served.NotAfter):
		// Issued.
	case r.keyValueIssuedCertificateExpired(ctx, key, now):
		// The listener stays open on the certificate it loaded, so a renewal
		// that keeps failing leaves it serving an expired one while
		// cert-manager can still call the Certificate Ready. What visitors
		// accept is the certificate's end date, as a domain's is
		// (appv1alpha1.CertificateIssued): the condition carries the renewal's
		// own words, pending while it is still in flight.
		cond.Status = metav1.ConditionFalse
		_ = r.Get(ctx, key, cert)
		cond.Reason, cond.Message = certificateIssuance(cert)
	case served != nil:
		cond.Status = metav1.ConditionFalse
		cond.Reason, cond.Message = reasonRenewalNotServed, "the certificate was renewed, but the running store still serves the expired one; the switch is retried"
	case meta.IsStatusConditionFalse(kv.Status.Conditions, cond.Type):
		// One unread pass is no proof that a store clients refuse has recovered.
		return
	}
	meta.SetStatusCondition(&kv.Status.Conditions, cond)
}

// keyValueIssuedCertificateExpired reports whether the TLS Secret the store
// serves from holds a certificate past its end date, which no store can serve a
// newer one than. A Secret that cannot be read, or holds no certificate to
// parse an end date from, is not proved expired.
func (r *KeyValueReconciler) keyValueIssuedCertificateExpired(ctx context.Context, key client.ObjectKey, now time.Time) bool {
	secret := &corev1.Secret{}
	if err := r.secretClient().Get(ctx, key, secret); err != nil {
		return false
	}
	crt := secret.Data[corev1.TLSCertKey]
	return len(crt) > 0 && !appv1alpha1.CertificateIssued(crt, now)
}
