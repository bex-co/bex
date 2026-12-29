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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's execution record vocabulary (`GET /sandboxes/{id}/execs`).
const (
	ExecutionTypeRuns  = "runs"
	ExecutionTypeFiles = "files"

	// ExecutionOperationSync is a tokenless buffered exec (MCP sandbox_exec);
	// a streamed run records ConnectOperationStream.
	ExecutionOperationSync = "sync"
)

// maxExecutionCommand bounds the command a record keeps; Render documents
// "the truncated command" without a length.
const maxExecutionCommand = 1024

// executionStopTimeout bounds the write that closes a record after its stream
// ended, whatever ended it.
const executionStopTimeout = 5 * time.Second

// executionRecordTimeout bounds the write that opens a record.
const executionRecordTimeout = 2 * time.Second

// ExecutionStore is where execution records live; *store.PGStore implements it.
type ExecutionStore interface {
	RecordSandboxExecution(ctx context.Context, e store.SandboxExecution) error
	SetSandboxExecutionCommand(ctx context.Context, workspaceID, executionID, command string) error
	StopSandboxExecution(ctx context.Context, workspaceID, executionID string, stoppedAt time.Time, exitCode *int) error
	StopOpenSandboxExecutions(ctx context.Context, workspaceID, sandboxID string, stoppedAt time.Time) error
	TouchSandboxExecution(ctx context.Context, workspaceID, executionID string, seenAt time.Time) error
	StopStaleSandboxExecutions(ctx context.Context, workspaceID, sandboxID string, staleBefore time.Time) error
	OpenSandboxExecutions(ctx context.Context, workspaceID, sandboxID string, seenBefore time.Time, limit int) ([]store.OpenSandboxExecution, error)
	SandboxExecutions(ctx context.Context, workspaceID, sandboxID, after string, limit int) ([]store.SandboxExecution, error)
	SandboxExecution(ctx context.Context, workspaceID, sandboxID, executionID string) (store.SandboxExecution, error)
	PruneSandboxExecutions(ctx context.Context, workspaceID string, live []string) error
}

// Execution is Render's execution record.
type Execution struct {
	ID        string     `json:"id"`
	SandboxID string     `json:"sandboxId"`
	Type      string     `json:"type"`
	Operation string     `json:"operation"`
	Command   string     `json:"command,omitempty"`
	UserID    string     `json:"userId"`
	StartedAt time.Time  `json:"startedAt"`
	StoppedAt *time.Time `json:"stoppedAt,omitempty"`
	ExitCode  *int       `json:"exitCode,omitempty"`
}

// ExecutionEnvelope is one item of Render's execution list.
type ExecutionEnvelope struct {
	Execution Execution `json:"execution"`
	Cursor    string    `json:"cursor"`
}

func truncateCommand(command string) string {
	return core.BoundText(command, maxExecutionCommand)
}

// recordExecution writes a started execution. History is informational: a
// store failure is logged and never refuses the command or transfer.
func (s *Service) recordExecution(ctx context.Context, e store.SandboxExecution) {
	if s.Executions == nil {
		return
	}
	e.Command = truncateCommand(e.Command)
	// Bounded: this write sits in front of a mint or a stream's first byte.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), executionRecordTimeout)
	defer cancel()
	if err := s.Executions.RecordSandboxExecution(ctx, e); err != nil {
		log.Printf("sandbox: record execution %s of %s: %v", e.ID, e.SandboxID, err)
	}
}

// recordExecutionCommand records the command an unbound connect token's
// redeem ran (w3/065), best effort like the record it completes.
func (s *Service) recordExecutionCommand(ctx context.Context, ws, executionID, command string) {
	if s.Executions == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), executionRecordTimeout)
	defer cancel()
	if err := s.Executions.SetSandboxExecutionCommand(ctx, ws, executionID, truncateCommand(command)); err != nil {
		log.Printf("sandbox: record the command of execution %s: %v", executionID, err)
	}
}

// executionHeartbeat is how often a running execution refreshes its record;
// executionStaleAfter is how long a record may go unrefreshed before a read
// closes it. It outlasts LongResumeWait: a record minted with its connect
// token is first refreshed only once a resume wait ends and the stream opens
// (w8/m151). executionProbeAfter is how long one may go unrefreshed before a
// read asks the command registry about it: two missed heartbeats mean its
// stream is gone, and the registry ends a record only at its command's own
// exit, so asking before executionStaleAfter closes nothing still running.
const (
	executionHeartbeat  = 30 * time.Second
	executionStaleAfter = LongResumeWait + 2*time.Minute
	executionProbeAfter = 2 * executionHeartbeat
)

