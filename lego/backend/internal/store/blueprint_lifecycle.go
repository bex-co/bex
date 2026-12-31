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
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/jackc/pgx/v5"
)

// blueprint_lifecycle.go (w8/m37 + w8/m39) is the persisted execution boundary
// for Blueprint syncs: at most one admitted apply per Blueprint across API
// replicas, fenced by a generation counter so a stale worker cannot complete,
// restamp ownership, or resurrect a disconnected row.
//
// A process-local mutex cannot coordinate production bex-api replicas, and a
// database transaction must never stay open across Git or Kubernetes network
// work — so admission, staging, completion, disconnect, recovery, and
// mid-apply authority checks are each short conditional transactions over two
// columns (migration 0111): blueprints.execution_generation (bumped by every
// admission, disconnect, abandon that clears the claim, and explicit
// re-creation) and blueprints.active_run_id (the one admitted but uncompleted
// run). Every lifecycle write re-checks both; zero matched rows means another
// writer won, and the loser takes the busy path instead of overwriting.
//
// # Execution authority contract (w8/m39)
//
// Authority is the pair (execution_generation, active_run_id). Admission mints
// it; Stage/Complete/FailAdmitted/Assert consume it. Expiry
// (BlueprintRunRecoveryBound) is NOT proof of process death — it only lets
// disconnect settle a stale claim inline and lets the recoverer Abandon a run
// so a successor can admit. A live worker past the bound is still fenced on
// late Complete and on every AssertBlueprintExecution between resource writes.
//
// Mutation boundaries: deployParsedStack must Assert before groupings, env
// groups, datastores, services, deferred patches, and ownership stamps. A
// read-before-write GetBlueprint alone is insufficient — between the read and
// the sink write another replica can Abandon/Disconnect/Admit. The sink
// precondition that closes that race is the conditional WHERE on
// (execution_generation, active_run_id) in Assert/Stage/Complete (Postgres)
// plus Abandon bumping generation when it clears the claim (so a paused
// worker's late stamp and later Assert fail even when no successor has
// admitted yet). A single Kubernetes API call already past Assert may still
// land; no further mutation family begins, Complete cannot report success, and
// the bumped generation fences restamp / successor-clobber via Assert.

// ErrBlueprintSyncBusy reports that a Blueprint lifecycle verb lost (or never
// held) execution authority: another apply owns the active claim, or the
// caller's generation was fenced by a newer admission or a disconnect. It
// wraps core.ErrConflict through MapError so every adapter answers 409; the
// apps layer re-codes it as BLUEPRINT_SYNC_BUSY. Callers retry after the
// recorded run settles, or start an explicit new sync.
var ErrBlueprintSyncBusy = fmt.Errorf("blueprint execution busy: %w", ErrConflict)

// BlueprintRunRecoveryBound is the documented staleness bound: a running sync
// with no terminal state older than this is abandoned as interrupted, and a
// disconnect may reap an active claim older than this inline. Healthy applies
// are expected to finish well inside it; a live run past the bound is settled
// as interrupted anyway (its late completion is then fenced, never applied as
// success), which bounds the busy window after process loss.
const BlueprintRunRecoveryBound = 30 * time.Minute

// BlueprintRunInterruptedReason is the stored error_message for an abandoned
// run: an actionable retry instruction, never an automatic replay.
const BlueprintRunInterruptedReason = "Sync was interrupted before it could finish (process loss or deadline). Send a new sync to retry; partial work is never replayed automatically."

// AbandonedBlueprintSync is one stale running run the recovery sweep returns.
type AbandonedBlueprintSync struct {
	RunID         string
	BlueprintID   string
	Generation    int64
	StartedAt     time.Time
	Owned         bool // blueprint still names this run as its active claim
	BlueprintGone bool // no live blueprint row to project onto (defensive)
}

const blueprintColumns = `id, tenant_id, name, repo, branch, path, auto_sync, manifest, status,
	last_sync_at, created_at, updated_at, execution_generation, COALESCE(active_run_id, ''),
	existing_resources, resource_suffix, first_applied_at`

const blueprintSyncColumns = `id, blueprint_id, commit_id, state, started_at, completed_at, created_at, error_message, execution_generation, note,
 COALESCE(auto_intent_id, ''), auto_claim_generation, auto_source_repo, auto_source_branch, auto_source_path, commit_message`

