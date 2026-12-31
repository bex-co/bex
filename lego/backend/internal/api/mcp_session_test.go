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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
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
		{"update_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey), "autoSync": false}},
	} {
		want := sentence
		if c.tool == "update_blueprint" { // pkg/blueprint/tools.go wraps its lookup's every error
			want = "The Blueprint could not be retrieved: " + sentence + ". This call did not update it or start planning."
		}
		if failed, got := callResult(t, cs, c.tool, c.args); !failed || got != want {
			t.Errorf("%s %v with %s selected = error=%t %q, want %q", c.tool, c.args, first.ID, failed, got, want)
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
// protocol answers mcp-go's 400 whatever its session id, never that 404.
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
	if rec := postMCP(t, h, list, map[string]string{mcpSessionHeader: "abc", "Mcp-Protocol-Version": "2026-07-28"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("a 2026-07-28 request with a stray session id = %d %q, want mcp-go's 400 and not the 404", rec.Code, rec.Body.String())
	}
}

// A POST with no Mcp-Session-Id answers what mcp-go's handlePost answers for
// Render's server, in its order (w37/m990): any request or notification other
// than initialize answers 404 "Invalid session ID" on both endpoints, but only
// after a content type, a body mcp-go cannot parse (a batch among them), a
// protocol version neither SDK knows and a client's empty response, each
// answered in mcp-go's words (TestMCPPostRefusalsAreMCPGosInEverySession). A
// request in the 2026-07-28 protocol answers mcp-go's 400 instead
// (TestMCPSessionlessProtocolAnswersMCPGos), and initialize still opens a
// session.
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
		// mcp-go reads no jsonrpc version before its session check, where
		// Devin's transport refuses a jsonrpc that is no "2.0" first.
		for _, body := range []string{call, mcpToolsListBody, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, `{"jsonrpc":"2.0","id":4,"method":"ping"}`, `{"jsonrpc":2,"id":4,"method":"ping"}`} {
			for _, version := range []string{"2025-06-18", "2024-11-05", ""} {
				rec := post(body, "Mcp-Protocol-Version", version)
				if path == cloudAgentsMountPath && strings.Contains(body, `"jsonrpc":2`) {
					if !devinTransportRefused(rec, "Validation error: ") {
						t.Errorf("%s %s in %q with no session = %d %q, want Devin's 400 first", path, body, version, rec.Code, rec.Body.String())
					}
					continue
				}
				if rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" || rec.Header().Get(mcpSessionHeader) != "" {
					t.Errorf("%s %s in %q with no session = %d %q (session %q), want mcp-go's 404", path, body, version, rec.Code, rec.Body.String(), rec.Header().Get(mcpSessionHeader))
				}
			}
		}
		// /mcp/cloud-agents answers Devin's transport's refusals and 202 first
		// (TestMCPDevinAnswers).
		validation := devinTransportPrefix(jsonrpc.CodeInvalidParams, "Validation error: ")
		for _, c := range []struct {
			name, body string
			header     []string
			code       int
			want       string
			devin      string // the answer's start on /mcp/cloud-agents, when it differs
		}{
			{"a content type", call, []string{"Content-Type", "text/plain"}, http.StatusBadRequest, "Invalid content type: must be 'application/json'\n", "Invalid Content-Type header"},
			{"a body that does not parse", `{"jsonrpc":`, nil, http.StatusBadRequest, parseError, devinTransportPrefix(jsonrpc.CodeParseError, "Parse error: EOF while parsing a value at line 1 column 11")},
			{"a body that is no message", `"tools/call"`, nil, http.StatusBadRequest, parseError, validation},
			{"a batch", "[" + call + "]", []string{"Mcp-Protocol-Version", "2025-03-26"}, http.StatusBadRequest, parseError, validation},
			{"a batch with a malformed id", "[" + call + "]", []string{"Mcp-Protocol-Version", "2025-03-26", mcpSessionHeader, "abc"}, http.StatusBadRequest, parseError, validation},
			{"an unknown protocol version", call, []string{"Mcp-Protocol-Version", "2025-01-01"}, http.StatusBadRequest, "Unsupported protocol version: 2025-01-01\n",
				`{"jsonrpc":"2.0","id":3,"error":{"code":-32602,"message":"params._meta must be an object`},
			{"an empty response", `{"jsonrpc":"2.0","id":5,"result":{}}`, nil, http.StatusAccepted, "", ""},
			{"an empty response with a malformed id", `{"jsonrpc":"2.0","id":5}`, []string{mcpSessionHeader, "abc"}, http.StatusAccepted, "", validation},
		} {
			code, want := c.code, c.want
			if path == cloudAgentsMountPath && c.devin != "" {
				code, want = http.StatusBadRequest, c.devin
			}
			rec := post(c.body, c.header...)
			if rec.Code != code || !strings.HasPrefix(rec.Body.String(), want) || (want == "" && rec.Body.Len() > 0) {
				t.Errorf("%s with no session, %s first = %d %q, want %d %q", path, c.name, rec.Code, rec.Body.String(), code, want)
			}
		}
		if modern := post(call, "Mcp-Protocol-Version", "2026-07-28"); modern.Code != http.StatusBadRequest || !strings.HasPrefix(modern.Body.String(), `{"jsonrpc":"2.0","id":3,"error":{"code":-32`) {
			t.Errorf("%s 2026-07-28 request with no session = %d %q, want mcp-go's or Devin's 400 (TestMCPSessionlessProtocolAnswersMCPGos, TestMCPDevinHeaderAnswers)", path, modern.Code, modern.Body.String())
		}
		// Devin's transport reads no protocol version from _meta, so such a
		// request with no header meets the session check there.
		code := http.StatusBadRequest
		if path == cloudAgentsMountPath {
			code = http.StatusNotFound
		}
		if modern := post(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"`+mcpMetaProtocolVersion+`":"2026-07-28"}}}`, "Mcp-Protocol-Version", ""); modern.Code != code {
			t.Errorf("%s request with a 2026-07-28 _meta alone and no session = %d %q, want %d", path, modern.Code, modern.Body.String(), code)
		}
		initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
		if rec := post(initialize); rec.Code != http.StatusOK || !validMCPSessionID(rec.Header().Get(mcpSessionHeader)) {
			t.Errorf("%s initialize with no session = %d (session %q), want a new mcp-session-<uuid>", path, rec.Code, rec.Header().Get(mcpSessionHeader))
		}
	}
}

// A POST's refusals before the session check answer mcp-go v1.4.0's status,
// content type and words for Render's server whatever the session: none, one
// in mcp-go's format and one in another (w37/052, replayed on mcp-go with
// render-mcp-server 7466ded's transport options). An Accept, which mcp-go
// never reads, and a Last-Event-ID, which it ignores, refuse nothing, and an
// initialize is served whatever protocol version its header names.
// /mcp/cloud-agents answers Devin's transport's parse error, its refusal of
// a message no JSON-RPC model holds, and its 202 for a client's response,
// whatever the session (w37/m1154), and what Devin's server answers for a
// POST's headers, its content type, Accept and protocol version among them
// (w37/089, TestMCPDevinHeaderAnswers).
func TestMCPPostRefusalsAreMCPGosInEverySession(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	notification := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	empty := `{"jsonrpc":"2.0","id":5,"result":{}}`
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	const text, jsonType = "text/plain; charset=utf-8", "application/json"
	parseError := `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"request body is not valid json"}}` + "\n"
	contentType := "Invalid content type: must be 'application/json'\n"
	version := "Unsupported protocol version: 2025-01-01\n"
	for path, h := range map[string]http.Handler{"/mcp": srv.mcpHTTPHandler()} {
		for _, session := range []string{"", newMCPSessionID(), "abc"} {
			post := func(body string, header ...string) *httptest.ResponseRecorder {
				m := map[string]string{mcpSessionHeader: session}
				for i := 0; i+1 < len(header); i += 2 {
					m[header[i]] = header[i+1]
				}
				return postMCP(t, h, body, m)
			}
			for _, c := range []struct {
				name, body        string
				header            []string
				code              int
				contentType, want string
				// devin begins /mcp/cloud-agents' answer when it is Devin's
				// transport's 400 (TestMCPDevinAnswers), and "202" when it is
				// Devin's 202, application/json, and "headers" when it is what
				// Devin's server answers for the headers
				// (TestMCPDevinHeaderAnswers).
				devin string
			}{
				{"a content type", call, []string{"Content-Type", "text/plain"}, http.StatusBadRequest, text, contentType, "headers"},
				{"no content type", call, []string{"Content-Type", ""}, http.StatusBadRequest, text, contentType, "headers"},
				{"a body that does not parse", `{"jsonrpc":`, nil, http.StatusBadRequest, jsonType, parseError, "Parse error: EOF while parsing a value at line 1 column 11"},
				{"an empty body", ``, nil, http.StatusBadRequest, jsonType, parseError, "Parse error: EOF while parsing a value at line 1 column 0"},
				{"a method that is no string", `{"jsonrpc":"2.0","id":3,"method":7}`, nil, http.StatusBadRequest, jsonType, parseError, "Validation error: 4 validation errors"},
				{"a batch", "[" + call + "]", []string{"Mcp-Protocol-Version", "2025-03-26"}, http.StatusBadRequest, jsonType, parseError, "Validation error: 4 validation errors"},
				{"an unknown protocol version", call, []string{"Mcp-Protocol-Version", "2025-01-01"}, http.StatusBadRequest, text, version, "headers"},
				{"an unknown protocol version on a notification", notification, []string{"Mcp-Protocol-Version", "2025-01-01"}, http.StatusBadRequest, text, version, "headers"},
				{"an unknown protocol version on a response", empty, []string{"Mcp-Protocol-Version", "2025-01-01"}, http.StatusBadRequest, text, version, "headers"},
				{"an empty response", empty, nil, http.StatusAccepted, "", "", "202"},
				{"a response of an id alone", `{"jsonrpc":"2.0","id":5}`, nil, http.StatusAccepted, "", "", "Validation error: 4 validation errors"},
				{"a null result without jsonrpc", `{"id":5,"result":null}`, nil, http.StatusAccepted, "", "", "Validation error: 8 validation errors"},
				{"an empty array result", `{"id":5,"result":[ ]}`, nil, http.StatusAccepted, "", "", "Validation error: 8 validation errors"},
				{"a client's response", `{"jsonrpc":"2.0","id":5,"result":{"a":1}}`, nil, 0, "", "", "202"},
			} {
				rec := post(c.body, c.header...)
				switch {
				case path == cloudAgentsMountPath && c.devin == "headers":
				case path == cloudAgentsMountPath && c.devin == "202":
					if rec.Code != http.StatusAccepted || rec.Header().Get("Content-Type") != jsonType || rec.Body.Len() != 0 {
						t.Errorf("%s %s in session %q = %d %s %q, want Devin's 202", path, c.name, session, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
					}
				case path == cloudAgentsMountPath && c.devin != "":
					if !devinTransportRefused(rec, c.devin) {
						t.Errorf("%s %s in session %q = %d %s %q, want Devin's 400 %q…", path, c.name, session, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), c.devin)
					}
				case c.code != 0 && (rec.Code != c.code || rec.Header().Get("Content-Type") != c.contentType || rec.Body.String() != c.want):
					t.Errorf("%s %s in session %q = %d %s %q, want mcp-go's %d %s %q", path, c.name, session, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), c.code, c.contentType, c.want)
				}
			}
			// Devin's server reads such a header at its 2026-07-28 entry.
			if rec := post(initialize, "Mcp-Protocol-Version", "2025-01-01"); path != cloudAgentsMountPath && (rec.Code != http.StatusOK || !validMCPSessionID(rec.Header().Get(mcpSessionHeader)) ||
				!strings.Contains(rec.Body.String(), `"protocolVersion":"2025-06-18"`)) {
				t.Errorf("%s initialize in an unknown version in session %q = %d (session %q) %q, want it served", path, session, rec.Code, rec.Header().Get(mcpSessionHeader), rec.Body.String())
			}
			for _, header := range [][]string{{"Accept", "text/plain"}, {"Accept", ""}, {"Accept", "application/json"}, {"Last-Event-ID", "1"}} {
				rec := post(mcpToolsListBody, header...)
				if path == cloudAgentsMountPath && header[0] == "Accept" {
					if rec.Code != http.StatusNotAcceptable {
						t.Errorf("%s tools/list with Accept %q in session %q = %d %q, want Devin's 406 first", path, header[1], session, rec.Code, rec.Body.String())
					}
					continue
				}
				if session == "" || session == "abc" {
					if rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" {
						t.Errorf("%s tools/list with %s %q in session %q = %d %q, want mcp-go's 404", path, header[0], header[1], session, rec.Code, rec.Body.String())
					}
					continue
				}
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"list_workspaces"`) {
					t.Errorf("%s tools/list with %s %q in a session = %d %q, want it served", path, header[0], header[1], rec.Code, rec.Body.String())
				}
			}
		}
	}
}

