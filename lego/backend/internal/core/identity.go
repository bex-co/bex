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

package core

import (
	"cmp"
	"context"
)

// The Identity.Method values the workspace two-factor check reads
// (docs/ADR012-auth.md §9a). Producers of the gateway's four methods and the
// two-factor consumers use these; other literals in the tree still spell them.
const (
	// MethodSession is a Kratos session, and the identity background work builds
	// to run as the member who started it.
	MethodSession = "session"
	// MethodOAuth2 is an OAuth2 access token: an API key (client_credentials,
	// not Human) or a human's token.
	MethodOAuth2 = "oauth2"
	// The identities the SSH gateway and bex-api authenticate themselves and
	// whose Subject is the user the key or ticket belongs to: a native SSH key
	// (nativessh), and a web shell, agent attach or sandbox exec ticket.
	MethodSSH         = "ssh"
	MethodShell       = "shell"
	MethodAgentAttach = "agent-attach"
	MethodSandboxExec = "sandbox-exec"
	// A sandbox run or file connect token redeemed outside the OAuth gate
	// (internal/sandbox): the Subject is the token's minter, whose method is
	// the identity's AuditMethod.
	MethodSandboxConnect     = "sandbox-connect"
	MethodSandboxFileConnect = "sandbox-file-connect"
	// MethodS3Key is a request SigV4-signed with an S3 access key (ADR112 D3).
	// Its Subject is the key's creator, so every decision is the creator's on
	// the key's own workspace; its AuditSubject is the key's id.
	MethodS3Key = "s3-key"
)

// Identity is the authenticated caller: an OAuth2 client (API key) validated by
// Hydra introspection or a Kratos identity validated by its session. Subject is
// Hydra's client_id/sub or the Kratos identity id — the tenant-scoping hook.
type Identity struct {
	Subject string
	Method  string // MethodOAuth2 | MethodSession, or a gateway ticket method (MethodSSH ...)
	// ClientID is Hydra's OAuth2 client_id. It stays empty for Kratos-session
	// callers. Human OAuth tokens keep Subject as their Kratos identity while
	// ClientID identifies the public app that minted the token; machine tokens
	// usually have Subject == ClientID — which is how CurrentUser knows to
	// resolve a key's minting human instead of probing Kratos with a client id
	// that can never be there (w4/m25).
	ClientID string
	// Human distinguishes an OAuth authorization/device token carrying an end-user
	// `sub` (distinct from client_id) from a client_credentials machine token. It
	// lets onboarding and revocation use explicit human semantics.
	Human bool
	// Email is the caller's email, populated for session (human) callers from
	// their Kratos identity traits; empty for machine (API-key) callers, which
	// have no email. An invite is accepted only by the caller its email names
	// (members.AcceptInvite, w10/m1104); it is not otherwise an authorization
	// input — the subject remains the tenant-scoping hook. NOTE: this is the raw trait, which
	// Kratos does not require to be verified before a session exists — consult
	// EmailVerified before trusting it as proof of email ownership (w1/m53).
	Email string
	// EmailVerified reports whether Kratos has verified the trait Email for this
	// identity (a matching verifiable_addresses entry with verified=true). False
	// for machine callers and for session callers whose email is not yet verified.
	// Invite acceptance is gated on this so an attacker who registers with a
	// victim's not-yet-signed-up invited address can't claim the invite (w1/m53).
	EmailVerified bool
	// CreatorUnverified marks an API key whose creator is a person with an
	// unverified email. The auth gate refuses it as it refuses that person
	// (ADR075 D8), so no service ever sees it set.
	CreatorUnverified bool
	// Name is the caller's display name (the optional Kratos `name` trait,
	// w4/m25), populated for session callers alongside Email; empty for machine
	// callers and for identities that never set the trait. Presentation only —
	// never an authorization or invite-redemption input.
	Name string
	// CanonicalScopes is the sorted, space-separated closed OAuth capability
	// set Hydra granted this human token (bex.read / bex.write / bex.sensitive,
	// plus bex.api when retained for a registry-listed platform client). Empty for
	// Kratos sessions and machine API keys, which are not human-delegation
	// grants and must not acquire one from a default. Never a bearer token.
	CanonicalScopes string
	// AcceptedAudience is the API resource this process actually accepted from
	// the token's aud list (BEX_OAUTH_RESOURCE). Empty when the token carried
	// no matching audience (audience-less platform device-flow) or the caller
	// is not an OAuth human. Arbitrary extra audiences are discarded.
	AcceptedAudience string
	// PlatformClient is true only when client_id belongs to the operator-owned
	// platform registry. False for sessions, machine keys, third-party human
	// tokens, and classification-not-needed grants.
	PlatformClient bool
	// CloudAgentsToolset marks THIS call (never the introspected identity) as
	// admitted through bex.cloud_agents on a cloud-agents MCP toolset tool. The
	// MCP seam sets it after that scope satisfied the operation-class check, so
	// RequireCapability can accept the same scope in place of bex.read /
	// bex.write for the cloudAgentsRelations. It never substitutes for a
	// workspace-admin relation's bex.write or for bex.sensitive, never leaves
	// the toolset, and never grants more than the caller's OpenFGA relations —
	// the scope is a narrowing, not a grant.
	CloudAgentsToolset bool
	// SignIn is how this credential's person signed in (docs/ADR012-auth.md
	// §9b, w7/m465): a Kratos session's own methods, the bex_sign_in claim
	// the consent acceptor stamps on a human OAuth token, or, for a native SSH
	// key, the session the key was created in. SignInUnrecorded for API keys
	// (their stamp is on the Hydra client, read by the gate), background
	// identities and gateway tickets. Read by the workspace Google-login gate
	// and stamped on the keys this caller creates; never an authorization
	// input anywhere else.
	SignIn SignIn
	// AuditMethod, when set, is the method of the credential this identity
	// acts for, which its audit rows record in place of Method
	// (CallerMethod). A sandbox connect token's redeem re-enters as
	// MethodSandboxConnect or MethodSandboxFileConnect, so no gate takes it
	// for the bearer that minted the token, while its rows name that bearer
	// as the bearer's other rows do: oauth2 for an API key or an OAuth token
	// (Render's rest_api actor), session for a dashboard session (user)
	// (w9/102). Never an authorization input.
	AuditMethod string
	// AuditSubject, when set, is the actor audit rows record in place of Subject:
	// an S3 request acts as its key's creator (Subject, what OpenFGA and the
	// workspace's login requirements see) and its rows name the key, so the
	// holder of a presigned URL is told from its creator (ADR112 D3). Never an
	// authorization input.
	AuditSubject string
}

