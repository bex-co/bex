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
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// platformWildcardCovers reports whether host is a single DNS label directly
// under BEX_BASE_DOMAIN: the names the platform's `*.<base>` certificate in
// Traefik's default TLSStore serves (ADR093). Such a host orders no
// certificate of its own (w4/650): Let's Encrypt allows 50 new certificates
// per registered domain per week, and a per-host order for every new
// service's `<slug>.onbex.co` used that budget up. A deeper name, which the
// wildcard does not match, and every custom domain keep their per-host
// HTTP-01 certificate (ADR005).
func (r *AppReconciler) platformWildcardCovers(host string) bool {
	if r.BaseDomain == "" {
		return false
	}
	label, ok := strings.CutSuffix(host, "."+r.BaseDomain)
	return ok && label != "" && !strings.ContainsAny(label, ".*")
}

// ingressTLSFor is host's TLS entry. A host the platform wildcard covers
// names no Secret, the shape of the platform-host fallback Ingress
// (config/activator/platform-host-fallback-ingress.yaml): Traefik still mints
// the host's HTTPS router and serves its default certificate, and
// cert-manager's ingress-shim skips the entry instead of ordering one.
func (r *AppReconciler) ingressTLSFor(appName, host string, first bool) networkingv1.IngressTLS {
	entry := networkingv1.IngressTLS{Hosts: []string{host}}
	if !r.platformWildcardCovers(host) {
		entry.SecretName = appv1alpha1.TLSSecretName(appName, first, host)
	}
	return entry
}

// settleIngressTLS finishes an App Ingress's TLS once its hosts are
// appended: an Ingress none of whose entries names a Secret drops the
// cert-manager issuer, so ingress-shim leaves it alone (w4/650), and usable
// certificate references go first (prioritizeIngressTLS).
func (r *AppReconciler) settleIngressTLS(ctx context.Context, ing *networkingv1.Ingress) error {
	if len(ingressTLSSecretNames(ing)) == 0 {
		delete(ing.Annotations, certManagerClusterIssuerAnnotation)
	}
	return r.prioritizeIngressTLS(ctx, ing)
}

// ingressTLSSecretNames is the set of Secrets ing's TLS entries name.
func ingressTLSSecretNames(ing *networkingv1.Ingress) map[string]bool {
	names := map[string]bool{}
	for _, entry := range ing.Spec.TLS {
		if entry.SecretName != "" {
			names[entry.SecretName] = true
		}
	}
	return names
}

