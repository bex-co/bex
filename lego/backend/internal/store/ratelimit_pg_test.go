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
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func cleanRateLimitTables(t *testing.T, st *PGStore, prefix string) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = st.Pool.Exec(context.Background(), `DELETE FROM rate_limit_buckets WHERE bucket_key LIKE $1`, prefix+"%")
		_, _ = st.Pool.Exec(context.Background(), `DELETE FROM log_subscription_slots WHERE slot_id LIKE $1`, prefix+"%")
	})
}

func TestPGRateLimitBucketsTakeRefillRefundAndPrune(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-basic-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)

	ctx := context.Background()
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	spec := core.RateLimitBucketSpec{
		Key:   prefix + "read:u1",
		RPS:   10.0 / 60.0, // 10/min -> 1 token every 6s
		Burst: 10,
		Idle:  10 * time.Minute,
	}

	// Peek on a missing row reports full burst without inserting.
	peek, err := st.PeekRateLimitBucket(ctx, now, spec)
	if err != nil {
		t.Fatalf("peek missing: %v", err)
	}
	if peek.Tokens != 10 || peek.Burst != 10 {
		t.Fatalf("peek missing = %+v, want 10/10", peek)
	}

	// Spend all 10 tokens at the same timestamp.
	for i := range 10 {
		states, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{spec})
		if err != nil {
			t.Fatalf("take %d: %v", i+1, err)
		}
		if wait != 0 {
			t.Fatalf("take %d refused with wait %v", i+1, wait)
		}
		want := float64(9 - i)
		if math.Abs(states[0].Tokens-want) > 1e-6 {
			t.Fatalf("take %d tokens = %v, want %v", i+1, states[0].Tokens, want)
		}
	}

	// 11th take is refused with ~6s wait.
	states, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{spec})
	if err != nil {
		t.Fatalf("11th take: %v", err)
	}
	if wait != 6*time.Second {
		t.Fatalf("11th take wait = %v, want 6s", wait)
	}
	if states[0].Tokens != 0 {
		t.Fatalf("11th take tokens = %v, want 0", states[0].Tokens)
	}

	// 6 seconds later, exactly 1 token refilled.
	later := now.Add(6 * time.Second)
	states, wait, err = st.TakeRateLimitBuckets(ctx, later, 1, []core.RateLimitBucketSpec{spec})
	if err != nil || wait != 0 {
		t.Fatalf("take after 6s: wait=%v err=%v", wait, err)
	}
	if states[0].Tokens > 1e-6 {
		t.Fatalf("tokens after taking refilled token = %v, want ~0", states[0].Tokens)
	}

	// Refund adds back 1 token, and refunding past burst clamps at burst.
	if err := st.RefundRateLimitBuckets(ctx, later, 1, []core.RateLimitBucketSpec{spec}); err != nil {
		t.Fatalf("refund 1: %v", err)
	}
	peek, err = st.PeekRateLimitBucket(ctx, later, spec)
	if err != nil {
		t.Fatalf("peek after refund: %v", err)
	}
	if math.Abs(peek.Tokens-1) > 1e-6 {
		t.Fatalf("peek after refund 1 = %v, want 1", peek.Tokens)
	}
	if err := st.RefundRateLimitBuckets(ctx, later, 100, []core.RateLimitBucketSpec{spec}); err != nil {
		t.Fatalf("refund 100: %v", err)
	}
	peek, err = st.PeekRateLimitBucket(ctx, later, spec)
	if err != nil {
		t.Fatalf("peek after refund 100: %v", err)
	}
	if peek.Tokens != 10 {
		t.Fatalf("refund exceeded burst: got %v, want 10", peek.Tokens)
	}

	// Prune deletes rows whose expires_at has passed.
	pruned, err := st.PruneRateLimitBuckets(ctx, later.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("prune early: %v", err)
	}
	if pruned != 0 {
		t.Fatalf("early prune deleted %d rows, want 0", pruned)
	}
	pruned, err = st.PruneRateLimitBuckets(ctx, later.Add(11*time.Minute))
	if err != nil {
		t.Fatalf("prune expired: %v", err)
	}
	if pruned < 1 {
		t.Fatalf("expired prune deleted %d rows, want >= 1", pruned)
	}
}

