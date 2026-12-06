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
)

// organization_login_methods_pg_test.go covers the org's allowed login
// methods (w1/m792, docs/ADR012-auth.md §9c; Render's
// updateOrgAllowedLoginMethods): the Owner's setter with its validation,
// no-op, lock-out guard, plan, audit and cache rules, over real Postgres and
// the real twofactor.Gate (orgLoginFixture).

func TestSetOrganizationLoginMethods_EachSetIsWrittenReadBackAndAudited(t *testing.T) {
	f := newOrgLoginFixture(t)
	ctx := asPassword(f.owner)
	// Signed in with a password, the Owner can require pwd alone and pwd or
	// Google; signed in with Google (with the account of their email), Google
	// alone.
	steps := []struct {
		ctx      context.Context
		names    []string
		want     []string
		from, to string
	}{
		{ctx, []string{"pwd"}, []string{"pwd"}, "", "pwd"},
		{ctx, []string{"pwd", "google", "pwd"}, []string{"google", "pwd"}, "pwd", "google,pwd"},
		{asGoogle(f.owner), []string{"google"}, []string{"google"}, "google,pwd", "google"},
		// Google alone now holds the org's own pages too: only a Google
		// sign-in reaches its settings.
		{asGoogle(f.owner), nil, []string{}, "google", ""},
	}
	for i, step := range steps {
		f.changed = nil
		o, err := f.svc.SetOrganizationLoginMethods(step.ctx, f.org.ID, step.names)
		if err != nil || !slices.Equal(o.AllowedLoginMethods, step.want) || o.RequireGoogleLogin != slices.Equal(step.want, []string{"google"}) {
			t.Fatalf("set %v = %+v, %v; want %v", step.names, o, err, step.want)
		}
		stored, err := f.pg.GetOrganization(context.Background(), f.org.ID)
		if err != nil || !slices.Equal(stored.LoginMethods.Strings(), step.want) {
			t.Fatalf("stored after %v = %v, %v", step.names, stored.LoginMethods.Strings(), err)
		}
		rows := f.audit.orgRows(core.AuditVerbOrgSetAllowedLoginMethods)
		if len(rows) != i+1 {
			t.Fatalf("after %v: %d rows, want %d", step.names, len(rows), i+1)
		}
		if r := rows[i]; r.Resource != core.OrganizationObject(f.org.ID) || r.LoginMethodsFrom == nil || *r.LoginMethodsFrom != step.from ||
			r.LoginMethodsTo == nil || *r.LoginMethodsTo != step.to {
			t.Fatalf("row %d = %+v, want from %q to %q on the org", i, r, step.from, step.to)
		}
		// This replica drops the org's cached setting and each workspace's.
		if want := []string{core.OrganizationObject(f.org.ID), f.primary, f.secondary}; !slices.Equal(f.changed, want) {
			t.Fatalf("after %v invalidated %v, want %v", step.names, f.changed, want)
		}
		// A set the org already allows, in another order, writes nothing.
		f.changed = nil
		reordered := slices.Clone(step.want)
		slices.Reverse(reordered)
		if _, err := f.svc.SetOrganizationLoginMethods(step.ctx, f.org.ID, reordered); err != nil {
			t.Fatalf("set %v again = %v", reordered, err)
		}
		if rows := f.audit.orgRows(core.AuditVerbOrgSetAllowedLoginMethods); len(rows) != i+1 || len(f.changed) != 0 {
			t.Fatalf("a no-op recorded %d rows and invalidated %v", len(rows), f.changed)
		}
	}
	// Each person in the org reads the set.
	if _, err := f.svc.SetOrganizationLoginMethods(ctx, f.org.ID, []string{"pwd"}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{f.member, f.guest} {
		o, err := f.svc.GetOrganization(asGoogle(who), f.org.ID)
		if err != nil || !slices.Equal(o.AllowedLoginMethods, []string{"pwd"}) || o.RequireGoogleLogin {
			t.Fatalf("%s reading the org = %+v, %v", who, o, err)
		}
	}
}

func TestSetOrganizationLoginMethods_RefusesWhatBexDoesNotOffer(t *testing.T) {
	f := newOrgLoginFixture(t)
	for _, names := range [][]string{{"saml-sso"}, {"google", "github"}, {"Google"}} {
		_, err := f.svc.SetOrganizationLoginMethods(asGoogle(f.owner), f.org.ID, names)
		if !isCoded(err, core.ErrBadRequest, core.CodeInvalidLoginMethod) {
			t.Fatalf("set %v = %v, want 400 %s", names, err, core.CodeInvalidLoginMethod)
		}
	}
	if o, _ := f.pg.GetOrganization(context.Background(), f.org.ID); o.LoginMethods != 0 {
		t.Fatalf("a refused set changed the org: %v", o.LoginMethods.Strings())
	}
}

func TestSetOrganizationLoginMethods_OnlyAnOwnerMayChangeIt(t *testing.T) {
	f := newOrgLoginFixture(t)
	for _, who := range []string{f.member, f.wsAdmin, f.guest} {
		for _, names := range [][]string{{"pwd"}, {"google"}, {}} {
			if _, err := f.svc.SetOrganizationLoginMethods(asPassword(who), f.org.ID, names); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("%s setting %v = %v, want forbidden", who, names, err)
			}
		}
	}
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword("ol-stranger"), f.org.ID, []string{"pwd"}); !isCoded(err, core.ErrForbidden, core.CodeOrganizationNotFound) {
		t.Fatalf("a stranger = %v, want ORGANIZATION_NOT_FOUND", err)
	}
	if rows := f.audit.orgRows(core.AuditVerbOrgSetAllowedLoginMethods); len(rows) != 0 {
		t.Fatalf("a refused change recorded an allowed row: %+v", rows)
	}
}

