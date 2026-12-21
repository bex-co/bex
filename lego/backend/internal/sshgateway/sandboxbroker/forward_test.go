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

package sandboxbroker

// The tests in this file pin w8-routine/m970: a brokered credential on a host
// changes nothing else about that host's traffic. Slow responses, long
// streams, WebSockets, HTTP/2 (gRPC) and raw query strings reach the upstream
// through the MITM as they do through the passthrough tunnel.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// forwardHarness is a broker in front of one loopback TLS upstream serving
// api.example.com, with the sandbox's trust bundle (the Broker CA).
type forwardHarness struct {
	brokerLn  string
	clientTLS *tls.Config
}

func newForwardHarness(t *testing.T, upstream http.Handler, upstreamH2 bool, creds []sandbox.BrokerCredential, tweak func(*Broker)) *forwardHarness {
	t.Helper()
	ca := newUpstreamCA(t)
	srv := ca.startServer(t, 601, []string{"api.example.com"}, upstream, upstreamH2)
	b, clientTLS := testBroker(t, ca, creds, func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, srv.Listener.Addr().String())
	})
	if tweak != nil {
		tweak(b)
	}
	brokerSrv := httptest.NewServer(b.Handler())
	t.Cleanup(brokerSrv.Close)
	return &forwardHarness{brokerLn: brokerSrv.Listener.Addr().String(), clientTLS: clientTLS}
}

// testBroker is a broker for sandbox sbx-1 with creds, which verifies
// upstreams against ca and reaches api.example.com through dial. It returns
// the sandbox's trust bundle too: ca and the Broker CA.
func testBroker(t *testing.T, ca *upstreamCA, creds []sandbox.BrokerCredential, dial func(context.Context, string, string) (net.Conn, error)) (*Broker, *tls.Config) {
	t.Helper()
	brokerCA, brokerCAPEM := makeBrokerCA(t)
	b := &Broker{
		Pods: staticPodResolver{
			"127.0.0.1": {Namespace: "tea-1-sandbox", Workspace: "tea-1", Name: "sbx-1-0", UID: "u1", SandboxID: "sbx-1", GroupID: "sbg-1"},
			"::1":       {Namespace: "tea-1-sandbox", Workspace: "tea-1", Name: "sbx-1-0", UID: "u1", SandboxID: "sbx-1", GroupID: "sbg-1"},
		},
		API: &staticLookupClient{resp: sandbox.BrokerLookupResponse{
			WorkspaceID:    "tea-1",
			SandboxID:      "sbx-1",
			SandboxGroupID: "sbg-1",
			NetworkPolicy:  sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll},
			Credentials:    creds,
		}},
		CA:              brokerCA,
		Nodes:           gatewaytest.StaticNodes{},
		UpstreamRootCAs: ca.pool,
		Resolver:        staticResolver{"api.example.com": {netip.MustParseAddr("93.184.216.34")}},
		Dial:            dial,
		Logf:            func(string, ...any) {},
	}
	roots := ca.pool.Clone()
	if !roots.AppendCertsFromPEM(brokerCAPEM) {
		t.Fatal("append Broker CA")
	}
	return b, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
}

// tunnel opens CONNECT api.example.com:443 through the broker and completes
// TLS offering alpn, as a sandbox client using HTTPS_PROXY does.
func (h *forwardHarness) tunnel(t *testing.T, alpn ...string) (*tls.Conn, error) {
	t.Helper()
	raw, err := net.DialTimeout("tcp", h.brokerLn, 5*time.Second)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}
	if _, err := io.WriteString(raw, "CONNECT api.example.com:443 HTTP/1.1\r\nHost: api.example.com:443\r\n\r\n"); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	br := bufio.NewReader(raw)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT: resp=%v err=%v", resp, err)
	}
	cfg := h.clientTLS.Clone()
	cfg.ServerName = "api.example.com"
	cfg.NextProtos = alpn
	tc := tls.Client(&bufferedConn{Conn: raw, r: br}, cfg)
	_ = tc.SetDeadline(time.Now().Add(5 * time.Second))
	if err := tc.Handshake(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	_ = tc.SetDeadline(time.Time{})
	t.Cleanup(func() { _ = tc.Close() })
	return tc, nil
}

