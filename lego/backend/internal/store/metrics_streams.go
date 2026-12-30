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

// MetricsStreamSetting is a row of `metrics_stream_settings` (w6/m1003,
// ADR129): a workspace's metrics stream. The token is in OpenBao, not here.
type MetricsStreamSetting struct {
	WorkspaceID string
	Provider    string
	URL         string
	HasToken    bool
}

const metricsStreamColumns = `workspace_id, provider, url, has_token`

func scanMetricsStream(row pgx.Row) (MetricsStreamSetting, error) {
	var s MetricsStreamSetting
	err := row.Scan(&s.WorkspaceID, &s.Provider, &s.URL, &s.HasToken)
	return s, err
}

// PutMetricsStreamSetting inserts or replaces a workspace's stream.
func (s *PGStore) PutMetricsStreamSetting(ctx context.Context, in MetricsStreamSetting) (MetricsStreamSetting, error) {
	out, err := scanMetricsStream(s.Pool.QueryRow(ctx,
		`INSERT INTO metrics_stream_settings (workspace_id, provider, url, has_token)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (workspace_id) DO UPDATE
		   SET provider = EXCLUDED.provider, url = EXCLUDED.url, has_token = EXCLUDED.has_token, updated_at = now()
		 RETURNING `+metricsStreamColumns,
		in.WorkspaceID, in.Provider, in.URL, in.HasToken))
	if err != nil {
		return MetricsStreamSetting{}, classify("metrics stream", err)
	}
	return out, nil
}

// GetMetricsStreamSetting reads a workspace's stream; ok is false when none is set.
func (s *PGStore) GetMetricsStreamSetting(ctx context.Context, workspaceID string) (MetricsStreamSetting, bool, error) {
	out, err := scanMetricsStream(s.Pool.QueryRow(ctx,
		`SELECT `+metricsStreamColumns+` FROM metrics_stream_settings WHERE workspace_id = $1`, workspaceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return MetricsStreamSetting{}, false, nil
	}
	if err != nil {
		return MetricsStreamSetting{}, false, classify("metrics stream", err)
	}
	return out, true, nil
}

// ListAllMetricsStreamSettings lists every workspace's stream, for the exporter.
func (s *PGStore) ListAllMetricsStreamSettings(ctx context.Context) ([]MetricsStreamSetting, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+metricsStreamColumns+` FROM metrics_stream_settings ORDER BY workspace_id`)
	if err != nil {
		return nil, classify("metrics stream", err)
	}
	defer rows.Close()
	var out []MetricsStreamSetting
	for rows.Next() {
		v, err := scanMetricsStream(rows)
		if err != nil {
			return nil, classify("metrics stream", err)
		}
		out = append(out, v)
	}
	return out, classify("metrics stream", rows.Err())
}

// DeleteMetricsStreamSetting removes a workspace's stream and reports whether it existed.
func (s *PGStore) DeleteMetricsStreamSetting(ctx context.Context, workspaceID string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM metrics_stream_settings WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return false, classify("metrics stream", err)
	}
	return tag.RowsAffected() > 0, nil
}

// MetricsStreamCodes is a row of `metrics_stream_code_totals` (w6/529): the
// requests a stream has counted from the request log for one service.
type MetricsStreamCodes struct {
	// Through is the timestamp of the last line Totals can hold; zero for a
	// service nothing was counted for.
	Through time.Time
	// Totals are the requests by host and status code.
	Totals map[string]map[string]float64
	// Codes are the unregistered codes sent as themselves; Closed says that no
	// other will be.
	Codes  []string
	Closed bool
	// Rev is the row's revision as read, 0 for none.
	Rev int64
}

