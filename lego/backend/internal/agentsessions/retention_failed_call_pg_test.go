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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// failingCall is a database call that fails the next times times: before it
// reaches the database, or, with landed, after it took effect there.
type failingCall struct {
	name   string
	times  int
	landed bool
}

var errNoAnswer = errors.New("the database did not answer")

func through[T any](f *failingCall, name string, call func() (T, error)) (T, error) {
	if f.name != name || f.times == 0 {
		return call()
	}
	f.times--
	if f.landed {
		if _, err := call(); err != nil {
			return *new(T), err
		}
	}
	return *new(T), errNoAnswer
}

// failingImages and failingSessions are the two stores that decide what becomes
// of a turn's undelivered work, with one call of theirs failing.
type failingImages struct {
	RetainedImageStore
	f *failingCall
}

type failingSessions struct {
	Store
	f *failingCall
}

func (s failingImages) AgentSessionRetainedImage(ctx context.Context, sessionID string) (store.AgentRetainedImage, error) {
	return through(s.f, "read the image", func() (store.AgentRetainedImage, error) {
		return s.RetainedImageStore.AgentSessionRetainedImage(ctx, sessionID)
	})
}

func (s failingImages) ClaimAgentSessionRetainedImage(ctx context.Context, begun store.AgentSession, now time.Time, lease time.Duration) (store.AgentRetainedImage, error) {
	return through(s.f, "claim the image", func() (store.AgentRetainedImage, error) {
		return s.RetainedImageStore.ClaimAgentSessionRetainedImage(ctx, begun, now, lease)
	})
}

func (s failingImages) KeepAgentSessionRetainedImage(ctx context.Context, id, digest string, until time.Time) (bool, error) {
	return through(s.f, "keep the image", func() (bool, error) {
		return s.RetainedImageStore.KeepAgentSessionRetainedImage(ctx, id, digest, until)
	})
}

func (s failingImages) FinishAgentSessionRetainedImages(ctx context.Context, begun store.AgentSession, used *store.AgentRetainedImage, now time.Time) error {
	_, err := through(s.f, "settle the images", func() (struct{}, error) {
		return struct{}{}, s.RetainedImageStore.FinishAgentSessionRetainedImages(ctx, begun, used, now)
	})
	return err
}

func (s failingSessions) AgentSessionTurns(ctx context.Context, sessionID string) ([]store.AgentSessionTurn, error) {
	return through(s.f, "read the turns", func() ([]store.AgentSessionTurn, error) {
		return s.Store.AgentSessionTurns(ctx, sessionID)
	})
}

func (s failingSessions) HoldAgentSessionSandbox(ctx context.Context, sessionID string, turn int, sandboxID string, failure store.AgentSessionFailure, now time.Time) (store.TerminalTurnFact, error) {
	return through(s.f, "hold the sandbox", func() (store.TerminalTurnFact, error) {
		return s.Store.HoldAgentSessionSandbox(ctx, sessionID, turn, sandboxID, failure, now)
	})
}

// failingEnv is a session whose first turn has ended with undelivered work in
// its sandbox, and the call the test makes fail from now on.
func failingEnv(t *testing.T) (*retainEnv, *failingCall) {
	t.Helper()
	e := newRetainEnv(t)
	e.c.IdleTTL = time.Hour
	e.finished(t, gitStatus(undeliveredGit))
	f := &failingCall{}
	e.r.Store, e.c.Store = failingImages{e.pg, f}, failingSessions{e.pg, f}
	return e, f
}

// One database call that fails, or whose answer is lost, costs no work: the
// turn after it, and the one after that, each boot from the disk of the turn
// before them, whichever call it was and whatever ended the sandbox.
func TestOneFailedDatabaseCallCostsNoWork(t *testing.T) {
	for _, call := range []failingCall{
		{name: "read the turns"},
		{name: "read the image"},
		{name: "claim the image"},
		{name: "claim the image", landed: true},
		{name: "keep the image"},
		{name: "keep the image", landed: true},
		{name: "settle the images"},
		{name: "settle the images", landed: true},
	} {
		for _, idle := range []bool{false, true} {
			name := call.name + pick(call.landed, ", its answer lost", "") + pick(idle, ", idle closed", ", replaced")
			t.Run(name, func(t *testing.T) {
				e, f := failingEnv(t)
				*f = call
				f.times = 1
				sandboxID := e.session(t).SandboxID
				for turn := 1; turn <= 2; turn++ {
					if idle {
						e.idleOut(t)
						e.idleOut(t) // a close that could not read the turn is tried again
					}
					e.send(t, "alice", "carry on")
					row := e.session(t)
					if row.Phase != PhaseRunning || row.Turns != turn+1 {
						t.Fatalf("session = %s on turn %d (%s), want turn %d running", row.Phase, row.Turns, row.FailureReason, turn+1)
					}
					saved := e.rs.retained[len(e.rs.retained)-1]
					if len(e.rs.retained) != turn || saved.sandbox != sandboxID || e.lc.image.ID != saved.image {
						t.Fatalf("turn %d booted %+v after the saves %+v, want the disk of %s", turn+1, e.lc.image, e.rs.retained, sandboxID)
					}
					if before := e.turn(t, turn); before.Retention != store.TurnRetentionContinued {
						t.Fatalf("turn %d = %q (%s), want continued", turn, before.Retention, before.RetentionReason)
					}
					if n := e.rs.deletions(saved.image); n != 1 || e.handles(t) != 0 {
						t.Fatalf("the spent disk was deleted %d times and left %d handles, want one and none", n, e.handles(t))
					}
					sandboxID = row.SandboxID
					e.finished(t, gitStatus(undeliveredGit))
				}
				if f.times != 0 {
					t.Fatalf("the call %q was never made", f.name)
				}
			})
		}
	}
}

