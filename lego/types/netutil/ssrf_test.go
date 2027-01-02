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

package netutil_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

func TestUnsafeOriginIP(t *testing.T) {
	for _, raw := range []string{
		"127.0.0.1",       // loopback
		"::1",             // IPv6 loopback
		"10.0.0.1",        // RFC 1918
		"172.16.0.1",      // RFC 1918
		"192.168.1.1",     // RFC 1918
		"169.254.169.254", // link-local / AWS+GCP metadata
		"169.254.1.1",     // link-local
		"fc00::1",         // IPv6 ULA (private)
		"fe80::1",         // IPv6 link-local
		"0.0.0.0",         // unspecified
	} {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil", raw)
		}
		if !netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = false; want true", raw)
		}
	}
}

// TestUnsafeOriginIPSpecialPurposeRanges pins codex r7 #14: every IANA
// special-purpose range the net.IP predicates miss is blocked for outbound
// origin dials — including the IPv6 transition prefixes that can embed a
// private IPv4 target — while neighboring genuinely public space stays open.
func TestUnsafeOriginIPSpecialPurposeRanges(t *testing.T) {
	blocked := []string{
		"0.1.2.3",           // 0.0.0.0/8 beyond the bare unspecified address
		"192.0.0.8",         // IETF protocol assignments
		"192.0.2.10",        // TEST-NET-1
		"198.18.0.1",        // benchmarking
		"198.19.255.255",    // benchmarking (upper half of /15)
		"198.51.100.5",      // TEST-NET-2
		"203.0.113.9",       // TEST-NET-3
		"240.0.0.1",         // reserved
		"255.255.255.255",   // broadcast
		"64:ff9b::a00:1",    // NAT64 embedding 10.0.0.1
		"100::1",            // discard-only
		"2001::1",           // Teredo
		"2001:db8::1",       // documentation
		"2002:a00:1::",      // 6to4 embedding 10.0.0.1
		"::ffff:198.18.0.1", // IPv4-mapped form of a blocked range
		"192.88.99.1",       // 6to4 relay anycast
		"::a00:1",           // IPv4-compatible form of 10.0.0.1
		"::ffff:0:a00:1",    // IPv4-translated (SIIT) form of 10.0.0.1
		"64:ff9b:1::a00:1",  // local-use NAT64 embedding 10.0.0.1
		"64:ff9b:1:ffff::1", // local-use NAT64 (upper end of the /48)
		"2001:2::1",         // benchmarking
		"3fff::1",           // documentation
		"3fff:fff:ffff::1",  // documentation (upper end of the /20)
		"5f00::1",           // SRv6 segment identifiers
		"fec0::1",           // site-local
		"feff::1",           // site-local (upper end of the /10)
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil", raw)
		}
		if !netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = false; want true (special-purpose range)", raw)
		}
	}
	// Immediate public neighbors of the blocked ranges must stay dialable.
	for _, raw := range []string{
		"1.0.0.1", "192.0.1.1", "192.0.3.1", "198.17.255.255", "198.20.0.1",
		"198.51.101.1", "203.0.114.1", "223.255.255.255",
		"2001:db9::1", "2003::1", "2606:4700::1111",
		"192.88.98.255", "192.88.100.1", "::ffff:1.1.1.1", "::1:0:0:1",
		"::fffe:0:0:1", "::ffff:1:0:1", "64:ff9b:2::1", "2001:2:1::1",
		"3ffe::1", "3fff:1000::1", "5eff::1", "5f01::1",
	} {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil", raw)
		}
		if netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = true; want false (public neighbor)", raw)
		}
	}
}

