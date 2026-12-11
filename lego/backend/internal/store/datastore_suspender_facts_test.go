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
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/m1013 t003: the platform suspending a Postgres or lifting its suspension
// records one suspender_added or suspender_removed fact with the suspender as
// its actor; its owner's own suspend and resume, and the owner's resume of a
// storage-full suspension, record none here (they are audit rows).

// suspendableDatabase is a Ready Database at generation, suspended or running,
// carrying the given platform marks.
func suspendableDatabase(name, workspace string, generation int64, suspended bool, marks ...string) *appv1alpha1.Database {
	db := readyDatabase(time.Now().Add(-2 * time.Hour))
	db.Name = name
	db.Labels = map[string]string{LabelTenant: workspace}
	db.Generation = generation
	db.Spec.Suspended = suspended
	db.Annotations = map[string]string{}
	for _, mark := range marks {
		db.Annotations[mark] = "2026-12-11T10:00:00Z"
	}
	return db
}

type suspenderEdge struct {
	typ   DatastoreEventFactType
	actor string
}

func suspenderEdgesOf(facts []DatastoreEventFact) []suspenderEdge {
	var out []suspenderEdge
	for _, fact := range facts {
		if fact.Type == DatastoreFactSuspenderAdded || fact.Type == DatastoreFactSuspenderRemoved {
			out = append(out, suspenderEdge{fact.Type, fact.ReasonCode})
		}
	}
	return out
}

func TestObservedDatabaseCarriesItsPlatformSuspender(t *testing.T) {
	for _, c := range []struct {
		name      string
		suspended bool
		marks     []string
		want      string
	}{
		{"running", false, nil, ""},
		{"its owner's", true, nil, ""},
		{"billing enforcement", true, []string{core.AnnotBillingEnforcement}, core.SuspenderBilling},
		{"free-plan expiry", true, []string{core.AnnotFreeExpirySuspended}, core.SuspenderBilling},
		{"storage full", true, []string{appv1alpha1.AnnotationStorageFullSuspended}, core.SuspenderAdmin},
		{"billing over storage full", true, []string{appv1alpha1.AnnotationStorageFullSuspended, core.AnnotBillingEnforcement}, core.SuspenderBilling},
		{"a mark left on a running database", false, []string{appv1alpha1.AnnotationStorageFullSuspended}, ""},
	} {
		obs, ok := observedDatabaseStateFor(suspendableDatabase("dpg-suspobs", testWorkspace, 7, c.suspended, c.marks...))
		if !ok || obs.PlatformSuspender != c.want || obs.Generation != 7 {
			t.Errorf("%s: observed suspender %q at generation %d, want %q at 7", c.name, obs.PlatformSuspender, obs.Generation, c.want)
		}
	}
}

// Billing enforcement and the free-plan expiry each add and lift once; the
// storage-full suspension adds once and its owner's resume records nothing;
// the owner's own suspend and resume record nothing; resyncs record nothing.
func TestPlatformSuspensionsRecordOnceEach(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name string
		mark string
		want []suspenderEdge
	}{
		{"billing enforcement", core.AnnotBillingEnforcement, []suspenderEdge{
			{DatastoreFactSuspenderAdded, core.SuspenderBilling}, {DatastoreFactSuspenderRemoved, core.SuspenderBilling}}},
		{"free-plan expiry", core.AnnotFreeExpirySuspended, []suspenderEdge{
			{DatastoreFactSuspenderAdded, core.SuspenderBilling}, {DatastoreFactSuspenderRemoved, core.SuspenderBilling}}},
		// Only the owner's Resume lifts it, and its audit row is that event.
		{"storage full", appv1alpha1.AnnotationStorageFullSuspended, []suspenderEdge{
			{DatastoreFactSuspenderAdded, core.SuspenderAdmin}}},
		{"its owner's", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := newMemStore()
			const name = "dpg-suspmem000000001"
			var got []suspenderEdge
			observe := func(db *appv1alpha1.Database, ticks int) {
				t.Helper()
				for range ticks {
					obs, _ := observedDatabaseStateFor(db)
					facts, err := st.RecordObservedDatastoreState(ctx, obs)
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, suspenderEdgesOf(facts)...)
				}
			}
			var marks []string
			if c.mark != "" {
				marks = []string{c.mark}
			}
			observe(suspendableDatabase(name, testWorkspace, 1, false), 2)          // created, resync
			observe(suspendableDatabase(name, testWorkspace, 2, true, marks...), 3) // suspended
			// Resumed: the storage-full mark outlives the resume until the
			// operator sees the database run, at the same generation.
			observe(suspendableDatabase(name, testWorkspace, 3, false, marks...), 2)
			observe(suspendableDatabase(name, testWorkspace, 3, false), 2)
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Fatalf("recorded %v, want %v", got, c.want)
			}
		})
	}
}

