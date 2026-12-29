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

package apps

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// workspaceSnapshot is one Blueprint request's list of each of its workspace's
// resource kinds (Apps, Databases and Key Values), shared by the reads of a kind
// before the request writes that kind: the action plan, the detachment check,
// the ownership check, reference resolution and the apply's display-name
// lookups (w5/124, w5/132). bex-api's client is uncached, so each list is an
// API-server round trip returning every resource of that kind in the
// workspace. A kind is listed on first use. A read after a write lists for
// itself, since a snapshot would miss the CRs the write created. Two readers
// follow the writes: the services an apply answers (readBackStackServices,
// w34-routine/566) and a Blueprint create's resources view (w5/141). The
// ownership stamp, the apply's last write but for the env-group rolls,
// re-reads the workspace through the apply's snapshot (forget), and both read
// what it listed. After a roll they list it again.
//
// A resource whose deletion Kubernetes has accepted (a DeletionTimestamp, kept
// alive only by its finalizer's teardown) is not listed: every by-id read
// already answers 404 for it (core.NotFoundIfDeleting, w3/m81), and on Render
// a deleted resource the Blueprint defines is missing, so the next plan
// recreates it (render.com/docs/infrastructure-as-code). Counting it made a
// re-created Blueprint plan no_changes against a service the customer had
// just deleted (w2/m256 t014).
type workspaceSnapshot struct {
	s        *Service
	tenantID string
	// rawApps is the workspace's one App listing, carriers included;
	// appList is its services.
	rawApps      *appv1alpha1.AppList
	appList      *appv1alpha1.AppList
	serviceMap   map[string]*appv1alpha1.App
	databaseList *appv1alpha1.DatabaseList
	// databaseFreeSlots is the same Database listing's one-free-slot view
	// (w4/m241), taken before the deleting databases are dropped: one being
	// deleted still holds the slot until its deletion finishes (w6/m129).
	databaseFreeSlots []core.FreeSlotInstance
	keyValueList      *appv1alpha1.KeyValueList
	// keyValueFreeSlots is the same KeyValue listing's one-free-slot view
	// (w4/m241), taken before the deleting stores are dropped: one being
	// deleted still holds the slot until its deletion finishes (w6/m129).
	keyValueFreeSlots []core.FreeSlotInstance
	// buildSourceMap is the workspace's build source carriers by name.
	buildSourceMap map[string]*appv1alpha1.App
	// deletingServices are the manifest-facing names of the workspace's
	// services still being torn down: absent from every map above, but their
	// App object still holds the name a re-create would write.
	deletingServices map[string]bool
	// groupingRows are the workspace's projects and environments, which the
	// protected-placement check and the plan's moves both resolve the declared
	// groupings against (w9/094).
	groupingRows *workspaceGroupingRows
	// claims are the workspace's durable Blueprint claims (claimOwners).
	claims map[store.BlueprintResourceKey]string
	// followed is the Blueprint whose datastore claims the listings follow
	// (followBlueprintDatastores, w33/m959): datastoreClaims are the ids its
	// claims record for the Postgres and Key Value names its file declares,
	// datastoreRenames each of those renamed outside the file, which the
	// listings show under its declared name, and datastoreRefusals each
	// declared name another datastore has taken since.
	followed          string
	datastoreClaims   map[store.BlueprintResourceKey]string
	datastoreRenames  map[store.BlueprintResourceKey]datastoreRename
	datastoreRefusals map[store.BlueprintClaimKind]blueprintResourceErrors
}

type workspaceGroupingRows struct {
	projects     []store.Project
	environments []store.Environment
}

func (s *Service) newWorkspaceSnapshot(ctx context.Context) *workspaceSnapshot {
	tenantID, _ := s.Tenant(ctx)
	return &workspaceSnapshot{s: s, tenantID: tenantID}
}

// forget drops what the snapshot has listed, so its next reads see the
// workspace as it is now. The Blueprint the listings follow stays.
func (snap *workspaceSnapshot) forget() {
	snap.rawApps, snap.appList, snap.serviceMap, snap.databaseList, snap.keyValueList, snap.buildSourceMap = nil, nil, nil, nil, nil, nil
	snap.databaseFreeSlots = nil
	snap.keyValueFreeSlots = nil
	snap.deletingServices, snap.groupingRows, snap.claims = nil, nil, nil
}

// claimOwners reads the workspace's durable Blueprint claims (w8/m40) once for
// a whole manifest (w5/114): each claimed resource's managing Blueprint.
// Without a Blueprint store there are none.
func (snap *workspaceSnapshot) claimOwners(ctx context.Context) (map[store.BlueprintResourceKey]string, error) {
	if snap.claims != nil || snap.s.Blueprints == nil {
		return snap.claims, nil
	}
	owners, err := snap.s.Blueprints.BlueprintResourceOwners(ctx, snap.claimTenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("reading the workspace's Blueprint claims: %w", err)
	}
	if owners == nil {
		owners = map[store.BlueprintResourceKey]string{}
	}
	snap.claims = owners
	return owners, nil
}

