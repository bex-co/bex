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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestRecordedRequestReadsMatchLokiOnPinnedStores is w22/m1206 t003 executed
// by the pinned Loki (3.6.7, BEX_TEST_LOKI_URL) and Prometheus (3.13.5 with
// its remote-write receiver, BEX_TEST_PROM_URL), the versions production
// runs. Request lines are pushed into Loki over half an hour, the recorder
// records every minute but one, and each read through the recorded source is
// compared with the same read from Loki alone: counts equal bucket for bucket
// (grouped, filtered, the missed minute's bucket included) and every
// percentile is within the bucket ratio of quantile_over_time's. A read
// sends Loki only the minute each window bound cuts, clipped to the window,
// and the missed minute (w22/150).
//
// The service has three hosts, and a deploy rolls while its minutes are
// recorded (w6/501): a replica that knows no hosts records the first ten
// alone, then beside one that does. No minute may count twice, and a read by
// host takes from Loki the minutes no replica recorded by host.
func TestRecordedRequestReadsMatchLokiOnPinnedStores(t *testing.T) {
	lokiBase := strings.TrimRight(os.Getenv("BEX_TEST_LOKI_URL"), "/")
	if lokiBase == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	promBase := strings.TrimRight(os.Getenv("BEX_TEST_PROM_URL"), "/")
	if promBase == "" {
		testenv.Skip(t, "BEX_TEST_PROM_URL not set")
	}
	ns := fmt.Sprintf("m1206-%d", time.Now().UnixNano())
	scope := map[string]string{"bex_test_scope": ns}
	hc := &http.Client{Timeout: 20 * time.Second}

	// Half an hour of lines ending two minutes ago, on a five-minute grid.
	first := time.Now().Add(-35 * time.Minute).Truncate(5 * time.Minute)
	last := first.Add(30 * time.Minute)
	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	streams := map[string]*stream{}
	hosts := []string{"api.example.com", "web.example.com", "www.example.com"}
	push := func(at time.Time, host, status, method string, duration int64) {
		key := status + method
		if streams[key] == nil {
			streams[key] = &stream{Stream: map[string]string{"namespace": ns, "app": "web", "type": "request", "status": status, "method": method}}
		}
		msg, _ := json.Marshal(map[string]any{
			"RequestHost": host, "RequestPath": "/", "RequestMethod": method,
			"DownstreamStatus": status, "Duration": duration,
		})
		streams[key].Values = append(streams[key].Values, [2]string{strconv.FormatInt(at.UnixNano(), 10), string(msg)})
	}
	rng := rand.New(rand.NewPCG(1206, 1))
	for at := first.Add(time.Second); at.Before(last); at = at.Add(time.Duration(500+rng.IntN(3000)) * time.Millisecond) {
		status, method := "200", "GET"
		switch r := rng.IntN(20); {
		case r == 0:
			status = "500"
		case r < 3:
			status = "404"
		case r < 5:
			method = "POST"
		}
		// Mostly 5 to 80 ms, a slow tail, and a few under 61 µs.
		latency := math.Exp(math.Log(0.02) + 0.7*rng.NormFloat64())
		switch r := rng.IntN(50); {
		case r == 0:
			latency = 3 + rng.Float64()*4
		case r == 1:
			latency = 0.00002 + rng.Float64()*0.00003
		}
		push(at, hosts[min(rng.IntN(6), 2)], status, method, int64(latency*1e9))
	}
	// A client may send a host in any case: the edge routes it, and the log
	// keeps it as sent.
	const sentHost = "WWW.example.com"
	odd := first.Add(13 * time.Minute)
	push(odd.Add(-5*time.Second), sentHost, "200", "GET", int64(20*time.Millisecond))
	// Lines on a minute boundary and a nanosecond either side of it, and one
	// exactly on a latency bound: each must count in its own minute and bucket.
	edge := first.Add(17 * time.Minute)
	push(edge.Add(-1), "web.example.com", "200", "GET", recordedLatencyBounds[60])
	push(edge, "web.example.com", "200", "GET", recordedLatencyBounds[60])
	push(edge.Add(1), "web.example.com", "200", "GET", recordedLatencyBounds[60]+1)
	var body []stream
	pushed := 0
	for _, s := range streams {
		body = append(body, *s)
		pushed += len(s.Values)
	}
	// Another namespace's request line that is not JSON, inside the window,
	// as internal/logs' Loki test leaves one: the recorder reads only its
	// own namespace, so the line fails no minute (w22/m1209).
	body = append(body, stream{
		Stream: map[string]string{"namespace": ns + "-other", "app": "web", "type": "request", "status": "200", "method": "GET"},
		Values: [][2]string{{strconv.FormatInt(first.Add(10*time.Minute).UnixNano(), 10), "a plain request line"}},
	})
	payload, _ := json.Marshal(map[string]any{"streams": body})
	resp, err := hc.Post(lokiBase+"/loki/api/v1/push", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	// Pushed lines are queryable once the ingester has them: wait until a
	// read of the whole half hour counts every one.
	ctx := context.Background()
	lokiOnly := NewRecordedRequestMetricsSource(lokiBase, "", hc)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		series, err := lokiOnly(ctx, RequestMetricsRequest{Namespace: ns, App: "web", Metric: MetricHTTPRequests, Start: first, End: last, Resolution: 5 * time.Minute})
		n := 0.0
		for _, s := range series {
			for _, p := range s.Points {
				n += p.Value
			}
		}
		if err == nil && int(n) == pushed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Loki never counted the %d pushed lines: %v, %v", pushed, n, err)
		}
	}

	// Record every minute but one, in order.
	missed := first.Add(22 * time.Minute)
	before := &RequestLogRecorder{Loki: lokiBase, Write: promBase + "/api/v1/write", Client: hc, scope: scope, namespace: ns}
	byHost := *before
	byHost.Hosts = func(context.Context, string, string) ([]string, error) { return hosts, nil }
	record := func(r *RequestLogRecorder, minute int) error {
		return r.RecordMinute(ctx, first.Add(time.Duration(minute)*time.Minute))
	}
	for m := 1; m <= 30; m++ {
		var replicas []*RequestLogRecorder
		switch {
		case first.Add(time.Duration(m) * time.Minute).Equal(missed):
		case m <= 10:
			replicas = []*RequestLogRecorder{before}
		case m <= 15:
			replicas = []*RequestLogRecorder{before, &byHost}
		case m <= 20:
			replicas = []*RequestLogRecorder{&byHost, before, &byHost}
		default:
			replicas = []*RequestLogRecorder{&byHost}
		}
		if m == 12 {
			// The old replica is a minute ahead of the new one, whose write is
			// refused whole.
			replicas = []*RequestLogRecorder{before}
		}
		for _, r := range replicas {
			if err := record(r, m); err != nil {
				t.Fatalf("record minute %d: %v", m, err)
			}
			if m == 13 && r == before {
				if err := record(&byHost, 12); !errors.Is(err, errWriteRejected) {
					t.Fatalf("record minute 12 after 13: %v, want it refused", err)
				}
			}
		}
	}

	// Loki behind a proxy that keeps the calls the recorded source sends.
	target, _ := url.Parse(lokiBase)
	proxy := httputil.NewSingleHostReverseProxy(target)
	var mu sync.Mutex
	var lokiQueries []lokiCall
	lokiProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		if strings.HasSuffix(r.URL.Path, "/query_range") {
			mu.Lock()
			lokiQueries = append(lokiQueries, lokiCall{query: q.Get("query"), start: start, end: end, step: q.Get("step")})
			mu.Unlock()
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(lokiProxy.Close)
	recorded := newRecordedRequestMetricsSource(lokiProxy.URL, promBase, hc, scope)

	points := func(t *testing.T, series []MetricSeries) map[string]map[string]float64 {
		t.Helper()
		out := map[string]map[string]float64{}
		for _, s := range series {
			key := labelSetKey(s.Labels)
			out[key] = map[string]float64{}
			for _, p := range s.Points {
				out[key][p.Timestamp] = p.Value
			}
		}
		return out
	}
	// Windows that start and end mid-bucket, so both edges are clipped reads.
	start, end := first.Add(2*time.Minute+17*time.Second), last.Add(-3*time.Minute-41*time.Second)
	reads := []RequestMetricsRequest{
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPRequests, Resolution: time.Minute, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPRequests, Resolution: 10 * time.Minute, GroupBy: groupByHost},
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute, GroupBy: groupByHost, StatusCodes: []string{"4xx", "500"}},
		{Metric: MetricHTTPLatency, Resolution: 5 * time.Minute, Quantile: 0.5, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPLatency, Resolution: 10 * time.Minute, Quantile: 0.9, GroupBy: groupByHost},
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute},
		{Metric: MetricHTTPRequests, Resolution: time.Minute},
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute, GroupBy: "status"},
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute, GroupBy: "method"},
		{Metric: MetricHTTPRequests, Resolution: 5 * time.Minute, StatusCodes: []string{"4xx", "500"}},
		{Metric: MetricHTTPRequests, Resolution: 10 * time.Minute, GroupBy: "status"},
		{Metric: MetricHTTPLatency, Resolution: 5 * time.Minute, Quantile: 0.5},
		{Metric: MetricHTTPLatency, Resolution: 5 * time.Minute, Quantile: 0.9},
		{Metric: MetricHTTPLatency, Resolution: 5 * time.Minute, Quantile: 0.99},
		{Metric: MetricHTTPLatency, Resolution: time.Minute, Quantile: 0},
		{Metric: MetricHTTPLatency, Resolution: 5 * time.Minute, Quantile: 0.9, GroupBy: "status"},
		{Metric: MetricHTTPLatency, Resolution: 10 * time.Minute, Quantile: 0.9},
	}
	for _, req := range reads {
		name := fmt.Sprintf("%s/%s/q%g/%s/%v", req.Metric, req.Resolution, req.Quantile, req.GroupBy, req.StatusCodes)
		t.Run(name, func(t *testing.T) {
			req.Namespace, req.App, req.Start, req.End = ns, "web", start, end
			want, err := lokiOnly(ctx, req)
			if err != nil {
				t.Fatalf("loki read: %v", err)
			}
			mu.Lock()
			lokiQueries = nil
			mu.Unlock()
			got, err := recorded(ctx, req)
			if err != nil {
				t.Fatalf("recorded read: %v", err)
			}
			wantPoints, gotPoints := points(t, want), points(t, got)
			if len(gotPoints) != len(wantPoints) {
				t.Fatalf("series: got %d %v, want %d %v", len(gotPoints), got, len(wantPoints), want)
			}
			for key, wp := range wantPoints {
				gp := gotPoints[key]
				if len(gp) != len(wp) {
					t.Errorf("series %q: got %d points, want %d", key, len(gp), len(wp))
				}
				for ts, w := range wp {
					g, ok := gp[ts]
					switch {
					case !ok:
						t.Errorf("series %q at %s: no point, want %g", key, ts, w)
					case req.Metric == MetricHTTPRequests && g != w:
						t.Errorf("series %q at %s: %g lines, Loki counts %g", key, ts, g, w)
					case req.Metric == MetricHTTPLatency && !withinRecordedBound(g, w):
						t.Errorf("series %q at %s: p%g %gs, Loki's %gs: off by more than the bucket ratio", key, ts, req.Quantile*100, g, w)
					}
				}
			}
			mu.Lock()
			sent := slices.Clone(lokiQueries)
			mu.Unlock()
			if groupsByHost(req.GroupBy) {
				// Recorded by host is every minute from the eleventh on but
				// three: the one the new replica was late with, the one with a
				// host the service does not route, and the missed one. The
				// other eight of the window, those three and the minute its
				// end cuts are Loki's.
				if n := lokiSeconds(sent); n != 720 {
					t.Errorf("Loki read %d s of lines, want the 720 not recorded by host: %+v", n, sent)
				}
				return
			}
			// Every minute but the missed one was recorded, so Loki reads
			// that minute, unclipped, and the minute each window bound cuts,
			// clipped: at a 10-minute step too, where the missed minute lies
			// in a bucket the recorded minutes cover in part.
			if whole := wholeLokiCalls(sent); len(whole) != 1 || lokiSeconds(whole) != 60 || whole[0].end != missed.UnixNano() {
				t.Errorf("Loki got the unclipped reads %+v, want one of the missed minute", whole)
			}
			if n := lokiSeconds(sent); n != 180 {
				t.Errorf("Loki read %d s of lines, want 180: the missed minute and one at each end: %+v", n, sent)
			}
		})
	}

	// No name but the service's own is a recorded host.
	t.Run("recorded hosts", func(t *testing.T) {
		reader := newRecordedReader(hc, lokiBase, promBase, scope)
		at := last.UnixNano()
		series, err := reader.promRange(ctx, fmt.Sprintf(`count by (%s) (count_over_time({__name__=~"bex:request_log_host_.*lines:count1m", bex_test_scope=%q}[1h]))`, lokiLabelRequestHost, ns), at, at, 60)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range series {
			got = append(got, s.Labels[lokiLabelRequestHost])
		}
		slices.Sort(got)
		if !slices.Equal(got, hosts) {
			t.Errorf("recorded hosts %q, want %q", got, hosts)
		}
	})

	// w6/431: the lines per latency bucket, read once, give every percentile
	// within the same bound of Loki's own, the edges and the buckets no
	// recorded minute covers included, and on Loki alone too.
	for _, req := range []RequestMetricsRequest{
		{Resolution: 5 * time.Minute},
		{Resolution: time.Minute},
		{Resolution: 5 * time.Minute, GroupBy: "status"},
		{Resolution: 5 * time.Minute, GroupBy: groupByStatusHost, StatusCodes: []string{"2xx", "404"}},
		{Resolution: 5 * time.Minute, Hosts: []string{"web.example.com"}, Paths: []string{"/*"}},
	} {
		t.Run(fmt.Sprintf("latency buckets/%s/%s/%v/%v", req.Resolution, req.GroupBy, req.StatusCodes, req.Hosts), func(t *testing.T) {
			req.Metric, req.Namespace, req.App, req.Start, req.End = MetricHTTPLatency, ns, "web", start, end
			bucketReq := req
			bucketReq.LatencyBuckets = true
			for name, source := range map[string]RequestMetricsSource{"recorded": recorded, "loki": lokiOnly} {
				buckets, err := source(ctx, bucketReq)
				if err != nil {
					t.Fatalf("%s bucket read: %v", name, err)
				}
				groups, err := latencyGroups(buckets)
				if err != nil {
					t.Fatal(err)
				}
				for _, phi := range []float64{0, 0.123, 0.5, 0.9, 0.99, 1} {
					req.Quantile = phi
					want, err := lokiOnly(ctx, req)
					if err != nil {
						t.Fatalf("loki read: %v", err)
					}
					var series []MetricSeries
					for _, g := range groups {
						series = append(series, g.percentile(phi))
					}
					wantPoints, gotPoints := points(t, want), points(t, series)
					if len(wantPoints) == 0 || len(gotPoints) != len(wantPoints) {
						t.Fatalf("%s p%g: %d series, want %d", name, phi*100, len(gotPoints), len(wantPoints))
					}
					for key, wp := range wantPoints {
						if len(gotPoints[key]) != len(wp) {
							t.Errorf("%s p%g series %q: %d points, want %d", name, phi*100, key, len(gotPoints[key]), len(wp))
						}
						for ts, w := range wp {
							if g, ok := gotPoints[key][ts]; !ok || !withinRecordedBound(g, w) {
								t.Errorf("%s series %q at %s: p%g %gs, Loki's %gs: off by more than the bucket ratio", name, key, ts, phi*100, g, w)
							}
						}
					}
				}
			}
		})
	}

	// A window whose whole buckets are all covered sends Loki its edges alone.
	t.Run("covered window", func(t *testing.T) {
		mu.Lock()
		lokiQueries = nil
		mu.Unlock()
		req := RequestMetricsRequest{Namespace: ns, App: "web", Metric: MetricHTTPRequests, Resolution: 5 * time.Minute,
			Start: first.Add(time.Minute + 30*time.Second), End: first.Add(19*time.Minute + 30*time.Second)}
		if _, err := recorded(ctx, req); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(lokiQueries) != 2 || len(wholeLokiCalls(lokiQueries)) != 0 || lokiSeconds(lokiQueries) != 120 {
			t.Fatalf("Loki got %+v, want the minute each window bound cuts, clipped", lokiQueries)
		}
	})

	// w6/480: the lines a window holds, told from its recorded minutes and
	// scaled up over the missed one, and over a window half of which comes
	// before the first of them.
	t.Run("estimated lines", func(t *testing.T) {
		reader := newRecordedReader(hc, lokiBase, promBase, scope)
		for from, want := range map[time.Time]float64{first: float64(pushed), first.Add(-30 * time.Minute): 2 * float64(pushed)} {
			got, err := reader.estimateLines(ctx, RequestMetricsRequest{Namespace: ns, App: "web"}, from.UnixNano(), last.UnixNano())
			if err != nil || math.Abs(got-want) > want/10 {
				t.Errorf("from %s: %g lines, %v; want about %g", from.Format(time.RFC3339), got, err, want)
			}
		}
	})
}

// withinRecordedBound reports whether a recorded percentile is within the
// bound recordedQuantile documents of the exact one.
func withinRecordedBound(got, want float64) bool {
	return math.Abs(got-want) <= (recordedBucketRatio-1)*want+float64(recordedLatencyBounds[0])/1e9+1e-12
}
