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

package apikeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// fakeKeyStore is the in-memory APIKeyStore for verb/adapter tests.
type fakeKeyStore struct {
	keys map[string]APIKey
	n    int
}

func newFakeKeyStore() *fakeKeyStore { return &fakeKeyStore{keys: map[string]APIKey{}} }

func (f *fakeKeyStore) Create(_ context.Context, name, createdBy string, signIn core.SignIn) (APIKey, error) {
	f.n++
	k := APIKey{ID: fmt.Sprintf("key-%d", f.n), Name: name, Secret: "s3cret", CreatedAt: "2026-01-01T00:00:00Z", CreatedBy: createdBy, CreatedSignIn: signIn}
	f.keys[k.ID] = APIKey{ID: k.ID, Name: k.Name, CreatedAt: k.CreatedAt, CreatedBy: createdBy, CreatedSignIn: signIn} // stored without secret
	return k, nil
}

func (f *fakeKeyStore) List(context.Context) ([]APIKey, error) {
	out := make([]APIKey, 0, len(f.keys))
	for _, k := range f.keys {
		out = append(out, k)
	}
	return out, nil
}

func (f *fakeKeyStore) Get(_ context.Context, id string) (APIKey, error) {
	k, ok := f.keys[id]
	if !ok {
		return APIKey{}, core.ErrNotFound
	}
	return k, nil
}

func (f *fakeKeyStore) Delete(_ context.Context, id string) error {
	if _, ok := f.keys[id]; !ok {
		return core.ErrNotFound
	}
	delete(f.keys, id)
	return nil
}

func (f *fakeKeyStore) Touch(_ context.Context, id string, at time.Time) error {
	if k, ok := f.keys[id]; ok {
		k.LastUsedAt = at.UTC().Format(time.RFC3339)
		f.keys[id] = k
	}
	return nil
}

func (f *fakeKeyStore) KeyOwner(_ context.Context, id string) (string, bool) {
	k, ok := f.keys[id]
	return k.CreatedBy, ok && k.CreatedBy != ""
}

func newService(store APIKeyStore) *Service {
	return &Service{Base: &core.Base{Namespace: "default"}, APIKeys: store}
}

// fakeWorkspace is a map-backed core.WorkspaceResolver: identities not in the
// map resolve ok=false — an unbound/session-less caller, the case CreateAPIKey
// must refuse rather than mint an orphaned, tuple-less key.
type fakeWorkspace map[string]string

func (f fakeWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	tid, ok := f[id.Subject]
	return tid, ok
}

// IsMember: a map-backed caller belongs to exactly the one workspace it
// resolves to — the single-membership case every pre-w6/m14 test is written
// against. Multi-membership callers use a richer fake (see the m14 tests).
func (f fakeWorkspace) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	tid, ok := f[id.Subject]
	return ok && tid == tenantID, nil
}

// fakeBinder is the in-memory apikeys.KeyBinder for the Binding seam's tests —
// records bind/unbind calls and can be told to fail the next N binds, the way
// tests simulate an OpenFGA write failure during key mint (t002/t006: no
// orphaned Hydra client survives a failed bind).
type fakeBinder struct {
	failNext      int
	failUnbind    bool
	bound         map[string]string // clientID -> tenantID
	creators      map[string]string // clientID -> the createdBy BindKey was given
	unbound       []string
	deletionReads []bool
}

func newFakeBinder() *fakeBinder {
	return &fakeBinder{bound: map[string]string{}, creators: map[string]string{}}
}

func (b *fakeBinder) BindKey(_ context.Context, clientID, tenantID, createdBy string) error {
	if b.failNext > 0 {
		b.failNext--
		return errors.New("fga write failed")
	}
	b.bound[clientID] = tenantID
	b.creators[clientID] = createdBy
	return nil
}

func (b *fakeBinder) UnbindKey(_ context.Context, clientID string) error {
	if b.failUnbind {
		return errors.New("unbind failed")
	}
	delete(b.bound, clientID)
	b.unbound = append(b.unbound, clientID)
	return nil
}

func (b *fakeBinder) TenantForKey(_ context.Context, clientID string) (string, bool) {
	tid, ok := b.bound[clientID]
	return tid, ok
}

func (b *fakeBinder) AccountDeletionTombstoned(context.Context, string) (bool, error) {
	if len(b.deletionReads) == 0 {
		return false, nil
	}
	pending := b.deletionReads[0]
	b.deletionReads = b.deletionReads[1:]
	return pending, nil
}

