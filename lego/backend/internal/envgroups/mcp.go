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
	"cmp"
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the env-groups MCP fragment: bex extensions named after Render's
// env-groups REST noun. Every tool delegates to the same Service method the
// REST/GraphQL surfaces call.
//
// Upstream registers no env-group tools, so every tool here classifies as
// Extension. That is asserted by the parity pin (internal/api/render_mcp.go),
// not by this comment — w1/m70 replaced hand-written parity claims with a
// checked artifact after several went stale.

type envGroupArgs struct {
	ID string `json:"id" jsonschema:"the env group id (evg-...)"`
}

type listEnvGroupsArgs struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"opaque cursor from the last group in the previous page"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"maximum groups to return (1-100); omitted returns the complete list for compatibility"`
}

type createEnvGroupArgs struct {
	Name          string              `json:"name" jsonschema:"the env group name"`
	EnvironmentID *string             `json:"environmentId,omitempty" jsonschema:"optional environment id (evm-...; legacy env-... accepted) in the same workspace to assign this group to; an empty value is refused"`
	EnvVars       []CreateEnvVarInput `json:"envVars,omitempty" jsonschema:"optional initial {key,value|generateValue} variables"`
	SecretFiles   []SecretFileView    `json:"secretFiles,omitempty" jsonschema:"optional initial {name,content} secret files"`
	ServiceIDs    []string            `json:"serviceIds,omitempty" jsonschema:"optional service ids to link atomically during creation"`
}

type renameEnvGroupArgs struct {
	ID   string `json:"id" jsonschema:"the env group id (evg-...)"`
	Name string `json:"name" jsonschema:"the new env group name"`
}

type moveEnvGroupArgs struct {
	ID            string  `json:"id" jsonschema:"the env group id (evg-...)"`
	EnvironmentID *string `json:"environmentId,omitempty" jsonschema:"target Environment id; omit to move to workspace scope; an empty value is refused"`
}

// cloneEnvGroupArgs names the destination apart from workspaceId, which binds
// the call to the source group's workspace before the handler runs.
type cloneEnvGroupArgs struct {
	ID                string  `json:"id" jsonschema:"source env group id (evg-...)"`
	Name              string  `json:"name" jsonschema:"new group name"`
	TargetWorkspaceID *string `json:"targetWorkspaceId,omitempty" jsonschema:"optional destination workspace id (tea-...) you can create env groups in; omit to clone into the source group's workspace; an empty value is refused. workspaceId names the source group's workspace"`
	EnvironmentID     *string `json:"environmentId,omitempty" jsonschema:"optional Environment id in the destination workspace; an empty value is refused"`
}

type setEnvGroupVarsArgs struct {
	ID      string       `json:"id" jsonschema:"the env group id (evg-...)"`
	EnvVars []EnvVarView `json:"envVars" jsonschema:"the complete desired set of {key,value} variables (replace semantics)"`
}

type patchEnvGroupEnvironmentArgs struct {
	ID               string            `json:"id" jsonschema:"the env group id (evg-...)"`
	EnvVars          []EnvVarPatch     `json:"envVars,omitempty" jsonschema:"sparse environment variable upsert, rename, generation, and delete operations"`
	SecretFiles      []SecretFilePatch `json:"secretFiles,omitempty" jsonschema:"sparse secret-file upsert, rename, and delete operations"`
	SaveMode         SaveMode          `json:"saveMode" jsonschema:"save_only, deploy, or rebuild"`
	ExpectedRevision *string           `json:"expectedRevision,omitempty" jsonschema:"optional opaque revision returned by get_env_group"`
}

type envGroupVarArgs struct {
	ID  string `json:"id" jsonschema:"the env group id (evg-...)"`
	Key string `json:"key" jsonschema:"the environment variable key"`
}

type setEnvGroupVarArgs struct {
	ID            string  `json:"id" jsonschema:"the env group id (evg-...)"`
	Key           string  `json:"key" jsonschema:"the environment variable key"`
	Value         *string `json:"value,omitempty" jsonschema:"the literal environment variable value; mutually exclusive with generateValue"`
	GenerateValue bool    `json:"generateValue,omitempty" jsonschema:"generate a cryptographically random value server-side; mutually exclusive with value"`
}

type setEnvGroupFileArgs struct {
	ID      string `json:"id" jsonschema:"the env group id (evg-...)"`
	Name    string `json:"name" jsonschema:"the secret file name (mounted at /etc/secrets/<name> on linked services)"`
	Content string `json:"content" jsonschema:"the file contents"`
}

type envGroupFileArgs struct {
	ID   string `json:"id" jsonschema:"the env group id (evg-...)"`
	Name string `json:"name" jsonschema:"the secret file name"`
}

type linkEnvGroupArgs struct {
	ID         string     `json:"id" jsonschema:"the env group id (evg-...)"`
	ServiceID  string     `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job) to link/unlink, as returned by list_services"`
	DeployMode DeployMode `json:"deployMode,omitempty" jsonschema:"how the change reaches the service, as Render's DeployMode: BUILD_AND_DEPLOY rebuilds and deploys (a build source: rebuilds it), DEPLOY_ONLY deploys the build it serves, NO_DEPLOY waits for its next deploy. Omitted: BUILD_AND_DEPLOY for a service built from its own repo, DEPLOY_ONLY for any other, NO_DEPLOY when Auto-Deploy is off on a repo-backed service, the service is suspended, or it is a build source"`
}

