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
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

func lineageSession(t *testing.T, s *PGStore, workspaceID, parentID string, ceiling *int64) AgentSession {
	t.Helper()
	row, err := s.CreateAgentSession(context.Background(), AgentSession{
		WorkspaceID: workspaceID, AgentConfig: []byte(`{"agent":"claude","task":"x"}`), InitialPrompt: "x",
		ParentSessionID: parentID, MaxSpendMicroUSD: ceiling,
	})
	if err != nil {
		t.Fatalf("create under %q: %v", parentID, err)
	}
	return row
}

// childrenOf lists parentID's direct children, oldest first, optionally only
// those in the given phases.
func childrenOf(t *testing.T, s *PGStore, workspaceID, parentID string, phases ...string) []AgentSession {
	t.Helper()
	kids, err := s.ListAgentSessions(context.Background(), workspaceID, AgentSessionListQuery{ParentSessionID: parentID, Phases: phases, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	return kids
}

func setPhase(t *testing.T, s *PGStore, id, phase string) {
	t.Helper()
	if _, err := s.Pool.Exec(context.Background(), `UPDATE agent_sessions SET phase = $2 WHERE id = $1`, id, phase); err != nil {
		t.Fatal(err)
	}
}

// ADR102 D1/D2: a child records its parent, root and depth; the lineage is
// derived from the locked parent row, never taken from the caller.
func TestPGAgentSessionLineageAndDepthLimit(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-depth")
	ctx := context.Background()
	root := lineageSession(t, s, tenant.ID, "", nil)
	if root.ParentSessionID != "" || root.RootSessionID != "" || root.Depth != 0 {
		t.Fatalf("a top-level session has lineage %+v", root)
	}
	child := lineageSession(t, s, tenant.ID, root.ID, nil)
	grand := lineageSession(t, s, tenant.ID, child.ID, nil)
	great := lineageSession(t, s, tenant.ID, grand.ID, nil)
	if child.ParentSessionID != root.ID || child.RootSessionID != root.ID || child.Depth != 1 ||
		grand.ParentSessionID != child.ID || grand.RootSessionID != root.ID || grand.Depth != 2 ||
		great.RootSessionID != root.ID || great.Depth != MaxAgentSessionDepth {
		t.Fatalf("lineage: child %+v grand %+v great %+v", child, grand, great)
	}
	// A caller cannot set its own root or depth.
	forged, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "x", ParentSessionID: root.ID, RootSessionID: "ags-forged", Depth: 0})
	if err != nil || forged.RootSessionID != root.ID || forged.Depth != 1 {
		t.Fatalf("forged lineage = %+v / %v", forged, err)
	}
	_, err = s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "x", ParentSessionID: great.ID})
	if !errors.Is(err, ErrAgentSessionDepthLimit) {
		t.Fatalf("a fourth level = %v, want ErrAgentSessionDepthLimit", err)
	}
	// The schema backs the limit up.
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET depth = 4 WHERE id = $1`, great.ID); err == nil {
		t.Fatal("the depth CHECK accepted 4")
	}
}

func TestPGAgentSessionParentRefusals(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-refusals")
	_, _, other := agentSessionPGStore(t, "lineage-refusals-other")
	ctx := context.Background()
	parent := lineageSession(t, s, tenant.ID, "", nil)
	foreign := lineageSession(t, s, other.ID, "", nil)

	create := func(workspaceID, parentID string) error {
		_, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: workspaceID, InitialPrompt: "x", ParentSessionID: parentID})
		return err
	}
	if err := create(tenant.ID, foreign.ID); !errors.Is(err, ErrAgentSessionParentNotFound) {
		t.Fatalf("a parent in another workspace = %v, want not found", err)
	}
	if err := create(other.ID, parent.ID); !errors.Is(err, ErrAgentSessionParentNotFound) {
		t.Fatalf("a child in another workspace = %v, want not found", err)
	}
	if err := create(tenant.ID, ids.New(ids.AgentSession)); !errors.Is(err, ErrAgentSessionParentNotFound) {
		t.Fatalf("an unknown parent = %v, want not found", err)
	}
	for _, phase := range []string{"completed", "failed", "canceling", "canceled"} {
		setPhase(t, s, parent.ID, phase)
		if err := create(tenant.ID, parent.ID); !errors.Is(err, ErrAgentSessionParentInactive) {
			t.Fatalf("a %s parent = %v, want ErrAgentSessionParentInactive", phase, err)
		}
	}
	setPhase(t, s, parent.ID, "running")
	if err := create(tenant.ID, parent.ID); err != nil {
		t.Fatalf("a running parent = %v", err)
	}
	if n := len(childrenOf(t, s, tenant.ID, parent.ID, ActiveAgentSessionPhases...)); n != 1 {
		t.Fatalf("refused creates left %d children, want 1", n)
	}
}

// ADR102 D2: the fan-out limit holds under concurrency. Two creates racing at
// the limit minus one admit exactly one; finished children do not count.
func TestPGAgentSessionFanOutLimitIsAtomic(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-fanout")
	ctx := context.Background()
	parent := lineageSession(t, s, tenant.ID, "", nil)
	for range MaxLiveAgentSessionChildren - 1 {
		lineageSession(t, s, tenant.ID, parent.ID, nil)
	}
	for round := range 5 {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		made := make([]string, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "x", ParentSessionID: parent.ID})
				errs[i], made[i] = err, row.ID
			}()
		}
		wg.Wait()
		admitted, refused := 0, 0
		for i, err := range errs {
			switch {
			case err == nil:
				admitted++
				setPhase(t, s, made[i], "completed") // make room for the next round
			case errors.Is(err, ErrAgentSessionFanOutLimit):
				refused++
			default:
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if admitted != 1 || refused != 1 {
			t.Fatalf("round %d: admitted %d refused %d, want exactly one of each", round, admitted, refused)
		}
	}
	if n := len(childrenOf(t, s, tenant.ID, parent.ID, ActiveAgentSessionPhases...)); n != MaxLiveAgentSessionChildren-1 {
		t.Fatalf("live children = %d", n)
	}
	if all := childrenOf(t, s, tenant.ID, parent.ID); len(all) != MaxLiveAgentSessionChildren-1+5 {
		t.Fatalf("children = %d, want every phase listed", len(all))
	}
}

// Subtree, descendants-to-cancel, the list filter and the cancel cause.
func TestPGAgentSessionTreeQueries(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-tree")
	ctx := context.Background()
	root := lineageSession(t, s, tenant.ID, "", nil)
	a := lineageSession(t, s, tenant.ID, root.ID, nil)
	b := lineageSession(t, s, tenant.ID, root.ID, nil)
	a1 := lineageSession(t, s, tenant.ID, a.ID, nil)
	a11 := lineageSession(t, s, tenant.ID, a1.ID, nil)
	unrelated := lineageSession(t, s, tenant.ID, "", nil)
	setPhase(t, s, b.ID, "completed")
	setPhase(t, s, a11.ID, "canceling")

	tree, err := s.AgentSessionSubtree(ctx, tenant.ID, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range tree {
		got = append(got, r.ID)
	}
	if want := []string{root.ID, a.ID, b.ID, a1.ID, a11.ID}; !slices.Equal(got, want) {
		t.Fatalf("subtree = %v, want %v", got, want)
	}
	if tree[2].Phase != "completed" || tree[4].Phase != "canceling" {
		t.Fatalf("subtree phases = %q %q", tree[2].Phase, tree[4].Phase)
	}
	if other, _ := s.AgentSessionSubtree(ctx, "tea-nobody", root.ID); len(other) != 0 {
		t.Fatalf("another workspace read a tree: %d rows", len(other))
	}

	// The cascade query: unfinished descendants only, deepest first.
	live, err := s.ListUnfinishedAgentSessionDescendants(ctx, tenant.ID, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, r := range live {
		got = append(got, r.ID)
	}
	if want := []string{a11.ID, a1.ID, a.ID}; !slices.Equal(got, want) {
		t.Fatalf("unfinished descendants = %v, want %v (b is completed, the root and unrelated are not below)", got, want)
	}
	if mid, _ := s.ListUnfinishedAgentSessionDescendants(ctx, tenant.ID, a.ID); len(mid) != 2 {
		t.Fatalf("below a = %d, want 2", len(mid))
	}

	page, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{ParentSessionID: root.ID, Archived: ArchivedInclude, Limit: 10})
	if err != nil || len(page) != 2 {
		t.Fatalf("list by parent = %d / %v, want 2", len(page), err)
	}
	for _, r := range page {
		if r.ID == unrelated.ID || r.ParentSessionID != root.ID {
			t.Fatalf("list by parent returned %+v", r)
		}
	}

	// The cause is written once, onto a canceled row only.
	if err := s.SetAgentSessionCancelCause(ctx, a.ID, "r", "C"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetAgentSession(ctx, a.ID); got.FailureReason != "" {
		t.Fatalf("a running session took a cancel cause: %q", got.FailureReason)
	}
	if _, _, err := s.SetAgentSessionCanceled(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"first", "second"} {
		if err := s.SetAgentSessionCancelCause(ctx, a.ID, reason, "C"); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.GetAgentSession(ctx, a.ID); got.FailureReason != "first" || got.FailureReasonCode != "C" {
		t.Fatalf("cancel cause = %q / %q, want the first one kept", got.FailureReason, got.FailureReasonCode)
	}
}

// Deleting a parent never deletes its children; they become top-level rows
// that keep their root and depth, so a cancel of the root still reaches them.
func TestPGAgentSessionDeleteParentKeepsChildren(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-delete")
	ctx := context.Background()
	root := lineageSession(t, s, tenant.ID, "", nil)
	mid := lineageSession(t, s, tenant.ID, root.ID, nil)
	leaf := lineageSession(t, s, tenant.ID, mid.ID, nil)
	if err := s.DeleteAgentSession(ctx, mid.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetAgentSession(ctx, leaf.ID)
	if err != nil {
		t.Fatalf("the child went with its parent: %v", err)
	}
	if got.ParentSessionID != "" || got.RootSessionID != root.ID || got.Depth != 2 {
		t.Fatalf("orphaned child lineage = %+v", got)
	}
	tree, err := s.AgentSessionSubtree(ctx, tenant.ID, root.ID)
	if err != nil || len(tree) != 2 {
		t.Fatalf("the tree after deleting a middle session = %d / %v, want root and leaf", len(tree), err)
	}
	// A cancel of the root walks the same tree, deepest first; a cancel of the
	// child walks only what is below it.
	tip := lineageSession(t, s, tenant.ID, leaf.ID, nil)
	for from, want := range map[string][]string{root.ID: {tip.ID, leaf.ID}, leaf.ID: {tip.ID}, tip.ID: nil} {
		below, err := s.ListUnfinishedAgentSessionDescendants(ctx, tenant.ID, from)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range below {
			got = append(got, r.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("unfinished below %s = %v, want %v", from, got, want)
		}
	}
	if err := s.DeleteTenant(ctx, tenant.ID); err != nil {
		t.Fatalf("delete a workspace holding a tree: %v", err)
	}
	if _, err := s.GetAgentSession(ctx, tip.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session outlived its workspace: %v", err)
	}
}

// A child whose insert is still open when its parent is deleted takes the
// parent's `gh` binding like every other child: the delete waits for it.
func TestPGAgentSessionDeleteParentWaitsForAChildInsert(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-delete-insert")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	off := false
	parent := lineageSession(t, s, tenant.ID, "", nil)
	if _, err := s.SetAgentSessionGitHubCLI(ctx, parent.ID, &off); err != nil {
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
	childID := ids.New(ids.AgentSession)
	if _, err := tx.Exec(ctx, `INSERT INTO agent_sessions (id, workspace_id, repo, branch, phase, parent_session_id, root_session_id, depth)
		VALUES ($1, $2, '', '', 'creating', $3, $3, 1)`, childID, tenant.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	deleted := make(chan error, 1)
	go func() { deleted <- s.DeleteAgentSession(ctx, parent.ID) }()
	for waiting := false; !waiting; {
		select {
		case err := <-deleted:
			t.Fatalf("the delete did not wait for the open insert: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND $1 = ANY(pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID()).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	child, err := s.GetAgentSession(ctx, childID)
	if err != nil {
		t.Fatal(err)
	}
	if string(child.AgentConfig) != `{"githubCli": false}` || child.ParentSessionID != "" {
		t.Fatalf("the child after its parent's delete = parent %q config %s, want gh bound off", child.ParentSessionID, child.AgentConfig)
	}
}

// ADR102 D3: the headroom is the tightest ceiling on the chain minus the
// recorded price of that ceiling's whole subtree.
func TestPGAgentSessionCeilingHeadroom(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-headroom")
	ctx := context.Background()
	record := func(sessionID string, price int64) {
		t.Helper()
		if _, err := s.RecordAgentModelUsage(ctx, AgentModelUsage{
			RequestID: ids.New(ids.AgentModelRequest), WorkspaceID: tenant.ID, SessionID: sessionID,
			Model: "m/a", At: time.Now().UTC(), CostSource: AgentModelCostReported, PriceMicroUSD: price,
		}); err != nil {
			t.Fatal(err)
		}
	}
	headroom := func(id string) (int64, bool) {
		t.Helper()
		h, bounded, err := s.AgentSessionCeilingHeadroom(ctx, tenant.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return h, bounded
	}
	rootCeiling, childCeiling := int64(10_000_000), int64(3_000_000)
	root := lineageSession(t, s, tenant.ID, "", &rootCeiling)
	child := lineageSession(t, s, tenant.ID, root.ID, &childCeiling)
	free := lineageSession(t, s, tenant.ID, root.ID, nil)
	grand := lineageSession(t, s, tenant.ID, child.ID, nil)
	plain := lineageSession(t, s, tenant.ID, "", nil)

	if _, bounded := headroom(plain.ID); bounded {
		t.Fatal("a session with no ceiling anywhere is bounded")
	}
	for _, c := range []struct {
		id   string
		want int64
	}{{root.ID, 10_000_000}, {child.ID, 3_000_000}, {free.ID, 10_000_000}, {grand.ID, 3_000_000}} {
		if h, bounded := headroom(c.id); !bounded || h != c.want {
			t.Fatalf("fresh headroom of %s = %d (bounded %v), want %d", c.id, h, bounded, c.want)
		}
	}
	// A grandchild's spend counts against its parent's ceiling AND the root's.
	record(grand.ID, 2_000_000)
	// A sibling's spend counts against the root's ceiling only.
	record(free.ID, 7_500_000)
	record(plain.ID, 99_000_000) // another tree: never counted
	for _, c := range []struct {
		id   string
		want int64
	}{
		{root.ID, 10_000_000 - 9_500_000},
		{child.ID, 500_000}, // min(3M-2M, 10M-9.5M)
		{grand.ID, 500_000},
		{free.ID, 500_000},
	} {
		if h, _ := headroom(c.id); h != c.want {
			t.Fatalf("headroom of %s = %d, want %d", c.id, h, c.want)
		}
	}
	record(grand.ID, 600_000)
	if h, _ := headroom(grand.ID); h != -100_000 {
		t.Fatalf("an overspent tree has headroom %d, want -100000 (not clamped)", h)
	}
	if h, bounded, _ := s.AgentSessionCeilingHeadroom(ctx, "tea-nobody", grand.ID); bounded || h != 0 {
		t.Fatalf("another workspace read headroom %d (bounded %v)", h, bounded)
	}
}

// w22/m1130: the headroom sums each session of a capped subtree on its own.
// On the deepest chain a session may have (root, uncapped middle, capped
// grandchild, leaf), every request of every session below a ceiling counts
// once, a session with none counts as zero, and a request recorded under
// another workspace for one of these session ids never counts.
func TestPGAgentSessionCeilingHeadroomSumsEverySessionBelowEachCeiling(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "lineage-headroom-sums")
	ctx := context.Background()
	other, err := s.CreateTenant(ctx, "lineage-headroom-other-"+time.Now().Format("150405.000000000"), PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, other.ID) })
	record := func(workspaceID, sessionID string, price int64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO agent_model_usage_events
			(request_id, workspace_id, session_id, model, window_start, price_microusd) VALUES ($1, $2, $3, 'm/a', now(), $4)`,
			ids.New(ids.AgentModelRequest), workspaceID, sessionID, price); err != nil {
			t.Fatal(err)
		}
	}
	rootCeiling, midCeiling := int64(10_000_000), int64(4_000_000)
	root := lineageSession(t, s, tenant.ID, "", &rootCeiling)
	middle := lineageSession(t, s, tenant.ID, root.ID, nil)
	idle := lineageSession(t, s, tenant.ID, root.ID, nil) // never records a request
	capped := lineageSession(t, s, tenant.ID, middle.ID, &midCeiling)
	cousin := lineageSession(t, s, tenant.ID, middle.ID, nil)
	leaf := lineageSession(t, s, tenant.ID, capped.ID, nil)

	record(tenant.ID, leaf.ID, 1_000_000)
	record(tenant.ID, leaf.ID, 500_000)
	record(tenant.ID, cousin.ID, 2_000_000)
	record(tenant.ID, root.ID, 250_000)
	record(other.ID, leaf.ID, 50_000_000)
	record(other.ID, capped.ID, 50_000_000)

	// capped's subtree spent 1.5M of 4M; root's whole tree 3.75M of 10M.
	for _, c := range []struct {
		name string
		id   string
		want int64
	}{
		{"the leaf, under both ceilings", leaf.ID, 2_500_000},
		{"the capped grandchild", capped.ID, 2_500_000},
		{"the cousin, under the root's ceiling only", cousin.ID, 6_250_000},
		{"the uncapped middle", middle.ID, 6_250_000},
		{"the idle sibling", idle.ID, 6_250_000},
		{"the root", root.ID, 6_250_000},
	} {
		h, bounded, err := s.AgentSessionCeilingHeadroom(ctx, tenant.ID, c.id)
		if err != nil {
			t.Fatal(err)
		}
		if !bounded || h != c.want {
			t.Errorf("%s: headroom %d (bounded %v), want %d", c.name, h, bounded, c.want)
		}
	}
}

