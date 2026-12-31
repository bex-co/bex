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

// Package modelproxy is the Pod-bound credential-injecting model proxy of the
// isolated SSH gateway (ADR062). A sandbox's agent reaches its model provider
// only through this listener; the reusable BYO model key (ADR047 D7) stays
// entirely on the trusted gateway→vendor hop and never enters the sandbox
// process tree. It mirrors the agentcred Git proxy: verify the direct source
// Pod, mint through bex-api (which reads OpenBao), inject on the upstream hop.
package modelproxy

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

const (
	// Model requests are JSON prompts, not file uploads. Reading the bounded body
	// before opening the credential-bearing upstream request ensures an oversized
	// client cannot stream a prefix to the provider and fail only after the cap.
	// The gateway holds each body whole, so 32 calls at once (BEX_AGENT_MODEL_MAX_CONNS)
	// take up to 128 MiB of its memory; Anthropic's own 32 MB would take 1 GiB.
	// Measured on 2026-12-24 (ADR047 § w36/043): the longest conversations were
	// 335k tokens (Muse Spark 1.3) and 219k (Claude Sonnet 5.5), about 1.3 MiB as
	// text. Their size with images is in model_proxy_request_body_bytes.
	maxModelRequestBodyBytes = 4 << 20
	// Provider streams are copied, not accumulated; this byte ceiling still
	// prevents one exchange from consuming unbounded gateway bandwidth.
	maxModelResponseBodyBytes = 64 << 20
	// Long agent turns remain supported, but every stream has a finite lifetime.
	defaultModelRequestDuration = 2 * time.Hour
)

// What the proxy answers for itself. The agent driver matches this text to tell
// it from a provider's failure, and to name the limit a turn ended on (driver
// src/errors.ts).
const (
	proxyUnavailable         = "model proxy unavailable"
	proxyBusy                = proxyUnavailable + ": too many model requests at once"
	requestBodyTooLarge      = "model request body too large"
	tooManyConcurrent        = "too many concurrent model requests from this sandbox"
	sessionBudgetExhausted   = "model request budget exhausted for this session"
	workspaceBudgetExhausted = "model request budget exhausted for this workspace"
)

// The status of a refused call is one on which the pinned agents pass the text
// on and wait only where that helps (w36/043, driver test/model-limits.test.ts).
// 429 is neither: Codex ends the turn on the first one without the text, and
// Claude Code asks a spent budget again for three minutes. Muse Code asks for
// four minutes on any status.
const (
	// A place frees when another call ends, so the agent waits and retries.
	statusTooManyConcurrent = http.StatusServiceUnavailable
	// No retry gets past a spent budget. 403 would read as a failed sign-in.
	statusBudgetExhausted = http.StatusBadRequest
)

// Broker is the model proxy. It is disabled (Enabled()==false) unless both the
// source-pod resolver and the bex-api model-mint client are wired, so an
// unconfigured deployment simply never starts the listener.
type Broker struct {
	Pods    sshgateway.SessionPodResolver
	API     *agentsession.ModelClient
	Metrics *sshgateway.Metrics
	// HTTP is a test seam; production leaves it nil and the streaming client below
	// is built once; the request context supplies the finite stream lifetime while
	// the connection pool survives across requests.
	HTTP *http.Client
	// Limits bounds concurrent exchanges globally and per source sandbox Pod IP.
	// Production wires configurable values; nil gets secure defaults (32/2).
	Limits *sshgateway.SessionLimiter
	// MaxDuration is a test/config seam for the total request + response lifetime.
	// Zero uses defaultModelRequestDuration.
	MaxDuration time.Duration
	// MaxRequestsPerSession bounds the cumulative provider exchanges ONE agent
	// session may push through the proxy (round-13 #8): every per-exchange bound
	// (concurrency, bytes, duration) resets on completion, so without a cumulative
	// cap malicious repository code running in a live sandbox could loop billable
	// inference for the session's whole lifetime. Process-local and atomic; a
	// gateway restart resets it (accepted — it bounds runaway loops, not spend
	// accounting). <= 0 disables the dimension.
	MaxRequestsPerSession int
	// MaxRequestsPerWorkspace is the same cumulative bound across every session
	// of one workspace (all `<ws>-sandbox` pods share the delegated credential).
	// <= 0 disables the dimension.
	MaxRequestsPerWorkspace int
	// Usage is a test seam for the platform-route usage reporter; nil reports
	// through API. usageRetryDelay overrides the first retry backoff.
	Usage           usageAPI
	usageRetryDelay time.Duration
	// drainStopped and lookupDelay override stoppedDrain and
	// generationLookupBaseDelay in tests.
	drainStopped, lookupDelay time.Duration
	lookups                   atomic.Int64 // generation lookups in flight

	clientOnce sync.Once
	client     *http.Client
	limitsOnce sync.Once
	limits     *sshgateway.SessionLimiter
	budgetOnce sync.Once
	budget     *sshgateway.ExchangeBudget
	usageOnce  sync.Once
	usage      *usageReporter
}

