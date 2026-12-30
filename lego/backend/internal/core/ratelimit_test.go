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

package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestKeyedRateLimiterDisabledWhenZeroOrNegative(t *testing.T) {
	if NewKeyedRateLimiter[string](0, 0, time.Minute, time.Minute) != nil {
		t.Error("zero rpm should return nil (disabled)")
	}
	if NewKeyedRateLimiter[int](-1, 0, time.Minute, time.Minute) != nil {
		t.Error("negative rpm should return nil (disabled)")
	}
}

func TestKeyedRateLimiterDefaultsBurstToCeilRPM(t *testing.T) {
	rl := NewKeyedRateLimiter[string](10, 0, time.Minute, time.Minute)
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}
	// burst=ceil(10)=10, so the first 10 requests for a key should pass.
	lim := rl.Bucket("a")
	for i := 0; i < 10; i++ {
		if d := lim.Reserve().Delay(); d > 0 {
			t.Fatalf("request %d should pass immediately, got delay %v", i+1, d)
		}
	}
	// 11th request should be delayed.
	if d := lim.Reserve().Delay(); d == 0 {
		t.Error("11th request should be rate-limited")
	}
}

func TestKeyedRateLimiterPerKeyIsolation(t *testing.T) {
	rl := NewKeyedRateLimiter[string](60, 1, time.Minute, time.Minute) // burst=1
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}

	// Key "a": first passes, second is denied.
	if d := rl.Bucket("a").Reserve().Delay(); d > 0 {
		t.Fatalf("a first request: want no delay, got %v", d)
	}
	if d := rl.Bucket("a").Reserve().Delay(); d == 0 {
		t.Fatal("a second request: want delay, got none")
	}

	// Key "b": first passes independently.
	if d := rl.Bucket("b").Reserve().Delay(); d > 0 {
		t.Fatalf("b first request: want no delay, got %v", d)
	}
}

func TestKeyedRateLimiterNilSafe(t *testing.T) {
	var rl *KeyedRateLimiter[string]
	if lim := rl.Bucket("any"); lim != nil {
		t.Fatalf("nil limiter Bucket should return nil, got %v", lim)
	}
	if h := rl.Handle("any"); !h.IsZero() {
		t.Fatalf("nil limiter Handle should be zero, got %+v", h)
	}
}

func TestKeyedRateLimiterSweepsIdleEntries(t *testing.T) {
	idle := 10 * time.Millisecond
	sweep := 5 * time.Millisecond
	rl := NewKeyedRateLimiter[string](60, 1, idle, sweep)
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}

	// Create an entry.
	_ = rl.Bucket("x")
	if len(rl.entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(rl.entries))
	}

	// Wait long enough for the entry to be considered idle plus a sweep window.
	time.Sleep(idle + sweep + 10*time.Millisecond)

	// A new Bucket call should trigger the sweep and remove the idle entry.
	_ = rl.Bucket("y")
	if _, ok := rl.entries["x"]; ok {
		t.Error("idle entry 'x' should have been swept")
	}
	if _, ok := rl.entries["y"]; !ok {
		t.Error("entry 'y' should exist")
	}
}

func TestKeyedRateLimiterAcceptsComparableKeyTypes(t *testing.T) {
	// [32]byte is comparable and matches deploys' SHA-256 key shape.
	rl := NewKeyedRateLimiter[[32]byte](60, 1, time.Minute, time.Minute)
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}
	var k [32]byte
	k[0] = 1
	if lim := rl.Bucket(k); lim == nil {
		t.Fatal("want non-nil limiter for [32]byte key")
	}
}

func TestKeyedRateLimiterPreservesRateAndBurst(t *testing.T) {
	rl := NewKeyedRateLimiter[string](120, 5, time.Minute, time.Minute)
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}
	if rl.rps != rate.Limit(2) {
		t.Errorf("rps = %v, want 2", rl.rps)
	}
	if rl.burst != 5 {
		t.Errorf("burst = %d, want 5", rl.burst)
	}
}

