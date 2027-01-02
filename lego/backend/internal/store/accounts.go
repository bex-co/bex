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
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/jackc/pgx/v5"
)

const (
	AccountDeletionPending  = "pending"
	AccountDeletionCleaning = "cleaning"
	AccountDeletionIdentity = "identity"
	AccountDeletionDone     = "done"

	AccountWorkspaceDelete  = "delete"
	AccountWorkspaceLeave   = "leave"
	AccountWorkspaceBlocked = "blocked"

	// Why a workspace blocks the deletion of an account (ADR086).
	//
	// AccountBlockedLastAdmin: the workspace stays, and no other Admin would be
	// left in it.
	AccountBlockedLastAdmin = "last_admin"
	// AccountBlockedOrganizationPrimary: the same, for the primary workspace of
	// an org that stays.
	AccountBlockedOrganizationPrimary = "organization_primary"
	// AccountBlockedLastOrganizationOwner: the account is the only Owner of an
	// org that stays. The row is the org's primary workspace.
	AccountBlockedLastOrganizationOwner = "last_organization_owner"
)

// AccountWorkspaceDisposition is what deleting an account does to one
// workspace. Reason says why a blocked one blocks, and OrganizationID names
// the org when the reason is about one; both are empty on any other row.
type AccountWorkspaceDisposition struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Action         string `json:"action"`
	Reason         string `json:"reason,omitempty"`
	OrganizationID string `json:"organizationId,omitempty"`
}

// deletedSubjectPrefix leads the marker account deletion writes over a deleted
// person's subject wherever their provenance is kept (deleted_marker,
// CleanupAccountSubject): "deleted:<own- id>".
const deletedSubjectPrefix = "deleted:"

// DeletedSubject reports whether subject is a deleted person's marker.
func DeletedSubject(subject string) bool {
	return strings.HasPrefix(subject, deletedSubjectPrefix)
}

// DeletedUserID is the usr- id of the person whose marker subject is, "" for
// anything else. It reads the id in the marker and looks nothing up: an email
// takes the marker when a deletion is accepted (cleanupAccountEmail), before
// owner_ids knows it (CleanupAccountSubject).
func DeletedUserID(subject string) string {
	own, deleted := strings.CutPrefix(subject, deletedSubjectPrefix)
	if kind, ok := ids.KindOf(own); !deleted || !ok || kind != ids.Owner {
		return ""
	}
	return ids.UserPublicID(own)
}

