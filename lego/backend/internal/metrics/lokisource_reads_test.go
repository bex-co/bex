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
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// w22/m1176: a request read's whole step buckets are read by a query that names
// no time, and only its edge buckets keep the per-line window clip.

// lokiCall is one query_range call a fake Loki received.
type lokiCall struct {
	query      string
	start, end int64
	step       string
}

// noSharedLabel answers Loki's label values as of a window with no stream whose
// status or method label stands for several values, and reports whether r asked
// for them.
func noSharedLabel(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasSuffix(r.URL.Path, "/label/status/values") {
		return false
	}
	_, _ = w.Write([]byte(`{"status":"success"}`))
	return true
}

// recordingLoki answers every query_range with answer(call), or a 500 for "",
// and keeps the calls in the order they arrived.
func recordingLoki(t *testing.T, answer func(lokiCall) string) (*httptest.Server, func() []lokiCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []lokiCall
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if noSharedLabel(w, r) {
			return
		}
		q := r.URL.Query()
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		c := lokiCall{query: q.Get("query"), start: start, end: end, step: q.Get("step")}
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		body := answer(c)
		if body == "" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts, func() []lokiCall {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(calls)
	}
}

const emptyMatrix = `{"status":"success","data":{"resultType":"matrix","result":[]}}`

