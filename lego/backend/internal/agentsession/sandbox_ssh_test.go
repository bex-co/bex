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

package agentsession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
)

// sandbox_ssh_test.go: the two verbs an SSH login into a /v1/sandboxes
// sandbox, and the drawer's Shell, ask bex-api (w8-routine/m991).

// fakeSandboxes is sandbox.Service's ResolveSSH and HoldSSH: it records who
// asked for what and answers as configured.
type fakeSandboxes struct {
	mu       sync.Mutex
	target   SandboxSSHTarget
	err      error
	holdErr  error
	resolves []sandboxCall
	holds    []sandboxCall
}

type sandboxCall struct {
	identity         core.Identity
	owner, id        string
	wake             bool
	sourceIP         string
	workspace, subst string
}

func (f *fakeSandboxes) resolve(ctx context.Context, ownerID, sandboxID string, wake bool) (SandboxSSHTarget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, _ := core.IdentityFrom(ctx)
	origin, _ := core.RequestOriginFrom(ctx)
	f.resolves = append(f.resolves, sandboxCall{identity: id, owner: ownerID, id: sandboxID, wake: wake, sourceIP: origin.SourceIP})
	return f.target, f.err
}

func (f *fakeSandboxes) hold(ctx context.Context, ws, substrateID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, _ := core.IdentityFrom(ctx)
	f.holds = append(f.holds, sandboxCall{identity: id, workspace: ws, subst: substrateID})
	return f.holdErr
}

func (f *fakeSandboxes) calls() ([]sandboxCall, []sandboxCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sandboxCall(nil), f.resolves...), append([]sandboxCall(nil), f.holds...)
}

type sandboxVerb struct {
	handler   *SandboxSSHHandler
	client    *SandboxSSHClient
	sandboxes *fakeSandboxes
	grants    *fakeKeyGrants
}

var ticketSecret = []byte("shell-ticket-secret")

func newSandboxVerb(t *testing.T) *sandboxVerb {
	t.Helper()
	v := &sandboxVerb{
		sandboxes: &fakeSandboxes{target: SandboxSSHTarget{WorkspaceID: "tea-a", SubstrateID: "os-1"}},
		grants:    &fakeKeyGrants{grants: map[string]core.KeyGrant{}},
	}
	v.handler = &SandboxSSHHandler{
		Secret: []byte("exec-secret"), TicketSecret: ticketSecret,
		Resolve: v.sandboxes.resolve, Hold: v.sandboxes.hold,
		Grants: v.grants, Nonce: &fakeNonceClaimer{},
		Keys: fakeSSHKeys{
			"SHA256:person": {Subject: "user-1", Fingerprint: "SHA256:person", CreatedSignIn: core.SignInGoogle},
			"SHA256:key":    {Subject: "key-1", Fingerprint: "SHA256:key"},
		},
	}
	mux := http.NewServeMux()
	mux.Handle(InternalSandboxSSHPath, v.handler)
	mux.Handle(InternalSandboxSSHHoldPath, v.handler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	v.client = &SandboxSSHClient{ResolveURL: srv.URL + InternalSandboxSSHPath, HoldURL: srv.URL + InternalSandboxSSHHoldPath, Secret: []byte("exec-secret")}
	return v
}

func keyCaller(subject, fingerprint string) SandboxSSHCaller {
	return SandboxSSHCaller{Subject: subject, Fingerprint: fingerprint, SourceIP: "203.0.113.7"}
}

func resolveRequest(sandbox string, caller SandboxSSHCaller, wake bool) SandboxSSHRequest {
	return SandboxSSHRequest{SandboxID: sandbox, Wake: wake, SandboxSSHCaller: caller}
}

// A login's resolve runs as the registered key's owner, as a native SSH login
// authenticates (its sign-in included), with the client's address, routed by
// the caller's memberships (no workspace named), and carries the wake. The
// answer is the sandbox's pod: <id>-0 in <workspace>-sandbox.
func TestSandboxSSHResolvesAsTheKeysOwner(t *testing.T) {
	v := newSandboxVerb(t)
	sbx := ids.New(ids.Sandbox)
	out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("user-1", "SHA256:person"), true))
	if err != nil || out.Refusal != "" || out.WorkspaceID != "tea-a" || out.Namespace != "tea-a-sandbox" || out.PodName != "os-1-0" {
		t.Fatalf("Resolve = %+v, %v; want the pod os-1-0 in tea-a-sandbox", out, err)
	}
	resolves, _ := v.sandboxes.calls()
	want := sandboxCall{identity: core.Identity{Subject: "user-1", Method: core.MethodSSH, SignIn: core.SignInGoogle}, id: sbx, wake: true, sourceIP: "203.0.113.7"}
	if len(resolves) != 1 || resolves[0] != want {
		t.Fatalf("resolve ran as %+v, want once as %+v", resolves, want)
	}
	// A revalidation carries no wake; a sandbox still resuming has no pod.
	v.sandboxes.target.Resuming = true
	out, err = v.client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("user-1", "SHA256:person"), false))
	if err != nil || !out.Resuming || out.PodName != "" {
		t.Fatalf("Resolve of a resuming sandbox = %+v, %v", out, err)
	}
	if resolves, _ = v.sandboxes.calls(); resolves[1].wake {
		t.Fatal("a resolve without the wake reached the service with it")
	}
}

