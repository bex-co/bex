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
	"cmp"
	"context"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Each transition's trigger (what made it) and source (the surface of the
// request that made it), as docs/render-artifacts/sandbox-groups.md
// § Lifecycle events tabulates them for Render's events of 2026-12-24
// (w8-routine/m992).

// via is the caller's request through a transport, with a user agent.
func via(transport, agent string) context.Context {
	return core.WithRequestOrigin(callerCtx(), core.RequestOrigin{Transport: transport, UserAgent: agent})
}

// requestSurfaces are the surfaces a caller's request comes through, with
// the source each one records.
var requestSurfaces = []struct {
	name   string
	ctx    func() context.Context
	source string
}{
	{"the CLI", func() context.Context { return via(core.TransportREST, "render-cli/2.46.0 bex/0.9.0") }, SourceCLI},
	{"an SDK", func() context.Context { return via(core.TransportREST, "render-python/1.18.0") }, SourceSDK},
	{"REST", func() context.Context { return via(core.TransportREST, "curl/8.5.0") }, SourceAPI},
	{"MCP", func() context.Context { return via(core.TransportMCP, "claude-code/2.0.0") }, SourceAPI},
	{"the dashboard", func() context.Context { return dashboardCtx("id-a", "ada@example.com") }, SourceDashboard},
}

// written is the pair an event was written with, before the read-time
// mapping of a legacy surface trigger (storedCause), so a site that still
// wrote the surface as its trigger is caught.
func written(e store.SandboxLifecycleEvent) lifecycleCause {
	return lifecycleCause{trigger: e.Trigger, source: e.Source}
}

// eventsOf are the sandbox's events of one lifecycle type, as written.
func eventsOf(events *spyLifecycleStore, sandboxID, lifecycleType string) []store.SandboxLifecycleEvent {
	var out []store.SandboxLifecycleEvent
	for _, e := range events.list() {
		if e.SandboxID == sandboxID && e.LifecycleType == lifecycleType {
			out = append(out, e)
		}
	}
	return out
}

// An explicit suspend, resume or terminate is MANUAL through the surface its
// request came through, and is the caller's.
func TestAnExplicitTransitionIsManualThroughItsSurface(t *testing.T) {
	for _, sc := range requestSurfaces {
		t.Run(sc.name, func(t *testing.T) {
			f := newIdleFixture(t)
			events := &spyLifecycleStore{}
			f.svc.Lifecycle = events
			f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
			want := lifecycleCause{trigger: TriggerManual, source: sc.source}
			if err := f.svc.Suspend(sc.ctx(), "os-1"); err != nil {
				t.Fatal(err)
			}
			f.os.set("os-1", func(b *fakeBox) { b.state, b.next = "Paused", "" })
			if err := f.svc.Resume(sc.ctx(), "os-1"); err != nil {
				t.Fatal(err)
			}
			f.os.set("os-1", func(b *fakeBox) { b.state, b.next = "Running", "" })
			if err := f.svc.Terminate(sc.ctx(), "os-1"); err != nil {
				t.Fatal(err)
			}
			for _, lifecycleType := range []string{LifecycleSuspending, LifecycleResuming, LifecycleTerminated} {
				got := eventsOf(events, "os-1", lifecycleType)
				if len(got) != 1 || written(got[0]) != want || got[0].ActorSubject != "id-a" {
					t.Errorf("%s events = %+v, want one %+v by id-a", lifecycleType, got, want)
				}
			}
		})
	}
}

