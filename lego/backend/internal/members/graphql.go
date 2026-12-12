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
	"fmt"
	"maps"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go is the members GraphQL fragment the dashboard's Team page consumes.
// Field names follow Render's captured team-members contract
// (docs/render-artifacts/team-members.graphql): members[].role (UPPERCASE enum),
// pendingInvites{ id, email, role, expiresAt }. bex flattens Render's
// owner.team.members nesting (bex has no polymorphic `owner`) into
// workspace-scoped queries — recorded as parity shape drift (docs/ADR018-render-parity.md).

var memberGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "WorkspaceMember",
	Fields: graphql.Fields{
		"subject":          withDeprecation(gqlutil.StrField(func(m MemberView) any { return m.Subject })),
		"userId":           gqlutil.StrField(func(m MemberView) any { return m.UserID }),
		"email":            gqlutil.StrField(func(m MemberView) any { return m.Email }),
		"role":             gqlutil.StrField(func(m MemberView) any { return m.Role }),
		"createdAt":        gqlutil.StrField(func(m MemberView) any { return m.CreatedAt }),
		"mfaEnabled":       gqlutil.BoolField(func(m MemberView) any { return m.MFAEnabled }),
		"identityResolved": gqlutil.ReqBoolField(func(m MemberView) any { return m.IdentityResolved }),
		// isOwner names the workspace's creator while they are bound to it
		// (information only since w5/m372); isSelf is the caller's own row,
		// whose Remove/role controls the server refuses (w5/m101).
		"isOwner":        gqlutil.ReqBoolField(func(m MemberView) any { return m.IsOwner }),
		"isSelf":         gqlutil.ReqBoolField(func(m MemberView) any { return m.IsSelf }),
		"avatarDownload": gqlutil.AvatarDownloadField(func(m MemberView) core.AvatarOwner { return core.AccountAvatar(m.UserID) }),
	},
})

// subjectDeprecation is the reason both member types give their subject field.
const subjectDeprecation = "The raw identity subject stays on the server (ADR020); read and change members by userId. Removed in a later release."

func withDeprecation(f *graphql.Field) *graphql.Field {
	f.DeprecationReason = subjectDeprecation
	return f
}

// memberUserIDArg and memberSubjectArg are the two spellings a member
// mutation accepts: userId (usr-…) is the one to send; subject (or an own-
// id) still resolves for callers written before w9/m1016. GraphQL cannot mark
// an argument deprecated, so its description says so.
var (
	memberUserIDArg = &graphql.ArgumentConfig{Type: graphql.String,
		Description: "The member's user id, usr-…, as userId reads on the members list. Send this."}
	memberSubjectArg = &graphql.ArgumentConfig{Type: graphql.String,
		Description: "Deprecated: send userId. The member's raw subject or own- id, still resolved."}
)

// memberArg reads the member out of a mutation's GraphQL arguments.
func memberArg(args map[string]any) (string, error) {
	userID, _ := args["userId"].(string)
	subject, _ := args["subject"].(string)
	return pickMember(userID, subject)
}

// pickMember is the member a mutation names on any surface: userId, else the
// legacy subject. Neither is a bad request.
func pickMember(userID, subject string) (string, error) {
	switch {
	case userID != "":
		return userID, nil
	case subject != "":
		return subject, nil
	}
	return "", fmt.Errorf("%w: userId: required", core.ErrBadRequest)
}

// seatUsageGQLType mirrors Render's owner.usage.users {used, limit}
// (docs/render-artifacts/team-members.graphql); limit 0 = unlimited.
var seatUsageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "WorkspaceSeatUsage",
	Fields: graphql.Fields{
		"used":  gqlutil.IntField(func(u SeatUsageView) any { return u.Used }),
		"limit": gqlutil.IntField(func(u SeatUsageView) any { return u.Limit }),
	},
})

var acceptedInviteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AcceptedWorkspaceInvite",
	Fields: graphql.Fields{
		"workspaceId":          gqlutil.StrField(func(a AcceptedInviteView) any { return a.WorkspaceID }),
		"workspaceName":        gqlutil.StrField(func(a AcceptedInviteView) any { return a.WorkspaceName }),
		"role":                 gqlutil.StrField(func(a AcceptedInviteView) any { return a.Role }),
		"authorizationPending": gqlutil.BoolField(func(a AcceptedInviteView) any { return a.AuthorizationPending }),
	},
})

var invitePreviewGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "WorkspaceInvitePreview",
	Fields: graphql.Fields{
		"workspaceId":   gqlutil.StrField(func(v InvitePreview) any { return v.WorkspaceID }),
		"workspaceName": gqlutil.StrField(func(v InvitePreview) any { return v.WorkspaceName }),
		"role":          gqlutil.StrField(func(v InvitePreview) any { return v.Role }),
		"inviterEmail":  gqlutil.StrField(func(v InvitePreview) any { return v.InviterEmail }),
		"alreadyMember": gqlutil.ReqBoolField(func(v InvitePreview) any { return v.AlreadyMember }),
	},
})

var inviteGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "WorkspaceInvite",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(i InviteView) any { return i.ID }),
		"email":     gqlutil.StrField(func(i InviteView) any { return i.Email }),
		"role":      gqlutil.StrField(func(i InviteView) any { return i.Role }),
		"expiresAt": gqlutil.StrField(func(i InviteView) any { return i.ExpiresAt }),
		"createdAt": gqlutil.StrField(func(i InviteView) any { return i.CreatedAt }),
	},
})

// capabilityGrantGQLType is one relation's tri-state evaluation (ADR087,
// w6/m136): action is the FGA relation (the bounded vocabulary the pins in
// api/roleladder_test.go guard), outcome/reason are core's bounded decision
// strings. reason is null when allowed; clients fail closed on anything
// unrecognized.
var capabilityGrantGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CapabilityGrant",
	Fields: graphql.Fields{
		"action":  gqlutil.ReqStrField(func(g CapabilityGrant) any { return g.Action }),
		"outcome": gqlutil.ReqStrField(func(g CapabilityGrant) any { return g.Outcome }),
		"reason":  gqlutil.OptionalStrField(func(g CapabilityGrant) any { return g.Reason }),
	},
})

// viewerCapabilitiesGQLType is the caller's effective authorization in one
// workspace — what the dashboard reads to disable controls the server would
// refuse (w9/m84). role is UPPERCASE (or "" when unresolved); every can* is the
// authoritative Can-probe of the matching relation. grants is the same probe
// set in tri-state form: a false boolean cannot say whether the caller was
// refused or the check was unanswerable; the matching grant can (ADR087).
var viewerCapabilitiesGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "ViewerCapabilities",
	Fields: graphql.Fields{
		"role":             gqlutil.StrField(func(c Capabilities) any { return c.Role }),
		"canView":          gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanView }),
		"canViewLogs":      gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanViewLogs }),
		"canOperate":       gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanOperate }),
		"canCreate":        gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanCreate }),
		"canViewSensitive": gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanViewSensitive }),
		"canManageKeys":    gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanManageKeys }),
		"canManage":        gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanManage }),
		"canManageBilling": gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanManageBilling }),
		"canViewBilling":   gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanViewBilling }),
		"canViewActivity":  gqlutil.ReqBoolField(func(c Capabilities) any { return c.CanViewActivity }),
		"grants": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(capabilityGrantGQLType))),
			func(c Capabilities) any { return c.Grants }),
		"fresh": gqlutil.ReqBoolField(func(c Capabilities) any { return c.Fresh }),
	},
})

func workspaceIDArg() graphql.FieldConfigArgument {
	return graphql.FieldConfigArgument{
		"workspaceId": gqlutil.ReqArg(graphql.String),
	}
}

// GraphQLQuery contributes the members + pending-invites reads to the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	fields := s.organizationGraphQLQuery()
	maps.Copy(fields, s.workspaceGraphQLQuery())
	return fields
}

