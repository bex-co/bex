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

package twofactor

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// gate_login_methods_test.go pins an org's allowed login methods (w1/m792,
// docs/ADR012-auth.md §9c): every kind of principal against each of the three
// non-empty sets, on an org workspace and on the org's own objects, with the
// refusal each set answers.

// fakePasswords answers per subject: has holds the identities with a password
// credential, humans every Kratos identity.
type fakePasswords struct {
	mu     sync.Mutex
	has    map[string]bool
	humans map[string]bool
	err    error
}

func (f *fakePasswords) HasPassword(_ context.Context, subject string) (bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, false, f.err
	}
	return f.has[subject], f.humans[subject], nil
}

// newLoginMethodsFixture: tea-org is in testOrg. "pw-only" holds a password
// and no matching Google account, "google-only" the reverse, "pw-and-google"
// both and "neither" none; "platform-worker" is not a Kratos identity.
func newLoginMethodsFixture(methods core.LoginMethods) (*googleFixture, *fakePasswords) {
	f := newOrgFixture()
	humans := []string{"pw-only", "google-only", "pw-and-google", "neither"}
	for _, h := range humans {
		f.google.humans[h] = true
	}
	f.google.matching["google-only"] = true
	f.google.matching["pw-and-google"] = true
	pw := &fakePasswords{has: map[string]bool{"pw-only": true, "pw-and-google": true}, humans: map[string]bool{}}
	for _, h := range humans {
		pw.humans[h] = true
	}
	f.settings.orgs[testOrg] = core.LoginOrganization{ID: testOrg, Name: "Acme", LoginMethods: methods}
	stamp := func(key, creator string, signIn core.SignIn) {
		if creator == "" {
			f.keys.keys[key] = true
		} else {
			f.keys.creators[key] = creator
		}
		f.keys.signIns[key] = signIn
	}
	stamp("key-unstamped", "neither", core.SignInUnrecorded)
	stamp("key-password", "pw-only", core.SignInPassword)
	stamp("key-google", "google-only", core.SignInGoogle)
	stamp("key-gmail", "neither", core.SignInGoogle)
	stamp("key-github", "pw-and-google", core.SignInGitHub)
	stamp("key-nocreator", "", core.SignInPassword)
	f.gate = New(Config{
		Settings: f.settings, Enrollment: f.enrollment, Google: f.google, Passwords: pw, Keys: f.keys,
		Now: f.clock.now, Metrics: f.metrics,
	})
	return f, pw
}

