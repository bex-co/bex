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

package logs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w3/m506: a live tail drops what the shipper drops for history — an
// instance's application lines beyond Render's 6,000 a minute.

var capEpoch = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

func appLine(instance string, at time.Time, msg string) LogEntry {
	return newLogEntry("web", instance, core.AppContainer, LogTypeApp, at.Format(time.RFC3339Nano), msg)
}

// floodLines is n lines of instance, spread evenly over d from capEpoch.
func floodLines(instance string, n int, d time.Duration) []LogEntry {
	out := make([]LogEntry, n)
	for i := range out {
		out[i] = appLine(instance, capEpoch.Add(d*time.Duration(i)/time.Duration(n)), fmt.Sprintf("%s line %d", instance, i))
	}
	return out
}

// perMinute counts the admitted lines of each minute after capEpoch.
func perMinute(t *testing.T, entries []LogEntry) map[int]int {
	t.Helper()
	counts := map[int]int{}
	for _, e := range entries {
		at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil {
			t.Fatalf("unstamped admitted line %+v", e)
		}
		counts[int(at.Sub(capEpoch)/time.Minute)]++
	}
	return counts
}

func TestLineCapKeepsOneBurstThenRendersRateAndNothingOfANeighbor(t *testing.T) {
	// Three minutes at 20,000 lines a minute, beside a neighbor printing a
	// line a second.
	flood := floodLines("web-1", 60000, 3*time.Minute)
	quiet := floodLines("web-2", 180, 3*time.Minute)
	// The tail sees both instances' lines interleaved in time.
	lines := slices.SortedStableFunc(slices.Values(slices.Concat(flood, quiet)), func(a, b LogEntry) int {
		return strings.Compare(a.Timestamp, b.Timestamp)
	})
	c := newLineCap()
	var kept, keptQuiet []LogEntry
	for _, e := range lines {
		switch {
		case !c.admit(e):
		case e.Labels[LabelInstance] == "web-1":
			kept = append(kept, e)
		default:
			keptQuiet = append(keptQuiet, e)
		}
	}
	got := perMinute(t, kept)
	// The first minute: the 6,000-line burst plus a minute of refill; every
	// later minute: the refill alone, Render's 6,000.
	if got[0] < 11990 || got[0] > appLineBurst+60*appLineRate {
		t.Errorf("first minute kept %d lines, want one burst plus a minute's refill (≈12,000)", got[0])
	}
	for minute := 1; minute < 3; minute++ {
		if got[minute] < 5990 || got[minute] > 6001 {
			t.Errorf("minute %d kept %d lines, want Render's 6,000", minute, got[minute])
		}
	}
	if len(keptQuiet) != len(quiet) {
		t.Errorf("the neighbor kept %d of %d lines; one instance's flood must cost only its own lines", len(keptQuiet), len(quiet))
	}
}

func TestLineCapCountsByTheLinesOwnTime(t *testing.T) {
	c := newLineCap()
	// 20,000 lines written in the same instant keep exactly the burst,
	// however long the tail takes to read them.
	burst := floodLines("web-1", 20000, 0)
	kept := 0
	for _, e := range burst {
		if c.admit(e) {
			kept++
		}
	}
	if kept != appLineBurst {
		t.Fatalf("an instant flood kept %d lines, want the %d-line burst", kept, appLineBurst)
	}
	// A line stamped earlier (stderr behind stdout) refills nothing; the rest
	// of a split line, which carries no stamp, is counted at the last time.
	for _, e := range []LogEntry{appLine("web-1", capEpoch.Add(-time.Second), "older"),
		newLogEntry("web", "web-1", core.AppContainer, LogTypeApp, "", "unstamped rest")} {
		if c.admit(e) {
			t.Errorf("%q passed an empty bucket", e.Message)
		}
	}
	// One second later the bucket holds a second's refill.
	later := floodLines("web-1", 200, 0)
	kept = 0
	for _, e := range later {
		e.Timestamp = capEpoch.Add(time.Second).Format(time.RFC3339Nano)
		if c.admit(e) {
			kept++
		}
	}
	if kept != appLineRate {
		t.Fatalf("a second later %d lines passed, want the %d-line refill", kept, appLineRate)
	}
}

func TestLineCapLeavesPlatformGeneratedLinesUncapped(t *testing.T) {
	c := newLineCap()
	for _, e := range floodLines("web-1", appLineBurst, 0) {
		c.admit(e)
	}
	at := capEpoch.Format(time.RFC3339Nano)
	for name, e := range map[string]LogEntry{
		"request line":    {Timestamp: at, Message: "GET /", Labels: map[string]string{LabelType: LogTypeRequest, LabelInstance: "web-1"}},
		"postgres line":   newLogEntry("dpg", "web-1", "postgres", "postgres", at, "checkpoint"),
		"key value line":  newLogEntry("red", "web-1", "valkey", "keyvalue", at, "saved"),
		"build line":      newLogEntry("web", "web-1", "build", LogTypeBuild, at, "step 1"),
		"bex's own line":  newLogEntry("web", "web-1", progressContainer, LogTypeApp, at, logsGoneMessage),
		"other instance":  appLine("web-2", capEpoch, "neighbor"),
		"capped instance": appLine("web-1", capEpoch, "over the cap"),
	} {
		if want := name != "capped instance"; c.admit(e) != want {
			t.Errorf("%s: admit = %v, want %v", name, !want, want)
		}
	}
}

