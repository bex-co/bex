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
	"encoding/json"
	"fmt"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// Build sources on GraphQL and MCP (w2/m254 t007, ADR097): bex extensions
// named after Render's REST verbs, over the same service verbs REST calls.
// A build source's build-time environment uses the env-var, secret-file and
// env-group verbs with its bds- id as serviceId.

var buildSourceGitGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildSourceGit",
	Fields: graphql.Fields{
		"repoUrl":      gqlutil.StrField(func(g *BuildSourceGit) any { return g.RepoURL }),
		"branch":       gqlutil.StrField(func(g *BuildSourceGit) any { return g.Branch }),
		"buildCommand": gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.BuildCommand }),
		"buildFilter": gqlutil.Typed(buildFilterGQLType, func(g *BuildSourceGit) any {
			if g.BuildFilter == nil {
				return nil
			}
			return *g.BuildFilter
		}),
		"dockerContext":        gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.DockerContext }),
		"dockerfilePath":       gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.DockerfilePath }),
		"runtime":              gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.Runtime }),
		"registryCredentialId": gqlutil.StrField(func(g *BuildSourceGit) any { return g.RegistryCredentialID }),
		"region":               gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.Region }),
		"rootDir":              gqlutil.OptionalStrField(func(g *BuildSourceGit) any { return g.RootDir }),
	},
})

var buildSourceImageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildSourceImage",
	Fields: graphql.Fields{
		"ownerId":              gqlutil.StrField(func(i *BuildSourceImage) any { return i.OwnerID }),
		"imageUrl":             gqlutil.StrField(func(i *BuildSourceImage) any { return i.ImageURL }),
		"registryCredentialId": gqlutil.StrField(func(i *BuildSourceImage) any { return i.RegistryCredentialID }),
	},
})

var buildSourceServiceLinkGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildSourceServiceLink",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(l BuildSourceServiceLink) any { return l.ID }),
		"name": gqlutil.StrField(func(l BuildSourceServiceLink) any { return l.Name }),
	},
})

var buildSourceLatestBuildGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildSourceLatestBuild",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(b *BuildSourceLatestBuild) any { return b.ID }),
		"status":    gqlutil.StrField(func(b *BuildSourceLatestBuild) any { return b.Status }),
		"createdAt": gqlutil.StrField(func(b *BuildSourceLatestBuild) any { return b.CreatedAt }),
		"updatedAt": gqlutil.StrField(func(b *BuildSourceLatestBuild) any { return b.UpdatedAt }),
	},
})

var buildSourceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "BuildSource",
	Fields: graphql.Fields{
		"id":           gqlutil.StrField(func(b BuildSourceView) any { return b.ID }),
		"name":         gqlutil.StrField(func(b BuildSourceView) any { return b.Name }),
		"ownerId":      gqlutil.StrField(func(b BuildSourceView) any { return b.OwnerID }),
		"projectId":    gqlutil.OptionalStrField(func(b BuildSourceView) any { return b.ProjectID }),
		"git":          gqlutil.Typed(buildSourceGitGQLType, func(b BuildSourceView) any { return b.Git }),
		"image":        gqlutil.Typed(buildSourceImageGQLType, func(b BuildSourceView) any { return b.Image }),
		"serviceLinks": gqlutil.Typed(graphql.NewList(buildSourceServiceLinkGQLType), func(b BuildSourceView) any { return b.ServiceLinks }),
		"dataCenter":   gqlutil.DataCenterField(func(b BuildSourceView) datacenters.DataCenter { return b.DataCenter }),
		"latestBuild": gqlutil.Typed(buildSourceLatestBuildGQLType, func(b BuildSourceView) any {
			if b.LatestBuild == nil {
				return nil
			}
			return b.LatestBuild
		}),
		"envVar": &graphql.Field{
			Type: envVarGQLType,
			Args: graphql.FieldConfigArgument{
				"key": gqlutil.ReqArg(graphql.String),
			},
			Resolve: envVarValueResolve,
		},
		"secretFile": &graphql.Field{
			Type: secretFileGQLType,
			Args: graphql.FieldConfigArgument{
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: secretFileContentResolve,
		},
		// Render's artifactSourceRepoCommits and artifactSourceRepoCommit:
		// a git build source's recent commits and a lookup, for Build a
		// specific commit and a build's Commits tab (w2/m862), the same reads
		// a Service nests.
		"repoCommits": repoCommitsGQLField,
		"repoCommit":  repoCommitGQLField,
		"cursor":      gqlutil.StrField(func(b BuildSourceView) any { return b.ID }),
		"createdAt":   gqlutil.StrField(func(b BuildSourceView) any { return b.CreatedAt }),
		"updatedAt":   gqlutil.StrField(func(b BuildSourceView) any { return b.UpdatedAt }),
	},
})

var buildSourceGitInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BuildSourceGitInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"repoUrl":              &graphql.InputObjectFieldConfig{Type: graphql.String},
		"branch":               &graphql.InputObjectFieldConfig{Type: graphql.String},
		"buildCommand":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"buildFilter":          &graphql.InputObjectFieldConfig{Type: buildFilterInputType},
		"dockerContext":        &graphql.InputObjectFieldConfig{Type: graphql.String},
		"dockerfilePath":       &graphql.InputObjectFieldConfig{Type: graphql.String},
		"runtime":              &graphql.InputObjectFieldConfig{Type: graphql.String},
		"registryCredentialId": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"region":               &graphql.InputObjectFieldConfig{Type: graphql.String},
		"rootDir":              &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

var buildSourceImageInputType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "BuildSourceImageInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"ownerId":              &graphql.InputObjectFieldConfig{Type: graphql.String},
		"imageUrl":             &graphql.InputObjectFieldConfig{Type: graphql.String},
		"registryCredentialId": &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

// gqlDecodeArg decodes an input argument into its REST shape: the input
// fields carry the REST JSON names. The zero value when absent.
func gqlDecodeArg[T any](args map[string]any, key string) (T, error) {
	var out T
	v, ok := args[key]
	if !ok || v == nil {
		return out, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("%w: %s: %v", core.ErrBadRequest, key, err)
	}
	return out, nil
}

func (s *Service) buildSourceGQLQueryFields() graphql.Fields {
	return graphql.Fields{
		"buildSources": &graphql.Field{
			Type: graphql.NewList(buildSourceGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId":       gqlutil.Arg(graphql.String),
				"name":          gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"projectId":     gqlutil.Arg(graphql.String),
				"createdBefore": gqlutil.Arg(graphql.String),
				"createdAfter":  gqlutil.Arg(graphql.String),
				"updatedBefore": gqlutil.Arg(graphql.String),
				"updatedAfter":  gqlutil.Arg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.listBuildSourcesPageRaw(p.Context, gqlutil.Str(p.Args, "ownerId"),
					gqlutil.StringList(p.Args["name"]),
					func(k string) *string { return gqlutil.StrPtr(p.Args, k) },
					gqlutil.Str(p.Args, "cursor"),
					func() (int, error) { return gqlutil.PageLimitOrDefault(p.Args, core.ZeroEveryRow) })
			},
		},
		"buildSource": gqlutil.IDVerb(buildSourceGQLType, s.GetBuildSource),
	}
}

