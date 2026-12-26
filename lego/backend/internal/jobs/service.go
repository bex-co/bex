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

// Package jobs implements Render's one-off jobs surface
// (GET/POST /v1/services/{id}/jobs, GET/POST .../jobs/{jobId}/cancel,
// render.com/docs/one-off-jobs). One-off jobs were off-roadmap until the user
// chose B on w1/204 (2026-12-10, .pm/DO_NOT_DO.md); w6/m998 runs them. Create
// records the job and writes an AppJob, which the operator runs as one
// Kubernetes Job in the service's namespace: bex-api never creates a Job or a
// Pod (codex round-9 #2). Each job's status, start and end are read back from
// its AppJob on every read and by Run's sync, which keeps the job record
// complete for billing after the AppJob is gone. The store (BEX_CP_DB_URI) is
// required: without it every verb returns ErrJobsUnavailable (503), the
// standard bex degrade shape. Ephemeral shells (shell.go, REST only) are the
// same AppJob in its shell kind (w6/m1000).
package jobs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ErrJobsUnavailable is returned by every verb when BEX_CP_DB_URI is unset —
// the store is the job log; without it there is nothing to return.
var ErrJobsUnavailable = core.Unavailable("jobs unavailable: BEX_CP_DB_URI is not set")

// JobStore is the Service's narrow seam to the control-plane store.
type JobStore interface {
	ListJobs(ctx context.Context, serviceName, tenantID string, filter store.JobListFilter) ([]store.Job, error)
	GetJob(ctx context.Context, serviceName, tenantID, jobID string) (store.Job, error)
	RequestJobCancel(ctx context.Context, jobID string, startedAt *time.Time, at time.Time) (store.Job, error)
	FinishMissingJob(ctx context.Context, jobID string) (store.Job, error)
	CreateJob(ctx context.Context, j store.Job) (store.Job, error)
	ObserveJob(ctx context.Context, jobID, status string, startedAt, finishedAt *time.Time, reason string) (store.Job, error)
	ListUnfinishedJobs(ctx context.Context, cursor store.JobSyncCursor, limit int) ([]store.Job, error)
	// JobByID reads a job by its id alone, for a log read of `job-…`.
	JobByID(ctx context.Context, jobID string) (store.Job, error)
	// SSHSessionByInstance reads the SSH connection to an ephemeral shell
	// (w6/m1000), for the sync of its record.
	SSHSessionByInstance(ctx context.Context, serviceID, instanceID string) (time.Time, *time.Time, bool, error)
}

// Service is the one-off jobs feature service. It embeds *core.Base for the
// auth gate, App CR fetch, and Kubernetes client. Store is nil when
// BEX_CP_DB_URI is not set — every verb then returns ErrJobsUnavailable.
type Service struct {
	*core.Base
	Store JobStore
	// EventFacts records the observed job_run_ended fact when a one-off job
	// finishes (w7/m66) — the completion beat Render shows, which is neither an
	// API write (job_started/job_canceled ride audit rows) nor a deploy row. nil
	// ⇒ no fact (store-off / feature-off, byte-identical). Idempotent by
	// source_key, so re-observing a finished job never double-records.
	EventFacts store.EventFactWriter
	// Protection is apps' protected-environment predicate (w38/m1051); nil
	// means no environments (DB-less), so no service is protected.
	Protection core.AppProtectionReader
	// ShellReadyTimeout bounds how long an ephemeral shell's create waits for
	// its instance to run; 0 is defaultShellReadyTimeout.
	ShellReadyTimeout time.Duration
	// shellPoll is how often that wait reads the instance (tests shorten it).
	shellPoll time.Duration
	// Only Run's serial poll loop accesses the cursor.
	syncCursor store.JobSyncCursor
}

// JobView is the presentation projection of a store.Job: the Render-shaped
// wire output all three adapters render. ServiceID is the service name the
// CLI passes as serviceId.
type JobView struct {
	ID           string
	ServiceID    string
	StartCommand string
	PlanID       string
	Status       string
	CreatedAt    time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
	// Reason is why a failed job failed, empty otherwise.
	Reason string
}

