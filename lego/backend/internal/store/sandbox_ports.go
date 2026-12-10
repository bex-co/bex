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

	"github.com/jackc/pgx/v5"
)

// ExposedSandboxPort is the one read the sandbox-ports edge makes to resolve a
// public host (w22/m937): whose sandbox port it is, and whether an operator
// holds the sandbox's or its workspace's public URLs (w22/m938).
type ExposedSandboxPort struct {
	Workspace string
	Held      bool
}

// ExposedSandboxPort reads one exposed port and its hold in one round trip.
// ErrNotFound when the port is not exposed, which is every port until
// w22/m939's verbs write the set.
func (s *PGStore) ExposedSandboxPort(ctx context.Context, sandboxID string, port int) (ExposedSandboxPort, error) {
	var p ExposedSandboxPort
	err := s.Pool.QueryRow(ctx, `
		SELECT e.workspace_id, EXISTS (
			SELECT 1 FROM sandbox_port_holds h
			WHERE h.workspace_id = e.workspace_id AND h.sandbox_id IN ('', e.sandbox_id))
		FROM sandbox_exposed_ports e WHERE e.sandbox_id = $1 AND e.port = $2`,
		sandboxID, port).Scan(&p.Workspace, &p.Held)
	return p, classify("sandbox exposed port", err)
}

// SandboxPortHold is one operator hold on public sandbox URLs. Sandbox is ""
// for a hold on every sandbox of the workspace.
type SandboxPortHold struct {
	Workspace string    `json:"workspace"`
	Sandbox   string    `json:"sandbox,omitempty"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}

// HoldSandboxPorts places a hold; created is false when the same hold already
// stood, which keeps its first reason and time. A workspace that does not
// exist is ErrNotFound.
func (s *PGStore) HoldSandboxPorts(ctx context.Context, workspaceID, sandboxID, reason string) (created bool, err error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO sandbox_port_holds (workspace_id, sandbox_id, reason) VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, sandbox_id) DO NOTHING`, workspaceID, sandboxID, reason)
	if err != nil {
		return false, classify("sandbox port hold", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ReleaseSandboxPortHold removes one hold; released is false when none stood.
func (s *PGStore) ReleaseSandboxPortHold(ctx context.Context, workspaceID, sandboxID string) (released bool, err error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM sandbox_port_holds WHERE workspace_id = $1 AND sandbox_id = $2`, workspaceID, sandboxID)
	if err != nil {
		return false, classify("sandbox port hold", err)
	}
	return tag.RowsAffected() == 1, nil
}

// SandboxPortHolds lists a workspace's holds, oldest first.
func (s *PGStore) SandboxPortHolds(ctx context.Context, workspaceID string) ([]SandboxPortHold, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id, sandbox_id, reason, created_at FROM sandbox_port_holds
		WHERE workspace_id = $1 ORDER BY created_at, sandbox_id`, workspaceID)
	if err != nil {
		return nil, classify("sandbox port holds", err)
	}
	defer rows.Close()
	holds := []SandboxPortHold{}
	for rows.Next() {
		var h SandboxPortHold
		if err := rows.Scan(&h.Workspace, &h.Sandbox, &h.Reason, &h.CreatedAt); err != nil {
			return nil, err
		}
		holds = append(holds, h)
	}
	return holds, rows.Err()
}

// SandboxWorkspaces are the workspaces holding a record of sandboxID, live or
// ended: one for every id bex minted, none for an id it never created or whose
// record has expired.
func (s *PGStore) SandboxWorkspaces(ctx context.Context, sandboxID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT workspace_id FROM sandbox_records WHERE sandbox_id = $1 ORDER BY workspace_id`, sandboxID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