func (s *Service) buildSourceGQLMutationFields() graphql.Fields {
	return graphql.Fields{
		"createBuildSource": &graphql.Field{
			Type: buildSourceGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":     gqlutil.ReqArg(graphql.String),
				"name":        gqlutil.ReqArg(graphql.String),
				"projectId":   gqlutil.Arg(graphql.String),
				"git":         gqlutil.Arg(buildSourceGitInputType),
				"image":       gqlutil.Arg(buildSourceImageInputType),
				"envVars":     gqlutil.Arg(graphql.NewList(gqlutil.EnvVarInputType)),
				"secretFiles": gqlutil.Arg(graphql.NewList(secretFileInputType)),
				"serviceIds":  gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"envGroupIds": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				git, err := gqlDecodeArg[*sentBuildSourceGit](p.Args, "git")
				if err != nil {
					return nil, err
				}
				image, err := gqlDecodeArg[*BuildSourceImage](p.Args, "image")
				if err != nil {
					return nil, err
				}
				envVars, err := gqlDecodeArg[[]envVarInput](p.Args, "envVars")
				if err != nil {
					return nil, err
				}
				secretFiles, err := gqlDecodeArg[[]secretFileInput](p.Args, "secretFiles")
				if err != nil {
					return nil, err
				}
				serviceIDs, err := gqlDecodeArg[[]string](p.Args, "serviceIds")
				if err != nil {
					return nil, err
				}
				envGroupIDs, err := gqlDecodeArg[[]string](p.Args, "envGroupIds")
				if err != nil {
					return nil, err
				}
				return s.CreateBuildSource(p.Context, CreateBuildSourceRequest{
					OwnerID: p.Args["ownerId"].(string), Name: p.Args["name"].(string),
					Image: image, EnvVars: envVars, SecretFiles: secretFiles,
					ServiceIDs: serviceIDs, EnvGroupIDs: envGroupIDs,
				}.from(gqlutil.StrPtr(p.Args, "projectId"), git))
			},
		},
		"updateBuildSource": &graphql.Field{
			Type: buildSourceGQLType,
			Args: graphql.FieldConfigArgument{
				"id":    gqlutil.ReqArg(graphql.String),
				"name":  gqlutil.Arg(graphql.String),
				"git":   gqlutil.Arg(buildSourceGitInputType),
				"image": gqlutil.Arg(buildSourceImageInputType),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				git, err := gqlDecodeArg[*BuildSourceGitPatch](p.Args, "git")
				if err != nil {
					return nil, err
				}
				image, err := gqlDecodeArg[*BuildSourceImage](p.Args, "image")
				if err != nil {
					return nil, err
				}
				return s.UpdateBuildSource(p.Context, p.Args["id"].(string), UpdateBuildSourceRequest{Name: gqlutil.StrPtr(p.Args, "name"), Git: git, Image: image})
			},
		},
		// linkBuildSource is REST's PATCH buildSourceId: the service builds from
		// the source from now on; startCommand is the only setting that may ride
		// along (Render). Passing deploy: true (used by Settings → Update Source,
		// w4/m593) immediately starts one deploy when the build source already
		// has a succeeded build and the service is not suspended.
		"linkBuildSource": &graphql.Field{
			Type: serviceGQLType,
			Args: graphql.FieldConfigArgument{
				"serviceId":     gqlutil.ReqArg(graphql.String),
				"buildSourceId": gqlutil.ReqArg(graphql.String),
				"startCommand":  gqlutil.Arg(graphql.String),
				// dryRun runs every check and writes nothing (REST's ?dryRun).
				"dryRun": gqlutil.Arg(graphql.Boolean),
				"deploy": &graphql.ArgumentConfig{Type: graphql.Boolean, DefaultValue: false},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				serviceID := p.Args["serviceId"].(string)
				buildSourceID := p.Args["buildSourceId"].(string)
				dryRun, _ := p.Args["dryRun"].(bool)
				deploy, _ := p.Args["deploy"].(bool)
				if deploy && !dryRun {
					if err := s.RequireMissingKeyGrants(p.Context, core.KeyDeploysRun); err != nil {
						return nil, err
					}
				}
				updated, err := s.LinkBuildSource(withLinkOverride(p.Context, linkOverrideGraphQL), serviceID, buildSourceID, gqlutil.StrPtr(p.Args, "startCommand"), dryRun)
				if err != nil {
					return nil, err
				}
				if deploy && !dryRun {
					if carrier := s.linkedBuildSource(p.Context, updated.OwnerID, updated.BuildSourceID); carrier != nil && core.CurrentBuild(carrier) != "" {
						return s.triggerSourceDeploy(p.Context, serviceID, updated)
					}
				}
				return updated, nil
			},
		},
		"deleteBuildSource": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{"id": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteBuildSource(p.Context, p.Args["id"].(string))
				return err == nil, err
			},
		},
	}
}

// sentBuildSourceGit is a GraphQL or MCP create's git source, with a branch
// that tells one sent blank from one left out. REST is Render's, and decodes
// BuildSourceGit itself.
type sentBuildSourceGit struct {
	BuildSourceGit
	Branch *string `json:"branch,omitempty" jsonschema:"the branch to build; default the repository's default branch. An empty value is refused"`
}

