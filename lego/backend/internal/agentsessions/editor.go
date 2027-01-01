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
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Opening a closed session in an editor (w6/m564, ADR054 D8). Since w6/m563 a
// person's session closes its sandbox 5 minutes after its turn, and opening a
// sleeping Devin session's Files or Terminal wakes it (docs.devin.ai release
// notes, 2026-10-05). Resume does that here: it starts the sandbox the next
// turn would get, from the kept disk or the branch, and runs no turn in it.

const (
	// envEditor tells the driver its sandbox is an editor's: it checks out
	// the workspace, reports driverStateReady and runs no turn.
	envEditor = "BEX_AGENT_EDITOR"
	// editorStartBound is how long a session may read resuming with no
	// sandbox: the start's own ceiling and a minute. Past it the start died
	// with its replica, and the session returns to its finished phase.
	editorStartBound = dispatchTimeout + time.Minute
	// resumeTries bounds how often Resume reads the session again after it
	// changed between the read and the write that read led to.
	resumeTries = 3
)

// Resume gives the session a sandbox an editor can open (ADR054 D8), as
// opening a sleeping Devin session's workspace wakes it. A session whose turn
// runs or starts has one: it is returned as it is. A finished session whose
// sandbox is still up keeps it for the editor: it closes on a person's idle
// timeout from now. A finished session with none, or whose sandbox is closing
// (sandboxClosing), starts one in the background and reads resuming until it
// is up; a message sent meanwhile waits in the queue. Resume never runs a turn.
func (s *Service) Resume(ctx context.Context, sessionID string) (View, error) {
	record, loaded, err := s.authorizeSession(ctx, core.RelCanOperate, sessionID)
	if err != nil {
		return View{}, err
	}
	if !s.enabled() || !s.modelProxyEnabled() || !s.ticketEnabled() {
		return View{}, core.ErrAgentSessionsUnavailable
	}
	if !loaded {
		if err := validateSessionID(sessionID); err != nil {
			return View{}, err
		}
		record, err = s.Store.GetAgentSession(ctx, sessionID)
		if err != nil {
			return View{}, mapStoreError(sessionID, err)
		}
	}
	// Resume provisions broker-eligible compute. A contributor may operate a
	// live session, but cannot use that lifecycle permission to revive it
	// after losing the workspace's create authority.
	if err := s.AuthorizeFreshOn(ctx, core.RelCanCreate, sessionObject(sessionID)); err != nil {
		return View{}, err
	}
	for try := 1; ; try++ {
		switch {
		case record.ArchivedAt != nil:
			return View{}, errArchived(record.Phase) // ADR065 D1: unarchive first
		case record.Phase == PhaseCanceled || record.Phase == PhaseCanceling:
			return View{}, core.NewConflictError("AGENT_SESSION_NOT_RESUMABLE", "agent session cannot be resumed from its current phase", map[string]any{"phase": record.Phase})
		case liveSandboxPhase(record.Phase) || try > resumeTries:
			return s.toView(ctx, record)
		case record.IsForkReview():
			return View{}, errForkReviewOneTurn(record.Phase)
		}
		woken, err := s.wakeFinished(ctx, record)
		if err == nil {
			return s.toView(ctx, woken)
		}
		if !errors.Is(err, store.ErrNotFound) {
			return View{}, mapStoreError(sessionID, err)
		}
		// Another resume, a message, an archive or the idle close got there
		// first.
		if record, err = s.Store.GetAgentSession(ctx, sessionID); err != nil {
			return View{}, mapStoreError(sessionID, err)
		}
	}
}

// wakeFinished keeps a finished session's sandbox for the editor, or begins
// the start of one. store.ErrNotFound when the session is no longer as record
// has it.
func (s *Service) wakeFinished(ctx context.Context, record store.AgentSession) (store.AgentSession, error) {
	openedBy, err := s.actingSubject(ctx, false)
	if err != nil {
		return store.AgentSession{}, err
	}
	if record.SandboxID != "" && !s.sandboxClosing(ctx, record) {
		return s.Store.KeepAgentSessionSandboxForEditor(ctx, record.ID, record.SandboxID, openedBy)
	}
	// A fresh sandbox is admitted as a turn's is: payment method, billing and
	// the live-sandbox cap.
	if err := s.admitDispatch(ctx, record.WorkspaceID); err != nil {
		return store.AgentSession{}, err
	}
	started, err := s.Store.BeginAgentSessionEditorStart(ctx, record.ID, record.SandboxID, openedBy)
	if err != nil {
		return store.AgentSession{}, err
	}
	s.detach(ctx, func(ctx context.Context) { s.runEditorStart(ctx, started, record) })
	return started, nil
}

