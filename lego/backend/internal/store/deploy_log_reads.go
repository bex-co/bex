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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// DeployWindow asks for the deploys that were open at some moment of
// [Since, End], a batch at a time (w3-routine/345). A deploy is open from its
// creation until it finishes, and one still running has no end. A log read
// writes the lines of its window's deploys from these.
type DeployWindow struct {
	Since time.Time // zero is unbounded
	End   time.Time // zero is open
	// Forward reads the deploys created first. Otherwise the last to finish come
	// first, after those still open.
	Forward bool
	// After resumes past the moment the batch before reached.
	After time.Time
}

// LogDeploy is a deploy as its log needs it. Built reports that it ran a build:
// its build_started fact, which the Events tab shows, is recorded.
type LogDeploy struct {
	Deploy
	Built bool
}

// logDeployColumns are a LogDeploy's columns. Its build is not an EXISTS, which
// Postgres may answer by reading every fact once, for one batch of deploys.
const logDeployColumns = deployColumns + `, COALESCE((
	SELECT true FROM service_event_facts f WHERE f.source_key = 'deploy:' || deploys.id || '` + buildStartedKeySuffix + `'), false)`

// deploysInWindowFormat reads a window's deploys in two parts. The deploys open
// at the moment the read starts from (the window's end, or its start when it
// reads forward) come whole, with the first batch. They are few: a service has
// one deploy under way, one waiting, and any that wait for a build. The others
// come in order by deploys_app_finished_idx or deploys_app_created_idx, $5 of
// them and any more of the last one's moment, so a batch ends between two.
//
// Of the first part, the deploys still open go through deploys_app_open_idx and
// the rest through those that finished later. The interval keeps the planner off
// the index on created_at, which would read a service's whole history.
const deploysInWindowFormat = `
SELECT ` + logDeployColumns + `, batched
FROM (
  SELECT *, false AS batched FROM deploys
  WHERE $4::timestamptz IS NULL AND app_id = $1 AND finished_at IS NULL AND created_at %[2]s
  UNION ALL
  SELECT *, false FROM deploys
  WHERE $4::timestamptz IS NULL AND app_id = $1 AND finished_at %[1]s AND created_at + interval '0' %[2]s
  UNION ALL
  (SELECT *, true FROM deploys WHERE app_id = $1 AND %[3]s FETCH FIRST ($5) ROWS WITH TIES)
) AS deploys`

var (
	deploysLastFinishedFirstSQL = fmt.Sprintf(deploysInWindowFormat, "> $3::timestamptz", "<= $3::timestamptz",
		"finished_at >= $2::timestamptz AND finished_at <= $3::timestamptz AND finished_at < COALESCE($4::timestamptz, 'infinity') ORDER BY finished_at DESC")
	deploysFirstCreatedFirstSQL = fmt.Sprintf(deploysInWindowFormat, ">= $2::timestamptz", "< $2::timestamptz",
		"created_at >= $2::timestamptz AND created_at > COALESCE($4::timestamptz, '-infinity') AND created_at <= $3::timestamptz ORDER BY created_at")
)

// DeploysInWindow reads a batch of w's deploys, about core.MaxPageLimit of them
// in no order. reached is zero when none is left. Otherwise each deploy left
// out finished before reached or, when w is Forward, was created after it, and
// the next batch resumes After it.
func (s *PGStore) DeploysInWindow(ctx context.Context, appID string, w DeployWindow) (deploys []LogDeploy, reached time.Time, err error) {
	query := deploysLastFinishedFirstSQL
	if w.Forward {
		query = deploysFirstCreatedFirstSQL
	}
	var after *time.Time
	if !w.After.IsZero() {
		after = &w.After
	}
	rows, err := s.Pool.Query(ctx, query, appID, windowBound(w.Since, pgtype.NegativeInfinity), windowBound(w.End, pgtype.Infinity), after, core.MaxPageLimit)
	if err != nil {
		return nil, time.Time{}, classify("deploys in window", err)
	}
	batch := 0
	deploys, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (LogDeploy, error) {
		var built, batched bool
		d, err := scanDeploy(row, &built, &batched)
		switch {
		case err != nil || !batched:
			return LogDeploy{d, built}, err
		case w.Forward && (batch == 0 || d.CreatedAt.After(reached)):
			reached = d.CreatedAt
		case !w.Forward && (batch == 0 || d.FinishedAt.Before(reached)):
			reached = *d.FinishedAt
		}
		batch++
		return LogDeploy{d, built}, nil
	})
	if batch < core.MaxPageLimit {
		reached = time.Time{}
	}
	return deploys, reached, classify("deploys in window", err)
}

// windowBound is t as a query's bound, open when it is zero.
func windowBound(t time.Time, open pgtype.InfinityModifier) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{InfinityModifier: open, Valid: true}
	}
	return pgtype.Timestamptz{Time: t, Valid: true}
}

const deploysOfReleasesSQL = `
WITH named AS (
  SELECT id, generation FROM deploys WHERE app_id = $1 AND id = ANY($2::text[])
), picked AS (
  SELECT id FROM named
  UNION
  SELECT id FROM deploys
  WHERE app_id = $1 AND generation = ANY(ARRAY(SELECT generation FROM named WHERE generation > 0) || $3::bigint[])
)
SELECT ` + logDeployColumns + `
FROM picked JOIN deploys USING (id)
ORDER BY created_at DESC, id DESC
LIMIT 1000`

// DeploysOfReleases reads the deploys deployIDs names and every other deploy of
// the releases they ran, and every deploy of generations, the newest first. A
// build Job is named for its release, which two deploys can share.
func (s *PGStore) DeploysOfReleases(ctx context.Context, appID string, deployIDs []string, generations ...int64) ([]LogDeploy, error) {
	rows, err := s.Pool.Query(ctx, deploysOfReleasesSQL, appID, append([]string{}, deployIDs...), append([]int64{}, generations...))
	if err != nil {
		return nil, classify("deploys of releases", err)
	}
	deploys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (LogDeploy, error) {
		var built bool
		d, err := scanDeploy(row, &built)
		return LogDeploy{d, built}, err
	})
	return deploys, classify("deploys of releases", err)
}
