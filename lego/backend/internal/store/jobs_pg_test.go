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
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/id"
)

// w6/m998: a one-off job's record keeps its run's own start and end, which
// billing reads; an ended record never changes again.
func TestPGJobRunsAreRecordedAsTheyRan(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, service := seedDiskApp(t, ctx, s)
	create := func(status string) Job {
		t.Helper()
		j, err := s.CreateJob(ctx, Job{ID: id.New(id.Job), ServiceName: service, TenantID: tenant, StartCommand: "echo hi", PlanID: "plan-srv-006", Status: status})
		if err != nil {
			t.Fatal(err)
		}
		if j.CreatedAt.IsZero() {
			t.Fatal("CreateJob returned no createdAt")
		}
		return j
	}
	started := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	finished := started.Add(90 * time.Second)

	ran := create(JobPending)
	got, err := s.ObserveJob(ctx, ran.ID, JobRunning, &started, nil, "")
	if err != nil || got.Status != JobRunning || !got.StartedAt.Equal(started) || got.FinishedAt != nil {
		t.Fatalf("running = %+v, %v", got, err)
	}
	// A later observation without a start keeps the recorded one.
	got, err = s.ObserveJob(ctx, ran.ID, JobSucceeded, nil, &finished, "")
	if err != nil || got.Status != JobSucceeded || !got.StartedAt.Equal(started) || !got.FinishedAt.Equal(finished) {
		t.Fatalf("succeeded = %+v, %v", got, err)
	}
	if _, err := s.ObserveJob(ctx, ran.ID, JobFailed, nil, nil, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an ended record changed again: %v", err)
	}
	if byID, err := s.JobByID(ctx, ran.ID); err != nil || byID.ServiceName != service || byID.Status != JobSucceeded {
		t.Fatalf("JobByID = %+v, %v", byID, err)
	}

	never := create(JobPending)
	if got, err := s.ObserveJob(ctx, never.ID, JobFailed, nil, nil, "The command exited with status 1."); err != nil || got.StartedAt != nil || got.FinishedAt == nil || got.Reason != "The command exited with status 1." {
		t.Fatalf("a job that never started = %+v, %v", got, err)
	}
	// Only a failure keeps a reason, and a lost run records its own.
	if got, err := s.ObserveJob(ctx, create(JobPending).ID, JobCanceled, nil, nil, "ignored"); err != nil || got.Reason != "" {
		t.Fatalf("a canceled job kept a reason: %+v, %v", got, err)
	}
	if got, err := s.FinishMissingJob(ctx, create(JobPending).ID); err != nil || got.Status != JobFailed || got.Reason != JobLostReason {
		t.Fatalf("a lost job = %+v, %v", got, err)
	}
	running := create(JobPending)
	if _, err := s.ObserveJob(ctx, running.ID, JobRunning, &started, nil, ""); err != nil {
		t.Fatal(err)
	}
	pending := create(JobPending)

	unfinished, err := s.ListUnfinishedJobs(ctx, JobSyncCursor{Through: pending.CreatedAt}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	for _, j := range unfinished {
		if j.ServiceName == service {
			mine = append(mine, j.ID)
		}
	}
	if !slices.Equal(mine, []string{running.ID, pending.ID}) {
		t.Fatalf("unfinished = %v, want the running and the pending job, oldest first", mine)
	}

	// The hour's runs: the finished one and the one still running; never the
	// one that never started or the pending one.
	hour, err := s.JobsRunningBetween(ctx, service, tenant, started, started.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var overlapping []string
	for _, j := range hour {
		overlapping = append(overlapping, j.ID)
	}
	slices.Sort(overlapping)
	want := []string{ran.ID, running.ID}
	slices.Sort(want)
	if !slices.Equal(overlapping, want) {
		t.Fatalf("runs in the hour = %v, want %v", overlapping, want)
	}
	if later, err := s.JobsRunningBetween(ctx, service, tenant, finished.Add(time.Hour), finished.Add(2*time.Hour)); err != nil || len(later) != 1 || later[0].ID != running.ID {
		t.Fatalf("runs an hour after the first ended = %+v, %v", later, err)
	}
}

// A failed job's reason is copied from the AppJob's status message, whose
// image-pull failure quotes the kubelet's Waiting message (a registry
// error). jobs.reason is a text column Postgres refuses to hold NUL or
// invalid UTF-8 in (SQLSTATE 22021), so an unstorable reason failed the
// observe UPDATE and the job was never recorded failed — the reconciler
// retried it forever, as an unstorable cancel reason kept its deploy open.
func TestPGObserveJobReasonIsStorable(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, service := seedDiskApp(t, ctx, s)
	j, err := s.CreateJob(ctx, Job{ID: id.New(id.Job), ServiceName: service, TenantID: tenant, StartCommand: "echo hi", PlanID: "plan-srv-006", Status: JobPending})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ObserveJob(ctx, j.ID, JobFailed, nil, nil, "The job's image could not be pulled: registry said \x00\xffnot found")
	want := "The job's image could not be pulled: registry said not found"
	if err != nil || got.Status != JobFailed || got.Reason != want {
		t.Fatalf("failed job = %+v, %v; want reason %q", got, err, want)
	}
}

func TestPGMissingJobUsesCurrentCancelIntent(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, service := seedDiskApp(t, ctx, s)
	started := time.Now().UTC().Truncate(time.Second)
	cutoff := started.Add(time.Minute)
	create := func() Job {
		t.Helper()
		j, err := s.CreateJob(ctx, Job{ID: id.New(id.Job), ServiceName: service, TenantID: tenant, Status: JobPending})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	stale := create()
	if _, err := s.RequestJobCancel(ctx, stale.ID, &started, cutoff); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestJobCancel(ctx, stale.ID, &cutoff, cutoff.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if rows, err := s.JobsRunningBetween(ctx, service, tenant, cutoff, cutoff.Add(time.Hour)); err != nil || len(rows) != 0 {
		t.Fatalf("run billed past the cutoff during recovery = %+v, %v", rows, err)
	}
	// The reader fetched a row before cancellation. The missing AppJob
	// must still resolve to the first request's cutoff and original start.
	got, err := s.FinishMissingJob(ctx, stale.ID)
	if err != nil || got.Status != JobCanceled || got.StartedAt == nil || !got.StartedAt.Equal(started) || got.FinishedAt == nil || !got.FinishedAt.Equal(cutoff) {
		t.Fatalf("resolved = %+v, %v", got, err)
	}
	if _, err := s.RequestJobCancel(ctx, stale.ID, nil, cutoff); !errors.Is(err, ErrNotFound) {
		t.Fatalf("repeat request on a terminal row: %v", err)
	}
	lost := create()
	got, err = s.FinishMissingJob(ctx, lost.ID)
	if err != nil || got.Status != JobFailed || got.StartedAt != nil || got.FinishedAt == nil {
		t.Fatalf("lost = %+v, %v", got, err)
	}
}

func TestPGJobListCandidatesStayScoped(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	tenant, service := seedDiskApp(t, ctx, s)
	otherTenant, otherService := seedDiskApp(t, ctx, s)
	create := func(tenantID, serviceName, kind string) Job {
		t.Helper()
		j, err := s.CreateJob(ctx, Job{ID: id.New(id.Job), ServiceName: serviceName, TenantID: tenantID, Kind: kind, Status: JobPending})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}

	before := create(tenant, service, JobKindCommand)
	pending := create(tenant, service, JobKindCommand)
	create(otherTenant, service, JobKindCommand)
	create(tenant, otherService, JobKindCommand)
	create(tenant, service, JobKindShell)
	start := pending.CreatedAt
	end := start.Add(time.Minute)
	for _, status := range []string{JobSucceeded, JobFailed} {
		j := create(tenant, service, JobKindCommand)
		if _, err := s.ObserveJob(ctx, j.ID, status, &start, &end, ""); err != nil {
			t.Fatal(err)
		}
	}
	after := create(tenant, service, JobKindCommand)

	f := JobListFilter{
		Statuses: []string{JobSucceeded}, CreatedAfter: before.CreatedAt, CreatedBefore: after.CreatedAt,
		StartedBefore: end, FinishedAfter: start,
	}
	page, err := s.ListJobs(ctx, service, tenant, f)
	if err != nil || len(page) != 1 || page[0].Status != JobSucceeded {
		t.Fatalf("stored matches = %+v, %v", page, err)
	}
	f.IncludeUnfinished = true
	candidates, err := s.ListJobs(ctx, service, tenant, f)
	if err != nil || len(candidates) != 2 || candidates[0].ID != page[0].ID || candidates[1].ID != pending.ID {
		t.Fatalf("candidates = %+v, %v", candidates, err)
	}
}
