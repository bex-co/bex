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

package egressquery

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"k8s.io/utils/lru"
)

const (
	hourSeconds = 3600
	// hourSettled is how long after a whole hour ends its answer may still
	// change: two of the 15 s scrape intervals, so a scrape in flight at the
	// boundary is never frozen out.
	hourSettled = 30
	// hoursKept is how many whole hours a query keeps: past the longest window
	// a read covers, a 31-day month or a 30-day chart.
	hoursKept = 32 * 24
	// maxHourQueries bounds the queries a Reader keeps hours of, the least
	// recently read dropped first. A web service has nine, three per source: its
	// month's bytes and its health, 0.7 MB for a full month on an eleven-target
	// fleet, and its chart at one step, 0.7 MB more. That is about 60 MB in all.
	maxHourQueries = 384
	// maxRangePoints is the most points per series Prometheus answers a range
	// query with, so no chart is longer, and a query keeps no more of them.
	maxRangePoints = 11_000
	// boundaryReach is how far on each side of an hour boundary a counter reset
	// across it is looked for: Prometheus's own staleness lookback.
	boundaryReach = 300
)

// Reader answers the interactive reads of a resource's egress (ADR023 §
// Observability reads vs billing reads): its bytes this month, its bytes in
// each step of a chart, and whether a source was healthy over a window. A whole
// UTC hour that has ended no longer changes, so a Reader asks Prometheus about
// each once and keeps the answer; a read then queries only the parts of its
// window outside those hours. Share one Reader between the reads of a process.
type Reader struct {
	// Store, when set before the first read, keeps the answers for the next
	// process and the other replicas too.
	Store HourStore

	base string
	hc   *http.Client
	now  func() time.Time

	mu   sync.Mutex // makes looking up a query's hours and adding them one step
	kept *lru.Cache // query -> *hourAnswers
}

// NewReader returns a Reader of the Prometheus at base.
func NewReader(base string, hc *http.Client) *Reader {
	return &Reader{base: base, hc: hc, now: time.Now, kept: lru.New(maxHourQueries)}
}

// hourAnswers are one query's answers in each whole UTC hour, oldest first,
// keyed by the hour's end in Unix seconds.
type hourAnswers struct {
	reading chan struct{} // held while byEnd is used, so reads that overlap ask for an hour once
	byEnd   map[int64][]termSample
}

// hours returns query's answers in each whole hour from the one that ends at
// first through the one that ends at last, evaluated every step seconds up to
// the hour's end. One query is always read at one step, which divides an hour.
// It asks Prometheus only for the hours neither it nor the store holds.
func (r *Reader) hours(ctx context.Context, query string, step, first, last int64) ([][]termSample, error) {
	kept := r.answers(query)
	select {
	case kept.reading <- struct{}{}:
		defer func() { <-kept.reading }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	settled := r.now().Unix() - hourSettled
	r.recall(ctx, query, kept, first, min(last, settled/hourSeconds*hourSeconds))
	out := make([][]termSample, 0, (last-first)/hourSeconds+1)
	for end := first; end <= last; {
		if answer, ok := kept.byEnd[end]; ok {
			out = append(out, answer)
			end += hourSeconds
			continue
		}
		until := end
		for until < last && (until+2*hourSeconds-end)/step <= maxRangePoints {
			if _, ok := kept.byEnd[until+hourSeconds]; ok {
				break
			}
			until += hourSeconds
		}
		read, err := r.byHour(ctx, query, step, end-hourSeconds+step, until)
		if err != nil {
			return nil, err
		}
		ended := map[int64][]termSample{}
		for ; end <= until; end += hourSeconds {
			if end <= settled {
				kept.byEnd[end], ended[end] = read[end], read[end]
			}
			out = append(out, read[end])
		}
		r.share(ctx, query, ended)
	}
	keep := min(hoursKept, int(maxRangePoints*step/hourSeconds)+1) // the longest read's, the hour before a chart included
	if extra := len(kept.byEnd) - keep; extra > 0 {
		for _, end := range slices.Sorted(maps.Keys(kept.byEnd))[:extra] {
			delete(kept.byEnd, end)
		}
	}
	return out, nil
}

func (r *Reader) answers(query string) *hourAnswers {
	r.mu.Lock()
	defer r.mu.Unlock()
	if kept, ok := r.kept.Get(query); ok {
		return kept.(*hourAnswers)
	}
	kept := &hourAnswers{reading: make(chan struct{}, 1), byEnd: map[int64][]termSample{}}
	r.kept.Add(query, kept)
	return kept
}

// byHour evaluates query every step seconds from start through end, and returns
// the answers in each hour, keyed as hourAnswers are.
func (r *Reader) byHour(ctx context.Context, query string, step, start, end int64) (map[int64][]termSample, error) {
	matrix, err := fetchMatrix(ctx, r.hc, r.base, "query_range", url.Values{
		"query": {query},
		"start": {strconv.FormatInt(start, 10)},
		"end":   {strconv.FormatInt(end, 10)},
		"step":  {strconv.FormatInt(step, 10)},
	})
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]termSample, (end-start)/hourSeconds+1)
	for _, series := range matrix {
		term := newTermSeries(series.metric)
		for _, sample := range series.samples {
			hour := hourEnd(int64(sample.Time))
			out[hour] = append(out[hour], termSample{term, sample.Value})
		}
	}
	return out, nil
}

