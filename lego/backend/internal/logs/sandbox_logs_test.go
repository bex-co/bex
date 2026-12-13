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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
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

// scriptedSandbox is one visible sandbox with optional creation/termination
// timestamps, matching sandbox.Service.LogScope's existedDuring semantics.
type scriptedSandbox struct {
	id           string
	createdAt    time.Time
	terminatedAt time.Time
}

// scriptedSandboxes is the sandbox service as the logs service sees it: the
// group resolves to its workspace's sandbox namespace and to visible (or timed
// when populated), the sandboxes the caller may read; anything else is the
// not-found an unknown id answers.
type scriptedSandboxes struct {
	mu             sync.Mutex
	workspace      string
	visible        []string
	timed          []scriptedSandbox
	workspaceCalls int
	scopeCalls     int
	fresh          int
	lastSince      time.Time
	lastUntil      time.Time
	refuse         error // set to refuse every read from now on
}

func (s *scriptedSandboxes) SandboxLogWorkspace(_ context.Context, group string) (SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaceCalls++
	if s.refuse != nil {
		return SandboxLogScope{}, s.refuse
	}
	if group != sbxGroup {
		return SandboxLogScope{}, core.SandboxGroupNotFound(group)
	}
	return SandboxLogScope{Workspace: s.workspace, Namespace: s.workspace + sbxSandboxs}, nil
}

func (s *scriptedSandboxes) SandboxLogScope(_ context.Context, q SandboxLogQuery) (SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scopeCalls++
	s.lastSince = q.Since
	s.lastUntil = q.Until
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
	if len(s.timed) > 0 {
		if len(q.Sandboxes) == 0 {
			if !q.Since.IsZero() && !q.Until.IsZero() && q.Until.Before(q.Since) {
				return scope, nil
			}
			for _, box := range s.timed {
				if !box.createdAt.IsZero() && !q.Until.IsZero() && box.createdAt.After(q.Until) {
					continue
				}
				if !box.terminatedAt.IsZero() && !q.Since.IsZero() && box.terminatedAt.Before(q.Since) {
					continue
				}
				scope.Sandboxes = append(scope.Sandboxes, box.id)
			}
			return scope, nil
		}
		for _, id := range q.Sandboxes {
			if slices.Contains(scope.Sandboxes, id) {
				continue
			}
			if !slices.ContainsFunc(s.timed, func(box scriptedSandbox) bool { return box.id == id }) {
				return SandboxLogScope{}, core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", map[string]any{"id": id})
			}
			scope.Sandboxes = append(scope.Sandboxes, id)
		}
		return scope, nil
	}
	if len(q.Sandboxes) == 0 {
		scope.Sandboxes = slices.Clone(s.visible)
		return scope, nil
	}
	for _, id := range q.Sandboxes {
		if slices.Contains(scope.Sandboxes, id) {
			continue
		}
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
	return s.workspaceCalls + s.scopeCalls, s.fresh
}

func (s *scriptedSandboxes) splitCallCounts() (workspaceCalls, scopeCalls, fresh int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workspaceCalls, s.scopeCalls, s.fresh
}

func (s *scriptedSandboxes) resetCounts() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaceCalls = 0
	s.scopeCalls = 0
	s.fresh = 0
	s.lastSince = time.Time{}
	s.lastUntil = time.Time{}
}

func (s *scriptedSandboxes) lastWindow() (time.Time, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastSince, s.lastUntil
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
	return mcpClientAs(t, svc, nil)
}

