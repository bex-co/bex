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

package store

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// suspensionStore is the part of both stores these tests drive.
type suspensionStore interface {
	RecordObservedServiceState(context.Context, ObservedServiceState) ([]ServiceEventFact, error)
	RecordServiceSuspensionChange(context.Context, string, bool, time.Time) error
}

func running(appID string, at, specReadAt time.Time, suspended bool) ObservedServiceState {
	return ObservedServiceState{
		AppID: appID, At: at, SpecReadAt: specReadAt, ServicePhase: string(appv1alpha1.PhaseRunning),
		Suspended: suspended, Availability: "healthy", AvailabilityObserved: true,
	}
}

func inPhase(appID string, phase appv1alpha1.AppPhase, at time.Time, suspended bool) ObservedServiceState {
	return ObservedServiceState{AppID: appID, At: at, SpecReadAt: at.Add(-time.Second), ServicePhase: string(phase),
		Suspended: suspended, AvailabilityObserved: true}
}

// exerciseSuspensionLog runs the w4/604 and w21/065 cases against one store.
// newApp returns a fresh app id whose checkpoint has a first, healthy Running
// pass, and pending counts the logged changes no pass has replayed.
func exerciseSuspensionLog(t *testing.T, st suspensionStore, newApp func(t *testing.T, base time.Time) string, pending func(t *testing.T, appID string) int) {
	ctx := context.Background()
	record := func(t *testing.T, obs ObservedServiceState) []ServiceEventFact {
		t.Helper()
		facts, err := st.RecordObservedServiceState(ctx, obs)
		if err != nil {
			t.Fatalf("record observed state: %v", err)
		}
		return facts
	}
	logChange := func(t *testing.T, appID string, suspended bool, at time.Time) {
		t.Helper()
		if err := st.RecordServiceSuspensionChange(ctx, appID, suspended, at); err != nil {
			t.Fatalf("log suspension change: %v", err)
		}
	}
	base := func() time.Time { return time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour) }
	at := func(b time.Time, seconds int) time.Time { return b.Add(time.Duration(seconds) * time.Second) }
	// types lists the lifecycle facts in order, each with its time in seconds from b.
	type event struct {
		typ ServiceEventFactType
		at  int
	}
	events := func(b time.Time, facts []ServiceEventFact) []event {
		var out []event
		for _, f := range facts {
			if f.Type == EventFactServiceSuspended || f.Type == EventFactServiceResumed {
				out = append(out, event{f.Type, int(f.At.Sub(b) / time.Second)})
			}
		}
		return out
	}
	want := func(t *testing.T, got []event, wanted ...event) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(wanted) {
			t.Fatalf("events = %v, want %v", got, wanted)
		}
	}
	suspended, resumed := EventFactServiceSuspended, EventFactServiceResumed

	t.Run("a Suspend undone before any pass records both, each at its action", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		logChange(t, appID, false, at(b, 15))
		// The next pass reads the spec at +20 s.
		facts := record(t, running(appID, at(b, 21), at(b, 20), false))
		want(t, events(b, facts), event{suspended, 10}, event{resumed, 15})
		if !facts[1].At.After(facts[0].At) {
			t.Errorf("service_resumed at %v must follow service_suspended at %v", facts[1].At, facts[0].At)
		}
		if again := record(t, running(appID, at(b, 51), at(b, 50), false)); len(again) != 0 {
			t.Errorf("a later pass recorded %v again", factTypes(again))
		}
		if n := pending(t, appID); n != 0 {
			t.Errorf("%d logged changes left after the replay", n)
		}
	})

	t.Run("a pass that read the spec before the Suspend invents no resume", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		// Read at +9 s, before the Suspend was written; recorded at +11 s.
		if facts := record(t, running(appID, at(b, 11), at(b, 9), false)); len(facts) != 0 {
			t.Fatalf("a stale pass recorded %v; the service is still suspended", factTypes(facts))
		}
		// The next pass sees the suspension; the service then stops.
		if facts := record(t, running(appID, at(b, 13), at(b, 12), true)); len(facts) != 0 {
			t.Fatalf("a pass still Running recorded %v", factTypes(facts))
		}
		want(t, events(b, record(t, inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 30), true))), event{suspended, 30})
	})

	t.Run("a long suspension still records one service_suspended", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		if facts := record(t, running(appID, at(b, 13), at(b, 12), true)); len(facts) != 0 {
			t.Fatalf("facts = %v, want none while still Running", factTypes(facts))
		}
		want(t, events(b, record(t, inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 30), true))), event{suspended, 30})
		if again := record(t, inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 60), true)); len(again) != 0 {
			t.Errorf("a later pass recorded %v again", factTypes(again))
		}
	})

	t.Run("a sleeping service's Suspend is recorded at its action", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		asleep := ObservedServiceState{AppID: appID, At: at(b, 5), SpecReadAt: at(b, 4),
			ServicePhase: string(appv1alpha1.PhaseHibernated), Asleep: true, AvailabilityObserved: true}
		if got := factTypes(record(t, asleep)); len(got) != 1 || got[0] != EventFactServiceHibernated {
			t.Fatalf("facts = %v, want service_hibernated", got)
		}
		logChange(t, appID, true, at(b, 10))
		// w4/562: the rising flag on a sleeping service is recorded once.
		suspendedPass := asleep
		suspendedPass.At, suspendedPass.SpecReadAt, suspendedPass.Suspended, suspendedPass.Asleep = at(b, 13), at(b, 12), true, false
		want(t, events(b, record(t, suspendedPass)), event{suspended, 10})
	})

	t.Run("six Suspend-Resume runs 5 s apart reach one pass as six pairs", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var wanted []event
		for i := 0; i < 6; i++ {
			s := 10 + i*11
			logChange(t, appID, true, at(b, s))
			logChange(t, appID, false, at(b, s+5))
			wanted = append(wanted, event{suspended, s}, event{resumed, s + 5})
		}
		want(t, events(b, record(t, running(appID, at(b, 90), at(b, 89), false))), wanted...)
		if n := pending(t, appID); n != 0 {
			t.Errorf("%d logged changes left after the replay", n)
		}
	})

	t.Run("passes between and around the actions never lose one", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var got []event
		note := func(facts []ServiceEventFact) { got = append(got, events(b, facts)...) }
		// Each pass reads the spec as of its start, and records a little later:
		// the next action can land in between, which is how the m369 mark
		// overwrote a Resume no pass had recorded yet.
		note(record(t, running(appID, at(b, 12), at(b, 9), false)))
		logChange(t, appID, true, at(b, 10))
		note(record(t, running(appID, at(b, 14), at(b, 11), true)))
		logChange(t, appID, false, at(b, 15))
		logChange(t, appID, true, at(b, 20)) // lands before the pass that read the Resume records
		note(record(t, running(appID, at(b, 21), at(b, 16), false)))
		logChange(t, appID, false, at(b, 25))
		note(record(t, running(appID, at(b, 40), at(b, 39), false)))
		want(t, got, event{suspended, 10}, event{resumed, 15}, event{suspended, 20}, event{resumed, 25})
	})

	t.Run("a service that stops between the actions reports each of them", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var got []event
		note := func(facts []ServiceEventFact) { got = append(got, events(b, facts)...) }
		// S1 at +10, the instance stops at +13; R1 at +20 starts its wake; S2
		// at +30 arrives before the wake finishes, R2 at +40 starts another.
		logChange(t, appID, true, at(b, 10))
		note(record(t, inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 13), true)))
		logChange(t, appID, false, at(b, 20))
		note(record(t, inPhase(appID, appv1alpha1.PhaseDeploying, at(b, 22), false)))
		if len(got) != 1 {
			t.Fatalf("events while the first wake runs = %v, want only the first service_suspended", got)
		}
		logChange(t, appID, true, at(b, 30))
		note(record(t, inPhase(appID, appv1alpha1.PhaseDeploying, at(b, 32), true)))
		logChange(t, appID, false, at(b, 40))
		// The second wake finishes: its instance went Ready at +50.
		ready := running(appID, at(b, 52), at(b, 51), false)
		ready.ReadyTransitionAt = at(b, 50)
		note(record(t, ready))
		want(t, got, event{suspended, 13}, event{resumed, 20}, event{suspended, 30}, event{resumed, 50})
		if again := record(t, running(appID, at(b, 90), at(b, 89), false)); len(again) != 0 {
			t.Errorf("a later pass recorded %v again", factTypes(again))
		}
		if n := pending(t, appID); n != 0 {
			t.Errorf("%d logged changes left once the wake was reported", n)
		}
	})

	t.Run("a held Resume is reported once, at its wake", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		record(t, inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 13), true))
		logChange(t, appID, false, at(b, 20))
		if facts := record(t, inPhase(appID, appv1alpha1.PhaseDeploying, at(b, 22), false)); len(facts) != 0 {
			t.Fatalf("a waking pass recorded %v; the wake reports the Resume", factTypes(facts))
		}
		if n := pending(t, appID); n != 1 {
			t.Fatalf("%d logged changes while the wake runs, want the held Resume", n)
		}
		ready := running(appID, at(b, 32), at(b, 31), false)
		ready.ReadyTransitionAt = at(b, 30)
		want(t, events(b, record(t, ready)), event{resumed, 30})
		if n := pending(t, appID); n != 0 {
			t.Errorf("%d logged changes after the wake was reported", n)
		}
		if again := record(t, running(appID, at(b, 60), at(b, 59), false)); len(again) != 0 {
			t.Errorf("a later pass recorded %v again", factTypes(again))
		}
	})

	// w3-routine/250: two bex-api replicas run passes, and each reads every
	// App's status before it records any. One Suspend read suspended, resumed,
	// suspended on production when a pass that saw the service still Running
	// recorded after one that saw it stopped.
	t.Run("a pass that read the status before another recorded the stop invents no resume", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		// One replica's pass read the status at +12, once the instance had
		// stopped, and records at +13.
		stopped := inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 13), true)
		stopped.StatusReadAt = at(b, 12)
		want(t, events(b, record(t, stopped)), event{suspended, 12})
		// The other replica's pass read the spec and the status at +9, before
		// the Suspend, and records after it.
		stale := running(appID, at(b, 14), at(b, 9), false)
		stale.StatusReadAt = at(b, 9)
		if facts := record(t, stale); len(facts) != 0 {
			t.Fatalf("a pass that read the status before the stop recorded %v; the service is still suspended", factTypes(facts))
		}
		still := inPhase(appID, appv1alpha1.PhaseHibernated, at(b, 20), true)
		still.StatusReadAt = at(b, 19)
		if facts := record(t, still); len(facts) != 0 {
			t.Fatalf("the next pass recorded %v; one Suspend has one service_suspended", factTypes(facts))
		}
		// A real Resume is still reported, when its instance is Ready.
		logChange(t, appID, false, at(b, 40))
		ready := running(appID, at(b, 53), at(b, 51), false)
		ready.StatusReadAt, ready.ReadyTransitionAt = at(b, 52), at(b, 50)
		want(t, events(b, record(t, ready)), event{resumed, 50})
	})

	t.Run("a pass whose replay left the phase still knows the status it read", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var got []event
		note := func(facts []ServiceEventFact) { got = append(got, events(b, facts)...) }
		observe := func(phase appv1alpha1.AppPhase, statusRead, recorded int, suspended bool) ObservedServiceState {
			obs := inPhase(appID, phase, at(b, recorded), suspended)
			obs.SpecReadAt, obs.StatusReadAt = at(b, statusRead), at(b, statusRead)
			return obs
		}
		logChange(t, appID, true, at(b, 10))
		note(record(t, observe(appv1alpha1.PhaseHibernated, 12, 13, true)))
		// The Resume's wake runs; a Suspend at +35 comes after it finished at
		// +30, and the instance stops again at +40. No pass saw it up.
		logChange(t, appID, false, at(b, 20))
		note(record(t, observe(appv1alpha1.PhaseDeploying, 22, 23, false)))
		logChange(t, appID, true, at(b, 35))
		// One replica's pass read the status at +45 and replays both actions,
		// which leave the checkpoint stopped and suspended, as it found it.
		note(record(t, observe(appv1alpha1.PhaseHibernated, 45, 46, true)))
		// The other's read it at +37, after the last change the replay wrote
		// (+35) but before +45, and saw the instance up.
		up := observe(appv1alpha1.PhaseRunning, 37, 47, true)
		up.Availability, up.ReadyTransitionAt = "healthy", at(b, 30)
		note(record(t, up))
		note(record(t, observe(appv1alpha1.PhaseHibernated, 50, 51, true)))
		want(t, got, event{suspended, 12}, event{resumed, 20}, event{suspended, 35})
	})

	// pass is an observation with a time for each thing it read. up is when the
	// instance of a service that is up got ready.
	pass := func(appID string, phase appv1alpha1.AppPhase, up, specRead, statusRead, recorded time.Time, suspended bool) ObservedServiceState {
		obs := inPhase(appID, phase, recorded, suspended)
		obs.SpecReadAt, obs.StatusReadAt, obs.ReadyTransitionAt = specRead, statusRead, up
		if phase == appv1alpha1.PhaseRunning {
			obs.Availability = "healthy"
		}
		return obs
	}
	const (
		stopped = appv1alpha1.PhaseHibernated
		waking  = appv1alpha1.PhaseDeploying
		up      = appv1alpha1.PhaseRunning
	)

	// w8-routine/651, seed 20693 of the model test.
	t.Run("a Suspend just as the resumed instance gets ready is not followed by a second resume", func(t *testing.T) {
		b := base()
		// The model gives half its passes no Ready time.
		for _, ready := range []time.Time{at(b, 33), {}} {
			appID := newApp(t, b)
			var got []event
			note := func(obs ObservedServiceState) { got = append(got, events(b, record(t, obs))...) }
			logChange(t, appID, true, at(b, 10))
			note(pass(appID, stopped, time.Time{}, at(b, 12), at(b, 13), at(b, 14), true))
			logChange(t, appID, false, at(b, 20))
			note(pass(appID, waking, time.Time{}, at(b, 28), at(b, 28), at(b, 30), false))
			// Ready at +33, Suspend at +34. The operator reports both late: one
			// pass still reads the start, and the next the instance up.
			logChange(t, appID, true, at(b, 34))
			note(pass(appID, waking, time.Time{}, at(b, 34), at(b, 34), at(b, 34), true))
			note(pass(appID, up, ready, at(b, 43), at(b, 43), at(b, 43), true))
			note(pass(appID, stopped, time.Time{}, at(b, 61), at(b, 62), at(b, 64), true))
			want(t, got, event{suspended, 13}, event{resumed, 20}, event{suspended, 34})
			// The next Resume is reported as any other.
			logChange(t, appID, false, at(b, 70))
			note(pass(appID, up, at(b, 80), at(b, 81), at(b, 82), at(b, 83), false))
			want(t, got[3:], event{resumed, 80})
		}
	})

	// w8-routine/651, seed 772970 of the model test.
	t.Run("actions after that Suspend do not report its wake again", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var got []event
		note := func(obs ObservedServiceState) { got = append(got, events(b, record(t, obs))...) }
		logChange(t, appID, true, at(b, 10))
		note(pass(appID, stopped, time.Time{}, at(b, 12), at(b, 13), at(b, 14), true))
		logChange(t, appID, false, at(b, 20))
		logChange(t, appID, true, at(b, 34))
		note(pass(appID, waking, time.Time{}, at(b, 34), at(b, 34), at(b, 35), true))
		// The instance, ready at +33, is still up after another Resume and Suspend.
		logChange(t, appID, false, at(b, 40))
		logChange(t, appID, true, at(b, 42))
		note(pass(appID, up, at(b, 33), at(b, 43), at(b, 43), at(b, 44), true))
		note(pass(appID, stopped, time.Time{}, at(b, 61), at(b, 62), at(b, 64), true))
		want(t, got, event{suspended, 13}, event{resumed, 20}, event{suspended, 34}, event{resumed, 40}, event{suspended, 42})
	})

	// w8-routine/651, seed 98100 of the model test.
	t.Run("a wake read with an outdated flag is left to the next pass", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		var got []event
		note := func(obs ObservedServiceState) { got = append(got, events(b, record(t, obs))...) }
		logChange(t, appID, true, at(b, 31))
		logChange(t, appID, false, at(b, 45))
		// Records the stop at +49, after the other replica's pass read the spec.
		note(pass(appID, stopped, time.Time{}, at(b, 43), at(b, 44), at(b, 49), true))
		note(pass(appID, up, at(b, 50), at(b, 47), at(b, 52), at(b, 53), false))
		note(pass(appID, up, at(b, 50), at(b, 71), at(b, 72), at(b, 74), false))
		want(t, got, event{suspended, 44}, event{resumed, 50})
	})

	// What the two cases above hold back must stay a wake no pass has reported.
	// Of the actions at +20 and +34 only one is logged.
	for _, tc := range []struct {
		name          string
		suspendLogged bool
		cron          bool // has no instance, so no Ready time
		resumedAt     int
	}{
		{"a Suspend that failed to log does not hide the resume before it", false, false, 33},
		{"a Suspend does not hide the wake of a hold the platform lifted", true, false, 33},
		{"a cron job's Suspend that failed to log does not hide the resume before it", false, true, 36},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := base()
			appID := newApp(t, b)
			var got []event
			note := func(obs ObservedServiceState) { got = append(got, events(b, record(t, obs))...) }
			logChange(t, appID, true, at(b, 10))
			note(pass(appID, stopped, time.Time{}, at(b, 12), at(b, 13), at(b, 14), true))
			if tc.suspendLogged {
				logChange(t, appID, true, at(b, 34))
			} else {
				logChange(t, appID, false, at(b, 20))
			}
			woken := pass(appID, up, at(b, 33), at(b, 35), at(b, 36), at(b, 37), true)
			if tc.cron {
				woken.Availability, woken.AvailabilityObserved, woken.ReadyTransitionAt = "", false, time.Time{}
			}
			note(woken)
			note(pass(appID, stopped, time.Time{}, at(b, 44), at(b, 45), at(b, 46), true))
			want(t, got, event{suspended, 13}, event{resumed, tc.resumedAt}, event{suspended, 45})
			if n := pending(t, appID); n != 0 {
				t.Errorf("%d logged changes left", n)
			}
		})
	}

	t.Run("an action accepted after the pass read the status waits for a later pass", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		logChange(t, appID, true, at(b, 10))
		// Read the spec and the status at +9, before the Suspend.
		early := running(appID, at(b, 11), at(b, 9), false)
		early.StatusReadAt = at(b, 9)
		if facts := record(t, early); len(facts) != 0 {
			t.Fatalf("facts = %v, want none", factTypes(facts))
		}
		if n := pending(t, appID); n != 1 {
			t.Fatalf("%d logged changes, want the Suspend still waiting", n)
		}
		logChange(t, appID, false, at(b, 15))
		// Read at +12: the Suspend replays, the Resume waits.
		between := running(appID, at(b, 13), at(b, 12), true)
		between.StatusReadAt = at(b, 12)
		if facts := record(t, between); len(facts) != 0 {
			t.Fatalf("facts = %v, want none while the service is still up", factTypes(facts))
		}
		if n := pending(t, appID); n != 1 {
			t.Fatalf("%d logged changes, want the Resume still waiting", n)
		}
		late := running(appID, at(b, 17), at(b, 16), false)
		late.StatusReadAt = at(b, 16)
		want(t, events(b, record(t, late)), event{suspended, 10}, event{resumed, 15})
		if n := pending(t, appID); n != 0 {
			t.Errorf("%d logged changes left after the replay", n)
		}
	})

	t.Run("passes running at once report each action once", func(t *testing.T) {
		b := base()
		appID := newApp(t, b)
		for i := 0; i < 6; i++ {
			logChange(t, appID, true, at(b, 10+i*11))
			logChange(t, appID, false, at(b, 15+i*11))
		}
		var mu sync.Mutex
		var all []ServiceEventFact
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				facts, err := st.RecordObservedServiceState(ctx, running(appID, at(b, 90), at(b, 89), false))
				if err != nil {
					t.Errorf("record observed state: %v", err)
				}
				mu.Lock()
				all = append(all, facts...)
				mu.Unlock()
			}()
		}
		wg.Wait()
		if got := events(b, all); len(got) != 12 {
			t.Fatalf("concurrent passes recorded %d lifecycle facts (%v), want 12", len(got), got)
		}
	})
}

