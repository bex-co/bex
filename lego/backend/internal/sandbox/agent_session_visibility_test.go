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
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w33/m974: an agent session's sandbox belongs to the agents area, not to
// generic sandboxes (ADR047). A bex API key without agents.view sees none,
// live or ended: not in a list, not by id, not in its history or events, and
// its lifecycle verbs answer the not-found a sandbox the key cannot see
// answers. A key that sees it but lacks agents.manage cannot suspend, resume
// or terminate it. Render sandboxes, signed-in members and All keys are as
// before.

// sessionGrants answers one grant, or err, for every key, counting its reads.
type sessionGrants struct {
	mu    sync.Mutex
	grant core.KeyGrant
	err   error
	reads int
}

func (g *sessionGrants) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reads++
	return g.grant, g.err
}

func (g *sessionGrants) readCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reads
}

// endedRecords is fakeRecords whose ended reads answer the ended records it
// holds: the ones a test seeds and the ends the verbs under test write.
type endedRecords struct{ fakeRecords }

func (f *endedRecords) EndedSandbox(_ context.Context, _, id string, _ time.Time) (store.SandboxRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r, ok := f.ended[id]; ok {
		return r, nil
	}
	return store.SandboxRecord{}, store.ErrNotFound
}

func (f *endedRecords) EndedSandboxes(_ context.Context, _ string, erroredOnly bool, _ time.Time) ([]store.SandboxRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.SandboxRecord
	for _, id := range slices.Sorted(maps.Keys(f.ended)) {
		if r := f.ended[id]; !erroredOnly || r.Errored {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *endedRecords) record(id string) (store.SandboxRecord, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.ended[id]
	return r, ok
}

// agentGateFixture is tea-a holding id-a's running Render sandbox os-plain and
// agent-session sandbox os-agent (session ags-1), another member's sandbox
// os-foreign, and the ended records of id-a's Render sandbox sbx-plain-gone
// and agent-session sandbox os-agent-gone (session ags-2). id-a's API key
// holds grants.grant.
type agentGateFixture struct {
	*idleFixture
	grants  *sessionGrants
	records *endedRecords
	egress  *fakeSessionEgress
}

func newAgentGateFixture(t *testing.T, grant core.KeyGrant) *agentGateFixture {
	t.Helper()
	f := newIdleFixture(t)
	created := f.now.Add(-time.Hour)
	f.os.add("os-plain", "Running", created, "", nil)
	f.os.add("os-agent", "Running", created, "", map[string]string{metadataAgentSession: "ags-1"})
	f.os.add("os-foreign", "Running", created, "", map[string]string{metadataOwner: "id-b"})
	g := &agentGateFixture{idleFixture: f, grants: &sessionGrants{grant: grant}, records: &endedRecords{}, egress: &fakeSessionEgress{}}
	ended := f.now.Add(-time.Minute)
	for id, session := range map[string]string{"sbx-plain-gone": "", "os-agent-gone": "ags-2"} {
		view, err := json.Marshal(Sandbox{ID: id, Plan: PlanStarter, Status: StatusRunning, Owner: "id-a", Workspace: "tea-a", CreatedAt: &created})
		if err != nil {
			t.Fatal(err)
		}
		if err := g.records.RecordSandbox(context.Background(), store.SandboxRecord{
			WorkspaceID: "tea-a", SandboxID: id, Owner: "id-a", View: view, TerminatedAt: &ended, AgentSessionID: session,
		}); err != nil {
			t.Fatal(err)
		}
	}
	f.svc.Base.KeyGrants = g.grants
	f.svc.Records = g.records
	f.svc.SessionEgress = g.egress
	// Each sandbox ran one command, already ended (no registry probe).
	f.svc.Executions = &fakeExecutions{rows: []store.SandboxExecution{
		{ID: "exe-os-agent", WorkspaceID: "tea-a", SandboxID: "os-agent", Type: ExecutionTypeRuns, Operation: "sync", StartedAt: created, StoppedAt: &ended},
		{ID: "exe-os-agent-gone", WorkspaceID: "tea-a", SandboxID: "os-agent-gone", Type: ExecutionTypeRuns, Operation: "sync", StartedAt: created, StoppedAt: &ended},
	}}
	return g
}

// listed is the ids a list with the status filter answers, sorted.
func (g *agentGateFixture) listed(t *testing.T, ctx context.Context, status ...string) []string {
	t.Helper()
	boxes, err := g.svc.listFiltered(ctx, status, "", "")
	if err != nil {
		t.Fatalf("list %v: %v", status, err)
	}
	ids := make([]string, 0, len(boxes))
	for _, box := range boxes {
		ids = append(ids, box.ID)
	}
	slices.Sort(ids)
	return ids
}

// verbs are the sandbox verbs this gate covers, by name, on sandbox id.
func (g *agentGateFixture) verbs(ctx context.Context) map[string]func(id string) error {
	svc := g.svc
	return map[string]func(string) error{
		"Get":         func(id string) error { _, err := svc.Get(ctx, id); return err },
		"GetDetailed": func(id string) error { _, err := svc.GetDetailed(ctx, id, false); return err },
		"ListEvents":  func(id string) error { _, err := svc.ListEvents(ctx, id, nil, "", 0); return err },
		"ListExecutions": func(id string) error {
			_, err := svc.ListExecutions(ctx, id, "", 10)
			return err
		},
		"GetExecution":  func(id string) error { _, err := svc.GetExecution(ctx, id, "exe-"+id); return err },
		"StopExecution": func(id string) error { return svc.StopExecution(ctx, id, "exe-"+id) },
		"Suspend":       func(id string) error { return svc.Suspend(ctx, id) },
		"Resume":        func(id string) error { return svc.Resume(ctx, id) },
		"Terminate":     func(id string) error { return svc.Terminate(ctx, id) },
	}
}

// requireUnseen fails unless err is exactly the not-found a sandbox the
// caller cannot see answers.
func requireUnseen(t *testing.T, what, id string, err error) {
	t.Helper()
	var coded, want *core.CodedError
	errors.As(sandboxNotFound(id), &want)
	if !errors.As(err, &coded) || !errors.Is(err, core.ErrNotFound) || coded.Code != want.Code ||
		coded.Error() != want.Error() || !maps.Equal(coded.Params, want.Params) {
		t.Fatalf("%s %s = %v, want the not-found of a sandbox the caller cannot see (%v)", what, id, err, want)
	}
}

// requireUntouched fails if a refused verb reached the runtime, the session
// egress or the records.
func (g *agentGateFixture) requireUntouched(t *testing.T) {
	t.Helper()
	for _, call := range g.os.lifecycleCalls() {
		if strings.HasPrefix(call, "pause ") || strings.HasPrefix(call, "resume ") || strings.HasPrefix(call, "terminate ") {
			t.Errorf("a refused verb reached OpenSandbox: %q", call)
		}
	}
	if len(g.egress.calls) != 0 {
		t.Errorf("a refused verb changed session egress: %+v", g.egress.calls)
	}
	if g.os.state("os-agent") != "Running" {
		t.Errorf("os-agent is %s, want Running", g.os.state("os-agent"))
	}
	if _, ended := g.records.record("os-agent"); ended {
		t.Error("a refused terminate recorded os-agent's end")
	}
}

func TestAgentSessionSandboxIsUnseenByKeyWithoutAgentsView(t *testing.T) {
	g := newAgentGateFixture(t, grantFor("sandboxes:read_write", "sandbox_execution:execute"))
	ctx := keyCtx("id-a")
	if got := g.listed(t, ctx); !slices.Equal(got, []string{"os-plain"}) {
		t.Errorf("list = %v, want [os-plain]", got)
	}
	if got := g.listed(t, ctx, string(StatusTerminated)); !slices.Equal(got, []string{"sbx-plain-gone"}) {
		t.Errorf("list status=terminated = %v, want [sbx-plain-gone]", got)
	}
	// Exactly what a sandbox the key cannot see answers: another member's.
	if _, err := g.svc.Get(ctx, "os-foreign"); err == nil {
		t.Fatal("a non-admin key read another member's sandbox")
	} else {
		requireUnseen(t, "Get", "os-foreign", err)
	}
	for verb, call := range g.verbs(ctx) {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			requireUnseen(t, verb, id, call(id))
		}
	}
	g.requireUntouched(t)
	// A Render sandbox is unchanged.
	if _, err := g.svc.Get(ctx, "os-plain"); err != nil {
		t.Fatalf("Get os-plain: %v", err)
	}
	if err := g.svc.Terminate(ctx, "sbx-plain-gone"); err != nil {
		t.Fatalf("terminate of an ended Render sandbox = %v, want Render's idempotent nil", err)
	}
}

func TestAgentSessionSandboxLifecycleNeedsAgentsManage(t *testing.T) {
	g := newAgentGateFixture(t, grantFor("sandboxes:read_write", "agents:read"))
	ctx := keyCtx("id-a")
	if got := g.listed(t, ctx); !slices.Equal(got, []string{"os-agent", "os-plain"}) {
		t.Errorf("list = %v, want [os-agent os-plain]", got)
	}
	if got := g.listed(t, ctx, string(StatusTerminated)); !slices.Equal(got, []string{"os-agent-gone", "sbx-plain-gone"}) {
		t.Errorf("list status=terminated = %v, want [os-agent-gone sbx-plain-gone]", got)
	}
	verbs := g.verbs(ctx)
	for _, verb := range []string{"Get", "GetDetailed", "ListEvents", "ListExecutions", "GetExecution"} {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			if err := verbs[verb](id); err != nil {
				t.Errorf("%s %s with agents.view: %v", verb, id, err)
			}
		}
	}
	for _, verb := range []string{"Suspend", "Resume", "Terminate", "StopExecution"} {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			deniedForAgentsManage(t, verbs[verb](id))
		}
	}
	g.requireUntouched(t)
}

