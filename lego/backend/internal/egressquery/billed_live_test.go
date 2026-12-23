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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestBilledAgainstIncreaseOnRecordedHours replays the billing rule against
// Increase on every whole hour a live Prometheus still holds, read-only, for
// every source with NewSeriesFromZero (w6/m455 t003 for Traefik, w6/133 for
// the WebSocket plugin and the datastore proxies: the comparison the user
// asked for before billing switches). It reads each source's whole fleet as
// one source, so every series is compared. It fails unless, in every hour,
// Billed minus Increase is exactly the new series' last values minus their
// own increase(): the two differ only on the series newSeries selects.
//
// It also reports two things for the record. A new series that was present
// earlier in retention is checked against the value it left with, and against
// the request count it left with where the source has one: a series that
// carried its old counter on could only come back at or above both, so a
// lower value or a lower request count shows it restarted from zero, and so
// do more bytes for the same requests where every byte belongs to a finished
// request. And it sums what the guard kept out: series missing at the hour's
// start whose target was not scraped then, which a rule without the guard
// would have counted from zero.
//
// Run it with a port-forward to the production Prometheus:
//
//	BEX_TEST_EGRESS_PROM_URL=http://127.0.0.1:19090 go test ./internal/egressquery -run OnRecordedHours -v -timeout 60m
func TestBilledAgainstIncreaseOnRecordedHours(t *testing.T) {
	base := os.Getenv("BEX_TEST_EGRESS_PROM_URL")
	if base == "" {
		t.Skip("set BEX_TEST_EGRESS_PROM_URL to replay the egress billing rule on a live Prometheus's recorded hours")
	}
	// fleet reads a source's every series: id is the label that names its
	// resource; requests, when set, is a counter with the same labels and
	// lifetime that counts the resource's requests; requestBound says every
	// byte is counted with a finished request.
	fleet := map[Source]struct {
		matchers, id, requests string
		requestBound           bool
	}{
		HTTP:      {`router=~".+"`, "router", "traefik_router_requests_total", true},
		WebSocket: {`app_id=~".+"`, "app_id", "bex_http_request_starts_total", false},
		Postgres:  {`resource_id=~".+",resource_kind="postgres"`, "resource_id", "", false},
		KeyValue:  {`resource_id=~".+",resource_kind="key_value"`, "resource_id", "", false},
	}
	specs := append(App("fleet", []string{"fleet"}, true), Datastore("fleet", "postgres", true)...)
	specs = append(specs, Datastore("fleet", "key_value", true)...)
	for _, spec := range specs {
		if !spec.NewSeriesFromZero {
			continue
		}
		f, ok := fleet[spec.Source]
		if !ok {
			t.Fatalf("%s counts new series from zero but has no fleet-wide replay", spec.Source)
		}
		spec.Matchers = f.matchers
		t.Run(string(spec.Source), func(t *testing.T) {
			replayRecordedHours(t, base, spec, f.id, f.requests, f.requestBound)
		})
	}
}

