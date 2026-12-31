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
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

// w6/536: OpenSandbox answers a create up to a second after its sandbox runs,
// and a create no replica waits for settles at a sweep. A read by id shows the
// sandbox running meanwhile, so it can be suspended, end or fail first.

// startsUnanswered lets a held create's sandbox run, and reads it running by id,
// before OpenSandbox answers the create.
func (f *readFixture) startsUnanswered(t *testing.T, id string) (ran time.Time) {
	t.Helper()
	f.list(t, id)
	f.pass(1200 * time.Millisecond)
	ran = f.moves(id, "Running")
	f.pass(100 * time.Millisecond)
	if code, got, body := f.getSandbox(t, "id-a", id); code != http.StatusOK || got.Status != StatusRunning {
		t.Fatalf("GET before the create is answered = %d %s, want running", code, body)
	}
	return ran
}

// moves puts a sandbox in a state now, as the controller does: dated in whole
// seconds.
func (f *readFixture) moves(id, state string) time.Time {
	at := f.now.Truncate(time.Second)
	f.os.set(f.os.idOf(id), func(b *fakeBox) { b.state, b.next, b.transitioned = state, "", &at })
	return at
}

// suspends suspends a running sandbox, which takes it a second.
func (f *readFixture) suspends(t *testing.T, sb Sandbox) {
	t.Helper()
	f.suspend(t, sb)
	f.pass(time.Second)
	f.moves(sb.ID, "Paused")
}

func (f *readFixture) sweeps() {
	(&IdleSuspender{Service: f.svc, Tenants: f.meter}).Sweep(context.Background())
}

// timeline is a sandbox's lifecycle events, oldest first, and when it was
// first ready.
func (f *readFixture) timeline(t *testing.T, id string) (events []string, ready time.Time) {
	t.Helper()
	stored, err := f.st.SandboxLifecycleEvents(context.Background(), f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range slices.Backward(stored) {
		events = append(events, e.LifecycleType)
		if e.LifecycleType == LifecycleReady && ready.IsZero() {
			ready = e.At
		}
	}
	return events, ready
}

// createSettlements are the ways the create of a sandbox that has run settles.
// The sweep's create stays unanswered until the test runs it.
var createSettlements = map[string]func(*readFixture){
	"the create's answer": func(f *readFixture) { f.run() },
	"the list after a lost answer": func(f *readFixture) {
		f.os.mu.Lock()
		f.os.createLost = true
		f.os.mu.Unlock()
		f.run()
	},
	"a sweep": (*readFixture).sweeps,
}

// A sandbox suspended before its create settles stays suspended past the
// create's deadline, holds no slot, and resumes; its timeline reads in order.
func TestASandboxSuspendedBeforeItsCreateSettlesIsKept(t *testing.T) {
	for how, settle := range createSettlements {
		for _, state := range []string{"Pausing", "Paused"} {
			t.Run(fmt.Sprintf("%s, %s", how, state), func(t *testing.T) {
				f := newReadFixture(t)
				g := f.setLimit(t, f.createGroup(t, "suspended"), 1)
				f.hold(t, 0, "")
				_, sb, _, _ := f.createBody(t, g.ID, "")
				f.startsUnanswered(t, sb.ID)
				f.suspend(t, sb)
				f.moves(sb.ID, "Pausing")
				paused := func() { f.pass(time.Second); f.moves(sb.ID, "Paused") }
				if state == "Paused" {
					paused()
				}

				settle(f)
				if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.TerminatedAt != nil || r.Errored {
					t.Errorf("record = %+v, want its create settled and it live", r)
				}
				if m := f.member(t, sb.ID); m.GroupID != g.ID || m.LeaseUntil != nil {
					t.Errorf("binding = %+v, want it in %s with no slot held", m, g.ID)
				}

				if state == "Pausing" {
					paused()
				}
				f.pass(createLease)
				f.sweeps()
				if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusSuspended {
					t.Fatalf("GET past the create's deadline = %d %s, want it still suspended", code, body)
				}
				if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); code/100 != 2 {
					t.Fatalf("resume = %d %s", code, body)
				}
				f.pass(time.Second)
				f.moves(sb.ID, "Running")
				f.sweeps()
				f.run()
				if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusRunning {
					t.Errorf("GET once it resumed = %d %s, want running", code, body)
				}
				want := []string{LifecycleCreated, LifecycleReady, LifecycleSuspending, LifecycleSuspended, LifecycleResuming, LifecycleReady}
				if got, _ := f.timeline(t, sb.ID); !slices.Equal(got, want) {
					t.Errorf("timeline = %v, want %v", got, want)
				}
			})
		}
	}
}

