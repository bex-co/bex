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
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/m791: a Render create answers 201 creating at once, as on Render, and
// the create OpenSandbox goes on with settles after the answer.

// creatingFixture is the records fixture with lifecycle events and allow-list
// policies, and a fake OpenSandbox whose creates it holds like a slow pull.
type creatingFixture struct {
	*groupFixture
	egress        *fakeSandboxEgress
	listed, ready chan struct{}
}

func newCreatingFixture(t *testing.T) *creatingFixture {
	t.Helper()
	f := &creatingFixture{groupFixture: recordsFixture(t), egress: &fakeSandboxEgress{}}
	f.svc.Lifecycle, f.svc.SandboxEgress = f.st, f.egress
	f.svc.Meter.Store = storedMeter{f.meter, f.st}
	return f
}

// storedMeter writes the fake meter's samples to the store too, which knows a
// sandbox a terminate ended during its create. The fake keeps those it took.
type storedMeter struct {
	*fakeMeterStore
	st *store.PGStore
}

func (m storedMeter) ObserveSandboxMeter(ctx context.Context, obs store.SandboxMeterObservation) error {
	if err := m.st.ObserveSandboxMeter(ctx, obs); err != nil {
		return err
	}
	return m.fakeMeterStore.ObserveSandboxMeter(ctx, obs)
}

func (m storedMeter) TerminateMissingSandboxMeters(ctx context.Context, ws string, seen []string, at time.Time) error {
	return m.st.TerminateMissingSandboxMeters(ctx, ws, seen, at)
}

// hold makes the next creates wait, unlisted, until list, and then listed
// Pending until run; failStatus/failBody, when set, fail them at run instead.
// A test that ends first lets them through, so the fake server can close.
func (f *creatingFixture) hold(t *testing.T, failStatus int, failBody string) {
	t.Helper()
	listed, ready := make(chan struct{}), make(chan struct{})
	f.listed, f.ready = listed, ready
	f.os.mu.Lock()
	defer f.os.mu.Unlock()
	f.os.createListed, f.os.createReady = listed, ready
	f.os.readyStatus, f.os.readyBody = failStatus, failBody
	t.Cleanup(func() { unblock(listed); unblock(ready) })
}

// unblock closes a gate unless it is closed already.
func unblock(gate chan struct{}) {
	select {
	case <-gate:
	default:
		close(gate)
	}
}

// release lets the next creates through at once.
func (f *creatingFixture) release() {
	f.os.mu.Lock()
	defer f.os.mu.Unlock()
	f.os.createListed, f.os.createReady, f.os.readyStatus, f.os.readyBody = nil, nil, 0, ""
}

// list lets a held create's sandbox be listed, Pending, and waits until it is.
func (f *creatingFixture) list(t *testing.T, id string) {
	t.Helper()
	unblock(f.listed)
	for range 2000 {
		if f.os.idOf(id) != "" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("OpenSandbox never listed %s", id)
}

// run ends a held create and waits for it to settle.
func (f *creatingFixture) run() {
	unblock(f.listed)
	unblock(f.ready)
	f.settleCreates()
}

// createBody creates a sandbox in groupID with the extra JSON fields and
// returns the answer, and how long it took.
func (f *creatingFixture) createBody(t *testing.T, groupID, fields string) (int, Sandbox, string, time.Duration) {
	t.Helper()
	body := fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q%s}`, f.ws, groupID, fields)
	start := time.Now()
	var code int
	var out string
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		code, out = f.do(t, http.MethodPost, "/v1/sandboxes", body)
	}()
	select {
	case <-answered:
	case <-time.After(10 * time.Second):
		f.run() // let a create that waits for its pod finish
		<-answered
		t.Fatalf("create = %d %s only once its pod ran, want the answer before", code, out)
	}
	took := time.Since(start)
	var sb Sandbox
	_ = json.Unmarshal([]byte(out), &sb)
	return code, sb, out, took
}

func (f *creatingFixture) events(t *testing.T, id string) []string {
	t.Helper()
	events, err := f.st.SandboxLifecycleEvents(context.Background(), f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		out = append(out, e.LifecycleType)
	}
	slices.Sort(out)
	return out
}

func (f *creatingFixture) member(t *testing.T, id string) store.SandboxGroupMember {
	t.Helper()
	members, err := f.st.SandboxGroupMembers(context.Background(), f.ws)
	if err != nil {
		t.Fatal(err)
	}
	return members[id]
}

func (f *creatingFixture) record(t *testing.T, id string) store.SandboxRecord {
	t.Helper()
	r, err := f.st.GetSandboxRecord(context.Background(), f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const allowList = `,"name":"slow","networkPolicy":{"type":"allow-list","rules":[{"domain":"api.example.com"}]}`

// A create whose pod takes as long as a large image's first pull answers 201
// creating at once, with the group, name and policy it asked for. Every read
// finds it from the first moment, before OpenSandbox lists it and while it
// starts, and it holds its slot. Once it runs it is bound, named, recorded,
// metered and has its created and ready events, as a create that waited had.
func TestACreateAnswersCreatingAtOnceAndSettlesOnceItRuns(t *testing.T) {
	f := newCreatingFixture(t)
	g := f.setLimit(t, f.createGroup(t, "slow"), 1)
	f.hold(t, 0, "")
	code, sb, body, took := f.createBody(t, g.ID, allowList)
	if code != http.StatusCreated || sb.Status != StatusCreating || took > 5*time.Second {
		t.Fatalf("create = %d after %s: %s, want 201 creating at once", code, took, body)
	}
	if sb.SandboxGroupID != g.ID || sb.Name == nil || *sb.Name != "slow" || sb.NetworkPolicy == nil ||
		sb.NetworkPolicy.Default != NetworkPolicyAllowList || len(sb.NetworkPolicy.Rules) != 1 || sb.CreatedAt == nil {
		t.Fatalf("create = %s, want group %s, name slow, the allow-list and createdAt", body, g.ID)
	}
	if !slices.Equal(f.egress.recorded(), []string{"apply " + store.SandboxNamespace(f.ws) + " " + sb.ID}) {
		t.Fatalf("policy calls = %v, want the allow-list applied before the answer", f.egress.recorded())
	}
	// The policy hands a group sandbox's 443 to the credential broker.
	if got := f.egress.group(sb.ID); got != g.ID {
		t.Fatalf("policy group = %q, want %s", got, g.ID)
	}
	reads := func(when string) {
		t.Helper()
		if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusCreating ||
			got.SandboxGroupID != g.ID || got.Name == nil || *got.Name != "slow" {
			t.Fatalf("GET %s = %d %s, want 200 creating in %s named slow", when, code, body, g.ID)
		}
		for _, query := range []string{"", "&status=creating", "&sandboxGroupId=" + g.ID} {
			if ids := f.listIDs(t, query); !slices.Contains(ids, sb.ID) {
				t.Fatalf("list%s %s = %v, want %s", query, when, ids, sb.ID)
			}
		}
		if ids := f.listIDs(t, "&status=running"); slices.Contains(ids, sb.ID) {
			t.Fatalf("list status=running %s holds the creating %s", when, sb.ID)
		}
		if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
			t.Fatalf("a second create in the one-slot group %s = %d %s, want 429", when, code, body)
		}
	}
	reads("before OpenSandbox lists it")
	f.list(t, sb.ID)
	reads("while it starts")
	if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated}) {
		t.Fatalf("events while it starts = %v, want created", got)
	}
	f.run()
	// Before any read, which samples the meter too.
	if phases := f.phases(sb.ID); len(phases) == 0 || phases[len(phases)-1] != string(StatusRunning) {
		t.Errorf("meter phases = %v, want it metered running from its start", phases)
	}
	if label := f.meter.labels[f.ws+"/"+sb.ID]; label == "" {
		t.Errorf("charge row label = %q, want it labelled at settle", label)
	}
	if m := f.member(t, sb.ID); m.GroupID != g.ID || m.LeaseUntil == nil || !m.LeaseUntil.Equal(f.now.Add(settleLease)) {
		t.Errorf("binding = %+v, want %s with the slot's lease shortened to the list's lag", m, g.ID)
	}

	code, got, body := f.getSandbox(t, "id-a", sb.ID)
	if code != http.StatusOK || got.Status != StatusRunning || got.SandboxGroupID != g.ID || got.Name == nil || *got.Name != "slow" ||
		got.NetworkPolicy == nil || len(got.NetworkPolicy.Rules) != 1 {
		t.Fatalf("GET once it runs = %d %s, want running in %s, named, with its rules", code, body, g.ID)
	}
	if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated, LifecycleReady}) {
		t.Errorf("events = %v, want created and ready", got)
	}
	if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.TerminatedAt != nil || r.Errored {
		t.Errorf("record = %+v, want it settled live", r)
	}
	if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
		t.Errorf("a second create once it runs = %d %s, want 429: it holds its group's slot", code, body)
	}
}

// A create that fails after its 201 (OpenSandbox's pod-ready timeout) reads
// errored, with when it failed as its terminatedAt, in the default list as on
// Render, gives its slot back, leaves nothing in OpenSandbox and removes its
// allow-list policy. A retry is admitted into the same group, and a terminate
// turns it terminated.
func TestACreateThatFailsAfterItsAnswerReadsErrored(t *testing.T) {
	f := newCreatingFixture(t)
	g := f.setLimit(t, f.createGroup(t, "failing"), 1)
	f.hold(t, http.StatusGatewayTimeout, podReadyTimeoutCode)
	code, sb, body, _ := f.createBody(t, g.ID, allowList)
	if code != http.StatusCreated || sb.Status != StatusCreating || sb.TerminatedAt != nil {
		t.Fatalf("create = %d %s, want 201 creating with no terminatedAt", code, body)
	}
	f.list(t, sb.ID)
	f.now = f.now.Add(30 * time.Second)
	f.run()

	wantAt := f.now.UTC().Format(time.RFC3339)
	if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusErrored || got.SandboxGroupID != g.ID ||
		!strings.Contains(body, `"terminatedAt":"`+wantAt+`"`) {
		t.Fatalf("GET = %d %s, want 200 errored in %s with terminatedAt %s", code, body, g.ID, wantAt)
	}
	for query, want := range map[string]bool{"": true, "&status=errored": true, "&status=creating,running": false, "&status=terminated": false} {
		if got := slices.Contains(f.listIDs(t, query), sb.ID); got != want {
			t.Errorf("list%s holds the errored sandbox: %v, want %v", query, got, want)
		}
	}
	// Every surface that reads it names the same end.
	gql, mcpd := newGQLDriver(t, f.svc), mcpDriver{t: t, client: mcpClient(t, f.svc)}
	_, listed := f.do(t, http.MethodGet, "/v1/sandboxes?ownerId="+f.ws, "")
	for surface, answer := range map[string]any{
		"REST list":                 json.RawMessage(listed),
		"GraphQL sandbox":           gql.run("sandbox", `query($id: String!) { sandbox(id: $id) { status terminatedAt } }`, map[string]any{"id": sb.ID}),
		"GraphQL sandbox endedAt":   gql.run("sandbox", `query($id: String!) { sandbox(id: $id) { status endedAt } }`, map[string]any{"id": sb.ID}),
		"GraphQL sandboxes":         gql.run("sandboxes", `query { sandboxes(status: ["errored"]) { status terminatedAt } }`, nil),
		"GraphQL sandboxesForGroup": gql.run("sandboxesForGroup", `query($g: String!) { sandboxesForGroup(input: {sandboxGroupId: $g}) { sandboxes { status endedAt } } }`, map[string]any{"g": g.ID}),
		"MCP list_sandboxes":        mcpd.call("list_sandboxes", map[string]any{"status": []string{"errored"}}),
	} {
		body, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"errored"`) || !strings.Contains(string(body), `At":"`+wantAt+`"`) {
			t.Errorf("%s = %s, want the errored sandbox with its end %s", surface, body, wantAt)
		}
	}
	if f.os.idOf(sb.ID) != "" {
		t.Error("the failed create left a sandbox in OpenSandbox")
	}
	if ops := f.egress.recorded(); len(ops) != 2 || !strings.HasPrefix(ops[1], "delete ") {
		t.Errorf("policy calls = %v, want the allow-list removed", ops)
	}
	if names, err := f.st.SandboxNames(context.Background(), f.ws); err != nil || names[sb.ID] != "" {
		t.Errorf("sandbox names after failed create = %v (err %v), want %s removed", names, err, sb.ID)
	}
	if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated, LifecycleErrored}) {
		t.Errorf("events = %v, want created and errored", got)
	}
	mint := "/v1/sandboxes/" + sb.ID + "/runs/stream/token?ownerId=" + f.ws
	if code, body := f.do(t, http.MethodPost, mint, ""); code != http.StatusConflict || errCode(body) != CodeSandboxNotRunning || !strings.Contains(body, "errored at "+wantAt) {
		t.Errorf("connect-token mint = %d %s, want 409 %s naming %s", code, body, CodeSandboxNotRunning, wantAt)
	}
	f.release()
	if code, body := f.create(t, g.ID); code != http.StatusCreated {
		t.Fatalf("a retry in the one-slot group = %d %s, want 201: the failed create gave its slot back", code, body)
	}
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate of the errored sandbox = %d %s, want 204", code, body)
	}
	if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusTerminated || got.TerminatedAt == nil {
		t.Errorf("GET after the terminate = %d %s, want terminated", code, body)
	}
	f.settleCreates()
}

