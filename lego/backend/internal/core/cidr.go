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
	"errors"
	"fmt"
	"net/netip"
	"slices"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ValidateCIDRs rejects any entry that is not a valid CIDR with ErrBadRequest —
// the shared gate for every ipAllowList write path (postgres + keyvalue +
// environments, create and set alike), so a bad entry is a 400 before anything
// lands in a CR spec or store row.
//
// It parses with netip.ParsePrefix, the exact grammar the pg-sni-proxy /
// kv-sni-proxy enforcement path uses (internal/sniproxy/allowlist.go). The two
// parsers must agree: net.ParseCIDR accepts zero-padded prefix lengths like
// "10.0.0.0/024" that netip.ParsePrefix rejects, so validating with the looser
// parser would admit a value that is unparseable at enforcement time — which
// deletes the route and pins the shared proxy health gauge to unhealthy for
// every tenant (round-21 finding 8).
//
// field is the argument the caller sent the list as, which a refusal names.
func ValidateCIDRs(field string, cidrs []string) error {
	if len(cidrs) > MaxAllowListEntries {
		return &allowListError{field: field, tooMany: len(cidrs)}
	}
	for i, c := range cidrs {
		if _, err := netip.ParsePrefix(c); err != nil {
			return &allowListError{field: field, index: i}
		}
	}
	return nil
}

// allowListError is ValidateCIDRs' refusal, a bad request. It keeps what is
// wrong apart from the argument it names, so an adapter can restate a
// service's refusal under the argument the call sent (AllowListArgs.Refusal).
type allowListError struct {
	field   string // the argument the list was sent as
	member  string // ".cidrBlock" when that argument's entries are objects
	index   int    // the entry that is no CIDR block
	tooMany int    // the list's length when that is what is wrong, else 0
	rule    string // why the resource takes no list at all, else "" (AllowListNotApplicable)
}

func (e *allowListError) Error() string {
	if e.rule != "" {
		return fmt.Sprintf("%v: %s %s", ErrBadRequest, e.field, e.rule)
	}
	if e.tooMany > 0 {
		return fmt.Sprintf("%v: %s has %d entries; the limit is %d", ErrBadRequest, e.field, e.tooMany, MaxAllowListEntries)
	}
	return fmt.Sprintf("%v: %s[%d]%s is not a valid CIDR block, such as 203.0.113.0/24", ErrBadRequest, e.field, e.index, e.member)
}

func (e *allowListError) Unwrap() error { return ErrBadRequest }

// RefusedAllowListEntry is the index of the entry ValidateCIDRs refused as no
// CIDR block, and false for any other error.
func RefusedAllowListEntry(err error) (int, bool) {
	var bad *allowListError
	if errors.As(err, &bad) && bad.tooMany == 0 && bad.rule == "" {
		return bad.index, true
	}
	return 0, false
}

// AllowListNotApplicable refuses a list sent for a resource that takes none.
// rule follows the argument's name ("applies only to …"), which
// AllowListArgs.Refusal restates as it does a bad entry's.
func AllowListNotApplicable(rule string) error {
	return &allowListError{field: "ipAllowList", rule: rule}
}

// AllowListArgs names the two arguments a write takes one rule set in: Entries,
// {cidrBlock, description} objects, and CIDRs, plain strings. Entries wins when
// both are sent (AllowListOrCIDRs).
type AllowListArgs struct{ Entries, CIDRs string }

var (
	// FieldAllowListArgs is the pair where the list is one setting among
	// several: the GraphQL and MCP creates and the environment mutations.
	FieldAllowListArgs = AllowListArgs{Entries: "ipAllowListEntries", CIDRs: "ipAllowList"}
	// SetAllowListArgs is the pair of a write whose one job is to replace the
	// list: the set*IpAllowList mutations and REST's PUT …/ip-allow-list.
	SetAllowListArgs = AllowListArgs{Entries: "entries", CIDRs: "cidrs"}
	// PatchAllowListArgs is the pair of the MCP update tools
	// (ResolveAllowListPatch).
	PatchAllowListArgs = AllowListArgs{Entries: "ipAllowList", CIDRs: "ipAllowListCidrs"}
)

