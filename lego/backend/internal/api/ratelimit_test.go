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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
)

// ok200 is a handler that always responds 200 OK.
var ok200 = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

// reqWith builds a request carrying the given identity, routed at path.
func reqWith(method, path string, id core.Identity) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	if id.Subject != "" {
		r = r.WithContext(core.WithIdentity(r.Context(), id))
	}
	return r
}

// ---- RateLimiter ----

func TestRateLimiterDisabledWhenZero(t *testing.T) {
	if NewRateLimiter(0, 0) != nil {
		t.Error("zero rpm should return nil (disabled)")
	}
	if NewRateLimiter(-1, 0) != nil {
		t.Error("negative rpm should return nil (disabled)")
	}
}

func TestRateLimiterPerCallerIsolation(t *testing.T) {
	// burst=1: first request for any key passes, second immediately fails.
	rl := NewRateLimiter(1, 1) // 1/min: the bucket cannot refill mid-test, so burst is the constraint
	h := rl.Middleware(ok200)

	// Alice: first passes, second is 429.
	alice := reqWith("GET", "/v1/services", core.Identity{Subject: "alice", Method: "oauth2"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, alice)
	if w.Code != http.StatusOK {
		t.Fatalf("alice first request: want 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, alice)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("alice second request: want 429, got %d", w.Code)
	}

	// Bob's first request succeeds (different bucket).
	bob := reqWith("GET", "/v1/services", core.Identity{Subject: "bob", Method: "oauth2"})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, bob)
	if w.Code != http.StatusOK {
		t.Fatalf("bob first request after alice 429: want 200, got %d", w.Code)
	}
}

func TestRateLimiterAggregatesMultipleKeysInOneWorkspace(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	rl.Workspace = fakeRateWorkspace{"key-one": "tea-a", "key-two": "tea-a"}
	h := rl.Middleware(ok200)

	first := reqWith("GET", "/v1/services", core.Identity{Subject: "key-one", Method: "oauth2"})
	second := reqWith("GET", "/v1/services", core.Identity{Subject: "key-two", Method: "oauth2"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, first)
	if w.Code != http.StatusOK {
		t.Fatalf("first key: want 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, second)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second key in same workspace: want 429, got %d", w.Code)
	}
}

type fakeRateWorkspace map[string]string

func (f fakeRateWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	workspace, ok := f[id.Subject]
	return workspace, ok
}

func (f fakeRateWorkspace) IsMember(_ context.Context, id core.Identity, workspace string) (bool, error) {
	return f[id.Subject] == workspace, nil
}

func TestRateLimiterRetryAfterHeader(t *testing.T) {
	rl := NewRateLimiter(60, 1)
	h := rl.Middleware(ok200)

	id := core.Identity{Subject: "user1", Method: "oauth2"}
	// Consume the single burst token.
	r := reqWith("GET", "/v1/services", id)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("first request: want 200, got %d", w.Code)
	}
	// Next request should be limited and carry Retry-After.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: want 429, got %d", w.Code)
	}
	if ra := w.Header().Get("Retry-After"); ra == "" {
		t.Error("Retry-After header must be present on 429")
	}
}

func TestRateLimiterRESTShape(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	h := rl.Middleware(ok200)
	id := core.Identity{Subject: "u1"}
	r := reqWith("GET", "/v1/services", id)

	// The first request consumes the single burst token; the second must be
	// refused. A limiter that stopped enforcing would answer 200 here, so a
	// missing 429 is a failure, never a skip.
	first := httptest.NewRecorder()
	h.ServeHTTP(first, r)
	if first.Code != http.StatusOK {
		t.Fatalf("first request: want 200, got %d", first.Code)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: want 429, got %d", w.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode 429 body: %v", err)
	}
	if body["id"] != "rate_limited" {
		t.Errorf("REST 429 body.id: want rate_limited, got %v", body["id"])
	}
	// The Render CLI prints a 429's message since v2.38.0 ("too many requests:
	// <message>") and its reader sees no header, so the message says when to
	// retry, the seconds Retry-After carries (w22/m604).
	if retry, _ := strconv.Atoi(w.Header().Get("Retry-After")); body["message"] != core.RateLimitExceededMessage(retry) || retry < 1 {
		t.Errorf("REST 429 body.message = %v with Retry-After %q, want the wait in the message", body["message"], w.Header().Get("Retry-After"))
	}
}

