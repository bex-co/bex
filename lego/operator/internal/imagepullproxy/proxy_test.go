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

package imagepullproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

func TestHealthAndReadyz(t *testing.T) {
	p := New(Config{})
	srv := httptest.NewServer(p)
	defer srv.Close()

	for _, path := range []string{"/healthz", "/readyz"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, resp.StatusCode)
		}
	}

	p.StartDrain()
	resp, err := http.Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz draining: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz while draining = %d, want 503", resp.StatusCode)
	}

	// /healthz stays 200 while draining.
	resp, err = http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz draining: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz while draining = %d, want 200", resp.StatusCode)
	}
}

func TestRejectsNonConnectAndForwardHTTPRequests(t *testing.T) {
	p := New(Config{})
	srv := httptest.NewServer(p)
	defer srv.Close()

	proxyURL, _ := url.Parse(srv.URL)
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	// Plain HTTP forward-proxy request (GET http://example.com/healthz) must
	// NEVER match /healthz or be forwarded.
	resp, err := client.Get("http://example.com/healthz")
	if err != nil {
		t.Fatalf("GET via proxy: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("forward HTTP GET status = %d, want 405", resp.StatusCode)
	}

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodHead, http.MethodDelete} {
		req, _ := http.NewRequest(method, srv.URL+"/healthz", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d, want 405", method, resp.StatusCode)
		}
	}
}

func sendRawConnect(t *testing.T, proxyAddr, target string) *http.Response {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.WriteString(conn, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n"); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	req, _ := http.NewRequest(http.MethodConnect, "http://"+target, nil)
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatalf("read CONNECT response: %v", err)
	}
	return resp
}

func TestRejectsDisallowedPortsAndPrivateAddresses(t *testing.T) {
	p := New(Config{})
	srv := httptest.NewServer(p)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	disallowedPorts := []string{
		"registry.example.com:80",
		"registry.example.com:25",
		"registry.example.com:587",
		"registry.example.com:22",
		"registry.example.com:5000",
		"registry.example.com:8443",
	}
	for _, target := range disallowedPorts {
		resp := sendRawConnect(t, addr, target)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, resp.StatusCode)
		}
		if got := resp.Header.Get(netutil.ProxyErrorHeader); got != netutil.ProxyErrorDisallowedPort {
			t.Errorf("CONNECT %s error header = %q, want %q", target, got, netutil.ProxyErrorDisallowedPort)
		}
	}

	blockedHosts := []string{
		"localhost:443",
		"127.0.0.1:443",
		"10.0.0.1:443",
		"172.16.0.1:443",
		"192.168.1.1:443",
		"100.64.0.1:443",
		"169.254.169.254:443",
		"0.0.0.1:443",
		"[::1]:443",
		"[fe80::1]:443",
		"[fd00::1]:443",
		"[::ffff:169.254.169.254]:443",
		"[64:ff9b::10.0.0.1]:443",
	}
	for _, target := range blockedHosts {
		resp := sendRawConnect(t, addr, target)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("CONNECT %s = %d, want 403", target, resp.StatusCode)
		}
		if got := resp.Header.Get(netutil.ProxyErrorHeader); got != netutil.ProxyErrorBlockedAddress {
			t.Errorf("CONNECT %s error header = %q, want %q", target, got, netutil.ProxyErrorBlockedAddress)
		}
	}
}

func TestRejectsDNSResolvingToPrivateAddress(t *testing.T) {
	p := New(Config{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, netutil.ErrBlockedAddress
		},
	})
	srv := httptest.NewServer(p)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	resp := sendRawConnect(t, addr, "rebind.attacker.example:443")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	if got := resp.Header.Get(netutil.ProxyErrorHeader); got != netutil.ProxyErrorBlockedAddress {
		t.Fatalf("header = %q, want %q", got, netutil.ProxyErrorBlockedAddress)
	}
}

