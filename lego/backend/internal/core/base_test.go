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

package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeWorkspace is a map-backed WorkspaceResolver for tests: identities not in
// the map resolve ok=false, exactly like a store-on caller with no tenant.
type fakeWorkspace map[string]string // Identity.Subject -> tenantID

func (f fakeWorkspace) Tenant(_ context.Context, id Identity) (string, bool) {
	tid, ok := f[id.Subject]
	return tid, ok
}

// IsMember: a map-backed caller belongs to exactly the one workspace it
// resolves to — the single-membership case every pre-w6/m14 test is written
// against. Multi-membership callers use a richer fake (see the m14 tests).
func (f fakeWorkspace) IsMember(_ context.Context, id Identity, tenantID string) (bool, error) {
	tid, ok := f[id.Subject]
	return ok && tid == tenantID, nil
}

// fakeAllowChecker allows everything but records the object each Check saw —
// what the tests assert the workspace resolution produced.
type fakeAllowChecker struct{ lastObject string }

func (f *fakeAllowChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	f.lastObject = object
	return true, nil
}

// staleFreshChecker returns a possibly-stale positive from Check (the cached
// path) and an authoritative answer from CheckFresh — the exact shape round-5
// finding 4 defends against for credential/privilege issuance verbs.
type staleFreshChecker struct{ cached, fresh bool }

func (c staleFreshChecker) Check(context.Context, string, string, string) (bool, error) {
	return c.cached, nil
}
func (c staleFreshChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return c.fresh, nil
}

func TestAuthorizeFreshBypassesStalePositive(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})
	ws := fakeWorkspace{"identity-a": "tea-a"}
	// Cached says allow (stale positive), source of truth says deny (revoked).
	b := &Base{Authz: staleFreshChecker{cached: true, fresh: false}, Workspace: ws}
	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("read-only Authorize should still allow the cached positive: %v", err)
	}
	if err := b.Authorize(ctx, RelCanManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("write-capable Authorize must fail closed on a revoked source of truth, got %v", err)
	}
	if err := b.AuthorizeFresh(ctx, RelCanManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("AuthorizeFresh must fail closed on a revoked source of truth, got %v", err)
	}
	if err := b.AuthorizeFreshOn(ctx, RelCanManage, WorkspaceObject("tea-a")); !errors.Is(err, ErrForbidden) {
		t.Fatalf("AuthorizeFreshOn must fail closed, got %v", err)
	}
	// When the source of truth agrees, it allows.
	b2 := &Base{Authz: staleFreshChecker{cached: true, fresh: true}, Workspace: ws}
	if err := b2.AuthorizeFresh(ctx, RelCanManage); err != nil {
		t.Fatalf("AuthorizeFresh must allow when the source of truth agrees, got %v", err)
	}
}

func TestAuthorizeFreshFallsBackWhenNoFreshChecker(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})
	// fakeAllowChecker implements only Check — AuthorizeFreshOn must degrade to
	// the cached path (an uncached checker is already authoritative).
	chk := &fakeAllowChecker{}
	b := &Base{Authz: chk, Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	if err := b.AuthorizeFreshOn(ctx, RelCanManage, WorkspaceObject("tea-a")); err != nil {
		t.Fatalf("fallback AuthorizeFreshOn should allow via Check, got %v", err)
	}
	if chk.lastObject != "workspace:tea-a" {
		t.Errorf("fallback checked object = %q, want workspace:tea-a", chk.lastObject)
	}
}

