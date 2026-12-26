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
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// storableBackupError is s as the datastore_event_facts.backup_error text
// column can store it: NUL and invalid bytes dropped, as core.BoundText at
// full length. The three sources it bounds — status.lastBackup.error, an
// export's reason, and the WALArchiving condition message — quote backup
// tooling and object-store errors, whose bytes Postgres refuses at bind
// time (SQLSTATE 22021), failing the whole observation transaction every
// pass. Valid messages are unchanged.
func storableBackupError(s string) string {
	return core.BoundText(s, len(s))
}

// observedDatastoreLifecycleFacts returns backup, restore, and major-upgrade
// edges crossed between the previous checkpoint extras and this observation
// (w3/m82 t002). Availability edges live in observedDatastoreStateFacts —
// keep them apart so a backup completion cannot accidentally clear an outage.
func observedDatastoreLifecycleFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras) (facts []DatastoreEventFact, next datastoreCheckpointExtras) {
	next = previous
	if obs.Kind != DatastoreKindPostgres {
		return nil, next
	}
	facts = append(facts, checkpointStartedFacts(obs, previous, &next)...)
	facts = append(facts, backupFacts(obs, previous, &next)...)
	facts = append(facts, exportFacts(obs, previous, &next)...)
	facts = append(facts, walArchiveFacts(obs, previous, &next)...)
	facts = append(facts, restoreFacts(obs, previous, &next)...)
	facts = append(facts, upgradeFacts(obs, previous, &next)...)
	facts = append(facts, leaderFacts(obs, previous, &next)...)
	facts = append(facts, readReplicaStaleFacts(obs, previous, &next)...)
	facts = append(facts, datastoreSuspenderFacts(obs, previous, &next)...)
	return facts, next
}

// datastoreSuspenderFacts reports the platform suspending a Postgres or
// lifting its suspension — Render's suspender_added / suspender_removed, with
// the suspender (admin or billing) as its actor (w37/m1013) — once per change
// of its platform suspender. Its owner's own suspend and resume are audit rows
// (postgres.Suspend, postgres.Resume), and so is the lifting of a storage-full
// suspension: only its owner's Resume lifts one, so admin going away records
// nothing here, or that resumption would read twice. The first pass over a
// checkpoint, a new one or one from before the latch, only records the
// suspender: a suspension made before it is history.
//
// Two bex-api replicas observe the same Database, and either may commit a
// pass it read before the other's newer one. Every suspension and resumption
// moves the CR's generation, so a pass read at an older generation than the
// latched one neither records nor moves the latch. The source key names the
// change and the generation it was made at, so two passes that both see it
// share one row.
func datastoreSuspenderFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if previous.PlatformSuspender != nil && obs.Generation < previous.SuspenderGeneration {
		return nil
	}
	next.PlatformSuspender, next.SuspenderGeneration = &obs.PlatformSuspender, obs.Generation
	if previous.PlatformSuspender == nil || *previous.PlatformSuspender == obs.PlatformSuspender {
		return nil
	}
	var facts []DatastoreEventFact
	if lifted := *previous.PlatformSuspender; lifted != "" && lifted != core.SuspenderAdmin {
		facts = append(facts, datastoreSuspenderFact(obs, DatastoreFactSuspenderRemoved, lifted))
	}
	if obs.PlatformSuspender != "" {
		facts = append(facts, datastoreSuspenderFact(obs, DatastoreFactSuspenderAdded, obs.PlatformSuspender))
	}
	return facts
}

// datastoreSuspenderFact is one suspender added or lifted, keyed on the
// generation that made the change, or on the observation's time for a CR that
// reports none.
func datastoreSuspenderFact(obs ObservedDatastoreState, typ DatastoreEventFactType, suspender string) DatastoreEventFact {
	key := fmt.Sprintf("%s:%s:%s:generation-%d", obs.DatastoreID, typ, suspender, obs.Generation)
	if obs.Generation == 0 {
		key = fmt.Sprintf("%s:%s:%s:%d", obs.DatastoreID, typ, suspender, obs.At.UTC().UnixNano())
	}
	return DatastoreEventFact{
		SourceKey:   key,
		WorkspaceID: obs.WorkspaceID,
		DatastoreID: obs.DatastoreID,
		Kind:        obs.Kind,
		Type:        typ,
		At:          obs.At,
		ReasonCode:  suspender,
	}
}

