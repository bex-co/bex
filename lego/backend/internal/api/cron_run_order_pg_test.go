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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// runLogLine is one line of a cron job's log as GET /v1/logs answers it.
type runLogLine struct{ ID, Message, Timestamp string }

// readRunLog follows the pages of GET /v1/logs from the window q names to the
// last, and answers their lines oldest first.
func readRunLog(t *testing.T, h http.Handler, q url.Values) []runLogLine {
	t.Helper()
	var out []runLogLine
	for range 1000 {
		res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		var page struct {
			HasMore                    bool
			NextStartTime, NextEndTime string
			Logs                       []runLogLine
		}
		if err := json.Unmarshal(res.Body.Bytes(), &page); res.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/logs?%s = %d %s", q.Encode(), res.Code, res.Body.String())
		}
		out = append(out, page.Logs...)
		if !page.HasMore {
			if q.Get("direction") == logs.DirectionBackward {
				slices.Reverse(out)
			}
			return out
		}
		q.Set("startTime", page.NextStartTime)
		q.Set("endTime", page.NextEndTime)
	}
	t.Fatalf("the pages of %s do not end", q.Encode())
	return nil
}

// runLogMoments are the lines' minutes and the seconds they are placed at.
func runLogMoments(lines []runLogLine) (out []string) {
	for _, l := range lines {
		out = append(out, l.Timestamp[len("2026-12-30T10:"):])
	}
	return out
}

// TestPGLetGoRunsThatTouchReadInOrderOnEveryPage reads the log of a cron job
// whose every run waited for the one before it, from the runs' facts alone
// (w3-routine/336). Each run's started line reads after the ending in its
// second, and pages of any size, either way, read each line once, at the moment
// the whole read gives it. It holds for facts recorded at one moment, as
// versions before the fix did, and for a start recorded just after the ending it
// follows. The later run's Job name sorts first, the order the index then lists
// a pair of one moment in.
func TestPGLetGoRunsThatTouchReadInOrderOnEveryPage(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "cron-touch-"+uniqueRunSuffix(), store.PlanPro, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	loki := httptest.NewServer(stubLoki{})
	t.Cleanup(loki.Close)
	const runs = 14
	first := settledHour()
	end := first.Add(runs*time.Minute + 5*time.Second)

	for _, c := range []struct {
		name string
		step time.Duration // from an ending to the start recorded after it
	}{{"recorded at one moment", 0}, {"recorded a step apart", time.Microsecond}} {
		t.Run(c.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, store.App{
				TenantID: tenant.ID, Name: "job-" + uniqueRunSuffix(), Image: "nginx:1", Type: appv1alpha1.TypeCronJob,
				Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
			})
			if err != nil {
				t.Fatal(err)
			}
			var facts []store.ServiceEventFact
			for i := range runs {
				run := fmt.Sprintf("job-%d", 29970000-i)
				key, id := "cron:"+app.ID+":"+run, ids.Derive(ids.CronRun, run)
				started := first.Add(time.Duration(i) * time.Minute)
				ended := started.Add(time.Minute)
				if i > 0 {
					started = started.Add(c.step)
				}
				facts = append(facts,
					store.ServiceEventFact{SourceKey: key + ":started", AppID: app.ID, Type: store.EventFactCronRunStarted, At: started, RunID: id},
					store.ServiceEventFact{SourceKey: key + ":ended", AppID: app.ID, Type: store.EventFactCronRunEnded, At: ended, RunID: id, Status: store.EventStatusSucceeded})
			}
			if err := st.InsertServiceEventFacts(ctx, facts); err != nil {
				t.Fatal(err)
			}
			cr := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "job", Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant.ID, store.LabelAppID: app.ID}},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
			}
			base := &core.Base{Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true}}
			h, _ := serverWith(t, base, Deps{CronRunHistory: st, LogHistory: logs.NewLokiSource(loki.URL, loki.Client())})

			readFrom := func(start time.Time, direction string, limit int, text ...string) []runLogLine {
				t.Helper()
				return readRunLog(t, h, url.Values{"ownerId": {tenant.ID}, "resource": {app.ID}, "instance": {""}, "direction": {direction},
					"limit": {fmt.Sprint(limit)}, "startTime": {start.Format(time.RFC3339Nano)}, "endTime": {end.Format(time.RFC3339)}, "text": text})
			}
			read := func(direction string, limit int, text ...string) []runLogLine {
				t.Helper()
				return readFrom(first, direction, limit, text...)
			}

			all := read(logs.DirectionForward, 100)
			started, finished := renderlog.PlatformStep.Line("Cron job run started"), renderlog.PlatformSuccess.Line("Cron job run finished successfully")
			if len(all) != 2*runs {
				t.Fatalf("the log reads %d lines, want %d", len(all), 2*runs)
			}
			for i, l := range all {
				if want := []string{started, finished}[i%2]; l.Message != want {
					t.Fatalf("line %d is %q, want %q", i, l.Message, want)
				}
			}
			var starts, endings []runLogLine
			for i := range runs {
				starts, endings = append(starts, all[2*i]), append(endings, all[2*i+1])
			}
			for _, direction := range []string{logs.DirectionForward, logs.DirectionBackward} {
				for limit := range 13 {
					if got := read(direction, limit+1); !slices.Equal(got, all) {
						t.Errorf("%s, %d at a time = %s\nwant %s", direction, limit+1, runLogMoments(got), runLogMoments(all))
					}
					// A search reads on past the lines it drops (w3-routine/341).
					if got := read(direction, limit+1, "started"); !slices.Equal(got, starts) {
						t.Errorf("%s, a search for started, %d at a time = %s\nwant %s", direction, limit+1, runLogMoments(got), runLogMoments(starts))
					}
					if got := read(direction, limit+1, "finished"); !slices.Equal(got, endings) {
						t.Errorf("%s, a search for finished, %d at a time = %s\nwant %s", direction, limit+1, runLogMoments(got), runLogMoments(endings))
					}
				}
				// A search from the middle of a run, or of the second it ended in,
				// still reads the next start after that ending, which it drops.
				for _, opens := range []time.Duration{5*time.Minute + 30*time.Second, 6*time.Minute + 500*time.Millisecond} {
					if got := readFrom(first.Add(opens), direction, 5, "started"); !slices.Equal(got, starts[6:]) {
						t.Errorf("%s, a search for started from %s = %s\nwant %s", direction, opens, runLogMoments(got), runLogMoments(starts[6:]))
					}
				}
			}
		})
	}
}

