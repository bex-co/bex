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

package members

import (
	"context"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// organizations_api.go is the org membership fragment of the members GraphQL
// schema and MCP registry (w7/m464, ADR115 D8): the same verbs, fields and
// codes on both.

var organizationMemberGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationMember",
	Fields: graphql.Fields{
		"userId":     gqlutil.ReqStrField(func(m OrganizationMemberView) any { return m.UserID }),
		"email":      gqlutil.StrField(func(m OrganizationMemberView) any { return m.Email }),
		"role":       gqlutil.ReqStrField(func(m OrganizationMemberView) any { return m.Role }),
		"createdAt":  gqlutil.StrField(func(m OrganizationMemberView) any { return m.CreatedAt }),
		"workspaces": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))), func(m OrganizationMemberView) any { return m.Workspaces }),
		"isSelf":     gqlutil.ReqBoolField(func(m OrganizationMemberView) any { return m.IsSelf }),
		// The person's role in each of those workspaces (w1/m657), for
		// View details.
		"workspaceRoles": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(organizationMemberWorkspaceGQLType))),
			func(m OrganizationMemberView) any { return m.WorkspaceRoles }),
		"avatarDownload": gqlutil.AvatarDownloadField(func(m OrganizationMemberView) core.AvatarOwner { return core.AccountAvatar(m.UserID) }),
	},
})

var organizationMemberWorkspaceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationMemberWorkspace",
	Fields: graphql.Fields{
		"workspaceId": gqlutil.ReqStrField(func(w OrganizationMemberWorkspaceView) any { return w.WorkspaceID }),
		"role":        gqlutil.ReqStrField(func(w OrganizationMemberWorkspaceView) any { return w.Role }),
	},
})

var loginMethodStatusGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "LoginMethodStatus",
	Fields: graphql.Fields{
		"method":   gqlutil.ReqStrField(func(m LoginMethodStatus) any { return m.Method }),
		"signedIn": gqlutil.ReqBoolField(func(m LoginMethodStatus) any { return m.SignedIn }),
	},
})

var orgUserAuthStatusGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrgUserAuthStatus",
	Fields: graphql.Fields{
		"loginMethodStatuses": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(loginMethodStatusGQLType))),
			func(v OrgUserAuthStatusView) any { return v.LoginMethodStatuses }),
		"is2FAEnabled": gqlutil.ReqBoolField(func(v OrgUserAuthStatusView) any { return v.Is2FAEnabled }),
	},
})

var organizationInviteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationInvite",
	Fields: graphql.Fields{
		"id":        gqlutil.ReqStrField(func(i OrganizationInviteView) any { return i.ID }),
		"email":     gqlutil.ReqStrField(func(i OrganizationInviteView) any { return i.Email }),
		"role":      gqlutil.ReqStrField(func(i OrganizationInviteView) any { return i.Role }),
		"expiresAt": gqlutil.StrField(func(i OrganizationInviteView) any { return i.ExpiresAt }),
		"createdAt": gqlutil.StrField(func(i OrganizationInviteView) any { return i.CreatedAt }),
	},
})

var organizationInvitePreviewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationInvitePreview",
	Fields: graphql.Fields{
		"inviteId":         gqlutil.ReqStrField(func(v OrganizationInvitePreview) any { return v.InviteID }),
		"organizationId":   gqlutil.ReqStrField(func(v OrganizationInvitePreview) any { return v.OrganizationID }),
		"organizationName": gqlutil.ReqStrField(func(v OrganizationInvitePreview) any { return v.OrganizationName }),
		"role":             gqlutil.ReqStrField(func(v OrganizationInvitePreview) any { return v.Role }),
		"inviterEmail":     gqlutil.StrField(func(v OrganizationInvitePreview) any { return v.InviterEmail }),
		"inviterName":      gqlutil.OptionalStrField(func(v OrganizationInvitePreview) any { return v.InviterName }),
		"alreadyMember":    gqlutil.ReqBoolField(func(v OrganizationInvitePreview) any { return v.AlreadyMember }),
	},
})

