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

package workspaces

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// --- fakes -----------------------------------------------------------------

// fakeStore is an in-memory WorkspaceStore mirroring PGStore's classification
// (ErrConflict on duplicate name, ErrNotFound on missing id) so the service's
// error mapping can be asserted without Postgres.
type fakeStore struct {
	mu       sync.Mutex
	tenants  map[string]store.Tenant
	members  map[string][]store.TenantMember // tenantID -> members
	invites  map[string][]store.Invite       // tenantID -> outstanding invites (ChangePlan's seat/role guards)
	ownerIDs map[string]string               // subject -> own- id (lazy)
	apps     map[string]int                  // tenantID -> service count (ChangePlan's service-cap guard)
	// ownerSubjects mirrors tenants.owner_identity_id — absent means the
	// unbound (CreateWorkspace) shape, which is what most fixtures are.
	ownerSubjects map[string]string
	contactReads  int // TenantContactSubjects calls
	// deleting mirrors tenants.delete_started_at (w9/121).
	deleting map[string]bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		tenants:       map[string]store.Tenant{},
		members:       map[string][]store.TenantMember{},
		ownerSubjects: map[string]string{},
	}
}

func (f *fakeStore) CreateWorkspace(_ context.Context, name, plan, owner string) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.tenants {
		if t.Name == name {
			return store.Tenant{}, fmt.Errorf("workspace: %w", store.ErrConflict)
		}
	}
	id := fmt.Sprintf("tea-%d", len(f.tenants)+1)
	t := store.Tenant{ID: id, Name: name, Plan: plan, CreatedAt: time.Unix(int64(len(f.tenants)+1), 0).UTC()}
	f.tenants[id] = t
	f.members[id] = []store.TenantMember{{TenantID: id, Subject: owner, Role: "admin"}}
	return t, nil
}

func (f *fakeStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return store.Tenant{}, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	return t, nil
}

func (f *fakeStore) SetTenantDisplayName(_ context.Context, id, name string) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return store.Tenant{}, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	t.DisplayName = name
	f.tenants[id] = t
	return t, nil
}

// SetTenantRequireTwoFactor is PGStore's conditional write: changed=false when
// the row already holds enabled.
func (f *fakeStore) SetTenantRequireTwoFactor(_ context.Context, id string, enabled bool) (store.Tenant, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return store.Tenant{}, false, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	if t.RequireTwoFactor == enabled {
		return t, false, nil
	}
	t.RequireTwoFactor = enabled
	f.tenants[id] = t
	return t, true, nil
}

func (f *fakeStore) SetTenantRequireGoogleLogin(_ context.Context, id string, enabled bool) (store.Tenant, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return store.Tenant{}, false, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	if t.RequireGoogleLogin == enabled {
		return t, false, nil
	}
	t.RequireGoogleLogin = enabled
	f.tenants[id] = t
	return t, true, nil
}

func (f *fakeStore) UpdateTenantPlan(_ context.Context, id, plan string) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return store.Tenant{}, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	t.Plan = plan
	if !core.PlanAllows(plan, core.FeatureTwoFactorEnforcement) {
		t.RequireTwoFactor = false
	}
	if !core.PlanAllows(plan, core.FeatureGoogleLoginEnforcement) {
		t.RequireGoogleLogin = false
	}
	f.tenants[id] = t
	return t, nil
}

// CountAppsForTenant returns the fake service count seeded via f.apps (tests
// set it directly) — 0 (unlimited-safe) for any tenant not seeded.
func (f *fakeStore) CountAppsForTenant(_ context.Context, id string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.apps[id], nil
}

func (f *fakeStore) DeleteTenant(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.tenants[id]; !ok {
		return fmt.Errorf("workspace %s: %w", id, store.ErrNotFound)
	}
	delete(f.tenants, id)
	delete(f.members, id)
	return nil
}

func (f *fakeStore) StartTenantDelete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.tenants[id]; !ok {
		return fmt.Errorf("workspace %s: %w", id, store.ErrNotFound)
	}
	if f.deleting == nil {
		f.deleting = map[string]bool{}
	}
	f.deleting[id] = true
	return nil
}

// DeletingTenantAdmin mirrors PGStore's: a person recorded as an admin of a
// workspace whose delete has started.
func (f *fakeStore) DeletingTenantAdmin(_ context.Context, id, subject string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.deleting[id] {
		return false, nil
	}
	for _, m := range f.members[id] {
		if m.Subject == subject && m.Role == "admin" && (m.Kind == "" || m.Kind == store.MemberKindUser) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) ListTenantsForSubject(_ context.Context, subject string) ([]store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Tenant
	for id, ms := range f.members {
		for _, m := range ms {
			if m.Subject == subject {
				out = append(out, f.tenants[id])
			}
		}
	}
	// Mirror PGStore.ListTenantsForSubject's "ORDER BY t.created_at": the map
	// iteration above is unordered, but callers (List, GetWorkspace's own-
	// resolution) rely on oldest-first for the "default workspace" contract.
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// TenantContactSubjects mirrors PGStore's: the owner binding (ownerSubjects),
// else the oldest user admin. contactReads counts the calls.
func (f *fakeStore) TenantContactSubjects(_ context.Context, ids []string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.contactReads++
	out := map[string]string{}
	for _, id := range ids {
		if owner := f.ownerSubjects[id]; owner != "" {
			out[id] = owner
			continue
		}
		for _, m := range f.members[id] {
			if m.Role == "admin" && (m.Kind == "" || m.Kind == "user") {
				out[id] = m.Subject
				break
			}
		}
	}
	return out, nil
}

func (f *fakeStore) ListTenantMembers(_ context.Context, id string) ([]store.TenantMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.TenantMember(nil), f.members[id]...), nil
}

// ListInvites returns a workspace's outstanding invites — PGStore's contract:
// only unaccepted, unexpired rows, which is all the fake ever holds.
func (f *fakeStore) ListInvites(_ context.Context, id string) ([]store.Invite, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.Invite(nil), f.invites[id]...), nil
}

// invite records an outstanding invite on a workspace (the ChangePlan seat/role
// guards' fixture).
func (f *fakeStore) invite(tenantID, email, role string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.invites == nil {
		f.invites = map[string][]store.Invite{}
	}
	f.invites[tenantID] = append(f.invites[tenantID],
		store.Invite{TenantID: tenantID, Email: email, Role: role})
}

func (f *fakeStore) SubjectForOwnerID(_ context.Context, ownID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for subject, id := range f.ownerIDs {
		if id == ownID {
			return subject, nil
		}
	}
	return "", store.ErrNotFound
}

// OwnerIDsForSubjects mints a stable, well-formed own- id per subject (the
// PGStore's get-or-create semantics, for tests).
func (f *fakeStore) OwnerIDsForSubjects(_ context.Context, subjects []string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ownerIDs == nil {
		f.ownerIDs = map[string]string{}
	}
	out := make(map[string]string, len(subjects))
	for _, subject := range subjects {
		id, ok := f.ownerIDs[subject]
		if !ok {
			id = fmt.Sprintf("own-%020d", len(f.ownerIDs)+1)
			f.ownerIDs[subject] = id
		}
		out[subject] = id
	}
	return out, nil
}

