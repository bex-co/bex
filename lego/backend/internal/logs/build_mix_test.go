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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m159 t001: Render's `type` is a list that includes build, and the pinned
// CLI sends `--type request,build` as type=request&type=build. bex answered
// 400 "log type build must be requested on its own", because one store
// selector cannot union build streams with app and request streams.

func typedLine(at time.Time, typ, msg string) LogEntry {
	e := lineAt(at, msg)
	e.Labels[LabelType] = typ
	return e
}

// mixedStore serves typed lines the way the store selects them: one type
// list per read, never build beside another type (lokiTypeMatcher's
// invariant), recording each read's types.
func mixedStore(t *testing.T, entries ...LogEntry) (*Service, func() [][]string) {
	t.Helper()
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	var mu sync.Mutex
	var reads [][]string
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		mu.Lock()
		reads = append(reads, slices.Clone(q.Types))
		mu.Unlock()
		if len(q.Types) > 1 && slices.Contains(q.Types, LogTypeBuild) {
			t.Errorf("the store was asked for build beside other types: %v", q.Types)
		}
		var in []LogEntry
		for _, e := range entries {
			if q.keep(e) && (len(q.Types) == 0 || slices.Contains(q.Types, e.Labels[LabelType])) {
				in = append(in, e)
			}
		}
		return q.capToLimit(in), nil
	}
	return svc, func() [][]string { mu.Lock(); defer mu.Unlock(); return slices.Clone(reads) }
}

func TestBuildLogsCombineWithOtherTypes(t *testing.T) {
	base := time.Date(2026, 11, 12, 7, 15, 0, 0, time.UTC)
	svc, reads := mixedStore(t,
		typedLine(base.Add(1*time.Second), LogTypeRequest, "GET / 200"),
		typedLine(base.Add(2*time.Second), LogTypeBuild, "==> Running build command 'true'..."),
		typedLine(base.Add(3*time.Second), LogTypeApp, "listening"),
		typedLine(base.Add(4*time.Second), LogTypeBuild, "==> Build successful"),
		typedLine(base.Add(5*time.Second), LogTypeRequest, "GET /health 200"),
	)
	for _, tc := range []struct {
		types     []string
		direction string
		limit     int
		want      string
		more      bool
	}{
		{[]string{LogTypeRequest, LogTypeBuild}, DirectionForward, 100,
			"[GET / 200 ==> Running build command 'true'... ==> Build successful GET /health 200]", false},
		{[]string{LogTypeApp, LogTypeRequest, LogTypeBuild}, DirectionForward, 100,
			"[GET / 200 ==> Running build command 'true'... listening ==> Build successful GET /health 200]", false},
		// The limit is a total across both reads; backward keeps the newest.
		{[]string{LogTypeApp, LogTypeBuild}, DirectionBackward, 2,
			"[==> Build successful listening]", true},
		{[]string{LogTypeApp, LogTypeBuild}, DirectionForward, 2,
			"[==> Running build command 'true'... listening]", true},
	} {
		name := fmt.Sprintf("%s/%s/%d", strings.Join(tc.types, "+"), tc.direction, tc.limit)
		t.Run(name, func(t *testing.T) {
			page, err := svc.queryLogPage(context.Background(), []string{"web"}, LogQuery{
				Types: tc.types, Direction: tc.direction, Limit: int64(tc.limit),
				Since: base, End: base.Add(time.Minute),
			})
			if err != nil {
				t.Fatalf("a %v read: %v", tc.types, err)
			}
			var got []string
			for _, e := range page.Entries {
				got = append(got, e.Message)
			}
			if fmt.Sprint(got) != tc.want || page.HasMore != tc.more {
				t.Errorf("lines = %v (more %v), want %s (more %v)", got, page.HasMore, tc.want, tc.more)
			}
		})
	}
	// Every read the store saw was build alone or the other types alone.
	for _, r := range reads() {
		if slices.Contains(r, LogTypeBuild) && len(r) > 1 {
			t.Errorf("store read %v mixed build with other types", r)
		}
	}

	// Pre-deploy logs stay their own source.
	if err := (LogQuery{App: "web", Types: []string{LogTypePreDeploy, LogTypeApp}}).validate(); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("predeploy beside app: %v, want a bad request", err)
	}
}

