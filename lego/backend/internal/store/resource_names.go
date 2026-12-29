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
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ResourceDisplayName is one retained (kind, id) -> name record for a tenant.
// See migration 0121: the record outlives the resource so a charge line can
// still name what it is billing for.
type ResourceDisplayName struct {
	Kind string // ResourceKind* — "service", "postgres", "key_value", "sandbox"
	ID   string
	Name string
}

// ResourceDisplayNameKey is the map key the usage presenter already uses to
// pair a kind with an id; different kinds may legally share an id.
func ResourceDisplayNameKey(kind, id string) string { return kind + "/" + id }

// RecordResourceDisplayNames upserts a batch of retained names for one tenant.
// It is called at service create and rename, before datastore collection,
// and during usage reads to refresh known names. Blank kinds, ids and names
// are skipped, so a resource bex never knew leaves no misleading name record.
// A name is kept as its owner typed it, one of spaces included.
//
// Upsert, not insert: a rename must move the retained name forward, which is
// what makes a live renamed resource bill under its current name.
func (s *PGStore) RecordResourceDisplayNames(ctx context.Context, tenantID string, records []ResourceDisplayName) error {
	if tenantID == "" || len(records) == 0 {
		return nil
	}
	kinds := make([]string, 0, len(records))
	ids := make([]string, 0, len(records))
	names := make([]string, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, r := range records {
		kind, id, name := strings.TrimSpace(r.Kind), strings.TrimSpace(r.ID), r.Name
		if kind == "" || id == "" || name == "" {
			continue
		}
		key := ResourceDisplayNameKey(kind, id)
		if _, dup := seen[key]; dup {
			// ON CONFLICT cannot see a duplicate inside its own statement.
			continue
		}
		seen[key] = struct{}{}
		kinds = append(kinds, kind)
		ids = append(ids, id)
		names = append(names, name)
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO resource_display_names (tenant_id, resource_kind, resource_id, display_name)
		 SELECT $1, k, i, n FROM unnest($2::text[], $3::text[], $4::text[]) AS t(k, i, n)
		 ON CONFLICT (tenant_id, resource_kind, resource_id)
		 DO UPDATE SET display_name = EXCLUDED.display_name, updated_at = now()
		 WHERE resource_display_names.display_name <> EXCLUDED.display_name`,
		tenantID, kinds, ids, names)
	if err != nil {
		return classify("resource display name", err)
	}
	return nil
}

// ResourceDisplayNames resolves retained names for one tenant, keyed by
// ResourceDisplayNameKey. Missing ids are simply absent from the map — a
// resource bex never recorded a name for has none to retain.
func (s *PGStore) ResourceDisplayNames(ctx context.Context, tenantID string, refs []ResourceDisplayName) (map[string]string, error) {
	if tenantID == "" || len(refs) == 0 {
		return nil, nil
	}
	kinds := make([]string, 0, len(refs))
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		if r.Kind == "" || r.ID == "" {
			continue
		}
		kinds = append(kinds, r.Kind)
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT resource_kind, resource_id, display_name
		 FROM resource_display_names
		 WHERE tenant_id = $1
		   AND (resource_kind, resource_id) IN (
		       SELECT k, i FROM unnest($2::text[], $3::text[]) AS t(k, i))`,
		tenantID, kinds, ids)
	if err != nil {
		return nil, classify("resource display name", err)
	}
	defer rows.Close()
	out := make(map[string]string, len(ids))
	for rows.Next() {
		var kind, id, name string
		if err := rows.Scan(&kind, &id, &name); err != nil {
			return nil, classify("resource display name", err)
		}
		out[ResourceDisplayNameKey(kind, id)] = name
	}
	if err := rows.Err(); err != nil {
		return nil, classify("resource display name", err)
	}
	return out, nil
}

// SandboxUsageMetadata keeps historical session labels separate from the last
// observed lifecycle. An empty Phase means unknown; a label never proves liveness.
type SandboxUsageMetadata struct {
	Name  string
	Phase string
	Tier  string
	// WeightMilli is the weight the meter last recorded for the sandbox
	// (sandbox_meter_states.weight_milli); 0 when it has no meter state.
	WeightMilli int64
}

// SandboxUsageMetadata resolves labels for both current and previous session
// sandboxes, which outlive their workloads, alongside durable meter observations.
// A repo-less session (w3/m79) is labelled by its id, "agent session <id>":
// unique, and findable in the session list, where the create-time
// `plan · image` name would not say which session ran (w1/112).
func (s *PGStore) SandboxUsageMetadata(ctx context.Context, tenantID string, sandboxIDs []string) (map[string]SandboxUsageMetadata, error) {
	if tenantID == "" || len(sandboxIDs) == 0 {
		return nil, nil
	}
	// agent_session_sandboxes holds every sandbox a session has run on since
	// migration 0206, whether or not the session still names it (w6/m565); a
	// dispatch's previous sandbox also names the ones reaped before it.
	rows, err := s.Pool.Query(ctx,
		`WITH links AS (
		     SELECT sandbox_id AS sandbox, session_id FROM agent_session_sandboxes
		     WHERE workspace_id = $1 AND sandbox_id = ANY($2::text[])
		     UNION
		     SELECT previous_sandbox_id, session_id FROM agent_session_dispatches
		     WHERE previous_sandbox_id = ANY($2::text[])
		 ), labels AS (
		     SELECT DISTINCT ON (l.sandbox) l.sandbox,
		            CASE WHEN s.repo = '' THEN 'agent session ' || s.id WHEN s.branch <> '' THEN s.repo || ' (' || s.branch || ')' ELSE s.repo END AS label
		     FROM links l JOIN agent_sessions s ON s.id = l.session_id
		     WHERE s.workspace_id = $1
		     ORDER BY l.sandbox, s.updated_at DESC
		 ), meters AS (
		     SELECT sandbox_id, phase, tier, weight_milli FROM sandbox_meter_states
		     WHERE workspace_id = $1 AND sandbox_id = ANY($2::text[])
		 )
		 SELECT COALESCE(l.sandbox, m.sandbox_id), COALESCE(l.label, ''),
		        COALESCE(m.phase, ''), COALESCE(m.tier, ''), COALESCE(m.weight_milli, 0)
		 FROM labels l FULL JOIN meters m ON m.sandbox_id = l.sandbox`,
		tenantID, sandboxIDs)
	if err != nil {
		return nil, classify("sandbox usage metadata", err)
	}
	defer rows.Close()
	out := make(map[string]SandboxUsageMetadata, len(sandboxIDs))
	for rows.Next() {
		var id string
		var metadata SandboxUsageMetadata
		if err := rows.Scan(&id, &metadata.Name, &metadata.Phase, &metadata.Tier, &metadata.WeightMilli); err != nil {
			return nil, classify("sandbox usage metadata", err)
		}
		out[id] = metadata
	}
	if err := rows.Err(); err != nil {
		return nil, classify("sandbox usage metadata", err)
	}
	return out, nil
}

// LiveSandboxSnapshotIDs returns which of ids are the workspace's snapshots
// that a snapshot read still answers at now: neither deleted nor expired.
func (s *PGStore) LiveSandboxSnapshotIDs(ctx context.Context, workspaceID string, ids []string, now time.Time) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM sandbox_snapshots
		WHERE `+sandboxSnapshotLiveSQL+` AND workspace_id = $2 AND id = ANY($3::text[])`, now.UTC(), workspaceID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ExistingAgentSessionIDs returns which of ids are the workspace's agent
// sessions, archived ones included: only a delete removes the row.
func (s *PGStore) ExistingAgentSessionIDs(ctx context.Context, workspaceID string, ids []string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM agent_sessions
		WHERE workspace_id = $1 AND id = ANY($2::text[])`, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
