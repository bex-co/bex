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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/m1166: Render's read of a web service answers its rollout's lines,
// `==> Deploying...` through `==> Detected service running on port <p>`, as
// app lines labeled `resource` and `type: app` alone, and `==> Instance <id>
// restarted` with the instance it restarted beside them and no level (read
// live and read-only on the reference account, 2026-12-24). type=app, a read
// naming no type and `instance=` read them; type=build, build= and
// `instance=<the restarted instance>` read none; /logs/values lists none. A
// cron job's runs read `==> Cron job run started` and `==> Cron job run
// finished successfully` the same way.

const (
	rolloutLinesRes = "srv-rolloutlines0000001"
	cronLinesRes    = "crn-cronlines000000001"
	rolloutAppLine  = "app listening on 10000"
	rolloutRequest  = "GET /ok 200"
	rolloutBuildOut = "buildkit step 1/3"
)

type rolloutLinesFixture struct {
	svc        *Service
	schema     graphql.Schema
	cs         *mcp.ClientSession
	start, end string
	deploy     string
	restarted  string // the restarted instance's public id, its pod's
	rollout    []string
}

func newRolloutLinesFixture(t *testing.T) rolloutLinesFixture {
	t.Helper()
	base := time.Date(2026, 12, 24, 6, 0, 0, 0, time.UTC)
	app := logTenantNSApp("web", logTestWS, rolloutLinesRes)
	app.Spec.Type, app.Spec.Repo = appv1alpha1.TypeWebService, rolloutRepo
	pod := podFor(app.Name, "web-6d9f7c8b5-r3st4")
	pod.Namespace = app.Namespace
	restarted := ids.ServiceInstanceID(rolloutLinesRes, pod.Name)
	text := func(s string) func(int64) string { return func(int64) string { return s } }
	loki := newFrontendLoki(t,
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "build", "type": LogTypeBuild, "pod": appv1alpha1.BuildJobName(app.Name, appv1alpha1.BuildRevision(4)) + "-ro111", "level": "info"},
			stamps: []int64{base.Add(10 * time.Second).UnixNano()},
			text:   text(rolloutBuildOut),
		},
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": pod.Name, "level": "info"},
			stamps: []int64{base.Add(45 * time.Second).UnixNano()},
			text:   text(rolloutAppLine),
		},
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "type": LogTypeRequest, "level": "info", "method": "GET", "status": "200"},
			stamps: []int64{base.Add(50 * time.Second).UnixNano()},
			text:   text(rolloutRequest),
		},
	)
	svc := newService(nil, app, pod)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(loki.srv.URL, loki.srv.Client())
	row := DeployProgress{
		ID: "dep-rolloutlines00000001", Generation: 4, Status: "live", Built: true, Commit: "abc1234def5678",
		CreatedAt: base.Add(time.Second), StartedAt: base.Add(2 * time.Second),
		RolloutStartedAt: base.Add(20 * time.Second), WebConcurrencyDefault: 1,
		AppStartedAt: []time.Time{base.Add(25 * time.Second), base.Add(30 * time.Second)},
		AppRestarts:  []InstanceRestart{{At: base.Add(30 * time.Second), ObservedAt: base.Add(30*time.Second + 400*time.Millisecond), Instance: restarted}},
		FinishedAt:   base.Add(40 * time.Second), LiveURLs: []string{"https://web.onbex.co"},
		DetectedHTTPPort: 10000, ReadAt: base.Add(10 * time.Minute),
	}
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{row}, nil }
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	rollout := slices.Concat([]string{rendersDeploying, rendersWebConc1, restartedLine(restarted), rendersLive},
		rendersBlock(rendersURLLine("https://web.onbex.co")), []string{rendersDetectedPortLine(10000), rendersDetectedPortDocs})
	return rolloutLinesFixture{
		svc: svc, schema: schema, cs: connectTestMCP(t, svc),
		start: base.Format(time.RFC3339), end: base.Add(10 * time.Minute).Format(time.RFC3339),
		deploy: row.ID, restarted: restarted, rollout: rollout,
	}
}

// rest reads resource's lines on REST, oldest first, with the filters.
func rolloutREST(t *testing.T, svc *Service, resource, start, end string, filters url.Values) []renderLog {
	t.Helper()
	q := url.Values{"resource": {resource}, "startTime": {start}, "endTime": {end}, "direction": {"forward"}, "limit": {"100"}}
	for k, v := range filters {
		q[k] = v
	}
	return decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode())).Logs
}

func labelOf(l renderLog, name string) string {
	for _, lb := range l.Labels {
		if lb.Name == name {
			return lb.Value
		}
	}
	return ""
}

