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
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Project is a row of `projects` — a named grouping of services within a
// workspace. Services opt-in to a project by having project_id set in `apps`.
type Project struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (s *PGStore) CreateProject(ctx context.Context, tenantID, name string) (Project, error) {
	return createProject(ctx, s.Pool, tenantID, name)
}

func (s *PGStore) GetProject(ctx context.Context, id string) (Project, error) {
	var p Project
	if !textBindable(id) {
		return Project{}, classify("project", pgx.ErrNoRows)
	}
	err := s.Pool.QueryRow(ctx,
		`SELECT id, tenant_id, name, created_at, updated_at FROM projects WHERE id = $1`, id,
	).Scan(&p.ID, &p.TenantID, &p.Name, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return Project{}, classify("project", err)
	}
	return p, nil
}

func (s *PGStore) ListProjects(ctx context.Context, tenantID string) ([]Project, error) {
	return listProjects(ctx, s.Pool, tenantID)
}

func (s *PGStore) RenameProject(ctx context.Context, id, name string) error {
	tag, err := s.Pool.Exec(ctx,
		`UPDATE projects SET name = $2, updated_at = now() WHERE id = $1`,
		id, name)
	if err != nil {
		return classify("project", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project: %w", ErrNotFound)
	}
	return nil
}

// ErrProjectHasBuildSources refuses deleting a project while a build source
// carrier still scopes to it (apps.scope_project_id, w31/309), so PostgreSQL's
// ON DELETE SET NULL FK can never silently promote a project-scoped build
// source to workspace-wide scope (ADR097).
var ErrProjectHasBuildSources = fmt.Errorf("%w: the project still has scoped build sources", ErrConflict)

// DeleteProject deletes the project and, by the cascade, its environments. A
// project one of whose environments holds the workspace's default sandbox
// group is ErrContainsDefaultSandboxGroup (w22/030): its environments are
// locked first, so the group cannot be moved into one of them meanwhile. A
// project that still scopes a build source is ErrProjectHasBuildSources
// (w31/309). The project row is locked before them, the order DeleteEnvironment
// takes.
func (s *PGStore) DeleteProject(ctx context.Context, id string) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM projects WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM environments WHERE project_id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		if err := refuseDefaultSandboxGroup(ctx, tx, `SELECT EXISTS (SELECT 1 FROM sandbox_groups g
			JOIN environments e ON e.id = g.environment_id WHERE g.is_default AND e.project_id = $1)`, id); err != nil {
			return err
		}
		var hasBuildSources bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM apps WHERE scope_project_id = $1 AND type = '`+TypeBuildSource+`')`, id,
		).Scan(&hasBuildSources); err != nil {
			return err
		}
		if hasBuildSources {
			return ErrProjectHasBuildSources
		}
		tag, err := tx.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("project: %w", ErrNotFound)
		}
		return nil
	})
	if err != nil {
		return classify("project", err)
	}
	return nil
}

// servicePlacement is one apps row's placement snapshot inside the
// SetServices transactions: identity plus nullable project/environment ids.
type servicePlacement struct {
	id            string
	name          string
	projectID     *string
	environmentID *string
}

type placementQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func queryServicePlacements(ctx context.Context, q placementQuerier, query string, args ...any) ([]servicePlacement, error) {
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []servicePlacement
	for rows.Next() {
		var p servicePlacement
		if err := rows.Scan(&p.id, &p.name, &p.projectID, &p.environmentID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// checkAllServicesMatched verifies that every caller-supplied service id or
// legacy name resolved to a non-build-source apps row in tenantID (w31/039).
// Failing before mutate runs leaves existing project/environment members
// untouched and avoids reflecting untrusted IDs verbatim (w31/482).
func checkAllServicesMatched(before []servicePlacement, serviceIDs []string, tenantID string) error {
	if len(serviceIDs) == 0 {
		return nil
	}
	matched := make(map[string]bool, len(before)*2)
	for _, p := range before {
		matched[p.id] = true
		matched[p.name] = true
	}
	for i, sid := range serviceIDs {
		if !matched[sid] {
			return &core.WorkspaceMemberError{List: "serviceIds", Index: i, ID: sid, WorkspaceID: tenantID}
		}
	}
	return nil
}

// placementChanges diffs the candidate rows' before/after snapshots (matched
// by row id) down to the subset whose placement pair actually changed. A row
// absent from after (deleted mid-transaction) has no truthful after state and
// is dropped rather than guessed.
func placementChanges(before, after []servicePlacement) []core.ServicePlacementChange {
	afterByID := make(map[string]servicePlacement, len(after))
	for _, a := range after {
		afterByID[a.id] = a
	}
	var changes []core.ServicePlacementChange
	for _, b := range before {
		a, ok := afterByID[b.id]
		if !ok || (equalStringPtrs(b.projectID, a.projectID) && equalStringPtrs(b.environmentID, a.environmentID)) {
			continue
		}
		changes = append(changes, core.ServicePlacementChange{
			ServiceID:   b.id,
			ServiceName: b.name,
			ServiceMove: core.ServiceMove{
				ProjectFrom:     b.projectID,
				ProjectTo:       a.projectID,
				EnvironmentFrom: b.environmentID,
				EnvironmentTo:   a.environmentID,
			},
		})
	}
	return changes
}

// placementDiffAround brackets one funnel's membership UPDATEs (mutate) with
// the candidate placement snapshots that turn them into a per-service diff
// (w6/m134). The candidate set — current members of the pivot grouping plus
// every row the caller named — is the correctness-critical predicate, so it
// lives once here for both funnels. pivotColumn is a compile-time literal
// ("project_id" / "environment_id"), never caller input.
//
// The candidates are locked FOR UPDATE (in name order, so two funnels never
// deadlock each other) and mutate must touch only the locked ids it is given:
// the diff is then exactly what commits, with no concurrent move able to stale
// a source or slip in a row the diff misses. exit, when set, vets the
// environments the diff leaves before commit; a refusal rolls it all back
// (w4/m232). So does a service the diff takes out of an environment whose env
// group links it (w1/191).
// queryCandidatePlacements fetches the candidate apps rows (current members of
// pivotColumn=pivotID plus any row named by id or legacy name in serviceIDs),
// always excluding build-source carriers (ADR097).
func queryCandidatePlacements(ctx context.Context, q placementQuerier, pivotColumn, pivotID, tenantID string, serviceIDs []string, forUpdate bool) ([]servicePlacement, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE"
	}
	return queryServicePlacements(ctx, q,
		`SELECT id, name, project_id, environment_id FROM apps
		 WHERE tenant_id = $1 AND (`+pivotColumn+` = $2 OR id = ANY($3) OR name = ANY($3))
		   AND type <> '`+TypeBuildSource+`'
		 ORDER BY name`+lock,
		tenantID, pivotID, serviceIDs)
}

func verifyPlacementChanges(ctx context.Context, q rowQuerier, changes []core.ServicePlacementChange, exit core.EnvironmentExitGuard) error {
	if exit != nil {
		if err := exit(core.LeftEnvironments(changes)...); err != nil {
			return err
		}
	}
	return refuseLinkedEnvGroupExits(ctx, q, changes)
}

func placementDiffAround(ctx context.Context, tx pgx.Tx, pivotColumn, pivotID, tenantID string, serviceIDs []string, requireAllMatched bool, mutate func(locked []string) error, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	before, err := queryCandidatePlacements(ctx, tx, pivotColumn, pivotID, tenantID, serviceIDs, true)
	if err != nil {
		return nil, err
	}
	if requireAllMatched {
		if err := checkAllServicesMatched(before, serviceIDs, tenantID); err != nil {
			return nil, err
		}
	}
	locked := make([]string, len(before))
	for i, p := range before {
		locked[i] = p.id
	}
	if err := mutate(locked); err != nil {
		return nil, err
	}
	if len(before) == 0 {
		return nil, nil
	}
	after, err := queryServicePlacements(ctx, tx,
		`SELECT id, name, project_id, environment_id FROM apps WHERE id = ANY($1)`, locked)
	if err != nil {
		return nil, err
	}
	changes := placementChanges(before, after)
	if err := verifyPlacementChanges(ctx, tx, changes, exit); err != nil {
		return nil, err
	}
	return changes, nil
}

// refuseLinkedEnvGroupExits refuses a placement diff that takes a service out
// of an environment while an env group scoped to that environment links it, as
// Render's server refuses it (w1/191): the group stays behind, so the moved
// service would run another environment's configuration. A workspace group
// links any service, so it never holds one. A link names the service's srv- id,
// or its name for a link older than stable ids.
func refuseLinkedEnvGroupExits(ctx context.Context, q rowQuerier, changes []core.ServicePlacementChange) error {
	var ids, names, environments []string
	for _, c := range changes {
		if c.EnvironmentFrom == nil || *c.EnvironmentFrom == "" || equalStringPtrs(c.EnvironmentFrom, c.EnvironmentTo) {
			continue
		}
		ids = append(ids, c.ServiceID)
		names = append(names, c.ServiceName)
		environments = append(environments, *c.EnvironmentFrom)
	}
	if len(ids) == 0 {
		return nil
	}
	var services, groups []string
	err := q.QueryRow(ctx,
		`SELECT COALESCE(array_agg(DISTINCT c.id ORDER BY c.id), '{}'), COALESCE(array_agg(DISTINCT g.id ORDER BY g.id), '{}')
		 FROM unnest($1::text[], $2::text[], $3::text[]) AS c(id, name, environment_id)
		 JOIN env_groups g ON g.environment_id = c.environment_id
		  AND (c.id = ANY(g.service_links) OR c.name = ANY(g.service_links))`,
		ids, names, environments).Scan(&services, &groups)
	if err != nil || len(services) == 0 {
		return err
	}
	return core.NewServiceMoveLinkedEnvGroupsError(services, groups)
}

// PreflightProjectServices runs SetProjectServices' deterministic membership,
// project-environment, exit-guard, and linked-env-group checks read-only before
// any multi-field patch begins mutating (w31/086, w31/303).
func (s *PGStore) PreflightProjectServices(ctx context.Context, projectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) error {
	if serviceIDs == nil {
		serviceIDs = []string{}
	}
	before, err := queryCandidatePlacements(ctx, s.Pool, "project_id", projectID, tenantID, serviceIDs, false)
	if err != nil {
		return err
	}
	if err := checkAllServicesMatched(before, serviceIDs, tenantID); err != nil {
		return err
	}
	envRows, err := s.Pool.Query(ctx, `SELECT id FROM environments WHERE project_id = $1`, projectID)
	if err != nil {
		return err
	}
	defer envRows.Close()
	projectEnvs := map[string]bool{}
	for envRows.Next() {
		var eid string
		if err := envRows.Scan(&eid); err != nil {
			return err
		}
		projectEnvs[eid] = true
	}
	if err := envRows.Err(); err != nil {
		return err
	}
	want := make(map[string]bool, len(serviceIDs))
	for _, sid := range serviceIDs {
		want[sid] = true
	}
	var outside []string
	after := make([]servicePlacement, len(before))
	for i, b := range before {
		a := b
		named := want[b.id] || want[b.name]
		if named {
			inProjectEnv := b.environmentID != nil && projectEnvs[*b.environmentID]
			alreadyProjectOnly := b.projectID != nil && *b.projectID == projectID && b.environmentID == nil
			if !inProjectEnv && !alreadyProjectOnly {
				outside = append(outside, b.id)
			}
			pid := projectID
			a.projectID = &pid
			if !inProjectEnv {
				a.environmentID = nil
			}
		} else if b.projectID != nil && *b.projectID == projectID {
			a.projectID = nil
			a.environmentID = nil
		}
		after[i] = a
	}
	if len(outside) > 0 {
		slices.Sort(outside)
		return &ProjectMemberNeedsEnvironmentError{IDs: outside}
	}
	return verifyPlacementChanges(ctx, s.Pool, placementChanges(before, after), exit)
}

// SetProjectServices replaces the full list of services in a project
// (within tenantID): clears any apps currently assigned to it, then assigns
// only the identified apps. Public srv- ids are canonical; names remain
// accepted for backward compatibility with clients from before stable service
// ids shipped. Also NULLs environment_id in the same transaction on departing
// rows (w4/m32) and on named rows whose environment belongs to another project
// (w4/m187) — a service must never keep an environment outside its project
// (and the App CR's frozen spec.environmentIPAllowList that implies):
// ListEnvironmentServices filters on project_id too, so such a row silently
// drops out of every environment fan-out while its k8s-projected rules stay
// stuck. Retained members keep a compatible environment. A named service in
// none of the project's environments is refused with
// *ProjectMemberNeedsEnvironmentError before any row changes, unless it is
// already the project's with no environment: on Render a resource joins a
// project only through one of its environments (w1/m764). Returns the
// per-service placement diff (w6/m134): the service layer records move events
// from it and derives the environment-layer clear list (rows whose environment
// this transaction NULLed are exactly the changes with EnvironmentFrom set and
// EnvironmentTo nil, since nothing here ever sets environment_id). Every
// requested id/name must resolve to a non-build-source service in tenantID;
// any unknown, carrier, or foreign-workspace entry aborts the transaction
// before any UPDATE with core.ErrForbidden (w31/039).
func (s *PGStore) SetProjectServices(ctx context.Context, projectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	if serviceIDs == nil {
		serviceIDs = []string{}
	}
	var changes []core.ServicePlacementChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		changes, err = placementDiffAround(ctx, tx, "project_id", projectID, tenantID, serviceIDs, true, func(locked []string) error {
			if err := refuseServicesOutsideProjectEnvironments(ctx, tx, projectID, serviceIDs, locked); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`UPDATE apps SET project_id = NULL, environment_id = NULL, updated_at = now()
				 WHERE project_id = $1 AND tenant_id = $2 AND NOT (id = ANY($3) OR name = ANY($3)) AND id = ANY($4)`,
				projectID, tenantID, serviceIDs, locked); err != nil {
				return err
			}
			// Every named row lands in the project, keeping its environment only
			// when that environment belongs to this project (w4/m187): an
			// incoming A/Stage row becomes (B, NULL), never (B, Stage), and a
			// retained member keeps its compatible environment. Rows already in
			// the wanted state are not rewritten, so a replay is a true no-op.
			if len(serviceIDs) > 0 {
				if _, err := tx.Exec(ctx,
					`UPDATE apps SET project_id = $1,
					        environment_id = CASE WHEN environment_id IN (SELECT id FROM environments WHERE project_id = $1)
					                              THEN environment_id END,
					        updated_at = now()
					 WHERE (id = ANY($2) OR name = ANY($2)) AND tenant_id = $3 AND id = ANY($4)
					   AND (project_id IS DISTINCT FROM $1 OR environment_id NOT IN (SELECT id FROM environments WHERE project_id = $1))`,
					projectID, serviceIDs, tenantID, locked); err != nil {
					return err
				}
			}
			return nil
		}, exit)
		if err != nil {
			return err
		}
		if len(changes) > 0 {
			// Membership changes are project modifications: advance the project
			// row's updated_at (apps.updated_at alone is not project.updatedAt).
			tag, err := tx.Exec(ctx, `UPDATE projects SET updated_at = now() WHERE id = $1`, projectID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return fmt.Errorf("project: %w", ErrNotFound)
			}
			return nil
		}
		// A no-op replacement still reports ErrNotFound for a missing project
		// without advancing updated_at (w31/137).
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE id = $1)`, projectID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("project: %w", ErrNotFound)
		}
		return nil
	})
	return changes, err
}