func view(j store.Job) JobView {
	return JobView{
		ID:           j.ID,
		ServiceID:    j.ServiceName,
		StartCommand: j.StartCommand,
		PlanID:       j.PlanID,
		Status:       j.Status,
		CreatedAt:    j.CreatedAt,
		StartedAt:    j.StartedAt,
		FinishedAt:   j.FinishedAt,
		Reason:       j.Reason,
	}
}

// ListFilter narrows List — the neutral shape the REST/GraphQL/MCP adapters
// translate Render's query params into.
type ListFilter struct {
	Statuses       []string
	CreatedBefore  time.Time
	CreatedAfter   time.Time
	StartedBefore  time.Time
	StartedAfter   time.Time
	FinishedBefore time.Time
	FinishedAfter  time.Time
	Cursor         string
	Limit          int
}

func (f ListFilter) candidates() store.JobListFilter {
	return store.JobListFilter{
		Statuses:          f.Statuses,
		CreatedBefore:     f.CreatedBefore,
		CreatedAfter:      f.CreatedAfter,
		StartedBefore:     f.StartedBefore,
		StartedAfter:      f.StartedAfter,
		FinishedBefore:    f.FinishedBefore,
		FinishedAfter:     f.FinishedAfter,
		Cursor:            f.Cursor,
		Limit:             f.Limit,
		IncludeUnfinished: true,
	}
}

// List returns a service's one-off job history, newest first.
func (s *Service) List(ctx context.Context, serviceID string, filter ListFilter) ([]JobView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, serviceID)
	if err != nil {
		return nil, err
	}
	return s.listFetched(ctx, a, serviceID, filter)
}

// listFetched is List for a service the caller already authorized, which
// AuthorizeApp returns only while no delete was accepted. Adapters authorize
// first (AuthorizeAppAs with the List verb) so an unauthorized caller reads
// the authz refusal before any filter argument is judged.
func (s *Service) listFetched(ctx context.Context, a *appv1alpha1.App, serviceID string, filter ListFilter) ([]JobView, error) {
	if s.Store == nil {
		return nil, ErrJobsUnavailable
	}
	appID := store.ManagedAppID(a.Labels)
	key, tenant := jobKey(a, serviceID), tenantOf(a)
	query := filter.candidates()
	limit := query.PageSize()
	out := make([]JobView, 0, min(limit, core.MaxPageLimit))
	for {
		jobs, err := s.Store.ListJobs(ctx, key, tenant, query)
		if err != nil {
			return nil, err
		}
		for _, j := range jobs {
			if unfinished(j) {
				j = s.syncStatus(ctx, appID, a.Namespace, j)
				if !filter.matchesRun(j) {
					continue
				}
			}
			out = append(out, view(j))
			if len(out) == limit {
				return out, nil
			}
		}
		if len(jobs) < query.PageSize() {
			return out, nil
		}
		// Resume after the last candidate scanned. The public cursor stays
		// on the last match, even when a small page skips many candidates.
		query.Cursor = jobs[len(jobs)-1].ID
		query.Limit = core.MaxPageLimit
	}
}

func (f ListFilter) matchesRun(j store.Job) bool {
	within := func(at *time.Time, before, after time.Time) bool {
		if at == nil {
			return before.IsZero() && after.IsZero()
		}
		// pgx encodes timestamptz bounds in microseconds. Use the same
		// precision now as a later list filtering the stored terminal row.
		return (before.IsZero() || at.Before(before.Truncate(time.Microsecond))) &&
			(after.IsZero() || at.After(after.Truncate(time.Microsecond)))
	}
	return (len(f.Statuses) == 0 || slices.Contains(f.Statuses, j.Status)) &&
		within(j.StartedAt, f.StartedBefore, f.StartedAfter) &&
		within(j.FinishedAt, f.FinishedBefore, f.FinishedAfter)
}

