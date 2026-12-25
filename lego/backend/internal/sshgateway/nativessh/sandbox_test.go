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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// sandbox_test.go: `ssh <sandbox-id>@ssh.bex.co` (w8-routine/m991), through
// the real ssh.ServerConn, the real sandbox resolver over a fake of bex-api's
// verbs, and the fake executor.

// recordingHolds is the sandbox hold: which targets it held, and how many of
// those holds ended.
type recordingHolds struct {
	mu      sync.Mutex
	held    []apps.SSHInstanceTarget
	stopped int
}

func (h *recordingHolds) Hold(_ context.Context, target apps.SSHInstanceTarget) func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.held = append(h.held, target)
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.stopped++
	}
}

func (h *recordingHolds) state() ([]apps.SSHInstanceTarget, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.held), h.stopped
}

type sandboxGateway struct {
	addr     string
	signer   ssh.Signer
	asker    *gatewaytest.Sandboxes
	holds    *recordingHolds
	executor *gatewaytest.FakeExecutor
	store    *gatewaytest.FakeStore
}

// startSandboxGateway serves native SSH for one key of user-1, with the
// gateway's composite resolver routing sbx- usernames to the sandbox
// resolver over asker (nil asker: no verb wired).
func startSandboxGateway(t *testing.T, asker *gatewaytest.Sandboxes, configure func(*Server)) *sandboxGateway {
	t.Helper()
	g := &sandboxGateway{signer: signer(t), asker: asker, holds: &recordingHolds{}, executor: &gatewaytest.FakeExecutor{}, store: &gatewaytest.FakeStore{}}
	resolver := &sshgateway.SandboxResolver{}
	if asker != nil {
		resolver.Asker = asker
	}
	composite := sshgateway.CompositeResolver{Apps: &gatewaytest.FakeResolver{Err: core.ErrNotFound}, Sandboxes: resolver}
	addr, stop := startGatewayConfigured(t, g.store, composite, g.executor, g.signer, func(s *Server) {
		s.Sandboxes = g.holds
		s.wakePollInterval = time.Millisecond
		s.RevalidateInterval = -1
		if configure != nil {
			configure(s)
		}
	})
	t.Cleanup(stop)
	g.addr = addr
	return g
}

func (g *sandboxGateway) refused(t *testing.T, username string) string {
	t.Helper()
	client, banner, err := dialWithBanner(g.addr, username, g.signer)
	if err == nil {
		client.Close()
		t.Fatalf("ssh %s@ was admitted, want a refusal", username)
	}
	return banner
}

