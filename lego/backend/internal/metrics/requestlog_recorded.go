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

package metrics

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
)

// requestlog_recorded.go reads a request or latency chart from the series
// RequestLogRecorder writes wherever they hold its lines, and from Loki for
// the rest (w22/m1206). A recorded minute m holds the lines in (m-60s, m],
// and the minute marker says which minutes were recorded. A whole step bucket
// all of whose minutes were recorded is read from the recorded series, one
// with none from Loki. The two edge buckets, which the window clips, and a
// whole bucket only some of whose minutes were recorded are read in parts
// (w22/150): their minutes inside the window from the recorded series, and
// from Loki only the minutes not recorded and the minute a window bound
// cuts, which keeps its per-line clip (w4/m175). An edge at a day's step then
// costs Loki a minute of lines instead of up to a day.

// recordedQualifies reports whether a request read can read recorded series:
// no host or path filter, a step of whole minutes, and a grouping the series
// keep. A status filter qualifies; latency keeps status but not method. A
// breakdown by host reads the series recorded by host (recordedFor).
func recordedQualifies(req RequestMetricsRequest) bool {
	if len(req.Hosts) > 0 || len(req.Paths) > 0 {
		return false
	}
	if step := stepSeconds(req.Resolution); step < 60 || step%60 != 0 {
		return false
	}
	switch req.Metric {
	case MetricHTTPRequests:
		return true
	case MetricHTTPLatency:
		return lokiGroupLabel(req.GroupBy) != "method"
	default:
		return false
	}
}

// recordedFor names the recorded lines and latency series that answer req.
func recordedFor(req RequestMetricsRequest) (lines, latency string) {
	if groupsByHost(req.GroupBy) {
		return recordedHostLinesSeries, recordedHostLatencySeries
	}
	return recordedLinesSeries, recordedLatencySeries
}

// errTooManyHostLines refuses a read by host that would have Loki scan more
// than its HostLines.
var errTooManyHostLines = errors.New("too many request lines to read their hosts")

// withinHostLines refuses req (errTooManyHostLines) when the spans of its
// window that Loki would scan for it, as (from, to] in nanoseconds, hold more
// lines than its HostLines.
func (r recordedReader) withinHostLines(ctx context.Context, req RequestMetricsRequest, spans ...[2]int64) error {
	if req.HostLines == 0 {
		return nil
	}
	counts := make([]float64, len(spans))
	g, gctx := errgroup.WithContext(ctx)
	for i, span := range spans {
		g.Go(func() (err error) {
			counts[i], err = r.estimateLines(gctx, req, span[0], span[1])
			return err
		})
	}
	if err := g.Wait(); err != nil {
		// With no recorded series to read, no breakdown spares Loki the scan.
		log.Printf("metrics: request-log lines of %s/%s not counted: %v", req.Namespace, req.App, err)
		return nil
	}
	lines := 0.0
	for _, n := range counts {
		lines += n
	}
	if lines > float64(req.HostLines) {
		return errTooManyHostLines
	}
	return nil
}

// estimateLines is about how many of req's lines lie in (from, to], up to
// now: those of its recorded minutes, scaled up to all of them. With none
// recorded it is 0.
func (r recordedReader) estimateLines(ctx context.Context, req RequestMetricsRequest, from, to int64) (float64, error) {
	to = min(to, time.Now().UnixNano())
	span := (to - from) / int64(time.Second)
	if span < 60 {
		return 0, nil
	}
	query := fmt.Sprintf("sum(sum_over_time(%s[%ds])) * %d / scalar(max(count_over_time(%s{%s}[%ds])))",
		r.selector(recordedLinesSeries, req), span, span/60, recordedMinuteSeries, strings.TrimPrefix(r.scope, ", "), span)
	series, err := r.promRange(ctx, query, to, to, 60)
	if err != nil || len(series) == 0 || len(series[0].Points) == 0 {
		return 0, err
	}
	return series[0].Points[0].Value, nil
}

// maxUncoveredRuns bounds the Loki calls a recorded read makes for its
// uncovered buckets: past it, the closest runs are read as one, covered
// buckets between them included (their Loki values are then dropped).
const maxUncoveredRuns = 4

// maxSplitBuckets bounds the whole buckets a recorded read splits into its
// recorded minutes and Loki's gaps: past it, the oldest are read from Loki
// whole. The recorder's delay leaves at most one such bucket at the end of a
// window; skipped minutes leave one more.
const maxSplitBuckets = 2

