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
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A build line names its build and no instance, as Render's does (read live
// 2026-12-24, w6/m1163): a build pod's line, the deploy's narration and its
// initial deploy hook's lines alike. So an instance filter selects none of
// them, a negated one excludes none, and instance discovery lists none. Before
// w6/m1163 they carried a projected instance (the build pod's, or the deploy
// id's, w32/105), which no instance filter on Render can name.

// progressRes is the service the fixtures read: its instance ids are
// Render-shaped, as the reads take no other (w6/353).
const progressRes = "srv-progressinst000001"

type progressInstanceFixture struct {
	svc           *Service
	start         time.Time
	end           time.Time
	buildPodName  string
	dep1          string
	dep2          string
	depOutOfRange string
	// bld1, bld2 and bldOutOfRange are the builds the deploys ran
	// (store.DeployBuildID, w6/m1167).
	bld1          string
	bld2          string
	bldOutOfRange string
	progressCalls *atomic.Int32
}

func newProgressInstanceFixture(t *testing.T) progressInstanceFixture {
	t.Helper()
	base := time.Date(2026, 11, 23, 22, 50, 0, 0, time.UTC)
	buildPodName := buildPod(4, "aaaaa")

	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: progressRes}
	app.Spec.Repo = rolloutRepo
	app.Spec.InitialDeployHook = "npm run seed"
	app.Status.InitialDeployHook = &appv1alpha1.PreDeployStatus{
		Generation: 4,
		Status:     appv1alpha1.PreDeploySucceeded,
		StartedAt:  base.Add(22 * time.Second).Format(time.RFC3339Nano),
		FinishedAt: base.Add(24 * time.Second).Format(time.RFC3339Nano),
	}

	f := newFrontendLoki(t,
		fakeStream{
			labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeBuild, "pod": buildPodName},
			stamps: []int64{base.Add(12 * time.Second).UnixNano()},
			text:   func(int64) string { return "real buildkit output" },
		},
		fakeStream{
			labels: map[string]string{"namespace": "default", "app": "web", "container": "app", "type": LogTypeApp, "pod": "web-1", "level": "info"},
			stamps: []int64{base.Add(30 * time.Second).UnixNano()},
			text:   func(int64) string { return "app listening on 10000" },
		},
	)

	rows := []DeployProgress{
		{
			ID:         depSecond,
			Generation: 5,
			Status:     "live",
			Image:      "docker.io/library/nginx:1.27-alpine",
			CreatedAt:  base.Add(40 * time.Second),
			StartedAt:  base.Add(42 * time.Second),
			FinishedAt: base.Add(50 * time.Second),
			LiveURLs:   []string{"https://web.onbex.co"},
		},
		{
			ID:         depFirst,
			Generation: 4,
			Status:     "deactivated",
			Built:      true,
			Commit:     "abc1234def5678",
			CreatedAt:  base.Add(5 * time.Second),
			StartedAt:  base.Add(10 * time.Second),
			FinishedAt: base.Add(20 * time.Second),
			LiveURLs:   []string{"https://web.onbex.co"},
		},
		{
			// The day before the window's: an instance discovery lists the
			// whole UTC days its window touches (w6/m1162), and no more.
			ID:         "dep-ancient0000000000000",
			Generation: 1,
			Status:     "deactivated",
			Image:      "docker.io/library/nginx:1.26-alpine",
			CreatedAt:  base.Add(-26 * time.Hour),
			StartedAt:  base.Add(-26*time.Hour + 5*time.Second),
			FinishedAt: base.Add(-26*time.Hour + 15*time.Second),
		},
	}

	svc := newService(nil, app, podFor("web", "web-1"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.LabelValues = func(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
		if label != LabelInstance {
			return nil, nil
		}
		if slices.Contains(q.Types, LogTypeBuild) {
			return []string{buildPodName}, nil
		}
		return []string{"web-1"}, nil
	}
	var calls atomic.Int32
	svc.DeployProgress = func(_ context.Context, _ string, end time.Time) ([]DeployProgress, error) {
		calls.Add(1)
		if end.IsZero() {
			return slices.Clone(rows), nil
		}
		var out []DeployProgress
		for _, r := range rows {
			if !r.CreatedAt.After(end) {
				out = append(out, r)
			}
		}
		return out, nil
	}
	return progressInstanceFixture{
		svc:           svc,
		start:         base,
		end:           base.Add(time.Minute),
		buildPodName:  buildPodName,
		dep1:          depFirst,
		dep2:          depSecond,
		depOutOfRange: "dep-ancient0000000000000",
		bld1:          bldFirst,
		bld2:          bldSecond,
		bldOutOfRange: "bld-ancient0000000000000",
		progressCalls: &calls,
	}
}

func TestABuildLineNamesNoInstance(t *testing.T) {
	fx := newProgressInstanceFixture(t)
	read := func(t *testing.T, q LogQuery) []LogEntry {
		t.Helper()
		q.App, q.Since, q.End, q.Limit, q.Direction = progressRes, fx.start, fx.end, 100, DirectionForward
		entries, err := fx.svc.QueryLogs(context.Background(), q)
		if err != nil {
			t.Fatalf("QueryLogs(%+v): %v", q, err)
		}
		return entries
	}
	msgs := func(entries []LogEntry) []string {
		out := make([]string, len(entries))
		for i, e := range entries {
			out[i] = e.Message
		}
		return out
	}
	appInst := projectLogInstance(progressRes, "web-1")
	buildPodInst := projectLogInstance(progressRes, fx.buildPodName)
	depInst := projectLogInstance(progressRes, fx.dep1)

	all := read(t, LogQuery{Types: []string{LogTypeBuild}})
	gotMsgs := msgs(all)
	for _, want := range []string{"==> Build queued", "real buildkit output", hookLineRunning, hookLineSucceeded} {
		if !slices.Contains(gotMsgs, want) {
			t.Errorf("type=build missing %q in %q", want, gotMsgs)
		}
	}
	// The rollout's lines are app lines (w6/m1166).
	if slices.Contains(gotMsgs, rendersLive) {
		t.Errorf("type=build = %q, want no rollout line", gotMsgs)
	}
	for _, e := range all {
		if e.Labels[LabelInstance] != "" || e.Labels[LabelBuild] == "" {
			t.Errorf("build line %q labels = %v, want a build and no instance", e.Message, e.Labels)
		}
	}

	// No instance selects a build line, whichever id it names; the read of
	// build lines alone is an empty page.
	for _, inst := range []string{buildPodInst, depInst, appInst, projectLogInstance(progressRes, "nonexistent")} {
		if got := read(t, LogQuery{Types: []string{LogTypeBuild}, Instance: []string{inst}}); len(got) != 0 {
			t.Errorf("type=build&instance=%s = %q, want none", inst, msgs(got))
		}
		if got := read(t, LogQuery{Build: []string{fx.bld1}, Instance: []string{inst}}); len(got) != 0 {
			t.Errorf("build=bld1&instance=%s = %q, want none", inst, msgs(got))
		}
	}
	// A negated one excludes none of them.
	negated := read(t, LogQuery{Types: []string{LogTypeBuild}, Instance: []string{buildPodInst}, negated: []string{LabelInstance}})
	if !slices.Equal(msgs(negated), gotMsgs) {
		t.Errorf("type=build&instance!=%s = %q, want every build line %q", buildPodInst, msgs(negated), gotMsgs)
	}

	// Beside app lines, an instance filter reads the instance's app lines
	// alone, with no type or with build named, and DeployProgress is not
	// read for them.
	before := fx.progressCalls.Load()
	for _, types := range [][]string{nil, {LogTypeBuild, LogTypeApp}} {
		got := read(t, LogQuery{Types: types, Instance: []string{appInst}})
		if !slices.Equal(msgs(got), []string{"app listening on 10000"}) {
			t.Errorf("type=%v&instance=%s = %q, want the app line alone", types, appInst, msgs(got))
		}
	}
	if after := fx.progressCalls.Load(); after != before {
		t.Errorf("instance reads called DeployProgress %d times, want 0", after-before)
	}

	// With no type and no instance, the build lines read beside the app line.
	typeless := msgs(read(t, LogQuery{}))
	for _, want := range []string{"==> Build queued", "real buildkit output", rendersLive, "app listening on 10000"} {
		if !slices.Contains(typeless, want) {
			t.Errorf("a read naming no type missing %q in %q", want, typeless)
		}
	}
}

func TestBuildLinesNameNoInstanceOnRESTGraphQLAndMCP(t *testing.T) {
	fx := newProgressInstanceFixture(t)
	startStr, endStr := fx.start.Format(time.RFC3339), fx.end.Format(time.RFC3339)
	buildPodInst := projectLogInstance(progressRes, fx.buildPodName)
	window := "&startTime=" + startStr + "&endTime=" + endStr + "&limit=50"

	// REST and MCP: Render's labels, in its order, with type app.
	wantLabels := func(t *testing.T, surface string, logs []renderLog) {
		t.Helper()
		if len(logs) == 0 {
			t.Fatalf("%s type=build read no line", surface)
		}
		for _, l := range logs {
			var names []string
			for _, lb := range l.Labels {
				names = append(names, lb.Name)
				if lb.Name == LabelType && lb.Value != LogTypeApp {
					t.Errorf("%s line %q type = %q, want app", surface, l.Message, lb.Value)
				}
			}
			names = slices.DeleteFunc(names, func(n string) bool { return n == LabelLevel })
			if !slices.Equal(names, []string{"resource", LabelBuild, LabelType}) {
				t.Errorf("%s line %q labels = %+v, want resource, build, level, type", surface, l.Message, l.Labels)
			}
		}
	}
	t.Run("REST", func(t *testing.T) {
		all := decodeLogList(t, serveREST(fx.svc, http.MethodGet, "/v1/logs?resource="+progressRes+"&type=build"+window))
		wantLabels(t, "REST", all.Logs)
		none := decodeLogList(t, serveREST(fx.svc, http.MethodGet, "/v1/logs?resource="+progressRes+"&type=build&instance="+buildPodInst+window))
		if len(none.Logs) != 0 || none.HasMore {
			t.Errorf("REST type=build&instance=%s = %d logs (hasMore=%v), want none", buildPodInst, len(none.Logs), none.HasMore)
		}
	})

	// GraphQL: the row names no instance and keeps the stored type build,
	// which the deploy viewer buckets a line by.
	t.Run("GraphQL", func(t *testing.T) {
		schema, err := gqlSchema(fx.svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		data := runQuery(t, schema, `{ logs(resource:"`+progressRes+`", type:"build", startTime:"`+startStr+`", endTime:"`+endStr+`", limit:50) { logs { message instance build type } } }`)
		rows := data["logs"].(map[string]any)["logs"].([]any)
		if len(rows) == 0 {
			t.Fatal("GraphQL type=build read no line")
		}
		for _, raw := range rows {
			row := raw.(map[string]any)
			if row["instance"] != "" || row["build"] == "" || row["type"] != LogTypeBuild {
				t.Errorf("GraphQL row %+v, want a build, type build and no instance", row)
			}
		}
		none := runQuery(t, schema, `{ logs(resource:"`+progressRes+`", type:"build", instance:["`+buildPodInst+`"], startTime:"`+startStr+`", endTime:"`+endStr+`", limit:50) { hasMore logs { message } } }`)
		if page := none["logs"].(map[string]any); len(page["logs"].([]any)) != 0 || page["hasMore"].(bool) {
			t.Errorf("GraphQL type=build&instance=%s = %+v, want none", buildPodInst, page)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		fx.svc.RegisterMCP(mcpSrv)
		serverT, clientT := mcp.NewInMemoryTransports()
		ctx := context.Background()
		if _, err := mcpSrv.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		call := func(instance []string) renderLogList {
			t.Helper()
			args := map[string]any{"resource": []string{progressRes}, "type": []string{LogTypeBuild}, "startTime": startStr, "endTime": endStr, "limit": 50}
			if instance != nil {
				args["instance"] = instance
			}
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("list_logs(%v): %v %+v", instance, err, res)
			}
			var out renderLogList
			rendertest.DecodeMCPText(t, res, &out)
			return out
		}
		wantLabels(t, "MCP", call(nil).Logs)
		if none := call([]string{buildPodInst}); len(none.Logs) != 0 || none.HasMore {
			t.Errorf("MCP type=build&instance=%s = %d logs (hasMore=%v), want none", buildPodInst, len(none.Logs), none.HasMore)
		}
	})
}

func TestLiveTailOfBuildLinesTakesNoInstance(t *testing.T) {
	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelAppID: progressRes}
	app.Spec.Repo = rolloutRepo
	opened := time.Now().UTC().Truncate(time.Second)
	soon := func(d time.Duration) string { return opened.Add(d).Format(time.RFC3339Nano) }
	depInst := projectLogInstance(progressRes, "dep-live")
	appInst := projectLogInstance(progressRes, "web-1")

	lines := map[string][]string{
		"web-1":           {soon(2*time.Second) + " app stdout line"},
		"bld-web-gen-2-a": {soon(3*time.Second) + " buildkit stdout line"},
	}
	svc := newService(lines, app, podFor("web", "web-1"))
	svc.BuildNamespace = "builds"
	svc.BuildPodWaitInterval = 10 * time.Millisecond
	svc.TailRelistInterval = 20 * time.Millisecond
	row := DeployProgress{
		ID:         "dep-live",
		Generation: 2,
		Status:     "live",
		Built:      true,
		Commit:     "aaaaaaa1111",
		CreatedAt:  opened.Add(time.Second),
		StartedAt:  opened.Add(2 * time.Second),
		FinishedAt: opened.Add(4 * time.Second),
		LiveURLs:   []string{"https://web.onbex.co"},
	}
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}
	srv := revalidationTestServer(svc)
	defer srv.Close()

	// dialRead reads the tail until wantMsg, or for the whole wait when
	// wantMsg is empty, which must then send nothing, and returns the read
	// error that ended that wait.
	dialRead := func(t *testing.T, query, wantMsg string, wait time.Duration) ([]renderLog, error) {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?"+query, nil)
		if err != nil {
			t.Fatalf("WS dial %s: %v", query, err)
		}
		defer conn.Close()
		var got []renderLog
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				if wantMsg == "" {
					return got, err
				}
				t.Fatalf("waiting for %q on %s after %d lines: %v", wantMsg, query, len(got), err)
			}
			var line renderLog
			if err := json.Unmarshal(payload, &line); err != nil {
				t.Fatalf("frame %s: %v", payload, err)
			}
			got = append(got, line)
			if line.Message == wantMsg {
				return got, nil
			}
		}
	}
	startParam := opened.Format(time.RFC3339)

	// A build tail by an instance, an App pod's or any other, follows no
	// line, and stays open on its keepalives until the reader gives up: the
	// wait ends on the read deadline, not on the tail closing.
	t.Run("type=build with an instance", func(t *testing.T) {
		for _, inst := range []string{depInst, appInst} {
			got, err := dialRead(t, "resource="+progressRes+"&type=build&instance="+inst+"&startTime="+startParam, "", time.Second)
			if len(got) != 0 {
				t.Errorf("type=build&instance=%s sent %+v, want nothing", inst, got)
			}
			if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
				t.Errorf("type=build&instance=%s ended with %v, want a tail still open at the read deadline", inst, err)
			}
		}
	})

	// A tail naming no type follows the build beside the app, each build
	// line as history labels it: no instance, type app.
	t.Run("typeless tail", func(t *testing.T) {
		got, _ := dialRead(t, "resource="+progressRes+"&startTime="+startParam, rendersLive, 3*time.Second)
		for _, l := range got {
			if strings.HasPrefix(l.Message, "app stdout") {
				continue
			}
			if slices.ContainsFunc(l.Labels, func(lb renderLabel) bool { return lb.Name == LabelInstance }) || !slices.Contains(l.Labels, renderLabel{LabelType, LogTypeApp}) {
				t.Errorf("build line %q labels = %+v, want type app and no instance", l.Message, l.Labels)
			}
		}
	})

	// A tail naming no type by an App pod's instance follows that pod alone.
	t.Run("typeless tail with app pod instance", func(t *testing.T) {
		got, _ := dialRead(t, "resource="+progressRes+"&instance="+appInst+"&startTime="+startParam, "app stdout line", 3*time.Second)
		for _, l := range got {
			if strings.HasPrefix(l.Message, "==>") || !slices.ContainsFunc(l.Labels, func(lb renderLabel) bool { return lb.Name == LabelInstance && lb.Value == appInst }) {
				t.Errorf("app-pod tail leaked non-app entry %q labels=%+v", l.Message, l.Labels)
			}
		}
	})
}

