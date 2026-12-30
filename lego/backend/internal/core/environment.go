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

package core

import (
	"context"
	"log"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvironmentAssignment is the non-secret environment state a resource create
// needs at birth. Keeping the neutral shape in core lets apps, postgres, and
// keyvalue share one resolver without importing environments (which already
// depends on the datastore feature interfaces).
type EnvironmentAssignment struct {
	ID                      string
	ProjectID               string
	WorkspaceID             string
	NetworkIsolationEnabled bool
	IPAllowList             []IPAllowListEntry
	// Protected is the environment's protectedStatus=protected, which the
	// placement gate (EnvironmentPlacementGuard) reads (w3/m281).
	Protected bool
}

// Gate is what taking a resource into or out of the environment asks, as a move
// does (EnvironmentAccess.Gate). No environment asks nothing.
func (a EnvironmentAssignment) Gate() EnvironmentGate {
	if a.ID == "" {
		return EnvironmentGateNone
	}
	access := EnvironmentAccess{NetworkIsolationEnabled: a.NetworkIsolationEnabled, IPAllowList: a.IPAllowList}
	if a.Protected {
		access.ProtectedStatus = ProtectedStatusProtected
	}
	return access.Gate()
}

// EnvironmentResolver validates that environmentID belongs to workspaceID and
// returns the project/environment controls a newborn resource must inherit.
// ServiceDeleter is the apps service's normal delete verb (authorization,
// protected-service gate, env-group unlink, secrets purge, store row and CR),
// which environment and project deletes call for each contained service
// (w4/m264).
type ServiceDeleter interface {
	Delete(ctx context.Context, name string) error
}

// PostgresDeleter and KeyValueDeleter are the datastores' normal delete verbs
// (authorization, protected-environment gate, fresh can_create, CR delete),
// which the cascading environment and project deletes call for each contained
// datastore (w6/m290).
type PostgresDeleter interface {
	DeletePostgres(ctx context.Context, name string) error
}

// KeyValueDeleter is PostgresDeleter's Key Value counterpart.
type KeyValueDeleter interface {
	DeleteKeyValue(ctx context.Context, name string) error
}

// LogStreamOverrideRemover removes the log stream overrides, tokens included,
// of a workspace's resources that are gone: a deleted service, Key Value or
// Postgres and a removed read replica, as Render drops a deleted resource's
// override (w22/m1041, w22/081). An absent override is no error.
// logstreams.OverrideRemover is the single implementation.
type LogStreamOverrideRemover interface {
	RemoveOverrides(ctx context.Context, workspaceID string, resourceIDs ...string) error
}

// environments.Service is the single implementation wired by the composition
// root. Unknown ids and ids in another workspace both return ErrNotFound so
// foreign environment IDs cannot be enumerated (w31/195).
type EnvironmentResolver interface {
	ResolveForCreate(ctx context.Context, environmentID, workspaceID string) (EnvironmentAssignment, error)
}

type blueprintSyncKey struct{}

// WithBlueprintSync marks ctx as a Blueprint's own sync: the auto-sync worker
// applying a pushed render.yaml (w3/m292). Render applies such an update in a
// protected environment whoever pushed it ("non-Admin workspace members can
// still modify those resources by publishing an update to the corresponding
// render.yaml file", render.com/docs/projects), so the gates on changing a
// protected environment's resources, creating in it and moving into it admit
// it, after apps.requireStackReach has decided, before the sync's first write,
// that the Blueprint may place there. Moving a resource out stays an Admin's.
// Only platform code reading a durable Blueprint row may set it, as with
// WithActingTenant.
func WithBlueprintSync(ctx context.Context) context.Context {
	return context.WithValue(ctx, blueprintSyncKey{}, true)
}

// BlueprintSync reports a Blueprint's own sync (WithBlueprintSync). A context
// carrying an Identity is a member's call — a manual sync stays gated — so the
// mark counts only without one.
func BlueprintSync(ctx context.Context) bool {
	if _, ok := IdentityFrom(ctx); ok {
		return false
	}
	marked, _ := ctx.Value(blueprintSyncKey{}).(bool)
	return marked
}

// blueprintSyncRelations are what applying a render.yaml asks of its workspace:
// reading it, writing its resources, and reading the values the file wires
// between them. can_manage is not one, so a sync changes no environment's
// protection.
var blueprintSyncRelations = map[string]bool{RelCanView: true, RelCanCreate: true, RelCanViewSensitive: true}

// admitBlueprintSync decides for a caller with no identity: ErrForbidden,
// unless it is a Blueprint's own sync acting in the workspace of its durable
// row. What that sync may reach inside a protected environment is
// apps.requireStackReach's to decide, before its first write.
func admitBlueprintSync(ctx context.Context, relation, object string) error {
	acting, ok := ActingTenantFrom(ctx)
	if !ok || !BlueprintSync(ctx) || !blueprintSyncRelations[relation] || object != WorkspaceObject(acting) {
		return ErrForbidden
	}
	return nil
}

type placementClearedKey struct{}

// WithPlacementCleared records that this request already passed what a
// protected placement in workspaceID asks (EnvironmentPlacementGuard) — a Blueprint
// apply's whole-manifest pre-check — so the per-resource creates that follow
// need not repeat it (w3/m292).
func WithPlacementCleared(ctx context.Context, workspaceID string) context.Context {
	return context.WithValue(ctx, placementClearedKey{}, workspaceID)
}

// PlacementCleared reports whether WithPlacementCleared covers workspaceID.
func PlacementCleared(ctx context.Context, workspaceID string) bool {
	cleared, _ := ctx.Value(placementClearedKey{}).(string)
	return cleared != "" && cleared == workspaceID
}

// EnvironmentPlacementGuard is the optional half of an EnvironmentResolver
// that authorizes placing a resource in the environment it resolved: Render
// lets only workspace Admins create resources in a protected environment or
// move them into it (render.com/docs/projects; w3/m281). environments.Service's
// resolver implements it; a resolver without it (test fixtures) places freely.
type EnvironmentPlacementGuard interface {
	RequirePlacement(ctx context.Context, assignment EnvironmentAssignment) error
}

// ResolveEnvironmentForCreate is the create-time assignment lookup shared by
// every resource kind that can join an environment (services, Postgres, Key
// Value, environment groups, recoveries, Blueprint services). An empty
// environmentID means unassigned and resolves to the zero assignment; a
// non-empty one needs both a wired resolver and a known workspace, since an
// environment is only meaningful inside one. A resolved environment must
// then admit the placement (EnvironmentPlacementGuard), so every create and
// move-in that resolves here inherits the protected-environment Admin gate.
func ResolveEnvironmentForCreate(ctx context.Context, resolver EnvironmentResolver, environmentID, workspaceID string) (EnvironmentAssignment, error) {
	assignment, err := ResolveEnvironmentMembership(ctx, resolver, environmentID, workspaceID)
	if err != nil || assignment.ID == "" {
		return assignment, err
	}
	if guard, ok := resolver.(EnvironmentPlacementGuard); ok {
		if err := guard.RequirePlacement(ctx, assignment); err != nil {
			return EnvironmentAssignment{}, err
		}
	}
	return assignment, nil
}

// ResolveEnvironmentMembership is ResolveEnvironmentForCreate without the
// placement gate, for re-reading the environment a resource already belongs
// to: a Blueprint re-apply that leaves a service where it is places nothing,
// and Render lets non-Admins update Blueprint-managed resources in a protected
// environment.
func ResolveEnvironmentMembership(ctx context.Context, resolver EnvironmentResolver, environmentID, workspaceID string) (EnvironmentAssignment, error) {
	if environmentID == "" {
		return EnvironmentAssignment{}, nil
	}
	if resolver == nil || workspaceID == "" {
		return EnvironmentAssignment{}, ErrWorkspacesUnavailable
	}
	return resolver.ResolveForCreate(ctx, environmentID, workspaceID)
}

// RESTEnvironmentNotFound is err in Render's words when it says the
// environmentId a REST create sent names no environment the caller can find
// (ResolveEnvironmentForCreate's NotFound("environment")), and any other err
// as it is. Render's service, Postgres, Key Value and env group creates answer
// 404 `not found: environment: <id>` (read live 2026-12-25 and 2026-12-26,
// w6/m1169, w6/425). The id is repeated only when it is made of an id's
// characters (RepeatedID, ADR006), where Render repeats it as sent. GraphQL
// and MCP keep `environment not found`.
func RESTEnvironmentNotFound(err error, environmentID string) error {
	if NotFoundResource(err) != "environment" {
		return err
	}
	return environmentNotFound(environmentID)
}

// environmentNotFound is Render's `not found: environment: <id>`.
func environmentNotFound(environmentID string) error {
	return NotFoundSentence("not found: environment" + RepeatedID(": ", environmentID))
}

// EnvironmentSettler is the optional half of an EnvironmentResolver that keeps
// a member in step with its environment's access settings. Whoever places a
// resource stamps it with the settings it read before, and a change saved in
// between reaches only the members it finds (w34-routine/635).
type EnvironmentSettler interface {
	// SettleMember applies the environment's access settings to its members,
	// unless they still are the ones a member was just stamped with: its
	// isolation and its inbound-IP layer. serviceID names a member that is a
	// service with a row, "" any other. The row is a service's membership, so
	// one that another call has moved on gets the settings of where it is now
	// (w34-routine/636), also when it was just taken out of its environment and
	// environmentID is "".
	SettleMember(ctx context.Context, serviceID, environmentID string, isolated bool, ipLayer []string) error
}

// SettleEnvironmentMember makes member enforce what its environment has saved
// by now. Its writer calls it after the write that placed member, with the
// labels and the inbound-IP layer that write carried: a change saved later
// finds the member itself. It may wait for others to apply the environment's
// settings, so call it holding none of the store's request locks.
func SettleEnvironmentMember(ctx context.Context, resolver EnvironmentResolver, member client.Object, ipLayer []string) error {
	settler, ok := resolver.(EnvironmentSettler)
	if !ok {
		return nil
	}
	labels := member.GetLabels()
	serviceID := ""
	if labels[appv1alpha1.ManagedAppLabel] == appv1alpha1.ManagedAppLabelValue {
		serviceID = labels[LabelAppID]
	}
	if serviceID == "" && labels[LabelEnvironment] == "" {
		return nil
	}
	return settler.SettleMember(ctx, serviceID, labels[LabelEnvironment], HasNetworkIsolation(labels), ipLayer)
}

// SettleNew makes a resource created a moment ago enforce what its workspace
// (SettleWorkspaceIPLayer) and its environment (SettleEnvironmentMember) have
// saved by now. ipLayer is the environment's inbound-IP layer it was created
// with.
func (b *Base) SettleNew(ctx context.Context, resolver EnvironmentResolver, created client.Object, ipLayer []string) error {
	if _, err := SettleWorkspaceIPLayer(ctx, b.Client, b.WorkspaceIPRules, created); err != nil {
		return err
	}
	return SettleEnvironmentMember(ctx, resolver, created, ipLayer)
}

// SettleNewMember is SettleNew for a datastore. One that cannot be given those
// settings is deleted again, so that the refused create can be sent again.
func (b *Base) SettleNewMember(ctx context.Context, resolver EnvironmentResolver, member client.Object, ipLayer []string) error {
	if err := b.SettleNew(ctx, resolver, member, ipLayer); err != nil {
		return b.RollbackCreate(ctx, member, err)
	}
	return nil
}

// RollbackCreate deletes a resource created a moment ago whose create could not
// be finished, also once ctx has ended, and answers cause.
func (b *Base) RollbackCreate(ctx context.Context, obj client.Object, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := client.IgnoreNotFound(b.Client.Delete(ctx, obj)); err != nil {
		log.Printf("core: rolling back the create of %s: %v", obj.GetName(), err)
	}
	return cause
}

// BlankEnvironment refuses an environmentId that was sent and is blank; leftOut
// says what leaving it out does. The resolvers above read "" as unassigned, so
// each surface refuses a blank one before that: a caller whose variable was
// empty got a resource outside the environment it meant, and outside that
// environment's protection, isolation and inbound rules (w34-routine/618).
func BlankEnvironment(environmentID *string, leftOut string) error {
	return BlankArgument(environmentID, "environmentId must name an environment; leave it out to "+leftOut)
}

// CreateInNoEnvironment is BlankEnvironment's leftOut for a create.
const CreateInNoEnvironment = "create it in none"

// ApplyGrouping stamps (or clears) the project/environment labels on a
// datastore, with the isolation label an isolated environment's members carry,
// and returns the environment's projected inbound-IP layer (w4/m28) for the
// caller's Spec.EnvironmentIPAllowList — a grouped resource inherits the layer,
// an ungrouped one sheds both labels and layer.
func ApplyGrouping(obj client.Object, assignment EnvironmentAssignment) []string {
	labels := obj.GetLabels()
	if assignment.ID == "" {
		delete(labels, LabelProject)
		delete(labels, LabelEnvironment)
		delete(labels, LabelNetworkIsolation)
		return nil
	}
	if labels == nil {
		labels = map[string]string{}
	}
	labels[LabelProject] = assignment.ProjectID
	labels[LabelEnvironment] = assignment.ID
	if assignment.NetworkIsolationEnabled {
		labels[LabelNetworkIsolation] = assignment.ID
	} else {
		delete(labels, LabelNetworkIsolation)
	}
	obj.SetLabels(labels)
	return EnvironmentLayerCIDRs(assignment.IPAllowList)
}

// SetLabel gives obj the label key, or takes it away when value is "", and
// reports whether that changed it.
func SetLabel(obj client.Object, key, value string) bool {
	labels := obj.GetLabels()
	if labels[key] == value {
		return false
	}
	if value == "" {
		delete(labels, key)
	} else {
		if labels == nil {
			labels = map[string]string{}
		}
		labels[key] = value
	}
	obj.SetLabels(labels)
	return true
}

// TenantLabels is the dual stamp every tenant-owned CR carries: the tenant
// label scopes ownerId reads, and the workspace label is what the controllers
// propagate onto pod metadata for same-workspace NetworkPolicy selectors
// (docs/ADR022-tenant-isolation.md). One definition so the pair cannot drift.
func TenantLabels(workspaceID string) map[string]string {
	return map[string]string{LabelTenant: workspaceID, LabelWorkspace: workspaceID}
}
