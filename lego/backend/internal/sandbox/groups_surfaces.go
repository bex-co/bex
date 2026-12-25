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

package sandbox

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// sandboxLimitSentence is Render's refusal of a sandbox, execution or group
// list's limit outside [1, core.MaxPageLimit], or "" for an omitted one or one
// inside it: core.LimitRangeSentence, a zero answering `invalid limit: must
// be at least 1` (read live 2026-12-23, w6/361).
func sandboxLimitSentence(limit *int) string {
	if limit == nil {
		return ""
	}
	return core.LimitRangeSentence(int64(*limit), core.MaxPageLimit, core.SandboxZeroLimitSentence)
}

// pageLimitOrDefault is limit, or core.DefaultPageLimit when omitted.
func pageLimitOrDefault(limit *int) int {
	if limit == nil {
		return core.DefaultPageLimit
	}
	return *limit
}

// listPageLimit is the sandbox and execution lists' limit, refused in
// sandboxLimitSentence's words as REST's gate refuses it.
func listPageLimit(limit *int) (int, error) {
	if sentence := sandboxLimitSentence(limit); sentence != "" {
		return 0, fmt.Errorf("%w: %s", core.ErrBadRequest, sentence)
	}
	return pageLimitOrDefault(limit), nil
}

// validateSandboxPageLimit is the group list's limit: listPageLimit's
// sentences with the pinned vocabulary's `invalid_limit`, as REST's gate
// answers them.
func validateSandboxPageLimit(limit *int) (int, error) {
	if sentence := sandboxLimitSentence(limit); sentence != "" {
		return 0, InvalidLimitError(sentence)
	}
	return pageLimitOrDefault(limit), nil
}

// historyPageLimit is the image and snapshot lists' limit, refused as
// HistoryLimitError, as REST's gate refuses it.
func historyPageLimit(limit *int) (int, error) {
	if limit != nil && (*limit < 1 || *limit > core.MaxPageLimit) {
		return 0, HistoryLimitError(strconv.Itoa(*limit))
	}
	return pageLimitOrDefault(limit), nil
}

// InvalidLimitError is the pinned vocabulary's `invalid_limit` (w22/004).
func InvalidLimitError(message string) error {
	return core.NewBadRequestError(CodeInvalidLimit, message, map[string]any{"field": "limit"})
}

// HistoryLimitError is what Render's sandbox image and snapshot lists answer
// any limit they refuse with, `invalid limit "<v>": must be between 1 and
// 100` (read live 2026-12-23, w6/361). It repeats the value only when it is
// made of an id's characters (core.IDCharacters, ADR006).
func HistoryLimitError(raw string) error {
	if core.IDCharacters.MatchString(raw) {
		return InvalidLimitError(fmt.Sprintf("invalid limit %q: must be between 1 and %d", raw, core.MaxPageLimit))
	}
	return InvalidLimitError(fmt.Sprintf("invalid limit: must be between 1 and %d", core.MaxPageLimit))
}

// The GraphQL and MCP surfaces of sandbox groups (w22/m311). Both call the same
// Service verbs as REST, so a refusal carries the same code on all three.

