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
	"reflect"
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
// CIDR is ErrBadRequest and the error names the offending value, while the
// free-text description is never validated.
func TestValidateAllowListNamesTheBadEntry(t *testing.T) {
	err := ValidateAllowList([]IPAllowListEntry{
		{CIDRBlock: "10.0.0.0/8", Description: "fine"},
		{CIDRBlock: "not-a-cidr", Description: "still accepted as text"},
	})
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("want ErrBadRequest, got %v", err)
	}
	if !strings.Contains(err.Error(), `"not-a-cidr"`) {
		t.Fatalf("error must name the offending entry, got %q", err.Error())
	}
	if err := ValidateAllowList([]IPAllowListEntry{{CIDRBlock: "10.0.0.0/8", Description: "any text at all — never validated"}}); err != nil {
		t.Fatalf("valid CIDR with free-text description must pass, got %v", err)
	}
}

// round-21 finding 8: the write validator must reject any CIDR the SNI proxies'
// enforcement parser (netip.ParsePrefix) rejects. net.ParseCIDR accepted a
// zero-padded prefix length like "10.0.0.0/024" that netip.ParsePrefix refuses,
// so a value valid at write time became unparseable at enforcement — deleting
// the tenant's route and pinning the fleet-wide proxy health gauge to unhealthy.
func TestValidateCIDRsRejectsZeroPaddedPrefixLength(t *testing.T) {
	for _, bad := range []string{"10.0.0.0/024", "10.0.0.0/08", "192.168.0.0/016"} {
		if err := ValidateCIDRs([]string{bad}); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("ValidateCIDRs(%q): want ErrBadRequest, got %v", bad, err)
		}
	}
	// The canonical forms the platform itself emits must still pass.
	for _, ok := range []string{"0.0.0.0/0", "::/0", "255.255.255.255/32", "10.0.0.0/24", "10.0.0.5/32"} {
		if err := ValidateCIDRs([]string{ok}); err != nil {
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
	if err := ValidateCIDRs(cidrs); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("over-cap ValidateCIDRs: want ErrBadRequest, got %v", err)
	}
	// Exactly at the cap is still accepted.
	if err := ValidateAllowList(entries[:MaxAllowListEntries]); err != nil {
		t.Fatalf("at-cap ValidateAllowList must pass, got %v", err)
	}
}

func TestResolveAllowListInputs(t *testing.T) {
	entries := []IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	got, err := ResolveAllowListInputs(entries, true, nil, false)
	if err != nil || !reflect.DeepEqual(got, entries) {
		t.Fatalf("structured only = %+v, %v", got, err)
	}
	got, err = ResolveAllowListInputs(nil, false, []string{"192.0.2.0/24"}, true)
	if err != nil || !reflect.DeepEqual(got, []IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}}) {
		t.Fatalf("legacy only = %+v, %v", got, err)
	}
	got, err = ResolveAllowListInputs(
		[]IPAllowListEntry{{CIDRBlock: "192.0.2.0/24"}}, true,
		[]string{"192.0.2.0/24"}, true,
	)
	if err != nil || len(got) != 1 {
		t.Fatalf("equivalent dual inputs = %+v, %v", got, err)
	}
	_, err = ResolveAllowListInputs(entries, true, []string{"203.0.113.0/24"}, true)
	if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), "ipAllowList and ipAllowListEntries are set to conflicting values") {
		t.Fatalf("description-dropping dual input must conflict with ipAllowList/ipAllowListEntries, got %v", err)
	}
	got, err = ResolveAllowListInputs([]IPAllowListEntry{}, true, nil, false)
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
	if got, err := ResolveAllowListInputs(nil, false, nil, false); err != nil || got != nil {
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
	got, err := ResolveAllowListInputs(entries, entriesSet, cidrs, cidrsSet)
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

// An allow list is a union at enforcement (a source matching any entry is
// admitted), so one allow-all entry admits every source of its family
// whatever narrower entries accompany it: adding an entry can only admit
// more, never restrict more. RestrictsInbound must agree with
// EnvironmentACLBearing's allow-list leg (and the dashboard's mirror of it)
// on every list, mixed ones included.
func TestRestrictsInboundAllowAllEntryAdmitsEverySource(t *testing.T) {
	allowAll4 := IPAllowListEntry{CIDRBlock: "0.0.0.0/0"}
	allowAll6 := IPAllowListEntry{CIDRBlock: "::/0"}
	office := IPAllowListEntry{CIDRBlock: "203.0.113.0/24", Description: "office"}
	other := IPAllowListEntry{CIDRBlock: "198.51.100.0/24"}
	for _, tc := range []struct {
		name       string
		entries    []IPAllowListEntry
		restricts  bool // RestrictsInbound
		serviceRes bool // RestrictsServiceInbound (IPv4-only reachability)
	}{
		{"omitted", nil, true, true},
		{"empty deny-all", []IPAllowListEntry{}, true, true},
		{"allow-all v4", []IPAllowListEntry{allowAll4}, false, false},
		{"allow-all v6", []IPAllowListEntry{allowAll6}, false, true},
		{"allow-all pair", []IPAllowListEntry{allowAll4, allowAll6}, false, false},
		{"narrow only", []IPAllowListEntry{office}, true, true},
		{"two narrow", []IPAllowListEntry{office, other}, true, true},
		{"allow-all v4 beside narrow", []IPAllowListEntry{office, allowAll4}, false, false},
		{"allow-all v6 beside narrow", []IPAllowListEntry{other, allowAll6}, false, true},
		{"allow-all pair beside narrow", []IPAllowListEntry{allowAll4, office, allowAll6}, false, false},
	} {
		if got := RestrictsInbound(tc.entries); got != tc.restricts {
			t.Errorf("%s: RestrictsInbound(%v) = %v, want %v", tc.name, tc.entries, got, tc.restricts)
		}
		if got := RestrictsServiceInbound(tc.entries); got != tc.serviceRes {
			t.Errorf("%s: RestrictsServiceInbound(%v) = %v, want %v", tc.name, tc.entries, got, tc.serviceRes)
		}
		if got := EnvironmentACLBearing("", false, tc.entries); got != tc.restricts {
			t.Errorf("%s: EnvironmentACLBearing allow-list leg = %v, want %v (agreeing with RestrictsInbound)", tc.name, got, tc.restricts)
		}
	}
}
