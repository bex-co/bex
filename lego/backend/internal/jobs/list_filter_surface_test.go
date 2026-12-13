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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// list_filter_surface_test.go drives Render's seven ListJobParams filters
// (status and the six time bounds) through REST, GraphQL and MCP, so one verb
// filters the same way on every surface (w6/263).

func wantJobFilter(t *testing.T, got store.JobListFilter) {
	t.Helper()
	if !slices.Equal(got.Statuses, []string{"running", "failed"}) {
		t.Errorf("Statuses = %v, want [running failed]", got.Statuses)
	}
	for name, p := range map[string]struct {
		got  time.Time
		want string
	}{
		"CreatedBefore":  {got.CreatedBefore, "2026-01-02T03:04:05Z"},
		"CreatedAfter":   {got.CreatedAfter, "2026-01-01T00:00:00Z"},
		"StartedBefore":  {got.StartedBefore, "2026-02-02T00:00:00Z"},
		"StartedAfter":   {got.StartedAfter, "2026-02-01T00:00:00Z"},
		"FinishedBefore": {got.FinishedBefore, "2026-03-02T00:00:00Z"},
		"FinishedAfter":  {got.FinishedAfter, "2026-03-01T00:00:00Z"},
	} {
		want, err := time.Parse(time.RFC3339, p.want)
		if err != nil {
			t.Fatal(err)
		}
		if !p.got.Equal(want) {
			t.Errorf("%s = %v, want %v", name, p.got, want)
		}
	}
}

func TestListFiltersReachTheStoreOnEverySurface(t *testing.T) {
	t.Run("REST", func(t *testing.T) {
		h := newSurfaceHarness(t)
		rec := getJobs(t, h.mux, "/v1/services/web/jobs?status=running&status=failed"+
			"&createdBefore=2026-01-02T03:04:05Z&createdAfter=2026-01-01T00:00:00Z"+
			"&startedBefore=2026-02-02T00:00:00Z&startedAfter=2026-02-01T00:00:00Z"+
			"&finishedBefore=2026-03-02T00:00:00Z&finishedAfter=2026-03-01T00:00:00Z")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body.String())
		}
		wantJobFilter(t, h.store.filter)
	})
	t.Run("GraphQL", func(t *testing.T) {
		h := newSurfaceHarness(t)
		err := h.listJobsGraphQL(t, `, status: ["running", "failed"],`+
			` createdBefore: "2026-01-02T03:04:05Z", createdAfter: "2026-01-01T00:00:00Z",`+
			` startedBefore: "2026-02-02T00:00:00Z", startedAfter: "2026-02-01T00:00:00Z",`+
			` finishedBefore: "2026-03-02T00:00:00Z", finishedAfter: "2026-03-01T00:00:00Z"`)
		if err != nil {
			t.Fatal(err)
		}
		wantJobFilter(t, h.store.filter)
	})
	t.Run("MCP", func(t *testing.T) {
		h := newSurfaceHarness(t)
		err := h.listJobsMCP(t, map[string]any{
			"serviceId": "web", "status": []string{"running", "failed"},
			"createdBefore": "2026-01-02T03:04:05Z", "createdAfter": "2026-01-01T00:00:00Z",
			"startedBefore": "2026-02-02T00:00:00Z", "startedAfter": "2026-02-01T00:00:00Z",
			"finishedBefore": "2026-03-02T00:00:00Z", "finishedAfter": "2026-03-01T00:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantJobFilter(t, h.store.filter)
	})
}

// An unknown status or a malformed bound is refused with the message REST
// gives, and never reaches the store.
func TestListFiltersRefuseBadInputOnEverySurface(t *testing.T) {
	const badStatus = "status must be one of pending|running|succeeded|failed|canceled"
	for _, tc := range []struct {
		name    string
		rest    string
		gql     string
		mcp     map[string]any
		wantMsg string
	}{
		{"status", "status=bogus", `, status: ["bogus"]`,
			map[string]any{"serviceId": "web", "status": []string{"bogus"}}, badStatus},
		{"startedAfter", "startedAfter=nope", `, startedAfter: "nope"`,
			map[string]any{"serviceId": "web", "startedAfter": "nope"}, "startedAfter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newSurfaceHarness(t)
			rec := getJobs(t, h.mux, "/v1/services/web/jobs?"+tc.rest)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantMsg) {
				t.Fatalf("REST = %d %s, want 400 with %q", rec.Code, rec.Body.String(), tc.wantMsg)
			}
			if err := h.listJobsGraphQL(t, tc.gql); err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("GraphQL err = %v, want %q", err, tc.wantMsg)
			}
			if err := h.listJobsMCP(t, tc.mcp); err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("MCP err = %v, want %q", err, tc.wantMsg)
			}
			if h.store.filter.Statuses != nil || !h.store.filter.StartedAfter.IsZero() {
				t.Fatalf("a refused filter reached the store: %+v", h.store.filter)
			}
		})
	}
}
