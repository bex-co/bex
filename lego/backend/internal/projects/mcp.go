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

package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mcp.go is the projects MCP fragment. Agents can group services into projects
// the same way a human does via the dashboard. list_projects is the tool
// Render's MCP server has (render-oss/render-mcp-server pkg/project/tools.go,
// pinned at e67b4a07 by w3/m746): its arguments, its text and its sentences.
// The other four are bex extensions; Render's server has none of them.

// Render's list_projects sentences and bound, verbatim.
const (
	noProjectsMessage = "No projects found in this workspace. Services and datastores can exist " +
		"outside a project, so use list_services, list_postgres_instances, or list_key_value to find them."
	noMoreProjectsMessage = "No more projects after this cursor."
	moreProjectsMessage   = "More projects exist: this response holds %d of them. " +
		"To get the next ones, call list_projects again with the same workspaceId and cursor %q."
	// maxListProjectsBytes bounds the JSON one list_projects call returns.
	maxListProjectsBytes = 32 << 10
)

// listProjectsArgs is Render's cursor (the shared workspaceId is the
// transport's) plus bex's optional limit, which makes the tool a Superset.
type listProjectsArgs struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"where to continue a previous list_projects call that reported more projects: the cursor from that response, with the same workspaceId. Omit it to start from the first project"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"bex extension: return at most this many projects, 1-100. Omit it for Render's behavior, as many as fit in 32 KB"`
}

type projectIDArgs struct {
	ID string `json:"id" jsonschema:"the project id (prj-…)"`
}

type createProjectArgs struct {
	Name            string `json:"name" jsonschema:"the project name (unique within the workspace)"`
	EnvironmentName string `json:"environmentName" jsonschema:"the name of the project's first environment, created in the same transaction (e.g. Production)"`
}

// updateProjectArgs is update_project's input: the patch-shaped fold of
// set_project_services / set_project_databases / set_project_keyvalues
// (w1/m71), mirroring update_environment's grammar so the two grouping
// resources read the same way. Every field is a pointer — absent leaves that
// setting alone, and a present membership list REPLACES that whole membership
// (pass [] to empty it). Name is here too: w1/m74 retired rename_project as a
// duplicate of this field, the same way rename_environment folded into
// update_environment.
type updateProjectArgs struct {
	ID          string    `json:"id" jsonschema:"the project id (prj-…)"`
	Name        *string   `json:"name,omitempty" jsonschema:"new project name; omit to leave unchanged"`
	ServiceIDs  *[]string `json:"serviceIds,omitempty" jsonschema:"public service ids (normally srv-... or crn-...; the id field returned by list_services) the project keeps — REPLACES the full list: a service left out leaves the project and is ungrouped, and one not already in one of the project's environments is refused (add it with update_environment); omit to leave membership unchanged, pass [] to clear it"`
	DatabaseIDs *[]string `json:"databaseIds,omitempty" jsonschema:"immutable Postgres ids (normally dpg-...; the id field returned by list_postgres_instances; for a read replica, its primaryPostgresID) the project keeps — REPLACES the full list: a database left out leaves the project and is ungrouped, and one not already in one of the project's environments is refused (add it with update_environment); omit to leave unchanged"`
	KeyValueIDs *[]string `json:"keyValueIds,omitempty" jsonschema:"immutable Key Value ids (normally red-...; the id field returned by list_key_value) the project keeps — REPLACES the full list: a key-value instance left out leaves the project and is ungrouped, and one not already in one of the project's environments is refused (add it with update_environment); omit to leave unchanged"`
}

// RegisterMCP adds the project management tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_projects",
		Title: "List projects",
		Description: "List the projects in the workspace. A project groups related services and datastores into environments, such as production and staging. " +
			"Each project returns its environmentIds. Services, Postgres instances, and Key Value instances report the environment they belong to as environmentId, " +
			"so match those IDs against list_services, list_postgres_instances, and list_key_value to see what a project contains. " +
			"A resource with no environmentId is not in any project. This tool returns environment IDs only, not environment names. " +
			"One call returns at most 32 KB of projects. When more exist, the response ends with a cursor: call list_projects again with that cursor to get the next ones. " +
			"Each project also lists its serviceIds, databaseIds and keyValueIds, and limit caps how many projects one call returns (both bex additions).",
		InputSchema: mcputil.InputSchema[listProjectsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listProjectsArgs) (*mcp.CallToolResult, any, error) {
		text, err := s.listProjectsText(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return mcputil.RenderPlainText(text)
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_project",
		Title:       "Get project",
		Description: "Get one project by id (prj-…, from list_projects): its name and the ids of its environments, services, databases, and key-value instances. list_environments reads those environments' names and members.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDArgs) (*mcp.CallToolResult, ProjectView, error) {
		p, err := s.Get(ctx, in.ID)
		return nil, p, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_project",
		Title:       "Create project",
		Description: "Create a named project in a workspace to group services. The required environmentName (e.g. Production) creates its first environment in the same transaction. Returns the project with its id and environmentIds.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createProjectArgs) (*mcp.CallToolResult, ProjectView, error) {
		workspaceID, environments := core.NamedWorkspace(ctx), []EnvironmentInput{{Name: in.EnvironmentName}}
		// The verb refuses the environment's name at REST's /environments/0/name,
		// which this tool has no argument for. Authorize before judging it: an
		// unauthorized caller reads the authz refusal, never the argument's 400.
		if err := s.authorizeCreateWithEnvironments(ctx, workspaceID, environments); err != nil {
			return nil, ProjectView{}, err
		}
		if _, err := requiredNameAs("environmentName", in.EnvironmentName); err != nil {
			return nil, ProjectView{}, err
		}
		p, err := s.CreateWithEnvironments(ctx, workspaceID, in.Name, environments)
		return nil, p, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_project",
		Title:       "Update project",
		Description: "Update a project in one call: its name and/or which services, databases, and key-value instances it keeps. Only the fields you pass change — an omitted field is left alone, and a present membership list REPLACES that whole membership (pass [] to empty it). A resource joins a project only through one of its environments, as on Render: a list can keep or drop members, and naming one that is in none of the project's environments is refused (PROJECT_MEMBER_NEEDS_ENVIRONMENT) with nothing changed; add it with update_environment instead. A service an env group in its environment links cannot be dropped (SERVICE_MOVE_LINKED_ENV_GROUPS), as on Render: unlink it first. Returns the updated project.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateProjectArgs) (*mcp.CallToolResult, ProjectView, error) {
		p, err := s.applyProjectPatch(ctx, in)
		return nil, p, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_project",
		Title:       "Delete project",
		Description: "Delete a project and all of its environments, services, databases, key-value stores, and non-default sandbox groups (terminating their sandboxes and deleting their imported images, snapshots, and credentials), as Render's dashboard does (env groups are detached, not deleted). A project whose environments contain the workspace's default sandbox group cannot be deleted (default_sandbox_group_not_deletable): make another group the default first with set_default_sandbox_group. Returns the deleted project's id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDArgs) (*mcp.CallToolResult, struct {
		ID string `json:"id"`
	}, error) {
		err := s.Delete(ctx, in.ID)
		return nil, struct {
			ID string `json:"id"`
		}{ID: in.ID}, err
	})

}

// listProjectsText is list_projects' answer as Render's server words it: a JSON
// array of projects in id order, starting after the cursor, holding as many as
// fit in maxListProjectsBytes (or in.Limit, when smaller); then, only when
// more exist, a blank line and the sentence naming the cursor to continue
// from. A workspace with no projects, and a cursor with none after it, each
// answer Render's sentence instead of an empty array.
func (s *Service) listProjectsText(ctx context.Context, in listProjectsArgs) (string, error) {
	// Authorize before judging the limit, like the sibling lists: an
	// unauthorized caller reads the authz refusal, never the limit's 400.
	// The As seam in the head keeps the projects.List audit verb the s.List
	// call recorded.
	workspaceID, err := s.authorizeProjectsList(ctx, core.NamedWorkspace(ctx))
	if err != nil {
		return "", err
	}
	// Render's tool relays its REST list's refusal of a cursor (read live
	// 2026-12-28, w6/476). The limit is bex's own argument and keeps its words.
	if err := core.CheckBareCursor(in.Cursor, nil, ids.Project); err != nil {
		return "", mcputil.RelayedRefusal(err)
	}
	limit, limitSet, err := core.ZeroEveryRow.OptionalPageLimit(in.Limit)
	if err != nil {
		return "", err
	}
	more := false
	ps, err := s.listProjectsFetched(ctx, workspaceID, func(all []ProjectView) []ProjectView {
		rest := core.StablePage(all, in.Cursor, len(all), true, func(p ProjectView) string { return p.ID })
		if limitSet && len(rest) > limit {
			rest, more = rest[:limit], true
		}
		return rest
	})
	if err != nil {
		return "", err
	}
	if len(ps) == 0 {
		if in.Cursor != "" {
			return noMoreProjectsMessage, nil
		}
		return noProjectsMessage, nil
	}
	out, count := []byte{'['}, 0
	for _, p := range ps {
		item, err := json.Marshal(p)
		if err != nil {
			return "", err
		}
		// One byte for the separating comma, one for the closing bracket. The
		// first project is kept even when it alone passes the bound, so a call
		// with a cursor always moves forward.
		if count > 0 && len(out)+len(item)+2 > maxListProjectsBytes {
			more = true
			break
		}
		if count > 0 {
			out = append(out, ',')
		}
		out = append(out, item...)
		count++
	}
	text := string(append(out, ']'))
	if more {
		text += "\n\n" + fmt.Sprintf(moreProjectsMessage, count, ps[count-1].ID)
	}
	return text, nil
}

// preflightProjectPatch validates write authorization, name validity/uniqueness,
// and every supplied membership list read-only before applyProjectPatch commits
// its first write (w31/086, w31/303).
func (s *Service) preflightProjectPatch(ctx context.Context, in updateProjectArgs) error {
	authCtx := core.WithAuditVerb(core.WithDeferredAllowedWriteAudit(ctx), "projects.Update")
	p, err := s.authorizedProject(authCtx, core.RelCanCreate, in.ID)
	if err != nil {
		return err
	}
	if in.Name == nil && in.ServiceIDs == nil && in.DatabaseIDs == nil && in.KeyValueIDs == nil {
		return nil
	}
	if in.Name != nil {
		name, err := requiredName(*in.Name)
		if err != nil {
			return err
		}
		if name != p.Name {
			existing, err := s.Store.ListProjects(authCtx, p.TenantID)
			if err != nil {
				return store.MapError(err)
			}
			for _, other := range existing {
				if other.ID != p.ID && other.Name == name {
					return conflictOrMapError(store.ErrConflict, name)
				}
			}
		}
	}
	if in.ServiceIDs == nil && in.DatabaseIDs == nil && in.KeyValueIDs == nil {
		return nil
	}
	exit, err := s.ExitGuards.Load(authCtx, p.TenantID)
	if err != nil {
		return err
	}
	if in.ServiceIDs != nil {
		if pf, ok := s.Store.(servicePreflighter); ok {
			err := pf.PreflightProjectServices(authCtx, p.ID, p.TenantID, core.IDList(in.ServiceIDs), exit)
			var outside *store.ProjectMemberNeedsEnvironmentError
			if errors.As(err, &outside) {
				return memberNeedsEnvironment("Service", outside.IDs, addToEnvironmentRoute)
			}
			if err != nil {
				return store.MapError(err)
			}
		}
	}
	if in.DatabaseIDs != nil {
		if _, _, err := s.preflightResourceMembers(authCtx, s.databases(), p, core.IDList(in.DatabaseIDs), exit); err != nil {
			return err
		}
	}
	if in.KeyValueIDs != nil {
		if _, _, err := s.preflightResourceMembers(authCtx, s.keyValues(), p, core.IDList(in.KeyValueIDs), exit); err != nil {
			return err
		}
	}
	return nil
}

// applyProjectPatch runs update_project's present arguments as the same Service
// verbs the retired setters called, in argument order, after preflighting every
// requested field so a later refusal commits no earlier write (w31/086,
// w31/303). Absent arguments produce no call at all, so a rename never rewrites
// membership and vice versa.
func (s *Service) applyProjectPatch(ctx context.Context, in updateProjectArgs) (ProjectView, error) {
	if err := s.preflightProjectPatch(ctx, in); err != nil {
		return ProjectView{}, withMCPEnvironmentWrite(err)
	}
	var ops core.PatchOps[ProjectView]
	ops.Add(in.Name != nil, func() (ProjectView, error) { return s.Rename(ctx, in.ID, *in.Name) })
	ops.Add(in.ServiceIDs != nil, func() (ProjectView, error) {
		return s.SetServices(ctx, in.ID, core.IDList(in.ServiceIDs))
	})
	ops.Add(in.DatabaseIDs != nil, func() (ProjectView, error) {
		return s.SetDatabases(ctx, in.ID, core.IDList(in.DatabaseIDs))
	})
	ops.Add(in.KeyValueIDs != nil, func() (ProjectView, error) {
		return s.SetKeyValues(ctx, in.ID, core.IDList(in.KeyValueIDs))
	})

	p, err := ops.Run(func() (ProjectView, error) { return s.Get(ctx, in.ID) })
	return p, withMCPEnvironmentWrite(err)
}

// withMCPEnvironmentWrite points a CodeProjectMemberNeedsEnvironment refusal at
// update_environment, the tool an agent adds a resource to an environment
// with, rather than at the REST route the other surfaces name.
func withMCPEnvironmentWrite(err error) error {
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != CodeProjectMemberNeedsEnvironment {
		return err
	}
	kind, _ := coded.Params["kind"].(string)
	refused, _ := coded.Params["ids"].([]string)
	if kind == "" || len(refused) == 0 {
		return err
	}
	return memberNeedsEnvironment(kind, refused, "update_environment")
}
