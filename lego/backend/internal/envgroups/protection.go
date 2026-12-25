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

package envgroups

import (
	"context"
	"errors"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// requireEnvironmentAdmin keeps verb, on something in environmentID, to the
// Admins of workspace when that environment is protected (w4/m594).
// render.com/docs/projects: "Deleting a group and viewing or changing its
// variables or secret files are admin-only actions in a protected
// environment." A non-Admin is refused with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED;
// a group with no environment belongs to no protected one, and a failed
// protection read refuses. A Blueprint's own sync has no member to ask and
// passes: Render lets anyone who publishes the render.yaml change what it
// manages, and the apply has already refused what it does not
// (apps.requireStackReach).
func (s *Service) requireEnvironmentAdmin(ctx context.Context, workspace, environmentID, verb string) error {
	if core.BlueprintSync(ctx) {
		return nil
	}
	return core.RequireEnvironmentAdmin(ctx, s.Protection, environmentID, verb, func() error {
		return s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspace))
	})
}

// requireGroupAdmin is requireEnvironmentAdmin on g's own environment.
func (s *Service) requireGroupAdmin(ctx context.Context, g store.EnvGroup, verb string) error {
	return s.requireEnvironmentAdmin(ctx, g.TenantID, g.EnvironmentID, verb)
}

// requireValuesAdmin is requireGroupAdmin for the group's variables and files.
func (s *Service) requireValuesAdmin(ctx context.Context, g store.EnvGroup) error {
	return s.requireGroupAdmin(ctx, g, core.VerbEnvironmentVariables)
}

// forEachLinkedServiceEnv visits each distinct non-empty environment (other
// than g.EnvironmentID) of live services linked to g. Already-deleted services
// are skipped, and returning a non-nil error stops iteration immediately.
func (s *Service) forEachLinkedServiceEnv(ctx context.Context, g store.EnvGroup, relation string, visit func(envID string) error) error {
	if len(g.ServiceLinks) == 0 || s.Client == nil {
		return nil
	}
	checked := make(map[string]bool, 1)
	if g.EnvironmentID != "" {
		checked[g.EnvironmentID] = true
	}
	appCtx := core.WithBuildSources(core.WithWorkspace(ctx, g.TenantID))
	for _, svc := range g.ServiceLinks {
		a, err := s.GetApp(appCtx, relation, svc)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		serviceEnv, err := s.serviceEnvironment(ctx, a)
		if err != nil {
			return err
		}
		if serviceEnv == "" || checked[serviceEnv] {
			continue
		}
		if err := visit(serviceEnv); err != nil {
			return err
		}
		checked[serviceEnv] = true
	}
	return nil
}

// requireLinkedServicesAdmin enforces requireEnvironmentAdmin(...,
// core.VerbEnvironmentVariables) for every live service linked to g whose
// environment differs from g.EnvironmentID (already checked by
// requireGroupAdmin). Deleting a workspace-scoped group linked to a service in
// a protected environment unlinks and rolls that service, so it requires a
// workspace Admin just like UnlinkService (w31/161).
func (s *Service) requireLinkedServicesAdmin(ctx context.Context, g store.EnvGroup) error {
	return s.forEachLinkedServiceEnv(ctx, g, core.RelCanCreate, func(serviceEnv string) error {
		return s.requireEnvironmentAdmin(ctx, g.TenantID, serviceEnv, core.VerbEnvironmentVariables)
	})
}

var errLinkedServiceProtected = errors.New("linked service environment protected")

// linkedServiceProtected reports whether any live service linked to g sits in a
// protected environment. Used by ActionCapabilities so a workspace-scoped
// group's delete capability agrees with DeleteEnvGroup's refusal (w31/161).
func (s *Service) linkedServiceProtected(ctx context.Context, g store.EnvGroup) (bool, error) {
	err := s.forEachLinkedServiceEnv(ctx, g, core.RelCanView, func(serviceEnv string) error {
		p, err := core.EnvironmentProtected(ctx, s.Protection, serviceEnv)
		if err != nil {
			return err
		}
		if p {
			return errLinkedServiceProtected
		}
		return nil
	})
	if errors.Is(err, errLinkedServiceProtected) {
		return true, nil
	}
	return false, err
}

