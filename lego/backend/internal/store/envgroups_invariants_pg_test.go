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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEnvGroupConcurrentSameNameRenameAdmitsOne(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	tenant, _ := envGroupFixture(t, st)
	rows := make([]EnvGroup, 2)
	for i, name := range []string{"first", "second"} {
		var err error
		rows[i], err = st.InsertEnvGroup(ctx, newEnvGroupRow(tenant, name))
		if err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	type outcome struct {
		index int
		err   error
	}
	outcomes := make(chan outcome, len(rows))
	for i, row := range rows {
		go func() {
			<-start
			row.Name = "shared"
			_, err := st.UpdateEnvGroupMeta(ctx, row)
			outcomes <- outcome{index: i, err: err}
		}()
	}
	close(start)
	winners := 0
	for range rows {
		result := <-outcomes
		got, err := st.GetEnvGroup(ctx, rows[result.index].ID)
		if err != nil {
			t.Fatal(err)
		}
		if result.err == nil {
			winners++
			if got.Name != "shared" {
				t.Fatalf("winning rename left name %q", got.Name)
			}
		} else {
			if !errors.Is(result.err, ErrEnvGroupNameTaken) {
				t.Fatalf("losing rename = %v, want ErrEnvGroupNameTaken", result.err)
			}
			if got.Name != rows[result.index].Name || got.MetaVersion != rows[result.index].MetaVersion {
				t.Fatalf("losing rename changed its row: %+v", got)
			}
		}
	}
	if winners != 1 {
		t.Fatalf("%d renames won, want exactly one", winners)
	}
}

func TestEnvGroupContentLockRejectsSameGroupAndAllowsDifferentGroups(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	err := st.WithEnvGroupContentLock(ctx, "evg-first", func(lockedCtx context.Context) error {
		if err := st.WithEnvGroupContentLock(ctx, "evg-first", func(context.Context) error {
			t.Fatal("a second replica entered the same group's lock")
			return nil
		}); !errors.Is(err, ErrEnvGroupChanged) {
			t.Fatalf("same-group contender = %v, want ErrEnvGroupChanged", err)
		}
		if err := st.WithEnvGroupContentLock(ctx, "evg-second", func(context.Context) error { return nil }); err != nil {
			t.Fatalf("different-group contender = %v", err)
		}
		return st.WithEnvGroupContentLock(lockedCtx, "evg-first", func(context.Context) error { return nil })
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.WithEnvGroupContentLock(ctx, "evg-first", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("released lock was not reusable: %v", err)
	}
}

func TestEnvGroupContentLockUsesOneConnectionAndCommitsCrashEvidence(t *testing.T) {
	seed := newReplayTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	config := seed.Pool.Config()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	tenant, _ := envGroupFixture(t, st)
	g, err := st.InsertEnvGroup(ctx, newEnvGroupRow(tenant, "crashed"))
	if err != nil {
		t.Fatal(err)
	}
	interrupted := errors.New("simulated process interruption")
	err = st.WithEnvGroupContentLock(ctx, g.ID, func(ctx context.Context) error {
		row, err := st.GetEnvGroup(ctx, g.ID)
		if err != nil {
			return err
		}
		_, err = st.ClaimEnvGroupContent(context.WithoutCancel(ctx), row.ID, row.Content.Version,
			EnvGroupOp{ID: "ego-crashed", Kind: "patch", Phase: "admitted", LeaseUntil: time.Now().Add(time.Minute)})
		if err != nil {
			return err
		}
		return interrupted
	})
	if !errors.Is(err, interrupted) {
		t.Fatalf("locked callback = %v, want simulated interruption", err)
	}
	row, err := st.GetEnvGroup(ctx, g.ID)
	if err != nil || row.Content.State != EnvGroupBusy || row.Content.Op == nil || row.Content.Op.ID != "ego-crashed" {
		t.Fatalf("callback failure rolled back recovery evidence: %+v, %v", row.Content, err)
	}
}

// endEnvGroupSession ends the session that holds ctx's content lock and waits
// until the server has let it go. Its client sees the connection end before
// the server releases the session's locks, so a test that takes the lock again
// straight away sometimes found it held (w36/025).
func endEnvGroupSession(t *testing.T, ctx context.Context, st *PGStore) {
	t.Helper()
	var pid int
	if err := st.envGroupQuery(ctx).QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	// With a timeout, true means the session is gone, not only signalled. The
	// wait fits in the 5 s one caller has for all its work.
	var ended bool
	if err := st.Pool.QueryRow(ctx, `SELECT pg_terminate_backend($1, 2000)`, pid).Scan(&ended); err != nil || !ended {
		t.Fatalf("the lock's session did not end: %t, %v", ended, err)
	}
}

func TestEnvGroupContentLockDropsASessionAfterConnectionLoss(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	err := st.WithEnvGroupContentLock(ctx, "evg-lost-session", func(ctx context.Context) error {
		endEnvGroupSession(t, ctx, st)
		return nil
	})
	if err == nil {
		t.Fatal("lost advisory-lock session reported success")
	}
	if err := st.WithEnvGroupContentLock(ctx, "evg-lost-session", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("a failed unlock left the group locked or a broken pooled connection: %v", err)
	}
}

func TestEnvGroupContentReadLockAllowsConcurrentReadersAndExcludesWriters(t *testing.T) {
	st := newReplayTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const gid = "evg-shared-concurrent"
	entered := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	release := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
	errs := make(chan error, 2)
	for i := range 2 {
		go func(idx int) {
			errs <- st.WithEnvGroupContentReadLock(ctx, gid, func(context.Context) error {
				close(entered[idx])
				<-release[idx]
				return nil
			})
		}(i)
	}
	// Both shared readers must enter simultaneously before either releases.
	for i := range 2 {
		select {
		case <-entered[i]:
		case <-ctx.Done():
			t.Fatalf("reader %d did not enter shared lock concurrently: %v", i, ctx.Err())
		}
	}

	// Exclusive writer on the same group must fail immediately; different group succeeds.
	if err := st.WithEnvGroupContentLock(ctx, gid, func(context.Context) error {
		t.Fatal("exclusive writer entered while two shared readers held the group")
		return nil
	}); !errors.Is(err, ErrEnvGroupChanged) {
		t.Fatalf("exclusive contender while two readers hold lock = %v, want ErrEnvGroupChanged", err)
	}
	if err := st.WithEnvGroupContentLock(ctx, "evg-shared-other", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("exclusive lock on different group = %v", err)
	}

	// Releasing only the first reader must still exclude an exclusive writer.
	close(release[0])
	if err := <-errs; err != nil {
		t.Fatalf("first reader = %v", err)
	}
	if err := st.WithEnvGroupContentLock(ctx, gid, func(context.Context) error {
		t.Fatal("exclusive writer entered while second shared reader still held the group")
		return nil
	}); !errors.Is(err, ErrEnvGroupChanged) {
		t.Fatalf("exclusive contender while second reader holds lock = %v, want ErrEnvGroupChanged", err)
	}

	close(release[1])
	if err := <-errs; err != nil {
		t.Fatalf("second reader = %v", err)
	}

	// Once both readers release, an exclusive writer succeeds and excludes new shared readers.
	if err := st.WithEnvGroupContentLock(ctx, gid, func(context.Context) error {
		if err := st.WithEnvGroupContentReadLock(ctx, gid, func(context.Context) error {
			t.Fatal("shared reader entered while exclusive writer held the group")
			return nil
		}); !errors.Is(err, ErrEnvGroupChanged) {
			t.Fatalf("shared contender while exclusive holds lock = %v, want ErrEnvGroupChanged", err)
		}
		if err := st.WithEnvGroupContentReadLock(ctx, "evg-shared-other", func(context.Context) error { return nil }); err != nil {
			t.Fatalf("shared lock on different group = %v", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("exclusive lock after shared readers released = %v", err)
	}
}

func TestEnvGroupContentReadLockReentrancyAndNoUpgrade(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()

	// Exclusive -> Shared -> Exclusive on the same context and group passes through.
	if err := st.WithEnvGroupContentLock(ctx, "evg-reenter", func(exclCtx context.Context) error {
		return st.WithEnvGroupContentReadLock(exclCtx, "evg-reenter", func(innerCtx context.Context) error {
			return st.WithEnvGroupContentLock(innerCtx, "evg-reenter", func(context.Context) error { return nil })
		})
	}); err != nil {
		t.Fatalf("Shared-in-Exclusive re-entrancy = %v", err)
	}

	// Shared -> Shared passes through and keeps holding the lock; Shared -> Exclusive fails closed.
	if err := st.WithEnvGroupContentReadLock(ctx, "evg-reenter", func(readCtx context.Context) error {
		if err := st.WithEnvGroupContentReadLock(readCtx, "evg-reenter", func(context.Context) error { return nil }); err != nil {
			return err
		}
		// Outer shared lock must still be held after inner pass-through returns.
		if err := st.WithEnvGroupContentLock(ctx, "evg-reenter", func(context.Context) error { return nil }); !errors.Is(err, ErrEnvGroupChanged) {
			t.Fatalf("exclusive lock after nested Shared-in-Shared = %v, want ErrEnvGroupChanged", err)
		}
		// In-place Exclusive-in-Shared on the same group must fail closed immediately.
		if err := st.WithEnvGroupContentLock(readCtx, "evg-reenter", func(context.Context) error {
			t.Fatal("Exclusive-in-Shared entered on the same group")
			return nil
		}); !errors.Is(err, ErrEnvGroupChanged) {
			t.Fatalf("Exclusive-in-Shared = %v, want ErrEnvGroupChanged", err)
		}
		// Exclusive on a different group on the same session still succeeds.
		if err := st.WithEnvGroupContentLock(readCtx, "evg-reenter-other", func(context.Context) error { return nil }); err != nil {
			t.Fatalf("Exclusive on different group inside Shared = %v", err)
		}
		// Outer shared lock must still be held after failed upgrade attempt.
		if err := st.WithEnvGroupContentLock(ctx, "evg-reenter", func(context.Context) error { return nil }); !errors.Is(err, ErrEnvGroupChanged) {
			t.Fatalf("outer shared lock lost after failed Exclusive-in-Shared = %v, want ErrEnvGroupChanged", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("Shared re-entrancy test = %v", err)
	}

	// After exiting Shared, Exclusive succeeds cleanly (no leaked advisory lock).
	if err := st.WithEnvGroupContentLock(ctx, "evg-reenter", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("exclusive lock after Shared exit = %v", err)
	}
}

func TestEnvGroupContentReadLockOneConnectionAndDroppedSessionCleanup(t *testing.T) {
	seed := newReplayTestStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1-connection pool safety: query and nested read lock share the connection,
	// and release-before-upgrade acquires Exclusive cleanly afterward.
	config := seed.Pool.Config()
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	oneConn := NewPGStore(pool)
	tenant, _ := envGroupFixture(t, oneConn)
	g, err := oneConn.InsertEnvGroup(ctx, newEnvGroupRow(tenant, "one-conn-shared"))
	if err != nil {
		t.Fatal(err)
	}
	if err := oneConn.WithEnvGroupContentReadLock(ctx, g.ID, func(ctx context.Context) error {
		if _, err := oneConn.GetEnvGroup(ctx, g.ID); err != nil {
			return err
		}
		return oneConn.WithEnvGroupContentReadLock(ctx, g.ID, func(ctx context.Context) error {
			_, err := oneConn.GetEnvGroup(ctx, g.ID)
			return err
		})
	}); err != nil {
		t.Fatalf("1-conn shared lock = %v", err)
	}
	if err := oneConn.WithEnvGroupContentLock(ctx, g.ID, func(ctx context.Context) error {
		_, err := oneConn.GetEnvGroup(ctx, g.ID)
		return err
	}); err != nil {
		t.Fatalf("1-conn exclusive lock after shared release = %v", err)
	}

	// Dropped session during shared lock fails closed and never leaves a broken or locked connection.
	err = seed.WithEnvGroupContentReadLock(ctx, "evg-lost-shared", func(ctx context.Context) error {
		endEnvGroupSession(t, ctx, seed)
		return nil
	})
	if err == nil {
		t.Fatal("lost shared advisory-lock session reported success")
	}
	if err := seed.WithEnvGroupContentLock(ctx, "evg-lost-shared", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("failed shared unlock left the group locked or a broken pooled connection: %v", err)
	}

	// If the shared lock was unexpectedly unlocked before defer runs, unlock returns false and fails closed.
	err = seed.WithEnvGroupContentReadLock(ctx, "evg-unlocked-early", func(ctx context.Context) error {
		var unlocked bool
		if err := seed.envGroupQuery(ctx).QueryRow(ctx,
			`SELECT pg_advisory_unlock_shared(hashtextextended($1, 0))`, "env-group-content:evg-unlocked-early").Scan(&unlocked); err != nil {
			return err
		}
		if !unlocked {
			t.Fatal("manual shared unlock returned false")
		}
		return nil
	})
	if err == nil {
		t.Fatal("early-unlocked shared advisory lock reported success")
	}
	if err := seed.WithEnvGroupContentLock(ctx, "evg-unlocked-early", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("exclusive lock after early-unlocked shared lock = %v", err)
	}

	// Acquire query failure (canceled context on an active session) closes the
	// connection fail-closed without leaving a locked or broken pooled session.
	err = seed.WithEnvGroupContentReadLock(ctx, "evg-acquire-outer", func(readCtx context.Context) error {
		canceledCtx, cancelAcquire := context.WithCancel(readCtx)
		cancelAcquire()
		innerErr := seed.WithEnvGroupContentReadLock(canceledCtx, "evg-acquire-inner", func(context.Context) error {
			t.Fatal("shared lock entered despite canceled acquire context")
			return nil
		})
		if !errors.Is(innerErr, context.Canceled) {
			t.Fatalf("canceled nested shared acquire = %v, want context.Canceled", innerErr)
		}
		return nil
	})
	if err == nil {
		t.Fatal("outer shared lock succeeded after inner acquire error closed the session")
	}
	for _, gid := range []string{"evg-acquire-outer", "evg-acquire-inner"} {
		if err := seed.WithEnvGroupContentLock(ctx, gid, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("lock %s after acquire-error cleanup = %v", gid, err)
		}
	}
}

func TestEnvGroupCleanupEvidenceSurvivesCommitWithoutRecommittingGeneration(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	tenant, _ := envGroupFixture(t, st)
	g, err := st.InsertEnvGroup(ctx, newEnvGroupRow(tenant, "cleanup"))
	if err != nil {
		t.Fatal(err)
	}
	op := EnvGroupOp{ID: "ego-cleanup", Kind: "patch", Phase: "files_written", LeaseUntil: time.Now().Add(time.Minute), EnvChanged: true}
	claim, err := st.ClaimEnvGroupContent(ctx, g.ID, g.Content.Version, op)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ReleaseEnvGroupContent(ctx, g.ID, claim, EnvGroupRelease{
		RetainOperation: true, Commit: &EnvGroupCommit{EnvKeys: []string{"COMMITTED"}, UpdatedAt: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}
	idle, err := st.GetEnvGroup(ctx, g.ID)
	if err != nil || idle.Content.State != EnvGroupIdle || idle.Content.Generation != 2 || idle.Content.Op == nil || idle.Content.Op.ID != op.ID {
		t.Fatalf("committed cleanup evidence = %+v, %v", idle.Content, err)
	}
	if _, err := st.ClaimEnvGroupContent(ctx, g.ID, idle.Content.Version, op); !errors.Is(err, ErrEnvGroupChanged) {
		t.Fatalf("claim replaced uncleared operation = %v, want ErrEnvGroupChanged", err)
	}
	if err := st.ReleaseEnvGroupContent(ctx, g.ID, idle.Content.Version, EnvGroupRelease{}); err != nil {
		t.Fatal(err)
	}
	clean, err := st.GetEnvGroup(ctx, g.ID)
	if err != nil || clean.Content.Op != nil || clean.Content.Generation != 2 || len(clean.EnvKeys) != 1 || clean.EnvKeys[0] != "COMMITTED" {
		t.Fatalf("cleanup lost committed content or recommitted generation: %+v, %v", clean, err)
	}
}

func TestEnvGroupDeletedRowRejectsEveryDelayedContentWrite(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	tenant, _ := envGroupFixture(t, st)
	g, err := st.InsertEnvGroup(ctx, newEnvGroupRow(tenant, "deleted"))
	if err != nil {
		t.Fatal(err)
	}
	op := EnvGroupOp{ID: "ego-delayed", Kind: "patch", Phase: "admitted", LeaseUntil: time.Now().Add(time.Minute)}
	claim, err := st.ClaimEnvGroupContent(ctx, g.ID, g.Content.Version, op)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteEnvGroup(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func() error{
		"metadata": func() error { _, err := st.UpdateEnvGroupMeta(ctx, g); return err },
		"claim": func() error {
			_, err := st.ClaimEnvGroupContent(ctx, g.ID, g.Content.Version, op)
			return err
		},
		"advance": func() error { return st.AdvanceEnvGroupOp(ctx, g.ID, op.ID, "env_written", op.LeaseUntil) },
		"release": func() error {
			return st.ReleaseEnvGroupContent(ctx, g.ID, claim, EnvGroupRelease{Commit: &EnvGroupCommit{EnvKeys: []string{"ZOMBIE"}, UpdatedAt: time.Now()}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := write(); !errors.Is(err, ErrNotFound) {
				t.Fatalf("delayed write = %v, want ErrNotFound", err)
			}
			if _, err := st.GetEnvGroup(ctx, g.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted group after write = %v, want ErrNotFound", err)
			}
		})
	}
}