// sandboxGroupGQLType is the GraphQL projection of a Group.
var sandboxGroupGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxGroup",
	Fields: graphql.Fields{
		"id":      gqlutil.ReqStrField(func(g Group) any { return g.ID }),
		"ownerId": gqlutil.ReqStrField(func(g Group) any { return g.OwnerID }),
		"name":    gqlutil.ReqStrField(func(g Group) any { return g.Name }),
		"region":  gqlutil.ReqStrField(func(g Group) any { return g.Region }),
		// The data center the group's sandboxes run in, the one its region
		// maps to (ADR128).
		"dataCenter": gqlutil.DataCenterField(func(g Group) datacenters.DataCenter { return datacenters.ForRegion(g.Region) }),
		"isDefault":  gqlutil.ReqBoolField(func(g Group) any { return g.IsDefault }),
		// The project environment the group was placed in (its evm- id), null
		// for a group in none (w22/m412).
		"environmentId":    gqlutil.StrField(func(g Group) any { return g.EnvironmentID }),
		"concurrencyLimit": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(g Group) any { return g.ConcurrencyLimit }),
		"createdAt":        gqlutil.TimeField(func(g Group) any { return g.CreatedAt }),
		"updatedAt":        gqlutil.TimeField(func(g Group) any { return g.UpdatedAt }),
		// Render's running count: creating, running, resuming or suspending
		// now, what counts against the concurrency limit (w1/m658).
		"runningSandboxCount": runningSandboxCountField,
		// How many brokered credentials the group holds, so the dashboard's
		// Settings frame draws the panel the credentials read will (w1/230).
		"credentialCount": credentialCountField,
		// What deleting the group takes with it, counted as Render's
		// SandboxGroupDeletionSummary does (w6/281).
		"deletionSummary": deletionSummaryField,
		// Render's permissions { accessShell { permissionLevel message } },
		// which the sandbox drawer's Shell reads (w8-routine/m991).
		"permissions": sandboxGroupPermissionsField,
	},
})

// sandboxGroupPatchInput is Render's SandboxGroupPatchInput, the fields its
// dashboard changes on a group: the name (w1/m760).
var sandboxGroupPatchInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "SandboxGroupPatchInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name": &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

// withGroupCounters attaches GraphQL's lazy SandboxGroup counters
// (runningSandboxCount, credentialCount, deletionSummary) onto g. When
// workspaceBoxes is non-nil (Query.sandboxGroups), every group in the page
// shares one workspace sandbox listing rather than re-listing OpenSandbox per
// group.
func (s *Service) withGroupCounters(g Group, workspaceBoxes func(context.Context) ([]Sandbox, error)) Group {
	groupBoxes := func(wsCtx context.Context) ([]Sandbox, error) {
		all, err := workspaceBoxes(wsCtx)
		if err != nil {
			return nil, err
		}
		return core.Filter(all, func(b Sandbox) bool { return b.SandboxGroupID == g.ID }), nil
	}
	g.running = func(ctx context.Context) (int, error) {
		wsCtx := core.WithWorkspace(ctx, g.OwnerID)
		if workspaceBoxes != nil {
			boxes, err := groupBoxes(wsCtx)
			if err != nil {
				return 0, err
			}
			return countRunningSandboxes(boxes), nil
		}
		return s.GroupRunningCount(wsCtx, g.ID)
	}
	g.deletion = func(ctx context.Context) (GroupDeletionSummary, error) {
		wsCtx := core.WithWorkspace(ctx, g.OwnerID)
		if workspaceBoxes != nil {
			boxes, err := groupBoxes(wsCtx)
			if err != nil {
				return GroupDeletionSummary{}, err
			}
			return s.groupDeletionSummary(wsCtx, g.OwnerID, g.ID, boxes)
		}
		return s.GroupDeletionSummary(wsCtx, g.ID)
	}
	g.shellAccess = func(ctx context.Context) ShellPermission { return s.shellAccess(ctx, g) }
	// A deployment that keeps no credentials has no count: its panel draws
	// their unavailable state, not a list. The parent resolver already held
	// the caller to can_view (or can_create), all a list needs.
	if s.requireCredentials() == nil {
		g.credentials = func(ctx context.Context) (int, error) {
			rows, err := s.Credentials.ListSandboxGroupCredentials(ctx, g.OwnerID, g.ID)
			if err != nil {
				return 0, store.MapError(err)
			}
			return len(rows), nil
		}
	}
	return g
}

// withGroupPageCounters attaches GraphQL's lazy SandboxGroup counters to every
// group in a page, sharing a single workspace sandbox listing across the page
// (even when the caller's context has no request memo armed).
func (s *Service) withGroupPageCounters(ws string, groups []Group) []Group {
	if len(groups) == 0 {
		return groups
	}
	var (
		mu     sync.Mutex
		loaded bool
		cached []Sandbox
	)
	workspaceBoxes := func(ctx context.Context) ([]Sandbox, error) {
		mu.Lock()
		defer mu.Unlock()
		if loaded {
			return cached, nil
		}
		boxes, err := s.workspaceSandboxes(ctx, ws)
		if err != nil {
			return nil, err
		}
		cached, loaded = boxes, true
		return cached, nil
	}
	for i := range groups {
		groups[i] = s.withGroupCounters(groups[i], workspaceBoxes)
	}
	return groups
}

