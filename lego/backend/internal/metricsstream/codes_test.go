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

package metricsstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	codesRouter = "tea-a-web-api-example-com-x"
	codesHost   = "api.example.com"
)

// logLine is a request line: stamped at, and in the log from arrives on.
type logLine struct {
	at, arrives time.Time
	host, code  string
	seconds     float64
}

// codesFixture is one web service behind an edge that names codes by the
// request log's labels, its request log, and the totals kept between pushes.
type codesFixture struct {
	now   time.Time
	lines []logLine
	hosts map[string]string // the router of each host

	logDown bool
	limit   int // the most codes a read of each as itself may answer
	reads   []metrics.StreamCodeRead
	latency []metrics.StreamCodeRead

	rows             map[string][]byte
	gets             int
	getDown, putDown bool
	putLost          bool // the row is written, and the answer lost
}

func newCodesFixture(t *testing.T) *codesFixture {
	log.SetOutput(io.Discard) // a push logs each read that fails
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &codesFixture{now: time.Unix(1_800_000_000, 0), hosts: map[string]string{codesHost: codesRouter}, rows: map[string][]byte{}}
}

// exporter is a new exporter over the fixture, as after a restart.
func (f *codesFixture) exporter() *Exporter {
	w := webWorkload(false)
	w.Routers, w.RouterHost = nil, map[string]string{}
	for host, router := range f.hosts {
		w.Routers, w.RouterHost[router] = append(w.Routers, router), host
	}
	return &Exporter{
		Settings: fakeSettings{}, Workloads: fakeWorkloads{w}, Query: f.query,
		RequestLines: f, CodeTotals: f, Metrics: NewExporterMetrics(nil),
		Now: func() time.Time { return f.now },
	}
}

// request records one request, whose line reaches the log after delay.
func (f *codesFixture) request(host, code string, delay time.Duration) {
	f.lines = append(f.lines, logLine{at: f.now, arrives: f.now.Add(delay), host: host, code: code, seconds: 0.25})
}

// query answers as Prometheus does for the edge's counters: a latency quantile
// is NaN for a code with no request in its window.
func (f *codesFixture) query(_ context.Context, q string) ([]Sample, error) {
	latency := strings.Contains(q, "histogram_quantile")
	if !latency && !strings.Contains(q, "traefik_router_requests_total") {
		return []Sample{{Labels: map[string]string{"pod": "web-abc-1"}, Value: 1}}, nil
	}
	counts := map[[2]string]float64{}
	recent := map[[2]string]bool{}
	for _, l := range f.lines {
		key := [2]string{f.hosts[l.host], core.RequestStatusLabel(l.code)}
		if key[0] == "" {
			continue
		}
		counts[key]++
		recent[key] = recent[key] || f.now.Sub(l.at) < metrics.StreamHTTPWindow
	}
	var out []Sample
	for key, n := range counts {
		if latency {
			n = math.NaN()
			if recent[key] {
				n = 0.5
			}
		}
		out = append(out, Sample{Labels: map[string]string{"router": key[0], "code": key[1]}, Value: n})
	}
	return out, nil
}

func (f *codesFixture) read(r metrics.StreamCodeRead) (map[[2]string][]float64, error) {
	if f.logDown {
		return nil, errors.New("loki: status 503")
	}
	got := map[[2]string][]float64{}
	for _, l := range f.lines {
		label := core.RequestStatusLabel(l.code)
		if label == l.code || !slices.Contains(r.Hosts, l.host) || !l.at.After(r.From) || l.at.After(r.To) || l.arrives.After(f.now) {
			continue
		}
		code := l.code
		if r.Own != nil && !slices.Contains(r.Own, code) {
			code = label
		}
		got[[2]string{l.host, code}] = append(got[[2]string{l.host, code}], l.seconds)
	}
	if f.limit > 0 && r.Own == nil && len(got) > f.limit {
		return nil, metrics.ErrTooManyStreamCodes
	}
	return got, nil
}

func (f *codesFixture) Requests(_ context.Context, r metrics.StreamCodeRead) ([]metrics.StreamCodeValue, error) {
	f.reads = append(f.reads, r)
	got, err := f.read(r)
	var out []metrics.StreamCodeValue
	for k, v := range got {
		out = append(out, metrics.StreamCodeValue{Host: k[0], Code: k[1], Value: float64(len(v))})
	}
	return out, err
}

func (f *codesFixture) Latency(_ context.Context, r metrics.StreamCodeRead, _ float64) ([]metrics.StreamCodeValue, error) {
	f.latency = append(f.latency, r)
	got, err := f.read(r)
	var out []metrics.StreamCodeValue
	for k, v := range got {
		out = append(out, metrics.StreamCodeValue{Host: k[0], Code: k[1], Value: slices.Max(v)})
	}
	return out, err
}

