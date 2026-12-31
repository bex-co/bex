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

// Package agentcred is the Pod-bound Git smart-HTTP proxy of the isolated SSH
// gateway (ADR047 D2). Sandboxes can clone and push only their bound repository
// and bex-agent branch, while the raw GitHub installation token stays entirely
// on the trusted gateway->GitHub hop.
package agentcred

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

const (
	maxPacketBytes       = 65520
	maxShallowBoundaries = 1024
	defaultMaxDuration   = 10 * time.Minute

	// defaultMaxResponseBodyBytes bounds one streamed upstream response. The
	// prior 512 MiB ceiling silently truncated any clone whose pack exceeded it
	// — bex-co/web-beancount's 549 MiB pack hit it on EVERY attempt
	// (ags-da9mh5vj596c73en5eq0): io.LimitReader EOF'd cleanly, io.Copy
	// returned nil, the exchange was audited "allowed", and git reported only
	// "unexpected disconnect while reading sideband packet". 4 GiB clears any
	// repo GitHub itself will host (its hard cap warnings start at 5 GB) while
	// still bounding a hostile stream; the cap now also fails LOUD (abort + log
	// + metric), never as a clean-looking end-of-stream.
	defaultMaxResponseBodyBytes = 4 << 30

	// maxReceivePackPrefixBytes is the total-bytes budget for the receive-pack
	// preamble validateReceivePack replays upstream (codex-security 2026-08 F3).
	// The per-packet and per-kind caps above are each individually reasonable
	// but their product is not: 1024 shallow lines of up-to-64 KiB packets is
	// ~64 MiB of resident buffer in the shared gateway. A legitimate preamble
	// (a handful of shallow boundaries plus ≤8 update commands) is kilobytes;
	// anything past this budget is padding, and padding is the attack.
	maxReceivePackPrefixBytes = 1 << 20
)

// Admission bounds used when no limiter is injected; cmd/ssh-gateway supplies
// the configured ones.
const (
	defaultMaxConns       = 64
	defaultMaxConnsPerPod = 4
)

// maxRequestBodyBytes caps one git smart-HTTP request body (a pack upload). A
// legitimate session exchange is source-code sized; the cap exists so a
// hostile Pod cannot drip an unbounded body at the shared gateway (codex
// round-9 #4) — the server read deadline bounds its duration, this bounds its
// bytes.
const maxRequestBodyBytes = 256 << 20

