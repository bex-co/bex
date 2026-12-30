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
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// countingIdentityProvider stands in for Hydra + Kratos and counts the upstream
// calls each one receives — the quantity the w1/m67 F1 bound exists to cap.
type countingIdentityProvider struct {
	url          string
	introspects  atomic.Int32
	whoamis      atomic.Int32
	validToken   string
	validSession string
}

func newCountingIdentityProvider(t *testing.T, validToken, validSession string) *countingIdentityProvider {
	t.Helper()
	p := &countingIdentityProvider{validToken: validToken, validSession: validSession}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/admin/oauth2/introspect":
			p.introspects.Add(1)
			_ = r.ParseForm()
			if p.validToken != "" && r.PostFormValue("token") == p.validToken {
				_, _ = fmt.Fprint(w, `{"active":true,"sub":"machine-1","client_id":"machine-1"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"active":false}`)
		case "/sessions/whoami":
			p.whoamis.Add(1)
			if p.validSession != "" && r.Header.Get("X-Session-Token") == p.validSession {
				_, _ = fmt.Fprint(w, `{"identity":{"id":"identity-1"}}`)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	p.url = srv.URL
	return p
}

func gateWithAdmission(p *countingIdentityProvider, adm *AuthAdmission) http.Handler {
	return newOryAuth(p.url, p.url, "", "", "", false, adm, nil, nil, "").middleware(echoIdentity)
}

func bearerRequest(token, sourceIP string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	r.RemoteAddr = sourceIP + ":40000"
	return r
}

// TestInvalidCredentialFloodIsBoundedBeforeUpstream is the w1/m67 F1 regression.
// Auth wraps the identity-keyed limiter, inactive tokens are never cached, and
// singleflight only coalesces identical tokens — so before this bound, N unique
// invalid bearers cost exactly N Hydra round trips, with nothing in the request
// path able to stop them.
func TestInvalidCredentialFloodIsBoundedBeforeUpstream(t *testing.T) {
	p := newCountingIdentityProvider(t, "", "")
	const budget = 5
	mw := gateWithAdmission(p, NewAuthAdmission(budget, budget, 0, 0))

	const attempts = 50
	var shed int
	for i := range attempts {
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, bearerRequest(fmt.Sprintf("unique-invalid-%d", i), "203.0.113.10"))
		switch w.Code {
		case http.StatusTooManyRequests:
			shed++
		case http.StatusUnauthorized:
		default:
			t.Fatalf("attempt %d: status = %d, want 401 or 429", i, w.Code)
		}
	}

	if got := int(p.introspects.Load()); got > budget+1 {
		t.Errorf("upstream introspections = %d for %d unique invalid tokens; want ≤ %d — the flood must be shed BEFORE Hydra",
			got, attempts, budget+1)
	}
	if shed == 0 {
		t.Error("no request was shed; the bound never engaged")
	}
}

// Valid credentials are isolated from one another, so many users behind one
// source IP do not share a bucket even though each credential is bounded.
func TestValidCredentialsAreIsolated(t *testing.T) {
	p := newCountingIdentityProvider(t, "good-token", "")
	mw := gateWithAdmission(p, NewAuthAdmission(2, 2, 0, 0))

	for i := range 20 {
		w := httptest.NewRecorder()
		// Distinct tokens so nothing is served from the positive cache: every one
		// of these is a real upstream call, and every one authenticates.
		p.validToken = fmt.Sprintf("good-token-%d", i)
		mw.ServeHTTP(w, bearerRequest(p.validToken, "203.0.113.20"))
		if w.Code != http.StatusOK {
			t.Fatalf("valid credential %d: status = %d, want 200", i, w.Code)
		}
	}
}

func TestValidSessionIsRejectedBeforeAnotherKratosCallWhenOverBudget(t *testing.T) {
	p := newCountingIdentityProvider(t, "", "live-session")
	mw := gateWithAdmission(p, NewAuthAdmission(2, 2, 0, 0))
	for i := range 3 {
		r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
		r.Header.Set("X-Session-Token", "live-session")
		r.RemoteAddr = "203.0.113.21:40000"
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, r)
		if i < 2 && w.Code != http.StatusOK {
			t.Fatalf("valid session request %d = %d, want 200", i, w.Code)
		}
		if i == 2 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("over-budget valid session = %d, want 429", w.Code)
		}
	}
	if got := p.whoamis.Load(); got != 2 {
		t.Fatalf("Kratos calls = %d, want 2; rejection must happen before upstream I/O", got)
	}
}