// keepExecutionAlive refreshes an open record every executionHeartbeat until
// the returned stop runs, so a record whose bex-api went away mid-stream ends
// at its last heartbeat (closeStaleExecutions) instead of reading "running"
// forever (w8/m151).
func (s *Service) keepExecutionAlive(ctx context.Context, workspace, executionID string) (stop func()) {
	if s.Executions == nil || executionID == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(executionHeartbeat)
		defer ticker.Stop()
		for {
			s.touchExecution(ctx, workspace, executionID)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (s *Service) touchExecution(ctx context.Context, workspace, executionID string) {
	ctx, cancel := context.WithTimeout(ctx, executionRecordTimeout)
	defer cancel()
	if err := s.Executions.TouchSandboxExecution(ctx, workspace, executionID, s.Now()); err != nil && ctx.Err() == nil {
		log.Printf("sandbox: refresh execution %s: %v", executionID, err)
	}
}

// closeStaleExecutions ends the sandbox's records whose stream stopped
// refreshing them, before a history or events read reports them (w8/m151,
// w1/228). In a running sandbox it first asks the command registry about the
// records past executionProbeAfter (w32/m381): a command still running keeps
// its record open, and one that ended closes it at its own exit with its exit
// code. Only the rest end at their last refresh, with no exit code, once past
// executionStaleAfter. live is the sandbox, nil once it has ended.
func (s *Service) closeStaleExecutions(ctx context.Context, h historyTarget) {
	now := s.Now()
	staleBefore := now.Add(-executionStaleAfter)
	if live := h.live; live != nil && idleTracked(*live) && mapOpenSandboxStatus(live.Status.State) == StatusRunning && s.execEnabled() {
		open, err := s.Executions.OpenSandboxExecutions(ctx, h.workspace, h.sandboxID, now.Add(-executionProbeAfter), maxProbedCommands)
		if err != nil {
			log.Printf("sandbox: open executions of %s: %v", h.sandboxID, err)
		} else if len(open) > 0 {
			if _, _, err := s.reconcileCommands(ctx, h.workspace, *live, open); err != nil {
				// Unknown, so none is ended: a command may still be running.
				log.Printf("sandbox: command registry of %s: %v", h.sandboxID, err)
			}
			return
		}
	}
	if err := s.Executions.StopStaleSandboxExecutions(ctx, h.workspace, h.sandboxID, staleBefore); err != nil {
		log.Printf("sandbox: close stale executions of %s: %v", h.sandboxID, err)
	}
}

// stopExecution closes a record; exitCode is nil when none was reported.
func (s *Service) stopExecution(ctx context.Context, workspace, executionID string, exitCode *int) {
	s.stopExecutionAt(ctx, workspace, executionID, s.Now(), exitCode)
}

// stopExecutionAt closes a record at the instant its command ended.
func (s *Service) stopExecutionAt(ctx context.Context, workspace, executionID string, at time.Time, exitCode *int) {
	if s.Executions == nil || executionID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), executionStopTimeout)
	defer cancel()
	if err := s.Executions.StopSandboxExecution(ctx, workspace, executionID, at, exitCode); err != nil {
		log.Printf("sandbox: stop execution %s: %v", executionID, err)
	}
}

// executionsTarget authorizes a history read exactly as a sandbox read (Get's
// scope, relation, ownership and agent-session gate), without Get's
// projection: a sandbox the caller cannot Get has no history they can see. A
// stop resolves the sandbox the same way under the relation of running a
// command, and in an agent session's sandbox needs agents.manage, as the
// command's exec did.
func (s *Service) executionsTarget(ctx context.Context, sandboxID, relation string) (historyTarget, error) {
	// Hand the calling verb's name down: executionsTargetAs always
	// authorizes with AuthorizeAs, so no derived-verb frame remains for a
	// closure caller to be misrecorded under.
	return s.executionsTargetAs(ctx, sandboxID, relation, core.CurrentVerb(ctx))
}

