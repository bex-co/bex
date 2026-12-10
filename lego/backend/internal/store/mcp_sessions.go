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
)

// MCPSessionTTL is how long an MCP session's selected workspace lives after it
// was last set or read: Render's sessionTTL (render-mcp-server
// pkg/session/redis.go, #287), which slides on each read.
const MCPSessionTTL = 24 * time.Hour

// MCPSessionWorkspace returns the workspace subject selected in MCP session
// sessionID, "" when it selected none or the selection expired, and slides the
// selection's expiry to now + MCPSessionTTL.
func (s *PGStore) MCPSessionWorkspace(ctx context.Context, sessionID, subject string, now time.Time) (string, error) {
	var workspace string
	err := s.Pool.QueryRow(ctx, `
		UPDATE mcp_session_workspaces SET expires_at = $4
		WHERE session_id = $1 AND subject = $2 AND expires_at > $3
		RETURNING workspace_id`,
		sessionID, subject, now, now.Add(MCPSessionTTL),
	).Scan(&workspace)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", classify("mcp session workspace", err)
	}
	return workspace, nil
}

// SetMCPSessionWorkspace stores workspaceID as the workspace subject selected
// in MCP session sessionID, until now + MCPSessionTTL. Every expired selection
// is deleted first: nothing reads one again.
func (s *PGStore) SetMCPSessionWorkspace(ctx context.Context, sessionID, subject, workspaceID string, now time.Time) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM mcp_session_workspaces WHERE expires_at <= $1`, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO mcp_session_workspaces (session_id, subject, workspace_id, expires_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (session_id, subject) DO UPDATE
				SET workspace_id = EXCLUDED.workspace_id, expires_at = EXCLUDED.expires_at`,
			sessionID, subject, workspaceID, now.Add(MCPSessionTTL))
		return err
	})
	if err != nil {
		return classify("mcp session workspace", err)
	}
	return nil
}
