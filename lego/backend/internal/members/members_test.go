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

package members

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// --- fakes -------------------------------------------------------------------

// fakeStore is an in-memory MembersStore mirroring PGStore's error taxonomy.
type fakeStore struct {
	tenant   store.Tenant
	members  map[string]store.TenantMember // subject -> row
	invites  map[string]store.Invite       // id -> row
	nextInv  int
	ownerIDs map[string]string // subject -> own- id, mint-on-first-sight
	ownIDErr error             // when set, OwnerIDsForSubjects fails every call
	// ownerSubject mirrors tenants.owner_identity_id — "" is the unbound
	// workspace (CreateWorkspace), a subject is the onboarding owner (w5/m101).
	ownerSubject string
}

// queuedFakeStore mirrors the production transaction by writing the accepted
// membership and exact-role reconciliation intent as one observable operation.
type queuedFakeStore struct {
	*fakeStore
	queued map[string]store.RoleReconciliation
	// afterClaim, when set, runs once, between a claim and the repair of what it
	// returned.
	afterClaim func()
	// beforeLock, when set, runs once, as a caller is about to take the
	// workspace's lock.
	beforeLock func()
}

func newQueuedFakeStore(plan string) *queuedFakeStore {
	return &queuedFakeStore{fakeStore: newFakeStore(plan), queued: map[string]store.RoleReconciliation{}}
}

func roleQueueKey(tenantID, subject string) string { return tenantID + ":" + subject }

func (f *queuedFakeStore) AcceptInvite(ctx context.Context, ref store.InviteRef, subject, email string) (store.Invite, error) {
	inv, err := f.fakeStore.AcceptInvite(ctx, ref, subject, email)
	if err == nil {
		f.queued[roleQueueKey(inv.TenantID, subject)] = store.RoleReconciliation{TenantID: inv.TenantID, Subject: subject, Role: inv.Role}
	}
	return inv, err
}

func (f *queuedFakeStore) UpdateMemberRole(ctx context.Context, tenantID, subject, role string) error {
	if err := f.fakeStore.UpdateMemberRole(ctx, tenantID, subject, role); err != nil {
		return err
	}
	f.queued[roleQueueKey(tenantID, subject)] = store.RoleReconciliation{TenantID: tenantID, Subject: subject, Role: role}
	return nil
}

func (f *queuedFakeStore) ClaimRoleReconciliations(context.Context, int) ([]store.RoleReconciliation, error) {
	out := make([]store.RoleReconciliation, 0, len(f.queued))
	for _, row := range f.queued {
		out = append(out, row)
	}
	if hook := f.afterClaim; hook != nil {
		f.afterClaim = nil
		hook()
	}
	return out, nil
}

// RemoveMember takes the queued role along, as the row's cascade does.
func (f *queuedFakeStore) RemoveMember(ctx context.Context, tenantID, subject string) error {
	if err := f.fakeStore.RemoveMember(ctx, tenantID, subject); err != nil {
		return err
	}
	delete(f.queued, roleQueueKey(tenantID, subject))
	return nil
}

func (f *queuedFakeStore) MembershipRole(_ context.Context, tenantID, subject string) (string, bool, error) {
	_, queued := f.queued[roleQueueKey(tenantID, subject)]
	return f.members[subject].Role, queued, nil
}

// WithMembershipLock only runs fn: these tests run one call at a time.
// role_repair_pg_test.go has the lock.
func (f *queuedFakeStore) WithMembershipLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	if hook := f.beforeLock; hook != nil {
		f.beforeLock = nil
		hook()
	}
	return fn(ctx)
}

func (f *queuedFakeStore) CompleteRoleReconciliation(_ context.Context, tenantID, subject, role string) error {
	key := roleQueueKey(tenantID, subject)
	if row, ok := f.queued[key]; ok && row.Role == role {
		delete(f.queued, key)
	}
	return nil
}

func (f *queuedFakeStore) FailRoleReconciliation(_ context.Context, tenantID, subject, role, _ string) error {
	key := roleQueueKey(tenantID, subject)
	row := f.queued[key]
	if row.Role == role {
		row.Attempts++
		f.queued[key] = row
	}
	return nil
}

func (f *queuedFakeStore) HasPendingRoleReconciliation(_ context.Context, tenantID, subject string) (bool, error) {
	_, ok := f.queued[roleQueueKey(tenantID, subject)]
	return ok, nil
}

func newFakeStore(plan string) *fakeStore {
	return &fakeStore{
		tenant:  store.Tenant{ID: "tea-1", Name: "acme", Plan: plan},
		members: map[string]store.TenantMember{},
		invites: map[string]store.Invite{},
	}
}

