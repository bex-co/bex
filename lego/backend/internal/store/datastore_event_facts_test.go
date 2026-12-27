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
	"reflect"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const testWorkspace = "tea-datastore"

// databaseCR builds the Database status the reconciler's observation path
// reads, with an explicit Ready-condition LastTransitionTime — the
// operator-side timestamp the stale-conclusion guard orders on.
func databaseCR(phase appv1alpha1.DatabasePhase, ready metav1.ConditionStatus, reason string, transitionedAt time.Time) *appv1alpha1.Database {
	db := &appv1alpha1.Database{}
	db.Name = "dpg-test"
	db.Spec.Name = "orders"
	db.Labels = map[string]string{LabelTenant: testWorkspace}
	db.Status.Phase = phase
	db.Status.Conditions = []metav1.Condition{{
		Type:               appv1alpha1.ConditionReady,
		Status:             ready,
		Reason:             reason,
		LastTransitionTime: metav1.NewTime(transitionedAt),
	}}
	return db
}

func readyDatabase(transitionedAt time.Time) *appv1alpha1.Database {
	return databaseCR(appv1alpha1.DBPhaseReady, metav1.ConditionTrue, appv1alpha1.ReasonProvisioned, transitionedAt)
}

// downDatabase is the ambiguous state that makes the arming rule load-bearing:
// zero ready CNPG instances reports exactly this whether the cluster is being
// created for the first time or has just lost its only instance.
func downDatabase(transitionedAt time.Time) *appv1alpha1.Database {
	return databaseCR(appv1alpha1.DBPhaseProvisioning, metav1.ConditionFalse, "Provisioning", transitionedAt)
}

func keyValueCR(phase appv1alpha1.KeyValuePhase, ready metav1.ConditionStatus, reason string, transitionedAt time.Time) *appv1alpha1.KeyValue {
	kv := &appv1alpha1.KeyValue{}
	kv.Name = "red-test"
	kv.Spec.Name = "sessions"
	kv.Labels = map[string]string{LabelTenant: testWorkspace}
	kv.Status.Phase = phase
	kv.Status.Conditions = []metav1.Condition{{
		Type:               appv1alpha1.ConditionReady,
		Status:             ready,
		Reason:             reason,
		LastTransitionTime: metav1.NewTime(transitionedAt),
	}}
	return kv
}

func driveDatabase(t *testing.T, rec *Reconciler, db *appv1alpha1.Database, ticks int) {
	t.Helper()
	obs, ok := observedDatabaseStateFor(db)
	if !ok {
		t.Fatalf("database %s produced no observation", db.Name)
	}
	for i := 0; i < ticks; i++ {
		rec.recordDatastoreObservation(context.Background(), obs)
	}
}

func driveKeyValue(t *testing.T, rec *Reconciler, kv *appv1alpha1.KeyValue, ticks int) {
	t.Helper()
	obs, ok := observedKeyValueStateFor(kv)
	if !ok {
		t.Fatalf("keyvalue %s produced no observation", kv.Name)
	}
	for i := 0; i < ticks; i++ {
		rec.recordDatastoreObservation(context.Background(), obs)
	}
}

func datastoreEdgeCounts(st *memStore) map[DatastoreEventFactType]int {
	st.mu.Lock()
	defer st.mu.Unlock()
	counts := map[DatastoreEventFactType]int{}
	for _, fact := range st.datastoreFacts {
		counts[fact.Type]++
	}
	return counts
}

func datastoreStaleRejections(t *testing.T, m *ReconcilerMetrics) float64 {
	t.Helper()
	return testutil.ToFloat64(m.observationRejections.WithLabelValues(rejectReasonStaleTransition, rejectSubjectDatastore))
}

