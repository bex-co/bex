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

package settingsguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeWorkspaces struct {
	names map[string][]string
	err   error
}

func (f fakeWorkspaces) GoogleLoginWorkspaces(_ context.Context, subject string) ([]string, error) {
	return f.names[subject], f.err
}

type fakeIdentity struct {
	email        string
	googleLinked bool
	unverified   bool
}

type fakeIdentities struct {
	ids map[string]fakeIdentity
	err error
}

func (f fakeIdentities) SettingsFacts(_ context.Context, subject string) (string, bool, bool, error) {
	if f.err != nil {
		return "", false, false, f.err
	}
	id, ok := f.ids[subject]
	return id.email, id.googleLinked, ok, nil
}

func (f fakeIdentities) EmailVerification(_ context.Context, subject string) (bool, bool, error) {
	if f.err != nil {
		return false, false, f.err
	}
	id, ok := f.ids[subject]
	return ok, ok && !id.unverified, nil
}

const (
	unverifiedUser = "33333333-3333-4333-8333-333333333333"
	enforcedMember = "11111111-1111-4111-8111-111111111111"
	freeMember     = "22222222-2222-4222-8222-222222222222"
	token          = "guard-token"
	settingsPost   = "https://auth.bex.co/self-service/settings?flow=f-1"
	githubCallback = "https://auth.bex.co/self-service/methods/oidc/callback/github?code=c&state=s"
)

func newHandler() *Handler {
	return &Handler{
		Token: token,
		Workspaces: fakeWorkspaces{names: map[string][]string{
			enforcedMember: {"Acme", "Acme Staging"},
		}},
		Identities: fakeIdentities{ids: map[string]fakeIdentity{
			enforcedMember: {email: "person@acme.example", googleLinked: true},
			freeMember:     {email: "free@acme.example", googleLinked: true},
			unverifiedUser: {email: "new@acme.example", unverified: true},
		}},
	}
}

func hook(t *testing.T, h http.Handler, method string, body any, bearer string) (int, kratosMessages) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, Path+"?method="+method, bytes.NewReader(raw))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out kratosMessages
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// Render: a member of a workspace that enforces Google login "can't disconnect"
// Google; any other provider they disconnect freely (w7/085), and a member of
// none disconnects any of them freely.
func TestTheGuardRefusesOnlyTheUnlinkRenderRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		body    request
		refused bool
	}{
		"a Google unlink in an enforcing workspace":              {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: settingsPost, Unlink: "google"}, true},
		"an unlink naming no provider in an enforcing workspace": {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: settingsPost}, true},
		"a GitHub unlink in an enforcing workspace":              {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: settingsPost, Unlink: "github"}, false},
		"a GitLab unlink in an enforcing workspace":              {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: settingsPost, Unlink: "gitlab"}, false},
		"a link in an enforcing workspace":                       {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: githubCallback}, false},
		"a Google unlink in no enforcing workspace":              {request{IdentityID: freeMember, Email: "free@acme.example", RequestURL: settingsPost, Unlink: "google"}, false},
		"an unlink naming no provider in no enforcing workspace": {request{IdentityID: freeMember, Email: "free@acme.example", RequestURL: settingsPost}, false},
	} {
		t.Run(name, func(t *testing.T) {
			status, out := hook(t, newHandler(), "oidc", tc.body, token)
			if !tc.refused {
				if status != http.StatusOK || len(out.Messages) != 0 {
					t.Fatalf("hook = %d %+v, want 200 with no message", status, out)
				}
				return
			}
			if status != http.StatusForbidden || len(out.Messages) != 1 || out.Messages[0].InstancePtr != "#/" || len(out.Messages[0].Messages) != 1 {
				t.Fatalf("hook = %d %+v, want 403 with one message", status, out)
			}
			msg := out.Messages[0].Messages[0]
			if msg.ID != MessageUnlinkRefused || msg.Type != "error" || !bytes.Contains([]byte(msg.Text), []byte("Acme, Acme Staging")) {
				t.Fatalf("message = %+v, want id %d naming the workspaces", msg, MessageUnlinkRefused)
			}
			if names, _ := msg.Context["workspaces"].([]any); len(names) != 2 {
				t.Fatalf("context = %v, want the two workspace names", msg.Context)
			}
		})
	}
}

