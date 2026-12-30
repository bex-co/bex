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
	"io"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// w6/520: what OpenSandbox answers is a little old by the time bex meters it.
// What a verb did meanwhile stands: a sandbox is charged neither for time after
// it stopped nor for time before it ran, and no time it ran is lost.

// duringRead runs asked before OpenSandbox gets bex's next read, and answered
// once it has answered it and before bex sees the answer; created is answered
// for the next create. What changes a sandbox takes OpenSandbox verbTime, so a
// verb's sample is later than its lookup's.
type duringRead struct {
	http.RoundTripper
	pass                     func(time.Duration)
	asked, answered, created func()
}

const verbTime = 10 * time.Millisecond

func (d *duringRead) RoundTrip(r *http.Request) (*http.Response, error) {
	create := r.Method == http.MethodPost && r.URL.Path == "/sandboxes"
	var asked, answered func()
	switch {
	case r.Method == http.MethodGet:
		asked, answered = d.asked, d.answered
		d.asked, d.answered = nil, nil // the calls they make pass
	case !create: // a create goes on beside its request
		d.pass(verbTime)
	}
	if asked != nil {
		asked()
	}
	resp, err := d.RoundTripper.RoundTrip(r)
	if create {
		answered, d.created = d.created, nil
	}
	if err != nil || answered == nil {
		return resp, err
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	answered()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

// readFixture is the creating fixture, metering into the store, with a window
// into its reads of OpenSandbox.
type readFixture struct {
	*creatingFixture
	during *duringRead
}

func newReadFixture(t *testing.T) *readFixture {
	t.Helper()
	f := &readFixture{creatingFixture: newCreatingFixture(t)}
	f.during = &duringRead{RoundTripper: f.svc.Client.HTTP.Transport, pass: f.pass}
	f.svc.Client.HTTP.Transport = f.during
	f.svc.Meter.Client = f.svc.Client
	return f
}

func (f *readFixture) pass(d time.Duration) { f.now = f.now.Add(d) }

func (f *readFixture) poll() { f.svc.Meter.poll(context.Background()) }

// metered is a sandbox's meter: its phase, the time it is charged for, and
// whether a running interval is open.
type metered struct {
	phase   string
	charged time.Duration
	open    bool
}

func (f *readFixture) metered(t *testing.T, id string) metered {
	t.Helper()
	var m metered
	var seconds float64
	if err := f.st.Pool.QueryRow(context.Background(), `
		SELECT phase, (SELECT COALESCE(sum(quantity), 0) FROM usage_hourly u
		               WHERE u.workspace_id = s.workspace_id AND u.service_id = s.sandbox_id AND kind = 'sandbox_compute_seconds')::float8 / weight_milli,
		       EXISTS (SELECT 1 FROM sandbox_running_intervals i
		               WHERE i.workspace_id = s.workspace_id AND i.sandbox_id = s.sandbox_id AND ended_at IS NULL)
		FROM sandbox_meter_states s WHERE workspace_id = $1 AND sandbox_id = $2`, f.ws, id).Scan(&m.phase, &seconds, &m.open); err != nil {
		t.Fatal(err)
	}
	// The meter counts whole weighted units, a few milliseconds each.
	m.charged = time.Duration(math.Round(seconds*100)) * 10 * time.Millisecond
	return m
}

func (f *readFixture) want(t *testing.T, when, id string, want metered) {
	t.Helper()
	if got := f.metered(t, id); got != want {
		t.Errorf("%s: meter = %+v, want %+v", when, got, want)
	}
}

// A sandbox that stops while OpenSandbox's answer to a read is on its way is
// charged up to its stop and no further, whether the read is the meter's poll
// or a lookup by id.
func TestAReadThatFoundASandboxRunningDoesNotOutliveItsStop(t *testing.T) {
	reads := map[string]func(*readFixture, *testing.T, string){
		"poll":   func(f *readFixture, _ *testing.T, _ string) { f.poll() },
		"lookup": func(f *readFixture, t *testing.T, id string) { f.getSandbox(t, "id-a", id) },
	}
	stops := map[string]func(*readFixture, *testing.T, Sandbox){
		"terminated": func(f *readFixture, t *testing.T, sb Sandbox) { f.terminate(t, sb.ID) },
		"suspended":  func(f *readFixture, t *testing.T, sb Sandbox) { f.suspend(t, sb) },
	}
	for name, read := range reads {
		for phase, stop := range stops {
			t.Run(phase+" during a "+name, func(t *testing.T) {
				f := newReadFixture(t)
				sb := f.mustCreate(t, "")
				started := f.now
				f.pass(10 * time.Second)
				var stopped metered
				f.during.answered = func() {
					stop(f, t, sb)
					stopped = metered{phase: phase, charged: f.now.Sub(started)}
					f.want(t, "once it stopped", sb.ID, stopped)
					f.pass(50 * time.Millisecond)
				}
				read(f, t, sb.ID)
				f.want(t, "after the read", sb.ID, stopped)
				f.pass(MeterInterval)
				f.poll()
				f.want(t, "after the next poll", sb.ID, stopped)
			})
		}
	}
}

// What a list that takes OpenSandbox seconds to answer says of a sandbox that
// started, resumed or was looked up meanwhile.
func TestASlowListMetersWhatChangedMeanwhile(t *testing.T) {
	const answer = 5 * time.Second

	t.Run("created after the answer", func(t *testing.T) {
		f := newReadFixture(t)
		var sb Sandbox
		f.during.answered = func() {
			f.pass(time.Second)
			sb = f.mustCreate(t, "")
			f.pass(answer - time.Second)
		}
		f.poll()
		f.want(t, "after the poll that missed it", sb.ID, metered{phase: "running", open: true})
		f.pass(MeterInterval)
		f.poll()
		f.want(t, "after the next poll", sb.ID, metered{phase: "running", charged: answer - time.Second + MeterInterval, open: true})
	})

	// OpenSandbox dates the state it answers, so the time it took is not charged.
	t.Run("started before the answer", func(t *testing.T) {
		f := newReadFixture(t)
		f.addBox("os-slow", "Pending")
		f.poll()
		f.pass(MeterInterval)
		f.during.asked = func() {
			f.pass(3 * time.Second)
			started := f.now
			f.os.set("os-slow", func(b *fakeBox) { b.state, b.transitioned = "Running", &started })
			f.pass(answer - 3*time.Second)
		}
		f.poll()
		f.want(t, "after the poll that found it", "os-slow", metered{phase: "running", open: true})
		f.pass(MeterInterval)
		f.poll()
		f.want(t, "after the next poll", "os-slow", metered{phase: "running", charged: answer - 3*time.Second + MeterInterval, open: true})
	})

	retained := func(t *testing.T, f *readFixture) (open int) {
		t.Helper()
		if err := f.st.Pool.QueryRow(context.Background(), `SELECT count(*) FROM sandbox_storage_objects WHERE workspace_id = $1 AND ended_at IS NULL`, f.ws).Scan(&open); err != nil {
			t.Fatal(err)
		}
		return open
	}
	suspended := func(t *testing.T) (*readFixture, Sandbox) {
		t.Helper()
		f := newReadFixture(t)
		sb := f.mustCreate(t, "")
		f.pass(10 * time.Second)
		f.suspend(t, sb)
		f.pass(MeterInterval)
		return f, sb
	}

	t.Run("resumed after the answer", func(t *testing.T) {
		f, sb := suspended(t)
		ran := f.metered(t, sb.ID).charged
		f.during.answered = func() {
			f.pass(time.Second)
			if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusNoContent {
				t.Fatalf("resume = %d %s", code, body)
			}
			f.pass(answer - time.Second)
		}
		f.poll()
		f.want(t, "after the poll that found it suspended", sb.ID, metered{phase: "resuming", charged: ran})
		if open := retained(t, f); open != 0 {
			t.Errorf("%d retained images are charged once it resumed, want none", open)
		}
	})

	// A client that reads a suspended sandbox over and over must not keep its
	// retained image from being charged.
	t.Run("looked up suspended after the answer", func(t *testing.T) {
		f, sb := suspended(t)
		f.during.answered = func() {
			f.pass(time.Second)
			f.getSandbox(t, "id-a", sb.ID)
			f.pass(answer - time.Second)
		}
		f.poll()
		if open := retained(t, f); open != 1 {
			t.Errorf("%d retained images are charged, want its own", open)
		}
	})
}

// OpenSandbox accepts a suspend and its controller begins it a moment later.
// What reads the sandbox running in between charges it for no time after the
// suspend, however long that takes (w6/537).
func TestAReadBeforeASuspendBeginsChargesNothing(t *testing.T) {
	const ran = 10 * time.Second
	// unbegun is a sandbox suspended by suspend that OpenSandbox still answers
	// running, and its meter then.
	unbegun := func(t *testing.T, suspend func(*readFixture, *testing.T, Sandbox)) (*readFixture, Sandbox, metered) {
		t.Helper()
		f := newReadFixture(t)
		sb := f.mustCreate(t, "")
		f.moves(sb.ID, "Running")
		started := f.now
		f.pass(ran)
		suspend(f, t, sb)
		f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.state, b.next = "Running", "" })
		stopped := metered{phase: f.metered(t, sb.ID).phase, charged: f.now.Sub(started)}
		f.want(t, "once suspended", sb.ID, stopped)
		return f, sb, stopped
	}
	byCaller := func(f *readFixture, t *testing.T, sb Sandbox) { f.suspend(t, sb) }
	byPlatform := func(f *readFixture, t *testing.T, sb Sandbox) { // the idle sweep's sample
		raw := f.os.view(f.os.idOf(sb.ID), new(f.os.box(f.os.idOf(sb.ID))))
		raw.Status.State = string(StatusSuspending)
		f.svc.Meter.Observe(context.Background(), raw)
	}

	for name, suspend := range map[string]func(*readFixture, *testing.T, Sandbox){"a caller": byCaller, "the platform": byPlatform} {
		t.Run("suspended by "+name, func(t *testing.T) {
			f, sb, stopped := unbegun(t, suspend)
			f.pass(20 * time.Millisecond)
			if _, got, body := f.getSandbox(t, "id-a", sb.ID); got.Status != StatusRunning {
				t.Fatalf("GET before the suspend begins = %s, want running", body)
			}
			f.want(t, "after the lookup", sb.ID, stopped)
			for range 3 {
				f.pass(MeterInterval)
				f.poll()
				f.want(t, "after a poll", sb.ID, stopped)
			}
			f.moves(sb.ID, "Paused")
			f.poll()
			f.want(t, "once OpenSandbox has it suspended", sb.ID, metered{phase: "suspended", charged: stopped.charged})
		})
	}

	// back is that the sandbox is metered from now: to the provider's second.
	back := func(t *testing.T, f *readFixture, sb Sandbox, stopped metered) {
		t.Helper()
		f.want(t, "once it is back", sb.ID, metered{phase: "running", charged: stopped.charged, open: true})
		f.pass(MeterInterval)
		f.poll()
		f.want(t, "after the next poll", sb.ID, metered{phase: "running", charged: stopped.charged + MeterInterval, open: true})
	}
	t.Run("the suspend fails", func(t *testing.T) {
		f, sb, stopped := unbegun(t, byCaller)
		f.poll()
		f.pass(2 * time.Second)
		f.moves(sb.ID, "Running")
		f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.reason = osReasonPauseFailed })
		f.poll()
		back(t, f, sb, stopped)
	})
	t.Run("the suspend never begins", func(t *testing.T) {
		f, sb, stopped := unbegun(t, byCaller)
		f.pass(5*time.Minute - time.Second)
		f.poll()
		f.want(t, "after nearly 5 minutes", sb.ID, stopped)
		f.pass(time.Second)
		f.poll()
		back(t, f, sb, stopped)
	})
	t.Run("OpenSandbox does not say since when it runs", func(t *testing.T) {
		f, sb, stopped := unbegun(t, byCaller)
		f.os.set(f.os.idOf(sb.ID), func(b *fakeBox) { b.transitioned = nil })
		f.pass(20 * time.Millisecond)
		f.poll()
		back(t, f, sb, stopped)
	})
	// The provider's second can be before the resume's own sample.
	t.Run("resumed", func(t *testing.T) {
		f, sb, stopped := unbegun(t, byCaller)
		f.moves(sb.ID, "Paused")
		f.pass(1500 * time.Millisecond)
		if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+sb.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusNoContent {
			t.Fatalf("resume = %d %s", code, body)
		}
		f.moves(sb.ID, "Running")
		f.pass(20 * time.Millisecond)
		f.poll()
		back(t, f, sb, stopped)
	})
}

