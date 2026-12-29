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
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// wildcardTLSSyncInterval is how often a public datastore compares its copy
// with the platform's wildcard. Nothing watches the source Secret, and
// cert-manager renews it with a third of its life left, so an hour is early.
const wildcardTLSSyncInterval = time.Hour

// errWildcardUnavailable: the platform's wildcard cannot be served for this
// datastore now (not issued yet, expired, or not covering its hosts). It is a
// wait, not a fault of the datastore's.
var errWildcardUnavailable = errors.New("the platform's wildcard certificate is not available")

// wildcardTLS copies one platform wildcard (*.db.bex.co or *.kv.bex.co,
// deploy/gitops/charts/datastore-wildcard-tls) into public datastores'
// namespaces, so that creating a datastore orders no certificate (w4/m357,
// docs/ADR009 § Publicly trusted server certificates).
//
// Every copy carries the private key for every customer's host of that kind.
// It is off until BEX_DB_WILDCARD_TLS_SECRET or BEX_KV_WILDCARD_TLS_SECRET
// names a source.
type wildcardTLS struct {
	secrets client.Client
	scheme  *runtime.Scheme
	source  client.ObjectKey
	// uidLabel marks a Secret as its datastore's own, by the datastore's UID.
	uidLabel string
	// labels are the copy's others.
	labels map[string]string
	// roots is the trust pool (nil: the system's).
	roots *x509.CertPool
	now   time.Time
}

// copyTo brings owner's Secret name to the wildcard's key pair. An existing
// Secret is replaced only if uidLabel says it is this lifetime's.
//
// A certificate issued to this datastore alone is kept until half its life is
// gone (ownCertificateStands). retire then deletes its cert-manager
// Certificate, before the write: cert-manager would see a Secret that no
// longer matches and order a new certificate over it.
func (w wildcardTLS) copyTo(ctx context.Context, owner client.Object, name string, hosts []string, retire func(context.Context) error) error {
	own := &corev1.Secret{}
	own.Name, own.Namespace = name, owner.GetNamespace()
	if err := w.secrets.Get(ctx, client.ObjectKeyFromObject(own), own); client.IgnoreNotFound(err) != nil {
		return err
	} else if err == nil && own.Labels[w.uidLabel] != string(owner.GetUID()) {
		return fmt.Errorf("refusing to replace Secret %s/%s of another lifetime", own.Namespace, own.Name)
	} else if err == nil && ownCertificateStands(own, hosts, w.roots, w.now) {
		return nil
	}
	source := &corev1.Secret{}
	if err := w.secrets.Get(ctx, w.source, source); err != nil {
		return fmt.Errorf("%w: %w", errWildcardUnavailable, err)
	}
	if _, missing, err := verifyPublicCertificate(source, hosts, w.roots, w.now); err != nil {
		return fmt.Errorf("%w: %w", errWildcardUnavailable, err)
	} else if len(missing) > 0 {
		return fmt.Errorf("%w: it does not name %s", errWildcardUnavailable, strings.Join(missing, ", "))
	}
	if err := retire(ctx); err != nil {
		return err
	}
	_, err := controllerutil.CreateOrUpdate(ctx, w.secrets, own, func() error {
		// What cert-manager wrote about the certificate this replaces.
		maps.DeleteFunc(own.Annotations, func(key, _ string) bool { return strings.HasPrefix(key, "cert-manager.io/") })
		if own.Labels == nil {
			own.Labels = map[string]string{}
		}
		maps.Copy(own.Labels, w.labels)
		own.Labels[w.uidLabel] = string(owner.GetUID())
		own.Type = corev1.SecretTypeTLS
		own.Data = map[string][]byte{
			corev1.TLSCertKey:       source.Data[corev1.TLSCertKey],
			corev1.TLSPrivateKeyKey: source.Data[corev1.TLSPrivateKeyKey],
		}
		own.OwnerReferences = nil
		return controllerutil.SetControllerReference(owner, own, w.scheme)
	})
	return err
}

// ownCertificateStands reports whether secret still serves a certificate
// issued to this datastore alone, in the first half of its life. PgBouncer
// reads its certificate only at start, so replacing one rolls the pooler, and
// waiting until cert-manager would soon renew (at two thirds) makes the move
// to the wildcard take a renewal's place instead of adding a roll.
func ownCertificateStands(secret *corev1.Secret, hosts []string, roots *x509.CertPool, now time.Time) bool {
	chains, missing, err := verifyPublicCertificate(secret, hosts, roots, now)
	if err != nil || len(missing) > 0 || namesWildcard(chains[0][0]) {
		return false
	}
	leaf := chains[0][0]
	return now.Before(leaf.NotBefore.Add(leaf.NotAfter.Sub(leaf.NotBefore) / 2))
}

func namesWildcard(cert *x509.Certificate) bool {
	return slices.ContainsFunc(cert.DNSNames, func(name string) bool { return strings.HasPrefix(name, "*.") })
}

// holdsWildcardTLS reports whether the Secret at key is a copy of a wildcard,
// expired or not. An absent Secret is not.
func holdsWildcardTLS(ctx context.Context, secrets client.Client, key client.ObjectKey) (*corev1.Secret, bool, error) {
	secret := &corev1.Secret{}
	if err := secrets.Get(ctx, key, secret); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	chain, err := certificateChain(secret)
	return secret, err == nil && namesWildcard(chain[0]), nil
}