func (f *fakeStore) CountWorkspacesForSubjectPlan(_ context.Context, subject, plan string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for id, ms := range f.members {
		if f.tenants[id].Plan != plan {
			continue
		}
		for _, m := range ms {
			if m.Subject == subject {
				n++
			}
		}
	}
	return n, nil
}

// fakeChecker allows or denies uniformly and records the (relation, object) of
// the last check, so tests can assert the verb authorized against the right
// workspace object.
type fakeChecker struct {
	allow      bool
	lastRel    string
	lastObject string
}

func (c *fakeChecker) Check(_ context.Context, _, relation, object string) (bool, error) {
	c.lastRel, c.lastObject = relation, object
	return c.allow, nil
}

// fakeResolver satisfies core.WorkspaceResolver (w1/m9) over a WorkspaceStore's
// ListTenantsForSubject — the same underlying tenant_members data
// TenantForIdentity reads in production, so defaultWorkspace's own- resolution
// exercises the real code path (Base.Tenant) rather than a parallel test-only
// heuristic. fakeStore's ListTenantsForSubject is deterministically sorted
// (oldest first), so index 0 here is stable across test runs.
type fakeResolver struct{ store WorkspaceStore }

func (r *fakeResolver) Tenant(ctx context.Context, id core.Identity) (string, bool) {
	ts, err := r.store.ListTenantsForSubject(ctx, id.Subject)
	if err != nil || len(ts) == 0 {
		return "", false
	}
	return ts[0].ID, true
}

// IsMember answers from the same membership list, so a caller with several
// workspaces is a member of all of them — not just the first (w6/m14).
func (r *fakeResolver) IsMember(ctx context.Context, id core.Identity, tenantID string) (bool, error) {
	ts, err := r.store.ListTenantsForSubject(ctx, id.Subject)
	if err != nil {
		return false, err
	}
	for _, t := range ts {
		if t.ID == tenantID {
			return true, nil
		}
	}
	return false, nil
}

// fakeGranter records grants and can be told to fail (to exercise the
// compensating rollback).
type fakeGranter struct {
	granted []string
	failErr error
}

type rejectingPaymentGate struct{}

func (rejectingPaymentGate) RequirePaymentMethod(context.Context, string) error {
	return core.NewPaymentRequiredError()
}

type rejectingBillingGate struct{}

func (rejectingBillingGate) CheckBillingMutationAllowed(context.Context, string) error {
	return core.ErrBillingEnforced
}

type enterpriseEntitlement struct {
	allow  bool
	called bool
}

func (e *enterpriseEntitlement) CheckEnterpriseEntitlement(context.Context, string, string) error {
	e.called = true
	if !e.allow {
		return core.NewBadRequestError("ENTERPRISE_ENTITLEMENT_REQUIRED", "operator approval required", nil)
	}
	return nil
}

func (g *fakeGranter) GrantWorkspaceAdmin(_ context.Context, tenantID, subject string) error {
	if g.failErr != nil {
		return g.failErr
	}
	g.granted = append(g.granted, tenantID+"/"+subject)
	return nil
}

// fakeRevoker records revokes.
type fakeRevoker struct{ revoked []string }

func (r *fakeRevoker) RevokeWorkspaceMember(_ context.Context, tenantID, subject, relation string) error {
	r.revoked = append(r.revoked, tenantID+"/"+subject+"/"+relation)
	return nil
}

// fakePurger records purges and can fail.
type fakePurger struct {
	purged  []string
	failErr error
}

func (p *fakePurger) PurgeWorkspace(_ context.Context, tenantID string) error {
	if p.failErr != nil {
		return p.failErr
	}
	p.purged = append(p.purged, tenantID)
	return nil
}

// flakyPurger fails its first failN PurgeWorkspace calls, then succeeds — a
// transient outage (OpenBao/k8s blip) that a retry recovers from. It counts its
// successful purges so a test can prove the retry actually completed the sweep.
type flakyPurger struct {
	failN     int
	calls     int
	succeeded int
}

func (p *flakyPurger) PurgeWorkspace(_ context.Context, _ string) error {
	p.calls++
	if p.calls <= p.failN {
		return errors.New("transient purge failure")
	}
	p.succeeded++
	return nil
}

// existenceProbePurger records, at purge time, whether the tenant row still
// exists — so a test can pin which phase (pre- or post-cascade) it ran in.
type existenceProbePurger struct {
	st       WorkspaceStore
	rowAlive *bool
}

func (p *existenceProbePurger) PurgeWorkspace(ctx context.Context, tenantID string) error {
	_, err := p.st.GetTenant(ctx, tenantID)
	alive := err == nil
	p.rowAlive = &alive
	return nil
}

// ctxAs returns a context carrying the given subject identity.
func ctxAs(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

func ctxAsMachine(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: "oauth2", ClientID: subject, Human: false,
	})
}

// allowSvc builds a Service with an allow-all checker and the given collaborators.
// The variadic purgers are wired as PRE-cascade purgers — the retry-safe phase
// the general Delete tests exercise; post-cascade purgers are set explicitly by
// the tests that need them.
func allowSvc(st WorkspaceStore, g WorkspaceGranter, r WorkspaceRevoker, kick func(), purgers ...WorkspacePurger) *Service {
	return &Service{
		Base:              &core.Base{Authz: &fakeChecker{allow: true}, Workspace: &fakeResolver{store: st}},
		Store:             st,
		Granter:           g,
		Revoker:           r,
		Kick:              kick,
		PreCascadePurgers: purgers,
	}
}

// --- Create ----------------------------------------------------------------

func TestCreate_WritesRowMembershipAndGrant(t *testing.T) {
	st := newFakeStore()
	g := &fakeGranter{}
	svc := allowSvc(st, g, nil, nil)

	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if w.Plan != "hobby" || w.Role != "admin" || !strings.HasPrefix(w.ID, "tea-") {
		t.Fatalf("view = %+v", w)
	}
	if got, err := st.GetTenant(context.Background(), w.ID); err != nil || got.Name != "acme" {
		t.Fatalf("row not persisted: %+v %v", got, err)
	}
	if len(g.granted) != 1 || g.granted[0] != w.ID+"/user:user-a" {
		t.Fatalf("grant = %v", g.granted)
	}
	members, _ := st.ListTenantMembers(context.Background(), w.ID)
	if len(members) != 1 || members[0].Subject != "user-a" || members[0].Role != "admin" {
		t.Fatalf("members = %+v", members)
	}
}

func TestCreate_RejectsMachineCredentialBeforeDurableAdminWrite(t *testing.T) {
	st := newFakeStore()
	g := &fakeGranter{}
	svc := allowSvc(st, g, nil, nil)

	if _, err := svc.Create(ctxAsMachine("client-1"), "machine-owned", "hobby"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("machine create: want forbidden, got %v", err)
	}
	if len(st.tenants) != 0 || len(g.granted) != 0 {
		t.Fatalf("machine create left durable state: tenants=%v grants=%v", st.tenants, g.granted)
	}
}

