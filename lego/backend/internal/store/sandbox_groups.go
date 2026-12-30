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
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Sandbox groups (w22/m311, docs/ADR042-sandbox-cluster-substrate.md
// § Sandbox groups): the unit a Render sandbox is created in and a concurrency
// limit applies to.

// DefaultSandboxGroupName is what a workspace's lazily created default group is
// called; Render's OpenAPI example names it "Default".
const DefaultSandboxGroupName = "Default"

// SandboxGroupRegion is the one region Render runs sandboxes in
// (render.com/docs/sandboxes-limits, read 2026-11-10). bex accepts it on a
// group create and reads it only on a deployment that names no region of its
// own (sandbox.Service.region, w32/016); placement ignores it.
const SandboxGroupRegion = "oregon"

var (
	// ErrSandboxAdmissionBusy is an admission that could not get its workspace's
	// lock in time: another create or resume of the workspace held it, which only
	// a hung OpenSandbox read makes long. The caller retries.
	ErrSandboxAdmissionBusy = errors.New("sandbox admission busy")
	// ErrSandboxGroupNameTaken is a create or a rename to a name another live
	// group of the workspace already has (Render answers 409).
	ErrSandboxGroupNameTaken = errors.New("sandbox group name already taken")
	// ErrSandboxGroupLimit is a create past the workspace's group cap (Render's
	// `sandbox_group_limit_reached`).
	ErrSandboxGroupLimit = errors.New("sandbox group limit reached")
	// ErrSandboxGroupIsDefault is a delete of the workspace's default group
	// (Render's `default_sandbox_group_not_deletable`).
	ErrSandboxGroupIsDefault = errors.New("the default sandbox group cannot be deleted")
	// ErrDefaultSandboxGroupInEnvironment is a write that would leave the
	// workspace's default group in an environment: putting the default in one,
	// or making a group that is in one the default (Render's
	// `default_sandbox_group_not_allowed_in_environment`).
	ErrDefaultSandboxGroupInEnvironment = errors.New("the default sandbox group cannot be in an environment")
)

// SandboxGroup is one row of sandbox_groups. ConcurrencyLimit is the configured
// value; the effective limit the API reports is that capped by the platform's
// maximum, which the sandbox service applies. EnvironmentID is the durable
// (env-) id of the project environment the group was placed in, empty when it
// is in none (w22/m412); the sandbox service checks it belongs to the group's
// workspace before it is written.
type SandboxGroup struct {
	ID               string
	WorkspaceID      string
	Name             string
	Region           string
	EnvironmentID    string
	ConcurrencyLimit int
	IsDefault        bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SandboxGroupMember binds one sandbox to its group. LeaseUntil is the end of
// the slot reservation an admission wrote (nil when none).
type SandboxGroupMember struct {
	GroupID    string
	LeaseUntil *time.Time
}

const sandboxGroupColumns = `id, workspace_id, name, region, COALESCE(environment_id, ''), concurrency_limit, is_default, created_at, updated_at`

func scanSandboxGroup(row pgx.Row) (SandboxGroup, error) {
	var g SandboxGroup
	err := row.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Region, &g.EnvironmentID, &g.ConcurrencyLimit, &g.IsDefault, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}

// lockSandboxGroups serializes a workspace's group creates, so the cap and the
// "first group is the default" rule are checked against a count no concurrent
// create moves. It is a different lock domain from the admission lock below.
func lockSandboxGroups(ctx context.Context, tx pgx.Tx, workspaceID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "sandbox-groups:"+workspaceID)
	return err
}

// CreateSandboxGroup adds a group, placed in environmentID (a durable env- id;
// empty places it in none). The first group created outside an environment
// becomes the workspace's default, as on Render (a default cannot be in an
// environment, round 14, w2/m1156); a
// create past maxGroups (0 disables the cap) is ErrSandboxGroupLimit and a name
// another group has is ErrSandboxGroupNameTaken. An environment that does not
// exist is refused by the database; that it belongs to workspaceID is the
// caller's check.
func (s *PGStore) CreateSandboxGroup(ctx context.Context, workspaceID, name, region, environmentID string, concurrencyLimit, maxGroups int) (SandboxGroup, error) {
	var out SandboxGroup
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSandboxGroups(ctx, tx, workspaceID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM sandbox_groups WHERE workspace_id = $1 AND deleting_at IS NULL`, workspaceID).Scan(&count); err != nil {
			return err
		}
		if maxGroups > 0 && count >= maxGroups {
			return ErrSandboxGroupLimit
		}
		makeDefault := false
		if environmentID == "" {
			var hasDefault bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sandbox_groups WHERE workspace_id = $1 AND is_default)`, workspaceID).Scan(&hasDefault); err != nil {
				return err
			}
			makeDefault = !hasDefault
		}
		g, err := insertSandboxGroup(ctx, tx, workspaceID, name, region, environmentID, concurrencyLimit, makeDefault)
		out = g
		return err
	})
	return out, err
}