func TestARolloutLineIsAnAppLineThatNamesNoInstance(t *testing.T) {
	fx := newRolloutLinesFixture(t)
	read := func(filters url.Values) []renderLog {
		t.Helper()
		return rolloutREST(t, fx.svc, rolloutLinesRes, fx.start, fx.end, filters)
	}
	messages := func(lines []renderLog) []string {
		return renderLogMessages(renderLogList{Logs: lines})
	}
	without := func(lines []renderLog, drop ...string) []string {
		return slices.DeleteFunc(messages(lines), func(m string) bool { return slices.Contains(drop, m) })
	}

	// type=app answers the rollout's lines beside the instance's own, each
	// labeled as Render's: resource and type app, and a restart line its
	// instance, with no level.
	app := read(url.Values{"type": {LogTypeApp}})
	if got := without(app, rolloutAppLine); !slices.Equal(got, fx.rollout) {
		t.Fatalf("type=app's platform lines = %q\nwant %q", got, fx.rollout)
	}
	for _, l := range app {
		switch {
		case l.Message == rolloutAppLine:
		case l.Message == restartedLine(fx.restarted):
			if !slices.Equal(labelNames(l), []string{"resource", LabelInstance, LabelType}) || labelOf(l, LabelInstance) != fx.restarted || labelOf(l, LabelType) != LogTypeApp {
				t.Errorf("restart line labels = %+v, want resource, instance %s and type app", l.Labels, fx.restarted)
			}
		default:
			if !slices.Equal(labelNames(l), []string{"resource", LabelType}) || labelOf(l, LabelType) != LogTypeApp {
				t.Errorf("rollout line %q labels = %+v, want resource and type app alone", l.Message, l.Labels)
			}
		}
	}
	if !strings.HasPrefix(app[0].ID, fx.deploy+"-") {
		t.Errorf("a rollout line's id %q, want its deploy's", app[0].ID)
	}

	// instance= reads exactly them, the restart line included, and a read
	// naming no type the request line beside them.
	if got := messages(read(url.Values{"type": {LogTypeApp}, "instance": {""}})); !slices.Equal(got, fx.rollout) {
		t.Errorf("type=app&instance= = %q\nwant %q", got, fx.rollout)
	}
	if got := without(read(url.Values{"instance": {""}}), rolloutRequest); !slices.Equal(got, fx.rollout) {
		t.Errorf("instance= with no type, less the request line = %q\nwant %q", got, fx.rollout)
	}
	// The restarted instance's id reads its own line, and none of them.
	if got := messages(read(url.Values{"instance": {fx.restarted}})); !slices.Equal(got, []string{rolloutAppLine}) {
		t.Errorf("instance=%s = %q, want the instance's own line", fx.restarted, got)
	}
	// type=build and build= read the build's lines alone.
	wantBuild := []string{rolloutBuilding, rolloutBuildOut}
	if got := messages(read(url.Values{"type": {LogTypeBuild}})); !slices.Equal(got, wantBuild) {
		t.Errorf("type=build = %q, want the build's lines %q", got, wantBuild)
	}
	const build = "bld-rolloutlines00000001" // the deploy's build (w6/m1167)
	if got := messages(read(url.Values{"build": {build}})); !slices.Equal(got, wantBuild) {
		t.Errorf("build=%s = %q, want the build's lines %q", build, got, wantBuild)
	}
	if got := messages(read(url.Values{"build": {fx.deploy}})); len(got) != 0 {
		t.Errorf("build=%s = %q, want none: a deploy's id is not its build's", fx.deploy, got)
	}
	// A read naming no type answers both, in time order.
	all := messages(read(nil))
	for _, want := range slices.Concat(wantBuild, fx.rollout, []string{rolloutAppLine, rolloutRequest}) {
		if !slices.Contains(all, want) {
			t.Errorf("a read naming no type misses %q: %q", want, all)
		}
	}

	// GraphQL's row reads type app with no build, and an instance on the
	// restart line alone; MCP answers REST's lines.
	data := runQuery(t, fx.schema, fmt.Sprintf(`{ logs(resource:%q, type:"app", instance:[""], direction:"forward", startTime:%q, endTime:%q) { logs { message type build instance level } } }`,
		rolloutLinesRes, fx.start, fx.end))
	var gql []string
	for _, raw := range data["logs"].(map[string]any)["logs"].([]any) {
		row := raw.(map[string]any)
		gql = append(gql, row["message"].(string))
		instance := ""
		if row["message"] == restartedLine(fx.restarted) {
			instance = fx.restarted
		}
		if row["type"] != LogTypeApp || row["build"] != "" || row["instance"] != instance || row["level"] != "" {
			t.Errorf("GraphQL row %v, want type app, no build or level, instance %q", row, instance)
		}
	}
	if !slices.Equal(gql, fx.rollout) {
		t.Errorf("GraphQL type=app&instance= = %q\nwant %q", gql, fx.rollout)
	}
	res, err := fx.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{rolloutLinesRes}, "type": []string{LogTypeApp}, "instance": []string{""},
		"direction": "forward", "startTime": fx.start, "endTime": fx.end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs: %v %+v", err, res)
	}
	var mcpList renderLogList
	rendertest.DecodeMCPText(t, res, &mcpList)
	if got := renderLogMessages(mcpList); !slices.Equal(got, fx.rollout) {
		t.Errorf("MCP type=app&instance= = %q\nwant %q", got, fx.rollout)
	}

	// /logs/values lists none of them.
	values := func(label string, filters url.Values) []string {
		t.Helper()
		q := url.Values{"resource": {rolloutLinesRes}, "label": {label}, "startTime": {fx.start}, "endTime": {fx.end}}
		for k, v := range filters {
			q[k] = v
		}
		rec := serveREST(fx.svc, http.MethodGet, "/v1/logs/values?"+q.Encode())
		var out []string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("values %s = %d %s", q.Encode(), rec.Code, rec.Body.String())
		}
		return out
	}
	if got := values(LabelType, url.Values{"instance": {""}}); !slices.Equal(got, []string{LogTypeRequest}) {
		t.Errorf("label=type&instance= = %q, want [request]", got)
	}
	if got := values(LabelBuild, nil); !slices.Equal(got, []string{build}) {
		t.Errorf("label=build = %q, want the build's %s", got, build)
	}
	if got := values(LabelInstance, nil); !slices.Equal(got, []string{fx.restarted}) {
		t.Errorf("label=instance = %q, want the instance once", got)
	}
}

// A deploy that ran no build opens with its rollout: every line of it is an
// app line, as Render's platform redeploy's `==> Deploying...` is. A static
// site's whole log is its build's, and a failed build's and a failed
// pre-deploy step's verdict stay build lines.
func TestEachLineOfADeployKeepsItsPhase(t *testing.T) {
	web := progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeWebService}
	types := func(d DeployProgress, pc progressContext) map[string]string {
		out := map[string]string{}
		for _, e := range progressLines(d, pc) {
			out[e.Message] = e.Labels[LabelType]
			if e.Labels[LabelType] == LogTypeApp && e.Labels[LabelBuild] != "" {
				t.Errorf("app line %q names build %s", e.Message, e.Labels[LabelBuild])
			}
		}
		return out
	}
	rollback := nativeRollout("live")
	rollback.Built, rollback.Commit, rollback.Image, rollback.Rollback = false, "", "registry.bex.co/web@sha256:abc", true
	got := types(rollback, web)
	for _, line := range []string{"==> Deploy queued", "==> Deploying image registry.bex.co/web@sha256:abc", rendersWebConc1, rendersLive} {
		if got[line] != LogTypeApp {
			t.Errorf("a rollback's %q type = %q, want app", line, got[line])
		}
	}
	built := types(nativeRollout("live"), web)
	if built[rolloutBuilding] != LogTypeBuild || built[rendersDeploying] != LogTypeApp || built[rendersLive] != LogTypeApp {
		t.Errorf("a built deploy's types = %v, want its build's lines build and its rollout's app", built)
	}
	site := types(nativeRollout("live"), progressContext{repo: rolloutRepo, serviceType: appv1alpha1.TypeStaticSite})
	for line, typ := range site {
		if typ != LogTypeBuild {
			t.Errorf("a static site's %q type = %q, want build", line, typ)
		}
	}
	failed := nativeRollout("build_failed")
	failed.RolloutStartedAt, failed.AppStartedAt, failed.StartCommand, failed.WebConcurrencyDefault = time.Time{}, nil, "", 0
	if got := types(failed, web)["==> Build failed"]; got != LogTypeBuild {
		t.Errorf("a failed build's verdict type = %q, want build", got)
	}
	canceled := nativeRollout("canceled")
	if got := types(canceled, web)["==> Deploy canceled"]; got != LogTypeApp {
		t.Errorf("a cancel during the rollout type = %q, want app", got)
	}
	canceled.RolloutStartedAt = time.Time{}
	if got := types(canceled, web)["==> Deploy canceled"]; got != LogTypeBuild {
		t.Errorf("a cancel before the rollout type = %q, want build", got)
	}
}