// ProjectMemberNeedsEnvironmentError refuses a project membership write that
// names a resource in none of the project's environments (w1/m764). IDs are
// the refused resources' public ids, in order.
type ProjectMemberNeedsEnvironmentError struct{ IDs []string }

func (e *ProjectMemberNeedsEnvironmentError) Error() string {
	return fmt.Sprintf("project membership: %s in none of the project's environments", strings.Join(e.IDs, ", "))
}

// refuseServicesOutsideProjectEnvironments is SetProjectServices' refusal,
// read from the rows the write holds locked, so no concurrent move can slip a
// service past it: a named service must be in one of projectID's
// environments, or already the project's with no environment.
func refuseServicesOutsideProjectEnvironments(ctx context.Context, tx pgx.Tx, projectID string, serviceIDs, locked []string) error {
	if len(serviceIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx,
		`SELECT a.id FROM apps a
		 WHERE a.id = ANY($1) AND (a.id = ANY($2) OR a.name = ANY($2))
		   AND NOT EXISTS (SELECT 1 FROM environments e WHERE e.id = a.environment_id AND e.project_id = $3)
		   AND NOT (a.project_id IS NOT DISTINCT FROM $3 AND a.environment_id IS NULL)
		 ORDER BY a.id`,
		locked, serviceIDs, projectID)
	if err != nil {
		return err
	}
	refused, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if len(refused) > 0 {
		return &ProjectMemberNeedsEnvironmentError{IDs: refused}
	}
	return nil
}

