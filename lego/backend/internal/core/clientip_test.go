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

package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mustTrustedProxies(t *testing.T, csv string) TrustedProxies {
	t.Helper()
	p, err := ParseTrustedProxies(csv)
	if err != nil {
		t.Fatalf("ParseTrustedProxies(%q): %v", csv, err)
	}
	return p
}

func TestParseTrustedProxies(t *testing.T) {
	if p, err := ParseTrustedProxies(""); err != nil || p != nil {
		t.Errorf("empty input: got (%v, %v), want (nil, nil)", p, err)
	}
	if p, err := ParseTrustedProxies("  "); err != nil || p != nil {
		t.Errorf("blank input: got (%v, %v), want (nil, nil)", p, err)
	}
	p := mustTrustedProxies(t, "10.0.0.0/8, 2001:db8::/32 ,192.168.0.0/16")
	if len(p) != 3 {
		t.Fatalf("parsed %d prefixes, want 3", len(p))
	}
	for _, bad := range []string{"10.0.0.0/33", "not-a-cidr", "10.0.0.0/8,,192.168.0.0/16", "10.0.0.1"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("ParseTrustedProxies(%q): want error (fail closed), got nil", bad)
		}
	}
}

// reqFrom builds a request with the given immediate peer and optional
// forwarding headers.
func reqFrom(peer, xff, xri string) *http.Request {
	r := httptest.NewRequest("GET", "/v1/services", nil)
	r.RemoteAddr = peer
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	if xri != "" {
		r.Header.Set("X-Real-IP", xri)
	}
	return r
}

func TestClientIPNoTrustedProxiesIsByteIdentical(t *testing.T) {
	var none TrustedProxies
	// Headers present but no proxies configured ⇒ ignored, peer IP wins.
	if got := none.ClientIP(reqFrom("10.0.0.1:1234", "203.0.113.9", "203.0.113.10")); got != "10.0.0.1" {
		t.Errorf("host:port peer: got %q, want 10.0.0.1", got)
	}
	// The pre-existing fallback shapes stay exact: raw RemoteAddr when it is
	// not a host:port pair, or when the host part is empty.
	if got := none.ClientIP(reqFrom("192.0.2.55", "", "")); got != "192.0.2.55" {
		t.Errorf("bare-IP peer: got %q, want 192.0.2.55", got)
	}
	if got := none.ClientIP(reqFrom(":8080", "", "")); got != ":8080" {
		t.Errorf("empty-host peer: got %q, want :8080", got)
	}
}

func TestClientIPUntrustedPeerIgnoresSpoofedHeaders(t *testing.T) {
	p := mustTrustedProxies(t, "10.0.0.0/8")
	// The peer is not inside the trusted CIDRs, so its headers are fiction.
	if got := p.ClientIP(reqFrom("192.0.2.1:443", "203.0.113.9", "203.0.113.10")); got != "192.0.2.1" {
		t.Errorf("untrusted peer: got %q, want the peer 192.0.2.1", got)
	}
}

func TestClientIPTrustedPeerWalksXFFRightToLeft(t *testing.T) {
	p := mustTrustedProxies(t, "10.0.0.0/8")
	cases := []struct{ name, xff, want string }{
		// Traefik appends the real client rightmost; spoofed entries the
		// client prepended sit further left and are never reached.
		{"single client entry", "203.0.113.9", "203.0.113.9"},
		{"client-spoofed left entries skipped", "1.1.1.1, 2.2.2.2, 203.0.113.9", "203.0.113.9"},
		// A chain of trusted proxies: walk past every trusted hop to the
		// first untrusted address.
		{"trusted hop walked past", "203.0.113.9, 10.0.0.5", "203.0.113.9"},
		// Every entry trusted ⇒ the leftmost is the best available answer.
		{"all trusted falls to leftmost", "10.0.0.6, 10.0.0.5", "10.0.0.6"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.ClientIP(reqFrom("10.0.0.1:1234", tc.xff, "")); got != tc.want {
				t.Errorf("XFF %q: got %q, want %q", tc.xff, got, tc.want)
			}
		})
	}
}