// executionsTargetAs is executionsTarget with the audit verb named by the
// caller, for a list adapter that authorizes before judging its arguments:
// the verb the ListExecutions call recorded (sandbox.ListExecutions), not
// the closure's frame.
func (s *Service) executionsTargetAs(ctx context.Context, sandboxID, relation, verb string) (historyTarget, error) {
	ctx, err := s.authorizeSandbox(ctx, sandboxID, verb, relation)
	if err != nil {
		return historyTarget{}, err
	}
	if relation != core.RelCanView {
		if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
			return historyTarget{}, err
		}
	}
	if !s.enabled() || s.Executions == nil {
		return historyTarget{}, core.ErrSandboxesUnavailable
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return historyTarget{}, err
	}
	ws := s.WorkspaceOrDefault(ctx)
	action := core.KeyAgentsView
	if relation != core.RelCanView {
		action = core.KeyAgentsManage
	}
	// A create OpenSandbox does not list yet has its history from its record
	// (w22/m791, w33/m1059), and an ended sandbox's stays readable (w3/m318).
	live, recorded, err := s.liveOrRecorded(ctx, key, ws, sandboxID)
	if err != nil {
		return historyTarget{}, err
	}
	h := historyTarget{workspace: ws, sandboxID: recorded.ID, agentSession: recorded.agentSession, live: live}
	if live != nil {
		h.sandboxID, h.agentSession = canonicalID(*live), live.Metadata[metadataAgentSession]
	}
	if err := s.agentSessionGate(ctx)(h.agentSession, sandboxID, action); err != nil {
		return historyTarget{}, err
	}
	return h, nil
}

// historyTarget is the sandbox a history read resolved to: its workspace,
// public id, agent-session binding when any, and the live sandbox (nil once it
// has ended or while unlisted).
type historyTarget struct {
	workspace, sandboxID string
	agentSession         string
	live                 *osSandbox
}

// ListExecutions is Render's `GET /sandboxes/{id}/execs`: newest first,
// resuming after the execution id `after`, each item carrying its cursor.
func (s *Service) ListExecutions(ctx context.Context, sandboxID, after string, limit int) ([]ExecutionEnvelope, error) {
	h, err := s.executionsTarget(ctx, sandboxID, core.RelCanView)
	if err != nil {
		return nil, err
	}
	return s.listExecutionsFetched(ctx, h, after, limit)
}

// listExecutionsFetched is ListExecutions past its sandbox resolution: the
// GraphQL and MCP adapters resolve the sandbox first (naming the
// sandbox.ListExecutions verb) so a denied caller reads the refusal, never
// the limit's 400.
func (s *Service) listExecutionsFetched(ctx context.Context, h historyTarget, after string, limit int) ([]ExecutionEnvelope, error) {
	if err := core.CheckBareCursor(after, nil, ids.SandboxExecution); err != nil {
		return nil, err
	}
	views, err := s.listExecutionViewsFetched(ctx, h, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ExecutionEnvelope, len(views))
	for i, v := range views {
		out[i] = ExecutionEnvelope{Execution: v, Cursor: v.ID}
	}
	return out, nil
}

func (s *Service) listExecutionViewsFetched(ctx context.Context, h historyTarget, after string, limit int) ([]Execution, error) {
	s.closeStaleExecutions(ctx, h)
	rows, err := s.Executions.SandboxExecutions(ctx, h.workspace, h.sandboxID, after, limit)
	if err != nil {
		return nil, err
	}
	return s.executionViews(ctx, rows)
}

// GetExecution is Render's `GET /sandboxes/{id}/execs/{execId}`.
func (s *Service) GetExecution(ctx context.Context, sandboxID, executionID string) (Execution, error) {
	h, err := s.executionsTarget(ctx, sandboxID, core.RelCanView)
	if err != nil {
		return Execution{}, err
	}
	s.closeStaleExecutions(ctx, h)
	row, err := s.executionRecord(ctx, h, executionID)
	if err != nil {
		return Execution{}, err
	}
	views, err := s.executionViews(ctx, []store.SandboxExecution{row})
	if err != nil {
		return Execution{}, err
	}
	return views[0], nil
}

// executionRecord reads one record of the resolved sandbox; an id the sandbox
// does not hold is the reads' named not-found. REST's read takes an id of any
// shape (w6/420), and one no text column can hold names no record.
func (s *Service) executionRecord(ctx context.Context, h historyTarget, executionID string) (store.SandboxExecution, error) {
	if core.ValidText(executionID) {
		row, err := s.Executions.SandboxExecution(ctx, h.workspace, h.sandboxID, executionID)
		if !errors.Is(err, store.ErrNotFound) {
			return row, err
		}
	}
	return store.SandboxExecution{}, core.NewNotFoundError("SANDBOX_EXECUTION_NOT_FOUND", "sandbox execution not found", idParams(ids.SandboxExecution, executionID))
}