// maxSplitGaps bounds the Loki calls of a split point: a whole bucket with
// more gaps is read from Loki whole, and an edge from Loki alone.
const maxSplitGaps = 3

// minuteNs is a recorded minute in nanoseconds, as lokiRead bounds are.
const minuteNs = int64(time.Minute)

// recordedReader reads the series RequestLogRecorder writes, from
// Prometheus at prom, and from Loki at loki what they do not cover.
type recordedReader struct {
	hc         *http.Client
	loki, prom string
	// scope is matchers added to every recorded selector: the labels a test
	// recorder's scope writes. Production's is empty.
	scope string
}

func newRecordedReader(hc *http.Client, loki, prom string, scope map[string]string) recordedReader {
	r := recordedReader{hc: hc, loki: loki, prom: prom}
	for _, k := range slices.Sorted(maps.Keys(scope)) {
		r.scope += fmt.Sprintf(", %s=%q", k, scope[k])
	}
	return r
}

// selector is the recorded series name of one service, narrowed by the
// read's status filter and lines.
func (r recordedReader) selector(name string, req RequestMetricsRequest) string {
	labels := append([]string{fmt.Sprintf("namespace=%q", req.Namespace), fmt.Sprintf("app=%q", req.App)}, req.labelMatchers()...)
	return name + "{" + strings.Join(labels, ", ") + r.scope + "}"
}

// unrecordedQuery, evaluated at the end of a span of whole minutes, is 1 at
// each minute of the span that was not recorded: a subquery on the minute
// grid, which Prometheus 3 evaluates at the minutes in (end-span, end]. It
// names the minutes the marker misses, usually the last 15 of a window
// ending now, so its answer stays small however long the window. A minute that
// skipped the service counts as not recorded. A read by host asks the marker
// of the minutes recorded by host, and the ones it skipped too.
func (r recordedReader) unrecordedQuery(req RequestMetricsRequest, span int64) string {
	marker := func(name string) string {
		return fmt.Sprintf("absent_over_time(%s{%s}[60s])", name, strings.TrimPrefix(r.scope, ", "))
	}
	skipped := func(name string) string {
		return fmt.Sprintf("count_over_time(%s[60s])", r.selector(name, RequestMetricsRequest{Namespace: req.Namespace, App: req.App}))
	}
	missing := marker(recordedMinuteSeries) + " or " + skipped(recordedSkippedSeries)
	if groupsByHost(req.GroupBy) {
		missing = marker(recordedHostMinuteSeries) + " or " + skipped(recordedHostSkippedSeries) + " or " + skipped(recordedSkippedSeries)
	}
	return fmt.Sprintf("(%s)[%ds:60s]", missing, span/int64(time.Second))
}

// unrecordedMinutes reads which minutes ending in (from, to] were not
// recorded, by their ends (nanoseconds on the minute grid).
func (r recordedReader) unrecordedMinutes(ctx context.Context, req RequestMetricsRequest, from, to int64) (map[int64]bool, error) {
	u := fmt.Sprintf("%s/api/v1/query?%s", strings.TrimRight(r.prom, "/"), url.Values{
		"query": {r.unrecordedQuery(req, to-from)},
		"time":  {strconv.FormatInt(to/int64(time.Second), 10)},
	}.Encode())
	series, err := queryRangeMatrix(ctx, r.hc, u, "prometheus")
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for _, s := range series {
		for _, p := range s.Points {
			at, err := time.Parse(time.RFC3339, p.Timestamp)
			if err != nil {
				return nil, err
			}
			out[at.UnixNano()] = true
		}
	}
	return out, nil
}

// countQuery is a request read's counts from recorded minutes. Like Loki's
// count_over_time over (t-step, t], Prometheus 3's range selector at t takes
// the samples stamped in (t-step, t], each a minute ending in it.
func (r recordedReader) countQuery(req RequestMetricsRequest) string {
	lines, _ := recordedFor(req)
	inner := fmt.Sprintf("sum_over_time(%s[%ds])", r.selector(lines, req), stepSeconds(req.Resolution))
	if g := lokiGroupLabel(req.GroupBy); g != "" {
		return fmt.Sprintf("sum by (%s) (%s)", g, inner)
	}
	return fmt.Sprintf("sum(%s)", inner)
}