// The whole point of the checkpoint: a level-triggered 30s poll observes the
// same outage and the same recovery many times, and each real transition must
// land as exactly one durable fact.
func TestObservedDatabaseEdgesRecordEachTransitionOnce(t *testing.T) {
	rec, st, _ := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC()

	driveDatabase(t, rec, readyDatabase(base), 3)                     // baseline + steady healthy replays
	driveDatabase(t, rec, downDatabase(base.Add(10*time.Minute)), 3)  // the outage, re-observed across resyncs
	driveDatabase(t, rec, readyDatabase(base.Add(20*time.Minute)), 3) // the recovery, re-observed across resyncs

	counts := datastoreEdgeCounts(st)
	if counts[DatastoreFactPostgresUnavailable] != 1 || counts[DatastoreFactPostgresAvailable] != 1 || len(counts) != 2 {
		t.Fatalf("edges = %v, want exactly one postgres_unavailable and one postgres_available", counts)
	}
	for _, fact := range st.datastoreFacts {
		if fact.WorkspaceID != testWorkspace || fact.DatastoreID != "dpg-test" || fact.DisplayName != "orders" || fact.Kind != DatastoreKindPostgres {
			t.Fatalf("fact identity = %+v, want the CR's own workspace/id/name/kind", fact)
		}
	}
	if got := st.datastoreFacts[datastoreFactSourceKeyFor(t, st, DatastoreFactPostgresUnavailable)].ReasonCode; got != EventReasonReadinessFailed {
		t.Fatalf("postgres_unavailable reason = %q, want %q", got, EventReasonReadinessFailed)
	}
}

func datastoreFactSourceKeyFor(t *testing.T, st *memStore, typ DatastoreEventFactType) string {
	t.Helper()
	st.mu.Lock()
	defer st.mu.Unlock()
	for key, fact := range st.datastoreFacts {
		if fact.Type == typ {
			return key
		}
	}
	t.Fatalf("no %s fact recorded", typ)
	return ""
}

// Suspension is intentional downtime and provisioning is not an outage: a
// datastore that has never been Ready must produce nothing at all, and the
// first Provisioned observation is what arms the edge for the outage after it.
func TestObservedDatastoreProvisioningAndSuspensionArmNothing(t *testing.T) {
	rec, st, _ := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC()

	suspended := databaseCR(appv1alpha1.DBPhaseReady, metav1.ConditionFalse, appv1alpha1.ReasonSuspended, base)
	suspended.Spec.Suspended = true
	driveDatabase(t, rec, suspended, 2)
	driveDatabase(t, rec, downDatabase(base.Add(time.Minute)), 4) // never been Ready: provisioning, not an outage

	if counts := datastoreEdgeCounts(st); len(counts) != 0 {
		t.Fatalf("a datastore that was never Ready recorded %v, want nothing", counts)
	}

	// The first Provisioned arms the edge — and does so silently, because
	// finishing provisioning is not a recovery from an outage nobody reported.
	driveDatabase(t, rec, readyDatabase(base.Add(10*time.Minute)), 2)
	if counts := datastoreEdgeCounts(st); len(counts) != 0 {
		t.Fatalf("the first Provisioned emitted %v, want nothing", counts)
	}

	driveDatabase(t, rec, downDatabase(base.Add(20*time.Minute)), 2)
	counts := datastoreEdgeCounts(st)
	if counts[DatastoreFactPostgresUnavailable] != 1 || len(counts) != 1 {
		t.Fatalf("the armed outage recorded %v, want exactly one postgres_unavailable", counts)
	}
}

// The w6/m41 class, for datastores: an unhealthy conclusion whose Ready
// transition predates the recorded healthy checkpoint is a time-traveled
// re-read of a cached client, not a new outage. It records nothing however
// many consecutive ticks deliver it, and the counter says so under
// subject="datastore".
func TestStaleDatastoreConclusionRecordsNoPhantomPair(t *testing.T) {
	rec, st, metrics := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC()
	recoveredAt := base.Add(10 * time.Minute)

	driveDatabase(t, rec, readyDatabase(recoveredAt), 1) // baseline + healthy checkpoint
	driveDatabase(t, rec, downDatabase(base), 2)         // crash-era conclusion, delivered twice
	driveDatabase(t, rec, readyDatabase(recoveredAt), 1)

	if counts := datastoreEdgeCounts(st); len(counts) != 0 {
		t.Fatalf("time-traveled conclusion recorded %v, want nothing", counts)
	}
	if got := datastoreStaleRejections(t, metrics); got != 2 {
		t.Fatalf("datastore stale rejections = %v, want 2 (one per refused tick)", got)
	}
	if got := staleRejections(t, metrics); got != 0 {
		t.Fatalf("a datastore rejection moved the app-subject counter to %v, want 0", got)
	}
}

