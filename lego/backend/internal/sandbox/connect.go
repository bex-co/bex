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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/hmacticket"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The pinned Render CLI (v2.24.0 and later) runs a sandbox command in two
// steps (w7/m147, render-oss/cli pkg/sandbox/repo.go): it first mints a run
// connect token with `POST /v1/sandboxes/{id}/runs/{operation}/token`, then
// redeems that token — as the Bearer credential, NOT its OAuth token — at the
// `uri` bex returned, and reads the response as the exec SSE stream. The token
// is a short-lived, single-use HMAC ticket bound to the workspace, sandbox,
// execution id, operation, and the exact command when the mint named one, so
// the redeem route can be served outside the OAuth gate without becoming a
// second way to choose a sandbox. A token minted without a command (Render's
// round-7 mint, w3/065) runs the one command its redeem names, under the
// minter's identity and the same exec gate, once.
const (
	// ConnectOperationStream is the run operation the pinned client sends
	// for `ea sandboxes exec`, and both SDKs' exec. Render's `sync` is
	// refused by name (checkRunOperation, w22/053).
	ConnectOperationStream = "stream"
	// ConnectOperationSession is the run operation of Render's SDKs'
	// spawn(): a WebSocket that also carries the command's stdin and
	// signals (connect_session.go, w22/m1208).
	ConnectOperationSession = "session"
	// ConnectStreamPattern is the redeem route, mounted on the root mux OUTSIDE
	// the auth gate (internal/api/server.go) and classified in the always-public
	// inventory. Its Bearer is the connect token minted by ConnectRun.
	ConnectStreamPattern = "POST /v1/sandboxes/{id}/runs/{executionId}/stream"
	// connectTokenMaxTTL caps the token lifetime: the client redeems it
	// immediately, and a longer window only widens a leaked token's use.
	connectTokenMaxTTL = 60 * time.Second
)

// connectCodec signs with BEX_SANDBOX_EXEC_SECRET, as the gateway exec ticket
// and both file tokens do. Its flavor name, bound into every MAC, keeps them
// apart: a connect token never verifies as a gateway ticket, and a gateway
// ticket never redeems here.
var connectCodec = hmacticket.New("sandbox connect token")

// connectClaims is the signed body of a run connect token. Every field the
// redeem route checks is here, so the token — not request-time state — is
// what authorizes exactly one stream of one command in one sandbox.
type connectClaims struct {
	Subject     string `json:"sub"`
	Workspace   string `json:"ws"`
	SandboxID   string `json:"sbx"`
	ExecutionID string `json:"exe"`
	Operation   string `json:"op"`
	Command     string `json:"cmd"`
	// Unbound marks a token minted with no command (Render's round-7 mint,
	// w3/065): it authorizes one stream of the command its redeem names.
	Unbound bool `json:"ub,omitempty"`
	// MinterMethod is the minting credential's audit method, which the
	// redeem's rows record (core.Identity.AuditMethod, w9/102): an API key's
	// command is the key's, not the platform's.
	MinterMethod string `json:"mth,omitempty"`
	// KeyAction is the action a bex API key minted the token under, "" for a
	// person (w9/125). The redemption's identity is the token's, not the
	// key's, so the gateway ticket it mints takes the mark from here and the
	// gateway holds the stream to the key's grant.
	KeyAction string `json:"ka,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"nonce"`
}

// ConnectRequest is the mint input: OwnerID binds the workspace (Render's
// query/body ownerId), Operation is the path's `{operation}`, Command is the
// body's optional `command`. The pinned exec client sends it, and the token
// then binds it; Render's round-7 contract dropped the body, and a token
// minted without one takes the command its redeem names (w3/065).
type ConnectRequest struct {
	OwnerID   string
	SandboxID string
	Operation string
	Command   string
}

// ConnectResponse is Render's SandboxConnectResponse: the pinned client sends
// the exec body with Method to URI, carrying Token as its Bearer.
type ConnectResponse struct {
	ExecutionID string    `json:"executionId"`
	ExpiresAt   time.Time `json:"expiresAt"`
	Method      string    `json:"method"`
	Token       string    `json:"token"`
	URI         string    `json:"uri"`
}

