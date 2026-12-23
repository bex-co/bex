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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the members MCP fragment (bex extension over Render's MCP, which
// manages members outside its tools). An agent can seat and manage teammates the
// same way a human does — the AI-native pillar applied to team management.

type listMembersResult struct {
	Members []MemberView `json:"members"`
}

type inviteMemberArgs struct {
	Email string `json:"email" jsonschema:"the invitee's email address"`
	Role  string `json:"role" jsonschema:"the role: VIEWER, CONTRIBUTOR, DEVELOPER, ADMIN, or BILLING"`
}

type inviteMembersArgs struct {
	Emails []string `json:"emails" jsonschema:"the invitees' email addresses, at most 100"`
	Role   string   `json:"role" jsonschema:"the role for all of them: VIEWER, CONTRIBUTOR, DEVELOPER, ADMIN, or BILLING"`
}

type changeRoleArgs struct {
	UserID string `json:"userId,omitempty" jsonschema:"the member's user id, usr-…, as list_workspace_members returns it"`
	Role   string `json:"role" jsonschema:"the new role: VIEWER, CONTRIBUTOR, DEVELOPER, ADMIN, or BILLING"`
}

type removeMemberArgs struct {
	UserID string `json:"userId,omitempty" jsonschema:"the member's user id, usr-…, as list_workspace_members returns it"`
}

type listInvitesResult struct {
	Invites []InviteView `json:"invites"`
}

type revokeInviteArgs struct {
	InviteID string `json:"inviteId" jsonschema:"the pending invite id, inv-…"`
}

type acceptInviteArgs struct {
	Token string `json:"token" jsonschema:"the invite token from the invitation email's accept link"`
}

// acceptInviteRefArgs names the invite an accept tool redeems: the emailed
// token, or the id one of the viewer's invite lists returned (w10/m1104).
type acceptInviteRefArgs struct {
	Token    string `json:"token,omitempty" jsonschema:"the invite token from the invitation email's accept link; give it or inviteId"`
	InviteID string `json:"inviteId,omitempty" jsonschema:"the invite id, inv-…, as the viewer's invite list returns it; give it or token"`
}

type receivedInvitesResult struct {
	Invites []ReceivedInviteView `json:"invites"`
}

type viewerCapabilitiesArgs struct {
	Fresh bool `json:"fresh,omitempty" jsonschema:"bypass the short positive-decision cache for an authoritative re-check after an access change"`
}

type okResult struct {
	OK bool `json:"ok"`
}

// RegisterMCP adds the membership tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	s.registerOrganizationMCP(srv)
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "preview_workspace_invite",
		Title:       "Preview workspace invite",
		Description: "Review an invitation's workspace, role, inviter and your membership without accepting it. API keys cannot call this tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in acceptInviteArgs) (*mcp.CallToolResult, InvitePreview, error) {
		preview, err := s.PreviewInvite(ctx, in.Token)
		return nil, preview, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_workspace_members",
		Title:       "List workspace members",
		Description: "List a workspace's members, their roles, opaque userId (usr-…), and email (when the identity provider is configured). bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listMembersResult, error) {
		ms, err := s.List(ctx, core.NamedWorkspace(ctx))
		return nil, listMembersResult{Members: ms}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "invite_workspace_member",
		Title:       "Invite workspace member",
		Description: "Invite a teammate to a workspace by email at a role; they join when they accept it signed in with that email. Refused while the workspace needs payment info, as Render refuses it: a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED). API keys cannot call this tool. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in inviteMemberArgs) (*mcp.CallToolResult, InviteView, error) {
		inv, err := s.Invite(ctx, core.NamedWorkspace(ctx), in.Email, in.Role)
		return nil, inv, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "invite_workspace_members",
		Title:       "Invite workspace members",
		Description: "Invite several teammates to a workspace by email at once, at one role. Answers the addresses invited (success, invites) and each one that was not with its code (errors): INVALID_EMAIL, MEMBER_ALREADY_EXISTS, INVITE_ALREADY_PENDING, or an organization's Billing or Guest rule. A request the plan's seats cannot take whole invites nobody (PLAN_LIMIT), and so does one while the workspace needs payment info, as on Render: a paid plan with no payment method (PAYMENT_REQUIRED) or billing enforcement (BILLING_ENFORCED). API keys cannot call this tool. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in inviteMembersArgs) (*mcp.CallToolResult, InviteBatchView, error) {
		res, err := s.InviteMany(ctx, core.NamedWorkspace(ctx), in.Emails, in.Role)
		return nil, res, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "change_workspace_member_role",
		Title:       "Change workspace member role",
		Description: "Change a member's role in a workspace, your own included; the last admin's step down is refused (LAST_ADMIN). bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in changeRoleArgs) (*mcp.CallToolResult, MemberView, error) {
		member, err := pickMember(in.UserID)
		if err != nil {
			// Authorize before judging userId's presence, as GraphQL does.
			if authErr := s.authorizeChangeRole(ctx, core.NamedWorkspace(ctx), ""); authErr != nil {
				return nil, MemberView{}, authErr
			}
			return nil, MemberView{}, err
		}
		m, err := s.ChangeRole(ctx, core.NamedWorkspace(ctx), member, in.Role)
		return nil, m, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "remove_workspace_member",
		Title:       "Remove workspace member",
		Description: "Remove a member from a workspace; their access is revoked. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in removeMemberArgs) (*mcp.CallToolResult, okResult, error) {
		member, err := pickMember(in.UserID)
		if err != nil {
			if authErr := s.authorizeRemove(ctx, core.NamedWorkspace(ctx), ""); authErr != nil {
				return nil, okResult{}, authErr
			}
			return nil, okResult{}, err
		}
		err = s.Remove(ctx, core.NamedWorkspace(ctx), member)
		return nil, okResult{OK: err == nil}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "leave_workspace",
		Title: "Leave workspace",
		Description: "Leave a workspace yourself, giving up your own membership and access. " +
			"Acts ONLY on the calling identity — it cannot remove anyone else; use remove_workspace_member for that. " +
			"Refused for the last remaining admin. API keys cannot call this tool. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, okResult, error) {
		err := s.LeaveWorkspace(ctx, core.NamedWorkspace(ctx))
		return nil, okResult{OK: err == nil}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_workspace_invites",
		Title:       "List workspace invites",
		Description: "List a workspace's member invites not yet accepted, with each one's expiresAt: an invite past it has lapsed, and resend_workspace_invite renews it. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listInvitesResult, error) {
		invs, err := s.ListInvites(ctx, core.NamedWorkspace(ctx))
		return nil, listInvitesResult{Invites: invs}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "revoke_workspace_invite",
		Title:       "Revoke workspace invite",
		Description: "Revoke a pending workspace invite before it's accepted. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in revokeInviteArgs) (*mcp.CallToolResult, okResult, error) {
		err := s.RevokeInvite(ctx, core.NamedWorkspace(ctx), in.InviteID)
		return nil, okResult{OK: err == nil}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_workspace_seat_usage",
		Title:       "Get workspace seat usage",
		Description: "A workspace's member-seat usage: used counts accepted members plus outstanding invites; limit 0 means unlimited (paid plans); assignableRoles lists the roles the workspace's plan lets an invite or a role change give (Pro: DEVELOPER, ADMIN). bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, SeatUsageView, error) {
		u, err := s.SeatUsage(ctx, core.NamedWorkspace(ctx))
		return nil, u, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "resend_workspace_invite",
		Title:       "Resend workspace invite",
		Description: "Re-send a pending workspace invite's email and refresh its expiry; the invite id is unchanged but the emailed link is freshly minted and supersedes the original. API keys cannot call this tool. bex extension over Render's MCP.",
		Annotations: mcputil.NonDestructiveAnnotations(false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in revokeInviteArgs) (*mcp.CallToolResult, InviteView, error) {
		inv, err := s.ResendInvite(ctx, core.NamedWorkspace(ctx), in.InviteID)
		return nil, inv, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_viewer_capabilities",
		Title:       "Get your permissions",
		Description: "The caller's own effective permissions in the active workspace: role plus canView/canOperate/canCreate/canViewSensitive/canManage/canManageBilling/canViewBilling/canViewActivity booleans and per-relation tri-state grants (allowed/denied/unavailable + reason). Answers \"what can I do here\" before attempting a verb. Set fresh=true to bypass the short positive-decision cache after an access change. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in viewerCapabilitiesArgs) (*mcp.CallToolResult, Capabilities, error) {
		caps, err := s.Capabilities(ctx, core.NamedWorkspace(ctx), in.Fresh)
		return nil, caps, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_viewer_workspace_invites",
		Title:       "List your workspace invites",
		Description: "List the pending workspace invites sent to your email: each invite's id, workspace, role, inviter and expiry. Accept one with accept_workspace_invite and its inviteId. API keys cannot call this tool. bex extension over Render's MCP.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, receivedInvitesResult, error) {
		invs, err := s.ListReceivedInvites(ctx)
		return nil, receivedInvitesResult{Invites: invs}, err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "accept_workspace_invite",
		Title:       "Accept workspace invite",
		Description: "Join the workspace an invite names, at its role, by the emailed token or by its inviteId. Only the invited email may accept: another account is refused INVITE_EMAIL_MISMATCH. API keys cannot call this tool. bex extension over Render's MCP.",
		Annotations: mcputil.NonDestructiveAnnotations(false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in acceptInviteRefArgs) (*mcp.CallToolResult, AcceptedInviteView, error) {
		acc, err := s.AcceptInvite(ctx, InviteRef{Token: in.Token, ID: in.InviteID})
		return nil, acc, err
	})
}