func TestCreate_PaidPlanRequiresBillingBeforeWrite(t *testing.T) {
	st := newFakeStore()
	g := &fakeGranter{}
	svc := allowSvc(st, g, nil, nil)
	svc.Payment = rejectingPaymentGate{}

	if _, err := svc.Create(ctxAs("user-a"), "free-first", "hobby"); err != nil {
		t.Fatalf("hobby create: %v", err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "paid", "pro"); !errors.Is(err, core.ErrPaymentRequired) {
		t.Fatalf("paid create: want payment required, got %v", err)
	}
	if len(st.tenants) != 1 {
		t.Fatalf("paid create wrote a tenant: %v", st.tenants)
	}
}

func TestCreate_EnterpriseRequiresOperatorEntitlementBeforeWrite(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)

	_, err := svc.Create(ctxAs("user-a"), "enterprise", store.PlanEnterprise)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ENTERPRISE_ENTITLEMENT_REQUIRED" {
		t.Fatalf("enterprise create error = %v, want explicit entitlement refusal", err)
	}
	if len(st.tenants) != 0 {
		t.Fatalf("enterprise create wrote a tenant: %v", st.tenants)
	}
}

func TestCreate_EnterpriseUsesOperatorEntitlement(t *testing.T) {
	st := newFakeStore()
	approval := &enterpriseEntitlement{allow: true}
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	svc.EnterpriseEntitlement = approval

	if _, err := svc.Create(ctxAs("user-a"), "enterprise", store.PlanEnterprise); err != nil {
		t.Fatalf("approved enterprise create: %v", err)
	}
	if !approval.called {
		t.Fatal("enterprise entitlement was not checked")
	}
}

func TestCreate_DefaultsToHobby(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("user-a"), "acme", "")
	if err != nil || w.Plan != store.PlanHobby {
		t.Fatalf("want hobby default, got %+v err=%v", w, err)
	}
}

func TestCreate_SixthHobbyRefused(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	ctx := ctxAs("user-a")
	for i := 0; i < 5; i++ {
		if _, err := svc.Create(ctx, fmt.Sprintf("w%d", i), "hobby"); err != nil {
			t.Fatalf("hobby #%d: %v", i, err)
		}
	}
	_, err := svc.Create(ctx, "w5", "hobby")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("6th hobby: want ErrBadRequest, got %v", err)
	}
	// A paid workspace is unaffected by the Hobby cap.
	if _, err := svc.Create(ctx, "paid", "pro"); err != nil {
		t.Fatalf("pro after 5 hobby: %v", err)
	}
}

func TestCreate_GrantFailureRollsBackRow(t *testing.T) {
	st := newFakeStore()
	g := &fakeGranter{failErr: errors.New("fga down")}
	svc := allowSvc(st, g, nil, nil)
	_, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err == nil {
		t.Fatal("want error on grant failure")
	}
	// No partial state: the compensating delete removed the row.
	if ws, _ := st.ListTenantsForSubject(context.Background(), "user-a"); len(ws) != 0 {
		t.Fatalf("row not rolled back: %+v", ws)
	}
}

// w4/679: a workspace create records one CreateWorkspaceEvent once the
// workspace exists, in the new workspace's own log and naming it; a create
// refused after authorization (a bad name, the payment gate, a failed admin
// grant) records none, and a denial still records its error row.
func TestCreate_RecordsOneRowOnlyForAWorkspaceThatExists(t *testing.T) {
	st := newFakeStore()
	g := &fakeGranter{failErr: errors.New("fga down")}
	svc := allowSvc(st, g, nil, nil)
	svc.Payment = rejectingPaymentGate{}
	audit := &recordingAudit{}
	svc.Audit = audit
	ctx := ctxAs("user-a")

	if _, err := svc.Create(ctx, "Bad Name", "hobby"); err == nil {
		t.Fatal("a bad name must be refused")
	}
	if _, err := svc.Create(ctx, "paid", "pro"); !errors.Is(err, core.ErrPaymentRequired) {
		t.Fatalf("paid create: want payment required, got %v", err)
	}
	if _, err := svc.Create(ctx, "acme", "hobby"); err == nil {
		t.Fatal("a failed admin grant must fail the create")
	}
	if rows := audit.verbs("workspaces.Create"); len(rows) != 0 {
		t.Fatalf("refused creates recorded %+v", rows)
	}

	g.failErr = nil
	w, err := svc.Create(ctx, "acme", "hobby")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	rows := audit.verbs("workspaces.Create")
	if len(rows) != 1 || rows[0].Outcome != core.AuditAllowed || rows[0].Resource != core.WorkspaceObject(w.ID) ||
		rows[0].TargetName != "acme" || rows[0].Caller != "user-a" {
		t.Fatalf("create rows = %+v, want one allowed on workspace:%s naming acme", rows, w.ID)
	}

	svc.Authz = &fakeChecker{allow: false}
	if _, err := svc.Create(ctx, "other", "hobby"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied create: want forbidden, got %v", err)
	}
	if rows := audit.verbs("workspaces.Create"); len(rows) != 2 || rows[1].Outcome != core.AuditDenied {
		t.Fatalf("a denied create must still record its denial: %+v", rows)
	}
}

func TestCreate_Guards(t *testing.T) {
	st := newFakeStore()
	// Deny-all checker → forbidden before any write.
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st, Granter: &fakeGranter{}}
	if _, err := denied.Create(ctxAs("user-a"), "acme", "hobby"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("deny-all: want forbidden, got %v", err)
	}
	// Bad name / bad plan → bad request (allow-all checker).
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	if _, err := svc.Create(ctxAs("user-a"), "Bad Name", "hobby"); !isResourceNameInvalid(err) {
		t.Fatalf("bad name: want 400 RESOURCE_NAME_INVALID, got %v", err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "acme", "platinum"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("bad plan: want bad request, got %v", err)
	}
	// No store wired → unavailable (still after the gate).
	nostore := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}}}
	if _, err := nostore.Create(ctxAs("user-a"), "acme", "hobby"); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("no store: want unavailable, got %v", err)
	}
}

// --- Rename ----------------------------------------------------------------

func TestRename_AdminOnly(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	chk := &fakeChecker{allow: true}
	svc.Base.Authz = chk
	renamed, err := svc.Rename(ctxAs("user-a"), w.ID, "acme2")
	if err != nil || renamed.Name != "acme2" {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	// Authorized against the exact workspace object with the manage relation.
	if chk.lastRel != core.RelCanManage || chk.lastObject != core.WorkspaceObject(w.ID) {
		t.Fatalf("authorized %s on %s, want %s on %s", chk.lastRel, chk.lastObject, core.RelCanManage, core.WorkspaceObject(w.ID))
	}

	// Non-admin (deny-all) is refused.
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	if _, err := denied.Rename(ctxAs("user-b"), w.ID, "x"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin rename: want forbidden, got %v", err)
	}
}

// isResourceNameInvalid reports whether err is the coded 400 refusing a name
// outside the resource-name rule.
func isResourceNameInvalid(err error) bool {
	var coded *core.CodedError
	return errors.Is(err, core.ErrBadRequest) && errors.As(err, &coded) && coded.Code == "RESOURCE_NAME_INVALID" && coded.Params["field"] == "name"
}

// w3/m246: a rename sets Render's freeform display name; the slug (the
// typable key) stays, and only unprintable or empty names are refused.
func TestRename_SetsAFreeformDisplayNameAndKeepsTheSlug(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := svc.Rename(ctxAs("user-a"), w.ID, "  Acme_2 & Co.'s Workspace ")
	if err != nil || renamed.Name != "Acme_2 & Co.'s Workspace" || renamed.Slug != "acme" {
		t.Fatalf("rename = (%+v, %v), want the trimmed display name and slug acme", renamed, err)
	}
	for _, bad := range []string{"", "   ", "a\nb", strings.Repeat("x", 101)} {
		if _, err := svc.Rename(ctxAs("user-a"), w.ID, bad); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("rename to %q: want 400, got %v", bad, err)
		}
	}
}