// TouchProject advances projects.updated_at. Link verbs that only re-label
// Database/KeyValue CRs still count as a project modification for Render's
// project.updatedAt (w4/m109).
func (s *PGStore) TouchProject(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE projects SET updated_at = now() WHERE id = $1`, id)
	if err != nil {
		return classify("project", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project: %w", ErrNotFound)
	}
	return nil
}

// ListServicesForProjects returns the public ids of the services in each of
// projectIDs, keyed by project id and ordered by name, in one query for the
// whole page (w5/155). A project with no services has no key.
func (s *PGStore) ListServicesForProjects(ctx context.Context, projectIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT project_id, id FROM apps WHERE project_id = ANY($1) ORDER BY name`, projectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var projectID, serviceID string
		if err := rows.Scan(&projectID, &serviceID); err != nil {
			return nil, err
		}
		out[projectID] = append(out[projectID], serviceID)
	}
	return out, rows.Err()
}

// ListBuildSourcesForProject returns the public ids (bds-...) of every build
// source carrier scoped to projectID (apps.scope_project_id), ordered by name
// (w31/309).
func (s *PGStore) ListBuildSourcesForProject(ctx context.Context, projectID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id FROM apps WHERE scope_project_id = $1 AND type = '`+TypeBuildSource+`' ORDER BY name`,
		projectID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
