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
	"log"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The in-sandbox spawn path (ADR102 D9). A running agent starts a child session
// through its Pod-bound gateway URL; nothing about the caller is a bex
// credential. Authorization is decided in two layers:
//
//  1. The gateway proved which session's sandbox is calling, and
//     SpawnSession re-checks that the Pod is that session's current sandbox in
//     a working phase. That session IS the parent; the request body cannot
//     name another.
//  2. The agent acts as the member its current turn works for
//     (agent_session_turns.started_by), whoever created the session: that
//     identity goes through the same Create, Steer, Cancel and Wait as any
//     client, so can_create on the workspace and can_operate on the session
//     are re-checked now. A turn so reaches what its own member may, never
//     what the session's creator may, and a colleague's turn starts children
//     after the creator has left. The child is that member's session.
//     A turn that names nobody (from before the column) works for the
//     session's creator; with no creator either, there is no one to act as.

const (
	// SpawnNoCreatorCode: neither the parent's turn nor the parent records a
	// member to act as.
	SpawnNoCreatorCode = "AGENT_SESSION_SPAWN_NO_CREATOR"
	// SpawnCreatorForbiddenCode: the member the parent's turn works for may not
	// do this here.
	SpawnCreatorForbiddenCode = "AGENT_SESSION_SPAWN_CREATOR_FORBIDDEN"
	// ChildRepoMismatchCode: a child works in its parent's repository.
	ChildRepoMismatchCode = "AGENT_SESSION_CHILD_REPO_MISMATCH"
)

// SpawnRequest is what a session may say about its child. Everything else
// (agent, model, template, workspace, parent, egress) comes from the parent.
type SpawnRequest struct {
	Task string
	// Repo, when set, must be the parent's own repository: a child never
	// reaches a repository its parent could not.
	Repo   string
	Branch string
	Title  string
	Tags   []string
	// MaxSpendUSD, when set, must not exceed what the parent's tree has left.
	MaxSpendUSD *float64
	// SecretNames narrows the parent's secrets; nil inherits all of them and
	// an empty list gives the child none.
	SecretNames *[]string
	// IdempotencyKey is the caller's key for this one child; the create key
	// is derived from it and the parent, so a retried tool call returns the
	// first child. Nil means no idempotency.
	IdempotencyKey *string
}

// forbiddenCode is the code of core.ErrForbidden, the bare authorization denial.
const forbiddenCode = "FORBIDDEN"

// spawnKeyPrefix keeps spawn keys apart from client and automation keys.
const spawnKeyPrefix = "spawn:"

// spawnChild starts one child of parent, the session as it was when the
// request was proven to come from its current sandbox (SpawnSession): the child
// is started for that turn's member, also when another turn has begun since.
// This method decides what the child may do and creates it through Create, so
// the limits, spend, secrets and persistence are the ones every client gets.
// The returned view has Created false on an idempotent replay.
func (s *Service) spawnChild(ctx context.Context, parent store.AgentSession, req SpawnRequest) (View, error) {
	ctx, err := s.asTurnStarter(ctx, parent)
	if err != nil {
		return View{}, err
	}
	var config AgentConfig
	if err := json.Unmarshal(parent.AgentConfig, &config); err != nil {
		return View{}, err
	}
	repo, err := childRepo(parent, req.Repo)
	if err != nil {
		return View{}, err
	}
	create := CreateRequest{
		OwnerID: parent.WorkspaceID, Repo: optional(repo), Branch: req.Branch,
		AgentConfig: AgentConfig{Agent: config.Agent, Model: config.Model, Template: config.Template, Task: req.Task},
		Title:       req.Title, Tags: req.Tags, MaxSpendUSD: req.MaxSpendUSD,
		ParentSessionID: &parent.ID,
	}
	if req.SecretNames != nil {
		create.SecretNames = append([]string{}, *req.SecretNames...)
	}
	if req.IdempotencyKey != nil {
		create.IdempotencyKey, create.platformKey = new(spawnKeyPrefix+parent.ID+":"+*req.IdempotencyKey), true
	}
	view, err := s.Create(ctx, create)
	var coded *core.CodedError
	if errors.Is(err, core.ErrForbidden) && errors.As(err, &coded) && coded.Code == forbiddenCode {
		// The bare authorization denial: a feature-specific forbidden keeps its own code.
		return View{}, core.NewForbiddenError(SpawnCreatorForbiddenCode,
			"the person this turn works for can no longer start sessions in this workspace", nil)
	}
	return view, err
}

