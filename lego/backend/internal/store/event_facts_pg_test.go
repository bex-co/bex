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
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A post-Running crash and its recovery, observed by the reconciler across
// many resync ticks, must land as exactly one server_failed + one
// server_available fact pair (ADR052 gap-register item 2 / w3/m78): the
// service_event_checkpoints diff — not any producer-side care — is what keeps
// a level-triggered 30s poll from re-emitting the same edge.
func TestPGObservedCrashEdgeEmitsExactlyOnePair(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "crash-edge-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	appCR := func(phase appv1alpha1.AppPhase, ready metav1.ConditionStatus, reason string) *appv1alpha1.App {
		cr := &appv1alpha1.App{}
		cr.Status.Phase = phase
		cr.Status.ActiveRevision = "rev-1"
		cr.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: ready, Reason: reason}}
		return cr
	}
	healthy := appCR(appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed")
	// A crash after Running routes the CR back through PhaseDeploying with a
	// CrashLoopBackOff Ready reason (app_controller's stuckPodMessage overlay);
	// there is no dedicated operator "was Ready, now failed" phase.
	crashed := appCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "CrashLoopBackOff")
	crashed.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 1, ExitCode: 3, FinishedAt: metav1.Now()}}

	var emitted []ServiceEventFact
	observe := func(cr *appv1alpha1.App, hasOpenDeploy bool, ticks int) {
		t.Helper()
		for i := 0; i < ticks; i++ {
			facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, hasOpenDeploy))
			if err != nil {
				t.Fatalf("record observed state: %v", err)
			}
			emitted = append(emitted, facts...)
		}
	}

	observe(healthy, false, 3) // baseline + steady healthy replays
	observe(crashed, false, 3) // the outage, re-observed across resyncs
	observe(healthy, false, 3) // the recovery, re-observed across resyncs

	var failed, available []ServiceEventFact
	for _, fact := range emitted {
		switch fact.Type {
		case EventFactServerFailed:
			failed = append(failed, fact)
		case EventFactServerAvailable:
			available = append(available, fact)
		default:
			t.Fatalf("unexpected fact %+v", fact)
		}
	}
	if len(failed) != 1 || len(available) != 1 {
		t.Fatalf("emitted %d server_failed + %d server_available, want exactly 1 + 1 (all: %+v)", len(failed), len(available), emitted)
	}
	if failed[0].ReasonCode != EventReasonNonZeroExit || failed[0].ExitCode == nil || *failed[0].ExitCode != 3 {
		t.Fatalf("server_failed = %+v, want the exit with status 3", failed[0])
	}

	// Both edges must be visible on the composed feed the outbound webhook
	// worker and PushWorker tail (tenant-filtered, same rows).
	rows, err := st.ListWebhookEvents(ctx, time.Time{}, "", time.Now().Add(time.Minute), []string{}, []string{tenant.ID}, 100)
	if err != nil {
		t.Fatalf("list webhook events: %v", err)
	}
	feed := map[string]int{}
	for _, row := range rows {
		if row.Source == EventSourceFact {
			feed[row.FactType]++
		}
	}
	if feed[string(EventFactServerFailed)] != 1 || feed[string(EventFactServerAvailable)] != 1 {
		t.Fatalf("feed fact counts = %v, want one server_failed and one server_available", feed)
	}

	// A rollout in progress is not an outage: Ready=False with an ordinary
	// progress reason under an open deploy must not emit server_failed.
	progressing := appCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "RolloutProgressing")
	facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, progressing, true))
	if err != nil {
		t.Fatalf("record progressing state: %v", err)
	}
	if len(facts) != 0 {
		t.Fatalf("open-deploy rollout progress emitted %+v, want none", facts)
	}
}

// TestPGAvailabilityEdgesCarryTheReadyTransitionTime is w4/196: an outage
// users saw as ~45 s read as 13 s because both edges were stamped with the
// pass that noticed them. Each edge now carries the operator's Ready
// transition — unless that would predate the state it leaves.
func TestPGAvailabilityEdgesCarryTheReadyTransitionTime(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "edge-time-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-" + stamp, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	base := time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	record := func(obsAt time.Time, availability string, transition time.Time) []ServiceEventFact {
		t.Helper()
		obs := ObservedServiceState{AppID: app.ID, At: obsAt, ServicePhase: string(appv1alpha1.PhaseRunning),
			Availability: availability, AvailabilityObserved: true, ReadyTransitionAt: transition}
		if availability == "unhealthy" {
			obs.ReasonCode = EventReasonReadinessFailed
		}
		facts, err := st.RecordObservedServiceState(ctx, obs)
		if err != nil {
			t.Fatalf("record: %v", err)
		}
		return facts
	}

	record(at(10), "healthy", at(5)) // baseline
	// Ready flipped False at :68; the debounced edge is emitted at :106.
	failed := record(at(106), "unhealthy", at(68))
	if len(failed) != 1 || !failed[0].At.Equal(at(68)) {
		t.Fatalf("server_failed = %+v, want one edge stamped at the :68 Ready transition", failed)
	}
	// Ready flipped True at :113; noticed at :119.
	available := record(at(119), "healthy", at(113))
	if len(available) != 1 || !available[0].At.Equal(at(113)) {
		t.Fatalf("server_available = %+v, want one edge stamped at the :113 Ready transition", available)
	}

	// A transition older than the state it leaves (Ready's time moves on
	// status flips only) never backdates an edge, nor does a future one.
	if f := record(at(200), "unhealthy", at(100)); len(f) != 1 || !f[0].At.Equal(at(200)) {
		t.Fatalf("stale transition: %+v, want the observation time", f)
	}
	if f := record(at(300), "healthy", at(400)); len(f) != 1 || !f[0].At.Equal(at(300)) {
		t.Fatalf("future transition: %+v, want the observation time", f)
	}
}