// settledTail runs a tail of q on svc until the lines it emits stop growing,
// then closes it and returns them. A scripted pod log is read once and ends.
// A non-nil read reports whether every pod's log has been read to its end: a
// follow replaying its warm-up emits nothing for a while.
func settledTail(t *testing.T, svc *Service, q LogQuery, read func() bool) []LogEntry {
	t.Helper()
	var mu sync.Mutex
	var got []LogEntry
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- svc.followLogs(ctx, q, func(e LogEntry) error {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, e)
			return nil
		}, nil)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for last, settled := -1, 0; settled < 5; {
		if time.Now().After(deadline) {
			t.Fatalf("the tail never settled: %d lines", last)
		}
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == last && n > 0 && (read == nil || read()) {
			settled++
		} else {
			last, settled = n, 0
		}
	}
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(got)
}

// byPod groups emitted lines by the pod that wrote them: a tail names an
// instance by its public id, and the fixture's lines start with their pod's
// name.
func byPod(entries []LogEntry) map[string][]LogEntry {
	out := map[string][]LogEntry{}
	for _, e := range entries {
		pod, _, _ := strings.Cut(e.Message, " ")
		out[pod] = append(out[pod], e)
	}
	return out
}

// The cap applies on the tail path itself: a follow of an instance printing
// 20,000 lines a minute passes at most the cap and its neighbor everything,
// and a text filter selects among the capped lines, as a history read does.
func TestAppTailDropsAnInstancesExcessAsHistoryDoes(t *testing.T) {
	stream := func(lines []LogEntry) string {
		var b strings.Builder
		for _, e := range lines {
			fmt.Fprintf(&b, "%s %s\n", e.Timestamp, e.Message)
		}
		return b.String()
	}
	tail := func(q LogQuery) map[string][]LogEntry {
		logs := newScriptedStream(map[string][]string{
			"web-1": {stream(floodLines("web-1", 40000, 2*time.Minute))},
			"web-2": {stream(floodLines("web-2", 120, 2*time.Minute))},
		})
		svc := tailService(logs.follow, sampleApp("web"),
			appPodIn("web", "web-1", corev1.PodRunning, containerRunning, 0),
			appPodIn("web", "web-2", corev1.PodRunning, containerRunning, 0))
		got := byPod(settledTail(t, svc, q, nil))
		if q.Search == nil {
			for minute, n := range perMinute(t, got["web-1"]) {
				if minute == 0 && n > appLineBurst+60*appLineRate || minute > 0 && n > 6001 {
					t.Errorf("minute %d of the flood passed %d lines", minute, n)
				}
			}
		}
		return got
	}

	all := tail(LogQuery{App: "web"})
	// One burst, then two minutes of refill.
	if n := len(all["web-1"]); n < appLineBurst+120*appLineRate-1 || n > appLineBurst+120*appLineRate {
		t.Errorf("the flooding instance's tail passed %d of 40,000 lines, want %d", n, appLineBurst+120*appLineRate)
	}
	if n := len(all["web-2"]); n != 120 {
		t.Errorf("the neighbor's tail passed %d of 120 lines", n)
	}
	// A filter narrows the capped lines; it never brings back a dropped one.
	var want []string
	for _, m := range messages(all["web-1"]) {
		if strings.Contains(m, "web-1 line 1") {
			want = append(want, m)
		}
	}
	if got := messages(tail(LogQuery{App: "web", Search: []string{"web-1 line 1"}})["web-1"]); !slices.Equal(got, want) {
		t.Errorf("a text filter kept %d lines, want the %d capped lines that match", len(got), len(want))
	}
}

// sinceStream serves each pod's lines from since on, as the kubelet's
// SinceTime does. read reports whether every pod's log has been read to its
// end.
func sinceStream(lines map[string][]LogEntry) (stream PodLogStream, read func() bool) {
	var ended atomic.Int32
	stream = func(_ context.Context, _, pod, _ string, since time.Time) (io.ReadCloser, error) {
		var b strings.Builder
		for _, e := range lines[pod] {
			if at, _ := time.Parse(time.RFC3339Nano, e.Timestamp); !at.Before(since) {
				fmt.Fprintf(&b, "%s %s\n", e.Timestamp, e.Message)
			}
		}
		return io.NopCloser(&endReader{Reader: strings.NewReader(b.String()), ended: &ended}), nil
	}
	return stream, func() bool { return int(ended.Load()) >= len(lines) }
}

// endReader counts itself in ended once it has been read to its end.
type endReader struct {
	io.Reader
	ended *atomic.Int32
	once  sync.Once
}

func (r *endReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.once.Do(func() { r.ended.Add(1) })
	}
	return n, err
}

