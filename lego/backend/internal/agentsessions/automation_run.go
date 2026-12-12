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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// AgentAutomationRun is one fire of an automation as every surface shows it
// (ADR101 D3, D7).
type AgentAutomationRun struct {
	AutomationID string     `json:"automationId"`
	FireAt       time.Time  `json:"fireAt"`
	Outcome      string     `json:"outcome"`
	SessionID    string     `json:"sessionId,omitempty"`
	MissedTicks  int        `json:"missedTicks"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	SettledAt    *time.Time `json:"settledAt,omitempty"`
	// Session is where the session the run started stands, so a run whose
	// session waits for a sandbox machine reads as queued, not dropped, and
	// one whose session did not start reads apart from a failed create
	// (ADR047 § w10/m497). Absent when the run started none or its session
	// was deleted.
	Session *AgentAutomationRunSession `json:"session,omitempty"`
}

// AgentAutomationRunSession is a run's session as the run's activity shows
// it: its coarse state, what it waits for and since when, and a failed
// start's code and cause, with the session view's names and meanings.
type AgentAutomationRunSession struct {
	State             string     `json:"state"`
	WaitingFor        string     `json:"waitingFor,omitempty"`
	WaitingSince      *time.Time `json:"waitingSince,omitempty"`
	FailureReasonCode string     `json:"failureReasonCode,omitempty"`
	FailureCause      string     `json:"failureCause,omitempty"`
}

// AgentAutomationRunList is a newest-first page of runs. NextCursor is the
// last run's fireAt as RFC 3339 with nanoseconds, empty on the last page.
type AgentAutomationRunList struct {
	AutomationID string               `json:"automationId"`
	Runs         []AgentAutomationRun `json:"runs"`
	NextCursor   string               `json:"nextCursor,omitempty"`
}

// RunAgentAutomationNow fires the automation immediately as a normal run
// (fire_at = now), under the same authorization, overlap and spend rules as a
// scheduled fire, and returns the settled run. The creator or a workspace admin
// may; the run executes as the creator (ADR101 D4), and the schedule is not
// advanced. An automation paused for a reason must be resumed first. A
// transient failure returns the error and leaves the run claimed: the recovery
// pass finishes it after the lease.
func (s *Service) RunAgentAutomationNow(ctx context.Context, ownerID, ref string) (AgentAutomationRun, error) {
	row, _, err := s.scopeAutomationManaged(ctx, ownerID, ref)
	if err != nil {
		return AgentAutomationRun{}, err
	}
	if row.PausedReason != "" {
		return AgentAutomationRun{}, core.NewConflictError(CodeAutomationPaused,
			"the automation is paused ("+row.PausedReason+"); resume it first", map[string]any{"pausedReason": row.PausedReason})
	}
	now := s.Now().UTC().Truncate(time.Microsecond)
	run, inserted, err := s.Automations.InsertManualRun(ctx, row.ID, now, now, automationLease)
	if errors.Is(err, store.ErrNotFound) {
		return AgentAutomationRun{}, errAutomationNotFound(ref)
	}
	if err != nil {
		return AgentAutomationRun{}, err
	}
	if !inserted {
		return AgentAutomationRun{}, errAutomationConflict("a run for this instant already exists; try again")
	}
	if err := s.fireAutomationRun(ctx, AuditVerbRunAgentAutomationNow, store.ClaimedRun{Run: run, Automation: row}); err != nil {
		return AgentAutomationRun{}, err
	}
	settled, err := s.storedRun(ctx, run)
	if err != nil {
		return AgentAutomationRun{}, err
	}
	return automationRunView(settled), nil
}

// AgentAutomationRuns lists an automation's runs, newest first, a page at a
// time: cursor is the previous page's nextCursor (RFC 3339 with nanoseconds).
func (s *Service) AgentAutomationRuns(ctx context.Context, ownerID, ref, cursor string, limit int) (AgentAutomationRunList, error) {
	row, err := s.authorizeAutomationRuns(ctx, ownerID, ref)
	if err != nil {
		return AgentAutomationRunList{}, err
	}
	return s.automationRunsFetched(ctx, row, cursor, limit)
}

// authorizeAutomationRuns is AgentAutomationRuns' head: it routes the ref to
// its workspace and authorizes the runs read there. Adapters run it before
// judging the limit so an unauthorized caller reads the authz refusal, never
// the limit's 400. WithAuditVerb keeps the agentsessions.AgentAutomationRuns
// audit verb the s.AgentAutomationRuns call recorded: through scopeAutomation
// callerVerb would otherwise read the adapter closure's frame.
func (s *Service) authorizeAutomationRuns(ctx context.Context, ownerID, ref string) (store.AgentAutomation, error) {
	row, _, err := s.scopeAutomation(core.WithAuditVerb(ctx, "agentsessions.AgentAutomationRuns"), ownerID, ref, core.RelCanCreate, "")
	if err != nil {
		return store.AgentAutomation{}, err
	}
	return row, nil
}

// automationRunsFetched is AgentAutomationRuns for an automation the caller
// already scoped and authorized (authorizeAutomationRuns): the cursor, the
// page, and the views, without the gate.
func (s *Service) automationRunsFetched(ctx context.Context, row store.AgentAutomation, cursor string, limit int) (AgentAutomationRunList, error) {
	var after time.Time
	var err error
	if cursor != "" {
		if after, err = time.Parse(time.RFC3339Nano, cursor); err != nil {
			return AgentAutomationRunList{}, automationInvalid("cursor", "cursor must be a value returned as nextCursor (RFC 3339 time)")
		}
	}
	limit, err = normalizePageLimit(limit, defaultAutomationPageSize, 200)
	if err != nil {
		return AgentAutomationRunList{}, err
	}
	rows, err := s.Automations.ListRuns(ctx, row.ID, after, limit+1)
	if err != nil {
		return AgentAutomationRunList{}, err
	}
	out := AgentAutomationRunList{AutomationID: row.ID, Runs: make([]AgentAutomationRun, 0, len(rows))}
	if len(rows) > limit {
		rows = rows[:limit]
		out.NextCursor = rows[limit-1].FireAt.UTC().Format(time.RFC3339Nano)
	}
	for _, r := range rows {
		out.Runs = append(out.Runs, automationRunView(r))
	}
	return out, nil
}

func automationRunView(r store.AgentAutomationRun) AgentAutomationRun {
	view := AgentAutomationRun{
		AutomationID: r.AutomationID, FireAt: r.FireAt, Outcome: r.Outcome, SessionID: r.SessionID,
		MissedTicks: r.MissedTicks, Error: r.Error, CreatedAt: r.CreatedAt, SettledAt: r.SettledAt,
	}
	if g := r.Session; g != nil {
		session := AgentAutomationRunSession{State: stateOf(g.Phase), FailureReasonCode: g.FailureReasonCode}
		session.WaitingFor, session.WaitingSince, session.FailureCause = startState(g.Phase, g.SandboxID, g.SandboxWaitSince, g.FailureReasonCode, g.FailureCause)
		view.Session = &session
	}
	return view
}

// storedRun re-reads a run row (its settled state).
func (s *Service) storedRun(ctx context.Context, run store.AgentAutomationRun) (store.AgentAutomationRun, error) {
	rows, err := s.Automations.ListRuns(ctx, run.AutomationID, run.FireAt.Add(time.Microsecond), 1)
	if err != nil {
		return store.AgentAutomationRun{}, err
	}
	if len(rows) == 0 || !rows[0].FireAt.Equal(run.FireAt) {
		return run, nil
	}
	return rows[0], nil
}
