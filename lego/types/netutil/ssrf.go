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

// Package netutil provides outbound-dial guards shared across the bex modules.
package netutil

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ErrBlockedAddress is the error a guarded dial returns when the destination
// resolves to an address the guard refuses, so a caller can tell the guard's
// refusal from a network failure with errors.Is. Its text is matched by the
// dashboard, so it never changes.
var ErrBlockedAddress = errors.New("destination resolves to a blocked address")

// mustPrefix parses a CIDR literal at package init, panicking on a typo — a
// silently nil network would make Contains always-false, failing the deny
// list OPEN. net.IPNet (not netip.Prefix) is deliberate: its Contains
// normalizes IPv4-mapped IPv6 answers via To4, netip's does not.
func mustPrefix(cidr string) net.IPNet {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		panic("netutil: invalid special-purpose prefix " + cidr)
	}
	return *network
}

// specialPurposePrefixes are the non-public ranges net.IP's predicates do NOT
// cover — the remainder of the IANA special-purpose registries after
// IsLoopback/IsPrivate/IsLinkLocal*/IsMulticast/IsUnspecified have matched
// their families (codex r7 #14; the CGNAT entry is w1/m65 F15). None is a
// legitimate webhook destination, and the IPv6 transition prefixes (NAT64 /
// Teredo / 6to4) can embed a private IPv4 target inside a "public-looking"
// v6 answer. Kept deliberately separate from egressmeter's nonPublicPrefixes:
// that list decides what traffic is NOT BILLED, this one decides what may
// not be dialled — changing one must never silently change the other. The SSH
// gateway's proxies refuse the same ranges from a list of their own: add a
// range to both, with a sample in TestRefusedAddressListsAgree
// (lego/backend/internal/sshgateway). The dashboard's forms mirror this list
// too, through one shared classifier
// (dashboard/src/common/lib/unsafe-origin-ip.ts): add the range's ends to
// lego/backend/testdata/validation/rewrite-host.json, which both suites read.
var specialPurposePrefixes = []net.IPNet{
	mustPrefix("0.0.0.0/8"),       // "this network" (IsUnspecified matches only 0.0.0.0 itself)
	mustPrefix("100.64.0.0/10"),   // RFC 6598 shared CGNAT space
	mustPrefix("192.0.0.0/24"),    // IETF protocol assignments
	mustPrefix("192.0.2.0/24"),    // TEST-NET-1
	mustPrefix("192.88.99.0/24"),  // 6to4 relay anycast (deprecated)
	mustPrefix("198.18.0.0/15"),   // benchmarking
	mustPrefix("198.51.100.0/24"), // TEST-NET-2
	mustPrefix("203.0.113.0/24"),  // TEST-NET-3
	mustPrefix("240.0.0.0/4"),     // reserved, incl. 255.255.255.255 broadcast
	mustPrefix("::/96"),           // IPv4-compatible (deprecated, embeds an IPv4 target)
	mustPrefix("::ffff:0:0:0/96"), // IPv4-translated (SIIT, embeds an IPv4 target)
	mustPrefix("64:ff9b::/96"),    // NAT64 well-known prefix (embeds an IPv4 target)
	mustPrefix("64:ff9b:1::/48"),  // NAT64 local-use prefix (embeds an IPv4 target)
	mustPrefix("100::/64"),        // discard-only
	mustPrefix("2001::/32"),       // Teredo (embeds an IPv4 target)
	mustPrefix("2001:2::/48"),     // benchmarking
	mustPrefix("2001:db8::/32"),   // documentation
	mustPrefix("2002::/16"),       // 6to4 (embeds an IPv4 target)
	mustPrefix("3fff::/20"),       // documentation
	mustPrefix("5f00::/16"),       // SRv6 segment identifiers
	mustPrefix("fec0::/10"),       // site-local (deprecated)
}

