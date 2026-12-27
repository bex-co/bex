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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// promtoolServer is a Prometheus that holds the given input series, scraped
// every 15 s from the Unix epoch, and evaluates every query in Prometheus's
// own engine: promtool's unit tests print what an expression answered when it
// is not what they expect, and these expect what nothing answers.
type promtoolServer struct {
	*httptest.Server
	promtool, dir, series string

	mu sync.Mutex // one promtool run at a time writes the query file
}

// evaluation is one query at one instant, in Unix seconds.
type evaluation struct {
	query string
	at    int64
}

func newPromtoolServer(t *testing.T, series map[string]string) *promtoolServer {
	t.Helper()
	promtool, err := exec.LookPath("promtool")
	if err != nil {
		testenv.Skip(t, "promtool not on PATH")
	}
	var b strings.Builder
	for _, selector := range slices.Sorted(maps.Keys(series)) {
		fmt.Fprintf(&b, "      - series: '%s'\n        values: '%s'\n", selector, series[selector])
	}
	p := &promtoolServer{promtool: promtool, dir: t.TempDir(), series: b.String()}
	p.Server = httptest.NewServer(p)
	t.Cleanup(p.Close)
	return p
}

func (p *promtoolServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	number := func(name string) int64 {
		n, _ := strconv.ParseInt(params.Get(name), 10, 64)
		return n
	}
	kind, instants := "vector", []int64{number("time")}
	if strings.HasSuffix(r.URL.Path, "/query_range") {
		kind, instants = "matrix", nil
		for at := number("start"); at <= number("end"); at += number("step") {
			instants = append(instants, at)
		}
	}
	evaluations := make([]evaluation, len(instants))
	for i, at := range instants {
		evaluations[i] = evaluation{params.Get("query"), at}
	}
	answers, err := p.evaluate(evaluations...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type series struct {
		Metric map[string]string `json:"metric"`
		Value  []any             `json:"value,omitempty"`
		Values [][]any           `json:"values,omitempty"`
	}
	result, byLabels := []*series{}, map[string]*series{}
	for i, at := range instants {
		for _, sample := range answers[i] {
			key := fmt.Sprint(sample.metric)
			s := byLabels[key]
			if s == nil {
				s = &series{Metric: sample.metric}
				byLabels[key] = s
				result = append(result, s)
			}
			point := []any{at, strconv.FormatFloat(sample.value, 'g', -1, 64)}
			if kind == "vector" {
				s.Value = point
			} else {
				s.Values = append(s.Values, point)
			}
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": kind, "result": result}})
}

var (
	promtoolAnswer = regexp.MustCompile(`(?m)^\s+got: ?(.*)$`)
	promtoolSample = regexp.MustCompile(`\{([^{}]*)\} (\S+?)(?:, |$)`)
	promtoolLabel  = regexp.MustCompile(`(\w+)="([^"]*)"`)
)

// evaluate returns each evaluation's answer, from one promtool run.
func (p *promtoolServer) evaluate(evaluations ...evaluation) ([][]liveSample, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "rule_files: []\nevaluation_interval: 15s\ntests:\n  - interval: 15s\n    input_series:\n%s    promql_expr_test:\n", p.series)
	for _, e := range evaluations {
		fmt.Fprintf(&b, "      - expr: '%s'\n        eval_time: %ds\n        exp_samples: [{labels: no_query_answers_this, value: 1}]\n", e.query, e.at)
	}
	// promtool loads samples up to its last evaluation, and a query may read
	// past its own instant.
	fmt.Fprintf(&b, "      - expr: vector(1)\n        eval_time: %ds\n        exp_samples: [{labels: '{}', value: 1}]\n", 15*(replaySteps-1))
	path := filepath.Join(p.dir, "query.yml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return nil, err
	}
	out, _ := exec.Command(p.promtool, "test", "rules", path).CombinedOutput()
	got := promtoolAnswer.FindAllStringSubmatch(string(out), -1)
	if len(got) != len(evaluations) {
		return nil, fmt.Errorf("promtool answered %d of %d evaluations of %v: %s", len(got), len(evaluations), evaluations, out)
	}
	answers := make([][]liveSample, len(evaluations))
	for i, line := range got {
		for _, m := range promtoolSample.FindAllStringSubmatch(line[1], -1) {
			sample := liveSample{metric: map[string]string{}}
			for _, label := range promtoolLabel.FindAllStringSubmatch(m[1], -1) {
				sample.metric[label[1]] = label[2]
			}
			var err error
			if sample.value, err = strconv.ParseFloat(m[2], 64); err != nil {
				return nil, fmt.Errorf("promtool sample %q: %w", m[0], err)
			}
			answers[i] = append(answers[i], sample)
		}
		if line[1] != "nil" && len(answers[i]) == 0 {
			return nil, fmt.Errorf("promtool answer %q", line[1])
		}
	}
	return answers, nil
}

// sum adds up an answer's values, as Instant does.
func sum(answer []liveSample) (total float64) {
	for _, sample := range answer {
		total += sample.value
	}
	return total
}

// fleet is one source's targets as Prometheus scraped them over replayHours,
// each value by its 15 s step; nil or "" is no sample.
type fleet struct {
	up, health, start, loss, bytes map[string]func(step int) string // by instance
}

const (
	replayHours = 5
	replaySteps = replayHours*240 + 1
	// minute is a step count.
	minute = 4
)

func hourStep(h float64) int { return int(h * 240) }

func reads(v int) func(int) string { return func(int) string { return strconv.Itoa(v) } }

// replayFleet is two healthy targets whose processes started long before, with
// a counter that rises by 100 a scrape on each. A third holds no counter.
func replayFleet() fleet {
	f := fleet{up: map[string]func(int) string{}, health: map[string]func(int) string{}, start: map[string]func(int) string{},
		loss: map[string]func(int) string{}, bytes: map[string]func(int) string{}}
	for _, instance := range []string{"a", "b", "idle"} {
		f.up[instance], f.health[instance], f.start[instance], f.loss[instance] = reads(1), reads(1), reads(0), reads(0)
		if instance != "idle" {
			f.bytes[instance] = func(i int) string { return strconv.Itoa(100 * i) }
		}
	}
	return f
}

func (f fleet) series(spec Spec) map[string]string {
	out := map[string]string{}
	add := func(metric, labels string, values map[string]func(int) string) {
		name, own, _ := strings.Cut(strings.TrimSuffix(metric, "}"), "{")
		for instance, value := range values {
			points := make([]string, replaySteps)
			for i := range points {
				if points[i] = value(i); points[i] == "" {
					points[i] = "_"
				}
			}
			target, pod, _ := strings.Cut(instance, "/")
			parts := []string{fmt.Sprintf("instance=%q", target), fmt.Sprintf("pod=%q", "pod-"+target+pod)}
			for _, l := range []string{own, labels} {
				if l != "" {
					parts = append(parts, l)
				}
			}
			out[name+"{"+strings.Join(parts, ",")+"}"] = strings.Join(points, " ")
		}
	}
	job := fmt.Sprintf("job=%q", spec.Job)
	add("up", job, f.up)
	if spec.HealthMetric != "" {
		add(spec.HealthMetric, job, f.health)
	}
	switch spec.Source {
	case HTTP:
		add(strings.TrimSuffix(spec.ProcessMetric, "}"), "", f.start)
	case WebSocket:
		add(spec.ProcessMetric, job, f.start)
	default:
		add(directLossTime, job, f.loss)
	}
	counter := job + `,app_id="srv-one"`
	if spec.Source == HTTP {
		counter = job + `,router="r@kubernetes",code="200"`
	}
	add(spec.Counter, counter, f.bytes)
	return out
}

// ended is the read of whole ended hours the per-hour one replaced.
func endedHoursSubquery(spec Spec, hours int64) string {
	return fmt.Sprintf(`(sum_over_time((%s)[%ds:3600s]) or vector(0))`, Billed(spec, 3600), hours*3600)
}

// A window judged from its pieces has the verdict Health gives over the whole
// of it, and the month's bytes are those of one subquery over its ended hours
// plus the delta of the hour in progress, in Prometheus's own engine.
func TestReaderMatchesTheWholeWindowOnPrometheus(t *testing.T) {
	t.Parallel()
	app := App("srv-one", []string{"r@kubernetes"}, true)
	http, webSocket, direct := app[0], app[1], app[2]
	// fleetWide is the WebSocket source as it was judged before w37/064, as
	// one fleet with no drained gauge: what a source without one is judged by.
	fleetWide := webSocket
	fleetWide.DrainedMetric = ""
	// restartsAt is a counter that starts again from zero at step `at`, absent
	// for the `gone` steps before it.
	restartsAt := func(at, gone int) func(int) string {
		return func(i int) string {
			switch {
			case i < at-gone:
				return strconv.Itoa(100 * i)
			case i < at:
				return ""
			default:
				return strconv.Itoa(3 * (i - at))
			}
		}
	}
	except := func(value func(int) string, from, to int, v string) func(int) string {
		return func(i int) string {
			if i >= from && i < to {
				return v
			}
			return value(i)
		}
	}
	// A fleet's source has every term of Health's, its health gauge's
	// included. The HTTP and WebSocket sources are judged one pod at a time,
	// hour by hour, so a counter's reset across an hour boundary that no
	// process start shows is the fleet's case alone.
	most := []Spec{fleetWide, direct}
	all := []Spec{http, webSocket, direct}
	healthy, degraded := [3]bool{true, true, true}, [3]bool{} // by window
	cases := []struct {
		name    string
		sources []Spec
		change  func(f fleet)
		want    [3]bool
	}{
		{"nothing happened", all, func(fleet) {}, healthy},
		{"a counter reset inside an hour", all, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(2.5), 0) }, degraded},
		{"a counter reset on the first scrape of an hour", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(3)+1, 0) }, degraded},
		{"a counter reset on the hour", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(3), 0) }, degraded},
		{"a counter reset across the first hour boundary in the window, or its start", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(1)+1, 0) }, [3]bool{true, false, false}},
		{"a counter reset across the last hour boundary", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(4)+1, 0) }, degraded},
		{"a counter gone for four minutes around an hour boundary came back lower", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(3)+2*minute, 4*minute) }, degraded},
		{"a counter reset just before the window", most, func(f fleet) { f.bytes["a"] = restartsAt(hourStep(0.5)-minute, 0) }, healthy},
		{"a counter that first appeared inside the window", most, func(f fleet) {
			f.bytes["a"] = func(i int) string {
				if i < hourStep(2.2) {
					return ""
				}
				return strconv.Itoa(5000 + i)
			}
		}, healthy},
		{"one failed scrape, which only the direct source's saved counters survive", []Spec{http, webSocket}, func(f fleet) {
			for _, m := range []map[string]func(int) string{f.health, f.start, f.bytes} {
				m["a"] = except(m["a"], hourStep(2), hourStep(2)+1, "")
			}
			f.up["a"] = except(f.up["a"], hourStep(2), hourStep(2)+1, "0")
		}, degraded},
		{"one missed scrape of a direct meter", []Spec{direct}, func(f fleet) {
			f.health["a"] = except(f.health["a"], hourStep(2), hourStep(2)+1, "")
			f.bytes["a"] = except(f.bytes["a"], hourStep(2), hourStep(2)+1, "")
			f.up["a"] = except(f.up["a"], hourStep(2), hourStep(2)+1, "0")
		}, healthy},
		{"half an hour of one target's scrapes missing, still over 80% of the window's", most, func(f fleet) {
			for _, m := range []map[string]func(int) string{f.up, f.health, f.start, f.bytes} {
				m["a"] = except(m["a"], hourStep(2.25), hourStep(2.75), "")
			}
		}, healthy},
		{"an hour and a quarter of one target's scrapes missing", most, func(f fleet) {
			for _, m := range []map[string]func(int) string{f.up, f.health, f.start, f.bytes} {
				m["a"] = except(m["a"], hourStep(1.75), hourStep(3), "")
			}
		}, degraded},
		{"a pod replaced in the window", most, func(f fleet) {
			for _, m := range []map[string]func(int) string{f.up, f.health} {
				m["a/new"] = except(m["a"], 0, hourStep(2.5), "")
				m["a"] = except(m["a"], hourStep(2.5), replaySteps, "")
			}
		}, degraded},
		{"a process that started inside the window", []Spec{http, webSocket}, func(f fleet) {
			f.start["b"] = func(i int) string {
				if i < hourStep(3) {
					return "0"
				}
				return strconv.Itoa(3 * 3600)
			}
		}, degraded},
		{"a process that started before the window", []Spec{webSocket}, func(f fleet) { f.start["b"] = reads(20 * 60) }, healthy},
		{"no process start reported", []Spec{webSocket}, func(f fleet) { clear(f.start) }, degraded},
		{"a health gauge at zero for one scrape", []Spec{webSocket, direct}, func(f fleet) {
			f.health["b"] = except(f.health["b"], hourStep(2.5), hourStep(2.5)+1, "0")
		}, degraded},
		{"a health gauge at zero on a meter that holds none of the app's bytes", []Spec{direct}, func(f fleet) {
			f.health["idle"] = except(f.health["idle"], hourStep(2.5), hourStep(2.5)+1, "0")
		}, healthy},
		{"a meter that was unhealthy hours before it first held the app's counter", []Spec{direct}, func(f fleet) {
			f.health["idle"] = except(f.health["idle"], hourStep(1.5), hourStep(1.5)+1, "0")
			f.bytes["idle"] = except(reads(7), 0, hourStep(3.5), "")
		}, degraded},
		{"no meter holds the app's counter, and one is unhealthy", []Spec{direct}, func(f fleet) {
			clear(f.bytes)
			f.health["idle"] = except(f.health["idle"], hourStep(2.5), hourStep(2.5)+1, "0")
		}, degraded},
		{"no meter holds the app's counter, and all are healthy", []Spec{direct}, func(f fleet) { clear(f.bytes) }, healthy},
		{"a holding meter lost counters inside the window", []Spec{direct}, func(f fleet) {
			f.loss["a"] = func(i int) string {
				if i < hourStep(2) {
					return "0"
				}
				return strconv.Itoa(2 * 3600)
			}
		}, degraded},
		{"a holding meter lost counters before the window", []Spec{direct}, func(f fleet) { f.loss["a"] = reads(20 * 60) }, healthy},
		{"another meter lost counters inside the window", []Spec{direct}, func(f fleet) { f.loss["idle"] = reads(2 * 3600) }, healthy},
		{"no meter reports a loss time", []Spec{direct}, func(f fleet) { clear(f.loss) }, healthy},
		{"nothing was scraped", all, func(f fleet) {
			for _, m := range []map[string]func(int) string{f.up, f.health, f.start, f.loss, f.bytes} {
				clear(m)
			}
			f.up["elsewhere"] = func(i int) string { return map[bool]string{true: "1"}[i < 4] }
		}, degraded},
	}
	windows := [3]struct {
		name       string
		since, end int64
	}{
		{"from an hour to mid-hour", 3600, 4*3600 + 1200},
		{"from two minutes before an hour to an hour", 3480, 5 * 3600},
		{"from mid-hour to a minute past an hour", 2400, 4*3600 + 60},
	}
	for _, c := range cases {
		for _, spec := range c.sources {
			t.Run(c.name+"/"+string(spec.Source), func(t *testing.T) {
				t.Parallel()
				f := replayFleet()
				c.change(f)
				prom := newPromtoolServer(t, f.series(spec))
				reader := NewReader(prom.URL, prom.Client())
				// The Reader of a process that started later, over the same store.
				restarted := NewReader(prom.URL, refusingHours(prom.Client()))
				reader.Store = newMemoryHours()
				restarted.Store = reader.Store
				var whole []evaluation // for each window, what the reads asked before they were split
				for _, w := range windows {
					hour := w.end / hourSeconds * hourSeconds
					whole = append(whole, evaluation{Health(spec, w.end-w.since), w.end},
						evaluation{endedHoursSubquery(spec, (hour-w.since/hourSeconds*hourSeconds)/hourSeconds), hour},
						evaluation{ExactDelta(spec, w.end-hour), w.end})
				}
				answers, err := prom.evaluate(whole...)
				if err != nil {
					t.Fatal(err)
				}
				for i, w := range windows {
					since, at := time.Unix(w.since, 0), time.Unix(w.end, 0)
					wantHealthy, wantBytes := sum(answers[3*i]) >= 1, sum(answers[3*i+1])+sum(answers[3*i+2])
					if wantHealthy != c.want[i] {
						t.Errorf("%s: Health = %t, the case expects %t", w.name, wantHealthy, c.want[i])
					}
					chart, err := reader.Healthy(context.Background(), spec, at.Sub(since), at)
					if err != nil || chart != wantHealthy {
						t.Errorf("%s: Healthy = %t, %v, want %t as Health gives", w.name, chart, err, wantHealthy)
					}
					bytes, healthy, err := reader.MonthToDate(context.Background(), spec, since, at)
					if err != nil || healthy != wantHealthy || math.Abs(bytes-wantBytes) > 1e-6*max(wantBytes, 1) {
						t.Errorf("%s: MonthToDate = %v bytes, healthy %t, %v, want %v and %t", w.name, bytes, healthy, err, wantBytes, wantHealthy)
					}
					again, healthyAgain, err := restarted.MonthToDate(context.Background(), spec, since, at)
					if err != nil || again != bytes || healthyAgain != healthy {
						t.Errorf("%s: MonthToDate from stored hours = %v bytes, healthy %t, %v, want %v and %t", w.name, again, healthyAgain, err, bytes, healthy)
					}
				}
			})
		}
	}
}

