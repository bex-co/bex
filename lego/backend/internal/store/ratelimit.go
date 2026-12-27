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
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const (
	defaultRateLimitBucketIdle = 10 * time.Minute
	rateLimitFloatEpsilon      = 1e-9
)

// Compile-time check that *PGStore satisfies core.RateLimitStore.
var _ core.RateLimitStore = (*PGStore)(nil)

func refillRateLimitTokens(tokens float64, updatedAt, now time.Time, spec core.RateLimitBucketSpec) float64 {
	elapsed := now.Sub(updatedAt).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	refilled := tokens + elapsed*spec.RPS
	maxTokens := float64(spec.Burst)
	if refilled > maxTokens {
		return maxTokens
	}
	return refilled
}

func bucketIdle(spec core.RateLimitBucketSpec) time.Duration {
	if spec.Idle > 0 {
		return spec.Idle
	}
	return defaultRateLimitBucketIdle
}

func durationForDeficit(deficit, rps float64) time.Duration {
	if deficit <= 0 {
		return 0
	}
	if rps <= 0 {
		return time.Second
	}
	d := time.Duration((deficit / rps) * float64(time.Second))
	if d <= 0 {
		return time.Nanosecond
	}
	return d
}

// TakeRateLimitBuckets atomically refills and charges every spec, or none: if
// any bucket cannot supply min(n, burst) tokens, nothing is written, and wait
// reports how long until the tightest failing bucket can serve the request.
//
// It is one call of bex_take_rate_limit_buckets (migration 0449), which locks
// the rows in sorted bucket_key order, charges them and releases them inside
// Postgres, in one round trip that commits without waiting for its WAL flush:
// every request of a page's burst takes the same user's and workspace's rows,
// so no row may stay locked across a client round trip (w22/129).
func (s *PGStore) TakeRateLimitBuckets(ctx context.Context, now time.Time, n int, specs []core.RateLimitBucketSpec) ([]core.RateLimitBucketState, time.Duration, error) {
	if len(specs) == 0 {
		return nil, 0, nil
	}
	keys := make([]string, len(specs))
	rates := make([]float64, len(specs))
	bursts := make([]int, len(specs))
	needs := make([]int, len(specs))
	idles := make([]int64, len(specs))
	for i, spec := range specs {
		keys[i] = spec.Key
		rates[i] = spec.RPS
		bursts[i] = spec.Burst
		if n > 0 {
			needs[i] = min(n, spec.Burst)
		}
		idles[i] = bucketIdle(spec).Microseconds()
	}

	var before, after []float64
	var admitted bool
	if err := s.Pool.QueryRow(ctx, `
		SELECT tokens_before, tokens_after, admitted
		FROM bex_take_rate_limit_buckets($1, $2, $3, $4, $5, $6)`,
		keys, rates, bursts, needs, idles, now).Scan(&before, &after, &admitted); err != nil {
		return nil, 0, err
	}
	if len(before) != len(specs) || len(after) != len(specs) {
		return nil, 0, fmt.Errorf("bex_take_rate_limit_buckets: %d and %d states for %d buckets", len(before), len(after), len(specs))
	}

	states := make([]core.RateLimitBucketState, len(specs))
	var wait time.Duration
	for i, spec := range specs {
		tokens := after[i]
		if !admitted {
			tokens = before[i]
			if before[i]+rateLimitFloatEpsilon < float64(needs[i]) {
				wait = max(wait, durationForDeficit(float64(needs[i])-before[i], spec.RPS))
			}
		}
		states[i] = core.RateLimitBucketState{Tokens: tokens, RPS: spec.RPS, Burst: spec.Burst}
	}
	if !admitted {
		// A refusal always waits: the call wrote nothing for this request.
		wait = max(wait, time.Nanosecond)
	}
	return states, wait, nil
}

