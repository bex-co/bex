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
	"crypto/x509"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The test CA lives a day either side of publicTLSNow, so the certificates
// here live hours: one issued to a single datastore reaches half its life at
// ownHalfLife, and the wildcard outlives it.
const (
	ownLife     = 5 * time.Hour
	ownHalfLife = 2 * time.Hour
)

var wildcardSource = client.ObjectKey{Namespace: "traefik", Name: "db-wildcard-tls"}

func wildcardSecret(key client.ObjectKey, tlsCrt []byte) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace},
		Type:       corev1.SecretTypeTLS,
		Data:       map[string][]byte{corev1.TLSCertKey: tlsCrt, corev1.TLSPrivateKeyKey: []byte("wildcard-key")},
	}
}

// publish plays cert-manager on the platform's own wildcard: created, or
// renewed in place.
func (h *publicTLSHarness) publish(tlsCrt []byte) {
	h.t.Helper()
	secret := wildcardSecret(wildcardSource, tlsCrt)
	err := h.cl.Create(h.ctx, secret)
	if apierrors.IsAlreadyExists(err) {
		err = h.cl.Update(h.ctx, secret)
	}
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *publicTLSHarness) at(after time.Duration) {
	h.r.Now = func() time.Time { return publicTLSNow.Add(after) }
}

func (h *publicTLSHarness) servedSecret() *corev1.Secret {
	h.t.Helper()
	secret := &corev1.Secret{}
	if err := h.cl.Get(h.ctx, client.ObjectKey{Namespace: "default", Name: "dpg-orders-public-tls"}, secret); err != nil {
		h.t.Fatal(err)
	}
	return secret
}

// requireServes: the Database's Secret holds tlsCrt and the Cluster names it.
func (h *publicTLSHarness) requireServes(tlsCrt []byte) {
	h.t.Helper()
	if !bytes.Equal(h.servedSecret().Data[corev1.TLSCertKey], tlsCrt) {
		h.t.Fatal("the Database's Secret does not hold the expected certificate")
	}
	if got := clusterCertificates(h.cluster())["serverTLSSecret"]; got != "dpg-orders-public-tls" {
		h.t.Fatalf("serverTLSSecret = %v, want the Database's Secret", got)
	}
}

func (h *publicTLSHarness) requireNoCertificate() {
	h.t.Helper()
	if _, err := h.certificate(); !apierrors.IsNotFound(err) {
		h.t.Fatalf("a certificate is ordered for this Database (err=%v)", err)
	}
}

// newWildcardHarness has the wildcard configured but not issued yet. issue
// signs platform wildcards, and issueOwn certificates for one Database, each
// under a root of its own.
func newWildcardHarness(t *testing.T) (h *publicTLSHarness, issue, issueOwn func([]string) []byte) {
	t.Helper()
	root, issue := testIssuer(t, publicTLSNow.Add(20*time.Hour))
	ownRoot, issueOwn := testIssuer(t, publicTLSNow.Add(ownLife))
	roots := publicTLSRoots(root)
	roots.AddCert(ownRoot)
	h = newPublicTLSHarness(t, "letsencrypt-prod", roots)
	h.r.WildcardTLSSecret = wildcardSource
	return h, issue, issueOwn
}

// serveOwn drives the Database to serve a certificate issued to it alone, as
// before the wildcard was configured.
func (h *publicTLSHarness) serveOwn(tlsCrt []byte) {
	h.t.Helper()
	source := h.r.WildcardTLSSecret
	h.r.WildcardTLSSecret = client.ObjectKey{}
	h.servePubliclyTrusted(tlsCrt)
	h.r.WildcardTLSSecret = source
}

var dbWildcard = []string{"*.db.example"}