// No account changes its own email, verified or not, whatever its workspaces;
// a profile change that keeps the email as it is saves.
func TestTheAccountEmailDoesNotChange(t *testing.T) {
	for name, tc := range map[string]struct {
		body    request
		refused bool
	}{
		"a verified account's email change":                {request{IdentityID: freeMember, Email: "else@acme.example", RequestURL: settingsPost}, true},
		"an unverified account's email change":             {request{IdentityID: unverifiedUser, Email: "else@acme.example", RequestURL: settingsPost}, true},
		"an email change in a workspace that needs Google": {request{IdentityID: enforcedMember, Email: "personal@gmail.com", RequestURL: settingsPost}, true},
		"an email change that names an unlink":             {request{IdentityID: freeMember, Email: "else@acme.example", RequestURL: settingsPost, Unlink: "github"}, true},
		"an email change on the callback path":             {request{IdentityID: freeMember, Email: "else@acme.example", RequestURL: githubCallback}, true},
		"an email change differing only in case":           {request{IdentityID: freeMember, Email: "Free@acme.example", RequestURL: settingsPost}, true},
		"a profile without an email":                       {request{IdentityID: freeMember, RequestURL: settingsPost}, true},
		"an identity Kratos does not know":                 {request{IdentityID: "unknown", Email: "x@acme.example", RequestURL: settingsPost}, true},
		"a verified account's name change":                 {request{IdentityID: freeMember, Email: "free@acme.example", RequestURL: settingsPost}, false},
		"an unverified account's name change":              {request{IdentityID: unverifiedUser, Email: "new@acme.example", RequestURL: settingsPost}, false},
		"a name change in a workspace that needs Google":   {request{IdentityID: enforcedMember, Email: "person@acme.example", RequestURL: settingsPost}, false},
	} {
		t.Run(name, func(t *testing.T) {
			status, out := hook(t, newHandler(), "profile", tc.body, token)
			if !tc.refused {
				if status != http.StatusOK || len(out.Messages) != 0 {
					t.Fatalf("hook = %d %+v, want 200 with no message", status, out)
				}
				return
			}
			if status != http.StatusForbidden || len(out.Messages) != 1 || out.Messages[0].InstancePtr != "#/traits/email" ||
				len(out.Messages[0].Messages) != 1 || out.Messages[0].Messages[0].ID != MessageEmailChangeRefused {
				t.Fatalf("hook = %d %+v, want 403 with message %d on the email field", status, out, MessageEmailChangeRefused)
			}
		})
	}
}

