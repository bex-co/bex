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
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/egressquery"
)

// The w1/m50 split (ADR023 § Observability reads vs billing reads): the
// interactive bandwidth reads are best-effort — a source failing its health
// product (the prod failure modes: meter up-gap, in-window router-counter
// reset) yields data plus a degraded marker, never the old
// "egress source X unhealthy" error. The billing rollup's strict refusal is
// pinned separately by usage's TestQueryEgressBytesRejectsPartialSourceHealth.

// egressProm is a Prometheus for one web service's egress. Each source sent
// egressPromHour in every ended hour and egressPromCurrent in the one in
// progress, and a chart's range query reads egressPromStep of each source it
// names at each step. A source is unhealthy when a query that judges it reads
// any of unhealthy: an `up{job="…"}` selector, or the direct meter's health
// metric (its query has no up term, w4/442).
type egressProm struct {
	unhealthy []string
	// before, when set, runs ahead of each answer; a status it returns is
	// answered instead.
	before func(query string) (status int)

	mu      sync.Mutex
	queries []egressPromQuery
}

type egressPromQuery struct {
	query            string
	start, end, step int64 // step is 0 for an instant query, evaluated at end
}

const (
	egressPromHour    = 4 << 20 // bytes a source sent in each ended hour
	egressPromCurrent = 1 << 20 // and so far in the hour in progress
)

// egressPromStep is what a chart reads of each source at one step.
func egressPromStep(at int64) int { return int(at / 60 % 1000) }

var egressPromTerm = regexp.MustCompile(`"term", "(\w+)"`)

func (p *egressProm) RoundTrip(r *http.Request) (*http.Response, error) {
	params := r.URL.Query()
	number := func(name string) int64 {
		n, _ := strconv.ParseInt(params.Get(name), 10, 64)
		return n
	}
	q := egressPromQuery{query: params.Get("query"), end: number("time")}
	if strings.HasSuffix(r.URL.Path, "/query_range") {
		q = egressPromQuery{query: q.query, start: number("start"), end: number("end"), step: number("step")}
	}
	p.mu.Lock()
	p.queries = append(p.queries, q)
	p.mu.Unlock()
	reply := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if p.before != nil {
		if status := p.before(q.query); status != 0 {
			return reply(status, "")
		}
	}
	var result []string
	for metric, value := range p.answer(q) {
		if q.step == 0 {
			result = append(result, fmt.Sprintf(`{"metric":%s,"value":[%d,"%d"]}`, metric, q.end, value))
			continue
		}
		var points []string
		for at := q.start; at <= q.end; at += q.step {
			if q.step != 3600 { // a chart's, value the number of its sources
				points = append(points, fmt.Sprintf(`[%d,"%d"]`, at, value*egressPromStep(at)))
				continue
			}
			points = append(points, fmt.Sprintf(`[%d,"%d"]`, at, value))
		}
		result = append(result, fmt.Sprintf(`{"metric":%s,"values":[%s]}`, metric, strings.Join(points, ",")))
	}
	kind := map[bool]string{true: "vector", false: "matrix"}[q.step == 0]
	return reply(http.StatusOK, fmt.Sprintf(`{"status":"success","data":{"resultType":%q,"result":[%s]}}`, kind, strings.Join(result, ",")))
}

// answer is each answered series' value, by its labels as JSON.
func (p *egressProm) answer(q egressPromQuery) map[string]int {
	// `up{job="traefik"}` must not match `up{job="traefik-websocket-meter"}`.
	unhealthy := slices.ContainsFunc(p.unhealthy, func(marker string) bool { return strings.Contains(q.query, marker) })
	terms := egressPromTerm.FindAllStringSubmatch(q.query, -1)
	switch {
	case len(terms) > 0:
		out := map[string]int{}
		for _, m := range terms {
			labels := fmt.Sprintf(`{"term":%q,"instance":"a"}`, m[1])
			switch m[1] {
			case "up", "health":
				out[labels] = 240
			case "holder":
				out[labels] = 1
			case "start", "loss":
				out[labels] = 0
			case "beside":
				out[labels] = egressPromCurrent
			case "piece": // a source judged one target at a time, the edge's HTTP one
				out[labels] = map[bool]int{false: 1}[unhealthy]
			case "low":
				if unhealthy {
					out[labels] = 0
				}
			}
		}
		return out
	case q.step != 0 && q.step != 3600:
		return map[string]int{`{}`: strings.Count(q.query, "or vector(0)")}
	case strings.Contains(q.query, "clamp_min("):
		return map[string]int{`{}`: egressPromCurrent}
	case strings.HasPrefix(q.query, "(sum("): // Billed, which reads process starts for a source with a drained gauge
		return map[string]int{`{}`: egressPromHour}
	case strings.Contains(q.query, "min_over_time("): // a health product
		return map[string]int{`{}`: map[bool]int{false: 1}[unhealthy]}
	default:
		return map[string]int{`{}`: egressPromHour}
	}
}