func TestLokiRequestReadsPlan(t *testing.T) {
	at := func(clock string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, "2026-12-15T"+clock+"Z")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ns := func(clock string) int64 { return at(clock).UnixNano() }
	type read struct {
		clipped  bool
		from, to int64
	}
	cases := []struct {
		name       string
		start, end string
		want       []read
	}{
		{
			// The point at start counts (start-step, start], so it is clipped
			// to the instant start; every later bucket is whole.
			name: "window on the grid", start: "10:00:00", end: "10:05:00",
			want: []read{{true, ns("10:00:00"), ns("10:00:00")}, {false, ns("10:01:00"), ns("10:05:00")}},
		},
		{
			name: "window off the grid at both ends", start: "10:00:10.5", end: "10:04:50",
			want: []read{{true, ns("10:01:00"), ns("10:01:00")}, {false, ns("10:02:00"), ns("10:04:00")}, {true, ns("10:05:00"), ns("10:05:00")}},
		},
		{
			name: "end on the grid", start: "10:00:10", end: "10:02:00",
			want: []read{{true, ns("10:01:00"), ns("10:01:00")}, {false, ns("10:02:00"), ns("10:02:00")}},
		},
		{
			name: "no whole bucket inside", start: "10:00:10", end: "10:01:50",
			want: []read{{true, ns("10:01:00"), ns("10:02:00")}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := RequestMetricsRequest{Namespace: "tea-x", App: "web", Metric: MetricHTTPRequests, Resolution: time.Minute, Start: at(tc.start), End: at(tc.end)}
			clipped := lokiRequestQueryFor(req, lokiEntryWindow(req.Start, req.End))
			whole := lokiRequestQueryFor(req, "")
			var got []read
			for _, r := range lokiRequestReads(req) {
				switch r.query {
				case clipped:
					got = append(got, read{true, r.from, r.to})
				case whole:
					got = append(got, read{false, r.from, r.to})
				default:
					t.Fatalf("read with an unexpected query %q", r.query)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("reads = %+v, want %+v", got, tc.want)
			}
		})
	}

	if reads := lokiRequestReads(RequestMetricsRequest{Metric: MetricBandwidth, Resolution: time.Minute, Start: at("10:00:00"), End: at("11:00:00")}); reads != nil {
		t.Errorf("bandwidth planned %+v, want no read", reads)
	}
}

// TestLokiRequestReadPollsRepeatTheWholeBucketQuery is the cache's premise: two
// polls of the 12-hour range a few seconds apart send the same call for the
// whole buckets, query and bounds alike, and it names no time. After the
// window crosses a step the query is still the same, its bounds one step on.
func TestLokiRequestReadPollsRepeatTheWholeBucketQuery(t *testing.T) {
	ts, calls := recordingLoki(t, func(lokiCall) string { return emptyMatrix })
	source := NewRecordedRequestMetricsSource(ts.URL, "", ts.Client())
	wholeBucketCall := func(end time.Time) lokiCall {
		t.Helper()
		before := len(calls())
		if _, err := source(context.Background(), RequestMetricsRequest{
			Namespace: "tea-x", App: "web", Metric: MetricHTTPLatency, Quantile: 0.9,
			Resolution: 5 * time.Minute, Start: end.Add(-12 * time.Hour), End: end,
		}); err != nil {
			t.Fatal(err)
		}
		var whole []lokiCall
		for _, c := range calls()[before:] {
			if !strings.Contains(c.query, lokiTSSec) {
				whole = append(whole, c)
			}
		}
		if len(whole) != 1 {
			t.Fatalf("a read sent %d unclipped calls, want 1: %+v", len(whole), calls()[before:])
		}
		return whole[0]
	}
	first := time.Date(2026, 12, 15, 10, 2, 0, 123_000_000, time.UTC)
	a, b := wholeBucketCall(first), wholeBucketCall(first.Add(5*time.Second))
	if a != b {
		t.Errorf("polls 5 s apart sent different calls:\n %+v\n %+v", a, b)
	}
	if strings.Contains(a.query, strconv.FormatInt(first.Unix()-12*3600, 10)) || strings.Contains(a.query, strconv.FormatInt(first.Unix(), 10)) {
		t.Errorf("the whole-bucket query names a window bound: %s", a.query)
	}
	stepNs := int64(5 * time.Minute)
	if a.start%stepNs != 0 || a.end%stepNs != 0 {
		t.Errorf("whole-bucket bounds %d..%d are off the step grid", a.start, a.end)
	}
	c := wholeBucketCall(first.Add(5 * time.Minute))
	if c.query != a.query || c.start != a.start+stepNs || c.end != a.end+stepNs {
		t.Errorf("a step later: %+v, want the same query one step on from %+v", c, a)
	}
}

// TestLokiRequestReadJoinsItsCallsSeries: each call answers its own points, a
// group's series may appear in some calls only, and the read joins them by
// label set, oldest point first, ordered by labels as one call's are.
func TestLokiRequestReadJoinsItsCallsSeries(t *testing.T) {
	start := time.Date(2026, 12, 15, 10, 0, 10, 0, time.UTC)
	end := start.Add(4*time.Minute + 40*time.Second) // 10:04:50
	sec := func(clock string) int64 {
		v, _ := time.Parse(time.RFC3339, "2026-12-15T"+clock+"Z")
		return v.Unix()
	}
	ts, calls := recordingLoki(t, func(c lokiCall) string {
		switch c.start / int64(time.Second) {
		case sec("10:01:00"): // the first edge
			return fmt.Sprintf(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"status":"200"},"values":[[%d,"2"]]}]}}`, sec("10:01:00"))
		case sec("10:02:00"): // the whole buckets
			return fmt.Sprintf(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"status":"200"},"values":[[%d,"5"],[%d,"6"]]},{"metric":{"status":"500"},"values":[[%d,"1"]]}]}}`, sec("10:02:00"), sec("10:04:00"), sec("10:03:00"))
		case sec("10:05:00"): // the last edge
			return fmt.Sprintf(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"status":"404"},"values":[[%d,"1"]]}]}}`, sec("10:05:00"))
		}
		return emptyMatrix
	})
	series, err := NewRecordedRequestMetricsSource(ts.URL, "", ts.Client())(context.Background(), RequestMetricsRequest{
		Namespace: "tea-x", App: "web", Metric: MetricHTTPRequests, GroupBy: "status",
		Resolution: time.Minute, Start: start, End: end,
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(calls()); n != 3 {
		t.Fatalf("%d calls, want 3", n)
	}
	got := make([]string, 0, len(series))
	for _, s := range series {
		var pts []string
		for _, p := range s.Points {
			pts = append(pts, fmt.Sprintf("%s=%g", p.Timestamp[11:16], p.Value))
		}
		got = append(got, s.Labels["code"]+":"+strings.Join(pts, ","))
	}
	want := []string{"200:10:01=2,10:02=5,10:04=6", "404:10:05=1", "500:10:03=1"}
	if !slices.Equal(got, want) {
		t.Errorf("series = %v, want %v", got, want)
	}
}

// TestLokiRequestReadFailsWithAnyCall: a read answers whole or not at all, so
// the service's fallback to Traefik's counters (w4/m119) still takes over when
// one call fails, never a chart missing its newest bucket.
func TestLokiRequestReadFailsWithAnyCall(t *testing.T) {
	start := time.Date(2026, 12, 15, 10, 0, 10, 0, time.UTC)
	end := start.Add(4*time.Minute + 40*time.Second)
	lastEdge := time.Date(2026, 12, 15, 10, 5, 0, 0, time.UTC).UnixNano()
	ts, _ := recordingLoki(t, func(c lokiCall) string {
		if c.start == lastEdge {
			return ""
		}
		return emptyMatrix
	})
	if _, err := NewRecordedRequestMetricsSource(ts.URL, "", ts.Client())(context.Background(), RequestMetricsRequest{
		Namespace: "tea-x", App: "web", Metric: MetricHTTPRequests, Resolution: time.Minute, Start: start, End: end,
	}); err == nil {
		t.Fatal("a read whose last-bucket call failed answered, want the error")
	}
}
