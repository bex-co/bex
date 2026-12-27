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

package environments

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mcp.go is the environments MCP fragment, mirroring internal/projects/
// mcp.go's shape (bex extension). Agents can manage environments the same way
// they manage projects.

type listEnvironmentsArgs struct {
	ProjectID string `json:"projectId" jsonschema:"the project id (prj-…) to list environments under"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"cursor from a previous list_environments call to fetch the next page; omit for the first page"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"max environments to return (1-100, default 20); omit for the default page size"`
}

type environmentIDArgs struct {
	ID string `json:"id" jsonschema:"the environment id (evm-…)"`
}

type createEnvironmentArgs struct {
	Name                    string                  `json:"name" jsonschema:"the environment name (unique within the project)"`
	ProjectID               string                  `json:"projectId" jsonschema:"the project id (prj-…) to create the environment under"`
	ProtectedStatus         *string                 `json:"protectedStatus,omitempty" jsonschema:"'protected' or 'unprotected'; omit it for unprotected, an empty value is refused; protected needs a Pro workspace plan or higher (PLAN_FEATURE_REQUIRED below Pro)"`
	NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled,omitempty" jsonschema:"when true, block private network traffic between this environment's resources, Postgres and Key Value included, and the rest of the workspace; public URLs, external datastore URLs and outbound internet traffic still work; needs a Pro workspace plan or higher (PLAN_FEATURE_REQUIRED below Pro)"`
	IPAllowList             []core.IPAllowListEntry `json:"ipAllowList,omitempty" jsonschema:"inbound IP rules: only sources in these {cidrBlock, description} entries can visit the environment's web services and static sites, or connect to its Postgres and Key Value instances from outside. A source must also pass the workspace's and the resource's own rules; private services, background workers and cron jobs are unaffected. Omit to allow every source; [] blocks every visitor to its websites and every external datastore connection; restricting needs a Scale workspace plan or higher (PLAN_FEATURE_REQUIRED below Scale)"`
}

// updateEnvironmentArgs is update_environment's input: the environment's own
// fields plus, since w1/m71, the four membership lists and the ACL that used to
// need one set_* tool each. Every field is a pointer — absent leaves that
// setting alone, present writes exactly what is given, and a present list
// REPLACES the whole membership (pass [] to empty it).
//
// It subsumes set_environment_acl outright: the ACL triple was already here,
// and the setter's full-replace contract ("pass the current value of any field
// you don't mean to change") was the trap a patch tool removes.
type updateEnvironmentArgs struct {
	ID                      string                   `json:"id" jsonschema:"the environment id (evm-…)"`
	Name                    *string                  `json:"name,omitempty" jsonschema:"new environment name; omit to leave unchanged"`
	ProtectedStatus         *string                  `json:"protectedStatus,omitempty" jsonschema:"'protected' or 'unprotected' — in a protected environment only a workspace Admin may create, move, delete, suspend or resume a resource, toggle maintenance mode, open a shell, view or change credentials or environment variables, change inbound IP rules, or rename the environment; protecting needs a Pro workspace plan or higher (PLAN_FEATURE_REQUIRED below Pro); omit to leave unchanged"`
	NetworkIsolationEnabled *bool                    `json:"networkIsolationEnabled,omitempty" jsonschema:"when true, block private network traffic between this environment's resources, Postgres and Key Value included, and the rest of the workspace; public URLs, external datastore URLs and outbound internet traffic still work; turning it on needs a Pro workspace plan or higher (PLAN_FEATURE_REQUIRED below Pro); omit to leave unchanged"`
	IPAllowList             *[]core.IPAllowListEntry `json:"ipAllowList,omitempty" jsonschema:"replaces the environment's inbound IP rules: only sources in these {cidrBlock, description} entries can visit the environment's web services and static sites, or connect to its Postgres and Key Value instances from outside. A source must also pass the workspace's and the resource's own rules; private services, background workers and cron jobs are unaffected. Omit to leave unchanged; [] blocks every visitor to its websites and every external datastore connection, and a 0.0.0.0/0 entry alone allows every source again; restricting needs a Scale workspace plan or higher (PLAN_FEATURE_REQUIRED below Scale)"`
	IPAllowListCidrs        *[]string                `json:"ipAllowListCidrs,omitempty" jsonschema:"the plain-CIDR-string form of ipAllowList, for callers with no descriptions to keep; setting both to conflicting values is rejected"`
	ServiceIDs              *[]string                `json:"serviceIds,omitempty" jsonschema:"public service ids (normally srv-... or crn-...; the id field returned by list_services) assigned to the environment — REPLACES the full list and also joins them to the environment's project; a service the list leaves out leaves the project too and is ungrouped; omit to leave membership unchanged, pass [] to clear it"`
	DatabaseIDs             *[]string                `json:"databaseIds,omitempty" jsonschema:"immutable Postgres ids (normally dpg-...; the id field returned by list_postgres_instances; for a read replica, its primaryPostgresID) assigned to the environment — REPLACES the full list and also joins them to the environment's project; a database the list leaves out leaves the project too and is ungrouped; omit to leave unchanged"`
	KeyValueIDs             *[]string                `json:"keyValueIds,omitempty" jsonschema:"immutable Key Value ids (normally red-...; the id field returned by list_key_value) assigned to the environment — REPLACES the full list and also joins them to the environment's project; a key-value instance the list leaves out leaves the project too and is ungrouped; omit to leave unchanged"`
	EnvGroupIDs             *[]string                `json:"envGroupIds,omitempty" jsonschema:"environment group ids (evg-...) assigned to the environment — REPLACES the full list; every group must belong to the environment's workspace; omit to leave unchanged"`
}

