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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// mcp_session_test.go pins Render's session selection (w37/m946):
// select_workspace stores a workspace for the MCP session, get_selected_workspace
// reads it, and a call that names no workspaceId uses it before the
// sole-workspace rule (render-mcp-server pkg/owner/tools.go and
// pkg/workspace/tools.go Resolve at 11c519d).

func selectedText(id string) string { return "The currently selected workspace is: " + id }

func requireSelected(t *testing.T, cs *mcp.ClientSession, want string) {
	t.Helper()
	if failed, got := callResult(t, cs, "get_selected_workspace", nil); failed || got != selectedText(want) {
		t.Fatalf("get_selected_workspace = error=%t %q, want %q", failed, got, selectedText(want))
	}
}

// requireNothingSelected is Render's answer to get_selected_workspace in a
// session with no selection since a4d6fd3 (render-mcp-server #307): the
// no-workspace sentence as a normal result, where every other tool that needs
// a workspace answers it as an error (requireNoWorkspaceSelected).
func requireNothingSelected(t *testing.T, cs *mcp.ClientSession) {
	t.Helper()
	if failed, got := callResult(t, cs, "get_selected_workspace", nil); failed || got != renderNoWorkspace {
		t.Fatalf("get_selected_workspace with nothing selected = error=%t %q, want Render's no-workspace sentence as a normal result", failed, got)
	}
}

func selectWorkspace(t *testing.T, cs *mcp.ClientSession, id string) {
	t.Helper()
	if failed, got := callResult(t, cs, "select_workspace", map[string]any{"ownerID": id}); failed || got != "Workspace "+id+" selected" {
		t.Fatalf("select_workspace(%s) = error=%t %q, want Render's sentence", id, failed, got)
	}
}

var person = core.Identity{Subject: "person", Method: "session", Human: true}

// A member of two workspaces selects one: every call that names no workspace
// then runs in it, a call that names one runs there and leaves the selection
// as it was, and selecting again moves it.
func TestMCPSelectedWorkspaceScopesCallsThatNameNone(t *testing.T) {
	srv, _, first, second := soleWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, person)
	requireNoWorkspaceSelected(t, cs, "list_services", nil)
	requireNothingSelected(t, cs)

	selectWorkspace(t, cs, second.ID)
	requireSelected(t, cs, second.ID)
	if got := serviceNames(t, cs, nil); got != "second-web" {
		t.Fatalf("list_services with %s selected = %q, want second-web", second.ID, got)
	}
	if got := serviceNames(t, cs, map[string]any{"workspaceId": first.ID}); got != "first-web" {
		t.Fatalf("list_services naming %s = %q, want first-web", first.ID, got)
	}
	requireSelected(t, cs, second.ID)
	if got := serviceNames(t, cs, nil); got != "second-web" {
		t.Fatalf("list_services after naming another = %q, want the selection's second-web", got)
	}

	selectWorkspace(t, cs, first.ID)
	if got := serviceNames(t, cs, nil); got != "first-web" {
		t.Fatalf("list_services after selecting %s = %q, want first-web", first.ID, got)
	}

	// Another session of the same caller selected nothing.
	requireNoWorkspaceSelected(t, mcpSelectingSession(t, srv, person), "list_services", nil)
}