// customerNames records each rename the Stripe Customer was asked to follow.
type customerNames struct {
	calls [][3]string // workspace, previous, name
	err   error
}

func (c *customerNames) FollowWorkspaceRename(_ context.Context, workspaceID, previous, name string) error {
	c.calls = append(c.calls, [3]string{workspaceID, previous, name})
	return c.err
}

// w6/m628: a rename renames the Stripe Customer, the invoices' Bill-to, from
// the name the workspace had to the one it has now. A Stripe failure does
// not fail the rename, and a rename to the same name asks nothing.
func TestRename_FollowsIntoTheStripeCustomer(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	names := &customerNames{}
	svc.CustomerName = names
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rename(ctxAs("user-a"), w.ID, "Acme Corp"); err != nil {
		t.Fatal(err)
	}
	names.err = errors.New("stripe down")
	if renamed, err := svc.Rename(ctxAs("user-a"), w.ID, "Acme Inc"); err != nil || renamed.Name != "Acme Inc" {
		t.Fatalf("rename with Stripe down = (%+v, %v), want it renamed", renamed, err)
	}
	if _, err := svc.Rename(ctxAs("user-a"), w.ID, "Acme Inc"); err != nil {
		t.Fatal(err)
	}
	want := [][3]string{{w.ID, "acme", "Acme Corp"}, {w.ID, "Acme Corp", "Acme Inc"}}
	if !slices.Equal(names.calls, want) {
		t.Fatalf("Customer renames = %v, want %v", names.calls, want)
	}
}

func TestRename_NotFound(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	if _, err := svc.Rename(ctxAs("user-a"), "tea-missing", "x"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

// --- Delete ----------------------------------------------------------------

func TestDelete_TearsDownEverything(t *testing.T) {
	st := newFakeStore()
	rev := &fakeRevoker{}
	purge := &fakePurger{}
	var kicks int
	svc := allowSvc(st, &fakeGranter{}, rev, func() { kicks++ }, purge)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("row not deleted: %v", err)
	}
	if want := everyRoleOf(w.ID, "user-a"); !slices.Equal(rev.revoked, want) {
		t.Fatalf("revoked = %v, want %v", rev.revoked, want)
	}
	if kicks != 1 {
		t.Fatalf("kicks = %d, want 1", kicks)
	}
	if len(purge.purged) != 1 || purge.purged[0] != w.ID {
		t.Fatalf("purged = %v", purge.purged)
	}
}

// everyRoleOf is what a delete revokes of one member, whatever role their row
// names.
func everyRoleOf(workspaceID, subject string) []string {
	var out []string
	for _, role := range memberRoles {
		out = append(out, workspaceID+"/user:"+subject+"/"+role)
	}
	return out
}

func TestDelete_WrongConfirmationNoSideEffects(t *testing.T) {
	st := newFakeStore()
	rev := &fakeRevoker{}
	var kicks int
	svc := allowSvc(st, &fakeGranter{}, rev, func() { kicks++ })
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	// The bare workspace name is deliberately insufficient: Render's guard is
	// the full "sudo delete workspace <name>" phrase (w6/m5, workspace-lifecycle.md).
	err := svc.Delete(ctxAs("user-a"), w.ID, "acme")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("want bad request, got %v", err)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil {
		t.Fatalf("workspace destroyed on bad confirmation: %v", err)
	}
	if len(rev.revoked) != 0 || kicks != 0 {
		t.Fatalf("side effects on bad confirmation: revoked=%v kicks=%d", rev.revoked, kicks)
	}
}

// w3/m246: Render's guard names the workspace by its (display) name.
func TestDelete_ConfirmationUsesTheDisplayName(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if _, err := svc.Rename(ctxAs("user-a"), w.ID, "Acme Corp"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("slug confirmation after a rename: want bad request, got %v", err)
	}
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace Acme Corp"); err != nil {
		t.Fatalf("display-name confirmation: %v", err)
	}
}

// w3/m246: Render's owner name is the display name; the ?name= filter matches
// it or the slug, and the view carries both.
func TestListOwners_NameIsTheDisplayNameAndTheFilterMatchesEither(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if _, err := svc.Rename(ctxAs("user-a"), w.ID, "Acme Corp"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Acme Corp", "acme"} {
		got, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Names: []string{name}})
		if err != nil || len(got) != 1 || got[0].Name != "Acme Corp" || got[0].Slug != "acme" {
			t.Fatalf("ListOwners(name=%q) = (%+v, %v), want the one workspace named Acme Corp (slug acme)", name, got, err)
		}
	}
	if got, _ := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Names: []string{"acme corp"}}); len(got) != 0 {
		t.Fatalf("the name filter is exact, as on Render; got %+v", got)
	}

	// Renaming another workspace to this one's slug must not redirect the key:
	// slugs are unique, so the slug match wins outright.
	other, _ := svc.Create(ctxAs("user-a"), "other", "hobby")
	if _, err := svc.Rename(ctxAs("user-a"), other.ID, "acme"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Names: []string{"acme"}})
	if err != nil || len(got) != 1 || got[0].ID != w.ID {
		t.Fatalf("ListOwners(name=acme) = (%+v, %v), want only the workspace whose slug is acme", got, err)
	}
	// Two display names that collide (no slug match) both come back, so a
	// caller can report the ambiguity.
	if _, err := svc.Rename(ctxAs("user-a"), w.ID, "Shared"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rename(ctxAs("user-a"), other.ID, "Shared"); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.ListOwners(ctxAs("user-a"), OwnerFilter{Names: []string{"Shared"}}); len(got) != 2 {
		t.Fatalf("colliding display names = %+v, want both", got)
	}
}

func TestDelete_AdminOnly(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	if err := denied.Delete(ctxAs("user-b"), w.ID, "sudo delete workspace acme"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin delete: want forbidden, got %v", err)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil {
		t.Fatalf("forbidden delete still removed the row: %v", err)
	}
}

func TestDelete_PurgerFailureSurfaces(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil, &fakePurger{failErr: errors.New("bao down")})
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err == nil {
		t.Fatal("want purger error surfaced")
	}
	// A pre-cascade purger failure must LEAVE THE ROW INTACT so the delete is
	// retryable (w1/m61/t001): the confirmation phrase GetTenant re-reads on the
	// next attempt is still there. Before m61 the row was already dropped by the
	// time a purger ran, so a failure stranded the resource with no way back.
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil {
		t.Fatalf("pre-cascade purger failure destroyed the row (delete would be unretryable): %v", err)
	}
}