func TestRateLimiterGraphQLShape(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	h := rl.Middleware(ok200)
	id := core.Identity{Subject: "gql-user"}
	gqlReq := func() *http.Request {
		r := httptest.NewRequest("POST", "/graphql", strings.NewReader(`{"query":"{ services { id } }"}`))
		return r.WithContext(core.WithIdentity(r.Context(), id))
	}
	// First request consumes burst.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, gqlReq())
	// Second request should be rate-limited with GraphQL error envelope.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, gqlReq())
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("graphql 429: want 429, got %d", w.Code)
	}
	var body struct {
		Data   any   `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode graphql 429: %v", err)
	}
	if len(body.Errors) == 0 {
		t.Error("graphql 429 must carry errors array")
	}
}

func TestRateLimiterIPFallback(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	h := rl.Middleware(ok200)
	// Request with no identity — falls back to remote IP.
	r := httptest.NewRequest("GET", "/v1/services", nil)
	r.RemoteAddr = "1.2.3.4:9999"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("first IP-keyed request: want 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second IP-keyed request: want 429, got %d", w.Code)
	}
}

// ---- Trusted-proxy client-IP derivation (BEX_TRUSTED_PROXY_CIDRS) ----

// ipReq builds an unauthenticated request from peer with an optional
// X-Forwarded-For header — the shape every request has when it arrives via
// Traefik (peer = Traefik pod IP, XFF = real client chain).
func ipReq(peer, xff string) *http.Request {
	r := httptest.NewRequest("GET", "/v1/services", nil)
	r.RemoteAddr = peer
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

func TestRateLimiterTrustedProxyIndependentBuckets(t *testing.T) {
	rl := NewRateLimiter(1, 1) // burst=1, refill 1/min: the second request for a key is 429
	tp, err := core.ParseTrustedProxies("10.0.0.0/8")
	if err != nil {
		t.Fatalf("ParseTrustedProxies: %v", err)
	}
	rl.TrustedProxies = tp
	h := rl.Middleware(ok200)

	// Two different clients behind the same trusted Traefik peer get
	// independent buckets.
	for _, xff := range []string{"203.0.113.1", "203.0.113.2"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, ipReq("10.0.0.1:443", xff))
		if w.Code != http.StatusOK {
			t.Fatalf("first request from XFF %s: want 200, got %d", xff, w.Code)
		}
	}
	// A repeat from the first client exhausts ITS bucket only.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("10.0.0.1:443", "203.0.113.1"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request from XFF 203.0.113.1: want 429, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("10.0.0.1:443", "203.0.113.3"))
	if w.Code != http.StatusOK {
		t.Fatalf("first request from XFF 203.0.113.3: want 200 (unaffected), got %d", w.Code)
	}
}

func TestRateLimiterUntrustedPeerSpoofIgnored(t *testing.T) {
	rl := NewRateLimiter(1, 1)
	tp, err := core.ParseTrustedProxies("10.0.0.0/8")
	if err != nil {
		t.Fatalf("ParseTrustedProxies: %v", err)
	}
	rl.TrustedProxies = tp
	h := rl.Middleware(ok200)

	// The peer is NOT in the trusted CIDRs: its X-Forwarded-For is fiction and
	// must never change the key — two requests with different spoofed clients
	// from the same untrusted peer share the peer's one bucket.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("192.0.2.9:443", "203.0.113.1"))
	if w.Code != http.StatusOK {
		t.Fatalf("first request from untrusted peer: want 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("192.0.2.9:443", "203.0.113.2"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed second client from same untrusted peer: want 429, got %d", w.Code)
	}
}

func TestRateLimiterNoTrustedProxiesByteIdentical(t *testing.T) {
	rl := NewRateLimiter(1, 1) // TrustedProxies unset — the old behavior
	h := rl.Middleware(ok200)

	// Forwarding headers are ignored entirely: every request keys on the peer
	// IP exactly as before trusted-proxy support existed.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("10.0.0.1:443", "203.0.113.1"))
	if w.Code != http.StatusOK {
		t.Fatalf("first request: want 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, ipReq("10.0.0.1:443", "203.0.113.99"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("same peer, different XFF: want 429 (headers ignored), got %d", w.Code)
	}
}

// ---- Body limit ----

func TestBodyLimitRejects(t *testing.T) {
	const max = 10
	h := withBodyLimit(max)(ok200)
	body := strings.Repeat("x", int(max)+1)
	r := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: want 413, got %d", w.Code)
	}
}

func TestBodyLimitAccepts(t *testing.T) {
	const max = 10
	h := withBodyLimit(max)(ok200)
	body := strings.Repeat("x", int(max))
	r := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("body at limit: want 200, got %d", w.Code)
	}
}

// A GET that sends no body passes untouched, so a stream or an upgrade keeps
// http.NoBody; a GET that sends one is held to the cap like any other method.
func TestBodyLimitHoldsAGETBodyToo(t *testing.T) {
	const max = 1
	var got io.ReadCloser
	h := withBodyLimit(max)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Body
		w.WriteHeader(http.StatusOK)
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/services", nil))
	if w.Code != http.StatusOK || got != http.NoBody {
		t.Errorf("GET with no body: status %d, body %T, want 200 with http.NoBody", w.Code, got)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/services", strings.NewReader("hello")))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("GET with an oversized body: want 413, got %d", w.Code)
	}
}

// zeroBody is a request body of n zero bytes that counts how much of it was
// read.
type zeroBody struct{ n, read int64 }

func (b *zeroBody) Read(p []byte) (int, error) {
	if b.read >= b.n {
		return 0, io.EOF
	}
	k := min(int64(len(p)), b.n-b.read)
	clear(p[:k])
	b.read += k
	return int(k), nil
}

// REST's strict-body gate reads whatever body a request sends, a GET's
// included, after authentication and before the Render validator refuses a
// body on a read. A GET's body was not capped, so an authenticated caller
// could make bex-api hold one of any size.
func TestRESTGETBodyIsHeldToTheBodyCap(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.MaxBodyBytes = 2 << 20
	h := buildHandler(t, srv)
	body := &zeroBody{n: 64 << 20}
	req := httptest.NewRequest(http.MethodGet, "/v1/services", io.NopCloser(body))
	req.ContentLength = body.n
	req.Header.Set("Authorization", "Bearer "+testToken)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge || body.read > srv.MaxBodyBytes+1 {
		t.Fatalf("GET with a %d-byte body = %d after reading %d bytes, want 413 after at most %d: %s", body.n, w.Code, body.read, srv.MaxBodyBytes+1, w.Body.String())
	}
	if w := do(t, h, http.MethodGet, "/v1/services", testToken, ""); w.Code != http.StatusOK {
		t.Fatalf("GET with no body = %d, want 200: %s", w.Code, w.Body.String())
	}
}

func TestBodyLimitPassesBodyToHandler(t *testing.T) {
	const max = 100
	var got []byte
	capture := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})
	h := withBodyLimit(max)(capture)
	body := "hello world"
	r := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if string(got) != body {
		t.Errorf("body not forwarded: got %q, want %q", got, body)
	}
}

func TestBodyLimitDisabledWhenZero(t *testing.T) {
	const max = 0
	h := withBodyLimit(max)(ok200)
	body := strings.Repeat("x", 10_000)
	r := httptest.NewRequest("POST", "/v1/services", strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("disabled body limit should pass everything, got %d", w.Code)
	}
}

// ---- Log query-range cap ----

// A log window wider than the cap is clamped to it, never refused (w8/374):
// Render's List logs documents no range limit. The page's cursor names the
// clamped start.
func TestLogQueryRangeCapClamps(t *testing.T) {
	svc := &logs.Service{
		Base:          &core.Base{Client: fakeClient(sampleApp("app"))},
		MaxQueryHours: 24,
	}
	srv, _ := serverWith(t, svc.Base, Deps{})
	_ = srv // server built for auth wiring; test below uses the logs service directly

	// Build a route with MaxQueryHours set; call the REST adapter via the full
	// router so the auth middleware and route dispatch are exercised.
	logSvc := &logs.Service{
		Base:          &core.Base{Client: fakeClient(sampleApp("myapp")), Namespace: "default"},
		MaxQueryHours: 24,
		PodLogs: func(_ context.Context, _, _, _ string, _ int64) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
	}
	apiSrv := NewServer(logSvc.Base, Deps{PodLogs: logSvc.PodLogs})
	apiSrv.HydraAdminURL = fakeHydraURL(t)
	apiSrv.Logs.MaxQueryHours = 24
	h, err := apiSrv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	end := time.Now().Truncate(time.Second)
	start := end.Add(-30 * 24 * time.Hour) // 30-day window > 24h cap
	path := "/v1/logs?ownerId=tea-a&resource=myapp&startTime=" + start.Format(time.RFC3339) + "&endTime=" + end.Format(time.RFC3339)
	w := do(t, h, "GET", path, testToken, "")
	if w.Code != http.StatusOK {
		t.Fatalf("over-wide log query: want 200, got %d: %s", w.Code, w.Body.String())
	}
	var page struct {
		NextStartTime string `json:"nextStartTime"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if want := end.Add(-24 * time.Hour).UTC().Format(time.RFC3339); page.NextStartTime != want {
		t.Errorf("nextStartTime = %q, want the clamped start %q", page.NextStartTime, want)
	}
}

