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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// organization_downgrade_test.go covers how a blocked org downgrade names
// people (w7/087): by email, and on a plan with a member cap, everyone the
// plan cannot seat. TestOrganizationDowngradeNamesPeopleE2E walks the same
// rules through GraphQL on a real Postgres.

func TestUnseatedKeepsTheCallerThenAdmins(t *testing.T) {
	members := []store.TenantMember{
		{Subject: "viewer", Role: "viewer"},
		{Subject: "other-admin", Role: "admin"},
		{Subject: "caller", Role: "admin"},
		{Subject: "developer", Role: "developer"},
	}
	invites := []store.Invite{{Email: "a@example.com"}, {Email: "b@example.com"}}
	subjects := func(ms []store.TenantMember) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.Subject)
		}
		return out
	}
	emails := func(invs []store.Invite) []string {
		var out []string
		for _, inv := range invs {
			out = append(out, inv.Email)
		}
		return out
	}
	for _, tc := range []struct {
		name         string
		limit        int
		caller       string
		wantMembers  []string
		wantInvitees []string
	}{
		// Hobby: the caller keeps the one seat; everyone else is over it, in
		// the order they joined, and so is every pending invite.
		{"hobby", 1, "caller", []string{"viewer", "other-admin", "developer"}, []string{"a@example.com", "b@example.com"}},
		// A caller who is no member (a platform operator) leaves the seat to
		// the first admin who joined.
		{"caller not a member", 1, "operator", []string{"viewer", "caller", "developer"}, []string{"a@example.com", "b@example.com"}},
		{"two seats", 2, "caller", []string{"viewer", "developer"}, []string{"a@example.com", "b@example.com"}},
		// Seats the members leave over go to the invites, oldest first.
		{"seats left for one invite", 5, "caller", nil, []string{"b@example.com"}},
		{"room for everyone", 6, "caller", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			over, overInvites := unseated(members, invites, tc.limit, tc.caller)
			if got := subjects(over); !slices.Equal(got, tc.wantMembers) {
				t.Errorf("members over the limit = %v, want %v", got, tc.wantMembers)
			}
			if got := emails(overInvites); !slices.Equal(got, tc.wantInvitees) {
				t.Errorf("invites over the limit = %v, want %v", got, tc.wantInvitees)
			}
		})
	}
}

func TestMemberRolesNamesByEmailElseSubject(t *testing.T) {
	s := &Service{Identities: fakeIdentities{"sub-1": {Email: "vic@example.com"}}}
	members := []store.TenantMember{{Subject: "sub-1", Role: "viewer"}, {Subject: "sub-unknown", Role: "billing"}}
	want := []string{"vic@example.com:viewer", "sub-unknown:billing"}
	if got := s.memberRoles(context.Background(), members); !slices.Equal(got, want) {
		t.Fatalf("memberRoles = %v, want %v", got, want)
	}
	// No IdP wired: every member by subject.
	if got := (&Service{}).memberRoles(context.Background(), members); !slices.Equal(got, []string{"sub-1:viewer", "sub-unknown:billing"}) {
		t.Fatalf("memberRoles with no IdP = %v", got)
	}
}

// downgradeOrgFakeStore extends fakeStore with the OrganizationStore +
// twofactor.Settings methods needed to test org plan changes, dissolution gate
// invalidation, and inbound IP rule preconditions offline.
type downgradeOrgFakeStore struct {
	*fakeStore
	OrganizationStore
	orgs       map[string]store.Organization
	orgMembers map[string][]store.OrganizationMember
}

func newDowngradeOrgFakeStore() *downgradeOrgFakeStore {
	return &downgradeOrgFakeStore{
		fakeStore:  newFakeStore(),
		orgs:       map[string]store.Organization{},
		orgMembers: map[string][]store.OrganizationMember{},
	}
}

func (f *downgradeOrgFakeStore) GetOrganization(_ context.Context, id string) (store.Organization, error) {
	o, ok := f.orgs[id]
	if !ok {
		return store.Organization{}, store.ErrNotFound
	}
	return o, nil
}

func (f *downgradeOrgFakeStore) ListOrganizationWorkspaces(_ context.Context, orgID string) ([]store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Tenant
	for _, t := range f.tenants {
		if t.OrganizationID == orgID {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b store.Tenant) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		default:
			return 0
		}
	})
	return out, nil
}

