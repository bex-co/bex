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

package workspaces

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// organizations_api.go is the org fragment of the workspaces GraphQL schema
// and MCP registry (w7/m464, ADR115 D8). Render's public REST API has no org
// read besides the audit log, so REST stays Render's owner shapes. GraphQL
// and MCP carry the same fields and answer the same codes.

// organizationRefGQLType is the org a Workspace belongs to.
var organizationRefGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "WorkspaceOrganization",
	Fields: graphql.Fields{
		"id":                 gqlutil.ReqStrField(func(o store.Organization) any { return o.ID }),
		"name":               gqlutil.ReqStrField(func(o store.Organization) any { return o.Name }),
		"primaryWorkspaceId": gqlutil.ReqStrField(func(o store.Organization) any { return o.PrimaryWorkspaceID }),
		// The org's login settings (w7/m466): while one is on, the workspace
		// enforces it whatever its own setting is, and its own switch shows as
		// required by the org. allowedLoginMethods is the org's set (w1/m792),
		// requireGoogleLogin true while it is exactly ["google"].
		"requireTwoFactor":    gqlutil.ReqBoolField(func(o store.Organization) any { return o.RequireTwoFactor }),
		"requireGoogleLogin":  gqlutil.ReqBoolField(func(o store.Organization) any { return o.RequireGoogleLogin() }),
		"allowedLoginMethods": gqlutil.Typed(nonNullStrings, func(o store.Organization) any { return o.LoginMethods.Strings() }),
	},
})

// nonNullStrings is [String!]!.
var nonNullStrings = graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))

var organizationWorkspaceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationWorkspace",
	Fields: graphql.Fields{
		"id":             gqlutil.ReqStrField(func(w OrganizationWorkspaceView) any { return w.ID }),
		"name":           gqlutil.ReqStrField(func(w OrganizationWorkspaceView) any { return w.Name }),
		"slug":           gqlutil.ReqStrField(func(w OrganizationWorkspaceView) any { return w.Slug }),
		"plan":           gqlutil.ReqStrField(func(w OrganizationWorkspaceView) any { return w.Plan }),
		"privacy":        gqlutil.ReqStrField(func(w OrganizationWorkspaceView) any { return w.Privacy }),
		"primary":        gqlutil.ReqBoolField(func(w OrganizationWorkspaceView) any { return w.Primary }),
		"viewerIsMember": gqlutil.ReqBoolField(func(w OrganizationWorkspaceView) any { return w.ViewerIsMember }),
		"avatarDownload": gqlutil.AvatarDownloadField(func(w OrganizationWorkspaceView) core.AvatarOwner { return core.WorkspaceAvatar(w.ID) }),
	},
})

// OrganizationKeys is the apikeys side of an org's audit-log keys (w1/m657):
// *apikeys.Service lists them for the org's Owners, and an
// apikeys.OrganizationPurger revokes them when the org ends.
type OrganizationKeys interface {
	ListOrganizationAPITokens(ctx context.Context, orgID string) ([]core.OrganizationAPIToken, error)
	PurgeOrganization(ctx context.Context, orgID string) error
}

// apiTokenGQLType is one of an org's audit-log keys, Render's APIToken as
// organizationAPITokens selects it. expiresAt is always null: the keys do not
// expire.
var apiTokenGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "APIToken",
	Fields: graphql.Fields{
		"id":         gqlutil.ReqStrField(func(t core.OrganizationAPIToken) any { return t.ID }),
		"label":      gqlutil.ReqStrField(func(t core.OrganizationAPIToken) any { return t.Label }),
		"createdAt":  gqlutil.ReqStrField(func(t core.OrganizationAPIToken) any { return t.CreatedAt }),
		"lastUsedAt": gqlutil.OptionalStrField(func(t core.OrganizationAPIToken) any { return t.LastUsedAt }),
		"expiresAt":  gqlutil.OptionalStrField(func(t core.OrganizationAPIToken) any { return t.ExpiresAt }),
		"type":       gqlutil.ReqStrField(func(t core.OrganizationAPIToken) any { return t.Type }),
	},
})

