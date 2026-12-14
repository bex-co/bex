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

// PostgresDatadog is a row of `postgres_datadog` (w2/130): a Postgres's
// Datadog site. The API key is in OpenBao, not here.
type PostgresDatadog struct {
	PostgresID  string
	WorkspaceID string
	Site        string
}

// PutPostgresDatadog inserts or replaces a Postgres's Datadog site.
func (s *PGStore) PutPostgresDatadog(ctx context.Context, in PostgresDatadog) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO postgres_datadog (postgres_id, workspace_id, site) VALUES ($1, $2, $3)
		 ON CONFLICT (postgres_id) DO UPDATE SET site = EXCLUDED.site, updated_at = now()`,
		in.PostgresID, in.WorkspaceID, in.Site)
	return classify("postgres datadog", err)
}

// GetPostgresDatadog reads a Postgres's Datadog site; ok is false when none is set.
func (s *PGStore) GetPostgresDatadog(ctx context.Context, postgresID string) (PostgresDatadog, bool, error) {
	var out PostgresDatadog
	err := s.Pool.QueryRow(ctx,
		`SELECT postgres_id, workspace_id, site FROM postgres_datadog WHERE postgres_id = $1`, postgresID).
		Scan(&out.PostgresID, &out.WorkspaceID, &out.Site)
	if errors.Is(err, pgx.ErrNoRows) {
		return PostgresDatadog{}, false, nil
	}
	if err != nil {
		return PostgresDatadog{}, false, classify("postgres datadog", err)
	}
	return out, true, nil
}

// ListPostgresDatadog lists the monitored Postgres of one workspace, or of
// every workspace when workspaceID is empty (the exporter).
func (s *PGStore) ListPostgresDatadog(ctx context.Context, workspaceID string) ([]PostgresDatadog, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT postgres_id, workspace_id, site FROM postgres_datadog
		 WHERE $1 = '' OR workspace_id = $1 ORDER BY postgres_id`, workspaceID)
	if err != nil {
		return nil, classify("postgres datadog", err)
	}
	defer rows.Close()
	var out []PostgresDatadog
	for rows.Next() {
		var v PostgresDatadog
		if err := rows.Scan(&v.PostgresID, &v.WorkspaceID, &v.Site); err != nil {
			return nil, classify("postgres datadog", err)
		}
		out = append(out, v)
	}
	return out, classify("postgres datadog", rows.Err())
}

// DeletePostgresDatadog removes the rows of the named Postgres.
func (s *PGStore) DeletePostgresDatadog(ctx context.Context, postgresIDs ...string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM postgres_datadog WHERE postgres_id = ANY($1)`, postgresIDs)
	return classify("postgres datadog", err)
}