// TestKeyedRateLimiterCapsEntries is the codex-security 2026-08 F1 bound: a
// key-space flood (one distinct key per request — the shape of an anonymous
// caller rotating bearer tokens) must never grow the map past
// maxKeyedRateLimitEntries. At the cap the idle are swept first, then the map
// is reset wholesale, mirroring TTLCache's CacheMax discipline.
func TestKeyedRateLimiterCapsEntries(t *testing.T) {
	rl := NewKeyedRateLimiter[string](60, 1, time.Hour, time.Hour) // idle entries never swept mid-test
	if rl == nil {
		t.Fatal("want non-nil limiter")
	}
	for i := 0; i < maxKeyedRateLimitEntries*2; i++ {
		_ = rl.Bucket(fmt.Sprintf("flood-key-%d", i))
	}
	if got := rl.Entries(); got > maxKeyedRateLimitEntries {
		t.Errorf("entries = %d after %d distinct keys; want ≤ %d — the map must be capped, not unbounded",
			got, maxKeyedRateLimitEntries*2, maxKeyedRateLimitEntries)
	}
}

func TestSetRateLimitHeadersReportsTheTightestBucket(t *testing.T) {
	roomy := RateLimitBucketState{Tokens: 10, RPS: 1, Burst: 10}
	tight := RateLimitBucketState{Tokens: 1, RPS: 0.5, Burst: 4} // 1 token left, 3 to refill at 0.5/s
	h := http.Header{}
	SetRateLimitHeaders(h, false, roomy, tight)
	if h.Get("RateLimit-Limit") != "4" || h.Get("RateLimit-Remaining") != "1" || h.Get("RateLimit-Reset") != "6" {
		t.Errorf("headers = %v, want the tight bucket's 4/1/6", h)
	}
	full := http.Header{}
	SetRateLimitHeaders(full, false, roomy)
	if full.Get("RateLimit-Remaining") != "10" || full.Get("RateLimit-Reset") != "0" {
		t.Errorf("full bucket = %v, want remaining 10 and reset 0", full)
	}
	refused := http.Header{}
	SetRateLimitHeaders(refused, true, roomy)
	if refused.Get("RateLimit-Remaining") != "0" {
		t.Errorf("refused remaining = %q, want 0", refused.Get("RateLimit-Remaining"))
	}
}

// ReserveEach takes from every bucket or from none: a refusal by a later
// bucket gives the earlier bucket's token back, and reports that bucket's wait.
func TestReserveEachTakesFromAllOrNone(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	wide := rate.NewLimiter(rate.Limit(1), 5)
	narrow := rate.NewLimiter(rate.Limit(1.0/60), 1)
	taken, wait := ReserveEach(now, 1, wide, narrow)
	if wait != 0 || len(taken) != 2 {
		t.Fatalf("first reserve = %d reservations, wait %v", len(taken), wait)
	}
	taken, wait = ReserveEach(now, 1, wide, narrow)
	if len(taken) != 2 || wait != time.Minute {
		t.Fatalf("refused reserve = %d reservations, wait %v, want 2 and the narrow bucket's minute", len(taken), wait)
	}
	if got := wide.TokensAt(now); got != 4 {
		t.Fatalf("wide bucket holds %v tokens after a refusal, want 4 (the refused request's token given back)", got)
	}
	if got := narrow.TokensAt(now); got != 0 {
		t.Fatalf("narrow bucket holds %v tokens, want 0 (no debt left by the refusal)", got)
	}
	// A refusal by the first bucket never reaches the second.
	taken, wait = ReserveEach(now, 1, narrow, wide)
	if len(taken) != 1 || wait != time.Minute || wide.TokensAt(now) != 4 {
		t.Fatalf("first-bucket refusal = %d reservations, wait %v, wide %v", len(taken), wait, wide.TokensAt(now))
	}
}

