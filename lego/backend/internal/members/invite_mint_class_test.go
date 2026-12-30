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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeOrgTupleWriter struct {
	writes  []core.Tuple
	deletes []core.Tuple
}

func (w *fakeOrgTupleWriter) WriteOrganizationTuples(_ context.Context, writes, deletes []core.Tuple) error {
	w.writes = append(w.writes, writes...)
	w.deletes = append(w.deletes, deletes...)
	return nil
}

type fakeOrgInviteStore struct {
	*fakeStore
	storeCalls int
	org        store.Organization
	orgInvites map[string]store.OrganizationInvite
	orgMembers map[string]store.OrganizationMember
}

func newFakeOrgInviteStore() *fakeOrgInviteStore {
	return &fakeOrgInviteStore{
		fakeStore:  newFakeStore(store.PlanScale),
		org:        store.Organization{ID: "org-1", Name: "Acme Org"},
		orgInvites: map[string]store.OrganizationInvite{},
		orgMembers: map[string]store.OrganizationMember{},
	}
}

func (f *fakeOrgInviteStore) GetInviteByToken(ctx context.Context, token string) (store.Invite, error) {
	f.storeCalls++
	return f.fakeStore.GetInviteByToken(ctx, token)
}

func (f *fakeOrgInviteStore) AcceptInvite(ctx context.Context, ref store.InviteRef, subject, email string) (store.Invite, error) {
	f.storeCalls++
	return f.fakeStore.AcceptInvite(ctx, ref, subject, email)
}

func (f *fakeOrgInviteStore) PendingInvitesForEmail(ctx context.Context, email string) ([]store.Invite, error) {
	f.storeCalls++
	return f.fakeStore.PendingInvitesForEmail(ctx, email)
}

func (f *fakeOrgInviteStore) PendingOrganizationInvitesForEmail(_ context.Context, email string) ([]store.OrganizationInvite, error) {
	f.storeCalls++
	var out []store.OrganizationInvite
	for _, inv := range f.orgInvites {
		if inv.AcceptedAt == nil && time.Now().Before(inv.ExpiresAt) && strings.EqualFold(inv.Email, email) {
			out = append(out, inv)
		}
	}
	return out, nil
}

func (f *fakeOrgInviteStore) OrganizationRole(_ context.Context, orgID, subject string) (store.Organization, string, error) {
	f.storeCalls++
	m, ok := f.orgMembers[subject]
	if !ok || orgID != f.org.ID {
		return store.Organization{}, "", store.ErrNotFound
	}
	return f.org, m.Role, nil
}

func (f *fakeOrgInviteStore) GetOrganizationMember(_ context.Context, orgID, subject string) (store.OrganizationMember, error) {
	f.storeCalls++
	m, ok := f.orgMembers[subject]
	if !ok || orgID != f.org.ID {
		return store.OrganizationMember{}, store.ErrNotFound
	}
	return m, nil
}

