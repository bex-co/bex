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

package nativessh

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// twofactor_test.go proves workspace-enforced two-factor authentication
// (w22/m402, docs/ADR012-auth.md §9a) reaches native public-key SSH, which never
// passes bex-api's middleware: the gateway's own core.Base carries a
// sshgateway.TwoFactorGate, so the key owner's second factor is checked at
// authentication and again before every channel and on every revalidation tick.

const twoFactorWorkspace = "tea-workspace" // the FakeResolver's default target workspace

// funnelResolver resolves like apps.ResolveSSHSession does: an authorization on
// the target's workspace through core.Base (the funnel that asks the 2FA gate),
// then the fake target.
type funnelResolver struct {
	base  *core.Base
	inner *gatewaytest.FakeResolver
}

func (r funnelResolver) ResolveSSHSession(ctx context.Context, username string) (apps.SSHInstanceTarget, error) {
	if err := r.base.AuthorizeOn(ctx, core.RelCanViewSensitive, core.WorkspaceObject(twoFactorWorkspace)); err != nil {
		return apps.SSHInstanceTarget{}, err
	}
	return r.inner.ResolveSSHSession(ctx, username)
}

type allowAllChecker struct{}

func (allowAllChecker) Check(context.Context, string, string, string) (bool, error) { return true, nil }

type twoFactorHarness struct {
	asker    *gatewaytest.FakeTwoFactor
	clock    *gatewaytest.FakeClock
	registry *prometheus.Registry
	exec     *countingExecutor
	store    *gatewaytest.FakeStore
	addr     string
	signer   ssh.Signer
}

// startTwoFactorGateway runs a gateway whose workspace "tea-workspace" requires
// 2FA and whose only key owner, user-1, is enrolled or not as asked.
func startTwoFactorGateway(t *testing.T, require, enrolled bool, configure func(*Server)) *twoFactorHarness {
	t.Helper()
	h := &twoFactorHarness{
		asker: &gatewaytest.FakeTwoFactor{}, clock: gatewaytest.NewFakeClock(),
		registry: prometheus.NewRegistry(), exec: &countingExecutor{release: make(chan struct{})},
		store: &gatewaytest.FakeStore{}, signer: signer(t),
	}
	h.asker.Require(twoFactorWorkspace, require)
	h.asker.Enroll("user-1", enrolled)
	metrics := sshgateway.NewMetrics(h.registry)
	base := &core.Base{
		Authz:     allowAllChecker{},
		TwoFactor: &sshgateway.TwoFactorGate{Asker: h.asker, Metrics: metrics, Now: h.clock.Now},
	}
	resolver := funnelResolver{base: base, inner: &gatewaytest.FakeResolver{}}
	addr, stop := startGatewayConfigured(t, h.store, resolver, h.exec, h.signer, func(s *Server) {
		s.Metrics = metrics
		if configure != nil {
			configure(s)
		}
	})
	t.Cleanup(stop)
	h.addr = addr
	return h
}

// dialWithBanner dials like dialGateway and also returns what the server sent
// the client during authentication, which an OpenSSH client prints to stderr.
func dialWithBanner(addr, username string, clientSigner ssh.Signer) (*ssh.Client, string, error) {
	var mu sync.Mutex
	var banner strings.Builder
	client, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: username, Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
		BannerCallback: func(message string) error {
			mu.Lock()
			defer mu.Unlock()
			banner.WriteString(message)
			return nil
		},
	})
	mu.Lock()
	defer mu.Unlock()
	return client, banner.String(), err
}

func (h *twoFactorHarness) metric(name string, labels map[string]string, t *testing.T) float64 {
	t.Helper()
	return gatewaytest.MetricValue(t, h.registry, name, labels)
}

