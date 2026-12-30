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
	"sync/atomic"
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
	groups         map[string][]string // optional multi-group visible map; nil falls back to sbxGroup + visible/timed
	groupRefuse    map[string]error    // optional per-group refusal (e.g. revoking one group mid-tail)
	workspaceCalls int
	scopeCalls     int
	scopesCalls    int
	fresh          int
	freshByGroup   map[string]int
	lastSince      time.Time
	lastUntil      time.Time
	queries        []SandboxLogQuery
	refuse         error // set to refuse every read from now on
}

func (s *scriptedSandboxes) groupVisibleLocked(group string) ([]string, bool, error) {
	if s.refuse != nil {
		return nil, false, s.refuse
	}
	if err := s.groupRefuse[group]; err != nil {
		return nil, false, err
	}
	if s.groups != nil {
		vis, ok := s.groups[group]
		if !ok {
			return nil, false, core.SandboxGroupNotFound(group)
		}
		return vis, true, nil
	}
	if group != sbxGroup {
		return nil, false, core.SandboxGroupNotFound(group)
	}
	return s.visible, false, nil
}

func (s *scriptedSandboxes) SandboxLogWorkspace(_ context.Context, group string) (SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaceCalls++
	if _, _, err := s.groupVisibleLocked(group); err != nil {
		return SandboxLogScope{}, err
	}
	return SandboxLogScope{Group: group, Workspace: s.workspace, Namespace: s.workspace + sbxSandboxs}, nil
}

func (s *scriptedSandboxes) SandboxLogScope(_ context.Context, q SandboxLogQuery) (SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scopeCalls++
	s.lastSince = q.Since
	s.lastUntil = q.Until
	s.queries = append(s.queries, q)
	if q.Fresh {
		s.fresh++
		if s.freshByGroup == nil {
			s.freshByGroup = map[string]int{}
		}
		s.freshByGroup[q.Group]++
	}
	vis, multi, err := s.groupVisibleLocked(q.Group)
	if err != nil {
		return SandboxLogScope{}, err
	}
	scope := SandboxLogScope{Group: q.Group, Workspace: s.workspace, Namespace: s.workspace + sbxSandboxs, Sandboxes: []string{}}
	if !multi && len(s.timed) > 0 {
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
		scope.Sandboxes = slices.Clone(vis)
		return scope, nil
	}
	for _, id := range q.Sandboxes {
		if slices.Contains(scope.Sandboxes, id) {
			continue
		}
		if !slices.Contains(vis, id) {
			return SandboxLogScope{}, core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", map[string]any{"id": id})
		}
		scope.Sandboxes = append(scope.Sandboxes, id)
	}
	return scope, nil
}

func (s *scriptedSandboxes) SandboxLogScopes(_ context.Context, q SandboxLogScopesQuery) ([]SandboxLogScope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scopesCalls++
	if q.Fresh {
		s.fresh++
	}
	groups := make([]string, 0, len(q.Groups))
	for _, g := range q.Groups {
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	scopes := make([]SandboxLogScope, len(groups))
	groupBoxes := make([][]string, len(groups))
	for i, g := range groups {
		vis, multi, err := s.groupVisibleLocked(g)
		if err != nil {
			return nil, err
		}
		scopes[i] = SandboxLogScope{
			Group:     g,
			Workspace: s.workspace,
			Namespace: s.workspace + sbxSandboxs,
			Sandboxes: []string{},
		}
		if !multi && len(s.timed) > 0 {
			ids := make([]string, len(s.timed))
			for j, box := range s.timed {
				ids[j] = box.id
			}
			groupBoxes[i] = ids
		} else {
			groupBoxes[i] = vis
		}
	}
	ownerIdx := make(map[string]int)
	for i, boxes := range groupBoxes {
		for _, id := range boxes {
			if _, exists := ownerIdx[id]; !exists {
				ownerIdx[id] = i
			}
		}
	}
	seen := make(map[string]struct{}, len(q.Sandboxes))
	for _, id := range q.Sandboxes {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		idx, ok := ownerIdx[id]
		if !ok {
			return nil, core.NewNotFoundError("SANDBOX_NOT_FOUND", "sandbox not found", map[string]any{"id": id})
		}
		scopes[idx].Sandboxes = append(scopes[idx].Sandboxes, id)
	}
	return scopes, nil
}

func (s *scriptedSandboxes) callCount() (calls, fresh int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workspaceCalls + s.scopeCalls + s.scopesCalls, s.fresh
}

func (s *scriptedSandboxes) splitCallCounts() (workspaceCalls, scopeCalls, fresh int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workspaceCalls, s.scopeCalls + s.scopesCalls, s.fresh
}

func (s *scriptedSandboxes) scopesCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scopesCalls
}

func (s *scriptedSandboxes) resetCounts() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaceCalls = 0
	s.scopeCalls = 0
	s.scopesCalls = 0
	s.fresh = 0
	s.freshByGroup = nil
	s.lastSince = time.Time{}
	s.lastUntil = time.Time{}
	s.queries = nil
}

func (s *scriptedSandboxes) scopeQueries() []SandboxLogQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queries)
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

func (s *scriptedSandboxes) setGroupRefuse(group string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.groupRefuse == nil {
		s.groupRefuse = map[string]error{}
	}
	s.groupRefuse[group] = err
}