// Render names a Postgres outage "unavailable" and a Key Value outage
// "unhealthy"; both ride the same path, and a suspended Key Value — which
// reports Ready=TRUE with the Suspended reason, unlike a suspended Database —
// must still record nothing.
func TestObservedKeyValueUsesTheKeyValueVocabulary(t *testing.T) {
	rec, st, _ := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC()

	healthy := keyValueCR(appv1alpha1.KVPhaseReady, metav1.ConditionTrue, appv1alpha1.ReasonProvisioned, base)
	down := keyValueCR(appv1alpha1.KVPhaseProvisioning, metav1.ConditionFalse, "PodUnready", base.Add(10*time.Minute))
	suspended := keyValueCR(appv1alpha1.KVPhaseReady, metav1.ConditionTrue, appv1alpha1.ReasonSuspended, base.Add(30*time.Minute))
	suspended.Spec.Suspended = true

	driveKeyValue(t, rec, healthy, 2)
	driveKeyValue(t, rec, down, 3)
	driveKeyValue(t, rec, keyValueCR(appv1alpha1.KVPhaseReady, metav1.ConditionTrue, appv1alpha1.ReasonProvisioned, base.Add(20*time.Minute)), 2)
	driveKeyValue(t, rec, suspended, 2)

	counts := datastoreEdgeCounts(st)
	if counts[DatastoreFactKeyValueUnhealthy] != 1 || counts[DatastoreFactKeyValueAvailable] != 1 || len(counts) != 2 {
		t.Fatalf("edges = %v, want exactly one key_value_unhealthy and one key_value_available", counts)
	}
	for _, fact := range st.datastoreFacts {
		if fact.DatastoreID != "red-test" || fact.DisplayName != "sessions" {
			t.Fatalf("fact identity = %+v, want red-test named sessions", fact)
		}
	}
}

// The unlocked check skips a pass whose checkpoint row would not change
// (w22/140), so every column the UPDATE guards on must be one sameRow
// compares: a field datastoreCheckpointExtras gains and equal ignores would
// have its change dropped. Each field is changed alone and must count.
func TestDatastoreCheckpointSameRowComparesEveryColumn(t *testing.T) {
	suspender := "admin"
	values := map[reflect.Type]reflect.Value{
		reflect.TypeFor[string]():            reflect.ValueOf("changed"),
		reflect.TypeFor[int64]():             reflect.ValueOf(int64(7)),
		reflect.TypeFor[time.Time]():         reflect.ValueOf(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)),
		reflect.TypeFor[map[string]string](): reflect.ValueOf(map[string]string{"replica-1": "unknown"}),
		reflect.TypeFor[*string]():           reflect.ValueOf(&suspender),
	}
	base := datastoreCheckpoint{WorkspaceID: testWorkspace, Phase: "Ready", Availability: "healthy"}
	extras := reflect.TypeFor[datastoreCheckpointExtras]()
	for i := range extras.NumField() {
		field := extras.Field(i)
		value, ok := values[field.Type]
		if !ok {
			t.Fatalf("datastoreCheckpointExtras.%s has type %s, which this test cannot change: add it here and to equal", field.Name, field.Type)
		}
		changed := base
		reflect.ValueOf(&changed.Extras).Elem().Field(i).Set(value)
		if base.sameRow(changed) || changed.sameRow(base) {
			t.Errorf("sameRow ignores a change of datastoreCheckpointExtras.%s", field.Name)
		}
	}
	for name, change := range map[string]func(*datastoreCheckpoint){
		"WorkspaceID":  func(c *datastoreCheckpoint) { c.WorkspaceID = "tea-other" },
		"Phase":        func(c *datastoreCheckpoint) { c.Phase = "Suspended" },
		"Availability": func(c *datastoreCheckpoint) { c.Availability = "unhealthy" },
		"Suspended":    func(c *datastoreCheckpoint) { c.Suspended = true },
	} {
		changed := base
		change(&changed)
		if base.sameRow(changed) {
			t.Errorf("sameRow ignores a change of %s", name)
		}
	}
	// What stores the same column is the same: an empty and a missing
	// stale-replica map both store '{}'.
	empty := base
	empty.Extras.StaleReplicas = map[string]string{}
	if !base.sameRow(empty) {
		t.Error("an empty stale-replica map differs from a missing one, though both store '{}'")
	}
}