func TestAnOrgsLoginMethodsHoldEveryKindOfPrincipal(t *testing.T) {
	const (
		pwd    = core.LoginMethodPassword
		google = core.LoginMethodGoogle
		either = core.LoginMethodPassword | core.LoginMethodGoogle
	)
	// allowed lists the sets that admit the principal; the others refuse it.
	type principal struct {
		id      core.Identity
		allowed []core.LoginMethods
		key     bool // refused with the key form
	}
	all := []core.LoginMethods{pwd, google, either}
	ssh := func(subject string, signIn core.SignIn) core.Identity {
		return core.Identity{Subject: subject, Method: core.MethodSSH, SignIn: signIn}
	}
	principals := map[string]principal{
		// A dashboard session: its own sign-in, and for Google the account.
		"session, password":                 {id: signedIn("pw-and-google", core.SignInPassword), allowed: []core.LoginMethods{pwd, either}},
		"session, Google":                   {id: signedIn("google-only", core.SignInGoogle), allowed: []core.LoginMethods{google, either}},
		"session, a personal Gmail":         {id: signedIn("neither", core.SignInGoogle)},
		"session, GitHub":                   {id: signedIn("pw-and-google", core.SignInGitHub)},
		"session, another way":              {id: signedIn("pw-and-google", core.SignInOther)},
		"human token, password":             {id: humanToken("pw-only", core.SignInPassword), allowed: []core.LoginMethods{pwd, either}},
		"human token, Google":               {id: humanToken("google-only", core.SignInGoogle), allowed: []core.LoginMethods{google, either}},
		"human token, before the stamp":     {id: humanToken("pw-and-google", core.SignInUnrecorded)},
		"API key, before the stamp":         {id: apiKey("key-unstamped"), allowed: all},
		"API key, password":                 {id: apiKey("key-password"), allowed: []core.LoginMethods{pwd, either}, key: true},
		"API key, Google":                   {id: apiKey("key-google"), allowed: []core.LoginMethods{google, either}, key: true},
		"API key, a personal Gmail":         {id: apiKey("key-gmail"), key: true},
		"API key, GitHub":                   {id: apiKey("key-github"), key: true},
		"API key with no recorded creator":  {id: apiKey("key-nocreator"), key: true},
		"platform client":                   {id: apiKey("platform-client"), allowed: all},
		"SSH key, before the stamp":         {id: ssh("neither", core.SignInUnrecorded), allowed: all},
		"SSH key, password":                 {id: ssh("pw-only", core.SignInPassword), allowed: []core.LoginMethods{pwd, either}, key: true},
		"SSH key, Google":                   {id: ssh("google-only", core.SignInGoogle), allowed: []core.LoginMethods{google, either}, key: true},
		"SSH key, GitHub":                   {id: ssh("pw-and-google", core.SignInGitHub), key: true},
		"S3 key, password":                  {id: core.Identity{Subject: "pw-only", Method: core.MethodS3Key, SignIn: core.SignInPassword}, allowed: []core.LoginMethods{pwd, either}, key: true},
		"background work, password only":    {id: core.Identity{Subject: "pw-only", Method: core.MethodSession}, allowed: []core.LoginMethods{pwd, either}},
		"background work, Google only":      {id: core.Identity{Subject: "google-only", Method: core.MethodSession}, allowed: []core.LoginMethods{google, either}},
		"background work, both":             {id: core.Identity{Subject: "pw-and-google", Method: core.MethodSession}, allowed: all},
		"background work, neither":          {id: core.Identity{Subject: "neither", Method: core.MethodSession}},
		"web shell ticket, password only":   {id: core.Identity{Subject: "pw-only", Method: core.MethodShell}, allowed: []core.LoginMethods{pwd, either}},
		"agent attach ticket, Google only":  {id: core.Identity{Subject: "google-only", Method: core.MethodAgentAttach}, allowed: []core.LoginMethods{google, either}},
		"platform background work":          {id: core.Identity{Subject: "platform-worker", Method: core.MethodSession}, allowed: all},
		"platform background work, no name": {id: core.Identity{Method: core.MethodSession}, allowed: all},
	}
	for _, methods := range all {
		for name, p := range principals {
			t.Run(name+" vs "+methods.Label(), func(t *testing.T) {
				f, _ := newLoginMethodsFixture(methods)
				ctx := context.Background()
				for _, scope := range []struct {
					workspaceID string
					check       func() error
				}{
					{"tea-org", func() error { return f.gate.Check(ctx, "tea-org", p.id) }},
					{"", func() error { return f.gate.CheckOrganization(ctx, testOrg, p.id) }},
				} {
					err := scope.check()
					if slices.Contains(p.allowed, methods) {
						if err != nil {
							t.Fatalf("%q: = %v, want allowed", scope.workspaceID, err)
						}
						continue
					}
					requireLoginMethodRefusal(t, err, methods, scope.workspaceID, p.key)
				}
				// A standalone workspace requires nothing of anyone.
				if err := f.gate.Check(ctx, "tea-alone", p.id); err != nil {
					t.Fatalf("tea-alone = %v, want allowed", err)
				}
			})
		}
	}
}

// requireLoginMethodRefusal: Google alone answers the org Google refusal of
// w7/m466, a set with pwd WORKSPACE_LOGIN_METHOD_REQUIRED naming its methods;
// both name the org, and the workspace when there is one.
func requireLoginMethodRefusal(t *testing.T, err error, methods core.LoginMethods, workspaceID string, key bool) {
	t.Helper()
	var coded *core.CodedError
	if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) {
		t.Fatalf("%q: = %v, want a coded 403", workspaceID, err)
	}
	want := core.NewLoginMethodRequiredError(workspaceID,
		core.LoginRequirements{}.WithOrganization(testOrg, "Acme", false, methods), key)
	if coded.Code != want.Code || coded.Error() != want.Error() {
		t.Fatalf("%q: = %s %q, want %s %q", workspaceID, coded.Code, coded.Error(), want.Code, want.Error())
	}
	if coded.Params["organizationId"] != testOrg || coded.Params["workspaceId"] != want.Params["workspaceId"] {
		t.Fatalf("%q: params = %v, want the org and the workspace named", workspaceID, coded.Params)
	}
	got, _ := coded.Params["allowedLoginMethods"].([]string)
	if methods.GoogleOnly() != (got == nil) || (got != nil && !slices.Equal(got, methods.Strings())) {
		t.Fatalf("%q: allowedLoginMethods = %v, want %v (none for Google alone)", workspaceID, got, methods.Strings())
	}
}