// Whoever the gateway names is checked before anything is read: a key that is
// gone or another subject's, a forged or another sandbox's web shell ticket,
// and a bex API key whose grant does not cover Sandbox execution (or, for an
// agent session's sandbox, agents.manage) are refused as forbidden.
func TestSandboxSSHRefusesACallerWhoseProofDoesNotHold(t *testing.T) {
	sbx := ids.New(ids.Sandbox)
	ticket := func(secret []byte, subject, sandbox string, keyActions ...string) string {
		tok, err := shellticket.Mint(secret, shellticket.Claims{Subject: subject, SandboxID: sandbox, WorkspaceID: "tea-a", KeyActions: keyActions, IssuedAt: 1, ExpiresAt: 2})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	keyTicket := SandboxSSHCaller{Subject: "key-1", Ticket: ticket(ticketSecret, "key-1", sbx, string(core.KeySandboxesExec))}
	for name, tc := range map[string]struct {
		caller       SandboxSSHCaller
		grant        []string
		agentSession bool
		wantResolves int
	}{
		"the key is gone":               {keyCaller("user-1", "SHA256:deleted"), nil, false, 0},
		"the key is someone else's":     {keyCaller("user-2", "SHA256:person"), nil, false, 0},
		"a key without sandbox exec":    {keyCaller("key-1", "SHA256:key"), []string{"agents:read_write"}, false, 0},
		"a session's, no agents grant":  {keyCaller("key-1", "SHA256:key"), []string{"sandbox_execution:execute"}, true, 1},
		"a key's ticket, no exec grant": {keyTicket, []string{"agents:read_write"}, false, 0},
		"its ticket to a session's":     {keyTicket, []string{"sandbox_execution:execute"}, true, 1},
		"a ticket bex-api did not sign": {SandboxSSHCaller{Subject: "user-1", Ticket: ticket([]byte("forged"), "user-1", sbx)}, nil, false, 0},
		"another sandbox's ticket":      {SandboxSSHCaller{Subject: "user-1", Ticket: ticket(ticketSecret, "user-1", ids.New(ids.Sandbox))}, nil, false, 0},
		"another subject's ticket":      {SandboxSSHCaller{Subject: "user-2", Ticket: ticket(ticketSecret, "user-1", sbx)}, nil, false, 0},
		"a ticket, no ticket secret":    {SandboxSSHCaller{Subject: "user-1", Ticket: "no-secret"}, nil, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			v := newSandboxVerb(t)
			if tc.grant != nil {
				v.grants.set("key-1", tc.grant...)
			}
			v.sandboxes.target.AgentSession = tc.agentSession
			if tc.caller.Ticket == "no-secret" {
				v.handler.TicketSecret, tc.caller.Ticket = nil, ticket(ticketSecret, "user-1", sbx)
			}
			out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, tc.caller, true))
			if err != nil || out.Refusal != SandboxSSHForbidden || out.PodName != "" {
				t.Fatalf("Resolve = %+v, %v; want forbidden", out, err)
			}
			if resolves, _ := v.sandboxes.calls(); len(resolves) != tc.wantResolves {
				t.Fatalf("resolve ran %d times, want %d", len(resolves), tc.wantResolves)
			}
		})
	}
	// A key whose grant covers both reaches a session's sandbox; a ticket
	// bex-api signed for this sandbox acts as its subject, method shell,
	// long past its expiry.
	v := newSandboxVerb(t)
	v.grants.set("key-1", "sandbox_execution:execute", "agents:read_write")
	v.sandboxes.target.AgentSession = true
	if out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("key-1", "SHA256:key"), true)); err != nil || out.Refusal != "" || !out.AgentSession {
		t.Fatalf("a key whose grant covers a session's sandbox: %+v, %v", out, err)
	}
	if out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyTicket, true)); err != nil || out.Refusal != "" || !out.AgentSession {
		t.Fatalf("the ticket of a key whose grant covers a session's sandbox: %+v, %v", out, err)
	}
	// A key's ticket gets no answer while its grant cannot be read; a
	// person's names no action and never asks.
	v.grants.err = errors.New("postgres down")
	if out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyTicket, true)); err == nil {
		t.Fatalf("a key's ticket with its grant unreadable: %+v, want no answer", out)
	}
	if out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, SandboxSSHCaller{Subject: "user-1", Ticket: ticket(ticketSecret, "user-1", sbx)}, false)); err != nil || out.Refusal != "" {
		t.Fatalf("this sandbox's ticket: %+v, %v", out, err)
	}
	resolves, _ := v.sandboxes.calls()
	if got := resolves[len(resolves)-1]; got.identity != (core.Identity{Subject: "user-1", Method: core.MethodShell}) || got.owner != "tea-a" {
		t.Fatalf("a ticket's resolve ran as %+v in %q, want the ticket's subject in its workspace", got.identity, got.owner)
	}
	// A ticket binds its workspace: a question naming another, and a hold
	// of another's sandbox, are refused before the service runs.
	other := resolveRequest(sbx, SandboxSSHCaller{Subject: "user-1", Ticket: ticket(ticketSecret, "user-1", sbx)}, false)
	other.WorkspaceID = "tea-b"
	if out, err := v.client.Resolve(context.Background(), other); err != nil || out.Refusal != SandboxSSHForbidden {
		t.Fatalf("a ticket asked for another workspace: %+v, %v", out, err)
	}
	hold := SandboxSSHHoldRequest{SandboxID: sbx, WorkspaceID: "tea-b", SubstrateID: "os-1", SandboxSSHCaller: other.SandboxSSHCaller}
	if out, err := v.client.Hold(context.Background(), hold); err != nil || out.Refusal != SandboxSSHForbidden {
		t.Fatalf("a ticket held another workspace's sandbox: %+v, %v", out, err)
	}
	if after, holds := v.sandboxes.calls(); len(after) != len(resolves) || len(holds) != 0 {
		t.Fatalf("a refused ticket reached the service (%d resolves, %d holds)", len(after)-len(resolves), len(holds))
	}
}