// nonces returns the single-use guard for connect tokens. Production wires a
// store-backed guard (cross-replica); an unwired config falls back to a
// process-local guard so a token is still never redeemed twice on one pod.
func (c *ExecConfig) nonces() *sshgateway.NonceGuard {
	c.noncesOnce.Do(func() {
		if c.Nonces == nil {
			c.Nonces = &sshgateway.NonceGuard{}
		}
	})
	return c.Nonces
}

// connectTTL is the connect-token lifetime: the exec ticket TTL, capped.
func (c *ExecConfig) connectTTL() time.Duration {
	ttl := c.TTL
	if ttl <= 0 || ttl > connectTokenMaxTTL {
		ttl = connectTokenMaxTTL
	}
	return ttl
}

// ConnectRun mints a run connect token for one command in one sandbox. It
// applies exactly the exec gate (can_create, ownership, the agent-session
// can_view_sensitive rule) before anything is signed, so a refused caller
// gets no token. baseURL is the public API origin the returned URI is built
// on (the pinned client follows it verbatim).
func (s *Service) ConnectRun(ctx context.Context, req ConnectRequest, baseURL string) (ConnectResponse, error) {
	ws, raw, err := s.authorizeExecTarget(ctx, req.OwnerID, req.SandboxID, checkRunOperation(req.Operation))
	if err != nil {
		return ConnectResponse{}, err
	}
	// Bind and advertise the canonical id whichever form the caller used, so the
	// token, the stream URI, and every other surface name one sandbox one way.
	sandboxID := canonicalID(raw)
	idn, ok := core.IdentityFrom(ctx)
	if !ok || idn.Subject == "" {
		return ConnectResponse{}, fmt.Errorf("%w: a connect token needs a caller identity", core.ErrForbidden)
	}
	now := s.Now()
	ttl := s.Exec.connectTTL()
	claims := connectClaims{
		Subject:      idn.Subject,
		Workspace:    ws,
		SandboxID:    sandboxID,
		ExecutionID:  id.New(id.SandboxExecution),
		Operation:    req.Operation,
		Command:      req.Command,
		Unbound:      req.Command == "",
		MinterMethod: idn.CallerMethod(),
		KeyAction:    core.KeyStreamAction(ctx, ExecKeyAction),
		IssuedAt:     now.Unix(),
		ExpiresAt:    now.Add(ttl).Unix(),
	}
	if err := hmacticket.EnsureNonce(&claims.Nonce); err != nil {
		return ConnectResponse{}, err
	}
	token, err := connectCodec.Sign(s.Exec.Secret, claims)
	if err != nil {
		return ConnectResponse{}, err
	}
	// Render's startedAt is the token provisioning time.
	s.recordExecution(ctx, store.SandboxExecution{
		ID: claims.ExecutionID, WorkspaceID: ws, SandboxID: sandboxID,
		Type: ExecutionTypeRuns, Operation: req.Operation, Command: req.Command,
		Subject: s.actingSubject(ctx), StartedAt: now,
	})
	method := http.MethodPost
	if req.Operation == ConnectOperationSession {
		// Render's session answer: GET, on the WebSocket scheme of the API's
		// origin (w22/m1208 choice 2).
		method, baseURL = http.MethodGet, webSocketOrigin(baseURL)
	}
	return ConnectResponse{
		ExecutionID: claims.ExecutionID,
		ExpiresAt:   time.Unix(claims.ExpiresAt, 0).UTC(),
		Method:      method,
		Token:       token,
		URI:         connectRunURI(baseURL, sandboxID, claims.ExecutionID, req.Operation),
	}, nil
}

// connectRunURI is the redeem route of one run: .../runs/{executionId}/stream
// or .../session.
func connectRunURI(baseURL, sandboxID, executionID, operation string) string {
	return strings.TrimRight(baseURL, "/") + "/v1/sandboxes/" + url.PathEscape(sandboxID) + "/runs/" + url.PathEscape(executionID) + "/" + operation
}

