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
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A request to a suspended sandbox's public URL wakes it, as Render does since
// 2026-12-23 (w8-routine/m990): "A request to a suspended sandbox's public URL
// automatically resumes the sandbox."

// newPortWakeFixture is the idle fixture's workspace with one suspended
// sandbox, idle timeout 300 s, whose port 8080 is exposed.
func newPortWakeFixture(t *testing.T) *idleFixture {
	t.Helper()
	f := newIdleFixture(t)
	f.os.add("os-1", "Paused", f.now.Add(-time.Hour), "300", map[string]string{metadataPublicID: portsSbx})
	ports := newExposedSet()
	ports.ports[portKey(portsSbx, 8080)] = "tea-a"
	f.svc.ExposedPorts = ports
	f.svc.Keys = &byIDKeys{keys: map[string]string{"tea-a": "key-a"}}
	f.svc.Pods = podReader(t)
	return f
}

func (f *idleFixture) resumeCalls() int {
	n := 0
	for _, call := range f.os.lifecycleCalls() {
		if strings.HasPrefix(call, "resume ") {
			n++
		}
	}
	return n
}

// The first request's resolve resumes the sandbox through wake-on-exec's path
// and answers it resuming, with no address, so the edge holds the request. The
// wake restarts the idle window once, as every resume does, and spends the
// sweeper's claim; the sandbox then runs and serves.
func TestPortWakeResumesASuspendedSandbox(t *testing.T) {
	f := newPortWakeFixture(t)
	code, target := wakeOverHTTP(t, f.svc, portsSbx, 8080)
	if code != http.StatusOK || target.Status != string(StatusResuming) || target.Serves() || target.PodIP != "" {
		t.Fatalf("wake = %d %+v, want resuming with no address", code, target)
	}
	if got := f.os.lifecycleCalls(); len(got) != 1 || got[0] != "resume os-1" {
		t.Fatalf("lifecycle calls = %v, want one resume", got)
	}
	if n := f.activity.touchCount("os-1"); n != 1 {
		t.Fatalf("the wake touched activity %d times, want once", n)
	}
	if got := f.activity.lastActivity("os-1"); !got.Equal(f.now) {
		t.Fatalf("last activity = %v, want the wake's %v", got, f.now)
	}
	if stamp := metadataTime(f.os.box("os-1").metadata[metadataResumedAt]); stamp == nil || !stamp.Equal(f.now.Truncate(time.Second)) {
		t.Fatalf("resumed-at = %v, want the wake", stamp)
	}
	if got := f.phases(portsSbx); len(got) == 0 || got[len(got)-1] != "resuming" {
		t.Fatalf("meter phases = %v, want the resume metered", got)
	}
	// The resume settles: the next re-ask, past the spacing, reads it running
	// and resumes nothing more.
	f.os.set("os-1", func(b *fakeBox) { b.state, b.next = "Running", "" })
	f.now = f.now.Add(resumeRetryInterval)
	if _, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); target.Status != string(StatusRunning) {
		t.Fatalf("after the resume = %+v, want running", target)
	}
	if n := f.resumeCalls(); n != 1 {
		t.Fatalf("%d resumes, want 1", n)
	}
	if n := f.activity.touchCount("os-1"); n != 1 {
		t.Fatalf("a resolve of the running sandbox touched activity (%d touches)", n)
	}
	// The wake restarted the idle window: the sweeper does not take the
	// sandbox back on its next pass.
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("the sweeper suspended %d sandbox(es) just woken by a URL request", n)
	}
}

// A resolve without the wake, the edge's watch of open connections, resumes
// nothing: a sandbox that suspends under an open WebSocket stays suspended.
func TestPortResolveWithoutWakeLeavesASuspendedSandbox(t *testing.T) {
	f := newPortWakeFixture(t)
	if code, target := resolveOverHTTP(t, f.svc, portsSbx, 8080); code != http.StatusOK || target.Status != string(StatusSuspended) {
		t.Fatalf("resolve = %d %+v, want suspended", code, target)
	}
	if got := f.os.writeOrder(); len(got) != 0 {
		t.Fatalf("a resolve without the wake wrote to OpenSandbox: %v", got)
	}
	if n := f.activity.touchCount("os-1"); n != 0 {
		t.Fatalf("a resolve without the wake touched activity %d times", n)
	}
}

