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

	"github.com/jackc/pgx/v5"
)

// LogStreamSetting is a row of `log_stream_settings` (w6/m1002, ADR129).
// ResourceID "" is the workspace default, whose Setting is Render's `preview`.
// The token is in OpenBao, not here.
type LogStreamSetting struct {
	WorkspaceID string
	ResourceID  string
	Setting     string
	Endpoint    string
	HasToken    bool
}

const logStreamColumns = `workspace_id, resource_id, setting, endpoint, has_token`

func scanLogStreamSetting(row pgx.Row) (LogStreamSetting, error) {
	var s LogStreamSetting
	err := row.Scan(&s.WorkspaceID, &s.ResourceID, &s.Setting, &s.Endpoint, &s.HasToken)
	return s, err
}

// PutLogStreamSetting inserts or replaces one setting.
func (s *PGStore) PutLogStreamSetting(ctx context.Context, in LogStreamSetting) (LogStreamSetting, error) {
	out, err := scanLogStreamSetting(s.Pool.QueryRow(ctx,
		`INSERT INTO log_stream_settings (workspace_id, resource_id, setting, endpoint, has_token)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (workspace_id, resource_id) DO UPDATE
		   SET setting = EXCLUDED.setting, endpoint = EXCLUDED.endpoint, has_token = EXCLUDED.has_token,
		       updated_at = now()
		 RETURNING `+logStreamColumns,
		in.WorkspaceID, in.ResourceID, in.Setting, in.Endpoint, in.HasToken))
	if err != nil {
		return LogStreamSetting{}, classify("log stream setting", err)
	}
	return out, nil
}

// GetLogStreamSetting reads one setting; ok is false when none is stored.
func (s *PGStore) GetLogStreamSetting(ctx context.Context, workspaceID, resourceID string) (LogStreamSetting, bool, error) {
	out, err := scanLogStreamSetting(s.Pool.QueryRow(ctx,
		`SELECT `+logStreamColumns+` FROM log_stream_settings WHERE workspace_id = $1 AND resource_id = $2`,
		workspaceID, resourceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return LogStreamSetting{}, false, nil
	}
	if err != nil {
		return LogStreamSetting{}, false, classify("log stream setting", err)
	}
	return out, true, nil
}

// ListLogStreamSettings lists a workspace's settings: the default first, then
// the overrides by resource id.
func (s *PGStore) ListLogStreamSettings(ctx context.Context, workspaceID string) ([]LogStreamSetting, error) {
	return s.queryLogStreamSettings(ctx,
		`SELECT `+logStreamColumns+` FROM log_stream_settings WHERE workspace_id = $1 ORDER BY resource_id`, workspaceID)
}

// ListAllLogStreamSettings lists every workspace's settings, for the
// forwarder, which reads them as a platform component.
func (s *PGStore) ListAllLogStreamSettings(ctx context.Context) ([]LogStreamSetting, error) {
	return s.queryLogStreamSettings(ctx,
		`SELECT `+logStreamColumns+` FROM log_stream_settings ORDER BY workspace_id, resource_id`)
}

func (s *PGStore) queryLogStreamSettings(ctx context.Context, sql string, args ...any) ([]LogStreamSetting, error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, classify("log stream setting", err)
	}
	defer rows.Close()
	var out []LogStreamSetting
	for rows.Next() {
		v, err := scanLogStreamSetting(rows)
		if err != nil {
			return nil, classify("log stream setting", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, classify("log stream setting", err)
	}
	return out, nil
}

// DeleteLogStreamSetting removes one setting and reports whether it existed.
func (s *PGStore) DeleteLogStreamSetting(ctx context.Context, workspaceID, resourceID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx,
		`DELETE FROM log_stream_settings WHERE workspace_id = $1 AND resource_id = $2`, workspaceID, resourceID)
	if err != nil {
		return false, classify("log stream setting", err)
	}
	return tag.RowsAffected() > 0, nil
}
