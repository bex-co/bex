// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_client_ip_headers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// callersSubmitKeys is submitKeyHeader as a caller may send it, in each
// spelling a framework could read as the same field.
func callersSubmitKeys() http.Header {
	return http.Header{
		"X-Bex-Submit-Rate-Limit-Key": {"198.51.100.99", "198.51.100.98"},
		"X_bex_submit_rate_limit_key": {"198.51.100.97"},
		"X.bex.submit.rate.limit.key": {"198.51.100.96"},
		"X-Bex.submit_rate-Limit.key": {"198.51.100.95"},
	}
}

// throughSanitizer sends one request through the entrypoint's sanitizer and
// then route, and returns the header the route's service reads.
func throughSanitizer(t *testing.T, route func(http.Handler) http.Handler, peer string, header http.Header) http.Header {
	t.Helper()
	var seen http.Header
	h, err := New(context.Background(), route(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
	})), CreateConfig(), "client-ip-headers")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "https://auth.bex.co/self-service/login", nil)
	r.RemoteAddr = peer
	r.Header = header
	h.ServeHTTP(httptest.NewRecorder(), r)
	return seen
}

// A submit to Kratos is counted under its client's IPv4 address or IPv6 /64,
// whatever key the caller sends, and True-Client-IP keeps the whole address.
func TestSubmitKey(t *testing.T) {
	route := func(next http.Handler) http.Handler {
		h, err := New(context.Background(), next, &Config{SubmitRateLimitKey: true}, "submit-key")
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	for _, tc := range []struct{ name, peer, claimed, client, key string }{
		{"an IPv4 client", "198.51.100.20:51234", "", "198.51.100.20", "198.51.100.20"},
		{"its neighbour", "198.51.100.21:51234", "", "198.51.100.21", "198.51.100.21"},
		{"an IPv4-mapped client", "[::ffff:198.51.100.20]:443", "", "198.51.100.20", "198.51.100.20"},
		{"an IPv6 client", "[2001:db8:1:2::1]:443", "", "2001:db8:1:2::1", "2001:db8:1:2::/64"},
		{"the far end of its /64", "[2001:db8:1:2:ffff:ffff:ffff:ffff]:443", "", "2001:db8:1:2:ffff:ffff:ffff:ffff", "2001:db8:1:2::/64"},
		{"the next /64", "[2001:db8:1:3::1]:443", "", "2001:db8:1:3::1", "2001:db8:1:3::/64"},
		{"an IPv6 client behind Cloudflare", "172.70.1.2:443", "2001:db8:1:2::66", "2001:db8:1:2::66", "2001:db8:1:2::/64"},
		{"an IPv4 client behind Cloudflare", "172.70.1.2:443", "203.0.113.66", "203.0.113.66", "203.0.113.66"},
		{"a peer with no address", "@unix", "", "", ""},
	} {
		for _, header := range []http.Header{{}, callersSubmitKeys()} {
			sent := len(header)
			if tc.claimed != "" {
				header.Set("CF-Connecting-IP", tc.claimed)
			}
			seen := throughSanitizer(t, route, tc.peer, header)
			if got := seen.Get("True-Client-IP"); got != tc.client {
				t.Errorf("%s: True-Client-IP %q, want %q", tc.name, got, tc.client)
			}
			if got := seen.Get(submitKeyHeader); got != tc.key {
				t.Errorf("%s, %d keys sent: counted under %q, want %q", tc.name, sent, got, tc.key)
			}
			if keys := submitKeys(seen); (tc.key == "" && keys != 0) || (tc.key != "" && keys != 1) {
				t.Errorf("%s, %d keys sent: Kratos read %d keys in %v", tc.name, sent, keys, seen)
			}
		}
	}
}

// Every other route's app reads no key, its caller's included.
func TestSubmitKeyReachesNoApp(t *testing.T) {
	other := func(next http.Handler) http.Handler { return next }
	for _, header := range []http.Header{{}, callersSubmitKeys()} {
		header.Set("X.Custom.App", "kept")
		sent := len(header) - 1
		seen := throughSanitizer(t, other, "[2001:db8:1:2::1]:443", header)
		if keys := submitKeys(seen); keys != 0 {
			t.Errorf("%d keys sent: the app read %d in %v", sent, keys, seen)
		}
		if got := seen.Get("X.Custom.App"); got != "kept" {
			t.Errorf("the app read X.Custom.App %q, want its caller's", got)
		}
	}
}

// submitKeys counts the values of submitKeyHeader in h, in any spelling.
func submitKeys(h http.Header) int {
	n := 0
	fold := strings.NewReplacer("_", "-", ".", "-")
	for name, values := range h {
		if strings.EqualFold(fold.Replace(name), submitKeyHeader) {
			n += len(values)
		}
	}
	return n
}
