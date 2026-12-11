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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A sandbox group's output through the logs API (w1/m757): REST, GraphQL
// and MCP read the lines the shipper keeps under the workspace's sandbox
// namespace and each sandbox's id, for exactly the sandboxes the sandbox
// service resolves for the caller (its own tests pin that resolution,
// sandbox.TestLogScopeIsTheHistoryBoundary).

const (
	sbxGroup    = "sbg-d4b2c0j5lhkc73a1b2c0"
	sbxMine     = "sbx-d4b2c0j5lhkc73a1b2d0"
	sbxHidden   = "sbx-d4b2c0j5lhkc73a1b2e0"
	sbxUnknown  = "sbx-d4b2c0j5lhkc73a1b2f0"
	unknownSbg  = "sbg-d4b2c0j5lhkc73a1b2g0"
	sbxSandboxs = "-sandbox"
)

// scriptedSandboxes is the sandbox service as the logs service sees it: the
// group resolves to its workspace's sandbox namespace and to visible, the
// sandboxes the caller may read; anything else is the not-found an unknown
// id answers.
type scriptedSandboxes struct {
	mu        sync.Mutex
	workspace string
	visible   []string
	calls     int
	fresh     int
	refuse    error // set to refuse every read from now on
}

func (s *scriptedSandboxes) SandboxLogScope(_ context.Context, q SandboxLogQuery) (SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if q.Fresh {
		s.fresh++
	}
	if s.refuse != nil {
		return SandboxLogScope{}, s.refuse
	}
	if q.Group != sbxGroup {
		return SandboxLogScope{}, core.SandboxGroupNotFound(q.Group)
	}
	scope := SandboxLogScope{Workspace: s.workspace, Namespace: s.workspace + sbxSandboxs, Sandboxes: []string{}}
	if len(q.Sandboxes) == 0 {
		scope.Sandboxes = slices.Clone(s.visible)
		return scope, nil
	}
	for _, id := range q.Sandboxes {
		if !slices.Contains(s.visible, id) {
			return SandboxLogScope{}, core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", map[string]any{"id": id})
		}
		scope.Sandboxes = append(scope.Sandboxes, id)
	}
	return scope, nil
}

func (s *scriptedSandboxes) callCount() (calls, fresh int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls, s.fresh
}

func (s *scriptedSandboxes) setRefuse(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = err
}

// lokiPushLine is one line pushed to the test Loki.
type lokiPushLine struct {
	labels map[string]string
	at     time.Time
	line   string
}

func lokiPush(t *testing.T, base string, lines ...lokiPushLine) {
	t.Helper()
	streams := []map[string]any{}
	for _, l := range lines {
		streams = append(streams, map[string]any{"stream": l.labels, "values": [][]string{{strconv.FormatInt(l.at.UnixNano(), 10), l.line}}})
	}
	body, _ := json.Marshal(map[string]any{"streams": streams})
	resp, err := http.Post(base+"/loki/api/v1/push", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("push: HTTP %d", resp.StatusCode)
	}
}

// sandboxLine is a line as the shipper's render_sandbox_logs pipeline keeps
// it: the namespace, the sandbox, its type and its level.
func sandboxLine(ws, sandbox, level string, at time.Time, msg string) lokiPushLine {
	return lokiPushLine{labels: map[string]string{"namespace": ws + sbxSandboxs, LabelSandbox: sandbox, "type": LogTypeSandbox, "level": level}, at: at, line: msg}
}

// sandboxLogsFixture is a logs service over the test Loki, with lines from
// the caller's sandbox, another member's (hidden) one, an agent-session
// sandbox and another workspace's sandbox of the same id, written in one
// minute of the past.
type sandboxLogsFixture struct {
	svc       *Service
	sandboxes *scriptedSandboxes
	ws        string
	start     time.Time
	window    string
	mine      []string
}

