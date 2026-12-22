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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// memExposedPorts is sandbox.ExposedPortStore in memory: sandbox -> port ->
// workspace.
type memExposedPorts struct {
	mu    sync.Mutex
	ports map[string]map[int]string
}

func (m *memExposedPorts) ExposedSandboxPort(_ context.Context, sandboxID string, port int) (store.ExposedSandboxPort, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ws, ok := m.ports[sandboxID][port]; ok {
		return store.ExposedSandboxPort{Workspace: ws}, nil
	}
	return store.ExposedSandboxPort{}, store.ErrNotFound
}

func (m *memExposedPorts) set(workspaceID, sandboxID string) []int {
	out := []int{}
	for port, ws := range m.ports[sandboxID] {
		if ws == workspaceID {
			out = append(out, port)
		}
	}
	slices.Sort(out)
	return out
}

func (m *memExposedPorts) SandboxExposedPorts(_ context.Context, workspaceID, sandboxID string) ([]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set(workspaceID, sandboxID), nil
}

func (m *memExposedPorts) ExposeSandboxPort(_ context.Context, workspaceID, sandboxID string, port, limit int) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := m.set(workspaceID, sandboxID)
	switch {
	case slices.Contains(set, port):
		return len(set), false, nil
	case len(set) >= limit:
		return len(set), true, nil
	}
	if m.ports == nil {
		m.ports = map[string]map[int]string{}
	}
	if m.ports[sandboxID] == nil {
		m.ports[sandboxID] = map[int]string{}
	}
	m.ports[sandboxID][port] = workspaceID
	return len(set) + 1, false, nil
}

func (m *memExposedPorts) HideSandboxPort(_ context.Context, workspaceID, sandboxID string, port int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ws, ok := m.ports[sandboxID][port]; !ok || ws != workspaceID {
		return false, nil
	}
	delete(m.ports[sandboxID], port)
	return true, nil
}

func (m *memExposedPorts) DropSandboxExposedPorts(_ context.Context, workspaceID, sandboxID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.ports[sandboxID], func(_ int, ws string) bool { return ws == workspaceID })
	return nil
}

// portsDomain is the deployment's sandbox ports domain in these tests.
const portsDomain = "ports.bex.test"

// portsServer is bex-api's composed server (auth gate, scope gate, Render
// request validator and error-code filter, strict decoding) over a stateful
// OpenSandbox, with sandbox URLs served under portsDomain.
func portsServer(t *testing.T) http.Handler {
	t.Helper()
	h, _ := portsServerWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-bex"}, Authz: &fakeChecker{allow: true},
	})
	return h
}

func portsServerWith(t *testing.T, base *core.Base) (http.Handler, *Server) {
	t.Helper()
	h, srv := serverWith(t, base, Deps{
		SandboxClient:          sandbox.NewClient(fakeOpenSandboxServer(t).URL),
		SandboxTemplates:       map[string]sandbox.Template{"base": {Image: "alpine:3", CPU: "500m", Memory: "512Mi"}},
		SandboxDefaultTemplate: "base",
		SandboxDefaultPlan:     sandbox.PlanStarter,
		SandboxExposedPorts:    &memExposedPorts{},
		SandboxPortsDomain:     portsDomain,
	})
	// A hide waits for the edge to stop serving the port; there is no edge.
	srv.Sandbox.PortRevokeWait = time.Millisecond
	return h, srv
}