// h1Client is a sandbox HTTP/1.1 client using the broker as HTTPS_PROXY.
func (h *forwardHarness) h1Client() *http.Client {
	proxyURL, _ := url.Parse("http://" + h.brokerLn)
	return &http.Client{Transport: &http.Transport{
		Proxy:           http.ProxyURL(proxyURL),
		TLSClientConfig: h.clientTLS.Clone(),
	}}
}

// h2Client is a sandbox client that speaks h2 and nothing else, as gRPC does:
// its TLS handshake through the broker offers only "h2".
func (h *forwardHarness) h2Client(t *testing.T) *http.Client {
	return &http.Client{Transport: &http.Transport{
		ForceAttemptHTTP2: true,
		DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
			tc, err := h.tunnel(t, "h2")
			if err != nil {
				return nil, err
			}
			if got := tc.ConnectionState().NegotiatedProtocol; got != "h2" {
				return nil, fmt.Errorf("negotiated %q, want h2", got)
			}
			return tc, nil
		},
	}}
}

func headerCred(id string, paths ...string) sandbox.BrokerCredential {
	return sandbox.BrokerCredential{
		ID: id, Domain: "api.example.com", Paths: paths, Value: "fixture-" + id,
		Injection: sandbox.GroupCredentialInjection{Type: sandbox.CredentialInjectionHeader, Name: "X-Qa-Token", Template: "Bearer ${SECRET}"},
	}
}

// t001: the MITM waits for response headers as long as the sandbox does,
// well past the idle timeout. Neither it nor the passthrough tunnel has a
// lifetime of its own (w8-routine/444, w8-routine/445; lifetime_test.go).
func TestBrokerMITMWaitsForLateResponseHeaders(t *testing.T) {
	h := newForwardHarness(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		delay, _ := time.ParseDuration(r.URL.Query().Get("delay"))
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "late:"+r.Header.Get("X-Qa-Token"))
	}), false, []sandbox.BrokerCredential{headerCred("qa-port", "/inj/**")}, func(b *Broker) {
		b.IdleTimeout = 200 * time.Millisecond
	})

	for _, tc := range []struct{ path, want string }{
		{"/inj/y", "late:Bearer fixture-qa-port"},
		{"/other", "late:"},
	} {
		start := time.Now()
		resp, err := h.h1Client().Get("https://api.example.com" + tc.path + "?delay=1500ms")
		if err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != tc.want {
			t.Fatalf("%s after %s: %d %q, want 200 %q", tc.path, time.Since(start), resp.StatusCode, body, tc.want)
		}
	}
}

// t001: a response streamed for longer than the idle timeout reaches the
// sandbox whole; only a write that stalls for the idle timeout is cut.
func TestBrokerMITMStreamsResponseLongerThanIdle(t *testing.T) {
	h := newForwardHarness(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		rc := http.NewResponseController(w)
		for i := range 8 {
			fmt.Fprintf(w, "chunk-%d\n", i)
			_ = rc.Flush()
			time.Sleep(100 * time.Millisecond)
		}
	}), false, []sandbox.BrokerCredential{headerCred("qa-h", "/anything/h/**")}, func(b *Broker) {
		b.IdleTimeout = 250 * time.Millisecond
	})
	resp, err := h.h1Client().Get("https://api.example.com/anything/h/stream")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || strings.Count(string(body), "chunk-") != 8 {
		t.Fatalf("stream cut: err=%v body=%q", err, body)
	}
}

const wsHandshake = "GET %s HTTP/1.1\r\nHost: api.example.com\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
	"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n"

