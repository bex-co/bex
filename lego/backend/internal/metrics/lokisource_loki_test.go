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
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestLokiRequestMetricsClipToWindowOnLoki is w4/m175 t006 executed by the
// pinned Loki (3.6.7, BEX_TEST_LOKI_URL): the step-rounded evaluation keeps the
// bucket containing end, while only entries whose own timestamp lies in
// [start, end] contribute to counts and latency quantiles. It pushes request
// lines one nanosecond either side of each bound into the first and last
// buckets, which the earlier whole-bucket query counted.
func TestLokiRequestMetricsClipToWindowOnLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ns := fmt.Sprintf("m175-%d", time.Now().UnixNano())

	// A recent minute boundary (inside the results cache's freshness horizon,
	// so the warm-up poll is never answered from a stale cached read), then a
	// window that starts and ends mid-bucket with nanosecond precision.
	bucket := time.Now().Add(-5 * time.Minute).Truncate(time.Minute)
	start := bucket.Add(10*time.Second + 123456789)
	end := bucket.Add(70*time.Second + 987654321)
	mid := bucket.Add(40 * time.Second)
	beforeStart := [2]time.Time{bucket.Add(time.Second), start.Add(-2)} // same bucket as start-1ns
	afterEnd := [2]time.Time{end.Add(2), end.Add(20 * time.Second)}     // same bucket as end+1ns
	const coarseStep = 720 * time.Second

	type line struct {
		at             time.Time
		status, method string
		path           string
		durationNs     int64
	}
	slow := int64(900 * time.Millisecond)
	lines := []line{
		{start.Add(-1), "200", "GET", "/a", slow},
		{start, "200", "GET", "/a", 4_000_000},
		{start.Add(1), "200", "HEAD", "/a", 4_100_000},
		{mid, "404", "GET", "/a", 4_200_000},
		{end.Add(-1), "200", "GET", "/a", 4_300_000},
		{end, "200", "GET", "/a", 4_400_000},
		{end.Add(1), "200", "GET", "/a", slow},
		{mid, "200", "GET", "/other", slow}, // filtered out by path
	}
	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	var streams []stream
	for _, l := range lines {
		msg, _ := json.Marshal(map[string]any{
			"RequestHost": "web.example.com", "RequestPath": l.path, "RequestMethod": l.method,
			"DownstreamStatus": l.status, "Duration": l.durationNs,
		})
		streams = append(streams, stream{
			Stream: map[string]string{"namespace": ns, "app": "web", "type": "request", "status": l.status, "method": l.method},
			Values: [][2]string{{strconv.FormatInt(l.at.UnixNano(), 10), string(msg)}},
		})
	}
	body, _ := json.Marshal(map[string]any{"streams": streams})
	hc := &http.Client{Timeout: 10 * time.Second}
	resp, err := hc.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	source := NewRecordedRequestMetricsSource(base, "", hc)
	query := func(req RequestMetricsRequest) ([]MetricSeries, error) {
		req.Namespace, req.App, req.Paths = ns, "web", []string{"/a"}
		if req.Resolution == 0 {
			req.Resolution = time.Minute
		}
		return source(context.Background(), req)
	}
	read := func(t *testing.T, req RequestMetricsRequest) []MetricSeries {
		t.Helper()
		series, err := query(req)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		for _, s := range series {
			for k := range s.Labels {
				if k == lokiTSSec || k == lokiTSNano {
					t.Errorf("temporary label %q leaked into a series: %v", k, s.Labels)
				}
			}
		}
		return series
	}
	total := func(series []MetricSeries) float64 {
		var n float64
		for _, s := range series {
			for _, p := range s.Points {
				n += p.Value
			}
		}
		return n
	}
	counts := func(t *testing.T, from, to time.Time, step time.Duration) float64 {
		t.Helper()
		return total(read(t, RequestMetricsRequest{Metric: MetricHTTPRequests, Start: from, End: to, Resolution: step}))
	}

	// Pushed lines are queryable once the ingester has them; wait for an
	// aligned window to see all seven /a lines.
	aligned := RequestMetricsRequest{Metric: MetricHTTPRequests, Start: bucket, End: bucket.Add(2 * time.Minute)}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		series, err := query(aligned)
		if err == nil && total(series) == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Loki never returned the 7 pushed lines: %v, %v", series, err)
		}
	}

	cases := []struct {
		name     string
		from, to time.Time
		step     time.Duration
		want     float64
	}{
		{"exact window counts both endpoints once", start, end, time.Minute, 5},
		{"exact window at a coarse 720s step", start, end, coarseStep, 5},
		{"exact window at a 15s step", start, end, 15 * time.Second, 5},
		{"same-bucket window around start", start.Add(-1), start.Add(1), time.Minute, 3},
		{"window of exactly the start instant", start, start, time.Minute, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := counts(t, tc.from, tc.to, tc.step); got != tc.want {
				t.Errorf("count = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("last point still covers end", func(t *testing.T) {
		for _, step := range []time.Duration{time.Minute, coarseStep} {
			var last time.Time
			for _, s := range read(t, RequestMetricsRequest{Metric: MetricHTTPRequests, Start: start, End: end, Resolution: step}) {
				for _, p := range s.Points {
					if at, err := time.Parse(time.RFC3339Nano, p.Timestamp); err == nil && at.After(last) {
						last = at
					}
				}
			}
			if last.Before(end) {
				t.Errorf("step %v: last point %v ends before end %v", step, last, end)
			}
		}
	})

	t.Run("excluded windows return no series", func(t *testing.T) {
		for _, w := range [][2]time.Time{beforeStart, afterEnd} {
			for _, m := range []string{MetricHTTPRequests, MetricHTTPLatency} {
				if s := read(t, RequestMetricsRequest{Metric: m, Quantile: 0.9, Start: w[0], End: w[1]}); len(s) != 0 {
					t.Errorf("%s %v–%v: %d series, want none: %+v", m, w[0], w[1], len(s), s)
				}
			}
		}
	})

	t.Run("group by status and method", func(t *testing.T) {
		byLabel := func(group, label string) map[string]float64 {
			got := map[string]float64{}
			for _, s := range read(t, RequestMetricsRequest{Metric: MetricHTTPRequests, GroupBy: group, Start: start, End: end}) {
				for _, p := range s.Points {
					got[s.Labels[label]] += p.Value
				}
				if len(s.Labels) != 1 {
					t.Errorf("group by %s: labels %v, want only %s", group, s.Labels, label)
				}
			}
			return got
		}
		if got := byLabel("status", "code"); got["200"] != 4 || got["404"] != 1 || len(got) != 2 {
			t.Errorf("by status = %v, want 200:4 404:1", got)
		}
		if got := byLabel("method", "method"); got["GET"] != 4 || got["HEAD"] != 1 || len(got) != 2 {
			t.Errorf("by method = %v, want GET:4 HEAD:1", got)
		}
	})

	// w4/605: the unfiltered read (no host) is what Response Times now asks
	// for, and a single request in a step must still produce a point.
	t.Run("unfiltered latency has a point for every populated step", func(t *testing.T) {
		series := read(t, RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.99, Start: start, End: end})
		if len(series) == 0 {
			t.Fatal("no unfiltered latency series for the populated window")
		}
		for _, s := range series {
			if len(s.Points) == 0 {
				t.Errorf("unfiltered latency series %v has no points", s.Labels)
			}
		}
	})

	t.Run("multi-value statusCode filters OR across classes and exact codes", func(t *testing.T) {
		for _, tc := range []struct {
			codes []string
			want  float64
		}{
			{[]string{"200"}, 4},
			{[]string{"404"}, 1},
			{[]string{"200", "404"}, 5},
			{[]string{"4xx", "200"}, 5},
			{[]string{"5xx", "404"}, 1},
			{[]string{"5xx", "502"}, 0},
		} {
			got := total(read(t, RequestMetricsRequest{
				Metric: MetricHTTPRequests, StatusCodes: tc.codes, Start: start, End: end,
			}))
			if got != tc.want {
				t.Errorf("StatusCodes=%v: count = %v, want %v", tc.codes, got, tc.want)
			}
		}
	})

	t.Run("latency quantile ignores out-of-window outliers", func(t *testing.T) {
		series := read(t, RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.9, Hosts: []string{"web.example.com"}, Start: start, End: end})
		if len(series) == 0 {
			t.Fatal("no latency series for the populated window")
		}
		for _, s := range series {
			for _, p := range s.Points {
				// Every in-window duration is 4–4.4 ms; the 900 ms outliers sit
				// one nanosecond outside the window, in the same buckets.
				if p.Value <= 0 || p.Value > 0.005 {
					t.Errorf("p90 point %s = %v s, want in-window latency (<= 5ms)", p.Timestamp, p.Value)
				}
			}
			if len(s.Labels) != 0 {
				t.Errorf("ungrouped latency labels = %v, want none", s.Labels)
			}
		}
	})

	t.Run("wildcard path matching and path filter suggestions on Loki", func(t *testing.T) {
		// Push distinct paths under a fresh app so earlier count assertions stay untouched.
		wildLines := []line{
			{mid, "200", "GET", "/api/users", 5_000_000},
			{mid.Add(time.Millisecond), "200", "GET", "/api/users", 6_000_000},
			{mid.Add(2 * time.Millisecond), "404", "GET", "/api/health", 7_000_000},
			{mid.Add(3 * time.Millisecond), "200", "GET", "/v2/api/health", 8_000_000},
			{mid.Add(4 * time.Millisecond), "200", "GET", "/v1.0/(a+b)?ok", 9_000_000},
		}
		var wildStreams []stream
		for _, l := range wildLines {
			msg, _ := json.Marshal(map[string]any{
				"RequestHost": "api.example.com", "RequestPath": l.path, "RequestMethod": l.method,
				"DownstreamStatus": l.status, "Duration": l.durationNs,
			})
			wildStreams = append(wildStreams, stream{
				Stream: map[string]string{"namespace": ns, "app": "wild", "type": "request", "status": l.status, "method": l.method},
				Values: [][2]string{{strconv.FormatInt(l.at.UnixNano(), 10), string(msg)}},
			})
		}
		wildBody, _ := json.Marshal(map[string]any{"streams": wildStreams})
		resp, err := hc.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(wildBody))
		if err != nil {
			t.Fatalf("push wild: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("push wild: HTTP %d", resp.StatusCode)
		}

		suggestionsSrc := NewLokiPathFilterSuggestionsSource(base, hc)
		var got []string
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
			got, err = suggestionsSrc(context.Background(), PathFilterSuggestionsRequest{
				Namespace: ns, App: "wild", Start: start, End: end,
			})
			if err == nil && len(got) == 4 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("Loki never returned the 4 distinct wild paths: %v, %v", got, err)
			}
		}
		// /api/users appears twice, so it must rank first.
		if got[0] != "/api/users" {
			t.Errorf("top suggestion = %q, want /api/users (all: %v)", got[0], got)
		}

		// Wildcard path=/api/* on http_requests matches /api/users (2) + /api/health (1) = 3, excluding /v2/api/health.
		wildReq := RequestMetricsRequest{
			Namespace: ns, App: "wild", Metric: MetricHTTPRequests,
			Paths: []string{"/api/*"}, Start: start, End: end, Resolution: time.Minute,
		}
		series, err := source(context.Background(), wildReq)
		if err != nil {
			t.Fatalf("wildcard http_requests: %v", err)
		}
		if gotTotal := total(series); gotTotal != 3 {
			t.Errorf("wildcard /api/* count = %v, want 3", gotTotal)
		}

		// RE2 metacharacters in a wildcard pattern match literally.
		metaSeries, err := source(context.Background(), RequestMetricsRequest{
			Namespace: ns, App: "wild", Metric: MetricHTTPRequests,
			Paths: []string{"/v1.0/(a+b)?*"}, Start: start, End: end, Resolution: time.Minute,
		})
		if err != nil {
			t.Fatalf("metacharacter wildcard: %v", err)
		}
		if gotTotal := total(metaSeries); gotTotal != 1 {
			t.Errorf("metacharacter wildcard count = %v, want 1", gotTotal)
		}

		// Path suggestions honor host, statusCode, and wildcard path filters together.
		filtered, err := suggestionsSrc(context.Background(), PathFilterSuggestionsRequest{
			Namespace: ns, App: "wild", Start: start, End: end,
			Hosts: []string{"api.example.com"}, StatusCodes: []string{"4xx"}, Paths: []string{"/api/*"},
		})
		if err != nil {
			t.Fatalf("filtered suggestions: %v", err)
		}
		if len(filtered) != 1 || filtered[0] != "/api/health" {
			t.Errorf("filtered suggestions = %v, want [/api/health]", filtered)
		}

		// REST's filters/path compares a line's own text, without case (w6/539).
		for _, tc := range []struct {
			q    PathFilterSuggestionsQuery
			want []string
		}{
			{PathFilterSuggestionsQuery{Paths: []string{"/API/Health", "/v1.0/(a+b)?*"}}, []string{"/api/health", "/v1.0/(a+b)?ok"}},
			{PathFilterSuggestionsQuery{Paths: []string{"/api/*"}, StatusCodes: []string{"4*", "bogus"}}, []string{"/api/health"}},
			{PathFilterSuggestionsQuery{Hosts: []string{"API.*"}, StatusCodes: []string{"/4../"}}, []string{"/api/health"}},
			{PathFilterSuggestionsQuery{StatusCodes: []string{"4xx"}}, nil},
			{PathFilterSuggestionsQuery{Hosts: []string{"/api/"}}, nil},
			{PathFilterSuggestionsQuery{Hosts: []string{"/\\w+[.]example[.]com/"}, Paths: []string{"*/\"quoted\"", "/api/users"}}, []string{"/api/users"}},
		} {
			tc.q.asText = true
			req, err := pathSuggestionFilters(tc.q)
			if err != nil {
				t.Fatalf("pathSuggestionFilters(%+v): %v", tc.q, err)
			}
			req.Namespace, req.App, req.Start, req.End = ns, "wild", start, end
			if got, err := suggestionsSrc(context.Background(), req); err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("suggestions of %+v = %v, %v; want %v", tc.q, got, err, tc.want)
			}
		}
	})

	t.Run("HTTP filter discovery and cross-filtering on Loki", func(t *testing.T) {
		httpLines := []struct {
			at           time.Time
			status, host string
			rawLine      string
		}{
			{mid, "200", "api.example.com", ""},
			{mid.Add(time.Millisecond), "404", "api.example.com", ""},
			{mid.Add(2 * time.Millisecond), "502", "edge.example.com", ""},
			// A line without RequestHost must still contribute status without emitting "<no value>".
			{mid.Add(3 * time.Millisecond), "204", "", `{"RequestPath":"/no-host"}`},
		}
		var httpStreams []stream
		for _, l := range httpLines {
			msg := l.rawLine
			if msg == "" {
				b, _ := json.Marshal(map[string]any{
					"RequestHost": l.host, "RequestPath": "/", "RequestMethod": "GET",
					"DownstreamStatus": l.status, "Duration": 5_000_000,
				})
				msg = string(b)
			}
			httpStreams = append(httpStreams, stream{
				Stream: map[string]string{"namespace": ns, "app": "httpfilt", "type": "request", "status": l.status, "method": "GET"},
				Values: [][2]string{{strconv.FormatInt(l.at.UnixNano(), 10), msg}},
			})
		}
		httpBody, _ := json.Marshal(map[string]any{"streams": httpStreams})
		resp, err := hc.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(httpBody))
		if err != nil {
			t.Fatalf("push httpfilt: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("push httpfilt: HTTP %d", resp.StatusCode)
		}

		httpSrc := NewLokiHTTPFilterValuesSource(base, hc)
		var all HTTPFilterValues
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
			all, err = httpSrc(context.Background(), HTTPFilterValuesRequest{
				Namespace: ns, App: "httpfilt", Start: start, End: end,
			})
			if err == nil && len(all.StatusCodes) == 4 && len(all.Hosts) == 2 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("Loki never returned all 4 codes & 2 hosts: %+v, %v", all, err)
			}
		}
		if strings.Join(all.Hosts, ",") != "api.example.com,edge.example.com" {
			t.Errorf("unfiltered hosts = %v, want [api.example.com edge.example.com]", all.Hosts)
		}
		if strings.Join(all.StatusCodes, ",") != "200,204,404,502" {
			t.Errorf("unfiltered statusCodes = %v, want [200 204 404 502]", all.StatusCodes)
		}

		byHost, err := httpSrc(context.Background(), HTTPFilterValuesRequest{
			Namespace: ns, App: "httpfilt", Start: start, End: end, Hosts: []string{"api.example.com"},
		})
		if err != nil {
			t.Fatalf("host-narrowed discovery: %v", err)
		}
		if strings.Join(byHost.StatusCodes, ",") != "200,404" || strings.Join(byHost.Hosts, ",") != "api.example.com" {
			t.Errorf("host-narrowed = %+v, want codes [200 404] hosts [api.example.com]", byHost)
		}

		byCode, err := httpSrc(context.Background(), HTTPFilterValuesRequest{
			Namespace: ns, App: "httpfilt", Start: start, End: end, StatusCodes: []string{"5xx"},
		})
		if err != nil {
			t.Fatalf("statusCode-narrowed discovery: %v", err)
		}
		if strings.Join(byCode.Hosts, ",") != "edge.example.com" || strings.Join(byCode.StatusCodes, ",") != "502" {
			t.Errorf("statusCode-narrowed = %+v, want hosts [edge.example.com] codes [502]", byCode)
		}
	})
}