// UnsafeOriginIP reports whether ip must not be dialled as an outbound webhook
// or fetch target: loopback, private (RFC1918 + IPv6 ULA), link-local
// unicast/multicast, multicast, unspecified, and every special-purpose prefix
// above are off-limits to prevent SSRF against cloud-metadata endpoints
// (169.254.169.254) or internal services. The policy is an explicit
// not-globally-routable deny, not merely "not IsPrivate" (net.IPNet.Contains
// normalizes IPv4-mapped IPv6 via To4, so a mapped-form answer is caught too).
func UnsafeOriginIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, prefix := range specialPurposePrefixes {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// nonPublicHostSuffixes are reserved, local, and cluster-internal DNS suffixes
// that can never name a publicly reachable origin.
var nonPublicHostSuffixes = []string{
	".localhost",
	".local",
	".internal",
	".lan",
	".svc",
	".cluster.local",
	".home.arpa",
}

// UnsafeOriginHost reports whether host (a literal hostname or IP from
// url.URL.Hostname()) can never be a publicly accessible origin: an empty
// host, an IP in UnsafeOriginIP (including IPv4-mapped IPv6 and zoned IPv6), a
// single-label hostname (such as "localhost" or "bex-api"), a non-canonical
// dotted numeric IPv4 form with an all-numeric or hex-prefixed final label
// (such as "127.1", "0177.0.0.1", "0x7f.0.0.1", or "127.0x1"), or a name
// ending in a local, internal, or cluster-internal suffix. DNS names that
// resolve to a non-public address are caught at dial time by SafeDialContext.
func UnsafeOriginHost(host string) bool {
	host = strings.TrimRight(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return UnsafeOriginIP(ip)
	}
	// Zoned IPv6 literals (e.g. fe80::1%eth0) are non-global by definition and
	// net.ParseIP returns nil for them; catch them via netip.ParseAddr.
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return true
		}
		return UnsafeOriginIP(net.IP(addr.AsSlice()))
	}
	if !strings.Contains(host, ".") {
		return true
	}
	if isNumericIPv4Label(host[strings.LastIndexByte(host, '.')+1:]) {
		return true
	}
	for _, suffix := range nonPublicHostSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// ValidLiteralURLHost reports whether u names a syntactically valid literal
// host for an HTTP(S) URL without userinfo or opaque data: either an unzoned
// canonical IP literal (bare IPv4 or bracketed IPv6) or an RFC 1123 DNS
// hostname whose labels are 1..63 ASCII [a-zA-Z0-9-] bytes with no leading or
// trailing hyphens or dots and whose final label is neither all-numeric nor
// hex-prefixed (WHATWG URL "ends in a number").
func ValidLiteralURLHost(u *url.URL) bool {
	if u == nil || u.User != nil || u.Opaque != "" {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	bracketed := strings.HasPrefix(u.Host, "[")
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return false
		}
		// RFC 3986: brackets wrap IPv6 literals only, and IPv6 literals must
		// appear in brackets.
		return addr.Is6() == bracketed
	}
	if bracketed {
		return false
	}
	return validDNSHostname(host)
}

func validDNSHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			if !isDNSLabelByte(label[i]) {
				return false
			}
		}
	}
	return !isNumericIPv4Label(labels[len(labels)-1])
}

func isDNSLabelByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
}

func isASCIIHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// IsLegacyIPv4Literal reports whether host is an IPv4 literal in a
// non-canonical inet_aton / WHATWG spelling: one to four dot-separated parts
// that are each decimal, octal (a leading 0) or hex (a 0x prefix) numbers —
// "127.1", "0177.0.0.1", "0x7f.0.0.1", "2130706433". net.ParseIP refuses
// every one of them, so a caller that only checks ParseIP lets a loopback
// or link-local registry host through in a spelling some resolvers read
// straight back to the canonical address. Callers refuse the spelling
// outright instead of decoding it, as UnsafeOriginHost does through its
// final-label check; a trailing dot is ignored. Canonical dotted quads
// also match (every part is numeric), so consult this only where
// net.ParseIP has already failed, or alongside it.
func IsLegacyIPv4Literal(host string) bool {
	host = strings.TrimRight(host, ".")
	parts := strings.Split(host, ".")
	if len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if !isNumericIPv4Label(part) {
			return false
		}
	}
	return true
}

// isNumericIPv4Label reports whether s matches WHATWG URL §3.5's "ends in a
// number" check: all ASCII digits (decimal or octal) or a hex-prefixed part
// ("0x" / "0X" followed by zero or more ASCII hex digits).
func isNumericIPv4Label(s string) bool {
	if s == "" {
		return false
	}
	if len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		for i := 2; i < len(s); i++ {
			if !isASCIIHexDigit(s[i]) {
				return false
			}
		}
		return true
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// metadataIPv6 are the cloud-metadata endpoints that sit in the IPv6 private
// range (fc00::/7) instead of link-local: AWS's and Google Cloud's. They are
// exact addresses because ClusterIPs come from the same range.
var metadataIPv6 = []net.IP{net.ParseIP("fd00:ec2::254"), net.ParseIP("fd20:ce::254")}

// UnsafeMetadataIP is the guard for an in-cluster client that MUST still reach
// private ClusterIP services (the registry, Prometheus) but must never dial a
// cloud-metadata endpoint (169.254.169.254, metadataIPv6). Unlike
// UnsafeOriginIP it permits every other private (RFC1918/CGNAT/ULA) address,
// and it also permits loopback — the operator pod's own localhost is not a
// meaningful SSRF target and blocking it would break httptest-based clients.
// It blocks link-local (the IPv4 metadata endpoint), multicast, and unspecified
// addresses. Use it for the operator's shared transport; use UnsafeOriginIP for
// tenant-facing fetches.
func UnsafeMetadataIP(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() ||
		slices.ContainsFunc(metadataIPv6, ip.Equal)
}

// SafeDialContext returns a DialContext function suitable for
// http.Transport.DialContext that resolves the hostname and blocks the
// connection if any resolved address is loopback, private, link-local,
// multicast, or unspecified. timeout is the TCP-level dial deadline; pass 0 to
// rely on the request context alone.
func SafeDialContext(timeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
	return SafeDialContextFunc(timeout, UnsafeOriginIP)
}

// SafeDialContextFunc is SafeDialContext with a caller-supplied unsafe-address
// predicate, so an in-cluster client can block the metadata endpoint while still
// reaching private ClusterIP services (pass UnsafeMetadataIP) instead of the
// stricter UnsafeOriginIP. It resolves the host and refuses the connection when
// any resolved address is unsafe (DNS-rebind safe), then dials the checked
// addresses in order until one connects (see DialAddresses).
func SafeDialContextFunc(timeout time.Duration, unsafe func(net.IP) bool) func(context.Context, string, string) (net.Conn, error) {
	d := &net.Dialer{}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, errors.New("host did not resolve")
		}
		for _, a := range addrs {
			if unsafe(a.IP) {
				return nil, ErrBlockedAddress
			}
		}
		return DialAddresses(ctx, network, dialAddressesForNetwork(addrs, network, port), timeout, d.DialContext)
	}
}

