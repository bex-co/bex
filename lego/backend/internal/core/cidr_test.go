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
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestIPAllowListEntryRejectsBareCIDR pins the post-normalization wire/store
// contract: Render's structured entry decodes, while the retired bare-string
// shape fails instead of silently losing its description.
func TestIPAllowListEntryRejectsBareCIDR(t *testing.T) {
	var got []IPAllowListEntry
	if err := json.Unmarshal([]byte(`[{"cidrBlock":"203.0.113.0/24","description":"office"}]`), &got); err != nil {
		t.Fatalf("unmarshal structured shape: %v", err)
	}
	want := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded = %+v, want %+v", got, want)
	}
	if err := json.Unmarshal([]byte(`["10.0.0.0/8"]`), &got); err == nil {
		t.Fatal("bare CIDR string unexpectedly decoded as a structured entry")
	}
}

// TestAllowListSpecConversionsRoundTrip proves wire → CR spec → wire preserves
// both fields, and that the CIDR/lift projections are inverses for the
// string-list surfaces.
func TestAllowListSpecConversionsRoundTrip(t *testing.T) {
	in := []IPAllowListEntry{{CIDRBlock: "10.0.0.0/8", Description: "office"}, {CIDRBlock: "192.0.2.0/24"}}
	spec := AllowListToSpec(in)
	if want := []appv1alpha1.IPAllowEntry{{CIDR: "10.0.0.0/8", Description: "office"}, {CIDR: "192.0.2.0/24"}}; !reflect.DeepEqual(spec, want) {
		t.Fatalf("AllowListToSpec = %+v, want %+v", spec, want)
	}
	if out := AllowListFromSpec(spec); !reflect.DeepEqual(out, in) {
		t.Fatalf("round trip changed the list: %+v -> %+v", in, out)
	}
	cidrs := AllowListCIDRs(in)
	if !reflect.DeepEqual(cidrs, []string{"10.0.0.0/8", "192.0.2.0/24"}) {
		t.Fatalf("AllowListCIDRs = %v", cidrs)
	}
	lifted := AllowListFromCIDRs(cidrs)
	if !reflect.DeepEqual(lifted, []IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}, {CIDRBlock: "192.0.2.0/24"}}) {
		t.Fatalf("AllowListFromCIDRs = %+v", lifted)
	}
	// Empty stays nil on the CR-spec projections — no fabricated empty entries
	// on a resource's desired state.
	if AllowListToSpec(nil) != nil || AllowListFromSpec(nil) != nil || AllowListFromCIDRs(nil) != nil {
		t.Fatal("nil list must project to a nil spec everywhere")
	}
	// AllowListCIDRs is the exception, and deliberately so: it is a read-side
	// RESPONSE projection whose value is served as {"cidrs": …}, where a nil
	// would print `null` against a declared array (w4/m116/t006).
	if got := AllowListCIDRs(nil); got == nil || len(got) != 0 {
		t.Fatalf("AllowListCIDRs(nil) = %#v, want an empty non-nil []string", got)
	}
}

// TestValidateAllowListNamesTheBadEntry pins the failure mode: a malformed
// CIDR is ErrBadRequest and the error names the offending entry by its index,
// never its value (w22/m1214), while the free-text description is never
// validated.
func TestValidateAllowListNamesTheBadEntry(t *testing.T) {
	err := ValidateAllowList([]IPAllowListEntry{
		{CIDRBlock: "10.0.0.0/8", Description: "fine"},
		{CIDRBlock: "not-a-cidr", Description: "still accepted as text"},
	})
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("want ErrBadRequest, got %v", err)
	}
	if !strings.Contains(err.Error(), "ipAllowList[1]") || strings.Contains(err.Error(), "not-a-cidr") {
		t.Fatalf("error must name the offending entry by index and not repeat it, got %q", err.Error())
	}
	if err := ValidateAllowList([]IPAllowListEntry{{CIDRBlock: "10.0.0.0/8", Description: "any text at all — never validated"}}); err != nil {
		t.Fatalf("valid CIDR with free-text description must pass, got %v", err)
	}
}