func (f *codesFixture) GetMetricsStreamCodes(_ context.Context, workspaceID, serviceID string) (out store.MetricsStreamCodes, err error) {
	f.gets++
	if f.getDown {
		return out, errors.New("database away")
	}
	if row := f.rows[workspaceID+serviceID]; row != nil {
		err = json.Unmarshal(row, &out)
	}
	return out, err
}

func (f *codesFixture) PutMetricsStreamCodes(_ context.Context, workspaceID, serviceID string, in store.MetricsStreamCodes) (bool, error) {
	if f.putDown {
		return false, errors.New("database away")
	}
	var have store.MetricsStreamCodes
	if row := f.rows[workspaceID+serviceID]; row != nil {
		if err := json.Unmarshal(row, &have); err != nil {
			return false, err
		}
	}
	if have.Rev != in.Rev {
		return false, nil
	}
	in.Rev++
	row, err := json.Marshal(in)
	f.rows[workspaceID+serviceID] = row
	if f.putLost {
		err = errors.New("connection lost")
	}
	return true, err
}

// push is one push's HTTP series: the requests by host and code, and the
// latencies by code (the quantiles are one value here).
func (f *codesFixture) push(t *testing.T, e *Exporter) (requests map[string]float64, latency map[string]float64) {
	t.Helper()
	resources, err := e.Collect(context.Background(), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	requests, latency = map[string]float64{}, map[string]float64{}
	for _, r := range resources {
		for _, m := range r.Metrics {
			seen := map[string]bool{}
			for _, p := range m.Points {
				attrs := map[string]string{}
				for _, a := range p.Attrs {
					attrs[a.Key] = a.Value
				}
				key := attrs["host"] + " " + attrs["status_code"]
				switch m.Name {
				case "render.service.http.requests.total":
					requests[key] = p.Value
				case "render.service.http.requests.latency":
					latency[key] = p.Value
				default:
					continue
				}
				if key += attrs["quantile"]; seen[key] {
					t.Fatalf("%s sent %s twice in one push", m.Name, key)
				}
				seen[key] = true
			}
		}
	}
	return requests, latency
}

// TestAStreamNamesEachStatusCodeItself is w6/529: a code the edge's counters
// name by its class is sent as itself, requests and latency alike, as Render's
// reference has it.
func TestAStreamNamesEachStatusCodeItself(t *testing.T) {
	f := newCodesFixture(t)
	f.hosts["www.example.com"] = "tea-a-web-www-example-com-x"
	for _, code := range []string{"200", "404", "406", "406", "418", "520"} {
		f.request(codesHost, code, 0)
	}
	f.request("www.example.com", "406", 0)
	f.now = f.now.Add(time.Minute)
	e := f.exporter()
	requests, latency := f.push(t, e)
	want := map[string]float64{
		codesHost + " 200": 1, codesHost + " 404": 1, codesHost + " 406": 2, codesHost + " 418": 1, codesHost + " 520": 1,
		"www.example.com 406": 1,
	}
	if !maps.Equal(requests, want) {
		t.Errorf("requests = %v, want %v", requests, want)
	}
	if codes := slices.Sorted(maps.Keys(latency)); !slices.Equal(codes, slices.Sorted(maps.Keys(want))) {
		t.Errorf("latencies of %v, want those of %v", codes, want)
	}
	if latency[codesHost+" 406"] != 0.25 {
		t.Errorf("the latency of 406 = %v, want its lines' 0.25", latency[codesHost+" 406"])
	}
	if len(f.latency) != 3 {
		t.Errorf("%d latency reads, want one a quantile", len(f.latency))
	}

	// With no such request in the last minutes there is no latency to read, and
	// the counts stay.
	f.now, f.latency = f.now.Add(time.Hour), nil
	if requests, latency = f.push(t, e); !maps.Equal(requests, want) || len(latency) != 0 || len(f.latency) != 0 {
		t.Errorf("an hour on: requests %v, latencies %v after %d reads", requests, latency, len(f.latency))
	}
}

// A service whose codes the edge names asks nothing of the log or the
// database.
func TestAStreamReadsTheLogOnlyForACodeTheEdgeNamesByClass(t *testing.T) {
	f := newCodesFixture(t)
	for _, code := range []string{"200", "404", "503"} {
		f.request(codesHost, code, 0)
	}
	requests, _ := f.push(t, f.exporter())
	if len(requests) != 3 || len(f.reads) != 0 || len(f.latency) != 0 || f.gets != 0 {
		t.Errorf("%v sent after %d+%d log reads and %d of the totals", requests, len(f.reads), len(f.latency), f.gets)
	}
}

// While the log or the totals cannot be read, a push has every other series
// and neither the codes nor their class. The next one that can has every
// request once.
func TestAStreamLeavesOutCodesItCannotReadAndCatchesUp(t *testing.T) {
	for name, down := range map[string]func(*codesFixture, bool){
		"log":             func(f *codesFixture, v bool) { f.logDown = v },
		"totals":          func(f *codesFixture, v bool) { f.getDown = v },
		"totals on write": func(f *codesFixture, v bool) { f.putDown = v },
	} {
		t.Run(name, func(t *testing.T) {
			f := newCodesFixture(t)
			e := f.exporter()
			e.Metrics = NewExporterMetrics(prometheus.NewRegistry())
			f.request(codesHost, "200", 0)
			f.request(codesHost, "406", 0)
			f.push(t, e)
			down(f, true)
			// Long enough that the lines are past the first read's window too.
			for range 90 {
				f.now = f.now.Add(time.Minute)
				f.request(codesHost, "406", 0)
				requests, _ := f.push(t, e)
				if requests[codesHost+" 200"] != 1 {
					t.Fatalf("the other codes were held back: %v", requests)
				}
				if v, sent := requests[codesHost+" 406"]; sent && name != "totals on write" {
					t.Fatalf("406 = %v while it cannot be read", v)
				}
				if v, sent := requests[codesHost+" 4xx"]; sent {
					t.Fatalf("the class was sent: %v", v)
				}
			}
			if n := testutil.ToFloat64(e.Metrics.failures.WithLabelValues("codes")); n == 0 {
				t.Error("no failure was counted")
			}
			down(f, false)
			if requests, _ := f.push(t, e); requests[codesHost+" 406"] != 91 {
				t.Errorf("406 = %v after it, want all 91", requests[codesHost+" 406"])
			}
		})
	}
}

// Whatever fails and whenever a line arrives, within codeSettleDelay, a code's
// count never goes down, never passes the requests made, and comes to hold
// each of them once.
func TestAStreamsCodeCountsNeverFallAndHoldEachRequestOnce(t *testing.T) {
	for seed := range uint64(24) {
		rng := rand.New(rand.NewPCG(seed, 529))
		f := newCodesFixture(t)
		if seed%4 == 0 {
			f.limit = 25
		}
		codes := []string{"406", "418", "203", "511"}
		for n := range int(seed) * 2 { // past maxOwnCodes for half of the seeds
			codes = append(codes, strconv.Itoa(600+n*7))
		}
		hosts := []string{codesHost, "www.example.com"}
		f.hosts[hosts[1]] = "tea-a-web-www-example-com-x"
		e := f.exporter()
		last := map[string]float64{}
		check := func(minute int) map[string]float64 {
			requests, _ := f.push(t, e)
			for key, v := range requests {
				host, code, _ := strings.Cut(key, " ")
				made := 0.0
				for _, l := range f.lines {
					if l.host == host && (l.code == code || strings.HasSuffix(code, "xx") && core.RequestStatusLabel(l.code) == code) {
						made++
					}
				}
				if v < last[key] || v > made {
					t.Fatalf("seed %d, minute %d: %s = %v after %v, of %v made", seed, minute, key, v, last[key], made)
				}
				last[key] = v
			}
			return requests
		}
		for minute := range 200 {
			for range rng.IntN(4) {
				f.now = f.now.Add(time.Duration(rng.IntN(int(15 * time.Second))))
				f.request(hosts[rng.IntN(2)], codes[rng.IntN(len(codes))], time.Duration(rng.Int64N(int64(codeSettleDelay))))
			}
			f.now = f.now.Add(time.Duration(rng.IntN(int(time.Minute))))
			f.logDown, f.getDown, f.putDown, f.putLost = rng.IntN(5) == 0, rng.IntN(9) == 0, rng.IntN(9) == 0, rng.IntN(9) == 0
			if rng.IntN(20) == 0 {
				e = f.exporter()
			}
			check(minute)
		}
		f.logDown, f.getDown, f.putDown, f.putLost = false, false, false, false
		f.now = f.now.Add(codeSettleDelay)
		sent, own := 0.0, map[string]bool{}
		for key, v := range check(200) {
			sent += v
			own[strings.Fields(key)[1]] = true
		}
		if sent != float64(len(f.lines)) {
			t.Errorf("seed %d: %v requests sent, of %d made", seed, sent, len(f.lines))
		}
		maps.DeleteFunc(own, func(code string, _ bool) bool {
			return strings.HasSuffix(code, "xx") || slices.Contains(registeredCodes, code)
		})
		if len(own) > maxOwnCodes {
			t.Errorf("seed %d: %d unregistered codes sent as themselves", seed, len(own))
		}
	}
}

// A service that answers more unregistered codes than a stream names has the
// first ones as themselves and the others as their class, the same ones after
// a restart, and every registered code as itself.
func TestAStreamNamesABoundedNumberOfCodes(t *testing.T) {
	for _, limit := range []int{0, 30} { // with and without the log refusing the read
		t.Run(fmt.Sprint("log limit ", limit), func(t *testing.T) {
			f := newCodesFixture(t)
			f.limit = limit
			f.request(codesHost, "599", 0)
			f.request(codesHost, "599", 0)
			f.push(t, f.exporter())
			for n := 600; n < 650; n++ {
				f.request(codesHost, strconv.Itoa(n), 0)
			}
			f.now = f.now.Add(time.Minute)
			first, _ := f.push(t, f.exporter())
			if first[codesHost+" 599"] != 2 {
				t.Errorf("a code named before = %v, want 2: %v", first[codesHost+" 599"], first)
			}
			named := maxOwnCodes
			if limit > 0 {
				named = 1
			}
			if len(first) != named+1 || first[codesHost+" 6xx"] != float64(50-(named-1)) {
				t.Errorf("%d series, the class at %v: %v", len(first), first[codesHost+" 6xx"], first)
			}

			f.now, f.limit = f.now.Add(2*time.Hour), 0
			f.request(codesHost, "431", 0)
			f.request(codesHost, "777", 0)
			later, _ := f.push(t, f.exporter())
			first[codesHost+" 431"], first[codesHost+" 7xx"] = 1, 1
			if !maps.Equal(first, later) {
				t.Errorf("after a restart = %v, want %v", later, first)
			}
		})
	}
}

// Lines that waited for longer than one read takes are counted in several, and
// each read's progress is kept.
func TestAStreamCountsALongGapInParts(t *testing.T) {
	f := newCodesFixture(t)
	f.request(codesHost, "406", 0)
	f.push(t, f.exporter())
	for range 40 {
		f.now = f.now.Add(time.Hour)
		f.request(codesHost, "406", 0)
	}
	f.reads = nil
	if requests, _ := f.push(t, f.exporter()); requests[codesHost+" 406"] != 41 {
		t.Errorf("406 = %v, want 41", requests[codesHost+" 406"])
	}
	for i, r := range f.reads {
		if r.To.Sub(r.From) > codeMaxWindow || i > 0 && !r.From.Equal(f.reads[i-1].To) {
			t.Errorf("read %d takes (%s, %s]", i, r.From, r.To)
		}
	}
	if len(f.reads) < 20 {
		t.Errorf("%d reads of 40 hours", len(f.reads))
	}
}

// An unlisted code that an earlier build of the edge names itself is not
// counted beside its lines.
func TestAStreamCountsACodeFromOneSource(t *testing.T) {
	f := newCodesFixture(t)
	f.request(codesHost, "406", 0)
	e := f.exporter()
	e.Query = func(ctx context.Context, q string) ([]Sample, error) {
		out, err := f.query(ctx, q)
		if strings.Contains(q, "traefik_router_requests_total") {
			out = append(out, Sample{Labels: map[string]string{"router": codesRouter, "code": "406"}, Value: 7},
				Sample{Labels: map[string]string{"router": codesRouter, "code": "13"}, Value: 3}) // a gRPC status
		}
		return out, err
	}
	if requests, _ := f.push(t, e); !maps.Equal(requests, map[string]float64{codesHost + " 406": 1, codesHost + " 13": 3}) {
		t.Errorf("requests = %v", requests)
	}
}

// A host the service no longer serves leaves the stream and the totals.
func TestAStreamForgetsTheCodesOfARemovedHost(t *testing.T) {
	f := newCodesFixture(t)
	f.hosts["old.example.com"] = "tea-a-web-old-example-com-x"
	f.request(codesHost, "406", 0)
	f.request("old.example.com", "406", 0)
	f.now = f.now.Add(time.Minute)
	f.push(t, f.exporter())
	delete(f.hosts, "old.example.com")
	f.now = f.now.Add(time.Hour)
	if requests, _ := f.push(t, f.exporter()); !maps.Equal(requests, map[string]float64{codesHost + " 406": 1}) {
		t.Errorf("requests = %v", requests)
	}
	if row := string(f.rows["tea-asrv-1"]); strings.Contains(row, "old.example.com") {
		t.Errorf("the totals keep it: %s", row)
	}
}