// OwnerIDsForSubjects mints a stable, well-formed own- id per subject (matches
// the PGStore's get-or-create semantics for tests).
func (f *fakeStore) OwnerIDsForSubjects(_ context.Context, subjects []string) (map[string]string, error) {
	if f.ownIDErr != nil {
		return nil, f.ownIDErr
	}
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

// SubjectForOwnerID is the reverse of OwnerIDsForSubjects, as *store.PGStore's.
func (f *fakeStore) SubjectForOwnerID(_ context.Context, ownID string) (string, error) {
	for subject, id := range f.ownerIDs {
		if id == ownID {
			return subject, nil
		}
	}
	return "", fmt.Errorf("owner: %w", store.ErrNotFound)
}

// fakeIdentities is the one IdentityLookup fake — subject -> attrs (email +
// MFA state), miss on absence.
type fakeIdentities map[string]IdentityAttrs

func (f fakeIdentities) LookupEmails(ctx context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for subject, attrs := range f.LookupIdentities(ctx, subjects) {
		out[subject] = attrs.Email
	}
	return out, nil
}

func (f fakeIdentities) LookupIdentities(_ context.Context, subjects []string) map[string]IdentityAttrs {
	out := map[string]IdentityAttrs{}
	for _, subject := range subjects {
		if attrs, ok := f[subject]; ok {
			out[subject] = attrs
		}
	}
	return out
}

func (f *fakeStore) seedMember(subject, role string) {
	f.members[subject] = store.TenantMember{TenantID: "tea-1", Subject: subject, Role: role, CreatedAt: time.Unix(1, 0)}
}

func (f *fakeStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	if id != f.tenant.ID {
		return store.Tenant{}, fmt.Errorf("workspace: %w", store.ErrNotFound)
	}
	return f.tenant, nil
}

func (f *fakeStore) ListTenantMembers(_ context.Context, _ string) ([]store.TenantMember, error) {
	out := make([]store.TenantMember, 0, len(f.members))
	for _, m := range f.members {
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeStore) GetTenantMember(_ context.Context, _, subject string) (store.TenantMember, error) {
	m, ok := f.members[subject]
	if !ok {
		return store.TenantMember{}, fmt.Errorf("member: %w", store.ErrNotFound)
	}
	return m, nil
}

func (f *fakeStore) CountTenantMembers(_ context.Context, _ string) (int, error) {
	return len(f.members), nil
}

func (f *fakeStore) CountInvites(_ context.Context, _ string) (int, error) {
	return len(f.invites), nil
}

// ownerSubject is the workspace's onboarding owner binding ("" = unset, the
// CreateWorkspace shape).
func (f *fakeStore) TenantOwnerSubject(_ context.Context, _ string) (string, error) {
	return f.ownerSubject, nil
}

// OtherAdminRemains asks for a person, as PGStore's `kind = 'user'` does: an API
// key's admin binding is no admin who could administer the workspace.
func (f *fakeStore) OtherAdminRemains(_ context.Context, _, subject string) (bool, error) {
	for s, m := range f.members {
		if s != subject && m.Role == "admin" && m.Kind != store.MemberKindMachine {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) UpdateMemberRole(_ context.Context, _, subject, role string) error {
	m, ok := f.members[subject]
	if !ok {
		return fmt.Errorf("member: %w", store.ErrNotFound)
	}
	m.Role = role
	f.members[subject] = m
	if role != "admin" {
		f.detachOwner(subject)
	}
	return nil
}

func (f *fakeStore) RemoveMember(_ context.Context, _, subject string) error {
	if _, ok := f.members[subject]; !ok {
		return fmt.Errorf("member: %w", store.ErrNotFound)
	}
	delete(f.members, subject)
	f.detachOwner(subject)
	return nil
}

// detachOwner mirrors PGStore's detachOwnerTx (w5/m372): the binding ends with
// the creator's admin membership.
func (f *fakeStore) detachOwner(subject string) {
	if f.ownerSubject == subject {
		f.ownerSubject = ""
	}
}

func (f *fakeStore) CreateInvite(_ context.Context, tenantID, email, role, token, invitedBy string, expiresAt time.Time) (store.Invite, error) {
	for _, inv := range f.invites {
		if inv.Email == email {
			return store.Invite{}, fmt.Errorf("invite: %w", store.ErrConflict)
		}
	}
	f.nextInv++
	inv := store.Invite{
		ID: fmt.Sprintf("inv-%d", f.nextInv), TenantID: tenantID, Email: email, Role: role,
		Token: token, InvitedBy: invitedBy, CreatedAt: time.Unix(1, 0), ExpiresAt: expiresAt,
	}
	f.invites[inv.ID] = inv
	return inv, nil
}

func (f *fakeStore) ListUnacceptedInvites(_ context.Context, _ string) ([]store.Invite, error) {
	out := make([]store.Invite, 0, len(f.invites))
	for _, inv := range f.invites {
		out = append(out, inv)
	}
	return out, nil
}

func (f *fakeStore) GetInviteByToken(_ context.Context, token string) (store.Invite, error) {
	for _, inv := range f.invites {
		if inv.Token == token {
			return inv, nil
		}
	}
	return store.Invite{}, store.ErrNotFound
}

func (f *fakeStore) GetInvite(_ context.Context, _, id string) (store.Invite, error) {
	inv, ok := f.invites[id]
	if !ok {
		return store.Invite{}, fmt.Errorf("invite: %w", store.ErrNotFound)
	}
	return inv, nil
}

func (f *fakeStore) DeleteInvite(_ context.Context, _, id string) error {
	if _, ok := f.invites[id]; !ok {
		return fmt.Errorf("invite: %w", store.ErrNotFound)
	}
	delete(f.invites, id)
	return nil
}

func (f *fakeStore) RefreshInvite(_ context.Context, _, id, token string, expiresAt time.Time) (store.Invite, error) {
	inv, ok := f.invites[id]
	if !ok || inv.AcceptedAt != nil {
		return store.Invite{}, fmt.Errorf("invite: %w", store.ErrNotFound)
	}
	inv.Token = token
	inv.ExpiresAt = expiresAt
	f.invites[id] = inv
	return inv, nil
}

// AcceptInvite mirrors PGStore.AcceptInvite: the invite named by token or id,
// refused unless email is its address (case-insensitive, w10/m1104), and by id
// as one that does not exist.
func (f *fakeStore) AcceptInvite(_ context.Context, ref store.InviteRef, subject, email string) (store.Invite, error) {
	for id, inv := range f.invites {
		if (ref.Token != "" && inv.Token != ref.Token) || (ref.Token == "" && id != ref.ID) {
			continue
		}
		switch {
		case ref.Token == "" && !strings.EqualFold(inv.Email, email):
			return store.Invite{}, fmt.Errorf("invite: %w", store.ErrNotFound)
		case inv.AcceptedAt != nil:
			return store.Invite{}, store.ErrInviteAlreadyAccepted
		case time.Now().After(inv.ExpiresAt):
			return store.Invite{}, store.ErrInviteExpired
		case !strings.EqualFold(inv.Email, email):
			return store.Invite{}, store.ErrInviteEmailMismatch
		}
		if !store.RoleAllowedOnPlan(f.tenant.Plan, inv.Role) {
			return store.Invite{}, store.ErrInvitePlanLimit
		}
		if lim := store.LimitsFor(f.tenant.Plan).MaxMembers; lim > 0 {
			if _, already := f.members[subject]; !already && len(f.members) >= lim {
				return store.Invite{}, store.ErrInvitePlanLimit
			}
		}
		f.members[subject] = store.TenantMember{TenantID: inv.TenantID, Subject: subject, Role: inv.Role, CreatedAt: time.Unix(2, 0)}
		now := time.Now()
		inv.AcceptedAt = &now
		f.invites[id] = inv
		return inv, nil
	}
	return store.Invite{}, fmt.Errorf("invite: %w", store.ErrNotFound)
}

// PendingInvitesForEmail mirrors PGStore's: unaccepted, unexpired invites to
// email (case-insensitive), oldest first.
func (f *fakeStore) PendingInvitesForEmail(_ context.Context, email string) ([]store.Invite, error) {
	var out []store.Invite
	for _, inv := range f.invites {
		if inv.AcceptedAt == nil && time.Now().Before(inv.ExpiresAt) && strings.EqualFold(inv.Email, email) {
			out = append(out, inv)
		}
	}
	slices.SortFunc(out, func(a, b store.Invite) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out, nil
}

// fakeGranter records grants + revokes and answers Check over its tuple set.
type fakeGranter struct {
	granted   []string
	revoked   []string
	tuples    map[string]bool
	revokeErr error // when set, RevokeWorkspaceMember fails (still records the attempt)
	grantErr  error // when set, GrantWorkspaceRole fails (still records the attempt)
}

func newFakeGranter() *fakeGranter { return &fakeGranter{tuples: map[string]bool{}} }

func key(relation, tenantID, subject string) string { return relation + ":" + tenantID + ":" + subject }

func (g *fakeGranter) GrantWorkspaceRole(_ context.Context, tenantID, subject, relation string) error {
	g.granted = append(g.granted, key(relation, tenantID, subject))
	if g.grantErr != nil {
		return g.grantErr
	}
	g.tuples[key(relation, tenantID, subject)] = true
	return nil
}

func (g *fakeGranter) RevokeWorkspaceMember(_ context.Context, tenantID, subject, relation string) error {
	g.revoked = append(g.revoked, key(relation, tenantID, subject))
	if g.revokeErr != nil {
		return g.revokeErr
	}
	delete(g.tuples, key(relation, tenantID, subject))
	return nil
}

func (g *fakeGranter) Check(_ context.Context, subject, relation, object string) (bool, error) {
	tenantID := strings.TrimPrefix(object, "workspace:")
	return g.tuples[key(relation, tenantID, subject)], nil
}

// fakeMailer records the last message. body holds the plain-text part (the
// resend test asserts the fresh token appears in it).
type fakeMailer struct {
	to, subject, body, html string
	calls                   int
	err                     error
}

func (m *fakeMailer) Send(_ context.Context, to, subject, text, html string) error {
	m.calls++
	m.to, m.subject, m.body, m.html = to, subject, text, html
	return m.err
}

// TestInviteMessageTextByteParity pins the plain-text invite to the exact bytes
// the pre-w1/m54 inviteBody produced, so the move to email.Message changed
// nothing text-only clients see. It also checks the HTML alternative carries the
// redeemable link.
func TestInviteMessageTextByteParity(t *testing.T) {
	exp := time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC)
	inv := store.Invite{Email: "new@example.com", Role: "DEVELOPER", Token: "tok123", ExpiresAt: exp}
	tenant := store.Tenant{Name: "Acme"}

	linked := &Service{InviteBaseURL: "https://dash.example/"}
	wantLinked := "You've been invited to join the \"Acme\" workspace on bex as a developer.\n\n" +
		"Sign up or log in with new@example.com to accept:\n" +
		"https://dash.example/team-invite/tok123\n\n" +
		"This invitation expires on 2026-01-02 15:04 UTC.\n"
	if got := linked.inviteMessage(inv, tenant).Text(); got != wantLinked {
		t.Errorf("linked invite text drift:\n got %q\nwant %q", got, wantLinked)
	}

	linkless := &Service{}
	wantLinkless := "You've been invited to join the \"Acme\" workspace on bex as a developer.\n\n" +
		"Sign up or log in with new@example.com to accept the invitation.\n\n" +
		"This invitation expires on 2026-01-02 15:04 UTC.\n"
	if got := linkless.inviteMessage(inv, tenant).Text(); got != wantLinkless {
		t.Errorf("linkless invite text drift:\n got %q\nwant %q", got, wantLinkless)
	}

	if html := linked.inviteMessage(inv, tenant).HTML(); !strings.Contains(html, "https://dash.example/team-invite/tok123") {
		t.Error("HTML invite missing the redeemable link")
	}
}

// TestOrganizationInviteMessageCarriesItsToken pins the org invite mail's link
// (w7/083): its token rides the path, as a workspace invite's does, under
// its own prefix so the dashboard redeems it as an org invite.
func TestOrganizationInviteMessageCarriesItsToken(t *testing.T) {
	exp := time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC)
	inv := store.OrganizationInvite{Email: "new@example.com", Role: "member", Token: "tok123", ExpiresAt: exp}
	org := store.Organization{Name: "Acme"}

	linked := &Service{InviteBaseURL: "https://dash.example/"}
	wantLinked := "You've been invited to join the \"Acme\" organization on bex as member.\n\n" +
		"Sign up or log in with new@example.com to accept:\n" +
		"https://dash.example/org-invite/tok123\n\n" +
		"This invitation expires on 2026-01-02 15:04 UTC.\n"
	if got := linked.organizationInviteMessage(inv, org).Text(); got != wantLinked {
		t.Errorf("linked org invite text:\n got %q\nwant %q", got, wantLinked)
	}
	if html := linked.organizationInviteMessage(inv, org).HTML(); !strings.Contains(html, "https://dash.example/org-invite/tok123") {
		t.Error("HTML org invite missing the redeemable link")
	}
	wantLinkless := "You've been invited to join the \"Acme\" organization on bex as member.\n\n" +
		"Sign up or log in with new@example.com to accept the invitation.\n\n" +
		"This invitation expires on 2026-01-02 15:04 UTC.\n"
	if got := (&Service{}).organizationInviteMessage(inv, org).Text(); got != wantLinkless {
		t.Errorf("linkless org invite text:\n got %q\nwant %q", got, wantLinkless)
	}
}

// TestOrganizationInviteMakesAMember pins w10/072: an org invite needs no
// role and makes a Member, as Render's inviteUsersToOrg(emails, orgId) does.
// An explicit MEMBER, either case, still reads; OWNER (an Owner promotes
// someone once they join) and every other role are a bad request.
func TestOrganizationInviteMakesAMember(t *testing.T) {
	for _, role := range []string{"", "  ", "MEMBER", "member"} {
		if got, err := orgInviteRole(role); err != nil || got != core.OrgRoleMember {
			t.Errorf("orgInviteRole(%q) = %q, %v; want %q", role, got, err, core.OrgRoleMember)
		}
	}
	for _, role := range []string{"OWNER", "owner", "GUEST", "ADMIN"} {
		if got, err := orgInviteRole(role); !errors.Is(err, core.ErrBadRequest) || got != "" || !strings.Contains(err.Error(), "role must be MEMBER") {
			t.Errorf("orgInviteRole(%q) = %q, %v; want a bad request naming MEMBER", role, got, err)
		}
	}
}

// denyChecker refuses every check — the non-admin caller.
type denyChecker struct{}

func (denyChecker) Check(context.Context, string, string, string) (bool, error) { return false, nil }

// errChecker fails every Check — a transient OpenFGA blip.
type errChecker struct{}

func (errChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, errors.New("openfga unavailable")
}

// TestReconcileExactRoleRevokesOnCheckError pins round-5 finding 16: an OpenFGA
// Check error must NOT be treated as "role absent". The old code skipped the
// revoke on a check error, leaving a stale higher-role tuple the OR-based model
// keeps effective — with no retry driver on the invite path. Each other role
// must instead get an (idempotent) revoke attempt.
func TestReconcileExactRoleRevokesOnCheckError(t *testing.T) {
	g := newFakeGranter()
	s := svc(newFakeStore(store.PlanPro), g, &fakeMailer{}, errChecker{})
	if err := s.reconcileExactRole(ctxWith("user-a"), "tea-a", "user:sub", "developer"); err != nil {
		t.Fatalf("reconcileExactRole with a working granter should not error: %v", err)
	}
	if len(g.revoked) != len(Roles)-1 {
		t.Fatalf("Check error must trigger a revoke attempt per other role: got %d, want %d", len(g.revoked), len(Roles)-1)
	}
}

// roleChecker allows a caller to hold exactly one relation on the workspace.
type roleChecker struct{ relation string }

func (c roleChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	// Model Render's derived permissions: a can_view holder passes can_view; a
	// can_manage holder passes both. Keep it minimal — only the relations the
	// tests probe.
	switch c.relation {
	case "admin":
		return true, nil
	case "viewer":
		return relation == core.RelCanView, nil
	}
	return false, nil
}

func ctxWith(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

// ctxAs is a session caller signed in with a verified email, the only caller
// an invite to that email accepts (w10/m1104).
func ctxAs(subject, email string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session", Email: email, EmailVerified: true})
}

func svc(st MembersStore, g *fakeGranter, mailer Mailer, authz core.Checker) *Service {
	return &Service{
		Base:    &core.Base{Authz: authz},
		Store:   st,
		Granter: g,
		Revoker: g,
		Mailer:  mailer,
	}
}

// --- tests -------------------------------------------------------------------

func TestInviteRecordsRowAndMails(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	m := &fakeMailer{}
	s := svc(st, newFakeGranter(), m, nil) // authz nil => allow
	inv, err := s.Invite(ctxWith("admin-1"), "tea-1", "New.Person@Example.com", "developer")
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if inv.Email != "new.person@example.com" {
		t.Errorf("email not normalized: %q", inv.Email)
	}
	if inv.Role != "DEVELOPER" {
		t.Errorf("role not UPPERCASE on the wire: %q", inv.Role)
	}
	if m.calls != 1 || m.to != "new.person@example.com" {
		t.Errorf("mail: calls=%d to=%q", m.calls, m.to)
	}
	if len(st.invites) != 1 {
		t.Errorf("invite row not recorded: %d", len(st.invites))
	}
}

func TestInviteEntropyFailureHasNoRowOrEmail(t *testing.T) {
	entropyErr := errors.New("entropy unavailable")
	tests := []struct {
		name   string
		reader io.Reader
		want   error
	}{
		{name: "read error", reader: iotest.ErrReader(entropyErr), want: entropyErr},
		{name: "short read", reader: strings.NewReader("short"), want: io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := newFakeStore(store.PlanPro)
			st.seedMember("admin-1", "admin")
			mailer := &fakeMailer{}
			s := svc(st, newFakeGranter(), mailer, nil)
			s.InviteRandom = tt.reader

			_, err := s.Invite(ctxWith("admin-1"), "tea-1", "new@example.com", "developer")
			if !errors.Is(err, tt.want) {
				t.Fatalf("Invite error = %v, want %v", err, tt.want)
			}
			if len(st.invites) != 0 || mailer.calls != 0 {
				t.Fatalf("entropy failure wrote invites=%d mail calls=%d", len(st.invites), mailer.calls)
			}
		})
	}
}

func TestResendInviteEntropyFailureKeepsRowAndSendsNoEmail(t *testing.T) {
	entropyErr := errors.New("entropy unavailable")
	tests := []struct {
		name   string
		reader io.Reader
		want   error
	}{
		{name: "read error", reader: iotest.ErrReader(entropyErr), want: entropyErr},
		{name: "short read", reader: strings.NewReader("short"), want: io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := newFakeStore(store.PlanPro)
			st.seedMember("admin-1", "admin")
			expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
			original := store.Invite{ID: "inv-1", TenantID: "tea-1", Email: "new@example.com", Role: "developer", Token: "original-token", ExpiresAt: expires}
			st.invites[original.ID] = original
			mailer := &fakeMailer{}
			s := svc(st, newFakeGranter(), mailer, nil)
			s.InviteRandom = tt.reader

			_, err := s.ResendInvite(ctxWith("admin-1"), "tea-1", original.ID)
			if !errors.Is(err, tt.want) {
				t.Fatalf("ResendInvite error = %v, want %v", err, tt.want)
			}
			got := st.invites[original.ID]
			if got.Token != original.Token || !got.ExpiresAt.Equal(original.ExpiresAt) || mailer.calls != 0 {
				t.Fatalf("entropy failure changed row=%+v or sent mail calls=%d", got, mailer.calls)
			}
		})
	}
}

func TestInviteRejectsBadRoleAndEmail(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	s := svc(st, newFakeGranter(), nil, nil)
	if _, err := s.Invite(ctxWith("a"), "tea-1", "x@y.com", "superuser"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("bad role: want ErrBadRequest, got %v", err)
	}
	if _, err := s.Invite(ctxWith("a"), "tea-1", "not-an-email", "developer"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("bad email: want ErrBadRequest, got %v", err)
	}
}

func TestInviteEnforcesPlanRoleGate(t *testing.T) {
	// Pro only offers admin/developer (RESEARCH-workspaces.md finding 5) —
	// inviting a VIEWER is refused, DEVELOPER succeeds.
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "v@example.com", "viewer"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("viewer on pro: want ErrBadRequest, got %v", err)
	}
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "d@example.com", "developer"); err != nil {
		t.Fatalf("developer on pro: %v", err)
	}
	// Scale offers the full role set.
	stScale := newFakeStore(store.PlanScale)
	stScale.seedMember("admin-1", "admin")
	sScale := svc(stScale, newFakeGranter(), nil, nil)
	if _, err := sScale.Invite(ctxWith("admin-1"), "tea-1", "v@example.com", "viewer"); err != nil {
		t.Fatalf("viewer on scale: %v", err)
	}
}