// rolloutTail is a service whose deploy row the test moves through its
// statuses while a tail follows it, every line stamped after the tail opened.
type rolloutTail struct {
	svc    *Service
	mu     sync.Mutex
	row    DeployProgress
	soon   func(time.Duration) time.Time
	podID  string
	server string
}

func newRolloutTail(t *testing.T) *rolloutTail {
	t.Helper()
	app := logTenantNSApp("web", logTestWS, rolloutLinesRes)
	app.Spec.Repo = rolloutRepo
	pod := podFor(app.Name, "web-6d9f7c8b5-t4il1")
	pod.Namespace = app.Namespace
	opened := time.Now()
	rt := &rolloutTail{soon: func(d time.Duration) time.Time { return opened.Add(d).UTC() }, podID: projectLogInstance(rolloutLinesRes, pod.Name)}
	rt.svc = newService(map[string][]string{pod.Name: {rt.soon(time.Hour).Format(time.RFC3339Nano) + " " + rolloutAppLine}}, app, pod)
	rt.svc.TailRelistInterval = 10 * time.Millisecond
	rt.row = DeployProgress{ID: "dep-tail", Generation: 4, Status: deployStatusBuildInProgress, Built: true, Commit: "abc1234def5678",
		CreatedAt: rt.soon(30 * time.Minute), StartedAt: rt.soon(31 * time.Minute)}
	rt.svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		return []DeployProgress{rt.row}, nil
	}
	srv := revalidationTestServer(rt.svc)
	t.Cleanup(srv.Close)
	rt.server = srv.URL
	return rt
}

func (rt *rolloutTail) update(change func(*DeployProgress)) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	change(&rt.row)
}

// goLive moves the row through its rollout to live.
func (rt *rolloutTail) goLive() {
	rt.update(func(d *DeployProgress) {
		d.Status, d.RolloutStartedAt, d.WebConcurrencyDefault = "update_in_progress", rt.soon(70*time.Minute), 1
	})
	time.Sleep(50 * time.Millisecond)
	rt.update(func(d *DeployProgress) { d.Status, d.FinishedAt = "live", rt.soon(72*time.Minute) })
}

// collect reads lines until want are all in, then for quiet longer.
func collect(t *testing.T, next func(time.Duration) (renderLog, bool), want []string, quiet time.Duration) []renderLog {
	t.Helper()
	var got []renderLog
	has := func(m string) bool { return slices.ContainsFunc(got, func(l renderLog) bool { return l.Message == m }) }
	deadline := time.Now().Add(5 * time.Second)
	for slices.ContainsFunc(want, func(m string) bool { return !has(m) }) {
		l, ok := next(time.Until(deadline))
		if !ok {
			t.Fatalf("waiting for %q after %q", want, renderLogMessages(renderLogList{Logs: got}))
		}
		got = append(got, l)
	}
	for {
		l, ok := next(quiet)
		if !ok {
			return got
		}
		got = append(got, l)
	}
}

func wsNext(ch <-chan renderLog) func(time.Duration) (renderLog, bool) {
	return func(wait time.Duration) (renderLog, bool) {
		select {
		case l, ok := <-ch:
			return l, ok
		case <-time.After(wait):
			return renderLog{}, false
		}
	}
}

func sseNext(t *testing.T, url string) func(time.Duration) (renderLog, bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE %s: %v %v", url, err, resp)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	ch := make(chan renderLog, 128)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			var l renderLog
			if ok && json.Unmarshal([]byte(data), &l) == nil && l.ID != "" {
				ch <- l
			}
		}
	}()
	return wsNext(ch)
}

// w6/m1166/t002: an app tail, SSE or WebSocket, and one with an empty instance, send
// the rollout's lines as the row earns them, each once and labeled as the
// read labels them. An instance's id follows its pod alone.
func TestAnAppTailSendsTheRolloutLinesAsTheyAreEarned(t *testing.T) {
	want := []string{rendersDeploying, rendersWebConc1, rendersLive}
	for _, tc := range []struct {
		name, query string
		sse         bool
	}{
		{"WebSocket type=app", "type=app", false},
		{"SSE type=app", "type=app", true},
		{"WebSocket instance=", "instance=", false},
		{"WebSocket with no type", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := newRolloutTail(t)
			path := rt.server + "/v1/logs/subscribe?resource=" + rolloutLinesRes + "&" + tc.query
			var next func(time.Duration) (renderLog, bool)
			if tc.sse {
				next = sseNext(t, path)
			} else {
				_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(path, "http"))
				next = wsNext(ch)
			}
			time.Sleep(30 * time.Millisecond)
			rt.goLive()
			got := collect(t, next, want, 150*time.Millisecond)
			var sent []string
			for _, l := range got {
				if !slices.Contains(want, l.Message) {
					continue
				}
				sent = append(sent, l.Message)
				if !slices.Equal(labelNames(l), []string{"resource", LabelType}) || labelOf(l, LabelType) != LogTypeApp {
					t.Errorf("%q labels = %+v, want resource and type app", l.Message, l.Labels)
				}
			}
			if !slices.Equal(sent, want) {
				t.Errorf("sent %q, want %q each once", sent, want)
			}
		})
	}
	t.Run("an instance's id", func(t *testing.T) {
		rt := newRolloutTail(t)
		_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(rt.server, "http")+"/v1/logs/subscribe?resource="+rolloutLinesRes+"&instance="+rt.podID)
		next := wsNext(ch)
		rt.goLive()
		for _, l := range collect(t, next, []string{rolloutAppLine}, 200*time.Millisecond) {
			if l.Message != rolloutAppLine {
				t.Errorf("instance=%s tail sent %q, want the pod's own line alone", rt.podID, l.Message)
			}
		}
	})
}

// cronApp is a cron job whose run history holds a run that succeeded, one
// that exited 2 and one still running, and whose run pods wrote a line each.
func cronApp(base time.Time) (*appv1alpha1.App, []string) {
	app := logTenantNSApp("job", logTestWS, cronLinesRes)
	app.Spec.Type = appv1alpha1.TypeCronJob
	job := appv1alpha1.CronJobName(app.Name)
	two := int32(2)
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	app.Status.Runs = []appv1alpha1.CronRun{
		{Name: job + "-29960002", Status: appv1alpha1.CronRunRunning, StartedAt: at(2 * time.Minute)},
		{Name: job + "-29960001", Status: appv1alpha1.CronRunFailed, StartedAt: at(time.Minute), FinishedAt: at(time.Minute + 5*time.Second),
			FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: &two},
		{Name: job + "-29960000", Status: appv1alpha1.CronRunSucceeded, StartedAt: at(0), FinishedAt: at(8 * time.Second)},
	}
	return app, []string{job + "-29960000-aaaaa", job + "-29960001-bbbbb"}
}

