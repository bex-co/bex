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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// gitwebhook_deliveries.go is the durable queue between the git webhook's 202
// and the processing of the delivery (w3/m248). The handler stores a verified
// delivery and answers at once; a worker claims it under a lease, runs it and
// deletes it, or schedules a retry. Replay protection is not here: the worker
// still claims each workspace's signed body in git_webhook_replays.

// ErrGitWebhookDeliveryLost reports that a worker's claim on a delivery is no
// longer current: its lease expired and another worker claimed it, or the row
// was already settled. The caller drops its result.
var ErrGitWebhookDeliveryLost = errors.New("git webhook delivery claim lost")

// GitWebhookDelivery is one verified git-webhook delivery waiting in, or
// claimed from, the queue.
type GitWebhookDelivery struct {
	ID string
	// KeyClass is the secret the signature verified against:
	// GitWebhookReplayKeyManual or GitWebhookReplayKeyGitHub.
	KeyClass string
	// Event is the X-GitHub-Event header ("" for a host that sends none).
	Event string
	// DeliveryKey is the delivery's identity for fact idempotency: GitHub's
	// X-GitHub-Delivery, or a body digest.
	DeliveryKey string
	// OrderingKey names the repository: deliveries sharing it are processed one
	// at a time, oldest first.
	OrderingKey string
	// Body is the signed body: nil from a claim that left it in the store
	// (GitWebhookDeliveryBody reads it), as it does a body over its
	// maxInlineBody.
	Body []byte
	// BodyBytes is the body's length, read by a claim.
	BodyBytes int64
	// Attempts counts claims, the current one included.
	Attempts        int
	ClaimGeneration int64
	CreatedAt       time.Time
}

func gitWebhookDeliveryDigest(d GitWebhookDelivery) string {
	h := sha256.New()
	_, _ = h.Write([]byte(d.KeyClass))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(d.Event))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(d.Body)
	return hex.EncodeToString(h.Sum(nil))
}

// EnqueueGitWebhookDelivery stores a verified delivery for the worker. A
// delivery whose exact bytes already wait under the same key class and event
// is stored once.
func (s *PGStore) EnqueueGitWebhookDelivery(ctx context.Context, d GitWebhookDelivery) error {
	if d.KeyClass != GitWebhookReplayKeyManual && d.KeyClass != GitWebhookReplayKeyGitHub {
		return fmt.Errorf("%w: git webhook delivery key class %q", ErrInvalid, d.KeyClass)
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO git_webhook_deliveries (id, key_class, event, delivery_key, ordering_key, digest, body)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (digest) WHERE state = 'pending' DO NOTHING`,
		ids.New(ids.GitWebhookDelivery), d.KeyClass, core.BoundText(d.Event, 100),
		core.BoundText(d.DeliveryKey, 200), core.BoundText(d.OrderingKey, 500),
		gitWebhookDeliveryDigest(d), d.Body)
	return classify("git_webhook_delivery", err)
}

// ClaimGitWebhookDeliveries leases up to limit deliveries that are due. Only the
// oldest waiting delivery of each repository is eligible, so a repository's
// deliveries run in order even across retries; a delivery whose lease is older
// than lease is reclaimed, after a crashed worker. Each claim advances the
// delivery's attempts and claim generation. A body over maxInlineBody bytes
// stays in the store, so the caller can make room for it first.
func (s *PGStore) ClaimGitWebhookDeliveries(ctx context.Context, limit int, lease time.Duration, maxInlineBody int64) ([]GitWebhookDelivery, error) {
	if limit <= 0 {
		limit = 1
	}
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	rows, err := s.Pool.Query(ctx, `
		WITH due AS (
			SELECT i.id FROM git_webhook_deliveries i
			WHERE i.state = 'pending' AND i.next_attempt_at <= clock_timestamp()
			  AND (i.claimed_at IS NULL OR i.claimed_at < clock_timestamp() - $2::double precision * interval '1 second')
			  AND NOT EXISTS (
				SELECT 1 FROM git_webhook_deliveries o
				WHERE o.state = 'pending' AND o.ordering_key = i.ordering_key
				  AND (o.created_at, o.id) < (i.created_at, i.id))
			ORDER BY i.created_at, i.id
			LIMIT $1
			FOR UPDATE OF i SKIP LOCKED
		)
		UPDATE git_webhook_deliveries d
		   SET claimed_at = clock_timestamp(), attempts = d.attempts + 1,
		       claim_generation = d.claim_generation + 1
		  FROM due WHERE d.id = due.id
		RETURNING d.id, d.key_class, d.event, d.delivery_key, d.ordering_key,
		          CASE WHEN octet_length(d.body) <= $3 THEN d.body END, octet_length(d.body),
		          d.attempts, d.claim_generation, d.created_at`,
		limit, lease.Seconds(), maxInlineBody)
	if err != nil {
		return nil, classify("git_webhook_delivery", err)
	}
	defer rows.Close()
	var out []GitWebhookDelivery
	for rows.Next() {
		var d GitWebhookDelivery
		if err := rows.Scan(&d.ID, &d.KeyClass, &d.Event, &d.DeliveryKey, &d.OrderingKey, &d.Body, &d.BodyBytes,
			&d.Attempts, &d.ClaimGeneration, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, classify("git_webhook_delivery", err)
	}
	// RETURNING keeps no order; process oldest first.
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GitWebhookDeliveryBody reads the body of a delivery its caller claimed. It
// reports ErrGitWebhookDeliveryLost when generation is no longer the current
// claim.
func (s *PGStore) GitWebhookDeliveryBody(ctx context.Context, id string, generation int64) ([]byte, error) {
	var body []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT body FROM git_webhook_deliveries
		WHERE id = $1 AND claim_generation = $2 AND state = 'pending'`, id, generation).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrGitWebhookDeliveryLost
	}
	if err != nil {
		return nil, classify("git_webhook_delivery", err)
	}
	return body, nil
}

