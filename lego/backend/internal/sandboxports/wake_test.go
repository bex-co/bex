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

package sandboxports

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
)

// A request to a suspended sandbox wakes it and is forwarded once the app
// listens on the exposed port, as Render's is since 2026-12-23
// (w8-routine/m990).

func resuming() *sandboxhost.Target {
	return &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Status: sandboxhost.StatusResuming}
}

// wakeEdge is an edge with a short hold and a fast poll, so a test crosses
// the bound in well under a second.
func wakeEdge(t *testing.T, r *fakeResolver, hold time.Duration) (*Proxy, *httptest.Server) {
	t.Helper()
	p := &Proxy{Resolver: r, Metrics: NewMetrics(), CacheTTL: 50 * time.Millisecond, WakeHold: hold, WakePoll: 10 * time.Millisecond}
	return p, edge(t, p)
}

// echoBody stands in for an app that answers a request's method and body.
func echoBody(t *testing.T) int {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, r.Method+" "+string(body))
	}))
	t.Cleanup(srv.Close)
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	return port
}

// freePort is a local port nothing listens on, which a test may listen on
// later.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func post(t *testing.T, srv *httptest.Server, h, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/hook", strings.NewReader(body))
	req.Host = h
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(got)
}

func waitSamples(t *testing.T, p *Proxy) uint64 {
	t.Helper()
	metrics, err := p.Metrics.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range metrics {
		if mf.GetName() == "bex_sandbox_ports_wake_wait_seconds" {
			return mf.GetMetric()[0].GetHistogram().GetSampleCount()
		}
	}
	t.Fatal("no wake wait histogram")
	return 0
}

// eventually waits for ok, long enough for a machine that leaves the test no
// CPU for a while.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("not within 30 s: %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func results(p *Proxy, r requestResult) float64 {
	return testutil.ToFloat64(p.Metrics.requests.WithLabelValues(string(r)))
}

// The note's repro, as the edge sees it: the first request to a suspended
// sandbox asks bex-api to wake it, is held while the sandbox resumes, and is
// forwarded once the sandbox runs, with its body whole.
func TestProxyHoldsARequestThroughAWake(t *testing.T) {
	port := echoBody(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: resuming()}
	p, srv := wakeEdge(t, r, 5*time.Second)
	go func() {
		time.Sleep(150 * time.Millisecond)
		r.set(port, running())
	}()
	code, body := post(t, srv, host(port), `{"event":"push"}`)
	if code != http.StatusOK || body != `POST {"event":"push"}` {
		t.Fatalf("held request = %d %q, want 200 with the body forwarded whole", code, body)
	}
	if n := r.wakes.Load(); n < 1 {
		t.Fatal("the request never asked bex-api to wake the sandbox")
	}
	if got := results(p, resultForwarded); got != 1 {
		t.Fatalf("forwarded = %v, want 1", got)
	}
	if n := waitSamples(t, p); n != 1 {
		t.Fatalf("%d waits recorded, want 1", n)
	}
}

// A sandbox that is suspending is held too, and woken on the re-ask that reads
// it suspended: a pause in flight cannot be resumed until it settles.
func TestProxyHoldsASuspendingSandboxAndWakesItOnceSuspended(t *testing.T) {
	port := echoBody(t)
	suspending := &sandboxhost.Target{Workspace: "tea-a", Status: sandboxhost.StatusSuspending}
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspending}, woken: resuming()}
	_, srv := wakeEdge(t, r, 5*time.Second)
	go func() {
		time.Sleep(100 * time.Millisecond)
		r.set(port, suspended())
		for r.wakes.Load() == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		r.set(port, running())
	}()
	if code, body := post(t, srv, host(port), "x"); code != http.StatusOK || body != "POST x" {
		t.Fatalf("held request = %d %q, want 200", code, body)
	}
}

