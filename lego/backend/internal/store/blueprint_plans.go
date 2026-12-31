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
	"fmt"
	"strings"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Render's Blueprint onboarding (w2/m256): planned syncs and the existing-
// resources mode.
const (
	BlueprintExistingAdopt     = "adopt"
	BlueprintExistingCreateNew = "create_new"
)

// BlueprintPlanApprovalWindow is how long a planned sync waits for approval.
// Render: "A planned Sync that is not approved within 24 hours will be
// automatically deleted" (the pinned CLI's CreateBlueprintSync, w32/075). A
// `created` sync planned this long ago or longer is no planning attempt any
// more: LatestBlueprintPlan passes over it and DeleteExpiredBlueprintPlans
// deletes it.
const BlueprintPlanApprovalWindow = 24 * time.Hour

// PlannedBlueprintSync is a planning attempt: a sync planned but not applied
// (or a failed plan), the path and branch it was planned at, and the manual
// env vars approval must supply (JSON the apps layer owns).
type PlannedBlueprintSync struct {
	BlueprintSync
	Path string
	// Branch is empty for a planning attempt recorded before migration 0321
	// (w32/074).
	Branch                string
	RequiredManualEnvVars json.RawMessage
	// PlanActions is the plan's actions (JSON the apps layer owns), null for a
	// failed plan. Every sync that plans records them (w3/m678); a row from
	// before migration 0353 that was not a planned sync has none.
	PlanActions json.RawMessage
	// ActionStates is the per-action outcome array parallel to PlanActions
	// (JSON the apps layer owns), null before apply starts or for a row from
	// before migration 0357 (w3/136).
	ActionStates json.RawMessage
	// Notices are what the file earned, each with its severity (JSON the apps
	// layer owns): a plan's errors or warnings, and the located refusals a sync
	// that applied part of its file ended at (RecordBlueprintSyncErrorNotices).
	// Null for any other sync. The column is error_notices (migration 0353),
	// which held errors alone before w8-routine/601.
	Notices json.RawMessage
	// Regions are the Render regions the planned file's resources name, sorted
	// (migration 0407, w10/m1021): nil for a sync that was not planned first,
	// a failed plan, or a row from before the migration.
	Regions []string
}

// CreatePlannedBlueprint inserts a Blueprint in the `created` status: its
// first sync is planned, not applied, and auto-sync does not run until a sync
// is approved. It is always a new row with a new id: a workspace may hold
// several Blueprints for one repo, branch and file, and a deleted Blueprint is
// never brought back (w8/m153).
func (s *PGStore) CreatePlannedBlueprint(ctx context.Context, b Blueprint) (Blueprint, error) {
	if b.ID == "" {
		b.ID = ids.New(ids.Blueprint)
	}
	if b.ExistingResources == "" {
		b.ExistingResources = BlueprintExistingAdopt
	}
	// create_new's suffix is minted once, here, and kept for the life of the
	// Blueprint: every later plan and sync names the same suffixed resources
	// (w2/m261). Render's shape, like the onrender.com slug suffix.
	if b.ExistingResources == BlueprintExistingCreateNew && b.ResourceSuffix == "" {
		b.ResourceSuffix = NewNameSuffix()
	}
	var out Blueprint
	var active string
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO blueprints (id, tenant_id, name, repo, branch, path, auto_sync, manifest, status,
			existing_resources, resource_suffix, execution_generation)
		VALUES ($1, $2, $3, $4, $5, $6, $7, '', 'created', $8, $9, 1)
		RETURNING `+blueprintColumns,
		b.ID, b.TenantID, b.Name, b.Repo, b.Branch, b.Path, b.AutoSync, b.ExistingResources, b.ResourceSuffix,
	).Scan(scanBlueprint(&out, &active)...)
	if err != nil {
		return Blueprint{}, classify("blueprint", err)
	}
	return out, nil
}

// NewNameSuffix mints the 4-char suffix a create_new Blueprint appends to the
// name of every resource it manages, and a re-created service's App object
// name takes beside its predecessor's (w2/m365).
func NewNameSuffix() string { return randomSlugSuffix() }

// ValidBlueprintResourceSuffix reports whether suffix has the shape
// NewNameSuffix mints, for a suffix a caller sends back.
func ValidBlueprintResourceSuffix(suffix string) bool {
	if len(suffix) != slugSuffixLength {
		return false
	}
	for _, c := range suffix {
		if !strings.ContainsRune(slugSuffixAlphabet, c) {
			return false
		}
	}
	return true
}

// UndoPlannedBlueprintCreate takes back a CreatePlannedBlueprint whose plan
// could not be made, so a failed create leaves nothing behind (w2/m256 t014).
// It changes nothing once the row has moved on from the create (a sync
// recorded or admitted, or no longer `created`).
func (s *PGStore) UndoPlannedBlueprintCreate(ctx context.Context, created Blueprint) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM blueprints
		WHERE id = $1 AND tenant_id = $2 AND status = 'created' AND active_run_id IS NULL
		  AND NOT EXISTS (SELECT 1 FROM blueprint_syncs WHERE blueprint_id = $1)`,
		created.ID, created.TenantID)
	return err
}