// t002: a WebSocket handshake through the MITM gets its 101, the stream stays
// open both ways, and the credential is injected when it covers the path.
func TestBrokerMITMWebSocket(t *testing.T) {
	const idle = 750 * time.Millisecond
	const interval = 50 * time.Millisecond
	up := &gatewaytest.WebSocketEcho{}
	h := newForwardHarness(t, up, false, []sandbox.BrokerCredential{headerCred("qa-ws", "/raw")}, func(b *Broker) {
		b.IdleTimeout = idle
	})

	for _, tc := range []struct{ path, wantToken string }{
		{"/raw", "Bearer fixture-qa-ws"},
		{"/never", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			conn, err := h.tunnel(t, "http/1.1")
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			// The first frame rides in the same write as the handshake, so the
			// broker must hand bytes it already buffered to the stream.
			frame := []byte{0x81, 0x85, 1, 2, 3, 4, 'h' ^ 1, 'e' ^ 2, 'l' ^ 3, 'l' ^ 4, 'o' ^ 1}
			if _, err := conn.Write(append([]byte(fmt.Sprintf(wsHandshake, tc.path)), frame...)); err != nil {
				t.Fatal(err)
			}
			br := bufio.NewReader(conn)
			resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
				t.Fatalf("handshake answered %d %v, want 101 websocket", resp.StatusCode, resp.Header)
			}
			echo := make([]byte, len(frame))
			if _, err := io.ReadFull(br, echo); err != nil || !bytes.Equal(echo, frame) {
				t.Fatalf("frame echo = %v %v, want %v", echo, err, frame)
			}
			// Traffic longer than the idle timeout keeps the stream open, and
			// what follows the 101 is the stream's, even if it reads as HTTP.
			for i := range int(idle/interval) + 1 {
				time.Sleep(interval)
				msg := fmt.Sprintf("GET /next-%d HTTP/1.1\r\nHost: api.example.com\r\n\r\n", i)
				if _, err := io.WriteString(conn, msg); err != nil {
					t.Fatal(err)
				}
				got := make([]byte, len(msg))
				if _, err := io.ReadFull(br, got); err != nil || string(got) != msg {
					t.Fatalf("message %d echo = %q %v", i, got, err)
				}
			}
			// A stream idle in both directions for the idle timeout closes.
			start := time.Now()
			if _, err := br.ReadByte(); err == nil {
				t.Fatal("idle stream still delivering bytes")
			}
			if waited := time.Since(start); waited > 3*time.Second {
				t.Fatalf("idle stream closed after %s, want about the %s idle timeout", waited, idle)
			}
		})
	}
	var tokens []string
	for _, handshake := range up.Handshakes() {
		tokens = append(tokens, handshake.Header.Get("X-Qa-Token"))
	}
	if got := tokens; len(got) != 2 || got[0] != "Bearer fixture-qa-ws" || got[1] != "" {
		t.Fatalf("upstream saw handshake tokens %q, want the credential on /raw only", got)
	}

	// A refused upgrade is relayed as the upstream's answer, and the
	// connection keeps serving requests.
	conn, err := h.tunnel(t, "http/1.1")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	if _, err := fmt.Fprintf(conn, wsHandshake, "/refuse"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("refused upgrade: %v %v, want the upstream's 400", resp, err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	if _, err := fmt.Fprintf(conn, wsHandshake, "/raw"); err != nil {
		t.Fatal(err)
	}
	resp, err = http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("handshake after a refused one: %v %v, want 101", resp, err)
	}
}

// grpcFrame is gRPC's length-prefixed message framing.
func grpcFrame(msg string) []byte {
	out := make([]byte, 5+len(msg))
	binary.BigEndian.PutUint32(out[1:5], uint32(len(msg)))
	copy(out[5:], msg)
	return out
}

// h2Upstream echoes what it received and answers gRPC's wire protocol on
// /grpc.Echo/*: application/grpc, `te: trailers`, length-prefixed messages
// and a grpc-status trailer.
func h2Upstream(release <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/grpc.Echo/Unary":
			if r.Header.Get("Content-Type") != "application/grpc" || r.Header.Get("Te") != "trailers" || r.ProtoMajor != 2 {
				http.Error(w, "not gRPC: "+r.Proto+" te="+r.Header.Get("Te"), http.StatusUnsupportedMediaType)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if len(body) < 5 {
				http.Error(w, "short frame", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
			_, _ = w.Write(grpcFrame("echo:" + string(body[5:]) + " token:" + r.Header.Get("X-Qa-Token")))
			w.Header().Set("Grpc-Status", "0")
			w.Header().Set("Grpc-Message", "")
		case r.URL.Path == "/grpc.Echo/Missing":
			// A trailers-only error response: grpc-status in the only HEADERS frame.
			w.Header().Set("Content-Type", "application/grpc")
			w.Header().Set("Grpc-Status", "5")
			w.Header().Set("Grpc-Message", "not found")
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stream":
			rc := http.NewResponseController(w)
			_, _ = io.WriteString(w, "first\n")
			_ = rc.Flush()
			<-release
			_, _ = io.WriteString(w, "second\n")
		default:
			w.Header().Set("Trailer", "X-Upstream-Trailer")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"proto": r.Proto, "token": r.Header.Get("X-Qa-Token"), "path": r.RequestURI,
			})
			w.Header().Set("X-Upstream-Trailer", "done")
		}
	})
}