// An unenrolled member's key on a workspace that requires 2FA is refused, and
// the SSH client is told why, in the banner it prints while authenticating.
func TestUnenrolledKeyOwnerIsRefusedWithAMessageOnAnEnforcingWorkspace(t *testing.T) {
	h := startTwoFactorGateway(t, true, false, nil)
	client, banner, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err == nil {
		client.Close()
		t.Fatal("an unenrolled member authenticated on a workspace that requires two-factor authentication")
	}
	for _, want := range []string{"two-factor", "enable"} {
		if !strings.Contains(strings.ToLower(banner), want) {
			t.Fatalf("banner = %q, want a message telling the member the workspace requires two-factor authentication (missing %q)", banner, want)
		}
	}
	if got := h.metric("bex_ssh_gateway_authentications_total", map[string]string{"result": "rejected_two_factor"}, t); got != 1 {
		t.Fatalf("rejected_two_factor authentications = %v, want 1", got)
	}
	if got := h.metric("bex_ssh_gateway_two_factor_refusals_total", map[string]string{"result": "not_enrolled"}, t); got < 1 {
		t.Fatalf("the refusal was not counted: %v", got)
	}
	if got := h.metric("bex_ssh_gateway_authentications_total", map[string]string{"result": "accepted"}, t); got != 0 {
		t.Fatalf("accepted authentications = %v, want 0", got)
	}
}

func TestEnrolledKeyOwnerAuthenticatesOnAnEnforcingWorkspace(t *testing.T) {
	h := startTwoFactorGateway(t, true, true, nil)
	client, banner, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err != nil {
		t.Fatalf("an enrolled member was refused: %v", err)
	}
	defer client.Close()
	if banner != "" {
		t.Fatalf("an admitted member was sent a banner: %q", banner)
	}
	if methods := h.asker.Methods(); len(methods) == 0 || methods[0] != "ssh" {
		t.Fatalf("the gate asked with methods %v, want the key login's \"ssh\"", methods)
	}
}

func TestKeyOwnerOfASettingOffWorkspaceNeedsNoSecondFactor(t *testing.T) {
	h := startTwoFactorGateway(t, false, false, nil)
	client, _, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err != nil {
		t.Fatalf("a workspace that does not require 2FA refused an unenrolled member: %v", err)
	}
	defer client.Close()
	// Re-authorizing every channel and tick must not add a question: the
	// workspace's "not required" answer is cached for every member.
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	_ = session.Close()
	if got := h.asker.Questions(); got != 1 {
		t.Fatalf("bex-api was asked %d times for one setting-off workspace, want 1", got)
	}
}

// If bex-api cannot be reached the gateway cannot know the setting, so it
// refuses (core.ErrAuthzUnavailable, as with an unreachable OpenFGA) instead of
// admitting; the refusal is generic because it is an outage, not the member's.
func TestUnreachableBexAPIRefusesNativeSSHFailClosed(t *testing.T) {
	h := startTwoFactorGateway(t, false, true, nil)
	h.asker.Fail(errors.New("bex-api unreachable"))
	client, banner, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err == nil {
		client.Close()
		t.Fatal("a key authenticated while the two-factor setting could not be established")
	}
	if strings.Contains(strings.ToLower(banner), "two-factor") {
		t.Fatalf("an outage was reported as the member's missing second factor: %q", banner)
	}
	if got := h.metric("bex_ssh_gateway_two_factor_refusals_total", map[string]string{"result": "unavailable"}, t); got < 1 {
		t.Fatalf("the fail-closed refusal was not counted: %v", got)
	}
}

// A live session is cut when its member stops being compliant, and not before
// the gateway's cache says so: within TwoFactorCacheTTL plus one revalidation
// interval, never later. The watchdog runs at 10 ms here; the cache is aged with
// the injectable clock.
func TestLiveSessionIsClosedAtTheRevalidationAfterTheMemberStopsBeingCompliant(t *testing.T) {
	h := startTwoFactorGateway(t, true, true, func(s *Server) { s.RevalidateInterval = 10 * time.Millisecond })
	client, _, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	holdChannel(t, client, h.exec)

	// The member removes their last second factor.
	h.asker.Enroll("user-1", false)

	// Inside the cache TTL the gateway still holds the member's positive answer:
	// many revalidation ticks pass and the session survives. This is the bound.
	time.Sleep(150 * time.Millisecond)
	if h.exec.activeNow() != 1 {
		t.Fatal("the session was cut inside the cache TTL, before the gateway could have learned the member stopped being compliant")
	}

	// Past the TTL the next tick asks again, is refused, and closes the stream.
	h.clock.Advance(sshgateway.TwoFactorCacheTTL + time.Second)
	waitFor(t, func() bool {
		ended := h.store.EndedSessions()
		return h.exec.activeNow() == 0 && len(ended) == 1 && endsWith(ended[0], ":revoked")
	})
}

