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
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// unreachableCR is the App status the operator writes while an instance's node
// has stopped reporting and its pod is untouched (w9/m1192): a served release
// keeps phase Running, Ready=False with reason NodeUnreachable.
func unreachableCR(transitionedAt time.Time) *appv1alpha1.App {
	return readyCR(appv1alpha1.PhaseRunning, metav1.ConditionFalse, appv1alpha1.ReasonNodeUnreachable, transitionedAt)
}

// The operator's NodeUnreachable is a node loss for the fact type, and the
// only reason the unreachable-node hold applies to.
func TestObservedNodeUnreachableIsAHeldHardwareFailure(t *testing.T) {
	t0 := time.Date(2026, 12, 11, 8, 59, 39, 0, time.UTC)
	obs := observedServiceStateFor("srv-node", unreachableCR(t0), false)
	if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || !obs.NodeLost || !obs.NodeUnreachable || obs.ReasonCode != "" {
		t.Fatalf("NodeUnreachable observation = %+v, want an unhealthy node loss with no reason code", obs)
	}
	if got := failureFactType(obs); got != EventFactServerHardwareFailure {
		t.Fatalf("fact type = %s, want %s", got, EventFactServerHardwareFailure)
	}
	lost := observedServiceStateFor("srv-node", readyCR(appv1alpha1.PhaseRunning, metav1.ConditionFalse, appv1alpha1.ReasonNodeLost, t0), false)
	if !lost.NodeLost || lost.NodeUnreachable {
		t.Fatalf("NodeLost observation = %+v, want a node loss that is not held", lost)
	}

	for _, tc := range []struct {
		name     string
		obs      ObservedServiceState
		now      time.Time
		wantHeld bool
	}{
		{"just went unreachable", obs, t0.Add(2 * time.Second), true},
		{"one second before the toleration", obs, t0.Add(44 * time.Second), true},
		{"the toleration has passed", obs, t0.Add(45 * time.Second), false},
		{"lost for good", lost, t0.Add(2 * time.Second), false},
		{"no transition time to count from", func() ObservedServiceState { o := obs; o.ReadyTransitionAt = time.Time{}; return o }(), t0.Add(2 * time.Second), false},
		{"already suppressed by the debounce", suppressAvailability(obs), t0.Add(2 * time.Second), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, until := holdUnreachableNode(tc.obs, tc.now)
			wantUntil := time.Time{}
			if tc.wantHeld {
				wantUntil = t0.Add(45 * time.Second)
			}
			if held := !got.AvailabilityObserved && tc.obs.AvailabilityObserved; held != tc.wantHeld || !until.Equal(wantUntil) {
				t.Fatalf("held=%v until=%s, want held=%v until=%s", held, until, tc.wantHeld, wantUntil)
			}
			if tc.wantHeld && (!got.AvailabilitySuppressed || got.NodeLost || got.NodeUnreachable) {
				t.Fatalf("held observation = %+v, want availability suppressed and its conclusion cleared", got)
			}
		})
	}
}

// A held conclusion asks for a pass when its hold ends, so the outage is
// recorded then rather than a resync later, and a second held sighting before
// that pass schedules no other.
func TestUnreachableHoldSchedulesAPassWhenItEnds(t *testing.T) {
	defer func(d time.Duration) { nodeUnreachableHold = d }(nodeUnreachableHold)
	nodeUnreachableHold = 300 * time.Millisecond
	r := &Reconciler{Store: newMemStore(), kick: make(chan struct{}, 1), unhealthySince: map[string]time.Time{"srv-web": {}}}
	ctx := context.Background()
	cr := unreachableCR(time.Now())
	// pass observes cr now, as a reconcile pass does.
	pass := func() ObservedServiceState {
		obs := observedServiceStateFor("srv-web", cr, false)
		obs.At = time.Now()
		return r.guardServiceObservation(ctx, obs)
	}

	if got := pass(); got.AvailabilityObserved {
		t.Fatalf("a held pass recorded %+v", got)
	}
	if got := pass(); got.AvailabilityObserved {
		t.Fatalf("a second held pass recorded %+v", got)
	}
	select {
	case <-r.kick:
		t.Fatal("the recheck ran before the hold ended")
	case <-time.After(150 * time.Millisecond):
	}
	select {
	case <-r.kick:
	case <-time.After(2 * time.Second):
		t.Fatal("the hold scheduled no pass for its end")
	}
	select {
	case <-r.kick:
		t.Fatal("two held sightings scheduled two passes")
	case <-time.After(400 * time.Millisecond):
	}
	if got := pass(); !got.AvailabilityObserved || got.Availability != "unhealthy" || !got.NodeLost {
		t.Fatalf("the pass after the hold must record the node loss: %+v", got)
	}
}