// A POST in the 2026-07-28 protocol, by its header or its params' _meta,
// answers what mcp-go v1.4.0's handlePost and validateModernRequest answer for
// Render's server, which serves no version from 2026-07-28 on, whatever the
// session (w37/065, replayed on mcp-go with render-mcp-server 7466ded's
// transport options): 400 application/json with mcp-go's code, sentence, data,
// id and newline, and 202 for a client's empty response. An initialize in it
// opens no session, and the requests Devin's 2026-07-28 entry serves are
// refused alike. /mcp/cloud-agents answers what that entry answers
// (TestMCPDevinHeaderAnswers, TestMCPDevinModernAnswers).
func TestMCPSessionlessProtocolAnswersMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	const v = mcpSessionlessProtocol
	meta := func(version string) string { return `"_meta":{"` + mcpMetaProtocolVersion + `":"` + version + `"}` }
	list := func(id, version string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/list","params":{` + meta(version) + `}}`
	}
	answer := func(id, code, message string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":` + code + `,"message":"` + message + `"}}` + "\n"
	}
	unsupported := func(id, version string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32022,"message":"unsupported protocol version: \"` + version +
			`\" (supported: [2025-11-25 2025-06-18 2025-03-26 2024-11-05])","data":{"supported":["2025-11-25","2025-06-18","2025-03-26","2024-11-05"],"requested":"` + version + `"}}}` + "\n"
	}
	envelope := func(method, version string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{"_meta":{"` + mcpMetaProtocolVersion + `":"` + version + `","` + mcp.MetaKeyClientCapabilities + `":{}}}}`
	}
	noMeta := "missing or invalid _meta field io.modelcontextprotocol/protocolVersion"
	responses := "client-to-server responses are not supported in protocol version 2026-07-28: server-initiated requests were replaced by multi round-trip requests"
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2026-07-28","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	for path, h := range map[string]http.Handler{"/mcp": srv.mcpHTTPHandler()} {
		for _, session := range []string{"", newMCPSessionID(), "abc"} {
			for _, c := range []struct {
				name, body string
				header     []string
				code       int
				want       string
			}{
				{"a listing Devin's entry serves", envelope("tools/list", v), []string{"Mcp-Protocol-Version", v, "Mcp-Method", "tools/list"}, http.StatusBadRequest, unsupported("1", v)},
				{"a discovery Devin's entry serves", envelope("server/discover", v), []string{"Mcp-Protocol-Version", v, "Mcp-Method", "server/discover"}, http.StatusBadRequest, unsupported("1", v)},
				{"a ping Devin's entry serves", envelope("ping", v), []string{"Mcp-Protocol-Version", v, "Mcp-Method", "ping", "Last-Event-ID", "1"}, http.StatusBadRequest,
					answer("1", "-32020", "Last-Event-ID is not supported in protocol version 2026-07-28: streams are not resumable, re-issue the request with a new ID")},
				{"both versions", list("1", v), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("1", v)},
				{"a notification in both", `{"jsonrpc":"2.0","method":"notifications/initialized","params":{` + meta(v) + `}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("null", v)},
				{"server/discover", `{"jsonrpc":"2.0","id":"d","method":"server/discover","params":{` + meta(v) + `}}`, []string{"Mcp-Protocol-Version", v, "Mcp-Method", "server/discover"}, http.StatusBadRequest, unsupported(`"d"`, v)},
				{"a later version", list("1", "2027-01-01"), []string{"Mcp-Protocol-Version", "2027-01-01"}, http.StatusBadRequest, unsupported("1", "2027-01-01")},
				{"the header alone", mcpToolsListBody, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("1", "-32602", noMeta)},
				{"a header that sorts after it", mcpToolsListBody, []string{"Mcp-Protocol-Version", "bogus"}, http.StatusBadRequest, answer("1", "-32602", noMeta)},
				{"a notification with the header alone", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("null", "-32602", noMeta)},
				{"an initialize", initialize, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("1", "-32602", noMeta)},
				{"_meta alone", list("1", v), []string{"Mcp-Protocol-Version", ""}, http.StatusBadRequest,
					answer("1", "-32020", "Mcp-Protocol-Version header is required for requests carrying io.modelcontextprotocol/protocolVersion")},
				{"the header and an earlier _meta", list("1", "2025-06-18"), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest,
					answer("1", "-32020", "Mcp-Protocol-Version header 2026-07-28 does not match request io.modelcontextprotocol/protocolVersion 2025-06-18")},
				{"_meta and an earlier header", list("1", v), nil, http.StatusBadRequest,
					answer("1", "-32020", "Mcp-Protocol-Version header 2025-06-18 does not match request io.modelcontextprotocol/protocolVersion 2026-07-28")},
				{"a Last-Event-ID", list("1", v), []string{"Mcp-Protocol-Version", v, "Last-Event-ID", "1"}, http.StatusBadRequest,
					answer("1", "-32020", "Last-Event-ID is not supported in protocol version 2026-07-28: streams are not resumable, re-issue the request with a new ID")},
				{"a client's response", `{"jsonrpc":"2.0","id":5,"result":{"a":1}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("5", "-32600", responses)},
				{"a client's error", `{"jsonrpc":"2.0","id":"x","error":{"code":1,"message":"m"}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer(`"x"`, "-32600", responses)},
				{"a client's empty response", `{"jsonrpc":"2.0","id":5,"result":{}}`, []string{"Mcp-Protocol-Version", v}, http.StatusAccepted, ""},
				{"an id that is an object", list("{}", v), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("null", v)},
				{"an id that is a boolean", list("true", v), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("null", v)},
				{"a fractional id", list("1.50", v), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("1.5", v)},
				{"an exponent id", list("1e3", v), []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("1000", v)},
				{"_meta in the first of two params", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta(v) + `},"params":{}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, unsupported("1", v)},
				{"_meta twice, the version in the first", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta(v) + `,"_meta":{}}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("1", "-32602", noMeta)},
				{"_meta after params that are no object", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":[1],"params":{` + meta(v) + `}}`, []string{"Mcp-Protocol-Version", v}, http.StatusBadRequest, answer("1", "-32602", noMeta)},
				{"a version in markup", list("1", "<x>"), []string{"Mcp-Protocol-Version", "<x>"}, http.StatusBadRequest, unsupported("1", `\u003cx\u003e`)},
			} {
				m := map[string]string{mcpSessionHeader: session}
				for i := 0; i+1 < len(c.header); i += 2 {
					m[c.header[i]] = c.header[i+1]
				}
				rec := postMCP(t, h, c.body, m)
				contentType := "application/json"
				if c.code == http.StatusAccepted {
					contentType = ""
				}
				if rec.Code != c.code || rec.Header().Get("Content-Type") != contentType || rec.Body.String() != c.want || rec.Header().Get(mcpSessionHeader) != "" {
					t.Errorf("%s %s in session %q = %d %s %q (session %q), want mcp-go's %d %s %q and no session", path, c.name, session,
						rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), rec.Header().Get(mcpSessionHeader), c.code, contentType, c.want)
				}
			}
		}
	}
}