// AllowListArgs.Refusal restates ValidateAllowList's refusal, whatever wraps
// it, under the argument the call sent, and passes every other answer through
// (w34-routine/574).
func TestAllowListRefusalNamesTheArgumentSent(t *testing.T) {
	bad := []IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}, {CIDRBlock: "not-a-cidr"}}
	const notCIDR = " is not a valid CIDR block, such as 203.0.113.0/24"
	tooMany := make([]IPAllowListEntry, MaxAllowListEntries+1)
	for _, tc := range []struct {
		name    string
		err     error
		entries []IPAllowListEntry
		want    string
	}{
		{"entries", ValidateAllowList(bad), bad, "bad request: entries[1].cidrBlock" + notCIDR},
		{"cidrs", ValidateAllowList(bad), nil, "bad request: cidrs[1]" + notCIDR},
		{"too many entries", ValidateAllowList(tooMany), tooMany, "bad request: entries has 1001 entries; the limit is 1000"},
		{"too many cidrs", ValidateAllowList(tooMany), nil, "bad request: cidrs has 1001 entries; the limit is 1000"},
	} {
		got := SetAllowListArgs.Refusal(tc.err, tc.entries)
		if got == nil || got.Error() != tc.want || !errors.Is(got, ErrBadRequest) {
			t.Errorf("%s = %v, want the bad request %q", tc.name, got, tc.want)
		}
	}
	other := BadEntry("readReplicas", 0, "needs a name")
	if got := SetAllowListArgs.Refusal(other, bad); got != other {
		t.Errorf("another refusal = %v, want it unchanged", got)
	}
	if got := SetAllowListArgs.Refusal(nil, bad); got != nil {
		t.Errorf("no refusal = %v, want nil", got)
	}
}

// round-21 finding 8: the write validator must reject any CIDR the SNI proxies'
// enforcement parser (netip.ParsePrefix) rejects. net.ParseCIDR accepted a
// zero-padded prefix length like "10.0.0.0/024" that netip.ParsePrefix refuses,
// so a value valid at write time became unparseable at enforcement — deleting
// the tenant's route and pinning the fleet-wide proxy health gauge to unhealthy.
func TestValidateCIDRsRejectsZeroPaddedPrefixLength(t *testing.T) {
	for _, bad := range []string{"10.0.0.0/024", "10.0.0.0/08", "192.168.0.0/016"} {
		if err := ValidateCIDRs("ipAllowList", []string{bad}); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("ValidateCIDRs(%q): want ErrBadRequest, got %v", bad, err)
		}
	}
	// The canonical forms the platform itself emits must still pass.
	for _, ok := range []string{"0.0.0.0/0", "::/0", "255.255.255.255/32", "10.0.0.0/24", "10.0.0.5/32"} {
		if err := ValidateCIDRs("ipAllowList", []string{ok}); err != nil {
			t.Fatalf("ValidateCIDRs(%q): want nil, got %v", ok, err)
		}
	}
	// DefaultEnvironmentAllowList seeds the row and must validate.
	if err := ValidateAllowList(DefaultEnvironmentAllowList()); err != nil {
		t.Fatalf("DefaultEnvironmentAllowList must validate, got %v", err)
	}
}

// round-5 finding 15: an unbounded allowlist is materialized into the shared
// SNI proxies and scanned per handshake, so both validators cap cardinality.
func TestValidateAllowListRejectsExcessCardinality(t *testing.T) {
	entries := make([]IPAllowListEntry, MaxAllowListEntries+1)
	for i := range entries {
		entries[i] = IPAllowListEntry{CIDRBlock: "10.0.0.0/8"}
	}
	if err := ValidateAllowList(entries); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("over-cap ValidateAllowList: want ErrBadRequest, got %v", err)
	}
	cidrs := make([]string, MaxAllowListEntries+1)
	for i := range cidrs {
		cidrs[i] = "10.0.0.0/8"
	}
	if err := ValidateCIDRs("ipAllowList", cidrs); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("over-cap ValidateCIDRs: want ErrBadRequest, got %v", err)
	}
	// Exactly at the cap is still accepted.
	if err := ValidateAllowList(entries[:MaxAllowListEntries]); err != nil {
		t.Fatalf("at-cap ValidateAllowList must pass, got %v", err)
	}
}

