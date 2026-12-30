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
	"strings"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// The sandbox drawer's Shell (w8-routine/m991, ADR104 § SSH into a sandbox):
// Render's changelog of 2026-12-23 says "You can also open a web shell
// directly from the Render Dashboard", and its dashboard's drawer opens one
// with createSandboxShellSession(sandboxId) { url expiresAt }, gated by the
// group's permissions.accessShell. bex mints a Browser Web Shell ticket
// (ADR035) naming the sandbox, which the gateway opens through the same
// resolver and hold as `ssh <sandbox-id>@ssh.bex.co`.

// shellTicketTTL bounds a sandbox Shell ticket, as it bounds a service's:
// the browser opens the WebSocket at once.
const shellTicketTTL = 90 * time.Second

// ShellSessionView is a minted sandbox Shell ticket: Render's url and
// expiresAt, and the ticket the dashboard presents to the gateway's
// WebSocket at url, as the service and agent-session Shells do.
type ShellSessionView struct {
	Ticket    string `json:"ticket"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}

// CreateShellSession takes the export class (ADR012 §7), so an app a person
// connected over OAuth opens no shell and resumes no sandbox through it, then
// runs the gate `sandboxes exec` runs as the caller
// (authorizeExecTarget: can_create and a fresh can_view_sensitive on the
// sandbox's workspace before any read, the agent session's gate, the ended
// sandbox's refusal) and resumes a suspended sandbox within the request's
// resume wait, as a command does, then signs a ticket naming the sandbox in
// its workspace. A bex API key needs Sandbox execution, the action its shell
// is held to. A sandbox still resuming answers SANDBOX_RESUMING, which
// Render's drawer reads as "The sandbox is still resuming. Try again
// shortly.". An agent session's sandbox has no public id for a ticket to name,
// so it is refused with a conflict that points to the session's own Terminal.
// bex-api only authorizes and signs: the gateway resolves the sandbox again as
// the ticket's subject, holds it active and re-runs the gate on every
// revalidation tick.
func (s *Service) CreateShellSession(ctx context.Context, sandboxID string) (ShellSessionView, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ShellSessionView{}, err
	}
	// Judged after authorization and before the sandbox is read, so a
	// refused mint never resumes it.
	refusal := s.RequireMissingKeyGrants(ctx, sshgateway.SandboxShellKeyActions...)
	if refusal == nil && (len(s.ShellTicketSecret) == 0 || strings.TrimSpace(s.ShellWSURL) == "") {
		refusal = core.ErrShellUnavailable
	}
	ws, raw, err := s.authorizeExecTarget(ctx, "", sandboxID, refusal)
	if err != nil {
		return ShellSessionView{}, err
	}
	if session := raw.Metadata[metadataAgentSession]; session != "" {
		return ShellSessionView{}, core.NewConflictError(core.CodeAgentSessionNotAttachable,
			fmt.Sprintf("sandbox %s belongs to agent session %s; open the session's Terminal instead", canonicalID(raw), session),
			map[string]any{"id": canonicalID(raw), "agentSessionId": session})
	}
	identity, _ := core.IdentityFrom(ctx)
	if identity.Subject == "" {
		return ShellSessionView{}, core.ErrForbidden
	}
	now := s.Now()
	expires := now.Add(shellTicketTTL)
	token, err := shellticket.Mint(s.ShellTicketSecret, shellticket.Claims{
		Subject:     identity.Subject,
		SandboxID:   canonicalID(raw),
		WorkspaceID: ws,
		KeyActions:  core.KeyStreamActions(ctx, sshgateway.SandboxShellKeyActions),
		IssuedAt:    now.Unix(),
		ExpiresAt:   expires.Unix(),
	})
	if err != nil {
		return ShellSessionView{}, err
	}
	return ShellSessionView{Ticket: token, URL: s.ShellWSURL, ExpiresAt: expires.UTC().Format(time.RFC3339)}, nil
}

// Render's PermissionLevel values, as its dashboard bundle of 2026-12-24
// compares them (entry index-D8BgFBVb.js, permissions chunk): ALLOWED opens
// the Shell, and each DENY_ level shows "Shell access is limited" (or
// "Protected environment") with the message.
const (
	PermissionAllowed           = "ALLOWED"
	PermissionDenyRole          = "DENY_INSUFFICIENT_ROLE"
	PermissionDenyTier          = "DENY_INSUFFICIENT_TIER"
	PermissionDenyInternalError = "DENY_INTERNAL_ERROR"
	PermissionDenyProtected     = "DENY_PROTECTED_ENVIRONMENT"
)

// shellDeniedMessage is Render's drawer's refusal of a shell to a member who
// may not open one; a variable, so a denial's message can point at it.
var shellDeniedMessage = "You don't have permission to open a shell in this sandbox."

// ShellPermission is Render's permission result: its level, and the message
// a denial shows.
type ShellPermission struct {
	PermissionLevel string  `json:"permissionLevel"`
	Message         *string `json:"message"`
}

// deniedShell is the level and message of a caller who may not open a shell.
var deniedShell = ShellPermission{PermissionLevel: PermissionDenyRole, Message: &shellDeniedMessage}

// shellAccess is SandboxGroup.permissions.accessShell: whether the caller may
// open a shell in the group's sandboxes, the gate CreateShellSession runs
// (its export class, can_create and can_view_sensitive on the group's
// workspace, and a key's Sandbox execution). It is a probe that shapes the
// drawer, not a gate: it records no denial, leaves out the class gate's fresh
// introspection of the bearer, and reads a check that cannot answer as a denial.
// Render's DENY_PROTECTED_ENVIRONMENT is not answered: bex holds a sandbox
// shell, as its exec, to no environment protection.
func (s *Service) shellAccess(ctx context.Context, g Group) ShellPermission {
	ctx = core.WithWorkspace(ctx, g.OwnerID)
	if s.Can(ctx, core.RelCanCreate) && s.Can(ctx, core.RelCanViewSensitive) &&
		s.AuthorizeExportClass(core.WithFreshBearerValidator(ctx, nil)) == nil {
		if ok, err := s.KeyGrantAllows(ctx, sshgateway.SandboxShellKeyActions...); err == nil && ok {
			return ShellPermission{PermissionLevel: PermissionAllowed}
		}
	}
	return deniedShell
}

var permissionLevelGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "PermissionLevel",
	Values: graphql.EnumValueConfigMap{
		PermissionAllowed:           &graphql.EnumValueConfig{Value: PermissionAllowed},
		PermissionDenyRole:          &graphql.EnumValueConfig{Value: PermissionDenyRole},
		PermissionDenyTier:          &graphql.EnumValueConfig{Value: PermissionDenyTier},
		PermissionDenyInternalError: &graphql.EnumValueConfig{Value: PermissionDenyInternalError},
		PermissionDenyProtected:     &graphql.EnumValueConfig{Value: PermissionDenyProtected},
	},
})

var permissionResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PermissionResult",
	Fields: graphql.Fields{
		"permissionLevel": gqlutil.Typed(graphql.NewNonNull(permissionLevelGQLEnum), func(p ShellPermission) any { return p.PermissionLevel }),
		"message":         gqlutil.StrField(func(p ShellPermission) any { return p.Message }),
	},
})

// sandboxGroupPermissionsGQLType is SandboxGroup.permissions: Render's
// accessShell, the one the drawer reads.
var sandboxGroupPermissionsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxGroupPermissions",
	Fields: graphql.Fields{
		"accessShell": &graphql.Field{
			Type: graphql.NewNonNull(permissionResultGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				g, _ := p.Source.(Group)
				if g.shellAccess == nil {
					return deniedShell, nil
				}
				return g.shellAccess(p.Context), nil
			},
		},
	},
})

// sandboxGroupPermissionsField resolves to the group itself, whose lazy
// shellAccess the accessShell field reads.
var sandboxGroupPermissionsField = &graphql.Field{
	Type:    graphql.NewNonNull(sandboxGroupPermissionsGQLType),
	Resolve: func(p graphql.ResolveParams) (any, error) { return p.Source, nil },
}

var sandboxShellSessionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxShellSession",
	Fields: graphql.Fields{
		"url":       gqlutil.ReqStrField(func(v ShellSessionView) any { return v.URL }),
		"expiresAt": gqlutil.ReqStrField(func(v ShellSessionView) any { return v.ExpiresAt }),
		// bex's: the ticket the dashboard offers the gateway's WebSocket.
		"ticket": gqlutil.ReqStrField(func(v ShellSessionView) any { return v.Ticket }),
	},
})

func (s *Service) shellMutationFields() graphql.Fields {
	return graphql.Fields{
		"createSandboxShellSession": &graphql.Field{
			Type: graphql.NewNonNull(sandboxShellSessionGQLType),
			Args: graphql.FieldConfigArgument{"sandboxId": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.CreateShellSession(p.Context, p.Args["sandboxId"].(string))
			},
		},
	}
}