// A single-tick Ready=False must not reach the checkpoint; a sustained outage
// must, one tick late; a recovery must pass through immediately.
func TestDebounceDatastoreUnhealthySuppressesSingleTickBlips(t *testing.T) {
	once := map[string]time.Time{}
	unhealthy := ObservedDatastoreState{
		DatastoreID: "dpg-test", WorkspaceID: testWorkspace, Kind: DatastoreKindPostgres,
		Availability: "unhealthy", AvailabilityObserved: true, ReasonCode: EventReasonReadinessFailed,
	}
	healthy := ObservedDatastoreState{
		DatastoreID: "dpg-test", WorkspaceID: testWorkspace, Kind: DatastoreKindPostgres,
		Availability: "healthy", AvailabilityObserved: true,
	}

	if got := debounceDatastoreUnhealthy(unhealthy, once, 0); got.AvailabilityObserved {
		t.Fatalf("first unhealthy tick recorded availability: %+v", got)
	}
	if got := debounceDatastoreUnhealthy(healthy, once, 0); !got.AvailabilityObserved || got.Availability != "healthy" {
		t.Fatalf("healthy after a blip must pass through untouched: %+v", got)
	}
	if _, armed := once["dpg-test"]; armed {
		t.Fatal("blip left the datastore marked unhealthy-once")
	}

	if got := debounceDatastoreUnhealthy(unhealthy, once, 0); got.AvailabilityObserved {
		t.Fatalf("first tick of a real outage recorded availability: %+v", got)
	}
	got := debounceDatastoreUnhealthy(unhealthy, once, 0)
	if !got.AvailabilityObserved || got.Availability != "unhealthy" || got.ReasonCode != EventReasonReadinessFailed {
		t.Fatalf("second consecutive unhealthy tick must record: %+v", got)
	}
	if got := debounceDatastoreUnhealthy(healthy, once, 0); !got.AvailabilityObserved {
		t.Fatalf("recovery must be immediate: %+v", got)
	}
}

// A major-version upgrade is planned downtime whose own postgres_upgrade_*
// facts describe it (t002); the availability dimension must stay silent so a
// scheduled maintenance window does not also page as an outage.
func TestMajorVersionUpgradeLeavesAvailabilityUnobserved(t *testing.T) {
	rec, st, _ := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC()

	driveDatabase(t, rec, readyDatabase(base), 1)
	upgrading := databaseCR(appv1alpha1.DBPhaseUpgrading, metav1.ConditionFalse, appv1alpha1.ReasonMajorVersionUpgrade, base.Add(10*time.Minute))
	driveDatabase(t, rec, upgrading, 3)
	driveDatabase(t, rec, readyDatabase(base.Add(20*time.Minute)), 2)

	if counts := datastoreEdgeCounts(st); len(counts) != 0 {
		t.Fatalf("a major-version upgrade without version fields recorded %v, want nothing (availability silent; upgrade facts need SpecVersion+CurrentVersion)", counts)
	}
}

