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

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Render's shared filesystems (w6/m888, migration 0392): a workspace's named
// directory its sandboxes mount by name. A name is unique in its workspace. A
// filesystem no sandbox that has not ended mounts can be deleted
// (w8-routine/m986), which frees its name at once.

var (
	// ErrSharedFilesystemInUse refuses deleting a filesystem that a sandbox
	// that has not ended (creating, running or suspended) mounts: Render's
	// 409 shared_filesystem_in_use.
	ErrSharedFilesystemInUse = errors.New("shared filesystem is mounted by a sandbox that has not ended")
	// ErrSharedFilesystemDeleted refuses recording a sandbox that mounts a
	// filesystem a delete removed after the sandbox's create resolved it.
	ErrSharedFilesystemDeleted = errors.New("a shared filesystem the sandbox mounts was deleted")
)

// SharedFilesystem is one row of shared_filesystems.
type SharedFilesystem struct {
	ID          string
	WorkspaceID string
	Name        string
	Region      string
	CreatedAt   time.Time
}

const sharedFilesystemColumns = `id, workspace_id, name, region, created_at`

func scanSharedFilesystem(row pgx.Row) (SharedFilesystem, error) {
	var fs SharedFilesystem
	err := row.Scan(&fs.ID, &fs.WorkspaceID, &fs.Name, &fs.Region, &fs.CreatedAt)
	return fs, err
}

// ensureSharedFilesystemAttempts bounds EnsureSharedFilesystem's
// insert-then-read loop. The read after a conflicting insert sees the row the
// conflict waited for, so one round answers; a delete that commits between the
// two takes another, whose insert then finds the name free. The bound only
// keeps an impossible state from spinning.
const ensureSharedFilesystemAttempts = 3

// EnsureSharedFilesystem returns the workspace's filesystem called name,
// creating it in region when there is none; created reports which. A name the
// workspace already has is returned as it is, whatever its region: telling a
// create in another region apart is the caller's (Render answers it 409). The
// insert and the read are separate statements: the insert's ON CONFLICT waits
// for a concurrent create of the same name to commit, and the read that
// follows, under a new snapshot, then sees that row, so two concurrent creates
// of one name both return its one id. A workspace that does not exist is a
// not-found and a name outside the rule an invalid value, as the database
// refuses them.
func (s *PGStore) EnsureSharedFilesystem(ctx context.Context, workspaceID, region, name string) (SharedFilesystem, bool, error) {
	for range ensureSharedFilesystemAttempts {
		fs, err := scanSharedFilesystem(s.Pool.QueryRow(ctx, `
			INSERT INTO shared_filesystems (id, workspace_id, name, region) VALUES ($1, $2, $3, $4)
			ON CONFLICT (workspace_id, name) DO NOTHING
			RETURNING `+sharedFilesystemColumns,
			ids.New(ids.SharedFilesystem), workspaceID, name, region))
		if err == nil {
			return fs, true, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return SharedFilesystem{}, false, classify("shared filesystem", err)
		}
		fs, err = scanSharedFilesystem(s.Pool.QueryRow(ctx, `
			SELECT `+sharedFilesystemColumns+` FROM shared_filesystems
			WHERE workspace_id = $1 AND name = $2`, workspaceID, name))
		if err == nil {
			return fs, false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return SharedFilesystem{}, false, err
		}
	}
	return SharedFilesystem{}, false, fmt.Errorf("shared filesystem %q: neither created nor found after %d attempts", name, ensureSharedFilesystemAttempts)
}

// SharedFilesystems returns one workspace's filesystems, newest first.
func (s *PGStore) SharedFilesystems(ctx context.Context, workspaceID string) ([]SharedFilesystem, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+sharedFilesystemColumns+` FROM shared_filesystems
		WHERE workspace_id = $1 ORDER BY created_at DESC, id DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedFilesystem{}
	for rows.Next() {
		fs, err := scanSharedFilesystem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, fs)
	}
	return out, rows.Err()
}

// SharedFilesystemWorkspace is the workspace holding shared filesystem id,
// the routing read behind a by-id delete; ErrNotFound when none does.
func (s *PGStore) SharedFilesystemWorkspace(ctx context.Context, id string) (string, error) {
	if !textBindable(id) {
		return "", fmt.Errorf("shared filesystem: %w", ErrNotFound)
	}
	var ws string
	err := s.Pool.QueryRow(ctx, `SELECT workspace_id FROM shared_filesystems WHERE id = $1`, id).Scan(&ws)
	return ws, classify("shared filesystem", err)
}

// liveMountOf is the SQL condition, with the workspace as $1, the filesystem
// id as $2 and now as $3, for a sandbox record of the workspace that mounts
// the filesystem and has not ended at now: a create in flight, a running or a
// suspended sandbox. A settled record past its lifetime deadline has ended
// (pastDeadline), though the sweep has not written its end yet.
const liveMountOf = `workspace_id = $1 AND terminated_at IS NULL
	AND (creating_until IS NOT NULL OR expires_at IS NULL OR expires_at > $3)
	AND shared_filesystems @> jsonb_build_array(jsonb_build_object('id', $2::text))`

// DeleteSharedFilesystem deletes workspaceID's shared filesystem id, unless a
// sandbox that has not ended at now mounts it
// (ErrSharedFilesystemInUse). A filesystem the workspace does not have,
// another workspace's included, is ErrNotFound. The row is locked before the
// mounts are read, and RecordSandbox reads the rows a create mounts under a
// share lock, so a sandbox create racing the delete is either recorded first,
// and the delete refused, or refused itself. A create or mount by the name
// after the delete commits makes a new filesystem with a new id
// (EnsureSharedFilesystem).
func (s *PGStore) DeleteSharedFilesystem(ctx context.Context, workspaceID, id string, now time.Time) error {
	if !textBindable(id) {
		return fmt.Errorf("shared filesystem: %w", ErrNotFound)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, `
			SELECT id FROM shared_filesystems
			WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, workspaceID, id).Scan(&locked); err != nil {
			return classify("shared filesystem", err)
		}
		var inUse bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sandbox_records WHERE `+liveMountOf+`)`,
			workspaceID, id, now).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return ErrSharedFilesystemInUse
		}
		_, err := tx.Exec(ctx, `DELETE FROM shared_filesystems WHERE id = $1`, id)
		return err
	})
}
