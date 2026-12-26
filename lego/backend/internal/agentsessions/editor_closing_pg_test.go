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
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A finished session names its sandbox until the close that ends it is
// recorded (ADR054 D8), which for a disk being saved is minutes after the
// sandbox stopped. A resume in that window starts a sandbox, and one only,
// from what the closing one leaves; it never ends one that still runs.

// openEnv is a person's session whose first turn finished with the given
// status and whose sandbox waits out its idle grace. It returns that sandbox.
func openEnv(t *testing.T, status string) (*retainEnv, string) {
	t.Helper()
	e := newRetainEnv(t)
	e.c.IdleTTL = time.Hour
	e.svc.SSHHost = "ssh.bex.co"
	e.finished(t, status)
	row := e.session(t)
	if row.Phase != PhaseCompleted || row.SandboxID == "" {
		t.Fatalf("before the close = %+v, want a completed session with its sandbox", row)
	}
	return e, row.SandboxID
}

// starts collects the background starts instead of running them.
func (e *retainEnv) starts() *[]func() {
	var pending []func()
	e.svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }
	return &pending
}

func (e *retainEnv) resume(t *testing.T) View {
	t.Helper()
	view, err := e.svc.Resume(caller("alice"), e.id)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestAResumeWhileTheIdleCloseSavesTheDiskContinuesFromItPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(undeliveredGit))
	entered, finish := e.holdSave()
	e.idleOut(t)
	<-entered
	// The sandbox is paused for its save, and the session still names it.
	e.lc.end(closing)
	saving := e.live(t)
	if row := e.session(t); row.Phase != PhaseCompleted || row.SandboxID != closing || saving.State != store.RetainedImageSaving {
		t.Fatalf("during the close = %+v image %s, want the closing sandbox still named and its disk being saved", row, saving.State)
	}

	pending := e.starts()
	for range 2 {
		if view := e.resume(t); view.Phase != PhaseResuming || view.SandboxID != "" {
			t.Fatalf("resume during the close = phase %s sandbox %q, want resuming with no sandbox yet", view.Phase, view.SandboxID)
		}
	}
	if len(*pending) != 1 {
		t.Fatalf("two resumes made %d starts, want one", len(*pending))
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		(*pending)[0]()
	}()
	// It waits for the save: nothing is started beside it or ended under it.
	time.Sleep(50 * time.Millisecond)
	if e.lc.created != 1 || e.lc.canceled != 0 {
		t.Fatalf("created=%d canceled=%d while the disk was being saved, want the start to wait", e.lc.created, e.lc.canceled)
	}
	finish()
	<-done
	row := e.session(t)
	if e.lc.created != 2 || e.lc.image.ID != saving.ID || row.Phase != PhaseResuming || row.SandboxID == closing || !row.EditorSandbox() {
		t.Fatalf("after the close: created=%d image %+v session %+v, want one sandbox booted from the saved disk %s", e.lc.created, e.lc.image, row, saving.ID)
	}
	if n := len(e.rs.egressDeletes()); n != 0 {
		t.Fatalf("the save deleted the session's egress policy %d times, want it left to the start that waits for it", n)
	}
	e.lc.status = readyStatus
	e.settle(t)
	if got := e.session(t); got.Phase != PhaseCompleted || got.SandboxID != row.SandboxID || got.Turns != 1 {
		t.Fatalf("settled = %+v, want completed with the new sandbox and no new turn", got)
	}
}

func TestAResumeOfASandboxThatIsGoneStartsOneSandboxPG(t *testing.T) {
	e, gone := openEnv(t, gitStatus(statusGit{}))
	e.lc.end(gone)
	stale := e.session(t)
	var mu sync.Mutex
	var pending []func()
	e.svc.dispatchRunner = func(fn func()) {
		mu.Lock()
		defer mu.Unlock()
		pending = append(pending, fn)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if view, err := e.svc.Resume(caller("alice"), e.id); err != nil || view.Phase != PhaseResuming {
				t.Errorf("resume = phase %s / %v, want resuming", view.Phase, err)
			}
		})
	}
	wg.Wait()
	if len(pending) != 1 {
		t.Fatalf("four resumes at once made %d starts, want one", len(pending))
	}
	pending[0]()
	row := e.session(t)
	if e.lc.created != 2 || row.SandboxID == gone || !row.EditorSandbox() {
		t.Fatalf("created=%d session %+v, want one new sandbox bound", e.lc.created, row)
	}
	// The close of the sandbox that is gone, recorded late, leaves the new one.
	e.c.terminate(context.Background(), stale)
	if got := e.session(t); got.SandboxID != row.SandboxID {
		t.Fatalf("a late close of %s left the session with sandbox %q, want %s", gone, got.SandboxID, row.SandboxID)
	}
}