// A create is MANUAL through its surface, with the caller; the READY its
// request settles carries the same pair and no caller, as every READY.
func TestACreateIsManualThroughItsSurface(t *testing.T) {
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	f.svc.Templates = map[string]Template{"base": {Image: "bash:5.3", Entrypoint: []string{"sh"}, CPU: "1", Memory: "2Gi"}}
	f.svc.DefaultTemplate = "base"
	box, err := f.svc.Create(via(core.TransportREST, "render-cli/2.46.0"), CreateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	want := lifecycleCause{trigger: TriggerManual, source: SourceCLI}
	created := eventsOf(events, box.ID, LifecycleCreated)
	if len(created) != 1 || written(created[0]) != want || created[0].ActorSubject != "id-a" {
		t.Fatalf("CREATED = %+v, want one %+v by id-a", created, want)
	}
	ready := eventsOf(events, box.ID, LifecycleReady)
	if len(ready) != 1 || written(ready[0]) != want || ready[0].ActorSubject != "" {
		t.Fatalf("READY = %+v, want one %+v with no caller", ready, want)
	}
}

// A command's wake is CONNECTION through the exec's surface, and the
// caller's; the idle suspend before it is IDLE_TIMEOUT, with no source and no
// caller.
func TestAnExecWakeIsAConnectionThroughItsSurface(t *testing.T) {
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	f.os.add("os-1", "Running", f.now.Add(-16*time.Minute), "900", nil)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("sweep suspended %d, want 1", n)
	}
	if got := eventsOf(events, "os-1", LifecycleSuspending); len(got) != 1 || written(got[0]) != idleCause || got[0].ActorSubject != "" {
		t.Fatalf("SUSPENDING = %+v, want one IDLE_TIMEOUT with no source or caller", got)
	}
	if _, err := f.svc.Get(callerCtx(), "os-1"); err != nil { // settles to Paused
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour)
	rr := httptest.NewRecorder()
	ctx := via(core.TransportREST, "render-cli/2.46.0")
	if err := f.svc.StreamExec(ctx, ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}, rr, rr.Flush); err != nil {
		t.Fatal(err)
	}
	want := lifecycleCause{trigger: TriggerConnection, source: SourceCLI}
	if got := eventsOf(events, "os-1", LifecycleResuming); len(got) != 1 || written(got[0]) != want || got[0].ActorSubject != "id-a" {
		t.Fatalf("RESUMING = %+v, want one %+v by id-a", got, want)
	}
}

// A native SSH login's wake is CONNECTION through SSH, and the key's owner's,
// as is the READY that completes it: the gateway's resolve verb runs it as
// the key's owner (core.MethodSSH, agentsession's keyOwner). A web shell's
// start, as its ticket's subject (core.MethodShell), has no source.
func TestALoginsWakeIsAConnectionThroughSSH(t *testing.T) {
	for _, tc := range []struct {
		name, method, source string
	}{
		{"a native SSH login", core.MethodSSH, SourceSSH},
		{"a web shell's start", core.MethodShell, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, sbx := newSSHFixture(t, "Paused", "900")
			events := &spyLifecycleStore{}
			f.svc.Lifecycle = events
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: tc.method})
			if target, err := f.svc.ResolveSSH(ctx, "", sbx, true); err != nil || target.Resuming {
				t.Fatalf("ResolveSSH = %+v, %v; want the sandbox resumed and reached", target, err)
			}
			want := lifecycleCause{trigger: TriggerConnection, source: tc.source}
			for _, lifecycleType := range []string{LifecycleResuming, LifecycleReady} {
				if got := eventsOf(events, sbx, lifecycleType); len(got) != 1 || written(got[0]) != want || got[0].ActorSubject != "id-a" {
					t.Errorf("%s events = %+v, want one %+v by id-a", lifecycleType, got, want)
				}
			}
		})
	}
}

// A URL wake is CONNECTION with no source and no caller: a public URL request
// comes through none of Render's sources.
func TestAURLWakeIsAConnectionWithNoSource(t *testing.T) {
	f := newPortWakeFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	if _, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); target.Status != string(StatusResuming) {
		t.Fatalf("wake = %+v, want resuming", target)
	}
	if got := eventsOf(events, portsSbx, LifecycleResuming); len(got) != 1 || written(got[0]) != urlWakeCause || got[0].ActorSubject != "" {
		t.Fatalf("RESUMING = %+v, want one CONNECTION with no source or caller", got)
	}
}

// A sandbox a group delete ends is SYSTEM's, though a request deleted the
// group: no caller asked for that sandbox's end.
func TestAGroupDeletesTerminateIsTheSystems(t *testing.T) {
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	box := f.os.box("os-1")
	f.svc.endTerminated(via(core.TransportREST, "render-cli/2.46.0"), "tea-a", f.os.view("os-1", &box))
	if got := eventsOf(events, "os-1", LifecycleTerminated); len(got) != 1 || written(got[0]) != systemCause || got[0].ActorSubject != "" {
		t.Fatalf("TERMINATED = %+v, want one SYSTEM with no source or caller", got)
	}
}