// GetMetricsStreamCodes reads a service's counted requests, the zero value
// when there are none.
func (s *PGStore) GetMetricsStreamCodes(ctx context.Context, workspaceID, serviceID string) (MetricsStreamCodes, error) {
	var out MetricsStreamCodes
	err := s.Pool.QueryRow(ctx,
		`SELECT through, totals, codes, closed, rev FROM metrics_stream_code_totals WHERE workspace_id = $1 AND service_id = $2`,
		workspaceID, serviceID).Scan(&out.Through, &out.Totals, &out.Codes, &out.Closed, &out.Rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return MetricsStreamCodes{}, nil
	}
	return out, classify("metrics stream codes", err)
}

// PutMetricsStreamCodes replaces a service's counted requests as read at
// in.Rev. It reports false, having written nothing, when the row has changed
// since.
func (s *PGStore) PutMetricsStreamCodes(ctx context.Context, workspaceID, serviceID string, in MetricsStreamCodes) (bool, error) {
	if in.Totals == nil {
		in.Totals = map[string]map[string]float64{}
	}
	tag, err := s.Pool.Exec(ctx,
		`INSERT INTO metrics_stream_code_totals AS t (workspace_id, service_id, through, totals, codes, closed)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (workspace_id, service_id) DO UPDATE
		   SET through = EXCLUDED.through, totals = EXCLUDED.totals, codes = EXCLUDED.codes, closed = EXCLUDED.closed, rev = t.rev + 1
		   WHERE t.rev = $7`,
		workspaceID, serviceID, in.Through, in.Totals, nonNil(in.Codes), in.Closed, in.Rev)
	return tag.RowsAffected() > 0, classify("metrics stream codes", err)
}

// ServiceGrouping is the project and environment names a service belongs to.
type ServiceGrouping struct{ Project, Environment string }

// ListServiceGroupings maps each grouped service's id to its project and
// environment names, for the metrics exporter's resource attributes.
func (s *PGStore) ListServiceGroupings(ctx context.Context, workspaceID string) (map[string]ServiceGrouping, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT a.id, COALESCE(p.name, ''), COALESCE(e.name, '')
		 FROM apps a
		 LEFT JOIN projects p ON p.id = a.project_id
		 LEFT JOIN environments e ON e.id = a.environment_id
		 WHERE a.tenant_id = $1 AND a.project_id IS NOT NULL AND `+serviceAppsOnly, workspaceID)
	if err != nil {
		return nil, classify("service groupings", err)
	}
	defer rows.Close()
	out := map[string]ServiceGrouping{}
	for rows.Next() {
		var id string
		var g ServiceGrouping
		if err := rows.Scan(&id, &g.Project, &g.Environment); err != nil {
			return nil, classify("service groupings", err)
		}
		out[id] = g
	}
	return out, classify("service groupings", rows.Err())
}

// PlacementNames names a workspace's projects and environments by id.
type PlacementNames struct{ Projects, Environments map[string]string }

// Grouping is the project and environment a project id and an environment id
// (as a Database or KeyValue CR's labels carry them) name; an unknown id
// yields an empty name.
func (n PlacementNames) Grouping(projectID, environmentID string) ServiceGrouping {
	return ServiceGrouping{Project: n.Projects[projectID], Environment: n.Environments[environmentID]}
}

// ListPlacementNames names every project and environment of a workspace, for
// the metrics exporter to resolve a Postgres's or Key Value's labels, which
// carry ids only.
func (s *PGStore) ListPlacementNames(ctx context.Context, workspaceID string) (PlacementNames, error) {
	out := PlacementNames{Projects: map[string]string{}, Environments: map[string]string{}}
	for _, q := range []struct {
		sql string
		dst map[string]string
	}{
		{`SELECT id, name FROM projects WHERE tenant_id = $1`, out.Projects},
		{`SELECT id, name FROM environments WHERE tenant_id = $1`, out.Environments},
	} {
		rows, err := s.Pool.Query(ctx, q.sql, workspaceID)
		if err != nil {
			return PlacementNames{}, classify("placement names", err)
		}
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return PlacementNames{}, classify("placement names", err)
			}
			q.dst[id] = name
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return PlacementNames{}, classify("placement names", err)
		}
	}
	return out, nil
}