// TestUnsafeOriginIPRFC6598 pins the w1/m65 F15 fix: RFC 6598 shared address
// space (100.64.0.0/10) is blocked for outbound origin dials — net.IP.IsPrivate
// does NOT cover it — across literal, boundary, and IPv4-mapped-IPv6 forms,
// while genuinely public 100.x addresses just outside the range stay allowed.
func TestUnsafeOriginIPRFC6598(t *testing.T) {
	blocked := []string{
		"100.64.0.0",        // network (lowest in /10)
		"100.64.0.1",        // literal
		"100.100.50.7",      // middle
		"100.127.255.255",   // highest in /10
		"::ffff:100.64.0.1", // IPv4-mapped IPv6
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil", raw)
		}
		if !netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = false; want true (RFC 6598 must be blocked)", raw)
		}
	}
	// Just outside 100.64.0.0/10 — genuinely public, must NOT be blocked.
	for _, raw := range []string{"100.63.255.255", "100.128.0.0", "99.64.0.1", "8.8.8.8"} {
		ip := net.ParseIP(raw)
		if ip == nil {
			t.Fatalf("net.ParseIP(%q) = nil", raw)
		}
		if netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = true; want false (public, outside RFC 6598)", raw)
		}
	}
}

func TestSafeDialContextBlocksPrivateAddresses(t *testing.T) {
	dial := netutil.SafeDialContext(5 * time.Second)
	// Literal IP addresses are resolved locally (no DNS query) — safe for unit tests.
	for _, addr := range []string{
		"127.0.0.1:80",       // loopback
		"10.0.0.1:80",        // RFC 1918
		"169.254.169.254:80", // cloud metadata
		"[::1]:80",           // IPv6 loopback
	} {
		_, err := dial(context.Background(), "tcp", addr)
		if err == nil {
			t.Errorf("SafeDialContext(%s): expected block, got nil error", addr)
			continue
		}
		if !strings.Contains(err.Error(), "blocked address") {
			t.Errorf("SafeDialContext(%s): error %q; want to contain \"blocked address\"", addr, err.Error())
		}
	}
}

// TestSafeDialContextDNSRebindBlocked verifies that a hostname resolving to a
// private address is rejected even when the caller supplies a domain name
// rather than a literal IP — the guard covers the DNS-rebind case.
func TestSafeDialContextDNSRebindBlocked(t *testing.T) {
	dial := netutil.SafeDialContext(5 * time.Second)
	// "localhost" resolves to 127.0.0.1 (or ::1), both unsafe.
	_, err := dial(context.Background(), "tcp", "localhost:80")
	if err == nil {
		t.Fatal("SafeDialContext(localhost): expected SSRF block, got nil error")
	}
	if !strings.Contains(err.Error(), "blocked address") {
		t.Errorf("SafeDialContext(localhost): error %q; want \"blocked address\"", err.Error())
	}
}

