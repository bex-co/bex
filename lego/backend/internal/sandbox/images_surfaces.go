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
	"net/http"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// The REST, GraphQL and MCP surfaces of imported sandbox images (w2/m358).
// All three call the same Service verbs, so a refusal carries one code.

// registerImageREST mounts Render's four sandbox-build routes.
func (s *Service) registerImageREST(mux *http.ServeMux) {
	s.handle(mux, "POST /v1/sandbox-groups/{sandboxGroupId}/builds", func(w http.ResponseWriter, r *http.Request) {
		var req ImportImageRequest
		r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		b, err := s.ImportImage(r.Context(), r.PathValue("sandboxGroupId"), req)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, b)
	})
	s.handle(mux, "GET /v1/sandbox-groups/{sandboxGroupId}/builds", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		after, limit := core.PageParams(query)
		builds, _, err := s.ListImages(r.Context(), r.PathValue("sandboxGroupId"), query.Get("name"), core.QueryList(query, "status"), after, limit)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		envelopes := make([]BuildEnvelope, 0, len(builds))
		for _, b := range builds {
			envelopes = append(envelopes, BuildEnvelope{Build: b, Cursor: b.ID})
		}
		core.WriteJSON(w, http.StatusOK, envelopes)
	})
	s.handle(mux, "DELETE /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteImage(r.Context(), r.PathValue("sandboxGroupId"), r.PathValue("buildId"))
	}))
	s.handle(mux, "GET /v1/sandbox-groups/{sandboxGroupId}/builds/{buildId}", func(w http.ResponseWriter, r *http.Request) {
		b, err := s.GetImage(r.Context(), r.PathValue("sandboxGroupId"), r.PathValue("buildId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, b)
	})
}

var sandboxImageSourceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxImageSource",
	Fields: graphql.Fields{
		"repository": gqlutil.ReqStrField(func(s BuildSource) any { return s.Repository }),
		"image":      gqlutil.ReqStrField(func(s BuildSource) any { return s.Image }),
		"reference":  gqlutil.ReqStrField(func(s BuildSource) any { return s.Reference }),
	},
})

// sandboxImageGQLType is the GraphQL projection of a Build.
var sandboxImageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxImage",
	Fields: graphql.Fields{
		"id":             gqlutil.ReqStrField(func(b Build) any { return b.ID }),
		"sandboxGroupId": gqlutil.ReqStrField(func(b Build) any { return b.SandboxGroupID }),
		"name":           gqlutil.ReqStrField(func(b Build) any { return b.Name }),
		"source":         gqlutil.Typed(graphql.NewNonNull(sandboxImageSourceGQLType), func(b Build) any { return b.Source }),
		"sourceDigest":   gqlutil.ReqStrField(func(b Build) any { return b.SourceDigest }),
		"status":         gqlutil.ReqStrField(func(b Build) any { return b.Status }),
		"failureReason":  gqlutil.StrField(func(b Build) any { return b.FailureReason }),
		"failureCode":    gqlutil.StrField(func(b Build) any { return b.FailureCode }),
		"createdAt":      gqlutil.TimeField(func(b Build) any { return b.CreatedAt }),
		"finishedAt":     gqlutil.TimeField(func(b Build) any { return b.FinishedAt }),
	},
})

func (s *Service) imageQueryFields() graphql.Fields {
	return graphql.Fields{
		"sandboxImages": &graphql.Field{
			Type: graphql.NewList(sandboxImageGQLType),
			Args: graphql.FieldConfigArgument{
				"sandboxGroupId": gqlutil.ReqArg(graphql.String),
				"name":           gqlutil.Arg(graphql.String),
				"status":         gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"ownerId":        gqlutil.Arg(graphql.String),
				"cursor":         gqlutil.Arg(graphql.String),
				"limit":          gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Resolve (and authorize) the group before judging the
				// limit, like the sibling lists: a denied caller reads
				// the refusal, never the limit's 400. The As seam keeps
				// the sandbox.ListImages audit verb.
				ctx, group, err := s.imageGroupAs(gqlutil.OwnerScoped(p), p.Args["sandboxGroupId"].(string), core.RelCanView, "sandbox.ListImages")
				if err != nil {
					return nil, err
				}
				limit, err := historyPageLimit(gqlutil.IntPtr(p.Args, "limit"))
				if err != nil {
					return nil, err
				}
				builds, _, err := s.listImagesFetched(ctx, group, gqlutil.Str(p.Args, "name"),
					gqlutil.StringList(p.Args["status"]), gqlutil.Str(p.Args, "cursor"), limit)
				return builds, err
			},
		},
		"sandboxImage": &graphql.Field{
			Type: sandboxImageGQLType,
			Args: graphql.FieldConfigArgument{
				"sandboxGroupId": gqlutil.ReqArg(graphql.String),
				"id":             gqlutil.ReqArg(graphql.String),
				"ownerId":        gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetImage(gqlutil.OwnerScoped(p), p.Args["sandboxGroupId"].(string), p.Args["id"].(string))
			},
		},
	}
}

