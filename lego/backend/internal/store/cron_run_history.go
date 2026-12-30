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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CronRunRecord is one finished cron run rebuilt from its durable
// cron_job_run_started/_ended facts (w3/m366). App.status.runs keeps only the
// operator's ten newest runs; these records are the history past that window.
type CronRunRecord struct {
	ID   string // the run's public crr- id
	Name string // the backing Job's name
	// StartedAt is zero for a run canceled before it started.
	StartedAt  time.Time
	FinishedAt time.Time
	// Status is EventStatusSucceeded, EventStatusFailed or EventStatusCanceled.
	Status string
}

// CronRunHistory reads an App's finished cron runs from their facts. Only runs
// with a recorded outcome are returned: a run started but never seen ending,
// once it has left the status window, has no outcome bex can state.
type CronRunHistory interface {
	// ListCronRunRecords returns up to limit runs, newest first, skipping the
	// exclude ids (the runs status still carries). A non-empty after is a run id:
	// the page starts past it, and an unknown one yields no runs.
	ListCronRunRecords(ctx context.Context, appID, after string, exclude []string, limit int) ([]CronRunRecord, error)
	// CronRunRecord finds one run by id; ok is false when it has no outcome.
	CronRunRecord(ctx context.Context, appID, runID string) (CronRunRecord, bool, error)
	// CronRunsBetween rebuilds, as status.runs carried them, the runs whose
	// started or finished line falls in a log read's window [since, end] (a
	// zero end is open): those of the oldest limit of these lines when forward,
	// else of the newest, and maybe a few runs beside them, so the caller judges
	// each line by its window. The limit counts the lines dropped leaves alone,
	// so a search's page is short only when its window has no more. A run that
	// never started writes no line and is not among them. A log read writes the
	// run lines of the runs status has let go of from these (w6/393).
	CronRunsBetween(ctx context.Context, appID string, since, end time.Time, forward bool, limit int, dropped CronRunLinesDropped) ([]appv1alpha1.CronRun, error)
}

// CronRunLinesDropped names the run lines a log read's filters drop, by the
// fact each is written from (w3-routine/341). The zero value drops none.
type CronRunLinesDropped struct {
	Starts bool
	// Endings are run statuses, as status.runs names them. A failure whose line
	// names its exit status goes by ExitCodes instead.
	Endings   []string
	ExitCodes []int32
}

// CronRunsOldestFirst is a copy of a cron job's runs in the order they ran. No
// two overlap, so of the runs that started in one second the first to end ran
// first, and one still running ran last.
func CronRunsOldestFirst(runs []appv1alpha1.CronRun) []appv1alpha1.CronRun {
	stillRunning := time.Unix(1<<40, 0)
	out := slices.Clone(runs)
	slices.SortStableFunc(out, func(a, b appv1alpha1.CronRun) int {
		aStarted, aFinished := cronRunMoments(a)
		bStarted, bFinished := cronRunMoments(b)
		return cmp.Or(
			cmp.Or(aStarted, aFinished).Truncate(time.Second).Compare(cmp.Or(bStarted, bFinished).Truncate(time.Second)),
			cmp.Or(aFinished, stillRunning).Compare(cmp.Or(bFinished, stillRunning)),
		)
	})
	return out
}

// cronRunMoments are when run started and ended, zero for one it has not.
func cronRunMoments(run appv1alpha1.CronRun) (started, finished time.Time) {
	started, _ = parseObservedTime(run.StartedAt)
	if appv1alpha1.CronRunStatusTerminal(run.Status) {
		finished, _ = parseObservedTime(run.FinishedAt)
	}
	return started, finished
}

// cronRunEffectiveStartSQL chooses the run's app container start when tracked
// (NULL if the container never started), falling back to the started fact's
// Job start only for historical pre-w35/m934 rows (container_start_tracked = FALSE).
const cronRunEffectiveStartSQL = `CASE
  WHEN e.container_started_at IS NOT NULL THEN e.container_started_at
  WHEN e.container_start_tracked THEN NULL
  ELSE s.at
END`

