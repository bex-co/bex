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
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// w22/m1206: a request or latency read takes the whole buckets the recorded
// minutes cover from Prometheus and everything else from Loki. The values
// themselves are compared with Loki's on the pinned stores
// (requestlog_recorded_stores_test.go); these pin the routing.

// fakeRecordedProm answers the recorded source's query_range calls: the
// coverage query with covered (the points whose minutes were all recorded),
// a count query with count at every point it asks for, and a bucket query
// with buckets (bucket label -> lines) at every point. fail makes every call
// a 500.
type fakeRecordedProm struct {
	covered func(ts int64) bool
	count   float64
	buckets map[string]float64
	fail    bool

	mu      sync.Mutex
	queries []string
}

func (f *fakeRecordedProm) start(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f.mu.Lock()
		f.queries = append(f.queries, q.Get("query"))
		f.mu.Unlock()
		if f.fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		step, _ := strconv.ParseInt(q.Get("step"), 10, 64)
		series := func(labels string, value func(ts int64) (float64, bool)) string {
			var values []string
			for ts := start; ts <= end; ts += step {
				if v, ok := value(ts); ok {
					values = append(values, fmt.Sprintf(`[%d,"%g"]`, ts, v))
				}
			}
			return fmt.Sprintf(`{"metric":{%s},"values":[%s]}`, labels, strings.Join(values, ","))
		}
		var result []string
		query := q.Get("query")
		switch {
		case strings.Contains(query, recordedMinuteSeries):
			result = append(result, series("", func(ts int64) (float64, bool) {
				if f.covered(ts) {
					return float64(step / 60), true
				}
				return float64(step/60) - 1, true
			}))
		case strings.Contains(query, recordedLinesSeries):
			result = append(result, series("", func(int64) (float64, bool) { return f.count, true }))
		case strings.Contains(query, recordedLatencySeries):
			for b, n := range f.buckets {
				result = append(result, series(fmt.Sprintf(`"bucket":%q`, b), func(int64) (float64, bool) { return n, true }))
			}
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[%s]}}`, strings.Join(result, ","))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *fakeRecordedProm) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

// lokiAnswering is a fake Loki whose every query_range answers value at each
// point it asks for.
func lokiAnswering(t *testing.T, value float64) (*httptest.Server, func() []lokiCall) {
	return recordingLoki(t, func(c lokiCall) string {
		step, _ := strconv.ParseInt(c.step, 10, 64)
		var values []string
		for ts := c.start / int64(time.Second); ts <= c.end/int64(time.Second); ts += step {
			values = append(values, fmt.Sprintf(`[%d,"%g"]`, ts, value))
		}
		return fmt.Sprintf(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(values, ","))
	})
}

// recordedWindow is a 2-hour read at a 5-minute step that starts and ends
// mid-bucket, so it has both edge reads.
func recordedWindow(metric string) RequestMetricsRequest {
	start := time.Unix(1797830400, 0).Add(90 * time.Second)
	return RequestMetricsRequest{Namespace: "tea-a", App: "web", Metric: metric, Quantile: 0.9,
		Start: start, End: start.Add(2 * time.Hour), Resolution: 5 * time.Minute}
}

// wholeLokiCalls are the calls that are not an edge's clipped read.
func wholeLokiCalls(calls []lokiCall) []lokiCall {
	var out []lokiCall
	for _, c := range calls {
		if !strings.Contains(c.query, lokiTSSec) {
			out = append(out, c)
		}
	}
	return out
}

func TestRecordedReadTakesCoveredBucketsFromPrometheusAndTheRestFromLoki(t *testing.T) {
	req := recordedWindow(MetricHTTPRequests)
	whole := lokiRequestReads(req)[1]
	firstCovered := whole.from/int64(time.Second) + 6*300
	prom := &fakeRecordedProm{count: 7, covered: func(ts int64) bool { return ts >= firstCovered }}
	loki, calls := lokiAnswering(t, 3)
	series, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != 1 {
		t.Fatalf("%d series, want 1: %v", len(series), series)
	}
	// The buckets before the series begin are Loki's (3), never zero; the
	// covered ones Prometheus's (7); the two edges Loki's.
	var got []string
	for _, p := range series[0].Points {
		got = append(got, strconv.FormatFloat(p.Value, 'g', -1, 64))
	}
	var want []string
	want = append(want, "3") // first edge
	for ts := whole.from / int64(time.Second); ts <= whole.to/int64(time.Second); ts += 300 {
		if ts >= firstCovered {
			want = append(want, "7")
		} else {
			want = append(want, "3")
		}
	}
	want = append(want, "3") // last edge
	if !slices.Equal(got, want) {
		t.Errorf("points %v, want %v", got, want)
	}
	if !slices.IsSortedFunc(series[0].Points, func(a, b MetricPoint) int { return strings.Compare(a.Timestamp, b.Timestamp) }) {
		t.Errorf("points out of time order: %v", series[0].Points)
	}
	w := wholeLokiCalls(calls())
	if len(w) != 1 || w[0].start != whole.from || w[0].end != firstCovered*int64(time.Second)-300*int64(time.Second) {
		t.Errorf("Loki's whole-bucket reads %+v, want one over the uncovered points only", w)
	}
}

func TestRecordedReadOfACoveredWindowSendsLokiOnlyItsEdges(t *testing.T) {
	for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
		t.Run(metric, func(t *testing.T) {
			prom := &fakeRecordedProm{count: 7, buckets: map[string]float64{"0.25": 10}, covered: func(int64) bool { return true }}
			loki, calls := lokiAnswering(t, 3)
			if _, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), recordedWindow(metric)); err != nil {
				t.Fatal(err)
			}
			if got := calls(); len(got) != 2 || len(wholeLokiCalls(got)) != 0 {
				t.Errorf("Loki got %+v, want only the 2 clipped edge reads", got)
			}
		})
	}
}

// w22/108: a service's Metrics page reads Total Requests and Response Times
// at Render's request steps, 4 minutes up to 12 hours, 30 minutes up to 2 days
// and a day beyond. Each is whole minutes, so a covered window at each reads
// its whole buckets from the recorded series and only its two edges from Loki.
func TestRecordedReadServesTheMetricsPageRequestSteps(t *testing.T) {
	for _, c := range []struct{ span, step time.Duration }{
		{12 * time.Hour, 4 * time.Minute},
		{48 * time.Hour, 30 * time.Minute},
		{7 * 24 * time.Hour, 24 * time.Hour},
		{30 * 24 * time.Hour, 24 * time.Hour},
	} {
		for _, metric := range []string{MetricHTTPRequests, MetricHTTPLatency} {
			t.Run(fmt.Sprintf("%s/%s/%s", c.span, c.step, metric), func(t *testing.T) {
				req := recordedWindow(metric)
				req.End, req.Resolution = req.Start.Add(c.span), c.step
				prom := &fakeRecordedProm{count: 7, buckets: map[string]float64{"0.25": 10}, covered: func(int64) bool { return true }}
				loki, calls := lokiAnswering(t, 3)
				series, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
				if err != nil {
					t.Fatal(err)
				}
				if len(prom.calls()) == 0 {
					t.Error("Prometheus got no call, want the recorded series read")
				}
				if got := calls(); len(got) != 2 || len(wholeLokiCalls(got)) != 0 {
					t.Errorf("Loki got %+v, want only the 2 clipped edge reads", got)
				}
				whole := lokiRequestReads(req)[1]
				if want := int((whole.to-whole.from)/int64(c.step)) + 3; len(series) != 1 || len(series[0].Points) != want {
					t.Errorf("series %v, want one of %d points: an edge, the whole buckets, an edge", series, want)
				}
			})
		}
	}
}

func TestRecordedReadsThatStayOnLoki(t *testing.T) {
	cases := map[string]func(*RequestMetricsRequest){
		"host filter":       func(r *RequestMetricsRequest) { r.Hosts = []string{"web.example.com"} },
		"path filter":       func(r *RequestMetricsRequest) { r.Paths = []string{"/api/*"} },
		"host breakdown":    func(r *RequestMetricsRequest) { r.GroupBy = "host" },
		"status and host":   func(r *RequestMetricsRequest) { r.GroupBy = groupByStatusHost },
		"latency by method": func(r *RequestMetricsRequest) { r.Metric, r.GroupBy = MetricHTTPLatency, "method" },
		"sub-minute step":   func(r *RequestMetricsRequest) { r.Resolution = 30 * time.Second },
		"off-minute step":   func(r *RequestMetricsRequest) { r.Resolution = 90 * time.Second },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			req := recordedWindow(MetricHTTPRequests)
			change(&req)
			prom := &fakeRecordedProm{count: 7, covered: func(int64) bool { return true }}
			loki, calls := lokiAnswering(t, 3)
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
	loki, calls := lokiAnswering(t, 3)
	series, err := NewRecordedRequestMetricsSource(loki.URL, prom.start(t), nil)(context.Background(), req)
	if err != nil {
		t.Fatalf("a failed Prometheus read must fall back to Loki, got %v", err)
	}
	if len(prom.calls()) == 0 {
		t.Fatal("Prometheus got no call")
	}
	if len(calls()) != len(lokiRequestReads(req)) || len(wholeLokiCalls(calls())) != 1 {
		t.Errorf("Loki got %+v, want a whole Loki read", calls())
	}
	for _, p := range series[0].Points {
		if p.Value != 3 {
			t.Fatalf("point %v is not Loki's", p)
		}
	}
}

func TestRecordedLatencyPastTheLastBucketIsReadFromLoki(t *testing.T) {
	req := recordedWindow(MetricHTTPLatency)
	// 90% of the lines in the +Inf bucket: p90 is past the last bound.
	prom := &fakeRecordedProm{buckets: map[string]float64{"0.25": 1, recordedOverflowBucket: 9}, covered: func(int64) bool { return true }}
	loki, calls := lokiAnswering(t, 1e6)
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