func newSandboxLogsFixture(t *testing.T) *sandboxLogsFixture {
	t.Helper()
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	stamp := time.Now().UnixNano()
	ws := fmt.Sprintf("tea-m757-%d", stamp)
	start := time.Now().UTC().Add(-20 * time.Minute).Truncate(time.Second)
	f := &sandboxLogsFixture{ws: ws, start: start, sandboxes: &scriptedSandboxes{workspace: ws, visible: []string{sbxMine}}}
	var lines []lokiPushLine
	for i := range 5 {
		msg := fmt.Sprintf("mine %d", i)
		// A line with no severity: 0 and 1 stored before w4/842, when it read
		// `unknown`, 2 and 4 since, as Render's `info`.
		level := "info"
		switch {
		case i < 2:
			level = unknownLevel
		case i == 3:
			level = "error"
		}
		f.mine = append(f.mine, msg)
		lines = append(lines, sandboxLine(ws, sbxMine, level, start.Add(time.Duration(i)*time.Second), msg))
	}
	lines = append(lines,
		sandboxLine(ws, sbxHidden, "warning", start.Add(1500*time.Millisecond), "hidden member's secret output"),
		// Another workspace's stream of the same sandbox id: bound out by the namespace.
		sandboxLine("tea-m757-other", sbxMine, "unknown", start.Add(2500*time.Millisecond), "another workspace's line"),
		// An agent-session sandbox in the same namespace: no sandbox label.
		lokiPushLine{labels: map[string]string{"namespace": ws + sbxSandboxs, "type": LogTypeSandbox, "service": "agent-sandbox", "pod": sbxMine + "-0", "agent_session": "ags-d4b2c0j5lhkc73a1b2c0"}, at: start.Add(3500 * time.Millisecond), line: "agent driver line"},
	)
	lokiPush(t, base, lines...)
	hc := &http.Client{Timeout: 30 * time.Second}
	f.svc = &Service{
		Base:        &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History:     NewLokiSource(base, hc),
		LabelValues: NewLokiLabelValuesSource(base, hc),
		Sandboxes:   f.sandboxes,
	}
	f.window = "startTime=" + start.Add(-time.Second).Format(time.RFC3339) + "&endTime=" + start.Add(time.Minute).Format(time.RFC3339)
	// The lines reach Loki's index a moment after the push.
	deadline := time.Now().Add(15 * time.Second)
	for {
		page := f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&"+f.window+"&limit=100")
		if len(page.Logs) == len(f.mine) || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return f
}

func (f *sandboxLogsFixture) serve(r *http.Request) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func (f *sandboxLogsFixture) rest(t *testing.T, want int, path string) renderLogList {
	t.Helper()
	rec := f.serve(httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != want {
		t.Fatalf("GET %s = %d %s, want %d", path, rec.Code, rec.Body, want)
	}
	var page renderLogList
	if want == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
	}
	return page
}

func sandboxPageMessages(page renderLogList) []string {
	out := make([]string, len(page.Logs))
	for i, l := range page.Logs {
		out[i] = l.Message
	}
	return out
}

func TestSandboxGroupLogsReadTheResolvedSandboxesOnly(t *testing.T) {
	f := newSandboxLogsFixture(t)

	// Named: the sandbox's own lines, oldest first in a forward read, newest
	// first in Render's default backward one; nothing of the hidden sandbox,
	// the agent session or the other workspace.
	page := f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&sandbox="+sbxMine+"&direction=forward&limit=100&"+f.window)
	if got := sandboxPageMessages(page); !slices.Equal(got, f.mine) || page.HasMore {
		t.Fatalf("a named sandbox reads %v (hasMore %v), want %v", got, page.HasMore, f.mine)
	}
	line := page.Logs[0]
	want := []renderLabel{{"resource", sbxGroup}, {"level", "unknown"}, {"sandbox", sbxMine}, {"type", "sandbox"}}
	if !slices.Equal(line.Labels, want) || !strings.HasPrefix(line.ID, sbxMine+"-") {
		t.Errorf("a sandbox line = %+v, want Render's labels %v and an id named by its sandbox", line, want)
	}
	// Group-wide: the sandboxes the caller may read, which here excludes the
	// hidden one whose stream shares the namespace.
	page = f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&limit=100&"+f.window)
	backward := slices.Clone(f.mine)
	slices.Reverse(backward)
	if got := sandboxPageMessages(page); !slices.Equal(got, backward) {
		t.Fatalf("a group-wide read = %v, want the caller's sandbox newest first %v", got, backward)
	}

	// Paged by Render's cursors, every line once.
	var walked []string
	path := "/v1/logs?resource=" + sbxGroup + "&sandbox=" + sbxMine + "&direction=forward&limit=2&" + f.window
	for range 10 {
		page := f.rest(t, http.StatusOK, path)
		walked = append(walked, sandboxPageMessages(page)...)
		if !page.HasMore {
			break
		}
		path = "/v1/logs?resource=" + sbxGroup + "&sandbox=" + sbxMine + "&direction=forward&limit=2&startTime=" + page.NextStartTime + "&endTime=" + page.NextEndTime
	}
	if !slices.Equal(walked, f.mine) {
		t.Errorf("paging by two read %v, want %v", walked, f.mine)
	}

	// Text and level filter the sandbox's lines.
	if got := sandboxPageMessages(f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&text=MINE+3&"+f.window)); !slices.Equal(got, []string{"mine 3"}) {
		t.Errorf("text=MINE 3 reads %v", got)
	}
	if got := sandboxPageMessages(f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&level=error&type=sandbox&"+f.window)); !slices.Equal(got, []string{"mine 3"}) {
		t.Errorf("level=error reads %v", got)
	}
	// w4/842: `info` reads the lines with no severity, those stored as
	// `unknown` before it included, and `unknown` still reads those alone.
	infoLines := []string{"mine 0", "mine 1", "mine 2", "mine 4"}
	if got := sandboxPageMessages(f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&sandbox="+sbxMine+"&level=info&direction=forward&"+f.window)); !slices.Equal(got, infoLines) {
		t.Errorf("level=info reads %v, want %v", got, infoLines)
	}
	if got := sandboxPageMessages(f.rest(t, http.StatusOK, "/v1/logs?resource="+sbxGroup+"&level=unknown&direction=forward&"+f.window)); !slices.Equal(got, []string{"mine 0", "mine 1"}) {
		t.Errorf("level=unknown reads %v", got)
	}

	// Label values: the caller's sandbox's levels and its one type.
	values := func(label string) []string {
		rec := f.serve(httptest.NewRequest(http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label="+label+"&"+f.window, nil))
		var got []string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("values %s = %d %s", label, rec.Code, rec.Body)
		}
		return got
	}
	if got := values("level"); !slices.Equal(got, []string{"error", "info", "unknown"}) {
		t.Errorf("level values = %v, want the caller's sandbox's (not the hidden one's warning)", got)
	}
	if got := values("type"); !slices.Equal(got, []string{"sandbox"}) {
		t.Errorf("type values = %v", got)
	}
	if rec := f.serve(httptest.NewRequest(http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label=instance&"+f.window, nil)); rec.Code != http.StatusBadRequest {
		t.Errorf("instance values = %d %s, want a named 400: a sandbox line has no instance", rec.Code, rec.Body)
	}

	// The same lines through GraphQL and MCP.
	schema, err := gqlSchema(f.svc)
	if err != nil {
		t.Fatal(err)
	}
	start, end := f.start.Add(-time.Second).Format(time.RFC3339), f.start.Add(time.Minute).Format(time.RFC3339)
	gqlLogs := func(level string) []string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: fmt.Sprintf(
			`{ logs(resource: %q, sandbox: [%q], level: %s, direction: "forward", limit: 100, startTime: %q, endTime: %q) { logs { message resource sandbox type level } } }`,
			sbxGroup, sbxMine, level, start, end)})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL logs: %v", res.Errors)
		}
		var msgs []string
		for _, raw := range res.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any) {
			row := raw.(map[string]any)
			msgs = append(msgs, row["message"].(string))
			if row["resource"] != sbxGroup || row["sandbox"] != sbxMine || row["type"] != "sandbox" {
				t.Errorf("a GraphQL sandbox row = %v", row)
			}
		}
		return msgs
	}
	if got := gqlLogs("[]"); !slices.Equal(got, f.mine) {
		t.Errorf("GraphQL reads %v, want %v", got, f.mine)
	}
	if got := gqlLogs(`["info"]`); !slices.Equal(got, infoLines) {
		t.Errorf("GraphQL level info reads %v, want %v", got, infoLines)
	}
	cs := mcpClient(t, f.svc)
	mcpLogs := func(level []string) []string {
		args := map[string]any{
			"resource": []string{sbxGroup}, "sandbox": []string{sbxMine}, "direction": "forward", "limit": 100, "startTime": start, "endTime": end,
		}
		if len(level) > 0 {
			args["level"] = level
		}
		out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: args})
		if err != nil || out.IsError {
			t.Fatalf("MCP list_logs: %v %+v", err, out)
		}
		var page renderLogList
		if err := json.Unmarshal([]byte(out.Content[0].(*mcp.TextContent).Text), &page); err != nil {
			t.Fatalf("MCP list_logs: %v", err)
		}
		return sandboxPageMessages(page)
	}
	if got := mcpLogs(nil); !slices.Equal(got, f.mine) {
		t.Errorf("MCP reads %v, want %v", got, f.mine)
	}
	if got := mcpLogs([]string{"info"}); !slices.Equal(got, infoLines) {
		t.Errorf("MCP level info reads %v, want %v", got, infoLines)
	}
}

