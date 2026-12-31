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