// sandboxClosing reports whether the sandbox a finished session still names is
// one nothing can open any more: it no longer runs, or its disk is being
// saved, which pauses it and ends it. The session names it until the close
// that ended it is recorded: a moment for a plain close, the length of the
// save for a kept disk. When the runtime cannot say, the sandbox counts as up.
func (s *Service) sandboxClosing(ctx context.Context, record store.AgentSession) bool {
	up, err := sandboxUp(ctx, s.Sandbox, record)
	if err != nil {
		log.Printf("agent-session sandbox: read whether the sandbox still runs failed (session=%s sandbox=%s): %v", record.ID, record.SandboxID, err)
	} else if !up {
		return true
	}
	if !s.Retention.active() {
		return false
	}
	saving, err := s.Retention.Store.AgentSessionsSavingRetainedImage(ctx, []string{record.ID})
	if err != nil {
		log.Printf("agent-session sandbox: read whether the disk is being saved failed (session=%s): %v", record.ID, err)
	}
	return saving[record.ID]
}

// SessionSandboxHandler answers the SSH gateway, which reads a session but
// reaches no runtime, whether the sandbox a session names is closing. It
// starts nothing; a login that may wake the session does that through Resume,
// as its caller.
func (s *Service) SessionSandboxHandler(secret []byte, nonce agentsession.NonceClaimer) *agentsession.SessionSandboxHandler {
	return &agentsession.SessionSandboxHandler{Secret: secret, Closing: s.namedSandboxClosing, Nonce: nonce}
}

// namedSandboxClosing reports whether sandboxID, which the gateway read the
// session naming, is closing (sandboxClosing) or no longer the session's.
func (s *Service) namedSandboxClosing(ctx context.Context, sessionID, sandboxID string) (bool, error) {
	if !s.enabled() {
		return false, core.ErrAgentSessionsUnavailable
	}
	record, err := s.Store.GetAgentSession(ctx, sessionID)
	switch {
	case err != nil:
		return false, err
	case record.SandboxID != sandboxID:
		return true, nil
	case liveSandboxPhase(record.Phase):
		return false, nil
	}
	return s.sandboxClosing(ctx, record), nil
}

// sandboxUp asks the runtime whether the sandbox the session names runs; an
// error means it cannot say.
func sandboxUp(ctx context.Context, lifecycle SandboxLifecycle, record store.AgentSession) (bool, error) {
	readCtx, cancel := context.WithTimeout(ctx, statusReadTimeout)
	defer cancel()
	return lifecycle.AgentSessionSandboxUp(readCtx, record.WorkspaceID, record.ID, record.SandboxID)
}

// runEditorStart starts the editor's sandbox in the background. A start that
// fails returns the session to its finished phase with no sandbox, or with the
// closing one it began from (prev) when that one was not ended.
func (s *Service) runEditorStart(ctx context.Context, record, prev store.AgentSession) {
	err := s.startEditorSandbox(ctx, record, prev)
	if err == nil {
		return
	}
	log.Printf("agent-session resume: the editor's sandbox did not start (session=%s): %v", record.ID, err)
	if _, settleErr := s.Store.SettleAgentSessionEditorStart(context.WithoutCancel(ctx), record.ID, record.EditorStarts); settleErr != nil && !errors.Is(settleErr, store.ErrNotFound) {
		// The Completer settles it once editorStartBound has passed.
		log.Printf("agent-session resume: return the session to its finished phase failed (session=%s): %v", record.ID, settleErr)
	}
}