type AccountDeletion struct {
	Subject       string
	DeletedMarker string
	State         string
	Workspaces    []AccountWorkspaceDisposition
	Attempts      int
	ClaimedUntil  *time.Time
	NextAttemptAt time.Time
	LastError     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type AccountDeletionBlockedError struct {
	Workspaces []AccountWorkspaceDisposition
}

func (e *AccountDeletionBlockedError) Error() string {
	return "account deletion would orphan one or more workspaces"
}

func (s *PGStore) AccountDeletionTombstoned(ctx context.Context, subject string) (bool, error) {
	var pending bool
	err := s.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM account_deletions WHERE subject = $1)`, subject,
	).Scan(&pending)
	return pending, err
}

// accountDispositionWithoutMachines is the one rule Preview and Begin share:
// each workspace of subject's, then what their orgs need (keepOrganizations).
// Someone whose own account deletion is accepted is leaving too, so they are
// never the Admin or Owner who stays behind. An org's primary comes last: its
// row takes the org with it, so a teardown in this order deletes the org's
// other workspaces while they are still in it.
func accountDispositionWithoutMachines(ctx context.Context, q accountQuerier, subject string, machineSubjects []string, opsWorkspaceID string) ([]AccountWorkspaceDisposition, error) {
	// COALESCE: a nil machineSubjects slice arrives as SQL NULL, and
	// `NOT (x = ANY(NULL))` is NULL — silently filtering out every member and
	// misclassifying each workspace as blocked. nil must mean "no machines".
	rows, err := q.Query(ctx, `
		SELECT t.id, COALESCE(NULLIF(t.display_name, ''), t.name),
		       (SELECT count(*) FROM tenant_members all_m
		        WHERE all_m.tenant_id = t.id
		          AND NOT (all_m.subject = ANY(COALESCE($2::text[], '{}')))),
		       (SELECT count(*) FROM tenant_members admins
		        WHERE admins.tenant_id = t.id AND admins.role = 'admin' AND admins.kind = 'user'
		          AND admins.subject != $1
		          AND NOT (admins.subject = ANY(COALESCE($2::text[], '{}')))
		          AND NOT EXISTS (SELECT 1 FROM account_deletions d WHERE d.subject = admins.subject))
		FROM tenants t
		JOIN tenant_members mine ON mine.tenant_id = t.id
		WHERE mine.subject = $1
		ORDER BY EXISTS (SELECT 1 FROM organizations o WHERE o.primary_workspace_id = t.id), t.id`, subject, machineSubjects)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AccountWorkspaceDisposition
	for rows.Next() {
		var d AccountWorkspaceDisposition
		var members, otherAdmins int
		if err := rows.Scan(&d.ID, &d.Name, &members, &otherAdmins); err != nil {
			return nil, err
		}
		switch {
		// ADR088 §4: a sole-member OPS workspace must never ride the account-
		// deletion cascade into teardown — that would lock every operator out
		// of the observability UI. Classify it blocked (the request refuses up
		// front, like a shared workspace with no other admin) instead of delete.
		case members == 1 && opsWorkspaceID != "" && d.ID == opsWorkspaceID:
			d.Action, d.Reason = AccountWorkspaceBlocked, AccountBlockedLastAdmin
		case members == 1:
			d.Action = AccountWorkspaceDelete
		case otherAdmins > 0:
			d.Action = AccountWorkspaceLeave
		default:
			d.Action, d.Reason = AccountWorkspaceBlocked, AccountBlockedLastAdmin
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keepOrganizations(ctx, q, subject, out)
}

type accountQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// keepOrganizations blocks a plan that would end an org other people still
// use, or leave one without an Owner (ADR115 D4). An org whose every workspace
// goes with the account, and which has no other Owner, goes with it. Any other
// org stays: its primary may not be deleted, and an Owner may not be its last.
func keepOrganizations(ctx context.Context, q accountQuerier, subject string, plan []AccountWorkspaceDisposition) ([]AccountWorkspaceDisposition, error) {
	var deletes []string
	for _, d := range plan {
		if d.Action == AccountWorkspaceDelete {
			deletes = append(deletes, d.ID)
		}
	}
	rows, err := q.Query(ctx, `
		SELECT o.id, p.id, COALESCE(NULLIF(p.display_name, ''), p.name),
		       EXISTS (SELECT 1 FROM organization_members me
		               WHERE me.organization_id = o.id AND me.subject = $1 AND me.role = 'owner'),
		       EXISTS (`+remainingOwners+`),
		       EXISTS (SELECT 1 FROM tenants w WHERE w.organization_id = o.id AND NOT (w.id = ANY(COALESCE($2::text[], '{}'))))
		FROM organizations o
		JOIN tenants p ON p.id = o.primary_workspace_id
		WHERE o.id IN (`+subjectOrganizations+`)
		ORDER BY o.id`, subject, deletes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		primary := AccountWorkspaceDisposition{Action: AccountWorkspaceBlocked}
		var owner, otherOwner, workspaceStays bool
		if err := rows.Scan(&primary.OrganizationID, &primary.ID, &primary.Name, &owner, &otherOwner, &workspaceStays); err != nil {
			return nil, err
		}
		if !workspaceStays && !otherOwner {
			continue
		}
		at := slices.IndexFunc(plan, func(d AccountWorkspaceDisposition) bool { return d.ID == primary.ID })
		switch {
		case at >= 0 && plan[at].Action != AccountWorkspaceLeave:
			primary.Reason = AccountBlockedOrganizationPrimary
		case owner && !otherOwner:
			primary.Reason = AccountBlockedLastOrganizationOwner
		default:
			continue
		}
		if at < 0 {
			plan = append(plan, primary)
		} else {
			plan[at] = primary
		}
	}
	return plan, rows.Err()
}

func (s *PGStore) PreviewAccountDeletion(ctx context.Context, subject string, machineSubjects []string) ([]AccountWorkspaceDisposition, error) {
	return accountDispositionWithoutMachines(ctx, s.Pool, subject, machineSubjects, s.OpsWorkspaceID)
}

// BeginAccountDeletion serializes against membership mutations with the same
// per-workspace advisory locks they use, and against org changes with the org
// rows' locks, rechecks disposition, and writes the tombstone plus immutable
// workspace plan in one transaction.
func (s *PGStore) BeginAccountDeletion(ctx context.Context, subject, email string, machineSubjects []string) (AccountDeletion, error) {
	existing, err := scanAccountDeletion(s.Pool.QueryRow(ctx, `
		SELECT subject, deleted_marker, state, workspace_plan, attempts, claimed_until,
		       next_attempt_at, last_error, created_at, updated_at
		FROM account_deletions WHERE subject = $1`, subject))
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return AccountDeletion{}, err
	}

	var deletion AccountDeletion
	ownID, err := s.OwnerIDForSubject(ctx, subject)
	if err != nil {
		return AccountDeletion{}, err
	}
	marker := deletedSubjectPrefix + ownID
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSubjectMembership(ctx, tx, subject); err != nil {
			return err
		}
		// The optimistic read above avoids a transaction for ordinary internal
		// retries. Recheck under the subject lock so concurrent first requests
		// converge on the winner without re-running preflight or email cleanup.
		existing, err := scanAccountDeletion(tx.QueryRow(ctx, `
			SELECT subject, deleted_marker, state, workspace_plan, attempts, claimed_until,
			       next_attempt_at, last_error, created_at, updated_at
			FROM account_deletions WHERE subject = $1`, subject))
		if err == nil {
			deletion = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT tenant_id FROM tenant_members WHERE subject = $1 ORDER BY tenant_id`, subject)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.lockTenant(ctx, tx, id); err != nil {
				return err
			}
		}
		// Membership mutations take the same workspace advisory locks before
		// changing rows. Lock the caller's rows only after those locks (the shared
		// order avoids deadlocks), then ensure no workspace joined the set between
		// discovery and locking.
		lockedRows, err := tx.Query(ctx,
			`SELECT tenant_id FROM tenant_members WHERE subject = $1 ORDER BY tenant_id FOR UPDATE`, subject)
		if err != nil {
			return err
		}
		var lockedIDs []string
		for lockedRows.Next() {
			var id string
			if err := lockedRows.Scan(&id); err != nil {
				lockedRows.Close()
				return err
			}
			lockedIDs = append(lockedIDs, id)
		}
		lockedRows.Close()
		if err := lockedRows.Err(); err != nil {
			return err
		}
		if !slices.Equal(ids, lockedIDs) {
			return fmt.Errorf("account memberships changed during deletion preflight: %w", ErrConflict)
		}
		// Workspaces before orgs, the order an invite's redemption takes them in.
		if err := lockSubjectOrganizations(ctx, tx, subject); err != nil {
			return err
		}
		plan, err := accountDispositionWithoutMachines(ctx, tx, subject, machineSubjects, s.OpsWorkspaceID)
		if err != nil {
			return err
		}
		var blocked []AccountWorkspaceDisposition
		for _, d := range plan {
			if d.Action == AccountWorkspaceBlocked {
				blocked = append(blocked, d)
			}
		}
		if len(blocked) > 0 {
			return &AccountDeletionBlockedError{Workspaces: blocked}
		}
		encoded, err := json.Marshal(plan)
		if err != nil {
			return err
		}
		deletion, err = scanAccountDeletion(tx.QueryRow(ctx, `
			INSERT INTO account_deletions (subject, deleted_marker, workspace_plan)
			VALUES ($1, $2, $3)
			ON CONFLICT (subject) DO NOTHING
			RETURNING subject, deleted_marker, state, workspace_plan, attempts, claimed_until,
			          next_attempt_at, last_error, created_at, updated_at`, subject, marker, encoded))
		if errors.Is(err, pgx.ErrNoRows) {
			deletion, err = scanAccountDeletion(tx.QueryRow(ctx, `
				SELECT subject, deleted_marker, state, workspace_plan, attempts, claimed_until,
				       next_attempt_at, last_error, created_at, updated_at
				FROM account_deletions WHERE subject = $1`, subject))
			return err
		}
		if err != nil {
			return err
		}
		// A pending workspace-create handle is a financial capability bound to
		// this subject. Retire it in the same tombstone transaction so a deleted
		// identity can never return and finalize its old attempt.
		if _, err := tx.Exec(ctx, `
			UPDATE workspace_creation_attempts
			SET state='cleanup_pending', expires_at=now(), cleanup_claimed_until=NULL, updated_at=now()
			WHERE owner_subject=$1 AND state NOT IN ('finalized','cleanup_pending','expired')`, subject); err != nil {
			return err
		}
		return cleanupAccountEmail(ctx, tx, email, deletion.DeletedMarker)
	})
	if err != nil {
		return AccountDeletion{}, err
	}
	return deletion, nil
}