func (f *downgradeOrgFakeStore) ListOrganizationMembers(_ context.Context, orgID string) ([]store.OrganizationMember, error) {
	return slices.Clone(f.orgMembers[orgID]), nil
}

func (f *downgradeOrgFakeStore) ListWorkspaceEnvironments(_ context.Context, _ string) ([]store.Environment, error) {
	return nil, nil
}

func (f *downgradeOrgFakeStore) ChangeOrganizationPlan(ctx context.Context, orgID, plan string) ([]store.Tenant, error) {
	o, ok := f.orgs[orgID]
	if !ok {
		return nil, store.ErrNotFound
	}
	o.Plan = plan
	f.orgs[orgID] = o
	ws, _ := f.ListOrganizationWorkspaces(ctx, orgID)
	out := make([]store.Tenant, 0, len(ws))
	for _, w := range ws {
		nt, err := f.UpdateTenantPlan(ctx, w.ID, plan)
		if err != nil {
			return nil, err
		}
		out = append(out, nt)
	}
	return out, nil
}

func (f *downgradeOrgFakeStore) DissolveOrganization(ctx context.Context, orgID, plan string) (store.Tenant, error) {
	o, ok := f.orgs[orgID]
	if !ok {
		return store.Tenant{}, store.ErrNotFound
	}
	ws, _ := f.ListOrganizationWorkspaces(ctx, orgID)
	if len(ws) > 1 {
		return store.Tenant{}, store.ErrOrganizationHasWorkspaces
	}
	delete(f.orgs, orgID)
	delete(f.orgMembers, orgID)
	nt, err := f.UpdateTenantPlan(ctx, o.PrimaryWorkspaceID, plan)
	if err != nil {
		return store.Tenant{}, err
	}
	nt.OrganizationID = ""
	f.mu.Lock()
	f.tenants[nt.ID] = nt
	f.mu.Unlock()
	return nt, nil
}

func (f *downgradeOrgFakeStore) LoginRequirements(_ context.Context, workspaceID string) (core.LoginRequirements, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[workspaceID]
	if !ok {
		return core.LoginRequirements{}, store.ErrNotFound
	}
	req := core.LoginRequirements{TwoFactor: t.RequireTwoFactor, GoogleLogin: t.RequireGoogleLogin}
	if t.OrganizationID != "" {
		if o, exists := f.orgs[t.OrganizationID]; exists {
			req = req.WithOrganization(o.ID, o.Name, o.RequireTwoFactor, o.LoginMethods)
		}
	}
	return req, nil
}

func (f *downgradeOrgFakeStore) OrganizationLoginRequirements(_ context.Context, orgID string) (core.LoginRequirements, error) {
	o, ok := f.orgs[orgID]
	if !ok {
		return core.LoginRequirements{}, nil
	}
	var req core.LoginRequirements
	return req.WithOrganization(o.ID, o.Name, o.RequireTwoFactor, o.LoginMethods), nil
}

func seedOrgForDowngrade(t *testing.T, st *downgradeOrgFakeStore, svc *Service, plan string, extraSecondaries ...string) (store.Organization, WorkspaceView, []WorkspaceView) {
	t.Helper()
	createPlan := plan
	if createPlan == store.PlanEnterprise {
		createPlan = store.PlanScale
	}
	primary, err := svc.Create(ctxAs("user-a"), "acme", createPlan)
	if err != nil {
		t.Fatal(err)
	}
	o := store.Organization{
		ID:                 "org-1",
		Name:               "Acme Org",
		Plan:               plan,
		PrimaryWorkspaceID: primary.ID,
	}
	st.orgs[o.ID] = o
	ten := st.tenants[primary.ID]
	ten.Plan = plan
	ten.OrganizationID = o.ID
	st.tenants[primary.ID] = ten
	st.orgMembers[o.ID] = []store.OrganizationMember{{OrganizationID: o.ID, Subject: "user-a", Role: store.OrgRoleOwner}}

	var secondaries []WorkspaceView
	for _, name := range extraSecondaries {
		sec, err := svc.Create(ctxAs("user-a"), name, createPlan)
		if err != nil {
			t.Fatal(err)
		}
		sTen := st.tenants[sec.ID]
		sTen.Plan = plan
		sTen.OrganizationID = o.ID
		st.tenants[sec.ID] = sTen
		secondaries = append(secondaries, sec)
	}
	return o, primary, secondaries
}