// A terminate of a sandbox still in its create ends it, whether OpenSandbox
// lists it yet or not: it reads terminated, its slot is free, and what the
// create makes afterwards is terminated, so nothing is left running.
func TestATerminateDuringTheCreateEndsIt(t *testing.T) {
	for _, listed := range []bool{false, true} {
		t.Run(fmt.Sprintf("listed=%v", listed), func(t *testing.T) {
			f := newCreatingFixture(t)
			g := f.setLimit(t, f.createGroup(t, "ended"), 1)
			f.hold(t, 0, "")
			_, sb, _, _ := f.createBody(t, g.ID, allowList)
			if listed {
				f.list(t, sb.ID)
			}
			if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
				t.Fatalf("terminate during the create = %d %s, want 204", code, body)
			}
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusTerminated || got.TerminatedAt == nil {
				t.Fatalf("GET after the terminate = %d %s, want terminated", code, body)
			}
			f.run()
			if f.os.idOf(sb.ID) != "" {
				t.Error("the create left its sandbox in OpenSandbox after a terminate")
			}
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusTerminated {
				t.Errorf("GET once the create ended = %d %s, want still terminated", code, body)
			}
			if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.Errored {
				t.Errorf("record = %+v, want the create forgotten and not errored", r)
			}
			if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated, LifecycleTerminated}) {
				t.Errorf("events = %v, want created and terminated", got)
			}
			f.release()
			if code, body := f.create(t, g.ID); code != http.StatusCreated {
				t.Errorf("a create in the one-slot group after the terminate = %d %s, want 201", code, body)
			}
			f.settleCreates()
		})
	}
}