var (
	rendersRunStarted   = renderlog.PlatformStep.Line("Cron job run started")
	rendersRunSucceeded = renderlog.PlatformSuccess.Line("Cron job run finished successfully")
	runFailedLine       = "==> Cron job run failed: exited with status 2"
)

// w6/m1166/t003: a cron job's runs write Render's run lines, app lines that name no
// instance: a read naming no type, type=app and instance= answer them, an
// instance= read nothing else, and a run's own instance, type=build and
// /logs/values none of them.
func TestACronJobsRunsAreNarratedAsRendersAre(t *testing.T) {
	base := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	app, pods := cronApp(base)
	text := func(s string) func(int64) string { return func(int64) string { return s } }
	loki := newFrontendLoki(t,
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": pods[0], "level": "info"},
			stamps: []int64{base.Add(5 * time.Second).UnixNano()},
			text:   text("run 1 output"),
		},
		fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": pods[1], "level": "info"},
			stamps: []int64{base.Add(time.Minute + 3*time.Second).UnixNano()},
			text:   text("run 2 output"),
		},
	)
	svc := newService(nil, app)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(loki.srv.URL, loki.srv.Client())
	start, end := base.Add(-time.Minute).Format(time.RFC3339), base.Add(10*time.Minute).Format(time.RFC3339)
	read := func(filters url.Values) []renderLog {
		t.Helper()
		return rolloutREST(t, svc, cronLinesRes, start, end, filters)
	}
	runLines := []string{rendersRunStarted, rendersRunSucceeded, rendersRunStarted, runFailedLine, rendersRunStarted}
	all := []string{rendersRunStarted, "run 1 output", rendersRunSucceeded, rendersRunStarted, "run 2 output", runFailedLine, rendersRunStarted}

	for name, filters := range map[string]url.Values{"no type": nil, "type=app": {"type": {LogTypeApp}}} {
		got := read(filters)
		if msgs := renderLogMessages(renderLogList{Logs: got}); !slices.Equal(msgs, all) {
			t.Errorf("%s = %q\nwant %q", name, msgs, all)
		}
		for _, l := range got {
			if slices.Contains(runLines, l.Message) && (!slices.Equal(labelNames(l), []string{"resource", LabelType}) || labelOf(l, LabelType) != LogTypeApp) {
				t.Errorf("%s: run line %q labels = %+v, want resource and type app alone", name, l.Message, l.Labels)
			}
		}
	}
	if got := renderLogMessages(renderLogList{Logs: read(url.Values{"instance": {""}})}); !slices.Equal(got, runLines) {
		t.Errorf("instance= = %q\nwant the run lines alone %q", got, runLines)
	}
	if got := renderLogMessages(renderLogList{Logs: read(url.Values{"instance": {projectLogInstance(cronLinesRes, pods[0])}})}); !slices.Equal(got, []string{"run 1 output"}) {
		t.Errorf("a run's instance = %q, want its own line alone", got)
	}
	if got := read(url.Values{"type": {LogTypeBuild}}); len(got) != 0 {
		t.Errorf("type=build = %q, want none", renderLogMessages(renderLogList{Logs: got}))
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+url.Values{"resource": {cronLinesRes}, "label": {LabelType}, "instance": {""}, "startTime": {start}, "endTime": {end}}.Encode())
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("label=type&instance= = %d %s, want []", rec.Code, rec.Body)
	}

	// GraphQL and MCP answer REST's lines.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	data := runQuery(t, schema, fmt.Sprintf(`{ logs(resource:%q, instance:[""], direction:"forward", startTime:%q, endTime:%q) { logs { message type instance } } }`, cronLinesRes, start, end))
	var gql []string
	for _, raw := range data["logs"].(map[string]any)["logs"].([]any) {
		row := raw.(map[string]any)
		gql = append(gql, row["message"].(string))
		if row["type"] != LogTypeApp || row["instance"] != "" {
			t.Errorf("GraphQL run row %v, want type app and no instance", row)
		}
	}
	if !slices.Equal(gql, runLines) {
		t.Errorf("GraphQL instance= = %q\nwant %q", gql, runLines)
	}
	res, err := connectTestMCP(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{cronLinesRes}, "instance": []string{""}, "direction": "forward", "startTime": start, "endTime": end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs: %v %+v", err, res)
	}
	var mcpList renderLogList
	rendertest.DecodeMCPText(t, res, &mcpList)
	if got := renderLogMessages(mcpList); !slices.Equal(got, runLines) {
		t.Errorf("MCP instance= = %q\nwant %q", got, runLines)
	}
}

