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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m974 (QA source-179): a scoped API key holding sandboxes read_write and
// no agents permission listed, read the history of, suspended, resumed and
// terminated Cloud Agent session sandboxes. On REST, GraphQL and MCP alike, a
// key without agents.view now sees no agent session's sandbox, live or ended,
// and every verb on one answers exactly what a sandbox that does not exist
// answers; a key with agents.view but not agents.manage reads it and is
// refused its lifecycle naming agents.manage; agents read_write, and a
// signed-in member, keep every verb.

const (
	agentGateWorkspace = "tea-a"
	agentGateKey       = "key-agents-gate"
)

// agentGateRuntime is a stateful OpenSandbox holding the key's running Render
// sandbox os-plain and agent-session sandbox os-agent, recording each
// lifecycle call it serves.
type agentGateRuntime struct {
	mu    sync.Mutex
	boxes map[string]map[string]any
	calls []string
}

func newAgentGateRuntime(t *testing.T) (*agentGateRuntime, *httptest.Server) {
	t.Helper()
	rt := &agentGateRuntime{boxes: map[string]map[string]any{}}
	created := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	for id, session := range map[string]string{"os-plain": "", "os-agent": "ags-1"} {
		md := map[string]string{
			"bex.co/owner": agentGateKey, agentsession.LabelWorkspace: agentGateWorkspace,
			appv1alpha1.LabelRegime: appv1alpha1.RegimeSandbox, "bex.co/network-policy": "deny-all", "bex.co/plan": "starter",
		}
		if session != "" {
			md[agentsession.LabelSession] = session
		}
		rt.boxes[id] = map[string]any{"id": id, "metadata": md, "createdAt": created, "status": map[string]any{"state": "Running"}}
	}
	srv := httptest.NewServer(http.HandlerFunc(rt.serve))
	t.Cleanup(srv.Close)
	return rt, srv
}

func (rt *agentGateRuntime) serve(w http.ResponseWriter, r *http.Request) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/sandboxes"), "/")
	if r.Method == http.MethodGet && r.URL.Path == "/sandboxes" {
		out := []any{}
		for _, id := range slices.Sorted(maps.Keys(rt.boxes)) {
			out = append(out, rt.boxes[id])
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	if len(parts) < 2 || rt.boxes[parts[1]] == nil {
		http.NotFound(w, r)
		return
	}
	id, box := parts[1], rt.boxes[parts[1]]
	switch verb := strings.Join(parts[2:], "/"); {
	case r.Method == http.MethodGet && verb == "":
		_ = json.NewEncoder(w).Encode(box)
	case r.Method == http.MethodPost && (verb == "pause" || verb == "resume"):
		rt.calls = append(rt.calls, verb+" "+id)
		box["status"] = map[string]any{"state": map[string]string{"pause": "Paused", "resume": "Running"}[verb]}
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodDelete && verb == "":
		rt.calls = append(rt.calls, "terminate "+id)
		delete(rt.boxes, id)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && verb == "metadata":
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && verb == "renew-expiration":
		_ = json.NewEncoder(w).Encode(box)
	default:
		http.NotFound(w, r)
	}
}

func (rt *agentGateRuntime) lifecycleCalls() []string {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return slices.Clone(rt.calls)
}

// agentGateRecords is the conformance store, whose ended list answers the
// ended records it holds.
type agentGateRecords struct{ *conformSandboxStore }

func (s agentGateRecords) EndedSandboxes(_ context.Context, ws string, erroredOnly bool, _ time.Time) ([]store.SandboxRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.SandboxRecord
	for _, id := range slices.Sorted(maps.Keys(s.records)) {
		if r := s.records[id]; r.WorkspaceID == ws && r.TerminatedAt != nil && (!erroredOnly || r.Errored) {
			out = append(out, r)
		}
	}
	return out, nil
}

// agentGateServer is bex-api's REST, GraphQL and MCP surfaces over the
// runtime, with the ended records of the key's Render sandbox os-plain-gone
// and agent-session sandbox os-agent-gone, and one finished command in each
// agent-session sandbox (exe-<sandbox>).
func agentGateServer(t *testing.T) (*Server, *grantStore, *agentGateRuntime) {
	t.Helper()
	rt, upstream := newAgentGateRuntime(t)
	records := agentGateRecords{newConformSandboxStore(agentGateWorkspace)}
	ended := time.Now().Add(-time.Minute).UTC()
	for id, session := range map[string]string{"os-plain-gone": "", "os-agent-gone": "ags-2"} {
		view, _ := json.Marshal(map[string]any{"id": id, "plan": "starter", "status": "running", "owner": agentGateKey, "workspace": agentGateWorkspace})
		_ = records.RecordSandbox(context.Background(), store.SandboxRecord{
			WorkspaceID: agentGateWorkspace, SandboxID: id, Owner: agentGateKey, View: view, TerminatedAt: &ended, AgentSessionID: session,
		})
	}
	for _, id := range []string{"os-agent", "os-agent-gone"} {
		_ = records.RecordSandboxExecution(context.Background(), store.SandboxExecution{
			ID: "exe-" + id, WorkspaceID: agentGateWorkspace, SandboxID: id, Type: "runs", Operation: "sync", Command: "ls",
			Subject: agentGateKey, StartedAt: ended.Add(-time.Minute), StoppedAt: &ended,
		})
	}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: fakeWorkspace{agentGateKey: agentGateWorkspace, "member-1": agentGateWorkspace},
		Authz:     &fakeChecker{allow: true}, KeyGrants: grants,
	}
	srv := NewServer(base, Deps{SandboxClient: sandbox.NewClient(upstream.URL), SandboxRecords: records, SandboxExecutions: records})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	return srv, grants, rt
}