// platformSuspender is the platform's suspender among a Postgres's
// suspenders: admin or billing, "" for none or its owner's.
func platformSuspender(suspenders []string) string {
	for _, s := range suspenders {
		if s != core.SuspenderUser {
			return s
		}
	}
	return ""
}

// leaderFacts reports the primary moving to another instance — Render's
// postgres_cluster_leader_changed (w2/m171) — once per promotion, whether CNPG
// failed over on its own or the failover verb asked for a switchover. The
// first primary a database reports is its creation, not a change: the
// baseline and a checkpoint that predates this latch (empty) only record it.
// An unreported primary leaves the latch alone, so a CNPG read that failed
// cannot turn the next good read into a change.
//
// Two bex-api replicas observe the same Database, and either may commit a
// pass it read before the other's newer one. CNPG's promotion time orders
// them: a pass whose primary was promoted no later than the latched one is
// an older re-read, so it neither records nor moves the latch — otherwise it
// would record a phantom change back to the old primary and another forward
// again. When either side lacks a promotion time the change records (fail
// open toward a real failover, never toward silence). The source key names
// the promotion itself, so two passes that both see it share one row.
func leaderFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if obs.CurrentPrimary == "" {
		return nil
	}
	ordered := !obs.CurrentPrimarySince.IsZero() && !previous.CurrentPrimarySince.IsZero()
	if ordered && !obs.CurrentPrimarySince.After(previous.CurrentPrimarySince) {
		return nil
	}
	next.CurrentPrimary = obs.CurrentPrimary
	if !obs.CurrentPrimarySince.IsZero() {
		next.CurrentPrimarySince = obs.CurrentPrimarySince
	}
	if previous.CurrentPrimary == "" || obs.CurrentPrimary == previous.CurrentPrimary {
		return nil
	}
	at := obs.CurrentPrimarySince
	if at.IsZero() {
		at = obs.At
	}
	return []DatastoreEventFact{{
		SourceKey:   fmt.Sprintf("%s:leader:%s:%d", obs.DatastoreID, obs.CurrentPrimary, at.UTC().UnixNano()),
		WorkspaceID: obs.WorkspaceID,
		DatastoreID: obs.DatastoreID,
		Kind:        obs.Kind,
		Type:        DatastoreFactPostgresClusterLeaderChanged,
		At:          at,
		LeaderID:    obs.CurrentPrimary,
	}}
}

const staleReplicaUnknownStamp = "unknown"

func staleReplicaEpisodeStamp(stoppedAt time.Time) string {
	if stoppedAt.IsZero() {
		return staleReplicaUnknownStamp
	}
	return stoppedAt.UTC().Format(time.RFC3339)
}