func TestLogQueryRangeCapAccepts(t *testing.T) {
	logSvc := &logs.Service{
		Base:          &core.Base{Client: fakeClient(sampleApp("myapp")), Namespace: "default"},
		MaxQueryHours: 24,
		PodLogs: func(_ context.Context, _, _, _ string, _ int64) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
	}
	apiSrv := NewServer(logSvc.Base, Deps{PodLogs: logSvc.PodLogs})
	apiSrv.HydraAdminURL = fakeHydraURL(t)
	apiSrv.Logs.MaxQueryHours = 24
	h, err := apiSrv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	start := time.Now().Add(-1 * time.Hour) // 1-hour window < 24h cap
	end := time.Now()
	path := "/v1/logs?ownerId=tea-a&resource=myapp&startTime=" + start.Format(time.RFC3339) + "&endTime=" + end.Format(time.RFC3339)
	w := do(t, h, "GET", path, testToken, "")
	if w.Code == http.StatusBadRequest {
		t.Errorf("in-range log query should not be rejected: %s", w.Body.String())
	}
}

// ---- Metrics query-range cap ----

// A metrics window wider than the cap is clamped to it, never refused
// (w6/m869), as a log window is: Render's metrics reads document no range
// limit. The store is asked for the capped window.
func TestMetricsQueryRangeCapClamps(t *testing.T) {
	var got []metrics.ResourceMetricsRangeRequest
	base := &core.Base{Client: fakeClient(sampleApp("myapp")), Namespace: "default"}
	apiSrv := NewServer(base, Deps{ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
		got = append(got, req)
		return nil, nil
	}})
	apiSrv.HydraAdminURL = fakeHydraURL(t)
	apiSrv.Metrics.MaxQueryHours = 24
	h, err := apiSrv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	end := time.Now().UTC().Truncate(time.Second)
	start := end.Add(-30 * 24 * time.Hour) // 30-day window > 24h cap
	path := "/v1/metrics/cpu?resource=myapp&resolutionSeconds=600&startTime=" + start.Format(time.RFC3339) + "&endTime=" + end.Format(time.RFC3339)
	w := do(t, h, "GET", path, testToken, "")
	if w.Code != http.StatusOK {
		t.Fatalf("over-wide metrics query: want 200, got %d: %s", w.Code, w.Body.String())
	}
	if want := end.Add(-24 * time.Hour); len(got) != 1 || !got[0].Start.Equal(want) || !got[0].End.Equal(end) {
		t.Errorf("store read %+v, want one read of [%s, %s]", got, want, end)
	}
}

