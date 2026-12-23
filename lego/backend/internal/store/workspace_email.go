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
	"fmt"

	"github.com/jackc/pgx/v5"
)

// WorkspaceEmailRecipient names a workspace's own email where a notice records
// or queues for a member's subject. No identity has this subject, and it names
// no address, so one changed between two attempts is not mailed twice.
// Migration 0440 repeats the value.
const WorkspaceEmailRecipient = "workspace-email"

// WorkspaceEmails reads the emails workspaces set for themselves (w39/m6), in
// one read. A workspace that set none is absent.
func (s *PGStore) WorkspaceEmails(ctx context.Context, workspaceIDs []string) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, email FROM tenants WHERE id = ANY($1) AND email <> ''`, workspaceIDs)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var id, email string
	_, err = pgx.ForEachRow(rows, []any{&id, &email}, func() error {
		out[id] = email
		return nil
	})
	return out, err
}

// SetWorkspaceEmail stores a workspace's email, already normalized by the
// caller; "" goes back to the owner's account email. ErrNotFound when the
// workspace doesn't exist.
func (s *PGStore) SetWorkspaceEmail(ctx context.Context, workspaceID, email string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE tenants SET email = $2, updated_at = now() WHERE id = $1`, workspaceID, email)
	if err != nil {
		return classify("workspace", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("workspace: %w", ErrNotFound)
	}
	return nil
}
