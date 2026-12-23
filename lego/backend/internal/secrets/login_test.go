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

package secrets

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// loginServer is a store and the server behind it, which counts the Kubernetes
// logins, answers each once onLogin returns, and answers KV reads through read.
func loginServer(t *testing.T, onLogin func(), read http.HandlerFunc) (*openBaoStore, *atomic.Int32) {
	t.Helper()
	logins := new(atomic.Int32)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/auth/kubernetes/login", func(w http.ResponseWriter, _ *http.Request) {
		logins.Add(1)
		onLogin()
		core.WriteJSON(w, http.StatusOK, map[string]any{
			"auth": map[string]any{"client_token": "new", "lease_duration": 3600},
		})
	})
	mux.HandleFunc("GET /v1/tenants/data/", read)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return newOpenBaoStoreForTest(t, srv.URL), logins
}

func answerRead(w http.ResponseWriter, _ *http.Request) {
	core.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"data": map[string]string{"A": "1"}}})
}

// parallelReads runs n reads at once and returns their errors.
func parallelReads(ctx context.Context, s *openBaoStore, n int) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { _, errs[i] = s.Get(ctx, "services/web-"+strconv.Itoa(i)+"/env") })
	}
	wg.Wait()
	return errs
}

// A login that hangs costs every read waiting for it one client timeout in
// all, not one each (w27/005).
func TestOpenBaoStore_ReadsDoNotQueueBehindAHungLogin(t *testing.T) {
	release := make(chan struct{})
	s, _ := loginServer(t, func() { <-release }, answerRead)
	t.Cleanup(func() { close(release) }) // before the server's Close, which waits for its handlers
	s.client.Timeout = time.Second

	start := time.Now()
	errs := parallelReads(t.Context(), s, 5)
	elapsed := time.Since(start)
	for i, err := range errs {
		if err == nil {
			t.Errorf("read %d succeeded without a login", i)
		}
	}
	// One after another they take five timeouts.
	if limit := 2 * s.client.Timeout; elapsed > limit {
		t.Fatalf("5 parallel reads took %s, want about one client timeout (%s)", elapsed, s.client.Timeout)
	}
}

func TestOpenBaoStore_ParallelReadsAfterAnExpiryLogInOnce(t *testing.T) {
	s, logins := loginServer(t, func() {}, answerRead)
	s.token, s.tokenExp = "expired", time.Now().Add(-time.Second)
	if err := errors.Join(parallelReads(t.Context(), s, 5)...); err != nil {
		t.Fatal(err)
	}
	if got := logins.Load(); got != 1 {
		t.Fatalf("%d logins, want 1", got)
	}
}

// A caller can find no login just before another's login is stored, and must
// use that one. The window is a few instructions wide, so this answers
// logins from memory and asks many times.
func TestOpenBaoStore_ALoginJustStoredIsNotRepeated(t *testing.T) {
	var logins atomic.Int32
	s := newOpenBaoStoreForTest(t, "http://openbao.test")
	s.client.Transport = revisionRoundTripFunc(func(*http.Request) (*http.Response, error) {
		logins.Add(1)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"auth":{"client_token":"new","lease_duration":3600}}`))}, nil
	})
	const rounds = 500
	for range rounds {
		s.invalidateToken("new")
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(func() {
				if token, err := s.authToken(t.Context()); err != nil || token != "new" {
					t.Errorf("authToken = %q, %v", token, err)
				}
			})
		}
		wg.Wait()
	}
	if got := logins.Load(); got != rounds {
		t.Fatalf("%d logins in %d rounds, want one each", got, rounds)
	}
}

// The read that started the login can go away; the login goes on for the others.
func TestOpenBaoStore_ACancelledReadDoesNotFailTheSharedLogin(t *testing.T) {
	started, release := make(chan struct{}, 2), make(chan struct{})
	s, logins := loginServer(t, func() { started <- struct{}{}; <-release }, answerRead)
	releaseLogin := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseLogin)

	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() { _, err := s.Get(ctx, "services/web/env"); first <- err }()
	<-started
	second := make(chan error, 1)
	go func() { _, err := s.Get(t.Context(), "services/api/env"); second <- err }()

	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("the cancelled read = %v, want context.Canceled", err)
	}
	releaseLogin()
	if err := <-second; err != nil {
		t.Fatalf("the other read failed with the cancelled one: %v", err)
	}
	if got := logins.Load(); got != 1 {
		t.Fatalf("%d logins, want the one both reads share", got)
	}
}

// A read refused with a login that another read has already replaced uses the
// new login instead of dropping it for a third.
func TestOpenBaoStore_ALateRefusalKeepsTheNewLogin(t *testing.T) {
	slowSent, answerSlow := make(chan struct{}), make(chan struct{})
	s, logins := loginServer(t, func() {}, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "revoked" {
			answerRead(w, r)
			return
		}
		if strings.Contains(r.URL.Path, "slow") {
			close(slowSent)
			<-answerSlow
		}
		http.Error(w, "permission denied", http.StatusForbidden)
	})
	releaseSlow := sync.OnceFunc(func() { close(answerSlow) })
	t.Cleanup(releaseSlow)
	s.token, s.tokenExp = "revoked", time.Now().Add(time.Hour)

	slow := make(chan error, 1)
	go func() { _, err := s.Get(t.Context(), "services/slow/env"); slow <- err }()
	<-slowSent
	if _, err := s.Get(t.Context(), "services/web/env"); err != nil {
		t.Fatal(err)
	}
	releaseSlow()
	if err := <-slow; err != nil {
		t.Fatal(err)
	}
	if got := logins.Load(); got != 1 {
		t.Fatalf("%d logins after one revoked login, want 1", got)
	}
}