func (s *Service) groupQueryFields() graphql.Fields {
	return graphql.Fields{
		"sandboxGroups": &graphql.Field{
			Type: graphql.NewList(sandboxGroupGQLType),
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"cursor":  gqlutil.Arg(graphql.String),
				"limit":   gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the limit, like the sibling
				// lists: a denied caller reads the refusal, never the
				// limit's 400. The As seam keeps the sandbox.ListGroups
				// audit verb the ListGroups call recorded.
				ctx := gqlutil.OwnerScoped(p)
				if err := s.AuthorizeAs(ctx, "sandbox.ListGroups", core.RelCanView); err != nil {
					return nil, err
				}
				limit, err := validateSandboxPageLimit(gqlutil.IntPtr(p.Args, "limit"))
				if err != nil {
					return nil, err
				}
				groups, _, err := s.listGroupsFetched(ctx, gqlutil.Str(p.Args, "cursor"), limit)
				if err != nil {
					return nil, err
				}
				return s.withGroupPageCounters(s.WorkspaceOrDefault(ctx), groups), nil
			},
		},
		"sandboxGroup": &graphql.Field{
			Type: sandboxGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx, id := gqlutil.OwnerScoped(p), p.Args["id"].(string)
				g, err := s.GetGroup(ctx, id)
				if err != nil {
					return nil, err
				}
				return s.withGroupCounters(g, nil), nil
			},
		},
	}
}

func (s *Service) groupMutationFields() graphql.Fields {
	return graphql.Fields{
		"createSandboxGroup": &graphql.Field{
			Type: sandboxGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"name":          gqlutil.ReqArg(graphql.String),
				"region":        gqlutil.Arg(graphql.String),
				"ownerId":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				g, err := s.CreateGroup(p.Context, CreateGroupRequest{
					OwnerID:       gqlutil.Str(p.Args, "ownerId"),
					Name:          p.Args["name"].(string),
					Region:        gqlutil.Str(p.Args, "region"),
					EnvironmentID: gqlutil.Str(p.Args, "environmentId"),
					invalid:       core.BlankEnvironment(gqlutil.StrPtr(p.Args, "environmentId"), core.CreateInNoEnvironment),
				})
				if err != nil {
					return nil, err
				}
				return s.withGroupCounters(g, nil), nil
			},
		},
		"setDefaultSandboxGroup": gqlutil.OwnedIDVerb(sandboxGroupGQLType, func(ctx context.Context, id string) (Group, error) {
			g, err := s.SetDefaultGroup(ctx, id)
			if err != nil {
				return Group{}, err
			}
			return s.withGroupCounters(g, nil), nil
		}),
		"deleteSandboxGroup": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.DeleteGroup(gqlutil.OwnerScoped(p), p.Args["id"].(string)); err != nil {
					return false, err
				}
				return true, nil
			},
		},
		// Render's SDK setGroupEnvironment (w22/m603): a null environmentId
		// takes the group out of the environment it is in.
		"setSandboxGroupEnvironment": &graphql.Field{
			Type: sandboxGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
				"ownerId":       gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				g, err := s.SetGroupEnvironment(gqlutil.OwnerScoped(p), p.Args["id"].(string), gqlutil.StrPtr(p.Args, "environmentId"))
				if err != nil {
					return nil, err
				}
				return s.withGroupCounters(g, nil), nil
			},
		},
		// Render's dashboard renames a group with
		// `updateSandboxGroup(id, patch: { name })` (w1/m760); bex's limit
		// update keeps its concurrencyLimit argument. Either, or both.
		"updateSandboxGroup": &graphql.Field{
			Type: sandboxGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"id":               gqlutil.ReqArg(graphql.String),
				"concurrencyLimit": gqlutil.Arg(graphql.Int),
				"patch":            gqlutil.Arg(sandboxGroupPatchInput),
				"ownerId":          gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var update GroupUpdate
				if limit, ok := p.Args["concurrencyLimit"].(int); ok {
					update.ConcurrencyLimit = &limit
				}
				if patch, ok := p.Args["patch"].(map[string]any); ok {
					if name, ok := patch["name"].(string); ok {
						update.Name = &name
					}
				}
				g, err := s.UpdateGroup(gqlutil.OwnerScoped(p), p.Args["id"].(string), update)
				if err != nil {
					return nil, err
				}
				return s.withGroupCounters(g, nil), nil
			},
		},
	}
}

