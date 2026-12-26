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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// gitwebhook_redeliveries.go is the redelivery pass's memory (w37/m1141): the
// failed GitHub App deliveries it has seen, how many redeliveries it asked
// for, and how far back GitHub's delivery list has been read. The pass runs
// on one replica at a time (RunExclusive), so rows are read and written whole.

// The states of a failed delivery.
const (
	// GitWebhookRedeliveryFailed: bex's newest answer was a server error or
	// none, so the pass redelivers it.
	GitWebhookRedeliveryFailed = "failed"
	// GitWebhookRedeliveryAnswered: a later attempt got an answer, a 2xx or a
	// refusal bex chose (4xx).
	GitWebhookRedeliveryAnswered = "answered"
	// GitWebhookRedeliveryExhausted: every redelivery the pass may ask for failed.
	GitWebhookRedeliveryExhausted = "exhausted"
	// GitWebhookRedeliveryRefused: GitHub would not redeliver it.
	GitWebhookRedeliveryRefused = "refused"
	// GitWebhookRedeliverySuperseded: a push its branch has moved past, which a
	// redelivery would deploy over the newer commit.
	GitWebhookRedeliverySuperseded = "superseded"
	// GitWebhookRedeliveryRejected: bex's newest answer was a 4xx, its own
	// refusal, which is never redelivered (w2/m1207). StatusCode is that answer.
	GitWebhookRedeliveryRejected = "rejected"
)

// GitWebhookRedelivery is one failed delivery, keyed by GitHub's guid.
type GitWebhookRedelivery struct {
	GUID  string
	Event string
	// AttemptID, AttemptAt and StatusCode are the newest failed attempt: the
	// one a redelivery names.
	AttemptID  int64
	AttemptAt  time.Time
	StatusCode int
	// FailedAt is when the first failed attempt was made.
	FailedAt time.Time
	Requests int
	// RequestedAttemptAt is AttemptAt of the attempt the last request named,
	// zero before the first: a failed attempt newer than it is that request's
	// outcome.
	RequestedAttemptAt time.Time
	// Ref, After, Owner, Repo and InstallationID are a push's, read from its
	// payload before its first redelivery; Ref is "" until then.
	Ref            string
	After          string
	Owner          string
	Repo           string
	InstallationID int64
	// PayloadFailures counts the passes that could not read a push's payload.
	PayloadFailures int
	State           string
}

// LoadGitWebhookRedeliveries returns how far back the delivery list has been
// read (zero before the first listing) and every failed delivery kept.
func (s *PGStore) LoadGitWebhookRedeliveries(ctx context.Context) (time.Time, []GitWebhookRedelivery, error) {
	var listedTo time.Time
	err := s.Pool.QueryRow(ctx, `SELECT listed_to FROM git_webhook_redelivery_cursor`).Scan(&listedTo)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil, classify("git_webhook_redelivery", err)
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT guid, event, attempt_id, attempt_at, status_code, failed_at, requests,
		       requested_attempt_at, ref, after_sha, owner, repo, installation_id, payload_failures, state
		  FROM git_webhook_redeliveries`)
	if err != nil {
		return time.Time{}, nil, classify("git_webhook_redelivery", err)
	}
	defer rows.Close()
	var out []GitWebhookRedelivery
	for rows.Next() {
		var r GitWebhookRedelivery
		var requested *time.Time
		if err := rows.Scan(&r.GUID, &r.Event, &r.AttemptID, &r.AttemptAt, &r.StatusCode, &r.FailedAt, &r.Requests,
			&requested, &r.Ref, &r.After, &r.Owner, &r.Repo, &r.InstallationID, &r.PayloadFailures, &r.State); err != nil {
			return time.Time{}, nil, classify("git_webhook_redelivery", err)
		}
		r.RequestedAttemptAt = timeOrZero(requested)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, nil, classify("git_webhook_redelivery", err)
	}
	return listedTo, out, nil
}

// SaveGitWebhookRedeliveries writes rows whole, and moves the listing cursor
// to listedTo unless it is zero, in one transaction: the cursor never passes a
// failure that was not stored.
func (s *PGStore) SaveGitWebhookRedeliveries(ctx context.Context, rows []GitWebhookRedelivery, listedTo time.Time) error {
	if len(rows) == 0 && listedTo.IsZero() {
		return nil
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for _, r := range rows {
			if _, err := tx.Exec(ctx, `
				INSERT INTO git_webhook_redeliveries (guid, event, attempt_id, attempt_at, status_code, failed_at,
					requests, requested_attempt_at, ref, after_sha, owner, repo, installation_id, payload_failures, state)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
				ON CONFLICT (guid) DO UPDATE SET
					event = EXCLUDED.event, attempt_id = EXCLUDED.attempt_id, attempt_at = EXCLUDED.attempt_at,
					status_code = EXCLUDED.status_code, failed_at = EXCLUDED.failed_at, requests = EXCLUDED.requests,
					requested_attempt_at = EXCLUDED.requested_attempt_at, ref = EXCLUDED.ref,
					after_sha = EXCLUDED.after_sha, owner = EXCLUDED.owner, repo = EXCLUDED.repo,
					installation_id = EXCLUDED.installation_id, payload_failures = EXCLUDED.payload_failures,
					state = EXCLUDED.state,
					updated_at = clock_timestamp()`,
				core.BoundText(r.GUID, 200), core.BoundText(r.Event, 100), r.AttemptID, r.AttemptAt.UTC(),
				r.StatusCode, r.FailedAt.UTC(), r.Requests, nullTime(r.RequestedAttemptAt.UTC()), core.BoundText(r.Ref, 500),
				core.BoundText(r.After, 100), core.BoundText(r.Owner, 200), core.BoundText(r.Repo, 200),
				r.InstallationID, r.PayloadFailures, r.State); err != nil {
				return err
			}
		}
		if listedTo.IsZero() {
			return nil
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO git_webhook_redelivery_cursor (singleton, listed_to) VALUES (TRUE, $1)
			ON CONFLICT (singleton) DO UPDATE SET listed_to = EXCLUDED.listed_to`, listedTo.UTC())
		return err
	})
	return classify("git_webhook_redelivery", err)
}

// PruneGitWebhookRedeliveries deletes the failed deliveries first seen
// failing before before, and reports how many it deleted.
func (s *PGStore) PruneGitWebhookRedeliveries(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM git_webhook_redeliveries WHERE failed_at < $1`, before.UTC())
	if err != nil {
		return 0, classify("git_webhook_redelivery", err)
	}
	return tag.RowsAffected(), nil
}
