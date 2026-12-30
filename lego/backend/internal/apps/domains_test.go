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

package apps

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	schema2 "k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// appWithHosts builds a sample App with spec.hosts set.
func appWithHosts(name string, hosts ...string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Hosts = hosts
	return a
}

// tlsSecret creates a fake TLS Secret as cert-manager would.
func tlsSecret(namespace, name string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Type:       corev1.SecretTypeTLS,
		Data: map[string][]byte{
			"tls.crt": []byte("fake-cert"),
			"tls.key": []byte("fake-key"),
		},
	}
}

// tlsSecretUntil is tlsSecret holding a real certificate that ends at notAfter.
func tlsSecretUntil(t *testing.T, namespace, name string, notAfter time.Time) *corev1.Secret {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: notAfter.AddDate(0, 0, -90), NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}
	secret := tlsSecret(namespace, name)
	secret.Data[corev1.TLSCertKey] = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return secret
}

// --- Service verbs ---

func TestListDomainsEmpty(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if len(domains) != 0 {
		t.Errorf("no spec.hosts => empty list, got %v", domains)
	}
}

func TestListDomainsReturnsHosts(t *testing.T) {
	app := appWithHosts("web", "www.example.com", "api.example.com")
	app.Spec.HostRedirects = map[string]string{"www.example.com": "example.com"}
	svc, _ := newService(nil, app)
	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if len(domains) != 2 {
		t.Fatalf("want 2 domains, got %d", len(domains))
	}
	if domains[0].Name != "www.example.com" || domains[1].Name != "api.example.com" {
		t.Errorf("domain names wrong: %v", domains)
	}
	if domains[0].RedirectForName != "example.com" || domains[1].RedirectForName != "" {
		t.Errorf("redirect targets wrong: %v", domains)
	}
}

func TestGetDomainFoundAndNotFound(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "www.example.com"))

	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain found: %v", err)
	}
	if d.Name != "www.example.com" {
		t.Errorf("name = %q", d.Name)
	}

	if _, err := svc.GetDomain(context.Background(), "web", "nope.example.com"); !errors.Is(err, core.ErrNotFound) || err.Error() != "custom domain not found" {
		t.Errorf("missing domain => \"custom domain not found\" (w4/154), got %v", err)
	}
}

// TestDomainServerNameIsTheDisplayedName covers w4/694: Render's
// customDomain.server.name is the owning service's current name, so after a
// rename both the storeless (spec.hosts) view and the claim view name the
// service by spec.displayName, and an unrenamed service keeps its creation name.
func TestDomainServerNameIsTheDisplayedName(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ displayName, want string }{
		{"", "web"},
		{"web-renamed", "web-renamed"},
	} {
		storeless := appWithHosts("web", "www.example.com")
		storeless.Spec.DisplayName = tc.displayName
		svc, _ := newService(nil, storeless)
		listed, err := svc.ListDomains(ctx, "web")
		if err != nil || len(listed) != 1 || listed[0].ServiceName != tc.want {
			t.Errorf("storeless displayName=%q: ServiceName = %+v err=%v, want %q", tc.displayName, listed, err, tc.want)
		}

		managed := managedApp("web", "srv-1")
		managed.Spec.DisplayName = tc.displayName
		svc, _ = newService(newMemoryDomainClaimStore(), managed)
		svc.DomainTraffic = &recordingDomainTraffic{pointed: false}
		created, err := svc.AddDomain(ctx, "web", "app.example.com")
		if err != nil || created.ServiceName != tc.want {
			t.Errorf("claim displayName=%q: ServiceName = %q err=%v, want %q", tc.displayName, created.ServiceName, err, tc.want)
		}
	}
}

// app.example.com is a deep subdomain — wwwSibling returns "" for it (t002), so
// these generic add tests stay about a single, unpaired host. Paired-add
// behavior gets its own tests below (TestAddDomainAutoPairsSibling etc).
func TestAddDomainAppendsToHosts(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	d, err := svc.AddDomain(context.Background(), "web", "app.example.com")
	if err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if d.Name != "app.example.com" {
		t.Errorf("returned name = %q", d.Name)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 1 || got[0] != "app.example.com" {
		t.Errorf("spec.hosts = %v, want [app.example.com]", got)
	}
}

type recordingDomainTraffic struct {
	pointed        bool
	host, platform string
	calls          int
}

type domainTrafficFunc func(context.Context, string, string) bool

func (f domainTrafficFunc) PointsAtService(ctx context.Context, host, platformHost string) bool {
	return f(ctx, host, platformHost)
}

// memoryDomainClaimStore adds the new durable-claim methods to recordingStore
// without changing legacy managed-App tests, which intentionally exercise the
// old IntentStore fallback. Production's PGStore satisfies the same optional
// interface.
type memoryDomainClaimStore struct {
	recordingStore
	claims map[string]store.Domain
	next   int
	// workspaces maps appID -> owning workspace id for the per-workspace quota
	// counter (round 18); tests populate it alongside the App's tenant label.
	workspaces map[string]string
}

func newMemoryDomainClaimStore() *memoryDomainClaimStore {
	return &memoryDomainClaimStore{claims: map[string]store.Domain{}, workspaces: map[string]string{}}
}

// CountWorkspaceDomainClaims mirrors PGStore's workspace-wide claim count over
// the fake's recorded app->workspace bindings.
func (m *memoryDomainClaimStore) CountWorkspaceDomainClaims(_ context.Context, workspaceID string) (int, error) {
	n := 0
	for _, claim := range m.claims {
		if m.workspaces[claim.AppID] == workspaceID {
			n++
		}
	}
	return n, nil
}

// CountedCustomDomains mirrors PGStore's counting rule over the fake:
// workspaceID's verified claims, less the www/apex partners bex added itself.
func (m *memoryDomainClaimStore) CountedCustomDomains(_ context.Context, before time.Time, workspaceID string) ([]store.CustomDomainUsage, error) {
	usage := store.CustomDomainUsage{WorkspaceID: workspaceID}
	for _, claim := range m.claims {
		if m.workspaces[claim.AppID] == workspaceID && claim.ClaimState == "verified" &&
			claim.RedirectForName == "" && claim.VerifiedAt != nil && !claim.VerifiedAt.After(before) {
			usage.VerifiedAt = append(usage.VerifiedAt, *claim.VerifiedAt)
		}
	}
	if len(usage.VerifiedAt) == 0 {
		return nil, nil
	}
	return []store.CustomDomainUsage{usage}, nil
}

func (m *memoryDomainClaimStore) DomainHostsClaimed(ctx context.Context, hosts []string) ([]string, error) {
	return m.DomainHostsClaimedExcept(ctx, hosts, "")
}

// DomainHostsClaimedExcept mirrors PGStore's predicate over the fake's rows:
// another app's verified claim always counts, its pending claim counts while
// its 48 hours run, and the service's own rows never do.
func (m *memoryDomainClaimStore) DomainHostsClaimedExcept(_ context.Context, hosts []string, exceptAppID string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, h := range hosts {
		if claim, ok := m.claims[h]; ok && claim.AppID != exceptAppID && !seen[h] &&
			(claim.ClaimState == "verified" || !claim.CreatedAt.Before(time.Now().Add(-48*time.Hour))) {
			seen[h] = true
			out = append(out, h)
		}
	}
	more, err := m.recordingStore.DomainHostsClaimedExcept(context.Background(), hosts, exceptAppID)
	if err != nil {
		return nil, err
	}
	for _, h := range more {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out, nil
}

func (m *memoryDomainClaimStore) AddDomainClaim(_ context.Context, appID, host, redirect, partner string) (store.Domain, bool, error) {
	if existing, ok := m.claims[host]; ok {
		if existing.AppID != appID {
			return store.Domain{}, false, store.ErrConflict
		}
		if redirect == "" {
			existing.RedirectForName = ""
			m.claims[host] = existing
		}
		return existing, false, nil
	}
	if other, ok := m.claims[partner]; ok && other.AppID != appID &&
		(other.ClaimState == "verified" || !other.CreatedAt.Before(time.Now().Add(-48*time.Hour))) {
		return store.Domain{}, false, store.ErrConflict
	}
	m.next++
	claim := store.Domain{
		ID: "cdm-test-" + host, AppID: appID, Host: host,
		RedirectForName: redirect, ClaimState: "pending",
		CreatedAt: time.Now().UTC().Add(time.Duration(m.next) * time.Nanosecond),
	}
	m.claims[host] = claim
	return claim, true, nil
}

// DomainOwner mirrors PGStore's: the app whose claim holds host.
func (m *memoryDomainClaimStore) DomainOwner(_ context.Context, host string) (string, bool, error) {
	claim, ok := m.claims[host]
	return claim.AppID, ok, nil
}

func (m *memoryDomainClaimStore) GetDomainClaim(_ context.Context, appID, host string) (store.Domain, error) {
	claim, ok := m.claims[host]
	if !ok || claim.AppID != appID {
		return store.Domain{}, store.ErrNotFound
	}
	return claim, nil
}

func (m *memoryDomainClaimStore) ListDomainClaims(_ context.Context, appID string) ([]store.Domain, error) {
	var out []store.Domain
	for _, claim := range m.claims {
		if claim.AppID == appID {
			out = append(out, claim)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Primary != out[j].Primary {
			return out[i].Primary
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (m *memoryDomainClaimStore) RecordDomainVerificationAttempt(_ context.Context, appID, id string, at time.Time, reason string) error {
	for host, claim := range m.claims {
		if claim.AppID == appID && claim.ID == id && claim.ClaimState == "pending" {
			claim.VerificationAttempts++
			claim.LastVerificationAt = &at
			claim.VerificationReason = reason
			m.claims[host] = claim
		}
	}
	return nil
}

func (m *memoryDomainClaimStore) ListPendingDomainClaims(_ context.Context, limit int) ([]store.Domain, error) {
	var out []store.Domain
	for _, claim := range m.claims {
		if claim.ClaimState == "pending" {
			out = append(out, claim)
		}
	}
	// Same ordering as the PG due list: never-checked first, then
	// least-recently checked, then oldest. (The fake ignores due-backoff:
	// every pending row is always due here.)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].LastVerificationAt, out[j].LastVerificationAt
		if (a == nil) != (b == nil) {
			return a == nil
		}
		if a != nil && !a.Equal(*b) {
			return a.Before(*b)
		}
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// PromoteDomainClaim mirrors PGStore's: a claim that a verified claim of
// another workspace overlaps through a wildcard is store.ErrDomainCovered.
func (m *memoryDomainClaimStore) PromoteDomainClaim(_ context.Context, appID, id string, at time.Time, partner string) (store.Domain, bool, error) {
	for host, claim := range m.claims {
		if claim.AppID != appID || claim.ID != id {
			continue
		}
		if claim.ClaimState == "verified" {
			return claim, false, nil
		}
		if other, ok := m.claims[partner]; ok && other.AppID != appID && other.ClaimState == "verified" {
			return store.Domain{}, false, store.ErrDomainPartnerVerified
		}
		verified := hostClaims{}
		for h, other := range m.claims {
			if other.ClaimState == "verified" {
				verified[h] = hostClaim{claimant: "id:" + other.AppID, workspace: m.workspaces[other.AppID]}
			}
		}
		owner := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{core.LabelAppID: appID}}}
		if verified.coveredElsewhere(owner, m.workspaces[appID], host) {
			return store.Domain{}, false, store.ErrDomainCovered
		}
		claim.ClaimState = "verified"
		claim.VerifiedAt = &at
		claim.VerificationAttempts++
		claim.LastVerificationAt = &at
		claim.VerificationReason = ""
		m.claims[host] = claim
		return claim, true, nil
	}
	return store.Domain{}, false, store.ErrConflict
}

// ForeignWildcardCovers mirrors PGStore's over the fake's app->workspace
// bindings.
func (m *memoryDomainClaimStore) ForeignWildcardCovers(_ context.Context, workspaceID, host string) (bool, error) {
	for h, claim := range m.claims {
		if base, wild := wildcardBase(h); wild && m.workspaces[claim.AppID] != workspaceID && strings.HasSuffix(host, "."+base) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memoryDomainClaimStore) ReplaceDomainClaims(_ context.Context, appID string, declarations []store.DomainDeclaration) ([]store.Domain, error) {
	wanted := map[string]bool{}
	for _, declaration := range declarations {
		wanted[declaration.Host] = true
		claim, _, err := m.AddDomainClaim(context.Background(), appID, declaration.Host, declaration.RedirectForName, "")
		if err != nil {
			return nil, err
		}
		claim.Primary = declaration.Primary
		claim.RedirectForName = declaration.RedirectForName
		m.claims[declaration.Host] = claim
	}
	for host, claim := range m.claims {
		if claim.AppID == appID && !wanted[host] {
			delete(m.claims, host)
		}
	}
	return m.ListDomainClaims(context.Background(), appID)
}

func (m *memoryDomainClaimStore) RemoveDomain(_ context.Context, appID, host string) error {
	for source, claim := range m.claims {
		if claim.AppID == appID && (source == host || claim.RedirectForName == host) {
			delete(m.claims, source)
		}
	}
	return nil
}

func TestManagedDomainClaimLifecycleNeverServesPending(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, managedApp("web", "srv-1"))
	resolver := &recordingDomainTraffic{pointed: false} // DNS not propagated yet
	svc.DomainTraffic = resolver

	created, err := svc.AddDomain(context.Background(), "web", "app.example.com")
	if err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	// The only instruction is the traffic record (Render's one step): a CNAME
	// named relative to the zone, at this service's platform host.
	if created.VerificationStatus != "unverified" || created.DNSRecord.Type != "CNAME" || created.DNSRecord.Name != "app" {
		t.Fatalf("pending view = %+v", created)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Fatalf("pending claim reached serving spec: %v", got)
	}
	retried, err := svc.AddDomain(context.Background(), "web", "app.example.com")
	if err != nil || retried.VerificationStatus != "unverified" || len(claims.claims) != 1 {
		t.Fatalf("same-App retry was not idempotent: %+v claims=%v err=%v", retried, claims.claims, err)
	}

	// Unpointed: Verify is a trigger, not a verdict — fresh unverified view,
	// no error, and the pending host still does not serve.
	stillPending, err := svc.VerifyDomain(context.Background(), "web", "app.example.com")
	if err != nil {
		t.Fatalf("unpointed VerifyDomain = %v, want no error", err)
	}
	if stillPending.VerificationStatus != "unverified" || len(getApp(t, cl, "web").Spec.Hosts) != 0 {
		t.Fatalf("unpointed verify served or misreported: view=%+v hosts=%v", stillPending, getApp(t, cl, "web").Spec.Hosts)
	}
	if resolver.host != "app.example.com" || resolver.platform == "" {
		t.Fatalf("traffic check resolved host=%q platform=%q", resolver.host, resolver.platform)
	}

	resolver.pointed = true
	verified, err := svc.VerifyDomain(context.Background(), "web", "app.example.com")
	if err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	if verified.VerificationStatus != "verified" || verified.CertificateStatus != "pending" {
		t.Fatalf("post-promotion view = %+v", verified)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; !slices.Equal(got, []string{"app.example.com"}) {
		t.Fatalf("verified claim not projected: %v", got)
	}
	if again, err := svc.VerifyDomain(context.Background(), "web", "app.example.com"); err != nil || again.VerificationStatus != "verified" {
		t.Fatalf("verified retry = %+v err=%v", again, err)
	}
}

func TestManagedDomainPairDeletionMatrix(t *testing.T) {
	for _, state := range []string{"pending", "verified"} {
		for _, canonical := range []string{"foo.com", "www.foo.com"} {
			generated := wwwSibling(canonical)
			for _, deleted := range []string{canonical, generated} {
				name := state + "/add-" + canonical + "/delete-" + deleted
				t.Run(name, func(t *testing.T) {
					claims := newMemoryDomainClaimStore()
					svc, cl := newService(claims, managedApp("web", "srv-1"))
					if _, err := svc.AddDomain(context.Background(), "web", canonical); err != nil {
						t.Fatalf("AddDomain: %v", err)
					}
					if state == "verified" {
						for _, host := range []string{canonical, generated} {
							if _, err := svc.VerifyDomain(context.Background(), "web", host); err != nil {
								t.Fatalf("VerifyDomain(%s): %v", host, err)
							}
						}
					}

					if err := svc.DeleteDomain(context.Background(), "web", deleted); err != nil {
						t.Fatalf("DeleteDomain: %v", err)
					}
					if err := svc.DeleteDomain(context.Background(), "web", deleted); !errors.Is(err, core.ErrNotFound) {
						t.Fatalf("DeleteDomain retry = %v, want not found (w4/574)", err)
					}

					rows, err := claims.ListDomainClaims(context.Background(), "srv-1")
					if err != nil {
						t.Fatal(err)
					}
					if deleted == canonical {
						if len(rows) != 0 {
							t.Fatalf("canonical delete left generated claim: %+v", rows)
						}
					} else if len(rows) != 1 || rows[0].Host != canonical || rows[0].RedirectForName != "" {
						t.Fatalf("generated delete changed canonical claim: %+v", rows)
					}
					app := getApp(t, cl, "web")
					if state == "pending" {
						if len(app.Spec.Hosts) != 0 || len(app.Spec.HostRedirects) != 0 {
							t.Fatalf("pending delete projected serving intent: %+v", app.Spec)
						}
					} else if deleted == canonical {
						if len(app.Spec.Hosts) != 0 || len(app.Spec.HostRedirects) != 0 {
							t.Fatalf("verified canonical delete left serving intent: %+v", app.Spec)
						}
					} else if !slices.Equal(app.Spec.Hosts, []string{canonical}) || len(app.Spec.HostRedirects) != 0 {
						t.Fatalf("verified generated delete changed canonical serving intent: %+v", app.Spec)
					}
				})
			}
		}
	}
}

func TestManagedDomainPairExplicitSiblingIsIndependent(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	if _, err := svc.AddDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("add canonical: %v", err)
	}
	if _, err := svc.AddDomain(context.Background(), "web", "www.foo.com"); err != nil {
		t.Fatalf("make sibling explicit: %v", err)
	}
	if err := svc.DeleteDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("delete one explicit claim: %v", err)
	}
	rows, err := claims.ListDomainClaims(context.Background(), "srv-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Host != "www.foo.com" || rows[0].RedirectForName != "" {
		t.Fatalf("explicit sibling was cascaded or changed: %+v", rows)
	}
}

func TestManagedDomainVerificationCannotPromoteRecreatedClaim(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, managedApp("web", "srv-1"))
	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	svc.DomainTraffic = domainTrafficFunc(func(_ context.Context, _, _ string) bool {
		delete(claims.claims, "app.example.com")
		claims.next++
		claims.claims["app.example.com"] = store.Domain{
			ID: "cdm-recreated", AppID: "srv-1", Host: "app.example.com",
			ClaimState: "pending", CreatedAt: time.Unix(99, 0),
		}
		return true
	})

	view, err := svc.VerifyDomain(context.Background(), "web", "app.example.com")
	if err != nil {
		t.Fatalf("recreated-claim verify = %v, want no error", err)
	}
	if view.VerificationStatus != "unverified" {
		t.Fatalf("recreated claim view = %+v, want unverified", view)
	}
	if claims.claims["app.example.com"].ClaimState != "pending" || len(getApp(t, cl, "web").Spec.Hosts) != 0 {
		t.Fatal("stale check promoted or served the replacement claim")
	}
}

func TestManagedServiceCreatePersistsPendingWithoutServing(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims)
	req := CreateRequest{
		Name: "created", Image: "img:1", Hosts: []string{"created.example.com"},
	}
	spec, err := specFromCreate(req)
	if err != nil {
		t.Fatalf("specFromCreate: %v", err)
	}
	view, err := svc.materializeNewApp(context.Background(), req, &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: req.Name, Namespace: "default"},
		Spec:       spec,
	}, "tea-test", core.EnvironmentAssignment{}, createSeed{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	app := getApp(t, cl, view.Name)
	if app.Spec.Host != "" || len(app.Spec.Hosts) != 0 {
		t.Fatalf("pending create domain reached serving spec: host=%q hosts=%v", app.Spec.Host, app.Spec.Hosts)
	}
	rows, err := claims.ListDomainClaims(context.Background(), "srv-test")
	if err != nil || len(rows) != 1 || rows[0].Host != "created.example.com" || rows[0].ClaimState != "pending" || !rows[0].Primary {
		t.Fatalf("create claims = %+v err=%v", rows, err)
	}
}

func TestManagedBlueprintDomainSyncPreservesPendingClaimWithoutServing(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	existing := managedApp("web", "srv-1")
	svc, cl := newService(claims, existing)
	final := existing.DeepCopy()
	final.Spec.Host = "blueprint.example.com"
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: "web"}, existing, final, stackChanges{
		specChanged: true, domainsChanged: true,
	}); err != nil {
		t.Fatalf("Blueprint domain sync: %v", err)
	}
	if app := getApp(t, cl, "web"); app.Spec.Host != "" || len(app.Spec.Hosts) != 0 {
		t.Fatalf("pending Blueprint claim reached serving spec: %+v", app.Spec)
	}
	claim := claims.claims["blueprint.example.com"]
	if claim.ClaimState != "pending" || !claim.Primary {
		t.Fatalf("Blueprint claim = %+v", claim)
	}
	claimID := claim.ID
	current := getApp(t, cl, "web")
	retry := current.DeepCopy()
	retry.Spec.Host = "blueprint.example.com"
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: "web"}, current, retry, stackChanges{
		specChanged: true, domainsChanged: true,
	}); err != nil {
		t.Fatalf("Blueprint retry: %v", err)
	}
	if got := claims.claims["blueprint.example.com"]; got.ID != claimID || got.ClaimState != "pending" {
		t.Fatalf("Blueprint retry replaced the claim: %+v", got)
	}
}