// TestUnsafeMetadataIP: the operator's shared-transport guard blocks the metadata
// endpoint / loopback / link-local but deliberately PERMITS private ClusterIP
// ranges, which it must still reach (Zot registry, Prometheus) — w1/m53.
func TestUnsafeMetadataIP(t *testing.T) {
	// The cloud-metadata endpoint (link-local) plus multicast/unspecified are
	// blocked; loopback, private ClusterIP ranges, and public are all allowed —
	// the operator's shared client must still reach Zot/Prometheus (private) and
	// httptest servers (loopback).
	blocked := []string{"169.254.169.254", "169.254.1.1", "fe80::1", "0.0.0.0", "fd00:ec2::254", "fd20:ce::254"}
	for _, raw := range blocked {
		if ip := net.ParseIP(raw); ip == nil || !netutil.UnsafeMetadataIP(ip) {
			t.Errorf("UnsafeMetadataIP(%s) = false; want true (must be blocked)", raw)
		}
	}
	allowed := []string{"127.0.0.1", "::1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "fc00::1", "fd00:10:96::1", "fd00:ec2::253", "8.8.8.8"}
	for _, raw := range allowed {
		if ip := net.ParseIP(raw); ip == nil || netutil.UnsafeMetadataIP(ip) {
			t.Errorf("UnsafeMetadataIP(%s) = true; want false (loopback/private/public must be allowed)", raw)
		}
	}
}

// TestSafeDialContextFuncMetadataGuard: a dial through the metadata guard blocks
// the cloud-metadata endpoint.
func TestSafeDialContextFuncMetadataGuard(t *testing.T) {
	dial := netutil.SafeDialContextFunc(2*time.Second, netutil.UnsafeMetadataIP)
	for _, addr := range []string{"169.254.169.254:80", "[fe80::1]:80"} {
		if _, err := dial(context.Background(), "tcp", addr); err == nil ||
			!strings.Contains(err.Error(), "blocked address") {
			t.Errorf("metadata guard dial(%s): err=%v; want blocked", addr, err)
		}
	}
}

// TestWebhookDashboardVectors pins the literal-host table the dashboard's
// webhook form mirrors (dashboard/src/features/webhooks/lib/__tests__/
// unreachable-destination.test.ts), including the boundary addresses just
// outside each range, and the sentence the dashboard recognizes in a delivery's
// transport error to label it "Destination not allowed" (w21/046). Change one
// side and change the other.
func TestWebhookDashboardVectors(t *testing.T) {
	for _, raw := range []string{
		"127.255.255.254", "172.31.255.255", "100.64.0.1", "198.18.0.1", "224.0.0.1",
		"255.255.255.255", "::", "ff02::1", "fd00::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::7f00:1", "192.88.99.1", "::7f00:1", "::ffff:0:7f00:1", "64:ff9b:1::7f00:1",
		"2001:2::1", "3fff::1", "5f00::1", "fec0::1",
	} {
		if ip := net.ParseIP(raw); ip == nil || !netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = false; the form flags it", raw)
		}
	}
	for _, raw := range []string{
		"8.8.8.8", "172.15.0.1", "172.32.0.1", "100.63.255.255", "11.0.0.1", "2606:4700::1111", "::ffff:8.8.8.8",
		"192.88.100.1", "64:ff9b:2::1", "2001:2:1::1", "3fff:1000::1", "5f01::1",
	} {
		if ip := net.ParseIP(raw); ip == nil || netutil.UnsafeOriginIP(ip) {
			t.Errorf("UnsafeOriginIP(%s) = true; the form accepts it", raw)
		}
	}
	_, err := netutil.SafeDialContext(time.Second)(context.Background(), "tcp", "127.0.0.1:80")
	if err == nil || !strings.Contains(err.Error(), "destination resolves to a blocked address") {
		t.Errorf("guard error = %v; the dashboard matches %q", err, "destination resolves to a blocked address")
	}
	if !errors.Is(err, netutil.ErrBlockedAddress) {
		t.Errorf("guard error = %v; a caller tells the refusal apart with errors.Is(err, ErrBlockedAddress)", err)
	}
}

func TestUnsafeOriginHost(t *testing.T) {
	unsafe := []string{
		"",
		".",
		"..",
		"127.0.0.1",
		"127.0.0.1.",
		"169.254.169.254",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.2",
		"100.64.0.1",
		"::1",
		"::ffff:10.0.0.1",
		"::ffff:169.254.169.254",
		"fe80::1",
		"fe80::1%eth0",
		"fe80::1%eth0.1",
		"0.0.0.0",
		"127.1",
		"0177.0.0.1",
		"0x7f.0.0.1",
		"0x7f.0x0.0x0.0x1",
		"127.0x1",
		"0x7f.0x1",
		"0177.0.0.0x1",
		"0x7f.0x",
		"127.0x1.",
		"example.0x1",
		"2130706433",
		"0x7f000001",
		"localhost",
		"LOCALHOST.",
		"app.localhost",
		"bex-api",
		"bex-api.",
		"kubernetes.default.svc",
		"Kubernetes.Default.SVC.",
		"kubernetes.default.svc.cluster.local",
		"printer.local",
		"db.internal",
		"metadata.google.internal",
		"router.lan",
		"nas.home.arpa",
	}
	for _, host := range unsafe {
		if !netutil.UnsafeOriginHost(host) {
			t.Errorf("UnsafeOriginHost(%q) = false; want true", host)
		}
	}

	safe := []string{
		"status.example.com",
		"status.example.com.",
		"api.example.com",
		"service-x.onbex.co",
		"svc.example.com",
		"myinternal.com",
		"203.0.114.7",
		"8.8.8.8",
		"2606:4700::1111",
	}
	for _, host := range safe {
		if netutil.UnsafeOriginHost(host) {
			t.Errorf("UnsafeOriginHost(%q) = true; want false", host)
		}
	}
}

