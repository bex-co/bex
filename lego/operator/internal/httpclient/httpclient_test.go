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

package httpclient

import (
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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

const testDeadline = 80 * time.Millisecond

func TestStalledConnectReleasesCaller(t *testing.T) {
	client := New(testDeadline)
	transport := client.Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	started := time.Now()
	_, err := client.Get("http://stalled.invalid")
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("stalled connect err=%v elapsed=%s", err, time.Since(started))
	}
}

func TestStalledTLSHandshakeReleasesCaller(t *testing.T) {
	client := New(testDeadline)
	transport := client.Transport.(*http.Transport)
	transport.Proxy = nil
	transport.DialTLSContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	started := time.Now()
	_, err := client.Get("https://stalled.invalid")
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("stalled TLS handshake err=%v elapsed=%s", err, time.Since(started))
	}
}

func TestStalledResponseHeaderReleasesCaller(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	client := New(testDeadline)
	started := time.Now()
	_, err := client.Get(server.URL)
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("stalled header err=%v elapsed=%s", err, time.Since(started))
	}
}

func TestStalledBodyAndCancellationReleaseCaller(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	client := New(testDeadline)
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	started := time.Now()
	_, err = ReadAll(resp.Body)
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("stalled body err=%v elapsed=%s", err, time.Since(started))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	_, err = Shared.Do(req)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request = %v, want context.Canceled", err)
	}
}

func TestReadAllBoundsResponseBody(t *testing.T) {
	_, err := ReadAll(strings.NewReader(strings.Repeat("x", MaxBodyBytes+1)))
	if err == nil {
		t.Fatal("oversized body was accepted")
	}
}

func TestNewExternalRegistryClientUnsetStaysDirect(t *testing.T) {
	client, err := NewExternalRegistryClient(RequestTimeout, "", "")
	if err != nil {
		t.Fatalf("NewExternalRegistryClient(\"\") = %v", err)
	}
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("unset proxy returned %T, want *http.Transport", client.Transport)
	}
	if tr.Proxy != nil {
		t.Fatal("unset proxy must keep Proxy == nil")
	}
}

// With no proxy the client reaches public addresses only, except the
// platform's own registry, by the name and port it is configured under.
func TestNewExternalRegistryClientUnsetDialsPublicAddressesOnly(t *testing.T) {
	hits := 0
	platform := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer platform.Close()
	platformAddress := platform.Listener.Addr().String()
	_, platformPort, err := net.SplitHostPort(platformAddress)
	if err != nil {
		t.Fatal(err)
	}
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer other.Close()

	for _, platformRegistry := range []string{"", platformAddress} {
		client, err := NewExternalRegistryClient(RequestTimeout, "", platformRegistry)
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{
			other.URL,
			"http://localhost:" + platformPort, // the platform registry's address under another name
			"https://127.0.0.1/v2/",
			"https://10.0.0.1/v2/",
			"https://[fd00::1]/v2/",
			"https://169.254.169.254/v2/",
		} {
			if _, err := client.Get(target); !errors.Is(err, netutil.ErrBlockedAddress) {
				t.Errorf("platform registry %q: GET %s = %v, want ErrBlockedAddress", platformRegistry, target, err)
			}
		}
		if hits != 0 {
			t.Fatalf("platform registry %q: %d refused requests reached a server", platformRegistry, hits)
		}

		resp, err := client.Get(platform.URL)
		if platformRegistry == "" {
			if !errors.Is(err, netutil.ErrBlockedAddress) {
				t.Errorf("no platform registry: GET %s = %v, want ErrBlockedAddress", platform.URL, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("GET the platform registry: %v", err)
		}
		_ = resp.Body.Close()
	}
}

func TestNewExternalRegistryClientRejectsMalformedURL(t *testing.T) {
	for _, bad := range []string{"https://proxy:3128", "http://user:pass@proxy:3128", "http://proxy:3128/path", "not-a-url"} {
		if _, err := NewExternalRegistryClient(RequestTimeout, bad, ""); err == nil {
			t.Errorf("NewExternalRegistryClient(%q) succeeded, want error", bad)
		}
	}
}

func TestNewExternalRegistryClientRoutesViaConnectProxy(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok-through-proxy")
	}))
	defer upstream.Close()
	upURL, _ := url.Parse(upstream.URL)
	upPort, _ := strconv.Atoi(upURL.Port())

	var seenConnect string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		seenConnect = r.Host
		if strings.HasPrefix(r.Host, "blocked.") {
			w.Header().Set(netutil.ProxyErrorHeader, netutil.ProxyErrorBlockedAddress)
			http.Error(w, "blocked", http.StatusForbidden)
			return
		}
		upConn, err := net.DialTimeout("tcp", upURL.Host, 2*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hj := w.(http.Hijacker)
		clientConn, _, err := hj.Hijack()
		if err != nil {
			_ = upConn.Close()
			return
		}
		_, _ = io.WriteString(clientConn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go func() {
			_, _ = io.Copy(upConn, clientConn)
			_ = upConn.Close()
		}()
		_, _ = io.Copy(clientConn, upConn)
		_ = clientConn.Close()
	}))
	defer proxy.Close()

	// Exercise the real NewExternalRegistryClient wiring and then trust the
	// local httptest CA so TLS verification passes end-to-end.
	client, err := NewExternalRegistryClient(RequestTimeout, proxy.URL, "")
	if err != nil {
		t.Fatalf("NewExternalRegistryClient: %v", err)
	}
	// Verify client-side literal private/metadata refusal before any CONNECT.
	if _, err := client.Get("https://169.254.169.254/v2/"); !errors.Is(err, netutil.ErrBlockedAddress) {
		t.Fatalf("metadata target err = %v, want ErrBlockedAddress", err)
	}
	// Verify proxy-side blocked-address header propagates as ErrBlockedAddress.
	if _, err := client.Get("https://blocked.example.test:443/v2/"); !errors.Is(err, netutil.ErrBlockedAddress) {
		t.Fatalf("blocked target err = %v, want ErrBlockedAddress", err)
	}

	// Build with upstream's TLS root CA to verify full CONNECT TLS round-trip.
	proxyURL, _ := url.Parse(proxy.URL)
	baseTr := upstream.Client().Transport.(*http.Transport).Clone()
	baseTr.TLSClientConfig = &tls.Config{
		RootCAs:    baseTr.TLSClientConfig.RootCAs,
		ServerName: "127.0.0.1",
	}
	tlsClient := &http.Client{
		Transport: netutil.NewGuardedProxyTransport(baseTr, proxyURL, 2*time.Second),
		Timeout:   RequestTimeout,
	}
	resp, err := tlsClient.Get("https://registry.example.test:" + strconv.Itoa(upPort) + "/v2/")
	if err != nil {
		t.Fatalf("GET via CONNECT proxy: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "ok-through-proxy" {
		t.Fatalf("body = %q, want ok-through-proxy", body)
	}
	if seenConnect != "registry.example.test:"+strconv.Itoa(upPort) {
		t.Fatalf("proxy saw CONNECT %q", seenConnect)
	}
}