func (v *recordingDomainTraffic) PointsAtService(_ context.Context, host, platformHost string) bool {
	v.calls++
	v.host, v.platform = host, platformHost
	return v.pointed
}

func TestAddDomainRequiresTrafficPointingBeforeRouting(t *testing.T) {
	a := sampleApp("web")
	a.Labels = map[string]string{core.LabelAppID: "srv-current"}
	svc, cl := newService(nil, a)
	proof := &recordingDomainTraffic{pointed: false} // stale CNAME only
	svc.DomainTraffic = proof

	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("unpointed domain = %v, want conflict", err)
	}
	if proof.host != "app.example.com" || proof.platform == "" {
		t.Fatalf("traffic check = host %q platform %q", proof.host, proof.platform)
	}
	if got := getApp(t, cl, "web"); len(got.Spec.Hosts) != 0 {
		t.Fatalf("unpointed domain became routable: %v", got.Spec.Hosts)
	}

	proof.pointed = true
	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("pointed domain: %v", err)
	}
	if got := getApp(t, cl, "web"); !slices.Contains(got.Spec.Hosts, "app.example.com") {
		t.Fatalf("pointed domain not routed: %v", got.Spec.Hosts)
	}
}

// w22/m1227: with the store on, an App the control plane has no row for has
// no claim to hold a host pending, so its host goes straight into spec.hosts.
// The traffic gate still refuses a host whose DNS does not point here.
func TestAddDomainOnAnAppWithNoRowRequiresTrafficWithTheStoreOn(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, sampleApp("web"))
	proof := &recordingDomainTraffic{pointed: false}
	svc.DomainTraffic = proof

	if _, err := svc.AddDomain(context.Background(), "web", "someone-else.example.com"); !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "domain is unverified") {
		t.Fatalf("an unpointed host on an App with no row = %v, want the unverified-domain conflict", err)
	}
	if proof.host != "someone-else.example.com" {
		t.Fatalf("traffic check asked about %q", proof.host)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Fatalf("an unpointed host became routable: %v", got)
	}
	if len(claims.claims) != 0 {
		t.Fatalf("an App with no row recorded claims: %v", claims.claims)
	}
}

func TestAddDomainIdempotent(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))

	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("first add: %v", err)
	}
	// Second add of the same hostname must be a no-op (still one entry).
	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("second add: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 1 {
		t.Errorf("duplicate add must not create a second entry, got %v", got)
	}
}

func TestAddDomainEmptyHostnameIsBadRequest(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", ""); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("empty hostname => ErrBadRequest, got %v", err)
	}
}

// round-5 finding 7: a wildcard custom domain and a concrete host beneath it are
// compared literally by both the collision check and the store's UNIQUE(host)
// constraint, so both would go live and the wildcard could hijack a concrete
// host routed to another tenant. Since w4/m326 a wildcard is accepted, with
// that overlap refused (domains_wildcard_test.go); malformed ones still are.
func TestAddDomainRejectsMalformedWildcards(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	// A wildcard is one leading *. label over a claimable host (w4/m326):
	// anything else, or one over a bare public suffix, stays invalid.
	for _, host := range []string{"foo.*.example.com", "*.*.example.com", "**.example.com", "*", "*.", "*.com", "*.co.uk"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("wildcard %q => ErrBadRequest, got %v", host, err)
		}
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("rejected wildcard must not touch spec.hosts, got %v", got)
	}
}

// TestAddDomainRefusesNamesDNSCannotHold is w4/353: a 64+ octet label or an
// all-numeric top-level label passed the DNS-1123 subdomain check, so the
// claim was created with a CNAME no DNS provider accepts and could never
// verify. Both are refused as invalid; a 63-octet label and a 253-character
// name of 63-octet labels are still claimable, and a stored host stays
// deletable through the permissive lookup.
func TestAddDomainRefusesNamesDNSCannotHold(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	label := func(n int) string { return strings.Repeat("a", n) }
	for host, want := range map[string]string{
		label(64) + ".example.com":  "each label must be at most 63 characters",
		label(200) + ".example.com": "each label must be at most 63 characters",
		"qa.example.123":            "the top-level domain cannot be numeric",
	} {
		_, err := svc.AddDomain(context.Background(), "web", host)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_INVALID" || !strings.Contains(err.Error(), want) {
			t.Errorf("AddDomain(%.20s…) = %v, want CUSTOM_DOMAIN_INVALID %q", host, err, want)
		}
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Fatalf("refused names reached spec.hosts: %v", got)
	}
	longest := strings.Join([]string{label(63), label(63), label(63), label(57), "com"}, ".")
	for _, host := range []string{label(63) + ".example.com", longest} {
		if len(host) > 253 {
			t.Fatalf("control host is %d characters", len(host))
		}
		if _, err := svc.AddDomain(context.Background(), "web", host); err != nil {
			t.Errorf("AddDomain(%d-character control) = %v, want accepted", len(host), err)
		}
	}
	if _, err := canonicalHostname(label(64) + ".example.com"); err != nil {
		t.Errorf("lookups must stay permissive for a stored host: %v", err)
	}
}

// --- w7/m6: cross-app collision + reserved-host guards ---

// TestAddDomainRejectsHostOnAnotherApp: a host registered on a different App
// (any tenant) is refused with core.ErrConflict — Render's "already exists on
// another site" — and the claiming App's spec.hosts stays untouched. Covers both
// the other App's spec.hosts[] and its primary spec.host.
func TestAddDomainRejectsHostOnAnotherApp(t *testing.T) {
	owner := appWithHosts("owner", "www.example.com")
	primaryOwner := sampleApp("primary")
	primaryOwner.Spec.Host = "apex.example.com"
	svc, cl := newService(nil, owner, primaryOwner, sampleApp("web"))

	for _, host := range []string{"www.example.com", "apex.example.com"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); !errors.Is(err, core.ErrConflict) {
			t.Errorf("add %q claimed elsewhere => ErrConflict, got %v", host, err)
		}
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("rejected add must not touch spec.hosts, got %v", got)
	}
}

// TestAddDomainOwnHostNotAConflict: the collision guard must not false-positive
// on the App's own already-registered host — a re-add stays idempotent even with
// other Apps present.
func TestAddDomainOwnHostNotAConflict(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "www.example.com"), sampleApp("other"))
	if _, err := svc.AddDomain(context.Background(), "web", "www.example.com"); err != nil {
		t.Errorf("re-adding own host must be idempotent, got %v", err)
	}
}

// TestAddDomainStoreConflictMapsToConflict: if the CR scan misses a concurrent
// add (the race the DB UNIQUE index closes), the store's ErrConflict is mapped to
// core.ErrConflict, not a 500, and the CR is left untouched.
func TestAddDomainStoreConflictMapsToConflict(t *testing.T) {
	rec := &recordingStore{err: store.ErrConflict}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	if _, err := svc.AddDomain(context.Background(), "web", "www.example.com"); !errors.Is(err, core.ErrConflict) {
		t.Errorf("store ErrConflict => core.ErrConflict, got %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("store-conflict add must not touch spec.hosts, got %v", got)
	}
}

// TestAddDomainReservedPlatformHosts: with BaseDomain set, the apex and any
// foreign `<x>.<base>` platform host are refused (core.ErrBadRequest). The
// App's own `<app>.<base>` auto host already serves it, so it is refused as a
// custom domain too, with its own code: it could never verify (w4/558).
func TestAddDomainReservedPlatformHosts(t *testing.T) {
	svc, cl := newBaseDomainService("onbex.co", "", sampleApp("web"))
	for _, host := range []string{"onbex.co", "other.onbex.co", "api.onbex.co"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("reserved host %q => ErrBadRequest, got %v", host, err)
		}
	}
	var coded *core.CodedError
	if _, err := svc.AddDomain(context.Background(), "web", "web.onbex.co"); !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_OWN_PLATFORM_HOST" {
		t.Errorf("own auto host web.onbex.co => %v, want CUSTOM_DOMAIN_OWN_PLATFORM_HOST", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("the refused own host was written: %v", got)
	}
	// A create or Blueprint re-stating it in hosts stays idempotent.
	app := getApp(t, cl, "web")
	app.Spec.Hosts = []string{"web.onbex.co"}
	if err := svc.ensureHostsClaimable(context.Background(), app); err != nil {
		t.Errorf("re-stating the own auto host in hosts was refused: %v", err)
	}
}

// TestAddDomainReservedDashboardHost: the configured dashboard host is reserved.
func TestAddDomainReservedDashboardHost(t *testing.T) {
	svc, _ := newBaseDomainService("onbex.co", "dashboard.bex.co", sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "dashboard.bex.co"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("dashboard host => ErrBadRequest, got %v", err)
	}
}

// --- w6/m23: www<->apex sibling pairing ---

// TestAddDomainAutoPairsWwwSibling: adding an apex auto-adds its www sibling,
// per the Render capture (docs/render-artifacts/custom-domain-pairing.md).
func TestAddDomainAutoPairsWwwSibling(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 || got[0] != "foo.com" || got[1] != "www.foo.com" {
		t.Errorf("spec.hosts = %v, want [foo.com www.foo.com]", got)
	}
	if got := getApp(t, cl, "web").Spec.HostRedirects; len(got) != 1 || got["www.foo.com"] != "foo.com" {
		t.Errorf("spec.hostRedirects = %v, want www.foo.com -> foo.com", got)
	}
}

// TestAddDomainNormalizesCaseBeforePairing: a mixed-case add is lowercased
// before the sibling is computed and stored, so the pair (and any later
// cross-app collision match against it) can't be split by casing.
func TestAddDomainNormalizesCaseBeforePairing(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "Foo.COM"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 || got[0] != "foo.com" || got[1] != "www.foo.com" {
		t.Errorf("spec.hosts = %v, want [foo.com www.foo.com] (lowercased)", got)
	}
}

// TestAddDomainAutoPairsApexSibling: adding www auto-adds the apex, the
// symmetric direction.
func TestAddDomainAutoPairsApexSibling(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "www.foo.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 || got[0] != "www.foo.com" || got[1] != "foo.com" {
		t.Errorf("spec.hosts = %v, want [www.foo.com foo.com]", got)
	}
	if got := getApp(t, cl, "web").Spec.HostRedirects; len(got) != 1 || got["foo.com"] != "www.foo.com" {
		t.Errorf("spec.hostRedirects = %v, want foo.com -> www.foo.com", got)
	}
}

// TestAddDomainReAddingPairedSiblingMakesBothExplicit: explicitly adding the
// auto-created sibling clears its redirect and leaves both hosts served
// directly, without creating duplicates.
func TestAddDomainReAddingPairedSiblingMakesBothExplicit(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("first add: %v", err)
	}
	if _, err := svc.AddDomain(context.Background(), "web", "www.foo.com"); err != nil {
		t.Errorf("re-adding the auto-added sibling directly must be idempotent, got %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 {
		t.Errorf("still just the pair, got %v", got)
	}
	if got := getApp(t, cl, "web").Spec.HostRedirects; len(got) != 0 {
		t.Errorf("explicit-both must clear the sibling redirect, got %v", got)
	}
	if err := svc.DeleteDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("delete one explicit claim: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; !slices.Equal(got, []string{"www.foo.com"}) {
		t.Errorf("explicit sibling must survive independently, got %v", got)
	}
}

// TestAddDomainNoAutoPairForNonWwwSubdomain: a deep subdomain (wwwSibling
// returns "", t002) gets no auto-added sibling — only www<->apex pairs.
func TestAddDomainNoAutoPairForNonWwwSubdomain(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "app.foo.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 1 || got[0] != "app.foo.com" {
		t.Errorf("spec.hosts = %v, want [app.foo.com] (no pairing)", got)
	}
}

// TestAddDomainAutoPairsPublicSuffixApex: the DoD's public-suffix claim,
// exercised through AddDomain itself (not just the wwwSibling unit tests) — a
// multi-label public suffix like .co.uk pairs on its registrable domain, not
// on the last two labels ("co.uk" is not itself an apex).
func TestAddDomainAutoPairsPublicSuffixApex(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	if _, err := svc.AddDomain(context.Background(), "web", "foo.co.uk"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 || got[0] != "foo.co.uk" || got[1] != "www.foo.co.uk" {
		t.Errorf("spec.hosts = %v, want [foo.co.uk www.foo.co.uk]", got)
	}
}

// TestAddDomainSiblingClaimedElsewhereIsConflict closes w7/m6's documented
// blind spot (w6/m23 t004): registering www.foo.com on app A now reserves
// foo.com against app B too, with the same 409 the per-host guard uses — and
// the reverse direction (apex reserving www).
func TestAddDomainSiblingClaimedElsewhereIsConflict(t *testing.T) {
	cases := []struct{ existing, add string }{
		{"www.foo.com", "foo.com"},
		{"foo.com", "www.foo.com"},
	}
	for _, tc := range cases {
		t.Run(tc.add, func(t *testing.T) {
			svc, cl := newService(nil, appWithHosts("a", tc.existing), sampleApp("b"))
			if _, err := svc.AddDomain(context.Background(), "b", tc.add); !errors.Is(err, core.ErrConflict) {
				t.Errorf("sibling of another App's %q => ErrConflict, got %v", tc.existing, err)
			}
			if got := getApp(t, cl, "b").Spec.Hosts; len(got) != 0 {
				t.Errorf("rejected add must not touch spec.hosts, got %v", got)
			}
		})
	}
}

// TestAddDomainUnderThePlatformApexIsReserved: the platform's own hosts reserve
// their whole registrable apex (w4/190) — with the dashboard at www.foo.com,
// foo.com and any other *.foo.com are platform-owned and refused, while an
// unrelated domain still adds with its www sibling. (Before w4/190 only the
// exact dashboard host was reserved, and a foo.com add skipped that sibling.)
func TestAddDomainUnderThePlatformApexIsReserved(t *testing.T) {
	svc, cl := newBaseDomainService("", "www.foo.com", sampleApp("web"))
	for _, host := range []string{"foo.com", "api.foo.com"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("AddDomain(%q) = %v, want the reserved platform hostname refusal", host, err)
		}
	}
	if _, err := svc.AddDomain(context.Background(), "web", "example.org"); err != nil {
		t.Fatalf("AddDomain(example.org): %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 {
		t.Errorf("spec.hosts = %v, want example.org and its www sibling", got)
	}
}

// TestDeleteDomainAutoPairSemantics pins the bex-defined rule Render leaves
// undocumented: deleting the canonical/direct half cascades its generated
// redirecting sibling, while deleting only the generated half preserves the
// canonical host and its direct-serving meaning.
func TestDeleteDomainAutoPairSemantics(t *testing.T) {
	cases := []struct {
		name, add, deleted string
		want               []string
	}{
		{name: "apex canonical", add: "foo.com", deleted: "foo.com"},
		{name: "www generated", add: "foo.com", deleted: "www.foo.com", want: []string{"foo.com"}},
		{name: "www canonical", add: "www.foo.com", deleted: "www.foo.com"},
		{name: "apex generated", add: "www.foo.com", deleted: "foo.com", want: []string{"www.foo.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(nil, sampleApp("web"))
			if _, err := svc.AddDomain(context.Background(), "web", tc.add); err != nil {
				t.Fatalf("AddDomain: %v", err)
			}
			if err := svc.DeleteDomain(context.Background(), "web", tc.deleted); err != nil {
				t.Fatalf("DeleteDomain: %v", err)
			}
			app := getApp(t, cl, "web")
			if !slices.Equal(app.Spec.Hosts, tc.want) {
				t.Errorf("spec.hosts = %v, want %v", app.Spec.Hosts, tc.want)
			}
			if len(app.Spec.HostRedirects) != 0 {
				t.Errorf("post-delete redirects = %v, want none", app.Spec.HostRedirects)
			}
		})
	}
}

func TestDeleteDomainRemovesFromHosts(t *testing.T) {
	svc, cl := newService(nil, appWithHosts("web", "www.example.com", "api.example.com"))

	if err := svc.DeleteDomain(context.Background(), "web", "www.example.com"); err != nil {
		t.Fatalf("DeleteDomain: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 1 || got[0] != "api.example.com" {
		t.Errorf("spec.hosts = %v, want [api.example.com]", got)
	}
}

// w4/574: deleting a host the service does not have is a 404, as GET answers
// and Render's spec declares — by hostname, by id, or by a malformed id.
func TestDeleteDomainOfAnAbsentHostIsNotFound(t *testing.T) {
	svc, cl := newService(nil, appWithHosts("web", "www.example.com"))

	if err := svc.DeleteDomain(context.Background(), "web", "www.example.com"); err != nil {
		t.Fatalf("first delete: %v", err)
	}
	for _, ref := range []string{"www.example.com", "never-existed.example.com", "cdm-doesnotexist000000000", id.New(id.Domain)} {
		if err := svc.DeleteDomain(context.Background(), "web", ref); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("delete %q = %v, want not found", ref, err)
		}
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("spec.hosts should be empty, got %v", got)
	}
	// A host whose name starts like an id is still a hostname.
	if err := svc.DeleteDomain(context.Background(), "web", "cdm-shop.example.com"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("delete of an absent cdm- hostname = %v, want not found", err)
	}
}

// Another service's domain is not this service's to delete: not found, and
// the owner keeps it.
func TestDeleteDomainOfAnotherServiceIsNotFound(t *testing.T) {
	svc, cl := newService(nil, appWithHosts("web", "www.example.com"), appWithHosts("api", "api.example.com"))
	if err := svc.DeleteDomain(context.Background(), "web", "api.example.com"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("delete of api's host through web = %v, want not found", err)
	}
	if got := getApp(t, cl, "api").Spec.Hosts; len(got) != 1 || got[0] != "api.example.com" {
		t.Fatalf("api's hosts = %v, want its domain kept", got)
	}
}

// --- Store write-through for managed Apps ---

func TestAddDomainManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if len(rec.domainAdds) != 1 || rec.domainAdds[0].id != "srv-1" || rec.domainAdds[0].host != "app.example.com" {
		t.Fatalf("want row write [srv-1 app.example.com], got %v", rec.domainAdds)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 1 || got[0] != "app.example.com" {
		t.Errorf("CR spec.hosts = %v, want [app.example.com]", got)
	}
}

// TestAddDomainPairedSiblingWritesStoreRowToo: the auto-added sibling goes
// through the store write-through too — it becomes a first-class domain row,
// not a synthetic display-only record (so it participates in the domains.host
// UNIQUE index the collision guard's store-race backstop leans on, w6/m23 t004).
func TestAddDomainPairedSiblingWritesStoreRowToo(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.AddDomain(context.Background(), "web", "foo.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if len(rec.domainAdds) != 2 || rec.domainAdds[0].host != "foo.com" || rec.domainAdds[0].redirectForName != "" ||
		rec.domainAdds[1].host != "www.foo.com" || rec.domainAdds[1].redirectForName != "foo.com" {
		t.Fatalf("want row writes [foo.com www.foo.com], got %v", rec.domainAdds)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 2 {
		t.Errorf("CR spec.hosts = %v, want the pair", got)
	}
}

func TestDeleteDomainManagedAppWritesRowThenCR(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, managedAppWithHosts("web", "srv-1", "www.example.com"))

	if err := svc.DeleteDomain(context.Background(), "web", "www.example.com"); err != nil {
		t.Fatalf("DeleteDomain: %v", err)
	}
	if len(rec.domainRems) != 1 || rec.domainRems[0].id != "srv-1" || rec.domainRems[0].host != "www.example.com" {
		t.Fatalf("want row remove [srv-1 www.example.com], got %v", rec.domainRems)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("CR spec.hosts should be empty, got %v", got)
	}
}

func TestAddDomainUnmanagedAppSkipsStore(t *testing.T) {
	rec := &recordingStore{}
	a := sampleApp("hand")
	a.Labels = map[string]string{core.LabelAppID: "srv-direct"}
	svc, cl := newService(rec, a)

	if _, err := svc.AddDomain(context.Background(), "hand", "app.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if len(rec.domainAdds) != 0 {
		t.Fatalf("unmanaged app must not touch the store, got %v", rec.domainAdds)
	}
	if got := getApp(t, cl, "hand").Spec.Hosts; len(got) != 1 || got[0] != "app.example.com" {
		t.Errorf("CR spec.hosts = %v", got)
	}
}

func TestAddDomainRowWriteFailureLeavesCRUntouched(t *testing.T) {
	rec := &recordingStore{err: errors.New("db down")}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if _, err := svc.AddDomain(context.Background(), "web", "www.example.com"); err == nil {
		t.Fatal("want error when row write fails")
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("CR spec.hosts must be untouched when row write failed, got %v", got)
	}
}

// --- Verification status (TLS Secret lookup) ---

func TestDomainVerifiedWhenTLSSecretExists(t *testing.T) {
	// spec.host is set, so spec.hosts[] items are secondary → secret = "<app>-tls-<host>"
	a := appWithHosts("web", "www.example.com")
	a.Spec.Host = "web.onbex.co"
	secret := tlsSecret("default", "web-tls-www.example.com")
	cl := fakeClient(a, secret)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}

	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if d.CertificateStatus != "verified" {
		t.Errorf("certificateStatus = %q, want verified (TLS secret present)", d.CertificateStatus)
	}
	if d.ServerStatus != "active" {
		t.Errorf("serverStatus = %q, want active (cert issued and not suspended)", d.ServerStatus)
	}
}

func TestDomainPendingWithoutTLSSecret(t *testing.T) {
	a := appWithHosts("web", "www.example.com")
	a.Spec.Host = "web.onbex.co"
	cl := fakeClient(a) // no TLS secret
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}

	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if d.CertificateStatus != "pending" {
		t.Errorf("certificateStatus = %q, want pending (no TLS secret)", d.CertificateStatus)
	}
	if d.VerificationStatus != "verified" {
		t.Errorf("verificationStatus = %q, want verified (storeless host was admitted by the traffic gate)", d.VerificationStatus)
	}
	if d.ServerStatus != "pending" {
		t.Errorf("serverStatus = %q, want pending", d.ServerStatus)
	}
}