// w5/m113 (w4/200): a readiness loss flips Ready=False and the phase back to
// Deploying in one status write, and the reconciler's first unhealthy pass is
// debounced — availability unseen, phase change recorded. That write must not
// become the floor the failure edge is ordered after, or server_failed lands a
// resync late. Replayed through the reconciler's own guards.
func TestPGFailureEdgeOutlivesTheDebouncedPhaseWrite(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	base := time.Date(2026, 10, 5, 6, 56, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	r := &Reconciler{Store: st}
	pass := func(sec int, cr *appv1alpha1.App, hasOpenDeploy bool) []ServiceEventFact {
		t.Helper()
		obs := observedServiceStateFor(app.ID, cr, hasOpenDeploy)
		obs.At = at(sec)
		facts, err := st.RecordObservedServiceState(ctx, r.guardServiceObservation(ctx, obs))
		if err != nil {
			t.Fatalf("record :%d: %v", sec, err)
		}
		return facts
	}

	pass(5, healthyCR(at(0)), false)
	pass(35, healthyCR(at(0)), false)
	// Readiness lost at :62, as reportRolloutProgress writes it.
	lost := readyCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "RolloutProgressing", at(62))
	if f := pass(65, lost, false); len(f) != 0 {
		t.Fatalf("debounced pass emitted %+v", f)
	}
	if f := pass(95, lost, false); len(f) != 1 || f[0].Type != EventFactServerFailed || !f[0].At.Equal(at(62)) {
		t.Fatalf("server_failed = %+v, want one edge at the :62 Ready transition", f)
	}
	if f := pass(125, healthyCR(at(120)), false); len(f) != 1 || f[0].Type != EventFactServerAvailable || !f[0].At.Equal(at(120)) {
		t.Fatalf("server_available = %+v, want one edge at the :120 Ready transition", f)
	}

	// A write no guard suppressed still moves the floor. A deploy's rollout
	// flips Ready=False at :198 and stays undecided; when its pods crash at
	// :250, Ready's transition time is still the rollout start, which must not
	// become the outage's start.
	pass(200, readyCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "RolloutProgressing", at(198)), true)
	pass(260, crashedCR(at(198)), true)
	if f := pass(290, crashedCR(at(198)), true); len(f) != 1 || f[0].Type != EventFactServerFailed || !f[0].At.Equal(at(290)) {
		t.Fatalf("server_failed = %+v, want one edge at the :290 observation, not the :198 rollout start", f)
	}

	contradictory := ObservedServiceState{AppID: app.ID, At: at(300), AvailabilityObserved: true, AvailabilitySuppressed: true, Availability: "healthy"}
	if _, err := st.RecordObservedServiceState(ctx, contradictory); err == nil {
		t.Fatal("a pass both observed and suppressed was recorded")
	}
}