// The lock-out guard: an Owner cannot require a set their own sign-in is not
// in. Google alone keeps WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN; a set
// with pwd answers WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN naming the org
// and the set. Clearing the set is never refused.
func TestSetOrganizationLoginMethods_AnOwnerCannotLockThemselvesOut(t *testing.T) {
	f := newOrgLoginFixture(t)
	for _, tc := range []struct {
		ctx   context.Context
		names []string
		code  string // "" = allowed
	}{
		{asPassword(f.owner), []string{"google"}, core.CodeWorkspaceGoogleLoginAdminNotSignedIn},
		{asGoogle(f.owner), []string{"pwd"}, core.CodeWorkspaceLoginMethodAdminNotSignedIn},
		{asGoogle(f.owner2), []string{"google"}, core.CodeWorkspaceGoogleLoginAdminNotSignedIn}, // Google, not their email's
		{asGoogle(f.owner2), []string{"google", "pwd"}, core.CodeWorkspaceLoginMethodAdminNotSignedIn},
		{core.WithIdentity(context.Background(), core.Identity{Subject: f.owner, Method: core.MethodSession, Human: true, SignIn: core.SignInGitHub}),
			[]string{"google", "pwd"}, core.CodeWorkspaceLoginMethodAdminNotSignedIn},
		{asGoogle(f.owner), []string{"google", "pwd"}, ""},
		{asPassword(f.owner2), []string{"google", "pwd"}, ""},
		{asPassword(f.owner2), []string{"pwd"}, ""},
		// Under pwd alone only a password sign-in reaches the org's settings.
		{asPassword(f.owner2), []string{}, ""},
	} {
		_, err := f.svc.SetOrganizationLoginMethods(tc.ctx, f.org.ID, tc.names)
		if tc.code == "" {
			if err != nil {
				t.Fatalf("set %v = %v, want allowed", tc.names, err)
			}
			continue
		}
		var coded *core.CodedError
		if !isCoded(err, core.ErrConflict, tc.code) || !errors.As(err, &coded) || coded.Params["organizationId"] != f.org.ID {
			t.Fatalf("set %v = %v, want 409 %s naming the org", tc.names, err, tc.code)
		}
		if tc.code == core.CodeWorkspaceLoginMethodAdminNotSignedIn {
			want, _ := core.ParseLoginMethods(tc.names)
			if got, _ := coded.Params["allowedLoginMethods"].([]string); !slices.Equal(got, want.Strings()) {
				t.Fatalf("set %v: allowedLoginMethods = %v", tc.names, coded.Params["allowedLoginMethods"])
			}
		}
	}
	// Without the gate nothing can be checked, so nothing can be required.
	f.svc.GoogleLogin = nil
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, []string{"pwd"}); !isCoded(err, core.ErrConflict, core.CodeWorkspaceLoginMethodUnavailable) {
		t.Fatalf("pwd with no gate = %v", err)
	}
	if _, err := f.svc.SetOrganizationLoginMethods(asGoogle(f.owner), f.org.ID, []string{"google"}); !isCoded(err, core.ErrConflict, core.CodeWorkspaceGoogleLoginUnavailable) {
		t.Fatalf("Google with no gate = %v", err)
	}
}