func TestDomainServerStatusPendingWhenSuspended(t *testing.T) {
	a := appWithHosts("web", "www.example.com")
	a.Spec.Host = "web.onbex.co"
	a.Spec.Suspended = true
	secret := tlsSecret("default", "web-tls-www.example.com")
	cl := fakeClient(a, secret)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}

	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	// Cert issued but app is suspended → serverStatus must be pending.
	if d.CertificateStatus != "verified" {
		t.Errorf("certificateStatus = %q, want verified", d.CertificateStatus)
	}
	if d.ServerStatus != "pending" {
		t.Errorf("serverStatus = %q, want pending (app suspended)", d.ServerStatus)
	}
}

// tlsSecretNameForFirstHost: if spec.host is unset and expose is false, spec.hosts[0]
// is the first effective host and gets the "<app>-tls" secret (not "<app>-tls-<host>").
func TestTLSSecretForFirstHostWhenNoPrimaryHost(t *testing.T) {
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Hosts: []string{"www.example.com"}},
	}
	secret := tlsSecret("default", "web-tls") // first effective host → "<app>-tls"
	cl := fakeClient(a, secret)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}

	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if d.CertificateStatus != "verified" {
		t.Errorf("certificateStatus = %q, want verified (first host uses <app>-tls)", d.CertificateStatus)
	}
}

// --- domainType / PSL helpers (w6/m23 t002) ---

func TestDomainTypeClassification(t *testing.T) {
	cases := map[string]string{
		"example.com":       "apex",
		"www.example.com":   "subdomain",
		"api.example.com":   "subdomain",
		"a.b.example.com":   "subdomain",
		"example.co.uk":     "apex", // multi-label public suffix — the dots-count heuristic gets this wrong
		"www.example.co.uk": "subdomain",
		"app.example.co.uk": "subdomain",
	}
	for hostname, want := range cases {
		if got := domainType(hostname); got != want {
			t.Errorf("domainType(%q) = %q, want %q", hostname, got, want)
		}
	}
}

func TestRegistrableDomain(t *testing.T) {
	cases := map[string]string{
		"example.com":              "example.com",
		"www.example.com":          "example.com",
		"a.b.example.com":          "example.com",
		"example.co.uk":            "example.co.uk",
		"www.example.co.uk":        "example.co.uk",
		"xn--80akhbyknj4f.com":     "xn--80akhbyknj4f.com", // IDN punycode passthrough
		"www.xn--80akhbyknj4f.com": "xn--80akhbyknj4f.com",
		"com":                      "", // bare public suffix — no registrable domain
	}
	for host, want := range cases {
		if got := registrableDomain(host); got != want {
			t.Errorf("registrableDomain(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestIsApex(t *testing.T) {
	cases := map[string]bool{
		"example.com":       true,
		"www.example.com":   false,
		"example.co.uk":     true,
		"www.example.co.uk": false,
		"app.example.co.uk": false,
	}
	for host, want := range cases {
		if got := isApex(host); got != want {
			t.Errorf("isApex(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestWwwSibling(t *testing.T) {
	cases := map[string]string{
		"example.com":             "www.example.com",
		"www.example.com":         "example.com",
		"example.co.uk":           "www.example.co.uk",
		"www.example.co.uk":       "example.co.uk",
		"app.example.com":         "", // deep subdomain — no pairing
		"api.staging.example.com": "",
		"www.app.example.com":     "", // "www" not immediately below the registrable domain
		"*.example.com":           "", // wildcard — no pairing
	}
	for host, want := range cases {
		if got := wwwSibling(host); got != want {
			t.Errorf("wwwSibling(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestExpandPairedDomains(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		input         []string
		wantPrimary   string
		wantExtra     []string
		wantRedirects map[string]string
		wantErr       bool
	}{
		{
			name: "empty",
		},
		{
			name:          "apex auto-pairs www redirecting to apex",
			input:         []string{"example.com"},
			wantPrimary:   "example.com",
			wantExtra:     []string{"www.example.com"},
			wantRedirects: map[string]string{"www.example.com": "example.com"},
		},
		{
			name:          "www auto-pairs apex redirecting to www",
			input:         []string{"www.example.com"},
			wantPrimary:   "www.example.com",
			wantExtra:     []string{"example.com"},
			wantRedirects: map[string]string{"example.com": "www.example.com"},
		},
		{
			name:        "explicit both apex then www serves both directly",
			input:       []string{"example.com", "www.example.com"},
			wantPrimary: "example.com",
			wantExtra:   []string{"www.example.com"},
		},
		{
			name:        "explicit both www then apex serves both directly",
			input:       []string{"www.example.com", "example.com"},
			wantPrimary: "www.example.com",
			wantExtra:   []string{"example.com"},
		},
		{
			name:          "public suffix apex pairs via eTLD+1",
			input:         []string{"example.co.uk"},
			wantPrimary:   "example.co.uk",
			wantExtra:     []string{"www.example.co.uk"},
			wantRedirects: map[string]string{"www.example.co.uk": "example.co.uk"},
		},
		{
			name:          "public suffix www pairs via eTLD+1",
			input:         []string{"www.example.co.uk"},
			wantPrimary:   "www.example.co.uk",
			wantExtra:     []string{"example.co.uk"},
			wantRedirects: map[string]string{"example.co.uk": "www.example.co.uk"},
		},
		{
			name:        "non-www subdomain stays unpaired",
			input:       []string{"app.example.com"},
			wantPrimary: "app.example.com",
		},
		{
			name:        "wildcard stays unpaired",
			input:       []string{"*.example.com"},
			wantPrimary: "*.example.com",
		},
		{
			name:          "duplicates and case/trailing-dot variants collapse before pairing",
			input:         []string{"Example.COM.", "example.com", "  EXAMPLE.com. "},
			wantPrimary:   "example.com",
			wantExtra:     []string{"www.example.com"},
			wantRedirects: map[string]string{"www.example.com": "example.com"},
		},
		{
			name:        "case/trailing-dot explicit dual declaration serves both directly",
			input:       []string{"WWW.EXAMPLE.COM.", "example.com"},
			wantPrimary: "www.example.com",
			wantExtra:   []string{"example.com"},
		},
		{
			name:          "mixed explicit list preserves deterministic order",
			input:         []string{"app.example.com", "example.com", "*.other.org", "www.second.net"},
			wantPrimary:   "app.example.com",
			wantExtra:     []string{"example.com", "*.other.org", "www.second.net", "www.example.com", "second.net"},
			wantRedirects: map[string]string{"www.example.com": "example.com", "second.net": "www.second.net"},
		},
		{
			name:    "invalid hostname returns error",
			input:   []string{"localhost"},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			primary, extra, redirects, err := expandPairedDomains(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expandPairedDomains(%v) = nil err, want error", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("expandPairedDomains(%v): %v", tc.input, err)
			}
			if primary != tc.wantPrimary || !slices.Equal(extra, tc.wantExtra) || !maps.Equal(redirects, tc.wantRedirects) {
				t.Fatalf("expandPairedDomains(%v) = (%q, %v, %v), want (%q, %v, %v)",
					tc.input, primary, extra, redirects, tc.wantPrimary, tc.wantExtra, tc.wantRedirects)
			}
		})
	}
}

// TestCreateServiceAutoPairsDomains verifies w22/m830 DoD 3: creating a service
// with custom domains applies Render's www<->apex pairing across Service.Create,
// REST POST /v1/services, and MCP create_web_service, honoring per-service and
// per-workspace quotas, reserved-sibling rules, and cross-app collisions.
func TestCreateServiceAutoPairsDomains(t *testing.T) {
	t.Run("Service.Create pairs apex and projects HostRedirects once verified", func(t *testing.T) {
		claims := newMemoryDomainClaimStore()
		svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, claims)
		svc.DomainTraffic = allowDomainTraffic{}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})

		created, err := svc.Create(ctx, CreateRequest{
			Name:  "web",
			Type:  appv1alpha1.TypeWebService,
			Image: "nginx:1",
			Hosts: []string{"example.com"},
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		rows, err := claims.ListDomainClaims(ctx, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, r := range rows {
			got[r.Host] = r.RedirectForName
		}
		want := map[string]string{"example.com": "", "www.example.com": "example.com"}
		if !maps.Equal(got, want) {
			t.Fatalf("create claims = %v, want %v", got, want)
		}
		app := getTenantApp(t, cl, "tea-a", "web")
		if app.Spec.Host != "" || len(app.Spec.Hosts) != 0 || len(app.Spec.HostRedirects) != 0 {
			t.Fatalf("unverified create domains must not reach serving spec: host=%q hosts=%v redirects=%v",
				app.Spec.Host, app.Spec.Hosts, app.Spec.HostRedirects)
		}
		if _, err := svc.VerifyDomain(ctx, created.ID, "example.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.VerifyDomain(ctx, created.ID, "www.example.com"); err != nil {
			t.Fatal(err)
		}
		app = getTenantApp(t, cl, "tea-a", "web")
		if !maps.Equal(app.Spec.HostRedirects, map[string]string{"www.example.com": "example.com"}) {
			t.Fatalf("verified HostRedirects = %v, want map[www.example.com:example.com]", app.Spec.HostRedirects)
		}
	})

	t.Run("REST POST /v1/services and MCP create_static_site auto-pair identically", func(t *testing.T) {
		restClaims := newMemoryDomainClaimStore()
		restSvc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, restClaims)
		restSvc.DomainTraffic = allowDomainTraffic{}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})

		mux := http.NewServeMux()
		restSvc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		body := `{"type":"web_service","name":"rest-web","image":{"imagePath":"nginx:1"},"domains":["www.rest-demo.com"]}`
		req := httptest.NewRequest(http.MethodPost, "/v1/services", strings.NewReader(body)).WithContext(ctx)
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("REST create: %d %s", rec.Code, rec.Body)
		}
		var restResp struct {
			Service struct {
				ID string `json:"id"`
			} `json:"service"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &restResp); err != nil {
			t.Fatalf("decode REST create: %v", err)
		}
		assertClaimRedirects(t, restClaims, restResp.Service.ID, map[string]string{
			"www.rest-demo.com": "",
			"rest-demo.com":     "www.rest-demo.com",
		})

		mcpClaims := newMemoryDomainClaimStore()
		mcpSvc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, mcpClaims)
		mcpSvc.DomainTraffic = allowDomainTraffic{}
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		mcpSvc.RegisterMCP(server)
		clientTransport, serverTransport := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
			t.Fatal(err)
		}
		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
		session, err := mcpClient.Connect(ctx, clientTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = session.Close() }()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name: "create_static_site",
			Arguments: map[string]any{
				"name":         "mcp-site",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "",
				"domains":      []string{"mcp-demo.co.uk"},
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP create_static_site: err=%v res=%+v", err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var mcpResp struct {
			Service struct {
				ID string `json:"id"`
			} `json:"service"`
		}
		if err := json.Unmarshal(raw, &mcpResp); err != nil || mcpResp.Service.ID == "" {
			t.Fatalf("decode MCP create: err=%v raw=%s", err, raw)
		}
		assertClaimRedirects(t, mcpClaims, mcpResp.Service.ID, map[string]string{
			"mcp-demo.co.uk":     "",
			"www.mcp-demo.co.uk": "mcp-demo.co.uk",
		})
	})

	t.Run("explicit dual, quotas, reserved sibling, and pending sibling collision at create", func(t *testing.T) {
		claims := newMemoryDomainClaimStore()
		claims.workspaces["srv-other"] = "tea-a"
		if _, _, err := claims.AddDomainClaim(context.Background(), "srv-other", "www.taken-pending.com", "", ""); err != nil {
			t.Fatal(err)
		}
		svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, claims)
		svc.DomainTraffic = allowDomainTraffic{}
		svc.ReservedDomains = []string{"www.reserved-sib.com"}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})

		// Explicit dual declaration serves both directly.
		dual, err := svc.Create(ctx, CreateRequest{
			Name: "dual", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
			Hosts: []string{"dual.com", "www.dual.com"},
		})
		if err != nil {
			t.Fatalf("Create(dual): %v", err)
		}
		assertClaimRedirects(t, claims, dual.ID, map[string]string{"dual.com": "", "www.dual.com": ""})

		// Reserved sibling is skipped best-effort, matching addDomainPair.
		resSib, err := svc.Create(ctx, CreateRequest{
			Name: "res-sib", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
			Hosts: []string{"reserved-sib.com"},
		})
		if err != nil {
			t.Fatalf("Create(reserved sibling): %v", err)
		}
		assertClaimRedirects(t, claims, resSib.ID, map[string]string{"reserved-sib.com": ""})

		// Explicit reserved host is still refused.
		if _, err := svc.Create(ctx, CreateRequest{
			Name: "res-explicit", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
			Hosts: []string{"www.reserved-sib.com"},
		}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Create(explicit reserved) = %v, want ErrBadRequest", err)
		}

		// Cross-app collision on auto-paired pending sibling is refused on dry-run and real create.
		for _, dryRun := range []bool{true, false} {
			_, err := svc.Create(ctx, CreateRequest{
				Name: "collide", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
				Hosts: []string{"taken-pending.com"}, DryRun: dryRun,
			})
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("Create(dryRun=%v, sibling collision) = %v, want ErrConflict", dryRun, err)
			}
		}

		// Blueprint validation and apply expand the pair too, so the pending
		// partner blocks both entry points before anything is persisted.
		manifest := domainsManifest("taken-pending.com")
		validation, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
		if err != nil || validation.Valid || len(validation.Errors) != 1 ||
			!strings.Contains(validation.Errors[0].Error, "this domain already exists on another site") {
			t.Fatalf("Blueprint partner validation = %+v, %v", validation, err)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("Blueprint apply with a claimed partner = %v, want conflict", err)
		}

		// Per-service quota counts auto-paired sibling.
		svc.MaxCustomDomainsPerService = 1
		if _, err := svc.Create(ctx, CreateRequest{
			Name: "over-svc-cap", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
			Hosts: []string{"quota-apex.com"}, DryRun: true,
		}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Create(per-service cap=1, apex) = %v, want ErrBadRequest", err)
		}
		svc.MaxCustomDomainsPerService = 0

		// Per-workspace quota counts auto-paired sibling (1 existing on srv-other + 2 new = 3 > 2).
		svc.MaxCustomDomainsPerWorkspace = 2
		_, err = svc.Create(ctx, CreateRequest{
			Name: "over-ws-cap", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
			Hosts: []string{"ws-quota-apex.com"}, DryRun: true,
		})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_LIMIT" {
			t.Fatalf("Create(workspace cap=2, 1 existing + 2 new) = %v, want CUSTOM_DOMAIN_LIMIT", err)
		}
	})
}

// --- DNS record (post-add instructions) ---

func TestDNSRecordFromBaseDomain(t *testing.T) {
	// BaseDomain set => target is <app>.<base>, computed without needing status.
	svc, _ := newService(nil, appWithHosts("web", "www.example.com", "example.com", "api.staging.example.com"))
	svc.BaseDomain = "onbex.co"

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	byName := map[string]DomainView{}
	for _, d := range domains {
		byName[d.Name] = d
	}

	// Subdomain: CNAME <label prefix> -> platform host.
	if r := byName["www.example.com"].DNSRecord; r.Type != "CNAME" || r.Name != "www" || r.Value != "web.onbex.co" {
		t.Errorf("www.example.com dnsRecord = %+v, want {CNAME www web.onbex.co}", r)
	}
	// Deeper subdomain: record name keeps the labels below the root zone.
	if r := byName["api.staging.example.com"].DNSRecord; r.Type != "CNAME" || r.Name != "api.staging" || r.Value != "web.onbex.co" {
		t.Errorf("api.staging.example.com dnsRecord = %+v, want {CNAME api.staging web.onbex.co}", r)
	}
	// Apex: ALIAS @ -> platform host.
	if r := byName["example.com"].DNSRecord; r.Type != "ALIAS" || r.Name != "@" || r.Value != "web.onbex.co" {
		t.Errorf("example.com dnsRecord = %+v, want {ALIAS @ web.onbex.co}", r)
	}
}

func TestDNSRecordFallsBackToStatusURL(t *testing.T) {
	// BaseDomain unset => derive the platform host from status URLs. sampleApp sets
	// Status.URL = https://web.onbex.co, so the target must still resolve.
	svc, _ := newService(nil, appWithHosts("web", "www.example.com"))
	d, err := svc.GetDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if d.DNSRecord.Value != "web.onbex.co" {
		t.Errorf("dnsRecord.Value = %q, want web.onbex.co (from status URL)", d.DNSRecord.Value)
	}
}

// --- Verify verb (re-check) ---

func TestVerifyDomainReturnsFreshStatus(t *testing.T) {
	a := appWithHosts("web", "www.example.com")
	a.Spec.Host = "web.onbex.co"
	secret := tlsSecret("default", "web-tls-www.example.com")
	cl := fakeClient(a, secret)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, BaseDomain: "onbex.co"}

	d, err := svc.VerifyDomain(context.Background(), "web", "www.example.com")
	if err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	if d.VerificationStatus != "verified" || d.CertificateStatus != "verified" || d.ServerStatus != "active" {
		t.Errorf("verify status = dns:%q cert:%q server:%q, want verified/verified/active", d.VerificationStatus, d.CertificateStatus, d.ServerStatus)
	}
	if d.DNSRecord.Value != "web.onbex.co" {
		t.Errorf("verify dnsRecord.Value = %q, want web.onbex.co", d.DNSRecord.Value)
	}
}

func TestVerifyDomainUnknownHostNotFound(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "www.example.com"))
	if _, err := svc.VerifyDomain(context.Background(), "web", "nope.example.com"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown host => ErrNotFound, got %v", err)
	}
}

// --- REST fragment ---

func TestRESTCustomDomains(t *testing.T) {
	svc, cl := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// POST adds and returns 201. app.example.com is a deep subdomain — no
	// sibling pairing (t002) — so this stays a single-domain lifecycle test;
	// the paired case gets its own test (TestRESTCustomDomainsPairedAdd).
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":"app.example.com"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST => 201, got %d: %s", rec.Code, rec.Body)
	}
	// Render's add answers with an ARRAY of the created domains (here one:
	// no pairing for a deep subdomain).
	var created []renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(created) != 1 {
		t.Fatalf("add returned %d domains, want 1: %s", len(created), rec.Body)
	}
	if created[0].Name != "app.example.com" {
		t.Errorf("name = %q", created[0].Name)
	}
	if created[0].DomainType != "subdomain" {
		t.Errorf("domainType = %q, want subdomain", created[0].DomainType)
	}
	if created[0].DNSRecord.Type != "CNAME" || created[0].DNSRecord.Name != "app" {
		t.Errorf("dnsRecord = %+v, want CNAME/app", created[0].DNSRecord)
	}

	// POST …/verify is Render's asynchronous trigger: 202, no body.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains/app.example.com/verify", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST verify => 202, got %d: %s", rec.Code, rec.Body)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("verify body = %q, want empty", rec.Body)
	}

	// GET list returns [{customDomain:{...}, cursor:"..."}].
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET list => 200, got %d", rec.Code)
	}
	var list []customDomainWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %v len=%d", err, len(list))
	}
	if list[0].CustomDomain.Name != "app.example.com" || list[0].Cursor == "" {
		t.Errorf("list item wrong: %+v", list[0])
	}

	// GET single returns the domain.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains/app.example.com", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET single => 200, got %d", rec.Code)
	}

	// DELETE returns 204 No Content.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/services/web/custom-domains/app.example.com", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE => 204, got %d", rec.Code)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Errorf("spec.hosts should be empty after delete, got %v", got)
	}

	// GET single after delete => 404.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains/app.example.com", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("deleted domain => 404, got %d", rec.Code)
	}
}

// TestRESTCustomDomainsPairedAdd: adding an apex over REST returns 201 with
// the array of BOTH paired hosts (Render's shape), requested first, each with
// its own single traffic record — w6/m23 t005, array form w5/m137.
func TestRESTCustomDomainsPairedAdd(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.BaseDomain = "onbex.co"
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":"foo.com"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST => 201, got %d: %s", rec.Code, rec.Body)
	}
	var created []renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode add array: %v", err)
	}
	if len(created) != 2 || created[0].Name != "foo.com" || created[1].Name != "www.foo.com" {
		t.Fatalf("add array = %+v, want [foo.com www.foo.com]", created)
	}
	if created[0].DNSRecord.Type != "ALIAS" || created[1].DNSRecord.Type != "CNAME" || created[1].RedirectForName != "foo.com" {
		t.Fatalf("add array records wrong: %+v", created)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains", nil))
	var list []customDomainWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("list: %v len=%d, want 2 (the pair)", err, len(list))
	}
	byName := map[string]renderCustomDomain{}
	for _, item := range list {
		byName[item.CustomDomain.Name] = item.CustomDomain
	}
	if r := byName["foo.com"].DNSRecord; r.Type != "ALIAS" || r.Name != "@" {
		t.Errorf("foo.com dnsRecord = %+v, want ALIAS/@", r)
	}
	if r := byName["www.foo.com"].DNSRecord; r.Type != "CNAME" || r.Name != "www" {
		t.Errorf("www.foo.com dnsRecord = %+v, want CNAME/www", r)
	}
	if byName["foo.com"].RedirectForName != "" || byName["www.foo.com"].RedirectForName != "foo.com" {
		t.Errorf("REST redirectForName mismatch: %+v", byName)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("DELETE", "/v1/services/web/custom-domains/foo.com", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE canonical => 204, got %d: %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 0 {
		t.Fatalf("REST canonical delete must remove generated pair: %v len=%d", err, len(list))
	}
}

// TestRESTCustomDomainsSiblingConflict: registering www.foo.com on one service
// blocks foo.com on another over REST too, with the same 409 the per-host
// guard uses (w6/m23 t004/t009 — "on every surface").
func TestRESTCustomDomainsSiblingConflict(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("owner", "www.foo.com"), sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":"foo.com"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST sibling of another service's host => 409, got %d: %s", rec.Code, rec.Body)
	}
}

func TestRESTCustomDomainsBadRequest(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Missing name field => 400.
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":""}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty name => 400, got %d", rec.Code)
	}
}

func TestRESTCustomDomainsUnknownApp(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/nope/custom-domains", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown app => 404, got %d", rec.Code)
	}
}

func TestManagedPendingDomainSurfaceParity(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	if _, err := svc.AddDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains/app.example.com", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST get = %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "ownership") {
		t.Fatalf("REST body still exposes ownership fields: %s", rec.Body)
	}
	var rest renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}
	// Render's shape: unverified + the one traffic record (zone-relative CNAME).
	if rest.VerificationStatus != "unverified" || rest.DNSRecord.Type != "CNAME" || rest.DNSRecord.Name != "app" {
		t.Fatalf("REST unverified shape = %+v", rest)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `{
		customDomain(id: "web", name: "app.example.com") {
			verificationStatus dnsRecord { type name value }
		}
	}`})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL get: %v", gql.Errors)
	}
	gqlDomain := gql.Data.(map[string]any)["customDomain"].(map[string]any)
	gqlRecord := gqlDomain["dnsRecord"].(map[string]any)
	if gqlDomain["verificationStatus"] != "unverified" || gqlRecord["type"] != rest.DNSRecord.Type || gqlRecord["name"] != rest.DNSRecord.Name || gqlRecord["value"] != rest.DNSRecord.Value {
		t.Fatalf("GraphQL unverified shape = %v (REST %+v)", gqlDomain, rest)
	}

	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpDomain := call("get_custom_domain", map[string]any{"serviceId": "web", "name": "app.example.com"})
	if _, ok := mcpDomain["ownershipStatus"]; ok {
		t.Fatalf("MCP still exposes ownershipStatus: %v", mcpDomain)
	}
	record, _ := mcpDomain["dnsRecord"].(map[string]any)
	if mcpDomain["verificationStatus"] != "unverified" || record["value"] != rest.DNSRecord.Value || record["name"] != rest.DNSRecord.Name {
		t.Fatalf("MCP unverified shape = %v (REST %+v)", mcpDomain, rest)
	}
}

// --- GraphQL fragment ---

func TestGraphQLCustomDomains(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	// addCustomDomain mutation. app.example.com is a deep subdomain — no
	// sibling pairing (t002) — so this stays a single-domain lifecycle test;
	// the paired case gets its own test (TestGraphQLCustomDomainsPairedAdd).
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { addCustomDomain(id: "web", name: "app.example.com") { name domainType verificationStatus } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("addCustomDomain: %v", res.Errors)
	}
	added := res.Data.(map[string]any)["addCustomDomain"].(map[string]any)
	if added["name"] != "app.example.com" || added["domainType"] != "subdomain" {
		t.Errorf("addCustomDomain result wrong: %v", added)
	}

	// customDomains query.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ customDomains(id: "web") { name verificationStatus } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("customDomains: %v", res.Errors)
	}
	domains := res.Data.(map[string]any)["customDomains"].([]any)
	if len(domains) != 1 {
		t.Fatalf("want 1 domain, got %d", len(domains))
	}

	// customDomain query (single) — including the nested dnsRecord.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ customDomain(id: "web", name: "app.example.com") { name dnsRecord { type name value } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("customDomain: %v", res.Errors)
	}
	single := res.Data.(map[string]any)["customDomain"].(map[string]any)
	rec := single["dnsRecord"].(map[string]any)
	if rec["type"] != "CNAME" || rec["name"] != "app" {
		t.Errorf("dnsRecord = %v, want CNAME/app", rec)
	}

	// verifyCustomDomain mutation — re-check returns the fresh domain.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { verifyCustomDomain(id: "web", name: "app.example.com") { name verificationStatus dnsRecord { type } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("verifyCustomDomain: %v", res.Errors)
	}
	if v := res.Data.(map[string]any)["verifyCustomDomain"].(map[string]any); v["name"] != "app.example.com" {
		t.Errorf("verifyCustomDomain result wrong: %v", v)
	}

	// deleteCustomDomain mutation.
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { deleteCustomDomain(id: "web", name: "app.example.com") }`})
	if len(res.Errors) > 0 {
		t.Fatalf("deleteCustomDomain: %v", res.Errors)
	}
	if deleted := res.Data.(map[string]any)["deleteCustomDomain"]; deleted != true {
		t.Errorf("deleteCustomDomain should return true on success, got %v", deleted)
	}
}

// TestGraphQLCustomDomainsPairedAdd: addCustomDomain on an apex auto-pairs the
// www sibling, and customDomains surfaces both with their own dnsRecord —
// w6/m23 t005.
func TestGraphQLCustomDomainsPairedAdd(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.BaseDomain = "onbex.co"
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { addCustomDomain(id: "web", name: "foo.com") { name } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("addCustomDomain: %v", res.Errors)
	}

	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ customDomains(id: "web") { name redirectForName dnsRecord { type name } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("customDomains: %v", res.Errors)
	}
	domains := res.Data.(map[string]any)["customDomains"].([]any)
	if len(domains) != 2 {
		t.Fatalf("want 2 domains (the pair), got %d", len(domains))
	}
	byName := map[string]map[string]any{}
	for _, d := range domains {
		m := d.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if rec := byName["foo.com"]["dnsRecord"].(map[string]any); rec["type"] != "ALIAS" || rec["name"] != "@" {
		t.Errorf("foo.com dnsRecord = %v, want ALIAS/@", rec)
	}
	if rec := byName["www.foo.com"]["dnsRecord"].(map[string]any); rec["type"] != "CNAME" || rec["name"] != "www" {
		t.Errorf("www.foo.com dnsRecord = %v, want CNAME/www", rec)
	}
	if byName["foo.com"]["redirectForName"] != nil || byName["www.foo.com"]["redirectForName"] != "foo.com" {
		t.Errorf("GraphQL redirectForName mismatch: %v", byName)
	}

	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { deleteCustomDomain(id: "web", name: "foo.com") }`})
	if len(res.Errors) > 0 {
		t.Fatalf("deleteCustomDomain canonical: %v", res.Errors)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ customDomains(id: "web") { name redirectForName } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("customDomains after delete: %v", res.Errors)
	}
	if got := res.Data.(map[string]any)["customDomains"].([]any); len(got) != 0 {
		t.Fatalf("GraphQL canonical delete must remove generated pair: %v", got)
	}
}

// TestGraphQLCustomDomainsSiblingConflict: the sibling collision guard surfaces
// as a GraphQL error too (w6/m23 t004/t009 — "on every surface").
func TestGraphQLCustomDomainsSiblingConflict(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("owner", "www.foo.com"), sampleApp("web"))
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { addCustomDomain(id: "web", name: "foo.com") { name } }`})
	if len(res.Errors) == 0 {
		t.Fatal("addCustomDomain sibling of another service's host: want a GraphQL error, got none")
	}
	if code, _ := res.Errors[0].Extensions["code"].(string); code != "CUSTOM_DOMAIN_IN_USE" {
		t.Fatalf("addCustomDomain sibling conflict code = %q, want CUSTOM_DOMAIN_IN_USE (%v)", code, res.Errors)
	}
}

// TestGraphQLCustomDomainPublicSuffix (w22/051): GraphQL CustomDomain resolves
// publicSuffix identically to REST and MCP across single-label TLDs,
// multi-label public suffixes, and wildcard hosts.
func TestGraphQLCustomDomainPublicSuffix(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.BaseDomain = "onbex.co"
	svc.ACMEDelegationZone = "verify.onbex.co"
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	cases := []struct {
		name       string
		wantSuffix string
	}{
		{"app.example.com", "com"},
		{"shop.example.co.uk", "co.uk"},
		{"*.tenants.example.co.uk", "co.uk"},
	}

	for _, tc := range cases {
		res := graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        context.Background(),
			RequestString:  `mutation($name: String!) { addCustomDomain(id: "web", name: $name) { name publicSuffix } }`,
			VariableValues: map[string]any{"name": tc.name},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("addCustomDomain(%q): %v", tc.name, res.Errors)
		}
		added := res.Data.(map[string]any)["addCustomDomain"].(map[string]any)
		if added["publicSuffix"] != tc.wantSuffix {
			t.Errorf("addCustomDomain(%q).publicSuffix = %v, want %q", tc.name, added["publicSuffix"], tc.wantSuffix)
		}

		res = graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        context.Background(),
			RequestString:  `query($name: String!) { customDomain(id: "web", name: $name) { name publicSuffix } }`,
			VariableValues: map[string]any{"name": tc.name},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("customDomain(%q): %v", tc.name, res.Errors)
		}
		single := res.Data.(map[string]any)["customDomain"].(map[string]any)
		if single["publicSuffix"] != tc.wantSuffix {
			t.Errorf("customDomain(%q).publicSuffix = %v, want %q", tc.name, single["publicSuffix"], tc.wantSuffix)
		}
	}

	// Compare GraphQL customDomains against REST GET /v1/services/web/custom-domains.
	gqlList := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `{ customDomains(id: "web") { name publicSuffix } }`,
	})
	if len(gqlList.Errors) > 0 {
		t.Fatalf("customDomains: %v", gqlList.Errors)
	}
	gqlByName := map[string]string{}
	for _, raw := range gqlList.Data.(map[string]any)["customDomains"].([]any) {
		m := raw.(map[string]any)
		gqlByName[m["name"].(string)] = m["publicSuffix"].(string)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/custom-domains", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list custom domains = %d %s", rec.Code, rec.Body.String())
	}
	var restList []customDomainWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &restList); err != nil {
		t.Fatalf("decode REST list: %v", err)
	}
	if len(restList) != len(cases) {
		t.Fatalf("REST list len = %d, want %d", len(restList), len(cases))
	}
	for _, item := range restList {
		got, ok := gqlByName[item.CustomDomain.Name]
		if !ok {
			t.Fatalf("GraphQL customDomains missing %q", item.CustomDomain.Name)
		}
		if got != item.CustomDomain.PublicSuffix {
			t.Errorf("%s: GraphQL publicSuffix = %q, REST = %q", item.CustomDomain.Name, got, item.CustomDomain.PublicSuffix)
		}
	}
}