// select_workspace refuses, in Render's words, a workspace the caller cannot
// act in, a missing ownerID, and a request with no session to hold the
// selection; none of them selects anything.
func TestMCPSelectWorkspaceRefusals(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	other := mustCreate(t, srv.Workspaces.Store.(*fakeWSStore), "other", "hobby", "stranger")
	cs := mcpSelectingSession(t, srv, person)
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		// Render's sentence names a workspace id; the fake store's "tea-N"
		// has no id's shape, so it is not repeated, nor is a marker
		// (w34-routine/226).
		{map[string]any{"ownerID": "tea-d0000000000000000000"}, "cannot access workspace tea-d0000000000000000000: "},
		{map[string]any{"ownerID": other.ID}, "cannot access workspace: "},
		{map[string]any{"ownerID": "SECRET-MARKER-7f3a"}, "cannot access workspace: "},
		{map[string]any{"ownerID": ""}, "cannot access workspace : "},
		{map[string]any{}, "required parameter not present: ownerID"},
		{map[string]any{"ownerID": 7}, "parameter ownerID is not of expected type: string"},
	} {
		if failed, got := callResult(t, cs, "select_workspace", c.args); !failed || !strings.HasPrefix(got, c.want) {
			t.Errorf("select_workspace %v = error=%t %q, want %q…", c.args, failed, got, c.want)
		}
	}
	requireNothingSelected(t, cs)

	sessionless := mcpSessionIdentity(t, srv, person)
	if failed, got := callResult(t, sessionless, "select_workspace", map[string]any{"ownerID": first.ID}); !failed || got != "cannot persist workspace without a session" {
		t.Fatalf("sessionless select_workspace = error=%t %q, want Render's no-session refusal", failed, got)
	}
	requireNothingSelected(t, sessionless)
}

// The selection belongs to the caller that made it: another credential that
// presents the same session id reads none.
func TestMCPSelectionIsTheCallersOwn(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	session := newMCPSessionID()
	in := func(id core.Identity) *mcp.ClientSession {
		return mcpConnect(t, srv, withMCPSession(core.WithIdentity(context.Background(), id), session))
	}
	selectWorkspace(t, in(person), first.ID)
	requireSelected(t, in(person), first.ID)
	requireNothingSelected(t, in(core.Identity{Subject: "solo", Method: "session", Human: true}))
}

// list_workspaces selects a caller's only workspace for the session, as
// Render's does, and selects nothing for a caller with several.
func TestMCPListWorkspacesSelectsASoleWorkspace(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	solo := mcpSelectingSession(t, srv, core.Identity{Subject: "solo", Method: "session", Human: true})
	requireNothingSelected(t, solo)
	callTool[[]struct{ ID string }](t, solo, "list_workspaces", nil)
	requireSelected(t, solo, first.ID)

	both := mcpSelectingSession(t, srv, person)
	if listed := callTool[[]struct{ ID string }](t, both, "list_workspaces", nil); len(listed) != 2 {
		t.Fatalf("list_workspaces = %+v, want both workspaces", listed)
	}
	requireNothingSelected(t, both)
}

// A selection lives 24 hours after it was last set or read, as Render's Redis
// key does (#287): each call that uses it extends it, and past it the caller
// is asked to choose again.
func TestMCPSelectedWorkspaceExpires(t *testing.T) {
	srv, base, _, second := soleWorkspaceServer(t)
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	base.Clock = func() time.Time { return now }
	cs := mcpSelectingSession(t, srv, person)
	selectWorkspace(t, cs, second.ID)
	for range 3 {
		now = now.Add(store.MCPSessionTTL - time.Minute)
		if got := serviceNames(t, cs, nil); got != "second-web" {
			t.Fatalf("list_services %s after the last use = %q, want second-web", store.MCPSessionTTL-time.Minute, got)
		}
	}
	now = now.Add(store.MCPSessionTTL)
	requireNoWorkspaceSelected(t, cs, "list_services", nil)
	requireNothingSelected(t, cs)
}

// A selection that cannot be read is not "nothing selected": it stays a tool
// error, and names nothing of the store.
func TestMCPGetSelectedWorkspaceReadFailureIsAnError(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	srv.mcpSessions = &failingMCPSessions{err: errors.New("postgres://user:secret@10.0.0.9/bex down")}
	cs := mcpSelectingSession(t, srv, person)
	if failed, got := callResult(t, cs, "get_selected_workspace", nil); !failed || got != "internal error" {
		t.Fatalf("get_selected_workspace with an unreadable selection = error=%t %q, want the error \"internal error\"", failed, got)
	}
}