// w9/m1192/t004, replayed through the reconciler's own guards against the real
// store: an instance whose node stopped reporting and came back with the same
// pod records nothing; one whose node was deleted, or whose pod Kubernetes
// replaced, or whose node stayed away past the toleration, records
// server_hardware_failure dated when it went down; a crash on a healthy node
// is still a prompt server_failed.
func TestPGUnreachableNodeHold(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 11, 8, 58, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	lostCR := func(sec int) *appv1alpha1.App {
		return readyCR(appv1alpha1.PhaseRunning, metav1.ConditionFalse, appv1alpha1.ReasonNodeLost, at(sec))
	}
	crashOnHealthyNode := readyCR(appv1alpha1.PhaseRunning, metav1.ConditionFalse, appv1alpha1.ReasonCrashLoopBackOff, at(60))

	type pass struct {
		sec int
		cr  *appv1alpha1.App
	}
	type fact struct {
		typ  ServiceEventFactType
		at   int
		pass int
	}
	for _, tc := range []struct {
		name   string
		passes []pass
		want   []fact
	}{
		// 2026-12-11: the instances recovered 12 to 31 s after their node went
		// Unknown, never restarted. Neither records a fact, nor sends an email.
		{"back with the same pod after 12 s", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {75, healthyCR(at(72))},
		}, nil},
		{"back with the same pod after 31 s", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {90, unreachableCR(at(60))}, {95, healthyCR(at(91))},
		}, nil},
		{"back one second inside the toleration", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {104, unreachableCR(at(60))}, {106, healthyCR(at(104))},
		}, nil},
		// The node object was deleted while held: lost for good at once,
		// dated when the instance went down.
		{"node deleted", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {80, lostCR(60)}, {200, healthyCR(at(190))},
		}, []fact{{EventFactServerHardwareFailure, 60, 80}, {EventFactServerAvailable, 190, 200}}},
		// Past the toleration the taint manager evicted the pod and a
		// replacement started elsewhere.
		{"pod replaced", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {100, unreachableCR(at(60))}, {106, lostCR(60)}, {140, healthyCR(at(130))},
		}, []fact{{EventFactServerHardwareFailure, 60, 106}, {EventFactServerAvailable, 130, 140}}},
		// Still unreachable when the hold ends: recorded on that pass, with no
		// further debounce tick, dated when it went down.
		{"unreachable past the toleration", []pass{
			{62, unreachableCR(at(60))}, {72, unreachableCR(at(60))}, {105, unreachableCR(at(60))}, {150, healthyCR(at(148))},
		}, []fact{{EventFactServerHardwareFailure, 60, 105}, {EventFactServerAvailable, 148, 150}}},
		// The service's own crash is not held: the debounce's second pass
		// records it.
		{"a real crash on a healthy node", []pass{
			{62, crashOnHealthyNode}, {72, crashOnHealthyNode}, {90, healthyCR(at(88))},
		}, []fact{{EventFactServerFailed, 60, 72}, {EventFactServerAvailable, 88, 90}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			r := &Reconciler{Store: st}
			record := func(p pass) []ServiceEventFact {
				t.Helper()
				obs := observedServiceStateFor(app.ID, p.cr, false)
				obs.At = at(p.sec)
				facts, err := st.RecordObservedServiceState(ctx, r.guardServiceObservation(ctx, obs))
				if err != nil {
					t.Fatalf("record :%d: %v", p.sec, err)
				}
				return facts
			}
			record(pass{5, healthyCR(at(0))})
			record(pass{35, healthyCR(at(0))})
			var got []fact
			for _, p := range tc.passes {
				for _, f := range record(p) {
					got = append(got, fact{f.Type, int(f.At.Sub(base) / time.Second), p.sec})
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("facts (type, at, pass) = %v, want %v", got, tc.want)
			}
		})
	}
}
