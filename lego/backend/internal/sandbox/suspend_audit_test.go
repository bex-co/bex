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
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type spyLifecycleStore struct {
	mu     sync.Mutex
	events []store.SandboxLifecycleEvent
}

func (s *spyLifecycleStore) RecordSandboxLifecycleEvent(_ context.Context, e store.SandboxLifecycleEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.events, func(previous store.SandboxLifecycleEvent) bool { return previous.ID == e.ID }) {
		s.events = append(s.events, e)
	}
	return nil
}

func (s *spyLifecycleStore) SandboxLifecycleEvents(_ context.Context, workspaceID, sandboxID string) ([]store.SandboxLifecycleEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.SandboxLifecycleEvent
	for _, e := range s.events {
		if e.WorkspaceID == workspaceID && e.SandboxID == sandboxID {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b store.SandboxLifecycleEvent) int {
		if d := b.At.Compare(a.At); d != 0 {
			return d
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return out, nil
}

func (s *spyLifecycleStore) SandboxStartEvents(context.Context, string, []string) ([]store.SandboxLifecycleEvent, error) {
	return nil, nil
}

func (s *spyLifecycleStore) SandboxLatestLifecycleEvents(ctx context.Context, workspaceID, sandboxID string) ([]store.SandboxLifecycleEvent, error) {
	events, err := s.SandboxLifecycleEvents(ctx, workspaceID, sandboxID)
	if err != nil || len(events) == 0 {
		return events, err
	}
	latest := events[0].At
	return slices.DeleteFunc(events, func(e store.SandboxLifecycleEvent) bool { return !e.At.Equal(latest) }), nil
}

func (s *spyLifecycleStore) ExpireSandboxLifecycleEvents(context.Context, time.Time) error {
	return nil
}

func (s *spyLifecycleStore) list() []store.SandboxLifecycleEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

type spyRecordExpiryStore struct {
	RecordStore
	mu       sync.Mutex
	expiries map[string]*time.Time
	calls    int
}

func (s *spyRecordExpiryStore) RecordSandbox(context.Context, store.SandboxRecord) error {
	return nil
}

func (s *spyRecordExpiryStore) SetSandboxExpiry(_ context.Context, _ string, sandboxID string, expiresAt *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.expiries == nil {
		s.expiries = map[string]*time.Time{}
	}
	if expiresAt == nil {
		s.expiries[sandboxID] = nil
		return nil
	}
	t := *expiresAt
	s.expiries[sandboxID] = &t
	return nil
}

func (s *spyRecordExpiryStore) EndAbsentSandboxes(context.Context, string, []string, time.Time) error {
	return nil
}

func (s *spyRecordExpiryStore) ExpireSandboxRecords(context.Context, time.Time) error {
	return nil
}

func (s *spyRecordExpiryStore) CreatingSandboxes(context.Context, string) ([]store.SandboxRecord, error) {
	return nil, nil
}

func (s *spyRecordExpiryStore) expiry(id string) (*time.Time, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expiries[id], s.calls
}

// TestResumedSandboxSuspendWriteOrderAndEvents verifies the write order,
// record deadline update, and lifecycle events across explicit and
// idle-sweeper suspends of previously resumed sandboxes (both default timeout
// and timeoutSeconds=0), plus idempotent repeat suspends (w3-routine/m820 t002).
func TestResumedSandboxSuspendWriteOrderAndEvents(t *testing.T) {
	for _, tc := range []struct {
		name        string
		timeoutMeta string
		viaSweeper  bool
		wantWrites  []string
		want        lifecycleCause
	}{
		{
			name:        "explicit suspend of resumed sandbox with default timeout",
			timeoutMeta: "86400",
			wantWrites:  []string{"patch os-1", "renew os-1", "pause os-1"},
			want:        lifecycleCause{trigger: TriggerManual, source: SourceAPI},
		},
		{
			name:        "explicit suspend of resumed sandbox with timeoutSeconds 0",
			timeoutMeta: timeoutNone,
			wantWrites:  []string{"patch os-1", "pause os-1"},
			want:        lifecycleCause{trigger: TriggerManual, source: SourceAPI},
		},
		{
			name:        "idle sweeper suspend of resumed sandbox with default timeout",
			timeoutMeta: "86400",
			viaSweeper:  true,
			wantWrites:  []string{"patch os-1", "renew os-1", "pause os-1"},
			want:        idleCause,
		},
		{
			name:        "idle sweeper suspend of resumed sandbox with timeoutSeconds 0",
			timeoutMeta: timeoutNone,
			viaSweeper:  true,
			wantWrites:  []string{"patch os-1", "pause os-1"},
			want:        idleCause,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIdleFixture(t)
			events := &spyLifecycleStore{}
			records := &spyRecordExpiryStore{}
			f.svc.Lifecycle = events
			f.svc.Records = records

			created := f.now.Add(-3 * time.Hour)
			resumed := f.now.Add(-20 * time.Minute)
			f.os.add("os-1", "Running", created, "900", map[string]string{
				metadataTimeout:   tc.timeoutMeta,
				metadataResumedAt: stampMetadataTime(resumed),
			})

			if tc.viaSweeper {
				if n := f.sweeper.Sweep(context.Background()); n != 1 {
					t.Fatalf("Sweep() = %d, want 1", n)
				}
			} else {
				ctx := core.WithRequestOrigin(callerCtx(), core.RequestOrigin{Transport: core.TransportREST})
				if err := f.svc.Suspend(ctx, "os-1"); err != nil {
					t.Fatalf("Suspend() = %v", err)
				}
			}

			if got := f.os.writeOrder(); !slices.Equal(got, tc.wantWrites) {
				t.Fatalf("write order = %v, want %v", got, tc.wantWrites)
			}
			exp, calls := records.expiry("os-1")
			if calls != 1 || exp == nil || !exp.Equal(f.now.Add(suspendedRetention)) {
				t.Fatalf("record expiry = %v (calls=%d), want %s (calls=1)", exp, calls, f.now.Add(suspendedRetention))
			}
			gotEvents := events.list()
			if len(gotEvents) != 1 || gotEvents[0].LifecycleType != LifecycleSuspending || written(gotEvents[0]) != tc.want {
				t.Fatalf("lifecycle events = %+v, want single SUSPENDING(%+v)", gotEvents, tc.want)
			}

			// The repeat observes Paused and records completion without asking
			// the provider to pause again or rewriting the record deadline.
			f.now = f.now.Add(3 * time.Second)
			if err := f.svc.Suspend(core.WithRequestOrigin(callerCtx(), core.RequestOrigin{Transport: core.TransportREST}), "os-1"); err != nil {
				t.Fatalf("idempotent Suspend() = %v", err)
			}
			if got := f.os.writeOrder(); !slices.Equal(got, tc.wantWrites) {
				t.Fatalf("idempotent suspend wrote %v, want unchanged %v", got, tc.wantWrites)
			}
			if _, calls := records.expiry("os-1"); calls != 1 {
				t.Fatalf("idempotent suspend rewrote record expiry (calls=%d)", calls)
			}
			settled := events.list()
			if len(settled) != 2 || settled[1].LifecycleType != LifecycleSuspended || written(settled[1]) != tc.want ||
				settled[1].TransitionStartedAt == nil || settled[1].At.Sub(*settled[1].TransitionStartedAt) != 3*time.Second {
				t.Fatalf("idempotent suspend recorded %+v, want one completion 3s after its request", settled)
			}
		})
	}
}

// TestSandboxLifecycleTransitionsAreDatedAcrossPagesAndRepeatedResumes: the
// drawer folds a transition's start and end into one card and reads its
// Duration from their timestamps (w8-routine/m994), so each repeated suspend
// and resume pages out in order with its end dated by how long it took.
func TestSandboxLifecycleTransitionsAreDatedAcrossPagesAndRepeatedResumes(t *testing.T) {
	f := newIdleFixture(t)
	f.svc.Lifecycle = &spyLifecycleStore{}
	const id = "os-1"
	f.os.add(id, "Running", f.now.Add(-time.Hour), "0", nil)
	ctx := callerCtx()
	for _, delay := range []time.Duration{4 * time.Second, 7 * time.Second} {
		if err := f.svc.Suspend(ctx, id); err != nil {
			t.Fatal(err)
		}
		suspendedAt := f.now
		f.now = f.now.Add(3 * time.Second)
		if err := f.svc.Resume(ctx, id); err != nil {
			t.Fatal(err)
		}
		resumedAt := f.now
		f.now = f.now.Add(delay)
		page, err := f.svc.ListEvents(ctx, id, nil, "", 1)
		if err != nil || len(page.Events) != 1 {
			t.Fatalf("latest page = %+v, %v", page, err)
		}
		ready := page.Events[0]
		if !ready.Resumed || ready.Label != "Resumed" || ready.LifecycleType != LifecycleReady ||
			ready.Timestamp.Sub(resumedAt) != delay {
			t.Fatalf("latest event = %+v, want Resumed %s after its request at %s", ready, delay, resumedAt)
		}
		prior, err := f.svc.ListEvents(ctx, id, &ready.Timestamp, ready.ID, 3)
		at := func(kind string) time.Time {
			i := slices.IndexFunc(prior.Events, func(event Event) bool { return event.LifecycleType == kind })
			if i < 0 {
				return time.Time{}
			}
			return prior.Events[i].Timestamp
		}
		if err != nil || len(prior.Events) != 3 || !at(LifecycleSuspending).Equal(suspendedAt) ||
			!at(LifecycleSuspended).Equal(resumedAt) || !at(LifecycleResuming).Equal(resumedAt) {
			t.Fatalf("earlier page = %+v, %v, want the suspend request, the suspension it took 3s to reach and the resume request", prior, err)
		}
		f.now = f.now.Add(time.Minute)
	}
}

// TestLifecycleCompletionIsDatedWhenTheProviderSaysItCompleted: a suspend or
// a resume is dated by the controller's transition time, which bex's patched
// OpenSandbox server answers as lastTransitionAt, not by when bex next looked.
// A time from before the request (or upstream's creation time) is no
// completion time, and bex falls back to its first observation.
func TestLifecycleCompletionIsDatedWhenTheProviderSaysItCompleted(t *testing.T) {
	f := newIdleFixture(t)
	f.svc.Lifecycle = &spyLifecycleStore{}
	const id = "os-1"
	f.os.add(id, "Running", f.now.Add(-time.Hour), "0", nil)
	ctx := callerCtx()
	// How long after its request the newest end of a kind is dated: the
	// Duration the drawer reads from the two timestamps.
	durationOf := func(kind string, requested time.Time) float64 {
		t.Helper()
		page, err := f.svc.ListEvents(ctx, id, nil, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range page.Events {
			if e.LifecycleType == kind {
				return e.Timestamp.Sub(requested).Seconds()
			}
		}
		t.Fatalf("no %s event in %+v", kind, page.Events)
		return 0
	}

	suspended := f.now
	if err := f.svc.Suspend(ctx, id); err != nil {
		t.Fatal(err)
	}
	paused := suspended.Add(2 * time.Second)
	f.os.set(id, func(b *fakeBox) { b.transitioned = &paused })
	f.now = suspended.Add(IdleSweepInterval + 10*time.Second)
	if got := durationOf(LifecycleSuspended, suspended); got != 2 {
		t.Fatalf("suspension took %vs, want the controller's 2s", got)
	}

	resumed := f.now
	if err := f.svc.Resume(ctx, id); err != nil {
		t.Fatal(err)
	}
	ready := resumed.Add(5 * time.Second)
	f.os.set(id, func(b *fakeBox) { b.transitioned = &ready })
	f.now = resumed.Add(IdleSweepInterval)
	if got := durationOf(LifecycleReady, resumed); got != 5 {
		t.Fatalf("resume took %vs, want the controller's 5s", got)
	}

	f.now = f.now.Add(time.Minute)
	again := f.now
	if err := f.svc.Suspend(ctx, id); err != nil {
		t.Fatal(err)
	}
	stale := again.Add(-time.Minute)
	f.os.set(id, func(b *fakeBox) { b.transitioned = &stale })
	f.now = again.Add(7 * time.Second)
	page, err := f.svc.ListEvents(ctx, id, nil, "", 1)
	if err != nil || len(page.Events) != 1 || page.Events[0].LifecycleType != LifecycleSuspended ||
		page.Events[0].Timestamp.Sub(again) != 7*time.Second {
		t.Fatalf("latest = %+v, %v; want a suspension first seen 7s after its request", page.Events, err)
	}
}

type lifecycleEventEmails map[string]string

func (l lifecycleEventEmails) LookupEmails(context.Context, []string) (map[string]string, error) {
	return l, nil
}

func TestSandboxLifecyclePeopleRespectMemberVisibility(t *testing.T) {
	f := newIdleFixture(t)
	f.svc.Lifecycle = &spyLifecycleStore{}
	f.svc.KeyCreators = coretest.KeyCreators{"example-key": "creator"}
	f.svc.KeyGrants = coretest.KeyGrants{"limited-key": {}}
	f.svc.UserIDs = fakeUserIDs{"creator": "own-00000000000000000001"}
	f.svc.Emails = lifecycleEventEmails{"creator": "creator@example.com"}
	const id = "os-1"
	f.os.add(id, "Running", f.now.Add(-time.Hour), "0", nil)
	f.svc.recordLifecycle(asKey("example-key"), "tea-a", id, LifecycleResuming, lifecycleCause{trigger: TriggerManual, source: SourceAPI})
	page, err := f.svc.ListEvents(callerCtx(), id, nil, "", 1)
	if err != nil || len(page.Events) != 1 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	event := page.Events[0]
	if event.APIKeyID != "example-key" || event.User == nil || event.User.ID != "usr-00000000000000000001" || event.User.Email != "creator@example.com" {
		t.Fatalf("event = %+v, want the recorded key and its creator", event)
	}
	limited, err := f.svc.lifecycleEvents(callerCtx(), "tea-a", Sandbox{ID: id}, nil)
	if err != nil || len(limited) != 1 {
		t.Fatalf("lifecycle events = %+v, %v", limited, err)
	}
	f.svc.resolveLifecyclePeople(asKey("limited-key"), limited)
	if limited[0].APIKeyID != "" || limited[0].User != nil || limited[0].UserEmail != "" {
		t.Fatalf("limited key sees attribution in %+v", limited[0])
	}
}

// TestFailedSuspendAfterBeforeSuspendPreservesRuntimeDeadlineAndEmitsNoEvent
// proves that if RenewExpiration or Client.Suspend fails on either the explicit
// or idle-sweeper path, the sandbox keeps running with no 30-day record expiry,
// no misleading SUSPENDED event, and inventory reconcile still reaps it at its
// resumed runtime timeout rather than 30 days out (w3-routine/m820 t002).
func TestFailedSuspendAfterBeforeSuspendPreservesRuntimeDeadlineAndEmitsNoEvent(t *testing.T) {
	for _, tc := range []struct {
		name        string
		viaSweeper  bool
		failRenew   bool
		failPause   bool
		conflict409 bool
	}{
		{name: "explicit suspend fails at RenewExpiration", failRenew: true},
		{name: "explicit suspend fails at Client.Suspend 500", failPause: true},
		{name: "explicit suspend fails at Client.Suspend 409 after beforeSuspend", conflict409: true},
		{name: "idle sweeper fails at RenewExpiration", viaSweeper: true, failRenew: true},
		{name: "idle sweeper fails at Client.Suspend 500", viaSweeper: true, failPause: true},
		{name: "idle sweeper fails at Client.Suspend 409 after beforeSuspend", viaSweeper: true, conflict409: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIdleFixture(t)
			events := &spyLifecycleStore{}
			records := &spyRecordExpiryStore{}
			f.svc.Lifecycle = events
			f.svc.Records = records

			created := f.now.Add(-2 * time.Hour)
			resumed := f.now.Add(-30 * time.Minute)
			f.os.add("os-1", "Running", created, "900", map[string]string{
				metadataTimeout:   "3600",
				metadataResumedAt: stampMetadataTime(resumed),
			})
			if tc.failRenew {
				f.os.renewStatus = http.StatusInternalServerError
			}
			if tc.failPause {
				f.os.pauseOK = false
			}
			if tc.conflict409 {
				f.os.pauseStatus = http.StatusConflict
			}

			if tc.viaSweeper {
				if n := f.sweeper.Sweep(context.Background()); n != 0 {
					t.Fatalf("Sweep() = %d, want 0 on failure", n)
				}
				if tc.conflict409 {
					if !f.activity.claimed("os-1") {
						t.Fatal("409 conflict must leave the sweeper claim to age out")
					}
				} else if f.activity.claimed("os-1") {
					t.Fatal("failed sweeper suspend left its claim behind")
				}
			} else {
				err := f.svc.Suspend(callerCtx(), "os-1")
				if err == nil {
					t.Fatal("Suspend() = nil, want error")
				}
				if tc.conflict409 {
					var coded *core.CodedError
					if !errors.As(err, &coded) || coded.Code != CodeSandboxNotRunning {
						t.Fatalf("err = %v, want %s", err, CodeSandboxNotRunning)
					}
				}
			}

			if _, calls := records.expiry("os-1"); calls != 0 {
				t.Fatalf("failed suspend moved record expiry (calls=%d), want 0", calls)
			}
			if got := events.list(); len(got) != 0 {
				t.Fatalf("failed suspend emitted lifecycle events %+v, want none", got)
			}
			if tc.failRenew {
				if slices.Contains(f.os.writeOrder(), "pause os-1") {
					t.Fatalf("Client.Suspend ran after RenewExpiration failed: %v", f.os.writeOrder())
				}
			} else if !slices.Contains(f.os.writeOrder(), "pause os-1") {
				t.Fatalf("expected Client.Suspend to run after beforeSuspend: %v", f.os.writeOrder())
			}

			// Even though beforeSuspend already stamped bex.co/suspended-at (and in
			// failPause/conflict409 pushed OpenSandbox's expireTime to 30d), the sandbox
			// stays Running and inventory reconcile still reaps it at resumed + 3600s.
			if got := f.os.state("os-1"); got != "Running" {
				t.Fatalf("state = %s, want Running", got)
			}
			f.now = resumed.Add(59 * time.Minute)
			if c := f.reconcile(t); c.Terminated != 0 {
				t.Fatalf("reaped early before resumed+timeout: %+v", c)
			}
			f.now = resumed.Add(time.Hour)
			if c := f.reconcile(t); c.Terminated != 1 {
				t.Fatalf("reaped = %d at resumed+timeout, want 1 (must not wait 30 days)", c.Terminated)
			}
		})
	}
}
