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
	"context"
	"errors"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprintProtectedPlacementProblems is every declared resource a Blueprint
// apply would create in, or move into or out of, a protected environment while
// the caller is not a workspace Admin (render.com/docs/projects; w3/m281). The
// apply runs it before its first write, so a refusal writes nothing, and
// validation reports each as a located entry, so the plan shows it. A resource
// the apply leaves in place is never listed: Render lets non-Admins update
// Blueprint-managed resources in a protected environment, and a Blueprint's
// own (auto-)sync applies whoever pushed (core.BlueprintSync, w3/m292).
//
// A grouping counts as protected when its environment is protected now or the
// manifest arms it, so a new protected environment admits no non-Admin
// creates either — the same answer the create path's resolver gives the apply.
func (s *Service) blueprintProtectedPlacementProblems(ctx context.Context, st parsedStack, snap *workspaceSnapshot, renames map[string]blueprintEnvGroupRename) (refused blueprintResourceErrors, cleared bool, err error) {
	tenantID, scoped := s.Tenant(ctx)
	if !scoped || s.BlueprintGroups == nil || core.BlueprintSync(ctx) || !st.hasPlacementIntent() {
		return nil, false, nil
	}
	placements, err := s.blueprintEnvironmentPlacements(ctx, snap, st.groupings)
	if err != nil || !placements.anyProtected() {
		return nil, false, err
	}
	var candidates []blueprintResourceError
	refuse := func(kind BlueprintResourceKind, name, environmentID string) {
		candidates = append(candidates, blueprintResourceError{kind: kind, name: name, err: core.ProtectedPlacementRefusal(environmentID)})
	}
	if len(st.services) > 0 {
		services, err := snap.services(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, svc := range st.services {
			current := placementOf{}
			if existing := services[svc.req.Name]; existing != nil {
				current = placedIn(existing.Labels)
			}
			if envID, refused := placements.check(svc.grouping, svc.ungrouped, current); refused {
				refuse(BlueprintResourceService, svc.req.Name, envID)
			}
		}
	}
	if len(st.databases) > 0 {
		databases, err := snap.databases(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, db := range st.databases {
			current := placementOf{}
			if existing, _ := uniqueDatabaseByDisplayName(databases.Items, scoped, tenantID, db.name); existing != nil {
				current = placedIn(existing.Labels)
			}
			if envID, refused := placements.check(db.grouping, db.ungrouped, current); refused {
				refuse(BlueprintResourcePostgres, db.name, envID)
			}
		}
	}
	if len(st.keyValues) > 0 {
		keyValues, err := snap.keyValues(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, kv := range st.keyValues {
			current := placementOf{}
			if existing, _ := uniqueKeyValueByDisplayName(keyValues.Items, scoped, tenantID, kv.name); existing != nil {
				current = placedIn(existing.Labels)
			}
			if envID, refused := placements.check(kv.grouping, kv.ungrouped, current); refused {
				refuse(BlueprintResourceKeyValue, kv.name, envID)
			}
		}
	}
	if len(st.envGroups) > 0 && s.EnvGroups != nil {
		var current map[string]string
		if s.EnvGroupPlacements != nil {
			if current, err = s.EnvGroupPlacements(ctx); err != nil {
				return nil, false, err
			}
		}
		for _, g := range st.envGroups {
			// A group declared at the top level keeps its scope: the apply
			// moves only a grouped or ungrouped one (applyStackEnvGroups).
			if g.grouping == "" && !g.ungrouped {
				continue
			}
			// A group renamed outside the file reads by its live name, as
			// the plan and the apply do: the placements are keyed by the
			// name the group has now, and reading by the declared name
			// would mistake it for a create and miss the protected
			// environment a move leaves.
			name := g.name
			if renamed, ok := renames[g.name]; ok {
				name = renamed.current
			}
			envID, exists := current[name]
			if envID, refused := placements.check(g.grouping, g.ungrouped, placementOf{exists: exists, environmentID: envID, unknown: current == nil}); refused {
				refuse(BlueprintResourceEnvVarGroup, g.name, envID)
			}
		}
	}
	if len(candidates) == 0 {
		return nil, false, nil
	}
	// A cleared apply skips the check of each placement.
	err = s.placementAdmin(ctx, tenantID)
	switch {
	case err == nil:
		return nil, true, nil
	case !errors.Is(err, core.ErrForbidden):
		return nil, false, err
	case !core.IsRoleRefusal(err):
		// Refused for a cause of its own, such as the credential: say so, as
		// core.PlacementRefusal does.
		for i := range candidates {
			candidates[i].err = err
		}
	}
	return candidates, false, nil
}

// placementAdmin is what environments.Service asks of a create in, or a move
// into or out of, a protected environment of tenantID (RequirePlacement): a
// fresh workspace-manage, then the credential class.
func (s *Service) placementAdmin(ctx context.Context, tenantID string) error {
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(tenantID)); err != nil {
		return err
	}
	return s.AuthorizeExportClass(ctx)
}

// requireBlueprintPlacement is blueprintProtectedPlacementProblems as the
// apply's refusal: the first resource it names, as a 403. When an Admin passed
// the check it returns ctx marked cleared, so the apply's creates skip the
// per-resource fresh check (w3/m292).
func (s *Service) requireBlueprintPlacement(ctx context.Context, st parsedStack, snap *workspaceSnapshot, renames map[string]blueprintEnvGroupRename) (context.Context, error) {
	refused, cleared, err := s.blueprintProtectedPlacementProblems(ctx, st, snap, renames)
	if cleared {
		tenantID, _ := s.Tenant(ctx)
		return core.WithPlacementCleared(ctx, tenantID), nil
	}
	if err != nil || len(refused) == 0 {
		return ctx, err
	}
	return ctx, refused
}

// placementOf is a declared resource's current placement: whether it exists,
// and the environment it is in ("" for none). unknown marks a current
// environment the check could not read, which counts as a move.
type placementOf struct {
	exists        bool
	environmentID string
	unknown       bool
}

// placedIn is the placement of an existing resource carrying labels.
func placedIn(labels map[string]string) placementOf {
	return placementOf{exists: true, environmentID: labels[core.LabelEnvironment]}
}

// blueprintPlacements is the workspace's environments as the protected
// placement check and the plan need them: protection by id, and each declared
// grouping's target (its environment and project ids, each "" while the apply
// has yet to create it), protection, network isolation and the settings of
// its own the apply changes. projects names every project the store lists,
// for the build-source scope check: a declared project resolves to the same
// id the apply creates or finds.
type blueprintPlacements struct {
	protected map[string]bool
	targets   map[string]groupingTarget
	projects  map[string]string
	// envLabels maps an existing environment storage id to "project / env"
	// for Blueprint plan display (w3/m719).
	envLabels map[string]string
}

type groupingTarget struct {
	environmentID string
	projectID     string
	protected     bool
	// isolated is the network isolation the apply leaves the environment
	// with (parsedGrouping.desiredIsolation).
	isolated bool
	// wasProtected, desiredProtected, and wasIsolated record live vs desired
	// environment settings for per-field plan summaries.
	wasProtected     bool
	desiredProtected bool
	wasIsolated      bool
	// changed are the render.yaml paths of the existing environment's own
	// settings the apply changes (environmentControls.changed).
	changed []string
}

func (p blueprintPlacements) anyProtected() bool {
	for _, protected := range p.protected {
		if protected {
			return true
		}
	}
	for _, target := range p.targets {
		if target.protected {
			return true
		}
	}
	return false
}

// check reports whether placing a resource declared under grouping (or at the
// top level, ungrouped) from current is a protected placement, and the
// protected environment it names. A resource declared without a placement
// stays where it is.
func (p blueprintPlacements) check(grouping string, ungrouped bool, current placementOf) (string, bool) {
	var target groupingTarget
	switch {
	case grouping != "":
		target = p.targets[grouping]
	case ungrouped:
		// Declared ungrouped: the apply takes it out of any environment.
	default:
		return "", false
	}
	if !current.exists && !current.unknown {
		// A create.
		if target.protected {
			return target.environmentID, true
		}
		return "", false
	}
	if !current.unknown && current.environmentID == target.environmentID && target.environmentID != "" {
		return "", false // stays put
	}
	if !current.unknown && current.environmentID == "" && target.environmentID == "" && grouping == "" {
		return "", false // stays unassigned
	}
	if target.protected {
		return target.environmentID, true
	}
	if p.protected[current.environmentID] {
		return current.environmentID, true
	}
	return "", false
}

// moves names the placement paths applying a resource declared under grouping
// (or in the ungrouped: list) changes, from the placement its labels hold:
// "environment" when it lands in another environment or in none, "project"
// when in another project or in none, and, for a service (isolation), its
// "networkIsolation" when it stays in an environment whose isolation the
// apply turns on or off (in another environment the move already says so). A
// grouping the apply has yet to create is always a move; a resource declared
// without a placement stays where it is. It is diffPlacement, the comparison
// the apply makes, so a plan lists every change its approval applies (w9/094).
func (p blueprintPlacements) moves(grouping string, ungrouped, isolation bool, labels map[string]string) []string {
	var target groupingTarget
	switch {
	case grouping != "":
		target = p.targets[grouping]
	case !ungrouped:
		return nil
	}
	diff := diffPlacement(labels, core.EnvironmentAssignment{ID: target.environmentID, ProjectID: target.projectID, NetworkIsolationEnabled: target.isolated})
	if grouping != "" {
		// No label can hold the id of a grouping the apply has yet to create.
		diff.environment = diff.environment || target.environmentID == ""
		diff.project = diff.project || target.projectID == ""
	}
	var paths []string
	if diff.environment {
		paths = append(paths, "environment")
	}
	if diff.project {
		paths = append(paths, "project")
	}
	if isolation && diff.isolation && !diff.environment {
		paths = append(paths, "networkIsolation")
	}
	return paths
}

// buildSourceProject is the id of the project a build source entry is
// declared under, "" for a root entry; ok reports whether the store named
// it. It mirrors buildSourceProjectID: the apply creates a project it has
// yet to see, whose fresh id no existing carrier already carries, so an
// unknown name is a scope mismatch there, never a pass.
func (p blueprintPlacements) buildSourceProject(project string) (id string, ok bool) {
	if project == "" {
		return "", true
	}
	id, ok = p.projects[project]
	return id, ok
}

// blueprintEnvironmentPlacements resolves each grouping the manifest declares
// against the environments in snap's workspace, as applyBlueprintGroupingsWith
// will.
func (s *Service) blueprintEnvironmentPlacements(ctx context.Context, snap *workspaceSnapshot, groupings []parsedGrouping) (blueprintPlacements, error) {
	out := blueprintPlacements{
		protected: map[string]bool{},
		targets:   map[string]groupingTarget{},
		projects:  map[string]string{},
		envLabels: map[string]string{},
	}
	rows, err := snap.groupings(ctx)
	if err != nil {
		return out, err
	}
	projects, environments := rows.projects, rows.environments
	byName := make(map[string]map[string]store.Environment, len(projects))
	projectName := make(map[string]string, len(projects))
	projectID := make(map[string]string, len(projects))
	for _, project := range projects {
		projectName[project.ID] = project.Name
		projectID[project.Name] = project.ID
		out.projects[project.Name] = project.ID
		byName[project.Name] = map[string]store.Environment{}
	}
	for _, e := range environments {
		name, ok := projectName[e.ProjectID]
		if !ok {
			continue
		}
		out.protected[e.ID] = e.ProtectedStatus == core.ProtectedStatusProtected
		out.envLabels[e.ID] = name + " / " + e.Name
		byName[name][e.Name] = e
	}
	for _, g := range groupings {
		e, exists := byName[g.projectName][g.environmentName]
		target := groupingTarget{projectID: projectID[g.projectName], isolated: g.desiredIsolation(e.NetworkIsolationEnabled)}
		if exists {
			target.environmentID = e.ID
			target.protected = out.protected[e.ID]
			target.wasProtected = out.protected[e.ID]
			target.desiredProtected = out.protected[e.ID]
			target.wasIsolated = e.NetworkIsolationEnabled
			target.changed = g.controls(e).changed(e)
		}
		if g.protectionSpecified {
			target.desiredProtected = g.protectedStatus == core.ProtectedStatusProtected
			if target.desiredProtected {
				target.protected = true
			}
		}
		out.targets[blueprintGroupingKey(g.projectName, g.environmentName)] = target
	}
	return out, nil
}