// insertAdmittedRun records the running run of an admission inside the claim
// transaction, so claim and run always commit together.
func insertAdmittedRun(ctx context.Context, tx pgx.Tx, run BlueprintSync) (BlueprintSync, error) {
	var out BlueprintSync
	// An approved planned sync (w2/m256) already has its row, in the created
	// state: admission turns that row into the run, so the sync Render
	// reports as approved keeps its id. Any other existing id is a conflict.
	err := tx.QueryRow(ctx, `
		INSERT INTO blueprint_syncs (id, blueprint_id, commit_id, state, started_at, execution_generation, note,
		 auto_intent_id, auto_claim_generation, auto_source_repo, auto_source_branch, auto_source_path, commit_message)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11, $12, $13)
		ON CONFLICT (id) DO UPDATE SET state = EXCLUDED.state, started_at = EXCLUDED.started_at,
			execution_generation = EXCLUDED.execution_generation,
			-- The planned row's own note and commit message survive an
			-- approval that brings none.
			note = COALESCE(NULLIF(EXCLUDED.note, ''), blueprint_syncs.note),
			commit_message = COALESCE(NULLIF(EXCLUDED.commit_message, ''), blueprint_syncs.commit_message)
		WHERE blueprint_syncs.state = 'created' AND blueprint_syncs.blueprint_id = EXCLUDED.blueprint_id
		  AND blueprint_syncs.commit_id = EXCLUDED.commit_id
		RETURNING `+blueprintSyncColumns,
		run.ID, run.BlueprintID, run.CommitID, run.State, run.StartedAt, run.ExecutionGeneration, storable(run.Note),
		run.AutoIntentID, run.AutoClaimGeneration, run.AutoSourceRepo, run.AutoSourceBranch, run.AutoSourcePath, storable(run.CommitMessage),
	).Scan(&out.ID, &out.BlueprintID, &out.CommitID, &out.State,
		&out.StartedAt, &out.CompletedAt, &out.CreatedAt, &out.ErrorMessage, &out.ExecutionGeneration, &out.Note,
		&out.AutoIntentID, &out.AutoClaimGeneration, &out.AutoSourceRepo, &out.AutoSourceBranch, &out.AutoSourcePath, &out.CommitMessage)
	if errors.Is(err, pgx.ErrNoRows) {
		// The planned row was already applied or no longer matches the plan.
		return BlueprintSync{}, ErrBlueprintSyncBusy
	}
	if err != nil {
		return BlueprintSync{}, err
	}
	return out, nil
}

func scanBlueprint(out *Blueprint, active *string) []any {
	return []any{&out.ID, &out.TenantID, &out.Name, &out.Repo, &out.Branch, &out.Path,
		&out.AutoSync, &out.Manifest, &out.Status, &out.LastSyncAt, &out.CreatedAt, &out.UpdatedAt,
		&out.ExecutionGeneration, active, &out.ExistingResources, &out.ResourceSuffix, &out.FirstAppliedAt}
}

// AdmitBlueprintSyncRun atomically claims the active apply for an existing
// Blueprint and records its running run: generation bump, active_run_id claim,
// syncing status, and the run insert commit together. The caller must have
// resolved the row through the active lookup first, so zero claimed rows means
// a competing admission won the race → ErrBlueprintSyncBusy, never a silent
// second apply.
func (s *PGStore) AdmitBlueprintSyncRun(ctx context.Context, blueprintID, tenantID string, run BlueprintSync) (Blueprint, BlueprintSync, error) {
	return s.admitBlueprintSyncRun(ctx, blueprintID, tenantID, run, nil, nil)
}

// AdmitBlueprintAutoSyncRun binds automatic admission to its current lease,
// policy and resolved source in the same transaction as the execution claim.
func (s *PGStore) AdmitBlueprintAutoSyncRun(ctx context.Context, intent BlueprintAutoSyncIntent, expectedSource Blueprint, run BlueprintSync) (Blueprint, BlueprintSync, error) {
	return s.admitBlueprintSyncRun(ctx, intent.BlueprintID, intent.TenantID, run, &intent, &expectedSource)
}

