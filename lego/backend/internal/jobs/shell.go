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

package jobs

import (
	"cmp"
	"context"
	"fmt"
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

// shell.go is Render's ephemeral shell instance (render.com/docs/ssh §
// Ephemeral shell instances, w6/m1000): POST /v1/services/{id}/ephemeral-shell
// starts a temporary instance of a paid service's latest build, which takes no
// traffic and runs no start command, and answers its id. The pinned CLI then
// dials `<id>.<serviceId>` on the SSH gateway, which deletes the instance when
// the connection ends. Like a one-off job, the instance is an AppJob (kind
// shell) the operator runs; bex-api writes it and never creates a Pod. The
// instance is billed for its connection (a `jobs` row of kind shell, which the
// usage meter bills at the plan's per-second rate beside one-off jobs).

// CodeEphemeralShellsFreePlan is the stable refusal code for an ephemeral
// shell on a Free service: Render's "require a compatible service running on a
// paid compute plan". REST answers 400 with the message.
const CodeEphemeralShellsFreePlan = "EPHEMERAL_SHELLS_REQUIRE_PAID_PLAN"

// ErrEphemeralShellsFreePlan refuses an ephemeral shell on a Free service,
// after authorization.
var ErrEphemeralShellsFreePlan = core.NewBadRequestError(
	CodeEphemeralShellsFreePlan,
	"ephemeral shell instances require a service running on a paid compute plan; upgrade the service to a paid compute plan to open one",
	map[string]any{"feature": "ephemeral shells"},
)

var (
	errShellNeedsInstances = fmt.Errorf("%w: ephemeral shell instances are available for web services, private services and background workers", core.ErrBadRequest)
	errShellSuspended      = fmt.Errorf("%w: ephemeral shell instances are unavailable while the service is suspended; resume it first", core.ErrConflict)
	errShellNoDeploy       = fmt.Errorf("%w: the service has no successful deploy to start an ephemeral instance from; deploy it first", core.ErrConflict)
)

const (
	// defaultShellReadyTimeout is how long a create waits for the instance to
	// run, so the CLI's SSH dial that follows finds it up. A first pull of the
	// image on a node is the long part.
	defaultShellReadyTimeout = 90 * time.Second
	defaultShellPoll         = time.Second
	// shellConnectGrace is how long an instance nobody connected to may live:
	// a client that gave up after the create must not leave it running, and
	// billed for its lifetime, until its 24-hour deadline.
	shellConnectGrace = 10 * time.Minute
)

// shellPlan resolves the plan an ephemeral shell runs on: plan when given
// (Render's --plan, resolved as a plan change resolves it), else the plan the
// service's instances run. Every refusal comes before anything is written.
// cron is a cron job's Shell page (w6/m1001), the one use of a shell on a
// cron job: Render's `--ephemeral` refuses it, so it is never asked for one.
func shellPlan(a *appv1alpha1.App, plan string, cron bool) (jobPlan, error) {
	switch a.Spec.Type {
	case appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService, appv1alpha1.TypeBackgroundWorker:
		if cron {
			return jobPlan{}, errShellNeedsInstances
		}
	case appv1alpha1.TypeCronJob:
		if !cron {
			return jobPlan{}, errShellNeedsInstances
		}
	default:
		return jobPlan{}, errShellNeedsInstances
	}
	current := cmp.Or(a.RunningTier(), tiers.Compute.Default().ID)
	if !core.PaidPlan(current) || !core.PaidPlan(cmp.Or(a.Spec.Tier, current)) {
		return jobPlan{}, ErrEphemeralShellsFreePlan
	}
	if a.Spec.Suspended {
		return jobPlan{}, errShellSuspended
	}
	tier := current
	if plan != "" {
		var err error
		if tier, err = apps.ShellTier(a.Spec.Type, plan, current); err != nil {
			return jobPlan{}, err
		}
		if !core.PaidPlan(tier) {
			return jobPlan{}, ErrEphemeralShellsFreePlan
		}
	}
	out := jobPlan{tier: tier}
	out.id, _ = tiers.JobPlanID(tier, cron)
	if out.id == "" {
		if t, ok := tiers.Compute.ByID(tier); ok {
			out.id = t.RenderPlan
		}
	}
	return out, nil
}

// CreateEphemeralShell is Render's ephemeral shell create: it starts an
// instance of the service's latest successful build on plan (the service's own
// when empty), waits for it to run, and answers its id. Every check on the
// caller (authorizeEphemeralShell) comes before any job row or AppJob. Once the
// instance runs, the create records Render's CreateEphemeralShellEvent (w2/138);
// the connection that follows records its own StartShellEvent and EndShellEvent.
func (s *Service) CreateEphemeralShell(ctx context.Context, serviceID, plan string) (string, error) {
	a, err := s.authorizeEphemeralShell(ctx, serviceID)
	if err != nil {
		return "", err
	}
	return s.createEphemeralShellFetched(ctx, a, serviceID, plan)
}

// authorizeEphemeralShell is every check an ephemeral shell's caller must
// pass, shared by CreateEphemeralShell and the REST handler (which authorizes
// before decoding the optional JSON body), and answers the service. The export
// class comes first (ADR012 §7): an app a person connected over OAuth starts no
// shell instance, as on Render. Then, as for CreateShellSession and
// ResolveSSHSession: can_view_sensitive, asked again uncached, the Admin a
// Protected Environment needs, and the scoped API key action pair. The As seam
// names the audit verb, whichever of the two called.
func (s *Service) authorizeEphemeralShell(ctx context.Context, serviceID string) (*appv1alpha1.App, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return nil, err
	}
	a, err := s.AuthorizeAppAs(ctx, core.AuditVerbCreateEphemeralShell, core.RelCanViewSensitive, serviceID)
	if err != nil {
		return nil, err
	}
	if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil {
		return nil, err
	}
	if err := core.RequireAppAdmin(ctx, s.Protection, a, "shell", func() error {
		return s.AuthorizeAppFresh(ctx, core.RelCanManage, a)
	}); err != nil {
		return nil, err
	}
	// A bex API key starts an ephemeral instance only when its grant covers
	// the pair the connection needs (apps.ShellKeyActions, w33/m974): native
	// SSH admits a key's owner only under the same pair, so a key it would
	// refuse must not leave a billed instance behind.
	if err := s.RequireMissingKeyGrants(ctx, apps.ShellKeyActions...); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Service) createEphemeralShellFetched(ctx context.Context, a *appv1alpha1.App, serviceID, plan string) (string, error) {
	j, err := s.prepareAndStartShell(ctx, a, serviceID, plan, false)
	if err != nil {
		return "", err
	}
	if err := s.awaitShell(ctx, a.Namespace, j.ID); err != nil {
		// Whatever ended the wait, the instance goes: nothing was told its id.
		s.endShell(context.WithoutCancel(ctx), a.Namespace, j)
		return "", err
	}
	service := core.AppPublicID(a)
	s.RecordEphemeralShellCreated(ctx, tenantOf(a), service, apps.EphemeralShellUsername(j.ID, service))
	return j.ID, nil
}