func TestSessionCookieBudgetCannotBeBypassedWithIrrelevantCookies(t *testing.T) {
	adm := NewAuthAdmission(1, 1, 0, 0)
	request := func(extra string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
		r.Header.Set("Cookie", "ory_kratos_session=live-session; noise="+extra)
		r.RemoteAddr = "203.0.113.21:40000"
		return r
	}
	release, err := adm.admit(request("one"))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := adm.admit(request("two")); !errors.Is(err, errAuthOverloaded) {
		t.Fatalf("same session with changed irrelevant cookie = %v, want errAuthOverloaded", err)
	}
}

func TestOneCredentialCannotOccupyTheGlobalAuthenticationPool(t *testing.T) {
	// Explicit tight per-credential bound (not derived from the global pool).
	adm := NewAuthAdmission(10_000, 10_000, 64, 8)
	r := bearerRequest("one-credential", "203.0.113.22")
	var releases []func()
	for range 8 {
		release, err := adm.admit(r)
		if err != nil {
			t.Fatalf("credential slot: %v", err)
		}
		releases = append(releases, release)
	}
	if _, err := adm.admit(r); !errors.Is(err, errAuthOverloaded) {
		t.Fatalf("ninth concurrent call = %v, want errAuthOverloaded", err)
	}
	other := bearerRequest("other-credential", "203.0.113.22")
	releaseOther, err := adm.admit(other)
	if err != nil {
		t.Fatalf("other credential was denied while global pool had capacity: %v", err)
	}
	releaseOther()
	for _, release := range releases {
		release()
	}
}

// Sessions are the other upstream. Kratos is not positively cached, so the
// failure budget is what keeps a session flood off it.
func TestInvalidSessionFloodIsBounded(t *testing.T) {
	p := newCountingIdentityProvider(t, "", "live-session")
	const budget = 4
	mw := gateWithAdmission(p, NewAuthAdmission(budget, budget, 0, 0))

	for i := range 30 {
		r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
		r.Header.Set("X-Session-Token", fmt.Sprintf("bogus-%d", i))
		r.RemoteAddr = "203.0.113.30:40000"
		mw.ServeHTTP(httptest.NewRecorder(), r)
	}
	if got := int(p.whoamis.Load()); got > budget+1 {
		t.Errorf("upstream whoami calls = %d; want ≤ %d", got, budget+1)
	}
}

// One source exhausting its budget must not shed another's traffic.
func TestBudgetIsPerSource(t *testing.T) {
	p := newCountingIdentityProvider(t, "good", "")
	mw := gateWithAdmission(p, NewAuthAdmission(3, 3, 0, 0))

	for i := range 20 {
		mw.ServeHTTP(httptest.NewRecorder(), bearerRequest(fmt.Sprintf("bad-%d", i), "203.0.113.40"))
	}
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, bearerRequest("good", "203.0.113.41"))
	if w.Code != http.StatusOK {
		t.Errorf("second source: status = %d, want 200 — budgets are per client IP", w.Code)
	}
}

// Behind a trusted proxy the budget must key on the forwarded client, not on the
// edge's single address (which would let one abusive client shed everyone).
func TestBudgetKeysOnForwardedClientBehindTrustedProxy(t *testing.T) {
	p := newCountingIdentityProvider(t, "good", "")
	adm := NewAuthAdmission(3, 3, 0, 0)
	trusted, err := core.ParseTrustedProxies("192.0.2.0/24")
	if err != nil {
		t.Fatalf("parse trusted proxies: %v", err)
	}
	adm.TrustedProxies = trusted
	mw := gateWithAdmission(p, adm)

	exhaust := func(clientIP string) {
		for i := range 20 {
			r := bearerRequest(fmt.Sprintf("bad-%d", i), "192.0.2.7") // the edge proxy
			r.Header.Set("X-Forwarded-For", clientIP)
			mw.ServeHTTP(httptest.NewRecorder(), r)
		}
	}
	exhaust("198.51.100.5")

	r := bearerRequest("good", "192.0.2.7")
	r.Header.Set("X-Forwarded-For", "198.51.100.6") // a different real client
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("other forwarded client: status = %d, want 200", w.Code)
	}
}