// Racing requests reach a bucket out of the order they read the clock in. A
// refusal that took a token and gave it back rewound the bucket's refill clock
// to its own older reading, and the next one refilled the interval again.
func TestRefusalsOnClockReadingsOutOfOrderChangeNoBucket(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	wide, narrow := rate.NewLimiter(10, 5), rate.NewLimiter(10, 3)
	for i := range 3 {
		if _, wait := ReserveEach(now, 1, wide, narrow); wait != 0 {
			t.Fatalf("take %d of the narrow bucket's 3 waits %v", i+1, wait)
		}
	}
	for i := range 1000 {
		_, older := ReserveEach(now.Add(-10*time.Millisecond), 1, wide, narrow)
		_, newer := ReserveEach(now, 1, wide, narrow)
		if older == 0 || newer == 0 {
			t.Fatalf("admitted after %d refusals with no time passed", 2*i)
		}
	}
	if w, n := wide.TokensAt(now), narrow.TokensAt(now); w != 2 || n != 0 {
		t.Fatalf("after the refusals the buckets hold %v and %v tokens, want 2 and 0", w, n)
	}
}

func TestSetRateLimitRefusalWritesRetryAfterAndRemainingZero(t *testing.T) {
	bucket := RateLimitBucketState{Tokens: 0, RPS: 10.0 / 60, Burst: 10}
	h := http.Header{}
	if got := SetRateLimitRefusal(h, 5500*time.Millisecond, bucket); got != 6 {
		t.Fatalf("seconds = %d, want 5.5 s rounded up", got)
	}
	if h.Get("Retry-After") != "6" || h.Get("RateLimit-Limit") != "10" || h.Get("RateLimit-Remaining") != "0" {
		t.Fatalf("headers = %v", h)
	}
	if got := SetRateLimitRefusal(nil, time.Millisecond, bucket); got != 1 {
		t.Fatalf("seconds without a header = %d, want the 1 s floor", got)
	}
}

// The scope's refund puts back exactly the token an admitted request took,
// once, long after the reservation's own Cancel would restore nothing, and
// never fills a bucket past its burst.
func TestRateLimitScopeRefundsOnceAndNeverPastTheBurst(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	subject := rate.NewLimiter(rate.Limit(1.0/60), 3)
	workspace := rate.NewLimiter(rate.Limit(1.0/60), 3)
	// Two requests were admitted; the scope is the second one's.
	ReserveEach(now, 1, subject, workspace)
	taken, _ := ReserveEach(now, 1, subject, workspace)
	later := now.Add(time.Second)
	taken[0].CancelAt(later)
	if got := subject.TokensAt(later); got >= 1.5 {
		t.Fatalf("Reservation.CancelAt restored a spent token (%v): Refund no longer needs its own arithmetic", got)
	}
	h := http.Header{}
	scope := NewRateLimitScope(h, []RateLimitBucket{LocalRateLimitBucket(subject), LocalRateLimitBucket(workspace)}, false)
	ctx := WithRateLimitScope(t.Context(), scope)
	if got := RateLimitScopeFrom(ctx); got != scope || got.Header() == nil {
		t.Fatalf("scope from context = %+v", got)
	}
	if !scope.Refund(ctx, later) {
		t.Fatal("first Refund returned false, want true")
	}
	if scope.Refund(ctx, later) {
		t.Fatal("second Refund returned true, want false")
	}
	for name, bucket := range map[string]*rate.Limiter{"subject": subject, "workspace": workspace} {
		if n := drain(bucket, later); n != 2 {
			t.Errorf("%s bucket admitted %d after two refunds of one request, want 2: its own token back, once", name, n)
		}
	}
	// A full bucket refunded stays at its burst.
	full := rate.NewLimiter(rate.Limit(1.0/60), 3)
	NewRateLimitScope(nil, []RateLimitBucket{LocalRateLimitBucket(full)}, false).Refund(t.Context(), now)
	if n := drain(full, now); n != 3 {
		t.Fatalf("a refund filled a full bucket to %d, want its burst of 3", n)
	}
	// No scope: every method is a no-op.
	var none *RateLimitScope
	if none.Refund(t.Context(), now) {
		t.Fatal("nil scope Refund returned true")
	}
	none.SetHeaders(true, RateLimitBucketState{Tokens: 9, RPS: 1, Burst: 10})
	if RateLimitScopeFrom(t.Context()) != nil || none.Header() != nil {
		t.Fatal("a missing scope is not empty")
	}
}

