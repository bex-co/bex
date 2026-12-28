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
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
	"github.com/bex-co/bex/lego/backend/internal/serve"
)

const testSandbox = "sbx-d4mvfo6vpot3h9ff1bbb"

// fakeResolver answers from a mutable table and counts its calls.
type fakeResolver struct {
	mu      sync.Mutex
	targets map[int]sandboxhost.Target // port -> answer; absent = not exposed
	fail    error
	calls   atomic.Int32
	// woken is what a wake turns a suspended port's answer into, as bex-api's
	// resume does; nil answers a wake as a resolve, as a bex-api that refuses
	// the resume or predates the wake does.
	woken *sandboxhost.Target
	wakes atomic.Int32
	// stallResolve and stallWake keep their verb from answering until they are
	// closed, as a slow bex-api does; nil answers at once.
	stallResolve, stallWake <-chan struct{}
}

func (f *fakeResolver) Resolve(_ context.Context, sandboxID string, port int) (sandboxhost.Target, error) {
	f.calls.Add(1)
	if f.stallResolve != nil {
		<-f.stallResolve
	}
	return f.answer(sandboxID, port)
}

func (f *fakeResolver) Wake(_ context.Context, sandboxID string, port int) (sandboxhost.Target, error) {
	f.wakes.Add(1)
	if f.stallWake != nil {
		<-f.stallWake
	}
	f.mu.Lock()
	if t, ok := f.targets[port]; ok && f.woken != nil && f.fail == nil && t.Status == sandboxhost.StatusSuspended {
		f.targets[port] = *f.woken
	}
	f.mu.Unlock()
	return f.answer(sandboxID, port)
}

func (f *fakeResolver) answer(sandboxID string, port int) (sandboxhost.Target, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return sandboxhost.Target{}, f.fail
	}
	t, ok := f.targets[port]
	if !ok || sandboxID != testSandbox {
		return sandboxhost.Target{}, ErrNotExposed
	}
	return t, nil
}

func (f *fakeResolver) set(port int, t *sandboxhost.Target) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t == nil {
		delete(f.targets, port)
		return
	}
	f.targets[port] = *t
}

func (f *fakeResolver) setFail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

// testNamespace is the workspace's sandbox namespace, the bytes' and open
// requests' label.
const testNamespace = "tea-a-sandbox"

func running() *sandboxhost.Target {
	return &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Status: "running", PodIP: "127.0.0.1"}
}

func suspended() *sandboxhost.Target {
	return &sandboxhost.Target{Workspace: "tea-a", Status: "suspended"}
}

// sandboxServer stands in for a process in the sandbox: it echoes HTTP and
// WebSocket, on 127.0.0.1, the "pod IP" every running target names.
func sandboxServer(t *testing.T) (port int, seen chan *http.Request) {
	t.Helper()
	seen = make(chan *http.Request, 16)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case seen <- r.Clone(context.Background()):
		default:
		}
		if websocket.IsWebSocketUpgrade(r) {
			c, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			for {
				kind, msg, err := c.ReadMessage()
				if err != nil {
					return
				}
				if err := c.WriteMessage(kind, append([]byte("echo:"), msg...)); err != nil {
					return
				}
			}
		}
		_, _ = io.WriteString(w, "hello from "+r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ = strconv.Atoi(p)
	return port, seen
}

func host(port int) string {
	label, _ := sandboxhost.Label(testSandbox, port)
	return label + ".onbex.co"
}

// edge serves p behind a listener and rewrites every request's Host, as
// Traefik delivers the public host to the edge.
func edge(t *testing.T, p *Proxy) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, srv *httptest.Server, h string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/ping", nil)
	req.Host = h
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// An exposed port of a running sandbox serves HTTP with the public host, the
// visitor's address and https as the forwarded scheme.
func TestProxyForwardsAnExposedPort(t *testing.T) {
	port, seen := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	srv := edge(t, &Proxy{Resolver: r, Metrics: NewMetrics()})
	code, body := get(t, srv, host(port))
	if code != http.StatusOK || body != "hello from /ping" {
		t.Fatalf("GET = %d %q", code, body)
	}
	in := <-seen
	if in.Host != host(port) {
		t.Errorf("sandbox saw Host %q, want the public host", in.Host)
	}
	if xff := in.Header.Get("X-Forwarded-For"); !strings.HasPrefix(xff, "203.0.113.9") {
		t.Errorf("sandbox saw X-Forwarded-For %q, want the visitor first", xff)
	}
	if proto := in.Header.Get("X-Forwarded-Proto"); proto != "https" {
		t.Errorf("sandbox saw X-Forwarded-Proto %q", proto)
	}
}