// ---- SSE connection cap ----

func TestSSEConnCapRejectsExcess(t *testing.T) {
	// streamReady is closed by PodLogsFollow once the first stream starts, so
	// the test knows the slot is held open.  Subsequent calls return EOF so
	// that any later do() call exits FollowLogs immediately rather than
	// blocking on a pipe that has no writer.
	streamReady := make(chan struct{})
	var streamReadyOnce sync.Once

	podLogsFollow := func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
		var isFirst bool
		streamReadyOnce.Do(func() {
			isFirst = true
			close(streamReady)
		})
		if !isFirst {
			return io.NopCloser(strings.NewReader("")), nil
		}
		pr, pw := io.Pipe()
		go func() {
			<-ctx.Done()
			_ = pw.Close()
		}()
		return pr, nil
	}
	// Need a pod so a follow is actually opened and signals streamReady; with no
	// pod the tail still holds its slot, but nothing would say so.
	base := &core.Base{
		Client:    fakeClient(sampleApp("myapp"), podFor("myapp", "myapp-pod1")),
		Namespace: "default",
	}
	apiSrv := NewServer(base, Deps{PodLogsFollow: podLogsFollow})
	apiSrv.HydraAdminURL = fakeHydraURL(t)
	apiSrv.Logs.MaxSSEConns = 1
	h, err := apiSrv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	// First SSE connection: hold it open in a goroutine.
	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()
	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		r := httptest.NewRequest("GET", "/v1/logs/subscribe?ownerId=tea-a&resource=myapp", nil).
			WithContext(ctx1)
		r.Header.Set("Authorization", "Bearer "+testToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
	}()

	// Wait until the first connection is actually streaming (slot held).
	select {
	case <-streamReady:
	case <-time.After(2 * time.Second):
		t.Fatal("first SSE connection did not start streaming in time")
	}

	// Second SSE connection should be rejected while the first holds the cap.
	w := do(t, h, "GET", "/v1/logs/subscribe?ownerId=tea-a&resource=myapp", testToken, "")
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("second SSE beyond cap: want 429, got %d: %s", w.Code, w.Body.String())
	}

	cancel1()
	<-firstDone

	// After the first closes, a new connection should succeed (slot freed).
	// A tail stays open until its client leaves (w1/m146), so this client
	// leaves on a short deadline once the handler has answered.
	ctx3, cancel3 := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel3()
	r3 := httptest.NewRequest("GET", "/v1/logs/subscribe?ownerId=tea-a&resource=myapp", nil).WithContext(ctx3)
	r3.Header.Set("Authorization", "Bearer "+testToken)
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r3)
	if w2.Code == http.StatusTooManyRequests {
		t.Errorf("new SSE after cap slot freed: want non-429, got 429")
	}
}