// A message the go-sdk cannot read, in a session or as an initialize, answers
// what mcp-go v1.4.0's dispatcher (HandleMessage) answers for Render's server
// before it dispatches the method, and a method bex does not serve answers its
// refusal with the id as mcp-go writes it back (w37/065, replayed on mcp-go
// with render-mcp-server 7466ded's transport options). Each error is HTTP 200
// application/json with mcp-go's newline. Without a session the 404 comes
// first. /mcp/cloud-agents reads each of these as Devin's transport does
// instead (mcpUnreadableMessages, pinned by TestMCPDevinAnswers).
func TestMCPUnreadableMessagesAnswerMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	answer := func(id, code, message string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":` + code + `,"message":"` + message + `"}}` + "\n"
	}
	version, parse, invalidID := "Invalid JSON-RPC version", "Failed to parse message", "Invalid request id"
	notification := "Failed to parse notification"
	initializeParams := `,"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	pinged := `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"
	for path, h := range map[string]http.Handler{"/mcp": srv.mcpHTTPHandler()} {
		for _, c := range []struct {
			name, body, want string
			initialize       bool // the answer carries a new session, as an initialize's does
		}{
			{"another jsonrpc", `{"jsonrpc":"1.0","id":1,"method":"no/such"}`, answer("1", "-32600", version), false},
			{"another jsonrpc on a method bex serves", `{"jsonrpc":"1.0","id":1,"method":"tools/list"}`, answer("1", "-32600", version), false},
			{"no jsonrpc", `{"id":1,"method":"tools/call","params":{"name":"list_workspaces"}}`, answer("1", "-32600", version), false},
			{"a null jsonrpc", `{"jsonrpc":null,"id":"a","method":"ping"}`, answer(`"a"`, "-32600", version), false},
			{"another jsonrpc on a notification", `{"jsonrpc":"1.0","method":"notifications/initialized"}`, answer("null", "-32600", version), false},
			{"another jsonrpc and an object id", `{"jsonrpc":"1.0","id":{},"method":"no/such"}`, answer("{}", "-32600", version), false},
			{"a jsonrpc that is a number", `{"jsonrpc":2,"id":1,"method":"no/such"}`, answer("null", "-32700", parse), false},
			{"a jsonrpc that is an object", `{"jsonrpc":{},"id":1,"method":"tools/list"}`, answer("null", "-32700", parse), false},
			{"an id no float64 holds", `{"jsonrpc":"1.0","id":1` + strings.Repeat("1", 400) + `1e-1,"method":"no/such"}`, answer("null", "-32600", invalidID), false},
			{"an object id", `{"jsonrpc":"2.0","id":{},"method":"no/such"}`, answer("{}", "-32601", "Method no/such not found"), false},
			{"an object id, written back sorted", `{"jsonrpc":"2.0","id":{"b":1,"a":2.50},"method":"no/such"}`, answer(`{"a":2.50,"b":1}`, "-32601", "Method no/such not found"), false},
			{"a boolean id", `{"jsonrpc":"2.0","id":true,"method":"resources/list"}`, answer("true", "-32601", "resources not supported"), false},
			{"an array id", `{"jsonrpc":"2.0","id":[1],"method":"tasks/get","params":"x"}`, answer("[1]", "-32601", "tasks not supported"), false},
			{"an object id on a notification method", `{"jsonrpc":"2.0","id":{},"method":"notifications/initialized"}`, answer("{}", "-32601", "Method notifications/initialized not found"), false},
			{"a fractional id", `{"jsonrpc":"2.0","id":1.50,"method":"no/such"}`, answer("1.5", "-32601", "Method no/such not found"), false},
			{"an exponent id", `{"jsonrpc":"2.0","id":1E3,"method":"no/such"}`, answer("1000", "-32601", "Method no/such not found"), false},
			{"a negative zero id", `{"jsonrpc":"2.0","id":-0.0,"method":"no/such"}`, answer("0", "-32601", "Method no/such not found"), false},
			{"an id past int64", `{"jsonrpc":"2.0","id":1e400,"method":"no/such"}`, answer("1e400", "-32601", "Method no/such not found"), false},
			{"an escaped string id", `{"jsonrpc":"2.0","id":"\u0061<","method":"no/such"}`, answer(`"a\u003c"`, "-32601", "Method no/such not found"), false},
			{"a notification whose params are no object", `{"jsonrpc":"2.0","method":"no/such","params":"x"}`, answer("null", "-32700", notification), false},
			{"a notification bex serves whose params are no object", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":1}`, answer("null", "-32700", notification), false},
			{"a notification whose params hold a number past a float64's range", `{"jsonrpc":"2.0","method":"notifications/initialized","params":{"_meta":{"x":[1e400]}}}`, answer("null", "-32700", notification), false},
			{"a notification whose requestId is past a float64's range", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1e400}}`, "", false},
			{"a notification with null params", `{"jsonrpc":"2.0","method":"no/such","params":null}`, "", false},
			{"a request with a result", `{"jsonrpc":"2.0","id":1,"method":"no/such","result":1}`, "", false},
			{"a request bex serves with a result", `{"jsonrpc":"2.0","id":{},"method":"tools/list","result":{}}`, "", false},
			{"a request with a null result", `{"jsonrpc":"2.0","id":1,"method":"no/such","result":null}`, answer("1", "-32601", "Method no/such not found"), false},
			{"an initialize in another jsonrpc", `{"jsonrpc":"1.0","id":1.50,"method":"initialize"` + initializeParams, answer("1.5", "-32600", version), true},
			{"an initialize whose jsonrpc is a number", `{"jsonrpc":2,"id":1,"method":"initialize"` + initializeParams, answer("null", "-32700", parse), true},
			{"an initialize without an id", `{"jsonrpc":"2.0","method":"initialize"` + initializeParams, "", false},
			{"an initialize without an id whose params are no object", `{"jsonrpc":"2.0","method":"initialize","params":"x"}`, answer("null", "-32700", notification), true},
			{"an initialize with a result", `{"jsonrpc":"2.0","id":1,"method":"initialize","result":1` + initializeParams, "", false},
			// Members mcp-go skips, and each of two it reads (w37/102).
			{"a request with an error that is a number", `{"jsonrpc":"2.0","id":1,"method":"ping","error":1}`, pinged, false},
			{"a request with an error whose code is a string", `{"error":{"code":"x"},"jsonrpc":"2.0","id":1,"method":"ping","params":{}}`, pinged, false},
			{"a request with a member nested past the go-sdk's bound", `{"jsonrpc":"2.0","id":1,"method":"ping","x":` + strings.Repeat("[", 1200) + strings.Repeat("]", 1200) + `}`, pinged, false},
			{"a notification with an error that is a number", `{"jsonrpc":"2.0","method":"notifications/initialized","error":1}`, "", false},
			{"a notification in capitals", `{"JSONRPC":"2.0","METHOD":"notifications/initialized"}`, "", false},
			{"a progress notification with no params", `{"jsonrpc":"2.0","method":"notifications/progress"}`, "", false},
			{"a notification with two params, the first no object", `{"jsonrpc":"2.0","method":"notifications/initialized","params":[1],"params":{}}`, answer("null", "-32700", notification), false},
			{"a notification with two params, the last no object", `{"jsonrpc":"2.0","method":"no/such","params":{},"PARAMS":[1]}`, answer("null", "-32700", notification), false},
			{"a jsonrpc twice, the first a number", `{"jsonrpc":1,"jsonrpc":"2.0","id":1,"method":"ping"}`, answer("null", "-32700", parse), false},
			{"a jsonrpc twice, the last null", `{"jsonrpc":"2.0","jsonrpc":null,"id":1,"method":"ping"}`, pinged, false},
			{"a jsonrpc twice, the last another", `{"jsonrpc":"2.0","jsonrpc":"1.0","id":1,"method":"ping"}`, answer("1", "-32600", version), false},
		} {
			code, contentType := http.StatusOK, "application/json"
			if c.want == "" {
				code, contentType = http.StatusAccepted, ""
			}
			rec := postMCP(t, h, c.body, nil)
			if rec.Code != code || rec.Header().Get("Content-Type") != contentType || rec.Body.String() != c.want {
				t.Errorf("%s %s = %d %s %q, want mcp-go's %d %s %q", path, c.name, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), code, contentType, c.want)
			}
			if issued := rec.Header().Get(mcpSessionHeader); validMCPSessionID(issued) != c.initialize {
				t.Errorf("%s %s issued session %q, want one only with an initialize's JSON answer", path, c.name, issued)
			}
			if strings.Contains(c.body, `"initialize"`) {
				continue
			}
			if rec := postMCP(t, h, c.body, map[string]string{mcpSessionHeader: ""}); rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" {
				t.Errorf("%s %s with no session = %d %q, want mcp-go's 404 first", path, c.name, rec.Code, rec.Body.String())
			}
		}
	}
}

// mcpServedEndpoints are bex's two MCP endpoints, each with a tool it serves.
func mcpServedEndpoints(srv *Server) map[string]struct {
	h    http.Handler
	tool string
} {
	return map[string]struct {
		h    http.Handler
		tool string
	}{
		"/mcp":               {srv.mcpHTTPHandler(), "list_workspaces"},
		cloudAgentsMountPath: {srv.mcpToolsetHTTPHandler(ToolsetCloudAgents), "list_agent_sessions"},
	}
}

// mcpServedMessage is a request for method with id, params as given, or the
// params the method's request needs.
func mcpServedMessage(method, id, tool string) string {
	params := map[string]string{
		"initialize": `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`,
		"ping":       `{}`,
		"tools/list": `{}`,
		"tools/call": `{"name":"` + tool + `","arguments":{}}`,
	}[method]
	return `{"jsonrpc":"2.0","id":` + id + `,"method":"` + method + `","params":` + params + `}`
}

// devinTransportPrefix begins Devin's transport's 400 with code and words,
// id null (readDevinMessage), whose every byte TestMCPDevinAnswers pins.
func devinTransportPrefix(code int64, words string) string {
	return `{"jsonrpc":"2.0","id":null,"error":{"code":` + strconv.FormatInt(code, 10) + `,"message":"` + words
}

// devinTransportRefused reports Devin's transport's 400, its message
// beginning with words: application/json, id null, and no newline.
func devinTransportRefused(rec *httptest.ResponseRecorder, words string) bool {
	code := int64(jsonrpc.CodeInvalidParams)
	if strings.HasPrefix(words, "Parse error") {
		code = jsonrpc.CodeParseError
	}
	return rec.Code == http.StatusBadRequest && rec.Header().Get("Content-Type") == "application/json" &&
		strings.HasPrefix(rec.Body.String(), devinTransportPrefix(code, words)) && strings.HasSuffix(rec.Body.String(), `"}}`)
}

// A request for a method bex serves whose id the go-sdk cannot keep (an
// object, an array, a boolean, a fraction, an integer past int64, a string
// with characters mcp-go's encoder escapes) is served, and answered with the
// id as mark3labs/mcp-go v1.4.0 writes it back for Render's server: an
// object's keys sorted, 1.50 as 1.5, an integer past int64 as sent, < as
// \u003c (w37/m1153, replayed by TestMCPServedMethodsReplayMCPGo). The go-sdk
// refused the first three with its 400 "malformed payload", and answered 1
// for 1.5 and 9223372036854775807 for an integer past int64. An id it keeps
// is answered as before, on an event stream too. On /mcp/cloud-agents an id
// that is neither an integer nor a string makes the message a notification,
// as Devin's transport reads it (w37/m1154), and the rest are written back as
// Devin's server writes them, <, & and U+2028 as they are, on its event
// stream (w37/087).
func TestMCPServedIDsAreMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	for path, e := range mcpServedEndpoints(srv) {
		for _, method := range mcpRequestMethods {
			for id, want := range map[string]string{
				`{}`: `{}`, `{"b":1,"a":2.50}`: `{"a":2.50,"b":1}`, `[1]`: `[1]`, `[]`: `[]`, `true`: `true`, `false`: `false`,
				`1.5`: `1.5`, `1.50`: `1.5`, `-2.25`: `-2.25`, `12345678901234567890123`: `12345678901234567890123`, `1e400`: `1e400`,
				`"a<&>"`: `"a\u003c\u0026\u003e"`, `"\u2028"`: `"\u2028"`,
				`7`: `7`, `"a"`: `"a"`, `"\u0061"`: `"a"`, `9223372036854775807`: `9223372036854775807`, `1e3`: `1000`, `-0`: `0`, `1.0`: `1`,
			} {
				rec := postMCP(t, e.h, mcpServedMessage(method, id, e.tool), nil)
				body := rec.Body.String()
				// Devin's transport reads a message whose id is neither an
				// integer nor a string as a notification (w37/m1154).
				if path == cloudAgentsMountPath && !strings.HasPrefix(id, `"`) && strings.ContainsAny(id, "{}[]tf.e") {
					if rec.Code != http.StatusAccepted || rec.Header().Get("Content-Type") != "application/json" || body != "" {
						t.Errorf("%s %s with id %s = %d %s %.160q, want Devin's 202", path, method, id, rec.Code, rec.Header().Get("Content-Type"), body)
					}
					continue
				}
				if path == cloudAgentsMountPath {
					// Devin's server writes a string as it is (w37/087).
					want = cmp.Or(map[string]string{`"a<&>"`: `"a<&>"`, `"\u2028"`: "\"\u2028\""}[id], want)
				}
				if got := mcpAnswered(path, rec); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":`+want+`,"result":`) || !strings.HasSuffix(got, "}") {
					t.Errorf("%s %s with id %s = %d %s %.160q, want 200 with id %s", path, method, id, rec.Code, rec.Header().Get("Content-Type"), body, want)
				}
			}
		}
	}
	// An event stream carries mcp-go's id in its answer, and its progress
	// notification, which names no request, as it was.
	h := mcpStreamableHandler(sync.OnceValue(progressServer), mcpEndpoint{path: "/mcp"})
	for id, want := range map[string]string{`{"x":[1.50]}`: `{"x":[1.50]}`, `1.5`: `1.5`, `"<"`: `"\u003c"`, `7`: `7`} {
		rec := postMCP(t, h, `{"jsonrpc":"2.0","id":`+id+`,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":"p1"}}}`, nil)
		wantBody := "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{\"progressToken\":\"p1\",\"message\":\"step\",\"progress\":1}}\n\n" +
			"event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":" + want + ",\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"done\"}]}}\n\n"
		if rec.Header().Get("Content-Type") != "text/event-stream" || rec.Body.String() != wantBody {
			t.Errorf("a call with progress and id %s = %s %q, want mcp-go's stream %q", id, rec.Header().Get("Content-Type"), rec.Body.String(), wantBody)
		}
	}
}

// A request for a method bex serves whose message mcp-go v1.4.0's request
// type cannot hold answers as its dispatcher answers it for Render's server:
// HTTP 200, -32600 "unparsable <method> request: <encoding/json's words>",
// in the words of the Go 1.27 Render builds with, with the id as mcp-go
// writes it back and, for an initialize, the session it opens (w37/m1153).
// The go-sdk answered -32602 "handling '<method>': invalid params: …", or code
// 0. A params object mcp-go reads is served as before.
//
// /mcp/cloud-agents reads every request as Devin's MCP server does instead,
// and answers its refusals (w37/083, w37/085, w37/m1154): each of
// devinCallParams as Devin answered it live, params that are no object with
// its transport's 400, and the rest with its request models' refusal, on its
// event stream (w37/087).
func TestMCPUnparsableParamsAnswerMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	unparsable := func(method, id, words string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32600,"message":"unparsable ` + method + ` request: json: cannot unmarshal ` + words + `"}}`
	}
	devin := func(id, answer string) string {
		switch answer {
		case "refused":
			return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32602,"message":"Invalid request parameters","data":""}}`
		case "requestState":
			return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32602,"message":"Invalid or expired requestState","data":{"reason":"invalid_request_state"}}}`
		}
		return `{"jsonrpc":"2.0","id":` + id + `,"result":{"content":[{"type":"text","text":"Unknown tool: '` + answer + `'"}],"isError":true}}`
	}
	types := map[string]string{"initialize": "Go struct field InitializeRequest.params of type mcp.InitializeParams", "ping": "Go struct field PingRequest.params of type mcp.RequestParams",
		"tools/list": "Go struct field ListToolsRequest.params of type mcp.PaginatedParams", "tools/call": "Go value of type mcp.params"}
	for path, e := range mcpServedEndpoints(srv) {
		// devin is the answer on /mcp/cloud-agents to a tools/call row.
		type row struct{ method, params, id, words, devin string }
		var rows []row
		for method, into := range types {
			for params, kind := range map[string]string{`[1]`: "array", `[]`: "array", `"x"`: "string", `1`: "number", `true`: "bool"} {
				rows = append(rows, row{method, params, "1", kind + " into " + into, "refused"})
			}
			if method != "initialize" {
				rows = append(rows, row{method, `{"_meta":"x"}`, "1", "string into Go value of type map[string]interface {}", "refused"})
			}
		}
		rows = append(rows,
			row{"tools/call", `{"name":1}`, `1.50`, "number into Go struct field params.name of type string", "202"},
			row{"tools/call", `{"NAME":true}`, `{}`, "bool into Go struct field params.NAME of type string", "202"},
			row{"tools/call", `{"name":1,"_meta":"x"}`, "1", "number into Go struct field params.name of type string", "refused"},
			row{"tools/call", `{"_meta":"x","name":1}`, "1", "string into Go value of type map[string]interface {}", "refused"},
			row{"tools/call", `{"name":"x","task":1}`, "1", "number into Go struct field params.task of type mcp.TaskParams", "refused"},
			row{"tools/call", `{"name":"x","task":{"ttl":1.5}}`, "1", "number 1.5 into Go struct field params.task.ttl of type int64", "refused"},
			row{"tools/call", `{"name":"x","task":{"ttl":"1"}}`, "1", "string into Go struct field params.task.ttl of type int64", "x"},
			row{"tools/call", `{"name":"x","inputResponses":[]}`, "1", "array into Go struct field params.inputResponses of type mcp.InputResponses", "refused"},
			row{"tools/call", `{"name":"x","requestState":{}}`, "1", "object into Go struct field params.requestState of type string", "requestState"},
			// A number past a float64's range, wherever mcp-go reads an any (w37/097).
			row{"tools/call", `{"name":"x","arguments":{"a":1e400}}`, "1", "number 1e400 into Go struct field .a of type float64", "x"},
			row{"tools/call", `{"name":"x","arguments":{"a":{"b/c":[0,-1E400]}}}`, "1", "number -1E400 into .a.b~1c.1 of type float64", "x"},
			row{"tools/call", `{"name":"x","arguments":{"a":{"":1e400}}}`, "1", "number 1e400 into Go struct field .a. of type float64", "x"},
			row{"tools/call", `{"name":"x","arguments":{"a":1e400,"a":1}}`, "1", "number 1e400 into Go struct field .a of type float64", "x"},
			row{"tools/call", `{"name":"x","arguments":{"a":1` + strings.Repeat("0", 309) + `}}`, "1", "number 1" + strings.Repeat("0", 309) + " into Go struct field .a of type float64", "x"},
			row{"tools/call", `{"name":"x","arguments":1e400}`, "1", "number 1e400 into Go value of type float64", "refused"},
			row{"tools/call", `{"name":"` + e.tool + `","arguments":{"a":1e400},"_meta":{"progressToken":1e401}}`, "1", "number 1e401 into Go struct field .progressToken of type float64", "refused"},
			row{"tools/call", `{"arguments":{"a":1e400},"name":1}`, "1", "number into Go struct field params.name of type string", "refused"},
			row{"ping", `{"_meta":{"progressToken":1e400}}`, "1", "number 1e400 into Go struct field .progressToken of type float64", "refused"},
			row{"initialize", `{"capabilities":{"experimental":{"x":1e400}}}`, "1", "number 1e400 into Go struct field InitializeRequest.params.capabilities.experimental.x of type float64", "refused"},
			row{"tools/list", `{"cursor":1}`, `"<"`, "number into Go struct field ListToolsRequest.params.cursor of type mcp.Cursor", "refused"},
			row{"tools/list", `{"CURSOR":1,"cursor":"x"}`, "1", "number into Go struct field ListToolsRequest.params.CURSOR of type mcp.Cursor", "listed"},
			row{"initialize", `{"protocolVersion":1}`, "1", "number into Go struct field InitializeRequest.params.protocolVersion of type string", "refused"},
			row{"initialize", `{"CAPABILITIES":[]}`, "1", "array into Go struct field InitializeRequest.params.CAPABILITIES of type mcp.ClientCapabilities", "refused"},
			row{"initialize", `{"capabilities":{"roots":1}}`, "1", `number into Go struct field InitializeRequest.params.capabilities.roots of type struct { ListChanged bool \"json:\\\"listChanged,omitempty\\\"\" }`, "refused"},
			row{"initialize", `{"capabilities":{"tasks":{"requests":{"tools":{"call":1}}}}}`, "1", "number into Go struct field InitializeRequest.params.capabilities.tasks.requests.tools.call of type struct {}", "refused"},
			row{"initialize", `{"capabilities":{"experimental":[]}}`, "1", "array into Go struct field InitializeRequest.params.capabilities.experimental of type map[string]interface {}", "refused"},
			row{"initialize", `{"clientInfo":{"icons":[1]}}`, "1", "number into InitializeRequest.params.clientInfo.icons.0 of type mcp.Icon", "refused"},
			row{"initialize", `{"clientInfo":{"icons":[{"sizes":[1]}]}}`, "1", "number into InitializeRequest.params.clientInfo.icons.0.sizes.0 of type string", "refused"},
			row{"initialize", `{"clientInfo":{"name":1},"protocolVersion":[]}`, "1", "number into Go struct field InitializeRequest.params.clientInfo.name of type string", "refused"},
		)
		for _, c := range rows {
			body := `{"jsonrpc":"2.0","id":` + c.id + `,"method":"` + c.method + `","params":` + c.params + `}`
			id := map[string]string{"1": "1", `1.50`: "1.5", `{}`: "{}", `"<"`: `"\u003c"`}[c.id]
			rec := postMCP(t, e.h, body, nil)
			got, want, session := mcpAnswered(path, rec), unparsable(c.method, id, c.words), c.method == "initialize"
			if path == cloudAgentsMountPath {
				// Devin's transport refuses params that are no object, and its
				// request models the rest; a refused initialize opens no
				// session (w37/m1154).
				session = false
				switch {
				case c.params[0] != '{':
					if !devinTransportRefused(rec, "Validation error: 4 validation errors for "+devinUnionTitle+"\\nJSONRPCRequest.params\\n") {
						t.Errorf("%s %s = %d %q, want Devin's transport's 400", path, body, rec.Code, rec.Body.String())
					}
					got, want = "", ""
				case c.devin == "202":
					// An id that is neither an integer nor a string makes it a
					// notification.
					if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
						t.Errorf("%s %s = %d %q, want Devin's 202", path, body, rec.Code, rec.Body.String())
					}
					got, want = "", ""
				case c.devin == "listed":
					if !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":`+id+`,"result":{"tools":[{`) {
						t.Errorf("%s %s = %.200q, want every tool listed", path, body, rec.Body.String())
					}
					got, want = "", ""
				default:
					// Devin's server writes < as it is (w37/087).
					want = devin(strings.ReplaceAll(id, `\u003c`, "<"), c.devin)
				}
			}
			if got != want {
				t.Errorf("%s %s = %d %s %q, want %q", path, body, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), want)
			}
			if issued := rec.Header().Get(mcpSessionHeader); validMCPSessionID(issued) != session {
				t.Errorf("%s %s issued session %q, want one only for an initialize mcp-go serves", path, body, issued)
			}
		}
		// What mcp-go reads is served: a call of the tool, whatever its
		// arguments, the tool answering them. /mcp/cloud-agents refuses
		// arguments that are no object and a requestState, as Devin does.
		for _, params := range []string{`{"name":"` + e.tool + `","arguments":"x"}`, `{"name":"` + e.tool + `","task":{"ttl":5},"requestState":"s","inputResponses":{"a":1}}`,
			`{"name":"` + e.tool + `","_meta":null,"x":[]}`, `{"name":"` + e.tool + `","arguments":{"a":1e400},"arguments":{},"x":1e400}`} {
			rec := postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+params+`}`, nil)
			want := `{"jsonrpc":"2.0","id":1,"result":{"content":`
			if path == cloudAgentsMountPath && strings.Contains(params, `"arguments":"x"`) {
				want = devin("1", "refused")
			} else if path == cloudAgentsMountPath && strings.Contains(params, `"requestState":"s"`) {
				want = devin("1", "requestState")
			}
			if !strings.HasPrefix(mcpAnswered(path, rec), want) {
				t.Errorf("%s tools/call %s = %d %.200q, want %q", path, params, rec.Code, rec.Body.String(), want)
			}
		}
	}
	h := mcpServedEndpoints(srv)[cloudAgentsMountPath].h
	for answer, rows := range devinCallParams {
		for _, params := range rows {
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`
			if params != "" {
				body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + params + `}`
			}
			want := devin("1", answer)
			if rec := postMCP(t, h, body, nil); mcpAnswered(cloudAgentsMountPath, rec) != want {
				t.Errorf("%s %s = %d %s %q, want Devin's %q", cloudAgentsMountPath, body, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), want)
			}
		}
	}
}

// A request nested past the go-sdk's bound of 1,000 is served as mcp-go
// v1.4.0 serves it for Render's server, up to encoding/json's own 10,000
// (w37/103, replayed by TestMCPServedMethodsReplayMCPGo): the answer is the one
// the same request gets with a shallow value there. The go-sdk's 400 in plain
// text read as a broken transport. One nested past 10,000 answers mcp-go's
// parse error, and a number past a float64's range is refused however deep.
func TestMCPNestedParamsAnswerMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpHTTPHandler()
	message := func(method, params string) string {
		return `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
	}
	for _, c := range []struct {
		body  string // % is the value
		level int    // how deep the message nests it
		want  string // how the answer begins
	}{
		{message("ping", `{"_meta":{"x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"result":{}}`},
		{message("tools/list", `{"_meta":{"x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{`},
		{message("tools/call", `{"name":"list_workspaces","arguments":%}`), 2, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"[]"}]}}`},
		{message("tools/call", `{"name":"list_workspaces","arguments":{"x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"[]"}]}}`},
		{message("tools/call", `{"name":"get_service","arguments":{"x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"required argument \"serviceId\" not found"}],"isError":true}}`},
		{message("tools/call", `{"name":"no_such","arguments":{"x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"tool 'no_such' not found: tool not found"}}`},
		{message("initialize", `{"protocolVersion":"2025-06-18","capabilities":{"experimental":{"x":%}},"clientInfo":{"name":"t","version":"0"}}`), 4, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18",`},
		{message("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0","x":%}}`), 3, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18",`},
	} {
		post := func(value string) *httptest.ResponseRecorder {
			return postMCP(t, h, strings.Replace(c.body, "%", value, 1), nil)
		}
		nested := func(depth int, core string) string {
			return strings.Repeat("[", depth-c.level) + core + strings.Repeat("]", depth-c.level)
		}
		want := mcpAnswered("/mcp", post(`[]`))
		if !strings.HasPrefix(want, c.want) {
			t.Fatalf("%s with [] = %.300q, want %q", c.body, want, c.want)
		}
		for _, depth := range []int{1000, 1001, 10000} {
			if rec := post(nested(depth, "")); rec.Code != http.StatusOK || mcpAnswered("/mcp", rec) != want {
				t.Errorf("%s nested %d deep = %d %.300q, want the answer with [], %.300q", c.body, depth, rec.Code, rec.Body.String(), want)
			}
		}
		parse := `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"request body is not valid json"}}`
		if rec := post(nested(10001, "")); rec.Code != http.StatusBadRequest || mcpAnswered("/mcp", rec) != parse {
			t.Errorf("%s nested 10001 deep = %d %.300q, want %q", c.body, rec.Code, rec.Body.String(), parse)
		}
	}
	past := message("tools/call", `{"name":"list_workspaces","arguments":`+strings.Repeat(`{"a":`, 1200)+"1e400"+strings.Repeat("}", 1200)+`}`)
	refusal := `{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"unparsable tools/call request: json: cannot unmarshal number 1e400 into Go struct field ` +
		strings.Repeat(".a", 1200) + ` of type float64"}}`
	if rec := postMCP(t, h, past, nil); mcpAnswered("/mcp", rec) != refusal {
		t.Errorf("1e400 nested 1202 deep = %d %.300q, want %.300q", rec.Code, rec.Body.String(), refusal)
	}
}

// Past the go-sdk's bound a value reaches a tool as null, which an input that
// takes any JSON object would keep in place of what was sent. So a call of a
// tool with one is refused, with its id and before the tool runs, when its
// arguments nest that deep, and mcpJSONInputs names every such input /mcp
// lists.
func TestMCPJSONInputsAreRefusedPastTheDepthBound(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpHTTPHandler()
	var listing struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema map[string]any
			}
		}
	}
	if err := json.Unmarshal([]byte(mcpAnswered("/mcp", postMCP(t, h, mcpToolsListBody, nil))), &listing); err != nil || len(listing.Result.Tools) == 0 {
		t.Fatalf("tools/list: %v", err)
	}
	var listed, declared []string
	for _, tool := range listing.Result.Tools {
		_, objects := listedInputs(t, tool.Name, nil, tool.InputSchema)
		for _, in := range objects {
			if len(in.path) > 0 {
				listed = append(listed, in.String())
			}
		}
	}
	for tool, paths := range mcpJSONInputs {
		for _, path := range paths {
			declared = append(declared, listedInput{tool: tool, path: path}.String())
			call := func(depth int) string {
				levels := depth - 3 - len(path) // the message, its params and arguments, and the members to the input
				value := `{"const":` + strings.Repeat("[", levels) + strings.Repeat("]", levels) + `}`
				for _, name := range slices.Backward(path) {
					value = `{"` + name + `":` + value + `}`
				}
				return mcpAnswered("/mcp", postMCP(t, h, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+value+`}}`, nil))
			}
			if got := call(mcpGoSDKMaxDepth); !strings.HasPrefix(got, `{"jsonrpc":"2.0","id":7,"result":{`) {
				t.Errorf("%s nested %d deep = %.300q, want the tool's answer", tool, mcpGoSDKMaxDepth, got)
			}
			want := `{"jsonrpc":"2.0","id":7,"error":{"code":-32600,"message":"unparsable tools/call request: json: exceeded maximum nesting depth of 1000"}}`
			if got := call(mcpGoSDKMaxDepth + 1); got != want {
				t.Errorf("%s nested %d deep = %.300q, want %q", tool, mcpGoSDKMaxDepth+1, got, want)
			}
		}
	}
	slices.Sort(listed)
	slices.Sort(declared)
	if !slices.Equal(listed, declared) {
		t.Errorf("the inputs on /mcp that take any JSON are %v, mcpJSONInputs names %v", listed, declared)
	}
}

