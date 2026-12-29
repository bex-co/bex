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

// Package environments implements named environments — a subset of a
// project's services (e.g. staging/production) — layered on top of w1/m31's
// projects feature (internal/projects). An environment is a project-scoped
// label; services opt-in by being assigned to one, which also assigns them to
// the environment's project. Three surfaces: REST, GraphQL, MCP — mirroring
// internal/projects' own shape so the two grouping features read as one
// consistent system rather than two independently-designed ones.
package environments

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// EnvironmentStore is the narrow persistence contract this feature needs.
// *store.PGStore satisfies it structurally — GetProject is the one method
// borrowed from the sibling projects feature's own store surface (needed to
// resolve a project id to its tenant for authorization and to create/list
// environments under it), not a new capability.
type EnvironmentStore interface {
	GetProject(ctx context.Context, id string) (store.Project, error)

	CreateEnvironment(ctx context.Context, projectID, tenantID, name string) (store.Environment, error)
	GetEnvironment(ctx context.Context, id string) (store.Environment, error)
	ListEnvironments(ctx context.Context, projectID string) ([]store.Environment, error)
	ListWorkspaceEnvironments(ctx context.Context, tenantID string) ([]store.Environment, error)
	RenameEnvironment(ctx context.Context, id, name string) error
	DeleteEnvironment(ctx context.Context, id string) error
	SetEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceNames []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error)
	// ChangeEnvironmentServices adds or removes only the named services; every
	// other member keeps its placement. A removed service leaves the project
	// too (w4/714).
	ChangeEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, add bool, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error)
	// ReturnEnvironmentServices moves the named services still in
	// fromEnvironmentID to toEnvironmentID and toProjectID ("" for none on
	// either side); every other row keeps its placement.
	ReturnEnvironmentServices(ctx context.Context, fromEnvironmentID, toEnvironmentID, toProjectID, tenantID string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error)
	ListEnvironmentServices(ctx context.Context, environmentID, projectID string) ([]string, error)
	ListWorkspaceEnvironmentServices(ctx context.Context, tenantID string) (map[string][]string, error)
	// UpdateEnvironmentACL changes the access settings (w6/m19) patch names, and
	// returns the environment as the write found and left it.
	UpdateEnvironmentACL(ctx context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error)
	// ServiceEnvironments is the environment each of the named services is in
	// now, "" for none. One that is gone is left out.
	ServiceEnvironments(ctx context.Context, serviceIDs []string) (map[string]string, error)
	// WithEnvironmentLock runs fn under the lock for applying the environment's
	// access settings, or answers store.ErrEnvironmentLocked at once while
	// another call holds it.
	WithEnvironmentLock(ctx context.Context, id string, fn func(context.Context) error) error
}

// DatabaseIndex is the narrow contract environments needs from managed
// Postgres to group Database CRs into an environment (w6/m20 extension) —
// mirroring internal/projects.DatabaseIndex. Unlike services, Databases have
// no control-plane row, so membership is a label (core.LabelEnvironment),
// read via ListPostgres and written via SetEnvironmentID.
// SetEnvironmentIPAllowList (w4/m28) is the ACL fan-out target: it projects
// the ENVIRONMENT rule layer onto a member, never touching the Database's own
// ipAllowList (the pre-m28 fan-out full-replaced it — that clobber is
// retired). *postgres.Service satisfies this structurally.
type DatabaseIndex interface {
	ListPostgres(ctx context.Context, ownerID string) ([]postgres.PostgresView, error)
	SetEnvironmentID(ctx context.Context, name, expectedEnvironmentID, environmentID string) error
	ClearEnvironmentID(ctx context.Context, name, expectedEnvironmentID string) error
	// Ungroup clears the environment and its project together: Render's
	// remove-from-environment (w4/714).
	Ungroup(ctx context.Context, name, expectedEnvironmentID string) error
	// SetProjectID joins a newly-assigned Database to the environment's
	// project (mirroring SetEnvironmentServices' apps.project_id stamp — see
	// SetDatabases).
	SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	SetEnvironmentIPAllowList(ctx context.Context, name, expectedEnvironmentID string, cidrs []string) error
	// SetEnvironmentIsolation stamps or clears core.LabelNetworkIsolation (w8/m136).
	SetEnvironmentIsolation(ctx context.Context, name, expectedEnvironmentID string, isolated bool) error
}

// KeyValueIndex is DatabaseIndex's KeyValue-CR counterpart. *keyvalue.Service
// satisfies this structurally.
type KeyValueIndex interface {
	ListKeyValues(ctx context.Context, ownerID string) ([]keyvalue.KeyValueView, error)
	SetEnvironmentID(ctx context.Context, name, expectedEnvironmentID, environmentID string) error
	ClearEnvironmentID(ctx context.Context, name, expectedEnvironmentID string) error
	Ungroup(ctx context.Context, name, expectedEnvironmentID string) error
	SetProjectID(ctx context.Context, name, expectedEnvironmentID, projectID string) error
	SetEnvironmentIPAllowList(ctx context.Context, name, expectedEnvironmentID string, cidrs []string) error
	// SetEnvironmentIsolation stamps or clears core.LabelNetworkIsolation (w8/m136).
	SetEnvironmentIsolation(ctx context.Context, name, expectedEnvironmentID string, isolated bool) error
}

// EnvGroupIndex is the narrow cross-feature contract environments needs to
// expose Render's Environment.envGroupIds membership. Environment membership
// lives in each env group's KV metadata, so reads list the owning workspace's
// groups and writes update only groups proven to belong to that workspace.
// *envgroups.Service satisfies it structurally.
type EnvGroupIndex interface {
	ListEnvironmentMemberships(ctx context.Context, ownerID string) ([]envgroups.EnvironmentMembership, error)
	// SetEnvironmentID moves a group still in expectedEnvironmentID ("" for
	// none) to environmentID; one another request has moved since is refused,
	// as the datastore indexes' SetEnvironmentID refuses it.
	SetEnvironmentID(ctx context.Context, id, expectedEnvironmentID, environmentID string) error
	// PreflightEnvironmentMove validates moving a group without mutating
	// metadata or emitting allowed-write audit rows (w31/498).
	PreflightEnvironmentMove(ctx context.Context, id, expectedEnvironmentID, environmentID string) error
	// DetachEnvironment unscopes a group still in expectedEnvironmentID during
	// that environment's teardown (w4/m187).
	DetachEnvironment(ctx context.Context, id, expectedEnvironmentID string) error
}

// SandboxGroupIndex is the narrow contract environments needs to move a
// sandbox group, the one member kind Render's environment-resources routes
// reach that only they write (w22/m603): a group's environment is a column of
// its own row, set at create (w22/m412) and moved by POST and DELETE
// /environments/{id}/resources. *store.PGStore satisfies it structurally.
type SandboxGroupIndex interface {
	SandboxGroups(ctx context.Context, workspaceID string) ([]store.SandboxGroup, error)
	// SetSandboxGroupEnvironment moves a group still in from ("" for none) to
	// to ("" for none) and returns where it is afterwards.
	SetSandboxGroupEnvironment(ctx context.Context, workspaceID, id, from, to string) (string, error)
}

// SandboxGroupDeleter is the narrow contract environments needs from the
// sandbox feature to delete non-default sandbox groups when an environment or
// project is deleted (w22/044): authorization, marking deleting, terminating
// sandboxes, and deleting imported images, snapshots, and credentials.
// *sandbox.Service satisfies it structurally.
type SandboxGroupDeleter interface {
	DeleteGroup(ctx context.Context, id string) error
}

// Service is the environments feature service. Store nil =>
// ErrEnvironmentsUnavailable. Databases/KeyValues nil => the corresponding
// *Ids field resolves empty, SetDatabases/SetKeyValues report
// ErrEnvironmentsUnavailable, and SetACL's ipAllowList change is not
// propagated to any Database/KeyValue (matching internal/projects' own
// nil-degrades pattern) — everything else about environments still works.
type Service struct {
	*core.Base
	Store     EnvironmentStore
	Databases DatabaseIndex
	KeyValues KeyValueIndex
	EnvGroups EnvGroupIndex
	// SandboxGroups lets the environment-resources routes move sandbox
	// groups (w22/m603). nil refuses an sbg- id there as unavailable.
	// Environment reads list no groups, as Render's environment object does
	// not.
	SandboxGroups SandboxGroupIndex
	// Services deletes an environment's services when the environment is
	// deleted, as Render's dashboard does (w4/m264). nil keeps the former
	// detach-only behavior (test fakes).
	Services core.ServiceDeleter
	// PostgresDeleter and KeyValueDeleter delete the environment's datastores
	// with it, as Render's dashboard deletes all its services (w6/m290). nil
	// keeps the detach-only behavior (test fakes). Env groups are always
	// detached: Render lists them apart from services.
	PostgresDeleter core.PostgresDeleter
	KeyValueDeleter core.KeyValueDeleter
	// SandboxGroupDeleter deletes the environment's non-default sandbox groups
	// with it, as Render's dashboard deletes them (w22/044). nil keeps the
	// former detach-only behavior (test fakes). The default group is always
	// refused before any deletion (w22/030).
	SandboxGroupDeleter SandboxGroupDeleter
	// MaxGroupings is the workspace's durable grouping quota
	// (BEX_MAX_BLUEPRINT_GROUPINGS, default 1000) — the same abuse bound the
	// Blueprint apply loop enforces, applied to DIRECT environment creates too
	// (codex-security round 12, finding 5). 0 disables, matching the Blueprint
	// path.
	MaxGroupings int
	// ProxiedHosts detects member services' custom domains that resolve into
	// Cloudflare's edge, where the environment's inbound allowlist layer sees
	// Cloudflare instead of the client (w1/m171). nil detects nothing.
	ProxiedHosts *core.ProxiedHostDetector
	// aclTurns orders this process's calls that apply one environment's access
	// settings.
	aclTurns core.Turns
}

// groupingQuotaStore is the optional store capability behind the direct-create
// limits: it runs the workspace's grouping count, which concurrent creates take
// in turn, the plan's limit and the insert in ONE transaction. *store.PGStore
// satisfies it structurally.
type groupingQuotaStore interface {
	RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error
}

// ErrEnvironmentsUnavailable is returned when the control-plane store is not
// wired (BEX_CP_DB_URI unset). Environments have no CR-only equivalent.
var ErrEnvironmentsUnavailable = core.Unavailable("environments store not configured")

// ResolveForCreate is the shared environment-assignment seam used by service,
// Postgres, and Key Value creates. Each create has already bound ownerId to its
// context and authorized can_create against that workspace; this helper owns
// the remaining lookup + same-workspace rule once so the three resource
// packages cannot drift. Both an unknown id and a foreign-workspace id return
// 404 (core.NotFound("environment")) so callers cannot enumerate another
// tenant's environment ids (w31/195).
// The protected-environment Admin gate is createResolver.RequirePlacement,
// which core.ResolveEnvironmentForCreate applies after this lookup (w3/m281).
func (s *Service) resolveForCreate(ctx context.Context, environmentID, workspaceID string) (core.EnvironmentAssignment, error) {
	if s.Store == nil {
		return core.EnvironmentAssignment{}, core.ErrWorkspacesUnavailable
	}
	e, err := s.Store.GetEnvironment(ctx, ids.EnvironmentStorageID(environmentID))
	if err != nil {
		return core.EnvironmentAssignment{}, store.MapError(err)
	}
	if workspaceID == "" || e.TenantID != workspaceID {
		return core.EnvironmentAssignment{}, core.NotFound("environment")
	}
	return core.EnvironmentAssignment{
		ID:                      e.ID,
		ProjectID:               e.ProjectID,
		WorkspaceID:             e.TenantID,
		NetworkIsolationEnabled: e.NetworkIsolationEnabled,
		IPAllowList:             append([]core.IPAllowListEntry(nil), e.IPAllowList...),
		Protected:               e.AdminManaged(),
	}, nil
}

type createResolver struct{ service *Service }

func (r createResolver) ResolveForCreate(ctx context.Context, environmentID, workspaceID string) (core.EnvironmentAssignment, error) {
	return r.service.resolveForCreate(ctx, environmentID, workspaceID)
}

// RequirePlacement is the protected-environment placement gate every
// core.ResolveEnvironmentForCreate caller inherits: creating a resource in a
// protected environment, or moving one into it, needs what changing the
// environment's access settings needs (authorizeGate) — an Admin
// or Owner, as on Render (w3/m281).
func (r createResolver) RequirePlacement(ctx context.Context, assignment core.EnvironmentAssignment) error {
	if !assignment.Protected || core.BlueprintSync(ctx) || core.PlacementCleared(ctx, assignment.WorkspaceID) {
		return nil
	}
	return core.PlacementRefusal(assignment.ID, r.service.authorizeGate(ctx, core.EnvironmentGateAdmin, assignment.WorkspaceID))
}

// SettleMember implements core.EnvironmentSettler for the creates and the
// Blueprint moves that place through this resolver.
func (r createResolver) SettleMember(ctx context.Context, serviceID, environmentID string, isolated bool, ipLayer []string) error {
	if serviceID != "" {
		r.service.followMoves(ctx, map[string]string{serviceID: environmentID}, time.Now().Add(moveTurnWait))
	}
	if environmentID == "" {
		return nil
	}
	return r.service.settle(ctx, environmentID, store.MemberRules{Isolated: isolated, IPLayer: ipLayer})
}

// NewCreateResolver returns the shared resource-create assignment seam. Its
// method is kept off Service because it is plumbing after the parent create
// verb's authorization, not an independently callable API verb.
func NewCreateResolver(service *Service) core.EnvironmentResolver {
	return createResolver{service: service}
}

// Render's protectedStatus enum (w6/m19) — aliased from core (the shared leaf
// both this feature and apps.Service's protection guard, apps/protection.go,
// import) rather than defined here, so the two never drift and neither
// feature needs to import the other's package for two string constants.
// Unprotected is the default; on protected, the guard blocks unguarded
// delete/suspend/direct-deploy-override verbs on member Apps unless the
// caller echoes back apps.ProtectedConfirmation.
const (
	ProtectedStatusProtected   = core.ProtectedStatusProtected
	ProtectedStatusUnprotected = core.ProtectedStatusUnprotected
)

// EnvironmentView is the API shape for an environment — all three surfaces
// return this.
type EnvironmentView struct {
	ID                      string    `json:"id"`
	ProjectID               string    `json:"projectId"`
	Name                    string    `json:"name"`
	OwnerID                 string    `json:"ownerId"`
	CreatedAt               time.Time `json:"createdAt"`
	UpdatedAt               time.Time `json:"-"`
	ServiceIDs              []string  `json:"serviceIds"`
	DatabaseIDs             []string  `json:"databaseIds"`
	KeyValueIDs             []string  `json:"keyValueIds"`
	EnvGroupIDs             []string  `json:"envGroupIds"`
	ProtectedStatus         string    `json:"protectedStatus"`
	NetworkIsolationEnabled bool      `json:"networkIsolationEnabled"`
	// IPAllowList is Render's [{cidrBlock, description}] objects — descriptions
	// persist in the store row since w4/m24.
	IPAllowList []core.IPAllowListEntry `json:"ipAllowList"`
	// IPAllowListProxiedDomains is a bex extension (w1/m171): the member
	// services' Cloudflare-proxied custom domains while IPAllowList restricts
	// traffic. On those hosts the environment layer matches Cloudflare's edge
	// address, not the client's. Omitted when there are none.
	IPAllowListProxiedDomains []string `json:"ipAllowListProxiedDomains,omitempty"`
}

