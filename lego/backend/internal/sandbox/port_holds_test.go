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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// memHolds is the hold table in memory, keyed "<workspace>/<sandbox>", with
// the sandbox records' workspaces.
type memHolds struct {
	mu      sync.Mutex
	holds   map[string]store.SandboxPortHold
	records map[string][]string // sandbox -> workspaces
	tenants map[string]bool
}

func newMemHolds() *memHolds {
	return &memHolds{
		holds:   map[string]store.SandboxPortHold{},
		records: map[string][]string{portsSbx: {portsWS}},
		tenants: map[string]bool{portsWS: true},
	}
}

func (m *memHolds) HoldSandboxPorts(_ context.Context, ws, sbx, reason string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.tenants[ws] {
		return false, store.ErrNotFound
	}
	if _, ok := m.holds[ws+"/"+sbx]; ok {
		return false, nil
	}
	m.holds[ws+"/"+sbx] = store.SandboxPortHold{Workspace: ws, Sandbox: sbx, Reason: reason, CreatedAt: time.Unix(int64(len(m.holds)), 0)}
	return true, nil
}

func (m *memHolds) ReleaseSandboxPortHold(_ context.Context, ws, sbx string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.holds[ws+"/"+sbx]
	delete(m.holds, ws+"/"+sbx)
	return ok, nil
}

func (m *memHolds) SandboxPortHolds(_ context.Context, ws string) ([]store.SandboxPortHold, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []store.SandboxPortHold{}
	for _, h := range m.holds {
		if h.Workspace == ws {
			out = append(out, h)
		}
	}
	return out, nil
}

func (m *memHolds) SandboxWorkspaces(_ context.Context, sbx string) ([]string, error) {
	return m.records[sbx], nil
}

type auditRows struct {
	mu   sync.Mutex
	rows []core.AuditEvent
}

func (a *auditRows) Record(_ context.Context, ev core.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rows = append(a.rows, ev)
	return nil
}

func postHold(t *testing.T, h http.Handler, token string, req PortHoldRequest) (int, PortHoldResult) {
	t.Helper()
	body, _ := json.Marshal(req)
	r := httptest.NewRequest(http.MethodPost, PortHoldPath, strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var res PortHoldResult
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("answer %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, res
}

// A hold on one sandbox and one on its workspace each write one audit row in
// the workspace, naming the operators and the sandbox; holding again and
// releasing what is not held change nothing and write nothing; a release
// writes its own row (w22/m938).
func TestPortHoldVerbHoldsReleasesAndAudits(t *testing.T) {
	audit := &auditRows{}
	svc := &Service{Base: &core.Base{Audit: audit}}
	holds := newMemHolds()
	h := svc.PortHoldHandler(holds, "cp-token")

	code, res := postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Reason: "phishing page"})
	if code != http.StatusOK || !res.Changed || res.Workspace != portsWS || len(res.Holds) != 1 || res.Holds[0].Sandbox != portsSbx {
		t.Fatalf("hold by sandbox = %d %+v, want one hold in its record's workspace", code, res)
	}
	if code, res = postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Reason: "again"}); code != http.StatusOK || res.Changed {
		t.Fatalf("a second hold = %d %+v, want unchanged", code, res)
	}
	if code, res = postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionHold, Workspace: portsWS, Reason: "the workspace"}); code != http.StatusOK || !res.Changed || len(res.Holds) != 2 {
		t.Fatalf("hold by workspace = %d %+v, want two holds", code, res)
	}
	if code, res = postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionRelease, Sandbox: portsSbx}); code != http.StatusOK || !res.Changed || len(res.Holds) != 1 || res.Holds[0].Sandbox != "" {
		t.Fatalf("release = %d %+v, want the workspace hold left", code, res)
	}
	if code, res = postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionRelease, Sandbox: portsSbx}); code != http.StatusOK || res.Changed {
		t.Fatalf("a second release = %d %+v, want unchanged", code, res)
	}
	if code, res = postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionList, Workspace: portsWS}); code != http.StatusOK || res.Changed || len(res.Holds) != 1 {
		t.Fatalf("list = %d %+v", code, res)
	}

	want := []struct{ verb, target string }{
		{core.AuditVerbHoldSandboxPorts, core.SandboxTarget(portsSbx)},
		{core.AuditVerbHoldSandboxPorts, ""},
		{core.AuditVerbReleaseSandboxPorts, core.SandboxTarget(portsSbx)},
	}
	if len(audit.rows) != len(want) {
		t.Fatalf("audit rows = %+v, want %d", audit.rows, len(want))
	}
	for i, w := range want {
		ev := audit.rows[i]
		if ev.Verb != w.verb || ev.Target != w.target || ev.Resource != core.WorkspaceObject(portsWS) ||
			ev.Caller != PortHoldCaller || ev.CallerMethod != "internal" || ev.Outcome != core.AuditAllowed {
			t.Errorf("audit row %d = %+v, want %s on %q in %s by %s", i, ev, w.verb, w.target, portsWS, PortHoldCaller)
		}
	}
}