func (b *Broker) Enabled() bool         { return b != nil && b.Pods != nil && b.API != nil }
func (b *Broker) Handler() http.Handler { return http.HandlerFunc(b.serveModel) }

func (b *Broker) serveModel(w http.ResponseWriter, r *http.Request) {
	if !b.Enabled() {
		http.Error(w, proxyUnavailable, http.StatusServiceUnavailable)
		return
	}
	namespace, sessionID, upstreamPath, err := agentsession.ParseModelProxyPath(r.URL.Path)
	if err != nil {
		http.Error(w, "invalid model request", http.StatusBadRequest)
		return
	}
	sourceIP, err := sshgateway.RemoteIP(r.RemoteAddr)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	limiter := b.limiter()
	if ok, scope := limiter.Acquire(sourceIP); !ok {
		b.Metrics.LimitRejected("model_" + scope)
		refusal := tooManyConcurrent
		if scope == "global" {
			refusal = proxyBusy
		}
		http.Error(w, refusal, statusTooManyConcurrent)
		return
	}
	defer limiter.Release(sourceIP)
	defer b.Metrics.ModelCallStarted(limiter.Held(sourceIP))()
	ctx, cancel := context.WithTimeout(r.Context(), b.maxDuration())
	defer cancel()
	r = r.WithContext(ctx)
	tooLarge := func() {
		b.Metrics.LimitRejected("model_request_body")
		b.Metrics.ModelRequestBody(max(r.ContentLength, maxModelRequestBodyBytes+1))
		http.Error(w, requestBodyTooLarge, http.StatusRequestEntityTooLarge)
	}
	if r.ContentLength > maxModelRequestBodyBytes {
		tooLarge()
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxModelRequestBodyBytes+1))
	if err != nil {
		http.Error(w, "invalid model request body", http.StatusBadRequest)
		return
	}
	if len(body) > maxModelRequestBodyBytes {
		tooLarge()
		return
	}
	b.Metrics.ModelRequestBody(int64(len(body)))
	pod, err := b.Pods.ResolveSessionPod(r.Context(), namespace, sourceIP)
	if err != nil {
		b.Metrics.Authentication("rejected_key")
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	verified, err := agentsession.AuthorizeSessionPod(namespace, pod.Name, pod.UID, pod.Labels, sessionID)
	if err != nil {
		b.Metrics.Authentication("rejected_target")
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// A HEAD runs no model: Claude Code sends HEAD /api/hello as it starts, to
	// have a connection open for its first call (w6/490). It is answered here,
	// uncharged, with no mint and nothing sent on. A loop of them learns nothing,
	// since the answer is the same for every path, session state and key, and it
	// is bounded as a loop past the budget is: by the calls at once, each with
	// one Pod lookup. 204, because Claude Code drops the connection after a 200
	// without a Content-Length.
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Cumulative budget (round-13 #8), charged before the mint so an exhausted
	// session is refused before any credential is attached or the provider hit.
	// Both dimensions charge atomically or neither does: a workspace refusal
	// spends no session token (#722, #725, #734). Every request but a HEAD is
	// charged, one the operation allowlist refuses below included (conservative
	// by design — refunds would let a loop probe forever).
	switch b.budgets().Charge(namespace, sessionID, verified.Workspace) {
	case "session":
		b.Metrics.LimitRejected("model_session_budget")
		http.Error(w, sessionBudgetExhausted, statusBudgetExhausted)
		return
	case "workspace":
		b.Metrics.LimitRejected("model_workspace_budget")
		http.Error(w, workspaceBudgetExhausted, statusBudgetExhausted)
		return
	}
	credential, err := b.mintWithRetry(r.Context(), namespace, verified)
	if err != nil {
		switch {
		// ErrModelKeyMissing wraps ErrForbidden, so it MUST be tested first.
		case errors.Is(err, agentsession.ErrModelKeyMissing):
			// No key exists to inject, so report it exactly as the vendor-rejection
			// path below does and let bex-api terminalize now with the actionable
			// reason; otherwise the agent CLI rides its own retry/backoff and the
			// session ends carrying the adapter's raw JSON-RPC text (w1/m136).
			// Safe from a refusal because ModelAuthFailer.Fail re-checks
			// currentSandboxCaller itself.
			b.Metrics.Authentication("missing_model_key")
			b.reportAuthFailure(verified)
			http.Error(w, "forbidden", http.StatusForbidden)
		case errors.Is(err, agentsession.ErrModelSessionSpendCapReached):
			// The session's own maxSpendUSD ceiling (ADR094 D8): the same code
			// and 429 with the session scope, and the session fails.
			b.Metrics.Authentication("model_session_spend_cap_reached")
			b.reportRefusal(verified, b.API.ReportSessionSpendCapReached)
			writeModelRefusalScoped(w, agentsession.ModelSpendCapReachedCode, agentsession.ModelSessionSpendCapReachedReason, agentsession.ModelSpendScopeSession)
		case errors.Is(err, agentsession.ErrModelSpendCapReached):
			// The workspace reached its monthly agent-model spend cap (ADR091
			// D5). Terminalize the session with the readable reason, and
			// answer in the Anthropic error shape so the agent CLI shows the
			// code rather than a bare status.
			b.Metrics.Authentication("model_spend_cap_reached")
			b.reportRefusal(verified, b.API.ReportSpendCapReached)
			writeModelRefusal(w, agentsession.ModelSpendCapReachedCode, agentsession.ModelSpendCapReachedReason)
		case errors.Is(err, agentsession.ErrBillingBalanceDue):
			// An unpaid failed invoice stops model spend at once (ADR091
			// D10.3); same terminal report and Anthropic-shaped 429.
			b.Metrics.Authentication("billing_balance_due")
			b.reportRefusal(verified, b.API.ReportBillingBalanceDue)
			writeModelRefusal(w, agentsession.BillingBalanceDueCode, agentsession.BillingBalanceDueReason)
		case errors.Is(err, agentsession.ErrForbidden):
			// A stale, cross, or post-terminal sandbox asking for a session that is
			// not its own: it learns nothing and must not be able to end a live
			// session, so nothing is reported.
			b.Metrics.Authentication("rejected_target")
			http.Error(w, "forbidden", http.StatusForbidden)
		default:
			http.Error(w, proxyUnavailable, http.StatusBadGateway)
		}
		return
	}
	if !allowedProviderOperation(credential.EndpointHost, r.Method, upstreamPath, r.URL.RawQuery, r.Header.Get("Content-Type")) {
		http.Error(w, "model operation is not allowed", http.StatusForbidden)
		return
	}
	// The platform model route (ADR090) pins the model its platform-owned key
	// may be spent on. body is the already-bounded buffer forwarded below, so
	// the check reads exactly the bytes the vendor will see.
	if credential.PinnedModel != "" && !pinnedModelRequest(body, credential.PinnedModel) {
		http.Error(w, "model not allowed: this workspace's platform model route only serves model "+credential.PinnedModel, http.StatusForbidden)
		return
	}
	// A platform-route inference exchange is metered (w10/m14 t003) and, on
	// OpenRouter, carries the platform data policy (t006); a Chat Completions
	// stream there also asks for its usage. count_tokens generates nothing and
	// is not billed by the provider.
	metered := credential.PinnedModel != "" && meteredOperation[credential.EndpointHost][upstreamPath]
	if metered && credential.EndpointHost == agentsession.OpenRouterHost {
		if upstreamPath == "/v1/chat/completions" {
			body = withStreamUsage(body)
		}
		body = withPlatformDataPolicy(body)
	}
	// A mint-supplied path prefix (a model route's OpenRouter `/api`) is
	// trusted like the host, but still shape-checked so it can only ever add
	// plain path segments in front of the agent's own path.
	if !pathPrefixPattern.MatchString(credential.PathPrefix) {
		http.Error(w, proxyUnavailable, http.StatusBadGateway)
		return
	}
	upstream, err := upstreamURL(credential.EndpointHost, credential.PathPrefix+upstreamPath, r.URL.RawQuery, credential.Scheme)
	if err != nil {
		http.Error(w, proxyUnavailable, http.StatusBadGateway)
		return
	}
	// A metered exchange outlives its client by a short bound, so that the
	// usage of what was already generated still arrives. A BYO exchange ends
	// with its client.
	upstreamCtx, clientLeft := r.Context(), func() {}
	if metered {
		var cancelUpstream func()
		upstreamCtx, clientLeft, cancelUpstream = outliveClient(r.Context(), b.maxDuration(), cmp.Or(b.drainStopped, stoppedDrain))
		defer cancelUpstream()
	}
	request, err := http.NewRequestWithContext(upstreamCtx, r.Method, upstream, bytes.NewReader(body))
	if err != nil {
		http.Error(w, proxyUnavailable, http.StatusBadGateway)
		return
	}
	request.ContentLength = int64(len(body))
	copyForwardableHeaders(request.Header, r.Header)
	// Strip any client-supplied auth (the sandbox holds only a placeholder), then
	// inject the real credential — so the placeholder never reaches the vendor and
	// the injected key is the sole authenticator on the upstream hop.
	injectAuth(request.Header, credential.Scheme, credential.Credential)
	request.Header.Set("User-Agent", "bex-agent-model-proxy/1")
	if metered {
		// The usage tee must read plain bytes; identity is always acceptable
		// to the agent, so the relayed response stays coherent.
		request.Header.Set("Accept-Encoding", "identity")
	}

	started := time.Now().UTC()
	response, err := b.httpClient().Do(request)
	if err != nil {
		if r.Context().Err() == nil {
			// The provider gave no answer: the agent sees this 502, so it is
			// what the report names.
			b.reportUpstreamFailure(verified, http.StatusBadGateway)
		}
		http.Error(w, "model upstream unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	// A 401/403 here is the VENDOR rejecting the injected BYO key (this is past the
	// mint and the operation allowlist), i.e. the workspace's model key is bad or
	// expired — non-transient. Report it so bex-api terminalizes the session in
	// seconds (w5/m80 t003) rather than the agent CLI riding its full retry/backoff
	// (~3min observed). A transient vendor failure (429/5xx) ends nothing: it relays
	// unchanged for the agent's normal retry, and its report only lets bex-api
	// check why the turn failed if the agent gives up (w9/m1195). The vendor
	// response is still relayed below so the sandbox sees a coherent status.
	// Neither is reported once the client left: a stopped turn did not fail.
	if r.Context().Err() == nil {
		if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
			b.Metrics.Authentication("vendor_auth_rejected")
			b.reportAuthFailure(verified)
		} else if agentsession.UpstreamModelFailure(response.StatusCode) {
			b.reportUpstreamFailure(verified, response.StatusCode)
		}
	}
	copyResponseHeaders(w.Header(), response.Header)
	w.WriteHeader(response.StatusCode)
	limited := &io.LimitedReader{R: response.Body, N: maxModelResponseBodyBytes}
	var src io.Reader = limited
	var meter *usageMeter
	if metered && response.StatusCode == http.StatusOK {
		meter = newUsageMeter(response.Header.Get("Content-Type"))
		if enc := response.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
			meter = nil // cannot read the tee; counted as unparsed below
			b.Metrics.ModelUsageReport("unparsed")
			log.Printf("agent model proxy: usage unreadable, upstream sent Content-Encoding %q (session=%s)", enc, verified.SessionID)
		} else {
			src = io.TeeReader(src, meter)
		}
	}
	writeFailed := false
	flushingCopy(w, src, func() bool {
		writeFailed = true
		clientLeft()
		return meter != nil
	})
	// The relay was cut short on this side, by the client or by a bound of the
	// gateway, and not by the provider.
	stopped := writeFailed || r.Context().Err() != nil || limited.N <= 0
	b.Metrics.Authentication("accepted")
	if meter == nil {
		return
	}
	report := agentsession.ModelUsageReport{
		RequestID: id.New(id.AgentModelRequest), SessionID: verified.SessionID, Workspace: verified.Workspace,
		Model: credential.PinnedModel, StartedAt: started,
	}
	tokens, cost, ok := meter.result()
	report.InputTokens, report.OutputTokens, report.CacheReadTokens, report.CacheWriteTokens = tokens[0], tokens[1], tokens[2], tokens[3]
	report.UpstreamCostUSD = cost
	switch {
	case meter.settles(stopped):
		if !stopped {
			b.Metrics.ModelUsageReport("unparsed")
			log.Printf("agent model proxy: a platform-route response carried no usage the meter could read, settling it (session=%s)", verified.SessionID)
		}
		b.settleStopped(stoppedExchange{
			report: report, credential: credential, prompt: body, output: meter.outputChars(),
			generation: cmp.Or(response.Header.Get("X-Generation-Id"), meter.generation),
		})
	case ok:
		// The response is already relayed, so nothing here can delay or fail it.
		b.usageReporter().enqueue(report)
	default:
		// ADR091 D2.4: a provider that broke off or failed is not charged.
		b.Metrics.ModelUsageReport("unparsed")
		log.Printf("agent model proxy: no usage found in a platform-route response the provider broke off or failed, not charged (session=%s)", verified.SessionID)
	}
}

func (b *Broker) usageReporter() *usageReporter {
	b.usageOnce.Do(func() {
		var api usageAPI = b.API
		if b.Usage != nil {
			api = b.Usage
		}
		delay := b.usageRetryDelay
		if delay <= 0 {
			delay = usageRetryBaseDelay
		}
		b.usage = newUsageReporter(api, b.Metrics.ModelUsageReport, delay)
	})
	return b.usage
}

// writeModelRefusal answers a refused exchange (spend cap, balance due) with
// HTTP 429 in the Anthropic Messages error shape, carrying the stable code.
func writeModelRefusal(w http.ResponseWriter, code, reason string) {
	writeModelRefusalScoped(w, code, reason, "")
}

// writeModelRefusalScoped is writeModelRefusal with the refusal's scope named
// in the error body when it has one (the session ceiling, ADR094 D8).
func writeModelRefusalScoped(w http.ResponseWriter, code, reason, scope string) {
	body := map[string]string{
		"type":    "rate_limit_error",
		"code":    code,
		"message": code + ": " + reason,
	}
	if scope != "" {
		body["scope"] = scope
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": body})
}

// failureReportTimeout bounds a detached gateway→bex-api failure report so a
// slow control plane never leaks a goroutine.
const failureReportTimeout = 5 * time.Second

// reportFailure sends one failure report to bex-api, detached (the request
// context ends with the relayed response) and best-effort: a failed report is
// logged as what.
func (b *Broker) reportFailure(what string, req agentsession.ModelMintRequest, report func(context.Context, agentsession.ModelMintRequest) error) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), failureReportTimeout)
		defer cancel()
		if err := report(ctx, req); err != nil {
			log.Printf("agent model proxy: report %s failed (session=%s): %v", what, req.SessionID, err)
		}
	}()
}

