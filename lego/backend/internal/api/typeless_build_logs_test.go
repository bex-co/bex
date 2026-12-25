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
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's read of a service's logs that names no type, across a deploy,
// answers the deploy's build lines beside its instance's app lines and its
// request lines, in time order (read live 2026-12-24, w6/m1163). A build
// line is labeled resource, build, level, type, with `type: app` and no
// instance; an instance line resource, instance, level, type; a request line
// resource, method, statusCode, host, path, level, type. `type=app&type=
// request` reads no build line, `type=build` the build lines alone,
// `level=warning` the build's warnings beside a request's, `build=` that
// build's lines alone and `instance=` that instance's app lines alone.
// `label=type` lists app, build and request, and `label=instance&type=build`
// none. This drives it through NewServer, Render's OpenAPI validator, the
// Loki query and label-value builders, GraphQL and MCP.

// stubLoki is a store that answers each read with the streams its selector
// matches: the label matchers of a LogQL stream selector, as Loki applies
// them, over a fixed set of streams.
type stubLoki struct {
	streams []stubStream
}

type stubStream struct {
	labels map[string]string
	lines  []stubLine
}

type stubLine struct {
	at   time.Time
	text string
}

var stubMatcher = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*(=~|!~|!=|=)\s*"((?:[^"\\]|\\.)*)"`)

// matches reports whether labels satisfy every matcher of query's stream
// selector, the part between its first brace and the brace that closes it.
func (stubLoki) matches(labels map[string]string, query string) bool {
	open, inQuote, end := strings.IndexByte(query, '{'), false, -1
	for i := open + 1; open >= 0 && i < len(query) && end < 0; i++ {
		switch c := query[i]; {
		case c == '\\' && inQuote:
			i++
		case c == '"':
			inQuote = !inQuote
		case c == '}' && !inQuote:
			end = i
		}
	}
	if end < 0 {
		return false
	}
	for _, m := range stubMatcher.FindAllStringSubmatch(query[open+1:end], -1) {
		value, err := strconv.Unquote(`"` + m[3] + `"`)
		if err != nil {
			return false
		}
		got := labels[m[1]]
		switch m[2] {
		case "=":
			if got != value {
				return false
			}
		case "!=":
			if got == value {
				return false
			}
		case "=~", "!~":
			if regexp.MustCompile("^(?:"+value+")$").MatchString(got) != (m[2] == "=~") {
				return false
			}
		}
	}
	return true
}

func (s stubLoki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	start, _ := strconv.ParseInt(v.Get("start"), 10, 64)
	end, _ := strconv.ParseInt(v.Get("end"), 10, 64)
	within := func(at time.Time) bool { ns := at.UnixNano(); return ns >= start && (end == 0 || ns < end) }
	w.Header().Set("Content-Type", "application/json")
	if label, ok := strings.CutPrefix(r.URL.Path, "/loki/api/v1/label/"); ok {
		label = strings.TrimSuffix(label, "/values")
		// Loki answers label values from its index, whose period is a UTC
		// day: a read lists every stream of each day its window touches,
		// whatever part of the day it covers, which logs.lokiDayValues
		// relies on when it reads yesterday up to 3 hours before now from
		// the index alone. The stub has no ingesters.
		day := func(ns int64) int64 { return time.Unix(0, ns).UTC().Truncate(24 * time.Hour).UnixNano() }
		onReadDay := func(l stubLine) bool {
			d := day(l.at.UnixNano())
			return d >= day(start) && (end == 0 || d <= day(end-1))
		}
		values, query := []string{}, v.Get("query")
		for _, st := range s.streams {
			if value := st.labels[label]; value != "" && s.matches(st.labels, query) && slices.ContainsFunc(st.lines, onReadDay) && !slices.Contains(values, value) {
				values = append(values, value)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": values})
		return
	}
	limit, _ := strconv.Atoi(v.Get("limit"))
	forward := v.Get("direction") == "forward"
	type result struct {
		Stream map[string]string `json:"stream"`
		Values [][2]string       `json:"values"`
	}
	results := []result{}
	for _, st := range s.streams {
		if !s.matches(st.labels, v.Get("query")) {
			continue
		}
		var lines []stubLine
		for _, l := range st.lines {
			if within(l.at) {
				lines = append(lines, l)
			}
		}
		sort.Slice(lines, func(i, j int) bool { return lines[i].at.Before(lines[j].at) == forward })
		if limit > 0 && len(lines) > limit {
			lines = lines[:limit]
		}
		if len(lines) == 0 {
			continue
		}
		res := result{Stream: st.labels}
		for _, l := range lines {
			res.Values = append(res.Values, [2]string{strconv.FormatInt(l.at.UnixNano(), 10), l.text})
		}
		results = append(results, res)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "streams", "result": results}})
}