// TestDelete_RetryAfterPreCascadePurgerFailureCompletes is the headline w1/m61
// guarantee: a transient purger failure leaves the workspace row intact, and
// re-issuing the identical Delete converges — every phase runs and the row is
// finally gone, nothing orphaned.
func TestDelete_RetryAfterPreCascadePurgerFailureCompletes(t *testing.T) {
	st := newFakeStore()
	flaky := &flakyPurger{failN: 1} // fails once (e.g. an OpenBao blip), then recovers
	good := &fakePurger{}
	post := &fakePurger{}
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil, flaky, good)
	svc.PostCascadePurgers = []WorkspacePurger{post}
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	// First attempt: the flaky purger fails, so Delete errors and the row survives.
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err == nil {
		t.Fatal("first attempt: want the transient purger error")
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil {
		t.Fatalf("first attempt destroyed the row, delete is unretryable: %v", err)
	}
	// The row was never dropped, so the post-cascade purger must not have run.
	if len(post.purged) != 0 {
		t.Fatalf("post-cascade purger ran despite a pre-cascade failure: %v", post.purged)
	}

	// Retry: the flaky purger now succeeds, the row is dropped, and every phase runs.
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("retry did not remove the row: %v", err)
	}
	if flaky.succeeded != 1 {
		t.Errorf("flaky purger succeeded %d times, want 1", flaky.succeeded)
	}
	if len(good.purged) != 1 {
		t.Errorf("the sweep did not continue past the recovered purger: good ran %d times, want 1", len(good.purged))
	}
	if len(post.purged) != 1 {
		t.Errorf("post-cascade purger ran %d times, want 1", len(post.purged))
	}
}

// TestDelete_PurgerPhaseOrdering pins the pre/post-cascade contract (w1/m61/t001):
// a pre-cascade purger observes the tenant row STILL PRESENT (so the sandbox/Stripe
// purgers can read the ids the cascade drops, and the delete stays retryable), and
// a post-cascade purger observes it GONE (so the App-CR purger can't be resurrected
// by the projector from a still-live row). Moving a purger to the wrong phase fails
// this.
func TestDelete_PurgerPhaseOrdering(t *testing.T) {
	st := newFakeStore()
	pre := &existenceProbePurger{st: st}
	post := &existenceProbePurger{st: st}
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil, pre)
	svc.PostCascadePurgers = []WorkspacePurger{post}
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if pre.rowAlive == nil || !*pre.rowAlive {
		t.Errorf("pre-cascade purger ran with the row already gone (want present): %v", pre.rowAlive)
	}
	if post.rowAlive == nil || *post.rowAlive {
		t.Errorf("post-cascade purger ran with the row still present (want gone): %v", post.rowAlive)
	}
}

// fakeInvalidatingResolver wraps fakeResolver and records every subject
// InvalidateTenant is called with — lets a test assert Delete evicts the
// right subjects' cached resolutions without a real tenancy.Service.
type fakeInvalidatingResolver struct {
	fakeResolver
	invalidated            []string
	invalidatedMemberships []string
}

func (r *fakeInvalidatingResolver) InvalidateTenant(subject string) {
	r.invalidated = append(r.invalidated, subject)
}

func (r *fakeInvalidatingResolver) InvalidateMembership(subject, tenantID string) {
	r.invalidatedMemberships = append(r.invalidatedMemberships, subject+":"+tenantID)
}

// TestDelete_InvalidatesEveryMemberTenantResolution guards the m13 live-verify
// finding: core.Base.Authorize caches a caller's resolved "current workspace"
// for core.PositiveTTL, and Delete used to leave that cache pointing at the
// just-deleted tenant — so List (and every other verb) 403'd against a
// workspace that no longer existed for up to 30s, even for a caller who still
// owned another workspace. Delete must invalidate every revoked member's
// cached resolution (via the optional TenantResolutionInvalidator seam on
// Base.Workspace), not just the deleting caller's.
func TestDelete_InvalidatesEveryMemberTenantResolution(t *testing.T) {
	st := newFakeStore()
	rev := &fakeRevoker{}
	inv := &fakeInvalidatingResolver{fakeResolver: fakeResolver{store: st}}
	svc := &Service{
		Base:    &core.Base{Authz: &fakeChecker{allow: true}, Workspace: inv},
		Store:   st,
		Granter: &fakeGranter{},
		Revoker: rev,
	}
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	// A second member beyond the creator — proves invalidation covers every
	// revoked member, not just the caller doing the delete.
	st.members[w.ID] = append(st.members[w.ID], store.TenantMember{TenantID: w.ID, Subject: "user-b", Role: "admin"})

	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got := inv.invalidated; len(got) != 2 || got[0] != "user-a" || got[1] != "user-b" {
		t.Fatalf("invalidated = %v, want [user-a user-b]", got)
	}
	// Delete ends every member's membership in the deleted workspace, so it
	// evicts the positive membership cache too — otherwise IsMember keeps
	// answering true for the deleted tenant for the rest of the TTL and a
	// request naming it still resolves into a workspace that no longer
	// exists (the cache invalidateResolution clears on every other exit).
	wantMemberships := []string{"user-a:" + w.ID, "user-b:" + w.ID}
	if got := inv.invalidatedMemberships; len(got) != 2 || got[0] != wantMemberships[0] || got[1] != wantMemberships[1] {
		t.Fatalf("invalidatedMemberships = %v, want %v", got, wantMemberships)
	}
}

// TestDelete_ToleratesResolverWithoutInvalidation guards the optionality of
// the TenantResolutionInvalidator seam: a Base.Workspace resolver that doesn't
// implement it (e.g. a store-off mode, or any future resolver that predates
// this seam) must not break Delete — the type assertion just no-ops.
func TestDelete_ToleratesResolverWithoutInvalidation(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err := svc.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("delete with a non-invalidating resolver: %v", err)
	}
}

// tupleChecker is a small OpenFGA: a role's tuple on a workspace grants that
// role's relations there (roleRelations), and RevokeWorkspaceMember takes a
// tuple away, so a test can watch Delete's own revoke leave its retry nothing
// in OpenFGA to pass (w9/121).
type tupleChecker struct{ tuples map[string]bool }

func (c *tupleChecker) grant(subject, role, workspaceID string) {
	c.tuples["user:"+subject+"|"+role+"|"+core.WorkspaceObject(workspaceID)] = true
}

func (c *tupleChecker) Check(_ context.Context, user, relation, object string) (bool, error) {
	for role, relations := range roleRelations {
		if c.tuples[user+"|"+role+"|"+object] && slices.Contains(relations, relation) {
			return true, nil
		}
	}
	return false, nil
}

func (c *tupleChecker) GrantWorkspaceAdmin(_ context.Context, tenantID, subject string) error {
	c.tuples[subject+"|admin|"+core.WorkspaceObject(tenantID)] = true
	return nil
}

