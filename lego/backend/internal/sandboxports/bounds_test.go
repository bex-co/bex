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
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
)

// The bounds ADR104 D11 asks of a public sandbox URL (w22/m938): bytes by
// workspace, a platform ceiling on open requests, and an operator's hold.

// boundsServer stands in for a sandbox process: /bytes/<n> answers n bytes,
// /upload reads the body and answers its length, /slow holds the request
// until release is closed, and anything else is the WebSocket echo.
func boundsServer(t *testing.T) (port int, release chan struct{}, arrived chan struct{}) {
	t.Helper()
	release, arrived = make(chan struct{}), make(chan struct{}, 64)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/bytes/"):
			n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/bytes/"))
			_, _ = w.Write(make([]byte, n))
		case r.URL.Path == "/upload":
			n, _ := io.Copy(io.Discard, r.Body)
			_, _ = io.WriteString(w, strconv.FormatInt(n, 10))
		case r.URL.Path == "/slow":
			arrived <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
			}
		default:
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
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ = strconv.Atoi(p)
	return port, release, arrived
}

func do(t *testing.T, srv *httptest.Server, method, h, path string, body io.Reader) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, body)
	req.Host = h
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func bytesOf(m *Metrics, namespace, direction string) float64 {
	return testutil.ToFloat64(m.bytes.WithLabelValues(namespace, direction))
}

// bytesReach waits for a counter to reach want and returns it. The edge counts
// bytes after writing them, so a visitor can hold them before the count moves.
func bytesReach(m *Metrics, namespace, direction string, want float64) float64 {
	deadline := time.Now().Add(5 * time.Second)
	for bytesOf(m, namespace, direction) < want && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	return bytesOf(m, namespace, direction)
}

// A response's body is counted out and a request's body in, under the
// workspace's sandbox namespace, and a WebSocket's frames are counted both
// ways; another workspace's series does not move. The egress meter cannot see
// any of this (the edge is a pod), so SandboxWorkspaceEgressHigh reads it.
func TestProxyMetersBytesByWorkspace(t *testing.T) {
	port, _, _ := boundsServer(t)
	other := *running()
	other.Namespace = "tea-b-sandbox"
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running(), port + 1: other}}
	m := NewMetrics()
	srv := edge(t, &Proxy{Resolver: r, Metrics: m})

	const size = 5 << 20
	resp := do(t, srv, http.MethodGet, host(port), "/bytes/"+strconv.Itoa(size), nil)
	if n, _ := io.Copy(io.Discard, resp.Body); n != size {
		t.Fatalf("read %d bytes, want %d", n, size)
	}
	if out := bytesReach(m, testNamespace, directionOut, size); out != size {
		t.Fatalf("out = %v after a %d-byte response, want exactly the body", out, size)
	}
	resp = do(t, srv, http.MethodPost, host(port), "/upload", strings.NewReader(strings.Repeat("x", 1000)))
	if body, _ := io.ReadAll(resp.Body); string(body) != "1000" {
		t.Fatalf("upload answered %q", body)
	}
	if in := bytesReach(m, testNamespace, directionIn, 1000); in != 1000 {
		t.Fatalf("in = %v after a 1000-byte upload", in)
	}

	before := bytesReach(m, testNamespace, directionOut, size+4) // the upload's "1000"
	beforeIn := bytesOf(m, testNamespace, directionIn)
	c := dialWS(t, srv, host(port))
	echo(t, c, strings.Repeat("w", 4096))
	if out := bytesReach(m, testNamespace, directionOut, before+4096+5) - before; out < 4096+5 {
		t.Fatalf("a WebSocket echo of 4 KiB counted %v bytes out", out)
	}
	if in := bytesReach(m, testNamespace, directionIn, beforeIn+4096) - beforeIn; in < 4096 {
		t.Fatalf("a WebSocket frame of 4 KiB counted %v bytes in", in)
	}
	if bytesOf(m, "tea-b-sandbox", directionOut) != 0 || bytesOf(m, "tea-b-sandbox", directionIn) != 0 {
		t.Fatal("another workspace's series moved")
	}
}