// asTurnStarter is ctx acting, in parent's workspace, as the member the turn
// parent was read in works for (store.AgentSessionTurn.StartedBy). It is a
// stored subject's identity, as an automation's creator is (ADR101 D4), so
// every verb called with it decides again what that member may do.
func (s *Service) asTurnStarter(ctx context.Context, parent store.AgentSession) (context.Context, error) {
	starter, err := s.Store.AgentSessionTurnStarter(ctx, parent.ID, parent.Turns)
	if err != nil {
		return nil, mapStoreError(parent.ID, err)
	}
	if starter == "" {
		return nil, core.NewForbiddenError(SpawnNoCreatorCode,
			"this session does not record who it works for, so it cannot start or manage child sessions; a new message to it starts a turn that can", nil)
	}
	id, err := s.StoredIdentity(ctx, starter)
	if err != nil {
		return nil, err
	}
	return core.WithWorkspace(core.WithIdentity(ctx, id), parent.WorkspaceID), nil
}

// childRepo is the repository a child works in: the parent's own.
func childRepo(parent store.AgentSession, requested string) (string, error) {
	if requested == "" {
		return parent.Repo, nil
	}
	normalized, err := agentsession.NormalizeRepository(requested)
	if err != nil || parent.Repo == "" || normalized != parent.Repo {
		return "", core.NewBadRequestError(ChildRepoMismatchCode,
			"a child session works in its parent's repository; leave repo empty to use it",
			map[string]any{"field": "repo", "parentSessionId": parent.ID})
	}
	return parent.Repo, nil
}

// verifiedParent re-reads the session the gateway named and holds the Pod to
// the same current-sandbox rule as every other gateway verb. A sandbox starting
// for a person's editor (resuming) runs no turn, so there is no member it would
// act for. A session that reviews a pull request (ADR047 D11) gets no
// child-session verb: a child, one a person started under it too, can push and
// merge, which it may not.
func (s *Service) verifiedParent(ctx context.Context, envelope agentsession.SpawnEnvelope) (store.AgentSession, error) {
	record, err := s.Store.GetAgentSession(ctx, envelope.SessionID)
	if err != nil || record.Phase == PhaseResuming || !agentsession.CurrentSandboxCaller(record, envelope.Workspace, envelope.PodName, envelope.PodUID) {
		return store.AgentSession{}, agentsession.NewSpawnError(agentsession.SpawnForbidden, "this session is not running a sandbox")
	}
	if record.IsReview() {
		return store.AgentSession{}, agentsession.NewSpawnError(agentsession.SpawnForbidden, "a session that reviews a pull request cannot start or reach child sessions")
	}
	return record, nil
}

// SpawnSession is the internal spawn verb: spawnChild for a gateway-verified
// Pod, with every refusal in the sandbox's vocabulary. Named refusals of the
// create path (depth, fan-out, spend, secrets, ...) pass through under their
// own code and message.
func (s *Service) SpawnSession(ctx context.Context, envelope agentsession.SpawnEnvelope) (agentsession.SpawnResponse, error) {
	parent, err := s.verifiedParent(ctx, envelope)
	if err != nil {
		return agentsession.SpawnResponse{}, err
	}
	// The agent asked through its sandbox's bex MCP server (spawn_session),
	// which the gateway relays to the internal listener, where no request
	// records an origin. The child is agent work over MCP (ADR113 D7).
	ctx = core.WithRequestOrigin(ctx, core.RequestOrigin{Transport: core.TransportMCP})
	content := envelope.Spawn
	view, err := s.spawnChild(ctx, parent, SpawnRequest{
		Task: content.Task, Repo: content.Repo, Branch: content.Branch, Title: content.Title, Tags: content.Tags,
		MaxSpendUSD: content.MaxSpendUSD, SecretNames: content.SecretNames, IdempotencyKey: content.IdempotencyKey,
	})
	if err != nil {
		return agentsession.SpawnResponse{}, spawnRefusal(parent.ID, err)
	}
	return agentsession.SpawnResponse{SessionID: view.ID, State: view.State, Created: view.Created == nil || *view.Created}, nil
}