// Refusal restates err under the argument the call sent the rule set in, when
// err is ValidateAllowList's or AllowListNotApplicable's, which say ipAllowList
// whatever the call sent (w34-routine/574). Every other error, and nil, is
// returned as it is. An adapter passes it what the service answered, so the
// access check still comes before any judgment of the list.
func (a AllowListArgs) Refusal(err error, entries []IPAllowListEntry) error {
	var bad *allowListError
	if !errors.As(err, &bad) {
		return err
	}
	named := *bad
	named.field, named.member = a.CIDRs, ""
	if entries != nil {
		named.field, named.member = a.Entries, ".cidrBlock"
	}
	return &named
}

// IPAllowListEntry is Render's ipAllowList wire shape (components.schemas
// cidrBlockAndDescription: {cidrBlock, description}), verified against the
// render-oss/cli generated client (`client.CidrBlockAndDescription`) — a bare
// CIDR-string array breaks the CLI's decode of create/get/list on postgres and
// key-value alike. Shared by the postgres, keyvalue, and environments features
// (w4/m24) so the three surfaces speak one entry shape; both fields persist end
// to end (the Database/KeyValue CR's spec.ipAllowList and the environments
// store row carry {cidr, description} entries), and an empty description reads
// back empty — never fabricated.
type IPAllowListEntry struct {
	CIDRBlock   string `json:"cidrBlock" jsonschema:"the IPv4 or IPv6 range to allow, in CIDR form: 203.0.113.0/24, or 203.0.113.7/32 for one address"`
	Description string `json:"description" jsonschema:"a note shown with the range, in any words; an empty string for none"`
}

// AllowListToSpec / AllowListFromSpec convert between the wire entries and the
// CR's product-neutral {cidr, description} spec entries — the persistence seam
// postgres and keyvalue share.
func AllowListToSpec(entries []IPAllowListEntry) []appv1alpha1.IPAllowEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]appv1alpha1.IPAllowEntry, len(entries))
	for i, e := range entries {
		out[i] = appv1alpha1.IPAllowEntry{CIDR: e.CIDRBlock, Description: e.Description}
	}
	return out
}

func AllowListFromSpec(list []appv1alpha1.IPAllowEntry) []IPAllowListEntry {
	if len(list) == 0 {
		return nil
	}
	out := make([]IPAllowListEntry, len(list))
	for i, e := range list {
		out[i] = IPAllowListEntry{CIDRBlock: e.CIDR, Description: e.Description}
	}
	return out
}

// UnrestrictedAllowList is the rule pair that admits every source of both
// address families. It carries no descriptions: it is how every Postgres
// create (w2/038, w8/157, w4/553) saves an omitted list, and how every read
// spells a public datastore with no saved rules (EffectiveAllowList).
func UnrestrictedAllowList() []IPAllowListEntry {
	return []IPAllowListEntry{{CIDRBlock: "0.0.0.0/0"}, {CIDRBlock: "::/0"}}
}

// ServiceDefaultAllowList is the rule a web service or static site nobody has
// restricted reads: Render's default, one entry, 0.0.0.0/0 "everywhere"
// (w8/284).
func ServiceDefaultAllowList() []IPAllowListEntry {
	return []IPAllowListEntry{{CIDRBlock: "0.0.0.0/0", Description: "everywhere"}}
}

// ServiceAllowListFromCIDRs is a service's rule set written in the flat CIDR
// form, which reads ["0.0.0.0/0"] for a service nobody restricted. That form
// cannot carry descriptions, so writing back what it read is Render's default
// rule, not a bare 0.0.0.0/0 saved as written (w8/284).
func ServiceAllowListFromCIDRs(cidrs []string) []IPAllowListEntry {
	if entries := AllowListFromCIDRs(cidrs); !slices.Equal(AllowListCIDRs(entries), AllowListCIDRs(ServiceDefaultAllowList())) {
		return entries
	}
	return ServiceDefaultAllowList()
}

// EffectiveAllowList is a datastore's external access as every read reports
// it: REST, GraphQL, MCP and the Blueprint export (w4/m315). Render has no
// public toggle, and its clients read an empty list as "external connections
// blocked", so the list alone has to say whether the store is reachable:
//
//   - private: [], whatever inactive rules it keeps;
//   - public with no saved rules: UnrestrictedAllowList;
//   - otherwise its saved rules.
//
// Never nil: Render's schema marks ipAllowList required, and a strict
// generated client treats a missing or null one as a decode failure (w6/m109).
// Writes are unchanged (a nonempty
// list publishes, an empty one unpublishes), so writing back what was read
// keeps access as it is.
func EffectiveAllowList(public bool, list []appv1alpha1.IPAllowEntry) []IPAllowListEntry {
	switch {
	case !public:
		return []IPAllowListEntry{}
	case len(list) == 0:
		return UnrestrictedAllowList()
	}
	return AllowListFromSpec(list)
}