func TestMCPWithinDepth(t *testing.T) {
	for _, c := range []struct {
		raw   string
		depth int
		want  string
	}{
		{`1`, 0, `1`},
		{`[]`, 1, `[]`},
		{`[]`, 0, `null`},
		{`[[]]`, 1, `[null]`},
		{`{"a":[1,{"b":2}],"c":{"d":[3]},"e":4}`, 2, `{"a":[1,null],"c":{"d":null},"e":4}`},
		{`{"a":[1,{"b":2}],"c":{"d":[3]},"e":4}`, 1, `{"a":null,"c":null,"e":4}`},
		{`{"a":[1,{"b":2}]}`, 3, `{"a":[1,{"b":2}]}`},
		{`["[{",["]\"]\\",[5]],"}]"]`, 2, `["[{",["]\"]\\",null],"}]"]`},
		{`{"[\\":[["\\\"["]],"\"]":[ [ ] , 6 ]}`, 2, `{"[\\":[null],"\"]":[ null , 6 ]}`},
	} {
		got, past := mcpWithinDepth(json.RawMessage(c.raw), c.depth)
		if string(got) != c.want || past != (c.want != c.raw) {
			t.Errorf("mcpWithinDepth(%s, %d) = %s, %t, want %s", c.raw, c.depth, got, past, c.want)
		}
	}
}

