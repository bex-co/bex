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
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A turn works for the member who started it (agent_session_turns.started_by),
// and it ends, alone, when that member may start none any more: against the
// real store, with the credential verbs the sandbox's gateway calls.

// reachedGitHub answers every GitHub call the credential verbs make: a token
// for a mint, and an error only GitHub gives for a pull request, so a verb that
// got this far was admitted.
type reachedGitHub struct {
	agentsession.GitHubClient
	agentsession.PullRequestGitHub
}

func (reachedGitHub) MintSessionInstallationToken(context.Context, int64, string) (github.InstallationToken, error) {
	return github.InstallationToken{Token: "synthetic", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (reachedGitHub) GetPullRequest(context.Context, int64, string, string, int) (github.PullRequestDetail, error) {
	return github.PullRequestDetail{}, errors.New("synthetic")
}

type anyConnection struct{}

func (anyConnection) GetGitConnectionByOwner(_ context.Context, ws, owner string) (store.GitConnection, error) {
	return store.GitConnection{WorkspaceID: ws, InstallationID: 1, AccountLogin: owner}, nil
}

// admitted lists the credential verbs the session's current sandbox is served.
func (e queueEnv) admitted(t *testing.T, id string) []string {
	t.Helper()
	ctx := context.Background()
	row, err := e.pg.GetAgentSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	pod := agentsession.MintRequest{SessionID: row.ID, Workspace: row.WorkspaceID, Repository: row.Repo, Branch: row.Branch, PodName: row.SandboxID + "-0", PodUID: "uid"}
	out := []string{}
	_, err = (&agentsession.Minter{GitHub: reachedGitHub{}, Connections: anyConnection{}, Sessions: e.pg, Logins: e.pg}).Mint(ctx, pod)
	switch {
	case err == nil:
		out = append(out, "git")
	case !errors.Is(err, agentsession.ErrForbidden):
		t.Fatalf("git mint: %v", err)
	}
	_, err = (&agentsession.ModelMinter{Keys: e.keys, Sessions: e.pg}).Mint(ctx, agentsession.ModelMintRequest{SessionID: pod.SessionID, Workspace: pod.Workspace, PodName: pod.PodName, PodUID: pod.PodUID})
	switch {
	case err == nil:
		out = append(out, "model")
	case !errors.Is(err, agentsession.ErrForbidden):
		t.Fatalf("model mint: %v", err)
	}
	_, err = (&agentsession.PullRequester{GitHub: reachedGitHub{}, Connections: anyConnection{}, Sessions: e.pg}).
		Merge(ctx, agentsession.PullRequestMergeRequest{MintRequest: pod, PullRequestMergeContent: agentsession.PullRequestMergeContent{Number: 7}})
	var refused *agentsession.PullRequestError
	if !errors.As(err, &refused) {
		t.Fatalf("merge: %v", err)
	}
	if refused.Code != agentsession.PullRequestForbidden {
		out = append(out, "merge")
	}
	return out
}

var allVerbs = []string{"git", "model", "merge"}

func (e queueEnv) steerAs(t *testing.T, who, id string) View {
	t.Helper()
	view, err := e.svc.Steer(caller(who), SteerRequest{SessionID: id, Prompt: "go on"})
	if err != nil {
		t.Fatalf("%s's message to %s: %v", who, id, err)
	}
	return view
}

func (e queueEnv) starters(t *testing.T, id string) []string {
	t.Helper()
	turns, err := e.pg.AgentSessionTurns(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(turns))
	for _, turn := range turns {
		out = append(out, turn.StartedBy)
	}
	return out
}

func TestEndMemberTurnsEndsTheirTurnsAndNoOneElses(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	exit := MemberExit{Service: e.svc}

	own := e.id // alice's session, alice's turn
	archived := e.create(t, "").ID
	if _, err := e.svc.Archive(caller("alice"), archived); err != nil {
		t.Fatal(err)
	}
	continued := e.create(t, "").ID // alice's session, bob's turn
	e.settle(t, continued)
	e.steerAs(t, "bob", continued)
	bobs, err := e.svc.Create(caller("bob"), e.input("")) // bob's session, alice's turn
	if err != nil {
		t.Fatal(err)
	}
	e.settle(t, bobs.ID)
	e.steerAs(t, "alice", bobs.ID)
	finished := e.create(t, "").ID
	e.settle(t, finished)
	resuming := e.create(t, "").ID // finished, and a sandbox is starting for an editor
	e.setPhase(t, resuming, PhaseResuming)
	older := e.create(t, "").ID // a turn from before turns named anyone is its creator's
	if _, err := e.pg.Pool.Exec(ctx, `UPDATE agent_session_turns SET started_by='' WHERE session_id=$1`, older); err != nil {
		t.Fatal(err)
	}

	ends := []string{own, archived, bobs.ID, older}
	for _, id := range append(slices.Clone(ends), continued) {
		if got := e.admitted(t, id); !reflect.DeepEqual(got, allVerbs) {
			t.Fatalf("a running turn's sandbox %s is served %v, want %v", id, got, allVerbs)
		}
	}
	e.roles["alice"] = "contrib"
	sandboxesEnded := e.lc.canceled
	if err := exit.EndMemberTurns(ctx, e.ws, []string{"alice", ""}); err != nil {
		t.Fatal(err)
	}

	stops := []string{}
	for _, id := range ends {
		row, err := e.pg.GetAgentSession(ctx, id)
		if err != nil || row.Phase != PhaseFailed || row.FailureReasonCode != StarterLostAccessCode || row.FailureReason != starterLostAccess.Reason {
			t.Fatalf("session %s = %s %q %q / %v, want its turn ended with the reason", id, row.Phase, row.FailureReasonCode, row.FailureReason, err)
		}
		if got := e.admitted(t, id); len(got) != 0 {
			t.Errorf("the ended turn's sandbox %s is still served %v", id, got)
		}
		stops = append(stops, fmt.Sprintf("%s/%s/%d", id, row.SandboxID, row.Turns))
	}
	slices.Sort(stops)
	slices.Sort(e.lc.interrupts)
	if !reflect.DeepEqual(e.lc.interrupts, stops) {
		t.Errorf("agents asked to stop = %v, want %v", e.lc.interrupts, stops)
	}
	if n := e.lc.canceled - sandboxesEnded; n != 0 {
		t.Errorf("%d sandboxes were ended with the work in them", n)
	}
	if got := e.admitted(t, continued); e.phase(t, continued) != PhaseRunning || !reflect.DeepEqual(got, allVerbs) {
		t.Errorf("bob's turn on alice's session = %s served %v, want it to go on", e.phase(t, continued), got)
	}
	if got := e.phase(t, finished); got != PhaseCompleted {
		t.Errorf("a finished session became %s", got)
	}
	if got := e.phase(t, resuming); got != PhaseResuming {
		t.Errorf("a session starting a sandbox for an editor became %s", got)
	}

	// Every session takes a colleague's next message, and a repeated call,
	// as a retried role change makes, leaves those turns alone.
	e.settle(t, continued)
	for _, id := range []string{own, bobs.ID, older, continued} {
		if got := e.steerAs(t, "bob", id); got.Phase != PhaseRedispatching {
			t.Errorf("bob's message to %s = %s, want a turn started", id, got.Phase)
		}
	}
	if err := exit.EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{own, bobs.ID, older, continued} {
		if got := e.admitted(t, id); !reflect.DeepEqual(got, allVerbs) {
			t.Errorf("bob's turn on %s is served %v, want %v", id, got, allVerbs)
		}
	}
}

// The turn is ended in the database first, so a sandbox API that does not
// answer neither keeps its credentials nor fails the membership change.
func TestEndMemberTurnsSurvivesASandboxOutage(t *testing.T) {
	e := newQueueEnv(t)
	e.lc.interruptErr = errors.New("sandbox api down")
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
		t.Fatalf("a sandbox outage failed the change: %v", err)
	}
	if got := e.admitted(t, e.id); e.phase(t, e.id) != PhaseFailed || len(got) != 0 {
		t.Fatalf("turn = %s served %v, want it ended", e.phase(t, e.id), got)
	}
}

// Whoever starts a turn, by whatever way, is who it works for.
func TestATurnNamesWhoStartedIt(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.fga.members["key-bob"] = e.ws
	e.svc.KeyCreators = coretest.KeyCreators{"key-bob": "bob"}

	// Create, a colleague's message, a queued one, an API key's.
	if _, err := e.svc.Steer(caller("bob"), SteerRequest{SessionID: e.id, Prompt: "queued"}); err != nil {
		t.Fatal(err)
	}
	e.settle(t, e.id)
	if err := (&MessageQueue{Store: e.pg, Sessions: e.svc}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.settle(t, e.id)
	e.steerAs(t, "alice", e.id)
	e.settle(t, e.id)
	if _, err := e.svc.Steer(apiKeyCaller("key-bob"), SteerRequest{SessionID: e.id, Prompt: "by key"}); err != nil {
		t.Fatal(err)
	}
	if got, want := e.starters(t, e.id), []string{"alice", "bob", "alice", "bob"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the turns were started by %v, want %v", got, want)
	}
	byKey, err := e.svc.Create(apiKeyCaller("key-bob"), e.input(""))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.starters(t, byKey.ID); !reflect.DeepEqual(got, []string{"bob"}) {
		t.Fatalf("a session made with bob's key was started by %v", got)
	}

	// Pull-request feedback steers as the member who wrote it.
	e.settle(t, byKey.ID)
	if _, err := e.pg.QueueAgentSessionFeedback(ctx, store.AgentSessionFeedback{
		SessionID: byKey.ID, SourceKey: "comment:1", Kind: store.FeedbackPRComment, Actor: "alice", Author: "alice-gh", Body: "rename it",
	}); err != nil {
		t.Fatal(err)
	}
	if err := (&PRFeedback{Sessions: e.svc, Store: e.pg}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.starters(t, byKey.ID); !reflect.DeepEqual(got, []string{"bob", "alice"}) {
		t.Fatalf("a turn on alice's pull-request comment was started by %v", got)
	}
}

// child makes one of the child-session calls of the agent whose turn runs on
// parentID.
func (e queueEnv) child(t *testing.T, op, parentID, childID string) error {
	t.Helper()
	call := e.pod(t, parentID)
	call.Op, call.ChildID = op, childID
	var err error
	switch op {
	case agentsession.SpawnOpMessage:
		call.Message = &agentsession.SpawnMessage{Prompt: "keep going"}
		_, err = e.svc.MessageChildSession(context.Background(), call)
	case agentsession.SpawnOpCancel:
		_, err = e.svc.CancelChildSession(context.Background(), call)
	case agentsession.SpawnOpWait:
		// No LISTEN connection: it would hold a pooled one the test's pool
		// cleanup waits on forever.
		e.svc.busOnce.Do(func() { e.svc.stateBus = &stateBus{} })
		call.Wait = &agentsession.SpawnWait{ChildIDs: []string{childID}, TimeoutSeconds: 1}
		_, err = e.svc.WaitChildSessions(context.Background(), call)
	}
	return err
}

// What a turn's agent does with child sessions, it does as whom the turn works
// for. With alice gone, bob's turn on her session starts a child that is his,
// and messages, waits on and cancels it; the child's own agent acts for him too.
func TestAnAgentActsOnChildSessionsAsWhomItsTurnWorksFor(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	e.roles["alice"] = "viewer"

	spawned, err := e.spawn(t, e.id, agentsession.SpawnContent{Task: "help"})
	if err != nil {
		t.Fatalf("bob's turn starts a child: %v", err)
	}
	grandchild, err := e.spawn(t, spawned.SessionID, agentsession.SpawnContent{Task: "help the helper"})
	if err != nil {
		t.Fatalf("the child of bob's turn starts one: %v", err)
	}
	e.settle(t, spawned.SessionID)
	if err := e.child(t, agentsession.SpawnOpMessage, e.id, spawned.SessionID); err != nil {
		t.Fatalf("bob's turn messages its child: %v", err)
	}
	for id, want := range map[string][]string{spawned.SessionID: {"bob", "bob"}, grandchild.SessionID: {"bob"}} {
		row, err := e.pg.GetAgentSession(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got := e.starters(t, id); row.CreatedBy != "bob" || !reflect.DeepEqual(got, want) {
			t.Errorf("child %s is %s's and its turns were started by %v, want bob's and %v", id, row.CreatedBy, got, want)
		}
	}
	// A message to a child that is still working waits as bob's own.
	if err := e.child(t, agentsession.SpawnOpMessage, e.id, spawned.SessionID); err != nil {
		t.Fatalf("bob's turn messages its working child: %v", err)
	}
	queued, err := e.svc.QueuedMessages(caller("bob"), spawned.SessionID)
	if err != nil || len(queued.QueuedMessages) != 1 || queued.QueuedMessages[0].Author != "bob" {
		t.Errorf("the child's queue = %+v / %v, want one message of bob's", queued, err)
	}
	for _, op := range []string{agentsession.SpawnOpWait, agentsession.SpawnOpCancel} {
		if err := e.child(t, op, e.id, spawned.SessionID); err != nil {
			t.Errorf("bob's turn, %s its child: %v", op, err)
		}
	}
}

// A turn gains nothing from whose session it runs on: once the member it works
// for may not, its agent may not, whatever the session's creator may.
func TestAnAgentGainsNoRightsFromTheSessionsCreator(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	spawned, err := e.spawn(t, e.id, agentsession.SpawnContent{Task: "help"})
	if err != nil {
		t.Fatal(err)
	}
	e.settle(t, spawned.SessionID)

	e.roles["bob"] = "viewer" // the moment before his turn is ended
	if _, err := e.spawn(t, e.id, agentsession.SpawnContent{Task: "help"}); spawnCode(err) != SpawnCreatorForbiddenCode {
		t.Errorf("a child for a member who may start none = %v, want %s", err, SpawnCreatorForbiddenCode)
	}
	for _, op := range []string{agentsession.SpawnOpMessage, agentsession.SpawnOpWait, agentsession.SpawnOpCancel} {
		if err := e.child(t, op, e.id, spawned.SessionID); spawnCode(err) != SpawnCreatorForbiddenCode {
			t.Errorf("%s for a member who may not = %v, want %s", op, err, SpawnCreatorForbiddenCode)
		}
	}
	if kids := e.children(t, e.id); len(kids) != 1 || kids[0].Turns != 1 || kids[0].Phase != PhaseCompleted {
		t.Errorf("the refused calls left %d children, want the first alone and as it was", len(kids))
	}
}

// A call belongs to the turn whose sandbox made it, also when a colleague's
// turn has begun by the time it is answered.
func TestAChildIsForTheTurnThatAskedForIt(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	bobs, err := e.pg.GetAgentSession(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	e.settle(t, e.id)
	e.steerAs(t, "alice", e.id)
	child, err := e.svc.spawnChild(ctx, bobs, SpawnRequest{Task: "help"})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.starters(t, child.ID); child.CreatedBy != "bob" || !reflect.DeepEqual(got, []string{"bob"}) {
		t.Fatalf("the child is %s's and works for %v, want bob's", child.CreatedBy, got)
	}
}

// A child ends with the turn that started it, and not with the creator of the
// session that turn ran on.
func TestAChildEndsWithTheMemberItsTurnWorksFor(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	spawned, err := e.spawn(t, e.id, agentsession.SpawnContent{Task: "help"})
	if err != nil {
		t.Fatal(err)
	}
	exit := MemberExit{Service: e.svc}
	for _, step := range []struct{ who, phase string }{{"alice", PhaseRunning}, {"bob", PhaseFailed}} {
		if err := exit.EndMemberTurns(ctx, e.ws, []string{step.who}); err != nil {
			t.Fatal(err)
		}
		if a, b := e.phase(t, e.id), e.phase(t, spawned.SessionID); a != step.phase || b != step.phase {
			t.Fatalf("with %s's turns ended, bob's turn = %s and its child = %s, want both %s", step.who, a, b, step.phase)
		}
	}
}

// failedCheck queues a failed check on the session's head and runs one
// delivery pass.
func (e queueEnv) failedCheck(t *testing.T, id, key string) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pg.QueueAgentSessionFeedback(ctx, store.AgentSessionFeedback{
		SessionID: id, SourceKey: key, Kind: store.FeedbackCIFailure, Actor: "alice", Body: "CI failed",
	}); err != nil {
		t.Fatal(err)
	}
	if err := (&PRFeedback{Sessions: e.svc, Store: e.pg}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
}

// A failed check starts a turn for whom the session's last turn worked for,
// also when its creator is gone, and none once that member may start none,
// whatever the creator may.
func TestAFailedCheckStartsATurnForWhomTheLastOneWorkedFor(t *testing.T) {
	e := newQueueEnv(t)
	e.settle(t, e.id)
	e.failedCheck(t, e.id, "suite:1")
	if got, want := e.starters(t, e.id), []string{"alice", "alice"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the turns were started by %v, want %v", got, want)
	}
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	e.settle(t, e.id)

	e.roles["alice"] = "viewer"
	e.failedCheck(t, e.id, "suite:2")
	if got, want := e.starters(t, e.id), []string{"alice", "alice", "bob", "bob"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("with alice gone, the turns were started by %v, want %v", got, want)
	}
	e.settle(t, e.id)

	e.roles["alice"], e.roles["bob"] = "", "viewer"
	e.failedCheck(t, e.id, "suite:3")
	if got := e.starters(t, e.id); len(got) != 4 {
		t.Fatalf("with bob gone, the turns were started by %v, want no fifth", got)
	}
	var dropped string
	if err := e.pg.Pool.QueryRow(context.Background(), `SELECT COALESCE(dropped_reason, '') FROM agent_session_feedback WHERE session_id=$1 AND source_key='suite:3'`, e.id).Scan(&dropped); err != nil || dropped == "" {
		t.Fatalf("the check bob may not answer was dropped for %q / %v, want a reason", dropped, err)
	}

	// A turn from before turns named anyone is its session creator's.
	older := e.create(t, "").ID
	e.settle(t, older)
	if _, err := e.pg.Pool.Exec(context.Background(), `UPDATE agent_session_turns SET started_by='' WHERE session_id=$1`, older); err != nil {
		t.Fatal(err)
	}
	e.failedCheck(t, older, "suite:4")
	if got, want := e.starters(t, older), []string{"", "alice"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the older session's turns were started by %v, want %v", got, want)
	}
}

// The ended turn's undelivered work is kept for the next message, as any
// failed turn's is.
func TestAnEndedTurnsUndeliveredWorkContinuesInTheNextMessage(t *testing.T) {
	for _, reaped := range []bool{true, false} {
		t.Run(fmt.Sprintf("sandbox closed first %t", reaped), func(t *testing.T) {
			e := newRetainEnv(t)
			e.rs.setCheckout(store.TurnCheckout{Dirty: true, UnpushedCommits: 1})
			if err := (MemberExit{Service: e.svc}).EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
				t.Fatal(err)
			}
			cause := store.TurnRetentionCauseReplaced
			if reaped {
				cause = store.TurnRetentionCauseFailed
				e.c.reapIdleSandboxes(context.Background())
			}
			e.send(t, "bob", "carry on")
			if len(e.rs.retained) != 1 {
				t.Fatalf("saves = %+v, want one", e.rs.retained)
			}
			e.assertContinuedFrom(t, store.AgentRetainedImage{ID: e.rs.retained[0].image}, cause)
		})
	}
}

// A turn ended while it was still starting does not cost the turn before it
// its undelivered work: the dispatch in progress saves that turn's disk, or
// gives its sandbox back when no save works, and starts nothing.
func TestATurnEndedWhileStartingKeepsTheWorkBeforeIt(t *testing.T) {
	for name, saveErr := range map[string]error{"saved": nil, "not saved yet": errors.New("the registry did not answer")} {
		t.Run(name, func(t *testing.T) {
			shortSaves(t)
			e := newRetainEnv(t)
			e.c.IdleTTL = time.Hour
			before := e.session(t)
			e.finished(t, gitStatus(undeliveredGit))
			e.rs.retainErr = saveErr
			run := e.svc.dispatchRunner
			var dispatches []func()
			e.svc.dispatchRunner = func(fn func()) { dispatches = append(dispatches, fn) }
			e.send(t, "alice", "carry on")
			if err := (MemberExit{Service: e.svc}).EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
				t.Fatal(err)
			}
			e.svc.dispatchRunner = run
			for _, dispatch := range dispatches {
				dispatch()
			}
			row := e.session(t)
			if row.Phase != PhaseFailed || row.Turns != 2 || row.FailureReasonCode != StarterLostAccessCode || row.FailureReason != starterLostAccess.Reason {
				t.Fatalf("session = %s turn %d %q %q, want turn 2 ended with its own reason", row.Phase, row.Turns, row.FailureReasonCode, row.FailureReason)
			}
			held := ""
			if saveErr != nil {
				held = before.SandboxID
			}
			if row.SandboxID != held {
				t.Fatalf("the session names sandbox %q, want %q", row.SandboxID, held)
			}
			e.rs.retainErr = nil
			e.send(t, "bob", "carry on")
			if got := e.phase(t, e.id); got != PhaseRunning {
				t.Fatalf("bob's turn = %s, want running", got)
			}
			if last := e.rs.retained[len(e.rs.retained)-1]; e.lc.image.ID != last.image || last.sandbox != before.SandboxID {
				t.Fatalf("bob's turn booted %+v, want the disk of %s", e.lc.image, before.SandboxID)
			}
		})
	}
}

// A turn whose sandbox is still being made ends too: the sandbox its dispatch
// then makes is ended, and no agent runs for the member.
func TestEndMemberTurnsEndsASessionStillBeingCreated(t *testing.T) {
	e := newQueueEnv(t)
	run := e.svc.dispatchRunner
	var dispatches []func()
	e.svc.dispatchRunner = func(fn func()) { dispatches = append(dispatches, fn) }
	id := e.create(t, "").ID
	if got := e.phase(t, id); got != PhaseCreating || len(dispatches) != 1 {
		t.Fatalf("before = %s with %d dispatches, want creating with one", got, len(dispatches))
	}
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	e.svc.dispatchRunner = run
	made, ended := e.lc.created, e.lc.canceled
	dispatches[0]()
	row, err := e.pg.GetAgentSession(context.Background(), id)
	if err != nil || row.Phase != PhaseFailed || row.FailureReasonCode != StarterLostAccessCode || row.SandboxID != "" {
		t.Fatalf("session = %s %q on %q / %v, want its turn ended and no sandbox", row.Phase, row.FailureReasonCode, row.SandboxID, err)
	}
	if made, ended := e.lc.created-made, e.lc.canceled-ended; made > ended {
		t.Fatalf("the ended turn's dispatch made %d sandboxes and ended %d", made, ended)
	}
	if e.steerAs(t, "bob", id); e.phase(t, id) != PhaseRunning {
		t.Fatalf("after bob's message = %s, want running", e.phase(t, id))
	}
}

// An automation's run works for the automation's creator.
func TestEndMemberTurnsEndsTheirAutomationsRun(t *testing.T) {
	e := newSchedEnv(t, "auto-member-end")
	ctx := context.Background()
	id := e.dueRun("nightly", "alice")
	bobs := e.dueRun("hourly", "bob")
	e.fga.remove("alice")
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{id: PhaseFailed, bobs: PhaseCreating} {
		if row, err := e.pg.GetAgentSession(ctx, id); err != nil || row.Phase != want {
			t.Errorf("run %s = %s / %v, want %s", id, row.Phase, err, want)
		}
	}
	// With the run over its schedule fires again, and is refused.
	e.clock.Advance(10 * time.Minute)
	e.tick()
	var sessions int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM agent_sessions WHERE workspace_id=$1 AND created_by='alice'`, e.ws).Scan(&sessions); err != nil || sessions != 1 {
		t.Errorf("alice's automation has started %d sessions / %v, want no other", sessions, err)
	}
}

// dueRun is the session a due automation of creator starts.
func (e *schedEnv) dueRun(name, creator string) string {
	e.t.Helper()
	a := e.automation(name, creator, e.clock.Now().Add(-time.Minute))
	e.tick()
	var id string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM agent_sessions WHERE automation_id=$1`, a.ID).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// What an API key starts works for the member who made it. A turn from before
// turns named anyone is known by the key's own id, which the exit passes.
func TestEndMemberTurnsEndsWhatTheirAPIKeysStarted(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.fga.members["key-bob"] = e.ws
	e.svc.KeyCreators = coretest.KeyCreators{"key-bob": "bob"}
	byKey, err := e.svc.Create(apiKeyCaller("key-bob"), e.input(""))
	if err != nil {
		t.Fatal(err)
	}
	older := e.create(t, "").ID
	if _, err := e.pg.Pool.Exec(ctx, `UPDATE agent_sessions SET created_by='key-bob' WHERE id=$1`, older); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pg.Pool.Exec(ctx, `UPDATE agent_session_turns SET started_by='' WHERE session_id=$1`, older); err != nil {
		t.Fatal(err)
	}
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"bob", "key-bob"}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{byKey.ID: PhaseFailed, older: PhaseFailed, e.id: PhaseRunning} {
		if got := e.phase(t, id); got != want {
			t.Errorf("session %s = %s, want %s", id, got, want)
		}
	}
}

// A message that waited behind the ended turn starts nothing for its author,
// though this replica still caches their grant, and the next one in the queue,
// a colleague's, runs.
func TestAQueuedMessageOfAMemberWhoseTurnsEndedStartsNothing(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.send(t, "alice", "and then this")
	e.send(t, "bob", "bob's own")
	e.svc.Authz = demotedChecker{cached: e.svc.Authz, revoked: map[string]bool{"user:alice " + core.RelCanCreate: true}}
	if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.dispatcher().RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := e.starters(t, e.id), []string{"alice", "bob"}; !reflect.DeepEqual(got, want) || e.phase(t, e.id) != PhaseRunning {
		t.Fatalf("turns by %v in %s, want %v and bob's running", got, e.phase(t, e.id), want)
	}
	if left := e.pending(t); len(left) != 0 {
		t.Fatalf("still queued: %q", left)
	}
}

// openLogin records an SSH login of subject into the session, as the gateway
// does.
func (e *retainEnv) openLogin(t *testing.T, subject string) {
	t.Helper()
	if err := e.pg.StartSSHSession(context.Background(), store.SSHSessionAudit{
		ID: ids.New(ids.SSHSession), Subject: subject, WorkspaceID: e.ws, ServiceID: e.id, InstanceID: e.session(t).SandboxID, StartedAt: e.clock.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}

// What a member has open in a session's sandbox ends with their turns: a shell
// of theirs neither admits a push nor holds the sandbox, and a colleague's
// still does both.
func TestEndMemberTurnsEndsTheirOpenShells(t *testing.T) {
	e := newRetainEnv(t)
	exit := MemberExit{Service: e.svc}
	e.openLogin(t, "alice")
	e.openLogin(t, "bob")
	if err := exit.EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if got := e.admitted(t, e.id); !reflect.DeepEqual(got, []string{"git"}) {
		t.Fatalf("with bob at the terminal the sandbox is served %v, want his pushes", got)
	}
	e.c.reapIdleSandboxes(context.Background())
	if e.session(t).SandboxID == "" {
		t.Fatal("the sandbox closed under bob's shell")
	}

	e.steerAs(t, "alice", e.id)
	if _, err := e.pg.Pool.Exec(context.Background(), `DELETE FROM ssh_sessions WHERE service_id=$1`, e.id); err != nil {
		t.Fatal(err)
	}
	e.openLogin(t, "alice")
	if err := exit.EndMemberTurns(context.Background(), e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if got := e.admitted(t, e.id); len(got) != 0 {
		t.Fatalf("with only alice's shell open the sandbox is served %v, want nothing", got)
	}
	e.c.reapIdleSandboxes(context.Background())
	if got := e.session(t).SandboxID; got != "" {
		t.Fatalf("alice's shell still holds sandbox %s", got)
	}
}

// A sandbox opened for a member's editor is nobody's once their turns end: one
// still starting settles, none of them is served a credential, and the work in
// it is kept for the colleague who opens it or sends a message.
func TestEndMemberTurnsEndsTheirEditorSandboxes(t *testing.T) {
	ctx := context.Background()
	resume := func(t *testing.T, e *retainEnv, who string) {
		t.Helper()
		if _, err := e.svc.Resume(caller(who), e.id); err != nil {
			t.Fatal(err)
		}
	}
	end := func(t *testing.T, e *retainEnv, who string) {
		t.Helper()
		if err := (MemberExit{Service: e.svc}).EndMemberTurns(ctx, e.ws, []string{who}); err != nil {
			t.Fatal(err)
		}
	}
	served := func(t *testing.T, e *retainEnv, when string, want ...string) {
		t.Helper()
		if got := e.admitted(t, e.id); !slices.Equal(got, want) {
			t.Fatalf("%s the sandbox is served %v, want %v", when, got, want)
		}
	}

	t.Run("no sandbox yet", func(t *testing.T) {
		e := editorEnv(t, gitStatus(undeliveredGit))
		kept := e.live(t)
		run := e.svc.dispatchRunner
		pending := e.starts()
		resume(t, e, "alice")
		end(t, e, "bob")
		if got := e.phase(t, e.id); got != PhaseResuming {
			t.Fatalf("the end of bob's turns left alice's start %s", got)
		}
		end(t, e, "alice")
		if got := e.phase(t, e.id); got != PhaseCompleted {
			t.Fatalf("session = %s, want completed again", got)
		}
		(*pending)[0]()
		if row := e.session(t); row.Phase != PhaseCompleted || row.SandboxID != "" {
			t.Fatalf("after the start ran on = %+v, want no sandbox", row)
		}
		e.svc.dispatchRunner = run
		e.send(t, "bob", "carry on")
		e.assertContinuedFrom(t, kept, store.TurnRetentionCauseIdleClosed)
	})

	t.Run("still checking out", func(t *testing.T) {
		e := editorEnv(t, gitStatus(undeliveredGit))
		e.rs.setCheckout(store.TurnCheckout{Dirty: true, UnpushedCommits: 1})
		resume(t, e, "alice")
		served(t, e, "while it starts", allVerbs...)
		end(t, e, "alice")
		if row := e.session(t); row.Phase != PhaseCompleted || !row.EditorSandbox() {
			t.Fatalf("session = %+v, want completed with the sandbox", row)
		}
		served(t, e, "after the end")
		e.idleOut(t)
		if row := e.session(t); row.SandboxID != "" {
			t.Fatalf("the sandbox is still up: %+v", row)
		}
		kept := e.live(t)
		e.send(t, "bob", "carry on")
		if e.lc.image.ID != kept.ID {
			t.Fatalf("bob's turn booted %+v, want the kept disk %s", e.lc.image, kept.ID)
		}
	})

	t.Run("open", func(t *testing.T) {
		e := editorEnv(t, gitStatus(statusGit{}))
		e.noImage(t)
		e.resumeReady(t)
		served(t, e, "with alice's editor", "git")
		end(t, e, "bob")
		served(t, e, "after the end of bob's turns", "git")
		end(t, e, "alice")
		served(t, e, "after the end of alice's")
		resume(t, e, "bob")
		served(t, e, "once bob opened it", "git")
		end(t, e, "alice")
		served(t, e, "after alice's end again", "git")
	})
}