// A key with agents read_write, an All key and a signed-in member keep every
// verb; a member's grant is never read, whatever the key store holds. The
// terminate records the session with the sandbox's end, and a Render
// sandbox's end records none.
func TestAgentSessionSandboxAnswersAgentsManageKeysAndMembers(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx       context.Context
		grant     core.KeyGrant
		wantReads bool
	}{
		"agents read_write key": {keyCtx("id-a"), grantFor("sandboxes:read_write", "agents:read_write"), true},
		"All key":               {keyCtx("id-a"), core.AllKeyGrant(), true},
		"signed-in member":      {callerCtx(), grantFor("sandboxes:read"), false},
	} {
		t.Run(name, func(t *testing.T) {
			g := newAgentGateFixture(t, tc.grant)
			if got := g.listed(t, tc.ctx); !slices.Equal(got, []string{"os-agent", "os-plain"}) {
				t.Errorf("list = %v, want [os-agent os-plain]", got)
			}
			if got := g.listed(t, tc.ctx, string(StatusTerminated)); !slices.Equal(got, []string{"os-agent-gone", "sbx-plain-gone"}) {
				t.Errorf("list status=terminated = %v, want both ended sandboxes", got)
			}
			if box, err := g.svc.Get(tc.ctx, "os-agent"); err != nil || box.ID != "os-agent" {
				t.Fatalf("Get os-agent = %+v, %v", box, err)
			}
			if err := g.svc.Suspend(tc.ctx, "os-agent"); err != nil {
				t.Fatalf("Suspend os-agent: %v", err)
			}
			if err := g.svc.Terminate(tc.ctx, "os-agent"); err != nil {
				t.Fatalf("Terminate os-agent: %v", err)
			}
			if !slices.Contains(g.os.lifecycleCalls(), "pause os-agent") || !slices.Contains(g.os.lifecycleCalls(), "terminate os-agent") {
				t.Errorf("OpenSandbox calls = %v, want the pause and the terminate", g.os.lifecycleCalls())
			}
			// The terminate still deletes the session's egress policy, and
			// the record keeps the session for the ended reads.
			if !slices.ContainsFunc(g.egress.calls, func(c egressCall) bool { return c.op == "delete" && c.session == "ags-1" }) {
				t.Errorf("egress calls = %+v, want the session's policy deleted", g.egress.calls)
			}
			if r, ok := g.records.record("os-agent"); !ok || r.AgentSessionID != "ags-1" {
				t.Errorf("os-agent's ended record names agent session %q (recorded %v), want ags-1", r.AgentSessionID, ok)
			}
			if err := g.svc.Terminate(tc.ctx, "os-agent-gone"); err != nil {
				t.Errorf("terminate of an ended agent-session sandbox = %v, want Render's idempotent nil", err)
			}
			// A Render sandbox's record keeps none.
			if err := g.svc.Terminate(tc.ctx, "os-plain"); err != nil {
				t.Fatalf("Terminate os-plain: %v", err)
			}
			if r, ok := g.records.record("os-plain"); !ok || r.AgentSessionID != "" {
				t.Errorf("os-plain's ended record names agent session %q (recorded %v), want none", r.AgentSessionID, ok)
			}
			if reads := g.grants.readCount(); (reads > 0) != tc.wantReads {
				t.Errorf("grant reads = %d, want reads %v", reads, tc.wantReads)
			}
		})
	}
}