// A chart's bytes, its sources added up, are the points one query over its
// window answers, wherever its window ends and whatever its counters did.
func TestReaderMatchesTheChartQueryOnPrometheus(t *testing.T) {
	t.Parallel()
	specs := App("srv-one", []string{"r@kubernetes"}, true)
	series := map[string]string{}
	for i, spec := range specs {
		f := replayFleet()
		rate := []int{100, 7, 13}[i]
		// One counter resets on the first scrape of an hour, and one first
		// appears inside an hour and is gone for ten minutes around the next.
		f.bytes["a"] = func(i int) string {
			if i > hourStep(3) {
				i -= hourStep(3)
			}
			return strconv.Itoa(rate * i)
		}
		f.bytes["b"] = func(i int) string {
			if i < hourStep(1.3) || i >= hourStep(2)-5*minute && i < hourStep(2)+5*minute {
				return ""
			}
			return strconv.Itoa(rate * i * 3)
		}
		maps.Copy(series, f.series(spec))
	}
	prom := newPromtoolServer(t, series)
	reader := NewReader(prom.URL, prom.Client())
	for _, c := range []struct {
		name           string
		from, at, step int64
	}{
		{"to mid-hour", 3600, 4*3600 + 1230, 60},
		{"to an hour, some hours kept", 2 * 3600, 5 * 3600, 60},
		{"to inside a step", 3600, 4*3600 + 1230, 240},
		{"to an hour's first seconds", 3600, 4*3600 + 30, 240},
		{"every hour", 0, 4*3600 + 1230, 3600},
		{"inside an hour", 3 * 3600, 3*3600 + 1230, 60},
		{"shorter than a step", 3 * 3600, 3*3600 + 30, 60},
		{"from inside an hour", 3600 + 480, 4*3600 + 1230, 240},
		{"from an hour's first point", 3600 + 240, 4 * 3600, 240},
		{"from an hour's last point before its end", 2*3600 - 60, 4*3600 + 1230, 60},
		{"from inside an hour, within it", 3*3600 + 600, 3*3600 + 1230, 60},
	} {
		whole, err := fetchMatrix(context.Background(), prom.Client(), prom.URL, "query_range", url.Values{
			"query": {SumIncreases(specs, c.step)}, "step": {strconv.FormatInt(c.step, 10)},
			"start": {strconv.FormatInt(c.from, 10)}, "end": {strconv.FormatInt(c.at, 10)},
		})
		if err != nil || len(whole) != 1 {
			t.Fatalf("%s: the window's query answered %d series, %v", c.name, len(whole), err)
		}
		got := make([]float64, len(whole[0].samples))
		for _, spec := range specs {
			sent, err := reader.Increases(context.Background(), spec, time.Unix(c.from, 0), time.Unix(c.at, 0), c.step)
			if err != nil || len(sent) != len(got) {
				t.Fatalf("%s: %s = %d points, %v, want %d", c.name, spec.Source, len(sent), err, len(got))
			}
			for i, v := range sent {
				got[i] += v
			}
		}
		for i, want := range whole[0].samples {
			if at := c.from + int64(i)*c.step; int64(want.Time) != at || math.Abs(got[i]-want.Value) > 1e-9*want.Value {
				t.Errorf("%s: %v bytes at %d, want %v at %v", c.name, got[i], at, want.Value, want.Time)
			}
		}
	}
}