type environmentsResult struct {
	Environments []EnvironmentView `json:"environments"`
	Cursor       string            `json:"cursor,omitempty"`
}

// RegisterMCP adds the environment management tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_environments",
		Title:       "List environments",
		Description: "List a project's environments (projectId from list_projects), each with its name, protection, network isolation, inbound IP allow list, and the ids of its services, databases, key-value instances, and env groups. Returns all of them unless you pass limit or cursor.",
		InputSchema: mcputil.InputSchema[listEnvironmentsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listEnvironmentsArgs) (*mcp.CallToolResult, environmentsResult, error) {
		// Authorize-first head, like the deploy, jobs, audit and env-group
		// lists: the project is authorized before the limit is judged, so an
		// unauthorized caller reads the authz refusal, never the limit's 400.
		project, err := s.authorizeEnvironmentsList(ctx, in.ProjectID)
		if err != nil {
			return nil, environmentsResult{}, err
		}
		es, err := s.listFetched(ctx, project)
		if err != nil {
			return nil, environmentsResult{}, err
		}
		byID := func(e EnvironmentView) string { return e.ID }
		cursor := ids.EnvironmentPublicID(in.Cursor)
		if err := core.CheckBareCursor(cursor, core.NamesRow(es, byID), ids.Environment); err != nil {
			return nil, environmentsResult{}, err
		}
		limit, limitSet, err := core.ZeroEveryRow.OptionalPageLimit(in.Limit)
		if err != nil {
			return nil, environmentsResult{}, err
		}
		if !limitSet {
			limit = core.DefaultPageLimit
		}
		requested := in.Cursor != "" || limitSet
		// A requested page walks the list's own (creation) order, like
		// REST; StablePage would re-sort it by id.
		paged := es
		if requested {
			paged = core.Page(es, cursor, limit, byID)
		}
		result := environmentsResult{Environments: paged}
		if requested && len(paged) > 0 {
			result.Cursor = paged[len(paged)-1].ID
		}
		return nil, result, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_environment",
		Title:       "Get environment",
		Description: "Get one environment by id (evm-…, from list_environments or a project's environmentIds): its name, projectId, protection, network isolation, inbound IP allow list, and the ids of its services, databases, key-value instances, and env groups.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in environmentIDArgs) (*mcp.CallToolResult, EnvironmentView, error) {
		return environmentResult(s.Get(ctx, in.ID))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_environment",
		Title:       "Create environment",
		Description: "Create a named environment under a project (e.g. staging/production) to group a subset of its services. Returns the environment with its id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createEnvironmentArgs) (*mcp.CallToolResult, EnvironmentView, error) {
		e, err := s.CreateWithACL(ctx, CreateEnvironmentRequest{
			Name: in.Name, ProjectID: in.ProjectID, ProtectedStatus: ptr.Deref(in.ProtectedStatus, ""),
			NetworkIsolationEnabled: in.NetworkIsolationEnabled, IPAllowList: in.IPAllowList,
			invalid: blankProtectedStatus(in.ProtectedStatus),
		})
		return environmentResult(e, err)
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_environment",
		Title:       "Update environment",
		Description: "Update an environment in one call: its name, the protected-environment ACL (protectedStatus, networkIsolationEnabled, ipAllowList), and/or which services, databases, key-value instances, and env groups belong to it. Only the fields you pass change — an omitted field is left alone, and a present membership list REPLACES that whole membership (pass [] to empty it). ipAllowList and ipAllowListCidrs cover the environment's web services and static sites as well as its Postgres and Key Value instances: a list narrowed to protect a database also shuts other visitors out of the websites, and [] blocks every visitor to them and every external datastore connection. To restrict one datastore, use update_postgres or update_key_value. Assigning a service, database, or key-value instance also joins it to the environment's project, and one a list leaves out leaves the project too, as on Render, where a resource is in a project only through one of its environments. As on Render, a service does not leave an environment while an env group scoped to it links the service (SERVICE_MOVE_LINKED_ENV_GROUPS), and an env group does not leave its environment while a service there links it (ENV_GROUP_MOVE_LINKED_SERVICES): unlink them first. Returns the updated environment.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateEnvironmentArgs) (*mcp.CallToolResult, EnvironmentView, error) {
		return environmentResult(s.applyEnvironmentPatch(ctx, in))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_environment",
		Title:       "Delete environment",
		Description: "Delete an environment and all of its services, databases, key-value stores, and non-default sandbox groups (terminating their sandboxes and deleting their imported images, snapshots, and credentials), as Render's dashboard does (env groups are detached, not deleted). A project's only environment cannot be deleted (LAST_ENVIRONMENT): delete the project instead. Neither can one that contains the workspace's default sandbox group (default_sandbox_group_not_deletable): make another group the default first with set_default_sandbox_group. Returns the deleted environment's id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in environmentIDArgs) (*mcp.CallToolResult, struct {
		ID string `json:"id"`
	}, error) {
		err := s.Delete(ctx, in.ID)
		return nil, struct {
			ID string `json:"id"`
		}{ID: ids.EnvironmentPublicID(in.ID)}, err
	})

}