// An org's plan is its Owners' to change, whichever way it moves and whatever
// credential asks: an Admin of the primary who is an org Member is refused, by
// session, bex CLI and API key, nothing changes, and the plan page is given that
// one reason. An Owner's credentials pass, and in an org with no Owner the
// primary's Admin's do.
func TestChangeOrganizationPlan_IsItsOwners(t *testing.T) {
	changes := []struct{ from, to string }{
		{store.PlanEnterprise, store.PlanScale},
		{store.PlanScale, store.PlanEnterprise},
		{store.PlanScale, store.PlanPro},
	}
	credentials := map[string]func(subject string) context.Context{
		"session": ctxAs,
		"bex CLI": asPlatformClient,
		"API key": func(subject string) context.Context { return ctxAsMachine("key-" + subject) },
	}
	fixture := func(t *testing.T, from string, owners ...string) (*downgradeOrgFakeStore, *Service, store.Organization, string) {
		t.Helper()
		st := newDowngradeOrgFakeStore()
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		svc.EnterpriseEntitlement = &subjectEntitlement{allowedSubjects: map[string]bool{"user-a": true, "user-b": true}}
		o, primary, _ := seedOrgForDowngrade(t, st, svc, from)
		st.members[primary.ID] = append(st.members[primary.ID], store.TenantMember{TenantID: primary.ID, Subject: "user-b", Role: "admin"})
		st.orgMembers[o.ID] = nil
		for _, subject := range []string{"user-a", "user-b"} {
			bindAPIKey(svc.Base, st.fakeStore, primary.ID, "key-"+subject, subject)
			role := store.OrgRoleMember
			if slices.Contains(owners, subject) {
				role = store.OrgRoleOwner
			}
			st.orgMembers[o.ID] = append(st.orgMembers[o.ID], store.OrganizationMember{OrganizationID: o.ID, Subject: subject, Role: role})
		}
		return st, svc, o, primary.ID
	}
	for _, change := range changes {
		for credential, as := range credentials {
			t.Run(change.from+" to "+change.to+" by "+credential, func(t *testing.T) {
				st, svc, o, primary := fixture(t, change.from, "user-a")
				members := len(st.orgMembers[o.ID])

				if _, err := svc.ChangePlan(as("user-b"), primary, change.to); !isCoded(err, core.ErrForbidden, core.CodeOrganizationPlanOwnerRequired) {
					t.Fatalf("a Member's change = %v, want %s", err, core.CodeOrganizationPlanOwnerRequired)
				}
				if got, ok := st.orgs[o.ID]; !ok || got != o || len(st.orgMembers[o.ID]) != members || st.tenants[primary].Plan != change.from {
					t.Fatalf("a refused change left the org at %+v (there: %v), its primary on %s", got, ok, st.tenants[primary].Plan)
				}
				blockers, err := svc.PlanChangeBlockers(as("user-b"), primary, change.to)
				if err != nil || len(blockers) != 1 || blockers[0].Kind != core.PreconditionOrganizationOwner || blockers[0].Items == nil {
					t.Fatalf("a Member's blockers = %+v, %v, want %s alone", blockers, err, core.PreconditionOrganizationOwner)
				}

				if blockers, err := svc.PlanChangeBlockers(as("user-a"), primary, change.to); err != nil || len(blockers) != 0 {
					t.Fatalf("the Owner's blockers = %+v, %v, want none", blockers, err)
				}
				if got, err := svc.ChangePlan(as("user-a"), primary, change.to); err != nil || got.Plan != change.to {
					t.Fatalf("the Owner's change = %q, %v, want %s", got.Plan, err, change.to)
				}
			})
			t.Run(change.from+" to "+change.to+" with no Owner by "+credential, func(t *testing.T) {
				_, svc, _, primary := fixture(t, change.from)
				if blockers, err := svc.PlanChangeBlockers(as("user-b"), primary, change.to); err != nil || len(blockers) != 0 {
					t.Fatalf("the Admin's blockers = %+v, %v, want none", blockers, err)
				}
				if got, err := svc.ChangePlan(as("user-b"), primary, change.to); err != nil || got.Plan != change.to {
					t.Fatalf("the Admin's change = %q, %v, want %s", got.Plan, err, change.to)
				}
			})
		}
	}
}

