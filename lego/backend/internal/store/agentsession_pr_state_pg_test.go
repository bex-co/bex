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
	"slices"
	"testing"
	"time"
)

// prCheck is session id with pull request number, last read as state.
func prCheck(id string, number int, state string) AgentSessionPRCheck {
	return AgentSessionPRCheck{SessionID: id, PRNumber: number, PRState: state}
}

// w9/m386: a new pull request is due at once; the claim takes due ones and
// pushes each to its retry; a record sets the state and the next read (nil
// leaves the due index), moving pr_state_at only on a change; a new pull
// request on the same session starts unread again; a pull_request delivery is
// confined to its workspaces; the list filters by state.
func TestPGAgentSessionPRStates(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "pr-states")
	ctx := context.Background()
	other, err := s.CreateTenant(ctx, "pr-states-other-"+time.Now().Format("150405.000000000"), PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id=$1`, other.ID) })
	newSession := func(ws string, pr int) string {
		t.Helper()
		row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: ws, Repo: "bex-co/app", InitialPrompt: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if pr > 0 {
			if err := s.RecordAgentSessionPullRequest(ctx, row.ID, "https://github.com/bex-co/app/pull/x", pr, "abc"); err != nil {
				t.Fatal(err)
			}
		}
		return row.ID
	}
	nextCheck := func(id string) *time.Time {
		t.Helper()
		var at *time.Time
		if err := pool.QueryRow(ctx, `SELECT pr_next_check_at FROM agent_sessions WHERE id=$1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	fresh := newSession(tenant.ID, 101)
	noPR := newSession(tenant.ID, 0)
	elsewhere := newSession(other.ID, 101)
	if nextCheck(fresh) == nil || nextCheck(noPR) != nil {
		t.Fatalf("a new pull request is not due at once, or a session without one is: %v %v", nextCheck(fresh), nextCheck(noPR))
	}
	// A takeover session is born with its pull request, and is due at once too.
	takeover, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, Repo: "bex-co/app", InitialPrompt: "x", PRNumber: 106, PRURL: "https://github.com/bex-co/app/pull/106", TakeoverPR: 106, TakeoverHeadRef: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if nextCheck(takeover.ID) == nil {
		t.Fatal("a takeover session's pull request is not due")
	}

	now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
	if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET pr_next_check_at=$2 WHERE id=$1`, elsewhere, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimAgentSessionPRChecks(ctx, now, time.Hour, 201)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range claimed {
		ids = append(ids, c.SessionID)
		if c.SessionID == fresh && (c.Repo != "bex-co/app" || c.PRNumber != 101 || c.PRState != "" || c.PRStateAt != nil || c.WorkspaceID != tenant.ID) {
			t.Fatalf("claimed row = %+v", c)
		}
	}
	if !slices.Contains(ids, fresh) || !slices.Contains(ids, takeover.ID) || slices.Contains(ids, noPR) || slices.Contains(ids, elsewhere) {
		t.Fatalf("claimed %v", ids)
	}
	if at := nextCheck(fresh); at == nil || !at.Equal(now.Add(time.Hour)) {
		t.Fatalf("the claim did not push the read to its retry: %v", at)
	}
	if again, _ := s.ClaimAgentSessionPRChecks(ctx, now, time.Hour, 201); slices.ContainsFunc(again, func(c AgentSessionPRCheck) bool { return c.SessionID == fresh }) {
		t.Fatal("a claimed pull request was claimed again before its retry")
	}

	// A record sets the state and the next read; pr_state_at moves on a change only.
	at := now.Add(time.Minute)
	next := at.Add(5 * time.Minute)
	if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(fresh, 101, ""), PRStateRead{PRStateOpen, at}, at, &next); err != nil || !changed {
		t.Fatalf("'' -> open = %v %v", changed, err)
	}
	if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(fresh, 101, PRStateOpen), PRStateRead{PRStateOpen, at}, at.Add(time.Hour), &next); err != nil || changed {
		t.Fatalf("open -> open = %v %v", changed, err)
	}
	read, err := s.GetAgentSession(ctx, fresh)
	if err != nil || read.PRState != PRStateOpen || read.PRStateAt == nil || !read.PRStateAt.Equal(at) {
		t.Fatalf("after record = %q %v / %v", read.PRState, read.PRStateAt, err)
	}
	if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(fresh, 101, PRStateOpen), PRStateRead{State: PRStateMerged}, at, nil); err != nil || !changed || nextCheck(fresh) != nil {
		t.Fatalf("merged = %v %v, next %v", changed, err, nextCheck(fresh))
	}
	if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(noPR, 0, ""), PRStateRead{PRStateOpen, at}, at, &next); err != nil || changed {
		t.Fatalf("a session without a pull request took a state: %v %v", changed, err)
	}
	if _, err := s.RecordAgentSessionPRState(ctx, prCheck(takeover.ID, 106, ""), PRStateRead{"draft", at}, at, nil); err == nil {
		t.Fatal("the column accepted a state Devin does not have")
	}

	// A new pull request on the same session starts unread and due.
	if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='running' WHERE id=$1`, fresh); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentSessionPullRequest(ctx, fresh, "https://github.com/bex-co/app/pull/107", 107, ""); err != nil {
		t.Fatal(err)
	}
	if read, _ := s.GetAgentSession(ctx, fresh); read.PRState != "" || read.PRStateAt != nil || nextCheck(fresh) == nil {
		t.Fatalf("a new pull request kept the old state: %q %v next %v", read.PRState, read.PRStateAt, nextCheck(fresh))
	}

	// A pull_request delivery touches only its workspaces' sessions.
	n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", 106, PRStateRead{PRStateClosed, at}, at, &next)
	if err != nil || n != 1 {
		t.Fatalf("delivery changed %d / %v", n, err)
	}
	if read, _ := s.GetAgentSession(ctx, elsewhere); read.PRState != "" {
		t.Fatalf("another workspace's session took the state: %q", read.PRState)
	}

	// The list filters by state; sessions without a pull request never match.
	rows, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{PRStates: []string{PRStateClosed}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != takeover.ID {
		t.Fatalf("closed list = %v", rows)
	}
}