// The verb refuses without the control-plane bearer, and refuses a request it
// cannot act on before writing anything.
func TestPortHoldVerbRefusals(t *testing.T) {
	audit := &auditRows{}
	svc := &Service{Base: &core.Base{Audit: audit}}
	holds := newMemHolds()
	h := svc.PortHoldHandler(holds, "cp-token")
	if code, _ := postHold(t, h, "wrong", PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Reason: "x"}); code != http.StatusUnauthorized {
		t.Fatalf("a wrong bearer answered %d", code)
	}
	if code, _ := postHold(t, svc.PortHoldHandler(holds, ""), "", PortHoldRequest{Action: PortHoldActionList, Workspace: portsWS}); code != http.StatusUnauthorized {
		t.Fatalf("an unset token answered %d, want every call refused", code)
	}
	for name, tc := range map[string]struct {
		req  PortHoldRequest
		want int
	}{
		"no action":                {PortHoldRequest{Sandbox: portsSbx}, http.StatusBadRequest},
		"nothing named":            {PortHoldRequest{Action: PortHoldActionHold, Reason: "x"}, http.StatusBadRequest},
		"no reason":                {PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx}, http.StatusBadRequest},
		"blank reason":             {PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Reason: "  "}, http.StatusBadRequest},
		"reason on release":        {PortHoldRequest{Action: PortHoldActionRelease, Sandbox: portsSbx, Reason: "x"}, http.StatusBadRequest},
		"long reason":              {PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Reason: strings.Repeat("x", 501)}, http.StatusBadRequest},
		"not a sandbox id":         {PortHoldRequest{Action: PortHoldActionHold, Sandbox: "srv-d4mvfo6vpot3h9ff1bbb", Reason: "x"}, http.StatusBadRequest},
		"not a workspace id":       {PortHoldRequest{Action: PortHoldActionHold, Workspace: portsSbx, Reason: "x"}, http.StatusBadRequest},
		"unknown sandbox":          {PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsOther, Reason: "x"}, http.StatusNotFound},
		"sandbox of another space": {PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsSbx, Workspace: "tea-d4mvfo6vpot3h9ff1eee", Reason: "x"}, http.StatusBadRequest},
		"unknown workspace":        {PortHoldRequest{Action: PortHoldActionHold, Workspace: "tea-d4mvfo6vpot3h9ff1eee", Reason: "x"}, http.StatusNotFound},
	} {
		if code, _ := postHold(t, h, "cp-token", tc.req); code != tc.want {
			t.Errorf("%s: answered %d, want %d", name, code, tc.want)
		}
	}
	holds.records[portsAgent] = []string{portsWS, "tea-d4mvfo6vpot3h9ff1eee"}
	if code, _ := postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsAgent, Reason: "x"}); code != http.StatusConflict {
		t.Errorf("a sandbox recorded in two workspaces answered %d, want 409 asking for the workspace", code)
	}
	if code, _ := postHold(t, h, "cp-token", PortHoldRequest{Action: PortHoldActionHold, Sandbox: portsAgent, Workspace: portsWS, Reason: "x"}); code != http.StatusOK {
		t.Errorf("naming the workspace answered %d, want 200", code)
	}
	if len(audit.rows) != 1 || len(holds.holds) != 1 {
		t.Fatalf("refused calls wrote: %d audit rows, %d holds; want only the last call's", len(audit.rows), len(holds.holds))
	}
}