// keptFrom is what the shipper keeps of one instance's whole log, from its
// first line, stamped at or after from: the lines' messages, in order.
func keptFrom(lines []LogEntry, from time.Time) []string {
	c := newLineCap()
	var kept []string
	for _, e := range lines {
		if at, _ := time.Parse(time.RFC3339Nano, e.Timestamp); c.admit(e) && !at.Before(from) {
			kept = append(kept, e.Message)
		}
	}
	return kept
}

// burstLines is instance's flood in the w8/341 replay's shape: bursts of size
// lines from a shell loop that sleeps 0.1 s between them, so one every
// 105.3 ms (about 190 lines a second at 20 a burst), the lines of a burst
// 23.7 µs apart, off the 10 ms grid.
func burstLines(instance string, bursts, size int) []LogEntry {
	out := make([]LogEntry, 0, bursts*size)
	for k := range bursts {
		for j := range size {
			at := capEpoch.Add(3700*time.Microsecond + time.Duration(k)*105300*time.Microsecond + time.Duration(j)*23700*time.Nanosecond)
			out = append(out, appLine(instance, at, fmt.Sprintf("%s seq=%d", instance, k*size+j)))
		}
	}
	return out
}

// w8/341: a tail opened while an instance floods starts with the bucket the
// shipper has for it, not a full one. A pod that has printed 20-line bursts
// every 105 ms for five minutes passes the lines history keeps from the
// moment the tail opens, the same lines and not only as many (w8/m525); it
// used to pass a fresh 6,000-line burst on top, and then 37.7% other lines.
// A quiet pod still passes its whole burst, and nothing written before the
// tail's bound is shown.
func TestATailOpenedMidFloodShowsWhatHistoryKeeps(t *testing.T) {
	opened := capEpoch.Add(5 * time.Minute)
	flood := burstLines("web-1", 3420, 20)           // 190 a second for 6 minutes
	quiet := floodLines("web-2", 300, 5*time.Minute) // one a second
	for i := range 20000 {
		quiet = append(quiet, appLine("web-2", opened, fmt.Sprintf("web-2 burst %d", i)))
	}
	stream, read := sinceStream(map[string][]LogEntry{"web-1": flood, "web-2": quiet})
	svc := tailService(stream, sampleApp("web"),
		appPodIn("web", "web-1", corev1.PodRunning, containerRunning, 0),
		appPodIn("web", "web-2", corev1.PodRunning, containerRunning, 0))
	got := byPod(settledTail(t, svc, LogQuery{App: "web", Since: opened}, read))

	for pod, lines := range got {
		for _, e := range lines {
			if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err != nil || at.Before(opened) {
				t.Fatalf("%s: the tail showed %q stamped %s, before it opened", pod, e.Message, e.Timestamp)
			}
		}
	}
	// History keeps about 100 of each second's 190 lines: the first 10 or 11
	// of each burst.
	if want, kept := keptFrom(flood, opened), messages(got["web-1"]); !slices.Equal(kept, want) {
		t.Errorf("the flooding instance's tail passed %d lines, %d of them missing from the %d history keeps",
			len(kept), notIn(kept, want), len(want))
	}
	if n := len(got["web-2"]); n != appLineBurst {
		t.Errorf("the quiet instance's tail passed %d of its 20,000-line burst, want the %d-line burst", n, appLineBurst)
	}
}

// A deployment without the durable store reads history from the pods. It keeps
// the same cap, so it shows what the store would hold: of 20,000 lines written
// at once the store keeps the first 6,000, so the last 100 are gone, while a
// neighbor keeps every line.
func TestStorelessHistoryKeepsTheCap(t *testing.T) {
	svc := &Service{
		Base: &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1"), podFor("web", "web-2")), Namespace: "default"},
		PodLogs: tailedLogs(map[string][]LogEntry{
			"web-1": floodLines("web-1", 20000, 0),
			"web-2": floodLines("web-2", 30, 0),
		}),
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Limit: 100})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	got := map[string]int{}
	for pod, lines := range byPod(entries) {
		got[pod] = len(lines)
	}
	if got["web-1"] != 0 || got["web-2"] != 30 {
		t.Fatalf("store-less history kept %v, want none of the flood's last lines and every neighbor line", got)
	}
}

// tailedLogs serves each pod's last tail lines, as the kubelet's TailLines
// does; tail <= 0 serves them all.
func tailedLogs(lines map[string][]LogEntry) PodLogSource {
	return func(_ context.Context, _, pod, _ string, tail int64) (io.ReadCloser, error) {
		from := 0
		if n := len(lines[pod]); tail > 0 && int(tail) < n {
			from = n - int(tail)
		}
		var b strings.Builder
		for _, e := range lines[pod][from:] {
			fmt.Fprintf(&b, "%s %s\n", e.Timestamp, e.Message)
		}
		return io.NopCloser(strings.NewReader(b.String())), nil
	}
}