func TestPGRateLimitMultiBucketAllOrNothingAndConcurrentNoDeadlock(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-multi-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)

	ctx := context.Background()
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

	wide := core.RateLimitBucketSpec{Key: prefix + "z-wide", RPS: 1, Burst: 5, Idle: time.Minute}
	narrow := core.RateLimitBucketSpec{Key: prefix + "a-narrow", RPS: 1.0 / 60.0, Burst: 1, Idle: time.Minute}

	// First multi-bucket take succeeds (4 left in wide, 0 in narrow).
	if _, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{wide, narrow}); err != nil || wait != 0 {
		t.Fatalf("first take: wait=%v err=%v", wait, err)
	}

	// Second multi-bucket take refuses on narrow and must NOT spend wide.
	_, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{wide, narrow})
	if err != nil {
		t.Fatalf("second take err: %v", err)
	}
	if wait != time.Minute {
		t.Fatalf("second take wait = %v, want 1m", wait)
	}
	peekWide, err := st.PeekRateLimitBucket(ctx, now, wide)
	if err != nil {
		t.Fatalf("peek wide: %v", err)
	}
	if peekWide.Tokens != 4 {
		t.Fatalf("wide tokens after refused multi-bucket take = %v, want 4", peekWide.Tokens)
	}

	// Concurrent multi-bucket takes in opposite caller orders must never deadlock
	// and must admit the exact burst count (20).
	b1 := core.RateLimitBucketSpec{Key: prefix + "conc-1", RPS: 1.0 / 60.0, Burst: 20, Idle: time.Minute}
	b2 := core.RateLimitBucketSpec{Key: prefix + "conc-2", RPS: 1.0 / 60.0, Burst: 20, Idle: time.Minute}
	const workers = 40
	var admitted atomic.Int64
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			specs := []core.RateLimitBucketSpec{b1, b2}
			if i%2 == 1 {
				specs = []core.RateLimitBucketSpec{b2, b1}
			}
			_, w, err := st.TakeRateLimitBuckets(ctx, now, 1, specs)
			if err != nil {
				errs <- err
				return
			}
			if w == 0 {
				admitted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent take error: %v", err)
	}
	if got := admitted.Load(); got != 20 {
		t.Fatalf("concurrent multi-bucket admitted = %d, want exactly 20", got)
	}
}

func TestPGLogSubscriptionSlotsCapsRenewalReleaseAndExpiry(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("lss-test-%d-", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)

	ctx := context.Background()
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	ttl := 60 * time.Second

	// Ensure clean slate for global cap assertions.
	if _, err := st.Pool.Exec(ctx, `DELETE FROM log_subscription_slots`); err != nil {
		t.Fatalf("clean slots: %v", err)
	}

	acquireLogTail := func(now time.Time, id, subject, workspace string, max int64, perSubject, perWorkspace int) error {
		lease := core.StreamLease{Kind: core.StreamKindLogTail, ID: id, Subject: subject, Workspace: workspace}
		return st.AcquireStreamLease(ctx, lease, now, ttl, core.StreamCaps{Max: max, PerSubject: perSubject, PerWorkspace: perWorkspace})
	}

	// Per-subject cap = 2, per-workspace cap = 3, global cap = 4.
	if err := acquireLogTail(now, prefix+"s1", "sub-a", "tea-1", 4, 2, 3); err != nil {
		t.Fatalf("acquire s1: %v", err)
	}
	if err := acquireLogTail(now, prefix+"s2", "sub-a", "tea-1", 4, 2, 3); err != nil {
		t.Fatalf("acquire s2: %v", err)
	}
	// 3rd for sub-a hits per-subject cap.
	if err := acquireLogTail(now, prefix+"s3", "sub-a", "tea-1", 4, 2, 3); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("3rd for sub-a = %v, want ErrStreamLimit", err)
	}
	// Different subject in tea-1 succeeds (workspace count = 3).
	if err := acquireLogTail(now, prefix+"s3", "sub-b", "tea-1", 4, 2, 3); err != nil {
		t.Fatalf("acquire s3 for sub-b: %v", err)
	}
	// 4th in tea-1 hits per-workspace cap.
	if err := acquireLogTail(now, prefix+"s4", "sub-c", "tea-1", 4, 2, 3); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("4th in tea-1 = %v, want ErrStreamLimit", err)
	}
	// Different workspace succeeds (global count = 4).
	if err := acquireLogTail(now, prefix+"s4", "sub-c", "tea-2", 4, 2, 3); err != nil {
		t.Fatalf("acquire s4 in tea-2: %v", err)
	}
	// 5th globally hits global cap.
	if err := acquireLogTail(now, prefix+"s5", "sub-d", "tea-3", 4, 2, 3); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("5th globally = %v, want ErrStreamLimit", err)
	}

	// Releasing s1 immediately frees both global and sub-a/tea-1 capacity.
	if err := st.ReleaseStreamLease(ctx, prefix+"s1"); err != nil {
		t.Fatalf("release s1: %v", err)
	}
	if err := acquireLogTail(now, prefix+"s5", "sub-a", "tea-1", 4, 2, 3); err != nil {
		t.Fatalf("acquire s5 after release: %v", err)
	}

	// Renew s5 past now+60s, then advance past TTL: s2/s3/s4 expire and are
	// reclaimed while renewed s5 remains active.
	if err := st.RenewStreamLease(ctx, prefix+"s5", now.Add(120*time.Second)); err != nil {
		t.Fatalf("renew s5: %v", err)
	}
	afterTTL := now.Add(61 * time.Second)
	// With maxGlobal=2, s5 is still active so 1 more fits and a 3rd refuses.
	if err := acquireLogTail(afterTTL, prefix+"s6", "sub-a", "tea-1", 2, 2, 3); err != nil {
		t.Fatalf("acquire s6 after expiry: %v", err)
	}
	if err := acquireLogTail(afterTTL, prefix+"s7", "sub-x", "tea-9", 2, 2, 3); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("3rd global with renewed s5 + s6 = %v, want ErrStreamLimit", err)
	}
}

