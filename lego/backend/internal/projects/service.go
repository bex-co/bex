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

// Package projects implements named project groupings for services within a
// workspace (w1/m31). A project is a workspace-scoped label; services opt-in by
// being assigned to one. Three surfaces: REST, GraphQL, MCP — all behind the
// same authorization gate as every other feature.
package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// ProjectStore is the narrow persistence contract the projects feature needs.
// *store.PGStore satisfies it structurally.
type ProjectStore interface {
	GetProject(ctx context.Context, id string) (store.Project, error)
	ListProjects(ctx context.Context, tenantID string) ([]store.Project, error)
	RenameProject(ctx context.Context, id, name string) error
	DeleteProject(ctx context.Context, id string) error
	// TouchProject advances projects.updated_at without renaming — used by the
	// Database/KeyValue link verbs, which re-label CRs rather than updating the
	// project row themselves (w4/m109).
	TouchProject(ctx context.Context, id string) error
	// SetProjectServices returns the per-service placement diff (w6/m134).
	// Service.SetServices records move events from it, and derives the w4/m32
	// environment-layer clear list: a change with EnvironmentFrom set and
	// EnvironmentTo nil is exactly a row whose environment_id the replacement
	// NULLed.
	SetProjectServices(ctx context.Context, projectID, tenantID string, serviceNames []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error)
	// ListServicesForProjects returns the service ids of every project asked
	// about, keyed by project id, in one query for the whole page (w5/155).
	ListServicesForProjects(ctx context.Context, projectIDs []string) (map[string][]string, error)
}

// DatabaseIndex is the narrow contract projects needs from managed Postgres to
// group Database CRs into a project (w1/m31 extension) — unlike services,
// Databases have no control-plane row, so membership is a label
// (core.LabelProject), read via ListPostgres and written via SetProjectID.
// *postgres.Service satisfies this structurally.
type DatabaseIndex interface {
	ListPostgres(ctx context.Context, ownerID string) ([]postgres.PostgresView, error)
	SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	RepairProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	ClearProjectID(ctx context.Context, name, expectedProjectID string) error
}

// KeyValueIndex is DatabaseIndex's KeyValue-CR counterpart. *keyvalue.Service
// satisfies this structurally.
type KeyValueIndex interface {
	ListKeyValues(ctx context.Context, ownerID string) ([]keyvalue.KeyValueView, error)
	SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	RepairProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	ClearProjectID(ctx context.Context, name, expectedProjectID string) error
}

// ServiceRegionIndex reads the Render region each of a workspace's services
// reads back (resourcemeta.ResourceRegion), keyed by service id, for a project
// or environment logs and metrics scope (w8/426). Services have no region in
// their control-plane row; it lives on the App. *apps.Service satisfies this
// structurally.
type ServiceRegionIndex interface {
	ServiceRegions(ctx context.Context, tenantID string) (map[string]string, error)
}

// EnvironmentIndex is the narrow contract projects needs from the
// environments feature so a service's project departure (SetServices) or a
// project's deletion (Delete) never leaves a member App/Database/KeyValue CR
// frozen with a stale environment inbound-IP layer (w4/m32). The store-row
// side already clears correctly on its own — FK ON DELETE SET NULL/CASCADE
// (SetServices' own environment_id NULL, DeleteProject's cascade) — but
// nothing else re-syncs an already-existing k8s CR after a raw store write,
// which is exactly what these two calls do. Optional: nil (environments
// unwired) => the clear is skipped, matching every other optional
// cross-feature index in this codebase. *environments.Service satisfies this
// structurally.
type EnvironmentIndex interface {
	// ClearServiceEnvironmentLayer clears the environment-projected fields on
	// every named App CR, independent of any specific environment row.
	ClearServiceEnvironmentLayer(ctx context.Context, serviceIDs []string) error
	// ClearMembersForProject clears the environment-projected layer from every
	// member of every environment under projectID — called BEFORE the project
	// row is deleted, while the environment rows this needs to enumerate still
	// exist. No separate tenantID: every store.Environment already carries its
	// own TenantID (denormalized from its project at creation, always correct).
	ClearMembersForProject(ctx context.Context, projectID string) error
}

// Service is the projects feature service. Store nil => ErrProjectsUnavailable.
// Databases/KeyValues/Environments nil => the corresponding functionality
// degrades (Databases/KeyValues: the *Ids field resolves empty and
// SetDatabases/SetKeyValues report ErrProjectsUnavailable; Environments: the
// w4/m32 member-clear fan-out is skipped) — Store is the only hard
// dependency (matching every other verb here).
type Service struct {
	*core.Base
	Store        ProjectStore
	Databases    DatabaseIndex
	KeyValues    KeyValueIndex
	Environments EnvironmentIndex
	// ServiceRegions stamps each service's region on a logs or metrics scope
	// (w8/426); nil reads every service as the default region.
	ServiceRegions ServiceRegionIndex
	// Services deletes the project's services when the project is deleted, as
	// Render does (w4/m264). nil keeps the former detach-only behavior.
	Services core.ServiceDeleter
	// BuildSourceDeleter deletes project-scoped build sources when the project
	// is deleted (w31/309). When nil, Services is checked for the same method.
	BuildSourceDeleter BuildSourceDeleter
	// PostgresDeleter and KeyValueDeleter delete the project's datastores with
	// it (w6/m290); nil unassigns them instead (test fakes).
	PostgresDeleter core.PostgresDeleter
	KeyValueDeleter core.KeyValueDeleter
	// ExitGuards authorizes taking resources out of the environments a write
	// leaves: each protected one needs a fresh can_manage (w4/m232). The
	// composition root wires environments.ExitGuards; nil (environments
	// unwired) has no environment to protect.
	ExitGuards core.ExitGuardLoader
	// Owners resolves workspace identity for the REST owner object — the same
	// resourcemeta.OwnerResolver apps/postgres/keyvalue already use (w4/m109).
	// Nil => owner is omitted (never an id-as-name placeholder).
	Owners resourcemeta.OwnerResolver
	// MaxGroupings is the workspace's durable grouping quota
	// (BEX_MAX_BLUEPRINT_GROUPINGS, default 1000) — the same abuse bound the
	// Blueprint apply loop enforces, applied to DIRECT project creates too
	// (codex-security round 12, finding 5: only the Blueprint path was gated,
	// so a workspace member could grow unbounded grouping rows — and the
	// un-paginated list-enrichment work they force — through plain
	// REST/GraphQL/MCP creates). 0 disables, matching the Blueprint path.
	MaxGroupings int
}

// groupingQuotaStore keeps the grouping counts and inserts in one
// transaction so simultaneous creates cannot race past the workspace quota.
type groupingQuotaStore interface {
	RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error
}

// ErrProjectsUnavailable is returned when the control-plane store is not wired
// (BEX_CP_DB_URI unset). Projects have no CR-only equivalent.
var ErrProjectsUnavailable = core.Unavailable("projects store not configured")

// projectEnvironmentLister is the optional store capability for reading
// projects' environments; *store.PGStore satisfies it. Kept out of the narrow
// ProjectStore contract so a store without environments still works.
type projectEnvironmentLister interface {
	ListEnvironmentsForProjects(ctx context.Context, projectIDs []string) ([]store.Environment, error)
}