// AllowListPatchChanges reports whether a datastore PATCH's ipAllowList and
// public fields, applied as postgres and keyvalue apply them (a list publishes
// when nonempty, an explicit public wins), change the rules in effect on a
// store that is public with list now: the access-control change a protected
// environment keeps to Admins (w4/m594). Re-sending what a read returned
// changes nothing, so it is no change.
func AllowListPatchChanges(public bool, list []appv1alpha1.IPAllowEntry, patchList *[]IPAllowListEntry, patchPublic *bool) bool {
	nextPublic, nextList := public, list
	if patchList != nil {
		nextPublic, nextList = len(*patchList) > 0, AllowListToSpec(*patchList)
	}
	if patchPublic != nil {
		nextPublic = *patchPublic
	}
	return AllowListChanged(public, list, nextPublic, nextList)
}

// AllowListChanged reports whether a datastore's rules in effect
// (EffectiveAllowList) differ between two states: what a write that changed
// them records as Render's UpdateIPAllowListEvent (w8-routine/433).
func AllowListChanged(fromPublic bool, from []appv1alpha1.IPAllowEntry, toPublic bool, to []appv1alpha1.IPAllowEntry) bool {
	return !slices.Equal(EffectiveAllowList(fromPublic, from), EffectiveAllowList(toPublic, to))
}

// AllowListWidens reports whether to lets in an address from does not: what an
// app a person connected over OAuth may not do to the inbound IP rules of a
// Postgres, a Key Value or a service (ADR012 § 7). Both are rules as reads
// report them (EffectiveAllowList, ServiceAllowList), so a private datastore
// and a blocked service let nobody in, whatever rules they keep. Only the
// addresses count: a description, the order, a repeated rule and one range
// written as several change none.
func AllowListWidens(from, to []IPAllowListEntry) bool {
	held := admittedRanges(from)
	return slices.ContainsFunc(admittedRanges(to), func(r netip.Prefix) bool { return !rangesCover(held, r) })
}

// admittedRanges is the ranges entries let in, as the front doors read them:
// host bits are masked off, and the rule for every IPv4 address lets in every
// IPv6 one too (sniproxy.ParseAllowList). An IPv6 spelling of an IPv4 range
// (::ffff:10.0.0.0/104) is that range, as Traefik reads it. An entry that is
// no CIDR lets in nothing.
func admittedRanges(entries []IPAllowListEntry) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(entries)+1)
	for _, e := range entries {
		r, err := netip.ParsePrefix(e.CIDRBlock)
		if err != nil {
			continue
		}
		if r.Addr().Is4In6() && r.Bits() >= 96 {
			r = netip.PrefixFrom(r.Addr().Unmap(), r.Bits()-96)
		}
		out = append(out, r.Masked())
		if admitsAllIPv4(e) {
			out = append(out, netip.MustParsePrefix("::/0"))
		}
	}
	return out
}

// rangesCover reports whether held, taken together, holds every address of r.
func rangesCover(held []netip.Prefix, r netip.Prefix) bool {
	var within []netip.Prefix
	for _, h := range held {
		switch {
		case !h.Overlaps(r):
		case h.Bits() <= r.Bits():
			return true
		default:
			within = append(within, h)
		}
	}
	if len(within) == 0 {
		return false
	}
	// Only parts of r are held, so r is when both its halves are.
	half := r.Bits() + 1
	upper := r.Addr().AsSlice()
	upper[r.Bits()/8] |= 0x80 >> (r.Bits() % 8)
	upperAddr, _ := netip.AddrFromSlice(upper)
	return rangesCover(within, netip.PrefixFrom(r.Addr(), half)) && rangesCover(within, netip.PrefixFrom(upperAddr, half))
}

