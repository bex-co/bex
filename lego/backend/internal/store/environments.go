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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Environment is a row of `environments` — a named subset of a Project's
// services (e.g. staging/production). Services opt-in by having
// environment_id set in `apps`, the same shape Project's project_id uses.
//
// ProtectedStatus/NetworkIsolationEnabled/IPAllowList (0023, w6/m19) are
// Render's protected-environment ACLs: ProtectedStatus is "protected" or
// "unprotected" (never empty — the column CHECK + DEFAULT enforce it);
// NetworkIsolationEnabled, when true, is what makes environments/service.go
// stamp core.LabelEnvironment onto member App CRs for the operator's
// environment-scoped NetworkPolicy; IPAllowList is fanned out onto member
// Database/KeyValue CRs' own Spec.IPAllowList (environments/acl.go). Since
// w4/m24 (0034) made ip_allow_list a jsonb array; w1/m56 (0053) normalized its
// remaining rows to required {cidrBlock, description} entries before the
// wire/store decoder became strict.
type Environment struct {
	ID                      string                  `json:"id"`
	ProjectID               string                  `json:"projectId"`
	TenantID                string                  `json:"tenantId"`
	Name                    string                  `json:"name"`
	CreatedAt               time.Time               `json:"createdAt"`
	UpdatedAt               time.Time               `json:"-"`
	ProtectedStatus         string                  `json:"protectedStatus"`
	NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled"`
	IPAllowList             []core.IPAllowListEntry `json:"ipAllowList"`
}

// ACLBearing reports whether e is protected, isolated or IP-restricted
// (core.EnvironmentACLBearing): a resource joining it would change who may
// change it or how it is reached. Whether e is an Admin's to change is
// AdminManaged's to say.
func (e Environment) ACLBearing() bool {
	return core.EnvironmentACLBearing(e.ProtectedStatus, e.NetworkIsolationEnabled, e.IPAllowList)
}

// AdminManaged reports whether e is its workspace Admins' to change
// (core.EnvironmentAdminManaged).
func (e Environment) AdminManaged() bool {
	return core.EnvironmentAdminManaged(e.ProtectedStatus)
}

// Access is e's access settings.
func (e Environment) Access() core.EnvironmentAccess {
	return core.EnvironmentAccess{ProtectedStatus: e.ProtectedStatus, NetworkIsolationEnabled: e.NetworkIsolationEnabled, IPAllowList: e.IPAllowList}
}

const environmentColumns = `id, project_id, tenant_id, name, created_at, updated_at, protected_status, network_isolation_enabled, ip_allow_list`

// queryEnvironments reads the Environments where, a condition on $1, holds, in
// the one order every environment read shares: creation, then id.
func queryEnvironments(ctx context.Context, q groupingQuerier, where string, arg any) ([]Environment, error) {
	rows, err := q.Query(ctx, `SELECT `+environmentColumns+` FROM environments WHERE `+where+` ORDER BY created_at, id`, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Environment, error) { return scanEnvironment(row) })
}

func scanEnvironment(row pgx.Row) (Environment, error) {
	var e Environment
	var allowList []byte
	err := row.Scan(&e.ID, &e.ProjectID, &e.TenantID, &e.Name, &e.CreatedAt, &e.UpdatedAt,
		&e.ProtectedStatus, &e.NetworkIsolationEnabled, &allowList)
	if err != nil {
		return Environment{}, classify("environment", err)
	}
	if len(allowList) > 0 {
		if err := json.Unmarshal(allowList, &e.IPAllowList); err != nil {
			return Environment{}, fmt.Errorf("environment: decoding ip_allow_list: %w", err)
		}
	}
	return e, nil
}

// CreateEnvironment inserts a new environment seeded with the allow-all
// inbound rule pair (w4/m28): empty means deny-all now, so a fresh
// environment must start explicitly open (Render's dashboard seeds
// 0.0.0.0/0 the same way). CreateWithACL's explicit list — including an
// explicit deny-all [] — overwrites the seed via SetEnvironmentACL.
func (s *PGStore) CreateEnvironment(ctx context.Context, projectID, tenantID, name string) (Environment, error) {
	return createEnvironment(ctx, s.Pool, projectID, tenantID, name)
}