func insertSandboxGroup(ctx context.Context, tx pgx.Tx, workspaceID, name, region, environmentID string, concurrencyLimit int, isDefault bool) (SandboxGroup, error) {
	g, err := scanSandboxGroup(tx.QueryRow(ctx, `
		INSERT INTO sandbox_groups (id, workspace_id, name, region, environment_id, concurrency_limit, is_default)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+sandboxGroupColumns,
		ids.New(ids.SandboxGroup), workspaceID, name, region, nullIfEmpty(environmentID), concurrencyLimit, isDefault))
	if err != nil {
		return SandboxGroup{}, classifySandboxGroupWrite(err)
	}
	return g, nil
}

// classifySandboxGroupWrite is the error of a write that sets a group's name:
// the sandbox_groups_live_name index refusing a name another live group of
// the workspace has is ErrSandboxGroupNameTaken, the rest as classify maps it.
func classifySandboxGroupWrite(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "sandbox_groups_live_name" {
		return ErrSandboxGroupNameTaken
	}
	return classify("sandbox group", err)
}

// EnsureDefaultSandboxGroup returns the workspace's default group, creating it
// (named "Default") when the workspace has no group yet. This is how every
// workspace gets exactly one default without a creation hook or a backfill:
// Render does the same on a sandbox create before any group exists. A workspace
// with no group is below any group cap, so this never answers
// ErrSandboxGroupLimit.
func (s *PGStore) EnsureDefaultSandboxGroup(ctx context.Context, workspaceID string, concurrencyLimit int) (SandboxGroup, error) {
	// The common case is a read; take the lock only to create.
	if g, err := s.defaultSandboxGroup(ctx, workspaceID); err == nil {
		return g, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return SandboxGroup{}, err
	}
	var out SandboxGroup
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSandboxGroups(ctx, tx, workspaceID); err != nil {
			return err
		}
		var err error
		out, err = ensureDefaultSandboxGroup(ctx, tx, workspaceID, concurrencyLimit)
		return err
	})
	return out, err
}

// ensureDefaultSandboxGroup is EnsureDefaultSandboxGroup's decision inside a
// transaction whose caller already holds the sandbox-groups lock (or is the
// admission transaction, which takes it in EnsureDefault below): the marked
// default when there is one, else the oldest live group outside an
// environment promoted, else a new group named "Default". A caller that
// then refuses rolls all of it back with its transaction.
func ensureDefaultSandboxGroup(ctx context.Context, tx pgx.Tx, workspaceID string, concurrencyLimit int) (SandboxGroup, error) {
	g, err := scanSandboxGroup(tx.QueryRow(ctx,
		`SELECT `+sandboxGroupColumns+` FROM sandbox_groups WHERE workspace_id = $1 AND is_default`, workspaceID))
	if err == nil {
		return g, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return SandboxGroup{}, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sandbox_groups WHERE workspace_id = $1 AND deleting_at IS NULL`, workspaceID).Scan(&count); err != nil {
		return SandboxGroup{}, err
	}
	if count > 0 {
		// The first group created in an environment leaves the workspace with
		// none (a default cannot be in an environment): the oldest group
		// outside one takes the role, and with none the default is created.
		g, err = scanSandboxGroup(tx.QueryRow(ctx, `
			UPDATE sandbox_groups SET is_default = true, updated_at = now()
			WHERE id = (SELECT id FROM sandbox_groups WHERE workspace_id = $1 AND deleting_at IS NULL AND environment_id IS NULL ORDER BY created_at, id LIMIT 1)
			RETURNING `+sandboxGroupColumns, workspaceID))
		if !errors.Is(err, pgx.ErrNoRows) {
			return g, err
		}
	}
	return insertSandboxGroup(ctx, tx, workspaceID, DefaultSandboxGroupName, SandboxGroupRegion, "", concurrencyLimit, true)
}

// DefaultSandboxGroup returns the group EnsureDefaultSandboxGroup would answer,
// or ErrNotFound when that would have to add one. It writes nothing, for
// lookups that must not create the group on their way to refusing. With no
// group marked the default it is the oldest one outside an environment, which
// ensure would promote: a group taken out of its environment leaves the
// workspace like that, and what it holds must still be found.
func (s *PGStore) DefaultSandboxGroup(ctx context.Context, workspaceID string) (SandboxGroup, error) {
	g, err := scanSandboxGroup(s.Pool.QueryRow(ctx, `
		SELECT `+sandboxGroupColumns+` FROM sandbox_groups
		WHERE workspace_id = $1 AND deleting_at IS NULL AND (is_default OR environment_id IS NULL)
		ORDER BY is_default DESC, created_at, id LIMIT 1`, workspaceID))
	if err != nil {
		return SandboxGroup{}, classify("sandbox group", err)
	}
	return g, nil
}

func (s *PGStore) defaultSandboxGroup(ctx context.Context, workspaceID string) (SandboxGroup, error) {
	return scanSandboxGroup(s.Pool.QueryRow(ctx,
		`SELECT `+sandboxGroupColumns+` FROM sandbox_groups WHERE workspace_id = $1 AND is_default`, workspaceID))
}

// maxSandboxGroupsListed bounds a list when the group cap is disabled.
const maxSandboxGroupsListed = 1000

// SandboxGroups returns one workspace's groups, newest first.
func (s *PGStore) SandboxGroups(ctx context.Context, workspaceID string) ([]SandboxGroup, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+sandboxGroupColumns+` FROM sandbox_groups WHERE workspace_id = $1 AND deleting_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT $2`, workspaceID, maxSandboxGroupsListed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SandboxGroup{}
	for rows.Next() {
		g, err := scanSandboxGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SandboxGroup returns one group of a workspace, or ErrNotFound. A group of
// another workspace, or one being deleted, is ErrNotFound too.
func (s *PGStore) SandboxGroup(ctx context.Context, workspaceID, id string) (SandboxGroup, error) {
	g, err := scanSandboxGroup(s.Pool.QueryRow(ctx,
		`SELECT `+sandboxGroupColumns+` FROM sandbox_groups WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NULL`, workspaceID, id))
	if err != nil {
		return SandboxGroup{}, classify("sandbox group", err)
	}
	return g, nil
}

// SandboxGroupWorkspace is the by-id routing read: the workspace a group
// belongs to, or ErrNotFound. It only routes; every verb still authorizes and
// loads the group through SandboxGroup in that workspace.
func (s *PGStore) SandboxGroupWorkspace(ctx context.Context, id string) (string, error) {
	var workspace string
	if err := s.Pool.QueryRow(ctx, `SELECT workspace_id FROM sandbox_groups WHERE id = $1 AND deleting_at IS NULL`, id).Scan(&workspace); err != nil {
		return "", classify("sandbox group", err)
	}
	return workspace, nil
}

// UpdateSandboxGroup atomically updates a live group's name, concurrency limit,
// or both under a FOR UPDATE row lock. When neither requested field differs
// from the stored row, it writes nothing, preserves updated_at, and reports
// changed == false. A name another live group of workspaceID holds returns
// ErrSandboxGroupNameTaken and rolls back the whole update. A missing or
// deleting group returns ErrNotFound.
func (s *PGStore) UpdateSandboxGroup(ctx context.Context, workspaceID, id string, name *string, limit *int) (SandboxGroup, bool, error) {
	var out SandboxGroup
	var changed bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := scanSandboxGroup(tx.QueryRow(ctx, `SELECT `+sandboxGroupColumns+` FROM sandbox_groups
			WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NULL FOR UPDATE`, workspaceID, id))
		if err != nil {
			return err
		}
		newName := g.Name
		if name != nil {
			newName = *name
		}
		newLimit := g.ConcurrencyLimit
		if limit != nil {
			newLimit = *limit
		}
		if newName == g.Name && newLimit == g.ConcurrencyLimit {
			out = g
			return nil
		}
		out, err = scanSandboxGroup(tx.QueryRow(ctx, `
			UPDATE sandbox_groups SET name = $2, concurrency_limit = $3, updated_at = now()
			WHERE id = $1 RETURNING `+sandboxGroupColumns, id, newName, newLimit))
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return SandboxGroup{}, false, classifySandboxGroupWrite(err)
	}
	return out, changed, nil
}

// SetSandboxGroupLimit changes a group's configured concurrency limit and
// returns the group. It never touches a sandbox: lowering the limit below the
// active count stops nothing (Render, pinned OpenAPI update-sandbox-group).
// A limit equal to the stored value writes nothing and preserves updated_at.
func (s *PGStore) SetSandboxGroupLimit(ctx context.Context, workspaceID, id string, limit int) (SandboxGroup, error) {
	g, _, err := s.UpdateSandboxGroup(ctx, workspaceID, id, nil, &limit)
	return g, err
}

// SetSandboxGroupName renames a live group of workspaceID and returns it
// (w1/m760, Render's updateSandboxGroup patch). A name another live group of
// the workspace has is ErrSandboxGroupNameTaken, decided by the
// sandbox_groups_live_name index, so two renames racing to one name cannot
// both win; a name a group being deleted had is free. The group's own name
// writes nothing and returns the group as it is. A group that does not exist,
// or is being deleted, is ErrNotFound.
func (s *PGStore) SetSandboxGroupName(ctx context.Context, workspaceID, id, name string) (SandboxGroup, error) {
	g, _, err := s.UpdateSandboxGroup(ctx, workspaceID, id, &name, nil)
	return g, err
}

// SetSandboxGroupEnvironment moves a group of workspaceID that is still in
// environment from ("" for none) to environment to ("" for none), and returns
// the environment the group is in afterwards: to, or the one another writer
// moved it to since the caller looked, which this write then leaves alone
// (w22/m603, Render's environment-resources routes). Moving the workspace's
// default group into an environment is ErrDefaultSandboxGroupInEnvironment,
// decided under the row lock SetDefaultSandboxGroup takes too, so the two
// cannot race a default into an environment; taking it out is allowed. A
// group that does not exist, or is being deleted, is ErrNotFound, and an
// environment that does not exist is refused by the database; that to belongs
// to workspaceID is the caller's check.
func (s *PGStore) SetSandboxGroupEnvironment(ctx context.Context, workspaceID, id, from, to string) (string, error) {
	var current string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var isDefault bool
		if err := tx.QueryRow(ctx, `SELECT COALESCE(environment_id, ''), is_default FROM sandbox_groups
			WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NULL FOR UPDATE`, workspaceID, id).Scan(&current, &isDefault); err != nil {
			return err
		}
		if current != from || current == to {
			return nil
		}
		if isDefault && to != "" {
			return ErrDefaultSandboxGroupInEnvironment
		}
		current = to
		_, err := tx.Exec(ctx, `UPDATE sandbox_groups SET environment_id = $2, updated_at = now() WHERE id = $1`, id, nullIfEmpty(to))
		return err
	})
	if err != nil {
		return "", classify("sandbox group", err)
	}
	return current, nil
}

