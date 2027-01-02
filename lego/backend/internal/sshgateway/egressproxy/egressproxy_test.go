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

package egressproxy_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/egressproxy"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

const (
	namespace = "tea-aaaaaaaaaaaaaaaaaaaa-sandbox"
	sessionID = "ags-one"
)

// --- fakes ---------------------------------------------------------------

type fakePods struct {
	pod sshgateway.SessionPod
	err error
}

func (f fakePods) ResolveSessionPod(context.Context, string, string) (sshgateway.SessionPod, error) {
	return f.pod, f.err
}

func sandboxPod(session string) sshgateway.SessionPod {
	return sshgateway.SessionPod{Name: "sbx-1-0", UID: "uid-1", Labels: map[string]string{
		agentsession.LabelWorkspace: "tea-aaaaaaaaaaaaaaaaaaaa",
		agentsession.LabelRegime:    agentsession.RegimeSandbox,
		agentsession.LabelSession:   session,
	}}
}

type fakeGranter struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (g *fakeGranter) Grant(_ context.Context, req agentsession.ModelMintRequest) (agentsession.EgressGrantResponse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	if g.err != nil {
		return agentsession.EgressGrantResponse{}, g.err
	}
	return agentsession.EgressGrantResponse{Allowed: true, SessionID: req.SessionID}, nil
}

type fakeResolver map[string][]string

func (r fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	raw, ok := r[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	out := make([]netip.Addr, 0, len(raw))
	for _, value := range raw {
		out = append(out, netip.MustParseAddr(value))
	}
	return out, nil
}

// nodeExternalIP is a cluster node's public address: public by every range,
// refused only because a node holds it.
const nodeExternalIP = "95.217.0.10"

var testNodes = gatewaytest.StaticNodes{
	netip.MustParsePrefix(nodeExternalIP + "/32"),
	netip.MustParsePrefix("2a01:4f8:c0c:1::1/128"),
}

var resolver = fakeResolver{
	"node.example.com.":                  {nodeExternalIP},
	"node6.example.com.":                 {"2a01:4f8:c0c:1::1"},
	"mixed-node.example.com.":            {"93.184.215.17", nodeExternalIP},
	"example.com.":                       {"93.184.215.14"},
	"plain.example.com.":                 {"93.184.215.15"},
	"mirror.example.net.":                {"160.79.104.10"}, // shares a provider address
	"internal.example.com.":              {"10.1.2.3"},
	"rebind.example.com.":                {"93.184.215.16", "169.254.169.254"},
	"api.anthropic.com.":                 {"160.79.104.10"},
	"api.openai.com.":                    {"162.159.140.245"},
	"generativelanguage.googleapis.com.": {"142.250.74.106"},
	"openrouter.ai.":                     {"104.18.2.115", "2606:4700::6812:273"},
}

type auditRecorder struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (a *auditRecorder) Record(_ context.Context, event core.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
	return nil
}

// harness wires a Broker whose every dial lands on one local upstream, and
// records the address the proxy asked to dial.
type harness struct {
	broker  *egressproxy.Broker
	proxy   *httptest.Server
	granter *fakeGranter
	audit   *auditRecorder

	mu     sync.Mutex
	dialed []string
}

func newHarness(t *testing.T, upstream string, configure func(*egressproxy.Broker)) *harness {
	t.Helper()
	h := &harness{granter: &fakeGranter{}, audit: &auditRecorder{}}
	h.broker = &egressproxy.Broker{
		Pods:     fakePods{pod: sandboxPod(sessionID)},
		API:      h.granter,
		Nodes:    testNodes,
		Audit:    h.audit,
		Metrics:  sshgateway.NewMetrics(prometheus.NewRegistry()),
		Resolver: resolver,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			h.mu.Lock()
			h.dialed = append(h.dialed, address)
			h.mu.Unlock()
			var dialer net.Dialer
			return dialer.DialContext(ctx, network, upstream)
		},
	}
	if configure != nil {
		configure(h.broker)
	}
	h.proxy = httptest.NewServer(h.broker.Handler())
	t.Cleanup(h.proxy.Close)
	return h
}

func (h *harness) dials() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.dialed...)
}

func proxyAuth() string {
	encode := func(v string) string { return base64.RawURLEncoding.EncodeToString([]byte(v)) }
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(encode(namespace)+":"+encode(sessionID)))
}

// connect sends a raw CONNECT and returns the status and the open connection.
func (h *harness) connect(t *testing.T, target, auth string) (int, net.Conn, *bufio.Reader) {
	t.Helper()
	return h.connectWith(t, target, "Proxy-Authorization", auth)
}

// connectWith is connect with the claim in the named header.
func (h *harness) connectWith(t *testing.T, target, header, auth string) (int, net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", h.proxy.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	request := "CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n"
	if auth != "" {
		request += header + ": " + auth + "\r\n"
	}
	if _, err := io.WriteString(conn, request+"\r\n"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("CONNECT %s: %v", target, err)
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
	}
	return response.StatusCode, conn, reader
}

func tlsUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "hello %s", r.Host)
	}))
	t.Cleanup(server.Close)
	return server
}