// hourEnd is the end of the whole hour an instant is in; an hour's end is in it.
func hourEnd(at int64) int64 { return (at + hourSeconds - 1) / hourSeconds * hourSeconds }

// at evaluates the terms of one query at one instant.
func (r *Reader) at(ctx context.Context, query string, instant int64) ([]termSample, error) {
	vector, err := fetchInstantVector(ctx, r.hc, r.base, query, time.Unix(instant, 0))
	if err != nil {
		return nil, err
	}
	out := make([]termSample, 0, len(vector))
	for _, item := range vector {
		sample, err := parseSample(item.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, termSample{newTermSeries(item.Metric), sample.Value})
	}
	return out, nil
}

// MonthToDate returns the bytes a source sent over [since, at], and whether it
// was healthy throughout: Health over that window. The bytes are the whole UTC
// hours that have ended, each at what the hourly meter bills for it (Billed),
// plus the hour in progress as an exact counter delta (ExactDelta). An ended
// hour's figure is fixed, so the total never shrinks between reads, as one
// increase() over a window that grows with every read did for a flat counter
// (w4/468, w4/477). A window inside one hour is just the delta.
func (r *Reader) MonthToDate(ctx context.Context, spec Spec, since, at time.Time) (bytes float64, healthy bool, err error) {
	w := newHourWindow(at, at.Sub(since))
	current := ""
	if seconds := w.end - max(w.last, w.start); seconds > 0 {
		current = ExactDelta(spec, seconds)
	}
	healthy, bytes, err = r.judge(ctx, spec, w, true, current)
	if err != nil {
		return 0, false, err
	}
	firstHour := since.Truncate(time.Hour).Unix()
	if firstHour >= w.last {
		return bytes, healthy, nil
	}
	ended, err := r.hours(ctx, Billed(spec, hourSeconds), hourSeconds, firstHour+hourSeconds, w.last)
	if err != nil {
		return 0, false, err
	}
	for _, hour := range ended {
		for _, sample := range hour {
			bytes += sample.value
		}
	}
	return bytes, healthy, nil
}

// OnHourGrid reports whether a chart read every step seconds from `from` has the
// same points in every UTC hour, which is what lets a Reader keep them.
func OnHourGrid(from time.Time, step int64) bool {
	return step > 0 && hourSeconds%step == 0 && from.Unix()%step == 0
}

// Increases returns the bytes a source sent in the step seconds before each
// point of a chart, from `from` through `at`: what a range query of
// IncreaseOrZero over them answers. The chart must be OnHourGrid.
func (r *Reader) Increases(ctx context.Context, spec Spec, from, at time.Time, step int64) ([]float64, error) {
	query := IncreaseOrZero(spec, step)
	start, end := from.Unix(), at.Unix()
	first, last := hourEnd(start), end/hourSeconds*hourSeconds
	hours, err := r.hours(ctx, query, step, first, last)
	if err != nil {
		return nil, err
	}
	if len(hours) > 0 {
		// The hour `from` is in is kept whole. Its points before `from` are not
		// the chart's: every one but the last when `from` is the hour's end.
		before := (start-first+hourSeconds)/step - 1
		hours[0] = hours[0][min(int(before), len(hours[0])):]
	}
	if next := max(last+step, start); next <= end {
		current, err := r.byHour(ctx, query, step, next, end)
		if err != nil {
			return nil, err
		}
		hours = append(hours, current[last+hourSeconds])
	}
	out := make([]float64, 0, (end-start)/step+1)
	for _, hour := range hours {
		for _, sample := range hour {
			out = append(out, sample.value)
		}
	}
	// Every step has an answer, a zero when nothing was scraped, so a point's
	// place among them is its time.
	if want := (end-start)/step + 1; int64(len(out)) != want {
		return nil, fmt.Errorf("prometheus answered %d of a chart's %d points", len(out), want)
	}
	return out, nil
}

