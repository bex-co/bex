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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/eventvocab"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DatastoreEventFactType is the closed vocabulary of managed-datastore event
// facts — the Database/KeyValue sibling of ServiceEventFactType. The names come
// from eventvocab so the projector here, the retrievable event index, and the
// subscription picker cannot drift; migration 0107's fact_type CHECK is the
// persisted half of the same list.
type DatastoreEventFactType string

const (
	DatastoreFactPostgresUnavailable DatastoreEventFactType = eventvocab.TypePostgresUnavailable
	DatastoreFactPostgresAvailable   DatastoreEventFactType = eventvocab.TypePostgresAvailable
	DatastoreFactKeyValueUnhealthy   DatastoreEventFactType = eventvocab.TypeKeyValueUnhealthy
	DatastoreFactKeyValueAvailable   DatastoreEventFactType = eventvocab.TypeKeyValueAvailable

	DatastoreFactPostgresBackupCompleted  DatastoreEventFactType = eventvocab.TypePostgresBackupCompleted
	DatastoreFactPostgresBackupFailed     DatastoreEventFactType = eventvocab.TypePostgresBackupFailed
	DatastoreFactPostgresRestoreSucceeded DatastoreEventFactType = eventvocab.TypePostgresRestoreSucceeded
	DatastoreFactPostgresRestoreFailed    DatastoreEventFactType = eventvocab.TypePostgresRestoreFailed
	DatastoreFactPostgresUpgradeStarted   DatastoreEventFactType = eventvocab.TypePostgresUpgradeStarted
	DatastoreFactPostgresUpgradeSucceeded DatastoreEventFactType = eventvocab.TypePostgresUpgradeSucceeded
	DatastoreFactPostgresUpgradeFailed    DatastoreEventFactType = eventvocab.TypePostgresUpgradeFailed

	DatastoreFactPostgresPITRCheckpointStarted   DatastoreEventFactType = eventvocab.TypePostgresPITRCheckpointStarted
	DatastoreFactPostgresPITRCheckpointCompleted DatastoreEventFactType = eventvocab.TypePostgresPITRCheckpointCompleted
	DatastoreFactPostgresPITRCheckpointFailed    DatastoreEventFactType = eventvocab.TypePostgresPITRCheckpointFailed
	DatastoreFactPostgresWALArchiveFailed        DatastoreEventFactType = eventvocab.TypePostgresWALArchiveFailed

	DatastoreFactPostgresClusterLeaderChanged DatastoreEventFactType = eventvocab.TypePostgresClusterLeaderChanged
	DatastoreFactPostgresReadReplicaStale     DatastoreEventFactType = eventvocab.TypePostgresReadReplicaStale

	// The platform suspending a Postgres or lifting its suspension (w37/m1013):
	// a service's suspender facts' names, with the suspender (admin or
	// billing) as the fact's ReasonCode, read out as the event's actor. They
	// are database events but no webhook: webhooks' factEvents maps neither.
	DatastoreFactSuspenderAdded   DatastoreEventFactType = DatastoreEventFactType(EventFactSuspenderAdded)
	DatastoreFactSuspenderRemoved DatastoreEventFactType = DatastoreEventFactType(EventFactSuspenderRemoved)
)

// DatastoreKind separates the two managed datastore products. It is the CHECK
// constraint's vocabulary, and it decides which availability names an edge
// takes — Render says a Postgres is "unavailable" and a Key Value is
// "unhealthy", and bex matches that rather than normalizing it away.
const (
	DatastoreKindPostgres = "postgres"
	DatastoreKindKeyValue = "keyvalue"
)