func TestATypelessLogReadCarriesTheDeploysBuildLinesAsRendersDoes(t *testing.T) {
	at := settledHour()
	ws, srvID, depID := "tea-a", ids.New(ids.Service), ids.New(ids.Deploy)
	buildID, _ := ids.Rekind(ids.Build, depID) // the deploy's build (w6/m1167)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: "default",
			Labels: map[string]string{core.LabelTenant: ws, store.LabelAppID: srvID},
		},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "https://github.com/bex-co/sample", Branch: "main"},
	}
	started, finished := at.Add(5*time.Second), at.Add(40*time.Second)
	deployStore := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{srvID: {{
			ID: depID, AppID: srvID, Generation: 2, Status: store.DeployLive,
			Repo: app.Spec.Repo, Branch: "main", Commit: "abc1234def5678",
			CreatedAt: at, StartedAt: &started, FinishedAt: &finished,
			LiveURLs: []string{"https://web.onbex.co"},
		}}}},
		built: map[string]bool{depID: true},
	}
	buildPod := appv1alpha1.BuildJobName(app.Name, appv1alpha1.BuildRevision(2)) + "-x7k2p"
	appPod := "web-5d8f7c9b4-q2w9z"
	const (
		buildCommand = "yarn install v1.22.22"
		buildWarning = "warning eslint@9.39.5: This version is no longer supported."
		buildDone    = "Done in 4.20s."
		appLine      = "Server listening on 10000"
	)
	streamOf := func(labels map[string]string, lines ...stubLine) stubStream {
		labels["namespace"], labels["app"], labels["app_id"] = "default", app.Name, srvID
		return stubStream{labels: labels, lines: lines}
	}
	access, _ := json.Marshal(map[string]any{
		"DownstreamStatus": 404, "DownstreamContentSize": 9, "Duration": 2000000,
		"RequestHost": "web.onbex.co", "RequestMethod": "GET", "RequestPath": "/missing",
		"request_Rndr-Id": "3f1c6a2e-8d0b-4e7a-9c55-1b2d3e4f5a6b", "time": at.Add(50 * time.Second).Format(time.RFC3339),
	})
	// Each stream as the shipper stores it: a build line's level is its
	// words' (w6/m1163), a request line's its status class (w4/584).
	loki := httptest.NewServer(stubLoki{streams: []stubStream{
		streamOf(map[string]string{"type": logs.LogTypeBuild, "pod": buildPod, "container": "build", "level": "info"},
			stubLine{at.Add(10 * time.Second), buildCommand}, stubLine{at.Add(12 * time.Second), buildDone}),
		streamOf(map[string]string{"type": logs.LogTypeBuild, "pod": buildPod, "container": "build", "level": "warning"},
			stubLine{at.Add(11 * time.Second), buildWarning}),
		streamOf(map[string]string{"type": logs.LogTypeApp, "pod": appPod, "container": core.AppContainer, "level": "info"},
			stubLine{at.Add(45 * time.Second), appLine}),
		streamOf(map[string]string{"type": logs.LogTypeRequest, "method": "GET", "status": "404", "level": "warning"},
			stubLine{at.Add(50 * time.Second), string(access)}),
	}})
	t.Cleanup(loki.Close)
	base := &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, srv := serverWith(t, base, Deps{
		DeployStore:    deployStore,
		LogHistory:     logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client()),
	})
	appInstance := ids.ServiceInstanceID(srvID, appPod)
	window := url.Values{
		"ownerId": {ws}, "resource": {srvID}, "direction": {"forward"}, "limit": {"100"},
		"startTime": {at.Format(time.RFC3339)}, "endTime": {at.Add(10 * time.Minute).Format(time.RFC3339)},
	}
	type line struct {
		Message   string `json:"message"`
		Timestamp string `json:"timestamp"`
		Labels    []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"labels"`
	}
	label := func(l line, name string) string {
		for _, lb := range l.Labels {
			if lb.Name == name {
				return lb.Value
			}
		}
		return ""
	}
	names := func(l line) []string {
		var out []string
		for _, lb := range l.Labels {
			out = append(out, lb.Name)
		}
		return out
	}
	read := func(t *testing.T, filters url.Values) []line {
		t.Helper()
		q := url.Values{}
		for k, v := range window {
			q[k] = v
		}
		for k, v := range filters {
			q[k] = v
		}
		res := do(t, h, http.MethodGet, "/v1/logs?"+q.Encode(), testToken, "")
		if res.Code != http.StatusOK {
			t.Fatalf("GET /v1/logs?%s: %d %s", q.Encode(), res.Code, res.Body.String())
		}
		var body struct {
			Logs []line `json:"logs"`
		}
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
	isBuild := func(l line) bool { return label(l, logs.LabelBuild) != "" }
	// A deploy's rollout line names no build and no instance (w6/m1166).
	isRollout := func(l line) bool { return slices.Equal(names(l), []string{"resource", logs.LabelType}) }

	// No type: the build's lines, its narration among them, beside the
	// instance's app line and the request line, in time order.
	all := read(t, nil)
	got := messages(all)
	for _, want := range []string{buildCommand, buildWarning, buildDone, appLine} {
		if !slices.Contains(got, want) {
			t.Errorf("a read naming no type misses %q: %q", want, got)
		}
	}
	if !slices.ContainsFunc(all, func(l line) bool { return strings.Contains(l.Message, "Building from") && isBuild(l) }) {
		t.Errorf("a read naming no type misses the deploy's build narration: %q", got)
	}
	if !slices.ContainsFunc(all, func(l line) bool { return strings.Contains(l.Message, "Your service is live") && isRollout(l) }) {
		t.Errorf("a read naming no type misses the deploy's rollout narration: %q", got)
	}
	if !slices.IsSortedFunc(all, func(a, b line) int {
		ta, _ := time.Parse(time.RFC3339Nano, a.Timestamp)
		tb, _ := time.Parse(time.RFC3339Nano, b.Timestamp)
		return ta.Compare(tb)
	}) {
		t.Errorf("a read naming no type is out of time order: %q", got)
	}
	var sawRequest bool
	for _, l := range all {
		switch {
		case isBuild(l):
			// Render's build line: resource, build, level, type, with type
			// app and no instance (a platform line carries no level).
			want := []string{"resource", logs.LabelBuild, logs.LabelLevel, logs.LabelType}
			if label(l, logs.LabelLevel) == "" {
				want = slices.Delete(want, 2, 3)
			}
			if !slices.Equal(names(l), want) || label(l, logs.LabelType) != logs.LogTypeApp || label(l, logs.LabelBuild) != buildID {
				t.Errorf("build line %q labels = %+v, want %v with build %s and type app", l.Message, l.Labels, want, buildID)
			}
		case isRollout(l):
			if label(l, logs.LabelType) != logs.LogTypeApp {
				t.Errorf("rollout line %q labels = %+v, want resource and type app", l.Message, l.Labels)
			}
		case l.Message == appLine:
			if !slices.Equal(names(l), []string{"resource", logs.LabelInstance, logs.LabelLevel, logs.LabelType}) || label(l, logs.LabelInstance) != appInstance || label(l, logs.LabelType) != logs.LogTypeApp {
				t.Errorf("app line labels = %+v, want resource, instance %s, level, type app", l.Labels, appInstance)
			}
		case label(l, logs.LabelType) == logs.LogTypeRequest:
			sawRequest = true
			if !slices.Equal(names(l), []string{"resource", logs.LabelMethod, logs.LabelStatusCode, logs.LabelHost, logs.LabelPath, logs.LabelLevel, logs.LabelType}) {
				t.Errorf("request line labels = %+v, want resource, method, statusCode, host, path, level, type", l.Labels)
			}
		default:
			t.Errorf("unexpected line %q labels %+v", l.Message, l.Labels)
		}
	}
	if !sawRequest {
		t.Errorf("a read naming no type misses the request line: %q", got)
	}
	if level := label(all[slices.IndexFunc(all, func(l line) bool { return l.Message == buildWarning })], logs.LabelLevel); level != "warning" {
		t.Errorf("yarn's warning line reads level %q, want warning", level)
	}

	// Types and filters select among them as Render's do.
	for _, c := range []struct {
		name    string
		filters url.Values
		keep    func(line) bool
	}{
		{"type=app&type=request", url.Values{"type": {"app", "request"}}, func(l line) bool { return !isBuild(l) }},
		{"type=build", url.Values{"type": {"build"}}, isBuild},
		{"level=warning", url.Values{"level": {"warning"}}, func(l line) bool { return label(l, logs.LabelLevel) == "warning" }},
		{"build=" + buildID, url.Values{"build": {buildID}}, isBuild},
		{"instance=" + appInstance, url.Values{"instance": {appInstance}}, func(l line) bool { return l.Message == appLine }},
		{"instance=", url.Values{"instance": {""}}, func(l line) bool { return isRollout(l) || label(l, logs.LabelType) == logs.LogTypeRequest }},
		{"statusCode=404", url.Values{"statusCode": {"404"}}, func(l line) bool { return label(l, logs.LabelType) == logs.LogTypeRequest }},
	} {
		want := slices.Collect(func(yield func(string) bool) {
			for _, l := range all {
				if c.keep(l) && !yield(l.Message) {
					return
				}
			}
		})
		if got := messages(read(t, c.filters)); !slices.Equal(got, want) || len(want) == 0 {
			t.Errorf("%s = %q, want %q", c.name, got, want)
		}
	}
	if got := messages(read(t, url.Values{"level": {"warning"}})); !slices.Contains(got, buildWarning) || len(got) != 2 {
		t.Errorf("level=warning = %q, want the build's warning and the request line", got)
	}
	if got := read(t, url.Values{"type": {"build"}, "instance": {appInstance}}); len(got) != 0 {
		t.Errorf("type=build&instance=%s = %q, want none", appInstance, messages(got))
	}

	// Discovery: no type lists build beside app and request; a build line
	// names no instance.
	values := func(t *testing.T, filters url.Values) []string {
		t.Helper()
		q := url.Values{"ownerId": {ws}, "resource": {srvID}, "startTime": window["startTime"], "endTime": window["endTime"]}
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
	if got := values(t, url.Values{"label": {"type"}}); !slices.Equal(got, []string{"app", "build", "request"}) {
		t.Errorf("label=type = %v, want [app build request]", got)
	}
	if got := values(t, url.Values{"label": {"instance"}, "type": {"build"}}); got == nil || len(got) != 0 {
		t.Errorf("label=instance&type=build = %v, want []", got)
	}
	if got := values(t, url.Values{"label": {"instance"}}); !slices.Equal(got, []string{appInstance}) {
		t.Errorf("label=instance = %v, want [%s]", got, appInstance)
	}

	// GraphQL reads the same lines; a build row names no instance and keeps
	// the stored type build, which the deploy viewer buckets by, and a
	// rollout row names neither and reads type app.
	gqlBody, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(
		`{ logs(resource: %q, startTime: %q, endTime: %q, direction: "forward", limit: 100) { logs { message type instance build } } }`,
		srvID, window.Get("startTime"), window.Get("endTime"))})
	gqlRes := do(t, h, http.MethodPost, "/graphql", testToken, string(gqlBody))
	var gqlResp struct {
		Data struct {
			Logs struct {
				Logs []struct{ Message, Type, Instance, Build string } `json:"logs"`
			} `json:"logs"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(gqlRes.Body.Bytes(), &gqlResp); err != nil || len(gqlResp.Errors) > 0 {
		t.Fatalf("GraphQL = %s (%v)", gqlRes.Body.String(), err)
	}
	var gqlMessages []string
	for _, row := range gqlResp.Data.Logs.Logs {
		gqlMessages = append(gqlMessages, row.Message)
		if row.Build != "" && (row.Instance != "" || row.Type != logs.LogTypeBuild) {
			t.Errorf("GraphQL build row %+v, want no instance and type build", row)
		}
		if strings.Contains(row.Message, "Your service is live") && (row.Build != "" || row.Instance != "" || row.Type != logs.LogTypeApp) {
			t.Errorf("GraphQL rollout row %+v, want no build, no instance and type app", row)
		}
	}
	if !slices.Equal(gqlMessages, got) {
		t.Errorf("GraphQL logs = %q, REST = %q", gqlMessages, got)
	}

	// MCP list_logs answers REST's lines, labeled as REST labels them.
	session := mcpSessionAs(t, srv, "alice")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{srvID}, "direction": "forward", "limit": 100,
		"startTime": window.Get("startTime"), "endTime": window.Get("endTime"),
	}})
	if err != nil || res.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, res)
	}
	var mcpBody struct {
		Logs []line `json:"logs"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &mcpBody); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(mcpBody.Logs, all, func(a, b line) bool {
		return a.Message == b.Message && slices.Equal(names(a), names(b)) && label(a, logs.LabelType) == label(b, logs.LabelType)
	}) {
		t.Errorf("MCP list_logs = %+v, REST = %+v", mcpBody.Logs, all)
	}
}
