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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// RateLimiter is a per-caller token-bucket limiter shared across all three API
// surfaces (REST, GraphQL, MCP). Each caller gets its own bucket; idle buckets
// are evicted after limiterIdle to prevent unbounded map growth.
//
// Callers are keyed by their authenticated identity Subject (populated by the
// auth middleware), falling back to remote IP for unauthenticated paths (webhooks
// run outside the auth gate and are exempt by design).
//
// When SetSharedStore is wired (w8/m579), all replicas share one control-plane
// Postgres token-bucket table and fall back fail-open to the local buckets on
// store outage.
type RateLimiter struct {
	*core.KeyedRateLimiter[string]
	// Workspace resolves authenticated callers to a shared aggregate bucket.
	// When wired, a request must pass both its subject bucket and its workspace
	// bucket, so minting more API keys cannot multiply workspace throughput.
	Workspace core.WorkspaceResolver
	workspace *core.KeyedRateLimiter[string]
	// TrustedProxies, when set (BEX_TRUSTED_PROXY_CIDRS), lets the unauthenticated
	// IP fallback derive the real client IP from X-Forwarded-For/X-Real-IP when
	// the immediate peer is a trusted proxy, instead of keying every anonymous
	// Internet client into the edge proxy's one bucket (.pm/w4/029.md report
	// #10). nil ⇒ headers ignored, peer IP used — byte-identical to before.
	TrustedProxies core.TrustedProxies
	// Operations, when set, names the requests that spend their own buckets
	// instead of the general ones (Render's per-operation sandbox limits,
	// w22/m443). nil charges every request to the general budget.
	Operations OperationLimits
	// now supplies the current time; nil => time.Now.
	now func() time.Time
}

const (
	limiterIdle       = 10 * time.Minute
	limiterSweepEvery = 5 * time.Minute
)

// NewRateLimiter returns a per-caller token-bucket limiter at rpm
// requests/minute with the given burst depth. Zero or negative rpm returns nil
// (disabled). burst ≤ 0 defaults to ceil(rpm).
func NewRateLimiter(rpm float64, burst int) *RateLimiter {
	inner := core.NewKeyedRateLimiter[string](rpm, burst, limiterIdle, limiterSweepEvery)
	if inner == nil {
		return nil
	}
	return &RateLimiter{
		KeyedRateLimiter: inner,
		workspace:        core.NewKeyedRateLimiter[string](rpm, burst, limiterIdle, limiterSweepEvery),
	}
}

// SetSharedStore backs both the per-caller and per-workspace buckets with a
// cross-replica store under namespace (default "general").
func (rl *RateLimiter) SetSharedStore(store core.RateLimitStore, namespace string) {
	if rl == nil {
		return
	}
	if namespace == "" {
		namespace = "general"
	}
	rl.KeyedRateLimiter.SetSharedStore(store, namespace+":caller", nil)
	rl.workspace.SetSharedStore(store, namespace+":workspace", nil)
}

// OperationLimits gives some requests buckets of their own. RequestBuckets
// returns the buckets a request spends in place of the general per-subject and
// workspace ones, or nil for a request it does not classify. Render keys its
// limits per user and per service, never per workspace, so no implementation
// is given the caller's workspace (w22/022, w22/042).
type OperationLimits interface {
	RequestBuckets(r *http.Request) []core.RateLimitBucket
}

// Middleware returns an http.Handler wrapper that enforces the rate limit.
// It must run inside the auth middleware so the caller Identity is in ctx.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return rl.middlewareWith(rl.Operations, next)
}

