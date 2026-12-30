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
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// requireBlueprintManifestViewGrants enforces scoped API-key resource view
// grants for a raw manifest before persisting or consulting workspace state
// (w34-routine/066). A manifest that fails compilation reads no workspace state.
func (s *Service) requireBlueprintManifestViewGrants(ctx context.Context, manifest, blueprintID string) error {
	source, ir, problems, err := s.compileBlueprint(ctx, manifest, "")
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return s.RequireMissingKeyGrants(ctx, core.KeyBlueprintsView)
	}
	st, _ := parseCompiledStack(blueprintParseOverrides{containing: true}, source, ir)
	return s.requireBlueprintValidationKeyGrants(ctx, ir, st, blueprintID)
}

// requireBlueprintValidationKeyGrants enforces scoped API-key view grants for
// every resource family a Blueprint validation, preview, or plan inspects
// against live workspace state (w34-routine/066):
//   - blueprints.view always;
//   - services.view for declared services, undeclared service references, or
//     build-source links;
//   - postgres.view for declared databases or fromDatabase references;
//   - keyvalue.view for declared Key Value stores or fromService Key Value refs;
//   - envgroups.view for declared env groups, fromGroup links, or live/state
//     envVarKey copies that inspect linked groups;
//   - buildsources.view for declared or linked build sources;
//   - projects.view for projects/environments or explicit ungrouped placements;
//   - workspace.registry.view for fromRegistryCreds references;
//   - plus the view grant of any resource family currently claimed by
//     blueprintID that the manifest omits (needed to compute detachments).
//
// Human sessions and All API keys return nil immediately without extra reads;
// grant-store outages fail closed with core.ErrAuthzUnavailable.
func (s *Service) requireBlueprintValidationKeyGrants(ctx context.Context, ir BlueprintIR, st parsedStack, blueprintID string) error {
	g, err := s.KeyGrant(ctx)
	if err != nil {
		return err
	}
	if g.All {
		return nil
	}

	var needed []core.KeyAction
	add := func(a core.KeyAction) {
		if !slices.Contains(needed, a) {
			needed = append(needed, a)
		}
	}
	add(core.KeyBlueprintsView)

	if len(st.services) > 0 || st.linksBuildSources() || st.referencesServices() {
		add(core.KeyServicesView)
	}
	if len(st.databases) > 0 || st.referencesDatabases() {
		add(core.KeyPostgresView)
	}
	if len(st.keyValues) > 0 || st.referencesKeyValues() {
		add(core.KeyKeyValueView)
	}
	if len(st.envGroups) > 0 || st.referencesEnvGroups() {
		add(core.KeyEnvGroupsView)
	}
	if len(st.buildSources) > 0 || st.linksBuildSources() {
		add(core.KeyBuildSourcesView)
	}
	if st.hasPlacementIntent() {
		add(core.KeyProjectsView)
	}
	if st.usesRegistryCredentials() {
		add(core.KeyWorkspaceRegistry)
	}

	// Declarations that failed parseCompiledStack still appear in ir.Resources;
	// include their families so partially invalid manifests cannot bypass grants.
	for _, r := range ir.Resources {
		switch r.Kind {
		case BlueprintResourceService:
			add(core.KeyServicesView)
		case BlueprintResourcePostgres:
			add(core.KeyPostgresView)
		case BlueprintResourceKeyValue:
			add(core.KeyKeyValueView)
		case BlueprintResourceEnvVarGroup:
			add(core.KeyEnvGroupsView)
		case BlueprintResourceBuildSource:
			add(core.KeyBuildSourcesView)
		case BlueprintResourceEnvironment:
			add(core.KeyProjectsView)
		}
	}

	// An existing Blueprint's detach pass resolves omitted claimed resources
	// against live workspace state; require view grants for those families too.
	if blueprintID != "" && s.Blueprints != nil {
		tenantID := s.resolveTenantID(ctx)
		claims, err := s.Blueprints.ListBlueprintResourceClaims(ctx, tenantID, blueprintID)
		if err != nil {
			return fmt.Errorf("listing Blueprint resource claims for grant check: %w", err)
		}
		declared := blueprintDeclaredClaims(st)
		for _, claim := range claims {
			if declared[claim.Key()] {
				continue
			}
			switch blueprintClaimResourceKind(claim.Kind) {
			case BlueprintResourceService:
				add(core.KeyServicesView)
			case BlueprintResourcePostgres:
				add(core.KeyPostgresView)
			case BlueprintResourceKeyValue:
				add(core.KeyKeyValueView)
			case BlueprintResourceBuildSource:
				add(core.KeyBuildSourcesView)
			}
		}
		groupClaims, err := s.Blueprints.BlueprintEnvGroupClaims(ctx, tenantID, blueprintID)
		if err != nil {
			return fmt.Errorf("listing Blueprint env group claims for grant check: %w", err)
		}
		if len(groupClaims) > 0 {
			declaredGroups := make(map[string]bool, len(st.envGroups))
			for _, g := range st.envGroups {
				declaredGroups[g.name] = true
			}
			for declaredName, groupID := range groupClaims {
				if groupID != "" && !declaredGroups[declaredName] {
					add(core.KeyEnvGroupsView)
					break
				}
			}
		}
	}

	var missing []core.KeyAction
	for _, a := range needed {
		if !g.Allows(a) {
			missing = append(missing, a)
		}
	}
	if len(missing) > 0 {
		return core.NewKeyPermissionDeniedError(missing)
	}
	return nil
}

