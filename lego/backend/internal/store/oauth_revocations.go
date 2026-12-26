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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// bumpOAuthRevocationsSQL advances one subject's marker for each of an array of
// clients: once for a client named twice, which ON CONFLICT would refuse, and
// always in the same order, so two revocations cannot deadlock. It uses
// clock_timestamp() so that two bumps in one transaction are ordered by wall
// time rather than the transaction start time.
const bumpOAuthRevocationsSQL = `
	INSERT INTO oauth_revocations (subject, client_id, revoked_at)
	SELECT $1, client_id, clock_timestamp()
	FROM (SELECT DISTINCT unnest($2::text[]) AS client_id ORDER BY client_id) AS clients
	ON CONFLICT (subject, client_id) DO UPDATE
	SET revoked_at = GREATEST(oauth_revocations.revoked_at + interval '1 microsecond', clock_timestamp())`

// BumpOAuthRevocation advances the durable invalidation marker shared by every
// bex-api replica.
func (s *PGStore) BumpOAuthRevocation(ctx context.Context, subject, clientID string) error {
	_, err := s.Pool.Exec(ctx, bumpOAuthRevocationsSQL, subject, []string{clientID})
	return err
}

// RevokeOAuthClients ends everything subject let clientIDs do: it advances
// their markers and, for the mobile app, revokes the push registrations of all
// the member's phones in every workspace, which outlive the app's tokens. One
// transaction, so a revocation that reports success did all of it.
func (s *PGStore) RevokeOAuthClients(ctx context.Context, subject string, clientIDs ...string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, bumpOAuthRevocationsSQL, subject, clientIDs); err != nil {
			return err
		}
		if !slices.Contains(clientIDs, core.MobileClientID) {
			return nil
		}
		_, err := tx.Exec(ctx, `
			UPDATE device_push_subscriptions
			SET revoked_at = now(), updated_at = now()
			WHERE subject = $1 AND revoked_at IS NULL`, subject)
		return err
	})
}

// OAuthRevokedAt returns the latest shared invalidation marker for one OAuth
// consent chain. Missing rows are the normal never-revoked state.
func (s *PGStore) OAuthRevokedAt(ctx context.Context, subject, clientID string) (time.Time, bool, error) {
	var at time.Time
	err := s.Pool.QueryRow(ctx,
		`SELECT revoked_at FROM oauth_revocations WHERE subject = $1 AND client_id = $2`,
		subject, clientID,
	).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return at, err == nil, err
}