// environmentIDsByProject returns the environment ids of each project in ps,
// read in one store query for the whole page (w5/146), or none when the store
// does not implement environment listing. It is a read-enrichment helper over
// ALREADY-authorized projects (List/Get gate the caller), not a standalone verb
// — kept in the service (w1/m53) so the store access lives in the domain layer
// instead of a REST fragment and any surface can reuse it.
func (s *Service) environmentIDsByProject(ctx context.Context, ps []ProjectView) (map[string][]string, error) {
	lister, ok := s.Store.(projectEnvironmentLister)
	if !ok || len(ps) == 0 {
		return nil, nil
	}
	projectIDs := make([]string, len(ps))
	for i, p := range ps {
		projectIDs[i] = p.ID
	}
	environments, err := lister.ListEnvironmentsForProjects(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(ps))
	for _, e := range environments {
		out[e.ProjectID] = append(out[e.ProjectID], ids.EnvironmentPublicID(e.ID))
	}
	return out, nil
}

// ProjectView is the API shape for a project — all three surfaces return this.
type ProjectView struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	OwnerID        string    `json:"ownerId"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	EnvironmentIDs []string  `json:"environmentIds"`
	ServiceIDs     []string  `json:"serviceIds"`
	DatabaseIDs    []string  `json:"databaseIds"`
	KeyValueIDs    []string  `json:"keyValueIds"`
}

// projectResource is the only thing this feature needs to know about a
// label-backed member CR: its id and the project it currently belongs to.
// Reducing PostgresView/KeyValueView to this pair is what lets one grouping and
// one membership-diff serve both kinds.
type projectResource struct {
	id            string
	projectID     string
	environmentID string
}

// resourceIndex is the shared shape of DatabaseIndex and KeyValueIndex — a CR
// kind whose project membership is the core.LabelProject label rather than a
// control-plane row (w1/m31 extension), so it is listed and re-labeled instead
// of joined. The adapters below embed the feature-typed index, which promotes
// SetProjectID; only the listing needs flattening.
type resourceIndex interface {
	// kind names the resource in a refusal: Postgres or Key Value.
	kind() string
	// argument is the list a membership write takes this kind's ids as, on
	// every surface.
	argument() string
	list(ctx context.Context, workspaceID string) ([]projectResource, error)
	SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	RepairProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	ClearProjectID(ctx context.Context, name, expectedProjectID string) error
}

type databaseResources struct{ DatabaseIndex }

func (databaseResources) kind() string     { return "Postgres" }
func (databaseResources) argument() string { return "databaseIds" }

func (d databaseResources) list(ctx context.Context, workspaceID string) ([]projectResource, error) {
	dbs, err := d.ListPostgres(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]projectResource, len(dbs))
	for i, db := range dbs {
		out[i] = projectResource{id: db.ID, projectID: db.ProjectID, environmentID: ids.EnvironmentStorageID(db.EnvironmentID)}
	}
	return out, nil
}

type keyValueResources struct{ KeyValueIndex }

func (keyValueResources) kind() string     { return "Key Value" }
func (keyValueResources) argument() string { return "keyValueIds" }

func (k keyValueResources) list(ctx context.Context, workspaceID string) ([]projectResource, error) {
	kvs, err := k.ListKeyValues(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]projectResource, len(kvs))
	for i, kv := range kvs {
		out[i] = projectResource{id: kv.ID, projectID: kv.ProjectID, environmentID: ids.EnvironmentStorageID(kv.EnvironmentID)}
	}
	return out, nil
}

// databases/keyValues adapt the optional feature indexes, returning a nil
// resourceIndex when that kind is unwired — read paths then resolve empty
// (rather than failing the whole view), write paths report
// ErrProjectsUnavailable, exactly as before.
func (s *Service) databases() resourceIndex {
	if s.Databases == nil {
		return nil
	}
	return databaseResources{s.Databases}
}

func (s *Service) keyValues() resourceIndex {
	if s.KeyValues == nil {
		return nil
	}
	return keyValueResources{s.KeyValues}
}

// idsByProject lists every resource idx knows about in workspaceID once and
// buckets the ids by the project each is currently labeled with. One listing
// serves EVERY project in the workspace, which is what lets List enrich N
// projects with a single call per resource kind instead of one per project.
// Unlabeled resources (empty projectID) belong to no project and are dropped.
func idsByProject(ctx context.Context, idx resourceIndex, workspaceID string) (map[string][]string, error) {
	if idx == nil {
		return nil, nil
	}
	rs, err := idx.list(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	byProject := map[string][]string{}
	for _, r := range rs {
		if r.projectID != "" {
			byProject[r.projectID] = append(byProject[r.projectID], r.id)
		}
	}
	return byProject, nil
}

// authorizedProject fetches the project named by id and authorizes the caller
// against the PROJECT'S OWN workspace, never the caller's default one — the
// resource-scoped rule core.Base.AuthorizeApp applies to Apps
// (../../docs/ADR012-auth.md). Every id-scoped verb here starts with it, so the
// fetch-then-gate order — and the forbidden-not-found distinction it produces
// for an id in another workspace — cannot drift between verbs.
func (s *Service) authorizedProject(ctx context.Context, relation, id string) (store.Project, error) {
	if s.Store == nil {
		return store.Project{}, s.unresolvedID(ctx, relation, ErrProjectsUnavailable)
	}
	p, err := s.Store.GetProject(ctx, id)
	if err != nil {
		return store.Project{}, s.unresolvedID(ctx, relation, store.MapError(err))
	}
	if err := s.AuthorizeOnOwner(ctx, relation, p.TenantID, "project"); err != nil {
		return store.Project{}, err
	}
	return p, nil
}

// unresolvedID is the answer to an id that resolved to no row, for lookupErr.
// With no row there is no owning workspace to authorize on, so a not-found (or
// a store that is not wired) authorizes relation on the workspace the caller
// acts in first, as authorizeDisk and AuthorizeApp do: a caller without it is
// refused, with a denied audit row. An allowed write records nothing, because
// it changes nothing. Any other lookup failure is returned as it is.
func (s *Service) unresolvedID(ctx context.Context, relation string, lookupErr error) error {
	if errors.Is(lookupErr, core.ErrNotFound) || errors.Is(lookupErr, ErrProjectsUnavailable) {
		if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), relation); err != nil {
			return err
		}
	}
	return lookupErr
}

// bareViews is ps as API views with empty membership — what every list surface
// filters and pages before it pays for any membership read (w5/155).
func bareViews(ps []store.Project) []ProjectView {
	out := make([]ProjectView, len(ps))
	for i, p := range ps {
		out[i] = toView(p)
	}
	return out
}

// withMembership fills in the environment, service, database, and key-value ids
// of vs — views of projects that all belong to workspaceID — with one
// environments read, one services read for all of vs, and one listing per
// resource kind.
func (s *Service) withMembership(ctx context.Context, workspaceID string, vs []ProjectView) ([]ProjectView, error) {
	if len(vs) == 0 {
		return []ProjectView{}, nil
	}
	eids, err := s.environmentIDsByProject(ctx, vs)
	if err != nil {
		return nil, err
	}
	dids, err := idsByProject(ctx, s.databases(), workspaceID)
	if err != nil {
		return nil, err
	}
	kids, err := idsByProject(ctx, s.keyValues(), workspaceID)
	if err != nil {
		return nil, err
	}
	projectIDs := make([]string, len(vs))
	for i, v := range vs {
		projectIDs[i] = v.ID
	}
	sids, err := s.Store.ListServicesForProjects(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	out := make([]ProjectView, len(vs))
	for i, v := range vs {
		v.EnvironmentIDs = orEmpty(eids[v.ID])
		v.ServiceIDs, v.DatabaseIDs, v.KeyValueIDs = orEmpty(sids[v.ID]), orEmpty(dids[v.ID]), orEmpty(kids[v.ID])
		out[i] = v
	}
	return out, nil
}

// orEmpty keeps an absent membership list rendering [] rather than null.
func orEmpty(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// view is the API view of the single project p, membership included — the shared tail of every verb that
// returns one project, so a mutating verb always reports the same freshly read
// membership a plain Get would.
func (s *Service) view(ctx context.Context, p store.Project) (ProjectView, error) {
	vs, err := s.withMembership(ctx, p.TenantID, bareViews([]store.Project{p}))
	if err != nil {
		return ProjectView{}, err
	}
	return vs[0], nil
}

// AuditVerbList is the audit verb of a project list on every surface: the REST
// list reaches listBare from a closure, whose name would be the verb recorded.
const AuditVerbList = "projects.List"

// listBare authorizes the caller to view workspaceID and returns the resolved
// workspace id with its projects as bare views (no membership).
func (s *Service) listBare(ctx context.Context, workspaceID string) (string, []ProjectView, error) {
	workspaceID, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbList, core.RelCanView, workspaceID)
	if err != nil {
		return "", nil, err
	}
	if s.Store == nil {
		return "", nil, ErrProjectsUnavailable
	}
	ps, err := s.Store.ListProjects(ctx, workspaceID)
	if err != nil {
		return "", nil, err
	}
	return workspaceID, bareViews(ps), nil
}

// List returns the projects in a workspace that page keeps, each with its
// current resource lists. page selects from bare views (a nil page keeps them
// all), so membership is read for the returned page only, never for every
// project in the workspace (w5/155).
func (s *Service) List(ctx context.Context, workspaceID string, page func([]ProjectView) []ProjectView) ([]ProjectView, error) {
	workspaceID, err := s.authorizeProjectsList(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return s.listProjectsFetched(ctx, workspaceID, page)
}

// authorizeProjectsList is List's head: it authorizes can_view on the named
// workspace before any limit argument is judged, returning the resolved
// workspace the fetched tail reads. Adapters run it before judging the limit
// so an unauthorized caller reads the authz refusal, never the limit's 400.
// The verb is explicit so every path audits as projects.List, as the
// listBare call recorded.
func (s *Service) authorizeProjectsList(ctx context.Context, workspaceID string) (string, error) {
	return s.AuthorizeWorkspaceAs(ctx, AuditVerbList, core.RelCanView, workspaceID)
}

// listProjectsFetched reads the projects an already-authorized caller asked
// for: List for a caller the adapter already authorized
// (authorizeProjectsList), with the same bare-views-then-membership shape.
func (s *Service) listProjectsFetched(ctx context.Context, workspaceID string, page func([]ProjectView) []ProjectView) ([]ProjectView, error) {
	if s.Store == nil {
		return nil, ErrProjectsUnavailable
	}
	ps, err := s.Store.ListProjects(ctx, workspaceID)
	if err != nil {
		return nil, store.MapError(err)
	}
	vs := bareViews(ps)
	if page != nil {
		vs = page(vs)
	}
	return s.withMembership(ctx, workspaceID, vs)
}

// Get returns a single project by id.
func (s *Service) Get(ctx context.Context, id string) (ProjectView, error) {
	p, err := s.authorizedProject(ctx, core.RelCanView, id)
	if err != nil {
		return ProjectView{}, err
	}
	return s.view(ctx, p)
}

// EnvironmentInput describes an environment created atomically with a project.
type EnvironmentInput struct {
	Name                    string                  `json:"name"`
	ProtectedStatus         string                  `json:"protectedStatus"`
	NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled"`
	IPAllowList             []core.IPAllowListEntry `json:"ipAllowList"`
}