// The edge re-asks a port every 2 s on each replica, and OpenSandbox may still
// read a resumed sandbox paused. Concurrent resolves share one wake, and a
// re-ask inside resumeRetryInterval issues none, on this replica (the attempt
// it remembers) and on another (the resume stamp). Past the spacing, a sandbox
// still paused gets one more, as wake-on-exec retries.
func TestPortWakeIsSpaced(t *testing.T) {
	f := newPortWakeFixture(t)
	f.os.set("os-1", func(b *fakeBox) { b.lag = true })
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); target.Status != string(StatusResuming) {
				t.Errorf("concurrent wake = %+v, want resuming", target)
			}
		})
	}
	wg.Wait()
	if n := f.resumeCalls(); n != 1 {
		t.Fatalf("8 concurrent resolves issued %d resumes, want 1", n)
	}

	f.now = f.now.Add(resumeRetryInterval - time.Second)
	if _, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); target.Status != string(StatusResuming) {
		t.Fatalf("re-ask inside the spacing = %+v, want resuming", target)
	}
	// Another replica remembers no attempt; the stamp spaces it.
	replica := &Service{Base: f.svc.Base, Client: f.svc.Client, Meter: f.svc.Meter, Activity: f.activity,
		ExposedPorts: f.svc.ExposedPorts, Keys: f.svc.Keys, Pods: f.svc.Pods}
	if _, target := wakeOverHTTP(t, replica, portsSbx, 8080); target.Status != string(StatusResuming) {
		t.Fatalf("another replica's re-ask = %+v, want resuming", target)
	}
	if n := f.resumeCalls(); n != 1 {
		t.Fatalf("re-asks inside the spacing issued %d resumes, want 1", n)
	}
	if n := f.activity.touchCount("os-1"); n != 1 {
		t.Fatalf("re-asks inside the spacing touched activity (%d touches)", n)
	}

	f.now = f.now.Add(time.Second)
	if _, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); target.Status != string(StatusResuming) {
		t.Fatalf("re-ask past the spacing = %+v, want resuming", target)
	}
	if n := f.resumeCalls(); n != 2 {
		t.Fatalf("a sandbox still paused past the spacing got %d resumes, want 2", n)
	}
}

// A visitor who hangs up does not stop the wake halfway: the resolve answers
// waking at once, and the wake, on a context of its own, still lands its
// resume and its touch.
func TestPortWakeOutlivesTheRequest(t *testing.T) {
	f := newPortWakeFixture(t)
	raw, err := f.svc.resolveSandbox(context.Background(), "key-a", portsSbx)
	if err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if !f.svc.wakeForPort(gone, "key-a", "tea-a", raw) {
		t.Fatal("a wake whose request is gone reported the sandbox not waking")
	}
	deadline := time.Now().Add(5 * time.Second)
	for (f.resumeCalls() < 1 || f.activity.touchCount("os-1") < 1) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n, touches := f.resumeCalls(), f.activity.touchCount("os-1"); n != 1 || touches != 1 {
		t.Fatalf("%d resumes and %d touches after the visitor left, want 1 and 1", n, touches)
	}
}