// A group at its limit takes a new sandbox once its own reads suspended, also
// when the suspend came before the create settled: the settle gives the
// suspended sandbox no place back.
func TestAGroupTakesASandboxOnceItsOwnReadsSuspended(t *testing.T) {
	for how, settle := range createSettlements {
		t.Run(how, func(t *testing.T) {
			f := newReadFixture(t)
			g := f.setLimit(t, f.createGroup(t, "one"), 1)
			f.hold(t, 0, "")
			_, sb, _, _ := f.createBody(t, g.ID, "")
			f.startsUnanswered(t, sb.ID)
			f.suspend(t, sb)
			f.moves(sb.ID, "Pausing")
			settle(f)
			if code, body := f.create(t, g.ID); code != http.StatusTooManyRequests {
				t.Errorf("create while it is suspending = %d %s, want 429", code, body)
			}

			f.pass(time.Second)
			f.moves(sb.ID, "Paused")
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusSuspended {
				t.Fatalf("GET = %d %s, want it suspended", code, body)
			}
			if code, body := f.create(t, g.ID); code != http.StatusCreated {
				t.Errorf("create once it reads suspended = %d %s, want 201", code, body)
			}
			if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusTooManyRequests {
				t.Errorf("resume into the full group = %d %s, want 429", code, body)
			}
			f.run()
		})
	}
}

// A suspend that finishes after OpenSandbox answered that the sandbox runs, and
// before bex settles the create from that answer, leaves the sandbox suspended:
// the settle charges it for nothing more (w6/535), takes its slot back for no
// time and does not hide the suspension's completion.
func TestASuspendJustBeforeTheCreateSettlesStands(t *testing.T) {
	for how, settle := range map[string]func(f *readFixture, suspend func()){
		"the create's answer": func(f *readFixture, suspend func()) { f.during.created = suspend; f.run() },
		"a sweep's list":      func(f *readFixture, suspend func()) { f.during.answered = suspend; f.sweeps(); f.run() },
	} {
		t.Run(how, func(t *testing.T) {
			f := newReadFixture(t)
			g := f.setLimit(t, f.createGroup(t, "raced"), 1)
			f.hold(t, 0, "")
			_, sb, _, _ := f.createBody(t, g.ID, "")
			ran := f.startsUnanswered(t, sb.ID)
			f.pass(200 * time.Millisecond)
			var stopped metered
			settle(f, func() {
				f.suspends(t, sb)
				stopped = f.metered(t, sb.ID)
				f.pass(50 * time.Millisecond)
			})
			f.want(t, "after the settle", sb.ID, stopped)
			// It ran 200 ms from the read that first saw it, and the suspend's writes.
			if stopped.open || stopped.charged < 200*time.Millisecond || stopped.charged > 250*time.Millisecond {
				t.Errorf("meter once it was suspended = %+v, want the 200 ms it ran and no interval open", stopped)
			}
			if r := f.record(t, sb.ID); r.CreatingUntil != nil || r.TerminatedAt != nil {
				t.Errorf("record = %+v, want its create settled and it live", r)
			}
			if m := f.member(t, sb.ID); m.LeaseUntil != nil {
				t.Errorf("binding = %+v, want no slot held", m)
			}
			f.pass(MeterInterval)
			f.poll()
			f.want(t, "after the next poll", sb.ID, stopped)
			f.sweeps()
			want := []string{LifecycleCreated, LifecycleReady, LifecycleSuspending, LifecycleSuspended}
			if got, ready := f.timeline(t, sb.ID); !slices.Equal(got, want) || !ready.Equal(ran) {
				t.Errorf("timeline = %v, ready at %s, want %v, ready at %s", got, ready, want, ran)
			}
		})
	}
}