func TestResolveAllowListInputs(t *testing.T) {
	entries := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	got, err := ResolveAllowListInputs(FieldAllowListArgs, entries, true, nil, false)
	if err != nil || !reflect.DeepEqual(got, entries) {
		t.Fatalf("structured only = %+v, %v", got, err)
	}
	got, err = ResolveAllowListInputs(FieldAllowListArgs, nil, false, []string{"192.0.2.0/24"}, true)
	if err != nil || !reflect.DeepEqual(got, []IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}}) {
		t.Fatalf("legacy only = %+v, %v", got, err)
	}
	got, err = ResolveAllowListInputs(
		FieldAllowListArgs, []IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}}, true,
		[]string{"192.0.2.0/24"}, true,
	)
	if err != nil || len(got) != 1 {
		t.Fatalf("equivalent dual inputs = %+v, %v", got, err)
	}
	_, err = ResolveAllowListInputs(FieldAllowListArgs, entries, true, []string{"203.0.113.0/24"}, true)
	if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "ipAllowList and ipAllowListEntries are set to conflicting values") {
		t.Fatalf("description-dropping dual input must conflict with ipAllowList/ipAllowListEntries, got %v", err)
	}
	_, err = ResolveAllowListInputs(SetAllowListArgs, entries, true, []string{"203.0.113.0/24"}, true)
	if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "cidrs and entries are set to conflicting values") {
		t.Fatalf("a dual input is refused under the arguments the call sent, got %v", err)
	}
	got, err = ResolveAllowListInputs(FieldAllowListArgs, []IPAllowListEntry{}, true, nil, false)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("explicit structured clear = %#v, %v", got, err)
	}
}

// w8/m157: on a web service or a static site an explicitly empty rule set
// blocks every source, as on Render. The spec cannot hold "empty", so it is
// saved as the deny-all placeholder. w8/284: an untouched service reads
// Render's default rule, and any other list reads back as written.
func TestServiceAllowListSaveAndRead(t *testing.T) {
	office := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	for _, tc := range []struct {
		name      string
		written   []IPAllowListEntry
		saved     []appv1alpha1.IPAllowEntry
		readsBack []IPAllowListEntry
	}{
		{"an empty list blocks", []IPAllowListEntry{}, []appv1alpha1.IPAllowEntry{{CIDR: DenyAllCIDR}}, []IPAllowListEntry{}},
		{"Render's default rule saves no rule", []IPAllowListEntry{{CIDRBlock: "0.0.0.0/0", Description: "everywhere"}}, nil, ServiceDefaultAllowList()},
		{"the allow-all pair read before w8/284 saves no rule", UnrestrictedAllowList(), nil, ServiceDefaultAllowList()},
		{"an allow-all rule with its own description is saved as written",
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0", Description: "office VPN fallback"}},
			[]appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0", Description: "office VPN fallback"}},
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0", Description: "office VPN fallback"}}},
		{"a bare 0.0.0.0/0 is saved as written",
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}},
			[]appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0"}},
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}}},
		{"a rule is saved as written", office, []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}, office},
		{"a rule beside allow-all is saved as written",
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}, {CIDRBlock: "203.0.113.0/24"}},
			[]appv1alpha1.IPAllowEntry{{CIDR: "0.0.0.0/0"}, {CIDR: "203.0.113.0/24"}},
			[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}, {CIDRBlock: "203.0.113.0/24"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := ServiceAllowListToSpec(tc.written)
			if !reflect.DeepEqual(saved, tc.saved) {
				t.Fatalf("saved = %#v, want %#v", saved, tc.saved)
			}
			read := ServiceAllowList(true, saved)
			if read == nil || !reflect.DeepEqual(read, tc.readsBack) {
				t.Fatalf("read = %#v, want %#v", read, tc.readsBack)
			}
			// Writing back what was read keeps access as it is.
			if again := ServiceAllowListToSpec(read); !reflect.DeepEqual(again, saved) {
				t.Errorf("saving what was read = %#v, want %#v", again, saved)
			}
		})
	}
	// A type with no public endpoint has no rule and reads none.
	if got := ServiceAllowList(false, nil); got != nil {
		t.Errorf("a private service reads %#v, want no list", got)
	}
	// What the operator enforces for a blocked service is the placeholder, a
	// range no source matches.
	if !ServiceBlocksAll(ServiceAllowListToSpec(nil)) || ServiceBlocksAll(nil) {
		t.Error("ServiceBlocksAll must hold for the saved empty list and not for an absent one")
	}
}