// Past the replica's ceiling a request is answered 503 with Retry-After and
// counted over_capacity, never reaching the resolver or a sandbox; what is
// open keeps serving, another sandbox's WebSocket included, and a slot freed
// serves again. One sandbox may take every slot: there is no per-workspace
// share, as Render documents no cap on a sandbox URL.
func TestProxyCeilingRefusesPastItAndKeepsWhatIsOpen(t *testing.T) {
	slowPort, release, arrived := boundsServer(t)
	wsPort, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{slowPort: *running(), wsPort: *running()}}
	m := NewMetrics()
	srv := edge(t, &Proxy{Resolver: r, Metrics: m, MaxOpen: 3})
	c := dialWS(t, srv, host(wsPort)) // another sandbox's socket: one slot
	echo(t, c, "before")
	if limit := testutil.ToFloat64(m.limit); limit != 3 {
		t.Fatalf("open_requests_limit = %v, want 3", limit)
	}
	done := make(chan int, 2)
	for range 2 { // one sandbox takes the other two
		go func() {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/slow", nil)
			req.Host = host(slowPort)
			resp, err := srv.Client().Do(req)
			if err != nil {
				done <- 0
				return
			}
			_ = resp.Body.Close()
			done <- resp.StatusCode
		}()
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("a slow request never reached the sandbox")
		}
	}

	calls := r.calls.Load()
	resp := do(t, srv, http.MethodGet, host(wsPort), "/ping", nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != strconv.Itoa(overCapacityRetryAfter) ||
		string(body) != overCapacityBody || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("past the ceiling = %d Retry-After %q %q, want 503 with Retry-After", resp.StatusCode, resp.Header.Get("Retry-After"), body)
	}
	if r.calls.Load() != calls {
		t.Fatal("a refused request asked the resolver")
	}
	if n := testutil.ToFloat64(m.requests.WithLabelValues(string(resultOverCapacity))); n != 1 {
		t.Fatalf("over_capacity = %v, want 1", n)
	}
	echo(t, c, "during") // the open socket of the other sandbox keeps serving

	release <- struct{}{} // one slow request ends: its slot serves again
	if code := <-done; code != http.StatusOK {
		t.Fatalf("a slow request ended with %d", code)
	}
	if code, _ := get(t, srv, host(wsPort)); code != http.StatusOK {
		t.Fatalf("after a slot freed = %d, want 200", code)
	}
	release <- struct{}{} // the edge's Close waits for the other
	<-done
}

// An operator's hold answers 503 with its own sentence, ends what is open on
// the held port within the watch interval, and clearing it serves again.
func TestProxyHoldEndsOpenRequestsAndRefuses(t *testing.T) {
	port, _ := sandboxServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	m := NewMetrics()
	p := &Proxy{Resolver: r, WatchInterval: 200 * time.Millisecond, CacheTTL: 100 * time.Millisecond, Metrics: m}
	srv := edge(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	c := dialWS(t, srv, host(port))
	echo(t, c, "up")

	held := sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Held: true}
	r.set(port, &held)
	if !closedWithin(c, 5*time.Second) {
		t.Fatal("a hold left the port's WebSocket open")
	}
	resp := do(t, srv, http.MethodGet, host(port), "/", nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable || string(body) != heldBody || resp.Header.Get("Retry-After") != "" {
		t.Fatalf("held = %d %q (Retry-After %q), want 503 with the hold's sentence and no Retry-After", resp.StatusCode, body, resp.Header.Get("Retry-After"))
	}
	if n := testutil.ToFloat64(m.requests.WithLabelValues(string(resultHeld))); n != 1 {
		t.Fatalf("held = %v, want 1", n)
	}
	// A held target never forwards, even one that names a pod.
	held.PodIP = "127.0.0.1"
	r.set(port, &held)
	time.Sleep(150 * time.Millisecond)
	if code, b := get(t, srv, host(port)); code != http.StatusServiceUnavailable || b != heldBody {
		t.Fatalf("held with a pod = %d %q", code, b)
	}

	r.set(port, running())
	time.Sleep(150 * time.Millisecond)
	if code, _ := get(t, srv, host(port)); code != http.StatusOK {
		t.Fatalf("after the hold cleared = %d, want 200", code)
	}
}

// endlessServer stands in for a sandbox process that never stops sending, as a
// response body or, after an upgrade, on the WebSocket.
func endlessServer(t *testing.T) (port int) {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		send := func(b []byte) error { _, err := w.Write(b); return err }
		if websocket.IsWebSocketUpgrade(r) {
			c, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = c.Close() }()
			send = func(b []byte) error { return c.WriteMessage(websocket.BinaryMessage, b) }
		}
		for chunk := make([]byte, 64<<10); send(chunk) == nil; {
		}
	}))
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().(*net.TCPAddr).Port
}