func (b *fakeBinder) WorkspaceKeys(_ context.Context, tenantID string) ([]string, error) {
	var ids []string
	for id, owner := range b.bound {
		if owner == tenantID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

type lockingBinder struct {
	*fakeBinder
	mu sync.Mutex
}

func (b *lockingBinder) WithTenantAdvisoryLock(_ context.Context, _ string, fn func() error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fn()
}

func TestAccountTeardownUnbindsOwnedKeysBeforeDelete(t *testing.T) {
	keys := newFakeKeyStore()
	owned, _ := keys.Create(context.Background(), "owned", "identity-a", core.SignInPassword)
	other, _ := keys.Create(context.Background(), "other", "identity-b", core.SignInPassword)
	binder := newFakeBinder()
	binder.bound[owned.ID] = "tea-a"
	binder.bound[other.ID] = "tea-b"
	teardown := AccountTeardown{Store: keys, Binding: binder}

	binder.failUnbind = true
	if err := teardown.CleanupSubject(context.Background(), "identity-a"); err == nil {
		t.Fatal("cleanup ignored fail-closed unbind error")
	}
	if _, ok := keys.keys[owned.ID]; !ok {
		t.Fatal("key deleted before its binding was revoked")
	}

	binder.failUnbind = false
	if err := teardown.CleanupSubject(context.Background(), "identity-a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys.keys[owned.ID]; ok {
		t.Fatal("owned key survived cleanup")
	}
	if _, ok := keys.keys[other.ID]; !ok {
		t.Fatal("another subject's key was deleted")
	}
}

// --- Key→tenant binding (w1/m9) ---

func TestCreateAPIKeyBindsToCallerTenant(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	created, err := svc.CreateAPIKey(ctx, "", "agent", nil)
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if binder.bound[created.ID] != "tea-a" {
		t.Errorf("bound[%s] = %q, want tea-a", created.ID, binder.bound[created.ID])
	}
	// The binder seats the key at its creator's role (w9/m481), so it must be
	// told who that is: the caller, the same subject Hydra's stamp names.
	if binder.creators[created.ID] != "identity-a" {
		t.Errorf("bound for creator %q, want identity-a", binder.creators[created.ID])
	}
}

// w7/m465 (docs/ADR012-auth.md §9b): a key records how its creator was signed
// in, which a workspace that requires Google login reads; a creator with no
// recorded sign-in stamps "other", so no new key reads as one that predates
// the stamp.
func TestCreateAPIKeyStampsTheCreatorsSignIn(t *testing.T) {
	for signIn, want := range map[core.SignIn]core.SignIn{
		core.SignInGoogle:     core.SignInGoogle,
		core.SignInPassword:   core.SignInPassword,
		core.SignInUnrecorded: core.SignInOther,
	} {
		store := newFakeKeyStore()
		svc := &Service{
			Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
			APIKeys: store,
			Binding: newFakeBinder(),
		}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session", Human: true, SignIn: signIn})
		created, err := svc.CreateAPIKey(ctx, "", "agent", nil)
		if err != nil {
			t.Fatalf("CreateAPIKey: %v", err)
		}
		if got := store.keys[created.ID].CreatedSignIn; got != want {
			t.Errorf("a key created signed in as %q is stamped %q, want %q", signIn, got, want)
		}
	}
}

func TestCreateAPIKeyRollsBackWhenDeletionStartsDuringIssuance(t *testing.T) {
	keyStore := newFakeKeyStore()
	binder := newFakeBinder()
	binder.deletionReads = []bool{false, true}
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: keyStore,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	_, err := svc.CreateAPIKey(ctx, "", "racing-agent", nil)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ACCOUNT_DELETION_PENDING" {
		t.Fatalf("CreateAPIKey = %v, want ACCOUNT_DELETION_PENDING", err)
	}
	if len(keyStore.keys) != 0 || len(binder.bound) != 0 || len(binder.unbound) != 1 {
		t.Fatalf("racing key survived rollback: keys=%d bound=%d unbound=%v", len(keyStore.keys), len(binder.bound), binder.unbound)
	}
}

func TestCreateAPIKeyEnforcesWorkspaceActiveQuota(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store, Binding: binder, MaxActiveKeys: 1,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	if _, err := svc.CreateAPIKey(ctx, "", "first", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAPIKey(ctx, "", "second", nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second key = %v, want active-key conflict", err)
	}
	if len(store.keys) != 1 {
		t.Fatalf("Hydra keys = %d, want 1", len(store.keys))
	}
}

func TestCreateAPIKeyQuotaLockerSerializesAcrossServiceInstances(t *testing.T) {
	keyStore := newFakeKeyStore()
	binder := &lockingBinder{fakeBinder: newFakeBinder()}
	base := &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}
	services := []*Service{
		{Base: base, APIKeys: keyStore, Binding: binder, MaxActiveKeys: 1},
		{Base: base, APIKeys: keyStore, Binding: binder, MaxActiveKeys: 1},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	errs := make(chan error, len(services))
	for i, svc := range services {
		go func() {
			_, err := svc.CreateAPIKey(ctx, "", fmt.Sprintf("key-%d", i), nil)
			errs <- err
		}()
	}
	var successes, conflicts int
	for range services {
		err := <-errs
		switch {
		case err == nil:
			successes++
		case errors.Is(err, core.ErrConflict):
			conflicts++
		default:
			t.Fatalf("concurrent CreateAPIKey: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 || len(keyStore.keys) != 1 {
		t.Fatalf("successes=%d conflicts=%d keys=%d, want 1/1/1", successes, conflicts, len(keyStore.keys))
	}
}

func TestCreateAPIKeyEnforcesWorkspaceCreationRate(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store, Binding: binder,
		CreationLimiter: core.NewKeyedRateLimiter[string](1, 1, time.Hour, time.Minute),
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	if _, err := svc.CreateAPIKey(ctx, "", "first", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateAPIKey(ctx, "", "second", nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second key = %v, want creation-rate conflict", err)
	}
}

func TestCreateAPIKeyNoTenantIsRefused(t *testing.T) {
	// Binding wired (store on) but the caller resolves to no tenant — a
	// mint-eligible caller with no workspace to bind into (a machine caller is
	// already refused earlier by the credential-class gate, round-7 F3).
	// Minting must refuse, not produce an orphaned, tuple-less key nobody can
	// ever bind later.
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "unbound-caller", Method: "session"})

	if _, err := svc.CreateAPIKey(ctx, "", "agent", nil); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("no-tenant caller: want ErrBadRequest, got %v", err)
	}
	if len(store.keys) != 0 {
		t.Errorf("no Hydra client should have been minted, store has %d", len(store.keys))
	}
}

func TestCreateAPIKeyBindFailureRollsBackHydraClient(t *testing.T) {
	store := newFakeKeyStore()
	binder := &fakeBinder{failNext: 1, bound: map[string]string{}}
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	if _, err := svc.CreateAPIKey(ctx, "", "agent", nil); err == nil {
		t.Fatal("bind failure must surface as an error")
	}
	// No orphaned credential: the Hydra client created before the failed bind
	// must be deleted, not left live with no tenant to authorize against.
	if len(store.keys) != 0 {
		t.Errorf("Hydra client left behind after bind failure: %d keys in store", len(store.keys))
	}
}

func TestRevokeAPIKeyUnbindsFromTenant(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	created, err := svc.CreateAPIKey(ctx, "", "agent", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.RevokeAPIKey(ctx, "", created.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if len(binder.unbound) != 1 || binder.unbound[0] != created.ID {
		t.Errorf("unbound = %v, want [%s]", binder.unbound, created.ID)
	}
}

// TestRevokeAPIKeyFailsClosedWhenUnbindFails (codex round-16 #13): a failed
// tenant unbind must surface as an error and leave the Hydra client in place
// so the caller can retry — never report success with residual FGA authority.
func TestRevokeAPIKeyFailsClosedWhenUnbindFails(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	binder.failUnbind = true
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	created, err := svc.CreateAPIKey(ctx, "", "agent", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.RevokeAPIKey(ctx, "", created.ID); err == nil {
		t.Fatal("revoke must fail when UnbindKey fails")
	}
	if len(store.keys) != 1 {
		t.Errorf("Hydra client deleted despite unbind failure: %d keys remain", len(store.keys))
	}
	if len(binder.unbound) != 0 {
		t.Errorf("unbind recorded success despite failure: %v", binder.unbound)
	}
}

// --- w6/m18: ListAPIKeys/RevokeAPIKey workspace scoping ---

func TestListAPIKeysScopedToTargetWorkspace(t *testing.T) {
	// dana belongs to both tea-a (her default) and tea-b; a key exists in
	// each. Listing must return ONLY the targeted workspace's key — before
	// this milestone ListAPIKeys had no tenant filter at all and returned
	// every workspace's keys to any caller who could manage their own.
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: coretest.Members{"identity-a": {"tea-a", "tea-b"}}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	keyA, err := svc.CreateAPIKey(ctx, "", "agent-a", nil) // no ownerId => default, tea-a
	if err != nil {
		t.Fatalf("create agent-a: %v", err)
	}
	keyB, err := svc.CreateAPIKey(ctx, "tea-b", "agent-b", nil)
	if err != nil {
		t.Fatalf("create agent-b: %v", err)
	}

	listA, err := svc.ListAPIKeys(ctx, "", false)
	if err != nil {
		t.Fatalf("list default: %v", err)
	}
	if len(listA) != 1 || listA[0].ID != keyA.ID {
		t.Errorf("list default (tea-a) = %+v, want exactly [%s]", listA, keyA.ID)
	}

	listB, err := svc.ListAPIKeys(ctx, "tea-b", false)
	if err != nil {
		t.Fatalf("list tea-b: %v", err)
	}
	if len(listB) != 1 || listB[0].ID != keyB.ID {
		t.Errorf("list tea-b = %+v, want exactly [%s]", listB, keyB.ID)
	}
}

func TestRevokeAPIKeyRefusesCrossWorkspaceTarget(t *testing.T) {
	// A key bound to tea-a must not be revocable by naming tea-b, even though
	// dana administers both — the same cross-workspace gate w6/m14 gave
	// Apps/Databases/KeyValues. Before this milestone RevokeAPIKey had no
	// ownership check at all: any key id could be deleted by anyone who could
	// manage keys in ANY workspace.
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: coretest.Members{"identity-a": {"tea-a", "tea-b"}}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	keyA, err := svc.CreateAPIKey(ctx, "", "agent-a", nil) // tea-a
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Naming tea-b scopes the request: the key is not in it (w5/086).
	if err := svc.RevokeAPIKey(ctx, "tea-b", keyA.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("revoke tea-a's key targeting tea-b: want ErrNotFound, got %v", err)
	}
	if _, ok := store.keys[keyA.ID]; !ok {
		t.Error("refused revoke must not delete the key")
	}

	// Targeting its own workspace succeeds.
	if err := svc.RevokeAPIKey(ctx, "tea-a", keyA.ID); err != nil {
		t.Errorf("revoke tea-a's key targeting tea-a: %v", err)
	}
}

func TestRevokeAPIKeyRefusesUnboundKey(t *testing.T) {
	// w1/m53: an unbound key (present in the store but with no tenant binding)
	// must not be deletable by a workspace-scoped caller. The old code fell
	// through to Delete, letting a can_manage_keys caller in any workspace remove
	// an orphaned credential that belongs to nobody.
	store := newFakeKeyStore()
	binder := newFakeBinder()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: coretest.Members{"identity-a": {"tea-a", "tea-b"}}},
		APIKeys: store,
		Binding: binder,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})

	keyA, err := svc.CreateAPIKey(ctx, "", "agent-a", nil) // bound to tea-a
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	_ = binder.UnbindKey(ctx, keyA.ID) // orphan it: binding gone, key remains

	if err := svc.RevokeAPIKey(ctx, "tea-a", keyA.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("revoke unbound key: want ErrNotFound, got %v", err)
	}
	if _, ok := store.keys[keyA.ID]; !ok {
		t.Error("refused revoke must not delete the orphaned key")
	}
}

// countingAudit counts the audit rows the verbs write.
type countingAudit struct{ rows int }

func (a *countingAudit) Record(context.Context, core.AuditEvent) error {
	a.rows++
	return nil
}

// w4/194: with no ownerId, a bound key is revoked in its OWN workspace, not
// the caller's default — live, a member of three workspaces got a bare 403 for
// a key minted in their second one and the key stayed usable.
func TestRevokeAPIKeyWithoutOwnerResolvesKeyWorkspace(t *testing.T) {
	store := newFakeKeyStore()
	binder := newFakeBinder()
	audit := &countingAudit{}
	svc := &Service{
		Base: &core.Base{Namespace: "default", Workspace: coretest.Members{
			"identity-a": {"tea-a", "tea-b"},
			"identity-c": {"tea-c"},
			"viewer-b":   {"tea-b"},
		}, Authz: denySubjectChecker{"viewer-b"}, Audit: audit},
		APIKeys: store,
		Binding: binder,
	}
	dana := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-a", Method: "session"})
	outsider := core.WithIdentity(context.Background(), core.Identity{Subject: "identity-c", Method: "session"})

	keyB, err := svc.CreateAPIKey(dana, "tea-b", "agent-b", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// ADR072's by-id matrix (w5/m115): a key outside the caller's reach is a
	// 403, written once to the audit log; only an unknown id is a 404.
	audit.rows = 0
	if err := svc.RevokeAPIKey(outsider, "", keyB.ID); !errors.Is(err, core.ErrForbidden) || audit.rows != 1 {
		t.Errorf("non-member revoke = %v with %d audit rows, want ErrForbidden recorded once", err, audit.rows)
	}
	if err := svc.RevokeAPIKey(outsider, "", "no-such-key"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("non-member revoke of unknown id: want ErrNotFound, got %v", err)
	}
	// A member without can_manage_keys is told so, not that the key is missing.
	viewer := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer-b", Method: "session"})
	if err := svc.RevokeAPIKey(viewer, "", keyB.ID); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("viewer revoke: want ErrForbidden, got %v", err)
	}
	if _, ok := store.keys[keyB.ID]; !ok {
		t.Fatal("refused revoke must not delete the key")
	}

	// A workspace the request itself names still decides (MCP/GraphQL).
	if err := svc.RevokeAPIKey(core.WithWorkspace(dana, "tea-a"), "", keyB.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("named mismatched workspace: want ErrNotFound, got %v", err)
	}

	audit.rows = 0
	if err := svc.RevokeAPIKey(dana, "", keyB.ID); err != nil {
		t.Fatalf("member revoke without ownerId: %v", err)
	}
	if audit.rows != 1 {
		t.Errorf("ownerless revoke wrote %d audit rows, want exactly one", audit.rows)
	}
	if _, ok := store.keys[keyB.ID]; ok {
		t.Error("key still present after revoke")
	}
	if len(binder.unbound) != 1 || binder.unbound[0] != keyB.ID {
		t.Errorf("unbound = %v, want [%s]", binder.unbound, keyB.ID)
	}
}

// denySubjectChecker allows every check except those for one subject.
type denySubjectChecker struct{ denied string }

func (c denySubjectChecker) Check(_ context.Context, subject, _, _ string) (bool, error) {
	return !strings.Contains(subject, c.denied), nil
}

func TestCreateAPIKeyNilBindingMintsUnbound(t *testing.T) {
	// Store off (Binding nil): keys mint unbound, byte-identical to before
	// tenant onboarding existed — no tenant lookup, no refusal.
	store := newFakeKeyStore()
	svc := newService(store)
	ctx := context.Background() // no identity at all — must not matter

	created, err := svc.CreateAPIKey(ctx, "", "agent", nil)
	if err != nil || created.ID == "" {
		t.Fatalf("nil Binding: %v %+v", err, created)
	}
}

// --- Verb behavior ---

func TestAPIKeyVerbs(t *testing.T) {
	store := newFakeKeyStore()
	svc := newService(store)
	ctx := context.Background()

	created, err := svc.CreateAPIKey(ctx, "", "ci-agent", nil)
	if err != nil || created.ID == "" || created.Secret == "" {
		t.Fatalf("create must return id+secret: %v %+v", err, created)
	}
	// No caller identity minted it, so it is no one's own: the default list
	// is empty, and the workspace-wide one holds it (authorization off).
	if own, err := svc.ListAPIKeys(ctx, "", false); err != nil || len(own) != 0 {
		t.Fatalf("an anonymous caller's own list = %+v, %v; want empty", own, err)
	}
	listed, _ := svc.ListAPIKeys(ctx, "", true)
	if len(listed) != 1 || listed[0].Secret != "" {
		t.Fatalf("list must omit secrets: %+v", listed)
	}
	if err := svc.RevokeAPIKey(ctx, "", created.ID); err != nil || len(store.keys) != 0 {
		t.Fatalf("revoke should delete: %v store=%d", err, len(store.keys))
	}
	// blank name => ErrBadRequest.
	if _, err := svc.CreateAPIKey(ctx, "", "  ", nil); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("blank name => ErrBadRequest, got %v", err)
	}
	// w21/023: the shared label rule — a control character or 101 code points is
	// refused with a named 400 and mints nothing; exactly 100 still creates.
	before := len(store.keys)
	for _, bad := range []string{"a\nb", "a\x07b", strings.Repeat("x", 101)} {
		if _, err := svc.CreateAPIKey(ctx, "", bad, nil); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("name %q => ErrBadRequest, got %v", bad, err)
		}
	}
	if len(store.keys) != before {
		t.Errorf("a refused name minted a key: %d -> %d", before, len(store.keys))
	}
	if _, err := svc.CreateAPIKey(ctx, "", strings.Repeat("é", 100), nil); err != nil {
		t.Errorf("a 100-code-point name must still create: %v", err)
	}
	// nil store => ErrAPIKeysUnavailable on every verb.
	nostore := newService(nil)
	if _, err := nostore.ListAPIKeys(ctx, "", false); !errors.Is(err, core.ErrAPIKeysUnavailable) {
		t.Errorf("nil store => ErrAPIKeysUnavailable, got %v", err)
	}
}