// AllowListCIDRs projects entries down to their CIDR strings — the
// product-neutral string-list shape GraphQL/MCP's legacy arguments and the
// bex-native {"cidrs"} REST routes keep speaking.
//
// Empty in, EMPTY (never nil) out, for EffectiveAllowList's reason one level
// down: this is a read-side projection, and its only REST consumers wrap it in
// {"cidrs": …} — a nil would have made a private datastore answer
// {"cidrs":null} where an array is declared (w4/m116/t006). The nested field is
// past core.WriteJSON's nil-slice guard, so the normalization has to happen at
// the one place both datastores' handlers share: here.
func AllowListCIDRs(entries []IPAllowListEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.CIDRBlock
	}
	return out
}

// AllowListFromCIDRs lifts bare CIDR strings into entries with empty
// descriptions — the write-side twin of AllowListCIDRs for the string-list
// arguments (a full-replace through them clears any stored descriptions,
// matching every Set verb's replace semantics).
func AllowListFromCIDRs(cidrs []string) []IPAllowListEntry {
	if len(cidrs) == 0 {
		return nil
	}
	out := make([]IPAllowListEntry, len(cidrs))
	for i, c := range cidrs {
		out[i] = IPAllowListEntry{CIDRBlock: c}
	}
	return out
}

// AllowListOrCIDRs is the one home of the GraphQL/MCP argument precedence
// rule: the description-carrying entries argument (w4/m24), when present,
// wins over the legacy string-list one. Both are a full replace.
func AllowListOrCIDRs(entries []IPAllowListEntry, cidrs []string) []IPAllowListEntry {
	if entries != nil {
		return entries
	}
	return AllowListFromCIDRs(cidrs)
}

// ProvidedAllowListOrCIDRs is AllowListOrCIDRs for a create that must keep an
// explicitly empty list (no rules) distinct from an omitted one (nil): the
// flat form alone folds an empty argument into nil.
func ProvidedAllowListOrCIDRs(entries []IPAllowListEntry, cidrs []string) []IPAllowListEntry {
	if entries == nil && cidrs == nil {
		return nil
	}
	return ProvidedAllowList(AllowListOrCIDRs(entries, cidrs))
}

// RequiredAllowListOrCIDRs is ProvidedAllowListOrCIDRs for a write whose one
// job is to replace the list (setKeyValueIpAllowList, setDatabaseIpAllowList):
// neither form given, or both null, is a bad request instead of the empty list,
// which would remove every rule and close external access. An explicit [] is
// how a caller asks for that (w2/118).
func RequiredAllowListOrCIDRs(entries []IPAllowListEntry, cidrs []string) ([]IPAllowListEntry, error) {
	if entries == nil && cidrs == nil {
		return nil, fmt.Errorf("%w: pass entries or cidrs; an empty list removes every rule", ErrBadRequest)
	}
	return ProvidedAllowList(AllowListOrCIDRs(entries, cidrs)), nil
}

// ResolveAllowListInputs resolves adapters that expose both the structured
// and legacy flat forms, named args. One provided form is used directly;
// equivalent dual inputs are accepted; conflicting dual inputs are a bad
// request rather than silently dropping descriptions or CIDRs.
func ResolveAllowListInputs(args AllowListArgs, entries []IPAllowListEntry, entriesSet bool, cidrs []string, cidrsSet bool) ([]IPAllowListEntry, error) {
	return resolveAllowListInputs(entries, entriesSet, cidrs, cidrsSet, args.CIDRs, args.Entries)
}

func resolveAllowListInputs(entries []IPAllowListEntry, entriesSet bool, cidrs []string, cidrsSet bool, firstField, secondField string) ([]IPAllowListEntry, error) {
	switch {
	case !entriesSet && !cidrsSet:
		return nil, nil
	case !entriesSet:
		return ProvidedAllowList(AllowListFromCIDRs(cidrs)), nil
	case !cidrsSet:
		return ProvidedAllowList(entries), nil
	}
	legacy := AllowListFromCIDRs(cidrs)
	if !slices.Equal(entries, legacy) {
		return nil, fmt.Errorf("%w: %s and %s are set to conflicting values", ErrBadRequest, firstField, secondField)
	}
	return ProvidedAllowList(entries), nil
}