// reportRefusal is reportAuthFailure's sibling for a refused mint: report fails
// the session with the refusal's reason.
func (b *Broker) reportRefusal(req agentsession.ModelMintRequest, report func(context.Context, agentsession.ModelMintRequest) error) {
	b.reportFailure("refused mint", req, report)
}

// reportUpstreamFailure tells bex-api the provider answered status, a 429 or a
// 5xx. It ends nothing; the agent retries.
func (b *Broker) reportUpstreamFailure(req agentsession.ModelMintRequest, status int) {
	b.reportFailure("vendor failure", req, func(ctx context.Context, req agentsession.ModelMintRequest) error {
		return b.API.ReportUpstreamFailure(ctx, req, status)
	})
}

// reportAuthFailure tells bex-api to terminalize the session whose BYO key the
// vendor rejected. Single-shot: the Completer reaps the now-failed session's
// sandbox on its next tick, so the report need only land once. If it does not,
// the turn-timeout bound remains the backstop.
func (b *Broker) reportAuthFailure(req agentsession.ModelMintRequest) {
	b.reportFailure("vendor auth rejection", req, b.API.ReportAuthFailure)
}

// mint always revalidates the current session lifecycle through bex-api. Model
// requests are turn-scale, so one internal check per provider exchange is a
// better boundary than allowing a canceled session to ride a credential cache.
// mintModelRetryAttempts / mintModelRetryDelay absorb the create-time race where
// a fast sandbox issues its first model call before bex-api has recorded the live
// sandbox id, so the mint transiently returns ErrForbidden
// (currentSandboxCaller's pod triple can't match an unrecorded id yet). This is
// the same window git-auth-retry.ts handles for the clone path ("403 forbidden
// until the mint broker sees the live sandbox id"), so the model path mirrors it.
// Kept short (≈4s total) so a GENUINELY forbidden mint — a terminated/cross
// session — still fails well within the agent's own request timeout rather than
// hanging the proxied model call.
const (
	mintModelRetryAttempts = 6
	mintModelRetryDelay    = 700 * time.Millisecond
)