// Every finished run has exactly one ended fact, so a run is one row of
// those, ordered by (at, source_key): the order service_event_facts_app_at_idx
// holds and, for a cron job (never concurrent), the order its runs started in.
// Its start, when it had one, uses container_started_at on the ended fact and
// falls back to the sibling started fact by primary key for pre-w35/m934 rows.
// No anti-join: the planner turned one into a scan of the whole table.
const cronRunRecordSQL = `
SELECT e.run_id, e.source_key, ` + cronRunEffectiveStartSQL + `, e.at, e.status
FROM service_event_facts e
LEFT JOIN service_event_facts s
  ON s.source_key = left(e.source_key, -length(':` + cronRunEnded + `')) || ':` + cronRunStarted + `'
WHERE e.app_id = $1
  AND e.fact_type = 'cron_job_run_ended'
  AND e.run_id <> ''`

// Two shapes rather than "$2 IS NULL OR …", which a generic plan turns into a
// filter over every older fact instead of an index condition.
const (
	firstCronRunRecordsSQL = cronRunRecordSQL + `
  AND NOT (e.run_id = ANY($2::text[]))
ORDER BY e.at DESC, e.source_key DESC
LIMIT $3`
	laterCronRunRecordsSQL = cronRunRecordSQL + `
  AND (e.at, e.source_key) < ($2::timestamptz, $3::text)
  AND NOT (e.run_id = ANY($4::text[]))
ORDER BY e.at DESC, e.source_key DESC
LIMIT $5`
)

// cronRunsOverlappingSQL bounds both ends by the app_at index: a run ended
// after the window opened and its container (or historical Job start) began
// before it closed. A run whose container never started evaluates to NULL and
// is excluded so it bills 0 (w35/m934).
//
// A deleted cron job has no facts, only the runs its deletion kept (w4/870).
// One statement reads both, so a deletion landing beside the read hides none.
// Only a restored App can have a run in both; its fact, which never ends
// earlier, sorts last.
const cronRunsOverlappingSQL = cronRunRecordSQL + `
  AND e.at > $2
  AND (` + cronRunEffectiveStartSQL + `) < $3
UNION ALL
SELECT '', r.source_key, r.started_at, r.finished_at, ''
FROM usage_retired_cron_runs r
WHERE r.app_id = $1 AND r.finished_at > $2 AND r.started_at < $3
ORDER BY 4, 2`

const cronRunRecordByIDSQL = cronRunRecordSQL + `
  AND e.run_id = $2
LIMIT 1`

// cronRunPositionSQL finds where a page past a run starts: its ended fact, or
// the start of a run evicted without one. run_id <> ” lets a generic plan use
// the partial index.
const cronRunPositionSQL = `
SELECT a.at, a.source_key
FROM service_event_facts a
WHERE a.app_id = $1 AND a.run_id = $2 AND a.run_id <> ''
  AND a.fact_type IN ('cron_job_run_started', 'cron_job_run_ended')
ORDER BY (a.fact_type = 'cron_job_run_ended') DESC
LIMIT 1`

