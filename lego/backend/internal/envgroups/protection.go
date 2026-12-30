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

// requireValuesAdmin is what viewing or changing g's variables and secret files
// asks. The services g links run with them, so they are an Admin's when any of
// those is in a protected environment, whatever g's own scope
// (docs/ADR032-environments.md). So do the services a Blueprint sync is linking
// to it (store.EnvGroup.SyncHolds).
func (s *Service) requireValuesAdmin(ctx context.Context, g store.EnvGroup) error {
	if err := s.requireGroupAdmin(ctx, g, core.VerbEnvironmentVariables); err != nil {
		return err
	}
	return s.requireLinkedServicesAdmin(ctx, g)
}

// requireLinkedServicesAdmin is requireEnvironmentAdmin on the protected
// environment of a service g links, if one is in any. Changing g's contents,
// or deleting it, changes that service's environment variables and rolls it,
// as UnlinkService does (w31/161).
func (s *Service) requireLinkedServicesAdmin(ctx context.Context, g store.EnvGroup) error {
	if len(g.ServiceLinks) == 0 && len(g.SyncHolds) == 0 || core.BlueprintSync(ctx) {
		return nil
	}
	// The role first: an Admin's call then looks up none of the services.
	admin := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(g.TenantID))
	if admin == nil {
		return nil
	}
	environmentID, err := s.protectedLinkEnvironment(ctx, g)
	if err != nil || environmentID == "" {
		return err
	}
	return core.ProtectedAdminError(environmentID, core.VerbEnvironmentVariables, admin)
}

// protectedLinkEnvironment is the protected environment, other than g's own,
// that a Blueprint sync holds g for, or else that of the first live service g
// links that is in one; "" when there is none. A deleted service is skipped, and
// any other failed read is an error, never "none".
func (s *Service) protectedLinkEnvironment(ctx context.Context, g store.EnvGroup) (found string, err error) {
	checked := map[string]bool{"": true, g.EnvironmentID: true}
	protected := func(environmentID string) (bool, error) {
		if checked[environmentID] {
			return false, nil
		}
		checked[environmentID] = true
		protected, err := core.EnvironmentProtected(ctx, s.Protection, environmentID)
		if err != nil || !protected {
			return false, err
		}
		found = environmentID
		return true, nil
	}
	for _, hold := range g.SyncHolds {
		if done, err := protected(hold.EnvironmentID); err != nil || done {
			return found, err
		}
	}
	_, err = s.anyLinkedEnvironment(ctx, g, protected)
	return found, err
}

// anyLinkedEnvironment reports whether is holds of the environment of a live
// service g links ("" for none), asked of one after the other. A deleted service
// is skipped, and any other failed read is an error.
func (s *Service) anyLinkedEnvironment(ctx context.Context, g store.EnvGroup, is func(environmentID string) (bool, error)) (bool, error) {
	if s.Client == nil {
		return false, nil
	}
	appCtx := core.WithBuildSources(core.WithWorkspace(ctx, g.TenantID))
	for _, svc := range g.ServiceLinks {
		a, err := s.GetApp(appCtx, core.RelCanView, svc)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return false, err
		}
		environmentID, err := s.serviceEnvironment(ctx, a)
		if err != nil {
			return false, err
		}
		if found, err := is(environmentID); err != nil || found {
			return found, err
		}
	}
	return false, nil
}

// valuesProtected is requireValuesAdmin's condition: whether g's own
// environment, or that of a service it links, is protected.
func (s *Service) valuesProtected(ctx context.Context, g store.EnvGroup) (bool, error) {
	if protected, err := core.EnvironmentProtected(ctx, s.Protection, g.EnvironmentID); err != nil || protected {
		return protected, err
	}
	linked, err := s.protectedLinkEnvironment(ctx, g)
	return linked != "", err
}

// GroupProtectedLink is s's answer to a Blueprint's reach check
// (apps.requireStackReach), which knows a group's own environment but not its
// services': the protected environment of a service the group gid links, ""
// when none is in one. A function, not a Service method, so the verb sweeps do
// not take it for a verb.
func GroupProtectedLink(s *Service) func(ctx context.Context, gid string) (string, error) {
	return func(ctx context.Context, gid string) (string, error) {
		g, err := s.fetchGroup(ctx, core.RelCanView, gid)
		if err != nil {
			return "", err
		}
		return s.protectedLinkEnvironment(ctx, g)
	}
}

// valuesReadable decides, for the groups of one answer and recording nothing,
// whether ctx's caller may read each one's values: can_view_sensitive on its
// workspace, a scoped API key's grant of them, and the Admin role where they
// are an Admin's (requireValuesAdmin). It decides what an answer may carry; a
// value's reveal still asks its own audited, fresh check (authorizeReveal).
func (s *Service) valuesReadable(ctx context.Context) func(EnvGroupView) core.Decision {
	type caller struct{ read, admin core.Decision }
	callers := map[string]caller{} // by workspace
	keyGrant := s.KeyGrantIntersector(ctx)
	protected := s.valuesProtectedOnce(ctx)
	return func(g EnvGroupView) core.Decision {
		c, asked := callers[g.OwnerID]
		if !asked {
			workspace := core.WorkspaceObject(g.OwnerID)
			c.read = keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), core.KeyEnvGroupsValues)
			if c.read.Allowed() {
				c.admin = s.CanDecisionOn(ctx, core.RelCanManage, workspace)
			}
			callers[g.OwnerID] = c
		}
		// An Admin's answer then looks up no environment and no service.
		if !c.read.Allowed() || c.admin.Allowed() {
			return c.read
		}
		// The view spells the environment by its public evm- alias; the
		// protection store keys the row by its storage id.
		isProtected, err := protected(store.EnvGroup{
			TenantID: g.OwnerID, EnvironmentID: id.EnvironmentStorageID(g.EnvironmentID),
			ServiceLinks: g.ServiceLinks, SyncHolds: g.syncHolds,
		})
		switch {
		case err != nil:
			return core.ClassifyDecision(core.ErrAuthzUnavailable)
		case isProtected:
			return c.admin
		}
		return c.read
	}
}