// BlueprintNameTaken reports whether another live, approved Blueprint in the
// workspace already uses name, ignoring case (Render: unique among approved
// Blueprints).
func (s *PGStore) BlueprintNameTaken(ctx context.Context, tenantID, name, exceptID string) (bool, error) {
	var taken bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM blueprints
		 WHERE tenant_id = $1 AND lower(name) = lower($2) AND id <> $3
		   AND status NOT IN ('disconnected', 'created'))`, tenantID, strings.TrimSpace(name), exceptID).Scan(&taken)
	return taken, err
}

// InsertPlannedBlueprintSync records a planning attempt: a `created` row for
// a plan awaiting approval, or an `error` row for a planning failure.
func (s *PGStore) InsertPlannedBlueprintSync(ctx context.Context, p PlannedBlueprintSync) (PlannedBlueprintSync, error) {
	if p.ID == "" {
		p.ID = ids.New(ids.BlueprintSync)
	}
	if (p.State != BlueprintSyncStateCreated && p.State != BlueprintSyncStateError) || p.Path == "" {
		return PlannedBlueprintSync{}, fmt.Errorf("planned sync state %q path %q: %w", p.State, p.Path, ErrInvalid)
	}
	p.ErrorMessage, p.Note, p.CommitMessage = storablePtr(p.ErrorMessage), storable(p.Note), storable(p.CommitMessage)
	p.PlanActions, p.Notices = storableJSON(p.PlanActions), storableJSON(p.Notices)
	required := p.RequiredManualEnvVars
	if len(required) == 0 {
		required = json.RawMessage("[]")
	}
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO blueprint_syncs (id, blueprint_id, commit_id, state, started_at, completed_at, error_message,
			plan_path, plan_branch, required_manual_env_vars, plan_actions, note, commit_message, error_notices, failure_reason, plan_regions)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING created_at`,
		p.ID, p.BlueprintID, p.CommitID, p.State, p.StartedAt, p.CompletedAt, p.ErrorMessage,
		p.Path, nullIfEmpty(p.Branch), required, nullJSON(p.PlanActions), p.Note, p.CommitMessage, nullJSON(p.Notices), p.FailureReason, p.Regions,
	).Scan(&p.CreatedAt)
	if err != nil {
		return PlannedBlueprintSync{}, classify("Blueprint sync", err)
	}
	p.RequiredManualEnvVars = required
	return p, nil
}

// LatestBlueprintPlan returns the newest planning attempt of the Blueprint's
// current connection — planned, failed, or since approved — or ErrNotFound
// when it has none. Ordinary sync runs (and busy refusals) are not planning
// attempts, and neither are an earlier connection's: a row revived before
// migration 0229 kept the history of the connection it had before and had its
// created_at reset, and that earlier applied plan must not answer for the
// connection it has now (w2/m256 t014). A plan still waiting for approval a
// full BlueprintPlanApprovalWindow after it was planned (started_at, against
// now) counts as deleted, as on Render, whether or not the sweep has deleted
// it yet, so the attempt before it answers (w32/075).
func (s *PGStore) LatestBlueprintPlan(ctx context.Context, blueprintID string, now time.Time) (PlannedBlueprintSync, error) {
	return s.scanPlannedSync(ctx, `WHERE blueprint_id = $1 AND plan_path IS NOT NULL
		AND created_at >= (SELECT b.created_at FROM blueprints b WHERE b.id = $1)
		AND NOT (state = 'created' AND started_at <= $2)
		ORDER BY created_at DESC, id DESC LIMIT 1`, blueprintID, now.Add(-BlueprintPlanApprovalWindow))
}