func (s *Service) imageMutationFields() graphql.Fields {
	return graphql.Fields{
		"deleteSandboxImage": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"sandboxGroupId": gqlutil.ReqArg(graphql.String),
				"id":             gqlutil.ReqArg(graphql.String),
				"ownerId":        gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.DeleteImage(gqlutil.OwnerScoped(p), p.Args["sandboxGroupId"].(string), p.Args["id"].(string)); err != nil {
					return nil, err
				}
				return true, nil
			},
		},
		"importSandboxImage": &graphql.Field{
			Type: sandboxImageGQLType,
			Args: graphql.FieldConfigArgument{
				"sandboxGroupId": gqlutil.ReqArg(graphql.String),
				"name":           gqlutil.ReqArg(graphql.String),
				"sourceImage":    gqlutil.ReqArg(graphql.String),
				// A private registry's credential, used for this import only.
				"registryUsername": gqlutil.Arg(graphql.String),
				"registryPassword": gqlutil.Arg(graphql.String),
				"ownerId":          gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				req := ImportImageRequest{Name: p.Args["name"].(string), SourceImage: p.Args["sourceImage"].(string)}
				if user, pass := gqlutil.Str(p.Args, "registryUsername"), gqlutil.Str(p.Args, "registryPassword"); user != "" || pass != "" {
					req.RegistryCredential = &RegistryCredential{Username: user, Password: pass}
				}
				return s.ImportImage(gqlutil.OwnerScoped(p), p.Args["sandboxGroupId"].(string), req)
			},
		},
	}
}

type listImagesArgs struct {
	SandboxGroupID string   `json:"sandboxGroupId" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
	Name           string   `json:"name,omitempty" jsonschema:"only imports of exactly this image name"`
	Status         []string `json:"status,omitempty" jsonschema:"only imports in these statuses: pending, running, succeeded, failed; default all"`
	Cursor         string   `json:"cursor,omitempty" jsonschema:"the cursor of the previous page; omit it for the first page"`
	Limit          *int     `json:"limit,omitempty" jsonschema:"imports per page, 1 to 100; default 20"`
}

type listImagesResult struct {
	SandboxImages []Build `json:"sandboxImages"`
	Cursor        string  `json:"cursor,omitempty" jsonschema:"pass it as cursor to get the next page; absent on the last page"`
}

type getImageArgs struct {
	SandboxGroupID string `json:"sandboxGroupId" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
	ID             string `json:"id" jsonschema:"the import's id (sbb-…, from list_sandbox_images)"`
}

type importImageArgs struct {
	SandboxGroupID string `json:"sandboxGroupId" jsonschema:"the sandbox group's id (sbg-…, from list_sandbox_groups)"`
	ImportImageRequest
}

func (s *Service) registerImageMCP(server *mcp.Server) {
	addTool(s, server, &mcp.Tool{Name: "import_sandbox_image", Title: "Import sandbox image", Description: "Import an OCI image (sourceImage, by tag or digest, e.g. python:3.13) into a sandbox group under a name, so sandboxes can start from it (spawn_sandbox buildId or buildName). Returns at once with status pending or running; poll get_sandbox_image until it is succeeded or failed (failureCode and failureReason say why). An image must be linux/amd64 and include /bin/sh, cat, mkdir, mount, pivot_root and umount: one that is not fails with unsupported_platform, one without them with missing_boot_tools, and one whose config or layers cannot be read with invalid_image. registryCredential {username, password} pulls from a private registry and is used for this import only, never stored. Importing a name and digest the group already has returns that image. An app connected with OAuth is refused it: the person imports the image with the bex CLI (bex sandbox-groups images import), and the app then starts sandboxes from it."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in importImageArgs) (*mcp.CallToolResult, Build, error) {
			b, err := s.ImportImage(ctx, in.SandboxGroupID, in.ImportImageRequest)
			return nil, b, err
		})
	addTool(s, server, &mcp.Tool{Name: "get_sandbox_image", Title: "Get sandbox image", Description: "Get one image imported into a sandbox group, with its status."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in getImageArgs) (*mcp.CallToolResult, Build, error) {
			b, err := s.GetImage(ctx, in.SandboxGroupID, in.ID)
			return nil, b, err
		})
	addTool(s, server, &mcp.Tool{Name: "delete_sandbox_image", Title: "Delete sandbox image", Description: "Delete an image imported into a sandbox group, as Render's delete-sandbox-build. It no longer lists, reads or starts sandboxes, by id or by name; deleting it again succeeds. Refused with image_in_use while what descends from it lives: sandboxes that have not terminated and were started from it or from a snapshot of it, and snapshots of it that have neither expired nor failed. Terminate the sandboxes and delete the snapshots, or wait for them to expire, first.", Annotations: mcputil.DestructiveAnnotations(true)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in getImageArgs) (*mcp.CallToolResult, deleteResult, error) {
			if err := s.DeleteImage(ctx, in.SandboxGroupID, in.ID); err != nil {
				return nil, deleteResult{}, err
			}
			return nil, deleteResult{ID: in.ID, Deleted: true}, nil
		})
	addTool(s, server, &mcp.Tool{Name: "list_sandbox_images", Title: "List sandbox images", Description: "List the images imported into a sandbox group, newest first. Optional name keeps one image's versions; optional status keeps pending, running, succeeded or failed ones.",
		InputSchema: mcputil.InputSchema[listImagesArgs]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listImagesArgs) (*mcp.CallToolResult, listImagesResult, error) {
			// Resolve (and authorize) the group before judging the limit.
			ctx, group, err := s.imageGroupAs(ctx, in.SandboxGroupID, core.RelCanView, "sandbox.ListImages")
			if err != nil {
				return nil, listImagesResult{}, err
			}
			limit, err := historyPageLimit(in.Limit)
			if err != nil {
				return nil, listImagesResult{}, err
			}
			out, next, err := s.listImagesFetched(ctx, group, in.Name, in.Status, in.Cursor, limit)
			return nil, listImagesResult{SandboxImages: out, Cursor: next}, err
		})
}