// DatastoreEventFact is one closed, non-secret managed-datastore event record.
// SourceKey is a stable producer identity used for idempotency; it is never
// exposed directly. The backup/version/schedule detail fields are empty on
// every availability fact — they belong to the backup, restore, and major-
// upgrade kinds that share this table.
type DatastoreEventFact struct {
	SourceKey   string
	WorkspaceID string
	DatastoreID string
	DisplayName string
	Kind        string
	Type        DatastoreEventFactType
	At          time.Time
	ReasonCode  string
	BackupName  string
	BackupError string
	VersionFrom string
	VersionTo   string
	// Scheduled distinguishes a nightly backup from an on-demand one. nil
	// means the fact has no schedule dimension at all (every availability
	// fact), which is why it is a pointer rather than a plain bool.
	Scheduled *bool
	// LeaderID is the instance that became primary on a
	// postgres_cluster_leader_changed fact — Render's details.leaderId. Empty
	// on every other kind.
	LeaderID string
	// WALCoverageEnd is when WAL archive coverage stopped advancing on a
	// postgres_wal_archive_failed fact — Render's details.coverageEnd
	// (w37/m1014). Nil when unobserved or on any other kind.
	WALCoverageEnd *time.Time
	// RuntimeSeconds is the whole-second duration of a completed or failed
	// logical export or PITR checkpoint — Render's details.runtimeInSeconds
	// (w37/m1114). Nil when unobserved or on any other kind.
	RuntimeSeconds *int32
	// SourceDatabaseID and RecoveryTargetTime are a postgres_restore_succeeded
	// fact's source Postgres dpg-... id and optional PITR target time — Render's
	// details.sourceDatabaseId and details.targetTime (w37/m1114). Empty/nil on
	// restore-to-latest target times, failed restores, and every other kind.
	SourceDatabaseID   string
	RecoveryTargetTime *time.Time
}

// ObservedDatastoreState is the small level-triggered snapshot the control-plane
// reconciler derives from typed Database/KeyValue status — ObservedServiceState
// with the datastore's own identity (its immutable dpg-/red- metadata.name plus
// the workspace its CR label carries, since a datastore has no apps row to join
// through). Availability is empty outside a running datastore, healthy, or
// unhealthy, and carries the same AvailabilityObserved / ReadyTransitionAt
// contract the App snapshot documents.
type ObservedDatastoreState struct {
	DatastoreID string
	DisplayName string
	WorkspaceID string
	Kind        string
	At          time.Time
	Phase       string
	// Suspended is spec.suspended at observation time. Only the user-driven
	// Suspend verb writes it, so it separates intentional downtime from an
	// outage — a suspended datastore is observed availability-empty, never
	// unavailable (the hibernated-App precedent).
	Suspended            bool
	Availability         string
	AvailabilityObserved bool
	ReasonCode           string
	ReadyTransitionAt    time.Time
	// LastOOMKilledAt is Database.status.lastOOMKilledAt: when a Postgres
	// instance's postgres container was most recently OOM-killed (w37/m1014).
	LastOOMKilledAt time.Time
	// AvailabilitySuppressed is the App snapshot's flag: a guard blanked this
	// pass's conclusion, so it leaves the checkpoint's updated_at alone.
	AvailabilitySuppressed bool

	// LastBackup* mirror Database.status.lastBackup for t002 edge detection.
	// Empty Name means the operator has not yet projected a terminal backup.
	LastBackupName      string
	LastBackupPhase     string // completed | failed
	LastBackupError     string
	LastBackupScheduled bool
	LastBackupAt        time.Time
	LastBackupStartedAt time.Time

	// ActiveBackupName is Database.status.activeBackup: the base backup running
	// now, the start edge of a PITR checkpoint.
	ActiveBackupName string
	ActiveBackupAt   time.Time

	// WALArchiving is the WALArchiving condition: "" unreported (or backups
	// off), walArchivingOK, or walArchivingFailed. WALCoverageEnd is
	// Database.status.walArchiveCoverageEnd when WALArchiving is failed.
	WALArchiving        string
	WALArchivingMessage string
	WALCoverageEnd      time.Time

	// Exports are Database.status.exports that reached a terminal phase —
	// Render's postgres_backup_completed/_failed.
	Exports []ObservedDatastoreExport

	// Recovering is true when Spec.Recovery names a source archive or source
	// database — the Database was created as a restore target (ADR009).
	// RecoverySourceDatabase and RecoveryTargetTime mirror Spec.Recovery so
	// postgres_restore_succeeded persists them (w37/m1114).
	Recovering             bool
	RecoverySourceDatabase string
	RecoveryTargetTime     time.Time

	// SpecVersion / CurrentVersion drive major-upgrade edges. UpgradeFailed
	// is Ready=False with reason MajorVersionUpgradeFailed.
	SpecVersion    string
	CurrentVersion string
	UpgradeFailed  bool

	// CurrentPrimary is Database.status.currentPrimary: the CNPG instance
	// serving as primary. Empty means unreported, which never moves the latch.
	// CurrentPrimarySince is when CNPG promoted it (currentPrimaryTimestamp);
	// zero when unreported.
	CurrentPrimary      string
	CurrentPrimarySince time.Time

	// StaleReadReplicas are Database.status.readReplicaStatuses[] entries that
	// currently report Syncing == false (w4/m511). Empty while all replicas
	// are syncing, unobserved, or the database is suspended.
	StaleReadReplicas []ObservedStaleReadReplica

	// PlatformSuspender is who of the platform holds a Postgres suspended
	// (core.DatabaseSuspenders): admin or billing, "" while it runs or its
	// owner suspended it (w37/m1013). Generation is the CR's
	// metadata.generation, which every suspension and resumption moves, so
	// an older read another bex-api replica commits late is told apart.
	PlatformSuspender string
	Generation        int64

	// Checkpoint-only extras round-tripped by the memStore (PG keeps them in
	// dedicated columns). Producers leave them empty; RecordObserved* fills them.
	RestoreOutcome string
	UpgradeKey     string
}

