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
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// SandboxRecordRetention is how long an ended sandbox stays readable (w3/m318).
// Render documents no window; this is bex's own sandbox retention, the same as
// a suspended sandbox's and an execution's (SandboxExecutionRetention).
const SandboxRecordRetention = 30 * 24 * time.Hour

// SandboxRecord is one sandbox's durable record: its owner, its public read
// shape (View, JSON) when last written, and when it ended (nil while live).
type SandboxRecord struct {
	WorkspaceID  string
	SandboxID    string
	Owner        string
	View         []byte
	TerminatedAt *time.Time
	// ExpiresAt is the live sandbox's lifetime deadline (nil: none known),
	// written at create; SetSandboxExpiry moves it on suspend and resume.
	ExpiresAt *time.Time
	// CreatingUntil is set while the sandbox's create is still in flight
	// (w22/m791): the record answers reads as `creating` until OpenSandbox lists
	// the sandbox, and a create nothing has settled by then is failed. A record
	// a terminate ended during its create keeps it until the object that create
	// may still make is gone.
	CreatingUntil *time.Time
	// Errored marks a record whose create failed after its answer: it reads
	// `errored`, not `terminated`.
	Errored bool
	// SharedFilesystems are the shared filesystems the sandbox mounts (w6/m888,
	// migration 0398), written with the record at create and never changed
	// after; none for a sandbox that mounts none. RecordSandbox writes them;
	// SandboxSharedFilesystems reads them back.
	SharedFilesystems []SandboxSharedFilesystemMount
	// AgentSessionID is the agent session, or repository environment build,
	// the sandbox was bound to: its bex.co/agent-session stamp (migration
	// 0402); "" for a Render sandbox. An ended sandbox's stamp is gone with its
	// OpenSandbox object, and a bex API key without the agents permissions must
	// not see an ended agent session's sandbox any more than a live one
	// (w33/m974), so the record keeps it.
	AgentSessionID string
}

// SandboxSharedFilesystemMount is one shared filesystem a sandbox mounts: the
// filesystem's id and name, where in the sandbox it is mounted, and whether
// the sandbox may only read it (w8-routine/m986; absent in a record written
// before, which mounted read-write).
type SandboxSharedFilesystemMount struct {
	SharedFilesystemID string `json:"id"`
	Name               string `json:"name"`
	MountPath          string `json:"mountPath"`
	ReadOnly           bool   `json:"readOnly,omitempty"`
}

// RecordSandbox writes a sandbox's record: a live one at create, an ended one
// (TerminatedAt set) at its end. Ending a recorded sandbox only stamps the
// end, keeping the view written at create, since nothing about a sandbox
// changes after it; the view is written when no record exists (a sandbox
// created before records did). The first end wins, and an ended record never
// becomes live again. The shared filesystems are written with the record, so
// an ending write, which carries none, keeps the ones written at create. The
// agent session is the one written first, or the end's when none was.
//
// A live record that mounts shared filesystems is written only while every one
// of them still exists, read under a share lock in the same transaction
// (ErrSharedFilesystemDeleted otherwise): DeleteSharedFilesystem locks the row
// it deletes before it reads the mounts, so a create and a delete of the same
// filesystem never both succeed.
func (s *PGStore) RecordSandbox(ctx context.Context, r SandboxRecord) error {
	const write = `
		INSERT INTO sandbox_records (workspace_id, sandbox_id, owner, view, terminated_at, expires_at, creating_until, shared_filesystems, agent_session_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (workspace_id, sandbox_id) DO UPDATE SET terminated_at = EXCLUDED.terminated_at,
		  agent_session_id = COALESCE(NULLIF(sandbox_records.agent_session_id, ''), EXCLUDED.agent_session_id)
		WHERE sandbox_records.terminated_at IS NULL`
	if len(r.SharedFilesystems) == 0 {
		// SQL NULL for a sandbox that mounts none.
		_, err := s.Pool.Exec(ctx, write, r.WorkspaceID, r.SandboxID, r.Owner, r.View, r.TerminatedAt, r.ExpiresAt, r.CreatingUntil, nil, r.AgentSessionID)
		return classify("sandbox record", err)
	}
	mounts, err := json.Marshal(r.SharedFilesystems)
	if err != nil {
		return fmt.Errorf("encode the shared filesystems of sandbox %s: %w", r.SandboxID, err)
	}
	ids := make([]string, 0, len(r.SharedFilesystems))
	for _, m := range r.SharedFilesystems {
		ids = append(ids, m.SharedFilesystemID)
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if r.TerminatedAt == nil {
			rows, err := tx.Query(ctx, `
				SELECT id FROM shared_filesystems WHERE workspace_id = $1 AND id = ANY($2::text[]) FOR SHARE`, r.WorkspaceID, ids)
			if err != nil {
				return err
			}
			found, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			for _, id := range ids {
				if !slices.Contains(found, id) {
					return fmt.Errorf("sandbox %s: %w: %s", r.SandboxID, ErrSharedFilesystemDeleted, id)
				}
			}
		}
		_, err := tx.Exec(ctx, write, r.WorkspaceID, r.SandboxID, r.Owner, r.View, r.TerminatedAt, r.ExpiresAt, r.CreatingUntil, mounts, r.AgentSessionID)
		return err
	})
	if errors.Is(err, ErrSharedFilesystemDeleted) {
		return err
	}
	return classify("sandbox record", err)
}