func (s *PGStore) admitBlueprintSyncRun(ctx context.Context, blueprintID, tenantID string, run BlueprintSync, intent *BlueprintAutoSyncIntent, expectedSource *Blueprint) (Blueprint, BlueprintSync, error) {
	if run.ID == "" {
		run.ID = ids.New(ids.BlueprintSync)
	}
	var b Blueprint
	var out BlueprintSync
	var active string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if intent != nil {
			var live Blueprint
			if err := tx.QueryRow(ctx, `SELECT `+blueprintColumns+` FROM blueprints
			 WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, blueprintID, tenantID).Scan(scanBlueprint(&live, &active)...); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrBlueprintSyncBusy
				}
				return err
			}
			if !live.AutoSync || live.Status == "disconnected" || live.Status == BlueprintStatusCreated || expectedSource.ID != live.ID || expectedSource.TenantID != live.TenantID ||
				live.Repo != expectedSource.Repo || live.Branch != expectedSource.Branch || live.Path != expectedSource.Path || intent.Path != live.Path {
				return ErrBlueprintSyncBusy
			}
			var one int
			if err := tx.QueryRow(ctx, `SELECT 1 FROM blueprint_auto_sync_intents
			 WHERE id = $1 AND blueprint_id = $2 AND tenant_id = $3 AND state = 'claimed'
			 AND claim_generation = $4 AND path = $5 FOR UPDATE`, intent.ID, blueprintID, tenantID, intent.ClaimGeneration, live.Path).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrBlueprintSyncBusy
				}
				return err
			}
			if _, err := retireReclaimedBlueprintRun(ctx, tx, blueprintID, BlueprintAutoSyncReclaimedReason); err != nil {
				return err
			}
			run.AutoIntentID, run.AutoClaimGeneration = intent.ID, intent.ClaimGeneration
			run.AutoSourceRepo, run.AutoSourceBranch, run.AutoSourcePath = live.Repo, live.Branch, live.Path
		}
		// The claim (generation + active_run_id) is taken without touching
		// status: a preflight failure must leave current status and settings
		// exactly as they were (w8/m37 t005). Staging flips to syncing.
		// Approving a waiting plan clears the no-changes stamp (w32/071): the
		// plan may predate a no-changes plan (w32/073), and once approved it
		// is the newest attempt that approval answers for.
		if err := tx.QueryRow(ctx, `
			UPDATE blueprints SET execution_generation = execution_generation + 1,
				active_run_id = $3, updated_at = now(),
				no_changes_planned_at = CASE WHEN EXISTS (SELECT 1 FROM blueprint_syncs s
					WHERE s.id = $3 AND s.blueprint_id = $1 AND s.state = 'created' AND s.plan_path IS NOT NULL)
					THEN NULL ELSE no_changes_planned_at END
			WHERE id = $1 AND tenant_id = $2
			  AND status != 'disconnected' AND active_run_id IS NULL
			RETURNING `+blueprintColumns,
			blueprintID, tenantID, run.ID,
		).Scan(scanBlueprint(&b, &active)...); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBlueprintSyncBusy
			}
			return err
		}
		b.ActiveRunID = active
		run.BlueprintID = b.ID
		run.ExecutionGeneration = b.ExecutionGeneration
		var err error
		out, err = insertAdmittedRun(ctx, tx, run)
		return err
	})
	if err != nil {
		return Blueprint{}, BlueprintSync{}, classify("Blueprint sync", err)
	}
	return b, out, nil
}

// AdmitBlueprintCreate atomically records an explicit one-step create and
// claims its initial sync; the run insert commits in the same transaction, so
// admission failure means zero workload mutations.
//
// A create is a new Blueprint with a new id, whatever else tracks the same
// repo, branch and file (w8/m153): a workspace may hold several, and a deleted
// Blueprint's row is never brought back. The one exception is a retry. A
// create whose apply failed leaves its row behind, so repeating that create
// reuses the row (BlueprintCreateRetry names it) under a bumped generation,
// instead of leaving a second half-made Blueprint beside the first. A retry
// writes what a sync writes — the manifest and the claim — and keeps the
// row's id, suffix, name and auto-sync setting, which may have been changed
// since the failed attempt.
//
// retryOf is the row the caller compiled against, "" for a new Blueprint. The
// choice is re-read under the source lock with that row held, so a delete or a
// sync that settles in between cannot be overwritten, and
// ErrBlueprintSyncBusy answers every case where it no longer holds: the retry
// target is mid-apply, another create of the same source is in flight, or the
// target stopped being one (it synced, or was deleted) since the caller
// looked.
func (s *PGStore) AdmitBlueprintCreate(ctx context.Context, b Blueprint, run BlueprintSync, retryOf string) (Blueprint, BlueprintSync, error) {
	if b.ID == "" {
		b.ID = ids.New(ids.Blueprint)
	}
	if b.Path == "" {
		b.Path = "render.yaml"
	}
	if b.ExistingResources == "" {
		b.ExistingResources = BlueprintExistingAdopt
	}
	if run.ID == "" {
		run.ID = ids.New(ids.BlueprintSync)
	}
	var out Blueprint
	var outRun BlueprintSync
	var active string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockBlueprintSource(ctx, tx, b.TenantID, b.Repo, b.Branch); err != nil {
			return err
		}
		if retryOf != "" {
			// Disconnect and sync completion do not take the source lock, so
			// the row itself is held from here to the write.
			var held string
			if err := tx.QueryRow(ctx, `SELECT id FROM blueprints WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
				retryOf, b.TenantID).Scan(&held); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrBlueprintSyncBusy
				}
				return err
			}
		}
		var target string
		err := tx.QueryRow(ctx, `SELECT id `+blueprintCreateRetryMatch,
			b.TenantID, b.Repo, b.Branch, b.Path, b.ExistingResources).Scan(&target)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if target != retryOf {
			return ErrBlueprintSyncBusy
		}
		if retryOf == "" {
			err = tx.QueryRow(ctx, `
				INSERT INTO blueprints (id, tenant_id, name, repo, branch, path, auto_sync, manifest, status,
					execution_generation, active_run_id, existing_resources, resource_suffix)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'syncing', 1, $9, $10, $11)
				RETURNING `+blueprintColumns,
				b.ID, b.TenantID, b.Name, b.Repo, b.Branch, b.Path, b.AutoSync, b.Manifest, run.ID,
				b.ExistingResources, b.ResourceSuffix,
			).Scan(scanBlueprint(&out, &active)...)
		} else {
			err = tx.QueryRow(ctx, `
				UPDATE blueprints SET
					manifest             = $3,
					status               = 'syncing',
					execution_generation = execution_generation + 1,
					active_run_id        = $4,
					updated_at           = now()
				WHERE id = $1 AND tenant_id = $2 AND active_run_id IS NULL
				RETURNING `+blueprintColumns,
				retryOf, b.TenantID, b.Manifest, run.ID,
			).Scan(scanBlueprint(&out, &active)...)
		}
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBlueprintSyncBusy
			}
			return err
		}
		out.ActiveRunID = active
		run.BlueprintID = out.ID
		run.ExecutionGeneration = out.ExecutionGeneration
		outRun, err = insertAdmittedRun(ctx, tx, run)
		return err
	})
	if err != nil {
		return Blueprint{}, BlueprintSync{}, classify("Blueprint sync", err)
	}
	return out, outRun, nil
}