// startEditorSandbox creates the sandbox the session's next turn would get,
// with no prompt: its kept disk when retention kept one, else its branch,
// with its secrets, repository environment and egress. It binds it to the
// session only while the session still waits for it; a session that was
// canceled, archived or given up on meanwhile has the sandbox ended. prev is
// the finished session the start began from: a closing sandbox it names is
// ended first, once its disk is saved.
func (s *Service) startEditorSandbox(ctx context.Context, record, prev store.AgentSession) error {
	config, err := decodeAgentConfig(record)
	if err != nil {
		return err
	}
	workspaceEnv, err := s.workspaceEnvironment(ctx, record.WorkspaceID)
	if err != nil {
		return err
	}
	githubCLIOff, err := s.githubCLIOffLevel(ctx, record, workspaceEnv)
	if err != nil {
		return err
	}
	modelEndpoint, allowlist, err := createEgress(config, effectiveHosts(workspaceEnv), nil, workspaceEnv.ModelKeySet())
	if err != nil {
		return err
	}
	modelAPIKey, err := s.modelCredential(ctx, record.WorkspaceID, record.ID)
	if err != nil {
		return err
	}
	env := s.withNetworkEnv(s.driverEnv(config, record, workspaceEnv, githubCLIOff), workspaceEnv.NetworkTier, record.WorkspaceID, record.ID)
	// No prompt, so the driver runs no turn, and no turn number, so no turn's
	// cleanup takes the sandbox for its own.
	delete(env, "BEX_AGENT_PROMPT")
	delete(env, "BEX_AGENT_TURN")
	env[envEditor] = "1"
	if env, _, err = s.withSessionSecrets(ctx, record, env); err != nil {
		return err
	}
	env, repoEnv, err := s.withRepoEnvironment(ctx, record, env)
	if err != nil {
		return err
	}
	spec := dispatchSpec{template: strings.TrimSpace(config.Template), modelEndpoint: modelEndpoint, modelAPIKey: modelAPIKey,
		egress: sessionEgress(workspaceEnv, allowlist), env: env, editor: true}
	if prev.SandboxID != "" && s.Completer != nil {
		// As a message does, it waits for the save of the closing sandbox's
		// disk, or makes it.
		var held bool
		if spec.retained, held, err = s.Completer.continueFrom(ctx, prev, record, spec.template); held {
			return errors.New("the closing sandbox's disk is not saved yet")
		}
	} else {
		spec.retained, err = s.Retention.claim(ctx, s.Now, record, spec.template)
	}
	if err != nil {
		return fmt.Errorf("read what is kept for the editor: %w", err)
	}
	claimed, bound := spec.retained, false
	defer func() {
		if claimed != nil && !bound {
			s.Retention.unclaim(s.Now, record, claimed.ID)
		}
	}()
	if prev.SandboxID != "" {
		if err := s.endClosingSandbox(ctx, record, prev); err != nil {
			return err
		}
	}
	boot, err := s.bootSandbox(ctx, record, spec, repoEnv)
	if err != nil {
		return err
	}
	if err := s.Sandbox.EnterAgentSessionPhase(ctx, record.WorkspaceID, record.ID, boot.ID, modelEndpoint, spec.egress); err != nil {
		s.endUnboundSandbox(ctx, record, boot.ID)
		return err
	}
	if _, err := s.Store.BindAgentSessionEditorSandbox(ctx, record.ID, record.EditorStarts, boot.ID); err != nil {
		s.endUnboundSandbox(ctx, record, boot.ID)
		return err
	}
	bound = true
	if boot.retained != nil {
		// The sandbox holds the kept disk's work now; its close keeps it again.
		s.Retention.finish(ctx, s.Now, record, boot.retained)
	}
	// The checkout is ready within seconds: look for it on the short tick.
	s.Stops.Note(record.ID, s.Now())
	return nil
}

// endUnboundSandbox ends the sandbox an editor's start made and did not bind.
// The session's egress policy goes with it, unless another start or a turn has
// begun since, whose sandbox uses that policy, or the session cannot be read.
func (s *Service) endUnboundSandbox(ctx context.Context, start store.AgentSession, sandboxID string) {
	ctx = context.WithoutCancel(ctx)
	current, err := s.Store.GetAgentSession(ctx, start.ID)
	if err == nil && current.EditorStarts == start.EditorStarts && current.Turns == start.Turns {
		err = s.Sandbox.CancelAgentSessionSandbox(ctx, start.WorkspaceID, start.ID, sandboxID)
	} else {
		// It names no turn, so no turn's sandbox ends with this one.
		err = s.Sandbox.CleanupAgentDispatches(ctx, []store.AgentDispatch{{SessionID: start.ID, WorkspaceID: start.WorkspaceID, PreviousSandboxID: sandboxID}})
	}
	if err != nil {
		log.Printf("agent-session resume: end the unbound sandbox failed (session=%s sandbox=%s): %v", start.ID, sandboxID, err)
	}
}