// mcpClient connects an in-memory MCP client to svc's tools.
func mcpClient(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// refusal is one surface's answer to a request, comparable across ids.
type refusal struct {
	status int
	body   string
}

// The isolation cases on every surface: a sandbox the caller may not read
// (another member's, another group's, another workspace's) and a group the
// caller cannot reach answer exactly what an unknown id answers, and the
// filters a sandbox line cannot carry are refused before the group is read.
func TestSandboxGroupLogRefusalsMatchAnUnknownIDOnEverySurface(t *testing.T) {
	sandboxes := &scriptedSandboxes{workspace: "tea-m757", visible: []string{sbxMine}}
	svc := &Service{
		Base:    &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History: func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil },
		LabelValues: func(context.Context, string, string, LogQuery) ([]string, error) {
			return nil, nil
		},
		Sandboxes: sandboxes,
	}
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := mcpClient(t, svc)
	ask := func(group, sandbox string) map[string]refusal {
		q := "resource=" + group
		args := map[string]any{"resource": []string{group}}
		gqlArgs := fmt.Sprintf("resource: %q", group)
		if sandbox != "" {
			q += "&sandbox=" + sandbox
			args["sandbox"] = []string{sandbox}
			gqlArgs += fmt.Sprintf(", sandbox: [%q]", sandbox)
		}
		out := map[string]refusal{}
		for name, path := range map[string]string{"logs": "/v1/logs?", "values": "/v1/logs/values?label=level&", "subscribe": "/v1/logs/subscribe?"} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path+q, nil).WithContext(ctx))
			cancel()
			out["REST "+name] = refusal{rec.Code, rec.Body.String()}
		}
		gqlDocs := map[string]string{
			"logs":   "{ logs(" + gqlArgs + ") { hasMore } }",
			"values": "{ logLabelValues(" + gqlArgs + `, label: "level") }`,
		}
		if sandbox == "" {
			// The dashboard bounds its range picker by the group's window.
			gqlDocs["retention"] = fmt.Sprintf("{ logRetention(resource: %q) { plan } }", group)
		}
		for name, doc := range gqlDocs {
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: doc})
			body, _ := json.Marshal(res.Errors)
			out["GQL "+name] = refusal{len(res.Errors), string(body)}
		}
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			a := map[string]any{}
			for k, v := range args {
				a[k] = v
			}
			if tool == "list_log_label_values" {
				a["label"] = "level"
			}
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: a})
			text := ""
			if err == nil && len(res.Content) > 0 {
				text = res.Content[0].(*mcp.TextContent).Text
			}
			out["MCP "+tool] = refusal{boolInt(err == nil && res.IsError), text}
		}
		return out
	}
	same := func(label string, got, want map[string]refusal, idGot, idWant string) {
		t.Helper()
		for surface, w := range want {
			g := got[surface]
			if g.status != w.status || strings.ReplaceAll(g.body, idGot, idWant) != w.body {
				t.Errorf("%s on %s = %d %s,\nwant what an unknown id answers: %d %s", label, surface, g.status, g.body, w.status, w.body)
			}
		}
	}

	unknownSandbox := ask(sbxGroup, sbxUnknown)
	if r := unknownSandbox["REST logs"]; r.status != http.StatusNotFound || !strings.Contains(r.body, "SANDBOX_NOT_FOUND") {
		t.Fatalf("an unknown sandbox = %+v, want SANDBOX_NOT_FOUND", r)
	}
	same("another member's sandbox", ask(sbxGroup, sbxHidden), unknownSandbox, sbxHidden, sbxUnknown)
	unknownGroup := ask(unknownSbg, "")
	if r := unknownGroup["REST logs"]; r.status != http.StatusNotFound || !strings.Contains(r.body, "SANDBOX_GROUP_NOT_FOUND") {
		t.Fatalf("an unknown group = %+v, want SANDBOX_GROUP_NOT_FOUND", r)
	}
	const foreignGroup = "sbg-d4b2c0j5lhkc73a1b2h0"
	same("another workspace's group", ask(foreignGroup, ""), unknownGroup, foreignGroup, unknownSbg)
	same("another workspace's group, with a sandbox", ask(foreignGroup, sbxMine), ask(unknownSbg, sbxMine), foreignGroup, unknownSbg)

	// Filters a sandbox line cannot carry are 400s naming the contract, and the
	// sandbox service is never asked: they read the same for any group.
	before, _ := sandboxes.callCount()
	for _, filter := range []string{"statusCode=500", "instance=x", "type=app", "build=dep-d4b2c0j5lhkc73a1b2c0", "path=/x"} {
		for _, group := range []string{sbxGroup, unknownSbg} {
			rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+group+"&"+filter)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sandbox") {
				t.Errorf("%s on %s = %d %s, want a named 400", filter, group, rec.Code, rec.Body)
			}
		}
	}
	// A sandbox group read beside a service is refused, as is too wide a read.
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&resource=web"); rec.Code != http.StatusBadRequest {
		t.Errorf("a group beside a service = %d %s", rec.Code, rec.Body)
	}
	if after, _ := sandboxes.callCount(); after != before {
		t.Errorf("the sandbox service was asked %d times for requests refused by their filters", after-before)
	}
	many := make([]string, maxLogResources+1)
	for i := range many {
		many[i] = fmt.Sprintf("sbx-d4b2c0j5lhkc73a1%04d", i)
	}
	sandboxes.visible = many
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too_many_resources") {
		t.Errorf("a group-wide read of %d sandboxes = %d %s, want too_many_resources", len(many), rec.Code, rec.Body)
	}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&sandbox="+many[0]); rec.Code != http.StatusOK {
		t.Errorf("naming one of them = %d %s", rec.Code, rec.Body)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// A scoped API key reads a sandbox's output only with both View service