// w5/083: a crash under an open deploy is dated when the serving revision
// stopped, never before the rollout began. The first pass to see the rollout
// is already the debounced crash, so no earlier write floors the edge, and
// Ready's transition (the rollout start, :198) is the other clock on the CR.
func TestPGOpenDeployCrashIsDatedWhenServingStopped(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 10, 6, 6, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	// crashed is the CR a rollout that began at :198 shows once its pods crash,
	// with Serving as the operator's observeServingRevision last wrote it.
	crashed := func(serving *metav1.Condition) *appv1alpha1.App {
		cr := crashedCR(at(198))
		cr.Generation = 2
		if serving != nil {
			cr.Status.Conditions = append(cr.Status.Conditions, *serving)
		}
		return cr
	}
	servingStopped := func(sec int, generation int64) *metav1.Condition {
		return &metav1.Condition{Type: appv1alpha1.ConditionServing, Status: metav1.ConditionFalse,
			Reason: appv1alpha1.ReasonServingRevisionUnavailable, LastTransitionTime: metav1.NewTime(at(sec)), ObservedGeneration: generation}
	}
	for _, tc := range []struct {
		name    string
		serving *metav1.Condition
		want    time.Time
	}{
		// A RollingUpdate keeps the old pods serving until they die mid-rollout.
		{"rolling update", servingStopped(250, 2), at(250)},
		// A Recreate rollout (a disk-backed service) stops the old pod first.
		{"recreate", servingStopped(198, 2), at(198)},
		// No recorded stop: Ready's time, so the stale guard keeps a clock.
		{"no serving stop", nil, at(198)},
		// A stop observed for an earlier generation says nothing about this one.
		{"serving from an older generation", servingStopped(250, 1), at(198)},
		// A stop carried over from before the rollout is older than the healthy
		// checkpoint at :170: alone it would date the crash before the rollout
		// and make the stale guard refuse it.
		{"stop carried over from before the rollout", servingStopped(150, 2), at(198)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			r := &Reconciler{Store: st}
			pass := func(sec int, cr *appv1alpha1.App, hasOpenDeploy bool) []ServiceEventFact {
				t.Helper()
				obs := observedServiceStateFor(app.ID, cr, hasOpenDeploy)
				obs.At = at(sec)
				facts, err := st.RecordObservedServiceState(ctx, r.guardServiceObservation(ctx, obs))
				if err != nil {
					t.Fatalf("record :%d: %v", sec, err)
				}
				return facts
			}
			pass(175, healthyCR(at(170)), false)
			pass(180, healthyCR(at(170)), false)
			if f := pass(260, crashed(tc.serving), true); len(f) != 0 {
				t.Fatalf("debounced pass emitted %+v", f)
			}
			if f := pass(290, crashed(tc.serving), true); len(f) != 1 || f[0].Type != EventFactServerFailed || !f[0].At.Equal(tc.want) {
				t.Fatalf("server_failed = %+v, want one edge at %s", f, tc.want.Format("15:04:05"))
			}
		})
	}
}

// The datastore twin of TestPGAvailabilityEdgesCarryTheReadyTransitionTime.
func TestPGDatastoreAvailabilityEdgesCarryTheReadyTransitionTime(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "ds-edge-time-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })

	base := time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	record := func(obsAt time.Time, availability string, transition time.Time) []DatastoreEventFact {
		t.Helper()
		obs := ObservedDatastoreState{DatastoreID: "dpg-edge" + stamp, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres,
			Phase: "running", Availability: availability, AvailabilityObserved: true, At: obsAt, ReadyTransitionAt: transition}
		if availability == "unhealthy" {
			obs.ReasonCode = EventReasonReadinessFailed
		}
		facts, err := st.RecordObservedDatastoreState(ctx, obs)
		if err != nil {
			t.Fatalf("record: %v", err)
		}
		return facts
	}
	record(at(10), "healthy", at(5))
	if f := record(at(106), "unhealthy", at(68)); len(f) != 1 || !f[0].At.Equal(at(68)) {
		t.Fatalf("unavailable edge = %+v, want it at the :68 transition", f)
	}
	if f := record(at(119), "healthy", at(113)); len(f) != 1 || !f[0].At.Equal(at(113)) {
		t.Fatalf("available edge = %+v, want it at the :113 transition", f)
	}
	if f := record(at(200), "unhealthy", at(100)); len(f) != 1 || !f[0].At.Equal(at(200)) {
		t.Fatalf("stale transition: %+v, want the observation time", f)
	}
}

// The datastore twin of TestPGFailureEdgeOutlivesTheDebouncedPhaseWrite: a
// Database that loses its only instance reports Ready → Provisioning, and the
// debounced first pass still records that phase.
func TestPGDatastoreFailureEdgeOutlivesTheDebouncedPhaseWrite(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	name := fmt.Sprintf("dpg-debounce%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_observed_checkpoints WHERE datastore_id = $1`, name)
	})

	base := time.Date(2026, 10, 5, 6, 56, 0, 0, time.UTC)
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	r := &Reconciler{Store: st}
	pass := func(sec int, db *appv1alpha1.Database) []DatastoreEventFact {
		t.Helper()
		db.Name, db.Labels = name, map[string]string{LabelTenant: tenant.ID}
		obs, ok := observedDatabaseStateFor(db)
		if !ok {
			t.Fatal("database not attributable")
		}
		obs.At = at(sec)
		facts, err := st.RecordObservedDatastoreState(ctx, r.guardDatastoreObservation(ctx, obs))
		if err != nil {
			t.Fatalf("record :%d: %v", sec, err)
		}
		return facts
	}

	pass(5, readyDatabase(at(0)))
	pass(35, readyDatabase(at(0)))
	if f := pass(65, downDatabase(at(62))); len(f) != 0 {
		t.Fatalf("debounced pass emitted %+v", f)
	}
	if f := pass(95, downDatabase(at(62))); len(f) != 1 || f[0].Type != DatastoreFactPostgresUnavailable || !f[0].At.Equal(at(62)) {
		t.Fatalf("unavailable edge = %+v, want one at the :62 Ready transition", f)
	}
	if f := pass(125, readyDatabase(at(120))); len(f) != 1 || f[0].Type != DatastoreFactPostgresAvailable || !f[0].At.Equal(at(120)) {
		t.Fatalf("available edge = %+v, want one at the :120 Ready transition", f)
	}
}