// groupings lists the workspace's projects and environments from the grouping
// store, once: in one query when the store offers a workspace-wide listing,
// rather than one per project.
func (snap *workspaceSnapshot) groupings(ctx context.Context) (workspaceGroupingRows, error) {
	if snap.groupingRows != nil {
		return *snap.groupingRows, nil
	}
	groups := snap.s.BlueprintGroups
	projects, err := groups.ListProjects(ctx, snap.tenantID)
	if err != nil {
		return workspaceGroupingRows{}, err
	}
	var environments []store.Environment
	if all, ok := groups.(interface {
		ListWorkspaceEnvironments(ctx context.Context, tenantID string) ([]store.Environment, error)
	}); ok {
		if environments, err = all.ListWorkspaceEnvironments(ctx, snap.tenantID); err != nil {
			return workspaceGroupingRows{}, err
		}
	} else {
		for _, project := range projects {
			listed, err := groups.ListEnvironments(ctx, project.ID)
			if err != nil {
				return workspaceGroupingRows{}, err
			}
			environments = append(environments, listed...)
		}
	}
	snap.groupingRows = &workspaceGroupingRows{projects: projects, environments: environments}
	return *snap.groupingRows, nil
}

// apps lists the workspace's Apps the way its datastores are listed: by tenant
// label in every namespace, since they may straddle the shared namespace and
// the workspace's own (w5/125). Its readers hold pointers into the list, so
// none may reorder it, and only the ownership stamp's label patches write to
// its objects.
func (snap *workspaceSnapshot) apps(ctx context.Context) (*appv1alpha1.AppList, error) {
	if snap.appList == nil {
		raw, err := snap.allApps(ctx)
		if err != nil {
			return nil, err
		}
		list := &appv1alpha1.AppList{}
		for i := range raw.Items {
			if !core.IsBuildSource(&raw.Items[i]) {
				list.Items = append(list.Items, raw.Items[i])
			}
		}
		snap.appList = list
	}
	return snap.appList, nil
}

// allApps is the workspace's Apps, build source carriers included, listed
// once for services and build sources alike.
func (snap *workspaceSnapshot) allApps(ctx context.Context) (*appv1alpha1.AppList, error) {
	if snap.rawApps == nil {
		listed := &appv1alpha1.AppList{}
		if err := snap.s.Client.List(ctx, listed, snap.s.DatastoreListOptions(snap.tenantID)...); err != nil {
			return nil, err
		}
		list := &appv1alpha1.AppList{}
		deleting := map[string]bool{}
		for i := range listed.Items {
			app := &listed.Items[i]
			if app.DeletionTimestamp.IsZero() {
				list.Items = append(list.Items, *app)
				continue
			}
			if app.Labels[core.LabelTenant] == snap.tenantID && !core.IsBuildSource(app) {
				deleting[core.AppPublicName(app)] = true
			}
		}
		snap.rawApps, snap.deletingServices = list, deleting
	}
	return snap.rawApps, nil
}

// serviceDeleting reports whether a service the workspace no longer has (it
// is not in services) is still being torn down under name.
func (snap *workspaceSnapshot) serviceDeleting(ctx context.Context, name string) (bool, error) {
	if _, err := snap.allApps(ctx); err != nil {
		return false, err
	}
	return snap.deletingServices[name], nil
}