func (f *fakeOrgInviteStore) ListOrganizationMembers(_ context.Context, _ string) ([]store.OrganizationMember, error) {
	f.storeCalls++
	out := make([]store.OrganizationMember, 0, len(f.orgMembers))
	for _, m := range f.orgMembers {
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeOrgInviteStore) SubjectOrganizationWorkspaces(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (f *fakeOrgInviteStore) OrganizationMemberWorkspaces(_ context.Context, _ string) (map[string][]store.OrganizationMemberWorkspace, error) {
	return map[string][]store.OrganizationMemberWorkspace{}, nil
}

func (f *fakeOrgInviteStore) SetOrganizationMemberRole(_ context.Context, _, _, _ string) (string, error) {
	return "", store.ErrNotFound
}

func (f *fakeOrgInviteStore) OtherOwnerRemains(_ context.Context, _, subject string) (bool, error) {
	for s, m := range f.orgMembers {
		if s != subject && m.Role == store.OrgRoleOwner {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeOrgInviteStore) RemoveOrganizationMember(_ context.Context, _, _ string) error {
	return store.ErrNotFound
}

func (f *fakeOrgInviteStore) GetOrganization(_ context.Context, id string) (store.Organization, error) {
	f.storeCalls++
	if id != f.org.ID {
		return store.Organization{}, store.ErrNotFound
	}
	return f.org, nil
}

func (f *fakeOrgInviteStore) CreateOrganizationInvite(_ context.Context, _, _, _, _, _ string, _ time.Time) (store.OrganizationInvite, error) {
	return store.OrganizationInvite{}, store.ErrNotFound
}

func (f *fakeOrgInviteStore) GetOrganizationInviteByToken(_ context.Context, token string) (store.OrganizationInvite, error) {
	f.storeCalls++
	for _, inv := range f.orgInvites {
		if inv.Token == token {
			return inv, nil
		}
	}
	return store.OrganizationInvite{}, store.ErrNotFound
}

func (f *fakeOrgInviteStore) AcceptOrganizationInvite(_ context.Context, ref store.InviteRef, subject, email string) (store.OrganizationInvite, bool, error) {
	f.storeCalls++
	for id, inv := range f.orgInvites {
		if (ref.Token != "" && inv.Token != ref.Token) || (ref.Token == "" && id != ref.ID) {
			continue
		}
		if ref.Token == "" && !strings.EqualFold(inv.Email, email) {
			return store.OrganizationInvite{}, false, store.ErrNotFound
		}
		if inv.AcceptedAt != nil {
			return store.OrganizationInvite{}, false, store.ErrInviteAlreadyAccepted
		}
		if time.Now().After(inv.ExpiresAt) {
			return store.OrganizationInvite{}, false, store.ErrInviteExpired
		}
		if !strings.EqualFold(inv.Email, email) {
			return store.OrganizationInvite{}, false, store.ErrInviteEmailMismatch
		}
		now := time.Now()
		inv.AcceptedAt = &now
		f.orgInvites[id] = inv
		_, existed := f.orgMembers[subject]
		if !existed {
			f.orgMembers[subject] = store.OrganizationMember{
				OrganizationID: inv.OrganizationID,
				Subject:        subject,
				Role:           inv.Role,
				CreatedAt:      now,
			}
		}
		return inv, !existed, nil
	}
	return store.OrganizationInvite{}, false, store.ErrNotFound
}

func (f *fakeOrgInviteStore) ListOrganizationInvites(_ context.Context, _ string) ([]store.OrganizationInvite, error) {
	return nil, nil
}

func (f *fakeOrgInviteStore) DeleteOrganizationInvite(_ context.Context, _, _ string) error {
	return store.ErrNotFound
}

func (f *fakeOrgInviteStore) OrganizationBillingHolders(_ context.Context, _ string) ([]string, []string, error) {
	return nil, nil, nil
}

func (f *fakeOrgInviteStore) JoinOrganizationWorkspace(_ context.Context, _, _, _ string) (bool, error) {
	return false, store.ErrNotFound
}

// TestInvitePreviewAndAcceptRefuseAPIKeysAndThirdPartyOAuth pins w34-routine/044:
// API keys (including All-permissions keys), delegated third-party human OAuth
// tokens, and non-session gateway methods must be refused 403 FORBIDDEN by
// AuthorizeMintClass before any store lookup or membership redemption across
// PreviewInvite, AcceptInvite, PreviewOrganizationInvite, and
// AcceptOrganizationInvite. Direct Kratos sessions and first-party platform
// OAuth clients (bex-mobile, official CLI) keep previewing and redeeming
// cleanly.
func TestInvitePreviewAndAcceptRefuseAPIKeysAndThirdPartyOAuth(t *testing.T) {
	wsToken := strings.Repeat("a", 32)
	wsToken2 := strings.Repeat("b", 32)
	orgToken := strings.Repeat("c", 32)
	bogusToken := strings.Repeat("0", 32)

	st := newFakeOrgInviteStore()
	st.seedMember("admin-1", "admin")
	st.invites["inv-ws-1"] = store.Invite{
		ID: "inv-ws-1", TenantID: "tea-1", Email: "invitee@example.com", Role: "developer",
		Token: wsToken, InvitedBy: "admin-1", ExpiresAt: time.Now().Add(time.Hour),
	}
	st.invites["inv-ws-2"] = store.Invite{
		ID: "inv-ws-2", TenantID: "tea-1", Email: "mobile@example.com", Role: "viewer",
		Token: wsToken2, InvitedBy: "admin-1", ExpiresAt: time.Now().Add(time.Hour),
	}
	st.orgInvites["inv-org-1"] = store.OrganizationInvite{
		ID: "inv-org-1", OrganizationID: "org-1", Email: "invitee@example.com", Role: core.OrgRoleMember,
		Token: orgToken, InvitedBy: "admin-1", ExpiresAt: time.Now().Add(time.Hour),
	}

	g := newFakeGranter()
	orgTuples := &fakeOrgTupleWriter{}
	s := svc(st, g, nil, allowAll{})
	s.OrgTuples = orgTuples
	s.Base.PlatformClients = coretest.PlatformClients{"bex-mobile": true}
	// A platform client's OAuth token carries no email: the identity
	// provider's verified address decides whose invites it accepts.
	s.Identities = fakeIdentities{"mobile-user": {Email: "mobile@example.com", EmailVerified: true}}

	refusedCallers := []struct {
		name string
		id   core.Identity
	}{
		{
			name: "API key",
			id:   core.Identity{Subject: "key-client-uuid", ClientID: "key-client-uuid", Method: core.MethodOAuth2, Human: false},
		},
		{
			name: "third-party human OAuth",
			id:   core.Identity{Subject: "human-1", ClientID: "dcr-agent-7", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite},
		},
		{
			name: "gateway ssh method",
			id:   core.Identity{Subject: "human-1", Method: core.MethodSSH, Human: true},
		},
	}

	for _, caller := range refusedCallers {
		ctx := core.WithIdentity(context.Background(), caller.id)
		for _, tok := range []string{wsToken, bogusToken} {
			if _, err := s.PreviewInvite(ctx, tok); !errors.Is(err, core.ErrForbidden) || codedErrorCode(err) == InviteErrorInvalid {
				t.Errorf("%s PreviewInvite(%s) = %v (code=%q), want bare ErrForbidden before token lookup", caller.name, tok, err, codedErrorCode(err))
			}
			if _, err := s.AcceptInvite(ctx, InviteRef{Token: tok}); !errors.Is(err, core.ErrForbidden) || codedErrorCode(err) == InviteErrorInvalid {
				t.Errorf("%s AcceptInvite(%s) = %v (code=%q), want bare ErrForbidden before token lookup", caller.name, tok, err, codedErrorCode(err))
			}
		}
		for _, tok := range []string{orgToken, bogusToken} {
			if _, err := s.PreviewOrganizationInvite(ctx, tok); !errors.Is(err, core.ErrForbidden) || codedErrorCode(err) == InviteErrorInvalid {
				t.Errorf("%s PreviewOrganizationInvite(%s) = %v (code=%q), want bare ErrForbidden before token lookup", caller.name, tok, err, codedErrorCode(err))
			}
			if _, err := s.AcceptOrganizationInvite(ctx, InviteRef{Token: tok}); !errors.Is(err, core.ErrForbidden) || codedErrorCode(err) == InviteErrorInvalid {
				t.Errorf("%s AcceptOrganizationInvite(%s) = %v (code=%q), want bare ErrForbidden before token lookup", caller.name, tok, err, codedErrorCode(err))
			}
		}
	}

	if st.storeCalls != 0 {
		t.Fatalf("refused callers reached the store %d time(s), want 0", st.storeCalls)
	}
	if st.invites["inv-ws-1"].AcceptedAt != nil || st.orgInvites["inv-org-1"].AcceptedAt != nil {
		t.Fatal("refused caller mutated invite acceptance state")
	}
	if _, seated := st.members["key-client-uuid"]; seated {
		t.Fatal("API key was seated in tenant_members")
	}
	if _, seated := st.orgMembers["key-client-uuid"]; seated {
		t.Fatal("API key was seated in organization_members")
	}
	if len(g.granted) != 0 || len(orgTuples.writes) != 0 {
		t.Fatalf("refused caller wrote OpenFGA tuples: workspace=%v org=%v", g.granted, orgTuples.writes)
	}

	// Platform client with bex.read previews both invites cleanly.
	mobileRead := core.WithIdentity(context.Background(), core.Identity{
		Subject: "mobile-user", ClientID: "bex-mobile", Method: core.MethodOAuth2,
		Human: true, PlatformClient: true, CanonicalScopes: core.ScopeRead,
	})
	if prev, err := s.PreviewInvite(mobileRead, wsToken2); err != nil || prev.WorkspaceID != "tea-1" || prev.AlreadyMember {
		t.Fatalf("platform client PreviewInvite = %+v, %v", prev, err)
	}
	if prev, err := s.PreviewOrganizationInvite(mobileRead, orgToken); err != nil || prev.OrganizationID != "org-1" || prev.AlreadyMember {
		t.Fatalf("platform client PreviewOrganizationInvite = %+v, %v", prev, err)
	}

	// Platform client with bex.read + bex.write redeems workspace invite cleanly.
	mobileWrite := core.WithIdentity(context.Background(), core.Identity{
		Subject: "mobile-user", ClientID: "bex-mobile", Method: core.MethodOAuth2,
		Human: true, PlatformClient: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
	if acc, err := s.AcceptInvite(mobileWrite, InviteRef{Token: wsToken2}); err != nil || acc.WorkspaceID != "tea-1" || acc.Role != "VIEWER" {
		t.Fatalf("platform client AcceptInvite = %+v, %v", acc, err)
	}

	// Direct human Kratos session previews and redeems both workspace and org invites cleanly.
	sessionCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "human-invitee", Method: core.MethodSession, Human: true,
		Email: "invitee@example.com", EmailVerified: true,
	})
	if prev, err := s.PreviewInvite(sessionCtx, wsToken); err != nil || prev.WorkspaceID != "tea-1" {
		t.Fatalf("session PreviewInvite = %+v, %v", prev, err)
	}
	if acc, err := s.AcceptInvite(sessionCtx, InviteRef{Token: wsToken}); err != nil || acc.WorkspaceID != "tea-1" || acc.Role != "DEVELOPER" {
		t.Fatalf("session AcceptInvite = %+v, %v", acc, err)
	}
	if prev, err := s.PreviewOrganizationInvite(sessionCtx, orgToken); err != nil || prev.OrganizationID != "org-1" {
		t.Fatalf("session PreviewOrganizationInvite = %+v, %v", prev, err)
	}
	if acc, err := s.AcceptOrganizationInvite(sessionCtx, InviteRef{Token: orgToken}); err != nil || acc.OrganizationID != "org-1" || !acc.Joined {
		t.Fatalf("session AcceptOrganizationInvite = %+v, %v", acc, err)
	}
}