// TestPGWakeRecordsOnlyItsLifecycleFact is w4/m230 against the real
// checkpoint and the composed feed the webhook worker and PushWorker tail: an
// idle wake (slow or fast) and a user Resume, observed through the startup
// phase the operator reports (Deploying, Ready=False/RolloutProgressing, no
// deploy row), record only service_woken / service_resumed — so no "Service
// recovered" push or server_available webhook can be produced. A wake that
// crash-loops records server_failed, which its recovery pairs with, and a
// running service going unready without a deploy still pages.
func TestPGWakeRecordsOnlyItsLifecycleFact(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "wake-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })

	running := readyCR(appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed", time.Time{})
	starting := readyCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "RolloutProgressing", time.Time{})
	crashing := readyCR(appv1alpha1.PhaseDeploying, metav1.ConditionFalse, "CrashLoopBackOff", time.Time{})
	asleep := readyCR(appv1alpha1.PhaseHibernated, metav1.ConditionFalse, "AutoHibernated", time.Time{})
	suspended := readyCR(appv1alpha1.PhaseHibernated, metav1.ConditionFalse, "Suspended", time.Time{})
	suspended.Spec.Suspended = true

	for _, tc := range []struct {
		name     string
		sequence []*appv1alpha1.App
		want     []ServiceEventFactType
	}{
		{"slow wake", []*appv1alpha1.App{running, asleep, starting, starting, starting, running},
			[]ServiceEventFactType{EventFactServiceHibernated, EventFactServiceWoken}},
		{"fast wake", []*appv1alpha1.App{running, asleep, running},
			[]ServiceEventFactType{EventFactServiceHibernated, EventFactServiceWoken}},
		{"user resume", []*appv1alpha1.App{running, suspended, starting, starting, running},
			[]ServiceEventFactType{EventFactServiceSuspended, EventFactServiceResumed}},
		{"failed wake", []*appv1alpha1.App{running, asleep, crashing, crashing, running},
			[]ServiceEventFactType{EventFactServiceHibernated, EventFactServerFailed, EventFactServiceWoken, EventFactServerAvailable}},
		{"running unready without a deploy", []*appv1alpha1.App{running, starting, starting, running},
			[]ServiceEventFactType{EventFactServerFailed, EventFactServerAvailable}},
		{"failure spanning a sleep", []*appv1alpha1.App{running, crashing, asleep, starting, running},
			[]ServiceEventFactType{EventFactServerFailed, EventFactServiceHibernated, EventFactServiceWoken, EventFactServerAvailable}},
		// w4/350: a service that never served has no availability to lose, so
		// its first healthy pass is no recovery.
		{"first deploy crash-looping, then fixed", []*appv1alpha1.App{starting, crashing, crashing, running}, nil},
		{"crash-looping from the first pass", []*appv1alpha1.App{crashing, starting, starting, running}, nil},
		{"never served, then a real outage", []*appv1alpha1.App{starting, crashing, running, crashing, running},
			[]ServiceEventFactType{EventFactServerFailed, EventFactServerAvailable}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{
				TenantID: tenant.ID, Name: fmt.Sprintf("wake-%d", time.Now().UnixNano()), Image: "python:3.13-alpine",
				Branch: "main", Port: 8000, Replicas: 1, Tier: "free",
			})
			if err != nil {
				t.Fatalf("create app: %v", err)
			}
			var got []ServiceEventFactType
			for _, cr := range tc.sequence {
				facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, false))
				if err != nil {
					t.Fatalf("record observed state: %v", err)
				}
				got = append(got, factTypes(facts)...)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("facts = %v, want %v", got, tc.want)
			}

			rows, err := st.ListWebhookEvents(ctx, time.Time{}, "", time.Now().Add(time.Minute), []string{}, []string{tenant.ID}, 100)
			if err != nil {
				t.Fatalf("list webhook events: %v", err)
			}
			feed, want := map[string]int{}, map[string]int{}
			for _, row := range rows {
				if row.Source == EventSourceFact && row.AppID == app.ID {
					feed[row.FactType]++
				}
			}
			for _, typ := range tc.want {
				want[string(typ)]++
			}
			if fmt.Sprint(feed) != fmt.Sprint(want) {
				t.Fatalf("feed facts = %v, want %v", feed, want)
			}
		})
	}
}