// spawnRefusal puts a service error in the sandbox's vocabulary. A coded
// error keeps its code and message; anything else is logged and reported as
// unavailable, never relayed.
func spawnRefusal(parentID string, err error) *agentsession.SpawnError {
	return childRefusal(parentID, "started", err)
}

// childRefusal is spawnRefusal for any child verb; done names what failed
// ("started", "messaged", "canceled", "waited on"). The bare authorization
// denial reads as the lost access of the member the turn works for, as on a
// spawn.
func childRefusal(parentID, done string, err error) *agentsession.SpawnError {
	var coded *core.CodedError
	if errors.As(err, &coded) && coded.Code == forbiddenCode {
		return agentsession.NewSpawnError(SpawnCreatorForbiddenCode, "the person this turn works for can no longer act in this workspace")
	}
	if errors.As(err, &coded) && coded.Code != "" {
		return agentsession.NewSpawnError(coded.Code, coded.Error())
	}
	log.Printf("agent-session child: not %s (parent=%s): %v", done, parentID, err)
	return agentsession.NewSpawnError(agentsession.SpawnUnavailable, "the child session could not be "+done)
}

// ReadChildSession is the internal child-read verb: one descendant of the
// verified session (a child, a grandchild, ...), never a sibling, an ancestor
// or any other session. A session outside the descendants reads as not found,
// so the sandbox learns nothing about sessions it did not start.
func (s *Service) ReadChildSession(ctx context.Context, envelope agentsession.SpawnEnvelope) (agentsession.ChildView, error) {
	parent, err := s.verifiedParent(ctx, envelope)
	if err != nil {
		return agentsession.ChildView{}, err
	}
	if err := s.requireDescendants(ctx, parent, envelope.ChildID); err != nil {
		return agentsession.ChildView{}, err
	}
	return s.childView(ctx, envelope.ChildID)
}

// MessageChildSession starts a follow-up turn on one of the parent's
// descendants (w9/m346), or queues the message behind the child's running one,
// as the member the parent's turn works for: Steer's own can_create check and
// every steer rule apply, and its refusals pass through by name.
func (s *Service) MessageChildSession(ctx context.Context, envelope agentsession.SpawnEnvelope) (agentsession.ChildView, error) {
	parent, starterCtx, err := s.coordinatingParent(ctx, envelope, envelope.ChildID)
	if err != nil {
		return agentsession.ChildView{}, err
	}
	view, err := s.Steer(starterCtx, SteerRequest{SessionID: envelope.ChildID, Prompt: envelope.Message.Prompt})
	if err != nil {
		return agentsession.ChildView{}, childRefusal(parent.ID, "messaged", err)
	}
	return childViewOf(view), nil
}

// CancelChildSession cancels one of the parent's descendants, as the member
// the parent's turn works for.
func (s *Service) CancelChildSession(ctx context.Context, envelope agentsession.SpawnEnvelope) (agentsession.ChildView, error) {
	parent, starterCtx, err := s.coordinatingParent(ctx, envelope, envelope.ChildID)
	if err != nil {
		return agentsession.ChildView{}, err
	}
	view, err := s.Cancel(starterCtx, envelope.ChildID)
	if err != nil {
		return agentsession.ChildView{}, childRefusal(parent.ID, "canceled", err)
	}
	return childViewOf(view), nil
}

// WaitChildSessions blocks until every named descendant has settled or the
// deadline passes (Wait's LISTEN-driven loop), as the member the parent's turn
// works for. It answers with each child's state; outcomes are read with
// ReadChildSession.
func (s *Service) WaitChildSessions(ctx context.Context, envelope agentsession.SpawnEnvelope) (agentsession.SpawnWaitResponse, error) {
	parent, starterCtx, err := s.coordinatingParent(ctx, envelope, envelope.Wait.ChildIDs...)
	if err != nil {
		return agentsession.SpawnWaitResponse{}, err
	}
	var timeout *int
	if envelope.Wait.TimeoutSeconds != 0 {
		t := envelope.Wait.TimeoutSeconds
		timeout = &t
	}
	result, err := s.Wait(starterCtx, WaitRequest{IDs: envelope.Wait.ChildIDs, TimeoutSeconds: timeout}, nil)
	if err != nil {
		return agentsession.SpawnWaitResponse{}, childRefusal(parent.ID, "waited on", err)
	}
	out := agentsession.SpawnWaitResponse{Settled: result.Settled, TimedOut: result.TimedOut, Children: make([]agentsession.SpawnWaitChild, 0, len(result.Sessions))}
	if out.Settled == nil {
		out.Settled = []string{}
	}
	for _, session := range result.Sessions {
		out.Children = append(out.Children, agentsession.SpawnWaitChild{SessionID: session.ID, State: session.State})
	}
	return out, nil
}