func (c *tupleChecker) RevokeWorkspaceMember(_ context.Context, tenantID, subject, relation string) error {
	delete(c.tuples, subject+"|"+relation+"|"+core.WorkspaceObject(tenantID))
	return nil
}

func (c *tupleChecker) on(workspaceID string) []string {
	var out []string
	for tuple := range c.tuples {
		if strings.HasSuffix(tuple, "|"+core.WorkspaceObject(workspaceID)) {
			out = append(out, tuple)
		}
	}
	return out
}

// TestDelete_AdminRetriesAfterTheRevokeTookEveryTuple is w9/121: the first
// attempt revokes every member and then fails in a purger, which leaves no one
// holding can_manage. The admin's identical retry completes, decided by the
// store; nobody else gets in that way.
func TestDelete_AdminRetriesAfterTheRevokeTookEveryTuple(t *testing.T) {
	ctx := context.Background()
	st := newFakeStore()
	fga := &tupleChecker{tuples: map[string]bool{}}
	flaky := &flakyPurger{failN: 1}
	svc := &Service{Base: &core.Base{Authz: fga}, Store: st, Revoker: fga, PreCascadePurgers: []WorkspacePurger{flaky}}
	doomed, _ := st.CreateWorkspace(ctx, "acme", "pro", "alice")
	st.members[doomed.ID] = append(st.members[doomed.ID], store.TenantMember{TenantID: doomed.ID, Subject: "dev", Role: "developer"})
	other, _ := st.CreateWorkspace(ctx, "other", "pro", "mallory")
	fga.grant("alice", "admin", doomed.ID)
	fga.grant("dev", "developer", doomed.ID)
	fga.grant("mallory", "admin", other.ID)
	// carol is recorded as admin of a workspace no delete has reached, and
	// holds no tuple there (a grant that never landed).
	untouched, _ := st.CreateWorkspace(ctx, "untouched", "pro", "carol")

	confirm := DeleteConfirmation("acme")
	if err := svc.Delete(ctxAs("alice"), doomed.ID, confirm); err == nil {
		t.Fatal("first attempt: want the purger's error")
	}
	if left := fga.on(doomed.ID); len(left) != 0 {
		t.Fatalf("the failed delete left tuples %v", left)
	}

	for _, who := range []struct {
		name string
		ctx  context.Context
	}{
		{"a developer of the workspace", ctxAs("dev")},
		{"an admin of another workspace", ctxAs("mallory")},
		{"a stranger", ctxAs("stranger")},
		{"an API key whose id is the admin's", ctxAsMachine("alice")},
	} {
		if err := svc.Delete(who.ctx, doomed.ID, confirm); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("%s retries: %v, want forbidden", who.name, err)
		}
	}
	if err := svc.Delete(ctxAs("carol"), untouched.ID, DeleteConfirmation("untouched")); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("an admin with no tuple where no delete started: %v, want forbidden", err)
	}
	if _, err := st.GetTenant(ctx, untouched.ID); err != nil {
		t.Fatalf("the untouched workspace: %v", err)
	}
	if err := svc.Delete(ctxAs("alice"), doomed.ID, DeleteConfirmation("other")); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("the admin's retry with another phrase: %v, want bad request", err)
	}
	if flaky.calls != 1 {
		t.Fatalf("a refused retry ran the teardown: %d purger calls", flaky.calls)
	}

	if err := svc.Delete(ctxAs("alice"), doomed.ID, confirm); err != nil {
		t.Fatalf("the admin's retry: %v", err)
	}
	if _, err := st.GetTenant(ctx, doomed.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the retry left the workspace: %v", err)
	}
	if _, err := st.GetTenant(ctx, other.ID); err != nil {
		t.Fatalf("the other workspace: %v", err)
	}
}

// settleOnce answers its first settle with err and accepts the next, as a card
// that was declined and then replaced does.
type settleOnce struct {
	err   error
	calls int
}

func (s *settleOnce) SettleWorkspace(context.Context, string) error {
	s.calls++
	if s.calls == 1 {
		return s.err
	}
	return nil
}

// busyOnce is a store whose workspace is locked as the first delete starts.
type busyOnce struct {
	WorkspaceStore
	err   error
	calls int
}

func (b *busyOnce) StartTenantDelete(ctx context.Context, id string) error {
	b.calls++
	if b.calls == 1 && b.err != nil {
		return b.err
	}
	return b.WorkspaceStore.StartTenantDelete(ctx, id)
}

// A delete refused at its settle, or by a workspace that stays locked, has not
// started (w9/121): the workspace and its members are exactly as they were, so
// nobody is admitted on the store's word, and the same delete sent again
// completes.
func TestDelete_RefusedBeforeItStartsCanBeRepeated(t *testing.T) {
	for name, tc := range map[string]struct{ settle, start, want error }{
		"the settle": {settle: core.NewConflictError(core.CodeBillingBalanceDue, "balance due", nil), want: core.ErrConflict},
		"the lock":   {start: core.NewUnavailableError(store.WorkspaceBusyCode, "busy", nil), want: core.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			rev, purge := &fakeRevoker{}, &fakePurger{}
			svc := allowSvc(st, &fakeGranter{}, rev, nil, purge)
			svc.Settler = &settleOnce{err: tc.settle}
			svc.Store = &busyOnce{WorkspaceStore: st, err: tc.start}
			w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
			if err := svc.Delete(ctxAs("user-a"), w.ID, DeleteConfirmation("acme")); !errors.Is(err, tc.want) {
				t.Fatalf("the refused delete = %v, want %v", err, tc.want)
			}
			if st.deleting[w.ID] || len(rev.revoked) != 0 || len(purge.purged) != 0 {
				t.Fatalf("a refused delete marked its start (%v), revoked %v or purged %v", st.deleting[w.ID], rev.revoked, purge.purged)
			}
			if err := svc.Delete(ctxAs("user-a"), w.ID, DeleteConfirmation("acme")); err != nil {
				t.Fatalf("the same delete again: %v", err)
			}
			if _, err := st.GetTenant(context.Background(), w.ID); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("the workspace after the second delete: %v, want not found", err)
			}
		})
	}
}

// --- List ------------------------------------------------------------------

func TestList_OnlyCallersWorkspaces(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	if _, err := svc.Create(ctxAs("user-a"), "a1", "hobby"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctxAs("user-b"), "b1", "hobby"); err != nil {
		t.Fatal(err)
	}
	ws, err := svc.List(ctxAs("user-a"))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(ws) != 1 || ws[0].Name != "a1" {
		t.Fatalf("list = %+v, want only user-a's", ws)
	}
}

// --- ChangePlan --------------------------------------------------------------