// proxiedClient is an ordinary HTTP client configured like a sandbox tool
// reading HTTPS_PROXY (userinfo = the session claim).
func proxiedClient(t *testing.T, h *harness, upstream *httptest.Server) *http.Client {
	t.Helper()
	proxyURL, err := url.Parse(h.proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	built, err := agentsession.EgressProxyURL(proxyURL.String(), namespace, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	withClaim, _ := url.Parse(built)
	transport := &http.Transport{Proxy: http.ProxyURL(withClaim)}
	if upstream != nil {
		transport.TLSClientConfig = upstream.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	}
	return &http.Client{Transport: transport, Timeout: 10 * time.Second}
}

// --- tests -----------------------------------------------------------------

func TestConnectToAnAllowedHostTunnelsToTheResolvedAddress(t *testing.T) {
	upstream := tlsUpstream(t)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	response, err := proxiedClient(t, h, upstream).Get("https://example.com/")
	if err != nil {
		t.Fatalf("GET through proxy: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "hello example.com" {
		t.Fatalf("response = %d %q", response.StatusCode, body)
	}
	if got := h.dials(); len(got) != 1 || got[0] != "93.184.215.14:443" {
		t.Fatalf("dialed %v, want the once-resolved address 93.184.215.14:443", got)
	}
	h.broker.FlushAudit()
	if len(h.audit.events) != 1 || h.audit.events[0].Verb != agentsession.AuditVerbEgressUsage ||
		!strings.HasPrefix(h.audit.events[0].TargetName, "connections=1 bytes=") || strings.Contains(h.audit.events[0].TargetName, "example.com") {
		t.Fatalf("usage audit = %+v, want one content-free connection count", h.audit.events)
	}
}

func TestPlainHTTPIsForwardedWithTheURLHostAndNoProxyClaim(t *testing.T) {
	var seen *http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Clone(context.Background())
		_, _ = io.WriteString(w, "plain ok")
	}))
	t.Cleanup(upstream.Close)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	response, err := proxiedClient(t, h, nil).Get("http://plain.example.com/path?q=1")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "plain ok" {
		t.Fatalf("response = %d %q", response.StatusCode, body)
	}
	if seen.Host != "plain.example.com" || seen.URL.RequestURI() != "/path?q=1" || seen.Header.Get("Proxy-Authorization") != "" {
		t.Fatalf("upstream saw host=%q uri=%q proxy-auth=%q", seen.Host, seen.URL.RequestURI(), seen.Header.Get("Proxy-Authorization"))
	}
	if got := h.dials(); len(got) != 1 || got[0] != "93.184.215.15:80" {
		t.Fatalf("dialed %v", got)
	}
}

// w8-routine/442's definition of done: `curl http://<host>/delay/75` through
// HTTP_PROXY gets its 200 at 75 s, not the proxy's 502 at 60 s. As through a
// CONNECT tunnel and over direct egress, nothing but the sandbox's leaving
// bounds the wait, so a response that starts after more than an hour still
// arrives (w8-routine/445; it was the proxy's 502 at 1 h). The bubble's clock
// makes the hour instant.
func TestPlainHTTPWaitsForResponseHeadersAsLongAsTheSandboxStays(t *testing.T) {
	b := bubbleBroker(t, answerAfterDelay)
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range []struct {
			path string
			took time.Duration
		}{
			{"/delay/75", 75 * time.Second},
			{"/delay/3660", time.Hour + time.Minute},
		} {
			start := time.Now()
			recorder := httptest.NewRecorder()
			b.Handler().ServeHTTP(recorder, proxyRequest("http://plain.example.com"+tc.path))
			if took := time.Since(start); recorder.Code != http.StatusOK || recorder.Body.String() != "late" || took != tc.took {
				t.Errorf("%s answered %d %q after %s, want 200 \"late\" after %s", tc.path, recorder.Code, recorder.Body, took, tc.took)
			}
		}
	})
}

// bubbleBroker is a Broker to run in a synctest bubble: each dial gets one end
// of an in-memory pipe and serve the other. Its usage-audit flusher starts
// with its first admitted request and never stops, so it starts here, outside
// the bubble, which ends only when its own goroutines have: port 8080 is
// refused before any dial.
func bubbleBroker(t *testing.T, serve func(net.Conn)) *egressproxy.Broker {
	h := newHarness(t, "", func(b *egressproxy.Broker) {
		b.Dial = func(context.Context, string, string) (net.Conn, error) {
			proxySide, upstreamSide := net.Pipe()
			go serve(upstreamSide)
			return proxySide, nil
		}
	})
	h.broker.Handler().ServeHTTP(httptest.NewRecorder(), proxyRequest("http://plain.example.com:8080/"))
	return h.broker
}

// A plain-HTTP request whose sandbox goes away while the upstream is still
// silent ends, and the upstream sees the hang-up: net/http cancels the
// request of a client that closed its connection.
func TestPlainHTTPRequestEndsWhenTheSandboxHangsUp(t *testing.T) {
	received := make(chan struct{}, 1)
	hungUp := make(chan struct{}, 1)
	testDone := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- struct{}{}
		select {
		case <-r.Context().Done():
			hungUp <- struct{}{}
		case <-testDone:
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(testDone) }) // runs before the upstream closes
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	conn := h.dialProxy(t)
	if _, err := io.WriteString(conn, "GET http://plain.example.com/silent HTTP/1.1\r\nHost: plain.example.com\r\nProxy-Authorization: "+proxyAuth()+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the upstream")
	}
	_ = conn.Close()
	select {
	case <-hungUp:
	case <-time.After(2 * time.Second):
		t.Fatal("the upstream was still waited on 2s after the sandbox hung up")
	}
}