func mcpClientAs(t *testing.T, svc *Service, id *core.Identity) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	if id != nil {
		ident := *id
		srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				return next(core.WithIdentity(ctx, ident), method, req)
			}
		})
	}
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
	for _, surface := range []string{"REST logs", "REST values", "REST subscribe"} {
		if r := unknownSandbox[surface]; r.status != http.StatusNotFound || !strings.Contains(r.body, "SANDBOX_NOT_FOUND") {
			t.Fatalf("an unknown sandbox on %s = %+v, want 404 SANDBOX_NOT_FOUND", surface, r)
		}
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

// recordingSlotStore counts subscription slot acquisitions without touching Postgres.
type recordingSlotStore struct {
	mu       sync.Mutex
	acquires int
	releases int
}

func (r *recordingSlotStore) AcquireLogSubscriptionSlot(context.Context, time.Time, string, string, string, time.Duration, int64, int, int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.acquires++
	return nil
}

func (r *recordingSlotStore) RenewLogSubscriptionSlot(context.Context, string, time.Time) error {
	return nil
}

func (r *recordingSlotStore) ReleaseLogSubscriptionSlot(context.Context, string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releases++
	return nil
}

func (r *recordingSlotStore) counts() (acquires, releases int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.acquires, r.releases
}

func (r *recordingSlotStore) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.acquires = 0
	r.releases = 0
}

// subscribeRefusal probes one /v1/logs/subscribe request over NDJSON, SSE, or
// WebSocket and returns the pre-stream HTTP status, Content-Type, and body.
// If a WebSocket unexpectedly upgrades (101), the connection is closed and the
// test fails.
func subscribeRefusal(t *testing.T, baseURL, transport, path string) (int, string, string) {
	t.Helper()
	switch transport {
	case "ndjson", "sse":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if transport == "sse" {
			req.Header.Set("Accept", "text/event-stream")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s GET %s: %v", transport, path, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
	case "ws":
		wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + path
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err == nil {
			_ = conn.Close()
			t.Fatalf("ws GET %s unexpectedly upgraded to 101 Switching Protocols", path)
		}
		if !errors.Is(err, websocket.ErrBadHandshake) || resp == nil {
			t.Fatalf("ws GET %s: err = %v (resp=%v), want ErrBadHandshake with HTTP refusal", path, err, resp)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
	default:
		t.Fatalf("unknown transport %q", transport)
		return 0, "", ""
	}
}

// subscribeFirstLine opens /v1/logs/subscribe over NDJSON, SSE, or WebSocket,
// reads the first streamed renderLog frame, and cancels the stream cleanly.
func subscribeFirstLine(t *testing.T, baseURL, transport, path string) renderLog {
	t.Helper()
	switch transport {
	case "ndjson", "sse":
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if transport == "sse" {
			req.Header.Set("Accept", "text/event-stream")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s GET %s: %v", transport, path, err)
		}
		defer resp.Body.Close()
		wantCT := "application/x-ndjson"
		if transport == "sse" {
			wantCT = "text/event-stream"
		}
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), wantCT) {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s GET %s = %d (%s) %s, want 200 %s", transport, path, resp.StatusCode, resp.Header.Get("Content-Type"), body, wantCT)
		}
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if transport == "sse" {
				data, ok := strings.CutPrefix(line, "data: ")
				if !ok {
					continue
				}
				line = data
			} else if strings.TrimSpace(line) == "" {
				continue
			}
			var got renderLog
			if err := json.Unmarshal([]byte(line), &got); err != nil {
				t.Fatalf("%s decode %q: %v", transport, line, err)
			}
			cancel()
			return got
		}
		t.Fatalf("%s GET %s closed before emitting a line (err=%v)", transport, path, sc.Err())
		return renderLog{}
	case "ws":
		wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + path
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			status := 0
			var body []byte
			if resp != nil {
				status = resp.StatusCode
				body, _ = io.ReadAll(resp.Body)
				_ = resp.Body.Close()
			}
			t.Fatalf("ws GET %s: dial failed (%d %s): %v", path, status, body, err)
		}
		defer conn.Close()
		if resp.StatusCode != http.StatusSwitchingProtocols {
			t.Fatalf("ws GET %s = HTTP %d, want 101", path, resp.StatusCode)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ws GET %s read: %v", path, err)
		}
		var got renderLog
		if err := json.Unmarshal(payload, &got); err != nil {
			t.Fatalf("ws decode %q: %v", payload, err)
		}
		return got
	default:
		t.Fatalf("unknown transport %q", transport)
		return renderLog{}
	}
}