// cronRunsBetweenFormat reads the run facts whose log line can fall in a read's
// window [$2, $3] by the app_at index, $4 of them and a few more from the end
// %[1]s orders first, then each one's run whole, its two facts by primary key,
// so a run with one fact outside the window still reads both. A fact counts
// only when it writes a line the read keeps: not one its filters drop ($5 to
// $7, CronRunLinesDropped), nor the ending of a run that never started.
//
// The log read places the lines (cronRunLines, lego/backend/internal/logs) and
// keeps those in its window. A line can be held to the close of its fact's
// second, a start by the ending of another run in it, so a fact a second before
// the window opens can still write a line in it, and each run comes with those
// that ended in the second it started in. The few more, past any one second's
// facts at each end, make up for the facts whose line falls outside.
//
// The open upper bound is 'infinity' rather than an OR, which a generic plan
// would keep as a filter instead of an index bound. Each lookup of one fact is a
// scalar subquery or a LATERAL with a LIMIT, never a join the planner may read
// the whole table for.
const cronRunsBetweenFormat = `
WITH hit AS MATERIALIZED (
  SELECT f.source_key, f.fact_type
  FROM service_event_facts f
  WHERE f.app_id = $1
    AND f.fact_type IN ('` + string(EventFactCronRunStarted) + `', '` + string(EventFactCronRunEnded) + `')
    AND f.at >= $2::timestamptz - interval '1 second' AND f.at <= COALESCE($3::timestamptz, 'infinity')
    AND CASE
      WHEN f.fact_type = '` + string(EventFactCronRunStarted) + `' THEN NOT $5::boolean
      WHEN f.reason_code = '` + EventReasonNonZeroExit + `' AND f.exit_code IS NOT NULL THEN f.exit_code <> ALL($7::integer[])
      ELSE f.status <> ALL($6::text[])
    END
    AND (f.fact_type = '` + string(EventFactCronRunStarted) + `' OR (
      SELECT TRUE FROM service_event_facts s
      WHERE s.source_key = left(f.source_key, -length(':` + cronRunEnded + `')) || ':` + cronRunStarted + `'))
  ORDER BY f.at %[1]s, f.source_key %[1]s
  LIMIT $4 + 8
), counted AS (
  SELECT DISTINCT left(h.source_key, -length(CASE h.fact_type
    WHEN '` + string(EventFactCronRunStarted) + `' THEN ':` + cronRunStarted + `' ELSE ':` + cronRunEnded + `' END)) AS key
  FROM hit h
), run AS (
  SELECT key FROM counted
  UNION
  SELECT left(b.source_key, -length(':` + cronRunEnded + `'))
  FROM counted c
  CROSS JOIN LATERAL (
    SELECT date_trunc('second', f.at) AS second FROM service_event_facts f WHERE f.source_key = c.key || ':` + cronRunStarted + `' LIMIT 1
  ) s
  CROSS JOIN LATERAL (
    SELECT f.source_key FROM service_event_facts f
    WHERE f.app_id = $1 AND f.fact_type = '` + string(EventFactCronRunEnded) + `'
      AND f.at >= s.second AND f.at < s.second + interval '1 second'
    LIMIT 8
  ) b
)
SELECT r.key, s.at, e.at, e.container_started_at, COALESCE(e.status, ''), COALESCE(e.reason_code, ''), e.exit_code
FROM run r
LEFT JOIN LATERAL (SELECT f.at FROM service_event_facts f WHERE f.source_key = r.key || ':` + cronRunStarted + `' LIMIT 1) s ON TRUE
LEFT JOIN LATERAL (SELECT f.* FROM service_event_facts f WHERE f.source_key = r.key || ':` + cronRunEnded + `' LIMIT 1) e ON TRUE
ORDER BY COALESCE(s.at, e.at), r.key`

var (
	cronRunsBetweenNewestFirst = fmt.Sprintf(cronRunsBetweenFormat, "DESC")
	cronRunsBetweenOldestFirst = fmt.Sprintf(cronRunsBetweenFormat, "ASC")
)