// devinCallParams are tools/call params, "" for none, by Devin's MCP server's
// answer to each, read live on mcp.deepwiki.com (the server mcp.devin.ai
// runs) with no token on 2026-12-29 (w37/085): refused as params its request
// model does not hold, refused for their requestState, or read as a call of
// the tool named, which it does not serve. Python's json keeps the last of
// two members with one name; pydantic reads a member by its exact name,
// ignores the rest, and reads an integer in lax mode.
var devinCallParams = map[string][]string{
	"refused": {"", `null`, `{}`, `{"name":null}`, `{"name":1}`, `{"name":1.5}`, `{"name":true}`, `{"name":[]}`, `{"name":{}}`,
		`{"Name":"no_such"}`, `{"NAME":"list_agent_sessions"}`, `{"name":"no_such","name":1}`,
		`{"name":"no_such","arguments":"x"}`, `{"name":"no_such","arguments":{},"arguments":"x"}`,
		`{"name":"no_such","_meta":1}`, `{"name":"no_such","_meta":"x"}`, `{"name":"no_such","_meta":[]}`, `{"name":"no_such","_meta":true}`,
		`{"name":"no_such","_meta":{"a":1},"_meta":"x"}`, `{"name":"no_such","_meta":{"progressToken":1.5}}`, `{"name":"no_such","_meta":{"progressToken":{"a":1}}}`,
		`{"name":"no_such","_meta":{"progressToken":[]}}`, `{"name":"no_such","_meta":{"progressToken":null}}`, `{"name":"no_such","_meta":{"progressToken":1e20}}`,
		`{"name":"no_such","_meta":{"progressToken":1E20}}`, `{"name":"no_such","_meta":{"progressToken":5E-1}}`, `{"name":"no_such","task":{"ttl":1E20}}`,
		`{"name":"no_such","_meta":{"progressToken":"p","progressToken":null}}`,
		`{"name":"no_such","task":1}`, `{"name":"no_such","task":"x"}`, `{"name":"no_such","task":[]}`, `{"name":"no_such","task":true}`,
		`{"name":"no_such","task":{"ttl":1.5}}`, `{"name":"no_such","task":{"ttl":"x"}}`, `{"name":"no_such","task":{"ttl":[]}}`, `{"name":"no_such","task":{"ttl":{}}}`,
		`{"name":"no_such","task":{"ttl":1e400}}`, `{"name":"no_such","task":{"ttl":1e20}}`, `{"name":"no_such","task":{"ttl":1e300}}`, `{"name":"no_such","task":{"ttl":5e-1}}`,
		`{"name":"no_such","task":{"ttl":9223372036854775807.0}}`, `{"name":"no_such","task":{"ttl":-9223372036854775808.0}}`,
		`{"name":"no_such","task":{"ttl":"1e3"}}`, `{"name":"no_such","task":{"ttl":""}}`, `{"name":"no_such","task":{"ttl":"5."}}`, `{"name":"no_such","task":{"ttl":".0"}}`,
		`{"name":"no_such","task":{"ttl":"5.1"}}`, `{"name":"no_such","task":{"ttl":"\u0665"}}`, `{"name":"no_such","task":{"ttl":"0x10"}}`, `{"name":"no_such","task":{"ttl":"1__0"}}`,
		`{"name":"no_such","task":{"ttl":"_1"}}`, `{"name":"no_such","task":{"ttl":"1_"}}`, `{"name":"no_such","task":{"ttl":"5.0_0"}}`, `{"name":"no_such","task":{"ttl":"+-5"}}`,
		`{"name":"no_such","task":{"ttl":"+_5"}}`, `{"name":"no_such","task":{"ttl":"5.0.0"}}`, `{"name":"no_such","task":{"ttl":"-"}}`, `{"name":"no_such","task":{"ttl":"5_.0"}}`,
		`{"name":"no_such","inputResponses":1}`, `{"name":"no_such","inputResponses":[]}`, `{"name":"no_such","inputResponses":{"a":1}}`,
		`{"name":"no_such","inputResponses":{"a":null}}`, `{"name":"no_such","inputResponses":{"a":[]}}`, `{"name":"no_such","inputResponses":{"a":"x"}}`},
	"requestState": {`{"name":"no_such","requestState":1}`, `{"name":"no_such","requestState":{}}`, `{"name":"no_such","requestState":"s"}`,
		`{"name":"no_such","requestState":""}`, `{"name":1,"requestState":"s"}`, `{"requestState":"s"}`, `{"name":"no_such","arguments":"x","requestState":"s"}`,
		`{"name":"no_such","_meta":1,"requestState":"s"}`, `{"name":"no_such","inputResponses":1,"requestState":"s"}`},
	"":      {`{"name":""}`},
	"other": {`{"name":"no_such","name":"other"}`},
	"no_such": {`{"name":"no_such"}`, `{"name":"no_such","x":1}`, `{"name":"no_such","NAME":"list_agent_sessions"}`, `{"NAME":"list_agent_sessions","name":"no_such"}`,
		`{"name":1,"name":"no_such"}`, `{"name":"no_such","arguments":null}`, `{"name":"no_such","arguments":{"NAME":"x"}}`, `{"name":"no_such","ARGUMENTS":"x"}`,
		`{"name":"no_such","arguments":"x","arguments":{}}`, `{"name":"no_such","_meta":null}`, `{"name":"no_such","_meta":{}}`, `{"name":"no_such","_META":1}`,
		`{"name":"no_such","_meta":"x","_meta":{}}`, `{"name":"no_such","_meta":{"progressToken":"p"},"_meta":null}`, `{"name":"no_such","_meta":{"progressToken":"p"}}`,
		`{"name":"no_such","_meta":{"progressToken":""}}`, `{"name":"no_such","_meta":{"progressToken":7}}`, `{"name":"no_such","_meta":{"progressToken":-1}}`,
		`{"name":"no_such","_meta":{"progressToken":1.0}}`, `{"name":"no_such","_meta":{"progressToken":1e3}}`, `{"name":"no_such","_meta":{"progressToken":true}}`,
		`{"name":"no_such","_meta":{"progressToken":false}}`, `{"name":"no_such","_meta":{"progressToken":99999999999999999999999}}`,
		`{"name":"no_such","_meta":{"PROGRESSTOKEN":"p"}}`, `{"name":"no_such","task":null}`, `{"name":"no_such","task":{}}`, `{"name":"no_such","task":{"x":1}}`,
		`{"name":"no_such","task":{"ttl":null}}`, `{"name":"no_such","task":{"ttl":5}}`, `{"name":"no_such","task":{"ttl":-1}}`, `{"name":"no_such","task":{"ttl":-0}}`,
		`{"name":"no_such","task":{"ttl":1.0}}`, `{"name":"no_such","task":{"ttl":1e3}}`, `{"name":"no_such","task":{"ttl":1E3}}`, `{"name":"no_such","task":{"ttl":0.5e1}}`,
		`{"name":"no_such","task":{"ttl":1.0000000000000001}}`, `{"name":"no_such","task":{"ttl":9.2e18}}`, `{"name":"no_such","task":{"ttl":9223372036854775808}}`,
		`{"name":"no_such","task":{"ttl":99999999999999999999999}}`, `{"name":"no_such","task":{"ttl":true}}`, `{"name":"no_such","task":{"ttl":false}}`,
		`{"name":"no_such","task":{"ttl":"5"}}`, `{"name":"no_such","task":{"ttl":" 5 "}}`, `{"name":"no_such","task":{"ttl":"\t5\n"}}`,
		`{"name":"no_such","task":{"ttl":"\u00a05"}}`, `{"name":"no_such","task":{"ttl":"+5"}}`, `{"name":"no_such","task":{"ttl":"-5"}}`,
		`{"name":"no_such","task":{"ttl":"05"}}`, `{"name":"no_such","task":{"ttl":"1_000"}}`, `{"name":"no_such","task":{"ttl":"0_0"}}`,
		`{"name":"no_such","task":{"ttl":"5.0"}}`, `{"name":"no_such","task":{"ttl":"5.00"}}`, `{"name":"no_such","task":{"ttl":"-0.0"}}`,
		`{"name":"no_such","task":{"ttl":"1_0.0"}}`, `{"name":"no_such","task":{"ttl":"99999999999999999999999"}}`, `{"name":"no_such","inputResponses":null}`,
		`{"name":"no_such","inputResponses":{}}`, `{"name":"no_such","inputResponses":{"a":{"action":"accept"}}}`, `{"name":"no_such","inputResponses":{"a":{"roots":[]}}}`,
		`{"name":"no_such","requestState":null}`},
}

