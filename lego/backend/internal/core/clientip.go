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
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies is the parsed form of BEX_TRUSTED_PROXY_CIDRS: the CIDRs of
// the edge proxies (the Traefik pods) whose forwarding headers bex-api may
// believe. In production every public request's TCP peer is a Traefik pod, so
// an IP-keyed rate limiter that reads only RemoteAddr keys every anonymous
// Internet client into ONE shared bucket (.pm/w4/029.md report #10). nil/empty
// means "trust nobody": ClientIP then returns the raw peer IP and ignores
// X-Forwarded-For/X-Real-IP entirely — byte-identical to the behavior before
// trusted-proxy support existed.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies parses a comma-separated CIDR list. Empty input returns
// nil (no trusted proxies). Any malformed member is an error so a typo'd env
// value fails closed at startup instead of silently trusting nobody.
func ParseTrustedProxies(csv string) (TrustedProxies, error) {
	if strings.TrimSpace(csv) == "" {
		return nil, nil
	}
	var out TrustedProxies
	for _, member := range strings.Split(csv, ",") {
		member = strings.TrimSpace(member)
		if member == "" {
			return nil, fmt.Errorf("empty CIDR member in %q", csv)
		}
		prefix, err := netip.ParsePrefix(member)
		if err != nil {
			return nil, fmt.Errorf("bad CIDR %q: %w", member, err)
		}
		out = append(out, prefix)
	}
	return out, nil
}

// canonicalIP is the one spelling of an address every path here agrees on:
// an IPv4-mapped IPv6 address is the IPv4 address, and a zone names an
// interface, not a client. netip.Prefix.Contains does neither mapping, so an
// address spelled ::ffff:10.0.0.1 is outside 10.0.0.0/8 until it is unmapped —
// which made the same client count under a different key, or a trusted hop
// read as the client, according to which header carried it.
func canonicalIP(addr netip.Addr) netip.Addr {
	return addr.Unmap().WithZone("")
}

// trusted reports whether addr is inside any configured CIDR, however addr
// (or the CIDR) is spelled.
func (p TrustedProxies) trusted(addr netip.Addr) bool {
	addr = canonicalIP(addr)
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
		if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
			if netip.PrefixFrom(canonicalIP(prefix.Addr()), prefix.Bits()-96).Contains(addr) {
				return true
			}
		}
	}
	return false
}

// TrustsPeer reports whether the request's immediate TCP peer (RemoteAddr) is
// one of the configured trusted proxies. It is the gate for believing any
// forwarding header the peer set (e.g. X-Forwarded-Proto): an untrusted peer's
// forged header must never influence a security decision. Empty/nil proxies
// trust nobody, so this is always false — matching ClientIP's peer-only path.
func (p TrustedProxies) TrustsPeer(r *http.Request) bool {
	addr, err := netip.ParseAddr(PeerIP(r.RemoteAddr))
	return err == nil && p.trusted(addr)
}

// trueClientIPHeader is the header bex's own edge sets on every request (the
// Traefik clientipheaders plugin, deploy/gitops/charts/traefik-plugins): the
// real client, which is Cloudflare's CF-Connecting-IP when the TCP peer is a
// Cloudflare edge and the peer itself otherwise. The plugin deletes whatever
// value a caller sent before setting its own. The dashboard's SSR forwards the
// browser request's value.
const trueClientIPHeader = "True-Client-IP"

// ClientIP is the client a request came from: the key of every IP-keyed
// budget (the per-source failure budget, the anonymous rate limit, the device
// endpoints) and the address an audit row records (w9/m450). When the
// immediate peer (RemoteAddr) is NOT a trusted proxy — or no proxies are
// configured — the peer IP is returned and the forwarding headers are ignored,
// so a spoofed header from an untrusted peer can never influence the answer.
//
// When the peer IS trusted, the edge's True-Client-IP wins. api.bex.co sits
// behind Cloudflare, so the X-Forwarded-For entry the walk below reaches names
// a Cloudflare edge, and Cloudflare reaches the origin from many of them: keyed
// on that entry, one client's failures spread over a bucket per edge and never
// added up to a 429 (seen on production, w7/m426). Without a usable
// True-Client-IP the client is the first untrusted X-Forwarded-For entry
// walking rightmost-to-leftmost (the entry the outermost trusted proxy vouches
// for; entries the client itself prepended sit left of it and are skipped); if
// every entry is trusted the leftmost is the best available answer. Several
// X-Forwarded-For lines are one list, in line order (RFC 9110 section 5.3).
// X-Real-IP is the fallback when X-Forwarded-For is absent, and the peer IP is
// the last resort when no header carries a usable address.
func (p TrustedProxies) ClientIP(r *http.Request) string {
	peer := PeerIP(r.RemoteAddr)
	peerAddr, err := netip.ParseAddr(peer)
	if err != nil || !p.trusted(peerAddr) {
		return peer
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(trueClientIPHeader))); err == nil {
		return canonicalIP(addr).String()
	}
	if xff := strings.Join(r.Header.Values("X-Forwarded-For"), ","); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			entry, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				// A malformed entry means the chain can no longer be walked
				// reliably — stop and fall back rather than guess left of it.
				break
			}
			if !p.trusted(entry) || i == 0 {
				return canonicalIP(entry).String()
			}
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if xriAddr, err := netip.ParseAddr(xri); err == nil {
			return canonicalIP(xriAddr).String()
		}
	}
	return peer
}

// PeerIP extracts the host part of a host:port remote address, returning the
// raw value when it is not one (or the host is empty) — the exact fallback
// semantics the rate limiters had before trusted-proxy support.
func PeerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil || host == "" {
		return remoteAddr
	}
	return host
}