// A request bex does not class among Render's sources (here, none at all)
// makes a SYSTEM transition, unattributed, as it was before the split.
func TestATransitionWithNoSourceIsTheSystems(t *testing.T) {
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	if err := f.svc.Suspend(callerCtx(), "os-1"); err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(events, "os-1", LifecycleSuspending); len(got) != 1 || written(got[0]) != systemCause || got[0].ActorSubject != "" {
		t.Fatalf("SUSPENDING = %+v, want one SYSTEM with no source or caller", got)
	}
}

// An event a replica wrote before w8-routine/m992, with its surface as its
// trigger and no source column, reads as MANUAL through that surface on
// every lifecycle type, on the timeline and in Sandbox.trigger, against the
// control plane's Postgres. Every other stored pair reads as written.
func TestALegacySurfaceTriggerReadsAsManualPG(t *testing.T) {
	st := openGroupsPG(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	tenant, err := st.CreateWorkspace(ctx, fmt.Sprintf("sbcause-%d", stamp), store.PlanHobby, fmt.Sprintf("sbcause-owner-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	svc := &Service{Lifecycle: st}
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	types := []string{LifecycleCreated, LifecycleReady, LifecycleSuspending, LifecycleSuspended, LifecycleResuming, LifecycleTerminated, LifecycleErrored}

	for i, surface := range legacySurfaceTriggers {
		box := Sandbox{ID: fmt.Sprintf("sbx-legacy%010d", i)}
		for j, lifecycleType := range types {
			// The insert of the code before this change, which had no source.
			if _, err := st.Pool.Exec(ctx, `
				INSERT INTO sandbox_lifecycle_events (id, workspace_id, sandbox_id, lifecycle_type, trigger, user_email, at)
				VALUES ($1, $2, $3, $4, $5, '', $6)`,
				fmt.Sprintf("evt-%s-%d", box.ID, j), tenant.ID, box.ID, lifecycleType, surface, at.Add(time.Duration(j)*time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		events, err := svc.lifecycleEvents(ctx, tenant.ID, box, nil)
		if err != nil || len(events) != len(types) {
			t.Fatalf("%s: lifecycle events = %+v, %v", surface, events, err)
		}
		for _, e := range events {
			if e.Trigger != TriggerManual || e.Source != surface {
				t.Errorf("a stored %s %s reads %s through %q, want MANUAL through %s", surface, e.LifecycleType, e.Trigger, e.Source, surface)
			}
		}
		boxes, err := svc.withDetails(ctx, tenant.ID, []Sandbox{box})
		if err != nil || boxes[0].details.trigger != surface {
			t.Errorf("%s: Sandbox.trigger = %q, %v; want the surface that started it", surface, boxes[0].details.trigger, err)
		}
	}

	for i, cause := range []lifecycleCause{
		{trigger: TriggerManual, source: SourceCLI},
		{trigger: TriggerConnection, source: SourceSDK},
		{trigger: TriggerConnection},
		{trigger: TriggerIdleTimeout},
		{trigger: TriggerSystem},
	} {
		box := Sandbox{ID: fmt.Sprintf("sbx-current%09d", i)}
		if err := st.RecordSandboxLifecycleEvent(ctx, store.SandboxLifecycleEvent{
			ID: "evt-" + box.ID, WorkspaceID: tenant.ID, SandboxID: box.ID, LifecycleType: LifecycleCreated,
			Trigger: cause.trigger, Source: cause.source, At: at,
		}); err != nil {
			t.Fatal(err)
		}
		events, err := svc.lifecycleEvents(ctx, tenant.ID, box, nil)
		if err != nil || len(events) != 1 || (lifecycleCause{events[0].Trigger, events[0].Source}) != cause {
			t.Errorf("a stored %+v reads %+v, %v", cause, events, err)
		}
		boxes, err := svc.withDetails(ctx, tenant.ID, []Sandbox{box})
		if want := cmp.Or(cause.source, cause.trigger); err != nil || boxes[0].details.trigger != want {
			t.Errorf("a create stored as %+v: Sandbox.trigger = %q, %v; want %q", cause, boxes[0].details.trigger, err, want)
		}
	}
}