// Every host that serves nothing answers Render's own 404, as an unknown
// onrender.run sandbox host did on 2026-12-10 (w9/151), whatever the method,
// and a host that is not a sandbox port never reaches the resolver.
func TestProxyNotFound(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	srv := edge(t, &Proxy{Resolver: r})
	hosts := map[string]string{
		"a port that is not exposed": host(port + 1),
		"an unknown sandbox":         "sbx-d4mvfo6vpot3h9ff1ccc--" + strconv.Itoa(port) + ".onbex.co",
		"a host that is not a port":  "dashboard.onbex.co",
		"a port with a leading zero": "sbx-d4mvfo6vpot3h9ff1bbb--080.onbex.co",
	}
	for name, h := range hosts {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodHead} {
			req, _ := http.NewRequest(method, srv.URL+"/app.js", nil)
			req.Host = h
			req.Header.Set("Rndr-Id", testRndrID)
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			wantBody := "Not Found\n"
			if method == http.MethodHead {
				wantBody = ""
			}
			if resp.StatusCode != http.StatusNotFound || string(body) != wantBody {
				t.Errorf("%s %s (%s) = %d %q, want 404 %q", method, h, name, resp.StatusCode, body, wantBody)
			}
			for header, want := range map[string]string{
				"Content-Type":           "text/plain; charset=utf-8",
				"Content-Length":         "10",
				"X-Content-Type-Options": "nosniff",
				"X-Render-Routing":       "no-server",
				"Cache-Control":          "",
				"Cf-Cache-Status":        "DYNAMIC",
				"Rndr-Id":                "",
			} {
				if got := resp.Header.Get(header); got != want {
					t.Errorf("%s %s (%s) %s = %q, want %q", method, h, name, header, got, want)
				}
			}
		}
	}
	// Two hosts reach the resolver, once each: the cache answers the rest.
	if n := r.calls.Load(); n != 2 {
		t.Fatalf("resolver asked %d times, want 2 (a non-sandbox host never asks)", n)
	}
}

// testRndrID is a request id as Traefik's entrypoint sets one.
const testRndrID = "64b2fa58-6745-733c"

// Only the edge's 404 loses the request's Rndr-Id and gains a cf-cache-status
// (w9/163): a live port's answer (an app's own no-server 404 and a WebSocket's
// 101 included) and the edge's 502 and 503 name the request and add no status.
func TestProxyNamesTheRequestOnEveryOtherAnswer(t *testing.T) {
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Render-Routing", "no-server")
		if r.URL.Path == "/own-id" {
			w.Header().Set("Rndr-Id", "the-apps-own")
		}
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	t.Cleanup(app.Close)
	appPort := app.Listener.Addr().(*net.TCPAddr).Port
	wsPort, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{
		appPort: *running(), wsPort: *running(), 1: *suspended(),
		sandboxhost.ExecdPort: {Status: "running", NoListener: true},
	}}
	srv := edge(t, &Proxy{Resolver: r})
	check := func(name string, resp *http.Response, code int, ids ...string) {
		t.Helper()
		if got := resp.Header.Values("Rndr-Id"); resp.StatusCode != code || !slices.Equal(got, ids) || resp.Header.Get("Cf-Cache-Status") != "" {
			t.Errorf("%s = %d Rndr-Id %q Cf-Cache-Status %q, want %d %q and none",
				name, resp.StatusCode, got, resp.Header.Get("Cf-Cache-Status"), code, ids)
		}
	}
	for _, tc := range []struct {
		name, path string
		port, code int
		ids        []string
	}{
		{"an app's own 404", "/", appPort, http.StatusNotFound, []string{testRndrID}},
		// As before: the edge's id first, the app's after it.
		{"an app that sends a Rndr-Id", "/own-id", appPort, http.StatusNotFound, []string{testRndrID, "the-apps-own"}},
		{"a suspended sandbox", "/", 1, http.StatusServiceUnavailable, []string{testRndrID}},
		{"no listener", "/", sandboxhost.ExecdPort, http.StatusBadGateway, []string{testRndrID}},
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
		req.Host = host(tc.port)
		req.Header.Set("Rndr-Id", testRndrID)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		check(tc.name, resp, tc.code, tc.ids...)
	}
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"),
		http.Header{"Host": {host(wsPort)}, "Rndr-Id": {testRndrID}})
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	check("a WebSocket", resp, http.StatusSwitchingProtocols, testRndrID)
}