// CreateEnvironmentRequest is the neutral create input shared by REST,
// GraphQL, and MCP. The ACL triple is optional as a unit: omitted fields use
// the store defaults (unprotected, unisolated, open).
type CreateEnvironmentRequest struct {
	Name                    string                  `json:"name"`
	ProjectID               string                  `json:"projectId"`
	ProtectedStatus         string                  `json:"protectedStatus,omitempty"`
	NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled,omitempty"`
	IPAllowList             []core.IPAllowListEntry `json:"ipAllowList,omitempty"`
	// invalid is a protectedStatus a GraphQL or MCP call sent blank, refused
	// once the caller is authorized.
	invalid error
}

// blankProtectedStatus refuses a create's protectedStatus that was sent and is
// blank. Read as left out, it made the environment unprotected, whoever was to
// be kept from changing it (w34-routine/622).
func blankProtectedStatus(status *string) error {
	return core.BlankArgument(status, fmt.Sprintf("protectedStatus must be %q or %q; leave it out to create an unprotected environment",
		ProtectedStatusProtected, ProtectedStatusUnprotected))
}

// access is the access settings r names, a nil IPAllowList for none.
func (r CreateEnvironmentRequest) access() core.EnvironmentAccess {
	return core.EnvironmentAccess{ProtectedStatus: r.ProtectedStatus, NetworkIsolationEnabled: r.NetworkIsolationEnabled, IPAllowList: r.IPAllowList}
}

func (r CreateEnvironmentRequest) hasACL() bool {
	// A non-nil empty IPAllowList is an EXPLICIT deny-all (w4/m28) — it must
	// reach the store to overwrite its seeded allow-all default; only
	// an absent (nil) list keeps the seed.
	return r.ProtectedStatus != "" || r.NetworkIsolationEnabled || r.IPAllowList != nil
}

// EnvironmentPatch is the neutral partial-update input shared by REST PATCH,
// GraphQL updateEnvironment, and MCP update_environment (w4/m30) — pointer
// fields distinguish "absent" (nil, leave unchanged) from a zero value
// (networkIsolationEnabled: false must be appliable), mirroring
// postgres.PostgresPatch. An ACL field left out is not written, where SetACL,
// the bex-native /acl route's verb, replaces all three.
type EnvironmentPatch struct {
	Name                    *string
	ProtectedStatus         *string
	NetworkIsolationEnabled *bool
	IPAllowList             *[]core.IPAllowListEntry
}

func (p EnvironmentPatch) hasACL() bool {
	return p.ProtectedStatus != nil || p.NetworkIsolationEnabled != nil || p.IPAllowList != nil
}

// acl is the access settings p names.
func (p EnvironmentPatch) acl() store.EnvironmentACLPatch {
	return store.EnvironmentACLPatch{ProtectedStatus: p.ProtectedStatus, NetworkIsolationEnabled: p.NetworkIsolationEnabled, IPAllowList: p.IPAllowList}
}

// environmentResource is the only thing this feature needs to know about a
// member kind whose environment membership is a property of the member itself
// — a CR label (core.LabelEnvironment) or an env group's own metadata — rather
// than a control-plane join row: its id, and the environment it currently
// belongs to. Reducing PostgresView/KeyValueView/EnvironmentMembership to this
// pair is what lets one grouping and one membership-diff serve all three kinds.
type environmentResource struct {
	id            string
	environmentID string
	// projectID is a datastore's project ("" for none, and for env groups,
	// which join no project).
	projectID string
}

// resourceIndex is the shared shape of DatabaseIndex, KeyValueIndex, and
// EnvGroupIndex: a member kind that is listed and re-stamped instead of joined.
// join/leave carry the per-kind side effects of a membership change, so the
// diff loop below is identical for every kind. The adapters embed the
// feature-typed index, so only the listing and the two membership verbs need
// writing.
type resourceIndex interface {
	// argument is the list a write replacing this kind's members takes them
	// as, on every surface; ChangeResources takes every kind as resourceIds.
	argument() string
	list(ctx context.Context, workspaceID string) ([]environmentResource, error)
	// join adds id to e — and applies whatever else membership implies for
	// this kind. observedEnvironmentID is where the caller saw it, and
	// authorized leaving: a resource that has since moved is refused.
	join(ctx context.Context, e store.Environment, id, observedEnvironmentID string) error
	// leave removes membership; datastores compare the observed environment
	// before clearing its inherited rules.
	leave(ctx context.Context, id, expectedEnvironmentID string) error
	// ungroup is leave that also leaves the environment's project: Render's
	// remove-from-environment, after which the resource is ungrouped (w4/714).
	ungroup(ctx context.Context, id, expectedEnvironmentID string) error
	// release takes id out of e, where the caller placed it, into no
	// environment and project projectID ("" for none) with none of e's rules:
	// the placement it had before. One moved on since stays where it is.
	release(ctx context.Context, e store.Environment, id, projectID string) error
}

// layeredIndex is a resourceIndex whose members also carry the environment's
// inbound-IP layer (w4/m28) — Databases and KeyValues have a network surface of
// their own to project onto; env groups do not, which is exactly why SetACL's
// fan-out ranges over this narrower set.
type layeredIndex interface {
	resourceIndex
	setIPLayer(ctx context.Context, id, expectedEnvironmentID string, cidrs []string) error
	// setIsolation mirrors the environment's network isolation onto the member
	// (w8/m136): an isolated environment's datastore admits only its own members.
	setIsolation(ctx context.Context, id, expectedEnvironmentID string, isolated bool) error
}

// stampRules gives member id of environment environmentID the rules. A member
// that already has them is not written, and one that has left is left alone.
func stampRules(ctx context.Context, idx layeredIndex, id, environmentID string, rules store.MemberRules) error {
	if err := idx.setIPLayer(ctx, id, environmentID, rules.IPLayer); err != nil {
		return err
	}
	return idx.setIsolation(ctx, id, environmentID, rules.Isolated)
}

type databaseResources struct{ DatabaseIndex }

func (databaseResources) argument() string { return "databaseIds" }

func (d databaseResources) list(ctx context.Context, workspaceID string) ([]environmentResource, error) {
	dbs, err := d.ListPostgres(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]environmentResource, len(dbs))
	for i, db := range dbs {
		out[i] = environmentResource{id: db.ID, environmentID: ids.EnvironmentStorageID(db.EnvironmentID), projectID: db.ProjectID}
	}
	return out, nil
}

// join stamps the three things membership means for a Database: the
// environment label itself, the environment's project (mirroring
// store.SetEnvironmentServices' apps.project_id stamp — Render's model treats
// "in an environment" as "in that project"), and the environment's inbound-IP
// layer, which joiners inherit (w4/m28).
func (d databaseResources) join(ctx context.Context, e store.Environment, id, observedEnvironmentID string) error {
	if err := d.SetProjectID(ctx, id, observedEnvironmentID, e.ProjectID); err != nil {
		return err
	}
	if err := d.SetEnvironmentID(ctx, id, observedEnvironmentID, e.ID); err != nil {
		return err
	}
	return stampRules(ctx, d, id, e.ID, e.MemberRules())
}

// leave drops the environment label and the environment's inbound-IP layer,
// but NOT the project: only a project's own delete detaches this way, and it
// deletes the Database or takes it out of the project next. Every other
// departure ungroups (w1/m764).
func (d databaseResources) leave(ctx context.Context, id, expectedEnvironmentID string) error {
	return d.ClearEnvironmentID(ctx, id, expectedEnvironmentID)
}

func (d databaseResources) ungroup(ctx context.Context, id, expectedEnvironmentID string) error {
	return d.Ungroup(ctx, id, expectedEnvironmentID)
}

// release leaves e, and when the Database came from another project goes
// back to it in the same write, which drops e's label and rules.
func (d databaseResources) release(ctx context.Context, e store.Environment, id, projectID string) error {
	if projectID == e.ProjectID {
		return d.ClearEnvironmentID(ctx, id, e.ID)
	}
	return d.SetProjectID(ctx, id, e.ID, projectID)
}

func (d databaseResources) setIPLayer(ctx context.Context, id, expectedEnvironmentID string, cidrs []string) error {
	return d.SetEnvironmentIPAllowList(ctx, id, expectedEnvironmentID, cidrs)
}

func (d databaseResources) setIsolation(ctx context.Context, id, expectedEnvironmentID string, isolated bool) error {
	return d.SetEnvironmentIsolation(ctx, id, expectedEnvironmentID, isolated)
}

// keyValueResources is databaseResources' KeyValue-CR counterpart.
type keyValueResources struct{ KeyValueIndex }

func (keyValueResources) argument() string { return "keyValueIds" }

func (k keyValueResources) list(ctx context.Context, workspaceID string) ([]environmentResource, error) {
	kvs, err := k.ListKeyValues(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]environmentResource, len(kvs))
	for i, kv := range kvs {
		out[i] = environmentResource{id: kv.ID, environmentID: ids.EnvironmentStorageID(kv.EnvironmentID), projectID: kv.ProjectID}
	}
	return out, nil
}

func (k keyValueResources) join(ctx context.Context, e store.Environment, id, observedEnvironmentID string) error {
	if err := k.SetProjectID(ctx, id, observedEnvironmentID, e.ProjectID); err != nil {
		return err
	}
	if err := k.SetEnvironmentID(ctx, id, observedEnvironmentID, e.ID); err != nil {
		return err
	}
	return stampRules(ctx, k, id, e.ID, e.MemberRules())
}

func (k keyValueResources) leave(ctx context.Context, id, expectedEnvironmentID string) error {
	return k.ClearEnvironmentID(ctx, id, expectedEnvironmentID)
}

func (k keyValueResources) ungroup(ctx context.Context, id, expectedEnvironmentID string) error {
	return k.Ungroup(ctx, id, expectedEnvironmentID)
}

func (k keyValueResources) release(ctx context.Context, e store.Environment, id, projectID string) error {
	if projectID == e.ProjectID {
		return k.ClearEnvironmentID(ctx, id, e.ID)
	}
	return k.SetProjectID(ctx, id, e.ID, projectID)
}

func (k keyValueResources) setIPLayer(ctx context.Context, id, expectedEnvironmentID string, cidrs []string) error {
	return k.SetEnvironmentIPAllowList(ctx, id, expectedEnvironmentID, cidrs)
}

func (k keyValueResources) setIsolation(ctx context.Context, id, expectedEnvironmentID string, isolated bool) error {
	return k.SetEnvironmentIsolation(ctx, id, expectedEnvironmentID, isolated)
}

// envGroupResources is the env-group member kind: membership is the whole of
// it — no project join, and no inbound-IP layer (hence resourceIndex, not
// layeredIndex).
type envGroupResources struct{ EnvGroupIndex }

func (envGroupResources) argument() string { return "envGroupIds" }

func (g envGroupResources) list(ctx context.Context, workspaceID string) ([]environmentResource, error) {
	groups, err := g.ListEnvironmentMemberships(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]environmentResource, len(groups))
	for i, group := range groups {
		out[i] = environmentResource{id: group.ID, environmentID: group.EnvironmentID}
	}
	return out, nil
}

// movePreflighter is an optional resourceIndex capability for member kinds
// with per-member move guards (env groups' w1/191 linked-service rules) that
// must fail before any member in a batch mutates (w31/498).
type movePreflighter interface {
	preflightMove(ctx context.Context, id, expectedEnvironmentID, targetEnvironmentID string) error
}

// servicePreflighter is the optional EnvironmentStore capability that validates
// service membership writes read-only ahead of multi-kind or multi-field
// mutations (w31/360, w31/086, w31/303). *store.PGStore satisfies it.
type servicePreflighter interface {
	PreflightEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, replace, add bool, exit core.EnvironmentExitGuard) error
}

func (g envGroupResources) preflightMove(ctx context.Context, id, expectedEnvironmentID, targetEnvironmentID string) error {
	return g.PreflightEnvironmentMove(ctx, id, expectedEnvironmentID, targetEnvironmentID)
}

// join moves the group out of the environment the caller observed it in,
// which the group's own move authorizes against its current row; a group
// moved since is refused, as a datastore's join refuses one.
func (g envGroupResources) join(ctx context.Context, e store.Environment, id, observedEnvironmentID string) error {
	return g.SetEnvironmentID(ctx, id, observedEnvironmentID, e.ID)
}

func (g envGroupResources) leave(ctx context.Context, id, expectedEnvironmentID string) error {
	return g.SetEnvironmentID(ctx, id, expectedEnvironmentID, "")
}

// ungroup is leave: a group joins no project.
func (g envGroupResources) ungroup(ctx context.Context, id, expectedEnvironmentID string) error {
	return g.leave(ctx, id, expectedEnvironmentID)
}

// release is leave: a group joins no project.
func (g envGroupResources) release(ctx context.Context, e store.Environment, id, _ string) error {
	return g.leave(ctx, id, e.ID)
}

// envGroupTeardown leaves through the teardown seam instead of the public move:
// the environment's linked services leave it in the same teardown, so the
// standalone move guard would refuse a valid deletion (w4/m187).
type envGroupTeardown struct{ envGroupResources }

func (g envGroupTeardown) leave(ctx context.Context, id, expectedEnvironmentID string) error {
	return g.DetachEnvironment(ctx, id, expectedEnvironmentID)
}

// sandboxGroupResources is the sandbox-group member kind (w22/m603): as for an
// env group, membership is the whole of it, with no project and no inbound-IP
// layer. A group's writes act in the workspace the membership write bound to
// the context (membershipTarget), which is the environment's own.
type sandboxGroupResources struct{ SandboxGroupIndex }

func (sandboxGroupResources) argument() string { return resourceIDsArg }

func (g sandboxGroupResources) list(ctx context.Context, workspaceID string) ([]environmentResource, error) {
	groups, err := g.SandboxGroups(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]environmentResource, len(groups))
	for i, group := range groups {
		out[i] = environmentResource{id: group.ID, environmentID: group.EnvironmentID}
	}
	return out, nil
}

// join moves the group out of the environment the caller observed it in, so
// one moved since is refused, as a datastore's join refuses one. A group that
// became the default after refuseDefaultSandboxGroup read it is refused the
// same way, by the store under the group's row lock.
func (g sandboxGroupResources) join(ctx context.Context, e store.Environment, id, observedEnvironmentID string) error {
	now, err := g.SetSandboxGroupEnvironment(ctx, e.TenantID, id, observedEnvironmentID, e.ID)
	if errors.Is(err, store.ErrDefaultSandboxGroupInEnvironment) {
		return core.DefaultSandboxGroupNotAllowedInEnvironment(id)
	}
	if err != nil {
		return store.MapError(err)
	}
	return core.PlacementChanged(now, e.ID)
}

// leave takes the group out of expectedEnvironmentID; one moved on since stays
// where it is, as a datastore's leave leaves it.
func (g sandboxGroupResources) leave(ctx context.Context, id, expectedEnvironmentID string) error {
	workspace, ok := core.WorkspaceFrom(ctx)
	if !ok {
		return fmt.Errorf("sandbox group %s: no workspace to act in", id)
	}
	_, err := g.SetSandboxGroupEnvironment(ctx, workspace, id, expectedEnvironmentID, "")
	return store.MapError(err)
}

// ungroup is leave: a group joins no project.
func (g sandboxGroupResources) ungroup(ctx context.Context, id, expectedEnvironmentID string) error {
	return g.leave(ctx, id, expectedEnvironmentID)
}

// release is leave: a group joins no project.
func (g sandboxGroupResources) release(ctx context.Context, e store.Environment, id, _ string) error {
	return g.leave(ctx, id, e.ID)
}

// databases/keyValues/envGroups adapt the optional feature indexes, returning
// nil when that kind is unwired — read paths then resolve that kind's
// membership empty (rather than failing the whole view), write paths report
// ErrEnvironmentsUnavailable, matching internal/projects' own nil-degrades
// pattern.
func (s *Service) databases() layeredIndex {
	if s.Databases == nil {
		return nil
	}
	return databaseResources{s.Databases}
}

