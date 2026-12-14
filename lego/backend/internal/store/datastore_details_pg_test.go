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

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGDatastoreEventFromValuesHydrate is w4/m379's store half: a Postgres
// disk resize and replica change keep both sides through real Postgres, and an
// upgrade's facts keep the version pair, each read back by evt- id the way
// Retrieve event reads it.
func TestPGDatastoreEventFromValuesHydrate(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	name := fmt.Sprintf("dpg-details%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = $1`, name)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_observed_checkpoints WHERE datastore_id = $1`, name)
	})
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	ten, fifteen, zero, two := int32(10), int32(15), int32(0), int32(2)
	for i, ev := range []core.AuditEvent{
		{Verb: core.AuditVerbPostgresDiskSizeChanged, DiskSizeFromGB: &ten, DiskSizeGB: &fifteen},
		{Verb: core.AuditVerbPostgresReadReplicasChanged, ReadReplicasFrom: &zero, ReadReplicasTo: &two},
		// w4/654: the version write the upgrade_started fact names its user from.
		{Verb: core.AuditVerbPostgresVersionChanged},
	} {
		ev.Caller, ev.Resource, ev.Target, ev.TargetName = "fixture-owner", core.WorkspaceObject(tenant.ID), core.DatabaseTarget(name), "orders"
		ev.Outcome, ev.At = core.AuditAllowed, at.Add(time.Duration(i)*time.Second)
		if err := st.Record(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	base := ObservedDatastoreState{
		DatastoreID: name, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres, At: at,
		Phase: string(appv1alpha1.DBPhaseReady), Availability: "healthy", AvailabilityObserved: true,
		ReadyTransitionAt: at, SpecVersion: "17", CurrentVersion: "16",
	}
	upgrading := base
	upgrading.At, upgrading.Phase, upgrading.Availability, upgrading.AvailabilityObserved = at.Add(time.Minute), string(appv1alpha1.DBPhaseUpgrading), "", false
	done := base
	done.At, done.ReadyTransitionAt, done.CurrentVersion = at.Add(2*time.Minute), at.Add(2*time.Minute), "17"
	for _, obs := range []ObservedDatastoreState{base, upgrading, done} {
		if _, err := st.RecordObservedDatastoreState(ctx, obs); err != nil {
			t.Fatal(err)
		}
	}

	feed, err := st.ListWebhookEvents(ctx, time.Time{}, "", time.Now().Add(time.Minute),
		[]string{core.AuditVerbPostgresDiskSizeChanged, core.AuditVerbPostgresReadReplicasChanged}, []string{tenant.ID}, 100)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, row := range feed {
		if row.ServiceID != name {
			continue
		}
		lookup, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, row.Key))
		if err != nil {
			t.Fatalf("hydrate %s: %v", row.Key, err)
		}
		e := lookup.Event
		switch {
		case e.Verb == core.AuditVerbPostgresDiskSizeChanged:
			if e.DiskSizeFromGB == nil || *e.DiskSizeFromGB != 10 || e.DiskSizeGB == nil || *e.DiskSizeGB != 15 {
				t.Errorf("disk size = %v -> %v, want 10 -> 15", e.DiskSizeFromGB, e.DiskSizeGB)
			}
		case e.Verb == core.AuditVerbPostgresReadReplicasChanged:
			if e.ReadReplicasFrom == nil || *e.ReadReplicasFrom != 0 || e.ReadReplicasTo == nil || *e.ReadReplicasTo != 2 {
				t.Errorf("replicas = %v -> %v, want 0 -> 2", e.ReadReplicasFrom, e.ReadReplicasTo)
			}
		case e.FactType == string(DatastoreFactPostgresUpgradeStarted), e.FactType == string(DatastoreFactPostgresUpgradeSucceeded):
			if e.VersionFrom != "16" || e.VersionTo != "17" {
				t.Errorf("%s versions = %q -> %q, want 16 -> 17", e.FactType, e.VersionFrom, e.VersionTo)
			}
			wantCaller := ""
			if e.FactType == string(DatastoreFactPostgresUpgradeStarted) {
				wantCaller = "fixture-owner"
			}
			if e.Caller != wantCaller {
				t.Errorf("%s caller = %q, want %q", e.FactType, e.Caller, wantCaller)
			}
		default:
			continue
		}
		seen[e.Verb+e.FactType] = true
	}
	if len(seen) != 4 {
		t.Fatalf("hydrated %v, want the resize, the replica change and both upgrade edges", seen)
	}
}