// A provider is linked only to an account whose email is verified. Unlinking
// one, and a profile change, need no verified email; a request that is not
// plainly an unlink is held to the rule.
func TestLinkingAProviderNeedsAVerifiedEmail(t *testing.T) {
	for name, tc := range map[string]struct {
		method, identity, requestURL, unlink string
		refused                              bool
	}{
		"an unverified account's link":           {"oidc", unverifiedUser, githubCallback, "", true},
		"a link that also names an unlink":       {"oidc", unverifiedUser, githubCallback, "github", true},
		"a request URL that does not parse":      {"oidc", unverifiedUser, "https://h%zz/self-service/settings", "github", true},
		"a request URL on neither path":          {"oidc", unverifiedUser, "https://auth.bex.co/", "github", true},
		"the settings path only in the query":    {"oidc", unverifiedUser, githubCallback + "&x=/self-service/settings", "github", true},
		"a callback path that names both":        {"oidc", unverifiedUser, "https://auth.bex.co/self-service/methods/oidc/callback/github%2Fself-service%2Fsettings", "github", true},
		"an identity Kratos does not know":       {"oidc", "unknown", githubCallback, "", true},
		"a verified account's link":              {"oidc", freeMember, githubCallback, "", false},
		"an unverified account's unlink":         {"oidc", unverifiedUser, settingsPost, "github", false},
		"an unverified account's profile change": {"profile", unverifiedUser, settingsPost, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			status, out := hook(t, newHandler(), tc.method, request{IdentityID: tc.identity, Email: "new@acme.example", RequestURL: tc.requestURL, Unlink: tc.unlink}, token)
			if !tc.refused {
				if status != http.StatusOK || len(out.Messages) != 0 {
					t.Fatalf("hook = %d %+v, want 200 with no message", status, out)
				}
				return
			}
			if status != http.StatusForbidden || len(out.Messages) != 1 || out.Messages[0].InstancePtr != "#/" ||
				len(out.Messages[0].Messages) != 1 || out.Messages[0].Messages[0].ID != MessageLinkUnverified {
				t.Fatalf("hook = %d %+v, want 403 with message %d on the form", status, out, MessageLinkUnverified)
			}
		})
	}
}

// Only Kratos holds the bearer, and a hook the guard cannot answer refuses:
// Kratos fails its flow on any non-2xx without messages.
func TestTheGuardFailsClosed(t *testing.T) {
	body := request{IdentityID: enforcedMember, Email: "other@acme.example", RequestURL: settingsPost}
	if status, _ := hook(t, newHandler(), "profile", body, ""); status != http.StatusUnauthorized {
		t.Fatalf("no bearer = %d, want 401", status)
	}
	if status, _ := hook(t, newHandler(), "profile", body, "wrong"); status != http.StatusUnauthorized {
		t.Fatalf("wrong bearer = %d, want 401", status)
	}
	storeDown := &Handler{Token: token, Workspaces: fakeWorkspaces{err: errors.New("db down")}, Identities: newHandler().Identities}
	if status, _ := hook(t, storeDown, "oidc", request{IdentityID: enforcedMember, RequestURL: settingsPost}, token); status != http.StatusServiceUnavailable {
		t.Fatalf("an unlink with the store down = %d, want 503", status)
	}
	down := &Handler{Token: token, Workspaces: newHandler().Workspaces, Identities: fakeIdentities{err: errors.New("kratos down")}}
	if status, _ := hook(t, down, "profile", body, token); status != http.StatusServiceUnavailable {
		t.Fatalf("a profile change with kratos down = %d, want 503", status)
	}
	if status, _ := hook(t, down, "oidc", request{IdentityID: freeMember, RequestURL: githubCallback}, token); status != http.StatusServiceUnavailable {
		t.Fatalf("a link with kratos down = %d, want 503", status)
	}
	for name, tc := range map[string]struct {
		method string
		body   any
	}{
		"unknown method":   {"password", body},
		"no identity":      {"profile", request{Email: "x"}},
		"not json":         {"profile", "nope"},
		"no method at all": {"", body},
	} {
		if status, _ := hook(t, newHandler(), tc.method, tc.body, token); status != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400", name, status)
		}
	}
}

func TestRegisterMountsOnlyAWiredGuard(t *testing.T) {
	for name, h := range map[string]*Handler{
		"nil":           nil,
		"no token":      {Workspaces: newHandler().Workspaces, Identities: newHandler().Identities},
		"no identities": {Token: token, Workspaces: newHandler().Workspaces},
	} {
		mux := http.NewServeMux()
		Register(mux, h)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: code = %d, want 404 (not mounted)", name, rec.Code)
		}
	}
	mux := http.NewServeMux()
	Register(mux, newHandler())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path+"?method=profile", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wired guard without a bearer = %d, want 401", rec.Code)
	}
}
