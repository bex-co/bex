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
	"context"
	"fmt"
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

// requestlog_recorded.go reads a request or latency chart's whole step buckets
// from the series RequestLogRecorder writes, wherever they cover the bucket,
// and from Loki for the rest (w22/m1206). A bucket is covered when every one
// of its minutes was recorded, which the minute marker says. The edge buckets
// keep their per-line clip in Loki (w4/m175, w22/m1176): a recorded minute
// cannot be split.

// recordedQualifies reports whether a request read can read recorded series:
// no host or path filter and no host breakdown (those fields are only in the
// lines), a step of whole minutes, and a grouping the series keep. A status
// filter qualifies; latency keeps status but not method.
func recordedQualifies(req RequestMetricsRequest) bool {
	if len(req.Hosts) > 0 || len(req.Paths) > 0 {
		return false
	}
	if step := stepSeconds(req.Resolution); step < 60 || step%60 != 0 {
		return false
	}
	switch g := lokiGroupLabel(req.GroupBy); req.Metric {
	case MetricHTTPRequests:
		return g == "" || g == "status" || g == "method"
	case MetricHTTPLatency:
		return g == "" || g == "status"
	default:
		return false
	}
}

// maxUncoveredRuns bounds the Loki calls a recorded read makes for its
// uncovered buckets: past it, the closest runs are read as one, covered
// buckets between them included (their Loki values are then dropped).
const maxUncoveredRuns = 4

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
// read's status filter.
func (r recordedReader) selector(name string, req RequestMetricsRequest) string {
	sel := fmt.Sprintf("%s{namespace=%q, app=%q", name, req.Namespace, req.App)
	if c := codesMatcher(req.StatusCodes); c != "" {
		sel += fmt.Sprintf(", status=~%q", c)
	}
	return sel + r.scope + "}"
}

// coverageQuery is, at each point, how many of its bucket's minutes were
// recorded: the bucket is covered when that is step/60.
func (r recordedReader) coverageQuery(step int64) string {
	return fmt.Sprintf("max(sum_over_time(%s{%s}[%ds]))", recordedMinuteSeries, strings.TrimPrefix(r.scope, ", "), step)
}

// countQuery is a request read's counts from recorded minutes. Like Loki's
// count_over_time over (t-step, t], Prometheus 3's range selector at t takes
// the samples stamped in (t-step, t], each a minute ending in it.
func (r recordedReader) countQuery(req RequestMetricsRequest) string {
	inner := fmt.Sprintf("sum_over_time(%s[%ds])", r.selector(recordedLinesSeries, req), stepSeconds(req.Resolution))
	if g := lokiGroupLabel(req.GroupBy); g != "" {
		return fmt.Sprintf("sum by (%s) (%s)", g, inner)
	}
	return fmt.Sprintf("sum(%s)", inner)
}

// bucketQuery is a latency read's lines per latency bucket (and per status
// for a status breakdown), from which recordedQuantile computes the
// percentile.
func (r recordedReader) bucketQuery(req RequestMetricsRequest) string {
	by := recordedBucketLabel
	if lokiGroupLabel(req.GroupBy) == "status" {
		by += ", status"
	}
	return fmt.Sprintf("sum by (%s) (sum_over_time(%s[%ds]))", by, r.selector(recordedLatencySeries, req), stepSeconds(req.Resolution))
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

// read answers a request read planned as reads (lokiRequestReads: the first
// edge, the whole buckets, then the last edge when there is one) with the
// whole buckets the recorded series cover read from Prometheus, and
// everything else from Loki, as lokiReadAll would have read it.
func (r recordedReader) read(ctx context.Context, req RequestMetricsRequest, reads []lokiRead) ([]MetricSeries, error) {
	step := stepSeconds(req.Resolution)
	stepNs := step * int64(time.Second)
	whole := reads[1]
	coverage, err := r.promRange(ctx, r.coverageQuery(step), whole.from, whole.to, step)
	if err != nil {
		return nil, fmt.Errorf("coverage: %w", err)
	}
	minutes := float64(step / 60)
	marked := map[string]bool{}
	for _, s := range coverage {
		for _, p := range s.Points {
			if p.Value == minutes {
				marked[p.Timestamp] = true
			}
		}
	}
	var covered, uncovered []int64
	for t := whole.from; t <= whole.to; t += stepNs {
		if marked[pointKey(t)] {
			covered = append(covered, t)
		} else {
			uncovered = append(uncovered, t)
		}
	}
	if len(covered) == 0 {
		return lokiReadAll(ctx, r.hc, r.loki, reads, step)
	}

	edges := []lokiRead{reads[0]}
	if len(reads) > 2 {
		edges = append(edges, reads[2])
	}
	var recorded []MetricSeries
	var overflow []int64
	var fromLoki []MetricSeries
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		recorded, overflow, err = r.readSeries(gctx, req, covered[0], covered[len(covered)-1], step)
		return err
	})
	g.Go(func() (err error) {
		fromLoki, err = lokiReadAll(gctx, r.hc, r.loki, append(edges, uncoveredReads(whole.query, uncovered, stepNs)...), step)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	keep := map[string]bool{}
	for _, t := range covered {
		keep[pointKey(t)] = true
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
