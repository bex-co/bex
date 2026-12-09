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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

// failingMFAIdentities is Kratos down for the enrollment read alone.
type failingMFAIdentities struct{ fakeIdentities }

func (failingMFAIdentities) MFAEnrolled(context.Context, string) (bool, bool, error) {
	return false, false, errors.New("kratos down")
}

// account_two_factor_test.go pins the account settings explanation
// (w7/m877, docs/ADR012-auth.md §9a) to the enforcement gate: every workspace
// accountTwoFactorRequirements names is one the gate actually blocks an
// unenrolled caller in, enrolled mirrors the gate's own enrollment answer,
// and a lookup that cannot answer fails the read instead of answering empty.

// fakeStore.TwoFactorRequirementNames mirrors PGStore's workspace leg: the
// fake store has no organizations, so the org leg is empty here (the PG test
// pins that leg). Production kinds are CHECK-constrained to user/machine, so
// the SQL's kind = 'user' is the fake's Kind == MemberKindUser.
func (f *fakeStore) TwoFactorRequirementNames(_ context.Context, subject string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for id, t := range f.tenants {
		if !t.RequireTwoFactor {
			continue
		}
		for _, m := range f.members[id] {
			if m.Subject == subject && m.Kind == store.MemberKindUser {
				out = append(out, t.Label())
			}
		}
	}
	return slices.Sorted(slices.Values(out)), nil
}

// TestAccountTwoFactorRequirements_AgreesWithTheGate runs the explanation
// against the real twofactor.Gate over the same fake Kratos answers, never a
// stubbed verdict: a requiring workspace is named exactly when the gate
// refuses the unenrolled caller there, and enrolled is exactly the gate's
// enrollment answer for both callers.
func TestAccountTwoFactorRequirements_AgreesWithTheGate(t *testing.T) {
	f := newTwoFactorFixture(t)
	// Production member rows always carry a kind; the fixture's creation row
	// does not, so set it the way the store would.
	f.store.members[f.workspace] = []store.TenantMember{
		{TenantID: f.workspace, Subject: "admin-1", Role: "admin", Kind: store.MemberKindUser},
		{TenantID: f.workspace, Subject: "admin-2", Role: "admin", Kind: store.MemberKindUser},
	}
	if _, _, err := f.store.SetTenantRequireTwoFactor(context.Background(), f.workspace, true); err != nil {
		t.Fatal(err)
	}
	gate := twofactor.New(twofactor.Config{Settings: storeSettings{f.store}, Enrollment: f.identities})
	// The test writes the store directly instead of through the setting
	// mutation, so it invalidates the way that mutation does; other replicas
	// converge within the gate's TTL.
	gate.Invalidate(f.workspace)

	seen := map[string]bool{}
	for _, tc := range []struct {
		subject      string
		wantEnrolled bool
	}{
		{"admin-1", true},
		{"admin-2", false},
	} {
		view, err := f.svc.accountTwoFactorRequirements(ctxAs(tc.subject))
		if err != nil {
			t.Fatalf("%s: requirements = %v", tc.subject, err)
		}
		seen[tc.subject] = true
		if view.Enrolled != tc.wantEnrolled {
			t.Errorf("%s: enrolled = %v, want %v", tc.subject, view.Enrolled, tc.wantEnrolled)
		}
		if !slices.Equal(view.RequiredBy, []string{"acme"}) {
			t.Errorf("%s: requiredBy = %v, want [acme]", tc.subject, view.RequiredBy)
		}
		gateErr := gate.Check(context.Background(), f.workspace,
			core.Identity{Subject: tc.subject, Method: core.MethodSession})
		if tc.wantEnrolled && gateErr != nil {
			t.Errorf("%s: gate refuses an enrolled caller: %v", tc.subject, gateErr)
		}
		if !tc.wantEnrolled && !isCoded(gateErr, core.ErrForbidden, core.CodeWorkspaceTwoFactorRequired) {
			t.Errorf("%s: gate = %v, want the 2FA refusal the explanation names", tc.subject, gateErr)
		}
	}

	// The requirement off names nothing and the gate lets both callers pass.
	if _, _, err := f.store.SetTenantRequireTwoFactor(context.Background(), f.workspace, false); err != nil {
		t.Fatal(err)
	}
	gate.Invalidate(f.workspace)
	for _, subject := range []string{"admin-1", "admin-2"} {
		view, err := f.svc.accountTwoFactorRequirements(ctxAs(subject))
		if err != nil {
			t.Fatalf("%s: requirements = %v", subject, err)
		}
		seen[subject+"-off"] = true
		if len(view.RequiredBy) != 0 {
			t.Errorf("%s: requiredBy = %v, want none", subject, view.RequiredBy)
		}
		if err := gate.Check(context.Background(), f.workspace,
			core.Identity{Subject: subject, Method: core.MethodSession}); err != nil {
			t.Errorf("%s: gate refuses with nothing required: %v", subject, err)
		}
	}

	for name := range seen {
		if !seen[name] {
			t.Fatalf("branch %s never ran", name)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("ran %d explanation-vs-gate cells, want 4", len(seen))
	}
}

// TestAccountTwoFactorRequirements_RefusesMachinesAndFailsClosed runs the
// read's guard ordering: a machine caller is refused before any lookup, and
// Kratos down fails the read instead of answering an empty explanation.
func TestAccountTwoFactorRequirements_RefusesMachinesAndFailsClosed(t *testing.T) {
	f := newTwoFactorFixture(t)
	f.store.members[f.workspace] = []store.TenantMember{
		{TenantID: f.workspace, Subject: "admin-1", Role: "admin", Kind: store.MemberKindUser},
	}
	if _, _, err := f.store.SetTenantRequireTwoFactor(context.Background(), f.workspace, true); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.accountTwoFactorRequirements(ctxAsMachine("bot")); err != core.ErrForbidden {
		t.Errorf("machine caller = %v, want ErrForbidden", err)
	}

	f.svc.Identities = failingMFAIdentities{f.identities}
	if _, err := f.svc.accountTwoFactorRequirements(ctxAs("admin-1")); err != core.ErrAuthzUnavailable {
		t.Errorf("kratos down = %v, want ErrAuthzUnavailable, never an empty list", err)
	}
}
