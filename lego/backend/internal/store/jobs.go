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
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Job is a row of `jobs` — a one-off command run in a service's container
// (Render's /services/{id}/jobs). ServiceName is the bex App name (the
// workspace-scoped identifier the REST surface uses); TenantID scopes
// visibility. Status progresses pending → running → succeeded|failed|canceled.
type Job struct {
	ID           string     `json:"id"`
	ServiceName  string     `json:"serviceName"`
	TenantID     string     `json:"tenantId"`
	StartCommand string     `json:"startCommand"`
	PlanID       string     `json:"planId"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	// Kind is JobKindCommand for a one-off job and JobKindShell for an
	// ephemeral shell (w6/m1000); empty reads as a command.
	Kind string `json:"kind,omitempty"`
	// CancelRequestedAt is the first durable cancellation request. The run
	// stays unfinished until the cluster accepts deletion.
	CancelRequestedAt *time.Time `json:"-"`
	// Reason is why the job failed, in the service owner's words ("The
	// command exited with status 1."): what Render's job page shows in its
	// Error notice. Empty for a job that did not fail.
	Reason string `json:"reason,omitempty"`
}

// JobLostReason is the Reason of a job whose AppJob disappeared before it
// reported an outcome.
const JobLostReason = "The job's run was lost before it reported an outcome."

// JobNotStartedReason is the Reason of a job whose run could not be created.
const JobNotStartedReason = "The job could not be started."

// Job kinds. A shell's row exists for billing and cleanup: the jobs API never
// lists or reads one.
const (
	JobKindCommand = "command"
	JobKindShell   = "shell"
)

// Job status constants — the Render job status enum.
const (
	JobPending   = "pending"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
	JobCanceled  = "canceled"
)

const jobColumns = `id, service_name, tenant_id, start_command, plan_id, status, created_at, started_at, finished_at, kind, cancel_requested_at, reason`

func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.ServiceName, &j.TenantID, &j.StartCommand, &j.PlanID, &j.Status, &j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.Kind, &j.CancelRequestedAt, &j.Reason)
	return j, err
}

// CreateJob records a one-off job bex-api is about to start (w6/m998). Rows
// created before the w4/m116 gate (2026-10-02 to 2026-12) never ran; they keep
// reading through the same verbs.
func (s *PGStore) CreateJob(ctx context.Context, j Job) (Job, error) {
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO jobs (id, service_name, tenant_id, start_command, plan_id, status, kind) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING created_at`,
		j.ID, j.ServiceName, j.TenantID, j.StartCommand, j.PlanID, j.Status, cmp.Or(j.Kind, JobKindCommand),
	).Scan(&j.CreatedAt)
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}

// ObserveJob records what the job's run showed: its status and the times its
// command started and ended, as the run reported them rather than when they
// were read, since billing counts them (w6/m998 t005). A row already ended
// (canceled through the API, or observed ending) is left alone and answers
// ErrNotFound; an unknown start stays unknown, so a run that never started is
// never billed. reason is recorded with a failed status and ignored otherwise.
func (s *PGStore) ObserveJob(ctx context.Context, jobID, status string, startedAt, finishedAt *time.Time, reason string) (Job, error) {
	// The reason quotes the run's status message — a kubelet Waiting text
	// for a pull failure. jobs.reason is a text column Postgres refuses to
	// hold NUL or invalid UTF-8 in, so bound it first or the observe UPDATE
	// fails (SQLSTATE 22021) and the job is never recorded failed.
	reason = core.BoundText(reason, len(reason))
	j, err := scanJob(s.Pool.QueryRow(ctx, `
UPDATE jobs SET status = $2,
       reason = CASE WHEN $2 = 'failed' THEN $5 ELSE '' END,
       started_at = COALESCE(started_at, $3::timestamptz),
       finished_at = CASE WHEN $2 = 'canceled' THEN COALESCE(cancel_requested_at, $4::timestamptz, now())
                          WHEN $2 IN ('succeeded','failed') THEN COALESCE($4::timestamptz, now()) END
 WHERE id = $1 AND status IN ('pending','running')
RETURNING `+jobColumns, jobID, status, startedAt, finishedAt, reason))
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}

// JobSyncCursor keeps a sweep finite as new jobs arrive. Resume by the
// last row's values even if that row has since finished or disappeared.
type JobSyncCursor struct {
	Through        time.Time
	AfterCreatedAt time.Time
	AfterID        string
}

// ListUnfinishedJobs returns the next page of pending or running jobs
// across all workspaces, including shells.
func (s *PGStore) ListUnfinishedJobs(ctx context.Context, cursor JobSyncCursor, limit int) ([]Job, error) {
	return collectWith(scanJob)(s.Pool.Query(ctx, `SELECT `+jobColumns+` FROM jobs
 WHERE status IN ('pending','running') AND created_at <= $1
   AND (created_at, id) > ($2, $3)
 ORDER BY created_at, id LIMIT $4`,
		cursor.Through, cursor.AfterCreatedAt, cursor.AfterID, limit))
}

// jobRunHorizon bounds how long before an hour a job that ran in it can have
// been created: a job runs at most 30 days (v1alpha1.AppJobDeadlineSeconds),
// plus the time its instance took to start.
const jobRunHorizon = 32 * 24 * time.Hour

