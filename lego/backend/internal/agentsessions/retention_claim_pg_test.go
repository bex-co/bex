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

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// boundStore calls bound once an editor's start has bound its sandbox, before
// the start goes on.
type boundStore struct {
	Store
	bound func()
}

func (s boundStore) BindAgentSessionEditorSandbox(ctx context.Context, id string, start int, sandboxID string) (store.AgentSession, error) {
	row, err := s.Store.BindAgentSessionEditorSandbox(ctx, id, start, sandboxID)
	if err == nil {
		s.bound()
	}
	return row, err
}

// An editor's start or a turn may still hold the session's kept disk when the
// session stopped waiting for it: here the end of alice's turns settled hers.
// What bob begins next continues from that disk at once, and nothing hers does
// while his sandbox boots from it lets the disk go, deletes it or takes it back.
func TestTheKeptDiskGoesToWhatBeganLast(t *testing.T) {
	ctx := context.Background()
	noStart := errors.New("the sandbox did not start")
	begins := map[string]func(*testing.T, *retainEnv, string){
		"message": func(t *testing.T, e *retainEnv, who string) { e.send(t, who, "carry on") },
		"resume": func(t *testing.T, e *retainEnv, who string) {
			if _, err := e.svc.Resume(caller(who), e.id); err != nil {
				t.Fatal(err)
			}
		},
	}
	// How far hers got before bob began, and how its creates end once it runs
	// on, which it does while bob's sandbox boots.
	const (
		notStarted = iota
		creating
		bound
	)
	for _, tc := range []struct {
		name    string
		reached int
		creates []error
		only    string // the one begin of hers and his it can happen to
	}{
		{name: "it has not reached the disk", reached: notStarted, creates: []error{nil}},
		{name: "its sandbox starts", reached: creating, creates: []error{nil}},
		{name: "its sandbox does not start", reached: creating, creates: []error{noStart, noStart}},
		{name: "its sandbox starts only without the disk", reached: creating, creates: []error{noStart, nil}},
		{name: "its sandbox is the session's", reached: bound, only: "resume, message"},
	} {
		for hers, beginHers := range begins {
			for his, beginHis := range begins {
				if tc.only != "" && tc.only != hers+", "+his {
					continue
				}
				t.Run(hers+", "+his+", "+tc.name, func(t *testing.T) {
					e := editorEnv(t, gitStatus(undeliveredGit))
					kept := e.live(t)
					// The disk's time runs out while bob's sandbox boots,
					// inside the lease of either claim.
					e.clock.Advance(retentionTTL - 5*time.Minute)
					pending := e.starts()
					held, goOn, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
					hold := func() { close(held); <-goOn }
					switch tc.reached {
					case creating:
						e.lc.onCreate = func(sandbox.AgentSessionSandbox) { hold() }
					case bound:
						e.svc.Store = boundStore{Store: e.svc.Store, bound: hold}
					}
					beginHers(t, e, "alice")
					runHers := func() { defer close(ended); (*pending)[0]() }
					if tc.reached != notStarted {
						go runHers()
						<-held
					}
					if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
						t.Fatal(err)
					}

					beginHis(t, e, "bob")
					e.lc.onCreate = func(spec sandbox.AgentSessionSandbox) {
						e.lc.onCreate = nil
						e.lc.createQueue = append(tc.creates, nil)
						if tc.reached == notStarted {
							runHers()
						} else {
							close(goOn)
							<-ended
						}
						e.clock.Advance(10 * time.Minute)
						e.sweep()
						if n := e.rs.deletions(kept.ID); spec.Image.ID != kept.ID || n != 0 {
							t.Errorf("bob's sandbox boots %+v, deleted %d times meanwhile, want the kept disk %s", spec.Image, n, kept.ID)
						}
					}
					turns := e.session(t).Turns
					(*pending)[1]()

					row := e.session(t)
					if his == "message" && (row.Phase != PhaseRunning || row.Turns != turns) {
						t.Fatalf("bob's turn = %s turn %d, want turn %d running", row.Phase, row.Turns, turns)
					}
					if his == "resume" && (row.Phase != PhaseResuming || !row.EditorSandbox() || row.EditorOpenedBy != "bob") {
						t.Fatalf("bob's start = %+v, want resuming on a sandbox of its own", row)
					}
					if turn := e.turn(t, 1); turn.Retention != store.TurnRetentionContinued {
						t.Fatalf("turn 1 retention = %q (%s), want continued", turn.Retention, turn.RetentionReason)
					}
					if n := e.rs.deletions(kept.ID); n != 1 || e.handles(t) != 0 {
						t.Fatalf("the spent disk was deleted %d times and left %d handles, want one and none", n, e.handles(t))
					}
				})
			}
		}
	}
}