// w6/394: a cron job's deploy closes as Render's does. After its build's lines
// come `==> Deploying...` and `==> Your service is live 🎉`, app lines labeled
// resource and type app alone (a Node cron job's deploy, read live and
// read-only on the reference account, 2026-12-24). REST, GraphQL, MCP and an
// app tail answer them; type=build reads the build's lines alone.
func TestACronJobsDeployClosesAsRendersDoes(t *testing.T) {
	base := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	app := logTenantNSApp("job", logTestWS, cronLinesRes)
	app.Spec.Type, app.Spec.Repo = appv1alpha1.TypeCronJob, rolloutRepo
	svc := newService(nil, app)
	svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
	var mu sync.Mutex
	row := DeployProgress{
		ID: "dep-cronclose000000001", Generation: 3, Status: "live", Built: true, Commit: "abc1234def5678",
		CreatedAt: base.Add(time.Second), StartedAt: base.Add(2 * time.Second),
		RolloutStartedAt: base.Add(40*time.Second + 600*time.Millisecond),
		FinishedAt:       base.Add(40*time.Second + 900*time.Millisecond), ReadAt: base.Add(10 * time.Minute),
	}
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		mu.Lock()
		defer mu.Unlock()
		return []DeployProgress{row}, nil
	}
	start, end := base.Format(time.RFC3339), base.Add(10*time.Minute).Format(time.RFC3339)
	closing := []string{rendersDeploying, rendersLive}
	read := func(filters url.Values) []renderLog {
		t.Helper()
		return rolloutREST(t, svc, cronLinesRes, start, end, filters)
	}
	appLines := func(name string, lines []renderLog) {
		t.Helper()
		var got []string
		for _, l := range lines {
			if l.Message == rolloutBuilding {
				continue
			}
			got = append(got, l.Message)
			if !slices.Equal(labelNames(l), []string{"resource", LabelType}) || labelOf(l, LabelType) != LogTypeApp {
				t.Errorf("%s: %q labels = %+v, want resource and type app alone", name, l.Message, l.Labels)
			}
		}
		if !slices.Equal(got, closing) {
			t.Errorf("%s = %q\nwant %q", name, got, closing)
		}
	}
	appLines("type=app", read(url.Values{"type": {LogTypeApp}}))
	appLines("instance=", read(url.Values{"instance": {""}}))
	if got := renderLogMessages(renderLogList{Logs: read(nil)}); !slices.Equal(got, slices.Concat([]string{rolloutBuilding}, closing)) {
		t.Errorf("a read naming no type = %q, want the build's line then %q", got, closing)
	}
	if got := renderLogMessages(renderLogList{Logs: read(url.Values{"type": {LogTypeBuild}})}); !slices.Equal(got, []string{rolloutBuilding}) {
		t.Errorf("type=build = %q, want the build's line alone", got)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	data := runQuery(t, schema, fmt.Sprintf(`{ logs(resource:%q, type:"app", direction:"forward", startTime:%q, endTime:%q) { logs { message type build instance } } }`, cronLinesRes, start, end))
	var gql []string
	for _, raw := range data["logs"].(map[string]any)["logs"].([]any) {
		r := raw.(map[string]any)
		gql = append(gql, r["message"].(string))
		if r["type"] != LogTypeApp || r["build"] != "" || r["instance"] != "" {
			t.Errorf("GraphQL row %v, want type app, no build and no instance", r)
		}
	}
	if !slices.Equal(gql, closing) {
		t.Errorf("GraphQL type=app = %q\nwant %q", gql, closing)
	}
	res, err := connectTestMCP(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{cronLinesRes}, "type": []string{LogTypeApp}, "direction": "forward", "startTime": start, "endTime": end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs: %v %+v", err, res)
	}
	var mcpList renderLogList
	rendertest.DecodeMCPText(t, res, &mcpList)
	appLines("MCP type=app", mcpList.Logs)

	// An app tail sends both as the deploy earns them, each once.
	opened := time.Now().UTC()
	mu.Lock()
	row = DeployProgress{ID: row.ID, Generation: 4, Status: deployStatusBuildInProgress, Built: true, Commit: row.Commit,
		CreatedAt: opened.Add(30 * time.Minute), StartedAt: opened.Add(31 * time.Minute)}
	mu.Unlock()
	svc.TailRelistInterval = 10 * time.Millisecond
	srv := revalidationTestServer(svc)
	t.Cleanup(srv.Close)
	for _, tail := range []struct {
		name string
		next func() func(time.Duration) (renderLog, bool)
	}{
		{"WebSocket type=app", func() func(time.Duration) (renderLog, bool) {
			_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+cronLinesRes+"&type=app")
			return wsNext(ch)
		}},
		{"SSE type=app", func() func(time.Duration) (renderLog, bool) {
			return sseNext(t, srv.URL+"/v1/logs/subscribe?resource="+cronLinesRes+"&type=app")
		}},
	} {
		mu.Lock()
		row.Status, row.RolloutStartedAt, row.FinishedAt = deployStatusBuildInProgress, time.Time{}, time.Time{}
		mu.Unlock()
		next := tail.next()
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		row.Status, row.RolloutStartedAt, row.FinishedAt = "live", opened.Add(40*time.Minute), opened.Add(40*time.Minute+300*time.Millisecond)
		mu.Unlock()
		appLines(tail.name, collect(t, next, closing, 150*time.Millisecond))
	}
}

// A run's ending is read from its record: Render's line for a success, and
// bex's own for a failure, a cancel and a run still going, which writes none.
func TestACronRunsEndingNamesHowItEnded(t *testing.T) {
	two, one := int32(2), int32(1)
	for _, c := range []struct {
		run  appv1alpha1.CronRun
		want string
	}{
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunSucceeded}, rendersRunSucceeded},
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: &two}, runFailedLine},
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonOOMKilled, ExitCode: &one}, cronRunFailedLine},
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunFailed, FailureReason: appv1alpha1.CronRunReasonDeadlineExceeded}, cronRunFailedLine},
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunCanceled}, cronRunCanceledLine},
		{appv1alpha1.CronRun{Status: appv1alpha1.CronRunRunning}, ""},
	} {
		if got := cronRunEnding(c.run); got != c.want {
			t.Errorf("%s %s: ending = %q, want %q", c.run.Status, c.run.FailureReason, got, c.want)
		}
	}
	// A run that never started writes no line; a finish in whole seconds is
	// held at the close of its second, after the run's own output.
	started := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	lines := cronRunLines([]appv1alpha1.CronRun{
		{Name: "job-1", Status: appv1alpha1.CronRunCanceled, FinishedAt: started.Format(time.RFC3339)},
		{Name: "job-2", Status: appv1alpha1.CronRunSucceeded, StartedAt: started.Format(time.RFC3339), FinishedAt: started.Add(8 * time.Second).Format(time.RFC3339)},
	})
	if len(lines) != 2 || lines[1].Timestamp != started.Add(9*time.Second-time.Nanosecond).Format(time.RFC3339Nano) {
		t.Fatalf("run lines = %+v, want the second run's two, its finish held to the close of its second", lines)
	}
	if lines[0].idOwner != ids.Derive(ids.CronRun, "job-2") {
		t.Errorf("a run line's id names %q, want the run's public id", lines[0].idOwner)
	}
}