// TestPublicDatabaseServesTheWildcard: a new public Database orders nothing,
// serves a copy of the wildcard, follows its renewal, and gives it back.
func TestPublicDatabaseServesTheWildcard(t *testing.T) {
	h, issue, _ := newWildcardHarness(t)
	// No issuer is needed any more.
	h.r.PublicCertIssuer = ""
	first, renewed := issue(dbWildcard), issue(dbWildcard)
	h.publish(first)

	h.reconcile()
	h.requireNoCertificate()
	h.requireServes(first)
	secret := h.servedSecret()
	_, reload := secret.Labels[cnpgReloadLabel]
	if !reload || secret.Labels[labelDatabaseUID] != "uid-orders" || !metav1.IsControlledBy(secret, h.database()) ||
		secret.Type != corev1.SecretTypeTLS || string(secret.Data[corev1.TLSPrivateKeyKey]) != "wildcard-key" {
		t.Fatalf("copy = %+v, want the wildcard's key pair, labeled for CNPG and this Database", secret.ObjectMeta)
	}
	h.cnpgObserves("dpg-orders-public-tls")
	if res := h.reconcile(); res.RequeueAfter == 0 || res.RequeueAfter > wildcardTLSSyncInterval {
		t.Fatalf("requeue = %v: nothing watches the source, so a renewal needs the next look", res.RequeueAfter)
	}
	h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")
	if state := h.prepare(); !state.wired || state.requeue != wildcardTLSSyncInterval {
		t.Fatalf("settled state = %+v, want wired and looking again in %v", state, wildcardTLSSyncInterval)
	}

	h.publish(renewed)
	h.reconcile()
	h.requireServes(renewed)
	h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")

	h.requireWithdrawn()
	if err := h.cl.Get(h.ctx, wildcardSource, &corev1.Secret{}); err != nil {
		t.Fatalf("withdrawing one Database's copy touched the platform's wildcard: %v", err)
	}
}

// TestDeletingPublicDatabaseRemovesItsWildcardCopy: also when the pass that
// wrote the copy never got to record externalCertificate.
func TestDeletingPublicDatabaseRemovesItsWildcardCopy(t *testing.T) {
	h, issue, _ := newWildcardHarness(t)
	h.r.PublicCertIssuer = ""
	h.publish(issue(dbWildcard))
	h.reconcile()
	db := h.database()
	db.Status.ExternalCertificate = ""
	if err := h.cl.Status().Update(h.ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := h.cl.Delete(h.ctx, db); err != nil {
		t.Fatal(err)
	}
	h.reconcile() // deletes the Cluster
	h.reconcile() // Cluster gone: the copy goes
	h.requireSecrets(false)
}

// TestPublicDatabaseMovesToTheWildcardAtHalfLife: a Database serving its own
// certificate keeps it, and its Certificate, until half its life is gone. Then
// the Certificate goes and the Secret is replaced, with the Cluster wired
// throughout.
func TestPublicDatabaseMovesToTheWildcardAtHalfLife(t *testing.T) {
	h, issue, issueOwn := newWildcardHarness(t)
	own, wildcard := issueOwn(publicNames), issue(dbWildcard)
	h.serveOwn(own)
	secret := h.servedSecret()
	secret.Annotations = map[string]string{"cert-manager.io/certificate-name": secret.Name, "example.com/kept": "yes"}
	if err := h.cl.Update(h.ctx, secret); err != nil {
		t.Fatal(err)
	}
	caOf := func() []byte {
		ca := &corev1.Secret{}
		if err := h.cl.Get(h.ctx, client.ObjectKey{Namespace: "default", Name: "dpg-orders-public-ca"}, ca); err != nil {
			t.Fatal(err)
		}
		return ca.Data["ca.crt"]
	}
	ownCA, rolled := caOf(), h.poolerCertificateDigest()

	h.publish(wildcard)
	for _, after := range []time.Duration{0, ownHalfLife - time.Minute} {
		h.at(after)
		h.reconcile()
		h.requireServes(own)
		if _, err := h.certificate(); err != nil {
			t.Fatalf("the Certificate went while its certificate is served: %v", err)
		}
		if got := h.poolerCertificateDigest(); got != rolled {
			t.Fatal("the pooler rolls although its certificate is kept")
		}
	}

	h.at(ownHalfLife)
	h.reconcile()
	h.requireNoCertificate()
	h.requireServes(wildcard)
	h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")
	if got := h.servedSecret().Annotations; len(got) != 1 || got["example.com/kept"] != "yes" {
		t.Fatalf("annotations = %v, want cert-manager's gone and the rest kept", got)
	}
	if bytes.Equal(caOf(), ownCA) {
		t.Fatal("serverCASecret still anchors the replaced certificate, so replicas would refuse the wildcard")
	}
	if got := h.poolerCertificateDigest(); got == rolled {
		t.Fatal("PgBouncer stays on the replaced certificate")
	}
}

// TestNewHostMovesDatabaseToTheWildcard: a host the Database's own certificate
// lacks would once have ordered a new one; the wildcard names it already.
func TestNewHostMovesDatabaseToTheWildcard(t *testing.T) {
	h, issue, issueOwn := newWildcardHarness(t)
	db := h.database()
	db.Spec.Pooler = false
	if err := h.cl.Update(h.ctx, db); err != nil {
		t.Fatal(err)
	}
	h.serveOwn(issueOwn(publicNames[:1]))
	wildcard := issue(dbWildcard)
	h.publish(wildcard)

	db = h.database()
	db.Spec.Pooler = true
	if err := h.cl.Update(h.ctx, db); err != nil {
		t.Fatal(err)
	}
	h.reconcile()
	h.requireNoCertificate()
	h.requireServes(wildcard)
	h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")
}

// TestUnusableWildcardOrdersNothingAndTakesNothingAway: whatever is wrong with
// the source, a new Database waits as pending on CNPG's certificate and orders
// none of its own, and one that serves a certificate goes on serving it.
func TestUnusableWildcardOrdersNothingAndTakesNothingAway(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source func(t *testing.T, issue func([]string) []byte) []byte
	}{
		{"not issued yet", func(*testing.T, func([]string) []byte) []byte { return nil }},
		{"for another domain", func(_ *testing.T, issue func([]string) []byte) []byte { return issue([]string{"*.kv.example"}) }},
		{"without the pooler's host", func(_ *testing.T, issue func([]string) []byte) []byte { return issue(publicNames[:1]) }},
		{"from an untrusted issuer", func(t *testing.T, _ func([]string) []byte) []byte {
			_, tlsCrt := issuedChain(t, dbWildcard, publicTLSNow.Add(20*time.Hour))
			return tlsCrt
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, issue, _ := newWildcardHarness(t)
			if tlsCrt := tc.source(t, issue); tlsCrt != nil {
				h.publish(tlsCrt)
			}
			if res := h.reconcile(); res.RequeueAfter == 0 || res.RequeueAfter > publicTLSPendingRequeue {
				t.Fatalf("requeue = %v, want <= %v", res.RequeueAfter, publicTLSPendingRequeue)
			}
			h.requireNoCertificate()
			if certs := clusterCertificates(h.cluster()); certs["serverTLSSecret"] != nil || certs["serverAltDNSNames"] == nil {
				t.Fatalf("cluster certificates = %v, want CNPG's own", certs)
			}
			h.requireStatus(appv1alpha1.DBExternalCertificatePending, appv1alpha1.ReasonPublicCertificateIssuing)

			h, issue, issueOwn := newWildcardHarness(t)
			own := issueOwn(publicNames)
			h.serveOwn(own)
			if tlsCrt := tc.source(t, issue); tlsCrt != nil {
				h.publish(tlsCrt)
			}
			h.at(ownHalfLife)
			h.reconcile()
			h.requireServes(own)
			h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")
			if _, err := h.certificate(); err != nil {
				t.Fatalf("the Certificate that still renews what is served went: %v", err)
			}
		})
	}
}