func (st parsedStack) referencesServices() bool {
	for _, d := range st.envDeclarations() {
		if len(d.hostRefs) > 0 || len(d.stateCopies) > 0 || len(d.generatedCopies) > 0 {
			return true
		}
	}
	return false
}

// hasWorkspaceHostRefs reports a host reference the workspace judges
// (hostReferenceProblems): one to a service the file does not declare.
func (st parsedStack) hasWorkspaceHostRefs() bool {
	declared := st.declaredServiceNames()
	for _, svc := range st.services {
		for _, ref := range svc.hostRefs {
			if !declared[ref.target] {
				return true
			}
		}
	}
	return false
}

// typedName is the service's name as its file spells it.
func (svc parsedService) typedName() string { return cmp.Or(svc.displayName, svc.req.Name) }

// declaredServiceNames is the set of the file's services, by resource name.
func (st parsedStack) declaredServiceNames() map[string]bool {
	declared := make(map[string]bool, len(st.services))
	for _, svc := range st.services {
		declared[svc.req.Name] = true
	}
	return declared
}

func (st parsedStack) referencesDatabases() bool {
	for _, d := range st.envDeclarations() {
		if len(d.databaseRefs) > 0 {
			return true
		}
	}
	return false
}

func (st parsedStack) referencesKeyValues() bool {
	for _, d := range st.envDeclarations() {
		if len(d.kvRefs) > 0 {
			return true
		}
	}
	return false
}

func (st parsedStack) referencesEnvGroups() bool {
	for _, d := range st.envDeclarations() {
		if len(d.groupLinks) > 0 || len(d.stateCopies) > 0 {
			return true
		}
	}
	return st.copiesLive()
}

func (st parsedStack) hasPlacementIntent() bool {
	if len(st.groupings) > 0 || len(st.sourceProjects) > 0 {
		return true
	}
	for _, svc := range st.services {
		if svc.grouping != "" || svc.ungrouped {
			return true
		}
	}
	for _, db := range st.databases {
		if db.grouping != "" || db.ungrouped {
			return true
		}
	}
	for _, kv := range st.keyValues {
		if kv.grouping != "" || kv.ungrouped {
			return true
		}
	}
	for _, g := range st.envGroups {
		if g.grouping != "" || g.ungrouped {
			return true
		}
	}
	for _, b := range st.buildSources {
		if b.project != "" {
			return true
		}
	}
	return false
}

func (st parsedStack) usesRegistryCredentials() bool {
	for _, svc := range st.services {
		if svc.registryCredentialName != "" {
			return true
		}
	}
	for _, b := range st.buildSources {
		if b.svc.registryCredentialName != "" {
			return true
		}
	}
	return false
}

// A service can be in a protected environment even when the caller may
// read sensitive workspace data. Reuse the Environment page's decision.
func (s *Service) canReadServiceEnvKeys(ctx context.Context, ref string) bool {
	return s == nil || s.EnvironmentKeys == nil || core.BlueprintSync(ctx) || (ref != "" && s.EnvironmentKeys(ctx, ref) == nil)
}

// filterStoredServiceEnv runs only on the reader's decoded copy, before
// building either representation of rawPlan. Older action messages also
// identify new seeds and retained keys. Never replan against today's values.
func (s *Service) filterStoredServiceEnv(ctx context.Context, actions []BlueprintPlanAction) {
	var checked, readable, groupsVisible bool
	for i := range actions {
		a := &actions[i]
		if a.Kind != BlueprintResourceService || a.Operation != BlueprintPlanUpdate {
			continue
		}
		for j, field := range a.ChangedFields {
			if field.Path != "envVars" {
				continue
			}
			if !checked {
				checked = true
				grant, err := s.KeyGrant(ctx)
				readable = err == nil && grant.Allows(core.KeyServicesView) && s.canReadEnvValues(ctx, false)
				groupsVisible = err == nil && grant.Allows(core.KeyEnvGroupsView)
			}
			needsGroupView := field.EnvChanges == nil || len(field.EnvChanges.AddedGroups) > 0
			if readable && (!needsGroupView || groupsVisible) && s.canReadServiceEnvKeys(ctx, a.ResourceID) {
				continue
			}
			a.ChangedFields[j].EnvChanges = &BlueprintEnvChanges{Partial: true}
			full := a.Message
			a.Message = "Environment variables may change on this service."
			// An image, build or commit replacement shares the message with
			// seeds and links. What it replaces is also recorded on its own
			// field.
			for _, change := range a.ChangedFields {
				if change.From == "" || change.To == "" {
					continue
				}
				if says := replacedMessage(change, true); says != "" {
					appendPlanMessage(a, replacedMessage(change, strings.Contains(full, says)))
				}
			}
		}
	}
}