// ---- Integration: rate-limited handler surfaces 429 on all three adapters ----

func TestRateLimitWiredInHandler(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}
	srv := NewServer(base, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	// Burst=1 at 1 request/minute: after consuming the token, the next request is
	// 429. The rate has to be SLOW, not fast — a token bucket refills on the wall
	// clock, so the 60000/min this used to pass handed back a token every
	// millisecond, and this request goes through the auth gate and a fake Hydra
	// round trip first. It lost that race about 40% of the time.
	srv.RateLimiter = NewRateLimiter(1, 1)
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	// First REST request passes.
	if got := do(t, h, "GET", "/v1/services", testToken, "").Code; got != http.StatusOK {
		t.Fatalf("first REST request: want 200, got %d", got)
	}
	// Second REST request is limited.
	if got := do(t, h, "GET", "/v1/services", testToken, "").Code; got != http.StatusTooManyRequests {
		t.Errorf("second REST request: want 429, got %d", got)
	}
	// Webhook is exempt (it's outside the auth+rl gate).
	if got := do(t, h, "POST", "/v1/webhooks/git", testToken, "").Code; got == http.StatusTooManyRequests {
		t.Errorf("webhook must not be rate-limited, got 429")
	}
	// Healthz is exempt.
	if got := do(t, h, "GET", "/healthz", "", "").Code; got == http.StatusTooManyRequests {
		t.Errorf("healthz must not be rate-limited, got 429")
	}
}