// TestPGWokenCarriesTheReadyTransition: through the real checkpoint, the
// wake is stamped when its instance went Ready, not when a pass noticed.
func TestPGWokenCarriesTheReadyTransition(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "woken-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "woken-" + stamp, Image: "python:3.13-alpine", Branch: "main", Port: 8000, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	record := func(cr *appv1alpha1.App) []ServiceEventFact {
		t.Helper()
		facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, false))
		if err != nil {
			t.Fatalf("record observed state: %v", err)
		}
		return facts
	}
	record(readyCR(appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed", time.Time{}))
	record(readyCR(appv1alpha1.PhaseHibernated, metav1.ConditionFalse, "AutoHibernated", time.Time{}))
	time.Sleep(5 * time.Millisecond)
	readyAt := time.Now().UTC()
	time.Sleep(5 * time.Millisecond)
	facts := record(readyCR(appv1alpha1.PhaseRunning, metav1.ConditionTrue, "Deployed", readyAt))
	if len(facts) != 1 || facts[0].Type != EventFactServiceWoken || !facts[0].At.Equal(readyAt) {
		t.Fatalf("facts = %+v, want one service_woken at the Ready transition %s", facts, readyAt)
	}
}

// TestPGFirstUnhealthyObservationIsNoBaselineToRecoverFrom is w4/350 through
// the checkpoint row's insert: a service whose very first observation is
// unhealthy has lost nothing, so its first healthy pass records no recovery.
func TestPGFirstUnhealthyObservationIsNoBaselineToRecoverFrom(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	var got []ServiceEventFactType
	for _, obs := range []ObservedServiceState{
		{At: wakeEpoch, ServicePhase: "Deploying", Availability: "unhealthy", AvailabilityObserved: true, ReasonCode: EventReasonReadinessFailed, ConcreteFailure: true},
		{At: wakeEpoch.Add(30 * time.Second), ServicePhase: "Running", Availability: "healthy", AvailabilityObserved: true},
	} {
		obs.AppID = app.ID
		facts, err := st.RecordObservedServiceState(ctx, obs)
		if err != nil {
			t.Fatalf("record observed state: %v", err)
		}
		got = append(got, factTypes(facts)...)
	}
	if len(got) != 0 {
		t.Fatalf("a service whose first observation was unhealthy recorded %v", got)
	}
}

// w37/055: a service deleted between the reconciler's read of the desired
// rows and its write-back took its checkpoint with it, and the baseline written
// in its place was refused by service_event_checkpoints_app_id_fkey: bex-api
// logged "controlplane: record observed service state <srv>: ... (SQLSTATE
// 23503)", 16 times in 40 hours on production, each within half a second of
// the service's deletion. That pass records nothing and logs nothing now,
// and a store that cannot write still logs the failure.
func TestPGObservingADeletedServiceRecordsNothing(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	cr := &appv1alpha1.App{}
	cr.Status.Phase = appv1alpha1.PhaseRunning
	cr.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Deployed"}}
	r := &Reconciler{Store: st}
	r.recordObservations(ctx, DesiredApp{App: row}, cr, nil) // the checkpoint's baseline
	if err := st.DeleteApp(ctx, row.ID); err != nil {
		t.Fatalf("delete app: %v", err)
	}

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	r.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
	if logged.Len() != 0 {
		t.Fatalf("observing a deleted service logged:\n%s", logged.String())
	}
	if facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(row.ID, cr, false)); err != nil || len(facts) != 0 {
		t.Fatalf("RecordObservedServiceState(deleted service) = %v, %v; want nothing recorded and no error", facts, err)
	}

	closed, err := pgxpool.New(ctx, os.Getenv("BEX_TEST_DB_URI"))
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	(&Reconciler{Store: NewPGStore(closed)}).recordObservations(ctx, DesiredApp{App: row}, cr, nil)
	if want := "controlplane: record observed service state " + row.ID + ": "; !strings.Contains(logged.String(), want) {
		t.Fatalf("a store that cannot write logged:\n%s\nwant a line with %q", logged.String(), want)
	}
}

// TestPGQuickSuspendPairListsResumeOnTop is w4/555: a Suspend undone before
// the service stopped is reported by the pass that sees the Resume, yet the
// feed, newest first, must read service_resumed above service_suspended, each
// at its own moment — the suspension when the checkpoint first recorded it.
func TestPGQuickSuspendPairListsResumeOnTop(t *testing.T) {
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
	tenant, err := st.CreateWorkspace(ctx, "quick-suspend-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "quick-suspend-" + stamp, Image: "nginx:1.27-alpine",
		Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	for _, pass := range []struct {
		offset    time.Duration
		suspended bool
	}{{0, false}, {time.Second, true}, {16 * time.Second, false}} {
		if _, err := st.RecordObservedServiceState(ctx, ObservedServiceState{
			AppID: app.ID, At: base.Add(pass.offset), ServicePhase: string(appv1alpha1.PhaseRunning),
			Suspended: pass.suspended, Availability: "healthy", AvailabilityObserved: true,
		}); err != nil {
			t.Fatalf("record observed state: %v", err)
		}
	}

	rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{
		FactTypes: []string{string(EventFactServiceSuspended), string(EventFactServiceResumed)},
	})
	if err != nil {
		t.Fatalf("list service events: %v", err)
	}
	if len(rows) != 2 || rows[0].FactType != string(EventFactServiceResumed) || rows[1].FactType != string(EventFactServiceSuspended) {
		t.Fatalf("feed = %+v, want service_resumed above service_suspended", rows)
	}
	if !rows[0].At.Equal(base.Add(16*time.Second)) || !rows[1].At.Equal(base.Add(time.Second)) {
		t.Fatalf("resumed at %v, suspended at %v; want %v and %v", rows[0].At, rows[1].At, base.Add(16*time.Second), base.Add(time.Second))
	}
}