// A non-empty set needs a plan that allows login enforcement, as the Google
// requirement did; clearing it does not.
func TestSetOrganizationLoginMethods_NeedsThePlan(t *testing.T) {
	f := newOrgLoginFixture(t)
	if _, err := f.pg.Pool.Exec(context.Background(), `UPDATE tenants SET plan = $2 WHERE id = $1`, f.primary, store.PlanHobby); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, []string{"pwd"}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("pwd on a plan without login enforcement = %v, want the plan refusal", err)
	}
}

// The gate then holds the org's workspaces and its own objects to the set
// written through the setter, naming the org and its methods.
func TestOrganizationLoginMethodsBindEveryOrgWorkspaceAndTheOrg(t *testing.T) {
	f := newOrgLoginFixture(t)
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, []string{"pwd"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	google := core.Identity{Subject: f.member, Method: core.MethodSession, Human: true, SignIn: core.SignInGoogle}
	password := core.Identity{Subject: f.member, Method: core.MethodSession, Human: true, SignIn: core.SignInPassword}
	for _, ws := range []string{f.primary, f.secondary} {
		err := f.gate.Check(ctx, ws, google)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.CodeWorkspaceLoginMethodRequired || coded.Params["organizationId"] != f.org.ID || coded.Params["workspaceId"] != ws {
			t.Fatalf("a Google sign-in in %s = %v, want 403 %s naming the org", ws, err, core.CodeWorkspaceLoginMethodRequired)
		}
		if err := f.gate.Check(ctx, ws, password); err != nil {
			t.Fatalf("a password sign-in in %s = %v", ws, err)
		}
	}
	if err := f.gate.Check(ctx, f.standalone, google); err != nil {
		t.Fatalf("the Member's standalone workspace = %v, want untouched", err)
	}
	if err := f.gate.CheckOrganization(ctx, f.org.ID, google); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a Google sign-in on the org's own objects = %v, want refused", err)
	}
	// Clearing the set lets them back in at once on this replica.
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.gate.Check(ctx, f.secondary, google); err != nil {
		t.Fatalf("after clearing = %v, want allowed at once", err)
	}
}

// bex's alias before the set: enabled requires Google alone; disabled allows
// any method only when Google alone was required, and leaves a set with pwd,
// which does not require Google alone, as it is.
func TestSetOrganizationRequireGoogleLogin_IsGoogleAloneOverTheSet(t *testing.T) {
	f := newOrgLoginFixture(t)
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, []string{"pwd"}); err != nil {
		t.Fatal(err)
	}
	o, err := f.svc.SetOrganizationRequireGoogleLogin(asPassword(f.owner), f.org.ID, false)
	if err != nil || !slices.Equal(o.AllowedLoginMethods, []string{"pwd"}) {
		t.Fatalf("disable over [pwd] = %+v, %v; want [pwd] kept", o, err)
	}
	if _, err := f.svc.SetOrganizationLoginMethods(asPassword(f.owner), f.org.ID, []string{"pwd", "google"}); err != nil {
		t.Fatal(err)
	}
	if o, err := f.svc.SetOrganizationRequireGoogleLogin(asGoogle(f.owner), f.org.ID, true); err != nil || !o.RequireGoogleLogin {
		t.Fatalf("enable = %+v, %v; want Google alone", o, err)
	}
	if o, err := f.svc.SetOrganizationRequireGoogleLogin(asGoogle(f.owner), f.org.ID, false); err != nil || len(o.AllowedLoginMethods) != 0 {
		t.Fatalf("disable over [google] = %+v, %v; want any method", o, err)
	}
}