// preflightEnvironmentPatch validates authorization, name/ACL/plan rules, and
// every requested membership list read-only before applyEnvironmentPatch runs
// its first write op (w31/086, w31/303). An empty patch still enforces write
// authorization (RelCanCreate) first, then is refused as REST and GraphQL
// refuse it (w2/122). Allowlist conflict resolution runs after authorization
// and environment lookup so unauthorized or nonexistent targets get 403/404.
func (s *Service) preflightEnvironmentPatch(ctx context.Context, in updateEnvironmentArgs) (EnvironmentPatch, error) {
	authCtx, err := s.scopeEnvironment(ctx, in.ID)
	if err != nil {
		return EnvironmentPatch{}, err
	}
	authCtx = core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(authCtx), "environments.Update")
	if err := s.Authorize(authCtx, core.RelCanCreate); err != nil {
		return EnvironmentPatch{}, err
	}
	e, err := s.requireEnvironment(authCtx, core.RelCanCreate, in.ID)
	if err != nil {
		return EnvironmentPatch{}, err
	}
	allowListPatch, allowErr := core.ResolveAllowListPatch(in.IPAllowList, in.IPAllowListCidrs)
	if allowErr != nil {
		if aclBearing(e) ||
			(in.ProtectedStatus != nil && *in.ProtectedStatus == ProtectedStatusProtected) ||
			(in.NetworkIsolationEnabled != nil && *in.NetworkIsolationEnabled) ||
			(in.IPAllowList != nil && core.EnvironmentACLBearing(e.ProtectedStatus, e.NetworkIsolationEnabled, *in.IPAllowList)) ||
			(in.IPAllowListCidrs != nil && core.EnvironmentACLBearing(e.ProtectedStatus, e.NetworkIsolationEnabled, core.AllowListFromCIDRs(*in.IPAllowListCidrs))) {
			if err := s.Authorize(authCtx, core.RelCanManage); err != nil {
				return EnvironmentPatch{}, err
			}
			if err := s.authorizeWorkspaceACLPolicy(authCtx, e.TenantID); err != nil {
				return EnvironmentPatch{}, err
			}
		}
		return EnvironmentPatch{}, allowErr
	}
	patch := EnvironmentPatch{
		Name:                    in.Name,
		ProtectedStatus:         in.ProtectedStatus,
		NetworkIsolationEnabled: in.NetworkIsolationEnabled,
		IPAllowList:             allowListPatch,
	}
	hasUpdate := patch.Name != nil || patch.hasACL()
	hasMembers := in.ServiceIDs != nil || in.DatabaseIDs != nil || in.KeyValueIDs != nil || in.EnvGroupIDs != nil
	if !hasUpdate && !hasMembers {
		// REST PATCH and GraphQL updateEnvironment refuse an update that
		// names nothing (Update); the third surface answers the same (w2/122).
		return EnvironmentPatch{}, fmt.Errorf("%w: nothing to update: set name, an access rule or a membership list", core.ErrBadRequest)
	}
	proposed := e
	if hasUpdate {
		proposed, err = s.preflightEnvironmentPatchUpdate(authCtx, e, patch)
		if err != nil {
			return EnvironmentPatch{}, err
		}
	}
	if hasMembers {
		if err := s.preflightEnvironmentPatchMembers(authCtx, in, e, proposed); err != nil {
			return EnvironmentPatch{}, err
		}
	}
	return patch, nil
}