func (s *scriptedSandboxes) freshCount(group string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.freshByGroup[group]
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

	// Label values: Render's levels (w6/344) and the caller's sandbox's one
	// type.
	values := func(label string) []string {
		rec := f.serve(httptest.NewRequest(http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label="+label+"&"+f.window, nil))
		var got []string
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("values %s = %d %s", label, rec.Code, rec.Body)
		}
		return got
	}
	if got := values("level"); !slices.Equal(got, renderLevels) {
		t.Errorf("level values = %v, want Render's %v", got, renderLevels)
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
	// REST answers an unknown group in Render's words (w6/382), MCP relays
	// them as Render's handler does (w6/397), and GraphQL answers in bex's.
	unknownGroup := ask(unknownSbg, "")
	for _, surface := range []string{"REST logs", "REST values", "REST subscribe"} {
		if r := unknownGroup[surface]; r.status != http.StatusNotFound || !strings.Contains(r.body, `"message":"not found"`) {
			t.Fatalf("an unknown group on %s = %+v, want 404 not found", surface, r)
		}
	}
	for _, surface := range []string{"MCP list_logs", "MCP list_log_label_values"} {
		if r := unknownGroup[surface]; r.status != 1 || r.body != "received response code 404: not found" {
			t.Fatalf("an unknown group on %s = %+v, want the relayed 404", surface, r)
		}
	}
	if r := unknownGroup["GQL logs"]; !strings.Contains(r.body, "sandbox group not found") {
		t.Fatalf("an unknown group on GraphQL = %+v, want sandbox group not found", r)
	}
	const foreignGroup = "sbg-d4b2c0j5lhkc73a1b2h0"
	same("another workspace's group", ask(foreignGroup, ""), unknownGroup, foreignGroup, unknownSbg)
	same("another workspace's group, with a sandbox", ask(foreignGroup, sbxMine), ask(unknownSbg, sbxMine), foreignGroup, unknownSbg)

	// Filters a sandbox line cannot carry are 400s naming the contract, a
	// type that names no line among them (w6/346), and no group's sandboxes
	// are listed. A group it cannot find answers first, as Render's /logs
	// answers it (read live 2026-12-24, w6/382).
	_, before, _ := sandboxes.splitCallCounts()
	for _, filter := range []string{"statusCode=500", "instance=srv-x-abcde", "type=app", "type=bogus", "type=all", "build=dep-d4b2c0j5lhkc73a1b2c0", "path=/x"} {
		if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&"+filter); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sandbox") {
			t.Errorf("%s on %s = %d %s, want a named 400", filter, sbxGroup, rec.Code, rec.Body)
		}
		if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+unknownSbg+"&"+filter); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"not found"`) {
			t.Errorf("%s on %s = %d %s, want the group's 404", filter, unknownSbg, rec.Code, rec.Body)
		}
	}
	// A sandbox group read beside a service is refused, as is too wide a read.
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&resource=web"); rec.Code != http.StatusBadRequest {
		t.Errorf("a group beside a service = %d %s", rec.Code, rec.Body)
	}
	if _, after, _ := sandboxes.splitCallCounts(); after != before {
		t.Errorf("a group's sandboxes were listed %d times for requests refused by their filters", after-before)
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

func (r *recordingSlotStore) AcquireStreamLease(context.Context, core.StreamLease, time.Time, time.Duration, core.StreamCaps) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.acquires++
	return nil
}

func (r *recordingSlotStore) RenewStreamLease(context.Context, string, time.Time) error {
	return nil
}

func (r *recordingSlotStore) ReleaseStreamLease(context.Context, string) error {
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
	if got := svc.tails.Held(); got != 0 {
		t.Errorf("tail leases after missing/hidden sandbox refusals = %d, want 0", got)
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
			if !slices.Equal(q.sandboxes, []string{selected}) || label != LabelType {
				return nil, fmt.Errorf("unexpected values read: %s of %v", label, q.sandboxes)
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
		waitFor(t, func() bool { return svc.tails.Held() == 0 })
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
	restValRec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&sandbox="+selected+"&label=type&startTime="+startParam+"&endTime="+endParam)
	if restValRec.Code != http.StatusOK || strings.TrimSpace(restValRec.Body.String()) != `["sandbox"]` {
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
		RequestString: fmt.Sprintf(`{ logLabelValues(resource: %q, sandbox: [%q], label: "type", startTime: %q, endTime: %q) }`,
			sbxGroup, selected, now.Add(-5*time.Second).Format(time.RFC3339), now.Add(5*time.Second).Format(time.RFC3339)),
	})
	if len(gqlVals.Errors) > 0 || !slices.Equal(gqlVals.Data.(map[string]any)["logLabelValues"].([]any), []any{"sandbox"}) {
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
			"label":     "type",
			"startTime": now.Add(-5 * time.Second).Format(time.RFC3339),
			"endTime":   now.Add(5 * time.Second).Format(time.RFC3339),
		},
	})
	if err != nil || mcpValsOut.IsError || strings.TrimSpace(mcpValsOut.Content[0].(*mcp.TextContent).Text) != `["sandbox"]` {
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
				return []string{LogTypeSandbox}, nil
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
	if rec := serveREST(hobbySvc, http.MethodGet, "/v1/logs/values?resource="+sbxGroup+"&label=type&startTime="+startQ); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `["sandbox"]` {
		t.Errorf("Hobby 30d REST /v1/logs/values = %d %s, want 200 [\"sandbox\"]", rec.Code, rec.Body)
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
		RequestString: fmt.Sprintf(`{ logLabelValues(resource: %q, label: "type", startTime: %q) }`, sbxGroup, thirtyDaysAgo),
	})
	if len(gqlVals.Errors) > 0 || !slices.Equal(gqlVals.Data.(map[string]any)["logLabelValues"].([]any), []any{"sandbox"}) {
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
		Arguments: map[string]any{"resource": []string{sbxGroup}, "label": "type", "startTime": thirtyDaysAgo},
	}); err != nil || out.IsError || strings.TrimSpace(out.Content[0].(*mcp.TextContent).Text) != `["sandbox"]` {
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

const (
	sbxGroup2    = "sbg-d4b2c0j5lhkc73a1b2c2"
	sbxGroup3    = "sbg-d4b2c0j5lhkc73a1b2c3"
	sbxOneSel    = "sbx-d4b2c0j5lhkc73a1b2d1"
	sbxOneUnsel  = "sbx-d4b2c0j5lhkc73a1b2d2"
	sbxTwoSel    = "sbx-d4b2c0j5lhkc73a1b2d3"
	sbxTwoUnsel  = "sbx-d4b2c0j5lhkc73a1b2d4"
	sbxThreeOnly = "sbx-d4b2c0j5lhkc73a1b2d5"
)

// sandboxMemoryStore is a deterministic, race-safe in-memory store for sandbox
// lines that honors namespace, q.sandboxes, time window, level, direction, and
// limit identically to Loki's query_range / label-values semantics, while
// recording every queried sandbox slice.
type sandboxMemoryStore struct {
	mu      sync.Mutex
	entries []LogEntry // stored with namespace in Labels["_ns"]
	reads   [][]string // q.sandboxes per History call
	valReqs [][]string // q.sandboxes per LabelValues call
}

func (m *sandboxMemoryStore) add(ns, sandbox, level string, at time.Time, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, LogEntry{
		Timestamp: at.UTC().Format(time.RFC3339Nano),
		Message:   msg,
		Labels: map[string]string{
			"_ns":        ns,
			LabelSandbox: sandbox,
			LabelLevel:   level,
			LabelType:    LogTypeSandbox,
		},
	})
}

func (m *sandboxMemoryStore) resetCounts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads = nil
	m.valReqs = nil
}

func (m *sandboxMemoryStore) recordedReads() (reads, valReqs [][]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.reads), slices.Clone(m.valReqs)
}

func (m *sandboxMemoryStore) matchLocked(ns string, q LogQuery) []LogEntry {
	from := q.readFrom()
	var out []LogEntry
	for _, e := range m.entries {
		if e.Labels["_ns"] != ns {
			continue
		}
		if !slices.Contains(q.sandboxes, e.Labels[LabelSandbox]) {
			continue
		}
		t, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
		if !from.IsZero() && t.Before(from) {
			continue
		}
		if !q.End.IsZero() && t.After(q.End) {
			continue
		}
		if len(q.Level) > 0 && !slices.Contains(q.Level, e.Labels[LabelLevel]) {
			continue
		}
		if !q.matchesText(e.Message) {
			continue
		}
		labels := make(map[string]string, len(e.Labels)-1)
		for k, v := range e.Labels {
			if k != "_ns" {
				labels[k] = v
			}
		}
		out = append(out, LogEntry{Timestamp: e.Timestamp, Message: e.Message, Labels: labels})
	}
	slices.SortStableFunc(out, func(a, b LogEntry) int {
		switch {
		case core.TimestampLess(a.Timestamp, b.Timestamp):
			return -1
		case core.TimestampLess(b.Timestamp, a.Timestamp):
			return 1
		default:
			return 0
		}
	})
	return out
}

func (m *sandboxMemoryStore) history(_ context.Context, ns string, q LogQuery) ([]LogEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reads = append(m.reads, slices.Clone(q.sandboxes))
	matched := m.matchLocked(ns, q)
	lim := int(q.Limit)
	if lim <= 0 || len(matched) <= lim {
		return matched, nil
	}
	if q.Direction == DirectionForward {
		return matched[:lim], nil
	}
	return matched[len(matched)-lim:], nil
}

func (m *sandboxMemoryStore) labelValues(_ context.Context, ns, label string, q LogQuery) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.valReqs = append(m.valReqs, slices.Clone(q.sandboxes))
	matched := m.matchLocked(ns, q)
	var vals []string
	for _, e := range matched {
		if v := e.Labels[label]; v != "" {
			vals = append(vals, v)
		}
	}
	return vals, nil
}

// oneDayStart is the latest whole second, no later than t, from which a window
// of length d stays within one UTC day. A day label's values are read once for
// each day the window touches (readByDay), so a test that counts those reads
// takes its window from here and counts the same at any time of day.
func oneDayStart(t time.Time, d time.Duration) time.Time {
	return earlier(t.UTC(), dayEnd(utcDay(t)).Add(-d)).Truncate(time.Second)
}

func renderLogLabel(l renderLog, name string) string {
	for _, lbl := range l.Labels {
		if lbl.Name == name {
			return lbl.Value
		}
	}
	return ""
}

// subscribeLines opens /v1/logs/subscribe over NDJSON, SSE, or WebSocket and
// reads wantCount renderLog frames before closing cleanly.
func subscribeLines(t *testing.T, baseURL, transport, path string, wantCount int) []renderLog {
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
		var out []renderLog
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
			out = append(out, got)
			if len(out) >= wantCount {
				cancel()
				return out
			}
		}
		t.Fatalf("%s GET %s closed after %d/%d frames (err=%v)", transport, path, len(out), wantCount, sc.Err())
		return nil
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
		var out []renderLog
		for len(out) < wantCount {
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, payload, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("ws GET %s read %d/%d: %v", path, len(out), wantCount, err)
			}
			var got renderLog
			if err := json.Unmarshal(payload, &got); err != nil {
				t.Fatalf("ws decode %q: %v", payload, err)
			}
			out = append(out, got)
		}
		return out
	default:
		t.Fatalf("unknown transport %q", transport)
		return nil
	}
}

// w36/m1047: selecting sandboxes across multiple sandbox groups partitions
// named IDs once across the authorized groups for history, label discovery,
// pagination (both directions + lineBeyond next-page probes), and live tails
// (NDJSON, SSE, WebSocket), skips groups with zero selected members without
// widening them, and refuses unknown, hidden or out-of-scope IDs identically
// to single-group reads before reads, slot admission or WebSocket upgrade.
func TestMultiGroupSandboxLogsHistoryValuesPaginationAndLiveStream(t *testing.T) {
	ws := "tea-m1047"
	ns := ws + sbxSandboxs
	// The bounded reads below run from 2 s before baseTime to 10 s after it.
	baseTime := oneDayStart(time.Now().Add(-10*time.Minute), 12*time.Second).Add(2 * time.Second)

	store := &sandboxMemoryStore{}
	// Unselected / hidden lines before, during, and after the selected window
	// to prove unselected members and unselected groups never leak into pages,
	// label values, boundary probes, or live streams.
	store.add(ns, sbxOneUnsel, "warning", baseTime.Add(-time.Second), "unsel-g1-before")
	store.add(ns, sbxOneSel, "info", baseTime, "g1-0")
	store.add(ns, sbxOneSel, "error", baseTime.Add(time.Second), "shared-msg")
	store.add(ns, sbxTwoSel, "debug", baseTime.Add(time.Second), "shared-msg") // coinciding timestamp & identical message
	store.add(ns, sbxTwoSel, "critical", baseTime.Add(2*time.Second), "g2-2")
	store.add(ns, sbxOneSel, "info", baseTime.Add(3*time.Second), "g1-3")
	store.add(ns, sbxTwoSel, "debug", baseTime.Add(3*time.Second), "g2-3")
	store.add(ns, sbxOneUnsel, "warning", baseTime.Add(4*time.Second), "unsel-g1-after")
	store.add(ns, sbxTwoUnsel, "alert", baseTime.Add(4*time.Second), "unsel-g2-after")
	store.add(ns, sbxThreeOnly, "emergency", baseTime.Add(4*time.Second), "out-of-scope-g3-after")
	store.add(ns, sbxHidden, "alert", baseTime.Add(4*time.Second), "hidden-after")

	sandboxes := &scriptedSandboxes{
		workspace: ws,
		groups: map[string][]string{
			sbxGroup:  {sbxOneSel, sbxOneUnsel},
			sbxGroup2: {sbxTwoSel, sbxTwoUnsel},
			sbxGroup3: {sbxThreeOnly},
		},
	}
	grants := &fixedGrant{g: core.AllKeyGrant()}
	slots := &recordingSlotStore{}
	svc := &Service{
		Base:                    &core.Base{Client: fakeClientWith(sampleApp("web")), Namespace: "default", KeyGrants: grants, Plans: &tenantPlans{plan: "pro"}},
		History:                 store.history,
		LabelValues:             store.labelValues,
		Sandboxes:               sandboxes,
		MaxSSEConns:             4,
		MaxSSEConnsPerSubject:   4,
		MaxSSEConnsPerWorkspace: 4,
		SubscriptionStore:       slots,
		RequestPollInterval:     20 * time.Millisecond,
		RevalidateInterval:      80 * time.Millisecond,
		TailHeartbeatInterval:   time.Hour,
	}
	key := core.Identity{Subject: "key-m1047", ClientID: "key-m1047", Method: core.MethodOAuth2}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), key)))
	}))
	defer srv.Close()

	startStr := baseTime.Add(-2 * time.Second).Format(time.RFC3339)
	endStr := baseTime.Add(10 * time.Second).Format(time.RFC3339)
	winQuery := "startTime=" + url.QueryEscape(startStr) + "&endTime=" + url.QueryEscape(endStr)

	getJSON := func(path string, wantCode int) (string, *http.Response) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != wantCode {
			t.Fatalf("GET %s = %d %s, want %d", path, resp.StatusCode, body, wantCode)
		}
		return string(body), resp
	}

	// 1. Combined history read (REST & MCP): returns exact union of both
	// selections, preserves each line's source group and sandbox label, keeps
	// distinct IDs when timestamps and messages coincide, and partitions once.
	sandboxes.resetCounts()
	store.resetCounts()
	bothPath := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=forward&limit=100&%s",
		sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, winQuery)
	rawBody, _ := getJSON(bothPath, http.StatusOK)
	var fwd renderLogList
	if err := json.Unmarshal([]byte(rawBody), &fwd); err != nil {
		t.Fatal(err)
	}
	wantForward := []string{"g1-0", "shared-msg", "shared-msg", "g2-2", "g1-3", "g2-3"}
	if got := sandboxPageMessages(fwd); !slices.Equal(got, wantForward) || fwd.HasMore {
		t.Fatalf("combined forward = %v (hasMore=%v), want %v (hasMore=false)", got, fwd.HasMore, wantForward)
	}
	if sandboxes.scopesCallCount() != 1 {
		t.Errorf("SandboxLogScopes calls = %d, want 1", sandboxes.scopesCallCount())
	}
	// Verify resource/sandbox attribution and distinct record IDs on coinciding lines.
	if renderLogLabel(fwd.Logs[1], "resource") != sbxGroup || renderLogLabel(fwd.Logs[1], LabelSandbox) != sbxOneSel ||
		renderLogLabel(fwd.Logs[2], "resource") != sbxGroup2 || renderLogLabel(fwd.Logs[2], LabelSandbox) != sbxTwoSel {
		t.Errorf("coinciding lines labels = %+v vs %+v", fwd.Logs[1].Labels, fwd.Logs[2].Labels)
	}
	if fwd.Logs[1].ID == fwd.Logs[2].ID || !strings.HasPrefix(fwd.Logs[1].ID, sbxOneSel+"-") || !strings.HasPrefix(fwd.Logs[2].ID, sbxTwoSel+"-") {
		t.Errorf("coinciding lines IDs = %q vs %q, want distinct sandbox-prefixed IDs", fwd.Logs[1].ID, fwd.Logs[2].ID)
	}

	cs := mcpClientAs(t, svc, &key)
	mcpOut, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_logs",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup, sbxGroup2},
			"sandbox":   []string{sbxOneSel, sbxTwoSel},
			"direction": "forward",
			"limit":     100,
			"startTime": startStr,
			"endTime":   endStr,
		},
	})
	if err != nil || mcpOut.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, mcpOut)
	}
	var mcpPage renderLogList
	if err := json.Unmarshal([]byte(mcpOut.Content[0].(*mcp.TextContent).Text), &mcpPage); err != nil {
		t.Fatal(err)
	}
	if got := sandboxPageMessages(mcpPage); !slices.Equal(got, wantForward) || mcpPage.HasMore {
		t.Errorf("MCP combined forward = %v (hasMore=%v), want %v", got, mcpPage.HasMore, wantForward)
	}

	// 2. Label values (REST & MCP): the store is read for the selected members
	// alone (never an unselected or hidden sandbox); level answers Render's
	// fixed list without reading it (w6/344).
	wantLevels := renderLevels
	valBody, _ := getJSON(fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&sandbox=%s&label=level&%s",
		sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, winQuery), http.StatusOK)
	var gotLevels []string
	if err := json.Unmarshal([]byte(valBody), &gotLevels); err != nil || !slices.Equal(gotLevels, wantLevels) {
		t.Errorf("REST /v1/logs/values level = %s (%v), want %v", valBody, err, wantLevels)
	}
	store.resetCounts()
	typeBody, _ := getJSON(fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&sandbox=%s&label=type&%s",
		sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, winQuery), http.StatusOK)
	if strings.TrimSpace(typeBody) != `["sandbox"]` {
		t.Errorf("REST /v1/logs/values type = %s, want [\"sandbox\"]", typeBody)
	}
	if _, valReqs := store.recordedReads(); len(valReqs) != 2 ||
		!slices.ContainsFunc(valReqs, func(r []string) bool { return slices.Equal(r, []string{sbxOneSel}) }) ||
		!slices.ContainsFunc(valReqs, func(r []string) bool { return slices.Equal(r, []string{sbxTwoSel}) }) {
		t.Errorf("type values read the store with sandboxes %v, want [%s] and [%s], the selected members alone", valReqs, sbxOneSel, sbxTwoSel)
	}
	_, _ = getJSON(fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&sandbox=%s&label=instance&%s",
		sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, winQuery), http.StatusBadRequest)

	mcpVals, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_log_label_values",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup, sbxGroup2},
			"sandbox":   []string{sbxOneSel, sbxTwoSel},
			"label":     "level",
			"startTime": startStr,
			"endTime":   endStr,
		},
	})
	if err != nil || mcpVals.IsError {
		t.Fatalf("MCP list_log_label_values = %v %+v", err, mcpVals)
	}
	var gotMCPLevels []string
	if err := json.Unmarshal([]byte(mcpVals.Content[0].(*mcp.TextContent).Text), &gotMCPLevels); err != nil || !slices.Equal(gotMCPLevels, wantLevels) {
		t.Errorf("MCP list_log_label_values = %v (%v), want %v", gotMCPLevels, err, wantLevels)
	}

	// 3. Group with no selected IDs contributes nothing, issues 0 store queries
	// for the empty group, and never triggers too_many_resources even when the
	// empty group holds 101 visible sandboxes.
	manySecond := make([]string, maxLogResources+1)
	for i := range manySecond {
		manySecond[i] = fmt.Sprintf("sbx-d4b2c0j5lhkc73e1%04d", i)
	}
	manySecond[0] = sbxTwoSel
	manySecond[1] = sbxTwoUnsel
	sandboxes.mu.Lock()
	sandboxes.groups[sbxGroup2] = manySecond
	sandboxes.mu.Unlock()

	store.resetCounts()
	onlyOneBody, _ := getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&direction=forward&limit=100&%s",
		sbxGroup, sbxGroup2, sbxOneSel, winQuery), http.StatusOK)
	var onlyOne renderLogList
	if err := json.Unmarshal([]byte(onlyOneBody), &onlyOne); err != nil {
		t.Fatal(err)
	}
	if got := sandboxPageMessages(onlyOne); !slices.Equal(got, []string{"g1-0", "shared-msg", "g1-3"}) {
		t.Errorf("group2 empty match history = %v, want g1's 3 lines only", got)
	}
	for _, l := range onlyOne.Logs {
		if renderLogLabel(l, "resource") != sbxGroup {
			t.Errorf("unexpected resource label %+v when group2 had no match", l.Labels)
		}
	}
	reads, _ := store.recordedReads()
	if len(reads) != 1 || !slices.Equal(reads[0], []string{sbxOneSel}) {
		t.Errorf("store history reads for empty group2 = %v, want single read of [%s]", reads, sbxOneSel)
	}
	store.resetCounts()
	onlyOneVals, _ := getJSON(fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&label=type&%s",
		sbxGroup, sbxGroup2, sbxOneSel, winQuery), http.StatusOK)
	if strings.TrimSpace(onlyOneVals) != `["sandbox"]` {
		t.Errorf("group2 empty match values = %s, want [\"sandbox\"]", onlyOneVals)
	}
	_, valReqs := store.recordedReads()
	if len(valReqs) != 1 || !slices.Equal(valReqs[0], []string{sbxOneSel}) {
		t.Errorf("store label-value reads for empty group2 = %v, want single read of [%s]", valReqs, sbxOneSel)
	}

	// Restore small group2 list for the rest of the checks.
	sandboxes.mu.Lock()
	sandboxes.groups[sbxGroup2] = []string{sbxTwoSel, sbxTwoUnsel}
	sandboxes.mu.Unlock()

	// 4. Pagination in both directions with small page sizes (limit=1, limit=2):
	// no duplicates, no missing lines, last page clears hasMore.
	walkPages := func(direction string, limit int) []renderLog {
		t.Helper()
		var walked []renderLog
		curStart, curEnd := startStr, endStr
		for pageNum := range 20 {
			p := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=%s&limit=%d&startTime=%s&endTime=%s",
				sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, direction, limit, url.QueryEscape(curStart), url.QueryEscape(curEnd))
			body, _ := getJSON(p, http.StatusOK)
			var page renderLogList
			if err := json.Unmarshal([]byte(body), &page); err != nil {
				t.Fatal(err)
			}
			walked = append(walked, page.Logs...)
			if !page.HasMore {
				return walked
			}
			if pageNum == 19 {
				t.Fatalf("pagination %s limit=%d did not terminate", direction, limit)
			}
			curStart, curEnd = page.NextStartTime, page.NextEndTime
		}
		return walked
	}
	wantBackward := slices.Clone(wantForward)
	slices.Reverse(wantBackward)
	for _, limit := range []int{1, 2} {
		fwdWalk := walkPages("forward", limit)
		if got := sandboxPageMessages(renderLogList{Logs: fwdWalk}); !slices.Equal(got, wantForward) {
			t.Errorf("forward walk limit=%d = %v, want %v", limit, got, wantForward)
		}
		bwdWalk := walkPages("backward", limit)
		if got := sandboxPageMessages(renderLogList{Logs: bwdWalk}); !slices.Equal(got, wantBackward) {
			t.Errorf("backward walk limit=%d = %v, want %v", limit, got, wantBackward)
		}
		// Every walked line has a unique ID (no duplicate across pages).
		seenIDs := map[string]bool{}
		for _, l := range fwdWalk {
			if seenIDs[l.ID] {
				t.Errorf("forward walk limit=%d duplicated ID %q", limit, l.ID)
			}
			seenIDs[l.ID] = true
		}
	}

	// 4b. Dedicated lineBeyond next-page probe check: when a shared-timestamp
	// group absorbs the probe line (limit=1, 2 lines at t1 on g1 + 1 at t1 on g2,
	// with unselected sandboxes in g1, g2, and unselected g3 having lines at t2),
	// lineBeyond uses the exact per-group partition and clears hasMore to false
	// (then flips to true once a selected sandbox gets a line at t2).
	probeStore := &sandboxMemoryStore{}
	tProbe := baseTime.Add(5 * time.Minute)
	probeStore.add(ns, sbxOneSel, "info", tProbe, "p-g1-a")
	probeStore.add(ns, sbxOneSel, "info", tProbe, "p-g1-b")
	probeStore.add(ns, sbxTwoSel, "debug", tProbe, "p-g2-a")
	// Unselected lines AFTER tProbe in g1, g2, and unselected g3: must NEVER flip hasMore.
	probeStore.add(ns, sbxOneUnsel, "warning", tProbe.Add(time.Second), "p-unsel-g1-later")
	probeStore.add(ns, sbxTwoUnsel, "alert", tProbe.Add(time.Second), "p-unsel-g2-later")
	probeStore.add(ns, sbxThreeOnly, "emergency", tProbe.Add(time.Second), "p-unsel-g3-later")
	probeSvc := &Service{
		Base:        &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History:     probeStore.history,
		LabelValues: probeStore.labelValues,
		Sandboxes:   sandboxes,
	}
	sandboxes.resetCounts()
	probeQuery := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=forward&limit=1&startTime=%s&endTime=%s",
		sbxGroup, sbxGroup2, sbxGroup3, sbxOneSel, sbxTwoSel,
		url.QueryEscape(tProbe.Add(-time.Second).Format(time.RFC3339)),
		url.QueryEscape(tProbe.Add(10*time.Second).Format(time.RFC3339)))
	rec := serveREST(probeSvc, http.MethodGet, probeQuery)
	if rec.Code != http.StatusOK {
		t.Fatalf("probe page = %d %s", rec.Code, rec.Body)
	}
	var probePage renderLogList
	if err := json.Unmarshal(rec.Body.Bytes(), &probePage); err != nil {
		t.Fatal(err)
	}
	if probePage.HasMore || len(probePage.Logs) != 3 {
		t.Fatalf("lineBeyond with only unselected later lines = hasMore:%v len:%d, want hasMore:false len:3", probePage.HasMore, len(probePage.Logs))
	}
	probeReads, _ := probeStore.recordedReads()
	if len(probeReads) != 4 {
		t.Errorf("expected 2 initial reads + 2 lineBeyond probes (skipping unselected g3), got %d reads: %v", len(probeReads), probeReads)
	}
	if sandboxes.scopesCallCount() != 1 {
		t.Errorf("lineBeyond re-called SandboxLogScopes (%d total), want 1", sandboxes.scopesCallCount())
	}
	// Now add a selected line after tProbe on sbxTwoSel: lineBeyond must set hasMore=true.
	probeStore.add(ns, sbxTwoSel, "debug", tProbe.Add(2*time.Second), "p-g2-later")
	rec = serveREST(probeSvc, http.MethodGet, probeQuery)
	if err := json.Unmarshal(rec.Body.Bytes(), &probePage); err != nil || !probePage.HasMore {
		t.Fatalf("lineBeyond with a selected later line = hasMore:%v (%v), want true", probePage.HasMore, err)
	}
	nextRec := serveREST(probeSvc, http.MethodGet, fmt.Sprintf("/v1/logs?resource=%s&resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=forward&limit=1&startTime=%s&endTime=%s",
		sbxGroup, sbxGroup2, sbxGroup3, sbxOneSel, sbxTwoSel,
		url.QueryEscape(probePage.NextStartTime), url.QueryEscape(probePage.NextEndTime)))
	var probePage2 renderLogList
	if err := json.Unmarshal(nextRec.Body.Bytes(), &probePage2); err != nil || probePage2.HasMore || !slices.Equal(sandboxPageMessages(probePage2), []string{"p-g2-later"}) {
		t.Fatalf("probe page 2 = %+v (%v), want [p-g2-later] hasMore:false", probePage2, err)
	}

	// 5. Live streams on WebSocket, SSE, and NDJSON:
	// 5a. Two groups with one selected member each stream both selections with
	// accurate resource/sandbox labels, never unselected members, and account
	// 2 subscription slots cleanly.
	liveNow := time.Now().UTC().Truncate(time.Second)
	store.add(ns, sbxOneSel, "info", liveNow, "live-g1")
	store.add(ns, sbxTwoSel, "debug", liveNow.Add(10*time.Millisecond), "live-g2")
	store.add(ns, sbxOneUnsel, "warning", liveNow.Add(20*time.Millisecond), "live-unsel-g1")
	store.add(ns, sbxTwoUnsel, "alert", liveNow.Add(30*time.Millisecond), "live-unsel-g2")
	liveStart := url.QueryEscape(liveNow.Add(-time.Second).Format(time.RFC3339))

	for _, transport := range []string{"ndjson", "sse", "ws"} {
		slots.reset()
		frames := subscribeLines(t, srv.URL, transport,
			fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s&sandbox=%s&startTime=%s",
				sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, liveStart), 2)
		waitFor(t, func() bool { return svc.tails.Held() == 0 })
		gotByMsg := map[string]renderLog{}
		for _, f := range frames {
			gotByMsg[f.Message] = f
		}
		if len(gotByMsg) != 2 || gotByMsg["live-g1"].Message == "" || gotByMsg["live-g2"].Message == "" {
			t.Errorf("%s streamed %+v, want both live-g1 and live-g2", transport, frames)
		}
		if renderLogLabel(gotByMsg["live-g1"], "resource") != sbxGroup || renderLogLabel(gotByMsg["live-g1"], LabelSandbox) != sbxOneSel {
			t.Errorf("%s live-g1 labels = %+v", transport, gotByMsg["live-g1"].Labels)
		}
		if renderLogLabel(gotByMsg["live-g2"], "resource") != sbxGroup2 || renderLogLabel(gotByMsg["live-g2"], LabelSandbox) != sbxTwoSel {
			t.Errorf("%s live-g2 labels = %+v", transport, gotByMsg["live-g2"].Labels)
		}
		if acq, rel := slots.counts(); acq != 2 || rel != 2 {
			t.Errorf("%s 2-group slots = acquires:%d releases:%d, want 2/2", transport, acq, rel)
		}
	}

	// 5b. Group with no matched sandbox is skipped in live subscribe: takes 1
	// slot (succeeds under MaxSSEConns=1) and never widens on watchdog tick.
	origMax := svc.MaxSSEConns
	svc.MaxSSEConns = 1
	slots.reset()
	oneFrame := subscribeFirstLine(t, srv.URL, "ws",
		fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s&startTime=%s",
			sbxGroup, sbxGroup2, sbxOneSel, liveStart))
	waitFor(t, func() bool { return svc.tails.Held() == 0 })
	if oneFrame.Message != "live-g1" || renderLogLabel(oneFrame, "resource") != sbxGroup {
		t.Errorf("empty-group2 ws frame = %+v, want live-g1 from %s", oneFrame, sbxGroup)
	}
	if acq, rel := slots.counts(); acq != 1 || rel != 1 {
		t.Errorf("empty-group2 ws slots = %d/%d, want 1/1", acq, rel)
	}
	svc.MaxSSEConns = origMax

	// 5c. Watchdog revocation of ONE of two followed groups cancels the sibling
	// follower and closes the combined WebSocket with CloseTailRefused (4000).
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") +
		fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s&sandbox=%s&startTime=%s",
			sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, liveStart)
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("ws dial for revocation test: %v (resp=%v)", err, resp)
	}
	// Drain the initial two lines, wait for both watchdogs to tick once, then revoke g2 alone.
	for range 2 {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatalf("ws initial read: %v", err)
		}
	}
	waitFor(t, func() bool { return sandboxes.freshCount(sbxGroup) > 0 && sandboxes.freshCount(sbxGroup2) > 0 })
	sandboxes.setGroupRefuse(sbxGroup2, core.SandboxGroupNotFound(sbxGroup2))
	closedRefused := false
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for range 5 {
		_, _, rErr := conn.ReadMessage()
		if rErr != nil {
			var ce *websocket.CloseError
			if errors.As(rErr, &ce) && ce.Code == CloseTailRefused {
				closedRefused = true
			}
			break
		}
	}
	_ = conn.Close()
	sandboxes.setGroupRefuse(sbxGroup2, nil)
	waitFor(t, func() bool { return svc.tails.Held() == 0 })
	if !closedRefused {
		t.Errorf("revoking one of two followed sandbox groups did not close WebSocket with CloseTailRefused (%d)", CloseTailRefused)
	}

	// 6. Refusals: unknown, hidden, and out-of-scope (3rd group) sandbox IDs
	// beside a valid ID answer the exact single-group 404 SANDBOX_NOT_FOUND
	// before reads, slot admission, streaming headers, or WebSocket 101 upgrade.
	singleMissingBody, _ := getJSON("/v1/logs?resource="+sbxGroup+"&sandbox="+sbxUnknown+"&"+winQuery, http.StatusNotFound)
	if !strings.Contains(singleMissingBody, "SANDBOX_NOT_FOUND") {
		t.Fatalf("single-group missing sandbox = %s, want SANDBOX_NOT_FOUND", singleMissingBody)
	}
	for name, badID := range map[string]string{
		"unknown":      sbxUnknown,
		"hidden":       sbxHidden,
		"out-of-scope": sbxThreeOnly,
	} {
		store.resetCounts()
		slots.reset()
		histBody, _ := getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&sandbox=%s&%s",
			sbxGroup, sbxGroup2, sbxOneSel, badID, winQuery), http.StatusNotFound)
		if strings.ReplaceAll(histBody, badID, sbxUnknown) != singleMissingBody {
			t.Errorf("history %s sandbox = %s, want single-group refusal %s", name, histBody, singleMissingBody)
		}
		valErrBody, _ := getJSON(fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&sandbox=%s&label=level&%s",
			sbxGroup, sbxGroup2, sbxOneSel, badID, winQuery), http.StatusNotFound)
		if strings.ReplaceAll(valErrBody, badID, sbxUnknown) != singleMissingBody {
			t.Errorf("values %s sandbox = %s, want single-group refusal %s", name, valErrBody, singleMissingBody)
		}
		for _, transport := range []string{"ndjson", "sse", "ws"} {
			st, ct, body := subscribeRefusal(t, srv.URL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s&sandbox=%s&startTime=%s",
					sbxGroup, sbxGroup2, sbxOneSel, badID, liveStart))
			if st != http.StatusNotFound || strings.ReplaceAll(body, badID, sbxUnknown) != singleMissingBody {
				t.Errorf("%s %s sandbox = %d (%s) %s, want 404 %s", transport, name, st, ct, body, singleMissingBody)
			}
			if strings.Contains(ct, "ndjson") || strings.Contains(ct, "event-stream") {
				t.Errorf("%s %s sandbox leaked streaming content-type %q", transport, name, ct)
			}
		}
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			args := map[string]any{
				"resource":  []string{sbxGroup, sbxGroup2},
				"sandbox":   []string{sbxOneSel, badID},
				"startTime": startStr,
				"endTime":   endStr,
			}
			if tool == "list_log_label_values" {
				args["label"] = "level"
			}
			out, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
			text := ""
			if err == nil && len(out.Content) > 0 {
				text = out.Content[0].(*mcp.TextContent).Text
			}
			if err != nil || !out.IsError || !strings.Contains(text, "SANDBOX_NOT_FOUND") {
				t.Errorf("MCP %s %s sandbox = %v %q, want SANDBOX_NOT_FOUND", tool, name, err, text)
			}
		}
		r, vr := store.recordedReads()
		if len(r) != 0 || len(vr) != 0 {
			t.Errorf("%s sandbox refusal read the log store (history=%d, values=%d), want 0", name, len(r), len(vr))
		}
		if acq, _ := slots.counts(); acq != 0 {
			t.Errorf("%s sandbox refusal acquired %d slots, want 0", name, acq)
		}
	}

	// Unknown second group fails before reads/slots/upgrade, in Render's
	// words (w6/382).
	store.resetCounts()
	slots.reset()
	for _, transport := range []string{"ndjson", "sse", "ws"} {
		st, _, body := subscribeRefusal(t, srv.URL, transport,
			fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s", sbxGroup, unknownSbg, sbxOneSel))
		if st != http.StatusNotFound || !strings.Contains(body, `"message":"not found"`) {
			t.Errorf("%s unknown second group = %d %s, want 404 not found", transport, st, body)
		}
	}
	if acq, _ := slots.counts(); acq != 0 {
		t.Errorf("unknown second group acquired %d slots, want 0", acq)
	}

	// Unfiltered multi-group read and w2/m1010 no-group / mixed-resource rules remain intact.
	unfiltBody, _ := getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=%s&direction=forward&limit=100&%s",
		sbxGroup, sbxGroup2, winQuery), http.StatusOK)
	var unfilt renderLogList
	if err := json.Unmarshal([]byte(unfiltBody), &unfilt); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sandboxPageMessages(unfilt), "unsel-g1-after") || !slices.Contains(sandboxPageMessages(unfilt), "unsel-g2-after") {
		t.Errorf("unfiltered multi-group read lost unselected visible sandboxes: %v", sandboxPageMessages(unfilt))
	}
	mixedBody, _ := getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=web&sandbox=%s&%s", sbxGroup, sbxOneSel, winQuery), http.StatusBadRequest)
	if !strings.Contains(mixedBody, "on their own") {
		t.Errorf("mixed sandbox group + service = %s, want named 400", mixedBody)
	}
	noGroupBody, _ := getJSON("/v1/logs?resource=web&sandbox="+sbxOneSel+"&"+winQuery, http.StatusBadRequest)
	if !strings.Contains(noGroupBody, "sandbox group resource (sbg-)") {
		t.Errorf("w2/m1010 no-group sandbox filter = %s, want named 400", noGroupBody)
	}

	// Invalid sandbox filter on multi-group fails 400 once each group is
	// found, without listing a group's sandboxes; missing key grant fails 403
	// ahead of filter/sandbox checks without calling Sandboxes.
	sandboxes.resetCounts()
	_, _ = getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&type=app&%s", sbxGroup, sbxGroup2, sbxOneSel, winQuery), http.StatusBadRequest)
	if _, listings, _ := sandboxes.splitCallCounts(); listings != 0 {
		t.Errorf("invalid sandbox filter listed sandboxes %d times, want 0", listings)
	}
	grants.set(core.KeyGrantFromEntries([]string{"monitoring:read"}))
	sandboxes.resetCounts()
	grantErr, _ := getJSON(fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&type=app&%s", sbxGroup, sbxGroup2, sbxOneSel, winQuery), http.StatusForbidden)
	if !strings.Contains(grantErr, core.KeyPermissionDeniedCode) {
		t.Errorf("missing key grant = %s, want %s", grantErr, core.KeyPermissionDeniedCode)
	}
	if calls, _ := sandboxes.callCount(); calls != 0 {
		t.Errorf("missing key grant called Sandboxes %d times, want 0", calls)
	}
	grants.set(core.AllKeyGrant())

	// Single-group GraphQL logs, logLabelValues, and logRetention remain intact.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlCtx := core.WithIdentity(context.Background(), key)
	store.resetCounts()
	gqlRes := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: gqlCtx,
		RequestString: fmt.Sprintf(`{ logs(resource: %q, sandbox: [%q], direction: "forward", startTime: %q, endTime: %q) { logs { message resource sandbox } } logLabelValues(resource: %q, sandbox: [%q], label: "type", startTime: %q, endTime: %q) logRetention(resource: %q) { plan days } }`,
			sbxGroup, sbxOneSel, startStr, endStr, sbxGroup, sbxOneSel, startStr, endStr, sbxGroup),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("single-group GraphQL failed: %v", gqlRes.Errors)
	}
	gqlData := gqlRes.Data.(map[string]any)
	if rows := gqlData["logs"].(map[string]any)["logs"].([]any); len(rows) != 3 {
		t.Errorf("single-group GraphQL logs count = %d, want 3", len(rows))
	}
	if vals := gqlData["logLabelValues"].([]any); !slices.Equal(vals, []any{"sandbox"}) {
		t.Errorf("single-group GraphQL logLabelValues = %v, want [sandbox]", vals)
	}
	if _, valReqs := store.recordedReads(); len(valReqs) != 1 || !slices.Equal(valReqs[0], []string{sbxOneSel}) {
		t.Errorf("single-group GraphQL logLabelValues read the store with sandboxes %v, want [%s]", valReqs, sbxOneSel)
	}
	if ret := gqlData["logRetention"].(map[string]any); ret["plan"] != "pro" || ret["days"] != 14 {
		t.Errorf("single-group GraphQL logRetention = %v, want pro/14", ret)
	}
}

// w36/m1047: end-to-end multi-group sandbox logs verification against real Loki
// (history union, label values, pagination, MCP, and live WebSocket/SSE/NDJSON).
func TestMultiGroupSandboxLogsWithLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	ws := fmt.Sprintf("tea-m1047-%d", time.Now().UnixNano())
	start := time.Now().UTC().Add(-15 * time.Minute).Truncate(time.Second)

	lokiPush(t, base,
		sandboxLine(ws, sbxOneSel, "info", start, "loki-g1-0"),
		sandboxLine(ws, sbxOneSel, "error", start.Add(time.Second), "loki-shared"),
		sandboxLine(ws, sbxTwoSel, "debug", start.Add(time.Second), "loki-shared"),
		sandboxLine(ws, sbxTwoSel, "critical", start.Add(2*time.Second), "loki-g2-2"),
		sandboxLine(ws, sbxOneUnsel, "warning", start.Add(3*time.Second), "loki-unsel-g1"),
		sandboxLine(ws, sbxTwoUnsel, "alert", start.Add(3*time.Second), "loki-unsel-g2"),
		sandboxLine(ws, sbxHidden, "emergency", start.Add(3*time.Second), "loki-hidden"),
	)

	hc := &http.Client{Timeout: 30 * time.Second}
	sandboxes := &scriptedSandboxes{
		workspace: ws,
		groups: map[string][]string{
			sbxGroup:  {sbxOneSel, sbxOneUnsel},
			sbxGroup2: {sbxTwoSel, sbxTwoUnsel},
		},
	}
	svc := &Service{
		Base:                  &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History:               NewLokiSource(base, hc),
		LabelValues:           NewLokiLabelValuesSource(base, hc),
		Sandboxes:             sandboxes,
		RequestPollInterval:   50 * time.Millisecond,
		RevalidateInterval:    time.Hour,
		TailHeartbeatInterval: time.Hour,
	}
	win := "startTime=" + url.QueryEscape(start.Add(-time.Second).Format(time.RFC3339)) +
		"&endTime=" + url.QueryEscape(start.Add(time.Minute).Format(time.RFC3339))
	bothURL := fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=forward&limit=100&%s",
		sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, win)

	// Wait for Loki to index the pushed streams.
	deadline := time.Now().Add(15 * time.Second)
	var page renderLogList
	for {
		rec := serveREST(svc, http.MethodGet, bothURL)
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &page) == nil && len(page.Logs) == 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Loki did not index all 4 selected multi-group lines: last=%d %s", rec.Code, rec.Body)
		}
		time.Sleep(200 * time.Millisecond)
	}
	wantMsgs := []string{"loki-g1-0", "loki-shared", "loki-shared", "loki-g2-2"}
	if got := sandboxPageMessages(page); !slices.Equal(got, wantMsgs) || page.HasMore {
		t.Fatalf("Loki combined history = %v (hasMore=%v), want %v", got, page.HasMore, wantMsgs)
	}
	// Label values: the selected members' one type, and Render's levels
	// (w6/344).
	for label, want := range map[string][]string{"type": {"sandbox"}, "level": renderLevels} {
		valRec := serveREST(svc, http.MethodGet, fmt.Sprintf("/v1/logs/values?resource=%s&resource=%s&sandbox=%s&sandbox=%s&label=%s&%s",
			sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, label, win))
		var got []string
		if valRec.Code != http.StatusOK || json.Unmarshal(valRec.Body.Bytes(), &got) != nil || !slices.Equal(got, want) {
			t.Errorf("Loki combined %s values = %d %s, want %v", label, valRec.Code, valRec.Body, want)
		}
	}
	// Walk forward with limit=2 across Loki.
	var walked []string
	curStart := start.Add(-time.Second).Format(time.RFC3339)
	curEnd := start.Add(time.Minute).Format(time.RFC3339)
	for range 10 {
		rec := serveREST(svc, http.MethodGet, fmt.Sprintf("/v1/logs?resource=%s&resource=%s&sandbox=%s&sandbox=%s&direction=forward&limit=2&startTime=%s&endTime=%s",
			sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel, url.QueryEscape(curStart), url.QueryEscape(curEnd)))
		var p renderLogList
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("Loki page = %d %s", rec.Code, rec.Body)
		}
		walked = append(walked, sandboxPageMessages(p)...)
		if !p.HasMore {
			break
		}
		curStart, curEnd = p.NextStartTime, p.NextEndTime
	}
	if !slices.Equal(walked, wantMsgs) {
		t.Errorf("Loki paged walk = %v, want %v", walked, wantMsgs)
	}
	// Live WebSocket stream against real Loki receives fresh lines from both groups.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") +
		fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&sandbox=%s&sandbox=%s", sbxGroup, sbxGroup2, sbxOneSel, sbxTwoSel)
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("Loki multi-group ws dial = %v (resp=%v)", err, resp)
	}
	defer conn.Close()
	now := time.Now().UTC()
	lokiPush(t, base,
		sandboxLine(ws, sbxOneUnsel, "warning", now, "loki-live-unsel"),
		sandboxLine(ws, sbxOneSel, "info", now.Add(10*time.Millisecond), "loki-live-g1"),
		sandboxLine(ws, sbxTwoSel, "debug", now.Add(20*time.Millisecond), "loki-live-g2"),
	)
	gotLive := map[string]string{}
	for len(gotLive) < 2 {
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("Loki multi-group ws read (%v so far): %v", gotLive, err)
		}
		var l renderLog
		if err := json.Unmarshal(payload, &l); err != nil {
			t.Fatal(err)
		}
		gotLive[l.Message] = renderLogLabel(l, "resource")
	}
	if gotLive["loki-live-g1"] != sbxGroup || gotLive["loki-live-g2"] != sbxGroup2 {
		t.Errorf("Loki multi-group ws received %v, want loki-live-g1->%s and loki-live-g2->%s", gotLive, sbxGroup, sbxGroup2)
	}
}

// memoPoisoningSandboxes wraps scriptedSandboxes and deliberately caches every
// SandboxLogScope call in core.Memoized — even when q.Fresh is true — so any
// leak of admission-time core.WithRequestMemo into the live stream or watchdog
// immediately freezes the resolved sandbox list and fails the test.
type memoPoisoningSandboxes struct {
	*scriptedSandboxes
}

func (m memoPoisoningSandboxes) SandboxLogScope(ctx context.Context, q SandboxLogQuery) (SandboxLogScope, error) {
	return core.Memoized(ctx, "test.poison.sandboxLogScope:"+q.Group, func() (SandboxLogScope, error) {
		return m.scriptedSandboxes.SandboxLogScope(ctx, q)
	})
}

// liveTailClient reads renderLog frames and terminal errors from an open
// /v1/logs/subscribe stream across WebSocket, SSE, or NDJSON.
type liveTailClient struct {
	transport string
	cancel    context.CancelFunc
	closeConn func()
	logs      chan renderLog
	termErr   chan string
	wsCode    chan int
	done      chan struct{}
}

func openLiveTail(t *testing.T, baseURL, transport, path string) *liveTailClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c := &liveTailClient{
		transport: transport,
		cancel:    cancel,
		logs:      make(chan renderLog, 64),
		termErr:   make(chan string, 4),
		wsCode:    make(chan int, 1),
		done:      make(chan struct{}),
	}
	switch transport {
	case "ndjson", "sse":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if transport == "sse" {
			req.Header.Set("Accept", "text/event-stream")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatalf("%s GET %s: %v", transport, path, err)
		}
		wantCT := "application/x-ndjson"
		if transport == "sse" {
			wantCT = "text/event-stream"
		}
		if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), wantCT) {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			cancel()
			t.Fatalf("%s GET %s = %d (%s) %s, want 200 %s", transport, path, resp.StatusCode, resp.Header.Get("Content-Type"), body, wantCT)
		}
		c.closeConn = func() {
			cancel()
			_ = resp.Body.Close()
		}
		go func() {
			defer close(c.done)
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			pendingErrEvent := false
			for sc.Scan() {
				line := sc.Text()
				if transport == "sse" {
					if line == "event: error" {
						pendingErrEvent = true
						continue
					}
					data, ok := strings.CutPrefix(line, "data: ")
					if !ok {
						continue
					}
					if pendingErrEvent {
						pendingErrEvent = false
						var msg string
						if json.Unmarshal([]byte(data), &msg) == nil {
							c.termErr <- msg
						} else {
							c.termErr <- data
						}
						continue
					}
					var l renderLog
					if json.Unmarshal([]byte(data), &l) == nil {
						c.logs <- l
					}
					continue
				}
				if strings.TrimSpace(line) == "" {
					continue
				}
				var errObj struct {
					Error string `json:"error"`
				}
				if json.Unmarshal([]byte(line), &errObj) == nil && errObj.Error != "" {
					c.termErr <- errObj.Error
					continue
				}
				var l renderLog
				if json.Unmarshal([]byte(line), &l) == nil {
					c.logs <- l
				}
			}
		}()
	case "ws":
		wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + path
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			cancel()
			t.Fatalf("ws GET %s: dial failed (%v): %v", path, resp, err)
		}
		if resp.StatusCode != http.StatusSwitchingProtocols {
			_ = conn.Close()
			cancel()
			t.Fatalf("ws GET %s = HTTP %d, want 101", path, resp.StatusCode)
		}
		c.closeConn = func() {
			cancel()
			_ = conn.Close()
		}
		go func() {
			defer close(c.done)
			defer conn.Close()
			for {
				_, payload, err := conn.ReadMessage()
				if err != nil {
					var ce *websocket.CloseError
					if errors.As(err, &ce) {
						c.wsCode <- ce.Code
					}
					return
				}
				var l renderLog
				if json.Unmarshal(payload, &l) == nil {
					if strings.HasPrefix(l.Message, "==> ") {
						c.termErr <- strings.TrimPrefix(l.Message, "==> ")
						continue
					}
					c.logs <- l
				}
			}
		}()
	default:
		cancel()
		t.Fatalf("unknown transport %q", transport)
	}
	t.Cleanup(c.closeConn)
	return c
}

func (c *liveTailClient) nextLog(t *testing.T) renderLog {
	t.Helper()
	select {
	case l := <-c.logs:
		return l
	case <-c.done:
		t.Fatalf("%s stream closed before next log", c.transport)
		return renderLog{}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s timed out waiting for next log", c.transport)
		return renderLog{}
	}
}

func (c *liveTailClient) expectTerminalError(t *testing.T, wantSubstr string) {
	t.Helper()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s stream did not terminate after revocation/limit", c.transport)
	}
	var gotErr string
	select {
	case gotErr = <-c.termErr:
	default:
		t.Fatalf("%s stream closed without terminal error frame (want substring %q)", c.transport, wantSubstr)
	}
	if wantSubstr != "" && !strings.Contains(gotErr, wantSubstr) {
		t.Errorf("%s terminal error = %q, want substring %q", c.transport, gotErr, wantSubstr)
	}
	if c.transport == "ws" {
		select {
		case code := <-c.wsCode:
			if code != CloseTailRefused {
				t.Errorf("ws close code = %d, want CloseTailRefused (%d)", code, CloseTailRefused)
			}
		default:
			t.Errorf("ws closed without CloseTailRefused (%d)", CloseTailRefused)
		}
	}
}

// w36/008: admission memoization never leaks into live sandbox tails; newly
// visible sandboxes join an open unfiltered group tail; a demoted/hidden
// sandbox stops delivering lines without closing an unfiltered group tail; and
// each refreshed unfiltered group reapplies the 100-resource cap before
// querying the store across WebSocket, SSE, and NDJSON.
func TestSandboxGroupLiveTailRefreshDiscoveryDemotionAndLimit(t *testing.T) {
	ws := "tea-w36008"
	ns := ws + sbxSandboxs
	transports := []string{"ws", "sse", "ndjson"}

	// 1. Newly visible sandbox joins open unfiltered tail & demoted/hidden
	// sandbox drops off on the next check (with memoPoisoningSandboxes proving
	// admission WithRequestMemo does NOT leak into live watchdog ticks).
	for _, transport := range transports {
		t.Run("discovery-and-hide/"+transport, func(t *testing.T) {
			store := &sandboxMemoryStore{}
			baseSandboxes := &scriptedSandboxes{
				workspace: ws,
				groups:    map[string][]string{sbxGroup: {sbxOneSel, sbxHidden}},
			}
			svc := &Service{
				Base:                  &core.Base{Client: fakeClientWith(), Namespace: "default"},
				History:               store.history,
				Sandboxes:             memoPoisoningSandboxes{baseSandboxes},
				RequestPollInterval:   15 * time.Millisecond,
				RevalidateInterval:    35 * time.Millisecond,
				TailHeartbeatInterval: time.Hour,
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)

			t0 := time.Now().UTC()
			store.add(ns, sbxOneSel, "info", t0, "initial-mine")
			store.add(ns, sbxHidden, "info", t0.Add(time.Millisecond), "initial-other")

			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))
			tail := openLiveTail(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&startTime="+startParam)
			seen := map[string]renderLog{}
			for range 2 {
				l := tail.nextLog(t)
				seen[l.Message] = l
			}
			if seen["initial-mine"].Message == "" || seen["initial-other"].Message == "" {
				t.Fatalf("%s initial frames = %+v, want both initial-mine and initial-other", transport, seen)
			}

			// Simulate Admin->Developer demotion (sbxHidden removed) AND a newly
			// started visible sandbox (sbxTwoSel added) in the same group.
			beforeFresh := baseSandboxes.freshCount(sbxGroup)
			baseSandboxes.mu.Lock()
			baseSandboxes.groups[sbxGroup] = []string{sbxOneSel, sbxTwoSel}
			baseSandboxes.mu.Unlock()
			// Wait for two fresh ticks so the main select loop has applied the update.
			waitFor(t, func() bool { return baseSandboxes.freshCount(sbxGroup) >= beforeFresh+2 })
			store.resetCounts()

			tAfter := time.Now().UTC().Add(50 * time.Millisecond)
			store.add(ns, sbxHidden, "warning", tAfter, "post-demotion-hidden")
			store.add(ns, sbxTwoSel, "info", tAfter.Add(time.Millisecond), "joined-new-sandbox")

			got := tail.nextLog(t)
			if got.Message != "joined-new-sandbox" {
				t.Fatalf("%s got %+v after refresh, want joined-new-sandbox (never post-demotion-hidden)", transport, got)
			}
			if renderLogLabel(got, "resource") != sbxGroup || renderLogLabel(got, LabelSandbox) != sbxTwoSel || renderLogLabel(got, LabelType) != LogTypeSandbox {
				t.Errorf("%s joined sandbox labels = %+v, want resource=%s sandbox=%s type=sandbox", transport, got.Labels, sbxGroup, sbxTwoSel)
			}
			// Verify no store read after the refresh ever queried sbxHidden.
			reads, _ := store.recordedReads()
			for _, r := range reads {
				if slices.Contains(r, sbxHidden) {
					t.Errorf("%s queried hidden sandbox %s after refresh: %v", transport, sbxHidden, r)
				}
			}
			tail.closeConn()
			waitFor(t, func() bool { return svc.tails.Held() == 0 })
		})
	}

	// 2. Refreshed group exceeding 100 sandboxes terminates the open unfiltered
	// tail across WS, SSE, and NDJSON without ever querying the store with >100
	// sandboxes — including when one group in a multi-group unfiltered tail grows
	// past 100. A named tail on the same 101-sandbox group keeps streaming.
	many := make([]string, maxLogResources+1)
	for i := range many {
		many[i] = fmt.Sprintf("sbx-d4b2c0j5lhkc73f1%04d", i)
	}
	many[0] = sbxOneSel

	for _, transport := range transports {
		t.Run("refresh-100-limit/"+transport, func(t *testing.T) {
			store := &sandboxMemoryStore{}
			baseSandboxes := &scriptedSandboxes{
				workspace: ws,
				groups: map[string][]string{
					sbxGroup:  {sbxOneSel},
					sbxGroup2: {sbxTwoSel},
				},
			}
			svc := &Service{
				Base:                  &core.Base{Client: fakeClientWith(), Namespace: "default"},
				History:               store.history,
				Sandboxes:             memoPoisoningSandboxes{baseSandboxes},
				RequestPollInterval:   15 * time.Millisecond,
				RevalidateInterval:    35 * time.Millisecond,
				TailHeartbeatInterval: time.Hour,
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)

			t0 := time.Now().UTC()
			store.add(ns, sbxOneSel, "info", t0, "before-101-g1")
			store.add(ns, sbxTwoSel, "info", t0.Add(time.Millisecond), "before-101-g2")
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			// Multi-group unfiltered tail: growing sbxGroup to 101 ends the whole tail.
			tail := openLiveTail(t, srv.URL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&resource=%s&startTime=%s", sbxGroup, sbxGroup2, startParam))
			for range 2 {
				_ = tail.nextLog(t)
			}

			baseSandboxes.mu.Lock()
			baseSandboxes.groups[sbxGroup] = many
			baseSandboxes.mu.Unlock()

			tail.expectTerminalError(t, "at most 100")
			reads, _ := store.recordedReads()
			for _, r := range reads {
				if len(r) > maxLogResources {
					t.Errorf("%s queried store with %d sandboxes (> %d limit)", transport, len(r), maxLogResources)
				}
			}
			waitFor(t, func() bool { return svc.tails.Held() == 0 })

			// Control: a named tail on the 101-sandbox group is NOT capped and keeps streaming.
			namedTail := openLiveTail(t, srv.URL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&sandbox=%s&startTime=%s", sbxGroup, sbxOneSel, startParam))
			if l := namedTail.nextLog(t); l.Message != "before-101-g1" {
				t.Fatalf("%s named tail initial = %+v", transport, l)
			}
			beforeFresh := baseSandboxes.freshCount(sbxGroup)
			waitFor(t, func() bool { return baseSandboxes.freshCount(sbxGroup) >= beforeFresh+2 })
			store.add(ns, sbxOneSel, "info", time.Now().UTC().Add(50*time.Millisecond), "named-still-streaming")
			if l := namedTail.nextLog(t); l.Message != "named-still-streaming" {
				t.Fatalf("%s named tail after 101-member refresh = %+v, want named-still-streaming", transport, l)
			}
			namedTail.closeConn()
			waitFor(t, func() bool { return svc.tails.Held() == 0 })
		})
	}
}

// sandboxTailService is a logs service over history and sb whose tails poll
// fast and are never rechecked or kept alive while a test runs.
func sandboxTailService(history LogHistorySource, sb SandboxLogSource) *Service {
	return &Service{
		Base:                  &core.Base{Client: fakeClientWith(), Namespace: "default"},
		History:               history,
		Sandboxes:             sb,
		RequestPollInterval:   15 * time.Millisecond,
		RevalidateInterval:    time.Hour,
		TailHeartbeatInterval: time.Hour,
	}
}

// timedStoreEntry is one stored log line served by timedLokiServer.
type timedStoreEntry struct {
	stream map[string]string
	at     time.Time
	msg    string
}

// timedLokiQuery records one query_range call received by timedLokiServer.
type timedLokiQuery struct {
	start, end time.Time
	limit      int
	direction  string
	query      string
}

// timedLokiServer emulates Loki's exclusive-end query_range over dynamic
// entries, recording every query window so tests can assert both delivered
// lines and bounded store reads.
type timedLokiServer struct {
	srv     *httptest.Server
	mu      sync.Mutex
	entries []timedStoreEntry
	queries []timedLokiQuery
}

func newTimedLokiServer(t *testing.T, initial []timedStoreEntry) *timedLokiServer {
	t.Helper()
	ts := &timedLokiServer{entries: slices.Clone(initial)}
	ts.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		startNS, _ := strconv.ParseInt(q.Get("start"), 10, 64)
		endNS, _ := strconv.ParseInt(q.Get("end"), 10, 64)
		limit, _ := strconv.Atoi(q.Get("limit"))
		dir := q.Get("direction")

		ts.mu.Lock()
		ts.queries = append(ts.queries, timedLokiQuery{
			start:     time.Unix(0, startNS).UTC(),
			end:       time.Unix(0, endNS).UTC(),
			limit:     limit,
			direction: dir,
			query:     q.Get("query"),
		})
		var hits []timedStoreEntry
		for _, e := range ts.entries {
			if ns := e.at.UnixNano(); ns >= startNS && ns < endNS {
				hits = append(hits, e)
			}
		}
		ts.mu.Unlock()

		slices.SortStableFunc(hits, func(a, b timedStoreEntry) int {
			return a.at.Compare(b.at)
		})
		if limit > 0 && len(hits) > limit {
			if dir == DirectionForward {
				hits = hits[:limit]
			} else {
				hits = hits[len(hits)-limit:]
			}
		}
		var result []map[string]any
		for _, h := range hits {
			result = append(result, map[string]any{
				"stream": h.stream,
				"values": [][]string{{strconv.FormatInt(h.at.UnixNano(), 10), h.msg}},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data":   map[string]any{"resultType": "streams", "result": result},
		})
	}))
	t.Cleanup(ts.srv.Close)
	return ts
}

func (ts *timedLokiServer) append(entries ...timedStoreEntry) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.entries = append(ts.entries, entries...)
}

func (ts *timedLokiServer) recorded() []timedLokiQuery {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return slices.Clone(ts.queries)
}

// subscribeCollect opens /v1/logs/subscribe over NDJSON, SSE (optionally with
// Last-Event-ID) or WebSocket and returns its lines, with any SSE event ids. It
// waits up to 5 seconds for wantCount lines, then keeps the tail open for
// settle, so a duplicate or an out-of-range line shows.
func subscribeCollect(t *testing.T, baseURL, transport, path, lastEventID string, wantCount int, settle time.Duration) ([]renderLog, []string) {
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
		if lastEventID != "" {
			req.Header.Set("Last-Event-ID", lastEventID)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s GET %s: %v", transport, path, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s GET %s = %d %s, want 200", transport, path, resp.StatusCode, body)
		}
		var timer *time.Timer
		startSettle := func() {
			if timer == nil {
				timer = time.AfterFunc(settle, cancel)
			}
		}
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()
		if wantCount == 0 {
			startSettle()
		}
		var out []renderLog
		var sseIDs []string
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if transport == "sse" {
				if id, ok := strings.CutPrefix(line, "id: "); ok {
					sseIDs = append(sseIDs, id)
					continue
				}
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
			out = append(out, got)
			if wantCount > 0 && len(out) >= wantCount {
				startSettle()
			}
		}
		return out, sseIDs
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
		var out []renderLog
		deadline := time.Now().Add(5 * time.Second)
		if wantCount == 0 {
			deadline = time.Now().Add(settle)
		}
		settled := false
		for {
			_ = conn.SetReadDeadline(deadline)
			_, payload, err := conn.ReadMessage()
			if err != nil {
				break
			}
			var got renderLog
			if err := json.Unmarshal(payload, &got); err != nil {
				t.Fatalf("ws decode %q: %v", payload, err)
			}
			out = append(out, got)
			if wantCount > 0 && !settled && len(out) >= wantCount {
				settled = true
				deadline = time.Now().Add(settle)
			}
		}
		return out, nil
	default:
		t.Fatalf("unknown transport %q", transport)
		return nil, nil
	}
}

func renderLogIDsAndMessages(logs []renderLog) (ids, msgs []string) {
	ids = make([]string, len(logs))
	msgs = make([]string, len(logs))
	for i, l := range logs {
		ids[i] = l.ID
		msgs[i] = l.Message
	}
	return ids, msgs
}

// w36/m1045 DoD 1 & 3: a bounded sandbox subscription honors
// both inclusive bounds across WebSocket, NDJSON and dashboard SSE, returning
// the exact same lines and IDs as REST, GraphQL and MCP history (including
// lines older than one minute, and excluding lines after endTime). End-only
// windows do not invert, omitted end continues streaming live output, and an
// unbounded WebSocket starts live.
func TestSandboxTailHonorsExplicitTimeBoundsAndMatchesHistoryAcrossSurfaces(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	start := now.Add(-3 * time.Minute)
	end := now.Add(-10 * time.Second)
	stream := map[string]string{
		"namespace":  "tea-m1045-sandbox",
		LabelSandbox: sbxMine,
		LabelType:    LogTypeSandbox,
		LabelLevel:   "info",
	}
	allEntries := []timedStoreEntry{
		{stream: stream, at: start.Add(-time.Nanosecond), msg: "before-start"},
		{stream: stream, at: start, msg: "at-start"},
		{stream: stream, at: now.Add(-120 * time.Second), msg: "aged-120s"},
		{stream: stream, at: now.Add(-20 * time.Second), msg: "aged-20s"},
		{stream: stream, at: end, msg: "at-end"},
		{stream: stream, at: end.Add(time.Nanosecond), msg: "after-end"},
		{stream: stream, at: now.Add(-3 * time.Second), msg: "aged-3s"},
	}
	loki := newTimedLokiServer(t, allEntries)
	sb := &scriptedSandboxes{workspace: "tea-m1045", visible: []string{sbxMine}}
	svc := sandboxTailService(NewLokiSource(loki.srv.URL, loki.srv.Client()), sb)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
	endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
	wantMsgs := []string{"at-start", "aged-120s", "aged-20s", "at-end"}

	// 1. History surfaces: REST, GraphQL and MCP must all return the exact four
	// inclusive lines (before-start, after-end and aged-3s excluded).
	restRec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&sandbox="+sbxMine+"&direction=forward&limit=100&startTime="+startQ+"&endTime="+endQ)
	if restRec.Code != http.StatusOK {
		t.Fatalf("REST /v1/logs = %d %s", restRec.Code, restRec.Body)
	}
	var restPage renderLogList
	if err := json.Unmarshal(restRec.Body.Bytes(), &restPage); err != nil {
		t.Fatal(err)
	}
	wantIDs, gotRestMsgs := renderLogIDsAndMessages(restPage.Logs)
	if !slices.Equal(gotRestMsgs, wantMsgs) {
		t.Fatalf("REST history messages = %v, want %v", gotRestMsgs, wantMsgs)
	}

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: fmt.Sprintf(`{ logs(resource: %q, sandbox: [%q], direction: "forward", limit: 100, startTime: %q, endTime: %q) { logs { id message timestamp } } }`,
			sbxGroup, sbxMine, start.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano)),
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL logs: %v", gqlRes.Errors)
	}
	var gqlIDs, gqlMsgs []string
	for _, raw := range gqlRes.Data.(map[string]any)["logs"].(map[string]any)["logs"].([]any) {
		row := raw.(map[string]any)
		gqlIDs = append(gqlIDs, row["id"].(string))
		gqlMsgs = append(gqlMsgs, row["message"].(string))
	}
	if !slices.Equal(gqlIDs, wantIDs) || !slices.Equal(gqlMsgs, wantMsgs) {
		t.Fatalf("GraphQL history = (%v, %v), want (%v, %v)", gqlIDs, gqlMsgs, wantIDs, wantMsgs)
	}

	cs := mcpClient(t, svc)
	mcpOut, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_logs",
		Arguments: map[string]any{
			"resource":  []string{sbxGroup},
			"sandbox":   []string{sbxMine},
			"direction": "forward",
			"limit":     100,
			"startTime": start.Format(time.RFC3339Nano),
			"endTime":   end.Format(time.RFC3339Nano),
		},
	})
	if err != nil || mcpOut.IsError {
		t.Fatalf("MCP list_logs = %v %+v", err, mcpOut)
	}
	var mcpPage renderLogList
	if err := json.Unmarshal([]byte(mcpOut.Content[0].(*mcp.TextContent).Text), &mcpPage); err != nil {
		t.Fatal(err)
	}
	mcpIDs, mcpMsgs := renderLogIDsAndMessages(mcpPage.Logs)
	if !slices.Equal(mcpIDs, wantIDs) || !slices.Equal(mcpMsgs, wantMsgs) {
		t.Fatalf("MCP history = (%v, %v), want (%v, %v)", mcpIDs, mcpMsgs, wantIDs, wantMsgs)
	}

	// 2. All three subscription transports (WebSocket, NDJSON, dashboard SSE)
	// deliver the exact same four lines once each, matching history's IDs and
	// labels across multiple poll ticks, never emitting aged-3s.
	for _, tc := range []struct {
		name      string
		transport string
		path      string
	}{
		{"ws", "ws", "/v1/logs/subscribe?resource=" + sbxGroup + "&sandbox=" + sbxMine + "&startTime=" + startQ + "&endTime=" + endQ},
		{"ndjson", "ndjson", "/v1/logs/subscribe?resource=" + sbxGroup + "&sandbox=" + sbxMine + "&startTime=" + startQ + "&endTime=" + endQ},
		{"dashboard-sse", "sse", "/v1/logs/subscribe?resource=" + sbxGroup + "&ownerId=tea-m1045&sandbox=" + sbxMine + "&startTime=" + startQ + "&endTime=" + endQ},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, sseIDs := subscribeCollect(t, srv.URL, tc.transport, tc.path, "", len(wantMsgs), 120*time.Millisecond)
			gotIDs, gotMsgs := renderLogIDsAndMessages(got)
			if !slices.Equal(gotIDs, wantIDs) || !slices.Equal(gotMsgs, wantMsgs) {
				t.Fatalf("%s delivered (%v, %v), want exact history match (%v, %v)", tc.name, gotIDs, gotMsgs, wantIDs, wantMsgs)
			}
			for i := range got {
				if !slices.Equal(got[i].Labels, restPage.Logs[i].Labels) {
					t.Errorf("%s line %d labels = %v, want %v", tc.name, i, got[i].Labels, restPage.Logs[i].Labels)
				}
			}
			if tc.transport == "sse" && len(sseIDs) != len(wantMsgs) {
				t.Errorf("SSE emitted %d id headers, want %d", len(sseIDs), len(wantMsgs))
			}
		})
	}

	// 3. A reconnect whose Last-Event-ID is the end leaves the single instant
	// [end, end], which emits only the endpoint line, once. (As startTime and
	// endTime that window is refused, w6/338.)
	singleGot, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ+"&endTime="+endQ, end.Format(time.RFC3339Nano), 1, 80*time.Millisecond)
	if _, msgs := renderLogIDsAndMessages(singleGot); !slices.Equal(msgs, []string{"at-end"}) {
		t.Fatalf("resume at the end = %v, want [at-end]", msgs)
	}

	// 4. End-only window (no startTime) does not create an inverted interval:
	// a past endTime matches history's [end-1h, end], and a future endTime
	// streams retained and newly arriving lines up to endTime.
	endOnlyGot, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&endTime="+endQ, "", 5, 80*time.Millisecond)
	if _, msgs := renderLogIDsAndMessages(endOnlyGot); !slices.Equal(msgs, []string{"before-start", "at-start", "aged-120s", "aged-20s", "at-end"}) {
		t.Fatalf("end-only subscribe = %v, want every line in [end-1h, end]", msgs)
	}
	futureEnd := time.Now().UTC().Add(5 * time.Minute)
	futureEndQ := url.QueryEscape(futureEnd.Format(time.RFC3339Nano))
	futureEndGot, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&endTime="+futureEndQ, "", 7, 80*time.Millisecond)
	if _, msgs := renderLogIDsAndMessages(futureEndGot); !slices.Contains(msgs, "aged-120s") || !slices.Contains(msgs, "aged-3s") {
		t.Fatalf("future end-only subscribe = %v, want aged-120s and aged-3s", msgs)
	}

	// 5. Emission-side enforcement: even if a store source ignores pq.End and
	// returns a line past End, drainStoreTail still passes pq.End and refuses
	// to emit lines after End.
	var observedQueries []LogQuery
	scriptedSvc := sandboxTailService(func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		observedQueries = append(observedQueries, q)
		return []LogEntry{
			{Timestamp: now.Add(-120 * time.Second).Format(time.RFC3339Nano), Message: "aged-120s", Labels: map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox}},
			{Timestamp: end.Format(time.RFC3339Nano), Message: "at-end", Labels: map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox}},
			{Timestamp: now.Add(-3 * time.Second).Format(time.RFC3339Nano), Message: "aged-3s", Labels: map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox}},
		}, nil
	}, sb)
	sCtx, sCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer sCancel()
	var scriptedOut []LogEntry
	_ = scriptedSvc.FollowLogs(sCtx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start, End: end}, func(e LogEntry) error {
		scriptedOut = append(scriptedOut, e)
		return nil
	})
	if len(observedQueries) == 0 || !observedQueries[0].End.Equal(end) {
		t.Fatalf("first poll End = %v, want %v", observedQueries, end)
	}
	if len(scriptedOut) != 2 || scriptedOut[0].Message != "aged-120s" || scriptedOut[1].Message != "at-end" {
		t.Fatalf("emission-bounded tail = %+v, want only aged-120s and at-end", scriptedOut)
	}

	// 6. Omitted end still allows newly arriving live lines after draining the
	// retained window.
	liveMsg := "arrived-after-open"
	openDone := make(chan []renderLog, 1)
	go func() {
		lines, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ, "", 7, 160*time.Millisecond)
		openDone <- lines
	}()
	time.Sleep(40 * time.Millisecond)
	loki.append(timedStoreEntry{stream: stream, at: time.Now().UTC(), msg: liveMsg})
	openGot := <-openDone
	if _, msgs := renderLogIDsAndMessages(openGot); !slices.Contains(msgs, "aged-120s") || !slices.Contains(msgs, "aged-3s") || !slices.Contains(msgs, liveMsg) {
		t.Fatalf("open-ended subscribe = %v, want aged-120s, aged-3s, and %q", msgs, liveMsg)
	}

	// 7. Unbounded WebSocket (no startTime, no endTime) starts live: old lines
	// never replay, and a newly written line arrives.
	wsLiveMsg := "ws-live-only"
	wsDone := make(chan []renderLog, 1)
	go func() {
		lines, _ := subscribeCollect(t, srv.URL, "ws", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine, "", 2, 180*time.Millisecond)
		wsDone <- lines
	}()
	time.Sleep(50 * time.Millisecond)
	loki.append(timedStoreEntry{stream: stream, at: time.Now().UTC(), msg: wsLiveMsg})
	wsGot := <-wsDone
	if _, msgs := renderLogIDsAndMessages(wsGot); !slices.Contains(msgs, wsLiveMsg) || slices.Contains(msgs, "aged-120s") || slices.Contains(msgs, "aged-20s") || slices.Contains(msgs, "aged-3s") {
		t.Fatalf("unbounded WebSocket = %v, want only %q and no older retained lines", msgs, wsLiveMsg)
	}
}

// w36/m1045: refreshing group membership on a bounded past window
// preserves the original end, never sends an inverted [Since, Until] window,
// never admits sandboxes created after end, and still ends on access loss.
func TestSandboxTailRefreshKeepsEndAndAvoidsInvertedWindow(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	start := now.Add(-5 * time.Minute)
	end := now.Add(-2 * time.Minute)
	sbxAfterEnd := "sbx-d4b2c0j5lhkc73a1b999"
	sb := &scriptedSandboxes{
		workspace: "tea-m1045-refresh",
		timed: []scriptedSandbox{
			{id: sbxMine, createdAt: now.Add(-6 * time.Minute), terminatedAt: now.Add(-3 * time.Minute)},
			{id: sbxAfterEnd, createdAt: now.Add(-30 * time.Second)},
		},
	}
	var mu sync.Mutex
	var queriedSandboxes [][]string
	svc := sandboxTailService(func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		mu.Lock()
		queriedSandboxes = append(queriedSandboxes, slices.Clone(q.sandboxes))
		mu.Unlock()
		return []LogEntry{{
			Timestamp: now.Add(-4 * time.Minute).Format(time.RFC3339Nano),
			Message:   "past-sandbox-line",
			Labels:    map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox},
		}}, nil
	}, sb)
	svc.RevalidateInterval = 15 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var emitted []LogEntry
	var emitMu sync.Mutex
	done := make(chan error, 1)
	go func() {
		done <- svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Since: start, End: end}, func(e LogEntry) error {
			emitMu.Lock()
			emitted = append(emitted, e)
			emitMu.Unlock()
			return nil
		})
	}()

	// Wait for at least two fresh recheck ticks after initial drain.
	waitFor(t, func() bool {
		_, fresh := sb.callCount()
		return fresh >= 2
	})
	sb.setRefuse(core.SandboxGroupNotFound(sbxGroup))
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected tail to end after group access revocation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("bounded tail did not stop after access revocation")
	}

	emitMu.Lock()
	if len(emitted) != 1 || emitted[0].Message != "past-sandbox-line" {
		t.Errorf("emitted = %+v, want exactly one past-sandbox-line", emitted)
	}
	emitMu.Unlock()

	freshSeen := 0
	for _, q := range sb.scopeQueries() {
		if !q.Until.Equal(end) {
			t.Errorf("SandboxLogScope Until = %s, want original end %s (fresh=%v)", q.Until, end, q.Fresh)
		}
		if q.Since.After(q.Until) {
			t.Errorf("SandboxLogScope sent inverted interval Since=%s > Until=%s (fresh=%v)", q.Since, q.Until, q.Fresh)
		}
		if q.Fresh {
			freshSeen++
		}
	}
	if freshSeen < 2 {
		t.Errorf("fresh recheck count = %d, want >= 2", freshSeen)
	}
	mu.Lock()
	for i, ids := range queriedSandboxes {
		if slices.Contains(ids, sbxAfterEnd) {
			t.Errorf("store query %d included post-end sandbox %s: %v", i, sbxAfterEnd, ids)
		}
	}
	mu.Unlock()
}

// w36/m1045 DoD 2 & 3: drains a multi-page backlog larger than one
// 10-page poll budget without gaps or duplicates, advances through empty or
// ScanIncompleteError-filtered spans, keeps idle polls bounded once caught up,
// preserves cancellation mid-backlog, and honors SSE Last-Event-ID beside an
// explicit startTime and endTime.
func TestSandboxTailDrainsMultiPageBacklogAdvancesEmptySpansAndBoundsIdlePolls(t *testing.T) {
	t.Run("multi-page backlog over poll budget and settled past idle", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-5 * time.Minute)
		end := now.Add(-2 * time.Minute)
		stream := map[string]string{
			"namespace":  "tea-m1045-multi-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		const total = 1150 // > 10 pages of maxLogLimit (100)
		entries := make([]timedStoreEntry, total)
		for i := range total {
			entries[i] = timedStoreEntry{
				stream: stream,
				at:     start.Add(time.Duration(i) * 100 * time.Millisecond),
				msg:    fmt.Sprintf("backlog-%04d", i),
			}
		}
		loki := newTimedLokiServer(t, entries)
		var historyCalls atomic.Int32
		baseHistory := NewLokiSource(loki.srv.URL, loki.srv.Client())
		sb := &scriptedSandboxes{workspace: "tea-m1045-multi", visible: []string{sbxMine}}
		svc := sandboxTailService(func(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
			historyCalls.Add(1)
			return baseHistory(ctx, ns, q)
		}, sb)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		srv := httptest.NewServer(mux)
		defer srv.Close()

		startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
		endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
		got, _ := subscribeCollect(t, srv.URL, "ndjson", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ+"&endTime="+endQ, "", total, 80*time.Millisecond)
		if len(got) != total {
			t.Fatalf("multi-page backlog emitted %d lines, want %d", len(got), total)
		}
		seenIDs := make(map[string]int, total)
		for i, line := range got {
			wantMsg := fmt.Sprintf("backlog-%04d", i)
			if line.Message != wantMsg {
				t.Fatalf("line[%d] = %q, want %q", i, line.Message, wantMsg)
			}
			seenIDs[line.ID]++
			if seenIDs[line.ID] > 1 {
				t.Fatalf("duplicate line ID %q at index %d", line.ID, i)
			}
		}
		// After draining [now-5m, now-2m] (~12-13 pages), subsequent idle ticks
		// must not keep querying the store because now-1m > end.
		if calls := historyCalls.Load(); calls > 14 {
			t.Errorf("settled past-window backlog made %d History calls, want <= 14 (no idle replays)", calls)
		}
	})

	t.Run("saturated single instant advances past it", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-5 * time.Minute)
		atBurst := now.Add(-4 * time.Minute)
		afterBurst := now.Add(-3 * time.Minute)
		end := now.Add(-2 * time.Minute)
		stream := map[string]string{
			"namespace":  "tea-m1045-burst-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		entries := make([]timedStoreEntry, 0, maxLogLimit+1)
		for i := range maxLogLimit {
			entries = append(entries, timedStoreEntry{stream: stream, at: atBurst, msg: fmt.Sprintf("same-ns-%03d", i)})
		}
		entries = append(entries, timedStoreEntry{stream: stream, at: afterBurst, msg: "after-burst"})
		loki := newTimedLokiServer(t, entries)
		sb := &scriptedSandboxes{workspace: "tea-m1045-burst", visible: []string{sbxMine}}
		svc := sandboxTailService(NewLokiSource(loki.srv.URL, loki.srv.Client()), sb)
		ctx, cancel := context.WithCancel(context.Background())
		var gotMu sync.Mutex
		var got []LogEntry
		done := make(chan error, 1)
		go func() {
			done <- svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start, End: end}, func(e LogEntry) error {
				gotMu.Lock()
				got = append(got, e)
				gotMu.Unlock()
				return nil
			})
		}()
		waitFor(t, func() bool {
			gotMu.Lock()
			defer gotMu.Unlock()
			return len(got) >= maxLogLimit+1
		})
		cancel()
		<-done
		gotMu.Lock()
		defer gotMu.Unlock()
		if len(got) != maxLogLimit+1 || got[len(got)-1].Message != "after-burst" {
			t.Fatalf("saturated instant emitted %d lines (last=%q), want %d ending with after-burst", len(got), got[len(got)-1].Message, maxLogLimit+1)
		}
	})

	t.Run("idle poll stays bounded on an open stream", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-3 * time.Hour)
		stream := map[string]string{
			"namespace":  "tea-m1045-idle-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		loki := newTimedLokiServer(t, []timedStoreEntry{
			{stream: stream, at: now.Add(-2 * time.Hour), msg: "old-2h-line"},
		})
		sb := &scriptedSandboxes{workspace: "tea-m1045-idle", visible: []string{sbxMine}}
		svc := sandboxTailService(NewLokiSource(loki.srv.URL, loki.srv.Client()), sb)
		ctx, cancel := context.WithCancel(context.Background())
		var gotMu sync.Mutex
		var got []LogEntry
		done := make(chan error, 1)
		go func() {
			done <- svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start}, func(e LogEntry) error {
				gotMu.Lock()
				got = append(got, e)
				gotMu.Unlock()
				return nil
			})
		}()
		waitFor(t, func() bool { return len(loki.recorded()) >= 3 })
		cancel()
		<-done
		gotMu.Lock()
		if len(got) != 1 || got[0].Message != "old-2h-line" {
			t.Fatalf("emitted = %+v, want [old-2h-line]", got)
		}
		gotMu.Unlock()
		qs := loki.recorded()
		if !qs[0].start.Equal(start) {
			t.Errorf("initial catch-up started at %s, want %s", qs[0].start, start)
		}
		for i := 1; i < len(qs); i++ {
			if span := qs[i].end.Sub(qs[i].start); span > time.Minute+2*time.Second {
				t.Errorf("idle poll %d spanned %s (%s..%s), want <= %s", i, span, qs[i].start, qs[i].end, time.Minute)
			}
		}
	})

	t.Run("a long backlog does not wait for the poll interval", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-5 * time.Minute)
		stream := map[string]string{
			"namespace":  "tea-m1045-behind-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		const total = 2*storeTailMaxPages*maxLogLimit + 50 // three polls
		entries := make([]timedStoreEntry, total)
		for i := range entries {
			entries[i] = timedStoreEntry{stream: stream, at: start.Add(time.Duration(i) * 100 * time.Millisecond), msg: fmt.Sprintf("b-%04d", i)}
		}
		loki := newTimedLokiServer(t, entries)
		svc := sandboxTailService(NewLokiSource(loki.srv.URL, loki.srv.Client()), &scriptedSandboxes{workspace: "tea-m1045-behind", visible: []string{sbxMine}})
		svc.RequestPollInterval = time.Hour
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		count := 0
		_ = svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start}, func(LogEntry) error {
			if count++; count == total {
				cancel()
			}
			return nil
		})
		if count != total {
			t.Fatalf("emitted %d lines before the first poll interval, want all %d", count, total)
		}
	})

	t.Run("a refresh keeps an ended sandbox until its backlog is read", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-time.Hour)
		ended := now.Add(-20 * time.Minute)
		sb := &scriptedSandboxes{workspace: "tea-m1045-ended", timed: []scriptedSandbox{
			{id: sbxMine, createdAt: start.Add(-time.Hour), terminatedAt: ended},
		}}
		mem := &sandboxMemoryStore{}
		const total = 2*storeTailMaxPages*maxLogLimit + 50 // three polls
		for i := range total {
			mem.add("tea-m1045-ended"+sbxSandboxs, sbxMine, "info", start.Add(time.Duration(i)*time.Second), fmt.Sprintf("e-%04d", i))
		}
		svc := sandboxTailService(mem.history, sb)
		svc.RevalidateInterval = 5 * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		count := 0
		_ = svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Since: start}, func(LogEntry) error {
			if count++; count%maxLogLimit == 0 {
				// A refresh lands between two pages.
				_, before := sb.callCount()
				waitFor(t, func() bool { _, fresh := sb.callCount(); return fresh > before })
			}
			if count == total {
				cancel()
			}
			return nil
		})
		if count != total {
			t.Fatalf("emitted %d lines of an ended sandbox, want all %d", count, total)
		}
	})

	t.Run("a store outage loses no line once caught up", func(t *testing.T) {
		var mu sync.Mutex
		var starts []time.Time
		svc := sandboxTailService(func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
			mu.Lock()
			defer mu.Unlock()
			starts = append(starts, q.Since)
			if len(starts) > 1 && len(starts) < 5 {
				return nil, errors.New("store down")
			}
			return nil, nil
		}, &scriptedSandboxes{workspace: "tea-m1045-outage", visible: []string{sbxMine}})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: time.Now().Add(-time.Hour)}, func(LogEntry) error { return nil })
		}()
		waitFor(t, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(starts) >= 6
		})
		cancel()
		<-done
		mu.Lock()
		defer mu.Unlock()
		// Reads 2 to 4 fail, so read 5 still starts where read 2 did, however
		// long the store was down, and read 6 still waits there for the lines
		// the shipper is retrying (store_tail_outage_test.go sees it move on).
		if !starts[1].After(starts[0]) || !starts[4].Equal(starts[1]) || !starts[5].Equal(starts[4]) {
			t.Fatalf("reads started at %v, want reads 2 to 6 at one instant", starts[:6])
		}
	})

	t.Run("filtered empty spans advance via ScanIncompleteError", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-30 * time.Minute)
		t1 := now.Add(-20 * time.Minute)
		t2 := now.Add(-10 * time.Minute)
		end := now.Add(-10 * time.Second)
		var mu sync.Mutex
		var starts []time.Time
		sb := &scriptedSandboxes{workspace: "tea-m1045-scan", visible: []string{sbxMine}}
		svc := sandboxTailService(func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
			mu.Lock()
			starts = append(starts, q.Since)
			step := len(starts)
			mu.Unlock()
			switch step {
			case 1:
				return nil, &ScanIncompleteError{ScannedTo: t1}
			case 2:
				return nil, &ScanIncompleteError{
					Entries:   []LogEntry{{Timestamp: now.Add(-15 * time.Minute).Format(time.RFC3339Nano), Message: "match-1", Labels: map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox}}},
					ScannedTo: t2,
				}
			default:
				if q.Since.Before(now.Add(-2 * time.Minute)) {
					return []LogEntry{{Timestamp: now.Add(-30 * time.Second).Format(time.RFC3339Nano), Message: "match-2", Labels: map[string]string{LabelSandbox: sbxMine, LabelType: LogTypeSandbox}}}, nil
				}
				return nil, nil
			}
		}, sb)
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		var got []LogEntry
		_ = svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start, End: end, Search: []string{"match"}}, func(e LogEntry) error {
			got = append(got, e)
			return nil
		})
		if len(got) != 2 || got[0].Message != "match-1" || got[1].Message != "match-2" {
			t.Fatalf("filtered scan emitted %+v, want [match-1 match-2]", got)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(starts) < 3 || !starts[0].Equal(start) || !starts[1].Equal(t1) || !starts[2].Equal(t2) {
			t.Fatalf("scan starts = %v, want [%s %s %s ...]", starts, start, t1, t2)
		}
	})

	t.Run("cancellation stops mid-backlog", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		start := now.Add(-5 * time.Minute)
		end := now.Add(-2 * time.Minute)
		stream := map[string]string{
			"namespace":  "tea-m1045-cancel-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		entries := make([]timedStoreEntry, 1150)
		for i := range entries {
			entries[i] = timedStoreEntry{stream: stream, at: start.Add(time.Duration(i) * 100 * time.Millisecond), msg: fmt.Sprintf("c-%04d", i)}
		}
		loki := newTimedLokiServer(t, entries)
		var historyCalls atomic.Int32
		baseHistory := NewLokiSource(loki.srv.URL, loki.srv.Client())
		sb := &scriptedSandboxes{workspace: "tea-m1045-cancel", visible: []string{sbxMine}}
		svc := sandboxTailService(func(ctx context.Context, ns string, q LogQuery) ([]LogEntry, error) {
			historyCalls.Add(1)
			return baseHistory(ctx, ns, q)
		}, sb)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		count := 0
		err := svc.FollowLogs(ctx, LogQuery{App: sbxGroup, Sandbox: []string{sbxMine}, Since: start, End: end}, func(LogEntry) error {
			count++
			if count == 150 {
				cancel()
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled mid-backlog err = %v, want context.Canceled", err)
		}
		if calls := historyCalls.Load(); calls > 2 {
			t.Errorf("cancel at line 150 still ran %d History page reads, want <= 2", calls)
		}
	})

	t.Run("SSE reconnect respects Last-Event-ID and explicit start", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Millisecond)
		t210 := now.Add(-210 * time.Second)
		t150 := now.Add(-150 * time.Second)
		t120 := now.Add(-120 * time.Second)
		t20 := now.Add(-20 * time.Second)
		end := now.Add(-10 * time.Second)
		t3 := now.Add(-3 * time.Second)
		stream := map[string]string{
			"namespace":  "tea-m1045-sse-sandbox",
			LabelSandbox: sbxMine,
			LabelType:    LogTypeSandbox,
			LabelLevel:   "info",
		}
		loki := newTimedLokiServer(t, []timedStoreEntry{
			{stream: stream, at: t210, msg: "aged-210s"},
			{stream: stream, at: t150, msg: "aged-150s"},
			{stream: stream, at: t120, msg: "aged-120s"},
			{stream: stream, at: t20, msg: "aged-20s"},
			{stream: stream, at: t3, msg: "aged-3s"},
		})
		sb := &scriptedSandboxes{workspace: "tea-m1045-sse", visible: []string{sbxMine}}
		svc := sandboxTailService(NewLokiSource(loki.srv.URL, loki.srv.Client()), sb)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		srv := httptest.NewServer(mux)
		defer srv.Close()

		startQ := url.QueryEscape(now.Add(-3 * time.Minute).Format(time.RFC3339Nano))
		endQ := url.QueryEscape(end.Format(time.RFC3339Nano))

		// Later Last-Event-ID (120s ago, still older than 1m) wins over startTime (3m ago).
		gotLater, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ+"&endTime="+endQ, t120.Format(time.RFC3339Nano), 2, 80*time.Millisecond)
		if _, msgs := renderLogIDsAndMessages(gotLater); !slices.Equal(msgs, []string{"aged-120s", "aged-20s"}) {
			t.Errorf("SSE reconnect with later Last-Event-ID = %v, want [aged-120s aged-20s]", msgs)
		}

		// Older Last-Event-ID (210s ago) yields to explicit startTime (3m ago).
		gotOlder, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ+"&endTime="+endQ, t210.Format(time.RFC3339Nano), 3, 80*time.Millisecond)
		if _, msgs := renderLogIDsAndMessages(gotOlder); !slices.Equal(msgs, []string{"aged-150s", "aged-120s", "aged-20s"}) {
			t.Errorf("SSE reconnect with older Last-Event-ID = %v, want [aged-150s aged-120s aged-20s]", msgs)
		}

		// Dashboard SSE reconnect with Last-Event-ID only (no explicit startTime or endTime).
		gotResumeOnly, _ := subscribeCollect(t, srv.URL, "sse", "/v1/logs/subscribe?resource="+sbxGroup+"&ownerId=tea-m1045-sse&sandbox="+sbxMine, t120.Format(time.RFC3339Nano), 3, 80*time.Millisecond)
		if _, msgs := renderLogIDsAndMessages(gotResumeOnly); !slices.Equal(msgs, []string{"aged-120s", "aged-20s", "aged-3s"}) {
			t.Errorf("SSE reconnect with Last-Event-ID only = %v, want [aged-120s aged-20s aged-3s]", msgs)
		}
	})
}

// w36/m1045 DoD 1 against the real Loki container (when BEX_TEST_LOKI_URL is set).
func TestSandboxTailBoundedWindowWithRealLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	now := time.Now().UTC().Truncate(time.Second)
	ws := fmt.Sprintf("tea-m1045-loki-%d", time.Now().UnixNano())
	start := now.Add(-3 * time.Minute)
	end := now.Add(-10 * time.Second)
	lokiPush(t, base,
		sandboxLine(ws, sbxMine, "info", start, "loki-at-start"),
		sandboxLine(ws, sbxMine, "info", now.Add(-120*time.Second), "loki-aged-120s"),
		sandboxLine(ws, sbxMine, "info", now.Add(-20*time.Second), "loki-aged-20s"),
		sandboxLine(ws, sbxMine, "info", end, "loki-at-end"),
		sandboxLine(ws, sbxMine, "info", now.Add(-3*time.Second), "loki-aged-3s"),
	)
	hc := &http.Client{Timeout: 30 * time.Second}
	sb := &scriptedSandboxes{workspace: ws, visible: []string{sbxMine}}
	svc := sandboxTailService(NewLokiSource(base, hc), sb)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	startQ := url.QueryEscape(start.Format(time.RFC3339Nano))
	endQ := url.QueryEscape(end.Format(time.RFC3339Nano))
	want := []string{"loki-at-start", "loki-aged-120s", "loki-aged-20s", "loki-at-end"}
	// Wait for Loki to index the pushed lines before checking subscribe.
	waitFor(t, func() bool {
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+sbxGroup+"&sandbox="+sbxMine+"&direction=forward&limit=100&startTime="+startQ+"&endTime="+endQ)
		var page renderLogList
		return rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &page) == nil && len(page.Logs) == len(want)
	})
	for _, transport := range []string{"ws", "ndjson", "sse"} {
		got, _ := subscribeCollect(t, srv.URL, transport, "/v1/logs/subscribe?resource="+sbxGroup+"&sandbox="+sbxMine+"&startTime="+startQ+"&endTime="+endQ, "", len(want), 150*time.Millisecond)
		if _, msgs := renderLogIDsAndMessages(got); !slices.Equal(msgs, want) {
			t.Errorf("real Loki %s = %v, want %v", transport, msgs, want)
		}
	}
}