// A member who becomes non-compliant is also refused the next channel on the
// connection they already hold, with a reason the SSH client prints.
func TestNewChannelIsRefusedWithAReasonAfterTheMemberStopsBeingCompliant(t *testing.T) {
	h := startTwoFactorGateway(t, true, true, nil)
	client, _, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	h.asker.Enroll("user-1", false)
	h.clock.Advance(sshgateway.TwoFactorCacheTTL + time.Second)

	_, err = client.NewSession()
	var open *ssh.OpenChannelError
	if !errors.As(err, &open) {
		t.Fatalf("NewSession = %v, want the server's channel refusal", err)
	}
	if !strings.Contains(strings.ToLower(open.Message), "two-factor") {
		t.Fatalf("channel refusal reason = %q, want it to name the two-factor requirement", open.Message)
	}
	waitFor(t, func() bool {
		ended := h.store.EndedSessions()
		return len(ended) == 1 && endsWith(ended[0], ":revoked")
	})
}

// The refusal is recognized by its code, so any resolver that surfaces the
// funnel's coded 403 gets the message, and nothing else does.
func TestOnlyTheLoginRequirementCodesGetTheirMessage(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string // the channel reason; "" = not a login-requirement refusal
	}{
		"the coded 2FA refusal":    {core.NewWorkspaceTwoFactorRequiredError("tea-x"), "this workspace requires two-factor authentication"},
		"wrapped":                  {errors.Join(errors.New("resolve"), core.NewWorkspaceTwoFactorRequiredError("tea-x")), "this workspace requires two-factor authentication"},
		"the coded Google refusal": {core.NewWorkspaceGoogleLoginKeyError("tea-x"), "this workspace requires signing in with Google"},
		"the org's 2FA refusal": {
			core.NewLoginTwoFactorRequiredError("tea-x", core.LoginRequirements{}.WithOrganization("org-1", "Acme", true, 0)),
			"the organization Acme requires two-factor authentication in all of its workspaces",
		},
		"the org's Google refusal": {
			core.NewLoginGoogleLoginRequiredError("tea-x", core.LoginRequirements{}.WithOrganization("org-1", "Acme", false, core.LoginMethodGoogle), true),
			"the organization Acme requires signing in with Google in all of its workspaces",
		},
		"the org's login-method refusal": {
			core.NewLoginMethodRequiredError("tea-x", core.LoginRequirements{}.WithOrganization("org-1", "Acme", false, core.LoginMethodPassword|core.LoginMethodGoogle), true),
			"the organization Acme requires signing in with email and password or Google in all of its workspaces",
		},
		"plain forbidden":      {core.ErrForbidden, ""},
		"another coded 403":    {core.NewEmailVerificationRequiredError(), ""},
		"outage":               {core.ErrAuthzUnavailable, ""},
		"not found":            {store.ErrNotFound, ""},
		"unrelated plain text": {errors.New(core.CodeWorkspaceTwoFactorRequired), ""},
	} {
		t.Run(name, func(t *testing.T) {
			r, ok := loginRefusal(tc.err)
			if ok != (tc.want != "") || r.reason != tc.want {
				t.Fatalf("loginRefusal(%v) = (%+v, %v), want reason %q", tc.err, r, ok, tc.want)
			}
		})
	}
}