func TestRateLimitScopeSetHeaders(t *testing.T) {
	general := RateLimitBucketState{Tokens: 499, RPS: 500.0 / 60, Burst: 500}
	lowGeneral := RateLimitBucketState{Tokens: 2, RPS: 3.0 / 60, Burst: 3}
	read := RateLimitBucketState{Tokens: 399, RPS: 400.0 / 60, Burst: 400}
	read2 := RateLimitBucketState{Tokens: 398, RPS: 400.0 / 60, Burst: 400}
	exec := RateLimitBucketState{Tokens: 999, RPS: 1000.0 / 60, Burst: 1000}
	capture := RateLimitBucketState{Tokens: 9, RPS: 10.0 / 60, Burst: 10}

	assertHeaders := func(t *testing.T, h http.Header, wantLimit, wantRemaining string) {
		t.Helper()
		if h.Get("RateLimit-Limit") != wantLimit || h.Get("RateLimit-Remaining") != wantRemaining {
			t.Fatalf("headers = %v, want Limit=%s Remaining=%s", h, wantLimit, wantRemaining)
		}
	}

	// Primary scope replace=true overwrites stale general headers even when the
	// operation bucket has more remaining tokens than the refunded general one.
	h := http.Header{}
	SetRateLimitHeaders(h, false, general)
	scope := NewRateLimitScope(h, nil, false)
	scope.SetHeaders(true, exec)
	assertHeaders(t, h, "1000", "999")

	// Subsequent non-replacing charges keep the tighter remaining count.
	scope.SetHeaders(false, capture)
	assertHeaders(t, h, "10", "9")
	scope.SetHeaders(false, exec)
	assertHeaders(t, h, "10", "9")

	// Primary scope replace=true also overrides a tighter refunded general bucket.
	hLow := http.Header{}
	SetRateLimitHeaders(hLow, false, lowGeneral)
	NewRateLimitScope(hLow, nil, false).SetHeaders(true, read)
	assertHeaders(t, hLow, "400", "399")

	// Mixed request (replace=false) keeps a tighter unrefunded general bucket,
	// and updates when the operation bucket is tighter.
	hMixedTight := http.Header{}
	SetRateLimitHeaders(hMixedTight, false, lowGeneral)
	NewRateLimitScope(hMixedTight, nil, false).SetHeaders(false, read)
	assertHeaders(t, hMixedTight, "3", "2")

	hMixedWide := http.Header{}
	SetRateLimitHeaders(hMixedWide, false, general)
	NewRateLimitScope(hMixedWide, nil, false).SetHeaders(false, read)
	assertHeaders(t, hMixedWide, "400", "399")

	// Once a refusal wrote Retry-After, later admitted sibling fields keep it.
	hRefused := http.Header{}
	SetRateLimitRefusal(hRefused, 6*time.Second, RateLimitBucketState{Tokens: 0, RPS: 10.0 / 60, Burst: 10})
	NewRateLimitScope(hRefused, nil, false).SetHeaders(true, read)
	if hRefused.Get("Retry-After") != "6" {
		t.Fatalf("Retry-After = %q, want 6", hRefused.Get("Retry-After"))
	}
	assertHeaders(t, hRefused, "10", "0")

	// Batch members past the first never clobber a tighter existing header even
	// when they refund their own batch token, while still tightening.
	hBatch := http.Header{}
	SetRateLimitHeaders(hBatch, false, lowGeneral)
	child := NewRateLimitScope(hBatch, nil, false).Another(false)
	child.SetHeaders(true, read)
	assertHeaders(t, hBatch, "3", "2")

	hBatchRead := http.Header{}
	SetRateLimitHeaders(hBatchRead, false, read)
	NewRateLimitScope(hBatchRead, nil, false).Another(false).SetHeaders(true, read2)
	assertHeaders(t, hBatchRead, "400", "398")
}

type failingRateLimitStore struct {
	err   error
	after time.Duration // how long a take waits before it fails
}

func (f failingRateLimitStore) TakeRateLimitBuckets(context.Context, time.Time, int, []RateLimitBucketSpec) ([]RateLimitBucketState, time.Duration, error) {
	time.Sleep(f.after)
	return nil, 0, f.err
}

