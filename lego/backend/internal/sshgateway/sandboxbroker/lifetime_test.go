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

// The tests in this file pin w8-routine/445: neither the passthrough tunnel
// nor a terminated (credentialed) connection has a lifetime of its own, as
// direct egress has none, and a request ends when its sandbox hangs up.

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// A download of more than an hour reaches the sandbox whole, through the
// passthrough and through a terminated connection alike. The bubble's clock
// makes the hour instant; before w8-routine/445 the terminated connection
// closed at 1 h, with the download's last minute still to come.
func TestBrokerDownloadRunsPastAnHour(t *testing.T) {
	for _, tc := range []struct {
		name   string
		creds  []sandbox.BrokerCredential
		issuer string
	}{
		{"passthrough", nil, "upstream-test-ca"},
		{"terminated", []sandbox.BrokerCredential{headerCred("qa-h", "/anything/h/**")}, "bex-sandbox-broker-ca"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				issuer, took := slowDownload(t, tc.creds, 62, time.Minute)
				if issuer != tc.issuer {
					t.Fatalf("sandbox saw a certificate from %q, want %q", issuer, tc.issuer)
				}
				if took < time.Hour {
					t.Fatalf("download took %s, want past an hour", took)
				}
			})
		})
	}
}

// slowDownload fetches a download of chunks, gap apart, through an in-memory
// broker as a sandbox HTTP/1.1 client does: after its request it sends nothing
// while the body arrives. It fails the test unless every chunk arrives, and
// returns who issued the certificate the sandbox saw and how long the download
// took. It must run in a synctest bubble.
func slowDownload(t *testing.T, creds []sandbox.BrokerCredential, chunks int, gap time.Duration) (issuer string, took time.Duration) {
	t.Helper()
	conn := pipeTunnel(t, creds, func(upstream net.Conn) {
		gatewaytest.SlowDownload(upstream, chunks, gap)
	})
	// A cut download leaves the upstream between chunks: let the gap pass
	// once the sandbox has gone, so it sees the hang-up.
	t.Cleanup(func() { time.Sleep(2 * gap) })
	defer conn.NetConn().Close()
	start := time.Now()
	if _, err := io.WriteString(conn, "GET /anything/h/download HTTP/1.1\r\nHost: api.example.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	took = time.Since(start)
	if got := strings.Count(string(body), "chunk-"); err != nil || got != chunks {
		t.Fatalf("download ended after %s with %d of %d chunks: %v", took, got, chunks, err)
	}
	return conn.ConnectionState().PeerCertificates[0].Issuer.CommonName, took
}

// pipeTunnel runs a broker for api.example.com in memory and returns a
// sandbox's TLS connection through CONNECT api.example.com:443. creds decide
// whether the broker terminates the connection; every dial reaches
// serveUpstream over TLS.
func pipeTunnel(t *testing.T, creds []sandbox.BrokerCredential, serveUpstream func(net.Conn)) *tls.Conn {
	t.Helper()
	ca := newUpstreamCA(t)
	leaf := ca.leaf(t, 701, []string{"api.example.com"})
	b, clientTLS := testBroker(t, ca, creds, func(context.Context, string, string) (net.Conn, error) {
		brokerSide, upstreamSide := net.Pipe()
		go serveUpstream(tls.Server(upstreamSide, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{leaf}}))
		return brokerSide, nil
	})
	status, raw := pipeConnect(t, b)
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d, want 200", status)
	}
	clientTLS.ServerName = "api.example.com"
	conn := tls.Client(raw, clientTLS)
	if err := conn.Handshake(); err != nil {
		t.Fatalf("handshake through the broker: %v", err)
	}
	return conn
}

// pipeConnect sends CONNECT api.example.com:443 to b's proxy entry over an
// in-memory pipe and returns the broker's answer and the tunnel.
func pipeConnect(t *testing.T, b *Broker) (int, net.Conn) {
	t.Helper()
	connect := httptest.NewRequest(http.MethodConnect, "api.example.com:443", nil)
	connect.RemoteAddr = "127.0.0.1:40000"
	raw := gatewaytest.ServePipe(b.Handler(), connect)
	br := bufio.NewReader(raw)
	resp, err := http.ReadResponse(br, connect)
	if err != nil {
		t.Fatalf("CONNECT: %v", err)
	}
	return resp.StatusCode, &bufferedConn{Conn: raw, r: br}
}