// TestServedWildcardCopyOutlivesItsSource: a source that disappears takes no
// certificate from a Database, until the copy itself expires.
func TestServedWildcardCopyOutlivesItsSource(t *testing.T) {
	h, issue, _ := newWildcardHarness(t)
	wildcard := issue(dbWildcard)
	h.publish(wildcard)
	h.reconcile()
	h.cnpgObserves("dpg-orders-public-tls")
	if err := h.cl.Delete(h.ctx, wildcardSecret(wildcardSource, nil)); err != nil {
		t.Fatal(err)
	}
	h.reconcile()
	h.requireServes(wildcard)
	h.requireStatus(appv1alpha1.DBExternalCertificatePubliclyTrusted, "Issued")
	if state := h.prepare(); state.requeue != publicTLSPendingRequeue {
		t.Fatalf("requeue = %v without a source, want %v", state.requeue, publicTLSPendingRequeue)
	}

	h.at(21 * time.Hour)
	h.reconcile()
	if certs := clusterCertificates(h.cluster()); certs["serverTLSSecret"] != nil {
		t.Fatalf("an expired copy stays served: %v", certs)
	}
	h.requireStatus(appv1alpha1.DBExternalCertificatePending, "CertificateUntrusted")
}

// TestWildcardLeavesForeignSecretAlone: a same-named Secret of a previous
// lifetime is neither replaced nor served.
func TestWildcardLeavesForeignSecretAlone(t *testing.T) {
	h, issue, _ := newWildcardHarness(t)
	h.publish(issue(dbWildcard))
	foreign := wildcardSecret(client.ObjectKey{Namespace: "default", Name: "dpg-orders-public-tls"}, []byte("theirs"))
	foreign.Labels = map[string]string{labelDatabaseUID: "uid-previous-lifetime"}
	if err := h.cl.Create(h.ctx, foreign); err != nil {
		t.Fatal(err)
	}
	h.reconcile()
	if got := h.servedSecret(); string(got.Data[corev1.TLSCertKey]) != "theirs" || got.Labels[labelDatabaseUID] != "uid-previous-lifetime" {
		t.Fatalf("a previous lifetime's Secret was replaced: %+v", got.ObjectMeta)
	}
	if certs := clusterCertificates(h.cluster()); certs["serverTLSSecret"] != nil {
		t.Fatalf("a foreign Secret was wired into CNPG: %v", certs)
	}
	h.requireStatus(appv1alpha1.DBExternalCertificatePending, "CertificateFailed")
}