// webSocketOrigin is an http(s) origin's ws(s) one.
func webSocketOrigin(baseURL string) string {
	if rest, ok := strings.CutPrefix(baseURL, "https://"); ok {
		return "wss://" + rest
	}
	if rest, ok := strings.CutPrefix(baseURL, "http://"); ok {
		return "ws://" + rest
	}
	return baseURL
}

// connectStatusError is a pre-stream redeem refusal with its exact HTTP status.
// The pinned client turns 401 and 403 into sentinels and surfaces every other
// status's `message`, so the status is part of the user-facing contract.
type connectStatusError struct {
	status int
	msg    string
}

func (e *connectStatusError) Error() string { return e.msg }

// verifyConnectToken checks a redeemed stream token against the route it was
// presented on and the body it was presented with, and spends it
// (spendConnectToken). A token minted for another operation, sandbox,
// execution, or command is refused BEFORE the nonce is consumed: misuse must
// not burn the legitimate redemption.
func (s *Service) verifyConnectToken(ctx context.Context, token, sandboxID, executionID, command string) (connectClaims, error) {
	claims, err := s.openConnectToken(token, ConnectOperationStream, sandboxID, executionID)
	if err != nil {
		return claims, err
	}
	if err := bindConnectCommand(&claims, command); err != nil {
		return claims, err
	}
	return claims, s.spendConnectToken(ctx, claims)
}

// openConnectToken checks a token's signature, bounds and claims against the
// route it was presented on: its operation, sandbox and execution. It spends
// nothing.
func (s *Service) openConnectToken(token, operation, sandboxID, executionID string) (connectClaims, error) {
	var claims connectClaims
	if token == "" {
		return claims, &connectStatusError{http.StatusUnauthorized, "a sandbox run connect token is required as the Bearer credential"}
	}
	if err := connectCodec.Open(s.Exec.Secret, token, &claims); err != nil {
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox run connect token"}
	}
	now := s.Now()
	if err := connectCodec.CheckBounds(now, claims.IssuedAt, claims.ExpiresAt); err != nil {
		if errors.Is(err, hmacticket.ErrExpired) {
			return claims, &connectStatusError{http.StatusGone, "sandbox run connect token expired; mint a new one"}
		}
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox run connect token"}
	}
	if claims.Subject == "" || claims.Workspace == "" || claims.SandboxID == "" || claims.ExecutionID == "" || claims.Nonce == "" {
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox run connect token"}
	}
	if claims.Operation != operation || claims.SandboxID != sandboxID || claims.ExecutionID != executionID {
		return claims, &connectStatusError{http.StatusForbidden, "connect token was not minted for this sandbox run"}
	}
	return claims, nil
}

// bindConnectCommand settles the command a token runs. The comparison is
// exact, not normalized — the token binds bytes, and the gateway ticket is
// minted from the token's copy. An unbound token (minted with no command)
// takes the redeem's command instead, which must not be empty.
func bindConnectCommand(claims *connectClaims, command string) error {
	switch {
	case claims.Unbound && command == "":
		return &connectStatusError{http.StatusBadRequest, "this connect token was minted without a command; send the command to run in the request body"}
	case claims.Unbound:
		// One run of the command the redeem names, still single-use and
		// bounded by the token's lifetime.
		claims.Command = command
	case claims.Command != command:
		return &connectStatusError{http.StatusForbidden, "command does not match the one this connect token was minted for"}
	}
	return nil
}

// spendConnectToken consumes the token's nonce, so a token that passes here
// can never pass again on any replica.
func (s *Service) spendConnectToken(ctx context.Context, claims connectClaims) error {
	if !s.Exec.nonces().Consume(ctx, claims.Nonce, hmacticket.NonceExpiry(claims.ExpiresAt), s.Now()) {
		return &connectStatusError{http.StatusConflict, "sandbox run connect token already used; mint a new one"}
	}
	return nil
}