func TestChangeRoleEnforcesPlanRoleGate(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	s := svc(st, newFakeGranter(), nil, nil)
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("viewer on pro: want ErrBadRequest, got %v", err)
	}
}

func TestInviteEnforcesMemberCap(t *testing.T) {
	st := newFakeStore(store.PlanHobby) // single-member
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	_, err := s.Invite(ctxWith("admin-1"), "tea-1", "second@example.com", "developer")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("hobby cap: want ErrBadRequest, got %v", err)
	}
}

// TestInvitePlanLimitCode replaces TestInvitePlanRefusalsNameThePlan (w2/m28):
// the dashboard now keys on the PLAN_LIMIT error code rather than a substring
// of the English message, so this test asserts code+params — a copy change to
// the error text has zero effect on whether the CTA shows.
func TestInvitePlanLimitCode(t *testing.T) {
	var ce *core.CodedError

	// seat cap (Hobby is single-member; use role "admin", which Hobby allows,
	// so the role gate passes and the seat cap is what fires)
	capped := newFakeStore(store.PlanHobby)
	capped.seedMember("admin-1", "admin")
	_, err := svc(capped, newFakeGranter(), nil, nil).
		Invite(ctxWith("admin-1"), "tea-1", "second@example.com", "admin")
	if !errors.As(err, &ce) {
		t.Fatalf("seat cap: want *core.CodedError, got %T: %v", err, err)
	}
	if ce.Code != "PLAN_LIMIT" {
		t.Errorf("seat cap code = %q, want PLAN_LIMIT", ce.Code)
	}
	if ce.Params["plan"] != store.PlanHobby {
		t.Errorf("seat cap plan = %v, want %q", ce.Params["plan"], store.PlanHobby)
	}
	if ce.Params["limit"] != 1 {
		t.Errorf("seat cap limit = %v, want 1", ce.Params["limit"])
	}
	if !errors.Is(err, core.ErrBadRequest) {
		t.Error("seat cap: want errors.Is(err, ErrBadRequest)")
	}

	// role gate (Pro doesn't offer viewer)
	pro := newFakeStore(store.PlanPro)
	pro.seedMember("admin-1", "admin")
	_, err = svc(pro, newFakeGranter(), nil, nil).
		Invite(ctxWith("admin-1"), "tea-1", "v@example.com", "viewer")
	if !errors.As(err, &ce) {
		t.Fatalf("role gate: want *core.CodedError, got %T: %v", err, err)
	}
	if ce.Code != "PLAN_LIMIT" {
		t.Errorf("role gate code = %q, want PLAN_LIMIT", ce.Code)
	}
	if ce.Params["plan"] != store.PlanPro {
		t.Errorf("role gate plan = %v, want %q", ce.Params["plan"], store.PlanPro)
	}
	if !errors.Is(err, core.ErrBadRequest) {
		t.Error("role gate: want errors.Is(err, ErrBadRequest)")
	}
}

func TestInviteRequiresAdmin(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	s := svc(st, newFakeGranter(), nil, denyChecker{})
	if _, err := s.Invite(ctxWith("viewer-1"), "tea-1", "x@y.com", "developer"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin invite: want ErrForbidden, got %v", err)
	}
}

func TestListAllowsViewer(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	ms, err := s.List(ctxWith("viewer-1"), "tea-1")
	if err != nil {
		t.Fatalf("viewer list: %v", err)
	}
	if len(ms) != 1 || ms[0].Role != "ADMIN" {
		t.Errorf("members = %+v", ms)
	}
}