// Each kind of held stream counts only its own leases, and a lease written
// without a kind, as a replica that predates kinds writes it, is the log
// tail's.
func TestPGStreamLeaseKindsCountApart(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("lsk-test-%d-", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)
	ctx := context.Background()
	now := time.Now()
	if _, err := st.Pool.Exec(ctx, `DELETE FROM log_subscription_slots`); err != nil {
		t.Fatalf("clean slots: %v", err)
	}
	caps := core.StreamCaps{Max: 3, PerSubject: 2, PerWorkspace: 10}
	acquire := func(kind, id, subject string) error {
		lease := core.StreamLease{Kind: kind, ID: prefix + id, Subject: subject, Workspace: "tea-1"}
		return st.AcquireStreamLease(ctx, lease, now, time.Minute, caps)
	}
	for _, id := range []string{"logs-1", "logs-2"} {
		if err := acquire(core.StreamKindLogTail, id, "sub-a"); err != nil {
			t.Fatalf("log tail %s: %v", id, err)
		}
	}
	if err := acquire(core.StreamKindLogTail, "logs-3", "sub-a"); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("3rd log tail for sub-a = %v, want ErrStreamLimit", err)
	}
	for _, id := range []string{"bp-1", "bp-2"} {
		if err := acquire(core.StreamKindBlueprintSync, id, "sub-a"); err != nil {
			t.Fatalf("Blueprint stream %s beside two log tails: %v", id, err)
		}
	}
	if _, err := st.Pool.Exec(ctx, `
		INSERT INTO log_subscription_slots (slot_id, subject, workspace, expires_at)
		VALUES ($1, 'sub-old', 'tea-1', $2)`, prefix+"unkinded", now.Add(time.Minute)); err != nil {
		t.Fatalf("insert an unkinded lease: %v", err)
	}
	if err := acquire(core.StreamKindLogTail, "logs-4", "sub-b"); !errors.Is(err, core.ErrStreamLimit) {
		t.Fatalf("log tail past two kinded and one unkinded = %v, want ErrStreamLimit", err)
	}
	if err := acquire(core.StreamKindBlueprintSync, "bp-3", "sub-b"); err != nil {
		t.Fatalf("Blueprint stream beside the log tail's full cap: %v", err)
	}
}

// referenceRow and referenceTake are PGStore.TakeRateLimitBuckets as it was
// before w22/129, a Go transaction, over rows held in memory: the reference
// bex_take_rate_limit_buckets must match. Its token counts may differ from
// Postgres's in the last bits (Go fuses a multiply and an add on arm64), never
// by the 1e-9 tokens a decision leaves to rounding.
type referenceRow struct {
	tokens               float64
	updatedAt, expiresAt time.Time
}

