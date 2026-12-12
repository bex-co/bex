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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The operator can finish deletion before the API has written its result.
func (h *jobsHarness) releaseFinalizer(t *testing.T, id string) {
	t.Helper()
	var job appv1alpha1.AppJob
	if err := h.cl.Get(t.Context(), client.ObjectKey{Namespace: h.namespace, Name: id}, &job); err != nil || job.DeletionTimestamp.IsZero() {
		t.Fatalf("deleting AppJob: %v, %v", job.DeletionTimestamp, err)
	}
	job.Finalizers = nil
	if err := h.cl.Update(t.Context(), &job); err != nil {
		t.Fatal(err)
	}
}

func persistedJob(t *testing.T) (*jobsHarness, *store.PGStore, string) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	// The worker reads every workspace. Give its fake cluster an isolated
	// copy of the migrated jobs table, including its indexes and defaults.
	cfg, err := pgxpool.ParseConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "CREATE TEMP TABLE jobs (LIKE public.jobs INCLUDING ALL)")
		return err
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	pg := store.NewPGStore(pool)
	tenant, err := pg.CreateTenant(t.Context(), "cancel-"+time.Now().Format("150405.000000"), "pro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM tenants WHERE id = $1", tenant.ID) })
	h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) {
		a.Namespace, a.Labels[core.LabelTenant], a.Labels[core.LabelWorkspace] = tenant.ID, tenant.ID, tenant.ID
	})
	h.namespace, h.svc.Namespace = tenant.ID, tenant.ID
	h.svc.Store = pg
	rec := h.do(t, http.MethodPost, jobsPath, `{"startCommand":"sleep 3600"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	created := decodeJob(t, rec)
	if _, err := pool.Exec(t.Context(), "UPDATE jobs SET created_at = now() - interval '3 minutes' WHERE id = $1", created.ID); err != nil {
		t.Fatal(err)
	}
	return h, pg, created.ID
}

func TestCancelAfterFinalizerRacingReadPG(t *testing.T) {
	h, _, id := persistedJob(t)
	started := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	h.setPhase(t, id, appv1alpha1.AppJobRunning, &started, nil)
	path := jobsPath + "/" + id
	h.onDelete = func() {
		h.releaseFinalizer(t, id)
		if got := decodeJob(t, h.do(t, http.MethodGet, path, "")); got.Status != store.JobCanceled {
			t.Errorf("GET after finalizer = %+v, want canceled", got)
		}
	}
	rec := h.do(t, http.MethodPost, path+"/cancel", "")
	if rec.Code != http.StatusOK || decodeJob(t, rec).Status != store.JobCanceled {
		t.Errorf("cancel = %d %s, want 200 canceled", rec.Code, rec.Body.String())
	}
	var list []jobWithCursor
	rec = h.do(t, http.MethodGet, jobsPath, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) == 0 || list[0].Job.ID != id || list[0].Job.Status == nil || *list[0].Job.Status != store.JobCanceled {
		t.Errorf("list after cancel = %s (%v)", rec.Body.String(), err)
	}
	if len(h.facts.facts) != 1 || h.facts.facts[0].Type != store.EventFactJobRunEnded || h.facts.facts[0].Status != store.JobCanceled {
		t.Errorf("run-ended facts = %+v, want one canceled job_run_ended", h.facts.facts)
	}
}

// Reject database writes while keeping reads available.
type rejectJobWrites struct{ JobStore }

func (rejectJobWrites) RequestJobCancel(context.Context, string, *time.Time, time.Time) (store.Job, error) {
	return store.Job{}, errors.New("request write interrupted")
}

func (rejectJobWrites) ObserveJob(context.Context, string, string, *time.Time, *time.Time, string) (store.Job, error) {
	return store.Job{}, errors.New("final write interrupted")
}

func TestCancelInterruptedWritesPG(t *testing.T) {
	h, pg, id := persistedJob(t)
	path := jobsPath + "/" + id
	cutoff := time.Now().UTC().Truncate(time.Second)
	h.svc.Clock = func() time.Time { return cutoff }
	started := cutoff.Add(-75 * time.Second)
	h.setPhase(t, id, appv1alpha1.AppJobRunning, &started, nil)

	h.svc.Store = rejectJobWrites{pg}
	if rec := h.do(t, http.MethodPost, path+"/cancel", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("failed request = %d %s", rec.Code, rec.Body.String())
	}
	if jobs := h.appJobs(t); len(jobs) != 1 || !jobs[0].DeletionTimestamp.IsZero() {
		t.Fatalf("AppJob deleted without durable intent: %v", jobs)
	}
	h.svc.Store = pg
	h.onDelete = func() {
		h.releaseFinalizer(t, id)
		h.svc.Store = rejectJobWrites{pg}
	}
	if rec := h.do(t, http.MethodPost, path+"/cancel", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("interrupted final write = %d %s", rec.Code, rec.Body.String())
	}
	row, err := pg.JobByID(t.Context(), id)
	if err != nil || row.Status != store.JobRunning || row.FinishedAt != nil || row.CancelRequestedAt == nil || !row.CancelRequestedAt.Equal(cutoff) || row.StartedAt == nil || !row.StartedAt.Equal(started) {
		t.Fatalf("row at interruption = %+v, %v", row, err)
	}
	// A new worker runs much later. Its clock must not extend the bill.
	h.svc.Clock = func() time.Time { return cutoff.Add(time.Hour) }
	restarted := &Service{Base: h.svc.Base, Store: pg, EventFacts: h.facts}
	if err := restarted.syncOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	recovered, err := pg.JobByID(t.Context(), id)
	if err != nil || recovered.Status != store.JobCanceled || recovered.FinishedAt == nil || !recovered.FinishedAt.Equal(cutoff) {
		t.Fatalf("after restart before GET = %+v, %v", recovered, err)
	}
	h.svc.Store = pg
	for range 2 {
		got := decodeJob(t, h.do(t, http.MethodGet, path, ""))
		if got.Status != store.JobCanceled || got.StartedAt == nil || !got.StartedAt.Equal(started) || got.FinishedAt == nil || !got.FinishedAt.Equal(cutoff) {
			t.Fatalf("recovered run = %+v", got)
		}
	}
	if rec := h.do(t, http.MethodPost, path+"/cancel", ""); rec.Code != http.StatusConflict || len(h.facts.facts) != 1 {
		t.Fatalf("repeat cancel = %d %s, facts=%+v", rec.Code, rec.Body.String(), h.facts.facts)
	}
}

func TestCancelDeleteFailurePG(t *testing.T) {
	h, pg, id := persistedJob(t)
	cutoff := time.Now().UTC().Truncate(time.Second)
	h.svc.Clock = func() time.Time { return cutoff }
	h.svc.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
			return errors.New("unavailable")
		},
	})
	path := jobsPath + "/" + id
	if rec := h.do(t, http.MethodPost, path+"/cancel", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("cancel = %d %s", rec.Code, rec.Body.String())
	}
	if got := decodeJob(t, h.do(t, http.MethodGet, path, "")); got.Status != store.JobPending || got.FinishedAt != nil {
		t.Fatalf("delete still failing, got %+v", got)
	}
	h.svc.Client = h.cl
	h.svc.Clock = func() time.Time { return cutoff.Add(time.Hour) }
	h.onDelete = func() { h.releaseFinalizer(t, id) }
	if err := h.svc.syncOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := pg.JobByID(t.Context(), id)
	if err != nil || got.Status != store.JobCanceled || got.StartedAt != nil || got.FinishedAt == nil || !got.FinishedAt.Equal(cutoff) || len(h.appJobs(t)) != 0 {
		t.Fatalf("retry = %+v, %v", got, err)
	}
	runs, err := pg.JobsRunningBetween(t.Context(), jobsServiceID, h.namespace, cutoff.Add(-time.Hour), cutoff.Add(time.Hour))
	if err != nil || len(runs) != 0 {
		t.Fatalf("billed a never-started job: %v, %v", runs, err)
	}
}

func TestCancelCompletionRacePG(t *testing.T) {
	h, pg, id := persistedJob(t)
	end := time.Now().UTC().Truncate(time.Second)
	start := end.Add(-time.Minute)
	h.setPhase(t, id, appv1alpha1.AppJobRunning, &start, nil)
	h.svc.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			// The operator publishes completion after the API's read.
			h.setPhase(t, id, appv1alpha1.AppJobSucceeded, nil, &end)
			return c.Delete(ctx, obj, opts...)
		},
	})
	if rec := h.do(t, http.MethodPost, jobsPath+"/"+id+"/cancel", ""); rec.Code != http.StatusConflict {
		t.Fatalf("cancel of completed job = %d %s", rec.Code, rec.Body.String())
	}
	got, err := pg.JobByID(t.Context(), id)
	if err != nil || got.Status != store.JobSucceeded || got.StartedAt == nil || !got.StartedAt.Equal(start) || got.FinishedAt == nil || !got.FinishedAt.Equal(end) {
		t.Fatalf("completed run = %+v, %v", got, err)
	}
	if jobs := h.appJobs(t); len(jobs) != 1 || !jobs[0].DeletionTimestamp.IsZero() {
		t.Fatalf("completed AppJob deleted: %v", jobs)
	}
	if len(h.facts.facts) != 1 || h.facts.facts[0].Status != store.EventStatusSucceeded || !h.facts.facts[0].At.Equal(end) {
		t.Fatalf("completion facts = %+v", h.facts.facts)
	}
}