// --- REST + GraphQL fragments ---

func serveREST(svc *Service, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func TestRESTAPIKeyLifecycle(t *testing.T) {
	svc := newService(newFakeKeyStore())

	w := serveREST(svc, "POST", "/v1/api-keys", `{"name":"ci"}`)
	if w.Code != 201 {
		t.Fatalf("create => 201, got %d", w.Code)
	}
	var created APIKey
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.Secret == "" {
		t.Fatalf("create must return secret: %+v", created)
	}
	var listed []APIKey
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/api-keys", "").Body.Bytes(), &listed)
	if len(listed) != 0 {
		t.Fatalf("an anonymous caller's own list = %+v, want empty", listed)
	}
	_ = json.Unmarshal(serveREST(svc, "GET", "/v1/api-keys?allMembers=true", "").Body.Bytes(), &listed)
	if len(listed) != 1 || listed[0].Secret != "" {
		t.Fatalf("list omits secrets: %+v", listed)
	}
	for _, bad := range []string{"yes", "1x", "%20"} {
		if w := serveREST(svc, "GET", "/v1/api-keys?allMembers="+bad, ""); w.Code != 400 {
			t.Errorf("allMembers=%s => %d, want 400", bad, w.Code)
		}
	}
	if serveREST(svc, "DELETE", "/v1/api-keys/"+created.ID, "").Code != 204 {
		t.Error("revoke => 204")
	}
	if serveREST(svc, "DELETE", "/v1/api-keys/"+created.ID, "").Code != 404 {
		t.Error("revoke of missing => 404")
	}
	if serveREST(svc, "POST", "/v1/api-keys", `{"name":"  "}`).Code != 400 {
		t.Error("blank name => 400")
	}
	if serveREST(svc, "POST", "/v1/api-keys", `{"name":"a\u0007b"}`).Code != 400 {
		t.Error("control-character name => 400")
	}
	if serveREST(svc, "POST", "/v1/api-keys", `{"name":"`+strings.Repeat("x", 101)+`"}`).Code != 400 {
		t.Error("101-code-point name => 400")
	}
	// nil store => 503.
	if serveREST(newService(nil), "GET", "/v1/api-keys", "").Code != 503 {
		t.Error("no store => 503")
	}
}

func TestGraphQLAPIKeys(t *testing.T) {
	store := newFakeKeyStore()
	svc := newService(store)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	run := func(q string) map[string]any {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()})
		if len(res.Errors) > 0 {
			t.Fatalf("gql %q: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	key := run(`mutation { createApiKey(name:"dash") { id name secret } }`)["createApiKey"].(map[string]any)
	if key["secret"] == "" {
		t.Fatalf("createApiKey must return secret: %+v", key)
	}
	if own := run(`{ apiKeys { id } }`)["apiKeys"].([]any); len(own) != 0 {
		t.Fatalf("an anonymous caller's own apiKeys = %+v, want empty", own)
	}
	keys := run(`{ apiKeys(allMembers: true) { id secret } }`)["apiKeys"].([]any)
	if len(keys) != 1 || keys[0].(map[string]any)["secret"] != "" {
		t.Fatalf("apiKeys must omit secrets: %+v", keys)
	}
	if run(fmt.Sprintf(`mutation { revokeApiKey(id:%q) }`, key["id"]))["revokeApiKey"] != true {
		t.Fatal("revokeApiKey should be true")
	}
}

// --- Production Hydra store ---

// fakeHydraAdmin fakes the client-management slice of Hydra's admin API.
func fakeHydraAdmin(t *testing.T) *httptest.Server {
	t.Helper()
	// A platform client (not a bex API key): List hides it, Delete refuses it.
	clients := map[string]hydraClient{
		"platform-client": {ClientID: "platform-client", ClientName: "bex bootstrap"},
	}
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/admin/clients":
			var c hydraClient
			_ = json.NewDecoder(r.Body).Decode(&c)
			// No capability-scope allowlist: a machine key must not be able to
			// acquire a restriction it does not enforce (w4/112).
			if len(c.GrantTypes) != 1 || c.GrantTypes[0] != "client_credentials" ||
				c.AuthMethod != "client_secret_post" || c.Scope != "" || !isAPIKey(c) {
				http.Error(w, "unexpected client shape", http.StatusBadRequest)
				return
			}
			n++
			c.ClientID = fmt.Sprintf("client-%d", n)
			c.ClientSecret = "generated-secret"
			clients[c.ClientID] = c
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(c)
		case r.Method == http.MethodGet && r.URL.Path == "/admin/clients":
			out := make([]hydraClient, 0, len(clients))
			for _, c := range clients {
				c.ClientSecret = ""
				out = append(out, c)
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/admin/clients/"):
			c, ok := clients[strings.TrimPrefix(r.URL.Path, "/admin/clients/")]
			if !ok {
				http.NotFound(w, r)
				return
			}
			c.ClientSecret = ""
			_ = json.NewEncoder(w).Encode(c)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/admin/clients/"):
			// Minimal JSON Patch (RFC 6902): apply `add` ops targeting a
			// /metadata/<escaped-key> pointer, which is all bex's Touch emits.
			id := strings.TrimPrefix(r.URL.Path, "/admin/clients/")
			c, ok := clients[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			var ops []struct {
				Op    string `json:"op"`
				Path  string `json:"path"`
				Value any    `json:"value"`
			}
			_ = json.NewDecoder(r.Body).Decode(&ops)
			for _, op := range ops {
				key, ok := strings.CutPrefix(op.Path, "/metadata/")
				if op.Op != "add" || !ok {
					http.Error(w, "unsupported patch op", http.StatusBadRequest)
					return
				}
				// Unescape JSON Pointer (RFC 6901): ~1 => /, ~0 => ~.
				key = strings.ReplaceAll(key, "~1", "/")
				key = strings.ReplaceAll(key, "~0", "~")
				if c.Metadata == nil {
					c.Metadata = map[string]any{}
				}
				c.Metadata[key] = op.Value
			}
			clients[id] = c
			c.ClientSecret = ""
			_ = json.NewEncoder(w).Encode(c)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/admin/clients/"):
			id := strings.TrimPrefix(r.URL.Path, "/admin/clients/")
			if _, ok := clients[id]; !ok {
				http.NotFound(w, r)
				return
			}
			delete(clients, id)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestHydraAPIKeysStore(t *testing.T) {
	store := NewHydraAPIKeys(fakeHydraAdmin(t).URL)
	ctx := context.Background()

	created, err := store.Create(ctx, "agent-1", "user:minter", core.SignInGoogle)
	if err != nil || created.ID == "" || created.Secret == "" || created.Name != "agent-1" {
		t.Fatalf("Create: %v %+v", err, created)
	}
	// w7/m465: the creator's sign-in is stamped on the Hydra client beside the
	// creator, and read back by the gate.
	if creator, signIn, isKey, err := store.(interface {
		KeyCreator(context.Context, string) (string, core.SignIn, bool, error)
	}).KeyCreator(ctx, created.ID); err != nil || !isKey || creator != "user:minter" || signIn != core.SignInGoogle {
		t.Fatalf("KeyCreator of a new key = (%q, %q, %v, %v), want the creator and its Google sign-in", creator, signIn, isKey, err)
	}
	keys, err := store.List(ctx)
	if err != nil || len(keys) != 1 || keys[0].Secret != "" || keys[0].ID != created.ID {
		t.Fatalf("List should return only the bex key without secret: %v %+v", err, keys)
	}
	// Platform clients are invisible + irrevocable here.
	if err := store.Delete(ctx, "platform-client"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("deleting a platform client => ErrNotFound, got %v", err)
	}
	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := store.Delete(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Delete of missing => ErrNotFound, got %v", err)
	}
}

// TestAPIKeyMintGrantsNoCapabilityScope pins w4/112, and inverts what w4/m105
// asserted here.
//
// m105 made every RFC 9728-advertised scope grantable on a minted API-key
// client, so a discovery-driven client_credentials exchange would not be
// refused with invalid_scope. The exchange then succeeded — and the grant was
// INERT. A machine key is CapabilityExempt by design (ADR012,
// core.Identity.CanonicalScopes: capability scopes are a human-delegation
// concept), so the token answered {"scope":"bex.read"} and immediately
// performed a persisted write. Verified live: a service's
// maxShutdownDelaySeconds moved 137 → 61 under a token whose granted scope said
// read-only.
//
// m105's own definition of done offered both branches — "requesting the
// advertised scopes succeeds, OR discovery stops advertising them to this
// client class" — and took the first. This is the second, chosen because the
// alternative is a credential that claims a restriction nothing enforces.
//
// The token-exchange leg needs a live Hydra and is not covered here; this
// asserts the admin create payload that decides whether that exchange can grant
// a capability at all.
func TestAPIKeyMintGrantsNoCapabilityScope(t *testing.T) {
	var gotScope string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/admin/clients" {
			http.NotFound(w, r)
			return
		}
		var c hydraClient
		_ = json.NewDecoder(r.Body).Decode(&c)
		gotScope = c.Scope
		c.ClientID = "minted-key"
		c.ClientSecret = "secret-once"
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(c)
	}))
	t.Cleanup(srv.Close)

	created, err := NewHydraAPIKeys(srv.URL).Create(context.Background(), "qa-key", "user:qa", core.SignInPassword)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if gotScope != "" {
		t.Fatalf("mint Scope = %q, want none — a machine key must not be able to hold a capability restriction it does not enforce", gotScope)
	}
	// Belt and braces: not one of the advertised capabilities may leak in.
	for _, scope := range core.AdvertisedScopes() {
		if strings.Contains(gotScope, scope) {
			t.Errorf("minted key allowlists %q", scope)
		}
	}
	if created.Secret == "" || created.ID != "minted-key" {
		t.Fatalf("create response incomplete: %+v", created)
	}
}

// TestAPIKeyRoundTripListRevokeTouch covers the Hydra-admin legs of mint →
// list (no secret) → touch last-used → revoke. Token exchange and bearer
// introspection need a live Hydra public endpoint and stay uncovered in CI.
func TestAPIKeyRoundTripListRevokeTouch(t *testing.T) {
	store := NewHydraAPIKeys(fakeHydraAdmin(t).URL)
	ctx := context.Background()

	created, err := store.Create(ctx, "round-trip", "user:qa", core.SignInPassword)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	keys, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(keys) != 1 || keys[0].ID != created.ID || keys[0].Secret != "" {
		t.Fatalf("list after mint: %+v", keys)
	}
	if keys[0].LastUsedAt != "" {
		t.Fatalf("fresh key last-used = %q, want empty", keys[0].LastUsedAt)
	}

	at := time.Date(2026, 9, 13, 19, 8, 38, 0, time.UTC)
	if err := store.Touch(ctx, created.ID, at); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	keys, err = store.List(ctx)
	if err != nil {
		t.Fatalf("List after touch: %v", err)
	}
	if keys[0].LastUsedAt != at.Format(time.RFC3339) {
		t.Fatalf("lastUsedAt = %q, want %s", keys[0].LastUsedAt, at.Format(time.RFC3339))
	}

	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	keys, err = store.List(ctx)
	if err != nil || len(keys) != 0 {
		t.Fatalf("list after revoke: %v %+v", err, keys)
	}
	if err := store.Delete(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("re-revoke: %v", err)
	}
}

// TestHydraClientPathEscapesStructuralCharacters is the codex-security
// 2026-08 F9 regression: the caller-supplied id must be percent-encoded into
// the Hydra admin path, never concatenated raw — '/', '?', or '#' in an id
// would change WHICH admin resource is addressed (a second path segment, a
// query, a fragment) rather than name a client. Unreachable in the multi-tenant
// configuration (the tenant binding rejects such ids first), but the store
// must not depend on that guard alone.
func TestHydraClientPathEscapesStructuralCharacters(t *testing.T) {
	for _, id := range []string{"a/b", "a?b=c", "a#frag", "../admin/clients", "plain-id"} {
		path := hydraClientPath(id)
		// The path is exactly one segment deep: /admin/clients/<encoded-id>,
		// with no second raw slash, no '?', no '#'.
		rest := strings.TrimPrefix(path, "/admin/clients/")
		if strings.ContainsAny(rest, "/?#") {
			t.Errorf("hydraClientPath(%q) = %q: raw structural character survived escaping", id, path)
		}
		if unescaped, err := url.PathUnescape(rest); err != nil || unescaped != id {
			t.Errorf("hydraClientPath(%q): decoded segment = %q (err %v), want the id back", id, unescaped, err)
		}
	}
}

// --- Metadata: created-by + last-used (w4/m13) ---

func TestHydraStoreMetadata(t *testing.T) {
	store := NewHydraAPIKeys(fakeHydraAdmin(t).URL)
	ctx := context.Background()

	created, err := store.Create(ctx, "agent-1", "user:minter", core.SignInPassword)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	list := func() APIKey {
		keys, err := store.List(ctx)
		if err != nil || len(keys) != 1 {
			t.Fatalf("List: %v %+v", err, keys)
		}
		return keys[0]
	}
	// created-by is stamped at mint and surfaces on list; last-used starts empty.
	if k := list(); k.CreatedBy != "user:minter" || k.LastUsedAt != "" {
		t.Fatalf("after create: createdBy=%q lastUsedAt=%q, want minter/empty", k.CreatedBy, k.LastUsedAt)
	}

	// Touch stamps last-used; a second read reflects it, created-by unchanged.
	used := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)
	if err := store.Touch(ctx, created.ID, used); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	if k := list(); k.LastUsedAt != used.Format(time.RFC3339) || k.CreatedBy != "user:minter" {
		t.Fatalf("after touch: lastUsedAt=%q createdBy=%q", k.LastUsedAt, k.CreatedBy)
	}

	// Touch is a no-op (no error, no write) for a non-api-key platform client and
	// for an unknown id — the auth gate calls it for every introspected token.
	if err := store.Touch(ctx, "platform-client", used); err != nil {
		t.Fatalf("Touch of platform client should no-op, got %v", err)
	}
	if err := store.Touch(ctx, "does-not-exist", used); err != nil {
		t.Fatalf("Touch of unknown id should no-op, got %v", err)
	}
}