// CodeOneOffJobsFreePlan is the stable refusal code for a job on a Free
// service. Render's Free plan does not include one-off jobs: its upgrade dialog
// lists them among what Starter adds (docs/render-artifacts/shell-page.md
// § Free plan). REST answers 400 with the message (Render's codes only),
// GraphQL carries it in extensions.code and MCP prefixes it onto the error.
const CodeOneOffJobsFreePlan = "ONE_OFF_JOBS_REQUIRE_PAID_PLAN"

// ErrOneOffJobsFreePlan refuses a job on a Free service, after authorization.
var ErrOneOffJobsFreePlan = core.NewBadRequestError(
	CodeOneOffJobsFreePlan,
	"one-off jobs are not available on the Free plan; upgrade the service to a paid compute plan to run one",
	map[string]any{"feature": "one-off jobs"},
)

var (
	errStartCommandRequired = fmt.Errorf("%w: startCommand is required", core.ErrBadRequest)
	errNoSuccessfulDeploy   = fmt.Errorf("%w: the service has no successful deploy to run a job on; deploy it first", core.ErrConflict)
	errStaticSiteJob        = fmt.Errorf("%w: a static site runs no instance, so it cannot run a one-off job", core.ErrBadRequest)
)

// jobPlan is a job's plan: Render's id and the compute tier it runs on.
type jobPlan struct{ id, tier string }

// resolvePlan is the plan a job on a runs on: planID when given, which must
// be one of Render's job plans for a's kind, else the plan a's instances run,
// as Render's job "uses the same compute plan as its base service" by
// default. A job is a live feature Free lacks, so it is refused while the
// saved or the running plan is Free (the either-Free check, w6/m795), and a
// plan bex has no nodes for is refused with the plan change's own sentence
// (INSTANCE_TYPE_UNAVAILABLE).
func resolvePlan(a *appv1alpha1.App, planID string) (jobPlan, error) {
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		return jobPlan{}, errStaticSiteJob
	}
	current := cmp.Or(a.RunningTier(), tiers.Compute.Default().ID)
	if !core.PaidPlan(current) || !core.PaidPlan(cmp.Or(a.Spec.Tier, current)) {
		return jobPlan{}, ErrOneOffJobsFreePlan
	}
	cron := a.Spec.Type == appv1alpha1.TypeCronJob
	kind := "web service, private service or background worker"
	if cron {
		kind = "cron job"
	}
	plan := jobPlan{id: planID}
	if planID == "" {
		plan.tier = current
		plan.id, _ = tiers.JobPlanID(current, cron)
		if plan.id == "" {
			// A rung Render lists no job plan of this size for keeps its own
			// Render plan name.
			if t, ok := tiers.Compute.ByID(current); ok {
				plan.id = t.RenderPlan
			}
		}
		return plan, nil
	}
	tier, planCron, ok := tiers.JobPlanTier(planID)
	switch {
	case !ok:
		return jobPlan{}, fmt.Errorf("%w: unknown planId %q; a %s's job takes one of %s", core.ErrBadRequest, planID, kind, strings.Join(tiers.JobPlanIDs(cron), "|"))
	case planCron != cron:
		return jobPlan{}, fmt.Errorf("%w: planId %q is not a %s plan; a %s's job takes one of %s", core.ErrBadRequest, planID, kind, kind, strings.Join(tiers.JobPlanIDs(cron), "|"))
	}
	if err := apps.PausedTierError(tier, current); err != nil {
		return jobPlan{}, err
	}
	plan.tier = tier
	return plan, nil
}