// Render's tools that never read the workspace ignore the selection too, so
// they still find a resource in the caller's other workspace.
func TestMCPSelectionDoesNotScopeWorkspaceFreeTools(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, person)
	selectWorkspace(t, cs, first.ID)
	if got := callTool[struct{ Name string }](t, cs, "get_service", map[string]any{"serviceId": "second-web"}); got.Name != "second-web" {
		t.Fatalf("get_service(second-web) with %s selected = %+v", first.ID, got)
	}
}

// A selected workspace is held to what Render's handlers check, not to
// Resolve's check of a named one (w37/m990). The tools whose Render handler
// compares the resource's owner (validate.WorkspaceMatches) answer Render's
// sentence naming both workspaces, and do not run. get_metrics only requires a
// workspace and reads its resource with the caller's credential, so a resource
// in another of the caller's workspaces is served, with the answer naming that
// workspace would give.
func TestMCPSelectedWorkspaceIsHeldToRendersHandlers(t *testing.T) {
	srv, cl, first, second := resourceWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, person)
	named := mcpSessionIdentity(t, srv, person)
	selectWorkspace(t, cs, first.ID)
	sentence := renderResourceWorkspace(second.ID, first.ID)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"update_environment_variables", map[string]any{"serviceId": secondServiceID, "envVars": []any{map[string]any{"key": "A", "value": "1"}}}},
		{"list_environment_variables", map[string]any{"serviceId": secondServiceID}},
		{"trigger_deploy", map[string]any{"serviceId": secondServiceID}},
		{"suspend_service", map[string]any{"serviceId": secondServiceID}},
		{"get_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}},
	} {
		if failed, got := callResult(t, cs, c.tool, c.args); !failed || got != sentence {
			t.Errorf("%s %v with %s selected = error=%t %q, want Render's sentence", c.tool, c.args, first.ID, failed, got)
		}
	}
	requireEnv(t, cl, "second-web", second.ID, "A", "")

	served := map[string]any{"resourceId": secondServiceID, "metricTypes": []any{"instance_count"}}
	if failed, got := callResult(t, cs, "get_metrics", served); failed || !strings.Contains(got, `"resourceId":"`+secondServiceID+`"`) {
		t.Fatalf("get_metrics on %s with %s selected = error=%t %q, want its metrics", secondServiceID, first.ID, failed, got)
	}
	for _, id := range []string{secondServiceID, " " + secondServiceID + " ", secondPostgresID, secondKeyValueID} {
		args := map[string]any{"resourceId": id, "metricTypes": []any{"cpu_usage"}}
		_, selected := callResult(t, cs, "get_metrics", args)
		args["workspaceId"] = second.ID
		if _, want := callResult(t, named, "get_metrics", args); selected != want || strings.HasPrefix(selected, "resource belongs to workspace") {
			t.Errorf("get_metrics on %q with %s selected = %q, want what naming %s answers, %q", id, first.ID, selected, second.ID, want)
		}
	}
	// A name is resolved in the selection, as before.
	if failed, got := callResult(t, cs, "get_metrics", map[string]any{"resourceId": "first-web", "metricTypes": []any{"instance_count"}}); failed || !strings.Contains(got, `"resourceId":"`+firstServiceID+`"`) {
		t.Fatalf("get_metrics on first-web with %s selected = error=%t %q, want its metrics", first.ID, failed, got)
	}
}

// A selection the caller can no longer act in answers what each tool answers
// for a workspace the caller is no member of, not Resolve's "cannot access
// workspace", and nothing runs there (w37/m990).
func TestMCPLeftSelectionAnswersTheToolsOwnError(t *testing.T) {
	srv, cl, _, second := resourceWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, person)
	selectWorkspace(t, cs, second.ID)
	st := srv.Workspaces.Store.(*fakeWSStore)
	st.mu.Lock()
	st.members[second.ID] = slices.DeleteFunc(st.members[second.ID], func(m store.TenantMember) bool { return m.Subject == person.Subject })
	st.mu.Unlock()

	want := core.MCPError(core.ErrForbidden).Error()
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"list_services", map[string]any{}},
		{"update_environment_variables", map[string]any{"serviceId": secondServiceID, "envVars": []any{map[string]any{"key": "A", "value": "1"}}}},
		{"get_metrics", map[string]any{"resourceId": secondServiceID, "metricTypes": []any{"instance_count"}}},
	} {
		if failed, got := callResult(t, cs, c.tool, c.args); !failed || got != want {
			t.Errorf("%s with a left workspace selected = error=%t %q, want the tool's own %q", c.tool, failed, got, want)
		}
	}
	requireEnv(t, cl, "second-web", second.ID, "A", "")
}