type Broker struct {
	Pods    sshgateway.SessionPodResolver
	API     *agentsession.Client
	Audit   core.AuditSink
	Metrics *sshgateway.Metrics
	Now     func() time.Time
	// Limits bounds concurrent in-flight proxy requests, globally and per
	// source Pod IP (codex round-9 #4): the slot is acquired BEFORE the Pod
	// lookup and credential mint and held for the whole exchange, so a hostile
	// session Pod dripping request bodies cannot stack unbounded goroutines,
	// file descriptors, and Kubernetes API lookups on the shared gateway. nil
	// gets a private limiter with the defaults (64 global, 4 per source).
	Limits *sshgateway.SessionLimiter
	// UpstreamOrigin and HTTP are test seams. Production leaves the origin empty,
	// which fixes every credential-bearing request to HTTPS github.com.
	UpstreamOrigin          string
	HTTP                    *http.Client
	MaxDuration             time.Duration
	MaxRequestsPerSession   int
	MaxRequestsPerWorkspace int
	// PullRequests is the bex-api PR verb (ADR090) behind the fifth path
	// segment `pull-request`. nil answers that route 503.
	PullRequests *agentsession.PullRequestClient
	// PullRequestComments is the bex-api comment verb (ADR047 D11) behind the
	// path tail `pull-request/comment`. nil answers that route 503.
	PullRequestComments *agentsession.PullRequestCommentClient
	// PullRequestReviews is the bex-api review verb of a session started to
	// review a pull request (ADR047 D11) behind the path tail
	// `pull-request/review`. nil answers that route 503.
	PullRequestReviews *agentsession.PullRequestReviewClient
	// PullRequestReady and PullRequestMerges are the bex-api mark-ready and
	// merge verbs (w10/m538) behind the path tails `pull-request/ready` and
	// `pull-request/merge`. nil answers that route 503.
	PullRequestReady  *agentsession.PullRequestReadyClient
	PullRequestMerges *agentsession.PullRequestMergeClient
	// Files is the bex-api share verb (ADR095 D6) behind ShareFileProxyPath.
	// nil ⇒ the route answers unavailable.
	Files *agentsession.ShareFileClient
	// Results is the bex-api structured-result verb (ADR094 D5) behind
	// ResultProxyPath. nil ⇒ the route answers unavailable.
	Results *agentsession.ResultClient
	// Spawns is the bex-api child-session verbs (ADR102 D9) behind
	// SpawnProxyPath. nil ⇒ the route answers unavailable.
	Spawns *agentsession.SpawnClient
	// MaxResponseBytes bounds one streamed upstream response body; 0 means
	// defaultMaxResponseBodyBytes. Exceeding it aborts the exchange loudly.
	MaxResponseBytes int64
	// GitHubRead mints the read-only credential of the github-api route
	// (w10/m513) through bex-api's InternalGitHubReadMintPath. nil answers that
	// route 503.
	GitHubRead *agentsession.Client
	// GitHubWrite mints the credential of one write the github-api route
	// admitted (w10/m522) through bex-api's InternalGitHubWriteMintPath. nil
	// answers every write 503; reads are unaffected.
	GitHubWrite *agentsession.Client
	// GitHubAPIOrigin is a test seam; production leaves it empty, which fixes
	// every github-api request to https://api.github.com.
	GitHubAPIOrigin string
	// MaxGitHubAPIRequestsPerSession and MaxGitHubAPIRequestsPerWorkspace
	// budget the github-api route on its own, so gh reads can never spend the
	// Git exchanges a session needs to deliver; <= 0 disables a dimension.
	MaxGitHubAPIRequestsPerSession   int
	MaxGitHubAPIRequestsPerWorkspace int
	// redirectAllowed replaces the storage-host redirect rule in tests.
	redirectAllowed func(*url.URL) bool

	// clientOnce/client memoize the default upstream client so its connection
	// pool is reused across requests (see httpClient).
	clientOnce sync.Once
	client     *http.Client

	// limitsOnce/limits memoize the default limiter (see limiter).
	limitsOnce sync.Once
	limits     *sshgateway.SessionLimiter
	budgetOnce sync.Once
	budget     *sshgateway.ExchangeBudget

	githubAPIBudgetOnce sync.Once
	githubAPIBudget     *sshgateway.ExchangeBudget
}

// limiter returns the admission limiter, memoizing the default so acquire and
// release always land on the SAME instance — a per-call instance makes the cap
// count nothing.
func (b *Broker) limiter() *sshgateway.SessionLimiter {
	if b.Limits != nil {
		return b.Limits
	}
	// Explicit rather than NewSessionLimiter's zero-value defaults, which are
	// tuned for SSH sessions (100/5) and would silently redefine this proxy's
	// documented bound.
	b.limitsOnce.Do(func() { b.limits = sshgateway.NewSessionLimiter(defaultMaxConns, defaultMaxConnsPerPod) })
	return b.limits
}

func (b *Broker) Enabled() bool         { return b != nil && b.Pods != nil && b.API != nil }
func (b *Broker) Handler() http.Handler { return http.HandlerFunc(b.serveGit) }

// ShareFileHandler serves the sandbox's share route (ADR095 D6).
func (b *Broker) ShareFileHandler() http.Handler { return http.HandlerFunc(b.serveShareFile) }

// admissionRefusal names why admit turned a request away, so each route can
// answer in its own error shape.
type admissionRefusal int

const (
	refusedSource admissionRefusal = iota
	refusedConcurrency
	refusedPod
	refusedTarget
	refusedSessionBudget
	refusedWorkspaceBudget
)

// admission is an admitted request: r carries the bounded context, verified is
// the label-authorized target, and release frees the concurrency slot and the
// timeout — callers defer it. freeSlot frees only the slot, early, for a
// request that idles past admission while its context stays live.
type admission struct {
	r        *http.Request
	pod      sshgateway.SessionPod
	verified agentsession.MintRequest
	release  func()
	freeSlot func()
}