func staleReplicaLatchMap(replicas []ObservedStaleReadReplica) map[string]string {
	if len(replicas) == 0 {
		return nil
	}
	out := make(map[string]string, len(replicas))
	for _, rep := range replicas {
		if rep.Name == "" {
			continue
		}
		out[rep.Name] = staleReplicaEpisodeStamp(rep.StoppedAt)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// readReplicaStaleFacts reports each named read replica whose syncing flag
// flipped to false — Render's postgres_read_replica_stale (w4/m511) — once per
// (replica, syncStoppedAt) episode. Recovery removes the replica from the
// latch without emitting an event (Render has no recovery event) and re-arms
// it so a later break records a second event. An older SyncStoppedAt committed
// late by another bex-api replica neither emits nor moves the latch backwards.
func readReplicaStaleFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if obs.Suspended || len(obs.StaleReadReplicas) == 0 {
		next.StaleReplicas = nil
		return nil
	}
	sorted := slices.Clone(obs.StaleReadReplicas)
	slices.SortFunc(sorted, func(a, b ObservedStaleReadReplica) int {
		return cmp.Compare(a.Name, b.Name)
	})
	nextMap := make(map[string]string, len(sorted))
	var facts []DatastoreEventFact
	for _, rep := range sorted {
		if rep.Name == "" {
			continue
		}
		stamp := staleReplicaEpisodeStamp(rep.StoppedAt)
		prevStamp, existed := previous.StaleReplicas[rep.Name]
		if existed {
			if prevStamp == stamp {
				nextMap[rep.Name] = prevStamp
				continue
			}
			if prevTime, err := time.Parse(time.RFC3339, prevStamp); err == nil && !rep.StoppedAt.IsZero() && !rep.StoppedAt.After(prevTime) {
				nextMap[rep.Name] = prevStamp
				continue
			}
		}
		nextMap[rep.Name] = stamp
		keyAt := rep.StoppedAt
		if keyAt.IsZero() {
			keyAt = obs.At
		}
		facts = append(facts, DatastoreEventFact{
			SourceKey:   fmt.Sprintf("%s:replica_stale:%s:%d", obs.DatastoreID, rep.Name, keyAt.UTC().UnixNano()),
			WorkspaceID: obs.WorkspaceID,
			DatastoreID: obs.DatastoreID,
			Kind:        obs.Kind,
			Type:        DatastoreFactPostgresReadReplicaStale,
			At:          obs.At,
		})
	}
	if len(nextMap) == 0 {
		next.StaleReplicas = nil
	} else {
		next.StaleReplicas = nextMap
	}
	return facts
}

// checkpointStartedFacts reports a CNPG base backup starting — Render's
// postgres_pitr_checkpoint_started — once per backup name, while it runs. A
// backup that both started and finished between two passes gets its start
// from backupFacts instead.
func checkpointStartedFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if obs.ActiveBackupName == "" || obs.ActiveBackupName == previous.StartedBackup {
		return nil
	}
	next.StartedBackup = obs.ActiveBackupName
	at := obs.ActiveBackupAt
	if at.IsZero() {
		at = obs.At
	}
	return []DatastoreEventFact{checkpointStartedFact(obs, obs.ActiveBackupName, at)}
}

// checkpointStartedFact is one backup's start. Its source key is per backup,
// so the running and the finished observation of it record one row.
func checkpointStartedFact(obs ObservedDatastoreState, backup string, at time.Time) DatastoreEventFact {
	return DatastoreEventFact{
		SourceKey:   fmt.Sprintf("%s:checkpoint:%s:started", obs.DatastoreID, backup),
		WorkspaceID: obs.WorkspaceID,
		DatastoreID: obs.DatastoreID,
		Kind:        obs.Kind,
		Type:        DatastoreFactPostgresPITRCheckpointStarted,
		At:          at,
		BackupName:  backup,
	}
}

// backupFacts reports a CNPG base backup's outcome. Every base backup —
// nightly or the post-upgrade one — is a point-in-time-recovery checkpoint in
// Render's vocabulary; postgres_backup_* belongs to exports (exportFacts).
func backupFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if obs.LastBackupName == "" {
		return nil
	}
	// Same backup name already projected — no new edge, even if the operator
	// rewrites status.lastBackup on every pass.
	if obs.LastBackupName == previous.LastBackupName && obs.LastBackupPhase == previous.LastBackupPhase {
		return nil
	}
	next.LastBackupName = obs.LastBackupName
	next.LastBackupPhase = obs.LastBackupPhase
	var typ DatastoreEventFactType
	switch obs.LastBackupPhase {
	case "completed":
		typ = DatastoreFactPostgresPITRCheckpointCompleted
	case "failed":
		typ = DatastoreFactPostgresPITRCheckpointFailed
	default:
		return nil
	}
	at := obs.LastBackupAt
	if at.IsZero() {
		at = obs.At
	}
	scheduled := obs.LastBackupScheduled
	var facts []DatastoreEventFact
	// Render reports every checkpoint's start. A small database's backup often
	// starts and ends between two passes (seconds, live in w5/m141), so report
	// its start here, dated by CNPG's own startedAt, unless it is the backup
	// last reported running; an earlier recorded start dedupes on its key.
	// Compared with next, not previous: checkpointStartedFacts ran first and
	// may have just reported this very backup still listed as active.
	if next.StartedBackup != obs.LastBackupName {
		startedAt := obs.LastBackupStartedAt
		if startedAt.IsZero() {
			startedAt = at
		}
		facts = append(facts, checkpointStartedFact(obs, obs.LastBackupName, startedAt))
		if obs.ActiveBackupName == "" {
			next.StartedBackup = obs.LastBackupName
		}
	}
	return append(facts, DatastoreEventFact{
		SourceKey:      fmt.Sprintf("%s:backup:%s", obs.DatastoreID, obs.LastBackupName),
		WorkspaceID:    obs.WorkspaceID,
		DatastoreID:    obs.DatastoreID,
		Kind:           obs.Kind,
		Type:           typ,
		At:             at,
		BackupName:     obs.LastBackupName,
		BackupError:    storableBackupError(obs.LastBackupError),
		Scheduled:      &scheduled,
		RuntimeSeconds: observedRuntimeSeconds(obs.LastBackupStartedAt, obs.LastBackupAt),
	})
}