// A suspended sandbox whose wake bex-api refuses (billing, the group's limit,
// or a bex-api that predates the wake) answers 503 at once and never reaches
// the sandbox; once it runs again its ports serve with no new expose. A wake
// bex-api accepts holds the request instead (wake_test.go).
func TestProxySuspendedIs503UntilResume(t *testing.T) {
	port, seen := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *suspended()}}
	now := time.Unix(1_800_000_000, 0)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	srv := edge(t, &Proxy{Resolver: r, Now: clock, WakeHold: 10 * time.Second})
	start := time.Now()
	if code, body := get(t, srv, host(port)); code != http.StatusServiceUnavailable || body != notRunningBody {
		t.Fatalf("suspended = %d %q, want 503 %q", code, body, notRunningBody)
	}
	if waited := time.Since(start); waited > time.Second {
		t.Fatalf("a refused wake was answered after %v, want at once", waited)
	}
	if n := r.wakes.Load(); n != 1 {
		t.Fatalf("the request asked bex-api to wake the sandbox %d times, want once", n)
	}
	if len(seen) != 0 {
		t.Fatal("a request to a suspended sandbox reached it")
	}
	r.set(port, running())
	mu.Lock()
	now = now.Add(defaultCacheTTL)
	mu.Unlock()
	if code, _ := get(t, srv, host(port)); code != http.StatusOK {
		t.Fatalf("after resume = %d, want 200", code)
	}
}

// A resolve that fails is a 503 and is not remembered: the next request asks
// again.
func TestProxyResolveFailureIsUnavailableAndNotCached(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	srv := edge(t, &Proxy{Resolver: r})
	r.setFail(errors.New("connection refused"))
	if code, _ := get(t, srv, host(port)); code != http.StatusServiceUnavailable {
		t.Fatalf("failed resolve = %d, want 503", code)
	}
	r.setFail(nil)
	if code, _ := get(t, srv, host(port)); code != http.StatusOK {
		t.Fatalf("after recovery = %d, want 200", code)
	}
}

// An answer is remembered for the cache TTL, so a burst of requests asks once.
func TestProxyCachesAnswers(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	srv := edge(t, &Proxy{Resolver: r, CacheTTL: time.Hour})
	for range 5 {
		if code, _ := get(t, srv, host(port)); code != http.StatusOK {
			t.Fatalf("GET = %d", code)
		}
		_, _ = get(t, srv, host(port+1))
	}
	if n := r.calls.Load(); n != 2 {
		t.Fatalf("resolver asked %d times for 10 requests on 2 ports, want 2", n)
	}
}

// A connected client's local port stays reserved without a listener. Closing
// a temporary listener instead lets another server claim its port mid-test.
func nonListeningPort(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn.LocalAddr().(*net.TCPAddr).Port
}

// Nothing listening on an exposed port is the edge's own 502.
func TestProxyNoListenerIs502(t *testing.T) {
	r := &fakeResolver{targets: make(map[int]sandboxhost.Target)}
	srv := edge(t, &Proxy{Resolver: r})
	port := nonListeningPort(t, srv)
	r.set(port, running())
	code, body := get(t, srv, host(port))
	if code != http.StatusBadGateway || !strings.Contains(body, "0.0.0.0") {
		t.Fatalf("no listener = %d %q, want 502 naming the bind address", code, body)
	}
}