// TestPGDiskAutoscalingEnabledRoundTrip is w37/m1014 t002's store half:
// audit_events.disk_autoscaling_enabled round-trips true, false, and NULL (for
// rows recorded before the column existed) through both ListDatabaseEvents and
// GetServiceEvent.
func TestPGDiskAutoscalingEnabledRoundTrip(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	name := fmt.Sprintf("dpg-autoscale%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
	})
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	on, off := true, false
	inputs := []*bool{&on, &off, nil}
	for i, val := range inputs {
		ev := core.AuditEvent{
			Verb: core.AuditVerbPostgresDiskAutoscalingChanged, Caller: "fixture-owner",
			Resource: core.WorkspaceObject(tenant.ID), Target: core.DatabaseTarget(name), TargetName: "orders",
			Outcome: core.AuditAllowed, At: base.Add(time.Duration(i) * time.Minute),
			DiskAutoscalingEnabled: val,
		}
		if err := st.Record(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := st.ListDatabaseEvents(ctx, tenant.ID, name, DatabaseEventFilter{
		Verbs: []string{core.AuditVerbPostgresDiskAutoscalingChanged}, FactTypes: []string{},
		Since: base, Ascending: true, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != len(inputs) {
		t.Fatalf("listed %d events, want %d", len(listed), len(inputs))
	}
	for i, want := range inputs {
		got := listed[i].Event.DiskAutoscalingEnabled
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("listed[%d].DiskAutoscalingEnabled = %v, want %v", i, got, want)
		}
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, listed[i].Event.Key))
		if err != nil {
			t.Fatalf("GetServiceEvent[%d]: %v", i, err)
		}
		gotByID := byID.Event.DiskAutoscalingEnabled
		if (gotByID == nil) != (want == nil) || (gotByID != nil && *gotByID != *want) {
			t.Errorf("byID[%d].DiskAutoscalingEnabled = %v, want %v", i, gotByID, want)
		}
	}
}

// TestPGBackupStarterCallerJoin is w37/m1114 t002's store half: observed
// postgres_backup_completed and postgres_backup_failed facts join back to the
// postgres.CreateExport audit row carrying the matching export_id (preferring
// service_event_actor when an API key started the export), pre-migration
// exports without an export_id carry no caller, another database's export does
// not match, and PITR checkpoints carry no caller.
func TestPGBackupStarterCallerJoin(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	name := fmt.Sprintf("dpg-bakuser%d", time.Now().UnixNano())
	otherName := fmt.Sprintf("dpg-bakother%d", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, tenant.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id IN ($1, $2)`, name, otherName)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_observed_checkpoints WHERE datastore_id IN ($1, $2)`, name, otherName)
	})
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
	for _, ev := range []core.AuditEvent{
		{
			Verb: core.AuditVerbPostgresBackupStarted, Caller: "member-alice",
			Resource: core.WorkspaceObject(tenant.ID), Target: core.DatabaseTarget(name), TargetName: "orders",
			Outcome: core.AuditAllowed, At: base, ExportID: "exp-member",
		},
		{
			Verb: core.AuditVerbPostgresBackupStarted, Caller: "key-revoked", ServiceEventActor: "member-bob",
			Resource: core.WorkspaceObject(tenant.ID), Target: core.DatabaseTarget(name), TargetName: "orders",
			Outcome: core.AuditAllowed, At: base.Add(time.Minute), ExportID: "exp-key",
		},
		// Pre-migration export: no export_id recorded.
		{
			Verb: core.AuditVerbPostgresBackupStarted, Caller: "member-legacy",
			Resource: core.WorkspaceObject(tenant.ID), Target: core.DatabaseTarget(name), TargetName: "orders",
			Outcome: core.AuditAllowed, At: base.Add(2 * time.Minute),
		},
		// Export on another database must never join onto name's facts.
		{
			Verb: core.AuditVerbPostgresBackupStarted, Caller: "member-other",
			Resource: core.WorkspaceObject(tenant.ID), Target: core.DatabaseTarget(otherName), TargetName: "other",
			Outcome: core.AuditAllowed, At: base.Add(3 * time.Minute), ExportID: "exp-other-db",
		},
	} {
		if err := st.Record(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}

	baseline := ObservedDatastoreState{
		DatastoreID: name, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres, At: base.Add(4 * time.Minute),
		Phase: string(appv1alpha1.DBPhaseReady), Availability: "healthy", AvailabilityObserved: true,
		ReadyTransitionAt: base,
	}
	if _, err := st.RecordObservedDatastoreState(ctx, baseline); err != nil {
		t.Fatal(err)
	}
	obs := baseline
	obs.At = base.Add(10 * time.Minute)
	obs.Exports = []ObservedDatastoreExport{
		{ID: "exp-member", CompletedAt: base.Add(5 * time.Minute)},
		{ID: "exp-key", Failed: true, Reason: "boom", CompletedAt: base.Add(6 * time.Minute)},
		{ID: "exp-legacy", CompletedAt: base.Add(7 * time.Minute)},
		{ID: "exp-other-db", CompletedAt: base.Add(8 * time.Minute)},
	}
	obs.LastBackupName = "bkp-pitr-1"
	obs.LastBackupPhase = "completed"
	obs.LastBackupStartedAt = base.Add(8 * time.Minute)
	obs.LastBackupAt = base.Add(9 * time.Minute)
	if _, err := st.RecordObservedDatastoreState(ctx, obs); err != nil {
		t.Fatal(err)
	}

	listed, err := st.ListDatabaseEvents(ctx, tenant.ID, name, DatabaseEventFilter{
		Verbs: []string{}, FactTypes: []string{
			string(DatastoreFactPostgresBackupCompleted),
			string(DatastoreFactPostgresBackupFailed),
			string(DatastoreFactPostgresPITRCheckpointCompleted),
		},
		Since: base, Ascending: true, Limit: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantByKey := map[string]string{
		"fact:" + name + ":export:exp-member":   "member-alice",
		"fact:" + name + ":export:exp-key":      "member-bob",
		"fact:" + name + ":export:exp-legacy":   "",
		"fact:" + name + ":export:exp-other-db": "",
		"fact:" + name + ":backup:bkp-pitr-1":   "",
	}
	if len(listed) != len(wantByKey) {
		t.Fatalf("listed %d facts, want %d", len(listed), len(wantByKey))
	}
	for _, item := range listed {
		want, ok := wantByKey[item.Event.Key]
		if !ok {
			t.Fatalf("unexpected fact key %q", item.Event.Key)
		}
		if item.Event.Caller != want {
			t.Errorf("ListDatabaseEvents %s caller = %q, want %q", item.Event.Key, item.Event.Caller, want)
		}
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, item.Event.Key))
		if err != nil {
			t.Fatalf("GetServiceEvent(%s): %v", item.Event.Key, err)
		}
		if byID.Event.Caller != want {
			t.Errorf("GetServiceEvent %s caller = %q, want %q", item.Event.Key, byID.Event.Caller, want)
		}
	}
}