// w36/009: hidden and missing sandbox IDs get the exact same 404 before
// streaming headers, WebSocket upgrade, or slot acquisition across NDJSON,
// SSE, and WebSocket; missing scoped key grants get 403 ahead of
// sandbox-specific filter errors and before listing on every surface.
func TestSandboxSubscribeAdmissionValidatesSelectionAndGrantsBeforeStreamOrSlot(t *testing.T) {
	sandboxes := &scriptedSandboxes{workspace: "tea-w36009", visible: []string{sbxMine}}
	grants := &fixedGrant{g: core.AllKeyGrant()}
	slots := &recordingSlotStore{}
	svc := &Service{
		Base:                    &core.Base{Client: fakeClientWith(), Namespace: "default", KeyGrants: grants},
		History:                 func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil },
		LabelValues:             func(context.Context, string, string, LogQuery) ([]string, error) { return []string{"info"}, nil },
		Sandboxes:               sandboxes,
		MaxSSEConns:             1,
		MaxSSEConnsPerSubject:   1,
		MaxSSEConnsPerWorkspace: 1,
		SubscriptionStore:       slots,
		RequestPollInterval:     50 * time.Millisecond,
		TailHeartbeatInterval:   time.Hour,
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	key := core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), key)))
	}))
	defer srv.Close()

	// 1. Missing and hidden sandbox IDs answer identical 404 SANDBOX_NOT_FOUND
	// before streaming headers, WS 101 upgrade, or slot acquisition on all 3
	// transports.
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		stUnknown, ctUnknown, bodyUnknown := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxUnknown)
		stHidden, ctHidden, bodyHidden := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxHidden)
		if stUnknown != http.StatusNotFound || !strings.Contains(bodyUnknown, "SANDBOX_NOT_FOUND") {
			t.Errorf("%s missing sandbox = %d (%s) %s, want 404 SANDBOX_NOT_FOUND", transport, stUnknown, ctUnknown, bodyUnknown)
		}
		if strings.Contains(ctUnknown, "ndjson") || strings.Contains(ctUnknown, "event-stream") {
			t.Errorf("%s missing sandbox leaked streaming content-type %q", transport, ctUnknown)
		}
		if stHidden != stUnknown || ctHidden != ctUnknown || strings.ReplaceAll(bodyHidden, sbxHidden, sbxUnknown) != bodyUnknown {
			t.Errorf("%s hidden sandbox = %d (%s) %s, want identical to missing %d (%s) %s",
				transport, stHidden, ctHidden, bodyHidden, stUnknown, ctUnknown, bodyUnknown)
		}
	}
	if acq, _ := slots.counts(); acq != 0 {
		t.Errorf("missing/hidden sandbox refusals acquired %d subscription slots, want 0", acq)
	}
	if got := svc.sseConns.Load(); got != 0 {
		t.Errorf("sseConns after missing/hidden sandbox refusals = %d, want 0", got)
	}

	// 2. Missing key grants (monitoring:read alone OR sandboxes:read alone) get
	// 403 api_key_permission_denied BEFORE sandbox-specific filter errors and
	// BEFORE calling Sandboxes, across all 3 subscribe transports, REST history,
	// REST label discovery, GraphQL, and MCP.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	cs := mcpClientAs(t, svc, &key)
	keyCtx := core.WithIdentity(context.Background(), key)

	for _, grantCase := range []struct {
		name    string
		entries []string
	}{
		{"monitoring-only", []string{"monitoring:read"}},
		{"sandboxes-only", []string{"sandboxes:read"}},
	} {
		t.Run(grantCase.name, func(t *testing.T) {
			grants.set(core.KeyGrantFromEntries(grantCase.entries))
			sandboxes.resetCounts()
			slots.reset()

			for _, transport := range []string{"ndjson", "sse", "ws"} {
				for _, filter := range []string{"type=app", "instance=x", "statusCode=500", "resource=web"} {
					var firstBody string
					for _, group := range []string{sbxGroup, unknownSbg} {
						st, _, body := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource="+group+"&"+filter)
						if st != http.StatusForbidden || !strings.Contains(body, core.KeyPermissionDeniedCode) {
							t.Errorf("%s %s %s on %s = %d %s, want 403 %s", grantCase.name, transport, filter, group, st, body, core.KeyPermissionDeniedCode)
						}
						if firstBody != "" && body != firstBody {
							t.Errorf("%s %s %s body differs by group: %s vs %s", grantCase.name, transport, filter, body, firstBody)
						}
						firstBody = body
					}
				}
			}
			for _, path := range []string{
				"/v1/logs?resource=" + sbxGroup + "&type=app",
				"/v1/logs?resource=" + sbxGroup + "&resource=web",
				"/v1/logs/values?resource=" + sbxGroup + "&label=instance",
				"/v1/logs/values?resource=" + sbxGroup + "&label=level&type=app",
			} {
				req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), core.KeyPermissionDeniedCode) {
					t.Errorf("%s GET %s = %d %s, want 403 %s", grantCase.name, path, resp.StatusCode, body, core.KeyPermissionDeniedCode)
				}
			}
			for name, doc := range map[string]string{
				"logs":           fmt.Sprintf(`{ logs(resource: %q, type: "app") { hasMore } }`, sbxGroup),
				"logLabelValues": fmt.Sprintf(`{ logLabelValues(resource: %q, label: "instance") }`, sbxGroup),
				"logRetention":   fmt.Sprintf(`{ logRetention(resource: %q) { plan days } }`, sbxGroup),
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: keyCtx, RequestString: doc})
				raw, _ := json.Marshal(res.Errors)
				if len(res.Errors) == 0 || !strings.Contains(string(raw), core.KeyPermissionDeniedCode) {
					t.Errorf("%s GraphQL %s = %s, want %s", grantCase.name, name, raw, core.KeyPermissionDeniedCode)
				}
			}
			for _, tc := range []struct {
				tool string
				args map[string]any
			}{
				{"list_logs", map[string]any{"resource": []string{sbxGroup}, "type": []string{"app"}}},
				{"list_log_label_values", map[string]any{"resource": []string{sbxGroup}, "label": "instance"}},
			} {
				out, err := cs.CallTool(keyCtx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
				text := ""
				if err == nil && len(out.Content) > 0 {
					text = out.Content[0].(*mcp.TextContent).Text
				}
				if err != nil || !out.IsError || !strings.Contains(text, core.KeyPermissionDeniedCode) {
					t.Errorf("%s MCP %s = err=%v isError=%v %q, want %s", grantCase.name, tc.tool, err, out != nil && out.IsError, text, core.KeyPermissionDeniedCode)
				}
			}
			if wsCalls, scopeCalls, _ := sandboxes.splitCallCounts(); wsCalls != 0 || scopeCalls != 0 {
				t.Errorf("%s called Sandboxes (workspace=%d, scope=%d), want 0", grantCase.name, wsCalls, scopeCalls)
			}
			if acq, _ := slots.counts(); acq != 0 {
				t.Errorf("%s acquired %d subscription slots, want 0", grantCase.name, acq)
			}
		})
	}
}