// SandboxSharedFilesystems returns, by sandbox id, the shared filesystems the
// records of sandboxIDs in workspaceID mount, live or ended. A sandbox that
// mounts none, or has no record, is absent from the map.
func (s *PGStore) SandboxSharedFilesystems(ctx context.Context, workspaceID string, sandboxIDs []string) (map[string][]SandboxSharedFilesystemMount, error) {
	out := map[string][]SandboxSharedFilesystemMount{}
	if len(sandboxIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT sandbox_id, shared_filesystems FROM sandbox_records
		WHERE workspace_id = $1 AND sandbox_id = ANY($2::text[]) AND shared_filesystems IS NOT NULL`, workspaceID, sandboxIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var mounts []SandboxSharedFilesystemMount
		if err := json.Unmarshal(raw, &mounts); err != nil {
			return nil, fmt.Errorf("read the shared filesystems of sandbox %s: %w", id, err)
		}
		if len(mounts) > 0 {
			out[id] = mounts
		}
	}
	return out, rows.Err()
}

// SandboxRecordImages returns, by sandbox id, the create-time `image` field
// from each record's View JSON for sandboxIDs in workspaceID, live or ended.
// A sandbox with no record or an empty image is absent from the map.
func (s *PGStore) SandboxRecordImages(ctx context.Context, workspaceID string, sandboxIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(sandboxIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT sandbox_id, COALESCE(view->>'image', '') FROM sandbox_records
		WHERE workspace_id = $1 AND sandbox_id = ANY($2::text[])`, workspaceID, sandboxIDs)
	if err != nil {
		return nil, classify("sandbox record images", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, img string
		if err := rows.Scan(&id, &img); err != nil {
			return nil, err
		}
		if img != "" {
			out[id] = img
		}
	}
	return out, rows.Err()
}

// SettleSandboxCreate marks a creating record's create as settled: its sandbox
// runs. It reports whether this call settled it, so the replica that started
// the create and every replica's sweep can race and only one of them runs
// what follows a create (w22/m791). A record that is not creating, or that a
// terminate ended, is unchanged.
func (s *PGStore) SettleSandboxCreate(ctx context.Context, workspaceID, sandboxID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET creating_until = NULL
		WHERE workspace_id = $1 AND sandbox_id = $2 AND creating_until IS NOT NULL AND terminated_at IS NULL`, workspaceID, sandboxID)
	if err != nil {
		return false, classify("sandbox record", err)
	}
	return tag.RowsAffected() == 1, nil
}

// FailSandboxCreate ends a creating record at at as errored: its create failed
// after its answer. It reports whether this call failed it, as
// SettleSandboxCreate does.
func (s *PGStore) FailSandboxCreate(ctx context.Context, workspaceID, sandboxID string, at time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET creating_until = NULL, terminated_at = $3, errored = true
		WHERE workspace_id = $1 AND sandbox_id = $2 AND creating_until IS NOT NULL AND terminated_at IS NULL`, workspaceID, sandboxID, at)
	if err != nil {
		return false, classify("sandbox record", err)
	}
	return tag.RowsAffected() == 1, nil
}