// While the database does not answer what is kept for a turn or an editor,
// nothing starts without it: the start ends, saying so, and everything stays
// for the one that follows.
func TestNothingStartsWhileWhatIsKeptCannotBeRead(t *testing.T) {
	message := func(t *testing.T, e *retainEnv, reason string) {
		e.send(t, "alice", "carry on")
		if row := e.session(t); row.Phase != PhaseFailed || row.Turns != 2 || row.FailureReason != reason {
			t.Fatalf("session = %s on turn %d (%q), want turn 2 not started: %q", row.Phase, row.Turns, row.FailureReason, reason)
		}
	}
	resume := func(t *testing.T, e *retainEnv, _ string) {
		e.resume(t)
		if row := e.session(t); row.Phase != PhaseCompleted || row.Turns != 1 || row.EditorSandbox() {
			t.Fatalf("session = %+v, want it finished with no sandbox", row)
		}
	}
	for _, tc := range []struct {
		name, call string
		idle       bool
		start      func(*testing.T, *retainEnv, string)
		reason     string
	}{
		{name: "a message, the image", call: "read the image", idle: true, start: message, reason: keptUnreadFailure.Reason},
		{name: "a message, the claim", call: "claim the image", idle: true, start: message, reason: keptUnreadFailure.Reason},
		{name: "a message, the claim of a disk it just saved", call: "claim the image", start: message, reason: keptUnreadFailure.Reason},
		{name: "a message, what the sandbox holds", call: "read the turns", start: message, reason: heldSandboxFailure.Reason},
		{name: "a resume, the image", call: "read the image", idle: true, start: resume},
		{name: "a resume, the claim", call: "claim the image", idle: true, start: resume},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, f := failingEnv(t)
			if tc.idle {
				e.idleOut(t)
			}
			sandboxID, created := e.session(t).SandboxID, e.lc.created
			f.name, f.times = tc.call, 1<<30
			tc.start(t, e, tc.reason)
			f.times = 0
			if e.lc.created != created {
				t.Fatalf("%d sandboxes were created, want none", e.lc.created-created)
			}
			for _, saved := range e.rs.retained {
				if e.rs.deletions(saved.image) != 0 {
					t.Fatalf("the kept disk %s was deleted", saved.image)
				}
			}
			if row := e.session(t); len(e.rs.retained) == 0 && (row.SandboxID != sandboxID || e.lc.ended[sandboxID]) {
				t.Fatalf("the session has the sandbox %q (ended %t), want the %q that holds the work", row.SandboxID, e.lc.ended[sandboxID], sandboxID)
			}
			e.sweep()
			e.send(t, "bob", "carry on")
			if len(e.rs.retained) != 1 || e.lc.image.ID != e.rs.retained[0].image || e.phase(t, e.id) != PhaseRunning {
				t.Fatalf("the next message booted %+v after the saves %+v, want the kept disk", e.lc.image, e.rs.retained)
			}
		})
	}
}

// Recovery ends a dispatch whose replica stopped together with the sandbox
// before it only once the database said that nothing in there is owed: a read
// or a write that fails leaves both to the next tick.
func TestRecoveryEndsNoSandboxItCouldNotDecideAbout(t *testing.T) {
	ctx := context.Background()
	for _, call := range []string{"read the image", "read the turns", "hold the sandbox"} {
		t.Run(call, func(t *testing.T) {
			e, f := failingEnv(t)
			before := e.session(t)
			if _, err := e.pg.BeginAgentSessionTurn(ctx, e.id, "carry on", DeliveryRedispatch, PhaseRedispatching, "redispatching", store.AgentAttachmentBinding{}, store.AgentTurnOutput{}, nil, nil, nil, ""); err != nil {
				t.Fatal(err)
			}
			e.clock.Advance(time.Hour)
			f.name, f.times = call, 1
			e.c.recoverDispatches(ctx)
			if row := e.session(t); f.times != 0 || row.Phase != PhaseRedispatching {
				t.Fatalf("after a failed call (%d left) the session is %s, want nothing decided", f.times, row.Phase)
			}
			e.c.recoverDispatches(ctx)
			if row := e.session(t); row.Phase != PhaseFailed || row.SandboxID != before.SandboxID || row.FailureReason != heldSandboxFailure.Reason {
				t.Fatalf("session = %+v, want the previous sandbox held", row)
			}
		})
	}
}