// One part whose scan ran out of time bounds the merged page: the other part's
// lines past its edge are dropped, so the next page, which resumes at the
// edge, repeats none of them.
func TestBuildLogsCombinedWithAPartialScanStopAtItsEdge(t *testing.T) {
	base := time.Date(2026, 11, 12, 7, 15, 0, 0, time.UTC)
	edge := base.Add(30 * time.Second)
	svc := newService(nil, sampleApp("web"), podFor("web", "web-1"))
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		if slices.Contains(q.Types, LogTypeBuild) {
			// Forward: covered [start, edge).
			return nil, &ScanIncompleteError{Entries: []LogEntry{typedLine(base.Add(10*time.Second), LogTypeBuild, "build-early")}, ScannedTo: edge}
		}
		return []LogEntry{
			typedLine(base.Add(20*time.Second), LogTypeApp, "app-before-edge"),
			typedLine(base.Add(40*time.Second), LogTypeApp, "app-after-edge"),
		}, nil
	}
	page, err := svc.queryLogPage(context.Background(), []string{"web"}, LogQuery{
		Types: []string{LogTypeApp, LogTypeBuild}, Direction: DirectionForward, Limit: 100,
		Since: base, End: base.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range page.Entries {
		got = append(got, e.Message)
	}
	if fmt.Sprint(got) != "[build-early app-before-edge]" || !page.HasMore || page.NextStartTime != edge.Format(time.RFC3339Nano) {
		t.Errorf("page = %v more=%v next=%s, want the lines before the edge and the next page starting at %s", got, page.HasMore, page.NextStartTime, edge)
	}
}

// The pinned CLI's `bex deploys create` streams the deploy through a
// type-less WebSocket tail opened at the trigger (pkg/tui/flows/log.go:
// TailLogsFlow). Render's subscription carries build lines there too, so the
// build shows while it runs, then the new instance's own lines (w8/m159).
// A build line reads as Render's: `type: app`, and no instance (w6/m1163).
func TestTypelessWebSocketTailCarriesBuildAndAppLines(t *testing.T) {
	soon := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339Nano) }
	// Every pod's lines are known up front: the fake stream reads the map
	// from other goroutines. The build pod itself appears later.
	lines := map[string][]string{
		"web-1":              {soon(time.Hour+time.Second) + " app listening"},
		"bld-web-gen-2-next": {soon(time.Hour) + " ==> Running build command 'true'..."},
	}
	svc := newService(lines, sampleApp("web"), podFor("web", "web-1"))
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	srv := revalidationTestServer(svc)
	defer srv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	time.Sleep(50 * time.Millisecond)
	build := buildPodFor("web", "bld-web-gen-2-next", "builds", "buildkit", time.Now())
	if err := svc.Client.Create(context.Background(), build); err != nil {
		t.Fatalf("start the build: %v", err)
	}
	got := map[string][]renderLabel{}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for len(got) < 2 {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read after %v: %v", got, err)
		}
		var line renderLog
		if err := json.Unmarshal(payload, &line); err != nil {
			t.Fatalf("frame %s is not a Log: %v", payload, err)
		}
		got[line.Message] = line.Labels
	}
	wantBuild := []renderLabel{{"resource", "web"}, {LabelLevel, "info"}, {LabelType, LogTypeApp}}
	if labels, ok := got["==> Running build command 'true'..."]; !ok || !slices.Equal(labels, wantBuild) {
		t.Errorf("build line labels = %v (read %v), want %v", labels, ok, wantBuild)
	}
	if labels := got["app listening"]; !slices.Contains(labels, renderLabel{LabelType, LogTypeApp}) || !slices.ContainsFunc(labels, func(l renderLabel) bool { return l.Name == LabelInstance }) {
		t.Errorf("app line labels = %v, want its instance and type app", labels)
	}
}