// The disk of a closing sandbox may be the only copy of the work, so a start
// that cannot save it either gives the sandbox back, paused or running on, and
// ends and starts nothing. The next resume tries again.
func TestAResumeGivesBackASandboxWhoseDiskCannotBeSavedPG(t *testing.T) {
	for name, paused := range map[string]bool{"it stays paused": true, "it runs on": false} {
		t.Run(name, func(t *testing.T) {
			shortSaves(t)
			e, closing := openEnv(t, gitStatus(undeliveredGit))
			e.rs.retainErr = errors.New("the sandbox's disk could not be saved")
			entered, finish := e.holdSave()
			save := e.rs.onRetain
			var once sync.Once
			e.rs.onRetain = func(call retainCall) { once.Do(func() { save(call) }) }
			e.idleOut(t)
			<-entered
			if paused {
				e.lc.end(closing)
				e.rs.checkoutErr = errors.New("no command runs in a paused sandbox")
			}
			pending := e.starts()
			if view := e.resume(t); view.Phase != PhaseResuming || len(*pending) != 1 {
				t.Fatalf("resume during the save = phase %s with %d starts, want resuming with one", view.Phase, len(*pending))
			}
			finish()
			(*pending)[0]()
			if row := e.session(t); row.Phase != PhaseCompleted || row.SandboxID != closing || e.lc.created != 1 || e.lc.canceled != 0 {
				t.Fatalf("after the start: session %+v created=%d canceled=%d, want completed with its sandbox given back", row, e.lc.created, e.lc.canceled)
			}

			e.rs.retainErr = nil
			view := e.resume(t)
			if !paused {
				if row := e.session(t); view.Phase != PhaseCompleted || row.SandboxID != closing || len(*pending) != 1 {
					t.Fatalf("resume of the sandbox that runs on = phase %s session %+v, want it kept", view.Phase, row)
				}
				return
			}
			if len(*pending) != 2 {
				t.Fatalf("the next resume made %d starts, want another", len(*pending)-1)
			}
			(*pending)[1]()
			if row := e.session(t); e.lc.created != 2 || e.lc.image.Digest != testImageDigest || row.SandboxID == closing || !row.EditorSandbox() {
				t.Fatalf("after the next start: created=%d image %+v session %+v, want the saved disk", e.lc.created, e.lc.image, row)
			}
		})
	}
}

// A closing sandbox whose disk has no room to be saved is ended by its close,
// before the start that waits for that save goes on: the end deletes the
// session's egress policy, which the new sandbox needs.
func TestAResumeWaitsForTheEndOfASandboxWithNoRoomForItsDiskPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(undeliveredGit))
	spy := &releaseSpy{RetainedImageStore: e.pg, ended: func() int { return e.lc.canceled }}
	e.r.Store = spy
	e.rs.retainErr = sandbox.ErrAgentImageStorageLimit
	entered, finish := e.holdSave()
	e.idleOut(t)
	<-entered
	e.lc.end(closing)
	pending := e.starts()
	e.resume(t)
	finish()
	if spy.endedAtRelease != 1 {
		t.Fatalf("the save let go of the start with %d sandboxes ended, want the closing one", spy.endedAtRelease)
	}
	(*pending)[0]()
	if row := e.session(t); e.lc.created != 2 || e.lc.image != (sandbox.AgentImage{}) || row.SandboxID == closing || !row.EditorSandbox() {
		t.Fatalf("after the start: created=%d image %+v session %+v, want one fresh sandbox", e.lc.created, e.lc.image, row)
	}
}

type releaseSpy struct {
	RetainedImageStore
	ended          func() int
	endedAtRelease int
}

func (s *releaseSpy) ReleaseAgentSessionRetainedImage(ctx context.Context, id, reason string, now time.Time) (bool, error) {
	s.endedAtRelease = s.ended()
	return s.RetainedImageStore.ReleaseAgentSessionRetainedImage(ctx, id, reason, now)
}

// A replica that dies before its start ends the closing sandbox leaves the
// session to the Completer, which gives that sandbox back to it.
func TestARestartDuringAClosingSandboxsReplacementGivesItBackPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(undeliveredGit))
	e.lc.end(closing)
	e.starts() // never run
	e.resume(t)
	started := e.session(t)
	if started.Phase != PhaseResuming || started.SandboxID != "" || started.EditorSandbox() {
		t.Fatalf("after the resume = %+v, want resuming with no sandbox", started)
	}
	e.c.Now = func() time.Time { return started.UpdatedAt.Add(editorStartBound) }
	e.settle(t)
	if row := e.session(t); row.Phase != PhaseCompleted || row.SandboxID != closing || e.lc.canceled != 0 {
		t.Fatalf("after the start's ceiling = %+v canceled=%d, want completed with its sandbox given back", row, e.lc.canceled)
	}
}