// Create is Render's one-off job create: it records the job and writes the
// AppJob the operator runs. Every refusal comes before anything is written.
func (s *Service) Create(ctx context.Context, serviceID, startCommand, planID string) (JobView, error) {
	// SECURITY (codex round-5 F2): a one-off job runs a caller-supplied command
	// in the service's image, the same sink SetCommands is gated for, so the
	// gate is can_create (developer and up), not can_operate. Deferred audit
	// (w4/m122): a refusal is not a job that started, so only an accepted
	// create is recorded.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, serviceID)
	if err != nil {
		return JobView{}, err
	}
	// The command runs with the service's variables and secret files, so a
	// create also needs what reading them needs.
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return JobView{}, err
	}
	if s.Store == nil {
		return JobView{}, ErrJobsUnavailable
	}
	if strings.TrimSpace(startCommand) == "" {
		return JobView{}, errStartCommandRequired
	}
	plan, err := resolvePlan(a, planID)
	if err != nil {
		return JobView{}, err
	}
	// The base service's most recent successful build: the release serving now.
	// A pure read of the fetched App, so it refuses on its own merits before
	// the billing gates a deployable service meets, in the same pre-write
	// ladder as the command and plan refusals above.
	generation, ok := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision)
	if !ok {
		return JobView{}, errNoSuccessfulDeploy
	}
	if err := s.RequirePlanBilling(ctx, tenantOf(a), plan.tier); err != nil {
		return JobView{}, err
	}
	j, err := s.Store.CreateJob(ctx, store.Job{
		ID: ids.New(ids.Job), ServiceName: jobKey(a, serviceID), TenantID: tenantOf(a),
		StartCommand: startCommand, PlanID: plan.id, Status: store.JobPending,
	})
	if err != nil {
		return JobView{}, err
	}
	job := appJobFor(a, j, plan, generation)
	job.Spec.ConfigSnapshot = true
	job.Finalizers = []string{appv1alpha1.AppJobFinalizer}
	if err := s.submitCommand(ctx, a, job); err != nil {
		// A lost reply to the last write can mean the job is already
		// starting. Leave its outcome and inputs to the operator and sync.
		if !errors.Is(err, errSnapshotUnknown) {
			if failed, ferr := s.Store.ObserveJob(ctx, j.ID, store.JobFailed, nil, nil, store.JobNotStartedReason); ferr == nil {
				s.recordJobRunEnded(ctx, store.ManagedAppID(a.Labels), failed, nil)
			}
		}
		return JobView{}, fmt.Errorf("start job %s: %w", j.ID, err)
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbJobCreate)
	return view(j), nil
}

// appJobFor is the AppJob a job runs as: in its service's namespace, carrying
// its workspace label (bex-api-app-admission binds it to the namespace) and
// owned by the service, so deleting the service deletes its jobs.
func appJobFor(a *appv1alpha1.App, j store.Job, plan jobPlan, generation int64) *appv1alpha1.AppJob {
	job := &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{
			Name: j.ID, Namespace: a.Namespace,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: a.Name, UID: a.UID,
			}},
		},
		Spec: appv1alpha1.AppJobSpec{
			AppName: a.Name, Kind: appv1alpha1.AppJobKindCommand, Command: j.StartCommand,
			Tier: plan.tier, PlanID: plan.id,
			Release: appv1alpha1.AppJobRelease{Generation: generation, Image: a.Status.Image},
		},
	}
	if ws := a.Labels[core.LabelWorkspace]; ws != "" {
		job.Labels = map[string]string{core.LabelWorkspace: ws}
	}
	return job
}

func (s *Service) appJobExists(ctx context.Context, job *appv1alpha1.AppJob) bool {
	return s.Client.Get(ctx, client.ObjectKeyFromObject(job), &appv1alpha1.AppJob{}) == nil
}

// jobKey is the service a job record is filed under: its public srv- id,
// whatever spelling the caller addressed it by. A hand-applied App with no id
// keeps the name it was addressed by, as every record did before w6/m998.
func jobKey(a *appv1alpha1.App, serviceID string) string {
	return cmp.Or(a.Labels[core.LabelAppID], serviceID)
}

func tenantOf(a *appv1alpha1.App) string {
	return cmp.Or(a.Labels[core.LabelTenant], core.DefaultTenant)
}

func unfinished(j store.Job) bool {
	return j.Status == store.JobPending || j.Status == store.JobRunning
}