// An adapter that was sent an empty list hands on an empty list, never nil:
// nil is the omitted field, and on a service the two differ (w8/m157).
func TestResolveAllowListInputsKeepsAnEmptyListApartFromAnOmittedOne(t *testing.T) {
	if got, err := ResolveAllowListInputs(FieldAllowListArgs, nil, false, nil, false); err != nil || got != nil {
		t.Errorf("omitted = %#v, %v; want nil", got, err)
	}
	for name, got := range map[string][]IPAllowListEntry{
		"entries": mustResolve(t, []IPAllowListEntry{}, true, nil, false),
		"cidrs":   mustResolve(t, nil, false, []string{}, true),
		"both":    mustResolve(t, []IPAllowListEntry{}, true, []string{}, true),
	} {
		if got == nil || len(got) != 0 {
			t.Errorf("%s sent empty = %#v, want an empty non-nil list", name, got)
		}
	}
}

func mustResolve(t *testing.T, entries []IPAllowListEntry, entriesSet bool, cidrs []string, cidrsSet bool) []IPAllowListEntry {
	t.Helper()
	got, err := ResolveAllowListInputs(FieldAllowListArgs, entries, entriesSet, cidrs, cidrsSet)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// w8/284: a service's flat ["0.0.0.0/0"] is Render's default rule, and a
// service list that admits no IPv4 source restricts.
func TestServiceAllowListInputsAndRestriction(t *testing.T) {
	read := ServiceDefaultAllowList()
	if got := ServiceAllowListFromCIDRs([]string{"0.0.0.0/0"}); !reflect.DeepEqual(got, read) {
		t.Errorf("flat 0.0.0.0/0 = %v, want Render's default", got)
	}
	if got := ServiceAllowListFromCIDRs([]string{"203.0.113.0/24"}); !reflect.DeepEqual(got, []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}) {
		t.Errorf("flat rule = %v, want it as written", got)
	}
	for _, tc := range []struct {
		entries   []IPAllowListEntry
		restricts bool
	}{
		{[]IPAllowListEntry{}, true},
		{read, false},
		{UnrestrictedAllowList(), false},
		{[]IPAllowListEntry{{CIDRBlock: "0.0.0.0/0", Description: "office VPN fallback"}}, false},
		{[]IPAllowListEntry{{CIDRBlock: "::/0"}}, true},
		{[]IPAllowListEntry{{CIDRBlock: "203.0.113.0/24"}}, true},
	} {
		if got := RestrictsServiceInbound(tc.entries); got != tc.restricts {
			t.Errorf("RestrictsServiceInbound(%v) = %v, want %v", tc.entries, got, tc.restricts)
		}
	}
}