type wildcardStore struct {
	t   *testing.T
	ctx context.Context
	r   *KeyValueReconciler
	req ctrl.Request
}

var (
	kvWildcardSource = client.ObjectKey{Namespace: "traefik", Name: "kv-wildcard-tls"}
	storeTLSKey      = client.ObjectKey{Namespace: defaultAppsNamespace, Name: "red-cache-kv-tls"}
)

// newWildcardStore is a public Key Value with the wildcard configured. Its
// Secrets live behind their own client, as in production.
func newWildcardStore(t *testing.T, roots *x509.CertPool, objects ...client.Object) *wildcardStore {
	t.Helper()
	scheme := keyValueBackupTestScheme(t)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-cache", Namespace: defaultAppsNamespace, UID: "kv-current"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(kv).WithObjects(kv).Build()
	secrets := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	return &wildcardStore{
		t: t, ctx: context.Background(), req: ctrl.Request{NamespacedName: client.ObjectKeyFromObject(kv)},
		r: &KeyValueReconciler{
			Client: cl, APIReader: cl, SecretClient: secrets, Scheme: scheme, KvDomain: "kv.example",
			WildcardTLSSecret: kvWildcardSource, PublicCertRoots: roots, Now: func() time.Time { return publicTLSNow },
		},
	}
}

func (s *wildcardStore) reconcile() {
	s.t.Helper()
	if _, err := s.r.Reconcile(s.ctx, s.req); err != nil {
		s.t.Fatalf("reconcile: %v", err)
	}
}

func (s *wildcardStore) store() *appv1alpha1.KeyValue {
	s.t.Helper()
	kv := &appv1alpha1.KeyValue{}
	if err := s.r.Get(s.ctx, s.req.NamespacedName, kv); err != nil {
		s.t.Fatal(err)
	}
	return kv
}

func (s *wildcardStore) setPublic(public bool) {
	s.t.Helper()
	kv := s.store()
	kv.Spec.Public = public
	if err := s.r.Update(s.ctx, kv); err != nil {
		s.t.Fatal(err)
	}
	s.reconcile()
}

// certificate is the store's own cert-manager Certificate, nil without one.
func (s *wildcardStore) certificate() *unstructured.Unstructured {
	s.t.Helper()
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certManagerCertificateGVK)
	if err := s.r.Get(s.ctx, storeTLSKey, cert); apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		s.t.Fatal(err)
	}
	return cert
}

// requireHolds: the store's Secret holds tlsCrt; nil is no Secret at all.
func (s *wildcardStore) requireHolds(tlsCrt []byte) {
	s.t.Helper()
	secret := &corev1.Secret{}
	err := s.r.SecretClient.Get(s.ctx, storeTLSKey, secret)
	if tlsCrt == nil {
		if !apierrors.IsNotFound(err) {
			s.t.Fatalf("the store has a TLS Secret (err=%v)", err)
		}
		return
	}
	if err != nil {
		s.t.Fatal(err)
	}
	if !bytes.Equal(secret.Data[corev1.TLSCertKey], tlsCrt) || secret.Labels[execution.LabelKeyValueUID] != "kv-current" {
		s.t.Fatalf("the store's Secret is not the expected certificate: %+v", secret.ObjectMeta)
	}
}

func (s *wildcardStore) requireReason(want string) {
	s.t.Helper()
	c := apimeta.FindStatusCondition(s.store().Status.Conditions, appv1alpha1.ConditionPublicCertificateReady)
	if c == nil || c.Reason != want {
		s.t.Fatalf("condition = %+v, want reason %s", c, want)
	}
}