// Get fetches a single job by id, reading its run first while it is in flight.
func (s *Service) Get(ctx context.Context, serviceID, jobID string) (JobView, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanViewActivity, serviceID)
	if err != nil {
		return JobView{}, err
	}
	if s.Store == nil {
		return JobView{}, ErrJobsUnavailable
	}
	j, err := s.Store.GetJob(ctx, jobKey(a, serviceID), tenantOf(a), jobID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return JobView{}, core.NotFound("job")
		}
		return JobView{}, err
	}
	if unfinished(j) {
		j = s.syncStatus(ctx, store.ManagedAppID(a.Labels), a.Namespace, j)
	}
	return view(j), nil
}

// Cancel cancels a pending or running job: it deletes the job's AppJob, whose
// finalizer stops its run, and marks the record canceled. Canceling a job that
// already ended is a 409. The run is read first, so a canceled job keeps its
// start and is billed up to its cancel.
func (s *Service) Cancel(ctx context.Context, serviceID, jobID string) (JobView, error) {
	// Deferred audit (w4/m122): canceling an already-terminal job is a 409, and
	// that is the common mistake — a UI showing a stale row.
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, serviceID)
	if err != nil {
		return JobView{}, err
	}
	if s.Store == nil {
		return JobView{}, ErrJobsUnavailable
	}
	j, err := s.Store.GetJob(ctx, jobKey(a, serviceID), tenantOf(a), jobID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return JobView{}, core.NotFound("job")
		}
		return JobView{}, err
	}
	if !unfinished(j) {
		return JobView{}, fmt.Errorf("%w: job %q is already %s", core.ErrConflict, jobID, j.Status)
	}
	job, err := s.readAppJob(ctx, a.Namespace, j.ID)
	if err != nil {
		return JobView{}, err
	}
	now := s.Now()
	if job == nil && j.CancelRequestedAt == nil && now.Sub(j.CreatedAt) < appJobGrace && j.Status == store.JobPending {
		// Create writes the row first. Closing it here could leave the
		// command it is about to submit running without a record.
		return JobView{}, fmt.Errorf("%w: job %q is still being submitted, retry cancel", core.ErrConflict, jobID)
	}
	canceled, err := s.reconcile(ctx, store.ManagedAppID(a.Labels), j, job, now, true)
	if err != nil {
		return JobView{}, err
	}
	if canceled.Status != store.JobCanceled || (job != nil && job.Status.Phase.Terminal()) {
		return JobView{}, fmt.Errorf("%w: job %q is already %s", core.ErrConflict, jobID, canceled.Status)
	}
	s.RecordAppConfigChanged(ctx, a, core.AuditVerbJobCancel)
	return view(canceled), nil
}

func (s *Service) readAppJob(ctx context.Context, namespace, id string) (*appv1alpha1.AppJob, error) {
	job := &appv1alpha1.AppJob{}
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: id}, job); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	return job, nil
}

// Read-side sync is best-effort. A brief cluster or store outage must not
// fail a list or get. Cancel itself must surface errors.
func (s *Service) syncStatus(ctx context.Context, appID, namespace string, j store.Job) store.Job {
	job, err := s.readAppJob(ctx, namespace, j.ID)
	if err != nil {
		return j
	}
	updated, _ := s.reconcile(ctx, appID, j, job, s.Now(), false)
	return updated
}

// appJobGrace is how long a record may have no AppJob before its run counts as
// lost: Create writes the record a moment before the AppJob.
const appJobGrace = 2 * time.Minute