// bucketQuery is a latency read's lines per latency bucket (and per value of
// its breakdown), from which recordedQuantile computes the percentile.
func (r recordedReader) bucketQuery(req RequestMetricsRequest) string {
	by := recordedBucketLabel
	if g := lokiGroupLabel(req.GroupBy); g != "" {
		by += ", " + g
	}
	_, latency := recordedFor(req)
	return fmt.Sprintf("sum by (%s) (sum_over_time(%s[%ds]))", by, r.selector(latency, req), stepSeconds(req.Resolution))
}

// promRange runs one PromQL query_range on the step grid (bounds in
// nanoseconds, as lokiRead carries them).
func (r recordedReader) promRange(ctx context.Context, query string, from, to, step int64) ([]MetricSeries, error) {
	u := fmt.Sprintf("%s/api/v1/query_range?%s", strings.TrimRight(r.prom, "/"), url.Values{
		"query": {query},
		"start": {strconv.FormatInt(from/int64(time.Second), 10)},
		"end":   {strconv.FormatInt(to/int64(time.Second), 10)},
		"step":  {strconv.FormatInt(step, 10)},
	}.Encode())
	return queryRangeMatrix(ctx, r.hc, u, "prometheus")
}

// pointKey is a point's timestamp as MetricPoint carries it.
func pointKey(ns int64) string {
	return time.Unix(0, ns).UTC().Format(time.RFC3339)
}

// recordedPlan is how a recorded read reads each of its points.
type recordedPlan struct {
	// covered are the whole buckets all of whose minutes were recorded, read
	// from the recorded series; uncovered those none of whose were, read
	// from Loki whole (uncoveredReads).
	covered, uncovered []int64
	// split are the points read in parts: the edges, and the whole buckets
	// only some of whose minutes were recorded.
	split []splitPoint
}

// splitPoint is a point whose lines lie in the minutes (from, to]. Each run of
// its recorded minutes is read from the recorded series, and each of its gaps
// from Loki: a run of minutes not recorded or reaching past the window, where
// the window clips its lines. A minute one replica skipped may hold another's
// samples, so no call to the recorded series spans a gap.
type splitPoint struct {
	at, from, to   int64
	recorded, gaps [][2]int64
}

// windowMinutes are the whole minutes of a window, as (a, b]: the minutes
// ending after a and at or before b hold only lines inside it.
func windowMinutes(start, end time.Time) (a, b int64) {
	b = end.UnixNano()
	return ceilMinute(start.UnixNano()), b - b%minuteNs
}

// ceilMinute rounds ns up to the minute.
func ceilMinute(ns int64) int64 {
	if r := ns % minuteNs; r != 0 {
		ns += minuteNs - r
	}
	return ns
}

// planRecorded plans a read planned as reads (lokiRequestReads: the first
// edge, the whole buckets, then the last edge when there is one) given the
// minutes not recorded. The first edge's lines lie in the minutes (a-60s,
// first], the first of which reaches back before the window, and the last
// edge's in (last-step, end rounded up to the minute].
func planRecorded(req RequestMetricsRequest, reads []lokiRead, unrecorded map[int64]bool) recordedPlan {
	stepNs := stepSeconds(req.Resolution) * int64(time.Second)
	a, b := windowMinutes(req.Start, req.End)
	// split is the point at whose lines lie in (from, to]; ok when some of
	// those minutes were recorded and Loki reads at most maxSplitGaps runs.
	split := func(at, from, to int64) (sp splitPoint, ok bool) {
		sp = splitPoint{at: at, from: from, to: to}
		gap := int64(-1)
		for m := from + minuteNs; m <= to; m += minuteNs {
			if m > a && m <= b && !unrecorded[m] {
				if n := len(sp.recorded); n > 0 && gap < 0 {
					sp.recorded[n-1][1] = m
				} else {
					sp.recorded = append(sp.recorded, [2]int64{m - minuteNs, m})
				}
				if gap >= 0 {
					sp.gaps = append(sp.gaps, [2]int64{gap, m - minuteNs})
					gap = -1
				}
				continue
			}
			if gap < 0 {
				gap = m - minuteNs
			}
		}
		if gap >= 0 {
			sp.gaps = append(sp.gaps, [2]int64{gap, to})
		}
		return sp, len(sp.recorded) > 0 && len(sp.gaps) <= maxSplitGaps
	}
	// edge is an edge split, or read from Loki alone.
	edge := func(at, from, to int64) splitPoint {
		if sp, ok := split(at, from, to); ok {
			return sp
		}
		return splitPoint{at: at, from: from, to: to, gaps: [][2]int64{{from, to}}}
	}
	var p recordedPlan
	first := reads[0].from
	p.split = append(p.split, edge(first, a-minuteNs, first))
	var partial []splitPoint
	for t := reads[1].from; t <= reads[1].to; t += stepNs {
		switch sp, ok := split(t, t-stepNs, t); {
		case ok && len(sp.gaps) == 0:
			p.covered = append(p.covered, t)
		case ok:
			partial = append(partial, sp)
		default:
			p.uncovered = append(p.uncovered, t)
		}
	}
	if n := len(partial) - maxSplitBuckets; n > 0 {
		for _, sp := range partial[:n] {
			p.uncovered = append(p.uncovered, sp.at)
		}
		slices.Sort(p.uncovered)
		partial = partial[n:]
	}
	p.split = append(p.split, partial...)
	if len(reads) > 2 {
		last := reads[2].to
		p.split = append(p.split, edge(last, last-stepNs, ceilMinute(req.End.UnixNano())))
	}
	return p
}