// Instance discovery lists no build line's, and a build read's builds are
// the deploys its window narrates.
func TestInstanceDiscoveryListsNoBuildLine(t *testing.T) {
	fx := newProgressInstanceFixture(t)
	ctx := context.Background()
	values := func(t *testing.T, label string, q LogQuery) []string {
		t.Helper()
		q.App, q.Since, q.End = progressRes, fx.start, fx.end
		got, err := fx.svc.LogLabelValues(ctx, label, q)
		if err != nil {
			t.Fatalf("LogLabelValues(%s, %+v): %v", label, q, err)
		}
		return got
	}
	wantAppPod := ids.ServiceInstanceID(progressRes, "web-1")
	for _, q := range []LogQuery{{Types: []string{LogTypeBuild}}, {Build: []string{fx.bld1}}} {
		if got := values(t, LabelInstance, q); len(got) != 0 {
			t.Errorf("instance values of %+v = %v, want []", q, got)
		}
	}
	for _, types := range [][]string{nil, {LogTypeApp}, {LogTypeApp, LogTypeBuild}} {
		if got := values(t, LabelInstance, LogQuery{Types: types}); !slices.Equal(got, []string{wantAppPod}) {
			t.Errorf("instance values of type=%v = %v, want [%s]", types, got, wantAppPod)
		}
	}
	// The image deploy built nothing: its lines are its rollout's, app lines
	// that name no build (w6/m1166).
	builds := values(t, LabelBuild, LogQuery{Types: []string{LogTypeBuild}})
	if !slices.Contains(builds, fx.bld1) || slices.Contains(builds, fx.bld2) || slices.Contains(builds, fx.bldOutOfRange) {
		t.Errorf("build values = %v, want %s, not %s or %s", builds, fx.bld1, fx.bld2, fx.bldOutOfRange)
	}
}
