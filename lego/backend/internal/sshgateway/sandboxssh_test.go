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

package sshgateway

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// sandboxssh_test.go: the sandbox resolver both transports share
// (w8-routine/m991).

func callerCtx(fingerprint string) context.Context {
	return WithSandboxCaller(context.Background(), SandboxCaller{SandboxSSHCaller: agentsession.SandboxSSHCaller{Subject: "user-1", Fingerprint: fingerprint}})
}

// A running sandbox is its pod: <id>-0 in <workspace>-sandbox, container
// sandbox, marked a hosted sandbox. The question carries the caller, the wake
// only when the transport asked for it, and a ticket's workspace.
func TestSandboxResolverAnswersTheSandboxsPod(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	sbx := ids.New(ids.Sandbox)
	asker.Running(sbx, "tea-a", "os-1")
	r := &SandboxResolver{Asker: asker}
	target, err := r.ResolveSSHSession(WithSandboxWake(callerCtx("SHA256:k")), sbx)
	want := apps.SSHInstanceTarget{ID: sbx, ServiceID: sbx, OwnerID: "tea-a", Namespace: "tea-a-sandbox", PodName: "os-1-0", Container: "sandbox", HostedSandbox: true}
	if err != nil || target != want {
		t.Fatalf("ResolveSSHSession = %+v, %v; want %+v", target, err, want)
	}
	ticketCtx := WithSandboxCaller(core.WithRequestOrigin(context.Background(), core.RequestOrigin{SourceIP: "203.0.113.7"}),
		SandboxCaller{WorkspaceID: "tea-a", SandboxSSHCaller: agentsession.SandboxSSHCaller{Subject: "user-1", Ticket: "tkt"}})
	if _, err := r.ResolveSSHSession(ticketCtx, sbx); err != nil {
		t.Fatal(err)
	}
	asked := asker.Asked()
	if len(asked) != 2 || !asked[0].Wake || asked[0].Fingerprint != "SHA256:k" || asked[1].Wake || asked[1].Ticket != "tkt" || asked[1].WorkspaceID != "tea-a" || asked[1].SourceIP != "203.0.113.7" {
		t.Fatalf("questions = %+v", asked)
	}
}

// Each refusal reaches the transports as what they classify by, with the
// sentence the client is told; a resume in flight and a login requirement as
// their own; no answer as an error that is none of them. A suffixed username, the
// pod's name, is refused without asking, and so is a question naming no
// caller; with no verb, SSH into sandboxes is unavailable.
func TestSandboxResolverRefusals(t *testing.T) {
	sbx := ids.New(ids.Sandbox)
	for name, tc := range map[string]struct {
		answer agentsession.SandboxSSHResponse
		class  error
		says   string
	}{
		"forbidden":   {agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHForbidden}, core.ErrForbidden, "you don't have permission to open a shell in sandbox " + sbx},
		"not found":   {agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHNotFound}, core.ErrNotFound, "sandbox " + sbx + " not found"},
		"unavailable": {agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHUnavailable}, core.ErrUnavailable, "SSH into sandboxes is unavailable right now"},
		"terminated": {agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHRefused, Code: "sandbox_not_running", Message: "sandbox " + sbx + " was terminated at 2026-12-24T10:00:00Z.\n"},
			core.ErrConflict, "sandbox " + sbx + " was terminated at 2026-12-24T10:00:00Z"},
	} {
		t.Run(name, func(t *testing.T) {
			asker := &gatewaytest.Sandboxes{}
			asker.Set(sbx, tc.answer)
			_, err := (&SandboxResolver{Asker: asker}).ResolveSSHSession(callerCtx("SHA256:k"), sbx)
			var refusal *SandboxRefusal
			if !errors.As(err, &refusal) || !errors.Is(err, tc.class) || refusal.Message != tc.says {
				t.Fatalf("err = %v (%T), want a %v refusal saying %q", err, err, tc.class, tc.says)
			}
		})
	}
	asker := &gatewaytest.Sandboxes{}
	r := &SandboxResolver{Asker: asker}
	asker.Set(sbx, agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHLogin, Code: core.CodeWorkspaceTwoFactorRequired})
	if _, err := r.ResolveSSHSession(callerCtx("SHA256:k"), sbx); func() bool { _, ok := core.LoginRefusalOf(err); return !ok }() {
		t.Fatalf("a login requirement = %v, want the login refusal", err)
	}
	asker.Set(sbx, agentsession.SandboxSSHResponse{SandboxID: sbx, WorkspaceID: "tea-a", Resuming: true})
	if _, err := r.ResolveSSHSession(callerCtx("SHA256:k"), sbx); func() bool { ws, ok := IsSandboxResuming(err); return !ok || ws != "tea-a" }() {
		t.Fatalf("a resume in flight = %v, want resuming in tea-a", err)
	}
	asker.Fail(errors.New("bex-api down"))
	var none *SandboxRefusal
	if _, err := r.ResolveSSHSession(callerCtx("SHA256:k"), sbx); err == nil || errors.As(err, &none) {
		t.Fatalf("no answer = %v, want an error that is not a refusal", err)
	}
	asked := len(asker.Asked())
	_, err := r.ResolveSSHSession(callerCtx("SHA256:k"), sbx+"-0")
	var refusal *SandboxRefusal
	if !errors.As(err, &refusal) || refusal.Reason != SandboxRefusalNotAnID || !strings.Contains(refusal.Message, "use the sandbox's ID, "+sbx) {
		t.Fatalf("a pod name as the username = %v, want it told to use the sandbox's ID", err)
	}
	// An id's shape whose xid does not decode names no sandbox: it is not
	// found, as an unknown id is, rather than advised back to the caller.
	for _, username := range []string{"sbx-aaaaaaaaaaaaaaaaaaaa", "sbx-aaaaaaaaaaaaaaaaaaaa-0"} {
		_, err := r.ResolveSSHSession(callerCtx("SHA256:k"), username)
		if !errors.As(err, &refusal) || refusal.Reason != SandboxRefusalNotFound || refusal.Message != "sandbox "+username+" not found" {
			t.Fatalf("%s = %v, want not found", username, err)
		}
	}
	if _, err := r.ResolveSSHSession(context.Background(), sbx); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("no caller = %v, want forbidden", err)
	}
	if got := len(asker.Asked()); got != asked {
		t.Fatalf("%d questions reached bex-api for a refused username or no caller", got-asked)
	}
	if _, err := (&SandboxResolver{}).ResolveSSHSession(callerCtx("SHA256:k"), sbx); !errors.As(err, &refusal) || refusal.Reason != SandboxRefusalUnavailable {
		t.Fatalf("no verb = %v, want unavailable", err)
	}
}