func (f failingRateLimitStore) RefundRateLimitBuckets(context.Context, time.Time, int, []RateLimitBucketSpec) error {
	return f.err
}

func (f failingRateLimitStore) PeekRateLimitBucket(context.Context, time.Time, RateLimitBucketSpec) (RateLimitBucketState, error) {
	return RateLimitBucketState{}, f.err
}

// When the shared store returns an error, TakeRateLimitBuckets and
// PeekRateLimitBucket fall back fail-open to the local in-process bucket and
// continue enforcing the local bound.
func TestTakeRateLimitBucketsFallsBackToLocalOnStoreError(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	rl := NewKeyedRateLimiter[string](60, 1, time.Minute, time.Minute)
	rl.SetSharedStore(failingRateLimitStore{err: errors.New("postgres down")}, "general:caller", nil)

	bucket := rl.Handle("id:u1")
	if st := PeekRateLimitBucket(t.Context(), now, bucket); st.Tokens < 1 {
		t.Fatalf("peek fallback tokens = %v, want 1", st.Tokens)
	}
	states, wait, usedStore := TakeRateLimitBuckets(t.Context(), now, 1, bucket)
	if usedStore || wait != 0 || len(states) != 1 {
		t.Fatalf("first fallback take: usedStore=%v wait=%v states=%+v", usedStore, wait, states)
	}
	_, wait, usedStore = TakeRateLimitBuckets(t.Context(), now, 1, bucket)
	if usedStore || wait == 0 {
		t.Fatalf("second fallback take should be locally rate-limited: usedStore=%v wait=%v", usedStore, wait)
	}
}

// A store that stalls fails each request after a different wait, so the
// fallback judges a request at the time the store failed it, not at the older
// reading its caller took: a local bucket handed such readings out of order
// refills the same interval more than once.
func TestTheFallbackJudgesARequestAtTheTimeTheStoreFailedIt(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	rl := NewKeyedRateLimiter[string](20*60, 1, time.Minute, time.Minute)
	rl.SetSharedStore(failingRateLimitStore{err: errors.New("postgres stalled"), after: 60 * time.Millisecond}, "general:caller", nil)
	rl.Bucket("id:u1").ReserveN(now, 1)
	if _, wait, usedStore := TakeRateLimitBuckets(t.Context(), now, 1, rl.Handle("id:u1")); usedStore || wait != 0 {
		t.Fatalf("usedStore=%v wait=%v, want the token that 50 ms refilled while the store took 60 ms to fail", usedStore, wait)
	}
}

func drain(bucket *rate.Limiter, now time.Time) int {
	n := 0
	for bucket.AllowN(now, 1) {
		n++
	}
	return n
}