// receivedOrganizationInviteGQLType is a pending org invite addressed to the
// caller (w10/m1104): Render's user.orgInvites entry.
var receivedOrganizationInviteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ReceivedOrganizationInvite",
	Fields: graphql.Fields{
		"id":               gqlutil.ReqStrField(func(i ReceivedOrganizationInviteView) any { return i.ID }),
		"organizationId":   gqlutil.ReqStrField(func(i ReceivedOrganizationInviteView) any { return i.OrganizationID }),
		"organizationName": gqlutil.ReqStrField(func(i ReceivedOrganizationInviteView) any { return i.OrganizationName }),
		"role":             gqlutil.ReqStrField(func(i ReceivedOrganizationInviteView) any { return i.Role }),
		"inviterEmail":     gqlutil.StrField(func(i ReceivedOrganizationInviteView) any { return i.InviterEmail }),
		"inviterName":      gqlutil.OptionalStrField(func(i ReceivedOrganizationInviteView) any { return i.InviterName }),
		"expiresAt":        gqlutil.StrField(func(i ReceivedOrganizationInviteView) any { return i.ExpiresAt }),
		"createdAt":        gqlutil.StrField(func(i ReceivedOrganizationInviteView) any { return i.CreatedAt }),
	},
})

var acceptedOrganizationInviteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AcceptedOrganizationInvite",
	Fields: graphql.Fields{
		"organizationId":   gqlutil.ReqStrField(func(a AcceptedOrganizationInviteView) any { return a.OrganizationID }),
		"organizationName": gqlutil.StrField(func(a AcceptedOrganizationInviteView) any { return a.OrganizationName }),
		"role":             gqlutil.ReqStrField(func(a AcceptedOrganizationInviteView) any { return a.Role }),
		"joined":           gqlutil.ReqBoolField(func(a AcceptedOrganizationInviteView) any { return a.Joined }),
	},
})

// organizationInviteResultGQLType answers inviteOrganizationMembers: Render's
// inviteUsersToOrg {success, errors}, plus the invites made (w10/m1105).
var organizationInviteResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OrganizationInviteResult",
	Fields: graphql.Fields{
		"success": gqlutil.Typed(reqList(graphql.String), func(v OrganizationInviteBatchView) any { return v.Success }),
		"invites": gqlutil.Typed(reqList(organizationInviteGQLType), func(v OrganizationInviteBatchView) any { return v.Invites }),
		"errors":  gqlutil.Typed(reqList(inviteEmailErrorGQLType), func(v OrganizationInviteBatchView) any { return v.Errors }),
	},
})

var joinedWorkspaceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "JoinedWorkspace",
	Fields: graphql.Fields{
		"workspaceId": gqlutil.ReqStrField(func(j JoinedWorkspaceView) any { return j.WorkspaceID }),
		"role":        gqlutil.ReqStrField(func(j JoinedWorkspaceView) any { return j.Role }),
		"joined":      gqlutil.ReqBoolField(func(j JoinedWorkspaceView) any { return j.Joined }),
	},
})

