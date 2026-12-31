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

// Package members is the workspace team-membership feature (w4/m12): invite a
// teammate by email, list and change roles, remove members — Render's workspace
// Members settings. It is the one place three things move together for a
// membership change: the `tenant_members` row (the source of truth), the
// workspace:<id> OpenFGA tuple (what the auth gate enforces), and — for an
// invite — a pending `tenant_invites` row plus its email. Every verb targets an
// EXPLICIT workspace id (like the workspaces lifecycle verbs) and gates on that
// workspace, not the caller's own: managing members is an admin acting ON a
// workspace it administers. The rest/graphql/mcp files are thin fragments over
// this Service; Render's role enum is UPPERCASE on the wire, lowercase as the
// FGA relation / stored role (docs/ADR012-auth.md), converted at the view boundary.
package members

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Roles is Render's workspace role ladder — the five FGA relations a member may
// hold (docs/ADR012-auth.md, deploy/gitops/authz/model.fga). Stored lowercase in
// tenant_members.role and written as the OpenFGA relation verbatim; surfaced
// UPPERCASE on the wire (Render's enum).
var Roles = []string{"viewer", "contributor", "developer", "admin", "billing"}

// DefaultInviteTTL is how long an invite stays redeemable — Render's 7 days
// (docs/render-artifacts/team-members.graphql: "pendingInvites expire in 7 days").
const DefaultInviteTTL = 7 * 24 * time.Hour

// ErrMembersUnavailable is returned when the control-plane store isn't wired
// (bex-api without BEX_CP_DB_URI); adapters surface it as 503.
var ErrMembersUnavailable = core.Unavailable("workspace members store not configured")

// Stable GraphQL extensions.code values for direct invite redemption. Mobile
// uses these to clear terminal bearer capabilities while retaining only
// retryable transport failures; human error strings are not an API.
const (
	InviteErrorInvalid         = "INVITE_INVALID"
	InviteErrorExpired         = "INVITE_EXPIRED"
	InviteErrorAlreadyAccepted = "INVITE_ALREADY_ACCEPTED"
	InviteErrorPlanLimit       = "INVITE_PLAN_LIMIT"
	// InviteErrorAlreadyMember refuses inviting someone who already belongs to
	// the workspace (Render answers the same way). Their role is changed with
	// ChangeRole — an invite must never be a second, unaudited way to re-role a
	// member, which is how inviting an existing admin at the default role used to
	// demote them (w1/m82).
	InviteErrorAlreadyMember = "MEMBER_ALREADY_EXISTS"
	// InviteErrorEmailMismatch refuses accepting, by its emailed token, an
	// invite addressed to another email (w10/m1104): as on Render, an invite
	// joins only the person it was sent to, and its message is Render's own
	// sentence. By its id such an invite is InviteErrorInvalid.
	InviteErrorEmailMismatch = "INVITE_EMAIL_MISMATCH"
)

// InviteEmailMismatchMessage is Render's dashboard sentence for an invite
// accepted by another account (its acceptTeamInvite and acceptOrgInvite
// errors containing "different email address").
const InviteEmailMismatchMessage = "This invite was sent to a different email address. Please switch accounts to accept the invite."

// InviteRef names the invite an accept redeems: the token its email carried,
// or its id from the caller's own pending invites. Exactly one is set.
type InviteRef = store.InviteRef

// The membership-invariant refusals (w5/m101, docs/ADR024-members.md § The
// membership-invariant matrix). Each wraps core.ErrConflict — the same class
// MEMBER_ALREADY_EXISTS uses — so REST answers 409, GraphQL carries the code in
// extensions, and MCP prefixes it onto the message. The caller is authorized to
// manage members; it is the TARGET's state that forbids the write, which is
// what 409 means here (403 would wrongly say "you are not an admin").
const (
	// ErrorCannotRemoveSelf separates "manage a teammate" from "act on yourself":
	// leaving is the deliberate verb (w5/m102), not a side effect of the admin
	// surface.
	ErrorCannotRemoveSelf = "CANNOT_REMOVE_SELF"
	// ErrorLastAdmin refuses removing or demoting a workspace's last admin, or
	// their leaving, which would leave nobody to administer it. It is the one
	// refusal an admin's change of their own role meets (w10/m1106).
	ErrorLastAdmin = "LAST_ADMIN"
	// ErrorMemberIsMachine refuses a member verb aimed at an API key's binding
	// (w5/m103). Such a row exists so the key resolves to its workspace and
	// authorizes there; it is not a teammate. Before this, promoting one to
	// ADMIN through the Team surface succeeded and wrote a real workspace:admin
	// tuple for the machine subject (verified live on dev-5, 2026-09-17).
	ErrorMemberIsMachine = "MEMBER_IS_MACHINE"
)

// ErrorRoleAboveKeyCreator refuses an API key's member verb that would set a
// role above its creator's current role, or act on a member whose role is
// above it (w9/116). Unlike the conflicts above it is a 403: the key lacks the
// authority, whatever the target's state.
const ErrorRoleAboveKeyCreator = "ROLE_ABOVE_KEY_CREATOR"

// Service holds the membership logic once. It embeds *core.Base for the
// authorization gate + caller Identity and writes through the Postgres source of
// truth (Store) with OpenFGA membership kept in lockstep (Granter/Revoker). The
// Mailer delivers invites (nil => invites are still recorded, just not mailed —
// a self-hoster without SMTP, or the authz sweep).
type Service struct {
	*core.Base
	// Store is the control-plane source of truth. Nil (DB-less mode / the authz
	// sweep) leaves verbs answering ErrMembersUnavailable AFTER the Authorize gate.
	Store MembersStore
	// Granter/Revoker keep OpenFGA membership in step with tenant_members: a role
	// tuple written on invite-accept / role change, removed on remove / downgrade.
	// Both nil when authz is disabled — the row is still the source of truth.
	Granter RoleGranter
	Revoker RoleRevoker
	// Mailer delivers the invite email. Nil => the invite row is written but no
	// mail is sent (the recipient can still be told out-of-band, and accepts it
	// from their pending invites once signed in with the invited email).
	Mailer Mailer
	// InviteTTL overrides DefaultInviteTTL (tests). Zero => DefaultInviteTTL.
	InviteTTL time.Duration
	// InviteRandom supplies entropy for the 128-bit direct-accept capability.
	// Nil uses crypto/rand.Reader. Tests may inject a deterministic or failing
	// reader; production callers should leave this nil.
	InviteRandom io.Reader
	// InviteBaseURL is the dashboard origin the invite email links to (e.g.
	// https://dashboard.bex.co). Empty => the email carries instructions without a
	// deep link (the invitee still accepts from their pending invites).
	InviteBaseURL string
	// RequireVerifiedInviteEmail refuses reading or accepting the caller's
	// invites until their email is Kratos-verified
	// (BEX_REQUIRE_VERIFIED_INVITE_EMAIL, w1/m53, secure by default): an invite
	// is accepted only by its addressee (w10/m1104), so an address someone
	// merely typed in at sign-up must not count as theirs.
	RequireVerifiedInviteEmail bool
	// Identities resolves a member's email + MFA state from the identity
	// provider — the same enrichment the owners API performs (w6/m2, w1/m33).
	// Nil (BEX_KRATOS_ADMIN_URL unset) => Email/MFAEnabled omitted (honest
	// subset); List still succeeds.
	Identities IdentityLookup
	// LoginStatuses reads a member's login methods and second factor for an
	// Org Owner (w1/m657, OrgUserAuthStatus). Nil => that read answers
	// unavailable.
	LoginStatuses LoginStatusReader
	// Keys disposes of the machine credentials a departing member created in
	// this workspace (w2/m163). Ending a membership while leaving that member's
	// API keys live means the removal only APPEARS to have happened: a key
	// carries its own tenant_members row at role developer, so it keeps
	// authorizing after its creator's row and tuple are gone.
	//
	// Nil is the honest "no key registry configured" case (no Hydra ⇒ no keys to
	// dispose), NOT a silent skip: when it is wired, its error is surfaced and
	// the removal fails rather than reporting a clean exit.
	Keys MemberKeyDisposer
	// Sessions ends the running agent turns of a member whose membership ends
	// or whose new role may start none, on every session of the workspace: they
	// would otherwise keep minting git and model credentials until the turn
	// timeout. Nil means agent sessions are not wired.
	Sessions MemberTurnEnder
	// OrgTuples keeps OpenFGA's org role tuples in step with org membership
	// (w7/m464, ADR115 D5). Nil when authz is disabled.
	OrgTuples core.OrganizationTupleWriter
}

// MemberTurnEnder is the members service's seam to agent-session teardown,
// satisfied by agentsessions.MemberExit. starters are the subjects whose turns
// end, whoever's session each runs on: the member and, on an exit, the client
// ids of their keys. The sessions stay, and colleagues' turns go on.
type MemberTurnEnder interface {
	EndMemberTurns(ctx context.Context, workspaceID string, starters []string) error
}

// MemberKeyDisposer is the members service's seam to machine-credential
// teardown, satisfied by apikeys.AccountTeardown. It returns the revoked key
// ids so the removal can audit exactly what it killed.
type MemberKeyDisposer interface {
	CleanupSubjectInWorkspace(ctx context.Context, subject, workspaceID string) ([]string, error)
}

// MembersStore is the slice of the source of truth this feature writes through —
// narrow, like workspaces.WorkspaceStore. *store.PGStore satisfies it.
type MembersStore interface {
	GetTenant(ctx context.Context, id string) (store.Tenant, error)
	ListTenantMembers(ctx context.Context, tenantID string) ([]store.TenantMember, error)
	GetTenantMember(ctx context.Context, tenantID, subject string) (store.TenantMember, error)
	CountTenantMembers(ctx context.Context, tenantID string) (int, error)
	OtherAdminRemains(ctx context.Context, tenantID, subject string) (bool, error)
	// TenantOwnerSubject is the workspace's onboarding owner binding, "" when
	// unset (every workspace minted through CreateWorkspace rather than first
	// login, or one whose creator was removed, demoted or left). The member
	// list reports it as isOwner, information only (w5/m372).
	TenantOwnerSubject(ctx context.Context, tenantID string) (string, error)
	CountInvites(ctx context.Context, tenantID string) (int, error)
	UpdateMemberRole(ctx context.Context, tenantID, subject, role string) error
	RemoveMember(ctx context.Context, tenantID, subject string) error
	CreateInvite(ctx context.Context, tenantID, email, role, token, invitedBy string, expiresAt time.Time) (store.Invite, error)
	// ListUnacceptedInvites lists every invite not yet accepted, lapsed ones
	// included (w10/m1105).
	ListUnacceptedInvites(ctx context.Context, tenantID string) ([]store.Invite, error)
	GetInvite(ctx context.Context, tenantID, id string) (store.Invite, error)
	GetInviteByToken(ctx context.Context, token string) (store.Invite, error)
	DeleteInvite(ctx context.Context, tenantID, id string) error
	// RefreshInvite pushes an unaccepted invite's expiry forward and installs a
	// freshly minted token (the resend verb, w1/m33; token rotates since w1/041 —
	// only its hash is at rest, so the old plaintext cannot be re-emailed);
	// accepted/unknown is ErrNotFound.
	RefreshInvite(ctx context.Context, tenantID, id, token string, expiresAt time.Time) (store.Invite, error)
	// AcceptInvite redeems one invite, by its emailed token or its id, for
	// subject whose verified email is email; another address is
	// store.ErrInviteEmailMismatch by token and store.ErrNotFound by id
	// (w10/m1104). Plan and seat guards run at redemption.
	AcceptInvite(ctx context.Context, ref store.InviteRef, subject, email string) (store.Invite, error)
	// PendingInvitesForEmail lists the outstanding invites addressed to email:
	// what the invitee's dialog offers (w10/m1104).
	PendingInvitesForEmail(ctx context.Context, email string) ([]store.Invite, error)
	// OwnerIDsForSubjects resolves each subject's stable opaque "own-" id,
	// minting one on first sight — the same identity enrichment the owners API
	// performs (workspaces.WorkspaceStore, w6/m7). *store.PGStore satisfies it.
	OwnerIDsForSubjects(ctx context.Context, subjects []string) (map[string]string, error)
}

// RoleReconciliationStore is the durable Postgres outbox used to converge an
// already-committed membership role into OpenFGA. It stays optional so DB-less
// deployments and the feature's narrow unit-test fakes retain their historical
// behavior; *store.PGStore implements it.
type RoleReconciliationStore interface {
	// WithMembershipLock holds the workspace's lock, which every write of a
	// membership takes, or answers a retryable 503 when it stays taken. A
	// membership write that fn makes with its context is under it already.
	WithMembershipLock(ctx context.Context, tenantID string, fn func(context.Context) error) error
	ClaimRoleReconciliations(ctx context.Context, limit int) ([]store.RoleReconciliation, error)
	// MembershipRole is the role subject's membership has, "" when there is
	// none, and whether it is still queued.
	MembershipRole(ctx context.Context, tenantID, subject string) (role string, queued bool, err error)
	CompleteRoleReconciliation(ctx context.Context, tenantID, subject, role string) error
	FailRoleReconciliation(ctx context.Context, tenantID, subject, role, message string) error
	// HasPendingRoleReconciliation backs the can_manage fail-closed veto
	// (round-19 #3): true while the caller's own role intent in this workspace
	// has not converged into OpenFGA yet.
	HasPendingRoleReconciliation(ctx context.Context, tenantID, subject string) (bool, error)
}