func replayRecordedHours(t *testing.T, base string, spec Spec, id, requests string, requestBound bool) {
	series := fmt.Sprintf("%s{%s}", spec.Counter, spec.Matchers)
	now := time.Now().UTC()
	lowest := mustInstant(t, base, "min(prometheus_tsdb_lowest_timestamp_seconds)", now)
	retention := time.Unix(int64(lowest), 0).UTC()
	from := retention.Truncate(time.Hour).Add(2 * time.Hour) // the first hour whose guard is inside retention
	var hours, healthy, freshCount, returned, restarted, guarded int
	var oldTotal, newTotal, oldHealthy, newHealthy, firstTotal, untold, guardedBytes float64
	for end := from; !end.After(now.Truncate(time.Hour)); end = end.Add(time.Hour) {
		at := end.Format(time.RFC3339)
		oldBytes := mustInstant(t, base, Increase(spec, 3600), end)
		newBytes := mustInstant(t, base, Billed(spec, 3600), end)
		fresh := liveVector(t, base, newSeries(spec, 3600), end)
		freshIncrease := mustInstant(t, base, fmt.Sprintf("sum(increase(%s[3600s]) and %s) or vector(0)", series, newSeries(spec, 3600)), end)
		var freshLast float64
		for _, s := range fresh {
			freshLast += s.value
		}
		if got, want := newBytes-oldBytes, freshLast-freshIncrease; math.Abs(got-want) > 1e-6*math.Max(1, math.Abs(newBytes)) {
			t.Errorf("%s: Billed-Increase = %.0f, but the new series account for %.0f", at, got, want)
		}
		hours++
		ok := mustInstant(t, base, Health(spec, 3600), end) == 1
		if ok {
			healthy++
			oldHealthy += oldBytes
			newHealthy += newBytes
		}
		kept := liveVector(t, base, fmt.Sprintf("(last_over_time(%[1]s[3600s]) unless last_over_time(%[1]s[%[2]ds] offset 3600s)) unless %[3]s", series, newSeriesGuard, newSeries(spec, 3600)), end)
		var keptBytes float64
		for _, s := range kept {
			keptBytes += s.value
		}
		if len(kept) > 0 {
			t.Logf("%s: the guard kept %d series (%.0f bytes) on increase(); the health gate passes the hour: %t", at, len(kept), keptBytes, ok)
		}
		guarded += len(kept)
		guardedBytes += keptBytes
		freshCount += len(fresh)
		oldTotal += oldBytes
		newTotal += newBytes
		if len(fresh) == 0 {
			continue
		}
		// first: each new series' earliest value in the hour (a new series
		// with no reset in its first hour starts at its minimum); prior: its
		// last value anywhere earlier in retention.
		ids := map[string]bool{}
		for _, s := range fresh {
			ids[regexp.QuoteMeta(s.metric[id])] = true
		}
		names := make([]string, 0, len(ids))
		for r := range ids {
			names = append(names, r)
		}
		sort.Strings(names)
		matcher := fmt.Sprintf("{%s=~%q}", id, "^("+strings.Join(names, "|")+")$")
		before := end.Add(-time.Hour - newSeriesGuard*time.Second)
		span := int64(before.Sub(retention) / time.Second)
		read := func(metric, fn string, window int64, when time.Time) map[string]float64 {
			out := map[string]float64{}
			if window > 0 && metric != "" {
				for _, s := range liveVector(t, base, fmt.Sprintf("%s(%s%s[%ds])", fn, metric, matcher, window), when) {
					out[s.key()] = s.value
				}
			}
			return out
		}
		first, prior := read(spec.Counter, "min_over_time", 3600, end), read(spec.Counter, "last_over_time", span, before)
		firstReqs, priorReqs := read(requests, "min_over_time", 3600, end), read(requests, "last_over_time", span, before)
		for _, s := range fresh {
			k := s.key()
			firstTotal += first[k]
			p, seen := prior[k]
			if !seen {
				continue
			}
			returned++
			b, r, pr := first[k], firstReqs[k], priorReqs[k]
			if b < p || r < pr || (requestBound && b > p && r == pr) {
				restarted++
				continue
			}
			untold += p
			t.Logf("%s: %s came back at %.0f bytes / %.0f requests after leaving at %.0f / %.0f; the values cannot tell", at, k, b, r, p, pr)
		}
		t.Logf("%s old %.0f new %.0f (+%.0f): %d new series", at, oldBytes, newBytes, newBytes-oldBytes, len(fresh))
	}
	t.Logf("%s: %d hours ending %s..%s: old %.0f new %.0f bytes (+%.0f, +%.4f%%); %d new series, first scraped at %.0f bytes in total",
		spec.Source, hours, from.Format(time.RFC3339), now.Truncate(time.Hour).Format(time.RFC3339), oldTotal, newTotal, newTotal-oldTotal,
		100*(newTotal-oldTotal)/math.Max(oldTotal, 1), freshCount, firstTotal)
	t.Logf("%s: the %d hours the health gate passes (the hours the meter bills): old %.0f new %.0f bytes (+%.0f)",
		spec.Source, healthy, oldHealthy, newHealthy, newHealthy-oldHealthy)
	t.Logf("%s: %d of the new series were present earlier in retention: %d show a restart from zero, the values of the rest cannot tell (%.0f bytes at most)",
		spec.Source, returned, restarted, untold)
	t.Logf("%s: the guard kept %d series missing at an hour's start with no scrape of their target on increase(): %.0f bytes a rule without it would have counted from zero",
		spec.Source, guarded, guardedBytes)
}

