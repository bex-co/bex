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

package registrycreds

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the registry-credentials MCP fragment. A bex superset — Render's
// official MCP server (render-oss/render-mcp-server) ships no registry-credential
// tools at all, so this is new surface, not a tracked Render tool name. The
// parity pin asserts that (internal/api/mcp_parity_ledger_test.go); the manual "checked live"
// date this comment used to carry was replaced in w1/m70, since a date is not a
// check. list_/create_/update_/delete_ follows the
// existing list_services/create_web_service naming convention. The secret
// (authToken) is accepted on create/update but never returned by any tool —
// the same "write-only past creation" rule REST/GraphQL hold.

type listCredentialsResult struct {
	Credentials []credentialWire `json:"credentials"`
}

type getCredentialArgs struct {
	ID string `json:"id" jsonschema:"the registry credential id (rgc-…), as returned by list_registry_credentials"`
}

type createCredentialArgs struct {
	Name      string `json:"name,omitempty" jsonschema:"a human display label; defaults to the host, or the registry's name, when omitted"`
	Registry  string `json:"registry,omitempty" jsonschema:"Render's registry enum: GITHUB (ghcr.io), GITLAB (registry.gitlab.com), DOCKER (docker.io), GOOGLE_ARTIFACT or AWS_ECR. A GOOGLE_ARTIFACT or AWS_ECR credential without host works for every location, or every account and region the token can read. Give registry, host, or both when they agree"`
	Host      string `json:"host,omitempty" jsonschema:"the one registry hostname the credential authenticates to, e.g. us-docker.pkg.dev, or a self-hosted registry the registry enum cannot name; omit it when registry is given, unless the credential should work for that host alone"`
	Username  string `json:"username" jsonschema:"the registry username; for AWS_ECR, the AWS account ID"`
	AuthToken string `json:"authToken" jsonschema:"the registry password or access token — stored, never returned by any tool after this call"`
	ExpiresAt string `json:"expiresAt,omitempty" jsonschema:"RFC3339 timestamp the credential expires at, if it does (e.g. a short-lived AWS ECR token); omit for a credential that never expires"`
}

type updateCredentialArgs struct {
	ID   string  `json:"id" jsonschema:"the registry credential id (rgc-…), as returned by list_registry_credentials"`
	Name *string `json:"name,omitempty" jsonschema:"new display label; omit to leave unchanged"`
	// Username/AuthToken/ExpiresAt use the MCP go-sdk's own omission handling
	// (an absent optional field decodes as nil) — the same nil-means-unchanged
	// convention as name.
	Username  *string `json:"username,omitempty" jsonschema:"new registry username; omit to leave unchanged"`
	AuthToken *string `json:"authToken,omitempty" jsonschema:"new registry password/token to rotate to; omit to leave the stored secret unchanged"`
	ExpiresAt *string `json:"expiresAt,omitempty" jsonschema:"new RFC3339 expiry; pass an empty string to clear the expiry, omit to leave unchanged"`
}

type deleteCredentialArgs struct {
	ID string `json:"id" jsonschema:"the registry credential id (rgc-…), as returned by list_registry_credentials"`
}

type deletedResult struct {
	Deleted bool `json:"deleted"`
}

// RegisterMCP adds the registry-credentials tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_registry_credentials",
		Title:       "List registry credentials",
		Description: "List the workspace's stored external image-registry credentials (registry, host, username, expiry status — never the secret). A credential with no host works for every host of its registry. Use this before create_registry_credential to check whether a registry is already configured.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listCredentialsResult, error) {
		views, err := s.List(ctx, core.NamedWorkspace(ctx))
		if err != nil {
			return nil, listCredentialsResult{}, err
		}
		return nil, listCredentialsResult{Credentials: toWireList(views)}, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_registry_credential",
		Title:       "Get registry credential",
		Description: "Get one stored registry credential by id (registry, host, username, expiry status — never the secret).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getCredentialArgs) (*mcp.CallToolResult, credentialWire, error) {
		v, err := s.Get(ctx, in.ID)
		if err != nil {
			return nil, credentialWire{}, err
		}
		return nil, toWire(v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_registry_credential",
		Title:       "Create registry credential",
		Description: "Store a credential for a private external image registry (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.), so a service whose image is in that registry can pull it once it selects the credential. Returns the credential with its id, never its secret. Render's own MCP server has no registry-credential tools.",
		// The enum refuses a bad registry in the schema, whose refusal the
		// server redacts, so the value is never repeated (w34-routine/430).
		InputSchema: mcputil.InputSchema[createCredentialArgs](mcputil.PropEnum("registry", renderRegistries...)),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createCredentialArgs) (*mcp.CallToolResult, credentialWire, error) {
		v, err := s.Create(ctx, CreateRequest{
			OwnerID: core.NamedWorkspace(ctx), Name: in.Name, Registry: in.Registry, Host: in.Host,
			Username: in.Username, Secret: in.AuthToken, ExpiresAtRaw: in.ExpiresAt,
		})
		if err != nil {
			return nil, credentialWire{}, err
		}
		return nil, toWire(v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_registry_credential",
		Title:       "Update registry credential",
		Description: "Change a stored registry credential's name/username/expiry, and/or rotate its secret. Omitted fields are left unchanged; pass expiresAt as an empty string to clear an expiry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateCredentialArgs) (*mcp.CallToolResult, credentialWire, error) {
		v, err := s.Update(ctx, in.ID, UpdateRequest{
			Name: in.Name, Username: in.Username, Secret: in.AuthToken, ExpiresAtRaw: in.ExpiresAt,
		})
		if err != nil {
			return nil, credentialWire{}, err
		}
		return nil, toWire(v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_registry_credential",
		Title:       "Delete registry credential",
		Description: "Delete a stored registry credential. Services already using the credential's materialized pull secret are unaffected until their next deploy re-resolves it.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteCredentialArgs) (*mcp.CallToolResult, deletedResult, error) {
		err := s.Delete(ctx, in.ID)
		return nil, deletedResult{Deleted: err == nil}, err
	})
}