func scanAccountDeletion(row pgx.Row) (AccountDeletion, error) {
	var d AccountDeletion
	var encoded []byte
	err := row.Scan(&d.Subject, &d.DeletedMarker, &d.State, &encoded, &d.Attempts, &d.ClaimedUntil,
		&d.NextAttemptAt, &d.LastError, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return AccountDeletion{}, err
	}
	if err := json.Unmarshal(encoded, &d.Workspaces); err != nil {
		return AccountDeletion{}, err
	}
	return d, nil
}

func (s *PGStore) ClaimAccountDeletions(ctx context.Context, limit int) ([]AccountDeletion, error) {
	if limit <= 0 {
		limit = 20
	}
	var out []AccountDeletion
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			UPDATE account_deletions d SET
				claimed_until = now() + interval '2 minutes', attempts = attempts + 1,
				updated_at = now()
			WHERE subject IN (
				SELECT subject FROM account_deletions
				WHERE state != 'done' AND next_attempt_at <= now()
				  AND (claimed_until IS NULL OR claimed_until < now())
				ORDER BY next_attempt_at, created_at
				FOR UPDATE SKIP LOCKED LIMIT $1
			)
			RETURNING subject, deleted_marker, state, workspace_plan, attempts, claimed_until,
			          next_attempt_at, last_error, created_at, updated_at`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			d, err := scanAccountDeletion(rows)
			if err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

func (s *PGStore) AdvanceAccountDeletion(ctx context.Context, subject, from, to string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE account_deletions SET state = $3,
			claimed_until = CASE WHEN $3 = 'done' THEN NULL ELSE now() + interval '2 minutes' END,
			next_attempt_at = now(), last_error = '', updated_at = now(),
			completed_at = CASE WHEN $3 = 'done' THEN now() ELSE completed_at END
		WHERE subject = $1 AND state = $2`, subject, from, to)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("account deletion state changed: %w", ErrConflict)
	}
	return nil
}