func requireEnv(t *testing.T, cl client.Client, app, namespace, key, want string) {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: app}, &a); err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, env := range a.Spec.Env {
		if env.Name == key {
			got = env.Value
		}
	}
	if got != want {
		t.Fatalf("%s's %s = %q, want %q: a refused call changed it", app, key, got, want)
	}
}

// An MCP client over HTTP keeps its selection whichever replica answers: the
// session id one replica issued at initialize is honored by the other, which
// reads the selection from the store both share. A request with no session id
// is not served, even naming its workspace: it answers mcp-go's 404, as
// Render's server does (w37/m990).
func TestMCPSelectionSurvivesReplicas(t *testing.T) {
	runSelectionAcrossReplicas(t, newMemMCPSessions())
}

func runSelectionAcrossReplicas(t *testing.T, sessions MCPSessionStore) (first, second store.Tenant, expire func()) {
	t.Helper()
	st := newFakeWSStore()
	first = mustCreate(t, st, "first", "hobby", "person")
	second = mustCreate(t, st, "second", "hobby", "person")
	base := &core.Base{Client: fakeClient(appWithOwnerLabel("first-web", first.ID), appWithOwnerLabel("second-web", second.ID)),
		Namespace: "default", Workspace: &apiFakeResolver{store: st}}
	deps := Deps{WorkspaceStore: st, MCPSessions: sessions}
	replicas := [2]http.Handler{NewServer(base, deps).mcpHTTPHandler(), NewServer(base, deps).mcpHTTPHandler()}
	var next atomic.Uint64
	var hits [2]atomic.Uint64
	lb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int((next.Add(1) - 1) % 2)
		hits[i].Add(1)
		replicas[i].ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), person)))
	}))
	t.Cleanup(lb.Close)

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "selection-replicas", Version: "0"}, nil).Connect(
		context.Background(), &mcp.StreamableClientTransport{Endpoint: lb.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	if !validMCPSessionID(cs.ID()) {
		t.Fatalf("session id %q, want mcp-go's mcp-session-<uuid>", cs.ID())
	}
	requireNoWorkspaceSelected(t, cs, "list_services", nil)
	selectWorkspace(t, cs, second.ID)
	before := [2]uint64{hits[0].Load(), hits[1].Load()}
	for range 4 {
		if got := serviceNames(t, cs, nil); got != "second-web" {
			t.Fatalf("list_services with %s selected = %q, want second-web", second.ID, got)
		}
		requireSelected(t, cs, second.ID)
	}
	if hits[0].Load() == before[0] || hits[1].Load() == before[1] {
		t.Fatalf("replica hits %d,%d after %v: the selection was not read on both", hits[0].Load(), hits[1].Load(), before)
	}

	// A sessionless call: no Mcp-Session-Id, its workspace named, on each
	// replica.
	body := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"list_services","arguments":{"workspaceId":"` + first.ID + `"}}}`
	for range 2 {
		req, _ := http.NewRequest(http.MethodPost, lb.URL, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || string(answer) != "Invalid session ID\n" || resp.Header.Get(mcpSessionHeader) != "" {
			t.Fatalf("sessionless list_services = %d %q (session %q), want mcp-go's 404 and no session", resp.StatusCode, answer, resp.Header.Get(mcpSessionHeader))
		}
	}
	return first, second, func() { requireNoWorkspaceSelected(t, cs, "list_services", nil) }
}

// The session id is mcp-go's: issued on initialize only, in its format, and an
// id in any other format answers its 404 "Invalid session ID", which tells
// the client to initialize again. A request in the sessionless 2026-07-28
// protocol is left alone.
func TestMCPSessionIDOverHTTP(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpHTTPHandler()
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	first := postMCP(t, h, initialize, nil).Header().Get(mcpSessionHeader)
	if !validMCPSessionID(first) {
		t.Fatalf("initialize issued %q, want mcp-session-<uuid>", first)
	}
	if again := postMCP(t, h, initialize, map[string]string{mcpSessionHeader: first}).Header().Get(mcpSessionHeader); !validMCPSessionID(again) || again == first {
		t.Fatalf("a second initialize issued %q, want a new id", again)
	}

	list := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	if rec := postMCP(t, h, list, map[string]string{mcpSessionHeader: first}); rec.Code != http.StatusOK || rec.Header().Get(mcpSessionHeader) != "" {
		t.Fatalf("tools/list in session = %d (session header %q), want 200 and no new id", rec.Code, rec.Header().Get(mcpSessionHeader))
	}
	for _, bad := range []string{"abc", "mcp-session-", "mcp-session-not-a-uuid", strings.TrimPrefix(first, mcpSessionIDPrefix)} {
		rec := postMCP(t, h, list, map[string]string{mcpSessionHeader: bad})
		if rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" {
			t.Errorf("tools/list with session %q = %d %q, want mcp-go's 404", bad, rec.Code, rec.Body.String())
		}
	}
	if rec := postMCP(t, h, list, map[string]string{mcpSessionHeader: "abc", "Mcp-Protocol-Version": "2026-07-28"}); rec.Code == http.StatusNotFound {
		t.Fatalf("a 2026-07-28 request with a stray session id = 404, want it served sessionless")
	}
}

// A POST with no Mcp-Session-Id answers what mcp-go's handlePost answers for
// Render's server, in its order (w37/m990): any request or notification other
// than initialize answers 404 "Invalid session ID" on both endpoints, but only
// after a content type and a protocol version the go-sdk refuses, a body
// mcp-go cannot parse (a batch among them), which answers mcp-go's parse
// error, and a client's response, which is acknowledged. A request in the
// 2026-07-28 protocol is left to the SDK, a batch in a session is served as
// before, and initialize still opens a session.
func TestMCPSessionlessPostAnswersMCPGos404(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	parseError := `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"request body is not valid json"}}` + "\n"
	for path, h := range map[string]http.Handler{
		"/mcp":               srv.mcpHTTPHandler(),
		cloudAgentsMountPath: srv.mcpToolsetHTTPHandler(ToolsetCloudAgents),
	} {
		post := func(body string, header ...string) *httptest.ResponseRecorder {
			m := map[string]string{mcpSessionHeader: ""}
			for i := 0; i+1 < len(header); i += 2 {
				m[header[i]] = header[i+1]
			}
			return postMCP(t, h, body, m)
		}
		for _, body := range []string{call, mcpToolsListBody, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, `{"jsonrpc":"2.0","id":4,"method":"ping"}`} {
			for _, version := range []string{"2025-06-18", "2024-11-05", ""} {
				rec := post(body, "Mcp-Protocol-Version", version)
				if rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" || rec.Header().Get(mcpSessionHeader) != "" {
					t.Errorf("%s %s in %q with no session = %d %q (session %q), want mcp-go's 404", path, body, version, rec.Code, rec.Body.String(), rec.Header().Get(mcpSessionHeader))
				}
			}
		}
		for _, c := range []struct {
			name, body string
			header     []string
			code       int
			want       string
		}{
			{"a content type", call, []string{"Content-Type", "text/plain"}, http.StatusUnsupportedMediaType, "Content-Type must be 'application/json'\n"},
			{"a body that does not parse", `{"jsonrpc":`, nil, http.StatusBadRequest, parseError},
			{"a body that is no message", `"tools/call"`, nil, http.StatusBadRequest, parseError},
			{"a batch", "[" + call + "]", []string{"Mcp-Protocol-Version", "2025-03-26"}, http.StatusBadRequest, parseError},
			{"a batch with a malformed id", "[" + call + "]", []string{"Mcp-Protocol-Version", "2025-03-26", mcpSessionHeader, "abc"}, http.StatusBadRequest, parseError},
			{"an unknown protocol version", call, []string{"Mcp-Protocol-Version", "2025-01-01"}, http.StatusBadRequest, "Bad Request: Unsupported protocol version"},
			{"an empty response", `{"jsonrpc":"2.0","id":5,"result":{}}`, nil, http.StatusAccepted, ""},
			{"an empty response with a malformed id", `{"jsonrpc":"2.0","id":5}`, []string{mcpSessionHeader, "abc"}, http.StatusAccepted, ""},
		} {
			rec := post(c.body, c.header...)
			if rec.Code != c.code || !strings.HasPrefix(rec.Body.String(), c.want) || (c.want == "" && rec.Body.Len() > 0) {
				t.Errorf("%s with no session, %s first = %d %q, want %d %q", path, c.name, rec.Code, rec.Body.String(), c.code, c.want)
			}
		}
		for _, modern := range []*httptest.ResponseRecorder{
			post(call, "Mcp-Protocol-Version", "2026-07-28"),
			post(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"`+mcpMetaProtocolVersion+`":"2026-07-28"}}}`, "Mcp-Protocol-Version", ""),
		} {
			if modern.Code == http.StatusNotFound {
				t.Errorf("%s 2026-07-28 request with no session = 404 %q, want the SDK's refusal", path, modern.Body.String())
			}
		}
		if rec := post("["+call+"]", "Mcp-Protocol-Version", "2025-03-26", mcpSessionHeader, newMCPSessionID()); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "[") {
			t.Errorf("%s batch in a session = %d %q, want it served", path, rec.Code, rec.Body.String())
		}
		initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
		if rec := post(initialize); rec.Code != http.StatusOK || !validMCPSessionID(rec.Header().Get(mcpSessionHeader)) {
			t.Errorf("%s initialize with no session = %d (session %q), want a new mcp-session-<uuid>", path, rec.Code, rec.Header().Get(mcpSessionHeader))
		}
	}
}