func (s *PGStore) GetEnvironment(ctx context.Context, id string) (Environment, error) {
	if !textBindable(id) {
		return Environment{}, fmt.Errorf("environment: %w", ErrNotFound)
	}
	return scanEnvironment(s.Pool.QueryRow(ctx,
		`SELECT `+environmentColumns+` FROM environments WHERE id = $1`, ids.EnvironmentStorageID(id)))
}

func (s *PGStore) ListEnvironments(ctx context.Context, projectID string) ([]Environment, error) {
	return listEnvironments(ctx, s.Pool, projectID)
}

// ListEnvironmentsForProjects returns the Environments of every project in
// projectIDs in one query, each project's ordered as ListEnvironments orders
// it. A page of projects reads its environments together (w5/146).
func (s *PGStore) ListEnvironmentsForProjects(ctx context.Context, projectIDs []string) ([]Environment, error) {
	return queryEnvironments(ctx, s.Pool, "project_id = ANY($1)", projectIDs)
}

// ListWorkspaceEnvironments returns every Environment in one workspace. The
// workspace scope index needs this shape directly; making the store express it
// avoids issuing one ListEnvironments query per Project.
func (s *PGStore) ListWorkspaceEnvironments(ctx context.Context, tenantID string) ([]Environment, error) {
	return queryEnvironments(ctx, s.Pool, "tenant_id = $1", tenantID)
}

