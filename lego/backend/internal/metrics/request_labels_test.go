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
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A read that names a code or breaks lines down by one takes it from the line
// where the stream's label stands for several, and from the label alone where
// it does not.
func TestRequestLabelQueries(t *testing.T) {
	const streams = `namespace="tea-x", app="web", type="request"`
	for _, tc := range []struct {
		name string
		req  RequestMetricsRequest
		want string
	}{
		{"a labelled code", RequestMetricsRequest{StatusCodes: []string{"404"}},
			`sum(count_over_time({` + streams + `, status=~"404"} [60s]))`},
		{"a whole class", RequestMetricsRequest{StatusCodes: []string{"4xx"}},
			`sum(count_over_time({` + streams + `, status=~"4.."} [60s]))`},
		{"a code of a class label", RequestMetricsRequest{StatusCodes: []string{"418"}},
			`sum(count_over_time({` + streams + `, status=~"^(418|4xx)$"} | json request_status="DownstreamStatus" | request_status=~"418" [60s]))`},
		{"codes of both kinds and a class", RequestMetricsRequest{StatusCodes: []string{"200", "418", "450", "5xx"}},
			`sum(count_over_time({` + streams + `, status=~"^(200|418|450|5..|4xx)$"} | json request_status="DownstreamStatus" | request_status=~"^(200|418|450|5..)$" [60s]))`},
		{"by status, the labelled codes", RequestMetricsRequest{GroupBy: "status", lines: exactLines},
			`sum by (status) (count_over_time({` + streams + `, status!~"[1-9]xx"} [60s]))`},
		{"by status, the class labels", RequestMetricsRequest{GroupBy: "status", lines: sharedLines},
			`sum by (status) (count_over_time({` + streams + `, status=~"[1-9]xx"} | json request_status="DownstreamStatus" | label_format status=request_status [60s]))`},
		{"by method, the labelled methods", RequestMetricsRequest{GroupBy: "method", lines: exactLines},
			`sum by (method) (count_over_time({` + streams + `, method!~"other"} [60s]))`},
		{"by method, the others", RequestMetricsRequest{GroupBy: "method", StatusCodes: []string{"2xx"}, lines: sharedLines},
			`sum by (method) (count_over_time({` + streams + `, status=~"2..", method=~"other"} | json request_method="RequestMethod" | label_format method=request_method [60s]))`},
		{"by status, a code of a class label", RequestMetricsRequest{GroupBy: "status", StatusCodes: []string{"418"}},
			`sum by (status) (count_over_time({` + streams + `, status=~"^(418|4xx)$"} | json request_status="DownstreamStatus" | request_status=~"418" | label_format status=request_status [60s]))`},
	} {
		tc.req.Namespace, tc.req.App, tc.req.Metric, tc.req.Resolution = "tea-x", "web", MetricHTTPRequests, time.Minute
		if got := lokiRequestQueryFor(tc.req, ""); got != tc.want {
			t.Errorf("%s:\n got  %s\n want %s", tc.name, got, tc.want)
		}
	}
}