// QuietMiddleware is Middleware for an unauthenticated host whose Render
// counterpart names no budget, the Managed OIDC issuer (w8-routine/436): it
// spends the caller's bucket and refuses with the same 429, but an admitted
// request's answer carries no RateLimit headers.
func (rl *RateLimiter) QuietMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		states, wait, _ := core.TakeRateLimitBuckets(r.Context(), rl.clock(), 1, rl.generalBuckets(r, "")...)
		if wait > 0 {
			writeTooManyRequests(w, r, core.SetRateLimitRefusal(w.Header(), wait, states...))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// middlewareWith is Middleware with ops in place of rl.Operations: the REST
// mount adds Render's per-endpoint rows to the sandbox classes (w8/410).
func (rl *RateLimiter) middlewareWith(ops OperationLimits, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buckets []core.RateLimitBucket
		if ops != nil {
			buckets = ops.RequestBuckets(r)
		}
		if buckets == nil {
			buckets = rl.generalBuckets(r, rl.workspaceKey(r))
		}
		admitted, usedStore := rl.reserve(w, r, 1, buckets)
		if !admitted {
			return
		}
		// A GraphQL field or an MCP tool with a budget of its own is only
		// known once the body is read, and a deploy-row verb's service once
		// the caller is authorized: it charges that budget and gives this
		// token back.
		r = r.WithContext(core.WithRateLimitScope(r.Context(), core.NewRateLimitScope(w.Header(), buckets, usedStore)))
		next.ServeHTTP(w, r)
	})
}

// operationChain asks each OperationLimits in turn; the first that classifies
// a request decides which buckets it spends.
type operationChain []OperationLimits

func (c operationChain) RequestBuckets(r *http.Request) []core.RateLimitBucket {
	for _, ops := range c {
		if ops == nil {
			continue
		}
		if buckets := ops.RequestBuckets(r); buckets != nil {
			return buckets
		}
	}
	return nil
}

// admit takes n more tokens from the caller's general bucket and, when it
// has one, the caller's workspace bucket: a GraphQL batch pays one per member
// past the first, which Middleware charged. When either cannot give them now
// it takes none, answers 429 with Retry-After, and returns false. n is capped
// at the burst, the most a full bucket holds.
func (rl *RateLimiter) admit(w http.ResponseWriter, r *http.Request, n int) (admitted bool, usedStore bool) {
	return rl.reserve(w, r, n, rl.generalBuckets(r, rl.workspaceKey(r)))
}

// generalBuckets are the caller's bucket and, when workspace names one, the
// caller's workspace bucket.
func (rl *RateLimiter) generalBuckets(r *http.Request, workspace string) []core.RateLimitBucket {
	buckets := []core.RateLimitBucket{rl.Handle(rl.callerKey(r))}
	if workspace != "" {
		buckets = append(buckets, rl.workspace.Handle(workspace))
	}
	return buckets
}

// reserve takes n tokens from every bucket or from none, writes the
// RateLimit headers, and on a refusal answers the surface's 429.
func (rl *RateLimiter) reserve(w http.ResponseWriter, r *http.Request, n int, buckets []core.RateLimitBucket) (admitted bool, usedStore bool) {
	now := rl.clock()
	states, wait, usedStore := core.TakeRateLimitBuckets(r.Context(), now, n, buckets...)
	if wait > 0 {
		writeTooManyRequests(w, r, core.SetRateLimitRefusal(w.Header(), wait, states...))
		return false, usedStore
	}
	core.SetRateLimitHeaders(w.Header(), false, states...)
	return true, usedStore
}

func (rl *RateLimiter) clock() time.Time {
	if rl.now != nil {
		return rl.now()
	}
	return time.Now()
}

