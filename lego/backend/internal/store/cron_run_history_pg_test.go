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
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/id"
)

// w3/m366: a cron job's history past App.status.runs' ten entries comes back
// from its facts — every finished run once, newest first, across pages, by id.
func TestPGCronRunHistoryPagesEveryFinishedRun(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	_, appID := seedDiskApp(t, ctx, s)
	base := time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC)

	// Fourteen finished runs a minute apart, alternating outcomes, newest last.
	var facts []ServiceEventFact
	var newestFirst []string
	for i := range 14 {
		name := fmt.Sprintf("web-%d", 29000000+i)
		runID := id.Derive(id.CronRun, name)
		status := appv1alpha1.CronRunSucceeded
		if i%2 == 1 {
			status = appv1alpha1.CronRunFailed
		}
		facts = append(facts, recordedRun(appID, name, base.Add(time.Duration(i)*time.Minute), status, true)...)
		newestFirst = append([]string{runID}, newestFirst...)
	}
	// A manual run canceled before it started has only its ended fact.
	canceled := "web-manual-1762934700"
	facts = append(facts, recordedRun(appID, canceled, base.Add(30*time.Minute), appv1alpha1.CronRunCanceled, false)...)
	newestFirst = append([]string{id.Derive(id.CronRun, canceled)}, newestFirst...)
	// A run started but never seen ending has no outcome to show.
	orphan := "web-29999999"
	facts = append(facts, ServiceEventFact{
		SourceKey: "cron:" + appID + ":" + orphan + ":started", AppID: appID, Type: EventFactCronRunStarted,
		At: base.Add(40 * time.Minute), RunID: id.Derive(id.CronRun, orphan),
	})
	if err := s.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatalf("insert facts: %v", err)
	}

	// The two newest runs are still in status: the caller excludes them.
	exclude := newestFirst[:2]
	want := newestFirst[2:]
	var got []string
	after := ""
	for page := 0; page < 10; page++ {
		recs, err := s.ListCronRunRecords(ctx, appID, after, exclude, 5)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if len(recs) == 0 {
			break
		}
		for _, r := range recs {
			got = append(got, r.ID)
		}
		after = recs[len(recs)-1].ID
	}
	if !slices.Equal(got, want) {
		t.Fatalf("paged ids =\n%v\nwant\n%v", got, want)
	}
	if recs, err := s.ListCronRunRecords(ctx, appID, "crr-0000000000000000000x", nil, 5); err != nil || len(recs) != 0 {
		t.Fatalf("unknown cursor = (%v, %v), want an empty tail", recs, err)
	}
	// No run has an id Postgres cannot bind: such a cursor is unknown too, not
	// a 22021 bind fault the API would answer as a 500.
	for _, cursor := range []string{"\x00", "crr-\xff"} {
		if recs, err := s.ListCronRunRecords(ctx, appID, cursor, nil, 5); err != nil || len(recs) != 0 {
			t.Fatalf("unbindable cursor %q = (%v, %v), want an empty tail", cursor, recs, err)
		}
	}
	if recs, err := s.ListCronRunRecords(ctx, "srv-someoneelse", "", nil, 5); err != nil || len(recs) != 0 {
		t.Fatalf("another app's history = (%v, %v), want none", recs, err)
	}

	// By id: a started run carries both times; the canceled-first run only its end.
	oldest, ok, err := s.CronRunRecord(ctx, appID, id.Derive(id.CronRun, "web-29000000"))
	if err != nil || !ok {
		t.Fatalf("oldest run = (%v, %v)", ok, err)
	}
	if oldest.Name != "web-29000000" || !oldest.StartedAt.Equal(base) || !oldest.FinishedAt.Equal(base.Add(30*time.Second)) || oldest.Status != EventStatusSucceeded {
		t.Errorf("oldest run = %+v", oldest)
	}
	c, ok, err := s.CronRunRecord(ctx, appID, id.Derive(id.CronRun, canceled))
	if err != nil || !ok || c.Status != EventStatusCanceled || !c.StartedAt.IsZero() || !c.FinishedAt.Equal(base.Add(30*time.Minute)) || c.Name != canceled {
		t.Errorf("canceled-first run = %+v (%v, %v), want canceled with no start", c, ok, err)
	}
	if _, ok, err := s.CronRunRecord(ctx, appID, id.Derive(id.CronRun, orphan)); err != nil || ok {
		t.Errorf("a run with no recorded outcome = (%v, %v), want not found", ok, err)
	}
}