func TestSameIPLayer(t *testing.T) {
	office, open := []string{"203.0.113.1/32"}, []string{"0.0.0.0/0", "::/0"}
	for _, tc := range []struct {
		a, b []string
		want bool
	}{
		{office, office, true},
		{open, nil, true},
		{open, []string{"0.0.0.0/0"}, true},
		{office, nil, false},
		{office, open, false},
		{[]string{DenyAllCIDR}, nil, false},
		{[]string{"::/0"}, open, false},
	} {
		if got := SameIPLayer(tc.a, tc.b); got != tc.want {
			t.Errorf("SameIPLayer(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
		if got := SameIPLayer(tc.b, tc.a); got != tc.want {
			t.Errorf("SameIPLayer(%v, %v) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}

// What counts as widening, on the rules as reads report them: only the
// addresses let in, never how the rules are written.
func TestAllowListWidens(t *testing.T) {
	rules := AllowListFromCIDRs
	office := rules([]string{"203.0.113.0/24"})
	for _, tc := range []struct {
		name     string
		from, to []IPAllowListEntry
		want     bool
	}{
		{"the same rules", office, office, false},
		{"only descriptions change", office, []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}, false},
		{"order and repeats", rules([]string{"203.0.113.0/24", "10.0.0.0/8"}), rules([]string{"10.0.0.0/8", "203.0.113.0/24", "10.0.0.0/8"}), false},
		{"host bits are masked", office, rules([]string{"203.0.113.9/24"}), false},
		{"every rule removed", office, nil, false},
		{"still no rule", nil, []IPAllowListEntry{}, false},
		{"a first rule", nil, office, true},
		{"one address of the range", office, rules([]string{"203.0.113.7/32"}), false},
		{"the range around it", rules([]string{"203.0.113.7/32"}), office, true},
		{"a second range", office, rules([]string{"203.0.113.0/24", "198.51.100.7/32"}), true},
		{"another range instead", office, rules([]string{"198.51.100.0/24"}), true},
		{"a range split in two", office, rules([]string{"203.0.113.0/25", "203.0.113.128/25"}), false},
		{"two halves joined", rules([]string{"203.0.113.0/25", "203.0.113.128/25"}), office, false},
		{"uneven parts joined", rules([]string{"203.0.113.128/25", "203.0.113.64/26", "203.0.113.0/26"}), office, false},
		{"parts with a gap joined", rules([]string{"203.0.113.128/25", "203.0.113.64/26", "203.0.113.0/27"}), office, true},
		{"overlapping ranges joined", rules([]string{"203.0.112.0/24", "203.0.113.0/24", "203.0.113.0/25"}), rules([]string{"203.0.112.0/23"}), false},
		{"an IPv6 range beside an IPv4 one", office, rules([]string{"203.0.113.0/24", "2001:db8::/32"}), true},
		{"an IPv6 range inside another", rules([]string{"2001:db8::/32"}), rules([]string{"2001:db8:1::/48"}), false},
		{"every IPv6 address adds no IPv4 one", rules([]string{"::/0"}), office, true},
		// The rule for every IPv4 address lets in every IPv6 one too.
		{"every IPv4 address already lets in IPv6", rules([]string{"0.0.0.0/0"}), UnrestrictedAllowList(), false},
		{"both halves of IPv4 do not", rules([]string{"0.0.0.0/1", "128.0.0.0/1"}), rules([]string{"0.0.0.0/0"}), true},
		{"both halves beside every IPv6 address do", rules([]string{"0.0.0.0/1", "128.0.0.0/1", "::/0"}), rules([]string{"0.0.0.0/0"}), false},
		// An IPv6 spelling of an IPv4 range is that range.
		{"IPv4 spelled as IPv6", rules([]string{"::/0"}), rules([]string{"::ffff:0:0/96"}), true},
		{"a held range spelled as IPv6", office, rules([]string{"::ffff:203.0.113.0/120"}), false},
		{"every address from a private datastore", EffectiveAllowList(false, AllowListToSpec(UnrestrictedAllowList())), EffectiveAllowList(true, nil), true},
		{"a private datastore's kept rules", EffectiveAllowList(false, nil), EffectiveAllowList(false, AllowListToSpec(office)), false},
		{"an untouched service's default", ServiceAllowList(true, nil), UnrestrictedAllowList(), false},
		{"a blocked service reopened", ServiceAllowList(true, ServiceAllowListToSpec(nil)), ServiceDefaultAllowList(), true},
		{"a service blocked", ServiceDefaultAllowList(), ServiceAllowList(true, ServiceAllowListToSpec(nil)), false},
	} {
		if got := AllowListWidens(tc.from, tc.to); got != tc.want {
			t.Errorf("%s: %v to %v widens = %v, want %v", tc.name, AllowListCIDRs(tc.from), AllowListCIDRs(tc.to), got, tc.want)
		}
	}
}

// AllowListWidens agrees with asking every address, on random rules over one
// small IPv4 and one small IPv6 range.
func TestAllowListWidensAgreesWithEveryAddress(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	universe := []netip.Prefix{netip.MustParsePrefix("198.51.100.0/27"), netip.MustParsePrefix("2001:db8::/123")}
	var addrs []netip.Addr
	for _, u := range universe {
		for a := u.Addr(); u.Contains(a); a = a.Next() {
			addrs = append(addrs, a)
		}
	}
	randomRules := func() []IPAllowListEntry {
		out := make([]IPAllowListEntry, rng.IntN(7))
		for i := range out {
			a := addrs[rng.IntN(len(addrs))]
			out[i].CIDRBlock = netip.PrefixFrom(a, a.BitLen()-rng.IntN(6)).String()
		}
		return out
	}
	admits := func(rules []IPAllowListEntry, a netip.Addr) bool {
		return slices.ContainsFunc(rules, func(e IPAllowListEntry) bool { return netip.MustParsePrefix(e.CIDRBlock).Contains(a) })
	}
	widened := 0
	for range 20000 {
		from, to := randomRules(), randomRules()
		want := slices.ContainsFunc(addrs, func(a netip.Addr) bool { return admits(to, a) && !admits(from, a) })
		if got := AllowListWidens(from, to); got != want {
			t.Fatalf("%v to %v widens = %v, want %v", AllowListCIDRs(from), AllowListCIDRs(to), got, want)
		}
		if want {
			widened++
		}
	}
	if widened == 0 || widened == 20000 {
		t.Fatalf("%d of 20000 random changes widened; the rules are not varied", widened)
	}
}