// Healthy reports whether a source was healthy over the `length` ending at
// `at`: Health over that window.
func (r *Reader) Healthy(ctx context.Context, spec Spec, length time.Duration, at time.Time) (bool, error) {
	healthy, _, err := r.judge(ctx, spec, newHourWindow(at, length), false, "")
	return healthy, err
}

// hourWindow is a window cut at the UTC hours in it, in Unix seconds: from
// start to first, then whole hours to last, then to end. It holds no whole hour
// when first is not before last.
type hourWindow struct {
	start, first, last, end int64
}

func newHourWindow(at time.Time, length time.Duration) hourWindow {
	end := at.Unix()
	start := end - int64(length/time.Second)
	return hourWindow{
		start: start,
		first: hourEnd(start),
		last:  end / hourSeconds * hourSeconds,
		end:   end,
	}
}

// judge reports whether spec was healthy over w, and the value of the query
// beside, if any, at w's end, read in the same request where it can be.
//
// A window with a whole hour in it is judged from the terms of its pieces, so
// only the parts outside its whole hours are read again (healthyPieces). A
// source with a drained gauge is judged piece by piece instead (judgeByTarget).
func (r *Reader) judge(ctx context.Context, spec Spec, w hourWindow, fixedStart bool, beside string) (healthy bool, value float64, err error) {
	if spec.DrainedMetric != "" && w.first < w.last {
		return r.judgeByTarget(ctx, spec, w, fixedStart, beside)
	}
	if w.first >= w.last {
		health, err := Instant(ctx, r.hc, r.base, Health(spec, w.end-w.start), time.Unix(w.end, 0))
		if err != nil || beside == "" {
			return health >= 1, 0, err
		}
		value, err = Instant(ctx, r.hc, r.base, beside, time.Unix(w.end, 0))
		return health >= 1, value, err
	}
	before, err := r.partHourBefore(ctx, spec, w, fixedStart)
	if err != nil {
		return false, 0, err
	}
	hours, err := r.hours(ctx, wholeHourTerms(spec), hourSeconds, w.first+hourSeconds, w.last)
	if err != nil {
		return false, 0, err
	}
	after, err := r.partHourAfter(ctx, spec, w, beside)
	if err != nil {
		return false, 0, err
	}
	for _, sample := range after {
		if sample.series.term == termBeside {
			value = sample.value
		}
	}
	return healthyPieces(spec, w, before, hours, after), value, nil
}

// judgeByTarget judges a source with a drained gauge, the edge's HTTP
// counters and a Postgres's or Key Value's proxy, one pod at a time
// (targetHealth) in each piece of w: each whole hour as the hourly meter
// judges it for billing, kept like any ended hour, the part before them,
// kept too when the start is fixed, and the part after them, read with the
// query beside (w37/m1149). The window is healthy when every piece is; a
// piece with no answer is not.
func (r *Reader) judgeByTarget(ctx context.Context, spec Spec, w hourWindow, fixedStart bool, beside string) (healthy bool, value float64, err error) {
	// read takes the query beside from a piece's samples, and reports
	// whether the piece passed.
	read := func(samples []termSample) (passed bool) {
		for _, sample := range samples {
			switch sample.series.term {
			case termBeside:
				value = sample.value
			case termPiece:
				passed = passed || sample.value >= 1
			}
		}
		return passed
	}
	piece := func(seconds int64) string { return term(termPiece, Health(spec, seconds)) }
	healthy = true
	if seconds := w.first - w.start; seconds > 0 {
		var before []termSample
		if fixedStart {
			kept, err := r.hours(ctx, piece(seconds), hourSeconds, w.first, w.first)
			if err != nil {
				return false, 0, err
			}
			before = kept[0]
		} else if before, err = r.at(ctx, piece(seconds), w.first); err != nil {
			return false, 0, err
		}
		healthy = read(before)
	}
	hours, err := r.hours(ctx, hourHealth(spec), hourSeconds, w.first+hourSeconds, w.last)
	if err != nil {
		return false, 0, err
	}
	for _, hour := range hours {
		healthy = read(hour) && healthy
	}
	var terms []string
	seconds := w.end - w.last
	if seconds > 0 {
		terms = append(terms, piece(seconds))
	}
	if beside != "" {
		terms = append(terms, term(termBeside, beside))
	}
	if len(terms) == 0 {
		return healthy, value, nil
	}
	after, err := r.at(ctx, anyOf(terms), w.end)
	if err != nil {
		return false, 0, err
	}
	if passed := read(after); seconds > 0 {
		healthy = passed && healthy
	}
	return healthy, value, nil
}