// TestTargetHealthOnRecordedHours replays the SNI sources' per-pod health
// (targetHealth, w6/155) on every whole hour a live Prometheus still holds,
// read-only, each source's whole fleet read as one store. It logs every hour
// the rule fails, with each failing pod and the terms it meets, and the hours
// it passes. It fails if a pod the rule calls new had a process sample in
// the hour before: that pod was a restart, whose earlier process may have
// counted bytes no scrape read.
//
// Run it with a port-forward to the production Prometheus:
//
//	BEX_TEST_EGRESS_PROM_URL=http://127.0.0.1:19090 go test ./internal/egressquery -run TargetHealthOnRecordedHours -v -timeout 60m
func TestTargetHealthOnRecordedHours(t *testing.T) {
	base := os.Getenv("BEX_TEST_EGRESS_PROM_URL")
	if base == "" {
		t.Skip("set BEX_TEST_EGRESS_PROM_URL to replay the SNI sources' per-pod health on a live Prometheus's recorded hours")
	}
	specs := append(Datastore("fleet", "postgres", true), Datastore("fleet", "key_value", true)...)
	for _, spec := range specs {
		spec.Matchers = fmt.Sprintf(`resource_id=~".+",resource_kind=%q`, map[Source]string{Postgres: "postgres", KeyValue: "key_value"}[spec.Source])
		t.Run(string(spec.Source), func(t *testing.T) {
			terms := newTargetTerms(spec, 3600, 192)
			named := []struct{ name, expr string }{
				{"healthy", terms.healthy}, {"old", terms.old}, {"born", terms.born}, {"full", terms.full},
				{"covered", terms.covered}, {"alive", terms.alive}, {"drained", terms.drained},
			}
			now := time.Now().UTC()
			lowest := mustInstant(t, base, "min(prometheus_tsdb_lowest_timestamp_seconds)", now)
			from := time.Unix(int64(lowest), 0).UTC().Truncate(time.Hour).Add(2 * time.Hour)
			var hours, healthy int
			for end := from; !end.After(now.Truncate(time.Hour)); end = end.Add(time.Hour) {
				hours++
				at := end.Format(time.RFC3339)
				for _, s := range liveVector(t, base, fmt.Sprintf("%s and on(pod) count_over_time(%s[3600s] offset 3600s)", terms.born, spec.ProcessMetric), end) {
					t.Errorf("%s: %s is new to the rule, but its pod had a process in the hour before", at, s.metric["pod"])
				}
				if mustInstant(t, base, Health(spec, 3600), end) == 1 {
					healthy++
					continue
				}
				met := map[string][]string{}
				for _, term := range named {
					for _, s := range liveVector(t, base, term.expr, end) {
						met[s.metric["pod"]] = append(met[s.metric["pod"]], term.name)
					}
				}
				for _, s := range liveVector(t, base, fmt.Sprintf("%s unless on(instance, pod) %s", terms.targets, terms.good()), end) {
					t.Logf("%s: %s fails, meeting only %v", at, s.metric["pod"], met[s.metric["pod"]])
				}
				if resets := mustInstant(t, base, fmt.Sprintf("sum(resets(%s{%s}[3600s])) or vector(0)", spec.Counter, spec.Matchers), end); resets > 0 {
					t.Logf("%s: the counter reset %.0f times", at, resets)
				}
			}
			t.Logf("%s: %d hours ending %s..%s, %d pass the per-pod health", spec.Source, hours, from.Format(time.RFC3339), now.Truncate(time.Hour).Format(time.RFC3339), healthy)
		})
	}
}