// Two replicas poll the same sandboxes, and one's clock is ahead. No second is
// charged twice, and what a sandbox is charged is off by that much at most.
func TestReplicasWhoseClocksDifferChargeASandboxOnce(t *testing.T) {
	const ahead = 2 * time.Second
	f := newReadFixture(t)
	other := *f.svc.Meter
	other.Now = func() time.Time { return f.now.Add(ahead) }
	sb := f.mustCreate(t, "")
	for range 4 {
		f.pass(MeterInterval / 2)
		f.poll()
		f.pass(MeterInterval / 2)
		other.poll(context.Background())
	}
	f.want(t, "while it runs", sb.ID, metered{phase: "running", charged: 4*MeterInterval + ahead, open: true})
	f.pass(10 * time.Second)
	f.during.answered = func() {
		f.pass(ahead + time.Second)
		f.terminate(t, sb.ID)
	}
	other.poll(context.Background())
	want := metered{phase: "terminated", charged: 4*MeterInterval + 10*time.Second + ahead + time.Second + verbTime}
	f.want(t, "after its terminate", sb.ID, want)
	f.pass(MeterInterval)
	other.poll(context.Background())
	f.poll()
	f.want(t, "after both replicas' next polls", sb.ID, want)
}

// An agent session's sandbox that ends between a list and what is done with its
// row stays ended: for a repeated create that takes it for its own, and for a
// cleanup whose own terminate then fails.
func TestAStaleAgentSandboxRowDoesNotReopenItsMeter(t *testing.T) {
	ctx := context.Background()
	turn := map[string]string{agentsession.LabelSession: "ags-session", agentsession.LabelDispatchTurn: "1"}
	for name, use := range map[string]func(*readFixture, osSandbox) error{
		"a repeated create": func(f *readFixture, _ osSandbox) error {
			f.during.answered = func() { f.end("os-turn") }
			_, _, err := f.svc.earlierAttempt(ctx, f.ws, turn)
			return err
		},
		"a cleanup": func(f *readFixture, row osSandbox) error {
			f.end("os-turn")
			unreachable := *f.svc.Client
			unreachable.BaseURL = "http://127.0.0.1:0"
			f.svc.Client = &unreachable
			if err := f.svc.terminateObserved(ctx, "", &row); err == nil {
				t.Error("the cleanup's terminate reached OpenSandbox")
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newReadFixture(t)
			f.addBox("os-turn", "Running")
			f.os.set("os-turn", func(b *fakeBox) {
				for k, v := range turn {
					b.metadata[k] = v
				}
			})
			f.poll()
			f.pass(10 * time.Second)
			row, err := f.svc.Client.Get(ctx, "", "os-turn")
			if err != nil {
				t.Fatal(err)
			}
			if err := use(f, row); err != nil {
				t.Fatal(err)
			}
			want := metered{phase: "terminated", charged: 11*time.Second + verbTime}
			f.want(t, "after it", "os-turn", want)
			f.pass(MeterInterval)
			f.poll()
			f.want(t, "after the next poll", "os-turn", want)
		})
	}
}

// end ends a sandbox a second from now, and lets another second pass.
func (f *readFixture) end(id string) {
	f.pass(time.Second)
	ended := f.os.box(id)
	row := f.os.view(id, &ended)
	if err := f.svc.terminateObserved(context.Background(), "", &row); err != nil {
		f.os.t.Error(err)
	}
	f.pass(time.Second)
}

func TestReadAt(t *testing.T) {
	asked := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	now := asked.Add(10 * time.Second)
	for name, tc := range map[string]struct {
		reached string
		want    time.Time
	}{
		"no time given":                    {"", asked},
		"reached before the question":      {"2026-12-30T11:00:00Z", asked},
		"reached before the answer":        {"2026-12-30T12:00:04Z", asked.Add(4 * time.Second)},
		"a provider's clock ahead of ours": {"2026-12-30T12:01:00Z", now},
	} {
		var raw osSandbox
		raw.Status.LastTransitionAt = tc.reached
		if got := readAt(raw, asked, now); !got.Equal(tc.want) {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}