// A resume the billing gate refuses wakes nothing: the resolve answers the
// sandbox suspended, so the edge answers 503 at once, and the refusal is
// tried, and logged, once per spacing window, not on each of the edge's
// re-asks.
func TestPortWakeRefusedByBillingAnswersSuspended(t *testing.T) {
	f := newPortWakeFixture(t)
	gate := &sandboxRejectingPaymentGate{}
	f.svc.Base.Payment = gate
	for range 3 {
		if code, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); code != http.StatusOK || target.Status != string(StatusSuspended) {
			t.Fatalf("refused wake = %d %+v, want suspended", code, target)
		}
	}
	if len(gate.calls) != 1 {
		t.Fatalf("the billing gate was asked %d times inside one spacing window, want once", len(gate.calls))
	}
	if got := f.os.writeOrder(); len(got) != 0 {
		t.Fatalf("a refused wake wrote to OpenSandbox: %v", got)
	}
	if n := f.activity.touchCount("os-1"); n != 0 {
		t.Fatalf("a refused wake touched activity %d times", n)
	}
	f.now = f.now.Add(resumeRetryInterval)
	_, _ = wakeOverHTTP(t, f.svc, portsSbx, 8080)
	if len(gate.calls) != 2 {
		t.Fatalf("past the spacing the gate was asked %d times in all, want 2", len(gate.calls))
	}
}

// A held port, a port that is not exposed and an agent session's sandbox
// answer as before a wake was asked, and nothing is resumed or touched.
func TestPortWakeLeavesHeldHiddenAndAgentPortsAlone(t *testing.T) {
	f := newPortWakeFixture(t)
	f.os.add("os-agent", "Paused", f.now.Add(-time.Hour), "", map[string]string{metadataPublicID: portsAgent, metadataAgentSession: "ags-1"})
	ports := f.svc.ExposedPorts.(*exposedSet)
	ports.ports[portKey(portsAgent, 8080)] = "tea-a"

	if code, _ := wakeOverHTTP(t, f.svc, portsSbx, 3000); code != http.StatusNotFound {
		t.Fatalf("an unexposed port answered %d, want 404", code)
	}
	if code, _ := wakeOverHTTP(t, f.svc, portsAgent, 8080); code != http.StatusNotFound {
		t.Fatalf("an agent session's port answered %d, want 404", code)
	}
	ports.hold(portsSbx)
	if code, target := wakeOverHTTP(t, f.svc, portsSbx, 8080); code != http.StatusOK || !target.Held || target.Status != "" {
		t.Fatalf("a held port = %d %+v, want held", code, target)
	}
	if got := f.os.writeOrder(); len(got) != 0 {
		t.Fatalf("a wake of a held, hidden or agent port wrote to OpenSandbox: %v", got)
	}
	if n := f.activity.touchCount("os-1") + f.activity.touchCount("os-agent"); n != 0 {
		t.Fatalf("a wake of a held, hidden or agent port touched activity %d times", n)
	}
}

// The verb reads the wake only as "1": any other value is a resolve without
// it.
func TestPortWakeParamIsExact(t *testing.T) {
	f := newPortWakeFixture(t)
	for _, v := range []string{"0", "true", ""} {
		code, target := askOverHTTP(t, f.svc, sandboxhost.ResolvePath(portsSbx, 8080)+"?"+sandboxhost.WakeParam+"="+v)
		if code != http.StatusOK || target.Status != string(StatusSuspended) {
			t.Fatalf("wake=%q = %d %+v, want suspended", v, code, target)
		}
	}
	if n := f.resumeCalls(); n != 0 {
		t.Fatalf("%d resumes from a wake parameter that is not 1", n)
	}
}

// The edge holds a request by the statuses it reads off the resolve's answer,
// which are the sandbox's Render statuses.
func TestEdgeStatusesAreTheSandboxStatuses(t *testing.T) {
	for edge, status := range map[string]Status{
		sandboxhost.StatusRunning: StatusRunning, sandboxhost.StatusSuspending: StatusSuspending,
		sandboxhost.StatusSuspended: StatusSuspended, sandboxhost.StatusResuming: StatusResuming,
	} {
		if edge != string(status) {
			t.Errorf("the edge reads %q where the sandbox reports %q", edge, status)
		}
	}
}