// ADR023 § Observability reads vs billing reads: the one verdict that differs
// from Health's. A series gone for longer than boundaryReach on either side of
// an hour boundary and back at a lower value reset inside the window, but
// inside no hour of it.
func TestReaderMissesAResetAcrossALongGapAtAnHourBoundary(t *testing.T) {
	t.Parallel()
	spec := App("srv-one", []string{"r@kubernetes"}, true)[0]
	since, at := time.Unix(3600, 0), time.Unix(4*3600+1200, 0)
	for _, c := range []struct {
		name     string
		gone     float64 // hours: when the series stopped, for twenty minutes
		want     bool
		wantOnce bool // Health's
	}{
		{"across an hour boundary", 2 + 50./60, true, false},
		{"inside an hour", 2 + 20./60, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := replayFleet()
			from := hourStep(c.gone)
			f.bytes["a"] = func(i int) string {
				switch {
				case i < from:
					return strconv.Itoa(100 * i)
				case i < from+20*minute:
					return ""
				default:
					return strconv.Itoa(i - from)
				}
			}
			prom := newPromtoolServer(t, f.series(spec))
			if once := mustInstant(t, prom.URL, Health(spec, at.Unix()-since.Unix()), at) >= 1; once != c.wantOnce {
				t.Errorf("Health = %t, want %t", once, c.wantOnce)
			}
			healthy, err := NewReader(prom.URL, prom.Client()).Healthy(context.Background(), spec, at.Sub(since), at)
			if err != nil || healthy != c.want {
				t.Errorf("Healthy = %t, %v, want %t", healthy, err, c.want)
			}
		})
	}
}