// w7/m465 (docs/ADR012-auth.md §9b): a native SSH key carries the sign-in its
// owner had when adding it. On a workspace that requires Google login, a key
// added while signed in with a password is refused with a banner naming the
// requirement; one added while signed in with Google connects.
func TestAKeyNotAddedInAGoogleSignInIsRefusedWhereGoogleLoginIsRequired(t *testing.T) {
	for name, tc := range map[string]struct {
		stamp core.SignIn
		allow bool
	}{
		"added signed in with a password": {stamp: core.SignInPassword},
		"added signed in with Google":     {stamp: core.SignInGoogle, allow: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := startTwoFactorGateway(t, false, false, nil)
			h.asker.RequireGoogle(twoFactorWorkspace, true)
			h.store.Key.CreatedSignIn = tc.stamp
			client, banner, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
			if tc.allow {
				if err != nil {
					t.Fatalf("a key added in a Google sign-in was refused: %v (banner %q)", err, banner)
				}
				client.Close()
			} else {
				if err == nil {
					client.Close()
					t.Fatal("a key added in a password sign-in authenticated where Google login is required")
				}
				if !strings.Contains(banner, "signing in with Google") {
					t.Fatalf("banner = %q, want it to name the Google-login requirement", banner)
				}
				if got := h.metric("bex_ssh_gateway_authentications_total", map[string]string{"result": "rejected_google_login"}, t); got != 1 {
					t.Fatalf("rejected_google_login authentications = %v, want 1", got)
				}
				if got := h.metric("bex_ssh_gateway_two_factor_refusals_total", map[string]string{"result": "not_google"}, t); got < 1 {
					t.Fatalf("the refusal was not counted under not_google: %v", got)
				}
			}
			signIns := h.asker.SignIns()
			if len(signIns) == 0 || signIns[0] != tc.stamp {
				t.Fatalf("the gateway asked with sign-ins %v, want the key's stamp %q", signIns, tc.stamp)
			}
		})
	}
}

// w7/090: when the workspace's org's own setting refused the key's owner, the
// banner names the org, as the refusal does on REST, GraphQL and MCP, so the
// member looks for the setting on the org's page; a workspace's own refusal
// keeps "this workspace".
func TestTheBannerNamesTheOrganizationWhoseSettingRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		org        core.LoginOrganization
		own        bool
		stamp      core.SignIn // the key's; a password sign-in when unset
		wantBanner string
		wantMetric string
	}{
		"org 2FA": {
			org:        core.LoginOrganization{ID: "org-1", Name: "Acme", TwoFactor: true},
			wantBanner: "bex: the organization Acme requires two-factor authentication in all of its workspaces. Enable it in your account settings, then connect again.\n",
			wantMetric: "rejected_two_factor",
		},
		"org Google login": {
			org:        core.LoginOrganization{ID: "org-1", Name: "Acme", LoginMethods: core.LoginMethodGoogle},
			wantBanner: "bex: the organization Acme requires signing in with Google in all of its workspaces. Sign in to bex with Google, add this SSH key again, then connect again.\n",
			wantMetric: "rejected_google_login",
		},
		// w1/m792: an org that allows email and password names its methods.
		"org login methods": {
			org:        core.LoginOrganization{ID: "org-1", Name: "Acme", LoginMethods: core.LoginMethodPassword | core.LoginMethodGoogle},
			stamp:      core.SignInGitHub,
			wantBanner: "bex: the organization Acme requires signing in with email and password or Google in all of its workspaces. Sign in to bex with email and password or Google, add this SSH key again, then connect again.\n",
			wantMetric: "rejected_login_method",
		},
		"the workspace's own 2FA": {
			own:        true,
			wantBanner: "bex: this workspace requires two-factor authentication. Enable it in your account settings, then connect again.\n",
			wantMetric: "rejected_two_factor",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := startTwoFactorGateway(t, tc.own, false, nil)
			h.asker.RequireByOrganization(twoFactorWorkspace, tc.org)
			h.store.Key.CreatedSignIn = core.SignInPassword
			if tc.stamp != "" {
				h.store.Key.CreatedSignIn = tc.stamp
			}
			client, banner, err := dialWithBanner(h.addr, "srv-abcdeabcdeabcdeabcde", h.signer)
			if err == nil {
				client.Close()
				t.Fatal("a member the login requirement refuses authenticated")
			}
			if banner != tc.wantBanner {
				t.Fatalf("banner = %q, want %q", banner, tc.wantBanner)
			}
			if got := h.metric("bex_ssh_gateway_authentications_total", map[string]string{"result": tc.wantMetric}, t); got != 1 {
				t.Fatalf("%s authentications = %v, want 1", tc.wantMetric, got)
			}
		})
	}
}
