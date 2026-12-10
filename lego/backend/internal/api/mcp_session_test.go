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
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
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
	requireNoWorkspaceSelected(t, cs, "get_selected_workspace", nil)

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
		{map[string]any{"ownerID": other.ID}, "cannot access workspace " + other.ID + ": "},
		{map[string]any{"ownerID": ""}, "cannot access workspace : "},
		{map[string]any{}, "required parameter not present: ownerID"},
		{map[string]any{"ownerID": 7}, "parameter ownerID is not of expected type: string"},
	} {
		if failed, got := callResult(t, cs, "select_workspace", c.args); !failed || !strings.HasPrefix(got, c.want) {
			t.Errorf("select_workspace %v = error=%t %q, want %q…", c.args, failed, got, c.want)
		}
	}
	requireNoWorkspaceSelected(t, cs, "get_selected_workspace", nil)

	sessionless := mcpSessionIdentity(t, srv, person)
	if failed, got := callResult(t, sessionless, "select_workspace", map[string]any{"ownerID": first.ID}); !failed || got != "cannot persist workspace without a session" {
		t.Fatalf("sessionless select_workspace = error=%t %q, want Render's no-session refusal", failed, got)
	}
	requireNoWorkspaceSelected(t, sessionless, "get_selected_workspace", nil)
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
	requireNoWorkspaceSelected(t, in(core.Identity{Subject: "solo", Method: "session", Human: true}), "get_selected_workspace", nil)
}

// list_workspaces selects a caller's only workspace for the session, as
// Render's does, and selects nothing for a caller with several.
func TestMCPListWorkspacesSelectsASoleWorkspace(t *testing.T) {
	srv, _, first, _ := soleWorkspaceServer(t)
	solo := mcpSelectingSession(t, srv, core.Identity{Subject: "solo", Method: "session", Human: true})
	requireNoWorkspaceSelected(t, solo, "get_selected_workspace", nil)
	callTool[[]struct{ ID string }](t, solo, "list_workspaces", nil)
	requireSelected(t, solo, first.ID)

	both := mcpSelectingSession(t, srv, person)
	if listed := callTool[[]struct{ ID string }](t, both, "list_workspaces", nil); len(listed) != 2 {
		t.Fatalf("list_workspaces = %+v, want both workspaces", listed)
	}
	requireNoWorkspaceSelected(t, both, "get_selected_workspace", nil)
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
	requireNoWorkspaceSelected(t, cs, "get_selected_workspace", nil)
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

// A selected workspace is checked as a named one: a resource the caller can
// view in another workspace answers Render's sentence naming both, and a
// workspace the caller has since left answers that it cannot be accessed.
func TestMCPSelectedWorkspaceIsCheckedAsANamedOne(t *testing.T) {
	srv, _, first, second := resourceWorkspaceServer(t)
	cs := mcpSelectingSession(t, srv, person)
	selectWorkspace(t, cs, first.ID)
	args := map[string]any{"serviceId": secondServiceID, "envVars": []any{map[string]any{"key": "A", "value": "1"}}}
	if failed, got := callResult(t, cs, "update_environment_variables", args); !failed || got != renderResourceWorkspace(second.ID, first.ID) {
		t.Fatalf("update_environment_variables on %s with %s selected = error=%t %q, want Render's sentence", secondServiceID, first.ID, failed, got)
	}

	st := srv.Workspaces.Store.(*fakeWSStore)
	selectWorkspace(t, cs, second.ID)
	st.mu.Lock()
	st.members[second.ID] = slices.DeleteFunc(st.members[second.ID], func(m store.TenantMember) bool { return m.Subject == person.Subject })
	st.mu.Unlock()
	if failed, got := callResult(t, cs, "list_services", map[string]any{}); !failed || !strings.HasPrefix(got, "cannot access workspace "+second.ID+": ") {
		t.Fatalf("list_services with a left workspace selected = error=%t %q, want cannot access workspace", failed, got)
	}
}

// An MCP client over HTTP keeps its selection whichever replica answers: the
// session id one replica issued at initialize is honored by the other, which
// reads the selection from the store both share. A sessionless request that
// names its workspace is served as it always was.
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

	// A sessionless call: no Mcp-Session-Id, its workspace named.
	body := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"list_services","arguments":{"workspaceId":"` + first.ID + `"}}}`
	req, _ := http.NewRequest(http.MethodPost, lb.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(answer), `first-web`) || resp.Header.Get(mcpSessionHeader) != "" {
		t.Fatalf("sessionless list_services = %d %s (session %q), want first-web and no session", resp.StatusCode, answer, resp.Header.Get(mcpSessionHeader))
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