// The hold touches while the shell is open and once more when it ends, on a
// context the shell's end does not cancel, and not after. A session's
// sandbox, which never idles, and a target that is no sandbox are not held.
func TestSandboxHoldBeatsWhileOpenAndTouchesAtTheEnd(t *testing.T) {
	asker := &gatewaytest.Sandboxes{}
	held := asker.Held()
	sbx := ids.New(ids.Sandbox)
	target := apps.SSHInstanceTarget{ID: sbx, OwnerID: "tea-a", PodName: "os-1-0", HostedSandbox: true}
	ctx, cancel := context.WithCancel(callerCtx("SHA256:k"))
	stop := holdSandbox(ctx, asker, time.Millisecond, agentsession.SandboxSSHHoldRequest{SandboxID: sbx, WorkspaceID: "tea-a", SubstrateID: "os-1",
		SandboxSSHCaller: agentsession.SandboxSSHCaller{Subject: "user-1", Fingerprint: "SHA256:k"}})
	for range 3 {
		select {
		case req := <-held:
			if req.SubstrateID != "os-1" || req.WorkspaceID != "tea-a" || req.Fingerprint != "SHA256:k" {
				t.Fatalf("touch = %+v", req)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no beat while the shell was open")
		}
	}
	cancel() // the connection ended
	stop()
	n := len(asker.Holds())
	time.Sleep(20 * time.Millisecond)
	if got := len(asker.Holds()); got != n {
		t.Fatalf("%d touches after the end", got-n)
	}
	if last := asker.Holds()[n-1]; last.SandboxID != sbx {
		t.Fatalf("the closing touch = %+v", last)
	}

	r := &SandboxResolver{Asker: asker}
	before := len(asker.Holds())
	for name, tgt := range map[string]apps.SSHInstanceTarget{
		"a session's sandbox": {ID: sbx, OwnerID: "tea-a", PodName: "os-1-0", HostedSandbox: true, SessionBound: true},
		"a service":           {ID: "srv-1", OwnerID: "tea-a", PodName: "web-0"},
	} {
		r.Hold(callerCtx("SHA256:k"), tgt)()
		if got := len(asker.Holds()); got != before {
			t.Fatalf("%s was held", name)
		}
	}
	r.Hold(callerCtx("SHA256:k"), target)()
	if got := asker.Holds(); len(got) != before+1 || got[before].SubstrateID != "os-1" {
		t.Fatalf("a sandbox's hold = %+v, want its closing touch", got[before:])
	}
}

// The shell script starts where `sandboxes exec` commands start: a session's
// sandbox in its checkout, any other in its starting directory, which a
// sandbox with no record (this host) takes from $HOME, else /.
func TestHostedSandboxCommandStartsWhereAnExecStarts(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	home := t.TempDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	run := func(target apps.SSHInstanceTarget, env ...string) string {
		argv := HostedSandboxCommand(target, "exec", "pwd; echo $0")
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v: %s", argv, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	lines := strings.Split(run(apps.SSHInstanceTarget{HostedSandbox: true}, "HOME="+home), "\n")
	if lines[0] != home || !strings.HasSuffix(lines[1], "sh") {
		t.Fatalf("a sandbox's command ran in %q under %q, want $HOME under bash or sh", lines[0], lines[1])
	}
	if got := strings.Split(run(apps.SSHInstanceTarget{HostedSandbox: true}, "HOME="), "\n")[0]; got != "/" {
		t.Fatalf("a sandbox with no start directory ran in %q, want /", got)
	}
	got := strings.Split(run(apps.SSHInstanceTarget{HostedSandbox: true, SessionBound: true}, "HOME="+home), "\n")[0]
	if _, err := os.Stat(sandboxdir.SessionWorkdir); err != nil && got != "/" {
		t.Fatalf("a session's sandbox without %s ran in %q, want /", sandboxdir.SessionWorkdir, got)
	}
}