// lockedSandboxGroup takes the workspace's group lock and the group's row for
// update, so a default swap and a delete mark never interleave.
func lockedSandboxGroup(ctx context.Context, tx pgx.Tx, workspaceID, id string) (SandboxGroup, error) {
	if err := lockSandboxGroups(ctx, tx, workspaceID); err != nil {
		return SandboxGroup{}, err
	}
	return scanSandboxGroup(tx.QueryRow(ctx, `SELECT `+sandboxGroupColumns+` FROM sandbox_groups
		WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NULL FOR UPDATE`, workspaceID, id))
}

// SetDefaultSandboxGroup makes a group the workspace's default and returns it
// along with whether the default changed (Render's `sandbox-groups default set`).
// The previous default stops being one in the same transaction, so a workspace
// always has exactly one. Setting the current default is a no-op with changed == false,
// and a group in an environment is ErrDefaultSandboxGroupInEnvironment (a default
// cannot be in one, Render's set-default-sandbox-group).
func (s *PGStore) SetDefaultSandboxGroup(ctx context.Context, workspaceID, id string) (SandboxGroup, bool, error) {
	var out SandboxGroup
	var changed bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		target, err := lockedSandboxGroup(ctx, tx, workspaceID, id)
		if err != nil {
			return err
		}
		if target.IsDefault {
			out = target
			return nil
		}
		if target.EnvironmentID != "" {
			return ErrDefaultSandboxGroupInEnvironment
		}
		if _, err := tx.Exec(ctx, `UPDATE sandbox_groups SET is_default = false, updated_at = now()
			WHERE workspace_id = $1 AND is_default`, workspaceID); err != nil {
			return err
		}
		out, err = scanSandboxGroup(tx.QueryRow(ctx, `UPDATE sandbox_groups SET is_default = true, updated_at = now()
			WHERE id = $1 RETURNING `+sandboxGroupColumns, id))
		if err != nil {
			return err
		}
		changed = true
		return nil
	})
	if err != nil {
		return SandboxGroup{}, false, classify("sandbox group", err)
	}
	return out, changed, nil
}