// A sandbox that ends or fails before its create settles stays so: nothing
// brings it back, and it is charged up to its end.
func TestASandboxThatStopsBeforeItsCreateSettlesStaysStopped(t *testing.T) {
	stops := map[string]struct {
		stop     func(*readFixture, *testing.T, Sandbox)
		status   Status
		timeline []string
	}{
		"terminated": {
			func(f *readFixture, t *testing.T, sb Sandbox) { f.terminate(t, sb.ID) },
			StatusTerminated, []string{LifecycleCreated, LifecycleTerminated},
		},
		"suspended, then terminated": {
			func(f *readFixture, t *testing.T, sb Sandbox) {
				f.suspends(t, sb)
				f.terminate(t, sb.ID)
			},
			StatusTerminated, []string{LifecycleCreated, LifecycleSuspending, LifecycleSuspended, LifecycleTerminated},
		},
		"crashed": {
			func(f *readFixture, t *testing.T, sb Sandbox) { f.moves(sb.ID, "Failed"); f.poll() },
			StatusErrored, []string{LifecycleCreated, LifecycleErrored},
		},
	}
	for what, tc := range stops {
		for how, settle := range createSettlements {
			t.Run(what+", "+how, func(t *testing.T) {
				f := newReadFixture(t)
				g := f.setLimit(t, f.createGroup(t, "stopped"), 1)
				f.hold(t, 0, "")
				_, sb, _, _ := f.createBody(t, g.ID, "")
				f.startsUnanswered(t, sb.ID)
				f.pass(200 * time.Millisecond)
				tc.stop(f, t, sb)
				charged := f.metered(t, sb.ID).charged
				if charged > 250*time.Millisecond {
					t.Errorf("charged %s once it stopped, want the 200 ms it ran since it was first read", charged)
				}

				settle(f)
				f.pass(createLease)
				f.sweeps()
				f.poll()
				f.run()
				if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != tc.status {
					t.Errorf("GET = %d %s, want %s", code, body, tc.status)
				}
				if f.os.idOf(sb.ID) != "" {
					t.Error("OpenSandbox still holds it")
				}
				if got := f.metered(t, sb.ID); got.charged != charged || got.open {
					t.Errorf("meter = %+v, want it charged %s and no interval open", got, charged)
				}
				if got, _ := f.timeline(t, sb.ID); !slices.Equal(got, tc.timeline) {
					t.Errorf("timeline = %v, want %v", got, tc.timeline)
				}
				if m := f.member(t, sb.ID); m.GroupID != "" {
					t.Errorf("binding = %+v, want its slot given back", m)
				}
			})
		}
	}
}

// An agent session's create answers its sandbox running once more after it
// ended meanwhile: that charges it for nothing.
func TestAnAgentCreatesAnswerDoesNotReopenAStoppedSandbox(t *testing.T) {
	f := newReadFixture(t)
	var stopped metered
	f.during.created = func() {
		f.poll()
		f.pass(9 * time.Second)
		f.end("os-new-1")
		stopped = f.metered(t, "os-new-1")
	}
	if _, err := f.svc.createResolved(context.Background(), f.ws, "node", f.svc.Templates["node"], DefaultPlan, 0,
		&NetworkPolicy{Default: NetworkPolicyDenyAll}, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if want := (metered{phase: "terminated", charged: 10*time.Second + verbTime}); stopped != want {
		t.Fatalf("meter once it ended = %+v, want %+v", stopped, want)
	}
	f.want(t, "after the create", "os-new-1", stopped)
	f.pass(MeterInterval)
	f.poll()
	f.want(t, "after the next poll", "os-new-1", stopped)
}

// A create whose image takes a minute to pull is charged from its start,
// whether or not the meter saw it being created.
func TestASlowPullIsNotCharged(t *testing.T) {
	for _, polled := range []bool{false, true} {
		t.Run(fmt.Sprintf("polled=%v", polled), func(t *testing.T) {
			f := newReadFixture(t)
			f.hold(t, 0, "")
			_, sb, _, _ := f.createBody(t, "", "")
			f.list(t, sb.ID)
			if polled {
				f.poll()
			}
			f.pass(time.Minute)
			f.run()
			f.want(t, "once it runs", sb.ID, metered{phase: "running", open: true})
			f.pass(10 * time.Second)
			f.poll()
			f.want(t, "10 s later", sb.ID, metered{phase: "running", charged: 10 * time.Second, open: true})
		})
	}
}