// A cron job's read that names no type reads its build lines beside its
// runs' app lines, as Render's does (w6/m1163); one naming app reads the runs
// alone.
func TestACronJobsTypelessReadCarriesItsBuild(t *testing.T) {
	base := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	cron := sampleApp("nightly")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	f := newFrontendLoki(t,
		fakeStream{
			labels: map[string]string{"namespace": "default", "app": "nightly", "type": LogTypeBuild, "pod": buildPod(3, "aaaaa"), "container": "build", "level": "info"},
			stamps: []int64{base.Add(time.Second).UnixNano()},
			text:   func(int64) string { return "yarn install v1.22.22" },
		},
		fakeStream{
			labels: map[string]string{"namespace": "default", "app": "nightly", "type": LogTypeApp, "pod": "nightly-29433540-abcde", "container": "app", "level": "info"},
			stamps: []int64{base.Add(time.Minute).UnixNano()},
			text:   func(int64) string { return "run done" },
		},
	)
	svc := newService(nil, cron)
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	for _, c := range []struct {
		types []string
		want  []string
	}{{nil, []string{"yarn install v1.22.22", "run done"}}, {[]string{LogTypeApp}, []string{"run done"}}, {[]string{LogTypeBuild}, []string{"yarn install v1.22.22"}}} {
		entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "nightly", Types: c.types, Since: base, End: base.Add(time.Hour), Direction: DirectionForward})
		if err != nil {
			t.Fatalf("QueryLogs(type=%v): %v", c.types, err)
		}
		if got := messagesOf(entries); !slices.Equal(got, c.want) {
			t.Errorf("type=%v = %q, want %q", c.types, got, c.want)
		}
		for _, e := range entries {
			if e.Labels[LabelType] == LogTypeBuild && e.Labels[LabelInstance] != "" {
				t.Errorf("build line %q names instance %q, want none", e.Message, e.Labels[LabelInstance])
			}
		}
	}
}

// On the pinned Loki (BEX_TEST_LOKI_URL), a service's read naming no type
// reads its build streams beside its app and request streams, as Render's
// does (w6/m1163): the two selectors the read is split into are Loki's, and
// `label=type` lists all three types.
func TestATypelessReadCarriesBuildStreamsOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ws, resource := ids.New(ids.Workspace), ids.New(ids.Service)
	app := logTenantNSApp("web", ws, resource)
	now := time.Now()
	since := now.Add(-time.Minute)
	n := 0
	push := func(labels map[string]string, line string) {
		t.Helper()
		n++
		labels["namespace"], labels["app"], labels["app_id"] = app.Namespace, app.Name, resource
		values := [][2]string{{strconv.FormatInt(since.Add(time.Duration(n)*time.Second).UnixNano(), 10), line}}
		body, _ := json.Marshal(map[string]any{"streams": []any{map[string]any{"stream": labels, "values": values}}})
		resp, err := http.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("push: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("push: HTTP %d", resp.StatusCode)
		}
	}
	const (
		buildLine   = "yarn install v1.22.22"
		warningLine = "warning eslint@9.39.5: This version is no longer supported."
		appLine     = "Server listening on 10000"
	)
	buildPodName := appv1alpha1.BuildJobName(app.Name, appv1alpha1.BuildRevision(4)) + "-x7k2p"
	push(map[string]string{"container": "build", "type": LogTypeBuild, "pod": buildPodName, "level": "info"}, buildLine)
	push(map[string]string{"container": "build", "type": LogTypeBuild, "pod": buildPodName, "level": "warning"}, warningLine)
	push(map[string]string{"container": "app", "type": LogTypeApp, "pod": app.Name + "-5d8f7c9b4-q2w9z", "level": "info"}, appLine)
	push(map[string]string{"type": LogTypeRequest, "method": "GET", "status": "404", "level": "warning"}, emptyInstanceRequestLine)

	svc := newService(nil, app)
	svc.History = NewLokiSource(base, nil)
	svc.LabelValues = NewLokiLabelValuesSource(base, nil)
	read := func(t *testing.T, q LogQuery) []string {
		t.Helper()
		q.App, q.Since, q.End, q.Limit, q.Direction = resource, since, now, 100, DirectionForward
		var got []string
		// Loki may answer a push's line a moment later.
		for range 20 {
			entries, err := svc.QueryLogs(context.Background(), q)
			if err != nil {
				t.Fatalf("QueryLogs(%+v): %v", q, err)
			}
			if got = messagesOf(entries); len(got) > 0 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		return got
	}
	for _, c := range []struct {
		name string
		q    LogQuery
		want []string
	}{
		{"no type", LogQuery{}, []string{buildLine, warningLine, appLine, emptyInstanceRequestLine}},
		{"type=app&type=request", LogQuery{Types: []string{LogTypeApp, LogTypeRequest}}, []string{appLine, emptyInstanceRequestLine}},
		{"type=build", LogQuery{Types: []string{LogTypeBuild}}, []string{buildLine, warningLine}},
		{"level=warning", LogQuery{Level: []string{"warning"}}, []string{warningLine, emptyInstanceRequestLine}},
		{"statusCode=404", LogQuery{StatusCode: []string{"404"}}, []string{emptyInstanceRequestLine}},
	} {
		if got := read(t, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
	got, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: resource, Since: since, End: now})
	if err != nil || !slices.Equal(got, []string{LogTypeApp, LogTypeBuild, LogTypeRequest}) {
		t.Errorf("label=type = %v (%v), want [app build request]", got, err)
	}
}