// gate is what creating e asks beyond the project's can_create (w31/449).
func (e EnvironmentInput) gate() core.EnvironmentGate {
	return core.EnvironmentCreateGate(core.EnvironmentAccess{
		ProtectedStatus: e.ProtectedStatus, NetworkIsolationEnabled: e.NetworkIsolationEnabled, IPAllowList: e.IPAllowList,
	})
}

// authorizeEnvironments asks in workspaceID what the most demanding of
// environments asks, as environments.Service.CreateWithACL asks it of one: an
// Admin to protect or isolate it, uncached, and the export-class credential for
// any access restriction, so that non-Admins and delegated third-party OAuth
// tokens (bex.write) fail closed with 403 (w31/449). Its inbound IP rules are a
// Developer's, as on Render (w6/m1175), and stating the defaults, as Render's
// Terraform provider does for every environment, asks nothing (w9/106).
func (s *Service) authorizeEnvironments(ctx context.Context, workspaceID string, environments []EnvironmentInput) error {
	gate := core.EnvironmentGateNone
	for _, e := range environments {
		gate = max(gate, e.gate())
	}
	if gate == core.EnvironmentGateNone {
		return nil
	}
	if gate == core.EnvironmentGateAdmin {
		if err := s.AuthorizeOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
			return err
		}
		if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
			return err
		}
	}
	return s.AuthorizeExportClass(ctx)
}

// authorizeCreateWithEnvironments is CreateWithEnvironments' head for the
// REST and MCP adapters, which must judge an argument (name/ownerId presence,
// environmentName) before calling the verb: it runs the verb's own checks in
// its own order (workspace can_create, then authorizeEnvironments) so an
// unauthorized caller reads the authz refusal, never a 400 naming the missing
// field. The deferred audit keeps an allowed head silent — the verb records the
// one row — while a denial is written at once under the verb's own name.
func (s *Service) authorizeCreateWithEnvironments(ctx context.Context, workspaceID string, environments []EnvironmentInput) error {
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), "projects.CreateWithEnvironments")
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanCreate, workspaceID)
	if err != nil {
		return err
	}
	return s.authorizeEnvironments(ctx, workspaceID, environments)
}

// CreateWithEnvironments creates the project and requested environments in one transaction.
func (s *Service) CreateWithEnvironments(ctx context.Context, workspaceID, name string, environments []EnvironmentInput) (ProjectView, error) {
	// One CreateProjectEvent, once the project exists: the per-environment
	// ACL checks and a create refused by validation, the quota or a name
	// conflict add no allowed row (w4/m321).
	v, workspaceID, err := s.createWithEnvironments(core.WithDeferredAllowedWriteAudit(ctx), workspaceID, name, environments)
	if err != nil {
		return ProjectView{}, err
	}
	s.RecordAllowedWrite(ctx, "projects.CreateWithEnvironments", core.RelCanCreate, workspaceID, core.ProjectTarget(v.ID), v.Name)
	// Then one CreateEnvironmentEvent per environment the project brought, as
	// Render's log accompanies a CreateProjectEvent (w37/m949), each recorded
	// as POST /v1/environments would record it. createWithEnvironments made
	// them in input order and trimmed each input's name in place.
	for i, id := range v.EnvironmentIDs {
		s.RecordAllowedWrite(ctx, "environments.Create", environments[i].gate().Relation(), workspaceID, core.EnvironmentTarget(id), environments[i].Name)
	}
	return v, nil
}