// Once the sandbox runs, the request waits for the port to accept a
// connection: a woken bex sandbox runs no process until something starts it
// (ADR104 D5). A server that starts inside the bound gets the request.
func TestProxyForwardsOnceThePortListens(t *testing.T) {
	port := freePort(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: running()}
	_, srv := wakeEdge(t, r, 3*time.Second)
	app := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "started late")
	})}
	t.Cleanup(func() { _ = app.Close() })
	go func() {
		time.Sleep(200 * time.Millisecond)
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			t.Errorf("listen: %v", err)
			return
		}
		_ = app.Serve(l)
	}()
	if code, body := get(t, srv, host(port)); code != http.StatusOK || body != "started late" {
		t.Fatalf("held request = %d %q, want the late server's 200", code, body)
	}
}

// With nothing listening on the woken sandbox's port, the request gets the
// no-listener 502 once the bound passes.
func TestProxyNothingListeningAtTheBoundIs502(t *testing.T) {
	port := freePort(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: running()}
	p, srv := wakeEdge(t, r, 200*time.Millisecond)
	start := time.Now()
	code, body := get(t, srv, host(port))
	if code != http.StatusBadGateway || body != noListenerBody {
		t.Fatalf("nothing listening = %d %q, want 502 %q", code, body, noListenerBody)
	}
	if waited := time.Since(start); waited < 200*time.Millisecond {
		t.Fatalf("answered after %v, before the bound", waited)
	}
	if got := results(p, resultWakeTimeout); got != 1 {
		t.Fatalf("wake_timeout = %v, want 1", got)
	}
}

// OpenSandbox reads a resumed sandbox running a moment before its new pod is
// ready, and bex-api gives no address until it is: the held request waits
// through that too.
func TestProxyHoldsUntilTheResumedPodIsReady(t *testing.T) {
	port := echoBody(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: resuming()}
	_, srv := wakeEdge(t, r, 5*time.Second)
	go func() {
		time.Sleep(100 * time.Millisecond)
		r.set(port, &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Status: sandboxhost.StatusRunning})
		time.Sleep(150 * time.Millisecond)
		r.set(port, running())
	}()
	if code, body := post(t, srv, host(port), "y"); code != http.StatusOK || body != "POST y" {
		t.Fatalf("held request = %d %q, want 200 once the pod is ready", code, body)
	}
}

// A sandbox still resuming at the bound gets the not-running 503.
func TestProxyStillResumingAtTheBoundIs503(t *testing.T) {
	port, seen := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: resuming()}
	p, srv := wakeEdge(t, r, 200*time.Millisecond)
	start := time.Now()
	code, body := get(t, srv, host(port))
	if code != http.StatusServiceUnavailable || body != notRunningBody {
		t.Fatalf("still resuming = %d %q, want 503 %q", code, body, notRunningBody)
	}
	if waited := time.Since(start); waited < 200*time.Millisecond {
		t.Fatalf("answered after %v, before the bound", waited)
	}
	if got := results(p, resultWakeTimeout); got != 1 {
		t.Fatalf("wake_timeout = %v, want 1", got)
	}
	if len(seen) != 0 {
		t.Fatal("a request to a sandbox that never ran reached it")
	}
}

// Everything the edge answered before the wake is still answered at once: a
// hold, a hidden port, a resolve that fails, a sandbox being created, and a
// suspended sandbox whose wake bex-api refused.
func TestProxyAnswersAtOnceWhatIsNotWaking(t *testing.T) {
	port, seen := sandboxServer(t)
	for _, tc := range []struct {
		name   string
		target *sandboxhost.Target
		fail   error
		code   int
		body   string
		result requestResult
	}{
		{"held", &sandboxhost.Target{Workspace: "tea-a", Held: true}, nil, http.StatusServiceUnavailable, heldBody, resultHeld},
		{"hidden", nil, nil, http.StatusNotFound, "Not Found\n", resultNotExposed},
		{"resolve failure", running(), errors.New("bex-api restarting"), http.StatusServiceUnavailable, unavailableBody, resultUnavailable},
		{"creating", &sandboxhost.Target{Workspace: "tea-a", Status: "creating"}, nil, http.StatusServiceUnavailable, notRunningBody, resultNotRunning},
		{"refused wake", suspended(), nil, http.StatusServiceUnavailable, notRunningBody, resultNotRunning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeResolver{targets: map[int]sandboxhost.Target{}}
			if tc.target != nil {
				r.targets[port] = *tc.target
			}
			r.setFail(tc.fail)
			p, srv := wakeEdge(t, r, 10*time.Second)
			start := time.Now()
			if code, body := get(t, srv, host(port)); code != tc.code || body != tc.body {
				t.Fatalf("%d %q, want %d %q", code, body, tc.code, tc.body)
			}
			if waited := time.Since(start); waited > time.Second {
				t.Fatalf("answered after %v, want at once", waited)
			}
			if got := results(p, tc.result); got != 1 {
				t.Fatalf("%s = %v, want 1", tc.result, got)
			}
			if got := results(p, resultWakeTimeout); got != 0 {
				t.Fatalf("wake_timeout = %v, want 0", got)
			}
		})
	}
	if len(seen) != 0 {
		t.Fatal("a request that was not forwarded reached the sandbox")
	}
}