func TestCreateAPIKeyStampsCaller(t *testing.T) {
	store := newFakeKeyStore()
	svc := newService(store)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user:alice", Method: "session"})

	created, err := svc.CreateAPIKey(ctx, "", "for-alice", nil)
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if got := store.keys[created.ID].CreatedBy; got != "user:alice" {
		t.Fatalf("stored createdBy = %q, want user:alice", got)
	}
	if created.CreatedBy != "" {
		t.Fatalf("createdBy = %q for a person with no usr- id, want empty", created.CreatedBy)
	}
	// With no identity in context, created-by is simply empty (no crash).
	anon, err := svc.CreateAPIKey(context.Background(), "", "anon", nil)
	if err != nil || anon.CreatedBy != "" {
		t.Fatalf("anon create: %v createdBy=%q, want empty", err, anon.CreatedBy)
	}
}

// recordingStore counts Touch calls and signals each on a channel, so the
// Service's async+throttled dispatch is observable deterministically.
type recordingStore struct {
	touchCh chan time.Time
}

func (recordingStore) Create(context.Context, string, string, core.SignIn) (APIKey, error) {
	return APIKey{}, nil
}
func (recordingStore) List(context.Context) ([]APIKey, error) { return nil, nil }
func (recordingStore) Get(context.Context, string) (APIKey, error) {
	return APIKey{}, core.ErrNotFound
}
func (recordingStore) Delete(context.Context, string) error            { return nil }
func (recordingStore) KeyOwner(context.Context, string) (string, bool) { return "", false }
func (r recordingStore) Touch(_ context.Context, _ string, at time.Time) error {
	r.touchCh <- at
	return nil
}