func (s *Service) keyValues() layeredIndex {
	if s.KeyValues == nil {
		return nil
	}
	return keyValueResources{s.KeyValues}
}

func (s *Service) envGroups() resourceIndex {
	if s.EnvGroups == nil {
		return nil
	}
	return envGroupResources{s.EnvGroups}
}

func (s *Service) sandboxGroups() resourceIndex {
	if s.SandboxGroups == nil {
		return nil
	}
	return sandboxGroupResources{s.SandboxGroups}
}

// idsByEnvironment lists every member idx knows about in workspaceID once and
// buckets the ids by the environment each currently belongs to. One listing
// serves EVERY environment in the workspace, which is what lets List enrich N
// environments with a single call per member kind instead of one per
// environment. Members belonging to no environment (empty environmentID) are
// dropped.
func idsByEnvironment(ctx context.Context, idx resourceIndex, workspaceID string) (map[string][]string, error) {
	if idx == nil {
		return nil, nil
	}
	rs, err := idx.list(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	byEnv := map[string][]string{}
	for _, r := range rs {
		if r.environmentID != "" {
			byEnv[r.environmentID] = append(byEnv[r.environmentID], r.id)
		}
	}
	return byEnv, nil
}

// List returns every environment under a project, each with its current
// service/database/key-value membership.
func (s *Service) List(ctx context.Context, projectID string) ([]EnvironmentView, error) {
	p, err := s.authorizeEnvironmentsList(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return s.listFetched(ctx, p)
}

// authorizeEnvironmentsList is List's head: it authorizes can_view on the
// acting workspace and the project's own workspace before any filter argument
// is judged, returning the project the fetched tail reads. Adapters run it
// before judging the limit so an unauthorized caller reads the authz refusal,
// never the limit's 400. The verbs are explicit so every path audits as
// environments.List, as the s.List call recorded.
func (s *Service) authorizeEnvironmentsList(ctx context.Context, projectID string) (store.Project, error) {
	if err := s.AuthorizeAs(ctx, "environments.List", core.RelCanView); err != nil {
		return store.Project{}, err
	}
	return s.requireProjectAs(ctx, "environments.List", core.RelCanView, projectID)
}

// requireProjectAs is requireProject with an explicit audit verb, for heads
// that authorize before judging arguments: it fetches the project and
// authorizes it against its own workspace exactly as requireProject does.
func (s *Service) requireProjectAs(ctx context.Context, verb, relation, projectID string) (store.Project, error) {
	if s.Store == nil {
		return store.Project{}, ErrEnvironmentsUnavailable
	}
	p, err := s.Store.GetProject(ctx, projectID)
	if err != nil {
		return store.Project{}, store.MapError(err)
	}
	if err := s.AuthorizeOnOwnerAs(ctx, verb, relation, p.TenantID, "project"); err != nil {
		return store.Project{}, err
	}
	return p, nil
}

// listFetched reads every environment under the already-authorized project p,
// each with its current service/database/key-value membership: List for a
// caller the adapter already authorized (authorizeEnvironmentsList).
func (s *Service) listFetched(ctx context.Context, p store.Project) ([]EnvironmentView, error) {
	rows, err := s.Store.ListEnvironments(ctx, p.ID)
	if err != nil {
		return nil, store.MapError(err)
	}
	if len(rows) == 0 {
		// Nothing to enrich: skip the workspace-wide member scans, which the
		// CLI otherwise pays once per project it lists (w8/m113).
		return []EnvironmentView{}, nil
	}
	// Fetch each tenant-wide membership scan once and index by environment,
	// rather than re-issuing ListPostgres/ListKeyValues per row below — every
	// environment in this project shares the same underlying Database/KeyValue
	// population.
	dbsByEnv, kvsByEnv, groupsByEnv, err := s.membersByEnvironment(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	servicesByEnv := make(map[string][]string, len(rows))
	for _, e := range rows {
		sids, err := s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID)
		if err != nil {
			return nil, err
		}
		servicesByEnv[e.ID] = sids
	}
	proxied := s.proxiedDomainsByEnvironment(ctx, p.TenantID, rows, servicesByEnv)
	out := make([]EnvironmentView, 0, len(rows))
	for _, e := range rows {
		v := toView(e, servicesByEnv[e.ID], dbsByEnv[e.ID], kvsByEnv[e.ID], groupsByEnv[e.ID])
		v.IPAllowListProxiedDomains = proxied[e.ID]
		out = append(out, v)
	}
	return out, nil
}

// ListWorkspace returns every Environment in an explicitly authorized
// workspace. Both rows and service membership are fetched in batches, while
// the label-backed resource scans remain one-per-kind for the whole workspace.
// This is the backend for the dashboard's one-shot scope index.
func (s *Service) ListWorkspace(ctx context.Context, workspaceID string) ([]EnvironmentView, error) {
	workspaceID, err := s.authorizeWorkspaceEnvironmentsList(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return s.listWorkspaceFetched(ctx, workspaceID)
}

// authorizeWorkspaceEnvironmentsList is ListWorkspace's head: it authorizes
// can_view on the named workspace before any filter argument is judged,
// returning the resolved workspace the fetched tail reads. Adapters run it
// before judging the limit so an unauthorized caller reads the authz refusal,
// never the limit's 400. The verb is explicit so every path audits as
// environments.ListWorkspace, as the s.ListWorkspace call recorded.
func (s *Service) authorizeWorkspaceEnvironmentsList(ctx context.Context, workspaceID string) (string, error) {
	return s.AuthorizeWorkspaceAs(ctx, "environments.ListWorkspace", core.RelCanView, workspaceID)
}

// listWorkspaceFetched reads every environment in the already-authorized
// workspace: ListWorkspace for a caller the adapter already authorized
// (authorizeWorkspaceEnvironmentsList).
func (s *Service) listWorkspaceFetched(ctx context.Context, workspaceID string) ([]EnvironmentView, error) {
	if s.Store == nil {
		return nil, ErrEnvironmentsUnavailable
	}
	rows, err := s.Store.ListWorkspaceEnvironments(ctx, workspaceID)
	if err != nil {
		return nil, store.MapError(err)
	}
	if len(rows) == 0 {
		return []EnvironmentView{}, nil
	}
	servicesByEnv, err := s.Store.ListWorkspaceEnvironmentServices(ctx, workspaceID)
	if err != nil {
		return nil, store.MapError(err)
	}
	dbsByEnv, kvsByEnv, groupsByEnv, err := s.membersByEnvironment(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	proxied := s.proxiedDomainsByEnvironment(ctx, workspaceID, rows, servicesByEnv)
	out := make([]EnvironmentView, 0, len(rows))
	for _, e := range rows {
		v := toView(e, servicesByEnv[e.ID], dbsByEnv[e.ID], kvsByEnv[e.ID], groupsByEnv[e.ID])
		v.IPAllowListProxiedDomains = proxied[e.ID]
		out = append(out, v)
	}
	return out, nil
}

// Get returns a single environment by id.
func (s *Service) Get(ctx context.Context, id string) (EnvironmentView, error) {
	ctx, e, err := s.viewableEnvironment(ctx, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	return s.toFullView(ctx, e)
}

// OwnerWorkspace returns the workspace that owns environment id, under exactly the
// scoping and authorization Get applies. It is for a caller that only needs to
// place another resource in the environment: Get also composes the full view,
// which lists every database, Key Value and env group of the workspace to
// report membership the caller would discard (w4/m206).
func (s *Service) OwnerWorkspace(ctx context.Context, id string) (string, error) {
	_, e, err := s.viewableEnvironment(ctx, id)
	return e.TenantID, err
}

// viewableEnvironment is Get's scoping and authorization without the view: the
// environment-scoped context and the environment.
func (s *Service) viewableEnvironment(ctx context.Context, id string) (context.Context, store.Environment, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return ctx, store.Environment{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return ctx, store.Environment{}, err
	}
	e, err := s.requireEnvironment(ctx, core.RelCanView, id)
	return ctx, e, err
}

// Create creates a new environment under the named project, authorized once in
// the project's own workspace (scopeProject).
// Its one CreateEnvironmentEvent is written once the environment exists,
// naming it, as CreateWithACL's is (w4/m321 t012).
func (s *Service) Create(ctx context.Context, projectID, name string) (EnvironmentView, error) {
	ctx, err := s.scopeProject(ctx, projectID)
	if err != nil {
		return EnvironmentView{}, err
	}
	deferred := core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(deferred, core.RelCanCreate); err != nil {
		return EnvironmentView{}, err
	}
	p, err := s.actingProject(deferred, core.RelCanCreate, projectID)
	if err != nil {
		return EnvironmentView{}, err
	}
	name, err = validateEnvironmentName(name)
	if err != nil {
		return EnvironmentView{}, err
	}
	e, err := s.create(ctx, p, name)
	if err != nil {
		return EnvironmentView{}, err
	}
	v := newView(e)
	s.RecordAllowedWrite(ctx, "environments.Create", core.RelCanCreate, e.TenantID, core.EnvironmentTarget(v.ID), v.Name)
	return v, nil
}

// CreateWithACL creates an environment and its optional protected-environment
// ACL in one cross-surface verb, authorized in the project's own workspace as
// Create is. Validation happens before the row is written, so malformed
// status/CIDR input cannot leave an orphan environment.
func (s *Service) CreateWithACL(ctx context.Context, req CreateEnvironmentRequest) (EnvironmentView, error) {
	relation := core.EnvironmentCreateGate(req.access()).Relation()
	// One CreateEnvironmentEvent, once the environment exists: a create
	// refused by validation, the quota or a name conflict records only a
	// denial, if any (w4/m321).
	v, workspaceID, err := s.createWithACL(core.WithDeferredAllowedWriteAudit(ctx), req)
	if err != nil {
		return EnvironmentView{}, err
	}
	s.RecordAllowedWrite(ctx, "environments.CreateWithACL", relation, workspaceID, core.EnvironmentTarget(v.ID), v.Name)
	return v, nil
}

func (s *Service) createWithACL(ctx context.Context, req CreateEnvironmentRequest) (EnvironmentView, string, error) {
	ctx, err := s.scopeProject(ctx, req.ProjectID)
	if err != nil {
		return EnvironmentView{}, "", err
	}
	// The verb's one gate, so a denied caller leaves no environment behind.
	// Protecting or isolating the environment is an Admin's (round-5 finding
	// 12); its inbound IP rules are a Developer's, as on Render (w6/m1175). A
	// create that states the defaults, as Render's Terraform provider does for
	// every environment, asks nothing more than a bare one (w9/106).
	hasACL := req.hasACL()
	gate := core.EnvironmentCreateGate(req.access())
	relation := gate.Relation()
	if err := s.Authorize(ctx, relation); err != nil {
		return EnvironmentView{}, "", err
	}
	if gate != core.EnvironmentGateNone {
		if err := s.AuthorizeExportClass(ctx); err != nil {
			return EnvironmentView{}, "", err
		}
	}
	if req.ProjectID == "" {
		return EnvironmentView{}, "", fmt.Errorf("%w: projectId: is required", core.ErrBadRequest)
	}
	p, err := s.actingProject(ctx, relation, req.ProjectID)
	if err != nil {
		return EnvironmentView{}, "", err
	}
	if relation == core.RelCanManage {
		if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(p.TenantID)); err != nil {
			return EnvironmentView{}, "", err
		}
	}
	name, err := validateEnvironmentName(req.Name)
	if err != nil {
		return EnvironmentView{}, "", err
	}
	req.Name = name
	if req.invalid != nil {
		return EnvironmentView{}, "", req.invalid
	}
	if req.ProtectedStatus == "" {
		req.ProtectedStatus = ProtectedStatusUnprotected
	}
	if hasACL {
		if err := validateACL(req.ProtectedStatus, req.IPAllowList); err != nil {
			return EnvironmentView{}, "", err
		}
	}
	if err := s.RequireEnvironmentProtection(ctx, p.TenantID, req.ProtectedStatus == ProtectedStatusProtected, false); err != nil {
		return EnvironmentView{}, "", err
	}
	if err := s.RequireNetworkIsolation(ctx, p.TenantID, req.NetworkIsolationEnabled, false); err != nil {
		return EnvironmentView{}, "", err
	}
	if req.IPAllowList != nil {
		if err := s.RequireInboundIPRules(ctx, p.TenantID, req.IPAllowList, core.DefaultEnvironmentAllowList()); err != nil {
			return EnvironmentView{}, "", err
		}
	}
	e, err := s.create(ctx, p, req.Name)
	if err != nil {
		return EnvironmentView{}, "", err
	}
	if !hasACL {
		return newView(e), p.TenantID, nil
	}
	// An ACL without a list keeps the seeded allow-all rules: written, a nil
	// list is an explicit deny-all, which an isolation-only create never asked
	// for (and which would also dodge the Scale-plan rule gate above).
	patch := store.EnvironmentACLPatch{ProtectedStatus: &req.ProtectedStatus, NetworkIsolationEnabled: &req.NetworkIsolationEnabled, Passed: &gate}
	if req.IPAllowList != nil {
		patch.IPAllowList = &req.IPAllowList
	}
	_, after, err := s.Store.UpdateEnvironmentACL(ctx, e.ID, patch)
	if err != nil {
		return EnvironmentView{}, "", store.MapError(err)
	}
	v, err := s.enforceACL(ctx, after, after.NetworkIsolationEnabled)
	return v, p.TenantID, err
}

// create is the post-authorization create body shared by Create and
// CreateWithACL. It returns the store row rather than a view because
// CreateWithACL's second phase (enforceACL) needs the row, and because a
// brand-new environment id cannot yet be referenced by any
// service/database/key-value/env group — so Create composes its view with
// newView instead of paying for view's membership fetches (matching
// projects.Service.Create's own membership-free toView(p)).
func (s *Service) create(ctx context.Context, p store.Project, name string) (store.Environment, error) {
	// codex-security round 12, finding 5: direct creates share the Blueprint
	// grouping quota, counted against the project's OWN workspace. The limits
	// and the insert are one transaction when the store offers the runner; a
	// store without it falls back to the plain create (test fakes) — the
	// production store always has it.
	if runner, ok := s.Store.(groupingQuotaStore); ok {
		var e store.Environment
		err := runner.RunGroupingTx(ctx, func(g store.GroupingStore) error {
			_, environments, err := g.CountWorkspaceGroupings(ctx, p.TenantID)
			if err != nil {
				return err
			}
			if s.MaxGroupings > 0 && environments >= s.MaxGroupings {
				return core.NewConflictError("BLUEPRINT_GROUPING_LIMIT",
					fmt.Sprintf("workspace already has the maximum number of environments (%d); remove unused environments or raise the limit", s.MaxGroupings),
					map[string]any{"ownerId": p.TenantID, "limit": s.MaxGroupings})
			}
			if err := s.requireProjectEnvironmentCapacity(ctx, p, g, g.ListEnvironments); err != nil {
				return err
			}
			e, err = g.CreateEnvironment(ctx, p.ID, p.TenantID, name)
			return err
		})
		if err != nil {
			return store.Environment{}, conflictOrMapError(err, name)
		}
		return e, nil
	}
	if err := s.requireProjectEnvironmentCapacity(ctx, p, s.Plans, s.Store.ListEnvironments); err != nil {
		return store.Environment{}, err
	}
	e, err := s.Store.CreateEnvironment(ctx, p.ID, p.TenantID, name)
	if err != nil {
		return store.Environment{}, conflictOrMapError(err, name)
	}
	return e, nil
}

// requireProjectEnvironmentCapacity applies the plan's environments-per-project
// cap (Hobby: two) to p's next environment, reading through plans and list.
func (s *Service) requireProjectEnvironmentCapacity(ctx context.Context, p store.Project, plans core.WorkspacePlanReader, list func(context.Context, string) ([]store.Environment, error)) error {
	plan, ok, err := s.WorkspacePlanFrom(ctx, plans, p.TenantID)
	if err != nil || !ok {
		return err
	}
	existing, err := list(ctx, p.ID)
	if err != nil {
		return err
	}
	return core.EnvironmentCapacityRefusal(plan, len(existing))
}

// conflictOrMapError names the attempted environment name on a duplicate-name
// conflict — the store's own classify() has no name to put in "environment:
// already exists" (w6/m49) — and otherwise falls through to store.MapError.
func conflictOrMapError(err error, name string) error {
	if errors.Is(err, store.ErrConflict) {
		return core.NewConflictError("CONFLICT",
			fmt.Sprintf("an environment named %q already exists in this project", name), nil)
	}
	return store.MapError(err)
}

// Rename renames an environment. In a protected environment changing the name
// requires a fresh workspace-manage check (render.com/docs/team-members
// "Modify/delete environments", w6/m815); re-sending the current name stays
// can_create.
func (s *Service) Rename(ctx context.Context, id, name string) (EnvironmentView, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	authCtx := core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeTarget(authCtx, core.RelCanCreate, core.EnvironmentTarget(ids.EnvironmentPublicID(id))); err != nil {
		return EnvironmentView{}, err
	}
	e, err := s.requireEnvironment(authCtx, core.RelCanCreate, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	name, err = validateEnvironmentName(name)
	if err != nil {
		return EnvironmentView{}, err
	}
	if e.Name == name {
		return s.toFullView(ctx, e)
	}
	relation := core.RelCanCreate
	if e.AdminManaged() {
		relation = core.RelCanManage
		if err := s.authorizeProtectedModify(authCtx, "environments.Rename", e); err != nil {
			return EnvironmentView{}, err
		}
	}
	if err := s.Store.RenameEnvironment(ctx, e.ID, name); err != nil {
		// A rename onto a taken name answers like a create does (w4/155).
		return EnvironmentView{}, conflictOrMapError(err, name)
	}
	e.Name = name
	if !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, "environments.Rename", relation, e.TenantID, environmentTarget(e), e.Name)
	}
	return s.toFullView(ctx, e)
}

// Update applies a partial update (Render's PATCH /environments/{id}
// semantics — only fields set in patch change; everything else is left
// alone) in one fetch, replacing the REST adapter's former
// sequence of independently-authorized Rename/Get/SetACL calls. A rename and
// an ACL change in the same patch are judged together against the one fetched
// row, on the values the patch would leave; the ACL half then writes only the
// settings the patch names (applyACL), so an update of another one at the same
// moment is kept (w34-routine/632).
func (s *Service) Update(ctx context.Context, id string, patch EnvironmentPatch) (EnvironmentView, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	hasACL := patch.hasACL()
	// The allowed rows wait for the writes: a rename's own, and one per access
	// setting the patch changed (w9/m449). A refusal records at once.
	authCtx := core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(authCtx, core.RelCanCreate); err != nil {
		return EnvironmentView{}, err
	}
	e, err := s.requireEnvironment(authCtx, core.RelCanCreate, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	if patch.Name == nil && !hasACL {
		return EnvironmentView{}, fmt.Errorf("%w: nothing to update: set name or an access rule", core.ErrBadRequest)
	}
	// Every authorization check runs before input validation and before any
	// write, so an unauthorized caller never gets 400 and a refused patch
	// changes nothing (w31/276, w34-routine/233, w34-routine/234).
	gate, err := s.authorizePatch(authCtx, e, patch)
	if err != nil {
		return EnvironmentView{}, err
	}
	relation := gate.Relation()
	next := patch.acl().Apply(e)
	name := ""
	if patch.Name != nil {
		trimmed, err := validateEnvironmentName(*patch.Name)
		if err != nil {
			return EnvironmentView{}, err
		}
		name = trimmed
	}
	if hasACL {
		if err := validateACL(next.ProtectedStatus, next.IPAllowList); err != nil {
			return EnvironmentView{}, err
		}
	}
	if patch.IPAllowList != nil {
		if err := s.RequireInboundIPRules(ctx, e.TenantID, *patch.IPAllowList, e.IPAllowList); err != nil {
			return EnvironmentView{}, err
		}
	}
	if err := s.requireACLPlan(ctx, e, next.ProtectedStatus, next.NetworkIsolationEnabled); err != nil {
		return EnvironmentView{}, err
	}
	if patch.Name != nil && name != e.Name {
		if err := s.Store.RenameEnvironment(ctx, e.ID, name); err != nil {
			return EnvironmentView{}, conflictOrMapError(err, name)
		}
		e.Name = name
		if !core.DefersAllowedWriteAudit(ctx) {
			s.RecordAllowedWrite(ctx, "environments.Update", relation, e.TenantID, environmentTarget(e), e.Name)
		}
	}
	if !hasACL {
		return s.toFullView(ctx, e)
	}
	v, err := s.applyACL(ctx, gate, e, patch.acl())
	if errors.Is(err, store.ErrEnvironmentRestricted) {
		return s.Update(ctx, id, patch) // judged again on the row as it is now
	}
	return v, err
}

// authorizePatch asks of a caller who holds can_create what patch asks beyond
// it on e, and returns the gate passed. Changing a protected environment's name
// takes the Admin check its settings take, answering
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED (render.com/docs/team-members,
// w6/m815); re-sending the current name asks nothing.
func (s *Service) authorizePatch(ctx context.Context, e store.Environment, patch EnvironmentPatch) (core.EnvironmentGate, error) {
	if patch.Name != nil && strings.TrimSpace(*patch.Name) != e.Name && e.AdminManaged() {
		return core.EnvironmentGateAdmin, s.authorizeProtectedModify(ctx, "environments.Update", e)
	}
	if !patch.hasACL() {
		return core.EnvironmentGateNone, nil
	}
	gate, err := s.authorizeACLChange(ctx, "environments.Update", e, patch.acl())
	if err != nil {
		return gate, err
	}
	return gate, s.authorizeGate(ctx, min(gate, core.EnvironmentGateClass), e.TenantID)
}

// authorizeACLChange asks the role that patch's change of e's access settings
// asks beyond can_create (core.EnvironmentAccess.ChangeGate), and returns the
// gate, whose credential class is the caller's to ask. Protection and network isolation are an Admin's, as is every setting
// of a protected environment (round-5 finding 12); the inbound IP rules of any
// other are a Developer's, as on Render (w6/m1175). Re-sending the settings an
// unprotected environment has, as Render's Terraform provider does on every
// update, needs no Admin (w9/106). A refusal records its denial under verb, and
// on a protected environment is the one its rename answers.
func (s *Service) authorizeACLChange(ctx context.Context, verb string, e store.Environment, patch store.EnvironmentACLPatch) (core.EnvironmentGate, error) {
	gate := e.Access().ChangeGate(patch.Apply(e).Access())
	if gate != core.EnvironmentGateAdmin {
		return gate, nil
	}
	err := s.AuthorizeOnAs(ctx, verb, core.RelCanManage, core.WorkspaceObject(e.TenantID))
	if e.AdminManaged() {
		err = core.ProtectedAdminError(e.ID, core.VerbModifyEnvironment, err)
	}
	return gate, err
}

// ProjectMemberClearer adapts Service to the projects feature's
// EnvironmentIndex seam (satisfied structurally — this package never imports
// projects), mirroring apps.WorkspacePurger's shape: an internal system
// operation invoked after the calling verb (projects.Service.SetServices/
// Delete) has already authorized, with no separate caller identity of its
// own to check against — never call s.Authorize/AuthorizeOn in these methods
// (w4/m32).
type ProjectMemberClearer struct{ *Service }

// ClearServiceEnvironmentLayer clears the environment-projected fields
// (core.LabelNetworkIsolation, spec.environmentIPAllowList) on every named
// App CR, with no environment row involved — the seam projects.Service uses
// when a service leaving its project also carries a stale
// apps.environment_id: the store NULLs the column, but nothing else re-syncs
// the already-existing k8s CR after that raw write, and environments' own
// verbs never see the departure (the app already dropped out of
// ListEnvironmentServices by the time this runs).
func (c *ProjectMemberClearer) ClearServiceEnvironmentLayer(ctx context.Context, serviceIDs []string) error {
	return c.syncServiceLayers(ctx, store.Environment{}, serviceIDs, nil, nil)
}

// ClearMembersForProject clears the environment-projected layer from every
// member (App, Database, KeyValue, environment group) of every environment
// under projectID — the seam projects.Service.DeleteIfEmpty uses BEFORE the
// project row is deleted, while the environment rows this needs to enumerate
// still exist. The DB cascade (environments.project_id ON DELETE CASCADE, then
// apps.environment_id ON DELETE SET NULL transitively) already leaves the
// store rows consistent on its own; only the k8s CRs need this explicit
// fan-out.
func (c *ProjectMemberClearer) ClearMembersForProject(ctx context.Context, projectID string) error {
	return c.clearProjectMembers(ctx, projectID, false)
}

// ProjectSandboxGroups lists the non-default sandbox group IDs placed in any
// environment of projectID when SandboxGroupDeleter is wired, for
// projects.Service.Delete's scoped API-key cascade preflight (w22/044).
func (c *ProjectMemberClearer) ProjectSandboxGroups(ctx context.Context, projectID string) ([]string, error) {
	if c.Store == nil || c.SandboxGroups == nil || c.SandboxGroupDeleter == nil {
		return nil, nil
	}
	envs, err := c.Store.ListEnvironments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	_, nonDefault, err := c.sandboxGroupsIn(ctx, envs...)
	return nonDefault, err
}

// ClearMembersAndDeleteSandboxGroupsForProject preflights what deleting each of
// projectID's environments asks and the default sandbox group refusal across
// them, deletes any non-default sandbox groups in them through
// SandboxGroupDeleter (w22/044), and then clears environment memberships.
// Plain (non-deferred) ctx is passed in so each DeleteGroup records its own
// audit/authz while ACL checks and member clears defer allowed writes.
func (c *ProjectMemberClearer) ClearMembersAndDeleteSandboxGroupsForProject(ctx context.Context, projectID string) error {
	return c.clearProjectMembers(ctx, projectID, true)
}

// AuthorizeProjectEnvironmentDeletes asks what deleting each environment under
// projectID asks (authorizeACLBearingMutationAs) ahead of state checks such as
// PROJECT_NOT_EMPTY or default_sandbox_group_not_deletable, recording a denied
// audit row under verb so a Developer receives 403 for a protected one instead
// of leaking occupancy or sandbox-group placement (w31/493).
func (c *ProjectMemberClearer) AuthorizeProjectEnvironmentDeletes(ctx context.Context, verb, projectID string) error {
	if c.Store == nil {
		return nil
	}
	envs, err := c.Store.ListEnvironments(ctx, projectID)
	if err != nil {
		return err
	}
	for _, e := range envs {
		if err := c.authorizeACLBearingMutationAs(ctx, verb, e); err != nil {
			return err
		}
	}
	return nil
}

// OccupiedEnvironment returns the public id of the first environment under
// projectID, in the project's order, that holds a resource (including sandbox
// groups, w22/044), or "" when every one is empty — Render's precondition for
// deleting a project (w8/188). It reads membership only; the caller (the REST
// delete) has already authorized the project.
func (c *ProjectMemberClearer) OccupiedEnvironment(ctx context.Context, projectID string) (string, error) {
	if c.Store == nil {
		return "", nil
	}
	envs, err := c.Store.ListEnvironments(ctx, projectID)
	if err != nil {
		return "", err
	}
	for _, e := range envs {
		v, err := c.toFullView(ctx, e)
		if err != nil {
			return "", err
		}
		occupied, err := c.environmentOccupied(ctx, e, v)
		if err != nil {
			return "", err
		}
		if occupied {
			return v.ID, nil
		}
	}
	return "", nil
}

func (s *Service) clearProjectMembers(ctx context.Context, projectID string, deleteSandboxGroups bool) error {
	if s.Store == nil {
		return nil
	}
	envs, err := s.Store.ListEnvironments(ctx, projectID)
	if err != nil {
		return err
	}
	deferred := core.WithDeferredAllowedWriteAudit(ctx)
	// Refuse the whole cascade before its first write when any child already
	// requires permission the caller lacks, or holds the workspace's default
	// sandbox group (w22/030). Cleanup still rechecks permission because
	// authorization can change after this preflight, and the store refuses the
	// default group again under the environments' locks.
	for _, e := range envs {
		if err := s.authorizeACLBearingMutation(deferred, e); err != nil {
			return err
		}
	}
	hasDefault, nonDefault, err := s.sandboxGroupsIn(ctx, envs...)
	if err != nil {
		return err
	}
	if hasDefault {
		return core.ContainsDefaultSandboxGroup("project", projectID)
	}
	if deleteSandboxGroups && len(nonDefault) > 0 && s.SandboxGroupDeleter != nil {
		if err := s.deleteSandboxGroups(ctx, envs[0].TenantID, "project", projectID, nonDefault); err != nil {
			return err
		}
	}
	// Datastores keep the project here: the project's delete deletes them,
	// or takes them out of it, next.
	for _, e := range envs {
		if err := s.clearEnvironmentMembers(deferred, e, false); err != nil {
			return err
		}
	}
	return nil
}

// Delete deletes the environment's services, datastores, and non-default
// sandbox groups (Render: "Deleting an environment deletes all of its
// associated services", w4/m264, w6/m290, w22/044), then clears the remaining
// members' environment membership and inherited rules before removing the
// environment. Env groups are detached, not deleted. An environment holding
// the workspace's default sandbox group is refused before anything is deleted,
// as Render refuses it (w22/030).
func (s *Service) Delete(ctx context.Context, id string) error {
	ctx, e, err := s.authorizedForDelete(ctx, "environments.Delete", id)
	if err != nil {
		return err
	}
	if err := s.deleteEnvironment(ctx, e, true); err != nil {
		return err
	}
	s.RecordAllowedWrite(ctx, "environments.Delete", core.RelCanCreate, e.TenantID, core.EnvironmentTarget(ids.EnvironmentPublicID(e.ID)), e.Name)
	return nil
}

// authorizedForDelete authorizes an environment delete (workspace relation,
// the environment's own relation, and what its access settings ask — for a
// protected one the uncached administrator relation — ahead of every 409 state
// check, w31/488, w31/493) with allowed rows deferred, so the delete records
// one row once it has happened (w4/m321) while any refusal records its denied
// row under verb and leaves state unleaked. The returned context does not
// defer: a cascade's own verbs record as usual. It then refuses a project's
// only environment before anything is deleted, as Render does (w1/181); the
// store's delete refuses it again under the project's lock.
func (s *Service) authorizedForDelete(ctx context.Context, verb, id string) (context.Context, store.Environment, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return ctx, store.Environment{}, err
	}
	deferred := core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(deferred, core.RelCanCreate); err != nil {
		return ctx, store.Environment{}, err
	}
	e, err := s.requireEnvironment(deferred, core.RelCanCreate, id)
	if err != nil {
		return ctx, store.Environment{}, err
	}
	if err := s.authorizeACLBearingMutationAs(deferred, verb, e); err != nil {
		return ctx, store.Environment{}, err
	}
	inProject, err := s.Store.ListEnvironments(ctx, e.ProjectID)
	if err != nil {
		return ctx, store.Environment{}, store.MapError(err)
	}
	if !slices.ContainsFunc(inProject, func(o store.Environment) bool { return o.ID != e.ID }) {
		return ctx, store.Environment{}, lastEnvironmentError(ids.EnvironmentPublicID(e.ID))
	}
	return ctx, e, nil
}

func (s *Service) deleteEnvironment(ctx context.Context, e store.Environment, deleteServices bool) error {
	var doomed, doomedPostgres, doomedKeyValues, doomedSandboxGroups []string
	var hasDefaultSandboxGroup bool
	if deleteServices {
		var err error
		if s.Services != nil {
			if doomed, err = s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID); err != nil {
				return err
			}
		}
		if idx := s.databases(); idx != nil && s.PostgresDeleter != nil {
			if doomedPostgres, err = listEnvironmentMemberIDs(ctx, idx, e); err != nil {
				return err
			}
		}
		if idx := s.keyValues(); idx != nil && s.KeyValueDeleter != nil {
			if doomedKeyValues, err = listEnvironmentMemberIDs(ctx, idx, e); err != nil {
				return err
			}
		}
		if s.SandboxGroups != nil {
			var nonDefault []string
			hasDefaultSandboxGroup, nonDefault, err = s.sandboxGroupsIn(ctx, e)
			if err != nil {
				return err
			}
			if s.SandboxGroupDeleter != nil {
				doomedSandboxGroups = nonDefault
			}
		}
		// Scoped API-key cascade preflight (w31/059, w22/044): a
		// projects:read_write-only key may delete an empty environment, never
		// cascade-delete services, datastores, or sandbox groups without the
		// matching resource-family write grants.
		var needed []core.KeyAction
		if len(doomed) > 0 {
			needed = append(needed, core.KeyServicesManage)
		}
		if len(doomedPostgres) > 0 {
			needed = append(needed, core.KeyPostgresManage)
		}
		if len(doomedKeyValues) > 0 {
			needed = append(needed, core.KeyKeyValueManage)
		}
		if len(doomedSandboxGroups) > 0 {
			needed = append(needed, core.KeySandboxesGroups)
		}
		if err := s.RequireMissingKeyGrants(ctx, needed...); err != nil {
			return err
		}
	} else {
		var err error
		hasDefaultSandboxGroup, _, err = s.sandboxGroupsIn(ctx, e)
		if err != nil {
			return err
		}
	}
	if hasDefaultSandboxGroup {
		return core.ContainsDefaultSandboxGroup("environment", ids.EnvironmentPublicID(e.ID))
	}
	// The delete is judged again ahead of its first write, on the environment as
	// it is now: an Admin may have protected it since authorizedForDelete. The
	// membership clear below judges it itself.
	e, err := s.Store.GetEnvironment(ctx, e.ID)
	if err != nil {
		return store.MapError(err)
	}
	if deleteServices {
		if err := s.authorizeACLBearingMutation(core.WithDeferredAllowedWriteAudit(ctx), e); err != nil {
			return err
		}
		// Datastores and non-default sandbox groups go before the membership
		// clear: a failed delete leaves them in the environment, so a retry
		// still finds them.
		if err := s.deleteDatastores(ctx, doomedPostgres, doomedKeyValues); err != nil {
			return err
		}
		if err := s.deleteSandboxGroups(ctx, e.TenantID, "environment", ids.EnvironmentPublicID(e.ID), doomedSandboxGroups); err != nil {
			return err
		}
	}
	// The membership clear is part of this delete, which records its own row
	// once it lands; each datastore and service delete records its own event
	// (w4/m321). A datastore it does not delete leaves the project with the
	// environment (w1/m764).
	if err := s.clearEnvironmentMembers(core.WithDeferredAllowedWriteAudit(ctx), e, true); err != nil {
		return err
	}
	// A failure leaves the environment row, so a retry finishes the teardown.
	// A service deleted before it keeps its row (core.RunHeld).
	for _, name := range doomed {
		if err := core.RunHeld(ctx, func(ctx context.Context) error { return s.Services.Delete(ctx, name) }); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
	}
	// The row's delete takes any service still in it out of the project too.
	if err := s.Store.DeleteEnvironment(ctx, e.ID); err != nil {
		if errors.Is(err, store.ErrLastEnvironment) {
			return lastEnvironmentError(ids.EnvironmentPublicID(e.ID))
		}
		if errors.Is(err, store.ErrContainsDefaultSandboxGroup) {
			return core.ContainsDefaultSandboxGroup("environment", ids.EnvironmentPublicID(e.ID))
		}
		return store.MapError(err)
	}
	// An isolated environment's boundary goes with it, now rather than at the
	// next namespace resync (w4/m342).
	if e.NetworkIsolationEnabled {
		return s.EnforceEnvironmentIsolation(ctx, e.TenantID)
	}
	return nil
}

// sandboxGroupsIn lists the sandbox groups currently placed in any of envs,
// reporting whether any is the workspace's default group and returning the
// non-default group ids in store order.
func (s *Service) sandboxGroupsIn(ctx context.Context, envs ...store.Environment) (hasDefault bool, nonDefault []string, err error) {
	if s.SandboxGroups == nil || len(envs) == 0 {
		return false, nil, nil
	}
	groups, err := s.SandboxGroups.SandboxGroups(ctx, envs[0].TenantID)
	if err != nil {
		return false, nil, err
	}
	for _, g := range groups {
		if !slices.ContainsFunc(envs, func(e store.Environment) bool { return e.ID == g.EnvironmentID }) {
			continue
		}
		if g.IsDefault {
			hasDefault = true
		} else {
			nonDefault = append(nonDefault, g.ID)
		}
	}
	return hasDefault, nonDefault, nil
}

// deleteSandboxGroups deletes the enumerated non-default sandbox groups
// through SandboxGroupDeleter (sandbox.Service.DeleteGroup), as Render's
// environment and project deletes do (w22/044). A group concurrently deleted
// is ignored; one concurrently made default maps to Render's environment or
// project refusal.
func (s *Service) deleteSandboxGroups(ctx context.Context, workspaceID, kind, id string, groupIDs []string) error {
	if len(groupIDs) == 0 || s.SandboxGroupDeleter == nil {
		return nil
	}
	if err := s.RequireMissingKeyGrants(ctx, core.KeySandboxesGroups); err != nil {
		return err
	}
	wsCtx := core.WithWorkspace(ctx, workspaceID)
	// Each group's delete keeps its own row when this delete fails later.
	deleteGroup := core.HeldVerb(s.SandboxGroupDeleter.DeleteGroup)
	for _, groupID := range groupIDs {
		err := deleteGroup(wsCtx, groupID)
		if err == nil || errors.Is(err, core.ErrNotFound) {
			continue
		}
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == core.DefaultSandboxGroupNotDeletableCode {
			return core.ContainsDefaultSandboxGroup(kind, id)
		}
		return err
	}
	return nil
}

// environmentOccupied reports whether e holds any resource — including sandbox
// groups, which Render's environment view does not list but Render's REST
// DELETE /v1/environments/{id} refuses as occupied (w22/044).
func (s *Service) environmentOccupied(ctx context.Context, e store.Environment, v EnvironmentView) (bool, error) {
	if EnvironmentOccupied(v) {
		return true, nil
	}
	hasDefault, nonDefault, err := s.sandboxGroupsIn(ctx, e)
	if err != nil {
		return false, err
	}
	return hasDefault || len(nonDefault) > 0, nil
}

func listEnvironmentMemberIDs(ctx context.Context, idx resourceIndex, e store.Environment) ([]string, error) {
	var ids []string
	err := forEachMember(ctx, idx, e, func(_ context.Context, id string) error {
		ids = append(ids, id)
		return nil
	})
	return ids, err
}

// deleteDatastores deletes the enumerated Postgres and Key Value members
// through their own delete verbs. A kind whose deleter is nil was not
// enumerated and is left for the membership clear to ungroup.
func (s *Service) deleteDatastores(ctx context.Context, postgresIDs, keyValueIDs []string) error {
	if len(postgresIDs) > 0 && s.PostgresDeleter != nil {
		if err := deleteMemberIDs(ctx, postgresIDs, s.PostgresDeleter.DeletePostgres); err != nil {
			return err
		}
	}
	if len(keyValueIDs) > 0 && s.KeyValueDeleter != nil {
		return deleteMemberIDs(ctx, keyValueIDs, s.KeyValueDeleter.DeleteKeyValue)
	}
	return nil
}

// deleteMemberIDs runs each delete under a held-rows buffer of its own, so a
// datastore deleted before a later failure keeps its row (core.HeldVerb).
func deleteMemberIDs(ctx context.Context, ids []string, del func(context.Context, string) error) error {
	fn := ignoreNotFound(core.HeldVerb(del))
	for _, id := range ids {
		if err := fn(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func ignoreNotFound(del func(context.Context, string) error) func(context.Context, string) error {
	return func(ctx context.Context, id string) error {
		if err := del(ctx, id); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
		return nil
	}
}

// DeleteIfEmpty is Render's delete (w8/188): the environment must hold no
// resources, otherwise the caller gets a 409 and nothing changes. Authorization
// is Delete's, ahead of the occupancy answer.
func (s *Service) DeleteIfEmpty(ctx context.Context, id string) error {
	ctx, e, err := s.authorizedForDelete(ctx, "environments.DeleteIfEmpty", id)
	if err != nil {
		return err
	}
	v, err := s.toFullView(ctx, e)
	if err != nil {
		return err
	}
	occupied, err := s.environmentOccupied(ctx, e, v)
	if err != nil {
		return err
	}
	if occupied {
		return notEmptyError(v.ID)
	}
	if err := s.deleteEnvironment(ctx, e, false); err != nil {
		return err
	}
	s.RecordAllowedWrite(ctx, "environments.DeleteIfEmpty", core.RelCanCreate, e.TenantID, core.EnvironmentTarget(v.ID), v.Name)
	return nil
}

// clearEnvironmentMembers clears environment membership and projected rules
// from every current member of e, without touching the
// environment row itself. Shared by Delete (the row disappears right after)
// and clearMembersForProject (w4/m32; the row survives here — only
// projects.Service.Delete's cascade removes it, after every member across
// every child environment has already been cleared). With ungroup, a
// datastore leaves e's project too, as an environment's delete must leave no
// resource in its project without an environment (w1/m764); without it the
// datastore keeps its project for the project's own delete to finish.
func (s *Service) clearEnvironmentMembers(ctx context.Context, e store.Environment, ungroup bool) error {
	// Every caller of this shared teardown inherits what the environment's access
	// settings ask. Keeping the gate here prevents project deletion (and future
	// cascade paths) from bypassing Delete's.
	if err := s.authorizeACLBearingMutation(ctx, e); err != nil {
		return err
	}
	// Env groups go first: their detach is the one step that can still refuse
	// (group authorization, or a link into another environment), so a refusal
	// lands before any App/datastore projection write. Env group writes
	// authorize against the CONTEXT workspace (unlike the Database/KeyValue
	// seams, which resolve it from the resource's own labels), so bind the
	// environment's own workspace before touching them.
	ctx = core.WithWorkspace(ctx, e.TenantID)
	if s.EnvGroups != nil {
		if err := leaveEnvironment(ctx, envGroupTeardown{envGroupResources{s.EnvGroups}}, e, false); err != nil {
			return err
		}
	}
	names, err := s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID)
	if err != nil {
		return err
	}
	// Their rows name e until it is deleted, so nothing is followed here.
	if err := s.stampServices(ctx, names, "", store.MemberRules{}); err != nil {
		return err
	}
	for _, idx := range []resourceIndex{s.databases(), s.keyValues()} {
		if idx == nil {
			continue
		}
		if err := leaveEnvironment(ctx, idx, e, ungroup); err != nil {
			return err
		}
	}
	return nil
}

// leaveEnvironment removes every current idx member of e from it, and with
// ungroup from e's project too.
func leaveEnvironment(ctx context.Context, idx resourceIndex, e store.Environment, ungroup bool) error {
	detach := idx.leave
	if ungroup {
		detach = idx.ungroup
	}
	return forEachMember(ctx, idx, e, func(ctx context.Context, id string) error {
		return detach(ctx, id, e.ID)
	})
}

// forEachMember calls fn for every current idx member of e, stopping at the
// first error.
func forEachMember(ctx context.Context, idx resourceIndex, e store.Environment, fn func(context.Context, string) error) error {
	members, err := idx.list(ctx, e.TenantID)
	if err != nil {
		return err
	}
	for _, member := range members {
		if member.environmentID != e.ID {
			continue
		}
		if err := fn(ctx, member.id); err != nil {
			return err
		}
	}
	return nil
}

// SetServices replaces the full list of services in an environment.
// serviceIDs are the public ids shown by list_services (normally srv-...),
// matching internal/projects.Service.SetServices exactly. Legacy service names
// remain accepted by the store during the stable-id transition. The
// assigned services also join the environment's project, and the ones it
// drops leave it (see store.SetEnvironmentServices). core.LabelNetworkIsolation is synced on
// every affected App CR: cleared on services leaving, set (if the
// environment's networkIsolationEnabled) on services now in it — the
// operator's signal for environment-scoped NetworkPolicy (t004).
func (s *Service) SetServices(ctx context.Context, id string, serviceIDs []string) (EnvironmentView, error) {
	ctx, e, moves, err := s.moveServices(ctx, id, func(ctx context.Context, e store.Environment, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
		return s.Store.SetEnvironmentServices(ctx, e.ID, e.ProjectID, e.TenantID, serviceIDs, exit)
	})
	if err != nil {
		return EnvironmentView{}, err
	}
	sids, err := s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID)
	if err != nil {
		return EnvironmentView{}, err
	}
	// A replacement re-stamps every member, not only the arrivals.
	if err := s.syncServiceLayers(ctx, e, servicesLeaving(moves, e.ID), sids, servicesArriving(moves, e.ID)); err != nil {
		return EnvironmentView{}, err
	}
	if err := s.settle(ctx, e.ID, e.MemberRules()); err != nil {
		return EnvironmentView{}, err
	}
	return s.view(ctx, e, sids)
}

// changeServices adds (add) or removes only the named services, so a member
// another request placed meanwhile keeps its placement and its environment
// rules. It returns the services whose membership changed, each with the
// environment it was in before, which a reversal returns it to; a failure
// after the store write still names them, since that write stands. It also
// returns the environment whose rules it gave the arrivals, for settle.
func (s *Service) changeServices(ctx context.Context, id string, serviceIDs []string, add bool) (store.Environment, []memberChange, error) {
	ctx, e, moves, err := s.moveServices(ctx, id, func(ctx context.Context, e store.Environment, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
		return s.Store.ChangeEnvironmentServices(ctx, e.ID, e.ProjectID, e.TenantID, serviceIDs, add, exit)
	})
	if err != nil {
		return store.Environment{}, nil, err
	}
	leaving := servicesLeaving(moves, e.ID)
	var arriving []string
	var changed []memberChange
	for _, mv := range moves {
		if mv.EnvironmentTo == nil || *mv.EnvironmentTo != e.ID {
			continue
		}
		// A member whose stale project the add re-stamped is stamped again
		// here, but it was a member already: reversing the add must not
		// take it out.
		arriving = append(arriving, mv.ServiceID)
		if from := ptr.Deref(mv.EnvironmentFrom, ""); from != e.ID {
			changed = append(changed, memberChange{id: mv.ServiceID, from: placedAt(from, ptr.Deref(mv.ProjectFrom, ""))})
		}
	}
	for _, sid := range leaving {
		changed = append(changed, memberChange{id: sid, from: placement{environment: e.ID}})
	}
	return e, changed, s.syncServiceLayers(ctx, e, leaving, arriving, arriving)
}

// returnServices moves the named services that are still in environment fromID
// ("" for none, where a removal put them) to environment toID, the one they
// were in before, and gives them toID's environment rules. A service moved on
// since stays where it is.
func (s *Service) returnServices(ctx context.Context, fromID, toID string, serviceIDs []string) error {
	ctx, to, moves, err := s.moveServices(ctx, toID, func(ctx context.Context, to store.Environment, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
		return s.Store.ReturnEnvironmentServices(ctx, fromID, to.ID, to.ProjectID, to.TenantID, serviceIDs, exit)
	})
	if err != nil {
		return err
	}
	arriving := servicesArriving(moves, to.ID)
	if err := s.syncServiceLayers(ctx, to, nil, arriving, arriving); err != nil {
		return err
	}
	return s.settle(ctx, to.ID, to.MemberRules())
}

// releaseServices takes the named services that are still in environment id
// out of it, into project projectID ("" for none): where they were before an
// add placed them from no environment. A service moved on since stays where it
// is.
func (s *Service) releaseServices(ctx context.Context, id, projectID string, serviceIDs []string) error {
	ctx, e, moves, err := s.moveServices(ctx, id, func(ctx context.Context, e store.Environment, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
		return s.Store.ReturnEnvironmentServices(ctx, e.ID, "", projectID, e.TenantID, serviceIDs, exit)
	})
	if err != nil {
		return err
	}
	return s.syncServiceLayers(ctx, e, servicesLeaving(moves, e.ID), nil, nil)
}

// moveServices runs one service-placement write on environment id behind the
// membership verbs' shared authorization, exit guard and move audit. It returns
// the environment-scoped context and environment the caller's fan-out uses,
// and the write's per-service diff.
func (s *Service) moveServices(ctx context.Context, id string, write func(context.Context, store.Environment, core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error)) (context.Context, store.Environment, []core.ServicePlacementChange, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return ctx, store.Environment{}, nil, err
	}
	// The per-service move rows below are the action's record (Render's
	// MoveEnvironmentResourceEvent): its authorizations, and the per-service
	// label and allow-list fan-out after the move, add none, where one move
	// recorded four rows (w4/m321). Denials still record.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return ctx, store.Environment{}, nil, err
	}
	e, err := s.requireEnvironment(ctx, core.RelCanCreate, id)
	if err != nil {
		return ctx, store.Environment{}, nil, err
	}
	// Replacing membership can remove the projected isolation and inbound-IP
	// layers from existing members, so what the environment's access settings
	// ask is asked before the store mutation (which is otherwise irreversible if
	// the later CR projection fails).
	if err := s.authorizeMembershipChange(ctx, e); err != nil {
		return ctx, store.Environment{}, nil, err
	}
	// Services pulled in from another environment leave it: each source asks
	// its own gate, checked on the diff the store holds locked, so a concurrent
	// move cannot slip an unchecked source past (w4/m232).
	exit, err := s.loadExitGuard(ctx, e.TenantID)
	if err != nil {
		return ctx, store.Environment{}, nil, err
	}
	moves, err := write(ctx, e, exit)
	if err != nil {
		return ctx, store.Environment{}, nil, store.MapError(err)
	}
	// The store transaction IS the authoritative membership change, so the
	// per-service move facts are recorded here — before the k8s-side label
	// fan-out, whose failure would not un-move anything (w6/m134).
	s.RecordServiceMoves(ctx, core.AuditVerbEnvironmentServiceMoved, moves)
	return ctx, e, moves, nil
}

// servicesLeaving is the services a placement diff took out of environmentID,
// from the same in-transaction diff (w6/m134): a service left it iff its
// environment went from environmentID to nothing (the assign UPDATEs only ever
// point environment_id here, never elsewhere). Unlike a before/after list
// comparison this also reaches rows whose stale project_id hid them from
// ListEnvironmentServices, and it cannot race a concurrent membership change
// between two reads.
func servicesLeaving(moves []core.ServicePlacementChange, environmentID string) []string {
	var leaving []string
	for _, mv := range moves {
		if mv.EnvironmentFrom != nil && *mv.EnvironmentFrom == environmentID && mv.EnvironmentTo == nil {
			leaving = append(leaving, mv.ServiceID)
		}
	}
	return leaving
}

// servicesArriving is the services a placement diff brought into environmentID.
func servicesArriving(moves []core.ServicePlacementChange, environmentID string) []string {
	var arriving []string
	for _, mv := range moves {
		if ptr.Deref(mv.EnvironmentTo, "") == environmentID && ptr.Deref(mv.EnvironmentFrom, "") != environmentID {
			arriving = append(arriving, mv.ServiceID)
		}
	}
	return arriving
}

// syncServiceLayers projects environment rules onto the services a write has
// just placed: leaving, now in none, lose the isolation label and the
// inbound-IP layer (w4/m28), and members, of which arriving are new to e, carry
// e's current ones. It follows any that another call has moved on.
func (s *Service) syncServiceLayers(ctx context.Context, e store.Environment, leaving, members, arriving []string) error {
	err := s.stampServices(ctx, leaving, "", store.MemberRules{}, leaving...)
	if err == nil {
		err = s.stampServices(ctx, members, e.ID, e.MemberRules(), arriving...)
	}
	stamped := stampedAs(leaving, "")
	maps.Copy(stamped, stampedAs(members, e.ID))
	s.followMoves(ctx, stamped, time.Now().Add(moveTurnWait))
	return err
}

// SetDatabases replaces the full list of managed Postgres databases in an
// environment. databaseIDs are immutable Database CR names (normally dpg-...), not store
// rows — unlike SetServices' apps.environment_id column, a Database's
// membership is purely the core.LabelEnvironment label (w6/m20 extension), so
// this diffs the current label state against the wanted set and calls
// SetEnvironmentID per change instead of a single bulk store UPDATE
// (mirroring internal/projects.Service.SetDatabases). A newly-assigned
// Database also joins the environment's project (SetProjectID), mirroring
// SetEnvironmentServices' apps.project_id stamp — Render's model treats "in
// an environment" as "in that project." A Database the new list drops leaves
// the project too and is ungrouped, as SetEnvironmentServices drops a
// service (w1/m764).
func (s *Service) SetDatabases(ctx context.Context, id string, databaseIDs []string) (EnvironmentView, error) {
	return s.setResourceMembers(ctx, "environments.SetDatabases", s.databases(), id, databaseIDs)
}

// SetKeyValues is SetDatabases' KeyValue-CR counterpart.
func (s *Service) SetKeyValues(ctx context.Context, id string, keyValueIDs []string) (EnvironmentView, error) {
	return s.setResourceMembers(ctx, "environments.SetKeyValues", s.keyValues(), id, keyValueIDs)
}

// SetEnvGroups replaces the full list of environment groups assigned to an
// Environment. Every requested group must belong to the Environment's own
// workspace; an unknown or foreign id is refused instead of silently ignored.
// Groups already assigned to another Environment in the same workspace move in
// one update, while groups omitted from this Environment are unassigned.
func (s *Service) SetEnvGroups(ctx context.Context, id string, envGroupIDs []string) (EnvironmentView, error) {
	return s.setResourceMembers(ctx, "environments.SetEnvGroups", s.envGroups(), id, envGroupIDs)
}

// setResourceMembers replaces the full membership of one member kind in an
// environment. Every requested id must be in the environment's workspace
// before any membership changes; unknown and foreign ids receive the same
// refusal. The diff then re-stamps only members that actually changed.
func (s *Service) setResourceMembers(ctx context.Context, verb string, idx resourceIndex, id string, wantIDs []string) (EnvironmentView, error) {
	writeCtx, e, changed, failed, err := s.changeMembers(ctx, idx, id, wantIDs, replaceMembers)
	if _, layered := idx.(layeredIndex); layered && err == nil {
		err = s.settle(writeCtx, e.ID, e.MemberRules())
	}
	if err != nil {
		return EnvironmentView{}, membershipInterrupted(e.ID, changedIDs(changed), failed, err)
	}
	if len(changed) > 0 && !core.DefersAllowedWriteAudit(ctx) {
		s.RecordAllowedWrite(ctx, verb, core.RelCanCreate, e.TenantID, environmentTarget(e), e.Name)
	}
	return s.toFullView(writeCtx, e)
}

// membershipMode is what a membership write does with the ids it names.
type membershipMode int

const (
	// replaceMembers makes the named ids the kind's whole membership.
	replaceMembers membershipMode = iota
	// addMembers places the named ids in the environment and touches no other.
	addMembers
	// removeMembers takes the named ids out of the environment and its
	// project and touches no other; a named id that is not a member is no
	// change.
	removeMembers
)

// authorizeMembershipWrite scopes environment id, authorizes RelCanCreate and
// authorizeMembershipChange under deferred allowed-write auditing, and binds
// the environment's own workspace onto the returned context (w31/360).
func (s *Service) authorizeMembershipWrite(ctx context.Context, id string) (context.Context, store.Environment, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return ctx, store.Environment{}, err
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeTarget(ctx, core.RelCanCreate, core.EnvironmentTarget(ids.EnvironmentPublicID(id))); err != nil {
		return ctx, store.Environment{}, err
	}
	e, err := s.requireEnvironment(ctx, core.RelCanCreate, id)
	if err != nil {
		return ctx, store.Environment{}, err
	}
	if err := s.authorizeMembershipChange(ctx, e); err != nil {
		return ctx, e, err
	}
	return core.WithWorkspace(ctx, e.TenantID), e, nil
}

// membershipTarget authorizes a membership write on environment id's idx
// members and returns the environment, with the context bound to its own
// workspace and deferred allowed-write auditing.
func (s *Service) membershipTarget(ctx context.Context, idx resourceIndex, id string) (context.Context, store.Environment, error) {
	ctx, e, err := s.authorizeMembershipWrite(ctx, id)
	if err != nil {
		return ctx, e, err
	}
	if idx == nil {
		return ctx, e, ErrEnvironmentsUnavailable
	}
	return ctx, e, nil
}

func memberJoins(r environmentResource, envID string, named map[string]bool, mode membershipMode) bool {
	return mode != removeMembers && named[r.id] && r.environmentID != envID
}

func memberLeaves(r environmentResource, envID string, named map[string]bool, mode membershipMode) bool {
	if r.environmentID != envID {
		return false
	}
	return mode == removeMembers && named[r.id] || mode == replaceMembers && !named[r.id]
}

// preflightServices runs read-only workspace-membership, exit-guard, and
// linked-env-group checks for a service placement write before multi-kind or
// multi-field mutations begin.
func (s *Service) preflightServices(ctx context.Context, e store.Environment, serviceIDs []string, mode membershipMode, exit core.EnvironmentExitGuard) error {
	pf, ok := s.Store.(servicePreflighter)
	if !ok {
		return nil
	}
	return store.MapError(pf.PreflightEnvironmentServices(ctx, e.ID, e.ProjectID, e.TenantID, serviceIDs, mode == replaceMembers, mode == addMembers, exit))
}

// preflightMembers validates workspace ownership, protected-environment exit
// guards, and per-member move guards (such as env groups' w1/191 linked-service
// rules) across every planned leave/join in memberIDs without mutating state.
func (s *Service) preflightMembers(ctx context.Context, idx resourceIndex, e store.Environment, memberIDs []string, mode membershipMode, exit core.EnvironmentExitGuard) ([]environmentResource, map[string]bool, error) {
	if idx == nil {
		return nil, nil, ErrEnvironmentsUnavailable
	}
	existing, err := idx.list(ctx, e.TenantID)
	if err != nil {
		return nil, nil, err
	}
	known := make(map[string]bool, len(existing))
	for _, r := range existing {
		known[r.id] = true
	}
	named := make(map[string]bool, len(memberIDs))
	for i, mid := range memberIDs {
		// Removing what is not a member changes nothing, so it refuses nothing.
		if !known[mid] && mode != removeMembers {
			if _, ok := idx.(databaseResources); ok {
				if err := postgres.RefuseReplicaMember(ctx, s.Base, e.TenantID, idx.argument(), i, mid); err != nil {
					return nil, nil, err
				}
			}
			return nil, nil, &core.WorkspaceMemberError{List: idx.argument(), Index: i, ID: mid, WorkspaceID: e.TenantID}
		}
		named[mid] = true
	}
	// A member pulled in from another environment leaves it. Authorize every
	// such source before the first change, so a refusal changes nothing; each
	// join then refuses a resource that moved since it was listed (w4/m232).
	var sources []string
	for _, r := range existing {
		if memberJoins(r, e.ID, named, mode) && r.environmentID != "" {
			sources = append(sources, r.environmentID)
		}
	}
	if exit == nil {
		exit, err = s.loadExitGuard(ctx, e.TenantID)
		if err != nil {
			return nil, nil, err
		}
	}
	if err := exit(sources...); err != nil {
		return nil, nil, err
	}
	if pf, ok := idx.(movePreflighter); ok {
		for _, r := range existing {
			switch {
			case memberLeaves(r, e.ID, named, mode):
				if err := pf.preflightMove(ctx, r.id, e.ID, ""); err != nil {
					return nil, nil, err
				}
			case memberJoins(r, e.ID, named, mode):
				if err := pf.preflightMove(ctx, r.id, r.environmentID, e.ID); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	return existing, named, nil
}

// changeMembers applies one membership write to environment id's idx members.
// It returns the environment-scoped context and environment, the members
// changed (each with the environment it was in before), and on failure the
// member it stopped at: members change one at a time and an earlier change is
// not undone here when a later one fails.
func (s *Service) changeMembers(ctx context.Context, idx resourceIndex, id string, memberIDs []string, mode membershipMode) (context.Context, store.Environment, []memberChange, string, error) {
	ctx, e, err := s.membershipTarget(ctx, idx, id)
	if err != nil {
		return ctx, e, nil, "", err
	}
	existing, named, err := s.preflightMembers(ctx, idx, e, memberIDs, mode, nil)
	if err != nil {
		return ctx, e, nil, "", err
	}
	var changed []memberChange
	for _, r := range existing {
		var err error
		switch {
		case memberLeaves(r, e.ID, named, mode):
			// What a removal or a full replacement drops leaves the project
			// with the environment and is ungrouped, as Render's removal is
			// (w4/714, w1/m764): a resource is in a project only through one
			// of its environments.
			err = idx.ungroup(ctx, r.id, e.ID)
		case memberJoins(r, e.ID, named, mode):
			err = idx.join(ctx, e, r.id, r.environmentID)
		default:
			// A replacement stamps the members it keeps too, as SetServices
			// does: the one before may have placed them and then failed.
			if layered, ok := idx.(layeredIndex); ok && mode == replaceMembers && named[r.id] {
				if err := stampRules(ctx, layered, r.id, e.ID, e.MemberRules()); err != nil {
					return ctx, e, changed, r.id, err
				}
			}
			continue
		}
		if err != nil {
			return ctx, e, changed, r.id, err
		}
		changed = append(changed, memberChange{id: r.id, from: placedAt(r.environmentID, r.projectID)})
	}
	return ctx, e, changed, "", nil
}

// returnMembers moves idx members memberIDs from environment fromID ("" for
// none, where a removal put them) to environment toID, the one they were in
// before. Every join observes fromID, so a member moved on since is refused
// rather than taken from where it is now.
func (s *Service) returnMembers(ctx context.Context, idx resourceIndex, fromID, toID string, memberIDs []string) error {
	ctx, to, err := s.membershipTarget(ctx, idx, toID)
	if err != nil {
		return err
	}
	exit, err := s.loadExitGuard(ctx, to.TenantID)
	if err != nil {
		return err
	}
	if err := exit(fromID); err != nil {
		return err
	}
	for _, mid := range memberIDs {
		if err := idx.join(ctx, to, mid, fromID); err != nil {
			return err
		}
	}
	if _, layered := idx.(layeredIndex); !layered {
		return nil
	}
	return s.settle(ctx, to.ID, to.MemberRules())
}

// releaseMembers takes idx members memberIDs that are still in environment id
// out of it, into project projectID ("" for none): where they were before an
// add placed them from no environment.
func (s *Service) releaseMembers(ctx context.Context, idx resourceIndex, id, projectID string, memberIDs []string) error {
	ctx, e, err := s.membershipTarget(ctx, idx, id)
	if err != nil {
		return err
	}
	for _, mid := range memberIDs {
		if err := idx.release(ctx, e, mid, projectID); err != nil {
			return err
		}
	}
	return nil
}

// membershipInterrupted reports a membership change that stopped partway.
// With nothing changed yet the cause stands alone. Otherwise the refusal is a
// conflict naming the members still changed and, when one member's change
// failed, that member: the environment holds neither the old nor the requested
// membership, and the caller must read it before writing again.
func membershipInterrupted(environmentID string, changed []string, failed string, cause error) error {
	if len(changed) == 0 {
		return cause
	}
	// The cause may carry internal detail, so it is logged, not returned.
	log.Printf("environments: membership of %s stopped at %q after changing %v: %v", environmentID, failed, changed, cause)
	params := map[string]any{"environmentId": ids.EnvironmentPublicID(environmentID), "changedIds": changed}
	if failed != "" {
		params["failedId"] = failed
	}
	return core.NewConflictError(
		"ENVIRONMENT_MEMBERSHIP_PARTIAL",
		"Only part of this change was applied before it failed. Reload to see the current placement before trying again.",
		params,
	)
}

// loadExitGuard builds the check every placement writer runs for the
// environments its write takes resources out of (w4/m232), whichever verb,
// resource or destination names the move. Leaving a protected environment is
// its Admins' action on every call path (round 9 #5, round 22 #3); leaving one
// that is only isolated or IP-restricted is a Developer's, as on Render
// (w6/m1175), and asks the credential class alone (core.EnvironmentAccess.Gate).
// The workspace's environments and those checks are read here, before the
// write, so the guard needs neither the database, OpenFGA nor Hydra while the
// write holds its row locks, and a workspace whose environments ask nothing
// skips them. An environment the load did not see counts as protected, failing
// closed: with no Admin check to answer for it, the move is refused as one to
// try again.
func (s *Service) loadExitGuard(ctx context.Context, workspaceID string) (core.EnvironmentExitGuard, error) {
	if s.Store == nil {
		return core.ExitGuardLoader(nil).Load(ctx, workspaceID) // CR-only mode has no environments to leave
	}
	environments, err := s.Store.ListWorkspaceEnvironments(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	gates := make(map[string]core.EnvironmentGate, len(environments))
	most := core.EnvironmentGateNone
	for _, e := range environments {
		gates[e.ID] = e.Access().Gate()
		most = max(most, gates[e.ID])
	}
	class := s.authorizeGate(ctx, min(most, core.EnvironmentGateClass), workspaceID)
	admin := errLeftUnseenEnvironment
	if most == core.EnvironmentGateAdmin {
		if admin = s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); admin == nil {
			admin = class
		}
	}
	return func(environmentIDs ...string) error {
		for _, raw := range environmentIDs {
			eid := ids.EnvironmentStorageID(raw)
			if eid == "" {
				continue
			}
			var err error
			switch gate, seen := gates[eid]; {
			case !seen:
				err = admin
			case gate == core.EnvironmentGateAdmin:
				// Leaving a protected environment is a "move" Render restricts
				// to Admins (w3/m281), refused with the placement code, also in
				// a Blueprint's own sync, which holds no can_manage. A cleared
				// placement (core.PlacementCleared) is not honored here: the
				// Blueprint pre-check already covered its moves out.
				err = core.PlacementRefusal(eid, admin)
			case gate == core.EnvironmentGateClass:
				err = class
			}
			if err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// errLeftUnseenEnvironment refuses leaving an environment that a workspace with
// no protected one gained after loadExitGuard read it.
var errLeftUnseenEnvironment error = core.NewConflictError("RESOURCE_PLACEMENT_CHANGED",
	"this resource's environment was created while the change was being made; reload and try again", nil)

// ExitGuards is s's exit check as the loader the projects, env groups and
// Blueprint writers are wired with (w4/m232).
func ExitGuards(s *Service) core.ExitGuardLoader {
	return s.loadExitGuard
}

// authorizeProtectedModify is authorizeACLBearingMutationAs for modifying a
// protected environment itself (render.com/docs/team-members "Modify/delete
// environments", w6/m815): a plain role refusal answers
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED so every surface names the reason.
func (s *Service) authorizeProtectedModify(ctx context.Context, verb string, e store.Environment) error {
	return core.ProtectedAdminError(e.ID, core.VerbModifyEnvironment, s.authorizeACLBearingMutationAs(ctx, verb, e))
}

// authorizeGate asks in workspaceID what gate asks beyond can_create, which its
// caller has checked: the uncached Admin check, then the export-class
// credential check every write over an environment's access settings shares
// (w31/276, w34-routine/234). It records nothing.
func (s *Service) authorizeGate(ctx context.Context, gate core.EnvironmentGate, workspaceID string) error {
	if gate == core.EnvironmentGateNone {
		return nil
	}
	if gate == core.EnvironmentGateAdmin {
		if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
			return err
		}
	}
	return s.AuthorizeExportClass(ctx)
}

// authorizeACLBearingMutation asks what e's access settings ask of a teardown or
// a membership change (core.EnvironmentAccess.Gate) at the shared mutation seams
// rather than at individual public verbs. A fresh check is required immediately
// before destructive membership work so a stale cached can_manage decision
// cannot dismantle a protected environment.
func (s *Service) authorizeACLBearingMutation(ctx context.Context, e store.Environment) error {
	return s.authorizeGate(ctx, e.Access().Gate(), e.TenantID)
}

// authorizeACLBearingMutationAs is authorizeACLBearingMutation with denial
// auditing under verb (AuthorizeOnAs checks writeRelations uncached via
// checkAuthzFresh and emits a denied row on refusal, while respecting
// WithDeferredAllowedWriteAudit on allow; w31/488, w31/493).
func (s *Service) authorizeACLBearingMutationAs(ctx context.Context, verb string, e store.Environment) error {
	gate := e.Access().Gate()
	if gate == core.EnvironmentGateAdmin {
		if err := s.AuthorizeOnAs(ctx, verb, core.RelCanManage, core.WorkspaceObject(e.TenantID)); err != nil {
			return err
		}
		gate = core.EnvironmentGateClass // the role is settled, uncached
	}
	return s.authorizeGate(ctx, gate, e.TenantID)
}

// authorizeMembershipChange is authorizeACLBearingMutation for the Set*
// membership verbs, whose every change moves a resource into or out of e: in a
// protected e the refusal is the placement one Render documents (w3/m281).
func (s *Service) authorizeMembershipChange(ctx context.Context, e store.Environment) error {
	err := s.authorizeACLBearingMutation(ctx, e)
	if e.AdminManaged() {
		return core.PlacementRefusal(e.ID, err)
	}
	return err
}

// SetACL replaces an environment's full protected-environment ACL triple
// (w6/m19) — full-replace, not a merge, matching every other Set verb in this
// codebase (SetServices, postgres/keyvalue's SetIPAllowList): a caller
// changing one field sends the current value of the other two.
//
//   - protectedStatus arms/disarms apps.Service's destructive-verb guard on
//     every member App (checked at guard time via the store, not projected
//     onto any CR — see apps/protection.go).
//   - networkIsolationEnabled is projected onto every member App CR as
//     core.LabelNetworkIsolation (present) or its absence — the operator's
//     signal to scope that App's NetworkPolicy to same-environment peers
//     (t004).
//   - ipAllowList is fanned out to every Database/KeyValue whose
//     core.LabelEnvironment (w6/m20) names this environment
//     (propagateEnvironmentLayer).
func (s *Service) SetACL(ctx context.Context, id, protectedStatus string, networkIsolationEnabled bool, ipAllowList []core.IPAllowListEntry) (EnvironmentView, error) {
	ctx, err := s.scopeEnvironment(ctx, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	// The credential class is the whole verb's. The role is judged as Update
	// judges it, on what the call would change: a Developer sets an unprotected
	// environment's inbound IP rules by re-sending its other two settings
	// (w6/m1175). scopeEnvironment has routed ctx to the environment's own
	// workspace, so this is the binding check.
	//
	// Its allowed rows wait for the write, one per setting it changed (w9/m449).
	authCtx := core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.Authorize(authCtx, core.RelCanCreate); err != nil {
		return EnvironmentView{}, err
	}
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return EnvironmentView{}, err
	}
	e, err := s.requireEnvironment(authCtx, core.RelCanCreate, id)
	if err != nil {
		return EnvironmentView{}, err
	}
	patch := store.EnvironmentACLPatch{ProtectedStatus: &protectedStatus, NetworkIsolationEnabled: &networkIsolationEnabled, IPAllowList: &ipAllowList}
	gate, err := s.authorizeACLChange(authCtx, "environments.SetACL", e, patch)
	if err != nil {
		return EnvironmentView{}, err
	}
	if err := validateACL(protectedStatus, ipAllowList); err != nil {
		return EnvironmentView{}, err
	}
	if err := s.RequireInboundIPRules(ctx, e.TenantID, ipAllowList, e.IPAllowList); err != nil {
		return EnvironmentView{}, err
	}
	if err := s.requireACLPlan(ctx, e, protectedStatus, networkIsolationEnabled); err != nil {
		return EnvironmentView{}, err
	}
	v, err := s.applyACL(ctx, gate, e, patch)
	if errors.Is(err, store.ErrEnvironmentRestricted) {
		return s.SetACL(ctx, id, protectedStatus, networkIsolationEnabled, ipAllowList) // judged again on the row as it is now
	}
	return v, err
}

// requireACLPlan refuses a change to e that protects it or turns its network
// isolation on below Pro (w41/m3). Re-sending e's own settings and turning
// either off are accepted on every plan, so an environment protected or
// isolated before the gate keeps both.
func (s *Service) requireACLPlan(ctx context.Context, e store.Environment, protectedStatus string, isolated bool) error {
	if err := s.RequireEnvironmentProtection(ctx, e.TenantID, protectedStatus == ProtectedStatusProtected, e.ProtectedStatus == ProtectedStatusProtected); err != nil {
		return err
	}
	return s.RequireNetworkIsolation(ctx, e.TenantID, isolated, e.NetworkIsolationEnabled)
}

// applyACL is SetACL's and Update's post-authorization body: it saves the
// access settings patch names, unless e, the environment the caller was judged
// on, already has them, and enforces what is saved. Once saved it records one
// row per setting that changed, Render's ChangeEnvironmentProtectionEvent,
// UpdateEnvironmentIsolatedEvent and UpdateIPAllowListEvent (w9/m449), under
// the relation the verb checked. A call that changes nothing records none.
//
// gate is the one the caller passed on e. When the change asks for more on the
// environment as the write finds it, nothing is saved and the answer is
// store.ErrEnvironmentRestricted.
func (s *Service) applyACL(ctx context.Context, gate core.EnvironmentGate, e store.Environment, patch store.EnvironmentACLPatch) (EnvironmentView, error) {
	patch.Passed = &gate
	if protection, isolation, ipRules := aclChanges(e, patch.Apply(e)); !protection && !isolation && !ipRules {
		// Applied again: this may be the retry of a call that saved these
		// settings and then failed.
		return s.enforceACL(core.WithDeferredAllowedWriteAudit(ctx), e, patch.NetworkIsolationEnabled != nil)
	}
	before, after, err := s.Store.UpdateEnvironmentACL(ctx, e.ID, patch)
	if errors.Is(err, store.ErrEnvironmentRestricted) {
		return EnvironmentView{}, err
	}
	if err != nil {
		return EnvironmentView{}, store.MapError(err)
	}
	protection, isolation, ipRules := aclChanges(before, after)
	if !core.DefersAllowedWriteAudit(ctx) {
		for _, changed := range []struct {
			verb string
			is   bool
		}{
			{core.AuditVerbSetEnvironmentProtection, protection},
			{core.AuditVerbSetEnvironmentIsolation, isolation},
			{core.AuditVerbSetEnvironmentIPAllowList, ipRules},
		} {
			if changed.is {
				s.RecordAllowedWrite(ctx, changed.verb, gate.Relation(), after.TenantID, environmentTarget(after), after.Name)
			}
		}
	}
	return s.enforceACL(ctx, after, patch.NetworkIsolationEnabled != nil)
}

// aclChanges reports which access settings differ between two states of one
// environment.
func aclChanges(before, after store.Environment) (protection, isolation, ipRules bool) {
	return cmp.Or(before.ProtectedStatus, ProtectedStatusUnprotected) != after.ProtectedStatus,
		before.NetworkIsolationEnabled != after.NetworkIsolationEnabled,
		!slices.Equal(before.IPAllowList, after.IPAllowList)
}

// environmentTarget is e's audit target.
func environmentTarget(e store.Environment) string {
	return core.EnvironmentTarget(ids.EnvironmentPublicID(e.ID))
}

// enforceACL puts e's saved access settings into effect, and answers the
// environment they are in effect on. isolation says whether the call asked for
// its network isolation, on or off, changed or not.
func (s *Service) enforceACL(ctx context.Context, e store.Environment, isolation bool) (EnvironmentView, error) {
	until := time.Now().Add(aclTurnWait)
	// The boundary is the workspace's NetworkPolicies, which select pods by
	// their environment id: converging them is the whole toggle, in effect on
	// the running pods before this returns (w4/m342). The labels projectACL
	// stamps only keep the operator's per-store policies and pod labels in
	// step. A failed converge heals on the namespace reconciler's next resync,
	// or when the same call is sent again.
	if isolation {
		if err := s.EnforceEnvironmentIsolation(ctx, e.TenantID); err != nil {
			return EnvironmentView{}, err
		}
	}
	e, sids, err := s.projectACL(ctx, e.ID, until)
	if err != nil {
		return EnvironmentView{}, err
	}
	return s.view(ctx, e, sids)
}

// aclTurnWait is how long a call waits for others to apply the environment's
// access settings before it applies them too, its wait for the workspace's
// network isolation included (store.IsolationTurnWait). What is left of the 25
// seconds a GraphQL document gets, the shortest budget a caller has, is for its
// own work.
const aclTurnWait = 18 * time.Second

// projectACL applies environment id's access settings to its services and
// datastores, and returns the environment and the services. The wait for its
// turn ends at until.
func (s *Service) projectACL(ctx context.Context, id string, until time.Time) (e store.Environment, sids []string, err error) {
	e, sids, err = s.applyInTurn(ctx, id, until)
	s.followMoves(ctx, stampedAs(sids, id), until)
	return e, sids, err
}

// applyInTurn is projectACL without a look back at the services it stamped.
// Calls take turns, across replicas too, and each applies the row as it finds
// it in its turn: one that applied the row it saved could put back, on a
// member, what a later call had already replaced.
func (s *Service) applyInTurn(ctx context.Context, id string, until time.Time) (e store.Environment, sids []string, err error) {
	// The turn runs a closure, which names no verb.
	ctx = core.WithAuditVerb(ctx, core.CurrentVerb(ctx))
	apply := func(ctx context.Context) (err error) {
		if e, err = s.Store.GetEnvironment(ctx, id); err != nil {
			return err
		}
		if sids, err = s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID); err != nil {
			return err
		}
		return s.propagateEnvironmentLayer(core.WithWorkspace(ctx, e.TenantID), e, sids)
	}
	err = s.aclTurns.Take(ctx, id, until, store.ErrEnvironmentLocked, errSettingsNotApplied, func() error {
		return s.Store.WithEnvironmentLock(ctx, id, apply)
	})
	return e, sids, store.MapError(err)
}

// stampedAs is the services a call has stamped as members of environmentID, for
// followMoves.
func stampedAs(serviceIDs []string, environmentID string) map[string]string {
	stamped := make(map[string]string, len(serviceIDs))
	for _, sid := range serviceIDs {
		stamped[sid] = environmentID
	}
	return stamped
}

// moveTurnWait is how long a placement waits for its turn to stamp a service
// that another call has moved on.
const moveTurnWait = 5 * time.Second

// followMoves looks back at the services a call has stamped, each as a member
// of the environment stamped names ("" for none). A call reads where a service
// is and then stamps it, so its stamp may land over that of a call that moved
// the service in between: the environment it is in reads one set of rules, and
// it enforces another's, or none (w34-routine/636). It gets the rules of where
// it is now, in that environment's turn, and is looked at again. Every call that
// stamps services ends here, so the last stamp a service gets is its own
// environment's.
//
// The call's own members are right without this, so a service that cannot be
// followed is no failure of the call: the projector's next pass repairs it
// (store.Reconciler).
func (s *Service) followMoves(ctx context.Context, stamped map[string]string, until time.Time) {
	if s.Store == nil || s.Client == nil {
		return
	}
	// The call that moved a service is that action's record.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	for len(stamped) > 0 {
		now, err := s.Store.ServiceEnvironments(ctx, slices.Collect(maps.Keys(stamped)))
		if err != nil {
			log.Printf("environments: look back at %d services: %v", len(stamped), err)
			return
		}
		moved := map[string][]string{}
		for sid, environmentID := range now {
			if environmentID != stamped[sid] {
				moved[environmentID] = append(moved[environmentID], sid)
			}
		}
		stamped = map[string]string{}
		for environmentID, sids := range moved {
			if environmentID == "" {
				err = s.stampServices(ctx, sids, "", store.MemberRules{})
			} else {
				var members []string
				_, members, err = s.applyInTurn(ctx, environmentID, until)
				sids = append(sids, members...)
			}
			if err != nil && !errors.Is(err, core.ErrNotFound) {
				log.Printf("environments: %d services moved to %q while they were stamped, and do not enforce its rules yet: %v", len(moved[environmentID]), environmentID, err)
				continue
			}
			maps.Copy(stamped, stampedAs(sids, environmentID))
		}
	}
}

// errSettingsNotApplied answers a change of an environment's access settings
// that did not get its turn to apply them.
var errSettingsNotApplied = fmt.Errorf("%w: the environment's access settings were saved, but are not applied to all of its services yet, because other changes to them were being applied at the same time; send the same request again", core.ErrConflict)

// errPlacedDuringChange answers a placement that did not get that turn.
var errPlacedDuringChange = fmt.Errorf("%w: other changes to the environment's access settings were being applied at the same time; send the same request again", core.ErrConflict)

// settle makes the members a write has just placed in environment id, stamped
// with the rules it read before, enforce what the environment has saved by now.
// Only when that differs from a stamp does it apply the settings, in turn, to
// every member: the change that saved them may have run before the environment
// listed the new ones, or a stamp may have landed over it. A change saved after
// the read here lists the new members itself (w34-routine/635). An environment
// deleted meanwhile has no members left to settle.
func (s *Service) settle(ctx context.Context, id string, stamped ...store.MemberRules) error {
	e, err := s.Store.GetEnvironment(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return store.MapError(err)
	}
	saved := e.MemberRules()
	if !slices.ContainsFunc(stamped, func(r store.MemberRules) bool { return !r.Equal(saved) }) {
		return nil
	}
	// The write that placed the members is the action's record.
	_, _, err = s.projectACL(core.WithDeferredAllowedWriteAudit(ctx), id, time.Now().Add(aclTurnWait))
	if errors.Is(err, errSettingsNotApplied) {
		return errPlacedDuringChange
	}
	return err
}

// validateEnvironmentName trims and rejects an empty environment name — the
// one check CreateWithACL and Update (w4/m30) both need before writing,
// factored out so the two verbs cannot drift on it.
func validateEnvironmentName(name string) (string, error) {
	name, err := core.TrimmedLabel(name)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", fmt.Errorf("%w: name: must not be blank", core.ErrBadRequest)
	}
	return name, nil
}

// validateACL is SetACL's input check, factored out so the Render-shaped
// REST create can reject a bad ACL BEFORE creating the environment (w4/017)
// — one source of truth, no orphan row on a 400.
func validateACL(protectedStatus string, ipAllowList []core.IPAllowListEntry) error {
	if protectedStatus != ProtectedStatusProtected && protectedStatus != ProtectedStatusUnprotected {
		return fmt.Errorf("%w: protectedStatus must be %q or %q", core.ErrBadRequest, ProtectedStatusProtected, ProtectedStatusUnprotected)
	}
	return core.ValidateAllowList(ipAllowList)
}

// scopeProject routes a verb that creates under projectID to the project's own
// workspace (ADR072's by-id matrix, by parent id): an environment has none of
// its own to name, and REST and GraphQL create carry no ownerId. The verb's
// one Authorize then runs there, where a gate on the caller's default
// workspace refused an admin of the project's workspace who was merely a
// viewer in their default, and audited the refusal in the wrong place
// (w5/m115).
func (s *Service) scopeProject(ctx context.Context, projectID string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.Store != nil {
		owner = func(ctx context.Context) ([]string, error) {
			p, err := s.Store.GetProject(ctx, projectID)
			return store.OwnerWorkspaces(p.TenantID, err)
		}
	}
	return s.ScopeByID(ctx, "", owner)
}

// actingProject fetches projectID for a verb that has already authorized
// relation in the acting workspace (see inActingWorkspace).
func (s *Service) actingProject(ctx context.Context, relation, projectID string) (store.Project, error) {
	if s.Store == nil {
		return store.Project{}, ErrEnvironmentsUnavailable
	}
	p, err := s.Store.GetProject(ctx, projectID)
	if err != nil {
		return store.Project{}, store.MapError(err)
	}
	if err := s.inActingWorkspace(ctx, relation, p.TenantID, "project"); err != nil {
		return store.Project{}, err
	}
	return p, nil
}

// inActingWorkspace admits a row of workspace tenantID to a verb whose one
// gate has already authorized relation in the acting workspace. A row
// elsewhere — one a request named a different workspace for — reads as absent
// (ADR072's by-id matrix), as does any request whose acting workspace does not
// resolve. Authorizing the row's workspace again would only repeat the gate
// and its audit row, except with no workspace resolver wired, where the gate
// ran on the default object.
func (s *Service) inActingWorkspace(ctx context.Context, relation, tenantID, kind string) error {
	if s.Workspace == nil {
		return s.AuthorizeOn(ctx, relation, core.WorkspaceObject(tenantID))
	}
	if acting, ok := s.Tenant(ctx); !ok || acting != tenantID {
		return core.NotFound(kind)
	}
	return nil
}

// scopeEnvironment makes a by-id verb act in the environment's own workspace
// (w4/m172), so the verb's leading Authorize — its audit point — checks the
// workspace that owns the environment rather than the caller's default. A
// caller outside it gets that Authorize's 403 (ADR072's by-id matrix).
func (s *Service) scopeEnvironment(ctx context.Context, id string) (context.Context, error) {
	var owner core.ResourceOwner
	if s.Store != nil {
		owner = func(ctx context.Context) ([]string, error) {
			e, err := s.Store.GetEnvironment(ctx, ids.EnvironmentStorageID(id))
			return store.OwnerWorkspaces(e.TenantID, err)
		}
	}
	return s.ScopeByID(ctx, "", owner)
}

// requireEnvironment fetches an environment for a verb that has already
// authorized relation in the acting workspace (see inActingWorkspace). Every
// caller routes through scopeEnvironment first, so that workspace is the
// environment's own unless the request named another.
func (s *Service) requireEnvironment(ctx context.Context, relation, id string) (store.Environment, error) {
	if s.Store == nil {
		return store.Environment{}, ErrEnvironmentsUnavailable
	}
	e, err := s.Store.GetEnvironment(ctx, ids.EnvironmentStorageID(id))
	if err != nil {
		return store.Environment{}, store.MapError(err)
	}
	if err := s.inActingWorkspace(ctx, relation, e.TenantID, "environment"); err != nil {
		return store.Environment{}, err
	}
	return e, nil
}

// membersByEnvironment resolves all three label-backed member kinds for a whole
// workspace in one call per kind — the fetch List shares across every row, and
// the one view (below) needs for a single environment. Kinds left unwired
// resolve to a nil map, so their membership reads empty rather than failing the
// view.
func (s *Service) membersByEnvironment(ctx context.Context, workspaceID string) (databases, keyValues, envGroups map[string][]string, err error) {
	if databases, err = idsByEnvironment(ctx, s.databases(), workspaceID); err != nil {
		return nil, nil, nil, err
	}
	if keyValues, err = idsByEnvironment(ctx, s.keyValues(), workspaceID); err != nil {
		return nil, nil, nil, err
	}
	if envGroups, err = idsByEnvironment(ctx, s.envGroups(), workspaceID); err != nil {
		return nil, nil, nil, err
	}
	return databases, keyValues, envGroups, nil
}

// view composes the API view of e from the service membership the caller has
// already read plus a fresh read of the three label-backed member kinds. Every
// verb returning one environment ends here, so a mutating verb always reports
// the same membership a plain Get would.
func (s *Service) view(ctx context.Context, e store.Environment, serviceIDs []string) (EnvironmentView, error) {
	dids, kids, gids, err := s.membersByEnvironment(ctx, e.TenantID)
	if err != nil {
		return EnvironmentView{}, err
	}
	v := toView(e, serviceIDs, dids[e.ID], kids[e.ID], gids[e.ID])
	v.IPAllowListProxiedDomains = s.proxiedDomainsByEnvironment(ctx, e.TenantID,
		[]store.Environment{e}, map[string][]string{e.ID: serviceIDs})[e.ID]
	return v, nil
}

// proxiedDomainsByEnvironment is EnvironmentView.IPAllowListProxiedDomains
// for each of envs (w1/m171): the Cloudflare-proxied custom domains of its
// member services, for an environment whose allowlist actually restricts
// traffic. One App list serves every environment; the lookups are a hint, so
// any failure reads as "nothing to warn about" rather than failing the view.
func (s *Service) proxiedDomainsByEnvironment(ctx context.Context, tenantID string, envs []store.Environment, servicesByEnv map[string][]string) map[string][]string {
	if s.ProxiedHosts == nil || s.Client == nil {
		return nil
	}
	envs = slices.DeleteFunc(slices.Clone(envs), func(e store.Environment) bool {
		return !core.AllowListRestricts(e.IPAllowList) || len(servicesByEnv[e.ID]) == 0
	})
	if len(envs) == 0 {
		return nil
	}
	var apps appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &apps, tenantID); err != nil {
		return nil
	}
	hostsByService := make(map[string][]string, len(apps.Items))
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.DeletionTimestamp != nil {
			continue
		}
		id := store.ManagedAppID(a.Labels)
		if id == "" {
			id = a.Name
		}
		hostsByService[id] = core.AppCustomDomains(a)
	}
	out := make(map[string][]string, len(envs))
	for _, e := range envs {
		var hosts []string
		for _, sid := range servicesByEnv[e.ID] {
			hosts = append(hosts, hostsByService[sid]...)
		}
		out[e.ID] = s.ProxiedHosts.CloudflareProxied(ctx, hosts)
	}
	return out
}

// toFullView is view for a caller that hasn't already read the service
// membership.
func (s *Service) toFullView(ctx context.Context, e store.Environment) (EnvironmentView, error) {
	sids, err := s.Store.ListEnvironmentServices(ctx, e.ID, e.ProjectID)
	if err != nil {
		return EnvironmentView{}, err
	}
	return s.view(ctx, e, sids)
}

// newView projects an environment's metadata without loading members.
func newView(e store.Environment) EnvironmentView {
	return toView(e, nil, nil, nil, nil)
}

func toView(e store.Environment, serviceIDs, databaseIDs, keyValueIDs, envGroupIDs []string) EnvironmentView {
	if serviceIDs == nil {
		serviceIDs = []string{}
	}
	if databaseIDs == nil {
		databaseIDs = []string{}
	}
	if keyValueIDs == nil {
		keyValueIDs = []string{}
	}
	if envGroupIDs == nil {
		envGroupIDs = []string{}
	}
	ipAllowList := e.IPAllowList
	if ipAllowList == nil {
		ipAllowList = []core.IPAllowListEntry{}
	}
	return EnvironmentView{
		ID:                      ids.EnvironmentPublicID(e.ID),
		ProjectID:               e.ProjectID,
		Name:                    e.Name,
		OwnerID:                 e.TenantID,
		CreatedAt:               e.CreatedAt,
		UpdatedAt:               e.UpdatedAt,
		ServiceIDs:              serviceIDs,
		DatabaseIDs:             databaseIDs,
		KeyValueIDs:             keyValueIDs,
		EnvGroupIDs:             envGroupIDs,
		ProtectedStatus:         e.ProtectedStatus,
		NetworkIsolationEnabled: e.NetworkIsolationEnabled,
		IPAllowList:             ipAllowList,
	}
}

// stampServices gives every named App CR environment environmentID's label and
// rules, one merge-patch each, or with "" takes both away: a service leaving
// its environment, or the environment itself being deleted. The environment
// label is the pod identity the isolation boundary selects (w4/m342), so a move
// stamps it at once rather than at the next projector resync. An App already in
// the wanted state is not patched, and neither is one that a Blueprint sync is
// moving here with its settings, or from here (core.ServiceMoveOpen), unless
// the call itself moved it, as moved says.
//
// Every App is fetched via AuthorizeApp — the same authorize-and-audit seam
// apps.Service itself uses — so each fan-out write is individually authorized
// (and its target individually audited), not just once at the environment
// level. Client nil (no k8s cluster wired — unit tests, or a DB-less deploy) is
// a no-op: the same degrade every other CR-touching feature uses, never a panic
// on a nil client.
func (s *Service) stampServices(ctx context.Context, names []string, environmentID string, rules store.MemberRules, moved ...string) error {
	if s.Client == nil {
		return nil
	}
	for _, name := range names {
		a, err := s.AuthorizeApp(ctx, core.RelCanCreate, name)
		if err != nil {
			// A member name with no matching App CR (a stale row, or a race
			// with a concurrent delete) is skipped, not fatal — mirroring
			// store.SetEnvironmentServices' own "names not found are silently
			// skipped" convention rather than failing the whole ACL/membership
			// change over one dangling name.
			// An App of another workspace is a refusal, not a dangling name.
			if errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrNotInNamedWorkspace) {
				continue
			}
			return err
		}
		if core.ServiceMoveOpen(a, environmentID) && !slices.Contains(moved, name) {
			continue
		}
		before := a.DeepCopy()
		changed := core.SetLabel(a, core.LabelEnvironment, environmentID)
		changed = core.EndServiceMove(a) || changed
		if !rules.Stamp(a, environmentID) && !changed {
			continue
		}
		if err := s.Client.Patch(ctx, a, client.MergeFrom(before)); err != nil {
			return err
		}
	}
	return nil
}

// propagateEnvironmentLayer gives every member of e the rules e has saved: the
// Apps of its services serviceIDs, and the Databases and KeyValues whose
// core.LabelEnvironment (w6/m20) names it. Each member keeps its OWN
// spec.ipAllowList untouched (before w4/m28 this verb full-replaced the
// datastores' own lists, clobbering service-level rules); the operator chains
// one middleware per layer so a source must pass both. Databases/KeyValues nil
// (unwired) => datastore half no-ops, matching internal/projects' own degrade.
func (s *Service) propagateEnvironmentLayer(ctx context.Context, e store.Environment, serviceIDs []string) error {
	if err := s.stampServices(ctx, serviceIDs, e.ID, e.MemberRules()); err != nil {
		return err
	}
	// Only the kinds with a network surface of their own carry the layer —
	// env groups are members but have nothing to project onto.
	for _, idx := range []layeredIndex{s.databases(), s.keyValues()} {
		if idx == nil {
			continue
		}
		if err := forEachMember(ctx, idx, e, func(ctx context.Context, id string) error {
			return stampRules(ctx, idx, id, e.ID, e.MemberRules())
		}); err != nil {
			return err
		}
	}
	return nil
}