// Google alone is the org Google requirement exactly as before the set: its
// code, words and details, for a member and for a key.
func TestAnOrgThatAllowsGoogleAloneRefusesAsTheGoogleRequirementDid(t *testing.T) {
	f, _ := newLoginMethodsFixture(core.LoginMethodGoogle)
	ctx := context.Background()
	org := core.LoginRequirements{}.WithOrganization(testOrg, "Acme", false, core.LoginMethodGoogle)
	for _, tc := range []struct {
		id  core.Identity
		key bool
	}{{signedIn("pw-only", core.SignInPassword), false}, {apiKey("key-password"), true}} {
		err := f.gate.Check(ctx, "tea-org", tc.id)
		want := core.NewLoginGoogleLoginRequiredError("tea-org", org, tc.key)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.CodeWorkspaceGoogleLoginRequired || coded.Error() != want.Error() ||
			len(coded.Params) != len(want.Params) {
			t.Fatalf("Check(%+v) = %v %v, want %v %v", tc.id, err, coded, want, want.Params)
		}
	}
}

// The workspace's own Google login still applies beside the org's set: under
// an org that allows email and password or Google, a password sign-in passes
// the org and is refused by the workspace, naming the workspace alone; under
// an org that allows email and password only, nobody signs in at all, which
// the org's refusal says first.
func TestAWorkspacesOwnGoogleLoginAppliesBesideItsOrgsLoginMethods(t *testing.T) {
	ctx := context.Background()
	f, _ := newLoginMethodsFixture(core.LoginMethodPassword | core.LoginMethodGoogle)
	f.setOwn("tea-org", false, true)
	err := f.gate.Check(ctx, "tea-org", signedIn("pw-and-google", core.SignInPassword))
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.CodeWorkspaceGoogleLoginRequired || coded.Params["organizationId"] != nil {
		t.Fatalf("password sign-in under the workspace's Google login = %v, want the workspace's Google refusal", err)
	}
	if err := f.gate.Check(ctx, "tea-org", signedIn("google-only", core.SignInGoogle)); err != nil {
		t.Fatalf("Google sign-in = %v, want allowed", err)
	}

	f, _ = newLoginMethodsFixture(core.LoginMethodPassword)
	f.setOwn("tea-org", false, true)
	requireLoginMethodRefusal(t, f.gate.Check(ctx, "tea-org", signedIn("google-only", core.SignInGoogle)), core.LoginMethodPassword, "tea-org", false)
	err = f.gate.Check(ctx, "tea-org", signedIn("pw-only", core.SignInPassword))
	if !errors.As(err, &coded) || coded.Code != core.CodeWorkspaceGoogleLoginRequired {
		t.Fatalf("password sign-in = %v, want the workspace's Google refusal", err)
	}
}

// The login-method refusal comes before 2FA, as the Google one does.
func TestAnOrgsLoginMethodsComeBeforeTwoFactor(t *testing.T) {
	f, _ := newLoginMethodsFixture(core.LoginMethodPassword)
	f.settings.orgs[testOrg] = core.LoginOrganization{ID: testOrg, Name: "Acme", TwoFactor: true, LoginMethods: core.LoginMethodPassword}
	f.enrollment.humans["pw-only"] = true // with no second factor
	ctx := context.Background()
	requireLoginMethodRefusal(t, f.gate.Check(ctx, "tea-org", signedIn("google-only", core.SignInGoogle)), core.LoginMethodPassword, "tea-org", false)
	requireCode(t, f.gate.Check(ctx, "tea-org", signedIn("pw-only", core.SignInPassword)), core.CodeWorkspaceTwoFactorRequired, "tea-org")
}