// w6/393: a read of a window holding runs status.runs has let go of writes
// their run lines from the runs' facts, as Render's log carries every run's
// for as long as it keeps the logs. The source is asked for the read's own
// window, direction and limit; a run both name reads its lines once, from
// status; a source that fails reads status alone. It is also told the lines the
// read's filters drop, and is asked nothing when they drop them all
// (w3-routine/341).
func TestACronJobsLetGoRunsReadTheirLines(t *testing.T) {
	base := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	app, _ := cronApp(base)
	job := appv1alpha1.CronJobName(app.Name)
	at := func(d time.Duration) string { return base.Add(d).Format(time.RFC3339) }
	three := int32(3)
	dayBefore := []appv1alpha1.CronRun{
		{Name: job + "-29958560", Status: appv1alpha1.CronRunSucceeded, StartedAt: at(-24 * time.Hour), FinishedAt: at(-24*time.Hour + 6*time.Second)},
		{Name: job + "-29958561", Status: appv1alpha1.CronRunFailed, StartedAt: at(-24*time.Hour + time.Minute), FinishedAt: at(-24*time.Hour + time.Minute + 2*time.Second),
			FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: &three},
	}
	type call struct {
		resource   string
		since, end time.Time
		forward    bool
		limit      int
		dropped    store.CronRunLinesDropped
	}
	var calls []call
	var sourceErr error
	svc := newService(nil, app)
	loki := newFrontendLoki(t)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.CronRuns = func(_ context.Context, resource string, since, end time.Time, forward bool, limit int, dropped store.CronRunLinesDropped) ([]appv1alpha1.CronRun, error) {
		calls = append(calls, call{resource, since, end, forward, limit, dropped})
		if sourceErr != nil {
			return nil, sourceErr
		}
		// The facts also hold the runs status still carries.
		return append(slices.Clone(dayBefore), app.Status.Runs[1:]...), nil
	}
	read := func(start, end time.Time, filters url.Values) []string {
		t.Helper()
		return renderLogMessages(renderLogList{Logs: rolloutREST(t, svc, cronLinesRes, start.Format(time.RFC3339), end.Format(time.RFC3339), filters)})
	}

	yesterday, yesterdayEnd := base.Add(-25*time.Hour), base.Add(-23*time.Hour)
	want := []string{rendersRunStarted, rendersRunSucceeded, rendersRunStarted, "==> Cron job run failed: exited with status 3"}
	if got := read(yesterday, yesterdayEnd, url.Values{"instance": {""}}); !slices.Equal(got, want) {
		t.Fatalf("the day before's instance= = %q\nwant the let-go runs' lines %q", got, want)
	}
	if len(calls) != 1 || calls[0].resource != cronLinesRes || !calls[0].since.Equal(yesterday) || !calls[0].end.Equal(yesterdayEnd) || !calls[0].forward || calls[0].limit < 100 || !reflect.DeepEqual(calls[0].dropped, store.CronRunLinesDropped{}) {
		t.Errorf("the source was asked %+v, want the read's resource, window, direction and limit once", calls)
	}
	calls = nil
	if got := read(yesterday, yesterdayEnd, url.Values{"instance": {""}, "direction": {"backward"}}); len(got) != len(want) || len(calls) != 1 || calls[0].forward {
		t.Errorf("a backward read = %q, asking %+v; want the same lines, the source asked for the newest", got, calls)
	}

	calls = nil
	failed := store.CronRunLinesDropped{Starts: true, Endings: []string{appv1alpha1.CronRunSucceeded, appv1alpha1.CronRunCanceled}}
	if got := read(yesterday, yesterdayEnd, url.Values{"instance": {""}, "text": {"Failed"}}); !slices.Equal(got, want[3:]) || len(calls) != 1 || !reflect.DeepEqual(calls[0].dropped, failed) {
		t.Errorf("a search for Failed = %q, asking %+v\nwant %q, asking once for the failures alone", got, calls, want[3:])
	}
	calls = nil
	for _, filters := range []url.Values{{"instance": {""}, "text": {"disk full"}}, {"instance": {""}, "level": {"error"}}} {
		if got := read(yesterday, yesterdayEnd, filters); len(got) != 0 || len(calls) != 0 {
			t.Errorf("%v, which no run line matches = %q, asking %+v; want none and no read of the source", filters, got, calls)
		}
	}

	// Status's runs read their lines once, beside none of the day before's.
	today, todayEnd := base.Add(-time.Minute), base.Add(10*time.Minute)
	statusLines := []string{rendersRunStarted, rendersRunSucceeded, rendersRunStarted, runFailedLine, rendersRunStarted}
	if got := read(today, todayEnd, url.Values{"instance": {""}}); !slices.Equal(got, statusLines) {
		t.Errorf("today's instance= = %q\nwant status's runs' lines once %q", got, statusLines)
	}

	sourceErr = errors.New("store down")
	if got := read(today, todayEnd, url.Values{"instance": {""}}); !slices.Equal(got, statusLines) {
		t.Errorf("a failing source's today = %q, want status's lines %q", got, statusLines)
	}
	if got := read(yesterday, yesterdayEnd, url.Values{"instance": {""}}); len(got) != 0 {
		t.Errorf("a failing source's day before = %q, want none", got)
	}
}

// What a read tells the source its filters drop is what they drop of the lines
// its runs would write, however a run ended (w3-routine/341).
func TestTheRunLinesAReadDropsAreTheOnesItsFiltersDrop(t *testing.T) {
	started := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
	var runs []appv1alpha1.CronRun
	add := func(status, reason string, code *int32) {
		runs = append(runs, appv1alpha1.CronRun{Name: "job-1", Status: status, FailureReason: reason, ExitCode: code,
			StartedAt: started.Format(time.RFC3339), FinishedAt: started.Add(time.Minute).Format(time.RFC3339)})
	}
	add(appv1alpha1.CronRunSucceeded, "", nil)
	add(appv1alpha1.CronRunCanceled, "", nil)
	for _, reason := range []string{"", appv1alpha1.CronRunReasonNonZeroExit, appv1alpha1.CronRunReasonOOMKilled, appv1alpha1.CronRunReasonEvicted,
		appv1alpha1.CronRunReasonDeadlineExceeded, appv1alpha1.CronRunReasonImagePullFailed} {
		add(appv1alpha1.CronRunFailed, reason, nil)
		for _, code := range []int32{0, 1, 3, 13, 137, 255} {
			add(appv1alpha1.CronRunFailed, reason, &code)
		}
	}
	for _, q := range []LogQuery{
		{},
		{Search: []string{"started"}},
		{Search: []string{"finished"}},
		{Search: []string{"failed"}},
		{Search: []string{"/run failed$/"}},
		{Search: []string{"exited with status 3"}},
		{Search: []string{"/status 1/", "canceled"}},
		{Search: []string{"nothing a run writes"}},
		{Level: []string{"error"}},
		{Level: []string{"error"}, negated: []string{LabelLevel}},
	} {
		q, narrates := q.normalized().narrating()
		if !narrates {
			t.Fatalf("%q %q narrates no line", q.Search, q.Level)
		}
		dropped, keeps := q.cronRunLinesDropped()
		kept := false
		for _, run := range runs {
			lines := cronRunLines([]appv1alpha1.CronRun{run})
			if len(lines) != 2 {
				t.Fatalf("%+v writes %d lines, want its start and its ending", run, len(lines))
			}
			ending := slices.Contains(dropped.Endings, run.Status)
			if run.FailureReason == appv1alpha1.CronRunReasonNonZeroExit && run.ExitCode != nil {
				ending = slices.Contains(dropped.ExitCodes, *run.ExitCode)
			}
			for i, told := range []bool{dropped.Starts, ending} {
				keep := q.keepFilters(lines[i])
				kept = kept || keep
				if keep == told {
					t.Errorf("%q %q: %q is kept %v, and the source is told it is dropped %v", q.Search, q.Level, lines[i].Message, keep, told)
				}
			}
		}
		if keeps != kept {
			t.Errorf("%q %q keeps a run line %v, reported %v", q.Search, q.Level, kept, keeps)
		}
	}
}