// --- MCP ---

// TestMCPCustomDomainsPairedAdd: add_custom_domain over MCP auto-pairs the
// sibling, returns it directly in pairedDomain (omitted when no sibling is
// created, w22/051), and list_custom_domains surfaces both with their own DNS
// record (w6/m23 t005 — "on every surface").
func TestMCPCustomDomainsPairedAdd(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.BaseDomain = "onbex.co"
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	addedApex := call("add_custom_domain", map[string]any{"serviceId": "web", "name": "foo.com"})
	if addedApex["name"] != "foo.com" || addedApex["domainType"] != "apex" || addedApex["publicSuffix"] != "com" {
		t.Fatalf("add_custom_domain apex top-level fields = %v", addedApex)
	}
	if rec, _ := addedApex["dnsRecord"].(map[string]any); rec["type"] != "ALIAS" || rec["name"] != "@" {
		t.Errorf("add_custom_domain apex dnsRecord = %v, want ALIAS/@", rec)
	}
	paired, ok := addedApex["pairedDomain"].(map[string]any)
	if !ok {
		t.Fatalf("add_custom_domain apex missing pairedDomain: %v", addedApex)
	}
	if paired["name"] != "www.foo.com" || paired["domainType"] != "subdomain" || paired["publicSuffix"] != "com" || paired["redirectForName"] != "foo.com" {
		t.Errorf("add_custom_domain apex pairedDomain = %v, want www.foo.com redirecting to foo.com", paired)
	}
	if rec, _ := paired["dnsRecord"].(map[string]any); rec["type"] != "CNAME" || rec["name"] != "www" {
		t.Errorf("add_custom_domain apex pairedDomain dnsRecord = %v, want CNAME/www", rec)
	}

	// Re-adding an already-present host creates no sibling, so pairedDomain must be omitted.
	readded := call("add_custom_domain", map[string]any{"serviceId": "web", "name": "foo.com"})
	if _, present := readded["pairedDomain"]; present {
		t.Errorf("idempotent re-add must omit pairedDomain, got %v", readded["pairedDomain"])
	}

	// Adding a www host also returns its auto-paired apex sibling in pairedDomain.
	addedWWW := call("add_custom_domain", map[string]any{"serviceId": "web", "name": "www.bar.co.uk"})
	if addedWWW["name"] != "www.bar.co.uk" || addedWWW["publicSuffix"] != "co.uk" {
		t.Fatalf("add_custom_domain www top-level fields = %v", addedWWW)
	}
	pairedApex, ok := addedWWW["pairedDomain"].(map[string]any)
	if !ok {
		t.Fatalf("add_custom_domain www missing pairedDomain: %v", addedWWW)
	}
	if pairedApex["name"] != "bar.co.uk" || pairedApex["domainType"] != "apex" || pairedApex["publicSuffix"] != "co.uk" || pairedApex["redirectForName"] != "www.bar.co.uk" {
		t.Errorf("add_custom_domain www pairedDomain = %v, want bar.co.uk redirecting to www.bar.co.uk", pairedApex)
	}
	if rec, _ := pairedApex["dnsRecord"].(map[string]any); rec["type"] != "ALIAS" || rec["name"] != "@" {
		t.Errorf("add_custom_domain www pairedDomain dnsRecord = %v, want ALIAS/@", rec)
	}

	// Adding a non-www subdomain creates no sibling, so pairedDomain must be omitted.
	addedSub := call("add_custom_domain", map[string]any{"serviceId": "web", "name": "api.example.com"})
	if addedSub["name"] != "api.example.com" || addedSub["publicSuffix"] != "com" {
		t.Fatalf("add_custom_domain subdomain top-level fields = %v", addedSub)
	}
	if _, present := addedSub["pairedDomain"]; present {
		t.Errorf("non-www subdomain must omit pairedDomain, got %v", addedSub["pairedDomain"])
	}

	// Clean up the extra fixtures before checking the foo.com pair lifecycle below.
	call("delete_custom_domain", map[string]any{"serviceId": "web", "name": "www.bar.co.uk"})
	call("delete_custom_domain", map[string]any{"serviceId": "web", "name": "api.example.com"})

	list := call("list_custom_domains", map[string]any{"serviceId": "web"})
	domains, _ := list["customDomains"].([]any)
	if len(domains) != 2 {
		t.Fatalf("list_custom_domains: want 2 domains (the pair), got %v", list)
	}
	byName := map[string]map[string]any{}
	for _, d := range domains {
		m := d.(map[string]any)
		byName[m["name"].(string)] = m
	}
	if paired["id"] != byName["www.foo.com"]["id"] {
		t.Errorf("pairedDomain.id = %v, want list_custom_domains id %v", paired["id"], byName["www.foo.com"]["id"])
	}
	if rec, _ := byName["foo.com"]["dnsRecord"].(map[string]any); rec["type"] != "ALIAS" || rec["name"] != "@" {
		t.Errorf("foo.com dnsRecord = %v, want ALIAS/@", rec)
	}
	if rec, _ := byName["www.foo.com"]["dnsRecord"].(map[string]any); rec["type"] != "CNAME" || rec["name"] != "www" {
		t.Errorf("www.foo.com dnsRecord = %v, want CNAME/www", rec)
	}
	// redirectForName is a Render-required key: present and empty for a
	// directly served domain (w5/m137 conformance).
	if got, present := byName["foo.com"]["redirectForName"]; !present || got != "" {
		t.Errorf("direct canonical redirectForName = %v (present=%v), want present and empty", got, present)
	}
	if byName["www.foo.com"]["redirectForName"] != "foo.com" {
		t.Errorf("MCP sibling redirectForName = %v, want foo.com", byName["www.foo.com"]["redirectForName"])
	}

	deleted := call("delete_custom_domain", map[string]any{"serviceId": "web", "name": "foo.com"})
	if deleted["deleted"] != true {
		t.Fatalf("delete_custom_domain canonical = %v", deleted)
	}
	list = call("list_custom_domains", map[string]any{"serviceId": "web"})
	domains, _ = list["customDomains"].([]any)
	if len(domains) != 0 {
		t.Fatalf("MCP canonical delete must remove generated pair: %v", list)
	}
}

