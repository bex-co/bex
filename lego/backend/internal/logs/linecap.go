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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's per-instance limit: "Render processes a maximum of 6,000
// application-generated log lines in any rolling 60-second window for each
// running instance of a service. If an instance generates logs in excess of
// this limit, Render drops the excess log lines. Dropped log lines don't
// appear in the log explorer or in log streams" (render.com/docs/logging,
// read 2026-12-03). The shipper keeps that window per pod and drops the rest
// before Loki stores it (deploy/gitops/base/log-shipper.yaml, app_logs). A
// live tail reads the pods directly, so it keeps the same window per
// instance, or it would show lines history never stored.
// scripts/gitops-validate.sh holds the shipper's values to these.
const (
	appLineLimit  = 6000 // lines kept in any appLineWindow
	appLineWindow = time.Minute
	// appLineReseed is how often an instance's window is rebuilt from its
	// last minute of lines alone, so a reader that starts late can rebuild it
	// too (lineCap). Render does not document which lines of a flood it
	// keeps; five minutes is bex's choice: a shorter interval costs an on/off
	// flood more lines, a longer one makes a tail replay more.
	appLineReseed = 5 * time.Minute
)

// lineCap is one reader's windows, by instance, each the shipper's window for
// the same pod (its app_logs stage.limit sets entry_window,
// deploy/log-shipper/patches/limit-entry-timestamp.patch). An instance's line
// is kept while fewer than limit of its lines were kept in the window before
// it, by the lines' own timestamps: a line that leaves the window makes room
// for one. The shipper counts a line moments after it is written, while a
// tail may replay its start bound's backlog or drain late behind a slow
// viewer, so neither counts by the clock.
//
// That rule alone cannot be shared. Its state is the lines it kept, which
// depends on when a flood began, so a tail opened late in a flood would keep
// other lines than the shipper for as long as the flood lasts (w8/m525 fixed
// that for the token bucket this replaced). So at every reseed boundary, on a
// grid fixed to the Unix epoch, an instance's window is replaced by its seed:
// the stamps of the last limit lines it wrote in the window before the
// boundary, kept or not. The seed depends on those lines alone, so a reader
// that starts one window before a boundary holds, from the boundary on, the
// window every other reader holds (replayFrom). It never holds fewer lines
// after any instant than the window it replaces (the lines kept in one window
// number at most limit and are among the lines written), so the cap survives
// the swap; a stream that stays under the cap keeps every line, because its
// seed is its window.
//
// A line stamped behind the one before it (stderr behind stdout) and the
// unstamped rest of a split line are counted at the latest stamp.
// testdata/linewindow-shared.json holds the shipper's test and this one to
// the same lines.
type lineCap struct {
	limit     int
	window    int64 // nanoseconds of a line's timestamp
	reseed    int64 // nanoseconds between boundaries; at least window
	instances map[string]*instanceWindow
}

type instanceWindow struct {
	kept    stampQueue // the lines kept in the window before last
	seed    stampQueue // the last limit lines stamped in the window before next
	last    int64      // the latest stamp counted
	next    int64      // the next boundary
	started bool
}

func newLineCap() lineCap { return lineCapOf(appLineLimit, appLineWindow, appLineReseed) }

func lineCapOf(limit int, window, reseed time.Duration) lineCap {
	return lineCap{limit: limit, window: int64(window), reseed: int64(reseed), instances: map[string]*instanceWindow{}}
}

// replayFrom is where a reader must start for its windows to hold, from at
// on, what a reader that started with the instance holds: one window before
// the latest boundary. A tail opens each App follow there and passes the
// earlier lines through the cap without showing them (followPods): a tail
// that starts with nothing counted shows up to 6,000 lines of a flood that
// history dropped (w8/341).
func (c lineCap) replayFrom(at time.Time) time.Time {
	ns := at.UnixNano()
	return time.Unix(0, ns-ns%c.reseed-c.window)
}

// capWarmUpLines is how many lines the store-less read counts before the
// ones it shows (readPodLogs). It asks the kubelet for lines by count, so it
// cannot start a window before a boundary; the cap's worth of earlier lines
// fills its window as a seed would, with the last limit lines written.
const capWarmUpLines = appLineLimit

// admit reports whether e is kept. Only an App container's own lines count:
// request lines, datastore logs (a Postgres's carry type app too, w6/326) and
// bex's platform lines are not application-generated, as on Render, and
// always pass.
func (c lineCap) admit(e LogEntry) bool {
	if e.Labels[LabelType] != LogTypeApp || e.Labels["container"] != core.AppContainer {
		return true
	}
	w := c.instances[e.Labels[LabelInstance]]
	if w == nil {
		w = &instanceWindow{}
		c.instances[e.Labels[LabelInstance]] = w
	}
	at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	switch {
	case err == nil:
		return c.keep(w, at.UnixNano())
	case w.started:
		return c.keep(w, w.last)
	}
	// An unstamped line before any stamped one has no time to be counted at.
	return true
}

// keep counts a line of w stamped at and reports whether it is kept.
func (c lineCap) keep(w *instanceWindow, at int64) bool {
	switch {
	case !w.started:
		w.started, w.last, w.next = true, at, at-at%c.reseed+c.reseed
	case at > w.last:
		w.last = at
	default:
		at = w.last
	}
	if at >= w.next {
		// The seed is of the window before the boundary just passed. After a
		// silence that passed an earlier boundary too it is of an older
		// window, whose stamps the line below drops: a boundary is at least
		// a window after the one before it.
		w.kept, w.seed = w.seed, w.kept
		w.seed.clear()
		w.next = at - at%c.reseed + c.reseed
	}
	if at >= w.next-c.window {
		w.seed.push(at, c.limit)
	}
	w.kept.dropThrough(at - c.window)
	if w.kept.n == c.limit {
		return false
	}
	w.kept.push(at, c.limit)
	return true
}

// stampQueue is line stamps, oldest first. It grows as they arrive, so only
// an instance that floods holds limit of them.
type stampQueue struct {
	buf     []int64
	head, n int
}

// push adds a stamp, dropping the oldest of a queue that holds most.
func (q *stampQueue) push(at int64, most int) {
	if q.n == most {
		q.head, q.n = (q.head+1)%len(q.buf), q.n-1
	}
	if q.n == len(q.buf) {
		grown := make([]int64, min(most, max(64, 2*len(q.buf))))
		for i := range q.n {
			grown[i] = q.buf[(q.head+i)%len(q.buf)]
		}
		q.buf, q.head = grown, 0
	}
	q.buf[(q.head+q.n)%len(q.buf)] = at
	q.n++
}

// dropThrough drops the stamps at or before at.
func (q *stampQueue) dropThrough(at int64) {
	for q.n > 0 && q.buf[q.head] <= at {
		q.head, q.n = (q.head+1)%len(q.buf), q.n-1
	}
}

func (q *stampQueue) clear() { q.head, q.n = 0, 0 }