// A store that stopped matching would run without the queue.
var _ RoleReconciliationStore = (*store.PGStore)(nil)

// KeyBindingStore lists the API keys a person minted in a workspace: their
// machine rows, which follow that person's role there (w9/m481). The store
// re-seats them and queues their intents in the role change's own
// transaction; the service then converges them before the person's own
// tuples. *store.PGStore implements it; a store without it has no keys that
// follow anyone.
type KeyBindingStore interface {
	CreatorKeyBindings(ctx context.Context, tenantID, creator string) ([]store.TenantMember, error)
}

// IdentityAttrs is the slice of identity-provider state a member row is
// enriched with: the email (w6/m10) plus the MFA-enrollment flag (w1/m33 —
// Render's Team Members query carries user.otpEnabled; bex spells it
// mfaEnabled, matching its own owners read API).
type IdentityAttrs struct {
	Email string
	// EmailVerified is Kratos' verification state for Email: what decides
	// whether the caller's invites are theirs (w10/m1104).
	EmailVerified bool
	// Name is the optional Kratos `name` trait, "" when never set: what
	// Render's invite dialog names an inviter by (invitedBy, w10/m1115).
	Name       string
	MFAEnabled bool
}

// IdentityLookup resolves a subject's identity attributes from the identity
// provider (Kratos admin API) — the members-package seam for the same
// enrichment workspaces.IdentityReader performs for the owners API (named
// return type differs across packages, so this feature keeps its own narrow
// interface; the composition root adapts workspaces.IdentityReader to it).
// Nil (BEX_KRATOS_ADMIN_URL unset) or a lookup miss => Email/MFAEnabled
// omitted (honest subset) — List still succeeds.
type IdentityLookup interface {
	// LookupIdentities resolves a list's subjects at once (w5/116). A subject
	// that did not resolve is absent.
	LookupIdentities(ctx context.Context, subjects []string) map[string]IdentityAttrs
	// LookupEmails is LookupIdentities for a caller that reads only the email:
	// it asks the IdP for no credentials (w5/133). Its error says some
	// subjects could not be read; the map holds every email that resolved.
	LookupEmails(ctx context.Context, subjects []string) (map[string]string, error)
}

// RoleGranter writes a member's OpenFGA role tuple on a workspace (the authz
// write side of a role change / invite accept). *authz.openfgaChecker satisfies
// it structurally, so this package keeps no dependency on the authz client.
type RoleGranter interface {
	GrantWorkspaceRole(ctx context.Context, tenantID, subject, relation string) error
}

// RoleRevoker removes a member's OpenFGA role tuple (the authz side of remove /
// downgrade). Same signature the workspaces feature revokes through.
type RoleRevoker interface {
	RevokeWorkspaceMember(ctx context.Context, tenantID, subject, relation string) error
}

// Mailer delivers an email with a plain-text body and an optional HTML
// alternative — the seam over SMTP so this feature stays transport-free and
// testable. Injected by the composition root; mailer.SMTP satisfies it.
type Mailer interface {
	Send(ctx context.Context, to, subject, text, html string) error
}

// MemberView is the neutral projection of an accepted member. Subject is the
// OpenFGA user (Kratos identity id or Hydra client id) — kept as the mutation
// key (ChangeRole/Remove take `subject`; a bex-native contract, not Render's
// `userId` surface, docs/render-artifacts/owners-api.md). UserID is the same
// opaque user id the owners API reports as `userId`, in Render's usr-
// spelling of the durable own- key (w6/m7, w5/m277); Email is
// resolved via Identities, same as the owners API — both honest-omit
// (""/unset) when the identity reader is nil or a lookup misses (w6/m10).
// Role is UPPERCASE (Render enum). MFAEnabled mirrors Render's per-member
// otpEnabled under bex's own owners-API spelling — honest-false when the
// identity reader is nil or the lookup misses, like Email. IdentityResolved
// is true when the identity reader is unwired (cannot distinguish) or the
// lookup succeeds; false only when a wired reader misses (w4/070).
type MemberView struct {
	// Subject is the identity subject, kept for the GraphQL field (deprecated;
	// removed in w9/m1019). REST and MCP never carry it (ADR020).
	Subject          string `json:"-"`
	UserID           string `json:"userId"`
	Email            string `json:"email"`
	Role             string `json:"role"`
	CreatedAt        string `json:"createdAt"`
	MFAEnabled       bool   `json:"mfaEnabled"`
	IdentityResolved bool   `json:"identityResolved"`
	// IsOwner marks the subject named by tenants.owner_identity_id, the
	// workspace's creator while they remain an admin. It is information only:
	// the creator is an ordinary Admin, as on Render, and no member action
	// depends on it (w5/m372). IsSelf marks the caller's own row (w5/m101), which
	// the Team UI uses to offer Leave instead of Remove.
	IsOwner bool `json:"isOwner"`
	IsSelf  bool `json:"isSelf"`
}

// InviteView is the neutral projection of a pending invite — Render's
// pendingInvites shape (id, email, role, expiresAt), plus createdAt.
type InviteView struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	ExpiresAt string `json:"expiresAt"`
	CreatedAt string `json:"createdAt"`
}

// SeatUsageView is the workspace's seat consumption — Render's
// owner.usage.users { used, limit } (docs/render-artifacts/team-members.graphql).
// Used counts accepted members PLUS outstanding invites, the same formula the
// invite verb's cap enforces (store.CanAddMember), so what the UI displays and
// what the guard refuses can never disagree. Limit 0 means unlimited (the
// paid plans), mirroring store.PlanLimits.MaxMembers.
//
// AssignableRoles is the roles the workspace's plan lets an invite or a role
// change give, UPPERCASE in the ladder's order (w10/m1107): the list Render's
// role pickers take from the plan (its member-roles chunk), read here from the
// same store.PlanLimits.AllowedRoles guardPlanRole refuses on, so no picker
// offers a role the server then refuses.
type SeatUsageView struct {
	Used            int      `json:"used"`
	Limit           int      `json:"limit"`
	AssignableRoles []string `json:"assignableRoles"`
}

// AcceptedInviteView is what redeeming an invite token returns: the workspace
// joined, its display name (for the dashboard's toast), and the role granted.
type AcceptedInviteView struct {
	WorkspaceID          string `json:"workspaceId"`
	WorkspaceName        string `json:"workspaceName"`
	Role                 string `json:"role"`
	AuthorizationPending bool   `json:"authorizationPending,omitempty"`
}

// Capabilities is the calling user's effective authorization in ONE workspace —
// the read-only projection the dashboard reads to gate controls the server would
// refuse (w9/m84, docs/ADR024-members.md § the contributor boundary). A member
// lacking a permission then sees a disabled control with a reason instead of an
// editable field that 403s on save. Role is the caller's UPPERCASE workspace role
// (omitted when the store is off or the membership can't be resolved); each
// boolean is a non-auditing probe of the matching OpenFGA relation
// (core.Base.Can), so the UI can never disagree with a real refusal and asking
// "what can I do" records nothing. The server stays authoritative — this is a
// courtesy hint, never a security boundary.
type Capabilities struct {
	Role             string `json:"role"`
	CanView          bool   `json:"canView"`
	CanViewLogs      bool   `json:"canViewLogs"`
	CanOperate       bool   `json:"canOperate"`
	CanCreate        bool   `json:"canCreate"`
	CanViewSensitive bool   `json:"canViewSensitive"`
	CanManageKeys    bool   `json:"canManageKeys"`
	CanManage        bool   `json:"canManage"`
	CanManageBilling bool   `json:"canManageBilling"`
	// CanViewBilling is Render's "View billing details" (w9/m620): the
	// workspace's usage, cost, invoices and billing readiness. Admin,
	// Developer and Billing hold it; Contributor and Viewer do not.
	CanViewBilling bool `json:"canViewBilling"`
	// CanViewActivity is Render's "View service events" and "View service
	// metrics" (w9/m621): service events, deploy history and every metric.
	// Viewer, Contributor, Developer and Admin hold it; Billing does not.
	CanViewActivity bool `json:"canViewActivity"`
	// Grants is the tri-state form of the booleans above (ADR087, w6/m136):
	// one entry per relation, in the fixed order the booleans declare. A false
	// boolean cannot say WHY; the matching grant can — denied (an affirmative
	// refusal, with the scope-vs-permission reason) or unavailable (the check
	// could not run, which a client must present as "couldn't check", never as
	// "your role forbids this"). Booleans and grants are derived from the same
	// probe, so they cannot disagree: boolean == (outcome == "allowed").
	Grants []CapabilityGrant `json:"grants"`
	// Fresh reports whether this projection bypassed the positive-check cache
	// (the fresh=true recovery probe). false means probes MAY reflect a ≤30s
	// stale positive; true still promises nothing about other replicas — see
	// the Capabilities verb doc for the full consistency boundary.
	Fresh bool `json:"fresh"`
}