// The dashboard's SSE tail that names no type follows the build beside the
// pods too, as Render's subscription does (w6/m1163), and keeps a build
// line's stored type, which the deploy viewer buckets by.
func TestTypelessSSETailCarriesBuildLines(t *testing.T) {
	soon := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339Nano) }
	lines := map[string][]string{
		"web-1":              {soon(time.Hour+time.Second) + " app listening"},
		"bld-web-gen-2-next": {soon(time.Hour) + " warning eslint@9.39.5: This version is no longer supported."},
	}
	svc := newService(lines, sampleApp("web"), podFor("web", "web-1"))
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	srv := revalidationTestServer(svc)
	defer srv.Close()

	done := make(chan []renderLog, 1)
	go func() {
		got, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource=web", "", 2, 100*time.Millisecond)
		done <- got
	}()
	time.Sleep(100 * time.Millisecond)
	build := buildPodFor("web", "bld-web-gen-2-next", "builds", "buildkit", time.Now())
	if err := svc.Client.Create(context.Background(), build); err != nil {
		t.Fatalf("start the build: %v", err)
	}
	byMessage := map[string][]renderLabel{}
	for _, l := range <-done {
		byMessage[l.Message] = l.Labels
	}
	wantBuild := []renderLabel{{"resource", "web"}, {LabelLevel, "warning"}, {LabelType, LogTypeBuild}}
	if got, ok := byMessage["warning eslint@9.39.5: This version is no longer supported."]; !ok || !slices.Equal(got, wantBuild) {
		t.Errorf("SSE build line labels = %v (read %v), want %v; read %v", got, ok, wantBuild, byMessage)
	}
	if _, ok := byMessage["app listening"]; !ok {
		t.Errorf("SSE tail missed the app line: %v", byMessage)
	}
}

// Label discovery and the instance lookup reach the store with a type list
// too, and must split a build mix as the history read does (review of
// w8/m159): the store selector cannot union build with app and request.
func TestLabelValuesForABuildMixAreTheUnionOfTheStoreReads(t *testing.T) {
	svc, _ := mixedStore(t)
	var mu sync.Mutex
	var reads [][]string
	svc.LabelValues = func(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
		mu.Lock()
		reads = append(reads, slices.Clone(q.Types))
		mu.Unlock()
		if len(q.Types) > 1 && slices.Contains(q.Types, LogTypeBuild) {
			t.Errorf("label discovery asked the store for build beside other types: %v", q.Types)
		}
		if label == LabelType {
			return slices.Clone(q.Types), nil
		}
		return []string{"web-1"}, nil
	}
	got, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: "web", Types: []string{LogTypeRequest, LogTypeBuild}})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[build request]" {
		t.Errorf("type values = %v, want the union of the build read and the request read", got)
	}
	parts := map[string]bool{}
	for _, r := range reads {
		parts[fmt.Sprint(r)] = true
	}
	if len(parts) != 2 {
		t.Errorf("store reads = %v, want the build read and the request read, each day", reads)
	}
}

// A static site has no request lines (w4/585): its request+build read is the
// build read alone, not a read of app streams.
func TestAStaticSitesRequestAndBuildReadIsItsBuildRead(t *testing.T) {
	site := sampleApp("site")
	site.Spec.Type = "static_site"
	base := time.Date(2026, 11, 12, 7, 15, 0, 0, time.UTC)
	svc := newService(nil, site)
	var reads [][]string
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		reads = append(reads, slices.Clone(q.Types))
		return []LogEntry{typedLine(base.Add(time.Second), LogTypeBuild, "built")}, nil
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: "site", Types: []string{LogTypeRequest, LogTypeBuild}, Since: base, End: base.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(reads) != "[[build]]" || len(entries) != 1 {
		t.Errorf("store reads = %v, lines = %d; want one build read and its line", reads, len(entries))
	}
}