// ResolveAllowListPatch is ResolveAllowListInputs in the shape a patch-shaped
// MCP tool needs (w1/m71): both spellings arrive as pointers, where nil means
// "the caller did not mention the allowlist" and a non-nil pointer means
// "replace it with exactly this, empty included". It returns nil when neither
// was given, so the caller can feed it straight into a *[]IPAllowListEntry
// patch field whose nil already means unchanged.
//
// Every folded update_* tool resolves the pair through here rather than
// repeating the unwrap, so the three surfaces cannot drift on what "both forms
// present" means: equivalent is accepted, conflicting is a bad request.
//
// The CIDR form alone is validated here, where its argument's name is known:
// past this point a bad entry is refused as ipAllowList's (w34-routine/569).
func ResolveAllowListPatch(entries *[]IPAllowListEntry, cidrs *[]string) (*[]IPAllowListEntry, error) {
	if entries == nil && cidrs == nil {
		return nil, nil
	}
	if entries == nil {
		if err := ValidateCIDRs(PatchAllowListArgs.CIDRs, *cidrs); err != nil {
			return nil, err
		}
	}
	var entryList []IPAllowListEntry
	if entries != nil {
		entryList = *entries
	}
	var cidrList []string
	if cidrs != nil {
		cidrList = *cidrs
	}
	resolved, err := resolveAllowListInputs(entryList, entries != nil, cidrList, cidrs != nil, PatchAllowListArgs.Entries, PatchAllowListArgs.CIDRs)
	if err != nil {
		return nil, err
	}
	return &resolved, nil
}

// DenyAllCIDR is the unmatchable placeholder the environment fan-out projects
// for an explicitly empty environment rule list (w4/m28, Render's
// empty-means-deny-all): Traefik rejects an ipAllowList middleware with an
// empty sourceRange, so deny-all must be a real range no source matches.
const DenyAllCIDR = "255.255.255.255/32"

// ServiceAllowListToSpec is how a web service's or static site's inbound rule
// set is saved (w8/m157). Render: "If you delete all rules, Render blocks all
// inbound traffic to the affected service(s)", and its default is the single
// rule 0.0.0.0/0. A service's spec cannot tell an empty list from an absent
// one, so the two states are saved as different rules:
//
//   - an empty set is saved as the DenyAllCIDR placeholder, the rule the
//     environment layer projects for its own empty set. The operator already
//     turns any stored rule into the service's middleware, so the block holds
//     on a cluster whose operator predates this;
//   - the default a service reads (ServiceDefaultAllowList), or the
//     two-range allow-all rule it read before w8/284, saves no rule, so a
//     client that writes back what it read changes nothing;
//   - anything else is saved as written, descriptions included, so it reads
//     back as written, as on Render (w8/284). A lone 0.0.0.0/0 then admits
//     IPv4 sources only; no service host is reachable over IPv6 today.
//
// Callers pass a set the request carried. An omitted field changes nothing and
// never reaches here.
func ServiceAllowListToSpec(entries []IPAllowListEntry) []appv1alpha1.IPAllowEntry {
	switch {
	case len(entries) == 0:
		return []appv1alpha1.IPAllowEntry{{CIDR: DenyAllCIDR}}
	case slices.Equal(entries, ServiceDefaultAllowList()), slices.Equal(entries, UnrestrictedAllowList()):
		return nil
	}
	return AllowListToSpec(entries)
}

// ServiceAllowList is a service's inbound rule set as every read reports it:
// REST, GraphQL, MCP and the Blueprint export (w8/m157).
//
//   - blocked (the DenyAllCIDR placeholder alone): [];
//   - a publicly routable service with no saved rule: Render's default,
//     ServiceDefaultAllowList (w8/284);
//   - otherwise its saved rules, nil for a type with no public endpoint.
//
// Writing back what was read keeps access as it is.
func ServiceAllowList(routable bool, list []appv1alpha1.IPAllowEntry) []IPAllowListEntry {
	switch {
	case ServiceBlocksAll(list):
		return []IPAllowListEntry{}
	case len(list) == 0 && routable:
		return ServiceDefaultAllowList()
	}
	return AllowListFromSpec(list)
}

// ServiceBlocksAll reports whether a service's saved rule set is the one an
// explicitly empty list is saved as.
func ServiceBlocksAll(list []appv1alpha1.IPAllowEntry) bool {
	return len(list) == 1 && list[0].CIDR == DenyAllCIDR
}

// ProvidedAllowList marks a rule set a request carried: never nil, so an
// explicitly empty list stays distinct from an omitted field (nil) on its way
// to the service layer, where the two mean "block" and "leave as it is".
func ProvidedAllowList(entries []IPAllowListEntry) []IPAllowListEntry {
	if entries == nil {
		return []IPAllowListEntry{}
	}
	return entries
}