// CapabilityGrant is one workspace relation's tri-state evaluation. Action is
// the FGA relation itself (core.RelCan* — already the bounded vocabulary both
// sides pin), Outcome/Reason are core's bounded decision vocabulary
// (core.Decision*/core.Reason*). Clients treat an unknown action, outcome, or
// reason as not-allowed with generic copy — fail closed.
type CapabilityGrant struct {
	Action  string `json:"action"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// resolveMember turns the member id a caller sent into the stored subject.
// A member is named by the usr- id every read hands out (w9/m1016); an own-
// id and a raw subject still resolve, so older scripts keep working. An id
// the store cannot resolve passes through unchanged, so authorization and the
// member lookup answer for it exactly as for any other unknown member, and
// the reply says nothing about which ids exist.
func (s *Service) resolveMember(ctx context.Context, member string) (string, error) {
	owners, _ := s.Store.(store.OwnerSubjects)
	subject, _, err := store.PersonSubject(ctx, owners, member)
	return subject, err
}

// memberViews enriches tenant membership rows with their owner flag,
// caller-self flag, opaque usr- id, and identity attributes. Shared by List
// and ChangeRole so reads and mutations return the exact same shape (w33/030).
func (s *Service) memberViews(ctx context.Context, workspaceID string, ms []store.TenantMember) ([]MemberView, error) {
	// One owner-binding read for the whole batch, reported as isOwner
	// (information only since w5/m372).
	owner, err := s.Store.TenantOwnerSubject(ctx, workspaceID)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	caller, _ := core.IdentityFrom(ctx)
	// Resolve the opaque own- ids (minted on first sight) in one read — the
	// same enrichment workspaces.Service.ListMembers performs for the owners
	// API. A store error surfaces to the caller (5xx) rather than a silent blank.
	subjects := make([]string, 0, len(ms))
	for _, m := range ms {
		subjects = append(subjects, m.Subject)
	}
	ownIDs, err := s.Store.OwnerIDsForSubjects(ctx, subjects)
	if err != nil {
		return nil, err
	}
	var identities map[string]IdentityAttrs
	if s.Identities != nil {
		identities = s.Identities.LookupIdentities(ctx, subjects)
	}
	out := make([]MemberView, 0, len(ms))
	for _, m := range ms {
		mv := MemberView{
			Subject:          m.Subject,
			UserID:           ids.UserPublicID(ownIDs[m.Subject]),
			Role:             wireRole(m.Role),
			CreatedAt:        rfc3339(m.CreatedAt),
			IdentityResolved: true,
			IsOwner:          owner != "" && m.Subject == owner,
			IsSelf:           caller.Subject != "" && m.Subject == caller.Subject,
		}
		if s.Identities != nil {
			if attrs, ok := identities[m.Subject]; ok {
				mv.Email = attrs.Email
				mv.MFAEnabled = attrs.MFAEnabled
			} else {
				mv.IdentityResolved = false
			}
		}
		out = append(out, mv)
	}
	return out, nil
}

// mutatedMemberView is the member a role change answers with: the same usr-
// id, email, two-factor state, and owner flag the members list shows
// (Render's update answers the member, userId included), so a caller learns
// who changed without a second read.
func (s *Service) mutatedMemberView(ctx context.Context, workspaceID string, m store.TenantMember) (MemberView, error) {
	views, err := s.memberViews(ctx, workspaceID, []store.TenantMember{m})
	if err != nil {
		return MemberView{}, err
	}
	return views[0], nil
}

func inviteView(inv store.Invite) InviteView {
	return InviteView{
		ID: inv.ID, Email: inv.Email, Role: wireRole(inv.Role),
		ExpiresAt: rfc3339(inv.ExpiresAt), CreatedAt: rfc3339(inv.CreatedAt),
	}
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// canonicalRole lowercases + validates a caller-supplied role against Render's
// ladder; ok=false is a bad request. Case-insensitive so both the wire's
// UPPERCASE enum and a lowercase relation are accepted.
func canonicalRole(s string) (string, bool) {
	r := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range Roles {
		if r == valid {
			return r, true
		}
	}
	return "", false
}

// wireRole renders a stored role as Render's UPPERCASE enum.
func wireRole(role string) string { return strings.ToUpper(role) }

// Capabilities returns the caller's effective authorization in workspaceID — the
// read-only projection the dashboard consumes to disable controls the server
// would refuse (w9/m84). Empty workspaceID resolves the caller's default
// workspace, exactly like a create. Requires can_view (any member); a non-member
// is ErrForbidden, like every workspace-scoped verb. The booleans are
// non-auditing Can-probes, so this read records nothing even though it touches
// every relation. The role string is best-effort: a nil store (DB-less mode) or
// an unresolvable membership just omits it — the booleans are the authoritative
// part the UI gates on.
//
// Freshness (ADR087, w6/m136/t005): by default the probes may be served by the
// positive-check cache (core.PositiveTTL, 30s) — a grant revoked moments ago
// can still read allowed until the TTL expires, and each API replica evicts
// independently, so even a fresh answer here says nothing about other
// replicas. fresh=true bypasses that cache on this replica (FreshChecker) and
// re-asserts can_view itself, the recovery probe a client runs after an
// access change; membership→OpenFGA reconciliation and stream revalidation
// remain separate boundaries. Client receipt time is "last checked", never
// proof of the underlying membership version — no surface of this contract
// promises instantaneous cross-replica revocation.
func (s *Service) Capabilities(ctx context.Context, workspaceID string, fresh bool) (Capabilities, error) {
	ctx = core.WithWorkspace(ctx, workspaceID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return Capabilities{}, err
	}
	if fresh {
		// The auditing gate above may have ridden a ≤PositiveTTL cached
		// positive; a fresh projection re-asserts even can_view so a
		// just-revoked member is refused rather than served a stale shell —
		// the established auditing-Authorize-then-audit-silent-fresh idiom.
		if err := s.AuthorizeFresh(ctx, core.RelCanView); err != nil {
			return Capabilities{}, err
		}
	}
	// The gate above proved can_view; every other relation is probed once, and
	// that single probe feeds BOTH the legacy boolean and the tri-state grant
	// (ADR087) — derived from one decision so the two can never disagree. The
	// workspace object is resolved once here; per-probe resolution would cost
	// an unbound caller a store round trip per relation.
	object := core.WorkspaceObject(s.WorkspaceOrDefault(ctx))
	keyGrant := s.KeyGrantRelationIntersector(ctx)
	decide := func(relation string) core.Decision {
		var d core.Decision
		if fresh {
			d = core.ClassifyDecision(s.AuthorizeFreshOn(ctx, relation, object))
		} else {
			d = s.CanDecisionOn(ctx, relation, object)
		}
		return keyGrant(d, relation)
	}
	canView := keyGrant(core.Decision{Outcome: core.DecisionAllowed}, core.RelCanView)
	caps := Capabilities{
		CanView: canView.Allowed(),
		Fresh:   fresh,
		Grants:  append(make([]CapabilityGrant, 0, 10), CapabilityGrant{Action: core.RelCanView, Outcome: canView.Outcome, Reason: canView.Reason}),
	}
	probe := func(relation string, allowed *bool) {
		d := decide(relation)
		*allowed = d.Allowed()
		caps.Grants = append(caps.Grants, CapabilityGrant{Action: relation, Outcome: d.Outcome, Reason: d.Reason})
	}
	probe(core.RelCanViewLogs, &caps.CanViewLogs)
	probe(core.RelCanOperate, &caps.CanOperate)
	probe(core.RelCanCreate, &caps.CanCreate)
	probe(core.RelCanViewSensitive, &caps.CanViewSensitive)
	probe(core.RelCanManageKeys, &caps.CanManageKeys)
	probe(core.RelCanManage, &caps.CanManage)
	probe(core.RelCanManageBilling, &caps.CanManageBilling)
	probe(core.RelCanViewBilling, &caps.CanViewBilling)
	probe(core.RelCanViewActivity, &caps.CanViewActivity)
	if s.Store != nil {
		if tenantID, ok := s.Tenant(ctx); ok {
			if idn, ok := core.IdentityFrom(ctx); ok {
				if m, err := s.Store.GetTenantMember(ctx, tenantID, idn.Subject); err == nil {
					caps.Role = wireRole(m.Role)
				}
			}
		}
	}
	return caps, nil
}

// List returns a workspace's accepted members. Viewer-and-up (can_view on the
// named workspace) — Render shows the members list to every role.
func (s *Service) List(ctx context.Context, workspaceID string) ([]MemberView, error) {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanView, workspaceID)
	if err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, ErrMembersUnavailable
	}
	ms, err := s.Store.ListTenantMembers(ctx, workspaceID)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	return s.memberViews(ctx, workspaceID, ms)
}

// SeatUsage returns the workspace's seat consumption (used/limit) —
// viewer-and-up like List: Render shows the seat bar to every role, and the
// numbers reveal nothing the members list doesn't.
func (s *Service) SeatUsage(ctx context.Context, workspaceID string) (SeatUsageView, error) {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanView, workspaceID)
	if err != nil {
		return SeatUsageView{}, err
	}
	if s.Store == nil {
		return SeatUsageView{}, ErrMembersUnavailable
	}
	tenant, err := s.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return SeatUsageView{}, mapStoreErr(err)
	}
	used, err := s.seatsUsed(ctx, workspaceID)
	if err != nil {
		return SeatUsageView{}, err
	}
	return SeatUsageView{Used: used, Limit: store.LimitsFor(tenant.Plan).MaxMembers, AssignableRoles: assignableRoles(tenant.Plan)}, nil
}

// assignableRoles is the plan's assignable roles on the wire, in the ladder's
// order (Render's pickers list Viewer, Contributor, Developer, Admin, Billing).
func assignableRoles(plan string) []string {
	out := []string{}
	for _, role := range Roles {
		if store.RoleAllowedOnPlan(plan, role) {
			out = append(out, wireRole(role))
		}
	}
	return out
}

// seatsUsed is the ONE seat-consumption formula — accepted members plus
// outstanding invites — shared by the Invite verb's cap guard and the
// SeatUsage read, so what the UI displays and what the guard refuses are
// structurally the same number.
func (s *Service) seatsUsed(ctx context.Context, workspaceID string) (int, error) {
	members, err := s.Store.CountTenantMembers(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	pending, err := s.Store.CountInvites(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	return members + pending, nil
}

// memberEmails maps the addresses of the workspace's members, lowercased, to
// their subjects: the invite verb's "already a member" guard (w1/m82), read
// once for every address of a request (w10/m1105).
//
// Membership is keyed by subject; the address lives in the identity provider, so
// this resolves the workspace's members through the same Identities seam List
// uses.
//
// Without an identity reader (BEX_KRATOS_ADMIN_URL unset) no address can be
// resolved, so the answer is an honest "nobody known to be a member" and the
// invite proceeds — redemption is the backstop that keeps an established
// member's role unchanged either way (store.redeemInvite), so the failure mode
// is a redundant invite, never a silent re-role.
func (s *Service) memberEmails(ctx context.Context, workspaceID string) (map[string]string, error) {
	if s.Identities == nil {
		return nil, nil
	}
	ms, err := s.Store.ListTenantMembers(ctx, workspaceID)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	subjects := make([]string, 0, len(ms))
	for _, m := range ms {
		subjects = append(subjects, m.Subject)
	}
	return s.subjectsByEmail(ctx, subjects), nil
}

// subjectsByEmail maps the email each of subjects has today, lowercased, to
// the subject. A subject whose email could not be read is left out, as one
// with no email is.
func (s *Service) subjectsByEmail(ctx context.Context, subjects []string) map[string]string {
	emails, _ := s.Identities.LookupEmails(ctx, subjects)
	out := make(map[string]string, len(emails))
	for subject, found := range emails {
		if found = strings.ToLower(strings.TrimSpace(found)); found != "" {
			out[found] = subject
		}
	}
	return out
}

// ListInvites returns a workspace's invites not yet accepted, lapsed ones
// included with their expiry, as Render's Team table lists them (w10/m1105):
// a lapsed invite can be resent or cancelled from the list. Admin-only
// (managing members) — the pending list can reveal who was invited, an
// org-settings view.
func (s *Service) ListInvites(ctx context.Context, workspaceID string) ([]InviteView, error) {
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, workspaceID)
	if err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, ErrMembersUnavailable
	}
	invs, err := s.Store.ListUnacceptedInvites(ctx, workspaceID)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	out := make([]InviteView, 0, len(invs))
	for _, inv := range invs {
		out = append(out, inviteView(inv))
	}
	return out, nil
}

// Invite records a pending invite to email at role and emails it: the
// one-address case of InviteMany, answering that address's refusal as its
// error.
func (s *Service) Invite(ctx context.Context, workspaceID, email, role string) (InviteView, error) {
	out, err := s.inviteAddresses(ctx, workspaceID, []string{email}, role)
	if err != nil {
		return InviteView{}, err
	}
	return out[0].view, out[0].err
}

// InviteMany invites each of emails to the workspace at role and emails them,
// answering per address as Render's inviteUsersToTeam does (w10/m1105).
func (s *Service) InviteMany(ctx context.Context, workspaceID string, emails []string, role string) (InviteBatchView, error) {
	out, err := s.inviteAddresses(ctx, workspaceID, emails, role)
	if err != nil {
		return InviteBatchView{}, err
	}
	var v InviteBatchView
	v.Success, v.Invites, v.Errors = inviteBatch(out)
	return v, nil
}

// inviteAddresses runs one workspace invite request. Admin-only (can_manage).
// The gates, the role, the plan's roles, its member cap and the workspace's
// billing answer for the whole request, before anything is written: accepted
// members plus outstanding invites plus every address about to be invited
// must fit (Hobby is single-member). Each address is then refused on its own
// (an invalid one, a member, an org's third Billing person, a Guest's second
// workspace, an outstanding invite) or invited. The invitee joins by
// accepting it signed in with that email, from the emailed link or their
// pending invites (AcceptInvite, w10/m1104).
func (s *Service) inviteAddresses(ctx context.Context, workspaceID string, emails []string, role string) ([]inviteOutcome[InviteView], error) {
	// The allowed-write audit row is deferred to after the invite row exists —
	// its target (the invite id) is minted by the store, so recording at
	// authorize time could carry no target at all. Denials record immediately.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// An invite, admin or not, is a redeemable membership that outlives the
	// inviter's credential, so a delegated third-party OAuth token may not
	// issue one (round 24, H-1): only a direct session or a platform client.
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return nil, err
	}
	workspaceID, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, workspaceID)
	if err != nil {
		return nil, err
	}
	// round-5 finding 4: creating an admin invite is a durable-capability
	// issuance, so re-assert can_manage against the source of truth (uncached).
	// A caller demoted/removed within the last PositiveTTL must not ride a stale
	// cached positive to mint an invite that outlives the cache window.
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
		return nil, err
	}
	// round-19 #3: an invite is durable-capability issuance — refuse it while
	// the caller's own role reconciliation is pending (a stale higher tuple is
	// exactly what a demoted admin would invite through).
	if err := s.guardCallerRoleSettled(ctx, workspaceID); err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, ErrMembersUnavailable
	}
	role, ok := canonicalRole(role)
	if !ok {
		return nil, fmt.Errorf("%w: role must be one of %s", core.ErrBadRequest, strings.Join(Roles, "|"))
	}
	out, err := parseInviteAddresses[InviteView](emails)
	if err != nil {
		return nil, err
	}

	// Someone who already belongs here cannot be "invited" again: their role is
	// ChangeRole's business. Checked BEFORE the plan/seat guards so the caller is
	// told the real reason rather than a cap error. (w1/m82)
	members, err := s.memberEmails(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for i := range pendingAddresses(out) {
		if _, member := members[out[i].email]; member {
			out[i].err = core.NewConflictError(InviteErrorAlreadyMember,
				fmt.Sprintf("%s is already a member of this workspace; change their role instead of inviting them again", out[i].email),
				map[string]any{"email": out[i].email})
		}
	}
	if !hasPending(out) {
		return out, nil
	}

	tenant, err := s.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	if err := guardPlanRole(tenant.Plan, role); err != nil {
		return nil, err
	}
	guard, err := s.orgInviteGuard(ctx, tenant, role)
	if err != nil {
		return nil, err
	}
	for i := range pendingAddresses(out) {
		addressErr, requestErr := refusal(guard(ctx, out[i].email))
		if requestErr != nil {
			return nil, requestErr
		}
		out[i].err = addressErr
	}
	invites := countPending(out)
	if invites == 0 {
		return out, nil
	}
	// Seat cap: accepted members + outstanding invites both consume a seat, and
	// so does every address about to be invited, so a single-member (Hobby)
	// workspace can't invite a second person until upgraded, and a request the
	// seats left cannot take whole invites nobody.
	used, err := s.seatsUsed(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if !store.CanAddMember(tenant.Plan, used+invites-1) {
		lim := store.LimitsFor(tenant.Plan)
		return nil, core.NewPlanLimitError(
			fmt.Sprintf("the %s plan is limited to %d workspace member(s); upgrade to invite more", tenant.Plan, lim.MaxMembers),
			tenant.Plan, lim.MaxMembers,
		)
	}
	// Render refuses an invite while the team needs payment info ("cannot
	// invite to a team that needs payment info", w10/071): its billingStatus
	// PAYMENT_METHOD_REQUIRED is a paid plan with no payment method here
	// (PAYMENT_REQUIRED, 402), and SUSPENDED is dunning enforcement holding
	// the workspace (BILLING_ENFORCED, 409). These are the gates every paid
	// create runs, so the same workspaces that cannot create cannot invite.
	if err := s.RequireBillingFor(ctx, workspaceID, tenant.Plan != store.PlanHobby); err != nil {
		return nil, err
	}

	inviter, _ := core.IdentityFrom(ctx)
	var mails []func(context.Context)
	for i := range pendingAddresses(out) {
		token, err := s.newInviteToken()
		if err != nil {
			out[i].err = err
			continue
		}
		inv, err := s.Store.CreateInvite(ctx, workspaceID, out[i].email, role, token, inviter.Subject, s.Now().Add(s.inviteTTL()))
		if err != nil {
			out[i].err = createInviteErr(out[i].email, "workspace", err)
			continue
		}
		s.RecordMemberInvited(ctx, workspaceID, inv.ID, inv.Email, inv.Role)
		mails = append(mails, func(ctx context.Context) { s.sendInvite(ctx, inv, tenant) })
		out[i].view, out[i].invited = inviteView(inv), true
	}
	deliverInvites(ctx, mails)
	return out, nil
}

// ResendInvite re-delivers a pending invite's email and pushes its expiry
// forward — how an admin recovers a lost or lapsed invite without revoke +
// re-invite (which would churn the invite id). Admin-only. The token is
// re-minted (w1/041: only its hash is at rest, so the original plaintext
// cannot be reproduced for the new mail) — the freshly emailed link
// supersedes the original, which stops redeeming. An accepted or unknown
// invite is a 404 on every surface.
func (s *Service) ResendInvite(ctx context.Context, workspaceID, inviteID string) (InviteView, error) {
	// Re-minting the token issues a fresh redeemable capability: the same
	// credential-class and fresh-authority gates as Invite (round 24, H-1).
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return InviteView{}, err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, workspaceID, core.InviteTarget(inviteID))
	if err != nil {
		return InviteView{}, err
	}
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
		return InviteView{}, err
	}
	// round-19 #3: resending re-issues a redeemable capability — the members
	// can_manage verbs fail closed while the caller's reconciliation pends.
	if err := s.guardCallerRoleSettled(ctx, workspaceID); err != nil {
		return InviteView{}, err
	}
	if s.Store == nil {
		return InviteView{}, ErrMembersUnavailable
	}
	token, err := s.newInviteToken()
	if err != nil {
		return InviteView{}, err
	}
	// Refresh first: the tenant row is only needed for the email body, so a 404
	// invite (accepted/unknown/cross-workspace) doesn't pay a wasted read.
	inv, err := s.Store.RefreshInvite(ctx, workspaceID, inviteID, token, s.Now().Add(s.inviteTTL()))
	if err != nil {
		return InviteView{}, mapStoreErr(err)
	}
	tenant, err := s.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return InviteView{}, mapStoreErr(err)
	}
	s.sendInvite(ctx, inv, tenant)
	return inviteView(inv), nil
}

// InvitePreview is the minimal authenticated context needed to review a link.
// It exposes no bearer or invitee address; AlreadyMember is caller-specific.
// InviteID names the invite, so a dialog dismissed from the link stays
// dismissed when the same invite is offered from the caller's pending invites
// (Render keys its dismissal by the invite's id, w10/m1104). InviterName is
// the inviter's Kratos name, which Render's dialog names them by (w10/m1115).
type InvitePreview struct {
	InviteID      string `json:"inviteId"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
	InviterEmail  string `json:"inviterEmail,omitempty"`
	InviterName   string `json:"inviterName,omitempty"`
	AlreadyMember bool   `json:"alreadyMember"`
}