func TestListEnrichesUserIDAndEmail(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	s.Identities = fakeIdentities{"admin-1": {Email: "admin@example.com"}}
	ms, err := s.List(ctxWith("viewer-1"), "tea-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(ms) != 1 {
		t.Fatalf("members = %+v", ms)
	}
	if ms[0].UserID == "" || !strings.HasPrefix(ms[0].UserID, "usr-") {
		t.Errorf("userId not minted: %q", ms[0].UserID)
	}
	if ms[0].Email != "admin@example.com" {
		t.Errorf("email = %q, want admin@example.com", ms[0].Email)
	}
	// The own- id is stable across calls for the same subject.
	ms2, err := s.List(ctxWith("viewer-1"), "tea-1")
	if err != nil {
		t.Fatalf("list #2: %v", err)
	}
	if ms2[0].UserID != ms[0].UserID {
		t.Errorf("userId not stable: %q != %q", ms2[0].UserID, ms[0].UserID)
	}
}

func TestListNilIdentitiesOmitsEmail(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	ms, err := s.List(ctxWith("viewer-1"), "tea-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(ms) != 1 || ms[0].Email != "" {
		t.Errorf("members = %+v, want empty email (no identity reader)", ms)
	}
	if ms[0].UserID == "" {
		t.Errorf("userId should still be minted with no identity reader: %+v", ms[0])
	}
	// Unwired reader cannot distinguish a miss — do not pretend unresolved (w4/070).
	if !ms[0].IdentityResolved {
		t.Errorf("identityResolved = false with nil Identities, want true")
	}
}

func TestListEmailLookupMissDegradesOnlyThatMember(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("admin-2", "admin")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	s.Identities = fakeIdentities{"admin-1": {Email: "admin@example.com"}} // admin-2 is a miss
	ms, err := s.List(ctxWith("viewer-1"), "tea-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byEmail := map[string]string{}
	byResolved := map[string]bool{}
	for _, m := range ms {
		byEmail[m.Subject] = m.Email
		byResolved[m.Subject] = m.IdentityResolved
	}
	if byEmail["admin-1"] != "admin@example.com" {
		t.Errorf("admin-1 email = %q", byEmail["admin-1"])
	}
	if !byResolved["admin-1"] {
		t.Errorf("admin-1 identityResolved = false, want true")
	}
	if byEmail["admin-2"] != "" {
		t.Errorf("admin-2 email = %q, want empty (lookup miss)", byEmail["admin-2"])
	}
	if byResolved["admin-2"] {
		t.Errorf("admin-2 identityResolved = true, want false (wired miss)")
	}
}

func TestListOwnerIDStoreErrorSurfaces(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.ownIDErr = errors.New("db unavailable")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	if _, err := s.List(ctxWith("viewer-1"), "tea-1"); err == nil {
		t.Fatal("list: want error from OwnerIDsForSubjects, got nil")
	}
}

// TestListOwnerIDStoreErrorIsHTTP5xx confirms the store error reaches the
// caller as a 5xx over REST, not a silently empty/200 member list — the
// "own- id lookup fails loudly" half of t008's target cases.
func TestListOwnerIDStoreErrorIsHTTP5xx(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.ownIDErr = errors.New("db unavailable")
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})

	mux := http.NewServeMux()
	s.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/tea-1/members", nil).WithContext(ctxWith("viewer-1"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code < 500 || rec.Code >= 600 {
		t.Fatalf("REST status = %d, want 5xx; body %s", rec.Code, rec.Body)
	}
}

func TestListInvitesDeniedToViewer(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "viewer"})
	if _, err := s.ListInvites(ctxWith("viewer-1"), "tea-1"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer listing invites: want ErrForbidden, got %v", err)
	}
}

func TestChangeRoleGrantsNewRevokesOld(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "viewer")
	g := newFakeGranter()
	g.tuples[key("viewer", "tea-1", "user:bob")] = true
	s := svc(st, g, nil, nil)
	m, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "DEVELOPER")
	if err != nil {
		t.Fatalf("change role: %v", err)
	}
	if m.Role != "DEVELOPER" {
		t.Errorf("view role = %q", m.Role)
	}
	if st.members["bob"].Role != "developer" {
		t.Errorf("row role = %q", st.members["bob"].Role)
	}
	if len(g.granted) != 1 || g.granted[0] != key("developer", "tea-1", "user:bob") {
		t.Errorf("granted = %v", g.granted)
	}
	if len(g.revoked) != 1 || g.revoked[0] != key("viewer", "tea-1", "user:bob") {
		t.Errorf("revoked = %v", g.revoked)
	}
}

// TestChangeRoleSurfacesRevokeError pins w1/m65 F7: a failed revoke of the prior
// role is now RETURNED, not silently discarded — otherwise a downgrade "succeeds"
// while the stale higher tuple keeps authorizing (the model ORs roles).
func TestChangeRoleSurfacesRevokeError(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	g.revokeErr = errors.New("openfga unreachable")
	s := svc(st, g, nil, nil)
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); err == nil {
		t.Fatal("a failed revoke of the prior role must surface an error (F7), got nil")
	}
}

// TestChangeRoleRevokesBeforeGrant pins round-19 #3: a demotion must revoke the
// old tuple BEFORE granting the new one, so a failed revoke never leaves the
// subject holding the union of old+new (which the OR-based model resolves to
// the HIGHER authority). With the revoke failing, the new role must not be
// granted at all — the subject keeps exactly the pre-request state.
func TestChangeRoleRevokesBeforeGrant(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "admin")
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	g.tuples[key("admin", "tea-1", "user:bob")] = true
	g.revokeErr = errors.New("openfga unreachable")
	s := svc(st, g, nil, g)
	// "developer", not "viewer": the pro plan (this test's fixture) only allows
	// admin|developer, so a plan-gate rejection can't short-circuit the call
	// before it reaches the revoke this test is pinning.
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "developer"); err == nil {
		t.Fatal("a failed revoke of the prior role must surface an error, got nil")
	}
	if len(g.granted) != 0 {
		t.Errorf("grant happened despite a failed revoke (grant-before-revoke order restored?): granted = %v", g.granted)
	}
	if !g.tuples[key("admin", "tea-1", "user:bob")] {
		t.Error("the failed revoke must leave the pre-request tuple untouched")
	}
	if g.tuples[key("developer", "tea-1", "user:bob")] {
		t.Error("the new lower tuple must not be granted while the higher one lingers")
	}
}

// TestChangeRoleDemotionGrantFailureFailsClosed pins round-19 #3's other half:
// when the revoke SUCCEEDS but the grant fails, the subject must end with NO
// tuple (under-privileged, repaired by the outbox) — never the old higher one.
func TestChangeRoleDemotionGrantFailureFailsClosed(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "admin")
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	g.tuples[key("admin", "tea-1", "user:bob")] = true
	g.grantErr = errors.New("openfga unreachable")
	s := svc(st, g, nil, g)
	// "developer", not "viewer": the pro plan (this test's fixture) only allows
	// admin|developer, so a plan-gate rejection can't short-circuit the call
	// before it reaches the grant this test is pinning.
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "developer"); err == nil {
		t.Fatal("a failed grant must surface an error, got nil")
	}
	for _, role := range Roles {
		if g.tuples[key(role, "tea-1", "user:bob")] {
			t.Errorf("subject still holds the %q tuple after a revoke-then-grant failure; want fail-closed (no tuple)", role)
		}
	}
}

// A change to a role that may start no agent turn ends the member's running
// ones, once the new role has settled, so they can start no other. A change
// between the roles that may ends nothing.
func TestChangeRoleEndsTheTurnsAMemberMayNoLongerStart(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		ends     bool
	}{
		{"developer", "CONTRIBUTOR", true},
		{"developer", "VIEWER", true},
		{"admin", "BILLING", true},
		{"admin", "DEVELOPER", false},
		{"developer", "ADMIN", false},
		{"viewer", "DEVELOPER", false},
	} {
		t.Run(tc.from+" to "+tc.to, func(t *testing.T) {
			st := newFakeStore(store.PlanScale)
			st.seedMember("admin-1", "admin")
			st.seedMember("bob", tc.from)
			g := newFakeGranter()
			g.tuples[key(tc.from, "tea-1", "user:bob")] = true
			s := svc(st, g, nil, nil)
			sessions := &recordingSessions{g: g, st: st}
			settled := false
			sessions.onEnd = func() {
				settled = !g.tuples[key(tc.from, "tea-1", "user:bob")] && g.tuples[key(strings.ToLower(tc.to), "tea-1", "user:bob")]
			}
			s.Sessions = sessions
			if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", tc.to); err != nil {
				t.Fatal(err)
			}
			var want [][]string
			if tc.ends {
				want = [][]string{{"bob"}}
			}
			if !reflect.DeepEqual(sessions.starters, want) || settled != tc.ends {
				t.Errorf("turns ended for %v (role settled %v), want %v", sessions.starters, settled, want)
			}
		})
	}
}

// A stop that failed is an error on a change that stands, and the same call
// again finishes it.
func TestChangeRoleRetriesAFailedEndOfTurns(t *testing.T) {
	st := newFakeStore(store.PlanScale)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	s := svc(st, g, nil, nil)
	sessions := &recordingSessions{g: g, st: st, endErr: errors.New("database unavailable")}
	s.Sessions = sessions
	audit := &recordingAuditSink{}
	s.Audit = audit
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); err == nil {
		t.Fatal("a failed end of the member's turns was swallowed")
	}
	if st.members["bob"].Role != "viewer" {
		t.Fatalf("the row reads %q, want the change to stand", st.members["bob"].Role)
	}
	if last := audit.events[len(audit.events)-1]; last.Verb != core.AuditVerbMemberRoleChanged {
		t.Fatalf("the change that stands is not on record: %+v", audit.events)
	}
	sessions.endErr = nil
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"bob"}, {"bob"}}; !reflect.DeepEqual(sessions.starters, want) {
		t.Fatalf("turns ended for %v, want %v", sessions.starters, want)
	}
}