// CodeSandboxExecutionNotStoppable refuses a stop of an execution the
// endpoint cannot stop. Render documents the refusal for a file transfer
// (its OpenAPI of 2026-12-02: "File-transfer executions cannot be stopped
// with this endpoint") without publishing its code, so the name is bex's.
const CodeSandboxExecutionNotStoppable = "SANDBOX_EXECUTION_NOT_STOPPABLE"

// CodeSandboxExecutionStopped refuses the start of a command whose execution
// was stopped before the command began (stoppedBeforeStart).
const CodeSandboxExecutionStopped = "SANDBOX_EXECUTION_STOPPED"

// StopExecution is Render's `POST /sandboxes/{sandboxId}/execs/{execId}/stop`
// (w3/m749): "Stop a running command without terminating the sandbox. This
// operation is idempotent when the command has already finished.
// File-transfer executions cannot be stopped with this endpoint." It needs
// what running a command needs, since it decides what runs in the sandbox.
//
// An ended record answers nil with nothing changed. An open one is ended
// through the sandbox's command registry (commandStop) and closes at the end
// the command logged, with the exit status it reported. A sandbox that is
// not running has no command to reach, so the record closes with no exit
// code, and the stop never resumes a suspended sandbox. The same holds for a
// record whose connect token has not been redeemed (stoppedBeforeStart then
// refuses the start) and for one the registry does not know, whose command
// died with its wrapper. A command that was handed to the gateway moments ago
// may not be registered yet, so the stop waits for it (w3-routine/309).
func (s *Service) StopExecution(ctx context.Context, sandboxID, executionID string) error {
	origDefer := core.DefersAllowedWriteAudit(ctx)
	h, err := s.executionsTargetAs(core.WithDeferredAllowedWriteAudit(ctx), sandboxID, core.RelCanCreate, "sandbox.StopExecution")
	if err != nil {
		return err
	}
	if h.agentSession != "" {
		if err := s.AuthorizeFreshOn(ctx, core.RelCanViewSensitive, agentsession.SessionObject(h.agentSession)); err != nil {
			return err
		}
	}
	if h.agentSession != "" || (h.live != nil && !idleTracked(*h.live)) {
		// Its commands are not in a registry (agentExecArgv), so there is no
		// process to find. Refuse before reading or mutating execution records
		// on both live and ended agent-session sandboxes.
		return core.NewBadRequestError(CodeSandboxExecutionNotStoppable,
			"Commands in an agent session's sandbox cannot be stopped with this endpoint.",
			idParams(ids.SandboxExecution, executionID))
	}
	row, err := s.executionRecord(ctx, h, executionID)
	if err != nil {
		return err
	}
	if row.Type != ExecutionTypeRuns {
		return core.NewBadRequestError(CodeSandboxExecutionNotStoppable,
			"File-transfer executions cannot be stopped with this endpoint.",
			map[string]any{"id": row.ID, "type": row.Type})
	}
	if row.StoppedAt != nil {
		return nil
	}
	recordAllowed := func() {
		if !origDefer {
			s.RecordAllowedWrite(ctx, "sandbox.StopExecution", core.RelCanCreate, h.workspace, "", row.ID)
		}
	}
	// A command is reached only in a sandbox that runs, or that reads a state
	// bex cannot tell from running (errored, unknown, not reported yet: the
	// gateway answers for one that turns out to be gone).
	status := StatusTerminated
	if h.live != nil {
		status = mapOpenSandboxStatus(h.live.Status.State)
	}
	if status != StatusRunning && status != StatusErrored {
		s.stopExecution(ctx, h.workspace, row.ID, nil)
		recordAllowed()
		return nil
	}
	if !s.execEnabled() {
		return core.ErrSandboxesUnavailable
	}
	if row.SeenAt == nil {
		// The start refreshes the record before it reads whether it was
		// stopped (openGateway), and a closed record is not refreshed: still
		// unseen once closed, its command never starts and there is nothing to
		// look for. One seen by then was starting, and is stopped below.
		s.stopExecution(ctx, h.workspace, row.ID, nil)
		if row, err = s.executionRecord(ctx, h, executionID); err != nil {
			return err
		}
		if row.SeenAt == nil {
			recordAllowed()
			return nil
		}
	}
	// With its stream up, or gone for less than a heartbeat, a command the
	// registry does not know may be about to start. Later it never will.
	var wait time.Duration
	if s.Now().Sub(*row.SeenAt) <= executionHeartbeat {
		wait = entryWait
	}
	report, err := s.stopCommand(ctx, h.workspace, h.live.ID, row.ID, wait)
	if _, gone := TerminationOf(err); gone {
		// The sandbox's container ended under the stop, and its commands with it.
		s.stopExecution(ctx, h.workspace, row.ID, nil)
		recordAllowed()
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case len(report.exited) > 0:
		// Activity at the command's end, as when the registry is read for the
		// idle sweeper: the idle window runs from there.
		s.touchActivityAt(ctx, h.workspace, h.live.ID, s.closeExited(ctx, h.workspace, report.exited[0], s.Now()))
	case len(report.running) > 0:
		return unreachable("the command did not end in time")
	default:
		s.stopExecution(ctx, h.workspace, row.ID, nil)
	}
	recordAllowed()
	return nil
}

