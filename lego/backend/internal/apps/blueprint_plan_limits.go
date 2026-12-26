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
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprintPlanLimitErrors reports, at each authored environment, every
// refusal applyBlueprintGroupingsWith would hit, with the refusal's machine
// code: an environment past the plan's per-project cap (Hobby: two), network
// isolation turned on below Pro (w8/m138 t013), protection turned on below Pro
// (w41/m3), a project or environment past the workspace's grouping limit, a
// non-Admin's change to an existing environment's protection or isolation
// (w22/m1210), and either setting from a credential whose class may not set
// it. It counts existing projects and environments first and the
// manifest's new ones in document order, as the apply does. A store or
// authorization read failure leaves the check to the apply, as
// validateWorkspaceReferences does.
func (s *Service) blueprintPlanLimitErrors(ctx context.Context, source *BlueprintSource, groupings []parsedGrouping, snap *workspaceSnapshot) []BlueprintValidationError {
	if len(groupings) == 0 || s.BlueprintGroups == nil {
		return nil
	}
	tenantID, ok := s.Tenant(ctx)
	if !ok {
		return nil
	}
	plan, planned, err := s.WorkspacePlanOf(ctx, tenantID)
	planLimited := err == nil && planned &&
		(core.MaxEnvironmentsPerProject(plan) != 0 || !core.PlanAllows(plan, core.FeatureNetworkIsolation) || !core.PlanAllows(plan, core.FeatureEnvironmentProtection))
	rows, err := snap.groupings(ctx)
	if err != nil {
		return nil
	}
	projectIDs := make(map[string]string, len(rows.projects))
	for _, project := range rows.projects {
		projectIDs[project.Name] = project.ID
	}
	environments := map[string]map[string]store.Environment{}
	for _, e := range rows.environments {
		if environments[e.ProjectID] == nil {
			environments[e.ProjectID] = map[string]store.Environment{}
		}
		environments[e.ProjectID][e.Name] = e
	}
	projectCount, environmentCount := len(rows.projects), len(rows.environments)
	var out []BlueprintValidationError
	refuse := func(err error, pointer string) {
		entry := blueprintLocatedError(source, blueprintValidationMessage(err), pointer)
		entry.Code = blueprintRefusalCode(err)
		out = append(out, entry)
	}
	// The apply's can_manage check of a change to an existing environment's
	// controls, asked once, fresh and unaudited, as the exit guard asks it.
	admin := sync.OnceValue(func() error {
		return s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(tenantID))
	})
	// Its credential-class check, of a new environment's controls too.
	class := sync.OnceValue(func() error { return s.AuthorizeExportClass(ctx) })
	for _, grouping := range groupings {
		projectID, projectExists := projectIDs[grouping.projectName]
		if !projectExists {
			if err := s.blueprintGroupingQuota(projectCount+1, environmentCount); err != nil {
				refuse(err, grouping.pointer)
				return out
			}
			projectCount++
			projectID = "new:" + grouping.projectName
			projectIDs[grouping.projectName] = projectID
		}
		existing := environments[projectID]
		if existing == nil {
			existing = map[string]store.Environment{}
			environments[projectID] = existing
		}
		current, exists := existing[grouping.environmentName]
		if !exists {
			if err := s.blueprintGroupingQuota(projectCount, environmentCount+1); err != nil {
				refuse(err, grouping.pointer)
				return out
			}
			if planLimited {
				if err := core.EnvironmentCapacityRefusal(plan, len(existing)); err != nil {
					refuse(err, grouping.pointer)
					continue
				}
			}
			environmentCount++
			existing[grouping.environmentName] = store.Environment{Name: grouping.environmentName}
		}
		desired := grouping.controls(current)
		refused := len(out)
		if planLimited {
			if err := core.EnvironmentProtectionRefusal(plan, desired.protected(), current.ProtectedStatus == core.ProtectedStatusProtected); err != nil {
				refuse(err, grouping.pointer+"/permissions/protection")
			}
			if err := core.NetworkIsolationRefusal(plan, desired.isolated, current.NetworkIsolationEnabled); err != nil {
				refuse(err, grouping.pointer+"/networking/isolation")
			}
		}
		protectionChanged, isolationChanged := desired.protectionChanged(current), desired.isolationChanged(current)
		if len(out) > refused || !(protectionChanged || isolationChanged) {
			continue
		}
		err := class()
		if err == nil && exists {
			err = admin()
		}
		if errors.Is(err, core.ErrForbidden) {
			pointer := grouping.pointer + "/networking/isolation"
			if protectionChanged {
				pointer = grouping.pointer + "/permissions/protection"
			}
			refuse(err, pointer)
		}
	}
	return out
}