// w4/691: the usage meter bills a cron job's runs from their facts. Exactly the
// finished runs that overlap the window come back, with both times.
func TestPGCronRunsOverlappingWindow(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	_, appID := seedDiskApp(t, ctx, s)
	window := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	var facts []ServiceEventFact
	// recordedRun's runs last 30 s from their start.
	for name, start := range map[string]time.Duration{
		"web-before":   -time.Minute,                    // ended 09:59:30
		"web-crossing": -10 * time.Second,               // ended 10:00:20
		"web-inside":   20 * time.Minute,                // inside
		"web-last":     59*time.Minute + 50*time.Second, // ended 11:00:20
		"web-after":    time.Hour,                       // started at the window's end
	} {
		facts = append(facts, recordedRun(appID, name, window.Add(start), appv1alpha1.CronRunSucceeded, true)...)
	}
	facts = append(facts, recordedRun(appID, "web-canceled", window.Add(5*time.Minute), appv1alpha1.CronRunCanceled, false)...)
	if err := s.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatalf("insert facts: %v", err)
	}
	recs, err := s.CronRunsOverlapping(ctx, appID, window, window.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range recs {
		got = append(got, r.Name)
		if !r.FinishedAt.Equal(r.StartedAt.Add(30 * time.Second)) {
			t.Errorf("%s = [%s, %s), want a 30 s run", r.Name, r.StartedAt, r.FinishedAt)
		}
	}
	if want := []string{"web-crossing", "web-inside", "web-last"}; !slices.Equal(got, want) {
		t.Fatalf("overlapping runs = %v, want %v", got, want)
	}
}