// The edge's hold is the resume wait an exec over GraphQL or MCP allows, and
// the MCP expose tool names it.
func TestPortWakeHoldIsTheExecResumeWait(t *testing.T) {
	if sandboxhost.WakeHold != defaultResumeWait {
		t.Fatalf("the edge holds a woken request %v, an exec waits %v for a resume", sandboxhost.WakeHold, defaultResumeWait)
	}
}

// newPortWakePGFixture is the group fixture with the control plane's Postgres
// behind the activity record, the lifecycle events and the exposed ports, as
// every bex-api replica's resolve and idle sweeper read them.
func newPortWakePGFixture(t *testing.T) *groupFixture {
	t.Helper()
	f := newGroupFixture(t)
	f.svc.Activity = f.st
	f.svc.Lifecycle = f.st
	f.svc.ExposedPorts = f.st
	f.svc.Keys = &byIDKeys{keys: map[string]string{f.ws: "key-a"}}
	f.svc.Pods = podReader(t)
	return f
}

// exposedSandbox creates a sandbox in groupID ("" = the default), at the
// fixture's clock, with port 8080 exposed.
func (f *groupFixture) exposedSandbox(t *testing.T, groupID string) Sandbox {
	t.Helper()
	sb := f.mustCreate(t, groupID)
	f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.created = f.now })
	if _, exceeded, err := f.st.ExposeSandboxPort(context.Background(), f.ws, sb.ID, 8080, MaxExposedPorts); err != nil || exceeded {
		t.Fatalf("expose = %v, %v", exceeded, err)
	}
	return sb
}

// activityRow is the sandbox's row in sandbox_activity: its last activity and
// the idle sweeper's suspend claim.
func (f *groupFixture) activityRow(t *testing.T, substrateID string) (last time.Time, claimed *time.Time) {
	t.Helper()
	if err := f.st.Pool.QueryRow(context.Background(), `
		SELECT last_activity_at, suspend_claimed_at FROM sandbox_activity
		WHERE workspace_id = $1 AND sandbox_id = $2`, f.ws, substrateID).Scan(&last, &claimed); err != nil {
		t.Fatal(err)
	}
	return last, claimed
}

// resumingEvents is the sandbox's RESUMING lifecycle events, as GraphQL's
// sandboxEvents answers them.
func (f *groupFixture) resumingEvents(t *testing.T, sandboxID string) []store.SandboxLifecycleEvent {
	t.Helper()
	all, err := f.st.SandboxLifecycleEvents(context.Background(), f.ws, sandboxID)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.SandboxLifecycleEvent
	for _, e := range all {
		if e.LifecycleType == LifecycleResuming {
			out = append(out, e)
		}
	}
	return out
}