// TestPGAFailedResumeLogsTheUsersSuspenderBack is w5/203 through the
// service_event_facts CHECK: the suspender_added a resume deploy that did not
// go live logs, with `user` as its reason, is admitted, listed as the newest
// suspender event, and logged once however often the settle retries.
func TestPGAFailedResumeLogsTheUsersSuspenderBack(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("web-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	for range 2 {
		if _, err := st.InsertServiceEventFact(ctx, ResumeKeptHoldFact(app.ID, "7", core.SuspenderUser, at)); err != nil {
			t.Fatalf("insert the user's suspender: %v", err)
		}
	}
	rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{FactTypes: []string{string(EventFactSuspenderAdded)}})
	if err != nil {
		t.Fatalf("list service events: %v", err)
	}
	if len(rows) != 1 || rows[0].ReasonCode != "user" || !rows[0].At.Equal(at) {
		t.Fatalf("feed = %+v, want one suspender_added with reason user at %v", rows, at)
	}
}

// TestPGCronRunOOMMemoryLimitRoundTrip is w22/m848: recordCronRunFacts persists
// CronRun.MemoryLimit into service_event_facts.memory_limit, ListServiceEvents
// and GetServiceEvent both return it, and pre-migration OOM rows written
// without the column decode cleanly with "".
func TestPGCronRunOOMMemoryLimitRoundTrip(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID,
		Name:     fmt.Sprintf("cron-%d", time.Now().UnixNano()),
		Image:    "busybox",
		Branch:   "main",
		Tier:     "standard",
		Type:     appv1alpha1.TypeCronJob,
	})
	if err != nil {
		t.Fatalf("create cron app: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Second)

	// Reconciler projects an OOM-killed CronRun with its captured memory limit
	// and a non-OOM failed run without one.
	rec := &Reconciler{Store: st}
	rec.recordCronRunFactsWithImage(ctx, app.ID, []appv1alpha1.CronRun{
		{
			Name:          "nightly-oom",
			StartedAt:     base.Add(-2 * time.Minute).Format(time.RFC3339),
			FinishedAt:    base.Add(-1 * time.Minute).Format(time.RFC3339),
			Status:        appv1alpha1.CronRunFailed,
			FailureReason: appv1alpha1.CronRunReasonOOMKilled,
			ExitCode:      new(int32(137)),
			MemoryLimit:   "2Gi",
		},
		{
			Name:          "nightly-exit",
			StartedAt:     base.Add(-4 * time.Minute).Format(time.RFC3339),
			FinishedAt:    base.Add(-3 * time.Minute).Format(time.RFC3339),
			Status:        appv1alpha1.CronRunFailed,
			FailureReason: appv1alpha1.CronRunReasonNonZeroExit,
			ExitCode:      new(int32(1)),
		},
	}, "")

	// Simulate a pre-migration OOM row written without memory_limit (column default '').
	legacySourceKey := cronRunSourceKey(app.ID, "nightly-legacy", cronRunEnded)
	if _, err := st.Pool.Exec(ctx, `
		INSERT INTO service_event_facts (source_key, app_id, fact_type, at, status, reason_code, exit_code, run_id)
		VALUES ($1, $2, 'cron_job_run_ended', $3, 'failed', 'oom_killed', 137, $4)`,
		legacySourceKey, app.ID, base.Add(-5*time.Minute), ids.Derive(ids.CronRun, "nightly-legacy")); err != nil {
		t.Fatalf("insert pre-migration OOM fact: %v", err)
	}

	rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{
		FactTypes: []string{string(EventFactCronRunEnded)},
	})
	if err != nil {
		t.Fatalf("list cron_job_run_ended: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d cron_job_run_ended rows, want 3: %+v", len(rows), rows)
	}

	// Newest first: nightly-oom (2Gi), nightly-exit (""), nightly-legacy ("").
	if rows[0].ReasonCode != EventReasonOOMKilled || rows[0].FactMemoryLimit != "2Gi" {
		t.Fatalf("oom row = %+v, want oom_killed with FactMemoryLimit 2Gi", rows[0])
	}
	if rows[1].ReasonCode != EventReasonNonZeroExit || rows[1].FactMemoryLimit != "" {
		t.Fatalf("non-oom row = %+v, want non_zero_exit with empty FactMemoryLimit", rows[1])
	}
	if rows[2].ReasonCode != EventReasonOOMKilled || rows[2].FactMemoryLimit != "" {
		t.Fatalf("legacy row = %+v, want oom_killed with empty FactMemoryLimit", rows[2])
	}

	// GetServiceEvent (webhook hydration) returns identical FactMemoryLimit.
	for i, want := range []string{"2Gi", "", ""} {
		got, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, rows[i].Key))
		if err != nil {
			t.Fatalf("GetServiceEvent[%d]: %v", i, err)
		}
		if got.Event.FactMemoryLimit != want {
			t.Fatalf("GetServiceEvent[%d].FactMemoryLimit = %q, want %q", i, got.Event.FactMemoryLimit, want)
		}
	}
}