// A role the background repair applies ends the same turns ChangeRole would
// have, once it has settled: those of a member whose new role may start none.
func TestTheRoleRepairEndsTheTurnsAMemberMayNoLongerStart(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		ends     bool
	}{
		{"developer", "contributor", true},
		{"admin", "billing", true},
		{"admin", "developer", false},
		{"viewer", "developer", false},
		{"developer", "admin", false},
	} {
		t.Run(tc.from+" to "+tc.to, func(t *testing.T) {
			s, st, g, sessions := roleChangeLeftToTheRepair(t, tc.from, tc.to)
			settled := false
			sessions.onEnd = func() {
				settled = !g.tuples[key(tc.from, "tea-1", "user:bob")] && g.tuples[key(tc.to, "tea-1", "user:bob")]
			}
			if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
				t.Fatal(err)
			}
			if !g.tuples[key(tc.to, "tea-1", "user:bob")] || len(st.queued) != 0 {
				t.Fatalf("the repair did not settle the role: tuples %v, queued %v", g.tuples, st.queued)
			}
			var want [][]string
			if tc.ends {
				want = [][]string{{"bob"}}
			}
			if !reflect.DeepEqual(sessions.starters, want) || settled != tc.ends {
				t.Errorf("turns ended for %v (role settled %v), want %v", sessions.starters, settled, want)
			}
		})
	}
}

// The repair keeps its row until the turns have ended too.
func TestTheRoleRepairRetriesAFailedEndOfTurns(t *testing.T) {
	s, st, _, sessions := roleChangeLeftToTheRepair(t, "developer", "viewer")
	sessions.endErr = errors.New("database unavailable")
	if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	if row := st.queued[roleQueueKey("tea-1", "bob")]; row.Role != "viewer" || row.Attempts != 2 {
		t.Fatalf("queued = %+v, want bob's viewer row kept with both failures counted", st.queued)
	}
	sessions.endErr = nil
	if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"bob"}, {"bob"}}; !reflect.DeepEqual(sessions.starters, want) || len(st.queued) != 0 {
		t.Fatalf("turns ended for %v with %v still queued, want %v and nothing queued", sessions.starters, st.queued, want)
	}
}

// A role that changes again after the repair claimed it settles at the newer
// one, and the end of a membership at none, whatever tuple the first change
// left behind. No turn ends that the settled role may start.
func TestTheRoleRepairLeavesALaterChangeAlone(t *testing.T) {
	changeTo := func(role string) func(*Service) error {
		return func(s *Service) error {
			_, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", role)
			return err
		}
	}
	remove := func(s *Service) error { return s.Remove(ctxWith("admin-1"), "tea-1", "bob") }
	leave := func(s *Service) error { return s.LeaveWorkspace(ctxWith("bob"), "tea-1") }
	offboard := func(s *Service) error {
		return AccountOffboarder{Store: queuedAccountStore{s.Store.(*queuedFakeStore)}, Revoker: s.Revoker, Sessions: s.Sessions}.
			Remove(context.Background(), "tea-1", "bob")
	}
	for _, tc := range []struct {
		name, from, claimed string
		then                func(*Service) error
		want                []string
		ends                bool
	}{
		{"changed to viewer", "viewer", "developer", changeTo("viewer"), []string{"viewer"}, true},
		{"changed to billing, admin left behind", "admin", "developer", changeTo("billing"), []string{"billing"}, true},
		{"changed to developer", "developer", "viewer", changeTo("developer"), []string{"developer"}, false},
		{"removed", "viewer", "developer", remove, nil, true},
		{"removed, admin left behind", "admin", "developer", remove, nil, true},
		{"left, admin left behind", "admin", "developer", leave, nil, true},
		{"account deleted, admin left behind", "admin", "developer", offboard, nil, true},
	} {
		t.Run("claimed "+tc.claimed+", then "+tc.name, func(t *testing.T) {
			s, st, g, sessions := roleChangeLeftToTheRepair(t, tc.from, tc.claimed)
			g.tuples[key(core.RelCanView, "tea-1", "user:bob")] = true // the leave's gate
			st.afterClaim = func() {
				if err := tc.then(s); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
				t.Fatal(err)
			}
			if got := heldRoles(g, "bob"); !slices.Equal(got, tc.want) || len(st.queued) != 0 {
				t.Errorf("bob holds %v with %v queued, want %v and nothing queued", got, st.queued, tc.want)
			}
			if ended := len(sessions.starters) != 0; ended != tc.ends {
				t.Errorf("turns ended for %v, want any ended: %v", sessions.starters, tc.ends)
			}
		})
	}
}

// Once an exit has revoked the role, the repair gives nothing back, also when
// the rest of the exit fails and leaves the row for the retry.
func TestTheRoleRepairGivesNothingBackAfterAFailedExit(t *testing.T) {
	s, _, g, sessions := roleChangeLeftToTheRepair(t, "viewer", "developer")
	sessions.endErr = errors.New("database unavailable")
	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err == nil {
		t.Fatal("a failed end of the member's turns was swallowed")
	}
	if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	if got := heldRoles(g, "bob"); len(got) != 0 {
		t.Errorf("after the failed removal the member holds %v, want none", got)
	}
}

// Two admins who leave at the same moment: the later one is refused with their
// role intact, so the workspace keeps an admin who can administer it.
func TestALaterExitOfTheLastAdminRevokesNothing(t *testing.T) {
	st := newQueuedFakeStore(store.PlanScale)
	g := newFakeGranter()
	s := svc(st, g, nil, g)
	for _, admin := range []string{"admin-1", "admin-2"} {
		st.seedMember(admin, "admin")
		g.tuples[key("admin", "tea-1", "user:"+admin)] = true
		g.tuples[key(core.RelCanView, "tea-1", "user:"+admin)] = true // the leave's gate
	}
	st.beforeLock = func() {
		if err := s.LeaveWorkspace(ctxWith("admin-2"), "tea-1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.LeaveWorkspace(ctxWith("admin-1"), "tea-1"); codedErrorCode(err) != ErrorLastAdmin {
		t.Fatalf("the last admin's leave = %v, want %s", err, ErrorLastAdmin)
	}
	if one, two := heldRoles(g, "admin-1"), heldRoles(g, "admin-2"); !slices.Equal(one, []string{"admin"}) || len(two) != 0 {
		t.Errorf("the one who stays holds %v and the one who left %v, want admin and none", one, two)
	}
}

// A change that OpenFGA refused stands and the repair applies it, so it is on
// record, once.
func TestARoleChangeLeftToTheRepairIsOnRecord(t *testing.T) {
	st := newQueuedFakeStore(store.PlanScale)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	g.tuples[key("developer", "tea-1", "user:bob")] = true
	g.revokeErr = errors.New("openfga unavailable")
	s := svc(st, g, nil, g)
	audit := withAudit(s)
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); err == nil {
		t.Fatal("a role change OpenFGA refused was reported as done")
	}
	g.revokeErr = nil
	if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	var recorded []string
	for _, ev := range audit.events {
		if ev.Verb == core.AuditVerbMemberRoleChanged && ev.Outcome == core.AuditAllowed {
			recorded = append(recorded, *ev.RoleFrom+" to "+*ev.RoleTo)
		}
	}
	if !slices.Equal(recorded, []string{"developer to viewer"}) || !slices.Equal(heldRoles(g, "bob"), []string{"viewer"}) {
		t.Errorf("recorded %v while bob holds %v, want one change to the role he holds", recorded, heldRoles(g, "bob"))
	}
}

// An exit whose revoke failed keeps the queued role, so the repair and the
// caller's veto still know that OpenFGA has not caught up.
func TestAFailedExitKeepsTheQueuedRole(t *testing.T) {
	s, st, g, _ := roleChangeLeftToTheRepair(t, "admin", "developer")
	g.revokeErr = errors.New("openfga unavailable")
	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err == nil {
		t.Fatal("a removal that revoked nothing was reported as done")
	}
	if row := st.queued[roleQueueKey("tea-1", "bob")]; row.Role != "developer" {
		t.Errorf("queued = %v, want bob's developer row kept", st.queued)
	}
}

// heldRoles is every role tuple subject holds in tea-1.
func heldRoles(g *fakeGranter, subject string) []string {
	var held []string
	for _, role := range Roles {
		if g.tuples[key(role, "tea-1", "user:"+subject)] {
			held = append(held, role)
		}
	}
	return held
}

// queuedAccountStore is accountStoreOver with the role queue.
type queuedAccountStore struct{ *queuedFakeStore }

func (a queuedAccountStore) RemoveAccountMember(ctx context.Context, tenantID, subject string) error {
	return a.RemoveMember(ctx, tenantID, subject)
}

// roleChangeLeftToTheRepair changes bob's role while OpenFGA refuses the write,
// which leaves the committed role queued and every turn running, then lets
// OpenFGA recover.
func roleChangeLeftToTheRepair(t *testing.T, from, to string) (*Service, *queuedFakeStore, *fakeGranter, *recordingSessions) {
	t.Helper()
	st := newQueuedFakeStore(store.PlanScale)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", from)
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	g.tuples[key(from, "tea-1", "user:bob")] = true
	g.revokeErr = errors.New("openfga unavailable")
	s := svc(st, g, nil, g)
	sessions := &recordingSessions{g: g, st: st.fakeStore}
	s.Sessions = sessions
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", to); err == nil {
		t.Fatal("a role change OpenFGA refused was reported as done")
	}
	if len(st.queued) != 1 || len(sessions.starters) != 0 {
		t.Fatalf("after the refused write: queued %v, turns ended for %v; want one queued role and none", st.queued, sessions.starters)
	}
	g.revokeErr = nil
	return s, st, g, sessions
}