// The observation pass reads CRs it does not project, so ownership has to come
// off the CR itself: a hand-applied datastore carries no tenant label and has
// no workspace whose feed an event could belong to.
func TestRecordDatastoreObservationsSkipsUnownedCRs(t *testing.T) {
	rec, st, cl := newTestReconciler(t)
	base := time.Now().Add(-time.Hour).UTC()

	owned := readyDatabase(base)
	unowned := readyDatabase(base)
	unowned.Name = "dpg-handapplied"
	unowned.Labels = nil
	for _, db := range []*appv1alpha1.Database{owned, unowned} {
		db.Namespace = "default"
		if err := cl.Create(context.Background(), db); err != nil {
			t.Fatalf("create Database: %v", err)
		}
	}
	if err := rec.reconcileDatastores(context.Background(), strayMembers{}, &workspaceRules{}); err != nil {
		t.Fatalf("record datastore observations: %v", err)
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.datastoreCheckpoints["dpg-test"]; !ok {
		t.Fatal("the labeled Database was not observed")
	}
	if _, ok := st.datastoreCheckpoints["dpg-handapplied"]; ok {
		t.Fatal("an unlabeled Database was attributed to a workspace")
	}
}

// w37/m1014 t004: a Postgres outage following an instance OOM kill records
// oom_killed; recovery stays reason-free, and a later non-OOM outage keeps
// readiness_failed even though LastOOMKilledAt is monotonic on the Database.
func TestObservedDatabaseOOMOutageRecordsOOMKilled(t *testing.T) {
	rec, st, _ := newGuardedReconciler()
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	driveDatabase(t, rec, readyDatabase(base), 2)

	oomAt := base.Add(10 * time.Minute)
	oomDown := downDatabase(oomAt.Add(3 * time.Second))
	oomDown.Status.LastOOMKilledAt = oomAt.Format(time.RFC3339)
	driveDatabase(t, rec, oomDown, 2)

	recovered := readyDatabase(base.Add(20 * time.Minute))
	recovered.Status.LastOOMKilledAt = oomAt.Format(time.RFC3339)
	driveDatabase(t, rec, recovered, 2)

	laterDown := downDatabase(base.Add(25 * time.Minute))
	laterDown.Status.LastOOMKilledAt = oomAt.Format(time.RFC3339)
	driveDatabase(t, rec, laterDown, 2)

	st.mu.Lock()
	defer st.mu.Unlock()
	var unavailable []DatastoreEventFact
	for _, fact := range st.datastoreFacts {
		switch fact.Type {
		case DatastoreFactPostgresUnavailable:
			unavailable = append(unavailable, fact)
		case DatastoreFactPostgresAvailable:
			if fact.ReasonCode != "" {
				t.Errorf("postgres_available reason = %q, want empty", fact.ReasonCode)
			}
		}
	}
	if len(unavailable) != 2 {
		t.Fatalf("unavailable facts = %d, want 2: %+v", len(unavailable), unavailable)
	}
	byKey := map[string]string{}
	for _, f := range unavailable {
		byKey[f.SourceKey] = f.ReasonCode
	}
	firstKey := datastoreFactSourceKey(ObservedDatastoreState{DatastoreID: "dpg-test", ReadyTransitionAt: oomAt.Add(3 * time.Second)}, DatastoreFactPostgresUnavailable)
	secondKey := datastoreFactSourceKey(ObservedDatastoreState{DatastoreID: "dpg-test", ReadyTransitionAt: base.Add(25 * time.Minute)}, DatastoreFactPostgresUnavailable)
	if byKey[firstKey] != EventReasonOOMKilled {
		t.Errorf("OOM outage reason = %q, want %q (facts: %v)", byKey[firstKey], EventReasonOOMKilled, byKey)
	}
	if byKey[secondKey] != EventReasonReadinessFailed {
		t.Errorf("subsequent non-OOM outage reason = %q, want %q (facts: %v)", byKey[secondKey], EventReasonReadinessFailed, byKey)
	}
}

// An OOM kill long before an unrelated outage (e.g. a fast bounce that never
// moved healthy_transition_at) must not taint that later outage, while an OOM
// kill that finishes right after Ready=False (thrashing into OOM during
// debounce) still attributes the outage to OOM.
func TestObservedDatabaseOOMOutageWindowAndDebounceOrder(t *testing.T) {
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	t.Run("stale OOM outside window falls back to readiness_failed", func(t *testing.T) {
		rec, st, _ := newGuardedReconciler()
		driveDatabase(t, rec, readyDatabase(base), 2)
		down := downDatabase(base.Add(20 * time.Minute))
		down.Status.LastOOMKilledAt = base.Add(time.Minute).Format(time.RFC3339)
		driveDatabase(t, rec, down, 2)
		got := st.datastoreFacts[datastoreFactSourceKeyFor(t, st, DatastoreFactPostgresUnavailable)].ReasonCode
		if got != EventReasonReadinessFailed {
			t.Fatalf("reason = %q, want %q", got, EventReasonReadinessFailed)
		}
	})

	t.Run("OOM finishing during debounce still records oom_killed", func(t *testing.T) {
		rec, st, _ := newGuardedReconciler()
		driveDatabase(t, rec, readyDatabase(base), 2)
		outageAt := base.Add(10 * time.Minute)
		firstTick := downDatabase(outageAt)
		driveDatabase(t, rec, firstTick, 1) // debounced before OOM lands
		secondTick := downDatabase(outageAt)
		secondTick.Status.LastOOMKilledAt = outageAt.Add(5 * time.Second).Format(time.RFC3339)
		driveDatabase(t, rec, secondTick, 1) // confirmed after OOM kill
		got := st.datastoreFacts[datastoreFactSourceKeyFor(t, st, DatastoreFactPostgresUnavailable)].ReasonCode
		if got != EventReasonOOMKilled {
			t.Fatalf("reason = %q, want %q", got, EventReasonOOMKilled)
		}
	})
}