// mintWithRetry retries only the transient ErrForbidden of the create-time race
// (see mintModelRetryAttempts); any other error, or a non-forbidden result, is
// returned immediately.
//
// ErrModelKeyMissing is explicitly NOT retried even though it satisfies
// errors.Is(_, ErrForbidden): an absent BYO key is a standing state, not a race,
// so retrying it only spends the full ≈4s budget and floods the audit log with
// identical mint-denied events before failing anyway (w1/m136 — 13 such lines in
// ~5s observed in dev-1).
func (b *Broker) mintWithRetry(ctx context.Context, namespace string, req agentsession.ModelMintRequest) (agentsession.ModelMintResponse, error) {
	var cred agentsession.ModelMintResponse
	var err error
	for attempt := 1; attempt <= mintModelRetryAttempts; attempt++ {
		cred, err = b.mint(ctx, namespace, req)
		if err == nil || !errors.Is(err, agentsession.ErrForbidden) ||
			errors.Is(err, agentsession.ErrModelKeyMissing) || attempt == mintModelRetryAttempts {
			return cred, err
		}
		select {
		case <-ctx.Done():
			return agentsession.ModelMintResponse{}, ctx.Err()
		case <-time.After(mintModelRetryDelay):
		}
	}
	return cred, err
}

func (b *Broker) mint(ctx context.Context, namespace string, req agentsession.ModelMintRequest) (agentsession.ModelMintResponse, error) {
	_ = namespace // retained in the signature to keep the verified call shape explicit.
	return b.API.Mint(ctx, req)
}