// TestPublicKeyValueServesTheWildcard: a new public store orders nothing, with
// no issuer configured, follows a renewal, and holds the key that covers every
// store's host only while it is public.
func TestPublicKeyValueServesTheWildcard(t *testing.T) {
	root, issue := testIssuer(t, publicTLSNow.Add(20*time.Hour))
	first, renewed := issue([]string{"*.kv.example"}), issue([]string{"*.kv.example"})
	s := newWildcardStore(t, publicTLSRoots(root))

	// Before the wildcard is issued the store waits, and nothing fails.
	s.reconcile()
	s.requireHolds(nil)
	s.requireReason(appv1alpha1.ReasonPublicCertificateIssuing)

	source := wildcardSecret(kvWildcardSource, first)
	if err := s.r.SecretClient.Create(s.ctx, source); err != nil {
		t.Fatal(err)
	}
	s.reconcile()
	s.requireHolds(first)
	s.requireReason("ListenerStarting")

	source.Data[corev1.TLSCertKey] = renewed
	if err := s.r.SecretClient.Update(s.ctx, source); err != nil {
		t.Fatal(err)
	}
	s.reconcile()
	s.requireHolds(renewed)

	s.setPublic(false)
	s.requireHolds(nil)
	s.setPublic(true)
	s.requireHolds(renewed)
	if s.certificate() != nil {
		t.Fatal("the store ordered a certificate")
	}

	if err := s.r.Delete(s.ctx, s.store()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		s.reconcile()
	}
	s.requireHolds(nil)
	if err := s.r.SecretClient.Get(s.ctx, kvWildcardSource, &corev1.Secret{}); err != nil {
		t.Fatalf("deleting one store touched the platform's wildcard: %v", err)
	}
}

// TestKeyValueMovesToTheWildcardAtHalfLife: a store that serves its own
// certificate keeps it, and its Certificate, until half its life is gone.
func TestKeyValueMovesToTheWildcardAtHalfLife(t *testing.T) {
	root, issue := testIssuer(t, publicTLSNow.Add(20*time.Hour))
	ownRoot, issueOwn := testIssuer(t, publicTLSNow.Add(ownLife))
	roots := publicTLSRoots(root)
	roots.AddCert(ownRoot)
	own, wildcard := issueOwn([]string{"red-cache.kv.example"}), issue([]string{"*.kv.example"})
	s := newWildcardStore(t, roots, wildcardSecret(kvWildcardSource, wildcard))
	s.r.WildcardTLSSecret, s.r.ClusterIssuer = client.ObjectKey{}, "letsencrypt-prod"
	s.reconcile()
	cert := s.certificate()
	if cert == nil {
		t.Fatal("no Certificate without the wildcard")
	}
	// The fake server assigns no UID, which a real one always does.
	cert.SetUID("certificate-current")
	if err := s.r.Update(s.ctx, cert); err != nil {
		t.Fatal(err)
	}
	issued := wildcardSecret(storeTLSKey, own)
	issued.Labels = map[string]string{execution.LabelKeyValueUID: "kv-current"}
	if err := s.r.SecretClient.Create(s.ctx, issued); err != nil {
		t.Fatal(err)
	}

	s.r.WildcardTLSSecret = kvWildcardSource
	s.reconcile()
	s.requireHolds(own)
	if s.certificate() == nil {
		t.Fatal("the Certificate went while its certificate is served")
	}
	s.r.Now = func() time.Time { return publicTLSNow.Add(ownHalfLife) }
	s.reconcile()
	s.requireHolds(wildcard)
	if s.certificate() != nil {
		t.Fatal("the Certificate outlived the certificate it issued, so cert-manager would order a new one")
	}
}

// TestPrivateKeyValueKeepsItsOwnIssuedSecret: only the wildcard's copy goes
// when a store turns private; its own certificate stays for a later enable.
func TestPrivateKeyValueKeepsItsOwnIssuedSecret(t *testing.T) {
	root, tlsCrt := issuedChain(t, []string{"red-cache.kv.example"}, publicTLSNow.Add(ownLife))
	own := wildcardSecret(storeTLSKey, tlsCrt)
	own.Labels = map[string]string{execution.LabelKeyValueUID: "kv-current"}
	s := newWildcardStore(t, publicTLSRoots(root), own)
	s.setPublic(false)
	s.requireHolds(tlsCrt)
}