// Background work under a set with pwd asks Kratos for the password
// credential; an answer that cannot be had fails closed, and a deployment
// without the lookup does too.
func TestAnOrgsPasswordMethodFailsClosedWithoutTheLookup(t *testing.T) {
	ctx := context.Background()
	work := core.Identity{Subject: "pw-only", Method: core.MethodSession}
	f, pw := newLoginMethodsFixture(core.LoginMethodPassword)
	pw.err = errors.New("kratos down")
	if err := f.gate.Check(ctx, "tea-org", work); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("Check with Kratos down = %v, want ErrAuthzUnavailable", err)
	}
	f, _ = newLoginMethodsFixture(core.LoginMethodPassword)
	f.gate = New(Config{Settings: f.settings, Google: f.google, Keys: f.keys, Now: f.clock.now})
	if err := f.gate.Check(ctx, "tea-org", work); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("Check with no password lookup = %v, want ErrAuthzUnavailable", err)
	}
	// A session's own password sign-in needs no lookup at all.
	if err := f.gate.Check(ctx, "tea-org", signedIn("pw-only", core.SignInPassword)); err != nil {
		t.Fatalf("password session with no lookup = %v, want allowed", err)
	}
}

// The setter's lock-out guard is the same check: SignedInWith answers each
// set for the Owner's own sign-in.
func TestSignedInWithIsTheGatesOwnCheck(t *testing.T) {
	f, _ := newLoginMethodsFixture(0)
	ctx := context.Background()
	for _, tc := range []struct {
		id      core.Identity
		methods core.LoginMethods
		want    bool
	}{
		{signedIn("pw-only", core.SignInPassword), core.LoginMethodPassword, true},
		{signedIn("pw-only", core.SignInPassword), core.LoginMethodGoogle, false},
		{signedIn("pw-only", core.SignInPassword), core.LoginMethodPassword | core.LoginMethodGoogle, true},
		{signedIn("google-only", core.SignInGoogle), core.LoginMethodPassword, false},
		{signedIn("google-only", core.SignInGoogle), core.LoginMethodGoogle, true},
		{signedIn("neither", core.SignInGoogle), core.LoginMethodGoogle, false},
		{signedIn("pw-and-google", core.SignInGitHub), core.LoginMethodPassword | core.LoginMethodGoogle, false},
	} {
		if got, err := f.gate.SignedInWith(ctx, tc.id, tc.methods); err != nil || got != tc.want {
			t.Fatalf("SignedInWith(%+v, %v) = (%v, %v), want %v", tc.id, tc.methods.Strings(), got, err, tc.want)
		}
	}
}

// The assessments behind enforcedLoginCheck (w1/m792) answer an org's set by
// Check's own rules: each member, API key and SSH key below gets the same
// answer from both, for each of the three sets.
func TestTheAssessmentsAgreeWithCheckOnAnOrgsLoginMethods(t *testing.T) {
	ctx := context.Background()
	for _, methods := range []core.LoginMethods{core.LoginMethodPassword, core.LoginMethodGoogle, core.LoginMethodPassword | core.LoginMethodGoogle} {
		f, _ := newLoginMethodsFixture(methods)
		required, err := f.gate.Required(ctx, "tea-org")
		if err != nil {
			t.Fatal(err)
		}
		agree := func(what string, assessed bool, err error, id core.Identity) {
			t.Helper()
			if err != nil {
				t.Fatalf("%v %s: assess = %v", methods.Strings(), what, err)
			}
			checked := f.gate.Check(ctx, "tea-org", id)
			if checked != nil && !errors.Is(checked, core.ErrForbidden) {
				t.Fatalf("%v %s: Check = %v", methods.Strings(), what, checked)
			}
			if assessed != (checked == nil) {
				t.Errorf("%v %s: assessed %v, Check allowed %v", methods.Strings(), what, assessed, checked == nil)
			}
		}
		for _, subject := range []string{"pw-only", "google-only", "pw-and-google", "neither", "platform-worker"} {
			ok, err := f.gate.AssessMember(ctx, required, subject)
			agree("member "+subject, ok, err, core.Identity{Subject: subject, Method: core.MethodSession})
		}
		for key, creator := range f.keys.creators {
			ok, err := f.gate.AssessAPIKey(ctx, required, creator, f.keys.signIns[key])
			agree("API key "+key, ok, err, apiKey(key))
		}
		for _, k := range []struct {
			subject string
			signIn  core.SignIn
		}{{"pw-only", core.SignInPassword}, {"google-only", core.SignInGoogle}, {"neither", core.SignInGoogle}, {"pw-and-google", core.SignInGitHub}, {"neither", core.SignInUnrecorded}} {
			ok, err := f.gate.AssessSSHKey(ctx, required, k.subject, k.signIn)
			agree("SSH key "+k.subject+"/"+string(k.signIn), ok, err, core.Identity{Subject: k.subject, Method: core.MethodSSH, SignIn: k.signIn})
		}
	}
}
