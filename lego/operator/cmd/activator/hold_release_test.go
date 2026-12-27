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

package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	. "github.com/onsi/gomega"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/661: the requests held for one App were all sent to it in the
// same instant once it woke, and an App server that queues few connections
// (5 in Python's http.server) lost some of them.

// setListenQueue sets the length of l's queue: a second listen(2) on a listening
// socket changes nothing else.
func setListenQueue(t *testing.T, l net.Listener, backlog int) {
	t.Helper()
	raw, err := l.(*net.TCPListener).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var listenErr error
	err = raw.Control(func(fd uintptr) { listenErr = syscall.Listen(int(fd), backlog) })
	if err != nil || listenErr != nil {
		t.Fatal(err, listenErr)
	}
}

// slowListener takes acceptEvery to accept each connection.
type slowListener struct {
	net.Listener
	acceptEvery time.Duration
}

func (l slowListener) Accept() (net.Conn, error) {
	time.Sleep(l.acceptEvery)
	return l.Listener.Accept()
}

// holdUntilAll returns a handler that holds requests for the sleeping App until
// there are n, and then wakes it with its instance at the address target reads.
func holdUntilAll(t *testing.T, n int, target func() string) (http.Handler, *holder) {
	t.Helper()
	handler, h := holdFor(t, http.NotFoundHandler(), maxHeldRequests)
	h.bound = 60 * time.Second
	h.target = func(context.Context, *appv1alpha1.App) *url.URL {
		u, _ := url.Parse(target())
		return u
	}
	var awake atomic.Bool
	h.ready = func(context.Context, *appv1alpha1.App) bool {
		if len(h.total) == n {
			awake.Store(true)
		}
		return awake.Load()
	}
	return handler, h
}

// post sends n POSTs with numbered bodies at once and returns how many answers
// had each status.
func post(ctx context.Context, handler http.Handler, n int) map[int]int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	answers := map[int]int{}
	for i := range n {
		wg.Go(func() {
			req := httptest.NewRequest(http.MethodPost, "https://sleeping.onbex.co/hook",
				strings.NewReader(strconv.Itoa(i))).WithContext(ctx)
			// The transport sends a body it reads from a client in packets of its
			// own, after the headers, and one it sees is in memory along with them.
			// Linux resets only a request of more than one packet.
			req.Body = struct{ io.ReadCloser }{req.Body}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			mu.Lock()
			defer mu.Unlock()
			answers[rr.Code]++
		})
	}
	wg.Wait()
	return answers
}

func TestEveryHeldRequestReachesAnAppWithAShortListenQueue(t *testing.T) {
	for _, tc := range []struct {
		name        string
		acceptEvery time.Duration
		held        int
		// The App's queue fills. Linux leaves a connection that finds it full
		// unopened until there is room, which takeTurn relies on; macOS resets
		// it, before or after it opens. Production and CI run Linux.
		linuxOnly bool
	}{
		{"accepting faster than requests are released", 5 * time.Millisecond, maxHeldPerApp, false},
		{"accepting slower than requests are released", 80 * time.Millisecond, 40, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.linuxOnly && runtime.GOOS != "linux" {
				t.Skip("a full listen queue keeps a connection unopened on Linux only")
			}
			t.Parallel()
			var mu sync.Mutex
			seen := map[string]int{}
			app := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				mu.Lock()
				defer mu.Unlock()
				seen[string(body)]++
			}))
			setListenQueue(t, app.Listener, 5)
			app.Listener = slowListener{app.Listener, tc.acceptEvery}
			app.Start()
			t.Cleanup(app.Close)
			handler, _ := holdUntilAll(t, tc.held, func() string { return app.URL })
			if got := post(t.Context(), handler, tc.held); got[http.StatusOK] != tc.held {
				t.Errorf("answers by status = %v, want %d times 200", got, tc.held)
			}
			for i := range tc.held {
				if n := seen[strconv.Itoa(i)]; n != 1 {
					t.Errorf("the app got request %d %d times, want once", i, n)
				}
			}
		})
	}
}

// An App may close a connection it has answered on without saying so, and a
// request sent on it meanwhile is lost, so held requests share none.
func TestHeldRequestsDoNotShareAConnection(t *testing.T) {
	const held = 5
	var conns sync.Map
	app := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		conns.Store(r.RemoteAddr, true)
	}))
	t.Cleanup(app.Close)
	handler, _ := holdUntilAll(t, held, func() string { return app.URL })
	if got := post(t.Context(), handler, held); got[http.StatusOK] != held {
		t.Fatalf("answers by status = %v, want %d times 200", got, held)
	}
	n := 0
	conns.Range(func(any, any) bool { n++; return true })
	if n != held {
		t.Errorf("%d held requests used %d connections, want one each", held, n)
	}
}

// w21/m394/t012: the requests that wait to connect to an App that accepts
// nothing keep no slot that another App's cold start needs, and nothing of them is
// left once their clients are gone.
func TestAnAppThatAcceptsNothingPinsNoHoldSlots(t *testing.T) {
	const held = 8
	app, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })
	setListenQueue(t, app, 1)
	handler, h := holdUntilAll(t, held, func() string { return "http://" + app.Addr().String() })
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	done := make(chan struct{})
	go func() {
		defer close(done)
		post(ctx, handler, held)
	}()
	waiting := func() int {
		h.mu.Lock()
		defer h.mu.Unlock()
		n := 0
		for _, turn := range h.turns {
			n += turn.users
		}
		return n
	}
	g := NewWithT(t)
	g.Eventually(waiting, 5*time.Second, 5*time.Millisecond).Should(BeNumerically(">=", held-2))
	g.Eventually(func() int { return len(h.total) }, 5*time.Second, 5*time.Millisecond).Should(BeZero())
	g.Consistently(waiting, 100*time.Millisecond, 10*time.Millisecond).ShouldNot(BeZero())
	leave()
	g.Eventually(done, 5*time.Second).Should(BeClosed())
	g.Eventually(func() int {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.turns)
	}, 5*time.Second, 5*time.Millisecond).Should(BeZero())
}

// A request that waited behind others is sent to the instance that is ready
// when its turn comes, not to the one that was ready when the App woke.
func TestAHeldRequestFollowsAReplacedInstance(t *testing.T) {
	const held = 10
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(app.Close)
	var reads atomic.Int32
	handler, _ := holdUntilAll(t, held, func() string {
		if reads.Add(1) == 1 {
			return gone.URL
		}
		return app.URL
	})
	// The first few learn that the instance is gone, one at a time.
	got := post(t.Context(), handler, held)
	if got[http.StatusOK] < held/2 || got[http.StatusOK]+got[http.StatusGatewayTimeout] != held {
		t.Fatalf("answers by status = %v, want at least %d times 200 and the rest 504", got, held/2)
	}
}