// An absurd credential must be refused before it is allocated into an upstream
// request or forwarded as a header.
func TestOversizedCredentialNeverReachesUpstream(t *testing.T) {
	p := newCountingIdentityProvider(t, "good", "live-session")
	mw := gateWithAdmission(p, nil) // bound off: the size check is unconditional

	w := httptest.NewRecorder()
	mw.ServeHTTP(w, bearerRequest(strings.Repeat("A", maxCredentialBytes+1), "203.0.113.50"))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("oversized bearer: status = %d, want 401", w.Code)
	}

	r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	r.Header.Set("X-Session-Token", strings.Repeat("B", maxCredentialBytes+1))
	mw.ServeHTTP(httptest.NewRecorder(), r)

	if got := p.introspects.Load() + p.whoamis.Load(); got != 0 {
		t.Errorf("upstream calls = %d; an oversized credential must never be forwarded", got)
	}
}

// With no admission configured the gate behaves exactly as it did before m67.
func TestAdmissionOffIsUnchangedBehavior(t *testing.T) {
	p := newCountingIdentityProvider(t, "", "")
	mw := gateWithAdmission(p, nil)

	for i := range 10 {
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, bearerRequest(fmt.Sprintf("bad-%d", i), "203.0.113.60"))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	}
	if got := int(p.introspects.Load()); got != 10 {
		t.Errorf("upstream introspections = %d, want 10 (unmetered)", got)
	}
}

// TestShedRequestsDoNotAllocateCredentialEntries is the codex-security
// 2026-08 F1 ordering regression: once a source has spent its failure budget,
// further requests with distinct bearers must not lazily insert per-credential
// limiter entries — a shed request performs no allocation. Before the fix,
// admit() created (and spent) the credential bucket before reading the
// per-source budget, so an anonymous flood of unique tokens grew the map
// one entry per request even while being correctly shed.
func TestShedRequestsDoNotAllocateCredentialEntries(t *testing.T) {
	adm := NewAuthAdmission(1, 1, 0, 0)
	// Drain the source's failure budget the way the real path does: one
	// admitted attempt whose upstream verdict was invalid (penalize).
	first := bearerRequest("first-token", "203.0.113.70")
	release, err := adm.admit(first)
	if err != nil {
		t.Fatalf("first admit: %v", err)
	}
	release()
	adm.penalize(first)
	for i := range 10 {
		r := bearerRequest(fmt.Sprintf("unique-token-%d", i), "203.0.113.70")
		if _, err := adm.admit(r); !errors.Is(err, errAuthOverloaded) {
			t.Fatalf("attempt %d after budget exhaustion: err = %v, want errAuthOverloaded", i, err)
		}
	}
	if got := adm.credentials.Entries(); got > 1 {
		t.Errorf("credentials limiter holds %d entries after an exhausted-source flood; want ≤ 1 — shed requests must not allocate", got)
	}
}

// TestPerCredentialInflightBudgetIsIndependentOfGlobalPool pins w4/m100: the
// per-credential ceiling is its own knob (default 64), not maxInflight/8. Drive
// via admit() holding releases — no wall-clock races.
func TestPerCredentialInflightBudgetIsIndependentOfGlobalPool(t *testing.T) {
	const defaultPerCred = 64
	// Generous global pool so only the per-credential bound can shed.
	adm := NewAuthAdmission(10_000, 10_000, 256, defaultPerCred)
	r := bearerRequest("page-load-session", "203.0.113.80")
	var releases []func()
	for i := range defaultPerCred {
		release, err := adm.admit(r)
		if err != nil {
			t.Fatalf("admit %d of %d under default per-cred budget: %v", i+1, defaultPerCred, err)
		}
		releases = append(releases, release)
	}
	if _, err := adm.admit(r); !errors.Is(err, errAuthOverloaded) {
		t.Fatalf("admit past default per-cred budget = %v, want errAuthOverloaded", err)
	}
	for _, release := range releases {
		release()
	}

	tight := NewAuthAdmission(10_000, 10_000, 256, 8)
	var tightReleases []func()
	for i := range 8 {
		release, err := tight.admit(r)
		if err != nil {
			t.Fatalf("admit %d under tight per-cred budget: %v", i+1, err)
		}
		tightReleases = append(tightReleases, release)
	}
	if _, err := tight.admit(r); !errors.Is(err, errAuthOverloaded) {
		t.Fatalf("ninth under tight bound = %v, want errAuthOverloaded", err)
	}
	for _, release := range tightReleases {
		release()
	}

	// 0 ⇒ unbounded per-credential (global pool still applies).
	unbounded := NewAuthAdmission(10_000, 10_000, 16, 0)
	var uReleases []func()
	for i := range 16 {
		release, err := unbounded.admit(r)
		if err != nil {
			t.Fatalf("admit %d with per-cred=0 (unbounded): %v", i+1, err)
		}
		uReleases = append(uReleases, release)
	}
	if _, err := unbounded.admit(r); !errors.Is(err, errAuthOverloaded) {
		t.Fatalf("past global pool with per-cred=0 = %v, want errAuthOverloaded from global", err)
	}
	for _, release := range uReleases {
		release()
	}
}