// The CLI's build tail with the deploy rows wired (review of w8/m159): it
// replays nothing of a deploy that finished before it opened, narrates each
// platform line once while it reads the same build pod again on every pass,
// and follows a second build after the first.
func TestWebSocketBuildTailNarratesEachBuildOnce(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y"
	opened := time.Now()
	soon := func(d time.Duration) string { return opened.Add(d).UTC().Format(time.RFC3339Nano) }
	lines := map[string][]string{
		"bld-web-gen-2-a": {soon(time.Hour) + " first build line"},
		"bld-web-gen-3-b": {soon(2*time.Hour) + " second build line"},
	}
	svc := newService(lines, app)
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	var mu sync.Mutex
	old := DeployProgress{ID: "dep-old", Status: "live", Built: true, Commit: "0000000aaaa",
		CreatedAt: opened.Add(-time.Hour), StartedAt: opened.Add(-time.Hour), FinishedAt: opened.Add(-50 * time.Minute)}
	rows := []DeployProgress{old}
	setRows := func(r ...DeployProgress) { mu.Lock(); rows = r; mu.Unlock() }
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(rows), nil
	}
	srv := revalidationTestServer(svc)
	defer srv.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&type=build", nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()
	var got, keys []string
	readUntil := func(want string) {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		for !slices.Contains(got, want) {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("waiting for %q after %v: %v", want, got, err)
			}
			var line renderLog
			if err := json.Unmarshal(payload, &line); err != nil {
				t.Fatalf("frame %s is not a Log: %v", payload, err)
			}
			got = append(got, line.Message)
			keys = append(keys, line.Timestamp+" "+line.Message)
		}
	}

	const narrationA, narrationB = "==> Building from https://github.com/x/y@aaaaaaa", "==> Building from https://github.com/x/y@bbbbbbb"
	first := DeployProgress{ID: "dep-a", Status: "build_in_progress", Built: true, Commit: "aaaaaaa1111",
		CreatedAt: opened.Add(30 * time.Minute), StartedAt: opened.Add(31 * time.Minute)}
	setRows(first, old)
	// The pod comes once the tail has read its row: a pass that found the pod
	// first would follow it as the old deploy's.
	readUntil(narrationA)
	if err := svc.Client.Create(context.Background(), buildPodFor("web", "bld-web-gen-2-a", "builds", "buildkit", opened)); err != nil {
		t.Fatal(err)
	}
	readUntil("first build line")
	first.Status, first.FinishedAt = "live", opened.Add(90*time.Minute)
	setRows(first, old)
	// The live close is the rollout's, which a build tail does not send
	// (w6/m1166): let its pass read the close before the next build starts.
	time.Sleep(100 * time.Millisecond)

	second := DeployProgress{ID: "dep-b", Status: "build_in_progress", Built: true, Commit: "bbbbbbb2222",
		CreatedAt: opened.Add(100 * time.Minute), StartedAt: opened.Add(101 * time.Minute)}
	// Here the pod comes first: the first build's still runs, and a pass that
	// read this row without the new pod would follow that one as this deploy's.
	if err := svc.Client.Create(context.Background(), buildPodFor("web", "bld-web-gen-3-b", "builds", "buildkit", opened.Add(time.Second))); err != nil {
		t.Fatal(err)
	}
	setRows(second, first, old)
	readUntil("second build line")
	readUntil(narrationB)
	// Let a few more passes read the same pods again.
	_ = conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var line renderLog
		_ = json.Unmarshal(payload, &line)
		got = append(got, line.Message)
		keys = append(keys, line.Timestamp+" "+line.Message)
	}

	// A line is its time and its text: two deploys each say "Build queued".
	sentTimes := map[string]int{}
	for _, k := range keys {
		sentTimes[k]++
	}
	for k, n := range sentTimes {
		if n > 1 {
			t.Errorf("%q was sent %d times; lines: %v", k, n, got)
		}
	}
	counts := map[string]int{}
	for _, m := range got {
		counts[m]++
	}
	for _, m := range got {
		if strings.Contains(m, "0000000") {
			t.Errorf("the deploy that finished before the tail opened was replayed: %q", m)
		}
	}
	if counts[narrationA] != 1 || counts[narrationB] != 1 {
		t.Errorf("each build's narration once, got %v", got)
	}
	// The first deploy's live line is its rollout's, an app line (w6/m1166).
	if counts[rendersLive] != 0 {
		t.Errorf("the build tail sent the rollout's live line: %v", got)
	}
}

