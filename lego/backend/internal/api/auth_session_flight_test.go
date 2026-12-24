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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// heldKratos is Kratos's whoami, answering each one after hold or when the
// test releases it. It reads whether a session is live when a whoami
// arrives, as Kratos reads its store, counts the whoamis it gets and
// remembers how many it answered at once. Cookies ory_kratos_session=live and
// ory_kratos_session=other are two live sessions until revoked.
type heldKratos struct {
	url        string
	hold       time.Duration
	release    chan struct{}
	whoamis    atomic.Int32
	running    atomic.Int32
	mostAtOnce atomic.Int32
	revoked    atomic.Bool
}

func newHeldKratos(t *testing.T, hold time.Duration) *heldKratos {
	t.Helper()
	k := &heldKratos{hold: hold, release: make(chan struct{})}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sessions/whoami" {
			http.NotFound(w, r)
			return
		}
		k.whoamis.Add(1)
		cookie := r.Header.Get("Cookie")
		live := !k.revoked.Load() && (strings.Contains(cookie, "ory_kratos_session=live") || strings.Contains(cookie, "ory_kratos_session=other"))
		k.noteRunning(k.running.Add(1))
		select {
		case <-k.release:
		case <-time.After(k.hold):
		}
		k.running.Add(-1)
		if !live {
			http.Error(w, `{"error":{"code":401}}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"sess-1","identity":{"id":"identity-1","traits":{"email":"ada@example.com"}}}`)
	}))
	t.Cleanup(srv.Close)
	k.url = srv.URL
	return k
}

// noteRunning raises mostAtOnce to now when now is more.
func (k *heldKratos) noteRunning(now int32) {
	for {
		most := k.mostAtOnce.Load()
		if now <= most || k.mostAtOnce.CompareAndSwap(most, now) {
			return
		}
	}
}