// TestMCPCustomDomainsSiblingConflict: the sibling collision guard rejects a
// second service's add as an MCP tool error, not a transport error (w6/m23
// t004/t009 — "on every surface").
func TestMCPCustomDomainsSiblingConflict(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("owner", "www.foo.com"), sampleApp("web"))
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "add_custom_domain",
		Arguments: map[string]any{"serviceId": "web", "name": "foo.com"},
	})
	if err != nil {
		t.Fatalf("add_custom_domain sibling conflict: transport err=%v", err)
	}
	if !res.IsError {
		t.Errorf("add_custom_domain sibling of another service's host: want a tool error, got %+v", res)
	}
	// The claim is the per-host guard's 409 code, not merely "an error":
	// any lookup or argument failure would satisfy IsError.
	if text := mcpResultText(res); !strings.HasPrefix(text, "CUSTOM_DOMAIN_IN_USE: ") {
		t.Errorf("add_custom_domain sibling conflict = %q, want CUSTOM_DOMAIN_IN_USE", text)
	}
}

// --- w7/m38: REST list pagination + filter ---

// TestRESTListDomainsPagination: paging through more domains than a single page
// terminates, returns all items exactly once, in cursor-sorted order.
func TestRESTListDomainsPagination(t *testing.T) {
	// Build an app with 5 subdomains so we can page with limit=2.
	app := appWithHosts("web",
		"app.example.com",
		"api.example.com",
		"www.example.com",
		"cdn.example.com",
		"mail.example.com",
	)
	app.Spec.Host = "web.onbex.co" // forces all spec.hosts[] to use "<app>-tls-<host>" names
	svc, _ := newService(nil, app)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Walk all pages with limit=2, collecting names.
	var (
		cursor   string
		allNames []string
	)
	for {
		url := "/v1/services/web/custom-domains?limit=2"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET page => %d: %s", rec.Code, rec.Body)
		}
		var page []customDomainWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(page) == 0 {
			break
		}
		for _, item := range page {
			allNames = append(allNames, item.CustomDomain.Name)
			cursor = item.Cursor
		}
	}
	if len(allNames) != 5 {
		t.Fatalf("pagination walk: got %d names, want 5: %v", len(allNames), allNames)
	}
	// Verify no duplicates (StablePage guarantees this).
	seen := map[string]bool{}
	for _, n := range allNames {
		if seen[n] {
			t.Errorf("duplicate domain in paginated walk: %q", n)
		}
		seen[n] = true
	}
}

// TestRESTListDomainsFilterVerificationStatus: verificationStatus filters DNS
// verification (Render's meaning): verified returns only domains whose
// traffic record has been seen pointing at the service; unverified (and the
// bex alias pending) the rest.
func TestRESTListDomainsFilterVerificationStatus(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	for _, host := range []string{"app.example.com", "api.example.com"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); err != nil {
			t.Fatalf("AddDomain(%s): %v", host, err)
		}
	}
	// Only app.example.com's traffic record lands.
	svc.DomainTraffic = domainTrafficFunc(func(_ context.Context, host, _ string) bool {
		return host == "app.example.com"
	})
	if _, err := svc.VerifyDomain(context.Background(), "web", "app.example.com"); err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	getList := func(vs string) []customDomainWithCursor {
		t.Helper()
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET",
			"/v1/services/web/custom-domains?verificationStatus="+vs, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET verificationStatus=%s => %d: %s", vs, rec.Code, rec.Body)
		}
		var list []customDomainWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return list
	}

	verified := getList("verified")
	if len(verified) != 1 || verified[0].CustomDomain.Name != "app.example.com" {
		t.Errorf("verificationStatus=verified: want [app.example.com], got %v", verified)
	}
	for _, spelling := range []string{"unverified", "pending"} {
		unverified := getList(spelling)
		if len(unverified) != 1 || unverified[0].CustomDomain.Name != "api.example.com" {
			t.Errorf("verificationStatus=%s: want [api.example.com], got %v", spelling, unverified)
		}
	}
}

// TestRESTListDomainsFilterDomainType: domainType=apex returns only apex
// domains; domainType=subdomain returns subdomains.
func TestRESTListDomainsFilterDomainType(t *testing.T) {
	// foo.com is apex; www.foo.com and api.foo.com are subdomains.
	app := appWithHosts("web", "foo.com", "www.foo.com", "api.foo.com")
	app.Spec.Host = "web.onbex.co"
	svc, _ := newService(nil, app)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	getList := func(dt string) []customDomainWithCursor {
		t.Helper()
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET",
			"/v1/services/web/custom-domains?domainType="+dt, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET domainType=%s => %d: %s", dt, rec.Code, rec.Body)
		}
		var list []customDomainWithCursor
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return list
	}

	apexes := getList("apex")
	if len(apexes) != 1 || apexes[0].CustomDomain.Name != "foo.com" {
		t.Errorf("domainType=apex: want [foo.com], got %v", apexes)
	}
	subs := getList("subdomain")
	if len(subs) != 2 {
		t.Fatalf("domainType=subdomain: want 2 items, got %v", subs)
	}
	subNames := map[string]bool{}
	for _, s := range subs {
		subNames[s.CustomDomain.Name] = true
	}
	if !subNames["www.foo.com"] || !subNames["api.foo.com"] {
		t.Errorf("domainType=subdomain: missing expected host, got %v", subs)
	}
}

// TestRESTListDomainsInvalidEnumBadRequest: unknown verificationStatus or
// domainType values return 400 Bad Request.
func TestRESTListDomainsInvalidEnumBadRequest(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	for _, url := range []string{
		"/v1/services/web/custom-domains?verificationStatus=unknown",
		"/v1/services/web/custom-domains?verificationStatus=VERIFIED",
		"/v1/services/web/custom-domains?domainType=unknown",
		"/v1/services/web/custom-domains?domainType=APEX",
	} {
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s => %d, want 400", url, rec.Code)
		}
	}
}

// --- w7/m40: GraphQL + MCP list filters & pagination ---

// TestGQLCustomDomainsFilters: verificationStatus / domainType / cursor / limit
// args on customDomains(id:…) match the REST semantics w7/m38 shipped.
func TestGQLCustomDomainsFilters(t *testing.T) {
	// Managed claims: foo.com stays unverified (its traffic record never
	// lands); api.example.com is DNS-verified.
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	svc.BaseDomain = "onbex.co"
	for _, host := range []string{"foo.com", "api.example.com"} {
		if _, _, err := claims.AddDomainClaim(context.Background(), "srv-1", host, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	api, err := claims.GetDomainClaim(context.Background(), "srv-1", "api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := claims.PromoteDomainClaim(context.Background(), "srv-1", api.ID, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	run := func(args string) []any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ customDomains(` + args + `) { name verificationStatus domainType } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("customDomains(%s): %v", args, res.Errors)
		}
		return res.Data.(map[string]any)["customDomains"].([]any)
	}

	// verificationStatus filter.
	verified := run(`id: "web", verificationStatus: "verified"`)
	if len(verified) != 1 || verified[0].(map[string]any)["name"] != "api.example.com" {
		t.Errorf("verificationStatus=verified: want [api.example.com], got %v", verified)
	}
	pending := run(`id: "web", verificationStatus: "pending"`)
	if len(pending) != 1 || pending[0].(map[string]any)["name"] != "foo.com" {
		t.Errorf("verificationStatus=pending: want [foo.com], got %v", pending)
	}

	// domainType filter.
	apexes := run(`id: "web", domainType: "apex"`)
	if len(apexes) != 1 || apexes[0].(map[string]any)["name"] != "foo.com" {
		t.Errorf("domainType=apex: want [foo.com], got %v", apexes)
	}
	subs := run(`id: "web", domainType: "subdomain"`)
	if len(subs) != 1 || subs[0].(map[string]any)["name"] != "api.example.com" {
		t.Errorf("domainType=subdomain: want [api.example.com], got %v", subs)
	}

	// Unknown enum → error.
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ customDomains(id: "web", verificationStatus: "VERIFIED") { name } }`})
	if len(res.Errors) == 0 {
		t.Error("unknown verificationStatus should return an error")
	}
}

// TestGQLCustomDomainsPagination: cursor/limit args page the list the same way
// REST does, returning all items exactly once in stable order.
func TestGQLCustomDomainsPagination(t *testing.T) {
	app := appWithHosts("web",
		"a.example.com", "b.example.com", "c.example.com", "d.example.com", "e.example.com",
	)
	app.Spec.Host = "web.onbex.co"
	svc, _ := newService(nil, app)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	var (
		cursor   string
		allNames []string
	)
	for {
		args := `id: "web", limit: 2`
		if cursor != "" {
			args += `, cursor: "` + cursor + `"`
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: `{ customDomains(` + args + `) { name } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("customDomains page: %v", res.Errors)
		}
		page := res.Data.(map[string]any)["customDomains"].([]any)
		if len(page) == 0 {
			break
		}
		for _, item := range page {
			name := item.(map[string]any)["name"].(string)
			allNames = append(allNames, name)
			cursor = name
		}
	}
	if len(allNames) != 5 {
		t.Fatalf("pagination walk: got %d names, want 5: %v", len(allNames), allNames)
	}
	seen := map[string]bool{}
	for _, n := range allNames {
		if seen[n] {
			t.Errorf("duplicate domain in GraphQL paginated walk: %q", n)
		}
		seen[n] = true
	}
}

// TestMCPListCustomDomainsFilters: verificationStatus / domainType / cursor /
// limit args on list_custom_domains match the REST semantics.
func TestMCPListCustomDomainsFilters(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	svc.BaseDomain = "onbex.co"
	for _, host := range []string{"foo.com", "api.example.com"} {
		if _, _, err := claims.AddDomainClaim(context.Background(), "srv-1", host, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	api, err := claims.GetDomainClaim(context.Background(), "srv-1", "api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := claims.PromoteDomainClaim(context.Background(), "srv-1", api.ID, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	domainNames := func(res map[string]any) []string {
		t.Helper()
		domains, _ := res["customDomains"].([]any)
		names := make([]string, 0, len(domains))
		for _, d := range domains {
			names = append(names, d.(map[string]any)["name"].(string))
		}
		return names
	}

	// verificationStatus filter.
	got := domainNames(call("list_custom_domains", map[string]any{"serviceId": "web", "verificationStatus": "verified"}))
	if len(got) != 1 || got[0] != "api.example.com" {
		t.Errorf("verificationStatus=verified: want [api.example.com], got %v", got)
	}
	got = domainNames(call("list_custom_domains", map[string]any{"serviceId": "web", "verificationStatus": "pending"}))
	if len(got) != 1 || got[0] != "foo.com" {
		t.Errorf("verificationStatus=pending: want [foo.com], got %v", got)
	}

	// domainType filter.
	got = domainNames(call("list_custom_domains", map[string]any{"serviceId": "web", "domainType": "apex"}))
	if len(got) != 1 || got[0] != "foo.com" {
		t.Errorf("domainType=apex: want [foo.com], got %v", got)
	}
	got = domainNames(call("list_custom_domains", map[string]any{"serviceId": "web", "domainType": "subdomain"}))
	if len(got) != 1 || got[0] != "api.example.com" {
		t.Errorf("domainType=subdomain: want [api.example.com], got %v", got)
	}

	// cursor is present and non-empty in each page's result.
	res := call("list_custom_domains", map[string]any{"serviceId": "web", "limit": float64(1)})
	if _, ok := res["cursor"]; !ok || res["cursor"] == "" {
		t.Errorf("list_custom_domains page: expected non-empty cursor, got %v", res)
	}
}

// TestFilterDomainsComposesBothFilters: the two filters AND together, and each
// one alone leaves the other dimension untouched. REST, GraphQL, and MCP all
// route through filterDomains, so this pins the semantics once for all three.
func TestFilterDomainsComposesBothFilters(t *testing.T) {
	domains := []DomainView{
		{Name: "apex-pending.com", DomainType: "apex", VerificationStatus: "unverified"},
		{Name: "apex-verified.com", DomainType: "apex", VerificationStatus: "verified"},
		{Name: "www.sub-pending.com", DomainType: "subdomain", VerificationStatus: "unverified"},
		{Name: "www.sub-verified.com", DomainType: "subdomain", VerificationStatus: "verified"},
	}

	// sent is a filter's one value, nil for a filter left out.
	sent := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	cases := []struct {
		status, dtype string
		want          []string
	}{
		{"", "", []string{"apex-pending.com", "apex-verified.com", "www.sub-pending.com", "www.sub-verified.com"}},
		{"verified", "", []string{"apex-verified.com", "www.sub-verified.com"}},
		{"", "apex", []string{"apex-pending.com", "apex-verified.com"}},
		{"verified", "apex", []string{"apex-verified.com"}},
		{"pending", "subdomain", []string{"www.sub-pending.com"}},
		{"unverified", "subdomain", []string{"www.sub-pending.com"}},
	}
	for _, c := range cases {
		got, err := filterDomains(domains, domainFilter{VerificationStatus: sent(c.status), DomainType: sent(c.dtype)})
		if err != nil {
			t.Fatalf("filterDomains(%q, %q): %v", c.status, c.dtype, err)
		}
		names := make([]string, 0, len(got))
		for _, d := range got {
			names = append(names, d.Name)
		}
		if !slices.Equal(names, c.want) {
			t.Errorf("filterDomains(%q, %q) = %v, want %v", c.status, c.dtype, names, c.want)
		}
	}

	// Every unrecognized value is a bad request, including a correctly-spelled
	// one in the wrong case — Render's enums are lowercase.
	for _, bad := range []struct{ status, dtype string }{
		{"unknown", ""}, {"VERIFIED", ""}, {"", "unknown"}, {"", "APEX"},
	} {
		if _, err := filterDomains(domains, domainFilter{VerificationStatus: sent(bad.status), DomainType: sent(bad.dtype)}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("filterDomains(%q, %q) = %v, want ErrBadRequest", bad.status, bad.dtype, err)
		}
	}
}

// TestMCPListCustomDomainsInvalidEnumToolError: an unrecognized filter value
// surfaces as an MCP tool error, matching REST's 400 and GraphQL's error —
// the rejection path is wired on all three surfaces, not just the two with
// existing coverage.
func TestMCPListCustomDomainsInvalidEnumToolError(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "foo.com"))
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	for _, args := range []map[string]any{
		{"serviceId": "web", "verificationStatus": "unknown"},
		{"serviceId": "web", "verificationStatus": "VERIFIED"},
		{"serviceId": "web", "domainType": "unknown"},
		{"serviceId": "web", "domainType": "APEX"},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_custom_domains", Arguments: args})
		if err != nil {
			t.Fatalf("list_custom_domains %v: transport err=%v", args, err)
		}
		if !res.IsError {
			t.Errorf("list_custom_domains %v: want a tool error, got %+v", args, res)
		}
	}
}

// --- helpers ---

func managedAppWithHosts(name, appID string, hosts ...string) *appv1alpha1.App {
	a := managedApp(name, appID)
	a.Spec.Hosts = hosts
	return a
}

// --- custom-domain cardinality quotas (codex-security round 18) ---

// TestAddDomainPerServiceQuota pins round 18 on the managed (store-backed)
// claim path: claims up to the per-service cap succeed, the next is refused
// with the coded CUSTOM_DOMAIN_LIMIT (a 409 conflict), and an idempotent re-add
// is quota-exempt — the GIT_CONNECTION_LIMIT test's shape.
func TestAddDomainPerServiceQuota(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	svc.MaxCustomDomainsPerService = 2

	// a.example.com / b.example.com are deep subdomains — no www<->apex sibling
	// pairing (t002) — so each AddDomain is exactly one claim.
	for _, host := range []string{"a.example.com", "b.example.com"} {
		if _, err := svc.AddDomain(context.Background(), "web", host); err != nil {
			t.Fatalf("add %s under the cap: %v", host, err)
		}
	}
	_, err := svc.AddDomain(context.Background(), "web", "c.example.com")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_LIMIT" {
		t.Fatalf("over-cap add err = %v, want CUSTOM_DOMAIN_LIMIT", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("quota refusal must stay a 409 conflict, got %v", err)
	}
	// Re-adding an already-claimed host is idempotent, not a new claim.
	if _, err := svc.AddDomain(context.Background(), "web", "a.example.com"); err != nil {
		t.Fatalf("idempotent re-add must be quota-exempt: %v", err)
	}
}

// TestAddDomainPerWorkspaceQuota pins the workspace-wide half of round 18: the
// cap counts claims across every service the workspace owns, and one
// workspace's exhaustion never spills into another's.
func TestAddDomainPerWorkspaceQuota(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	claims.workspaces["srv-1"] = "tea-a"
	claims.workspaces["srv-2"] = "tea-a"
	app1 := managedApp("web", "srv-1")
	app1.Labels[core.LabelTenant] = "tea-a"
	app2 := managedApp("api", "srv-2")
	app2.Labels[core.LabelTenant] = "tea-a"
	svc, _ := newService(claims, app1, app2)
	svc.MaxCustomDomainsPerWorkspace = 3 // per-service cap left at 0 (disabled)

	for _, tc := range []struct{ app, host string }{
		{"web", "a.example.com"}, {"web", "b.example.com"}, {"api", "c.example.com"},
	} {
		if _, err := svc.AddDomain(context.Background(), tc.app, tc.host); err != nil {
			t.Fatalf("add %s on %s under the workspace cap: %v", tc.host, tc.app, err)
		}
	}
	_, err := svc.AddDomain(context.Background(), "api", "d.example.com")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_LIMIT" {
		t.Fatalf("over-cap add err = %v, want CUSTOM_DOMAIN_LIMIT", err)
	}

	// A different workspace's count is unaffected.
	claims.workspaces["srv-9"] = "tea-b"
	app3 := managedApp("other", "srv-9")
	app3.Labels[core.LabelTenant] = "tea-b"
	svc2, _ := newService(claims, app3)
	svc2.MaxCustomDomainsPerWorkspace = 3
	if _, err := svc2.AddDomain(context.Background(), "other", "e.example.com"); err != nil {
		t.Fatalf("another workspace is unaffected by tea-a's exhaustion: %v", err)
	}
}

// TestAddDomainPerServiceQuotaStoreless pins the CR-only path: the cap counts
// spec.hosts and refuses BEFORE any DNS verification fan-out — the zero call
// count proves the traffic check was never consulted.
func TestAddDomainPerServiceQuotaStoreless(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "a.example.com", "b.example.com"))
	svc.MaxCustomDomainsPerService = 2
	checker := &recordingDomainTraffic{}
	svc.DomainTraffic = checker

	_, err := svc.AddDomain(context.Background(), "web", "c.example.com")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_LIMIT" {
		t.Fatalf("over-cap add err = %v, want CUSTOM_DOMAIN_LIMIT", err)
	}
	if checker.calls != 0 {
		t.Fatalf("traffic checker consulted %d times before the quota refusal", checker.calls)
	}
}