// prepareAndStartShell runs the pre-write checks shared by ephemeral and cron
// shells — store availability, plan/type/suspension validation, billing and
// payment-method enforcement, and an active release — before writing any job
// row or AppJob.
func (s *Service) prepareAndStartShell(ctx context.Context, a *appv1alpha1.App, serviceID, plan string, cron bool) (store.Job, error) {
	if s.Store == nil {
		return store.Job{}, ErrJobsUnavailable
	}
	p, err := shellPlan(a, plan, cron)
	if err != nil {
		return store.Job{}, err
	}
	// The no-deploy refusal is a pure read of the fetched App, so it answers
	// on its own merits before the billing gate, as jobs.Create's does.
	generation, ok := appv1alpha1.RevisionGeneration(a.Status.ActiveRevision)
	if !ok {
		return store.Job{}, errShellNoDeploy
	}
	if err := s.RequirePlanBilling(ctx, tenantOf(a), p.tier); err != nil {
		return store.Job{}, err
	}
	return s.startShell(ctx, a, serviceID, p, generation)
}

// startShell records a shell and writes the AppJob the operator runs it as.
func (s *Service) startShell(ctx context.Context, a *appv1alpha1.App, serviceID string, p jobPlan, generation int64) (store.Job, error) {
	j, err := s.Store.CreateJob(ctx, store.Job{
		ID: ids.New(ids.Shell), ServiceName: jobKey(a, serviceID), TenantID: tenantOf(a),
		PlanID: p.id, Status: store.JobPending, Kind: store.JobKindShell,
	})
	if err != nil {
		return store.Job{}, err
	}
	shell := appShellFor(a, j, p, generation)
	if err := s.Client.Create(ctx, shell); err != nil && !s.appJobExists(ctx, shell) {
		s.finishShellRecord(ctx, j, nil, store.JobFailed, nil, nil)
		return store.Job{}, fmt.Errorf("start ephemeral shell %s: %w", j.ID, err)
	}
	return j, nil
}

// startCronShell starts the temporary instance a cron job's Shell page opens
// (render.com/docs/ssh: "spins up a new, temporary instance of the service",
// with the cron job's latest build and configuration, and without running its
// command). a is the cron job, already authorized by the caller for a shell
// (apps.CreateShellSession); the instance is billed at the cron plan's rate
// for the connection that follows, as an ephemeral shell is. It answers the
// shell's id without waiting: the gateway holds the browser's terminal until
// the instance runs, and deletes it when the terminal closes.
func (s *Service) startCronShell(ctx context.Context, a *appv1alpha1.App) (string, error) {
	j, err := s.prepareAndStartShell(ctx, a, a.Name, "", true)
	if err != nil {
		return "", err
	}
	return j.ID, nil
}

// CronShellStarter is a method value, not a verb: it authorizes nothing, the
// caller having passed the shell's own gate.
func (s *Service) CronShellStarter() func(context.Context, *appv1alpha1.App) (string, error) {
	return s.startCronShell
}