// TestLokiRequestReadsMatchOneClippedReadOnLoki is w22/m1176 executed by the
// pinned Loki: a window that straddles several steps is read as whole buckets
// with no clip and no parser stage, plus its two clipped edge buckets, and
// every point equals what one clipped read of the whole window (the read before
// w22/m1176) answers. The same lines read with a host filter that every line
// matches, which needs the JSON stage, give the same values as the read
// without it.
func TestLokiRequestReadsMatchOneClippedReadOnLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ns := fmt.Sprintf("m1176-%d", time.Now().UnixNano())
	const host = "web.example.com"

	// Inside the results cache's freshness horizon, as above, and over six
	// minute buckets; the window starts and ends mid-bucket.
	bucket := time.Now().Add(-8 * time.Minute).Truncate(time.Minute)
	start := bucket.Add(10*time.Second + 123456789)
	end := bucket.Add(4*time.Minute + 50*time.Second + 987654321)
	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	var streams []stream
	push := func(at time.Time, status string, duration int64) {
		msg, _ := json.Marshal(map[string]any{
			"RequestHost": host, "RequestPath": "/", "RequestMethod": "GET",
			"DownstreamStatus": status, "Duration": duration,
		})
		streams = append(streams, stream{
			Stream: map[string]string{"namespace": ns, "app": "web", "type": "request", "status": status, "method": "GET"},
			Values: [][2]string{{strconv.FormatInt(at.UnixNano(), 10), string(msg)}},
		})
	}
	lines, inWindow := 0, 0
	for at, i := bucket.Add(-30*time.Second), int64(0); at.Before(bucket.Add(5*time.Minute + 30*time.Second)); at, i = at.Add(7*time.Second), i+1 {
		status := "200"
		if i%5 == 0 {
			status = "404"
		}
		push(at, status, 1_000_000+(i%11)*250_000)
		lines++
		if !at.Before(start) && !at.After(end) {
			inWindow++
		}
	}
	// Outliers a nanosecond outside the window, in the edge buckets.
	push(start.Add(-1), "200", int64(5*time.Second))
	push(end.Add(1), "200", int64(5*time.Second))
	lines += 2
	body, _ := json.Marshal(map[string]any{"streams": streams})
	hc := &http.Client{Timeout: 10 * time.Second}
	resp, err := hc.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}

	source := NewRecordedRequestMetricsSource(base, "", hc)
	window := func(req RequestMetricsRequest) RequestMetricsRequest {
		req.Namespace, req.App, req.Resolution, req.Start, req.End = ns, "web", time.Minute, start, end
		return req
	}
	// points is a read as label set → timestamp → value, the store's labels
	// named as the source names them.
	points := func(series []MetricSeries) map[string]map[string]float64 {
		out := map[string]map[string]float64{}
		for _, s := range series {
			labels := maps.Clone(s.Labels)
			for store, name := range map[string]string{"status": "code", lokiLabelRequestHost: groupByHost} {
				if v, ok := labels[store]; ok {
					delete(labels, store)
					labels[name] = v
				}
			}
			key := labelSetKey(labels)
			if out[key] == nil {
				out[key] = map[string]float64{}
			}
			for _, p := range s.Points {
				out[key][p.Timestamp] = p.Value
			}
		}
		return out
	}
	read := func(t *testing.T, req RequestMetricsRequest) map[string]map[string]float64 {
		t.Helper()
		series, err := source(context.Background(), window(req))
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return points(series)
	}
	// oneClippedRead is the read before w22/m1176: the whole window in one
	// call, every line clipped to [start, end].
	oneClippedRead := func(t *testing.T, req RequestMetricsRequest) map[string]map[string]float64 {
		t.Helper()
		req = window(req)
		step := stepSeconds(req.Resolution)
		from, to := lokiStepBounds(req.Start, req.End, step)
		series, err := lokiQueryRange(context.Background(), hc, base, lokiRead{lokiRequestQueryFor(req, lokiEntryWindow(req.Start, req.End)), from, to}, step)
		if err != nil {
			t.Fatalf("one clipped read: %v", err)
		}
		return points(series)
	}

	all := RequestMetricsRequest{Metric: MetricHTTPRequests, Start: bucket.Add(-time.Minute), End: bucket.Add(6 * time.Minute)}
	all.Namespace, all.App, all.Resolution = ns, "web", time.Minute
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		series, err := source(context.Background(), all)
		var n float64
		for _, s := range series {
			for _, p := range s.Points {
				n += p.Value
			}
		}
		if err == nil && n == float64(lines) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Loki never returned the %d pushed lines: %v, %v", lines, n, err)
		}
	}
	if n := len(lokiRequestReads(window(RequestMetricsRequest{Metric: MetricHTTPRequests}))); n != 3 {
		t.Fatalf("the window plans %d calls, want the whole buckets and both edges", n)
	}

	reads := []struct {
		name string
		req  RequestMetricsRequest
	}{
		{"count", RequestMetricsRequest{Metric: MetricHTTPRequests}},
		{"count by status", RequestMetricsRequest{Metric: MetricHTTPRequests, GroupBy: "status"}},
		{"count by host", RequestMetricsRequest{Metric: MetricHTTPRequests, GroupBy: groupByHost}},
		{"count by status and host", RequestMetricsRequest{Metric: MetricHTTPRequests, GroupBy: groupByStatusHost}},
		{"count of a host", RequestMetricsRequest{Metric: MetricHTTPRequests, Hosts: []string{host}}},
		{"p90", RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.9}},
		{"p50 by status", RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.5, GroupBy: "status"}},
		{"p50 by status and host", RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.5, GroupBy: groupByStatusHost}},
		{"p90 of a host", RequestMetricsRequest{Metric: MetricHTTPLatency, Quantile: 0.9, Hosts: []string{host}}},
	}
	got := map[string]map[string]map[string]float64{}
	for _, r := range reads {
		t.Run(r.name+" equals one clipped read", func(t *testing.T) {
			got[r.name] = read(t, r.req)
			if want := oneClippedRead(t, r.req); !maps.EqualFunc(got[r.name], want, maps.Equal) {
				t.Errorf("points = %v, want %v", got[r.name], want)
			}
			if len(got[r.name]) == 0 {
				t.Error("no series for the populated window")
			}
		})
	}
	// REST's aggregateBy=statusCode&aggregateBy=host (w6/358): the status
	// breakdown, each series labelled with the one host too.
	t.Run("a breakdown by status and host is the status breakdown of the one host", func(t *testing.T) {
		for both, status := range map[string]string{"count by status and host": "count by status", "p50 by status and host": "p50 by status"} {
			want := map[string]map[string]float64{}
			for key, pts := range got[status] {
				want[key+groupByHost+"\x00"+host+"\x00"] = pts
			}
			if !maps.EqualFunc(got[both], want, maps.Equal) {
				t.Errorf("%s = %v, want %s's series labelled host=%s: %v", both, got[both], status, host, want)
			}
		}
	})
	t.Run("a host every line matches reads the same as no filter", func(t *testing.T) {
		if !maps.EqualFunc(got["count"], got["count of a host"], maps.Equal) {
			t.Errorf("count %v, of the host %v", got["count"], got["count of a host"])
		}
		if !maps.EqualFunc(got["p90"], got["p90 of a host"], maps.Equal) {
			t.Errorf("p90 %v, of the host %v", got["p90"], got["p90 of a host"])
		}
	})
	t.Run("the edges leave out the outliers", func(t *testing.T) {
		var n float64
		for _, p := range got["count"][labelSetKey(nil)] {
			n += p
		}
		if n != float64(inWindow) {
			t.Errorf("count over the window = %v, want the %d lines inside it", n, inWindow)
		}
		for ts, v := range got["p90"][labelSetKey(nil)] {
			if v >= 5 {
				t.Errorf("p90 at %s = %v s: an outlier outside the window was read", ts, v)
			}
		}
	})
}