// TestClientIPReadsEveryForwardedForLine: a list header sent on several lines
// is one list, in line order (RFC 9110 section 5.3). So however the entries are
// split over lines, the client is the one a single joined line names: the entry
// the trusted proxy appended last.
func TestClientIPReadsEveryForwardedForLine(t *testing.T) {
	p := mustTrustedProxies(t, "10.244.0.0/16")
	const traefikPod, untrustedPeer = "10.244.3.17:52114", "192.0.2.1:443"
	cases := []struct {
		name, peer string
		lines      []string
		trueClient string
		want       string
	}{
		{"one line", traefikPod, []string{"198.51.100.23"}, "", "198.51.100.23"},
		{"the proxy's entry on a line of its own", traefikPod, []string{"203.0.113.1", "198.51.100.23"}, "", "198.51.100.23"},
		{"a longer list before the proxy's line", traefikPod, []string{"203.0.113.1, 203.0.113.2", "203.0.113.3", "198.51.100.23"}, "", "198.51.100.23"},
		{"the proxy's entry at the end of the last line", traefikPod, []string{"203.0.113.1", "203.0.113.2, 198.51.100.23"}, "", "198.51.100.23"},
		{"a trusted hop on the last line is walked past", traefikPod, []string{"203.0.113.1", "198.51.100.23", "10.244.3.9"}, "", "198.51.100.23"},
		{"an empty first line", traefikPod, []string{"", "198.51.100.23"}, "", "198.51.100.23"},
		{"a malformed first line is never reached", traefikPod, []string{"garbage", "198.51.100.23"}, "", "198.51.100.23"},
		{"a malformed last line ends the walk", traefikPod, []string{"203.0.113.1", "garbage"}, "", "10.244.3.17"},
		{"only empty lines", traefikPod, []string{"", ""}, "", "10.244.3.17"},
		{"the edge's client wins over every line", traefikPod, []string{"203.0.113.1", "172.70.1.2"}, "198.51.100.23", "198.51.100.23"},
		{"an untrusted peer's lines are ignored", untrustedPeer, []string{"203.0.113.1", "198.51.100.23"}, "", "192.0.2.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			split := reqFrom(tc.peer, "", "")
			for _, line := range tc.lines {
				split.Header.Add("X-Forwarded-For", line)
			}
			joined := reqFrom(tc.peer, strings.Join(tc.lines, ", "), "")
			if tc.trueClient != "" {
				split.Header.Set("True-Client-IP", tc.trueClient)
				joined.Header.Set("True-Client-IP", tc.trueClient)
			}
			if got := p.ClientIP(split); got != tc.want {
				t.Errorf("peer %s XFF lines %q: got %q, want %q", tc.peer, tc.lines, got, tc.want)
			}
			if got := p.ClientIP(joined); got != tc.want {
				t.Errorf("peer %s the same entries on one line: got %q, want %q", tc.peer, got, tc.want)
			}
		})
	}
}

func TestClientIPFallbacks(t *testing.T) {
	p := mustTrustedProxies(t, "10.0.0.0/8")
	// No X-Forwarded-For ⇒ X-Real-IP.
	if got := p.ClientIP(reqFrom("10.0.0.1:1234", "", "203.0.113.9")); got != "203.0.113.9" {
		t.Errorf("X-Real-IP fallback: got %q, want 203.0.113.9", got)
	}
	// A malformed XFF entry stops the walk; X-Real-IP is the next fallback.
	if got := p.ClientIP(reqFrom("10.0.0.1:1234", "garbage", "203.0.113.9")); got != "203.0.113.9" {
		t.Errorf("malformed XFF: got %q, want 203.0.113.9", got)
	}
	// Neither header usable ⇒ the peer IP, exactly as without the feature.
	if got := p.ClientIP(reqFrom("10.0.0.1:1234", "garbage", "also-garbage")); got != "10.0.0.1" {
		t.Errorf("no usable header: got %q, want the peer 10.0.0.1", got)
	}
	// IPv6 client entries normalize.
	p6 := mustTrustedProxies(t, "10.0.0.0/8")
	if got := p6.ClientIP(reqFrom("10.0.0.1:1234", "2001:0db8:0000:0000:0000:0000:0000:0001", "")); got != "2001:db8::1" {
		t.Errorf("IPv6 XFF entry: got %q, want 2001:db8::1", got)
	}
}

// TestClientIPBehindProductionEdge pins the keys bex-api derives with the
// production trust set (BEX_TRUSTED_PROXY_CIDRS=10.244.0.0/16, the pod CIDR)
// once the load balancer carries the client through PROXY protocol (w1/m150):
// Traefik's pod is the peer and appends the real client — v4 or v6 — to
// X-Forwarded-For, so each caller gets its own bucket. The load balancer's
// private address is NOT a trusted proxy: a request whose peer is 10.10.0.7 has
// its forwarding headers ignored rather than believed.
func TestClientIPBehindProductionEdge(t *testing.T) {
	p := mustTrustedProxies(t, "10.244.0.0/16")
	const traefikPod = "10.244.3.17:52114"
	cases := []struct{ name, peer, xff, want string }{
		{"v4 client via Traefik", traefikPod, "198.51.100.23", "198.51.100.23"},
		{"v6 client via Traefik", traefikPod, "2001:db8:0:0::7", "2001:db8::7"},
		{"client-prepended XFF skipped", traefikPod, "203.0.113.1, 198.51.100.23", "198.51.100.23"},
		{"load balancer peer is untrusted", "10.10.0.7:40000", "203.0.113.1", "10.10.0.7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.ClientIP(reqFrom(tc.peer, tc.xff, "")); got != tc.want {
				t.Errorf("peer %s XFF %q: got %q, want %q", tc.peer, tc.xff, got, tc.want)
			}
		})
	}
}