func (s *Service) createWithEnvironments(ctx context.Context, workspaceID, name string, environments []EnvironmentInput) (ProjectView, string, error) {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanCreate, workspaceID)
	if err != nil {
		return ProjectView{}, "", err
	}
	// Once, before input validation, so a refused caller never reads a 400.
	if err := s.authorizeEnvironments(ctx, workspaceID, environments); err != nil {
		return ProjectView{}, "", err
	}
	if s.Store == nil {
		return ProjectView{}, "", ErrProjectsUnavailable
	}
	if name, err = requiredName(name); err != nil {
		return ProjectView{}, "", err
	}
	if len(environments) == 0 {
		return ProjectView{}, "", fmt.Errorf("%w: invalid request body at /environments: a project must define at least one environment", core.ErrBadRequest)
	}
	// Pure validation first (authorization already ran above): every
	// environment's name, protectedStatus and allow-list syntax are judged
	// from the request alone, so an invalid create answers its own 400
	// naming the field on any plan — never masked by the capacity or
	// ACL plan gates a valid create meets below, as
	// environments.CreateWithACL already orders them.
	for i := range environments {
		e := &environments[i]
		label, err := core.TrimmedLabel(e.Name)
		if err != nil {
			return ProjectView{}, "", fmt.Errorf("invalid request body at /environments/%d/name: %w", i, err)
		}
		e.Name = label
		if e.Name == "" {
			return ProjectView{}, "", fmt.Errorf("%w: invalid request body at /environments/%d/name", core.ErrBadRequest, i)
		}
		if e.ProtectedStatus != "" || e.NetworkIsolationEnabled || e.IPAllowList != nil {
			if e.ProtectedStatus != "" && e.ProtectedStatus != core.ProtectedStatusProtected && e.ProtectedStatus != core.ProtectedStatusUnprotected {
				return ProjectView{}, "", fmt.Errorf("%w: invalid request body at /environments/%d/protectedStatus", core.ErrBadRequest, i)
			}
			if err := core.ValidateAllowList(e.IPAllowList); err != nil {
				return ProjectView{}, "", fmt.Errorf("%w: invalid request body at /environments/%d/ipAllowList", core.ErrBadRequest, i)
			}
		}
	}
	if err := s.RequireEnvironmentCapacity(ctx, workspaceID, len(environments)-1); err != nil {
		return ProjectView{}, "", fmt.Errorf("invalid request body at /environments: %w", err)
	}
	for i := range environments {
		e := &environments[i]
		if e.ProtectedStatus != "" || e.NetworkIsolationEnabled || e.IPAllowList != nil {
			if err := s.RequireEnvironmentProtection(ctx, workspaceID, e.ProtectedStatus == core.ProtectedStatusProtected, false); err != nil {
				return ProjectView{}, "", fmt.Errorf("invalid request body at /environments/%d/protectedStatus: %w", i, err)
			}
			if err := s.RequireNetworkIsolation(ctx, workspaceID, e.NetworkIsolationEnabled, false); err != nil {
				return ProjectView{}, "", fmt.Errorf("invalid request body at /environments/%d/networkIsolationEnabled: %w", i, err)
			}
			if e.IPAllowList != nil {
				if err := s.RequireInboundIPRules(ctx, workspaceID, e.IPAllowList, core.DefaultEnvironmentAllowList()); err != nil {
					return ProjectView{}, "", fmt.Errorf("invalid request body at /environments/%d/ipAllowList: %w", i, err)
				}
			}
		}
	}
	runner, ok := s.Store.(groupingQuotaStore)
	if !ok {
		return ProjectView{}, "", ErrProjectsUnavailable
	}
	var p store.Project
	var createdEnvIDs []string
	err = runner.RunGroupingTx(ctx, func(g store.GroupingStore) error {
		createdEnvIDs = nil
		projects, environmentCount, err := g.CountWorkspaceGroupings(ctx, workspaceID)
		if err != nil {
			return err
		}
		if s.MaxGroupings > 0 && projects >= s.MaxGroupings {
			return core.NewConflictError("BLUEPRINT_GROUPING_LIMIT",
				fmt.Sprintf("workspace already has the maximum number of projects (%d); remove unused projects or raise the limit", s.MaxGroupings),
				map[string]any{"ownerId": workspaceID, "limit": s.MaxGroupings})
		}
		if s.MaxGroupings > 0 && len(environments) > s.MaxGroupings-environmentCount {
			return core.NewConflictError("BLUEPRINT_GROUPING_LIMIT", "requested environments exceed the workspace environment limit",
				map[string]any{"ownerId": workspaceID, "limit": s.MaxGroupings})
		}
		p, err = g.CreateProject(ctx, workspaceID, name)
		if err != nil {
			return err
		}
		for _, input := range environments {
			e, err := g.CreateEnvironment(ctx, p.ID, workspaceID, input.Name)
			if err != nil {
				return envConflictOrMapError(err, input.Name)
			}
			createdEnvIDs = append(createdEnvIDs, ids.EnvironmentPublicID(e.ID))
			if input.ProtectedStatus == "" && !input.NetworkIsolationEnabled && input.IPAllowList == nil {
				continue
			}
			status := input.ProtectedStatus
			if status == "" {
				status = core.ProtectedStatusUnprotected
			}
			// No list keeps the seeded allow-all rules; a nil list would be stored
			// as deny-all.
			if err := g.SetEnvironmentACL(ctx, e.ID, status, input.NetworkIsolationEnabled, core.EnvironmentAllowListOrSeed(input.IPAllowList)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ProjectView{}, "", conflictOrMapError(err, name)
	}
	// An isolated environment's boundary must stand before its first
	// service lands, not one namespace resync later (w4/m342).
	if slices.ContainsFunc(environments, func(e EnvironmentInput) bool { return e.NetworkIsolationEnabled }) {
		if err := s.EnforceEnvironmentIsolation(ctx, workspaceID); err != nil {
			return ProjectView{}, "", err
		}
	}
	v := toView(p)
	v.EnvironmentIDs = orEmpty(createdEnvIDs)
	return v, workspaceID, nil
}

// envConflictOrMapError names the attempted inline environment name on a
// duplicate-name conflict inside the project-create transaction — the same
// message the POST /v1/environments verb gives (environments'
// conflictOrMapError), so a caller can tell which inline environment
// collided — and otherwise falls through to store.MapError (w4/372).
func envConflictOrMapError(err error, name string) error {
	if errors.Is(err, store.ErrConflict) {
		return core.NewConflictError("CONFLICT",
			fmt.Sprintf("an environment named %q already exists in this project", name), nil)
	}
	return store.MapError(err)
}

// conflictOrMapError names the attempted project name on a duplicate-name
// conflict — the store's own classify() has no name to put in "project:
// already exists" (w6/m49) — and otherwise falls through to store.MapError.
func conflictOrMapError(err error, name string) error {
	if errors.Is(err, store.ErrConflict) {
		return core.NewConflictError("CONFLICT",
			fmt.Sprintf("a project named %q already exists in this workspace", name), nil)
	}
	return store.MapError(err)
}

// authorizeRenameProject is Rename's head for the REST adapter, which
// must judge a blank name before calling the verb: it runs the verb's own
// authorizedProject check so an unauthorized caller reads the authz
// refusal, never the blank-name 400. The deferred audit keeps an allowed
// head silent — the verb records the one row — while a denial is written
// at once under the verb's own name.
func (s *Service) authorizeRenameProject(ctx context.Context, id string) error {
	ctx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), "projects.Rename")
	_, err := s.authorizedProject(ctx, core.RelCanCreate, id)
	return err
}