// hourlyServer is a Prometheus that answers every range query with one series
// worth 1000 at each step, up to Prometheus's own limit of them, and every
// instant query with an empty vector. It records the evaluations of the range
// queries: each an ended hour's, or a point of a chart.
type hourlyServer struct {
	*httptest.Server
	mu       sync.Mutex
	hours    []evaluation
	instants []evaluation
	fail     bool
}

func newHourlyServer(t *testing.T) *hourlyServer {
	t.Helper()
	h := &hourlyServer{}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.fail {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		params := r.URL.Query()
		if !strings.HasSuffix(r.URL.Path, "/query_range") {
			at, _ := strconv.ParseInt(params.Get("time"), 10, 64)
			h.instants = append(h.instants, evaluation{params.Get("query"), at})
			fmt.Fprint(w, `{"status":"success","data":{"resultType":"vector","result":[]}}`)
			return
		}
		start, _ := strconv.ParseInt(params.Get("start"), 10, 64)
		end, _ := strconv.ParseInt(params.Get("end"), 10, 64)
		step, _ := strconv.ParseInt(params.Get("step"), 10, 64)
		if (end-start)/step > 11_000 {
			http.Error(w, "exceeded maximum resolution of 11,000 points per timeseries", http.StatusBadRequest)
			return
		}
		var points []string
		for at := start; at <= end; at += step {
			h.hours = append(h.hours, evaluation{params.Get("query"), at})
			points = append(points, fmt.Sprintf(`[%d,"1000"]`, at))
		}
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[%s]}]}}`, strings.Join(points, ","))
	}))
	t.Cleanup(h.Close)
	return h
}

// take returns the evaluations asked for since the last take, and how many
// instant queries came with them.
func (h *hourlyServer) take() (hours []evaluation, instants int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hours, instants = h.hours, len(h.instants)
	h.hours, h.instants = nil, nil
	return hours, instants
}

func TestReaderAsksForEachEndedHourOnce(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	specs := App("srv-one", []string{"r@kubernetes"}, true)
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	asked := map[evaluation]bool{}
	// once fails when an ended hour is asked for again, and returns the hours
	// asked for now.
	once := func(what string) (hours []evaluation, instants int) {
		t.Helper()
		hours, instants = prom.take()
		for _, h := range hours {
			if asked[h] {
				t.Errorf("%s asked again for the hour ending %s", what, time.Unix(h.at, 0).UTC())
			}
			asked[h] = true
		}
		return hours, instants
	}
	read := func(at time.Time) {
		t.Helper()
		reader.now = func() time.Time { return at }
		for _, spec := range specs {
			bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at)
			if want := 1000 * float64(at.Sub(month)/time.Hour); err != nil || bytes != want {
				t.Errorf("%s month to %s = %v bytes, %v, want %v", spec.Source, at, bytes, err, want)
			}
		}
	}

	first := month.Add(82*time.Hour + 20*time.Minute)
	read(first)
	// Each source's bytes and its health, for 82 hours.
	if hours, _ := once("the first read"); len(hours) != len(specs)*2*82 {
		t.Errorf("the first read asked for %d ended hours, want %d", len(hours), len(specs)*2*82)
	}
	read(first.Add(20 * time.Minute))
	if hours, instants := once("a second read in the hour"); len(hours) != 0 || instants != len(specs) {
		t.Errorf("a second read in the hour asked for %d ended hours and %d instants, want only each source's hour in progress", len(hours), instants)
	}
	read(first.Add(time.Hour))
	if hours, _ := once("a read in the next hour"); len(hours) != len(specs)*2 {
		t.Errorf("a read in the next hour asked for %d ended hours, want the one that ended for each source's bytes and health", len(hours))
	}
	// A chart that ends on the hour reads the hours the month did not hold.
	end := first.Add(time.Hour).Truncate(time.Hour)
	for range 2 {
		for _, spec := range specs {
			if _, err := reader.Healthy(context.Background(), spec, 100*time.Hour, end); err != nil {
				t.Fatal(err)
			}
		}
	}
	if hours, _ := once("a chart that starts before the month"); len(hours) != len(specs)*(100-83) {
		t.Errorf("a chart that starts before the month asked for %d ended hours, want %d", len(hours), len(specs)*(100-83))
	}
	// An attack window's whole hours come from what the month already read.
	for _, spec := range specs {
		if bytes, _, err := reader.MonthToDate(context.Background(), spec, month.Add(30*time.Hour), month.Add(33*time.Hour)); err != nil || bytes != 3000 {
			t.Errorf("three ended hours of %s = %v bytes, %v, want 3000", spec.Source, bytes, err)
		}
	}
	if hours, _ := once("three hours inside the month"); len(hours) != 0 {
		t.Errorf("three hours inside the month asked for %d ended hours, want none", len(hours))
	}
	// Past the longest window, hours are dropped as new ones are kept.
	read(month.Add(45*24*time.Hour + time.Minute))
	for _, spec := range specs {
		if kept := len(reader.answers(Billed(spec, hourSeconds)).byEnd); kept != hoursKept {
			t.Errorf("%s keeps %d hours, want %d", spec.Source, kept, hoursKept)
		}
	}
}

// chartReader reads one source's chart at an instant and returns the points it
// asked Prometheus for.
func chartReader(t *testing.T) (*Reader, func(from, at time.Time, step int64) []int64) {
	t.Helper()
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	return reader, func(from, at time.Time, step int64) (asked []int64) {
		t.Helper()
		reader.now = func() time.Time { return at }
		sent, err := reader.Increases(context.Background(), spec, from, at, step)
		if want := (at.Unix()-from.Unix())/step + 1; err != nil || int64(len(sent)) != want || slices.ContainsFunc(sent, func(v float64) bool { return v != 1000 }) {
			t.Errorf("chart from %s to %s every %d s = %d points, %v, want %d of 1000 bytes", from, at, step, len(sent), err, want)
		}
		points, _ := prom.take()
		for _, p := range points {
			asked = append(asked, p.at)
		}
		return asked
	}
}

// w27/004: a chart asks for an ended hour's points once, and a poll only for
// those of the hour in progress.
func TestReaderAsksForAChartsEndedHoursOnce(t *testing.T) {
	_, read := chartReader(t)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	hour := from.Add(50 * time.Hour)
	at := hour.Add(20*time.Minute + 30*time.Second)
	every := func(from, to time.Time, step int64) (points []int64) {
		for p := from.Unix(); p <= to.Unix(); p += step {
			points = append(points, p)
		}
		return points
	}
	for _, c := range []struct {
		name     string
		from, at time.Time
		step     int64
		want     []int64
	}{
		{"the first read", from, at, 60, every(from.Add(-59*time.Minute), at, 60)},
		{"a poll", from, at.Add(25 * time.Second), 60, every(hour.Add(time.Minute), at, 60)},
		{"a shorter range", hour.Add(-24 * time.Hour), at, 60, every(hour.Add(time.Minute), at, 60)},
		{"a chart that ends with the last ended hour", from, hour, 60, nil},
		{"a poll in the next hour", from.Add(time.Hour), at.Add(time.Hour), 60, every(hour.Add(time.Minute), at.Add(time.Hour), 60)},
		{"another step", from, at, 240, every(from.Add(-56*time.Minute), at, 240)},
		{"its poll", from, at, 240, every(hour.Add(4*time.Minute), at, 240)},
		// A scrape in flight at the boundary may still add to the hour.
		{"ten seconds after an hour ended", from, hour.Add(2*time.Hour + 10*time.Second), 60, every(hour.Add(61*time.Minute), hour.Add(2*time.Hour), 60)},
		{"half a minute after it ended", from, hour.Add(2*time.Hour + 30*time.Second), 60, every(hour.Add(61*time.Minute), hour.Add(2*time.Hour), 60)},
		{"past half a minute", from, hour.Add(2*time.Hour + 31*time.Second), 60, nil},
		// A plan's floor starts its longest chart inside an hour, one step later
		// every step.
		{"from inside an hour", from.Add(24 * time.Minute), at, 240, every(hour.Add(4*time.Minute), at, 240)},
		{"from a step later", from.Add(28 * time.Minute), at.Add(4 * time.Minute), 240, every(hour.Add(4*time.Minute), at.Add(4*time.Minute), 240)},
		{"from inside the hour in progress", hour.Add(8 * time.Minute), at, 240, every(hour.Add(8*time.Minute), at, 240)},
	} {
		if asked := read(c.from, c.at, c.step); !slices.Equal(asked, c.want) {
			t.Errorf("%s asked for %d points, want %d: %v", c.name, len(asked), len(c.want), asked)
		}
	}
}

// The longest chart at a step holds as many points as Prometheus answers a
// query with, and the hour before it is read too. What is kept stays near that
// many, however long a chart is polled.
func TestReaderBoundsAChartsPoints(t *testing.T) {
	reader, read := chartReader(t)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for _, step := range []int64{60, 240} {
		longest := time.Duration(maxRangePoints*step) * time.Second
		for day := range 5 {
			start := from.Add(time.Duration(day) * 24 * time.Hour)
			read(start, start.Add(longest), step)
			if asked := read(start, start.Add(longest), step); int64(len(asked)) > hourSeconds/step {
				t.Errorf("step %d: a second read on day %d asked for %d points, want only the hour in progress", step, day, len(asked))
			}
		}
		kept := reader.answers(IncreaseOrZero(App("srv-one", []string{"r@kubernetes"}, false)[0], step)).byEnd
		if points := int64(len(kept)) * hourSeconds / step; points > maxRangePoints+2*hourSeconds/step {
			t.Errorf("step %d: %d points kept, want about %d", step, points, maxRangePoints)
		}
	}
}

// A point's place in the answer is its time, so an answer that lacks one is an
// error and never a shifted chart.
func TestReaderRefusesAChartWithAPointMissing(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		end := r.URL.Query().Get("end")
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{},"values":[[%s,"1000"]]}]}}`, end)
	}))
	t.Cleanup(prom.Close)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	sent, err := NewReader(prom.URL, prom.Client()).Increases(context.Background(), App("srv-one", nil, true)[0], from, from.Add(2*time.Hour), 60)
	if err == nil || !strings.Contains(err.Error(), "answered 1 of a chart's 121 points") {
		t.Errorf("a chart with points missing = %d points, %v, want an error", len(sent), err)
	}
}