// EndSandboxCreate ends a creating record at at as terminated: a terminate of
// a sandbox whose create is still in flight. The record keeps creating_until,
// so whatever that create still makes is removed. It reports whether this call
// ended it, as SettleSandboxCreate does: when it did not, the create had
// settled, and its sandbox runs, or the record had already ended.
func (s *PGStore) EndSandboxCreate(ctx context.Context, workspaceID, sandboxID string, at time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET terminated_at = $3
		WHERE workspace_id = $1 AND sandbox_id = $2 AND creating_until IS NOT NULL AND terminated_at IS NULL`, workspaceID, sandboxID, at)
	if err != nil {
		return false, classify("sandbox record", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ClearSandboxCreate forgets the create of a record a terminate ended during
// it, once the object that create made is gone or can no longer appear.
func (s *PGStore) ClearSandboxCreate(ctx context.Context, workspaceID, sandboxID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET creating_until = NULL
		WHERE workspace_id = $1 AND sandbox_id = $2 AND creating_until IS NOT NULL AND terminated_at IS NOT NULL`, workspaceID, sandboxID)
	return classify("sandbox record", err)
}

// EndErroredSandbox ends an errored record as terminated at at: a terminate of
// a sandbox whose create failed. It reports whether the record was errored.
func (s *PGStore) EndErroredSandbox(ctx context.Context, workspaceID, sandboxID string, at time.Time) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET errored = false, terminated_at = $3
		WHERE workspace_id = $1 AND sandbox_id = $2 AND errored`, workspaceID, sandboxID, at)
	if err != nil {
		return false, classify("sandbox record", err)
	}
	return tag.RowsAffected() == 1, nil
}

// CreatingSandboxes are one workspace's records whose create is in flight,
// those a terminate ended during their create included.
func (s *PGStore) CreatingSandboxes(ctx context.Context, workspaceID string) ([]SandboxRecord, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT sandbox_id, owner, view, terminated_at, expires_at, creating_until, agent_session_id FROM sandbox_records
		WHERE workspace_id = $1 AND creating_until IS NOT NULL
		ORDER BY sandbox_id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SandboxRecord
	for rows.Next() {
		r := SandboxRecord{WorkspaceID: workspaceID}
		if err := rows.Scan(&r.SandboxID, &r.Owner, &r.View, &r.TerminatedAt, &r.ExpiresAt, &r.CreatingUntil, &r.AgentSessionID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetSandboxExpiry moves a live record's lifetime deadline (nil: none), as a
// suspend or a resume moves the sandbox's own. An ended record is unchanged.
func (s *PGStore) SetSandboxExpiry(ctx context.Context, workspaceID, sandboxID string, expiresAt *time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET expires_at = $3
		WHERE workspace_id = $1 AND sandbox_id = $2 AND terminated_at IS NULL`, workspaceID, sandboxID, expiresAt)
	return classify("sandbox record expiry", err)
}

// EndAbsentSandboxes ends the live records of one workspace's sandboxes absent
// from a complete OpenSandbox list: ones OpenSandbox deleted itself, at their
// expireTime. A record whose lifetime deadline has passed ended at that
// deadline (w32/017). Any other is ended at at, but only once it is ten
// minutes old, as for names: its create may not have reached the list yet. A
// record whose create is still in flight is the create's to settle or fail.
func (s *PGStore) EndAbsentSandboxes(ctx context.Context, workspaceID string, live []string, at time.Time) error {
	if live == nil {
		live = []string{}
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_records SET terminated_at = LEAST(expires_at, $3)
		WHERE workspace_id = $1 AND terminated_at IS NULL AND creating_until IS NULL AND NOT (sandbox_id = ANY($2::text[]))
		  AND (expires_at <= $3 OR created_at < now() - interval '10 minutes')`, workspaceID, live, at)
	return err
}

// ExpireSandboxRecords deletes every record ended more than
// SandboxRecordRetention before now, and the exposed ports of every sandbox
// whose record has ended (w22/m939): a terminate drops them itself, and this
// catches the ends no verb saw, a sandbox OpenSandbox deleted at its deadline
// (EndAbsentSandboxes) or a create that failed after its answer.
func (s *PGStore) ExpireSandboxRecords(ctx context.Context, now time.Time) error {
	if _, err := s.Pool.Exec(ctx, `
		DELETE FROM sandbox_exposed_ports p USING sandbox_records r
		WHERE r.workspace_id = p.workspace_id AND r.sandbox_id = p.sandbox_id AND r.terminated_at IS NOT NULL`); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM sandbox_records WHERE terminated_at < $1`, now.Add(-SandboxRecordRetention))
	return err
}

