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

// Package sandboxexec mints and verifies the short-lived ticket that authorizes
// one `render ea sandbox exec` command (w3/m33, docs/render-artifacts/ea-sandbox.md).
// It is a leaf over internal/hmacticket, which carries the signed-token
// envelope this flavor shares with internal/shellticket and
// internal/agentsessionticket: bex-api (which authorizes can_operate but must
// never gain pods/exec) mints a ticket that binds the exact sandbox pod,
// namespace, and command; the isolated SSH gateway (which holds pods/exec)
// verifies it and runs the command, streaming stdout/stderr back. Because the
// ticket is HMAC-SHA256-signed, the gateway needs no shared database — only the
// secret both processes hold (BEX_SANDBOX_EXEC_SECRET). Unlike the Browser Web
// Shell ticket, the COMMAND is signed: the gateway runs exactly what bex-api
// authorized, never an argv the caller could swap after the fact.
package sandboxexec

import (
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/hmacticket"
)

// TicketHeader carries the signed exec ticket from bex-api to the gateway. A
// header (not a query param) keeps it out of edge access logs.
const (
	TicketHeader              = "X-Bex-Sandbox-Exec-Ticket"
	SandboxContainer          = "sandbox"
	ErrorCodeTargetTerminated = "sandbox_terminated"
	// ErrorCodeTargetUnavailable is the exec stream's code for a sandbox Pod
	// that exists but is not Ready, as a Pod on a NotReady or unreachable node
	// reads. bex-api treats it as transient: the sandbox is neither gone nor
	// unconfigured, only out of reach for now.
	ErrorCodeTargetUnavailable = "target_unavailable"
	// ErrorCodeExecTimedOut is the exec stream's code for a command the
	// gateway's session cap stopped: it started and ran, so bex-api must not
	// read it as a start failure it invites the caller to retry.
	ErrorCodeExecTimedOut = "exec_timed_out"
)

// SystemSubject is the ticket subject the trusted Completer's status/transcript
// reads mint under (no caller identity). The gateway requires a non-empty
// subject and uses it only for per-caller concurrency scoping + metrics — never
// for authorization — so a stable sentinel is correct. It is defined HERE so
// both processes share one definition, and so the gateway's revalidator can
// distinguish platform-internal tickets (whose authority is the HMAC itself)
// from caller tickets (which must re-verify their authorization while live).
const SystemSubject = "system:agent-session-completer"

// ProbeSubjectPrefix starts the subject bex-api's command registry probe mints
// under (w32/m381), followed by the workspace, so one tenant's probes never
// take another's gateway session slots or the Completer's. Its authority is
// the HMAC too.
const ProbeSubjectPrefix = "system:sandbox-command-probe:"

// PlatformSubject reports whether a ticket's subject is one bex-api mints for
// itself rather than a caller's.
func PlatformSubject(subject string) bool {
	return subject == SystemSubject || strings.HasPrefix(subject, ProbeSubjectPrefix)
}

var codec = hmacticket.New("sandbox exec ticket")

var (
	// ErrMalformed is returned when a ticket is structurally invalid or missing a
	// required claim.
	ErrMalformed = codec.Malformed()
	// ErrSignature is returned when a ticket's HMAC does not verify.
	ErrSignature = codec.Signature()
	// ErrExpired is returned when a ticket is past its expiry (with clock skew).
	ErrExpired = codec.Expired()
)