// logs and View execution history; monitoring actions alone are refused,
// before the group is read, the same for any group.
func TestSandboxGroupLogsNeedTheKeysHistoryAction(t *testing.T) {
	sandboxes := &scriptedSandboxes{workspace: "tea-m757", visible: []string{sbxMine}}
	grants := &fixedGrant{}
	svc := &Service{
		Base:      &core.Base{Client: fakeClientWith(), Namespace: "default", KeyGrants: grants},
		History:   func(context.Context, string, LogQuery) ([]LogEntry, error) { return []LogEntry{}, nil },
		Sandboxes: sandboxes,
	}
	key := core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}
	as := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(core.WithIdentity(context.Background(), key)))
		return rec
	}
	// "Read resource logs, metrics, events, and export settings": every
	// monitoring action, and no sandbox one.
	monitoring := core.KeyGrantFromEntries([]string{"monitoring:read"})
	if !monitoring.Allows(core.KeyMonitoringLogs) || monitoring.Allows(core.KeySandboxesHistory) {
		t.Fatalf("monitoring:read = %+v", monitoring)
	}
	grants.set(monitoring)
	var refused string
	for _, group := range []string{sbxGroup, unknownSbg} {
		rec := as("/v1/logs?resource=" + group + "&sandbox=" + sbxMine)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), core.KeyPermissionDeniedCode) {
			t.Fatalf("monitoring actions alone on %s = %d %s, want 403 %s", group, rec.Code, rec.Body, core.KeyPermissionDeniedCode)
		}
		if refused != "" && rec.Body.String() != refused {
			t.Errorf("the key refusal differs by group: %s vs %s", rec.Body, refused)
		}
		refused = rec.Body.String()
	}
	if calls, _ := sandboxes.callCount(); calls != 0 {
		t.Errorf("the group was resolved %d times for a key the grant refuses", calls)
	}
	if rec := as("/v1/logs?resource=web"); rec.Code == http.StatusForbidden {
		t.Errorf("the same key is refused a service's logs (%s): only a sandbox group needs the history action", rec.Body)
	}

	grants.set(core.KeyGrantFromEntries([]string{"monitoring:read", "sandboxes:read"}))
	if rec := as("/v1/logs?resource=" + sbxGroup + "&sandbox=" + sbxMine); rec.Code != http.StatusOK {
		t.Errorf("View service logs with View execution history = %d %s, want 200", rec.Code, rec.Body)
	}
	grants.set(core.KeyGrantFromEntries([]string{"sandboxes:read"}))
	if rec := as("/v1/logs?resource=" + sbxGroup + "&sandbox=" + sbxMine); rec.Code != http.StatusForbidden {
		t.Errorf("View execution history alone = %d %s, want 403", rec.Code, rec.Body)
	}
	grants.set(core.AllKeyGrant())
	if rec := as("/v1/logs?resource=" + sbxGroup + "&sandbox=" + sbxMine); rec.Code != http.StatusOK {
		t.Errorf("a key with All = %d %s, want 200", rec.Code, rec.Body)
	}
}