// observedRuntimeSeconds returns the whole-second duration when started and
// completed are both present and completed is strictly after started, rounding
// sub-second spans to the nearest whole second. Returns nil when either
// timestamp is zero, completed <= started, or the span overflows int32.
func observedRuntimeSeconds(started, completed time.Time) *int32 {
	if started.IsZero() || completed.IsZero() || !completed.After(started) {
		return nil
	}
	secs := math.Round(completed.Sub(started).Seconds())
	if secs < 0 || secs > math.MaxInt32 {
		return nil
	}
	v := int32(secs)
	return &v
}

func exportFailureReasonCode(code string) string {
	switch appv1alpha1.DatabaseExportFailureCode(code) {
	case appv1alpha1.DatabaseExportFailureTimedOut:
		return EventReasonTimedOut
	case appv1alpha1.DatabaseExportFailureRetriesExhausted:
		return EventReasonRetriesExhausted
	default:
		return ""
	}
}

// WAL-archiving states an observation and the checkpoint latch carry; ""
// means unreported or backups off.
const (
	walArchivingOK     = "ok"
	walArchivingFailed = "failed"
)

// exportFloorGrace backs the first export floor off the observation time: an
// export Job that finished just before this pass may not be in status yet.
const exportFloorGrace = 5 * time.Minute

// exportFloor is the first ExportsSince for a database: below every export
// already visible (they are history), and a grace period before this pass so
// an export the operator records a little late still reports.
func exportFloor(obs ObservedDatastoreState) time.Time {
	floor := obs.At.Add(-exportFloorGrace)
	for _, export := range obs.Exports {
		if export.CompletedAt.After(floor) {
			floor = export.CompletedAt
		}
	}
	return floor
}

// exportFacts reports each logical export reaching available or failed —
// Render's postgres_backup_completed/_failed — exactly once (the source key is
// the export id). Exports that finished before ExportsSince are history: the
// first pass that sees a database only sets the floor.
func exportFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if previous.ExportsSince.IsZero() {
		next.ExportsSince = exportFloor(obs)
		return nil
	}
	var facts []DatastoreEventFact
	for _, export := range obs.Exports {
		if export.ID == "" || !export.CompletedAt.After(previous.ExportsSince) {
			continue
		}
		typ := DatastoreFactPostgresBackupCompleted
		var reasonCode string
		if export.Failed {
			typ = DatastoreFactPostgresBackupFailed
			reasonCode = exportFailureReasonCode(export.FailureCode)
		}
		facts = append(facts, DatastoreEventFact{
			SourceKey:      fmt.Sprintf("%s:export:%s", obs.DatastoreID, export.ID),
			WorkspaceID:    obs.WorkspaceID,
			DatastoreID:    obs.DatastoreID,
			Kind:           obs.Kind,
			Type:           typ,
			At:             export.CompletedAt,
			ReasonCode:     reasonCode,
			BackupName:     export.ID,
			BackupError:    storableBackupError(export.Reason),
			RuntimeSeconds: observedRuntimeSeconds(export.StartedAt, export.CompletedAt),
		})
	}
	return facts
}

// walArchiveFacts reports WAL archiving starting to fail — Render's
// postgres_wal_archive_failed — once per failure; recovery re-arms it. A
// failure seen while the database is suspended, upgrading or restoring is
// expected noise: it neither fires nor latches, so it fires afterwards if it
// persists.
func walArchiveFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if obs.WALArchiving == walArchivingFailed && (obs.Suspended || obs.Recovering || obs.Phase == string(appv1alpha1.DBPhaseUpgrading)) {
		return nil
	}
	next.WALArchiving = obs.WALArchiving
	if obs.WALArchiving != walArchivingFailed || previous.WALArchiving == walArchivingFailed {
		return nil
	}
	return []DatastoreEventFact{{
		SourceKey:      fmt.Sprintf("%s:wal_archive_failed:%d", obs.DatastoreID, obs.At.UnixNano()),
		WorkspaceID:    obs.WorkspaceID,
		DatastoreID:    obs.DatastoreID,
		Kind:           obs.Kind,
		Type:           DatastoreFactPostgresWALArchiveFailed,
		At:             obs.At,
		BackupError:    storableBackupError(obs.WALArchivingMessage),
		WALCoverageEnd: nullTime(obs.WALCoverageEnd.UTC()),
	}}
}

func restoreFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	if !obs.Recovering || previous.RestoreOutcome != "" {
		return nil
	}
	var typ DatastoreEventFactType
	var outcome string
	switch {
	case obs.AvailabilityObserved && obs.Availability == "healthy":
		typ = DatastoreFactPostgresRestoreSucceeded
		outcome = "succeeded"
	case obs.Phase == string(appv1alpha1.DBPhaseFailed):
		typ = DatastoreFactPostgresRestoreFailed
		outcome = "failed"
	default:
		return nil
	}
	next.RestoreOutcome = outcome
	fact := DatastoreEventFact{
		SourceKey:   fmt.Sprintf("%s:restore:%s", obs.DatastoreID, outcome),
		WorkspaceID: obs.WorkspaceID,
		DatastoreID: obs.DatastoreID,
		Kind:        obs.Kind,
		Type:        typ,
		At:          obs.At,
	}
	if typ == DatastoreFactPostgresRestoreSucceeded {
		fact.SourceDatabaseID = obs.RecoverySourceDatabase
		fact.RecoveryTargetTime = nullTime(obs.RecoveryTargetTime.UTC())
	}
	return []DatastoreEventFact{fact}
}

func upgradeFacts(obs ObservedDatastoreState, previous datastoreCheckpointExtras, next *datastoreCheckpointExtras) []DatastoreEventFact {
	// Without both ends of the version pair there is no stable key and no
	// honest "from→to" payload — stay silent rather than inventing "unknown".
	if obs.SpecVersion == "" || obs.CurrentVersion == "" {
		return nil
	}
	from, to := obs.CurrentVersion, obs.SpecVersion

	var facts []DatastoreEventFact
	emit := func(edge string, typ DatastoreEventFactType) {
		key := fmt.Sprintf("%s:upgrade:%s-%s:%s", obs.DatastoreID, from, to, edge)
		if previous.UpgradeKey == key || next.UpgradeKey == key {
			return
		}
		next.UpgradeKey = key
		facts = append(facts, DatastoreEventFact{
			SourceKey:   key,
			WorkspaceID: obs.WorkspaceID,
			DatastoreID: obs.DatastoreID,
			Kind:        obs.Kind,
			Type:        typ,
			At:          obs.At,
			VersionFrom: from,
			VersionTo:   to,
		})
	}

	switch {
	case obs.UpgradeFailed:
		emit("failed", DatastoreFactPostgresUpgradeFailed)
	case obs.Phase == string(appv1alpha1.DBPhaseUpgrading) && from != to:
		emit("started", DatastoreFactPostgresUpgradeStarted)
	case previous.UpgradeKey != "" &&
		(obs.Phase == string(appv1alpha1.DBPhaseReady) ||
			(obs.AvailabilityObserved && obs.Availability == "healthy")) &&
		!hasUpgradeTerminal(previous.UpgradeKey) &&
		containsUpgradeEdge(previous.UpgradeKey, "started"):
		// By success the running version has caught up with the spec, so the
		// pair is the started edge's: Render's fromVersion is the version the
		// upgrade left (w4/m379).
		if f, t, ok := upgradeKeyVersions(previous.UpgradeKey, obs.DatastoreID); ok {
			from, to = f, t
		}
		emit("succeeded", DatastoreFactPostgresUpgradeSucceeded)
	}
	return facts
}

// upgradeKeyVersions reads the from/to versions back out of an upgrade edge
// key, "<id>:upgrade:<from>-<to>:<edge>".
func upgradeKeyVersions(key, datastoreID string) (from, to string, ok bool) {
	rest, ok := strings.CutPrefix(key, datastoreID+":upgrade:")
	if !ok {
		return "", "", false
	}
	pair, _, _ := strings.Cut(rest, ":")
	from, to, ok = strings.Cut(pair, "-")
	return from, to, ok && from != "" && to != ""
}