// A request whose sandbox goes away while the upstream is still silent ends
// at once, within the idle timeout, and the upstream sees the hang-up; while
// the sandbox stays, the request waits. Over HTTP/1.1 the broker reads ahead
// on the sandbox's side once the request body is in; before w8-routine/445
// nothing did, and only the connection's 1-hour lifetime ended the request.
// Over h2 the server cancels the streams of a connection that ends. Each
// request follows another on the same connection, as a client's keep-alive
// sends it.
func TestBrokerMITMEndsARequestWhoseSandboxHangsUp(t *testing.T) {
	const idle = 2 * time.Second
	received := make(chan string, 1)
	hungUp := make(chan struct{}, 4)
	testDone := make(chan struct{})
	h := newForwardHarness(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/inj/quick" {
			_, _ = io.WriteString(w, "quick")
			return
		}
		received <- r.Method + " " + r.URL.Path + " " + string(body) + " " + r.Header.Get("X-Qa-Token")
		select {
		case <-r.Context().Done():
			hungUp <- struct{}{}
		case <-testDone:
		}
	}), false, []sandbox.BrokerCredential{headerCred("qa-h", "/inj/**")}, func(b *Broker) {
		b.IdleTimeout = idle
	})
	t.Cleanup(func() { close(testDone) }) // registered after the servers, so it runs before they close
	awaitHangUp := func(t *testing.T, sandboxConn net.Conn, want string) {
		t.Helper()
		select {
		case got := <-received:
			if got != want {
				t.Fatalf("upstream received %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the request never reached the upstream")
		}
		select {
		case <-hungUp:
			t.Fatal("the request ended while its sandbox was still there")
		case <-time.After(idle / 4):
		}
		_ = sandboxConn.Close()
		select {
		case <-hungUp:
		case <-time.After(idle):
			t.Fatalf("the upstream was still waited on %s after the sandbox hung up", idle)
		}
	}

	for _, tc := range []struct{ name, request, want string }{
		{"GET", "GET /inj/get HTTP/1.1\r\nHost: api.example.com\r\n\r\n", "GET /inj/get  Bearer fixture-qa-h"},
		{"POST", "POST /inj/post HTTP/1.1\r\nHost: api.example.com\r\nContent-Length: 4\r\n\r\nbody", "POST /inj/post body Bearer fixture-qa-h"},
		{"chunked POST", "POST /inj/chunked HTTP/1.1\r\nHost: api.example.com\r\nTransfer-Encoding: chunked\r\n\r\n4\r\nbody\r\n0\r\n\r\n", "POST /inj/chunked body Bearer fixture-qa-h"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := h.tunnel(t)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(conn, "GET /inj/quick HTTP/1.1\r\nHost: api.example.com\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			if body, _ := io.ReadAll(resp.Body); string(body) != "quick" {
				t.Fatalf("first request on the connection: %d %q", resp.StatusCode, body)
			}
			if _, err := io.WriteString(conn, tc.request); err != nil {
				t.Fatal(err)
			}
			// The sandbox goes away without a TLS close_notify, as a process
			// that exits does.
			awaitHangUp(t, conn.NetConn(), tc.want)
		})
	}

	t.Run("h2", func(t *testing.T) {
		conn, err := h.tunnel(t, "h2")
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Transport: &http.Transport{
			ForceAttemptHTTP2: true,
			DialTLSContext:    func(context.Context, string, string) (net.Conn, error) { return conn, nil },
		}}
		resp, err := client.Get("https://api.example.com/inj/quick")
		if err != nil {
			t.Fatal(err)
		}
		if body, _ := io.ReadAll(resp.Body); string(body) != "quick" {
			t.Fatalf("first request on the connection: %d %q", resp.StatusCode, body)
		}
		_ = resp.Body.Close()
		done := make(chan struct{})
		go func() {
			defer close(done)
			if resp, err := client.Get("https://api.example.com/inj/h2"); err == nil {
				_ = resp.Body.Close()
			}
		}()
		awaitHangUp(t, conn.NetConn(), "GET /inj/h2  Bearer fixture-qa-h")
		<-done
	})
}

// The read-ahead that notices a hang-up keeps what it reads: requests the
// sandbox pipelines behind a slow one are answered, in order.
func TestBrokerMITMAnswersPipelinedRequests(t *testing.T) {
	h := newForwardHarness(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inj/slow" {
			time.Sleep(200 * time.Millisecond)
		}
		_, _ = io.WriteString(w, r.URL.Path+" "+r.Header.Get("X-Qa-Token"))
	}), false, []sandbox.BrokerCredential{headerCred("qa-h", "/inj/**")}, nil)
	conn, err := h.tunnel(t)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, "GET /inj/slow HTTP/1.1\r\nHost: api.example.com\r\n\r\n"+
		"POST /inj/next HTTP/1.1\r\nHost: api.example.com\r\nContent-Length: 2\r\n\r\nhi"+
		"GET /inj/last HTTP/1.1\r\nHost: api.example.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	for _, want := range []string{"/inj/slow Bearer fixture-qa-h", "/inj/next Bearer fixture-qa-h", "/inj/last Bearer fixture-qa-h"} {
		resp, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatalf("waiting for %q: %v", want, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != want {
			t.Fatalf("pipelined response = %d %q, want 200 %q", resp.StatusCode, body, want)
		}
	}
}