func (s *PGStore) CronRunsBetween(ctx context.Context, appID string, since, end time.Time, forward bool, limit int, dropped CronRunLinesDropped) ([]appv1alpha1.CronRun, error) {
	if limit < 1 {
		return nil, nil
	}
	query := cronRunsBetweenNewestFirst
	if forward {
		query = cronRunsBetweenOldestFirst
	}
	var upper *time.Time
	if !end.IsZero() {
		upper = &end
	}
	// Never nil: x <> ALL(NULL) is NULL, which would drop every fact.
	endings := make([]string, 0, len(dropped.Endings))
	for _, status := range dropped.Endings {
		endings = append(endings, cronRunFactStatus(status))
	}
	rows, err := s.Pool.Query(ctx, query, appID, since, upper, limit, dropped.Starts, endings, append([]int32{}, dropped.ExitCodes...))
	if err != nil {
		return nil, fmt.Errorf("cron runs of %s in [%s, %s]: %w", appID, since, end, err)
	}
	defer rows.Close()
	var out []appv1alpha1.CronRun
	for rows.Next() {
		var (
			key, status, reason          string
			started, finished, container *time.Time
			exitCode                     *int32
		)
		if err := rows.Scan(&key, &started, &finished, &container, &status, &reason, &exitCode); err != nil {
			return nil, err
		}
		run := appv1alpha1.CronRun{Name: strings.TrimPrefix(key, "cron:"+appID+":"), Status: cronRunStatus(status),
			FailureReason: cronRunFailureReason(reason), ExitCode: exitCode}
		if started != nil {
			run.StartedAt = recordedCronRunStart(*started).Format(time.RFC3339Nano)
		}
		if finished != nil {
			run.FinishedAt = recordedCronRunEnd(*finished).Format(time.RFC3339Nano)
		}
		if container != nil {
			run.ContainerStartedAt = container.UTC().Format(time.RFC3339Nano)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// cronRunStatus is a cron_job_run_ended fact's status as status.runs names
// it; "" for a run with no recorded end.
func cronRunStatus(status string) string {
	switch status {
	case EventStatusSucceeded:
		return appv1alpha1.CronRunSucceeded
	case EventStatusFailed:
		return appv1alpha1.CronRunFailed
	case EventStatusCanceled:
		return appv1alpha1.CronRunCanceled
	}
	return ""
}

// cronRunFactStatus is a run status as its cron_job_run_ended fact records it;
// "" for a run that has not ended.
func cronRunFactStatus(status string) string {
	switch status {
	case appv1alpha1.CronRunSucceeded:
		return EventStatusSucceeded
	case appv1alpha1.CronRunFailed:
		return EventStatusFailed
	case appv1alpha1.CronRunCanceled:
		return EventStatusCanceled
	}
	return ""
}

// cronRunFailureReason reads back the reason code cronRunFactsWithImage
// recorded for a failed run (RunFailureReasonCode, and the image pull's).
func cronRunFailureReason(code string) string {
	switch code {
	case EventReasonNonZeroExit:
		return appv1alpha1.CronRunReasonNonZeroExit
	case EventReasonOOMKilled:
		return appv1alpha1.CronRunReasonOOMKilled
	case EventReasonEvicted:
		return appv1alpha1.CronRunReasonEvicted
	case EventReasonTimedOut:
		return appv1alpha1.CronRunReasonDeadlineExceeded
	case EventReasonImagePullBackoff:
		return appv1alpha1.CronRunReasonImagePullFailed
	}
	return ""
}

func (s *PGStore) ListCronRunRecords(ctx context.Context, appID, after string, exclude []string, limit int) ([]CronRunRecord, error) {
	if limit < 1 {
		return nil, nil
	}
	if !textBindable(after) {
		return nil, nil // no run has such an id: an unknown cursor's empty tail (w4/519)
	}
	if exclude == nil {
		exclude = []string{} // = ANY(NULL) is NULL, which would exclude every run
	}
	query, args := firstCronRunRecordsSQL, []any{appID, exclude, limit}
	if after != "" {
		var (
			at  time.Time
			key string
		)
		err := s.Pool.QueryRow(ctx, cronRunPositionSQL, appID, after).Scan(&at, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("cron run cursor %s: %w", after, err)
		}
		query, args = laterCronRunRecordsSQL, []any{appID, at, key, exclude, limit}
	}
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list cron runs of %s: %w", appID, err)
	}
	defer rows.Close()
	var out []CronRunRecord
	for rows.Next() {
		rec, err := scanCronRunRecord(rows, appID)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// CronRunsOverlapping returns appID's finished runs that started before to and
// ended after from: the run facts the usage meter bills a cron job's run time
// from (w4/691). A run canceled before it started ran no time, so it is absent.
// A deleted cron job's runs carry only their Name and times, and none ends
// after the deletion (w4/870).
func (s *PGStore) CronRunsOverlapping(ctx context.Context, appID string, from, to time.Time) ([]CronRunRecord, error) {
	rows, err := s.Pool.Query(ctx, cronRunsOverlappingSQL, appID, from, to)
	if err != nil {
		return nil, fmt.Errorf("cron runs of %s in [%s, %s): %w", appID, from, to, err)
	}
	defer rows.Close()
	var out []CronRunRecord
	for rows.Next() {
		rec, err := scanCronRunRecord(rows, appID)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *PGStore) CronRunRecord(ctx context.Context, appID, runID string) (CronRunRecord, bool, error) {
	rec, err := scanCronRunRecord(s.Pool.QueryRow(ctx, cronRunRecordByIDSQL, appID, runID), appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CronRunRecord{}, false, nil
	}
	if err != nil {
		return CronRunRecord{}, false, fmt.Errorf("cron run %s of %s: %w", runID, appID, err)
	}
	return rec, true, nil
}

func scanCronRunRecord(row pgx.Row, appID string) (CronRunRecord, error) {
	var (
		rec       CronRunRecord
		key       string
		startedAt *time.Time
	)
	if err := row.Scan(&rec.ID, &key, &startedAt, &rec.FinishedAt, &rec.Status); err != nil {
		return CronRunRecord{}, err
	}
	if startedAt != nil {
		rec.StartedAt = recordedCronRunStart(*startedAt)
	}
	rec.FinishedAt = recordedCronRunEnd(rec.FinishedAt)
	rec.Name = strings.TrimSuffix(strings.TrimPrefix(key, "cron:"+appID+":"), ":"+cronRunEnded)
	return rec, nil
}
