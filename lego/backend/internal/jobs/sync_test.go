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
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Even if every older run stays active, the worker must record a later
// completion for billing without waiting for a client to read the job.
func TestSyncPastRunningJobsPG(t *testing.T) {
	h, pg, id := persistedJob(t)
	ctx := t.Context()
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	end := start.Add(42 * time.Second)
	h.setPhase(t, id, appv1alpha1.AppJobSucceeded, &start, &end)
	old := start.Add(-time.Hour)
	if _, err := pg.Pool.Exec(ctx, `
INSERT INTO jobs (id, service_name, tenant_id, start_command, status, created_at, started_at)
SELECT 'job-' || lpad(i::text, 20, '0'), 'worker', 'workspace-' || (i % 5), 'sleep', 'running', $1, $1
FROM generate_series(1, $2::int) AS i`, old, syncBatch); err != nil {
		t.Fatal(err)
	}

	first, err := pg.ListUnfinishedJobs(ctx, store.JobSyncCursor{Through: start}, syncBatch)
	if err != nil || len(first) != syncBatch || first[len(first)-1].ID != fmt.Sprintf("job-%020d", syncBatch) {
		t.Fatalf("first page = %d rows, want the %d older jobs in ID order (%v)", len(first), syncBatch, err)
	}

	lists := 0
	h.svc.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, obj client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, obj, opts...); err != nil {
				return err
			}
			list, ok := obj.(*appv1alpha1.AppJobList)
			if !ok {
				return nil
			}
			lists++
			for i := 1; i <= syncBatch; i++ {
				ws := fmt.Sprintf("workspace-%d", i%5)
				list.Items = append(list.Items, appv1alpha1.AppJob{
					ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("job-%020d", i), Namespace: ws, Labels: map[string]string{core.LabelWorkspace: ws}},
					Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobRunning, StartedAt: new(metav1.NewTime(old))},
				})
			}
			return nil
		},
	})

	check := func(id, status string, pass int) {
		t.Helper()
		if err := h.svc.syncOnce(ctx); err != nil {
			t.Fatal(err)
		}
		runs, err := pg.JobsRunningBetween(ctx, jobsServiceID, h.namespace, start, end)
		if err != nil || len(runs) != pass {
			t.Fatalf("pass %d: usage saw %d runs, want %d (%v)", pass, len(runs), pass, err)
		}
		got, err := pg.JobByID(ctx, id)
		if err != nil || got.Status != status || got.StartedAt == nil || !got.StartedAt.Equal(start) || got.FinishedAt == nil || !got.FinishedAt.Equal(end) {
			t.Fatalf("pass %d: recorded run = %+v, %v", pass, got, err)
		}
		var running int
		if err := pg.Pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE status = 'running'").Scan(&running); err != nil || running != syncBatch {
			t.Fatalf("older runs still active = %d, %v", running, err)
		}
		if lists != pass || len(h.facts.facts) != pass {
			t.Fatalf("pass %d: %d cluster lists, %d completion events", pass, lists, len(h.facts.facts))
		}
	}
	check(id, store.JobSucceeded, 1)

	// A new row tied with the older jobs sorts after them by ID. The next
	// pass must wrap, cross the tie, and leave the first result unchanged.
	arrival := decodeJob(t, h.do(t, http.MethodPost, jobsPath, `{"startCommand":"exit 1"}`))
	if _, err := pg.Pool.Exec(ctx, "UPDATE jobs SET created_at = $1 WHERE id = $2", old, arrival.ID); err != nil {
		t.Fatal(err)
	}
	h.setPhase(t, arrival.ID, appv1alpha1.AppJobFailed, &start, &end)
	check(arrival.ID, store.JobFailed, 2)
}

type failSecondPage struct{ JobStore }

func (s failSecondPage) ListUnfinishedJobs(ctx context.Context, cursor store.JobSyncCursor, limit int) ([]store.Job, error) {
	if cursor.AfterID != "" {
		return nil, errors.New("page unavailable")
	}
	return s.JobStore.ListUnfinishedJobs(ctx, cursor, limit)
}

func TestSyncResumesAndWraps(t *testing.T) {
	for _, interruption := range []string{"slow poll", "read failure"} {
		t.Run(interruption, func(t *testing.T) {
			// Page one is still inside creation grace. Every job has the
			// same creation time, including the cancel and shell on page two.
			at := time.Now().UTC()
			seed := make([]store.Job, syncBatch)
			for i := range seed {
				seed[i] = store.Job{ID: fmt.Sprintf("job-%020d", i), Status: store.JobPending, CreatedAt: at}
			}
			h := newJobsHarness(t, allowAllChecker{}, nil, append(seed,
				store.Job{ID: "job-z", Status: store.JobRunning, CreatedAt: at, CancelRequestedAt: &at},
				store.Job{ID: "shl-z", Kind: store.JobKindShell, Status: store.JobPending, ServiceName: jobsServiceID, CreatedAt: at},
			)...)
			h.store.sessions = map[string]memSession{
				apps.EphemeralShellUsername("shl-z", jobsServiceID): {started: at, ended: new(at.Add(time.Minute))},
			}
			now := at
			h.svc.Clock = func() time.Time {
				current := now
				if interruption == "slow poll" {
					now = now.Add(syncInterval)
				}
				return current
			}
			if interruption == "read failure" {
				h.svc.Store = failSecondPage{h.store}
			}
			if err := h.svc.syncOnce(t.Context()); (err != nil) != (interruption == "read failure") {
				t.Fatalf("first poll: %v", err)
			}
			if h.store.jobs["job-z"].Status != store.JobRunning {
				t.Fatal("continued past interrupted page")
			}

			// By the retry the first page and a new arrival would all be
			// lost if processed. Only the original second page is due.
			h.svc.Store = h.store
			h.store.jobs["job-new"] = store.Job{ID: "job-new", Status: store.JobPending, CreatedAt: at.Add(time.Minute)}
			h.svc.Clock = func() time.Time { return at.Add(time.Hour) }
			if err := h.svc.syncOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			if j := h.store.jobs["job-z"]; j.Status != store.JobCanceled || j.FinishedAt == nil || !j.FinishedAt.Equal(at) {
				t.Fatalf("resumed cancel = %+v", j)
			}
			if j := h.store.jobs["shl-z"]; j.Status != store.JobSucceeded || j.StartedAt == nil || !j.StartedAt.Equal(at) {
				t.Fatalf("resumed shell = %+v", j)
			}
			checkDeferred := func(want string) {
				t.Helper()
				for _, id := range []string{seed[0].ID, "job-new"} {
					if got := h.store.jobs[id].Status; got != want {
						t.Fatalf("%s = %s, want %s", id, got, want)
					}
				}
			}
			checkDeferred(store.JobPending)
			if err := h.svc.syncOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			checkDeferred(store.JobFailed)
		})
	}
}