func (b *Broker) limiter() *sshgateway.SessionLimiter {
	if b.Limits != nil {
		return b.Limits
	}
	b.limitsOnce.Do(func() { b.limits = sshgateway.NewSessionLimiter(32, 2) })
	return b.limits
}

func (b *Broker) budgets() *sshgateway.ExchangeBudget {
	b.budgetOnce.Do(func() {
		b.budget = sshgateway.NewExchangeBudget(b.MaxRequestsPerSession, b.MaxRequestsPerWorkspace)
	})
	return b.budget
}

func (b *Broker) maxDuration() time.Duration {
	if b.MaxDuration > 0 {
		return b.MaxDuration
	}
	return defaultModelRequestDuration
}

// forwardableHeaders are the request headers the proxy relays verbatim to the
// vendor. Auth headers are deliberately absent (injectAuth sets them); hop-by-hop
// and host headers are dropped so a client cannot smuggle routing or a stale
// Authorization onto the credential-bearing hop.
var forwardableHeaders = []string{
	"Accept", "Accept-Encoding", "Content-Type",
	"Anthropic-Version", "Anthropic-Beta", "OpenAI-Beta", "X-Stainless-Lang",
}

func copyForwardableHeaders(dst, src http.Header) {
	for _, name := range forwardableHeaders {
		if value := src.Get(name); value != "" {
			dst.Set(name, value)
		}
	}
}