// w6/393: a log read's window rebuilds, as status.runs carried them, the runs
// whose run line falls in it: a run whole when one of its lines does, an end
// in whole seconds judged at the close of its second, as cronRunLines writes
// it, the window's limit read from the end its direction names.
func TestPGCronRunsBetweenRebuildsTheRunsALogWindowHolds(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	_, appID := seedDiskApp(t, ctx, s)
	_, otherID := seedDiskApp(t, ctx, s)
	hour := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return hour.Add(d).Format(time.RFC3339) }
	three, killed := int32(3), int32(137)
	runs := []appv1alpha1.CronRun{
		{Name: "web-29960000", Status: appv1alpha1.CronRunSucceeded, StartedAt: at(0), FinishedAt: at(6 * time.Second)},
		{Name: "web-29960001", Status: appv1alpha1.CronRunFailed, StartedAt: at(time.Minute), FinishedAt: at(time.Minute + 2*time.Second),
			FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: &three},
		// Started, and let go of before its end was seen.
		{Name: "web-29960002", Status: appv1alpha1.CronRunRunning, StartedAt: at(2 * time.Minute)},
		// A manual run canceled before it started.
		{Name: "web-manual-1766570580", Status: appv1alpha1.CronRunCanceled, FinishedAt: at(3 * time.Minute)},
		{Name: "web-29960004", Status: appv1alpha1.CronRunFailed, StartedAt: at(4 * time.Minute), FinishedAt: at(4*time.Minute + 30*time.Second),
			FailureReason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: &killed, MemoryLimit: "512Mi"},
	}
	var facts []ServiceEventFact
	for _, run := range runs {
		facts = append(facts, cronRunFactsWithImage(appID, run, "")...)
		facts = append(facts, cronRunFactsWithImage(otherID, run, "")...)
	}
	if err := s.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatalf("insert facts: %v", err)
	}
	between := func(since, end time.Time, forward bool, limit int) []appv1alpha1.CronRun {
		t.Helper()
		got, err := s.CronRunsBetween(ctx, appID, since, end, forward, limit)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	names := func(runs []appv1alpha1.CronRun) []string {
		out := make([]string, len(runs))
		for i, r := range runs {
			out[i] = r.Name
		}
		return out
	}

	// Each run comes back as status carried it, but for what its facts do not
	// keep: a run let go of before its end has no status, and the memory limit
	// an OOM-killed run names is not read.
	want := slices.Clone(runs)
	want[2].Status = ""
	want[4].MemoryLimit = ""
	got := between(hour.Add(-time.Hour), time.Time{}, true, 100)
	if len(got) != len(want) {
		t.Fatalf("the hour's runs = %v, want %v", names(got), names(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("run %d = %+v\nwant %+v", i, got[i], want[i])
		}
	}

	for _, c := range []struct {
		name       string
		since, end time.Duration
		forward    bool
		limit      int
		want       []string
	}{
		{"its end held into a window opening within its second", 6*time.Second + 500*time.Millisecond, 50 * time.Second, true, 100, []string{"web-29960000"}},
		{"a window opening after that second", 7 * time.Second, 50 * time.Second, true, 100, nil},
		{"a window closing on its start", -time.Minute, 0, true, 100, []string{"web-29960000"}},
		{"a window closing within its end's second", time.Second, 6*time.Second + 500*time.Millisecond, true, 100, nil},
		{"the oldest line", -time.Hour, time.Hour, true, 1, []string{"web-29960000"}},
		{"the oldest three lines", -time.Hour, time.Hour, true, 3, []string{"web-29960000", "web-29960001"}},
		{"the newest line", -time.Hour, time.Hour, false, 1, []string{"web-29960004"}},
		{"the newest three lines", -time.Hour, time.Hour, false, 3, []string{"web-manual-1766570580", "web-29960004"}},
	} {
		if got := names(between(hour.Add(c.since), hour.Add(c.end), c.forward, c.limit)); !slices.Equal(got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
	if got := between(hour.Add(-time.Hour), time.Time{}, true, 0); got != nil {
		t.Errorf("a zero limit = %v, want none", names(got))
	}
}

// Facts from before migration 0141 carry no run_id; 0245 derives it in SQL. It
// must be exactly id.Derive(id.CronRun, <job name>), or every old run's id
// changes under the clients that paged with it.
func TestPGCronRunIDBackfillMatchesGoDerivation(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	_, appID := seedDiskApp(t, ctx, s)
	names := []string{"web-29012345", "a", "web-manual-1762934700", "backup-nightly-cron-job-with-a-long-name-28999999"}
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range names {
		for _, f := range recordedRun(appID, name, at.Add(time.Duration(i)*time.Hour), appv1alpha1.CronRunSucceeded, true) {
			f.RunID = "" // as recorded before 0141
			if _, err := s.InsertServiceEventFact(ctx, f); err != nil {
				t.Fatalf("insert %s: %v", f.SourceKey, err)
			}
		}
	}
	up, err := migrationsFS.ReadFile("migrations/0245_cron_run_history.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-run 0245: %v", err)
	}
	for _, name := range names {
		want := id.Derive(id.CronRun, name)
		for _, phase := range []string{"started", "ended"} {
			var got string
			key := "cron:" + appID + ":" + name + ":" + phase
			if err := s.Pool.QueryRow(ctx, `SELECT run_id FROM service_event_facts WHERE source_key = $1`, key).Scan(&got); err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			if got != want {
				t.Errorf("%s run_id = %q, want id.Derive's %q", key, got, want)
			}
		}
	}
	// A recorded id is never rewritten.
	kept := ServiceEventFact{SourceKey: "cron:" + appID + ":kept:ended", AppID: appID, Type: EventFactCronRunEnded, At: at, Status: EventStatusFailed, RunID: "crr-keptkeptkeptkeptkept0"}
	if _, err := s.InsertServiceEventFact(ctx, kept); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, string(up)); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.Pool.QueryRow(ctx, `SELECT run_id FROM service_event_facts WHERE source_key = $1`, kept.SourceKey).Scan(&got); err != nil || got != kept.RunID {
		t.Errorf("recorded run_id became %q (%v)", got, err)
	}
}

// recordedRun is a finished run's facts exactly as the reconciler records them
// from App.status.runs (cronRunFacts): a start (when it started) and an end
// 30 s later, or at the cancel time for a run canceled before it started.
func recordedRun(appID, name string, at time.Time, status string, started bool) []ServiceEventFact {
	run := appv1alpha1.CronRun{Name: name, Status: status, FinishedAt: at.Format(time.RFC3339)}
	if started {
		run.StartedAt = at.Format(time.RFC3339)
		run.FinishedAt = at.Add(30 * time.Second).Format(time.RFC3339)
	}
	return cronRunFactsWithImage(appID, run, "")
}

// w35/m934: cron run history and usage overlap project ContainerStartedAt when
// tracked (omitting start and excluding from overlap when the container never
// started) while historical pre-migration rows fall back to the Job start.
func TestPGCronRunContainerStartedAtRoundTripAndFallback(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	_, appID := seedDiskApp(t, ctx, s)
	hour := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

	waitedRun := appv1alpha1.CronRun{
		Name:                  "cron-waited-3m",
		StartedAt:             hour.Add(10 * time.Minute).Format(time.RFC3339),
		ContainerStartedAt:    hour.Add(13 * time.Minute).Format(time.RFC3339),
		ContainerStartTracked: true,
		FinishedAt:            hour.Add(14 * time.Minute).Format(time.RFC3339),
		Status:                appv1alpha1.CronRunSucceeded,
	}
	pullFailRun := appv1alpha1.CronRun{
		Name:                  "cron-pull-fail",
		StartedAt:             hour.Add(20 * time.Minute).Format(time.RFC3339),
		ContainerStartTracked: true,
		FinishedAt:            hour.Add(21*time.Minute + 30*time.Second).Format(time.RFC3339),
		Status:                appv1alpha1.CronRunFailed,
		FailureReason:         appv1alpha1.CronRunReasonImagePullFailed,
		FailureMessage:        "manifest unknown",
		Image:                 "docker.io/acme/job:gone",
	}
	cancelWaitRun := appv1alpha1.CronRun{
		Name:                  "cron-cancel-wait",
		StartedAt:             hour.Add(25 * time.Minute).Format(time.RFC3339),
		ContainerStartTracked: true,
		FinishedAt:            hour.Add(27 * time.Minute).Format(time.RFC3339),
		Status:                appv1alpha1.CronRunCanceled,
	}
	// Job started in the previous hour (09:58), container waited 3m until 10:01
	// and ran 1m to 10:02: must NOT overlap [09:00, 10:00), MUST overlap [10:00, 11:00).
	crossHourWaitRun := appv1alpha1.CronRun{
		Name:                  "cron-cross-hour-wait",
		StartedAt:             hour.Add(-2 * time.Minute).Format(time.RFC3339),
		ContainerStartedAt:    hour.Add(1 * time.Minute).Format(time.RFC3339),
		ContainerStartTracked: true,
		FinishedAt:            hour.Add(2 * time.Minute).Format(time.RFC3339),
		Status:                appv1alpha1.CronRunSucceeded,
	}
	// Historical pre-m934 row: ContainerStartTracked=false, no ContainerStartedAt.
	historicalRun := appv1alpha1.CronRun{
		Name:       "cron-historical",
		StartedAt:  hour.Add(30 * time.Minute).Format(time.RFC3339),
		FinishedAt: hour.Add(31 * time.Minute).Format(time.RFC3339),
		Status:     appv1alpha1.CronRunSucceeded,
	}

	var facts []ServiceEventFact
	for _, r := range []appv1alpha1.CronRun{waitedRun, pullFailRun, cancelWaitRun, crossHourWaitRun, historicalRun} {
		facts = append(facts, cronRunFactsWithImage(appID, r, r.Image)...)
	}
	if err := s.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatalf("insert facts: %v", err)
	}

	// Point reads (CronRunRecord) and list reads (ListCronRunRecords) agree.
	byName := map[string]CronRunRecord{}
	list, err := s.ListCronRunRecords(ctx, appID, "", nil, 10)
	if err != nil {
		t.Fatalf("ListCronRunRecords: %v", err)
	}
	for _, rec := range list {
		byName[rec.Name] = rec
		one, ok, err := s.CronRunRecord(ctx, appID, rec.ID)
		if err != nil || !ok || !one.StartedAt.Equal(rec.StartedAt) || !one.FinishedAt.Equal(rec.FinishedAt) {
			t.Fatalf("CronRunRecord(%s) = (%+v, %v, %v), want %+v", rec.Name, one, ok, err, rec)
		}
	}

	if r := byName[waitedRun.Name]; !r.StartedAt.Equal(hour.Add(13*time.Minute)) || !r.FinishedAt.Equal(hour.Add(14*time.Minute)) {
		t.Errorf("waited run = %+v, want container start +13m to +14m", r)
	}
	if r := byName[pullFailRun.Name]; !r.StartedAt.IsZero() || !r.FinishedAt.Equal(hour.Add(21*time.Minute+30*time.Second)) {
		t.Errorf("pull-failed run = %+v, want zero StartedAt", r)
	}
	if r := byName[cancelWaitRun.Name]; !r.StartedAt.IsZero() || !r.FinishedAt.Equal(hour.Add(27*time.Minute)) {
		t.Errorf("canceled-waiting run = %+v, want zero StartedAt", r)
	}
	if r := byName[historicalRun.Name]; !r.StartedAt.Equal(hour.Add(30*time.Minute)) || !r.FinishedAt.Equal(hour.Add(31*time.Minute)) {
		t.Errorf("historical run = %+v, want Job start fallback +30m to +31m", r)
	}

	// Previous hour [09:00, 10:00): crossHourWaitRun waited until 10:01, so 0 overlaps.
	prevOverlap, err := s.CronRunsOverlapping(ctx, appID, hour.Add(-time.Hour), hour)
	if err != nil {
		t.Fatalf("CronRunsOverlapping(prev): %v", err)
	}
	if len(prevOverlap) != 0 {
		t.Errorf("previous hour overlap = %+v, want none (pending wait before 10:00 must not bill)", prevOverlap)
	}

	// Current hour [10:00, 11:00): only the three runs whose container ran (plus
	// historical) overlap; pullFailRun and cancelWaitRun are excluded so they bill 0.
	curOverlap, err := s.CronRunsOverlapping(ctx, appID, hour, hour.Add(time.Hour))
	if err != nil {
		t.Fatalf("CronRunsOverlapping(cur): %v", err)
	}
	var gotNames []string
	for _, r := range curOverlap {
		gotNames = append(gotNames, r.Name)
	}
	wantNames := []string{crossHourWaitRun.Name, waitedRun.Name, historicalRun.Name}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("current hour overlap = %v, want %v", gotNames, wantNames)
	}
	if !curOverlap[0].StartedAt.Equal(hour.Add(1*time.Minute)) || !curOverlap[1].StartedAt.Equal(hour.Add(13*time.Minute)) || !curOverlap[2].StartedAt.Equal(hour.Add(30*time.Minute)) {
		t.Errorf("current hour overlap starts = %+v", curOverlap)
	}
}

// TestPGCronRunContainerStartMigrationDownUp verifies 0417's down and up SQL
// round-trip cleanly on a migrated database inside a rolled-back transaction.
func TestPGCronRunContainerStartMigrationDownUp(t *testing.T) {
	s, ctx := newBillingTestStore(t)
	down, err := migrationsFS.ReadFile("migrations/0417_cron_run_container_started_at.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, err := migrationsFS.ReadFile("migrations/0417_cron_run_container_started_at.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("down 0417: %v", err)
	}
	countCols := func() int {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND table_name = 'service_event_facts'
			  AND column_name IN ('container_started_at', 'container_start_tracked')`,
		).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := countCols(); got != 0 {
		t.Fatalf("columns after down = %d, want 0", got)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-up 0417: %v", err)
	}
	if got := countCols(); got != 2 {
		t.Fatalf("columns after down+up = %d, want 2", got)
	}
}