// AssertBlueprintExecution confirms the caller's admitted (generation, runID)
// still owns the Blueprint claim (w8/m39). Callers invoke it before each
// resource-mutation family so a retired worker cannot start further side
// effects. Zero rows → ErrBlueprintSyncBusy. The same WHERE shape as Stage /
// Complete is the sink precondition: a Get-then-act race loses here rather
// than writing under a freed claim.
func (s *PGStore) AssertBlueprintExecution(ctx context.Context, id, tenantID string, generation int64, runID string) error {
	return assertBlueprintExecution(ctx, s.Pool, id, tenantID, generation, runID)
}

func assertBlueprintExecution(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id, tenantID string, generation int64, runID string) error {
	var one int
	err := q.QueryRow(ctx, `
		SELECT 1 FROM blueprints b
		JOIN blueprint_syncs r ON r.id = b.active_run_id
		LEFT JOIN blueprint_auto_sync_intents i ON i.id = r.auto_intent_id
		WHERE b.id = $1 AND b.tenant_id = $2
		  AND b.execution_generation = $3 AND b.active_run_id = $4
		  AND b.status != 'disconnected'
		  AND (r.auto_intent_id IS NULL OR (b.auto_sync AND i.state = 'claimed'
		    AND i.claim_generation = r.auto_claim_generation
		    AND i.blueprint_id = b.id AND i.tenant_id = b.tenant_id
		    AND b.repo = r.auto_source_repo AND b.branch = r.auto_source_branch AND b.path = r.auto_source_path))`,
		id, tenantID, generation, runID,
	).Scan(&one)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBlueprintSyncBusy
		}
		return classify("blueprint", err)
	}
	return nil
}