func fakeAppClient(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

func TestAuthorizeTargetsCallerWorkspace(t *testing.T) {
	chk := &fakeAllowChecker{}
	b := &Base{Authz: chk, Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if chk.lastObject != "workspace:tea-a" {
		t.Errorf("checked object = %q, want workspace:tea-a", chk.lastObject)
	}
}

func TestAuthorizeUnresolvedCallerFallsBackToDefaultWorkspace(t *testing.T) {
	chk := &fakeAllowChecker{}
	// The resolver is wired (store on) but this subject has no tenant — an
	// unbound machine key, or the platform bootstrap.
	b := &Base{Authz: chk, Workspace: fakeWorkspace{}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "bex-bootstrap", Method: "oauth2"})

	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if chk.lastObject != DefaultWorkspace {
		t.Errorf("checked object = %q, want %s", chk.lastObject, DefaultWorkspace)
	}
}

func TestAuthorizeStoreOffTargetsDefaultWorkspaceUnchanged(t *testing.T) {
	chk := &fakeAllowChecker{}
	// Workspace is nil: the legacy store-off mode. Behavior must be
	// byte-identical to before tenant onboarding existed, regardless of subject.
	b := &Base{Authz: chk}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if chk.lastObject != DefaultWorkspace {
		t.Errorf("checked object = %q, want %s", chk.lastObject, DefaultWorkspace)
	}
}

// sampleApp mirrors what apps.Service actually stamps on create: a real App
// always carries LabelServiceName alongside LabelTenant (internal/apps/service.go),
// which is what lets GetApp's cluster-wide by-name fallback find it under
// per-tenant namespaces (ADR043) — the Namespace field here is deliberately
// NOT the tenant's `<ws>` namespace, proving that fallback doesn't depend on it.
func sampleApp(name, tenantID string) *appv1alpha1.App {
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}
	if tenantID != "" {
		a.Labels = map[string]string{LabelTenant: tenantID, LabelServiceName: name}
	}
	return a
}

func TestGetAppCrossTenantByNameIsNotFound(t *testing.T) {
	// codex round-7 F8: a by-NAME lookup whose every candidate denied collapses
	// to the absent-resource answer — a name says what a workspace runs, so "a
	// foreign workspace runs `web`" must be indistinguishable from "nobody
	// does". (A typed srv-… id stays ErrForbidden: that says only that the id
	// exists, and it tells a member of two workspaces that access is the
	// problem.)
	cl := fakeAppClient(sampleApp("web", "tea-b"))
	b := &Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if _, err := b.GetApp(ctx, RelCanView, "web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-tenant GetApp by name: got %v, want ErrNotFound (indistinguishable from absent)", err)
	}
}

func TestGetAppSameTenantSucceeds(t *testing.T) {
	cl := fakeAppClient(sampleApp("web", "tea-a"))
	b := &Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if _, err := b.GetApp(ctx, RelCanView, "web"); err != nil {
		t.Errorf("same-tenant GetApp: %v", err)
	}
}

func TestGetAppNoIdentitySkipsTenantGate(t *testing.T) {
	// The git webhook's HMAC-authenticated redeploy carries no core.Identity —
	// it must not be blocked by a tenant gate it has no subject to check.
	cl := fakeAppClient(sampleApp("web", "tea-a"))
	b := &Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}

	if _, err := b.GetApp(context.Background(), RelCanView, "web"); err != nil {
		t.Errorf("no-identity GetApp: %v", err)
	}
}

func TestGetAppStoreOffIgnoresLabelsUnchanged(t *testing.T) {
	// Workspace nil: the legacy store-off mode. A caller may fetch any App
	// regardless of its (possibly stale/absent) tenant label — byte-identical
	// to before tenant onboarding existed.
	cl := fakeAppClient(sampleApp("web", "tea-b"))
	b := &Base{Client: cl, Namespace: "default"}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if _, err := b.GetApp(ctx, RelCanView, "web"); err != nil {
		t.Errorf("store-off GetApp: %v", err)
	}
}

func TestGetAppUnlabeledAppIsForbiddenToEveryTenant(t *testing.T) {
	// An App with no tenant label (e.g. hand-applied, or a pre-m9 CR) resolves
	// its label to "", which never matches a real tenant id — forbidden, not a
	// silent leak to whichever caller asks first. Placed in the caller's own
	// `<ws>` namespace (a plausible hand-apply target) so the by-name lookup
	// reaches it and exercises AuthorizeLabeled's no-label rule, not GetApp's
	// namespace resolution.
	app := sampleApp("web", "")
	app.Namespace = "tea-a"
	cl := fakeAppClient(app)
	b := &Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	if _, err := b.GetApp(ctx, RelCanView, "web"); !errors.Is(err, ErrForbidden) {
		t.Errorf("unlabeled App GetApp: got %v, want ErrForbidden", err)
	}
}