type listEnvGroupsResult struct {
	EnvGroups []mcpEnvGroup `json:"envGroups"`
	Cursor    string        `json:"cursor,omitempty"`
}

// mcpEnvGroup is the group MCP answers: Render's envGroup, which leaves out
// envVars and secretFiles, as REST's envGroupMeta does, for a caller not
// shown them (namesShown).
type mcpEnvGroup struct {
	renderEnvGroup
	EnvVars     *[]EnvVarView     `json:"envVars,omitempty"`
	SecretFiles *[]SecretFileView `json:"secretFiles,omitempty"`
}

// mcpGroups is groups as MCP answers them to ctx's caller.
func (s *Service) mcpGroups(ctx context.Context, groups []renderEnvGroup) []mcpEnvGroup {
	shown := s.namesShown(ctx)
	out := make([]mcpEnvGroup, 0, len(groups))
	for _, group := range groups {
		if !shown(group.EnvGroupView) {
			group.EnvGroupView = withheld(group.EnvGroupView)
			out = append(out, mcpEnvGroup{renderEnvGroup: group})
			continue
		}
		out = append(out, mcpEnvGroup{renderEnvGroup: group, EnvVars: &group.EnvVars, SecretFiles: &group.SecretFiles})
	}
	return out
}

// mcpAnswered is a group tool's result: the group a verb returned, as ctx's
// caller may see it, passing its error through:
// s.mcpAnswered(ctx)(s.rendered(ctx)(s.GetEnvGroup(ctx, id))).
func (s *Service) mcpAnswered(ctx context.Context) func(renderEnvGroup, error) (*mcp.CallToolResult, mcpEnvGroup, error) {
	return func(group renderEnvGroup, err error) (*mcp.CallToolResult, mcpEnvGroup, error) {
		if err != nil {
			return nil, mcpEnvGroup{}, err
		}
		return nil, s.mcpGroups(ctx, []renderEnvGroup{group})[0], nil
	}
}

type okResult struct {
	OK bool `json:"ok"`
}

// The answers of the tools that write a group's variables or files, or delete
// it: what they wrote, and the linked services that did not deploy it.
type (
	rolledResult struct {
		OK bool `json:"ok"`
		groupRollout
	}
	rolledVarResult struct {
		Key string `json:"key"`
		groupRollout
	}
	rolledFileResult struct {
		Name string `json:"name"`
		groupRollout
	}
)

// The tools that deploy a group's linked services say which of them do not
// deploy in one wording, so that no description promises more than another
// (w34-routine/663): a delete the first, whose exceptions rollLink and
// gatedMode decide, and a save, which stands when a deploy is refused, both.
const (
	pendingServicesNote = "A repo-backed service with Auto-Deploy off, a suspended service and a build source take the change at their next deploy instead, listed in pendingServiceIds."
	groupSaveNote       = pendingServicesNote + " A service whose deploy did not start is in failedServiceIds, with the reason in rolloutError when there is one. To retry, call patch_env_group_environment with saveMode deploy and no changes, which deploys the linked services again."
)