// StageBlueprintManifest stores the admitted sync's preflighted manifest. Only
// the manifest (the sync-owned field) is written — current name/path/autoSync
// settings are retained (w8/m37 t005). Zero rows means the generation was
// fenced by a newer admission or a disconnect → ErrBlueprintSyncBusy.
func (s *PGStore) StageBlueprintManifest(ctx context.Context, id, tenantID string, generation int64, runID, manifest string) (Blueprint, error) {
	var out Blueprint
	var active string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var lockedID string
		if err := tx.QueryRow(ctx, `SELECT id FROM blueprints WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&lockedID); err != nil {
			return err
		}
		if err := assertBlueprintExecution(ctx, tx, id, tenantID, generation, runID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			UPDATE blueprints SET manifest = $4, status = 'syncing', updated_at = now()
			WHERE id = $1 AND tenant_id = $2
			  AND execution_generation = $3 AND active_run_id = $5
			RETURNING `+blueprintColumns,
			id, tenantID, generation, manifest, runID,
		).Scan(scanBlueprint(&out, &active)...)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Blueprint{}, fmt.Errorf("blueprint manifest stage: %w", ErrBlueprintSyncBusy)
		}
		return Blueprint{}, classify("blueprint", err)
	}
	out.ActiveRunID = active
	return out, nil
}

// CompleteBlueprintSync commits a run's terminal state together with the
// Blueprint status projection, computed from the CURRENT row (w8/m37 t005):
// success lands in_sync unless auto-sync is currently off (paused); failure
// lands error unless auto-sync is currently off (paused). The first success
// also stamps first_applied_at. The run settles only from running under the
// admitted generation, and the Blueprint updates only while the admitted
// generation still owns the claim on a connected row — a stale completion
// cannot overwrite a newer run or a disconnected row, and a failed persistence
// never reports success.
func (s *PGStore) CompleteBlueprintSync(ctx context.Context, id, tenantID, runID string, generation int64, state string, completedAt time.Time, errMsg *string) (Blueprint, error) {
	var out Blueprint
	var active string
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE blueprint_syncs SET state = $2, completed_at = $3, error_message = $4
			WHERE id = $1 AND state = 'running' AND execution_generation = $5`,
			runID, state, completedAt, storablePtr(errMsg), generation)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBlueprintSyncBusy
		}
		var autoSync bool
		if err := tx.QueryRow(ctx, `
			SELECT auto_sync FROM blueprints WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
			id, tenantID).Scan(&autoSync); err != nil {
			return err
		}
		finalStatus := BlueprintStatusError
		if state == BlueprintSyncStateSuccess {
			if err := assertBlueprintExecution(ctx, tx, id, tenantID, generation, runID); err != nil {
				return err
			}
			finalStatus = BlueprintStatusInSync
		}
		if !autoSync {
			finalStatus = BlueprintStatusPaused
		}
		tag, err = tx.Exec(ctx, `
			UPDATE blueprints SET status = $3, last_sync_at = $4, active_run_id = NULL, updated_at = now(),
				first_applied_at = CASE WHEN $7 THEN COALESCE(first_applied_at, $4) ELSE first_applied_at END
			WHERE id = $1 AND tenant_id = $2
			  AND execution_generation = $5 AND active_run_id = $6 AND status != 'disconnected'`,
			id, tenantID, finalStatus, completedAt, generation, runID, state == BlueprintSyncStateSuccess)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBlueprintSyncBusy
		}
		if err := tx.QueryRow(ctx,
			`SELECT `+blueprintColumns+` FROM blueprints WHERE id = $1 AND tenant_id = $2`,
			id, tenantID,
		).Scan(scanBlueprint(&out, &active)...); err != nil {
			return err
		}
		out.ActiveRunID = active
		return nil
	})
	if err != nil {
		return Blueprint{}, classify("Blueprint sync", err)
	}
	return out, nil
}