func TestChangePlan_UpgradeSucceeds(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	got, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if got.Plan != "pro" {
		t.Fatalf("plan = %q, want pro", got.Plan)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != "pro" {
		t.Fatalf("row not persisted: %+v", row)
	}
}

func TestChangePlan_PaidUpgradeRequiresBillingBeforeWrite(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	svc.Payment = rejectingPaymentGate{}

	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro"); !errors.Is(err, core.ErrPaymentRequired) {
		t.Fatalf("upgrade: want payment required, got %v", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != "hobby" {
		t.Fatalf("rejected upgrade changed plan to %q", row.Plan)
	}
}

func TestChangePlan_PaidUpgradeRefusesDunningBeforeWrite(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", store.PlanHobby)
	svc.Billing = rejectingBillingGate{}

	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, store.PlanPro); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("dunning upgrade: want billing enforcement, got %v", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != store.PlanHobby {
		t.Fatalf("dunning upgrade changed plan to %q", row.Plan)
	}
}

func TestChangePlan_EnterpriseRequiresOperatorEntitlementBeforeWrite(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", store.PlanHobby)

	_, err := svc.ChangePlan(ctxAs("user-a"), w.ID, store.PlanEnterprise)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ENTERPRISE_ENTITLEMENT_REQUIRED" {
		t.Fatalf("enterprise upgrade error = %v, want explicit entitlement refusal", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != store.PlanHobby {
		t.Fatalf("rejected enterprise upgrade changed plan to %q", row.Plan)
	}
}

func TestChangePlan_DowngradeRemainsAvailableDuringDunning(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro")
	svc.Billing = rejectingBillingGate{}

	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "hobby"); err != nil {
		t.Fatalf("dunning downgrade: %v", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != "hobby" {
		t.Fatalf("downgrade plan = %q, want hobby", row.Plan)
	}
}

func TestChangePlan_PaidToLowerPaidDowngradeSkipsBillingAndPaymentGates(t *testing.T) {
	for _, tc := range []struct {
		name string
		from string
		to   string
	}{
		{"standalone scale to pro", store.PlanScale, store.PlanPro},
		{"standalone enterprise to scale", store.PlanEnterprise, store.PlanScale},
		{"standalone enterprise to pro", store.PlanEnterprise, store.PlanPro},
	} {
		for _, gate := range []string{"dunning", "payment"} {
			t.Run(tc.name+"/"+gate, func(t *testing.T) {
				st := newFakeStore()
				svc := allowSvc(st, &fakeGranter{}, nil, nil)
				createPlan := tc.from
				if createPlan == store.PlanEnterprise {
					createPlan = store.PlanScale
				}
				w, err := svc.Create(ctxAs("user-a"), "acme", createPlan)
				if err != nil {
					t.Fatal(err)
				}
				if tc.from == store.PlanEnterprise {
					ten := st.tenants[w.ID]
					ten.Plan = store.PlanEnterprise
					st.tenants[w.ID] = ten
				}
				if gate == "dunning" {
					svc.Billing = rejectingBillingGate{}
				} else {
					svc.Payment = rejectingPaymentGate{}
				}
				got, err := svc.ChangePlan(ctxAs("user-a"), w.ID, tc.to)
				if err != nil {
					t.Fatalf("downgrade %s -> %s under %s: %v", tc.from, tc.to, gate, err)
				}
				if got.Plan != tc.to {
					t.Fatalf("plan = %q, want %q", got.Plan, tc.to)
				}
				if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != tc.to {
					t.Fatalf("stored plan = %q, want %q", row.Plan, tc.to)
				}
			})
		}
	}

	// Upward paid transitions must still enforce both billing and payment gates before any write.
	for _, tc := range []struct {
		name string
		from string
		to   string
	}{
		{"pro to scale", store.PlanPro, store.PlanScale},
		{"scale to enterprise", store.PlanScale, store.PlanEnterprise},
	} {
		for _, gate := range []struct {
			name string
			want error
		}{
			{"dunning", core.ErrBillingEnforced},
			{"payment", core.ErrPaymentRequired},
		} {
			t.Run("upward "+tc.name+"/"+gate.name, func(t *testing.T) {
				st := newFakeStore()
				svc := allowSvc(st, &fakeGranter{}, nil, nil)
				svc.EnterpriseEntitlement = &subjectEntitlement{allowedSubjects: map[string]bool{"user-a": true}}
				w, err := svc.Create(ctxAs("user-a"), "acme", tc.from)
				if err != nil {
					t.Fatal(err)
				}
				if gate.name == "dunning" {
					svc.Billing = rejectingBillingGate{}
				} else {
					svc.Payment = rejectingPaymentGate{}
				}
				if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, tc.to); !errors.Is(err, gate.want) {
					t.Fatalf("upgrade %s -> %s under %s: got %v, want %v", tc.from, tc.to, gate.name, err, gate.want)
				}
				if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != tc.from {
					t.Fatalf("rejected upgrade wrote plan %q, want %q", row.Plan, tc.from)
				}
			})
		}
	}
}

func TestChangePlan_NoopOnSamePlan(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro")
	got, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro")
	if err != nil || got.Plan != "pro" {
		t.Fatalf("no-op: %+v %v", got, err)
	}
}

func TestChangePlan_DowngradeRefusedOverMemberCap(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro")
	st.members[w.ID] = append(st.members[w.ID], store.TenantMember{TenantID: w.ID, Subject: "user-b", Role: "developer"})
	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "hobby"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("2 members -> hobby: want ErrBadRequest, got %v", err)
	}
}

func TestChangePlan_DowngradeRefusedOverServiceCap(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro")
	if st.apps == nil {
		st.apps = map[string]int{}
	}
	st.apps[w.ID] = 26
	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "hobby"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("26 services -> hobby: want ErrBadRequest, got %v", err)
	}
}

func TestChangePlan_DowngradeRefusedOverPerUserWorkspaceCap(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	ctx := ctxAs("user-a")
	for i := 0; i < 5; i++ {
		if _, err := svc.Create(ctx, fmt.Sprintf("h%d", i), "hobby"); err != nil {
			t.Fatalf("hobby #%d: %v", i, err)
		}
	}
	w, _ := svc.Create(ctx, "sixth", "pro")
	if _, err := svc.ChangePlan(ctx, w.ID, "hobby"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("6th hobby via downgrade: want ErrBadRequest, got %v", err)
	}
}

func TestChangePlan_DowngradeRefusedOverOutOfPlanRole(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "scale")
	st.members[w.ID][0] = store.TenantMember{TenantID: w.ID, Subject: "user-a", Role: "viewer"}
	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("viewer on scale->pro: want ErrBadRequest, got %v", err)
	}
}

// --- ChangePlan vs. pending invites (w6/m15/t003) ---------------------------
//
// A pending invite is a member-in-waiting: store.AcceptInvite enforces
// the workspace's plan at accept time, so a downgrade that counted only
// tenant_members rows used to succeed and leave the invite silently
// un-redeemable. The seat + role guards must see the invites, and the refusal
// must name them so the admin knows what to revoke.