// reconcile returns the last known state even on failure. A read or a
// background pass resumes an interrupted cancellation just as a retry does.
func (s *Service) reconcile(ctx context.Context, appID string, j store.Job, job *appv1alpha1.AppJob, now time.Time, cancel bool) (store.Job, error) {
	var updated store.Job
	var err error
	switch {
	case job == nil && (j.CancelRequestedAt != nil || now.Sub(j.CreatedAt) >= appJobGrace):
		updated, err = s.Store.FinishMissingJob(ctx, j.ID)
	case job != nil && job.Status.Phase.Terminal():
		updated, err = s.observeRun(ctx, j, job)
	case cancel || j.CancelRequestedAt != nil:
		updated, job, err = s.stopRun(ctx, j, job, now)
	case job == nil:
		return j, nil
	default:
		updated, err = s.observeRun(ctx, j, job)
	}
	if errors.Is(err, store.ErrNotFound) {
		// A concurrent observer won the terminal write.
		updated, err = s.Store.GetJob(ctx, j.ServiceName, j.TenantID, j.ID)
	} else if err == nil {
		s.recordJobRunEnded(ctx, appID, updated, job)
	}
	if err != nil {
		return j, err
	}
	return updated, nil
}

func (s *Service) observeRun(ctx context.Context, j store.Job, job *appv1alpha1.AppJob) (store.Job, error) {
	status := storeStatus(job.Status.Phase)
	started := timeOrNil(job.Status.StartedAt)
	if status == j.Status && (j.StartedAt != nil || started == nil) {
		return j, nil
	}
	return s.Store.ObserveJob(ctx, j.ID, status, started, timeOrNil(job.Status.FinishedAt), cmp.Or(job.Status.Message, job.Status.Reason))
}

// Only an accepted delete (or an already absent AppJob) closes the record.
// Returns the terminal AppJob only when a conflict saw it already ended, so
// recordJobRunEnded keeps its failure metadata; nil otherwise.
func (s *Service) stopRun(ctx context.Context, j store.Job, job *appv1alpha1.AppJob, now time.Time) (store.Job, *appv1alpha1.AppJob, error) {
	var started *time.Time
	if job != nil {
		started = timeOrNil(job.Status.StartedAt)
	}
	if j.CancelRequestedAt == nil || j.StartedAt == nil && started != nil {
		var err error
		j, err = s.Store.RequestJobCancel(ctx, j.ID, started, now)
		if err != nil {
			return j, nil, err
		}
	}
	if job != nil && job.DeletionTimestamp.IsZero() {
		// A newer status could include a start or a genuine completion.
		err := s.Client.Delete(ctx, job, client.Preconditions{UID: &job.UID, ResourceVersion: &job.ResourceVersion})
		if apierrors.IsConflict(err) {
			current, getErr := s.readAppJob(ctx, job.Namespace, j.ID)
			if getErr != nil {
				return j, nil, getErr
			}
			switch {
			case current == nil:
				updated, ferr := s.Store.FinishMissingJob(ctx, j.ID)
				return updated, nil, ferr
			case current.Status.Phase.Terminal():
				updated, oerr := s.observeRun(ctx, j, current)
				return updated, current, oerr
			case !current.DeletionTimestamp.IsZero():
				started = timeOrNil(current.Status.StartedAt)
				err = nil
			}
		}
		if err != nil && !apierrors.IsNotFound(err) {
			return j, nil, fmt.Errorf("cancel job %s: %w", j.ID, err)
		}
	}
	updated, err := s.Store.ObserveJob(ctx, j.ID, store.JobCanceled, started, j.CancelRequestedAt, "")
	return updated, nil, err
}

// storeStatus maps an AppJob's phase to Render's job status.
func storeStatus(phase appv1alpha1.AppJobPhase) string {
	switch phase {
	case appv1alpha1.AppJobRunning:
		return store.JobRunning
	case appv1alpha1.AppJobSucceeded:
		return store.JobSucceeded
	case appv1alpha1.AppJobFailed:
		return store.JobFailed
	case appv1alpha1.AppJobCanceled:
		return store.JobCanceled
	}
	return store.JobPending
}

func timeOrNil(t *metav1.Time) *time.Time {
	if t == nil {
		return nil
	}
	return new(t.UTC())
}

// syncBatch bounds each database read during a sweep.
const syncBatch = 500

// syncInterval is how often Run records the runs of jobs nobody reads.
const syncInterval = 30 * time.Second