func TestTouchAPIKeyThrottleAndAsync(t *testing.T) {
	st := recordingStore{touchCh: make(chan time.Time, 8)}
	now := time.Unix(1_000_000, 0).UTC()
	svc := &Service{Base: &core.Base{Namespace: "default", Clock: func() time.Time { return now }}, APIKeys: st}

	waitTouch := func() (time.Time, bool) {
		select {
		case at := <-st.touchCh:
			return at, true
		case <-time.After(time.Second):
			return time.Time{}, false
		}
	}
	noTouch := func() {
		select {
		case at := <-st.touchCh:
			t.Fatalf("unexpected touch dispatched at %v", at)
		case <-time.After(100 * time.Millisecond):
		}
	}

	// Two touches in the same minute dispatch exactly one store write.
	svc.TouchAPIKey("key-1")
	svc.TouchAPIKey("key-1")
	if at, ok := waitTouch(); !ok || !at.Equal(now) {
		t.Fatalf("first touch not dispatched with the call-time timestamp: %v %v", at, ok)
	}
	noTouch()

	// A different key is throttled independently.
	svc.TouchAPIKey("key-2")
	if _, ok := waitTouch(); !ok {
		t.Fatal("second key should dispatch its own touch")
	}

	// Past the throttle window, key-1 dispatches again — and the elapsed entries
	// are evicted so the throttle map stays bounded by keys used within the window
	// (only key-1 remains; key-2's window has passed).
	now = now.Add(touchThrottle + time.Second)
	svc.TouchAPIKey("key-1")
	if _, ok := waitTouch(); !ok {
		t.Fatal("touch after the throttle window should dispatch")
	}
	svc.touchMu.Lock()
	remaining := len(svc.nextTouch)
	svc.touchMu.Unlock()
	if remaining != 1 {
		t.Fatalf("throttle map should evict elapsed entries, len = %d, want 1", remaining)
	}

	// Guard rails: nil store and empty id never dispatch.
	(&Service{Base: svc.Base}).TouchAPIKey("key-1")
	svc.TouchAPIKey("")
	noTouch()
}