// organizationType is the Organization object, built once per service so
// organizationAPITokens can reach s.OrganizationKeys.
func (s *Service) organizationType() *graphql.Object {
	s.gqlOrganizationOnce.Do(func() {
		s.gqlOrganization = graphql.NewObject(graphql.ObjectConfig{
			Name:        "Organization",
			Description: "A Render organization: a Scale or Enterprise primary workspace and the workspaces it holds under its plan. A change made with a token without bex.read is answered only the id, name and login settings; the other fields are then null.", // ADR115
			Fields: graphql.Fields{
				"id":                 gqlutil.ReqStrField(func(o OrganizationView) any { return o.ID }),
				"name":               gqlutil.ReqStrField(func(o OrganizationView) any { return o.Name }),
				"plan":               gqlutil.OptionalStrField(func(o OrganizationView) any { return o.Plan }),
				"primaryWorkspaceId": gqlutil.OptionalStrField(func(o OrganizationView) any { return o.PrimaryWorkspaceID }),
				"viewerRole":         gqlutil.OptionalStrField(func(o OrganizationView) any { return o.ViewerRole }),
				"createdAt":          gqlutil.OptionalStrField(func(o OrganizationView) any { return o.CreatedAt }),
				// The org's login settings (w7/m466), every org member's to read:
				// Render's allowedLoginMethods and is2FARequired (w1/m792), and
				// bex's names before them. ssoEnabled and ssoRequired are always
				// false: bex offers no SAML SSO (.pm/DO_NOT_DO.md).
				"requireTwoFactor":    gqlutil.ReqBoolField(func(o OrganizationView) any { return o.RequireTwoFactor }),
				"requireGoogleLogin":  gqlutil.ReqBoolField(func(o OrganizationView) any { return o.RequireGoogleLogin }),
				"allowedLoginMethods": gqlutil.Typed(nonNullStrings, func(o OrganizationView) any { return o.AllowedLoginMethods }),
				"is2FARequired":       gqlutil.ReqBoolField(func(o OrganizationView) any { return o.RequireTwoFactor }),
				"ssoEnabled":          gqlutil.ReqBoolField(func(OrganizationView) any { return false }),
				"ssoRequired":         gqlutil.ReqBoolField(func(OrganizationView) any { return false }),
				"workspaces": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(organizationWorkspaceGQLType)), func(o OrganizationView) any {
					if o.Workspaces == nil {
						return nil
					}
					return o.Workspaces
				}),
				// Render's organizationAPITokens (w1/m657): the org's
				// audit-log keys, for its Owners only. Read only when
				// selected.
				"organizationAPITokens": &graphql.Field{
					Type:        graphql.NewList(graphql.NewNonNull(apiTokenGQLType)),
					Description: "The organization's audit-log API keys, oldest first (Org Owners).",
					Resolve: func(p graphql.ResolveParams) (any, error) {
						o, _ := p.Source.(OrganizationView)
						if o.Workspaces == nil {
							return nil, nil // a savedOrganization
						}
						if s.OrganizationKeys == nil {
							return nil, core.ErrAPIKeysUnavailable
						}
						return s.OrganizationKeys.ListOrganizationAPITokens(p.Context, o.ID)
					},
				},
			},
		})
	})
	return s.gqlOrganization
}

