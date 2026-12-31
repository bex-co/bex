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
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Every bex-api replica runs a Completer, and each settles sessions from a list
// it read up to a whole pass earlier. So one may still hold a turn that another
// replica settled since, and it must settle nothing that came after that turn.

// behindEnd is one end a replica that still holds turn 1 can read for it.
// prepare, when set, readies the environment before turn 1 settles, and read is
// what the replica that is behind then gets from turn 1's sandbox.
type behindEnd struct {
	prepare func(*testing.T, *retainEnv)
	read    func(*retainEnv)
}

var behindEnds = map[string]behindEnd{
	"failed":    {read: func(e *retainEnv) { e.lc.status = failedStatus(nil) }},
	"completed": {read: func(e *retainEnv) { e.lc.status = succeededStatus(true) }},
	"gone": {read: func(e *retainEnv) {
		e.lc.status, e.lc.statusErr = "", fmt.Errorf("%w: gone", core.ErrNotFound)
	}},
	"interrupted": {
		prepare: func(t *testing.T, e *retainEnv) { e.stop(t) },
		read:    func(e *retainEnv) { e.lc.status = interruptedStatus(statusGit{}) },
	},
	"interrupted with an editor open": {
		prepare: func(t *testing.T, e *retainEnv) { e.stop(t); e.c.Store = sshOpenStore{e.pg} },
		read:    func(e *retainEnv) { e.lc.status = interruptedStatus(statusGit{}) },
	},
	"past its limit": {read: func(e *retainEnv) {
		e.lc.status = `{"state":"running"}`
		e.clock.Advance(24 * time.Hour)
	}},
}

// settled is a session whose first turn another replica settled, and the session
// as the replica that is behind still holds it.
func (end behindEnd) settled(t *testing.T) (*retainEnv, store.AgentSession) {
	t.Helper()
	e := newRetainEnv(t)
	e.lc.status = succeededStatus(true)
	if end.prepare != nil {
		end.prepare(t, e)
	}
	behind := e.session(t)
	e.settle(t)
	return e, behind
}

// The turn a message began goes on, while it starts and once it runs, and is
// then settled by its own end.
func TestAReplicaThatIsBehindLeavesTheNextTurnAlone(t *testing.T) {
	for name, end := range behindEnds {
		t.Run(name, func(t *testing.T) {
			e, behind := end.settled(t)
			run := e.svc.dispatchRunner
			var dispatches []func()
			e.svc.dispatchRunner = func(fn func()) { dispatches = append(dispatches, fn) }
			e.send(t, "alice", "carry on")
			end.read(e)
			leftAlone := func(phase string) {
				t.Helper()
				before, turn := e.session(t), e.turn(t, 2)
				if before.Turns != 2 || before.Phase != phase {
					t.Fatalf("session = %s turn %d, want turn 2 %s", before.Phase, before.Turns, phase)
				}
				e.c.finalize(context.Background(), behind)
				if after := e.session(t); !reflect.DeepEqual(after, before) {
					t.Fatalf("turn 2 while %s = %s %q, want it left as it was", phase, after.Phase, after.FailureReason)
				}
				if after := e.turn(t, 2); !reflect.DeepEqual(after, turn) {
					t.Fatalf("turn 2's record while %s = %+v, want %+v", phase, after, turn)
				}
			}
			leftAlone(PhaseRedispatching)
			e.svc.dispatchRunner = run
			for _, dispatch := range dispatches {
				dispatch()
			}
			leftAlone(PhaseRunning)

			e.lc.statusErr = nil
			e.finished(t, succeededStatus(true))
			if row := e.session(t); row.Phase != PhaseCompleted || row.Turns != 2 || e.turn(t, 2).CompletedAt == nil {
				t.Fatalf("after its own end = %s turn %d, want turn 2 completed", row.Phase, row.Turns)
			}
		})
	}
}

// A resume starts an editor's sandbox on the session and begins no turn, so the
// session still reads the turn that settled.
func TestAReplicaThatIsBehindLeavesTheEditorStartAlone(t *testing.T) {
	for name, end := range behindEnds {
		t.Run(name, func(t *testing.T) {
			e, behind := end.settled(t)
			e.c.Store = e.pg // an open editor closes, and the sandbox with it
			e.idleOut(t)
			e.svc.dispatchRunner = func(func()) {}
			if _, err := e.svc.Resume(caller("alice"), e.id); err != nil {
				t.Fatal(err)
			}
			before := e.session(t)
			if before.Phase != PhaseResuming {
				t.Fatalf("after the resume = %s, want resuming", before.Phase)
			}
			end.read(e)
			e.c.finalize(context.Background(), behind)
			if after := e.session(t); !reflect.DeepEqual(after, before) {
				t.Fatalf("the editor's start = %s %q, want it left as it was", after.Phase, after.FailureReason)
			}
		})
	}
}