// proxyRequest is an absolute-form plain-HTTP proxy request carrying the
// session claim.
func proxyRequest(target string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Proxy-Authorization", proxyAuth())
	return request
}

// answerAfterDelay serves one request on conn like httpbin's /delay/<n>: it
// answers 200 "late" after n seconds, or gives up when the proxy hangs up.
func answerAfterDelay(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	request, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	seconds, _ := strconv.Atoi(strings.TrimPrefix(request.URL.Path, "/delay/"))
	hungUp := make(chan struct{})
	go func() {
		_, _ = reader.ReadByte()
		close(hungUp)
	}()
	select {
	case <-time.After(time.Duration(seconds) * time.Second):
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 4\r\nConnection: close\r\n\r\nlate")
	case <-hungUp:
	}
}

// w8-routine/442: each chunk of a streamed plain-HTTP response reaches the
// sandbox when the upstream sends it, not when the proxy's buffer fills.
func TestPlainHTTPStreamsEachChunkAsItArrives(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: first\n\n")
		_ = http.NewResponseController(w).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
		_, _ = io.WriteString(w, "data: last\n\n")
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(func() { close(release) })
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	response, err := proxiedClient(t, h, nil).Get("http://plain.example.com/events")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	first := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(response.Body).ReadString('\n')
		first <- line
	}()
	select {
	case line := <-first:
		if line != "data: first\n" {
			t.Fatalf("first streamed line = %q", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the first chunk was held back until the response ended")
	}
}

// dialProxy opens a raw connection to the proxy, for requests Go's client
// would not send as written.
func (h *harness) dialProxy(t *testing.T) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", h.proxy.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	return conn
}

const wsProxyHandshake = "GET http://plain.example.com%s HTTP/1.1\r\nHost: plain.example.com\r\nProxy-Authorization: %s\r\n" +
	"Connection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n"

// w8-routine/442: a ws:// handshake sent through HTTP_PROXY reaches the
// upstream as a handshake, its 101 reaches the sandbox, and the stream then
// flows both ways, charged to the session, as over direct egress.
//
// A busy machine can hold a message up for the whole idle timeout, and the
// proxy is then right to close the stream. Such a run says nothing about the
// proxy, so it is repeated with twice the timeout (w36/060).
func TestPlainHTTPWebSocketUpgradeIsRelayed(t *testing.T) {
	var heldUp error
	for idle := 300 * time.Millisecond; idle < 3*time.Second; idle *= 2 {
		if heldUp = relayWebSocket(t, idle); heldUp == nil {
			return
		}
	}
	t.Fatalf("every run ended on a message that took the whole idle timeout, the last on %v", heldUp)
}

// relayWebSocket fails the test unless a proxy with this idle timeout relays a
// WebSocket as TestPlainHTTPWebSocketUpgradeIsRelayed says. It returns an error
// when the stream ended, but only once a message had taken the idle timeout.
func relayWebSocket(t *testing.T, idle time.Duration) error {
	echo := &gatewaytest.WebSocketEcho{}
	upstream := httptest.NewServer(echo)
	t.Cleanup(upstream.Close)
	h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.IdleTimeout = idle })

	conn := h.dialProxy(t)
	// Bytes last moved through the proxy at moved or later, so a stream that
	// ends within the idle timeout of it was not idle.
	moved := time.Now()
	wasIdle := func() bool { return time.Since(moved) >= idle }
	// The first frame rides in the same write as the handshake, so the proxy
	// must hand bytes it already buffered to the stream.
	frame := []byte{0x81, 0x85, 1, 2, 3, 4, 'h' ^ 1, 'e' ^ 2, 'l' ^ 3, 'l' ^ 4, 'o' ^ 1}
	if _, err := conn.Write(append([]byte(fmt.Sprintf(wsProxyHandshake, "/ws", proxyAuth())), frame...)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(response.Header.Get("Upgrade"), "websocket") ||
		response.Header.Get("Sec-WebSocket-Accept") != gatewaytest.WebSocketAccept {
		t.Fatalf("handshake answered %d %v, want the upstream's 101", response.StatusCode, response.Header)
	}
	got := make([]byte, len(frame))
	_, err = io.ReadFull(reader, got)
	if err != nil && wasIdle() {
		return fmt.Errorf("the first frame: %w", err)
	}
	if err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("frame echo = %v %v, want %v", got, err, frame)
	}
	// Traffic for longer than the idle timeout keeps the stream open, and
	// what follows the 101 is the stream's, even when it reads as HTTP.
	relayed := 2 * len(frame)
	for i := range 5 {
		time.Sleep(idle / 3)
		message := fmt.Sprintf("GET /next-%d HTTP/1.1\r\nHost: plain.example.com\r\n\r\n", i)
		sent := time.Now()
		got := make([]byte, len(message))
		_, err := io.WriteString(conn, message)
		if err == nil {
			_, err = io.ReadFull(reader, got)
		}
		if err != nil && wasIdle() {
			return fmt.Errorf("message %d: %w", i, err)
		}
		if err != nil || string(got) != message {
			t.Fatalf("message %d echo = %q %v", i, got, err)
		}
		moved = sent
		relayed += 2 * len(message)
	}
	// A stream idle for the idle timeout closes.
	start := time.Now()
	if _, err := reader.ReadByte(); err == nil {
		t.Fatal("an idle stream still delivered bytes")
	}
	if waited := time.Since(start); waited > idle+3*time.Second {
		t.Fatalf("idle stream closed after %s, want about the %s idle timeout", waited, idle)
	}

	seen := echo.Handshakes()
	if len(seen) != 1 || seen[0].Host != "plain.example.com" || seen[0].Header.Get("Proxy-Authorization") != "" ||
		seen[0].Header.Get("Sec-WebSocket-Key") != "dGhlIHNhbXBsZSBub25jZQ==" {
		t.Fatalf("upstream handshakes = %v, want one for plain.example.com without the proxy claim", seen)
	}
	if got := h.dials(); len(got) != 1 || got[0] != "93.184.215.15:80" {
		t.Fatalf("dialed %v, want plain.example.com's checked address", got)
	}
	h.broker.FlushAudit()
	var connections, bytesRelayed int
	if len(h.audit.events) != 1 {
		t.Fatalf("usage audit = %+v, want one event", h.audit.events)
	}
	if _, err := fmt.Sscanf(h.audit.events[0].TargetName, "connections=%d bytes=%d", &connections, &bytesRelayed); err != nil ||
		connections != 1 || bytesRelayed < relayed {
		t.Fatalf("usage audit %q, want one connection and the %d stream bytes charged", h.audit.events[0].TargetName, relayed)
	}

	// A refused upgrade is relayed as the upstream's own answer.
	conn = h.dialProxy(t)
	if _, err := fmt.Fprintf(conn, wsProxyHandshake, "/refuse", proxyAuth()); err != nil {
		t.Fatal(err)
	}
	response, err = http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodGet})
	if err != nil || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("refused upgrade: %v %v, want the upstream's 400", response, err)
	}
	_ = response.Body.Close()
	return nil
}

