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
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	neturl "net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const maxCredentialBody = 16 << 10

// mintClockSkew bounds how far a signed mint request's timestamp may be from the
// server clock. The nonce's durable claim is retained for twice this (the full
// accept-then-replay window around issuance) so the single-use record always
// outlives any request the signature would still accept.
const mintClockSkew = 30 * time.Second

// NonceClaimer is the durable single-use guard for internal mint requests. Its
// production wiring is *store.PGStore.ClaimShellNonce — the same authoritative
// INSERT…ON CONFLICT single-use table the gateway's ticket NonceGuard uses, so a
// replayed mint request (identical timestamp+signature+body captured on the
// internal hop) is rejected exactly once across every bex-api replica. A nil
// claimer disables the check (store-off/dev; byte-identical to before the nonce
// existed). The claim is domain-prefixed ("agent-mint:") so a mint nonce and a
// gateway ticket nonce never collide in the shared table.
type NonceClaimer interface {
	ClaimShellNonce(ctx context.Context, nonce string, expiresAt time.Time) (bool, error)
}

// newNonce mints a 256-bit random single-use token for one mint request.
func newNonce() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// serveSignedMint is the shared HMAC-authenticated mint HTTP envelope for every
// gateway→bex-api credential verb (the Git and model flavors). It verifies the
// request signed for kind, unmarshals Req, runs the flavor's mint, and maps the
// domain error to a status — so the skew window, body cap, and status mapping
// live in exactly one place (one implementation per verb). A nil mint (an
// unwired Minter) reports the feature unavailable.
func serveSignedMint[Req, Resp any](w http.ResponseWriter, r *http.Request, secret []byte, kind string, now time.Time, claimer NonceClaimer, nonceOf func(Req) string, mint func(context.Context, Req) (Resp, error)) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(secret) == 0 || mint == nil {
		http.Error(w, "agent credentials unavailable", http.StatusServiceUnavailable)
		return
	}
	req, ok := readSignedRequest(w, r, secret, kind, now, claimer, maxCredentialBody, nonceOf)
	if !ok {
		return
	}
	response, err := mint(r.Context(), req)
	if err != nil {
		status := http.StatusBadGateway
		switch {
		// The named 403s are tested before the ErrForbidden they wrap, so the
		// caller can tell "this workspace has no model key" (the tenant's to
		// fix, worth terminalizing the session for) or "this workspace turned
		// gh off" from an authorization refusal.
		case errors.Is(err, ErrModelKeyMissing):
			status = http.StatusForbidden
			w.Header().Set(RefusalHeader, RefusalModelKeyMissing)
		case errors.Is(err, ErrGitHubCLIOff):
			status = http.StatusForbidden
			level, _ := GitHubCLIOffLevel(err)
			w.Header().Set(RefusalHeader, RefusalGitHubCLIOff)
			w.Header().Set(RefusalLevelHeader, string(level))
		case errors.Is(err, ErrForbidden):
			status = http.StatusForbidden
		case errors.Is(err, ErrInvalidRequest):
			status = http.StatusBadRequest
		case errors.Is(err, ErrModelSessionSpendCapReached):
			// Tested before the monthly cap it wraps.
			status = http.StatusTooManyRequests
			w.Header().Set(RefusalHeader, RefusalModelSessionSpendCapReached)
		case errors.Is(err, ErrModelSpendCapReached):
			status = http.StatusTooManyRequests
			w.Header().Set(RefusalHeader, RefusalModelSpendCapReached)
		case errors.Is(err, ErrBillingBalanceDue):
			status = http.StatusTooManyRequests
			w.Header().Set(RefusalHeader, RefusalBillingBalanceDue)
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	WriteNoStoreJSON(w, http.StatusOK, response)
}

// readSignedRequest is the verification half of every signed gateway→bex-api
// verb: it bounds the body, checks the HMAC in the verb's kind (kindMACInput)
// within the clock skew, decodes Req, and claims its body-bound nonce once. On
// any failure it writes the response itself and reports false.
func readSignedRequest[Req any](w http.ResponseWriter, r *http.Request, secret []byte, kind string, now time.Time, claimer NonceClaimer, maxBody int64, nonceOf func(Req) string) (Req, bool) {
	var req Req
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || int64(len(body)) > maxBody {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return req, false
	}
	if err := Verify(secret, kindMACInput(kind, body), r.Header.Get(TimestampHeader), r.Header.Get(SignatureHeader), now, mintClockSkew); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return req, false
	}
	if err := json.Unmarshal(body, &req); err != nil || carriesVerbKind(body) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return req, false
	}
	// Single-use claim closes the replay window: a captured (timestamp,
	// signature, body) presented again within ±skew carries the same body-bound
	// nonce, so the second claim loses. Only enforced when a claimer is wired
	// (store present); nil is byte-identical to before.
	if claimer != nil && !claimNonce(r.Context(), claimer, nonceOf(req), now) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return req, false
	}
	return req, true
}