// FailAdmittedSync settles an admitted run in error without projecting
// Blueprint status (w8/m37 t005): a preflight or stage failure leaves current
// name/path/autoSync settings and status untouched — the sync never owned an
// apply — while releasing the active claim. The run settles only from running
// under the admitted generation, and the claim clears only while still owned,
// so a disconnect or newer admission that already took authority is never
// overwritten. Zero settled rows (already settled elsewhere) report
// ErrBlueprintSyncBusy.
func (s *PGStore) FailAdmittedSync(ctx context.Context, id, tenantID, runID string, generation int64, completedAt time.Time, errMsg *string, failureReason string) error {
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE blueprint_syncs SET state = 'error', completed_at = $2, error_message = $3, failure_reason = $5
			WHERE id = $1 AND state = 'running' AND execution_generation = $4`,
			runID, completedAt, storablePtr(errMsg), generation, failureReason)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBlueprintSyncBusy
		}
		_, err = tx.Exec(ctx, `
			UPDATE blueprints SET active_run_id = NULL, updated_at = now()
			WHERE id = $1 AND tenant_id = $2
			  AND execution_generation = $3 AND active_run_id = $4`,
			id, tenantID, generation, runID)
		return err
	})
	if err != nil {
		return classify("Blueprint sync", err)
	}
	return nil
}

// DisconnectBlueprint marks the blueprint disconnected (hidden from list and
// ordinary by-ID reads; resources remain untouched). Already-disconnected and
// foreign IDs report ErrNotFound (w8/m37 t001 uniform absence). While a fresh
// apply still owns the active claim the verb refuses with ErrBlueprintSyncBusy
// so the caller can retry after it settles; a stale claim is settled inline as
// interrupted and the disconnect proceeds, which bounds the busy window after
// process loss without a separate recovery tick (w8/m37 t003).
func (s *PGStore) DisconnectBlueprint(ctx context.Context, id, tenantID string) error {
	now := time.Now().UTC()
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		var generation int64
		var active string
		if err := tx.QueryRow(ctx, `
			SELECT status, execution_generation, COALESCE(active_run_id, '')
			FROM blueprints WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
			id, tenantID).Scan(&status, &generation, &active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("blueprint: %w", ErrNotFound)
			}
			return err
		}
		if status == "disconnected" {
			return fmt.Errorf("blueprint: %w", ErrNotFound)
		}
		if active != "" {
			var runState string
			var started time.Time
			err := tx.QueryRow(ctx, `
				SELECT state, started_at FROM blueprint_syncs WHERE id = $1`, active,
			).Scan(&runState, &started)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil && runState == BlueprintSyncStateRunning && now.Sub(started) < BlueprintRunRecoveryBound {
				return ErrBlueprintSyncBusy
			}
			msg := BlueprintRunInterruptedReason
			if _, err := tx.Exec(ctx, `
				UPDATE blueprint_syncs SET state = 'error', completed_at = $2, error_message = $3
				WHERE id = $1 AND state = 'running'`, active, now, msg); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			UPDATE blueprints SET status = 'disconnected', auto_sync = false,
				execution_generation = execution_generation + 1, active_run_id = NULL, updated_at = now()
			WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		return err
	})
	if err != nil {
		return classify("blueprint", err)
	}
	return nil
}