// TestPendingRoleReconciliationRefusesCallerCanManage pins round-19 #3's veto:
// while the CALLER's own role intent has not converged into OpenFGA (the row is
// committed, the stale higher tuple still answers fresh checks), the members
// can_manage verbs must refuse — that window is the demoted-admin
// re-promotion / colluding-invite path. Clearing the outbox row restores the
// verbs, proving the refusal tracks convergence rather than the row's role.
func TestPendingRoleReconciliationRefusesCallerCanManage(t *testing.T) {
	st := newQueuedFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	g.tuples[key("admin", "tea-1", "user:admin-1")] = true
	s := svc(st, g, nil, g)
	// The caller's demotion committed but has not converged (the outbox row is
	// the round-19 #3 partial-failure state; OpenFGA still answers admin).
	st.queued[roleQueueKey("tea-1", "admin-1")] = store.RoleReconciliation{TenantID: "tea-1", Subject: "admin-1", Role: "developer"}

	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "viewer"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ChangeRole during caller's pending demotion: want ErrForbidden, got %v", err)
	}
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "new@example.com", "DEVELOPER"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("Invite during caller's pending demotion: want ErrForbidden, got %v", err)
	}
	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("Remove during caller's pending demotion: want ErrForbidden, got %v", err)
	}
	// A settled caller is unaffected (their own row is absent even though bob
	// has one — the veto is per-caller, not per-workspace).
	delete(st.queued, roleQueueKey("tea-1", "admin-1"))
	// "developer", not "viewer": the pro plan (this test's fixture) only allows
	// admin|developer, and this assertion is only about the veto clearing, not
	// plan gating.
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "developer"); err != nil {
		t.Fatalf("ChangeRole after caller's reconciliation settled: %v", err)
	}
}

func TestAcceptedInviteRetainsDurableRoleRepairUntilOpenFGASucceeds(t *testing.T) {
	st := newQueuedFakeStore(store.PlanPro)
	st.invites["inv-1"] = store.Invite{
		ID: "inv-1", TenantID: "tea-1", Email: "bob@example.com", Role: "developer",
		Token: "redeem-me", ExpiresAt: time.Now().Add(time.Hour),
	}
	g := newFakeGranter()
	g.tuples[key(core.RelCanView, "default", "user:bob")] = true
	g.tuples[key("admin", "tea-1", "user:bob")] = true
	g.revokeErr = errors.New("openfga unavailable")
	s := svc(st, g, nil, g)
	sessions := &recordingSessions{g: g, st: st.fakeStore}
	s.Sessions = sessions

	view, err := s.AcceptInvite(ctxAs("bob", "bob@example.com"), InviteRef{Token: "redeem-me"})
	if err != nil {
		t.Fatalf("accept invite: %v", err)
	}
	if !view.AuthorizationPending {
		t.Fatal("accepted invite must report authorizationPending while exact-role reconciliation is queued")
	}
	if len(st.queued) != 1 {
		t.Fatalf("queued repairs = %d, want 1 after OpenFGA failure", len(st.queued))
	}
	if !g.tuples[key("admin", "tea-1", "user:bob")] {
		t.Fatal("test setup lost stale admin tuple before repair retry")
	}

	g.revokeErr = nil
	if err := s.reconcilePendingRoles(context.Background(), 100); err != nil {
		t.Fatalf("background reconciliation: %v", err)
	}
	if len(st.queued) != 0 {
		t.Fatalf("queued repairs = %d, want 0 after successful retry", len(st.queued))
	}
	if g.tuples[key("admin", "tea-1", "user:bob")] {
		t.Fatal("stale admin role survived durable exact-role reconciliation")
	}
	if !g.tuples[key("developer", "tea-1", "user:bob")] {
		t.Fatal("desired developer role missing after durable reconciliation")
	}
	if len(sessions.starters) != 0 {
		t.Fatalf("an accepted invite ended the turns of %v", sessions.starters)
	}
}

// TestChangeRoleSameRoleRepairsMissingTuple pins w1/m65 F7: when the row already
// equals the target role but a prior partial failure left the grant tuple
// missing, a re-issued ChangeRole (with a checker present) repairs it, instead
// of the old blind early return that stranded the missing grant forever.
func TestChangeRoleSameRoleRepairsMissingTuple(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	g.tuples[key(core.RelCanManage, "tea-1", "user:admin-1")] = true // caller authorization
	// bob's developer tuple is deliberately MISSING (the partial-failure state).
	s := svc(st, g, nil, g) // checker = g, so the repair can detect the missing tuple
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "developer"); err != nil {
		t.Fatalf("same-role repair: %v", err)
	}
	if !g.tuples[key("developer", "tea-1", "user:bob")] {
		t.Error("same-role change with a checker must repair the missing grant tuple (F7)")
	}
}

func TestChangeRoleSameRoleIsNoop(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	s := svc(st, g, nil, nil)
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "bob", "developer"); err != nil {
		t.Fatalf("noop change: %v", err)
	}
	if len(g.granted) != 0 || len(g.revoked) != 0 {
		t.Errorf("same-role change wrote tuples: granted=%v revoked=%v", g.granted, g.revoked)
	}
}

func TestChangeRoleRefusesDemotingLastAdmin(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin") // the only admin
	st.seedMember("dev-1", "developer")
	s := svc(st, newFakeGranter(), nil, nil)
	// The only admin can be stepped down by nobody but themselves (w10/m1106),
	// and is refused with Render's last-admin sentence.
	_, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "admin-1", "developer")
	if !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != ErrorLastAdmin {
		t.Fatalf("demote last admin: want ErrBadRequest coded %s, got %v", ErrorLastAdmin, err)
	}
	if !strings.HasSuffix(err.Error(), "Workspaces must have at least one admin. To update your role, first assign another member the admin role.") {
		t.Errorf("refusal = %q, want Render's last-admin sentence", err.Error())
	}
	if st.members["admin-1"].Role != "admin" {
		t.Errorf("last admin demoted anyway: %q", st.members["admin-1"].Role)
	}
}

// lastAdminRaceStore is a store whose in-transaction count refuses a write the
// service guard let through: the other admin stepped down in between.
type lastAdminRaceStore struct{ *fakeStore }

func (lastAdminRaceStore) UpdateMemberRole(context.Context, string, string, string) error {
	return fmt.Errorf("member: %w", store.ErrLastAdmin)
}

func (lastAdminRaceStore) RemoveMember(context.Context, string, string) error {
	return fmt.Errorf("member: %w", store.ErrLastAdmin)
}

// The store's backstop answers a raced change as the service guard does, with
// the verb's own sentence (w10/m1106).
func TestARacedLastAdminRefusalReadsAsTheGuards(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("admin-2", "admin")
	s := svc(lastAdminRaceStore{st}, newFakeGranter(), nil, nil)

	_, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "admin-1", "developer")
	if codedErrorCode(err) != ErrorLastAdmin || err.Error() != errLastAdmin(lastAdminRoleChange).Error() {
		t.Errorf("raced self-demotion = %v, want %q", err, lastAdminRoleChange)
	}
	err = s.LeaveWorkspace(ctxWith("admin-1"), "tea-1")
	if codedErrorCode(err) != ErrorLastAdmin || err.Error() != errLastAdmin(lastAdminLeave).Error() {
		t.Errorf("raced leave = %v, want %q", err, lastAdminLeave)
	}
	err = s.Remove(ctxWith("admin-1"), "tea-1", "admin-2")
	if codedErrorCode(err) != ErrorLastAdmin || err.Error() != errLastAdmin(lastAdminRemove).Error() {
		t.Errorf("raced removal = %v, want %q", err, lastAdminRemove)
	}
}

func TestChangeRoleAllowsDemotingNonLastAdmin(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("admin-2", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	if _, err := s.ChangeRole(ctxWith("admin-1"), "tea-1", "admin-2", "developer"); err != nil {
		t.Fatalf("demote one of two admins: %v", err)
	}
}

func TestRemoveDropsRowAndRevokes(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()
	s := svc(st, g, nil, nil)
	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, ok := st.members["bob"]; ok {
		t.Error("member row not deleted")
	}
	if len(g.revoked) != 1 || g.revoked[0] != key("developer", "tea-1", "user:bob") {
		t.Errorf("revoked = %v", g.revoked)
	}
}

func TestRemoveRefusesLastAdmin(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	// Target ≠ caller: the self guard (w5/m101) short-circuits the
	// self-removal shape, so the last-admin rule is proven on a teammate.
	st.seedMember("dev-1", "developer")
	s := svc(st, newFakeGranter(), nil, nil)
	if err := s.Remove(ctxWith("dev-1"), "tea-1", "admin-1"); !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != ErrorLastAdmin {
		t.Fatalf("remove last admin: want ErrBadRequest coded %s, got %v", ErrorLastAdmin, err)
	}
	if _, ok := st.members["admin-1"]; !ok {
		t.Error("last admin removed anyway")
	}
}

func TestRevokeInviteDeletes(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	inv, err := s.Invite(ctxWith("admin-1"), "tea-1", "p@example.com", "developer")
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if err := s.RevokeInvite(ctxWith("admin-1"), "tea-1", inv.ID); err != nil {
		t.Fatalf("revoke invite: %v", err)
	}
	if len(st.invites) != 0 {
		t.Errorf("invite not deleted: %d", len(st.invites))
	}
}

func TestVerbsUnavailableWithoutStore(t *testing.T) {
	s := &Service{Base: &core.Base{}} // Store nil, authz nil (allow)
	if _, err := s.List(ctxWith("a"), "tea-1"); !errors.Is(err, ErrMembersUnavailable) {
		t.Errorf("List: want ErrMembersUnavailable, got %v", err)
	}
	if _, err := s.Invite(ctxWith("a"), "tea-1", "x@y.com", "developer"); !errors.Is(err, ErrMembersUnavailable) {
		t.Errorf("Invite: want ErrMembersUnavailable, got %v", err)
	}
}

// TestInviteRefusesAnExistingMember is w1/m82's regression: "inviting" someone
// who is already in the workspace used to mint a pending invite that the auth
// gate silently redeemed on their next request, overwriting their role — an
// admin invited at the dialog's default role was demoted, reported to the
// inviter as "Invitation sent". The invite is now refused outright (Render's
// answer) so re-roling keeps exactly one audited verb, ChangeRole.
func TestInviteRefusesAnExistingMember(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("member-2", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	s.Identities = fakeIdentities{
		"admin-1":  {Email: "boss@example.com"},
		"member-2": {Email: "Teammate@Example.com"},
	}

	// Case-insensitively the same address as member-2 — refused, with the code
	// the surfaces render, and no invite row minted.
	_, err := s.Invite(ctxWith("admin-1"), "tea-1", "teammate@example.com", "developer")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("invite of an existing member: want ErrConflict, got %v", err)
	}
	var ce *core.CodedError
	if !errors.As(err, &ce) || ce.Code != InviteErrorAlreadyMember {
		t.Errorf("want code %s, got %#v", InviteErrorAlreadyMember, err)
	}
	if len(st.invites) != 0 {
		t.Errorf("a refused invite minted %d row(s), want 0", len(st.invites))
	}
	// The member's role is untouched — the whole point of the refusal.
	if got := st.members["member-2"].Role; got != "admin" {
		t.Errorf("existing member role = %q, want admin (unchanged)", got)
	}

	// Someone who is NOT a member still gets invited normally.
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "newcomer@example.com", "developer"); err != nil {
		t.Fatalf("invite of a non-member: %v", err)
	}
	if len(st.invites) != 1 {
		t.Errorf("invites = %d, want 1", len(st.invites))
	}
}