// carriesVerbKind reports a body naming a domain-separated verb ("kind", as the
// ADR095 share envelope does). The original verbs carry no kind, so a request
// meant for another verb is refused here even before its own MAC domain fails.
func carriesVerbKind(body []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return false
	}
	_, ok := fields["kind"]
	return ok
}

// claimNonce durably claims a request's single-use nonce. It fails closed: an
// absent nonce (a pre-nonce caller) or a store error is refused, so an on-path
// attacker cannot bypass by stripping the nonce.
func claimNonce(ctx context.Context, claimer NonceClaimer, nonce string, now time.Time) bool {
	if nonce == "" {
		return false
	}
	claimCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	claimed, err := claimer.ClaimShellNonce(claimCtx, "agent-mint:"+nonce, now.Add(2*mintClockSkew))
	return err == nil && claimed
}

// postSignedVerb is the shared client half: sign the request in its verb's
// domain (signedPost), POST it, and decode a validated response. valid rejects a
// well-formed-but-empty response so a broker bug can't hand back a
// credential-less body.
func postSignedVerb[Req, Resp any](ctx context.Context, url string, secret []byte, kind string, now time.Time, httpClient *http.Client, req Req, valid func(Resp) bool) (Resp, error) {
	var zero Resp
	resp, err := signedPost(ctx, url, secret, kind, now, httpClient, req)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusTooManyRequests {
			switch resp.Header.Get(RefusalHeader) {
			case RefusalModelSessionSpendCapReached:
				return zero, ErrModelSessionSpendCapReached
			case RefusalModelSpendCapReached:
				return zero, ErrModelSpendCapReached
			case RefusalBillingBalanceDue:
				return zero, ErrBillingBalanceDue
			}
		}
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
			// Recover the specific refusal when bex-api named it. Absent or unknown
			// header ⇒ the plain ErrForbidden every caller already handles, so an
			// older broker (or the git-credential path, which never sets it) is
			// unchanged. Both named refusals wrap ErrForbidden, so callers that only
			// test for it are unaffected either way.
			switch resp.Header.Get(RefusalHeader) {
			case RefusalModelKeyMissing:
				return zero, ErrModelKeyMissing
			case RefusalGitHubCLIOff:
				return zero, GitHubCLIOff(ParseGitHubCLILevel(resp.Header.Get(RefusalLevelHeader)))
			}
			return zero, ErrForbidden
		}
		return zero, fmt.Errorf("agent credential broker returned status %d", resp.StatusCode)
	}
	var out Resp
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxCredentialBody)).Decode(&out); err != nil || !valid(out) {
		return zero, fmt.Errorf("agent credential broker returned an invalid response")
	}
	return out, nil
}

// signHeaders sets the gateway HMAC over signed (the exact bytes the verb's
// verifier recomputes) on an outgoing internal request.
func signHeaders(header http.Header, secret, signed []byte, now time.Time) {
	timestamp, signature := Sign(secret, signed, now)
	header.Set(TimestampHeader, timestamp)
	header.Set(SignatureHeader, signature)
}

// errBrokerUnavailable is every signed call that got no answer from bex-api.
// The transport cause goes to the gateway's log (logBrokerFailure), never into
// this message, which callers relay (w6/153).
var errBrokerUnavailable = errors.New("agent credential broker unavailable")

