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

// The tests in this file pin the proxy entry's half of an allow-list
// (ADR122 D6 item 7): a tunnel carries TLS to a server name on the list, as
// the sandbox's direct connection does, while an allow-all sandbox's carries
// any bytes.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

var allowListPolicy = sandbox.NetworkPolicy{
	Default: sandbox.NetworkPolicyAllowList,
	Rules: []sandbox.NetworkPolicyRule{
		{Domain: "api.example.com", Protocol: sandbox.NetworkPolicyProtocolHTTPS},
		{Domain: "*.wild.example.com", Protocol: sandbox.NetworkPolicyProtocolHTTPS},
	},
}

// policyBroker is a broker for a sandbox under policy with no credential,
// whose every dial reaches serveUpstream over an in-memory pipe, and the
// registry that counts its requests.
func policyBroker(t *testing.T, ca *upstreamCA, policy sandbox.NetworkPolicy, serveUpstream func(net.Conn)) (*Broker, *prometheus.Registry) {
	t.Helper()
	b, _ := testBroker(t, ca, nil, func(context.Context, string, string) (net.Conn, error) {
		brokerSide, upstreamSide := net.Pipe()
		go serveUpstream(upstreamSide)
		return brokerSide, nil
	})
	b.API = &staticLookupClient{resp: sandbox.BrokerLookupResponse{
		WorkspaceID: "tea-1", SandboxID: "sbx-1", SandboxGroupID: "sbg-1", NetworkPolicy: policy,
	}}
	registry := prometheus.NewRegistry()
	b.Metrics = sshgateway.NewMetrics(registry)
	return b, registry
}

// clientHello is the record a TLS client for serverName sends first; with ""
// it names no server.
func clientHello(t *testing.T, serverName string) []byte {
	t.Helper()
	client, server := net.Pipe()
	defer server.Close()
	go func() {
		defer client.Close()
		_ = tls.Client(client, &tls.Config{ServerName: serverName, InsecureSkipVerify: true}).Handshake()
	}()
	record := make([]byte, 5)
	if _, err := io.ReadFull(server, record); err != nil {
		t.Fatal(err)
	}
	record = append(record, make([]byte, binary.BigEndian.Uint16(record[3:]))...)
	if _, err := io.ReadFull(server, record[5:]); err != nil {
		t.Fatal(err)
	}
	return record
}

// sentTunnel is what became of a tunnel whose client sent some bytes and then
// waited for it to close.
type sentTunnel struct {
	received       []byte        // by the upstream
	open           time.Duration // until it closed
	denied, passed float64       // requests counted
}

// sendThrough sends sends through CONNECT api.example.com:443 under policy. It
// must run in a synctest bubble.
func sendThrough(t *testing.T, policy sandbox.NetworkPolicy, sends []byte) sentTunnel {
	t.Helper()
	received := make(chan []byte, 1)
	b, registry := policyBroker(t, newUpstreamCA(t), policy, func(conn net.Conn) {
		all, _ := io.ReadAll(conn)
		received <- all
	})
	status, conn := pipeConnect(t, b)
	if status != http.StatusOK {
		t.Fatalf("CONNECT to a listed host = %d, want 200", status)
	}
	defer conn.Close()
	start := time.Now()
	if len(sends) > 0 {
		// The broker may hang up before it has read every byte.
		if _, err := conn.Write(sends); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
	}
	if answer, err := io.ReadAll(conn); err != nil || len(answer) != 0 {
		t.Fatalf("the tunnel answered %q, %v; want it closed", answer, err)
	}
	return sentTunnel{
		open:     time.Since(start),
		received: <-received,
		denied:   requestCount(t, registry, entryProxy, outcomeDenied),
		passed:   requestCount(t, registry, entryProxy, outcomePassthrough),
	}
}