// TestPGASearchOfRunLinesFindsEachOnEveryPage searches the log of a cron job
// whose runs ended in every way, the newest of them still in status.runs
// (w3-routine/341). Pages of any size, either way, find the lines the whole log
// holds for the search, each once and at its own moment. A dozen runs canceled
// one after another before they started write no line, and end no page early.
func TestPGASearchOfRunLinesFindsEachOnEveryPage(t *testing.T) {
	ctx, _, st := ownerGuardPG(t)
	tenant, err := st.CreateWorkspace(ctx, "cron-search-"+uniqueRunSuffix(), store.PlanPro, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, store.App{
		TenantID: tenant.ID, Name: "job-" + uniqueRunSuffix(), Image: "nginx:1", Type: appv1alpha1.TypeCronJob,
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}

	const runs, neverStarted, kept = 40, 12, 10
	first := settledHour()
	end := first.Add((runs + 1) * time.Minute)
	var facts []store.ServiceEventFact
	var status []appv1alpha1.CronRun // newest first, as the operator keeps them
	fact := func(run string, phase string, at time.Time, f store.ServiceEventFact) {
		f.SourceKey, f.AppID, f.At, f.RunID = "cron:"+app.ID+":"+run+":"+phase, app.ID, at, ids.Derive(ids.CronRun, run)
		facts = append(facts, f)
	}
	for i := range runs {
		name := fmt.Sprintf("job-%d", 29970000+i)
		started := first.Add(time.Duration(i) * time.Minute)
		ended := started.Add(time.Minute)
		run := appv1alpha1.CronRun{Name: name, StartedAt: started.Format(time.RFC3339)}
		f := store.ServiceEventFact{Type: store.EventFactCronRunEnded, Status: store.EventStatusFailed}
		code := int32(2 + i%8/4) // 2 and 3
		switch i % 4 {
		case 0:
			run.Status, f.Status = appv1alpha1.CronRunSucceeded, store.EventStatusSucceeded
		case 1:
			run.Status, run.FailureReason, run.ExitCode = appv1alpha1.CronRunFailed, appv1alpha1.CronRunReasonNonZeroExit, &code
			f.ReasonCode, f.ExitCode = store.EventReasonNonZeroExit, &code
		case 2:
			run.Status, run.FailureReason = appv1alpha1.CronRunFailed, appv1alpha1.CronRunReasonOOMKilled
			f.ReasonCode = store.EventReasonOOMKilled
		case 3:
			run.Status, f.Status = appv1alpha1.CronRunCanceled, store.EventStatusCanceled
			ended = ended.Add(345678 * time.Microsecond)
		}
		run.FinishedAt = ended.Format(time.RFC3339Nano)
		fact(name, "started", started, store.ServiceEventFact{Type: store.EventFactCronRunStarted})
		fact(name, "ended", ended, f)
		if i >= runs-kept {
			status = slices.Insert(status, 0, run)
		}
	}
	for i := range neverStarted {
		fact(fmt.Sprintf("job-manual-%d", i), "ended", first.Add(20*time.Minute+time.Duration(10+i)*time.Second),
			store.ServiceEventFact{Type: store.EventFactCronRunEnded, Status: store.EventStatusCanceled})
	}
	if err := st.InsertServiceEventFacts(ctx, facts); err != nil {
		t.Fatal(err)
	}

	loki := httptest.NewServer(stubLoki{})
	t.Cleanup(loki.Close)
	cr := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "job", Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant.ID, store.LabelAppID: app.ID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
		Status:     appv1alpha1.AppStatus{Runs: status},
	}
	base := &core.Base{Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{CronRunHistory: st, LogHistory: logs.NewLokiSource(loki.URL, loki.Client())})
	read := func(direction string, limit int, text ...string) []runLogLine {
		t.Helper()
		return readRunLog(t, h, url.Values{"ownerId": {tenant.ID}, "resource": {app.ID}, "instance": {""}, "direction": {direction},
			"limit": {fmt.Sprint(limit)}, "startTime": {first.Format(time.RFC3339)}, "endTime": {end.Format(time.RFC3339)}, "text": text})
	}

	all := read(logs.DirectionForward, 1000)
	if len(all) != 2*runs {
		t.Fatalf("the log reads %d lines, want %d", len(all), 2*runs)
	}
	for _, c := range []struct {
		text  []string
		lines int
		holds *regexp.Regexp
	}{
		{nil, 2 * runs, regexp.MustCompile("")},
		{[]string{"started"}, runs, regexp.MustCompile("started")},
		{[]string{"failed"}, runs / 2, regexp.MustCompile("failed")},
		{[]string{"exited with status 3"}, runs / 8, regexp.MustCompile("exited with status 3$")},
		{[]string{"/run failed$/"}, runs / 4, regexp.MustCompile("run failed$")},
		{[]string{"canceled"}, runs / 4, regexp.MustCompile("canceled")},
		{[]string{"canceled", "successfully"}, runs / 2, regexp.MustCompile("canceled|successfully")},
		{[]string{"cron job run"}, 2 * runs, regexp.MustCompile("")},
		{[]string{"no run says this"}, 0, regexp.MustCompile("no run says this")},
	} {
		var want []runLogLine
		for _, l := range all {
			if c.holds.MatchString(l.Message) {
				want = append(want, l)
			}
		}
		if len(want) != c.lines {
			t.Fatalf("the log holds %d lines for %q, want %d", len(want), c.text, c.lines)
		}
		for _, direction := range []string{logs.DirectionForward, logs.DirectionBackward} {
			for _, limit := range []int{1, 2, 7, 25, 1000} {
				if got := read(direction, limit, c.text...); !slices.Equal(got, want) {
					t.Errorf("%s, a search for %q, %d at a time = %s\nwant %s", direction, c.text, limit, runLogMoments(got), runLogMoments(want))
				}
			}
		}
	}
}
