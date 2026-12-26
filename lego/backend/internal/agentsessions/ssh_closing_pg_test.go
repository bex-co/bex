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

package agentsessions

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// An SSH login while a finished session's sandbox closes (ADR054 D9). The
// gateway reads the session, which names that sandbox until the close is
// recorded, and asks bex-api whether it is closing: such a login wakes the
// session, as one into a closed session does, and is never sent to the
// closing sandbox's pod.

// sshGateway is the gateway's half over the env: the resolver of logins and
// Terminals, which asks the env's bex-api through its verb, and how many
// questions it asked.
func (e *retainEnv) sshGateway(t *testing.T) (*SSHResolver, *int) {
	t.Helper()
	asked := 0
	srv := httptest.NewServer(&agentsession.SessionSandboxHandler{Secret: []byte("exec-secret"), Closing: e.svc.SandboxClosing, Nonce: e.pg})
	t.Cleanup(srv.Close)
	client := &agentsession.SessionSandboxClient{URL: srv.URL, Secret: []byte("exec-secret")}
	return &SSHResolver{Base: &core.Base{Authz: e.svc.Authz}, Store: e.pg,
		Closing: func(ctx context.Context, sessionID, sandboxID string) (bool, error) {
			asked++
			return client.Closing(ctx, sessionID, sandboxID)
		}}, &asked
}

// login is what an SSH login as subject finds: the pod it opens, or the state
// of the session's sandbox (SSHSandboxClosed, SSHSandboxStarting).
func (e *retainEnv) login(r *SSHResolver, subject string) (pod, state string, err error) {
	target, err := r.ResolveSSHSession(sshgateway.WithSandboxWake(caller(subject)), e.id)
	_, state, _ = SSHNoSandbox(err)
	return target.PodName, state, err
}

func (e *retainEnv) wantLogin(t *testing.T, r *SSHResolver, when, wantPod, wantState string) {
	t.Helper()
	if pod, state, err := e.login(r, "alice"); pod != wantPod || state != wantState {
		t.Fatalf("a login %s = pod %q, sandbox %q (%v); want pod %q, sandbox %q", when, pod, state, err, wantPod, wantState)
	}
}

func TestALoginWhileTheDiskIsSavedWaitsForTheNextSandboxPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(undeliveredGit))
	e.terminal(t)
	gateway, _ := e.sshGateway(t)
	waker, keys := e.wakeVerb(t, "alice")
	e.wantLogin(t, gateway, "before the close", closing+"-0", "")
	if e.session(t).EditorSandbox() {
		t.Fatal("a login into a sandbox that is up marked it as an editor's")
	}

	// The save has begun, and the pod still runs: only bex-api knows.
	entered, finish := e.holdSave()
	e.idleOut(t)
	<-entered
	saving := e.live(t)
	if row := e.session(t); row.SandboxID != closing || e.lc.ended[closing] {
		t.Fatalf("during the save = %+v, want the closing sandbox named and its pod standing", row)
	}
	pending := e.starts()
	for _, when := range []string{"while the disk is saved", "at the same time"} {
		e.wantLogin(t, gateway, when, "", SSHSandboxClosed)
	}
	for range 2 {
		if out := e.wake(t, waker, "alice", keys["alice"]); out.Phase != PhaseResuming {
			t.Fatalf("wake during the save = %+v, want resuming", out)
		}
	}
	if len(*pending) != 1 {
		t.Fatalf("two logins at once made %d starts, want one", len(*pending))
	}
	e.wantLogin(t, gateway, "after the wake", "", SSHSandboxStarting)

	finish()
	e.lc.end(closing) // as the save ends it
	(*pending)[0]()
	e.wantLogin(t, gateway, "before the checkout is ready", "", SSHSandboxStarting)
	e.lc.status = readyStatus
	e.settle(t)
	next := e.session(t).SandboxID
	if next == closing || e.lc.created != 2 || e.lc.image.ID != saving.ID {
		t.Fatalf("after the start: sandbox %s created=%d image %+v, want one new sandbox on the saved disk %s", next, e.lc.created, e.lc.image, saving.ID)
	}
	e.wantLogin(t, gateway, "once it is up", next+"-0", "")
}

func TestALoginAsksWhetherAFinishedSessionsSandboxIsClosingPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(undeliveredGit))
	e.terminal(t)
	gateway, asked := e.sshGateway(t)
	waker, keys := e.wakeVerb(t, "alice", "sensitive")
	pending := e.starts()
	e.lc.end(closing)
	e.wantLogin(t, gateway, "after the sandbox ended", "", SSHSandboxClosed)

	// The wake needs what resume needs, and a caller who may not view the
	// session learns nothing.
	if _, state, _ := e.login(gateway, "sensitive"); state != SSHSandboxClosed {
		t.Fatalf("a login by a member who may not start it = sandbox %q, want closed", state)
	}
	if out := e.wake(t, waker, "sensitive", keys["sensitive"]); out.Refusal != agentsession.SessionWakeForbidden || len(*pending) != 0 {
		t.Fatalf("their wake = %+v with %d starts, want forbidden and none", out, len(*pending))
	}
	before := *asked
	if _, _, err := e.login(gateway, "contrib"); !errors.Is(err, core.ErrForbidden) || *asked != before {
		t.Fatalf("a login by a contributor = %v after %d questions, want forbidden before any", err, *asked-before)
	}

	// A shell that is open is not asked about, on any later check of it.
	if target, err := gateway.ResolveSSHSession(caller("alice"), e.id); err != nil || target.PodName != closing+"-0" || *asked != before {
		t.Fatalf("a revalidation = %+v / %v after %d questions, want the session's sandbox and none", target, err, *asked-before)
	}

	// When the runtime cannot say, or bex-api does not answer, the login opens
	// the sandbox the session names.
	e.lc.upErr = errors.New("the runtime did not answer")
	e.wantLogin(t, gateway, "the runtime cannot judge", closing+"-0", "")
	e.lc.upErr = nil
	verb := gateway.Closing
	gateway.Closing = func(context.Context, string, string) (bool, error) { return true, errors.New("status 404") }
	e.wantLogin(t, gateway, "bex-api does not answer", closing+"-0", "")
	gateway.Closing = verb

	// A start that died gives the closing sandbox back: the login that waited
	// for it still finds none, unless that sandbox runs on.
	if out := e.wake(t, waker, "alice", keys["alice"]); out.Phase != PhaseResuming || len(*pending) != 1 {
		t.Fatalf("wake = %+v with %d starts, want resuming with one", out, len(*pending))
	}
	if closed, err := e.svc.SandboxClosing(context.Background(), e.id, closing); err != nil || !closed {
		t.Fatalf("a sandbox the session no longer names = closing %t / %v, want it closing", closed, err)
	}
	if _, err := e.pg.SettleAgentSessionEditorStart(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	if row := e.session(t); row.SandboxID != closing {
		t.Fatalf("after the start = %+v, want the closing sandbox given back", row)
	}
	e.wantLogin(t, gateway, "after a start that gave it back", "", SSHSandboxClosed)
	delete(e.lc.ended, closing)
	e.wantLogin(t, gateway, "after its save failed and it runs on", closing+"-0", "")
}