// A search of an app's lines whose scan runs out of time still reads the run
// lines of the part it covered, so following its pages finds each once
// (w3-routine/341).
func TestASearchCutShortKeepsItsRunLines(t *testing.T) {
	base := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	app, _ := cronApp(base)
	svc := newService(nil, app)
	since, end := base.Add(-time.Minute), base.Add(10*time.Minute)
	edge := base.Add(90 * time.Second) // after the second run ended
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		if q.Since.Before(edge) && q.End.After(edge) {
			return nil, &ScanIncompleteError{ScannedTo: edge}
		}
		return nil, nil
	}
	for _, direction := range []string{DirectionForward, DirectionBackward} {
		q := LogQuery{Types: []string{LogTypeApp}, Search: []string{"cron job run"}, Direction: direction, Since: since, End: end}
		var got []string
		pages := 0
		for more := true; more && pages < 5; pages++ {
			page, err := svc.queryLogPage(context.Background(), []string{cronLinesRes}, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range page.Entries {
				got = append(got, e.Message)
			}
			more = page.HasMore
			q.Since, _ = time.Parse(time.RFC3339Nano, page.NextStartTime)
			q.End, _ = time.Parse(time.RFC3339Nano, page.NextEndTime)
		}
		want := []string{rendersRunStarted, rendersRunSucceeded, rendersRunStarted, runFailedLine, rendersRunStarted}
		if direction == DirectionBackward {
			slices.Reverse(want)
		}
		if !slices.Equal(got, want) || pages != 2 {
			t.Errorf("%s: %d pages read %q\nwant two reading %q", direction, pages, got, want)
		}
	}
}

// An app tail of a cron job sends a run's started line when the run starts
// and its ending when the run ends, as the operator records them.
func TestACronJobsAppTailSendsEachRunAsItRuns(t *testing.T) {
	opened := time.Now().UTC()
	app, _ := cronApp(opened)
	app.Status.Runs = nil
	svc := newService(nil, app)
	svc.TailRelistInterval = 10 * time.Millisecond
	srv := revalidationTestServer(svc)
	t.Cleanup(srv.Close)
	_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+cronLinesRes+"&type=app")
	next := wsNext(ch)
	setRuns := func(runs ...appv1alpha1.CronRun) {
		t.Helper()
		var cur appv1alpha1.App
		if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		cur.Status.Runs = runs
		if err := svc.Client.Update(context.Background(), &cur); err != nil {
			t.Fatal(err)
		}
	}
	job := appv1alpha1.CronJobName(app.Name) + "-30000000"
	run := appv1alpha1.CronRun{Name: job, Status: appv1alpha1.CronRunRunning, StartedAt: opened.Add(time.Minute).Format(time.RFC3339)}
	setRuns(run)
	if got := collect(t, next, []string{rendersRunStarted}, 100*time.Millisecond); len(got) != 1 {
		t.Fatalf("a started run's tail sent %q, want its started line once", renderLogMessages(renderLogList{Logs: got}))
	}
	run.Status, run.FinishedAt = appv1alpha1.CronRunSucceeded, opened.Add(2*time.Minute).Format(time.RFC3339)
	setRuns(run)
	got := collect(t, next, []string{rendersRunSucceeded}, 100*time.Millisecond)
	if len(got) != 1 || !slices.Equal(labelNames(got[0]), []string{"resource", LabelType}) {
		t.Fatalf("an ended run's tail sent %+v, want its ending once, labeled resource and type", got)
	}
}

// A run that waited for another starts in the second that one ends. Both
// moments are in whole seconds, so its started line is held after the other's
// ending, and before its own output (w3-routine/336).
func TestACronRunThatWaitedStartsAfterTheOneBeforeIt(t *testing.T) {
	base := time.Date(2026, 12, 30, 13, 14, 6, 0, time.UTC)
	touch := base.Add(90 * time.Second)
	job := appv1alpha1.CronJobName("job")
	stamp := func(at time.Time) string { return at.Format(time.RFC3339Nano) }
	const firstOut, secondOut = "first run's output", "second run's output"
	for _, c := range []struct {
		name          string
		first, second string // the runs' Job names
		status        string
		finished      time.Time // the first run's
		container     time.Time // when the second run's container started
		firstAt       time.Time // when each run wrote its line
		secondAt      time.Time
		want          []string
	}{
		{"two scheduled runs", job + "-29960000", job + "-29960001", appv1alpha1.CronRunSucceeded, touch, touch.Add(time.Second),
			touch.Add(900 * time.Millisecond), touch.Add(1100 * time.Millisecond),
			[]string{rendersRunStarted, firstOut, rendersRunSucceeded, rendersRunStarted, secondOut}},
		{"a scheduled run after a manual one", job + "-manual-1", job + "-29960001", appv1alpha1.CronRunSucceeded, touch, time.Time{},
			touch.Add(900 * time.Millisecond), touch.Add(1100 * time.Millisecond),
			[]string{rendersRunStarted, firstOut, rendersRunSucceeded, rendersRunStarted, secondOut}},
		{"a manual run after the one it canceled", job + "-29960000", job + "-manual-1", appv1alpha1.CronRunCanceled, touch.Add(345678901), touch,
			touch.Add(300 * time.Millisecond), touch.Add(900 * time.Millisecond),
			[]string{rendersRunStarted, firstOut, cronRunCanceledLine, rendersRunStarted, secondOut}},
		// Nothing says which came first within the second: a start never reads
		// after its own run's output.
		{"a run whose container started in that second too", job + "-29960000", job + "-29960001", appv1alpha1.CronRunSucceeded, touch, touch,
			touch.Add(100 * time.Millisecond), touch.Add(900 * time.Millisecond),
			[]string{rendersRunStarted, rendersRunStarted, firstOut, secondOut, rendersRunSucceeded}},
	} {
		t.Run(c.name, func(t *testing.T) {
			first := appv1alpha1.CronRun{Name: c.first, Status: c.status, StartedAt: stamp(base), FinishedAt: stamp(c.finished)}
			second := appv1alpha1.CronRun{Name: c.second, Status: appv1alpha1.CronRunRunning, StartedAt: stamp(touch)}
			if !c.container.IsZero() {
				second.ContainerStartedAt = stamp(c.container)
			}
			app, _ := cronApp(base)
			app.Status.Runs = []appv1alpha1.CronRun{second, first} // newest first, as the operator keeps them
			output := func(run, text string, at time.Time) fakeStream {
				return fakeStream{
					labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": run + "-aaaaa", "level": "info"},
					stamps: []int64{at.UnixNano()},
					text:   func(int64) string { return text },
				}
			}
			loki := newFrontendLoki(t, output(c.first, firstOut, c.firstAt), output(c.second, secondOut, c.secondAt))
			svc := newService(nil, app)
			svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
			start, end := base.Add(-time.Minute), base.Add(10*time.Minute)
			all := rolloutREST(t, svc, cronLinesRes, stamp(start), stamp(end), nil)
			if got := renderLogMessages(renderLogList{Logs: all}); !slices.Equal(got, c.want) {
				t.Fatalf("the log reads %q\nwant %q", got, c.want)
			}
			// A held start keeps the id it has while nothing holds it.
			seen := map[string]bool{}
			for _, l := range all {
				seen[l.ID] = true
			}
			for _, run := range app.Status.Runs {
				if id := logID(cronRunLines([]appv1alpha1.CronRun{run})[0]); !seen[id] {
					t.Errorf("the started line of %s alone has the id %q, which the log read does not", run.Name, id)
				}
			}
			// One line at a time, either way, reads each line once.
			for _, direction := range []string{DirectionForward, DirectionBackward} {
				var paged []renderLog
				from, to := stamp(start), stamp(end)
				for range len(all) + 2 {
					q := url.Values{"resource": {cronLinesRes}, "startTime": {from}, "endTime": {to}, "direction": {direction}, "limit": {"1"}}
					rec := serveREST(svc, http.MethodGet, "/v1/logs?"+q.Encode())
					var page renderLogList
					if err := json.Unmarshal(rec.Body.Bytes(), &page); rec.Code != http.StatusOK || err != nil {
						t.Fatalf("GET /v1/logs?%s = %d %s", q.Encode(), rec.Code, rec.Body)
					}
					paged = append(paged, page.Logs...)
					if !page.HasMore {
						break
					}
					from, to = page.NextStartTime, page.NextEndTime
				}
				if direction == DirectionBackward {
					slices.Reverse(paged)
				}
				if got := renderLogMessages(renderLogList{Logs: paged}); !slices.Equal(got, c.want) {
					t.Errorf("%s, one line at a time = %q\nwant %q", direction, got, c.want)
				}
			}
		})
	}
}

