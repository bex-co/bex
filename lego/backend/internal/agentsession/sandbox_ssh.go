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

package agentsession

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// SSH into a /v1/sandboxes sandbox (w8-routine/m991, Render's changelog of
// 2026-12-23: "connect using any standard SSH client with your sandbox's ID
// as the SSH username"). The gateway cannot route an sbx- id, resume a
// suspended sandbox or touch its activity: OpenSandbox, the tenant keys and
// the resume's billing and admission are bex-api's (ADR104). So bex-api
// serves two verbs on its cluster-internal :8091 listener, as it serves the
// agent-session wake, under the sandbox-exec HMAC with a MAC domain each and
// a single-use nonce:
//
//   - the resolve runs the gate `sandboxes exec` runs as the caller and
//     answers the sandbox's pod, waking a suspended one for a login;
//   - the hold touches the sandbox's activity while a shell on it is open,
//     as an exec stream's hold does, so the idle window runs from its end.
const (
	InternalSandboxSSHPath     = "/v1/sandbox-ssh-resolve"
	InternalSandboxSSHHoldPath = "/v1/sandbox-ssh-hold"
	SandboxSSHKind             = "resolve-sandbox-ssh"
	SandboxSSHHoldKind         = "hold-sandbox-ssh"
)

// maxSandboxSSHBody bounds a signed request: a few ids, a nonce, and at most
// one web shell ticket.
const maxSandboxSSHBody = 8 << 10

// The refusals the resolve answers with, in SandboxSSHResponse.Refusal. Like
// the session wake's, a refusal is a 200, so the gateway tells "no" from "no
// answer" (an older bex-api's 404 included).
const (
	// SandboxSSHForbidden: the caller may not open a shell in the sandbox: no
	// can_create or fresh can_view_sensitive on its workspace, no
	// can_view_sensitive on an agent session's sandbox, the key gone or
	// someone else's, or a bex API key whose grant does not cover Sandbox
	// execution (and agents.manage for a session's sandbox).
	SandboxSSHForbidden = "forbidden"
	// SandboxSSHNotFound: no workspace of the caller holds the id. Another
	// workspace's real id answers exactly the same.
	SandboxSSHNotFound = "not_found"
	// SandboxSSHLogin: a workspace login requirement (two-factor, Google or
	// an org's login methods), with the fields its banner names.
	SandboxSSHLogin = "login"
	// SandboxSSHRefused: the sandbox cannot be opened, with Code and Message
	// as every other surface says it: terminated or errored, not running (a
	// revalidation, which never resumes), or a resume the billing gate or the
	// group's limit refused.
	SandboxSSHRefused = "refused"
	// SandboxSSHUnavailable: sandboxes are not configured on this bex-api.
	SandboxSSHUnavailable = "unavailable"
)