// maxDialAddresses bounds the addresses one dial tries. The name's owner picks
// its answer, and one of 3,000 addresses that refuse at once would turn a
// single delivery or CONNECT into 3,000 connections from the platform. Names
// served from several addresses answer with 8 or fewer per family.
const maxDialAddresses = 16

// dialAddressesForNetwork renders the resolved addresses a network may dial:
// tcp4 keeps IPv4 answers (an IPv4-mapped IPv6 answer counts as IPv4), tcp6
// keeps the rest, and any other network keeps every answer, as the dialer
// would refuse an unsupported network itself. A zone rides along so a zoned
// answer dials the interface it named.
func dialAddressesForNetwork(addrs []net.IPAddr, network, port string) []string {
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		switch network {
		case "tcp4":
			if a.IP.To4() == nil {
				continue
			}
		case "tcp6":
			if a.IP.To4() != nil {
				continue
			}
		}
		host := a.IP.String()
		if a.Zone != "" {
			host += "%" + a.Zone
		}
		out = append(out, net.JoinHostPort(host, port))
	}
	return out
}

// DialAddresses dials each address in order with dial until one connects, as
// net.Dialer does — a dead first answer no longer fails a name whose later
// answers are live. The attempts share one deadline: timeout from now, or the
// context's deadline when that is earlier, and each attempt gets the share
// partialDeadline computes, so several silent addresses together take no
// longer than one timeout and a silent first address leaves time for a live
// second. Once that time is spent no further address is tried, and no dial
// tries more than maxDialAddresses. When every attempt fails the first
// attempt's error is returned, so the error does not grow with the answer
// count. timeout <= 0 relies on the context alone, exactly as a zero
// net.Dialer timeout does.
func DialAddresses(ctx context.Context, network string, addresses []string, timeout time.Duration, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if len(addresses) == 0 {
		return nil, errors.New("host did not resolve")
	}
	addresses = addresses[:min(len(addresses), maxDialAddresses)]
	deadline := time.Time{}
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	if ctxDeadline, ok := ctx.Deadline(); ok && (deadline.IsZero() || ctxDeadline.Before(deadline)) {
		deadline = ctxDeadline
	}
	var firstErr error
	for i, address := range addresses {
		attemptCtx := ctx
		var cancel context.CancelFunc
		if attemptDeadline, ok := partialDeadline(time.Now(), deadline, len(addresses)-i); ok {
			attemptCtx, cancel = context.WithDeadline(ctx, attemptDeadline)
		}
		conn, err := dial(attemptCtx, network, address)
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return conn, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		if ctx.Err() != nil || (!deadline.IsZero() && !time.Now().Before(deadline)) {
			break
		}
	}
	return nil, firstErr
}

// partialDeadline mirrors net.Dialer's: an equal share of the time left per
// remaining address, at least 2 s when the time left allows it (the excess is
// stolen from the end of the list), and never past the shared deadline. The
// second result is false when no deadline bounds the dial.
func partialDeadline(now, deadline time.Time, addrsRemaining int) (time.Time, bool) {
	if deadline.IsZero() {
		return deadline, false
	}
	timeRemaining := deadline.Sub(now)
	if timeRemaining <= 0 {
		return deadline, true
	}
	timeout := timeRemaining / time.Duration(addrsRemaining)
	const saneMinimum = 2 * time.Second
	if timeout < saneMinimum {
		if timeRemaining < saneMinimum {
			timeout = timeRemaining
		} else {
			timeout = saneMinimum
		}
	}
	return now.Add(timeout), true
}