// A create no replica waits for any more, as a bex-api restart leaves one, is
// settled by the sweep from OpenSandbox's list: once, however many replicas
// sweep at the same moment. One that never ran by its deadline is failed.
func TestTheSweepSettlesACreateNoReplicaWaitsFor(t *testing.T) {
	f := newCreatingFixture(t)
	ctx := context.Background()
	seed := func(until time.Time) string {
		t.Helper()
		id := ids.New(ids.Sandbox)
		view, _ := json.Marshal(Sandbox{ID: id, Plan: DefaultPlan, Status: StatusCreating, Owner: "id-a", Workspace: f.ws})
		if err := f.st.RecordSandbox(ctx, store.SandboxRecord{WorkspaceID: f.ws, SandboxID: id, Owner: "id-a", View: view, CreatingUntil: &until}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	running := seed(f.now.Add(createLease))
	f.os.add("os-restarted", "Running", f.now, "0", map[string]string{metadataWorkspace: f.ws, metadataPublicID: running})
	f.os.boxes["os-restarted"].image = "alpine:3"
	never := seed(f.now.Add(-time.Second))
	starting := seed(f.now.Add(createLease))
	f.os.add("os-starting", "Pending", f.now, "0", map[string]string{metadataWorkspace: f.ws, metadataPublicID: starting})

	var wg sync.WaitGroup
	for range 2 {
		replica := *f.svc
		wg.Go(func() { (&IdleSuspender{Service: &replica, Tenants: f.meter}).Sweep(ctx) })
	}
	wg.Wait()

	// The sweep's list samples no meter, so this is the settle's.
	if phases := f.phases(running); len(phases) == 0 || phases[len(phases)-1] != string(StatusRunning) {
		t.Errorf("meter phases = %v, want it metered running", phases)
	}
	if label := f.meter.labels[f.ws+"/"+running]; label == "" {
		t.Errorf("charge row label = %q, want the sweep's settle to label it", label)
	}
	if code, got, body := f.getSandbox(t, "id-a", running); code != http.StatusOK || got.Status != StatusRunning {
		t.Errorf("GET of the restarted create = %d %s, want running", code, body)
	}
	if got := f.events(t, running); !slices.Equal(got, []string{LifecycleReady}) {
		t.Errorf("events of the restarted create = %v, want ready once", got)
	}
	if r := f.record(t, running); r.CreatingUntil != nil {
		t.Errorf("record = %+v, want it settled", r)
	}
	if code, got, body := f.getSandbox(t, "id-a", never); code != http.StatusOK || got.Status != StatusErrored || got.TerminatedAt == nil || !got.TerminatedAt.Equal(f.now) {
		t.Errorf("GET of the create that never ran = %d %s, want errored at %s", code, body, f.now)
	}
	if got := f.events(t, never); !slices.Equal(got, []string{LifecycleErrored}) {
		t.Errorf("events of the create that never ran = %v, want errored once", got)
	}
	if r := f.record(t, starting); r.CreatingUntil == nil {
		t.Errorf("the sweep settled a create still starting before its deadline: %+v", r)
	}
}

// What the pinned Render CLI's `sandboxes create --wait` and the SDKs' wait
// do after the create: poll GET from 250 ms, doubling to 2 s, while the
// sandbox reads creating or resuming, failing on any other status
// (render-oss/cli 3b196c743abf pkg/sandbox/wait.go; the SDKs use the same
// schedule). Against a create held like a slow pull they end on running and
// never meet a 404.
func TestRendersWaitEndsOnRunningAfterAnAtOnceCreate(t *testing.T) {
	f := newCreatingFixture(t)
	f.hold(t, 0, "")
	_, sb, _, _ := f.createBody(t, "", "")
	done := make(chan []Status)
	go func() {
		var seen []Status
		for delay := 250 * time.Millisecond; ; delay = min(2*delay, 2*time.Second) {
			code, got, _ := f.getSandbox(t, "id-a", sb.ID)
			if code != http.StatusOK {
				done <- append(seen, Status(fmt.Sprint(code)))
				return
			}
			seen = append(seen, got.Status)
			if got.Status != StatusCreating && got.Status != StatusResuming {
				done <- seen
				return
			}
			time.Sleep(delay)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	f.list(t, sb.ID)
	time.Sleep(600 * time.Millisecond)
	f.run()
	seen := <-done
	if seen[len(seen)-1] != StatusRunning || slices.ContainsFunc(seen[:len(seen)-1], func(s Status) bool { return s != StatusCreating }) {
		t.Fatalf("the wait read %v, want creating until running", seen)
	}
}

// A command sent right after an at-once create, as Render's agent templates
// send one, runs once the sandbox does; one whose create fails answers that
// the sandbox errored.
func TestAnExecRightAfterTheCreateWaitsForTheSandbox(t *testing.T) {
	f := newCreatingFixture(t)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}

	f.hold(t, 0, "")
	_, sb, _, _ := f.createBody(t, "", "")
	ran := make(chan outcome)
	go func() { ran <- mcpd.execOn(sb.ID) }()
	time.Sleep(100 * time.Millisecond)
	f.list(t, sb.ID)
	time.Sleep(100 * time.Millisecond)
	f.run()
	if out := <-ran; out.Code != "" {
		t.Fatalf("exec right after the create = %+v, want it run", out)
	}
	if states := f.dialedStates(); !slices.Equal(states, []string{"Running"}) {
		t.Fatalf("the gateway was dialed with the sandbox %v, want it running", states)
	}

	f.hold(t, http.StatusGatewayTimeout, podReadyTimeoutCode)
	_, failing, _, _ := f.createBody(t, "", "")
	go func() { ran <- mcpd.execOn(failing.ID) }()
	time.Sleep(100 * time.Millisecond)
	f.list(t, failing.ID)
	f.run()
	if out := <-ran; out.Code != CodeSandboxNotRunning {
		t.Errorf("exec on a create that failed = %+v, want %s", out, CodeSandboxNotRunning)
	}
}

// GraphQL's create and MCP's spawn_sandbox answer the same creating sandbox
// REST does, field for field.
func TestEverySurfaceAnswersTheCreateCreating(t *testing.T) {
	f := newCreatingFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	g := f.createGroup(t, "surfaces")
	f.hold(t, 0, "")
	defer f.run()
	normalize := func(o outcome) map[string]any {
		t.Helper()
		if o.Code != "" {
			t.Fatalf("create refused: %s", o.Code)
		}
		fields, _ := o.Raw["result"].(map[string]any)
		out := map[string]any{}
		for _, k := range []string{"name", "plan", "status", "region", "timeoutSeconds", "idleTimeoutSeconds", "sandboxGroupId", "terminatedAt"} {
			out[k] = fields[k]
		}
		return out
	}
	code, _, body, _ := f.createBody(t, g.ID, `,"name":"same","timeoutSeconds":600,"idleTimeoutSeconds":300`)
	if code != http.StatusCreated {
		t.Fatalf("REST create = %d %s", code, body)
	}
	var rest map[string]any
	_ = json.Unmarshal([]byte(body), &rest)
	want := normalize(outcome{Raw: map[string]any{"result": rest}})
	if want["status"] != string(StatusCreating) {
		t.Fatalf("REST create = %v, want creating", want)
	}
	viaGQL := normalize(gql.run("createSandbox", `mutation($g: String) { createSandbox(sandboxGroupId: $g, name: "same", timeoutSeconds: 600, idleTimeoutSeconds: 300) { `+gqlSandboxFields+` } }`,
		map[string]any{"g": g.ID}))
	viaMCP := normalize(mcpd.call("spawn_sandbox", map[string]any{"sandboxGroupId": g.ID, "name": "same", "timeoutSeconds": 600, "idleTimeoutSeconds": 300}))
	for surface, got := range map[string]map[string]any{"GraphQL": viaGQL, "MCP": viaMCP} {
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s create = %v, REST = %v", surface, got, want)
		}
	}
}

// A snapshot capture needs a running sandbox: while its create is still in
// flight — before OpenSandbox lists it and while it starts — a capture is
// refused as not running, exactly as for a suspended or errored sandbox, and
// never 404s a sandbox GET reads 200 creating. Every surface shares
// CreateSnapshot, so the real REST verb pins them all.
func TestACaptureDuringTheCreateIsRefusedAsNotRunning(t *testing.T) {
	f := newCreatingFixture(t)
	// A refused capture never reaches the snapshot store or the substrate,
	// so both only need to exist, never to run.
	f.svc.Images = &Images{}
	f.svc.Snapshots = &Snapshots{Store: f.st}
	g := f.setLimit(t, f.createGroup(t, "capture"), 1)
	g2 := f.setLimit(t, f.createGroup(t, "capture-failed"), 1)

	capture := func(id string) (int, string) {
		t.Helper()
		return f.do(t, http.MethodPost, "/v1/sandboxes/"+id+"/snapshots", `{"kind":"filesystem"}`)
	}
	ran := map[string]bool{}
	refused := func(name, id string) {
		t.Helper()
		ran[name] = true
		if code, body := capture(id); code != http.StatusConflict || errCode(body) != CodeSandboxNotRunning {
			t.Fatalf("%s capture = %d %s, want 409 %s", name, code, body, CodeSandboxNotRunning)
		}
	}

	f.hold(t, 0, "")
	_, sb, _, _ := f.createBody(t, g.ID, "")
	refused("creating, unlisted", sb.ID)
	if _, body := capture(sb.ID); !strings.Contains(body, string(StatusCreating)) {
		t.Fatalf("creating capture refusal = %s, want it to name the creating status", body)
	}
	ran["names creating"] = true
	f.list(t, sb.ID)
	refused("creating, listed pending", sb.ID)
	f.run()

	// A create that failed after its answer reads errored, and a capture of
	// it is refused the same way; a truly unknown id is still not found.
	f.hold(t, http.StatusGatewayTimeout, podReadyTimeoutCode)
	_, failing, _, _ := f.createBody(t, g2.ID, "")
	f.list(t, failing.ID)
	f.run()
	refused("errored after a failed create", failing.ID)
	f.release()
	if code, body := capture("sbx-" + strings.Repeat("z", 20)); code != http.StatusNotFound {
		t.Fatalf("capture of an unknown sandbox = %d %s, want 404", code, body)
	}
	ran["unknown id 404s"] = true

	for _, name := range []string{"creating, unlisted", "names creating", "creating, listed pending", "errored after a failed create", "unknown id 404s"} {
		if !ran[name] {
			t.Fatalf("refusal cell %q never ran", name)
		}
	}
	if calls := f.os.lifecycleCalls(); slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "snapshot ") }) {
		t.Fatalf("a refused capture reached the substrate: %v", calls)
	}
	for _, groupID := range []string{g.ID, g2.ID} {
		if rows, err := f.st.SandboxSnapshots(context.Background(), f.ws, groupID, "", nil, f.now); err != nil || len(rows) != 0 {
			t.Fatalf("refused captures left %d snapshots in %s, %v", len(rows), groupID, err)
		}
	}
	f.settleCreates()
}

// Deleting a sandbox group while an async create is still unlisted marks the
// creating record terminated so late finishCreate settlement removes what
// OpenSandbox made via endCreate instead of stranding a live billed orphan,
// across REST, GraphQL, and MCP (w33/m1059 t001).
func TestDeleteGroupDuringAnUnlistedCreateTerminatesWhatItMakes(t *testing.T) {
	f := newCreatingFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	f.createGroup(t, "home") // first group is default, cannot be deleted
	f.svc.MaxGroups = 10

	type surfaceDelete struct {
		name string
		del  func(t *testing.T, groupID string)
	}
	surfaces := []surfaceDelete{
		{
			name: "REST",
			del: func(t *testing.T, groupID string) {
				t.Helper()
				if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+groupID, ""); code != http.StatusNoContent {
					t.Fatalf("REST delete group = %d %s, want 204", code, body)
				}
			},
		},
		{
			name: "GraphQL",
			del: func(t *testing.T, groupID string) {
				t.Helper()
				if out := gql.run("deleteSandboxGroup", `mutation($id: String!) { deleteSandboxGroup(id: $id) }`,
					map[string]any{"id": groupID}); out.Code != "" {
					t.Fatalf("GraphQL deleteSandboxGroup = %+v", out)
				}
			},
		},
		{
			name: "MCP",
			del: func(t *testing.T, groupID string) {
				t.Helper()
				if out := mcpd.call("delete_sandbox_group", map[string]any{"id": groupID}); out.Code != "" {
					t.Fatalf("MCP delete_sandbox_group = %+v", out)
				}
			},
		},
	}

	for _, sc := range surfaces {
		t.Run(sc.name, func(t *testing.T) {
			doomed := f.createGroup(t, "doomed-"+strings.ToLower(sc.name))
			f.hold(t, 0, "")
			code, sb, body, _ := f.createBody(t, doomed.ID, allowList)
			if code != http.StatusCreated || sb.Status != StatusCreating {
				t.Fatalf("create = %d %s, want 201 creating", code, body)
			}
			if f.os.idOf(sb.ID) != "" {
				t.Fatalf("sandbox %s should still be unlisted before group delete", sb.ID)
			}

			sc.del(t, doomed.ID)

			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusTerminated || got.TerminatedAt == nil {
				t.Fatalf("GET after group delete = %d %s, want terminated", code, body)
			}
			f.run()

			if f.os.idOf(sb.ID) != "" {
				t.Fatalf("late finishCreate stranded live sandbox %s after %s group delete", sb.ID, sc.name)
			}
			if phases := f.phases(sb.ID); slices.Contains(phases, string(StatusRunning)) {
				t.Fatalf("meter phases = %v, want no running billing after group delete", phases)
			}
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusTerminated {
				t.Fatalf("GET after late settle = %d %s, want still terminated", code, body)
			}
			if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.Errored {
				t.Fatalf("record after settle = %+v, want create cleared and not errored", r)
			}
			if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated, LifecycleTerminated}) {
				t.Fatalf("events = %v, want [created terminated]", got)
			}
		})
	}
}