// SandboxSSHCaller is who the gateway says opened the shell, and its proof,
// which bex-api checks before acting as them: the registered key's
// fingerprint for a native SSH login, re-read so the gateway can name no
// other subject, or the web shell ticket bex-api itself signed for the
// sandbox. SourceIP is the client's, for the audit rows.
type SandboxSSHCaller struct {
	Subject     string `json:"subject"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Ticket      string `json:"ticket,omitempty"`
	SourceIP    string `json:"sourceIp,omitempty"`
}

// SandboxSSHRequest asks for the sandbox SandboxID names. WorkspaceID binds
// it to one workspace (a web shell ticket's), else the caller's member
// workspaces route it. Wake resumes a suspended sandbox (a login); without
// it the gate runs alone and a sandbox that does not run is refused (a
// revalidation must not resume a sandbox someone suspended meanwhile).
type SandboxSSHRequest struct {
	Kind        string `json:"kind"`
	SandboxID   string `json:"sandboxId"`
	WorkspaceID string `json:"workspaceId,omitempty"`
	Wake        bool   `json:"wake,omitempty"`
	SandboxSSHCaller
	Nonce string `json:"nonce"`
}

// SandboxSSHResponse is the sandbox's pod, or Resuming while a woken sandbox
// still resumes (ask again), or the refusal. The login fields are the
// requirement's when Refusal is SandboxSSHLogin.
type SandboxSSHResponse struct {
	SandboxID    string `json:"sandboxId"`
	WorkspaceID  string `json:"workspaceId,omitempty"`
	Namespace    string `json:"namespace,omitempty"`
	PodName      string `json:"podName,omitempty"`
	AgentSession bool   `json:"agentSession,omitempty"`
	Resuming     bool   `json:"resuming,omitempty"`
	Refusal      string `json:"refusal,omitempty"`
	Code         string `json:"code,omitempty"`
	Message      string `json:"message,omitempty"`
	// OrganizationID, OrganizationName and LoginMethods are a login
	// requirement's (core.LoginRefusal), so the gateway's banner names the
	// org and its methods as every other surface does.
	OrganizationID   string   `json:"organizationId,omitempty"`
	OrganizationName string   `json:"organizationName,omitempty"`
	LoginMethods     []string `json:"loginMethods,omitempty"`
}

// LoginRefusal is the login requirement a SandboxSSHLogin answer carries.
func (r SandboxSSHResponse) LoginRefusal() core.LoginRefusal {
	return core.LoginRefusal{Code: r.Code, OrganizationID: r.OrganizationID, OrganizationName: r.OrganizationName,
		LoginMethods: core.LoginMethodsFromStrings(r.LoginMethods)}
}

// SandboxSSHHoldRequest touches the activity of the sandbox a resolve
// answered (its workspace and OpenSandbox id) for a shell that is still open.
type SandboxSSHHoldRequest struct {
	Kind        string `json:"kind"`
	SandboxID   string `json:"sandboxId"`
	WorkspaceID string `json:"workspaceId"`
	SubstrateID string `json:"substrateId"`
	SandboxSSHCaller
	Nonce string `json:"nonce"`
}

// SandboxSSHHoldResponse says whether the touch landed; Refusal is
// SandboxSSHForbidden for a caller who may no longer hold it.
type SandboxSSHHoldResponse struct {
	SandboxID string `json:"sandboxId"`
	Held      bool   `json:"held,omitempty"`
	Refusal   string `json:"refusal,omitempty"`
}

func (r SandboxSSHRequest) verbKind() string      { return r.Kind }
func (r SandboxSSHRequest) verbNonce() string     { return r.Nonce }
func (r SandboxSSHHoldRequest) verbKind() string  { return r.Kind }
func (r SandboxSSHHoldRequest) verbNonce() string { return r.Nonce }

// SandboxSSHTarget is what the resolve found: the sandbox's workspace, its
// OpenSandbox id, and whether an agent session owns it. Resuming is a woken
// sandbox that did not run within the login's wait.
type SandboxSSHTarget struct {
	WorkspaceID  string
	SubstrateID  string
	AgentSession bool
	Resuming     bool
}

// SandboxSSHHandler serves both verbs (mount it on InternalSandboxSSHPath
// and InternalSandboxSSHHoldPath). Resolve and Hold run as the caller in
// ctx: sandbox.Service.ResolveSSH and HoldSSH. TicketSecret verifies a web
// shell ticket's signature (BEX_SHELL_TICKET_SECRET); without it only SSH
// keys are taken. A missing secret, Resolve, Hold, key reader, grant reader
// or nonce store answers 503, which the gateway, like an older bex-api's
// 404, reads as no answer and refuses the login with.
type SandboxSSHHandler struct {
	Secret       []byte
	TicketSecret []byte
	Resolve      func(ctx context.Context, ownerID, sandboxID string, wake bool) (SandboxSSHTarget, error)
	Hold         func(ctx context.Context, workspaceID, substrateID string) error
	Keys         SSHKeyReader
	Grants       KeyGrantReader
	Nonce        NonceClaimer
	Now          func() time.Time
}

func (h *SandboxSSHHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(h.Secret) == 0 || h.Resolve == nil || h.Hold == nil || h.Keys == nil || h.Grants == nil || h.Nonce == nil {
		http.Error(w, "sandbox SSH unavailable", http.StatusServiceUnavailable)
		return
	}
	var (
		out any
		err error
	)
	switch r.URL.Path {
	case InternalSandboxSSHPath:
		req, ok := readKindedRequest[SandboxSSHRequest](w, r, h.Secret, h.Nonce, h.Now, SandboxSSHKind, maxSandboxSSHBody)
		if !ok {
			return
		}
		out, err = h.resolve(r.Context(), req)
	case InternalSandboxSSHHoldPath:
		req, ok := readKindedRequest[SandboxSSHHoldRequest](w, r, h.Secret, h.Nonce, h.Now, SandboxSSHHoldKind, maxSandboxSSHBody)
		if !ok {
			return
		}
		out, err = h.hold(r.Context(), req)
	default:
		http.NotFound(w, r)
		return
	}
	switch {
	case errors.Is(err, ErrInvalidRequest):
		http.Error(w, "invalid request", http.StatusBadRequest)
	case err != nil:
		http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
	default:
		WriteNoStoreJSON(w, http.StatusOK, out)
	}
}

// as is ctx acting as the caller once its proof holds: a key's owner as a
// native SSH login authenticates (keyOwner), or the subject of a web shell
// ticket bex-api signed for this sandbox, bound to the workspace the ticket
// names (ws; "" for a key, whose sandbox the caller's memberships route).
// mayBeKey is whether the subject may be a bex API key, whose grant a resolve
// reads: an SSH key's owner may, and a ticket's subject is one only when the
// ticket names the actions its mint needed (core.KeyStreamActions).
// A proof that does not hold is errCallerRefused.
func (h *SandboxSSHHandler) as(ctx context.Context, c SandboxSSHCaller, sandboxID string) (_ context.Context, ws string, mayBeKey bool, _ error) {
	if c.Subject == "" || (c.Fingerprint == "") == (c.Ticket == "") {
		return nil, "", false, ErrInvalidRequest
	}
	if c.Fingerprint != "" {
		ctx, err := keyOwner(ctx, h.Keys, c.Subject, c.Fingerprint, c.SourceIP)
		return ctx, "", true, err
	}
	origin, err := requestOrigin(c.SourceIP)
	if err != nil {
		return nil, "", false, err
	}
	if len(h.TicketSecret) == 0 {
		return nil, "", false, errCallerRefused
	}
	// The ticket's time bounds held at the gateway's connect; a shell
	// outlives them, and its revalidation still acts as whoever bex-api
	// signed it for, for this sandbox only.
	claims, err := shellticket.Open(h.TicketSecret, c.Ticket)
	if err != nil || claims.Subject != c.Subject || claims.SandboxID != sandboxID {
		return nil, "", false, errCallerRefused
	}
	ctx = core.WithIdentity(core.WithRequestOrigin(ctx, origin), core.Identity{Subject: claims.Subject, Method: core.MethodShell})
	return ctx, claims.WorkspaceID, len(claims.KeyActions) > 0, nil
}

// isSandboxID reports whether s is exactly a public sandbox id, sbx-<xid>,
// as Render's SSH username is: no instance suffix, no padding.
func isSandboxID(s string) bool { return ids.Is(ids.Sandbox, s) }

func (h *SandboxSSHHandler) resolve(ctx context.Context, req SandboxSSHRequest) (SandboxSSHResponse, error) {
	if !isSandboxID(req.SandboxID) {
		return SandboxSSHResponse{}, ErrInvalidRequest
	}
	out := SandboxSSHResponse{SandboxID: req.SandboxID}
	ctx, ws, mayBeKey, err := h.as(ctx, req.SandboxSSHCaller, req.SandboxID)
	if errors.Is(err, errCallerRefused) || (ws != "" && req.WorkspaceID != "" && ws != req.WorkspaceID) {
		out.Refusal = SandboxSSHForbidden
		return out, nil
	}
	if err != nil {
		return SandboxSSHResponse{}, err
	}
	// A bex API key, which registered the SSH key or minted the ticket, is
	// held to its grant, read once: Sandbox execution for every sandbox shell,
	// as `sandboxes exec` (ExecKeyAction), before the sandbox is resolved, so
	// a refused key wakes nothing, and agents.manage too for an agent
	// session's sandbox (w31/168).
	covers := func(...core.KeyAction) bool { return true }
	if mayBeKey {
		grant, bound, err := h.Grants.BoundAPIKeyGrant(ctx, req.Subject)
		if err != nil {
			return SandboxSSHResponse{}, fmt.Errorf("read the API key grant: %w", err)
		}
		covers = func(actions ...core.KeyAction) bool { return !bound || grant.Allows(actions...) }
	}
	if !covers(core.KeySandboxesExec) {
		out.Refusal = SandboxSSHForbidden
		return out, nil
	}
	target, err := h.Resolve(ctx, cmp.Or(ws, req.WorkspaceID), req.SandboxID, req.Wake)
	if err != nil {
		return refuseSandboxSSH(out, err)
	}
	if target.AgentSession && !covers(core.KeySandboxesExec, core.KeyAgentsManage) {
		out.Refusal = SandboxSSHForbidden
		return out, nil
	}
	out.WorkspaceID, out.AgentSession, out.Resuming = target.WorkspaceID, target.AgentSession, target.Resuming
	if !target.Resuming {
		out.Namespace, out.PodName = store.SandboxNamespace(target.WorkspaceID), sandboxexec.Claims{SandboxID: target.SubstrateID}.PodName()
	}
	return out, nil
}

// refuseSandboxSSH is the answer to a resolve the sandbox service refused:
// each refusal the gateway prints, or an error when there was no answer to
// give (authorization or OpenSandbox unreachable).
func refuseSandboxSSH(out SandboxSSHResponse, err error) (SandboxSSHResponse, error) {
	var coded *core.CodedError
	if login, ok := core.LoginRefusalOf(err); ok {
		out.Refusal, out.Code = SandboxSSHLogin, login.Code
		out.OrganizationID, out.OrganizationName = login.OrganizationID, login.OrganizationName
		if login.LoginMethods != 0 {
			out.LoginMethods = login.LoginMethods.Strings()
		}
		return out, nil
	}
	switch {
	case errors.Is(err, core.ErrSandboxesUnavailable):
		out.Refusal = SandboxSSHUnavailable
	case errors.Is(err, core.ErrForbidden):
		out.Refusal = SandboxSSHForbidden
	case errors.Is(err, core.ErrNotFound):
		out.Refusal = SandboxSSHNotFound
	case errors.As(err, &coded):
		out.Refusal, out.Code, out.Message = SandboxSSHRefused, coded.Code, coded.Error()
	default:
		return SandboxSSHResponse{}, err
	}
	return out, nil
}

// hold touches as the caller: its proof is re-read on every beat, and a
// ticket's must name the workspace touched. Its grant is not: a refused
// touch ends nothing, and the shell's revalidation, which resolves the
// sandbox again with the grant, is what ends a narrowed key's shell.
func (h *SandboxSSHHandler) hold(ctx context.Context, req SandboxSSHHoldRequest) (SandboxSSHHoldResponse, error) {
	if !isSandboxID(req.SandboxID) || req.WorkspaceID == "" || req.SubstrateID == "" {
		return SandboxSSHHoldResponse{}, ErrInvalidRequest
	}
	out := SandboxSSHHoldResponse{SandboxID: req.SandboxID}
	ctx, ws, _, err := h.as(ctx, req.SandboxSSHCaller, req.SandboxID)
	if errors.Is(err, errCallerRefused) || (ws != "" && ws != req.WorkspaceID) {
		out.Refusal = SandboxSSHForbidden
		return out, nil
	}
	if err != nil {
		return SandboxSSHHoldResponse{}, err
	}
	switch err := h.Hold(ctx, req.WorkspaceID, req.SubstrateID); {
	case err == nil:
		out.Held = true
	case errors.Is(err, core.ErrForbidden):
		out.Refusal = SandboxSSHForbidden
	default:
		return SandboxSSHHoldResponse{}, err
	}
	return out, nil
}

// SandboxSSHClient is the gateway's caller for both verbs.
type SandboxSSHClient struct {
	// ResolveURL and HoldURL are the verbs' URLs on bex-api's :8091.
	ResolveURL string
	HoldURL    string
	Secret     []byte
	HTTP       *http.Client
	Now        func() time.Time
}

func (c *SandboxSSHClient) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Resolve asks bex-api for req's sandbox as req's caller. Any error means
// there was no answer (a transport failure, a non-200 such as an older
// bex-api's 404, a malformed or mismatched body).
func (c *SandboxSSHClient) Resolve(ctx context.Context, req SandboxSSHRequest) (SandboxSSHResponse, error) {
	req.Kind, req.Nonce = SandboxSSHKind, newNonce()
	return postSignedVerb(ctx, c.ResolveURL, c.Secret, SandboxSSHKind, c.now(), c.HTTP, req, func(out SandboxSSHResponse) bool {
		if out.SandboxID != req.SandboxID {
			return false
		}
		switch out.Refusal {
		case "":
			return out.WorkspaceID != "" && (out.Resuming || (out.Namespace != "" && out.PodName != ""))
		case SandboxSSHForbidden, SandboxSSHNotFound, SandboxSSHUnavailable:
			return true
		case SandboxSSHLogin:
			return out.Code != ""
		case SandboxSSHRefused:
			return out.Message != ""
		}
		return false
	})
}

// Hold touches req's sandbox's activity as req's caller.
func (c *SandboxSSHClient) Hold(ctx context.Context, req SandboxSSHHoldRequest) (SandboxSSHHoldResponse, error) {
	req.Kind, req.Nonce = SandboxSSHHoldKind, newNonce()
	return postSignedVerb(ctx, c.HoldURL, c.Secret, SandboxSSHHoldKind, c.now(), c.HTTP, req, func(out SandboxSSHHoldResponse) bool {
		return out.SandboxID == req.SandboxID && (out.Held != (out.Refusal != "")) && (out.Refusal == "" || out.Refusal == SandboxSSHForbidden)
	})
}