// Run records the runs of jobs still pending or running, so a job's record
// says when it started and ended even when nobody reads it before its AppJob
// is gone: billing reads those times (w6/m998 t005). A no-op without the
// store.
func (s *Service) Run(ctx context.Context) {
	if s.Store == nil || s.Client == nil {
		return
	}
	core.Poll(ctx, "jobs: syncing one-off job runs", syncInterval, s.syncOnce)
}

// syncOnce walks the unfinished rows as of the start of a sweep, sharing
// one cluster list across pages. A slow poll or a failed page read resumes
// after the last complete page on the next tick.
func (s *Service) syncOnce(ctx context.Context) error {
	now := s.Now()
	cursor := s.syncCursor
	if cursor.Through.IsZero() {
		cursor.Through = now
	}
	var byID map[string]*appv1alpha1.AppJob
	for {
		pending, err := s.Store.ListUnfinishedJobs(ctx, cursor, syncBatch)
		if err != nil {
			return err
		}
		if len(pending) != 0 && byID == nil {
			var list appv1alpha1.AppJobList
			if err := s.Client.List(ctx, &list); err != nil {
				return fmt.Errorf("list AppJobs: %w", err)
			}
			byID = make(map[string]*appv1alpha1.AppJob, len(list.Items))
			for i := range list.Items {
				byID[list.Items[i].Name] = &list.Items[i]
			}
		}
		for _, j := range pending {
			if err := ctx.Err(); err != nil {
				return err
			}
			s.syncJob(ctx, j, byID[j.ID], now)
		}
		if len(pending) < syncBatch {
			s.syncCursor = store.JobSyncCursor{}
			return nil
		}
		last := pending[len(pending)-1]
		cursor.AfterCreatedAt, cursor.AfterID = last.CreatedAt, last.ID
		s.syncCursor = cursor
		if s.Now().Sub(now) >= syncInterval {
			return nil
		}
	}
}

func (s *Service) syncJob(ctx context.Context, j store.Job, job *appv1alpha1.AppJob, now time.Time) {
	// Another workspace's object cannot stand in for this job.
	if job != nil && job.Labels[core.LabelWorkspace] != "" && job.Labels[core.LabelWorkspace] != j.TenantID {
		job = nil
	}
	if j.Kind == store.JobKindShell {
		s.observeShell(ctx, j, job, now)
		return
	}
	appID := ""
	if ids.IsServiceID(j.ServiceName) {
		appID = j.ServiceName
	}
	_, _ = s.reconcile(ctx, appID, j, job, now, false)
}

// recordJobRunEnded appends the observed job_run_ended fact when a one-off job
// ends succeeded, failed or canceled — the completion beat that, unlike
// Create/Cancel, is not an authorized API write. Render's Job Run Ended status
// is the job status enum, canceled included (as Cron Job Run Ended's is); a
// cancel also keeps its job_canceled audit event. Idempotent by source_key, so re-observing
// a finished job (or a Create-failure that races the same close) never
// double-records. Best-effort: a store error is logged, never surfaced.
func (s *Service) recordJobRunEnded(ctx context.Context, appID string, j store.Job, job *appv1alpha1.AppJob) {
	if s.EventFacts == nil || appID == "" {
		return
	}
	var status string
	switch j.Status {
	case store.JobSucceeded:
		status = store.EventStatusSucceeded
	case store.JobFailed:
		status = store.EventStatusFailed
	case store.JobCanceled:
		status = store.EventStatusCanceled
	default:
		return
	}
	at := s.Now().UTC()
	if j.FinishedAt != nil {
		at = j.FinishedAt.UTC()
	}
	fact := store.ServiceEventFact{
		SourceKey: store.JobRunEndedKey(j.ID),
		AppID:     appID,
		Type:      store.EventFactJobRunEnded,
		At:        at,
		Status:    status,
	}
	if status == store.EventStatusFailed && job != nil {
		fact.ReasonCode = store.RunFailureReasonCode(job.Status.Reason)
		switch fact.ReasonCode {
		case store.EventReasonNonZeroExit:
			fact.ExitCode = job.Status.ExitCode
		case store.EventReasonOOMKilled:
			fact.ExitCode = job.Status.ExitCode
			fact.MemoryLimit = job.Status.MemoryLimit
		case store.EventReasonEvicted:
			if job.Status.EvictionReason != "" {
				fact.Message = store.EvictionReason(job.Status.EvictionReason)
			}
		}
	}
	if _, err := s.EventFacts.InsertServiceEventFact(ctx, fact); err != nil {
		log.Printf("events: record job run ended for %s: %v", j.ID, err)
	}
}