// from adds the project and git source a GraphQL or MCP create sent. Read as
// left out, a blank projectId put the build source in no project, and a blank
// git.branch built the default branch (w34-routine/622).
func (req CreateBuildSourceRequest) from(projectID *string, git *sentBuildSourceGit) CreateBuildSourceRequest {
	req.ProjectID = derefString(projectID)
	req.invalid = core.BlankArgument(projectID, "projectId must name the project to scope the build source to; leave it out to scope it to none")
	if git != nil {
		git.BuildSourceGit.Branch = derefString(git.Branch)
		req.Git = &git.BuildSourceGit
		req.invalid = cmp.Or(req.invalid,
			core.BlankArgument(git.Branch, "git.branch must name the branch to build; leave it out to build the repository's default branch"))
	}
	return req
}

// createBuildSourceArgs is CreateBuildSourceRequest without ownerId: an MCP
// tool names its workspace with workspaceId, which the gateway strips into
// the context (api/mcp_workspace.go), so a required ownerId in the schema made
// the tool impossible to call (w9/m180 production check).
type createBuildSourceArgs struct {
	Name        string              `json:"name" jsonschema:"the build source name, unique in the workspace"`
	ProjectID   *string             `json:"projectId,omitempty" jsonschema:"optional project to scope the build source to; an empty value is refused"`
	Git         *sentBuildSourceGit `json:"git,omitempty" jsonschema:"a git-backed source; exactly one of git or image"`
	Image       *BuildSourceImage   `json:"image,omitempty" jsonschema:"an image-backed source; exactly one of git or image"`
	EnvVars     []envVarInput       `json:"envVars,omitempty" jsonschema:"initial build-time env vars (git sources only)"`
	SecretFiles []secretFileInput   `json:"secretFiles,omitempty" jsonschema:"initial build-time secret files (git sources only)"`
	ServiceIDs  []string            `json:"serviceIds,omitempty" jsonschema:"service ids (srv-… or crn-…) to link to the new build source; each is checked as a PATCH buildSourceId is, and none deploys until the deploy API is called"`
	EnvGroupIDs []string            `json:"envGroupIds,omitempty" jsonschema:"environment group ids (evg-…) to link into the build-time environment; git sources only, and not groups scoped to an environment"`
}

type listBuildSourcesArgs struct {
	OwnerID       string   `json:"ownerId,omitempty" jsonschema:"the workspace id; defaults to your workspace"`
	Name          []string `json:"name,omitempty" jsonschema:"only build sources with these names"`
	ProjectID     string   `json:"projectId,omitempty" jsonschema:"only build sources scoped to this project"`
	CreatedBefore *string  `json:"createdBefore,omitempty" jsonschema:"RFC3339; only build sources created before this time"`
	CreatedAfter  *string  `json:"createdAfter,omitempty" jsonschema:"RFC3339; only build sources created after this time"`
	UpdatedBefore *string  `json:"updatedBefore,omitempty" jsonschema:"RFC3339; only build sources updated before this time"`
	UpdatedAfter  *string  `json:"updatedAfter,omitempty" jsonschema:"RFC3339; only build sources updated after this time"`
	Cursor        string   `json:"cursor,omitempty" jsonschema:"the cursor of the previous page's last build source"`
	Limit         *int     `json:"limit,omitempty" jsonschema:"page size, default 20, at most 100"`
}

type listBuildSourcesResult struct {
	BuildSources []buildSourceWithCursor `json:"buildSources"`
}

type buildSourceIDArgs struct {
	BuildSourceID string `json:"buildSourceId" jsonschema:"the build source id (bds-…)"`
}

type updateBuildSourceArgs struct {
	BuildSourceID string               `json:"buildSourceId" jsonschema:"the build source id (bds-…)"`
	Name          *string              `json:"name,omitempty" jsonschema:"a new name"`
	Git           *BuildSourceGitPatch `json:"git,omitempty" jsonschema:"git settings to change or switch an image source to git (git.region is honored only on an image->git switch)"`
	Image         *BuildSourceImage    `json:"image,omitempty" jsonschema:"image settings to change or switch a git source to an image"`
}

