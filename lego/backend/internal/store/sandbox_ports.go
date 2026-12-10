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

// SandboxExposedPorts is one sandbox's exposed set, lowest port first (w22/m939).
func (s *PGStore) SandboxExposedPorts(ctx context.Context, workspaceID, sandboxID string) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT port FROM sandbox_exposed_ports
		WHERE workspace_id = $1 AND sandbox_id = $2 ORDER BY port`, workspaceID, sandboxID)
	if err != nil {
		return nil, classify("sandbox exposed ports", err)
	}
	ports, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if ports == nil {
		ports = []int{}
	}
	return ports, err
}

// ExposeSandboxPort adds port to the sandbox's exposed set unless the set
// already holds limit other ports. usage is the set's size afterwards, or, when
// exceeded, the size that refused it. A port already in the set is no change
// (Render: "Returns the same URL if already exposed"). Concurrent exposes of
// one sandbox are serialized, so the set never grows past limit.
func (s *PGStore) ExposeSandboxPort(ctx context.Context, workspaceID, sandboxID string, port, limit int) (usage int, exceeded bool, err error) {
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "sandbox-exposed-ports:"+sandboxID); err != nil {
			return err
		}
		var exposed bool
		if err := tx.QueryRow(ctx, `
			SELECT count(*), coalesce(bool_or(port = $3), false) FROM sandbox_exposed_ports
			WHERE workspace_id = $1 AND sandbox_id = $2`, workspaceID, sandboxID, port).Scan(&usage, &exposed); err != nil {
			return err
		}
		if exposed {
			return nil
		}
		if usage >= limit {
			exceeded = true
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sandbox_exposed_ports (workspace_id, sandbox_id, port) VALUES ($1, $2, $3)`,
			workspaceID, sandboxID, port); err != nil {
			return err
		}
		usage++
		return nil
	})
	return usage, exceeded, classify("sandbox exposed port", err)
}

// HideSandboxPort removes port from the sandbox's exposed set; removed is false
// when it was not exposed.
func (s *PGStore) HideSandboxPort(ctx context.Context, workspaceID, sandboxID string, port int) (removed bool, err error) {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM sandbox_exposed_ports WHERE workspace_id = $1 AND sandbox_id = $2 AND port = $3`,
		workspaceID, sandboxID, port)
	if err != nil {
		return false, classify("sandbox exposed port", err)
	}
	return tag.RowsAffected() == 1, nil
}

// DropSandboxExposedPorts empties an ended sandbox's exposed set.
func (s *PGStore) DropSandboxExposedPorts(ctx context.Context, workspaceID, sandboxID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sandbox_exposed_ports WHERE workspace_id = $1 AND sandbox_id = $2`, workspaceID, sandboxID)
	return classify("sandbox exposed ports", err)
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