// valuesWithheld reports, without recording anything, that a REST read of g
// answers without its values: g is in a protected environment and the caller
// is not a workspace Admin (retrieved). A probe that cannot answer withholds
// nothing, so the read takes the audited, fresh path and fails there.
func (s *Service) valuesWithheld(ctx context.Context, g renderEnvGroup) bool {
	// The view spells the environment by its public evm- alias; the
	// protection store keys the row by its storage id.
	protected, err := core.EnvironmentProtected(ctx, s.Protection, id.EnvironmentStorageID(g.EnvironmentID))
	if err != nil || !protected {
		return false
	}
	return s.CanDecisionOn(ctx, core.RelCanManage, core.WorkspaceObject(g.OwnerID)).Outcome == core.DecisionDenied
}

// ActionCapabilities projects the decisions of an environment group's
// restricted verbs for ONE group in the acting workspace (ADR087): revealing
// its values (can_view_sensitive), changing its variables, secret files and
// links (can_create) and deleting it (can_create). In a protected environment
// each reads as the verbs' own fresh workspace-manage check
// (core.RestrictedDecision, w4/m594), so the dashboard says "This action is
// limited to admins." before the click. Read-only; the verbs re-run their own
// guards at dispatch.
func (s *Service) ActionCapabilities(ctx context.Context, gid string) ([]core.ActionDecision, error) {
	g, err := s.authorizeGroup(ctx, core.RelCanView, gid)
	if err != nil {
		return nil, err
	}
	if err := s.RequireResourceInActingWorkspace(ctx, map[string]string{core.LabelTenant: g.TenantID}, errGroupNotFound); err != nil {
		return nil, err
	}
	workspace := core.WorkspaceObject(g.TenantID)
	keyGrant := s.KeyGrantIntersector(ctx)
	protected := sync.OnceValues(func() (bool, error) {
		return core.EnvironmentProtected(ctx, s.Protection, g.EnvironmentID)
	})
	deleteProtected := sync.OnceValues(func() (bool, error) {
		p, err := protected()
		if err != nil || p {
			return p, err
		}
		return s.linkedServiceProtected(ctx, g)
	})
	admin := sync.OnceValue(func() error { return s.AuthorizeFreshOn(ctx, core.RelCanManage, workspace) })
	create := s.CanDecisionOn(ctx, core.RelCanCreate, workspace)
	viewBase := keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), core.KeyEnvGroupsValues)
	view, _ := core.RestrictedDecision(core.VerbEnvironmentVariables, viewBase, protected, admin)
	update, _ := core.RestrictedDecision(core.VerbEnvironmentVariables, keyGrant(create, core.KeyEnvGroupsValuesSet), protected, admin)
	deleteBase := keyGrant(create, core.KeyEnvGroupsManage)
	if deleteBase.Outcome == core.DecisionAllowed && len(g.ServiceLinks) > 0 {
		if grant, err := s.KeyGrant(ctx); err != nil {
			deleteBase = core.Decision{Outcome: core.DecisionUnavailable, Reason: core.ReasonAuthzUnavailable}
		} else if !grant.All {
			if actions, err := s.deleteEnvGroupKeyActions(ctx, g, core.RelCanView); err != nil {
				deleteBase = core.Decision{Outcome: core.DecisionUnavailable, Reason: core.ReasonAuthzUnavailable}
			} else {
				deleteBase = keyGrant(deleteBase, actions...)
			}
		}
	}
	remove, _ := core.RestrictedDecision("delete", deleteBase, deleteProtected, admin)
	return []core.ActionDecision{
		core.DecideAction(core.ActionViewEnvVars, view, ""),
		core.DecideAction(core.ActionUpdateEnvVars, update, ""),
		core.DecideAction(core.ActionDelete, remove, ""),
	}, nil
}
