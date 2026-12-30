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

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// A colleague's turn begun while the end of a member's turns waits for the
// session is not the member's to end: the turn is read under the session's
// lock, not as the list saw it.
func TestPGEndMemberAgentTurnsSparesATurnBegunMeanwhile(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "end-member-turns")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "one", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `UPDATE agent_sessions SET turns=2, phase='redispatching' WHERE id=$1`, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO agent_session_turns (session_id, turn, prompt, delivery_mode, started_by) VALUES ($1, 2, 'two', 'redispatch', 'bob')`, row.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan memberTurnsEnd, 1)
	end := func(starter string) memberTurnsEnd {
		ended, err := s.EndMemberAgentTurns(ctx, tenant.ID, []string{starter}, AgentSessionFailure{Reason: "stopped", Code: "STOPPED"})
		return memberTurnsEnd{ended, err}
	}
	go func() { done <- end("alice") }()
	waitBehind(ctx, t, s, tx, done)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got.err != nil || len(got.ended) != 0 {
		t.Fatalf("ended %+v / %v, want bob's turn spared", got.ended, got.err)
	}
	if got := end("bob"); got.err != nil || len(got.ended) != 1 || got.ended[0].Session.Phase != "failed" || got.ended[0].Session.FailureReasonCode != "STOPPED" || got.ended[0].Fact.Turn != 2 {
		t.Fatalf("ended %+v / %v, want bob's turn 2", got.ended, got.err)
	}
}

// memberTurnsEnd is what EndMemberAgentTurns answered.
type memberTurnsEnd struct {
	ended []EndedAgentTurn
	err   error
}

// waitBehind returns once the end that answers on done waits for a lock that tx
// holds.
func waitBehind(ctx context.Context, t *testing.T, s *PGStore, tx pgx.Tx, done <-chan memberTurnsEnd) {
	t.Helper()
	for waiting := false; !waiting; {
		select {
		case got := <-done:
			t.Fatalf("the end did not wait for the lock: %+v", got)
		case <-time.After(10 * time.Millisecond):
		}
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID()).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
}

// A child that a turn starts while the turn is being ended ends with it, though
// the list the end began from did not hold it.
func TestPGEndMemberAgentTurnsEndsAChildStartedMeanwhile(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "end-member-child")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	parent, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "one", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := lockParentLineage(ctx, tx, tenant.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan memberTurnsEnd, 1)
	go func() {
		ended, err := s.EndMemberAgentTurns(ctx, tenant.ID, []string{"alice"}, AgentSessionFailure{Reason: "stopped", Code: "STOPPED"})
		done <- memberTurnsEnd{ended, err}
	}()
	waitBehind(ctx, t, s, tx, done)
	child := "ags-child-" + tenant.ID
	if _, err := tx.Exec(ctx, `INSERT INTO agent_sessions (id, workspace_id, repo, branch, phase, turns, parent_session_id, root_session_id, depth, created_by)
		VALUES ($1, $2, '', '', 'creating', 1, $3, $3, 1, 'alice')`, child, tenant.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got.err != nil || len(got.ended) != 2 {
		t.Fatalf("ended %d turns / %v, want the parent's and the child's", len(got.ended), got.err)
	}
	for _, id := range []string{parent.ID, child} {
		if row, err := s.GetAgentSession(ctx, id); err != nil || row.Phase != "failed" {
			t.Errorf("session %s = %s / %v, want its turn ended", id, row.Phase, err)
		}
	}
}

// A deleted account's turns name its marker, as its sessions do.
func TestPGCleanupAccountSubjectRenamesWhoStartedATurn(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "turn-starter-cleanup")
	ctx := context.Background()
	subject := "starter-" + tenant.ID
	row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "one", CreatedBy: subject})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CleanupAccountSubject(ctx, subject, "deleted-"+tenant.ID); err != nil {
		t.Fatal(err)
	}
	turns, err := s.AgentSessionTurns(ctx, row.ID)
	if err != nil || len(turns) != 1 || turns[0].StartedBy != "deleted-"+tenant.ID {
		t.Fatalf("turns = %+v / %v, want the marker", turns, err)
	}
}