// Runs that start and end within one second read one after another, each with
// its own ending, however the endings are stamped, and no ending holds a start
// of another second (w3-routine/336).
func TestCronRunLinesReadsEachRunOfASecondAfterTheOneBeforeIt(t *testing.T) {
	base := time.Date(2026, 12, 30, 13, 15, 36, 0, time.UTC)
	run := func(name, status string, started, finished time.Duration) appv1alpha1.CronRun {
		return appv1alpha1.CronRun{Name: name, Status: status,
			StartedAt: base.Add(started).Format(time.RFC3339Nano), FinishedAt: base.Add(finished).Format(time.RFC3339Nano)}
	}
	for _, c := range []struct {
		name string
		runs []appv1alpha1.CronRun // newest first, as the operator keeps them
		want string                // each line's run, + its start and - its end
	}{
		{"each canceled", []appv1alpha1.CronRun{
			run("a", appv1alpha1.CronRunCanceled, 0, 900*time.Millisecond),
			run("c", appv1alpha1.CronRunCanceled, 0, 600*time.Millisecond),
			run("b", appv1alpha1.CronRunCanceled, -time.Minute, 300*time.Millisecond),
		}, "+b -b +c -c +a -a"},
		{"each ended by itself", []appv1alpha1.CronRun{
			run("a", appv1alpha1.CronRunFailed, 0, time.Second),
			run("c", appv1alpha1.CronRunSucceeded, 0, 0),
			run("b", appv1alpha1.CronRunSucceeded, -time.Minute, 0),
		}, "+b -b +c -c +a -a"},
		{"canceled in the second the one before ended by itself", []appv1alpha1.CronRun{
			run("a", appv1alpha1.CronRunCanceled, 0, 600*time.Millisecond),
			run("b", appv1alpha1.CronRunSucceeded, -time.Minute, 0),
		}, "+b -b +a -a"},
		{"started before the other's last second", []appv1alpha1.CronRun{
			run("a", appv1alpha1.CronRunSucceeded, -time.Second, time.Minute),
			run("b", appv1alpha1.CronRunCanceled, -time.Minute, 600*time.Millisecond),
		}, "+b +a -b -a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			names := map[string]string{}
			for _, r := range c.runs {
				names[ids.Derive(ids.CronRun, r.Name)] = r.Name
			}
			var got []string
			for _, l := range cronRunLines(c.runs) {
				sign := "-"
				if l.Message == rendersRunStarted {
					sign = "+"
				}
				got = append(got, sign+names[l.idOwner])
			}
			if got := strings.Join(got, " "); got != c.want {
				t.Errorf("the runs read %s, want %s", got, c.want)
			}
		})
	}
}

// The live tail sends the two in the same order, and neither twice when the
// operator records the start before the ending it follows (w3-routine/336).
func TestACronJobsAppTailSendsARunThatWaitedAfterTheOneBeforeIt(t *testing.T) {
	opened := time.Now().UTC().Truncate(time.Second)
	touch := opened.Add(2 * time.Minute)
	stamp := func(at time.Time) string { return at.Format(time.RFC3339) }
	job := appv1alpha1.CronJobName("job")
	running := appv1alpha1.CronRun{Name: job + "-manual-1", Status: appv1alpha1.CronRunRunning, StartedAt: stamp(opened.Add(time.Minute))}
	ended := running
	ended.Status, ended.FinishedAt = appv1alpha1.CronRunSucceeded, stamp(touch)
	next := appv1alpha1.CronRun{Name: job + "-29960001", Status: appv1alpha1.CronRunRunning, StartedAt: stamp(touch)}
	for _, c := range []struct {
		name  string
		steps [][]appv1alpha1.CronRun // status.runs, one record after another
		sent  [][]string              // what the tail sends for each
	}{
		{"both recorded at once", [][]appv1alpha1.CronRun{{running}, {next, ended}},
			[][]string{{rendersRunStarted}, {rendersRunSucceeded, rendersRunStarted}}},
		{"the start recorded first", [][]appv1alpha1.CronRun{{running}, {next, running}, {next, ended}},
			[][]string{{rendersRunStarted}, {rendersRunStarted}, {rendersRunSucceeded}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, _ := cronApp(opened)
			app.Status.Runs = nil
			svc := newService(nil, app)
			svc.TailRelistInterval = 10 * time.Millisecond
			srv := revalidationTestServer(svc)
			t.Cleanup(srv.Close)
			_, ch := dialLogWS(t, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/logs/subscribe?resource="+cronLinesRes+"&type=app")
			tail := wsNext(ch)
			for i, runs := range c.steps {
				var cur appv1alpha1.App
				if err := svc.Client.Get(context.Background(), client.ObjectKeyFromObject(app), &cur); err != nil {
					t.Fatal(err)
				}
				cur.Status.Runs = runs
				if err := svc.Client.Update(context.Background(), &cur); err != nil {
					t.Fatal(err)
				}
				got := renderLogMessages(renderLogList{Logs: collect(t, tail, c.sent[i], 100*time.Millisecond)})
				if !slices.Equal(got, c.sent[i]) {
					t.Fatalf("record %d: the tail sent %q, want %q", i+1, got, c.sent[i])
				}
			}
		})
	}
}
