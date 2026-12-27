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
	"time"
)

// NotificationSlackConnection is a workspace's Slack notification destination
// (w6/m1034): who it posts to. The incoming-webhook URL is never stored here;
// it lives in OpenBao and is never read back.
type NotificationSlackConnection struct {
	WorkspaceID string
	TeamID      string
	TeamName    string
	ChannelID   string
	ChannelName string
	CreatedBy   string
	CreatedAt   time.Time
	// BrokenAt is set when Slack refused a post, so the page offers Reconnect.
	BrokenAt *time.Time
}

// GetNotificationSlackConnection returns the workspace's connection, or
// ErrNotFound when it has none.
func (s *PGStore) GetNotificationSlackConnection(ctx context.Context, workspaceID string) (NotificationSlackConnection, error) {
	c := NotificationSlackConnection{WorkspaceID: workspaceID}
	err := s.Pool.QueryRow(ctx, `
		SELECT team_id, team_name, channel_id, channel_name, created_by, created_at, broken_at
		FROM notification_slack_connections WHERE workspace_id = $1`, workspaceID,
	).Scan(&c.TeamID, &c.TeamName, &c.ChannelID, &c.ChannelName, &c.CreatedBy, &c.CreatedAt, &c.BrokenAt)
	if err != nil {
		return NotificationSlackConnection{}, classify("slack connection", err)
	}
	return c, nil
}

// UpsertNotificationSlackConnection records a connection; reconnecting
// replaces the row and clears broken_at.
func (s *PGStore) UpsertNotificationSlackConnection(ctx context.Context, c NotificationSlackConnection) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO notification_slack_connections
			(workspace_id, team_id, team_name, channel_id, channel_name, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (workspace_id) DO UPDATE
			SET team_id = $2, team_name = $3, channel_id = $4, channel_name = $5,
			    created_by = $6, created_at = now(), broken_at = NULL`,
		c.WorkspaceID, c.TeamID, storable(c.TeamName), c.ChannelID, storable(c.ChannelName), c.CreatedBy)
	if err != nil {
		return classify("slack connection", err)
	}
	return nil
}

// DeleteNotificationSlackConnection removes the connection and reports
// whether there was one.
func (s *PGStore) DeleteNotificationSlackConnection(ctx context.Context, workspaceID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM notification_slack_connections WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return false, classify("slack connection", err)
	}
	return tag.RowsAffected() > 0, nil
}

// SlackConnectTransaction is one in-flight Connect Slack attempt: who started
// it, for which workspace, and until when. The signed state names it and
// authorizes nothing by itself.
type SlackConnectTransaction struct {
	Nonce     string
	TenantID  string
	Subject   string
	ExpiresAt time.Time
}

// CreateSlackConnectTransaction records an attempt, pruning expired rows.
func (s *PGStore) CreateSlackConnectTransaction(ctx context.Context, t SlackConnectTransaction) error {
	if _, err := s.Pool.Exec(ctx, `DELETE FROM slack_connect_transactions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO slack_connect_transactions (nonce, tenant_id, subject, expires_at) VALUES ($1, $2, $3, $4)`,
		t.Nonce, t.TenantID, t.Subject, t.ExpiresAt)
	if err != nil {
		return classify("slack connect transaction", err)
	}
	return nil
}

// ConsumeSlackConnectTransaction atomically claims an unexpired attempt. A
// replayed, expired or unknown nonce is ErrNotFound, indistinguishably.
func (s *PGStore) ConsumeSlackConnectTransaction(ctx context.Context, nonce string) (SlackConnectTransaction, error) {
	var t SlackConnectTransaction
	err := s.Pool.QueryRow(ctx,
		`DELETE FROM slack_connect_transactions WHERE nonce = $1 AND expires_at > now()
		  RETURNING nonce, tenant_id, subject, expires_at`, nonce,
	).Scan(&t.Nonce, &t.TenantID, &t.Subject, &t.ExpiresAt)
	if err != nil {
		return SlackConnectTransaction{}, classify("slack connect transaction", err)
	}
	return t, nil
}