// echoServer has one tool, echo, that answers the arguments it was called
// with, as they were sent.
func echoServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "0"}, &mcp.ServerOptions{SupportedProtocolVersions: mcpProtocolVersions})
	srv.AddTool(&mcp.Tool{Name: "echo", InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(req.Params.Arguments)}}}, nil
	})
	return srv
}

// A request for a method bex serves whose keys are spelled in another case,
// at the top or in params, or twice, is served as mcp-go v1.4.0's
// encoding/json reads it for Render's server: a member matches its field in
// any case, its exact name first, and the last of two wins (w37/m1153). The
// go-sdk read keys case-sensitively, so it refused the first with its 400
// "invalid message version tag" and called no tool for the second. A tool's
// arguments keep their own names, as render-mcp-server's tools read them by
// their exact names. An initialize that names no protocol version is answered
// in 2025-03-26, as mcp-go assumes, where the go-sdk answered its latest or
// refused missing params. /mcp/cloud-agents reads every message as Devin's
// MCP server does instead, each member by its exact name and the last of two
// (w37/085, w37/m1154).
func TestMCPKeysInAnotherCaseAreReadAsMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	for path, e := range mcpServedEndpoints(srv) {
		// The tool mcp-go reads is refused in mcp-go's words on /mcp and in
		// Devin's on /mcp/cloud-agents (w37/082).
		refused := func(id, name string) string {
			if path == cloudAgentsMountPath {
				return `{"jsonrpc":"2.0","id":` + id + `,"result":{"content":[{"type":"text","text":"Unknown tool: '` + name + `'"}],"isError":true}}`
			}
			return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32602,"message":"tool '` + name + `' not found: tool not found"}}`
		}
		// /mcp/cloud-agents reads a call's params as Devin's server does, by
		// their exact names and the last of two (w37/085).
		called := func(id string) string {
			if path == cloudAgentsMountPath {
				return refused(id, "no_such")
			}
			return `{"jsonrpc":"2.0","id":` + id + `,"result":{"content":`
		}
		noParams := func(id string) string {
			if path == cloudAgentsMountPath {
				return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32602,"message":"Invalid request parameters","data":""}}`
			}
			return refused(id, "")
		}
		inCapitals := `{"jsonrpc":"2.0","id":2,"result":{"content":`
		if path == cloudAgentsMountPath {
			inCapitals = noParams("2")
		}
		// devin is what /mcp/cloud-agents answers instead, as Devin's transport
		// and request models read the message (w37/m1154): "400" for its
		// transport's refusal.
		for _, c := range []struct{ name, body, want, devin string }{
			{"keys in capitals", `{"JSONRPC":"2.0","ID":1,"METHOD":"tools/list","PARAMS":{}}`, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{`, "400"},
			{"a ping in capitals", `{"Jsonrpc":"2.0","Id":"p","Method":"ping"}`, `{"jsonrpc":"2.0","id":"p","result":{}}`, "400"},
			{"a call in capitals", `{"jsonrpc":"2.0","id":2,"method":"tools/call","Params":{"NAME":"` + e.tool + `","ARGUMENTS":{}}}`, inCapitals, ""},
			{"a name twice, the last in capitals", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"no_such","NAME":"` + e.tool + `"}}`, called("3"), ""},
			{"a name twice, the last exact", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"NAME":"` + e.tool + `","name":"no_such"}}`, refused("4", "no_such"), ""},
			{"params twice", `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"no_such"},"PARAMS":{"name":"` + e.tool + `"}}`, called("5"), ""},
			{"a method twice", `{"jsonrpc":"2.0","id":6,"method":"tools/list","METHOD":"ping"}`, `{"jsonrpc":"2.0","id":6,"result":{}}`, `{"jsonrpc":"2.0","id":6,"result":{"tools":[{`},
			{"no call params", `{"jsonrpc":"2.0","id":7,"method":"tools/call"}`, noParams("7"), ""},
			{"a version in capitals", `{"jsonrpc":"2.0","id":8,"method":"initialize","params":{"PROTOCOLVERSION":"2024-11-05"}}`, `{"jsonrpc":"2.0","id":8,"result":{"protocolVersion":"2024-11-05",`, noParams("8")},
			{"no version", `{"jsonrpc":"2.0","id":9,"method":"initialize","params":{"capabilities":{}}}`, `{"jsonrpc":"2.0","id":9,"result":{"protocolVersion":"2025-03-26",`, noParams("9")},
			{"no params", `{"jsonrpc":"2.0","id":10,"method":"initialize"}`, `{"jsonrpc":"2.0","id":10,"result":{"protocolVersion":"2025-03-26",`, noParams("10")},
			{"an initialize _meta mcp-go does not read", `{"jsonrpc":"2.0","id":11,"method":"initialize","params":{"_meta":1,"protocolVersion":"2025-06-18"}}`, `{"jsonrpc":"2.0","id":11,"result":{"protocolVersion":"2025-06-18",`, noParams("11")},
			{"a version twice, the last in capitals", `{"jsonrpc":"2.0","id":12,"method":"initialize","params":{"protocolVersion":"2024-11-05","PROTOCOLVERSION":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`,
				`{"jsonrpc":"2.0","id":12,"result":{"protocolVersion":"2025-03-26",`, `{"jsonrpc":"2.0","id":12,"result":{"protocolVersion":"2024-11-05",`},
		} {
			rec := postMCP(t, e.h, c.body, nil)
			got := mcpAnswered(path, rec)
			switch {
			case path == cloudAgentsMountPath && c.devin == "400":
				if !devinTransportRefused(rec, "Validation error: ") {
					t.Errorf("%s %s = %d %.200q, want Devin's transport's 400", path, c.name, rec.Code, rec.Body.String())
				}
			case path == cloudAgentsMountPath && c.devin != "":
				if !strings.HasPrefix(got, c.devin) || !strings.HasSuffix(got, "}") {
					t.Errorf("%s %s = %d %.200q, want Devin's reading's %q…", path, c.name, rec.Code, rec.Body.String(), c.devin)
				}
			case !strings.HasPrefix(got, c.want) || !strings.HasSuffix(got, "}"):
				t.Errorf("%s %s = %d %.200q, want %q…", path, c.name, rec.Code, rec.Body.String(), c.want)
			}
		}
	}
	h := mcpStreamableHandler(sync.OnceValue(echoServer), mcpEndpoint{path: "/mcp"})
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"echo","ARGUMENTS":{"Key":"v","key":"w","NAME":1}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"x":1},"ARGUMENTS":{"Key":"v","key":"w","NAME":1}}}`,
	} {
		want := `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"Key\":\"v\",\"key\":\"w\",\"NAME\":1}"}]}}` + "\n"
		if rec := postMCP(t, h, body, nil); rec.Body.String() != want {
			t.Errorf("%s = %q, want the arguments as sent %q", body, rec.Body.String(), want)
		}
	}
}

// Every JSON answer to a method bex serves is written as mcp-go v1.4.0's
// json.Encoder writes it for Render's server (server/streamable_http.go): it
// ends with a newline, escapes <, > and &, an initialize's result names its
// members in mcp-go's order, and tools/list's result carries tools alone, with
// no ttlMs or cacheScope, which mcp-go adds only in 2026-07-28, plain and
// compressed, from any cursor (w37/m1153). A call that asks for progress is
// answered as JSON when no notification comes first, and as mcp-go's event
// stream when one does (TestMCPProgressCallKeepsEventStream).
//
// /mcp/cloud-agents answers each on Devin's event stream instead, one event
// with the same message in Devin's bytes, never compressed, as an event
// stream is not (w37/087).
func TestMCPServedAnswersAreMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	for path, e := range mcpServedEndpoints(srv) {
		h := withGzip(e.h)
		for _, method := range mcpRequestMethods {
			for _, header := range []map[string]string{nil, {"Accept-Encoding": "gzip"}} {
				rec := postMCP(t, h, mcpServedMessage(method, "1", e.tool), header)
				body := rec.Body.Bytes()
				if path == cloudAgentsMountPath {
					message, ok := devinStreamMessage(rec)
					if !ok || rec.Header().Get("Content-Encoding") != "" {
						t.Errorf("%s %s (%v) = %d %v %.120q, want one event on Devin's stream", path, method, header, rec.Code, rec.Header(), body)
					}
					body = []byte(message + "\n")
				} else if header != nil {
					body = gunzipOne(t, body)
				}
				if rec.Code != http.StatusOK || !bytes.HasSuffix(body, []byte("}\n")) || bytes.Count(body, []byte("\n")) != 1 {
					t.Errorf("%s %s (%v) = %d %s %.120q…%q, want one answer", path, method, header, rec.Code, rec.Header().Get("Content-Type"), body, body[max(len(body)-20, 0):])
				} else if path == "/mcp" && rec.Header().Get("Content-Type") != "application/json" {
					t.Errorf("%s %s (%v) = %s, want one JSON answer ending in mcp-go's newline", path, method, header, rec.Header().Get("Content-Type"))
				}
				prefix := map[string]string{
					"initialize": `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{`,
					"ping":       `{"jsonrpc":"2.0","id":1,"result":{}}`,
					"tools/list": `{"jsonrpc":"2.0","id":1,"result":{"tools":[{`,
					"tools/call": `{"jsonrpc":"2.0","id":1,"result":{"content":[`,
				}[method]
				if !bytes.HasPrefix(body, []byte(prefix)) || bytes.Contains(body, []byte(`"ttlMs"`)) || bytes.Contains(body, []byte(`"cacheScope"`)) {
					t.Errorf("%s %s (%v) = %.200q, want mcp-go's %q…, with no ttlMs or cacheScope", path, method, header, body, prefix)
				}
				if method == "initialize" && !bytes.Contains(body, []byte(`},"serverInfo":{`)) {
					t.Errorf("%s initialize = %.300q, want serverInfo after capabilities, as mcp-go orders them", path, body)
				}
			}
			if method == "tools/call" {
				rec := postMCP(t, e.h, strings.Replace(mcpServedMessage(method, "1", e.tool), `"arguments":{}`, `"arguments":{},"_meta":{"progressToken":"p"}`, 1), nil)
				if !strings.HasSuffix(mcpAnswered(path, rec), "}") {
					t.Errorf("%s a call with a progress token and no notification = %s %.120q, want one answer", path, rec.Header().Get("Content-Type"), rec.Body.String())
				}
			}
		}
		for _, cursor := range []string{`""`, `null`} {
			rec := postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":`+cursor+`}}`, nil)
			if !strings.HasPrefix(mcpAnswered(path, rec), `{"jsonrpc":"2.0","id":1,"result":{"tools":[{`) {
				t.Errorf("%s tools/list from cursor %s = %.120q, want tools alone", path, cursor, rec.Body.String())
			}
		}
		// /mcp/cloud-agents refuses a tool in Devin's words (w37/082), and
		// writes them as Devin's server does, < and & as they are (w37/087).
		want := map[string]string{
			"/mcp":               `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"tool '\u003ca\u0026b\u003e' not found: tool not found"}}`,
			cloudAgentsMountPath: `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Unknown tool: '<a&b>'"}],"isError":true}}`,
		}[path]
		if rec := postMCP(t, e.h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"<a&b>"}}`, nil); mcpAnswered(path, rec) != want {
			t.Errorf("%s an unknown tool <a&b> = %q, want %q", path, rec.Body.String(), want)
		}
	}
}

// An array of messages answers mcp-go v1.4.0's parse error, as Render's server
// does: on both endpoints, with a session and without one, in every protocol
// version, whatever the array holds. None of its messages runs, and it is one
// request to the general limiter. A cloud-agents token gets the same answer.
// /mcp/cloud-agents answers Devin's transport's 400 instead, before 2026-07-28.
func TestMCPBatchAnswersMCPGosParseError(t *testing.T) {
	srv, _, _ := renderRateServer(t, true)
	hydra := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		answer := map[string]any{"active": true, "sub": "key-a", "client_id": "key-a"}
		if r.PostFormValue("token") == "token-agents" {
			answer = map[string]any{"active": true, "sub": "identity-1", "client_id": "codex", "scope": core.ScopeCloudAgents}
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(hydra.Close)
	srv.HydraAdminURL = hydra.URL
	h := buildHandler(t, srv)
	var ran atomic.Int32
	for _, server := range []*mcp.Server{srv.MCPServer(), srv.MCPToolsetServer(ToolsetCloudAgents)} {
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if strings.HasPrefix(method, "tools/") {
					ran.Add(1)
				}
				return next(ctx, method, req)
			}
		})
	}
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	batch := func(n int, message string) string {
		return "[" + strings.TrimSuffix(strings.Repeat(message+",", n), ",") + "]"
	}
	bodies := map[string]string{
		"no message":             "[]",
		"one call":               batch(1, call),
		"100 calls":              batch(100, call),
		"1,000 listings":         batch(1000, mcpToolsListBody),
		"space around the array": " \r\n\t" + batch(2, mcpToolsListBody) + "\n",
		"an array that is cut":   "[" + call,
		"two notifications":      batch(2, `{"jsonrpc":"2.0","method":"notifications/initialized"}`),
	}
	post := func(path, token, session, version, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		for name, value := range map[string]string{mcpSessionHeader: session, mcpProtocolVersionHeader: version} {
			if value != "" {
				r.Header.Set(name, value)
			}
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const parseError = `{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"request body is not valid json"}}` + "\n"
	// Devin's transport refuses an array as no JSON-RPC model's, and a cut one
	// in its parser's words, and in the 2026-07-28 protocol its entry refuses
	// either as no single message, and a cut one as Python's json.loads does
	// (w37/m1154, w37/089).
	devinRefused := func(path, version, name string, rec *httptest.ResponseRecorder) bool {
		if path != cloudAgentsMountPath {
			return false
		}
		if version == mcpSessionlessProtocol {
			want := `{"jsonrpc":"2.0","error":{"code":-32600,"message":"Body must be a single JSON-RPC request or notification object"},"id":null}`
			if name == "an array that is cut" {
				want = `{"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}`
			}
			if rec.Code != http.StatusBadRequest || rec.Body.String() != want {
				t.Errorf("%s %s in %q = %d %.300q, want Devin's 2026-07-28 entry's 400 %q", path, name, version, rec.Code, rec.Body.String(), want)
			}
			return true
		}
		words := "Validation error: 4 validation errors for " + devinUnionTitle + "\\nJSONRPCRequest\\n  Input should be a valid dictionary or instance of JSONRPCRequest [type=model_type, input_value=["
		if name == "an array that is cut" {
			words = "Parse error: EOF while parsing a list at line 1 column 98"
		}
		if !devinTransportRefused(rec, words) {
			t.Errorf("%s %s in %q = %d %.300q, want Devin's transport's 400 %q…", path, name, version, rec.Code, rec.Body.String(), words)
		}
		return true
	}
	for _, c := range []struct{ path, token string }{
		{"/mcp", "token-a"}, {cloudAgentsMountPath, "token-a"}, {cloudAgentsMountPath, "token-agents"},
	} {
		served := post(c.path, c.token, newMCPSessionID(), "2025-03-26", mcpToolsListBody)
		if served.Code != http.StatusOK || ran.Swap(0) != 1 {
			t.Fatalf("%s one tools/list for %s = %d %q, want it served", c.path, c.token, served.Code, served.Body.String())
		}
		remaining, err := strconv.Atoi(served.Header().Get("RateLimit-Remaining"))
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range bodies {
			for _, session := range []string{"", newMCPSessionID()} {
				for _, version := range []string{"", "2025-03-26", "2025-06-18", "2026-07-28"} {
					rec := post(c.path, c.token, session, version, body)
					if !devinRefused(c.path, version, name, rec) && (rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != parseError) {
						t.Errorf("%s %s for %s in %q, session %q = %d %.200q, want mcp-go's parse error", c.path, name, c.token, version, session, rec.Code, rec.Body.String())
					}
					remaining--
					if got := rec.Header().Get("RateLimit-Remaining"); got != strconv.Itoa(remaining) {
						t.Fatalf("%s %s for %s in %q, session %q leaves %s requests, want %d", c.path, name, c.token, version, session, got, remaining)
					}
				}
			}
		}
		if n := ran.Swap(0); n != 0 {
			t.Errorf("%s ran %d messages of %s's batches, want none", c.path, n, c.token)
		}
	}
}

// A client's response that is not empty answers a request the server sent,
// and bex sends none, so it is refused as mcp-go v1.4.0's
// handleSamplingResponse refuses it for Render's server (w37/052, w37/073):
// with no session id, one in another format, or an id that is no integer,
// and then, in a session, 404 unless this replica keeps the session among
// its active ones, as mcp-go keeps activeSessions on one instance, and 400
// for the request it never sent while it does. The initialize that issued
// the session's id keeps it, a refused one included, until its DELETE or 30
// minutes without a request. A GET held for a session this replica did not
// open keeps it until the GET ends; a GET in one it opened lets go of nothing.
//
// /mcp/cloud-agents acknowledges a client's response or error with Devin's
// 202 whatever the session, as Devin's transport does, and refuses one no
// JSON-RPC model holds with its 400 (w37/m1154).
func TestMCPClientResponseAnswersMCPGos(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	result, failure := `{"jsonrpc":"2.0","id":5,"result":{"a":1}}`, `{"jsonrpc":"2.0","id":5,"error":{"code":1,"message":"x"}}`
	noActive := "No active session found for the given session ID\n"
	noPending := "No pending sampling request found for the given request ID\n"
	var minutes atomic.Int64
	start := time.Now()
	clock := func() time.Time { return start.Add(time.Duration(minutes.Load()) * time.Minute) }
	mount := func(path string, server func() *mcp.Server) http.Handler {
		at := srv.mcpEndpoint(path)
		at.active = newMCPActiveSessions(clock)
		return mcpStreamableHandler(server, at)
	}
	devin := mount(cloudAgentsMountPath, func() *mcp.Server { return srv.MCPToolsetServer(ToolsetCloudAgents) })
	for _, body := range []string{result, failure, `{"jsonrpc":"2.0","id":5,"result":{}}`, `{"jsonrpc":"2.0","id":"a","result":{"a":1}}`,
		`{"jsonrpc":"2.0","id":null,"error":{"code":"7","message":"x"}}`} {
		for _, session := range []string{"", "abc", newMCPSessionID()} {
			rec := postMCP(t, devin, body, map[string]string{mcpSessionHeader: session})
			if rec.Code != http.StatusAccepted || rec.Header().Get("Content-Type") != "application/json" || rec.Body.Len() != 0 {
				t.Errorf("%s %s in session %q = %d %s %q, want Devin's 202", cloudAgentsMountPath, body, session, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
			}
		}
	}
	for _, body := range []string{`{"jsonrpc":"2.0","id":5,"result":false}`, `{"id":"a","result":{"a":1}}`, `{"jsonrpc":"2.0","id":1.5,"result":{"a":1}}`,
		`{"jsonrpc":"2.0","error":{"code":1,"message":"x"}}`, `{"jsonrpc":"2.0","id":null,"result":{"a":1}}`} {
		if rec := postMCP(t, devin, body, nil); !devinTransportRefused(rec, "Validation error: ") {
			t.Errorf("%s %s = %d %q, want Devin's transport's 400", cloudAgentsMountPath, body, rec.Code, rec.Body.String())
		}
	}
	for path, h := range map[string]http.Handler{"/mcp": mount("/mcp", srv.MCPServer)} {
		session := newMCPSessionID()
		want := func(when, body, session string, code int, words string) {
			t.Helper()
			rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: session})
			if rec.Code != code || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Body.String() != words {
				t.Errorf("%s %s in session %q %s = %d %s %q, want mcp-go's %d text/plain %q", path, body, session, when, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), code, words)
			}
		}
		for _, body := range []string{result, failure, `{"jsonrpc":"2.0","id":5,"result":false}`, `{"id":"a","result":{"a":1}}`} {
			want("", body, "", http.StatusBadRequest, "Missing session ID for sampling response\n")
			want("", body, "abc", http.StatusNotFound, "Invalid session ID\n")
		}
		for _, id := range []string{`"a"`, `1.5`, `1e3`, `{}`} {
			want("", `{"jsonrpc":"2.0","id":`+id+`,"result":{"a":1}}`, session, http.StatusBadRequest, "Invalid request ID in sampling response\n")
		}
		for _, body := range []string{result, failure, `{"jsonrpc":"2.0","id":null,"result":{"a":1}}`} {
			want("never opened here", body, session, http.StatusNotFound, noActive)
		}

		listen := func(session string) (leave func()) {
			ctx, cancel := context.WithCancel(t.Context())
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			req.Header.Set(mcpSessionHeader, session)
			req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
			opened, ended := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(ended)
				h.ServeHTTP(flushSignal{httptest.NewRecorder(), sync.OnceFunc(func() { close(opened) })}, req)
			}()
			<-opened
			return func() { cancel(); <-ended }
		}
		del := func(session string) {
			req := httptest.NewRequest(http.MethodDelete, path, nil)
			req.Header.Set(mcpSessionHeader, session)
			h.ServeHTTP(httptest.NewRecorder(), req)
		}
		leave := listen(session)
		for _, body := range []string{result, failure} {
			want("with its stream held", body, session, http.StatusBadRequest, noPending)
		}
		want("held for another", result, newMCPSessionID(), http.StatusNotFound, noActive)
		leave()
		want("after its stream ended", result, session, http.StatusNotFound, noActive)
		leave = listen(session)
		del(session)
		want("after its DELETE", result, session, http.StatusNotFound, noActive)
		leave()
		leave = listen(session)
		minutes.Add(30)
		want("with its stream held 30 idle minutes", result, session, http.StatusNotFound, noActive)
		leave()

		initialize := func(body string) string {
			t.Helper()
			rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: ""})
			if rec.Code != http.StatusOK || !validMCPSessionID(rec.Header().Get(mcpSessionHeader)) {
				t.Fatalf("%s %s = %d %q, want a session", path, body, rec.Code, rec.Body.String())
			}
			return rec.Header().Get(mcpSessionHeader)
		}
		const params = `"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
		opened := initialize(`{"jsonrpc":"2.0","id":1,"method":"initialize",` + params)
		for _, body := range []string{result, failure, `{"jsonrpc":"2.0","id":null,"result":{"a":1}}`, `{"id":7,"result":false}`} {
			want("opened by its initialize", body, opened, http.StatusBadRequest, noPending)
		}
		leave = listen(opened)
		leave()
		want("after a stream in it ended", result, opened, http.StatusBadRequest, noPending)
		refused := initialize(`{"jsonrpc":"1.0","id":1,"method":"initialize",` + params)
		want("opened by a refused initialize", result, refused, http.StatusBadRequest, noPending)
		for _, body := range []string{`{"jsonrpc":"2.0","method":"initialize",` + params, `{"jsonrpc":"2.0","id":1,"method":"initialize","result":{"a":1}}`} {
			if rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: ""}); rec.Code != http.StatusAccepted || rec.Header().Get(mcpSessionHeader) != "" {
				t.Errorf("%s %s = %d with session %q, want 202 and none", path, body, rec.Code, rec.Header().Get(mcpSessionHeader))
			}
		}

		ping := func(session string) {
			t.Helper()
			if rec := postMCP(t, h, `{"jsonrpc":"2.0","id":2,"method":"ping"}`, map[string]string{mcpSessionHeader: session}); rec.Code != http.StatusOK {
				t.Fatalf("%s ping = %d %q", path, rec.Code, rec.Body.String())
			}
		}
		minutes.Add(29)
		ping(opened)
		minutes.Add(29)
		want("29 minutes after a request in it", result, opened, http.StatusBadRequest, noPending)
		want("58 minutes after a refused initialize", result, refused, http.StatusNotFound, noActive)
		minutes.Add(1)
		want("30 idle minutes after a request in it", result, opened, http.StatusNotFound, noActive)
		ping(opened)
		want("after a request once it idled out", result, opened, http.StatusNotFound, noActive)

		opened = initialize(`{"jsonrpc":"2.0","id":1,"method":"initialize",` + params)
		del(opened)
		want("after the DELETE of a session its initialize opened", result, opened, http.StatusNotFound, noActive)
	}
}

// flushSignal is a recorder that reports its first flush, which the
// listening GET makes once its stream is open.
type flushSignal struct {
	*httptest.ResponseRecorder
	flushed func()
}

func (f flushSignal) Flush() {
	f.ResponseRecorder.Flush()
	f.flushed()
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
