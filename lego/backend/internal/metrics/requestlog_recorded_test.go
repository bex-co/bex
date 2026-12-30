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
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// w22/m1206, w22/150: a request or latency read takes what the recorded
// minutes hold from Prometheus and everything else from Loki. The fakes
// below serve one world of request lines, so every read here is compared
// with the same read of Loki alone; the pinned stores do the same with real
// lines (requestlog_recorded_stores_test.go).

// lineOffsets are where the fakes' lines lie in every minute: one line each,
// lineLatency seconds long. A window that starts 30 s past a minute starts
// on a line.
var lineOffsets = []time.Duration{10 * time.Second, 30 * time.Second, 50 * time.Second}

const lineLatency = 0.2

// linesIn counts the fakes' lines in (from, to] that lie in [lo, hi], in
// nanoseconds.
func linesIn(from, to, lo, hi int64) float64 {
	n := 0.0
	for m := from - from%minuteNs; m <= to; m += minuteNs {
		for _, off := range lineOffsets {
			if l := m + int64(off); l > from && l <= to && l >= lo && l <= hi {
				n++
			}
		}
	}
	return n
}

// latencyBucket is the recorder's bucket of a latency in seconds.
func latencyBucket(seconds float64) string {
	i, _ := slices.BinarySearch(recordedLatencyBounds, int64(seconds*1e9))
	if i == len(recordedLatencyBounds) {
		return recordedOverflowBucket
	}
	return recordedBucketName(recordedLatencyBounds[i])
}

var (
	rangeRE    = regexp.MustCompile(`\[(\d+)s\]`)
	subqueryRE = regexp.MustCompile(`\[(\d+)s:60s\]`)
	clipFromRE = regexp.MustCompile(lokiTSSec + ` > (\d+) or \(` + lokiTSSec + ` == \d+ and ` + lokiTSNano + ` >= (\d+)\)`)
	clipToRE   = regexp.MustCompile(lokiTSSec + ` < (\d+) or \(` + lokiTSSec + ` == \d+ and ` + lokiTSNano + ` <= (\d+)\)`)
)

// rangeSeconds is the range a query counts lines in.
func rangeSeconds(query string) int64 {
	m := rangeRE.FindStringSubmatch(query)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	return n
}

// matrix is a query_range answer of one series per label set.
func matrix(series map[string][]string) string {
	var result []string
	for _, labels := range slices.Sorted(maps.Keys(series)) {
		result = append(result, fmt.Sprintf(`{"metric":{%s},"values":[%s]}`, labels, strings.Join(series[labels], ",")))
	}
	return fmt.Sprintf(`{"status":"success","data":{"resultType":"matrix","result":[%s]}}`, strings.Join(result, ","))
}

// fakeRecordedProm answers the recorded source's Prometheus calls over the
// fakes' lines: every minute was recorded but those unrecorded names (by
// their end, Unix seconds), each with its lines, or, given buckets, those
// lines per latency bucket. lines is how many it says each minute holds
// (estimateLines). fail makes every call a 500.
type fakeRecordedProm struct {
	unrecorded func(minute int64) bool
	buckets    map[string]float64
	lines      float64
	fail       bool

	mu      sync.Mutex
	queries []string
}

func (f *fakeRecordedProm) recorded(minute int64) bool {
	return f.unrecorded == nil || !f.unrecorded(minute)
}

