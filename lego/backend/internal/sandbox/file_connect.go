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
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/hmacticket"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const (
	ConnectFileUploadPattern   = "PUT /v1/sandboxes/{id}/files/upload/{executionId}"
	ConnectFileDownloadPattern = "GET /v1/sandboxes/{id}/files/download/{executionId}"
)

var fileConnectCodec = hmacticket.New("sandbox file connect token")

// FileConnectRequest is the pinned CLI's query-only file-token mint input.
// Path is signed exactly as supplied; redemption cannot select another path.
type FileConnectRequest struct {
	OwnerID   string
	SandboxID string
	Operation string
	Path      string
}

type fileConnectClaims struct {
	Subject     string `json:"sub"`
	Workspace   string `json:"ws"`
	SandboxID   string `json:"sbx"`
	ExecutionID string `json:"exe"`
	Operation   string `json:"op"`
	Path        string `json:"path"`
	// MinterMethod is connectClaims.MinterMethod for a file transfer.
	MinterMethod string `json:"mth,omitempty"`
	// KeyAction is connectClaims.KeyAction for a file transfer (w9/125).
	KeyAction string `json:"ka,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"nonce"`
}

func (s *Service) fileAvailabilityError() error {
	if !s.enabled() || s.Exec == nil || len(s.Exec.Secret) == 0 || s.Exec.FileGatewayURL == "" {
		return core.Unavailable("sandbox file transfer is not configured")
	}
	if s.Exec.Nonces == nil || s.Exec.Nonces.Store == nil {
		return core.Unavailable("sandbox file transfers require a shared nonce store")
	}
	return nil
}

func fileOperationMethod(operation string) string {
	switch operation {
	case sandboxfiles.OperationUpload:
		return http.MethodPut
	case sandboxfiles.OperationDownload:
		return http.MethodGet
	default:
		return ""
	}
}

func validateFileConnectPath(value string) error {
	if err := sandboxfiles.ValidatePath(value); err != nil {
		return fmt.Errorf("%w: %v", core.ErrBadRequest, err)
	}
	return nil
}

// The audit verbs of a file transfer: the token's mint, and the transfer it is
// redeemed for. The redemption authorizes inside the transfer route's handler
// closure, whose name ("api.composedMuxes.ConnectFileHandler.func9") a derived
// verb would record, so both name their verb.
const (
	AuditVerbConnectFile  = "sandbox.ConnectFile"
	AuditVerbTransferFile = "sandbox.TransferFile"
)

// authorizeFileTarget preserves exec's owner/admin and agent-session boundary,
// recording the check under verb.
// Both reading credentials and writing executable content require can_create
// and fresh can_view_sensitive; the fresh checks make a role revoked since mint
// effective at redemption.
func (s *Service) authorizeFileTarget(ctx context.Context, verb string, req FileConnectRequest) (string, osSandbox, error) {
	ctx, err := s.scopeSandbox(ctx, req.OwnerID, req.SandboxID)
	if err != nil {
		return "", osSandbox{}, err
	}
	if err := s.AuthorizeAs(ctx, verb, core.RelCanCreate); err != nil {
		return "", osSandbox{}, err
	}
	if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
		return "", osSandbox{}, err
	}
	if err := s.fileAvailabilityError(); err != nil {
		return "", osSandbox{}, err
	}
	if req.SandboxID == "" || fileOperationMethod(req.Operation) == "" {
		return "", osSandbox{}, fmt.Errorf("%w: a sandbox and upload or download operation are required", core.ErrBadRequest)
	}
	if err := validateFileConnectPath(req.Path); err != nil {
		return "", osSandbox{}, err
	}
	ws, ok := s.Tenant(ctx)
	if !ok {
		return "", osSandbox{}, fmt.Errorf("%w: no workspace resolved for file transfer", core.ErrForbidden)
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return "", osSandbox{}, err
	}
	raw, err := s.awaitListed(ctx, key, ws, req.SandboxID)
	if err != nil {
		return "", osSandbox{}, s.endedConflict(ctx, ws, req.SandboxID, err)
	}
	if session := raw.Metadata[metadataAgentSession]; session != "" {
		if err := s.AuthorizeFreshOn(ctx, core.RelCanViewSensitive, agentsession.SessionObject(session)); err != nil {
			return "", osSandbox{}, err
		}
		// w31/168: as in authorizeExecTarget, a bex API key moving files in
		// or out of a session-bound sandbox additionally needs agents.manage.
		if err := s.RequireKeyGrant(ctx, core.KeyAgentsManage); err != nil {
			return "", osSandbox{}, err
		}
	}
	// A file transfer is activity and wakes a suspended sandbox, as on Render.
	if endedLive(raw) {
		return "", osSandbox{}, sandboxEndedError(s.sandboxView(raw, ws))
	}
	raw, err = s.ensureRunning(ctx, key, ws, raw)
	if err != nil {
		return "", osSandbox{}, err
	}
	return ws, raw, nil
}