// services keys the workspace's Apps by the name a manifest declares them
// under: the one resolution a Blueprint's plan and its apply share, so the
// apply updates the object the plan names (w5/m133).
//
//   - The key is the manifest-facing name (core.AppPublicName), never the
//     object name or a displayed name: store-managed Apps carry a tenant
//     prefix (CRName), and keying by object name reported live services as
//     fresh creates in the plan an approver reviews (round-21 finding 7).
//   - Only the workspace's own Apps count, whatever else the caller can reach;
//     a request with no workspace counts only Apps no workspace owns.
//   - Of a name's copies, the one in its workspace's own namespace answers; a
//     service still only in the shared namespace (mid ADR043 D8) answers from
//     there. Two copies in the answering namespace are refused: list order
//     would otherwise pick which one the plan diffs against (w6/m125).
func (snap *workspaceSnapshot) services(ctx context.Context) (map[string]*appv1alpha1.App, error) {
	if snap.serviceMap != nil {
		return snap.serviceMap, nil
	}
	apps, err := snap.apps(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	copies := map[string][]*appv1alpha1.App{}
	for i := range apps.Items {
		app := &apps.Items[i]
		if app.Labels[core.LabelTenant] != snap.tenantID {
			continue
		}
		name := core.AppPublicName(app)
		if copies[name] == nil {
			names = append(names, name)
		}
		copies[name] = append(copies[name], app)
	}
	byName := make(map[string]*appv1alpha1.App, len(names))
	for _, name := range names {
		answering := copies[name][0].Namespace
		for _, app := range copies[name] {
			if core.AppInOwnWorkspaceNamespace(app) {
				answering = app.Namespace
				break
			}
		}
		for _, app := range copies[name] {
			if app.Namespace != answering {
				continue
			}
			if byName[name] != nil {
				return nil, fmt.Errorf("%w: service name %q is already used more than once in this workspace", core.ErrConflict, name)
			}
			byName[name] = app
		}
	}
	aliasLegacyResourceNames(byName)
	snap.serviceMap = byName
	return byName, nil
}

// carriers lists the workspace's build-source carriers: the stop-mark
// assessment's siblings beside services. The sweeper marks carriers too, and
// a carrier can be the only marked App — a workspace with just a carrier
// that exhausted its pipeline minutes — so a services-only listing would miss
// a stop the interactive create inherits. Pointers into the snapshot's one
// listing, read-only like services' readers hold.
func (snap *workspaceSnapshot) carriers(ctx context.Context) ([]*appv1alpha1.App, error) {
	apps, err := snap.allApps(ctx)
	if err != nil {
		return nil, err
	}
	var out []*appv1alpha1.App
	for i := range apps.Items {
		app := &apps.Items[i]
		if core.IsBuildSource(app) && app.Labels[core.LabelTenant] == snap.tenantID {
			out = append(out, app)
		}
	}
	return out, nil
}

func (snap *workspaceSnapshot) databases(ctx context.Context) (*appv1alpha1.DatabaseList, error) {
	if snap.databaseList == nil {
		list, err := snap.s.listWorkspaceDatabases(ctx, snap.tenantID)
		if err != nil {
			return nil, err
		}
		snap.databaseFreeSlots = postgres.FreeSlots(list.Items, snap.tenantID)
		list.Items = slices.DeleteFunc(list.Items, func(d appv1alpha1.Database) bool { return !d.DeletionTimestamp.IsZero() })
		snap.databaseList = list
		snap.followDatabaseClaims()
	}
	return snap.databaseList, nil
}

// freeDatabaseSlots is the workspace's databases as the one-free-slot rule
// sees them, deleting ones included, from the snapshot's one Database listing.
func (snap *workspaceSnapshot) freeDatabaseSlots(ctx context.Context) ([]core.FreeSlotInstance, error) {
	if _, err := snap.databases(ctx); err != nil {
		return nil, err
	}
	return snap.databaseFreeSlots, nil
}

func (snap *workspaceSnapshot) keyValues(ctx context.Context) (*appv1alpha1.KeyValueList, error) {
	if snap.keyValueList == nil {
		list, err := snap.s.listWorkspaceKeyValues(ctx, snap.tenantID)
		if err != nil {
			return nil, err
		}
		snap.keyValueFreeSlots = keyvalue.FreeSlots(list.Items, snap.tenantID)
		list.Items = slices.DeleteFunc(list.Items, func(kv appv1alpha1.KeyValue) bool { return !kv.DeletionTimestamp.IsZero() })
		snap.keyValueList = list
		snap.followKeyValueClaims()
	}
	return snap.keyValueList, nil
}

// freeKeyValueSlots is the workspace's stores as the one-free-slot rule sees
// them, deleting ones included, from the snapshot's one KeyValue listing.
func (snap *workspaceSnapshot) freeKeyValueSlots(ctx context.Context) ([]core.FreeSlotInstance, error) {
	if _, err := snap.keyValues(ctx); err != nil {
		return nil, err
	}
	return snap.keyValueFreeSlots, nil
}

// aliasLegacyResourceNames lets a Blueprint keep finding a service created
// before w4/385 or w6/465 changed the name mapping: it is labelled with the
// old name ("resource" or "resource-<hash>" for a name with no Latin letters,
// accents dropped otherwise), while its display name now maps to a different
// one. Without the alias the plan would create a second service and orphan the
// first. An unlabelled service is its own typed name: one kept unchanged before
// w8/230 ("my--app") now maps elsewhere ("my-app"). A name the new mapping
// already owns is never displaced.
func aliasLegacyResourceNames(byName map[string]*appv1alpha1.App) {
	for name, app := range maps.Clone(byName) {
		label := cmp.Or(app.Spec.DisplayName, name)
		if !slices.Contains(legacyBlueprintResourceSlugs(label), name) {
			continue
		}
		if current := blueprintResourceSlug(label); current != name && byName[current] == nil {
			byName[current] = app
		}
	}
}