// TestRESTCustomDomainQuota pins the REST mapping of round 18: the first add is
// 201, the over-cap add is a 409 whose body carries the CUSTOM_DOMAIN_LIMIT
// code. GraphQL/MCP share the same core.CodedError plumbing (extensions /
// prefixed tool error), so the code cannot drift between surfaces.
func TestRESTCustomDomainQuota(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web"))
	svc.MaxCustomDomainsPerService = 1
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":"a.example.com"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("first POST => 201, got %d: %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains",
		strings.NewReader(`{"name":"b.example.com"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("over-cap POST => 409, got %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "CUSTOM_DOMAIN_LIMIT") {
		t.Errorf("body must carry CUSTOM_DOMAIN_LIMIT, got %s", rec.Body)
	}
}

// TestCreateHostSetPerServiceCap pins the create/blueprint half of round 18: a
// declared host set over the per-service cap is a 400 before any claim or CR
// write (the round-12 #3 routes/headers surface-validator stance); the CRD
// schema's MaxItems is the admission backstop. 0 disables the cap.
func TestCreateHostSetPerServiceCap(t *testing.T) {
	svc, _ := newService(nil)
	svc.MaxCustomDomainsPerService = 2

	over := appWithHosts("web", "a.example.com", "b.example.com", "c.example.com")
	if err := svc.ensureHostsClaimable(context.Background(), over); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("declared host set over the cap => ErrBadRequest, got %v", err)
	}
	atCap := appWithHosts("web", "a.example.com", "b.example.com")
	if err := svc.ensureHostsClaimable(context.Background(), atCap); err != nil {
		t.Fatalf("at-cap host set must pass the cardinality gate: %v", err)
	}

	svc.MaxCustomDomainsPerService = 0 // disabled
	if err := svc.ensureHostsClaimable(context.Background(), over); err != nil {
		t.Fatalf("cap 0 disables the cardinality gate: %v", err)
	}
}

// TestCreateHostSetPerWorkspaceQuota pins round-21 finding 2: the per-workspace
// custom-domain cap must apply to the create/Blueprint path (ensureHostsClaimable),
// not only to AddDomain. It counts the workspace's existing claims plus the whole
// newly declared host set, and nets out the App's own existing claims so a
// re-apply is never double-counted.
func TestCreateHostSetPerWorkspaceQuota(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	// Workspace tea-a already holds two claims on another service.
	claims.workspaces["srv-other"] = "tea-a"
	if _, _, err := claims.AddDomainClaim(context.Background(), "srv-other", "x.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := claims.AddDomainClaim(context.Background(), "srv-other", "y.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	claims.workspaces["srv-web"] = "tea-a"

	newApp := managedAppWithHosts("web", "srv-web", "a.example.com", "b.example.com")
	newApp.Labels[core.LabelTenant] = "tea-a"

	svc, _ := newService(claims, newApp)
	svc.MaxCustomDomainsPerWorkspace = 3 // 2 existing + 2 declared = 4 > 3

	err := svc.ensureHostsClaimable(context.Background(), newApp)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_LIMIT" {
		t.Fatalf("declared host set over the workspace cap => CUSTOM_DOMAIN_LIMIT, got %v", err)
	}

	// Raising the cap admits the same declaration (2 existing + 2 declared = 4).
	svc.MaxCustomDomainsPerWorkspace = 4
	if err := svc.ensureHostsClaimable(context.Background(), newApp); err != nil {
		t.Fatalf("at the workspace cap the declaration must pass: %v", err)
	}

	// A re-apply that re-declares the App's OWN existing claims is not
	// double-counted: the workspace count already includes them.
	if _, _, err := claims.AddDomainClaim(context.Background(), "srv-web", "a.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := claims.AddDomainClaim(context.Background(), "srv-web", "b.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	// Workspace count is now 4 (2 other + 2 own), cap 4: projected = 4 - 2 + 2 = 4.
	if err := svc.ensureHostsClaimable(context.Background(), newApp); err != nil {
		t.Fatalf("re-apply of the App's own hosts must not be double-counted: %v", err)
	}
}

// --- Certificate reason (w3/m85) ---

// acmeScheme registers the cert-manager kinds as unstructured so the fake
// client can serve them. The real backend never registers them either — it
// reads them unstructured through the discovery-backed RESTMapper — so this
// only teaches the FAKE client the kinds a real cluster would already know.
func acmeScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	for _, gvk := range []schema2.GroupVersionKind{acmeChallengeGVK, acmeOrderGVK, certManagerCertificateGVK} {
		list := gvk
		list.Kind += "List"
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(list, &unstructured.UnstructuredList{})
	}
	return scheme
}

func acmeObject(gvk schema2.GroupVersionKind, namespace, name string, spec, status map[string]any) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec, "status": status}}
	obj.SetGroupVersionKind(gvk)
	obj.SetNamespace(namespace)
	obj.SetName(name)
	return obj
}

// acmeService builds a Service whose fake client knows the cert-manager kinds
// and holds objs, alongside the given Apps.
func acmeService(apps []*appv1alpha1.App, objs ...client.Object) *Service {
	all := make([]client.Object, 0, len(apps)+len(objs))
	for _, a := range apps {
		all = append(all, a)
	}
	all = append(all, objs...)
	cl := fake.NewClientBuilder().WithScheme(acmeScheme()).WithObjects(rendertest.Stamped(all...)...).Build()
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}, DomainTraffic: allowDomainTraffic{}}
}

// The motivating case (w3/037): a Cloudflare-proxied apex whose HTTP-01 solver
// answers 404. cert-manager records the reason on the Challenge; before m85 the
// tenant saw only "pending" and could not self-diagnose for 25 days.
func TestPendingDomainProjectsChallengeReason(t *testing.T) {
	const reason = "Waiting for HTTP-01 challenge propagation: wrong status code '404'"
	app := appWithHosts("web", "blockeden.xyz")
	svc := acmeService([]*appv1alpha1.App{app},
		acmeObject(acmeChallengeGVK, "default", "web-tls-1-2-3",
			map[string]any{"dnsName": "blockeden.xyz"},
			map[string]any{"state": "pending", "reason": reason}))

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if len(domains) != 1 {
		t.Fatalf("want 1 domain, got %d", len(domains))
	}
	if domains[0].CertificateStatus != "pending" {
		t.Fatalf("no TLS Secret => cert pending, got %q", domains[0].CertificateStatus)
	}
	if domains[0].CertificateReason != reason {
		t.Errorf("CertificateReason = %q, want %q", domains[0].CertificateReason, reason)
	}
}

// A Challenge for a DIFFERENT host on the same App must not be borrowed: each
// custom domain gets its own certificate and its own diagnosis.
func TestCertificateReasonMatchesOnlyItsOwnHost(t *testing.T) {
	app := appWithHosts("web", "a.example.com", "b.example.com")
	svc := acmeService([]*appv1alpha1.App{app},
		acmeObject(acmeChallengeGVK, "default", "chal-a",
			map[string]any{"dnsName": "a.example.com"},
			map[string]any{"reason": "only A is broken"}))

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	byHost := map[string]string{}
	for _, d := range domains {
		byHost[d.Name] = d.CertificateReason
	}
	if byHost["a.example.com"] != "only A is broken" {
		t.Errorf("a.example.com reason = %q", byHost["a.example.com"])
	}
	if byHost["b.example.com"] != "" {
		t.Errorf("b.example.com borrowed a sibling's reason: %q", byHost["b.example.com"])
	}
}

// An issued certificate has nothing to explain — the reason must be absent even
// when a stale Challenge object is still lying around.
func TestVerifiedDomainCarriesNoCertificateReason(t *testing.T) {
	app := appWithHosts("web", "good.example.com")
	svc := acmeService([]*appv1alpha1.App{app},
		tlsSecret("default", app.Spec.TLSSecretNameFor(app.Name, "", "good.example.com")),
		acmeObject(acmeChallengeGVK, "default", "stale",
			map[string]any{"dnsName": "good.example.com"},
			map[string]any{"reason": "stale reason from a previous attempt"}))

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if domains[0].CertificateStatus != "verified" {
		t.Fatalf("TLS Secret present => cert verified, got %q", domains[0].CertificateStatus)
	}
	if domains[0].CertificateReason != "" {
		t.Errorf("verified domain must carry no reason, got %q", domains[0].CertificateReason)
	}
}

// A renewal that keeps failing leaves the old certificate in the Secret. The
// domain reads as issued up to that certificate's end date, and past it as not
// issued, with cert-manager's reason, on every surface.
func TestExpiredCertificateReadsAsNotIssued(t *testing.T) {
	const reason = "Waiting for HTTP-01 challenge propagation: wrong status code '404'"
	end := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	app := appWithHosts("web", "shop.example.com")
	svc := acmeService([]*appv1alpha1.App{app},
		tlsSecretUntil(t, "default", app.Spec.TLSSecretNameFor(app.Name, "", "shop.example.com"), end),
		acmeObject(acmeChallengeGVK, "default", "renewal",
			map[string]any{"dnsName": "shop.example.com"},
			map[string]any{"state": "pending", "reason": reason}))

	now := end
	svc.Clock = func() time.Time { return now }
	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if d := domains[0]; d.CertificateStatus != "verified" || d.ServerStatus != "active" || d.CertificateReason != "" {
		t.Errorf("before its end date = %q/%q/%q, want verified, active and no reason", d.CertificateStatus, d.ServerStatus, d.CertificateReason)
	}

	now = end.Add(time.Second)
	if domains, err = svc.ListDomains(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if d := domains[0]; d.CertificateStatus != "pending" || d.ServerStatus != "pending" {
		t.Errorf("past its end date = %q/%q, want pending/pending", d.CertificateStatus, d.ServerStatus)
	}
	assertCertificateReasonOnEverySurface(t, svc, "web", "shop.example.com", reason)
}

// Precedence: with no Challenge, a FAILED Order explains the stall. A valid or
// still-pending Order is not a diagnosis and must be ignored.
func TestCertificateReasonFallsBackToFailedOrder(t *testing.T) {
	app := appWithHosts("web", "ordered.example.com")
	svc := acmeService([]*appv1alpha1.App{app},
		acmeObject(acmeOrderGVK, "default", "order-1",
			map[string]any{"dnsNames": []any{"ordered.example.com"}},
			map[string]any{"state": "invalid", "reason": "authorization failed"}))

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if domains[0].CertificateReason != "authorization failed" {
		t.Errorf("CertificateReason = %q, want the failed Order's reason", domains[0].CertificateReason)
	}

	pending := acmeService([]*appv1alpha1.App{appWithHosts("web", "ordered.example.com")},
		acmeObject(acmeOrderGVK, "default", "order-1",
			map[string]any{"dnsNames": []any{"ordered.example.com"}},
			map[string]any{"state": "pending", "reason": "still working"}))
	domains, err = pending.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if domains[0].CertificateReason != "" {
		t.Errorf("a pending Order is not a diagnosis, got %q", domains[0].CertificateReason)
	}
}

// Last fallback: the Certificate's own not-Ready condition message, for stalls
// that never produced a Challenge or Order (issuer misconfig, rate limiting).
func TestCertificateReasonFallsBackToCertificateCondition(t *testing.T) {
	app := appWithHosts("web", "issuer.example.com")
	svc := acmeService([]*appv1alpha1.App{app},
		acmeObject(certManagerCertificateGVK, "default", app.Spec.TLSSecretNameFor(app.Name, "", "issuer.example.com"),
			map[string]any{"dnsNames": []any{"issuer.example.com"}},
			map[string]any{"conditions": []any{
				map[string]any{"type": "Ready", "status": "False", "message": "issuer letsencrypt-prod not found"},
			}}))

	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if domains[0].CertificateReason != "issuer letsencrypt-prod not found" {
		t.Errorf("CertificateReason = %q, want the Certificate condition message", domains[0].CertificateReason)
	}
}

// The reason is a hint layered over the authoritative Secret-based status. A
// cluster with no cert-manager CRDs — or a bex-api without the m85 RBAC — must
// degrade to exactly the pre-m85 behavior: an empty reason, never a failed read.
func TestCertificateReasonDegradesWhenACMEUnreadable(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "unknown.example.com"))
	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatalf("an unreadable ACME source must not fail the domain read: %v", err)
	}
	if domains[0].CertificateReason != "" {
		t.Errorf("want no reason, got %q", domains[0].CertificateReason)
	}
	if domains[0].CertificateStatus != "pending" {
		t.Errorf("status must be unchanged, got %q", domains[0].CertificateStatus)
	}
}

// REST, GraphQL, and MCP must report the SAME reason — the three-surface
// contract that keeps the vocabulary from drifting.
func TestCertificateReasonSurfaceParity(t *testing.T) {
	const reason = "Waiting for HTTP-01 challenge propagation: wrong status code '404'"
	app := appWithHosts("web", "blockeden.xyz")
	svc := acmeService([]*appv1alpha1.App{app},
		acmeObject(acmeChallengeGVK, "default", "chal",
			map[string]any{"dnsName": "blockeden.xyz"},
			map[string]any{"reason": reason}))
	assertCertificateReasonOnEverySurface(t, svc, "web", "blockeden.xyz", reason)
}

// w21/m618: a CA's CAA refusal reads in plain words naming the two values to
// add, identically on REST, GraphQL and MCP, whether it reached the Challenge
// (refused at validation) or the Certificate (refused at finalize).
func TestCertificateReasonNamesTheCAAValues(t *testing.T) {
	for name, obj := range map[string]func(app *appv1alpha1.App) client.Object{
		"refused at validation": func(*appv1alpha1.App) client.Object {
			return acmeObject(acmeChallengeGVK, "default", "chal",
				map[string]any{"dnsName": "shop.example.com", "issuerRef": map[string]any{"name": "google-trust-services"}},
				map[string]any{"state": "invalid", "reason": "CAA record for shop.example.com prevents issuance"})
		},
		"refused at finalize": func(app *appv1alpha1.App) client.Object {
			return acmeObject(certManagerCertificateGVK, "default", app.Spec.TLSSecretNameFor(app.Name, "", "shop.example.com"),
				map[string]any{"dnsNames": []any{"shop.example.com"}},
				map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False",
					"message": `Failed to finalize Order: 403 urn:ietf:params:acme:error:caa: CAA record for shop.example.com prevents issuance`}}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := appWithHosts("web", "shop.example.com")
			svc := acmeService([]*appv1alpha1.App{app}, obj(app))
			assertCertificateReasonOnEverySurface(t, svc, "web", "shop.example.com", caaRefusedReason)
		})
	}
	for _, value := range []string{"CAA", "letsencrypt.org", "pki.goog"} {
		if !strings.Contains(caaRefusedReason, value) {
			t.Errorf("the CAA reason must name %s: %q", value, caaRefusedReason)
		}
	}
}

// w21/m618: once the operator moved a host to the other CA, the first CA's
// Challenge and Order explain nothing about the attempt in flight. The reason
// comes from the Certificate's current issuer, or from the Certificate itself.
func TestCertificateReasonSkipsAnEarlierIssuer(t *testing.T) {
	app := appWithHosts("web", "shop.example.com")
	moved := acmeObject(certManagerCertificateGVK, "default", app.Spec.TLSSecretNameFor(app.Name, "", "shop.example.com"),
		map[string]any{"dnsNames": []any{"shop.example.com"}, "issuerRef": map[string]any{"name": "google-trust-services"}},
		map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False", "message": "Issuing certificate as Secret does not exist"}}})
	refused := acmeObject(acmeChallengeGVK, "default", "chal-le",
		map[string]any{"dnsName": "shop.example.com", "issuerRef": map[string]any{"name": "letsencrypt-prod"}},
		map[string]any{"state": "invalid", "reason": "CAA record for shop.example.com prevents issuance"})
	failedOrder := acmeObject(acmeOrderGVK, "default", "order-le",
		map[string]any{"dnsNames": []any{"shop.example.com"}, "issuerRef": map[string]any{"name": "letsencrypt-prod"}},
		map[string]any{"state": "invalid", "reason": "authorization failed"})

	svc := acmeService([]*appv1alpha1.App{app}, moved, refused, failedOrder)
	domains, err := svc.ListDomains(context.Background(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if got := domains[0].CertificateReason; got != "Issuing certificate as Secret does not exist" {
		t.Errorf("CertificateReason = %q, want the Certificate's own, not the earlier CA's refusal", got)
	}

	const pending = "Waiting for HTTP-01 challenge propagation: wrong status code '404'"
	current := acmeObject(acmeChallengeGVK, "default", "chal-gts",
		map[string]any{"dnsName": "shop.example.com", "issuerRef": map[string]any{"name": "google-trust-services"}},
		map[string]any{"state": "pending", "reason": pending})
	svc = acmeService([]*appv1alpha1.App{appWithHosts("web", "shop.example.com")}, moved.DeepCopy(), refused.DeepCopy(), current)
	if domains, err = svc.ListDomains(context.Background(), "web"); err != nil {
		t.Fatal(err)
	}
	if got := domains[0].CertificateReason; got != pending {
		t.Errorf("CertificateReason = %q, want the current issuer's Challenge %q", got, pending)
	}
}

// assertCertificateReasonOnEverySurface reads host's certificate on REST,
// GraphQL and MCP and wants each to say pending, with want as the reason.
func assertCertificateReasonOnEverySurface(t *testing.T, svc *Service, serviceID, host, want string) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/"+serviceID+"/custom-domains/"+host, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST get = %d: %s", rec.Code, rec.Body)
	}
	var rest renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}
	if rest.CertificateReason != want {
		t.Errorf("REST certificateReason = %q, want %q", rest.CertificateReason, want)
	}
	if rest.CertificateStatus != "pending" {
		t.Errorf("REST certificateStatus = %q, want pending", rest.CertificateStatus)
	}

	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(), RequestString: `{
		customDomain(id: "` + serviceID + `", name: "` + host + `") { certificateStatus certificateReason }
	}`})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL get: %v", gql.Errors)
	}
	gqlDomain := gql.Data.(map[string]any)["customDomain"].(map[string]any)
	if gqlDomain["certificateReason"] != want {
		t.Errorf("GraphQL certificateReason = %v, want %q", gqlDomain["certificateReason"], want)
	}
	if gqlDomain["certificateStatus"] != "pending" {
		t.Errorf("GraphQL certificateStatus = %v, want pending", gqlDomain["certificateStatus"])
	}

	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpDomain := call("get_custom_domain", map[string]any{"serviceId": serviceID, "name": host})
	if mcpDomain["certificateReason"] != want {
		t.Errorf("MCP certificateReason = %v, want %q", mcpDomain["certificateReason"], want)
	}
	if mcpDomain["certificateStatus"] != "pending" {
		t.Errorf("MCP certificateStatus = %v, want pending", mcpDomain["certificateStatus"])
	}
}

// An issued certificate must keep the pre-m85 wire shape byte-for-byte: the
// REST field is omitted entirely and GraphQL resolves it to null.
func TestCertificateReasonAbsentWhenIssued(t *testing.T) {
	app := appWithHosts("web", "good.example.com")
	svc := acmeService([]*appv1alpha1.App{app}, tlsSecret("default", app.Spec.TLSSecretNameFor(app.Name, "", "good.example.com")))

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains/good.example.com", nil))
	if strings.Contains(rec.Body.String(), "certificateReason") {
		t.Errorf("issued domain must omit certificateReason: %s", rec.Body)
	}

	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(), RequestString: `{
		customDomain(id: "web", name: "good.example.com") { certificateReason }
	}`})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL get: %v", gql.Errors)
	}
	gqlDomain := gql.Data.(map[string]any)["customDomain"].(map[string]any)
	if gqlDomain["certificateReason"] != nil {
		t.Errorf("GraphQL certificateReason = %v, want null", gqlDomain["certificateReason"])
	}
}

// w4/m965: a custom domain still pending DNS lets the platform subdomain turn
// off, as Render's rule asks only for "at least one custom domain"; with none
// the refusal says what to do in Render's words, never naming the field
// (w4/142).
func TestDisablingTheSubdomainNeedsAnyCustomDomain(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, managedApp("web", "srv-1"))

	_, err := svc.SetSubdomainPolicy(context.Background(), "web", appv1alpha1.SubdomainPolicyDisabled)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("no custom domain: err = %v, want a 400", err)
	}
	if msg := err.Error(); !strings.Contains(msg, "add a custom domain before disabling the platform subdomain") ||
		strings.Contains(msg, "renderSubdomainPolicy") {
		t.Fatalf("message = %q, want Render's add-a-custom-domain rule", msg)
	}

	if _, err := svc.AddDomain(context.Background(), "web", "app.qa-example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if claims.claims["app.qa-example.com"].ClaimState != "pending" {
		t.Fatalf("claim = %+v, want pending", claims.claims["app.qa-example.com"])
	}
	if _, err := svc.SetSubdomainPolicy(context.Background(), "web", appv1alpha1.SubdomainPolicyDisabled); err != nil {
		t.Fatalf("a pending custom domain: %v, want the subdomain off", err)
	}
	if got := getApp(t, cl, "web").Spec.SubdomainPolicy; got != appv1alpha1.SubdomainPolicyDisabled {
		t.Fatalf("spec.subdomainPolicy = %q, want disabled", got)
	}
}

// w4/190: the live probe's accepted names become 400s, the refused set stays
// refused, and a normal custom domain still adds.
func TestCustomDomainRefusesPlatformHostsIPsAndBareNames(t *testing.T) {
	svc, _ := newBaseDomainService("onbex.co", "dashboard.bex.co", sampleApp("web"))
	svc.PlatformHosts = []string{"api.bex.co", "ssh.bex.co"}
	for _, host := range []string{
		"api.bex.co", "auth.bex.co", "bex.co", "dashboard.bex.co", "ssh.bex.co", // platform
		"localhost", "127.0.0.1", "10.0.0.8", "::1", // not domains
		"x.onbex.co", "onbex.co", "*.*.qa-l7.example.com", "qa_l7.example.com", // refused before
	} {
		if _, err := svc.AddDomain(context.Background(), "web", host); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("AddDomain(%q) = %v, want 400", host, err)
		}
	}
	if _, err := svc.AddDomain(context.Background(), "web", "QA-L7.Example.COM."); err != nil {
		t.Fatalf("a real custom domain = %v", err)
	}
}

// TestApexARecordFallbackIsTheCommittedEdgeAddress: an apex domain's A-record
// fallback is the one committed edge address, BEX_EDGE_IPV4, on REST, GraphQL
// and MCP alike, as Render names its load balancer IP 216.24.57.1 (w4/740).
// It is not resolved from the platform host, which can answer more than one
// address, IPv6 included. A subdomain never carries it, and an installation
// that commits no address shows none.
func TestApexARecordFallbackIsTheCommittedEdgeAddress(t *testing.T) {
	const edge = "203.0.113.10"
	svc, _ := newService(nil, sampleApp("web"))
	svc.BaseDomain = "onbex.co"
	svc.EdgeIPv4 = edge
	ctx := context.Background()
	if _, err := svc.AddDomain(ctx, "web", "foo.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}

	wantEdge := func(surface, name string, got any) {
		t.Helper()
		var addrs []string
		switch v := got.(type) {
		case []any:
			for _, a := range v {
				s, _ := a.(string)
				addrs = append(addrs, s)
			}
		case nil:
		default:
			t.Fatalf("%s %s edgeAddresses has type %T", surface, name, got)
		}
		want := []string{edge}
		if name == "www.foo.com" {
			want = nil
		}
		if !slices.Equal(addrs, want) {
			t.Errorf("%s %s edgeAddresses = %v, want %v", surface, name, addrs, want)
		}
	}

	// REST: the list and the single read.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains", nil))
	var list []struct {
		CustomDomain map[string]any `json:"customDomain"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 2 {
		t.Fatalf("REST list: %v len=%d (%s)", err, len(list), rec.Body)
	}
	for _, item := range list {
		d := item.CustomDomain
		name := d["name"].(string)
		if _, present := d["edgeAddresses"]; name == "www.foo.com" && present {
			t.Errorf("REST www.foo.com carries edgeAddresses %v, want the key absent", d["edgeAddresses"])
		}
		wantEdge("REST list", name, d["edgeAddresses"])
	}
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains/foo.com", nil))
	var one map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatalf("REST get: %v (%s)", err, rec.Body)
	}
	wantEdge("REST get", "foo.com", one["edgeAddresses"])

	// GraphQL.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ customDomains(id: "web") { name edgeAddresses } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("customDomains: %v", res.Errors)
	}
	for _, d := range res.Data.(map[string]any)["customDomains"].([]any) {
		m := d.(map[string]any)
		wantEdge("GraphQL", m["name"].(string), m["edgeAddresses"])
	}

	// MCP: list and get.
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpList := call("list_custom_domains", map[string]any{"serviceId": "web"})
	domains, _ := mcpList["customDomains"].([]any)
	if len(domains) != 2 {
		t.Fatalf("list_custom_domains: want the pair, got %v", mcpList)
	}
	for _, d := range domains {
		m := d.(map[string]any)
		wantEdge("MCP list", m["name"].(string), m["edgeAddresses"])
	}
	got := call("get_custom_domain", map[string]any{"serviceId": "web", "name": "foo.com"})
	wantEdge("MCP get", "foo.com", got["edgeAddresses"])

	// No committed address: no A-record fallback anywhere.
	svc.EdgeIPv4 = ""
	view, err := svc.GetDomain(ctx, "web", "foo.com")
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if view.EdgeAddresses != nil || toRenderCustomDomain(view).EdgeAddresses != nil {
		t.Errorf("no BEX_EDGE_IPV4: edgeAddresses = %v, want none", view.EdgeAddresses)
	}
}