func TestTenantHelperMirrorsWorkspaceResolver(t *testing.T) {
	b := &Base{Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	ctx := WithIdentity(context.Background(), Identity{Subject: "identity-a", Method: "session"})

	tid, ok := b.Tenant(ctx)
	if !ok || tid != "tea-a" {
		t.Errorf("Tenant = %q,%v want tea-a,true", tid, ok)
	}

	if _, ok := (&Base{}).Tenant(ctx); ok {
		t.Error("nil Workspace: Tenant must report ok=false")
	}
	if _, ok := b.Tenant(context.Background()); ok {
		t.Error("no identity in context: Tenant must report ok=false")
	}
}

// w2/026: a first create within one NamespaceReconciler resync of onboarding
// used to 500 on a namespace NotFound. EnsureWorkspaceNamespace is the create
// path's guarantee: a missing tea-* namespace triggers the synchronous ensure,
// everything else is a no-op.
func TestEnsureWorkspaceNamespace(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	t.Run("missing namespace triggers the synchronous ensure", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(scheme).Build()
		var ensured []string
		b := &Base{Client: cl, Namespace: "default", EnsureNamespaces: func(_ context.Context, ws string) error {
			ensured = append(ensured, ws)
			return cl.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ws}})
		}}
		if err := b.EnsureWorkspaceNamespace(ctx, "tea-a"); err != nil {
			t.Fatal(err)
		}
		if len(ensured) != 1 || ensured[0] != "tea-a" {
			t.Fatalf("ensured = %v, want [tea-a]", ensured)
		}
	})

	t.Run("existing namespace skips the ensure", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "tea-a"}}).Build()
		b := &Base{Client: cl, Namespace: "default", EnsureNamespaces: func(context.Context, string) error {
			t.Error("ensurer must not run when the namespace already exists")
			return nil
		}}
		if err := b.EnsureWorkspaceNamespace(ctx, "tea-a"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("nil ensurer is a no-op", func(t *testing.T) {
		b := &Base{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Namespace: "default"}
		if err := b.EnsureWorkspaceNamespace(ctx, "tea-a"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("empty and default tenants are a no-op", func(t *testing.T) {
		b := &Base{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Namespace: "default",
			EnsureNamespaces: func(context.Context, string) error {
				t.Error("ensurer must not run for the shared/default workspace")
				return nil
			}}
		for _, tid := range []string{"", DefaultTenant} {
			if err := b.EnsureWorkspaceNamespace(ctx, tid); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("ensure error propagates", func(t *testing.T) {
		cl := fake.NewClientBuilder().WithScheme(scheme).Build()
		boom := errors.New("boom")
		b := &Base{Client: cl, Namespace: "default", EnsureNamespaces: func(context.Context, string) error { return boom }}
		if err := b.EnsureWorkspaceNamespace(ctx, "tea-a"); !errors.Is(err, boom) {
			t.Fatalf("got %v, want the ensurer's error", err)
		}
	})
}

type unavailableChecker struct{ calls int }

func (c *unavailableChecker) Check(context.Context, string, string, string) (bool, error) {
	c.calls++
	return false, errors.New("POST http://openfga.auth.svc:8080/stores/private-store/check returned 400")
}

func (c *unavailableChecker) CheckFresh(ctx context.Context, user, relation, object string) (bool, error) {
	return c.Check(ctx, user, relation, object)
}

func TestAuthzFailuresAreRedactedAndEmptyWorkspaceNeverReachesChecker(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "user", Method: "session"})
	checker := &unavailableChecker{}
	base := &Base{Authz: checker}
	for name, check := range map[string]func(context.Context, string, string) error{
		"cached": base.checkAuthz,
		"fresh":  base.checkAuthzFresh,
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(ctx, RelCanView, WorkspaceObject("tea-1")); err != ErrAuthzUnavailable {
				t.Fatalf("checker error exposed internal details: %v", err)
			}
			before := checker.calls
			if err := check(ctx, RelCanView, WorkspaceObject("")); !errors.Is(err, ErrBadRequest) {
				t.Fatalf("empty workspace error = %v, want bad request", err)
			}
			if checker.calls != before {
				t.Fatal("empty workspace reached OpenFGA")
			}
		})
	}
}

type sqlStateError struct{}

func (sqlStateError) Error() string    { return "invalid byte sequence for encoding UTF8: 0x00" }
func (sqlStateError) SQLState() string { return "22021" }

type failingMembers struct {
	fakeWorkspace
	err error
}

func (f failingMembers) IsMember(context.Context, Identity, string) (bool, error) {
	return false, f.err
}

// w37/100: a membership or OpenFGA check that ended because the request's
// caller went away is still a refusal, but it is not logged as an outage, and
// REST answers it 499. A store that fails, and a cancellation under a caller
// that still waits, are logged and answered 503.
func TestACheckItsCallerAbandonedIsNoOutage(t *testing.T) {
	waiting := WithIdentity(context.Background(), Identity{Subject: "user", Method: "session"})
	gone, leave := context.WithCancel(waiting)
	leave()
	canceled := fmt.Errorf("read: %w", context.Canceled)
	for _, c := range []struct {
		name   string
		ctx    context.Context
		err    error
		status int
	}{
		{"a caller that left", gone, canceled, StatusClientClosedRequest},
		{"a cancellation while the caller waits", waiting, canceled, http.StatusServiceUnavailable},
		{"an outage after the caller left", gone, errors.New("connection refused"), http.StatusServiceUnavailable},
	} {
		for check, call := range map[string]func() error{
			"workspace membership": func() error {
				_, err := (&Base{Workspace: failingMembers{fakeWorkspace{"user": "tea-own"}, c.err}}).resolveWorkspace(WithWorkspace(c.ctx, "tea-x"))
				return err
			},
			"authorization": func() error {
				return (&Base{Authz: failingChecker{c.err}}).checkAuthz(c.ctx, RelCanView, WorkspaceObject("tea-x"))
			},
		} {
			t.Run(c.name+"/"+check, func(t *testing.T) {
				logged := captureLog(t)
				err := call()
				if !errors.Is(err, ErrAuthzUnavailable) || err.Error() != ErrAuthzUnavailable.Error() {
					t.Errorf("refused with %v, want %v", err, ErrAuthzUnavailable)
				}
				want := "core: " + check + " unavailable: " + c.err.Error() + "\n"
				if c.status == StatusClientClosedRequest {
					want = ""
				}
				if got := logged(); got != want {
					t.Errorf("logged %q, want %q", got, want)
				}
				w := httptest.NewRecorder()
				AnswerHangUps(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { WriteErr(w, err) })).
					ServeHTTP(w, httptest.NewRequestWithContext(c.ctx, http.MethodGet, "/v1/services", nil))
				if w.Code != c.status {
					t.Errorf("answered %d, want %d", w.Code, c.status)
				}
			})
		}
	}
}

type failingChecker struct{ err error }

func (f failingChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, f.err
}

// TestMalformedWorkspaceIDsAreNot503 is w4/481: a workspace id the store or
// OpenFGA cannot hold is a client error or a denial, while a real outage
// stays "authorization unavailable".
func TestMalformedWorkspaceIDsAreNot503(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "user", Method: "session"})
	base := &Base{Workspace: fakeWorkspace{"user": "tea-own"}}
	for _, bad := range []string{"\x00", "a\x00b", "tea-own\x00", "\xc0\x80", "\xed\xa0\x80"} {
		_, err := base.resolveWorkspace(WithWorkspace(ctx, bad))
		if !errors.Is(err, ErrBadRequest) {
			t.Errorf("ownerId %q = %v, want bad request", bad, err)
		}
	}
	if _, err := base.resolveWorkspace(WithWorkspace(ctx, "tea-nope")); !errors.Is(err, ErrForbidden) {
		t.Errorf("foreign well-formed id = %v, want forbidden", err)
	}
	dataErr := &Base{Workspace: failingMembers{fakeWorkspace{"user": "tea-own"}, sqlStateError{}}}
	if _, err := dataErr.resolveWorkspace(WithWorkspace(ctx, "tea-x")); !errors.Is(err, ErrForbidden) {
		t.Errorf("SQLSTATE 22 = %v, want forbidden", err)
	}
	outage := &Base{Workspace: failingMembers{fakeWorkspace{"user": "tea-own"}, errors.New("connection refused")}}
	if _, err := outage.resolveWorkspace(WithWorkspace(ctx, "tea-x")); !errors.Is(err, ErrAuthzUnavailable) {
		t.Errorf("outage = %v, want authz unavailable", err)
	}
	checker := &fakeAllowChecker{}
	fga := &Base{Authz: checker}
	for _, bad := range []string{"a b", "a\nb", "a#b", "a:b", strings.Repeat("x", 300)} {
		if err := fga.checkAuthz(ctx, RelCanView, WorkspaceObject(bad)); !errors.Is(err, ErrForbidden) {
			t.Errorf("object id %q = %v, want forbidden", bad, err)
		}
	}
	if err := fga.checkAuthz(ctx, RelCanView, WorkspaceObject("tea-d98210cbbpdc73dcrkvg")); err != nil {
		t.Errorf("real id: %v", err)
	}
}