// statusVocabulary is Render's job status enum in its order.
var statusVocabulary = []string{store.JobPending, store.JobRunning, store.JobSucceeded, store.JobFailed, store.JobCanceled}

// StatusValid reports whether s is one of the Render job status values.
func StatusValid(s string) bool {
	return slices.Contains(statusVocabulary, s)
}

// FilterFromStrings builds a ListFilter from string-typed values coming from
// REST query params or GraphQL/MCP args. All time fields accept RFC3339 and
// are nil when omitted (a bound sent empty is refused);
// statuses is a list of JobStatus strings. Cursor flows through unchanged.
//
// A NEGATIVE limit is rejected here, not in each adapter, so every surface is
// covered by construction — this is the backstop, and MCP has no other guard.
// Zero stays legal: it is how an omitted limit arrives, and an adapter that
// can still see presence reads an explicit one as the first 1000
// (core.ZeroFirstThousand). See core.ErrLimitNotPositive for why these lists
// reject rather than clamp.
func FilterFromStrings(statuses []string, createdBefore, createdAfter, startedBefore, startedAfter, finishedBefore, finishedAfter *string, cursor string, limit int) (ListFilter, error) {
	// A time that does not parse is judged first, in Render's filter parser's
	// words, as REST's gate judges it (core.FilterFieldTimes, w6/417).
	times, err := core.FilterFieldTimes.ParseArgs(
		[]string{"createdBefore", "createdAfter", "startedBefore", "startedAfter", "finishedBefore", "finishedAfter"},
		[]*string{createdBefore, createdAfter, startedBefore, startedAfter, finishedBefore, finishedAfter})
	if err != nil {
		return ListFilter{}, err
	}
	if err := core.CheckBareCursor(cursor, nil, ids.Job); err != nil {
		return ListFilter{}, err
	}
	if limit < 0 {
		return ListFilter{}, core.ErrLimitNotPositive
	}
	if i := slices.IndexFunc(statuses, func(s string) bool { return !StatusValid(s) }); i >= 0 {
		return ListFilter{}, errUnknownJobStatus(statuses[i])
	}
	f := ListFilter{Statuses: core.ListValues(statuses), Cursor: cursor, Limit: limit,
		CreatedBefore: times[0], CreatedAfter: times[1], StartedBefore: times[2], StartedAfter: times[3],
		FinishedBefore: times[4], FinishedAfter: times[5]}
	for _, w := range []struct {
		name          string
		before, after time.Time
	}{{"created", f.CreatedBefore, f.CreatedAfter}, {"started", f.StartedBefore, f.StartedAfter}, {"finished", f.FinishedBefore, f.FinishedAfter}} {
		if err := (core.TimeWindow{Before: w.before, After: w.after}).Validate(w.name+"Before", w.name+"After"); err != nil {
			return ListFilter{}, err
		}
	}
	return f, nil
}

// errUnknownJobStatus is Render's refusal of a job status it does not know,
// one in another case (`Running`), a blank piece and a padded one included
// (read live 2026-12-25, w6/422): 400 `invalid job status: <v>`, the first
// such status named, after the limit and before a zero limit's rows and an
// inverted window. It repeats the status only when it is made of an id's
// characters (core.IDCharacters, ADR006), where Render repeats it as sent.
func errUnknownJobStatus(status string) error {
	return core.BadRequestSentence("invalid job status" + core.RepeatedID(": ", status))
}