// outStalls waits until the edge has served something and can write no more:
// every buffer between it and the visitors is full.
func outStalls(t *testing.T, m *Metrics) {
	t.Helper()
	eventually(t, "the visitors' buffers to fill", func() bool {
		before := bytesOf(m, testNamespace, directionOut)
		time.Sleep(300 * time.Millisecond)
		return before > 0 && bytesOf(m, testNamespace, directionOut) == before
	})
}

// A request the edge ends gives its slot back within 5 s whether or not its
// visitor is reading, a stream and a WebSocket alike.
func TestProxyEndedRequestFreesItsSlotWhateverTheVisitorReads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target *sandboxhost.Target // nil: hidden
	}{
		{"hold", &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Held: true}},
		{"hide", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port := endlessServer(t)
			r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
			m := NewMetrics()
			p := &Proxy{Resolver: r, WatchInterval: 200 * time.Millisecond, CacheTTL: 100 * time.Millisecond, Metrics: m}
			srv := edge(t, p)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go p.Run(ctx)

			const each = 2
			for range each { // none of them reads past the answer's header
				do(t, srv, http.MethodGet, host(port), "/", nil)
				dialWS(t, srv, host(port))
			}
			outStalls(t, m)
			if n := p.inFlight.Load(); n != 2*each {
				t.Fatalf("%d slots taken before the port ends, want %d", n, 2*each)
			}

			r.set(port, tc.target)
			start := time.Now()
			eventually(t, "every slot to come back", func() bool { return p.inFlight.Load() == 0 })
			if took := time.Since(start); took > 5*time.Second {
				t.Fatalf("the slots came back %v after the port ended, want within 5 s", took)
			}
		})
	}
}

// A visitor that pauses for longer than an ended request may write gets the
// whole response of a request that has not ended.
func TestProxyServesASlowVisitorToTheEnd(t *testing.T) {
	port, _, _ := boundsServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	m := NewMetrics()
	srv := edge(t, &Proxy{Resolver: r, Metrics: m})
	const size = 32 << 20 // more than the buffers on the way hold
	resp := do(t, srv, http.MethodGet, host(port), "/bytes/"+strconv.Itoa(size), nil)
	outStalls(t, m)
	if out := bytesOf(m, testNamespace, directionOut); out >= size {
		t.Fatalf("all %v bytes were served before the visitor read any", out)
	}
	time.Sleep(endedWriteGrace + 200*time.Millisecond)
	if n, err := io.Copy(io.Discard, resp.Body); n != size || err != nil {
		t.Fatalf("a slow visitor read %d of %d bytes: %v", n, size, err)
	}
}