// w8/341: the store-less history read asks the kubelet for an instance's last
// lines, and those lines' bucket is the one the flood before them emptied. Of
// the last 100 lines of a pod printing 200 a second, it keeps the half the
// store would hold; it used to keep all 100.
func TestStorelessHistoryCountsTheFloodBeforeItsLines(t *testing.T) {
	flood := floodLines("web-1", 60000, 5*time.Minute) // 200 a second
	svc := &Service{
		Base:    &core.Base{Client: fakeClientWith(sampleApp("web"), podFor("web", "web-1")), Namespace: "default"},
		PodLogs: tailedLogs(map[string][]LogEntry{"web-1": flood}),
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Limit: 100})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	last100 := flood[len(flood)-100:]
	first, _ := time.Parse(time.RFC3339Nano, last100[0].Timestamp)
	if want := keptFrom(flood, first); !slices.Equal(messages(entries), want) {
		t.Fatalf("store-less history kept %d of the last 100 lines, want the %d the store holds: %q", len(entries), len(want), messages(entries))
	}
	for _, e := range entries {
		if at, _ := time.Parse(time.RFC3339Nano, e.Timestamp); at.Before(first) {
			t.Fatalf("store-less history showed %q from the warm-up", e.Message)
		}
	}
}

// notIn counts the lines of a that b lacks.
func notIn(a, b []string) int {
	have := make(map[string]bool, len(b))
	for _, m := range b {
		have[m] = true
	}
	n := 0
	for _, m := range a {
		if !have[m] {
			n++
		}
	}
	return n
}

// lineCapTable is testdata/linecap-shared.json: stamped lines in file order
// and whether their pod's bucket keeps each one. The log shipper's patched
// stage.limit is tested against the same table in its image build
// (deploy/log-shipper/Dockerfile), and scripts/test_log_shipper.py replays
// it, so the tail and history keep the same lines (w8/m525).
type lineCapTable struct {
	Rate  int64 `json:"rate"`
	Burst int64 `json:"burst"`
	Lines []struct {
		Pod   string    `json:"pod"`
		TS    time.Time `json:"ts"`
		Admit bool      `json:"admit"`
	} `json:"lines"`
}

func TestLineCapKeepsTheShippersLines(t *testing.T) {
	raw, err := os.ReadFile("testdata/linecap-shared.json")
	if err != nil {
		t.Fatal(err)
	}
	var table lineCapTable
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	c := lineCapOf(table.Rate, table.Burst)
	kept := 0
	for i, l := range table.Lines {
		if got := c.admit(appLine(l.Pod, l.TS, fmt.Sprintf("%s %d", l.Pod, i))); got != l.Admit {
			t.Errorf("line %d (%s at %s): admit = %v, want %v", i, l.Pod, l.TS, got, l.Admit)
		}
		if l.Admit {
			kept++
		}
	}
	// The table must tell a full bucket from an empty one.
	if kept == 0 || kept == len(table.Lines) {
		t.Fatalf("the table keeps %d of %d lines; it must keep some and drop some", kept, len(table.Lines))
	}
}

// The tail's bucket for an instance starts full wherever its read starts,
// while the shipper's has been counting since the pod's first line. Once a
// flood has drained the tail's, both make the same decision on every line:
// whole tokens on one grid leave nothing between them, where fractional
// tokens refilled by elapsed time stayed out of step for good.
func TestLineCapBucketsConvergeOnceAFloodDrainsThem(t *testing.T) {
	flood := burstLines("web-1", 1710, 20) // 190 a second for 3 minutes
	shipper, tail := newLineCap(), newLineCap()
	tailFrom := len(flood) / 3 // the tail's bucket starts full a minute in
	drained, differed := -1, false
	for i, e := range flood {
		kept := shipper.admit(e)
		if i < tailFrom {
			continue
		}
		tailKept := tail.admit(e)
		switch {
		case drained >= 0 && tailKept != kept:
			t.Fatalf("line %d (%s): the tail kept %v and the shipper %v after both drained at line %d", i, e.Message, tailKept, kept, drained)
		case drained < 0 && !tailKept:
			drained = i
		case tailKept != kept:
			differed = true
		}
	}
	if drained < 0 || !differed {
		t.Fatalf("the tail's bucket never drained (%d) or never differed from the shipper's (%v): the flood proves nothing", drained, differed)
	}
}

// The kubelet stamps a split line once, with its first chunk's time, as the
// shipper does (cri-first-chunk-timestamp.patch). A follow that skipped the
// first chunk as older gets the rest unstamped: it is counted at its
// bucket's last step and refills nothing.
func TestLineCapCountsAnUnstampedRestAtTheLastStep(t *testing.T) {
	c := lineCapOf(appLineRate, 2)
	rest := newLogEntry("web", "web-1", core.AppContainer, LogTypeApp, "", "rest of a split line")
	for i, tc := range []struct {
		e    LogEntry
		want bool
	}{
		{appLine("web-1", capEpoch, "first chunk"), true},
		{rest, true},
		{rest, false},
		// One step later, one token.
		{appLine("web-1", capEpoch.Add(10*time.Millisecond), "next line"), true},
		{rest, false},
	} {
		if got := c.admit(tc.e); got != tc.want {
			t.Errorf("line %d (%q): admit = %v, want %v", i, tc.e.Message, got, tc.want)
		}
	}
}