type linkBuildSourceArgs struct {
	ServiceID     string  `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	BuildSourceID string  `json:"buildSourceId" jsonschema:"the build source id (bds-…) the service builds from from now on"`
	StartCommand  *string `json:"startCommand,omitempty" jsonschema:"the service's start command: required for a native-runtime source, refused for a Docker or image one"`
	DryRun        bool    `json:"dryRun,omitempty" jsonschema:"run every check and change nothing"`
}

type deleteBuildSourceResult struct {
	Deleted bool `json:"deleted"`
}

func (s *Service) registerBuildSourceTools(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_build_sources",
		Title:       "List build sources",
		Description: "List the workspace's build sources: one build feeding the services linked to it, as on Render. Each comes with its git or image settings, its linked services and a cursor for paging.",
		InputSchema: mcputil.InputSchema[listBuildSourcesArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listBuildSourcesArgs) (*mcp.CallToolResult, listBuildSourcesResult, error) {
		page, err := s.listBuildSourcesPageRaw(ctx, in.OwnerID, in.Name,
			func(k string) *string {
				return map[string]*string{"projectId": &in.ProjectID, "createdBefore": in.CreatedBefore, "createdAfter": in.CreatedAfter,
					"updatedBefore": in.UpdatedBefore, "updatedAfter": in.UpdatedAfter}[k]
			},
			in.Cursor,
			func() (int, error) { return core.ZeroEveryRow.PageLimitOrDefault(in.Limit) })
		return nil, listBuildSourcesResult{BuildSources: toBuildSourceList(page)}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_build_source",
		Title:       "Get build source",
		Description: "Get one build source with its git or image settings and linked services.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in buildSourceIDArgs) (*mcp.CallToolResult, BuildSourceView, error) {
		v, err := s.GetBuildSource(ctx, in.BuildSourceID)
		return nil, v, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_build_source",
		Title:       "Create build source",
		Description: "Create a git- or image-backed build source (exactly one of git or image), optionally seeding its build-time envVars, secretFiles and envGroupIds (git sources only) and linking serviceIds, as Render's create does. Change the environment later with the env-var tools, passing the build source id as serviceId; link more services by creating or updating them with buildSourceId. Returns the build source with its id.",
		InputSchema: mcputil.InputSchema[createBuildSourceArgs](mcputil.NullableEnvVarValue("envVars")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createBuildSourceArgs) (*mcp.CallToolResult, BuildSourceView, error) {
		v, err := s.CreateBuildSource(ctx, CreateBuildSourceRequest{
			OwnerID: core.NamedWorkspace(ctx), Name: in.Name,
			Image: in.Image, EnvVars: in.EnvVars, SecretFiles: in.SecretFiles,
			ServiceIDs: in.ServiceIDs, EnvGroupIDs: in.EnvGroupIDs,
		}.from(in.ProjectID, in.Git))
		return nil, v, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_build_source",
		Title:       "Update build source",
		Description: "Change a build source's name or settings. Saved without building or deploying, as on Render. Trigger a build to apply a git source's change; an image source has nothing to build, so each linked service runs its new image from its next deploy. Returns the updated build source.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateBuildSourceArgs) (*mcp.CallToolResult, BuildSourceView, error) {
		v, err := s.UpdateBuildSource(ctx, in.BuildSourceID, UpdateBuildSourceRequest{Name: in.Name, Git: in.Git, Image: in.Image})
		return nil, v, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "link_service_to_build_source",
		Title:       "Link service to build source",
		Description: "Make a service build from a build source, as Render's update-service buildSourceId does: its own repo or image is cleared, and the link is saved without deploying (trigger a deploy to use it). Returns the updated service.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in linkBuildSourceArgs) (*mcp.CallToolResult, renderService, error) {
		return s.renderServiceResult(ctx)(s.LinkBuildSource(withLinkOverride(ctx, linkOverrideMCP), in.ServiceID, in.BuildSourceID, in.StartCommand, in.DryRun))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_build_source",
		Title:       "Delete build source",
		Description: "Delete a build source. Refused while services are linked to it. Returns {deleted: true}.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in buildSourceIDArgs) (*mcp.CallToolResult, deleteBuildSourceResult, error) {
		err := s.DeleteBuildSource(ctx, in.BuildSourceID)
		return nil, deleteBuildSourceResult{Deleted: err == nil}, err
	})
}