// signInChecks are the upstream calls an admission slot covers, each with a
// request whose credential heldSignIns holds and then refuses.
var signInChecks = []struct {
	name    string
	refused func() *http.Request
}{
	{"token introspection", func() *http.Request { return bearerRequest("refused-token", "203.0.113.90") }},
	{"API key exchange", func() *http.Request {
		return bearerRequest(apikeys.BearerKey(keyClientA, "refused-secret"), "203.0.113.90")
	}},
	{"session whoami", func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
		r.Header.Set("X-Session-Token", "refused-session")
		r.RemoteAddr = "203.0.113.90:40000"
		return r
	}},
}

// heldSignIns stands in for Hydra and Kratos. It answers the credential of a
// signInChecks request only once answer is called, with a refusal, and counts
// those calls in held. It accepts any other token at once.
func heldSignIns(t *testing.T) (url string, held *atomic.Int32, answer func()) {
	t.Helper()
	held = &atomic.Int32{}
	release := make(chan struct{})
	answer = sync.OnceFunc(func() { close(release) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("token") != "refused-token" && r.PostFormValue("client_secret") != "refused-secret" && r.Header.Get("X-Session-Token") != "refused-session" {
			_, _ = fmt.Fprint(w, `{"active":true,"sub":"machine-1","client_id":"machine-1"}`)
			return
		}
		held.Add(1)
		<-release
		if r.URL.Path != "/admin/oauth2/introspect" {
			w.WriteHeader(http.StatusUnauthorized)
		}
		_, _ = fmt.Fprint(w, `{"active":false,"error":"invalid_client"}`)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(answer) // before Close, which waits for the calls still held
	return srv.URL, held, answer
}

// A slot is held for as long as Hydra or Kratos works on the call, not for as
// long as its caller waits, and the verdict is charged to the source either
// way: the pool counts the calls they really have. A caller that leaves takes
// nothing from one that waits for the same credential.
func TestASignInCheckKeepsItsSlotWhenItsCallerLeaves(t *testing.T) {
	for _, check := range signInChecks {
		t.Run(check.name, func(t *testing.T) {
			url, held, answer := heldSignIns(t)
			const budget = 60
			adm := NewAuthAdmission(budget, budget, 2, 0)
			gate := newOryAuth(url, url, "", url, "", false, adm, nil, nil, "").middleware(echoIdentity)
			status := func(r *http.Request) int {
				w := httptest.NewRecorder()
				gate.ServeHTTP(w, r)
				return w.Code
			}

			leaving, leave := context.WithCancel(context.Background())
			defer leave()
			left, stayed := make(chan int, 1), make(chan int, 1)
			go func() { left <- status(check.refused().WithContext(leaving)) }()
			waitUntil(t, func() bool { return held.Load() == 1 })
			go func() { stayed <- status(check.refused()) }()
			waitUntil(t, func() bool { return len(adm.inflight) == 2 })
			leave()
			time.Sleep(50 * time.Millisecond) // a slot given back early would be free by now
			if got := status(bearerRequest("good-token", "203.0.113.91")); got != http.StatusTooManyRequests {
				t.Errorf("a request while both slots' calls are unanswered = %d, want 429", got)
			}

			answer()
			<-left
			if got := <-stayed; got != http.StatusUnauthorized {
				t.Errorf("the request that stayed = %d, want the refusal, 401", got)
			}
			if tokens := adm.failures.Bucket(adm.sourceKey(check.refused())).Tokens(); tokens > budget-1.5 {
				t.Errorf("two refused requests left their source %.2f failures of %d, want both charged", tokens, budget)
			}
			if got := status(bearerRequest("good-token", "203.0.113.91")); got != http.StatusOK {
				t.Errorf("a request after the answer = %d, want 200", got)
			}
		})
	}
}

// A slot has a time limit of its own, because its request waits whether or not
// its caller does: a call that is never answered ends at the gate's client
// timeout, for the request that started it and for one that waits behind it.
func TestASignInCheckThatIsNeverAnsweredGivesItsSlotBack(t *testing.T) {
	for _, check := range signInChecks {
		t.Run(check.name, func(t *testing.T) {
			url, held, _ := heldSignIns(t)
			adm := NewAuthAdmission(60, 60, 2, 0)
			auth := newOryAuth(url, url, "", url, "", false, adm, nil, nil, "")
			if limit := auth.client.Timeout; limit <= 0 || limit > 5*time.Second {
				t.Fatalf("the gate's upstream calls end after %s, want a limit of at most 5s", limit)
			}
			auth.client.Timeout = 200 * time.Millisecond
			gate := auth.middleware(echoIdentity)

			gone, leave := context.WithCancel(context.Background())
			defer leave()
			codes := make(chan int, 2)
			send := func() {
				w := httptest.NewRecorder()
				gate.ServeHTTP(w, check.refused().WithContext(gone))
				codes <- w.Code
			}
			go send()
			waitUntil(t, func() bool { return held.Load() == 1 })
			go send()
			leave()
			for range 2 {
				select {
				case got := <-codes:
					if got != http.StatusServiceUnavailable {
						t.Errorf("a request whose call was never answered = %d, want 503", got)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("a request still holds its slot long after its call's time limit")
				}
			}
			if got := len(adm.inflight); got != 0 {
				t.Errorf("%d slots are still held, want none", got)
			}
		})
	}
}

// TestAuthOverloadedIsDistinguishableFromRateLimited pins that admission shed
// and rate-limit shed share HTTP 429 + Retry-After but carry distinct wire codes.
func TestAuthOverloadedIsDistinguishableFromRateLimited(t *testing.T) {
	gql := httptest.NewRequest(http.MethodPost, "/graphql", nil)
	rest := httptest.NewRequest(http.MethodGet, "/v1/services", nil)

	authW := httptest.NewRecorder()
	writeAuthOverloaded(authW, gql)
	if authW.Code != http.StatusTooManyRequests {
		t.Fatalf("auth GraphQL status = %d, want 429", authW.Code)
	}
	if got := authW.Header().Get("Retry-After"); got != "1" {
		t.Errorf("auth GraphQL Retry-After = %q, want 1", got)
	}
	if !strings.Contains(authW.Body.String(), `"AUTH_OVERLOADED"`) {
		t.Errorf("auth GraphQL body missing AUTH_OVERLOADED: %s", authW.Body.String())
	}
	if strings.Contains(authW.Body.String(), `"RATE_LIMITED"`) {
		t.Errorf("auth GraphQL body must not use RATE_LIMITED: %s", authW.Body.String())
	}

	rateW := httptest.NewRecorder()
	rateW.Header().Set("Retry-After", "2")
	writeTooManyRequests(rateW, gql, 2)
	if rateW.Code != http.StatusTooManyRequests {
		t.Fatalf("rate GraphQL status = %d, want 429", rateW.Code)
	}
	if !strings.Contains(rateW.Body.String(), `"RATE_LIMITED"`) {
		t.Errorf("rate GraphQL body missing RATE_LIMITED: %s", rateW.Body.String())
	}
	if strings.Contains(rateW.Body.String(), `"AUTH_OVERLOADED"`) {
		t.Errorf("rate GraphQL body must not use AUTH_OVERLOADED: %s", rateW.Body.String())
	}

	authREST := httptest.NewRecorder()
	writeAuthOverloaded(authREST, rest)
	if !strings.Contains(authREST.Body.String(), `"auth_overloaded"`) {
		t.Errorf("auth REST body missing auth_overloaded: %s", authREST.Body.String())
	}
	// The Render CLI prints this message after "too many requests: " (v2.38.0),
	// so it names no header its reader cannot see (w22/m604).
	if !strings.Contains(authREST.Body.String(), `"authentication upstream overloaded; retry shortly"`) {
		t.Errorf("auth REST body message: %s", authREST.Body.String())
	}
	rateREST := httptest.NewRecorder()
	writeTooManyRequests(rateREST, rest, 2)
	if !strings.Contains(rateREST.Body.String(), `"rate_limited"`) {
		t.Errorf("rate REST body missing rate_limited: %s", rateREST.Body.String())
	}
}