// w10/047: the merge marks land on every session of the workspace that
// recorded the pull request, never on another workspace's, a repeat writes
// nothing, a disarm clears them, and they drop once the pull request is
// merged or closed (by a read or a delivery) or the session records another
// pull request; a merged or closed one never takes them again.
func TestPGAgentSessionPRMergeMarks(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "pr-merge-marks")
	ctx := context.Background()
	other, err := s.CreateTenant(ctx, "pr-merge-marks-other-"+time.Now().Format("150405.000000000"), PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id=$1`, other.ID) })
	newSession := func(ws string, pr int) string {
		t.Helper()
		row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: ws, Repo: "bex-co/app", InitialPrompt: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RecordAgentSessionPullRequest(ctx, row.ID, "https://github.com/bex-co/app/pull/x", pr, "abc"); err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	read := func(id string) AgentSession {
		t.Helper()
		row, err := s.GetAgentSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	own, takeover, elsewhere := newSession(tenant.ID, 201), newSession(tenant.ID, 201), newSession(other.ID, 201)
	if row := read(own); row.PRAutoMerge != nil || row.PRMergeQueued {
		t.Fatalf("a new pull request is armed: %+v %v", row.PRAutoMerge, row.PRMergeQueued)
	}

	enabledAt := time.Date(2026, 11, 22, 9, 30, 0, 0, time.UTC)
	armed := &PRAutoMerge{Method: "squash", EnabledBy: "octocat", EnabledAt: &enabledAt}
	if n, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "Bex-Co/App", 201, armed, false); err != nil || n != 2 {
		t.Fatalf("arm changed %d / %v, want both sessions of the workspace", n, err)
	}
	row := read(own)
	if row.PRAutoMerge == nil || row.PRAutoMerge.Method != "squash" || row.PRAutoMerge.EnabledBy != "octocat" ||
		row.PRAutoMerge.EnabledAt == nil || !row.PRAutoMerge.EnabledAt.Equal(enabledAt) || row.PRMergeQueued {
		t.Fatalf("armed = %+v queued %v", row.PRAutoMerge, row.PRMergeQueued)
	}
	if read(elsewhere).PRAutoMerge != nil {
		t.Fatal("another workspace's session took the marks")
	}
	if n, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "bex-co/app", 201, armed, false); err != nil || n != 0 {
		t.Fatalf("a repeat changed %d / %v", n, err)
	}
	if n, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "bex-co/app", 201, armed, true); err != nil || n != 2 || !read(takeover).PRMergeQueued {
		t.Fatalf("queued changed %d / %v", n, err)
	}
	if n, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "bex-co/app", 201, nil, false); err != nil || n != 2 {
		t.Fatalf("disarm changed %d / %v", n, err)
	}
	if row := read(own); row.PRAutoMerge != nil || row.PRMergeQueued {
		t.Fatalf("disarmed = %+v queued %v", row.PRAutoMerge, row.PRMergeQueued)
	}

	// A read of merged drops the marks, and a merged pull request never takes them again.
	if _, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "bex-co/app", 201, armed, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordAgentSessionPRState(ctx, prCheck(own, 201, ""), PRStateRead{PRStateOpen, enabledAt}, enabledAt, nil); err != nil {
		t.Fatal(err)
	}
	if row := read(own); row.PRAutoMerge == nil || !row.PRMergeQueued {
		t.Fatalf("an open read dropped the marks: %+v %v", row.PRAutoMerge, row.PRMergeQueued)
	}
	if _, err := s.RecordAgentSessionPRState(ctx, prCheck(own, 201, PRStateOpen), PRStateRead{PRStateMerged, enabledAt}, enabledAt, nil); err != nil {
		t.Fatal(err)
	}
	if row := read(own); row.PRAutoMerge != nil || row.PRMergeQueued {
		t.Fatalf("merged kept the marks: %+v %v", row.PRAutoMerge, row.PRMergeQueued)
	}
	if n, err := s.RecordPullRequestMergeMarks(ctx, []string{tenant.ID}, "bex-co/app", 201, armed, true); err != nil || n != 0 {
		t.Fatalf("marks changed %d / %v, want none: one session is merged and the other already carries them", n, err)
	}
	if read(own).PRAutoMerge != nil {
		t.Fatal("a merged pull request was armed again")
	}

	// A delivery that closes it drops them too; the merged one stays merged.
	if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", 201, PRStateRead{PRStateClosed, enabledAt}, enabledAt, nil); err != nil || n != 1 || read(own).PRState != PRStateMerged {
		t.Fatalf("closed delivery changed %d / %v, the merged one reads %q", n, err, read(own).PRState)
	}
	if row := read(takeover); row.PRAutoMerge != nil || row.PRMergeQueued {
		t.Fatalf("closed kept the marks: %+v %v", row.PRAutoMerge, row.PRMergeQueued)
	}

	// Another pull request on the same session starts without them.
	if _, err := s.RecordPullRequestMergeMarks(ctx, []string{other.ID}, "bex-co/app", 201, armed, true); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='running' WHERE id=$1`, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAgentSessionPullRequest(ctx, elsewhere, "https://github.com/bex-co/app/pull/202", 202, ""); err != nil {
		t.Fatal(err)
	}
	if row := read(elsewhere); row.PRAutoMerge != nil || row.PRMergeQueued {
		t.Fatalf("a new pull request kept the old one's marks: %+v %v", row.PRAutoMerge, row.PRMergeQueued)
	}
}