// TestRateLimiterSendsRenderRateLimitHeaders (w8/147): Render returns
// RateLimit-Limit/-Remaining/-Reset with every rate-limited response, and on
// a 429 alongside Retry-After with Remaining 0.
func TestRateLimiterSendsRenderRateLimitHeaders(t *testing.T) {
	rl := NewRateLimiter(60, 3)
	h := rl.Middleware(ok200)
	id := core.Identity{Subject: "user1", Method: "oauth2"}
	for i, wantRemaining := range []string{"2", "1", "0"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, reqWith("GET", "/v1/services", id))
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, w.Code)
		}
		if got := w.Header().Get("RateLimit-Limit"); got != "3" {
			t.Errorf("request %d RateLimit-Limit = %q, want 3", i, got)
		}
		if got := w.Header().Get("RateLimit-Remaining"); got != wantRemaining {
			t.Errorf("request %d RateLimit-Remaining = %q, want %s", i, got, wantRemaining)
		}
		if got := w.Header().Get("RateLimit-Reset"); got == "" || got == "0" {
			t.Errorf("request %d RateLimit-Reset = %q, want the seconds until the bucket refills", i, got)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, reqWith("POST", "/graphql", id))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("refused = %d Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w.Header().Get("RateLimit-Remaining") != "0" || w.Header().Get("RateLimit-Limit") != "3" || w.Header().Get("RateLimit-Reset") == "" {
		t.Errorf("429 rate-limit headers = %v, want Limit 3, Remaining 0 and a Reset", w.Header())
	}
}

// slowRateLimitStore admits every request after a wait, as a shared store
// that is slow to answer does.
type slowRateLimitStore struct{ wait time.Duration }

func (s slowRateLimitStore) TakeRateLimitBuckets(_ context.Context, _ time.Time, _ int, specs []core.RateLimitBucketSpec) ([]core.RateLimitBucketState, time.Duration, error) {
	time.Sleep(s.wait)
	states := make([]core.RateLimitBucketState, len(specs))
	for i, spec := range specs {
		states[i] = core.RateLimitBucketState{Tokens: float64(spec.Burst), RPS: spec.RPS, Burst: spec.Burst}
	}
	return states, 0, nil
}

func (slowRateLimitStore) RefundRateLimitBuckets(context.Context, time.Time, int, []core.RateLimitBucketSpec) error {
	return nil
}

func (slowRateLimitStore) PeekRateLimitBucket(_ context.Context, _ time.Time, spec core.RateLimitBucketSpec) (core.RateLimitBucketState, error) {
	return core.RateLimitBucketState{Tokens: float64(spec.Burst), RPS: spec.RPS, Burst: spec.Burst}, nil
}

// w3/m248: the git webhook's rate limiter asks the shared store before the
// handler runs, so the route stamps a delivery's arrival outside the limiter.
// A slow acknowledgement then names that wait as its admission step.
func TestGitWebhookTimesItsRateLimiterAsAdmission(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.WebhookSecret = "manual-key"
	srv.WebhookRateLimiter = NewRateLimiter(600, 10)
	srv.WebhookRateLimiter.SetSharedStore(slowRateLimitStore{wait: 1500 * time.Millisecond}, "webhook")
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	body := `{"zen":"ping"}`
	mac := hmac.New(sha256.New, []byte("manual-key"))
	mac.Write([]byte(body))

	synctest.Test(t, func(t *testing.T) {
		var logged bytes.Buffer
		log.SetOutput(&logged)
		t.Cleanup(func() { log.SetOutput(os.Stderr) })

		r := httptest.NewRequest(http.MethodPost, "/v1/webhooks/git", strings.NewReader(body))
		r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		r.Header.Set("X-GitHub-Event", "ping")
		r.Header.Set("X-GitHub-Delivery", "d-1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("ping = %d %s, want 200", w.Code, w.Body)
		}
		if out := logged.String(); !strings.Contains(out, "slow acknowledgement of ping delivery d-1 (14 bytes) total=1.5s ctxErr=<nil> steps=[admission=1.5s body=0s verify=0s inline=0s]") {
			t.Fatalf("log %q lacks the admission step", out)
		}
	})
}