// CallerMethod is the method an audit row records for this identity:
// AuditMethod when it acts for another credential, else Method.
func (i Identity) CallerMethod() string { return cmp.Or(i.AuditMethod, i.Method) }

// AuditActor is the subject an audit row records: AuditSubject when the
// identity acts for a credential of its own, else Subject.
func (i Identity) AuditActor() string { return cmp.Or(i.AuditSubject, i.Subject) }

// IsAPIKey reports whether the caller is a machine API key: an OAuth2 token
// with no end user behind it. Its Subject is not a person, so anything that
// needs one must look up the key's creator.
func (i Identity) IsAPIKey() bool { return i.Method == MethodOAuth2 && !i.Human }

// MayBeAPIKey reports whether the identity was built from a gateway ticket, a
// sandbox connect token or a native SSH key: its Subject is whoever opened the
// stream, a person or a bex API key's client id, and Method does not say which.
// Whatever holds a key to its creator must find out for these methods too.
func (i Identity) MayBeAPIKey() bool {
	switch i.Method {
	case MethodSSH, MethodShell, MethodAgentAttach, MethodSandboxExec, MethodSandboxConnect, MethodSandboxFileConnect:
		return true
	}
	return false
}

// KeyClientID is the OAuth client id of an API key caller: ClientID, or the
// Subject when only that is set (a machine token's sub is its client id).
func (i Identity) KeyClientID() string { return cmp.Or(i.ClientID, i.Subject) }

// RequireBrowserSession returns the caller when ctx carries a person's own
// signed-in Kratos browser session: MethodSession and Human, acting for no
// other credential (no AuditSubject or AuditMethod). Anything else, an API key,
// an OAuth token or background work acting as a member, is refused with a
// coded 403 carrying code and message. An OAuth connect whose provider returns
// the browser with only the session cookie starts and finishes here, so the
// person who starts it is the one who can finish it.
func RequireBrowserSession(ctx context.Context, code, message string) (Identity, error) {
	id, ok := IdentityFrom(ctx)
	if !ok || id.Subject == "" || id.Method != MethodSession || !id.Human || id.AuditSubject != "" || id.AuditMethod != "" {
		return Identity{}, NewForbiddenError(code, message, nil)
	}
	return id, nil
}

type identityCtxKey struct{}

// IdentityFrom returns the Identity the auth middleware attached to the request
// context (in the composition root), read here by Base.Authorize.
func IdentityFrom(ctx context.Context) (Identity, bool) {
	if ctx == nil {
		return Identity{}, false
	}
	id, ok := ctx.Value(identityCtxKey{}).(Identity)
	return id, ok
}

// SubjectFrom returns Identity.Subject when the request carries an identity,
// otherwise "". Used to stamp audit-shaped attribution (e.g. a cron run's
// actor) without inventing a synthetic actor for unauthenticated paths. A
// deploy names the person behind an API key instead (ActingSubject).
func SubjectFrom(ctx context.Context) string {
	id, ok := IdentityFrom(ctx)
	if !ok {
		return ""
	}
	return id.Subject
}

// WithIdentity returns ctx carrying id — the auth middleware's setter, kept here
// so the context key stays private to core (the only reader is Authorize).
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityCtxKey{}, id)
}

// PlatformClientResolver reports whether an OAuth client id is one the
// platform provisioned itself. The composition root resolves membership from
// operator-owned configuration outside Hydra's DCR-writable client record;
// Base.AuthorizeMintClass consumes it so a delegated human token can prove it
// comes from a bex-issued client. Errors mean "cannot establish trust", never
// "false". Both methods remain for interface compatibility; an immutable
// registry answers them identically.
type PlatformClientResolver interface {
	IsPlatformClient(ctx context.Context, clientID string) (bool, error)
	IsPlatformClientFresh(ctx context.Context, clientID string) (bool, error)
}

// LoginStatus is what a person's account holds to sign in with (w1/m657,
// Render's orgUserAuthStatus): a password, a linked Google account, a linked
// GitHub account, and an enrolled second factor (TOTP or a WebAuthn key, the
// rule the workspace two-factor requirement reads).
type LoginStatus struct {
	Password  bool
	Google    bool
	GitHub    bool
	TwoFactor bool
}