// w36/066: of two states GitHub gave for a pull request, the one GitHub dates
// later stands, whichever reaches bex last and by whichever path (a delivery
// or a tool's answer, or the reconciler's read), and merged stands for good.
func TestPGAgentSessionPRStateFollowsGitHubsOrder(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "pr-state-order")
	ctx := context.Background()
	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	arrives := time.Date(2026, 12, 29, 4, 0, 0, 0, time.UTC) // bex's clock: later than every updated_at
	next := arrives.Add(5 * time.Minute)
	number := 300
	type row struct {
		state     string
		updatedAt *time.Time
		stateAt   *time.Time
		check     *time.Time
	}
	read := func(id string) (r row) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT pr_state, pr_updated_at, pr_state_at, pr_next_check_at FROM agent_sessions WHERE id=$1`, id).
			Scan(&r.state, &r.updatedAt, &r.stateAt, &r.check); err != nil {
			t.Fatal(err)
		}
		return r
	}
	at := func(state string, sec int) PRStateRead {
		return PRStateRead{state, t0.Add(time.Duration(sec) * time.Second)}
	}

	// stored is what the session last recorded; now is what arrives. merged
	// carries no time where bex's own merge records it.
	for _, tc := range []struct {
		name        string
		stored, now PRStateRead
		want        string
	}{
		{"reopened after closed", at("closed", 0), at("open", 9), "open"},
		{"closed after open", at("open", 0), at("closed", 9), "closed"},
		{"a late closed, reopened since", at("open", 9), at("closed", 0), "open"},
		{"a late open, closed since", at("closed", 9), at("open", 0), "closed"},
		{"merged", at("open", 0), at("merged", 9), "merged"},
		{"merged, undated", at("open", 9), PRStateRead{State: "merged"}, "merged"},
		{"closed dated after merged", at("merged", 0), at("closed", 9), "merged"},
		{"open dated after merged", at("merged", 0), at("open", 9), "merged"},
		{"open, undated", at("closed", 0), PRStateRead{State: "open"}, "closed"},
	} {
		for path, record := range map[string]func(id string) error{
			"delivery": func(id string) error {
				_, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "Bex-Co/App", number, tc.now, arrives, &next)
				return err
			},
			"read": func(id string) error {
				_, err := s.RecordAgentSessionPRState(ctx, prCheck(id, number, tc.stored.State), tc.now, arrives, &next)
				return err
			},
		} {
			t.Run(tc.name+"/"+path, func(t *testing.T) {
				number++
				created, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, Repo: "bex-co/app", InitialPrompt: "x", PRNumber: number, PRURL: "https://github.com/bex-co/app/pull/x"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, tc.stored, t0, nil); err != nil {
					t.Fatal(err)
				}
				if err := record(created.ID); err != nil {
					t.Fatal(err)
				}
				got, changed := read(created.ID), tc.want != tc.stored.State
				if got.state != tc.want {
					t.Fatalf("state = %q, want %q", got.state, tc.want)
				}
				wantAt := t0
				if changed {
					wantAt = arrives
				}
				if got.stateAt == nil || !got.stateAt.Equal(wantAt) {
					t.Fatalf("pr_state_at = %v, want %v", got.stateAt, wantAt)
				}
				if changed != (got.check != nil) || changed && !got.check.Equal(next) {
					t.Fatalf("next check = %v; want %v only with the change", got.check, next)
				}
			})
		}
	}

	session := func(t *testing.T, stored PRStateRead) string {
		t.Helper()
		number++
		created, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, Repo: "bex-co/app", InitialPrompt: "x", PRNumber: number, PRURL: "https://github.com/bex-co/app/pull/x"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, stored, t0, nil); err != nil {
			t.Fatal(err)
		}
		return created.ID
	}

	// Open seen again moves the date, so a close from between the two, late, is
	// still old. Its next check and the time it became open stay.
	t.Run("the same state again", func(t *testing.T) {
		id := session(t, at("open", 0))
		if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, at("open", 9), arrives, &next); err != nil || n != 1 {
			t.Fatalf("recorded %d, %v", n, err)
		}
		if got := read(id); got.updatedAt == nil || !got.updatedAt.Equal(t0.Add(9*time.Second)) || !got.stateAt.Equal(t0) || got.check != nil {
			t.Fatalf("open again = %+v", got)
		}
		if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, at("closed", 5), arrives, &next); err != nil || n != 0 || read(id).state != "open" {
			t.Fatalf("the late close took %d (%v): %q", n, err, read(id).state)
		}
		// The reconciler's own late read of the same state still sets its next check.
		if _, err := s.RecordAgentSessionPRState(ctx, prCheck(id, number, "open"), at("open", 3), arrives, &next); err != nil {
			t.Fatal(err)
		}
		if got := read(id); got.check == nil || !got.check.Equal(next) || !got.updatedAt.Equal(t0.Add(9*time.Second)) {
			t.Fatalf("after a late read of the same state = %+v", got)
		}
	})

	// Closed and reopened within one second: a delivery cannot say which came
	// last, so GitHub is asked at once, and what that read answers stands.
	t.Run("the same second", func(t *testing.T) {
		id := session(t, at("closed", 0))
		if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, at("open", 0), arrives, &next); err != nil || n != 0 {
			t.Fatalf("recorded %d, %v", n, err)
		}
		if got := read(id); got.state != "closed" || got.check == nil || !got.check.Equal(arrives) {
			t.Fatalf("after the delivery = %+v, want closed and a read at once", got)
		}
		// A read that began before the state was recorded does not count.
		if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(id, number, "open"), at("open", 0), arrives, &next); err != nil || changed {
			t.Fatalf("a read from before = %v, %v", changed, err)
		}
		if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(id, number, "closed"), at("open", 0), arrives, &next); err != nil || !changed {
			t.Fatalf("the read = %v, %v", changed, err)
		}
	})

	// A read of the pull request the session had before says nothing about the
	// one it records now, which starts undated.
	t.Run("another pull request since", func(t *testing.T) {
		id := session(t, at("open", 9))
		before := number
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='running' WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		number++
		if err := s.RecordAgentSessionPullRequest(ctx, id, "https://github.com/bex-co/app/pull/y", number, ""); err != nil {
			t.Fatal(err)
		}
		if changed, err := s.RecordAgentSessionPRState(ctx, prCheck(id, before, "open"), at("closed", 20), arrives, &next); err != nil || changed {
			t.Fatalf("the old pull request's read = %v, %v", changed, err)
		}
		if got := read(id); got.state != "" || got.updatedAt != nil {
			t.Fatalf("the new pull request = %+v, want unread", got)
		}
		if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, at("open", 1), arrives, &next); err != nil || n != 1 || read(id).state != "open" {
			t.Fatalf("its first read took %d (%v): %q", n, err, read(id).state)
		}
	})

	// A row from before pr_updated_at takes the next answer, whatever its date.
	t.Run("recorded before it was dated", func(t *testing.T) {
		id := session(t, at("closed", 9))
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET pr_updated_at=NULL WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		if n, err := s.RecordPullRequestState(ctx, []string{tenant.ID}, "bex-co/app", number, at("open", 1), arrives, &next); err != nil || n != 1 || read(id).state != "open" {
			t.Fatalf("took %d (%v): %q", n, err, read(id).state)
		}
	})
}