// 44772 is a port like any other at the edge (w22/m957): it asks bex-api and
// forwards where the answer points. For a pod that may still run execd there
// the answer is NoListener, which the edge answers as a port nothing listens
// on, without dialing the sandbox even if the answer also named an address.
func TestProxyServes44772AndNeverDialsANoListenerAnswer(t *testing.T) {
	port, seen := sandboxServer(t)
	noListener := sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Status: "running", NoListener: true}
	withAddress := noListener
	withAddress.PodIP = "127.0.0.1"
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: withAddress, sandboxhost.ExecdPort: noListener}}
	srv := edge(t, &Proxy{Resolver: r})
	for _, p := range []int{port, sandboxhost.ExecdPort} {
		if code, body := get(t, srv, host(p)); code != http.StatusBadGateway || body != noListenerBody {
			t.Fatalf("port %d with no listener = %d %q, want 502 %q", p, code, body, noListenerBody)
		}
	}
	if len(seen) != 0 {
		t.Fatal("a no-listener answer reached the sandbox")
	}
	if n := r.calls.Load(); n != 2 {
		t.Fatalf("resolver asked %d times, want 2: the edge asks about 44772 like any port", n)
	}

	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(sandboxhost.ExecdPort)))
	if err != nil {
		t.Skipf("44772 is taken on this host, so the forward is not checked: %v", err)
	}
	user := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "the user's server on 44772")
	}), ReadHeaderTimeout: time.Second}
	go func() { _ = user.Serve(l) }()
	t.Cleanup(func() { _ = user.Close() })
	r2 := &fakeResolver{targets: map[int]sandboxhost.Target{sandboxhost.ExecdPort: *running()}}
	if code, body := get(t, edge(t, &Proxy{Resolver: r2}), host(sandboxhost.ExecdPort)); code != http.StatusOK || body != "the user's server on 44772" {
		t.Fatalf("44772 of a pod without execd = %d %q, want the user's server", code, body)
	}
}

func dialWS(t *testing.T, srv *httptest.Server, h string) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	c, resp, err := d.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", http.Header{"Host": {h}})
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		t.Fatalf("dial %s: %v (status %d)", h, err, code)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func echo(t *testing.T, c *websocket.Conn, msg string) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := c.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatal(err)
	}
	_, got, err := c.ReadMessage()
	if err != nil || string(got) != "echo:"+msg {
		t.Fatalf("echo = %q, %v", got, err)
	}
}

// closedWithin reports whether c's read ends within d.
func closedWithin(c *websocket.Conn, d time.Duration) bool {
	_ = c.SetReadDeadline(time.Now().Add(d))
	_, _, err := c.ReadMessage()
	var ne net.Error
	return err != nil && !(errors.As(err, &ne) && ne.Timeout())
}

// A WebSocket round-trips through the edge, and hiding its port closes it
// within the watch interval, inside the 5 s ADR104 allows.
func TestProxyWebSocketAndHideClosesIt(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	p := &Proxy{Resolver: r, WatchInterval: 200 * time.Millisecond, Metrics: NewMetrics()}
	srv := edge(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)

	c := dialWS(t, srv, host(port))
	echo(t, c, "one")
	// A recheck that still serves leaves the socket open.
	time.Sleep(500 * time.Millisecond)
	echo(t, c, "two")

	r.set(port, nil)
	start := time.Now()
	if !closedWithin(c, 5*time.Second) {
		t.Fatal("hiding the port left its WebSocket open past 5 s")
	}
	t.Logf("hide closed the WebSocket in %v", time.Since(start).Round(time.Millisecond))
	if code, _ := get(t, srv, host(port)); code != http.StatusNotFound {
		t.Fatalf("after hide = %d, want 404", code)
	}
}

// A visitor who closes a WebSocket frees its hold at once, and every request
// is counted under one result: a 502 is not also a forward.
func TestProxyReleasesClosedSocketsAndCountsOnce(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	m := NewMetrics()
	srv := edge(t, &Proxy{Resolver: r, Metrics: m})
	silent := nonListeningPort(t, srv)
	r.set(silent, running())

	c := dialWS(t, srv, host(port))
	echo(t, c, "up")
	if open := testutil.ToFloat64(m.open.WithLabelValues(testNamespace)); open != 1 {
		t.Fatalf("open = %v with one socket up", open)
	}
	_ = c.Close()
	eventually(t, "the WebSocket the visitor closed is released", func() bool {
		return testutil.ToFloat64(m.open.WithLabelValues(testNamespace)) == 0
	})

	if code, _ := get(t, srv, host(silent)); code != http.StatusBadGateway {
		t.Fatalf("silent port = %d", code)
	}
	forwarded := testutil.ToFloat64(m.requests.WithLabelValues(string(resultForwarded)))
	noListener := testutil.ToFloat64(m.requests.WithLabelValues(string(resultNoListener)))
	if forwarded != 1 || noListener != 1 {
		t.Fatalf("forwarded = %v, no_listener = %v; want 1 and 1", forwarded, noListener)
	}
}

