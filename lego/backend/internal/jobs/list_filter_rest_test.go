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
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// recordingJobStore captures the filter the REST layer translated a query
// string into, so the translation can be asserted end to end rather than by
// calling the private parser directly.
type recordingJobStore struct {
	readOnlyJobs
	filter store.JobListFilter
}

// readOnlyJobs completes a read-only fake JobStore: a test that reaches a
// write verb through it fails loudly.
type readOnlyJobs struct{}

func (readOnlyJobs) CreateJob(context.Context, store.Job) (store.Job, error) {
	return store.Job{}, errors.New("readOnlyJobs: CreateJob")
}

func (readOnlyJobs) ObserveJob(context.Context, string, string, *time.Time, *time.Time, string) (store.Job, error) {
	return store.Job{}, errors.New("readOnlyJobs: ObserveJob")
}

func (readOnlyJobs) ListUnfinishedJobs(context.Context, store.JobSyncCursor, int) ([]store.Job, error) {
	return nil, errors.New("readOnlyJobs: ListUnfinishedJobs")
}

func (readOnlyJobs) SSHSessionByInstance(context.Context, string, string) (time.Time, *time.Time, bool, error) {
	return time.Time{}, nil, false, errors.New("readOnlyJobs: SSHSessionByInstance")
}

func (readOnlyJobs) JobByID(context.Context, string) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}

func (s *recordingJobStore) ListJobs(_ context.Context, _, _ string, filter store.JobListFilter) ([]store.Job, error) {
	s.filter = filter
	return nil, nil
}

func (s *recordingJobStore) GetJob(context.Context, string, string, string) (store.Job, error) {
	return store.Job{}, nil
}

func (s *recordingJobStore) RequestJobCancel(context.Context, string, *time.Time, time.Time) (store.Job, error) {
	return store.Job{}, store.ErrNotFound
}

func (s *recordingJobStore) FinishMissingJob(context.Context, string) (store.Job, error) {
	return store.Job{}, nil
}

func filterHarness(t *testing.T) (*recordingJobStore, *http.ServeMux) {
	t.Helper()
	st := &recordingJobStore{}
	_, mux := filterHarnessWith(t, st)
	return st, mux
}

// filterHarnessWith mounts the jobs REST routes over store st and one App "web".
func filterHarnessWith(t *testing.T, st JobStore) (JobStore, *http.ServeMux) {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: "web:v1"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(client.Object(app)).Build()
	svc := &Service{Base: &core.Base{Authz: allowAllChecker{}, Client: cl, Namespace: "default"}, Store: st}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return st, mux
}

func getJobs(t *testing.T, mux *http.ServeMux, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
	mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

// TestListJobsTranslatesEveryQueryParam covers the whole ListJobParams surface
// in one request. The list filter had no test at all, and its parser reached
// the query values through a redundant map[string][]string conversion plus a
// discarded http.Header parameter — shapes that are easy to "simplify" wrongly,
// since dropping the repeated-key handling on `status` or the first-value
// semantics elsewhere still compiles and still passes every other test.
func TestListJobsTranslatesEveryQueryParam(t *testing.T) {
	st, mux := filterHarness(t)

	rec := getJobs(t, mux, "/v1/services/web/jobs?"+
		"status=running&status=succeeded"+
		"&createdBefore=2026-01-02T03:04:05Z&createdAfter=2026-01-01T00:00:00Z"+
		"&startedBefore=2026-02-02T00:00:00Z&startedAfter=2026-02-01T00:00:00Z"+
		"&finishedBefore=2026-03-02T00:00:00Z&finishedAfter=2026-03-01T00:00:00Z"+
		"&cursor=job-7&limit=42")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
	}

	got := st.filter
	// Repeated keys must all survive — Render's status filter is a set.
	if !slices.Equal(got.Statuses, []string{"running", "succeeded"}) {
		t.Errorf("Statuses = %v, want both repeated values", got.Statuses)
	}
	if got.Cursor != "job-7" {
		t.Errorf("Cursor = %q, want job-7", got.Cursor)
	}
	if got.Limit != 42 {
		t.Errorf("Limit = %d, want 42", got.Limit)
	}
	for _, tc := range []struct {
		name string
		got  time.Time
		want string
	}{
		{"CreatedBefore", got.CreatedBefore, "2026-01-02T03:04:05Z"},
		{"CreatedAfter", got.CreatedAfter, "2026-01-01T00:00:00Z"},
		{"StartedBefore", got.StartedBefore, "2026-02-02T00:00:00Z"},
		{"StartedAfter", got.StartedAfter, "2026-02-01T00:00:00Z"},
		{"FinishedBefore", got.FinishedBefore, "2026-03-02T00:00:00Z"},
		{"FinishedAfter", got.FinishedAfter, "2026-03-01T00:00:00Z"},
	} {
		want, err := time.Parse(time.RFC3339, tc.want)
		if err != nil {
			t.Fatal(err)
		}
		if !tc.got.Equal(want) {
			t.Errorf("%s = %v, want %v", tc.name, tc.got, want)
		}
	}
}