// fgaRefusingChecker answers like OpenFGA does for an object id it cannot hold:
// an error on both the cached and the fresh path, counting every call that
// reaches the checker.
type fgaRefusingChecker struct {
	calls int
}

func (c *fgaRefusingChecker) Check(context.Context, string, string, string) (bool, error) {
	c.calls++
	return false, errors.New("invalid object")
}
func (c *fgaRefusingChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	c.calls++
	return false, errors.New("invalid object")
}

// TestValidFGAObject verifies validFGAObject enforces OpenFGA's non-empty
// "type:id" grammar in addition to length, UTF-8, and character rules (w34-routine/022).
func TestValidFGAObject(t *testing.T) {
	for _, good := range []string{
		"agent_session:ags-1",
		"workspace:tea-d98210cbbpdc73dcrkvg",
		"organization:org-1",
	} {
		if !validFGAObject(good) {
			t.Errorf("validFGAObject(%q) = false, want true", good)
		}
	}
	for _, bad := range []string{
		"",
		":",
		"no-colon",
		"agent_session:",
		"workspace:",
		"organization:",
		":id",
		"agent_session:foo:bar",
		"agent_session:a b",
		"agent_session:a\nb",
		"agent_session:a#b",
		"agent_session:\x00",
		"agent_session:a\xffb",
		"agent session:ags-1",
		"agent#session:ags-1",
		"agent\x00session:ags-1",
		"agent_session:" + strings.Repeat("x", 250),
	} {
		if validFGAObject(bad) {
			t.Errorf("validFGAObject(%q) = true, want false", bad)
		}
	}
}