// Each refusal of the sandbox service is answered as its own: a login
// requirement with the org it names, forbidden, not found (which reads the
// same for another workspace's id), sandboxes unconfigured, and every other
// coded refusal with its code and message. An error the service could not
// answer (authorization unreachable) is no answer at all.
func TestSandboxSSHAnswersEachRefusal(t *testing.T) {
	sbx := ids.New(ids.Sandbox)
	login := core.LoginRefusal{Code: core.CodeWorkspaceLoginMethodRequired, OrganizationID: "org-1", OrganizationName: "Acme",
		LoginMethods: core.LoginMethodGoogle | core.LoginMethodPassword}.Err("tea-a")
	for name, tc := range map[string]struct {
		err  error
		want SandboxSSHResponse
	}{
		"a login requirement": {login, SandboxSSHResponse{Refusal: SandboxSSHLogin, Code: core.CodeWorkspaceLoginMethodRequired,
			OrganizationID: "org-1", OrganizationName: "Acme", LoginMethods: []string{"google", "pwd"}}},
		"no can_create": {core.ErrForbidden, SandboxSSHResponse{Refusal: SandboxSSHForbidden}},
		"not found":     {core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", nil), SandboxSSHResponse{Refusal: SandboxSSHNotFound}},
		"no sandboxes":  {core.ErrSandboxesUnavailable, SandboxSSHResponse{Refusal: SandboxSSHUnavailable}},
		"terminated": {core.NewConflictError("sandbox_not_running", "sandbox "+sbx+" was terminated at 2026-12-24T10:00:00Z", nil),
			SandboxSSHResponse{Refusal: SandboxSSHRefused, Code: "sandbox_not_running", Message: "sandbox " + sbx + " was terminated at 2026-12-24T10:00:00Z"}},
	} {
		t.Run(name, func(t *testing.T) {
			v := newSandboxVerb(t)
			v.sandboxes.err = tc.err
			out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("user-1", "SHA256:person"), true))
			tc.want.SandboxID = sbx
			if err != nil {
				t.Fatal(err)
			}
			if gotJSON, wantJSON := mustJSON(t, out), mustJSON(t, tc.want); gotJSON != wantJSON {
				t.Fatalf("Resolve = %s, want %s", gotJSON, wantJSON)
			}
			if tc.want.Refusal == SandboxSSHLogin {
				if r, ok := core.LoginRefusalOf(out.LoginRefusal().Err("tea-a")); !ok || r.OrganizationName != "Acme" || r.LoginMethods != core.LoginMethodGoogle|core.LoginMethodPassword {
					t.Fatalf("the gateway's login refusal = %+v, %v", r, ok)
				}
			}
		})
	}
	for name, err := range map[string]error{"authz unavailable": core.ErrAuthzUnavailable, "store error": errors.New("postgres down")} {
		v := newSandboxVerb(t)
		v.sandboxes.err = err
		if out, err := v.client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("user-1", "SHA256:person"), true)); err == nil {
			t.Errorf("%s: Resolve = %+v, want no answer", name, out)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The hold touches the sandbox the resolve answered as its caller, and is
// refused for a caller whose proof no longer holds or who may no longer
// hold it.
func TestSandboxSSHHoldTouchesAsTheCaller(t *testing.T) {
	v := newSandboxVerb(t)
	sbx := ids.New(ids.Sandbox)
	hold := SandboxSSHHoldRequest{SandboxID: sbx, WorkspaceID: "tea-a", SubstrateID: "os-1", SandboxSSHCaller: keyCaller("user-1", "SHA256:person")}
	if out, err := v.client.Hold(context.Background(), hold); err != nil || !out.Held {
		t.Fatalf("Hold = %+v, %v; want held", out, err)
	}
	_, holds := v.sandboxes.calls()
	want := sandboxCall{identity: core.Identity{Subject: "user-1", Method: core.MethodSSH, SignIn: core.SignInGoogle}, workspace: "tea-a", subst: "os-1"}
	if len(holds) != 1 || holds[0] != want {
		t.Fatalf("hold ran as %+v, want %+v", holds, want)
	}
	gone := hold
	gone.SandboxSSHCaller = keyCaller("user-1", "SHA256:deleted")
	if out, err := v.client.Hold(context.Background(), gone); err != nil || out.Held || out.Refusal != SandboxSSHForbidden {
		t.Fatalf("a hold by a deleted key = %+v, %v; want forbidden", out, err)
	}
	v.sandboxes.holdErr = core.ErrForbidden
	if out, err := v.client.Hold(context.Background(), hold); err != nil || out.Refusal != SandboxSSHForbidden {
		t.Fatalf("a hold the service refuses = %+v, %v; want forbidden", out, err)
	}
	if _, holds = v.sandboxes.calls(); len(holds) != 2 {
		t.Fatalf("the service held %d times, want 2 (the deleted key never reached it)", len(holds))
	}
}

// Each verb verifies the gateway's HMAC under its own MAC domain, so a
// signature made for another verb never resolves or holds a sandbox, and each
// signed request runs once. A body that is oversized, names another kind or
// an unknown field, or names no bare sandbox id is refused.
func TestSandboxSSHVerbsAreSignedForTheirOwnDomainAndRunOnce(t *testing.T) {
	v := newSandboxVerb(t)
	now := time.Now()
	v.handler.Now = func() time.Time { return now }
	sbx := ids.New(ids.Sandbox)
	post := func(path string, body, signed []byte, at time.Time) int {
		ts, sig := Sign([]byte("exec-secret"), signed, at)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set(TimestampHeader, ts)
		req.Header.Set(SignatureHeader, sig)
		rec := httptest.NewRecorder()
		v.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	resolve, _ := json.Marshal(SandboxSSHRequest{Kind: SandboxSSHKind, SandboxID: sbx, SandboxSSHCaller: keyCaller("user-1", "SHA256:person"), Nonce: "n-1"})
	if code := post(InternalSandboxSSHPath, resolve, kindMACInput(SessionWakeKind, resolve), now); code != http.StatusUnauthorized {
		t.Fatalf("the session wake's domain = %d, want 401", code)
	}
	if code := post(InternalSandboxSSHPath, resolve, kindMACInput(SandboxSSHHoldKind, resolve), now); code != http.StatusUnauthorized {
		t.Fatalf("the hold's domain on the resolve = %d, want 401", code)
	}
	if code := post(InternalSandboxSSHPath, resolve, kindMACInput(SandboxSSHKind, resolve), now); code != http.StatusOK {
		t.Fatalf("the signed resolve = %d, want 200", code)
	}
	if code := post(InternalSandboxSSHPath, resolve, kindMACInput(SandboxSSHKind, resolve), now); code != http.StatusUnauthorized {
		t.Fatalf("its replay = %d, want 401", code)
	}
	hold, _ := json.Marshal(SandboxSSHHoldRequest{Kind: SandboxSSHHoldKind, SandboxID: sbx, WorkspaceID: "tea-a", SubstrateID: "os-1", SandboxSSHCaller: keyCaller("user-1", "SHA256:person"), Nonce: "n-2"})
	if code := post(InternalSandboxSSHHoldPath, hold, kindMACInput(SandboxSSHKind, hold), now); code != http.StatusUnauthorized {
		t.Fatalf("the resolve's domain on the hold = %d, want 401", code)
	}
	if code := post(InternalSandboxSSHHoldPath, hold, kindMACInput(SandboxSSHHoldKind, hold), now); code != http.StatusOK {
		t.Fatalf("the signed hold = %d, want 200", code)
	}
	for name, raw := range map[string]string{
		"another kind":   `{"kind":"wake-session","sandboxId":"` + sbx + `","subject":"user-1","fingerprint":"SHA256:person","nonce":"n-3"}`,
		"unknown field":  `{"kind":"resolve-sandbox-ssh","sandboxId":"` + sbx + `","subject":"user-1","fingerprint":"SHA256:person","nonce":"n-4","podName":"x-0"}`,
		"a pod suffix":   `{"kind":"resolve-sandbox-ssh","sandboxId":"` + sbx + `-0","subject":"user-1","fingerprint":"SHA256:person","nonce":"n-5"}`,
		"a service id":   `{"kind":"resolve-sandbox-ssh","sandboxId":"` + ids.New(ids.Service) + `","subject":"user-1","fingerprint":"SHA256:person","nonce":"n-6"}`,
		"both proofs":    `{"kind":"resolve-sandbox-ssh","sandboxId":"` + sbx + `","subject":"user-1","fingerprint":"SHA256:person","ticket":"t","nonce":"n-7"}`,
		"no proof":       `{"kind":"resolve-sandbox-ssh","sandboxId":"` + sbx + `","subject":"user-1","nonce":"n-8"}`,
		"oversized body": `{"kind":"resolve-sandbox-ssh","sandboxId":"` + sbx + `","subject":"user-1","fingerprint":"` + strings.Repeat("f", maxSandboxSSHBody) + `","nonce":"n-9"}`,
	} {
		body := []byte(raw)
		if code := post(InternalSandboxSSHPath, body, kindMACInput(SandboxSSHKind, body), now); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, code)
		}
	}
	if resolves, holds := v.sandboxes.calls(); len(resolves) != 1 || len(holds) != 1 {
		t.Fatalf("the service ran %d resolves and %d holds, want one each", len(resolves), len(holds))
	}
	// Unwired, both answer 503: the gateway tells the login SSH into
	// sandboxes is unavailable.
	v.handler.Resolve = nil
	if code := post(InternalSandboxSSHHoldPath, hold, kindMACInput(SandboxSSHHoldKind, hold), now); code != http.StatusServiceUnavailable {
		t.Fatalf("an unwired verb = %d, want 503", code)
	}
}