// w3/m758: Render's cap is 6,000 lines "in any rolling 60-second window".
// The tests below hold windowCap to that window, to a stream under the cap
// and to a reader that starts late, on the shapes the milestone modelled and
// on random streams, beside the two rules it replaces or rejects: today's
// bucket, which keeps twice the cap after a quiet spell, and a plain sliding
// window, which a late reader cannot rebuild.

// A lineRule decides one instance's stamped lines, in order.
type lineRule func(at int64) bool

func windowRule() lineRule {
	c, w := windowCapOf(appLineLimit, appLineWindow, appLineReseed), &instanceWindow{}
	return func(at int64) bool { return c.keep(w, at) }
}

// plainWindowRule is the sliding window with no re-seed: a line is kept
// while fewer than the cap were kept in the minute before it.
func plainWindowRule() lineRule {
	var kept []int64
	return func(at int64) bool {
		for len(kept) > 0 && kept[0] <= at-int64(appLineWindow) {
			kept = kept[1:]
		}
		if len(kept) == appLineLimit {
			return false
		}
		kept = append(kept, at)
		return true
	}
}

func bucketRule() lineRule {
	c := newLineCap()
	return func(at int64) bool { return c.admit(appLine("web-1", time.Unix(0, at), "")) }
}

// keptOf is the stamps rule keeps of an instance's lines.
func keptOf(rule lineRule, stamps []int64) []int64 {
	var kept []int64
	for _, at := range stamps {
		if rule(at) {
			kept = append(kept, at)
		}
	}
	return kept
}

// mostInAWindow is the most stamps that fall in any rolling window of kept,
// which is in order.
func mostInAWindow(kept []int64, window time.Duration) int {
	most, from := 0, 0
	for i, at := range kept {
		for kept[from] <= at-int64(window) {
			from++
		}
		most = max(most, i-from+1)
	}
	return most
}

// floodShape is one of the milestone's five floods: thirty minutes of one
// instance's stamps from start.
type floodShape struct {
	name      string
	sustained bool // it never pauses for long: a plain window keeps the cap every minute
	stamps    func(start int64) []int64
}

const shapeLength = 30 * time.Minute

// bursts is size lines every period for shapeLength, the lines of a burst
// gap apart.
func bursts(start int64, period time.Duration, size int, gap time.Duration) []int64 {
	var out []int64
	for at := time.Duration(0); at < shapeLength; at += period {
		for j := range size {
			out = append(out, start+int64(at)+int64(j)*int64(gap))
		}
	}
	return out
}

var floodShapes = []floodShape{
	{"200 lines a second", true, func(start int64) []int64 { return bursts(start, 100*time.Millisecond, 20, 0) }},
	// The w8/341 replay's shape (burstLines).
	{"190 lines a second in 20-line bursts", true, func(start int64) []int64 {
		return bursts(start, 105300*time.Microsecond, 20, 23700*time.Nanosecond)
	}},
	{"6,000 lines at once every 31 s", false, func(start int64) []int64 { return bursts(start, 31*time.Second, 6000, 0) }},
	{"1,000 lines a second for 20 s, then 25 s quiet", false, func(start int64) []int64 {
		return bursts(start, 45*time.Second, 20000, time.Millisecond)
	}},
	{"9,000 lines at once every 50 s", false, func(start int64) []int64 { return bursts(start, 50*time.Second, 9000, 0) }},
}

// capGrid is a boundary of the five-minute grid.
var capGrid = capEpoch.Truncate(appLineReseed).UnixNano()

// clock is a stamp's time of day, for a failure message.
func clock(at int64) string { return time.Unix(0, at).UTC().Format(time.TimeOnly) }

// floodStarts are where a flood begins on the grid: on a boundary, and at
// odd offsets after one.
func floodStarts() []int64 {
	var out []int64
	for _, after := range []time.Duration{0, 13700 * time.Millisecond, 97 * time.Second, 211300 * time.Millisecond, 4*time.Minute + 59*time.Second} {
		out = append(out, capGrid+int64(after))
	}
	return out
}

func TestTheWindowKeepsAtMostTheCapInAnyRollingMinute(t *testing.T) {
	for _, shape := range floodShapes {
		for _, start := range floodStarts() {
			stamps := shape.stamps(start)
			kept := keptOf(windowRule(), stamps)
			if most := mostInAWindow(kept, appLineWindow); most > appLineLimit {
				t.Errorf("%s from %s: %d lines kept in one rolling minute, over the cap", shape.name, clock(start), most)
			}
			// A flood's first minute keeps the cap, where the bucket kept
			// one burst and a minute's refill.
			first := 0
			for _, at := range kept {
				if at < start+int64(appLineWindow) {
					first++
				}
			}
			if first != appLineLimit {
				t.Errorf("%s from %s: the first minute kept %d lines, want the cap", shape.name, clock(start), first)
			}
		}
	}
}

