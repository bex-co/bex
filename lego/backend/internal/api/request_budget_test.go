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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w5/m286: a REST handler waiting on a slow dependency is stopped at the
// budget and answers REQUEST_TIMEOUT, inside the write timeout, without the
// dependency's (internal) error text.
func TestRequestBudgetStopsASlowRESTHandler(t *testing.T) {
	s := &Server{requestBudget: 50 * time.Millisecond}
	stopped := make(chan struct{})
	h := s.withRequestBudget(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(stopped)
		core.WriteErr(w, fmt.Errorf("list apps: Get https://10.0.0.1:6443/apis: %w", r.Context().Err()))
	}))
	rec := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services", nil))
	<-stopped
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("handler ran %s, want it stopped at the budget", took)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable || body["code"] != core.RequestTimeoutCode || body["message"] != core.RequestTimedOutMessage {
		t.Fatalf("response = %d %v, want 503 REQUEST_TIMEOUT", rec.Code, body)
	}
	if got := rec.Body.String(); strings.Contains(got, "10.0.0.1") {
		t.Errorf("timeout body leaks the dependency's error: %s", got)
	}
}

// Only routes that extend their own write deadline and stream past the
// budget are exempt: the log tail and the single-step sandbox exec (SSE,
// up to LongResumeWait for a resume). Every other sandbox route answers
// quick JSON inside the budget — get, execution history, the connect-token
// mints that answer at once, terminate/suspend/resume, snapshot create —
// as does every attachment route: an upload's body cannot outlive the
// server's own 28 s read timeout, and metadata, the content redirect and
// delete are quick. A stalled gate on any of them must end in
// REQUEST_TIMEOUT, not a cut connection (w3/176).
func TestRequestBudgetExemptsStreamingRoutes(t *testing.T) {
	s := &Server{requestBudget: time.Millisecond}
	for _, c := range []struct {
		method, path string
		exempt       bool
	}{
		{http.MethodGet, "/v1/logs/subscribe", true},
		{http.MethodGet, "/v1/blueprints/exs-test/syncs/subscribe", true},
		{http.MethodGet, "/v1/blueprints/exs-test/syncs", false},
		{http.MethodGet, "/v1/logs", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/exec", true},
		{http.MethodGet, "/v1/sandboxes/sbx-1/exec", false},
		{http.MethodGet, "/v1/sandboxes/sbx-1", false},
		{http.MethodGet, "/v1/sandboxes/sbx-1/execs", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/runs/stream/token", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/files/read/token", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/terminate", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/suspend", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/resume", false},
		// A stop takes its grace and no longer (sandbox.stopTimeout).
		{http.MethodPost, "/v1/sandboxes/sbx-1/execs/exe-1/stop", false},
		{http.MethodPost, "/v1/sandboxes/sbx-1/snapshots", false},
		{http.MethodPost, "/v1/sandboxes", false},
		{http.MethodPost, "/v1/agent-attachments", false},
		{http.MethodGet, "/v1/agent-attachments/att-1", false},
		{http.MethodGet, "/v1/agent-attachments/att-1/content", false},
		{http.MethodDelete, "/v1/agent-attachments/att-1", false},
		{http.MethodPost, "/v1/services/srv-1/restart", false},
	} {
		var deadline bool
		h := s.withRequestBudget(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, deadline = r.Context().Deadline()
		}))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil))
		if deadline == c.exempt {
			t.Errorf("%s %s: deadline=%v, want exempt=%v", c.method, c.path, deadline, c.exempt)
		}
	}
}

// The budget must end before the write timeout, or the answer is a 502. An MCP
// call must end before its request, or its answer is an empty 200
// (w34-routine/613), and after wait_agent_sessions' longest wait. sandbox_exec
// tells an agent how long its command may take.
func TestRequestAndMCPCallBudgetsNest(t *testing.T) {
	if core.RequestBudget >= HTTPWriteTimeout {
		t.Errorf("RequestBudget = %s, want it under HTTPWriteTimeout %s", core.RequestBudget, HTTPWriteTimeout)
	}
	if longest := agentsession.MaxSpawnWaitSeconds * time.Second; core.MCPCallBudget > core.RequestBudget-time.Second || core.MCPCallBudget <= longest {
		t.Errorf("MCPCallBudget = %s, want over the %s wait and at least 1s under RequestBudget %s", core.MCPCallBudget, longest, core.RequestBudget)
	}
	want := fmt.Sprintf("waits at most %d seconds", int(core.MCPCallBudget.Seconds()))
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		if tool.Name != "sandbox_exec" {
			continue
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(schema), want) {
			t.Errorf("sandbox_exec's arguments %s do not say it %s", schema, want)
		}
		return
	}
	t.Error("no sandbox_exec tool")
}