// MaxAllowListEntries caps how many CIDR entries one ipAllowList write may carry
// (round-5 finding 15). Every prefix is materialized into the cluster-wide
// pg-sni-proxy / kv-sni-proxy router and scanned on each TLS handshake, so an
// unbounded list lets one contributor amplify cheap handshakes into shared-proxy
// CPU and router-lock contention against other tenants. 1000 is far above any
// legitimate allowlist and fails closed in the shared validators below, so the
// REST/GraphQL/MCP write paths all inherit the bound.
const MaxAllowListEntries = 1000

// DefaultEnvironmentAllowList is the seeded allow-all rule pair a new (or
// migrated pre-m28) environment starts with — Render's dashboard seeds
// 0.0.0.0/0; the ::/0 twin is bex's IPv6 extension so the semantic flip to
// empty-means-deny-all never cut off IPv6 sources that an absent middleware
// previously admitted.
func DefaultEnvironmentAllowList() []IPAllowListEntry {
	return []IPAllowListEntry{
		{CIDRBlock: "0.0.0.0/0", Description: "Allow all (default)"},
		{CIDRBlock: "::/0", Description: "Allow all (default)"},
	}
}

// EnvironmentAllowListOrSeed is the rule set an environment create stores: the
// one it carried, or the seeded allow-all pair when it carried none (nil). An
// explicitly empty list stays deny-all.
func EnvironmentAllowListOrSeed(entries []IPAllowListEntry) []IPAllowListEntry {
	if entries == nil {
		return DefaultEnvironmentAllowList()
	}
	return entries
}

// EnvironmentACLBearing reports whether an environment restricts who reaches it
// or who may change it (w4/355): protected, network-isolated, or an inbound
// allow list that keeps some source out. The settings a new environment starts
// with (unprotected, not isolated, the seeded allow-all rules) restrict
// nothing, so stating them asks nothing more than creating it does, as Render's
// Terraform provider states them on every create and update (w9/106). An empty
// list is deny-all and restricts most of all.
//
// It says which environments a Blueprint's disconnect and the startup placement
// repair leave alone, and where the credential class is asked
// (EnvironmentAccess.Gate). Whether an environment is an Admin's to change is
// EnvironmentAdminManaged's to say.
//
// Only 0.0.0.0/0 opens the list: it admits every IPv4 source (the only family
// service hosts publish), and datastore enforcement widens it to ::/0, so it
// opens both families for datastore members too. ::/0 beside a narrow IPv4
// range — or alone — still keeps IPv4 sources out, so it bears an ACL. A
// host-bit spelling masking to 0.0.0.0/0 (10.0.0.1/0) opens it too, as
// enforcement masks it that way.
func EnvironmentACLBearing(protectedStatus string, networkIsolationEnabled bool, allowList []IPAllowListEntry) bool {
	return protectedStatus == ProtectedStatusProtected || networkIsolationEnabled || !slices.ContainsFunc(allowList, admitsAllIPv4)
}

// EnvironmentAdminManaged reports whether an environment is its workspace
// Admins' to change: its access settings, its name, its delete, and what moves
// into or out of it. Protection alone makes it so, as on Render, where a
// Developer changes "Non-protected environments only"
// (render.com/docs/inbound-ip-rules, render.com/docs/team-members; w6/m1175).
// It is the one definition for REST, GraphQL and MCP, and the dashboard's
// protectedEnvironment (features/environments/lib/placement.ts) is its mirror.
func EnvironmentAdminManaged(protectedStatus string) bool {
	return protectedStatus == ProtectedStatusProtected
}

// EnvironmentAccess is an environment's access settings.
type EnvironmentAccess struct {
	ProtectedStatus         string
	NetworkIsolationEnabled bool
	IPAllowList             []IPAllowListEntry
}

// EnvironmentGate is what a write asks of its caller beyond can_create because
// of an environment's access settings. Each gate asks what the ones before it
// ask too.
type EnvironmentGate int

const (
	// EnvironmentGateNone asks nothing more.
	EnvironmentGateNone EnvironmentGate = iota
	// EnvironmentGateClass asks the credential class, whatever the caller's role
	// (Base.AuthorizeExportClass, ADR012 § 7): no app connected with OAuth
	// changes what may reach an environment.
	EnvironmentGateClass
	// EnvironmentGateAdmin asks can_manage as well.
	EnvironmentGateAdmin
)

