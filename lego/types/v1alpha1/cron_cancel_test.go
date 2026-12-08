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

package v1alpha1

import (
	"slices"
	"testing"
)

func TestPendingCronRunCancellations(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		if got := PendingCronRunCancellations(AppSpec{}); got != nil {
			t.Fatalf("PendingCronRunCancellations(empty) = %+v, want nil", got)
		}
		if got := PendingCronRunCancellations(AppSpec{CancelRun: &CronRunCancellation{}}); got != nil {
			t.Fatalf("PendingCronRunCancellations(blank legacy) = %+v, want nil", got)
		}
	})

	t.Run("legacy CancelRun only", func(t *testing.T) {
		c := CronRunCancellation{Name: "job-s", RequestedAt: "2026-12-07T10:00:00Z"}
		got := PendingCronRunCancellations(AppSpec{CancelRun: &c})
		if !slices.Equal(got, []CronRunCancellation{c}) {
			t.Fatalf("got %+v, want [%+v]", got, c)
		}
	})

	t.Run("unions CancelRuns and CancelRun deduplicated by name", func(t *testing.T) {
		s := CronRunCancellation{Name: "job-s", RequestedAt: "2026-12-07T10:00:00Z"}
		m1Old := CronRunCancellation{Name: "job-m1", RequestedAt: "2026-12-07T10:00:01Z", Unmaterialized: true}
		m1New := CronRunCancellation{Name: "job-m1", RequestedAt: "2026-12-07T10:00:02Z", Unmaterialized: true}
		m2 := CronRunCancellation{Name: "job-m2", RequestedAt: "2026-12-07T10:00:03Z", Unmaterialized: true}
		spec := AppSpec{
			CancelRuns: []CronRunCancellation{{Name: ""}, s, m1Old, m1New},
			CancelRun:  &m2,
		}
		got := PendingCronRunCancellations(spec)
		want := []CronRunCancellation{s, m1New, m2}
		if !slices.Equal(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		if found, ok := FindPendingCronRunCancellation(spec, "job-s"); !ok || found != s {
			t.Fatalf("FindPendingCronRunCancellation(job-s) = %+v, %v; want %+v", found, ok, s)
		}
		if _, ok := FindPendingCronRunCancellation(spec, "missing"); ok {
			t.Fatal("FindPendingCronRunCancellation(missing) unexpectedly matched")
		}
	})

	t.Run("older legacy CancelRun does not downgrade newer CancelRuns entry", func(t *testing.T) {
		newer := CronRunCancellation{Name: "job-s", RequestedAt: "2026-12-07T10:00:05Z"}
		older := CronRunCancellation{Name: "job-s", RequestedAt: "2026-12-07T10:00:01Z"}
		got := PendingCronRunCancellations(AppSpec{
			CancelRuns: []CronRunCancellation{newer},
			CancelRun:  &older,
		})
		if !slices.Equal(got, []CronRunCancellation{newer}) {
			t.Fatalf("got %+v, want [%+v]", got, newer)
		}
	})
}

func TestCronRunCancelRecordedAndMerge(t *testing.T) {
	c1 := CronRunCancellation{Name: "job-m1", RequestedAt: "2026-12-07T10:00:01Z", Unmaterialized: true}
	c2 := CronRunCancellation{Name: "job-m2", RequestedAt: "2026-12-07T10:00:02Z", Unmaterialized: true}
	stale := CronRunCancellation{Name: "job-old", RequestedAt: "2026-12-07T09:00:00Z", Unmaterialized: true}
	spec := AppSpec{CancelRuns: []CronRunCancellation{c1, c2}, CancelRun: &c2}

	legacyStatus := AppStatus{CancelRunRecorded: CronRunCancelToken(c1)}
	if !CronRunCancelRecorded(legacyStatus, c1) || CronRunCancelRecorded(legacyStatus, c2) {
		t.Fatalf("legacy CancelRunRecorded lookup failed: status=%+v", legacyStatus)
	}

	merged := MergeRecordedCronRunCancels(spec, AppStatus{
		CancelRunRecorded:  CronRunCancelToken(c1),
		CancelRunsRecorded: []string{CronRunCancelToken(stale)},
	}, CronRunCancelToken(c2))
	want := []string{CronRunCancelToken(c1), CronRunCancelToken(c2)}
	if !slices.Equal(merged, want) {
		t.Fatalf("MergeRecordedCronRunCancels = %v, want %v (stale pruned, legacy preserved)", merged, want)
	}
	multiStatus := AppStatus{CancelRunsRecorded: merged}
	if !CronRunCancelRecorded(multiStatus, c1) || !CronRunCancelRecorded(multiStatus, c2) || CronRunCancelRecorded(multiStatus, stale) {
		t.Fatalf("multi-recorded lookup failed: %+v", multiStatus)
	}
}