// Workspace deletion racing an in-flight async create cleans up the created pod
// both when WorkspacePurger marks the creating record terminated pre-cascade
// and when sandbox_records has already cascaded away before settleCreate runs
// (w33/m1059 t001).
func TestWorkspacePurgeDuringAnUnlistedCreateTerminatesWhatItMakes(t *testing.T) {
	t.Run("pre-cascade purger marks creating record terminated", func(t *testing.T) {
		f := newCreatingFixture(t)
		f.hold(t, 0, "")
		code, sb, body, _ := f.createBody(t, "", "")
		if code != http.StatusCreated || sb.Status != StatusCreating {
			t.Fatalf("create = %d %s, want 201 creating", code, body)
		}
		purger := &WorkspacePurger{
			Client:  f.svc.Client,
			Keys:    lookupKeys{keys: map[string]string{f.ws: "key-a"}},
			Records: f.st,
			Now:     func() time.Time { return f.now },
		}
		if err := purger.PurgeWorkspace(context.Background(), f.ws); err != nil {
			t.Fatalf("PurgeWorkspace: %v", err)
		}
		if r := f.record(t, sb.ID); r.TerminatedAt == nil {
			t.Fatalf("creating record was not marked terminated by WorkspacePurger: %+v", r)
		}
		f.run()
		if f.os.idOf(sb.ID) != "" {
			t.Fatalf("late finishCreate left live orphan %s after WorkspacePurger", sb.ID)
		}
		if phases := f.phases(sb.ID); slices.Contains(phases, string(StatusRunning)) {
			t.Fatalf("meter phases = %v, want no running billing after workspace purge", phases)
		}
	})

	t.Run("post-cascade ErrNotFound in settleCreate removes pod", func(t *testing.T) {
		f := newCreatingFixture(t)
		f.hold(t, 0, "")
		code, sb, body, _ := f.createBody(t, "", allowList)
		if code != http.StatusCreated || sb.Status != StatusCreating {
			t.Fatalf("create = %d %s, want 201 creating", code, body)
		}
		// Simulate ON DELETE CASCADE removing sandbox_records when the tenant row goes.
		if _, err := f.st.Pool.Exec(context.Background(), `DELETE FROM sandbox_records WHERE workspace_id = $1 AND sandbox_id = $2`, f.ws, sb.ID); err != nil {
			t.Fatal(err)
		}
		f.run()
		if f.os.idOf(sb.ID) != "" {
			t.Fatalf("settleCreate left live orphan %s after sandbox_records cascade", sb.ID)
		}
		if phases := f.phases(sb.ID); slices.Contains(phases, string(StatusRunning)) {
			t.Fatalf("meter phases = %v, want no running billing after cascade", phases)
		}
		if ops := f.egress.recorded(); len(ops) < 2 || !strings.HasPrefix(ops[len(ops)-1], "delete ") {
			t.Fatalf("allow-list egress policy was not cleaned up after cascade: %v", ops)
		}
	})
}

// delete-sandbox-build returns Render's 409 image_in_use while an unlisted
// async create depends on the build (directly or via a snapshot of it), naming
// the creating sandbox for the owner and hiding it as "1 of other members" for
// another non-admin member, across REST, GraphQL, and MCP (w33/m1059 t001).
func TestDeleteImageRefusesWithImageInUseDuringAnUnlistedCreate(t *testing.T) {
	f := newSnapshotFixture(t)
	f.svc.Records, f.svc.Names, f.svc.Executions = f.st, f.st, f.st
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-b": f.ws}
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}

	cf := &creatingFixture{groupFixture: f.groupFixture}
	b := f.seedBuild(t, "creating-held", store.SandboxBuildSucceeded)
	buildPath := "/v1/sandbox-groups/" + f.group.ID + "/builds/" + b.ID

	src := f.sandbox(t, fmt.Sprintf(`"buildId":%q`, b.ID))
	snap, _ := f.available(t, src.ID, `{"kind":"filesystem"}`)
	f.terminate(t, src.ID)

	t.Run("direct buildId creating", func(t *testing.T) {
		cf.hold(t, 0, "")
		code, sb, body, _ := cf.createBody(t, f.group.ID, fmt.Sprintf(`,"buildId":%q`, b.ID))
		if code != http.StatusCreated || sb.Status != StatusCreating {
			t.Fatalf("create = %d %s, want 201 creating", code, body)
		}
		if f.os.idOf(sb.ID) != "" {
			t.Fatalf("sandbox %s should still be unlisted", sb.ID)
		}

		if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, sb.ID) {
			t.Fatalf("REST delete during unlisted create = %d %s, want 409 %s naming %s", code, body, CodeImageInUse, sb.ID)
		}
		if out := gql.run("deleteSandboxImage", `mutation($g: String!, $id: String!) { deleteSandboxImage(sandboxGroupId: $g, id: $id) }`,
			map[string]any{"g": f.group.ID, "id": b.ID}); out.Code != CodeImageInUse {
			t.Fatalf("GraphQL delete during unlisted create = %+v, want %s", out, CodeImageInUse)
		}
		if out := mcpd.call("delete_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": b.ID}); out.Code != CodeImageInUse {
			t.Fatalf("MCP delete during unlisted create = %+v, want %s", out, CodeImageInUse)
		}
		// Another non-admin member sees the creating sandbox counted in hidden, not named.
		if code, body := f.doAs(t, "id-b", http.MethodDelete, buildPath, ""); code != http.StatusConflict || errCode(body) != CodeImageInUse ||
			strings.Contains(body, sb.ID) || !strings.Contains(body, "1 of other members") {
			t.Fatalf("other-member delete during unlisted create = %d %s, want 409 %s counting 1 of other members without naming %s", code, body, CodeImageInUse, sb.ID)
		}
		// Build remains readable after refused deletes.
		if code, body := f.do(t, http.MethodGet, buildPath, ""); code != http.StatusOK {
			t.Fatalf("get build after refused delete = %d %s, want 200", code, body)
		}

		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
			t.Fatalf("terminate creating %s = %d %s", sb.ID, code, body)
		}
		cf.run()
	})

	t.Run("snapshot-restored creating holds even after snapshot deleted", func(t *testing.T) {
		cf.hold(t, 0, "")
		code, sb, body, _ := cf.createBody(t, f.group.ID, fmt.Sprintf(`,"snapshotId":%q`, snap.ID))
		if code != http.StatusCreated || sb.Status != StatusCreating {
			t.Fatalf("restore create = %d %s, want 201 creating", code, body)
		}
		if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+f.group.ID+"/snapshots/"+snap.ID, ""); code != http.StatusNoContent {
			t.Fatalf("delete snapshot = %d %s", code, body)
		}
		if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusConflict || errCode(body) != CodeImageInUse || !strings.Contains(body, sb.ID) {
			t.Fatalf("delete during unlisted snapshot restore = %d %s, want 409 %s naming %s", code, body, CodeImageInUse, sb.ID)
		}
		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
			t.Fatalf("terminate creating %s = %d %s", sb.ID, code, body)
		}
		cf.list(t, sb.ID) // OpenSandbox goes on creating it (w6/485)
		if code, body := f.do(t, http.MethodDelete, buildPath, ""); code != http.StatusNoContent {
			t.Fatalf("delete after all creating sandboxes terminated = %d %s, want 204", code, body)
		}
		cf.run()
	})
}