type listGroupsArgs struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"the cursor of the previous page; omit it for the first page"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"groups per page, 1 to 100; default 20"`
}

type listGroupsResult struct {
	SandboxGroups []Group `json:"sandboxGroups"`
	Cursor        string  `json:"cursor,omitempty" jsonschema:"pass it as cursor to get the next page; absent on the last page"`
}

type deleteResult struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type groupIDArgs struct {
	ID string `json:"id" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
}

type createGroupArgs struct {
	OwnerID       string  `json:"ownerId,omitempty"`
	Name          string  `json:"name" jsonschema:"the group's name, unique in the workspace: 1 to 100 characters, with no leading or trailing space"`
	Region        string  `json:"region,omitempty" jsonschema:"omit it, or send oregon (Render's value) or the platform's own region; any other is refused, and the group runs in the platform's region either way"`
	EnvironmentID *string `json:"environmentId,omitempty" jsonschema:"optional environment id (evm-...; legacy env-... accepted) in the target workspace to place the group in; it is returned as environmentId; an empty value is refused. Membership only: who can see or use the group does not change"`
}

type setGroupEnvironmentArgs struct {
	ID            string  `json:"id" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
	EnvironmentID *string `json:"environmentId,omitempty" jsonschema:"the environment (evm-...) to put the group in; omit it or pass null to take the group out of its environment; an empty value is refused"`
}

type updateGroupArgs struct {
	ID               string `json:"id" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
	ConcurrencyLimit int    `json:"concurrencyLimit" jsonschema:"the most active sandboxes the group allows, at least 1; more than the workspace's plan allows a group is lowered to that"`
}