// endClosingSandbox ends the closing sandbox that start replaces, whose disk is
// saved or owes nothing, and drops it from the session. It refuses, and the
// start with it, when the session stopped waiting for the start meanwhile,
// since the end deletes the egress policy a later start or turn uses, and when
// that sandbox runs after all or the runtime cannot say, since a save that
// failed may leave it running.
func (s *Service) endClosingSandbox(ctx context.Context, start, prev store.AgentSession) error {
	current, err := s.Store.GetAgentSession(ctx, start.ID)
	if err != nil {
		return err
	}
	if current.Phase != PhaseResuming || current.EditorStarts != start.EditorStarts || current.ArchivedAt != nil {
		return fmt.Errorf("the session no longer waits for this start (phase=%s)", current.Phase)
	}
	up, err := sandboxUp(ctx, s.Sandbox, prev)
	if err != nil {
		return fmt.Errorf("read whether the closing sandbox still runs: %w", err)
	}
	if up {
		return errors.New("the closing sandbox still runs")
	}
	if err := s.Sandbox.CancelAgentSessionSandbox(ctx, prev.WorkspaceID, prev.ID, prev.SandboxID); err != nil {
		return fmt.Errorf("end the closing sandbox: %w", err)
	}
	if err := s.Store.ClearAgentSessionSandbox(ctx, prev.ID, prev.SandboxID); err != nil {
		return fmt.Errorf("drop the closing sandbox: %w", err)
	}
	return nil
}

// settleEditorStart converges a session resume is starting a sandbox for. It
// returns to its finished phase, keeping the sandbox for the idle close, once
// the driver has checked the workspace out, failed to, or said nothing within
// the turn ceiling; a sandbox that is gone is dropped. A start that bound no
// sandbox within its own ceiling died with its replica: the session returns
// with none, or with the closing one the start had not ended, and the inventory
// reconcile ends whatever that start created.
func (c *Completer) settleEditorStart(ctx context.Context, record store.AgentSession) {
	waited := c.now().Sub(record.UpdatedAt)
	if record.SandboxID == "" {
		if waited >= editorStartBound {
			c.endEditorStart(ctx, record, "it bound no sandbox", false)
		}
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, statusReadTimeout)
	raw, err := c.Sandbox.ReadSessionStatus(readCtx, record.WorkspaceID, record.ID, record.SandboxID)
	cancel()
	var report statusReport
	switch {
	case errors.Is(err, core.ErrNotFound):
		c.endEditorStart(ctx, record, "its sandbox is gone", true)
		return
	case err == nil && json.Unmarshal([]byte(strings.TrimSpace(raw)), &report) == nil && report.State != "":
		if report.State != driverStateReady {
			// Not the state or the error it reports, which are the sandbox's text.
			log.Printf("agent-session completer: the editor's checkout did not report ready (session=%s)", record.ID)
		}
	case waited < turnCeiling(c.TurnTimeout):
		return // still checking out, or a read to retry
	}
	c.endEditorStart(ctx, record, "the sandbox is up", false)
}

// endEditorStart returns the session to its finished phase, and with lost its
// sandbox is dropped. It changes nothing once the start record is on is over.
func (c *Completer) endEditorStart(ctx context.Context, record store.AgentSession, why string, lost bool) {
	settled, err := c.Store.SettleAgentSessionEditorStart(ctx, record.ID, record.EditorStarts)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Printf("agent-session completer: settle the editor's start failed (session=%s): %v", record.ID, err)
		}
		return
	}
	log.Printf("agent-session completer: the editor's start settled, %s (session=%s phase=%s sandbox=%s)", why, record.ID, settled.Phase, settled.SandboxID)
	if lost {
		c.terminate(ctx, settled)
	}
}