// TestReaderOnRecordedHours reads services' months, weeks and 30-day charts
// from a live Prometheus, read-only, both ways at one instant: in one query per
// figure over the whole window, as bex-api did before w27/m1134, and through a
// Reader. It fails when the bytes or a source's health differ, and logs how
// long each took: the queries one after another, a Reader's first read, its
// second, and the first of a Reader that starts empty over the hours the other
// stored, as after a rollout (w27/008). Beside each of the Readers' it logs
// Prometheus's own time for the slowest source, which a read waits for. A window that starts before the history is unhealthy either way for
// want of samples, so two more lie inside it: the last day, and all of it.
//
// Name each service with its Traefik routers, and a past instant for the
// figures to be of (the default is a minute ago; at a later one the hour in
// progress grows between the reads). Run it with a port-forward to the
// production Prometheus:
//
//	BEX_TEST_EGRESS_PROM_URL=http://127.0.0.1:19090 BEX_TEST_EGRESS_APPS='srv-a=router1,router2 srv-b=router3' \
//	  BEX_TEST_EGRESS_AT=2026-12-20T10:20:00Z go test ./internal/egressquery -run ReaderOnRecordedHours -v -timeout 60m
func TestReaderOnRecordedHours(t *testing.T) {
	base, at, history, apps := recordedApps(t)
	hour := at.Truncate(time.Hour)
	for id, specs := range apps {
		for _, window := range []struct {
			name  string
			since time.Time
		}{
			{"month to date", time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)},
			{"7 days", at.Add(-7 * 24 * time.Hour)},
			{"30 days", at.Add(-30 * 24 * time.Hour)},
			{"last day", at.Add(-24 * time.Hour)},
			{"all of the history", history},
		} {
			t.Run(id+"/"+window.name, func(t *testing.T) {
				since := window.since
				reader, restarted := NewReader(base, nil), NewReader(base, nil)
				reader.Store = newMemoryHours()
				restarted.Store = reader.Store
				reads := []struct {
					name    string
					reader  *Reader
					took    time.Duration
					slowest execTime
				}{{name: "first read", reader: reader}, {name: "second read", reader: reader}, {name: "first read after a rollout", reader: restarted}}
				var whole time.Duration
				timed := func(took *time.Duration, read func()) {
					began := time.Now()
					read()
					*took += time.Since(began)
				}
				for _, spec := range specs {
					var wantBytes, bytes float64
					var want, healthy bool
					var err error
					timed(&whole, func() {
						want = mustInstant(t, base, Health(spec, int64(at.Sub(since)/time.Second)), at) >= 1
						wantBytes = mustInstant(t, base, endedHoursSubquery(spec, int64(hour.Sub(since.Truncate(time.Hour))/time.Hour)), hour)
						if current := int64(at.Sub(hour) / time.Second); current > 0 {
							wantBytes += mustInstant(t, base, ExactDelta(spec, current), at)
						}
					})
					for i := range reads {
						read, prom := &reads[i], &execTime{}
						read.reader.hc = &http.Client{Transport: prom}
						timed(&read.took, func() { bytes, healthy, err = read.reader.MonthToDate(context.Background(), spec, since, at) })
						if err != nil {
							t.Fatal(err)
						}
						if math.Abs(bytes-wantBytes) >= 0.5 || healthy != want {
							t.Errorf("%s, %s: %.0f bytes, healthy %t, want %.0f and %t", read.name, spec.Source, bytes, healthy, wantBytes, want)
						}
						if prom.total >= read.slowest.total {
							read.slowest = *prom
						}
					}
					t.Logf("%s: %.0f bytes, healthy %t", spec.Source, bytes, healthy)
				}
				t.Logf("three sources in turn: whole-window queries %s", whole)
				for _, read := range reads {
					t.Logf("%s: %s, slowest source %s of Prometheus's time in %d queries", read.name, read.took, read.slowest.total, read.slowest.queries)
				}
			})
		}
	}
}

// recordedApps is what the TestXOnRecordedHours that read services were asked
// for: the live Prometheus, the instant, where its history starts, and each
// service's sources.
func recordedApps(t *testing.T) (base string, at, history time.Time, apps map[string][]Spec) {
	t.Helper()
	base = os.Getenv("BEX_TEST_EGRESS_PROM_URL")
	named := strings.Fields(os.Getenv("BEX_TEST_EGRESS_APPS"))
	if base == "" || len(named) == 0 {
		t.Skip("set BEX_TEST_EGRESS_PROM_URL and BEX_TEST_EGRESS_APPS to compare a Reader with whole-window reads on a live Prometheus")
	}
	at = time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	if fixed := os.Getenv("BEX_TEST_EGRESS_AT"); fixed != "" {
		var err error
		if at, err = time.Parse(time.RFC3339, fixed); err != nil {
			t.Fatal(err)
		}
	}
	history = time.Unix(int64(mustInstant(t, base, "min(prometheus_tsdb_lowest_timestamp_seconds)", at)), 0).UTC()
	apps = map[string][]Spec{}
	for _, app := range named {
		id, routers, _ := strings.Cut(app, "=")
		apps[id] = App(id, strings.Split(routers, ","), true)
	}
	return base, at, history, apps
}

// execTime adds up Prometheus's own time for the queries sent through it,
// which leaves out the port-forward's.
type execTime struct {
	total   time.Duration
	queries int
}