// ConnectFile mints a short-lived, single-use token for one exact file path.
// Only the returned transfer URI accepts it; run and gateway tickets share
// the configured secret, and each flavor's name in the MAC keeps them apart.
func (s *Service) ConnectFile(ctx context.Context, req FileConnectRequest, baseURL string) (ConnectResponse, error) {
	ws, raw, err := s.authorizeFileTarget(ctx, AuditVerbConnectFile, req)
	if err != nil {
		return ConnectResponse{}, err
	}
	identity, ok := core.IdentityFrom(ctx)
	if !ok || identity.Subject == "" {
		return ConnectResponse{}, core.ErrForbidden
	}
	now := s.Now()
	claims := fileConnectClaims{
		Subject: identity.Subject, Workspace: ws, SandboxID: canonicalID(raw),
		ExecutionID: id.New(id.SandboxExecution), Operation: req.Operation, Path: req.Path,
		MinterMethod: identity.CallerMethod(),
		KeyAction:    core.KeyStreamAction(ctx, FileKeyAction),
		IssuedAt:     now.Unix(), ExpiresAt: now.Add(s.Exec.connectTTL()).Unix(),
	}
	if err := hmacticket.EnsureNonce(&claims.Nonce); err != nil {
		return ConnectResponse{}, err
	}
	token, err := fileConnectCodec.Sign(s.Exec.Secret, claims)
	if err != nil {
		return ConnectResponse{}, err
	}
	s.recordExecution(ctx, store.SandboxExecution{
		ID: claims.ExecutionID, WorkspaceID: ws, SandboxID: claims.SandboxID,
		Type: ExecutionTypeFiles, Operation: claims.Operation, Command: claims.Path,
		Subject: s.actingSubject(ctx), StartedAt: now,
	})
	return ConnectResponse{
		ExecutionID: claims.ExecutionID, ExpiresAt: time.Unix(claims.ExpiresAt, 0).UTC(),
		Method: fileOperationMethod(claims.Operation), Token: token,
		URI: strings.TrimRight(baseURL, "/") + "/v1/sandboxes/" + url.PathEscape(claims.SandboxID) + "/files/" + claims.Operation + "/" + url.PathEscape(claims.ExecutionID) + "?" + url.Values{"path": {claims.Path}}.Encode(),
	}, nil
}

func (s *Service) verifyFileConnectToken(ctx context.Context, r *http.Request) (fileConnectClaims, error) {
	var claims fileConnectClaims
	if err := fileConnectCodec.Open(s.Exec.Secret, bearerToken(r), &claims); err != nil {
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox file connect token"}
	}
	now := s.Now()
	if err := fileConnectCodec.CheckBounds(now, claims.IssuedAt, claims.ExpiresAt); err != nil {
		if errors.Is(err, hmacticket.ErrExpired) {
			return claims, &connectStatusError{http.StatusGone, "sandbox file connect token expired; mint a new one"}
		}
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox file connect token"}
	}
	if claims.Subject == "" || claims.Workspace == "" || claims.SandboxID == "" || claims.ExecutionID == "" || claims.Nonce == "" || validateFileConnectPath(claims.Path) != nil || fileOperationMethod(claims.Operation) == "" || claims.ExpiresAt-claims.IssuedAt > int64(connectTokenMaxTTL/time.Second) {
		return claims, &connectStatusError{http.StatusUnauthorized, "invalid sandbox file connect token"}
	}
	paths := r.URL.Query()["path"]
	if claims.SandboxID != r.PathValue("id") || claims.ExecutionID != r.PathValue("executionId") || fileOperationMethod(claims.Operation) != r.Method || len(paths) != 1 || claims.Path != paths[0] {
		return claims, &connectStatusError{http.StatusForbidden, "connect token was not minted for this sandbox file operation and path"}
	}
	if !s.Exec.Nonces.Consume(ctx, claims.Nonce, hmacticket.NonceExpiry(claims.ExpiresAt), now) {
		return claims, &connectStatusError{http.StatusConflict, "sandbox file connect token already used; mint a new one"}
	}
	return claims, nil
}