// TestStatusCodeDiscoveryNamesTheCodesOfAClass: the edge's counters name some
// codes by their class, and discovery answers the codes the request log holds
// under it. A class stays where the log has none of its lines or no answer.
func TestStatusCodeDiscoveryNamesTheCodesOfAClass(t *testing.T) {
	svc := newService(nil, nil, sampleApp("web"), ingressFor("web", "web", "web.example.com"))
	counted := []string{"200", "404", "4xx", "5xx"}
	svc.MetricsFilterValuesSource = func(context.Context, MetricsFilterValuesRequest) ([]string, error) { return counted, nil }
	var asked []HTTPFilterValuesRequest
	var held []string
	var down error
	fromLog := func(_ context.Context, req HTTPFilterValuesRequest) (HTTPFilterValues, error) {
		asked = append(asked, req)
		return HTTPFilterValues{Hosts: []string{"web.example.com"}, StatusCodes: held}, down
	}
	for _, tc := range []struct {
		name    string
		counted []string
		log     HTTPFilterValuesSource
		held    []string
		down    error
		want    []string
		asks    int
	}{
		{"the codes of a class", []string{"200", "404", "4xx", "5xx"}, fromLog, []string{"418", "451", "520"}, nil, []string{"200", "404", "418", "451", "520"}, 1},
		{"a class the log has no line of", []string{"200", "4xx", "5xx"}, fromLog, []string{"418"}, nil, []string{"200", "418", "5xx"}, 1},
		{"no class, no read of the log", []string{"200", "404"}, fromLog, nil, nil, []string{"200", "404"}, 0},
		{"a log that does not answer", []string{"200", "4xx"}, fromLog, nil, errors.New("loki is down"), []string{"200", "4xx"}, 1},
		{"no log", []string{"200", "4xx"}, nil, nil, nil, []string{"200", "4xx"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked, counted, held, down, svc.HTTPFilterValuesSource = nil, tc.counted, tc.held, tc.down, tc.log
			got, err := svc.MetricsFilters(context.Background(), MetricsFiltersQuery{Resources: []string{"web"}, OutputFilters: []string{filterFieldStatusCode}})
			if err != nil || len(got) != 1 || !slices.Equal(got[0].Values, tc.want) {
				t.Errorf("status codes = %+v, %v; want %v", got, err, tc.want)
			}
			if len(asked) != tc.asks {
				t.Fatalf("%d reads of the log, want %d", len(asked), tc.asks)
			}
			for _, req := range asked {
				if want := `{namespace="default", app="web", type="request", status=~"[1-9]xx"} | json request_host="RequestHost", request_status="DownstreamStatus" | line_format "{{with .request_host}}{{.}}{{end}}"`; lokiHTTPFilterValuesQueryFor(req) != want {
					t.Errorf("the log is asked\n     %s\nwant %s", lokiHTTPFilterValuesQueryFor(req), want)
				}
			}
		})
	}
}