// TestPGCronRunImagePullFailedRoundTrip is w35/m932: a pull-failed cron run
// persists started, cron_job_run_ended (reason_code=image_pull_backoff), and
// one image_pull_failed fact carrying image + cause message. All reads
// (ListServiceEvents, GetServiceEvent, ListWebhookEvents with ReasonCode,
// AlertFactMessages, and ListCronRunRecords) see the exact expected shapes,
// and replaying recordCronRunFactsWithImage never duplicates rows.
func TestPGCronRunImagePullFailedRoundTrip(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	const img = "docker.io/acme/cron:missing"
	app, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID,
		Name:     fmt.Sprintf("cron-pull-%d", time.Now().UnixNano()),
		Image:    img,
		Branch:   "main",
		Tier:     "starter",
		Type:     appv1alpha1.TypeCronJob,
	})
	if err != nil {
		t.Fatalf("create cron app: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Second)
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound,
		appv1alpha1.DeployReasonParam{Name: "image", Value: img})
	run := appv1alpha1.CronRun{
		Name:           "nightly-pull-200",
		StartedAt:      base.Add(-2 * time.Minute).Format(time.RFC3339),
		FinishedAt:     base.Add(-30 * time.Second).Format(time.RFC3339),
		Status:         appv1alpha1.CronRunFailed,
		FailureReason:  appv1alpha1.CronRunReasonImagePullFailed,
		FailureMessage: cause,
		Image:          img,
	}

	rec := &Reconciler{Store: st}
	rec.recordCronRunFactsWithImage(ctx, app.ID, []appv1alpha1.CronRun{run}, img)
	// Replay must be idempotent.
	rec.recordCronRunFactsWithImage(ctx, app.ID, []appv1alpha1.CronRun{run}, img)

	pullRows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{
		FactTypes: []string{string(EventFactImagePullFailed)},
	})
	if err != nil || len(pullRows) != 1 {
		t.Fatalf("list image_pull_failed = %+v (%v), want 1 row", pullRows, err)
	}
	if pullRows[0].Image != img || pullRows[0].ImagePullMessage != cause ||
		pullRows[0].ReasonCode != EventReasonImagePullBackoff ||
		pullRows[0].FactRunID != ids.Derive(ids.CronRun, run.Name) {
		t.Fatalf("image_pull_failed row = %+v", pullRows[0])
	}
	gotPull, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, pullRows[0].Key))
	if err != nil || gotPull.Event.Image != img || gotPull.Event.ImagePullMessage != cause {
		t.Fatalf("GetServiceEvent(image_pull_failed) = %+v (%v)", gotPull, err)
	}

	endedRows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{
		FactTypes: []string{string(EventFactCronRunEnded)},
	})
	if err != nil || len(endedRows) != 1 || endedRows[0].FactStatus != EventStatusFailed ||
		endedRows[0].ReasonCode != EventReasonImagePullBackoff {
		t.Fatalf("list cron_job_run_ended = %+v (%v), want 1 failed image_pull_backoff row", endedRows, err)
	}

	// ListWebhookEvents exposes ReasonCode on service_event_facts rows so
	// AlertEmailWorker suppresses the duplicate generic cron_failed email,
	// while AlertFactMessages returns the cause for image_pull_failed.
	whRows, err := st.ListWebhookEvents(ctx, time.Time{}, "", time.Now().UTC().Add(time.Minute), []string{}, []string{tenant.ID}, 50)
	if err != nil {
		t.Fatalf("ListWebhookEvents: %v", err)
	}
	var seenEnded, seenPull *WebhookEventRow
	for i := range whRows {
		if whRows[i].AppID != app.ID {
			continue
		}
		switch whRows[i].FactType {
		case string(EventFactCronRunEnded):
			seenEnded = &whRows[i]
		case string(EventFactImagePullFailed):
			seenPull = &whRows[i]
		}
	}
	if seenEnded == nil || seenEnded.ReasonCode != EventReasonImagePullBackoff || seenEnded.Status != EventStatusFailed {
		t.Fatalf("webhook cron_job_run_ended = %+v, want failed with ReasonCode image_pull_backoff", seenEnded)
	}
	if seenPull == nil || seenPull.ReasonCode != EventReasonImagePullBackoff {
		t.Fatalf("webhook image_pull_failed = %+v, want ReasonCode image_pull_backoff", seenPull)
	}
	msgs, err := st.AlertFactMessages(ctx, []WebhookEventRow{*seenPull})
	if err != nil || msgs[seenPull.Key] != cause {
		t.Fatalf("AlertFactMessages = %v (%v), want %q", msgs, err, cause)
	}

	// Cron run history rebuilds exactly one failed run (never duplicated by the
	// sibling image_pull_failed fact).
	hist, err := st.ListCronRunRecords(ctx, app.ID, "", nil, 10)
	if err != nil || len(hist) != 1 || hist[0].ID != ids.Derive(ids.CronRun, run.Name) || hist[0].Status != EventStatusFailed {
		t.Fatalf("ListCronRunRecords = %+v (%v), want 1 failed run", hist, err)
	}
}

