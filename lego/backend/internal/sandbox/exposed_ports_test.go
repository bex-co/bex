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

package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/graphql-go/graphql"
)

// w22/m939: Render's sandbox ports API on the Service and its three surfaces.

const (
	portsTestSbx    = "sbx-d4mvfo6vpot3h9ff2aaa"
	portsTestDomain = "ports.bex.test"
)

type exposedPortsFixture struct {
	*idleFixture
	ports *exposedSet
	mux   *http.ServeMux
}

// newExposedPortsFixture serves sandbox URLs under portsTestDomain, with one
// sandbox of tea-a, owned by the caller, in state.
func newExposedPortsFixture(t *testing.T, state string) *exposedPortsFixture {
	t.Helper()
	f := &exposedPortsFixture{idleFixture: newIdleFixture(t), ports: newExposedSet(), mux: http.NewServeMux()}
	f.svc.ExposedPorts, f.svc.PortsDomain, f.svc.PortRevokeWait = f.ports, portsTestDomain, time.Millisecond
	f.svc.Templates = map[string]Template{"node": {Image: "node:20", Entrypoint: []string{"sh"}, CPU: "500m", Memory: "512Mi"}}
	f.svc.DefaultTemplate = "node"
	f.svc.RegisterREST(f.mux)
	if state != "" {
		f.os.add("os-1", state, f.now.Add(-time.Minute), "900", map[string]string{metadataPublicID: portsTestSbx})
	}
	return f
}

func (f *exposedPortsFixture) do(method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil).WithContext(callerCtx()))
	return rec
}

func (f *exposedPortsFixture) port(method string, port any) *httptest.ResponseRecorder {
	return f.do(method, fmt.Sprintf("/v1/sandboxes/%s/ports/%v?ownerId=tea-a", portsTestSbx, port))
}

func (f *exposedPortsFixture) list(t *testing.T) []ExposedPort {
	t.Helper()
	rec := f.do(http.MethodGet, "/v1/sandboxes/"+portsTestSbx+"/ports?ownerId=tea-a")
	var out []ExposedPort
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out == nil {
		t.Fatalf("list = %d %s, want 200 and an array", rec.Code, rec.Body)
	}
	return out
}

func portView(port int) ExposedPort {
	return ExposedPort{Protocol: PortProtocolTCP, Port: port, URL: fmt.Sprintf("https://%s--%d.%s", portsTestSbx, port, portsTestDomain)}
}

func decodePort(t *testing.T, rec *httptest.ResponseRecorder) ExposedPort {
	t.Helper()
	var p ExposedPort
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("= %d %s, want 200 and a port", rec.Code, rec.Body)
	}
	return p
}

// A port is exposed at its URL, exposing it again is the same URL, a read of
// it is that port, the list is the set lowest port first, and a hide removes
// it and succeeds again once it is gone, after which a read is Render's 404
// port_not_exposed.
func TestPortVerbsFollowRendersContract(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	if got := f.list(t); len(got) != 0 {
		t.Fatalf("a new sandbox exposes %v, want none", got)
	}
	for _, port := range []int{8080, 3000, 8080} {
		if got := decodePort(t, f.port(http.MethodPut, port)); got != portView(port) {
			t.Fatalf("expose %d = %+v, want %+v", port, got, portView(port))
		}
	}
	if got := decodePort(t, f.port(http.MethodGet, 3000)); got != portView(3000) {
		t.Fatalf("get 3000 = %+v", got)
	}
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(3000), portView(8080)}) {
		t.Fatalf("list = %+v, want 3000 then 8080", got)
	}
	for range 2 {
		if rec := f.port(http.MethodDelete, 3000); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Fatalf("hide = %d %q, want 204 and no body", rec.Code, rec.Body)
		}
	}
	rec := f.port(http.MethodGet, 3000)
	if _, code, msg := errorBody(t, rec); rec.Code != http.StatusNotFound || code != CodePortNotExposed || !strings.Contains(msg, "3000") {
		t.Fatalf("get of a hidden port = %d %s, want 404 %s", rec.Code, rec.Body, CodePortNotExposed)
	}
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(8080)}) {
		t.Fatalf("list after the hide = %+v", got)
	}
	// The hidden port no longer resolves at the edge; the other still does.
	if _, err := f.ports.ExposedSandboxPort(context.Background(), portsTestSbx, 3000); err == nil {
		t.Error("the hidden port still resolves")
	}
	if got, err := f.ports.ExposedSandboxPort(context.Background(), portsTestSbx, 8080); err != nil || got.Workspace != "tea-a" {
		t.Errorf("8080 resolves to %+v, %v; want tea-a", got, err)
	}
}