// CompleteGitWebhookDelivery removes a processed delivery. It reports
// ErrGitWebhookDeliveryLost when generation is no longer the current claim.
func (s *PGStore) CompleteGitWebhookDelivery(ctx context.Context, id string, generation int64) error {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM git_webhook_deliveries
		WHERE id = $1 AND claim_generation = $2 AND state = 'pending'`, id, generation)
	if err != nil {
		return classify("git_webhook_delivery", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGitWebhookDeliveryLost
	}
	return nil
}

// RetryGitWebhookDelivery releases a claimed delivery to be claimed again at
// at, recording why the attempt failed.
func (s *PGStore) RetryGitWebhookDelivery(ctx context.Context, id string, generation int64, at time.Time, reason string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE git_webhook_deliveries
		   SET claimed_at = NULL, next_attempt_at = $3, last_error = $4
		 WHERE id = $1 AND claim_generation = $2 AND state = 'pending'`,
		id, generation, at.UTC(), core.BoundText(reason, 500))
	if err != nil {
		return classify("git_webhook_delivery", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGitWebhookDeliveryLost
	}
	return nil
}

// FailGitWebhookDelivery gives up on a claimed delivery. It stays, with its
// reason, until PruneGitWebhookDeliveries, and no longer holds back the
// repository's later deliveries or a redelivery of the same bytes.
func (s *PGStore) FailGitWebhookDelivery(ctx context.Context, id string, generation int64, reason string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE git_webhook_deliveries
		   SET state = 'failed', claimed_at = NULL, failed_at = clock_timestamp(), last_error = $3
		 WHERE id = $1 AND claim_generation = $2 AND state = 'pending'`,
		id, generation, core.BoundText(reason, 500))
	if err != nil {
		return classify("git_webhook_delivery", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGitWebhookDeliveryLost
	}
	return nil
}

// PruneGitWebhookDeliveries deletes the failed deliveries that failed before
// before, and reports how many it deleted.
func (s *PGStore) PruneGitWebhookDeliveries(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM git_webhook_deliveries WHERE state = 'failed' AND failed_at < $1`, before.UTC())
	if err != nil {
		return 0, classify("git_webhook_delivery", err)
	}
	return tag.RowsAffected(), nil
}
