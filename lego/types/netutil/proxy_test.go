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

package netutil

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestParseHTTPProxyURL(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128", "http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128"},
		{"http://127.0.0.1:3128/", "http://127.0.0.1:3128"},
		{"http://proxy.internal", "http://proxy.internal"},
	}
	for _, tc := range valid {
		got, err := ParseHTTPProxyURL(tc.in)
		if err != nil {
			t.Errorf("ParseHTTPProxyURL(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if tc.want == "" {
			if got != nil {
				t.Errorf("ParseHTTPProxyURL(%q) = %v, want nil", tc.in, got)
			}
			continue
		}
		if got == nil || got.String() != tc.want {
			t.Errorf("ParseHTTPProxyURL(%q) = %v, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"https://proxy.internal:3128",
		"socks5://proxy.internal:1080",
		"http://user:pass@proxy.internal:3128",
		"http://proxy.internal:3128/path",
		"http://proxy.internal:3128?a=1",
		"http://proxy.internal:3128#frag",
		"http://:3128",
		"http://proxy.internal:99999",
		"proxy.internal:3128",
		"://bad",
	}
	for _, tc := range invalid {
		if got, err := ParseHTTPProxyURL(tc); err == nil {
			t.Errorf("ParseHTTPProxyURL(%q) = %v, want error", tc, got)
		}
	}
}

func TestValidateExternalProxyTarget(t *testing.T) {
	okReq, _ := http.NewRequest(http.MethodGet, "https://registry.example.com/v2/", nil)
	if err := ValidateExternalProxyTarget(okReq); err != nil {
		t.Fatalf("ValidateExternalProxyTarget(public https) = %v, want nil", err)
	}
	// A canonical public IP literal is not a legacy spelling.
	ipReq, _ := http.NewRequest(http.MethodGet, "https://8.8.8.8/v2/", nil)
	if err := ValidateExternalProxyTarget(ipReq); err != nil {
		t.Fatalf("ValidateExternalProxyTarget(public IP) = %v, want nil", err)
	}

	blocked := []string{
		"https://localhost/v2/",
		"https://127.0.0.1/v2/",
		"https://10.0.0.1/v2/",
		"https://169.254.169.254/v2/",
		"https://100.64.0.1/v2/",
		"https://[fe80::1]/v2/",
		"https://[fd00::1]/v2/",
		// The same literals in non-canonical inet_aton spellings.
		"https://127.1/v2/",
		"https://0177.0.0.0x1/v2/",
		"https://2852039166/v2/",
	}
	for _, raw := range blocked {
		req, _ := http.NewRequest(http.MethodGet, raw, nil)
		if err := ValidateExternalProxyTarget(req); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("ValidateExternalProxyTarget(%q) = %v, want ErrBlockedAddress", raw, err)
		}
	}

	httpReq, _ := http.NewRequest(http.MethodGet, "http://registry.example.com/v2/", nil)
	if err := ValidateExternalProxyTarget(httpReq); err == nil {
		t.Fatal("ValidateExternalProxyTarget(http) = nil, want error")
	}
}

func TestNewGuardedProxyTransportPropagatesBlockedAddress(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			t.Errorf("unexpected method %s", r.Method)
		}
		w.Header().Set(ProxyErrorHeader, ProxyErrorBlockedAddress)
		http.Error(w, "blocked", http.StatusForbidden)
	}))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	tr := NewGuardedProxyTransport(nil, proxyURL, 2*time.Second)
	req, _ := http.NewRequest(http.MethodGet, "https://rebound.example.test/v2/", nil)
	resp, err := tr.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("RoundTrip error = %v, want ErrBlockedAddress", err)
	}
}

// A proxy that nothing answers on, or that has no tunnel left, is told apart
// from a proxy that answered for its destination and from a direct dial that
// failed: only the first two say nothing about the destination.
func TestProxyFailed(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	answers := func(status int) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	through := func(raw string) http.RoundTripper {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return NewGuardedProxyTransport(nil, u, 2*time.Second)
	}
	for _, tc := range []struct {
		name   string
		tr     http.RoundTripper
		target string
		want   bool
	}{
		{"no proxy there", through(closed.URL), "https://registry.example.test/v2/", true},
		{"a proxy at capacity", through(answers(http.StatusServiceUnavailable)), "https://registry.example.test/v2/", true},
		{"the proxy could not reach the destination", through(answers(http.StatusBadGateway)), "https://registry.example.test/v2/", false},
		{"a direct dial refused", &http.Transport{}, closed.URL, false},
	} {
		resp, err := (&http.Client{Transport: tc.tr}).Get(tc.target)
		if err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s: the request succeeded", tc.name)
		}
		if got := ProxyFailed(err); got != tc.want {
			t.Errorf("%s: ProxyFailed(%v) = %v, want %v", tc.name, err, got, tc.want)
		}
	}
}

func TestProxyConnectErrorTranslatesDefinitiveRefusals(t *testing.T) {
	res := func(status int, header string) *http.Response {
		res := &http.Response{StatusCode: status, Header: http.Header{}}
		if header != "" {
			res.Header.Set(ProxyErrorHeader, header)
		}
		return res
	}
	for _, tc := range []struct {
		name string
		res  *http.Response
		want error
	}{
		{"blocked address", res(http.StatusForbidden, ProxyErrorBlockedAddress), ErrBlockedAddress},
		{"disallowed port", res(http.StatusForbidden, ProxyErrorDisallowedPort), ErrDisallowedPort},
		{"forbidden without header", res(http.StatusForbidden, ""), nil},
		{"forbidden with unknown header", res(http.StatusForbidden, "other"), nil},
		{"at capacity", res(http.StatusServiceUnavailable, ""), ErrProxyAtCapacity},
		{"bad gateway", res(http.StatusBadGateway, ProxyErrorDisallowedPort), nil},
		{"ok", res(http.StatusOK, ""), nil},
		{"nil response", nil, nil},
	} {
		if got := ProxyConnectError(tc.res); !errors.Is(got, tc.want) {
			t.Errorf("%s: ProxyConnectError = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got, want := ProxyConnectError(res(http.StatusForbidden, ProxyErrorDisallowedPort)), ErrBlockedAddress; errors.Is(got, want) {
		t.Errorf("disallowed port translated to %v, refusals must stay distinguishable", got)
	}
}

func TestNewGuardedProxyTransportPropagatesDisallowedPort(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			t.Errorf("unexpected method %s", r.Method)
		}
		w.Header().Set(ProxyErrorHeader, ProxyErrorDisallowedPort)
		http.Error(w, "target port is not allowed", http.StatusForbidden)
	}))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	tr := NewGuardedProxyTransport(nil, proxyURL, 2*time.Second)
	req, _ := http.NewRequest(http.MethodGet, "https://registry.example.test:8443/v2/", nil)
	resp, err := tr.RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, ErrDisallowedPort) {
		t.Fatalf("RoundTrip error = %v, want ErrDisallowedPort", err)
	}
	if errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("RoundTrip error = %v, a port refusal must not read as a blocked address", err)
	}
}