// MarkSandboxGroupDeleting starts a group's delete: from now on no read sees
// it and no sandbox is admitted to it. The default group is
// ErrSandboxGroupIsDefault; a group already being deleted, or none, is
// ErrNotFound.
func (s *PGStore) MarkSandboxGroupDeleting(ctx context.Context, workspaceID, id string) (SandboxGroup, error) {
	return s.MarkSandboxGroupDeletingGuarded(ctx, workspaceID, id, nil)
}

// MarkSandboxGroupDeletingGuarded starts a group's delete under the group's
// FOR UPDATE lock, running guard with the locked row and whether the group
// currently holds any credentials before flipping deleting_at (w34-routine/082).
// Any non-nil error returned by guard rolls back the transaction and is
// returned verbatim without store classification.
func (s *PGStore) MarkSandboxGroupDeletingGuarded(
	ctx context.Context,
	workspaceID, id string,
	guard func(ctx context.Context, g SandboxGroup, hasCredentials bool) error,
) (SandboxGroup, error) {
	var out SandboxGroup
	var guardErr error
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		g, err := lockedSandboxGroup(ctx, tx, workspaceID, id)
		if err != nil {
			return err
		}
		if guard != nil {
			var hasCredentials bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM sandbox_group_credentials
					WHERE workspace_id = $1 AND sandbox_group_id = $2
				)`, workspaceID, id).Scan(&hasCredentials); err != nil {
				return err
			}
			if err := guard(ctx, g, hasCredentials); err != nil {
				guardErr = err
				return err
			}
		}
		if g.IsDefault {
			return ErrSandboxGroupIsDefault
		}
		_, err = tx.Exec(ctx, `UPDATE sandbox_groups SET deleting_at = now(), updated_at = now() WHERE id = $1`, id)
		out = g
		return err
	})
	if guardErr != nil {
		return SandboxGroup{}, guardErr
	}
	if err != nil && !errors.Is(err, ErrSandboxGroupIsDefault) {
		return SandboxGroup{}, classify("sandbox group", err)
	}
	return out, err
}

// ClaimStaleSandboxGroupDeletes returns the groups whose delete was last
// attempted at least olderThan ago (by the database's clock) and has not
// finished, and restamps them, so one replica retries each and the next retry
// waits olderThan again.
func (s *PGStore) ClaimStaleSandboxGroupDeletes(ctx context.Context, olderThan time.Duration) ([]SandboxGroup, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE sandbox_groups SET deleting_at = now()
		WHERE deleting_at IS NOT NULL AND deleting_at < now() - make_interval(secs => $1)
		RETURNING `+sandboxGroupColumns, olderThan.Seconds())
	if err != nil {
		return nil, classify("sandbox groups", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (SandboxGroup, error) { return scanSandboxGroup(r) })
}