// recordsNothing reports whether the plan reads no recorded minute.
func (p recordedPlan) recordsNothing() bool {
	if len(p.covered) > 0 {
		return false
	}
	for _, sp := range p.split {
		if len(sp.recorded) > 0 {
			return false
		}
	}
	return true
}

// lokiSpans are the spans of minutes, as (from, to], whose lines the plan has
// Loki scan, in time order, those that touch joined.
func (p recordedPlan) lokiSpans(stepNs int64) [][2]int64 {
	var spans [][2]int64
	for _, run := range uncoveredReads("", p.uncovered, stepNs) {
		spans = append(spans, [2]int64{run.from - stepNs, run.to})
	}
	for _, sp := range p.split {
		spans = append(spans, sp.gaps...)
	}
	slices.SortFunc(spans, func(a, b [2]int64) int { return cmp.Compare(a[0], b[0]) })
	joined := spans[:0]
	for _, s := range spans {
		if n := len(joined); n > 0 && s[0] <= joined[n-1][1] {
			joined[n-1][1] = max(joined[n-1][1], s[1])
			continue
		}
		joined = append(joined, s)
	}
	return joined
}

// read answers a request read planned as reads (lokiRequestReads) from the
// recorded series wherever they hold its lines and from Loki for the rest
// (planRecorded). With no recorded minute in its window it is read from
// Loki as lokiReadAll reads it. It refuses to have Loki scan more lines for
// their hosts than the read allows (withinHostLines).
func (r recordedReader) read(ctx context.Context, req RequestMetricsRequest, reads []lokiRead) ([]MetricSeries, error) {
	step := stepSeconds(req.Resolution)
	stepNs := step * int64(time.Second)
	whole := reads[1]
	a, b := windowMinutes(req.Start, req.End)
	unrecorded, err := r.unrecordedMinutes(ctx, req, a, b)
	if err != nil {
		return nil, fmt.Errorf("coverage: %w", err)
	}
	plan := planRecorded(req, reads, unrecorded)
	if err := r.withinHostLines(ctx, req, plan.lokiSpans(stepNs)...); err != nil {
		return nil, err
	}
	if plan.recordsNothing() {
		return lokiReadAll(ctx, r.hc, r.loki, reads, step)
	}

	var recorded []MetricSeries
	var overflow []int64
	var uncovered []MetricSeries
	split := make([][]MetricSeries, len(plan.split))
	g, gctx := errgroup.WithContext(ctx)
	if c := plan.covered; len(c) > 0 {
		g.Go(func() (err error) {
			recorded, overflow, err = r.readSeries(gctx, req, c[0], c[len(c)-1], step)
			return err
		})
	}
	if len(plan.uncovered) > 0 {
		g.Go(func() (err error) {
			uncovered, err = lokiReadAll(gctx, r.hc, r.loki, uncoveredReads(whole.query, plan.uncovered, stepNs), step)
			return err
		})
	}
	for i, sp := range plan.split {
		g.Go(func() (err error) {
			split[i], err = r.readSplit(gctx, req, sp)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	keep := map[string]bool{}
	for _, t := range plan.covered {
		keep[pointKey(t)] = true
	}
	// The covered points' range also reads the points between them, whose
	// values are dropped: only a covered point's overflow counts.
	overflow = slices.DeleteFunc(overflow, func(t int64) bool { return !keep[pointKey(t)] })
	fromLoki := uncovered
	for _, s := range split {
		fromLoki = append(fromLoki, s...)
	}
	if len(overflow) > 0 {
		// A percentile that lies above the last latency bucket is not in the
		// recorded series: read those buckets' lines from Loki.
		more, err := lokiReadAll(ctx, r.hc, r.loki, uncoveredReads(whole.query, overflow, stepNs), step)
		if err != nil {
			return nil, err
		}
		for _, t := range overflow {
			delete(keep, pointKey(t))
		}
		fromLoki = append(fromLoki, more...)
	}
	return joinRecorded(fromLoki, recorded, keep), nil
}

// readSplit reads a split point: its recorded minutes from the recorded
// series and each of its gaps from Loki, added up at the point. A percentile
// is read from the lines per latency bucket of both, or, when it lies above
// the last bucket, from Loki's lines alone.
func (r recordedReader) readSplit(ctx context.Context, req RequestMetricsRequest, sp splitPoint) ([]MetricSeries, error) {
	percentile := req.Metric == MetricHTTPLatency && !req.LatencyBuckets
	lokiReq := req
	lokiReq.LatencyBuckets = req.LatencyBuckets || (percentile && len(sp.recorded) > 0)
	parts := make([][]MetricSeries, len(sp.gaps)+len(sp.recorded))
	g, gctx := errgroup.WithContext(ctx)
	for i, gap := range sp.gaps {
		g.Go(func() (err error) {
			parts[i], err = r.lokiSpan(gctx, lokiReq, gap[0], gap[1])
			return err
		})
	}
	for i, run := range sp.recorded {
		g.Go(func() (err error) {
			minutes := spanning(req, run[1]-run[0])
			query := r.countQuery(minutes)
			if req.Metric == MetricHTTPLatency {
				query = r.bucketQuery(minutes)
			}
			parts[len(sp.gaps)+i], err = r.promRange(gctx, query, run[1], run[1], 60)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	at := pointKey(sp.at)
	all := stampAt(slices.Concat(parts...), at)
	if !percentile || len(sp.recorded) == 0 {
		return addByLabels(all), nil
	}
	groups, err := latencyGroups(all)
	if err != nil {
		return nil, err
	}
	out := make([]MetricSeries, 0, len(groups))
	for _, group := range groups {
		v, ok := recordedQuantile(req.Quantile, group.counts[0])
		if !ok {
			exact, err := r.lokiSpan(ctx, req, sp.from, sp.to)
			return stampAt(exact, at), err
		}
		out = append(out, MetricSeries{Labels: group.labels, Points: []MetricPoint{{Timestamp: at, Value: v}}})
	}
	return out, nil
}

// lokiSpan reads the lines in the minutes (from, to] from Loki, at to,
// clipped to the window where those minutes reach past it.
func (r recordedReader) lokiSpan(ctx context.Context, req RequestMetricsRequest, from, to int64) ([]MetricSeries, error) {
	a, b := windowMinutes(req.Start, req.End)
	var clip string
	if from < a || to > b {
		clip = lokiEntryWindow(req.Start, req.End)
	}
	return lokiQueryRange(ctx, r.hc, r.loki, lokiRead{lokiRequestQueryFor(spanning(req, to-from), clip), to, to}, 60)
}

// stampAt moves every point of series, each read at the end of a split
// point's minutes, to the point at.
func stampAt(series []MetricSeries, at string) []MetricSeries {
	for _, s := range series {
		for i := range s.Points {
			s.Points[i].Timestamp = at
		}
	}
	return series
}

// spanning is req with its queries' range span nanoseconds instead of its
// step: the lines in the span that ends at the point a query is read at.
func spanning(req RequestMetricsRequest, span int64) RequestMetricsRequest {
	req.Resolution = time.Duration(span)
	return req
}

// addByLabels adds up the series of each label set point by point
// (sumSeries), in label order.
func addByLabels(series []MetricSeries) []MetricSeries {
	groups := map[string][]MetricSeries{}
	for _, s := range series {
		key := labelSetKey(s.Labels)
		groups[key] = append(groups[key], s)
	}
	out := make([]MetricSeries, 0, len(groups))
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		if sum, ok := sumSeries(groups[key][0].Labels, groups[key]); ok {
			out = append(out, sum)
		}
	}
	return out
}

// uncoveredReads reads the points from Loki with the whole-bucket query, a
// call per run of consecutive points, at most maxUncoveredRuns calls.
func uncoveredReads(query string, points []int64, stepNs int64) []lokiRead {
	var runs []lokiRead
	for _, t := range points {
		if n := len(runs); n > 0 && runs[n-1].to+stepNs == t {
			runs[n-1].to = t
			continue
		}
		runs = append(runs, lokiRead{query, t, t})
	}
	for len(runs) > maxUncoveredRuns {
		// Join the two runs with the fewest covered points between them.
		best := 0
		for i := 1; i < len(runs)-1; i++ {
			if runs[i+1].from-runs[i].to < runs[best+1].from-runs[best].to {
				best = i
			}
		}
		runs[best].to = runs[best+1].to
		runs = slices.Delete(runs, best+1, best+2)
	}
	return runs
}

// readSeries reads the recorded series over [from, to]: counts, and a latency
// read's lines per bucket (LatencyBuckets), as they are, and latency as the
// percentile of each point's buckets. It also returns the points whose
// percentile lies past the last bucket.
func (r recordedReader) readSeries(ctx context.Context, req RequestMetricsRequest, from, to, step int64) ([]MetricSeries, []int64, error) {
	if req.Metric == MetricHTTPRequests {
		series, err := r.promRange(ctx, r.countQuery(req), from, to, step)
		return series, nil, err
	}
	buckets, err := r.promRange(ctx, r.bucketQuery(req), from, to, step)
	if err != nil || req.LatencyBuckets {
		return buckets, nil, err
	}
	groups, err := latencyGroups(buckets)
	if err != nil {
		return nil, nil, err
	}
	var out []MetricSeries
	over := map[string]bool{}
	for _, group := range groups {
		var points []MetricPoint
		for i, ts := range group.times {
			v, ok := recordedQuantile(req.Quantile, group.counts[i])
			if !ok {
				over[ts] = true
				continue
			}
			points = append(points, MetricPoint{Timestamp: ts, Value: v})
		}
		out = append(out, MetricSeries{Labels: group.labels, Points: points})
	}
	var overflow []int64
	for ts := range over {
		at, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			return nil, nil, err
		}
		overflow = append(overflow, at.UnixNano())
	}
	slices.Sort(overflow)
	return out, overflow, nil
}

// latencyGroup is one series' lines per latency bucket: its labels but the
// bucket's, its points' timestamps in time order, and at each the lines per
// bucket index, the last index the +Inf bucket.
type latencyGroup struct {
	labels map[string]string
	unit   string
	times  []string
	counts [][]float64
}

// latencyGroups groups count series labelled with their latency bucket by
// their other labels, in label order. The lines with no Duration
// (recordedNoLatency) are in no bucket.
func latencyGroups(buckets []MetricSeries) ([]latencyGroup, error) {
	groups := map[string]*latencyGroup{}
	counts := map[string]map[string][]float64{}
	for _, s := range buckets {
		bucket := s.Labels[recordedBucketLabel]
		if bucket == recordedNoLatency {
			continue
		}
		i, ok := recordedBucketIndex[bucket]
		if !ok {
			return nil, fmt.Errorf("latency bucket %q is not one of the recorder's", bucket)
		}
		labels := map[string]string{}
		for k, v := range s.Labels {
			if k != recordedBucketLabel {
				labels[k] = v
			}
		}
		key := labelSetKey(labels)
		if groups[key] == nil {
			groups[key] = &latencyGroup{labels: labels, unit: s.Unit}
			counts[key] = map[string][]float64{}
		}
		for _, p := range s.Points {
			c := counts[key][p.Timestamp]
			if c == nil {
				c = make([]float64, len(recordedLatencyBounds)+1)
				counts[key][p.Timestamp] = c
			}
			c[i] += p.Value
		}
	}
	out := make([]latencyGroup, 0, len(groups))
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		g := groups[key]
		g.times = slices.Sorted(maps.Keys(counts[key]))
		for _, ts := range g.times {
			g.counts = append(g.counts, counts[key][ts])
		}
		out = append(out, *g)
	}
	return out, nil
}

// percentile is the phi-quantile of each of the group's points
// (recordedQuantile). One past the last bucket is that bucket's bound, as
// Prometheus's histogram_quantile answers one: reading its lines instead would
// cost a read for each percentile. Every percentile shares the group's labels.
func (g latencyGroup) percentile(phi float64) MetricSeries {
	points := make([]MetricPoint, 0, len(g.times))
	for i, ts := range g.times {
		v, ok := recordedQuantile(phi, g.counts[i])
		if !ok {
			v = float64(recordedLatencyBounds[len(recordedLatencyBounds)-1]) / 1e9
		}
		points = append(points, MetricPoint{Timestamp: ts, Value: v})
	}
	return MetricSeries{Labels: g.labels, Unit: g.unit, Points: points}
}

// recordedBucketIndex maps a bucket label to its index in a point's counts.
var recordedBucketIndex = func() map[string]int {
	out := map[string]int{recordedOverflowBucket: len(recordedLatencyBounds)}
	for i, ns := range recordedLatencyBounds {
		out[recordedBucketName(ns)] = i
	}
	return out
}()

// recordedQuantile is the phi-quantile of the latencies, in seconds, that
// counts (lines per bucket index) hold, computed as quantile_over_time
// computes it from the lines themselves: the value at rank phi*(n-1) of the n
// sorted latencies, interpolated linearly between the two nearest. Each
// latency it needs is estimated inside its bucket, the j-th of a bucket's c
// lines at the fraction (j+0.5)/c of the way from its lower bound to its
// upper one on a log scale (linearly in the first bucket, which starts at 0).
// An estimate and the latency it stands for share a bucket, so they differ by
// at most recordedBucketRatio-1 (19%) of the latency, or by the first
// bucket's 61 µs inside it; the percentile, interpolated between two such
// estimates, differs from the exact one by at most 19% of it plus 61 µs. It
// reports false when a latency it needs is in the +Inf bucket, or there are
// no lines.
func recordedQuantile(phi float64, counts []float64) (float64, bool) {
	var n float64
	for _, c := range counts {
		n += c
	}
	if n < 1 {
		return 0, false
	}
	rank := phi * (n - 1)
	lo := math.Floor(rank)
	v, ok := recordedOrderStatistic(counts, lo)
	if !ok {
		return 0, false
	}
	if w := rank - lo; w > 0 {
		next, ok := recordedOrderStatistic(counts, lo+1)
		if !ok {
			return 0, false
		}
		v = v*(1-w) + next*w
	}
	return v, true
}

// recordedOrderStatistic estimates the k-th smallest (from 0) latency counts
// hold, in seconds.
func recordedOrderStatistic(counts []float64, k float64) (float64, bool) {
	var below float64
	for i, c := range counts {
		if c <= 0 || k >= below+c {
			below += c
			continue
		}
		if i == len(recordedLatencyBounds) {
			return 0, false
		}
		f := (k - below + 0.5) / c
		hi := float64(recordedLatencyBounds[i]) / 1e9
		if i == 0 {
			return hi * f, true
		}
		lo := float64(recordedLatencyBounds[i-1]) / 1e9
		return lo * math.Pow(hi/lo, f), true
	}
	return 0, false
}

// joinRecorded joins Loki's series and the recorded ones by label set: the
// recorded points at the timestamps keep covers, Loki's at every other one.
// Each series' points are in time order, and the series in label order, as
// lokiReadAll returns them.
func joinRecorded(fromLoki, recorded []MetricSeries, keep map[string]bool) []MetricSeries {
	points := map[string]map[string]float64{}
	labels := map[string]map[string]string{}
	add := func(s MetricSeries, fromRecorded bool) {
		key := labelSetKey(s.Labels)
		for _, p := range s.Points {
			if keep[p.Timestamp] != fromRecorded {
				continue
			}
			if points[key] == nil {
				points[key] = map[string]float64{}
				labels[key] = s.Labels
				if labels[key] == nil {
					labels[key] = map[string]string{}
				}
			}
			points[key][p.Timestamp] = p.Value
		}
	}
	for _, s := range fromLoki {
		add(s, false)
	}
	for _, s := range recorded {
		add(s, true)
	}
	out := make([]MetricSeries, 0, len(points))
	for _, key := range slices.Sorted(maps.Keys(points)) {
		s := MetricSeries{Labels: labels[key]}
		for _, ts := range slices.Sorted(maps.Keys(points[key])) {
			s.Points = append(s.Points, MetricPoint{Timestamp: ts, Value: points[key][ts]})
		}
		out = append(out, s)
	}
	return out
}