// PreviewInvite validates a bearer without consuming it or changing membership.
// A used invite answers INVITE_ALREADY_ACCEPTED and a lapsed one
// INVITE_EXPIRED whoever asks, so a used link opens no dialog, even for the
// member who used it (w10/m1115); AlreadyMember marks a still-pending invite
// whose invitee already belongs.
func (s *Service) PreviewInvite(ctx context.Context, token string) (InvitePreview, error) {
	// Previewing an invite evaluates caller-specific membership and stays on
	// the same human/platform-client boundary as AcceptInvite (w34-routine/044).
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return InvitePreview{}, err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return InvitePreview{}, err
	}
	if s.Store == nil {
		return InvitePreview{}, ErrMembersUnavailable
	}
	identity, ok := core.IdentityFrom(ctx)
	if !ok {
		return InvitePreview{}, core.ErrForbidden
	}
	inv, open, err := s.openInvite(ctx, token)
	if err != nil {
		return InvitePreview{}, err
	}
	member, memberErr := s.Store.GetTenantMember(ctx, inv.TenantID, identity.Subject)
	if memberErr != nil && !errors.Is(memberErr, store.ErrNotFound) {
		return InvitePreview{}, memberErr
	}
	view := InvitePreview{InviteID: open.InviteID, WorkspaceID: open.WorkspaceID, WorkspaceName: open.WorkspaceName,
		Role: wireRole(inv.Role), InviterEmail: open.InviterEmail, InviterName: open.InviterName, AlreadyMember: memberErr == nil}
	if view.AlreadyMember {
		view.Role = wireRole(member.Role)
	}
	return view, nil
}

// SignedOutInvitePreview is what a workspace invite's link answers a caller
// with no session (w10/m1207): the sign-up page reads "Sign up to join
// <workspace>" from it, as Render's reads teamInvite(code), which answers a
// signed-out caller the team's id and name and the inviter's name and email.
// It holds nothing that depends on who asks (the role a member already has,
// AlreadyMember), and no role: Render's answer has none.
type SignedOutInvitePreview struct {
	InviteID      string `json:"inviteId"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	InviterEmail  string `json:"inviterEmail,omitempty"`
	InviterName   string `json:"inviterName,omitempty"`
}

// PreviewInviteSignedOut is PreviewInvite for a caller with no session: the
// token is the only credential, so it answers what Render answers whoever
// holds the link, and refuses a dead one by the codes PreviewInvite does.
func (s *Service) PreviewInviteSignedOut(ctx context.Context, token string) (SignedOutInvitePreview, error) {
	if s.Store == nil {
		return SignedOutInvitePreview{}, ErrMembersUnavailable
	}
	_, view, err := s.openInvite(ctx, token)
	return view, err
}

// openInvite reads the live workspace invite a token names: INVITE_INVALID
// for a malformed or unknown token (refused before any read), then
// INVITE_ALREADY_ACCEPTED or INVITE_EXPIRED, else the invite's workspace and
// inviter, which every caller may read.
func (s *Service) openInvite(ctx context.Context, token string) (store.Invite, SignedOutInvitePreview, error) {
	if !wellFormedInviteToken(token) {
		return store.Invite{}, SignedOutInvitePreview{}, mapAcceptInviteErr(store.ErrNotFound)
	}
	inv, err := s.Store.GetInviteByToken(ctx, token)
	if err != nil {
		return store.Invite{}, SignedOutInvitePreview{}, mapAcceptInviteErr(err)
	}
	if err := inviteStillOpen(inv.AcceptedAt, inv.ExpiresAt, s.Now()); err != nil {
		return store.Invite{}, SignedOutInvitePreview{}, err
	}
	tenant, err := s.Store.GetTenant(ctx, inv.TenantID)
	if err != nil {
		return store.Invite{}, SignedOutInvitePreview{}, mapAcceptInviteErr(err)
	}
	inviter := s.inviters(ctx, []string{inv.InvitedBy})[inv.InvitedBy]
	return inv, SignedOutInvitePreview{InviteID: inv.ID, WorkspaceID: inv.TenantID, WorkspaceName: tenant.Label(),
		InviterEmail: inviter.Email, InviterName: inviter.Name}, nil
}

// wellFormedInviteToken is the shape newInviteToken mints: 16 random bytes in
// lowercase hex. Anything else names no invite, so it is refused unread.
func wellFormedInviteToken(token string) bool {
	raw, err := hex.DecodeString(token)
	return err == nil && len(raw) == 16 && token == strings.ToLower(token)
}

// inviteStillOpen refuses a used or lapsed invite by name, the used one first:
// the terminal answers a preview shares with acceptance.
func inviteStillOpen(acceptedAt *time.Time, expiresAt, now time.Time) error {
	if acceptedAt != nil {
		return mapAcceptInviteErr(store.ErrInviteAlreadyAccepted)
	}
	if !expiresAt.After(now) {
		return mapAcceptInviteErr(store.ErrInviteExpired)
	}
	return nil
}

// ReceivedInviteView is a pending workspace invite addressed to the caller:
// what Render's invite dialog reads from user.teamInvites (w10/m1104). It
// carries no token; the invitee accepts it by id.
type ReceivedInviteView struct {
	ID            string `json:"id"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	Role          string `json:"role"`
	InviterEmail  string `json:"inviterEmail,omitempty"`
	InviterName   string `json:"inviterName,omitempty"`
	ExpiresAt     string `json:"expiresAt"`
	CreatedAt     string `json:"createdAt"`
}

// inviteeEmail is the address the caller's invites must be sent to (w10/m1104):
// a session's own email trait, else the identity provider's record of the
// subject (a human OAuth token carries none). "" when the caller has none,
// which no invite matches. With RequireVerifiedInviteEmail an unverified
// address is refused rather than trusted.
func (s *Service) inviteeEmail(ctx context.Context, id core.Identity) (string, error) {
	email, verified := id.Email, id.EmailVerified
	if email == "" && s.Identities != nil {
		attrs := s.Identities.LookupIdentities(ctx, []string{id.Subject})[id.Subject]
		email, verified = attrs.Email, attrs.EmailVerified
	}
	if email != "" && s.RequireVerifiedInviteEmail && !verified {
		return "", core.NewEmailVerificationRequiredError()
	}
	return strings.ToLower(email), nil
}

// receivedInvitesCaller is the head the caller's own invite reads and accepts
// share: a human or platform client (an API key or a delegated third-party
// token joins nothing, w34-routine/044), signed in and onboarded (can_view on
// their own workspace, which every signup holds), with the store wired. It
// returns the caller and the address their invites must be sent to.
func (s *Service) receivedInvitesCaller(ctx context.Context) (core.Identity, string, error) {
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return core.Identity{}, "", err
	}
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return core.Identity{}, "", err
	}
	if s.Store == nil {
		return core.Identity{}, "", ErrMembersUnavailable
	}
	id, ok := core.IdentityFrom(ctx)
	if !ok {
		return core.Identity{}, "", core.ErrForbidden
	}
	email, err := s.inviteeEmail(ctx, id)
	return id, email, err
}

// inviters resolves the inviters of invites, email and name, in one identity
// batch; a miss (or an invite with no inviter) leaves both out.
func (s *Service) inviters(ctx context.Context, subjects []string) map[string]IdentityAttrs {
	subjects = slices.DeleteFunc(slices.Clone(subjects), func(subject string) bool { return subject == "" })
	if s.Identities == nil || len(subjects) == 0 {
		return nil
	}
	return s.Identities.LookupIdentities(ctx, subjects)
}

// ListReceivedInvites lists the pending workspace invites addressed to the
// caller's email, oldest first, as Render's dialog reads user.teamInvites
// (w10/m1104). Reading them joins nothing.
func (s *Service) ListReceivedInvites(ctx context.Context) ([]ReceivedInviteView, error) {
	_, email, err := s.receivedInvitesCaller(ctx)
	if err != nil {
		return nil, err
	}
	if email == "" {
		return []ReceivedInviteView{}, nil
	}
	invs, err := s.Store.PendingInvitesForEmail(ctx, email)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	inviters := make([]string, 0, len(invs))
	for _, inv := range invs {
		inviters = append(inviters, inv.InvitedBy)
	}
	found := s.inviters(ctx, inviters)
	out := make([]ReceivedInviteView, 0, len(invs))
	for _, inv := range invs {
		tenant, err := s.Store.GetTenant(ctx, inv.TenantID)
		if errors.Is(err, store.ErrNotFound) {
			continue // deleted since the read
		}
		if err != nil {
			return nil, mapStoreErr(err)
		}
		inviter := found[inv.InvitedBy]
		out = append(out, ReceivedInviteView{
			ID: inv.ID, WorkspaceID: inv.TenantID, WorkspaceName: tenant.Label(), Role: wireRole(inv.Role),
			InviterEmail: inviter.Email, InviterName: inviter.Name, ExpiresAt: rfc3339(inv.ExpiresAt), CreatedAt: rfc3339(inv.CreatedAt),
		})
	}
	return out, nil
}

