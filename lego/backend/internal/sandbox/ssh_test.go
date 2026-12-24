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

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// ssh_test.go: `ssh <sandbox-id>@ssh.bex.co` and the drawer's Shell resolve
// and hold their sandbox through the gate `sandboxes exec` runs
// (w8-routine/m991).

// newSSHFixture is the idle fixture with one sandbox, os-1, public id sbx,
// in state, with an idle timeout of idle seconds.
func newSSHFixture(t *testing.T, state, idle string) (*idleFixture, string) {
	t.Helper()
	f := newIdleFixture(t)
	sbx := id.New(id.Sandbox)
	f.os.add("os-1", state, f.now.Add(-time.Hour), idle, map[string]string{metadataPublicID: sbx})
	return f, sbx
}

// A login reaches a running sandbox by its public id: its workspace and
// OpenSandbox id, which name its pod, and the activity it records restarts
// the idle window, as a command does.
func TestResolveSSHReachesARunningSandbox(t *testing.T) {
	f, sbx := newSSHFixture(t, "Running", "900")
	target, err := f.svc.ResolveSSH(callerCtx(), "", sbx, true)
	want := agentsession.SandboxSSHTarget{WorkspaceID: "tea-a", SubstrateID: "os-1"}
	if err != nil || target != want {
		t.Fatalf("ResolveSSH = %+v, %v; want %+v", target, err, want)
	}
	if n := f.activity.touchCount("os-1"); n != 1 {
		t.Fatalf("a login touched activity %d times, want once", n)
	}
	// A revalidation runs the gate and touches nothing.
	if _, err := f.svc.ResolveSSH(callerCtx(), "", sbx, false); err != nil {
		t.Fatal(err)
	}
	if n := f.activity.touchCount("os-1"); n != 1 {
		t.Fatalf("a revalidation touched activity (%d touches)", n)
	}
}

// A login to a suspended sandbox resumes it through wake-on-exec's path and
// reaches it once it runs; a revalidation of a sandbox someone suspended
// under the shell resumes nothing and refuses it.
func TestResolveSSHWakesASuspendedSandboxOnlyForALogin(t *testing.T) {
	f, sbx := newSSHFixture(t, "Paused", "900")
	_, err := f.svc.ResolveSSH(callerCtx(), "", sbx, false)
	wantCode(t, err, CodeSandboxNotRunning)
	if !strings.Contains(err.Error(), "is suspended") {
		t.Fatalf("refusal = %q, want it to say the sandbox is suspended", err)
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 || f.activity.touchCount("os-1") != 0 {
		t.Fatalf("a revalidation resumed (%v) or touched (%d) the sandbox", calls, f.activity.touchCount("os-1"))
	}

	target, err := f.svc.ResolveSSH(callerCtx(), "", sbx, true)
	if err != nil || target.Resuming || target.SubstrateID != "os-1" {
		t.Fatalf("a login to a suspended sandbox = %+v, %v; want it resumed and reached", target, err)
	}
	if calls := f.os.lifecycleCalls(); !slices.Equal(calls, []string{"resume os-1"}) {
		t.Fatalf("lifecycle calls = %v, want one resume", calls)
	}
	if got := f.phases(sbx); len(got) == 0 || got[len(got)-1] != "resuming" {
		t.Fatalf("meter phases = %v, want the resume metered", got)
	}
}

// A woken sandbox that does not run within the login's wait answers
// resuming, with its workspace, and the gateway holds the login.
func TestResolveSSHAnswersResumingPastTheLoginWait(t *testing.T) {
	f, sbx := newSSHFixture(t, "Paused", "900")
	f.svc.Base.Clock = nil // real time, so the wait's deadline passes
	f.os.set("os-1", func(b *fakeBox) { b.stuck = true })
	saved := sshLoginResumeWait
	sshLoginResumeWait = 30 * time.Millisecond
	t.Cleanup(func() { sshLoginResumeWait = saved })
	target, err := f.svc.ResolveSSH(callerCtx(), "", sbx, true)
	if err != nil || !target.Resuming || target.WorkspaceID != "tea-a" {
		t.Fatalf("ResolveSSH = %+v, %v; want resuming in tea-a", target, err)
	}
}

// Every refusal is the one `sandboxes exec` answers: an ended sandbox names
// how it ended, and an id no workspace of the caller holds is not found.
func TestResolveSSHRefusesWhatAnExecRefuses(t *testing.T) {
	f, sbx := newSSHFixture(t, "Terminated", "900")
	_, err := f.svc.ResolveSSH(callerCtx(), "", sbx, true)
	wantCode(t, err, CodeSandboxNotRunning)
	if !strings.Contains(err.Error(), "was terminated") {
		t.Fatalf("refusal = %q, want it to say the sandbox was terminated", err)
	}
	_, err = f.svc.ResolveSSH(callerCtx(), "", id.New(id.Sandbox), true)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("an unknown id = %v, want not found", err)
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("a refused login drove the lifecycle: %v", calls)
	}
}