func (s *Service) registerGroupMCP(server *mcp.Server) {
	addTool(s, server, &mcp.Tool{Name: "list_sandbox_groups", Title: "List sandbox groups", Description: "List the caller's workspace's sandbox groups, newest first, with each group's concurrencyLimit and whether it is the default. A sandbox is created in one group (spawn_sandbox sandboxGroupId, default: the workspace's default group); a group at its concurrencyLimit refuses a create or a resume with SANDBOX_GROUP_CONCURRENCY_LIMIT.",
		InputSchema: mcputil.InputSchema[listGroupsArgs]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listGroupsArgs) (*mcp.CallToolResult, listGroupsResult, error) {
			// Authorize before judging the limit, like the sibling lists.
			if err := s.AuthorizeAs(ctx, "sandbox.ListGroups", core.RelCanView); err != nil {
				return nil, listGroupsResult{}, err
			}
			limit, err := validateSandboxPageLimit(in.Limit)
			if err != nil {
				return nil, listGroupsResult{}, err
			}
			out, next, err := s.listGroupsFetched(ctx, in.Cursor, limit)
			return nil, listGroupsResult{SandboxGroups: out, Cursor: next}, err
		})
	addTool(s, server, &mcp.Tool{Name: "get_sandbox_group", Title: "Get sandbox group", Description: "Get one sandbox group by id."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in groupIDArgs) (*mcp.CallToolResult, Group, error) {
			g, err := s.GetGroup(ctx, in.ID)
			return nil, g, err
		})
	addTool(s, server, &mcp.Tool{Name: "create_sandbox_group", Title: "Create sandbox group", Description: "Create a sandbox group with a unique name. The first group created outside an environment becomes the workspace's default; a group created with environmentId never does, since the default group can't be in an environment. A workspace may have a limited number of groups. A group and its sandboxes run in the platform's region, which the group reports; region may be omitted, oregon (Render's value) or that region. environmentId optionally places the group in one of the workspace's project environments (list_environments), as Render's clients do; the group returns it as environmentId, null when it is in none, and set_sandbox_group_environment moves it later. Placement is membership only: who can see or use the group does not change. A protected environment needs a workspace Admin, and another workspace's environment is not found."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in createGroupArgs) (*mcp.CallToolResult, Group, error) {
			req := CreateGroupRequest{OwnerID: in.OwnerID, Name: in.Name, Region: in.Region,
				invalid: core.BlankEnvironment(in.EnvironmentID, core.CreateInNoEnvironment)}
			if in.EnvironmentID != nil {
				req.EnvironmentID = *in.EnvironmentID
			}
			g, err := s.CreateGroup(ctx, req)
			return nil, g, err
		})
	addTool(s, server, &mcp.Tool{Name: "set_default_sandbox_group", Title: "Set default sandbox group", Description: "Make a sandbox group the workspace's default: a sandbox create or image import that names no group then uses it. The previous default stays as an ordinary group. A group in an environment can't be the default (default_sandbox_group_not_allowed_in_environment); take it out of its environment first (set_sandbox_group_environment).", Annotations: mcputil.NonDestructiveAnnotations(true, false)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in groupIDArgs) (*mcp.CallToolResult, Group, error) {
			g, err := s.SetDefaultGroup(ctx, in.ID)
			return nil, g, err
		})
	addTool(s, server, &mcp.Tool{Name: "delete_sandbox_group", Title: "Delete sandbox group", Description: "Delete a sandbox group. This is irreversible: it terminates the group's sandboxes and deletes its imported images, snapshots, and credentials. Deleting a group that holds credentials requires a workspace Admin (and sandbox_credentials: write on a scoped API key), and deleting a group in a protected environment requires a workspace Admin (PROTECTED_ENVIRONMENT_ADMIN_REQUIRED). The workspace's default group cannot be deleted (default_sandbox_group_not_deletable); make another group the default first with set_default_sandbox_group."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in groupIDArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.DeleteGroup(ctx, in.ID); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{ID: in.ID, Deleted: true}, nil
		})
	addTool(s, server, &mcp.Tool{Name: "set_sandbox_group_environment", Title: "Set sandbox group environment", Description: "Put a sandbox group in one of the workspace's project environments (list_environments), move it to another one, or, with no environmentId, take it out of the environment it is in, as Render's SDK setGroupEnvironment and CLI `sandbox-groups environment set|remove` do. A group is in at most one environment. Moving a group into or out of a protected environment needs a workspace Admin (PROTECTED_ENVIRONMENT_ADMIN_REQUIRED). The workspace's default group can't be put in an environment (default_sandbox_group_not_allowed_in_environment); make another group the default first. Placement is membership only: who can see or use the group does not change. Returns the group with its environmentId.", InputSchema: mcputil.InputSchema[setGroupEnvironmentArgs](mcputil.NullableProps("environmentId"))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in setGroupEnvironmentArgs) (*mcp.CallToolResult, Group, error) {
			g, err := s.SetGroupEnvironment(ctx, in.ID, in.EnvironmentID)
			return nil, g, err
		})
	addTool(s, server, &mcp.Tool{Name: "update_sandbox_group", Title: "Update sandbox group", Description: "Set a sandbox group's concurrencyLimit, the most active sandboxes it allows (at least 1; a higher value is capped to the workspace's per-group number, 100 on Hobby, 5,000 on Pro and 10,000 on Scale and higher, and the response returns the effective limit). Lowering it stops no running sandbox; the group just admits no new one until its active count is below the limit. Suspended sandboxes do not count."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in updateGroupArgs) (*mcp.CallToolResult, Group, error) {
			g, err := s.UpdateGroup(ctx, in.ID, GroupUpdate{ConcurrencyLimit: &in.ConcurrencyLimit})
			return nil, g, err
		})
}