// AcceptInvite joins the CALLER to the workspace an invite names, by the token
// its email carried or by its id from their pending invites, when the invite
// was sent to the caller's verified email (w10/m1104). As on Render, the
// invitee's click is the only way in: signing in redeems nothing, and an
// account signed in with another email is refused INVITE_EMAIL_MISMATCH with
// Render's sentence, so a forwarded or leaked link no longer lets anyone else
// join; by id it is refused INVITE_INVALID, as an id that names nothing. The
// gate is "an authenticated, onboarded caller", not membership of the joined
// workspace, which is what's being established. Plan/seat guards run at
// redemption in the store.
func (s *Service) AcceptInvite(ctx context.Context, ref InviteRef) (AcceptedInviteView, error) {
	// Redeeming an invite establishes a durable workspace membership that
	// outlives the caller's credential; a workspace-bound API key or a
	// delegated third-party OAuth token may not join a workspace (w34-routine/044,
	// round 24 H-1).
	id, email, err := s.receivedInvitesCaller(ctx)
	if err != nil {
		return AcceptedInviteView{}, err
	}
	if ref, err = inviteRef(ref); err != nil {
		return AcceptedInviteView{}, err
	}
	inv, err := s.Store.AcceptInvite(ctx, ref, id.Subject, email)
	if err != nil {
		return AcceptedInviteView{}, mapAcceptInviteErr(err)
	}
	settleErr := s.settleJoinedRole(ctx, inv.TenantID, id.Subject, inv.Role)
	if settleErr != nil {
		// The membership and its reconciliation row committed atomically. Surface
		// the degraded state explicitly while the background worker retries; the
		// caller must never infer that OpenFGA already reflects the returned role.
		log.Printf("members: reconciling %s on workspace %s to %s: %v", inv.Role, inv.TenantID, id.Subject, settleErr)
	}
	s.recordAccepted(ctx, inv, id)
	s.joinedOrganization(ctx, inv, id)
	view := AcceptedInviteView{WorkspaceID: inv.TenantID, Role: wireRole(inv.Role), AuthorizationPending: settleErr != nil}
	if tenant, err := s.Store.GetTenant(ctx, inv.TenantID); err == nil {
		view.WorkspaceName = tenant.Label()
	}
	return view, nil
}

// inviteRef trims a caller's invite reference and refuses one naming nothing.
// The token wins when both are given.
func inviteRef(ref InviteRef) (InviteRef, error) {
	if token := strings.TrimSpace(ref.Token); token != "" {
		return InviteRef{Token: token}, nil
	}
	if id := strings.TrimSpace(ref.ID); id != "" {
		return InviteRef{ID: id}, nil
	}
	return InviteRef{}, core.NewBadRequestError(InviteErrorInvalid, "missing invite token or id", nil)
}

func mapAcceptInviteErr(err error) error {
	switch {
	case errors.Is(err, store.ErrWorkspaceDeleting):
		return core.NewNotFoundError(InviteErrorInvalid, "the workspace this invite is for is being deleted", nil)
	case errors.Is(err, store.ErrNotFound):
		return core.NewNotFoundError(InviteErrorInvalid, "invite is invalid", nil)
	case errors.Is(err, store.ErrInviteEmailMismatch):
		return core.NewForbiddenError(InviteErrorEmailMismatch, InviteEmailMismatchMessage, nil)
	case errors.Is(err, store.ErrInviteAlreadyAccepted):
		return core.NewBadRequestError(InviteErrorAlreadyAccepted, "invite has already been accepted", nil)
	case errors.Is(err, store.ErrInviteExpired):
		return core.NewBadRequestError(InviteErrorExpired, "invite has expired", nil)
	case errors.Is(err, store.ErrInvitePlanLimit):
		return core.NewBadRequestError(InviteErrorPlanLimit, "the workspace plan cannot seat this invite", nil)
	case errors.Is(err, store.ErrGuestSingleWorkspace):
		return core.NewConflictError(core.CodeOrganizationGuestSingleWorkspace,
			"you are a Guest of this workspace's organization and already belong to one of its workspaces; ask an Owner to make you a Member", nil)
	default:
		return mapStoreErr(err)
	}
}

// recordAccepted writes the members.AcceptInvite audit row for an accepted
// invite; the caller is the accepting identity.
func (s *Service) recordAccepted(ctx context.Context, inv store.Invite, id core.Identity) {
	if s.Base == nil {
		return
	}
	core.RecordInviteAccepted(ctx, s.Base.Audit, s.Now(),
		inv.TenantID, inv.ID, inv.Email, inv.Role, id.Subject, id.CallerMethod())
}

// authorizeChangeRole is ChangeRole's head for adapters that must judge a
// raw argument (the GraphQL/MCP userId's presence) before calling it: it
// authorizes before the adapter judges anything, so an unauthorized caller
// reads the authz refusal, never a 400 naming the missing argument. The
// deferred audit keeps an allowed head silent (ChangeRole records the one
// row) while a denial is written at once under ChangeRole's verb. The
// checks run in ChangeRole's own order after its member resolution, which
// an empty member passes through unchanged.
func (s *Service) authorizeChangeRole(ctx context.Context, workspaceID, member string) error {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	_, err := s.AuthorizeWorkspaceTargetAs(ctx, core.AuditVerbMemberRoleChanged, core.RelCanManage, workspaceID, core.MemberTarget(member))
	return err
}

// authorizeRemove is Remove's head, for the same adapters and reason; see
// authorizeChangeRole.
func (s *Service) authorizeRemove(ctx context.Context, workspaceID, member string) error {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	_, err := s.AuthorizeWorkspaceTargetAs(ctx, core.AuditVerbMemberRemoved, core.RelCanManage, workspaceID, core.MemberTarget(member))
	return err
}

// ChangeRole changes an existing member's role. Admin-only. Refuses demoting the
// last admin (a workspace nobody can administer). No-op when the role is
// unchanged. Writes the row (source of truth) then reconciles OpenFGA: revokes
// the old relation, grants the new — so the auth gate follows the row, failing
// CLOSED on a partial demotion (round-19 #3).
func (s *Service) ChangeRole(ctx context.Context, workspaceID, member, role string) (MemberView, error) {
	subject, rerr := s.resolveMember(ctx, member)
	if rerr != nil {
		return MemberView{}, rerr
	}
	// Deferred allowed-write recording: the success row carries the typed
	// old→new role pair (RecordMemberRoleChanged), which isn't known until the
	// member is fetched — a refused change (bad role, plan gate, last admin)
	// leaves only the denial/attempt trail. Denials record immediately, with
	// the member target the caller asked to change.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// A role change writes a membership that outlives the caller's credential
	// (a promotion to admin is a durable administrator), so a delegated
	// third-party OAuth token may not make one (round 24, H-1). A bex API key
	// with a recorded creator may, as Render's key with "Update member roles
	// and remove members" does (w9/116): it acts for the person who minted it,
	// capped at their current role (keyCreatorRole below, and the ceiling on
	// every relation check), so it re-roles only as that person could.
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return MemberView{}, err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, workspaceID, core.MemberTarget(subject))
	if err != nil {
		return MemberView{}, err
	}
	// round-5 finding 4: a role change (including self-promotion back to admin)
	// writes a durable membership tuple, so re-assert can_manage uncached — a
	// caller demoted within the last PositiveTTL must not ride a stale positive.
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
		return MemberView{}, err
	}
	// round-19 #3: a fresh check still reads OpenFGA's UNION of role tuples, so
	// a caller whose own demotion has not converged yet answers can_manage from
	// the stale higher tuple. Refuse while the caller's reconciliation is
	// pending — this is the re-promotion path that ordering alone cannot close.
	if err := s.guardCallerRoleSettled(ctx, workspaceID); err != nil {
		return MemberView{}, err
	}
	// An admin may change their own role, as on Render (w10/m1106: its role
	// dialog takes the signed-in member's own row, "Update your role to …").
	// The last admin is refused below, like any demotion of the last admin.
	if s.Store == nil {
		return MemberView{}, ErrMembersUnavailable
	}
	// An API key re-roles its creator as the creator re-roles themselves.
	creatorRole, err := s.keyCreatorRole(ctx, workspaceID, subject, nil)
	if err != nil {
		return MemberView{}, err
	}
	role, ok := canonicalRole(role)
	if !ok {
		return MemberView{}, fmt.Errorf("%w: role must be one of %s", core.ErrBadRequest, strings.Join(Roles, "|"))
	}
	m, err := s.Store.GetTenantMember(ctx, workspaceID, subject)
	if err != nil {
		return MemberView{}, mapStoreErr(err)
	}
	if err := guardMachine(m); err != nil {
		return MemberView{}, err
	}
	if err := guardKeyCreatorRole(creatorRole, m.Role, role); err != nil {
		return MemberView{}, err
	}
	if m.Role == role {
		// Already at the target role in the row — but a prior partial failure may
		// have left OpenFGA out of sync. Converge to the EXACT role rather than
		// only repairing the grant (codex round-4 #4): the row is committed before
		// the tuple writes below, so a failed REVOKE strands the old, possibly
		// HIGHER, role tuple and lands every retry here. A grant-only repair could
		// never remove it, and the model ORs the five role relations, so a
		// downgraded admin would stay admin forever. The keys and the end of the
		// turns may have failed the first time as well. No audit row — nothing
		// changed.
		if err := withMembershipLock(ctx, s.Store, workspaceID, func(ctx context.Context) error {
			if _, queue := s.Store.(RoleReconciliationStore); !queue && (s.Base == nil || s.Base.Authz == nil) {
				// Authz off: a missing tuple can't be told from a present one.
				return s.endTurnsWithoutCreate(ctx, workspaceID, subject, role)
			}
			return s.settleRole(ctx, workspaceID, subject, "", role)
		}); err != nil {
			return MemberView{}, err
		}
		return s.mutatedMemberView(ctx, workspaceID, m)
	}
	tenant, err := s.Store.GetTenant(ctx, workspaceID)
	if err != nil {
		return MemberView{}, mapStoreErr(err)
	}
	if err := guardPlanRole(tenant.Plan, role); err != nil {
		return MemberView{}, err
	}
	if role == "billing" {
		if err := s.guardOrganizationBilling(ctx, tenant, subject); err != nil {
			return MemberView{}, err
		}
	}
	if err := s.guardLastAdmin(ctx, workspaceID, subject, m.Role, role, lastAdminRoleChange); err != nil {
		return MemberView{}, err
	}
	// The row and OpenFGA change under one hold of the workspace's lock, so
	// another change to this member comes before both or after both.
	changed := false
	err = withMembershipLock(ctx, s.Store, workspaceID, func(ctx context.Context) error {
		if err := s.Store.UpdateMemberRole(ctx, workspaceID, subject, role); err != nil {
			return mapLastAdminErr(err, lastAdminRoleChange)
		}
		changed = true
		return s.settleRole(ctx, workspaceID, subject, m.Role, role)
	})
	if changed {
		if m.Role == "admin" {
			// A demoted creator's binding ended with the row (w5/m372).
			s.invalidateResolution(subject, workspaceID)
		}
		// Even if settling failed: the change stands, and the repair applies it.
		s.RecordMemberRoleChanged(ctx, workspaceID, subject, m.Role, role)
	}
	if err != nil {
		return MemberView{}, err
	}
	m.Role = role
	return s.mutatedMemberView(ctx, workspaceID, m)
}

// endTurnsWithoutCreate ends the member's running agent turns when role may
// start none (can_create: Admin and Developer). Only their turns end: the
// sessions stay, and colleagues' turns go on.
func (s *Service) endTurnsWithoutCreate(ctx context.Context, workspaceID, subject, role string) error {
	if role == "admin" || role == "developer" {
		return nil
	}
	return endMemberTurns(ctx, s.Sessions, workspaceID, []string{subject})
}

// roleSettleTimeout bounds what one caller does to OpenFGA while it holds a
// workspace's lock, once it has it. Meanwhile the workspace's other membership
// writes wait and then answer 503 (WithMembershipLock), and a process holds
// only two such locks, whatever the workspace. A healthy OpenFGA takes
// milliseconds. What does not finish stays queued for the repair, and an exit
// keeps the membership for the retry.
const roleSettleTimeout = 15 * time.Second