// Rename renames a project.
func (s *Service) Rename(ctx context.Context, id, name string) (ProjectView, error) {
	p, err := s.authorizedProject(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, id)
	if err != nil {
		return ProjectView{}, err
	}
	name, err = requiredName(name)
	if err != nil {
		return ProjectView{}, err
	}
	if p.Name == name {
		return s.view(ctx, p)
	}
	if err := s.Store.RenameProject(ctx, id, name); err != nil {
		// A rename onto a taken name answers like a create does (w4/155).
		return ProjectView{}, conflictOrMapError(err, name)
	}
	// Re-read so UpdatedAt reflects the store's now() stamp — the pre-rename
	// row still carries the old timestamp (w4/m109).
	p, err = s.Store.GetProject(ctx, id)
	if err != nil {
		return ProjectView{}, store.MapError(err)
	}
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, "projects.Rename", core.RelCanCreate, p.TenantID, core.ProjectTarget(p.ID), p.Name)
	}
	return s.view(ctx, p)
}

// Delete deletes the project's services, datastores, and non-default sandbox
// groups (Render: "Deleting a project deletes all of its associated
// environments and services", w4/m264, w6/m290, w22/044), clears inherited
// environment rules, then removes the project. The store cascade removes child
// environments; env groups are detached. A project whose environments hold the
// workspace's default sandbox group is refused before anything is deleted, as
// Render refuses it (w22/030).
func (s *Service) Delete(ctx context.Context, id string) error {
	p, err := s.authorizedProject(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, id)
	if err != nil {
		return err
	}
	environments, err := s.deleteProject(ctx, p, true)
	if err != nil {
		return err
	}
	s.recordProjectDeleted(ctx, "projects.Delete", p, environments)
	return nil
}

// recordProjectDeleted records a project delete that happened: one
// DeleteEnvironmentEvent per environment the store cascade removed, then the
// project's one DeleteProjectEvent (w4/m321), as Render's log accompanies a
// DeleteProjectEvent (w37/m949). Each environment row is the one
// environments.Delete records.
func (s *Service) recordProjectDeleted(ctx context.Context, verb string, p store.Project, environments []store.Environment) {
	for _, e := range environments {
		s.RecordAllowedWrite(ctx, "environments.Delete", core.RelCanCreate, p.TenantID, core.EnvironmentTarget(ids.EnvironmentPublicID(e.ID)), e.Name)
	}
	s.RecordAllowedWrite(ctx, verb, core.RelCanCreate, p.TenantID, core.ProjectTarget(p.ID), p.Name)
}

// BuildSourceDeleter deletes a project-scoped build source when its owning
// project is deleted (w31/309); *apps.Service satisfies this structurally.
type BuildSourceDeleter interface {
	DeleteBuildSource(ctx context.Context, id string) error
}

type projectBuildSourceLister interface {
	ListBuildSourcesForProject(ctx context.Context, projectID string) ([]string, error)
}

type buildSourceLinkLister interface {
	ListBuildSourceLinks(ctx context.Context, carrierID string) ([]store.App, error)
}

// projectEnvironmentDeleteAuthorizer is the optional capability on
// s.Environments (*environments.ProjectMemberClearer satisfies it) that checks
// what deleting every child environment asks, for a protected one the uncached
// RelCanManage gate, ahead of state refusals such as PROJECT_NOT_EMPTY (w31/493).
type projectEnvironmentDeleteAuthorizer interface {
	AuthorizeProjectEnvironmentDeletes(ctx context.Context, verb, projectID string) error
}

// projectSandboxGroupCascade is the optional capability on s.Environments
// (*environments.ProjectMemberClearer satisfies it) that enumerates and
// deletes non-default sandbox groups in a project's environments during a
// cascading project delete (w22/044).
type projectSandboxGroupCascade interface {
	ProjectSandboxGroups(ctx context.Context, projectID string) ([]string, error)
	ClearMembersAndDeleteSandboxGroupsForProject(ctx context.Context, projectID string) error
}

func (s *Service) authorizeProjectEnvironmentDeletes(ctx context.Context, verb, projectID string) error {
	if authz, ok := s.Environments.(projectEnvironmentDeleteAuthorizer); ok {
		return authz.AuthorizeProjectEnvironmentDeletes(ctx, verb, projectID)
	}
	return nil
}

func (s *Service) buildSourceDeleter() BuildSourceDeleter {
	if s.BuildSourceDeleter != nil {
		return s.BuildSourceDeleter
	}
	del, _ := s.Services.(BuildSourceDeleter)
	return del
}

func (s *Service) projectBuildSources(ctx context.Context, projectID string) ([]string, error) {
	lister, ok := s.Store.(projectBuildSourceLister)
	if !ok {
		return nil, nil
	}
	return lister.ListBuildSourcesForProject(ctx, projectID)
}