func (f *fakeRecordedProm) start(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		query := q.Get("query")
		f.mu.Lock()
		f.queries = append(f.queries, query)
		f.mu.Unlock()
		if f.fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		series := map[string][]string{}
		if r.URL.Path == "/api/v1/query" {
			// The minutes the marker misses.
			at, _ := strconv.ParseInt(q.Get("time"), 10, 64)
			span, _ := strconv.ParseInt(subqueryRE.FindStringSubmatch(query)[1], 10, 64)
			for m := at - span + 60; m <= at; m += 60 {
				if !f.recorded(m) {
					series[""] = append(series[""], fmt.Sprintf(`[%d,"1"]`, m))
				}
			}
			_, _ = fmt.Fprint(w, matrix(series))
			return
		}
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		step, _ := strconv.ParseInt(q.Get("step"), 10, 64)
		if strings.Contains(query, "scalar(") {
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[[%d,"%g"]]}]}}`, end, f.lines*float64(rangeSeconds(query)/60))
			return
		}
		span := rangeSeconds(query)
		perMinute := map[string]float64{"": float64(len(lineOffsets))}
		if strings.Contains(query, recordedLatencySeries) || strings.Contains(query, recordedHostLatencySeries) {
			perMinute = f.buckets
			if perMinute == nil {
				perMinute = map[string]float64{latencyBucket(lineLatency): float64(len(lineOffsets))}
			}
		}
		for ts := start; ts <= end; ts += step {
			minutes := 0.0
			for m := ts - span + 60; m <= ts; m += 60 {
				if f.recorded(m) {
					minutes++
				}
			}
			if minutes == 0 {
				continue
			}
			for b, n := range perMinute {
				labels := ""
				if b != "" {
					labels = fmt.Sprintf(`"bucket":%q`, b)
				}
				series[labels] = append(series[labels], fmt.Sprintf(`[%d,"%g"]`, ts, minutes*n))
			}
		}
		_, _ = fmt.Fprint(w, matrix(series))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *fakeRecordedProm) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

// lineLoki is a fake Loki over the fakes' lines: a count query counts the
// lines its range and window clip hold at each point, a bucket query the
// same lines in the bucket of latency, and a percentile query answers
// latency wherever there is a line.
func lineLoki(t *testing.T, latency float64) (*httptest.Server, func() []lokiCall) {
	return recordingLoki(t, func(c lokiCall) string {
		step, _ := strconv.ParseInt(c.step, 10, 64)
		span := rangeSeconds(c.query) * int64(time.Second)
		lo, hi := int64(math.MinInt64), int64(math.MaxInt64)
		if m := clipFromRE.FindStringSubmatch(c.query); m != nil {
			s, _ := strconv.ParseInt(m[1], 10, 64)
			ns, _ := strconv.ParseInt(m[2], 10, 64)
			lo = s*int64(time.Second) + ns
		}
		if m := clipToRE.FindStringSubmatch(c.query); m != nil {
			s, _ := strconv.ParseInt(m[1], 10, 64)
			ns, _ := strconv.ParseInt(m[2], 10, 64)
			hi = s*int64(time.Second) + ns
		}
		series := map[string][]string{}
		for ts := c.start; ts <= c.end; ts += step * int64(time.Second) {
			n := linesIn(ts-span, ts, lo, hi)
			if n == 0 {
				continue
			}
			labels, value := "", n
			switch {
			case strings.Contains(c.query, "quantile_over_time"):
				value = latency
			case strings.Contains(c.query, recordedLatencyStage):
				labels = fmt.Sprintf(`"bucket":%q`, latencyBucket(latency))
			}
			series[labels] = append(series[labels], fmt.Sprintf(`[%d,"%g"]`, ts/int64(time.Second), value))
		}
		return matrix(series)
	})
}

// recordedWindow is a 2-hour read at a 5-minute step that starts and ends
// mid-bucket, on a line, so it has both edge reads.
func recordedWindow(metric string) RequestMetricsRequest {
	start := time.Unix(1797830400, 0).Add(90 * time.Second)
	return RequestMetricsRequest{Namespace: "tea-a", App: "web", Metric: metric, Quantile: 0.9,
		Start: start, End: start.Add(2 * time.Hour), Resolution: 5 * time.Minute}
}

// wholeLokiCalls are the calls that are not clipped to the window.
func wholeLokiCalls(calls []lokiCall) []lokiCall {
	var out []lokiCall
	for _, c := range calls {
		if !strings.Contains(c.query, lokiTSSec) {
			out = append(out, c)
		}
	}
	return out
}

// lokiSeconds is how many seconds of lines Loki was asked to read.
func lokiSeconds(calls []lokiCall) int64 {
	var n int64
	for _, c := range calls {
		step, _ := strconv.ParseInt(c.step, 10, 64)
		points := (c.end-c.start)/(step*int64(time.Second)) + 1
		n += points * rangeSeconds(c.query)
	}
	return n
}

// readBoth reads req from the recorded source and from Loki alone, over
// the same lines, and fails unless they agree: counts and lines per bucket
// equal, percentiles within recordedQuantile's bound. It returns the calls
// the recorded read sent Loki.
func readBoth(t *testing.T, prom *fakeRecordedProm, req RequestMetricsRequest) []lokiCall {
	t.Helper()
	loki, calls := lineLoki(t, lineLatency)
	want, err := NewRecordedRequestMetricsSource(loki.URL, "", nil)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	before := len(calls())
	got, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Fatal("Loki alone read nothing")
	}
	if len(got) != len(want) {
		t.Fatalf("%d series, Loki alone %d: %v, %v", len(got), len(want), got, want)
	}
	for i := range want {
		if labelSetKey(got[i].Labels) != labelSetKey(want[i].Labels) || len(got[i].Points) != len(want[i].Points) {
			t.Fatalf("series %d: %v, Loki alone %v", i, got[i], want[i])
		}
		for j, w := range want[i].Points {
			g := got[i].Points[j]
			percentile := req.Metric == MetricHTTPLatency && !req.LatencyBuckets
			if g.Timestamp != w.Timestamp || (!percentile && g.Value != w.Value) || (percentile && !withinRecordedBound(g.Value, w.Value)) {
				t.Errorf("series %v at %s: %g, Loki alone %g at %s", want[i].Labels, g.Timestamp, g.Value, w.Value, w.Timestamp)
			}
		}
	}
	return calls()[before:]
}

func TestRecordedReadTakesCoveredBucketsFromPrometheusAndTheRestFromLoki(t *testing.T) {
	req := recordedWindow(MetricHTTPRequests)
	whole := lokiRequestReads(req)[1]
	// The series begin 6 buckets into the whole ones.
	firstCovered := whole.from/int64(time.Second) + 6*300
	prom := &fakeRecordedProm{unrecorded: func(m int64) bool { return m <= firstCovered-300 }}
	calls := readBoth(t, prom, req)
	w := wholeLokiCalls(calls)
	if len(w) != 1 || w[0].start != whole.from || w[0].end != (firstCovered-300)*int64(time.Second) || rangeSeconds(w[0].query) != 300 {
		t.Errorf("Loki's whole-bucket reads %+v, want one over the uncovered points only", w)
	}
}

// w22/150: a read the recorded minutes cover sends Loki a minute of lines at
// each end of its window, the minute the bound cuts, clipped to the window,
// whatever its step: the dashboard's request steps (w22/108) and a 5,040 s
// one. Before, each edge read a whole step of lines: up to a day each at 7
// days.
func TestACoveredReadSendsLokiAMinuteAtEachEnd(t *testing.T) {
	for _, c := range []struct{ span, step time.Duration }{
		{2 * time.Hour, 5 * time.Minute},
		{12 * time.Hour, 4 * time.Minute},
		{48 * time.Hour, 30 * time.Minute},
		{7 * 24 * time.Hour, 5040 * time.Second},
		{7 * 24 * time.Hour, 24 * time.Hour},
		{30 * 24 * time.Hour, 24 * time.Hour},
	} {
		for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
			t.Run(fmt.Sprintf("%s/%s/%s", c.span, c.step, metric), func(t *testing.T) {
				req := recordedWindow(metric)
				req.End, req.Resolution = req.Start.Add(c.span), c.step
				prom := &fakeRecordedProm{}
				calls := readBoth(t, prom, req)
				if len(prom.calls()) == 0 {
					t.Error("Prometheus got no call, want the recorded series read")
				}
				first := req.Start.Truncate(time.Minute).Add(time.Minute).UnixNano()
				last := req.End.Truncate(time.Minute).Add(time.Minute).UnixNano()
				if len(calls) != 2 || len(wholeLokiCalls(calls)) != 0 || lokiSeconds(calls) != 120 {
					t.Fatalf("Loki got %+v, want a clipped minute at each end", calls)
				}
				for _, c := range calls {
					if c.start != c.end || (c.end != first && c.end != last) {
						t.Errorf("Loki read the minute ending %s, want the ones ending %s and %s",
							time.Unix(0, c.end).UTC(), time.Unix(0, first).UTC(), time.Unix(0, last).UTC())
					}
				}
			})
		}
	}
}

// w22/150: in the first minutes after midnight the recorder has not yet
// recorded the last 15 minutes of the day before, so a day-step read's last
// whole bucket is recorded only in part. Its recorded minutes come from
// Prometheus and the rest from Loki, never as zero and never by reading the
// whole day from Loki again; so does a bucket a skipped minute splits.
func TestAPartlyRecordedBucketReadsTheRestFromLoki(t *testing.T) {
	midnight := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
		t.Run(metric, func(t *testing.T) {
			now := midnight.Add(5*time.Minute + 30*time.Second)
			req := RequestMetricsRequest{Namespace: "tea-a", App: "web", Metric: metric, Quantile: 0.9,
				Start: now.Add(-7 * 24 * time.Hour), End: now, Resolution: 24 * time.Hour}
			delayed := now.Add(-20 * time.Minute).Truncate(time.Minute).Unix()
			skipped := midnight.Add(-3*24*time.Hour - 7*time.Hour).Unix()
			prom := &fakeRecordedProm{unrecorded: func(m int64) bool { return m > delayed || m == skipped }}
			calls := readBoth(t, prom, req)
			for _, c := range calls {
				if span := rangeSeconds(c.query); span > 16*60 {
					t.Errorf("Loki read %d s of lines ending %s, want at most the 16 minutes the recorder has not recorded", span, time.Unix(0, c.end).UTC())
				}
			}
			var spans []int64
			for _, c := range wholeLokiCalls(calls) {
				spans = append(spans, rangeSeconds(c.query))
			}
			slices.Sort(spans)
			// The skipped minute, and the day before midnight's last 15
			// minutes; the rest of both days is Prometheus's.
			if want := []int64{60, 15 * 60}; !slices.Equal(spans, want) {
				t.Errorf("Loki read whole minutes for %v s, want %v", spans, want)
			}
		})
	}
}

// w22/150: whatever its window, step and recorded minutes, a recorded read
// answers what Loki alone answers over the same lines: a window starting or
// ending on the step grid, on a minute or between lines, minutes not yet
// recorded at its end, before the series begin, or skipped here and there.
// A read every minute of which was recorded sends Loki at most a minute at
// each end.
func TestRecordedReadAnswersWhatLokiDoes(t *testing.T) {
	rng := rand.New(rand.NewPCG(150, 22))
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	steps := []int64{60, 120, 300, 900, 3600, 5040, 86400}
	// offset is somewhere in [0, step): on the grid, on a minute, on a line,
	// or anywhere to the nanosecond.
	offset := func(step int64) time.Duration {
		switch rng.IntN(4) {
		case 0:
			return 0
		case 1:
			return time.Duration(rng.Int64N(step/60)) * time.Minute
		case 2:
			return time.Duration(rng.Int64N(step/60))*time.Minute + lineOffsets[rng.IntN(len(lineOffsets))]
		default:
			return time.Duration(rng.Int64N(step * int64(time.Second)))
		}
	}
	for trial := range 300 {
		step := steps[rng.IntN(len(steps))]
		stepD := time.Duration(step) * time.Second
		start := base.Add(time.Duration(rng.IntN(3))*stepD + offset(step))
		end := start.Add(time.Duration(1+rng.IntN(12))*stepD + offset(step))
		req := RequestMetricsRequest{Namespace: "tea-a", App: "web", Quantile: []float64{0, 0.5, 0.9, 1}[rng.IntN(4)],
			Start: start, End: end, Resolution: stepD}
		switch rng.IntN(3) {
		case 0:
			req.Metric = MetricHTTPRequests
		case 1:
			req.Metric = MetricHTTPLatency
		default:
			req.Metric, req.LatencyBuckets = MetricHTTPLatency, true
		}
		req.GroupBy = []string{"", groupByStatus, groupByHost, groupByStatusHost}[rng.IntN(4)]
		var pattern string
		var unrecorded func(int64) bool
		span := end.Unix() - start.Unix()
		switch rng.IntN(5) {
		case 0:
			pattern = "every minute recorded"
		case 1:
			pattern = "the last minutes not yet recorded"
			after := end.Add(-time.Duration(rng.IntN(30)) * time.Minute).Unix()
			unrecorded = func(m int64) bool { return m > after }
		case 2:
			pattern = "the series begin inside the window"
			before := start.Unix() + rng.Int64N(span)
			unrecorded = func(m int64) bool { return m <= before }
		case 3:
			pattern = "minutes skipped here and there"
			skipped := map[int64]bool{}
			for range 1 + rng.IntN(6) {
				at := start.Truncate(time.Minute).Unix() + 60*rng.Int64N(span/60+2)
				for i := range 1 + rng.Int64N(20) {
					skipped[at+60*i] = true
				}
			}
			unrecorded = func(m int64) bool { return skipped[m] }
		default:
			pattern = "every other minute skipped"
			unrecorded = func(m int64) bool { return m/60%2 == 0 }
		}
		t.Run(fmt.Sprintf("%d/%s/%ds/%s", trial, req.Metric, step, pattern), func(t *testing.T) {
			t.Logf("window %s to %s, latency buckets %v, p%g", start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano), req.LatencyBuckets, req.Quantile*100)
			calls := readBoth(t, &fakeRecordedProm{unrecorded: unrecorded}, req)
			if unrecorded == nil && len(lokiRequestReads(req)) > 1 && lokiSeconds(calls) > 120 {
				t.Errorf("Loki read %d s of lines for a recorded window, want at most a minute at each end: %+v", lokiSeconds(calls), calls)
			}
		})
	}
}

func TestRecordedReadsThatStayOnLoki(t *testing.T) {
	cases := map[string]func(*RequestMetricsRequest){
		"host filter":       func(r *RequestMetricsRequest) { r.Hosts = []string{"web.example.com"} },
		"path filter":       func(r *RequestMetricsRequest) { r.Paths = []string{"/api/*"} },
		"a host's path":     func(r *RequestMetricsRequest) { r.GroupBy, r.Paths = groupByHost, []string{"/api/*"} },
		"latency by method": func(r *RequestMetricsRequest) { r.Metric, r.GroupBy = MetricHTTPLatency, "method" },
		"sub-minute step":   func(r *RequestMetricsRequest) { r.Resolution = 30 * time.Second },
		"off-minute step":   func(r *RequestMetricsRequest) { r.Resolution = 90 * time.Second },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			req := recordedWindow(MetricHTTPRequests)
			change(&req)
			prom := &fakeRecordedProm{}
			loki, calls := lineLoki(t, lineLatency)
			if _, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			if q := prom.calls(); len(q) != 0 {
				t.Errorf("Prometheus got %q, want no call", q)
			}
			if want := len(lokiRequestReads(req)); len(calls()) != want {
				t.Errorf("Loki got %d calls, want the %d of a Loki read", len(calls()), want)
			}
		})
	}
}

func TestRecordedReadFallsBackToLokiWhenPrometheusFails(t *testing.T) {
	req := recordedWindow(MetricHTTPRequests)
	prom := &fakeRecordedProm{fail: true}
	loki, calls := lineLoki(t, lineLatency)
	if _, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req); err != nil {
		t.Fatalf("a failed Prometheus read must fall back to Loki, got %v", err)
	}
	if len(prom.calls()) == 0 {
		t.Fatal("Prometheus got no call")
	}
	if !sameCalls(calls(), lokiCallsOf(lokiRequestReads(req), req)) {
		t.Errorf("Loki got %+v, want a read of Loki alone", calls())
	}
}

// lokiCallsOf are the calls reads make, as recordingLoki keeps them.
func lokiCallsOf(reads []lokiRead, req RequestMetricsRequest) []lokiCall {
	var out []lokiCall
	for _, r := range reads {
		out = append(out, lokiCall{query: r.query, start: r.from, end: r.to, step: strconv.FormatInt(stepSeconds(req.Resolution), 10)})
	}
	return out
}

// With no recorded minute in its window, as before the recorder's series
// begin, a read is Loki's alone.
func TestAReadWithNoRecordedMinuteIsLokis(t *testing.T) {
	req := recordedWindow(MetricHTTPLatency)
	prom := &fakeRecordedProm{unrecorded: func(int64) bool { return true }}
	loki, calls := lineLoki(t, lineLatency)
	if _, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if !sameCalls(calls(), lokiCallsOf(lokiRequestReads(req), req)) {
		t.Errorf("Loki got %+v, want a read of Loki alone", calls())
	}
}

// sameCalls reports whether two sets of calls are the same, in any order.
func sameCalls(a, b []lokiCall) bool {
	key := func(calls []lokiCall) []string {
		var out []string
		for _, c := range calls {
			out = append(out, fmt.Sprint(c))
		}
		return slices.Sorted(slices.Values(out))
	}
	return slices.Equal(key(a), key(b))
}

func TestRecordedLatencyPastTheLastBucketIsReadFromLoki(t *testing.T) {
	req := recordedWindow(MetricHTTPLatency)
	// 90% of the lines in the +Inf bucket: p90 is past the last bound.
	prom := &fakeRecordedProm{buckets: map[string]float64{"0.25": 1, recordedOverflowBucket: 9}}
	loki, calls := lineLoki(t, 1e6)
	series, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range series[0].Points {
		if p.Value != 1e6 {
			t.Errorf("point %v is not Loki's", p)
		}
	}
	if len(wholeLokiCalls(calls())) == 0 {
		t.Error("Loki got no whole-bucket read for the overflowing points")
	}
}

func TestUncoveredReadsJoinTheClosestRuns(t *testing.T) {
	const step = int64(time.Minute)
	at := func(i ...int64) []int64 {
		var out []int64
		for _, n := range i {
			out = append(out, n*step)
		}
		return out
	}
	got := uncoveredReads("q", at(0, 1, 4, 10, 11, 20, 22, 40), step)
	want := []lokiRead{{"q", 0, 4 * step}, {"q", 10 * step, 11 * step}, {"q", 20 * step, 22 * step}, {"q", 40 * step, 40 * step}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("runs %v, want %v", got, want)
	}
}

// exactQuantile is quantile_over_time's: the value at rank phi*(n-1) of the
// sorted values, interpolated between the two nearest.
func exactQuantile(phi float64, xs []float64) float64 {
	s := slices.Sorted(slices.Values(xs))
	rank := phi * float64(len(s)-1)
	lo := math.Floor(rank)
	hi := math.Min(lo+1, float64(len(s)-1))
	return s[int(lo)]*(1-(rank-lo)) + s[int(hi)]*(rank-lo)
}

func TestRecordedQuantileIsWithinTheBucketRatio(t *testing.T) {
	rng := rand.New(rand.NewPCG(1206, 2))
	draws := map[string]func() float64{
		"production-shaped": func() float64 {
			switch r := rng.Float64(); {
			case r < 0.85:
				return math.Exp(math.Log(0.02) + 0.6*rng.NormFloat64())
			case r < 0.98:
				return math.Exp(math.Log(0.4) + 0.5*rng.NormFloat64())
			default:
				return math.Exp(math.Log(3) + 0.8*rng.NormFloat64())
			}
		},
		"on the bounds":    func() float64 { return float64(recordedLatencyBounds[40+rng.IntN(30)]) / 1e9 },
		"first bucket":     func() float64 { return rng.Float64() * 0.00008 },
		"wide log-uniform": func() float64 { return math.Exp(rng.Float64()*20 - 10) },
	}
	for name, draw := range draws {
		t.Run(name, func(t *testing.T) {
			for trial := 0; trial < 300; trial++ {
				xs := make([]float64, 1+rng.IntN(400))
				counts := make([]float64, len(recordedLatencyBounds)+1)
				for i := range xs {
					xs[i] = draw()
					ns := int64(xs[i] * 1e9)
					b, _ := slices.BinarySearch(recordedLatencyBounds, ns)
					counts[b]++
					// The bucket holds the latency as the recorder counts it:
					// in whole nanoseconds.
					xs[i] = float64(ns) / 1e9
				}
				for _, phi := range []float64{0, 0.5, 0.75, 0.9, 0.99, 1} {
					got, ok := recordedQuantile(phi, counts)
					if !ok {
						t.Fatalf("no quantile from %v", counts)
					}
					if want := exactQuantile(phi, xs); !withinRecordedBound(got, want) {
						t.Fatalf("p%g of %d latencies: %g, exact %g", phi*100, len(xs), got, want)
					}
				}
			}
		})
	}
	// Inside its bucket a latency is placed by its rank, so a percentile of a
	// 5-minute bucket of the busiest service's lines (about 1,560) is
	// typically within 1% of the exact one, where a bucket bound would be off
	// by up to 19% (w22/m1206 t001 measured 0.4% to 2.4% across p50 to p99).
	production := draws["production-shaped"]
	for _, phi := range []float64{0.5, 0.9} {
		var sum float64
		const trials = 100
		for trial := 0; trial < trials; trial++ {
			xs := make([]float64, 1560)
			counts := make([]float64, len(recordedLatencyBounds)+1)
			for i := range xs {
				xs[i] = production()
				b, _ := slices.BinarySearch(recordedLatencyBounds, int64(xs[i]*1e9))
				counts[b]++
			}
			got, _ := recordedQuantile(phi, counts)
			sum += math.Abs(got/exactQuantile(phi, xs) - 1)
		}
		if mean := sum / trials; mean > 0.02 {
			t.Errorf("p%g: mean error %.1f%% over %d trials, want under 2%%", phi*100, mean*100, trials)
		}
	}

	over := make([]float64, len(recordedLatencyBounds)+1)
	over[10], over[len(recordedLatencyBounds)] = 1, 9
	if _, ok := recordedQuantile(0.9, over); ok {
		t.Error("a percentile in the +Inf bucket must not be estimated")
	}
	if _, ok := recordedQuantile(0.5, make([]float64, len(recordedLatencyBounds)+1)); ok {
		t.Error("no lines must give no percentile")
	}
}