// ADR102 D2/D6: a cancel that is moving a parent to canceling and a child
// insert under it are serialized by the parent's row lock. Whatever the
// interleaving, a child that was admitted is in the set the cancel then walks,
// and one that was not is refused: no child is ever left running under a
// canceled parent.
func TestPGAgentSessionCancelRacingAChildInsertLeavesNoOrphanRunning(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "lineage-cancel-race")
	ctx := context.Background()
	admittedRounds := 0
	for round := range 20 {
		parent := lineageSession(t, s, tenant.ID, "", nil)
		var (
			wg       sync.WaitGroup
			child    AgentSession
			childErr error
			walked   []AgentSession
			walkErr  error
		)
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			child, childErr = s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "x", ParentSessionID: parent.ID})
		}()
		go func() {
			defer wg.Done()
			<-start
			time.Sleep(time.Duration(round) * 25 * time.Microsecond) // sweep the cancel across the insert's window
			if _, walkErr = s.SetAgentSessionLifecycle(ctx, parent.ID, "", "canceling", "canceling", false); walkErr != nil {
				return
			}
			walked, walkErr = s.ListUnfinishedAgentSessionDescendants(ctx, tenant.ID, parent.ID)
		}()
		close(start)
		wg.Wait()
		if walkErr != nil {
			t.Fatalf("round %d: cancel walk: %v", round, walkErr)
		}
		switch {
		case childErr == nil:
			admittedRounds++
			if !slices.ContainsFunc(walked, func(d AgentSession) bool { return d.ID == child.ID }) {
				t.Fatalf("round %d: child %s was admitted but the cancel walk missed it: %v", round, child.ID, walked)
			}
		case errors.Is(childErr, ErrAgentSessionParentInactive):
			if len(walked) != 0 {
				t.Fatalf("round %d: refused child still walked: %v", round, walked)
			}
		default:
			t.Fatalf("round %d: child create: %v", round, childErr)
		}
	}
	t.Logf("%d of 20 rounds admitted the child before the cancel", admittedRounds)
}