// A suspend ends a port's open connections the same way, and a resolve that
// fails ends none.
func TestRecheckEndsOnSuspendButNotOnFailure(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()},
		woken: &sandboxhost.Target{Workspace: "tea-a", Status: sandboxhost.StatusResuming}}
	p := &Proxy{Resolver: r}
	srv := edge(t, p)
	c := dialWS(t, srv, host(port))
	echo(t, c, "up")

	r.setFail(errors.New("bex-api restarting"))
	p.recheck(context.Background())
	echo(t, c, "still up")

	r.setFail(nil)
	r.set(port, suspended())
	p.recheck(context.Background())
	if !closedWithin(c, 5*time.Second) {
		t.Fatal("suspending the sandbox left its WebSocket open")
	}
	// The watch asks without the wake: a sandbox that suspends under an open
	// WebSocket is not woken by the re-ask that ends it.
	if n := r.wakes.Load(); n != 0 {
		t.Fatalf("the watch asked bex-api to wake the sandbox %d times", n)
	}
}

// A sandbox that moved to a new pod ends the connections on the old one.
func TestRecheckEndsConnectionsOnAnOldPod(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	p := &Proxy{Resolver: r}
	srv := edge(t, p)
	c := dialWS(t, srv, host(port))
	echo(t, c, "up")
	moved := running()
	moved.PodIP = "127.0.0.2"
	r.set(port, moved)
	p.recheck(context.Background())
	if !closedWithin(c, 5*time.Second) {
		t.Fatal("a connection to the old pod stayed open")
	}
}

// The resolver client maps the verb's answers.
func TestAPIResolver(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case sandboxhost.ResolvePath(testSandbox, 8080):
			if r.URL.Query().Get(sandboxhost.WakeParam) == "1" {
				_, _ = io.WriteString(w, `{"workspace":"tea-a","status":"resuming"}`)
				return
			}
			_, _ = io.WriteString(w, `{"workspace":"tea-a","status":"running","podIP":"10.0.0.7"}`)
		case sandboxhost.ResolvePath(testSandbox, 8081):
			http.Error(w, "resolve failed", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	res := &APIResolver{BaseURL: api.URL + "/", HTTP: api.Client()}
	got, err := res.Resolve(context.Background(), testSandbox, 8080)
	if err != nil || !got.Serves() || got.PodIP != "10.0.0.7" {
		t.Fatalf("8080 = %+v, %v", got, err)
	}
	if _, err := res.Resolve(context.Background(), testSandbox, 9000); !errors.Is(err, ErrNotExposed) {
		t.Fatalf("404 = %v, want ErrNotExposed", err)
	}
	if _, err := res.Resolve(context.Background(), testSandbox, 8081); err == nil || errors.Is(err, ErrNotExposed) {
		t.Fatalf("503 = %v, want a failure that is not ErrNotExposed", err)
	}
	// Wake asks the same verb with the wake, and maps the same answers.
	if got, err := res.Wake(context.Background(), testSandbox, 8080); err != nil || got.Status != sandboxhost.StatusResuming || got.Serves() {
		t.Fatalf("wake 8080 = %+v, %v; want resuming", got, err)
	}
	if _, err := res.Wake(context.Background(), testSandbox, 9000); !errors.Is(err, ErrNotExposed) {
		t.Fatalf("wake 404 = %v, want ErrNotExposed", err)
	}
	if _, err := res.Wake(context.Background(), testSandbox, 8081); err == nil || errors.Is(err, ErrNotExposed) {
		t.Fatalf("wake 503 = %v, want a failure that is not ErrNotExposed", err)
	}
}

// The internal listener answers its probe and its metrics.
func TestInternalHandler(t *testing.T) {
	ready := &serve.Readiness{}
	h := InternalHandler(NewMetrics(), ready)
	code := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		got, body := code(path)
		if got != http.StatusOK {
			t.Fatalf("%s = %d", path, got)
		}
		if path == "/metrics" && !strings.Contains(body, `bex_sandbox_ports_requests_total{result="not_exposed"} 0`) {
			t.Fatalf("metrics lack the pre-created series:\n%s", body)
		}
	}
	// A draining edge leaves Traefik's endpoints but is not restarted.
	ready.StartDraining()
	if got, _ := code("/readyz"); got != http.StatusServiceUnavailable {
		t.Fatalf("draining /readyz = %d", got)
	}
	if got, _ := code("/healthz"); got != http.StatusOK {
		t.Fatalf("draining /healthz = %d", got)
	}
}