func TestTLSPassthroughPreservesCredentialsEndToEnd(t *testing.T) {
	var seenAuth string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if seenAuth != "Basic dGVuYW50OnNlY3JldA==" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, "manifest-bytes")
	}))
	defer upstream.Close()

	upURL, _ := url.Parse(upstream.URL)
	upPort, _ := strconv.Atoi(upURL.Port())

	// Production uses netutil.SafeDialContext; here we inject a dialer to reach
	// the local httptest TLS listener while still verifying allowed-port checks
	// and verifying the proxy never terminates TLS or inspects HTTP headers.
	var dialedTarget string
	p := New(Config{
		AllowedPorts: map[int]struct{}{upPort: {}},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialedTarget = addr
			return (&net.Dialer{}).DialContext(ctx, network, upURL.Host)
		},
	})
	proxySrv := httptest.NewServer(p)
	defer proxySrv.Close()

	proxyURL, _ := url.Parse(proxySrv.URL)
	baseTr := upstream.Client().Transport.(*http.Transport).Clone()
	baseTr.TLSClientConfig = &tls.Config{
		RootCAs:    baseTr.TLSClientConfig.RootCAs,
		ServerName: "127.0.0.1",
	}
	tr := netutil.NewGuardedProxyTransport(baseTr, proxyURL, 2*time.Second)
	client := &http.Client{Transport: tr}

	// Use a public-looking hostname so client-side literal-IP guard admits it;
	// our test dialer routes it to upstream's TLS listener.
	req, _ := http.NewRequest(http.MethodGet, "https://registry.example.test:"+strconv.Itoa(upPort)+"/v2/app/manifests/latest", nil)
	req.Header.Set("Authorization", "Basic dGVuYW50OnNlY3JldA==")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request through CONNECT proxy: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK || string(body) != "manifest-bytes" {
		t.Fatalf("status=%d body=%q, want 200 manifest-bytes", resp.StatusCode, body)
	}
	if seenAuth != "Basic dGVuYW50OnNlY3JldA==" {
		t.Fatalf("upstream saw auth %q", seenAuth)
	}
	if dialedTarget != "registry.example.test:"+strconv.Itoa(upPort) {
		t.Fatalf("dialedTarget = %q", dialedTarget)
	}
	// Close pooled keep-alive connection and verify the tunnel goroutine exits
	// and releases its concurrency slot.
	client.CloseIdleConnections()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && p.ActiveTunnels() != 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if got := p.ActiveTunnels(); got != 0 {
		t.Fatalf("ActiveTunnels after close = %d, want 0", got)
	}
}

func TestConcurrencyLimitAndIdleTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	var accepted sync.WaitGroup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			go func(conn net.Conn) {
				defer accepted.Done()
				defer func() { _ = conn.Close() }()
				_, _ = io.Copy(io.Discard, conn)
			}(c)
		}
	}()

	p := New(Config{
		AllowedPorts:         map[int]struct{}{443: {}},
		MaxConcurrentTunnels: 1,
		IdleTimeout:          150 * time.Millisecond,
		MaxTunnelDuration:    time.Second,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, ln.Addr().String())
		},
	})
	srv := httptest.NewServer(p)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	// Open tunnel #1 and hold it idle.
	conn1, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn1.Close() }()
	_, _ = io.WriteString(conn1, "CONNECT registry.example.test:443 HTTP/1.1\r\nHost: registry.example.test:443\r\n\r\n")
	br1 := bufio.NewReader(conn1)
	req1, _ := http.NewRequest(http.MethodConnect, "http://registry.example.test:443", nil)
	resp1, err := http.ReadResponse(br1, req1)
	if err != nil || resp1.StatusCode != http.StatusOK {
		t.Fatalf("tunnel 1 CONNECT = %v, %v", resp1, err)
	}

	// Tunnel #2 must be rejected with 503 while tunnel #1 holds the sole slot.
	resp2 := sendRawConnect(t, addr, "registry.example.test:443")
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("tunnel 2 status = %d, want 503", resp2.StatusCode)
	}

	// Idle timeout closes tunnel #1 and releases the slot without leaking.
	buf := make([]byte, 1)
	_ = conn1.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn1.Read(buf); err == nil {
		t.Fatal("expected idle tunnel to close")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && p.ActiveTunnels() != 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if got := p.ActiveTunnels(); got != 0 {
		t.Fatalf("ActiveTunnels after idle close = %d, want 0", got)
	}
}

func TestParseAllowedPorts(t *testing.T) {
	ports, err := ParseAllowedPorts("")
	if err != nil || len(ports) != 1 {
		t.Fatalf("default ports = %v, %v", ports, err)
	}
	if _, ok := ports[443]; !ok {
		t.Fatalf("default ports missing 443: %v", ports)
	}
	ports, err = ParseAllowedPorts("443, 8443")
	if err != nil || len(ports) != 2 {
		t.Fatalf("multi ports = %v, %v", ports, err)
	}
	for _, bad := range []string{"0", "65536", "abc", "443,", ",443"} {
		if _, err := ParseAllowedPorts(bad); err == nil {
			t.Errorf("ParseAllowedPorts(%q) = nil, want error", bad)
		}
	}
}

func TestProxyReturnsBadGatewayOnUpstreamDialError(t *testing.T) {
	p := New(Config{
		DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
	})
	srv := httptest.NewServer(p)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	resp := sendRawConnect(t, addr, "registry.example.test:443")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", resp.StatusCode)
	}
}