// An editor's start is settled from the same list. A replica that still holds
// one another replica settled leaves the start a later resume began alone,
// while it has no sandbox and once it has one, and that start is then settled
// by its own end.
func TestAReplicaThatIsBehindLeavesTheNextEditorStartAlone(t *testing.T) {
	// Each leaves the session on a first start that is over.
	firstStarts := map[string]func(*testing.T) *retainEnv{
		"its sandbox is gone": func(t *testing.T) *retainEnv {
			e := editorEnv(t, gitStatus(statusGit{}))
			e.resume(t)
			e.lc.statusErr = fmt.Errorf("%w: gone", core.ErrNotFound)
			return e
		},
		"it bound none": func(t *testing.T) *retainEnv {
			e := editorEnv(t, gitStatus(statusGit{}))
			e.starts() // never run
			e.resume(t)
			return e
		},
		"it bound none and gives the closing one back": func(t *testing.T) *retainEnv {
			e, closing := openEnv(t, gitStatus(statusGit{}))
			e.lc.end(closing)
			e.starts() // never run
			e.resume(t)
			return e
		},
	}
	for name, begin := range firstStarts {
		t.Run(name, func(t *testing.T) {
			e := begin(t)
			behind := e.session(t)
			e.c.Now = func() time.Time { return behind.UpdatedAt.Add(editorStartBound) }
			e.settle(t)
			if row := e.session(t); behind.Phase != PhaseResuming || row.Phase != PhaseCompleted {
				t.Fatalf("the first start went from %s to %s, want resuming to completed", behind.Phase, row.Phase)
			}

			pending := e.starts()
			e.resume(t)
			leftAlone := func(when string, bound bool) {
				t.Helper()
				before := e.session(t)
				if before.Phase != PhaseResuming || before.EditorSandbox() != bound {
					t.Fatalf("the second start %s = %+v, want resuming", when, before)
				}
				e.c.finalize(context.Background(), behind)
				if after := e.session(t); !reflect.DeepEqual(after, before) {
					t.Fatalf("the second start %s = %s sandbox %q, want it left as it was", when, after.Phase, after.SandboxID)
				}
			}
			leftAlone("before it has a sandbox", false)
			(*pending)[0]()
			leftAlone("once it has one", true)

			bound := e.session(t).SandboxID
			e.lc.status, e.lc.statusErr = readyStatus, nil
			e.settle(t)
			if row := e.session(t); row.Phase != PhaseCompleted || row.SandboxID != bound || !row.EditorSandbox() {
				t.Fatalf("after its own end = %+v, want completed with sandbox %s", row, bound)
			}
		})
	}
}