func (p *egressProm) asked() []egressPromQuery {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.queries)
}

// sources are the production bandwidth sources over p, sharing a reader as
// bex-api's do.
func (p *egressProm) sources() (RequestMetricsSource, MonthToDateBandwidthSource) {
	hc := &http.Client{Transport: p}
	reader := egressquery.NewReader("http://prometheus", hc)
	return NewPrometheusRequestSource("http://prometheus", hc, reader), NewMonthToDateBandwidthSource(reader)
}

func bandwidthReq() RequestMetricsRequest {
	return RequestMetricsRequest{
		Metric: MetricBandwidth, AppID: "srv-web", Direct: true,
		Routers: []string{"default-web-web-onbex-co@kubernetes"},
		Start:   time.Unix(1_000_000, 0), End: time.Unix(1_043_200, 0), Resolution: 5 * time.Minute,
	}
}

// chartQueries are the queries of a chart's points, without those of its
// sources' health.
func chartQueries(asked []egressPromQuery) []egressPromQuery {
	return slices.DeleteFunc(asked, func(q egressPromQuery) bool { return q.step == 0 || q.step == 3600 })
}

// wantEgressPromSteps checks a chart's points: all three sources' bytes at each
// of req's steps, up to now.
func wantEgressPromSteps(t *testing.T, points []MetricPoint, req RequestMetricsRequest) {
	t.Helper()
	end, _ := untilNow(req.Start, req.End)
	var want []MetricPoint
	for at := req.Start.Unix(); at <= end.Unix(); at += stepSeconds(req.Resolution) {
		want = append(want, MetricPoint{Timestamp: time.Unix(at, 0).UTC().Format(time.RFC3339), Value: float64(3 * egressPromStep(at))})
	}
	if !slices.Equal(points, want) {
		t.Errorf("chart = %d points, want %d with the three sources' bytes at each step: %+v", len(points), len(want), points)
	}
}

func TestBandwidthServesSeriesWithDegradedSourceLabel(t *testing.T) {
	prom := &egressProm{unhealthy: []string{"bex_egress_meter_healthy"}}
	chart, _ := prom.sources()
	series, err := chart(context.Background(), bandwidthReq())
	if err != nil {
		t.Fatalf("degraded source must not error the read: %v", err)
	}
	if len(series) != 1 {
		t.Fatalf("series must be served despite the degraded source: %+v", series)
	}
	wantEgressPromSteps(t, series[0].Points, bandwidthReq())
	if got := series[0].Labels[LabelDegradedSources]; got != "direct" {
		t.Fatalf("degraded_sources label: got %q want %q", got, "direct")
	}
	// The window starts off the hour's grid, so one query reads all of it.
	want := egressPromQuery{promQueryFor(bandwidthReq()), 1_000_000, 1_043_200, 300}
	if charts := chartQueries(prom.asked()); !slices.Equal(charts, []egressPromQuery{want}) {
		t.Fatalf("the chart asked %+v, want only %+v", charts, want)
	}
}

func TestBandwidthHealthyWindowCarriesNoDegradedLabel(t *testing.T) {
	chart, _ := (&egressProm{}).sources()
	series, err := chart(context.Background(), bandwidthReq())
	if err != nil || len(series) != 1 {
		t.Fatalf("healthy roundtrip: %v %+v", err, series)
	}
	if _, present := series[0].Labels[LabelDegradedSources]; present {
		t.Fatalf("healthy window must not carry the degraded label: %+v", series[0].Labels)
	}
}