// ObservedStaleReadReplica is one read replica currently reporting Syncing=false.
type ObservedStaleReadReplica struct {
	Name      string
	StoppedAt time.Time
}

// ObservedDatastoreExport is one terminal logical export.
type ObservedDatastoreExport struct {
	ID          string
	Failed      bool
	Reason      string
	FailureCode string
	StartedAt   time.Time
	CompletedAt time.Time
}

// datastoreCheckpointExtras is the t002 half of the checkpoint row — fields
// the availability CAS does not touch but that must round-trip with it so a
// backup/upgrade edge cannot be lost between passes.
type datastoreCheckpointExtras struct {
	LastBackupName  string
	LastBackupPhase string
	RestoreOutcome  string
	UpgradeKey      string
	// StartedBackup is the base backup whose checkpoint start was reported.
	StartedBackup string
	// WALArchiving latches "" / walArchivingOK / walArchivingFailed; a failure
	// fact fires on the move into failed and re-arms once archiving recovers.
	WALArchiving string
	// ExportsSince is the floor for export facts: exports that finished before
	// the checkpoint first saw this database (or before w5/m141 shipped) are
	// history, not events. Zero until set.
	ExportsSince time.Time
	// CurrentPrimary latches the last primary seen, and CurrentPrimarySince
	// its promotion time, so a primary change records
	// postgres_cluster_leader_changed once and an older re-read never records
	// one backwards (w2/m171).
	CurrentPrimary      string
	CurrentPrimarySince time.Time
	// StaleReplicas maps each currently stale replica name to its episode's
	// SyncStoppedAt stamp (RFC3339 or "unknown"), so each stale episode records
	// one postgres_read_replica_stale fact and recovery re-arms it silently
	// (w4/m511).
	StaleReplicas map[string]string
	// PlatformSuspender latches the platform suspender last seen and
	// SuspenderGeneration the generation it was seen at (w37/m1013). nil is a
	// checkpoint from before the latch: its first pass only records it.
	PlatformSuspender   *string
	SuspenderGeneration int64
}

// datastoreFactTypeFor names the availability edge for one datastore kind.
func datastoreFactTypeFor(kind string, available bool) DatastoreEventFactType {
	if kind == DatastoreKindKeyValue {
		if available {
			return DatastoreFactKeyValueAvailable
		}
		return DatastoreFactKeyValueUnhealthy
	}
	if available {
		return DatastoreFactPostgresAvailable
	}
	return DatastoreFactPostgresUnavailable
}

func validDatastoreKind(kind string) bool {
	return kind == DatastoreKindPostgres || kind == DatastoreKindKeyValue
}

// nextDatastoreAvailability decides what the checkpoint latches, and is where
// "the first Provisioned arms the edge" lives.
//
// A datastore that has never reported Ready is provisioning, not down: for
// managed Postgres the two states are literally indistinguishable at the CR
// (zero ready CNPG instances reports Phase=Provisioning / Reason=Provisioning
// whether the cluster is being created or has just lost its only instance).
// Refusing to latch 'unhealthy' from anything but 'healthy' resolves that
// without asking the CR a question it cannot answer: before the first healthy
// observation the checkpoint stays empty, so no unavailable edge fires and —
// just as importantly — no spurious available edge fires when provisioning
// finally succeeds.
func nextDatastoreAvailability(previous, observed string) string {
	if observed == "unhealthy" && previous != "healthy" && previous != "unhealthy" {
		return previous
	}
	return observed
}