// ConnectStreamHandler serves ConnectStreamPattern: it redeems a run connect
// token and streams the command's exec: the bound one, or an unbound token's
// redeemed one. It runs OUTSIDE the OAuth gate,
// so it takes no identity from the request — the identity is the token's
// minter, and the exec gate (dialGateway) is applied again under that identity
// at redeem time: the sandbox must still exist in the bound workspace and the
// caller must still hold can_create. A bex API key's token is held to the
// key's grant first (requireMinterGrant). An OAuth access token presented here
// is just an unsigned string and is refused.
func (s *Service) ConnectStreamHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.execEnabled() || !s.enabled() {
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "sandbox exec is not configured")
			return
		}
		var body struct {
			Command string `json:"command"`
		}
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			core.WriteErrStatus(w, http.StatusBadRequest, "malformed request body: "+err.Error())
			return
		}
		claims, err := s.verifyConnectToken(r.Context(), bearerToken(r), r.PathValue("id"), r.PathValue("executionId"), body.Command)
		if err != nil {
			writeConnectError(w, err)
			return
		}
		ctx := claims.redeemContext(r.Context())
		if err := s.requireMinterGrant(ctx, claims.Subject, claims.KeyAction); err != nil {
			// The token is spent: its record ends here, its command never ran.
			s.stopExecution(ctx, claims.Workspace, claims.ExecutionID, nil)
			core.WriteErr(w, err)
			return
		}
		s.recordRedeemedCommand(ctx, claims)
		flush := func() {
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		r = allowLongResume(w, r.WithContext(ctx))
		if err := s.StreamExec(r.Context(), claims.execRequest(), w, flush); err != nil {
			core.WriteErr(w, err)
		}
	})
}

// writeConnectError answers a redeem refused before its stream or session
// opened.
func writeConnectError(w http.ResponseWriter, err error) {
	var se *connectStatusError
	if errors.As(err, &se) {
		core.WriteErrStatus(w, se.status, se.msg)
		return
	}
	core.WriteErr(w, err)
}

// redeemContext is a redeem's context: the identity is the token's minter,
// re-entering through the connect method.
func (c connectClaims) redeemContext(ctx context.Context) context.Context {
	return core.WithIdentity(ctx, core.Identity{Subject: c.Subject, Method: core.MethodSandboxConnect, AuditMethod: c.MinterMethod})
}

// execRequest is the exec the token was minted for.
func (c connectClaims) execRequest() ExecRequest {
	return ExecRequest{OwnerID: c.Workspace, SandboxID: c.SandboxID, Command: c.Command, ExecutionID: c.ExecutionID, KeyAction: c.KeyAction}
}

// requireMinterGrant holds a redeem to the current grant of the bex API key
// that minted its token. action is the token's KeyAction, "" for a person's,
// which has no grant to ask. The redeem runs under the token's identity, whose
// own KeyGrant is All, so the grant is asked as the key. Every redeem asks it
// once its token is spent, before it records a command or reads the sandbox,
// so a refused one resumes nothing.
func (s *Service) requireMinterGrant(ctx context.Context, subject, action string) error {
	if action == "" {
		return nil
	}
	key := core.Identity{Subject: subject, ClientID: subject, Method: core.MethodOAuth2}
	return s.RequireKeyGrant(core.WithIdentity(ctx, key), core.KeyAction(action))
}

// recordRedeemedCommand writes an unbound token's command, known only at
// its redeem, to its record.
func (s *Service) recordRedeemedCommand(ctx context.Context, c connectClaims) {
	if c.Unbound {
		s.recordExecutionCommand(ctx, c.Workspace, c.ExecutionID, c.Command)
	}
}

func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// connectBaseURL is the origin the minted URI is built on: the configured
// public API URL (BEX_API_PUBLIC_URL) when set, else the origin this request
// arrived on — a client that reached the mint route can reach the same host.
func (s *Service) connectBaseURL(r *http.Request) string {
	if s.Exec != nil && s.Exec.PublicURL != "" {
		return s.Exec.PublicURL
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
