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
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deployTable answers DeployReads from rows, size deploys to a batch, as
// store.PGStore reads them.
type deployTable struct {
	rows  []DeployProgress
	size  int
	calls int
	given int // deploys InWindow answered
	// failFrom makes the read with that number, from 1, and each after it fail.
	failFrom int
}

func (d *deployTable) reads() *DeployReads {
	return &DeployReads{
		InWindow: func(_ context.Context, _ string, w store.DeployWindow) ([]DeployProgress, time.Time, error) {
			d.calls++
			if d.failFrom > 0 && d.calls >= d.failFrom {
				return nil, time.Time{}, errors.New("the store is down")
			}
			var whole, ordered []DeployProgress
			for _, r := range d.rows {
				open := r.FinishedAt.IsZero()
				switch {
				case !w.End.IsZero() && r.CreatedAt.After(w.End), !open && r.FinishedAt.Before(w.Since):
				case w.Forward && r.CreatedAt.Before(w.Since), !w.Forward && (open || (!w.End.IsZero() && r.FinishedAt.After(w.End))):
					whole = append(whole, r)
				case w.After.IsZero(), w.Forward && r.CreatedAt.After(w.After), !w.Forward && r.FinishedAt.Before(w.After):
					ordered = append(ordered, r)
				}
			}
			if !w.After.IsZero() {
				whole = nil
			}
			moment := func(r DeployProgress) time.Time { return r.FinishedAt }
			slices.SortFunc(ordered, func(a, b DeployProgress) int { return b.FinishedAt.Compare(a.FinishedAt) })
			if w.Forward {
				moment = func(r DeployProgress) time.Time { return r.CreatedAt }
				slices.SortFunc(ordered, func(a, b DeployProgress) int { return a.CreatedAt.Compare(b.CreatedAt) })
			}
			var reached time.Time
			if len(ordered) >= d.size {
				reached = moment(ordered[d.size-1])
				past := slices.IndexFunc(ordered[d.size:], func(r DeployProgress) bool { return !moment(r).Equal(reached) })
				if past >= 0 {
					ordered = ordered[:d.size+past]
				}
			}
			whole = append(whole, ordered...)
			d.given += len(whole)
			return whole, reached, nil
		},
		OfReleases: func(_ context.Context, _ string, deployIDs []string, generations ...int64) ([]DeployProgress, error) {
			for _, r := range d.rows {
				if r.Generation > 0 && slices.Contains(deployIDs, r.ID) {
					generations = append(generations, r.Generation)
				}
			}
			return slices.DeleteFunc(slices.Clone(d.rows), func(r DeployProgress) bool {
				return !slices.Contains(deployIDs, r.ID) && !slices.Contains(generations, r.Generation)
			}), nil
		},
	}
}

// storeHolding is a log store that holds lines, oldest first.
func storeHolding(lines []LogEntry) LogHistorySource {
	return func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		var out []LogEntry
		for _, e := range lines {
			if q.wants(e.Labels[LabelType]) && q.keep(e) && q.keepPod(e.Labels[LabelInstance]) {
				e.Labels = map[string]string{LabelType: e.Labels[LabelType], LabelInstance: e.Labels[LabelInstance]}
				out = append(out, e)
			}
		}
		return q.capToLimit(out), nil
	}
}

