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

// lifecycle.go is the managed-Postgres lifecycle surface — suspend / resume /
// restart, mirroring Render's POST /postgres/{id}/{suspend,resume,restart} and
// the App/KeyValue lifecycle verbs. Each writes intent to the Database CR spec
// and lets the operator converge (hibernate the CNPG cluster / bump the restart
// annotation); none block on reconciliation, exactly like the compute verbs.
package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Suspend hibernates the managed Postgres (spec.suspended = true): the operator
// sets CNPG's hibernation annotation, stopping compute while the PVC (data),
// credentials and any external route are preserved — Render's Postgres suspend,
// honoring the sleep-is-free promise.
func (s *Service) Suspend(ctx context.Context, name string) (PostgresView, error) {
	return s.setSuspended(ctx, name, true)
}

// reasonCodeStorageFull and storageFullReason are the statusReasonCode and
// statusReason of a database the operator suspended because its storage was
// full (appv1alpha1.AnnotationStorageFullSuspended, w6/m730). Its suspender is
// "admin": Render suspends it, not its owner and not billing. The window is
// appv1alpha1.StorageFullResumeGrace.
const (
	reasonCodeStorageFull = "POSTGRES_STORAGE_FULL"
	storageFullReason     = "This database exceeded its storage limit, so it was suspended to prevent data loss. Resume it, then increase its storage within 30 minutes, or it will be suspended again."
)

// reasonCodeStorageFullUnavailable and storageFullUnavailableReason are those
// of a running database the operator has found full that is down: Render's
// "it becomes unhealthy". A PostgreSQL that crashed full stays down after a
// Resume until its storage grows (CloudNativePG will not start it without a
// free WAL segment), as Render's steps have the owner add storage before it
// "should become healthy" (w6/m730 t005).
const (
	reasonCodeStorageFullUnavailable = "POSTGRES_STORAGE_FULL_UNAVAILABLE"
	storageFullUnavailableReason     = "This database ran out of storage and cannot start. Increase its storage, or it will be suspended to prevent data loss."
)

// Resume wakes a suspended Postgres (spec.suspended = false); the operator
// un-hibernates the CNPG cluster back to healthy. A database suspended
// because its storage was full resumes like any other, as Render's
// "Resume Database" does; the operator starts its grace window once it runs.
func (s *Service) Resume(ctx context.Context, name string) (PostgresView, error) {
	return s.setSuspended(ctx, name, false)
}

// PostgresRecoveryFailedCode is the conflict code returned when a caller tries
// to mutate a recovery database whose restore terminally failed (w36/m840).
const PostgresRecoveryFailedCode = "POSTGRES_RECOVERY_FAILED"

// RefuseRecoveryFailed refuses lifecycle, config, export, recovery-source,
// Blueprint-mutation, and credential operations on a recovery whose restore
// failed (ADR009 § Recovery statuses): only read-only inspection and deletion
// remain allowed.
func RefuseRecoveryFailed(d *appv1alpha1.Database) error {
	if dbStatus(d) != core.DatastoreRecoveryFailed {
		return nil
	}
	return core.NewConflictError(
		PostgresRecoveryFailedCode,
		"database recovery failed; delete it and start a new recovery",
		map[string]any{"postgresId": d.Name},
	)
}

// setSuspended flips spec.suspended and lets the operator converge (hibernate /
// wake). A no-op write is skipped so an idempotent suspend/resume doesn't bump
// the generation needlessly.
func (s *Service) setSuspended(ctx context.Context, name string, suspended bool) (PostgresView, error) {
	d, err := s.fetchPrimaryOnlyDatabase(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, name)
	if err != nil {
		return PostgresView{}, err
	}
	verb := "resume"
	if suspended {
		verb = "suspend"
	}
	if err := s.requireUnprotected(ctx, d, verb); err != nil {
		return PostgresView{}, err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return PostgresView{}, err
	}
	// Already in the target state: answer the current view before the
	// billing and free-expiry gates — a no-op changes nothing, and the
	// capability projection (core.LifecyclePreconditions) reads the same
	// state-first order: a running database's resume precondition is
	// not-suspended with the billing gate unread, as the App resume
	// verb has enforced since w37/m977.
	if d.Spec.Suspended == suspended {
		return s.view(d), nil
	}
	if !suspended {
		if err := s.RequireBillingMutation(ctx, d.Labels[core.LabelTenant]); err != nil {
			return PostgresView{}, err
		}
		if freeExpired(d) {
			return PostgresView{}, expiredResumeError(d)
		}
	}
	// Reuse the object already in hand — no second fetch.
	view, err := s.patchDatabaseObj(ctx, d, func(d *appv1alpha1.Database) {
		d.Spec.Suspended = suspended
	}, false)
	if err != nil {
		return PostgresView{}, err
	}
	auditVerb := core.AuditVerbPostgresResumed
	if suspended {
		auditVerb = core.AuditVerbPostgresSuspended
	}
	s.recordDatabaseAllowedWrite(ctx, auditVerb, core.RelCanOperate, d)
	return view, nil
}

// monotonicTimestamp formats now in RFC3339Nano UTC, advancing by 1ns past prev
// whenever back-to-back triggers land on the same instant so the operator
// always observes a distinct spec.restartedAt / spec.failoverAt value.
func monotonicTimestamp(now time.Time, prev string) string {
	ts := now.UTC()
	if prev != "" {
		if prevTime, err := time.Parse(time.RFC3339Nano, prev); err == nil && !ts.After(prevTime) {
			ts = prevTime.UTC().Add(time.Nanosecond)
		}
	}
	return ts.Format(time.RFC3339Nano)
}

