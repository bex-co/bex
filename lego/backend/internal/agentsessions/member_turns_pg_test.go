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
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/github"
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

// What a turn's agent starts works for whom the turn works for, though it acts
// as the session's creator: bob's turn on alice's session, and the child it
// started and messaged, go on when alice may start no more, and end with bob.
func TestAnAgentsChildWorksForWhomItsTurnWorksFor(t *testing.T) {
	e := newQueueEnv(t)
	ctx := context.Background()
	e.settle(t, e.id)
	e.steerAs(t, "bob", e.id)
	child, err := e.svc.SpawnChild(ctx, e.id, SpawnRequest{Task: "help"})
	if err != nil {
		t.Fatal(err)
	}
	e.settle(t, child.ID)
	parent, err := e.pg.GetAgentSession(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.MessageChildSession(ctx, agentsession.SpawnEnvelope{
		Kind: agentsession.SpawnKind, Workspace: e.ws, SessionID: parent.ID, PodName: parent.SandboxID + "-0", PodUID: "uid",
		Op: agentsession.SpawnOpMessage, ChildID: child.ID, Message: &agentsession.SpawnMessage{Prompt: "keep going"},
	}); err != nil {
		t.Fatal(err)
	}
	if got := e.starters(t, child.ID); child.CreatedBy != "alice" || !reflect.DeepEqual(got, []string{"bob", "bob"}) {
		t.Fatalf("the child is %s's and its turns were started by %v, want alice's and bob twice", child.CreatedBy, got)
	}
	exit := MemberExit{Service: e.svc}
	if err := exit.EndMemberTurns(ctx, e.ws, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	if a, b := e.phase(t, e.id), e.phase(t, child.ID); a != PhaseRunning || b != PhaseRunning {
		t.Fatalf("with alice's turns ended, bob's turn = %s and its child = %s, want both running", a, b)
	}
	if err := exit.EndMemberTurns(ctx, e.ws, []string{"bob"}); err != nil {
		t.Fatal(err)
	}
	if a, b := e.phase(t, e.id), e.phase(t, child.ID); a != PhaseFailed || b != PhaseFailed {
		t.Fatalf("with bob's turns ended, his turn = %s and its child = %s, want both failed", a, b)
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