// valuesProtectedOnce is valuesProtected for the groups of one answer: what
// they share, an environment or a linked service, is read once.
func (s *Service) valuesProtectedOnce(ctx context.Context) func(store.EnvGroup) (bool, error) {
	type answer struct {
		protected bool
		err       error
	}
	answers := map[string]answer{} // by environment or service id
	ask := func(key string, part store.EnvGroup) answer {
		a, asked := answers[key]
		if !asked {
			a.protected, a.err = s.valuesProtected(ctx, part)
			answers[key] = a
		}
		return a
	}
	return func(g store.EnvGroup) (bool, error) {
		environments := []string{g.EnvironmentID}
		for _, hold := range g.SyncHolds {
			environments = append(environments, hold.EnvironmentID)
		}
		for _, environmentID := range environments {
			if a := ask(environmentID, store.EnvGroup{EnvironmentID: environmentID}); a.err != nil || a.protected {
				return a.protected, a.err
			}
		}
		for _, svc := range g.ServiceLinks {
			if a := ask(svc, store.EnvGroup{TenantID: g.TenantID, ServiceLinks: []string{svc}}); a.err != nil || a.protected {
				return a.protected, a.err
			}
		}
		return false, nil
	}
}

// ActionCapabilities projects the decisions of an environment group's
// restricted verbs for ONE group in the acting workspace (ADR087): revealing
// its values (can_view_sensitive), changing its variables, secret files and
// links (can_create), the same contents written by the single-item and
// replace-all writes, which roll its linked services (update_env_vars_deploy,
// its own row since #665: those writes ask for deploys.run while a link
// exists, where a save_only save and a NO_DEPLOY link on the shared
// update_env_vars row do not) and deleting it (can_create). When its
// values are an Admin's (requireValuesAdmin) each reads as the verbs' own fresh
// workspace-manage check (core.RestrictedDecision, w4/m594), so the dashboard
// says "This action is limited to admins." before the click. Read-only; the
// verbs re-run their own guards at dispatch.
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
	admin := sync.OnceValue(func() error { return s.AuthorizeFreshOn(ctx, core.RelCanManage, workspace) })
	// The verbs judge protection in two reads (requireValuesAdmin, and
	// requireGroupAdmin then requireLinkedServicesAdmin for delete): g's own
	// environment first — a failed read there refuses even an Admin — then
	// the linked services', which an Admin's call never pays
	// (requireLinkedServicesAdmin short-circuits on the role). Mirror that
	// order here, or a workspace group's rows read unavailable on a failed
	// protection read an Admin's verb never makes.
	protected := sync.OnceValues(func() (bool, error) {
		own, err := core.EnvironmentProtected(ctx, s.Protection, g.EnvironmentID)
		if err != nil || own {
			return own, err
		}
		if admin() == nil {
			return false, nil
		}
		linked, err := s.protectedLinkEnvironment(ctx, g)
		return linked != "", err
	})
	create := s.CanDecisionOn(ctx, core.RelCanCreate, workspace)
	viewBase := keyGrant(s.CanDecisionOn(ctx, core.RelCanViewSensitive, workspace), core.KeyEnvGroupsValues)
	view, _ := core.RestrictedDecision(core.VerbEnvironmentVariables, viewBase, protected, admin)
	update, _ := core.RestrictedDecision(core.VerbEnvironmentVariables, keyGrant(create, core.KeyEnvGroupsValuesSet), protected, admin)
	// The always-rolling writes' own row (#665 split): authorizeItemWrite's
	// single-item and replace-all writes ask for deploys.run exactly while
	// the group has a linked service (requireSingleItemRollGrant), so the
	// shared update row above stays open to save_only and NO_DEPLOY links.
	// A deploying or rebuilding PatchEnvironment is not this row's: it asks
	// for deploys.run with or without a link.
	updateDeployBase := keyGrant(create, core.KeyEnvGroupsValuesSet)
	if len(g.ServiceLinks) > 0 {
		updateDeployBase = keyGrant(updateDeployBase, core.KeyDeploysRun)
	}
	updateDeploy, _ := core.RestrictedDecision(core.VerbEnvironmentVariables, updateDeployBase, protected, admin)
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
	remove, _ := core.RestrictedDecision("delete", deleteBase, protected, admin)
	return []core.ActionDecision{
		core.DecideAction(core.ActionViewEnvVars, view, ""),
		core.DecideAction(core.ActionUpdateEnvVars, update, ""),
		core.DecideAction(core.ActionUpdateEnvVarsDeploy, updateDeploy, ""),
		core.DecideAction(core.ActionDelete, remove, ""),
	}, nil
}