// A start whose replica stopped holds the disk until its lease ends, and holds
// nobody up: the next message has it at once.
func TestAMessageDoesNotWaitForAStoppedReplicasClaim(t *testing.T) {
	e := editorEnv(t, gitStatus(undeliveredGit))
	kept := e.live(t)
	pending := e.starts()
	e.resume(t)
	if img := e.r.claim(context.Background(), e.clock.Now, e.session(t), "agent"); img == nil || img.ID != kept.ID {
		t.Fatalf("claim = %+v, want the kept disk %s", img, kept.ID)
	}
	started := e.session(t)
	e.c.Now = func() time.Time { return started.UpdatedAt.Add(editorStartBound) }
	e.settle(t)
	if img := e.live(t); img.State != store.RetainedImageInUse {
		t.Fatalf("the disk is %s, want it still in use", img.State)
	}
	e.send(t, "bob", "carry on")
	(*pending)[1]()
	e.assertContinuedFrom(t, kept, store.TurnRetentionCauseIdleClosed)
}

// A wait for a sandbox machine names the kept disk its dispatch claimed. When
// its replica stopped and its turn has ended since, the replica that finds the
// wait leaves the disk to the start that has it now.
func TestAWaitThatIsOverLeavesTheKeptDiskAlone(t *testing.T) {
	ctx := context.Background()
	e := newRetainEnv(t)
	prevBackoff := sandboxWaitBackoff
	sandboxWaitBackoff = time.Millisecond
	t.Cleanup(func() { sandboxWaitBackoff = prevBackoff })
	kept := e.stopped(t)

	e.svc.Sandbox = &turnSandboxes{fakeLifecycle: e.lc, stop: 2}
	e.lc.createQueue = []error{startFailure(sandbox.StartCausePoolFull)}
	e.send(t, "alice", "carry on")
	if row := e.session(t); row.Phase != PhaseRedispatching || row.SandboxWaitSince == nil {
		t.Fatalf("after its replica stopped = %+v, want turn 2 still waiting", row)
	}
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pg.Pool.Exec(ctx, `UPDATE agent_session_dispatches SET next_check_at = now() - interval '1 second' WHERE session_id=$1`, e.id); err != nil {
		t.Fatal(err)
	}

	e.svc.Sandbox = e.lc
	svc, c := e.replica(e.lc)
	svc.Retention, c.Retention = e.r, e.r
	booted := false
	e.lc.onCreate = func(spec sandbox.AgentSessionSandbox) {
		booted = true
		c.recoverDispatches(ctx)
		var abandoned bool
		if err := e.pg.Pool.QueryRow(ctx, `SELECT abandoned FROM agent_session_dispatches WHERE session_id=$1 AND turn=2`, e.id).Scan(&abandoned); err != nil || !abandoned {
			t.Errorf("the wait is abandoned %t / %v, want recovery to have ended it", abandoned, err)
		}
		if img := e.live(t); spec.Image.ID != kept.ID || img.ID != kept.ID || img.State != store.RetainedImageInUse {
			t.Errorf("bob's sandbox boots %+v while the disk is %+v, want %s in use", spec.Image, img, kept.ID)
		}
	}
	if _, err := e.svc.Resume(caller("bob"), e.id); err != nil {
		t.Fatal(err)
	}
	if row := e.session(t); !booted || row.Phase != PhaseResuming || !row.EditorSandbox() {
		t.Fatalf("bob's start = %+v, want resuming on its sandbox", row)
	}
	if turn := e.turn(t, 1); turn.Retention != store.TurnRetentionContinued {
		t.Fatalf("turn 1 retention = %q (%s), want continued", turn.Retention, turn.RetentionReason)
	}
}