// TestWriteRelationsRefuseMalformedObjectsAsForbidden covers w4/518 and
// w34-routine/022: malformed and empty-id OpenFGA objects (such as
// "agent_session:") are refused as ErrForbidden on both cached and fresh paths
// without ever calling OpenFGA, while WorkspaceObject("") keeps ErrBadRequest
// and a real outage on a well-formed object stays ErrAuthzUnavailable.
func TestWriteRelationsRefuseMalformedObjectsAsForbidden(t *testing.T) {
	ctx := WithIdentity(context.Background(), Identity{Subject: "user", Method: "session"})
	checker := &fgaRefusingChecker{}
	b := &Base{Authz: checker}
	badObjects := []string{
		"agent_session:",
		"organization:",
		":id",
		"no-colon",
		"agent_session:\x00",
		"agent_session:ags-\x00",
		"agent_session:a\xffb",
		"agent_session:foo:bar",
	}
	for _, object := range badObjects {
		before := checker.calls
		if err := b.checkAuthz(ctx, RelCanView, object); !errors.Is(err, ErrForbidden) {
			t.Errorf("checkAuthz %q = %v, want forbidden", object, err)
		}
		if err := b.checkAuthzFresh(ctx, RelCanOperate, object); !errors.Is(err, ErrForbidden) {
			t.Errorf("checkAuthzFresh %q = %v, want forbidden", object, err)
		}
		if err := b.AuthorizeOn(ctx, RelCanOperate, object); !errors.Is(err, ErrForbidden) {
			t.Errorf("AuthorizeOn %q = %v, want forbidden", object, err)
		}
		if err := b.AuthorizeFreshOn(ctx, RelCanOperate, object); !errors.Is(err, ErrForbidden) {
			t.Errorf("AuthorizeFreshOn %q = %v, want forbidden", object, err)
		}
		if ok, err := b.SubjectHoldsFresh(ctx, "user", RelCanOperate, object); ok || err != nil {
			t.Errorf("SubjectHoldsFresh %q = (%v, %v), want (false, nil)", object, ok, err)
		}
		if checker.calls != before {
			t.Errorf("malformed object %q reached OpenFGA (%d calls)", object, checker.calls-before)
		}
	}
	// Empty workspace keeps its dedicated bad-request refusal without reaching OpenFGA.
	before := checker.calls
	if err := b.checkAuthz(ctx, RelCanView, WorkspaceObject("")); !errors.Is(err, ErrBadRequest) {
		t.Errorf("checkAuthz empty workspace = %v, want bad request", err)
	}
	if err := b.checkAuthzFresh(ctx, RelCanOperate, WorkspaceObject("")); !errors.Is(err, ErrBadRequest) {
		t.Errorf("checkAuthzFresh empty workspace = %v, want bad request", err)
	}
	if checker.calls != before {
		t.Errorf("empty workspace reached OpenFGA (%d calls)", checker.calls-before)
	}
	// A real outage on a well-formed object stays unavailable.
	if err := b.AuthorizeFreshOn(ctx, RelCanOperate, "agent_session:ags-ok"); !errors.Is(err, ErrAuthzUnavailable) {
		t.Errorf("outage = %v, want authz unavailable", err)
	}
}