// An org's primary is downgraded, never deleted, by any person: alone or with
// secondaries, the answer says to downgrade first and the org stands. The
// operators' delete still takes a lone one down, and a deleted account's own
// workspace still goes with it.
func TestDelete_RefusesAnOrganizationsPrimary(t *testing.T) {
	fixture := func(t *testing.T, secondaries ...string) (*downgradeOrgFakeStore, *Service, store.Organization, []WorkspaceView) {
		t.Helper()
		st := newDowngradeOrgFakeStore()
		svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
		o, primary, extra := seedOrgForDowngrade(t, st, svc, store.PlanScale, secondaries...)
		return st, svc, o, append([]WorkspaceView{primary}, extra...)
	}
	for name, secondaries := range map[string][]string{"alone": nil, "with a secondary": {"beta"}} {
		t.Run(name, func(t *testing.T) {
			st, svc, o, ws := fixture(t, secondaries...)
			err := svc.Delete(ctxAs("user-a"), ws[0].ID, DeleteConfirmation("acme"))
			if !isCoded(err, core.ErrConflict, core.CodeOrganizationPrimaryDelete) || !strings.Contains(err.Error(), "downgrade it to Pro or Hobby first") {
				t.Fatalf("deleting the primary = %v, want %s naming the downgrade", err, core.CodeOrganizationPrimaryDelete)
			}
			if got, ok := st.orgs[o.ID]; !ok || got != o || len(st.tenants) != len(ws) || len(svc.Revoker.(*fakeRevoker).revoked) != 0 {
				t.Fatalf("a refused delete left the org at %+v (there: %v) and %d workspaces, revoked %v", got, ok, len(st.tenants), svc.Revoker.(*fakeRevoker).revoked)
			}
		})
	}
	t.Run("a secondary is still deleted", func(t *testing.T) {
		st, svc, _, ws := fixture(t, "beta")
		if err := svc.Delete(ctxAs("user-a"), ws[1].ID, DeleteConfirmation("beta")); err != nil {
			t.Fatal(err)
		}
		if _, ok := st.tenants[ws[1].ID]; ok {
			t.Fatal("the secondary survived its delete")
		}
	})
	operatorDelete := func(svc *Service, primary string) int {
		body := `{"workspace":"` + primary + `","confirmation":"` + DeleteConfirmation("acme") + `"}`
		return postOperatorDelete(OperatorDeleteHandler(svc, "cp-token"), "cp-token", body)
	}
	t.Run("the operators' delete", func(t *testing.T) {
		st, svc, _, ws := fixture(t)
		if got := operatorDelete(svc, ws[0].ID); got != http.StatusNoContent {
			t.Fatalf("status %d, want 204", got)
		}
		if _, ok := st.tenants[ws[0].ID]; ok {
			t.Fatal("the primary survived the operators' delete")
		}
	})
	t.Run("the operators' delete with a secondary", func(t *testing.T) {
		st, svc, _, ws := fixture(t, "beta")
		if got := operatorDelete(svc, ws[0].ID); got != http.StatusConflict || len(st.tenants) != len(ws) {
			t.Fatalf("status %d with %d workspaces left, want 409 and both", got, len(st.tenants))
		}
	})
	t.Run("a deleted account's own workspace", func(t *testing.T) {
		st, svc, _, ws := fixture(t)
		if err := (AccountTeardown{Service: svc}).Delete(context.Background(), ws[0].ID); err != nil {
			t.Fatal(err)
		}
		if _, ok := st.tenants[ws[0].ID]; ok {
			t.Fatal("the workspace survived its only person's account deletion")
		}
	})
}