// stoppedBeforeStart refuses the start of a command whose record a stop
// already closed: a connect token's record exists from its mint, so a stop
// can arrive before the redeem, or while the redeem waits for a resume, and
// the command must then never start. A record that cannot be read refuses
// nothing, as for every history write.
func (s *Service) stoppedBeforeStart(ctx context.Context, ws, sandboxID, executionID string) error {
	if s.Executions == nil || executionID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, executionRecordTimeout)
	defer cancel()
	row, err := s.Executions.SandboxExecution(ctx, ws, sandboxID, executionID)
	if err != nil || row.StoppedAt == nil {
		return nil
	}
	return core.NewConflictError(CodeSandboxExecutionStopped,
		fmt.Sprintf("sandbox execution %s was stopped before its command started", executionID),
		map[string]any{"id": executionID})
}

// executionViews projects records, showing each subject as its Render usr-
// id where it has one.
func (s *Service) executionViews(ctx context.Context, rows []store.SandboxExecution) ([]Execution, error) {
	subjects := make([]string, 0, len(rows))
	for _, r := range rows {
		subjects = append(subjects, r.Subject)
	}
	slices.Sort(subjects)
	users, err := s.personIDs(ctx, slices.Compact(subjects))
	if err != nil {
		return nil, err
	}
	out := make([]Execution, len(rows))
	for i, r := range rows {
		user := users[r.Subject]
		out[i] = Execution{
			ID: r.ID, SandboxID: r.SandboxID, Type: r.Type, Operation: r.Operation,
			Command: r.Command, UserID: user, StartedAt: r.StartedAt.UTC(),
			StoppedAt: r.StoppedAt, ExitCode: r.ExitCode,
		}
	}
	return out, nil
}

// exitSniffer passes an exec SSE stream through unchanged while reading the
// exit code from its `event: exit` frame. Only the current line is held, and
// at most maxSniffLine bytes of it.
type exitSniffer struct {
	line     []byte
	event    string
	exitCode *int
}

const maxSniffLine = 4096

func (x *exitSniffer) observe(p []byte) {
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		chunk := p
		if i >= 0 {
			chunk = p[:i]
		}
		if room := maxSniffLine - len(x.line); room > 0 {
			x.line = append(x.line, chunk[:min(len(chunk), room)]...)
		}
		if i < 0 {
			return
		}
		x.endLine()
		p = p[i+1:]
	}
}

var (
	sseEventPrefix = []byte("event: ")
	sseDataPrefix  = []byte("data: ")
)

func (x *exitSniffer) endLine() {
	line := bytes.TrimSuffix(x.line, []byte("\r"))
	defer func() { x.line = x.line[:0] }()
	switch {
	case bytes.HasPrefix(line, sseEventPrefix):
		x.event = string(line[len(sseEventPrefix):])
	case x.event == "exit" && bytes.HasPrefix(line, sseDataPrefix):
		if code := decodeExitCode(line[len(sseDataPrefix):]); code != nil {
			x.exitCode = code
		}
	}
}

// decodeExitCode reads an `exit` frame's code. The gateway emits the pinned
// Render CLI's `exit_code` (w7/m147) and, for one release, the pre-m147
// `exitCode` beside it; a reader may meet either while the gateway and
// bex-api roll out apart.
func decodeExitCode(payload []byte) *int {
	var ev struct {
		ExitCode       *int `json:"exit_code"`
		LegacyExitCode *int `json:"exitCode"`
	}
	if json.Unmarshal(payload, &ev) != nil {
		return nil
	}
	if ev.ExitCode != nil {
		return ev.ExitCode
	}
	return ev.LegacyExitCode
}