func TestValidLiteralURLHost(t *testing.T) {
	valid := []string{
		"https://example.com/x",
		"HTTPS://Example.org:8443/x",
		"https://123.example.com/x",
		"https://0x.example.com/x",
		"https://xn--bcher-kva.example/x",
		"http://localhost:3000/callback",
		"http://127.0.0.1/callback",
		"https://203.0.114.7/x",
		"https://[2606:4700::1111]/x",
		"https://[2606:4700::1111]:8443/x",
		"http://[::1]/x",
	}
	for _, raw := range valid {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		if !netutil.ValidLiteralURLHost(u) {
			t.Errorf("ValidLiteralURLHost(%q) = false; want true", raw)
		}
	}

	invalid := []string{
		"https:///x",
		"https://:443/x",
		"https://user@example.com/x",
		"https://*.example.com/x",
		"https://../target",
		"https://./target",
		"https://-/x",
		"https://a..b/x",
		"https://.example.com/x",
		"https://example.com./x",
		"https://example.com../x",
		"https://-example.com/x",
		"https://example-.com/x",
		"https://a.-b.com/x",
		"https://a.b-.com/x",
		"https://" + strings.Repeat("a", 64) + ".example.com/x",
		"https://" + strings.Repeat("a.", 127) + "com/x",
		"https://[fe80::1%25eth0]/x",
		"http://127.1/health",
		"http://0177.0.0.1/",
		"http://0x7f.0.0.1/",
		"http://0x7f.0x0.0x0.0x1/",
		"http://127.0x1/",
		"http://0x7f.0x/",
		"http://2130706433/",
		"http://0x7f000001/",
		"https://example.123/x",
		"https://example.0x1/x",
	}
	for _, raw := range invalid {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		if netutil.ValidLiteralURLHost(u) {
			t.Errorf("ValidLiteralURLHost(%q) = true; want false", raw)
		}
	}
	for _, u := range []*url.URL{
		nil,
		{Scheme: "https", Host: "[example.com]"},
		{Scheme: "https", Host: "[127.0.0.1]"},
		{Scheme: "https", Host: "2606:4700::1111"},
		{Scheme: "https", Opaque: "example.com/x"},
	} {
		if netutil.ValidLiteralURLHost(u) {
			t.Errorf("ValidLiteralURLHost(%+v) = true; want false", u)
		}
	}
}

// silentDial blocks until its context ends, like a SYN to a silent address.
func silentDial(ctx context.Context, _, address string) (net.Conn, error) {
	<-ctx.Done()
	return nil, fmt.Errorf("dial %s: %w", address, ctx.Err())
}

func refusedDial(ctx context.Context, _, address string) (net.Conn, error) {
	return nil, fmt.Errorf("dial %s: connection refused", address)
}

// TestDialAddressesFallsThroughToNextAddress: a refused first address does not
// fail the dial when a later checked address accepts (#779).
func TestDialAddressesFallsThroughToNextAddress(t *testing.T) {
	var attempts []string
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		attempts = append(attempts, address)
		if address == "93.184.215.17:443" {
			return nil, errors.New("connection refused")
		}
		client, _ := net.Pipe()
		return client, nil
	}
	conn, err := netutil.DialAddresses(context.Background(), "tcp",
		[]string{"93.184.215.17:443", "[2606:4700::6812:273]:443"}, 10*time.Second, dial)
	if err != nil {
		t.Fatalf("DialAddresses: %v; want the second address to connect", err)
	}
	_ = conn.Close()
	want := []string{"93.184.215.17:443", "[2606:4700::6812:273]:443"}
	if len(attempts) != len(want) || attempts[0] != want[0] || attempts[1] != want[1] {
		t.Fatalf("attempts %v, want %v", attempts, want)
	}
}