// postgresOOMOutageWindow bounds how far before a Postgres outage's start an
// instance OOM kill may have finished and still be attributed as its cause
// (w37/m1014). Kubelet stamps finishedAt on the node; CNPG drops readyInstances
// and the operator sets Ready=False within seconds. Kills predating the last
// healthy transition are already excluded by previousHealthyAt; this window
// also stops a long-ago transient OOM bounce that never flipped Ready=False
// from tainting a later unrelated outage.
const postgresOOMOutageWindow = 5 * time.Minute

func datastoreOutageReason(obs ObservedDatastoreState, previousHealthyAt, outageAt time.Time) string {
	if obs.Kind != DatastoreKindPostgres || obs.LastOOMKilledAt.IsZero() {
		return obs.ReasonCode
	}
	if !previousHealthyAt.IsZero() && obs.LastOOMKilledAt.Before(previousHealthyAt) {
		return obs.ReasonCode
	}
	anchor := obs.ReadyTransitionAt
	if anchor.IsZero() {
		anchor = outageAt
	}
	if obs.LastOOMKilledAt.Before(anchor.Add(-postgresOOMOutageWindow)) {
		return obs.ReasonCode
	}
	return EventReasonOOMKilled
}

// Capture the label on both kinds of fact, outside the checkpoint diff so a
// rename alone cannot emit an event.
func observedDatastoreFacts(obs ObservedDatastoreState, previousAvailability string, previousChangedAt, previousHealthyAt time.Time, previousExtras datastoreCheckpointExtras) ([]DatastoreEventFact, datastoreCheckpointExtras) {
	facts := observedDatastoreStateFacts(obs, previousAvailability, previousChangedAt, previousHealthyAt)
	lifecycle, nextExtras := observedDatastoreLifecycleFacts(obs, previousExtras)
	facts = append(facts, lifecycle...)
	for i := range facts {
		facts[i].DisplayName = core.BoundText(obs.DisplayName, indexedNameMaxBytes)
	}
	return facts, nextExtras
}

// observedDatastoreStateFacts returns the availability edges this observation
// crossed. Deliberately narrower than the App path's observedStateFacts: a
// datastore's phase moves are covered by audit-derived facts (create, restart,
// plan change), so only the availability dimension produces edges here.
func observedDatastoreStateFacts(obs ObservedDatastoreState, previousAvailability string, previousChangedAt, previousHealthyAt time.Time) []DatastoreEventFact {
	if obs.Availability == previousAvailability {
		return nil
	}
	var typ DatastoreEventFactType
	switch {
	case previousAvailability == "healthy" && obs.Availability == "unhealthy":
		typ = datastoreFactTypeFor(obs.Kind, false)
	case previousAvailability == "unhealthy" && obs.Availability == "healthy":
		typ = datastoreFactTypeFor(obs.Kind, true)
	default:
		return nil
	}
	at := availabilityEdgeAt(obs.ReadyTransitionAt, previousChangedAt, obs.At) // w4/196
	reason := obs.ReasonCode
	if typ == DatastoreFactPostgresUnavailable {
		reason = datastoreOutageReason(obs, previousHealthyAt, at)
	}
	return []DatastoreEventFact{{
		SourceKey:   datastoreFactSourceKey(obs, typ),
		WorkspaceID: obs.WorkspaceID,
		DatastoreID: obs.DatastoreID,
		Kind:        obs.Kind,
		Type:        typ,
		At:          at,
		ReasonCode:  reason,
	}}
}

// datastoreFactSourceKey keys an availability edge on the operator-side Ready
// transition backing it, so a resync or a process restart that re-derives the
// same conclusion replays onto the same row instead of appending a duplicate.
// A condition carrying no timestamp falls back to the observation clock: two
// successive edges of the same kind would otherwise collapse onto one key and
// the second would be silently dropped, which is the one failure mode worse
// than a duplicate.
func datastoreFactSourceKey(obs ObservedDatastoreState, typ DatastoreEventFactType) string {
	at := obs.ReadyTransitionAt
	if at.IsZero() {
		at = obs.At
	}
	return fmt.Sprintf("observed:%s:%s:%d", obs.DatastoreID, typ, at.UTC().UnixNano())
}

const insertDatastoreEventFactSQL = `
INSERT INTO datastore_event_facts (
    source_key, workspace_id, datastore_id, kind, fact_type, at, reason_code,
    backup_name, backup_error, version_from, version_to, scheduled, leader_id, display_name,
    wal_coverage_end, runtime_seconds, source_database_id, recovery_target_time
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (source_key) DO NOTHING`

