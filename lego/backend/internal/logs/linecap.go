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

import "time"

// Render's per-instance limit (w3/m506): "Render processes a maximum of 6,000
// application-generated log lines per minute for each running instance. Excess
// lines are dropped and do not appear in the explorer or log streams"
// (render.com/docs/logging). The shipper keeps a token bucket per pod, refilled
// at appLineRate up to appLineBurst, and drops the rest before Loki stores it
// (deploy/gitops/base/log-shipper.yaml, app_logs). A live tail reads the pods
// directly, so it keeps the same bucket per instance, or it would show lines
// history never stored. scripts/gitops-validate.sh pins the shipper's values.
const (
	appLineRate  = 100  // lines a second: 6,000 a minute
	appLineBurst = 6000 // lines
)

// A read that starts mid-log first replays an instance's earlier lines through
// its bucket without showing them, so the bucket holds what the shipper's does
// (w8/341). Before, a tail opened during a flood started full and showed up to
// 6,000 lines history had dropped. The warm-up is two refills long: a pod that
// wrote 150 lines a second or more through it (capWarmUpLines in capWarmUp)
// has emptied its bucket, as the shipper's is, and a quiet one starts full. A
// tail warms by time; the store-less read, which asks the kubelet for lines by
// count, warms by count.
const (
	capWarmUpSeconds = 2 * appLineBurst / appLineRate
	capWarmUp        = capWarmUpSeconds * time.Second
	capWarmUpLines   = appLineBurst + capWarmUpSeconds*appLineRate
)

// lineCap is one read's buckets, by instance, each the shipper's bucket for
// the same pod (its app_logs stage.limit sets refill_by_entry_timestamp,
// deploy/log-shipper/patches/limit-entry-timestamp.patch). A bucket counts a
// line at the line's own timestamp, not the clock: the shipper counts a line
// moments after it is written, while a tail may replay its start bound's
// backlog or drain late behind a slow viewer. Tokens are whole, one per
// 1/rate step of the timestamp on a grid fixed to the Unix epoch, capped at
// the burst, so two buckets fed the same lines keep the same ones once a
// flood has drained both or a quiet spell has filled both (w8/m525): their
// difference is a whole number of tokens that never grows and shrinks each
// time only one of them admits; fractional tokens would keep them apart for
// good. testdata/linecap-shared.json holds the shipper's test and this one to
// the same lines.
type lineCap struct {
	step    int64 // nanoseconds of a line's timestamp per token
	burst   int64
	buckets map[string]*lineBucket
}

type lineBucket struct {
	tokens  int64
	last    int64 // the step of the latest stamp counted
	stamped bool
}

func newLineCap() lineCap { return lineCapOf(appLineRate, appLineBurst) }

func lineCapOf(rate, burst int64) lineCap {
	return lineCap{step: int64(time.Second) / rate, burst: burst, buckets: map[string]*lineBucket{}}
}

// admit reports whether e survives its instance's bucket, spending a token if
// it does. Only an App container's own lines count: request lines, datastore
// logs and bex's platform lines are not application-generated, as on Render,
// and always pass.
func (c lineCap) admit(e LogEntry) bool {
	if e.Labels[LabelType] != LogTypeApp || e.Labels["container"] == progressContainer {
		return true
	}
	b := c.buckets[e.Labels[LabelInstance]]
	if b == nil {
		b = &lineBucket{tokens: c.burst}
		c.buckets[e.Labels[LabelInstance]] = b
	}
	// A bucket starts full at its first stamp's step, and a line stamped at
	// or before the last step counted (stderr behind stdout) refills nothing.
	// An unstamped line (the rest of a split line) is counted at the last
	// line's step.
	if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
		switch step := at.UnixNano() / c.step; {
		case !b.stamped:
			b.last, b.stamped = step, true
		case step > b.last:
			b.tokens, b.last = min(c.burst, b.tokens+step-b.last), step
		}
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Render states its window now: "Render processes a maximum of 6,000
// application-generated log lines in any rolling 60-second window for each
// running instance of a service" (render.com/docs/logging, read 2026-12-03).
// The bucket above keeps up to 12,000 lines in the first minute of a flood
// that follows a quiet spell. windowCap is the rule that replaces it
// (w3/m758): the tail and the store-less read still run the bucket until the
// shipper's pinned image carries this rule too, so that no deploy leaves the
// tail on one rule and history on the other.
const (
	appLineLimit  = 6000 // lines kept in any appLineWindow
	appLineWindow = time.Minute
	// appLineReseed is how often an instance's window is rebuilt from its
	// last minute of lines alone, so a reader that starts late can rebuild it
	// too (windowCap). Render does not document which lines of a flood it
	// keeps; five minutes is bex's choice: a shorter interval costs an on/off
	// flood more lines, a longer one makes a tail replay more.
	appLineReseed = 5 * time.Minute
)

// windowCap is one reader's windows, by instance. An instance's line is kept
// while fewer than limit of its lines were kept in the window before it, by
// the lines' own timestamps: a line that leaves the window makes room for one.
//
// That rule alone cannot be shared. Its state is the lines it kept, which
// depends on when a flood began, so a tail opened late in a flood would keep
// other lines than the shipper for as long as the flood lasts. So at every
// reseed boundary, on a grid fixed to the Unix epoch, an instance's window is
// replaced by its seed: the stamps of the last limit lines it wrote in the
// window before the boundary, kept or not. The seed depends on those lines
// alone, so a reader that starts one window before a boundary holds, from the
// boundary on, the window every other reader holds (replayFrom). It never
// holds fewer lines after any instant than the window it replaces (the lines
// kept in one window number at most limit and are among the lines written),
// so the cap survives the swap; a stream that stays under the cap keeps every
// line, because its seed is its window.
//
// A line stamped behind the one before it (stderr behind stdout) and the
// unstamped rest of a split line are counted at the latest stamp.
type windowCap struct {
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

func windowCapOf(limit int, window, reseed time.Duration) windowCap {
	return windowCap{limit: limit, window: int64(window), reseed: int64(reseed), instances: map[string]*instanceWindow{}}
}

// replayFrom is where a reader must start for its windows to hold, from at
// on, what a reader that started with the instance holds: one window before
// the latest boundary.
func (c windowCap) replayFrom(at time.Time) time.Time {
	ns := at.UnixNano()
	return time.Unix(0, ns-ns%c.reseed-c.window)
}

// admit reports whether e is kept. Only an App container's own lines count:
// request lines, datastore logs and bex's platform lines are not
// application-generated, as on Render, and always pass.
func (c windowCap) admit(e LogEntry) bool {
	if e.Labels[LabelType] != LogTypeApp || e.Labels["container"] == progressContainer {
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
func (c windowCap) keep(w *instanceWindow, at int64) bool {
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
