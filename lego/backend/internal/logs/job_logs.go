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

package logs

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// job_logs.go reads a one-off job's lines by its id (w6/m998): Render's logs
// `resource` takes "the id of a server, cronjob, job, …". A job's pod runs its
// service's image under the service's app label, and the log shipper files its
// lines under the job's id (app_id, from app.bex.co/job), so the read is the
// service's streams narrowed to exactly that id: the job's lines, never the
// service's own, which a read of the service keeps (their app_id is the
// service's). A job is read through its service: a caller who cannot read the
// service's logs, or a job of another workspace, is answered as an id that
// names nothing.

// JobLookup reads a job by its id alone.
type JobLookup interface {
	JobByID(ctx context.Context, jobID string) (store.Job, error)
}

func isJobResource(resource string) bool {
	kind, ok := ids.KindOf(resource)
	return ok && kind == ids.Job
}

// authorizeJobOwner authorizes the caller to read jobID's lines and answers
// its service. Every refusal is the one an unknown id gets, so a job's
// existence in another workspace is never told.
func (s *Service) authorizeJobOwner(ctx context.Context, jobID string) (*appv1alpha1.App, error) {
	if s.Jobs != nil {
		j, err := s.Jobs.JobByID(ctx, jobID)
		switch {
		case err == nil:
			app, err := s.AuthorizeApp(ctx, core.RelCanViewLogs, j.ServiceName)
			if err == nil && cmp.Or(app.Labels[core.LabelTenant], core.DefaultTenant) == j.TenantID {
				return app, nil
			}
		case !errors.Is(err, store.ErrNotFound):
			return nil, err
		}
	}
	if _, err := s.AuthorizeApp(ctx, core.RelCanViewLogs, jobID); err != nil && !errors.Is(err, core.ErrNotFound) {
		return nil, err
	}
	return nil, core.NotFound("job")
}

// jobWorkspace reads the workspace holding the one-off job jobID names,
// unscoped: "" for one it cannot find (Service.resourceWorkspace).
func (s *Service) jobWorkspace(ctx context.Context, jobID string) (string, error) {
	if s.Jobs == nil {
		return "", nil
	}
	j, err := s.Jobs.JobByID(ctx, jobID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	return j.TenantID, err
}

// scopeToJob points q at jobID's lines in app's streams, and reports whether
// q can match any: a job writes only app lines, from its one pod, which carry
// no instance (matchesInstancelessAppLines).
func (q *LogQuery) scopeToJob(app *appv1alpha1.App, jobID string) bool {
	if !q.matchesInstancelessAppLines() {
		return false
	}
	q.Instance = nil // a negated filter, which excludes none of its lines
	q.App = app.Name
	q.appID = jobID
	q.job = true
	q.notBefore = time.Time{}
	q.Types = []string{LogTypeApp}
	return true
}

// jobTarget authorizes and scopes q for a job read, answering the job's
// service, whose namespace its streams are in. ok is false when q can match
// nothing.
func (s *Service) jobTarget(ctx context.Context, q *LogQuery) (app *appv1alpha1.App, ok bool, err error) {
	jobID := q.App
	if app, err = s.authorizeJobOwner(ctx, jobID); err != nil {
		return nil, false, err
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return nil, false, err
	}
	ok, err = s.jobTargetRest(ctx, q, app, jobID)
	return app, ok, err
}

// jobTargetRest is jobTarget past authorization and the sandbox-filter
// refusal: it validates and scopes q for an already-authorized job read.
// jobLogLabelValues enters here after its own authorization, so it can
// judge the label between the two steps without authorizing twice.
func (s *Service) jobTargetRest(ctx context.Context, q *LogQuery, app *appv1alpha1.App, jobID string) (bool, error) {
	if err := q.validate(); err != nil {
		return false, err
	}
	if !q.scopeToJob(app, jobID) {
		return false, nil
	}
	if err := s.applyWorkspacePlan(ctx, app, q, true); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) queryJobLogs(ctx context.Context, q LogQuery) ([]LogEntry, error) {
	jobID := q.App
	app, ok, err := s.jobTarget(ctx, &q)
	if err != nil || !ok {
		return []LogEntry{}, err
	}
	if s.History == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	entries, err := s.History(ctx, app.Namespace, q.normalized())
	return labelHistory(entries, err, jobID)
}

// jobLogLabelValues discovers a one-off job's type by day (labelValue). Its
// lines carry no instance (namesNoInstances), so it lists none.
func (s *Service) jobLogLabelValues(ctx context.Context, label string, q LogQuery, fromLines []string) ([]labelValue, error) {
	jobID := q.App
	app, err := s.authorizeJobOwner(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if err := q.refuseSandboxFilters(); err != nil {
		return nil, err
	}
	if err := checkLabel(label); err != nil {
		return nil, err
	}
	ok, err := s.jobTargetRest(ctx, &q, app, jobID)
	if err != nil {
		return nil, err
	}
	if _, isListed := listedValues(label); isListed {
		return nil, nil // orderedValues answers its fixed list
	}
	if !ok || label == LabelInstance || !slices.Contains(fromLines, label) {
		// A job runs no build, and its lines carry no instance, task, sandbox
		// or text (labelValues).
		return nil, nil
	}
	if s.LabelValues == nil {
		return nil, core.ErrLogStoreUnavailable
	}
	return s.readValues(ctx, app.Namespace, label, q.valuesQuery())
}

// followJobLogs tails a job's lines from the store, as a sandbox group's are
// tailed (storeTailState). It re-checks the caller's access to the job's
// service as a service's tail does, and, like one, ends without a reason when
// that access is gone.
func (s *Service) followJobLogs(ctx context.Context, q LogQuery, emit func(LogEntry) error, heartbeat func() error) error {
	jobID := q.App
	q.Since = s.storeTailSince(q)
	app, ok, err := s.jobTarget(ctx, &q)
	if err != nil {
		return err
	}
	if s.History == nil {
		return core.ErrLogStoreUnavailable
	}
	namespace, name := app.Namespace, app.Name
	ctx, stopWatchdog := core.WithRevalidation(ctx, s.revalidateInterval(), s.withKeyGrant(func(ctx context.Context) error {
		return s.revalidateTailTarget(ctx, namespace, name)
	}))
	defer stopWatchdog()
	st := newStoreTailState(q, "")
	err = s.runStoreTail(ctx, func() (bool, error) {
		if !ok {
			return false, nil
		}
		return s.drainStoreTail(ctx, namespace, jobID, st, emit)
	}, heartbeat)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