func (s *Service) projectMemberIDs(ctx context.Context, idx resourceIndex, p store.Project) ([]string, error) {
	if idx == nil {
		return nil, nil
	}
	members, err := idx.list(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, member := range members {
		if member.projectID == p.ID {
			ids = append(ids, member.id)
		}
	}
	return ids, nil
}

func (s *Service) preflightProjectBuildSourceDeletes(ctx context.Context, projectID string, buildSourceIDs, doomedServices []string) error {
	if s.buildSourceDeleter() == nil {
		return projectNotEmptyError(projectID,
			"the project still contains scoped build sources; delete them first, then delete the project")
	}
	linkLister, ok := s.Store.(buildSourceLinkLister)
	if !ok {
		return nil
	}
	doomedSet := make(map[string]bool, len(doomedServices))
	for _, id := range doomedServices {
		doomedSet[id] = true
	}
	for _, bdsID := range buildSourceIDs {
		links, err := linkLister.ListBuildSourceLinks(ctx, bdsID)
		if err != nil {
			return err
		}
		external := 0
		for _, a := range links {
			if !doomedSet[a.ID] {
				external++
			}
		}
		if external > 0 {
			return core.NewConflictError("BUILD_SOURCE_LINKED",
				fmt.Sprintf("build source %s is linked to %d service(s) outside this project; unlink them before deleting the project", bdsID, external),
				map[string]any{"buildSourceId": bdsID, "serviceCount": external})
		}
	}
	return nil
}

// deleteProject deletes p and returns the environments its store cascade
// removed, listed before anything is deleted.
func (s *Service) deleteProject(ctx context.Context, p store.Project, deleteServices bool) ([]store.Environment, error) {
	id := p.ID
	if deleteServices {
		if err := s.authorizeProjectEnvironmentDeletes(core.WithDeferredAllowedWriteAudit(ctx), "projects.Delete", p.ID); err != nil {
			return nil, err
		}
	}
	environments, err := s.projectEnvironments(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var doomed, doomedPostgres, doomedKeyValues, doomedBuildSources []string
	if deleteServices {
		if doomed, doomedPostgres, doomedKeyValues, doomedBuildSources, err = s.deleteProjectCascadeTargets(ctx, p); err != nil {
			return nil, err
		}
	}
	if s.Environments != nil {
		// Preflights what deleting every child environment asks, and the default
		// sandbox group, before the first write, so a refusal lands before any
		// service or sandbox group is deleted.
		if deleteServices {
			if cascade, ok := s.Environments.(projectSandboxGroupCascade); ok {
				if err := cascade.ClearMembersAndDeleteSandboxGroupsForProject(ctx, p.ID); err != nil {
					return nil, err
				}
			} else if err := s.Environments.ClearMembersForProject(core.WithDeferredAllowedWriteAudit(ctx), p.ID); err != nil {
				return nil, err
			}
		} else if err := s.Environments.ClearMembersForProject(core.WithDeferredAllowedWriteAudit(ctx), p.ID); err != nil {
			return nil, err
		}
	}
	// Each child's delete runs under a held-rows buffer of its own: a service,
	// datastore or build source deleted before a later failure keeps its row,
	// while the project delete's own row waits for the project (w37/m947).
	for _, svc := range doomed {
		if err := core.RunHeld(ctx, func(ctx context.Context) error { return s.Services.Delete(ctx, svc) }); err != nil && !errors.Is(err, core.ErrNotFound) {
			return nil, err
		}
	}
	if err := s.deleteProjectDatastores(ctx, p, deleteServices, doomedPostgres, doomedKeyValues); err != nil {
		return nil, err
	}
	if bdsDel := s.buildSourceDeleter(); len(doomedBuildSources) > 0 && bdsDel != nil {
		deleteBuildSource := core.HeldVerb(bdsDel.DeleteBuildSource)
		for _, bdsID := range doomedBuildSources {
			if err := deleteBuildSource(ctx, bdsID); err != nil && !errors.Is(err, core.ErrNotFound) {
				return nil, err
			}
		}
	}
	if err := s.Store.DeleteProject(ctx, id); err != nil {
		if errors.Is(err, store.ErrContainsDefaultSandboxGroup) {
			return nil, core.ContainsDefaultSandboxGroup("project", id)
		}
		if errors.Is(err, store.ErrProjectHasBuildSources) {
			return nil, projectNotEmptyError(id,
				"the project still contains scoped build sources; delete them first, then delete the project")
		}
		return nil, store.MapError(err)
	}
	// The cascade deletes the project's environments, and an isolated one's
	// boundary goes with it now rather than at the next resync (w4/m342).
	if slices.ContainsFunc(environments, func(e store.Environment) bool { return e.NetworkIsolationEnabled }) {
		if err := s.EnforceEnvironmentIsolation(ctx, p.TenantID); err != nil {
			return nil, err
		}
	}
	return environments, nil
}

// deleteProjectCascadeTargets lists the services, datastores and build
// sources a cascading delete of p removes, then refuses a key missing their
// write grants or a build source linked outside the project, before any write.
func (s *Service) deleteProjectCascadeTargets(ctx context.Context, p store.Project) (doomed, doomedPostgres, doomedKeyValues, doomedBuildSources []string, err error) {
	var doomedSandboxGroups []string
	if s.Services != nil {
		byProject, err := s.Store.ListServicesForProjects(ctx, []string{p.ID})
		if err != nil {
			return nil, nil, nil, nil, err
		}
		doomed = byProject[p.ID]
	}
	if doomedPostgres, err = s.projectMemberIDs(ctx, s.databases(), p); err != nil {
		return nil, nil, nil, nil, err
	}
	if doomedKeyValues, err = s.projectMemberIDs(ctx, s.keyValues(), p); err != nil {
		return nil, nil, nil, nil, err
	}
	if doomedBuildSources, err = s.projectBuildSources(ctx, p.ID); err != nil {
		return nil, nil, nil, nil, err
	}
	if cascade, ok := s.Environments.(projectSandboxGroupCascade); ok {
		if doomedSandboxGroups, err = cascade.ProjectSandboxGroups(ctx, p.ID); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	// Scoped API-key cascade preflight (w31/059, w22/044): require the
	// matching resource-family write grants before clearing memberships or
	// deleting any child resource.
	var needed []core.KeyAction
	if len(doomed) > 0 {
		needed = append(needed, core.KeyServicesManage)
	}
	if len(doomedPostgres) > 0 && s.PostgresDeleter != nil {
		needed = append(needed, core.KeyPostgresManage)
	}
	if len(doomedKeyValues) > 0 && s.KeyValueDeleter != nil {
		needed = append(needed, core.KeyKeyValueManage)
	}
	if len(doomedBuildSources) > 0 {
		needed = append(needed, core.KeyBuildSourcesManage)
	}
	if len(doomedSandboxGroups) > 0 {
		needed = append(needed, core.KeySandboxesGroups)
	}
	if err := s.RequireMissingKeyGrants(ctx, needed...); err != nil {
		return nil, nil, nil, nil, err
	}
	if len(doomedBuildSources) > 0 {
		if err := s.preflightProjectBuildSourceDeletes(ctx, p.ID, doomedBuildSources, doomed); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	return doomed, doomedPostgres, doomedKeyValues, doomedBuildSources, nil
}

// deleteProjectDatastores deletes p's Postgres and Key Value members when
// deleteServices has their deleter, and otherwise clears their project label.
func (s *Service) deleteProjectDatastores(ctx context.Context, p store.Project, deleteServices bool, doomedPostgres, doomedKeyValues []string) (err error) {
	kinds := []struct {
		idx     resourceIndex
		members []string
		del     func(context.Context, string) error
	}{
		{idx: s.databases(), members: doomedPostgres},
		{idx: s.keyValues(), members: doomedKeyValues},
	}
	if deleteServices && s.PostgresDeleter != nil {
		kinds[0].del = core.HeldVerb(s.PostgresDeleter.DeletePostgres)
	}
	if deleteServices && s.KeyValueDeleter != nil {
		kinds[1].del = core.HeldVerb(s.KeyValueDeleter.DeleteKeyValue)
	}
	for _, k := range kinds {
		if k.idx == nil {
			continue
		}
		members := k.members
		if !deleteServices {
			if members, err = s.projectMemberIDs(ctx, k.idx, p); err != nil {
				return err
			}
		}
		for _, memberID := range members {
			// A datastore keeps its project label until it is deleted, so a
			// failure leaves the project row and a retry finds it again.
			if k.del != nil {
				if err := k.del(ctx, memberID); err != nil && !errors.Is(err, core.ErrNotFound) {
					return err
				}
				continue
			}
			if err := k.idx.ClearProjectID(ctx, memberID, p.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// projectEnvironments lists projectID's environments; none when the store
// does not list environments.
func (s *Service) projectEnvironments(ctx context.Context, projectID string) ([]store.Environment, error) {
	lister, ok := s.Store.(projectEnvironmentLister)
	if !ok {
		return nil, nil
	}
	return lister.ListEnvironmentsForProjects(ctx, []string{projectID})
}

// DeleteIfEmpty is Render's project delete (w8/188): the project and every
// environment under it must be empty (no services, datastores, env groups, or
// project-scoped build sources, w31/309), otherwise the caller gets a 409 and
// nothing changes. Authorization is Delete's, ahead of the occupancy answer.
func (s *Service) DeleteIfEmpty(ctx context.Context, id string) error {
	deferred := core.WithDeferredAllowedWriteAudit(ctx)
	p, err := s.authorizedProject(deferred, core.RelCanCreate, id)
	if err != nil {
		return err
	}
	if err := s.authorizeProjectEnvironmentDeletes(deferred, "projects.DeleteIfEmpty", p.ID); err != nil {
		return err
	}
	if err := s.refuseOccupiedProject(ctx, p); err != nil {
		return err
	}
	environments, err := s.deleteProject(ctx, p, false)
	if err != nil {
		return err
	}
	// A refused delete (the project is not empty) records nothing (w4/m321).
	s.recordProjectDeleted(ctx, "projects.DeleteIfEmpty", p, environments)
	return nil
}

func (s *Service) refuseOccupiedProject(ctx context.Context, p store.Project) error {
	if envs, ok := s.Environments.(interface {
		OccupiedEnvironment(context.Context, string) (string, error)
	}); ok {
		occupied, err := envs.OccupiedEnvironment(ctx, p.ID)
		if err != nil {
			return err
		}
		if occupied != "" {
			return projectNotEmptyError(p.ID, core.EnvironmentContainsResources(occupied))
		}
	}
	byProject, err := s.Store.ListServicesForProjects(ctx, []string{p.ID})
	if err != nil {
		return err
	}
	if len(byProject[p.ID]) > 0 {
		return projectNotEmptyError(p.ID,
			"the project still contains resources; move or delete them first, then delete the project")
	}
	for _, idx := range []resourceIndex{s.databases(), s.keyValues()} {
		members, err := s.projectMemberIDs(ctx, idx, p)
		if err != nil {
			return err
		}
		if len(members) > 0 {
			return projectNotEmptyError(p.ID,
				"the project still contains resources; move or delete them first, then delete the project")
		}
	}
	buildSources, err := s.projectBuildSources(ctx, p.ID)
	if err != nil {
		return err
	}
	if len(buildSources) > 0 {
		return projectNotEmptyError(p.ID,
			"the project still contains scoped build sources; delete them first, then delete the project")
	}
	return nil
}

func projectNotEmptyError(id, msg string) error {
	return core.NewConflictError("PROJECT_NOT_EMPTY", msg, map[string]any{"id": id})
}

// CodeProjectMemberNeedsEnvironment refuses a project membership write that
// names a resource in none of the project's environments (w1/m764). Render has
// no project membership write: a resource joins a project by joining one of
// its environments, which also decides its protection, isolation and inbound
// IP rules, so the caller is pointed at that write instead.
const CodeProjectMemberNeedsEnvironment = "PROJECT_MEMBER_NEEDS_ENVIRONMENT"

// addToEnvironmentRoute is the environment write a refused REST or GraphQL
// caller is pointed at: Render's own route for adding resources to an
// environment. MCP names its update_environment tool instead (mcp.go).
const addToEnvironmentRoute = "POST /v1/environments/{environmentId}/resources"

func memberKindPlural(kind string) string {
	switch kind {
	case "Postgres":
		return "Postgres databases"
	case "Key Value":
		return "Key Values"
	default:
		return kind + "s"
	}
}

// memberNeedsEnvironment is the one refusal the three kinds' membership writes
// share, naming each refused resource of kind and the write that adds one to
// an environment.
func memberNeedsEnvironment(kind string, refused []string, add string) *core.CodedError {
	subject := kind + " " + refused[0] + " is"
	if len(refused) > 1 {
		subject = memberKindPlural(kind) + " " + strings.Join(refused, ", ") + " are"
	}
	return core.NewConflictError(CodeProjectMemberNeedsEnvironment,
		fmt.Sprintf("%s in none of this project's environments. A resource joins a project through one of its environments: add it to one with %s. Nothing was changed.", subject, add),
		map[string]any{"kind": kind, "ids": refused})
}

// SetServices replaces the full list of services in a project.
// serviceIDs are the public ids returned by list_services (normally srv-...).
// A named service must already be in one of the project's environments (or
// the project's with none): adding one from elsewhere is refused before any
// write with CodeProjectMemberNeedsEnvironment (w1/m764). A dropped member
// leaves the project and is ungrouped.
// Legacy public names remain accepted by the store during the stable-id
// transition. A service leaving the project, or arriving from another
// project's environment, has its App CR's environment-projected layer cleared
// too (w4/m32, w4/m187) — the store already NULLs apps.environment_id for it,
// but only a k8s Patch can clear the CR spec fields that projection stamped.
func (s *Service) SetServices(ctx context.Context, id string, serviceIDs []string) (ProjectView, error) {
	// The per-service move rows below are the action's record (Render's
	// MoveEnvironmentResourceEvent); its authorizations and fan-out add none
	// (w4/m321). Denials still record.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	p, err := s.authorizedProject(ctx, core.RelCanCreate, id)
	if err != nil {
		return ProjectView{}, err
	}
	// Omitted members and members arriving from another project both lose
	// their environment; each protected one needs its own fresh can_manage,
	// checked on the diff the store holds locked (w4/m232).
	exit, err := s.ExitGuards.Load(ctx, p.TenantID)
	if err != nil {
		return ProjectView{}, err
	}
	moves, err := s.Store.SetProjectServices(ctx, id, p.TenantID, serviceIDs, exit)
	var outside *store.ProjectMemberNeedsEnvironmentError
	if errors.As(err, &outside) {
		return ProjectView{}, memberNeedsEnvironment("Service", outside.IDs, addToEnvironmentRoute)
	}
	if err != nil {
		return ProjectView{}, err
	}
	// The store transaction IS the authoritative membership change, so the
	// per-service move facts are recorded here — before the k8s-side
	// environment-layer clear, whose failure would not un-move anything
	// (w6/m134).
	s.RecordServiceMoves(ctx, core.AuditVerbProjectServiceMoved, moves)
	// The w4/m32 clear list, derived from the same diff: every row whose
	// environment_id the replacement NULLed — departing members and incoming
	// members whose environment belonged to another project (w4/m187) alike.
	var departedWithEnv []string
	for _, mv := range moves {
		if mv.EnvironmentFrom != nil && mv.EnvironmentTo == nil {
			departedWithEnv = append(departedWithEnv, mv.ServiceID)
		}
	}
	if len(departedWithEnv) > 0 && s.Environments != nil {
		if err := s.Environments.ClearServiceEnvironmentLayer(ctx, departedWithEnv); err != nil {
			return ProjectView{}, err
		}
	}
	// SetProjectServices stamps projects.updated_at in the same transaction;
	// re-read so the response carries the advanced timestamp.
	p, err = s.Store.GetProject(ctx, p.ID)
	if err != nil {
		return ProjectView{}, store.MapError(err)
	}
	return s.view(ctx, p)
}

// SetDatabases replaces the full list of managed Postgres databases in a
// project. databaseIDs are immutable Database CR names (normally dpg-...), not store rows —
// unlike SetServices' apps.project_id column, a Database's membership is
// purely the core.LabelProject label (w1/m31 extension), so this diffs the
// current label state against the wanted set and calls SetProjectID per
// change instead of a single bulk store UPDATE.
func (s *Service) SetDatabases(ctx context.Context, id string, databaseIDs []string) (ProjectView, error) {
	return s.setResourceMembers(ctx, "projects.SetDatabases", s.databases(), id, databaseIDs)
}

// SetKeyValues is SetDatabases' KeyValue-CR counterpart.
func (s *Service) SetKeyValues(ctx context.Context, id string, keyValueIDs []string) (ProjectView, error) {
	return s.setResourceMembers(ctx, "projects.SetKeyValues", s.keyValues(), id, keyValueIDs)
}

// servicePreflighter is the optional ProjectStore capability that validates
// service membership writes read-only ahead of multi-field MCP patches
// (w31/086, w31/303). *store.PGStore satisfies it.
type servicePreflighter interface {
	PreflightProjectServices(ctx context.Context, projectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) error
}

// preflightResourceMembers validates every requested label-backed member of
// project p without mutating any CRs: workspace ownership, project-environment
// admission (w1/m764), and protected-environment exit guards for departing
// members. Shared by setResourceMembers and MCP applyProjectPatch preflight.
func (s *Service) preflightResourceMembers(ctx context.Context, idx resourceIndex, p store.Project, wantIDs []string, exit core.EnvironmentExitGuard) ([]projectResource, map[string]bool, error) {
	if s.Store == nil || idx == nil {
		return nil, nil, ErrProjectsUnavailable
	}
	existing, err := idx.list(ctx, p.TenantID)
	if err != nil {
		return nil, nil, err
	}
	known := make(map[string]bool, len(existing))
	for _, r := range existing {
		known[r.id] = true
	}
	want := make(map[string]bool, len(wantIDs))
	for i, wid := range wantIDs {
		if !known[wid] {
			if _, ok := idx.(databaseResources); ok {
				if err := postgres.RefuseReplicaMember(ctx, s.Base, p.TenantID, idx.argument(), i, wid); err != nil {
					return nil, nil, err
				}
			}
			return nil, nil, &core.WorkspaceMemberError{List: idx.argument(), Index: i, ID: wid, WorkspaceID: p.TenantID}
		}
		want[wid] = true
	}
	if err := s.refuseNewcomersOutsideEnvironments(ctx, idx, p.ID, existing, want); err != nil {
		return nil, nil, err
	}
	// Only departing members leave their environment: every surviving newcomer
	// is already in one of p.ID's own environments and stays there (w31/481).
	// Authorize every environment that leaves before the first write, so a
	// refusal changes nothing; each write then refuses a resource that moved
	// since it was listed (w4/m232).
	var sources []string
	for _, r := range existing {
		if r.projectID == p.ID && !want[r.id] && r.environmentID != "" {
			sources = append(sources, r.environmentID)
		}
	}
	if exit == nil {
		var err error
		exit, err = s.ExitGuards.Load(ctx, p.TenantID)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := exit(sources...); err != nil {
		return nil, nil, err
	}
	return existing, want, nil
}

// setResourceMembers replaces the full membership of one label-backed resource
// kind in a project. It validates every requested id against the project's
// workspace before changing any labels, refuses a newcomer in none of the
// project's environments as SetServices does, then re-labels only the
// difference.
func (s *Service) setResourceMembers(ctx context.Context, verb string, idx resourceIndex, id string, wantIDs []string) (ProjectView, error) {
	p, err := s.authorizedProject(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, id)
	if err != nil {
		return ProjectView{}, err
	}
	existing, want, err := s.preflightResourceMembers(ctx, idx, p, wantIDs, nil)
	if err != nil {
		return ProjectView{}, err
	}
	changed := false
	for _, r := range existing {
		switch {
		case r.projectID == p.ID && !want[r.id]:
			if err := idx.SetProjectID(ctx, r.id, r.environmentID, ""); err != nil {
				return ProjectView{}, err
			}
			changed = true
		case r.projectID != p.ID && want[r.id]:
			// Admitted newcomers already belong to one of p.ID's environments;
			// stamp LabelProject without stripping environment isolation or IP
			// rules (w31/481).
			if err := idx.RepairProjectID(ctx, r.id, r.environmentID, p.ID); err != nil {
				return ProjectView{}, err
			}
			changed = true
		}
	}
	if !changed {
		return s.view(ctx, p)
	}
	if err := s.Store.TouchProject(ctx, p.ID); err != nil {
		return ProjectView{}, store.MapError(err)
	}
	p, err = s.Store.GetProject(ctx, p.ID)
	if err != nil {
		return ProjectView{}, store.MapError(err)
	}
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, verb, core.RelCanCreate, p.TenantID, core.ProjectTarget(p.ID), p.Name)
	}
	return s.view(ctx, p)
}

// refuseNewcomersOutsideEnvironments refuses a wanted resource that is not yet
// projectID's and is in none of its environments. A member is kept as it is,
// so a list that only keeps or drops members reads no environment.
func (s *Service) refuseNewcomersOutsideEnvironments(ctx context.Context, idx resourceIndex, projectID string, existing []projectResource, want map[string]bool) error {
	var newcomers []projectResource
	for _, r := range existing {
		if want[r.id] && r.projectID != projectID {
			newcomers = append(newcomers, r)
		}
	}
	if len(newcomers) == 0 {
		return nil
	}
	environments, err := s.projectEnvironments(ctx, projectID)
	if err != nil {
		return err
	}
	var outside []string
	for _, r := range newcomers {
		if !slices.ContainsFunc(environments, func(e store.Environment) bool { return e.ID == r.environmentID }) {
			outside = append(outside, r.id)
		}
	}
	if len(outside) == 0 {
		return nil
	}
	slices.Sort(outside)
	return memberNeedsEnvironment(idx.kind(), outside, addToEnvironmentRoute)
}

// toView is p's API view with empty membership; withMembership fills it in.
func toView(p store.Project) ProjectView {
	return ProjectView{
		ID:             p.ID,
		Name:           p.Name,
		OwnerID:        p.TenantID,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      projectUpdatedAt(p),
		EnvironmentIDs: []string{},
		ServiceIDs:     []string{},
		DatabaseIDs:    []string{},
		KeyValueIDs:    []string{},
	}
}

// projectUpdatedAt prefers the store column; a zero value (legacy/fake rows
// that never recorded a modification) falls back to created_at rather than
// inventing a distinct time.
func projectUpdatedAt(p store.Project) time.Time {
	if p.UpdatedAt.IsZero() {
		return p.CreatedAt
	}
	return p.UpdatedAt
}