// someDeploys is the history of a busy service: deploys one after another,
// some of them in bursts, that went live, crashed, were canceled mid-build or
// stayed open while others came and went, with a line of each build's pod and
// of each instance.
func someDeploys(r *rand.Rand, app string, n int, from time.Time) (rows []DeployProgress, stored []LogEntry) {
	at := from
	within := func(d time.Duration) time.Duration { return time.Duration(r.Int64N(int64(d))).Round(time.Microsecond) }
	for i := range n {
		if r.IntN(3) == 0 {
			at = at.Add(within(2 * time.Second))
		} else {
			at = at.Add(within(20 * time.Minute))
		}
		created := at
		d := DeployProgress{ID: ids.New(ids.Deploy), Generation: int64(i + 1), Repo: rolloutRepo, Branch: "main", Commit: "abc1234def5678",
			Built: r.IntN(3) > 0, CreatedAt: created, StartedAt: created.Truncate(time.Second), ReadAt: from.AddDate(1, 0, 0)}
		finished := created.Add(time.Second + within(3*time.Minute))
		switch r.IntN(6) {
		case 0:
			d.Status = "build_failed"
		case 1:
			d.Status, d.Built = deployStatusCanceled, true
		case 2:
			finished = created.Add(12 * time.Minute)
			d.Status, d.RolloutStartedAt = "update_failed", created.Add(5*time.Second)
			d.FirstExitAt, d.FirstExitCode = created.Add(20*time.Second).Truncate(time.Second), new(int32(1))
		case 3:
			// Longer than a batch of the others takes.
			finished = created.Add(within(6 * time.Hour))
			d.Status, d.DetectedHTTPPort = "deactivated", 10000
		default:
			d.Status, d.DetectedHTTPPort, d.LiveURLs = "live", 10000, []string{"https://web.onbex.co"}
		}
		d.FinishedAt = finished
		rows = append(rows, d)
		pod := appv1alpha1.BuildJobName(app, appv1alpha1.BuildRevision(d.Generation)) + "-aaaaa"
		line := func(t time.Time, kind, instance, msg string) {
			stored = append(stored, LogEntry{Timestamp: t.UTC().Format(time.RFC3339Nano), Message: msg,
				Labels: map[string]string{LabelType: kind, LabelInstance: instance}})
		}
		if d.Built {
			line(created.Add(700*time.Millisecond), LogTypeBuild, pod, fmt.Sprintf("build %d writes", i))
		}
		if d.Status == deployStatusCanceled {
			line(finished.Add(30*time.Second), LogTypeBuild, pod, fmt.Sprintf("build %d still writes", i))
		}
		if i%4 == 0 {
			line(finished.Add(time.Second), LogTypeApp, "web-1", fmt.Sprintf("listening for %d", i))
		}
	}
	// Two wait their turn.
	for range 2 {
		at = at.Add(time.Minute)
		rows = append(rows, DeployProgress{ID: ids.New(ids.Deploy), Repo: rolloutRepo, Branch: "main", Status: deployStatusQueued, CreatedAt: at, ReadAt: from.AddDate(1, 0, 0)})
	}
	slices.Reverse(rows) // newest first, as the store lists them
	sortByMoment(stored)
	return rows, stored
}

