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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w21/m618 against a real API server: ingress-shim's Certificate for a host
// Let's Encrypt refused on CAA becomes the App's and names Google Trust
// Services, and with no second issuer configured nothing is written.
var _ = Describe("Certificate issuer move (w21/m618)", func() {
	const namespace = "default"

	// shimCertificate writes the Certificate ingress-shim makes for host's TLS
	// entry, then the status cert-manager records once Let's Encrypt refused
	// the order, and the Challenge that names the refusal.
	shimCertificate := func(ctx SpecContext, ing *networkingv1.Ingress, secret, host string) {
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		cert.SetNamespace(namespace)
		cert.SetName(secret)
		cert.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(ing, networkingv1.SchemeGroupVersion.WithKind("Ingress"))})
		cert.Object["spec"] = map[string]any{
			"secretName": secret, "dnsNames": []any{host},
			"issuerRef": map[string]any{"name": "letsencrypt-prod", "kind": "ClusterIssuer", "group": "cert-manager.io"},
		}
		Expect(k8sClient.Create(ctx, cert)).To(Succeed())
		cert.Object["status"] = map[string]any{
			"failedIssuanceAttempts": int64(1),
			"lastFailureTime":        time.Now().UTC().Format(time.RFC3339),
			"conditions": []any{map[string]any{
				"type": "Issuing", "status": "False", "reason": "Failed", "observedGeneration": cert.GetGeneration(),
				"lastTransitionTime": time.Now().UTC().Format(time.RFC3339),
				"message":            `The certificate request has failed to complete and will be retried: Failed to wait for order resource "o" to become ready: order is in "invalid" state: `,
			}},
		}
		Expect(k8sClient.Status().Update(ctx, cert)).To(Succeed())

		challenge := &unstructured.Unstructured{}
		challenge.SetGroupVersionKind(acmeChallengeGVK)
		challenge.SetNamespace(namespace)
		challenge.SetName(secret + "-challenge")
		challenge.Object["spec"] = map[string]any{
			"dnsName": host, "type": "HTTP-01",
			"issuerRef": map[string]any{"name": "letsencrypt-prod", "kind": "ClusterIssuer", "group": "cert-manager.io"},
		}
		Expect(k8sClient.Create(ctx, challenge)).To(Succeed())
		challenge.Object["status"] = map[string]any{"state": "invalid", "reason": "CAA record for " + host + " prevents issuance"}
		Expect(k8sClient.Status().Update(ctx, challenge)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cert)
			_ = k8sClient.Delete(ctx, challenge)
		})
	}
	readCertificate := func(ctx SpecContext, secret string) (*unstructured.Unstructured, error) {
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		return cert, k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: secret}, cert)
	}

	for _, tc := range []struct {
		name, second string
	}{
		{"caa-moves", "google-trust-services"},
		{"caa-stays", ""},
	} {
		It("with second issuer "+cmp.Or(tc.second, "(none)"), func(ctx SpecContext) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: tc.name, Namespace: namespace},
				Spec:       appv1alpha1.AppSpec{Image: "ghcr.io/example/app:v1", Port: 3000},
			}
			Expect(k8sClient.Create(ctx, app)).To(Succeed())
			ing := &networkingv1.Ingress{}
			DeferCleanup(func(ctx SpecContext) {
				_ = k8sClient.Delete(ctx, ing)
				_ = k8sClient.Delete(ctx, app)
			})
			r := &AppReconciler{
				Client: k8sClient, Scheme: k8sClient.Scheme(), BaseDomain: "onbex.co",
				ClusterIssuer: "letsencrypt-prod", SecondClusterIssuer: tc.second,
			}
			platform, custom := tc.name+".onbex.co", "shop."+tc.name+".example"
			hosts := []string{platform, custom}
			Expect(r.reconcileIngress(ctx, app, hosts, tc.name, 3000, nil)).To(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: tc.name}, ing)).To(Succeed())
			Expect(ing.Annotations).To(HaveKeyWithValue(certManagerClusterIssuerAnnotation, "letsencrypt-prod"),
				"ingress-shim still orders every host from the first issuer")
			secret := appv1alpha1.TLSSecretName(tc.name, false, custom)
			shimCertificate(ctx, ing, secret, custom)
			before, err := readCertificate(ctx, secret)
			Expect(err).NotTo(HaveOccurred())

			Expect(r.reconcileIngress(ctx, app, hosts, tc.name, 3000, nil)).To(Succeed())
			after, err := readCertificate(ctx, secret)
			Expect(err).NotTo(HaveOccurred())
			issuer, _, _ := unstructured.NestedMap(after.Object, "spec", "issuerRef")
			if tc.second == "" {
				Expect(after.GetResourceVersion()).To(Equal(before.GetResourceVersion()),
					"with no second issuer the operator must not write the Certificate")
				Expect(metav1.IsControlledBy(after, ing)).To(BeTrue())
				return
			}
			Expect(issuer).To(Equal(clusterIssuerRef(tc.second)))
			Expect(metav1.GetControllerOf(after).UID).To(Equal(app.UID),
				"the Certificate becomes the App's, so ingress-shim no longer puts the first issuer back")
			Expect(after.Object["spec"]).To(HaveKeyWithValue("secretName", secret), "the Secret Traefik serves keeps its name")

			By("the earlier generation's failure does not move it again")
			Expect(r.reconcileIngress(ctx, app, hosts, tc.name, 3000, nil)).To(Succeed())
			again, err := readCertificate(ctx, secret)
			Expect(err).NotTo(HaveOccurred())
			Expect(again.GetResourceVersion()).To(Equal(after.GetResourceVersion()))

			By("dropping the host deletes the Certificate ingress-shim would not")
			Expect(r.reconcileIngress(ctx, app, []string{platform}, tc.name, 3000, nil)).To(Succeed())
			Eventually(func() bool {
				_, err := readCertificate(ctx, secret)
				return apierrors.IsNotFound(err)
			}).Should(BeTrue())
		})
	}
})