// w36/009: in a group with 101 live sandboxes, selecting one streams across all
// three transports and succeeds across REST, GraphQL, MCP, and the drawer; an
// unfiltered read still gets too_many_resources before headers/upgrade/slot;
// and GraphQL logRetention succeeds without enumerating group members.
func TestSandboxGroup101SelectionStreamsAndLogRetentionNeverListsMembers(t *testing.T) {
	many := make([]string, maxLogResources+1)
	for i := range many {
		many[i] = fmt.Sprintf("sbx-d4b2c0j5lhkc73a1%04d", i)
	}
	selected := many[0]
	now := time.Now().UTC().Truncate(time.Second)

	sandboxes := &scriptedSandboxes{workspace: "tea-w36009-101", visible: many}
	slots := &recordingSlotStore{}
	svc := &Service{
		Base: &core.Base{
			Client: fakeClientWith(), Namespace: "default",
			Plans: &tenantPlans{plan: "hobby"},
		},
		History: func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
			if !slices.Equal(q.sandboxes, []string{selected}) {
				return nil, fmt.Errorf("unexpected sandboxes queried: %v", q.sandboxes)
			}
			return []LogEntry{{
				Timestamp: now.Format(time.RFC3339Nano),
				Message:   "selected-1-of-101",
				Labels:    map[string]string{LabelSandbox: selected, LabelType: LogTypeSandbox, LabelLevel: "info"},
			}}, nil
		},
		LabelValues: func(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
			if !slices.Equal(q.sandboxes, []string{selected}) {
				return nil, fmt.Errorf("unexpected sandboxes queried for values: %v", q.sandboxes)
			}
			if label == LabelLevel {
				return []string{"info"}, nil
			}
			return []string{LogTypeSandbox}, nil
		},
		Sandboxes:               sandboxes,
		MaxSSEConns:             1,
		MaxSSEConnsPerSubject:   1,
		MaxSSEConnsPerWorkspace: 1,
		SubscriptionStore:       slots,
		RequestPollInterval:     20 * time.Millisecond,
		TailHeartbeatInterval:   time.Hour,
		RevalidateInterval:      time.Hour,
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// 1. Selecting 1 of 101 streams on NDJSON, SSE, and WebSocket.
	startParam := url.QueryEscape(now.Add(-5 * time.Second).Format(time.RFC3339))
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		got := subscribeFirstLine(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+selected+"&startTime="+startParam)
		if got.Message != "selected-1-of-101" {
			t.Errorf("%s streamed %+v, want selected-1-of-101", transport, got)
		}
		// Wait for the server handler to observe the client close and release
		// its single MaxSSEConns slot before opening the next request.
		waitFor(t, func() bool { return svc.sseConns.Load() == 0 })
	}

	// 2. Unfiltered 101 in range still gets 400 too_many_resources before
	// headers, WebSocket upgrade, or slot acquisition on all 3 transports.
	slots.reset()
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		st, ct, body := subscribeRefusal(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+startParam)
		if st != http.StatusBadRequest || !strings.Contains(body, "too_many_resources") {
			t.Errorf("%s unfiltered 101 = %d (%s) %s, want 400 too_many_resources", transport, st, ct, body)
		}
	}
	if acq, _ := slots.counts(); acq != 0 {
		t.Errorf("unfiltered 101 refusals acquired %d slots, want 0", acq)
	}

	// 3. GraphQL logRetention succeeds on the 101-sandbox group and NEVER
	// enumerates group members (0 SandboxLogScope calls, 1 SandboxLogWorkspace).
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	sandboxes.resetCounts()
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: fmt.Sprintf(`{ logRetention(resource: %q) { plan days } }`, sbxGroup),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL logRetention on 101-sandbox group failed: %v", res.Errors)
	}
	ret := res.Data.(map[string]any)["logRetention"].(map[string]any)
	if ret["plan"] != "hobby" || ret["days"] != 7 {
		t.Errorf("GraphQL logRetention = %v, want hobby / 7 days", ret)
	}
	if wsCalls, scopeCalls, _ := sandboxes.splitCallCounts(); wsCalls != 1 || scopeCalls != 0 {
		t.Errorf("GraphQL logRetention called Sandboxes (workspace=%d, scope=%d), want (1, 0)", wsCalls, scopeCalls)
	}

	// 4. Cross-surface parity: REST history & label discovery agree with
	// GraphQL, MCP, and the dashboard drawer's exact combination (logRetention +
	// GraphQL logs + SSE subscribe with ownerId + sandbox).
	endParam := url.QueryEscape(now.Add(5 * time.Second).Format(time.RFC3339))
	restLogsRec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&sandbox="+selected+"&startTime="+startParam+"&endTime="+endParam)
	if restLogsRec.Code != http.StatusOK {
		t.Fatalf("REST /v1/logs selected 1/101 = %d %s", restLogsRec.Code, restLogsRec.Body)
	}
	var restPage renderLogList
	if err := json.Unmarshal(restLogsRec.Body.Bytes(), &restPage); err != nil || len(restPage.Logs) != 1 || restPage.Logs[0].Message != "selected-1-of-101" {
		t.Fatalf("REST /v1/logs = %+v (%v)", restPage, err)
	}
	restValRec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&sandbox="+selected+"&label=level&startTime="+startParam+"&endTime="+endParam)
	if restValRec.Code != http.StatusOK || strings.TrimSpace(restValRec.Body.String()) != `["info"]` {
		t.Fatalf("REST /v1/logs/values selected 1/101 = %d %s", restValRec.Code, restValRec.Body)
	}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label=level&startTime="+startParam+"&endTime="+endParam); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too_many_resources") {
		t.Errorf("REST /v1/logs/values unfiltered 101 = %d %s, want 400 too_many_resources", rec.Code, rec.Body)
	}

	gqlLogs := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: fmt.Sprintf(`{ logs(resource: %q, sandbox: [%q], startTime: %q, endTime: %q) { logs { message sandbox } } }`,
			sbxGroup, selected, now.Add(-5*time.Second).Format(time.RFC3339), now.Add(5*time.Second).Format(time.RFC3339)),
	})
	if len(gqlLogs.Errors) > 0 {
		t.Fatalf("GraphQL logs selected 1/101: %v", gqlLogs.Errors)
	}
	gqlRows := gqlLogs.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any)
	if len(gqlRows) != 1 || gqlRows[0].(map[string]any)["message"] != "selected-1-of-101" {
		t.Errorf("GraphQL logs = %v", gqlRows)
	}
	gqlVals := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: fmt.Sprintf(`{ logLabelValues(resource: %q, sandbox: [%q], label: "level", startTime: %q, endTime: %q) }`,
			sbxGroup, selected, now.Add(-5*time.Second).Format(time.RFC3339), now.Add(5*time.Second).Format(time.RFC3339)),
	})
	if len(gqlVals.Errors) > 0 || !slices.Equal(gqlVals.Data.(map[string]any)["logLabelValues"].([]any), []any{"info"}) {
		t.Errorf("GraphQL logLabelValues selected 1/101 = %v %v", gqlVals.Data, gqlVals.Errors)
	}
	gqlUnfiltered := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: fmt.Sprintf(`{ logs(resource: %q) { hasMore } }`, sbxGroup),
	})
	if len(gqlUnfiltered.Errors) == 0 || !strings.Contains(gqlUnfiltered.Errors[0].Message, "at most 100") {
		t.Errorf("GraphQL unfiltered 101 = %v, want too_many_resources", gqlUnfiltered.Errors)
	}

	cs := mcpClient(t, svc)
	mcpLogsOut, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_logs",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup},
			"sandbox":   []string{selected},
			"startTime": now.Add(-5 * time.Second).Format(time.RFC3339),
			"endTime":   now.Add(5 * time.Second).Format(time.RFC3339),
		},
	})
	if err != nil || mcpLogsOut.IsError {
		t.Fatalf("MCP list_logs selected 1/101 = %v %+v", err, mcpLogsOut)
	}
	var mcpPage renderLogList
	if err := json.Unmarshal([]byte(mcpLogsOut.Content[0].(*mcp.TextContent).Text), &mcpPage); err != nil || len(mcpPage.Logs) != 1 || mcpPage.Logs[0].Message != "selected-1-of-101" {
		t.Errorf("MCP list_logs = %+v (%v)", mcpPage, err)
	}
	mcpValsOut, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_log_label_values",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup},
			"sandbox":   []string{selected},
			"label":     "level",
			"startTime": now.Add(-5 * time.Second).Format(time.RFC3339),
			"endTime":   now.Add(5 * time.Second).Format(time.RFC3339),
		},
	})
	if err != nil || mcpValsOut.IsError || strings.TrimSpace(mcpValsOut.Content[0].(*mcp.TextContent).Text) != `["info"]` {
		t.Errorf("MCP list_log_label_values selected 1/101 = %v %+v", err, mcpValsOut)
	}
	mcpUnfiltered, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_logs",
		Arguments: map[string]any{"resource": []string{sbxGroup}},
	})
	if err != nil || !mcpUnfiltered.IsError || !strings.Contains(mcpUnfiltered.Content[0].(*mcp.TextContent).Text, "too_many_resources") {
		t.Errorf("MCP list_logs unfiltered 101 = %v %+v, want too_many_resources", err, mcpUnfiltered)
	}

	// Drawer flow: SSE subscribe with ownerId + sandbox + startTime on the 101-sandbox group.
	drawerLine := subscribeFirstLine(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+sbxGroup+"&ownerId=tea-w36009-101&sandbox="+selected+"&startTime="+startParam)
	if drawerLine.Message != "selected-1-of-101" {
		t.Errorf("drawer SSE = %+v, want selected-1-of-101", drawerLine)
	}
}