func (s *PGStore) RenameEnvironment(ctx context.Context, id, name string) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE environments SET name = $2, updated_at = now() WHERE id = $1`,
		id, name)
	if err != nil {
		return classify("environment", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("environment: %w", ErrNotFound)
	}
	return nil
}

// EnvironmentACLPatch names the access settings a write changes; a nil one keeps
// its stored value.
type EnvironmentACLPatch struct {
	ProtectedStatus         *string
	NetworkIsolationEnabled *bool
	IPAllowList             *[]core.IPAllowListEntry
	// Passed is the gate the caller passed for this change to the environment as
	// it read it. The write refuses with ErrEnvironmentRestricted when the
	// change asks for more on the row it finds. Nil asks nothing.
	Passed *core.EnvironmentGate
}

// ErrEnvironmentRestricted is a write whose change asks for more than
// EnvironmentACLPatch.Passed, because the environment's settings changed since
// the caller read it. Nothing was written.
var ErrEnvironmentRestricted = fmt.Errorf("%w: the environment's access settings changed since they were read", ErrConflict)

// Apply is e with the settings p names. An empty protected status, from before
// the column, reads as unprotected.
func (p EnvironmentACLPatch) Apply(e Environment) Environment {
	e.ProtectedStatus = cmp.Or(e.ProtectedStatus, core.ProtectedStatusUnprotected)
	if p.ProtectedStatus != nil {
		e.ProtectedStatus = *p.ProtectedStatus
	}
	if p.NetworkIsolationEnabled != nil {
		e.NetworkIsolationEnabled = *p.NetworkIsolationEnabled
	}
	if p.IPAllowList != nil {
		e.IPAllowList = *p.IPAllowList
	}
	return e
}

// Outgrown reports whether p's change of the settings found asks for more than
// the gate its caller passed. A write asks it under the environment's row lock,
// so that an Admin's protection or isolation that landed since the caller was
// judged holds against it.
func (p EnvironmentACLPatch) Outgrown(found Environment) bool {
	return p.Passed != nil && found.Access().ChangeGate(p.Apply(found).Access()) > *p.Passed
}

// UpdateEnvironmentACL writes the access settings patch names and no other, so
// two calls at once that each change one keep both (w34-routine/632). It
// returns the row as the write found it and as the write left it.
func (s *PGStore) UpdateEnvironmentACL(ctx context.Context, id string, patch EnvironmentACLPatch) (before, after Environment, err error) {
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		before, after, err = updateEnvironmentACL(ctx, tx, id, patch)
		return err
	})
	if err != nil {
		return Environment{}, Environment{}, err
	}
	return before, after, nil
}

// updateEnvironmentACL holds the row from its read to its write, so the settings
// patch leaves out are written back as they are.
func updateEnvironmentACL(ctx context.Context, tx pgx.Tx, id string, patch EnvironmentACLPatch) (before, after Environment, err error) {
	before, err = scanEnvironment(tx.QueryRow(ctx,
		`SELECT `+environmentColumns+` FROM environments WHERE id = $1 FOR NO KEY UPDATE`, id))
	if err != nil {
		return Environment{}, Environment{}, err
	}
	if patch.Outgrown(before) {
		return Environment{}, Environment{}, ErrEnvironmentRestricted
	}
	next := patch.Apply(before)
	after, err = setEnvironmentACL(ctx, tx, id, next.ProtectedStatus, next.NetworkIsolationEnabled, next.IPAllowList)
	return before, after, err
}

// SetEnvironmentACL replaces the full protected-environment ACL triple —
// full-replace, not a merge, matching every other "Set" verb in this store
// (SetEnvironmentServices, postgres.SetIPAllowList): the caller always
// supplies all three fields, never a partial patch.
func (s *PGStore) SetEnvironmentACL(ctx context.Context, id, protectedStatus string, networkIsolationEnabled bool, ipAllowList []core.IPAllowListEntry) error {
	_, err := setEnvironmentACL(ctx, s.Pool, id, protectedStatus, networkIsolationEnabled, ipAllowList)
	return err
}

func setEnvironmentACL(ctx context.Context, q groupingQuerier, id, protectedStatus string, networkIsolationEnabled bool, ipAllowList []core.IPAllowListEntry) (Environment, error) {
	if ipAllowList == nil {
		ipAllowList = []core.IPAllowListEntry{}
	}
	allowList, err := json.Marshal(ipAllowList)
	if err != nil {
		return Environment{}, fmt.Errorf("environment: encoding ip_allow_list: %w", err)
	}
	return scanEnvironment(q.QueryRow(ctx,
		`UPDATE environments SET protected_status = $2, network_isolation_enabled = $3, ip_allow_list = $4, updated_at = now() WHERE id = $1
		 RETURNING `+environmentColumns,
		id, protectedStatus, networkIsolationEnabled, storableJSON(allowList)))
}

// ErrLastEnvironment refuses deleting a project's only environment: Render's
// projects require at least one environment (w1/181).
var ErrLastEnvironment = fmt.Errorf("%w: the project contains only this environment", ErrConflict)

// ErrContainsDefaultSandboxGroup refuses deleting an environment, or a project,
// that contains the workspace's default sandbox group, as Render's server does
// (`default_sandbox_group_not_deletable`, w22/030).
var ErrContainsDefaultSandboxGroup = fmt.Errorf("%w: it contains the default sandbox group", ErrConflict)

// DeleteEnvironment deletes the environment, and takes a service still in it
// out of its project in the same transaction: on Render a resource belongs to
// a project only through one of its environments (w1/m764), and
// apps.environment_id's ON DELETE SET NULL alone would keep the project. It
// refuses the project's only environment with ErrLastEnvironment: the project
// row is locked first, so two deletes of its last two environments take turns
// and the second finds only its own. The environment row is locked next, so a
// service or sandbox group a concurrent write places in it waits for the
// delete and is then refused by its foreign key. An environment holding the
// workspace's default sandbox group is ErrContainsDefaultSandboxGroup.
func (s *PGStore) DeleteEnvironment(ctx context.Context, id string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var projectID string
		if err := tx.QueryRow(ctx, `SELECT project_id FROM environments WHERE id = $1`, id).Scan(&projectID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("environment: %w", ErrNotFound)
			}
			return err
		}
		// NO KEY UPDATE: a concurrent environment create's foreign-key check
		// on the project does not wait for it.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM projects WHERE id = $1 FOR NO KEY UPDATE`, projectID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM environments WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		var others int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM environments WHERE project_id = $1 AND id <> $2`, projectID, id).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return ErrLastEnvironment
		}
		if err := refuseDefaultSandboxGroup(ctx, tx,
			`SELECT EXISTS (SELECT 1 FROM sandbox_groups WHERE is_default AND environment_id = $1)`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE apps SET environment_id = NULL, project_id = NULL, updated_at = now() WHERE environment_id = $1`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM environments WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("environment: %w", ErrNotFound)
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrNotFound) {
		return classify("environment", err)
	}
	return err
}

// refuseDefaultSandboxGroup is ErrContainsDefaultSandboxGroup when exists, a
// query answering whether the default sandbox group is in the environments
// being deleted, is true. Those environments are locked already, so the group
// cannot be moved into one of them meanwhile.
func refuseDefaultSandboxGroup(ctx context.Context, tx pgx.Tx, exists string, args ...any) error {
	var contains bool
	if err := tx.QueryRow(ctx, exists, args...).Scan(&contains); err != nil {
		return err
	}
	if contains {
		return ErrContainsDefaultSandboxGroup
	}
	return nil
}