// A 101 to a request that asked for no upgrade is the proxy's 502, never a
// stream the sandbox did not ask for.
func TestPlainHTTPUnrequestedSwitchIsRefused(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	}))
	t.Cleanup(upstream.Close)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	response, err := proxiedClient(t, h, nil).Get("http://plain.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("an unrequested 101 answered %d, want 502", response.StatusCode)
	}
}

func TestModelProvidersAreRefusedByNameAndSubdomain(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	for _, target := range []string{
		"api.anthropic.com:443", "API.OpenAI.com.:443", "generativelanguage.googleapis.com:443",
		"openrouter.ai:443", "eu.api.anthropic.com:443",
	} {
		if status, _, _ := h.connect(t, target, proxyAuth()); status != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, status)
		}
	}
	upstream := tlsUpstream(t)
	plain := newHarness(t, upstream.Listener.Addr().String(), nil)
	response, err := proxiedClient(t, plain, nil).Get("http://openrouter.ai/api/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("plain HTTP to a provider = %d, want 403", response.StatusCode)
	}
	if len(h.dials())+len(plain.dials()) != 0 {
		t.Fatalf("a refused provider target was dialed: %v %v", h.dials(), plain.dials())
	}
}

// Provider hosts are refused by name (and by TLS SNI in the tunnel test), not
// by resolved IP: providers such as openrouter.ai sit on shared CDN anycast
// addresses, so an IP denylist would over-block unrelated sites. The platform
// key never enters the sandbox, so a direct provider connection could only
// ever use a tenant's own key.
func TestUnrelatedHostsSharingAProviderAddressAreNotRefused(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	if status, _, _ := h.connect(t, "mirror.example.net:443", proxyAuth()); status == http.StatusForbidden {
		t.Fatalf("CONNECT to a non-provider name sharing a provider address = 403; want it relayed")
	}
	if len(h.dials()) == 0 {
		t.Fatalf("the non-provider host was never dialed")
	}
}

func TestPrivateClusterAndMetadataTargetsAreRefused(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	for _, target := range []string{
		"10.0.0.5:443", "127.0.0.1:443", "169.254.169.254:80", "100.64.0.1:443", "[::1]:443",
		"[fd00::1]:443", "[::ffff:10.0.0.1]:443", "192.168.1.1:80",
		// Every netip address class the deny list must cover on its own.
		"0.0.0.0:443", "[::]:443", "224.0.0.1:443", "[ff02::1]:443", "[fe80::1]:443", "172.16.0.1:443",
		// Tunnelling prefixes that embed an IPv4 address (NAT64, 6to4, Teredo).
		"[64:ff9b::a00:1]:443", "[2002:a00:1::1]:443", "[2001::1]:443",
		"internal.example.com:443", // public name, private answer
		"rebind.example.com:443",   // mixed answer with the metadata address
		"localhost:443", "bex-api.bex-system.svc:443", "bex-api.bex-system.svc.cluster.local:443", "bex-api:443",
	} {
		if status, _, _ := h.connect(t, target, proxyAuth()); status != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, status)
		}
	}
	h.broker.DenyPrefixes = []netip.Prefix{netip.MustParsePrefix("93.184.215.0/24")}
	if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusForbidden {
		t.Errorf("CONNECT into a configured deny prefix = %d, want 403", status)
	}
	if got := h.dials(); len(got) != 0 {
		t.Fatalf("a refused private target was dialed: %v", got)
	}
}