// preflightEnvironmentPatchUpdate authorizes and validates the patch's name
// and access rules against e, and returns the environment they propose.
func (s *Service) preflightEnvironmentPatchUpdate(authCtx context.Context, e store.Environment, patch EnvironmentPatch) (store.Environment, error) {
	// Mirror Update's order exactly (service.go): every authorization
	// check runs before input validation, so an unauthorized caller
	// never gets a 400 for a name or ACL the server would refuse only
	// after the admin requirement is judged. The protected-rename
	// check compares the trimmed name, as Update does, so re-sending
	// the current name stays can_create (w9/106) and an invalid new
	// name on a protected environment is refused as admin-required,
	// not as a bad name.
	checkedManage := false
	if patch.Name != nil && strings.TrimSpace(*patch.Name) != e.Name && e.ProtectedStatus == ProtectedStatusProtected {
		checkedManage = true
		if err := s.authorizeProtectedModify(authCtx, "environments.Update", e); err != nil {
			return store.Environment{}, err
		}
	}
	proposed := patch.acl().Apply(e)
	if patch.hasACL() && (aclBearing(e) || aclBearing(proposed)) {
		if !checkedManage {
			if err := s.Authorize(authCtx, core.RelCanManage); err != nil {
				return store.Environment{}, err
			}
		}
		if err := s.authorizeWorkspaceACLPolicy(authCtx, e.TenantID); err != nil {
			return store.Environment{}, err
		}
	}
	if patch.Name != nil {
		trimmed, err := validateEnvironmentName(*patch.Name)
		if err != nil {
			return store.Environment{}, err
		}
		if trimmed != e.Name {
			existing, err := s.Store.ListEnvironments(authCtx, e.ProjectID)
			if err != nil {
				return store.Environment{}, store.MapError(err)
			}
			for _, other := range existing {
				if other.ID != e.ID && other.Name == trimmed {
					return store.Environment{}, conflictOrMapError(store.ErrConflict, trimmed)
				}
			}
		}
	}
	if patch.hasACL() {
		if err := validateACL(proposed.ProtectedStatus, proposed.IPAllowList); err != nil {
			return store.Environment{}, err
		}
	}
	if patch.IPAllowList != nil {
		if err := s.RequireInboundIPRules(authCtx, e.TenantID, *patch.IPAllowList, e.IPAllowList); err != nil {
			return store.Environment{}, err
		}
	}
	if err := s.requireACLPlan(authCtx, e, proposed.ProtectedStatus, proposed.NetworkIsolationEnabled); err != nil {
		return store.Environment{}, err
	}
	return proposed, nil
}