// RecordObservedDatastoreState atomically advances a datastore checkpoint and
// appends any availability edge it crossed — the Database/KeyValue twin of
// RecordObservedServiceState. The first observation is a baseline; replaying
// the same observation is a no-op.
//
// As there, an observation that would write nothing takes no lock: it moves no
// checkpoint column, and every fact it derives is already recorded (w22/140).
func (s *PGStore) RecordObservedDatastoreState(ctx context.Context, obs ObservedDatastoreState) ([]DatastoreEventFact, error) {
	if obs.DatastoreID == "" || obs.WorkspaceID == "" {
		return nil, fmt.Errorf("observed datastore state requires datastore and workspace id")
	}
	if !validDatastoreKind(obs.Kind) {
		return nil, fmt.Errorf("invalid datastore kind %q", obs.Kind)
	}
	if obs.Availability != "" && obs.Availability != "healthy" && obs.Availability != "unhealthy" {
		return nil, fmt.Errorf("invalid availability %q", obs.Availability)
	}
	if obs.ReasonCode != "" && obs.ReasonCode != EventReasonReadinessFailed && obs.ReasonCode != EventReasonOOMKilled {
		return nil, fmt.Errorf("invalid observed reason code %q", obs.ReasonCode)
	}
	if obs.AvailabilitySuppressed && obs.AvailabilityObserved {
		return nil, fmt.Errorf("observed datastore state cannot be both suppressed and observed")
	}
	if obs.At.IsZero() {
		obs.At = time.Now().UTC()
	}
	// Only an observed healthy conclusion moves the recorded healthy-transition
	// reference; COALESCE below keeps the stored value when this pass has none
	// to offer, so a healthy re-observation without a timestamp never erases a
	// newer recorded one. Same contract as the App checkpoint's.
	var healthyTransition *time.Time
	if obs.AvailabilityObserved && obs.Availability == "healthy" {
		healthyTransition = nullTime(obs.ReadyTransitionAt.UTC())
	}

	unlocked, err := readDatastoreCheckpoint(ctx, s.Pool, datastoreCheckpointSQL, obs.DatastoreID)
	switch {
	case err == nil:
		if _, facts, next := nextDatastoreCheckpoint(unlocked, obs); next.sameRow(unlocked) {
			recorded, err := s.datastoreFactsRecorded(ctx, facts)
			if err != nil {
				return nil, fmt.Errorf("record observed datastore state: %w", err)
			}
			if recorded {
				return nil, nil
			}
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("record observed datastore state: %w", err)
	}

	var inserted []DatastoreEventFact
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		cp, err := readDatastoreCheckpoint(ctx, tx, selectDatastoreCheckpointSQL, obs.DatastoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			// The baseline latches through the same arming rule as every later
			// pass, so a first-ever observation caught mid-provisioning records
			// an empty availability rather than an unhealthy one. Lifecycle
			// extras (backup/restore/upgrade) also baseline without emitting —
			// a Database created mid-restore must not fire restore_succeeded
			// until it actually reaches Ready after the checkpoint exists.
			baseline := nextDatastoreAvailability("", obs.Availability)
			baselineExtras := datastoreBaselineExtras(obs)
			baselineStale, marshalErr := marshalStaleReplicas(baselineExtras.StaleReplicas)
			if marshalErr != nil {
				return marshalErr
			}
			tag, insertErr := tx.Exec(ctx,
				`INSERT INTO datastore_observed_checkpoints
				     (datastore_id, workspace_id, kind, phase, availability, suspended, updated_at, healthy_transition_at,
				      last_backup_name, last_backup_phase, restore_outcome, upgrade_key,
				      started_backup, wal_archiving, exports_since, current_primary, current_primary_since, stale_replicas,
				      platform_suspender, suspender_generation)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
				 ON CONFLICT (datastore_id) DO NOTHING`,
				obs.DatastoreID, obs.WorkspaceID, obs.Kind, obs.Phase, baseline, obs.Suspended, obs.At, healthyTransition,
				baselineExtras.LastBackupName, baselineExtras.LastBackupPhase,
				baselineExtras.RestoreOutcome, baselineExtras.UpgradeKey,
				baselineExtras.StartedBackup, baselineExtras.WALArchiving, nullTime(baselineExtras.ExportsSince),
				baselineExtras.CurrentPrimary, nullTime(baselineExtras.CurrentPrimarySince), baselineStale,
				baselineExtras.PlatformSuspender, baselineExtras.SuspenderGeneration)
			if insertErr != nil {
				return insertErr
			}
			if tag.RowsAffected() > 0 {
				return nil
			}
			cp, err = readDatastoreCheckpoint(ctx, tx, selectDatastoreCheckpointSQL, obs.DatastoreID)
		}
		if err != nil {
			return err
		}

		obs, facts, next := nextDatastoreCheckpoint(cp, obs)
		for _, fact := range facts {
			written, err := insertDatastoreEventFactTx(ctx, tx, fact)
			if err != nil {
				return err
			}
			if written {
				inserted = append(inserted, fact)
			}
		}
		nextStale, err := marshalStaleReplicas(next.Extras.StaleReplicas)
		if err != nil {
			return err
		}
		// IS DISTINCT FROM makes the steady state a no-op instead of a row
		// write: the reconciler observes every datastore on every resync and
		// almost none of them changed. Same guard the App checkpoint uses.
		// Lifecycle extras join the guard so a backup completion that doesn't
		// change availability still writes. updated_at is the next edge's
		// floor and, as on the App checkpoint, a suppressed pass leaves it
		// alone (w5/m113): a lost instance's debounced first pass still
		// records Ready → Provisioning. The guard's columns are the ones
		// datastoreCheckpoint.sameRow compares: a column added here is
		// added there, or the unlocked check above skips its change.
		_, err = tx.Exec(ctx,
			`UPDATE datastore_observed_checkpoints
			 SET workspace_id = $2, phase = $3, availability = $4, suspended = $5,
			     updated_at = CASE WHEN $12 THEN updated_at ELSE $6 END,
			     healthy_transition_at = COALESCE($7, healthy_transition_at),
			     last_backup_name = $8, last_backup_phase = $9,
			     restore_outcome = $10, upgrade_key = $11,
			     started_backup = $13, wal_archiving = $14, exports_since = $15,
			     current_primary = $16, current_primary_since = $17, stale_replicas = $18,
			     platform_suspender = $19, suspender_generation = $20
			 WHERE datastore_id = $1
			   AND (workspace_id, phase, availability, suspended,
			        last_backup_name, last_backup_phase, restore_outcome, upgrade_key,
			        started_backup, wal_archiving, exports_since, current_primary, current_primary_since, stale_replicas,
			        platform_suspender, suspender_generation)
			       IS DISTINCT FROM ($2, $3, $4, $5, $8, $9, $10, $11, $13, $14, $15, $16, $17, $18, $19, $20)`,
			obs.DatastoreID, next.WorkspaceID, next.Phase, next.Availability, next.Suspended, obs.At, healthyTransition,
			next.Extras.LastBackupName, next.Extras.LastBackupPhase,
			next.Extras.RestoreOutcome, next.Extras.UpgradeKey, obs.AvailabilitySuppressed,
			next.Extras.StartedBackup, next.Extras.WALArchiving, nullTime(next.Extras.ExportsSince),
			next.Extras.CurrentPrimary, nullTime(next.Extras.CurrentPrimarySince), nextStale,
			next.Extras.PlatformSuspender, next.Extras.SuspenderGeneration)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("record observed datastore state: %w", err)
	}
	return inserted, nil
}