// RefusedCredentialMiddleware bounds, per caller, only the requests next
// refuses as a bad credential (401, 403, 409 or 410): a caller whose budget
// is spent is answered 429 before next runs, and a request next serves costs
// nothing. It is for a route whose credential is a single-use token minted
// under a limit of its own (a sandbox run or file connect token, minted under
// Render's per-user exec and file-transfer rates): the mint already bounds
// the tokens that redeem, so only the guesses, replays and expired tokens
// need a budget here. Counting every redeem instead held a user to this
// budget, far below what the mint allows (w22/m443).
func (rl *RateLimiter) RefusedCredentialMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := rl.clock()
		bucket := rl.Handle(rl.callerKey(r))
		state := core.PeekRateLimitBucket(r.Context(), now, bucket)
		if state.Tokens+1e-9 < 1 {
			var wait time.Duration
			if state.RPS > 0 {
				wait = time.Duration((1 - state.Tokens) / state.RPS * float64(time.Second))
			}
			writeTooManyRequests(w, r, core.SetRateLimitRefusal(w.Header(), wait, state))
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		switch sw.statusCode() {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusGone:
			core.TakeRateLimitBuckets(context.WithoutCancel(r.Context()), rl.clock(), 1, bucket)
		}
	})
}

func (rl *RateLimiter) workspaceKey(r *http.Request) string {
	if rl.Workspace == nil {
		return ""
	}
	id, ok := core.IdentityFrom(r.Context())
	if !ok || id.Subject == "" {
		return ""
	}
	workspace, ok := rl.Workspace.Tenant(r.Context(), id)
	if !ok || workspace == "" {
		return ""
	}
	return "workspace:" + workspace
}

// callerKey derives the rate-limit key from the request: the authenticated
// identity Subject when available, else the client IP — derived through the
// configured trusted proxies, or the raw peer IP when there are none (or the
// peer is not one), which ignores spoofed forwarding headers.
func (rl *RateLimiter) callerKey(r *http.Request) string {
	if id, ok := core.IdentityFrom(r.Context()); ok && id.Subject != "" {
		return "id:" + id.Subject
	}
	return "ip:" + rl.TrustedProxies.ClientIP(r)
}

// writeTooManyRequests writes a Render-shaped 429 for the request's surface:
// a GraphQL error envelope for POST /graphql, the standard Render error body
// (REST + MCP both speak plain JSON 429). The REST message says when to retry,
// as a GraphQL field's or MCP tool's own budget does (core.ChargeRateLimit):
// since v2.38.0 the Render CLI prints a 429's message ("too many requests:
// <message>"), and its reader sees no Retry-After header (w22/m604).
func writeTooManyRequests(w http.ResponseWriter, r *http.Request, retryAfterSeconds int) {
	if r.URL.Path == "/graphql" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": nil,
			"errors": []map[string]any{{
				"message": "rate limit exceeded",
				// errorCode spells it rate_limited, as Render's dashboard
				// does (w2/087); code keeps bex's spelling.
				"extensions": core.CodeExtensions("RATE_LIMITED"),
			}},
		})
		return
	}
	core.WriteJSON(w, http.StatusTooManyRequests, map[string]any{
		"id":      core.RateLimitedCode,
		"message": core.RateLimitExceededMessage(retryAfterSeconds),
	})
}

// withBodyLimit returns a middleware that rejects a request whose body exceeds
// max bytes with 413. A GET that sends no body keeps http.NoBody; one that sends
// a body is held to the cap like any other method, since REST's strict-body
// gate reads whatever body arrives (withRESTJSONBody). Zero or negative max
// disables the check.
func withBodyLimit(max int64) func(http.Handler) http.Handler {
	return withBodyLimitMessage(max, fmt.Sprintf("request body exceeds %d bytes", max))
}

func withBodyLimitMessage(max int64, tooLargeMessage string) func(http.Handler) http.Handler {
	if max <= 0 {
		return func(h http.Handler) http.Handler { return h }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && (r.Method != http.MethodGet || r.Body != http.NoBody) {
				// Read at most max+1 bytes; if we get max+1 the body is too large.
				buf, err := io.ReadAll(io.LimitReader(r.Body, max+1))
				_ = r.Body.Close()
				if err != nil {
					core.WriteErrStatus(w, http.StatusBadRequest, "failed to read request body")
					return
				}
				if int64(len(buf)) > max {
					core.WriteErrStatus(w, http.StatusRequestEntityTooLarge, tooLargeMessage)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(buf))
			}
			next.ServeHTTP(w, r)
		})
	}
}