func TestSuspensionLogReportsEveryAction(t *testing.T) {
	st := newMemStore()
	n := 0
	exerciseSuspensionLog(t, st, func(t *testing.T, base time.Time) string {
		n++
		appID := fmt.Sprintf("srv-log-%d", n)
		if _, err := st.RecordObservedServiceState(context.Background(), running(appID, base, base, false)); err != nil {
			t.Fatal(err)
		}
		return appID
	}, func(_ *testing.T, appID string) int {
		st.mu.Lock()
		defer st.mu.Unlock()
		return len(st.suspensionChanges[appID])
	})
}

func TestPGSuspensionLogReportsEveryAction(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, err := st.CreateWorkspace(ctx, "suspension-log-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	n := 0
	exerciseSuspensionLog(t, st, func(t *testing.T, base time.Time) string {
		n++
		app, err := st.CreateApp(ctx, App{
			TenantID: tenant.ID, Name: fmt.Sprintf("log-%d-%s", n, stamp), Image: "nginx:1.27-alpine",
			Branch: "main", Port: 80, Replicas: 1, Tier: "free",
		})
		if err != nil {
			t.Fatalf("create app: %v", err)
		}
		if _, err := st.RecordObservedServiceState(ctx, running(app.ID, base, base, false)); err != nil {
			t.Fatal(err)
		}
		return app.ID
	}, func(t *testing.T, appID string) int {
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM service_suspension_changes WHERE app_id = $1`, appID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	})
}

// TestReplayWithNothingLoggedAppliesThePassAlone: the pass reads whether
// changes are logged before it waits for the checkpoint's lock, so another pass
// can have replayed them by the time it reads them (w21/065). It then has the
// pass's own observation to apply and nothing else.
func TestReplayWithNothingLoggedAppliesThePassAlone(t *testing.T) {
	obs := running("srv-empty", time.Now().UTC(), time.Now().UTC(), true)
	var applied []ObservedServiceState
	through, keep, err := replaySuspensionChanges(nil, obs,
		func() serviceCheckpoint { return serviceCheckpoint{Phase: string(appv1alpha1.PhaseRunning)} },
		func(o ObservedServiceState) error { applied = append(applied, o); return nil })
	if err != nil || through != 0 || keep != 0 || len(applied) != 1 || applied[0].Suspended != obs.Suspended || !applied[0].At.Equal(obs.At) {
		t.Fatalf("through %d, keep %d, err %v, applied %v; want the pass's own observation once and nothing replayed or kept", through, keep, err, applied)
	}
}