// ConnectFileHandler is mounted outside OAuth on the two transfer routes.
// The token supplies the identity; ordinary session/OAuth credentials confer
// no authority here. Reauthorization precedes body consumption and execution.
func (s *Service) ConnectFileHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.fileAvailabilityError(); err != nil {
			core.WriteErr(w, err)
			return
		}
		claims, err := s.verifyFileConnectToken(r.Context(), r)
		if err != nil {
			var status *connectStatusError
			if errors.As(err, &status) {
				core.WriteErrStatus(w, status.status, status.msg)
			} else {
				core.WriteErr(w, err)
			}
			return
		}
		ctx := core.WithIdentity(r.Context(), core.Identity{Subject: claims.Subject, Method: core.MethodSandboxFileConnect, AuditMethod: claims.MinterMethod})
		// A transfer runs to its end through bex-api's shutdown, as a command
		// stream does (w8-routine/446); its own 5-minute bound is shorter.
		ctx, unhold := s.holdStream(ctx)
		defer unhold()
		// A transfer reports no exit code. Its record ends before the client
		// can read the end of the gateway's response (transferEnd), else with
		// the request, whether the transfer or a reauthorization ended it.
		endRecord := s.transferRecord(ctx, claims.Workspace, claims.ExecutionID)
		defer endRecord()
		ctx, cancel := context.WithTimeout(ctx, sandboxfiles.DefaultTransferTimeout)
		defer cancel()
		// A canceled proxy context stops the gateway request, but alone cannot
		// interrupt a client that stalls its upload or stops reading a download.
		// Bound both directions on the underlying HTTP connection as well.
		controller := http.NewResponseController(w)
		deadline, _ := ctx.Deadline()
		_ = controller.SetReadDeadline(deadline)
		_ = controller.SetWriteDeadline(deadline)
		defer func() {
			_ = controller.SetReadDeadline(time.Time{})
			_ = controller.SetWriteDeadline(time.Time{})
		}()
		ws, raw, err := s.authorizeFileTarget(withResumeWait(ctx, LongResumeWait), AuditVerbTransferFile, FileConnectRequest{OwnerID: claims.Workspace, SandboxID: claims.SandboxID, Operation: claims.Operation, Path: claims.Path})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		defer s.holdActive(ctx, ws, raw)()
		ticket, gateway, err := s.gatewayFileTicket(claims.Subject, claims.KeyAction, ws, raw, claims.Operation, claims.Path)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(p *httputil.ProxyRequest) {
				p.Out.URL = gateway
				p.Out.Host = gateway.Host
				p.Out.Header = make(http.Header)
				p.Out.Header.Set(sandboxfiles.TicketHeader, ticket)
				// The CLI checks the gzip trailer. Keep compressed bytes intact;
				// net/http otherwise transparently decompresses a GET response.
				p.Out.Header.Set("Accept-Encoding", "gzip")
				for _, name := range []string{"Content-Type", "Content-Encoding"} {
					if value := p.In.Header.Get(name); value != "" {
						p.Out.Header.Set(name, value)
					}
				}
				// Go's transport replays a GET with no body (or http.NoBody) when
				// a reused connection closes before any response, and by then the
				// gateway has spent the ticket's nonce: a replayed download
				// answered "409 file ticket already used" (w32/m380). A body
				// without GetBody is never replayed, and an empty one leaves the
				// GET as it was on the wire. A PUT is never replayed.
				if p.Out.Method == http.MethodGet {
					p.Out.Body = io.NopCloser(strings.NewReader(""))
				}
			},
			ModifyResponse: func(res *http.Response) error {
				// The gateway's concurrency refusal is the exec stream's
				// answer, not its plain JSON passed through (w22/m623).
				if res.StatusCode == http.StatusTooManyRequests {
					return errStreamLimit
				}
				res.Body = transferEnd(res, endRecord)
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				if errors.Is(err, errStreamLimit) {
					core.WriteErr(w, err)
					return
				}
				core.WriteErrStatus(w, http.StatusServiceUnavailable, fileGatewayFailure(err))
			},
			FlushInterval: -1,
		}
		proxy.Transport = s.gatewayClient().Transport
		proxy.ServeHTTP(w, r.WithContext(ctx))
	})
}