// Execution history and stop endpoints resolve an unlisted creating sandbox
// across REST, GraphQL, and MCP (empty list / SANDBOX_EXECUTION_NOT_FOUND
// rather than SANDBOX_NOT_FOUND) while enforcing owner visibility and
// agentSessionGate (w33/m1059 t002).
func TestExecutionsResolveUnlistedCreatingSandboxAcrossSurfaces(t *testing.T) {
	f := newCreatingFixture(t)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}

	f.hold(t, 0, "")
	code, sb, body, _ := f.createBody(t, "", "")
	if code != http.StatusCreated || sb.Status != StatusCreating {
		t.Fatalf("create = %d %s, want 201 creating", code, body)
	}
	const unknownExec = "exe-00000000000000000000"

	checkAll := func(when string) {
		t.Helper()
		// ListExecutions -> 200 [] on REST, GraphQL, MCP.
		if code, body := f.do(t, http.MethodGet, "/v1/sandboxes/"+sb.ID+"/execs?ownerId="+f.ws, ""); code != http.StatusOK || strings.TrimSpace(body) != "[]" {
			t.Fatalf("REST list execs %s = %d %s, want 200 []", when, code, body)
		}
		if out := gql.run("sandboxExecutions", `query($id: String!) { sandboxExecutions(id: $id) { id } }`,
			map[string]any{"id": sb.ID}); out.Code != "" {
			t.Fatalf("GraphQL sandboxExecutions %s = %+v, want empty list", when, out)
		}
		if out := mcpd.call("list_sandbox_executions", map[string]any{"id": sb.ID}); out.Code != "" {
			t.Fatalf("MCP list_sandbox_executions %s = %+v, want empty list", when, out)
		}

		// GetExecution -> 404 SANDBOX_EXECUTION_NOT_FOUND (not SANDBOX_NOT_FOUND).
		if code, body := f.do(t, http.MethodGet, "/v1/sandboxes/"+sb.ID+"/execs/"+unknownExec+"?ownerId="+f.ws, ""); code != http.StatusNotFound || errCode(body) != "SANDBOX_EXECUTION_NOT_FOUND" {
			t.Fatalf("REST get exec %s = %d %s, want 404 SANDBOX_EXECUTION_NOT_FOUND", when, code, body)
		}
		if out := gql.run("sandboxExecution", `query($id: String!, $e: String!) { sandboxExecution(id: $id, executionId: $e) { id } }`,
			map[string]any{"id": sb.ID, "e": unknownExec}); out.Code != "SANDBOX_EXECUTION_NOT_FOUND" {
			t.Fatalf("GraphQL sandboxExecution %s = %+v, want SANDBOX_EXECUTION_NOT_FOUND", when, out)
		}

		// StopExecution -> 404 SANDBOX_EXECUTION_NOT_FOUND on REST, GraphQL, MCP.
		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/execs/"+unknownExec+"/stop?ownerId="+f.ws, ""); code != http.StatusNotFound || errCode(body) != "SANDBOX_EXECUTION_NOT_FOUND" {
			t.Fatalf("REST stop exec %s = %d %s, want 404 SANDBOX_EXECUTION_NOT_FOUND", when, code, body)
		}
		if out := gql.run("stopSandboxExecution", `mutation($s: String!, $e: String!) { stopSandboxExecution(sandboxId: $s, executionId: $e) }`,
			map[string]any{"s": sb.ID, "e": unknownExec}); out.Code != "SANDBOX_EXECUTION_NOT_FOUND" {
			t.Fatalf("GraphQL stopSandboxExecution %s = %+v, want SANDBOX_EXECUTION_NOT_FOUND", when, out)
		}
		if out := mcpd.call("stop_sandbox_execution", map[string]any{"sandboxId": sb.ID, "executionId": unknownExec}); out.Code != "SANDBOX_EXECUTION_NOT_FOUND" {
			t.Fatalf("MCP stop_sandbox_execution %s = %+v, want SANDBOX_EXECUTION_NOT_FOUND", when, out)
		}

		// Owner visibility: another non-admin member still receives SANDBOX_NOT_FOUND.
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/v1/sandboxes/" + sb.ID + "/execs?ownerId=" + f.ws},
			{http.MethodGet, "/v1/sandboxes/" + sb.ID + "/execs/" + unknownExec + "?ownerId=" + f.ws},
			{http.MethodPost, "/v1/sandboxes/" + sb.ID + "/execs/" + unknownExec + "/stop?ownerId=" + f.ws},
		} {
			if code, body := f.doAs(t, "id-b", tc.method, tc.path, ""); code != http.StatusNotFound || errCode(body) != "SANDBOX_NOT_FOUND" {
				t.Fatalf("other member %s %s %s = %d %s, want 404 SANDBOX_NOT_FOUND", tc.method, tc.path, when, code, body)
			}
		}
	}

	checkAll("unlisted")
	f.list(t, sb.ID)
	checkAll("listed Pending")
	f.run()

	// Verify agentSessionGate is enforced on an unlisted creating record bound
	// to an agent session.
	sessionBoxID := ids.New(ids.Sandbox)
	until := f.now.Add(createLease)
	view, _ := json.Marshal(Sandbox{ID: sessionBoxID, Plan: DefaultPlan, Status: StatusCreating, Owner: "key-1", Workspace: f.ws})
	if err := f.st.RecordSandbox(context.Background(), store.SandboxRecord{
		WorkspaceID: f.ws, SandboxID: sessionBoxID, Owner: "key-1", View: view, CreatingUntil: &until, AgentSessionID: "ags-test123",
	}); err != nil {
		t.Fatal(err)
	}
	roBoxID := ids.New(ids.Sandbox)
	roView, _ := json.Marshal(Sandbox{ID: roBoxID, Plan: DefaultPlan, Status: StatusCreating, Owner: "key-ro", Workspace: f.ws})
	if err := f.st.RecordSandbox(context.Background(), store.SandboxRecord{
		WorkspaceID: f.ws, SandboxID: roBoxID, Owner: "key-ro", View: roView, CreatingUntil: &until, AgentSessionID: "ags-test123",
	}); err != nil {
		t.Fatal(err)
	}
	f.svc.Base.Workspace = fakeWorkspace{"key-1": f.ws, "key-ro": f.ws}
	f.svc.Base.KeyGrants = staticAPIKeyGrants{
		"key-1": {Grants: []core.KeyGrantEntry{
			{Permission: "sandboxes", Level: core.KeyLevelReadWrite},
			{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
		}},
		"key-ro": {Grants: []core.KeyGrantEntry{
			{Permission: "sandboxes", Level: core.KeyLevelReadWrite},
			{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
			{Permission: "agents", Level: core.KeyLevelRead},
		}},
	}
	// Key without agents:read gets SANDBOX_NOT_FOUND (not execution not found).
	if _, err := f.svc.ListExecutions(keyCtx("key-1"), sessionBoxID, "", 10); err == nil || !strings.Contains(err.Error(), "sandbox not found") {
		t.Fatalf("ListExecutions without agents:read = %v, want sandbox not found", err)
	}
	// Key with agents:read (but not agents:write) reads empty history and is
	// refused agents.manage on StopExecution.
	if execs, err := f.svc.ListExecutions(keyCtx("key-ro"), roBoxID, "", 10); err != nil || len(execs) != 0 {
		t.Fatalf("ListExecutions with agents:read = %v, %v, want empty slice", execs, err)
	}
	if err := f.svc.StopExecution(keyCtx("key-ro"), roBoxID, unknownExec); err == nil {
		t.Fatal("StopExecution with agents:read only succeeded, want api_key_permission_denied")
	} else {
		deniedForAgentsManage(t, err)
	}

	// A list applies the same gate to a creating record: without agents:read it
	// is left out, with it it is listed, and a grant that cannot be read
	// refuses the list.
	for _, tc := range []struct {
		key, id string
		want    bool
	}{{"key-1", sessionBoxID, false}, {"key-ro", roBoxID, true}} {
		boxes, err := f.svc.listFiltered(keyCtx(tc.key), nil, "", "")
		if err != nil {
			t.Fatalf("list as %s: %v", tc.key, err)
		}
		if got := slices.ContainsFunc(boxes, func(box Sandbox) bool { return box.ID == tc.id }); got != tc.want {
			t.Errorf("list as %s holds its creating agent-session sandbox = %v, want %v", tc.key, got, tc.want)
		}
	}
	f.svc.Base.KeyGrants = staticAPIKeyGrants{}
	if _, err := f.svc.listFiltered(keyCtx("key-1"), nil, "", ""); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Errorf("list with an unreadable grant = %v, want ErrAuthzUnavailable", err)
	}
}

// Finish the create after the live lookup missed it, just before the
// fallback reads its record. Settlement can itself read that record. The first
// creating reads find the create still going on.
type settleBeforeRecordRead struct {
	RecordStore
	creating atomic.Int32
	released atomic.Bool
	settle   func()
}

func (r *settleBeforeRecordRead) GetSandboxRecord(ctx context.Context, ws, id string) (store.SandboxRecord, error) {
	if r.creating.Add(-1) < 0 && !r.released.Swap(true) {
		r.settle()
	}
	return r.RecordStore.GetSandboxRecord(ctx, ws, id)
}

func TestSandboxReadAcrossCreateSettlement(t *testing.T) {
	f := newCreatingFixture(t)
	g := f.createGroup(t, "settling")
	f.hold(t, 0, "")
	f.svc.Records = &settleBeforeRecordRead{RecordStore: f.st, settle: f.run}
	code, sb, body, _ := f.createBody(t, g.ID, "")
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	code, got, body := f.getSandbox(t, "id-a", sb.ID)
	if code != http.StatusOK || got.ID != sb.ID || got.Status != StatusRunning {
		t.Fatalf("GET during settlement = %d %s, want the running sandbox", code, body)
	}
}