// A pass another bex-api replica read at an older generation and commits late
// neither records nor moves the latch, and a second suspension at a later
// generation records again.
func TestPlatformSuspenderIgnoresAnOlderRead(t *testing.T) {
	st := newMemStore()
	ctx := context.Background()
	const name = "dpg-suspold000000001"
	observe := func(generation int64, suspended bool, marks ...string) []suspenderEdge {
		t.Helper()
		obs, _ := observedDatabaseStateFor(suspendableDatabase(name, testWorkspace, generation, suspended, marks...))
		facts, err := st.RecordObservedDatastoreState(ctx, obs)
		if err != nil {
			t.Fatal(err)
		}
		return suspenderEdgesOf(facts)
	}
	observe(1, false)
	if got := observe(2, true, core.AnnotBillingEnforcement); len(got) != 1 {
		t.Fatalf("enforcement recorded %v", got)
	}
	// A read from before the enforcement, committed after it: no phantom
	// lifting, and no second suspension on the pass after it.
	if got := observe(1, false); len(got) != 0 {
		t.Fatalf("a late read from before the enforcement recorded %v", got)
	}
	if got := observe(2, true, core.AnnotBillingEnforcement); len(got) != 0 {
		t.Fatalf("the pass after the late read recorded %v", got)
	}
	if got := observe(3, false); len(got) != 1 || got[0].typ != DatastoreFactSuspenderRemoved {
		t.Fatalf("recovery recorded %v", got)
	}
	if got := observe(2, true, core.AnnotBillingEnforcement); len(got) != 0 {
		t.Fatalf("a late read of the enforcement recorded %v", got)
	}
	if got := observe(3, false); len(got) != 0 {
		t.Fatalf("the pass after the late read recorded %v", got)
	}
	if got := observe(4, true, core.AnnotBillingEnforcement); len(got) != 1 || got[0].typ != DatastoreFactSuspenderAdded {
		t.Fatalf("a second enforcement recorded %v", got)
	}
}

// A checkpoint from before the latch, and a new checkpoint, take the current
// suspender as history: a suspension the platform made before them is no
// event, and its lifting afterwards is. A Key Value records none.
func TestPlatformSuspenderBaselines(t *testing.T) {
	obs, _ := observedDatabaseStateFor(suspendableDatabase("dpg-x", testWorkspace, 2, true, core.AnnotBillingEnforcement))
	next := datastoreCheckpointExtras{}
	if got := datastoreSuspenderFacts(obs, datastoreCheckpointExtras{}, &next); len(got) != 0 || next.PlatformSuspender == nil || *next.PlatformSuspender != core.SuspenderBilling {
		t.Fatalf("pre-latch checkpoint: facts %v, latch %v", got, next.PlatformSuspender)
	}
	lifted, _ := observedDatabaseStateFor(suspendableDatabase("dpg-x", testWorkspace, 3, false))
	previous := next
	if got := datastoreSuspenderFacts(lifted, previous, &next); len(got) != 1 || got[0].Type != DatastoreFactSuspenderRemoved || got[0].ReasonCode != core.SuspenderBilling {
		t.Fatalf("lifting after the baseline recorded %+v", got)
	}

	baseline := datastoreBaselineExtras(obs)
	if baseline.PlatformSuspender == nil || *baseline.PlatformSuspender != core.SuspenderBilling || baseline.SuspenderGeneration != 2 {
		t.Fatalf("a new checkpoint latched %v at %d, want billing at 2", baseline.PlatformSuspender, baseline.SuspenderGeneration)
	}

	kv := obs
	kv.Kind = DatastoreKindKeyValue
	unlatched := ""
	if got, _ := observedDatastoreLifecycleFacts(kv, datastoreCheckpointExtras{PlatformSuspender: &unlatched}); len(suspenderEdgesOf(got)) != 0 {
		t.Fatalf("a key value recorded %v", got)
	}
}