// datastoreCheckpoint is one datastore's checkpoint row as the edge rules read
// it.
type datastoreCheckpoint struct {
	WorkspaceID  string
	Phase        string
	Availability string
	Suspended    bool
	// ChangedAt (updated_at) and HealthyAt (healthy_transition_at) move only
	// with a change of the columns sameRow compares, so they are not among them.
	ChangedAt time.Time
	HealthyAt time.Time
	Extras    datastoreCheckpointExtras
}

// datastoreCheckpointSQL reads one datastore's checkpoint.
const datastoreCheckpointSQL = `SELECT workspace_id, phase, availability, suspended,
	last_backup_name, last_backup_phase, restore_outcome, upgrade_key,
	started_backup, wal_archiving, exports_since, current_primary, current_primary_since, stale_replicas,
	platform_suspender, suspender_generation, healthy_transition_at, updated_at
	FROM datastore_observed_checkpoints WHERE datastore_id = $1`

// selectDatastoreCheckpointSQL is datastoreCheckpointSQL with the row locked.
const selectDatastoreCheckpointSQL = datastoreCheckpointSQL + ` FOR UPDATE`

// readDatastoreCheckpoint reads datastoreID's checkpoint with query, one of the
// two above.
func readDatastoreCheckpoint(ctx context.Context, q rowQuerier, query, datastoreID string) (datastoreCheckpoint, error) {
	var cp datastoreCheckpoint
	var exportsSince, primarySince, healthyAt *time.Time
	var staleReplicas []byte
	if err := q.QueryRow(ctx, query, datastoreID).Scan(&cp.WorkspaceID, &cp.Phase, &cp.Availability, &cp.Suspended,
		&cp.Extras.LastBackupName, &cp.Extras.LastBackupPhase,
		&cp.Extras.RestoreOutcome, &cp.Extras.UpgradeKey,
		&cp.Extras.StartedBackup, &cp.Extras.WALArchiving, &exportsSince,
		&cp.Extras.CurrentPrimary, &primarySince, &staleReplicas,
		&cp.Extras.PlatformSuspender, &cp.Extras.SuspenderGeneration, &healthyAt, &cp.ChangedAt); err != nil {
		return cp, err
	}
	if healthyAt != nil {
		cp.HealthyAt = healthyAt.UTC()
	}
	if exportsSince != nil {
		cp.Extras.ExportsSince = exportsSince.UTC()
	}
	if primarySince != nil {
		cp.Extras.CurrentPrimarySince = primarySince.UTC()
	}
	stale, err := unmarshalStaleReplicas(staleReplicas)
	cp.Extras.StaleReplicas = stale
	return cp, err
}