// Today's bucket is why this milestone exists: a quiet instance starts with a
// full burst and refills while it floods.
func TestTodaysBucketKeepsTwiceTheCapInAFloodsFirstMinute(t *testing.T) {
	stamps := floodShapes[0].stamps(floodStarts()[1])
	if most := mostInAWindow(keptOf(bucketRule(), stamps[:len(stamps)/10]), appLineWindow); most < 11990 {
		t.Fatalf("the bucket kept at most %d lines in a rolling minute; this test expects its 12,000", most)
	}
}

// tailOpens are how long into a flood the model's tails open: inside the
// first minute, later than the old two-minute warm-up reached, and across
// several boundaries.
var tailOpens = []time.Duration{20, 45, 70, 100, 130, 250, 400, 777, 1000, 1250, 1601, 1700}

// lateReaderDiffers counts the lines of a 40-second tail opened open into a
// flood that only one of the two readers keeps: the one that read stamps from
// its first line, and one that starts at from with nothing.
func lateReaderDiffers(rule func() lineRule, stamps []int64, opened, from int64) (differ, shown int) {
	whole, late := rule(), rule()
	for _, at := range stamps {
		kept := whole(at)
		if at < from {
			continue
		}
		lateKept := late(at)
		if at < opened || at >= opened+int64(40*time.Second) {
			continue
		}
		if kept != lateKept {
			differ++
		}
		if kept || lateKept {
			shown++
		}
	}
	return differ, shown
}

func TestAReaderThatStartsLateKeepsTheSameLines(t *testing.T) {
	c := windowCapOf(appLineLimit, appLineWindow, appLineReseed)
	for _, shape := range floodShapes {
		for _, start := range floodStarts() {
			stamps := shape.stamps(start)
			for _, open := range tailOpens {
				opened := start + int64(open*time.Second)
				from := c.replayFrom(time.Unix(0, opened)).UnixNano()
				if opened-from > int64(appLineReseed+appLineWindow) {
					t.Fatalf("a tail opened at %d replays from %d, more than a boundary's interval and a window", opened, from)
				}
				if differ, shown := lateReaderDiffers(windowRule, stamps, opened, from); differ != 0 || shown == 0 && shape.sustained {
					t.Errorf("%s from %s, a tail opened %d s in: %d of the %d lines shown are kept by one reader only",
						shape.name, clock(start), open, differ, shown)
				}
			}
		}
	}
}

// A plain sliding window passes w8/m525's own replay (a tail opened 100 s in
// replays the quiet spell before the flood) and fails every later tail,
// however long its warm-up: which lines it keeps depends on when the flood
// began.
func TestAPlainSlidingWindowShowsALateTailLinesHistoryDropped(t *testing.T) {
	start := floodStarts()[1]
	stamps := floodShapes[0].stamps(start)
	differs := func(open, warmUp time.Duration) int {
		opened := start + int64(open)
		differ, _ := lateReaderDiffers(plainWindowRule, stamps, opened, opened-int64(warmUp))
		return differ
	}
	if n := differs(100*time.Second, 2*time.Minute); n != 0 {
		t.Errorf("a tail opened 100 s in differs in %d lines; its warm-up reaches the quiet spell", n)
	}
	for _, warmUp := range []time.Duration{2 * time.Minute, 5 * time.Minute} {
		if n := differs(400*time.Second, warmUp); n == 0 {
			t.Errorf("a tail opened 400 s in with a %s warm-up kept the same lines; the plain window is expected to differ", warmUp)
		}
	}
}

func TestTheWindowKeepsWhatAPlainWindowKeeps(t *testing.T) {
	for _, shape := range floodShapes {
		for _, start := range floodStarts() {
			stamps := shape.stamps(start)
			kept, plain := keptOf(windowRule(), stamps), keptOf(plainWindowRule(), stamps)
			// A sustained flood pays for the re-seed once: its kept half-minute
			// then ends on the grid. An on/off flood pays at each boundary:
			// the seed is the fullest window its last minute allows. The
			// worst modelled case is 87.7% (the fourth shape, begun 45 s or
			// 3 min 31 s after a boundary; 89.9% on average over where it
			// begins).
			share := float64(len(kept)) / float64(len(plain))
			want := 0.87
			if shape.sustained {
				want = 0.99
			}
			if share < want {
				t.Errorf("%s from %s: kept %d lines, %.1f%% of the plain window's %d, want at least %.0f%%",
					shape.name, clock(start), len(kept), 100*share, len(plain), 100*want)
			}
			if !shape.sustained {
				continue
			}
			// Render's 6,000 in every minute, within 1%, from the first
			// boundary on.
			first := start - start%int64(appLineReseed) + int64(appLineReseed)
			perMinute := make([]int, (start+int64(shapeLength)-first)/int64(time.Minute))
			for _, at := range kept {
				if minute := (at - first) / int64(time.Minute); at >= first && int(minute) < len(perMinute) {
					perMinute[minute]++
				}
			}
			for minute, n := range perMinute {
				if n < appLineLimit*99/100 || n > appLineLimit {
					t.Errorf("%s from %s: minute %d after the first boundary kept %d lines, want the cap within 1%%",
						shape.name, clock(start), minute, n)
				}
			}
		}
	}
}