func (e *execTime) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	params := r.URL.Query()
	params.Set("stats", "true")
	r.URL.RawQuery = params.Encode()
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Data struct {
			Stats struct {
				Timings struct {
					ExecTotalTime float64 `json:"execTotalTime"`
				} `json:"timings"`
			} `json:"stats"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, err
	}
	e.total += time.Duration(answer.Data.Stats.Timings.ExecTotalTime * float64(time.Second))
	e.queries++
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

// TestChartOnRecordedHours reads services' bandwidth charts from a live
// Prometheus, read-only, both ways at one instant: in one range query over the
// whole window, as bex-api did before w27/004, and through a Reader, source by
// source. It fails when any point differs. It logs Prometheus's own time for
// each: the whole-window query, and the slowest source's health and bytes, which
// a read waits for, on a Reader's first read, on its second, and on a poll of
// the dashboard's chart, which ends with the last ended hour.
//
// Run it as TestReaderOnRecordedHours, with -run ChartOnRecordedHours.
func TestChartOnRecordedHours(t *testing.T) {
	base, at, history, apps := recordedApps(t)
	for id, specs := range apps {
		for _, window := range []struct {
			name string
			from time.Time
			step int64
		}{
			// Where a 30-day plan's floor starts it, at a step inside an hour.
			{"30 days", at.Add(-30*24*time.Hour - time.Second).Truncate(4 * time.Minute).Add(4 * time.Minute), 240},
			{"all of the history", history.Truncate(time.Hour), 60},
			{"last day", at.Add(-24 * time.Hour).Truncate(time.Hour), 60},
		} {
			t.Run(id+"/"+window.name, func(t *testing.T) {
				from := window.from
				before := &execTime{}
				whole, err := fetchMatrix(context.Background(), &http.Client{Transport: before}, base, "query_range", url.Values{
					"query": {SumIncreases(specs, window.step)}, "step": {strconv.FormatInt(window.step, 10)},
					"start": {strconv.FormatInt(from.Unix(), 10)}, "end": {strconv.FormatInt(at.Unix(), 10)},
				})
				if err != nil || len(whole) != 1 {
					t.Fatalf("the whole-window query answered %d series, %v", len(whole), err)
				}
				t.Logf("whole-window query: %s", before.total)
				reader := NewReader(base, nil)
				for _, read := range []struct {
					name string
					end  time.Time
				}{{"first read", at}, {"second read", at}, {"dashboard's poll", at.Truncate(time.Hour)}} {
					var slowest execTime
					got := make([]float64, (read.end.Unix()-from.Unix())/window.step+1)
					for _, spec := range specs {
						took := &execTime{}
						reader.hc = &http.Client{Transport: took}
						if _, err := reader.Healthy(context.Background(), spec, read.end.Sub(from), read.end); err != nil {
							t.Fatal(err)
						}
						sent, err := reader.Increases(context.Background(), spec, from, read.end, window.step)
						if err != nil {
							t.Fatal(err)
						}
						for i, v := range sent {
							got[i] += v
						}
						if took.total >= slowest.total {
							slowest = *took
						}
					}
					differ := 0
					for i, v := range got {
						if want := whole[0].samples[i]; v != want.Value || int64(want.Time) != from.Unix()+int64(i)*window.step {
							differ++
						}
					}
					if differ > 0 {
						t.Errorf("%s: %d of %d points differ", read.name, differ, len(got))
					}
					t.Logf("%s: %d points, slowest source %s in %d queries", read.name, len(got), slowest.total, slowest.queries)
				}
			})
		}
	}
}

type liveSample struct {
	metric map[string]string
	value  float64
}

// key identifies a series by its labels without the metric name, the way
// PromQL matches binary operands.
func (s liveSample) key() string {
	names := make([]string, 0, len(s.metric))
	for name := range s.metric {
		if name != "__name__" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s=%q", name, s.metric[name])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func mustInstant(t *testing.T, base, query string, at time.Time) float64 {
	t.Helper()
	v, err := Instant(context.Background(), nil, base, query, at)
	if err != nil {
		t.Fatalf("%s at %s: %v", query, at.Format(time.RFC3339), err)
	}
	return v
}

func liveVector(t *testing.T, base, query string, at time.Time) []liveSample {
	t.Helper()
	u := fmt.Sprintf("%s/api/v1/query?%s", strings.TrimRight(base, "/"), url.Values{
		"query": {query}, "time": {strconv.FormatInt(at.Unix(), 10)},
	}.Encode())
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]any            `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Status != "success" {
		t.Fatalf("%s: status %q, %v", query, body.Status, err)
	}
	out := make([]liveSample, 0, len(body.Data.Result))
	for _, r := range body.Data.Result {
		raw, _ := r.Value[1].(string)
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			t.Fatalf("%s: value %q: %v", query, raw, err)
		}
		out = append(out, liveSample{metric: r.Metric, value: v})
	}
	return out
}