// walkDeployPages follows the pages of q to the end and answers every line in
// time order, each as its moment, text, id and build, and how many pages it read.
func walkDeployPages(t *testing.T, svc *Service, q LogQuery) (lines []string, pages int) {
	t.Helper()
	q.App = "web"
	for {
		if pages++; pages > 5000 {
			t.Fatalf("the pages of %s %q %d do not end", q.Direction, q.Search, q.Limit)
		}
		page, err := svc.queryLogPage(context.Background(), []string{"web"}, q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range page.Entries {
			got = append(got, strings.Join([]string{e.Timestamp, e.Message, logID(e), e.Labels[LabelBuild]}, " | "))
		}
		if q.Direction != DirectionForward {
			slices.Reverse(got)
			lines = append(got, lines...)
		} else {
			lines = append(lines, got...)
		}
		if !page.HasMore {
			return lines, pages
		}
		since, errSince := time.Parse(time.RFC3339Nano, page.NextStartTime)
		end, errEnd := time.Parse(time.RFC3339Nano, page.NextEndTime)
		if errSince != nil || errEnd != nil {
			t.Fatal(errSince, errEnd)
		}
		if since.Equal(q.Since) && end.Equal(q.End) {
			t.Fatalf("page %d of %s %q %d leads to itself", pages, q.Direction, q.Search, q.Limit)
		}
		q.Since, q.End = since, end
	}
}

// TestEveryPageSizeReadsTheSameDeployLines walks the log of 150 deploys of every
// kind in pages of several sizes, both ways, with reads that look at 30 deploys
// at most, and finds what one page of the whole window holds: each line once,
// in one order, a build line with its build (w3-routine/345).
func TestEveryPageSizeReadsTheSameDeployLines(t *testing.T) {
	r := rand.New(rand.NewPCG(345, 1))
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) // Build queued lines too
	app := waitingApp("web", appv1alpha1.ReasonRegistryCredsPending, "Waiting for the registry")
	app.Labels = map[string]string{core.LabelAppID: progressRes}
	app.Spec.Repo = rolloutRepo
	rows, stored := someDeploys(r, app.Name, 150, from.Add(time.Hour))
	end := rows[0].CreatedAt.Add(time.Hour)
	// The hook ran for one of the oldest deploys, two thirds of the log later.
	hooked := slices.IndexFunc(rows, func(d DeployProgress) bool { return d.Status == "live" && d.Generation < 30 })
	app.Status.InitialDeployHook = &appv1alpha1.PreDeployStatus{Generation: rows[hooked].Generation, Status: appv1alpha1.PreDeploySucceeded,
		StartedAt: rows[50].CreatedAt.Format(time.RFC3339), FinishedAt: rows[48].CreatedAt.Format(time.RFC3339)}

	serve := func(set func(*Service)) *Service {
		svc := newService(nil, app)
		svc.History = storeHolding(stored)
		set(svc)
		return svc
	}
	whole := serve(func(svc *Service) {
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return slices.Clone(rows), nil }
	})
	table := &deployTable{rows: rows, size: 3}
	paged := serve(func(svc *Service) {
		svc.DeployReads = table.reads()
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return slices.Clone(rows[:3]), nil }
	})

	for _, c := range []struct {
		types       []string
		text        []string
		least, most int // lines
	}{
		{nil, nil, 700, 5000},
		{[]string{LogTypeBuild}, nil, 200, 5000},
		{[]string{LogTypeApp}, nil, 400, 5000},
		{nil, []string{"Exited with status"}, 10, 150},
		{nil, []string{"canceled"}, 10, 150},
		{nil, []string{"initial deploy hook"}, 2, 2},
		{nil, []string{"registry credentials"}, 1, 1}, // the newest deploy's alone
		{nil, []string{"no deploy says this"}, 0, 0},
	} {
		q := LogQuery{Types: c.types, Search: c.text, Since: from, End: end}
		one := q
		one.Limit, one.maxLimit = 100_000, 100_000
		want, _ := walkDeployPages(t, whole, one)
		if len(want) < c.least || len(want) > c.most {
			t.Errorf("types %v, a search for %q: the log holds %d lines, want %d to %d", c.types, c.text, len(want), c.least, c.most)
		}
		for _, direction := range []string{DirectionBackward, DirectionForward} {
			for _, limit := range []int64{1, 7, 100, 1000} {
				q.Direction, q.Limit = direction, limit
				got, _ := walkDeployPages(t, paged, q)
				if !slices.Equal(got, want) {
					t.Errorf("types %v, a search for %q, %s %d at a time: %s", c.types, c.text, direction, limit, firstDifference(got, want))
				}
			}
		}
	}
}

// firstDifference says where got first differs from want.
func firstDifference(got, want []string) string {
	for i := range max(len(got), len(want)) {
		switch {
		case i >= len(got):
			return fmt.Sprintf("%d lines of %d, the first missing %q", len(got), len(want), want[i])
		case i >= len(want):
			return fmt.Sprintf("%d lines where there are %d, the first more %q", len(got), len(want), got[i])
		case got[i] != want[i]:
			return fmt.Sprintf("%d lines of %d, line %d is %q, want %q", len(got), len(want), i, got[i], want[i])
		}
	}
	return "the same"
}

// deploysApart are n live deploys of an image, one every gap from from, newest
// first, each with three lines: its start, live, and the port five minutes on.
func deploysApart(n int, from time.Time, gap time.Duration) []DeployProgress {
	var rows []DeployProgress
	for i := range n {
		created := from.Add(time.Duration(i) * gap)
		rows = append(rows, DeployProgress{ID: ids.New(ids.Deploy), Generation: int64(i + 1), Status: "live", Image: "nginx:1", CreatedAt: created,
			StartedAt: created, RolloutStartedAt: created, FinishedAt: created.Add(time.Second), DetectedHTTPPort: 80, ReadAt: from.AddDate(1, 0, 0)})
	}
	slices.Reverse(rows)
	return rows
}