// withMembershipLock runs fn holding the workspace's lock in st. Whatever reads
// a member's role to write it to OpenFGA does both inside, and so does an exit
// from its first revoke to the end of the row. So OpenFGA ends at the role of
// the later of two changes made at the same moment, and at none for a person
// who is no longer a member. A store without the role queue has no lock either.
func withMembershipLock(ctx context.Context, st any, workspaceID string, fn func(context.Context) error) error {
	queue, ok := st.(RoleReconciliationStore)
	if !ok {
		return fn(ctx)
	}
	return queue.WithMembershipLock(ctx, workspaceID, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, roleSettleTimeout)
		defer cancel()
		return fn(ctx)
	})
}

// settleJoinedRole settles the role of a membership that an accepted invite or
// an org join has just committed. Those cannot commit under a lock taken here:
// they take the person's own lock first.
func (s *Service) settleJoinedRole(ctx context.Context, workspaceID, subject, role string) error {
	return withMembershipLock(ctx, s.Store, workspaceID, func(ctx context.Context) error {
		return s.settleRole(ctx, workspaceID, subject, "", role)
	})
}

// settleRole brings OpenFGA to the role subject's membership has now, and that
// of the API keys they made in the workspace, and takes both off the queue. The
// caller holds the workspace's lock (withMembershipLock). role is what it
// wrote, for a store that cannot say what the membership has, and prior the
// role it replaced, "" when not known. A membership that has ended meanwhile
// gets nothing back.
func (s *Service) settleRole(ctx context.Context, workspaceID, subject, prior, role string) error {
	if queue, ok := s.Store.(RoleReconciliationStore); ok {
		current, _, err := queue.MembershipRole(ctx, workspaceID, subject)
		if err != nil || current == "" {
			return err
		}
		role = current
	}
	// The keys took the new role in the member's own transaction (w9/m481).
	// Converge them BEFORE the member's own tuples, so on a demotion no key
	// keeps the old role longer than its creator does.
	s.settleCreatorKeys(ctx, workspaceID, subject)
	return s.applyRole(ctx, workspaceID, subject, prior, role)
}

// applyRole writes role, which subject's membership has, to OpenFGA, ends the
// turns that role may not start, and only then takes it off the queue, so that
// a failure of either is retried by the repair. Nobody needs to know here
// whether the member could start turns before: one who could not has none
// running. The caller holds the workspace's lock.
//
// round-19 #3: a known prior role is REVOKED before role is granted, and a
// failure ends there. The model ORs role relations, so grant-then-revoke could
// leave a demoted member holding BOTH tuples on a revoke failure — the union
// keeps the higher authority effective until the repair converges. Revoke-first
// fails closed instead: a grant failure strands the member with NO tuple
// (under-privileged, repaired from the queue), and a revoke failure leaves
// exactly the pre-request state (never a new union of old+new).
func (s *Service) applyRole(ctx context.Context, workspaceID, subject, prior, role string) error {
	fga := "user:" + subject
	var err error
	if prior == "" || prior == role {
		err = s.reconcileExactRole(ctx, workspaceID, fga, role)
	} else if err = s.revokeHeldRoles(ctx, workspaceID, fga, prior, role); err != nil {
		err = fmt.Errorf("workspace %s: revoking prior role %q: %w", workspaceID, prior, err)
	} else if err = s.grantRole(ctx, workspaceID, fga, role); err != nil {
		err = fmt.Errorf("workspace %s: granting role %q: %w", workspaceID, role, err)
	}
	if err == nil {
		err = s.endTurnsWithoutCreate(ctx, workspaceID, subject, role)
	}
	if err != nil {
		if saveErr := s.failQueuedRole(ctx, workspaceID, subject, role, err); saveErr != nil {
			return errors.Join(err, fmt.Errorf("record role reconciliation failure: %w", saveErr))
		}
		return err
	}
	return s.completeQueuedRole(ctx, workspaceID, subject, role)
}

// settleCreatorKeys converges each API key creator minted in tenantID to the
// role its row now holds, as a member's is. A failure is logged, never
// returned: the committed intent stays queued for RunRoleReconciler, and until
// it converges core's request-time key ceiling holds the key to its creator's
// own decision (w9/m481), so the member's role change itself has landed. The
// caller holds the workspace's lock.
func (s *Service) settleCreatorKeys(ctx context.Context, tenantID, creator string) {
	keys, ok := s.Store.(KeyBindingStore)
	if !ok {
		return
	}
	bound, err := keys.CreatorKeyBindings(ctx, tenantID, creator)
	if err != nil {
		log.Printf("members: list %s's API keys in %s: %v (left to the role reconciler)", creator, tenantID, err)
		return
	}
	for _, key := range bound {
		if err := s.applyRole(ctx, tenantID, key.Subject, "", key.Role); err != nil {
			log.Printf("members: re-seat API key %s at %s in %s: %v (left to the role reconciler)", key.Subject, key.Role, tenantID, err)
		}
	}
}

func (s *Service) completeQueuedRole(ctx context.Context, tenantID, subject, role string) error {
	if queue, ok := s.Store.(RoleReconciliationStore); ok {
		if err := queue.CompleteRoleReconciliation(ctx, tenantID, subject, role); err != nil {
			return fmt.Errorf("acknowledge role reconciliation: %w", err)
		}
	}
	return nil
}

func (s *Service) failQueuedRole(ctx context.Context, tenantID, subject, role string, reconcileErr error) error {
	if queue, ok := s.Store.(RoleReconciliationStore); ok {
		return queue.FailRoleReconciliation(ctx, tenantID, subject, role, reconcileErr.Error())
	}
	return nil
}

// ReconcilePendingRoles claims and repairs one bounded batch of durable role
// intents. Claim leases plus conditional acknowledgement make this safe across
// multiple bex-api replicas and crashes between the OpenFGA write and DB ack.
//
// A claim says only whose role to look at: by a row's turn in the batch the
// role may have changed again or the membership ended (repairQueuedRole).
func (s *Service) reconcilePendingRoles(ctx context.Context, limit int) error {
	queue, ok := s.Store.(RoleReconciliationStore)
	if !ok {
		return nil
	}
	rows, err := queue.ClaimRoleReconciliations(ctx, limit)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.repairQueuedRole(ctx, queue, row.TenantID, row.Subject); err != nil {
			log.Printf("members: queued role reconciliation %s/%s=%s: %v", row.TenantID, row.Subject, row.Role, err)
			if errors.Is(err, context.Canceled) {
				return err
			}
			continue
		}
	}
	return nil
}

// repairQueuedRole applies the role still queued for subject, if one is: one
// that a change has settled or an exit has withdrawn (endRole) is applied no
// more.
func (s *Service) repairQueuedRole(ctx context.Context, queue RoleReconciliationStore, tenantID, subject string) error {
	return withMembershipLock(ctx, queue, tenantID, func(ctx context.Context) error {
		role, queued, err := queue.MembershipRole(ctx, tenantID, subject)
		if err != nil || !queued {
			return err
		}
		return s.applyRole(ctx, tenantID, subject, "", role)
	})
}

// endRole ends the role of a member who is leaving: revoke drops their role
// tuples, and once it has, a role still queued for them leaves the queue, so
// the repair does not give it back if the rest of the exit fails. A failed
// revoke keeps the queued role for the retry. The caller holds the workspace's
// lock.
func endRole(ctx context.Context, st any, workspaceID, subject string, revoke func(context.Context) error) error {
	if err := revoke(ctx); err != nil {
		return err
	}
	queue, ok := st.(RoleReconciliationStore)
	if !ok {
		return nil
	}
	role, queued, err := queue.MembershipRole(ctx, workspaceID, subject)
	if err != nil || !queued {
		return err
	}
	return queue.CompleteRoleReconciliation(ctx, workspaceID, subject, role)
}

// RunRoleReconciler continuously drains the membership-role outbox.
func (s *Service) RunRoleReconciler(ctx context.Context) {
	if _, ok := s.Store.(RoleReconciliationStore); !ok {
		return
	}
	core.Poll(ctx, "members: role reconciliation sweep", 15*time.Second,
		func(ctx context.Context) error { return s.reconcilePendingRoles(ctx, 100) })
}

// Remove drops a member from a workspace: the row then its OpenFGA tuple.
// Admin-only. Refuses removing the last admin. The revoke is best-effort (an
// already-gone tuple is not an error), so a retried remove completes.
func (s *Service) Remove(ctx context.Context, workspaceID, member string) error {
	subject, rerr := s.resolveMember(ctx, member)
	if rerr != nil {
		return rerr
	}
	// Deferred allowed-write recording (w2/m163): the success row carries how
	// many API keys the removal revoked, which is not known until the disposal
	// has actually run. A refused or failed removal must leave only the
	// denial/attempt trail — never a row claiming it revoked credentials it did
	// not touch. Denials still record immediately, with the member target.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// The class gate ChangeRole takes (ADR012 §7): an attributed API key removes
	// members as Render's key does; an app a person connected does not.
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, workspaceID, core.MemberTarget(subject))
	if err != nil {
		return err
	}
	// codex round-8 #8: removing a member revokes their access irreversibly —
	// re-assert can_manage uncached (the Invite/ChangeRole pattern) so a caller
	// demoted or revoked inside PositiveTTL cannot drop one last member.
	if err := s.AuthorizeFreshOn(ctx, core.RelCanManage, core.WorkspaceObject(workspaceID)); err != nil {
		return err
	}
	// round-19 #3: the members can_manage verbs fail closed while the caller's
	// own role reconciliation is pending (see ChangeRole).
	if err := s.guardCallerRoleSettled(ctx, workspaceID); err != nil {
		return err
	}
	// w5/m101: acting on yourself is not managing a teammate. Checked before any
	// store read — it needs only the caller's identity.
	if err := guardSelf(ctx, subject, ErrorCannotRemoveSelf,
		"you cannot remove yourself from a workspace; leave the workspace instead"); err != nil {
		return err
	}
	if s.Store == nil {
		return ErrMembersUnavailable
	}
	creatorRole, err := s.keyCreatorRole(ctx, workspaceID, subject, core.NewConflictError(ErrorCannotRemoveSelf,
		"an API key cannot remove its creator from a workspace; its creator can leave the workspace instead", nil))
	if err != nil {
		return err
	}
	m, err := s.Store.GetTenantMember(ctx, workspaceID, subject)
	if err != nil {
		return mapStoreErr(err)
	}
	if err := guardMachine(m); err != nil {
		return err
	}
	if err := guardKeyCreatorRole(creatorRole, m.Role, m.Role); err != nil {
		return err
	}
	if err := s.guardLastAdmin(ctx, workspaceID, subject, m.Role, "", lastAdminRemove); err != nil {
		return err
	}
	revokedKeys, err := s.endMembership(ctx, workspaceID, subject, lastAdminRemove)
	if err != nil {
		return err
	}
	s.RecordMemberRemoved(ctx, workspaceID, subject, revokedKeys)
	return nil
}