func (s *Service) organizationGraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"organizationMembers": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(organizationMemberGQLType))),
			Args: gqlutil.KeyArg("organizationId"),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListOrganizationMembers(p.Context, p.Args["organizationId"].(string))
			},
		},
		"organizationInvites": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(organizationInviteGQLType))),
			Args: gqlutil.KeyArg("organizationId"),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListOrganizationInvites(p.Context, p.Args["organizationId"].(string))
			},
		},
		// Render's orgUserAuthStatus (w1/m657): an org member's login
		// methods and second factor, for the org's Owners.
		"orgUserAuthStatus": &graphql.Field{
			Type:        graphql.NewNonNull(orgUserAuthStatusGQLType),
			Description: "An organization member's login methods (pwd, google, github), whether they have signed in with each, and whether they have two-factor authentication (Org Owners). userID is the member's userId, usr-….",
			Args: graphql.FieldConfigArgument{
				"userID": gqlutil.ReqArg(graphql.String),
				"orgID":  gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.OrgUserAuthStatus(p.Context, p.Args["userID"].(string), p.Args["orgID"].(string))
			},
		},
		// viewerOrganizationInvites is the caller's own pending org invites
		// (w10/m1104): Render's user.orgInvites.
		"viewerOrganizationInvites": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(receivedOrganizationInviteGQLType))),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListReceivedOrganizationInvites(p.Context)
			},
		},
		"organizationInvitePreview": &graphql.Field{
			Type: organizationInvitePreviewGQLType,
			Args: graphql.FieldConfigArgument{"token": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.PreviewOrganizationInvite(p.Context, p.Args["token"].(string))
			},
		},
	}
}

func (s *Service) organizationGraphQLMutation() graphql.Fields {
	ok := func(err error) (any, error) {
		if err != nil {
			return false, err
		}
		return true, nil
	}
	return graphql.Fields{
		"inviteOrganizationMember": &graphql.Field{
			Type: organizationInviteGQLType,
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"email":          gqlutil.ReqArg(graphql.String),
				"role":           gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.InviteToOrganization(p.Context, p.Args["organizationId"].(string), p.Args["email"].(string), gqlutil.Str(p.Args, "role"))
			},
		},
		// inviteOrganizationMembers invites several emails at once and
		// answers per address, as Render's inviteUsersToOrg does (w10/m1105).
		"inviteOrganizationMembers": &graphql.Field{
			Type: graphql.NewNonNull(organizationInviteResultGQLType),
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"emails":         gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"role":           gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.InviteManyToOrganization(p.Context, p.Args["organizationId"].(string), gqlutil.StringList(p.Args["emails"]), gqlutil.Str(p.Args, "role"))
			},
		},
		"revokeOrganizationInvite": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"inviteId":       gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return ok(s.RevokeOrganizationInvite(p.Context, p.Args["organizationId"].(string), p.Args["inviteId"].(string)))
			},
		},
		"acceptOrganizationInvite": &graphql.Field{
			Type: acceptedOrganizationInviteGQLType,
			Args: graphql.FieldConfigArgument{
				"token":    gqlutil.Arg(graphql.String),
				"inviteId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AcceptOrganizationInvite(p.Context, InviteRef{Token: gqlutil.Str(p.Args, "token"), ID: gqlutil.Str(p.Args, "inviteId")})
			},
		},
		"changeOrganizationMemberRole": &graphql.Field{
			Type: organizationMemberGQLType,
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"userId":         memberUserIDArg,
				"role":           gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				member, err := memberArg(p.Args)
				if err != nil {
					// Authorize before judging userId's presence, as the
					// workspace mutations do.
					if authErr := s.authorizeChangeOrganizationRole(p.Context, p.Args["organizationId"].(string), ""); authErr != nil {
						return nil, authErr
					}
					return nil, err
				}
				return s.ChangeOrganizationRole(p.Context, p.Args["organizationId"].(string), member, p.Args["role"].(string))
			},
		},
		"removeOrganizationMember": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"userId":         memberUserIDArg,
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				member, err := memberArg(p.Args)
				if err != nil {
					if authErr := s.authorizeRemoveFromOrganization(p.Context, p.Args["organizationId"].(string), ""); authErr != nil {
						return nil, authErr
					}
					return nil, err
				}
				return ok(s.RemoveFromOrganization(p.Context, p.Args["organizationId"].(string), member))
			},
		},
		"joinWorkspace": &graphql.Field{
			Type: joinedWorkspaceGQLType,
			Args: graphql.FieldConfigArgument{"workspaceId": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.JoinWorkspace(p.Context, p.Args["workspaceId"].(string))
			},
		},
		"joinWorkspaceAsAdmin": &graphql.Field{
			Type: joinedWorkspaceGQLType,
			Args: graphql.FieldConfigArgument{"workspaceId": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.JoinWorkspaceAsAdmin(p.Context, p.Args["workspaceId"].(string))
			},
		},
	}
}

type orgArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
}

type orgMembersResult struct {
	Members []OrganizationMemberView `json:"members"`
}

type orgInvitesResult struct {
	Invites []OrganizationInviteView `json:"invites"`
}

type receivedOrgInvitesResult struct {
	Invites []ReceivedOrganizationInviteView `json:"invites"`
}

type orgInviteArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
	Email          string `json:"email" jsonschema:"the invitee's email address"`
	Role           string `json:"role,omitempty" jsonschema:"optional: an invite makes a MEMBER, the only role accepted"`
}

type orgInviteManyArgs struct {
	OrganizationID string   `json:"organizationId" jsonschema:"the organization id, org-…"`
	Emails         []string `json:"emails" jsonschema:"the invitees' email addresses, at most 100"`
	Role           string   `json:"role,omitempty" jsonschema:"optional: an invite makes a MEMBER, the only role accepted"`
}

type orgInviteRefArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
	InviteID       string `json:"inviteId" jsonschema:"the pending invite id, inv-…"`
}

type orgRoleArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
	UserID         string `json:"userId,omitempty" jsonschema:"the person's user id, usr-…, as list_organization_members returns it"`
	Role           string `json:"role" jsonschema:"the org role: OWNER, MEMBER or GUEST"`
}

type orgMemberArgs struct {
	OrganizationID string `json:"organizationId" jsonschema:"the organization id, org-…"`
	UserID         string `json:"userId,omitempty" jsonschema:"the person's user id, usr-…, as list_organization_members returns it"`
}

type joinArgs struct {
	WorkspaceID string `json:"workspaceId" jsonschema:"the organization workspace's id, tea-…"`
}