// DeleteSandboxGroup removes a group whose delete was started, with its
// sandbox bindings and its imported images' rows. A binding still holding a
// create's lease (the create may yet start its sandbox) is kept, so the group
// cannot be removed yet: the error says so and the sweeper retries once the
// lease ends and the sandbox can be terminated. Removing nothing is not an
// error: another replica may have finished the same delete.
func (s *PGStore) DeleteSandboxGroup(ctx context.Context, workspaceID, id string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sandbox_group_members
			WHERE workspace_id = $1 AND group_id = $2 AND (lease_until IS NULL OR lease_until < now())`, workspaceID, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM sandbox_groups WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NOT NULL`, workspaceID, id)
		return err
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return fmt.Errorf("sandbox group %s still has a sandbox being created; retrying once it starts", id)
	}
	return err
}

// GetSandboxGroupMember returns the group binding of one sandbox, or
// ErrNotFound when no binding exists for (workspaceID, sandboxID).
func (s *PGStore) GetSandboxGroupMember(ctx context.Context, workspaceID, sandboxID string) (SandboxGroupMember, error) {
	var m SandboxGroupMember
	err := s.Pool.QueryRow(ctx,
		`SELECT group_id, lease_until FROM sandbox_group_members WHERE workspace_id = $1 AND sandbox_id = $2`,
		workspaceID, sandboxID).Scan(&m.GroupID, &m.LeaseUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return SandboxGroupMember{}, ErrNotFound
	}
	return m, err
}