// w22/m832 against a real API server: manual TLS retry requests delete stuck
// unissued or expired Certificates once per timestamp across serving, redirect, and
// wildcard Ingresses while protecting issued Secrets, in-flight first attempts,
// and recreated Certificates.
var _ = Describe("Manual TLS certificate retry (w22/m832)", func() {
	const namespace = "default"

	createCert := func(ctx SpecContext, owner *metav1.OwnerReference, secret, host, issuer string, failedAttempts int64) *unstructured.Unstructured {
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		cert.SetNamespace(namespace)
		cert.SetName(secret)
		if owner != nil {
			cert.SetOwnerReferences([]metav1.OwnerReference{*owner})
		}
		cert.Object["spec"] = map[string]any{
			"secretName": secret, "dnsNames": []any{host},
			"issuerRef": map[string]any{"name": issuer, "kind": "ClusterIssuer", "group": "cert-manager.io"},
		}
		Expect(k8sClient.Create(ctx, cert)).To(Succeed())
		status := map[string]any{}
		if failedAttempts > 0 {
			status["failedIssuanceAttempts"] = failedAttempts
			status["lastFailureTime"] = time.Now().UTC().Format(time.RFC3339)
			status["conditions"] = []any{map[string]any{
				"type": "Issuing", "status": "False", "reason": "Failed", "observedGeneration": cert.GetGeneration(),
				"lastTransitionTime": time.Now().UTC().Format(time.RFC3339),
				"message":            "The certificate request has failed to complete and will be retried",
			}}
		} else {
			status["conditions"] = []any{map[string]any{
				"type": "Issuing", "status": "True", "reason": "Issuing", "observedGeneration": cert.GetGeneration(),
				"lastTransitionTime": time.Now().UTC().Format(time.RFC3339),
				"message":            "Issuing certificate as Secret does not exist",
			}}
		}
		cert.Object["status"] = status
		Expect(k8sClient.Status().Update(ctx, cert)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			_ = k8sClient.Delete(ctx, cert)
		})
		return cert
	}

	readCert := func(ctx SpecContext, secret string) (*unstructured.Unstructured, error) {
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		return cert, k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: secret}, cert)
	}

	It("deletes stuck Certificates once on serving, redirect, and wildcard Ingresses and preserves safety invariants", func(ctx SpecContext) {
		const (
			appName  = "cert-retry-app"
			platform = "cert-retry-app.onbex.co"
			serving  = "api.retry.example"
			inflight = "fresh.retry.example"
			issued   = "live.retry.example"
			expired  = "expired.retry.example"
			foreign  = "foreign.retry.example"
			redirect = "www.retry.example"
			wildcard = "*.wild.retry.example"
		)
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: appName, Namespace: namespace},
			Spec: appv1alpha1.AppSpec{
				Image:         "ghcr.io/example/app:v1",
				Port:          3000,
				HostRedirects: map[string]string{redirect: serving},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) {
			for _, name := range []string{appName, hostRedirectIngressName(appName), wildcardIngressName(appName)} {
				_ = k8sClient.Delete(ctx, &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}})
			}
			_ = k8sClient.Delete(ctx, app)
		})

		r := &AppReconciler{
			Client: k8sClient, BuildClient: k8sClient, Scheme: k8sClient.Scheme(),
			BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", WildcardClusterIssuer: "letsencrypt-dns01",
		}
		hosts := []string{platform, serving, inflight, issued, expired, foreign, redirect, wildcard}
		Expect(r.reconcileIngress(ctx, app, hosts, appName, 3000, nil)).To(Succeed())

		var servingIng, redirectIng, wildIng networkingv1.Ingress
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: appName}, &servingIng)).To(Succeed())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: hostRedirectIngressName(appName)}, &redirectIng)).To(Succeed())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: wildcardIngressName(appName)}, &wildIng)).To(Succeed())

		ingRef := func(ing *networkingv1.Ingress) *metav1.OwnerReference {
			return metav1.NewControllerRef(ing, networkingv1.SchemeGroupVersion.WithKind("Ingress"))
		}
		appRef := metav1.NewControllerRef(app, appv1alpha1.SchemeGroupVersion.WithKind("App"))

		servingSecret := appv1alpha1.TLSSecretName(appName, false, serving)
		inflightSecret := appv1alpha1.TLSSecretName(appName, false, inflight)
		issuedSecret := appv1alpha1.TLSSecretName(appName, false, issued)
		expiredSecret := appv1alpha1.TLSSecretName(appName, false, expired)
		foreignSecret := appv1alpha1.TLSSecretName(appName, false, foreign)
		redirectSecret := appv1alpha1.TLSSecretName(appName, false, redirect)
		wildcardSecret := appv1alpha1.TLSSecretName(appName, false, wildcard)

		// Create Certificates: serving (stuck, controlled by Ingress), redirect (stuck,
		// taken over by App), wildcard (stuck, controlled by wildcard Ingress),
		// inflight (0 failures), issued and expired (stuck renewal, the
		// certificate in the TLS Secret still good or past its end date), and
		// foreign (unowned).
		initial := []*unstructured.Unstructured{
			createCert(ctx, ingRef(&servingIng), servingSecret, serving, "letsencrypt-prod", 2),
			createCert(ctx, appRef, redirectSecret, redirect, "google-trust-services", 1),
			createCert(ctx, ingRef(&wildIng), wildcardSecret, wildcard, "letsencrypt-dns01", 3),
			createCert(ctx, ingRef(&servingIng), inflightSecret, inflight, "letsencrypt-prod", 0),
			createCert(ctx, ingRef(&servingIng), issuedSecret, issued, "letsencrypt-prod", 2),
			createCert(ctx, ingRef(&servingIng), expiredSecret, expired, "letsencrypt-prod", 2),
			createCert(ctx, nil, foreignSecret, foreign, "letsencrypt-prod", 2),
		}
		var newest time.Time
		for _, cert := range initial {
			if created := cert.GetCreationTimestamp().Time; created.After(newest) {
				newest = created
			}
		}

		for _, held := range []struct {
			secret, host string
			end          time.Time
		}{
			{issuedSecret, issued, time.Now().Add(time.Hour)},
			{expiredSecret, expired, time.Now().Add(-time.Hour)},
		} {
			_, tlsCrt := issuedChain(GinkgoTB(), []string{held.host}, held.end)
			tlsSec := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: held.secret, Namespace: namespace},
				Data:       map[string][]byte{corev1.TLSCertKey: tlsCrt, corev1.TLSPrivateKeyKey: []byte("key")},
			}
			Expect(k8sClient.Create(ctx, tlsSec)).To(Succeed())
			DeferCleanup(func(ctx SpecContext) { _ = k8sClient.Delete(ctx, tlsSec) })
		}

		// Wait until the wall clock advances past the newest initial Certificate's
		// 1-second CreationTimestamp so retryAt is strictly newer than every initial
		// Certificate and <= any Certificate recreated after deletion. The six creates
		// can straddle a second boundary, so waiting on the first one alone left a
		// later Certificate in retryAt's own second, and it was not retried.
		Eventually(func() bool {
			return time.Now().UTC().Truncate(time.Second).After(newest)
		}, 3*time.Second, 50*time.Millisecond).Should(BeTrue())
		retryAt := time.Now().UTC().Truncate(time.Second)

		for _, h := range []string{serving, inflight, issued, expired, foreign, redirect, wildcard} {
			stamped, err := appv1alpha1.StampCertRetryRequest(app, h, retryAt, hosts)
			Expect(err).NotTo(HaveOccurred())
			Expect(stamped).To(BeTrue())
		}
		Expect(r.reconcileIngress(ctx, app, hosts, appName, 3000, nil)).To(Succeed())

		By("deleting stuck Certificates, unissued or expired, on serving, redirect (taken over), and wildcard Ingresses")
		for _, sec := range []string{servingSecret, expiredSecret, redirectSecret, wildcardSecret} {
			_, err := readCert(ctx, sec)
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "expected stuck Certificate %s to be deleted", sec)
		}

		By("preserving in-flight first attempt, already-issued TLS Secret, and foreign Certificates")
		_, err := readCert(ctx, inflightSecret)
		Expect(err).NotTo(HaveOccurred(), "in-flight Certificate with 0 failures must never be deleted")
		_, err = readCert(ctx, issuedSecret)
		Expect(err).NotTo(HaveOccurred(), "Certificate with an issued TLS Secret must never be deleted")
		_, err = readCert(ctx, foreignSecret)
		Expect(err).NotTo(HaveOccurred(), "foreign Certificate not owned by Ingress/App must never be deleted")

		By("not deleting a recreated Certificate whose creationTimestamp is at or after retryAt")
		recreated := createCert(ctx, ingRef(&servingIng), servingSecret, serving, "letsencrypt-prod", 1)
		Expect(recreated.GetCreationTimestamp().Time).To(BeTemporally(">=", retryAt))
		Expect(r.reconcileIngress(ctx, app, hosts, appName, 3000, nil)).To(Succeed())
		after, err := readCert(ctx, servingSecret)
		Expect(err).NotTo(HaveOccurred(), "same retry timestamp must not loop-delete recreated Certificate")
		Expect(after.GetUID()).To(Equal(recreated.GetUID()))
	})
})