// podAuthorizer binds a resolved source Pod to the request's claimed target:
// the branch-scoped label digests for Git and the PR verb (authorizeBranch),
// the session label alone for the share route.
type podAuthorizer func(namespace string, pod sshgateway.SessionPod) (agentsession.MintRequest, error)

// authorizeBranch is the Git and PR-verb rule: the Pod's labels must bind the
// claimed session, repository and branch.
func authorizeBranch(claimed agentsession.MintRequest) podAuthorizer {
	return func(namespace string, pod sshgateway.SessionPod) (agentsession.MintRequest, error) {
		return agentsession.AuthorizePod(namespace, pod.Name, pod.UID, pod.Labels, claimed)
	}
}

// authorizeSession is the share route's rule: the Pod's labels must bind the
// claimed session; a repo-less session has no repository or branch to check.
func authorizeSession(sessionID string) podAuthorizer {
	return func(namespace string, pod sshgateway.SessionPod) (agentsession.MintRequest, error) {
		verified, err := agentsession.AuthorizeSessionPod(namespace, pod.Name, pod.UID, pod.Labels, sessionID)
		return agentsession.MintRequest{SessionID: verified.SessionID, Workspace: verified.Workspace,
			PodName: verified.PodName, PodUID: verified.PodUID}, err
	}
}

// admit is the shared gate in front of every sandbox route (Git, the PR verb
// and the share route): admission before any stateful work (codex round-9 #4)
// — the concurrency slot is held across the Pod lookup and everything after
// it, under one timeout — then the source-IP Pod binding, authorize, and the
// per-session/workspace caps of the route's budget. On refusal it records the
// metric, calls refuse, and reports false. Every route but github-api charges
// the Git budget, whose git_ metric labels keep their name for dashboard
// continuity.
func (b *Broker) admit(r *http.Request, namespace string, authorize podAuthorizer, budget routeBudget, refuse func(admissionRefusal)) (admission, bool) {
	sourceIP, err := sshgateway.RemoteIP(r.RemoteAddr)
	if err != nil {
		refuse(refusedSource)
		return admission{}, false
	}
	limiter := b.limiter()
	if ok, scope := limiter.Acquire(sourceIP); !ok {
		b.Metrics.LimitRejected(scope)
		refuse(refusedConcurrency)
		return admission{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), b.maxDuration())
	freeSlot := sync.OnceFunc(func() { limiter.Release(sourceIP) })
	release := func() {
		cancel()
		freeSlot()
	}
	r = r.WithContext(ctx)
	pod, err := b.Pods.ResolveSessionPod(ctx, namespace, sourceIP)
	if err != nil {
		b.Metrics.Authentication("rejected_key")
		refuse(refusedPod)
		release()
		return admission{}, false
	}
	verified, err := authorize(namespace, pod)
	if err != nil {
		b.Metrics.Authentication("rejected_target")
		refuse(refusedTarget)
		release()
		return admission{}, false
	}
	// Both dimensions charge atomically or neither does: a workspace refusal
	// spends no session token (#722, #725, #734).
	switch budget.Charge(namespace, verified.SessionID, verified.Workspace) {
	case "session":
		b.Metrics.LimitRejected(budget.label + "_session_budget")
		refuse(refusedSessionBudget)
		release()
		return admission{}, false
	case "workspace":
		b.Metrics.LimitRejected(budget.label + "_workspace_budget")
		refuse(refusedWorkspaceBudget)
		release()
		return admission{}, false
	}
	return admission{r: r, pod: pod, verified: verified, release: release, freeSlot: freeSlot}, true
}