// workspaceOrganization reads the org a workspace belongs to, nil for a
// standalone one. The caller already read the workspace, and every person in
// an org workspace is in its org.
func (s *Service) workspaceOrganization(ctx context.Context, w WorkspaceView) (*store.Organization, error) {
	if w.Organization != nil {
		return w.Organization, nil
	}
	orgs, ok := s.organizations()
	if !ok || w.OrganizationID == "" {
		return nil, nil
	}
	o, err := orgs.GetOrganization(ctx, w.OrganizationID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// withOrganizations attaches to each listed workspace the org the caller
// belongs to it through, read in one query (the switcher polls this list).
func (s *Service) withOrganizations(ctx context.Context, subject string, ws []WorkspaceView) ([]WorkspaceView, error) {
	orgs, ok := s.organizations()
	if !ok || !slices.ContainsFunc(ws, func(w WorkspaceView) bool { return w.OrganizationID != "" }) {
		return ws, nil
	}
	memberships, err := orgs.ListOrganizationsForSubject(ctx, subject)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*store.Organization, len(memberships))
	for i := range memberships {
		byID[memberships[i].ID] = &memberships[i].Organization
	}
	for i := range ws {
		ws[i].Organization = byID[ws[i].OrganizationID]
	}
	return ws, nil
}

// organizationGraphQLQuery is the org reads GraphQLQuery contributes.
func (s *Service) organizationGraphQLQuery() graphql.Fields {
	fields := graphql.Fields{
		"organizations": &graphql.Field{
			Type:    graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(s.organizationType()))),
			Resolve: func(p graphql.ResolveParams) (any, error) { return s.ListOrganizations(p.Context) },
		},
		// organization takes the org's id as id, or as organizationId, the
		// name Render's dashboard documents pass it under (w1/m657).
		"organization": &graphql.Field{
			Type:        s.organizationType(),
			Description: "One organization the caller belongs to, by id (or organizationId, Render's name for it).",
			Args: graphql.FieldConfigArgument{
				"id":             gqlutil.Arg(graphql.String),
				"organizationId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				orgID := gqlutil.Str(p.Args, "id")
				if orgID == "" {
					orgID = gqlutil.Str(p.Args, "organizationId")
				}
				if orgID == "" {
					return nil, fmt.Errorf("%w: id or organizationId is required", core.ErrBadRequest)
				}
				return s.GetOrganization(p.Context, orgID)
			},
		},
		// organizationLoginRequirementImpact is the org Security card's
		// confirmation list (w7/m471): Owner only.
		"organizationLoginRequirementImpact": loginRequirementImpactField("organizationId",
			"Who turning a login requirement on for an organization would block in any of its workspaces, with what the org already requires (Owner only).",
			s.OrganizationLoginRequirementImpact),
	}
	maps.Copy(fields, s.organizationLoginMethodsQuery())
	return fields
}

// organizationGraphQLMutation is the org workspace mutations GraphQLMutation
// contributes.
func (s *Service) organizationGraphQLMutation() graphql.Fields {
	fields := graphql.Fields{
		"createOrganizationWorkspace": &graphql.Field{
			Type:        s.workspaceType(),
			Description: "Create a workspace in an organization (Owner only): it takes the org's plan, with no plan fee or payment step. privacy is public or invite_only (the default).",
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"name":           gqlutil.ReqArg(graphql.String),
				"privacy":        gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.CreateOrganizationWorkspace(p.Context, p.Args["organizationId"].(string), p.Args["name"].(string), gqlutil.StrPtr(p.Args, "privacy"))
			},
		},
		"setWorkspacePrivacy": &graphql.Field{
			Type:        s.workspaceType(),
			Description: "Set an organization workspace's privacy, public or invite_only (workspace admins).",
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"privacy":     gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetWorkspacePrivacy(p.Context, p.Args["workspaceId"].(string), p.Args["privacy"].(string))
			},
		},
		"setOrganizationRequireTwoFactor": &graphql.Field{
			Type:        s.organizationType(),
			Description: "Require two-factor authentication in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrg2FAEnforcementEvent). Turning it on is refused while the acting Owner has no second factor (WORKSPACE_2FA_ADMIN_NOT_ENROLLED).",
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"enabled":        gqlutil.ReqArg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetOrganizationRequireTwoFactor(p.Context, p.Args["organizationId"].(string), p.Args["enabled"].(bool))
			},
		},
		"setOrganizationRequireGoogleLogin": &graphql.Field{
			Type:        s.organizationType(),
			Description: "Require signing in with Google in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrgAllowedLoginMethodsEvent). Turning it on is refused while the acting Owner is not signed in with Google (WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN).",
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"enabled":        gqlutil.ReqArg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetOrganizationRequireGoogleLogin(p.Context, p.Args["organizationId"].(string), p.Args["enabled"].(bool))
			},
		},
		"renameOrganization": &graphql.Field{
			Type: s.organizationType(),
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"name":           gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.RenameOrganization(p.Context, p.Args["organizationId"].(string), p.Args["name"].(string))
			},
		},
	}
	maps.Copy(fields, s.organizationLoginMethodsMutation())
	return fields
}

type organizationArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
}

type listOrganizationsResult struct {
	Organizations []OrganizationView `json:"organizations"`
}

type createOrganizationWorkspaceArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
	Name           string `json:"name" jsonschema:"the new workspace's name"`
	Privacy        string `json:"privacy,omitempty" jsonschema:"public or invite_only (the default)"`
}

type setWorkspacePrivacyArgs struct {
	Privacy string `json:"privacy" jsonschema:"public or invite_only"`
}

// organizationWorkspaceResult is the MCP output of create_organization_workspace
// and set_workspace_privacy: WorkspaceView plus the organizationId and privacy
// fields that WorkspaceView hides from REST /v1/owners with json:"-" (w33/031).
type organizationWorkspaceResult struct {
	WorkspaceView
	OrganizationID string `json:"organizationId"`
	Privacy        string `json:"privacy"`
}

func organizationWorkspaceResultOf(w WorkspaceView) organizationWorkspaceResult {
	return organizationWorkspaceResult{
		WorkspaceView:  w,
		OrganizationID: w.OrganizationID,
		Privacy:        w.Privacy,
	}
}

// registerOrganizationMCP adds the org tools RegisterMCP registers: the same
// reads and writes GraphQL offers.
func (s *Service) registerOrganizationMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_organizations",
		Title:       "List organizations",
		Description: "List the organizations (Scale and Enterprise) the caller belongs to, with the caller's org role (OWNER, MEMBER or GUEST) and the org's workspaces: primary, privacy (public or invite_only) and whether the caller is a member. An API key belongs to none.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listOrganizationsResult, error) {
		orgs, err := s.ListOrganizations(ctx)
		if orgs == nil {
			orgs = []OrganizationView{}
		}
		return nil, listOrganizationsResult{Organizations: orgs}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_organization",
		Title:       "Get organization",
		Description: "Get one organization the caller belongs to: its plan, primary workspace, the caller's role, whether it requires two-factor authentication in all of its workspaces (requireTwoFactor), the login methods it allows (allowedLoginMethods: pwd for email and password, google; empty for any method; requireGoogleLogin is true while it is exactly google), and the workspaces the caller may see. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in organizationArgs) (*mcp.CallToolResult, OrganizationView, error) {
		o, err := s.GetOrganization(ctx, in.OrganizationID)
		return nil, o, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_organization_workspace",
		Title:       "Create organization workspace",
		Description: "Create a workspace in an organization (Owner only). It takes the org's plan with no plan fee; privacy is public or invite_only (the default). API keys cannot call this tool. Returns the workspace with its id.",
		InputSchema: mcputil.InputSchema[createOrganizationWorkspaceArgs](
			mcputil.PropEnum("privacy", core.PrivacyPublic, core.PrivacyInviteOnly),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createOrganizationWorkspaceArgs) (*mcp.CallToolResult, organizationWorkspaceResult, error) {
		// The enum refuses a blank privacy, so "" is one left out.
		var privacy *string
		if in.Privacy != "" {
			privacy = &in.Privacy
		}
		w, err := s.CreateOrganizationWorkspace(ctx, in.OrganizationID, in.Name, privacy)
		if err != nil {
			return nil, organizationWorkspaceResult{}, err
		}
		return nil, organizationWorkspaceResultOf(w), nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "set_workspace_privacy",
		Title:       "Set workspace privacy",
		Description: "Set an organization workspace's privacy to public (any org Member may join it) or invite_only (workspace admins only). Returns the updated workspace.",
		InputSchema: mcputil.InputSchema[setWorkspacePrivacyArgs](
			mcputil.PropEnum("privacy", core.PrivacyPublic, core.PrivacyInviteOnly),
		),
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setWorkspacePrivacyArgs) (*mcp.CallToolResult, organizationWorkspaceResult, error) {
		w, err := s.SetWorkspacePrivacy(ctx, core.NamedWorkspace(ctx), in.Privacy)
		if err != nil {
			return nil, organizationWorkspaceResult{}, err
		}
		return nil, organizationWorkspaceResultOf(w), nil
	})
}