// A member without can_create is refused before anything is read, so a
// refused login never resumes the sandbox, and it says nothing of whether
// the id exists.
func TestResolveSSHAuthorizesBeforeItReads(t *testing.T) {
	f, sbx := newSSHFixture(t, "Paused", "900")
	f.svc.Authz = denyChecker{}
	for _, name := range []string{sbx, id.New(id.Sandbox)} {
		if _, err := f.svc.ResolveSSH(callerCtx(), "", name, true); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("ResolveSSH(%s) = %v, want forbidden", name, err)
		}
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 || f.activity.touchCount("os-1") != 0 {
		t.Fatalf("a refused login resumed (%v) or touched the sandbox", calls)
	}
	if err := f.svc.HoldSSH(callerCtx(), "tea-a", "os-1"); !errors.Is(err, core.ErrForbidden) || f.activity.touchCount("os-1") != 0 {
		t.Fatalf("a refused hold = %v, touches %d", err, f.activity.touchCount("os-1"))
	}
}

// An open shell's beats keep a sandbox with the shortest idle timeout out of
// the sweeper's claim, and it is claimed one idle window after the last
// touch: the closing one, or the last beat of a gateway that then stopped.
func TestHoldSSHKeepsAnOpenShellsSandboxActive(t *testing.T) {
	f, _ := newSSHFixture(t, "Running", "60")
	f.now = f.now.Add(-time.Hour + 30*time.Second) // created 30 s ago
	for range 6 {                                  // two minutes of beats
		if err := f.svc.HoldSSH(callerCtx(), "tea-a", "os-1"); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(activityHeartbeat)
		if n := f.sweeper.Sweep(context.Background()); n != 0 {
			t.Fatalf("the sweeper suspended a sandbox an open shell holds (%d)", n)
		}
	}
	// The beats stop (the shell closed, or its gateway crashed): the
	// sandbox idles one window after the last touch.
	f.now = f.now.Add(time.Duration(minIdleTimeout)*time.Second - activityHeartbeat - time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("the sweeper suspended the sandbox before its idle window passed (%d)", n)
	}
	f.now = f.now.Add(2 * time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("the sweeper suspended %d sandboxes one idle window after the last touch, want 1", n)
	}
}

// The same against the control plane's Postgres, whose claim the sweeper
// takes on every bex-api replica: an open shell's beats keep a sandbox with
// the shortest idle timeout from being claimed, and the claim comes one
// window after the last touch, whether the shell closed or its gateway
// stopped beating.
func TestHoldSSHKeepsAnOpenShellsSandboxActivePG(t *testing.T) {
	st := openGroupsPG(t)
	stamp := time.Now().UnixNano()
	tenant, err := st.CreateWorkspace(context.Background(), fmt.Sprintf("sbx-ssh-%d", stamp), store.PlanHobby, fmt.Sprintf("sbx-ssh-owner-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	f, _ := newSSHFixture(t, "Running", "60")
	f.svc.Base.Workspace = fakeWorkspace{"id-a": tenant.ID}
	f.meter.keys = []store.SandboxTenantKey{{WorkspaceID: tenant.ID, APIKey: "key-a"}}
	f.os.set("os-1", func(b *fakeBox) { b.metadata[metadataWorkspace] = tenant.ID })
	f.svc.Activity = st
	f.now = f.now.Add(-time.Hour + 30*time.Second) // created 30 s ago
	for range 6 {
		if err := f.svc.HoldSSH(callerCtx(), tenant.ID, "os-1"); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(activityHeartbeat)
		if n := f.sweeper.Sweep(context.Background()); n != 0 {
			t.Fatalf("the sweeper claimed a sandbox an open shell holds (%d)", n)
		}
	}
	f.now = f.now.Add(time.Duration(minIdleTimeout)*time.Second - activityHeartbeat - time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("the sweeper claimed the sandbox before its idle window passed (%d)", n)
	}
	f.now = f.now.Add(2 * time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("the sweeper claimed %d sandboxes one idle window after the last touch, want 1", n)
	}
}