// Claims binds an authenticated caller to one exec: a specific sandbox pod in a
// specific `<ws>-sandbox` namespace running one signed command, for a short
// window. bex-api fills Namespace after resolving the caller's workspace, so the
// gateway never has to map a sandbox id to a tenant itself — it trusts the
// signed namespace (only bex-api holds the secret) and runs there.
type Claims struct {
	Subject   string   `json:"sub"`          // authenticated caller
	SandboxID string   `json:"sbx"`          // OpenSandbox sandbox id (pod is <sbx>-0)
	Namespace string   `json:"ns"`           // the resolved <ws>-sandbox namespace
	Command   []string `json:"cmd"`          // the exact argv to run
	Workspace string   `json:"ws,omitempty"` // owning workspace (audit)
	// AgentSessionID is set when the sandbox is bound to a durable agent session
	// (metadata bex.co/agent-session, round-13 #1): carrying it in the signed
	// claims lets the gateway re-require the session object's stronger
	// can_view_sensitive relation at redemption and on every live-stream
	// revalidation, instead of re-deriving the binding from cluster state.
	AgentSessionID string `json:"ags,omitempty"`
	// KeyAction is the API-key action (core.KeyAction) a caller's exec was
	// minted under when the caller is a bex API key, "" for a person and for
	// bex-api's own system execs (w9/125). The gateway asks bex-api at
	// redemption and on every revalidation tick whether the key's grant still
	// covers it, and ends the stream when it does not.
	KeyAction string `json:"ka,omitempty"`
	IssuedAt  int64  `json:"iat"` // unix seconds
	ExpiresAt int64  `json:"exp"` // unix seconds
	Nonce     string `json:"jti"` // unique id for best-effort single-use
}

// Mint returns a signed, URL-safe ticket for claims, filling a fresh Nonce when
// empty so every ticket is single-use-trackable.
func Mint(secret []byte, claims Claims) (string, error) {
	if err := hmacticket.EnsureNonce(&claims.Nonce); err != nil {
		return "", err
	}
	return codec.Sign(secret, claims)
}

// Verify checks the signature and time bounds and returns the claims. Single-use
// is the caller's concern (the gateway tracks consumed nonces), so verify stays
// stateless.
func Verify(secret []byte, token string, now time.Time) (Claims, error) {
	var claims Claims
	if err := codec.Open(secret, token, &claims); err != nil {
		return Claims{}, err
	}
	if claims.Subject == "" || claims.SandboxID == "" || claims.Namespace == "" ||
		len(claims.Command) == 0 || claims.Nonce == "" || claims.ExpiresAt == 0 {
		return Claims{}, ErrMalformed
	}
	if err := codec.CheckBounds(now, claims.IssuedAt, claims.ExpiresAt); err != nil {
		return Claims{}, err
	}
	return claims, nil
}

// NonceExpiry is the instant this ticket's single-use nonce may be pruned from
// the replay guard — the verifier's effective acceptance window, not the raw
// ExpiresAt (see hmacticket.NonceExpiry).
func (c Claims) NonceExpiry() time.Time { return hmacticket.NonceExpiry(c.ExpiresAt) }

// PodName is the sandbox's pod name: OpenSandbox names the workload pod
// `<sandbox-id>-0` (validated live, w3/m32).
func (c Claims) PodName() string { return c.SandboxID + podSuffix }

// SubstrateIDOfPod is the OpenSandbox id whose pod PodName names.
func SubstrateIDOfPod(pod string) string { return strings.TrimSuffix(pod, podSuffix) }

// podSuffix is the ordinal of a sandbox's single pod.
const podSuffix = "-0"

// KeepAliveInterval is Render's sandbox SSE keep-alive. The Render SDK sets
// its read timeout to three of these (45 s), so both the gateway and
// bex-api's resume wait send one at least this often.
const KeepAliveInterval = 15 * time.Second

// ErrorEvent is an exec stream's `error` event: the pinned Render CLI's
// {status, message} beside the internal {error, code}.
type ErrorEvent struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	// TerminatedReason and TerminatedExitCode ride a sandbox_terminated event
	// when the target's container recorded how it ended (the kubelet's
	// terminated reason, e.g. OOMKilled, and its exit code), so a lost
	// session sandbox fails with its cause. The pinned CLI ignores both.
	TerminatedReason   string `json:"terminatedReason,omitempty"`
	TerminatedExitCode *int   `json:"terminatedExitCode,omitempty"`
}

// NewErrorEvent carries one message under both keys.
func NewErrorEvent(status int, msg, code string) ErrorEvent {
	return ErrorEvent{Status: status, Message: msg, Error: msg, Code: code}
}