func TestChangeOrganizationPlan_EnterpriseToScaleSkipsBillingAndPaymentGates(t *testing.T) {
	for _, gate := range []string{"dunning", "payment"} {
		t.Run("enterprise to scale/"+gate, func(t *testing.T) {
			st := newDowngradeOrgFakeStore()
			svc := allowSvc(st, &fakeGranter{}, nil, nil)
			_, primary, secondaries := seedOrgForDowngrade(t, st, svc, store.PlanEnterprise, "beta")
			if gate == "dunning" {
				svc.Billing = rejectingBillingGate{}
			} else {
				svc.Payment = rejectingPaymentGate{}
			}

			got, err := svc.ChangePlan(ctxAs("user-a"), primary.ID, store.PlanScale)
			if err != nil {
				t.Fatalf("enterprise -> scale under %s: %v", gate, err)
			}
			if got.Plan != store.PlanScale {
				t.Fatalf("primary plan = %q, want scale", got.Plan)
			}
			if row, _ := st.GetTenant(context.Background(), secondaries[0].ID); row.Plan != store.PlanScale {
				t.Fatalf("secondary plan = %q, want scale", row.Plan)
			}
		})
	}

	// Upward scale -> enterprise must still fail before any write when billing or payment rejects.
	for _, gate := range []struct {
		name string
		want error
	}{
		{"dunning", core.ErrBillingEnforced},
		{"payment", core.ErrPaymentRequired},
	} {
		t.Run("scale to enterprise/"+gate.name, func(t *testing.T) {
			st := newDowngradeOrgFakeStore()
			svc := allowSvc(st, &fakeGranter{}, nil, nil)
			svc.EnterpriseEntitlement = &subjectEntitlement{allowedSubjects: map[string]bool{"user-a": true}}
			o, primary, secondaries := seedOrgForDowngrade(t, st, svc, store.PlanScale, "beta")
			if gate.name == "dunning" {
				svc.Billing = rejectingBillingGate{}
			} else {
				svc.Payment = rejectingPaymentGate{}
			}

			if _, err := svc.ChangePlan(ctxAs("user-a"), primary.ID, store.PlanEnterprise); !errors.Is(err, gate.want) {
				t.Fatalf("scale -> enterprise under %s: got %v, want %v", gate.name, err, gate.want)
			}
			if st.orgs[o.ID].Plan != store.PlanScale {
				t.Fatalf("rejected upgrade changed org plan to %q", st.orgs[o.ID].Plan)
			}
			if row, _ := st.GetTenant(context.Background(), secondaries[0].ID); row.Plan != store.PlanScale {
				t.Fatalf("rejected upgrade changed secondary plan to %q", row.Plan)
			}
		})
	}
}

func TestDissolveOrganization_InvalidatesTwoFactorGateImmediately(t *testing.T) {
	for _, tc := range []struct {
		name         string
		targetPlan   string
		org2FA       bool
		orgMethods   core.LoginMethods
		wantRefusal  string
		callerSignIn core.SignIn
	}{
		{
			name:         "org 2FA cleared on Scale to Pro dissolution",
			targetPlan:   store.PlanPro,
			org2FA:       true,
			wantRefusal:  core.CodeWorkspaceTwoFactorRequired,
			callerSignIn: core.SignInGoogle,
		},
		{
			name:         "org Google login cleared on Scale to Hobby dissolution",
			targetPlan:   store.PlanHobby,
			orgMethods:   core.LoginMethodGoogle,
			wantRefusal:  core.CodeWorkspaceGoogleLoginRequired,
			callerSignIn: core.SignInPassword,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newDowngradeOrgFakeStore()
			now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
			identities := fakeIdentities{"user-a": {MFAEnabled: true}, "user-b": {}}
			gate := twofactor.New(twofactor.Config{
				Settings:   st,
				Enrollment: identities,
				Google:     googleAccounts{"user-a": true, "user-b": false},
				Now:        func() time.Time { return now },
			})
			var invalidated []string
			svc := allowSvc(st, &fakeGranter{}, nil, nil)
			svc.Base.TwoFactor = gate
			svc.TwoFactorChanged = func(key string) {
				invalidated = append(invalidated, key)
				gate.Invalidate(key)
			}

			o, primary, _ := seedOrgForDowngrade(t, st, svc, store.PlanScale)
			o.RequireTwoFactor = tc.org2FA
			o.LoginMethods = tc.orgMethods
			st.orgs[o.ID] = o

			// Warm both the workspace and org cache entries in twofactor.Gate.
			blockedID := core.Identity{Subject: "user-b", Method: core.MethodSession, Human: true, SignIn: tc.callerSignIn}
			if err := gate.Check(context.Background(), primary.ID, blockedID); !isCoded(err, core.ErrForbidden, tc.wantRefusal) {
				t.Fatalf("pre-dissolution gate.Check = %v, want %s", err, tc.wantRefusal)
			}
			if err := gate.CheckOrganization(context.Background(), o.ID, blockedID); !isCoded(err, core.ErrForbidden, tc.wantRefusal) {
				t.Fatalf("pre-dissolution gate.CheckOrganization = %v, want %s", err, tc.wantRefusal)
			}

			adminCtx := core.WithIdentity(context.Background(), core.Identity{
				Subject: "user-a", Method: core.MethodSession, Human: true, SignIn: core.SignInGoogle,
			})
			if _, err := svc.ChangePlan(adminCtx, primary.ID, tc.targetPlan); err != nil {
				t.Fatalf("ChangePlan dissolve: %v", err)
			}
			if !slices.Contains(invalidated, core.OrganizationObject(o.ID)) || !slices.Contains(invalidated, primary.ID) {
				t.Fatalf("invalidated = %v, want %s and %s", invalidated, core.OrganizationObject(o.ID), primary.ID)
			}
			// Without advancing the frozen clock, both the workspace and evicted org gate must unblock immediately.
			if err := gate.Check(context.Background(), primary.ID, blockedID); err != nil {
				t.Fatalf("post-dissolution gate.Check without clock advance = %v, want nil", err)
			}
			if err := gate.CheckOrganization(context.Background(), o.ID, blockedID); err != nil {
				t.Fatalf("post-dissolution gate.CheckOrganization without clock advance = %v, want nil", err)
			}
		})
	}
}