// t003: an h2-only client completes its handshake through the MITM, its
// requests are injected and forwarded over h2, and trailers come back, so a
// gRPC call works; an h1-only upstream is reached over HTTP/1.1.
func TestBrokerMITMHTTP2(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseUpstream := func() { releaseOnce.Do(func() { close(release) }) }
	h := newForwardHarness(t, h2Upstream(release), true, []sandbox.BrokerCredential{headerCred("qa-h", "/anything/h/**", "/grpc.Echo/*")}, nil)
	t.Cleanup(releaseUpstream) // registered after the servers, so it runs before they close
	client := h.h2Client(t)

	resp, err := client.Get("https://api.example.com/anything/h/x")
	if err != nil {
		t.Fatalf("h2-only client through the MITM: %v", err)
	}
	var echo map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&echo)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.ProtoMajor != 2 || echo["proto"] != "HTTP/2.0" || echo["token"] != "Bearer fixture-qa-h" {
		t.Fatalf("h2 request: client proto %s, upstream saw %v", resp.Proto, echo)
	}
	if resp.Trailer.Get("X-Upstream-Trailer") != "done" {
		t.Fatalf("upstream trailer lost: %v", resp.Trailer)
	}

	// An uncovered path reaches the upstream with no credential.
	resp, err = client.Get("https://api.example.com/anything/zz")
	if err != nil {
		t.Fatal(err)
	}
	echo = nil
	_ = json.NewDecoder(resp.Body).Decode(&echo)
	_ = resp.Body.Close()
	if echo["token"] != "" || echo["path"] != "/anything/zz" {
		t.Fatalf("uncovered h2 request: %v", echo)
	}

	// gRPC unary call: OK, with the credential's metadata on the server.
	req, _ := http.NewRequest(http.MethodPost, "https://api.example.com/grpc.Echo/Unary", bytes.NewReader(grpcFrame("ping")))
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("Te", "trailers")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(body) < 5 || string(body[5:]) != "echo:ping token:Bearer fixture-qa-h" {
		t.Fatalf("gRPC unary: %d %q", resp.StatusCode, body)
	}
	if resp.Trailer.Get("Grpc-Status") != "0" {
		t.Fatalf("gRPC status trailer = %v, want grpc-status 0", resp.Trailer)
	}

	// A trailers-only gRPC error keeps its status.
	req, _ = http.NewRequest(http.MethodPost, "https://api.example.com/grpc.Echo/Missing", bytes.NewReader(grpcFrame("x")))
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("Te", "trailers")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if got := resp.Header.Get("Grpc-Status") + resp.Trailer.Get("Grpc-Status"); got != "5" {
		t.Fatalf("trailers-only gRPC status = %q (header %v trailer %v)", got, resp.Header, resp.Trailer)
	}

	// Each chunk is flushed through as it arrives (server streaming, SSE):
	// the first line arrives while the upstream still holds the second.
	streamCtx, cancelStream := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStream()
	req, _ = http.NewRequestWithContext(streamCtx, http.MethodGet, "https://api.example.com/stream", nil)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("streamed response held back until the upstream finished (not flushed): %v", err)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || line != "first\n" {
		t.Fatalf("first streamed chunk = %q %v", line, err)
	}
	releaseUpstream()
	_ = resp.Body.Close()

	// h2 streams get the same guards: a :authority that is not the TLS target is refused.
	req, _ = http.NewRequest(http.MethodGet, "https://api.example.com/anything/h/x", nil)
	req.Host = "evil.example.com"
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("h2 Host smuggling: %d, want 421", resp.StatusCode)
	}
}