// The wake against the control plane's Postgres. A sandbox the sweeper
// suspended for its idle timeout, and an hour later woken by a request to its
// URL, has its idle window restarted once, at the wake: the sweeper's next
// pass leaves it running, a request to it while it runs moves nothing, and the
// sweeper suspends it again one idle timeout after the wake.
func TestPortWakeRestartsTheIdleWindowOncePG(t *testing.T) {
	f := newPortWakePGFixture(t)
	const idle = defaultIdleTimeout * time.Second
	sb := f.exposedSandbox(t, "")
	osID := f.os.idOf(sb.ID)
	f.now = f.now.Add(idle + time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("the sweeper suspended %d sandboxes past the idle timeout, want 1", n)
	}
	f.os.set(osID, func(b *fakeBox) { b.state, b.next = "Paused", "" })
	if _, claimed := f.activityRow(t, osID); claimed == nil {
		t.Fatal("the idle suspend left no sweeper's claim")
	}

	f.now = f.now.Add(time.Hour)
	wake := f.now
	if code, target := wakeOverHTTP(t, f.svc, sb.ID, 8080); code != http.StatusOK || target.Status != string(StatusResuming) {
		t.Fatalf("wake = %d %+v, want resuming", code, target)
	}
	if last, claimed := f.activityRow(t, osID); !last.Equal(wake) || claimed != nil {
		t.Fatalf("after the wake, last activity = %v and claim = %v, want the wake's %v and none", last, claimed, wake)
	}
	// A public URL request comes through none of Render's sources.
	if got := f.resumingEvents(t, sb.ID); len(got) != 1 || written(got[0]) != urlWakeCause || got[0].ActorSubject != "" || !got[0].At.Equal(wake) {
		t.Fatalf("RESUMING events = %+v, want one at the wake, CONNECTION with no source and no caller", got)
	}
	f.os.set(osID, func(b *fakeBox) { b.state, b.next = "Running", "" })

	f.now = wake.Add(IdleSweepInterval)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("the sweeper's next pass suspended %d sandbox(es) a URL request just woke", n)
	}
	if code, target := wakeOverHTTP(t, f.svc, sb.ID, 8080); code != http.StatusOK || target.Status != string(StatusRunning) {
		t.Fatalf("a request to the woken sandbox = %d %+v, want running", code, target)
	}
	if last, _ := f.activityRow(t, osID); !last.Equal(wake) {
		t.Fatalf("a request to the running sandbox moved its last activity to %v, want the wake's %v", last, wake)
	}
	f.now = wake.Add(idle - time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("the sweeper suspended %d sandbox(es) before an idle timeout had passed since the wake", n)
	}
	f.now = wake.Add(idle + time.Second)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("the sweeper suspended %d sandboxes one idle timeout after the wake, want 1", n)
	}
	if got := f.resumeCalls(); got != 1 {
		t.Fatalf("%d resumes, want the wake's one", got)
	}
}

// A request to a suspended sandbox's URL and an exec on it, at once, against
// the real group store. Both resumes reach OpenSandbox before either is
// answered; it accepts one, and bex reads the other's 409 as another request
// resuming it. The group, one sandbox short of its limit, admits both: the
// woken sandbox takes one slot, so the second waker does not count it against
// the limit again. Both callers get through, and the events show one resume.
func TestPortWakeAndExecAtOnceResumeOncePG(t *testing.T) {
	f := newPortWakePGFixture(t)
	g := f.createGroup(t, "racing")
	f.setLimit(t, g, 2)
	asleep := f.exposedSandbox(t, g.ID)
	f.suspend(t, asleep)
	f.mustCreate(t, g.ID) // one of the two slots

	arrived, release := f.os.holdResumes()
	defer release()
	waitArrival := func(who string) {
		t.Helper()
		select {
		case <-arrived:
		case <-time.After(10 * time.Second):
			release()
			t.Fatalf("the %s's resume never reached OpenSandbox", who)
		}
	}
	var wg sync.WaitGroup
	var wakeCode, execCode int
	var wakeTarget sandboxhost.Target
	var execBody string
	wg.Go(func() { wakeCode, wakeTarget = wakeOverHTTP(t, f.svc, asleep.ID, 8080) })
	waitArrival("URL request")
	wg.Go(func() {
		execCode, execBody = f.do(t, http.MethodPost, "/v1/sandboxes/"+asleep.ID+"/exec?ownerId="+f.ws, `{"command":"true"}`)
	})
	waitArrival("exec")
	release()
	wg.Wait()

	if wakeCode != http.StatusOK || wakeTarget.Status != string(StatusResuming) {
		t.Fatalf("the URL request's resolve = %d %+v, want resuming", wakeCode, wakeTarget)
	}
	if execCode != http.StatusOK || !strings.Contains(execBody, "marker") {
		t.Fatalf("the exec = %d %s, want it run", execCode, execBody)
	}
	f.os.mu.Lock()
	accepted := f.os.resumesAccepted
	f.os.mu.Unlock()
	if accepted != 1 {
		t.Fatalf("OpenSandbox accepted %d resumes, want 1", accepted)
	}
	if got := f.resumingEvents(t, asleep.ID); len(got) != 1 {
		t.Fatalf("RESUMING events = %+v, want one", got)
	}
}