func (s *PGStore) FailAccountDeletion(ctx context.Context, subject, message string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE account_deletions SET claimed_until = NULL,
			next_attempt_at = now() + LEAST(interval '15 minutes', interval '5 seconds' * power(2, LEAST(attempts, 8))),
			last_error = $2, updated_at = now()
		WHERE subject = $1`, subject, core.BoundText(strings.TrimSpace(message), 500))
	return err
}

// RemoveAccountMember rechecks that another admin exists and removes the
// deleting subject atomically, ending their onboarding owner binding as
// RemoveMember does (detachOwnerTx). Unlike RemoveMember it refuses unless
// another human admin remains, whatever the departing member's role.
func (s *PGStore) RemoveAccountMember(ctx context.Context, tenantID, subject string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := s.lockTenant(ctx, tx, tenantID); err != nil {
			return err
		}
		var otherAdmins int
		// "another admin" means another PERSON (w5/m103): a machine binding must
		// never be what lets an account deletion proceed, leaving a workspace
		// administered only by an API key.
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tenant_members
			WHERE tenant_id = $1 AND role = 'admin' AND kind = 'user' AND subject != $2`, tenantID, subject).Scan(&otherAdmins); err != nil {
			return err
		}
		if otherAdmins == 0 {
			return ErrLastAdmin
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenant_members WHERE tenant_id = $1 AND subject = $2`, tenantID, subject); err != nil {
			return err
		}
		return detachOwnerTx(ctx, tx, tenantID, subject)
	})
}

// CleanupAccountSubject removes active personal state and anonymizes retained
// workspace/audit provenance. It runs only after workspace disposition.
func (s *PGStore) CleanupAccountSubject(ctx context.Context, subject, marker string) error {
	if marker == "" {
		return fmt.Errorf("account deletion marker missing: %w", ErrInvalid)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		deletes := []string{
			`DELETE FROM notification_settings WHERE subject = $1`,
			// The account's Dashboard and Log Explorer themes (w3/m531).
			`DELETE FROM user_theme_settings WHERE subject = $1`,
			// The workspaces the account selected in its MCP sessions
			// (w37/m946), which expire within 24 hours anyway.
			`DELETE FROM mcp_session_workspaces WHERE subject = $1`,
			// The account's avatar and its open upload slots (w1/m648). The
			// avatar is keyed by the own- id, which owner_ids still maps to
			// the subject here: the marker swap below runs after the deletes.
			`DELETE FROM avatars WHERE avatar_type = 'ACCOUNT'
				AND owner_id IN (SELECT own_id FROM owner_ids WHERE subject = $1)`,
			`DELETE FROM avatar_uploads WHERE subject = $1`,
			`DELETE FROM ssh_keys WHERE subject = $1`,
			// S3 access keys the subject made (ADR112 D3). The credential cleanup
			// that runs first deletes them with their OpenBao secrets; a row it
			// left is deleted here, never anonymized: a key whose creator is gone
			// is a credential nobody owns.
			`DELETE FROM object_access_keys WHERE created_by = $1`,
			`DELETE FROM github_connect_transactions WHERE subject = $1`,
			`DELETE FROM slack_connect_transactions WHERE subject = $1`,
			// The claim selector's pending choices (ADR078 §3a) are the same
			// class as the connect transaction above: in-flight, subject-bound
			// browser state that authorizes a binding. Delete rather than
			// anonymize — an orphaned selection must never be completable.
			`DELETE FROM github_claim_selections WHERE subject = $1`,
			// CLI telemetry rows are the reporter's own diagnostics (w5/m92):
			// delete, don't anonymize — the stable installation_id would
			// keep anonymized rows linkable, so a marker swap is incomplete.
			`DELETE FROM cli_telemetry_events WHERE subject = $1`,
			// A deleted account leaves every organization it was in
			// (w7/m464); its workspace memberships go with the account
			// workspace disposition.
			`DELETE FROM organization_members WHERE subject = $1`,
			// Ephemeral log-subscription leases expire within 60 s; deleting
			// them on account cleanup leaves no subject reference behind (w8/m579).
			`DELETE FROM log_subscription_slots WHERE subject = $1`,
		}
		for _, statement := range deletes {
			if _, err := tx.Exec(ctx, statement, subject); err != nil {
				return err
			}
		}
		updates := []string{
			`UPDATE product_activity_events SET actor_id = '', actor_type = 'unknown' WHERE actor_id = $1 AND $2 <> ''`,
			`UPDATE ssh_sessions SET subject = $2 WHERE subject = $1`,
			`UPDATE sandbox_executions SET subject = $2 WHERE subject = $1`,
			`UPDATE sandbox_snapshots SET requested_by = $2 WHERE requested_by = $1`,
			`UPDATE sandbox_group_credential_versions SET updated_by = $2 WHERE updated_by = $1`,
			`UPDATE oauth_revocations SET subject = $2 WHERE subject = $1`,
			`UPDATE tenant_invites SET invited_by = $2 WHERE invited_by = $1`,
			`UPDATE organization_invites SET invited_by = $2 WHERE invited_by = $1`,
			`UPDATE registry_credentials SET created_by = $2 WHERE created_by = $1`,
			// An org's audit-log key the person made is revoked with their
			// account (its Hydra client goes with every key they made) and
			// stays as a tombstone (w1/m657, ADR115 D11).
			`UPDATE organization_api_keys SET created_by = $2, revoked_at = coalesce(revoked_at, now()) WHERE created_by = $1`,
			`UPDATE webhook_endpoints SET created_by = $2 WHERE created_by = $1`,
			`UPDATE notification_slack_connections SET created_by = $2 WHERE created_by = $1`,
			`UPDATE agent_session_attachments SET created_by = $2 WHERE created_by = $1`,
			`UPDATE agent_skills SET updated_by = $2 WHERE updated_by = $1`,
			`UPDATE agent_skill_versions SET created_by = $2 WHERE created_by = $1`,
			`UPDATE agent_automations SET created_by = $2 WHERE created_by = $1`,
			// oauth_revocations.subject moves to the same marker above, so the
			// pair still matches.
			`UPDATE agent_automations SET app_subject = $2 WHERE app_subject = $1`,
			`UPDATE agent_sessions SET created_by = $2 WHERE created_by = $1`,
			`UPDATE agent_session_turns SET started_by = $2 WHERE started_by = $1`,
			// Not the marker: a sandbox opened for no member's editor gets no
			// Git credential unless someone is logged in to it (ADR054 D8).
			`UPDATE agent_sessions SET editor_opened_by = '' WHERE editor_opened_by = $1 AND $2 <> ''`,
			// Each data-use acknowledgement the account gave keeps its time and
			// agent and names the marker (w9/m1018). A workspace's acks are a
			// jsonb object of {at, by}; only a row naming the subject is
			// rewritten.
			`UPDATE agent_environments SET agent_data_use_acks = (
				SELECT jsonb_object_agg(k, CASE WHEN v->>'by' = $1 THEN jsonb_set(v, '{by}', to_jsonb($2::text)) ELSE v END)
				FROM jsonb_each(agent_data_use_acks) AS e(k, v))
				WHERE EXISTS (SELECT 1 FROM jsonb_each(agent_data_use_acks) AS e(k, v) WHERE v->>'by' = $1)`,
			`UPDATE agent_session_feedback SET actor = $2 WHERE actor = $1`,
			`UPDATE webhook_delivery_attempts SET requested_by = $2 WHERE requested_by = $1`,
			`UPDATE deploys SET triggered_by = $2 WHERE triggered_by = $1`,
			// The partial deploys_canceled_by_idx serves this (w1/m762).
			`UPDATE deploys SET canceled_by = $2 WHERE canceled_by = $1 AND canceled_by <> ''`,
			`UPDATE cron_run_actors SET triggered_by = $2 WHERE triggered_by = $1`,
			`UPDATE cron_run_actors SET canceled_by = $2 WHERE canceled_by = $1`,
			`UPDATE audit_events SET caller = $2 WHERE caller = $1`,
			`UPDATE audit_events SET service_event_actor = NULL WHERE service_event_actor = $1 AND $2 <> ''`,
			// user_email too: one recorded before the account's last email change
			// is not the address cleanupAccountEmail looks for.
			`UPDATE sandbox_lifecycle_events SET actor_subject = NULL, api_key_id = NULL, user_email = '' WHERE actor_subject = $1 AND $2 <> ''`,
			`UPDATE owner_ids SET subject = $2 WHERE subject = $1`,
		}
		for _, statement := range updates {
			if _, err := tx.Exec(ctx, statement, subject, marker); err != nil {
				return err
			}
		}
		// Retain provider correlations for retryable financial cleanup and the
		// existing terminal sweep. An attempt's billing address may differ from
		// the account email; both are personal state once its owner is deleted.
		// Leave updated_at alone so anonymization cannot extend retention.
		_, err := tx.Exec(ctx, `
			UPDATE workspace_creation_attempts SET owner_subject = $2, billing_email = $3
			WHERE owner_subject = $1`, subject, marker, anonymousAccountEmail(marker))
		return err
	})
}

// cleanupAccountEmail runs in the same transaction that first records intent,
// after the tombstone insert and before commit. This removes email-bearing
// state without ever persisting the address in retryable worker state.
func cleanupAccountEmail(ctx context.Context, tx pgx.Tx, email, marker string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil
	}
	for _, statement := range []string{
		`DELETE FROM tenant_invites WHERE lower(email) = lower($1) AND accepted_at IS NULL`,
		`DELETE FROM organization_invites WHERE lower(email) = lower($1) AND accepted_at IS NULL`,
		// The workspace's email goes back to its owner's (w39/m6).
		`UPDATE tenants SET email = '' WHERE lower(email) = lower($1)`,
	} {
		if _, err := tx.Exec(ctx, statement, email); err != nil {
			return err
		}
	}
	anonymousEmail := anonymousAccountEmail(marker)
	for _, statement := range []string{
		`UPDATE tenant_invites SET email = $2 WHERE lower(email) = lower($1)`,
		`UPDATE organization_invites SET email = $2 WHERE lower(email) = lower($1)`,
		`UPDATE workspace_creation_attempts SET billing_email = $2 WHERE lower(billing_email) = lower($1)`,
		`UPDATE tenants SET billing_email = $2 WHERE lower(billing_email) = lower($1)`,
		// Who started a sandbox, as its created event names them (w1/m658).
		`UPDATE sandbox_lifecycle_events SET user_email = $2 WHERE user_email <> '' AND lower(user_email) = lower($1)`,
	} {
		if _, err := tx.Exec(ctx, statement, email, anonymousEmail); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx,
		`UPDATE audit_events SET target_name = $2 WHERE lower(target_name) = lower($1)`, email, marker)
	return err
}

// anonymousEmailDomain ends the placeholder for a deleted account's address. No
// mailbox has it: RFC 2606 reserves .invalid.
const anonymousEmailDomain = "@invalid"

// anonymousAccountEmail is the placeholder cleanupAccountEmail writes over a
// deleted account's address.
func anonymousAccountEmail(marker string) string {
	return strings.ReplaceAll(marker, ":", "-") + anonymousEmailDomain
}

// LiveEmail is a stored address, "" once the placeholder took its place: it is
// nobody's to write to, and it carries the person's own- id, which no read
// answers (w3-routine/384).
func LiveEmail(email string) string {
	if strings.HasSuffix(email, anonymousEmailDomain) {
		return ""
	}
	return email
}