// TestPGPlatformSuspensionRecordsOnce is the contract on real Postgres
// through the reconciler's path: migration 0403's checkpoint columns
// round-trip, four replicas recording the same enforcement store one row, a
// late older read records nothing, the lifting records once, a checkpoint
// from before the latch records nothing on its first pass, and each fact
// hydrates by its evt- id with its suspender as the reason the events read
// as the actor.
func TestPGPlatformSuspensionRecordsOnce(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	rec := &Reconciler{Store: st}
	name := fmt.Sprintf("dpg-susp%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_observed_checkpoints WHERE datastore_id = $1`, name)
	})
	observe := func(generation int64, suspended bool, ticks int, marks ...string) {
		t.Helper()
		obs, _ := observedDatabaseStateFor(suspendableDatabase(name, tenant.ID, generation, suspended, marks...))
		for range ticks {
			rec.recordDatastoreObservation(ctx, obs)
		}
	}

	observe(1, false, 2)
	enforced, _ := observedDatabaseStateFor(suspendableDatabase(name, tenant.ID, 2, true, core.AnnotBillingEnforcement))
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.RecordObservedDatastoreState(ctx, enforced); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	observe(2, true, 2, core.AnnotBillingEnforcement) // resyncs
	observe(1, false, 1)                              // a replica's late, older read
	observe(3, false, 2)                              // recovered

	// A checkpoint from before 0403: its first pass is history.
	if _, err := pool.Exec(ctx, `UPDATE datastore_observed_checkpoints SET platform_suspender = NULL, suspender_generation = 0 WHERE datastore_id = $1`, name); err != nil {
		t.Fatal(err)
	}
	observe(4, true, 2, core.AnnotFreeExpirySuspended)

	lookups, err := st.ListDatabaseEvents(ctx, tenant.ID, name, DatabaseEventFilter{
		FactTypes: []string{string(DatastoreFactSuspenderAdded), string(DatastoreFactSuspenderRemoved)},
		Verbs:     []string{}, Ascending: true, Limit: 10, Since: time.Now().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []suspenderEdge
	for _, l := range lookups {
		got = append(got, suspenderEdge{DatastoreEventFactType(l.Event.FactType), l.Event.ReasonCode})
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, l.Event.Key))
		if err != nil || byID.Event.FactType != l.Event.FactType || byID.Event.ReasonCode != core.SuspenderBilling || byID.ServiceID != name {
			t.Errorf("by id %s = %+v, %v; want the %s fact of %s with reason billing", l.Event.Key, byID, err, l.Event.FactType, name)
		}
	}
	want := []suspenderEdge{{DatastoreFactSuspenderAdded, core.SuspenderBilling}, {DatastoreFactSuspenderRemoved, core.SuspenderBilling}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("listed %v, want %v", got, want)
	}

	var suspender *string
	var generation int64
	if err := pool.QueryRow(ctx, `SELECT platform_suspender, suspender_generation FROM datastore_observed_checkpoints WHERE datastore_id = $1`, name).
		Scan(&suspender, &generation); err != nil {
		t.Fatal(err)
	}
	if suspender == nil || *suspender != core.SuspenderBilling || generation != 4 {
		t.Fatalf("latch = %v at %d, want billing at 4", suspender, generation)
	}
}

// Migration 0403's CHECKs: a suspender fact names its suspender, and no other
// fact names one.
func TestPGSuspenderFactsNameTheirSuspender(t *testing.T) {
	_, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE workspace_id = $1`, tenant.ID)
	})
	insert := func(factType, reason string) error {
		_, err := pool.Exec(ctx, `INSERT INTO datastore_event_facts (source_key, workspace_id, datastore_id, kind, fact_type, at, reason_code)
			VALUES ($1, $2, 'dpg-check', 'postgres', $3, now(), $4)`, fmt.Sprintf("check-%d-%s-%s", stamp, factType, reason), tenant.ID, factType, reason)
		return err
	}
	for _, c := range []struct {
		factType, reason string
		ok               bool
	}{
		{string(DatastoreFactSuspenderAdded), core.SuspenderBilling, true},
		{string(DatastoreFactSuspenderRemoved), core.SuspenderAdmin, true},
		{string(DatastoreFactSuspenderAdded), "", false},
		{string(DatastoreFactSuspenderAdded), core.SuspenderUser, false},
		{string(DatastoreFactPostgresAvailable), core.SuspenderBilling, false},
		{string(DatastoreFactPostgresUnavailable), EventReasonReadinessFailed, true},
	} {
		if err := insert(c.factType, c.reason); (err == nil) != c.ok {
			t.Errorf("%s with reason %q = %v, want accepted %t", c.factType, c.reason, err, c.ok)
		}
	}
}