// A cluster node's addresses are refused on every allowed port, as a literal,
// IPv4-mapped, or behind a public name, by CONNECT and by plain HTTP, before
// any dial: a direct sandbox connection to a node meets Cilium's host and
// remote-node floor, and the gateway's own Pod has none.
func TestEgressProxyRefusesNodeAddresses(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	for _, target := range []string{
		nodeExternalIP + ":443", nodeExternalIP + ":80",
		"[::ffff:" + nodeExternalIP + "]:443",
		"[2a01:4f8:c0c:1::1]:443",
		"node.example.com:443", "node6.example.com:443",
		"mixed-node.example.com:443", // a public answer beside a node's
	} {
		if status, _, _ := h.connect(t, target, proxyAuth()); status != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, status)
		}
	}
	for _, target := range []string{
		"http://" + nodeExternalIP + "/", "http://[::ffff:" + nodeExternalIP + "]/", "http://node.example.com/",
	} {
		recorder := httptest.NewRecorder()
		h.broker.Handler().ServeHTTP(recorder, proxyRequest(target))
		if recorder.Code != http.StatusForbidden {
			t.Errorf("GET %s = %d, want 403", target, recorder.Code)
		}
	}
	if got := h.dials(); len(got) != 0 {
		t.Fatalf("a node address was dialed: %v", got)
	}
}

// Without the node list the proxy cannot tell a node from a public host, so
// it answers 503 rather than dial; an unwired list leaves the proxy off.
func TestEgressProxyNodeListUnavailable(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", func(b *egressproxy.Broker) { b.Nodes = gatewaytest.FailingNodes{} })
	for _, target := range []string{"example.com:443", "93.184.215.14:443"} {
		if status, _, _ := h.connect(t, target, proxyAuth()); status != http.StatusServiceUnavailable {
			t.Errorf("CONNECT %s without node addresses = %d, want 503", target, status)
		}
	}
	recorder := httptest.NewRecorder()
	h.broker.Handler().ServeHTTP(recorder, proxyRequest("http://plain.example.com/"))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("GET without node addresses = %d, want 503", recorder.Code)
	}
	if got := h.dials(); len(got) != 0 {
		t.Fatalf("dialed without node addresses: %v", got)
	}

	unwired := newHarness(t, "127.0.0.1:1", func(b *egressproxy.Broker) { b.Nodes = nil })
	if unwired.broker.Enabled() {
		t.Fatal("a proxy without a node list is enabled")
	}
	if status, _, _ := unwired.connect(t, "example.com:443", proxyAuth()); status != http.StatusServiceUnavailable {
		t.Fatalf("CONNECT through a proxy without a node list = %d, want 503", status)
	}
}

func TestOnlyAllowedPortsAreRelayed(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	for _, target := range []string{"example.com:22", "example.com:8443", "example.com:25", "example.com:0"} {
		if status, _, _ := h.connect(t, target, proxyAuth()); status != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, status)
		}
	}
	upstream := tlsUpstream(t)
	custom := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.Ports = []int{8443} })
	if status, _, _ := custom.connect(t, "example.com:443", proxyAuth()); status != http.StatusForbidden {
		t.Errorf("CONNECT :443 with Ports=[8443] = %d, want 403", status)
	}
	if status, _, _ := custom.connect(t, "example.com:8443", proxyAuth()); status != http.StatusOK {
		t.Errorf("CONNECT :8443 with Ports=[8443] = %d, want 200", status)
	}
}

func TestNonFullTierSessionsAreRefusedAndTheDecisionIsCached(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	h.granter.err = agentsession.ErrForbidden
	for range 3 {
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusForbidden {
			t.Fatalf("non-full CONNECT = %d, want 403", status)
		}
	}
	if h.granter.calls != 1 {
		t.Fatalf("grant asked %d times, want 1 (refusal cached)", h.granter.calls)
	}
	// An unreachable bex-api fails closed and is not cached.
	unavailable := newHarness(t, "127.0.0.1:1", nil)
	unavailable.granter.err = errors.New("broker down")
	for range 2 {
		if status, _, _ := unavailable.connect(t, "example.com:443", proxyAuth()); status != http.StatusBadGateway {
			t.Fatalf("grant outage CONNECT = %d, want 502", status)
		}
	}
	if unavailable.granter.calls != 2 {
		t.Fatalf("outage grant asked %d times, want 2 (never cached)", unavailable.granter.calls)
	}
}

func TestTheSourcePodMustBeTheClaimedSessionSandbox(t *testing.T) {
	for name, pods := range map[string]fakePods{
		"unknown source IP":   {err: agentsession.ErrForbidden},
		"sibling session pod": {pod: sandboxPod("ags-other")},
		"non-sandbox pod": {pod: sshgateway.SessionPod{Name: "x", UID: "u", Labels: map[string]string{
			agentsession.LabelWorkspace: "tea-aaaaaaaaaaaaaaaaaaaa", agentsession.LabelSession: sessionID,
		}}},
	} {
		h := newHarness(t, "127.0.0.1:1", func(b *egressproxy.Broker) { b.Pods = pods })
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusForbidden {
			t.Errorf("%s: CONNECT = %d, want 403", name, status)
		}
		if h.granter.calls != 0 {
			t.Errorf("%s: grant asked before the Pod binding passed", name)
		}
	}
	h := newHarness(t, "127.0.0.1:1", nil)
	if status, _, _ := h.connect(t, "example.com:443", ""); status != http.StatusProxyAuthRequired {
		t.Fatalf("CONNECT without the session claim = %d, want 407", status)
	}
}