func TestMonthToDateBandwidthSourceBestEffortOnUnhealthySource(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query().Get("query")
		value := "1"
		switch {
		case strings.Contains(query, "clamp_min(traefik_router_responses_bytes_total"):
			value = "1048576"
		case strings.Contains(query, "clamp_min(bex_websocket_egress_bytes_total"):
			value = "2097152"
		case strings.Contains(query, "clamp_min(bex_app_direct_egress_bytes_total"):
			value = "3145728"
		case strings.Contains(query, `up{job="traefik"}`): // the http health product
			value = "0"
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"` + value + `"]}]}}`))
	}))
	defer ts.Close()

	// Inside one UTC hour: a single exact delta per source, whatever the clock says.
	now := time.Date(2026, 11, 4, 10, 40, 0, 0, time.UTC)
	value, degraded, err := NewMonthToDateBandwidthSource(egressquery.NewReader(ts.URL, ts.Client()))(
		context.Background(), egressquery.App("srv-web", []string{"default-web-web-onbex-co@kubernetes"}, true), now.Add(-30*time.Minute), now)
	if err != nil {
		t.Fatalf("degraded source must not error month-to-date: %v", err)
	}
	// Every category still contributes what its counters recorded.
	if value.HTTP != 1048576 || value.WebSocket != 2097152 || value.NAT != 3145728 {
		t.Fatalf("month values must be served despite the degraded source: %+v", value)
	}
	if len(degraded) != 1 || degraded[0] != "http" {
		t.Fatalf("degraded sources: got %v want [http]", degraded)
	}
}

// futurePromFake answers like Prometheus does for a window running past the
// wall clock: a health instant after now reads 0 (the minutes that have not
// happened hold no `up` samples), and the range answers every step up to its
// end, 100 bytes in the past and the `or vector(0)` fallback's 0 after now.
// It records each instant's time and the range's end.
func futurePromFake(t *testing.T) (*httptest.Server, *[]int64, *int64) {
	t.Helper()
	var mu sync.Mutex // the sources are judged at once
	var instants []int64
	var rangeEnd int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		now := time.Now().Unix()
		if strings.HasSuffix(r.URL.Path, "/query_range") {
			start, _ := strconv.ParseInt(q.Get("start"), 10, 64)
			rangeEnd, _ = strconv.ParseInt(q.Get("end"), 10, 64)
			step, _ := strconv.ParseInt(q.Get("step"), 10, 64)
			var values []string
			for at := start; at <= rangeEnd; at += step {
				v := "100"
				if at > now {
					v = "0"
				}
				values = append(values, fmt.Sprintf(`[%d,%q]`, at, v))
			}
			_, _ = fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(values, ","))
			return
		}
		at, _ := strconv.ParseInt(q.Get("time"), 10, 64)
		mu.Lock()
		instants = append(instants, at)
		mu.Unlock()
		value := "1"
		if at > now {
			value = "0"
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[0,"` + value + `"]}]}}`))
	}))
	return ts, &instants, &rangeEnd
}

// w8/413: a bandwidth read whose end is after now reads only up to now. It
// answers no zero-valued point for a minute that has not happened, and checks
// source health over the window that has, so healthy sources carry no
// degraded label. A window wholly in the future reads nothing.
func TestBandwidthWindowEndingAfterNowReadsUpToNow(t *testing.T) {
	ts, instants, rangeEnd := futurePromFake(t)
	defer ts.Close()
	src := NewPrometheusRequestSource(ts.URL, ts.Client(), egressquery.NewReader(ts.URL, ts.Client()))
	req := bandwidthReq()
	before := time.Now()
	req.Start, req.End, req.Resolution = before.Add(-5*time.Minute), before.Add(15*time.Minute), time.Minute
	if egressquery.OnHourGrid(req.Start, 60) { // read hour by hour, TestABandwidthChartReadsEachEndedHourOnce's
		req.Start = req.Start.Add(-time.Second)
	}

	series, err := src(context.Background(), req)
	if err != nil || len(series) != 1 {
		t.Fatalf("read: %v %+v", err, series)
	}
	after := time.Now()
	if *rangeEnd < before.Unix() || *rangeEnd > after.Unix() {
		t.Errorf("query_range end = %d, want now (%d..%d)", *rangeEnd, before.Unix(), after.Unix())
	}
	if len(*instants) != 3 {
		t.Fatalf("health instants = %v, want one per source", *instants)
	}
	for _, at := range *instants {
		if at > after.Unix() {
			t.Errorf("health evaluated at %d, after now (%d)", at, after.Unix())
		}
	}
	if got, ok := series[0].Labels[LabelDegradedSources]; ok {
		t.Errorf("healthy sources labeled degraded: %q", got)
	}
	var sum float64
	for _, p := range series[0].Points {
		at, _ := time.Parse(time.RFC3339, p.Timestamp)
		if at.After(after) {
			t.Errorf("point %s is after now", p.Timestamp)
		}
		sum += p.Value
	}
	if want := float64(100 * len(series[0].Points)); sum != want || len(series[0].Points) < 5 {
		t.Errorf("points = %+v, want five or six 100-byte minutes", series[0].Points)
	}

	*instants = nil
	req.Start, req.End = before.Add(time.Hour), before.Add(2*time.Hour)
	if series, err := src(context.Background(), req); err != nil || len(series) != 0 || len(*instants) != 0 {
		t.Fatalf("future window = %+v, %v after %d health reads; want nothing and no query", series, err, len(*instants))
	}
}