// The write bound of an ended request ends with it: a visitor that finishes its
// upload after the bound has passed still reads the hold's 503, and the same
// connection serves its next request once the hold clears.
func TestProxyEndedRequestLeavesItsConnectionServing(t *testing.T) {
	port, _, _ := boundsServer(t)
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	p := &Proxy{Resolver: r, WatchInterval: 100 * time.Millisecond, CacheTTL: 50 * time.Millisecond, Metrics: NewMetrics()}
	srv := edge(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)

	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	answers := bufio.NewReader(conn)
	answer := func() (int, string) {
		t.Helper()
		resp, err := http.ReadResponse(answers, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}

	_, _ = io.WriteString(conn, "POST /upload HTTP/1.1\r\nHost: "+host(port)+"\r\nContent-Length: 6\r\n\r\nabc")
	time.Sleep(200 * time.Millisecond)
	r.set(port, &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Held: true})
	time.Sleep(endedWriteGrace + 500*time.Millisecond)
	_, _ = io.WriteString(conn, "def")
	if code, body := answer(); code != http.StatusServiceUnavailable || body != heldBody {
		t.Fatalf("the ended upload = %d %q, want 503 with the hold's sentence", code, body)
	}

	r.set(port, running())
	time.Sleep(endedWriteGrace + 200*time.Millisecond)
	_, _ = io.WriteString(conn, "GET /bytes/3 HTTP/1.1\r\nHost: "+host(port)+"\r\n\r\n")
	if code, body := answer(); code != http.StatusOK || len(body) != 3 {
		t.Fatalf("the connection's next request = %d %q, want 200 and 3 bytes", code, body)
	}
}

// A request still waiting on the sandbox when the edge ends it is told what a
// new request would get, not an empty 200 (found on dev-10 in the hold drill,
// w22/m938): the hold's 503, the hide's 404, the suspend's 503.
func TestProxyEndedRequestGetsTheNewAnswer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target *sandboxhost.Target // nil: hidden
		code   int
		body   string
	}{
		{"hold", &sandboxhost.Target{Workspace: "tea-a", Namespace: testNamespace, Held: true}, http.StatusServiceUnavailable, heldBody},
		{"hide", nil, http.StatusNotFound, "Not Found\n"},
		{"suspend", suspended(), http.StatusServiceUnavailable, notRunningBody},
	} {
		t.Run(tc.name, func(t *testing.T) {
			port, _, arrived := boundsServer(t)
			r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
			p := &Proxy{Resolver: r, WatchInterval: 100 * time.Millisecond, CacheTTL: 50 * time.Millisecond, Metrics: NewMetrics()}
			srv := edge(t, p)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go p.Run(ctx)

			type result struct {
				code int
				body string
				err  error
			}
			done := make(chan result, 1)
			go func() {
				req, _ := http.NewRequest(http.MethodGet, srv.URL+"/slow", nil)
				req.Host = host(port)
				resp, err := srv.Client().Do(req)
				if err != nil {
					done <- result{err: err}
					return
				}
				defer func() { _ = resp.Body.Close() }()
				b, err := io.ReadAll(resp.Body)
				done <- result{resp.StatusCode, string(b), err}
			}()
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("the request never reached the sandbox")
			}
			r.set(port, tc.target)
			select {
			case got := <-done:
				if got.err != nil || got.code != tc.code || got.body != tc.body {
					t.Fatalf("ended request = %d %q (%v), want %d %q", got.code, got.body, got.err, tc.code, tc.body)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the edge did not end the request")
			}
		})
	}
}

// A sandbox that answers 101 to a request that asked for no upgrade, or with
// a protocol the visitor did not ask for, gets a 502 and no tunnel: nothing it
// sends after can reach the edge's connection to Traefik as a second request
// (the adversarial review's smuggling attempt, ADR104 § Security review).
func TestProxyRefusesAnUpgradeTheVisitorDidNotAskFor(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				buf := make([]byte, 4096)
				n, _ := conn.Read(buf)
				answer := "HTTP/1.1 101 Switching Protocols\r\n\r\n"
				if strings.Contains(string(buf[:n]), "Upgrade: websocket") {
					answer = "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: h2c\r\n\r\n"
				}
				_, _ = io.WriteString(conn, answer+"GET /smuggled HTTP/1.1\r\nHost: sbx-d4mvfo6vpot3h9ff1ccc--80.onbex.co\r\n\r\n")
				_, _ = conn.Read(buf)
			}()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	r := &fakeResolver{targets: map[int]sandboxhost.Target{port: *running()}}
	srv := edge(t, &Proxy{Resolver: r})
	if code, _ := get(t, srv, host(port)); code != http.StatusBadGateway {
		t.Fatalf("an unasked 101 = %d, want 502", code)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/ws", nil)
	req.Host = host(port)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("a 101 to another protocol = %d, want 502", resp.StatusCode)
	}
}
