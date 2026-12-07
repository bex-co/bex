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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	return f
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
// errored, in the default list as on Render, gives its slot back, leaves
// nothing in OpenSandbox and removes its allow-list policy. A retry is
// admitted into the same group, and a terminate turns it terminated.
func TestACreateThatFailsAfterItsAnswerReadsErrored(t *testing.T) {
	f := newCreatingFixture(t)
	g := f.setLimit(t, f.createGroup(t, "failing"), 1)
	f.hold(t, http.StatusGatewayTimeout, podReadyTimeoutCode)
	code, sb, body, _ := f.createBody(t, g.ID, allowList)
	if code != http.StatusCreated || sb.Status != StatusCreating {
		t.Fatalf("create = %d %s, want 201 creating", code, body)
	}
	f.list(t, sb.ID)
	f.run()

	if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusErrored || got.SandboxGroupID != g.ID {
		t.Fatalf("GET = %d %s, want 200 errored in %s", code, body, g.ID)
	}
	for query, want := range map[string]bool{"": true, "&status=errored": true, "&status=creating,running": false, "&status=terminated": false} {
		if got := slices.Contains(f.listIDs(t, query), sb.ID); got != want {
			t.Errorf("list%s holds the errored sandbox: %v, want %v", query, got, want)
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
	if code, body := f.do(t, http.MethodPost, mint, ""); code != http.StatusConflict || errCode(body) != CodeSandboxNotRunning {
		t.Errorf("connect-token mint = %d %s, want 409 %s", code, body, CodeSandboxNotRunning)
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
	if code, got, body := f.getSandbox(t, "id-a", never); code != http.StatusOK || got.Status != StatusErrored {
		t.Errorf("GET of the create that never ran = %d %s, want errored", code, body)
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