// restRawAs is restAs with the raw answer, for a list's array.
func restRawAs(t *testing.T, srv *Server, id core.Identity, method, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil).WithContext(core.WithIdentity(context.Background(), id))
	rec := httptest.NewRecorder()
	mux := srv.restHandler()
	srv.withScopeClassREST(mux, mux).ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func agentGateRESTList(t *testing.T, srv *Server, id core.Identity, query string) []string {
	t.Helper()
	status, body := restRawAs(t, srv, id, http.MethodGet, "/v1/sandboxes"+query)
	var items []struct {
		Sandbox struct {
			ID string `json:"id"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal([]byte(body), &items); status != http.StatusOK || err != nil {
		t.Fatalf("GET /v1/sandboxes%s = %d %s", query, status, body)
	}
	var ids []string
	for _, item := range items {
		ids = append(ids, item.Sandbox.ID)
	}
	slices.Sort(ids)
	return ids
}

func agentGateGraphQLList(t *testing.T, srv *Server, id core.Identity, args string) []string {
	t.Helper()
	out := graphqlDo(t, srv, id, `{ sandboxes`+args+` { id } }`)
	listed, _ := out["data"].(map[string]any)["sandboxes"].([]any)
	if errs, _ := out["errors"].([]any); len(errs) > 0 || listed == nil {
		t.Fatalf("GraphQL sandboxes%s = %v", args, out)
	}
	var ids []string
	for _, item := range listed {
		ids = append(ids, item.(map[string]any)["id"].(string))
	}
	slices.Sort(ids)
	return ids
}

func agentGateMCPList(t *testing.T, srv *Server, id core.Identity, args map[string]any) []string {
	t.Helper()
	listed := callTool[map[string][]map[string]any](t, mcpSessionIdentity(t, srv, id), "list_sandboxes", args)["sandboxes"]
	var ids []string
	for _, item := range listed {
		ids = append(ids, item["id"].(string))
	}
	slices.Sort(ids)
	return ids
}

// agentGateCall is one verb on a sandbox, on one surface, answering its
// status (REST), its error code (GraphQL) or its error text (MCP), and an
// answer with the sandbox id spelled as "{id}", so two sandboxes' answers
// compare whole.
type agentGateCall struct {
	name string
	call func(t *testing.T, srv *Server, key core.Identity, id string) (refusal, answer string)
}

func agentGateREST(method, path string) agentGateCall {
	return agentGateCall{"REST " + method + " " + path, func(t *testing.T, srv *Server, key core.Identity, id string) (string, string) {
		status, body := restRawAs(t, srv, key, method, strings.ReplaceAll(path, "{id}", id))
		var coded map[string]any
		_ = json.Unmarshal([]byte(body), &coded)
		code, _ := coded["code"].(string)
		if status < 400 {
			code = ""
		}
		return code, http.StatusText(status) + " " + strings.ReplaceAll(body, id, "{id}")
	}}
}

func agentGateGraphQL(doc string) agentGateCall {
	return agentGateCall{"GraphQL " + doc, func(t *testing.T, srv *Server, key core.Identity, id string) (string, string) {
		out := graphqlDo(t, srv, key, strings.ReplaceAll(doc, "{id}", id))
		errs, _ := out["errors"].([]any)
		answer, _ := json.Marshal(errs)
		return graphqlCode(out), strings.ReplaceAll(string(answer), id, "{id}")
	}}
}

func agentGateMCP(tool string, args map[string]any) agentGateCall {
	return agentGateCall{"MCP " + tool, func(t *testing.T, srv *Server, key core.Identity, id string) (string, string) {
		named := map[string]any{}
		for k, v := range args {
			if v == "{id}" {
				v = id
			}
			named[k] = v
		}
		res := mcpCall(t, srv, key, tool, named)
		text := mcpText(res)
		if !res.IsError {
			return "", ""
		}
		code := text
		if i := strings.Index(text, ":"); i > 0 {
			code = text[:i]
		}
		return code, strings.ReplaceAll(text, id, "{id}")
	}}
}

// The by-id reads and lifecycle verbs on every surface, with the execution
// exe-{id} for the history verbs.
var (
	agentGateReads = []agentGateCall{
		agentGateREST(http.MethodGet, "/v1/sandboxes/{id}"),
		agentGateREST(http.MethodGet, "/v1/sandboxes/{id}/execs"),
		agentGateREST(http.MethodGet, "/v1/sandboxes/{id}/execs/exe-{id}"),
		agentGateGraphQL(`{ sandbox(id: "{id}") { id } }`),
		agentGateGraphQL(`{ sandbox(id: "{id}") { id startedAt } }`),
		agentGateGraphQL(`{ sandboxEvents(sandboxId: "{id}") { hasMore } }`),
		agentGateGraphQL(`{ sandboxExecutions(id: "{id}") { id } }`),
		agentGateGraphQL(`{ sandboxExecution(id: "{id}", executionId: "exe-{id}") { id } }`),
		agentGateMCP("list_sandbox_executions", map[string]any{"id": "{id}"}),
	}
	agentGateLifecycle = []agentGateCall{
		agentGateREST(http.MethodPost, "/v1/sandboxes/{id}/suspend"),
		agentGateREST(http.MethodPost, "/v1/sandboxes/{id}/resume"),
		agentGateREST(http.MethodPost, "/v1/sandboxes/{id}/terminate"),
		agentGateREST(http.MethodPost, "/v1/sandboxes/{id}/execs/exe-{id}/stop"),
		agentGateGraphQL(`mutation { suspendSandbox(id: "{id}") }`),
		agentGateGraphQL(`mutation { terminateSandbox(id: "{id}") }`),
		agentGateGraphQL(`mutation { stopSandboxExecution(sandboxId: "{id}", executionId: "exe-{id}") }`),
		agentGateMCP("suspend_sandbox", map[string]any{"id": "{id}"}),
		agentGateMCP("stop_sandbox", map[string]any{"id": "{id}"}),
		agentGateMCP("stop_sandbox_execution", map[string]any{"sandboxId": "{id}", "executionId": "exe-{id}"}),
	}
)

func TestAgentSessionSandboxIsUnseenByKeyWithoutAgentsViewOnEverySurface(t *testing.T) {
	srv, grants, rt := agentGateServer(t)
	key := keyOf(agentGateKey)
	grants.set(key.Subject, grantOf("sandboxes:read_write", "sandbox_execution:execute"))

	for surface, list := range map[string]func(status bool) []string{
		"REST": func(status bool) []string {
			return agentGateRESTList(t, srv, key, map[bool]string{false: "", true: "?status=terminated"}[status])
		},
		"GraphQL": func(status bool) []string {
			return agentGateGraphQLList(t, srv, key, map[bool]string{false: "", true: `(status: ["terminated"])`}[status])
		},
		"MCP": func(status bool) []string {
			if status {
				return agentGateMCPList(t, srv, key, map[string]any{"status": []string{"terminated"}})
			}
			return agentGateMCPList(t, srv, key, map[string]any{})
		},
	} {
		if got := list(false); !slices.Equal(got, []string{"os-plain"}) {
			t.Errorf("%s list = %v, want only the Render sandbox [os-plain]", surface, got)
		}
		if got := list(true); !slices.Equal(got, []string{"os-plain-gone"}) {
			t.Errorf("%s list status=terminated = %v, want only the Render sandbox [os-plain-gone]", surface, got)
		}
	}
	// Every verb answers an agent-session sandbox, live or ended, exactly as
	// it answers a sandbox that does not exist.
	for _, c := range slices.Concat(agentGateReads, agentGateLifecycle) {
		if code, missing := c.call(t, srv, key, "os-nowhere"); code != "SANDBOX_NOT_FOUND" {
			t.Fatalf("%s on a missing sandbox = %q, want SANDBOX_NOT_FOUND", c.name, missing)
		}
		_, missing := c.call(t, srv, key, "os-nowhere")
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			code, answer := c.call(t, srv, key, id)
			if code == "" || answer != missing {
				t.Errorf("%s on %s = %q, want the not-found a missing sandbox answers, %q", c.name, id, answer, missing)
			}
		}
	}
	if calls := rt.lifecycleCalls(); len(calls) != 0 {
		t.Errorf("refused verbs reached OpenSandbox: %v", calls)
	}
}

func TestAgentSessionSandboxLifecycleNeedsAgentsManageOnEverySurface(t *testing.T) {
	srv, grants, rt := agentGateServer(t)
	key := keyOf(agentGateKey)
	grants.set(key.Subject, grantOf("sandboxes:read_write", "sandbox_execution:execute", "agents:read"))

	want, wantEnded := []string{"os-agent", "os-plain"}, []string{"os-agent-gone", "os-plain-gone"}
	if got := agentGateRESTList(t, srv, key, ""); !slices.Equal(got, want) {
		t.Errorf("REST list = %v, want %v", got, want)
	}
	if got := agentGateGraphQLList(t, srv, key, `(status: ["terminated"])`); !slices.Equal(got, wantEnded) {
		t.Errorf("GraphQL list status=terminated = %v, want %v", got, wantEnded)
	}
	if got := agentGateMCPList(t, srv, key, map[string]any{}); !slices.Equal(got, want) {
		t.Errorf("MCP list = %v, want %v", got, want)
	}
	for _, c := range agentGateReads {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			if code, answer := c.call(t, srv, key, id); code != "" {
				t.Errorf("%s on %s with agents.view = %s", c.name, id, answer)
			}
		}
	}
	for _, c := range agentGateLifecycle {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			code, answer := c.call(t, srv, key, id)
			if code != core.KeyPermissionDeniedCode || !strings.Contains(answer, string(core.KeyAgentsManage)) && !strings.Contains(answer, core.KeyActionName(core.KeyAgentsManage)) {
				t.Errorf("%s on %s with agents.view only = %q, want %s naming %s", c.name, id, answer, core.KeyPermissionDeniedCode, core.KeyAgentsManage)
			}
		}
	}
	// REST and GraphQL name the permission the refusal needs, as the dispatch
	// gate does.
	if status, body := restAs(t, srv, key, http.MethodPost, "/v1/sandboxes/os-agent/terminate", ""); !grantRefused(status, body) ||
		!slices.Equal(restRequiredGrants(body), []string{string(core.KeyAgentsManage)}) {
		t.Errorf("REST terminate = %d %v, want 403 requiring [%s]", status, body, core.KeyAgentsManage)
	}
	if out := graphqlDo(t, srv, key, `mutation { suspendSandbox(id: "os-agent") }`); !slices.Equal(graphqlRequiredGrants(out), []string{string(core.KeyAgentsManage)}) {
		t.Errorf("GraphQL suspendSandbox = %v, want required [%s]", out, core.KeyAgentsManage)
	}
	if calls := rt.lifecycleCalls(); len(calls) != 0 {
		t.Errorf("refused verbs reached OpenSandbox: %v", calls)
	}
}

func TestAgentSessionSandboxAnswersAgentsManageKeyAndMemberOnEverySurface(t *testing.T) {
	srv, grants, rt := agentGateServer(t)
	key := keyOf(agentGateKey)
	grants.set(key.Subject, grantOf("sandboxes:read_write", "agents:read_write"))
	member := sessionOf("member-1")
	for name, id := range map[string]core.Identity{"key": key, "member": member} {
		if got := agentGateMCPList(t, srv, id, map[string]any{}); !slices.Equal(got, []string{"os-agent", "os-plain"}) {
			t.Errorf("%s MCP list = %v, want both sandboxes", name, got)
		}
	}
	if status, body := restAs(t, srv, key, http.MethodPost, "/v1/sandboxes/os-agent/suspend", ""); status >= 400 {
		t.Fatalf("REST suspend with agents.manage = %d %v", status, body)
	}
	if status, body := restAs(t, srv, key, http.MethodPost, "/v1/sandboxes/os-agent/resume", ""); status >= 400 {
		t.Fatalf("REST resume with agents.manage = %d %v", status, body)
	}
	if out := graphqlDo(t, srv, member, `mutation { suspendSandbox(id: "os-agent") }`); out["errors"] != nil {
		t.Fatalf("a member's GraphQL suspendSandbox = %v", out)
	}
	if res := mcpCall(t, srv, key, "stop_sandbox", map[string]any{"id": "os-agent"}); res.IsError {
		t.Fatalf("MCP stop_sandbox with agents.manage = %s", mcpText(res))
	}
	if calls, want := rt.lifecycleCalls(), []string{"pause os-agent", "resume os-agent", "pause os-agent", "terminate os-agent"}; !slices.Equal(calls, want) {
		t.Errorf("OpenSandbox calls = %v, want %v", calls, want)
	}
	// The sandbox that terminate ended keeps its session in its record: a key
	// without agents.view no longer sees it, ended, and the member still does.
	grants.set(key.Subject, grantOf("sandboxes:read_write"))
	if got := agentGateRESTList(t, srv, key, "?status=terminated"); !slices.Equal(got, []string{"os-plain-gone"}) {
		t.Errorf("REST list status=terminated without agents = %v, want [os-plain-gone]", got)
	}
	if status, body := restAs(t, srv, key, http.MethodGet, "/v1/sandboxes/os-agent", ""); status != http.StatusNotFound || body["code"] != "SANDBOX_NOT_FOUND" {
		t.Errorf("REST GET of the ended os-agent without agents = %d %v, want 404 SANDBOX_NOT_FOUND", status, body)
	}
	if got := agentGateRESTList(t, srv, member, "?status=terminated"); !slices.Equal(got, []string{"os-agent", "os-agent-gone", "os-plain-gone"}) {
		t.Errorf("a member's REST list status=terminated = %v, want every ended sandbox", got)
	}
}