// nextDatastoreCheckpoint decides what obs records against cp: obs with the
// availability the checkpoint latches, the facts it crosses and the checkpoint
// it leaves. The write under the checkpoint's lock and the unlocked check
// before it both decide through it, so the check cannot skip what the write
// would record (w22/140).
func nextDatastoreCheckpoint(cp datastoreCheckpoint, obs ObservedDatastoreState) (ObservedDatastoreState, []DatastoreEventFact, datastoreCheckpoint) {
	if obs.AvailabilityObserved {
		obs.Availability = nextDatastoreAvailability(cp.Availability, obs.Availability)
	} else {
		obs.Availability = cp.Availability
	}
	facts, extras := observedDatastoreFacts(obs, cp.Availability, cp.ChangedAt, cp.HealthyAt, cp.Extras)
	next := cp
	next.WorkspaceID, next.Phase, next.Availability, next.Suspended, next.Extras = obs.WorkspaceID, obs.Phase, obs.Availability, obs.Suspended, extras
	return obs, facts, next
}

// sameRow reports whether c and o agree on every column the checkpoint's
// UPDATE guards on, so writing o over c would change nothing.
func (c datastoreCheckpoint) sameRow(o datastoreCheckpoint) bool {
	return c.WorkspaceID == o.WorkspaceID && c.Phase == o.Phase && c.Availability == o.Availability &&
		c.Suspended == o.Suspended && c.Extras.equal(o.Extras)
}

// equal reports whether e and o store the same columns: empty and missing
// stale-replica maps both store '{}', a missing time stores NULL, and a nil
// suspender stores NULL apart from an empty one.
func (e datastoreCheckpointExtras) equal(o datastoreCheckpointExtras) bool {
	return e.LastBackupName == o.LastBackupName && e.LastBackupPhase == o.LastBackupPhase &&
		e.RestoreOutcome == o.RestoreOutcome && e.UpgradeKey == o.UpgradeKey &&
		e.StartedBackup == o.StartedBackup && e.WALArchiving == o.WALArchiving &&
		e.ExportsSince.Equal(o.ExportsSince) &&
		e.CurrentPrimary == o.CurrentPrimary && e.CurrentPrimarySince.Equal(o.CurrentPrimarySince) &&
		maps.Equal(e.StaleReplicas, o.StaleReplicas) &&
		equalStringPtrs(e.PlatformSuspender, o.PlatformSuspender) && e.SuspenderGeneration == o.SuspenderGeneration
}