// RegisterMCP adds the env-group tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_env_groups",
		Title:       "List environment groups",
		Description: "List one workspace's environment groups with cursor paging (names, linked services, and env-var keys / secret-file names — no values; a caller who may not read a group's values gets no keys or names); Render's name, environment, and timestamp filters are REST-only.",
		InputSchema: mcputil.InputSchema[listEnvGroupsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listEnvGroupsArgs) (*mcp.CallToolResult, listEnvGroupsResult, error) {
		// Authorize-first head, like the deploy, jobs and audit lists: the
		// list's workspace is authorized before the limit is judged, so an
		// unauthorized caller reads the authz refusal, never the limit's 400.
		filter := singleOwnerFilter(core.NamedWorkspace(ctx))
		bound, _, err := s.authorizeGroupsList(ctx, filter)
		if err != nil {
			return nil, listEnvGroupsResult{}, err
		}
		groups, err := s.listEnvGroupsFilteredFetched(bound, filter)
		if err != nil {
			return nil, listEnvGroupsResult{}, err
		}
		byID := func(group EnvGroupView) string { return group.ID }
		if err := core.CheckBareCursor(in.Cursor, core.NamesRow(groups, byID), id.EnvGroup); err != nil {
			return nil, listEnvGroupsResult{}, err
		}
		limit, limitSet, err := core.ZeroEveryRow.OptionalPageLimit(in.Limit)
		if err != nil {
			return nil, listEnvGroupsResult{}, err
		}
		if !limitSet {
			limit = core.DefaultPageLimit
		}
		requested := in.Cursor != "" || limitSet
		page, err := s.renderEnvGroups(ctx, pageEnvGroups(groups, in.Cursor, limit, requested))
		if err != nil {
			return nil, listEnvGroupsResult{}, err
		}
		result := listEnvGroupsResult{EnvGroups: s.mcpGroups(ctx, page)}
		if requested && len(page) > 0 {
			result.Cursor = page[len(page)-1].ID
		}
		return nil, result, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_env_group",
		Title:       "Get environment group",
		Description: "Get one environment group by id (keys/names + linked services, no values; a caller who may not read a group's values gets no keys or names).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupArgs) (*mcp.CallToolResult, mcpEnvGroup, error) {
		return s.mcpAnswered(ctx)(s.rendered(ctx)(s.GetEnvGroup(ctx, in.ID)))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_env_group",
		Title:       "Create environment group",
		Description: "Create an environment group, optionally with initial variables, secret files, and service links in one atomic operation.",
		InputSchema: mcputil.InputSchema[createEnvGroupArgs](mcputil.NullableEnvVarValue("envVars")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createEnvGroupArgs) (*mcp.CallToolResult, mcpEnvGroup, error) {
		return s.mcpAnswered(ctx)(s.committed(ctx)(s.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name: in.Name, OwnerID: core.NamedWorkspace(ctx),
			EnvironmentID: ptr.Deref(in.EnvironmentID, ""), EnvVars: in.EnvVars,
			SecretFiles: in.SecretFiles, ServiceIDs: in.ServiceIDs,
			invalid: core.BlankEnvironment(in.EnvironmentID, core.CreateInNoEnvironment),
		})))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_env_group",
		Title:       "Delete environment group",
		Description: "Delete an environment group. It is unlinked from every service first, and linked services deploy without it. " + pendingServicesNote,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupArgs) (*mcp.CallToolResult, rolledResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		err := s.DeleteEnvGroup(ctx, in.ID)
		return nil, rolledResult{OK: err == nil, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "rename_env_group",
		Title:       "Rename environment group",
		Description: "Rename an environment group without changing its id, contents, or service links.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in renameEnvGroupArgs) (*mcp.CallToolResult, mcpEnvGroup, error) {
		return s.mcpAnswered(ctx)(s.committed(ctx)(s.RenameEnvGroup(ctx, in.ID, in.Name)))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "move_env_group",
		Title:       "Move environment group",
		Description: "Move an environment group to a compatible Environment or back to workspace scope without changing sibling memberships. As on Render, a group linked to a service in its environment cannot leave it (ENV_GROUP_MOVE_LINKED_SERVICES): unlink the service first, or clone the group into the other environment.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in moveEnvGroupArgs) (*mcp.CallToolResult, mcpEnvGroup, error) {
		return s.mcpAnswered(ctx)(s.committed(ctx)(s.MoveEnvGroup(ctx, in.ID, in.EnvironmentID)))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "clone_env_group",
		Title:       "Clone environment group",
		Description: "Clone variables and secret files server-side into a new group in the same workspace, or in targetWorkspaceId, without copying service links or returning values.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in cloneEnvGroupArgs) (*mcp.CallToolResult, mcpEnvGroup, error) {
		return s.mcpAnswered(ctx)(s.committed(ctx)(s.CloneEnvGroup(ctx, in.ID, CloneEnvGroupRequest{
			Name: in.Name, OwnerID: ptr.Deref(in.TargetWorkspaceID, core.NamedWorkspace(ctx)), EnvironmentID: ptr.Deref(in.EnvironmentID, ""),
			invalid: cmp.Or(
				core.BlankArgument(in.TargetWorkspaceID, "targetWorkspaceId must name the workspace to clone into; leave it out to clone into the source group's workspace"),
				blankCloneEnvironment(in.EnvironmentID)),
		})))
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_env_group_vars",
		Title:       "Replace environment group variables",
		Description: "Replace an environment group's whole env-var set (replace semantics). Linked services deploy when the set changes, and a set the group already holds deploys none. " + groupSaveNote,
		InputSchema: mcputil.InputSchema[setEnvGroupVarsArgs](mcputil.NullableEnvVarValue("envVars")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setEnvGroupVarsArgs) (*mcp.CallToolResult, rolledResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		_, err := s.SetEnvGroupVars(ctx, in.ID, in.EnvVars)
		return nil, rolledResult{OK: err == nil, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "patch_env_group_environment",
		Title:       "Patch environment group variables and files",
		Description: "Apply one revision-aware sparse patch to an environment group's variables and files, then optionally deploy or rebuild each linked service once. " + groupSaveNote,
		InputSchema: mcputil.InputSchema[patchEnvGroupEnvironmentArgs](mcputil.NullableEnvVarValue("envVars"), mcputil.NullableSecretFileContent("secretFiles")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in patchEnvGroupEnvironmentArgs) (*mcp.CallToolResult, EnvironmentPatchResult, error) {
		result, err := s.PatchEnvironment(ctx, in.ID, EnvironmentPatch{
			EnvVars: in.EnvVars, SecretFiles: in.SecretFiles, SaveMode: in.SaveMode, ExpectedRevision: in.ExpectedRevision,
		})
		return nil, result, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_env_group_var",
		Title:       "Get environment group variable",
		Description: "Reveal one environment variable value in an environment group.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupVarArgs) (*mcp.CallToolResult, EnvVarView, error) {
		v, err := s.GetEnvGroupVar(ctx, in.ID, in.Key)
		return nil, v, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "set_env_group_var",
		Title:       "Set environment group variable",
		Description: "Add, update, or generate one environment variable without replacing the group's other variables. Linked services deploy when the group changes, and a value it already holds deploys none. " + groupSaveNote,
		InputSchema: mcputil.InputSchema[setEnvGroupVarArgs](mcputil.NullableProps("value")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setEnvGroupVarArgs) (*mcp.CallToolResult, rolledVarResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		value := ""
		if in.Value != nil {
			value = *in.Value
		}
		v, err := s.SetEnvGroupVarInput(ctx, in.ID, EnvVarView{Key: in.Key, Value: value, ValueSet: in.Value != nil, GenerateValue: in.GenerateValue})
		return nil, rolledVarResult{Key: v.Key, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_env_group_var",
		Title:       "Delete environment group variable",
		Description: "Remove one environment variable from an environment group. Linked services deploy without it. " + groupSaveNote,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupVarArgs) (*mcp.CallToolResult, rolledResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		err := s.DeleteEnvGroupVar(ctx, in.ID, in.Key)
		return nil, rolledResult{OK: err == nil, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "set_env_group_secret_file",
		Title:       "Set environment group secret file",
		Description: "Add or update one secret file in an environment group (mounted at /etc/secrets/<name> on linked services). Linked services deploy when the group changes, and content it already holds deploys none. " + groupSaveNote,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setEnvGroupFileArgs) (*mcp.CallToolResult, rolledFileResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		f, err := s.SetEnvGroupFile(ctx, in.ID, in.Name, in.Content)
		return nil, rolledFileResult{Name: f.Name, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_env_group_secret_file",
		Title:       "Delete environment group secret file",
		Description: "Remove one secret file from an environment group. Linked services deploy without it. " + groupSaveNote,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupFileArgs) (*mcp.CallToolResult, rolledResult, error) {
		ctx, rolled := withGroupRollout(ctx)
		err := s.DeleteEnvGroupFile(ctx, in.ID, in.Name)
		return nil, rolledResult{OK: err == nil, groupRollout: *rolled}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_env_group_secret_file",
		Title:       "Get environment group secret file",
		Description: "Reveal one secret file's contents in an environment group.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in envGroupFileArgs) (*mcp.CallToolResult, SecretFileContent, error) {
		f, err := s.revealEnvGroupFile(ctx, in.ID, in.Name)
		return nil, f, err
	})

	deployModeEnum := mcputil.PropEnum("deployMode", DeployModes...)
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "link_env_group",
		Title:       "Link environment group",
		Description: "Link an environment group to a service: the service gains the group's env vars + secret files, applied as deployMode says.",
		InputSchema: mcputil.InputSchema[linkEnvGroupArgs](deployModeEnum),
	}, mcputil.Scoped(s.ScopeBuildSourceID, func(in linkEnvGroupArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in linkEnvGroupArgs) (*mcp.CallToolResult, okResult, error) {
		_, err := s.LinkService(ctx, in.ID, in.ServiceID, in.DeployMode)
		return nil, okResult{OK: err == nil}, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "unlink_env_group",
		Title:       "Unlink environment group",
		Description: "Unlink an environment group from a service: the group's vars + files are removed from the service, applied as deployMode says.",
		InputSchema: mcputil.InputSchema[linkEnvGroupArgs](deployModeEnum),
	}, mcputil.Scoped(s.ScopeBuildSourceID, func(in linkEnvGroupArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in linkEnvGroupArgs) (*mcp.CallToolResult, okResult, error) {
		_, err := s.UnlinkService(ctx, in.ID, in.ServiceID, in.DeployMode)
		return nil, okResult{OK: err == nil}, err
	}))
}