// A port verb finds the sandbox in that window too (w6/432).
func TestSandboxPortsAcrossCreateSettlement(t *testing.T) {
	port := func(id string, n int) string {
		return fmt.Sprintf(`{"protocol":"tcp","port":%d,"url":"https://%s--%d.%s"}`, n, id, n, portsTestDomain)
	}
	for _, tc := range []struct {
		name, method, path string
		want               int
		body               func(id string) string
	}{
		{"list", http.MethodGet, "", http.StatusOK, func(id string) string { return "[" + port(id, 8080) + "]" }},
		{"read", http.MethodGet, "/8080", http.StatusOK, func(id string) string { return port(id, 8080) }},
		{"expose", http.MethodPut, "/3000", http.StatusOK, func(id string) string { return port(id, 3000) }},
		{"hide", http.MethodDelete, "/8080", http.StatusNoContent, func(string) string { return "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCreatingFixture(t)
			f.svc.ExposedPorts, f.svc.PortsDomain, f.svc.PortRevokeWait = newExposedSet(), portsTestDomain, time.Millisecond
			g := f.createGroup(t, "settling")
			f.hold(t, 0, "")
			window := &settleBeforeRecordRead{RecordStore: f.st, settle: f.run}
			f.svc.Records = window
			code, sb, body, _ := f.createBody(t, g.ID, `,"exposedPorts":[{"protocol":"tcp","port":8080}]`)
			if code != http.StatusCreated || window.released.Load() {
				t.Fatalf("create: %d %s, settled %t; want it answered and still held", code, body, window.released.Load())
			}
			code, body = f.do(t, tc.method, "/v1/sandboxes/"+sb.ID+"/ports"+tc.path+"?ownerId="+f.ws, "")
			if want := tc.body(sb.ID); code != tc.want || strings.TrimSpace(body) != want {
				t.Errorf("%s during settlement = %d %s, want %d %s", tc.name, code, body, tc.want, want)
			}
			if !window.released.Load() {
				t.Error("the create never settled between the live lookup and the record read")
			}
		})
	}
}

// windowVerb is a by-id verb: want is its answer on a sandbox that runs, and
// code the error code of one that is an error.
type windowVerb struct {
	name, method, path, body string
	want                     int
	code                     string
}

var windowVerbs = []windowVerb{
	{"exec", http.MethodPost, "/exec", `{"command":"true"}`, http.StatusOK, ""},
	{"mint a run token", http.MethodPost, "/runs/stream/token", "", http.StatusCreated, ""},
	{"mint a download token", http.MethodPost, "/files/download/token?path=/tmp/a", "", http.StatusCreated, ""},
	{"mint an upload token", http.MethodPost, "/files/upload/token?path=/tmp/a", "", http.StatusCreated, ""},
	{"list executions", http.MethodGet, "/execs", "", http.StatusOK, ""},
	{"read an execution", http.MethodGet, "/execs/exe-00000000000000000000", "", http.StatusNotFound, "SANDBOX_EXECUTION_NOT_FOUND"},
	{"stop an execution", http.MethodPost, "/execs/exe-00000000000000000000/stop", "", http.StatusNotFound, "SANDBOX_EXECUTION_NOT_FOUND"},
	{"capture", http.MethodPost, "/snapshots", `{"kind":"filesystem"}`, http.StatusAccepted, ""},
	{"suspend", http.MethodPost, "/suspend", "", http.StatusAccepted, ""},
	{"resume", http.MethodPost, "/resume", "", http.StatusConflict, "SANDBOX_LIFECYCLE_CONFLICT"},
	{"terminate", http.MethodPost, "/terminate", "", http.StatusNoContent, ""},
}

// call makes the verb on the sandbox id. Its deadline ends a verb that waits
// for a sandbox it should have answered for, which a route's own wait would
// hold for minutes.
func (v windowVerb) call(ctx context.Context, f *creatingFixture, id string) (int, string) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req := httptest.NewRequest(v.method, "/v1/sandboxes/"+id+v.path, strings.NewReader(v.body)).WithContext(ctx)
	if v.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// newWindowFixture is a creating fixture that captures snapshots too, and a
// sandbox in it whose create answered and is held until the window settles it.
func newWindowFixture(t *testing.T) (*creatingFixture, Sandbox, *settleBeforeRecordRead) {
	t.Helper()
	captures := newSnapshotFixture(t)
	f := &creatingFixture{groupFixture: captures.groupFixture, egress: &fakeSandboxEgress{}}
	f.svc.Names, f.svc.Executions, f.svc.Lifecycle, f.svc.SandboxEgress = f.st, f.st, f.st, f.egress
	f.svc.Meter.Store = storedMeter{f.meter, f.st}
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-b": f.ws, "key-1": f.ws}
	f.hold(t, 0, "")
	window := &settleBeforeRecordRead{RecordStore: f.st, settle: f.run}
	f.svc.Records = window
	code, sb, body, _ := f.createBody(t, captures.group.ID, "")
	if code != http.StatusCreated || window.released.Load() {
		t.Fatalf("create: %d %s, settled %t; want it answered and still held", code, body, window.released.Load())
	}
	return f, sb, window
}

// Every other by-id verb finds the sandbox in that window too (w6/461),
// answering as it does once the create has settled.
func TestSandboxVerbsAcrossCreateSettlement(t *testing.T) {
	for _, v := range windowVerbs {
		t.Run(v.name, func(t *testing.T) {
			for _, settled := range []bool{true, false} {
				f, sb, window := newWindowFixture(t)
				if settled {
					window.released.Store(true)
					f.run()
				}
				code, body := v.call(identityCtx("id-a"), f, sb.ID)
				if code != v.want || errCode(body) != v.code {
					t.Errorf("settled before it %t: %d %s, want %d %s", settled, code, body, v.want, v.code)
				}
				if !window.released.Load() {
					t.Error("the create never settled between the live lookup and the record read")
				}
			}
		})
	}
}

// beforeEnd runs before, once, as a terminate or a group delete that read the
// sandbox creating is about to end it: another replica gets there first.
type beforeEnd struct {
	RecordStore
	ran    atomic.Bool
	before func()
}

func (r *beforeEnd) EndSandboxCreate(ctx context.Context, ws, id string, at time.Time) (bool, error) {
	if !r.ran.Swap(true) {
		r.before()
	}
	return r.RecordStore.EndSandboxCreate(ctx, ws, id, at)
}

// A terminate, or a delete of the sandbox's group, that loses the race to end
// the create still ends the sandbox (w6/484): one that settled first is
// terminated in OpenSandbox, and one that failed or was ended first ends once.
// Either way nothing is left running or metered, its end is recorded once, and
// its slot and policy are given back.
func TestAnEndThatLosesTheCreateEndsTheSandbox(t *testing.T) {
	terminate := func(f *creatingFixture, t *testing.T, sb Sandbox) {
		t.Helper()
		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
			t.Errorf("terminate = %d %s, want 204", code, body)
		}
	}
	deleteGroup := func(f *creatingFixture, t *testing.T, sb Sandbox) {
		t.Helper()
		if code, body := f.do(t, http.MethodDelete, "/v1/sandbox-groups/"+sb.SandboxGroupID, ""); code != http.StatusNoContent {
			t.Errorf("delete the group = %d %s, want 204", code, body)
		}
		if code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+sb.SandboxGroupID, ""); code != http.StatusNotFound {
			t.Errorf("the group after its delete = %d %s, want 404", code, body)
		}
		if groups, err := f.st.ClaimStaleSandboxGroupDeletes(context.Background(), 0); err != nil || len(groups) != 0 {
			t.Errorf("group deletes left to the sweeper = %+v, %v, want none", groups, err)
		}
	}
	terminateListed := func(f *creatingFixture, t *testing.T, sb Sandbox) {
		t.Helper()
		terminate(f, t, sb)
		f.list(t, sb.ID) // what its create makes is there for the delete to end
	}
	for _, tc := range []struct {
		name       string
		failStatus int
		end        func(*creatingFixture, *testing.T, Sandbox)
		first      func(*creatingFixture, *testing.T, Sandbox)
		status     Status
		events     []string
	}{
		{"terminate, settled first", 0, terminate, nil, StatusTerminated, []string{LifecycleCreated, LifecycleReady, LifecycleTerminated}},
		{"terminate, failed first", http.StatusGatewayTimeout, terminate, nil, StatusTerminated, []string{LifecycleCreated, LifecycleErrored, LifecycleTerminated}},
		{"terminate, terminated first", 0, terminate, terminate, StatusTerminated, []string{LifecycleCreated, LifecycleTerminated}},
		{"group delete, settled first", 0, deleteGroup, nil, StatusTerminated, []string{LifecycleCreated, LifecycleReady, LifecycleTerminated}},
		{"group delete, failed first", http.StatusGatewayTimeout, deleteGroup, nil, StatusErrored, []string{LifecycleCreated, LifecycleErrored}},
		{"group delete, terminated first", 0, deleteGroup, terminateListed, StatusTerminated, []string{LifecycleCreated, LifecycleTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCreatingFixture(t)
			// Two events of one instant are one: a second end must not hide.
			var ticks atomic.Int64
			f.svc.Clock = func() time.Time { return f.now.Add(time.Duration(ticks.Add(1)) * time.Millisecond) }
			f.createGroup(t, "home") // the default group cannot be deleted
			g := f.setLimit(t, f.createGroup(t, "raced"), 1)
			f.hold(t, tc.failStatus, podReadyTimeoutCode)
			window := &beforeEnd{RecordStore: f.st}
			f.svc.Records = window
			code, sb, body, _ := f.createBody(t, g.ID, allowList)
			if code != http.StatusCreated {
				t.Fatalf("create = %d %s", code, body)
			}
			window.before = f.run
			if tc.first != nil {
				window.before = func() { tc.first(f, t, sb) }
			}

			tc.end(f, t, sb)
			if !window.ran.Load() {
				t.Fatal("nothing got there first: the window never opened")
			}
			f.run()

			(&IdleSuspender{Service: f.svc, Tenants: f.meter}).Sweep(context.Background())
			if f.os.idOf(sb.ID) != "" {
				t.Error("the sandbox is left in OpenSandbox")
			}
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != tc.status {
				t.Errorf("GET = %d %s, want %s", code, body, tc.status)
			}
			if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.TerminatedAt == nil {
				t.Errorf("record = %+v, want it ended and its create forgotten", r)
			}
			if got := f.events(t, sb.ID); !slices.Equal(got, tc.events) {
				t.Errorf("events = %v, want %v", got, tc.events)
			}
			if phases := f.phases(sb.ID); len(phases) > 0 && phases[len(phases)-1] != string(StatusTerminated) {
				t.Errorf("meter phases = %v, want it closed", phases)
			}
			if m := f.member(t, sb.ID); m.GroupID != "" {
				t.Errorf("binding = %+v, want its slot given back", m)
			}
			if ops := f.egress.recorded(); !strings.HasPrefix(ops[len(ops)-1], "delete ") {
				t.Errorf("policy calls = %v, want the allow-list removed", ops)
			}
		})
	}
}