// TestHydraListFollowsCursorPages pins codex-security round 12, finding 7: the
// Hydra admin list is cursor-paginated, and the store must follow the Link
// header's rel="next" to the last page — the old single request under-counted
// the active-key quota and hid inventory once a deployment passed one page.
// A Link-free response still terminates after one page (the degraded shape).
func TestHydraListFollowsCursorPages(t *testing.T) {
	// Pages of two, cursor-keyed — page 1: platform + a bex key, page 2: the
	// bex key the old code never saw, then no next link.
	pages := map[string][]hydraClient{
		"": {
			{ClientID: "platform-client", ClientName: "bex bootstrap"},
			{ClientID: "k1", Metadata: map[string]any{apiKeyMarker: true}},
		},
		"cursor-2": {
			{ClientID: "k2", Metadata: map[string]any{apiKeyMarker: true}},
			{ClientID: "k3", Metadata: map[string]any{apiKeyMarker: true}},
		},
	}
	nextFor := map[string]string{"": "/admin/clients?page_size=500&page_token=cursor-2"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/clients" {
			http.NotFound(w, r)
			return
		}
		token := r.URL.Query().Get("page_token")
		page, ok := pages[token]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if next, ok := nextFor[token]; ok {
			w.Header().Set("Link", fmt.Sprintf("<%s>; rel=\"next\"", srvURL(r)+next))
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer srv.Close()

	keys, err := NewHydraAPIKeys(srv.URL).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, k := range keys {
		got[k.ID] = true
	}
	if len(keys) != 3 || !got["k1"] || !got["k2"] || !got["k3"] {
		t.Fatalf("paginated List = %v, want k1 k2 k3 (platform client filtered)", keys)
	}
}

// srvURL rebuilds the request's own origin so the Link header mirrors Hydra's
// absolute-URL shape without the test needing the server URL up front.
func srvURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// --- w2/m163: workspace-scoped teardown on membership exit -------------------

// seedBoundKey mints a key attributed to `createdBy` and binds it to `tenantID`
// ("" leaves it unbound), the shape CreateAPIKey produces in production.
func seedBoundKey(t *testing.T, ks *fakeKeyStore, b *fakeBinder, id, createdBy, tenantID string) {
	t.Helper()
	ks.keys[id] = APIKey{ID: id, Name: id, CreatedBy: createdBy}
	if tenantID != "" {
		if err := b.BindKey(context.Background(), id, tenantID, createdBy); err != nil {
			t.Fatalf("bind %s: %v", id, err)
		}
	}
}

// CleanupSubjectInWorkspace revokes exactly the keys the departing subject
// created in THAT workspace — the w2/m163 disposition. Scope is the whole point:
// leaving one workspace says nothing about the subject's keys elsewhere, and
// says nothing at all about anybody else's.
func TestCleanupSubjectInWorkspaceScopesToThatWorkspace(t *testing.T) {
	ks := newFakeKeyStore()
	b := newFakeBinder()
	seedBoundKey(t, ks, b, "key-target-1", "bob", "tea-1")
	seedBoundKey(t, ks, b, "key-target-2", "bob", "tea-1")
	seedBoundKey(t, ks, b, "key-other-ws", "bob", "tea-2")
	seedBoundKey(t, ks, b, "key-unbound", "bob", "")
	seedBoundKey(t, ks, b, "key-someone-else", "alice", "tea-1")

	td := AccountTeardown{Store: ks, Binding: b}
	revoked, err := td.CleanupSubjectInWorkspace(context.Background(), "bob", "tea-1")
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if len(revoked) != 2 {
		t.Fatalf("revoked = %v, want the two keys bob created in tea-1", revoked)
	}
	for _, id := range []string{"key-target-1", "key-target-2"} {
		if _, live := ks.keys[id]; live {
			t.Errorf("%s survived in Hydra", id)
		}
		if _, bound := b.TenantForKey(context.Background(), id); bound {
			t.Errorf("%s is still bound — it would keep authorizing", id)
		}
	}
	for _, id := range []string{"key-other-ws", "key-unbound", "key-someone-else"} {
		if _, live := ks.keys[id]; !live {
			t.Errorf("%s was revoked but is out of scope", id)
		}
	}
	// The one that matters most for the reported gap: after disposal the key
	// resolves to NO workspace, so a token bearing it can no longer authorize
	// anywhere — the binding, not the Hydra client, is what granted developer.
	if tenant, bound := b.TenantForKey(context.Background(), "key-target-1"); bound {
		t.Errorf("disposed key still resolves to workspace %q", tenant)
	}
	// And the other workspace's binding is intact, not collateral damage.
	if tenant, bound := b.TenantForKey(context.Background(), "key-other-ws"); !bound || tenant != "tea-2" {
		t.Errorf("key-other-ws binding = %q,%v; want tea-2,true", tenant, bound)
	}
}

// A failed unbind must abort BEFORE the Hydra delete and surface (codex
// round-16 #13). The binding is what still authorizes, so deleting the client
// first would leave a bound-but-clientless row that reports success.
func TestCleanupSubjectInWorkspaceFailsClosedOnUnbind(t *testing.T) {
	ks := newFakeKeyStore()
	b := newFakeBinder()
	seedBoundKey(t, ks, b, "key-1", "bob", "tea-1")
	b.failUnbind = true

	td := AccountTeardown{Store: ks, Binding: b}
	revoked, err := td.CleanupSubjectInWorkspace(context.Background(), "bob", "tea-1")
	if err == nil {
		t.Fatal("cleanup reported success over a failed unbind")
	}
	if len(revoked) != 0 {
		t.Errorf("revoked = %v, want nothing reported revoked", revoked)
	}
	if _, live := ks.keys["key-1"]; !live {
		t.Error("Hydra client deleted despite the failed unbind — the retry can no longer unbind it")
	}
}

// An empty workspace must be refused, not treated as "all workspaces": that
// would silently widen a per-workspace removal into the global account-deletion
// teardown and revoke the subject's keys everywhere.
func TestCleanupSubjectInWorkspaceRefusesAnEmptyWorkspace(t *testing.T) {
	ks := newFakeKeyStore()
	b := newFakeBinder()
	seedBoundKey(t, ks, b, "key-1", "bob", "tea-1")

	td := AccountTeardown{Store: ks, Binding: b}
	if _, err := td.CleanupSubjectInWorkspace(context.Background(), "bob", ""); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty workspace = %v, want ErrBadRequest", err)
	}
	if _, live := ks.keys["key-1"]; !live {
		t.Error("an empty-workspace call revoked keys anyway")
	}
}

