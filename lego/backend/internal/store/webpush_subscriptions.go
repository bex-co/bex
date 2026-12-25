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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	MaxActiveWebPushBrowsersPerSubject   = 10
	MaxActiveWebPushBrowsersPerWorkspace = 1000
)

var (
	ErrWebPushSubjectLimit   = fmt.Errorf("member has the maximum number of active web-push browsers: %w", ErrConflict)
	ErrWebPushWorkspaceLimit = fmt.Errorf("workspace has the maximum number of active web-push browsers: %w", ErrConflict)
)

// WebPushSubscription is one browser PushSubscription. Endpoint, keys, and
// digest are internal delivery capabilities and are omitted from JSON, and so
// is SessionID, the Kratos session the browser registered under ("" for a
// caller without one).
type WebPushSubscription struct {
	TenantID         string     `json:"tenantId"`
	Subject          string     `json:"subject"`
	BrowserID        string     `json:"browserId"`
	Endpoint         string     `json:"-"`
	P256dh           string     `json:"-"`
	Auth             string     `json:"-"`
	EndpointDigest   string     `json:"-"`
	SessionID        string     `json:"-"`
	PreferenceID     string     `json:"preferenceRef,omitempty"`
	RevokedAt        *time.Time `json:"-"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	LastRegisteredAt time.Time  `json:"lastRegisteredAt"`
}

// WebPushSession is the Kratos session a browser registered under, and the
// expiry Kratos last gave for it: the Unix epoch until it has been asked.
type WebPushSession struct {
	ID        string
	ExpiresAt time.Time
}

// UpsertWebPushSubscription registers one browser in one workspace. A browser
// has one endpoint, which serves every workspace its member registers it in.
// It never serves two members: registering it revokes any other's, in every
// workspace. The digest lock orders registrations of one endpoint, because no
// index can hold that rule.
//
// created_at starts the stretch the browser may be alerted for: registering a
// revoked browser again (a sign-in after a sign-out) restarts it, so nothing
// from the time between is shown, and refreshing an active one keeps it.
func (s *PGStore) UpsertWebPushSubscription(ctx context.Context, sub WebPushSubscription) (WebPushSubscription, error) {
	digest := pushTokenDigest("webpush", sub.Endpoint)
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "webpush-workspace:"+sub.TenantID); err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, digest); err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE webpush_subscriptions
		SET revoked_at = now(), updated_at = now()
		WHERE endpoint_digest = $1 AND revoked_at IS NULL
		  AND ROW(subject, browser_id) IS DISTINCT FROM ROW($2, $3)`,
		digest, sub.Subject, sub.BrowserID,
	); err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}

	var subjectCount, workspaceCount int
	var alreadyActive bool
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE subject = $2), count(*),
		       COALESCE(bool_or(subject = $2 AND browser_id = $3), false)
		FROM webpush_subscriptions
		WHERE tenant_id = $1 AND revoked_at IS NULL`,
		sub.TenantID, sub.Subject, sub.BrowserID,
	).Scan(&subjectCount, &workspaceCount, &alreadyActive); err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	if !alreadyActive && subjectCount >= MaxActiveWebPushBrowsersPerSubject {
		return WebPushSubscription{}, ErrWebPushSubjectLimit
	}
	if !alreadyActive && workspaceCount >= MaxActiveWebPushBrowsersPerWorkspace {
		return WebPushSubscription{}, ErrWebPushWorkspaceLimit
	}

	sub.EndpointDigest = digest
	err = tx.QueryRow(ctx, `
		INSERT INTO webpush_subscriptions
			(tenant_id, subject, browser_id, endpoint, p256dh, auth, endpoint_digest, session_id, session_expires_at, preference_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8,
			(SELECT max(session_expires_at) FROM webpush_subscriptions WHERE session_id = $8 AND $8 <> ''),
			(SELECT id FROM notification_settings WHERE tenant_id = $1 AND subject = $2))
		ON CONFLICT (tenant_id, subject, browser_id) DO UPDATE SET
			endpoint = EXCLUDED.endpoint,
			p256dh = EXCLUDED.p256dh,
			auth = EXCLUDED.auth,
			endpoint_digest = EXCLUDED.endpoint_digest,
			session_id = EXCLUDED.session_id,
			session_expires_at = EXCLUDED.session_expires_at,
			session_checked_at = EXCLUDED.session_checked_at,
			preference_id = EXCLUDED.preference_id,
			created_at = CASE WHEN webpush_subscriptions.revoked_at IS NULL
				THEN webpush_subscriptions.created_at ELSE now() END,
			revoked_at = NULL,
			updated_at = now(),
			last_registered_at = now()
		RETURNING COALESCE(preference_id, ''), revoked_at, created_at, updated_at, last_registered_at`,
		sub.TenantID, sub.Subject, sub.BrowserID, sub.Endpoint, sub.P256dh, sub.Auth, digest, sub.SessionID,
	).Scan(&sub.PreferenceID, &sub.RevokedAt, &sub.CreatedAt, &sub.UpdatedAt, &sub.LastRegisteredAt)
	if err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return WebPushSubscription{}, classifyWebPushSubscriptionError(err)
	}
	return sub, nil
}

func (s *PGStore) ListOwnWebPushSubscriptions(ctx context.Context, tenantID, subject string) ([]WebPushSubscription, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT tenant_id, subject, browser_id, COALESCE(preference_id, ''),
		       created_at, updated_at, last_registered_at
		FROM webpush_subscriptions
		WHERE tenant_id = $1 AND subject = $2 AND revoked_at IS NULL
		ORDER BY updated_at DESC, browser_id`, tenantID, subject)
	if err != nil {
		return nil, fmt.Errorf("webpush subscriptions: %w", err)
	}
	defer rows.Close()
	var out []WebPushSubscription
	for rows.Next() {
		var sub WebPushSubscription
		if err := rows.Scan(
			&sub.TenantID, &sub.Subject, &sub.BrowserID, &sub.PreferenceID,
			&sub.CreatedAt, &sub.UpdatedAt, &sub.LastRegisteredAt,
		); err != nil {
			return nil, fmt.Errorf("webpush subscription scan: %w", err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *PGStore) RevokeWebPushSubscription(ctx context.Context, tenantID, subject, browserID string) (bool, error) {
	result, err := s.Pool.Exec(ctx, `
		UPDATE webpush_subscriptions
		SET revoked_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND subject = $2 AND browser_id = $3 AND revoked_at IS NULL`,
		tenantID, subject, browserID)
	if err != nil {
		return false, classifyWebPushSubscriptionError(err)
	}
	return result.RowsAffected() == 1, nil
}

// RevokeWebPushBrowser revokes subject's own browserID in every workspace and
// returns those it was registered in. Keyed by the caller's subject, so it
// never reaches another member's browsers.
func (s *PGStore) RevokeWebPushBrowser(ctx context.Context, subject, browserID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		UPDATE webpush_subscriptions
		SET revoked_at = now(), updated_at = now()
		WHERE subject = $1 AND browser_id = $2 AND revoked_at IS NULL
		RETURNING tenant_id`, subject, browserID)
	if err != nil {
		return nil, classifyWebPushSubscriptionError(err)
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, classifyWebPushSubscriptionError(err)
	}
	return tenants, nil
}

// ClaimWebPushSessions returns up to limit sessions that active browsers are
// registered under and that Kratos was last asked about before askedBefore, the
// longest unasked first, and marks them asked at now. Replicas that claim at
// the same time get different sessions.
func (s *PGStore) ClaimWebPushSessions(ctx context.Context, now, askedBefore time.Time, limit int) ([]WebPushSession, error) {
	rows, err := s.Pool.Query(ctx, `
		WITH due AS (
			SELECT session_id FROM webpush_subscriptions
			WHERE revoked_at IS NULL AND session_id <> '' AND session_checked_at < $2
			GROUP BY session_id
			ORDER BY min(session_checked_at), session_id
			LIMIT $3
		), claimed AS (
			UPDATE webpush_subscriptions w
			SET session_checked_at = $1
			FROM due
			WHERE w.session_id = due.session_id AND w.revoked_at IS NULL AND w.session_checked_at < $2
			RETURNING w.session_id, w.session_expires_at
		)
		SELECT session_id, COALESCE(max(session_expires_at), 'epoch')
		FROM claimed GROUP BY session_id`, now, askedBefore, limit)
	if err != nil {
		return nil, classifyWebPushSubscriptionError(err)
	}
	sessions, err := pgx.CollectRows(rows, pgx.RowToStructByPos[WebPushSession])
	if err != nil {
		return nil, classifyWebPushSubscriptionError(err)
	}
	return sessions, nil
}

// RecordWebPushSession keeps the expiry Kratos gave for a session that was not
// revoked. Once it has expired nothing can revoke it any more, so its browsers
// stay registered under no session and Kratos is not asked about it again.
func (s *PGStore) RecordWebPushSession(ctx context.Context, session WebPushSession, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE webpush_subscriptions
		SET session_expires_at = $2,
		    session_id = CASE WHEN $2 > $3::timestamptz THEN session_id ELSE '' END
		WHERE session_id = $1`, session.ID, session.ExpiresAt, now)
	if err != nil {
		return classifyWebPushSubscriptionError(err)
	}
	return nil
}

// RevokeWebPushSession revokes the browsers registered under a session, in
// every workspace, and closes what was still to be sent to them, so that none
// of it arrives when the person signs in there again. A browser that has
// registered under another session since is left alone. It returns how many
// registrations it revoked.
func (s *PGStore) RevokeWebPushSession(ctx context.Context, sessionID string) (int64, error) {
	if sessionID == "" {
		return 0, fmt.Errorf("webpush session: %w", ErrInvalid)
	}
	var revoked int64
	// 'permanent' is the nearest code push_deliveries_error_code_check allows.
	err := s.Pool.QueryRow(ctx, `
		WITH revoked AS (
			UPDATE webpush_subscriptions
			SET revoked_at = now(), updated_at = now()
			WHERE session_id = $1 AND revoked_at IS NULL
			RETURNING tenant_id, subject, browser_id
		), closed AS (
			UPDATE push_deliveries d
			SET failed_at = now(), last_error_code = 'permanent', claimed_until = NULL
			FROM revoked r
			WHERE d.tenant_id = r.tenant_id AND d.subject = r.subject AND d.device_id = r.browser_id
			  AND d.accepted_at IS NULL AND d.failed_at IS NULL
		)
		SELECT count(*) FROM revoked`, sessionID).Scan(&revoked)
	if err != nil {
		return 0, classifyWebPushSubscriptionError(err)
	}
	return revoked, nil
}

func (s *PGStore) RevokeAllWebPushSubscriptions(ctx context.Context, tenantID, subject string) (int64, error) {
	result, err := s.Pool.Exec(ctx, `
		UPDATE webpush_subscriptions
		SET revoked_at = now(), updated_at = now()
		WHERE tenant_id = $1 AND subject = $2 AND revoked_at IS NULL`, tenantID, subject)
	if err != nil {
		return 0, classifyWebPushSubscriptionError(err)
	}
	return result.RowsAffected(), nil
}

func classifyWebPushSubscriptionError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("webpush subscription: %w", ErrNotFound)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return fmt.Errorf("webpush subscription: %w", ErrConflict)
		case "23503":
			return fmt.Errorf("webpush subscription reference: %w", ErrNotFound)
		case "23514":
			return fmt.Errorf("webpush subscription: %w", ErrInvalid)
		}
	}
	return errors.New("webpush subscription store operation failed")
}