// TestClientIPBehindCloudflare: api.bex.co sits behind Cloudflare, so the
// X-Forwarded-For entry Traefik vouches for is a Cloudflare edge, and the
// person is the True-Client-IP bex's edge plugin set (CF-Connecting-IP from a
// Cloudflare peer). Audit rows record that person (w9/m450), and every
// IP-keyed budget counts them: keyed on the edge, one client's failures were
// spread over a bucket per Cloudflare edge and never reached a 429 on
// production (w7/m426). The header, like X-Forwarded-For, is believed only
// from a trusted proxy.
func TestClientIPBehindCloudflare(t *testing.T) {
	p := mustTrustedProxies(t, "10.244.0.0/16")
	const traefikPod, cloudflareEdge = "10.244.3.17:52114", "172.70.1.2"
	cases := []struct{ name, peer, xff, trueClient, want string }{
		{"the edge's client wins over the Cloudflare hop", traefikPod, cloudflareEdge, "198.51.100.23", "198.51.100.23"},
		{"another Cloudflare hop is the same client", traefikPod, "172.71.9.8", "198.51.100.23", "198.51.100.23"},
		{"a v6 client normalizes", traefikPod, cloudflareEdge, "2001:0db8::0007", "2001:db8::7"},
		{"a v4-mapped client unmaps", traefikPod, cloudflareEdge, "::ffff:198.51.100.23", "198.51.100.23"},
		{"no edge header falls back to the X-Forwarded-For walk", traefikPod, "198.51.100.23", "", "198.51.100.23"},
		{"a malformed edge header falls back to the X-Forwarded-For walk", traefikPod, "198.51.100.23", "not-an-ip", "198.51.100.23"},
		// An untrusted peer (a client reaching bex-api past the edge) names
		// whatever it likes in both headers; neither is believed.
		{"an untrusted peer's spoofed headers are ignored", "192.0.2.1:443", "203.0.113.9", "203.0.113.10", "192.0.2.1"},
		{"the load balancer is not a trusted proxy", "10.10.0.7:40000", "203.0.113.9", "203.0.113.10", "10.10.0.7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := reqFrom(tc.peer, tc.xff, "")
			if tc.trueClient != "" {
				r.Header.Set("True-Client-IP", tc.trueClient)
			}
			if got := p.ClientIP(r); got != tc.want {
				t.Errorf("peer %s XFF %q True-Client-IP %q: got %q, want %q", tc.peer, tc.xff, tc.trueClient, got, tc.want)
			}
		})
	}
	// No trusted proxies configured: the peer, whatever the headers say.
	var none TrustedProxies
	r := reqFrom("10.0.0.1:1234", "203.0.113.9", "")
	r.Header.Set("True-Client-IP", "203.0.113.10")
	if got := none.ClientIP(r); got != "10.0.0.1" {
		t.Errorf("no trusted proxies: got %q, want the peer", got)
	}
}

// The three header paths agree on one canonical spelling (unmapped, zoneless):
// the True-Client-IP branch has always unmapped, so the client a budget counts
// and an audit row records must not change spelling — or stop being the
// client at all — when the same address arrives spelled ::ffff:a.b.c.d in
// X-Forwarded-For or X-Real-IP, or a trusted hop arrives spelled that way.
func TestClientIPCanonicalizesHeaderSpellings(t *testing.T) {
	p := mustTrustedProxies(t, "10.244.0.0/16")
	const traefikPod = "10.244.3.17:52114"
	cases := []struct{ name, peer, xff, xri, want string }{
		{"mapped XFF client unmaps", traefikPod, "::ffff:198.51.100.23", "", "198.51.100.23"},
		{"mapped trusted hop walked past", traefikPod, "198.51.100.23, ::ffff:10.244.3.9", "", "198.51.100.23"},
		{"mapped X-Real-IP unmaps", traefikPod, "", "::ffff:198.51.100.23", "198.51.100.23"},
		{"zoned XFF client dezones", traefikPod, "fe80::1%eth0", "", "fe80::1"},
		{"mapped peer inside the trusted range is trusted", "[::ffff:10.244.3.17]:52114", "198.51.100.23", "", "198.51.100.23"},
		// Canonicalizing the comparison must not widen trust: a mapped peer
		// outside the range is still untrusted, and its spoofed headers are
		// still ignored in favour of the raw peer.
		{"mapped peer outside the trusted range stays untrusted", "[::ffff:192.0.2.1]:443", "203.0.113.9", "", "::ffff:192.0.2.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.ClientIP(reqFrom(tc.peer, tc.xff, tc.xri)); got != tc.want {
				t.Errorf("peer %s XFF %q X-Real-IP %q: got %q, want %q", tc.peer, tc.xff, tc.xri, got, tc.want)
			}
		})
	}
	// The CIDR side spells the same way: a mapped prefix trusts the plain
	// IPv4 peer inside it.
	mapped := mustTrustedProxies(t, "::ffff:10.244.0.0/112")
	if got := mapped.ClientIP(reqFrom(traefikPod, "198.51.100.23", "")); got != "198.51.100.23" {
		t.Errorf("mapped trusted prefix: got %q, want the XFF client", got)
	}
}