// signedPost marshals req, signs it with the shared gateway HMAC behind its
// verb's domain (kindMACInput), so the signature verifies for no other verb,
// and POSTs it. The caller owns the response body.
//
// A pooled connection can be dead before the request is written: a node whose
// conntrack table is full drops the idle connection's service entry, and the
// next segment is balanced to the other bex-api pod, which resets it (w6/153).
// So an attempt bex-api cannot have answered — the dial failed, or a reused
// connection died before any of the answer arrived — goes once more, on a new
// connection, with the same signed bytes. The body's nonce keeps that replay
// single-use: bex-api runs at most one of the two, and a replay it refuses as
// seen (401) is reported unavailable, as the first attempt was.
func signedPost(ctx context.Context, url string, secret []byte, kind string, now time.Time, httpClient *http.Client, req any) (*http.Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	header := http.Header{"Content-Type": {"application/json"}}
	signHeaders(header, secret, kindMACInput(kind, body), now)
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	resp, attempt, err := postOnce(ctx, httpClient, url, header, body)
	if err == nil {
		return resp, nil
	}
	retry := attempt.replayable(ctx, err)
	logBrokerFailure(url, 1, attempt, err, retry)
	if !retry {
		return nil, errBrokerUnavailable
	}
	resp, attempt, err = postOnce(ctx, newConnectionClient(httpClient), url, header, body)
	if err != nil {
		logBrokerFailure(url, 2, attempt, err, false)
		return nil, errBrokerUnavailable
	}
	if resp.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		log.Printf("agent credential broker: POST %s retry refused (401): bex-api refuses a nonce it has already claimed, so the first attempt may have reached it and lost its answer", requestPath(url))
		return nil, errBrokerUnavailable
	}
	log.Printf("agent credential broker: POST %s answered on retry (status %d)", requestPath(url), resp.StatusCode)
	return resp, nil
}

// brokerAttempt is what one POST's trace saw of its connection.
type brokerAttempt struct {
	reused   atomic.Bool
	idle     atomic.Int64 // how long the reused connection sat in the pool, in ns
	answered atomic.Bool  // a byte of the response arrived
}

// replayable reports an attempt bex-api cannot have answered: the dial failed,
// so nothing was sent, or a pooled connection died before any of the answer
// arrived. A timeout spent the caller's budget and may still be running in
// bex-api, and a cancelled context wants no answer, so neither goes again.
func (a *brokerAttempt) replayable(ctx context.Context, err error) bool {
	if ctx.Err() != nil || isTimeout(err) {
		return false
	}
	return isDialFailure(err) || (a.reused.Load() && !a.answered.Load())
}

// postOnce sends one signed POST and traces its connection.
func postOnce(ctx context.Context, client *http.Client, url string, header http.Header, body []byte) (*http.Response, *brokerAttempt, error) {
	attempt := &brokerAttempt{}
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			attempt.reused.Store(info.Reused)
			attempt.idle.Store(int64(info.IdleTime))
		},
		GotFirstResponseByte: func() { attempt.answered.Store(true) },
	}
	httpReq, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, attempt, err
	}
	httpReq.Header = header.Clone()
	resp, err := client.Do(httpReq)
	return resp, attempt, err
}

// newConnectionClient is client with a transport that dials a new connection
// for its one request and closes it after, so a replay never lands on another
// pooled connection that died the same way. A RoundTripper that is not an
// *http.Transport is used as it is.
func newConnectionClient(client *http.Client) *http.Client {
	base, ok := client.Transport.(*http.Transport)
	if client.Transport == nil {
		base, ok = http.DefaultTransport.(*http.Transport)
	}
	if !ok {
		return client
	}
	transport := base.Clone()
	transport.DisableKeepAlives = true
	fresh := *client
	fresh.Transport = transport
	return &fresh
}

// maxLoggedTransportError bounds the transport error a failure line carries.
const maxLoggedTransportError = 200

// logBrokerFailure names one failed attempt's transport cause on the gateway's
// log. The line carries the verb's path, the cause class and the connection's
// reuse, never the request body, so no subject, key or token reaches it.
func logBrokerFailure(url string, n int, attempt *brokerAttempt, err error, retry bool) {
	conn := "new connection"
	if attempt.reused.Load() {
		conn = fmt.Sprintf("reused connection idle %s", time.Duration(attempt.idle.Load()).Round(time.Millisecond))
	}
	next := "giving up"
	if retry {
		next = "retrying on a new connection"
	}
	msg := err.Error()
	if len(msg) > maxLoggedTransportError {
		msg = msg[:maxLoggedTransportError] + "…"
	}
	log.Printf("agent credential broker: POST %s attempt %d failed: cause=%s (%s); %s: %s", requestPath(url), n, transportCause(err), conn, next, msg)
}