// RefundRateLimitBuckets atomically returns n tokens (capped at each bucket's
// burst) in sorted key order. Missing rows are already full and skipped.
func (s *PGStore) RefundRateLimitBuckets(ctx context.Context, now time.Time, n int, specs []core.RateLimitBucketSpec) error {
	if n <= 0 || len(specs) == 0 {
		return nil
	}
	order := sortedSpecIndices(specs)

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, idx := range order {
		spec := specs[idx]
		var storedTokens float64
		var storedUpdatedAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT tokens, updated_at
			FROM rate_limit_buckets
			WHERE bucket_key = $1
			FOR UPDATE`, spec.Key).Scan(&storedTokens, &storedUpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		refilled := refillRateLimitTokens(storedTokens, storedUpdatedAt, now, spec)
		newTokens := min(float64(spec.Burst), refilled+float64(n))
		nextUpdated := now
		if storedUpdatedAt.After(nextUpdated) {
			nextUpdated = storedUpdatedAt
		}
		if _, err := tx.Exec(ctx, `
			UPDATE rate_limit_buckets
			SET tokens = $2, updated_at = $3, expires_at = GREATEST(expires_at, $4)
			WHERE bucket_key = $1`,
			spec.Key, newTokens, nextUpdated, nextUpdated.Add(bucketIdle(spec))); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// PeekRateLimitBucket returns a bucket's refilled state at now without
// deducting tokens or creating a row.
func (s *PGStore) PeekRateLimitBucket(ctx context.Context, now time.Time, spec core.RateLimitBucketSpec) (core.RateLimitBucketState, error) {
	var storedTokens float64
	var storedUpdatedAt time.Time
	err := s.Pool.QueryRow(ctx, `
		SELECT tokens, updated_at
		FROM rate_limit_buckets
		WHERE bucket_key = $1`, spec.Key).Scan(&storedTokens, &storedUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.RateLimitBucketState{
			Tokens: float64(spec.Burst),
			RPS:    spec.RPS,
			Burst:  spec.Burst,
		}, nil
	}
	if err != nil {
		return core.RateLimitBucketState{}, err
	}
	return core.RateLimitBucketState{
		Tokens: refillRateLimitTokens(storedTokens, storedUpdatedAt, now, spec),
		RPS:    spec.RPS,
		Burst:  spec.Burst,
	}, nil
}

// PruneRateLimitBuckets deletes idle token-bucket rows whose expires_at has
// passed, returning the number of deleted rows.
func (s *PGStore) PruneRateLimitBuckets(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM rate_limit_buckets WHERE expires_at < $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func sortedSpecIndices(specs []core.RateLimitBucketSpec) []int {
	order := make([]int, len(specs))
	for i := range specs {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case specs[a].Key < specs[b].Key:
			return -1
		case specs[a].Key > specs[b].Key:
			return 1
		default:
			return 0
		}
	})
	return order
}

var _ core.StreamLeaseStore = (*PGStore)(nil)

// AcquireStreamLease atomically reclaims expired leases, enforces the caps of
// lease's kind across all bex-api replicas (a subject's when it has one, a
// workspace's when it has one), and records lease expiring at now + ttl.
//
// The table and the lock keep the names they had when the log tail was their
// only kind, so a replica that predates kinds takes the same lock, and its
// rows (the column's default) stay the log tail's.
func (s *PGStore) AcquireStreamLease(ctx context.Context, lease core.StreamLease, now time.Time, ttl time.Duration, caps core.StreamCaps) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "log-subscription-slots"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM log_subscription_slots WHERE expires_at <= $1`, now); err != nil {
		return err
	}
	var globalCount, subjectCount, workspaceCount int64
	if err := tx.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE $2 <> '' AND subject = $2),
			COUNT(*) FILTER (WHERE $3 <> '' AND workspace = $3)
		FROM log_subscription_slots
		WHERE kind = $1`, lease.Kind, lease.Subject, lease.Workspace).Scan(&globalCount, &subjectCount, &workspaceCount); err != nil {
		return err
	}
	if caps.Max > 0 && globalCount >= caps.Max {
		return core.ErrStreamLimit
	}
	if caps.PerSubject > 0 && lease.Subject != "" && subjectCount >= int64(caps.PerSubject) {
		return core.ErrStreamLimit
	}
	if caps.PerWorkspace > 0 && lease.Workspace != "" && workspaceCount >= int64(caps.PerWorkspace) {
		return core.ErrStreamLimit
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO log_subscription_slots (slot_id, kind, subject, workspace, expires_at)
		VALUES ($1, $2, $3, $4, $5)`,
		lease.ID, lease.Kind, lease.Subject, lease.Workspace, now.Add(ttl)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RenewStreamLease extends an active stream lease.
func (s *PGStore) RenewStreamLease(ctx context.Context, id string, expiresAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE log_subscription_slots
		SET expires_at = $2
		WHERE slot_id = $1`, id, expiresAt)
	return err
}

// ReleaseStreamLease deletes a stream lease as soon as its stream closes.
func (s *PGStore) ReleaseStreamLease(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM log_subscription_slots WHERE slot_id = $1`, id)
	return err
}