// datastoreFactsRecorded reports whether every fact is already recorded under
// its source key, so inserting them again writes nothing. A completed export
// stays in a Database's status, and its fact is derived again on every pass.
func (s *PGStore) datastoreFactsRecorded(ctx context.Context, facts []DatastoreEventFact) (bool, error) {
	if len(facts) == 0 {
		return true, nil
	}
	keys := make([]string, 0, len(facts))
	for _, fact := range facts {
		keys = append(keys, fact.SourceKey)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	var recorded int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM datastore_event_facts WHERE source_key = ANY($1)`, keys).Scan(&recorded)
	return recorded == len(keys), err
}

// datastoreBaselineExtras is the lifecycle half of a first-ever checkpoint:
// whatever is already true is recorded as seen, so the baseline emits nothing
// — a Database created mid-restore must not fire restore_succeeded until it
// actually reaches Ready after the checkpoint exists, and an export or a WAL
// failure that predates the checkpoint is history.
func datastoreBaselineExtras(obs ObservedDatastoreState) datastoreCheckpointExtras {
	extras := datastoreCheckpointExtras{
		LastBackupName:  obs.LastBackupName,
		LastBackupPhase: obs.LastBackupPhase,
		// An in-flight base backup is not marked started: its completion is
		// not in the baseline either, so the next pass reports both ends of it.
		// Marking it seen left a lone checkpoint_completed for the backup a new
		// Database takes at bootstrap, which the first pass usually catches
		// mid-flight (w5/m141 live walk).
		WALArchiving: obs.WALArchiving,
		ExportsSince: exportFloor(obs),
		// The primary a database is first seen with is its creation, not a
		// change: Render records no leader change at create.
		CurrentPrimary:      obs.CurrentPrimary,
		CurrentPrimarySince: obs.CurrentPrimarySince,
		StaleReplicas:       staleReplicaLatchMap(obs.StaleReadReplicas),
		// A suspension the platform made before the checkpoint is history.
		PlatformSuspender:   &obs.PlatformSuspender,
		SuspenderGeneration: obs.Generation,
	}
	if obs.Recovering && obs.AvailabilityObserved && obs.Availability == "healthy" {
		extras.RestoreOutcome = "succeeded"
	}
	if obs.Recovering && obs.Phase == string(appv1alpha1.DBPhaseFailed) {
		extras.RestoreOutcome = "failed"
	}
	if obs.Phase == string(appv1alpha1.DBPhaseUpgrading) && obs.SpecVersion != "" && obs.CurrentVersion != "" && obs.SpecVersion != obs.CurrentVersion {
		extras.UpgradeKey = fmt.Sprintf("%s:upgrade:%s-%s:started", obs.DatastoreID, obs.CurrentVersion, obs.SpecVersion)
	}
	return extras
}

func marshalStaleReplicas(m map[string]string) ([]byte, error) {
	if len(m) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func unmarshalStaleReplicas(raw []byte) (map[string]string, error) {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil, nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("unmarshal stale_replicas: %w", err)
	}
	if len(m) == 0 {
		return nil, nil
	}
	return m, nil
}

// insertDatastoreEventFactTx reports whether the row was new: a fact already
// recorded under its source key (an export seen on an earlier pass) is not.
func insertDatastoreEventFactTx(ctx context.Context, tx pgx.Tx, fact DatastoreEventFact) (bool, error) {
	tag, err := tx.Exec(ctx, insertDatastoreEventFactSQL,
		fact.SourceKey, fact.WorkspaceID, fact.DatastoreID, fact.Kind, fact.Type, fact.At,
		fact.ReasonCode, fact.BackupName, fact.BackupError, fact.VersionFrom, fact.VersionTo,
		fact.Scheduled, fact.LeaderID, fact.DisplayName, fact.WALCoverageEnd,
		fact.RuntimeSeconds, fact.SourceDatabaseID, fact.RecoveryTargetTime)
	return err == nil && tag.RowsAffected() > 0, err
}

// LastDatastoreHealthyTransitionAt returns the Ready=True transition time
// recorded with the datastore's CURRENT healthy checkpoint — the reference the
// reconciler's stale-conclusion guard orders an unhealthy edge against. Zero
// when there is no healthy checkpoint right now or its transition time is
// unknown; like the App path, the guard must then fail open toward recording
// real outages, never toward silence.
func (s *PGStore) LastDatastoreHealthyTransitionAt(ctx context.Context, datastoreID string) (time.Time, error) {
	var at *time.Time
	err := s.Pool.QueryRow(ctx,
		`SELECT healthy_transition_at FROM datastore_observed_checkpoints
		 WHERE datastore_id = $1 AND availability = 'healthy'`,
		datastoreID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("last datastore healthy transition: %w", err)
	}
	if at == nil {
		return time.Time{}, nil
	}
	return at.UTC(), nil
}