func (b *Broker) serveGit(w http.ResponseWriter, r *http.Request) {
	if !b.Enabled() {
		http.Error(w, "git proxy unavailable", http.StatusServiceUnavailable)
		return
	}
	namespace, mintRequest, service, err := parseProxyPath(r.URL.Path)
	// A repository environment build (ADR111) only clones and fetches: no
	// push and no pull-request verb, whatever its credential would allow.
	if err == nil && agentsession.IsBuildPrincipal(mintRequest.SessionID) && !uploadPackRequest(r, service) {
		b.Metrics.Authentication("rejected_target")
		http.Error(w, "a repository environment build may only clone", http.StatusForbidden)
		return
	}
	if err == nil && service == agentsession.PullRequestProxySegment {
		b.servePullRequest(w, r, namespace, mintRequest)
		return
	}
	if err == nil && service == agentsession.PullRequestCommentProxySegment {
		b.servePullRequestComment(w, r, namespace, mintRequest)
		return
	}
	if err == nil && service == agentsession.PullRequestReviewProxySegment {
		b.servePullRequestReview(w, r, namespace, mintRequest)
		return
	}
	if err == nil && service == agentsession.PullRequestReadyProxySegment {
		b.servePullRequestReady(w, r, namespace, mintRequest)
		return
	}
	if err == nil && service == agentsession.PullRequestMergeProxySegment {
		b.servePullRequestMerge(w, r, namespace, mintRequest)
		return
	}
	if err == nil && service == agentsession.GitHubAPIProxySegment {
		b.serveGitHubAPI(w, r, namespace, mintRequest)
		return
	}
	if err != nil || !validGitRequest(r, service) {
		http.Error(w, "invalid git request", http.StatusBadRequest)
		return
	}
	admitted, ok := b.admit(r, namespace, authorizeBranch(mintRequest), b.gitBudget(), func(refusal admissionRefusal) {
		switch refusal {
		case refusedConcurrency:
			http.Error(w, "too many concurrent git requests from this sandbox", http.StatusTooManyRequests)
		case refusedSessionBudget:
			http.Error(w, "git request budget exhausted for this session", http.StatusTooManyRequests)
		case refusedWorkspaceBudget:
			http.Error(w, "git request budget exhausted for this workspace", http.StatusTooManyRequests)
		default:
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	})
	if !ok {
		return
	}
	defer admitted.release()
	r, pod, verified := admitted.r, admitted.pod, admitted.verified
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	body := io.Reader(r.Body)
	// contentLength is what the upstream request advertises. A gzipped
	// receive-pack body is decompressed below, so its wire Content-Length no
	// longer describes the forwarded stream and that path switches to -1
	// (chunked), which GitHub accepts.
	contentLength := r.ContentLength
	if service == "git-receive-pack" && r.Method == http.MethodPost {
		raw := body
		if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
			// git gzips any smart-HTTP RPC body over 1 KiB (remote-curl.c
			// post_rpc), so a push in the 1 KiB–postBuffer band arrives
			// compressed. validateReceivePack speaks plaintext pkt-lines, so the
			// push is validated AND forwarded decompressed (the encoding header
			// is never forwarded for this service). The decompressed stream gets
			// its own byte cap: the MaxBytesReader above bounds only the
			// compressed wire bytes, and gzip expands.
			gz, gzErr := gzip.NewReader(r.Body)
			if gzErr != nil {
				http.Error(w, "invalid git request", http.StatusBadRequest)
				return
			}
			defer gz.Close()
			raw = http.MaxBytesReader(nil, io.NopCloser(gz), maxRequestBodyBytes)
			contentLength = -1
		}
		body, err = validateReceivePack(raw, verified.Branch)
		if err != nil {
			b.Metrics.Authentication("rejected_target")
			http.Error(w, "push is not confined to the session branch", http.StatusForbidden)
			return
		}
	}
	credential, err := b.API.Mint(r.Context(), verified)
	if err != nil {
		if errors.Is(err, agentsession.ErrForbidden) {
			b.Metrics.Authentication("rejected_target")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		b.failUpstream("mint", service, verified, err)
		http.Error(w, "git proxy unavailable", http.StatusBadGateway)
		return
	}
	upstream, err := b.upstreamURL(verified.Repository, service, r.URL.RawQuery)
	if err != nil {
		b.failUpstream("request", service, verified, err)
		http.Error(w, "git proxy unavailable", http.StatusBadGateway)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method, upstream, body)
	if err != nil {
		b.failUpstream("request", service, verified, err)
		http.Error(w, "git proxy unavailable", http.StatusBadGateway)
		return
	}
	request.ContentLength = contentLength
	if !credential.Anonymous {
		request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(credential.Username+":"+credential.Token)))
	}
	request.Header.Set("User-Agent", "bex-agent-git-proxy/1")
	forwarded := []string{"Accept", "Content-Type", "Git-Protocol"}
	if service != "git-receive-pack" {
		// git gzips the upload-pack negotiation body of any many-ref repo
		// (> 1 KiB, remote-curl.c post_rpc); forwarding those bytes without
		// their encoding makes GitHub 400 the pack fetch (w5/m82, session
		// ags-da9l9e5a801s739cb2ig). receive-pack is decompressed before
		// validation and forwarded plain, so its encoding header must NOT
		// follow the body.
		forwarded = append(forwarded, "Content-Encoding")
	}
	for _, name := range forwarded {
		if value := r.Header.Get(name); value != "" {
			request.Header.Set(name, value)
		}
	}
	response, err := b.httpClient().Do(request)
	if err != nil {
		b.failUpstream("network", service, verified, err)
		http.Error(w, "git upstream unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	// GitHub smart HTTP succeeds with 200. Do not reflect error bodies or auth
	// challenges from the credential-bearing hop into the untrusted sandbox.
	if response.StatusCode != http.StatusOK {
		b.failUpstream("refused", service, verified, fmt.Errorf("upstream status %d", response.StatusCode))
		http.Error(w, "git upstream refused request", http.StatusBadGateway)
		return
	}
	for _, name := range []string{"Content-Type", "Cache-Control"} {
		if value := response.Header.Get(name); value != "" {
			w.Header().Set(name, value)
		}
	}
	w.WriteHeader(http.StatusOK)
	relay := io.Copy
	if service == "git-receive-pack" {
		relay = relayReceivePackReport
	}
	b.relayCapped(w, r, response.Body, b.maxResponseBytes(), service, verified, relay)
	b.Metrics.Authentication("accepted")
	core.RecordAuditEvent(r.Context(), b.Audit, core.AuditEvent{
		Caller: pod.Name, CallerMethod: "sandbox", Verb: agentsession.AuditVerbProxyCredential,
		Resource: core.WorkspaceObject(verified.Workspace), Target: "agent-session:" + verified.SessionID,
		TargetName: verified.Repository, Outcome: core.AuditAllowed, At: b.now(),
	})
}

// relayCapped streams an upstream body to the sandbox — never buffered —
// under a byte budget, once the status is written. Both failure shapes abort
// the connection mid-stream (the status is already on the wire, so aborting
// is the only honest signal left) AND are logged/counted: a budget overflow
// or a broken stream must never fall through to the caller's "accepted"
// metric and allowed audit, which is exactly how the 512 MiB truncation hid
// for ten days (w5/m82 follow-on).
func (b *Broker) relayCapped(w http.ResponseWriter, r *http.Request, body io.Reader, budget int64, service string, verified agentsession.MintRequest, relay func(io.Writer, io.Reader) (int64, error)) {
	if deadline, ok := r.Context().Deadline(); ok {
		_ = http.NewResponseController(w).SetWriteDeadline(deadline)
	}
	copied, copyErr := relay(w, io.LimitReader(body, budget+1))
	if copied > budget {
		b.failUpstream("response_cap", service, verified, fmt.Errorf("upstream response exceeded the %d-byte budget", budget))
		panic(http.ErrAbortHandler)
	}
	if copyErr != nil {
		b.failUpstream("stream", service, verified, copyErr)
		panic(http.ErrAbortHandler)
	}
}

// failUpstream names the gateway-side cause of a 502 that the sandbox will
// otherwise only ever see as an opaque "RPC failed" (diagnosing session
// ags-da9l9e5a801s739cb2ig required reconstructing this hop from the DB audit
// trail — the gateway logged nothing). Bounded identifiers only: the
// credential, headers, and request bytes never appear; mint/network error
// strings are already sanitized by their producers.
func (b *Broker) failUpstream(cause, service string, verified agentsession.MintRequest, err error) {
	b.Metrics.GitProxyUpstreamFailure(cause)
	log.Printf("agent git proxy: %s failure (service=%s session=%s repo=%s): %v", cause, service, verified.SessionID, verified.Repository, err)
}

// routeBudget is the exchange budget a route charges and the prefix of its
// limit metric's labels.
type routeBudget struct {
	*sshgateway.ExchangeBudget
	label string
}

func (b *Broker) budgets() *sshgateway.ExchangeBudget {
	b.budgetOnce.Do(func() {
		b.budget = sshgateway.NewExchangeBudget(b.MaxRequestsPerSession, b.MaxRequestsPerWorkspace)
	})
	return b.budget
}

// gitBudget is the budget every route but github-api charges.
func (b *Broker) gitBudget() routeBudget { return routeBudget{b.budgets(), "git"} }

func (b *Broker) maxDuration() time.Duration {
	if b.MaxDuration > 0 {
		return b.MaxDuration
	}
	return defaultMaxDuration
}

func (b *Broker) maxResponseBytes() int64 {
	if b.MaxResponseBytes > 0 {
		return b.MaxResponseBytes
	}
	return defaultMaxResponseBodyBytes
}

func parseProxyPath(path string) (string, agentsession.MintRequest, string, error) {
	if !strings.HasPrefix(path, agentsession.GitProxyPath) {
		return "", agentsession.MintRequest{}, "", agentsession.ErrInvalidRequest
	}
	parts := strings.SplitN(strings.TrimPrefix(path, agentsession.GitProxyPath), "/", 5)
	if len(parts) != 5 {
		return "", agentsession.MintRequest{}, "", agentsession.ErrInvalidRequest
	}
	decode := func(value string) (string, error) {
		raw, err := base64.RawURLEncoding.DecodeString(value)
		return string(raw), err
	}
	namespace, err := decode(parts[0])
	if err != nil {
		return "", agentsession.MintRequest{}, "", err
	}
	sessionID, err := decode(parts[1])
	if err != nil {
		return "", agentsession.MintRequest{}, "", err
	}
	repository, err := decode(parts[2])
	if err != nil {
		return "", agentsession.MintRequest{}, "", err
	}
	branch, err := decode(parts[3])
	if err != nil {
		return "", agentsession.MintRequest{}, "", err
	}
	service := ""
	switch parts[4] {
	case "info/refs":
		service = "info/refs"
	case "git-upload-pack", "git-receive-pack", agentsession.PullRequestProxySegment, agentsession.PullRequestCommentProxySegment,
		agentsession.PullRequestReviewProxySegment, agentsession.PullRequestReadyProxySegment, agentsession.PullRequestMergeProxySegment:
		service = parts[4]
	default:
		// The github-api route (w10/m513) carries a GitHub API path after its
		// segment; serveGitHubAPI reads it from the escaped URL path.
		if strings.HasPrefix(parts[4], agentsession.GitHubAPIProxySegment+"/") {
			service = agentsession.GitHubAPIProxySegment
			break
		}
		return "", agentsession.MintRequest{}, "", agentsession.ErrInvalidRequest
	}
	return namespace, agentsession.MintRequest{SessionID: sessionID, Repository: repository, Branch: branch}, service, nil
}

// uploadPackRequest reports a clone or fetch exchange: the upload-pack
// advertisement or its RPC.
func uploadPackRequest(r *http.Request, service string) bool {
	return service == "git-upload-pack" || (service == "info/refs" && r.URL.Query().Get("service") == "git-upload-pack")
}

func validGitRequest(r *http.Request, service string) bool {
	if service == "info/refs" {
		return r.Method == http.MethodGet && (r.URL.Query().Get("service") == "git-upload-pack" || r.URL.Query().Get("service") == "git-receive-pack")
	}
	return r.Method == http.MethodPost && r.URL.RawQuery == "" && strings.EqualFold(r.Header.Get("Content-Type"), "application/x-"+service+"-request")
}

// validateReceivePack refuses a push unless every ref it updates is the
// session's own branch, and returns the bytes it read together with the rest
// of the stream so the request can be forwarded upstream unchanged.
//
// A body with no update command is accepted: it names no ref, so it cannot
// leave the session branch, and git's HTTP transport sends exactly such a
// request on purpose. A push larger than http.postBuffer arrives chunked,
// which remote-curl cannot rewind, so before sending it (remote-curl.c,
// probe_rpc) it POSTs a body of just the flush packet "0000" to learn whether
// the server will answer such a request at all. Refusing that probe made every
// large push from a sandbox fail before its pack was ever sent.
func validateReceivePack(body io.Reader, branch string) (io.Reader, error) {
	reader := bufio.NewReader(body)
	var prefix bytes.Buffer
	commands := 0
	shallows := 0
	for {
		header := make([]byte, 4)
		if _, err := io.ReadFull(reader, header); err != nil {
			return nil, err
		}
		prefix.Write(header)
		if string(header) == "0000" {
			break
		}
		length, err := strconv.ParseUint(string(header), 16, 16)
		if err != nil || length < 4 || length > maxPacketBytes {
			return nil, agentsession.ErrForbidden
		}
		packet := make([]byte, int(length)-4)
		if _, err := io.ReadFull(reader, packet); err != nil {
			return nil, err
		}
		prefix.Write(packet)
		// The product of the per-packet cap and the per-kind counts bounds
		// nothing by itself; the accumulated replay buffer is what the process
		// pays for, so it gets its own explicit budget (codex-security 2026-08
		// F3). Fail closed on the padding that would otherwise reach it.
		if prefix.Len() > maxReceivePackPrefixBytes {
			return nil, agentsession.ErrForbidden
		}
		line := strings.TrimSuffix(string(packet), "\n")
		// receive-pack permits zero or more `shallow <oid>` declarations
		// before the command list. They describe clone history boundaries and
		// do not name a ref, so preserve them while still validating and
		// bounding their shape. A shallow declaration after a command, or one
		// carrying a capability suffix, fails closed. The shape test is the
		// exact single-space git wire form, NOT strings.Fields tolerance:
		// whitespace padding must not reach the per-packet maximum (2026-08
		// F3) — "shallow" + N spaces + oid is malformed here even though a
		// Fields-based two-field check would accept it.
		if commands == 0 && !strings.ContainsRune(line, 0) && strings.HasPrefix(line, "shallow ") {
			oid := line[len("shallow "):]
			if strings.ContainsAny(oid, " \t") {
				return nil, agentsession.ErrForbidden
			}
			shallows++
			if shallows > maxShallowBoundaries || !validObjectID(oid) {
				return nil, agentsession.ErrForbidden
			}
			continue
		}
		if nul := strings.IndexByte(line, 0); nul >= 0 {
			// Only the first update command may advertise capabilities.
			if commands != 0 {
				return nil, agentsession.ErrForbidden
			}
			line = line[:nul]
		}
		// Same exact wire form as above: git takes every byte after the second
		// space as the ref name, so the comparison must too.
		fields := strings.Split(line, " ")
		if len(fields) != 3 || fields[2] != "refs/heads/"+branch || !validObjectID(fields[0]) || !validObjectID(fields[1]) || allZero(fields[1]) {
			return nil, agentsession.ErrForbidden
		}
		commands++
		if commands > 8 {
			return nil, agentsession.ErrForbidden
		}
	}
	return io.MultiReader(bytes.NewReader(prefix.Bytes()), reader), nil
}

// workflowRefusal is how GitHub words a ref update it refuses because the
// update changes a workflow file and the token lacks workflows:write.
var workflowRefusal = []byte("without `workflows` permission")

// workflowRefusalExplanation is that refusal in plain words, as side-band
// progress packets, which git prints as "remote: bex: …".
var workflowRefusalExplanation = sidebandProgress(
	"bex: GitHub refused this push because it changes a file under .github/workflows/, and the GitHub App bex pushes with has not been granted the Workflows permission on this repository.",
	"bex: GitHub compares a new branch with the default branch, so a branch that started from an older commit changes every workflow file the default branch has changed since.",
	"bex: If you did not edit a workflow, run `git fetch origin HEAD && git merge FETCH_HEAD`, then push again.",
	"bex: A change to a workflow file itself can be pushed only once an owner of the repository's GitHub account approves the Workflows permission for that App; tell the user.",
)

func sidebandProgress(lines ...string) []byte {
	var packets bytes.Buffer
	for _, line := range lines {
		fmt.Fprintf(&packets, "%04x\x02%s\n", len(line)+6, line)
	}
	return packets.Bytes()
}

// relayReceivePackReport copies a receive-pack response, GitHub's report on
// each ref update, to w as io.Copy would, and returns the upstream bytes it
// read. Before the side-band packet in which GitHub refuses an update for want
// of the workflows permission, it inserts workflowRefusalExplanation (w10/014),
// so the agent reads why and what to do ahead of git's raw "[remote rejected]"
// line. A response that is not side-band framed is copied unchanged.
func relayReceivePackReport(w io.Writer, upstream io.Reader) (int64, error) {
	var read int64
	var tail []byte
	explained := false
	// passThrough writes chunk and, unless the stream already ended, copies the
	// rest unchanged. A stream cut short ends cleanly, as io.Copy's would.
	passThrough := func(chunk []byte, readErr error) (int64, error) {
		if _, err := w.Write(chunk); err != nil {
			return read, err
		}
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			return read, nil
		}
		if readErr != nil {
			return read, readErr
		}
		rest, err := io.Copy(w, upstream)
		return read + rest, err
	}
	header := make([]byte, 4)
	for {
		n, err := io.ReadFull(upstream, header)
		read += int64(n)
		if err != nil {
			return passThrough(header[:n], err)
		}
		length, err := strconv.ParseUint(string(header), 16, 16)
		if err != nil || length > maxPacketBytes {
			return passThrough(header, nil) // not pkt-lines
		}
		if length <= 4 { // a flush or an empty packet
			if _, err := w.Write(header); err != nil {
				return read, err
			}
			continue
		}
		packet := make([]byte, length)
		copy(packet, header)
		n, err = io.ReadFull(upstream, packet[4:])
		read += int64(n)
		if err != nil {
			return passThrough(packet[:4+n], err)
		}
		band := packet[4]
		if band < 1 || band > 3 {
			return passThrough(packet, nil) // no side-band to speak on
		}
		if band == 1 && !explained {
			// The refusal may straddle two packets of the band-1 stream.
			seen := append(tail, packet[5:]...)
			if bytes.Contains(seen, workflowRefusal) {
				explained = true
				if _, err := w.Write(workflowRefusalExplanation); err != nil {
					return read, err
				}
			}
			tail = bytes.Clone(seen[max(0, len(seen)-len(workflowRefusal)+1):])
		}
		if _, err := w.Write(packet); err != nil {
			return read, err
		}
	}
}

func validObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func allZero(value string) bool { return strings.Trim(value, "0") == "" }

func (b *Broker) upstreamURL(repository, service, query string) (string, error) {
	origin := b.UpstreamOrigin
	if origin == "" {
		origin = "https://github.com"
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New("invalid git upstream")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/" + repository + ".git/" + service
	parsed.RawQuery = query
	return parsed.String(), nil
}

// gitResponseHeaderTimeout bounds time-to-first-response-header for the
// upstream Git hop; the pack body itself is deliberately unbounded (see
// sshgateway.NewUpstreamClient).
const gitResponseHeaderTimeout = 30 * time.Second

func (b *Broker) httpClient() *http.Client {
	// An injected client gets the no-follow policy forced (sshgateway.NoFollow
	// carries the rationale).
	if b.HTTP != nil {
		return sshgateway.NoFollow(b.HTTP)
	}
	// Built once so the connection pool survives across requests: a per-request
	// client re-dials and re-handshakes TLS to the forge on every clone/push.
	b.clientOnce.Do(func() {
		b.client = sshgateway.NewUpstreamClient(gitResponseHeaderTimeout)
	})
	return b.client
}

func (b *Broker) now() time.Time {
	if b.Now != nil {
		return b.Now().UTC()
	}
	return time.Now().UTC()
}