func referenceTake(rows map[string]referenceRow, now time.Time, n int, specs []core.RateLimitBucketSpec) ([]core.RateLimitBucketState, time.Duration) {
	type lockedBucket struct {
		tokens    float64
		updatedAt time.Time
		idle      time.Duration
	}
	locked := map[string]*lockedBucket{}
	before := make([]float64, len(specs))
	after := make([]float64, len(specs))
	refused := false
	var wait time.Duration
	order := sortedSpecIndices(specs)
	for _, idx := range order {
		spec := specs[idx]
		lb, seen := locked[spec.Key]
		if !seen {
			row, ok := rows[spec.Key]
			if !ok {
				row = referenceRow{tokens: float64(spec.Burst), updatedAt: now}
			}
			lb = &lockedBucket{
				tokens:    refillRateLimitTokens(row.tokens, row.updatedAt, now, spec),
				updatedAt: row.updatedAt,
				idle:      bucketIdle(spec),
			}
			locked[spec.Key] = lb
		} else {
			lb.idle = max(lb.idle, bucketIdle(spec))
			lb.tokens = min(lb.tokens, float64(spec.Burst))
		}
		before[idx] = lb.tokens
		need := 0
		if n > 0 {
			need = min(n, spec.Burst)
		}
		if lb.tokens+rateLimitFloatEpsilon < float64(need) {
			refused = true
			wait = max(wait, durationForDeficit(float64(need)-lb.tokens, spec.RPS))
			after[idx] = lb.tokens
			continue
		}
		lb.tokens = max(0, lb.tokens-float64(need))
		after[idx] = lb.tokens
	}
	states := make([]core.RateLimitBucketState, len(specs))
	for i, spec := range specs {
		tokens := after[i]
		if refused {
			tokens = before[i]
		}
		states[i] = core.RateLimitBucketState{Tokens: tokens, RPS: spec.RPS, Burst: spec.Burst}
	}
	if refused {
		return states, wait
	}
	for key, lb := range locked {
		next := now
		if lb.updatedAt.After(next) {
			next = lb.updatedAt
		}
		rows[key] = referenceRow{tokens: lb.tokens, updatedAt: next, expiresAt: next.Add(lb.idle)}
	}
	return states, 0
}