// randomStream is one instance's stamps for about ten minutes from start: a
// random run of quiet spells, steady rates, bursts at one stamp and bursts
// spread over a few milliseconds, at rates on both sides of the cap.
func randomStream(r *rand.Rand, start int64) []int64 {
	var out []int64
	at := start
	for at < start+int64(10*time.Minute) {
		switch r.IntN(4) {
		case 0:
			at += r.Int64N(int64(90 * time.Second))
		case 1:
			every := int64(time.Second) / (1 + r.Int64N(1500))
			for end := at + r.Int64N(int64(2*time.Minute)); at < end; at += every {
				out = append(out, at)
			}
		case 2:
			for range r.IntN(15000) {
				out = append(out, at)
			}
			at += r.Int64N(int64(40 * time.Second))
		default:
			for range r.IntN(9000) {
				out = append(out, at)
				at += r.Int64N(int64(5 * time.Millisecond))
			}
		}
	}
	return out
}

func TestTheWindowOnRandomStreams(t *testing.T) {
	c := windowCapOf(appLineLimit, appLineWindow, appLineReseed)
	for seed := range uint64(120) {
		r := rand.New(rand.NewPCG(seed, 758))
		start := capGrid + r.Int64N(int64(appLineReseed))
		stamps := randomStream(r, start)
		kept := keptOf(windowRule(), stamps)
		if most := mostInAWindow(kept, appLineWindow); most > appLineLimit {
			t.Fatalf("stream %d: %d lines kept in one rolling minute, over the cap", seed, most)
		}
		// Nothing under the cap is lost: a stream thinned to fit the cap is
		// kept whole.
		under := keptOf(plainWindowRule(), stamps)
		if n := len(keptOf(windowRule(), under)); n != len(under) {
			t.Fatalf("stream %d: %d of %d lines kept of a stream that never passes the cap", seed, n, len(under))
		}
		// A reader that starts anywhere keeps the first reader's lines from
		// the first boundary a whole window after its start, which is the
		// boundary replayFrom works back from.
		from := start + r.Int64N(int64(8*time.Minute))
		same := from + int64(appLineWindow+appLineReseed-1)
		same -= same % int64(appLineReseed)
		if back := c.replayFrom(time.Unix(0, same)).UnixNano(); back < from {
			t.Fatalf("stream %d: a reader from %d is held to the boundary %d, which replays from %d", seed, from, same, back)
		}
		whole, late := windowRule(), windowRule()
		for i, at := range stamps {
			if keptWhole := whole(at); at >= from && late(at) != keptWhole && at >= same {
				t.Fatalf("stream %d, line %d: a reader from %d kept %v where the first reader kept %v, after the boundary at %d", seed, i, from, !keptWhole, keptWhole, same)
			}
		}
	}
}

func TestAStreamUnderTheCapIsKeptWhole(t *testing.T) {
	minute := int64(appLineWindow)
	for name, tc := range map[string]struct {
		stamps []int64
		kept   int
	}{
		"the cap at once, and again 61 s later": {slices.Concat(slices.Repeat([]int64{0}, appLineLimit), slices.Repeat([]int64{minute + int64(time.Second)}, appLineLimit)), 2 * appLineLimit},
		// A line leaves the window a whole window after its stamp.
		"the cap at once, and again a window later":             {slices.Concat(slices.Repeat([]int64{0}, appLineLimit), slices.Repeat([]int64{minute}, appLineLimit)), 2 * appLineLimit},
		"the cap at once, and again a nanosecond short of that": {slices.Concat(slices.Repeat([]int64{0}, appLineLimit), slices.Repeat([]int64{minute - 1}, appLineLimit)), appLineLimit},
		"one line over the cap":                                 {slices.Repeat([]int64{0}, appLineLimit+1), appLineLimit},
	} {
		// From a boundary and from the middle of the window before one: the
		// re-seed must not cost a stream under the cap a line.
		for _, start := range []int64{capGrid, capGrid - minute/2} {
			stamps := slices.Clone(tc.stamps)
			for i := range stamps {
				stamps[i] += start
			}
			if n := len(keptOf(windowRule(), stamps)); n != tc.kept {
				t.Errorf("%s, from %s: kept %d of %d lines, want %d", name, clock(start), n, len(stamps), tc.kept)
			}
		}
	}
}

