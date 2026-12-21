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

package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/twofactor"
)

// staleAllowChecker models the round-15 #3 window: Check still answers a warm
// positive while CheckFresh already says the initiator is no longer an admin.
type staleAllowChecker struct{}

func (staleAllowChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (staleAllowChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return false, nil
}

type allowFreshChecker struct{}

func (allowFreshChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (allowFreshChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// A demoted initiator who still holds a consumed-once nonce and GitHub admin
// proof must not bind the installation; the store stays empty.
func TestConnectCallbackFailsClosedOnFreshRevocation(t *testing.T) {
	svc := connectService(t)
	svc.Authz = staleAllowChecker{}
	nonce := seedConnectTxn(t, svc, attackerWorkspce, attackerSubject)

	if _, err := svc.connectFromCallback(sessionCtx(attackerSubject), nonce, 42, "oauth-code"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stale-positive callback = %v, want ErrForbidden", err)
	}
	if len(svc.Store.(*fakeStore).conns) != 0 {
		t.Fatal("fresh deny must not upsert git_connections")
	}
}

// A current admin still completes the callback when Authz is wired.
func TestConnectCallbackSucceedsWithCurrentAdmin(t *testing.T) {
	svc := connectService(t)
	svc.Authz = allowFreshChecker{}
	nonce := seedConnectTxn(t, svc, attackerWorkspce, attackerSubject)

	conn, err := svc.connectFromCallback(sessionCtx(attackerSubject), nonce, 42, "oauth-code")
	if err != nil {
		t.Fatalf("current-admin callback: %v", err)
	}
	if !conn.Connected || conn.InstallationID != 42 {
		t.Fatalf("connection = %+v", conn)
	}
}

// googleLoginSetting is a workspace's Google-login requirement as the login
// gate reads it, off until a test turns it on.
type googleLoginSetting struct{ on atomic.Bool }

func (s *googleLoginSetting) LoginRequirements(context.Context, string) (core.LoginRequirements, error) {
	return core.LoginRequirements{GoogleLogin: s.on.Load()}, nil
}

func (s *googleLoginSetting) OrganizationLoginRequirements(context.Context, string) (core.LoginRequirements, error) {
	return core.LoginRequirements{}, nil
}

// linkedGoogle says every member has linked the Google account of their own
// email, so only how a caller signed in can fail the requirement.
type linkedGoogle struct{}

func (linkedGoogle) GoogleAccountMatches(context.Context, string) (bool, bool, error) {
	return true, true, nil
}

// signedIn is subject's browser session, signed in with signIn.
func signedIn(subject string, signIn core.SignIn) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: core.MethodSession, Human: true, SignIn: signIn})
}

// The callback's fresh re-check decides for the caller as it is signed in, and
// a refusal of how it signed in sends the browser back with login_required.
func TestConnectCallbackDecidesTheCallerAsSignedIn(t *testing.T) {
	t.Run("Google-only enabled since start → login_required", func(t *testing.T) {
		svc := connectService(t)
		svc.Authz = allowFreshChecker{}
		svc.DashboardURL = m526Dashboard
		setting := &googleLoginSetting{}
		svc.TwoFactor = twofactor.New(twofactor.Config{Settings: setting, Google: linkedGoogle{}})
		state, err := svc.mintConnectState(signedIn(attackerSubject, core.SignInPassword), attackerWorkspce, attackerSubject, ClaimOptions{})
		if err != nil {
			t.Fatal(err)
		}
		setting.on.Store(true) // after the connect started

		req := httptest.NewRequest(http.MethodGet, "/v1/git/callback?installation_id=42&code=oauth-code&state="+url.QueryEscape(state), nil).
			WithContext(signedIn(attackerSubject, core.SignInPassword))
		rec := httptest.NewRecorder()
		mux(svc).ServeHTTP(rec, req)
		if got := redirectParam(t, rec.Header().Get("Location"), "git_error"); rec.Code != http.StatusFound || got != "login_required" {
			t.Fatalf("password session after Google-only => %d git_error %q, want login_required", rec.Code, got)
		}
		if len(svc.Store.(*fakeStore).conns) != 0 {
			t.Fatal("a refused sign-in bound an installation")
		}

		nonce := seedConnectTxn(t, svc, attackerWorkspce, attackerSubject)
		if _, err := svc.connectFromCallback(signedIn(attackerSubject, core.SignInGoogle), nonce, 42, "oauth-code"); err != nil {
			t.Fatalf("Google session after Google-only = %v", err)
		}
	})
	t.Run("a bearer cannot complete", func(t *testing.T) {
		svc := connectService(t)
		svc.Authz = allowFreshChecker{}
		nonce := seedConnectTxn(t, svc, attackerWorkspce, attackerSubject)
		for name, ctx := range map[string]context.Context{
			"API key": core.WithIdentity(context.Background(), core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}),
			"OAuth bearer": core.WithIdentity(context.Background(), core.Identity{
				Subject: attackerSubject, ClientID: "third-party-app", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
			}),
		} {
			_, err := svc.connectFromCallback(ctx, nonce, 42, "oauth-code")
			if code := callbackConnectErrorCode(err); !errors.Is(err, core.ErrForbidden) || code != "login_required" {
				t.Fatalf("%s callback = %v (%s), want forbidden read as login_required", name, err, code)
			}
		}
		// Refused before the nonce is spent: the starter's browser still finishes.
		if _, err := svc.connectFromCallback(sessionCtx(attackerSubject), nonce, 42, "oauth-code"); err != nil {
			t.Fatalf("the starter's browser after refused bearers = %v", err)
		}
	})
}