// endMembership is the teardown both exits share — an admin removing a member
// (Remove) and a member leaving (LeaveWorkspace). Only the authorization and
// the guards differ between those two; the teardown must not, so it lives once.
// It returns how many API keys it revoked, for the audit row.
//
// The ORDER is the load-bearing part, and it is fail-closed at every step.
// Steps 2 to 4 are one hold of the workspace's lock, so a change to this member
// that arrives meanwhile finds no membership and grants nothing.
//
//  1. Dispose the member's machine credentials FIRST (w2/m163). If key teardown
//     fails, nothing else has happened yet, the member is still a member, and a
//     retry re-runs the whole thing. The reverse order strands exactly the hole
//     that milestone closed — membership gone, key still authorizing — and the
//     retry could no longer find the member to fix it.
//  2. Revoke the role BEFORE deleting the row (F7): every role tuple they hold,
//     since a change still queued can have left one the row does not name, and
//     the queued role with them (endRole). The last-admin rule is asked again
//     first: another exit may have come in between, and a refusal after the
//     revoke would leave the last admin no role. The model ORs roles, so a
//     surviving tuple keeps the departed member authorized; and revoking first leaves a
//     fail-closed intermediate on partial failure (row present, no privilege)
//     that a retry converges — whereas deleting the row first would strand a
//     stale tuple the retry can no longer reach (the member is gone,
//     GetTenantMember 404s). The revoke error is SURFACED, not discarded.
//     Then end the agent turns the member started here, directly or through
//     the keys step 1 revoked, on their own sessions and on colleagues' (the
//     rule a demotion follows, endTurnsWithoutCreate): a running turn keeps
//     minting credentials. After the keys and the role, so neither can start
//     another; before the row, so a failure leaves a member a retry can find.
//     (A retry no longer knows the revoked keys' ids, which only a turn from
//     before turns named their member carries; the end fails only on a
//     database error.)
//  3. Delete the row. For the workspace's creator the store ends the
//     onboarding binding in the same transaction (w5/m372).
//  4. For an admin, revoke the admin tuple once more. Onboarding re-grants a
//     bound creator's admin tuple, and may have done so between step 2 and the
//     commit that ended the binding; it re-checks the binding after a grant, so
//     a grant after the commit takes itself back, and this covers one before.
//     Onboarding takes no lock. This step is still under ours, so a person who
//     is invited again at once keeps their new role.
//     Best effort: the membership has ended, so a failure is logged.
//  5. Evict the subject's cached workspace resolution (invalidateResolution).
func (s *Service) endMembership(ctx context.Context, workspaceID, subject, lastAdmin string) (int, error) {
	revokedKeys, err := s.disposeMemberKeys(ctx, workspaceID, subject)
	if err != nil {
		return 0, err
	}
	if err := withMembershipLock(ctx, s.Store, workspaceID, func(ctx context.Context) error {
		m, err := s.Store.GetTenantMember(ctx, workspaceID, subject)
		if err != nil {
			return mapStoreErr(err)
		}
		if err := s.guardLastAdmin(ctx, workspaceID, subject, m.Role, "", lastAdmin); err != nil {
			return err
		}
		if err := endRole(ctx, s.Store, workspaceID, subject, func(ctx context.Context) error {
			return s.revokeHeldRoles(ctx, workspaceID, "user:"+subject, m.Role, "")
		}); err != nil {
			return err
		}
		if err := endMemberTurns(ctx, s.Sessions, workspaceID, append([]string{subject}, revokedKeys...)); err != nil {
			return err
		}
		if err := s.Store.RemoveMember(ctx, workspaceID, subject); err != nil {
			return mapLastAdminErr(err, lastAdmin)
		}
		if m.Role == "admin" {
			s.revokeRegrantedAdmin(ctx, workspaceID, subject)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	s.invalidateResolution(subject, workspaceID)
	return len(revokedKeys), nil
}

// LeaveWorkspace removes the CALLER's own membership from a workspace — the
// deliberate exit that w5/m101's CANNOT_REMOVE_SELF refusal points at. It takes
// no subject argument at all: the subject is the caller's identity, so there is
// no shape of this call that can remove somebody else.
//
// Authorization is self-scoped rather than can_manage (the AcceptInvite
// precedent): leaving is not managing a teammate, so any member of the
// workspace may do it — can_view is what every role holds, and the membership
// row fetch below is what actually proves membership. The one refusal is the
// last-admin floor: the last human admin cannot leave (nobody could administer
// the workspace afterwards). The workspace's creator leaves like any admin, as
// on Render (w5/m372); the store ends their onboarding binding with the row.
//
// The end state is Remove's, reached the same fail-closed way: dispose the
// caller's API keys in this workspace (w2/m163 — a credential must not outlive
// the membership that justified it, whichever exit was taken), then revoke the
// role tuple, then end the agent turns the caller started here, then delete the
// row, then evict the caller's cached workspace resolution so their very next
// request does not answer from a membership that no longer exists.
func (s *Service) LeaveWorkspace(ctx context.Context, workspaceID string) error {
	// Deferred allowed-write recording, like Remove: the success row carries the
	// revoked-key count, which is not known until the disposal has run.
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	// Exempt from the workspace's two-factor requirement (w22/m402): a member
	// it blocks can still leave rather than enroll.
	ctx = core.WithTwoFactorExempt(ctx)
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return core.ErrForbidden
	}
	// A person leaves for themselves, by a session or a platform client; no
	// API key reaches the verb and no connected app does (ADR012 §7).
	if err := s.AuthorizeMintClass(ctx); err != nil {
		return err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanView, workspaceID, core.MemberTarget(id.Subject))
	if err != nil {
		return err
	}
	if s.Store == nil {
		return ErrMembersUnavailable
	}
	m, err := s.Store.GetTenantMember(ctx, workspaceID, id.Subject)
	if err != nil {
		return mapStoreErr(err)
	}
	// The mint gate already refuses an API key, whose binding ends only where
	// the key is managed; this holds the row to the same rule.
	if err := guardMachine(m); err != nil {
		return err
	}
	if err := s.guardLastAdmin(ctx, workspaceID, id.Subject, m.Role, "", lastAdminLeave); err != nil {
		return err
	}
	revokedKeys, err := s.endMembership(ctx, workspaceID, id.Subject, lastAdminLeave)
	if err != nil {
		return err
	}
	s.RecordMemberLeft(ctx, workspaceID, id.Subject, revokedKeys)
	return nil
}

// revokeRegrantedAdmin is endMembership's step 4. It checks first, so the
// usual case (no tuple came back) writes nothing.
func (s *Service) revokeRegrantedAdmin(ctx context.Context, workspaceID, subject string) {
	fga := "user:" + subject
	if s.Base != nil && s.Base.Authz != nil {
		if held, err := s.checkRoleFresh(ctx, fga, "admin", workspaceID); err == nil && !held {
			return
		}
	}
	if err := s.revokeRoleErr(ctx, workspaceID, fga, "admin"); err != nil {
		log.Printf("members: membership of %s in %s ended; revoking a re-granted admin tuple: %v", subject, workspaceID, err)
	}
}

// invalidateResolution evicts a subject's cached workspace resolution and
// their cached membership in a workspace whose membership just ended or
// changed, so their next request re-resolves instead of riding a positive for
// the rest of core.PositiveTTL. A removed or demoted creator's cached
// resolution named this workspace as theirs; re-resolving lands them in a
// fresh personal workspace (w5/m372).
// The m13 finding is the failure this avoids: after a self-delete the
// dashboard's workspace switcher went blank for up to 30s because the stale
// entry still resolved to a workspace the caller no longer belonged to.
// OpenFGA remains the authorization gate either way — the revoked tuple denies
// the verbs; this is about resolving to the RIGHT workspace promptly.
func (s *Service) invalidateResolution(subject, workspaceID string) {
	if s.Base == nil || s.Base.Workspace == nil {
		return
	}
	if inv, ok := s.Base.Workspace.(interface{ InvalidateTenant(string) }); ok {
		inv.InvalidateTenant(subject)
	}
	if inv, ok := s.Base.Workspace.(interface{ InvalidateMembership(string, string) }); ok {
		inv.InvalidateMembership(subject, workspaceID)
	}
}

// AccountMemberStore is the deletion-specific store operation that rechecks
// another admin under the membership advisory lock and clears a surviving
// workspace's onboarding owner binding. *store.PGStore satisfies it.
type AccountMemberStore interface {
	GetTenantMember(context.Context, string, string) (store.TenantMember, error)
	RemoveAccountMember(context.Context, string, string) error
}

// disposeMemberKeys revokes the machine credentials `subject` created in
// `workspaceID` — the w2/m163 rule, applied by every path that ends a
// membership. It returns the revoked key ids for the audit row.
//
// Nil Keys means no key registry is configured (no Hydra ⇒ no keys can exist),
// which is the one case where doing nothing is the truth. Anything else — a
// listing failure, a failed unbind, a failed Hydra delete — is SURFACED, so a
// removal never reports success over a credential it did not manage to kill.
func (s *Service) disposeMemberKeys(ctx context.Context, workspaceID, subject string) ([]string, error) {
	if s.Keys == nil {
		return nil, nil
	}
	revoked, err := s.Keys.CleanupSubjectInWorkspace(ctx, subject, workspaceID)
	if err != nil {
		return revoked, fmt.Errorf("revoke %s's API keys in workspace %s: %w", subject, workspaceID, err)
	}
	return revoked, nil
}

// AccountOffboarder is the trusted accounts-worker adapter. It preserves the
// public Remove verb's fail-closed order (OpenFGA first, row second) without
// pretending a background worker is an authenticated workspace admin.
//
// It deliberately does NOT dispose of keys (w2/m163 t003): the account worker
// has already run apikeys CleanupSubject globally by subject before it reaches
// per-workspace offboarding (accounts.Service.process), so repeating it here
// would be a second pass over an empty set — harmless but misleading about
// where the rule lives. The enumeration test in members_test.go pins that all
// three exits converge on the same end state by different routes.
type AccountOffboarder struct {
	Store     AccountMemberStore
	Revoker   RoleRevoker
	Workspace core.WorkspaceResolver
	// Sessions ends the deleting account's agent turns in a workspace that
	// survives it, as a membership exit does. The account's keys were disposed
	// of before this runs, and a turn a key started names the account.
	Sessions MemberTurnEnder
}

func (a AccountOffboarder) Remove(ctx context.Context, workspaceID, subject string) error {
	if a.Store == nil {
		return ErrMembersUnavailable
	}
	_, err := a.Store.GetTenantMember(ctx, workspaceID, subject)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return mapStoreErr(err)
	}
	// One hold of the workspace's lock, as endMembership's steps 2 and 3.
	if err := withMembershipLock(ctx, a.Store, workspaceID, func(ctx context.Context) error {
		if a.Revoker != nil {
			// Every role, as endMembership does: a queued change can have left a
			// tuple the row does not name, and one that is not there is no error.
			if err := endRole(ctx, a.Store, workspaceID, subject, func(ctx context.Context) error {
				for _, role := range Roles {
					if err := a.Revoker.RevokeWorkspaceMember(ctx, workspaceID, "user:"+subject, role); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return fmt.Errorf("revoke %s from workspace %s: %w", subject, workspaceID, err)
			}
		}
		if err := endMemberTurns(ctx, a.Sessions, workspaceID, []string{subject}); err != nil {
			return err
		}
		if err := a.Store.RemoveAccountMember(ctx, workspaceID, subject); err != nil {
			return mapStoreErr(err)
		}
		return nil
	}); err != nil {
		return err
	}
	// Both caches, as invalidateResolution evicts on every other exit: the
	// tenant resolution and the positive membership entry, or IsMember
	// keeps answering true for this workspace for the rest of the TTL.
	if inv, ok := a.Workspace.(interface{ InvalidateTenant(string) }); ok {
		inv.InvalidateTenant(subject)
	}
	if inv, ok := a.Workspace.(interface{ InvalidateMembership(string, string) }); ok {
		inv.InvalidateMembership(subject, workspaceID)
	}
	return nil
}

// endMemberTurns ends the running agent turns starters (a member and, on an
// exit, their keys) started in workspaceID, on their own sessions and on
// colleagues'. A nil ender means agent sessions are not wired.
func endMemberTurns(ctx context.Context, e MemberTurnEnder, workspaceID string, starters []string) error {
	if e == nil {
		return nil
	}
	if err := e.EndMemberTurns(ctx, workspaceID, starters); err != nil {
		return fmt.Errorf("end the agent turns %s started in workspace %s: %w", starters[0], workspaceID, err)
	}
	return nil
}

// RevokeInvite deletes a pending invite before it's redeemed. Admin-only, for
// the callers Remove admits: an attributed API key, never a connected app.
func (s *Service) RevokeInvite(ctx context.Context, workspaceID, inviteID string) error {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	workspaceID, err := s.AuthorizeWorkspaceTarget(ctx, core.RelCanManage, workspaceID, core.InviteTarget(inviteID))
	if err != nil {
		return err
	}
	// round-19 #3: the members can_manage verbs fail closed while the caller's
	// own role reconciliation is pending (see ChangeRole).
	if err := s.guardCallerRoleSettled(ctx, workspaceID); err != nil {
		return err
	}
	if s.Store == nil {
		return ErrMembersUnavailable
	}
	if err := s.Store.DeleteInvite(ctx, workspaceID, inviteID); err != nil {
		return mapStoreErr(err)
	}
	return nil
}

// guardPlanRole refuses a role Render doesn't offer on the workspace's plan
// (Render's Team page role menus, w10/073: Hobby and Pro offer Admin and
// Developer; Contributor, Viewer, and Billing are Scale+) — the same rule
// ChangePlan's downgrade guard enforces in the other direction
// (internal/workspaces/service.go).
func guardPlanRole(plan, role string) error {
	if store.RoleAllowedOnPlan(plan, role) {
		return nil
	}
	lim := store.LimitsFor(plan)
	return core.NewPlanLimitError(
		fmt.Sprintf("the %s plan only allows roles %s", plan, strings.Join(lim.AllowedRoles, "|")),
		plan, 0,
	)
}

// guardMachine refuses a member verb aimed at an API key's binding. The key is
// managed where it was minted — the API-keys surface — so the refusal says so
// rather than leaving the caller to guess why a row they can see will not move.
func guardMachine(m store.TenantMember) error {
	if m.Kind != store.MemberKindMachine {
		return nil
	}
	return core.NewConflictError(ErrorMemberIsMachine,
		"that is an API key's workspace binding, not a member; manage it on the API keys page", nil)
}

// guardSelf refuses a member verb aimed at the caller's own subject: a
// removal, which Leave workspace replaces (w5/m102), and an org role change.
// A workspace role change is not refused (w10/m1106).
//
// Machine callers are subjects too (tenant_members holds Hydra client ids
// alongside Kratos identity ids), so an API key cannot drop its own binding
// through this surface either. The trusted background path —
// AccountOffboarder.Remove (ADR086) — never reaches here: it is a separate
// type with no caller identity on the context.
func guardSelf(ctx context.Context, subject, code, msg string) error {
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Subject != subject {
		return nil
	}
	return core.NewConflictError(code, msg, nil)
}

// keyCreatorRole holds a bex API key to the person who minted it in a
// manage-members verb (w9/116, docs/ADR024-members.md § An API key manages
// members as its creator). It returns the creator's current role in
// workspaceID, read from their row (the source of truth, uncached), or "" when
// the caller is not a bex API key. It refuses:
//
//   - the creator as the target, with selfRefusal when it is not nil: the key
//     acts for that person, so this is them acting on their own membership (a
//     removal would end the key with them). A role change passes nil: a key
//     re-roles its creator as its creator re-roles themselves (w10/m1106);
//   - a key with no recorded creator, or one whose creator is not a person in
//     this workspace (a key minted by a key, a creator who left): no person
//     stands behind it whose role could cap it;
//   - a creator whose own role change is still being applied (round-19 #3, as
//     guardCallerRoleSettled refuses the caller): their tuples may still say
//     the old, higher role.
//
// guardKeyCreatorRole then compares the roles. The relation checks already
// cap the key at its creator (core.keyCeiling); this is the same rule stated
// over roles, independent of the model.
func (s *Service) keyCreatorRole(ctx context.Context, workspaceID, subject string, selfRefusal error) (string, error) {
	creator, isKey, err := s.KeyCreator(ctx)
	if err != nil || !isKey {
		return "", err
	}
	if creator == subject && selfRefusal != nil {
		return "", selfRefusal
	}
	// A key with no recorded creator ("") has no row either.
	row, err := s.Store.GetTenantMember(ctx, workspaceID, creator)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return "", core.ErrForbidden
	case err != nil:
		return "", mapStoreErr(err)
	case row.Kind == store.MemberKindMachine:
		return "", core.ErrForbidden
	}
	if err := s.guardRoleSettled(ctx, workspaceID, creator, "the key creator's"); err != nil {
		return "", err
	}
	return row.Role, nil
}

// guardKeyCreatorRole refuses a key's member verb that reaches above its
// creator: setting a role the creator's does not cover, or acting on a member
// whose current role the creator's does not cover. creatorRole "" (not a key)
// passes. A Remove passes the member's role as both.
func guardKeyCreatorRole(creatorRole, memberRole, newRole string) error {
	if creatorRole == "" || (RoleWithin(memberRole, creatorRole) && RoleWithin(newRole, creatorRole)) {
		return nil
	}
	return core.NewForbiddenError(ErrorRoleAboveKeyCreator,
		"an API key cannot set a role above its creator's, or change a member whose role is above its creator's",
		map[string]any{"creatorRole": wireRole(creatorRole)})
}

// RoleWithin reports whether role grants nothing ceiling does not. The five
// roles' relations nest in two chains, viewer ⊂ contributor ⊂ developer ⊂
// admin and billing ⊂ admin (deploy/gitops/authz/model.fga). A Viewer is not
// within Billing since w9/m621: it reads events, deploys and metrics, which
// Billing does not. TestRoleWithinMatchesTheModel pins this to the model's
// grants.
func RoleWithin(role, ceiling string) bool {
	switch ceiling {
	case "admin":
		return slices.Contains(Roles, role)
	case "developer":
		return role == "developer" || role == "contributor" || role == "viewer"
	case "contributor":
		return role == "contributor" || role == "viewer"
	case "billing":
		return role == "billing"
	case "viewer":
		return role == "viewer"
	}
	return false
}

// The last-admin refusal's messages are Render's last-admin dialog
// (WorkspaceSettings bundle, read 2026-12-14 for w10/m1106): its title
// "Workspaces must have at least one admin", then the recovery for the verb
// it refused. Render's dialog names none for a removal.
const (
	lastAdminRemove     = "Workspaces must have at least one admin."
	lastAdminRoleChange = lastAdminRemove + " To update your role, first assign another member the admin role."
	lastAdminLeave      = lastAdminRemove + " To leave the workspace, first assign another member the admin role."
)

// errLastAdmin is minted once, for the service guard and the store backstop
// (mapLastAdminErr) alike, so the refusal reads the same whichever layer
// caught it. msg is one of the lastAdmin messages above.
func errLastAdmin(msg string) error {
	return core.NewBadRequestError(ErrorLastAdmin, msg, nil)
}

// guardLastAdmin refuses a change that would leave a workspace with zero admins:
// demoting (newRole != "admin") or removing (newRole == "") its only admin,
// with msg. A change that keeps or adds an admin is always allowed. It asks the
// store's own rule, so what it lets through the store refuses only when a race
// was lost.
func (s *Service) guardLastAdmin(ctx context.Context, workspaceID, subject, currentRole, newRole, msg string) error {
	if currentRole != "admin" || newRole == "admin" {
		return nil
	}
	remains, err := s.Store.OtherAdminRemains(ctx, workspaceID, subject)
	if err != nil {
		return err
	}
	if !remains {
		return errLastAdmin(msg)
	}
	return nil
}

// mapLastAdminErr is mapStoreErr for a write the store refuses as the last
// admin's (its in-transaction check, the backstop for a race the service guard
// lost), answering with the verb's msg as guardLastAdmin does.
func mapLastAdminErr(err error, msg string) error {
	if errors.Is(err, store.ErrLastAdmin) {
		return errLastAdmin(msg)
	}
	return mapStoreErr(err)
}

// grantRole writes a member's role tuple, skipping the write when it already
// exists — the same check-before-grant as tenancy.ensureGranted. A write that
// races the check is still accepted (authz.writeTuple ignores a duplicate), so
// a retried role change converges.
func (s *Service) grantRole(ctx context.Context, tenantID, subject, relation string) error {
	if s.Granter == nil {
		return nil
	}
	if s.Base != nil && s.Base.Authz != nil {
		if ok, err := s.checkRoleFresh(ctx, subject, relation, tenantID); err == nil && ok {
			return nil
		}
	}
	return s.Granter.GrantWorkspaceRole(ctx, tenantID, subject, relation)
}

// reconcileExactRole revokes every OTHER role tuple the subject currently holds
// and grants `role`, converging OpenFGA to a single role (subject is already
// FGA-prefixed, "user:<id>"). It backs the invite-redemption paths, where the
// caller does NOT know the member's prior role: the model ORs the five role
// relations, so redeeming an invite for an existing member must drop the old
// tuple or both stay effective (w1/m65 F7).
//
// round-19 #3: the revokes run BEFORE the grant, so a grant failure strands the
// subject with NO tuple (fail-closed, repaired by the outbox) rather than a
// union of old+new. A failed revoke does not skip the grant: granting the
// desired role never raises the union above what the un-revoked tuple already
// grants, and it keeps convergence moving — the surfaced error keeps the outbox
// row pending so the retry (plus the callers' pending-role veto) closes the
// window. Without a checker (OpenFGA off) it degrades to a bare grant —
// byte-identical to the pre-fix behavior — because role existence can't be
// probed to revoke precisely.
func (s *Service) reconcileExactRole(ctx context.Context, tenantID, subject, role string) error {
	err := s.revokeOtherRoles(ctx, tenantID, subject, role)
	if grantErr := s.grantRole(ctx, tenantID, subject, role); grantErr != nil {
		err = errors.Join(err, fmt.Errorf("grant %q: %w", role, grantErr))
	}
	return err
}

// revokeOtherRoles revokes every role tuple subject holds in tenantID except
// role's ("" keeps none). Without a checker it revokes nothing.
func (s *Service) revokeOtherRoles(ctx context.Context, tenantID, subject, role string) error {
	if s.Base == nil || s.Base.Authz == nil {
		return nil
	}
	var errs []error
	for _, other := range Roles {
		if other == role {
			continue
		}
		// Only skip a role tuple that is DEFINITIVELY absent (check-before-revoke):
		// keeps a no-op from masquerading as a failure and avoids asking OpenFGA to
		// delete a missing tuple. round-5 finding 16: a Check ERROR is NOT absence —
		// the old `err != nil || !ok` swallowed a transient failure and left a stale
		// higher-role tuple the OR-based model keeps effective. On an indeterminate
		// check, attempt the revoke (deleting an absent tuple is idempotent) and
		// surface any real error via errs so it isn't lost.
		ok, err := s.checkRoleFresh(ctx, subject, other, tenantID)
		if err == nil && !ok {
			continue
		}
		if err := s.revokeRoleErr(ctx, tenantID, subject, other); err != nil {
			errs = append(errs, fmt.Errorf("revoke %q: %w", other, err))
		}
	}
	return errors.Join(errs...)
}

// revokeHeldRoles revokes prior, the role the membership row gave, then every
// other role tuple subject still holds except keep's ("" keeps none): a change
// that was still queued can have left one the row does not name.
func (s *Service) revokeHeldRoles(ctx context.Context, tenantID, subject, prior, keep string) error {
	if err := s.revokeRoleErr(ctx, tenantID, subject, prior); err != nil {
		return err
	}
	return s.revokeOtherRoles(ctx, tenantID, subject, keep)
}

// guardCallerRoleSettled refuses a can_manage verb while the CALLER's own role
// reconciliation for this workspace is still pending (round-19 #3). The
// tenant_members row commits before the OpenFGA tuples converge, and the model
// ORs role relations, so a fresh check during that window can answer from the
// caller's OLD, possibly higher tuple — the exact path a demoted administrator
// would use to re-promote themselves (or invite a colluding admin) before the
// 15s reconciler catches up. Failing closed here is bounded: the synchronous
// path deletes the outbox row before returning, so this only fires while
// convergence genuinely has not finished. A store without the outbox (DB-less
// mode, narrow fakes) keeps its historical behavior; a caller with no identity
// (background sweeps) was already decided by the Authorize gate above.
func (s *Service) guardCallerRoleSettled(ctx context.Context, workspaceID string) error {
	id, ok := core.IdentityFrom(ctx)
	if !ok || id.Subject == "" {
		return nil
	}
	return s.guardRoleSettled(ctx, workspaceID, id.Subject, "your")
}

// guardRoleSettled refuses while subject's own role reconciliation in
// workspaceID is pending; whose names them in the refusal.
func (s *Service) guardRoleSettled(ctx context.Context, workspaceID, subject, whose string) error {
	queue, ok := s.Store.(RoleReconciliationStore)
	if !ok {
		return nil
	}
	pending, err := queue.HasPendingRoleReconciliation(ctx, workspaceID, subject)
	if err != nil {
		// Fail closed on the check itself: an unreadable outbox cannot vouch
		// that the subject's authorization has converged.
		return fmt.Errorf("workspace %s: check pending role reconciliation: %w", workspaceID, err)
	}
	if pending {
		return fmt.Errorf("%w: %s workspace role change is still being applied; retry shortly", core.ErrForbidden, whose)
	}
	return nil
}

func (s *Service) checkRoleFresh(ctx context.Context, subject, relation, tenantID string) (bool, error) {
	object := core.WorkspaceObject(tenantID)
	if fresh, ok := s.Base.Authz.(core.FreshChecker); ok {
		return fresh.CheckFresh(ctx, subject, relation, object)
	}
	return s.Base.Authz.Check(ctx, subject, relation, object)
}

// revokeRoleErr removes a member's role tuple, SURFACING the error (unlike the
// old best-effort revoke that discarded it, w1/m65 F7). No revoker => no-op
// success.
func (s *Service) revokeRoleErr(ctx context.Context, tenantID, subject, relation string) error {
	if s.Revoker == nil {
		return nil
	}
	return s.Revoker.RevokeWorkspaceMember(ctx, tenantID, subject, relation)
}

func (s *Service) inviteTTL() time.Duration {
	if s.InviteTTL > 0 {
		return s.InviteTTL
	}
	return DefaultInviteTTL
}

// newInviteToken mints an unguessable invite token (128 bits, hex). Entropy
// failure and short reads are fatal before CreateInvite/RefreshInvite: a blank
// or partially random bearer capability must never be stored or emailed.
func (s *Service) newInviteToken() (string, error) {
	reader := s.InviteRandom
	if reader == nil {
		reader = rand.Reader
	}
	var b [16]byte
	if _, err := io.ReadFull(reader, b[:]); err != nil {
		return "", fmt.Errorf("mint invite capability: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// mapStoreErr translates the store's error taxonomy into the kernel sentinels the
// adapters map to status codes — the same mapping the workspaces feature uses.
func mapStoreErr(err error) error {
	switch {
	case errors.Is(err, store.ErrWorkspaceDeleting):
		return core.NewNotFoundError(core.NotFoundCode, "this workspace is being deleted", nil)
	case errors.Is(err, store.ErrNotFound):
		return store.MapError(err)
	case errors.Is(err, store.ErrLastAdmin):
		return errLastAdmin(lastAdminRemove)
	case errors.Is(err, store.ErrConflict), errors.Is(err, store.ErrInvalid):
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	default:
		return err
	}
}
