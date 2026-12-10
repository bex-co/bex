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
// directory its sandboxes mount by name. A name is unique in its workspace,
// and Render has no delete.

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
// conflict waited for, and no row is ever deleted, so one round answers; the
// bound only keeps an impossible state from spinning.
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