// Under allow-list a tunnel whose client does not name a listed server in a
// TLS ClientHello closes, at once or when the wait for a ClientHello ends,
// and its upstream has been sent nothing. Under allow-all the same bytes
// reach the upstream as they are.
func TestBrokerAllowListTunnelNeedsAListedServerName(t *testing.T) {
	unlisted := clientHello(t, "other.example.net")
	for _, tc := range []struct {
		name  string
		sends []byte
		wait  time.Duration
	}{
		{"a server name off the list", unlisted, 0},
		{"a wildcard's apex", clientHello(t, "wild.example.com"), 0},
		{"no server name", clientHello(t, ""), 0},
		{"SSH", []byte("SSH-2.0-client\r\n"), 0},
		{"plain HTTP", []byte("GET / HTTP/1.1\r\nHost: api.example.com\r\n\r\n"), 0},
		{"part of a ClientHello", unlisted[:len(unlisted)/2], allowListHelloTimeout},
		{"nothing", nil, allowListHelloTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := sendThrough(t, allowListPolicy, tc.sends)
				if len(got.received) != 0 || got.open != tc.wait {
					t.Fatalf("allow-list: the upstream received %q and the tunnel closed after %s; want nothing, after %s", got.received, got.open, tc.wait)
				}
				if got.denied != 1 || got.passed != 0 {
					t.Fatalf("allow-list: %v denied and %v passed through, want 1 and 0", got.denied, got.passed)
				}
				got = sendThrough(t, allowAllPolicy, tc.sends)
				if !bytes.Equal(got.received, tc.sends) || got.denied != 0 || got.passed != 1 {
					t.Fatalf("allow-all: the upstream received %q (%v denied, %v passed through); want the client's %q", got.received, got.denied, got.passed, tc.sends)
				}
			})
		})
	}
}

// chunkedConn writes at most size bytes at a time.
type chunkedConn struct {
	net.Conn
	size int
}

func (c *chunkedConn) Write(p []byte) (int, error) {
	n := 0
	for chunk := range slices.Chunk(p, c.size) {
		wrote, err := c.Conn.Write(chunk)
		n += wrote
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// A tunnel to any listed server name passes through whole, with the
// upstream's own certificate, however many writes its ClientHello takes and
// however long the client is quiet afterwards.
func TestBrokerAllowListTunnelPassesAListedServerName(t *testing.T) {
	for _, serverName := range []string{"api.example.com", "API.Example.com", "a.wild.example.com"} {
		t.Run(serverName, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ca := newUpstreamCA(t)
				leaf := ca.leaf(t, 702, []string{"api.example.com", "a.wild.example.com"})
				b, registry := policyBroker(t, ca, allowListPolicy, func(conn net.Conn) {
					echo := tls.Server(conn, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{leaf}})
					defer echo.Close()
					_, _ = io.Copy(echo, echo)
				})
				status, raw := pipeConnect(t, b)
				if status != http.StatusOK {
					t.Fatalf("CONNECT to a listed host = %d, want 200", status)
				}
				defer raw.Close()
				conn := tls.Client(&chunkedConn{Conn: raw, size: 7}, &tls.Config{ServerName: serverName, RootCAs: ca.pool})
				br := bufio.NewReader(conn)
				for _, line := range []string{"at once\n", "after the wait for a ClientHello\n"} {
					if _, err := io.WriteString(conn, line); err != nil {
						t.Fatalf("write %q: %v", line, err)
					}
					if got, err := br.ReadString('\n'); err != nil || got != line {
						t.Fatalf("echo = %q, %v; want %q", got, err, line)
					}
					time.Sleep(2 * allowListHelloTimeout)
				}
				if issuer := conn.ConnectionState().PeerCertificates[0].Issuer.CommonName; issuer != "upstream-test-ca" {
					t.Fatalf("issuer = %q, want the upstream's own certificate", issuer)
				}
				if denied, passed := requestCount(t, registry, entryProxy, outcomeDenied), requestCount(t, registry, entryProxy, outcomePassthrough); denied != 0 || passed != 1 {
					t.Fatalf("%v denied and %v passed through, want 0 and 1", denied, passed)
				}
			})
		})
	}
}

// The upstream is dialed before the CONNECT is answered, so a listed host
// that cannot be reached is a 502 and not a tunnel that closes.
func TestBrokerAllowListAnswersAFailedDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, registry := policyBroker(t, newUpstreamCA(t), allowListPolicy, nil)
		b.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("connection refused") }
		status, conn := pipeConnect(t, b)
		defer conn.Close()
		if status != http.StatusBadGateway {
			t.Fatalf("CONNECT to an unreachable listed host = %d, want 502", status)
		}
		if n := requestCount(t, registry, entryProxy, outcomeError); n != 1 {
			t.Fatalf("%v requests counted as errors, want 1", n)
		}
	})
}