func TestListJobsFilterEdgeCases(t *testing.T) {
	t.Run("no params asks for Render's first page", func(t *testing.T) {
		st, mux := filterHarness(t)
		if rec := getJobs(t, mux, "/v1/services/web/jobs"); rec.Code != http.StatusOK {
			t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
		}
		// An absent limit is Render's page of 20 (w10/m377); GraphQL and MCP
		// keep theirs (list_limit_surface_test.go).
		if st.filter.Limit != core.DefaultPageLimit || st.filter.Cursor != "" || len(st.filter.Statuses) != 0 {
			t.Fatalf("filter = %+v, want only the default limit", st.filter)
		}
		if !st.filter.CreatedBefore.IsZero() || !st.filter.FinishedAfter.IsZero() {
			t.Fatalf("time bounds = %+v, want zero", st.filter)
		}
	})

	// Render takes a status piece as sent, so a padded one is refused
	// (read live 2026-12-25, w6/414).
	for _, bad := range []string{"limit=-1", "limit=abc", "createdBefore=not-a-time", "status=pending,bogus", "status=pending&status=bogus",
		"status=pending,+,running", "status=+pending"} {
		t.Run("rejects "+bad, func(t *testing.T) {
			_, mux := filterHarness(t)
			if rec := getJobs(t, mux, "/v1/services/web/jobs?"+bad); rec.Code != http.StatusBadRequest {
				t.Fatalf("%s = %d, want 400 (body: %s)", bad, rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("parses comma-separated and repeated statuses", func(t *testing.T) {
		st, mux := filterHarness(t)
		if rec := getJobs(t, mux, "/v1/services/web/jobs?status=pending,running&status=succeeded,running"); rec.Code != http.StatusOK {
			t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
		}
		if !slices.Equal(st.filter.Statuses, []string{"pending", "running", "succeeded"}) {
			t.Fatalf("Statuses = %v, want [pending running succeeded]", st.filter.Statuses)
		}
	})

	// Render refuses a status in another case, a blank piece and a padded
	// one, naming the first status it does not know when it is made of an
	// id's characters (read live 2026-12-25, w6/422).
	for query, want := range map[string]string{
		"status=Running&status=SUCCEEDED": "invalid job status",
		"status=pending,":                 "invalid job status: ",
		"status=":                         "invalid job status: ",
		"status=+pending":                 "invalid job status",
		"status=pending,bogus,bad2":       "invalid job status: bogus",
		"status=bad1&status=bad2":         "invalid job status: bad1",
	} {
		t.Run("refuses "+query+" in Render's words", func(t *testing.T) {
			st, mux := filterHarness(t)
			rec := getJobs(t, mux, "/v1/services/web/jobs?"+query)
			var refusal struct{ Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != http.StatusBadRequest || refusal.Message != want {
				t.Fatalf("%s = %d %s, want 400 %q", query, rec.Code, rec.Body.String(), want)
			}
			if st.filter.Statuses != nil {
				t.Fatalf("a refused status reached the store: %v", st.filter.Statuses)
			}
		})
	}
}

func (h *jobsHarness) listPage(t *testing.T, query string) []jobWithCursor {
	t.Helper()
	rec := h.do(t, http.MethodGet, jobsPath+"?"+query, "")
	var page []jobWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("list %q = %d %s (%v)", query, rec.Code, rec.Body.String(), err)
	}
	return page
}

func TestListJobsFirstReadPG(t *testing.T) {
	start := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	for _, tc := range []struct {
		query     string
		completed bool
		match     bool
	}{
		{"status=succeeded", true, true},
		{"finishedAfter=2026-12-11T10:00:59Z&finishedBefore=2026-12-11T10:01:01Z", true, true},
		{"status=running", true, false},
		{"finishedAfter=2026-12-11T10:01:00Z", true, false},
		// Timestamp predicates have PostgreSQL's microsecond precision.
		{"finishedBefore=2026-12-11T10:01:00.000000001Z", true, false},
		{"startedAfter=2026-12-11T09:59:59Z&startedBefore=2026-12-11T10:00:01Z", false, true},
		{"startedBefore=2026-12-11T10:00:00Z", false, false},
		{"finishedBefore=2026-12-11T10:01:01Z", false, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			// Each request must discover the transition without a prior read.
			h, pg, id := persistedJob(t)
			want := store.JobRunning
			if tc.completed {
				if _, err := pg.ObserveJob(t.Context(), id, store.JobRunning, &start, nil, ""); err != nil {
					t.Fatal(err)
				}
				h.setPhase(t, id, appv1alpha1.AppJobSucceeded, &start, &end)
				want = store.JobSucceeded
			} else {
				h.setPhase(t, id, appv1alpha1.AppJobRunning, &start, nil)
			}
			page := h.listPage(t, tc.query)
			if again := h.listPage(t, tc.query); len(again) != len(page) {
				t.Fatalf("first read returned %d jobs, second returned %d", len(page), len(again))
			}
			if !tc.match {
				if len(page) != 0 {
					t.Fatalf("unexpected match: %+v", page)
				}
				return
			}
			if len(page) != 1 || page[0].Job.ID != id {
				t.Fatalf("page = %+v, want %s", page, id)
			}
			j := page[0].Job
			if j.Status == nil || *j.Status != want || j.StartedAt == nil || !j.StartedAt.Equal(start) ||
				tc.completed && (j.FinishedAt == nil || !j.FinishedAt.Equal(end)) {
				t.Fatalf("job = %+v, want %s and its run times", j, want)
			}
		})
	}
}

func TestListJobsFilteredPagesPG(t *testing.T) {
	h, pg, first := persistedJob(t)
	ids := []string{first}
	for len(ids) < 5 {
		rec := h.do(t, http.MethodPost, jobsPath, `{"startCommand":"sleep 60"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
		}
		ids = append(ids, decodeJob(t, rec).ID)
	}
	// Equal creation times force the cursor to use the descending ID tie-break.
	slices.Sort(ids)
	slices.Reverse(ids)
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	end := start.Add(time.Second)
	if _, err := pg.Pool.Exec(t.Context(), "UPDATE jobs SET created_at = $1 WHERE id = ANY($2)", start, ids); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		if _, err := pg.ObserveJob(t.Context(), id, store.JobRunning, &start, nil, ""); err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			h.setPhase(t, id, appv1alpha1.AppJobSucceeded, &start, &end)
		} else {
			h.setPhase(t, id, appv1alpha1.AppJobRunning, &start, nil)
		}
	}

	const query = "status=failed&status=running&limit=1"
	cursor := ""
	for _, want := range []string{ids[1], ids[3]} {
		page := h.listPage(t, query+"&cursor="+cursor)
		if len(page) != 1 || page[0].Job.ID != want || page[0].Cursor != want || page[0].Job.Status == nil || *page[0].Job.Status != store.JobRunning {
			t.Fatalf("after %q got %+v, want running %s", cursor, page, want)
		}
		cursor = page[0].Cursor
	}
	if page := h.listPage(t, query+"&cursor="+cursor); len(page) != 0 {
		t.Fatalf("expected end after %q, got %+v", cursor, page)
	}
}
