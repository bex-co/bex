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

package sshgateway

import (
	"net"
	"net/netip"
	"testing"

	"github.com/bex-co/bex/lego/types/netutil"
)

// refusedAddressSamples has one address in each range that is not public.
// Add a line here with every range added to deniedEgressPrefixes or to
// netutil's specialPurposePrefixes.
var refusedAddressSamples = map[string]string{
	"0.0.0.0/8":       "0.1.2.3",
	"10.0.0.0/8":      "10.0.0.1",
	"100.64.0.0/10":   "100.64.0.1",
	"127.0.0.0/8":     "127.0.0.1",
	"169.254.0.0/16":  "169.254.1.1",
	"172.16.0.0/12":   "172.16.0.1",
	"192.0.0.0/24":    "192.0.0.8",
	"192.0.2.0/24":    "192.0.2.10",
	"192.88.99.0/24":  "192.88.99.1",
	"192.168.0.0/16":  "192.168.1.1",
	"198.18.0.0/15":   "198.19.0.1",
	"198.51.100.0/24": "198.51.100.5",
	"203.0.113.0/24":  "203.0.113.9",
	"224.0.0.0/4":     "239.1.2.3",
	"240.0.0.0/4":     "255.255.255.255",
	"::/128":          "::",
	"::1/128":         "::1",
	"::/96":           "::192.0.2.10",
	"::ffff:0:0:0/96": "::ffff:0:192.0.2.10",
	"64:ff9b::/96":    "64:ff9b::192.0.2.10",
	"64:ff9b:1::/48":  "64:ff9b:1::192.0.2.10",
	"100::/64":        "100::1",
	"2001::/32":       "2001::1",
	"2001:2::/48":     "2001:2::1",
	"2001:db8::/32":   "2001:db8::1",
	"2002::/16":       "2002:c000:20a::1",
	"3fff::/20":       "3fff:fff::1",
	"5f00::/16":       "5f00::1",
	"fc00::/7":        "fd00::1",
	"fe80::/10":       "fe80::1",
	"fec0::/10":       "fec0::1",
	"ff00::/8":        "ff0e::1",
}

// TestRefusedAddressListsAgree holds the gateway proxies' list and the one in
// netutil together: each refuses every range, and neither refuses a public
// address.
func TestRefusedAddressListsAgree(t *testing.T) {
	check := func(raw string, refused bool) {
		t.Helper()
		if got := BlockedEgressAddr(netip.MustParseAddr(raw), nil); got != refused {
			t.Errorf("BlockedEgressAddr(%s) = %v, want %v", raw, got, refused)
		}
		if got := netutil.UnsafeOriginIP(net.ParseIP(raw)); got != refused {
			t.Errorf("netutil.UnsafeOriginIP(%s) = %v, want %v", raw, got, refused)
		}
	}
	for cidr, sample := range refusedAddressSamples {
		if !netip.MustParsePrefix(cidr).Contains(netip.MustParseAddr(sample)) {
			t.Errorf("sample %s is outside %s", sample, cidr)
		}
		check(sample, true)
	}
	for _, public := range []string{"1.1.1.1", "::ffff:1.1.1.1", "2606:4700:4700::1111"} {
		check(public, false)
	}
	for _, prefix := range deniedEgressPrefixes {
		if _, ok := refusedAddressSamples[prefix.String()]; !ok {
			t.Errorf("%s has no line in refusedAddressSamples", prefix)
		}
	}
}