// PreflightEnvironmentServices runs SetEnvironmentServices' or
// ChangeEnvironmentServices' deterministic workspace-membership, exit-guard,
// and linked-env-group checks read-only before any multi-kind or multi-field
// mutation begins (w31/360, w31/086, w31/303).
func (s *PGStore) PreflightEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, replace, add bool, exit core.EnvironmentExitGuard) error {
	if serviceIDs == nil {
		serviceIDs = []string{}
	}
	if !replace && len(serviceIDs) == 0 {
		return nil
	}
	before, err := queryCandidatePlacements(ctx, s.Pool, "environment_id", environmentID, tenantID, serviceIDs, false)
	if err != nil {
		return err
	}
	if replace || add {
		if err := checkAllServicesMatched(before, serviceIDs, tenantID); err != nil {
			return err
		}
	}
	want := make(map[string]bool, len(serviceIDs))
	for _, sid := range serviceIDs {
		want[sid] = true
	}
	after := make([]servicePlacement, len(before))
	for i, b := range before {
		a := b
		named := want[b.id] || want[b.name]
		switch {
		case replace:
			if named {
				eid, pid := environmentID, projectID
				a.environmentID, a.projectID = &eid, &pid
			} else if b.environmentID != nil && *b.environmentID == environmentID {
				a.environmentID, a.projectID = nil, nil
			}
		case add:
			if named {
				eid, pid := environmentID, projectID
				a.environmentID, a.projectID = &eid, &pid
			}
		default:
			if named && b.environmentID != nil && *b.environmentID == environmentID {
				a.environmentID, a.projectID = nil, nil
			}
		}
		after[i] = a
	}
	return verifyPlacementChanges(ctx, s.Pool, placementChanges(before, after), exit)
}

// SetEnvironmentServices replaces the full list of services in an environment
// (within tenantID): clears any apps currently assigned to it, then assigns
// only the identified apps — mirroring SetProjectServices exactly. Public
// srv- ids are canonical; names remain accepted for backward compatibility
// with clients from before stable service ids shipped. It ALSO stamps
// project_id to projectID on the assigned apps: Render's model treats "in an
// environment" as "in that project," so assigning to an environment is
// sufficient to join its project too (a caller doesn't need two calls). A
// service the new list drops leaves the project with the environment and is
// ungrouped, as ChangeEnvironmentServices' removal is: on Render a resource
// belongs to a project only through one of its environments (w1/m764).
// Every requested id/name must resolve to a non-build-source service in
// tenantID; any unknown, carrier, or foreign-workspace entry aborts the
// transaction before any UPDATE with core.ErrForbidden (w31/039).
// Returns the per-service placement diff (w6/m134) the service layer records
// move events from — empty for a no-op replacement.
func (s *PGStore) SetEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	if serviceIDs == nil {
		serviceIDs = []string{}
	}
	var changes []core.ServicePlacementChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		changes, err = placementDiffAround(ctx, tx, "environment_id", environmentID, tenantID, serviceIDs, true, func(locked []string) error {
			// The named members are cleared too and stamped back below, so only
			// the dropped ones end up out of the environment and the project.
			if _, err := tx.Exec(ctx,
				`UPDATE apps SET environment_id = NULL, project_id = NULL, updated_at = now()
				 WHERE environment_id = $1 AND tenant_id = $2 AND id = ANY($3)`,
				environmentID, tenantID, locked); err != nil {
				return err
			}
			if len(serviceIDs) == 0 {
				return nil
			}
			_, err := tx.Exec(ctx,
				`UPDATE apps SET environment_id = $1, project_id = $2, updated_at = now()
				 WHERE (id = ANY($3) OR name = ANY($3)) AND tenant_id = $4 AND id = ANY($5)`,
				environmentID, projectID, serviceIDs, tenantID, locked)
			return err
		}, exit)
		return err
	})
	return changes, err
}