func TestInboundIPRules_CatchesLegacyEmptyTypeAndSkipsTerminatingApps(t *testing.T) {
	restrict := []string{"203.0.113.0/24"}
	appWith := func(wsID, name, svcType string, deleting bool) *appv1alpha1.App {
		a := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "srv-" + name,
				Namespace: wsID,
				Labels:    map[string]string{core.LabelTenant: wsID},
			},
			Spec: appv1alpha1.AppSpec{
				DisplayName: name,
				Type:        svcType,
				IPAllowList: restrict,
			},
		}
		if deleting {
			now := metav1.Now()
			a.DeletionTimestamp = &now
			a.Finalizers = []string{"bex.co/test"}
		}
		return a
	}

	t.Run("legacy empty spec.type blocks downgrade while non-routable and terminating apps are ignored", func(t *testing.T) {
		st := newDowngradeOrgFakeStore()
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		_, primary, _ := seedOrgForDowngrade(t, st, svc, store.PlanScale)
		objs := []runtime.Object{
			appWith(primary.ID, "legacy-web", "", false),
			appWith(primary.ID, "priv", appv1alpha1.TypePrivateService, false),
			appWith(primary.ID, "worker", appv1alpha1.TypeBackgroundWorker, false),
			appWith(primary.ID, "cron", appv1alpha1.TypeCronJob, false),
			appWith(primary.ID, "deleting-web", appv1alpha1.TypeWebService, true),
		}
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(objs...).Build()

		rules, err := svc.inboundIPRules(context.Background(), st, primary.ID)
		if err != nil {
			t.Fatalf("inboundIPRules: %v", err)
		}
		want := []string{"service:legacy-web"}
		if !slices.Equal(rules, want) {
			t.Fatalf("inboundIPRules = %v, want %v", rules, want)
		}

		blockers, err := svc.PlanChangeBlockers(ctxAs("user-a"), primary.ID, store.PlanPro)
		if err != nil {
			t.Fatalf("PlanChangeBlockers: %v", err)
		}
		if len(blockers) != 1 || blockers[0].Kind != core.PreconditionInboundIPRules || !slices.Equal(blockers[0].Items, want) {
			t.Fatalf("PlanChangeBlockers = %+v, want inbound_ip_rules %v", blockers, want)
		}

		_, err = svc.ChangePlan(ctxAs("user-a"), primary.ID, store.PlanPro)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.CodeOrganizationDowngradeBlocked {
			t.Fatalf("ChangePlan with legacy web IP rule: got %v, want %s", err, core.CodeOrganizationDowngradeBlocked)
		}
	})

	t.Run("terminating web_service alone does not block org downgrade", func(t *testing.T) {
		st := newDowngradeOrgFakeStore()
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		_, primary, _ := seedOrgForDowngrade(t, st, svc, store.PlanScale)
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(
			appWith(primary.ID, "deleting-web", appv1alpha1.TypeWebService, true),
		).Build()

		blockers, err := svc.PlanChangeBlockers(ctxAs("user-a"), primary.ID, store.PlanPro)
		if err != nil {
			t.Fatalf("PlanChangeBlockers: %v", err)
		}
		if len(blockers) != 0 {
			t.Fatalf("PlanChangeBlockers with terminating web = %+v, want empty", blockers)
		}
		got, err := svc.ChangePlan(ctxAs("user-a"), primary.ID, store.PlanPro)
		if err != nil {
			t.Fatalf("ChangePlan with terminating web: %v", err)
		}
		if got.Plan != store.PlanPro {
			t.Fatalf("plan = %q, want pro", got.Plan)
		}
	})
}