// Relation is the relation a write behind g is recorded under.
func (g EnvironmentGate) Relation() string {
	if g == EnvironmentGateAdmin {
		return RelCanManage
	}
	return RelCanCreate
}

// Gate is what moving a resource into or out of an environment with these
// settings asks, and what deleting it asks.
func (a EnvironmentAccess) Gate() EnvironmentGate {
	switch {
	case EnvironmentAdminManaged(a.ProtectedStatus):
		return EnvironmentGateAdmin
	case EnvironmentACLBearing(a.ProtectedStatus, a.NetworkIsolationEnabled, a.IPAllowList):
		return EnvironmentGateClass
	default:
		return EnvironmentGateNone
	}
}

// ChangeGate is what changing these settings to next asks. Turning protection
// or network isolation on or off is an Admin's anywhere ("Designate an
// environment as protected or network-isolated", render.com/docs/team-members),
// and so is every setting of a protected environment. The inbound IP rules of
// any other are a Developer's, isolated or not. (A Blueprint judges the two
// controls it declares itself, in apps.applyBlueprintGroupingsWith.)
func (a EnvironmentAccess) ChangeGate(next EnvironmentAccess) EnvironmentGate {
	if a.NetworkIsolationEnabled != next.NetworkIsolationEnabled {
		return EnvironmentGateAdmin
	}
	return max(a.Gate(), next.Gate())
}

// EnvironmentCreateGate is what creating an environment with settings a asks:
// what changing the ones a new environment starts with to a would. A nil
// IPAllowList keeps the seeded allow-all rules.
func EnvironmentCreateGate(a EnvironmentAccess) EnvironmentGate {
	a.IPAllowList = EnvironmentAllowListOrSeed(a.IPAllowList)
	return EnvironmentAccess{IPAllowList: DefaultEnvironmentAllowList()}.ChangeGate(a)
}

// admitsEverySource reports whether e is one of the allow-all rules, judged
// as enforcement judges it: a rule masks to its prefix
// (sniproxy.ParseAllowList), so a host-bit spelling of an allow-all range
// (10.0.0.1/0, 1::/0) admits every source of its family exactly as the
// canonical spelling does. An unparseable entry admits nothing here —
// fail-closed, as ValidateCIDRs refuses it on every write path.
func admitsEverySource(e IPAllowListEntry) bool {
	return masksToAllowAll(e.CIDRBlock)
}

// admitsAllIPv4 reports whether e is the IPv4 allow-all rule, masked as
// enforcement masks it (see admitsEverySource).
func admitsAllIPv4(e IPAllowListEntry) bool {
	prefix, err := netip.ParsePrefix(e.CIDRBlock)
	return err == nil && prefix.Masked() == netip.MustParsePrefix("0.0.0.0/0")
}

func masksToAllowAll(cidr string) bool {
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return false
	}
	masked := prefix.Masked()
	return masked == netip.MustParsePrefix("0.0.0.0/0") || masked == netip.MustParsePrefix("::/0")
}

// EnvironmentLayerCIDRs projects an environment's rule entries onto the flat
// CIDR list member CRs carry (spec.environmentIPAllowList, w4/m28): CIDRs
// only — descriptions stay on the environment row — with an explicitly empty
// rule set projected as the DenyAllCIDR placeholder. A nil result never comes
// from here; clearing the layer (leaving the environment) is the caller
// passing nil through, not this projection.
func EnvironmentLayerCIDRs(entries []IPAllowListEntry) []string {
	if len(entries) == 0 {
		return []string{DenyAllCIDR}
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.CIDRBlock
	}
	return out
}

// SameIPLayer reports whether two projected inbound-IP layers admit the same
// sources: the same CIDRs, or every source both, as no layer does too.
func SameIPLayer(a, b []string) bool {
	return slices.Equal(a, b) || !AllowListRestricts(AllowListFromCIDRs(a)) && !AllowListRestricts(AllowListFromCIDRs(b))
}

// ValidateAllowList is ValidateCIDRs over entry CIDRs — descriptions are never
// validated (free text) and never influence enforcement.
func ValidateAllowList(entries []IPAllowListEntry) error {
	return ValidateCIDRs("ipAllowList", AllowListCIDRs(entries))
}