// A port hidden while its request is held answers the hide's 404 then, not at
// the bound.
func TestProxyHiddenDuringTheHoldIs404(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: resuming()}
	_, srv := wakeEdge(t, r, 10*time.Second)
	go func() {
		time.Sleep(100 * time.Millisecond)
		r.set(port, nil)
	}()
	start := time.Now()
	if code, _ := get(t, srv, host(port)); code != http.StatusNotFound {
		t.Fatalf("hidden during the hold = %d, want 404", code)
	}
	if waited := time.Since(start); waited > 2*time.Second {
		t.Fatalf("answered after %v, want soon after the hide", waited)
	}
}

// A visitor who hangs up is not answered, and leaves the replica's slot,
// whatever the edge waits for then: the first resolve, the wake, or the sandbox
// to run. No result is counted, since no one received one. Each case hangs up
// only once the request is known to wait there (w6/443).
func TestProxyVisitorWhoLeavesTheHoldIsNotAnswered(t *testing.T) {
	port, _ := sandboxServer(t)
	for _, tc := range []struct {
		name  string
		r     *fakeResolver
		waits func(r *fakeResolver) bool
	}{
		{"first resolve", &fakeResolver{stallResolve: t.Context().Done()}, func(r *fakeResolver) bool { return r.calls.Load() == 1 }},
		{"wake", &fakeResolver{stallWake: t.Context().Done()}, func(r *fakeResolver) bool { return r.wakes.Load() == 1 }},
		// The second resolve is the hold's own.
		{"hold", &fakeResolver{woken: resuming()}, func(r *fakeResolver) bool { return r.calls.Load() >= 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.r.targets = map[int]sandboxhost.Target{port: *suspended()}
			p, srv := wakeEdge(t, tc.r, time.Minute)
			ctx, hangUp := context.WithCancel(t.Context())
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/", nil)
			req.Host = host(port)
			left := make(chan error, 1)
			go func() {
				resp, err := srv.Client().Do(req)
				if err == nil {
					_ = resp.Body.Close()
				}
				left <- err
			}()
			eventually(t, "the request waits", func() bool { return tc.waits(tc.r) })
			hangUp()
			if err := <-left; !errors.Is(err, context.Canceled) {
				t.Fatalf("the visitor who left got err = %v, want no answer", err)
			}
			eventually(t, "the slot is free", func() bool { return p.inFlight.Load() == 0 })
			for _, result := range allResults {
				if got := results(p, result); got != 0 {
					t.Errorf("%s = %v, want no answer counted for a visitor who left", result, got)
				}
			}
		})
	}
}

// Held requests for one port share the resolve as every request does: twenty
// of them through a wake cost one resolve a CacheTTL, not one each.
func TestProxyHeldRequestsShareTheResolve(t *testing.T) {
	port := echoBody(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}, woken: resuming()}
	_, srv := wakeEdge(t, r, 5*time.Second)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if code, _ := get(t, srv, host(port)); code != http.StatusOK {
				t.Errorf("held request = %d, want 200", code)
			}
		})
	}
	time.Sleep(300 * time.Millisecond)
	r.set(port, running())
	wg.Wait()
	// 300 ms at a 50 ms TTL is about six resolves and a wake or two, however
	// many requests wait.
	if calls, wakes := r.calls.Load(), r.wakes.Load(); calls > 12 || wakes > 4 {
		t.Fatalf("20 held requests cost %d resolves and %d wakes, want them shared", calls, wakes)
	}
}