// TestPGJobRunEndedFailureDetailsRoundTrip is w38/m1052: failed job_run_ended
// facts persist ReasonCode, ExitCode, MemoryLimit, and eviction Message; both
// ListServiceEvents and GetServiceEvent (webhook hydration) return identical
// details, and legacy rows written without failure metadata decode cleanly.
func TestPGJobRunEndedFailureDetailsRoundTrip(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	app, err := st.CreateApp(ctx, App{
		TenantID: tenant.ID,
		Name:     fmt.Sprintf("web-%d", time.Now().UnixNano()),
		Image:    "busybox",
		Branch:   "main",
		Port:     80,
		Replicas: 1,
		Tier:     "starter",
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Second)
	const evictMsg = "Size of ephemeral filesystem exceeded the limit of 1GB."
	facts := []ServiceEventFact{
		{
			SourceKey:   JobRunEndedKey("job-oom"),
			AppID:       app.ID,
			Type:        EventFactJobRunEnded,
			At:          base.Add(-1 * time.Minute),
			Status:      EventStatusFailed,
			ReasonCode:  EventReasonOOMKilled,
			ExitCode:    new(int32(137)),
			MemoryLimit: "2Gi",
		},
		{
			SourceKey:  JobRunEndedKey("job-evict"),
			AppID:      app.ID,
			Type:       EventFactJobRunEnded,
			At:         base.Add(-2 * time.Minute),
			Status:     EventStatusFailed,
			ReasonCode: EventReasonEvicted,
			Message:    evictMsg,
		},
		{
			SourceKey:  JobRunEndedKey("job-exit"),
			AppID:      app.ID,
			Type:       EventFactJobRunEnded,
			At:         base.Add(-3 * time.Minute),
			Status:     EventStatusFailed,
			ReasonCode: EventReasonNonZeroExit,
			ExitCode:   new(int32(42)),
		},
		{
			SourceKey:  JobRunEndedKey("job-timeout"),
			AppID:      app.ID,
			Type:       EventFactJobRunEnded,
			At:         base.Add(-4 * time.Minute),
			Status:     EventStatusFailed,
			ReasonCode: EventReasonTimedOut,
		},
		{
			SourceKey: JobRunEndedKey("job-legacy"),
			AppID:     app.ID,
			Type:      EventFactJobRunEnded,
			At:        base.Add(-5 * time.Minute),
			Status:    EventStatusFailed,
		},
	}
	for _, f := range facts {
		if _, err := st.InsertServiceEventFact(ctx, f); err != nil {
			t.Fatalf("insert %s: %v", f.SourceKey, err)
		}
	}

	rows, err := st.ListServiceEvents(ctx, app.ID, tenant.ID, ServiceEventFilter{
		FactTypes: []string{string(EventFactJobRunEnded)},
	})
	if err != nil {
		t.Fatalf("list job_run_ended: %v", err)
	}
	if len(rows) != len(facts) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(facts), rows)
	}
	checkRow := func(label string, r ServiceEventRow, want ServiceEventFact) {
		t.Helper()
		if r.ReasonCode != want.ReasonCode || r.FactMemoryLimit != want.MemoryLimit || r.JobEvictionReason != want.Message {
			t.Fatalf("%s = reason %q mem %q evict %q, want %q %q %q", label, r.ReasonCode, r.FactMemoryLimit, r.JobEvictionReason, want.ReasonCode, want.MemoryLimit, want.Message)
		}
		if (r.FactExitCode == nil) != (want.ExitCode == nil) || (want.ExitCode != nil && *r.FactExitCode != *want.ExitCode) {
			t.Fatalf("%s exitCode = %v, want %v", label, r.FactExitCode, want.ExitCode)
		}
	}
	for i, want := range facts {
		checkRow(fmt.Sprintf("list[%d]", i), rows[i], want)
		got, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, rows[i].Key))
		if err != nil {
			t.Fatalf("GetServiceEvent[%d]: %v", i, err)
		}
		checkRow(fmt.Sprintf("get[%d]", i), got.Event, want)
	}
}