// Each POST answered 404 for want of a session is counted, by endpoint,
// method class and client class, so production says who meets Render's
// answer (w37/m990). An initialize, a request in a session, one in the
// sessionless 2026-07-28 protocol, one refused for a malformed id, a batch, a
// client's response and a body that does not parse are not.
func TestMCPSessionlessPostsAreCounted(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	reg := prometheus.NewRegistry()
	srv.OriginMetrics = NewOriginMetrics(reg)
	h, agents := srv.mcpHTTPHandler(), srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	ua := func(agent string, header ...string) map[string]string {
		m := map[string]string{"User-Agent": agent, mcpSessionHeader: ""}
		for i := 0; i+1 < len(header); i += 2 {
			m[header[i]] = header[i+1]
		}
		return m
	}

	for _, rec := range []*httptest.ResponseRecorder{
		postMCP(t, h, call, ua("bex-qa-mcp/1")),
		postMCP(t, h, call, ua("bex-qa-mcp/1")),
		postMCP(t, h, mcpToolsListBody, ua("claude-code/2.0.14 (node)")),
		postMCP(t, h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, ua("curl/8.5.0")),
		postMCP(t, h, `{"jsonrpc":"2.0","id":4,"method":"ping"}`, ua("python-httpx/0.28.1")),
		postMCP(t, agents, call, ua("")),
	} {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("sessionless POST = %d %q, want mcp-go's 404", rec.Code, rec.Body.String())
		}
	}

	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	postMCP(t, h, initialize, ua("bex-qa-mcp/1"))
	postMCP(t, h, call, ua("bex-qa-mcp/1", mcpSessionHeader, newMCPSessionID()))
	postMCP(t, h, call, ua("bex-qa-mcp/1", mcpSessionHeader, "abc"))
	postMCP(t, h, call, ua("bex-qa-mcp/1", "Mcp-Protocol-Version", "2026-07-28"))
	postMCP(t, h, "["+call+"]", ua("bex-qa-mcp/1"))
	postMCP(t, h, `{"jsonrpc":"2.0","id":5,"result":{}}`, ua("bex-qa-mcp/1"))
	postMCP(t, h, `{"jsonrpc":`, ua("bex-qa-mcp/1"))

	for _, c := range []struct {
		endpoint, method, client string
		want                     float64
	}{
		{"/mcp", "tools/call", "bex-qa-mcp", 2},
		{"/mcp", "tools/list", "claude-code", 1},
		{"/mcp", "notifications", "curl", 1},
		{"/mcp", "other", "python", 1},
		{"/mcp/cloud-agents", "tools/call", "none", 1},
	} {
		if got := testutil.ToFloat64(srv.OriginMetrics.mcpSessionless.WithLabelValues(c.endpoint, c.method, c.client)); got != c.want {
			t.Errorf("sessionless %s %s from %s = %v, want %v", c.endpoint, c.method, c.client, got, c.want)
		}
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	total, series := 0.0, 0
	for _, family := range families {
		if family.GetName() != "bex_api_mcp_sessionless_requests_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			total += metric.GetCounter().GetValue()
			series++
		}
	}
	if total != 6 {
		t.Fatalf("sessionless total = %v, want the 6 refused for want of a session and none of the others", total)
	}
	// Every series exists from the start, and no User-Agent mints another.
	if want := len(mcpEndpointPaths) * len(mcpMethodClasses) * (len(mcpClientClasses) + 2); series > want {
		t.Fatalf("%d sessionless series, want at most the %d closed label sets", series, want)
	}
}