// ListAbandonedBlueprintSyncs returns stale running runs for the recovery
// sweep, oldest first, bounded per tick (w8/m37 t004). A run qualifies only
// past BlueprintRunRecoveryBound — a demonstrably live run is never listed.
func (s *PGStore) ListAbandonedBlueprintSyncs(ctx context.Context, before time.Time, limit int) ([]AbandonedBlueprintSync, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT bs.id, bs.blueprint_id, bs.execution_generation, bs.started_at,
			COALESCE(b.active_run_id = bs.id, false),
			b.id IS NULL
		FROM blueprint_syncs bs
		LEFT JOIN blueprints b ON b.id = bs.blueprint_id
		WHERE bs.state = 'running' AND bs.started_at < $1
		ORDER BY bs.started_at LIMIT $2`,
		before, limit)
	if err != nil {
		return nil, classify("Blueprint sync", err)
	}
	defer rows.Close()
	var out []AbandonedBlueprintSync
	for rows.Next() {
		var d AbandonedBlueprintSync
		if err := rows.Scan(&d.RunID, &d.BlueprintID, &d.Generation, &d.StartedAt, &d.Owned, &d.BlueprintGone); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// AbandonBlueprintSync settles one stale running run as interrupted (w8/m37
// t004 + w8/m39). The run settles only from running; the Blueprint flips to
// error only while the abandoned generation still owns the claim (or for a
// legacy row stuck syncing with no claim). Clearing the claim also bumps
// execution_generation so a paused worker cannot restamp ownership or pass
// AssertBlueprintExecution after recovery frees the row — expiry alone is not
// proof of death, but the generation bump is the fence. Disconnected rows and
// newer generations are never overwritten. It returns false when another
// writer settled first — an idempotent no-op, not an error.
func (s *PGStore) AbandonBlueprintSync(ctx context.Context, runID string, now time.Time, reason string) (bool, error) {
	settled := false
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var bpID string
		var generation int64
		var started time.Time
		if err := tx.QueryRow(ctx, `
			SELECT blueprint_id, execution_generation, started_at
			FROM blueprint_syncs WHERE id = $1 FOR UPDATE`, runID,
		).Scan(&bpID, &generation, &started); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if !started.Before(now.Add(-BlueprintRunRecoveryBound)) {
			return nil
		}
		tag, err := tx.Exec(ctx, `
			UPDATE blueprint_syncs SET state = 'error', completed_at = $2, error_message = $3
			WHERE id = $1 AND state = 'running'`, runID, now, storable(reason))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		settled = true
		var status string
		var bpGen int64
		var active string
		if err := tx.QueryRow(ctx, `
			SELECT status, execution_generation, COALESCE(active_run_id, '')
			FROM blueprints WHERE id = $1 FOR UPDATE`, bpID,
		).Scan(&status, &bpGen, &active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		if status == "disconnected" {
			return nil
		}
		if (active == runID && bpGen == generation) || (active == "" && status == BlueprintStatusSyncing) {
			_, err = tx.Exec(ctx, `
				UPDATE blueprints SET status = 'error', active_run_id = NULL,
					execution_generation = execution_generation + 1, updated_at = now()
				WHERE id = $1 AND execution_generation = $2`, bpID, bpGen)
			return err
		}
		return nil
	})
	if err != nil {
		return false, classify("Blueprint sync", err)
	}
	return settled, nil
}

// SetBlueprintSyncNote annotates an already-admitted run. The note is prose
// about what the run did that its state cannot say (today, the resources a
// sync detached), so it is composed by the service layer and written here.
//
// Detachment notices are written only after successful completion; that
// ordering belongs to the service, which knows whether the apply actually
// succeeded.
func (s *PGStore) SetBlueprintSyncNote(ctx context.Context, runID, note string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE blueprint_syncs SET note = $2 WHERE id = $1`, runID, storable(note))
	return err
}

// RecordBlueprintSyncPlan stores the actions an admitted run planned (JSON the
// apps layer owns), so the sync's page lists them while it runs and after
// (w3/m678). A run that already has actions keeps them: an approved plan's are
// the ones the user approved.
func (s *PGStore) RecordBlueprintSyncPlan(ctx context.Context, runID string, actions json.RawMessage) error {
	_, err := s.Pool.Exec(ctx, `UPDATE blueprint_syncs SET plan_actions = $2 WHERE id = $1 AND plan_actions IS NULL`,
		runID, nullJSON(storableJSON(actions)))
	return err
}

// RecordBlueprintSyncErrorNotices stores where the file has the refusals a sync
// run ended at (a JSON array the apps layer owns), as a failed plan stores its
// own. The warnings of the plan the run was approved from stay.
func (s *PGStore) RecordBlueprintSyncErrorNotices(ctx context.Context, runID string, notices json.RawMessage) error {
	_, err := s.Pool.Exec(ctx, `UPDATE blueprint_syncs SET error_notices = COALESCE(error_notices, '[]') || $2::jsonb WHERE id = $1`,
		runID, storableJSON(notices))
	return err
}

// RecordBlueprintSyncActionStates stores the per-action outcome array (parallel
// to plan_actions, JSON the apps layer owns) of an applying sync run (w3/136).
func (s *PGStore) RecordBlueprintSyncActionStates(ctx context.Context, runID string, states json.RawMessage) error {
	_, err := s.Pool.Exec(ctx, `UPDATE blueprint_syncs SET action_states = $2 WHERE id = $1`,
		runID, nullJSON(storableJSON(states)))
	return err
}