// Restart requests a rolling restart of the primary (spec.restartedAt = now)
// or, when given a read replica's derived "<primary>-ro-<name>" ID, of only
// that replica's CNPG Cluster (spec.readReplicas[i].restartedAt = now); the
// operator stamps CNPG's restart annotation and CNPG bounces only the target
// cluster (w5/m1055).
func (s *Service) Restart(ctx context.Context, name string) (PostgresView, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	target, err := s.resolveLiveTarget(ctx, core.RelCanOperate, name)
	if err != nil {
		return PostgresView{}, err
	}
	d := target.db
	if err := refuseRestart(d, name); err != nil {
		return PostgresView{}, err
	}
	if err := s.RequireBillingMutation(ctx, d.Labels[core.LabelTenant]); err != nil {
		return PostgresView{}, err
	}
	var view PostgresView
	if target.isReplica() {
		// An optimistic-lock update, not a merge patch: a merge patch writes
		// spec.readReplicas whole and would drop a concurrent replica change.
		err = s.retryDatabaseOptimisticPatch(ctx, d, true, func(cur *appv1alpha1.Database) (bool, error) {
			if err := core.NotFoundIfDeleting(cur); err != nil {
				return false, err
			}
			if err := refuseRestart(cur, name); err != nil {
				return false, err
			}
			idx := slices.IndexFunc(cur.Spec.ReadReplicas, func(r appv1alpha1.DatabaseReadReplica) bool {
				return r.Name == target.replicaName
			})
			if idx < 0 {
				return false, core.NotFound("Postgres")
			}
			before := cur.DeepCopy()
			cur.Spec.ReadReplicas[idx].RestartedAt = monotonicTimestamp(s.Now(), cur.Spec.ReadReplicas[idx].RestartedAt)
			markRestartFree(before, cur)
			return true, nil
		})
		if err == nil {
			view = s.viewReplica(d, target.replicaName)
		}
	} else {
		view, err = s.patchDatabaseObj(ctx, d, func(d *appv1alpha1.Database) {
			d.Spec.RestartedAt = monotonicTimestamp(s.Now(), d.Spec.RestartedAt)
		}, false)
	}
	if err != nil {
		return PostgresView{}, err
	}
	s.RecordDatabaseEffect(ctx, d, core.DatabaseRestarted)
	return view, nil
}

// refuseRestart is why d cannot restart now: its recovery failed, or it is
// suspended.
func refuseRestart(d *appv1alpha1.Database, name string) error {
	if err := RefuseRecoveryFailed(d); err != nil {
		return err
	}
	if d.Spec.Suspended {
		return fmt.Errorf("%w: Postgres %q is suspended; resume it before restarting", core.ErrConflict, name)
	}
	return nil
}

// Failover requests a CNPG planned switchover (spec.failoverAt = now). The
// operator reads instanceNames from CNPG status and patches targetPrimary to
// promote a ready standby. Refuses non-HA databases with 400
// POSTGRES_HIGH_AVAILABILITY_REQUIRED, and refuses suspended databases,
// upgrading databases (POSTGRES_UPGRADE_IN_PROGRESS), and HA databases whose
// standby is not yet ready (POSTGRES_HA_STANDBY_NOT_READY) with 409 Conflict
// without stamping spec.failoverAt. Mirrors Render's
// POST /v1/postgres/{id}/failover → 202 (fire-and-forget intent write).
func (s *Service) Failover(ctx context.Context, name string) error {
	// A failover promotes a standby and drops the current primary's connections
	// — an availability interruption on a member the tenant marked protected
	// (w4/m127). Fetched before the patch so the guard runs on the real
	// environment label rather than on the mutate closure's copy.
	d, err := s.fetchPrimaryOnlyDatabase(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanOperate, name)
	if err != nil {
		return err
	}
	if err := s.requireUnprotected(ctx, d, "fail over"); err != nil {
		return err
	}
	if err := RefuseRecoveryFailed(d); err != nil {
		return err
	}
	if !d.Spec.HighAvailability {
		return core.NewBadRequestError(
			"POSTGRES_HIGH_AVAILABILITY_REQUIRED",
			fmt.Sprintf("Postgres %q does not have high availability enabled; enable high availability before failing over", name),
			map[string]any{"postgresId": d.Name},
		)
	}
	if d.Spec.Suspended {
		return fmt.Errorf("%w: Postgres %q is suspended; resume it before failing over", core.ErrConflict, name)
	}
	if d.IsUpgrading() {
		return core.NewConflictError(
			PostgresUpgradeInProgressCode,
			"a PostgreSQL major-version upgrade is in progress; wait for it to finish before failing over",
			map[string]any{"postgresId": d.Name, "targetVersion": d.Spec.Version},
		)
	}
	if !d.Status.HighAvailabilityEnabled {
		return core.NewConflictError(
			"POSTGRES_HA_STANDBY_NOT_READY",
			"high availability standby is not ready yet; wait for the standby instance to become ready before failing over",
			map[string]any{"postgresId": d.Name},
		)
	}
	if err := s.RequireBillingMutation(ctx, d.Labels[core.LabelTenant]); err != nil {
		return err
	}
	if _, err := s.patchDatabaseObj(ctx, d, func(d *appv1alpha1.Database) {
		d.Spec.FailoverAt = monotonicTimestamp(s.Now(), d.Spec.FailoverAt)
	}, false); err != nil {
		return err
	}
	s.recordDatabaseAllowedWrite(ctx, "postgres.Failover", core.RelCanOperate, d)
	return nil
}