// writeAppIngress create-or-updates ing through mutate, then keeps its
// routes' Traefik router keys apart from every other Ingress's
// (separateRouterKeys). ingress-shim deletes the Certificates of TLS entries
// an Ingress drops, but only while the Ingress carries its issuer; when the
// written Ingress has none, those Certificates are deleted here, once, so a
// platform host's old Certificate stops renewing or retrying a rate-limited
// order (w4/650). Its Secret stays until App deletion sweeps the App's TLS
// Secrets. A dropped entry's Certificate the operator took over is deleted
// here too; any host with a newer manual TLS retry request deletes its stuck
// unissued or expired Certificate once so ingress-shim immediately re-issues it
// (retryStalledCertificates, w22/m832); and each remaining host whose CA
// cannot issue it moves to the other ClusterIssuer (settleCertificateIssuers).
func (r *AppReconciler) writeAppIngress(ctx context.Context, app *appv1alpha1.App, ing *networkingv1.Ingress, mutate func() error) error {
	taken, err := r.routerKeysElsewhere(ctx, ing)
	if err != nil {
		return err
	}
	var dropped []string
	if _, err := controllerutil.CreateOrUpdate(ctx, r.Client, ing, func() error {
		previous := ingressTLSSecretNames(ing)
		if err := mutate(); err != nil {
			return err
		}
		separateRouterKeys(ing, taken)
		current := ingressTLSSecretNames(ing)
		for name := range previous {
			if !current[name] {
				dropped = append(dropped, name)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	_, shim := ing.Annotations[certManagerClusterIssuerAnnotation]
	for _, name := range dropped {
		if err := r.deleteDroppedCertificate(ctx, ing, name, !shim && r.ClusterIssuer != ""); err != nil {
			return err
		}
	}
	if err := r.retryStalledCertificates(ctx, app, ing); err != nil {
		return err
	}
	return r.settleCertificateIssuers(ctx, ing)
}

// routerKeysElsewhere is the Traefik router key (v1alpha1.TraefikRouterKey)
// of every path of every Ingress except ing, across all namespaces: Traefik
// keeps one router per key for the whole cluster.
func (r *AppReconciler) routerKeysElsewhere(ctx context.Context, ing *networkingv1.Ingress) (map[string]bool, error) {
	var list networkingv1.IngressList
	if err := r.List(ctx, &list, client.UnsafeDisableDeepCopy); err != nil {
		return nil, fmt.Errorf("list Ingresses for their Traefik router keys: %w", err)
	}
	keys := map[string]bool{}
	for i := range list.Items {
		other := &list.Items[i]
		if other.Namespace == ing.Namespace && other.Name == ing.Name {
			continue
		}
		for _, rule := range other.Spec.Rules {
			if rule.HTTP == nil {
				continue
			}
			for _, path := range rule.HTTP.Paths {
				keys[appv1alpha1.TraefikRouterKey(other.Namespace, other.Name, rule.Host, path.Path)] = true
			}
		}
	}
	return keys, nil
}

// separateRouterKeys writes a second, identical "/" path for each route of
// ing whose router key another Ingress also produces (taken). When two
// Ingresses produce one key, Traefik keeps only the router of the Ingress it
// reads last. That order changes from one configuration rebuild to the next,
// so one of the two hosts answered 404, and which one flipped. Paths that
// share a key inside one Ingress get the key with a hash of their rule
// appended instead. The rule names the exact host, so with the copy the route
// gets a key no other Ingress produces. The copy matches the same requests and
// sends them to the same backend. Each side of a shared key writes its own
// copy, so the result does not depend on which Ingress was written first. A
// route whose key no other Ingress produces keeps its single path and its
// router name.
func separateRouterKeys(ing *networkingv1.Ingress, taken map[string]bool) {
	for i := range ing.Spec.Rules {
		rule := &ing.Spec.Rules[i]
		if rule.HTTP == nil || len(rule.HTTP.Paths) != 1 {
			continue
		}
		path := &rule.HTTP.Paths[0]
		if taken[appv1alpha1.TraefikRouterKey(ing.Namespace, ing.Name, rule.Host, path.Path)] {
			rule.HTTP.Paths = append(rule.HTTP.Paths, *path.DeepCopy())
		}
	}
}

// deleteDroppedCertificate deletes the Certificate of a TLS entry ing dropped
// when ingress-shim will not: one the operator took over for ing's App
// (settleCertificateIssuer), which ingress-shim never garbage-collects, and,
// when unshimmed (ing carries no issuer), ingress-shim's own that ing
// controls. Never one another Ingress still serves.
func (r *AppReconciler) deleteDroppedCertificate(ctx context.Context, ing *networkingv1.Ingress, name string, unshimmed bool) error {
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certManagerCertificateGVK)
	if err := r.Get(ctx, client.ObjectKey{Namespace: ing.Namespace, Name: name}, cert); err != nil {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return nil
		}
		return fmt.Errorf("read Certificate %s/%s of a dropped TLS entry: %w", ing.Namespace, name, err)
	}
	app := metav1.GetControllerOf(ing)
	ours := app != nil && takenOver(cert, *app)
	if !ours && (!unshimmed || !metav1.IsControlledBy(cert, ing)) {
		return nil
	}
	if err := deleteTolerantly(ctx, r.Client, cert); err != nil {
		return fmt.Errorf("delete Certificate %s/%s of a dropped TLS entry: %w", ing.Namespace, name, err)
	}
	return nil
}

// adoptCertificates hands the Certificates of ing's TLS entries over from
// prior, the Ingress ing replaces, in one update each. Deleting prior would
// otherwise delete them, and ingress-shim looks at ing again only when ing or a
// Certificate it controls changes: ing would have none until cert-manager's
// next resync, 10 hours apart. The Secrets, and orders under way, stay as they
// are. A Certificate prior does not control is left alone.
func (r *AppReconciler) adoptCertificates(ctx context.Context, ing, prior *networkingv1.Ingress) error {
	if err := r.Get(ctx, client.ObjectKeyFromObject(prior), prior); err != nil {
		return client.IgnoreNotFound(err)
	}
	for name := range ingressTLSSecretNames(ing) {
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		if err := r.Get(ctx, client.ObjectKey{Namespace: ing.Namespace, Name: name}, cert); err != nil {
			if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
				continue
			}
			return fmt.Errorf("read Certificate %s/%s to hand it over: %w", ing.Namespace, name, err)
		}
		if !metav1.IsControlledBy(cert, prior) {
			continue
		}
		cert.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(ing, networkingv1.SchemeGroupVersion.WithKind("Ingress"))})
		if err := r.Update(ctx, cert); err != nil {
			return fmt.Errorf("hand Certificate %s/%s over to Ingress %s: %w", ing.Namespace, name, ing.Name, err)
		}
	}
	return nil
}

// issuedTLSSecret returns the Secret namespace/name once it holds non-empty
// tls.crt and tls.key data, nil until then. Reads through buildPlaneClient
// because workspace Secrets are absent from the manager's Secret cache.
func (r *AppReconciler) issuedTLSSecret(ctx context.Context, namespace, name string) (*corev1.Secret, error) {
	secret := &corev1.Secret{}
	err := r.buildPlaneClient().Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, secret)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Ingress TLS Secret %s/%s: %w", namespace, name, err)
	}
	if len(secret.Data[corev1.TLSCertKey]) == 0 || len(secret.Data[corev1.TLSPrivateKeyKey]) == 0 {
		return nil, nil
	}
	return secret, nil
}

// prioritizeIngressTLS puts usable certificate references before missing or
// incomplete ones. Traefik's Kubernetes provider stops collecting certificates
// at the first broken reference in an Ingress; it retains the certificates it
// already read. Keep every reference so ingress-shim still issues each host's
// certificate, and leave host/rule order and Secret names unchanged. An entry
// naming no Secret references nothing (Traefik skips it), so it counts as
// usable, and so does an expired certificate, which Traefik still loads.
func (r *AppReconciler) prioritizeIngressTLS(ctx context.Context, ing *networkingv1.Ingress) error {
	if len(ing.Spec.TLS) < 2 {
		return nil
	}
	var ready, pending []networkingv1.IngressTLS
	for _, entry := range ing.Spec.TLS {
		if entry.SecretName == "" {
			ready = append(ready, entry)
			continue
		}
		secret, err := r.issuedTLSSecret(ctx, ing.Namespace, entry.SecretName)
		if err != nil {
			return err
		}
		if secret != nil {
			ready = append(ready, entry)
		} else {
			pending = append(pending, entry)
		}
	}
	ing.Spec.TLS = append(ready, pending...)
	return nil
}