// preflightEnvironmentPatchMembers authorizes the membership change and
// preflights every membership list the patch names, read-only.
func (s *Service) preflightEnvironmentPatchMembers(authCtx context.Context, in updateEnvironmentArgs, e, proposed store.Environment) error {
	if err := s.authorizeMembershipChange(authCtx, e); err != nil {
		return err
	}
	if aclBearing(proposed) && !aclBearing(e) {
		if err := s.authorizeMembershipChange(authCtx, proposed); err != nil {
			return err
		}
	}
	writeCtx := core.WithWorkspace(authCtx, e.TenantID)
	exit, err := s.loadExitGuard(writeCtx, e.TenantID)
	if err != nil {
		return err
	}
	preflightCtx := writeCtx
	if in.ServiceIDs != nil {
		sids := core.IDList(in.ServiceIDs)
		if err := s.preflightServices(writeCtx, e, sids, replaceMembers, exit); err != nil {
			return err
		}
		if len(sids) > 0 {
			preflightCtx = envgroups.WithPlannedServicesInEnvironment(writeCtx, e.ID, sids)
		}
	}
	if in.DatabaseIDs != nil {
		if _, _, err := s.preflightMembers(preflightCtx, s.databases(), e, core.IDList(in.DatabaseIDs), replaceMembers, exit); err != nil {
			return err
		}
	}
	if in.KeyValueIDs != nil {
		if _, _, err := s.preflightMembers(preflightCtx, s.keyValues(), e, core.IDList(in.KeyValueIDs), replaceMembers, exit); err != nil {
			return err
		}
	}
	if in.EnvGroupIDs != nil {
		if _, _, err := s.preflightMembers(preflightCtx, s.envGroups(), e, core.IDList(in.EnvGroupIDs), replaceMembers, exit); err != nil {
			return err
		}
	}
	return nil
}

// applyEnvironmentPatch runs update_environment's present arguments as the same
// Service verbs the retired setters called: one Update for the environment's own
// fields, then each membership list that was actually passed, after preflighting
// every requested field so a later refusal commits no earlier write (w31/086,
// w31/303). Absent arguments produce no call at all, so a name change never
// touches membership and a membership change never rewrites the ACL.
func (s *Service) applyEnvironmentPatch(ctx context.Context, in updateEnvironmentArgs) (EnvironmentView, error) {
	patch, err := s.preflightEnvironmentPatch(ctx, in)
	if err != nil {
		return EnvironmentView{}, err
	}

	var ops core.PatchOps[EnvironmentView]
	ops.Add(patch.Name != nil || patch.ProtectedStatus != nil || patch.NetworkIsolationEnabled != nil || patch.IPAllowList != nil,
		func() (EnvironmentView, error) { return s.Update(ctx, in.ID, patch) })
	ops.Add(in.ServiceIDs != nil, func() (EnvironmentView, error) {
		return s.SetServices(ctx, in.ID, core.IDList(in.ServiceIDs))
	})
	ops.Add(in.DatabaseIDs != nil, func() (EnvironmentView, error) {
		return s.SetDatabases(ctx, in.ID, core.IDList(in.DatabaseIDs))
	})
	ops.Add(in.KeyValueIDs != nil, func() (EnvironmentView, error) {
		return s.SetKeyValues(ctx, in.ID, core.IDList(in.KeyValueIDs))
	})
	ops.Add(in.EnvGroupIDs != nil, func() (EnvironmentView, error) {
		return s.SetEnvGroups(ctx, in.ID, core.IDList(in.EnvGroupIDs))
	})

	return ops.Run(func() (EnvironmentView, error) { return s.Get(ctx, in.ID) })
}

// environmentResult adds MCP's text warning (w1/m171) when the environment's
// allowlist sees Cloudflare on a member's custom domain; otherwise the SDK's
// default rendering is untouched.
func environmentResult(e EnvironmentView, err error) (*mcp.CallToolResult, EnvironmentView, error) {
	if err != nil {
		return nil, EnvironmentView{}, err
	}
	return mcputil.WithWarning(e, core.ProxiedAllowListWarning(e.IPAllowListProxiedDomains)), e, nil
}