// w10/032: Maven 3.9's HTTP client sends a proxy scheme it re-uses from its
// auth cache as Authorization on a CONNECT. The claim is read there too, bound
// to the source Pod as ever, but never from a plain-HTTP request, whose
// Authorization is the origin's.
func TestAConnectMayCarryTheClaimAsAuthorization(t *testing.T) {
	upstream := tlsUpstream(t)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	if status, _, _ := h.connectWith(t, "example.com:443", "Authorization", proxyAuth()); status != http.StatusOK {
		t.Fatalf("CONNECT with the claim as Authorization = %d, want 200", status)
	}
	encode := func(v string) string { return base64.RawURLEncoding.EncodeToString([]byte(v)) }
	sibling := "Basic " + base64.StdEncoding.EncodeToString([]byte(encode(namespace)+":"+encode("ags-other")))
	if status, _, _ := h.connectWith(t, "example.com:443", "Authorization", sibling); status != http.StatusForbidden {
		t.Fatalf("CONNECT claiming another session as Authorization = %d, want 403", status)
	}

	var reached bool
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(plain.Close)
	h = newHarness(t, plain.Listener.Addr().String(), nil)
	conn, err := net.Dial("tcp", h.proxy.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	request := "GET http://plain.example.com/ HTTP/1.1\r\nHost: plain.example.com\r\nAuthorization: " + proxyAuth() + "\r\n\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusProxyAuthRequired || reached {
		t.Fatalf("plain HTTP with the claim only as Authorization = %d (upstream reached=%v), want 407", response.StatusCode, reached)
	}
}

func TestTunnelsMustOpenWithAMatchingNonProviderClientHello(t *testing.T) {
	upstream := tlsUpstream(t)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	for _, serverName := range []string{"api.anthropic.com", "other.example.org"} {
		status, conn, _ := h.connect(t, "example.com:443", proxyAuth())
		if status != http.StatusOK {
			t.Fatalf("CONNECT = %d", status)
		}
		client := tls.Client(conn, &tls.Config{ServerName: serverName, InsecureSkipVerify: true}) //nolint:gosec // the test asserts the proxy cuts the tunnel before any certificate matters
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		if err := client.Handshake(); err == nil {
			t.Errorf("SNI %q through a CONNECT to example.com completed a handshake", serverName)
		}
	}
	// Plain bytes in a tunnel are refused too (fronting over cleartext).
	status, conn, reader := h.connect(t, "example.com:443", proxyAuth())
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d", status)
	}
	_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: api.anthropic.com\r\n\r\n")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, _ := reader.Read(make([]byte, 64)); n != 0 {
		t.Fatal("a cleartext tunnel relayed a response")
	}
}

func TestBudgetsAndConcurrencyAreEnforced(t *testing.T) {
	upstream := tlsUpstream(t)
	t.Run("connections per session", func(t *testing.T) {
		h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.MaxConnectionsPerSession = 1 })
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusOK {
			t.Fatalf("first CONNECT = %d", status)
		}
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusTooManyRequests {
			t.Fatalf("over-budget CONNECT = %d, want 429", status)
		}
	})
	t.Run("connections per workspace", func(t *testing.T) {
		h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.MaxConnectionsPerWorkspace = 1 })
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusOK {
			t.Fatalf("first CONNECT = %d", status)
		}
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusTooManyRequests {
			t.Fatalf("over-budget CONNECT = %d, want 429", status)
		}
	})
	t.Run("concurrent tunnels per pod", func(t *testing.T) {
		h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) {
			b.Limits = sshgateway.NewSessionLimiter(10, 1)
		})
		status, held, _ := h.connect(t, "example.com:443", proxyAuth())
		if status != http.StatusOK {
			t.Fatalf("first CONNECT = %d", status)
		}
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusTooManyRequests {
			t.Fatalf("second concurrent CONNECT = %d, want 429", status)
		}
		_ = held.Close()
		deadline := time.Now().Add(5 * time.Second)
		for {
			status, _, _ := h.connect(t, "example.com:443", proxyAuth())
			if status == http.StatusOK {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("slot never released after the tunnel closed: %d", status)
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	t.Run("bytes per session", func(t *testing.T) {
		h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.MaxBytesPerSession = 64 })
		client := proxiedClient(t, h, upstream)
		if _, err := client.Get("https://example.com/"); err == nil {
			t.Fatal("a TLS exchange larger than the byte budget completed")
		}
		if status, _, _ := h.connect(t, "example.com:443", proxyAuth()); status != http.StatusTooManyRequests {
			t.Fatalf("CONNECT after the byte budget = %d, want 429", status)
		}
	})
}

