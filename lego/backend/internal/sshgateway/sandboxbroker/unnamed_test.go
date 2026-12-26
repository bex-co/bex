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

// The tests in this file pin w8-routine/m987: an allow-all sandbox's listener
// reads nothing before it opens the tunnel, so Envoy names the address it
// connected to, and the broker hears whichever side speaks first. A server
// that greets first is heard at once, and a client that waits before its
// ClientHello still gets its credential, as over direct egress a client may
// wait as long as it likes.

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

var allowAllPolicy = sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}

const sshBanner = "SSH-2.0-fixture\r\n"

// serverFirst is an upstream that greets first, as SSH does, then echoes.
func serverFirst(t *testing.T) func(context.Context, string, string) (net.Conn, error) {
	t.Helper()
	return func(context.Context, string, string) (net.Conn, error) {
		upstream, server := net.Pipe()
		go func() {
			defer server.Close()
			if _, err := io.WriteString(server, sshBanner); err != nil {
				return
			}
			_, _ = io.Copy(server, server)
		}()
		return upstream, nil
	}
}

// readBanner reads the greeting within d.
func readBanner(t *testing.T, raw net.Conn, br *bufio.Reader, d time.Duration) {
	t.Helper()
	_ = raw.SetReadDeadline(time.Now().Add(d))
	line, err := br.ReadString('\n')
	if err != nil || line != sshBanner {
		t.Fatalf("greeting = %q, %v; want %q within %s", line, err, sshBanner, d)
	}
	_ = raw.SetReadDeadline(time.Time{})
}

// A client that sends nothing hears a server that speaks first, in a group
// with a credential as in one without: within the grace and a dial, not after
// a listener's wait for a ClientHello that never comes.
func TestTransparentUnnamedServerSpeaksFirst(t *testing.T) {
	for _, tc := range []struct {
		name  string
		creds []sandbox.BrokerCredential
	}{
		{"no credential in the group", nil},
		{"a credential in the group", []sandbox.BrokerCredential{headerCred("c1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTransparentHarness(t, allowAllPolicy, tc.creds, func(b *Broker) { b.Dial = serverFirst(t) })
			status, body, raw, br := h.connect(t, transparentDst, envoyHeaders(transparentDst))
			if status != http.StatusOK {
				t.Fatalf("CONNECT %s = %d %q, want 200", transparentDst, status, body)
			}
			readBanner(t, raw, br, time.Second)
			if _, err := io.WriteString(raw, "SSH-2.0-client\r\n"); err != nil {
				t.Fatal(err)
			}
			_ = raw.SetReadDeadline(time.Now().Add(5 * time.Second))
			if line, err := br.ReadString('\n'); err != nil || line != "SSH-2.0-client\r\n" {
				t.Fatalf("echo after the greeting = %q, %v", line, err)
			}
			if n := h.requests(t, entryTransparent, outcomePassthrough, 1); n != 1 {
				t.Fatalf("transparent passthrough requests = %v, want 1", n)
			}
		})
	}
}

// tlsThrough completes TLS for serverName over an open tunnel and sends one
// request, returning the issuer the client saw and the response's body.
func tlsThrough(t *testing.T, h *transparentHarness, raw net.Conn, br *bufio.Reader, serverName string) (string, string) {
	t.Helper()
	cfg := h.clientTLS.Clone()
	cfg.ServerName = serverName
	if serverName != "api.example.com" {
		// The upstream's certificate names only api.example.com.
		cfg.InsecureSkipVerify = true
	}
	tc := tls.Client(&bufferedConn{Conn: raw, r: br}, cfg)
	_ = tc.SetDeadline(time.Now().Add(5 * time.Second))
	if err := tc.Handshake(); err != nil {
		t.Fatalf("TLS for %s through the tunnel: %v", serverName, err)
	}
	issuer := tc.ConnectionState().PeerCertificates[0].Issuer.CommonName
	if _, err := io.WriteString(tc, "GET /v1/user HTTP/1.1\r\nHost: "+serverName+"\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tc), nil)
	if err != nil {
		t.Fatalf("response through the tunnel: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	return issuer, string(got)
}

// A client that starts TLS for a host with a credential gets the credential
// whenever it starts. One that sends its ClientHello with the connection, as
// a TLS client does, is decided before the broker dials anything; one that
// waits past the grace gets it too, over the dial that waited for a greeting
// first. Each case sets the grace so that which comes first is the case's,
// not the scheduler's: at 100 ms a stalled test was late for its own "at
// once" and saw the grace's dial (w6/m1172/t005).
func TestTransparentUnnamedClientHelloGetsTheCredentialWheneverItComes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		grace time.Duration
		late  bool
	}{
		{"at once", time.Hour, false},
		{"after the grace", time.Millisecond, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTransparentHarness(t, allowAllPolicy, []sandbox.BrokerCredential{headerCred("c1")}, func(b *Broker) {
				b.ServerFirstGrace = tc.grace
			})
			status, body, raw, br := h.connect(t, transparentDst, envoyHeaders(transparentDst))
			if status != http.StatusOK {
				t.Fatalf("CONNECT = %d %q, want 200", status, body)
			}
			if tc.late {
				// The grace's dial, for a server that speaks first, before the client does.
				if addr := h.dialed(t); addr != transparentDst {
					t.Fatalf("the grace's dial went to %s, want the original destination %s", addr, transparentDst)
				}
			}
			issuer, got := tlsThrough(t, h, raw, br, "api.example.com")
			if issuer != "bex-sandbox-broker-ca" || got != "ok /v1/user" {
				t.Fatalf("issuer %q, body %q; want the Broker CA's leaf and the upstream's answer", issuer, got)
			}
			if token := (<-h.upstream).Get("X-Qa-Token"); token != "Bearer fixture-c1" {
				t.Fatalf("upstream X-Qa-Token = %q, want the credential", token)
			}
			if addr := h.dialed(t); addr != transparentDst {
				t.Fatalf("the terminated connection's dial went to %s, want the original destination %s", addr, transparentDst)
			}
			h.noDial(t)
			if n := h.requests(t, entryTransparent, outcomeInjected, 1); n != 1 {
				t.Fatalf("transparent injected requests = %v, want 1", n)
			}
		})
	}
}

// A ClientHello for a host without a credential, and a client whose first
// bytes are no TLS at all, pass through with every byte the broker read.
func TestTransparentUnnamedPassesThroughWhatItDoesNotTerminate(t *testing.T) {
	h := newTransparentHarness(t, allowAllPolicy, []sandbox.BrokerCredential{headerCred("c1")}, nil)
	status, body, raw, br := h.connect(t, transparentDst, envoyHeaders(transparentDst))
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d %q, want 200", status, body)
	}
	issuer, got := tlsThrough(t, h, raw, br, "other.example.com")
	if issuer != "upstream-test-ca" || got != "ok /v1/user" {
		t.Fatalf("issuer %q, body %q; want the upstream's own certificate and answer", issuer, got)
	}
	if n := h.requests(t, entryTransparent, outcomePassthrough, 1); n != 1 {
		t.Fatalf("transparent passthrough requests = %v, want 1", n)
	}

	// The upstream answers a moment later, once every reader of the
	// connection waits: the answer must reach the client whole.
	echo := newTransparentHarness(t, allowAllPolicy, []sandbox.BrokerCredential{headerCred("c1")}, func(b *Broker) {
		b.Dial = func(context.Context, string, string) (net.Conn, error) {
			upstream, server := net.Pipe()
			go func() {
				defer server.Close()
				line, err := bufio.NewReader(server).ReadString('\n')
				if err != nil {
					return
				}
				time.Sleep(50 * time.Millisecond)
				_, _ = io.WriteString(server, line)
			}()
			return upstream, nil
		}
	})
	status, body, raw, br = echo.connect(t, transparentDst, envoyHeaders(transparentDst))
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d %q, want 200", status, body)
	}
	if _, err := io.WriteString(raw, "SSH-2.0-client\r\n"); err != nil {
		t.Fatal(err)
	}
	_ = raw.SetReadDeadline(time.Now().Add(5 * time.Second))
	if line, err := br.ReadString('\n'); err != nil || line != "SSH-2.0-client\r\n" {
		t.Fatalf("echo of a client that speaks first = %q, %v", line, err)
	}
}