func (k *heldKratos) waitWhoamis(t *testing.T, n int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for k.whoamis.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("Kratos got %d whoamis, want %d", k.whoamis.Load(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// sessionGate is the auth gate in front of k with adm, telling observed of
// each session request.
func sessionGate(k *heldKratos, adm *AuthAdmission, observed *observedSessions) http.Handler {
	a := newOryAuth(k.url, k.url, "", "", "", false, adm, nil, nil, "")
	a.signIns = observed
	return a.middleware(echoIdentity)
}

func cookieRequest(cookie string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/v1/services", nil)
	r.Header.Set("Cookie", "ory_kratos_session="+cookie)
	return r
}

// sendAtOnce sends one request per cookie through gate together and returns
// each answer's status.
func sendAtOnce(gate http.Handler, cookies ...string) []int {
	codes := make([]int, len(cookies))
	var wg sync.WaitGroup
	for i, cookie := range cookies {
		wg.Go(func() {
			w := httptest.NewRecorder()
			gate.ServeHTTP(w, cookieRequest(cookie))
			codes[i] = w.Code
		})
	}
	wg.Wait()
	return codes
}

// w22/m1223/t002: a Metrics page's burst sends a pod 7 or 8 requests on one
// session at once, and each sent Kratos its own whoami: 5 to 221 ms each in
// the burst on production, against 3 to 7 ms alone. Now the pod has at most
// one whoami of a session in flight: the first request's, and one the
// requests that arrived during it share. Two sessions do not wait for each
// other.
func TestOneSessionsBurstSendsKratosOneWhoamiAtATime(t *testing.T) {
	k := newHeldKratos(t, 100*time.Millisecond)
	gate := sessionGate(k, nil, &observedSessions{})
	const burst = 8
	for i, code := range sendAtOnce(gate, slices.Repeat([]string{"live"}, burst)...) {
		if code != http.StatusOK {
			t.Errorf("request %d = %d, want 200", i, code)
		}
	}
	if got := k.whoamis.Load(); got > 2 {
		t.Errorf("%d requests on one session at once sent %d whoamis, want at most 2", burst, got)
	}
	if got := k.mostAtOnce.Load(); got != 1 {
		t.Errorf("Kratos answered %d whoamis of one session at once, want 1", got)
	}

	two := newHeldKratos(t, 100*time.Millisecond)
	for i, code := range sendAtOnce(sessionGate(two, nil, &observedSessions{}), "live", "other") {
		if code != http.StatusOK {
			t.Errorf("request %d = %d, want 200", i, code)
		}
	}
	if got, most := two.whoamis.Load(), two.mostAtOnce.Load(); got != 2 || most != 2 {
		t.Errorf("two sessions at once sent %d whoamis, %d at once; want 2, together", got, most)
	}
}

// A request is never judged by a whoami that began before it arrived. A
// session revoked while a whoami of it is in flight is refused on the next
// request, which waits for a whoami of its own: sharing the one in flight
// would let it through on Kratos's read from before the revocation.
func TestASessionRevokedDuringAWhoamiIsRefusedOnTheNextRequest(t *testing.T) {
	k := newHeldKratos(t, 5*time.Second)
	adm := NewAuthAdmission(60, 60, 0, 0)
	gate := sessionGate(k, adm, &observedSessions{})
	before := make(chan int, 1)
	go func() { before <- sendAtOnce(gate, "live")[0] }()
	k.waitWhoamis(t, 1)

	k.revoked.Store(true)
	after := make(chan int, 1)
	go func() { after <- sendAtOnce(gate, "live")[0] }()
	// Give the request that arrived after the revocation time to find the
	// whoami in flight.
	time.Sleep(100 * time.Millisecond)
	k.release <- struct{}{}
	if code := <-before; code != http.StatusOK {
		t.Errorf("the request whose whoami read the live session = %d, want 200", code)
	}
	for k.whoamis.Load() < 2 {
		select {
		case code := <-after:
			t.Fatalf("the request that arrived after the revocation was answered %d by the whoami that began before it", code)
		case <-time.After(time.Millisecond):
		}
	}
	k.release <- struct{}{}
	if code := <-after; code != http.StatusUnauthorized {
		t.Errorf("the request that arrived after the revocation = %d, want 401", code)
	}
	if tokens := adm.failures.Bucket(adm.sourceKey(cookieRequest("live"))).Tokens(); tokens > 59.5 {
		t.Errorf("the refused request left its source %.2f tokens of 60, want it charged one", tokens)
	}
}

// The requests that share a whoami are each admitted, shed, charged and
// recorded as when each sent its own: a refused session charges its source
// once per request, a live one reaches the sign-in record once per request,
// and a session over its in-flight budget is shed per request.
func TestASharedWhoamiCountsEachRequest(t *testing.T) {
	const burst = 8
	k := newHeldKratos(t, 100*time.Millisecond)
	adm := NewAuthAdmission(60, 60, 0, 0)
	observed := &observedSessions{}
	gate := sessionGate(k, adm, observed)

	for i, code := range sendAtOnce(gate, slices.Repeat([]string{"revoked"}, burst)...) {
		if code != http.StatusUnauthorized {
			t.Errorf("refused request %d = %d, want 401", i, code)
		}
	}
	if tokens := adm.failures.Bucket(adm.sourceKey(cookieRequest("revoked"))).Tokens(); tokens > 60-burst+0.5 {
		t.Errorf("%d refused requests left their source %.2f tokens of 60, want each charged", burst, tokens)
	}

	for i, code := range sendAtOnce(gate, slices.Repeat([]string{"live"}, burst)...) {
		if code != http.StatusOK {
			t.Errorf("live request %d = %d, want 200", i, code)
		}
	}
	observed.mu.Lock()
	recorded := len(observed.sessions)
	observed.mu.Unlock()
	if recorded != burst {
		t.Errorf("%d live requests reached the sign-in record %d times, want once each", burst, recorded)
	}
	if !adm.wasAuthenticated(cookieRequest("live")) {
		t.Error("the live session is not remembered as authenticated")
	}

	shedding := newHeldKratos(t, 100*time.Millisecond)
	shed := 0
	for _, code := range sendAtOnce(sessionGate(shedding, NewAuthAdmission(60, 60, 0, 4), &observedSessions{}), slices.Repeat([]string{"live"}, burst)...) {
		if code == http.StatusTooManyRequests {
			shed++
		}
	}
	if shed != burst-4 {
		t.Errorf("%d requests on a session allowed 4 in flight shed %d, want %d", burst, shed, burst-4)
	}
}