// Content-Encoding must travel with the body: the request hop forwards the
// agent's own Accept-Encoding (so Go's transparent gzip handling is disabled
// and the vendor's compressed bytes stream through verbatim), which means a
// gzip response relayed WITHOUT its Content-Encoding header hands the agent's
// JSON parser raw gzip bytes — every Claude turn died on
// `Unexpected token '\x1f'` (the gzip magic number) until it was forwarded.
func copyResponseHeaders(dst, src http.Header) {
	for _, name := range []string{"Content-Type", "Content-Encoding", "Cache-Control", "Anthropic-Version", "X-Request-Id", "Retry-After"} {
		if value := src.Get(name); value != "" {
			dst.Set(name, value)
		}
	}
}

// anthropicOAuthBeta is the beta flag the Anthropic API requires for an OAuth
// (sk-ant-oat) token. The proxy adds it itself so OAuth works regardless of
// whether the in-sandbox agent runs in API-key or OAuth mode — the sandbox only
// holds a placeholder and cannot be relied on to send the right beta header.
const anthropicOAuthBeta = "oauth-2025-04-20"

// injectAuth applies the mint's scheme by first clearing every credential-bearing
// header a client could have set, then setting only the injected one. It is the
// single place the proxy trusts pod identity over the placeholder string.
func injectAuth(header http.Header, scheme, credential string) {
	header.Del("Authorization")
	header.Del("X-Api-Key")
	header.Del("X-Goog-Api-Key")
	switch scheme {
	case agentsession.AuthSchemeAnthropicKey:
		header.Set("X-Api-Key", credential)
	case agentsession.AuthSchemeGoogleKey:
		header.Set("X-Goog-Api-Key", credential)
	case agentsession.AuthSchemeAnthropicOAuth:
		header.Set("Authorization", "Bearer "+credential)
		header.Set("Anthropic-Beta", mergeBeta(header.Get("Anthropic-Beta"), anthropicOAuthBeta))
	default: // AuthSchemeBearer (OpenAI-compatible)
		header.Set("Authorization", "Bearer "+credential)
	}
}