// DeleteExpiredBlueprintPlans deletes up to limit planned syncs, oldest first,
// still waiting for approval a full BlueprintPlanApprovalWindow after they
// were planned, as Render deletes them (w32/075). It returns how many it
// deleted. An approval that admits the row first turns it into a run, which
// this never deletes.
func (s *PGStore) DeleteExpiredBlueprintPlans(ctx context.Context, now time.Time, limit int) (int, error) {
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM blueprint_syncs WHERE id IN (
			SELECT id FROM blueprint_syncs
			WHERE state = 'created' AND started_at <= $1
			ORDER BY started_at LIMIT $2
			FOR UPDATE SKIP LOCKED)`,
		now.Add(-BlueprintPlanApprovalWindow), limit)
	if err != nil {
		return 0, classify("Blueprint sync", err)
	}
	return int(tag.RowsAffected()), nil
}

// SettleNoChangesPlan records a plan that found nothing to change. It writes
// no sync row, as Render saves none, so a plan still waiting for approval
// stays the newest and approval applies it (w32/073). A Blueprint still
// `created` is in sync with manifest — its resources already match the file,
// which on Render needs no approval — so it leaves `created` (for `paused`
// when auto-sync is off, as a completed sync does), takes manifest as its
// stored file and stamps last_sync_at. A Blueprint in any other status keeps
// it. Whatever the status, the plan is stamped as no_changes_planned_at, so
// approval can tell that the newest plan found nothing to approve when no plan
// is waiting (w32/071), and the whole file is applied (first_applied_at). It
// returns the Blueprint as it now stands.
func (s *PGStore) SettleNoChangesPlan(ctx context.Context, blueprintID, tenantID, manifest string) (Blueprint, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Blueprint{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		UPDATE blueprints SET no_changes_planned_at = now(), first_applied_at = COALESCE(first_applied_at, now())
		WHERE id = $1 AND tenant_id = $2`, blueprintID, tenantID); err != nil {
		return Blueprint{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE blueprints SET status = CASE WHEN auto_sync THEN 'in_sync' ELSE 'paused' END,
			manifest = $3, last_sync_at = now(), updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND status = 'created' AND active_run_id IS NULL`, blueprintID, tenantID, manifest); err != nil {
		return Blueprint{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Blueprint{}, err
	}
	return s.GetBlueprint(ctx, blueprintID, tenantID)
}

// BlueprintPlannedSync returns one sync by id within its Blueprint, planned or
// not: a sync's page reads every sync through it (w3/m678).
func (s *PGStore) BlueprintPlannedSync(ctx context.Context, blueprintID, syncID string) (PlannedBlueprintSync, error) {
	return s.scanPlannedSync(ctx, `WHERE blueprint_id = $1 AND id = $2`, blueprintID, syncID)
}

// nullJSON stores an empty document as SQL NULL.
func nullJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func (s *PGStore) scanPlannedSync(ctx context.Context, where string, args ...any) (PlannedBlueprintSync, error) {
	var p PlannedBlueprintSync
	var path, branch *string
	err := s.Pool.QueryRow(ctx, `
		SELECT id, blueprint_id, commit_id, state, started_at, completed_at, created_at, error_message,
		       plan_path, plan_branch, required_manual_env_vars, plan_actions, action_states, note, commit_message, error_notices, failure_reason,
		       plan_regions
		FROM blueprint_syncs `+where, args...,
	).Scan(&p.ID, &p.BlueprintID, &p.CommitID, &p.State, &p.StartedAt, &p.CompletedAt, &p.CreatedAt, &p.ErrorMessage,
		&path, &branch, &p.RequiredManualEnvVars, &p.PlanActions, &p.ActionStates, &p.Note, &p.CommitMessage, &p.Notices, &p.FailureReason,
		&p.Regions)
	if err != nil {
		return PlannedBlueprintSync{}, classify("Blueprint sync", err)
	}
	if path != nil {
		p.Path = *path
	}
	if branch != nil {
		p.Branch = *branch
	}
	return p, nil
}