// TestDialAddressesSilentFirstLeavesTimeForLiveSecond: one shared timeout
// bounds every attempt — a silent first address spends only its share, so
// the live second is still reached (#779).
func TestDialAddressesSilentFirstLeavesTimeForLiveSecond(t *testing.T) {
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == "93.184.215.17:443" {
			return silentDial(ctx, network, address)
		}
		client, _ := net.Pipe()
		return client, nil
	}
	start := time.Now()
	conn, err := netutil.DialAddresses(context.Background(), "tcp",
		[]string{"93.184.215.17:443", "[2606:4700::6812:273]:443"}, 4*time.Second, dial)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("DialAddresses: %v after %v; want the live second address", err, elapsed)
	}
	_ = conn.Close()
	if elapsed >= 4*time.Second {
		t.Fatalf("took %v; the silent first address spent the whole timeout", elapsed)
	}
}

// TestDialAddressesSeveralSilentTakeOneTimeout: several silent addresses
// together take no longer than one timeout, and the error names the first
// address only, as net.Dialer returns it (#779).
func TestDialAddressesSeveralSilentTakeOneTimeout(t *testing.T) {
	start := time.Now()
	_, err := netutil.DialAddresses(context.Background(), "tcp",
		[]string{"93.184.215.17:443", "93.184.215.18:443", "93.184.215.19:443"}, 3*time.Second, silentDial)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("DialAddresses succeeded over silent addresses")
	}
	if !strings.Contains(err.Error(), "93.184.215.17:443") || strings.Contains(err.Error(), "93.184.215.18") {
		t.Fatalf("error %q; want the first address's error only", err)
	}
	if elapsed >= 4*time.Second {
		t.Fatalf("took %v; want one 3s timeout shared by all attempts", elapsed)
	}
}

// TestDialAddressesReturnsFirstError: dials that refuse at once return the
// first attempt's error, not a join over every answer.
func TestDialAddressesReturnsFirstError(t *testing.T) {
	_, err := netutil.DialAddresses(context.Background(), "tcp",
		[]string{"93.184.215.17:443", "93.184.215.18:443"}, 10*time.Second, refusedDial)
	if err == nil || !strings.Contains(err.Error(), "93.184.215.17:443") || strings.Contains(err.Error(), "93.184.215.18") {
		t.Fatalf("error %v; want the first address's refusal only", err)
	}
}

// TestDialAddressesContextDeadlineWins: a context deadline earlier than the
// timeout bounds the whole dial, silent addresses included.
func TestDialAddressesContextDeadlineWins(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := netutil.DialAddresses(ctx, "tcp",
		[]string{"93.184.215.17:443", "93.184.215.18:443"}, 30*time.Second, silentDial)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("DialAddresses succeeded over silent addresses")
	}
	if elapsed >= 2*time.Second {
		t.Fatalf("took %v; want the 500ms context deadline to bound the dial", elapsed)
	}
}

// TestDialAddressesBoundsTheAddressesTried: the name's owner picks how many
// addresses it answers with, so one dial tries a bounded number of them, and
// none once the dial's time is spent or its context is canceled.
func TestDialAddressesBoundsTheAddressesTried(t *testing.T) {
	addresses := make([]string, 3000)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("93.184.%d.%d:443", i/250, i%250)
	}
	canceled, cancel := context.WithCancel(context.Background())
	defer cancel()
	for name, tc := range map[string]struct {
		ctx     context.Context
		timeout time.Duration
		dial    func(context.Context, string, string) (net.Conn, error)
		want    int
	}{
		"every address refuses": {context.Background(), 10 * time.Second, refusedDial, 16},
		"time spent":            {context.Background(), 50 * time.Millisecond, silentDial, 1},
		"context canceled": {canceled, 10 * time.Second, func(ctx context.Context, network, address string) (net.Conn, error) {
			cancel()
			return silentDial(ctx, network, address)
		}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			tried := 0
			_, err := netutil.DialAddresses(tc.ctx, "tcp", addresses, tc.timeout,
				func(ctx context.Context, network, address string) (net.Conn, error) {
					tried++
					return tc.dial(ctx, network, address)
				})
			if err == nil || !strings.Contains(err.Error(), addresses[0]) {
				t.Fatalf("error %v; want the first address's error", err)
			}
			if tried != tc.want {
				t.Fatalf("tried %d addresses, want %d", tried, tc.want)
			}
		})
	}
}