func TestOnHourGrid(t *testing.T) {
	hour := time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		from time.Time
		step int64
		want bool
	}{
		{hour, 60, true}, {hour, 240, true}, {hour, hourSeconds, true},
		{hour.Add(time.Minute), 60, true}, {hour.Add(28 * time.Minute), 240, true},
		{hour.Add(time.Second), 240, false}, {hour.Add(30 * time.Minute), 240, false},
		{hour, 420, false}, {hour, 2 * hourSeconds, false}, {hour, 0, false},
	} {
		if got := OnHourGrid(c.from, c.step); got != c.want {
			t.Errorf("OnHourGrid(%s, %d) = %t, want %t", c.from, c.step, got, c.want)
		}
	}
}

// A scrape in flight at the boundary may still add to the hour that just
// ended, so its answer is used but not kept for the first 30 s.
func TestReaderKeepsAnHourOnlyOnceItSettled(t *testing.T) {
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	hour := month.Add(5 * time.Hour)
	for _, c := range []struct {
		after time.Duration
		want  int // ended hours asked for, for the bytes and the health each
	}{{10 * time.Second, 5}, {29 * time.Second, 1}, {30 * time.Second, 1}, {31 * time.Second, 0}} {
		at := hour.Add(c.after)
		reader.now = func() time.Time { return at }
		bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at)
		if err != nil || bytes != 5000 {
			t.Errorf("%s after the hour: %v bytes, %v, want 5000", c.after, bytes, err)
		}
		if hours, _ := prom.take(); len(hours) != 2*c.want {
			t.Errorf("%s after the hour, the read asked for %d ended hours, want %d", c.after, len(hours), 2*c.want)
		}
	}
}

