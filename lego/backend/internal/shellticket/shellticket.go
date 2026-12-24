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

// Package shellticket mints and verifies the short-lived exec ticket that
// authorizes a Browser Web Shell session (docs/ADR035-ssh.md § Browser Web
// Shell): a service's Shell page, an agent session's Terminal (w10/m615,
// docs/ADR054-open-in-zed.md D10), or a sandbox drawer's Shell
// (w8-routine/m991). It is a leaf: bex-api (which can authorize
// but must never gain pods/exec) mints a ticket after can_view_sensitive on its
// target; the isolated SSH gateway (which holds pods/exec) verifies it before
// opening a browser terminal. The ticket is an HMAC-SHA256-signed token (the envelope is
// internal/hmacticket, shared with the other ticket flavors) so verification
// needs no shared database — only the secret both processes hold
// (BEX_SHELL_TICKET_SECRET).
// It carries no terminal content and is not an SSH key; the private key never
// enters the browser.
package shellticket

import (
	"time"

	"github.com/bex-co/bex/lego/backend/internal/hmacticket"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

var codec = hmacticket.New("shell ticket")

var (
	// ErrMalformed is returned when a ticket is structurally invalid or missing a
	// required claim.
	ErrMalformed = codec.Malformed()
	// ErrSignature is returned when a ticket's HMAC does not verify against the
	// secret (tampered, or minted with a different secret).
	ErrSignature = codec.Signature()
	// ErrExpired is returned when a ticket is past its expiry (with clock skew).
	ErrExpired = codec.Expired()
)

// Claims is the content of an exec ticket. It binds the authenticated caller to
// one target for a short window: a service (and optionally one instance), or
// an agent session's sandbox, never both. It deliberately carries no command,
// argv, or terminal content — the audit boundary in docs/ADR035-ssh.md holds
// for the browser path too.
type Claims struct {
	Subject    string `json:"sub"`            // authenticated caller (Kratos identity id)
	ServiceID  string `json:"svc,omitempty"`  // public srv-… id the session targets
	InstanceID string `json:"inst,omitempty"` // optional specific srv-…-<suffix> replica
	// SessionID is the ags-… agent session whose sandbox the shell opens
	// (w10/m615). The gateway routes a ticket by which of the two fields it
	// names, never by an id's prefix, so a service ticket keeps exactly the
	// service path and a session ticket reaches only the session resolver.
	SessionID string `json:"ags,omitempty"`
	// ShellID is the shl-… temporary instance a cron job's Shell opened on
	// ServiceID (w6/m1001): bex-api started it as it minted the ticket, and
	// the gateway waits for it, attaches, and deletes it when the terminal
	// closes. Never with InstanceID or SessionID.
	ShellID string `json:"shl,omitempty"`
	// SandboxID is the sbx-… /v1/sandboxes sandbox the shell opens, in the
	// workspace WorkspaceID (w8-routine/m991): bex-api ran the gate
	// `sandboxes exec` runs and resumed it as it minted the ticket. Never
	// with a service, an instance, a shell or an agent session.
	SandboxID   string `json:"sbx,omitempty"`
	WorkspaceID string `json:"ws,omitempty"`
	// KeyActions are the API-key actions (core.KeyAction) the ticket was
	// minted under when its subject is a bex API key, none for a person
	// (w9/125): Services Read & write's and View environment variables for a
	// service's shell, Sandbox execution and agents.manage for an agent
	// session's (w33/m974). The gateway asks bex-api at connect and on every
	// revalidation tick whether the key's grant still covers each, and ends
	// the shell when one is no longer covered. A ticket minted before the
	// list carried one action as a string, which no longer decodes, so it is
	// refused rather than read as a person's.
	KeyActions []string `json:"ka,omitempty"`
	IssuedAt   int64    `json:"iat"` // unix seconds
	ExpiresAt  int64    `json:"exp"` // unix seconds
	Nonce      string   `json:"jti"` // unique id for best-effort single-use
}

// Mint returns a signed, URL-safe ticket string for claims. When Nonce is empty
// it fills a fresh random one so every minted ticket is single-use-trackable.
func Mint(secret []byte, claims Claims) (string, error) {
	if err := hmacticket.EnsureNonce(&claims.Nonce); err != nil {
		return "", err
	}
	return codec.Sign(secret, claims)
}

// Verify checks the signature and time bounds and returns the claims. It does
// NOT check single-use — the gateway tracks consumed nonces itself, so an
// in-memory reuse guard survives a stateless verify.
func Verify(secret []byte, token string, now time.Time) (Claims, error) {
	claims, err := Open(secret, token)
	if err != nil {
		return Claims{}, err
	}
	if err := codec.CheckBounds(now, claims.IssuedAt, claims.ExpiresAt); err != nil {
		return Claims{}, err
	}
	return claims, nil
}

// Open checks the signature and the claims' shape, but not the time bounds:
// it says whom bex-api signed a ticket for. The gateway presents a sandbox
// shell's ticket to bex-api's internal verbs as its proof of the subject for
// as long as the shell it opened lasts (w8-routine/m991), past its expiry;
// redeeming one is Verify's alone.
func Open(secret []byte, token string) (Claims, error) {
	var claims Claims
	if err := codec.Open(secret, token, &claims); err != nil {
		return Claims{}, err
	}
	if claims.Subject == "" || claims.Nonce == "" || claims.ExpiresAt == 0 || !claims.oneTarget() {
		return Claims{}, ErrMalformed
	}
	return claims, nil
}

// oneTarget reports whether the claims name exactly one target: a service
// (optionally one of its instances), an agent session by its ags-… id, or a
// sandbox by its sbx-… id in its workspace.
func (c Claims) oneTarget() bool {
	if c.SandboxID != "" || c.WorkspaceID != "" {
		kind, ok := ids.KindOf(c.SandboxID)
		return ok && kind == ids.Sandbox && c.WorkspaceID != "" &&
			c.ServiceID == "" && c.InstanceID == "" && c.SessionID == "" && c.ShellID == ""
	}
	if c.ShellID != "" {
		kind, ok := ids.KindOf(c.ShellID)
		return c.SessionID == "" && c.InstanceID == "" && c.ServiceID != "" && ok && kind == ids.Shell
	}
	if c.SessionID == "" {
		return c.ServiceID != ""
	}
	kind, ok := ids.KindOf(c.SessionID)
	return c.ServiceID == "" && c.InstanceID == "" && ok && kind == ids.AgentSession
}

// NonceExpiry is the instant this ticket's single-use nonce may be pruned from
// the replay guard — the verifier's effective acceptance window, not the raw
// ExpiresAt (see hmacticket.NonceExpiry).
func (c Claims) NonceExpiry() time.Time { return hmacticket.NonceExpiry(c.ExpiresAt) }

// Username returns the SSH-style username the gateway feeds ResolveSSHSession:
// the sandbox's id for a sandbox ticket, the agent session's id for a session
// ticket, `<shellId>.<serviceId>` for
// a cron job's temporary instance, else the specific instance id
// when the ticket pins one, else the bare service id (which selects a random
// Ready replica, matching native SSH).
func (c Claims) Username() string {
	if c.SandboxID != "" {
		return c.SandboxID
	}
	if c.SessionID != "" {
		return c.SessionID
	}
	if c.ShellID != "" {
		return c.ShellID + "." + c.ServiceID
	}
	if c.InstanceID != "" {
		return c.InstanceID
	}
	return c.ServiceID
}