// raceSettled runs settled once a create has claimed its settlement, before
// what follows it, and ending as a terminate is about to record its end.
type raceSettled struct {
	RecordStore
	settled, ending func()
}

func (r *raceSettled) SettleSandboxCreate(ctx context.Context, ws, id string) (bool, error) {
	ok, err := r.RecordStore.SettleSandboxCreate(ctx, ws, id)
	if ok {
		r.settled()
	}
	return ok, err
}

func (r *raceSettled) RecordSandbox(ctx context.Context, rec store.SandboxRecord) error {
	if rec.TerminatedAt != nil {
		r.ending()
	}
	return r.RecordStore.RecordSandbox(ctx, rec)
}

// A sandbox terminated between its create's settlement and the running sample
// that follows it is not metered after it: the meter ends closed, whichever of
// the two samples comes last (w6/484).
func TestATerminateAsTheCreateSettlesLeavesTheMeterClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		race func(*readFixture, *raceSettled, func())
	}{
		{"the terminate ends before the running sample", func(f *readFixture, r *raceSettled, terminate func()) {
			r.settled, r.ending = terminate, func() {}
			f.run()
		}},
		{"the running sample comes before the end is recorded", func(f *readFixture, r *raceSettled, terminate func()) {
			settled, ending := make(chan struct{}), make(chan struct{})
			r.settled = func() { close(settled); <-ending }
			r.ending = func() { close(ending); f.settleCreates() }
			unblock(f.listed)
			unblock(f.ready)
			<-settled
			terminate()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReadFixture(t)
			f.hold(t, 0, "")
			race := &raceSettled{RecordStore: f.st}
			f.svc.Records = race
			_, sb, _, _ := f.createBody(t, "", "")
			tc.race(f, race, func() {
				if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
					t.Errorf("terminate = %d %s, want 204", code, body)
				}
			})
			ended := f.metered(t, sb.ID)
			if ended.phase != string(StatusTerminated) || ended.open || ended.charged > time.Second {
				t.Errorf("meter = %+v, want it closed at the terminate", ended)
			}
			f.pass(MeterInterval)
			f.poll()
			f.want(t, "after the next poll", sb.ID, ended)
		})
	}
}

// terminateUnlisted creates a sandbox in groupID and terminates it before
// OpenSandbox lists it.
func (f *creatingFixture) terminateUnlisted(t *testing.T, groupID, fields string) Sandbox {
	t.Helper()
	code, sb, body, _ := f.createBody(t, groupID, fields)
	if code != http.StatusCreated || f.os.idOf(sb.ID) != "" {
		t.Fatalf("create = %d %s, listed as %q, want it answered and unlisted", code, body, f.os.idOf(sb.ID))
	}
	f.terminate(t, sb.ID)
	return sb
}

func (f *creatingFixture) terminate(t *testing.T, id string) {
	t.Helper()
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+id+"/terminate?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("terminate = %d %s, want 204", code, body)
	}
}

// A sandbox terminated before OpenSandbox lists it stays terminated (w6/485)
// while OpenSandbox goes on creating it, in whatever state it lists it: its
// reads and lists say so, a second terminate adds no event, and the slot it
// gave back is one slot, which the next create takes and keeps once the first
// one's create or the sweep has removed what was made.
func TestASandboxTerminatedBeforeItIsListedStaysTerminated(t *testing.T) {
	for _, state := range []string{"Pending", "Running", "Failed"} {
		for _, swept := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, swept=%v", state, swept), func(t *testing.T) {
				f := newCreatingFixture(t)
				// Two events of one instant are one: a second end must not hide.
				var ticks atomic.Int64
				f.svc.Clock = func() time.Time { return f.now.Add(time.Duration(ticks.Add(1)) * time.Millisecond) }
				g := f.setLimit(t, f.createGroup(t, "ended"), 1)
				f.hold(t, 0, "")
				sb := f.terminateUnlisted(t, g.ID, allowList)
				_, first, _ := f.getSandbox(t, "id-a", sb.ID)
				f.list(t, sb.ID)
				f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.state = state })

				ended := func(when string) {
					t.Helper()
					code, got, body := f.getSandbox(t, "id-a", sb.ID)
					if code != http.StatusOK || got.Status != StatusTerminated || got.TerminatedAt == nil || !got.TerminatedAt.Equal(*first.TerminatedAt) {
						t.Errorf("GET %s = %d %s, want it terminated at %s", when, code, body, first.TerminatedAt)
					}
					for query, want := range map[string]int{
						"": 0, "&status=creating,running,errored": 0, "&sandboxGroupId=" + g.ID: 0,
						"&status=terminated": 1, "&status=terminated&sandboxGroupId=" + g.ID: 1,
					} {
						held := core.Filter(f.listIDs(t, query), func(id string) bool { return id == sb.ID })
						if len(held) != want {
							t.Errorf("list%s %s holds it %d times, want %d", query, when, len(held), want)
						}
					}
					f.terminate(t, sb.ID)
					if got := f.events(t, sb.ID); !slices.Equal(got, []string{LifecycleCreated, LifecycleTerminated}) {
						t.Errorf("events after a second terminate %s = %v, want created and terminated", when, got)
					}
				}
				ended("once OpenSandbox lists it")

				code, next, body, _ := f.createBody(t, g.ID, "")
				if code != http.StatusCreated {
					t.Fatalf("a create in the one-slot group = %d %s, want 201: the terminate gave the slot back", code, body)
				}
				full := func(when string) {
					t.Helper()
					if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
						t.Errorf("a third create %s = %d %s, want 429: the second holds the only slot", when, code, body)
					}
				}
				full("while the first is still listed")
				if swept {
					(&IdleSuspender{Service: f.svc, Tenants: f.meter}).Sweep(context.Background())
					if f.os.idOf(sb.ID) != "" || f.record(t, sb.ID).CreatingUntil != nil {
						t.Errorf("after the sweep OpenSandbox holds %q, record %+v, want it removed and its create forgotten", f.os.idOf(sb.ID), f.record(t, sb.ID))
					}
				}
				f.run()
				if f.os.idOf(sb.ID) != "" || f.record(t, sb.ID).CreatingUntil != nil {
					t.Errorf("once its create ended OpenSandbox holds %q, record %+v, want it removed and its create forgotten", f.os.idOf(sb.ID), f.record(t, sb.ID))
				}
				ended("once it is removed")
				if code, got, body := f.getSandbox(t, "id-a", next.ID); code != http.StatusOK || got.Status != StatusRunning || got.SandboxGroupID != g.ID {
					t.Errorf("GET of the second = %d %s, want it running in %s", code, body, g.ID)
				}
				full("once the first is removed")
			})
		}
	}
}

// Every by-id verb answers for a sandbox terminated before OpenSandbox lists it
// as it does once what its create made is removed, and none of them acts on it.
func TestVerbsOnWhatATerminatedCreateMakes(t *testing.T) {
	for _, v := range byIDVerbs {
		t.Run(v.name, func(t *testing.T) {
			f, sb, window := newRoutedFixture(t)
			window.settled = true // held until run below
			f.terminate(t, sb.ID)
			f.list(t, sb.ID)
			answers := map[string]string{}
			for _, state := range []string{"Pending", "Running"} {
				f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.state = state })
				acted := len(f.os.lifecycleCalls())
				code, body := v.call(identityCtx("id-a"), f, sb.ID)
				answers[state] = fmt.Sprintf("%d %s", code, body)
				if calls := f.os.lifecycleCalls(); len(calls) != acted {
					t.Errorf("%s: the verb reached OpenSandbox: %v", state, calls[acted:])
				}
			}
			f.run()
			code, body := v.call(identityCtx("id-a"), f, sb.ID)
			want := fmt.Sprintf("%d %s", code, body)
			for state, got := range answers {
				if got != want {
					t.Errorf("while listed %s = %s, want %s", state, got, want)
				}
			}
			if len(f.gwArgv) != 0 {
				t.Errorf("commands run in it = %v, want none", f.gwArgv)
			}
		})
	}
}

// What a verb on a running sandbox reads is unchanged: OpenSandbox, and never
// the sandbox's record.
func TestVerbsOnARunningSandboxReadNoRecord(t *testing.T) {
	for _, v := range byIDVerbs {
		t.Run(v.name, func(t *testing.T) {
			f, sb, window := newRoutedFixture(t)
			window.settled = true
			f.run()
			window.reads = nil
			if code, body := v.call(identityCtx("id-a"), f, sb.ID); code != v.want {
				t.Fatalf("%d %s, want %d", code, body, v.want)
			}
			if len(window.reads) != 0 {
				t.Errorf("record reads = %q, want none", window.reads)
			}
		})
	}
}

// atCreatesRead runs around once, before or after a list reads the creates in
// flight.
type atCreatesRead struct {
	RecordStore
	before, after func()
}