// w22/m939: a key that may view sandboxes lists and reads ports but may not
// expose or hide one, as Render's scoped keys split sandbox reads from
// sandbox management.
func TestPortVerbsFollowTheKeysSandboxGrant(t *testing.T) {
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	key := keyOf("key-sandboxes-read")
	_, srv := portsServerWith(t, &core.Base{
		Client: fakeClient(), Namespace: "default",
		Workspace: fakeWorkspace{key.ClientID: "tea-bex"}, Authz: &fakeChecker{allow: true}, KeyGrants: grants,
	})
	grants.set(key.Subject, grantOf("sandboxes:read"))
	ports := "/v1/sandboxes/sbx-d4mvfo6vpot3h9ff2aaa/ports"
	for _, path := range []string{ports, ports + "/8080"} {
		if status, body := restAs(t, srv, key, http.MethodGet, path, ""); grantRefused(status, body) {
			t.Errorf("a sandboxes:read key was refused GET %s: %v", path, body)
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		status, body := restAs(t, srv, key, method, ports+"/8080", "")
		if !grantRefused(status, body) || !slices.Contains(restRequiredGrants(body), string(core.KeySandboxesManage)) {
			t.Errorf("a sandboxes:read key %s %s/8080 = %d %v, want 403 needing %s", method, ports, status, body, core.KeySandboxesManage)
		}
	}
}

// w22/m939: every request of lego/cli/testdata/sandbox-ports-contract.json, in
// order, through the composed server, answers the status and the body the
// pinned client was given (lego/cli/sandbox_ports_contract_test.go), with the
// created sandbox's id and this deployment's domain in place of the
// contract's. Every request needs a credential.
func TestPinnedCLIPortsCommandsAreServed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cli", "testdata", "sandbox-ports-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Sandbox string `json:"sandbox"`
		Domain  string `json:"domain"`
		Steps   []struct {
			Name          string          `json:"name"`
			ExposedBefore int             `json:"exposedBefore"`
			Request       portsStep       `json:"request"`
			Response      json.RawMessage `json:"response"`
			Refusal       map[string]any  `json:"refusal"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Steps) == 0 || c.Steps[0].Request.Method != http.MethodPost || c.Steps[0].Request.Path != "/v1/sandboxes" {
		t.Fatalf("the contract does not start with the create: %+v", c.Steps)
	}
	handler := portsServer(t)
	id := ""
	bind := func(s string) string {
		return strings.NewReplacer(c.Sandbox, id, "."+c.Domain, "."+portsDomain).Replace(s)
	}
	for _, step := range c.Steps {
		body := ""
		if step.Request.Body != nil {
			raw, _ := json.Marshal(step.Request.Body)
			body = string(raw)
		}
		path := bind(step.Request.Path)
		if step.Request.Query != "" {
			path += "?" + step.Request.Query
		}
		if step.ExposedBefore > 0 {
			exposeUntil(t, handler, id, step.ExposedBefore)
		}
		rec := do(t, handler, step.Request.Method, path, testToken, body)
		if rec.Code != step.Request.Status {
			t.Fatalf("%s: %s %s = %d %s, the pinned CLI was given %d", step.Name, step.Request.Method, path, rec.Code, rec.Body, step.Request.Status)
		}
		if id == "" {
			var created struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
				t.Fatalf("create = %s: %v", rec.Body, err)
			}
			id = created.ID
		}
		switch {
		case step.Refusal != nil:
			got := decodeObject(t, rec.Body.Bytes())
			if _, written := step.Refusal["code"]; !written && got["code"] != nil {
				t.Errorf("%s: code %v is written, and the pinned CLI was given none", step.Name, got["code"])
			}
			for key, want := range step.Refusal {
				if text, ok := want.(string); ok {
					want = bind(text)
				}
				if fmt.Sprint(got[key]) != fmt.Sprint(want) {
					t.Errorf("%s: refusal %s = %v, the pinned CLI was given %v (%s)", step.Name, key, got[key], want, rec.Body)
				}
			}
		case step.Response != nil:
			want := decodeAny(t, []byte(bind(string(step.Response))))
			got := decodeAny(t, rec.Body.Bytes())
			if created, ok := want.(map[string]any); ok && step.Request.Path == "/v1/sandboxes" {
				// The rest of the sandbox is the create contract's.
				want, got = created["exposedPorts"], got.(map[string]any)["exposedPorts"]
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s = %s, the pinned CLI was given %s", step.Name, rec.Body, bind(string(step.Response)))
			}
		case rec.Body.Len() != 0:
			t.Errorf("%s: a %d carries no body, got %q", step.Name, rec.Code, rec.Body)
		}
		if anonymous := do(t, handler, step.Request.Method, path, "", body); anonymous.Code != http.StatusUnauthorized {
			t.Errorf("%s with no credential = %d %s, want 401", step.Name, anonymous.Code, anonymous.Body)
		}
	}
}

// portsStep is one request of the CLI ports contract.
type portsStep struct {
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Query  string         `json:"query"`
	Body   map[string]any `json:"body"`
	Status int            `json:"status"`
}

func decodeAny(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	return v
}

// exposeUntil exposes ports from 20000 up until the sandbox exposes n.
func exposeUntil(t *testing.T, h http.Handler, id string, n int) {
	t.Helper()
	for port := 20000; ; port++ {
		rec := do(t, h, http.MethodGet, "/v1/sandboxes/"+id+"/ports?ownerId=tea-bex", testToken, "")
		var ports []json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &ports); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list = %d %s", rec.Code, rec.Body)
		}
		if len(ports) >= n {
			return
		}
		if rec := do(t, h, http.MethodPut, fmt.Sprintf("/v1/sandboxes/%s/ports/%d?ownerId=tea-bex", id, port), testToken, ""); rec.Code != http.StatusOK {
			t.Fatalf("expose %d = %d %s", port, rec.Code, rec.Body)
		}
	}
}

// w22/m939: Render's SDKs' ports calls, as
// internal/sandbox/testdata/sdk-v1.18.0-contract.json records them (ports),
// go through the composed server and each answers a status the SDK accepts
// with the schema it parses: the create's answer and a get carry the exposed
// ports, a list is a plain array, an expose of an exposed port is the same
// URL, and a hide of a port that is not exposed succeeds. The two codes the
// SDKs raise a named class on survive bex-api's Render error-code filter,
// which strips every other code from these routes: a read of a port that is
// not exposed answers port_not_exposed, and an expose past the limit answers
// port_limit_exceeded with limit and usage at the top of the body, the whole
// sandboxPortLimitError Python's parser needs before it raises
// PortLimitExceededError.
func TestSDKPortsCallsAreServed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.18.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	type request struct {
		Method  string          `json:"method"`
		Path    string          `json:"path"`
		Body    json.RawMessage `json:"body"`
		Success []int           `json:"success"`
	}
	var c struct {
		Ports struct {
			Schemas struct {
				ExposedPort struct {
					Required []string `json:"required"`
				} `json:"sandboxExposedPort"`
				LimitError struct {
					Required []string `json:"required"`
				} `json:"sandboxPortLimitError"`
			} `json:"schemas"`
			Requests map[string]request `json:"requests"`
			Codes    []struct {
				Code   string `json:"code"`
				Status int    `json:"status"`
				Limit  int    `json:"limit"`
			} `json:"codes"`
		} `json:"ports"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	want := []string{"create(exposePorts)", "ports.expose", "ports.get", "ports.hide", "ports.list"}
	if got := slices.Sorted(maps.Keys(c.Ports.Requests)); !slices.Equal(got, want) {
		t.Fatalf("the contract's ports requests are %v, this test replays %v", got, want)
	}
	codes := map[string]int{}
	limit := 0
	for _, row := range c.Ports.Codes {
		codes[row.Code] = row.Status
		if row.Code == sandbox.CodePortLimitExceeded {
			limit = row.Limit
		}
	}
	if len(codes) != 2 || codes[sandbox.CodePortNotExposed] != http.StatusNotFound || codes[sandbox.CodePortLimitExceeded] != http.StatusConflict || limit != sandbox.MaxExposedPorts {
		t.Fatalf("the contract's port codes are %v (limit %d)", c.Ports.Codes, limit)
	}

	handler := portsServer(t)
	vars := map[string]string{"$OWNER": "tea-bex"}
	send := func(name, port string) *httptest.ResponseRecorder {
		t.Helper()
		r := c.Ports.Requests[name]
		bind := strings.NewReplacer("$OWNER", vars["$OWNER"], "$SANDBOX", vars["$SANDBOX"], "$PORT", port).Replace
		rec := do(t, handler, r.Method, "/v1"+bind(r.Path), testToken, bind(string(r.Body)))
		if anonymous := do(t, handler, r.Method, "/v1"+bind(r.Path), "", bind(string(r.Body))); anonymous.Code != http.StatusUnauthorized {
			t.Errorf("%s with no credential = %d %s, want 401", name, anonymous.Code, anonymous.Body)
		}
		return rec
	}
	accept := func(name string, rec *httptest.ResponseRecorder) {
		t.Helper()
		if !slices.Contains(c.Ports.Requests[name].Success, rec.Code) {
			t.Fatalf("%s = %d %s, which the SDK does not accept (%v)", name, rec.Code, rec.Body, c.Ports.Requests[name].Success)
		}
	}
	exposedPort := func(raw json.RawMessage) map[string]any {
		t.Helper()
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		for _, key := range c.Ports.Schemas.ExposedPort.Required {
			if _, ok := p[key]; !ok {
				t.Errorf("exposed port %s lacks %s", raw, key)
			}
		}
		return p
	}
	url := func(port int) string { return fmt.Sprintf("https://%s--%d.%s", vars["$SANDBOX"], port, portsDomain) }

	created := send("create(exposePorts)", "")
	accept("create(exposePorts)", created)
	var box struct {
		ID           string            `json:"id"`
		ExposedPorts []json.RawMessage `json:"exposedPorts"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &box); err != nil || box.ID == "" || len(box.ExposedPorts) != 1 {
		t.Fatalf("create = %s, want the sandbox with its one exposed port", created.Body)
	}
	vars["$SANDBOX"] = box.ID
	if p := exposedPort(box.ExposedPorts[0]); p["port"] != float64(8080) || p["protocol"] != "tcp" || p["url"] != url(8080) {
		t.Fatalf("the create's port = %v, want 8080 at %s", p, url(8080))
	}
	read := do(t, handler, http.MethodGet, "/v1/sandboxes/"+box.ID+"?ownerId=tea-bex", testToken, "")
	if !strings.Contains(read.Body.String(), `"exposedPorts":[{"protocol":"tcp","port":8080,"url":"`+url(8080)+`"}]`) {
		t.Errorf("get = %d %s, want the sandbox with its exposed port", read.Code, read.Body)
	}

	got := send("ports.get", "8080")
	accept("ports.get", got)
	if p := exposedPort(got.Body.Bytes()); p["url"] != url(8080) {
		t.Errorf("get = %s, want %s", got.Body, url(8080))
	}
	first, again := send("ports.expose", "3000"), send("ports.expose", "3000")
	accept("ports.expose", first)
	accept("ports.expose", again)
	if first.Body.String() != again.Body.String() || exposedPort(first.Body.Bytes())["url"] != url(3000) {
		t.Errorf("expose twice = %s then %s, want %s both times", first.Body, again.Body, url(3000))
	}
	listed := send("ports.list", "")
	accept("ports.list", listed)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || len(items) != 2 ||
		exposedPort(items[0])["port"] != float64(3000) || exposedPort(items[1])["port"] != float64(8080) {
		t.Fatalf("list = %s, want a plain array of 3000 and 8080", listed.Body)
	}
	for range 2 {
		hidden := send("ports.hide", "3000")
		accept("ports.hide", hidden)
		if hidden.Body.Len() != 0 {
			t.Errorf("hide = %q, want no body", hidden.Body)
		}
	}

	notExposed := send("ports.get", "3000")
	var refusal map[string]any
	_ = json.Unmarshal(notExposed.Body.Bytes(), &refusal)
	if notExposed.Code != codes[sandbox.CodePortNotExposed] || refusal["code"] != sandbox.CodePortNotExposed || refusal["message"] == "" {
		t.Errorf("a get of a hidden port = %d %s, want %d %s", notExposed.Code, notExposed.Body, codes[sandbox.CodePortNotExposed], sandbox.CodePortNotExposed)
	}

	exposeUntil(t, handler, box.ID, limit)
	past := send("ports.expose", "9000")
	refusal = nil
	if err := json.Unmarshal(past.Body.Bytes(), &refusal); err != nil || past.Code != codes[sandbox.CodePortLimitExceeded] {
		t.Fatalf("an expose past the limit = %d %s", past.Code, past.Body)
	}
	for _, key := range c.Ports.Schemas.LimitError.Required {
		if _, ok := refusal[key]; !ok {
			t.Errorf("the limit refusal %s lacks %s, so Python raises ClientError, not PortLimitExceededError", past.Body, key)
		}
	}
	if refusal["code"] != sandbox.CodePortLimitExceeded || refusal["limit"] != float64(limit) || refusal["usage"] != float64(limit) {
		t.Errorf("the limit refusal = %s, want %s with limit and usage %d", past.Body, sandbox.CodePortLimitExceeded, limit)
	}

	// invalid_port is in Render's errorCode enum since its 2026-12-14
	// document, so it stays on these routes (round 14, w2/m1156).
	invalid := send("ports.expose", "0")
	if invalid.Code != http.StatusBadRequest || !strings.Contains(invalid.Body.String(), `"code":"invalid_port"`) {
		t.Errorf("an expose of port 0 = %d %s, want 400 invalid_port", invalid.Code, invalid.Body)
	}
}

// w6/298: a create whose exposedPorts breaks Render's sandboxPorts schema is
// Render's 400 invalid_port ("exposed_ports lists more than 10 ports, or an
// entry has a protocol other than tcp, a missing port or one outside 1-65535,
// or a port that another entry repeats"). The Render request gate refuses the
// list before the Service, so it answers with the Service's words, not a bare
// 400 without a code, and nothing is created. More than 10 is this 400, not
// the expose's 409 port_limit_exceeded.
func TestCreateSandboxRefusesMalformedExposedPortsWithInvalidPort(t *testing.T) {
	handler := portsServer(t)
	eleven := make([]string, 0, sandbox.MaxExposedPorts+1)
	for port := range sandbox.MaxExposedPorts + 1 {
		eleven = append(eleven, fmt.Sprintf(`{"protocol":"tcp","port":%d}`, 3000+port))
	}
	for _, tc := range []struct{ name, ports, message string }{
		{"eleven ports", "[" + strings.Join(eleven, ",") + "]", "at most 10 ports; 11 were given"},
		{"udp", `[{"protocol":"udp","port":8080}]`, `port 8080: protocol is not supported; only "tcp" is`},
		{"a missing port", `[{"protocol":"tcp"}]`, "port 0 is outside the supported range"},
		{"port 0", `[{"protocol":"tcp","port":0}]`, "port 0 is outside the supported range"},
		{"port 65536", `[{"protocol":"tcp","port":65536}]`, "port 65536 is outside the supported range"},
		{"a port twice", `[{"protocol":"tcp","port":8080},{"protocol":"tcp","port":8080}]`, "port 8080 is listed more than once"},
		{"a missing protocol", `[{"port":8080}]`, "exposedPorts must list at most 10 entries"},
		{"a port that is no integer", `[{"protocol":"tcp","port":"8080"}]`, "exposedPorts must list at most 10 entries"},
	} {
		rec := do(t, handler, http.MethodPost, "/v1/sandboxes", testToken, `{"ownerId":"tea-bex","exposedPorts":`+tc.ports+`}`)
		var body struct{ Code, Message string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusBadRequest ||
			body.Code != sandbox.CodeSandboxPortInvalid || !strings.Contains(body.Message, tc.message) {
			t.Errorf("create with %s = %d %s, want 400 %s saying %q", tc.name, rec.Code, rec.Body, sandbox.CodeSandboxPortInvalid, tc.message)
		}
	}
	listed := do(t, handler, http.MethodGet, "/v1/sandboxes?ownerId=tea-bex", testToken, "")
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), `"id":"sbx-`) {
		t.Errorf("after the refused creates the list = %d %s, want no sandbox", listed.Code, listed.Body)
	}
	if ok := do(t, handler, http.MethodPost, "/v1/sandboxes", testToken, `{"ownerId":"tea-bex","exposedPorts":[{"protocol":"tcp","port":8080}]}`); ok.Code != http.StatusCreated {
		t.Errorf("a create with one tcp port = %d %s, want 201", ok.Code, ok.Body)
	}
	if listed := do(t, handler, http.MethodGet, "/v1/sandboxes?ownerId=tea-bex", testToken, ""); !strings.Contains(listed.Body.String(), `"id":"sbx-`) {
		t.Errorf("after a create the list = %d %s, want the sandbox", listed.Code, listed.Body)
	}
}