// partHourBefore reads the terms of the part of w before its first whole hour.
// A fixed start's are kept as a whole hour's are. A chart's start moves with
// every read, so nothing would read its own again.
func (r *Reader) partHourBefore(ctx context.Context, spec Spec, w hourWindow, fixedStart bool) ([]termSample, error) {
	seconds := w.first - w.start
	if seconds == 0 {
		return nil, nil
	}
	query := anyOf(append(windowTerms(spec, seconds), resetTerm(termReset, spec, seconds+boundaryReach, -boundaryReach)))
	if !fixedStart {
		return r.at(ctx, query, w.first)
	}
	kept, err := r.hours(ctx, query, hourSeconds, w.first, w.first)
	if err != nil {
		return nil, err
	}
	return kept[0], nil
}

// partHourAfter reads the terms of the part of w after its last whole hour,
// those that only w's end has, and the query beside.
func (r *Reader) partHourAfter(ctx context.Context, spec Spec, w hourWindow, beside string) ([]termSample, error) {
	var terms []string
	if seconds := w.end - w.last; seconds > 0 {
		terms = append(windowTerms(spec, seconds), resetTerm(termReset, spec, seconds+boundaryReach, 0))
	}
	if spec.Source == Direct {
		terms = append(terms, term(termLoss, directLossTime))
	}
	if beside != "" {
		terms = append(terms, term(termBeside, beside))
	}
	if len(terms) == 0 {
		return nil, nil
	}
	return r.at(ctx, anyOf(terms), w.end)
}

// The terms Health multiplies over a window, each read over one piece of it. A
// piece's query returns them in one vector, told apart by termLabel.
const (
	termLabel = "term"
	// termUp and termHealth are the samples each target gave: up, and the
	// source's health gauge.
	termUp     = "up"
	termHealth = "health"
	// termLow is present for each instance whose up or health gauge read below
	// 1.
	termLow = "low"
	// termHolder marks the meters that hold the app's direct counter.
	termHolder = "holder"
	// termStart is the latest process start time.
	termStart = "start"
	// termReset is present when a counter reset inside the piece, or across its
	// boundary with the whole hour next to it; termBoundaryReset when one reset
	// across a whole hour's start.
	termReset         = "reset"
	termBoundaryReset = "boundary_reset"
	// termLoss is each direct meter's last counter loss, read at the window's
	// end.
	termLoss = "loss"
	// termBeside is no term of the health: the query read beside it.
	termBeside = "beside"
	// termPiece is the health of one piece of a window of a source judged one
	// target at a time (judgeByTarget).
	termPiece = "piece"
)

func term(name, expr string) string {
	return fmt.Sprintf(`label_replace(%s, %q, %q, "", "")`, expr, termLabel, name)
}

func anyOf(terms []string) string { return strings.Join(terms, " or ") }

// hourHealth is the query a Reader keeps each whole hour's health of: the
// terms of a source judged from its pieces' terms, and targetHealth over the
// hour for one judged one target at a time.
func hourHealth(spec Spec) string {
	if spec.DrainedMetric != "" {
		return term(termPiece, Health(spec, hourSeconds))
	}
	return wholeHourTerms(spec)
}

// wholeHourTerms are the terms of the whole hour ending where they are
// evaluated.
func wholeHourTerms(spec Spec) string {
	return anyOf(append(windowTerms(spec, hourSeconds),
		resetTerm(termReset, spec, hourSeconds, 0),
		resetTerm(termBoundaryReset, spec, 2*boundaryReach, hourSeconds-boundaryReach)))
}