// A port Render would refuse is a 400 on every verb; nothing is written.
func TestPortVerbsRefuseAPortOutsideTheRange(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	for _, port := range []any{0, -1, 65536, "http"} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			rec := f.port(method, port)
			if _, code, _ := errorBody(t, rec); rec.Code != http.StatusBadRequest || code != CodeSandboxPortInvalid {
				t.Errorf("%s port %v = %d %s, want 400 %s", method, port, rec.Code, rec.Body, CodeSandboxPortInvalid)
			}
		}
	}
	if got := f.list(t); len(got) != 0 {
		t.Fatalf("refused exposes wrote %v", got)
	}
}

// Render's limit: a sandbox exposes at most 10 ports, and an expose past it is
// 409 port_limit_exceeded whose body carries limit and usage beside the
// message and code (sandboxPortLimitError). An exposed port at the limit is
// still its URL, and a hide makes room.
func TestExposePastTheLimitIsRendersConflict(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	for port := 3000; port < 3000+MaxExposedPorts; port++ {
		decodePort(t, f.port(http.MethodPut, port))
	}
	rec := f.port(http.MethodPut, 9000)
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Limit   *int   `json:"limit"`
		Usage   *int   `json:"usage"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusConflict || body.Code != CodePortLimitExceeded ||
		body.Limit == nil || *body.Limit != MaxExposedPorts || body.Usage == nil || *body.Usage != MaxExposedPorts || body.Message == "" {
		t.Fatalf("an eleventh port = %d %s, want 409 %s with limit and usage 10", rec.Code, rec.Body, CodePortLimitExceeded)
	}
	if got := decodePort(t, f.port(http.MethodPut, 3000)); got != portView(3000) {
		t.Fatalf("an exposed port at the limit = %+v", got)
	}
	f.port(http.MethodDelete, 3000)
	if got := decodePort(t, f.port(http.MethodPut, 9000)); got != portView(9000) {
		t.Fatalf("an expose after a hide = %+v", got)
	}
}

// A suspended sandbox's ports can be exposed, and they stay through its
// resume, as Render's "if the sandbox is suspended, the change applies when it
// resumes". The sandbox's read carries them.
func TestASuspendedSandboxKeepsAndTakesPorts(t *testing.T) {
	f := newExposedPortsFixture(t, "Paused")
	decodePort(t, f.port(http.MethodPut, 8080))
	f.os.set("os-1", func(b *fakeBox) { b.state = "Running" })
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(8080)}) {
		t.Fatalf("after the resume = %+v, want 8080", got)
	}
	rec := f.do(http.MethodGet, "/v1/sandboxes/"+portsTestSbx+"?ownerId=tea-a")
	var box Sandbox
	if err := json.Unmarshal(rec.Body.Bytes(), &box); err != nil || box.ExposedPorts == nil || !slices.Equal(*box.ExposedPorts, []ExposedPort{portView(8080)}) {
		t.Fatalf("get = %d %s, want exposedPorts [8080]", rec.Code, rec.Body)
	}
}

// The suspend and resume verbs leave the exposed set alone, and an expose and
// a hide taken while the sandbox is suspended are what the edge serves once it
// resumes (Render's ports.expose: "If the specified sandbox is currently
// suspended, this change takes effect when the sandbox resumes"; w33/m956).
func TestPortChangesWhileSuspendedApplyOnResume(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	f.svc.Keys = &byIDKeys{keys: map[string]string{"tea-a": "key-a"}}
	pod := portPod("os-1-0", portsTestSbx, "10.0.0.7", true, nil)
	pod.Namespace = store.SandboxNamespace("tea-a")
	f.svc.Pods = podReader(t, pod)
	resolve := func(port int) (sandboxhost.Target, error) {
		return f.svc.resolvePort(context.Background(), portsTestSbx, port, false)
	}

	decodePort(t, f.port(http.MethodPut, 8080))
	if rec := f.do(http.MethodPost, "/v1/sandboxes/"+portsTestSbx+"/suspend?ownerId=tea-a"); rec.Code != http.StatusAccepted {
		t.Fatalf("suspend = %d %s", rec.Code, rec.Body)
	}
	f.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(8080)}) {
		t.Fatalf("suspended = %+v, want 8080 kept", got)
	}

	decodePort(t, f.port(http.MethodPut, 3000))
	if rec := f.port(http.MethodDelete, 8080); rec.Code != http.StatusNoContent {
		t.Fatalf("hide 8080 while suspended = %d %s", rec.Code, rec.Body)
	}
	if target, err := resolve(3000); err != nil || target.Serves() || target.Status != string(StatusSuspended) {
		t.Fatalf("3000 while suspended = %+v, %v; want the 503 of a suspended sandbox", target, err)
	}

	if rec := f.do(http.MethodPost, "/v1/sandboxes/"+portsTestSbx+"/resume?ownerId=tea-a"); rec.Code >= http.StatusMultipleChoices {
		t.Fatalf("resume = %d %s", rec.Code, rec.Body)
	}
	f.os.set("os-1", func(b *fakeBox) { b.state = "Running" })
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(3000)}) {
		t.Fatalf("after the resume = %+v, want 3000 only", got)
	}
	if target, err := resolve(3000); err != nil || !target.Serves() || target.PodIP != "10.0.0.7" {
		t.Fatalf("3000 after the resume = %+v, %v; want the resumed pod", target, err)
	}
	if _, err := resolve(8080); !errors.Is(err, errPortNotExposed) {
		t.Fatalf("8080, hidden while suspended, resolves after the resume: %v", err)
	}
}

// A hide of a running sandbox's port answers once the edge can no longer
// serve it (Render: it "returns only after routing to the port is revoked");
// a suspended sandbox serves nothing, so its hide does not wait.
func TestHideWaitsForTheEdgeOnlyWhileTheSandboxRuns(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	f.svc.PortRevokeWait = 50 * time.Millisecond
	decodePort(t, f.port(http.MethodPut, 8080))
	start := time.Now()
	f.port(http.MethodDelete, 8080)
	if waited := time.Since(start); waited < f.svc.PortRevokeWait {
		t.Fatalf("a running sandbox's hide answered after %v, before the edge's %v", waited, f.svc.PortRevokeWait)
	}

	f.svc.PortRevokeWait = 5 * time.Second
	decodePort(t, f.port(http.MethodPut, 8080))
	f.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
	start = time.Now()
	f.port(http.MethodDelete, 8080)
	if waited := time.Since(start); waited >= time.Second {
		t.Fatalf("a suspended sandbox's hide waited %v", waited)
	}
}

// A terminate deletes the sandbox's ports with it.
func TestTerminateDropsTheSandboxsPorts(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	decodePort(t, f.port(http.MethodPut, 8080))
	if rec := f.do(http.MethodPost, "/v1/sandboxes/"+portsTestSbx+"/terminate?ownerId=tea-a"); rec.Code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", rec.Code, rec.Body)
	}
	if ports, _ := f.ports.SandboxExposedPorts(context.Background(), "tea-a", portsTestSbx); len(ports) != 0 {
		t.Fatalf("a terminated sandbox still exposes %v", ports)
	}
}

// An ended sandbox exposes nothing, even where the sweeper ended it and its
// rows remain.
func TestAnEndedSandboxExposesNothing(t *testing.T) {
	f := newExposedPortsFixture(t, "")
	for _, status := range []Status{StatusTerminated, StatusErrored} {
		box := Sandbox{ID: portsTestSbx, Workspace: "tea-a", Status: status}
		if _, _, err := f.ports.ExposeSandboxPort(context.Background(), "tea-a", portsTestSbx, 8080, MaxExposedPorts); err != nil {
			t.Fatal(err)
		}
		got, err := f.svc.withExposedPorts(context.Background(), box)
		if err != nil || got.ExposedPorts == nil || len(*got.ExposedPorts) != 0 {
			t.Fatalf("a %s sandbox's read = %+v, %v; want an empty exposedPorts", status, got.ExposedPorts, err)
		}
	}
}

// A create's exposedPorts are exposed before the sandbox starts and listed on
// its answer, lowest first; a create without them, as a restore from a
// snapshot is, exposes none. A create whose start fails keeps none.
func TestCreateExposesItsPorts(t *testing.T) {
	f := newExposedPortsFixture(t, "")
	box, err := f.svc.Create(callerCtx(), CreateRequest{ExposedPorts: []PortRequest{{Protocol: "tcp", Port: 8080}, {Port: 6080}}})
	if err != nil {
		t.Fatal(err)
	}
	url := func(port int) string { return fmt.Sprintf("https://%s--%d.%s", box.ID, port, portsTestDomain) }
	want := []ExposedPort{{PortProtocolTCP, 6080, url(6080)}, {PortProtocolTCP, 8080, url(8080)}}
	if box.ExposedPorts == nil || !slices.Equal(*box.ExposedPorts, want) {
		t.Fatalf("create answered ports %+v, want %+v", box.ExposedPorts, want)
	}
	if ports, _ := f.ports.SandboxExposedPorts(context.Background(), "tea-a", box.ID); !slices.Equal(ports, []int{6080, 8080}) {
		t.Fatalf("the store holds %v", ports)
	}

	plain, err := f.svc.Create(callerCtx(), CreateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if plain.ExposedPorts == nil || len(*plain.ExposedPorts) != 0 {
		t.Fatalf("a create without ports answered %+v, want an empty exposedPorts", plain.ExposedPorts)
	}

	f.os.mu.Lock()
	f.os.createStatus, f.os.createBody = http.StatusInternalServerError, `{"code":"boom","message":"boom"}`
	f.os.mu.Unlock()
	if _, err := f.svc.Create(callerCtx(), CreateRequest{ExposedPorts: []PortRequest{{Port: 7000}}}); err == nil {
		t.Fatal("the create succeeded on a failed start")
	}
	f.ports.mu.Lock()
	defer f.ports.mu.Unlock()
	for key := range f.ports.ports {
		if strings.HasSuffix(key, ":7000") {
			t.Fatalf("a failed create left the port %s", key)
		}
	}
}

// A create's exposedPorts follow Render's sandboxPorts schema, and a
// deployment that serves no sandbox URL refuses them by name; neither reaches
// the runtime.
func TestCreateRefusesPortsItCannotServe(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ports []PortRequest
		code  string
	}{
		{"a port out of range", []PortRequest{{Port: 0}}, CodeSandboxPortInvalid},
		{"a port twice", []PortRequest{{Port: 8080}, {Port: 8080}}, CodeSandboxPortInvalid},
		{"udp", []PortRequest{{Protocol: "udp", Port: 8080}}, CodeSandboxPortInvalid},
		{"eleven ports", func() []PortRequest {
			out := []PortRequest{}
			for port := range MaxExposedPorts + 1 {
				out = append(out, PortRequest{Port: 3000 + port})
			}
			return out
		}(), CodeSandboxPortInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := refusingUpstream(t)
			svc.ExposedPorts, svc.PortsDomain = newExposedSet(), portsTestDomain
			_, err := svc.Create(callerCtx(), CreateRequest{Template: "node", ExposedPorts: tc.ports})
			wantCode(t, err, tc.code)
		})
	}
	svc := refusingUpstream(t)
	_, err := svc.Create(callerCtx(), CreateRequest{Template: "node", ExposedPorts: []PortRequest{{Port: 8080}}})
	wantCode(t, err, CodeSandboxIngressNotFound)
}

// A deployment that serves no sandbox URL answers every ports verb with a
// named 404, as Render answers a workspace that "can't use sandbox ingress",
// and its sandbox reads carry no exposedPorts. An agent session's sandbox has
// no public ports and is not found.
func TestPortVerbsNeedSandboxURLsAndAnOrdinarySandbox(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	f.svc.PortsDomain = ""
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		rec := f.port(method, 8080)
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusNotFound || code != CodeSandboxIngressNotFound {
			t.Errorf("%s without sandbox URLs = %d %s", method, rec.Code, rec.Body)
		}
	}
	if rec := f.do(http.MethodGet, "/v1/sandboxes/"+portsTestSbx+"?ownerId=tea-a"); strings.Contains(rec.Body.String(), "exposedPorts") {
		t.Errorf("get without sandbox URLs = %s, want no exposedPorts", rec.Body)
	}

	f = newExposedPortsFixture(t, "")
	f.os.add("os-agent", "Running", f.now, "900", map[string]string{metadataPublicID: portsTestSbx, agentsession.LabelSession: "ags-a"})
	if rec := f.port(http.MethodPut, 8080); rec.Code != http.StatusNotFound {
		t.Errorf("expose on an agent session's sandbox = %d %s, want 404", rec.Code, rec.Body)
	}
}

// GraphQL and MCP answer the ports verbs as REST does, with the same codes.
func TestPortVerbsAgreeAcrossGraphQLAndMCP(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	gql := newGQLDriver(t, f.svc)
	vars := map[string]any{"id": portsTestSbx}
	exposed := gql.run("exposeSandboxPort", `mutation($id: String!) { exposeSandboxPort(id: $id, port: 8080, ownerId: "tea-a") { protocol port url } }`, vars)
	if want := map[string]any{"protocol": "tcp", "port": 8080, "url": portView(8080).URL}; fmt.Sprint(exposed.Raw["result"]) != fmt.Sprint(want) {
		t.Fatalf("GraphQL expose = %+v, want %v", exposed, want)
	}
	read := gql.run("sandbox", `query($id: String!) { sandbox(id: $id) { exposedPorts { port url } } }`, vars)
	if !strings.Contains(fmt.Sprint(read.Raw["result"]), portView(8080).URL) {
		t.Fatalf("GraphQL sandbox.exposedPorts = %+v", read)
	}
	if got := gql.run("exposeSandboxPort", `mutation($id: String!) { exposeSandboxPort(id: $id, port: 0) { url } }`, vars); got.Code != CodeSandboxPortInvalid {
		t.Fatalf("GraphQL expose of port 0 = %+v", got)
	}

	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	for port := 3000; port < 3000+MaxExposedPorts-1; port++ {
		if got := mcpd.call("expose_sandbox_port", map[string]any{"id": portsTestSbx, "port": port}); got.Code != "" {
			t.Fatalf("MCP expose %d = %+v", port, got)
		}
	}
	var listed listSandboxPortsResult
	raw, _ := json.Marshal(mcpd.call("list_sandbox_ports", map[string]any{"id": portsTestSbx}).Raw["result"])
	if err := json.Unmarshal(raw, &listed); err != nil || len(listed.Ports) != MaxExposedPorts || listed.Ports[MaxExposedPorts-1] != portView(8080) {
		t.Fatalf("MCP list = %s", raw)
	}
	if got := mcpd.call("expose_sandbox_port", map[string]any{"id": portsTestSbx, "port": 9000}); got.Code != CodePortLimitExceeded {
		t.Fatalf("MCP expose past the limit = %+v", got)
	}
	if got := mcpd.call("hide_sandbox_port", map[string]any{"id": portsTestSbx, "port": 8080}); got.Code != "" {
		t.Fatalf("MCP hide = %+v", got)
	}
	if got := gql.run("hideSandboxPort", `mutation($id: String!) { hideSandboxPort(id: $id, port: 3000) }`, vars); got.Code != "" {
		t.Fatalf("GraphQL hide = %+v", got)
	}
	if got := f.list(t); len(got) != MaxExposedPorts-2 {
		t.Fatalf("after both hides the sandbox exposes %d ports, want %d", len(got), MaxExposedPorts-2)
	}
}

// Render reserves no port, and since w22/m957 neither does bex: 44772, where
// OpenSandbox's execd listened in a sandbox created before then, is exposed,
// read, listed and hidden like any other port on REST, GraphQL and MCP, and a
// create on each of them takes it and answers its URL.
func TestEverySurfaceTakesPort44772(t *testing.T) {
	const port = sandboxhost.ExecdPort
	f := newExposedPortsFixture(t, "Running")
	if got := decodePort(t, f.port(http.MethodPut, port)); got != portView(port) {
		t.Fatalf("REST expose %d = %+v, want %+v", port, got, portView(port))
	}
	if got := decodePort(t, f.port(http.MethodGet, port)); got != portView(port) {
		t.Fatalf("REST get %d = %+v", port, got)
	}
	if got := f.list(t); !slices.Equal(got, []ExposedPort{portView(port)}) {
		t.Fatalf("REST list = %+v, want %d alone", got, port)
	}
	if rec := f.port(http.MethodDelete, port); rec.Code != http.StatusNoContent {
		t.Fatalf("REST hide %d = %d %s", port, rec.Code, rec.Body)
	}
	gql := newGQLDriver(t, f.svc)
	got := gql.run("exposeSandboxPort", `mutation($id: String!) { exposeSandboxPort(id: $id, port: 44772, ownerId: "tea-a") { url } }`,
		map[string]any{"id": portsTestSbx})
	if got.Code != "" || !strings.Contains(fmt.Sprint(got.Raw["result"]), portView(port).URL) {
		t.Fatalf("GraphQL expose %d = %+v", port, got)
	}
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	if got := mcpd.call("hide_sandbox_port", map[string]any{"id": portsTestSbx, "port": port}); got.Code != "" {
		t.Fatalf("MCP hide %d = %+v", port, got)
	}
	if got := mcpd.call("expose_sandbox_port", map[string]any{"id": portsTestSbx, "port": port}); got.Code != "" ||
		!strings.Contains(fmt.Sprint(got.Raw["result"]), portView(port).URL) {
		t.Fatalf("MCP expose %d = %+v", port, got)
	}

	served := fmt.Sprintf("--%d.%s", port, portsTestDomain)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes",
		strings.NewReader(`{"exposedPorts":[{"protocol":"tcp","port":44772}]}`)).WithContext(callerCtx()))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), served) {
		t.Fatalf("REST create with %d = %d %s, want 201 and its URL", port, rec.Code, rec.Body)
	}
	created := gql.run("createSandbox", `mutation { createSandbox(exposedPorts: [{port: 44772}]) { id exposedPorts { port url } } }`, nil)
	if created.Code != "" || !strings.Contains(fmt.Sprint(created.Raw["result"]), served) {
		t.Fatalf("GraphQL create with %d = %+v", port, created)
	}
	spawned := mcpd.call("spawn_sandbox", map[string]any{"exposedPorts": []any{map[string]any{"protocol": "tcp", "port": port}}})
	if spawned.Code != "" || !strings.Contains(fmt.Sprint(spawned.Raw["result"]), served) {
		t.Fatalf("MCP spawn with %d = %+v", port, spawned)
	}
}

// createPorts reads Render's sandboxPorts: an omitted protocol is tcp.
func TestCreatePortsTakesAnOmittedProtocolAsTCP(t *testing.T) {
	ports, err := createPorts([]PortRequest{{Port: 8080}, {Protocol: "tcp", Port: 6080}})
	if err != nil || !slices.Equal(ports, []int{8080, 6080}) {
		t.Fatalf("= %v, %v", ports, err)
	}
	_, err = createPorts([]PortRequest{{Protocol: "TCP", Port: 8080}})
	wantCode(t, err, CodeSandboxPortInvalid)
}

// failingPortWrites is an exposed set whose writes the store does not take.
type failingPortWrites struct{ ExposedPortStore }

func (failingPortWrites) ExposeSandboxPort(context.Context, string, string, int, int) (int, bool, error) {
	return 0, false, errors.New("connection reset")
}

func (failingPortWrites) HideSandboxPort(context.Context, string, string, int) (bool, error) {
	return false, errors.New("connection reset")
}

// Each refusal of a ports operation carries the code Render's 2026-12-14
// OpenAPI documents for it (round 14, w2/m1156), on REST, and the same code on
// GraphQL and MCP: invalid_port for a port outside 1-65535,
// sandbox_ingress_not_found for a sandbox that is not there (missing, ended or
// another workspace's) and port_routing_unavailable, a 503, for a write the
// store did not take.
func TestPortRefusalsCarryRendersCodes(t *testing.T) {
	f := newExposedPortsFixture(t, "Running")
	for _, tc := range []struct {
		name, method, path string
		status             int
		code               string
	}{
		{"get of port 0", http.MethodGet, "/ports/0", http.StatusBadRequest, "invalid_port"},
		{"expose of port 65536", http.MethodPut, "/ports/65536", http.StatusBadRequest, "invalid_port"},
		{"hide of port abc", http.MethodDelete, "/ports/abc", http.StatusBadRequest, "invalid_port"},
	} {
		rec := f.do(tc.method, "/v1/sandboxes/"+portsTestSbx+tc.path+"?ownerId=tea-a")
		if _, code, _ := errorBody(t, rec); rec.Code != tc.status || code != tc.code {
			t.Errorf("%s = %d %s, want %d %s", tc.name, rec.Code, rec.Body, tc.status, tc.code)
		}
	}

	// A sandbox that is not there, on all four routes.
	missing := "sbx-d4mvfo6vpot3h9ff2zzz"
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/ports"}, {http.MethodGet, "/ports/8080"}, {http.MethodPut, "/ports/8080"}, {http.MethodDelete, "/ports/8080"},
	} {
		rec := f.do(route.method, "/v1/sandboxes/"+missing+route.path+"?ownerId=tea-a")
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusNotFound || code != "sandbox_ingress_not_found" {
			t.Errorf("%s %s of a missing sandbox = %d %s, want 404 sandbox_ingress_not_found", route.method, route.path, rec.Code, rec.Body)
		}
	}
	// Another member's sandbox, which the caller may not see: "isn't visible
	// to the caller" is the same 404.
	hidden := "sbx-d4mvfo6vpot3h9ff2bbb"
	f.os.add("os-other", "Running", f.now.Add(-time.Minute), "900", map[string]string{metadataPublicID: hidden, metadataOwner: "id-b"})
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/ports"}, {http.MethodGet, "/ports/8080"}, {http.MethodPut, "/ports/8080"}, {http.MethodDelete, "/ports/8080"},
	} {
		rec := f.do(route.method, "/v1/sandboxes/"+hidden+route.path+"?ownerId=tea-a")
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusNotFound || code != "sandbox_ingress_not_found" {
			t.Errorf("%s %s of another member's sandbox = %d %s, want 404 sandbox_ingress_not_found", route.method, route.path, rec.Code, rec.Body)
		}
	}
	// A terminated one: "has terminated" is the same 404.
	if rec := f.do(http.MethodPost, "/v1/sandboxes/"+portsTestSbx+"/terminate?ownerId=tea-a"); rec.Code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s", rec.Code, rec.Body)
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/ports"}, {http.MethodGet, "/ports/8080"}, {http.MethodPut, "/ports/8080"}, {http.MethodDelete, "/ports/8080"},
	} {
		rec := f.do(route.method, "/v1/sandboxes/"+portsTestSbx+route.path+"?ownerId=tea-a")
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusNotFound || code != "sandbox_ingress_not_found" {
			t.Errorf("%s %s of a terminated sandbox = %d %s, want 404 sandbox_ingress_not_found", route.method, route.path, rec.Code, rec.Body)
		}
	}

	// GraphQL, in code and errorCode, and MCP carry the same codes.
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	if code, errorCode := gqlErrorCodes(t, f.svc, `mutation($id: String!) { exposeSandboxPort(id: $id, port: 8080, ownerId: "tea-a") { url } }`, map[string]any{"id": missing}); code != "sandbox_ingress_not_found" || errorCode != code {
		t.Errorf("GraphQL expose on a missing sandbox = code %q, errorCode %q", code, errorCode)
	}
	if code, errorCode := gqlErrorCodes(t, f.svc, `mutation($id: String!) { hideSandboxPort(id: $id, port: 8080, ownerId: "tea-a") }`, map[string]any{"id": hidden}); code != "sandbox_ingress_not_found" || errorCode != code {
		t.Errorf("GraphQL hide on another member's sandbox = code %q, errorCode %q", code, errorCode)
	}
	if code, errorCode := gqlErrorCodes(t, f.svc, `mutation($id: String!) { hideSandboxPort(id: $id, port: 65536, ownerId: "tea-a") }`, map[string]any{"id": missing}); code != "invalid_port" || errorCode != code {
		t.Errorf("GraphQL hide of port 65536 = code %q, errorCode %q", code, errorCode)
	}
	if got := mcpd.call("list_sandbox_ports", map[string]any{"id": missing}); got.Code != "sandbox_ingress_not_found" {
		t.Errorf("MCP list on a missing sandbox = %+v", got)
	}
	if got := mcpd.call("expose_sandbox_port", map[string]any{"id": portsTestSbx, "port": 0}); got.Code != "invalid_port" {
		t.Errorf("MCP expose of port 0 = %+v", got)
	}

	// A write the store does not take is a 503, and the sandbox is unchanged.
	g := newExposedPortsFixture(t, "Running")
	g.svc.ExposedPorts = failingPortWrites{g.ports}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		rec := g.port(method, 8080)
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "port_routing_unavailable" {
			t.Errorf("%s with the store down = %d %s, want 503 port_routing_unavailable", method, rec.Code, rec.Body)
		}
	}
	if code, errorCode := gqlErrorCodes(t, g.svc, `mutation($id: String!) { exposeSandboxPort(id: $id, port: 8080, ownerId: "tea-a") { url } }`, map[string]any{"id": portsTestSbx}); code != "port_routing_unavailable" || errorCode != code {
		t.Errorf("GraphQL expose with the store down = code %q, errorCode %q", code, errorCode)
	}
	mcpd = mcpDriver{t: t, client: mcpClient(t, g.svc)}
	if got := mcpd.call("hide_sandbox_port", map[string]any{"id": portsTestSbx, "port": 8080}); got.Code != "port_routing_unavailable" {
		t.Errorf("MCP hide with the store down = %+v", got)
	}
}

// gqlErrorCodes runs a GraphQL operation that must be refused and returns its
// extensions' code and errorCode, the one Render's dashboard reads.
func gqlErrorCodes(t *testing.T, svc *Service, query string, vars map[string]any) (code, errorCode string) {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, svc).schema, RequestString: query, VariableValues: vars, Context: callerCtx()})
	if len(res.Errors) == 0 {
		t.Fatalf("%s answered %v, want a refusal", query, res.Data)
	}
	code, _ = res.Errors[0].Extensions["code"].(string)
	errorCode, _ = res.Errors[0].Extensions["errorCode"].(string)
	return code, errorCode
}

// w6/298: a create's exposedPorts that Render's sandboxPorts schema refuses
// (more than 10, a protocol other than tcp, a port outside 1-65535, a repeat)
// is 400 invalid_port on REST, GraphQL (code and errorCode) and MCP alike, and
// starts nothing. More than 10 is this 400, not the expose's 409.
func TestCreatePortRefusalsAreInvalidPortOnEverySurface(t *testing.T) {
	f := newExposedPortsFixture(t, "")
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	eleven := make([]any, 0, MaxExposedPorts+1)
	for port := range MaxExposedPorts + 1 {
		eleven = append(eleven, map[string]any{"protocol": "tcp", "port": 3000 + port})
	}
	tcp := func(port int) map[string]any { return map[string]any{"protocol": "tcp", "port": port} }
	for name, ports := range map[string][]any{
		"eleven ports": eleven,
		"udp":          {map[string]any{"protocol": "udp", "port": 8080}},
		"port 0":       {tcp(0)},
		"port 65536":   {tcp(65536)},
		"a port twice": {tcp(8080), tcp(8080)},
	} {
		body, err := json.Marshal(map[string]any{"exposedPorts": ports})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", bytes.NewReader(body)).WithContext(callerCtx()))
		if _, code, _ := errorBody(t, rec); rec.Code != http.StatusBadRequest || code != CodeSandboxPortInvalid {
			t.Errorf("REST create with %s = %d %s, want 400 %s", name, rec.Code, rec.Body, CodeSandboxPortInvalid)
		}
		code, errorCode := gqlErrorCodes(t, f.svc, `mutation($p: [SandboxPortInput!]) { createSandbox(exposedPorts: $p) { id } }`, map[string]any{"p": ports})
		if code != CodeSandboxPortInvalid || errorCode != CodeSandboxPortInvalid {
			t.Errorf("GraphQL create with %s = code %q, errorCode %q, want %s", name, code, errorCode, CodeSandboxPortInvalid)
		}
		if got := mcpd.call("spawn_sandbox", map[string]any{"exposedPorts": ports}); got.Code != CodeSandboxPortInvalid {
			t.Errorf("MCP spawn with %s = %+v, want %s", name, got, CodeSandboxPortInvalid)
		}
	}
	f.os.mu.Lock()
	defer f.os.mu.Unlock()
	if len(f.os.boxes) != 0 {
		t.Errorf("the refused creates started %d sandboxes", len(f.os.boxes))
	}
}