func (s *Service) workspaceGraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"workspaceInvitePreview": &graphql.Field{
			Type: invitePreviewGQLType,
			Args: graphql.FieldConfigArgument{"token": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.PreviewInvite(p.Context, p.Args["token"].(string))
			},
		},
		"workspaceMembers": &graphql.Field{
			Type: graphql.NewList(memberGQLType),
			Args: workspaceIDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.List(p.Context, p.Args["workspaceId"].(string))
			},
		},
		"workspaceInvites": &graphql.Field{
			Type: graphql.NewList(inviteGQLType),
			Args: workspaceIDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListInvites(p.Context, p.Args["workspaceId"].(string))
			},
		},
		"workspaceSeatUsage": &graphql.Field{
			Type: seatUsageGQLType,
			Args: workspaceIDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SeatUsage(p.Context, p.Args["workspaceId"].(string))
			},
		},
		// viewerCapabilities is the caller's own effective permissions in a
		// workspace — ownerId optional (absent => the caller's default), the
		// dashboard passes its active workspace. Distinct from workspaceMembers:
		// that lists everyone; this answers "what can *I* do here". fresh=true
		// bypasses the positive-check cache for recovery after an access
		// change (ADR087) — see the Capabilities verb doc for what that does
		// and does not promise.
		"viewerCapabilities": &graphql.Field{
			Type: viewerCapabilitiesGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"fresh":   gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Capabilities(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Bool(p.Args, "fresh"))
			},
		},
	}
}

// GraphQLMutation contributes the invite / role-change / remove mutations.
func (s *Service) GraphQLMutation() graphql.Fields {
	fields := s.organizationGraphQLMutation()
	maps.Copy(fields, s.workspaceGraphQLMutation())
	return fields
}

func (s *Service) workspaceGraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"inviteWorkspaceMember": &graphql.Field{
			Type: inviteGQLType,
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"email":       gqlutil.ReqArg(graphql.String),
				"role":        gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Invite(p.Context, p.Args["workspaceId"].(string), p.Args["email"].(string), p.Args["role"].(string))
			},
		},
		// leaveWorkspace acts on the caller only — it takes no subject argument
		// by design (w5/m102), so it cannot be turned into a member removal.
		"leaveWorkspace": &graphql.Field{
			Type: graphql.Boolean,
			Args: workspaceIDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.LeaveWorkspace(p.Context, p.Args["workspaceId"].(string)); err != nil {
					return nil, err
				}
				return true, nil
			},
		},
		"changeWorkspaceMemberRole": &graphql.Field{
			Type: memberGQLType,
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"userId":      memberUserIDArg,
				"subject":     memberSubjectArg,
				"role":        gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				member, err := memberArg(p.Args)
				if err != nil {
					return nil, err
				}
				return s.ChangeRole(p.Context, p.Args["workspaceId"].(string), member, p.Args["role"].(string))
			},
		},
		"removeWorkspaceMember": &graphql.Field{
			// Echoes the removed subject on success (Render's delete mutations return
			// the affected id); a boolean would lose it.
			Type: graphql.String,
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"userId":      memberUserIDArg,
				"subject":     memberSubjectArg,
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				member, err := memberArg(p.Args)
				if err != nil {
					return nil, err
				}
				if err := s.Remove(p.Context, p.Args["workspaceId"].(string), member); err != nil {
					return nil, err
				}
				return member, nil
			},
		},
		"revokeWorkspaceInvite": &graphql.Field{
			Type: graphql.String,
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"inviteId":    gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				inviteID := p.Args["inviteId"].(string)
				if err := s.RevokeInvite(p.Context, p.Args["workspaceId"].(string), inviteID); err != nil {
					return nil, err
				}
				return inviteID, nil
			},
		},
		"resendWorkspaceInvite": &graphql.Field{
			Type: inviteGQLType,
			Args: graphql.FieldConfigArgument{
				"workspaceId": gqlutil.ReqArg(graphql.String),
				"inviteId":    gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ResendInvite(p.Context, p.Args["workspaceId"].(string), p.Args["inviteId"].(string))
			},
		},
		"acceptWorkspaceInvite": &graphql.Field{
			Type: acceptedInviteGQLType,
			Args: graphql.FieldConfigArgument{
				"token": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AcceptInvite(p.Context, p.Args["token"].(string))
			},
		},
	}
}