// A service created this month starts its window inside an hour, whose part
// before the first whole hour is as fixed as an ended hour. A chart's start
// moves with every read, so nothing of its part hour is kept.
func TestReaderKeepsAFixedPartHour(t *testing.T) {
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	created := time.Date(2026, 11, 3, 7, 20, 0, 0, time.UTC)
	at := created.Add(5 * time.Hour)
	for i, want := range []int{2*5 - 1 + 1, 0} { // five ended hours billed, four judged whole and one in part
		if _, _, err := reader.MonthToDate(context.Background(), spec, created, at); err != nil {
			t.Fatal(err)
		}
		if hours, instants := prom.take(); len(hours) != want || instants != 1 {
			t.Errorf("read %d asked for %d ended hours and %d instants, want %d and the hour in progress", i+1, len(hours), instants, want)
		}
	}
	for range 2 {
		if _, err := reader.Healthy(context.Background(), spec, at.Sub(created), at); err != nil {
			t.Fatal(err)
		}
		if hours, instants := prom.take(); len(hours) != 0 || instants != 2 {
			t.Errorf("a chart asked for %d ended hours and %d instants, want its two part hours", len(hours), instants)
		}
	}
}

func TestReaderSharesAReadInFlight(t *testing.T) {
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	at := month.Add(50*time.Hour + time.Minute)
	var reads sync.WaitGroup
	for range 8 {
		reads.Go(func() {
			if bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at); err != nil || bytes != 50000 {
				t.Errorf("month = %v bytes, %v, want 50000", bytes, err)
			}
		})
	}
	reads.Wait()
	if hours, _ := prom.take(); len(hours) != 2*50 {
		t.Errorf("eight reads at once asked for %d ended hours, want %d", len(hours), 2*50)
	}

	// A read that gave up waiting for another's leaves nothing behind.
	kept := reader.answers(hourHealth(spec))
	kept.reading <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reader.Healthy(ctx, spec, 10*time.Hour, at.Truncate(time.Hour)); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read = %v, want context.Canceled", err)
	}
	<-kept.reading
	if _, err := reader.Healthy(context.Background(), spec, 10*time.Hour, at.Truncate(time.Hour)); err != nil {
		t.Error(err)
	}
}