// The account-deletion path stays GLOBAL by subject — narrowing it would leave
// a deleted account's keys alive in every workspace but one.
func TestCleanupSubjectStaysGlobal(t *testing.T) {
	ks := newFakeKeyStore()
	b := newFakeBinder()
	seedBoundKey(t, ks, b, "key-1", "bob", "tea-1")
	seedBoundKey(t, ks, b, "key-2", "bob", "tea-2")
	seedBoundKey(t, ks, b, "key-3", "bob", "")
	seedBoundKey(t, ks, b, "key-alice", "alice", "tea-1")

	td := AccountTeardown{Store: ks, Binding: b}
	if err := td.CleanupSubject(context.Background(), "bob"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	for _, id := range []string{"key-1", "key-2", "key-3"} {
		if _, live := ks.keys[id]; live {
			t.Errorf("%s survived account deletion", id)
		}
	}
	if _, live := ks.keys["key-alice"]; !live {
		t.Error("another subject's key was deleted")
	}
}

// --- w9/120: a deleted workspace's keys ------------------------------------

// workspaceKeys is fakeBinder with the binding side of the workspace purger:
// RevokeWorkspaceKey records the key as refused and keeps its binding, as
// tenancy.Service does.
type workspaceKeys struct {
	*fakeBinder
	refused    map[string]bool
	failRevoke bool
}

func newWorkspaceKeys() *workspaceKeys {
	return &workspaceKeys{fakeBinder: newFakeBinder(), refused: map[string]bool{}}
}

func (b *workspaceKeys) RevokeWorkspaceKey(_ context.Context, tenantID, clientID string) error {
	if b.failRevoke {
		return errors.New("openfga revoke failed")
	}
	if b.bound[clientID] != tenantID {
		return fmt.Errorf("%s is not bound to %s", clientID, tenantID)
	}
	b.refused[clientID] = true
	return nil
}

// hydraDown fails the Hydra delete of one key.
type hydraDown struct {
	*fakeKeyStore
	failing string
}

func (h *hydraDown) Delete(ctx context.Context, id string) error {
	if id == h.failing {
		return errors.New("hydra admin unavailable")
	}
	return h.fakeKeyStore.Delete(ctx, id)
}

// Deleting a workspace revokes every key bound there, whoever minted it, and
// nothing else: a key bound elsewhere and an unbound key stay. A binding whose
// Hydra client is already gone still has its authority taken.
func TestWorkspacePurgerRevokesEveryKeyBoundThere(t *testing.T) {
	ks := newFakeKeyStore()
	b := newWorkspaceKeys()
	seedBoundKey(t, ks, b.fakeBinder, "key-bob", "bob", "tea-1")
	seedBoundKey(t, ks, b.fakeBinder, "key-alice", "alice", "tea-1")
	seedBoundKey(t, ks, b.fakeBinder, "key-elsewhere", "bob", "tea-2")
	seedBoundKey(t, ks, b.fakeBinder, "key-unbound", "bob", "")
	b.bound["key-gone"] = "tea-1" // its Hydra client was deleted by hand

	if err := (WorkspacePurger{Store: ks, Binding: b}).PurgeWorkspace(context.Background(), "tea-1"); err != nil {
		t.Fatalf("purge: %v", err)
	}
	for _, id := range []string{"key-bob", "key-alice", "key-gone"} {
		if !b.refused[id] {
			t.Errorf("%s keeps its authority in the deleted workspace", id)
		}
		if _, live := ks.keys[id]; live {
			t.Errorf("%s survived in Hydra", id)
		}
	}
	for _, id := range []string{"key-elsewhere", "key-unbound"} {
		if b.refused[id] {
			t.Errorf("%s was revoked but is not bound to the deleted workspace", id)
		}
		if _, live := ks.keys[id]; !live {
			t.Errorf("%s was deleted but is not bound to the deleted workspace", id)
		}
	}
}

// The authority goes before the Hydra client, and a failure at either step
// fails the purge with the key still listed, so the retried delete finishes it.
func TestWorkspacePurgerConvergesOnRetry(t *testing.T) {
	ctx := context.Background()
	ks := &hydraDown{fakeKeyStore: newFakeKeyStore()}
	b := newWorkspaceKeys()
	seedBoundKey(t, ks.fakeKeyStore, b.fakeBinder, "key-1", "bob", "tea-1")
	seedBoundKey(t, ks.fakeKeyStore, b.fakeBinder, "key-2", "bob", "tea-1")
	purger := WorkspacePurger{Store: ks, Binding: b}

	b.failRevoke = true
	if err := purger.PurgeWorkspace(ctx, "tea-1"); err == nil {
		t.Fatal("purge reported success over a failed revoke")
	}
	if len(ks.keys) != 2 {
		t.Fatalf("a Hydra client was deleted before its key lost its authority: %v", ks.keys)
	}

	b.failRevoke = false
	ks.failing = "key-1"
	if err := purger.PurgeWorkspace(ctx, "tea-1"); err == nil {
		t.Fatal("purge reported success over a failed Hydra delete")
	}
	if !b.refused["key-1"] {
		t.Error("key-1 kept its authority while its Hydra client survived")
	}
	if left, _ := b.WorkspaceKeys(ctx, "tea-1"); !slices.Contains(left, "key-1") {
		t.Fatalf("key-1 is no longer listed in tea-1 (%v), so no retry can delete its Hydra client", left)
	}

	ks.failing = ""
	if err := purger.PurgeWorkspace(ctx, "tea-1"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(ks.keys) != 0 {
		t.Errorf("Hydra still knows %v after the retry", ks.keys)
	}
}

// w22/m402: the workspace two-factor gate needs to tell a bex API key (whose
// creator's second factor it borrows) from a platform client (exempt) and from
// a key minted before the created-by stamp (refused where 2FA is required).
func TestHydraKeyCreatorDistinguishesKeysPlatformClientsAndUnstampedKeys(t *testing.T) {
	var clients = map[string]hydraClient{
		"platform-client": {ClientID: "platform-client"},
		"stamped":         {ClientID: "stamped", Metadata: map[string]any{apiKeyMarker: true, createdByKey: "user-7"}},
		"unstamped":       {ClientID: "unstamped", Metadata: map[string]any{apiKeyMarker: true}},
		// w7/m465: the sign-in stamp rides beside the creator; a value outside
		// the vocabulary reads as "other", never Google.
		"google":  {ClientID: "google", Metadata: map[string]any{apiKeyMarker: true, createdByKey: "user-7", createdSignInKey: "oidc:google"}},
		"garbled": {ClientID: "garbled", Metadata: map[string]any{apiKeyMarker: true, createdByKey: "user-7", createdSignInKey: "oidc:google "}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/admin/clients/broken" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		c, ok := clients[strings.TrimPrefix(r.URL.Path, "/admin/clients/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(c)
	}))
	t.Cleanup(srv.Close)
	store := NewHydraAPIKeys(srv.URL).(interface {
		KeyCreator(context.Context, string) (string, core.SignIn, bool, error)
	})

	for name, want := range map[string]struct {
		creator string
		signIn  core.SignIn
		isKey   bool
		err     bool
	}{
		"stamped":         {creator: "user-7", isKey: true},
		"unstamped":       {isKey: true},
		"google":          {creator: "user-7", signIn: core.SignInGoogle, isKey: true},
		"garbled":         {creator: "user-7", signIn: core.SignInOther, isKey: true},
		"platform-client": {}, // not a bex API key
		"unknown":         {}, // not a client at all: nothing to attribute
		"broken":          {err: true},
	} {
		creator, signIn, isKey, err := store.KeyCreator(context.Background(), name)
		if (err != nil) != want.err || creator != want.creator || signIn != want.signIn || isKey != want.isKey {
			t.Errorf("%s: got (%q, %q, %v, %v), want %+v", name, creator, signIn, isKey, err, want)
		}
	}
}