// A User-Agent is folded into a closed class: the client's own name before
// its runtime's, and anything unknown is other.
func TestMCPClientClass(t *testing.T) {
	for ua, want := range map[string]string{
		"bex-qa-mcp/1":                    "bex-qa-mcp",
		"claude-code/2.0.14 (node)":       "claude-code",
		"Mozilla/5.0 Cursor/1.7 Electron": "cursor",
		"codex_cli_rs/0.46.0":             "codex",
		"openai-mcp/1.0.0":                "openai",
		"curl/8.5.0":                      "curl",
		"Python-urllib/3.12":              "python",
		"Go-http-client/1.1":              "go",
		"node":                            "node",
		"Mozilla/5.0 (Macintosh)":         "browser",
		"  ":                              "none",
		"Wget/1.21":                       "other",
	} {
		if got := mcpClientClass(ua); got != want {
			t.Errorf("mcpClientClass(%q) = %q, want %q", ua, got, want)
		}
	}
}

// DELETE ends nothing: in a session it answers 200 with no body, as mcp-go's
// does for Render's server, and the session's selection is still there
// afterwards, as Render's session store keeps it (w37/m990).
func TestMCPDeleteKeepsTheSelection(t *testing.T) {
	srv, _, _, second := soleWorkspaceServer(t)
	h := srv.mcpHTTPHandler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), person)))
	}))
	t.Cleanup(ts.Close)
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "delete", Version: "0"}, nil).Connect(
		context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	selectWorkspace(t, cs, second.ID)

	req, _ := http.NewRequest(http.MethodDelete, ts.URL, nil)
	req.Header.Set(mcpSessionHeader, cs.ID())
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(body) != 0 {
		t.Fatalf("DELETE in the session = %d %q, want 200 and no body", resp.StatusCode, body)
	}
	requireSelected(t, cs, second.ID)
	if got := serviceNames(t, cs, nil); got != "second-web" {
		t.Fatalf("list_services after DELETE = %q, want the selection's second-web", got)
	}
}