// transportCause classifies a transport error for the log: dial (nothing was
// sent), reset, eof (the peer closed the connection), timeout, canceled or
// other.
func transportCause(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case isTimeout(err):
		return "timeout"
	case isDialFailure(err):
		return "dial"
	case errors.Is(err, syscall.ECONNRESET):
		return "reset"
	// net/http's errServerClosedIdle is unexported, so only its text names it.
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), strings.Contains(err.Error(), "server closed idle connection"):
		return "eof"
	default:
		return "other"
	}
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func isDialFailure(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

// requestPath is url's path, the verb a log line names.
func requestPath(raw string) string {
	if u, err := neturl.Parse(raw); err == nil && u.Path != "" {
		return u.Path
	}
	return "(unparsed URL)"
}

// Handler authenticates the gateway→bex-api internal mint request. It is
// mounted only on :8091 and never under the public bex-api router.
type Handler struct {
	Secret []byte
	Minter *Minter
	// Nonce is the single-use replay guard (durable, cross-replica). Wired to the
	// control-plane store in production; nil disables the check (dev/store-off).
	Nonce NonceClaimer
	Now   func() time.Time
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, gitCredentialKind, (*Minter).Mint)
}

// serve answers one mint request signed for kind with the Minter verb mint.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, kind string, mint func(*Minter, context.Context, MintRequest) (MintResponse, error)) {
	var verb func(context.Context, MintRequest) (MintResponse, error)
	if h.Minter != nil {
		verb = func(ctx context.Context, req MintRequest) (MintResponse, error) { return mint(h.Minter, ctx, req) }
	}
	serveSignedMint(w, r, h.Secret, kind, h.now(), h.Nonce, func(req MintRequest) string { return req.Nonce }, verb)
}

// GitHubReadHandler is bex-api's internal mint verb for the gateway's
// read-only GitHub API route (w10/m513): Handler's envelope on its own path,
// minting MintGitHubRead's read-only token instead of the Git credential.
type GitHubReadHandler Handler

func (h *GitHubReadHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*Handler)(h).serve(w, r, gitHubReadCredentialKind, (*Minter).MintGitHubRead)
}

// GitHubWriteHandler is the same envelope on the write verb's path
// (w10/m522), minting MintGitHubWrite's token for one admitted `gh` write.
type GitHubWriteHandler Handler

func (h *GitHubWriteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*Handler)(h).serve(w, r, gitHubWriteCredentialKind, (*Minter).MintGitHubWrite)
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// Client is the gateway's HMAC-authenticated caller for one of bex-api's
// internal token-mint verbs: URL is that verb's, and the method called on it
// must be too, because each signs for its own verb. It never logs or persists
// the returned token.
type Client struct {
	URL    string
	Secret []byte
	HTTP   *http.Client
	Now    func() time.Time
}

// Mint asks InternalMintPath for the session's Git credential.
func (c *Client) Mint(ctx context.Context, req MintRequest) (MintResponse, error) {
	return c.mint(ctx, gitCredentialKind, req)
}

// MintGitHubRead asks InternalGitHubReadMintPath for a read-only credential.
func (c *Client) MintGitHubRead(ctx context.Context, req MintRequest) (MintResponse, error) {
	return c.mint(ctx, gitHubReadCredentialKind, req)
}

// MintGitHubWrite asks InternalGitHubWriteMintPath for the credential of one
// write.
func (c *Client) MintGitHubWrite(ctx context.Context, req MintRequest) (MintResponse, error) {
	return c.mint(ctx, gitHubWriteCredentialKind, req)
}

func (c *Client) mint(ctx context.Context, kind string, req MintRequest) (MintResponse, error) {
	req.Nonce = newNonce()
	return postSignedVerb(ctx, c.URL, c.Secret, kind, c.now(), c.HTTP, req, func(out MintResponse) bool {
		if out.Anonymous {
			return kind == gitCredentialKind && out.Token == ""
		}
		return out.Token != ""
	})
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}