// coordinatingParent is the verified parent of a coordinator verb, every
// named child checked to be its descendant, and a context acting as the
// member its turn works for (asTurnStarter, as spawnChild does).
func (s *Service) coordinatingParent(ctx context.Context, envelope agentsession.SpawnEnvelope, childIDs ...string) (store.AgentSession, context.Context, error) {
	parent, err := s.verifiedParent(ctx, envelope)
	if err != nil {
		return store.AgentSession{}, nil, err
	}
	if err := s.requireDescendants(ctx, parent, childIDs...); err != nil {
		return store.AgentSession{}, nil, err
	}
	starterCtx, err := s.asTurnStarter(ctx, parent)
	if err != nil {
		return store.AgentSession{}, nil, childRefusal(parent.ID, "acted on", err)
	}
	return parent, starterCtx, nil
}

// childViewOf is a session view as the parent's agent reads a child, without
// its outcome (the child read carries that).
func childViewOf(v View) agentsession.ChildView {
	return agentsession.ChildView{SessionID: v.ID, ParentSessionID: v.ParentSessionID, State: v.State,
		Title: v.Title, Repo: v.Repo, Branch: v.Branch, Depth: v.Depth}
}

// requireDescendants refuses, as not found, any id outside the parent's tree.
func (s *Service) requireDescendants(ctx context.Context, parent store.AgentSession, childIDs ...string) error {
	for _, childID := range childIDs {
		descendant, err := s.Store.IsAgentSessionDescendant(ctx, parent.WorkspaceID, parent.ID, childID)
		if err != nil {
			log.Printf("agent-session child access: lineage check failed (parent=%s): %v", parent.ID, err)
			return agentsession.NewSpawnError(agentsession.SpawnUnavailable, "the child session could not be read")
		}
		if !descendant {
			return agentsession.NewSpawnError(agentsession.SpawnNotFound, "no such child session")
		}
	}
	return nil
}

// childView is a descendant as the agent reads it.
func (s *Service) childView(ctx context.Context, childID string) (agentsession.ChildView, error) {
	record, err := s.Store.GetAgentSession(ctx, childID)
	if err != nil {
		return agentsession.ChildView{}, agentsession.NewSpawnError(agentsession.SpawnNotFound, "no such child session")
	}
	view, err := s.toView(ctx, record)
	if err != nil {
		return agentsession.ChildView{}, agentsession.NewSpawnError(agentsession.SpawnUnavailable, "the child session could not be read")
	}
	s.fillOutcome(ctx, record, view.Outcome)
	outcome, err := json.Marshal(view.Outcome)
	if err != nil {
		return agentsession.ChildView{}, agentsession.NewSpawnError(agentsession.SpawnUnavailable, "the child session could not be read")
	}
	return agentsession.ChildView{
		SessionID: view.ID, ParentSessionID: view.ParentSessionID, State: view.State, Title: view.Title,
		Repo: view.Repo, Branch: view.Branch, Depth: view.Depth, Outcome: outcome,
	}, nil
}

// withSpawnEnv gives a session that can still spawn its Pod-bound spawn URL.
// A session at the depth limit, or one that reviews a pull request, gets none,
// so the agent is never offered a tool that can only fail. The URL carries no
// credential.
func (s *Service) withSpawnEnv(env map[string]string, record store.AgentSession) map[string]string {
	if record.Depth >= store.MaxAgentSessionDepth || record.IsReview() {
		return env
	}
	url, err := agentsession.SpawnURL(s.gitProxyURL(), store.SandboxNamespace(record.WorkspaceID), record.ID)
	if err != nil {
		log.Printf("agent-session dispatch: spawn URL invalid (session=%s): %v", record.ID, err)
		return env
	}
	env["BEX_AGENT_SPAWN_URL"] = url
	return env
}