// TestAReadLooksAtSoManyDeploys: a read stops once its page is full, and at its
// bound, with the lines up to there and where it stopped. It looks past the
// bound only while the deploys it read cover none of the window, and a page the
// store's lines fill reads the deploys of its own moments alone. A failed read
// of the deploys breaks no read of the log (w3-routine/345).
func TestAReadLooksAtSoManyDeploys(t *testing.T) {
	from := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	const deploys, size = 100, 3
	for _, c := range []struct {
		name     string
		gap      time.Duration
		text     string
		limit    int64
		stored   bool // the store holds a line a second, over the window's last minute and its first
		last     bool // the window opens at the last deploy's creation and ends at its finish
		failFrom int
		reads    int
		partial  bool
		backward int // lines
		forward  int
	}{
		{name: "a search no deploy answers", gap: time.Hour, text: "nothing says this", reads: maxDeployBatches, partial: true},
		// A deploy past the bound can still have a line up to five minutes after
		// the last one read finished, or from the second before it was created, so
		// the lines beyond that moment wait for the next page.
		{name: "a search few deploys answer", gap: 4 * time.Minute, text: "live", reads: maxDeployBatches, partial: true,
			backward: maxDeployBatches*size - 2, forward: maxDeployBatches*size - 1},
		// The port and its docs line share a moment, which a page never splits.
		{name: "a page three deploys fill", gap: time.Hour, limit: 5, reads: 1, backward: 6, forward: 5},
		{name: "a page the store's lines fill", gap: 10 * time.Second, limit: 20, stored: true, text: "stored", reads: 1, backward: 20, forward: 20},
		{name: "a hundred deploys in a minute", gap: 600 * time.Millisecond, last: true, text: "live", reads: 34, backward: 2, forward: 2},
		{name: "the store fails at once", gap: time.Hour, failFrom: 1, reads: 1},
		{name: "the store fails later", gap: time.Hour, text: "live", failFrom: 3, reads: 3, partial: true, backward: 2*size - 1, forward: 2*size - 1},
	} {
		for direction, want := range map[string]int{DirectionBackward: c.backward, DirectionForward: c.forward} {
			t.Run(c.name+", "+direction, func(t *testing.T) {
				rows := deploysApart(deploys, from, c.gap)
				table := &deployTable{rows: rows, size: size, failFrom: c.failFrom}
				q := LogQuery{App: "web", Types: []string{LogTypeApp}, Since: from, End: rows[0].FinishedAt.Add(deployTail), Limit: cmp.Or(c.limit, 1000), Direction: direction}
				if c.last {
					q.Since, q.End = rows[0].CreatedAt, rows[0].FinishedAt
				}
				if c.text != "" {
					q.Search = []string{c.text}
				}
				var stored []LogEntry
				if c.stored {
					table.size = deploys / 2
					for i := range 120 {
						at := q.Since.Add(time.Duration(i) * time.Second)
						if i >= 60 {
							at = q.End.Add(time.Duration(i-120) * time.Second)
						}
						stored = append(stored, LogEntry{Timestamp: at.Format(time.RFC3339Nano), Message: "stored", Labels: map[string]string{LabelType: LogTypeApp}})
					}
				}
				svc := newService(nil, sampleApp("web"))
				svc.History, svc.DeployReads = storeHolding(stored), table.reads()
				entries, err := svc.QueryLogs(context.Background(), q)
				var partial *ScanIncompleteError
				if errors.As(err, &partial) != c.partial || (err != nil && partial == nil) {
					t.Fatalf("err = %v, want a read that stopped: %v", err, c.partial)
				}
				if partial != nil {
					entries = partial.Entries
					for _, e := range entries {
						if !q.inScan(e, partial.ScannedTo) {
							t.Errorf("a line at %s lies beyond %s, where the read stopped", e.Timestamp, partial.ScannedTo)
						}
					}
				}
				if len(entries) != want {
					t.Errorf("%d lines, want %d", len(entries), want)
				}
				if c.stored && table.given > size {
					t.Errorf("a full page read %d deploys, want the %d of its own moments", table.given, size)
				}
				if table.calls != c.reads {
					t.Errorf("%d reads of the deploys, want %d", table.calls, c.reads)
				}
			})
		}
	}
}