// The window counts what the bucket counted: an App container's own lines,
// by instance. A neighbor of a flooding instance keeps every line, and a
// line stamped behind the last one, or not stamped at all, is counted at the
// last stamp.
func TestWindowCapCountsAnInstancesOwnApplicationLines(t *testing.T) {
	c := windowCapOf(appLineLimit, appLineWindow, appLineReseed)
	kept := 0
	for _, e := range floodLines("web-1", 20000, 0) {
		if c.admit(e) {
			kept++
		}
	}
	if kept != appLineLimit {
		t.Fatalf("an instant flood kept %d lines, want the cap", kept)
	}
	at := capEpoch.Format(time.RFC3339Nano)
	rest := newLogEntry("web", "web-1", core.AppContainer, LogTypeApp, "", "unstamped rest")
	for name, tc := range map[string]struct {
		e    LogEntry
		want bool
	}{
		"request line":   {LogEntry{Timestamp: at, Message: "GET /", Labels: map[string]string{LabelType: LogTypeRequest, LabelInstance: "web-1"}}, true},
		"postgres line":  {newLogEntry("dpg", "web-1", "postgres", "postgres", at, "checkpoint"), true},
		"key value line": {newLogEntry("red", "web-1", "valkey", "keyvalue", at, "saved"), true},
		"build line":     {newLogEntry("web", "web-1", "build", LogTypeBuild, at, "step 1"), true},
		"bex's own line": {newLogEntry("web", "web-1", progressContainer, LogTypeApp, at, logsGoneMessage), true},
		"other instance": {appLine("web-2", capEpoch, "neighbor"), true},
		// Counted at the flood's stamp, where the window is full.
		"over the cap":            {appLine("web-1", capEpoch, "over the cap"), false},
		"stamped a minute behind": {appLine("web-1", capEpoch.Add(-time.Minute), "older"), false},
		"unstamped":               {rest, false},
	} {
		if got := c.admit(tc.e); got != tc.want {
			t.Errorf("%s: admit = %v, want %v", name, got, tc.want)
		}
	}
	// A window later the flood's lines have left, and the unstamped rest of
	// a split line takes the place it is counted at.
	next := capEpoch.Add(appLineWindow)
	if !c.admit(appLine("web-1", next, "a window later")) {
		t.Fatal("a line a window after the flood was dropped")
	}
	for i := range appLineLimit {
		if got, want := c.admit(rest), i < appLineLimit-1; got != want {
			t.Fatalf("unstamped line %d after it: admit = %v, want %v", i, got, want)
		}
	}
	// A reader's first line can be the unstamped rest of a line that began
	// before its read: there is no stamp to count it at.
	if fresh := windowCapOf(1, appLineWindow, appLineReseed); !fresh.admit(rest) || !fresh.admit(rest) {
		t.Error("an unstamped line before any stamped one was dropped")
	}
}

// windowCapTable is testdata/linewindow-shared.json: stamped lines in file
// order and whether their pod's window keeps each one, on a small cap, window
// and re-seed interval of its own. The log shipper's patched stage.limit is
// tested against the same table in its image build
// (deploy/log-shipper/Dockerfile), so history and the tail keep the same
// lines.
type windowCapTable struct {
	Limit  int      `json:"limit"`
	Window duration `json:"window"`
	Reseed duration `json:"reseed"`
	Lines  []struct {
		Pod   string    `json:"pod"`
		TS    time.Time `json:"ts"`
		Admit bool      `json:"admit"`
	} `json:"lines"`
}

type duration time.Duration

func (d *duration) UnmarshalText(text []byte) error {
	parsed, err := time.ParseDuration(string(text))
	*d = duration(parsed)
	return err
}

func readWindowCapTable(t *testing.T) windowCapTable {
	t.Helper()
	raw, err := os.ReadFile("testdata/linewindow-shared.json")
	if err != nil {
		t.Fatal(err)
	}
	var table windowCapTable
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	return table
}

func TestWindowCapKeepsTheShippersLines(t *testing.T) {
	table := readWindowCapTable(t)
	c := windowCapOf(table.Limit, time.Duration(table.Window), time.Duration(table.Reseed))
	kept := map[string]int{}
	for i, l := range table.Lines {
		if got := c.admit(appLine(l.Pod, l.TS, fmt.Sprintf("%s %d", l.Pod, i))); got != l.Admit {
			t.Errorf("line %d (%s at %s): admit = %v, want %v", i, l.Pod, l.TS.Format(time.RFC3339Nano), got, l.Admit)
		}
		if l.Admit {
			kept[l.Pod]++
		}
	}
	// What the table's description promises of each pod.
	if want := map[string]int{"web-1": 150, "web-2": 33, "web-3": 120, "web-4": 89}; !maps.Equal(kept, want) {
		t.Errorf("the table keeps %v lines, want %v", kept, want)
	}
}

// The table tells the rule from a window that is never re-seeded, which
// keeps other lines of it.
func TestTheSharedTableTellsTheRuleFromAPlainWindow(t *testing.T) {
	table := readWindowCapTable(t)
	c := windowCapOf(table.Limit, time.Duration(table.Window), 1<<62)
	differ := 0
	for i, l := range table.Lines {
		if c.admit(appLine(l.Pod, l.TS, fmt.Sprintf("%s %d", l.Pod, i))) != l.Admit {
			differ++
		}
	}
	if differ == 0 {
		t.Fatal("a window that is never re-seeded keeps the table's lines: the table crosses no boundary mid-flood")
	}
}