// The client takes no answer for another sandbox, and no answer that is
// neither a pod, a resume nor a known refusal.
func TestSandboxSSHClientRefusesAMismatchedAnswer(t *testing.T) {
	sbx := ids.New(ids.Sandbox)
	for name, out := range map[string]SandboxSSHResponse{
		"another sandbox":       {SandboxID: ids.New(ids.Sandbox), WorkspaceID: "tea-a", Namespace: "tea-a-sandbox", PodName: "os-1-0"},
		"no pod":                {SandboxID: sbx, WorkspaceID: "tea-a"},
		"no workspace":          {SandboxID: sbx, Resuming: true},
		"an unknown refusal":    {SandboxID: sbx, Refusal: "maybe"},
		"a refusal, no message": {SandboxID: sbx, Refusal: SandboxSSHRefused, Code: "X"},
		"a login, no code":      {SandboxID: sbx, Refusal: SandboxSSHLogin},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(out)
			}))
			t.Cleanup(srv.Close)
			client := &SandboxSSHClient{ResolveURL: srv.URL, Secret: []byte("exec-secret")}
			if got, err := client.Resolve(context.Background(), resolveRequest(sbx, keyCaller("user-1", "SHA256:person"), true)); err == nil {
				t.Fatalf("Resolve took %+v as %+v", out, got)
			}
		})
	}
}