func hasUpgradeTerminal(key string) bool {
	return containsUpgradeEdge(key, "succeeded") || containsUpgradeEdge(key, "failed")
}

func containsUpgradeEdge(key, edge string) bool {
	return len(key) >= len(edge) && key[len(key)-len(edge):] == edge
}

// stampPITRObservation copies the in-flight backup, the WALArchiving
// condition and the terminal exports off a Database's status.
func stampPITRObservation(obs *ObservedDatastoreState, status *appv1alpha1.DatabaseStatus) {
	if active := status.ActiveBackup; active != nil && active.Name != "" {
		obs.ActiveBackupName = active.Name
		if parsed, err := time.Parse(time.RFC3339, active.StartedAt); err == nil {
			obs.ActiveBackupAt = parsed
		}
	}
	if c := meta.FindStatusCondition(status.Conditions, appv1alpha1.ConditionWALArchiving); c != nil {
		switch c.Status {
		case metav1.ConditionTrue:
			obs.WALArchiving = walArchivingOK
		case metav1.ConditionFalse:
			obs.WALArchiving = walArchivingFailed
			obs.WALArchivingMessage = c.Message
			if parsed, err := time.Parse(time.RFC3339, status.WALArchiveCoverageEnd); err == nil {
				obs.WALCoverageEnd = parsed.UTC()
			}
		}
	}
	for _, export := range status.Exports {
		failed := export.Phase == appv1alpha1.DatabaseExportFailed
		if export.Phase != appv1alpha1.DatabaseExportAvailable && !failed {
			continue
		}
		completed, err := time.Parse(time.RFC3339, export.CompletedAt)
		if err != nil {
			continue
		}
		var started time.Time
		if parsed, err := time.Parse(time.RFC3339, export.StartedAt); err == nil {
			started = parsed
		}
		obs.Exports = append(obs.Exports, ObservedDatastoreExport{
			ID:          export.ID,
			Failed:      failed,
			Reason:      export.FailureReason,
			FailureCode: string(export.FailureCode),
			StartedAt:   started,
			CompletedAt: completed,
		})
	}
}

// stampPrimaryObservation copies the CNPG primary and its promotion time off
// a Database's status. Microsecond precision is what the checkpoint column
// keeps, so a re-read compares equal to what was stored.
func stampPrimaryObservation(obs *ObservedDatastoreState, status *appv1alpha1.DatabaseStatus) {
	obs.CurrentPrimary = status.CurrentPrimary
	if parsed, err := time.Parse(time.RFC3339, status.CurrentPrimaryTimestamp); err == nil {
		obs.CurrentPrimarySince = parsed.UTC().Truncate(time.Microsecond)
	}
}

// stampReadReplicaSyncObservation copies each read replica currently reporting
// Syncing=false onto the observed snapshot (w4/m511).
func stampReadReplicaSyncObservation(obs *ObservedDatastoreState, status *appv1alpha1.DatabaseStatus) {
	for _, rep := range status.ReadReplicaStatuses {
		if rep.Name == "" || rep.Syncing == nil || *rep.Syncing {
			continue
		}
		entry := ObservedStaleReadReplica{Name: rep.Name}
		if parsed, err := time.Parse(time.RFC3339, rep.SyncStoppedAt); err == nil {
			entry.StoppedAt = parsed.UTC()
		}
		obs.StaleReadReplicas = append(obs.StaleReadReplicas, entry)
	}
}

// stampBackupObservation copies Database.status.lastBackup onto the observed
// snapshot. A nil LastBackup leaves the fields empty so the checkpoint stays
// put.
func stampBackupObservation(obs *ObservedDatastoreState, backup *appv1alpha1.DatabaseLastBackupStatus) {
	if backup == nil || backup.Name == "" {
		return
	}
	obs.LastBackupName = backup.Name
	obs.LastBackupPhase = backup.Phase
	obs.LastBackupError = backup.Error
	obs.LastBackupScheduled = backup.Scheduled
	if parsed, err := time.Parse(time.RFC3339, backup.StartedAt); err == nil {
		obs.LastBackupStartedAt = parsed
	}
	if parsed, err := time.Parse(time.RFC3339, backup.CompletedAt); err == nil {
		obs.LastBackupAt = parsed
	} else {
		obs.LastBackupAt = obs.LastBackupStartedAt
	}
}