// ChangeEnvironmentServices adds (add) or removes the identified services to or
// from an environment within tenantID, and writes no other row: a member the
// call does not name keeps its placement, including one a concurrent writer
// placed after the caller last read the membership. An added service joins
// projectID too, as SetEnvironmentServices stamps it; a removed one leaves its
// project with the environment and is ungrouped, as on Render, where a
// resource belongs to a project only through one of its environments (w4/714).
// On add, every id must resolve to a non-build-source service in tenantID
// (core.ErrForbidden otherwise, w31/039); removals of services outside the
// environment change nothing. Returns the per-service placement diff, which
// exit vets before commit as SetEnvironmentServices' does.
func (s *PGStore) ChangeEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, add bool, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	if len(serviceIDs) == 0 {
		return nil, nil
	}
	var changes []core.ServicePlacementChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		changes, err = placementDiffAround(ctx, tx, "environment_id", environmentID, tenantID, serviceIDs, add, func(locked []string) error {
			if add {
				_, err := tx.Exec(ctx,
					`UPDATE apps SET environment_id = $1, project_id = $2, updated_at = now()
					 WHERE (id = ANY($3) OR name = ANY($3)) AND tenant_id = $4 AND id = ANY($5)`,
					environmentID, projectID, serviceIDs, tenantID, locked)
				return err
			}
			_, err := tx.Exec(ctx,
				`UPDATE apps SET environment_id = NULL, project_id = NULL, updated_at = now()
				 WHERE environment_id = $1 AND (id = ANY($2) OR name = ANY($2)) AND tenant_id = $3 AND id = ANY($4)`,
				environmentID, serviceIDs, tenantID, locked)
			return err
		}, exit)
		return err
	})
	return changes, err
}

// ReturnEnvironmentServices moves the identified services that are still in
// fromEnvironmentID to toEnvironmentID and project toProjectID, within
// tenantID, and writes no other row: a service another writer moved since it
// reached fromEnvironmentID stays where that writer put it. An empty id is no
// environment or no project, on either side. It is how a failed membership
// change puts each service back where it was: in the environment an add took
// it from, in the project it had when an add placed it from no environment,
// or in the environment a removal took it out of. Returns the per-service
// placement diff, which exit vets before commit as ChangeEnvironmentServices'
// does.
func (s *PGStore) ReturnEnvironmentServices(ctx context.Context, fromEnvironmentID, toEnvironmentID, toProjectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	if len(serviceIDs) == 0 {
		return nil, nil
	}
	var changes []core.ServicePlacementChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		changes, err = placementDiffAround(ctx, tx, "environment_id", fromEnvironmentID, tenantID, serviceIDs, false, func(locked []string) error {
			_, err := tx.Exec(ctx,
				`UPDATE apps SET environment_id = NULLIF($1::text, ''), project_id = NULLIF($2::text, ''), updated_at = now()
				 WHERE environment_id IS NOT DISTINCT FROM NULLIF($3::text, '')
				   AND id = ANY($4) AND tenant_id = $5 AND id = ANY($6)`,
				toEnvironmentID, toProjectID, fromEnvironmentID, serviceIDs, tenantID, locked)
			return err
		}, exit)
		return err
	})
	return changes, err
}

// ListEnvironmentServices returns the public ids of all services currently in the
// environment. Filters on project_id too (not just environment_id): a
// service's project_id can drift out from under it via the independent
// setProjectServices verb (which knows nothing about environments), so this
// defends against surfacing a service that no longer belongs to the
// environment's own project.
func (s *PGStore) ListEnvironmentServices(ctx context.Context, environmentID, projectID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id FROM apps WHERE environment_id = $1 AND project_id = $2 ORDER BY name`, environmentID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// ServiceEnvironments is the environment each of the named services is in now,
// "" for none. A service that is gone is left out.
func (s *PGStore) ServiceEnvironments(ctx context.Context, serviceIDs []string) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, COALESCE(environment_id, '') FROM apps WHERE id = ANY($1)`, serviceIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(serviceIDs))
	var id, environmentID string
	_, err = pgx.ForEachRow(rows, []any{&id, &environmentID}, func() error {
		out[id] = environmentID
		return nil
	})
	return out, err
}

// ListWorkspaceEnvironmentServices batches the service-membership half of the
// workspace scope index. Joining environments preserves the same project-id
// consistency check as ListEnvironmentServices, so stale app rows are omitted.
func (s *PGStore) ListWorkspaceEnvironmentServices(ctx context.Context, tenantID string) (map[string][]string, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT a.environment_id, a.id
		FROM apps a
		JOIN environments e ON e.id = a.environment_id AND e.project_id = a.project_id
		WHERE a.tenant_id = $1
		ORDER BY a.environment_id, a.name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var environmentID, serviceID string
		if err := rows.Scan(&environmentID, &serviceID); err != nil {
			return nil, err
		}
		out[environmentID] = append(out[environmentID], serviceID)
	}
	return out, rows.Err()
}