// A start may still run when the session stopped waiting for it: here the end
// of alice's turns settled hers. Whatever it does then, the start or the turn
// bob began since goes on, with the egress policy the two sandboxes share.
func TestAnEditorStartThatIsOverLeavesWhatCameAfterItAlone(t *testing.T) {
	ctx := context.Background()
	// overtake begins the first start on a finished session and ends it before
	// it ran.
	overtake := func(t *testing.T, e *retainEnv) (first func(), pending *[]func()) {
		t.Helper()
		pending = e.starts()
		e.resume(t)
		if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
			t.Fatal(err)
		}
		return (*pending)[0], pending
	}
	overtaken := func(t *testing.T) (e *retainEnv, first func(), pending *[]func()) {
		t.Helper()
		e = editorEnv(t, gitStatus(statusGit{}))
		first, pending = overtake(t, e)
		return e, first, pending
	}
	bobResumes := func(t *testing.T, e *retainEnv) {
		t.Helper()
		if view, err := e.svc.Resume(caller("bob"), e.id); err != nil || view.Phase != PhaseResuming {
			t.Fatalf("bob's resume = phase %s / %v, want resuming", view.Phase, err)
		}
	}
	// runsOn runs the first start and checks that the session stays as it was
	// and that the sandbox the start made, and no more, is ended.
	runsOn := func(t *testing.T, e *retainEnv, first func()) {
		t.Helper()
		before, created, cleanups := e.session(t), e.lc.created, e.lc.cleanups
		first()
		if after := e.session(t); !reflect.DeepEqual(after, before) {
			t.Fatalf("after the first start ran on = %+v, want %+v", after, before)
		}
		made := fmt.Sprintf("sandbox-%d", e.lc.sandboxSeq)
		if e.lc.created != created+1 || !e.lc.ended[made] || made == before.SandboxID {
			t.Fatalf("created=%d ended=%v, want the one sandbox it made ended", e.lc.created-created, e.lc.ended)
		}
		if e.lc.cleanups != cleanups+1 {
			t.Fatal("the first start's sandbox took the session's egress policy with it")
		}
	}
	bobsStartBinds := func(t *testing.T, e *retainEnv, start func()) {
		t.Helper()
		start()
		if row := e.session(t); row.Phase != PhaseResuming || !row.EditorSandbox() || row.EditorOpenedBy != "bob" || e.lc.ended[row.SandboxID] {
			t.Fatalf("bob's start = %+v, want resuming on a sandbox of its own", row)
		}
	}

	t.Run("a start with no sandbox yet", func(t *testing.T) {
		e, first, pending := overtaken(t)
		bobResumes(t, e)
		runsOn(t, e, first)
		bobsStartBinds(t, e, (*pending)[1])
	})
	t.Run("a start that has its sandbox", func(t *testing.T) {
		e, first, pending := overtaken(t)
		bobResumes(t, e)
		bobsStartBinds(t, e, (*pending)[1])
		runsOn(t, e, first)
	})
	t.Run("a start, when the first one fails", func(t *testing.T) {
		e, first, pending := overtaken(t)
		bobResumes(t, e)
		before := e.session(t)
		e.lc.createErr = errors.New("no sandbox was created")
		first()
		if after := e.session(t); !reflect.DeepEqual(after, before) {
			t.Fatalf("after the first start failed = %+v, want %+v", after, before)
		}
		e.lc.createErr = nil
		bobsStartBinds(t, e, (*pending)[1])
	})
	t.Run("a start that replaced the same closing sandbox", func(t *testing.T) {
		e, closing := openEnv(t, gitStatus(statusGit{}))
		e.lc.end(closing)
		first, pending := overtake(t, e)
		bobResumes(t, e)
		bobsStartBinds(t, e, (*pending)[1])
		before, created, canceled := e.session(t), e.lc.created, e.lc.canceled
		first()
		if after := e.session(t); !reflect.DeepEqual(after, before) || e.lc.created != created || e.lc.canceled != canceled {
			t.Fatalf("after the first start ran on = %+v with %d made and %d ended, want %+v and none", after, e.lc.created-created, e.lc.canceled-canceled, before)
		}
	})
	t.Run("a turn", func(t *testing.T) {
		e, first, pending := overtaken(t)
		e.send(t, "bob", "carry on")
		(*pending)[1]()
		if row := e.session(t); row.Phase != PhaseRunning || row.Turns != 2 {
			t.Fatalf("bob's turn = %s turn %d, want turn 2 running", row.Phase, row.Turns)
		}
		runsOn(t, e, first)
	})
}

// A replica of the release before starts were counted begins one without
// counting it. It is settled like any other.
func TestAnUncountedEditorStartIsSettled(t *testing.T) {
	ctx := context.Background()
	e := editorEnv(t, gitStatus(statusGit{}))
	if _, err := e.pg.Pool.Exec(ctx, `
		UPDATE agent_sessions SET phase='resuming', status='resuming', sandbox_id='', editor_sandbox_id='', editor_opened_by='alice', updated_at=now()
		WHERE id=$1`, e.id); err != nil {
		t.Fatal(err)
	}
	started := e.session(t)
	e.c.Now = func() time.Time { return started.UpdatedAt.Add(editorStartBound) }
	e.c.Reconcile(ctx)
	if row := e.session(t); started.Phase != PhaseResuming || row.Phase != PhaseCompleted {
		t.Fatalf("the start went from %s to %s, want resuming to completed", started.Phase, row.Phase)
	}
}

// How long a turn's status has been unreadable says nothing about the next
// turn's: its first failed read starts a retry window of its own.
func TestTheNextTurnGetsARetryWindowOfItsOwn(t *testing.T) {
	e := newRetainEnv(t)
	e.c.TurnTimeout = 4 * time.Hour
	e.lc.statusErr = transientReadErr
	e.settle(t) // this replica's read of turn 1 fails

	// Another replica settles turn 1, and a message begins turn 2.
	other := *e
	other.c = &Completer{Store: e.pg, Sandbox: e.lc, Now: e.clock.Now}
	e.lc.statusErr = nil
	other.finished(t, failedStatus(nil))
	e.send(t, "alice", "carry on")

	e.clock.Advance(defaultStatusReadFailureTTL)
	e.lc.statusErr = transientReadErr
	e.settle(t)
	if row := e.session(t); row.Phase != PhaseRunning || row.Turns != 2 {
		t.Fatalf("after turn 2's first failed read = %s %q, want it running", row.Phase, row.FailureReason)
	}
	e.clock.Advance(defaultStatusReadFailureTTL)
	e.settle(t)
	if row := e.session(t); row.Phase != PhaseFailed {
		t.Fatalf("turn 2 unreadable for a whole window = %s, want failed", row.Phase)
	}
}