// A grant that cannot be read refuses every agent-session sandbox, and only
// those: a Render sandbox needs no grant read.
func TestAgentSessionGateFailsClosed(t *testing.T) {
	g := newAgentGateFixture(t, core.AllKeyGrant())
	g.grants.err = errors.New("key store down")
	ctx := keyCtx("id-a")
	if _, err := g.svc.Get(ctx, "os-plain"); err != nil {
		t.Fatalf("Get os-plain with the key store down: %v", err)
	}
	if reads := g.grants.readCount(); reads != 0 {
		t.Errorf("a Render sandbox's read asked the key store %d times", reads)
	}
	if _, err := g.svc.listFiltered(ctx, nil, "", ""); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("list = %v, want ErrAuthzUnavailable", err)
	}
	for verb, call := range g.verbs(ctx) {
		for _, id := range []string{"os-agent", "os-agent-gone"} {
			if err := call(id); !errors.Is(err, core.ErrAuthzUnavailable) {
				t.Errorf("%s %s = %v, want ErrAuthzUnavailable", verb, id, err)
			}
		}
	}
	g.requireUntouched(t)
}

// A list reads the key's grant once for its live sandboxes and once for its
// ended ones, however many agent-session sandboxes each holds, never once per
// sandbox: List, the verb that authorizes the read, gates its own part.
func TestAgentSessionListReadsTheGrantOncePerPart(t *testing.T) {
	g := newAgentGateFixture(t, grantFor("sandboxes:read", "agents:read"))
	for _, id := range []string{"os-agent-2", "os-agent-3"} {
		g.os.add(id, "Running", g.now.Add(-time.Hour), "", map[string]string{metadataAgentSession: "ags-" + id})
	}
	ended := g.now.Add(-time.Minute)
	for _, id := range []string{"os-agent-gone-2", "os-agent-gone-3"} {
		view, _ := json.Marshal(Sandbox{ID: id, Status: StatusRunning, Owner: "id-a"})
		_ = g.records.RecordSandbox(context.Background(), store.SandboxRecord{WorkspaceID: "tea-a", SandboxID: id, Owner: "id-a", View: view, TerminatedAt: &ended, AgentSessionID: "ags-" + id})
	}
	ctx := keyCtx("id-a")
	// The default list reads the ended records only for errored ones, which
	// hold no agent session here.
	if got := g.listed(t, ctx); len(got) != 4 {
		t.Errorf("list = %v, want the four live sandboxes", got)
	}
	if reads := g.grants.readCount(); reads != 1 {
		t.Errorf("the live list read the key's grant %d times, want once", reads)
	}
	got := g.listed(t, ctx, string(StatusRunning), string(StatusTerminated))
	if want := []string{"os-agent", "os-agent-2", "os-agent-3", "os-agent-gone", "os-agent-gone-2", "os-agent-gone-3", "os-plain", "sbx-plain-gone"}; !slices.Equal(got, want) {
		t.Errorf("list = %v, want %v", got, want)
	}
	if reads := g.grants.readCount() - 1; reads != 2 {
		t.Errorf("the live and ended list read the key's grant %d times, want once for each part", reads)
	}
}