// A tail opened while the next deploy waits for the building one follows the
// build that runs, as its own deploy's, to that build's end, then the next
// deploy's. It used to follow the running build as the waiting deploy's, and
// so waited for that deploy's build to end instead of streaming it.
func TestWebSocketBuildTailOpenedWhileTheNextDeployIsQueued(t *testing.T) {
	const (
		narrationA, lineA = "==> Building from https://github.com/x/y@aaaaaaa", "first build line"
		narrationB, lineB = "==> Building from https://github.com/x/y@bbbbbbb", "second build line"
	)
	for _, tc := range []struct {
		name       string
		filter     string // of the subscription
		genA, genB int64  // the releases the deploys build as; 0 is none a build Job names
		endedA     string // how the first deploy leaves its build
		want       [][2]string
	}{
		{"builds their Jobs name", "", 2, 3, "build_failed", [][2]string{
			{narrationA, bldFirst}, {lineA, bldFirst}, {buildFailed, bldFirst}, {narrationB, bldSecond}, {lineB, bldSecond}}},
		{"builds no Job names", "", 0, 0, "live", [][2]string{
			{narrationA, bldFirst}, {lineA, ""}, {narrationB, bldSecond}, {lineB, ""}}},
		{"the waiting build alone", "&build=" + bldSecond, 2, 3, "live", [][2]string{
			{narrationB, bldSecond}, {lineB, bldSecond}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := sampleApp("web")
			app.Spec.Repo = "https://github.com/x/y"
			opened := time.Now()
			soon := func(d time.Duration) string { return opened.Add(d).UTC().Format(time.RFC3339Nano) }
			podA, podB := buildPod(2, "a"), buildPod(3, "b")
			svc := newService(map[string][]string{
				podA: {soon(time.Hour) + " " + lineA},
				podB: {soon(2*time.Hour) + " " + lineB},
			}, app, buildPodFor("web", podA, "builds", "buildkit", opened))
			svc.BuildNamespace = "builds"
			svc.BuildPodWaitInterval = 10 * time.Millisecond
			a := DeployProgress{ID: depFirst, Generation: tc.genA, Status: deployStatusBuildInProgress, Built: true, Commit: "aaaaaaa1111",
				CreatedAt: opened, StartedAt: opened.Add(time.Minute)}
			// A waiting deploy has no release until it runs.
			b := DeployProgress{ID: depSecond, Status: deployStatusQueued, Commit: "bbbbbbb2222", CreatedAt: opened.Add(2 * time.Minute)}
			var mu sync.Mutex
			rows, reads := []DeployProgress{b, a}, 0
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
				mu.Lock()
				defer mu.Unlock()
				reads++
				return slices.Clone(rows), nil
			}
			srv := revalidationTestServer(svc)
			defer srv.Close()
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource=web&type=build"+tc.filter, nil)
			if err != nil {
				t.Fatalf("WS dial: %v", err)
			}
			defer conn.Close()
			var got [][2]string // each line and its build
			readUntil := func(want string) {
				t.Helper()
				_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				for !slices.ContainsFunc(got, func(l [2]string) bool { return l[0] == want }) {
					_, payload, err := conn.ReadMessage()
					if err != nil {
						t.Fatalf("waiting for %q after %q: %v", want, got, err)
					}
					var line renderLog
					if err := json.Unmarshal(payload, &line); err != nil {
						t.Fatalf("frame %s is not a Log: %v", payload, err)
					}
					var build string
					for _, l := range line.Labels {
						if l.Name == LabelBuild {
							build = l.Value
						}
					}
					got = append(got, [2]string{line.Message, build})
				}
			}
			if tc.filter == "" {
				readUntil(lineA)
			}
			// The tail has resolved its filter and looked for a pod: its first
			// two reads.
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
				mu.Lock()
				n := reads
				mu.Unlock()
				if n >= 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("the tail read the deploys %d times in 5s", n)
				}
			}

			// The first build ends: its pod goes and its row closes. The
			// waiting deploy starts, and its pod comes.
			if err := svc.Client.Delete(context.Background(), buildPodFor("web", podA, "builds", "buildkit", opened)); err != nil {
				t.Fatal(err)
			}
			a.Status, a.FinishedAt = tc.endedA, opened.Add(90*time.Minute)
			b.Generation, b.Status, b.Built, b.StartedAt = tc.genB, deployStatusBuildInProgress, true, opened.Add(100*time.Minute)
			mu.Lock()
			rows = []DeployProgress{b, a}
			mu.Unlock()
			if err := svc.Client.Create(context.Background(), buildPodFor("web", podB, "builds", "buildkit", opened.Add(time.Second))); err != nil {
				t.Fatal(err)
			}
			readUntil(lineB)
			if !slices.Equal(got, tc.want) {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}
