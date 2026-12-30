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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1166: Render's read of a web service answers its rollout's lines as app
// lines labeled `resource` and `type: app` alone, and `==> Instance <id>
// restarted` with that instance beside them and no level; a cron job's
// `==> Cron job run started` and `==> Cron job run finished successfully`
// the same way (read live and read-only on the reference account,
// 2026-12-24). type=app, a read naming no type and `instance=` read them;
// type=build, build= and the restarted instance's id none; `label=type&
// instance=` lists none of them. This drives it through NewServer, Render's
// OpenAPI validator, the Loki query builders, GraphQL and MCP.
func TestARolloutsAndACronJobsPlatformLinesReadAsRendersDo(t *testing.T) {
	at := settledHour()
	ws, srvID, crnID, depID := "tea-a", ids.New(ids.Service), ids.New(ids.CronJob), ids.New(ids.Deploy)
	buildID, _ := ids.Rekind(ids.Build, depID) // the deploy's build (w6/m1167)
	web := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{core.LabelTenant: ws, store.LabelAppID: srvID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "https://github.com/bex-co/sample", Branch: "main"},
	}
	cronJob := appv1alpha1.CronJobName("job")
	two := int32(2)
	stamp := func(d time.Duration) string { return at.Add(d).Format(time.RFC3339) }
	cron := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "job", Namespace: "default", Labels: map[string]string{core.LabelTenant: ws, store.LabelAppID: crnID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
		Status: appv1alpha1.AppStatus{Runs: []appv1alpha1.CronRun{
			{Name: cronJob + "-29999901", Status: appv1alpha1.CronRunFailed, StartedAt: stamp(2 * time.Minute), FinishedAt: stamp(2*time.Minute + 5*time.Second),
				FailureReason: appv1alpha1.CronRunReasonNonZeroExit, ExitCode: &two},
			{Name: cronJob + "-29999900", Status: appv1alpha1.CronRunSucceeded, StartedAt: stamp(time.Minute), FinishedAt: stamp(time.Minute + 8*time.Second)},
		}},
	}
	appPod := "web-5d8f7c9b4-q2w9z"
	restarted := ids.ServiceInstanceID(srvID, appPod)
	started, rollout, restartAt, finished := at.Add(5*time.Second), at.Add(20*time.Second), at.Add(30*time.Second), at.Add(40*time.Second)
	deployStore := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{srvID: {{
			ID: depID, AppID: srvID, Generation: 2, Status: store.DeployLive,
			Repo: web.Spec.Repo, Branch: "main", Commit: "abc1234def5678",
			CreatedAt: at, StartedAt: &started, FinishedAt: &finished,
			Rollout: store.DeployRollout{StartedAt: &rollout, WebConcurrency: 1,
				AppStarts:   []time.Time{rollout.Add(5 * time.Second).Truncate(time.Second), restartAt},
				AppRestarts: []store.AppRestart{{At: restartAt, ObservedAt: restartAt.Add(400 * time.Millisecond), Instance: restarted}}},
			LiveURLs: []string{"https://web.onbex.co"},
		}}}},
		built: map[string]bool{depID: true},
	}
	const (
		buildLine = "yarn install v1.22.22"
		appLine   = "Server listening on 10000"
		runLine   = "run output"
	)
	streamOf := func(app *appv1alpha1.App, labels map[string]string, lines ...stubLine) stubStream {
		labels["namespace"], labels["app"], labels["app_id"] = "default", app.Name, app.Labels[store.LabelAppID]
		return stubStream{labels: labels, lines: lines}
	}
	access, _ := json.Marshal(map[string]any{
		"DownstreamStatus": 200, "DownstreamContentSize": 2, "Duration": 2000000,
		"RequestHost": "web.onbex.co", "RequestMethod": "GET", "RequestPath": "/",
		"request_Rndr-Id": "3f1c6a2e-8d0b-4e7a-9c55-1b2d3e4f5a6b", "time": at.Add(50 * time.Second).Format(time.RFC3339),
	})
	loki := httptest.NewServer(stubLoki{streams: []stubStream{
		streamOf(web, map[string]string{"type": logs.LogTypeBuild, "pod": appv1alpha1.BuildJobName(web.Name, appv1alpha1.BuildRevision(2)) + "-x7k2p", "container": "build", "level": "info"},
			stubLine{at.Add(10 * time.Second), buildLine}),
		streamOf(web, map[string]string{"type": logs.LogTypeApp, "pod": appPod, "container": core.AppContainer, "level": "info"},
			stubLine{at.Add(45 * time.Second), appLine}),
		streamOf(web, map[string]string{"type": logs.LogTypeRequest, "method": "GET", "status": "200", "level": "info"},
			stubLine{at.Add(50 * time.Second), string(access)}),
		streamOf(cron, map[string]string{"type": logs.LogTypeApp, "pod": cronJob + "-29999900-abcde", "container": core.AppContainer, "level": "info"},
			stubLine{at.Add(time.Minute + 3*time.Second), runLine}),
	}})
	t.Cleanup(loki.Close)
	base := &core.Base{Client: fakeClient(web, cron), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{
		DeployStore:    deployStore,
		LogHistory:     logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client()),
	})
	start, end := at.Format(time.RFC3339), at.Add(10*time.Minute).Format(time.RFC3339)

	type line struct {
		ID, Message string
		Labels      []struct{ Name, Value string }
	}
	names := func(l line) []string {
		var out []string
		for _, lb := range l.Labels {
			out = append(out, lb.Name)
		}
		return out
	}
	label := func(l line, name string) string {
		for _, lb := range l.Labels {
			if lb.Name == name {
				return lb.Value
			}
		}
		return ""
	}
	read := func(t *testing.T, resource string, filters url.Values) []line {
		t.Helper()
		q := url.Values{"ownerId": {ws}, "resource": {resource}, "direction": {"forward"}, "limit": {"100"}, "startTime": {start}, "endTime": {end}}
		for k, v := range filters {
			q[k] = v
		}
		res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("GET /v1/logs?%s: %d %s", q.Encode(), res.Code, res.Body.String())
		}
		var body struct{ Logs []line }
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Logs
	}
	messages := func(lines []line) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = l.Message
		}
		return out
	}

	restartLine := renderlog.PlatformWarning.Line("Instance " + restarted + " restarted")
	webRollout := []string{
		renderlog.PlatformStep.Line("Deploying..."),
		renderlog.PlatformStep.Line("Setting WEB_CONCURRENCY=1 by default, based on available CPUs in the instance"),
		restartLine,
		renderlog.PlatformSuccess.Line("Your service is live 🎉"),
	}
	for _, l := range []string{"", "///////////////////////////////////////////////////////////", "", "Available at your primary URL https://web.onbex.co", "", "///////////////////////////////////////////////////////////"} {
		webRollout = append(webRollout, renderlog.PlatformSuccess.Line(l))
	}
	runLines := []string{
		renderlog.PlatformStep.Line("Cron job run started"),
		renderlog.PlatformSuccess.Line("Cron job run finished successfully"),
		renderlog.PlatformStep.Line("Cron job run started"),
		"==> Cron job run failed: exited with status 2",
	}

	// The web service: instance= reads the rollout's lines alone, each labeled
	// as Render's, the restart line with its instance and no level.
	rolloutRead := read(t, srvID, url.Values{"type": {"app"}, "instance": {""}})
	if got := messages(rolloutRead); !slices.Equal(got, webRollout) {
		t.Fatalf("type=app&instance= = %q\nwant %q", got, webRollout)
	}
	for _, l := range rolloutRead {
		want := []string{"resource", logs.LabelType}
		if l.Message == restartLine {
			want = []string{"resource", logs.LabelInstance, logs.LabelType}
		}
		if !slices.Equal(names(l), want) || label(l, logs.LabelType) != logs.LogTypeApp || (l.Message == restartLine && label(l, logs.LabelInstance) != restarted) {
			t.Errorf("rollout line %q labels = %+v, want %v with type app", l.Message, l.Labels, want)
		}
	}
	isRollout := func(m string) bool { return slices.Contains(webRollout, m) }
	for _, c := range []struct {
		name    string
		filters url.Values
		want    func([]string) bool
	}{
		{"type=app", url.Values{"type": {"app"}}, func(got []string) bool {
			return slices.Equal(slices.DeleteFunc(slices.Clone(got), func(m string) bool { return m == appLine }), webRollout)
		}},
		{"no type", nil, func(got []string) bool {
			return len(slices.DeleteFunc(slices.Clone(got), func(m string) bool { return !isRollout(m) })) == len(webRollout) && slices.Contains(got, buildLine)
		}},
		{"type=build", url.Values{"type": {"build"}}, func(got []string) bool {
			return slices.Contains(got, buildLine) && !slices.ContainsFunc(got, isRollout)
		}},
		{"build=" + buildID, url.Values{"build": {buildID}}, func(got []string) bool {
			return slices.Contains(got, buildLine) && !slices.ContainsFunc(got, isRollout)
		}},
		// A deploy's own id names no build, as on Render (w6/m1167).
		{"build=" + depID, url.Values{"build": {depID}}, func(got []string) bool { return len(got) == 0 }},
		{"instance=" + restarted, url.Values{"instance": {restarted}}, func(got []string) bool { return slices.Equal(got, []string{appLine}) }},
	} {
		if got := messages(read(t, srvID, c.filters)); !c.want(got) {
			t.Errorf("%s = %q", c.name, got)
		}
	}

	// The cron job: its runs' lines, app lines that name no instance.
	cronAll := read(t, crnID, nil)
	if got := messages(cronAll); !slices.Equal(got, []string{runLines[0], runLine, runLines[1], runLines[2], runLines[3]}) {
		t.Errorf("the cron job's read = %q", got)
	}
	for _, l := range cronAll {
		if l.Message != runLine && (!slices.Equal(names(l), []string{"resource", logs.LabelType}) || label(l, logs.LabelType) != logs.LogTypeApp) {
			t.Errorf("run line %q labels = %+v, want resource and type app", l.Message, l.Labels)
		}
	}
	if got := messages(read(t, crnID, url.Values{"type": {"app"}, "instance": {""}})); !slices.Equal(got, runLines) {
		t.Errorf("the cron job's type=app&instance= = %q\nwant %q", got, runLines)
	}
	if got := read(t, crnID, url.Values{"type": {"build"}}); len(got) != 0 {
		t.Errorf("the cron job's type=build = %q, want none", messages(got))
	}

	// /logs/values lists none of them.
	values := func(t *testing.T, resource string, filters url.Values) []string {
		t.Helper()
		q := url.Values{"ownerId": {ws}, "resource": {resource}, "startTime": {start}, "endTime": {end}}
		for k, v := range filters {
			q[k] = v
		}
		res := do(t, h, http.MethodGet, "/v1/logs/values?"+q.Encode(), testToken, "")
		var out []string
		if err := json.Unmarshal(res.Body.Bytes(), &out); res.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/logs/values?%s = %d %s", q.Encode(), res.Code, res.Body.String())
		}
		return out
	}
	if got := values(t, srvID, url.Values{"label": {"type"}, "instance": {""}}); !slices.Equal(got, []string{logs.LogTypeRequest}) {
		t.Errorf("the web service's label=type&instance= = %v, want [request]", got)
	}
	if got := values(t, crnID, url.Values{"label": {"type"}, "instance": {""}}); got == nil || len(got) != 0 {
		t.Errorf("the cron job's label=type&instance= = %v, want []", got)
	}

	// GraphQL reads the same lines: type app, no build, the restart row its
	// instance alone.
	for _, c := range []struct {
		resource string
		want     []string
	}{{srvID, webRollout}, {crnID, runLines}} {
		body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(
			`{ logs(resource: %q, type: "app", instance: [""], startTime: %q, endTime: %q, direction: "forward", limit: 100) { logs { message type instance build } } }`,
			c.resource, start, end)})
		res := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
		var resp struct {
			Data struct {
				Logs struct {
					Logs []struct{ Message, Type, Instance, Build string } `json:"logs"`
				} `json:"logs"`
			} `json:"data"`
			Errors []any `json:"errors"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &resp); err != nil || len(resp.Errors) > 0 {
			t.Fatalf("GraphQL = %s (%v)", res.Body.String(), err)
		}
		var got []string
		for _, row := range resp.Data.Logs.Logs {
			got = append(got, row.Message)
			instance := ""
			if row.Message == restartLine {
				instance = restarted
			}
			if row.Type != logs.LogTypeApp || row.Build != "" || row.Instance != instance {
				t.Errorf("GraphQL row %+v, want type app, no build, instance %q", row, instance)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("GraphQL %s = %q\nwant %q", c.resource, got, c.want)
		}
	}

	// MCP list_logs answers REST's lines, with REST's ids.
	session := mcpSessionAs(t, srv, "alice")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{srvID}, "type": []string{"app"}, "instance": []string{""}, "direction": "forward", "limit": 100,
		"startTime": start, "endTime": end,
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, res)
	}
	var mcpBody struct{ Logs []line }
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &mcpBody); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(mcpBody.Logs, rolloutRead, func(a, b line) bool {
		return a.ID == b.ID && a.Message == b.Message && slices.Equal(names(a), names(b))
	}) {
		t.Errorf("MCP list_logs = %+v\nREST = %+v", mcpBody.Logs, rolloutRead)
	}
}

// letGoCronRuns is a cron job's run facts: the runs status.runs has let go of
// and the ones it still carries, all of which the store's facts keep.
type letGoCronRuns struct {
	appID string
	runs  []appv1alpha1.CronRun
	asked []string
}

func (f *letGoCronRuns) ListCronRunRecords(context.Context, string, string, []string, int) ([]store.CronRunRecord, error) {
	return nil, nil
}

func (f *letGoCronRuns) CronRunRecord(context.Context, string, string) (store.CronRunRecord, bool, error) {
	return store.CronRunRecord{}, false, nil
}

func (f *letGoCronRuns) CronRunsBetween(_ context.Context, appID string, _, _ time.Time, _ bool, _ int, _ store.CronRunLinesDropped) ([]appv1alpha1.CronRun, error) {
	f.asked = append(f.asked, appID)
	if appID != f.appID {
		return nil, nil
	}
	return f.runs, nil
}

// w6/393: a read of a window holding a run status.runs no longer carries
// answers its `==> Cron job run started` and `==> Cron job run finished
// successfully` from the run's facts, as Render's log carries every run's
// for as long as it keeps the logs, on REST, GraphQL and MCP alike; a run
// status still carries reads its lines once. Driven through NewServer, so the
// logs service reads the store's cron run history the server wires.
func TestACronJobsLetGoRunsReadTheirLinesOnEverySurface(t *testing.T) {
	at := settledHour()
	ws, crnID := "tea-a", ids.New(ids.CronJob)
	job := appv1alpha1.CronJobName("job")
	stamp := func(d time.Duration) string { return at.Add(d).Format(time.RFC3339) }
	current := appv1alpha1.CronRun{Name: job + "-29999900", Status: appv1alpha1.CronRunSucceeded, StartedAt: stamp(time.Minute), FinishedAt: stamp(time.Minute + 8*time.Second)}
	letGo := appv1alpha1.CronRun{Name: job + "-29998460", Status: appv1alpha1.CronRunSucceeded, StartedAt: stamp(-24*time.Hour + time.Minute), FinishedAt: stamp(-24*time.Hour + time.Minute + 4*time.Second)}
	cron := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "job", Namespace: "default", Labels: map[string]string{core.LabelTenant: ws, store.LabelAppID: crnID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *"},
		Status:     appv1alpha1.AppStatus{Runs: []appv1alpha1.CronRun{current}},
	}
	history := &letGoCronRuns{appID: crnID, runs: []appv1alpha1.CronRun{letGo, current}}
	loki := httptest.NewServer(stubLoki{})
	t.Cleanup(loki.Close)
	base := &core.Base{Client: fakeClient(cron), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{
		CronRunHistory: history,
		LogHistory:     logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client()),
	})
	runLines := []string{renderlog.PlatformStep.Line("Cron job run started"), renderlog.PlatformSuccess.Line("Cron job run finished successfully")}

	type line struct {
		ID, Message string
		Labels      []struct{ Name, Value string }
	}
	read := func(t *testing.T, start, end time.Time) []line {
		t.Helper()
		q := url.Values{"ownerId": {ws}, "resource": {crnID}, "type": {"app"}, "instance": {""}, "direction": {"forward"}, "limit": {"100"},
			"startTime": {start.Format(time.RFC3339)}, "endTime": {end.Format(time.RFC3339)}}
		res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		var body struct{ Logs []line }
		if err := json.Unmarshal(res.Body.Bytes(), &body); res.Code != http.StatusOK || err != nil {
			t.Fatalf("GET /v1/logs?%s = %d %s", q.Encode(), res.Code, res.Body.String())
		}
		return body.Logs
	}
	messages := func(lines []line) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[i] = l.Message
		}
		return out
	}

	start, end := at.Add(-25*time.Hour), at.Add(-23*time.Hour)
	rest := read(t, start, end)
	if got := messages(rest); !slices.Equal(got, runLines) {
		t.Fatalf("REST, the day before = %q\nwant the let-go run's lines %q", got, runLines)
	}
	for _, l := range rest {
		if len(l.Labels) != 2 || l.Labels[0].Name != "resource" || l.Labels[1].Name != logs.LabelType || l.Labels[1].Value != logs.LogTypeApp {
			t.Errorf("let-go run line %q labels = %+v, want resource and type app", l.Message, l.Labels)
		}
	}
	if !slices.Contains(history.asked, crnID) {
		t.Errorf("the store was asked for %v, want the cron job's id %s", history.asked, crnID)
	}
	if got := messages(read(t, at, at.Add(10*time.Minute))); !slices.Equal(got, runLines) {
		t.Errorf("REST, status's window = %q\nwant its run's lines once %q", got, runLines)
	}

	body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(
		`{ logs(resource: %q, type: "app", instance: [""], startTime: %q, endTime: %q, direction: "forward", limit: 100) { logs { id message type } } }`,
		crnID, start.Format(time.RFC3339), end.Format(time.RFC3339))})
	res := do(t, h, http.MethodPost, "/graphql", testToken, string(body))
	var resp struct {
		Data struct {
			Logs struct {
				Logs []struct{ ID, Message, Type string } `json:"logs"`
			} `json:"logs"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &resp); err != nil || len(resp.Errors) > 0 {
		t.Fatalf("GraphQL = %s (%v)", res.Body.String(), err)
	}
	var gql []string
	for i, row := range resp.Data.Logs.Logs {
		gql = append(gql, row.Message)
		if row.Type != logs.LogTypeApp || i >= len(rest) || row.ID != rest[i].ID {
			t.Errorf("GraphQL row %+v, want type app and REST's id", row)
		}
	}
	if !slices.Equal(gql, runLines) {
		t.Errorf("GraphQL, the day before = %q\nwant %q", gql, runLines)
	}

	session := mcpSessionAs(t, srv, "alice")
	mcpRes, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{crnID}, "type": []string{"app"}, "instance": []string{""}, "direction": "forward", "limit": 100,
		"startTime": start.Format(time.RFC3339), "endTime": end.Format(time.RFC3339),
	}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, mcpRes)
	}
	var mcpBody struct{ Logs []line }
	if err := json.Unmarshal([]byte(mcpRes.Content[0].(*mcp.TextContent).Text), &mcpBody); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(mcpBody.Logs, rest, func(a, b line) bool { return a.ID == b.ID && a.Message == b.Message }) {
		t.Errorf("MCP list_logs, the day before = %+v\nREST = %+v", mcpBody.Logs, rest)
	}
}