// windowTerms are the terms of the `seconds` ending where they are evaluated,
// without its resets.
func windowTerms(spec Spec, seconds int64) []string {
	over := func(fn, series string) string { return fmt.Sprintf(`%s(%s[%ds])`, fn, series, seconds) }
	gauge := func(samples, series string) []string {
		return []string{
			term(termLow, fmt.Sprintf(`min by (instance) (%s) < 1`, over("min_over_time", series))),
			term(samples, over("count_over_time", series)),
		}
	}
	if spec.Source == Direct {
		return append(gauge(termHealth, spec.HealthMetric),
			term(termHolder, fmt.Sprintf(`group by (instance) (%s)`, over("count_over_time", spec.series()))))
	}
	terms := gauge(termUp, fmt.Sprintf(`up{job=%q}`, spec.Job))
	if spec.HealthMetric != "" {
		terms = append(terms, gauge(termHealth, spec.HealthMetric)...)
	}
	if spec.ProcessMetric != "" {
		terms = append(terms, term(termStart, fmt.Sprintf(`max(%s)`, over("max_over_time", spec.ProcessMetric))))
	}
	return terms
}

// resetTerm is present when the counter reset in the `seconds` that end
// `offset` seconds before the instant it is evaluated at.
func resetTerm(name string, spec Spec, seconds, offset int64) string {
	return term(name, fmt.Sprintf(`sum(resets(%s[%ds] offset %ds)) > 0`, spec.series(), seconds, offset))
}

// termSample is one series' value of one term.
type termSample struct {
	series *termSeries
	value  float64
}

// termSeries is what tells a term's series apart, shared by its samples.
type termSeries struct {
	term, instance string
	labels         string // a digest of every label, so one target's series in two hours are one
}

func newTermSeries(metric map[string]string) *termSeries {
	if len(metric) == 0 {
		return &termSeries{}
	}
	labels := sha256.Sum256(fmt.Appendf(nil, "%q", metric))
	return &termSeries{term: metric[termLabel], instance: metric["instance"], labels: base64.RawStdEncoding.EncodeToString(labels[:12])}
}

// healthyPieces combines the terms of w's pieces, in order, into the verdict
// Health(spec, w.end-w.start) gives at w.end. It differs in one case (ADR023 §
// Observability reads vs billing reads): a counter that reset across an hour
// boundary is seen only when it was scraped within boundaryReach on both sides
// of it.
func healthyPieces(spec Spec, w hourWindow, before []termSample, hours [][]termSample, after []termSample) bool {
	type target struct {
		instance string
		value    float64 // termUp and termHealth: samples in the window; termLoss: when
	}
	targets := map[string]map[string]*target{termUp: {}, termHealth: {}, termLoss: {}} // by term, then labels
	low, holders := map[string]bool{}, map[string]bool{}
	started := false
	for i, piece := range slices.Concat([][]termSample{before}, hours, [][]termSample{after}) {
		for _, sample := range piece {
			series := sample.series
			switch series.term {
			case termUp, termHealth, termLoss:
				t := targets[series.term][series.labels]
				if t == nil {
					t = &target{instance: series.instance}
					targets[series.term][series.labels] = t
				}
				t.value += sample.value
			case termLow:
				low[series.instance] = true
			case termHolder:
				holders[series.instance] = true
			case termStart:
				started = true
				if sample.value >= float64(w.start) {
					return false
				}
			case termReset:
				return false
			case termBoundaryReset:
				// The first whole hour starts at the window's start, or where
				// the part before it already looked for a reset.
				if i > 1 {
					return false
				}
			}
		}
	}
	if spec.ProcessMetric != "" && !started {
		return false
	}
	if spec.Source != Direct && len(targets[termUp]) == 0 || spec.HealthMetric != "" && len(targets[termHealth]) == 0 {
		return false
	}
	expected := float64(expectedSamples(w.end - w.start))
	for name, answered := range targets {
		// The direct source is judged on the meters that hold the app's
		// counter, or on the whole fleet when none of them answered
		// (directHealth). No other source has holders.
		scoped := false
		for _, t := range answered {
			scoped = scoped || holders[t.instance]
		}
		for _, t := range answered {
			switch {
			case scoped && !holders[t.instance]:
			case name == termLoss && t.value >= float64(w.start):
				return false
			case name != termLoss && (t.value < expected || low[t.instance]):
				return false
			}
		}
	}
	return true
}