// run logs in as username and runs command, returning its exit status.
func (g *sandboxGateway) run(t *testing.T, username, command string) (int, string) {
	t.Helper()
	client, banner, err := dialWithBanner(g.addr, username, g.signer)
	if err != nil {
		t.Fatalf("ssh %s@ refused: %v (banner %q)", username, err, banner)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	err = session.Run(command)
	var exit *ssh.ExitError
	switch {
	case err == nil:
		return 0, banner
	case errors.As(err, &exit):
		return exit.ExitStatus(), banner
	}
	t.Fatalf("run %q: %v", command, err)
	return 0, banner
}

// The note's repro: a registered key logs in to a running sandbox by its id
// and runs a command in the sandbox's pod and container, where `sandboxes
// exec` starts it. The login woke it (a resolve with the wake), its sandbox
// is held for the connection and released when it ends, and its audit row
// names the sandbox's workspace.
func TestSSHIntoARunningSandboxRunsTheCommandInItsPod(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	sbx := ids.New(ids.Sandbox)
	asker.Running(sbx, "tea-a", "os-1")
	g := startSandboxGateway(t, asker, nil)

	code, banner := g.run(t, sbx, "echo ok")
	if code != 0 || banner != "" {
		t.Fatalf("exit %d, banner %q; want 0 and none", code, banner)
	}
	target := g.executor.Target
	if target.Namespace != "tea-a-sandbox" || target.PodName != "os-1-0" || target.Container != "sandbox" || !target.HostedSandbox || target.Sandbox {
		t.Fatalf("the command ran on %+v", target)
	}
	if want := sshgateway.HostedSandboxCommand(target, "exec", "echo ok"); !slices.Equal(g.executor.Command, want) {
		t.Fatalf("command = %q, want the exec's start %q", g.executor.Command, want)
	}
	asked := asker.Asked()
	if len(asked) < 2 || !asked[0].Wake || asked[0].Subject != "user-1" || asked[0].Fingerprint == "" || asked[1].Wake {
		t.Fatalf("questions = %+v; want the login woken and the channel's check not", asked)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		held, stopped := g.holds.state()
		if len(held) == 1 && stopped == 1 && held[0].PodName == "os-1-0" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("holds = %+v, stopped %d; want one hold, ended with the connection", held, stopped)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if started := g.store.StartedSessions(); len(started) != 1 || started[0].WorkspaceID != "tea-a" || started[0].ServiceID != sbx {
		t.Fatalf("audit rows = %+v", started)
	}
}

// Each refusal is told in the banner the SSH client prints, instead of a bare
// "Permission denied (publickey)": a sandbox no workspace of the user holds
// (another workspace's id reads the same), one that ended, a member who may
// not open a shell, the pod's name as the username, and no verb to ask.
func TestSSHIntoASandboxThatCannotOpenSaysWhy(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	unknown, ended, denied := ids.New(ids.Sandbox), ids.New(ids.Sandbox), ids.New(ids.Sandbox)
	asker.Set(ended, agentsession.SandboxSSHResponse{SandboxID: ended, Refusal: agentsession.SandboxSSHRefused, Code: "sandbox_not_running",
		Message: "sandbox " + ended + " was terminated at 2026-12-24T10:00:00Z"})
	asker.Set(denied, agentsession.SandboxSSHResponse{SandboxID: denied, Refusal: agentsession.SandboxSSHForbidden})
	g := startSandboxGateway(t, asker, nil)
	// The shape of an id whose xid does not decode (its last character
	// carries one bit): it names no sandbox, so it reads as an unknown one.
	const notXID = "sbx-aaaaaaaaaaaaaaaaaaaa"
	for username, want := range map[string]string{
		unknown:        "bex: sandbox " + unknown + " not found.\n",
		ended:          "bex: sandbox " + ended + " was terminated at 2026-12-24T10:00:00Z.\n",
		denied:         "bex: you don't have permission to open a shell in sandbox " + denied + ".\n",
		unknown + "-0": "bex: " + unknown + "-0 is not a sandbox ID; use the sandbox's ID, " + unknown + ", as the SSH username.\n",
		notXID:         "bex: sandbox " + notXID + " not found.\n",
		notXID + "-0":  "bex: sandbox " + notXID + "-0 not found.\n",
	} {
		if got := g.refused(t, username); got != want {
			t.Errorf("ssh %s@: banner %q, want %q", username, got, want)
		}
	}
	if g.executor.Command != nil {
		t.Fatalf("a refused login reached Kubernetes: %q", g.executor.Command)
	}
	if banner := startSandboxGateway(t, nil, nil).refused(t, unknown); banner != "bex: SSH into sandboxes is unavailable right now.\n" {
		t.Fatalf("no verb wired: banner %q", banner)
	}
	// A login requirement is told as on every other target.
	asker.Set(denied, agentsession.SandboxSSHResponse{SandboxID: denied, Refusal: agentsession.SandboxSSHLogin, Code: core.CodeWorkspaceTwoFactorRequired})
	if got := g.refused(t, denied); !strings.Contains(got, "requires two-factor authentication") {
		t.Fatalf("a login requirement: banner %q", got)
	}
}

// A key enrolled by a bex API key whose grant does not cover Sandbox
// execution is not told about the sandbox: it gets the bare refusal.
func TestSSHKeyOwnerWithoutSandboxExecutionIsNotToldAboutTheSandbox(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	grants := &gatewaytest.KeyGrants{}
	grants.Set("user-1", "services:read_write")
	g := startSandboxGateway(t, asker, func(s *Server) { s.KeyGrants = &sshgateway.KeyGrantGate{Asker: grants.Client(t)} })
	if banner := g.refused(t, ids.New(ids.Sandbox)); banner != "" {
		t.Fatalf("banner = %q, want the bare refusal", banner)
	}
}

// A sandbox still resuming when the handshake must end holds the login: the
// client is told it resumes, and its command runs once the sandbox does.
func TestSSHIntoAResumingSandboxWaitsForIt(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	sbx := ids.New(ids.Sandbox)
	resuming := agentsession.SandboxSSHResponse{SandboxID: sbx, WorkspaceID: "tea-a", Resuming: true}
	asker.Set(sbx, resuming, resuming, resuming,
		agentsession.SandboxSSHResponse{SandboxID: sbx, WorkspaceID: "tea-a", Namespace: "tea-a-sandbox", PodName: "os-1-0"})
	g := startSandboxGateway(t, asker, nil)
	code, banner := g.run(t, sbx, "echo ok")
	if code != 0 || banner != "bex: sandbox "+sbx+" is resuming. This connection continues once it runs.\n" {
		t.Fatalf("exit %d, banner %q", code, banner)
	}
	if g.executor.Target.PodName != "os-1-0" {
		t.Fatalf("the command ran on %+v", g.executor.Target)
	}
	if held, _ := g.holds.state(); len(held) != 1 || held[0].PodName != "os-1-0" {
		t.Fatalf("holds = %+v, want the resumed pod held", held)
	}
	// A resume that fails ends the wait, and the channel says why.
	failed := ids.New(ids.Sandbox)
	asker.Set(failed, agentsession.SandboxSSHResponse{SandboxID: failed, WorkspaceID: "tea-a", Resuming: true},
		agentsession.SandboxSSHResponse{SandboxID: failed, Refusal: agentsession.SandboxSSHRefused, Code: "SANDBOX_RESUME_FAILED", Message: "sandbox " + failed + " failed to resume"})
	client, _, err := dialWithBanner(g.addr, failed, g.signer)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.NewSession(); err == nil || !strings.Contains(err.Error(), "failed to resume") {
		t.Fatalf("a session on a sandbox that failed to resume = %v", err)
	}
}

// An sbx- connection is one shell or one command: a second session channel,
// `ssh -L`, `sftp`, `scp`, agent and X11 forwarding and `ssh -R` are refused,
// and none reaches Kubernetes.
func TestSSHIntoASandboxTakesOneShellAndNothingElse(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	sbx := ids.New(ids.Sandbox)
	asker.Running(sbx, "tea-a", "os-1")
	g := startSandboxGateway(t, asker, nil)
	g.executor.Block = true
	g.executor.Started = make(chan struct{}, 1)
	client, _, err := dialWithBanner(g.addr, sbx, g.signer)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if _, err := client.Dial("tcp", "127.0.0.1:5432"); err == nil {
		t.Fatal("ssh -L reached the sandbox")
	}
	if ok, _, _ := client.SendRequest("tcpip-forward", true, ssh.Marshal(struct {
		Addr string
		Port uint32
	}{"127.0.0.1", 8080})); ok {
		t.Fatal("ssh -R was accepted")
	}
	for _, refuse := range []func(*ssh.Session) error{
		func(s *ssh.Session) error { return s.RequestSubsystem("sftp") },
		func(s *ssh.Session) error { return s.Start("scp -t /tmp") },
		func(s *ssh.Session) error {
			if ok, err := s.SendRequest("auth-agent-req@openssh.com", true, nil); ok || err != nil {
				return nil
			}
			return errors.New("refused")
		},
		func(s *ssh.Session) error {
			if ok, err := s.SendRequest("x11-req", true, ssh.Marshal(struct {
				Single   bool
				Protocol string
				Cookie   string
				Screen   uint32
			}{false, "MIT-MAGIC-COOKIE-1", "00", 0})); ok || err != nil {
				return nil
			}
			return errors.New("refused")
		},
	} {
		// Each on a connection of its own: a connection's one session
		// channel, closed unused, takes no other (serveService).
		other, _, err := dialWithBanner(g.addr, sbx, g.signer)
		if err != nil {
			t.Fatal(err)
		}
		session, err := other.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		if err := refuse(session); err == nil {
			t.Fatal("a file transfer or a forwarding request was accepted")
		}
		session.Close()
		other.Close()
	}
	if g.executor.Command != nil {
		t.Fatalf("a refused request reached Kubernetes: %q", g.executor.Command)
	}
	first, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Start("sleep 600"); err != nil {
		t.Fatal(err)
	}
	<-g.executor.Started
	if _, err := client.NewSession(); err == nil {
		t.Fatal("a second session channel opened beside a running shell")
	}
}

// A revalidation that reads the sandbox no longer running (someone suspended
// it under the shell) ends the session, and never resumes it.
func TestSandboxSuspendedUnderTheShellEndsTheSession(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	sbx := ids.New(ids.Sandbox)
	asker.Running(sbx, "tea-a", "os-1")
	g := startSandboxGateway(t, asker, func(s *Server) { s.RevalidateInterval = 5 * time.Millisecond })
	g.executor.Block = true
	g.executor.Started = make(chan struct{}, 1)
	g.executor.Stopped = make(chan error, 1)
	client, _, err := dialWithBanner(g.addr, sbx, g.signer)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Start("sleep 600"); err != nil {
		t.Fatal(err)
	}
	<-g.executor.Started
	before := len(asker.Asked())
	asker.Set(sbx, agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHRefused, Code: "sandbox_not_running", Message: "sandbox " + sbx + " is suspended"})
	select {
	case <-g.executor.Stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the shell outlived its sandbox's suspension")
	}
	for _, q := range asker.Asked()[before:] {
		if q.Wake {
			t.Fatal("a revalidation asked to resume the sandbox")
		}
	}
}