// A deploy-row verb spends its service's bucket once it has authorized the
// caller (w37/m980): once per request, whatever the spelling (the verb passes
// the srv- id), giving back the token the request's limiter held for it, and
// answering the bucket's RateLimit headers, with Retry-After on a refusal.
// Nothing is spent without a limiter, without the Render-surface mark, for a
// session caller (the dashboard keeps the general budget), or for a dry-run
// by a caller who may not make the real call.
func TestSettleDeployRowSpendSpendsTheServicesBucketOncePerAuthorizedRequest(t *testing.T) {
	limiter := NewKeyedRateLimiter[string](10, 10, time.Minute, time.Minute)
	apiKey := WithIdentity(t.Context(), Identity{Subject: "key-a", ClientID: "key-a", Method: MethodOAuth2})
	session := WithIdentity(t.Context(), Identity{Subject: "user-a", Method: MethodSession})
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	remaining := func() float64 {
		return PeekRateLimitBucket(t.Context(), now, limiter.Handle("srv-web")).Tokens
	}
	// request is one Render-surface request: the limiter took a token of the
	// caller's general bucket and left its scope, and the adapter marked it.
	request := func(ctx context.Context) (context.Context, http.Header, *rate.Limiter) {
		general := rate.NewLimiter(rate.Limit(500.0/60), 500)
		general.ReserveN(now, 1)
		h := http.Header{}
		scope := NewRateLimitScope(h, []RateLimitBucket{LocalRateLimitBucket(general)}, false)
		return WithRateLimitScope(WithSettleDeployRow(ctx), scope), h, general
	}
	viewerPreview := context.WithValue(apiKey, dryRunKey{}, func() bool { return false })
	ownerPreview := context.WithValue(apiKey, dryRunKey{}, func() bool { return true })
	for name, ctx := range map[string]context.Context{
		"an unmarked call":                   apiKey,
		"a session":                          WithSettleDeployRow(session),
		"a viewer's dry-run":                 WithSettleDeployRow(viewerPreview),
		"a call with rate limiting disabled": nil,
	} {
		l := limiter
		if ctx == nil {
			ctx, l = WithSettleDeployRow(apiKey), nil
		}
		if err := SettleDeployRowSpend(ctx, l, now, "srv-web"); err != nil || remaining() != 10 {
			t.Fatalf("%s spent the service's bucket: err %v, %v tokens left", name, err, remaining())
		}
	}

	ctx, h, general := request(apiKey)
	if err := SettleDeployRowSpend(ctx, limiter, now, "srv-web"); err != nil {
		t.Fatal(err)
	}
	if remaining() != 9 || general.TokensAt(now) != 500 {
		t.Fatalf("first settle: service %v tokens, caller %v; want 9 and its token back (500)", remaining(), general.TokensAt(now))
	}
	if h.Get("RateLimit-Limit") != "10" || h.Get("RateLimit-Remaining") != "9" || h.Get("RateLimit-Reset") != "6" {
		t.Fatalf("admitted settle headers = %v, want the service bucket's 10, 9 and 6", h)
	}
	// The same request settling again, or a deploy-row verb it runs inside
	// itself, spends nothing more.
	for _, again := range []context.Context{ctx, WithSettleDeployRow(ctx)} {
		if err := SettleDeployRowSpend(again, limiter, now, "srv-web"); err != nil || remaining() != 9 {
			t.Fatalf("a second settle in one request: err %v, %v tokens left, want 9", err, remaining())
		}
	}
	ctx, _, _ = request(ownerPreview)
	if err := SettleDeployRowSpend(ctx, limiter, now, "srv-web"); err != nil || remaining() != 8 {
		t.Fatalf("an owner's dry-run: err %v, %v tokens left, want 8", err, remaining())
	}
	for range 8 {
		ctx, _, _ = request(apiKey)
		if err := SettleDeployRowSpend(ctx, limiter, now, "srv-web"); err != nil {
			t.Fatalf("settle within the ten: %v", err)
		}
	}

	ctx, h, general = request(apiKey)
	err := SettleDeployRowSpend(ctx, limiter, now, "srv-web")
	if !errors.Is(err, ErrTooManyRequests) {
		t.Fatalf("empty service bucket refuses with 429, got %v", err)
	}
	var coded *CodedError
	if !errors.As(err, &coded) || coded.Code != "rate_limited" || coded.Params["retryAfterSeconds"] != 6 {
		t.Fatalf("refusal = %v, want rate_limited with retryAfterSeconds 6", err)
	}
	if h.Get("Retry-After") != "6" || h.Get("RateLimit-Limit") != "10" || h.Get("RateLimit-Remaining") != "0" {
		t.Fatalf("refused settle headers = %v, want Retry-After 6 and the service bucket's 10 and 0", h)
	}
	if general.TokensAt(now) != 500 {
		t.Fatalf("a refused settle kept the caller's token (%v left), want it given back as a row's refusal does", general.TokensAt(now))
	}
}

// The Render CLI prints a 429's message (v2.38.0), so it names the wait in
// words a reader can act on, singular for one second (w22/m604).
func TestRateLimitExceededMessageNamesTheWait(t *testing.T) {
	for seconds, want := range map[int]string{
		1:  "rate limit exceeded; retry in 1 second",
		2:  "rate limit exceeded; retry in 2 seconds",
		60: "rate limit exceeded; retry in 60 seconds",
	} {
		if got := RateLimitExceededMessage(seconds); got != want {
			t.Errorf("RateLimitExceededMessage(%d) = %q, want %q", seconds, got, want)
		}
	}
}