func (r *atCreatesRead) CreatingSandboxes(ctx context.Context, ws string) ([]store.SandboxRecord, error) {
	before, after := r.before, r.after
	r.before, r.after = nil, nil
	if before != nil {
		before()
	}
	records, err := r.RecordStore.CreatingSandboxes(ctx, ws)
	if after != nil {
		after()
	}
	return records, err
}

// A list made as a create ends holds the sandbox once, in the state the create
// left it: running when it settled, terminated when a terminate ended it.
func TestAListAcrossTheEndOfACreate(t *testing.T) {
	for _, terminated := range []bool{false, true} {
		for _, before := range []bool{false, true} {
			t.Run(fmt.Sprintf("terminated=%v, before the read=%v", terminated, before), func(t *testing.T) {
				f := newCreatingFixture(t)
				f.hold(t, 0, "")
				window := &atCreatesRead{RecordStore: f.st}
				f.svc.Records = window
				_, sb, _, _ := f.createBody(t, "", "")
				want := StatusRunning
				if terminated {
					want = StatusTerminated
					f.terminate(t, sb.ID)
					f.list(t, sb.ID)
				}
				if before {
					window.before = f.run
				} else {
					window.after = f.run
				}
				boxes, err := f.svc.listFiltered(core.WithWorkspace(identityCtx("id-a"), f.ws), renderListStatuses, "", "")
				if err != nil {
					t.Fatal(err)
				}
				if len(boxes) != 1 || boxes[0].ID != sb.ID || boxes[0].Status != want {
					t.Errorf("list = %+v, want %s once, %s", boxes, sb.ID, want)
				}
			})
		}
	}
}

// afterAdmissionList runs listed once an admission has read OpenSandbox's list.
type afterAdmissionList struct {
	GroupStore
	listed func()
}

type listedAdmission struct {
	store.SandboxAdmission
	listed func()
}

func (g *afterAdmissionList) WithSandboxAdmission(ctx context.Context, ws string, fn func(store.SandboxAdmission) error) error {
	return g.GroupStore.WithSandboxAdmission(ctx, ws, func(adm store.SandboxAdmission) error { return fn(listedAdmission{adm, g.listed}) })
}

func (a listedAdmission) EnsureDefault(ctx context.Context, limit int) (store.SandboxGroup, error) {
	a.listed()
	return a.SandboxAdmission.EnsureDefault(ctx, limit)
}

// A create in a full group is admitted into the slot of a sandbox terminated
// before OpenSandbox listed it, also when what that sandbox's create made is
// removed just after the admission read the list that still holds it.
func TestAnAdmissionAcrossTheRemovalOfATerminatedCreate(t *testing.T) {
	f := newCreatingFixture(t)
	g := f.setLimit(t, f.createGroup(t, "removed"), 1)
	f.hold(t, 0, "")
	sb := f.terminateUnlisted(t, g.ID, "")
	f.list(t, sb.ID)
	f.svc.Groups = &afterAdmissionList{GroupStore: f.svc.Groups, listed: f.run}
	if code, body := f.create(t, g.ID); code != http.StatusCreated || f.os.idOf(sb.ID) != "" {
		t.Errorf("create = %d %s, OpenSandbox holds the first as %q, want 201 and it removed", code, body, f.os.idOf(sb.ID))
	}
	f.settleCreates()
}

// A poll or a read can find running what the create of a terminated sandbox
// made, before that create removes it. It is charged for none of that time,
// while a sandbox created beside it and left alone is.
func TestATerminatedCreateIsChargedForNothing(t *testing.T) {
	ctx := context.Background()
	f := newCreatingFixture(t)
	f.hold(t, 0, "")
	ended := f.terminateUnlisted(t, "", "")
	_, left, _, _ := f.createBody(t, "", "")
	f.svc.Meter.Client = f.svc.Client
	for _, id := range []string{ended.ID, left.ID} {
		f.list(t, id)
	}
	step := func() {
		f.svc.Meter.poll(ctx)
		for _, id := range []string{ended.ID, left.ID} {
			f.getSandbox(t, "id-a", id)
		}
		f.now = f.now.Add(MeterInterval)
	}
	step() // both listed Pending
	for _, id := range []string{ended.ID, left.ID} {
		f.os.set(f.os.idOf(id), func(b *fakeBox) { b.state = "Running" })
	}
	step()
	step()
	f.run()
	step()
	step()

	charged := func(id string) (quantity, intervals int64) {
		t.Helper()
		if err := f.st.Pool.QueryRow(ctx, `SELECT
			(SELECT COALESCE(sum(quantity), 0)::bigint FROM usage_hourly WHERE workspace_id = $1 AND service_id = $2),
			(SELECT count(*) FROM sandbox_running_intervals WHERE workspace_id = $1 AND sandbox_id = $2)`,
			f.ws, id).Scan(&quantity, &intervals); err != nil {
			t.Fatal(err)
		}
		return quantity, intervals
	}
	if quantity, intervals := charged(ended.ID); quantity != 0 || intervals != 0 {
		t.Errorf("the terminated sandbox has %d of usage over %d running intervals, want none", quantity, intervals)
	}
	if quantity, intervals := charged(left.ID); quantity == 0 || intervals != 1 {
		t.Errorf("the sandbox left alone has %d of usage over %d running intervals, want some over one", quantity, intervals)
	}
	if phases := f.phases(ended.ID); slices.Contains(phases, string(StatusRunning)) || f.os.idOf(ended.ID) != "" {
		t.Errorf("meter phases = %v, OpenSandbox holds %q, want it never running and removed", phases, f.os.idOf(ended.ID))
	}
}

// A command that waits for the create opens that window on each poll, not only
// on its first lookup, and answers that the sandbox is still being created
// when its wait runs out.
func TestAnExecThatWaitsForTheCreateCrossesItsSettlement(t *testing.T) {
	f, sb, window := newWindowFixture(t)
	window.creating.Store(3)
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/exec", `{"command":"true"}`); code != http.StatusOK || !window.released.Load() {
		t.Errorf("exec settled on its fourth lookup = %d %s, settled %t, want it run", code, body, window.released.Load())
	}

	f, sb, window = newWindowFixture(t)
	window.released.Store(true) // never settled
	ctx := withResumeWait(identityCtx("id-a"), 5*time.Millisecond)
	if _, err := f.svc.ExecBuffered(ctx, ExecRequest{OwnerID: f.ws, SandboxID: sb.ID, Command: "true"}); !hasCode(err, CodeSandboxCreating) {
		t.Errorf("exec whose wait ran out = %v, want %s", err, CodeSandboxCreating)
	}
}

// A sandbox the caller may not see answers every verb as an id that exists
// nowhere does, while it is created, as its create settles and once it runs:
// another member's, and an agent session's to a key without agents.view.
func TestASandboxTheCallerMayNotSeeExistsNowhereAcrossItsCreate(t *testing.T) {
	nowhere := ids.New(ids.Sandbox)
	unseen := func(t *testing.T, ctx context.Context, f *creatingFixture, v windowVerb, id string) {
		t.Helper()
		wantCode, want := v.call(ctx, f, nowhere)
		if wantCode != http.StatusNotFound || errCode(want) != "SANDBOX_NOT_FOUND" {
			t.Fatalf("an id that exists nowhere = %d %s, want 404 SANDBOX_NOT_FOUND", wantCode, want)
		}
		if code, body := v.call(ctx, f, id); code != wantCode || strings.ReplaceAll(body, id, nowhere) != want {
			t.Errorf("a sandbox the caller may not see = %d %s, want %d %s", code, body, wantCode, want)
		}
	}
	for _, v := range windowVerbs {
		t.Run(v.name, func(t *testing.T) {
			f, sb, window := newWindowFixture(t)
			other := identityCtx("id-b")
			window.creating.Store(math.MaxInt32)
			unseen(t, other, f, v, sb.ID)
			window.creating.Store(0)
			// The id that exists nowhere is read first, and would settle it.
			if code, body := v.call(other, f, sb.ID); code != http.StatusNotFound || errCode(body) != "SANDBOX_NOT_FOUND" || !window.released.Load() {
				t.Errorf("as its create settles = %d %s, settled %t, want 404 SANDBOX_NOT_FOUND", code, body, window.released.Load())
			}
			unseen(t, other, f, v, sb.ID)
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusRunning {
				t.Errorf("its owner reads it %d %s after the refusals, want it running", code, body)
			}

			bound, until := ids.New(ids.Sandbox), f.now.Add(createLease)
			view, err := json.Marshal(Sandbox{ID: bound, Plan: DefaultPlan, Status: StatusCreating, Owner: "key-1", Workspace: f.ws})
			if err != nil {
				t.Fatal(err)
			}
			if err := f.st.RecordSandbox(context.Background(), store.SandboxRecord{
				WorkspaceID: f.ws, SandboxID: bound, Owner: "key-1", View: view, CreatingUntil: &until, AgentSessionID: "ags-test123",
			}); err != nil {
				t.Fatal(err)
			}
			f.svc.Base.KeyGrants = staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
				{Permission: "sandboxes", Level: core.KeyLevelReadWrite},
				{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
				{Permission: "sandbox_files", Level: core.KeyLevelExecute},
			}}}
			unseen(t, keyCtx("key-1"), f, v, bound)
			if r := f.record(t, bound); r.TerminatedAt != nil || r.CreatingUntil == nil {
				t.Errorf("the session's record = %+v after the refusal, want it still creating", r)
			}
		})
	}
}
