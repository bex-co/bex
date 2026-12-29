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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// recordedLifecycle is a sandbox's timeline as the store keeps it: one row an
// id, oldest first.
func recordedLifecycle(events *spyLifecycleStore) []store.SandboxLifecycleEvent {
	var out []store.SandboxLifecycleEvent
	for _, e := range events.list() {
		if !slices.ContainsFunc(out, func(o store.SandboxLifecycleEvent) bool { return o.ID == e.ID }) {
			out = append(out, e)
		}
	}
	return out
}

// A suspension whose save fails leaves the sandbox running with its files. bex
// restarts the runtime timeout and the idle window it had moved for the
// suspension, and records the return once.
func TestFailedSuspensionPutsTheSandboxBack(t *testing.T) {
	ctx := context.Background()
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	// Its 24 h timeout runs out while it stands frozen.
	created := f.now.Add(-24*time.Hour + 5*time.Minute)
	f.os.add("os-1", "Running", created, "900", nil)
	if n := f.sweeper.Sweep(ctx); n != 1 {
		t.Fatalf("suspended %d, want 1", n)
	}
	asked := f.now
	f.now = f.now.Add(20 * time.Minute)
	failed := f.now.Add(-10 * time.Second)
	f.os.set("os-1", func(b *fakeBox) {
		b.state, b.next, b.reason, b.transitioned = "Running", "", osReasonPauseFailed, &failed
	})

	raw, err := f.svc.Client.Get(ctx, "key-a", "os-1")
	if err != nil {
		t.Fatal(err)
	}
	if deadline, ok := lifetimeDeadline(raw); !ok || !deadline.Equal(failed.Add(24*time.Hour)) {
		t.Fatalf("deadline before it is settled = %s, want the timeout from the return: a reaper must not end it", deadline)
	}
	for range 2 {
		if n := f.sweeper.Sweep(ctx); n != 0 {
			t.Fatal("the sandbox was suspended again at once")
		}
	}
	box := f.os.box("os-1")
	if got := metadataTime(box.metadata[metadataResumedAt]); got == nil || got.Unix() != failed.Unix() {
		t.Fatalf("resumed-at = %v, want the time it returned", got)
	}
	if want := f.now.Add(24 * time.Hour); box.expires == nil || box.expires.Unix() != want.Unix() {
		t.Fatalf("expiry = %v, want %s", box.expires, want)
	}
	got := recordedLifecycle(events)
	if len(got) != 2 || got[0].LifecycleType != LifecycleSuspending || !got[0].At.Equal(asked) ||
		got[1].LifecycleType != LifecycleReady || !got[1].Resumed || got[1].Trigger != TriggerSystem || !got[1].At.Equal(failed) {
		t.Fatalf("events = %+v, want SUSPENDING, then READY as resumed by bex", got)
	}

	// After another idle window it is suspended again, and the old failure is
	// not read as the new suspension's.
	f.now = f.now.Add(16 * time.Minute)
	if n := f.sweeper.Sweep(ctx); n != 1 {
		t.Fatalf("suspended %d after another idle window, want 1", n)
	}
	raw = osSandbox{Metadata: f.os.box("os-1").metadata}
	raw.Status.State, raw.Status.Reason, raw.Status.LastTransitionAt = "Running", osReasonPauseFailed, failed.Format(time.RFC3339)
	if failedSuspension(raw) != nil {
		t.Fatal("the earlier failure was read as the new suspension's")
	}
}

// A sandbox whose machine was lost during the save has nothing to return to:
// its timeline and every refusal say what is gone.
func TestSandboxLostDuringItsSaveSaysSo(t *testing.T) {
	ctx := context.Background()
	f := newIdleFixture(t)
	events := &spyLifecycleStore{}
	f.svc.Lifecycle = events
	f.os.add("os-1", "Failed", f.now.Add(-time.Hour), "900", nil)
	lost := f.now.Add(-time.Minute)
	f.os.set("os-1", func(b *fakeBox) { b.reason, b.transitioned = osReasonPauseFailed, &lost })
	for range 2 {
		f.sweeper.Sweep(ctx)
	}
	got := recordedLifecycle(events)
	if len(got) != 1 || got[0].LifecycleType != LifecycleErrored || got[0].Trigger != TriggerSystem || !got[0].At.Equal(lost) {
		t.Fatalf("events = %+v, want one ERRORED by bex", got)
	}
	raw, err := f.svc.Client.Get(ctx, "key-a", "os-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ensureRunning(ctx, "key-a", "tea-a", raw); err == nil ||
		!strings.Contains(err.Error(), "errored at "+lost.UTC().Format(time.RFC3339)+": its machine was lost") ||
		!strings.Contains(err.Error(), "what was written since its last suspension is gone") {
		t.Fatalf("a command answers %v, want what was lost", err)
	}
}
