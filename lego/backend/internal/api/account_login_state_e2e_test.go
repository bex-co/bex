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

package api

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// account_login_state_e2e_test.go walks w1/m755 the way bex-api serves it, on
// real Postgres and OpenFGA: Render's `user { otpEnabled }` and
// `session { hasGoogleLogin }`, which Workspace Settings asks before it offers
// to turn a login requirement on, answer the caller's own state from the
// setters' own lock-out guard, so each answer agrees with the setter: true
// where turning the requirement on is allowed, false where it is refused with
// the lock-out 409, and an error, never false, where the guard cannot check.

// loginStateIdentities is Kratos for the walk: who has a second factor, or a
// lookup that fails.
type loginStateIdentities struct {
	metadataIdentities
	enrolled map[string]bool
	err      error
}

func (i loginStateIdentities) MFAEnrolled(_ context.Context, subject string) (bool, bool, error) {
	return i.enrolled[subject], true, i.err
}

// loginStateGoogle is who has linked the Google account of their own email.
type loginStateGoogle struct {
	matches map[string]bool
	err     error
}

func (g loginStateGoogle) GoogleAccountMatches(_ context.Context, subject string) (bool, bool, error) {
	return g.matches[subject], true, g.err
}

// everyCatalogPermission is a scoped key granted every permission the catalog
// has, at its widest level: everything a key can be given short of All.
func everyCatalogPermission() core.KeyGrant {
	var entries []string
	for _, area := range core.KeyPermissionCatalog {
		for _, p := range area.Permissions {
			entries = append(entries, p.ID+":"+string(p.Levels[len(p.Levels)-1].Level))
		}
	}
	return grantOf(entries...)
}

// graphqlMessage is the first error's message ("" for none).
func graphqlMessage(out map[string]any) string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	msg, _ := errs[0].(map[string]any)["message"].(string)
	return msg
}