// GetSandboxRecord returns one sandbox's durable record (live or ended), or
// ErrNotFound when no record exists for (workspaceID, sandboxID).
func (s *PGStore) GetSandboxRecord(ctx context.Context, workspaceID, sandboxID string) (SandboxRecord, error) {
	r := SandboxRecord{WorkspaceID: workspaceID, SandboxID: sandboxID}
	err := s.Pool.QueryRow(ctx, `
		SELECT owner, view, terminated_at, expires_at, creating_until, errored, agent_session_id FROM sandbox_records
		WHERE workspace_id = $1 AND sandbox_id = $2`, workspaceID, sandboxID).
		Scan(&r.Owner, &r.View, &r.TerminatedAt, &r.ExpiresAt, &r.CreatingUntil, &r.Errored, &r.AgentSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SandboxRecord{}, ErrNotFound
	}
	return r, err
}

// pastDeadline is the SQL condition, with now as parameter $n, for a live
// record whose create settled and whose lifetime deadline has passed
// (w8-routine/434). OpenSandbox deleted its sandbox at that deadline, and the
// next sweep's EndAbsentSandboxes writes it as the end; until then the ended
// reads below answer that same end, not a sandbox that is not found. They
// serve only a sandbox OpenSandbox does not answer for: their callers fall
// back to them once the live lookup found nothing, or skip every id the live
// list holds.
func pastDeadline(n int) string {
	return fmt.Sprintf(`(terminated_at IS NULL AND creating_until IS NULL AND expires_at <= $%d)`, n)
}

// EndedSandbox is one ended sandbox's record, or ErrNotFound when the sandbox
// has none or had not ended at now.
func (s *PGStore) EndedSandbox(ctx context.Context, workspaceID, sandboxID string, now time.Time) (SandboxRecord, error) {
	r := SandboxRecord{WorkspaceID: workspaceID, SandboxID: sandboxID}
	err := s.Pool.QueryRow(ctx, `
		SELECT owner, view, COALESCE(terminated_at, expires_at), errored, agent_session_id FROM sandbox_records
		WHERE workspace_id = $1 AND sandbox_id = $2 AND (terminated_at IS NOT NULL OR `+pastDeadline(3)+`)`, workspaceID, sandboxID, now).
		Scan(&r.Owner, &r.View, &r.TerminatedAt, &r.Errored, &r.AgentSessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SandboxRecord{}, ErrNotFound
	}
	return r, err
}

// EndedSandboxes are one workspace's records ended at now, most recently
// ended first; with erroredOnly, only those whose create failed after its
// answer, which a list shows unless its status filter leaves errored out
// (w22/m791).
func (s *PGStore) EndedSandboxes(ctx context.Context, workspaceID string, erroredOnly bool, now time.Time) ([]SandboxRecord, error) {
	// Two statements, so the errored read the default list makes on every call
	// stays on the small partial index sandbox_records_errored.
	ended, args := `(terminated_at IS NOT NULL OR `+pastDeadline(2)+`)`, []any{workspaceID, now}
	if erroredOnly {
		ended, args = `errored`, args[:1]
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT sandbox_id, owner, view, COALESCE(terminated_at, expires_at), errored, agent_session_id FROM sandbox_records
		WHERE workspace_id = $1 AND `+ended+`
		ORDER BY COALESCE(terminated_at, expires_at) DESC, sandbox_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SandboxRecord
	for rows.Next() {
		r := SandboxRecord{WorkspaceID: workspaceID}
		if err := rows.Scan(&r.SandboxID, &r.Owner, &r.View, &r.TerminatedAt, &r.Errored, &r.AgentSessionID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RecordedSandboxWorkspaces are the workspaces holding a record of sandboxID
// ended at now, or one whose create is still in flight: the routing read that
// lets a by-id verb find the sandbox's workspace while OpenSandbox does not
// answer for it, once it ended or before it lists it (w22/m791). Each
// disjunct has a small partial index (migrations 0224, 0371 and 0395).
func (s *PGStore) RecordedSandboxWorkspaces(ctx context.Context, sandboxID string, now time.Time) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT workspace_id FROM sandbox_records WHERE sandbox_id = $1 AND (terminated_at IS NOT NULL OR creating_until IS NOT NULL OR `+pastDeadline(2)+`)
		ORDER BY workspace_id`, sandboxID, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