// A close decided before a resume kept the sandbox leaves it to the editor.
func TestACloseDecidedBeforeAResumeLeavesTheSandboxPG(t *testing.T) {
	for name, git := range map[string]statusGit{"nothing to save": {}, "a disk to save": undeliveredGit} {
		t.Run(name, func(t *testing.T) {
			e, up := openEnv(t, gitStatus(git))
			e.clock.Advance(e.c.IdleTTL + time.Minute)
			decided := e.session(t)
			if view := e.resume(t); view.Phase != PhaseCompleted {
				t.Fatalf("resume = phase %s, want the sandbox kept", view.Phase)
			}
			e.c.teardown(context.Background(), decided)
			if row := e.session(t); row.SandboxID != up || e.lc.canceled != 0 || len(e.rs.retained) != 0 {
				t.Fatalf("after the late close: session %+v canceled=%d saves=%d, want the sandbox left alone", row, e.lc.canceled, len(e.rs.retained))
			}
		})
	}
}

// The Terminal of a session whose sandbox is closing waits for the new one
// instead of opening a shell into the old.
func TestTheTerminalOfAClosingSandboxWaitsForTheNextPG(t *testing.T) {
	e, closing := openEnv(t, gitStatus(statusGit{}))
	e.terminal(t)
	if view, err := e.mintTerminal(t, "alice"); err != nil || view.Sandbox != ShellSandboxUp {
		t.Fatalf("mint while it is up = %+v, %v; want it up", view, err)
	}
	e.lc.end(closing)
	pending := e.starts()
	if view, err := e.mintTerminal(t, "alice"); err != nil || view.Sandbox != ShellSandboxStarting || len(*pending) != 1 {
		t.Fatalf("mint while it closes = %+v, %v with %d starts; want one start to wait for", view, err, len(*pending))
	}
}

// A message in the same window starts one sandbox too: it replaces whatever
// the session names, after its disk is saved.
func TestAMessageToAClosingSessionStartsOneSandboxPG(t *testing.T) {
	t.Run("its disk is being saved", func(t *testing.T) {
		e, closing := openEnv(t, gitStatus(undeliveredGit))
		entered, finish := e.holdSave()
		e.idleOut(t)
		<-entered
		e.lc.end(closing)
		saving := e.live(t)
		pending := e.starts()
		if view := e.send(t, "alice", "carry on"); view.Turns != 2 || len(*pending) != 1 {
			t.Fatalf("send during the close = %d turns, %d dispatches; want turn 2 with one", view.Turns, len(*pending))
		}
		finish()
		(*pending)[0]()
		if row := e.session(t); e.lc.created != 2 || e.lc.image.ID != saving.ID || row.SandboxID == closing || row.Phase != PhaseRunning {
			t.Fatalf("after the close: created=%d image %+v session %+v, want the turn on the saved disk", e.lc.created, e.lc.image, row)
		}
	})
	t.Run("it is gone", func(t *testing.T) {
		e, gone := openEnv(t, gitStatus(statusGit{}))
		e.lc.end(gone)
		stale := e.session(t)
		e.send(t, "alice", "carry on")
		row := e.session(t)
		if e.lc.created != 2 || row.SandboxID == gone || row.Phase != PhaseRunning {
			t.Fatalf("created=%d session %+v, want the turn in one new sandbox", e.lc.created, row)
		}
		e.c.terminate(context.Background(), stale)
		if got := e.session(t); got.SandboxID != row.SandboxID {
			t.Fatalf("a late close of %s left the turn with sandbox %q, want %s", gone, got.SandboxID, row.SandboxID)
		}
	})
}

func TestAResumeNeverReplacesASandboxThatMayStillRunPG(t *testing.T) {
	for name, upErr := range map[string]error{"it runs": nil, "the runtime cannot say": errors.New("the runtime did not answer")} {
		t.Run(name, func(t *testing.T) {
			e, up := openEnv(t, gitStatus(undeliveredGit))
			e.lc.upErr = upErr
			view := e.resume(t)
			if row := e.session(t); view.Phase != PhaseCompleted || row.SandboxID != up || !row.EditorSandbox() || e.lc.created != 1 || e.lc.canceled != 0 {
				t.Fatalf("resume = phase %s session %+v created=%d canceled=%d, want the sandbox kept for the editor", view.Phase, row, e.lc.created, e.lc.canceled)
			}
		})
	}
}