// transferRecord starts a transfer's record heartbeat and returns its end: the
// heartbeat stops and the record stops once, whichever path ends it first.
func (s *Service) transferRecord(ctx context.Context, workspace, executionID string) (end func()) {
	stopHeartbeat := s.keepExecutionAlive(ctx, workspace, executionID)
	return sync.OnceFunc(func() {
		stopHeartbeat()
		s.stopExecution(ctx, workspace, executionID, nil)
	})
}

// transferEnd runs end before the client can read the end of the gateway's
// response: at once when there is no body (an upload's 204), else when the
// body's last declared byte, its EOF or its error is read, before the proxy
// writes it on. The proxy flushes as it copies (FlushInterval -1), so a record
// stopped only when the handler returned was still open after the client had
// the whole response, and a history read right after the transfer saw it
// running (w32/059).
func transferEnd(res *http.Response, end func()) io.ReadCloser {
	if res.ContentLength == 0 {
		end()
		return res.Body
	}
	return &endOnLastRead{ReadCloser: res.Body, left: res.ContentLength, end: end}
}

type endOnLastRead struct {
	io.ReadCloser
	left int64 // of the declared length; negative when none was declared
	end  func()
}

func (b *endOnLastRead) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.left -= int64(n)
	if err != nil || b.left == 0 {
		b.end()
	}
	return n, err
}

// fileGatewayFailure says why a transfer got no response from the gateway: it
// could not be reached or did not answer in time, or it dropped the
// connection before answering (w32/m380). Both stay 503; the client mints a
// new ticket either way.
func fileGatewayFailure(err error) string {
	var op *net.OpError
	var timeout net.Error
	if (errors.As(err, &op) && op.Op == "dial") || (errors.As(err, &timeout) && timeout.Timeout()) {
		return "sandbox file gateway unavailable"
	}
	return "the sandbox file transfer ended before a response"
}

// gatewayFileTicket signs the gateway half of one file transfer and resolves
// the gateway endpoint it is redeemed at. keyAction is what a bex API key's
// transfer is held to (w9/125), "" for a person's and for bex-api's own.
func (s *Service) gatewayFileTicket(subject, keyAction, ws string, raw osSandbox, operation, path string) (string, *url.URL, error) {
	gateway, err := url.Parse(s.Exec.FileGatewayURL)
	if err != nil || (gateway.Scheme != "http" && gateway.Scheme != "https") || gateway.Host == "" {
		return "", nil, core.ErrSandboxesUnavailable
	}
	now := s.Now()
	claims := sandboxfiles.Claims{
		Subject: subject, Workspace: ws, SandboxID: raw.ID, Namespace: store.SandboxNamespace(ws),
		AgentSessionID: raw.Metadata[metadataAgentSession], Operation: operation, Path: path,
		KeyAction: keyAction,
		IssuedAt:  now.Unix(), ExpiresAt: now.Add(s.Exec.connectTTL()).Unix(),
	}
	// The gateway enforces this too; refusing here keeps bex-api from ever
	// signing a broader platform ticket.
	if !claims.PlatformUploadAllowed(sandboxexec.SystemSubject) {
		return "", nil, fmt.Errorf("%w: platform file tickets only copy agent attachments", core.ErrForbidden)
	}
	ticket, err := sandboxfiles.Mint(s.Exec.Secret, claims)
	if err != nil {
		return "", nil, err
	}
	return ticket, gateway, nil
}

func (s *Service) gatewayClient() *http.Client {
	if s.Exec.Client != nil {
		return s.Exec.Client
	}
	return http.DefaultClient
}