// Render's {customDomainIdOrName}: a managed domain reports its minted cdm- id,
// and get/verify/delete resolve either that id or the hostname (w4/389).
func TestManagedDomainResolvesByIDOrName(t *testing.T) {
	ctx := context.Background()
	claims := newMemoryDomainClaimStore()
	svc, cl := newService(claims, managedApp("web", "srv-1"))
	if _, err := svc.AddDomain(ctx, "web", "app.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	claim := claims.claims["app.example.com"]
	claim.ID = id.New(id.Domain)
	claims.claims["app.example.com"] = claim

	byID, err := svc.GetDomain(ctx, "web", claim.ID)
	if err != nil {
		t.Fatalf("GetDomain by id: %v", err)
	}
	if byID.ID != claim.ID || byID.Name != "app.example.com" {
		t.Fatalf("by id = %+v, want id %s name app.example.com", byID, claim.ID)
	}
	if got := toRenderCustomDomain(byID).ID; got != claim.ID {
		t.Fatalf("customDomain.id = %q, want %s", got, claim.ID)
	}
	byName, err := svc.GetDomain(ctx, "web", "app.example.com")
	if err != nil || byName.ID != claim.ID {
		t.Fatalf("by name = %+v, %v; want id %s", byName, err, claim.ID)
	}
	if _, err := svc.GetDomain(ctx, "web", id.New(id.Domain)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown cdm- id => not found, got %v", err)
	}
	if err := svc.DeleteDomain(ctx, "web", claim.ID); err != nil {
		t.Fatalf("DeleteDomain by id: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Hosts; len(got) != 0 {
		t.Fatalf("spec.hosts after delete by id = %v, want empty", got)
	}
}

// w21/048: the form the dashboard's Add Custom Domain dialog sends is the
// stored form below. Whether a name is accepted is pinned by the shared corpus
// (testdata/validation/custom-domain.json, TestCustomDomainCorpus), which the
// dialog's own check is asserted against too.
func TestCustomDomainDialogVectors(t *testing.T) {
	for raw, want := range map[string]string{
		"www.example.com":              "www.example.com",
		"QA-20261110.EXAMPLE.COM":      "qa-20261110.example.com",
		"qa-20261110.example.xn--p1ai": "qa-20261110.example.xn--p1ai", // .рф
		"xn--80ak6aa92e.com":           "xn--80ak6aa92e.com",
		"qa-20261110.example.com.":     "qa-20261110.example.com", // one trailing dot is dropped
		"  www.example.com  ":          "www.example.com",
		"a.b.c.d.example.co.uk":        "a.b.c.d.example.co.uk",
		"*.example.com":                "*.example.com", // a wildcard (w4/m326)
		"*.QA-20261110.Example.com":    "*.qa-20261110.example.com",
	} {
		got, err := claimableHostname(raw)
		if err != nil || got != want {
			t.Errorf("claimableHostname(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"foo.*.example.com", "*.*.example.com", "*.co.uk", // not a single leading *. over a registered name
		"co.uk", // a public suffix: the server's rule, answered in the dialog
		strings.Repeat("a", 64) + ".example.com",
		"example.123", "qa-20261110.example.123",
		"192.168.0.1", "localhost", "example",
		"not a domain", "https://www.example.com", "www.example.com/path", "www.example.com:8080",
		".example.com", "-bad.example.com", "bad-.example.com", "bücher.de", "example.com..",
	} {
		if got, err := claimableHostname(raw); err == nil {
			t.Errorf("claimableHostname(%q) = %q; the dialog's table says refused", raw, got)
		}
	}
}

// TestClaimDeclarationsDropTheOwnPlatformHost pins w4/558's create/Blueprint
// half: a re-stated own platform subdomain never becomes a managed claim that
// could not verify, while the custom domains beside it still do.
func TestClaimDeclarationsDropTheOwnPlatformHost(t *testing.T) {
	svc, _ := newBaseDomainService("onbex.co", "", sampleApp("web"))
	app := sampleApp("web")
	app.Spec.Hosts = []string{"web.onbex.co", "www.example.com"}
	got := svc.claimDeclarations(app)
	if len(got) != 1 || got[0].Host != "www.example.com" {
		t.Fatalf("claimDeclarations = %+v, want only www.example.com", got)
	}
}

// w22/m829: when a redirecting sibling verifies before its canonical target,
// projectDomainClaims must still project spec.HostRedirects[sibling]=canonical
// so the sibling routes on the redirect Ingress and never serves directly.
func TestHalfVerifiedRedirectingSiblingProjectsRedirect(t *testing.T) {
	for _, tc := range []struct {
		name      string
		canonical string
		sibling   string
	}{
		{"apex canonical, www verifies first", "example.com", "www.example.com"},
		{"www canonical, apex verifies first", "www.example.com", "example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			claims := newMemoryDomainClaimStore()
			svc, cl := newService(claims, managedApp("web", "srv-1"))

			if _, err := svc.AddDomain(ctx, "web", tc.canonical); err != nil {
				t.Fatalf("AddDomain(%s): %v", tc.canonical, err)
			}
			// Verify ONLY the auto-paired redirecting sibling while canonical stays pending.
			if _, err := svc.VerifyDomain(ctx, "web", tc.sibling); err != nil {
				t.Fatalf("VerifyDomain(%s): %v", tc.sibling, err)
			}

			app := getApp(t, cl, "web")
			if !slices.Equal(app.Spec.Hosts, []string{tc.sibling}) {
				t.Fatalf("half-verified spec.Hosts = %v, want [%s]", app.Spec.Hosts, tc.sibling)
			}
			if got := app.Spec.HostRedirects; len(got) != 1 || got[tc.sibling] != tc.canonical {
				t.Fatalf("half-verified spec.HostRedirects = %v, want map[%s:%s]", got, tc.sibling, tc.canonical)
			}

			// Verifying the canonical target keeps the redirect and adds canonical.
			if _, err := svc.VerifyDomain(ctx, "web", tc.canonical); err != nil {
				t.Fatalf("VerifyDomain(%s): %v", tc.canonical, err)
			}
			app = getApp(t, cl, "web")
			if !slices.Contains(app.Spec.Hosts, tc.canonical) || !slices.Contains(app.Spec.Hosts, tc.sibling) {
				t.Fatalf("both-verified spec.Hosts = %v, want both %s and %s", app.Spec.Hosts, tc.canonical, tc.sibling)
			}
			if got := app.Spec.HostRedirects; len(got) != 1 || got[tc.sibling] != tc.canonical {
				t.Fatalf("both-verified spec.HostRedirects = %v, want map[%s:%s]", got, tc.sibling, tc.canonical)
			}

			// Explicitly re-adding the sibling clears its redirect so both serve directly.
			if _, err := svc.AddDomain(ctx, "web", tc.sibling); err != nil {
				t.Fatalf("explicit AddDomain(%s): %v", tc.sibling, err)
			}
			if got := getApp(t, cl, "web").Spec.HostRedirects; len(got) != 0 {
				t.Fatalf("after explicit re-add spec.HostRedirects = %v, want empty", got)
			}
		})
	}
}

// w22/m831: storeless AddDomain surfaces the specific conflicting A/AAAA reason
// when DNS points at the edge alongside a conflicting record, while ordinary
// unpointed DNS keeps the standard setup instruction.
func TestStorelessAddDomainSurfacesConflictReason(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		addrs    []string
		wantSub  string
		wantFail bool
	}{
		{"conflicting AAAA", []string{"49.12.20.236", "2001:db8::1"}, "AAAA", true},
		{"conflicting extra A", []string{"49.12.20.236", "198.51.100.9"}, "extra A records", true},
		{"ordinary unpointed", []string{"198.51.100.9"}, "create ALIAS @ with value web.onbex.co", true},
		{"clean edge IPv4", []string{"49.12.20.236"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(nil, sampleApp("web"))
			svc.BaseDomain = "onbex.co"
			svc.DomainTraffic = systemDomainTrafficChecker{resolver: fakeDomainResolver{
				addrs: map[string][]string{
					"example.com":  tc.addrs,
					"web.onbex.co": {"49.12.20.236"},
				},
			}}
			_, err := svc.AddDomain(ctx, "web", "example.com")
			if !tc.wantFail {
				if err != nil {
					t.Fatalf("AddDomain: unexpected error %v", err)
				}
				return
			}
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("AddDomain err = %v, want core.ErrConflict", err)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("AddDomain err = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
}

// assertVerificationReasonOnEverySurface reads host's verificationStatus and
// verificationReason across REST (get + list), GraphQL (customDomain +
// customDomains), and MCP (get_custom_domain + list_custom_domains).
func assertVerificationReasonOnEverySurface(t *testing.T, svc *Service, serviceID, host, wantStatus, wantReason string) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	handler := validated(t, mux)

	// REST GET single
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/"+serviceID+"/custom-domains/"+host, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST get = %d: %s", rec.Code, rec.Body)
	}
	if wantReason == "" && strings.Contains(rec.Body.String(), "verificationReason") {
		t.Errorf("REST get must omit verificationReason when empty/verified: %s", rec.Body)
	}
	var restOne renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &restOne); err != nil {
		t.Fatal(err)
	}
	if restOne.VerificationStatus != wantStatus || restOne.VerificationReason != wantReason {
		t.Errorf("REST get = (%q, %q), want (%q, %q)", restOne.VerificationStatus, restOne.VerificationReason, wantStatus, wantReason)
	}

	// REST GET list
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, httptest.NewRequest("GET", "/v1/services/"+serviceID+"/custom-domains", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("REST list = %d: %s", listRec.Code, listRec.Body)
	}
	var restList []customDomainWithCursor
	if err := json.Unmarshal(listRec.Body.Bytes(), &restList); err != nil {
		t.Fatal(err)
	}
	foundREST := false
	for _, item := range restList {
		if item.CustomDomain.Name == host {
			foundREST = true
			if item.CustomDomain.VerificationStatus != wantStatus || item.CustomDomain.VerificationReason != wantReason {
				t.Errorf("REST list = (%q, %q), want (%q, %q)", item.CustomDomain.VerificationStatus, item.CustomDomain.VerificationReason, wantStatus, wantReason)
			}
		}
	}
	if !foundREST {
		t.Fatalf("REST list missing host %q: %s", host, listRec.Body)
	}
	if wantReason == "" {
		var rawList []map[string]any
		if err := json.Unmarshal(listRec.Body.Bytes(), &rawList); err != nil {
			t.Fatal(err)
		}
		for _, item := range rawList {
			cd := item["customDomain"].(map[string]any)
			if cd["name"] == host {
				if _, present := cd["verificationReason"]; present {
					t.Errorf("REST list must omit verificationReason for %q: %v", host, cd)
				}
			}
		}
	}

	// GraphQL customDomain + customDomains
	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{Schema: gqlSchema, Context: context.Background(), RequestString: `{
		customDomain(id: "` + serviceID + `", name: "` + host + `") { verificationStatus verificationReason }
		customDomains(id: "` + serviceID + `") { name verificationStatus verificationReason }
	}`})
	if len(gql.Errors) != 0 {
		t.Fatalf("GraphQL query: %v", gql.Errors)
	}
	data := gql.Data.(map[string]any)
	checkGQLObj := func(label string, obj map[string]any) {
		if obj["verificationStatus"] != wantStatus {
			t.Errorf("GraphQL %s verificationStatus = %v, want %q", label, obj["verificationStatus"], wantStatus)
		}
		if wantReason == "" {
			if obj["verificationReason"] != nil {
				t.Errorf("GraphQL %s verificationReason = %v, want nil", label, obj["verificationReason"])
			}
		} else if obj["verificationReason"] != wantReason {
			t.Errorf("GraphQL %s verificationReason = %v, want %q", label, obj["verificationReason"], wantReason)
		}
	}
	checkGQLObj("customDomain", data["customDomain"].(map[string]any))
	foundGQL := false
	for _, raw := range data["customDomains"].([]any) {
		obj := raw.(map[string]any)
		if obj["name"] == host {
			foundGQL = true
			checkGQLObj("customDomains", obj)
		}
	}
	if !foundGQL {
		t.Fatalf("GraphQL customDomains missing host %q", host)
	}

	// MCP get_custom_domain + list_custom_domains
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	checkMCPObj := func(label string, obj map[string]any) {
		if obj["verificationStatus"] != wantStatus {
			t.Errorf("MCP %s verificationStatus = %v, want %q", label, obj["verificationStatus"], wantStatus)
		}
		if wantReason == "" {
			if _, present := obj["verificationReason"]; present {
				t.Errorf("MCP %s must omit verificationReason when empty/verified: %v", label, obj)
			}
		} else if obj["verificationReason"] != wantReason {
			t.Errorf("MCP %s verificationReason = %v, want %q", label, obj["verificationReason"], wantReason)
		}
	}
	checkMCPObj("get_custom_domain", call("get_custom_domain", map[string]any{"serviceId": serviceID, "name": host}))
	mcpList := call("list_custom_domains", map[string]any{"serviceId": serviceID})
	foundMCP := false
	for _, raw := range mcpList["customDomains"].([]any) {
		obj := raw.(map[string]any)
		if obj["name"] == host {
			foundMCP = true
			checkMCPObj("list_custom_domains", obj)
		}
	}
	if !foundMCP {
		t.Fatalf("MCP list_custom_domains missing host %q", host)
	}
}

// w22/m831: conflicting AAAA and foreign A records are rejected on Verify with
// an identical additive verificationReason across REST, GraphQL, and MCP,
// cleared on unpointed checks, and cleared upon clean recovery to verified.
func TestVerificationConflictCrossSurfaceAndRecovery(t *testing.T) {
	const platform = "web.onbex.co"
	for _, tc := range []struct {
		name           string
		conflictAddrs  []string
		recoveredAddrs []string
		platformAddrs  []string
		wantReason     string
	}{
		{
			name:           "conflicting AAAA",
			conflictAddrs:  []string{"49.12.20.236", "2001:db8::1"},
			recoveredAddrs: []string{"49.12.20.236"},
			platformAddrs:  []string{"49.12.20.236"},
			wantReason:     verificationReasonConflictingAAAA,
		},
		{
			name:           "conflicting extra A",
			conflictAddrs:  []string{"49.12.20.236", "198.51.100.9"},
			recoveredAddrs: []string{"49.12.20.236", "49.12.20.237"},
			platformAddrs:  []string{"49.12.20.236", "49.12.20.237"},
			wantReason:     verificationReasonConflictingA,
		},
		{
			name:           "conflicting A and AAAA",
			conflictAddrs:  []string{"49.12.20.236", "198.51.100.9", "2001:db8::1"},
			recoveredAddrs: []string{"49.12.20.236"},
			platformAddrs:  []string{"49.12.20.236"},
			wantReason:     verificationReasonConflictingAAndAAAA,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			claims := newMemoryDomainClaimStore()
			svc, cl := newService(claims, managedApp("web", "srv-1"))
			svc.BaseDomain = "onbex.co"
			resolver := &fakeDomainResolver{
				addrs: map[string][]string{
					platform:          tc.platformAddrs,
					"app.example.com": {"198.51.100.50"}, // initially unpointed
				},
			}
			svc.DomainTraffic = systemDomainTrafficChecker{resolver: resolver}

			if _, err := svc.AddDomain(ctx, "web", "app.example.com"); err != nil {
				t.Fatalf("AddDomain: %v", err)
			}

			// 1. Ordinary unpointed DNS stays unverified with no verificationReason.
			if view, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil || view.VerificationStatus != "unverified" || view.VerificationReason != "" {
				t.Fatalf("ordinary unpointed VerifyDomain = %+v err=%v", view, err)
			}
			assertVerificationReasonOnEverySurface(t, svc, "web", "app.example.com", "unverified", "")

			// 2. Conflicting record alongside edge IPv4 fails verification and surfaces verificationReason on every surface.
			resolver.addrs["app.example.com"] = tc.conflictAddrs
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains/app.example.com/verify", nil))
			if rec.Code != http.StatusAccepted {
				t.Fatalf("REST verify = %d: %s", rec.Code, rec.Body)
			}
			if hosts := getApp(t, cl, "web").Spec.Hosts; len(hosts) != 0 {
				t.Fatalf("conflicting domain must not project to spec.hosts: %v", hosts)
			}
			assertVerificationReasonOnEverySurface(t, svc, "web", "app.example.com", "unverified", tc.wantReason)

			// GraphQL verifyCustomDomain and MCP verify_custom_domain return the fresh verificationReason directly.
			gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			gqlRes := graphql.Do(graphql.Params{Schema: gqlSchema, Context: ctx, RequestString: `mutation {
				verifyCustomDomain(id: "web", name: "app.example.com") { verificationStatus verificationReason }
			}`})
			if len(gqlRes.Errors) != 0 {
				t.Fatalf("GraphQL verifyCustomDomain: %v", gqlRes.Errors)
			}
			gqlVerified := gqlRes.Data.(map[string]any)["verifyCustomDomain"].(map[string]any)
			if gqlVerified["verificationStatus"] != "unverified" || gqlVerified["verificationReason"] != tc.wantReason {
				t.Fatalf("GraphQL verifyCustomDomain = %v, want unverified + %q", gqlVerified, tc.wantReason)
			}

			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()
			mcpVerified := call("verify_custom_domain", map[string]any{"serviceId": "web", "name": "app.example.com"})
			if mcpVerified["verificationStatus"] != "unverified" || mcpVerified["verificationReason"] != tc.wantReason {
				t.Fatalf("MCP verify_custom_domain = %v, want unverified + %q", mcpVerified, tc.wantReason)
			}

			// 3. Reverting DNS to ordinary unpointed clears the stale conflict reason.
			resolver.addrs["app.example.com"] = []string{"198.51.100.50"}
			if view, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil || view.VerificationReason != "" {
				t.Fatalf("unpointed VerifyDomain must clear reason: %+v err=%v", view, err)
			}
			assertVerificationReasonOnEverySurface(t, svc, "web", "app.example.com", "unverified", "")

			// 4. Re-introduce conflict, then remove it: Verify promotes to verified and clears verificationReason everywhere.
			resolver.addrs["app.example.com"] = tc.conflictAddrs
			if _, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil {
				t.Fatalf("re-conflict VerifyDomain: %v", err)
			}
			resolver.addrs["app.example.com"] = tc.recoveredAddrs
			if view, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil || view.VerificationStatus != "verified" || view.VerificationReason != "" {
				t.Fatalf("recovered VerifyDomain = %+v err=%v, want verified + empty reason", view, err)
			}
			if hosts := getApp(t, cl, "web").Spec.Hosts; !slices.Equal(hosts, []string{"app.example.com"}) {
				t.Fatalf("recovered spec.hosts = %v, want [app.example.com]", hosts)
			}
			assertVerificationReasonOnEverySurface(t, svc, "web", "app.example.com", "verified", "")
		})
	}
}