// appShellFor is the AppJob a shell runs as (appJobFor's, of kind shell).
func appShellFor(a *appv1alpha1.App, j store.Job, plan jobPlan, generation int64) *appv1alpha1.AppJob {
	job := appJobFor(a, j, plan, generation)
	job.Spec.Kind = appv1alpha1.AppJobKindShell
	job.Spec.Command = ""
	return job
}

// awaitShell waits until the shell's instance runs, the instance ends, or the
// wait's bound passes.
func (s *Service) awaitShell(ctx context.Context, namespace, id string) error {
	timeout := cmp.Or(s.ShellReadyTimeout, defaultShellReadyTimeout)
	poll := cmp.Or(s.shellPoll, defaultShellPoll)
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		job := &appv1alpha1.AppJob{}
		err := s.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: id}, job)
		switch {
		case err == nil && job.Status.Phase == appv1alpha1.AppJobRunning && job.Status.PodName != "":
			return nil
		case err == nil && job.Status.Phase.Terminal():
			return fmt.Errorf("%w: the ephemeral instance could not start: %s", core.ErrConflict, cmp.Or(job.Status.Message, job.Status.Reason))
		case err != nil && !apierrors.IsNotFound(err) && ctx.Err() == nil:
			// A brief read failure is waited out, bounded by the deadline.
		case ctx.Err() != nil:
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return core.Unavailable(fmt.Sprintf("the ephemeral instance did not start within %s; try again", timeout))
		case <-tick.C:
		}
	}
}

// endShell ends a shell nobody will use: it records what its instance ran
// (a pod that started is billed for its lifetime) and deletes the AppJob.
func (s *Service) endShell(ctx context.Context, namespace string, j store.Job) {
	job := &appv1alpha1.AppJob{}
	key := client.ObjectKey{Namespace: namespace, Name: j.ID}
	if err := s.Client.Get(ctx, key, job); err != nil {
		job = nil
	}
	s.finishShellRecord(ctx, j, job, store.JobCanceled, nil, nil)
	s.deleteShell(ctx, namespace, j.ID)
}

// finishShellRecord ends a shell's record. A connected shell is billed from
// its connection's start to its end (started, finished); one nobody connected
// to, from its instance's start to its end, so a client that never connects
// does not run for free.
func (s *Service) finishShellRecord(ctx context.Context, j store.Job, job *appv1alpha1.AppJob, status string, started, finished *time.Time) {
	if started == nil && job != nil {
		started, finished = timeOrNil(job.Status.StartedAt), cmp.Or(finished, timeOrNil(job.Status.FinishedAt))
	}
	if finished == nil {
		finished = new(s.Now().UTC())
	}
	// A record already ended answers ErrNotFound; either way it is as recorded.
	_, _ = s.Store.ObserveJob(ctx, j.ID, status, started, finished, "")
}

// observeShell is the sync of one shell's record: what its SSH connection and
// its instance show. The gateway deletes the instance when the connection
// ends; bex-api records the connection's times, ends the record, and cleans
// up after a gateway that never did (an instance left past its connection, one
// nobody connected to, an expired one).
func (s *Service) observeShell(ctx context.Context, j store.Job, job *appv1alpha1.AppJob, now time.Time) {
	connStart, connEnd, connected, err := s.Store.SSHSessionByInstance(ctx, j.ServiceName, apps.EphemeralShellUsername(j.ID, j.ServiceName))
	if err != nil {
		return
	}
	gone := job == nil || job.Status.Phase.Terminal()
	switch {
	case connected && connEnd != nil:
		s.finishShellRecord(ctx, j, nil, store.JobSucceeded, &connStart, connEnd)
		if job != nil {
			s.deleteShell(ctx, job.Namespace, j.ID)
		}
	case connected && gone:
		// The instance ended under a connection the gateway never closed
		// (a crashed gateway, the 24-hour deadline): the connection ran until
		// then.
		var finished *time.Time
		if job != nil {
			finished = timeOrNil(job.Status.FinishedAt)
		}
		s.finishShellRecord(ctx, j, nil, store.JobSucceeded, &connStart, finished)
	case connected:
		if j.StartedAt == nil {
			// Open: billed from the connection's start to the window's end.
			_, _ = s.Store.ObserveJob(ctx, j.ID, store.JobRunning, &connStart, nil, "")
		}
	case gone:
		if job == nil && now.Sub(j.CreatedAt) < appJobGrace {
			return
		}
		s.finishShellRecord(ctx, j, job, store.JobFailed, nil, nil)
	case now.Sub(j.CreatedAt) > shellConnectGrace:
		s.finishShellRecord(ctx, j, job, store.JobCanceled, nil, nil)
		if job != nil {
			s.deleteShell(ctx, job.Namespace, j.ID)
		}
	}
}

// deleteShell deletes a shell's AppJob; one already gone is as intended.
func (s *Service) deleteShell(ctx context.Context, namespace, id string) {
	_ = s.Client.Delete(ctx, &appv1alpha1.AppJob{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: id}})
}