func TestIdleTunnelsAreClosed(t *testing.T) {
	upstream := tlsUpstream(t)
	h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.IdleTimeout = 200 * time.Millisecond })
	status, conn, _ := h.connect(t, "example.com:443", proxyAuth())
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d", status)
	}
	// Send nothing: the ClientHello wait (10s) is longer than the test, so
	// complete a handshake, then go silent.
	client := tls.Client(conn, &tls.Config{ServerName: "example.com", InsecureSkipVerify: true}) //nolint:gosec // test upstream uses a self-signed certificate
	if err := client.Handshake(); err != nil {
		t.Fatalf("handshake: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	start := time.Now()
	_, err := client.Read(make([]byte, 1))
	if err == nil || time.Since(start) > 4*time.Second {
		t.Fatalf("idle tunnel stayed open (err=%v after %s)", err, time.Since(start))
	}
}

// w8-routine/444: a tunnel is idle only when nothing moves either way. With
// an idle timeout per direction, the client's silence half-closed the
// upstream once the timeout passed, the server took that as the client
// leaving, and the download ended cleanly after its first chunks.
//
// The last chunk leaves no sooner than 580 ms after the request, past the
// 500 ms timeout the client's silence would reach, while each 20 ms gap leaves
// 480 ms for a loaded machine to stall in before the tunnel is really idle.
func TestTunnelledDownloadOutlastsTheIdleTimeout(t *testing.T) {
	const chunks = 30
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flush := http.NewResponseController(w).Flush
		for i := range chunks {
			_, _ = fmt.Fprintf(w, "chunk-%d\n", i)
			_ = flush()
			select {
			case <-time.After(20 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
	}))
	t.Cleanup(upstream.Close)
	h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) { b.IdleTimeout = 500 * time.Millisecond })
	response, err := proxiedClient(t, h, upstream).Get("https://example.com/download")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if got := strings.Count(string(body), "chunk-"); err != nil || got != chunks {
		t.Fatalf("download ended with %d of %d chunks (err=%v)", got, chunks, err)
	}
}

func TestOriginFormRequestsAreNotProxied(t *testing.T) {
	h := newHarness(t, "127.0.0.1:1", nil)
	response, err := http.Get(h.proxy.URL + "/healthz")
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %v %v", response, err)
	}
	response, err = http.Get(h.proxy.URL + "/anything")
	if err != nil || response.StatusCode != http.StatusBadRequest {
		t.Fatalf("origin-form request = %v %v, want 400", response, err)
	}
}

// switchablePods resolves the source to a Pod whose UID a test can change, as
// a later sandbox generation of the same session would.
type switchablePods struct {
	mu  sync.Mutex
	uid string
}

func (p *switchablePods) set(uid string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.uid = uid
}

func (p *switchablePods) ResolveSessionPod(context.Context, string, string) (sshgateway.SessionPod, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pod := sandboxPod(sessionID)
	pod.UID = p.uid
	return pod, nil
}

// testClock is a settable Broker.Now.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func (g *fakeGranter) callCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

// Allowed grants are cached per Pod for 30s and refusals for 5s, so a
// workspace switched off `full` loses the proxy within 30s and one switched
// on gains it within 5s; a new sandbox generation (new Pod UID) asks again.
func TestGrantDecisionsAreCachedPerPodForTheirTTL(t *testing.T) {
	for name, tc := range map[string]struct {
		err error
		ttl time.Duration
	}{
		"allowed": {nil, 30 * time.Second},
		"refused": {agentsession.ErrForbidden, 5 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			clock := &testClock{now: time.Unix(1_800_000_000, 0)}
			pods := &switchablePods{uid: "uid-1"}
			h := newHarness(t, "127.0.0.1:1", func(b *egressproxy.Broker) {
				b.Pods = pods
				b.Now = clock.Now
			})
			h.granter.err = tc.err
			ask := func(want int) {
				t.Helper()
				_, _, _ = h.connect(t, "example.com:443", proxyAuth())
				if got := h.granter.callCount(); got != want {
					t.Fatalf("grant asked %d times, want %d", got, want)
				}
			}
			ask(1)
			clock.advance(tc.ttl - time.Second)
			ask(1)
			clock.advance(time.Second)
			ask(2)
			pods.set("uid-2")
			ask(3)
		})
	}
}

// w8-routine/445: a tunnel has no lifetime of its own, as direct egress has
// none, so a download of more than an hour arrives whole; before, the tunnel
// closed at 1 h. A dead session's tunnel still goes idle and closes
// (TestIdleTunnelsAreClosed). The bubble's clock makes the hour instant.
func TestTunnelledDownloadRunsPastAnHour(t *testing.T) {
	certificate := tlsUpstream(t).TLS.Certificates[0]
	b := bubbleBroker(t, func(conn net.Conn) {
		gatewaytest.SlowDownload(tls.Server(conn, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}), 62, time.Minute)
	})
	synctest.Test(t, func(t *testing.T) {
		connect := httptest.NewRequest(http.MethodConnect, "example.com:443", nil)
		connect.Header.Set("Proxy-Authorization", proxyAuth())
		raw := gatewaytest.ServePipe(b.Handler(), connect)
		// A cut download leaves the upstream between chunks: let its minute
		// pass once the sandbox has gone, so it sees the hang-up.
		t.Cleanup(func() { time.Sleep(2 * time.Minute) })
		defer raw.Close()
		reader := bufio.NewReader(raw)
		response, err := http.ReadResponse(reader, connect)
		if err != nil || response.StatusCode != http.StatusOK || reader.Buffered() != 0 {
			t.Fatalf("CONNECT: %v %v", response, err)
		}
		client := tls.Client(raw, &tls.Config{ServerName: "example.com", InsecureSkipVerify: true}) //nolint:gosec // test upstream uses a self-signed certificate
		start := time.Now()
		if _, err := io.WriteString(client, "GET /download HTTP/1.1\r\nHost: example.com\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		download, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(download.Body)
		took := time.Since(start)
		if got := strings.Count(string(body), "chunk-"); err != nil || got != 62 {
			t.Fatalf("download ended after %s with %d of 62 chunks: %v", took, got, err)
		}
		if took < time.Hour {
			t.Fatalf("download took %s, want past an hour", took)
		}
	})
}