// TestAnOldBuildIsNamedAndFound: the build of a deploy that 149 others followed
// labels its lines, answers its build filter and its deploy's scope, and is
// among the window's builds, as a new one's is (w3-routine/345).
func TestAnOldBuildIsNamedAndFound(t *testing.T) {
	const deploys, newest = 150, 100
	from := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: progressRes}
	app.Spec.Repo = rolloutRepo
	rows := deploysApart(deploys, from, 10*time.Minute)
	var stored []LogEntry
	pods := map[string]string{} // deploy id → its build's pod
	for i := range rows {
		d := &rows[i]
		d.Status, d.Built, d.Repo, d.DetectedHTTPPort, d.RolloutStartedAt = deployStatusCanceled, true, rolloutRepo, 0, time.Time{}
		pods[d.ID] = appv1alpha1.BuildJobName(app.Name, appv1alpha1.BuildRevision(d.Generation)) + "-aaaaa"
		stored = append(stored, LogEntry{Timestamp: d.CreatedAt.Add(500 * time.Millisecond).Format(time.RFC3339Nano), Message: "the build of " + d.ID,
			Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: pods[d.ID]}})
	}
	// The initial deploy hook writes as the second deploy builds, long after the
	// one it ran for.
	hook := rows[newest-1].Generation
	app.Status.InitialDeployHook = &appv1alpha1.PreDeployStatus{Generation: hook, Status: appv1alpha1.PreDeployRunning, StartedAt: rows[deploys-2].CreatedAt.Format(time.RFC3339)}
	stored = append(stored, LogEntry{Timestamp: rows[deploys-2].CreatedAt.Add(time.Second).Format(time.RFC3339Nano), Message: "the hook writes",
		Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: appv1alpha1.InitialDeployHookJobName(app.Name, appv1alpha1.BuildRevision(hook)) + "-aaaaa"}})
	sortByMoment(stored)

	svc := newService(nil, app)
	held := 0 // reads for the last line of a canceled build
	svc.History = func(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
		if q.Limit == 1 && len(q.includeJobs) == 1 {
			held++
		}
		return storeHolding(stored)(ctx, ns, q)
	}
	svc.LabelValues = func(_ context.Context, _, label string, q LogQuery) ([]string, error) {
		if label == LabelType {
			return nil, nil
		}
		var out []string
		for _, e := range stored {
			if q.keep(e) && q.keepPod(e.Labels[LabelInstance]) {
				out = append(out, e.Labels[LabelInstance])
			}
		}
		return out, nil
	}
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return slices.Clone(rows[:newest]), nil
	}
	svc.DeployReads = (&deployTable{rows: rows, size: newest}).reads()
	ctx, window := context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}, Since: from, End: rows[0].FinishedAt.Add(time.Minute), Limit: 1000, maxLimit: 1000}

	entries, err := svc.QueryLogs(ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, e := range entries {
		if id, ok := strings.CutPrefix(e.Message, "the build of "); ok {
			named++
			if got := e.Labels[LabelBuild]; got != store.DeployBuildID(id) {
				t.Errorf("a line of deploy %s names build %q", id, got)
			}
		}
	}
	if named != deploys {
		t.Errorf("%d builds have a line, want %d", named, deploys)
	}

	held = 0
	none := window
	none.Search = []string{"no build says this"}
	if entries, err := svc.QueryLogs(ctx, none); err != nil || len(entries) != 0 {
		t.Errorf("a search nothing answers = %d lines, %v", len(entries), err)
	}
	for label, want := range map[string]int{LabelBuild: deploys, LabelType: 1} {
		if got, err := svc.LogLabelValues(ctx, label, window); err != nil || len(got) != want {
			t.Errorf("%d values of %s (%v), want %d", len(got), label, err, want)
		}
	}
	if held > 0 {
		t.Errorf("%d reads looked for a build's last line, though no answer shows it", held)
	}

	reads := svc.DeployReads
	svc.DeployReads = (&deployTable{failFrom: 1}).reads()
	if got, err := svc.LogLabelValues(ctx, LabelBuild, window); err == nil {
		t.Errorf("without a read of the deploys the window lists %d builds, want an error", len(got))
	}
	svc.DeployReads = reads

	for _, d := range []DeployProgress{rows[deploys-1], rows[newest], rows[0]} {
		for name, scope := range map[string]func(*LogQuery){
			"build filter": func(q *LogQuery) { q.Build = []string{store.DeployBuildID(d.ID)} },
			"deploy scope": func(q *LogQuery) {
				q.Deploy, q.Since, q.End = d.ID, d.CreatedAt.Add(-time.Hour), d.FinishedAt.Add(time.Hour)
			},
		} {
			q := window
			scope(&q)
			entries, err := svc.QueryLogs(ctx, q)
			var got []string
			for _, e := range entries {
				got = append(got, displayText(e.Message))
			}
			if want := []string{"==> Building from " + rolloutRepo, "the build of " + d.ID, deployCanceled}; err != nil || !slices.Equal(got, want) {
				t.Errorf("%s of deploy %d = %q (%v), want %q", name, d.Generation, got, err, want)
			}
		}
	}
}