// SandboxGroupMembers returns the group binding of every sandbox of one
// workspace that has one, by public sandbox id.
func (s *PGStore) SandboxGroupMembers(ctx context.Context, workspaceID string) (map[string]SandboxGroupMember, error) {
	return sandboxGroupMembers(ctx, s.Pool, workspaceID)
}

type sandboxQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func sandboxGroupMembers(ctx context.Context, q sandboxQuerier, workspaceID string) (map[string]SandboxGroupMember, error) {
	rows, err := q.Query(ctx,
		`SELECT sandbox_id, group_id, lease_until FROM sandbox_group_members WHERE workspace_id = $1`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SandboxGroupMember{}
	for rows.Next() {
		var id string
		var m SandboxGroupMember
		if err := rows.Scan(&id, &m.GroupID, &m.LeaseUntil); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}

// SetSandboxSlotLease replaces a sandbox's slot reservation: until nil clears
// it (a suspended sandbox holds no slot), a time renews it. A time gives none
// to a sandbox whose reservation was cleared: a create that settles just after
// its sandbox was suspended takes no slot back. No binding row, no effect.
func (s *PGStore) SetSandboxSlotLease(ctx context.Context, workspaceID, sandboxID string, until *time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sandbox_group_members SET lease_until = $3
		WHERE workspace_id = $1 AND sandbox_id = $2 AND ($3::timestamptz IS NULL OR lease_until IS NOT NULL)`,
		workspaceID, sandboxID, until)
	return err
}

// ReleaseSandboxSlot removes a sandbox's binding: its create failed, or it was
// terminated, so it holds no slot.
func (s *PGStore) ReleaseSandboxSlot(ctx context.Context, workspaceID, sandboxID string) error {
	_, err := s.Pool.Exec(ctx,
		`DELETE FROM sandbox_group_members WHERE workspace_id = $1 AND sandbox_id = $2`, workspaceID, sandboxID)
	return err
}

// PruneSandboxGroupMembers deletes the bindings of one workspace's sandboxes
// absent from a complete OpenSandbox list. A row younger than ten minutes, or
// one still holding a slot lease, is kept: it may belong to a create that has
// not reached the list yet.
func (s *PGStore) PruneSandboxGroupMembers(ctx context.Context, workspaceID string, live []string) error {
	if live == nil {
		live = []string{}
	}
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM sandbox_group_members
		WHERE workspace_id = $1 AND NOT (sandbox_id = ANY($2::text[]))
		  AND created_at < now() - interval '10 minutes'
		  AND (lease_until IS NULL OR lease_until < now())`,
		workspaceID, live)
	return err
}

// SandboxAdmission is the view an admission decision gets while it holds a
// workspace's admission lock: the current bindings, the groups a decision
// resolves among, and the write that takes a slot. All run in the lock's own
// transaction, so an admission needs one connection, never two — and a group
// it ensures or promotes here rolls back with the transaction when the
// admission refuses, so the group that is counted is the group that is bound.
type SandboxAdmission interface {
	// Members returns the workspace's sandbox-to-group bindings and their leases.
	Members(ctx context.Context) (map[string]SandboxGroupMember, error)
	// EndedCreates returns the ids of the workspace's sandboxes a terminate
	// ended during their create while what that create makes is still to be
	// removed: those of CreatingSandboxes that have ended.
	EndedCreates(ctx context.Context) (map[string]bool, error)
	// EnsureDefault returns the workspace's default group, creating or
	// promoting it in this transaction (see EnsureDefaultSandboxGroup).
	EnsureDefault(ctx context.Context, concurrencyLimit int) (SandboxGroup, error)
	// Group returns one live group of the workspace, or ErrNotFound.
	Group(ctx context.Context, id string) (SandboxGroup, error)
	// Bind binds sandboxID to groupID (an existing binding keeps its group) and
	// reserves its slot until lease.
	Bind(ctx context.Context, sandboxID, groupID string, lease time.Time) error
}

// WithSandboxAdmission runs fn while holding the workspace's sandbox admission
// lock, a transaction-scoped Postgres advisory lock, and commits what fn bound
// when it returns nil. Counting active sandboxes and taking a slot are one
// critical section per workspace, across bex-api replicas, so parallel creates
// and resumes cannot all see room for one more. The lock is per workspace, not
// per group, because the workspace-wide cap spans groups.
func (s *PGStore) WithSandboxAdmission(ctx context.Context, workspaceID string, fn func(SandboxAdmission) error) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// A waiter holds a pooled connection, so the wait is bounded: a burst of
		// creates for one workspace must not starve the pool for everyone else.
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL lock_timeout = %d`, sandboxAdmissionLockTimeout.Milliseconds())); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "sandbox-admission:"+workspaceID); err != nil {
			return err
		}
		return fn(admissionTx{tx: tx, workspaceID: workspaceID})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "55P03" { // lock_not_available
		return ErrSandboxAdmissionBusy
	}
	return err
}

// sandboxAdmissionLockTimeout is how long an admission waits for its workspace's
// lock. The holder's longest step is the OpenSandbox list (bounded at 10 s by the
// caller), so a healthy workspace never waits near this.
var sandboxAdmissionLockTimeout = 15 * time.Second

type admissionTx struct {
	tx          pgx.Tx
	workspaceID string
}

func (a admissionTx) Members(ctx context.Context) (map[string]SandboxGroupMember, error) {
	return sandboxGroupMembers(ctx, a.tx, a.workspaceID)
}

func (a admissionTx) EndedCreates(ctx context.Context) (map[string]bool, error) {
	rows, err := a.tx.Query(ctx, `
		SELECT sandbox_id FROM sandbox_records
		WHERE workspace_id = $1 AND creating_until IS NOT NULL AND terminated_at IS NOT NULL`, a.workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (a admissionTx) EnsureDefault(ctx context.Context, concurrencyLimit int) (SandboxGroup, error) {
	// The sandbox-groups lock is taken here, inside the admission
	// transaction, after the caller's live list read: no other admission
	// waits on it, and group creates never wait across that read.
	if err := lockSandboxGroups(ctx, a.tx, a.workspaceID); err != nil {
		return SandboxGroup{}, err
	}
	return ensureDefaultSandboxGroup(ctx, a.tx, a.workspaceID, concurrencyLimit)
}

func (a admissionTx) Group(ctx context.Context, id string) (SandboxGroup, error) {
	g, err := scanSandboxGroup(a.tx.QueryRow(ctx,
		`SELECT `+sandboxGroupColumns+` FROM sandbox_groups WHERE workspace_id = $1 AND id = $2 AND deleting_at IS NULL`, a.workspaceID, id))
	if err != nil {
		return SandboxGroup{}, classify("sandbox group", err)
	}
	return g, nil
}

func (a admissionTx) Bind(ctx context.Context, sandboxID, groupID string, lease time.Time) error {
	// FOR SHARE waits for a delete mark (FOR UPDATE) in flight, so a sandbox is
	// never bound to a group whose delete has started (w2/m359): it is refused
	// as not found instead, and survives no teardown.
	// The group checked is the one the binding will name: an existing
	// binding's own (a re-bind only renews the lease), else groupID.
	var live bool
	if err := a.tx.QueryRow(ctx, `SELECT true FROM sandbox_groups g
		WHERE g.workspace_id = $2 AND g.deleting_at IS NULL
		  AND g.id = COALESCE((SELECT group_id FROM sandbox_group_members WHERE workspace_id = $2 AND sandbox_id = $3), $1)
		FOR SHARE OF g`, groupID, a.workspaceID, sandboxID).Scan(&live); err != nil {
		return fmt.Errorf("bind sandbox to group: %w", classify("sandbox group", err))
	}
	_, err := a.tx.Exec(ctx, `
		INSERT INTO sandbox_group_members (workspace_id, sandbox_id, group_id, lease_until) VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id, sandbox_id) DO UPDATE SET lease_until = EXCLUDED.lease_until`,
		a.workspaceID, sandboxID, groupID, lease)
	if err != nil {
		return fmt.Errorf("bind sandbox to group: %w", classify("sandbox group member", err))
	}
	return nil
}