// t003 step 4: an h2 client reaches an upstream that only speaks HTTP/1.1.
func TestBrokerMITMHTTP2ToHTTP1Upstream(t *testing.T) {
	h := newForwardHarness(t, h2Upstream(nil), false, []sandbox.BrokerCredential{headerCred("qa-h", "/anything/h/**")}, nil)
	resp, err := h.h2Client(t).Get("https://api.example.com/anything/h/x")
	if err != nil {
		t.Fatal(err)
	}
	var echo map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&echo)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.ProtoMajor != 2 || echo["proto"] != "HTTP/1.1" || echo["token"] != "Bearer fixture-qa-h" {
		t.Fatalf("h2 client to h1 upstream: client %s, upstream saw %v", resp.Proto, echo)
	}
	if resp.Trailer.Get("X-Upstream-Trailer") != "done" {
		t.Fatalf("h1 upstream trailer lost: %v", resp.Trailer)
	}
}

// w22/091: a request with no body reaches the upstream with none, over every
// client and upstream protocol. An h2 GET whose HEADERS frame ends the stream
// arrived as an empty chunked body (an empty DATA frame over h2), and an empty
// POST lost its Content-Length: 0.
func TestBrokerMITMBodylessRequestStaysBodyless(t *testing.T) {
	type seen struct {
		Proto               string
		ContentLength       int64
		TransferEncoding    []string
		ContentLengthHeader []string
		Body                string
		Token               string
	}
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(seen{r.Proto, r.ContentLength, r.TransferEncoding, r.Header.Values("Content-Length"), string(body), r.Header.Get("X-Qa-Token")})
	})
	for _, upstreamH2 := range []bool{true, false} {
		h := newForwardHarness(t, upstream, upstreamH2, []sandbox.BrokerCredential{headerCred("qa-h")}, nil)
		for _, client := range []*http.Client{h.h1Client(), h.h2Client(t)} {
			for _, tc := range []struct {
				method       string
				wantCLHeader []string
			}{
				{http.MethodGet, nil},
				{http.MethodDelete, nil},
				// net/http writes Content-Length: 0 for an empty POST, PUT or PATCH.
				{http.MethodPost, []string{"0"}},
			} {
				req, _ := http.NewRequest(tc.method, "https://api.example.com/anything/x", http.NoBody)
				resp, err := client.Do(req)
				if err != nil {
					t.Fatalf("%s: %v", tc.method, err)
				}
				var echo seen
				_ = json.NewDecoder(resp.Body).Decode(&echo)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK || echo.Token != "Bearer fixture-qa-h" || echo.ContentLength != 0 ||
					len(echo.TransferEncoding) != 0 || echo.Body != "" || !slices.Equal(echo.ContentLengthHeader, tc.wantCLHeader) {
					t.Errorf("bodyless %s from a %s client to a %s upstream: %d, upstream saw %+v; want ContentLength 0, Content-Length header %q, no Transfer-Encoding",
						tc.method, resp.Proto, echo.Proto, resp.StatusCode, echo, tc.wantCLHeader)
				}
			}
		}
	}
}

// t005 end to end: the sweep's query reaches the upstream with only api_key
// changed, and a query Go's parser refuses still gets the credential.
func TestBrokerMITMQueryInjectionKeepsRawQuery(t *testing.T) {
	h := newForwardHarness(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.RawQuery)
	}), false, []sandbox.BrokerCredential{{
		ID: "qa-q", Domain: "api.example.com", Paths: []string{"/anything/q/**"}, Value: "qa-val",
		Injection: sandbox.GroupCredentialInjection{Type: sandbox.CredentialInjectionQuery, Name: "api_key"},
	}}, nil)
	for _, tc := range []struct{ query, want string }{
		{"z=1&a=hello%20world&flag&list=1,2&api_key=mine", "z=1&a=hello%20world&flag&list=1,2&api_key=qa-val"},
		{"a=1;b=2", "a=1;b=2&api_key=qa-val"},
		{"a=%zz", "a=%zz&api_key=qa-val"},
	} {
		for _, client := range []*http.Client{h.h1Client(), h.h2Client(t)} {
			resp, err := client.Get("https://api.example.com/anything/q/x?" + tc.query)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK || string(body) != tc.want {
				t.Fatalf("?%s over %s: %d %q, want 200 %q", tc.query, resp.Proto, resp.StatusCode, body, tc.want)
			}
		}
	}
}