func TestVerifyDomainStampsCertRetryWithCooldownAndSafetyGuards(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	claims := newMemoryDomainClaimStore()
	app := managedApp("web", "srv-1")
	app.Spec.Subdomain = "web"
	svc, cl := newService(claims, app)
	svc.BaseDomain = "onbex.co"
	svc.Clock = func() time.Time { return now }
	kicks := 0
	svc.Kick = func() { kicks++ }
	resolver := &fakeDomainResolver{
		addrs: map[string][]string{
			"web.onbex.co":    {"49.12.20.236"},
			"app.example.com": {"49.12.20.236"},
		},
	}
	svc.DomainTraffic = systemDomainTrafficChecker{resolver: resolver}

	if _, err := svc.AddDomain(ctx, "web", "app.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	// 1. Initial promotion pending -> verified does NOT stamp a manual TLS retry
	// (the operator will create a fresh Certificate with failedIssuanceAttempts == 0).
	promoted, err := svc.VerifyDomain(ctx, "web", "app.example.com")
	if err != nil || promoted.VerificationStatus != "verified" || promoted.CertificateStatus != "pending" {
		t.Fatalf("initial promotion = %+v err=%v", promoted, err)
	}
	if got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web")); got != nil {
		t.Fatalf("initial promotion must not stamp cert retry: %v", got)
	}
	if kicks != 1 {
		t.Fatalf("initial promotion kicks = %d, want 1", kicks)
	}

	// 2. Verify on verified-DNS + cert-pending with healthy DNS stamps retry and kicks.
	now = now.Add(2 * time.Minute)
	view, err := svc.VerifyDomain(ctx, "web", "app.example.com")
	if err != nil || view.VerificationStatus != "verified" || view.CertificateStatus != "pending" {
		t.Fatalf("retry verify = %+v err=%v", view, err)
	}
	got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if !got["app.example.com"].Equal(now) {
		t.Fatalf("retry timestamp = %v, want %v", got["app.example.com"], now)
	}
	if kicks != 2 {
		t.Fatalf("post-retry kicks = %d, want 2", kicks)
	}

	// 3. Repeated call within 60s cooldown is idempotent: no patch, no kick.
	firstStamp := now
	now = now.Add(59 * time.Second)
	if _, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil {
		t.Fatalf("cooldown verify: %v", err)
	}
	got = appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if !got["app.example.com"].Equal(firstStamp) {
		t.Fatalf("cooldown bypassed: timestamp moved to %v, want %v", got["app.example.com"], firstStamp)
	}
	if kicks != 2 {
		t.Fatalf("cooldown call kicked operator: kicks = %d, want 2", kicks)
	}

	// 4. After 60s, if live DNS no longer points here (or has a conflicting AAAA),
	// Verify must NOT stamp a retry and must NOT demote the verified claim.
	now = firstStamp.Add(appv1alpha1.CertRetryCooldown)
	for _, badAddrs := range [][]string{{"198.51.100.99"}, {"49.12.20.236", "2001:db8::1"}} {
		resolver.addrs["app.example.com"] = badAddrs
		v, err := svc.VerifyDomain(ctx, "web", "app.example.com")
		if err != nil || v.VerificationStatus != "verified" {
			t.Fatalf("unpointed verify(%v) = %+v err=%v, want verified", badAddrs, v, err)
		}
		got = appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
		if !got["app.example.com"].Equal(firstStamp) {
			t.Fatalf("unpointed DNS(%v) stamped retry: %v != %v", badAddrs, got["app.example.com"], firstStamp)
		}
		if kicks != 2 {
			t.Fatalf("unpointed DNS(%v) kicked operator: kicks = %d, want 2", badAddrs, kicks)
		}
	}

	// 5. Restore healthy DNS after cooldown: Verify advances the stamp and kicks,
	// pruning any stale host that is no longer on the App.
	stored := getApp(t, cl, "web")
	stored.Annotations[appv1alpha1.AnnotationCertRetryRequests] =
		`{"app.example.com":"` + firstStamp.Format(time.RFC3339) + `","stale.example.com":"2026-12-07T09:00:00Z"}`
	if err := cl.Update(ctx, stored); err != nil {
		t.Fatal(err)
	}
	resolver.addrs["app.example.com"] = []string{"49.12.20.236"}
	if _, err := svc.VerifyDomain(ctx, "web", "app.example.com"); err != nil {
		t.Fatalf("post-cooldown verify: %v", err)
	}
	got = appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if len(got) != 1 || !got["app.example.com"].Equal(now) {
		t.Fatalf("post-cooldown stamps = %v, want only app.example.com=%v", got, now)
	}
	if kicks != 3 {
		t.Fatalf("post-cooldown kicks = %d, want 3", kicks)
	}

	// 6. Once the TLS Secret is issued, Verify must NOT stamp a retry even past cooldown.
	secondStamp := now
	now = now.Add(2 * time.Minute)
	secretName := getApp(t, cl, "web").Spec.TLSSecretNameFor("web", "onbex.co", "app.example.com")
	certificateEnd := now.AddDate(0, 0, 90)
	if err := cl.Create(ctx, tlsSecretUntil(t, "default", secretName, certificateEnd)); err != nil {
		t.Fatal(err)
	}
	issuedView, err := svc.VerifyDomain(ctx, "web", "app.example.com")
	if err != nil || issuedView.CertificateStatus != "verified" || issuedView.ServerStatus != "active" {
		t.Fatalf("issued verify = %+v err=%v", issuedView, err)
	}
	got = appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if !got["app.example.com"].Equal(secondStamp) {
		t.Fatalf("issued certificate stamped retry: %v != %v", got["app.example.com"], secondStamp)
	}
	if kicks != 3 {
		t.Fatalf("issued certificate kicked operator: kicks = %d, want 3", kicks)
	}

	// 7. DomainVerificationWorker never touches verified claims or stamps retries.
	now = now.Add(2 * time.Minute)
	worker := &DomainVerificationWorker{Svc: svc}
	if err := worker.tick(ctx); err != nil {
		t.Fatalf("worker tick: %v", err)
	}
	if kicks != 3 {
		t.Fatalf("background worker kicked for verified claim: kicks = %d, want 3", kicks)
	}

	// 8. Once that certificate expires unrenewed, the domain reads as pending
	// again and Verify stamps a retry.
	now = certificateEnd.Add(time.Second)
	expiredView, err := svc.VerifyDomain(ctx, "web", "app.example.com")
	if err != nil || expiredView.VerificationStatus != "verified" || expiredView.CertificateStatus != "pending" || expiredView.ServerStatus != "pending" {
		t.Fatalf("expired verify = %+v err=%v", expiredView, err)
	}
	got = appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if !got["app.example.com"].Equal(now) {
		t.Fatalf("expired certificate retry stamp = %v, want %v", got["app.example.com"], now)
	}
	if kicks != 4 {
		t.Fatalf("expired certificate kicks = %d, want 4", kicks)
	}
}

func TestVerifyDomainWildcardCertRetryRequiresChallengeDelegation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)
	claims := newMemoryDomainClaimStore()
	app := managedApp("web", "srv-1")
	app.Spec.Subdomain = "web-w1"
	svc, cl := newService(claims, app)
	svc.BaseDomain = "onbex.co"
	svc.ACMEDelegationZone = "acme.bexdns.example"
	svc.Clock = func() time.Time { return now }
	kicks := 0
	svc.Kick = func() { kicks++ }
	dns := &wildcardDNS{pointed: true, delegated: true}
	svc.DomainTraffic = dns

	if _, err := svc.AddDomain(ctx, "web", "*.tenants.example.com"); err != nil {
		t.Fatalf("AddDomain wildcard: %v", err)
	}
	if _, err := svc.VerifyDomain(ctx, "web", "*.tenants.example.com"); err != nil {
		t.Fatalf("promote wildcard: %v", err)
	}
	kicksBefore := kicks

	// Missing _acme-challenge delegation blocks manual TLS retry.
	now = now.Add(2 * time.Minute)
	dns.delegated = false
	if _, err := svc.VerifyDomain(ctx, "web", "*.tenants.example.com"); err != nil {
		t.Fatalf("undelegated wildcard retry: %v", err)
	}
	if got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web")); got != nil {
		t.Fatalf("wildcard without delegation must not stamp retry: %v", got)
	}
	if kicks != kicksBefore {
		t.Fatalf("undelegated wildcard kicked operator")
	}

	// Restoring delegation allows manual TLS retry stamp.
	dns.delegated = true
	if _, err := svc.VerifyDomain(ctx, "web", "*.tenants.example.com"); err != nil {
		t.Fatalf("delegated wildcard retry: %v", err)
	}
	got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))
	if !got["*.tenants.example.com"].Equal(now) {
		t.Fatalf("wildcard retry stamp = %v, want %v", got["*.tenants.example.com"], now)
	}
	if kicks != kicksBefore+1 {
		t.Fatalf("wildcard retry kicks = %d, want %d", kicks, kicksBefore+1)
	}
}

func TestVerifyDomainCertRetryCrossSurfaceParity(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	claims := newMemoryDomainClaimStore()
	app := managedApp("web", "srv-1")
	svc, cl := newService(claims, app)
	svc.BaseDomain = "onbex.co"
	svc.Clock = func() time.Time { return now }

	if _, err := svc.AddDomain(ctx, "web", "api.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if _, err := svc.VerifyDomain(ctx, "web", "api.example.com"); err != nil {
		t.Fatalf("promote: %v", err)
	}

	// 1. REST POST /v1/services/{id}/custom-domains/{id}/verify returns 202 empty body and stamps retry.
	now = now.Add(2 * time.Minute)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/web/custom-domains/api.example.com/verify", nil))
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("REST verify = %d %q, want 202 empty body", rec.Code, rec.Body)
	}
	if got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))["api.example.com"]; !got.Equal(now) {
		t.Fatalf("REST verify retry stamp = %v, want %v", got, now)
	}

	// 2. GraphQL verifyCustomDomain advances retry stamp past cooldown and returns fresh view.
	now = now.Add(appv1alpha1.CertRetryCooldown)
	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{Schema: gqlSchema, Context: ctx, RequestString: `mutation {
		verifyCustomDomain(id: "web", name: "api.example.com") { verificationStatus certificateStatus }
	}`})
	if len(gqlRes.Errors) != 0 {
		t.Fatalf("GraphQL verifyCustomDomain: %v", gqlRes.Errors)
	}
	gqlView := gqlRes.Data.(map[string]any)["verifyCustomDomain"].(map[string]any)
	if gqlView["verificationStatus"] != "verified" || gqlView["certificateStatus"] != "pending" {
		t.Fatalf("GraphQL view = %v, want verified/pending", gqlView)
	}
	if got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))["api.example.com"]; !got.Equal(now) {
		t.Fatalf("GraphQL verify retry stamp = %v, want %v", got, now)
	}

	// 3. MCP verify_custom_domain advances retry stamp past cooldown and returns fresh view.
	now = now.Add(appv1alpha1.CertRetryCooldown)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpView := call("verify_custom_domain", map[string]any{"serviceId": "web", "name": "api.example.com"})
	if mcpView["verificationStatus"] != "verified" || mcpView["certificateStatus"] != "pending" {
		t.Fatalf("MCP view = %v, want verified/pending", mcpView)
	}
	if got := appv1alpha1.CertRetryRequestsOf(getApp(t, cl, "web"))["api.example.com"]; !got.Equal(now) {
		t.Fatalf("MCP verify retry stamp = %v, want %v", got, now)
	}
}

func TestPendingDomainPartnerRefusalAcrossSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name, held, attempted, otherWorkspace string
	}{
		{"same workspace apex first", "example.com", "www.example.com", "tea-a"},
		{"same workspace www first", "www.example.com", "example.com", "tea-a"},
		{"cross workspace apex first", "example.com", "www.example.com", "tea-b"},
		{"cross workspace www first", "www.example.com", "example.com", "tea-b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			claims := newMemoryDomainClaimStore()
			owner, other := managedApp("owner", "srv-1"), managedApp("web", "srv-2")
			owner.Labels[core.LabelTenant], other.Labels[core.LabelTenant] = "tea-a", tc.otherWorkspace
			claims.workspaces["srv-1"], claims.workspaces["srv-2"] = "tea-a", tc.otherWorkspace
			svc, cl := newService(claims, owner, other)
			if _, err := svc.AddDomain(ctx, "owner", tc.held); err != nil {
				t.Fatal(err)
			}
			if err := svc.DeleteDomain(ctx, "owner", tc.attempted); err != nil {
				t.Fatal(err)
			}
			var stored appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(owner), &stored); err != nil || len(appDomains(&stored)) != 0 {
				t.Fatalf("pending owner already projects a host: %v, %v", appDomains(&stored), err)
			}
			const code, message = "CUSTOM_DOMAIN_IN_USE", "this domain already exists on another site"
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/services/web/custom-domains", strings.NewReader(fmt.Sprintf(`{"name":%q}`, tc.attempted)))
			req.Header.Set("Content-Type", "application/json")
			validated(t, mux).ServeHTTP(rec, req)
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), message) {
				t.Errorf("REST = %d %s, want conflict", rec.Code, rec.Body.String())
			}
			schema := blueprintSchema(t, svc)
			out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(
				`mutation { addCustomDomain(id:"web", name:%q) { name } }`, tc.attempted)})
			if len(out.Errors) != 1 || out.Errors[0].Extensions["code"] != code || !strings.Contains(out.Errors[0].Message, message) {
				t.Fatalf("GraphQL = %v, want %s", out.Errors, code)
			}
			if tc.otherWorkspace != "tea-a" && out.Errors[0].Extensions["domainConflict"] != nil {
				t.Fatal("GraphQL exposed the holder in another workspace")
			}
			mcp := callMCPTool(t, svc, "add_custom_domain", map[string]any{"serviceId": "web", "name": tc.attempted})
			if !mcp.IsError || !strings.Contains(mcpResultText(mcp), code+": "+message) {
				t.Errorf("MCP = %s, want %s", mcpResultText(mcp), code)
			}
			if _, err := claims.GetDomainClaim(ctx, "srv-2", tc.attempted); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("rejected writes left a claim: %v", err)
			}
		})
	}
}

func TestSplitDomainPartnerStaysUnverifiedAcrossSurfaces(t *testing.T) {
	ctx := t.Context()
	claims := newMemoryDomainClaimStore()
	const apex, www = "example.com", "www.example.com"
	for _, claim := range []struct{ app, host string }{{"srv-1", apex}, {"srv-2", www}} {
		if _, _, err := claims.AddDomainClaim(ctx, claim.app, claim.host, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	owner, other := managedApp("owner", "srv-1"), managedApp("web", "srv-2")
	svc, cl := newService(claims, owner, other)
	svc.DomainTraffic = allowDomainTraffic{}
	if got, err := svc.VerifyDomain(ctx, "owner", apex); err != nil || got.VerificationStatus != "verified" {
		t.Fatalf("first verify = %+v, %v", got, err)
	}
	if got, err := svc.VerifyDomain(ctx, "web", www); err != nil || got.VerificationStatus != "unverified" {
		t.Fatalf("second verify = %+v, %v", got, err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(other), &stored); err != nil || len(appDomains(&stored)) != 0 {
		t.Fatalf("refused promotion projected a host: %v, %v", appDomains(&stored), err)
	}
	assertVerificationReasonOnEverySurface(t, svc, "web", www, "unverified",
		"The matching www or apex domain is already verified on another service.")
}

func TestDomainPairingPreservesExistingPartnerOnSameService(t *testing.T) {
	for _, managed := range []bool{false, true} {
		for _, original := range []string{"example.com", "www.example.com"} {
			t.Run(fmt.Sprintf("managed=%t/%s", managed, original), func(t *testing.T) {
				ctx := t.Context()
				var st IntentStore
				app := sampleApp("web")
				if managed {
					app = managedApp("web", "srv-1")
					st = newMemoryDomainClaimStore()
				}
				svc, _ := newService(st, app)
				svc.DomainTraffic = allowDomainTraffic{}
				sibling := wwwSibling(original)
				if _, err := svc.AddDomain(ctx, "web", original); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.VerifyDomain(ctx, "web", original); err != nil {
					t.Fatal(err)
				}
				if err := svc.DeleteDomain(ctx, "web", sibling); err != nil {
					t.Fatal(err)
				}
				if _, paired, err := svc.addDomainPair(ctx, "web", sibling); err != nil || paired != nil {
					t.Fatalf("add other half = paired %v, err %v", paired, err)
				}
				for _, host := range []string{original, sibling} {
					got, err := svc.GetDomain(ctx, "web", host)
					if err != nil || got.RedirectForName != "" {
						t.Fatalf("%s should serve directly after add, got redirect %q, %v", host, got.RedirectForName, err)
					}
				}
				if err := svc.DeleteDomain(ctx, "web", sibling); err != nil {
					t.Fatal(err)
				}
				got, err := svc.GetDomain(ctx, "web", original)
				if err != nil || got.RedirectForName != "" || got.VerificationStatus != "verified" {
					t.Fatalf("original should still serve after delete: %+v, %v", got, err)
				}
			})
		}
	}
}

func TestDomainPairingReturnsOnlyNewPartnerOnWire(t *testing.T) {
	ctx := t.Context()
	svc, _ := newService(newMemoryDomainClaimStore(), managedApp("web", "srv-1"))
	svc.DomainTraffic = allowDomainTraffic{}
	keepDirect := func(apex string) {
		t.Helper()
		if _, err := svc.AddDomain(ctx, "web", "www."+apex); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteDomain(ctx, "web", apex); err != nil {
			t.Fatal(err)
		}
	}
	keepDirect("rest-pair.example")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/services/web/custom-domains", strings.NewReader(`{"name":"rest-pair.example"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	var domains []renderCustomDomain
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &domains) != nil ||
		len(domains) != 1 || domains[0].Name != "rest-pair.example" {
		t.Fatalf("REST should return only the added apex: %d %s", rec.Code, rec.Body.String())
	}
	keepDirect("mcp-pair.example")
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	created := call("add_custom_domain", map[string]any{"serviceId": "web", "name": "mcp-pair.example"})
	if _, ok := created["pairedDomain"]; ok {
		t.Fatalf("MCP announced a pre-existing partner: %v", created)
	}
	for _, host := range []string{"www.rest-pair.example", "www.mcp-pair.example"} {
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: fmt.Sprintf(
			`{ customDomain(id:"web", name:%q) { name redirectForName } }`, host)})
		if len(out.Errors) != 0 {
			t.Fatal(out.Errors)
		}
		domain := out.Data.(map[string]any)["customDomain"].(map[string]any)
		if got := domain["redirectForName"]; got != nil && got != "" {
			t.Errorf("GraphQL %s became a redirect: %v", host, got)
		}
	}
}
