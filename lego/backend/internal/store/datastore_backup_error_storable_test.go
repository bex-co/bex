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
	"testing"
	"time"
)

// A backup_error copied from Database status (lastBackup.error, an export's
// reason, or the WALArchiving condition message) is written to the
// datastore_event_facts.backup_error text column, which Postgres refuses to
// hold NUL or invalid UTF-8 (SQLSTATE 22021) — failing the whole observation
// transaction every pass, so the checkpoint never advances and no datastore
// facts record, as an unstorable image-pull message failed its fact batch
// (#617). The fact builders bound the copy the way core.BoundText does.
func TestDatastoreBackupErrorFactsAreStorable(t *testing.T) {
	bad := "backup failed\x00: \xffdisk gone"
	want := "backup failed: disk gone"
	at := time.Date(2026, 11, 26, 14, 15, 0, 0, time.UTC)
	base := ObservedDatastoreState{
		DatastoreID: "dpg-backuperr00000001", WorkspaceID: "tea-ws",
		Kind: DatastoreKindPostgres, At: at,
	}

	find := func(facts []DatastoreEventFact, typ DatastoreEventFactType) DatastoreEventFact {
		t.Helper()
		for _, f := range facts {
			if f.Type == typ {
				return f
			}
		}
		t.Fatalf("no %s fact in %+v", typ, facts)
		return DatastoreEventFact{}
	}

	// status.lastBackup.error, via a failed PITR checkpoint.
	obs := base
	obs.LastBackupName = "dpg-backuperr00000001-b1"
	obs.LastBackupPhase = "failed"
	obs.LastBackupError = bad
	obs.LastBackupAt = at
	facts, _ := observedDatastoreLifecycleFacts(obs, datastoreCheckpointExtras{})
	if got := find(facts, DatastoreFactPostgresPITRCheckpointFailed).BackupError; got != want {
		t.Fatalf("checkpoint fact backup_error = %q, want %q", got, want)
	}

	// status.exports[].reason, via a failed logical export.
	obs = base
	obs.Exports = []ObservedDatastoreExport{{
		ID: "exp-1", Failed: true, Reason: bad,
		StartedAt: at, CompletedAt: at.Add(time.Second),
	}}
	facts, _ = observedDatastoreLifecycleFacts(obs, datastoreCheckpointExtras{ExportsSince: at})
	if got := find(facts, DatastoreFactPostgresBackupFailed).BackupError; got != want {
		t.Fatalf("export fact backup_error = %q, want %q", got, want)
	}

	// The WALArchiving condition message, via postgres_wal_archive_failed.
	obs = base
	obs.WALArchiving = walArchivingFailed
	obs.WALArchivingMessage = bad
	facts, _ = observedDatastoreLifecycleFacts(obs, datastoreCheckpointExtras{})
	if got := find(facts, DatastoreFactPostgresWALArchiveFailed).BackupError; got != want {
		t.Fatalf("wal archive fact backup_error = %q, want %q", got, want)
	}
}