// TestRequestReadsNameEveryCodeAndMethodOnPinnedStores: over lines stored
// under their own code and method, then under the shipper's fixed labels, with
// recorded minutes of both, one missed, one that skipped the service and one
// that only one replica skipped, every read answers the codes and methods the
// lines hold.
func TestRequestReadsNameEveryCodeAndMethodOnPinnedStores(t *testing.T) {
	lokiBase := strings.TrimRight(os.Getenv("BEX_TEST_LOKI_URL"), "/")
	if lokiBase == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	promBase := strings.TrimRight(os.Getenv("BEX_TEST_PROM_URL"), "/")
	if promBase == "" {
		testenv.Skip(t, "BEX_TEST_PROM_URL not set")
	}
	ns := fmt.Sprintf("request-labels-%d", time.Now().UnixNano())
	hc := &http.Client{Timeout: 20 * time.Second}
	ctx := context.Background()

	// Half an hour of lines on a five-minute grid. The shipper takes its
	// labels from the fixed sets from the sixteenth minute on.
	first := time.Now().Add(-35 * time.Minute).Truncate(5 * time.Minute)
	last, fixed := first.Add(30*time.Minute), first.Add(15*time.Minute)
	type line struct {
		at                   time.Time
		status, method, host string
		seconds              float64
	}
	var lines []line
	type stream struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	streams := map[string]*stream{}
	statuses := []string{"200", "404", "418", "450", "500", "520", "250", "700", "999", "0"}
	methods := []string{"GET", "POST", "PROPFIND", "MKCOL"}
	hosts := []string{"api.example.com", "www.example.com"}
	rng := rand.New(rand.NewPCG(1206, 3))
	for at := first.Add(time.Second); at.Before(last); at = at.Add(1300 * time.Millisecond) {
		l := line{at, statuses[rng.IntN(len(statuses))], methods[rng.IntN(len(methods))], hosts[rng.IntN(2)], 0.001 + rng.Float64()}
		lines = append(lines, l)
		status, method := l.status, l.method
		if at.After(fixed) {
			status, method = core.RequestStatusLabel(status), core.RequestMethodLabel(method)
		}
		if streams[status+method] == nil {
			streams[status+method] = &stream{Stream: map[string]string{"namespace": ns, "app": "web", "type": "request", "status": status, "method": method}}
		}
		code, _ := strconv.Atoi(l.status)
		msg, _ := json.Marshal(map[string]any{
			"RequestHost": l.host, "RequestPath": "/" + l.status, "RequestMethod": l.method,
			"DownstreamStatus": code, "Duration": int64(l.seconds * 1e9),
		})
		streams[status+method].Values = append(streams[status+method].Values, [2]string{strconv.FormatInt(at.UnixNano(), 10), string(msg)})
	}
	var body []*stream
	for _, s := range streams {
		body = append(body, s)
	}
	payload, _ := json.Marshal(map[string]any{"streams": body})
	resp, err := hc.Post(lokiBase+"/loki/api/v1/push", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}
	scope := map[string]string{"bex_test_scope": ns}
	lokiOnly := NewRecordedRequestMetricsSource(lokiBase, "", hc)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		series, err := lokiOnly(ctx, RequestMetricsRequest{Namespace: ns, App: "web", Metric: MetricHTTPRequests, Start: first, End: last, Resolution: 5 * time.Minute})
		n := 0.0
		for _, s := range series {
			for _, p := range s.Points {
				n += p.Value
			}
		}
		if err == nil && int(n) == len(lines) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Loki never counted the %d pushed lines: %v, %v", len(lines), n, err)
		}
	}
	recorder := &RequestLogRecorder{Loki: lokiBase, Write: promBase + "/api/v1/write", Client: hc, scope: scope, namespace: ns,
		Hosts: func(context.Context, string, string) ([]string, error) { return hosts, nil }}
	for m := 1; m <= 30; m++ {
		if m == 22 {
			continue
		}
		end := first.Add(time.Duration(m) * time.Minute)
		if m == 9 || m == 12 {
			// At its series bound for this minute, which another
			// replica, started later, records all the same at the twelfth.
			full := map[uint64]time.Time{}
			for i := range maxRecordedSeries {
				full[uint64(i)] = end
			}
			atBound := *recorder
			atBound.written = map[string]map[uint64]time.Time{ns + "/web": full}
			if err := atBound.RecordMinute(ctx, end); err != nil {
				t.Fatalf("skip minute %d: %v", m, err)
			}
			if m == 9 {
				continue
			}
		}
		if err := recorder.RecordMinute(ctx, end); err != nil {
			t.Fatalf("record minute %d: %v", m, err)
		}
	}
	recorded := newRecordedRequestMetricsSource(lokiBase, promBase, hc, scope)

	matches := func(codes []string, status string) bool {
		return len(codes) == 0 || slices.ContainsFunc(codes, func(c string) bool {
			return c == status || len(status) == 3 && c == status[:1]+"xx"
		})
	}
	start, end := first.Add(2*time.Minute+17*time.Second), last.Add(-3*time.Minute-41*time.Second)
	for _, req := range []RequestMetricsRequest{
		{Metric: MetricHTTPRequests},
		{Metric: MetricHTTPRequests, GroupBy: "status"},
		{Metric: MetricHTTPRequests, GroupBy: "method"},
		{Metric: MetricHTTPRequests, GroupBy: groupByHost},
		{Metric: MetricHTTPRequests, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPRequests, GroupBy: "status", Resolution: time.Minute},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"418"}},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"404", "418", "5xx"}},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"404", "450"}, GroupBy: "status"},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"4xx"}, GroupBy: "status"},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"450", "2xx"}, GroupBy: "method"},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"450", "2xx"}, GroupBy: groupByHost},
		{Metric: MetricHTTPRequests, StatusCodes: []string{"418"}, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPRequests, Hosts: hosts[:1], Paths: []string{"/4*"}, GroupBy: "status"},
		{Metric: MetricHTTPLatency, Quantile: 0.9},
		{Metric: MetricHTTPLatency, Quantile: 0.9, GroupBy: "status"},
		{Metric: MetricHTTPLatency, Quantile: 0.5, GroupBy: groupByStatusHost},
		{Metric: MetricHTTPLatency, Quantile: 0.5, StatusCodes: []string{"520", "200"}, GroupBy: "status"},
	} {
		req.Namespace, req.App, req.Start, req.End = ns, "web", start, end
		if req.Resolution == 0 {
			req.Resolution = 5 * time.Minute
		}
		t.Run(fmt.Sprintf("%s/%s/%s/%v", req.Metric, req.Resolution, req.GroupBy, req.StatusCodes), func(t *testing.T) {
			want := map[string][]float64{}
			for _, l := range lines {
				if l.at.Before(start) || l.at.After(end) || !matches(req.StatusCodes, l.status) ||
					len(req.Hosts) > 0 && !slices.Contains(req.Hosts, l.host) || len(req.Paths) > 0 && l.status[0] != '4' {
					continue
				}
				labels := map[string]string{}
				switch req.GroupBy {
				case "status":
					labels["code"] = l.status
				case "method":
					labels["method"] = l.method
				case groupByHost:
					labels["host"] = l.host
				case groupByStatusHost:
					labels["code"], labels["host"] = l.status, l.host
				}
				bucket := l.at.Add(req.Resolution - 1).Truncate(req.Resolution)
				key := labelSetKey(labels) + bucket.UTC().Format(time.RFC3339)
				want[key] = append(want[key], l.seconds)
			}
			for name, source := range map[string]RequestMetricsSource{"recorded": recorded, "loki": lokiOnly} {
				series, err := source(ctx, req)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				points := 0
				for _, s := range series {
					for _, p := range s.Points {
						points++
						held := want[labelSetKey(s.Labels)+p.Timestamp]
						if len(held) == 0 {
							t.Errorf("%s: %v at %s: %g, want no point", name, s.Labels, p.Timestamp, p.Value)
						} else if req.Metric == MetricHTTPRequests && p.Value != float64(len(held)) {
							t.Errorf("%s: %v at %s: %g lines, want %d", name, s.Labels, p.Timestamp, p.Value, len(held))
						} else if q := exactQuantile(req.Quantile, held); req.Metric == MetricHTTPLatency && !withinRecordedBound(p.Value, q) {
							t.Errorf("%s: %v at %s: p%g %gs, want %gs", name, s.Labels, p.Timestamp, req.Quantile*100, p.Value, q)
						}
					}
				}
				if points != len(want) || points == 0 {
					t.Errorf("%s: %d points, want %d", name, points, len(want))
				}
			}
		})
	}

	t.Run("filter discovery", func(t *testing.T) {
		got, err := NewLokiHTTPFilterValuesSource(lokiBase, hc)(ctx, HTTPFilterValuesRequest{Namespace: ns, App: "web", Start: fixed.Add(time.Second), End: end})
		if all := slices.Sorted(slices.Values(statuses)); err != nil || !slices.Equal(got.StatusCodes, all) {
			t.Errorf("status codes %v, %v; want %v", got.StatusCodes, err, all)
		}
		got, err = NewLokiHTTPFilterValuesSource(lokiBase, hc)(ctx, HTTPFilterValuesRequest{Namespace: ns, App: "web", Start: start, End: end, StatusCodes: []string{"450", "5xx"}})
		if want := []string{"450", "500", "520"}; err != nil || !slices.Equal(got.StatusCodes, want) {
			t.Errorf("filtered status codes %v, %v; want %v", got.StatusCodes, err, want)
		}
		got, err = NewLokiHTTPFilterValuesSource(lokiBase, hc)(ctx, HTTPFilterValuesRequest{Namespace: ns, App: "web", Start: start, End: end, lines: sharedLines})
		if want := []string{"250", "418", "450", "520", "700", "999"}; err != nil || !slices.Equal(got.StatusCodes, want) {
			t.Errorf("status codes under a class label %v, %v; want %v", got.StatusCodes, err, want)
		}
		paths, err := NewLokiPathFilterSuggestionsSource(lokiBase, hc)(ctx, PathFilterSuggestionsRequest{Namespace: ns, App: "web", Start: start, End: end, StatusCodes: []string{"418", "200"}})
		if slices.Sort(paths); err != nil || !slices.Equal(paths, []string{"/200", "/418"}) {
			t.Errorf("paths %v, %v; want those of the two codes", paths, err)
		}
	})
}
