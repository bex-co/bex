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

	blocked := []string{
		"https://localhost/v2/",
		"https://127.0.0.1/v2/",
		"https://10.0.0.1/v2/",
		"https://169.254.169.254/v2/",
		"https://100.64.0.1/v2/",
		"https://[fe80::1]/v2/",
		"https://[fd00::1]/v2/",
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