// w36/009: the workspace plan's retention floor is applied before selecting and
// counting group members, so sandboxes that ended before retention never count
// toward the 100-resource limit across REST, GraphQL, MCP, and all three
// subscribe transports.
func TestSandboxGroupRetentionFloorAppliesBeforeCountingMembers(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	oldCreated := now.Add(-25 * day)
	oldEnded := now.Add(-20 * day)
	recentCreated := now.Add(-2 * time.Hour)

	timed := make([]scriptedSandbox, 0, maxLogResources+2)
	for i := range maxLogResources + 1 {
		timed = append(timed, scriptedSandbox{
			id:           fmt.Sprintf("sbx-d4b2c0j5lhkc73b1%04d", i),
			createdAt:    oldCreated,
			terminatedAt: oldEnded,
		})
	}
	liveID := sbxMine
	timed = append(timed, scriptedSandbox{id: liveID, createdAt: recentCreated})

	makeSvc := func(plan string) (*Service, *scriptedSandboxes, *httptest.Server) {
		sb := &scriptedSandboxes{workspace: "tea-w36009-ret", timed: slices.Clone(timed)}
		svc := &Service{
			Base: &core.Base{
				Client: fakeClientWith(), Namespace: "default",
				Plans: &tenantPlans{plan: plan},
			},
			History: func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
				if !slices.Equal(q.sandboxes, []string{liveID}) {
					return nil, fmt.Errorf("expected only in-retention sandbox [%s], got %d sandboxes", liveID, len(q.sandboxes))
				}
				return []LogEntry{{
					Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
					Message:   "in-retention-line",
					Labels:    map[string]string{LabelSandbox: liveID, LabelType: LogTypeSandbox, LabelLevel: "info"},
				}}, nil
			},
			LabelValues: func(_ context.Context, _ string, _ string, q LogQuery) ([]string, error) {
				if !slices.Equal(q.sandboxes, []string{liveID}) {
					return nil, fmt.Errorf("expected only in-retention sandbox [%s], got %d sandboxes", liveID, len(q.sandboxes))
				}
				return []string{"info"}, nil
			},
			Sandboxes:             sb,
			RequestPollInterval:   20 * time.Millisecond,
			TailHeartbeatInterval: time.Hour,
			RevalidateInterval:    time.Hour,
		}
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		return svc, sb, srv
	}

	// 1. Hobby (7-day retention) querying 30 days back: the 101 sandboxes ended
	// 20 days ago are excluded before counting, leaving only liveID across
	// REST history, REST values, all 3 subscribe transports, GraphQL, and MCP.
	hobbySvc, hobbySB, hobbySrv := makeSvc("hobby")
	thirtyDaysAgo := now.Add(-30 * day).Format(time.RFC3339)
	startQ := url.QueryEscape(thirtyDaysAgo)

	if rec := serveREST(hobbySvc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&startTime="+startQ); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "in-retention-line") {
		t.Fatalf("Hobby 30d REST /v1/logs = %d %s, want 200 with in-retention-line", rec.Code, rec.Body)
	}
	gotSince, _ := hobbySB.lastWindow()
	wantFloor := now.Add(-7 * day)
	if gotSince.Before(wantFloor.Add(-time.Minute)) || gotSince.After(wantFloor.Add(time.Minute)) {
		t.Errorf("SandboxLogScope Since = %s, want Hobby retention floor near %s", gotSince, wantFloor)
	}
	if rec := serveREST(hobbySvc, http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label=level&startTime="+startQ); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["info"]` {
		t.Errorf("Hobby 30d REST /v1/logs/values = %d %s, want 200 [\"info\"]", rec.Code, rec.Body)
	}
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		got := subscribeFirstLine(t, hobbySrv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+startQ)
		if got.Message != "in-retention-line" {
			t.Errorf("Hobby 30d %s = %+v, want in-retention-line", transport, got)
		}
	}
	schema, err := gqlSchema(hobbySvc)
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: fmt.Sprintf(`{ logs(resource: %q, startTime: %q) { logs { message } } }`, sbxGroup, thirtyDaysAgo),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("Hobby 30d GraphQL logs = %v", gqlRes.Errors)
	}
	gqlVals := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: fmt.Sprintf(`{ logLabelValues(resource: %q, label: "level", startTime: %q) }`, sbxGroup, thirtyDaysAgo),
	})
	if len(gqlVals.Errors) > 0 || !slices.Equal(gqlVals.Data.(map[string]any)["logLabelValues"].([]any), []any{"info"}) {
		t.Errorf("Hobby 30d GraphQL logLabelValues = %v %v", gqlVals.Data, gqlVals.Errors)
	}
	cs := mcpClient(t, hobbySvc)
	if out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_logs",
		Arguments: map[string]any{"resource": []string{sbxGroup}, "startTime": thirtyDaysAgo},
	}); err != nil || out.IsError || !strings.Contains(out.Content[0].(*mcp.TextContent).Text, "in-retention-line") {
		t.Errorf("Hobby 30d MCP list_logs = %v %+v", err, out)
	}
	if out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_log_label_values",
		Arguments: map[string]any{"resource": []string{sbxGroup}, "label": "level", "startTime": thirtyDaysAgo},
	}); err != nil || out.IsError || strings.TrimSpace(out.Content[0].(*mcp.TextContent).Text) != `["info"]` {
		t.Errorf("Hobby 30d MCP list_log_label_values = %v %+v", err, out)
	}

	// 2. Entirely pre-retention window [now-20d, now-10d] on Hobby with 101 live
	// sandboxes: returns empty without listing members or hitting too_many_resources.
	hobbySB.mu.Lock()
	hobbySB.timed = nil
	hobbySB.visible = make([]string, maxLogResources+1)
	for i := range hobbySB.visible {
		hobbySB.visible[i] = fmt.Sprintf("sbx-d4b2c0j5lhkc73c1%04d", i)
	}
	hobbySB.mu.Unlock()
	hobbySB.resetCounts()
	preStart := url.QueryEscape(now.Add(-20 * day).Format(time.RFC3339))
	preEnd := url.QueryEscape(now.Add(-10 * day).Format(time.RFC3339))
	if rec := serveREST(hobbySvc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&startTime="+preStart+"&endTime="+preEnd); rec.Code != http.StatusOK {
		t.Fatalf("Hobby pre-retention window REST /v1/logs = %d %s, want 200 empty", rec.Code, rec.Body)
	}
	if _, scopeCalls, _ := hobbySB.splitCallCounts(); scopeCalls != 0 {
		t.Errorf("Hobby pre-retention window listed members %d times, want 0", scopeCalls)
	}

	// 3. Control: Scale (30-day retention) with the exact same 101 sandboxes
	// ended 20 days ago and 30d startTime DOES count them -> 400 too_many_resources.
	scaleSvc, _, scaleSrv := makeSvc("scale")
	if rec := serveREST(scaleSvc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&startTime="+startQ); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "too_many_resources") {
		t.Errorf("Scale 30d REST /v1/logs = %d %s, want 400 too_many_resources", rec.Code, rec.Body)
	}
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		st, _, body := subscribeRefusal(t, scaleSrv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+startQ)
		if st != http.StatusBadRequest || !strings.Contains(body, "too_many_resources") {
			t.Errorf("Scale 30d %s = %d %s, want 400 too_many_resources", transport, st, body)
		}
	}

	// 4. Unfiltered live tail with NO startTime on Scale with 101 ended sandboxes
	// + 1 live sandbox: defaults Since to now-1s during admission too, so the
	// ended sandboxes do not trigger too_many_resources and the live one streams.
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		got := subscribeFirstLine(t, scaleSrv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup)
		if got.Message != "in-retention-line" {
			t.Errorf("unfiltered live tail (%s) = %+v, want in-retention-line", transport, got)
		}
	}
}