// JobsRunningBetween returns the jobs of the service whose public id is appID,
// in tenantID, whose run overlapped [start, end): started before end and not
// finished by start. A job that never started has no run and is not returned.
// Records from before w6/m998 never ran.
func (s *PGStore) JobsRunningBetween(ctx context.Context, appID, tenantID string, start, end time.Time) ([]Job, error) {
	return collectWith(scanJob)(s.Pool.Query(ctx, `SELECT `+jobColumns+` FROM jobs
 WHERE service_name = $1 AND tenant_id = $2 AND created_at > $5
   AND started_at IS NOT NULL AND started_at < $4
   AND COALESCE(finished_at, cancel_requested_at, 'infinity'::timestamptz) > $3`,
		appID, tenantID, start, end, start.Add(-jobRunHorizon)))
}

// JobListFilter narrows ListJobs. An omitted limit uses the store cap.
type JobListFilter struct {
	Statuses       []string
	CreatedBefore  time.Time
	CreatedAfter   time.Time
	StartedBefore  time.Time
	StartedAfter   time.Time
	FinishedBefore time.Time
	FinishedAfter  time.Time
	Cursor         string
	Limit          int
	// IncludeUnfinished lets the caller refresh pending and running commands
	// before testing their status and run times. All other constraints hold.
	IncludeUnfinished bool
}

// PageSize is the maximum number of rows returned by one ListJobs call.
func (f JobListFilter) PageSize() int {
	return clampHistoryLimit(f.Limit)
}

func (s *PGStore) ListJobs(ctx context.Context, serviceName, tenantID string, filter JobListFilter) ([]Job, error) {
	query := `SELECT ` + jobColumns + ` FROM jobs WHERE service_name = $1 AND tenant_id = $2 AND kind = 'command'`
	args := []any{serviceName, tenantID}

	if !filter.CreatedBefore.IsZero() {
		args = append(args, filter.CreatedBefore)
		query += fmt.Sprintf(" AND created_at < $%d", len(args))
	}
	if !filter.CreatedAfter.IsZero() {
		args = append(args, filter.CreatedAfter)
		query += fmt.Sprintf(" AND created_at > $%d", len(args))
	}

	var run []string
	if len(filter.Statuses) > 0 {
		args = append(args, filter.Statuses)
		run = append(run, fmt.Sprintf("status = ANY($%d)", len(args)))
	}
	for _, bound := range []struct {
		op string
		at time.Time
	}{
		{"started_at <", filter.StartedBefore},
		{"started_at >", filter.StartedAfter},
		{"finished_at <", filter.FinishedBefore},
		{"finished_at >", filter.FinishedAfter},
	} {
		if !bound.at.IsZero() {
			args = append(args, bound.at)
			run = append(run, fmt.Sprintf("%s $%d", bound.op, len(args)))
		}
	}
	if len(run) != 0 {
		match := strings.Join(run, " AND ")
		if filter.IncludeUnfinished {
			match = "status IN ('pending','running') OR (" + match + ")"
		}
		query += " AND (" + match + ")"
	}

	query, args = pageKeyset(query, args, "jobs", "created_at", "service_name = $1 AND tenant_id = $2 AND kind = 'command'", filter.Cursor, filter.PageSize(), false)
	return collectWith(scanJob)(s.Pool.Query(ctx, query, args...))
}

func (s *PGStore) GetJob(ctx context.Context, serviceName, tenantID, jobID string) (Job, error) {
	j, err := scanJob(s.Pool.QueryRow(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE id = $1 AND service_name = $2 AND tenant_id = $3 AND kind = 'command'`,
		jobID, serviceName, tenantID,
	))
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}

// JobByID reads a job by its id alone, for a reader that holds only the id
// (a log read of `job-…`, w6/m998) and authorizes through the row's service.
func (s *PGStore) JobByID(ctx context.Context, jobID string) (Job, error) {
	j, err := scanJob(s.Pool.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1`, jobID))
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}

// RequestJobCancel records the cutoff and the run's observed start before
// deleting its AppJob. Both survive an interrupted delete or a second request.
func (s *PGStore) RequestJobCancel(ctx context.Context, jobID string, startedAt *time.Time, at time.Time) (Job, error) {
	j, err := scanJob(s.Pool.QueryRow(ctx, `
UPDATE jobs SET cancel_requested_at = COALESCE(cancel_requested_at, $3),
       started_at = COALESCE(started_at, $2::timestamptz),
       status = CASE WHEN $2::timestamptz IS NOT NULL THEN 'running' ELSE status END
 WHERE id = $1 AND kind = 'command' AND status IN ('pending','running')
RETURNING `+jobColumns, jobID, startedAt, at))
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}

// FinishMissingJob resolves a missing AppJob against the current row. A
// reader can have fetched the row before a cancel and missed the AppJob
// after deletion, so only the UPDATE can safely distinguish loss from cancel.
func (s *PGStore) FinishMissingJob(ctx context.Context, jobID string) (Job, error) {
	j, err := scanJob(s.Pool.QueryRow(ctx, `
UPDATE jobs SET status = CASE WHEN cancel_requested_at IS NULL THEN 'failed' ELSE 'canceled' END,
       reason = CASE WHEN cancel_requested_at IS NULL THEN $2 ELSE '' END,
       finished_at = COALESCE(cancel_requested_at, now())
 WHERE id = $1 AND kind = 'command' AND status IN ('pending','running')
RETURNING `+jobColumns, jobID, JobLostReason))
	if err != nil {
		return Job{}, classify("job", err)
	}
	return j, nil
}