// w22/129: one call of bex_take_rate_limit_buckets admits and refuses exactly
// what the Go transaction it replaced did, and waits and stores the same, over
// random runs of
// single and multi-bucket takes: refills, charges of 0 to more than a burst,
// a key charged twice in one take, and clocks that step back as another
// replica's can.
func TestPGRateLimitTakeMatchesTheTransactionItReplaced(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-ref-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)
	ctx := context.Background()

	pool := []core.RateLimitBucketSpec{
		{Key: prefix + "caller", RPS: 400.0 / 60.0, Burst: 6, Idle: 10 * time.Minute},
		{Key: prefix + "workspace", RPS: 1.0 / 6.0, Burst: 4, Idle: 10 * time.Minute},
		{Key: prefix + "render-row", RPS: 10.0 / 60.0, Burst: 10},
		{Key: prefix + "Upper", RPS: 3, Burst: 2, Idle: time.Minute},
		// The caller's key with a narrower burst: a take naming both charges
		// one row twice.
		{Key: prefix + "caller", RPS: 400.0 / 60.0, Burst: 3, Idle: 20 * time.Minute},
	}
	charges := []int{0, 1, 1, 1, 1, 2, 3, 50}
	rng := rand.New(rand.NewPCG(129, 1223))
	rows := map[string]referenceRow{}
	now := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)
	admitted, refused := 0, 0
	for step := range 600 {
		switch r := rng.IntN(20); {
		case r < 12:
			now = now.Add(time.Duration(rng.IntN(1_500_000)) * time.Microsecond)
		case r < 14:
			now = now.Add(-time.Duration(rng.IntN(400_000)) * time.Microsecond)
		case r < 15:
			// A prune of one idle row: the next take of it starts full.
			key := pool[rng.IntN(len(pool))].Key
			delete(rows, key)
			if _, err := st.Pool.Exec(ctx, `DELETE FROM rate_limit_buckets WHERE bucket_key = $1`, key); err != nil {
				t.Fatalf("step %d: prune %s: %v", step, key, err)
			}
		}
		specs := make([]core.RateLimitBucketSpec, 1+rng.IntN(3))
		for i := range specs {
			specs[i] = pool[rng.IntN(len(pool))]
		}
		n := charges[rng.IntN(len(charges))]

		wantStates, wantWait := referenceTake(rows, now, n, specs)
		gotStates, gotWait, err := st.TakeRateLimitBuckets(ctx, now, n, specs)
		if err != nil {
			t.Fatalf("step %d: take: %v", step, err)
		}
		if (gotWait == 0) != (wantWait == 0) || (gotWait-wantWait).Abs() > time.Microsecond {
			t.Fatalf("step %d: take %d of %v at %v: wait %v, want %v", step, n, specs, now, gotWait, wantWait)
		}
		for i := range specs {
			got, want := gotStates[i], wantStates[i]
			if got.RPS != want.RPS || got.Burst != want.Burst || math.Abs(got.Tokens-want.Tokens) > 1e-9 {
				t.Fatalf("step %d: take %d of %v at %v: state %d = %+v, want %+v", step, n, specs, now, i, got, want)
			}
		}
		if wantWait == 0 {
			admitted++
		} else {
			refused++
		}

		stored := map[string]referenceRow{}
		got, err := st.Pool.Query(ctx, `SELECT bucket_key, tokens, updated_at, expires_at FROM rate_limit_buckets WHERE bucket_key LIKE $1`, prefix+"%")
		if err != nil {
			t.Fatalf("step %d: read rows: %v", step, err)
		}
		for got.Next() {
			var key string
			var row referenceRow
			if err := got.Scan(&key, &row.tokens, &row.updatedAt, &row.expiresAt); err != nil {
				t.Fatalf("step %d: scan row: %v", step, err)
			}
			stored[key] = row
		}
		if err := got.Err(); err != nil {
			t.Fatalf("step %d: rows: %v", step, err)
		}
		if len(stored) != len(rows) {
			t.Fatalf("step %d: %d rows stored, want %d", step, len(stored), len(rows))
		}
		for key, want := range rows {
			row := stored[key]
			if math.Abs(row.tokens-want.tokens) > 1e-9 || !row.updatedAt.Equal(want.updatedAt) || !row.expiresAt.Equal(want.expiresAt) {
				t.Fatalf("step %d: row %s = %+v, want %+v", step, key, row, want)
			}
		}
	}
	if admitted < 100 || refused < 100 {
		t.Fatalf("the run admitted %d takes and refused %d; want at least 100 of each", admitted, refused)
	}
}