// TestPGBackupRuntimeReasonAndRestoreDetailsRoundTrip is w37/m1114 t004/t005's
// real-Postgres half: runtime_seconds, timed_out / retries_exhausted reason
// codes, source_database_id and recovery_target_time round-trip through
// RecordObservedDatastoreState, ListDatabaseEvents and GetServiceEvent, while
// missing start times, restore-to-latest target times and failed restores leave
// those columns NULL/empty.
func TestPGBackupRuntimeReasonAndRestoreDetailsRoundTrip(t *testing.T) {
	st, pool, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	bakDB := fmt.Sprintf("dpg-bakrt%d", suffix)
	resWithTargetDB := fmt.Sprintf("dpg-restgt%d", suffix)
	resLatestDB := fmt.Sprintf("dpg-reslat%d", suffix)
	resFailDB := fmt.Sprintf("dpg-resfail%d", suffix)
	t.Cleanup(func() {
		ids := []string{bakDB, resWithTargetDB, resLatestDB, resFailDB}
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_event_facts WHERE datastore_id = ANY($1)`, ids)
		_, _ = pool.Exec(context.Background(), `DELETE FROM datastore_observed_checkpoints WHERE datastore_id = ANY($1)`, ids)
	})
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	// 1. Export + PITR checkpoint runtime and failure reason codes.
	baseline := ObservedDatastoreState{
		DatastoreID: bakDB, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres, At: base,
		Phase: string(appv1alpha1.DBPhaseReady), Availability: "healthy", AvailabilityObserved: true,
		ReadyTransitionAt: base,
	}
	if _, err := st.RecordObservedDatastoreState(ctx, baseline); err != nil {
		t.Fatal(err)
	}
	obs := baseline
	obs.At = base.Add(10 * time.Minute)
	obs.Exports = []ObservedDatastoreExport{
		{ID: "exp-ok", StartedAt: base.Add(time.Minute), CompletedAt: base.Add(2*time.Minute + 30*time.Second)},
		{ID: "exp-to", Failed: true, FailureCode: string(appv1alpha1.DatabaseExportFailureTimedOut), StartedAt: base.Add(3 * time.Minute), CompletedAt: base.Add(4 * time.Minute)},
		{ID: "exp-re", Failed: true, FailureCode: string(appv1alpha1.DatabaseExportFailureRetriesExhausted), CompletedAt: base.Add(5 * time.Minute)},
	}
	obs.LastBackupName = "bkp-1"
	obs.LastBackupPhase = "completed"
	obs.LastBackupStartedAt = base.Add(6 * time.Minute)
	obs.LastBackupAt = base.Add(8*time.Minute + 5*time.Second)
	if _, err := st.RecordObservedDatastoreState(ctx, obs); err != nil {
		t.Fatal(err)
	}
	listed, err := st.ListDatabaseEvents(ctx, tenant.ID, bakDB, DatabaseEventFilter{
		Verbs: []string{}, FactTypes: []string{
			string(DatastoreFactPostgresBackupCompleted),
			string(DatastoreFactPostgresBackupFailed),
			string(DatastoreFactPostgresPITRCheckpointCompleted),
		},
		Since: base, Ascending: true, Limit: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	s90, s60, s125 := int32(90), int32(60), int32(125)
	wantBak := map[string]struct {
		rt     *int32
		reason string
	}{
		"fact:" + bakDB + ":export:exp-ok": {&s90, ""},
		"fact:" + bakDB + ":export:exp-to": {&s60, EventReasonTimedOut},
		"fact:" + bakDB + ":export:exp-re": {nil, EventReasonRetriesExhausted},
		"fact:" + bakDB + ":backup:bkp-1":  {&s125, ""},
	}
	if len(listed) != len(wantBak) {
		t.Fatalf("listed %d backup facts, want %d", len(listed), len(wantBak))
	}
	for _, item := range listed {
		w := wantBak[item.Event.Key]
		check := func(label string, ev ServiceEventRow) {
			t.Helper()
			if (ev.RuntimeSeconds == nil) != (w.rt == nil) || (w.rt != nil && *ev.RuntimeSeconds != *w.rt) {
				t.Errorf("%s %s RuntimeSeconds = %v, want %v", label, ev.Key, ev.RuntimeSeconds, w.rt)
			}
			if ev.ReasonCode != w.reason {
				t.Errorf("%s %s ReasonCode = %q, want %q", label, ev.Key, ev.ReasonCode, w.reason)
			}
		}
		check("ListDatabaseEvents", item.Event)
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, item.Event.Key))
		if err != nil {
			t.Fatalf("GetServiceEvent(%s): %v", item.Event.Key, err)
		}
		check("GetServiceEvent", byID.Event)
	}

	// 2. Restore sourceDatabaseId and recoveryTargetTime.
	targetTime := base.Add(-20 * time.Minute)
	for _, rc := range []struct {
		id         string
		source     string
		target     time.Time
		fail       bool
		wantSource string
		wantTarget *time.Time
	}{
		{resWithTargetDB, "dpg-src-pitr", targetTime, false, "dpg-src-pitr", &targetTime},
		{resLatestDB, "dpg-src-latest", time.Time{}, false, "dpg-src-latest", nil},
		{resFailDB, "dpg-src-fail", targetTime, true, "", nil},
	} {
		recBase := ObservedDatastoreState{
			DatastoreID: rc.id, WorkspaceID: tenant.ID, Kind: DatastoreKindPostgres, At: base,
			Phase: string(appv1alpha1.DBPhaseProvisioning), Recovering: true,
			RecoverySourceDatabase: rc.source, RecoveryTargetTime: rc.target,
		}
		if _, err := st.RecordObservedDatastoreState(ctx, recBase); err != nil {
			t.Fatal(err)
		}
		final := recBase
		final.At = base.Add(time.Minute)
		if rc.fail {
			final.Phase = string(appv1alpha1.DBPhaseFailed)
		} else {
			final.Phase = string(appv1alpha1.DBPhaseReady)
			final.Availability = "healthy"
			final.AvailabilityObserved = true
			final.ReadyTransitionAt = final.At
		}
		if _, err := st.RecordObservedDatastoreState(ctx, final); err != nil {
			t.Fatal(err)
		}
		rows, err := st.ListDatabaseEvents(ctx, tenant.ID, rc.id, DatabaseEventFilter{
			Verbs: []string{}, Since: base, Ascending: true, Limit: 10,
		})
		if err != nil || len(rows) != 1 {
			t.Fatalf("restore %s rows = %d, err = %v", rc.id, len(rows), err)
		}
		checkRestore := func(label string, ev ServiceEventRow) {
			t.Helper()
			if ev.SourceDatabaseID != rc.wantSource {
				t.Errorf("%s %s SourceDatabaseID = %q, want %q", label, rc.id, ev.SourceDatabaseID, rc.wantSource)
			}
			if (ev.RecoveryTargetTime == nil) != (rc.wantTarget == nil) ||
				(rc.wantTarget != nil && !ev.RecoveryTargetTime.UTC().Equal(*rc.wantTarget)) {
				t.Errorf("%s %s RecoveryTargetTime = %v, want %v", label, rc.id, ev.RecoveryTargetTime, rc.wantTarget)
			}
		}
		checkRestore("ListDatabaseEvents", rows[0].Event)
		byID, err := st.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, rows[0].Event.Key))
		if err != nil {
			t.Fatalf("GetServiceEvent(%s): %v", rc.id, err)
		}
		checkRestore("GetServiceEvent", byID.Event)
	}
}