// Without an identity reader no address can be resolved to a member, so the
// guard cannot fire; the invite proceeds rather than failing closed on a
// lookup bex simply cannot perform (redemption is the backstop that keeps the
// role unchanged either way).
func TestInviteWithoutIdentityReaderStillInvites(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil) // Identities nil
	if _, err := s.Invite(ctxWith("admin-1"), "tea-1", "someone@example.com", "developer"); err != nil {
		t.Fatalf("invite without identity reader: %v", err)
	}
}

// TestAlreadyMemberRefusalIsOneConflictAcrossSurfaces pins the shape the three
// adapters render: REST/GraphQL/MCP all call this one verb, so the refusal must
// be a conflict (HTTP 409) carrying the stable code clients key on — never a
// bare 500 or a message-only error that each surface spells differently.
func TestAlreadyMemberRefusalIsOneConflictAcrossSurfaces(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	s := svc(st, newFakeGranter(), nil, nil)
	s.Identities = fakeIdentities{"admin-1": {Email: "boss@example.com"}}

	_, err := s.Invite(ctxWith("admin-1"), "tea-1", "boss@example.com", "developer")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("want ErrConflict (→ 409 on REST, conflict on GraphQL/MCP), got %v", err)
	}
	var ce *core.CodedError
	if !errors.As(err, &ce) {
		t.Fatalf("want a CodedError so every surface exposes the same code, got %T", err)
	}
	if ce.Code != InviteErrorAlreadyMember {
		t.Errorf("code = %q, want %q", ce.Code, InviteErrorAlreadyMember)
	}
	// The address is echoed as a param so a client can render its own copy
	// without parsing English prose.
	if ce.Params["email"] != "boss@example.com" {
		t.Errorf("params[email] = %v, want boss@example.com", ce.Params["email"])
	}
}

func TestPreviewInvite(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		name                      string
		accepted, expired, member bool
		wantErr                   error
	}{
		{name: "pending"},
		{name: "expired", expired: true, wantErr: store.ErrInviteExpired},
		{name: "used by another account", accepted: true, wantErr: store.ErrInviteAlreadyAccepted},
		// A used link reads as used for the member who used it too, so it
		// opens no dialog (w10/m1115); before, it reopened as joined.
		{name: "used by the member who opens it", accepted: true, member: true, wantErr: store.ErrInviteAlreadyAccepted},
		{name: "existing membership keeps effective role", member: true},
		{name: "lapsed, to a member", expired: true, member: true, wantErr: store.ErrInviteExpired},
		{name: "old used link", accepted: true, expired: true, member: true, wantErr: store.ErrInviteAlreadyAccepted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore(store.PlanPro)
			expires := time.Now().Add(time.Hour)
			if tc.expired {
				expires = time.Now().Add(-time.Hour)
			}
			inv := store.Invite{ID: "inv-1", TenantID: "tea-1", Token: token, Role: "developer", ExpiresAt: expires}
			if tc.accepted {
				now := time.Now()
				inv.AcceptedAt = &now
			}
			st.invites[inv.ID] = inv
			if tc.member {
				st.seedMember("bob", "viewer")
			}
			s := svc(st, newFakeGranter(), nil, nil)
			view, err := s.PreviewInvite(ctxWith("bob"), token)
			if tc.wantErr != nil {
				if err == nil {
					t.Fatal("expected refusal")
				}
				// Preview and acceptance must expose the same stable terminal taxonomy.
				if fmt.Sprint(err) != fmt.Sprint(mapAcceptInviteErr(tc.wantErr)) {
					t.Fatalf("got %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if view.WorkspaceName != "acme" || view.WorkspaceID != "tea-1" || view.AlreadyMember != tc.member {
					t.Fatalf("wrong context: %+v", view)
				}
				wantRole := "DEVELOPER"
				if tc.member {
					wantRole = "VIEWER"
				}
				if view.Role != wantRole {
					t.Fatalf("role = %s", view.Role)
				}
			}
			_, memberPresent := st.members["bob"]
			if memberPresent != tc.member || (st.invites[inv.ID].AcceptedAt != nil) != tc.accepted {
				t.Fatal("preview changed membership or invitation")
			}
		})
	}
	st := newFakeStore(store.PlanPro)
	s := svc(st, newFakeGranter(), nil, nil)
	for _, invalid := range []string{"", "bad", token, strings.ToUpper(token)} {
		if _, err := s.PreviewInvite(ctxWith("bob"), invalid); err == nil {
			t.Fatal("unknown/malformed token accepted")
		}
	}
}

// --- w2/m163: a removed member's machine credentials ------------------------

// fakeKeyDisposer records what the members service asked it to revoke, and can
// fail on demand. It models apikeys.AccountTeardown's workspace-scoped verb.
type fakeKeyDisposer struct {
	// keys[workspaceID][subject] = key ids created by that subject there.
	keys  map[string]map[string][]string
	calls []string // "workspace/subject" per invocation, in order
	err   error
}

func newFakeKeyDisposer() *fakeKeyDisposer {
	return &fakeKeyDisposer{keys: map[string]map[string][]string{}}
}

func (f *fakeKeyDisposer) seed(workspaceID, subject string, ids ...string) {
	if f.keys[workspaceID] == nil {
		f.keys[workspaceID] = map[string][]string{}
	}
	f.keys[workspaceID][subject] = append(f.keys[workspaceID][subject], ids...)
}

func (f *fakeKeyDisposer) CleanupSubjectInWorkspace(_ context.Context, subject, workspaceID string) ([]string, error) {
	f.calls = append(f.calls, workspaceID+"/"+subject)
	if f.err != nil {
		return nil, f.err
	}
	revoked := f.keys[workspaceID][subject]
	delete(f.keys[workspaceID], subject)
	return revoked, nil
}

func (f *fakeKeyDisposer) live(workspaceID, subject string) []string {
	return f.keys[workspaceID][subject]
}

// Removing a member revokes the API keys they created in THAT workspace — the
// w2/m163 gap: a key carries its own tenant_members row at role developer, so
// before this it kept authorizing after its creator's row and tuple were gone.
func TestRemoveRevokesTheMembersKeysInThatWorkspace(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	keys := newFakeKeyDisposer()
	keys.seed("tea-1", "bob", "key-bob-1", "key-bob-2")
	keys.seed("tea-1", "admin-1", "key-admin")
	keys.seed("tea-other", "bob", "key-bob-elsewhere")

	s := svc(st, newFakeGranter(), nil, nil)
	s.Keys = keys

	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := keys.live("tea-1", "bob"); len(got) != 0 {
		t.Errorf("bob's keys in tea-1 survived the removal: %v", got)
	}
	// Scope, both ways: a remaining member's keys and the same subject's keys in
	// another workspace are untouched. Leaving one workspace says nothing about
	// the subject's credentials elsewhere.
	if got := keys.live("tea-1", "admin-1"); len(got) != 1 {
		t.Errorf("a remaining member's keys were disposed: %v", got)
	}
	if got := keys.live("tea-other", "bob"); len(got) != 1 {
		t.Errorf("bob's keys in another workspace were disposed: %v", got)
	}
	if len(keys.calls) != 1 || keys.calls[0] != "tea-1/bob" {
		t.Errorf("disposer calls = %v, want exactly [tea-1/bob]", keys.calls)
	}
}

// A failed key revocation must fail the removal. Reporting a clean removal over
// a credential that is still live is the exact lie this milestone exists to
// stop, and the member row must survive so a retry can converge.
func TestRemoveSurfacesKeyDisposalFailureAndStaysRetryable(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	keys := newFakeKeyDisposer()
	keys.err = errors.New("hydra unavailable")
	g := newFakeGranter()

	s := svc(st, g, nil, nil)
	s.Keys = keys

	err := s.Remove(ctxWith("admin-1"), "tea-1", "bob")
	if err == nil {
		t.Fatal("removal reported success over a failed key revocation")
	}
	if !strings.Contains(err.Error(), "API keys") {
		t.Errorf("error does not name the cause: %v", err)
	}
	// Retryable state: nothing else happened.
	if _, ok := st.members["bob"]; !ok {
		t.Error("member row deleted despite the failure — a retry can no longer reach it")
	}
	if len(g.revoked) != 0 {
		t.Errorf("tuple revoked despite the failure: %v", g.revoked)
	}
}