// A refused take writes nothing, as the rolled-back transaction did: not even
// the row of a bucket it found missing.
func TestPGRateLimitRefusedTakeCreatesNoRow(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-norow-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)

	spent := core.RateLimitBucketSpec{Key: prefix + "spent", RPS: 1.0 / 60.0, Burst: 1, Idle: time.Minute}
	fresh := core.RateLimitBucketSpec{Key: prefix + "fresh", RPS: 1, Burst: 5, Idle: time.Minute}
	if _, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{spent}); err != nil || wait != 0 {
		t.Fatalf("spend the narrow bucket: wait=%v err=%v", wait, err)
	}
	states, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{fresh, spent})
	if err != nil {
		t.Fatalf("take: %v", err)
	}
	if wait != time.Minute || states[0].Tokens != 5 || states[1].Tokens != 0 {
		t.Fatalf("take = %+v, wait %v; want a refusal for 1m0s reporting 5 and 0 tokens", states, wait)
	}
	var rows int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*) FROM rate_limit_buckets WHERE bucket_key = $1`, fresh.Key).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 0 {
		t.Fatalf("the refused take left %d rows for the bucket it found missing, want 0", rows)
	}
}

// A refill that floating point leaves a hair under a whole token still pays
// for one: 49 seconds at 1/49 token a second sums to 0.9999999999999999.
func TestPGRateLimitRefillAHairUnderATokenPays(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-hair-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)

	spec := core.RateLimitBucketSpec{Key: prefix + "slow", RPS: 1.0 / 49.0, Burst: 1, Idle: time.Hour}
	if _, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{spec}); err != nil || wait != 0 {
		t.Fatalf("first take: wait=%v err=%v", wait, err)
	}
	if refill := 49 * spec.RPS; refill >= 1 {
		t.Fatalf("49 * 1/49 = %v; the test needs it under 1", refill)
	}
	if _, wait, err := st.TakeRateLimitBuckets(ctx, now.Add(49*time.Second), 1, []core.RateLimitBucketSpec{spec}); err != nil || wait != 0 {
		t.Fatalf("take 49s later: wait=%v err=%v, want admitted", wait, err)
	}
}

// Under concurrency every take pays all of its buckets or none of them: two
// callers race for their shared workspace's tokens, and the workspace admits
// exactly its burst while each refused take leaves its caller's bucket
// untouched.
func TestPGRateLimitConcurrentCallersShareAWorkspaceAllOrNothing(t *testing.T) {
	st := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-share-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, st, prefix)
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)

	const perCaller = 15
	callers := []core.RateLimitBucketSpec{
		{Key: prefix + "caller:a", RPS: 1.0 / 60.0, Burst: perCaller, Idle: time.Minute},
		{Key: prefix + "caller:b", RPS: 1.0 / 60.0, Burst: perCaller, Idle: time.Minute},
	}
	workspace := core.RateLimitBucketSpec{Key: prefix + "workspace", RPS: 1.0 / 60.0, Burst: 12, Idle: time.Minute}

	var admittedA, admittedB, refusals atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, 2*perCaller)
	for i := range 2 * perCaller {
		wg.Add(1)
		go func() {
			defer wg.Done()
			caller := callers[i%2]
			<-start
			states, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, []core.RateLimitBucketSpec{caller, workspace})
			switch {
			case err != nil:
				errs <- err
			case wait == 0 && i%2 == 0:
				admittedA.Add(1)
			case wait == 0:
				admittedB.Add(1)
			default:
				refusals.Add(1)
				if wait != time.Minute || states[1].Tokens != 0 {
					errs <- fmt.Errorf("refusal: wait %v, workspace tokens %v; want 1m0s and 0", wait, states[1].Tokens)
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := admittedA.Load() + admittedB.Load(); got != int64(workspace.Burst) {
		t.Fatalf("admitted %d takes, want the workspace's burst of %d", got, workspace.Burst)
	}
	if got := refusals.Load(); got != 2*perCaller-int64(workspace.Burst) {
		t.Fatalf("refused %d takes, want %d", got, 2*perCaller-workspace.Burst)
	}
	for i, admitted := range []int64{admittedA.Load(), admittedB.Load()} {
		peek, err := st.PeekRateLimitBucket(ctx, now, callers[i])
		if err != nil {
			t.Fatalf("peek caller %d: %v", i, err)
		}
		if want := float64(int64(callers[i].Burst) - admitted); peek.Tokens != want {
			t.Fatalf("caller %d has %v tokens after %d admitted takes, want %v", i, peek.Tokens, admitted, want)
		}
	}
	peek, err := st.PeekRateLimitBucket(ctx, now, workspace)
	if err != nil {
		t.Fatalf("peek workspace: %v", err)
	}
	if peek.Tokens != 0 {
		t.Fatalf("workspace has %v tokens, want 0", peek.Tokens)
	}
}

// w22/129: a Metrics page sends its burst of 15 requests at once, all from one
// user in one workspace, so every take locks the same two rows. Behind a
// network whose round trip is rtt, a take that held a row across a round trip
// would make the takes end one hold after another; holding the rows only
// inside Postgres, they end together. So the test counts the waves the ends
// come in, a new one after a gap of half a round trip: one, or a few where a
// busy machine stalled the burst midway, never one per take. A bound on the
// slowest take read a stall of the whole burst as holds (w6/m1172/t005).
func TestPGRateLimitBurstHoldsNoRowAcrossARoundTrip(t *testing.T) {
	direct := newReplayTestStore(t)
	prefix := fmt.Sprintf("rl-burst-%d:", time.Now().UnixNano())
	cleanRateLimitTables(t, direct, prefix)
	ctx := context.Background()

	// Long enough each way that a loaded machine's own delays, tens of
	// milliseconds, do not read as a second round trip.
	const delay = 100 * time.Millisecond
	const rtt = 2 * delay
	const burst = 15
	cfg, err := pgxpool.ParseConfig(os.Getenv("BEX_TEST_DB_URI"))
	if err != nil {
		t.Fatalf("parse BEX_TEST_DB_URI: %v", err)
	}
	upstream := net.JoinHostPort(cfg.ConnConfig.Host, strconv.Itoa(int(cfg.ConnConfig.Port)))
	host, port, err := net.SplitHostPort(startDelayingProxy(t, upstream, delay))
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host, cfg.ConnConfig.Port = host, uint16(p)
	for _, fallback := range cfg.ConnConfig.Fallbacks {
		fallback.Host, fallback.Port = host, uint16(p)
	}
	cfg.MaxConns = burst
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool through the proxy: %v", err)
	}
	t.Cleanup(pool.Close)
	st := NewPGStore(pool)

	now := time.Date(2026, 12, 24, 4, 57, 7, 0, time.UTC)
	takeAll := func(specs func(i int) []core.RateLimitBucketSpec) (took []time.Duration, ended []time.Time) {
		took, ended = make([]time.Duration, burst), make([]time.Time, burst)
		errs := make(chan error, burst)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range burst {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				began := time.Now()
				_, wait, err := st.TakeRateLimitBuckets(ctx, now, 1, specs(i))
				ended[i] = time.Now()
				took[i] = ended[i].Sub(began)
				if err != nil {
					errs <- err
				} else if wait != 0 {
					errs <- fmt.Errorf("take %d refused, wait %v", i, wait)
				}
			}()
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		return took, ended
	}

	// Open every connection and prepare the take on it, on rows nobody
	// shares, so the burst below spends no round trip on either.
	for range 3 {
		takeAll(func(i int) []core.RateLimitBucketSpec {
			return []core.RateLimitBucketSpec{{Key: fmt.Sprintf("%swarm:%d", prefix, i), RPS: 1, Burst: 100}}
		})
	}

	caller := core.RateLimitBucketSpec{Key: prefix + "general:caller:id:qa", RPS: 400.0 / 60.0, Burst: 400, Idle: 10 * time.Minute}
	workspace := core.RateLimitBucketSpec{Key: prefix + "general:workspace:workspace:tea-qa", RPS: 400.0 / 60.0, Burst: 400, Idle: 10 * time.Minute}
	took, ended := takeAll(func(int) []core.RateLimitBucketSpec {
		return []core.RateLimitBucketSpec{caller, workspace}
	})
	t.Logf("the burst's takes returned after %v", took)
	slices.SortFunc(ended, time.Time.Compare)
	waves := 1
	for i := 1; i < len(ended); i++ {
		if ended[i].Sub(ended[i-1]) >= rtt/2 {
			waves++
		}
	}
	if waves > burst/3 {
		t.Fatalf("the burst's %d takes ended in %d waves, each over half a round trip of %v after the last; want at most %d: %v",
			burst, waves, rtt, burst/3, took)
	}
	peek, err := st.PeekRateLimitBucket(ctx, now, workspace)
	if err != nil {
		t.Fatalf("peek workspace: %v", err)
	}
	if peek.Tokens != float64(workspace.Burst-burst) {
		t.Fatalf("workspace has %v tokens after the burst, want %d", peek.Tokens, workspace.Burst-burst)
	}
}

// startDelayingProxy forwards each connection to upstream and holds every
// chunk it reads, either way, for delay before writing it on: a network whose
// round trip is twice delay. It returns its address.
func startDelayingProxy(t *testing.T, upstream string, delay time.Duration) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("proxy listen: %v", err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	go func() {
		for {
			client, err := ln.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", upstream)
			if err != nil {
				_ = client.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, client, server)
			mu.Unlock()
			go forwardDelayed(server, client, delay)
			go forwardDelayed(client, server, delay)
		}
	}()
	return ln.Addr().String()
}

func forwardDelayed(dst, src net.Conn, delay time.Duration) {
	type chunk struct {
		due  time.Time
		data []byte
	}
	chunks := make(chan chunk, 1024)
	go func() {
		defer close(chunks)
		for {
			buf := make([]byte, 64<<10)
			n, err := src.Read(buf)
			if n > 0 {
				chunks <- chunk{due: time.Now().Add(delay), data: buf[:n]}
			}
			if err != nil {
				return
			}
		}
	}()
	for c := range chunks {
		time.Sleep(time.Until(c.due))
		if _, err := dst.Write(c.data); err != nil {
			break
		}
	}
	_ = dst.Close()
	_ = src.Close()
}