// mergeBeta appends flag to a comma-separated anthropic-beta value without
// duplicating it, preserving any flags the agent already requested.
func mergeBeta(existing, flag string) string {
	if existing == "" {
		return flag
	}
	for _, part := range strings.Split(existing, ",") {
		if strings.TrimSpace(part) == flag {
			return existing
		}
	}
	return existing + "," + flag
}

// pinnedModelRequest reports whether body is one JSON object whose top-level
// "model" member appears exactly once and equals pinned. Duplicate "model"
// keys are refused (parsers disagree on which one wins), as are OpenRouter's
// body-level routing/billing extensions that could reach a different model or
// a paid add-on with the platform key ("models" fallback lists, "plugins"),
// or override the platform data policy ("provider"), and Anthropic's
// "fallbacks", which reruns a declined request on another model: whether bex
// does that is the user's decision (w36/043).
func pinnedModelRequest(body []byte, pinned string) bool {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	matched := 0
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		key, ok := token.(string)
		if !ok {
			return false
		}
		switch key {
		case "model":
			var model string
			if err := decoder.Decode(&model); err != nil || model != pinned {
				return false
			}
			matched++
		case "models", "fallbacks", "plugins", "provider":
			// "provider" is OpenRouter's routing object: the gateway sets the
			// platform data policy itself, so a client one is refused rather
			// than merged (it could only weaken or re-price the route).
			return false
		default:
			var skip json.RawMessage
			if err := decoder.Decode(&skip); err != nil {
				return false
			}
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return false
	}
	if _, err := decoder.Token(); err != io.EOF {
		return false // trailing data after the object
	}
	return matched == 1
}

// pathPrefixPattern bounds ModelMintResponse.PathPrefix to zero or more plain
// path segments.
var pathPrefixPattern = regexp.MustCompile(`^(?:/[A-Za-z0-9_-]+)*$`)

var googleInferencePath = regexp.MustCompile(`^/v1beta/models/[A-Za-z0-9._:-]+:(generateContent|streamGenerateContent|countTokens)$`)

// meteredOperation is each platform route's billed inference paths: on
// OpenRouter Messages (Claude Code) and Chat Completions (DeepSeek Harness,
// ADR114), on Meta Responses (ADR108).
var meteredOperation = map[string]map[string]bool{
	agentsession.OpenRouterHost: {"/v1/messages": true, "/v1/chat/completions": true},
	agentsession.MetaModelHost:  {"/v1/responses": true},
}

// allowedProviderOperation is the confused-deputy boundary: the sandbox can
// invoke only inference operations needed by the installed adapters, not
// account, file, batch, fine-tune, key-management, or deletion APIs that happen
// to share the credential's origin.
func allowedProviderOperation(host, method, path, rawQuery, contentType string) bool {
	if method != http.MethodPost || !jsonContentType(contentType) {
		return false
	}
	switch strings.ToLower(host) {
	case "api.openai.com":
		return rawQuery == "" && (path == "/v1/responses" || path == "/v1/responses/compact" || path == "/v1/chat/completions")
	// Muse Code (ADR108 D6) speaks only the Responses API to Meta.
	case agentsession.MetaModelHost:
		return rawQuery == "" && path == "/v1/responses"
	// OpenRouter is reachable only through a bex-api model route (the dev
	// route, refused in production, or the platform route, ADR090): the mint
	// alone decides the host. DeepSeek Harness (ADR114) speaks Chat
	// Completions to it; Claude Code speaks the same Anthropic Messages
	// operations as to Anthropic, which the gateway relays under OpenRouter's
	// /api prefix.
	case agentsession.OpenRouterHost:
		if path == "/v1/chat/completions" {
			return rawQuery == ""
		}
		fallthrough
	case "api.anthropic.com":
		if path != "/v1/messages" && path != "/v1/messages/count_tokens" {
			return false
		}
		// The Anthropic SDK's beta namespace — the one Claude Code actually uses —
		// addresses the SAME inference operations as `POST /v1/messages?beta=true`
		// (and the count_tokens sibling). Requiring an empty query here therefore
		// refused every real Claude turn with "403 model operation is not allowed",
		// so the flag is admitted explicitly rather than by widening the paths.
		return allowedQuery(rawQuery, map[string]string{"beta": "true"})
	case "generativelanguage.googleapis.com":
		if !googleInferencePath.MatchString(path) {
			return false
		}
		if rawQuery == "" {
			return true
		}
		query, err := url.ParseQuery(rawQuery)
		if err != nil {
			return false
		}
		// Gemini SDKs commonly carry the placeholder in ?key=. It is never
		// forwarded: upstreamURL strips it before the real key is injected.
		query.Del("key")
		return allowedQueryValues(query, map[string]string{"alt": "sse"})
	default:
		return false
	}
}