func TestChangePlan_DowngradeRefusedOverMemberCapCountingPendingInvites(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro") // 1 member (the creator), under hobby's cap of 1
	st.invite(w.ID, "carol@example.com", "developer")  // ...but a seat is already promised

	_, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "hobby")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("1 member + 1 pending invite -> hobby: want ErrBadRequest, got %v", err)
	}
	// The whole point of the guard is telling the admin WHICH invite to revoke.
	if !strings.Contains(err.Error(), "carol@example.com") {
		t.Fatalf("refusal must name the pending invite, got %q", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != "pro" {
		t.Fatalf("refused downgrade must not have been written: plan = %q", row.Plan)
	}
}

func TestChangePlan_DowngradeRefusedOnInvitedRoleOutsidePlan(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "scale")
	// Pro is unlimited-member, so the seat guard passes — only the ROLE is the
	// problem: viewer exists on scale, not on pro.
	st.invite(w.ID, "vic@example.com", "viewer")

	_, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("pending viewer invite on scale->pro: want ErrBadRequest, got %v", err)
	}
	if !strings.Contains(err.Error(), "vic@example.com") {
		t.Fatalf("refusal must name the pending invite, got %q", err)
	}
}

func TestChangePlan_DowngradeAllowedWhenInvitesFitTheTargetPlan(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "scale")
	st.invite(w.ID, "dev@example.com", "developer") // developer survives on pro, and pro has no member cap

	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, "pro"); err != nil {
		t.Fatalf("an invite the target plan still allows must not block the downgrade: %v", err)
	}
	if row, _ := st.GetTenant(context.Background(), w.ID); row.Plan != "pro" {
		t.Fatalf("plan = %q, want pro", row.Plan)
	}
}

func TestChangePlan_AdminOnly(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	if _, err := denied.ChangePlan(ctxAs("user-b"), w.ID, "pro"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin: want forbidden, got %v", err)
	}
}

// --- ResourceLimits (w7/m9) ------------------------------------------------

func TestResourceLimits_ReturnsPlanLimitsAndZeroCounts(t *testing.T) {
	// Without a k8s client, Used counts are zero but Limit reflects the
	// workspace's plan (store.QuotaCapsForPlan) — the same numbers the
	// per-namespace ResourceQuota enforces at the API server (ADR043 D3,
	// w3/m34), replacing the retired MaxServices/MaxPostgres/MaxKeyValues
	// app-code fields this test used to set directly.
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)

	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	limits, err := svc.ResourceLimits(ctxAs("user-a"), w.ID)
	if err != nil {
		t.Fatalf("ResourceLimits: %v", err)
	}
	if limits.Services.Limit != 25 || limits.Services.Used != 0 {
		t.Errorf("services = %+v, want {Used:0, Limit:25}", limits.Services)
	}
	if limits.Postgres.Limit != 25 || limits.Postgres.Used != 0 || limits.Postgres.FreeLimit != 1 {
		t.Errorf("postgres = %+v, want {Used:0, Limit:25, FreeLimit:1}", limits.Postgres)
	}
	if limits.KeyValues.Limit != 25 || limits.KeyValues.Used != 0 || limits.KeyValues.FreeLimit != 1 {
		t.Errorf("keyValues = %+v, want {Used:0, Limit:25, FreeLimit:1}", limits.KeyValues)
	}
}

func TestResourceLimits_PaidPlanGetsTheGenerousCeiling(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)

	w, _ := svc.Create(ctxAs("user-a"), "acme", "pro")
	limits, err := svc.ResourceLimits(ctxAs("user-a"), w.ID)
	if err != nil {
		t.Fatalf("ResourceLimits: %v", err)
	}
	if limits.Services.Limit != 100 || limits.Postgres.Limit != 25 || limits.KeyValues.Limit != 25 {
		t.Errorf("want the paid ceiling (100/25/25), got %+v", limits)
	}
}

// --- plan rules (store) ----------------------------------------------------

func TestPlanLimitsAndGuards(t *testing.T) {
	if l := store.LimitsFor(store.PlanHobby); l.MaxServices != 25 || l.MaxMembers != 1 || l.MaxWorkspacesPerUser != 5 {
		t.Fatalf("hobby limits = %+v", l)
	}
	if l := store.LimitsFor(store.PlanPro); l.MaxServices != 0 || l.MaxMembers != 0 {
		t.Fatalf("pro should be unlimited, got %+v", l)
	}
	if store.CanAddMember(store.PlanHobby, 1) {
		t.Fatal("hobby should refuse a 2nd member")
	}
	if !store.CanAddMember(store.PlanPro, 100) {
		t.Fatal("pro should allow more members")
	}
	if _, err := store.NormalizePlan("nonsense"); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("bad plan: want invalid, got %v", err)
	}
	if p, _ := store.NormalizePlan(""); p != store.PlanHobby {
		t.Fatalf("empty plan default = %q", p)
	}
	// RolesFor was folded into PlanLimits.AllowedRoles (w6/m12 /simplify pass) —
	// cover the per-plan role ladder directly, not just through ChangePlan/Invite.
	if store.RoleAllowedOnPlan(store.PlanPro, "viewer") {
		t.Fatal("pro should not allow viewer")
	}
	if !store.RoleAllowedOnPlan(store.PlanPro, "developer") {
		t.Fatal("pro should allow developer")
	}
	if !store.RoleAllowedOnPlan(store.PlanScale, "viewer") {
		t.Fatal("scale should allow viewer")
	}
	if !store.RoleAllowedOnPlan(store.PlanHobby, "admin") {
		t.Fatal("hobby should allow admin (the sole member)")
	}
	// Render's Hobby role menu offers Developer too, and nothing more (w10/073).
	if !store.RoleAllowedOnPlan(store.PlanHobby, "developer") || store.RoleAllowedOnPlan(store.PlanHobby, "viewer") {
		t.Fatal("hobby should allow developer and refuse viewer")
	}
}

// staleAllowChecker models the codex-security round-6 #16 window: the cached
// path (Check) still answers a warm positive while the source of truth
// (CheckFresh) already says the membership is gone.
type staleAllowChecker struct{}

func (staleAllowChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (staleAllowChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// TestDelete_UsesFreshAuthorization pins round-6 #16: workspace deletion is
// destructive and irreversible, so it must consult the authorization source of
// truth — a just-revoked admin riding a ≤PositiveTTL cached positive is
// refused, exactly like the membership issuance verbs.
func TestDelete_UsesFreshAuthorization(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")

	stale := &Service{Base: &core.Base{Authz: staleAllowChecker{}}, Store: st}
	if err := stale.Delete(ctxAs("user-a"), w.ID, "sudo delete workspace acme"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("cached-positive delete after revocation: want forbidden, got %v", err)
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil {
		t.Fatalf("stale-authorized delete removed the row: %v", err)
	}
}

// A plan change asks for can_manage, a write relation, which the gate decides
// uncached: a demoted admin's stale positive changes no plan (w34-routine/264).
func TestChangePlan_UsesFreshAuthorization(t *testing.T) {
	st := newFakeStore()
	svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
	w, _ := svc.Create(ctxAs("user-a"), "acme", store.PlanPro)

	svc.Base.Authz = staleAllowChecker{}
	if _, err := svc.ChangePlan(ctxAs("user-a"), w.ID, store.PlanHobby); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ChangePlan on a stale positive: want forbidden, got %v", err)
	}
	if got, err := st.GetTenant(context.Background(), w.ID); err != nil || got.Plan != store.PlanPro {
		t.Fatalf("a refused plan change left %+v (%v), want the pro plan", got, err)
	}
}