// fixedGrant answers whichever grant the test set last.
type fixedGrant struct {
	mu sync.Mutex
	g  core.KeyGrant
}

func (f *fixedGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.g, nil
}

func (f *fixedGrant) set(g core.KeyGrant) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.g = g
}

// The live tail streams a sandbox's new lines as they reach the store, and
// ends when the caller loses the sandbox (the boundary now hides it, the
// group is deleted) or the key loses the history action.
func TestSandboxGroupTailStreamsNewLinesAndEndsWhenAccessGoes(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	hc := &http.Client{Timeout: 30 * time.Second}

	for _, end := range []string{"boundary", "key"} {
		t.Run(end, func(t *testing.T) {
			ws := fmt.Sprintf("tea-m757-tail-%d", time.Now().UnixNano())
			sandboxes := &scriptedSandboxes{workspace: ws, visible: []string{sbxMine}}
			grants := &fixedGrant{g: core.AllKeyGrant()}
			svc := &Service{
				Base:                  &core.Base{Client: fakeClientWith(), Namespace: "default", KeyGrants: grants},
				History:               NewLokiSource(base, hc),
				Sandboxes:             sandboxes,
				RequestPollInterval:   100 * time.Millisecond,
				RevalidateInterval:    150 * time.Millisecond,
				TailHeartbeatInterval: time.Hour,
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			key := core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), key)))
			}))
			defer srv.Close()
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine, nil)
			req.Header.Set("Accept", "text/event-stream")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("subscribe = %d", resp.StatusCode)
			}
			lines := make(chan string, 16)
			go func() {
				sc := bufio.NewScanner(resp.Body)
				for sc.Scan() {
					if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
						lines <- data
					}
				}
				close(lines)
			}()
			msg := "tail " + end + " " + strconv.FormatInt(time.Now().UnixNano(), 10)
			lokiPush(t, base,
				sandboxLine(ws, sbxHidden, "unknown", time.Now(), "hidden "+msg),
				sandboxLine(ws, sbxMine, "unknown", time.Now(), msg))
			select {
			case data := <-lines:
				var l renderLog
				if err := json.Unmarshal([]byte(data), &l); err != nil || l.Message != msg {
					t.Fatalf("the tail's first line = %s (%v), want %q and never the hidden sandbox's", data, err, msg)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("the tail never streamed the sandbox's new line")
			}
			if _, fresh := sandboxes.callCount(); fresh == 0 {
				waitFor(t, func() bool { _, fresh := sandboxes.callCount(); return fresh > 0 })
			}
			if end == "boundary" {
				sandboxes.setRefuse(core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", map[string]any{"id": sbxMine}))
			} else {
				grants.set(core.KeyGrantFromEntries([]string{"monitoring:read"}))
			}
			deadline := time.After(5 * time.Second)
			for {
				select {
				case _, open := <-lines:
					if !open {
						return
					}
				case <-deadline:
					t.Fatalf("the tail outlived the caller's access (%s)", end)
				}
			}
		})
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