func (s *Service) registerOrganizationMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_organization_members",
		Title:       "List organization members",
		Description: "List an organization's people with their org role (OWNER, MEMBER or GUEST) and the org workspaces each belongs to. Owners and Members only. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgArgs) (*mcp.CallToolResult, orgMembersResult, error) {
		ms, err := s.ListOrganizationMembers(ctx, in.OrganizationID)
		return nil, orgMembersResult{Members: ms}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_organization_invites",
		Title:       "List organization invites",
		Description: "List an organization's invites not yet accepted, with each one's expiresAt: an invite past it has lapsed (Owner only). API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgArgs) (*mcp.CallToolResult, orgInvitesResult, error) {
		invs, err := s.ListOrganizationInvites(ctx, in.OrganizationID)
		return nil, orgInvitesResult{Invites: invs}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "invite_organization_member",
		Title:       "Invite organization member",
		Description: "Invite someone to an organization by email (Owner only); they join as a MEMBER when they accept it signed in with that email, and an Owner makes them an OWNER afterwards with change_organization_member_role, as on Render. API keys cannot call this tool. Returns the invite with its id and expiresAt.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgInviteArgs) (*mcp.CallToolResult, OrganizationInviteView, error) {
		inv, err := s.InviteToOrganization(ctx, in.OrganizationID, in.Email, in.Role)
		return nil, inv, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "invite_organization_members",
		Title:       "Invite organization members",
		Description: "Invite several people to an organization by email at once, as MEMBERs (Owner only). Answers the addresses invited (success, invites) and each one that was not with its code (errors): INVALID_EMAIL, ORGANIZATION_ALREADY_MEMBER or INVITE_ALREADY_PENDING. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgInviteManyArgs) (*mcp.CallToolResult, OrganizationInviteBatchView, error) {
		res, err := s.InviteManyToOrganization(ctx, in.OrganizationID, in.Emails, in.Role)
		return nil, res, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "preview_organization_invite",
		Title:       "Preview organization invite",
		Description: "Review an organization invitation's organization, role, inviter and your membership without accepting it. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in acceptInviteArgs) (*mcp.CallToolResult, OrganizationInvitePreview, error) {
		preview, err := s.PreviewOrganizationInvite(ctx, in.Token)
		return nil, preview, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_viewer_organization_invites",
		Title:       "List your organization invites",
		Description: "List the pending organization invites sent to your email: each invite's id, organization, role, inviter and expiry. Accept one with accept_organization_invite and its inviteId. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, receivedOrgInvitesResult, error) {
		invs, err := s.ListReceivedOrganizationInvites(ctx)
		return nil, receivedOrgInvitesResult{Invites: invs}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "accept_organization_invite",
		Title:       "Accept organization invite",
		Description: "Join the organization an invite names, at its role, by the emailed token or by its inviteId. Only the invited email may accept: another account is refused INVITE_EMAIL_MISMATCH by token and INVITE_INVALID by inviteId. API keys cannot call this tool. Returns the organization and your role; joined is false when you already belonged to it.",
		Annotations: mcputil.NonDestructiveAnnotations(false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in acceptInviteRefArgs) (*mcp.CallToolResult, AcceptedOrganizationInviteView, error) {
		acc, err := s.AcceptOrganizationInvite(ctx, InviteRef{Token: in.Token, ID: in.InviteID})
		return nil, acc, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "revoke_organization_invite",
		Title:       "Revoke organization invite",
		Description: "Revoke a pending organization invite (Owner only). API keys cannot call this tool. Returns {ok: true}.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgInviteRefArgs) (*mcp.CallToolResult, okResult, error) {
		err := s.RevokeOrganizationInvite(ctx, in.OrganizationID, in.InviteID)
		return nil, okResult{OK: err == nil}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "change_organization_member_role",
		Title:       "Change organization member role",
		Description: "Change a person's org role to OWNER, MEMBER or GUEST (Owner only). The last Owner cannot be demoted, and a Guest belongs to at most one org workspace. API keys cannot call this tool. Returns the updated person.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgRoleArgs) (*mcp.CallToolResult, OrganizationMemberView, error) {
		member, err := pickMember(in.UserID)
		if err != nil {
			if authErr := s.authorizeChangeOrganizationRole(ctx, in.OrganizationID, ""); authErr != nil {
				return nil, OrganizationMemberView{}, authErr
			}
			return nil, OrganizationMemberView{}, err
		}
		m, err := s.ChangeOrganizationRole(ctx, in.OrganizationID, member, in.Role)
		return nil, m, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "remove_organization_member",
		Title:       "Remove organization member",
		Description: "Remove a person from an organization and from every one of its workspaces (Owner only). API keys cannot call this tool. Returns {ok: true}.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in orgMemberArgs) (*mcp.CallToolResult, okResult, error) {
		member, err := pickMember(in.UserID)
		if err != nil {
			if authErr := s.authorizeRemoveFromOrganization(ctx, in.OrganizationID, ""); authErr != nil {
				return nil, okResult{}, authErr
			}
			return nil, okResult{}, err
		}
		err = s.RemoveFromOrganization(ctx, in.OrganizationID, member)
		return nil, okResult{OK: err == nil}, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "join_workspace",
		Title:       "Join workspace",
		Description: "Join a Public workspace of your organization as a Developer. API keys cannot call this tool. Returns your role there; joined is false when you were already a member, and your role is then unchanged.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in joinArgs) (*mcp.CallToolResult, JoinedWorkspaceView, error) {
		j, err := s.JoinWorkspace(ctx, in.WorkspaceID)
		return nil, j, err
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "join_workspace_as_admin",
		Title:       "Join workspace as admin",
		Description: "As an Owner of its organization, join any of the org's workspaces as admin. API keys cannot call this tool. Returns your role there; joined is false when you were already its admin.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in joinArgs) (*mcp.CallToolResult, JoinedWorkspaceView, error) {
		j, err := s.JoinWorkspaceAsAdmin(ctx, in.WorkspaceID)
		return nil, j, err
	})
}