// Under allow-list a connection must name a listed host, so one that arrives
// naming an address is refused before anything is dialed.
func TestTransparentUnnamedIsRefusedUnderAllowList(t *testing.T) {
	list := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowList, Rules: []sandbox.NetworkPolicyRule{{Domain: "api.example.com"}}}
	h := newTransparentHarness(t, list, []sandbox.BrokerCredential{headerCred("c1")}, nil)
	status, body, _, _ := h.connect(t, transparentDst, envoyHeaders(transparentDst))
	if status != http.StatusForbidden || !strings.Contains(body, "networkPolicy") {
		t.Fatalf("allow-list CONNECT %s = %d %q, want 403 by networkPolicy", transparentDst, status, body)
	}
	h.noDial(t)
}

// clientHelloHost reads the host a ClientHello names and every byte it read,
// and reads no host from bytes that are no ClientHello.
func TestClientHelloHost(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	go func() {
		_ = tls.Client(client, &tls.Config{ServerName: "API.Example.com.", InsecureSkipVerify: true}).Handshake()
	}()
	host, read := clientHelloHost(server, server)
	if host != "api.example.com" {
		t.Fatalf("host = %q, want api.example.com", host)
	}
	if len(read) < 5 || read[0] != 22 {
		t.Fatalf("read %d bytes starting %v, want the ClientHello record", len(read), read[:min(len(read), 5)])
	}

	notTLS := strings.NewReader("SSH-2.0-client\r\n")
	host, read = clientHelloHost(server, notTLS)
	if host != "" || !strings.HasPrefix("SSH-2.0-client\r\n", string(read)) || len(read) == 0 {
		t.Fatalf("non-TLS bytes = host %q, read %q; want no host and the bytes read", host, read)
	}
}