func TestAccountLoginStateE2E(t *testing.T) {
	ids := loginStateIdentities{enrolled: map[string]bool{}}
	google := loginStateGoogle{matches: map[string]bool{}}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	e := newOrgE2E(t, func(b *core.Base, d *Deps) {
		st := d.WorkspaceStore.(*store.PGStore)
		d.AppearanceStore = st
		d.Identities = ids
		d.GoogleLogin = twofactor.New(twofactor.Config{Settings: st, Google: google})
		b.KeyGrants = grants
	})
	ctx := context.Background()

	// Each admin has a Pro workspace of their own, where the setter answers.
	adminOf := func(id core.Identity) string {
		t.Helper()
		ws, err := e.st.CreateWorkspace(ctx, "login-state-"+id.Subject, store.PlanPro, id.Subject)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.st.DeleteTenant(context.Background(), ws.ID) })
		if err := e.fga.(workspaces.WorkspaceGranter).GrantWorkspaceAdmin(ctx, ws.ID, "user:"+id.Subject); err != nil {
			t.Fatal(err)
		}
		return ws.ID
	}
	otpEnabled := func(id core.Identity) any {
		user, _ := e.ok(id, `query user { user { id otpEnabled } }`)["user"].(map[string]any)
		return user["otpEnabled"]
	}
	hasGoogleLogin := func(id core.Identity) any {
		session, _ := e.ok(id, `query session { session { hasGoogleLogin } }`)["session"].(map[string]any)
		return session["hasGoogleLogin"]
	}
	// set turns a requirement on and answers the refusal's code ("" when it is
	// written), then turns it off again for the next case.
	set := func(id core.Identity, mutation, workspaceID string) string {
		t.Helper()
		code := graphqlCode(e.gql(id, fmt.Sprintf(`mutation { %s(workspaceId: %q, enabled: true) { id } }`, mutation, workspaceID)))
		if code == "" {
			e.ok(id, fmt.Sprintf(`mutation { %s(workspaceId: %q, enabled: false) { id } }`, mutation, workspaceID))
		}
		return code
	}

	// 2FA: an enrolled admin reads true and may turn it on; an admin without a
	// second factor reads false and gets the lock-out 409.
	enrolled, unenrolled := e.person("enrolled"), e.person("unenrolled")
	ids.enrolled[enrolled.Subject] = true
	enrolledWS, unenrolledWS := adminOf(enrolled), adminOf(unenrolled)
	if got, code := otpEnabled(enrolled), set(enrolled, "setWorkspaceRequireTwoFactor", enrolledWS); got != true || code != "" {
		t.Errorf("enrolled admin: otpEnabled %v, setter %q; want true and written", got, code)
	}
	if got, code := otpEnabled(unenrolled), set(unenrolled, "setWorkspaceRequireTwoFactor", unenrolledWS); got != false || code != core.CodeWorkspaceTwoFactorAdminNotEnrolled {
		t.Errorf("unenrolled admin: otpEnabled %v, setter %q; want false and the lock-out 409", got, code)
	}

	// Google login: this sign-in decides, with the Google account of the
	// person's own email. A password sign-in of the same person does not meet
	// it, and neither does a Google sign-in with another email's account.
	linked, otherEmail := e.person("linked"), e.person("other-email")
	google.matches[linked.Subject] = true
	linkedWS, otherEmailWS := adminOf(linked), adminOf(otherEmail)
	viaGoogle, viaPassword := linked, linked
	viaGoogle.SignIn, viaPassword.SignIn = core.SignInGoogle, core.SignInPassword
	otherEmail.SignIn = core.SignInGoogle
	if got, code := hasGoogleLogin(viaGoogle), set(viaGoogle, "setWorkspaceRequireGoogleLogin", linkedWS); got != true || code != "" {
		t.Errorf("Google sign-in: hasGoogleLogin %v, setter %q; want true and written", got, code)
	}
	for name, id := range map[string]core.Identity{"password sign-in": viaPassword, "another email's Google account": otherEmail} {
		workspaceID := linkedWS
		if id.Subject == otherEmail.Subject {
			workspaceID = otherEmailWS
		}
		if got, code := hasGoogleLogin(id), set(id, "setWorkspaceRequireGoogleLogin", workspaceID); got != false || code != core.CodeWorkspaceGoogleLoginAdminNotSignedIn {
			t.Errorf("%s: hasGoogleLogin %v, setter %q; want false and the lock-out 409", name, got, code)
		}
	}

	// A member who is not an admin reads only their own state, which says
	// nothing about the workspace's admin or members, and may still not turn
	// a requirement on.
	developer := e.person("developer")
	if err := e.st.AddMember(ctx, developer.Subject, enrolledWS, "developer"); err != nil {
		t.Fatal(err)
	}
	if err := e.fga.(members.RoleGranter).GrantWorkspaceRole(ctx, enrolledWS, "user:"+developer.Subject, "developer"); err != nil {
		t.Fatal(err)
	}
	if got := otpEnabled(developer); got != false {
		t.Errorf("a developer without 2FA in an enrolled admin's workspace read otpEnabled %v, want their own false", got)
	}
	if code := set(developer, "setWorkspaceRequireTwoFactor", enrolledWS); code != "FORBIDDEN" {
		t.Errorf("a developer's setter = %q, want FORBIDDEN", code)
	}

	// An API key: a scoped one, even with every catalog permission, is refused
	// session by its grant (no permission covers it), and no key, All
	// included, gets either answer.
	scoped := core.Identity{Subject: "key-scoped-" + e.stamp, ClientID: "key-scoped-" + e.stamp, Method: core.MethodOAuth2}
	all := core.Identity{Subject: "key-all-" + e.stamp, ClientID: "key-all-" + e.stamp, Method: core.MethodOAuth2}
	grants.grants[scoped.ClientID], grants.grants[all.ClientID] = everyCatalogPermission(), core.AllKeyGrant()
	for _, q := range []string{`query user { user { otpEnabled } }`, `query session { session { hasGoogleLogin } }`} {
		if out := e.gql(scoped, q); graphqlCode(out) != core.KeyPermissionDeniedCode {
			t.Errorf("a scoped key's %s = %v, want %s", q, out, core.KeyPermissionDeniedCode)
		}
		out := e.gql(all, q)
		data, _ := out["data"].(map[string]any)
		if graphqlCode(out) == "" || data["user"] != nil || data["session"] != nil {
			t.Errorf("an All key's %s = %v, want refused with no answer", q, out)
		}
	}

	// A lookup that fails answers an error, never false, as the setter does.
	ids.err, google.err = errors.New("kratos is down"), errors.New("kratos is down")
	failing := newOrgE2E(t, func(b *core.Base, d *Deps) {
		st := d.WorkspaceStore.(*store.PGStore)
		d.AppearanceStore = st
		d.Identities = ids
		d.GoogleLogin = twofactor.New(twofactor.Config{Settings: st, Google: google})
	})
	for _, c := range []struct {
		id              core.Identity
		read, mutation  string
		workspaceID     string
		answeredMissing func(map[string]any) bool
	}{
		{enrolled, `query user { user { otpEnabled } }`, "setWorkspaceRequireTwoFactor", enrolledWS, func(d map[string]any) bool { return d["user"] == nil }},
		{viaGoogle, `query session { session { hasGoogleLogin } }`, "setWorkspaceRequireGoogleLogin", linkedWS, func(d map[string]any) bool { return d == nil }},
	} {
		out := failing.gql(c.id, c.read)
		data, _ := out["data"].(map[string]any)
		setter := graphqlMessage(failing.gql(c.id, fmt.Sprintf(`mutation { %s(workspaceId: %q, enabled: true) { id } }`, c.mutation, c.workspaceID)))
		if msg := graphqlMessage(out); msg == "" || msg != setter || !c.answeredMissing(data) {
			t.Errorf("%s with the lookup down = %v (setter %q), want the setter's error and no answer", c.read, out, setter)
		}
	}

	// A deployment with no lookup answers the setters' own UNAVAILABLE codes.
	unwired := newOrgE2E(t, func(_ *core.Base, d *Deps) {
		d.AppearanceStore = d.WorkspaceStore.(*store.PGStore)
		d.Identities, d.GoogleLogin = nil, nil
	})
	if code := graphqlCode(unwired.gql(enrolled, `query user { user { otpEnabled } }`)); code != core.CodeWorkspaceTwoFactorUnavailable {
		t.Errorf("unwired otpEnabled = %q", code)
	}
	if code := graphqlCode(unwired.gql(viaGoogle, `query session { session { hasGoogleLogin } }`)); code != core.CodeWorkspaceGoogleLoginUnavailable {
		t.Errorf("unwired hasGoogleLogin = %q", code)
	}
}