// allowedQuery admits a query string only when every parameter it carries is
// named in allowed and holds exactly that one value. An empty query always
// passes; an unparseable one never does.
func allowedQuery(rawQuery string, allowed map[string]string) bool {
	if rawQuery == "" {
		return true
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return false
	}
	return allowedQueryValues(query, allowed)
}

func allowedQueryValues(query url.Values, allowed map[string]string) bool {
	for name, values := range query {
		want, ok := allowed[name]
		if !ok || len(values) != 1 || values[0] != want {
			return false
		}
	}
	return true
}

func jsonContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && mediaType == "application/json"
}

// upstreamURL composes the vendor request from the mint's host and the exact
// subpath the agent produced. Only the host comes from the trusted mint; the
// path/query come from the sandbox, so a compromised sandbox can vary the path
// but can never redirect to a different host than its session's registered one.
// The `key` query parameter is stripped for the Google scheme (the credential is
// injected as a header instead).
func upstreamURL(host, path, rawQuery, scheme string) (string, error) {
	if host == "" {
		return "", errors.New("empty model endpoint host")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if scheme == agentsession.AuthSchemeGoogleKey && rawQuery != "" {
		values, err := url.ParseQuery(rawQuery)
		if err == nil {
			values.Del("key")
			rawQuery = values.Encode()
		}
	}
	u := url.URL{Scheme: "https", Host: host, Opaque: "", Path: path, RawQuery: rawQuery}
	// url.URL.String uses Path (already sandbox-supplied, percent-decoded by the
	// server); re-encode via EscapedPath by round-tripping through Parse so a
	// crafted path cannot inject a host or scheme.
	parsed, err := url.Parse(u.String())
	if err != nil || parsed.Host != host || parsed.Scheme != "https" {
		return "", errors.New("invalid upstream url")
	}
	return parsed.String(), nil
}

func (b *Broker) httpClient() *http.Client {
	// An injected client gets the no-follow policy forced (sshgateway.NoFollow
	// carries the rationale; the built-once client below already carries it via
	// sshgateway.NewUpstreamClient).
	if b.HTTP != nil {
		return sshgateway.NoFollow(b.HTTP)
	}
	// Built once so the vendor connection pool survives across requests — a
	// per-turn model path re-dials otherwise.
	//
	// The vendor hop has no response-header bound of its own: the exchange's
	// context (maxDuration) bounds the wait for the first header, and the
	// response byte cap the body (w8-routine/443). A non-streamed call, such as
	// Codex's /v1/responses/compact or a reasoning turn without `stream`, sends
	// its headers only once the whole answer is ready, which on a large context
	// takes minutes. The provider SDKs wait 10 minutes for one, and Devin's
	// agent calls its provider directly.
	b.clientOnce.Do(func() {
		b.client = sshgateway.NewUpstreamClient(0)
	})
	return b.client
}

// flushingCopy streams the upstream body to the client, flushing after each
// chunk so SSE tokens reach the agent as they arrive rather than being buffered.
// When a write fails the client is gone: writeFailed says whether to read src
// on to its end without writing.
func flushingCopy(w http.ResponseWriter, src io.Reader, writeFailed func() bool) {
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	writing := true
	for {
		n, err := src.Read(buf)
		if n > 0 && writing {
			if _, werr := w.Write(buf[:n]); werr != nil {
				if writing = false; !writeFailed() {
					return
				}
			} else if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