// A CONNECT to a public IP literal has no name to match, so any non-provider
// SNI may follow, but a provider SNI still closes the tunnel.
func TestRawIPConnectStillRefusesAProviderSNI(t *testing.T) {
	upstream := tlsUpstream(t)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	for serverName, wantHandshake := range map[string]bool{"api.anthropic.com": false, "eu.api.openai.com": false, "example.org": true} {
		status, conn, _ := h.connect(t, "93.184.215.14:443", proxyAuth())
		if status != http.StatusOK {
			t.Fatalf("CONNECT to a public literal = %d", status)
		}
		client := tls.Client(conn, &tls.Config{ServerName: serverName, InsecureSkipVerify: true}) //nolint:gosec // the test asserts the proxy's SNI decision, not the certificate
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		if err := client.Handshake(); (err == nil) != wantHandshake {
			t.Errorf("SNI %q through a raw-IP CONNECT: handshake err = %v, want success %v", serverName, err, wantHandshake)
		}
	}
}

// A tunnel to a named host needs that name in its TLS hello. A literal IP has
// no name, and TLS sends none for one (RFC 6066), so HTTPS to it is relayed.
func TestANamedTunnelNeedsItsNameInTheClientHello(t *testing.T) {
	upstream := tlsUpstream(t)
	for target, want := range map[string]string{"example.com:443": "sni", "93.184.215.14:443": "allowed"} {
		t.Run(target, func(t *testing.T) {
			registry := prometheus.NewRegistry()
			h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) {
				b.Metrics = sshgateway.NewMetrics(registry)
			})
			status, conn, _ := h.connect(t, target, proxyAuth())
			if status != http.StatusOK {
				t.Fatalf("CONNECT = %d", status)
			}
			client := tls.Client(conn, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // no ServerName, so the hello carries no SNI; the test asserts the proxy's decision, not the certificate
			_ = client.SetDeadline(time.Now().Add(5 * time.Second))
			if err := client.Handshake(); (err == nil) != (want == "allowed") {
				t.Errorf("hello with no SNI: handshake err = %v, want the tunnel %s", err, want)
			}
			if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_egress_proxy_connections_total", map[string]string{"result": want}); got != 1 {
				t.Errorf("connections with result %q = %v, want 1", want, got)
			}
		})
	}
}

// Plain HTTP goes to the URL's own authority: a Host header naming another
// host (a provider) neither changes the dialed address nor reaches upstream.
func TestPlainHTTPHostHeaderCannotRetargetTheRequest(t *testing.T) {
	var seenHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHost = r.Host
	}))
	t.Cleanup(upstream.Close)
	h := newHarness(t, upstream.Listener.Addr().String(), nil)
	// Raw, because Go's client would put the Host override in the request line.
	conn := h.dialProxy(t)
	if _, err := io.WriteString(conn, "GET http://plain.example.com/ HTTP/1.1\r\nHost: api.anthropic.com\r\nProxy-Authorization: "+proxyAuth()+"\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || seenHost != "plain.example.com" {
		t.Fatalf("status %d: upstream saw Host %q, want the URL authority plain.example.com", response.StatusCode, seenHost)
	}
	if got := h.dials(); len(got) != 1 || got[0] != "93.184.215.15:80" {
		t.Fatalf("dialed %v, want plain.example.com's checked address", got)
	}
}

// TestConnectFallsThroughToNextCheckedAddress: dual.example.com resolves to a
// dead IPv4 and a live IPv6 (every answer checked first). The proxy tries the
// IPv4 first, and when the dial is refused it falls through to the next
// checked address instead of failing the tunnel (#779).
func TestConnectFallsThroughToNextCheckedAddress(t *testing.T) {
	upstream := tlsUpstream(t)
	var mu sync.Mutex
	var attempts []string
	h := newHarness(t, upstream.Listener.Addr().String(), func(b *egressproxy.Broker) {
		b.Resolver = fakeResolver{
			"dual.example.com.": {"2606:4700::6812:273", "93.184.215.17"},
		}
		upstreamDial := b.Dial
		b.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			mu.Lock()
			attempts = append(attempts, address)
			mu.Unlock()
			if address == "93.184.215.17:443" {
				return nil, errors.New("connection refused")
			}
			return upstreamDial(ctx, network, address)
		}
	})
	response, err := proxiedClient(t, h, upstream).Get("https://dual.example.com/")
	if err != nil {
		t.Fatalf("GET through proxy: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "hello dual.example.com" {
		t.Fatalf("status %d body %q, want the IPv6 fallback to serve", response.StatusCode, body)
	}
	want := []string{"93.184.215.17:443", "[2606:4700::6812:273]:443"}
	mu.Lock()
	got := append([]string(nil), attempts...)
	mu.Unlock()
	if len(got) != len(want) {
		t.Fatalf("dialed %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dialed %v, want %v", got, want)
		}
	}
}