func TestReaderKeepsNothingFromAFailedRead(t *testing.T) {
	prom := newHourlyServer(t)
	reader := NewReader(prom.URL, prom.Client())
	spec := App("srv-one", []string{"r@kubernetes"}, false)[0]
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	at := month.Add(5*time.Hour + time.Minute)
	prom.fail = true
	if _, _, err := reader.MonthToDate(context.Background(), spec, month, at); err == nil {
		t.Fatal("a Prometheus outage answered")
	}
	prom.mu.Lock()
	prom.fail = false
	prom.mu.Unlock()
	if bytes, _, err := reader.MonthToDate(context.Background(), spec, month, at); err != nil || bytes != 5000 {
		t.Errorf("after the outage = %v bytes, %v, want 5000", bytes, err)
	}
}

// The queries a Reader keeps hours of are bounded, the least recently read
// dropped first.
func TestReaderBoundsTheQueriesItKeeps(t *testing.T) {
	reader := NewReader("http://prometheus.invalid", nil)
	oldest := reader.answers("query 0")
	for i := range maxHourQueries {
		reader.answers("query 0")
		reader.answers(fmt.Sprint("query ", i+1))
	}
	if reader.kept.Len() != maxHourQueries || reader.answers("query 0") != oldest {
		t.Errorf("a Reader keeps %d queries, want %d with the one read throughout", reader.kept.Len(), maxHourQueries)
	}
}