// No key registry configured (no Hydra) is the one case where doing nothing is
// the truth — there are no keys to dispose. It must not be confused with a
// silent skip while a registry IS wired.
func TestRemoveWithoutAKeyRegistryStillRemoves(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	s := svc(st, newFakeGranter(), nil, nil) // s.Keys stays nil
	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err != nil {
		t.Fatalf("remove without a key registry: %v", err)
	}
	if _, ok := st.members["bob"]; ok {
		t.Error("member row not deleted")
	}
}

// The account-deletion path must not double-dispose: the account worker already
// ran the global CleanupSubject before per-workspace offboarding, so
// AccountOffboarder deliberately carries no key teardown of its own.
func TestAccountOffboarderDoesNotDisposeKeys(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	g := newFakeGranter()

	off := AccountOffboarder{Store: accountStoreOver{st}, Revoker: g}
	if err := off.Remove(context.Background(), "tea-1", "bob"); err != nil {
		t.Fatalf("offboarder remove: %v", err)
	}
	if _, ok := st.members["bob"]; ok {
		t.Error("member row not deleted")
	}
	// The assertion that matters is structural: AccountOffboarder has no key
	// seam to call, so it cannot double-dispose. If someone adds one, this test
	// is where they must justify it.
	disposer := reflect.TypeFor[MemberKeyDisposer]()
	for i, typ := 0, reflect.TypeOf(off); i < typ.NumField(); i++ {
		if f := typ.Field(i); f.Type.Implements(disposer) || (f.Type.Kind() == reflect.Interface && disposer.Implements(f.Type)) {
			t.Errorf("AccountOffboarder.%s can dispose keys — the account worker would "+
				"run teardown twice (w2/m163 t003)", f.Name)
		}
	}
}

// accountStoreOver adapts the members fake to AccountMemberStore, the
// deletion-path store seam.
type accountStoreOver struct{ *fakeStore }

func (a accountStoreOver) RemoveAccountMember(ctx context.Context, tenantID, subject string) error {
	return a.fakeStore.RemoveMember(ctx, tenantID, subject)
}

// Every path that ENDS a membership must dispose of the member's keys. This
// enumerates the service's membership-ending verbs so a fourth one cannot ship
// without the rule. w5/m102's LeaveWorkspace is the second entry: a member
// leaving of their own accord owes the same disposal an admin removal does —
// the credential a member created in a workspace must not outlive the
// membership that justified it, whichever exit was taken.
func TestEveryMembershipEndingVerbDisposesKeys(t *testing.T) {
	// The verbs that end a membership today, and therefore owe key disposal.
	// RevokeInvite is absent on purpose: an unredeemed invite never became a
	// membership, so there is no delegated credential to revoke.
	wantEnding := map[string]bool{"Remove": true, "LeaveWorkspace": true, "RemoveFromOrganization": true}

	svcType := reflect.TypeOf(&Service{})
	found := map[string]bool{}
	for i := 0; i < svcType.NumMethod(); i++ {
		name := svcType.Method(i).Name
		switch {
		case name == "RevokeInvite", name == "ResendInvite":
			continue // invite lifecycle, not membership end
		case strings.HasPrefix(name, "Remove"),
			strings.HasPrefix(name, "Leave"),
			strings.HasPrefix(name, "Offboard"),
			strings.HasPrefix(name, "Depart"):
			found[name] = true
		}
	}
	for name := range found {
		if !wantEnding[name] {
			t.Errorf("%s looks like a membership-ending verb but is not in the "+
				"w2/m163 disposal list — wire it to disposeMemberKeys and add it here", name)
		}
	}
	for name := range wantEnding {
		if !found[name] {
			t.Errorf("%s was expected on Service but is gone — did the disposal rule move?", name)
		}
	}
}

// recordingAuditSink captures every audit event the service emits.
type recordingAuditSink struct{ events []core.AuditEvent }

func (r *recordingAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	r.events = append(r.events, ev)
	return nil
}

// The removal's audit row carries how many keys it revoked (w2/m163 t004).
// Revoking a member's credentials can break automation the workspace still
// depends on, so it must be visible afterwards — and the count must be the real
// one, recorded only after the disposal actually ran.
func TestRemoveAuditsTheRevokedKeyCount(t *testing.T) {
	for _, tc := range []struct {
		name string
		seed []string
		want int32
	}{
		{name: "two keys", seed: []string{"key-1", "key-2"}, want: 2},
		// Zero is recorded, not omitted: "checked, the member had none" is a
		// different statement from "this verb does not revoke keys".
		{name: "no keys", seed: nil, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore(store.PlanPro)
			st.seedMember("admin-1", "admin")
			st.seedMember("bob", "developer")
			keys := newFakeKeyDisposer()
			if len(tc.seed) > 0 {
				keys.seed("tea-1", "bob", tc.seed...)
			}
			sink := &recordingAuditSink{}
			s := svc(st, newFakeGranter(), nil, nil)
			s.Keys = keys
			s.Audit = sink

			if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err != nil {
				t.Fatalf("remove: %v", err)
			}
			var found *core.AuditEvent
			for i := range sink.events {
				if sink.events[i].Verb == core.AuditVerbMemberRemoved {
					found = &sink.events[i]
				}
			}
			if found == nil {
				t.Fatalf("no members.Remove audit row; got %d events", len(sink.events))
			}
			if found.RevokedKeyCount == nil {
				t.Fatal("removal audit row omitted the revoked key count")
			}
			if *found.RevokedKeyCount != tc.want {
				t.Errorf("revokedKeyCount = %d, want %d", *found.RevokedKeyCount, tc.want)
			}
		})
	}
}

// A failed removal must not leave an audit row claiming it revoked credentials.
func TestFailedRemovalRecordsNoRevocationClaim(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("bob", "developer")
	keys := newFakeKeyDisposer()
	keys.err = errors.New("hydra unavailable")
	sink := &recordingAuditSink{}
	s := svc(st, newFakeGranter(), nil, nil)
	s.Keys = keys
	s.Audit = sink

	if err := s.Remove(ctxWith("admin-1"), "tea-1", "bob"); err == nil {
		t.Fatal("removal reported success over a failed key revocation")
	}
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbMemberRemoved && ev.Outcome == core.AuditAllowed {
			t.Fatalf("a failed removal wrote an allowed members.Remove row: %+v", ev)
		}
	}
}

// TestTheStoreLastAdminBackstopIsCoded (w5/m130): the store's transactional
// guard refuses with the service guard's own coded error, so a removal that
// raced past the service check reads the same as one it caught.
func TestTheStoreLastAdminBackstopIsCoded(t *testing.T) {
	err := mapStoreErr(fmt.Errorf("remove member: %w", store.ErrLastAdmin))
	if !errors.Is(err, core.ErrBadRequest) || codedErrorCode(err) != ErrorLastAdmin || err.Error() != errLastAdmin(lastAdminRemove).Error() {
		t.Fatalf("mapStoreErr(ErrLastAdmin) = %v (code %q), want the service guard's %s refusal", err, codedErrorCode(err), ErrorLastAdmin)
	}
}

// countingIdentities counts the batch and the email-only identity reads.
type countingIdentities struct {
	fakeIdentities
	batches, emails int
}

func (c *countingIdentities) LookupIdentities(ctx context.Context, subjects []string) map[string]IdentityAttrs {
	c.batches++
	return c.fakeIdentities.LookupIdentities(ctx, subjects)
}

func (c *countingIdentities) LookupEmails(ctx context.Context, subjects []string) (map[string]string, error) {
	c.emails++
	return c.fakeIdentities.LookupEmails(ctx, subjects)
}

// TestListAndTheMemberCheckResolveMembersInOneRead (w5/116): List and the
// invite's already-a-member check each resolve the workspace's members in one
// batch read, not one lookup per member.
func TestListAndTheMemberCheckResolveMembersInOneRead(t *testing.T) {
	st := newFakeStore(store.PlanPro)
	st.seedMember("admin-1", "admin")
	st.seedMember("dev-1", "developer")
	st.seedMember("dev-2", "developer")
	identities := &countingIdentities{fakeIdentities: fakeIdentities{
		"admin-1": {Email: "admin@example.com"}, "dev-1": {Email: "dev1@example.com"},
	}}
	s := svc(st, newFakeGranter(), nil, roleChecker{relation: "admin"})
	s.Identities = identities

	ms, err := s.List(ctxWith("admin-1"), "tea-1")
	if err != nil || len(ms) != 3 {
		t.Fatalf("list: %d members, %v", len(ms), err)
	}
	if members, err := s.memberEmails(ctxWith("admin-1"), "tea-1"); err != nil || members["dev1@example.com"] != "dev-1" {
		t.Fatalf("memberEmails = %v, %v; want dev-1 found", members, err)
	}
	// The member check reads only emails, so it asks for no credentials
	// (w5/133); List reports MFA, so it reads the full identities.
	if identities.batches != 1 || identities.emails != 1 {
		t.Fatalf("identity reads: %d batches and %d email reads, want one of each", identities.batches, identities.emails)
	}
}

// TestAnInvitePreviewNamesItsInviter (w5/145, w10/m1115): the preview reads
// the inviter's address and name through the batched identity read.
func TestAnInvitePreviewNamesItsInviter(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	st := newFakeStore(store.PlanPro)
	st.invites["inv-1"] = store.Invite{ID: "inv-1", TenantID: "tea-1", Token: token, Role: "developer", ExpiresAt: time.Now().Add(time.Hour), InvitedBy: "alice"}
	s := svc(st, newFakeGranter(), nil, nil)
	s.Identities = fakeIdentities{"alice": {Email: "alice@example.com", Name: "Alice"}}
	view, err := s.PreviewInvite(ctxWith("bob"), token)
	if err != nil {
		t.Fatal(err)
	}
	if view.InviterEmail != "alice@example.com" || view.InviterName != "Alice" {
		t.Errorf("inviter = %q %q, want Alice alice@example.com", view.InviterName, view.InviterEmail)
	}
}