// w5/m776: suspenders list every holder of an App's suspension in Render's
// suspenderType enum order, and a deploy that applies a saved paid plan lifts
// the Free plan's holds (spent Free instance hours, high egress, w5/m777) only
// when they are the suspension's sole holds.
func TestAppSuspendersAndTheDeploysLift(t *testing.T) {
	app := func(annotations map[string]string) *appv1alpha1.App {
		a := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Suspended: true, Tier: "starter"}}
		a.Annotations = annotations
		a.Status.ServedTier = "free"
		return a
	}
	for _, tc := range []struct {
		name        string
		annotations map[string]string
		suspenders  string
		lifts       bool
	}{
		{"legacy", nil, "user", false},
		{"free hours", map[string]string{AnnotFreeHoursSuspended: "2026-12"}, "billing", true},
		{"high egress", map[string]string{AnnotHighEgressSuspended: "2026-12-05T00:00:00Z"}, "billing", true},
		{"free hours and high egress", map[string]string{AnnotFreeHoursSuspended: "2026-12", AnnotHighEgressSuspended: "t"}, "billing", true},
		{"high egress and the user", map[string]string{AnnotHighEgressSuspended: "t", AnnotUserSuspended: "x"}, "billing,user", false},
		{"high egress and included bandwidth", map[string]string{AnnotHighEgressSuspended: "t", AnnotBandwidthSuspended: "2026-12"}, "billing", false},
		{"free hours and the user", map[string]string{AnnotFreeHoursSuspended: "2026-12", AnnotUserSuspended: "x"}, "billing,user", false},
		{"free hours and an unpaid invoice", map[string]string{AnnotFreeHoursSuspended: "2026-12", AnnotBillingEnforcement: "enf"}, "billing", false},
		{"every holder", map[string]string{AnnotUserSuspended: "x", AnnotCrashLoopSuspended: "t", AnnotBandwidthSuspended: "2026-12"}, "billing,user,stuck_crashlooping", false},
	} {
		a := app(tc.annotations)
		if got := strings.Join(AppSuspenders(a), ","); got != tc.suspenders {
			t.Errorf("%s: suspenders = %q, want %q", tc.name, got, tc.suspenders)
		}
		if got := DeployLiftsFreePlanSuspension(a); got != tc.lifts {
			t.Errorf("%s: the deploy lifts = %v, want %v", tc.name, got, tc.lifts)
		}
	}
	if got := SuspendersFor(false, true, true, true); got == nil || len(got) != 0 {
		t.Errorf("a running App's suspenders = %#v, want an empty array", got)
	}
}
