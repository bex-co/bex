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

package apps

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DomainTrafficChecker reports whether a custom domain's traffic DNS points
// at one service's platform host — the whole verification predicate (ADR005
// as amended 2026-10-19, Render's model: the CNAME/ALIAS the tenant creates
// IS the proof). Implementations must
// treat resolver errors, timeouts, and records pointing elsewhere as "not
// pointed". The narrow seam keeps DNS deterministic in tests.
type DomainTrafficChecker interface {
	PointsAtService(ctx context.Context, host, platformHost string) bool
}

// domainClaimStore is the managed-App claim state machine. It is separate
// from IntentStore so a storeless bex-api keeps the historical verify-before-
// add behavior, while the Postgres-backed service never projects pending rows.
type domainClaimStore interface {
	AddDomainClaim(ctx context.Context, appID, host, redirectForName, partner string) (store.Domain, bool, error)
	GetDomainClaim(ctx context.Context, appID, host string) (store.Domain, error)
	ListDomainClaims(ctx context.Context, appID string) ([]store.Domain, error)
	RecordDomainVerificationAttempt(ctx context.Context, appID, id string, at time.Time, reason string) error
	PromoteDomainClaim(ctx context.Context, appID, id string, at time.Time, partner string) (store.Domain, bool, error)
	ReplaceDomainClaims(ctx context.Context, appID string, declarations []store.DomainDeclaration) ([]store.Domain, error)
}

// pendingDomainClaimStore is the verification sweep's cross-App read: every
// due unverified claim in an eligible workspace, oldest-checked first,
// bounded per tick.
type pendingDomainClaimStore interface {
	ListPendingDomainClaims(ctx context.Context, limit int) ([]store.Domain, error)
}

// domainVerificationStore is what the sweep needs in one assertion: the due
// list plus the claim mutations the shared promote path runs.
type domainVerificationStore interface {
	domainClaimStore
	pendingDomainClaimStore
}

// The sweep and the payment gate turn off silently if the production store
// stops implementing them.
var (
	_ domainVerificationStore  = (*store.PGStore)(nil)
	_ customDomainUsageCounter = (*store.PGStore)(nil)
)

type systemDomainTrafficChecker struct {
	resolver domainResolver // nil ⇒ the system's resolver
}

func (c systemDomainTrafficChecker) dns() domainResolver {
	if c.resolver != nil {
		return c.resolver
	}
	return systemDomainResolver{Resolver: net.DefaultResolver}
}

// challengeDelegation is the check a DomainTrafficChecker adds for a wildcard
// domain (w4/m326): its `_acme-challenge` name is a CNAME to the service's
// delegation target, through which cert-manager answers the DNS-01 challenge
// its certificate needs. A checker without it never verifies a wildcard.
type challengeDelegation interface {
	DelegatesChallenge(ctx context.Context, name, target string) bool
}

// cnameProof is the check a DomainTrafficChecker adds for the hosts that
// verify only through a CNAME, as Render documents their records (w4/m326):
// a wildcard, and a non-apex name under another workspace's wildcard. A
// checker without it never verifies them.
type cnameProof interface {
	CNAMEsToService(ctx context.Context, host, platformHost string) bool
}

// domainTrafficDiagnoser is an optional extension of DomainTrafficChecker that
// returns a bounded, plain-language conflict reason when a domain resolves to
// at least one platform edge address alongside conflicting A or AAAA records
// (w22/m831). Existing test doubles that implement only DomainTrafficChecker
// continue to work unchanged (returning an empty reason).
type domainTrafficDiagnoser interface {
	DiagnoseTraffic(ctx context.Context, host, platformHost string) (ok bool, reason string)
}

const (
	// Static, bounded conflict explanations persisted on pending claims and
	// surfaced across REST, GraphQL, MCP, and the dashboard (w22/m831). They
	// never echo attacker-controlled resolver values.
	verificationReasonConflictingAAAA      = "Conflicting AAAA DNS records detected. Remove AAAA records for this domain at your DNS provider so traffic and TLS verification route over IPv4."
	verificationReasonConflictingExtraAAAA = "Conflicting AAAA DNS records detected. Remove extra AAAA records not pointing to this service at your DNS provider."
	verificationReasonConflictingA         = "Conflicting A DNS records detected. Remove extra A records not pointing to this service at your DNS provider."
	verificationReasonConflictingAAndAAAA  = "Conflicting A and AAAA DNS records detected. Remove extra A and AAAA records not pointing to this service at your DNS provider."
	maxVerificationReasonLen               = 256
)

func boundVerificationReason(reason string) string {
	return strings.TrimSpace(core.BoundText(strings.TrimSpace(reason), maxVerificationReasonLen))
}

func parsePlatformAddrs(raw []string) (v4, v6 map[netip.Addr]bool) {
	v4 = make(map[netip.Addr]bool, len(raw))
	v6 = make(map[netip.Addr]bool)
	for _, s := range raw {
		addr, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if addr.Is4() {
			v4[addr] = true
		} else if addr.Is6() {
			v6[addr] = true
		}
	}
	return v4, v6
}

// classifyTrafficAddrs compares host's resolved IPv4 and IPv6 addresses
// against platformHost's sets. Verification requires at least one matching
// edge address and zero addresses outside platformHost's sets:
//   - Any AAAA not in platformHost's IPv6 set (including any AAAA while the
//     edge is IPv4-only) is rejected with a conflicting-AAAA reason.
//   - Any non-edge A alongside an edge address is rejected with a
//     conflicting-A reason.
//   - A host with zero matching edge addresses is ordinary unpointed DNS and
//     returns an empty reason.
func classifyTrafficAddrs(hostAddrs, platformAddrs []string) (bool, string) {
	platformV4, platformV6 := parsePlatformAddrs(platformAddrs)
	if len(platformV4) == 0 && len(platformV6) == 0 {
		return false, ""
	}
	var matchedAny, foreignV4, foreignV6, hostInvalid bool
	for _, raw := range hostAddrs {
		addr, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil {
			hostInvalid = true
			continue
		}
		addr = addr.Unmap()
		if addr.Is4() {
			if platformV4[addr] {
				matchedAny = true
			} else {
				foreignV4 = true
			}
		} else if addr.Is6() {
			if platformV6[addr] {
				matchedAny = true
			} else {
				foreignV6 = true
			}
		}
	}
	if !matchedAny {
		return false, ""
	}
	switch {
	case foreignV4 && foreignV6:
		return false, verificationReasonConflictingAAndAAAA
	case foreignV6:
		if len(platformV6) == 0 {
			return false, verificationReasonConflictingAAAA
		}
		return false, verificationReasonConflictingExtraAAAA
	case foreignV4:
		return false, verificationReasonConflictingA
	case hostInvalid:
		return false, ""
	default:
		return true, ""
	}
}

// DelegatesChallenge reports whether name's CNAME chain ends at target, which
// the platform's wildcard record resolves directly.
func (c systemDomainTrafficChecker) DelegatesChallenge(ctx context.Context, name, target string) bool {
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cname, err := c.dns().LookupCNAME(lookupCtx, name)
	return err == nil && target != "" && normalizeHostname(cname) == normalizeHostname(target)
}

func (c systemDomainTrafficChecker) PointsAtService(ctx context.Context, host, platformHost string) bool {
	ok, _ := c.pointsAt(ctx, host, platformHost, true)
	return ok
}

func (c systemDomainTrafficChecker) DiagnoseTraffic(ctx context.Context, host, platformHost string) (bool, string) {
	return c.pointsAt(ctx, host, platformHost, true)
}

// CNAMEsToService is PointsAtService without the address branch: host's
// CNAME chain reaches platformHost. An answer of edge addresses, as an A
// record, ALIAS or flattening gives, is not proof.
func (c systemDomainTrafficChecker) CNAMEsToService(ctx context.Context, host, platformHost string) bool {
	ok, _ := c.pointsAt(ctx, host, platformHost, false)
	return ok
}

func (c systemDomainTrafficChecker) pointsAt(ctx context.Context, host, platformHost string, addresses bool) (bool, string) {
	host, platformHost = normalizeHostname(host), normalizeHostname(platformHost)
	if host == "" || platformHost == "" || host == platformHost {
		return false, ""
	}
	resolver := c.dns()
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// (a) The CNAME chain passes through the platform host. LookupCNAME alone
	// decides a host with no CNAME and one whose CNAME names the platform host;
	// any other chain is read hop by hop.
	cname, err := resolver.LookupCNAME(lookupCtx, host)
	if err != nil {
		return false, ""
	}
	cname = normalizeHostname(cname)
	if cname == platformHost {
		return true, ""
	}
	if cname != host {
		chain, err := cnameChain(lookupCtx, resolver, host)
		if err != nil {
			return false, ""
		}
		if slices.Contains(chain, platformHost) {
			return true, ""
		}
		// A chain through another service's platform host points at that
		// service, though it reaches the same edge addresses. A name under
		// someone's wildcard record resolves exactly so, at any depth, and
		// must never verify for another service (w4/m326).
		_, platformZone, _ := strings.Cut(platformHost, ".")
		if platformZone != "" && slices.ContainsFunc(chain, func(hop string) bool { return strings.HasSuffix(hop, "."+platformZone) }) {
			return false, ""
		}
	}
	// (b) ALIAS/ANAME/flattening or a direct apex A: every address the host
	// resolves to (both A and AAAA) must belong to the platform host's edge
	// address set, with at least one matching address. Leftover AAAA or
	// foreign A records fail verification with a conflict reason instead of
	// promoting and stalling Let's Encrypt HTTP-01 (w22/m831). A proxied
	// record (Cloudflare anycast) satisfies neither branch, as on Render.
	if !addresses {
		return false, ""
	}
	hostAddrs, err := resolver.LookupHost(lookupCtx, host)
	if err != nil || len(hostAddrs) == 0 {
		return false, ""
	}
	platformAddrs, err := resolver.LookupHost(lookupCtx, platformHost)
	if err != nil || len(platformAddrs) == 0 {
		return false, ""
	}
	return classifyTrafficAddrs(hostAddrs, platformAddrs)
}

// edgeAddressesFor returns an apex domain's A-record fallback, the record a
// registrar without ALIAS, ANAME or CNAME flattening needs: the one committed
// edge address, BEX_EDGE_IPV4 (ADR005), as Render prints its load balancer IP
// `216.24.57.1`. Subdomains and an installation that commits no address get
// nil, and the setup guidance then names only the ALIAS record (w4/740).
func (s *Service) edgeAddressesFor(dtype string) []string {
	if dtype != "apex" || s.EdgeIPv4 == "" {
		return nil
	}
	return []string{s.EdgeIPv4}
}

func (s *Service) domainTrafficChecker() DomainTrafficChecker {
	if s.DomainTraffic != nil {
		return s.DomainTraffic
	}
	return systemDomainTrafficChecker{}
}

// diagnoseDomainTraffic is verification's DNS check. A concrete host's
// traffic record points at the service (returning a bounded conflict reason
// when conflicting A or AAAA records coexist with an edge address). A
// wildcard's `*` record is a CNAME to the service, checked on a fresh name
// below its base so no resolver's negative cache answers for it, and its
// `_acme-challenge` delegation is in place, as Render requires both records of
// a wildcard (w4/m326).
func (s *Service) diagnoseDomainTraffic(ctx context.Context, app *appv1alpha1.App, host string) (bool, string) {
	checker := s.domainTrafficChecker()
	platformHost := s.platformHost(app)
	cname, cnameOK := checker.(cnameProof)
	base, wild := wildcardBase(host)
	if !wild {
		if s.verifiesOnlyThroughCNAME(ctx, app, host) {
			return cnameOK && cname.CNAMEsToService(ctx, host, platformHost), ""
		}
		if diagnoser, ok := checker.(domainTrafficDiagnoser); ok {
			ok, reason := diagnoser.DiagnoseTraffic(ctx, host, platformHost)
			return ok, boundVerificationReason(reason)
		}
		return checker.PointsAtService(ctx, host, platformHost), ""
	}
	delegation, ok := checker.(challengeDelegation)
	target := s.challengeTarget(app)
	return ok && cnameOK && target != "" &&
		cname.CNAMEsToService(ctx, "bex-check-"+strings.ToLower(rand.Text()[:12])+"."+base, platformHost) &&
		delegation.DelegatesChallenge(ctx, acmeChallengeLabel+"."+base, target), ""
}

// foreignWildcardReader is the claim store's read of the wildcards other
// workspaces hold, pending or verified (store.PGStore).
type foreignWildcardReader interface {
	ForeignWildcardCovers(ctx context.Context, workspaceID, host string) (bool, error)
}

// verifiesOnlyThroughCNAME reports whether host verifies only through a
// CNAME to its own service, Render's record for it (w4/m326): a wildcard, or
// a non-apex name under another workspace's wildcard, pending or verified.
// Such a name then cannot verify on the edge addresses that wildcard's `*`
// record answers with. A failed read requires the CNAME. Every other host
// keeps the address proof an apex ALIAS or a flattened record gives.
func (s *Service) verifiesOnlyThroughCNAME(ctx context.Context, app *appv1alpha1.App, host string) bool {
	if appv1alpha1.IsWildcardHost(host) {
		return true
	}
	wildcards, ok := s.Store.(foreignWildcardReader)
	if !ok || isApex(host) {
		return false
	}
	covered, err := wildcards.ForeignWildcardCovers(ctx, app.Labels[core.LabelTenant], host)
	return covered || err != nil
}

// acmeChallengeLabel is the name ACME's DNS-01 challenge reads under a domain.
const acmeChallengeLabel = "_acme-challenge"

// challengeTarget is where a wildcard domain's `_acme-challenge` CNAME points:
// `<slug>.<ACMEDelegationZone>`, where cert-manager writes the challenge's TXT
// record (Render's `<slug>.verify.renderdns.com`). The zone hosts nothing
// else: cert-manager follows whatever the tenant's CNAME says, so in a zone
// that served anything, a tenant could make it write a record that shadows a
// wildcard another service resolves through. Empty without a zone.
func (s *Service) challengeTarget(app *appv1alpha1.App) string {
	if s.ACMEDelegationZone == "" {
		return ""
	}
	return app.Spec.PlatformSubdomain(app.Name) + "." + s.ACMEDelegationZone
}

// wildcardsAvailable refuses a wildcard host on a platform with no ACME
// delegation zone, where its certificate could never be issued. The refusal
// names no host (w34-routine/450): a Blueprint locates it at its first
// wildcard entry (blueprintDomainIndex), the first one this refuses.
func (s *Service) wildcardsAvailable(host string) error {
	if appv1alpha1.IsWildcardHost(host) && s.ACMEDelegationZone == "" {
		return core.NewBadRequestError("CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE", wildcardsUnavailableRefusal, nil)
	}
	return nil
}

const wildcardsUnavailableRefusal = "wildcard custom domains are not available on this platform yet"

// ParseACMEDelegationZone reads BEX_ACME_DELEGATION_ZONE, a single concrete
// zone held to the custom-domain hostname rule.
func ParseACMEDelegationZone(value string) (string, error) {
	zone, err := canonicalHostname(value)
	if err == nil && appv1alpha1.IsWildcardHost(zone) {
		err = fmt.Errorf("%q is a wildcard, not a zone", value)
	}
	return zone, err
}

// challengeRecordFor is the second record a wildcard domain needs, its
// `_acme-challenge` CNAME, named relative to the zone like dnsRecordFor's; nil
// for a concrete host or without a delegation target.
func (s *Service) challengeRecordFor(app *appv1alpha1.App, host string) *DNSRecordView {
	base, wild := wildcardBase(host)
	target := s.challengeTarget(app)
	if !wild || target == "" {
		return nil
	}
	record := dnsRecordFor(acmeChallengeLabel+"."+base, "subdomain", target)
	return &record
}

// requireDomainTraffic is the admission gate for a host that goes straight
// into the App spec, with no claim row to hold it pending: an App the control
// plane has no row for (managedDomainClaims is false), with or without a
// store. Its traffic record must already point at the service before the host
// may enter the spec (fail-closed), or a caller could route someone else's
// domain (w22/m1227).
func (s *Service) requireDomainTraffic(ctx context.Context, app *appv1alpha1.App, host string) error {
	platformHost := s.platformHost(app)
	ok, reason := s.diagnoseDomainTraffic(ctx, app, host)
	if ok {
		return nil
	}
	if reason != "" {
		return fmt.Errorf("%w: domain is unverified; %s", core.ErrConflict, reason)
	}
	record := dnsRecordFor(host, domainType(host), platformHost)
	if challenge := s.challengeRecordFor(app, host); challenge != nil {
		return fmt.Errorf("%w: domain is unverified; a wildcard verifies only through CNAME records: create %s %s with value %s and %s %s with value %s, and retry", core.ErrConflict,
			record.Type, record.Name, record.Value, challenge.Type, challenge.Name, challenge.Value)
	}
	if s.verifiesOnlyThroughCNAME(ctx, app, host) {
		return fmt.Errorf("%w: domain is unverified; it verifies only through a CNAME: create %s %s with value %s and retry", core.ErrConflict, record.Type, record.Name, record.Value)
	}
	return fmt.Errorf("%w: domain is unverified; create %s %s with value %s and retry", core.ErrConflict, record.Type, record.Name, record.Value)
}

// DomainView is the neutral bex projection of a custom domain on an App.
type DomainView struct {
	// ID is the claim's minted cdm- id, Render's customDomain.id (w4/389);
	// a legacy storeless domain's id is its hostname.
	ID        string
	CreatedAt string // RFC3339 claim creation time; empty for legacy storeless domains.
	Name      string
	// ServiceID/ServiceName identify the owning service, Render's
	// customDomain.server {id, name} (w4/389).
	ServiceID    string
	ServiceName  string
	DomainType   string // "apex" or "subdomain" (Render's enum)
	PublicSuffix string // Render-required: the host's public suffix ("com", "co.uk")
	// VerificationStatus is Render's field with Render's meaning: traffic-DNS
	// verification ("unverified" until the record points at this service).
	VerificationStatus string // "unverified" or "verified"
	// VerificationReason explains why traffic-DNS verification rejected a
	// domain whose DNS partially points at the edge (e.g. leftover AAAA or
	// extra foreign A records, w22/m831). Populated ONLY while
	// VerificationStatus is "unverified" and a conflict was detected; empty
	// for ordinary unpointed DNS and for verified domains.
	VerificationReason string
	// CertificateStatus is the bex-visible TLS axis the dashboard's
	// Certificate column reads (Render's API folds this into its UI only).
	CertificateStatus string // "pending" or "verified" (TLS cert issued, and not expired since?)
	ServerStatus      string // "active" or "pending"
	RedirectForName   string // canonical host for an auto-paired sibling; empty when served directly
	// CertificateReason explains why TLS issuance has not completed, in
	// cert-manager's own words (e.g. `Waiting for HTTP-01 challenge propagation:
	// wrong status code '404'`), except a CAA refusal, which names the values to
	// add (caaRefusedReason). Populated ONLY while CertificateStatus is
	// "pending" — a certificate still good has nothing to explain — and empty
	// whenever the ACME objects are unreadable, so it is a hint, never a status.
	CertificateReason string
	// DNSRecord is the record the tenant must create at their registrar to point
	// this domain at the service (Render's post-add DNS instructions, w5/m10).
	DNSRecord DNSRecordView
	// ChallengeRecord is a wildcard domain's second record, the
	// `_acme-challenge` CNAME its certificate is issued through (w4/m326); nil
	// for a concrete host.
	ChallengeRecord *DNSRecordView
	// EdgeAddresses is an apex domain's A-record fallback: the one committed
	// edge address, BEX_EDGE_IPV4 (ADR005, w4/740). Nil for subdomains and
	// when no address is committed; the setup guidance then names only the
	// ALIAS record.
	EdgeAddresses []string
}

// DNSRecordView is the single DNS record a tenant creates to point a custom
// domain at its service — the three fields any DNS record needs. Captured from
// Render's add-domain flow (docs/render-artifacts/custom-domain-dns-instructions.md):
//   - subdomain → CNAME <label prefix> -> <app>.<base-domain>
//   - apex      → ALIAS  @             -> <app>.<base-domain>
//
// An apex leads with ALIAS/ANAME/CNAME flattening, as Render's guidance does;
// DomainView.EdgeAddresses carries the A-record fallback (docs/ADR005-custom-domain.md).
type DNSRecordView struct {
	Type  string // "CNAME" (subdomain) or "ALIAS" (apex)
	Name  string // Host relative to the DNS zone: the labels below the registrable domain, or "@" for apex (never an FQDN — w4/092)
	Value string // the target: platform host <app>.<base-domain>
}

// registrableDomain returns the eTLD+1 (registrable domain) of host — e.g.
// "example.co.uk" for both "example.co.uk" and "www.example.co.uk" — backed by
// the real public-suffix list (golang.org/x/net/publicsuffix) rather than a
// dots-count heuristic, so multi-label public suffixes (co.uk, com.au, …) are
// classified correctly. Empty if host has no registrable domain (a bare public
// suffix like "com", an IP literal, or an unrecognized single-label host).
func registrableDomain(host string) string {
	etldPlus1, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(host))
	if err != nil {
		return ""
	}
	return etldPlus1
}

// isApex reports whether host IS its own registrable domain, i.e. it has no
// label below the eTLD+1 — "example.com" and "example.co.uk" are apexes,
// "www.example.com" and "app.example.co.uk" are not.
func isApex(host string) bool {
	reg := registrableDomain(host)
	return reg != "" && reg == strings.ToLower(host)
}

// domainType classifies a hostname as "apex" (registrable domain itself) or
// "subdomain" (anything below it), via isApex/registrableDomain (the real PSL,
// not a dots-count heuristic — see registrableDomain).
func domainType(hostname string) string {
	if isApex(hostname) {
		return "apex"
	}
	return "subdomain"
}

// normalizeHostname canonicalizes a custom-hostname value: trim surrounding
// whitespace, trim one terminal dot, lowercase. DNS names are
// case-insensitive and a trailing dot is the root-label spelling of the same
// name, so two inputs that differ only by case/dot/whitespace are ONE host —
// persisting them verbatim let case-variant claims slip past the uniqueness
// sweep while downstream consumers (the activator's last-write-wins host map)
// canonicalized and collapsed them.
func normalizeHostname(raw string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
}

// canonicalHostname is normalizeHostname plus DNS-1123 host validation — the
// one canonicalization every custom-hostname boundary runs, so stored values
// are always canonical and comparable. A host being claimed (create/update
// spec.hosts, AddDomain) also goes through claimableHostname.
//
// A wildcard is one leading "*." label over a valid host ("*.example.com"),
// as Render's wildcard custom domain is (w4/m326): it serves every name one
// label below its base. Any other "*" is refused. The hijack a literal
// uniqueness check cannot see, one workspace's wildcard over another's
// concrete host or the reverse, is refused by hostClaims.coveredElsewhere.
func canonicalHostname(raw string) (string, error) {
	host := normalizeHostname(raw)
	base, _ := wildcardBase(host)
	if strings.Contains(base, "*") {
		return "", errInvalidHostname("a wildcard is a single leading *. label, as in *.example.com")
	}
	if base == "" || len(validation.IsDNS1123Subdomain(base)) != 0 {
		return "", errInvalidHostname("a hostname is dot-separated labels of letters, digits and hyphens, each starting and ending with a letter or digit, at most 253 characters in all, as in www.example.com")
	}
	// A custom domain is a DNS name under a public suffix: an IP literal
	// ("127.0.0.1" passes the DNS-1123 check) or a single label ("localhost")
	// could never verify and only yields nonsense DNS instructions (w4/190).
	if net.ParseIP(base) != nil || !strings.Contains(base, ".") {
		return "", errInvalidHostname("use a fully qualified domain name, as in www.example.com")
	}
	return host, nil
}

// wildcardBase returns the name a wildcard host serves the children of
// ("example.com" for "*.example.com"), and false for a concrete host.
func wildcardBase(host string) (string, bool) {
	return strings.CutPrefix(host, appv1alpha1.WildcardHostPrefix)
}

// claimableHostname is canonicalHostname for a host being claimed, which must
// also be registered under a public suffix: a bare suffix ("co.uk",
// "github.io") has no zone its owner could prove or point at the platform
// (w5/m121), and neither has a wildcard over one ("*.co.uk"). It must also be
// a name DNS can hold (w4/353): no label over 63 octets (RFC 1035 §2.3.4; the
// DNS-1123 subdomain check caps only the total) and an alphabetic top-level
// label (RFC 1123 §2.1). Lookups of an existing claim stay on
// canonicalHostname, so one stored before these rules can still be read and
// deleted.
func claimableHostname(raw string) (string, error) {
	host, err := canonicalHostname(raw)
	if err != nil {
		return "", err
	}
	base, _ := wildcardBase(host)
	labels := strings.Split(base, ".")
	for _, label := range labels {
		if len(label) > validation.DNS1123LabelMaxLength {
			return "", errInvalidHostname(fmt.Sprintf("each label must be at most %d characters", validation.DNS1123LabelMaxLength))
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", errInvalidHostname("the top-level domain cannot be numeric")
	}
	if registrableDomain(base) == "" {
		return "", errInvalidHostname("it is a public suffix; use a domain registered under it")
	}
	return host, nil
}

// errInvalidHostname refuses a custom domain that is not a hostname bex can
// serve; errReservedHostname one the platform owns. Both are coded so a client
// branches on the code, not the wording (w5/m118). The dashboard shows this
// refusal's message as it is, so it states the rule the name broke, and never
// the name, which may be anything pasted into the field (w34-routine/450).
func errInvalidHostname(rule string) error {
	return core.NewBadRequestError(customDomainInvalidCode, "invalid hostname: "+rule, nil)
}

const customDomainInvalidCode = "CUSTOM_DOMAIN_INVALID"

// errInvalidHostnameAt is errInvalidHostname for the entry at index of a
// domains list, whose first refusal answers for the whole list.
func errInvalidHostnameAt(index int, err error) error {
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != customDomainInvalidCode {
		return err
	}
	return core.NewBadRequestError(customDomainInvalidCode, fmt.Sprintf("domains[%d]: %s", index, coded.Error()), nil)
}

func errReservedHostname(host string) error {
	return core.NewBadRequestError("CUSTOM_DOMAIN_RESERVED", fmt.Sprintf("%q is a reserved platform hostname", host), map[string]any{"hostname": host})
}

// errOwnPlatformHost refuses a service's own platform subdomain as its custom
// domain (w4/558).
func errOwnPlatformHost(host string) error {
	return core.NewBadRequestError("CUSTOM_DOMAIN_OWN_PLATFORM_HOST", fmt.Sprintf("%q is already this service's platform subdomain", host), map[string]any{"hostname": host})
}

// wwwSibling returns the www<->apex pairing partner Render auto-adds when a
// tenant registers host (docs/render-artifacts/custom-domain-pairing.md, w6/m23
// t001): an apex's sibling is "www."+apex; "www."+apex's sibling is the apex;
// any other host (a non-www subdomain, or a host with no registrable domain)
// has no sibling and returns "".
func wwwSibling(host string) string {
	if _, wild := wildcardBase(host); wild {
		return ""
	}
	reg := registrableDomain(host)
	if reg == "" {
		return ""
	}
	lower := strings.ToLower(host)
	switch lower {
	case reg:
		return "www." + reg
	case "www." + reg:
		return reg
	default:
		return ""
	}
}

// expandPairedDomains canonicalizes raw declared custom domains and applies
// Render's www<->apex auto-pairing rule (render.com/docs/blueprint-spec,
// docs/render-artifacts/custom-domain-pairing.md):
//   - Declaring an apex ("example.com") auto-adds "www.example.com" redirecting to "example.com".
//   - Declaring a "www" host ("www.example.com") auto-adds "example.com" redirecting to "www.example.com".
//   - Declaring both explicitly (in either order) serves both directly with no redirect.
//   - Non-www subdomains ("app.example.com") and wildcards ("*.example.com") are left unpaired.
//
// Explicitly declared hosts come first in canonicalized declaration order
// (deduplicated), followed by auto-paired siblings in declaration order.
func expandPairedDomains(raw []string) (primary string, extra []string, redirects map[string]string, err error) {
	explicit, err := canonicalHosts(raw)
	if err != nil {
		return "", nil, nil, err
	}
	if len(explicit) == 0 {
		return "", nil, nil, nil
	}
	seen := make(map[string]struct{}, len(explicit)*2)
	for _, h := range explicit {
		seen[h] = struct{}{}
	}
	expanded := make([]string, len(explicit), len(explicit)*2)
	copy(expanded, explicit)
	for _, h := range explicit {
		sib := wwwSibling(h)
		if sib == "" {
			continue
		}
		if _, exists := seen[sib]; exists {
			continue
		}
		seen[sib] = struct{}{}
		expanded = append(expanded, sib)
		if redirects == nil {
			redirects = map[string]string{}
		}
		redirects[sib] = h
	}
	primary = expanded[0]
	if len(expanded) > 1 {
		extra = expanded[1:]
	}
	return primary, extra, redirects, nil
}

// platformHost returns the App's platform hostname `<subdomain>.<base-domain>`
// — the CNAME/ALIAS target a custom domain points at. Prefers BEX_BASE_DOMAIN
// (the same value the operator computes URLs from, so it's correct even
// before the operator has written status), falling back to the
// `<subdomain>.<something>` entry in the App's status URLs (the
// Expose-generated host). Empty if neither is available.
//
// subdomain is spec.subdomain — the control plane's globally-unique slug
// (w4/m19), the SAME value the operator's effectiveHosts prefers — falling
// back to app.Name for an App the control plane hasn't stamped (pre-migration
// or hand-applied). Never app.Name alone: two workspaces' same-named Apps
// would otherwise get identical, colliding DNS instructions.
func (s *Service) platformHost(app *appv1alpha1.App) string {
	subdomain := app.Spec.PlatformSubdomain(app.Name)
	if s.BaseDomain != "" {
		return subdomain + "." + s.BaseDomain
	}
	prefix := subdomain + "."
	for _, u := range append([]string{app.Status.URL}, app.Status.URLs...) {
		h := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/")
		if strings.HasPrefix(h, prefix) {
			return h
		}
	}
	return ""
}

// dnsZone is the zone a host's DNS instructions are relative to: its
// registrable domain, or the host itself when it has none.
func dnsZone(host string) string {
	if zone := registrableDomain(host); zone != "" {
		return zone
	}
	return host
}

// dnsRecordFor computes the DNS record the tenant must create for host, given its
// already-classified dtype ("apex"/"subdomain") and the app's platform host as the
// target. A subdomain gets a CNAME named by its labels below the registrable
// domain, the zone its owner manages (www.example.co.uk -> "www"); an apex gets
// an ALIAS at "@". Target is the platform host; empty target still yields a
// well-typed record (the dashboard renders the type/host guidance regardless).
func dnsRecordFor(host, dtype, platformHost string) DNSRecordView {
	if dtype == "apex" {
		return DNSRecordView{Type: "ALIAS", Name: "@", Value: platformHost}
	}
	name := normalizeHostname(host)
	if label, ok := strings.CutSuffix(name, "."+dnsZone(name)); ok {
		name = label
	}
	return DNSRecordView{Type: "CNAME", Name: name, Value: platformHost}
}

// domainCertificateIssued reports whether cert-manager has issued a TLS
// certificate for the host by looking for the corresponding TLS Secret. Any
// absence or error, and a certificate past its end date, is treated as
// "pending" — the conservative state during cert issuance. (Named for the
// certificate axis: on the wire "verified" means DNS verification since
// w5/m137.)
func (s *Service) domainCertificateIssued(ctx context.Context, app *appv1alpha1.App, host string) bool {
	ready, _ := domainCertificateReady(ctx, s.Client, app, s.BaseDomain, host, s.Now())
	return ready
}

// domainCertificateReady reads the TLS Secret the operator issues host's
// certificate into, named as the operator names it, from the host's place
// among the hosts it serves with baseDomain (AppSpec.TLSSecretNameFor), and
// reports whether it holds a certificate good at now.
func domainCertificateReady(ctx context.Context, cl client.Client, app *appv1alpha1.App, baseDomain, host string, now time.Time) (bool, error) {
	var sec corev1.Secret
	// cert-manager writes the TLS Secret into the App's own namespace (its
	// Ingress lives there), which is the per-tenant `<ws>` namespace under ADR043,
	// not the shared one — read it from the App's namespace.
	err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Spec.TLSSecretNameFor(app.Name, baseDomain, host)}, &sec)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	return err == nil && appv1alpha1.CertificateIssued(sec.Data[corev1.TLSCertKey], now), err
}

// cert-manager's ACME objects, read unstructured: the backend's scheme carries
// only bex's own CRD types, so these follow the CNPG precedent in
// internal/postgres/recovery.go rather than vendoring cert-manager's Go module
// for three status strings.
// All three are the SINGULAR kinds; listUnstructured appends "List" itself.
var (
	certManagerCertificateGVK = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}
	acmeChallengeGVK          = schema.GroupVersionKind{Group: "acme.cert-manager.io", Version: "v1", Kind: "Challenge"}
	acmeOrderGVK              = schema.GroupVersionKind{Group: "acme.cert-manager.io", Version: "v1", Kind: "Order"}
)

// domainCertificateReason explains, in cert-manager's own words, why the host
// has no certificate yet — the diagnosis a tenant otherwise cannot reach. A
// Cloudflare-proxied apex is the motivating case: the HTTP-01 solver answers
// 404, cert-manager records `wrong status code '404'` on the Challenge, and the
// tenant sees a bare clock icon for weeks (w3/037).
//
// Precedence runs most-specific first: the Challenge names the actual failing
// exchange, the Order names a failed authorization once the challenge is gone,
// and the Certificate's Ready condition is the generic fallback. A Challenge or
// Order made for another issuer than the one the Certificate names now is an
// earlier CA's, from before the operator moved the host (ADR005 § Two
// certificate authorities), and explains nothing about this attempt.
//
// A CA's CAA refusal is replaced by caaRefusedReason, which says what to add.
//
// EVERY failure — cert-manager not installed, no RBAC, a read error — yields an
// empty string, never an error. The reason is a hint layered on top of the
// authoritative Secret-based status (domainCertificateReady); a cluster without
// it must degrade to exactly today's behavior rather than fail the domain read.
func domainCertificateReason(ctx context.Context, cl client.Client, app *appv1alpha1.App, baseDomain, host string) string {
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(certManagerCertificateGVK)
	// The Certificate's name is known exactly — cert-manager's ingress-shim
	// names it after the Ingress tls[].secretName, which is tlsSecretForHost,
	// and the operator keeps that name when it moves the host — so this is a
	// Get, not a filtered List like the two ACME kinds (whose objects carry
	// generated names and must be matched on their dnsName).
	var issuer string
	if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Spec.TLSSecretNameFor(app.Name, baseDomain, host)}, cert); err != nil {
		cert = nil
	} else {
		issuer, _, _ = unstructured.NestedString(cert.Object, "spec", "issuerRef", "name")
	}
	reason := acmeChallengeReason(ctx, cl, app.Namespace, host, issuer)
	if reason == "" {
		reason = acmeOrderReason(ctx, cl, app.Namespace, host, issuer)
	}
	if reason == "" {
		reason = certificateReadyReason(cert)
	}
	if appv1alpha1.CertificateRefusedOnCAA(reason) {
		return caaRefusedReason
	}
	return reason
}

// caaRefusedReason is a CAA refusal in plain words (w21/m618): the two CAs bex
// issues from, as Render's custom-domains page names its own, Let's Encrypt
// (letsencrypt.org) and Google Trust Services (pki.goog). Once one of them may
// issue, the operator moves the host to it.
const caaRefusedReason = "The domain's CAA records do not allow bex's certificate authorities to issue its certificate. " +
	`Add CAA "issue" records for letsencrypt.org and pki.goog (and "issuewild" records for a wildcard domain), or remove the CAA records.`

// sameIssuer reports whether an ACME object made for objectIssuer belongs to
// the Certificate's current issuer. An unknown name on either side matches.
func sameIssuer(item unstructured.Unstructured, issuer string) bool {
	objectIssuer, _, _ := unstructured.NestedString(item.Object, "spec", "issuerRef", "name")
	return issuer == "" || objectIssuer == "" || objectIssuer == issuer
}

// listUnstructured is the shared read for all three ACME kinds. A nil result
// means "nothing to say" for any reason at all — see domainCertificateReason.
func listUnstructured(ctx context.Context, cl client.Client, gvk schema.GroupVersionKind, namespace string) []unstructured.Unstructured {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: gvk.Group, Version: gvk.Version, Kind: gvk.Kind + "List"})
	if err := cl.List(ctx, list, client.InNamespace(namespace)); err != nil {
		return nil
	}
	return list.Items
}

// acmeChallengeReason returns the reason on the Challenge issuer made for
// exactly host. Challenges carry generated names but name their host in
// spec.dnsName, so the match is on that field rather than on a derived object
// name.
func acmeChallengeReason(ctx context.Context, cl client.Client, namespace, host, issuer string) string {
	// A wildcard's Challenge names its base and is marked wildcard (w4/m326),
	// so it is never confused with the base's own.
	name, wildcard := wildcardBase(host)
	if !wildcard {
		name = host
	}
	for _, item := range listUnstructured(ctx, cl, acmeChallengeGVK, namespace) {
		dnsName, _, _ := unstructured.NestedString(item.Object, "spec", "dnsName")
		isWildcard, _, _ := unstructured.NestedBool(item.Object, "spec", "wildcard")
		if !strings.EqualFold(dnsName, name) || isWildcard != wildcard || !sameIssuer(item, issuer) {
			continue
		}
		if reason, _, _ := unstructured.NestedString(item.Object, "status", "reason"); reason != "" {
			return reason
		}
	}
	return ""
}

// acmeOrderReason returns the reason on a FAILED Order issuer made covering
// host. A valid or still-pending Order is not a diagnosis — only a terminal
// failure explains an absent certificate — and cert-manager garbage-collects
// the Challenge once an Order fails, which is exactly when this fallback
// matters.
func acmeOrderReason(ctx context.Context, cl client.Client, namespace, host, issuer string) string {
	for _, item := range listUnstructured(ctx, cl, acmeOrderGVK, namespace) {
		dnsNames, _, _ := unstructured.NestedStringSlice(item.Object, "spec", "dnsNames")
		if !slices.ContainsFunc(dnsNames, func(n string) bool { return strings.EqualFold(n, host) }) || !sameIssuer(item, issuer) {
			continue
		}
		state, _, _ := unstructured.NestedString(item.Object, "status", "state")
		if state != "invalid" && state != "errored" && state != "expired" {
			continue
		}
		if reason, _, _ := unstructured.NestedString(item.Object, "status", "reason"); reason != "" {
			return reason
		}
		return "ACME order " + state
	}
	return ""
}

// certificateReadyReason returns the message on the Certificate's Ready
// condition while it is not True — the generic fallback when neither a
// Challenge nor a failed Order is present (issuer misconfiguration, rate
// limiting, a CertificateRequest that never became an Order). A nil cert (none
// read) has nothing to say.
func certificateReadyReason(cert *unstructured.Unstructured) string {
	if cert == nil {
		return ""
	}
	conditions, _, _ := unstructured.NestedSlice(cert.Object, "status", "conditions")
	for _, raw := range conditions {
		condition, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		condType, _, _ := unstructured.NestedString(condition, "type")
		condStatus, _, _ := unstructured.NestedString(condition, "status")
		if condType != "Ready" || condStatus == "True" {
			continue
		}
		if message, _, _ := unstructured.NestedString(condition, "message"); message != "" {
			return message
		}
	}
	return ""
}

// domainView builds a DomainView for one host on the given App. platformHost is
// passed in (host-independent, so callers compute it once per app rather than per
// host). The TLS Secret lookup makes the certificate status truthful at query time.
func (s *Service) domainView(ctx context.Context, app *appv1alpha1.App, host, platformHost string) DomainView {
	certVerified := s.domainCertificateIssued(ctx, app, host)
	cStatus := "pending"
	if certVerified {
		cStatus = "verified"
	}
	// "active" once the cert is issued and the App is not suspended; "pending" otherwise.
	sStatus := "pending"
	if certVerified && !app.Spec.Suspended {
		sStatus = "active"
	}
	dtype := domainType(host)
	// A storeless host in the spec was admitted by the synchronous traffic
	// gate, so it is DNS-verified by construction. No claim row timestamps it;
	// the App's creation time is the honest bound Render's required
	// createdAt can carry.
	view := DomainView{
		ID:                 host,
		Name:               host,
		ServiceID:          publicID(app),
		ServiceName:        core.DisplayedAppName(app),
		DomainType:         dtype,
		PublicSuffix:       domainPublicSuffix(host),
		VerificationStatus: "verified",
		CertificateStatus:  cStatus,
		ServerStatus:       sStatus,
		RedirectForName:    app.Spec.HostRedirects[host],
		DNSRecord:          dnsRecordFor(host, dtype, platformHost),
		ChallengeRecord:    s.challengeRecordFor(app, host),
		EdgeAddresses:      s.edgeAddressesFor(dtype),
	}
	if at := core.CreatedAt(app); !at.IsZero() {
		view.CreatedAt = at.UTC().Format(time.RFC3339Nano)
	}
	if !certVerified {
		view.CertificateReason = domainCertificateReason(ctx, s.Client, app, s.BaseDomain, host)
	}
	return view
}

func (s *Service) domainClaimView(ctx context.Context, app *appv1alpha1.App, claim store.Domain, platformHost string) DomainView {
	view := DomainView{
		ID:                cmp.Or(claim.ID, claim.Host),
		Name:              claim.Host,
		ServiceID:         publicID(app),
		ServiceName:       core.DisplayedAppName(app),
		DomainType:        domainType(claim.Host),
		PublicSuffix:      domainPublicSuffix(claim.Host),
		CertificateStatus: "pending",
		ServerStatus:      "pending",
		RedirectForName:   claim.RedirectForName,
	}
	// Internal claim_state pending is Render's "unverified" on the wire.
	if claim.ClaimState == "verified" {
		view.VerificationStatus = "verified"
	} else {
		view.VerificationStatus = "unverified"
	}
	if !claim.CreatedAt.IsZero() {
		view.CreatedAt = claim.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	view.DNSRecord = dnsRecordFor(claim.Host, view.DomainType, platformHost)
	view.ChallengeRecord = s.challengeRecordFor(app, claim.Host)
	view.EdgeAddresses = s.edgeAddressesFor(view.DomainType)
	if claim.ClaimState != "verified" {
		view.VerificationReason = boundVerificationReason(claim.VerificationReason)
		return view
	}
	if s.domainCertificateIssued(ctx, app, claim.Host) {
		view.CertificateStatus = "verified"
		if !app.Spec.Suspended {
			view.ServerStatus = "active"
		}
		return view
	}
	// DNS is verified but the certificate is not issued — the one state that
	// can stall for weeks, and the only one with a reason worth reading. An
	// unverified claim is never projected into spec.hosts, so no Ingress and
	// no ACME exchange exist for it to explain (it returned above).
	view.CertificateReason = domainCertificateReason(ctx, s.Client, app, s.BaseDomain, claim.Host)
	return view
}

func (s *Service) managedDomainClaims(app *appv1alpha1.App) (domainClaimStore, string, bool) {
	appID := managedAppID(app)
	claims, ok := s.Store.(domainClaimStore)
	return claims, appID, ok && appID != ""
}

// claimDeclarations is app's declared domains as managed claims, less its own
// platform subdomain (and any auto-paired sibling of it): a create or Blueprint
// may re-state that host in hosts, but as a claim it could never verify and its
// DNS row would ask for a CNAME to itself (w4/558). It already serves without one.
func (s *Service) claimDeclarations(app *appv1alpha1.App) []store.DomainDeclaration {
	declarations := domainDeclarations(app.Spec.Host, app.Spec.Hosts, app.Spec.HostRedirects)
	own := s.ownPlatformHost(app)
	return slices.DeleteFunc(declarations, func(d store.DomainDeclaration) bool {
		return d.Host == own || (own != "" && d.RedirectForName == own)
	})
}

// pruneUnpairableSiblings drops any auto-paired redirecting sibling from spec
// whose canonical target is the service's own platform host or whose own
// hostname is platform-reserved. Explicitly declared hosts (those not in
// spec.HostRedirects) are never dropped, so reserved explicit hosts are still
// refused by checkHostsClaimable. This mirrors addDomainPair's best-effort
// rule for reserved siblings without weakening checks on declared hosts.
func (s *Service) pruneUnpairableSiblings(spec *appv1alpha1.AppSpec, ownHost string) {
	if len(spec.HostRedirects) == 0 {
		return
	}
	var dropped map[string]bool
	for host, target := range spec.HostRedirects {
		if target == "" || target == host {
			continue
		}
		if (ownHost != "" && target == ownHost) || s.reservedHost(ownHost, host) {
			if dropped == nil {
				dropped = map[string]bool{}
			}
			dropped[host] = true
		}
	}
	if len(dropped) == 0 {
		return
	}
	for host := range dropped {
		delete(spec.HostRedirects, host)
	}
	if len(spec.HostRedirects) == 0 {
		spec.HostRedirects = nil
	}
	spec.Hosts = slices.DeleteFunc(slices.Clone(spec.Hosts), func(h string) bool { return dropped[h] })
	if len(spec.Hosts) == 0 {
		spec.Hosts = nil
	}
	if dropped[spec.Host] {
		spec.Host = ""
		if len(spec.Hosts) > 0 {
			spec.Host, spec.Hosts = spec.Hosts[0], spec.Hosts[1:]
			if len(spec.Hosts) == 0 {
				spec.Hosts = nil
			}
		}
	}
}

func domainDeclarations(primary string, hosts []string, redirects map[string]string) []store.DomainDeclaration {
	out := make([]store.DomainDeclaration, 0, len(hosts)+1)
	if primary != "" {
		out = append(out, store.DomainDeclaration{Host: primary, Primary: true, RedirectForName: redirects[primary]})
	}
	for _, host := range hosts {
		if host != "" {
			out = append(out, store.DomainDeclaration{Host: host, RedirectForName: redirects[host]})
		}
	}
	return out
}

// sameDomainDeclarations reports whether durable claims and declared domains
// describe the same set of hosts and redirect targets. The internal Primary
// flag is ignored because API-added domains (AddDomain) store Primary=false
// while create/Blueprint declarations mark spec.Host Primary=true for the same
// logical custom-domain configuration.
func sameDomainDeclarations(claims []store.Domain, declarations []store.DomainDeclaration) bool {
	if len(claims) != len(declarations) {
		return false
	}
	byHost := make(map[string]store.Domain, len(claims))
	for _, claim := range claims {
		byHost[claim.Host] = claim
	}
	for _, declaration := range declarations {
		claim, ok := byHost[declaration.Host]
		if !ok || claim.RedirectForName != declaration.RedirectForName {
			return false
		}
	}
	return true
}

// effectiveHostRedirect returns the redirect target for host when spec
// redirects host to a different canonical host, or "" when host is served
// directly.
func effectiveHostRedirect(spec appv1alpha1.AppSpec, host string) string {
	target := spec.HostRedirects[host]
	if target == "" || target == host {
		return ""
	}
	return target
}

// canonicalStringMap clones m and normalizes an empty map to nil so CR diffs
// never see a spurious change between nil and empty map[string]string{}.
func canonicalStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return maps.Clone(m)
}

// sameSpecDomains reports whether a and b declare the same set of custom
// domains with identical redirect targets, regardless of the internal
// Spec.Host / Spec.Hosts split or slice order.
func sameSpecDomains(a, b appv1alpha1.AppSpec) bool {
	toMap := func(spec appv1alpha1.AppSpec) map[string]string {
		hosts := blueprintDomainList(spec)
		out := make(map[string]string, len(hosts))
		for _, h := range hosts {
			out[h] = effectiveHostRedirect(spec, h)
		}
		return out
	}
	return maps.Equal(toMap(a), toMap(b))
}

// configuredDomainSpec returns a copy of a.Spec populated with all configured
// custom domains — verified and pending managed claims alike, including each
// claim's RedirectForName — so the Blueprint planner and exporter observe the
// same domain set regardless of DNS verification state.
func (s *Service) configuredDomainSpec(ctx context.Context, a *appv1alpha1.App) (appv1alpha1.AppSpec, error) {
	spec := *a.Spec.DeepCopy()
	claims, appID, ok := s.managedDomainClaims(a)
	if !ok {
		return spec, nil
	}
	rows, err := claims.ListDomainClaims(ctx, appID)
	if err != nil {
		return appv1alpha1.AppSpec{}, err
	}
	if len(rows) == 0 {
		return spec, nil
	}
	var primary string
	var extra []string
	redirects := map[string]string{}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.Host == "" {
			continue
		}
		seen[row.Host] = true
		if row.Primary && primary == "" {
			primary = row.Host
		} else {
			extra = append(extra, row.Host)
		}
		if row.RedirectForName != "" && row.RedirectForName != row.Host {
			redirects[row.Host] = row.RedirectForName
		}
	}
	for _, host := range appDomains(a) {
		if host != "" && !seen[host] {
			seen[host] = true
			extra = append(extra, host)
			if target := effectiveHostRedirect(a.Spec, host); target != "" {
				redirects[host] = target
			}
		}
	}
	if primary == "" && len(extra) > 0 {
		primary, extra = extra[0], extra[1:]
	}
	if len(extra) == 0 {
		extra = nil
	}
	if len(redirects) == 0 {
		redirects = nil
	}
	spec.Host = primary
	spec.Hosts = extra
	spec.HostRedirects = redirects
	return spec, nil
}

func applyVerifiedDomainClaims(spec *appv1alpha1.AppSpec, claims []store.Domain) {
	claimed := make(map[string]bool, len(claims))
	for _, claim := range claims {
		claimed[claim.Host] = true
	}
	primary := ""
	var hosts []string
	redirects := map[string]string{}
	for _, claim := range claims {
		if claim.ClaimState != "verified" {
			continue
		}
		if claim.Primary && primary == "" {
			primary = claim.Host
		} else {
			hosts = append(hosts, claim.Host)
		}
		if claim.RedirectForName != "" && claim.RedirectForName != claim.Host && claimed[claim.RedirectForName] {
			redirects[claim.Host] = claim.RedirectForName
		}
	}
	if len(redirects) == 0 {
		redirects = nil
	}
	spec.Host = primary
	spec.Hosts = hosts
	spec.HostRedirects = redirects
}

// projectDomainClaims is the only managed-claim bridge into serving intent.
// Pending rows are absent from Host/Hosts/HostRedirects; a verified redirecting
// sibling emits its redirect as long as its canonical target claim exists on
// the App (even while that target is still pending DNS verification), so the
// sibling never serves the app directly.
func (s *Service) projectDomainClaims(ctx context.Context, app *appv1alpha1.App, claims []store.Domain) error {
	baseObject := app.DeepCopy()
	applyVerifiedDomainClaims(&app.Spec, claims)
	if baseObject.Spec.Host == app.Spec.Host && slices.Equal(baseObject.Spec.Hosts, app.Spec.Hosts) && maps.Equal(baseObject.Spec.HostRedirects, app.Spec.HostRedirects) {
		return nil
	}
	s.recordRoutersBeforeHostChange(ctx, baseObject)
	base := client.MergeFrom(baseObject)
	resourcemeta.Touch(app, s.Now())
	return s.Client.Patch(ctx, app, base)
}

// ListDomains returns durable managed claims (including pending rows) or, in
// storeless mode, the custom domains already admitted into the App spec.
func (s *Service) ListDomains(ctx context.Context, appName string) ([]DomainView, error) {
	app, err := s.authorizeDomainsList(ctx, appName)
	if err != nil {
		return nil, err
	}
	return s.listDomainsFetched(ctx, app)
}

// authorizeDomainsList is the custom-domain list head: it authorizes can_view
// on the service before any limit argument is judged, returning the app the
// fetched tail reads. Adapters run it before judging the limit so an
// unauthorized caller reads the authz refusal, never the limit's 400. The
// verb is explicit so every path audits as the ListDomains call recorded.
func (s *Service) authorizeDomainsList(ctx context.Context, appName string) (*appv1alpha1.App, error) {
	return s.AuthorizeAppAs(ctx, "apps.ListDomains", core.RelCanView, appName)
}

// listDomainsFetched reads the domains of an already-authorized service:
// ListDomains for a caller the adapter already authorized
// (authorizeDomainsList).
func (s *Service) listDomainsFetched(ctx context.Context, app *appv1alpha1.App) ([]DomainView, error) {
	platformHost := s.platformHost(app) // host-independent — compute once for all hosts
	if claims, appID, ok := s.managedDomainClaims(app); ok {
		rows, err := claims.ListDomainClaims(ctx, appID)
		if err != nil {
			return nil, fmt.Errorf("list domain claims: %w", err)
		}
		out := make([]DomainView, 0, len(rows))
		for _, row := range rows {
			out = append(out, s.domainClaimView(ctx, app, row, platformHost))
		}
		return out, nil
	}
	out := make([]DomainView, 0, len(app.Spec.Hosts))
	for _, h := range app.Spec.Hosts {
		if h != "" {
			out = append(out, s.domainView(ctx, app, h, platformHost))
		}
	}
	return out, nil
}

// domainFilter is Render's list-custom-domains filter set, each field by its
// Render name. Every field is optional (empty ⇒ unfiltered).
type domainFilter struct {
	// Names holds the filter's pieces as sent: a blank or padded one is a name
	// no domain has.
	Names []string
	// The others are nil when omitted; "" is a refusal.
	VerificationStatus, DomainType, CreatedBefore, CreatedAfter *string
}

// filterDomains applies Render's custom-domain list filters: exact names (any
// of), verificationStatus, domainType and the exclusive createdBefore/
// createdAfter window. A value outside a filter's two and a time that does not
// parse are refused in Render's words, in its order (read live 2026-12-27,
// w6/m1173). REST, GraphQL, and MCP all route through here so the accepted
// vocabulary, its 400 and the rows it keeps cannot drift between the three
// surfaces.
//
// Render's own list answers 400 `invalid query string` to every createdBefore
// and createdAfter that parses. bex keeps the window its document declares.
func filterDomains(domains []DomainView, f domainFilter) ([]DomainView, error) {
	// Render's filter parser judges the window first, in its words
	// (core.FilterFieldTimes, w6/417).
	created, err := core.FilterFieldTimes.ParseWindowArgs("createdBefore", f.CreatedBefore, "createdAfter", f.CreatedAfter)
	if err != nil {
		return nil, err
	}
	// Render's public API calls the pre-verification value "unverified" — the
	// wire spelling bex now emits. Keep bex's established "pending" as an
	// additive alias so older bex clients keep filtering.
	status := onePiece(f.VerificationStatus)
	if slices.Equal(status, []string{"pending"}) {
		status = []string{"unverified"}
	}
	dtype := onePiece(f.DomainType)
	if err := resourcemeta.CustomDomainListTypeError(dtype); err != nil {
		return nil, err
	}
	if err := resourcemeta.CustomDomainListStatusError(status); err != nil {
		return nil, err
	}
	return core.Filter(domains, func(d DomainView) bool {
		return matchesAny(status, d.VerificationStatus) && matchesAny(dtype, d.DomainType) &&
			matchesAny(f.Names, d.Name) && created.Contains(d.CreatedAt)
	}), nil
}

// onePiece is an optional single value as a list filter's pieces.
func onePiece(value *string) []string {
	if value == nil {
		return nil
	}
	return []string{*value}
}

// domainHost resolves a custom-domain reference, Render's
// {customDomainIdOrName}: a cdm- id names the claim with that id on this
// service, anything else is a hostname (w4/389). An id with no claim here is
// the same not-found as an unknown hostname, and so is a malformed one: a
// dotless cdm- reference can be no hostname (w4/574).
func (s *Service) domainHost(ctx context.Context, app *appv1alpha1.App, ref string) (string, error) {
	if kind, ok := id.KindOf(ref); !ok || kind != id.Domain {
		if strings.HasPrefix(strings.ToLower(ref), id.Domain.Prefix()+"-") && !strings.Contains(ref, ".") {
			return "", core.NotFound("custom domain")
		}
		return ref, nil
	}
	if claims, appID, ok := s.managedDomainClaims(app); ok {
		rows, err := claims.ListDomainClaims(ctx, appID)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			if row.ID == ref {
				return row.Host, nil
			}
		}
	}
	return "", core.NotFound("custom domain")
}

// GetDomain returns one custom domain by cdm- id or hostname, or
// core.NotFound("custom domain") once the service has authorized (w4/154).
func (s *Service) GetDomain(ctx context.Context, appName, hostname string) (DomainView, error) {
	app, err := s.AuthorizeApp(ctx, core.RelCanView, appName)
	if err != nil {
		return DomainView{}, err
	}
	if hostname, err = s.domainHost(ctx, app, hostname); err != nil {
		return DomainView{}, err
	}
	hostname = normalizeHostname(hostname)
	platformHost := s.platformHost(app)
	if claims, appID, ok := s.managedDomainClaims(app); ok {
		row, err := claims.GetDomainClaim(ctx, appID, hostname)
		if errors.Is(err, store.ErrNotFound) {
			return DomainView{}, core.NotFound("custom domain")
		}
		if err != nil {
			return DomainView{}, err
		}
		return s.domainClaimView(ctx, app, row, platformHost), nil
	}
	for _, h := range app.Spec.Hosts {
		if h == hostname {
			return s.domainView(ctx, app, h, platformHost), nil
		}
	}
	return DomainView{}, core.NotFound("custom domain")
}

func (s *Service) VerifyDomain(ctx context.Context, appName, hostname string) (DomainView, error) {
	// Deferred audit (w4/m122). Verification FAILING is the normal first
	// outcome — a Re-check before the traffic record propagates — so auditing
	// at authorize time put a `custom_domain_verified` row in the feed on the
	// common path. Live, five Re-checks on a domain that never verified
	// produced five "Custom domain verified" rows while the domain's own row
	// still read Pending. The row is recorded only at an actual promotion,
	// in checkAndPromoteClaim.
	app, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, appName)
	if err != nil {
		return DomainView{}, err
	}
	// Validation first: a malformed or unresolvable hostname is a 400 on
	// its own merits, never masked by the billing refusal a valid verify
	// meets below, as Scale's count validation does (#487).
	if hostname, err = s.domainHost(ctx, app, hostname); err != nil {
		return DomainView{}, err
	}
	hostname, err = canonicalHostname(hostname)
	if err != nil {
		return DomainView{}, err
	}
	claims, appID, managed := s.managedDomainClaims(app)
	if !managed {
		if !slices.Contains(app.Spec.Hosts, hostname) {
			return DomainView{}, core.NotFound("custom domain")
		}
		// Existence first, as above: only a domain the service has meets
		// the billing gate a cert-retry stamp or a live verify takes.
		if err := s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]); err != nil {
			return DomainView{}, err
		}
		if err := s.requestCertRetryIfStalled(ctx, app, hostname); err != nil {
			return DomainView{}, err
		}
		return s.domainView(ctx, app, hostname, s.platformHost(app)), nil
	}
	claim, err := claims.GetDomainClaim(ctx, appID, hostname)
	if errors.Is(err, store.ErrNotFound) {
		return DomainView{}, core.NotFound("custom domain")
	}
	if err != nil {
		return DomainView{}, err
	}
	// Existence first: an unknown domain is a 404 on its own merits, never
	// masked by the billing refusal. A verified domain is served and
	// metered, so making one live — promotion, an attempt record, a
	// cert-retry stamp — is a billable mutation (ADR040, w33/m919).
	if err := s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]); err != nil {
		return DomainView{}, err
	}
	if claim.ClaimState == "verified" {
		if err := s.requestCertRetryIfStalled(ctx, app, claim.Host); err != nil {
			return DomainView{}, err
		}
		return s.domainClaimView(ctx, app, claim, s.platformHost(app)), nil
	}
	// Render's manual Verify is a trigger, not a synchronous verdict: an
	// unpointed domain returns its fresh unverified view, never a conflict.
	// The background sweep runs the same check without a caller.
	claim, err = s.checkAndPromoteClaim(ctx, app, claims, appID, claim)
	if err != nil {
		return DomainView{}, err
	}
	return s.domainClaimView(ctx, app, claim, s.platformHost(app)), nil
}

// requestCertRetryIfStalled stamps a cooldown-bounded per-host TLS retry
// annotation on app and kicks the operator when a DNS-verified custom domain
// has no issued TLS Secret, or one whose certificate has expired, and its live
// traffic DNS (plus wildcard _acme-challenge delegation) currently points at
// this service (w22/m832). Never stamps when the TLS Secret is already issued
// (or unreadable), when live DNS does not point at the service, or within the
// 60s per-host cooldown.
func (s *Service) requestCertRetryIfStalled(ctx context.Context, app *appv1alpha1.App, host string) error {
	ready, err := domainCertificateReady(ctx, s.Client, app, s.BaseDomain, host, s.Now())
	if err != nil || ready {
		return nil
	}
	if ok, _ := s.diagnoseDomainTraffic(ctx, app, host); !ok {
		return nil
	}
	baseObject := app.DeepCopy()
	stamped, err := appv1alpha1.StampCertRetryRequest(app, host, s.Now(), appDomains(app))
	if err != nil || !stamped {
		return err
	}
	if err := s.Client.Patch(ctx, app, client.MergeFrom(baseObject)); err != nil {
		return err
	}
	if s.Kick != nil {
		s.Kick()
	}
	return nil
}

// checkAndPromoteClaim is the one verification path, shared by the manual
// Verify verb and the background sweep (domain_verification_worker.go): if
// the claim's traffic DNS now points at this App's platform host, promote it,
// project the verified claim set, kick the reconciler, and record the one
// verified event. An unpointed or unresolvable record is not an error — the
// claim stays unverified with a bounded attempt recorded. A row deleted or
// recreated during the lookup fails promotion's CAS and the replacement
// stays unverified; the freshly read row is returned either way.
func (s *Service) checkAndPromoteClaim(ctx context.Context, app *appv1alpha1.App, claims domainClaimStore, appID string, claim store.Domain) (store.Domain, error) {
	if claim.ClaimState == "verified" {
		return claim, nil
	}
	recordFailed := func(reason string) (store.Domain, error) {
		_ = claims.RecordDomainVerificationAttempt(ctx, appID, claim.ID, s.Now(), reason)
		claim.VerificationReason = reason
		return claim, nil
	}
	if ok, reason := s.diagnoseDomainTraffic(ctx, app, claim.Host); !ok {
		return recordFailed(reason)
	}
	// A claim added while the claim it overlaps was still pending saw nothing
	// to refuse. Whichever verifies second stays unverified, so another
	// workspace's wildcard never captures a host, and a name under it never
	// verifies on the wildcard's own record (w4/m326). The index is the fast
	// pre-check. The store checks again as it promotes, serialized across
	// replicas, because this replica's index can predate another's promotion.
	if covered, err := s.hostCoveredElsewhere(ctx, app, claim.Host); err != nil {
		return claim, err
	} else if covered {
		return recordFailed("")
	}
	promoted, didPromote, err := claims.PromoteDomainClaim(ctx, appID, claim.ID, s.Now(), wwwSibling(claim.Host))
	if errors.Is(err, store.ErrDomainPartnerVerified) {
		return recordFailed("The matching www or apex domain is already verified on another service.")
	}
	if errors.Is(err, store.ErrDomainCovered) {
		return recordFailed("")
	}
	if err == nil && !didPromote {
		return promoted, nil // another replica promoted it; its side effects stand
	}
	if errors.Is(err, store.ErrConflict) {
		fresh, getErr := claims.GetDomainClaim(ctx, appID, claim.Host)
		if getErr != nil {
			return claim, getErr
		}
		return fresh, nil // replaced mid-check; the new row verifies on its own record
	}
	if err != nil {
		return claim, err
	}
	rows, err := claims.ListDomainClaims(ctx, appID)
	if err != nil {
		return promoted, err
	}
	if err := s.projectDomainClaims(ctx, app, rows); err != nil {
		return promoted, err
	}
	recordHostClaims(ctx, app)
	if s.Kick != nil {
		s.Kick()
	}
	s.RecordDomainEffect(ctx, app, core.AuditVerbVerifyDomain, claim.Host)
	return promoted, nil
}

// ownPlatformHost is the App's own `<slug>.<base>` auto host — the single
// `*.<base>` name exempt from reservedHost. It derives from the App's
// globally-unique platform subdomain (spec.subdomain, w4/m19), NEVER the
// workspace-local CR name: App names collide across tenants (ADR043 per-tenant
// namespaces), so exempting a caller-supplied `<appName>.<base>` let a tenant
// name its service after a victim's slug and claim the victim's platform host
// (codex F5). Empty when BaseDomain is unset (nothing to exempt under it), or
// for a nil app: a service not created yet has no slug, so it exempts nothing.
func (s *Service) ownPlatformHost(app *appv1alpha1.App) string {
	if s.BaseDomain == "" || app == nil {
		return ""
	}
	return app.Spec.PlatformSubdomain(app.Name) + "." + s.BaseDomain
}

// reservedHost reports whether host is a platform-owned name no App may claim as
// a custom domain. Reserved: the BEX_BASE_DOMAIN apex, and any `<label…>.<base>`
// platform host other than this App's own `<slug>.<base>` auto host (the whole
// `*.<base>` namespace is platform-controlled — its DNS resolves to the shared
// ingress, so a foreign claim would pass ACME and hijack another App's platform
// subdomain), plus the dashboard host when configured. Render likewise reserves
// its own `*.onrender.com` subdomains; the dashboard/base-apex entries are the
// bex analog for the platform's own control-plane hosts. Inert when BaseDomain is
// unset (nothing to reserve under it). ownPlatformHost is the resolved App's own
// exempt `<slug>.<base>` host (from s.ownPlatformHost) — pass the immutable slug
// host, never the caller-supplied CR name (codex F5).
func (s *Service) reservedHost(ownPlatformHost, host string) bool {
	if s.BaseDomain != "" {
		if host == s.BaseDomain {
			return true // the base-domain apex itself
		}
		// a `<x>.<base>` platform host — reserved unless it's this App's own auto host
		if strings.HasSuffix(host, "."+s.BaseDomain) && host != ownPlatformHost {
			return true
		}
	}
	return s.dedicatedZoneHostReserved(host) || s.platformHostReserved(host)
}

// reservedHostFor is reservedHost for a host app names itself. The ops
// workspace (BEX_OPS_WORKSPACE, docs/ADR088 §4) is the operator's own, so its
// services may claim a concrete host that only a reserved zone holds: the
// operator's own sites under bex.co (docs/ADR005 § Reserved hosts). The
// platform hosts themselves, the `*.<base>` namespace, the sandbox-ports domain,
// the ACME delegation zone and wildcards stay reserved for it as for every
// workspace, and an auto-paired sibling is judged by reservedHost alone
// (pruneUnpairableSiblings, addDomainPair), so the operator gets exactly the
// hosts it names.
func (s *Service) reservedHostFor(app *appv1alpha1.App, ownPlatformHost, host string) bool {
	return s.reservedHost(ownPlatformHost, host) && !s.opsZoneHost(app, host)
}

// opsZoneHost reports whether host, named by an ops-workspace service, is
// reserved by a reserved zone and by no other rule.
func (s *Service) opsZoneHost(app *appv1alpha1.App, host string) bool {
	if s.OpsWorkspace == "" || app == nil || app.Labels[core.LabelTenant] != s.OpsWorkspace {
		return false
	}
	if appv1alpha1.IsWildcardHost(host) || slices.Contains(s.platformHosts(), host) || s.dedicatedZoneHostReserved(host) {
		return false
	}
	return s.BaseDomain == "" || !atOrUnder(host, s.BaseDomain)
}

// dedicatedZoneHostReserved reports a host at or under a zone the platform
// keeps for one use of its own. One is the domain public sandbox URLs are
// served from, when that is a domain of its own, as Render's onrender.run is
// apart from onrender.com (w22/059): its wildcard resolves to the shared edge,
// so a claim there would pass ACME and serve beside sandbox URLs. The other is
// the ACME delegation zone, which holds only the TXT records of wildcard
// certificate challenges (challengeTarget, docs/ADR005) and no service's
// host. Held apart from reservedZones so BEX_RESERVED_DOMAINS, which replaces
// those zones, can never release either. A zone at or under the base domain
// (equal is the sandbox domain's default) is left to the rule above, with
// each App's own host exempt.
func (s *Service) dedicatedZoneHostReserved(host string) bool {
	base := normalizeHostname(s.BaseDomain)
	for _, zone := range []string{s.SandboxPortsDomain, s.ACMEDelegationZone} {
		zone = normalizeHostname(zone)
		if zone != "" && (base == "" || !atOrUnder(zone, base)) && atOrUnder(host, zone) {
			return true
		}
	}
	return false
}

// platformHostReserved reports a host the platform itself serves (dashboard,
// API, SSH gateway) or one under their registrable apex — the whole `bex.co`
// zone is the operator's, so a tenant claim there is never verifiable and
// only produces a pending domain with nonsense DNS instructions. The
// BEX_BASE_DOMAIN apex is left to the rule above, which exempts each App's own
// auto host.
func (s *Service) platformHostReserved(host string) bool {
	platform := s.platformHosts()
	if slices.Contains(platform, host) {
		return true
	}
	for _, zone := range s.reservedZones(platform) {
		if atOrUnder(host, zone) {
			return true
		}
	}
	return false
}

// platformHosts are the hosts the platform itself serves that bex-api knows:
// the dashboard, API and SSH gateway, normalized.
func (s *Service) platformHosts() []string {
	var platform []string
	for _, h := range append([]string{s.DashboardHost}, s.PlatformHosts...) {
		if h = normalizeHostname(h); h != "" {
			platform = append(platform, h)
		}
	}
	return platform
}

// atOrUnder reports whether host is zone or a name under it.
func atOrUnder(host, zone string) bool {
	return host == zone || strings.HasSuffix(host, "."+zone)
}

// reservedZones are the domains no tenant may claim a host at or under:
// BEX_RESERVED_DOMAINS when set, else the registrable domain of each platform
// host other than BEX_BASE_DOMAIN's, which tenant hosts share. A self-hoster
// whose dashboard sits on their own domain (bex.acme.com) lists zones covering
// the platform's hosts to claim the rest of acme.com for services (w5/m121).
func (s *Service) reservedZones(platform []string) []string {
	if len(s.ReservedDomains) > 0 {
		return s.ReservedDomains
	}
	baseApex := registrableDomain(s.BaseDomain)
	var zones []string
	for _, host := range platform {
		if apex := registrableDomain(host); apex != "" && apex != baseApex && !slices.Contains(zones, apex) {
			zones = append(zones, apex)
		}
	}
	return zones
}

// ParseReservedDomains reads BEX_RESERVED_DOMAINS, a comma-separated list of
// zones, each held to the custom-domain hostname rule: a malformed entry
// refuses to start rather than reserve nothing.
func ParseReservedDomains(value string) ([]string, error) {
	var zones []string
	for _, entry := range strings.Split(value, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		zone, err := canonicalHostname(entry)
		if err != nil {
			return nil, err
		}
		if appv1alpha1.IsWildcardHost(zone) {
			return nil, fmt.Errorf("%q is a wildcard, not a zone", entry)
		}
		if !slices.Contains(zones, zone) {
			zones = append(zones, zone)
		}
	}
	return zones, nil
}

// errNoPublicIngress rejects a custom domain on a service type the platform
// never routes publicly. Built in one place so the create path, the add-domain
// verb, and the Blueprint validator word the same refusal identically.
func errNoPublicIngress(serviceType string) error {
	return fmt.Errorf("%w: a %s has no ingress and cannot have custom domains", core.ErrBadRequest, serviceType)
}

// errDomainInUse is the cross-App collision rejection — Render's "this domain
// already exists on another site" (core.ErrConflict => 409), coded
// CUSTOM_DOMAIN_IN_USE. Built in one place so the service-level guard and the
// store-race backstop word it identically. GraphQL's errorCode spells it
// domain_name_conflict, as Render's does (core.CodeExtensions, w2/095).
func errDomainInUse() *core.CodedError {
	return core.NewConflictError("CUSTOM_DOMAIN_IN_USE", "this domain already exists on another site", nil)
}

// domainInUse is errDomainInUse for a host owner may not add. When the service
// holding it is in owner's own workspace, GraphQL names it as Render's does
// under extensions.domainConflict, which Render's Add Custom Domain dialog
// links ("This domain is already in use on <service>", w2/095). A holder in
// another workspace stays unnamed (hostClaimedElsewhere).
func (s *Service) domainInUse(ctx context.Context, owner *appv1alpha1.App, host string) error {
	refusal := errDomainInUse()
	holder := s.workspaceDomainHolder(ctx, owner, host)
	if holder == nil {
		return refusal
	}
	return &domainConflictError{refusal: refusal, conflict: map[string]any{
		"serviceId":          core.AppPublicID(holder),
		"serviceName":        core.DisplayedAppName(holder),
		"userFacingTypeSlug": renderenv.ServiceTypeOf(holder.Spec.Type),
	}}
}

// domainConflictError adds domainConflict to a refusal's GraphQL extensions.
// REST and MCP find the plain refusal inside it and answer as before.
type domainConflictError struct {
	refusal  *core.CodedError
	conflict map[string]any
}

func (e *domainConflictError) Error() string { return e.refusal.Error() }
func (e *domainConflictError) Unwrap() error { return e.refusal }

func (e *domainConflictError) Extensions() map[string]any {
	ext := e.refusal.Extensions()
	ext["domainConflict"] = e.conflict
	return ext
}

// domainOwnerStore names the App whose stored claim holds a host (PGStore),
// pending or verified.
type domainOwnerStore interface {
	DomainOwner(ctx context.Context, host string) (appID string, ok bool, err error)
}

// workspaceDomainHolder is the service other than owner, in owner's own
// workspace, that stores host or its www<->apex sibling in its spec or holds
// a stored claim on one; nil when there is none or the lookup fails, since the
// refusal stands without it.
func (s *Service) workspaceDomainHolder(ctx context.Context, owner *appv1alpha1.App, host string) *appv1alpha1.App {
	hosts := []string{host}
	if sibling := wwwSibling(host); sibling != "" {
		hosts = append(hosts, sibling)
	}
	var claimants []string
	if owners, ok := s.Store.(domainOwnerStore); ok {
		for _, h := range hosts {
			if appID, held, err := owners.DomainOwner(ctx, h); err == nil && held {
				claimants = append(claimants, appID)
			}
		}
	}
	opts := []client.ListOption{client.InNamespace(cmp.Or(owner.Namespace, s.Namespace))}
	if tenantID := owner.Labels[core.LabelTenant]; tenantID != "" {
		opts = append(opts, client.MatchingLabels{core.LabelTenant: tenantID})
	}
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, opts...); err != nil {
		return nil
	}
	list.Items = core.ServiceApps(list.Items)
	workspace, self := s.claimWorkspace(owner), appClaimIdentity(owner)
	for i := range list.Items {
		app := &list.Items[i]
		if appClaimIdentity(app) == self || claimWorkspaceOf(app.Labels, app.Namespace) != workspace {
			continue
		}
		if slices.Contains(claimants, managedAppID(app)) || slices.ContainsFunc(hosts, func(h string) bool { return storesHost(app, h) }) {
			return app
		}
	}
	return nil
}

// storesHost reports whether app's spec stores host, normalized as the claim
// index normalizes it.
func storesHost(app *appv1alpha1.App, host string) bool {
	return normalizeHostname(app.Spec.Host) == host ||
		slices.ContainsFunc(app.Spec.Hosts, func(h string) bool { return normalizeHostname(h) == host })
}

// workspaceDomainCounter is the store seam behind the per-workspace
// custom-domain quota: PGStore counts one workspace's claims across all its
// apps. Storeless mode has no workspace aggregate, so the per-workspace cap is
// skipped there (the per-service cap still applies).
type workspaceDomainCounter interface {
	CountWorkspaceDomainClaims(ctx context.Context, workspaceID string) (int, error)
}

// errCustomDomainLimit is the cardinality-quota refusal — a coded 409
// (CUSTOM_DOMAIN_LIMIT) so REST, GraphQL, and MCP surface it identically,
// mirroring GIT_CONNECTION_LIMIT/ENV_GROUP_LIMIT.
func errCustomDomainLimit(scope string, count, limit int) error {
	return core.NewConflictError("CUSTOM_DOMAIN_LIMIT",
		fmt.Sprintf("%s already has %d custom domains (limit %d); remove one or raise the limit", scope, count, limit),
		map[string]any{"count": count, "limit": limit})
}

// checkCustomDomainQuota enforces the per-service and per-workspace
// custom-domain caps before a NEW host is claimed (codex-security round 18).
// existing is the App's current claim count, already known to the caller. The
// workspace count is a read-then-write check — an abuse bound, not a
// transaction, the documented env-group quota stance (round-11 #3). It runs
// before any DNS verification so an over-cap tenant pays no resolver fan-out.
func (s *Service) checkCustomDomainQuota(ctx context.Context, app *appv1alpha1.App, existing int) error {
	if s.MaxCustomDomainsPerService > 0 && existing >= s.MaxCustomDomainsPerService {
		return errCustomDomainLimit("this service", existing, s.MaxCustomDomainsPerService)
	}
	if s.MaxCustomDomainsPerWorkspace <= 0 {
		return nil
	}
	workspace := app.Labels[core.LabelTenant]
	counter, ok := s.Store.(workspaceDomainCounter)
	if !ok || workspace == "" {
		return nil // storeless or unlabeled: no workspace aggregate to count
	}
	count, err := counter.CountWorkspaceDomainClaims(ctx, workspace)
	if err != nil {
		return fmt.Errorf("count workspace domain claims: %w", err)
	}
	if count >= s.MaxCustomDomainsPerWorkspace {
		return errCustomDomainLimit("this workspace", count, s.MaxCustomDomainsPerWorkspace)
	}
	return nil
}

// customDomainUsageCounter is the store seam behind the payment gate below:
// the workspace's custom domains the meter counts (verified, a pair once).
type customDomainUsageCounter interface {
	CountedCustomDomains(ctx context.Context, before time.Time, workspaceID string) ([]store.CustomDomainUsage, error)
}

// requireCustomDomainPayment asks for a payment method before an add that
// would be charged: while the custom-domain meter is live
// (CustomDomainMeter), a domain past the plan's included count is billed
// (docs/ADR030 §16), and Render's create-custom-domain answers 402 to a
// workspace without payment information (w33/m919). The www/apex partner bex
// adds itself (redirectForName set) never asks: a pair counts once.
func (s *Service) requireCustomDomainPayment(ctx context.Context, app *appv1alpha1.App, redirectForName string) error {
	if redirectForName != "" {
		return nil
	}
	return s.requireNewDomainsPayment(ctx, app.Labels[core.LabelTenant], 1, 0)
}

// requireNewDomainsPayment is the payment gate behind every write that adds
// custom domains: the add verb (requireCustomDomainPayment), a service create
// and a Blueprint apply (w33/024). added is how many domains the write adds
// that count, each as if verified, since a pending claim is not counted until
// it verifies. released is how many verified counted domains the same write
// removes, as a Blueprint that replaces a service's domains does. With the
// meter held, nothing added, or the workspace still within its allowance,
// there is no charge to ask about.
func (s *Service) requireNewDomainsPayment(ctx context.Context, workspace string, added, released int) error {
	if !s.CustomDomainMeter || added == 0 {
		return nil
	}
	allowance, ok, err := s.customDomainAllowance(ctx, workspace)
	if err != nil || !ok || allowance.Unlimited || allowance.Used-released+added <= allowance.Included {
		return err
	}
	return s.RequirePaymentMethod(ctx, workspace)
}

// customDomainAllowance is a workspace's custom domains that count now, as
// the meter counts them (store.CountedCustomDomains: verified, a pair once),
// against the count its plan includes (core.IncludedCustomDomains). ok is
// false where no plan applies (the default tenant) or no store counts them.
type customDomainAllowance struct {
	Used, Included int
	Unlimited      bool
}

func (s *Service) customDomainAllowance(ctx context.Context, workspace string) (customDomainAllowance, bool, error) {
	counter, ok := s.Store.(customDomainUsageCounter)
	if !ok {
		return customDomainAllowance{}, false, nil
	}
	plan, ok, err := s.WorkspacePlanOf(ctx, workspace)
	if err != nil || !ok {
		return customDomainAllowance{}, false, err
	}
	var a customDomainAllowance
	a.Included, a.Unlimited = core.IncludedCustomDomains(plan)
	usage, err := counter.CountedCustomDomains(ctx, s.Now(), workspace)
	if err != nil {
		return customDomainAllowance{}, false, fmt.Errorf("count custom domains: %w", err)
	}
	for _, ws := range usage {
		a.Used += len(ws.VerifiedAt)
	}
	return a, true, nil
}

// countedDeclarations is how many of declarations count as a custom domain
// each, as store.CountedCustomDomains counts them once verified: all but the
// www/apex partners bex adds (RedirectForName set).
func countedDeclarations(declarations []store.DomainDeclaration) int {
	n := 0
	for _, d := range declarations {
		if d.RedirectForName == "" {
			n++
		}
	}
	return n
}

// checkWorkspaceDomainQuotaForApp applies the per-workspace custom-domain cap to
// a whole declared host set on the create/Blueprint path — the aggregate
// AddDomain enforces one host at a time through checkCustomDomainQuota. Without
// it the declarative paths (service create, Blueprint sync) gated only on the
// per-service cap in ensureHostsClaimable, so a tenant could mint far more
// globally-unique pending hostname reservations than the workspace bound allows:
// cross-tenant hostname squatting (each pending claim reserves the host against
// every other workspace for 48h) plus control-plane row growth past the quota
// (round-21 finding 2). The workspace count already includes any claims this App
// currently holds, and ReplaceDomainClaims swaps that set wholesale, so the net
// new contribution is the declared count minus what this App already holds — a
// re-apply that adds no hosts is never rejected for double-counting. Like
// checkCustomDomainQuota this is a read-then-write abuse bound, not a
// transaction, and it is skipped storeless/unlabeled where no aggregate exists.
func (s *Service) checkWorkspaceDomainQuotaForApp(ctx context.Context, app *appv1alpha1.App) error {
	if s.MaxCustomDomainsPerWorkspace <= 0 {
		return nil
	}
	workspace := app.Labels[core.LabelTenant]
	counter, ok := s.Store.(workspaceDomainCounter)
	if !ok || workspace == "" {
		return nil // storeless or unlabeled: no workspace aggregate to count
	}
	count, err := counter.CountWorkspaceDomainClaims(ctx, workspace)
	if err != nil {
		return fmt.Errorf("count workspace domain claims: %w", err)
	}
	existingForApp, err := s.heldDomainClaims(ctx, app)
	if err != nil {
		return err
	}
	if projected := count - existingForApp + claimedHostCount(app); projected > s.MaxCustomDomainsPerWorkspace {
		return errCustomDomainLimit("this workspace", projected, s.MaxCustomDomainsPerWorkspace)
	}
	return nil
}

// heldDomainClaims counts the domain claims app's store row holds, which a
// write replacing its hosts gives back: none for an App the store does not
// manage, or none at all.
func (s *Service) heldDomainClaims(ctx context.Context, app *appv1alpha1.App) (int, error) {
	claims, appID, managed := s.managedDomainClaims(app)
	if !managed {
		return 0, nil
	}
	rows, err := claims.ListDomainClaims(ctx, appID)
	if err != nil {
		return 0, fmt.Errorf("list domain claims: %w", err)
	}
	return len(rows), nil
}

// claimedHostCount counts the App's declared custom hosts — spec.host plus the
// non-empty spec.hosts entries — for the per-service cardinality cap.
func claimedHostCount(app *appv1alpha1.App) int {
	n := len(app.Spec.Hosts)
	if app.Spec.Host != "" {
		n++
	}
	return n
}

// hostClaimedElsewhere reports whether host is already registered (as spec.host
// or in spec.hosts[]) — or is the www<->apex sibling (wwwSibling, t002) of a host
// already registered — on a *different* App anywhere on the platform. The
// sibling check is what closes w7/m6's documented blind spot (w6/m23 t004):
// registering `www.foo.com` on app A now also reserves `foo.com` against app B,
// and vice versa, matching the cross-App, cross-tenant collision Render blocks
// with "this domain already exists on another site." host must already be
// canonical and non-empty (canonicalHostname at the write boundaries). The
// owning App's name is deliberately not returned: a caller must not learn
// another tenant's service name from the rejection.
func (s *Service) hostClaimedElsewhere(ctx context.Context, owner *appv1alpha1.App, host string) (bool, error) {
	claims, err := s.hostClaimIndex(ctx)
	if err != nil {
		return false, err
	}
	return claims.claimedElsewhere(owner, s.claimWorkspace(owner), host), nil
}

// hostCoveredElsewhere is hostClaims.coveredElsewhere over the platform's
// stored hosts.
func (s *Service) hostCoveredElsewhere(ctx context.Context, owner *appv1alpha1.App, host string) (bool, error) {
	claims, err := s.hostClaimIndex(ctx)
	if err != nil {
		return false, err
	}
	return claims.coveredElsewhere(owner, s.claimWorkspace(owner), host), nil
}

// claimWorkspace is the workspace owner's hosts are claimed for: its tenant,
// or for an App with none (storeless, hand-applied), the namespace it is or
// will be written to.
func (s *Service) claimWorkspace(owner *appv1alpha1.App) string {
	return claimWorkspaceOf(owner.Labels, cmp.Or(owner.Namespace, s.Namespace))
}

// claimWorkspaceOf keys a workspace by its tenant id. A namespace alone does
// not identify one: workspaces not yet moved to their own namespace share one
// (ADR043 D8).
func claimWorkspaceOf(labels map[string]string, namespace string) string {
	if tenantID := labels[core.LabelTenant]; tenantID != "" {
		return "tenant:" + tenantID
	}
	return "namespace:" + namespace
}

// hostClaimIndex is the platform's host claims, indexed once per request
// that arms the memo (w5/094): their sweep is the one cost that grows with the
// platform rather than with the request. A create checks its hosts in its plan
// and again as it writes (w5/m116), as a patch does a maintenance URI in both
// its passes (w9/m166). A Blueprint apply indexes once for all its services
// and records each write's claims as it goes (withHostClaimScope, w5/142).
func (s *Service) hostClaimIndex(ctx context.Context) (hostClaims, error) {
	if scope, ok := ctx.Value(hostClaimScopeKey{}).(*hostClaimScope); ok {
		if scope.claims == nil {
			claims, err := s.listHostClaims(ctx)
			if err != nil {
				return nil, err
			}
			scope.claims = claims
		}
		return scope.claims, nil
	}
	return core.Memoized(ctx, "apps:host-claims", func() (hostClaims, error) {
		return s.listHostClaims(ctx)
	})
}

// listHostClaims sweeps the platform's Apps into an index of their hosts. A
// host is unique across the whole platform, and Apps are spread across
// per-tenant namespaces (ADR043), so the sweep is cluster-wide.
func (s *Service) listHostClaims(ctx context.Context) (hostClaims, error) {
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list); err != nil {
		return nil, err
	}
	return indexHostClaims(list.Items), nil
}

// hostClaimScope holds the one host-claim index a Blueprint apply shares
// across its services, built on first need.
type hostClaimScope struct{ claims hostClaims }

type hostClaimScopeKey struct{}

// withHostClaimScope shares one index of the platform's host claims across a
// Blueprint apply: its preflight and each service it writes. The apply's
// writes, which run one at a time, keep it current (recordHostClaims). Only
// the index is shared; every other request-memoized answer stays per service
// (w5/142).
func withHostClaimScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, hostClaimScopeKey{}, &hostClaimScope{})
}

// recordHostClaims updates the apply's shared host-claim index, if one was
// built, with app as a write left it: the checks after the write see the hosts
// app claims now and no longer the ones it dropped. A service's stored
// maintenance page, which its manifest need not restate, can name a host an
// earlier service in the same apply gives up.
func recordHostClaims(ctx context.Context, app *appv1alpha1.App) {
	if scope, ok := ctx.Value(hostClaimScopeKey{}).(*hostClaimScope); ok && scope.claims != nil {
		scope.claims.replace(app)
	}
}

// hostClaims maps each host an App stores, normalized, to that App's
// identity (appClaimIdentity) and workspace, or to
// contestedClaim when several Apps store it. A request's memo shares it
// read-only; an apply's host-claim scope also updates it as the apply writes.
type hostClaims map[string]hostClaim

// hostClaim is who stores a host: an App's identity and its workspace
// (claimWorkspaceOf).
type hostClaim struct{ claimant, workspace string }

// contestedClaim marks a host more than one App stores. It is never an App's
// identity, so it is never an owner's.
const contestedClaim = "\x00"

// indexHostClaims indexes items' stored hosts. They are normalized
// defensively, so a legacy value stored with stray case, dot or whitespace
// still collides.
func indexHostClaims(items []appv1alpha1.App) hostClaims {
	size := 0
	for i := range items {
		size += claimedHostCount(&items[i])
	}
	claims := make(hostClaims, size)
	for i := range items {
		claims.add(&items[i])
	}
	return claims
}

// add records the hosts app stores.
func (c hostClaims) add(app *appv1alpha1.App) {
	if claimedHostCount(app) == 0 {
		return
	}
	claim := hostClaim{appClaimIdentity(app), claimWorkspaceOf(app.Labels, app.Namespace)}
	c.addHost(app.Spec.Host, claim)
	for _, host := range app.Spec.Hosts {
		c.addHost(host, claim)
	}
}

func (c hostClaims) addHost(host string, claim hostClaim) {
	if host = normalizeHostname(host); host == "" {
		return
	}
	if prior, ok := c[host]; ok && prior.claimant != claim.claimant {
		claim = hostClaim{claimant: contestedClaim}
	}
	c[host] = claim
}

// replace drops the hosts app stored and records the ones it stores now. A
// contested host stays contested.
func (c hostClaims) replace(app *appv1alpha1.App) {
	claimant := appClaimIdentity(app)
	for host, holder := range c {
		if holder.claimant == claimant {
			delete(c, host)
		}
	}
	c.add(app)
}

// claimedElsewhere reports whether an App other than owner stores host or its
// www<->apex sibling, or another workspace's claim overlaps it through a
// wildcard (coveredElsewhere). wwwSibling is its own inverse for any pair an
// App can claim, so looking up the queried host's sibling finds an App storing
// a host whose sibling is the query.
func (c hostClaims) claimedElsewhere(owner *appv1alpha1.App, workspace, host string) bool {
	ownerID := appClaimIdentity(owner)
	storedElsewhere := func(h string) bool {
		claim, ok := c[h]
		return ok && (ownerID == "" || claim.claimant != ownerID)
	}
	if storedElsewhere(host) {
		return true
	}
	if sibling := wwwSibling(host); sibling != "" && storedElsewhere(sibling) {
		return true
	}
	return c.coveredElsewhere(owner, workspace, host)
}

// coveredElsewhere reports whether another workspace's claim and host would
// share names (w4/m326). A wildcard record in DNS answers for every name below
// its base, at any depth, so "*.example.com" overlaps "api.example.com" and
// "login.eu.example.com" alike, though bex routes it only one label down.
// Across workspaces that is a hijack either way. Another workspace's wildcard
// would capture a concrete host routed to this one, and a name under this
// workspace's wildcard already resolves to the edge, so it could verify for
// anyone. Within owner's workspace a concrete host beside its own wildcard is
// how a name is routed to another of its services, and is allowed.
func (c hostClaims) coveredElsewhere(owner *appv1alpha1.App, workspace, host string) bool {
	ownerID := appClaimIdentity(owner)
	foreign := func(claim hostClaim) bool {
		return claim.claimant != ownerID && (claim.claimant == contestedClaim || claim.workspace != workspace)
	}
	name := host
	if base, ok := wildcardBase(host); ok {
		for h, claim := range c {
			if h != host && strings.HasSuffix(h, "."+base) && foreign(claim) {
				return true
			}
		}
		name = base
	}
	// Every wildcard above name, up to the top-level domain.
	for _, parent, ok := strings.Cut(name, "."); ok && strings.Contains(parent, "."); _, parent, ok = strings.Cut(parent, ".") {
		if claim, held := c[appv1alpha1.WildcardHostPrefix+parent]; held && foreign(claim) {
			return true
		}
	}
	return false
}

// appClaimIdentity returns an immutable identity whenever one exists. Public
// srv- ids are stable across projection/recreation; UID is the fallback for
// hand-applied CRs. Namespace/name is used only before Kubernetes assigns a UID
// and remains collision-free for canonical per-workspace object names.
func appClaimIdentity(app *appv1alpha1.App) string {
	if app == nil {
		return ""
	}
	if id := app.Labels[core.LabelAppID]; id != "" {
		return "id:" + id
	}
	if app.UID != "" {
		return "uid:" + string(app.UID)
	}
	if app.Namespace != "" && app.Name != "" {
		return "name:" + app.Namespace + "/" + app.Name
	}
	return ""
}

// ensureHostsClaimable runs the same platform-reserved + cross-App collision
// gate AddDomain enforces (reservedHost + hostClaimedElsewhere) over a NEW App's
// create-time host set, so the create/blueprint/deploy-manifest paths — which all
// funnel through writeNewApp — cannot bind spec.host/spec.hosts to a reserved
// platform name (api/dashboard/`*.<base>`) or one another tenant already owns and
// have the operator mint an Ingress that hijacks it (w7/m57). Before this, the
// guard lived ONLY in AddDomain, so a create could claim any host unchecked.
// app is the new App; the claim check skips the App's own claims (by
// appClaimIdentity), so a blueprint re-apply that re-states its hosts is not
// self-rejected, and
// reservedHost exempts only the App's own immutable `<slug>.<base>` platform
// host (via s.ownPlatformHost) — not `<app.Name>.<base>`, which a tenant could
// otherwise set to a victim's slug and hijack at create time too (codex F5).
func (s *Service) ensureHostsClaimable(ctx context.Context, app *appv1alpha1.App) error {
	return s.checkHostsClaimable(ctx, app, false, false)
}

// previewHostsClaimable is ensureHostsClaimable for a create that has not
// written yet (w8/045): the same caps, reserved-host and cross-service
// collision checks, all read-only, run by the create's plan for the real create
// and its dry-run alike (w5/m116). Two inputs the create only learns by
// writing are approximated:
//   - The own `<slug>.<base>` exemption: store.CreateApp mints the slug as the
//     service name unless any service holds or ever held it, when it adds a
//     random suffix. So the plan exempts `<slug>.<base>` for slug, the name;
//     when the name is taken the write-time check still refuses the host.
//   - The synchronous traffic-DNS proof (the storeless fallback): it resolves
//     against the platform host of the slug the create will mint, which the
//     plan only approximates, so the plan does not check it, though a
//     storeless real create still does as it writes. With the store on no
//     create runs it — managed claims start unverified and verify later.
func (s *Service) previewHostsClaimable(ctx context.Context, app *appv1alpha1.App, slug string) error {
	probe := app.DeepCopy()
	probe.Spec.Subdomain = slug
	return s.checkHostsClaimable(ctx, probe, true, true)
}

// checkHostsClaimable is the shared gate. existing marks a preview of an App
// that already exists (a Blueprint re-sync): its immutable slug is known, so
// its own `<slug>.<base>` stays exempt as it would on the real apply.
func (s *Service) checkHostsClaimable(ctx context.Context, app *appv1alpha1.App, preview, existing bool) error {
	ownHost := s.ownPlatformHost(app)
	_, _, managedClaims := s.managedDomainClaims(app)
	if preview {
		if s.Store != nil && app.Labels[core.LabelTenant] != "" && !existing {
			ownHost = ""
		}
		managedClaims = true // skip the storeless traffic proof (see previewHostsClaimable)
	}
	probe := app
	if len(app.Spec.HostRedirects) > 0 {
		probe = app.DeepCopy()
		s.pruneUnpairableSiblings(&probe.Spec, ownHost)
	}
	// Round-18: the per-service cardinality cap AddDomain enforces, applied to a
	// create/blueprint-declared host set BEFORE any claim or CR write (a 400 like
	// the round-12 #3 routes/headers surface validators; the CRD schema's
	// MaxItems on spec.hosts/spec.hostRedirects is the admission backstop).
	if s.MaxCustomDomainsPerService > 0 && claimedHostCount(probe) > s.MaxCustomDomainsPerService {
		return fmt.Errorf("%w: a service may declare at most %d custom domains", core.ErrBadRequest, s.MaxCustomDomainsPerService)
	}
	// Per-workspace cap over the whole declared host set — the aggregate AddDomain
	// enforces per host but the declarative paths bypassed (round-21 finding 2).
	if err := s.checkWorkspaceDomainQuotaForApp(ctx, probe); err != nil {
		return err
	}
	// One cluster-wide index serves every host in the set, built on first need
	// so a hostless create still Lists nothing and a reserved first host still
	// fails before any List.
	var claims hostClaims
	for _, h := range append([]string{probe.Spec.Host}, probe.Spec.Hosts...) {
		if h == "" {
			continue
		}
		if s.reservedHostFor(probe, ownHost, h) {
			return errReservedHostname(h)
		}
		if err := s.wildcardsAvailable(h); err != nil {
			return err
		}
		if claims == nil {
			var err error
			if claims, err = s.hostClaimIndex(ctx); err != nil {
				return err
			}
		}
		if claims.claimedElsewhere(probe, s.claimWorkspace(probe), h) {
			// Names the caller's own host so a Blueprint refusal can be located
			// at its domains entry (w8/055) — never the site that holds it.
			return fmt.Errorf("%w: %q", errDomainInUse(), h)
		}
		if !managedClaims {
			if err := s.requireDomainTraffic(ctx, probe, h); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddDomain appends hostname (canonicalized by canonicalHostname — trimmed,
// terminal dot dropped, lowercased, DNS-1123 validated — so casing or a
// trailing dot can't split one logical host into two spec.hosts[] entries) to
// App.spec.hosts[] if not already
// present, then auto-pairs its www<->apex sibling (wwwSibling, t002) the way
// Render's capture documents (docs/render-artifacts/custom-domain-pairing.md,
// w6/m23 t001): adding `foo.com` also adds `www.foo.com`, and vice versa — one
// hop only, so the sibling add never re-pairs. Pairing is attempted only when
// the primary host was newly added (addOne's `added` result), so re-adding a
// directly served host never resurrects a sibling the tenant deliberately
// deleted. Re-adding an auto-created sibling explicitly clears its redirect and
// makes both halves directly served without creating a duplicate. Rejects a
// hostname that is platform-reserved
// (core.ErrBadRequest) or already registered — directly or via its sibling —
// on another App (core.ErrConflict, Render's "already in use"). The sibling add
// is best-effort: a reserved or (defensively, given the symmetric guard in
// hostClaimedElsewhere) elsewhere-claimed sibling is skipped silently rather
// than failing the caller's own successful add.
func (s *Service) AddDomain(ctx context.Context, appName, hostname string) (DomainView, error) {
	view, _, err := s.addDomainPair(ctx, appName, hostname)
	return view, err
}

// addDomainPair is AddDomain plus the auto-paired sibling's view when this
// call created it (nil otherwise) — REST's 201 array renders both without a
// second authorized read.
// authorizeAddDomain is the add's authorization head, mirroring addOne's
// opening steps and audit naming: REST's add-domain adapter runs it before
// judging the body's name presence, so an unauthorized caller reads the
// authz refusal, never that 400. addOne re-runs it on the verb path, so the
// head changes nothing for an authorized caller.
func (s *Service) authorizeAddDomain(ctx context.Context, appName string) error {
	ctx = core.WithAuditVerb(core.WithRequestMemo(ctx), core.AuditVerbAddDomain)
	_, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbAddDomain, core.RelCanCreate, appName)
	return err
}

func (s *Service) addDomainPair(ctx context.Context, appName, hostname string) (DomainView, *DomainView, error) {
	// One index of the platform's host claims serves both adds: the sibling
	// add's check can only differ by this App's own claims, which are exempt.
	// REST's add reaches this from a route closure, so the add names its verb
	// (w21/093); AddDomain's own stack names the same one.
	ctx = core.WithAuditVerb(core.WithRequestMemo(ctx), core.AuditVerbAddDomain)
	// The raw input goes straight to addOne, which authorizes FIRST (the
	// authz-before-validation verb contract) and then canonicalizes; the
	// canonical value comes back as view.Name for the sibling pairing below.
	view, added, err := s.addOne(ctx, appName, hostname, "")
	if err != nil || !added {
		return view, nil, err
	}
	if sib := wwwSibling(view.Name); sib != "" {
		if sibling, siblingAdded, siblingErr := s.addOne(ctx, appName, sib, view.Name); siblingErr == nil && siblingAdded {
			return view, &sibling, nil
		}
	}
	return view, nil, nil
}

// addOne adds a single host, with no sibling pairing of its own — AddDomain
// calls it once for the primary host and, on a fresh add, once more for the
// sibling. A non-empty redirectForName marks the generated partner and only
// applies when this call creates the host. added reports whether this call
// actually wrote a new host (false
// for the idempotent already-present path), so AddDomain knows whether pairing
// applies. Authorization runs BEFORE hostname canonicalization/validation — a
// denied caller must get ErrForbidden, never input-validation feedback. For
// store-managed Apps the row is written first (same rationale as Suspend).
func (s *Service) addOne(ctx context.Context, appName, hostname, redirectForName string) (view DomainView, added bool, err error) {
	// Deferred audit (w4/m122): a denied caller still records a denial, but an
	// ALLOWED add records nothing here — the events feed projects allowed audit
	// rows into past-tense facts, so emitting at authorize time reported a
	// refused add (a reserved platform hostname, a domain claimed elsewhere, a
	// quota refusal) as `custom_domain_added` for a host that was never
	// attached. Observed live: one refused add plus one accepted add produced
	// two identical rows at the same second.
	app, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, appName)
	if err != nil {
		return DomainView{}, false, err
	}
	// Validation first: a domain on a type that is never served, a malformed
	// or unissuable hostname, or the service's own platform host is a 400 on
	// its own merits, never masked by the billing refusal a valid add meets
	// below, as Scale's count validation does (#487).
	// The create path and the Blueprint path both refuse a domain on a type that
	// is never served at a public host; this verb did not, so the same unusable
	// claim could be added a second after the service existed (w6/m46 t002).
	if !app.Spec.PubliclyRoutable() {
		return DomainView{}, false, errNoPublicIngress(effectiveType(app.Spec.Type))
	}
	hostname, err = claimableHostname(hostname)
	if err != nil {
		return DomainView{}, false, err
	}
	if err := s.wildcardsAvailable(hostname); err != nil {
		return DomainView{}, false, err
	}
	// The service's own <slug>.<base> already serves it. As a custom domain it
	// could never verify, and its DNS row would ask for a CNAME to itself in a
	// zone the customer doesn't control (w4/558). A create or Blueprint that
	// re-states it in hosts keeps its exemption (ensureHostsClaimable).
	own := s.ownPlatformHost(app)
	if own != "" && hostname == own {
		return DomainView{}, false, errOwnPlatformHost(hostname)
	}
	// A custom domain is a metered create, refused under billing enforcement
	// like every other (ADR040, w33/m919). Delete stays open: it removes a
	// charge.
	if err := s.RequireBillingMutation(ctx, app.Labels[core.LabelTenant]); err != nil {
		return DomainView{}, false, err
	}
	// `added` is already this function's "did this call write a new host" —
	// false for every refusal AND for the idempotent already-present path, which
	// is the no-op case an error-vs-success flag alone would have missed. Riding
	// the named return means no success path can be added later that forgets to
	// record, or records without adding.
	defer func() {
		if err == nil && added {
			s.RecordDomainEffect(ctx, app, core.AuditVerbAddDomain, hostname)
		}
	}()
	redirectForName = normalizeHostname(redirectForName)
	if claims, appID, managed := s.managedDomainClaims(app); managed {
		existing, getErr := claims.GetDomainClaim(ctx, appID, hostname)
		newClaim := errors.Is(getErr, store.ErrNotFound)
		if getErr != nil && !newClaim {
			return DomainView{}, false, getErr
		}
		if !newClaim && (redirectForName != "" || existing.RedirectForName == redirectForName) {
			return s.domainClaimView(ctx, app, existing, s.platformHost(app)), false, nil
		}
		if newClaim {
			rows, err := claims.ListDomainClaims(ctx, appID)
			if err != nil {
				return DomainView{}, false, err
			}
			if err := s.refuseNewHostClaim(ctx, app, hostname, own, redirectForName != "", len(rows), false); err != nil {
				return DomainView{}, false, err
			}
		}
		if err := s.requireCustomDomainPayment(ctx, app, redirectForName); err != nil {
			return DomainView{}, false, err
		}
		claim, created, err := claims.AddDomainClaim(ctx, appID, hostname, redirectForName, wwwSibling(hostname))
		if errors.Is(err, store.ErrConflict) {
			return DomainView{}, false, s.domainInUse(ctx, app, hostname)
		}
		if err != nil {
			return DomainView{}, false, fmt.Errorf("create domain claim: %w", err)
		}
		if created && redirectForName == "" {
			s.ObserveProductActivity(ctx, core.ProductActivity{WorkspaceID: app.Labels[core.LabelTenant], ResourceID: claim.ID, ParentID: appID, ResourceType: "domain", EventType: "domain_added", At: claim.CreatedAt})
		}
		if claim.ClaimState == "verified" {
			rows, listErr := claims.ListDomainClaims(ctx, appID)
			if listErr != nil {
				return DomainView{}, false, listErr
			}
			if projectErr := s.projectDomainClaims(ctx, app, rows); projectErr != nil {
				return DomainView{}, false, projectErr
			}
		}
		return s.domainClaimView(ctx, app, claim, s.platformHost(app)), created, nil
	}
	present := app.Spec.Host == hostname || slices.Contains(app.Spec.Hosts, hostname)
	if present && (redirectForName != "" || app.Spec.HostRedirects[hostname] == redirectForName) {
		return s.domainView(ctx, app, hostname, s.platformHost(app)), false, nil
	}
	// Claim checks apply only to a host this App doesn't already serve; a host
	// it does serve is only having its redirect rewritten.
	if !present {
		if err := s.refuseNewHostClaim(ctx, app, hostname, own, redirectForName != "", claimedHostCount(app), true); err != nil {
			return DomainView{}, false, err
		}
	}
	if err := s.requireCustomDomainPayment(ctx, app, redirectForName); err != nil {
		return DomainView{}, false, err
	}
	if s.Store != nil {
		if id := managedAppID(app); id != "" {
			if err := s.Store.AddDomain(ctx, id, hostname, redirectForName); err != nil {
				if !present && errors.Is(err, store.ErrConflict) { // lost a race to another App's add
					return DomainView{}, false, s.domainInUse(ctx, app, hostname)
				}
				return DomainView{}, false, fmt.Errorf("update source of truth: %w", err)
			}
		}
	}
	base := client.MergeFrom(app.DeepCopy())
	if !present {
		app.Spec.Hosts = append(app.Spec.Hosts, hostname)
	}
	setHostRedirect(app, hostname, redirectForName)
	resourcemeta.Touch(app, s.Now())
	if err := s.Client.Patch(ctx, app, base); err != nil {
		return DomainView{}, false, err
	}
	return s.domainView(ctx, app, hostname, s.platformHost(app)), !present, nil
}

// refuseNewHostClaim runs the checks a host new to this App must pass: the
// workspace quota, the reserved and own platform hosts, another App's claim,
// and — on the CR path, which routes traffic before the operator serves it —
// the DNS traffic that proves the host points here. The order decides which
// error a caller sees when several apply.
func (s *Service) refuseNewHostClaim(ctx context.Context, app *appv1alpha1.App, hostname, own string, sibling bool, count int, requireTraffic bool) error {
	if err := s.checkCustomDomainQuota(ctx, app, count); err != nil {
		return err
	}
	if reserved := s.reservedHost(own, hostname); reserved && (sibling || !s.opsZoneHost(app, hostname)) {
		return errReservedHostname(hostname)
	}
	if claimed, err := s.hostClaimedElsewhere(ctx, app, hostname); err != nil {
		return err
	} else if claimed {
		return s.domainInUse(ctx, app, hostname)
	}
	if requireTraffic {
		return s.requireDomainTraffic(ctx, app, hostname)
	}
	return nil
}

// setHostRedirect updates one source->canonical mapping and keeps the empty
// representation nil. Returning to nil avoids leaving an empty object in the
// CR after an auto-paired sibling is explicitly claimed or deleted.
func setHostRedirect(app *appv1alpha1.App, host, target string) {
	if target == "" {
		delete(app.Spec.HostRedirects, host)
		if len(app.Spec.HostRedirects) == 0 {
			app.Spec.HostRedirects = nil
		}
		return
	}
	if app.Spec.HostRedirects == nil {
		app.Spec.HostRedirects = map[string]string{}
	}
	app.Spec.HostRedirects[host] = target
}

// DeleteDomain removes hostname from App.spec.hosts[]. If hostname is the
// canonical target of an auto-generated www<->apex redirect, the redirecting
// sibling is removed with it. Deleting the generated redirecting sibling alone
// preserves the canonical host unchanged. Explicitly re-adding the generated
// sibling clears its redirect, making the two rows independent, so neither is
// then cascaded. The rule is claim-state agnostic. A host the service does not
// have is core.NotFound, as GET answers and Render's spec declares (w4/574).
// For store-managed Apps the authoritative rows are deleted first (same
// row-first rationale as the other intent verbs).
func (s *Service) DeleteDomain(ctx context.Context, appName, hostname string) (err error) {
	// Deferred audit (w4/m122), same rule as its two siblings: a delete that
	// removed nothing — an unknown host — must leave no `custom_domain_removed`
	// row behind.
	app, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, appName)
	if err != nil {
		return err
	}
	return s.withServingDomainLock(ctx, app, func(ctx context.Context, fresh *appv1alpha1.App) error {
		return s.deleteDomain(ctx, fresh, hostname)
	})
}

var _ servingDomainLocker = (*store.PGStore)(nil)

// servingDomainLocker is the optional store capability withServingDomainLock
// serializes on across replicas; *store.PGStore provides it.
type servingDomainLocker interface {
	WithServingDomainLock(ctx context.Context, appID string, fn func(context.Context) error) error
}

// Domain removal, policy changes, and Blueprint replacement all consume the
// same custom-domain set. Read fresh intent while holding the per-service lock
// so two replicas cannot independently remove the last custom domain.
func (s *Service) withServingDomainLock(ctx context.Context, app *appv1alpha1.App, fn func(context.Context, *appv1alpha1.App) error) error {
	locker, ok := s.Store.(servingDomainLocker)
	id := managedAppID(app)
	if !ok || id == "" {
		return fn(ctx, app)
	}
	return locker.WithServingDomainLock(ctx, id, func(ctx context.Context) error {
		var fresh appv1alpha1.App
		if err := s.Client.Get(ctx, client.ObjectKeyFromObject(app), &fresh); err != nil {
			if apierrors.IsNotFound(err) {
				return core.NotFound("service")
			}
			return err
		}
		if managedAppID(&fresh) != id || !fresh.DeletionTimestamp.IsZero() {
			return core.NotFound("service")
		}
		return fn(ctx, &fresh)
	})
}

func (s *Service) deleteDomain(ctx context.Context, app *appv1alpha1.App, hostname string) (err error) {
	// removedHosts are the hosts that actually went away, one row each: an add
	// can attach a `www.` sibling with its own row, and deleting the primary
	// takes the sibling with it, so the feed names both (w4/m337).
	var removedHosts []string
	defer func() {
		if err == nil {
			for _, h := range removedHosts {
				s.RecordDomainEffect(ctx, app, core.AuditVerbDeleteDomain, h)
			}
		}
	}()
	if hostname, err = s.domainHost(ctx, app, hostname); err != nil {
		return err
	}
	hostname, err = canonicalHostname(hostname)
	if err != nil {
		return err
	}
	if claims, appID, managed := s.managedDomainClaims(app); managed {
		// Asked before the remove, because RemoveDomain is idempotent and
		// reports only an error — there is no other way to tell a real removal
		// from a delete of something that was never there. A host still in the
		// spec (or its primary) without its claim is removed too, so the
		// projection drops it.
		_, getErr := claims.GetDomainClaim(ctx, appID, hostname)
		switch {
		case getErr == nil, errors.Is(getErr, store.ErrNotFound) && (slices.Contains(app.Spec.Hosts, hostname) || app.Spec.Host == hostname):
		case errors.Is(getErr, store.ErrNotFound):
			return core.NotFound("custom domain")
		default:
			return getErr
		}
		// RemoveDomain takes the claims redirecting to the host with it.
		before, err := claims.ListDomainClaims(ctx, appID)
		if err != nil {
			return err
		}
		goes := []string{hostname}
		for _, c := range before {
			if c.RedirectForName == hostname && c.Host != hostname {
				goes = append(goes, c.Host)
			}
		}
		remains := slices.ContainsFunc(before, func(domain store.Domain) bool {
			return !slices.Contains(goes, domain.Host)
		})
		if err := checkDomainRemoval(app, remains); err != nil {
			return err
		}
		if err := s.Store.RemoveDomain(ctx, appID, hostname); err != nil {
			return fmt.Errorf("delete domain claim: %w", err)
		}
		rows, err := claims.ListDomainClaims(ctx, appID)
		if err != nil {
			return err
		}
		removedHosts = goes
		if err := s.projectDomainClaims(ctx, app, rows); err != nil {
			return err
		}
		if s.Kick != nil {
			s.Kick()
		}
		return nil
	}
	removed := map[string]struct{}{hostname: {}}
	for source, target := range app.Spec.HostRedirects {
		if target == hostname {
			removed[source] = struct{}{}
		}
	}
	var updated []string
	for _, h := range app.Spec.Hosts {
		if _, ok := removed[h]; !ok {
			updated = append(updated, h)
		}
	}
	_, removesPrimary := removed[app.Spec.Host]
	if !removesPrimary && len(updated) == len(app.Spec.Hosts) {
		return core.NotFound("custom domain") // not present, and no event
	}
	for _, h := range app.Spec.Hosts {
		if _, ok := removed[h]; ok {
			removedHosts = append(removedHosts, h)
		}
	}
	base := client.MergeFrom(app.DeepCopy())
	app.Spec.Hosts = updated
	if removesPrimary {
		removedHosts = append(removedHosts, app.Spec.Host)
		app.Spec.Host = ""
	}
	for host := range removed {
		setHostRedirect(app, host, "")
	}
	if err := checkDomainRemoval(app, s.specHasCustomDomain(app)); err != nil {
		return err
	}
	if s.Store != nil {
		if id := managedAppID(app); id != "" {
			if err := s.Store.RemoveDomain(ctx, id, hostname); err != nil {
				return fmt.Errorf("update source of truth: %w", err)
			}
		}
	}
	resourcemeta.Touch(app, s.Now())
	return s.Client.Patch(ctx, app, base)
}

// checkDomainRemoval refuses a removal after which no custom domain, verified
// or not, remains while the platform subdomain is off: Render's rule never lets
// a service reach that state (specHasCustomDomain). From w36/m891, rebased on
// Render's rule by w4/m965.
func checkDomainRemoval(app *appv1alpha1.App, remains bool) error {
	if app.Spec.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled && !remains {
		return fmt.Errorf("%w: enable the platform subdomain before removing the service's last custom domain", core.ErrBadRequest)
	}
	return nil
}

// --- Render wire types ---

// renderCustomDomain mirrors components.schemas.customDomain from Render's
// public OpenAPI spec (fields bex has real equivalents for). redirectForName is
// Render's spelling for an auto-paired sibling's canonical target.
type renderCustomDomain struct {
	ID                 string `json:"id"`   // hostname used as opaque id (Render ids are opaque)
	Name               string `json:"name"` // the FQDN
	DomainType         string `json:"domainType"`
	PublicSuffix       string `json:"publicSuffix"`       // Render-required: the host's public suffix ("com", "co.uk")
	VerificationStatus string `json:"verificationStatus"` // Render: traffic-DNS "unverified" | "verified"
	// VerificationReason is a bex extension (no Render equivalent): explains
	// why traffic-DNS verification rejected a domain with conflicting AAAA or
	// extra A records (w22/m831). omitempty keeps verified and ordinary
	// unpointed domains byte-identical to Render's schema.
	VerificationReason string `json:"verificationReason,omitempty"`
	CreatedAt          string `json:"createdAt"`
	// CertificateStatus is a bex extension (Render folds certificate progress
	// into its dashboard, not this schema): "pending" until the TLS cert is
	// issued, then "verified", and "pending" again if it expires unrenewed.
	CertificateStatus string `json:"certificateStatus"`
	ServerStatus      string `json:"serverStatus"`    // bex extension, as CertificateStatus
	RedirectForName   string `json:"redirectForName"` // Render-required key; "" when served directly
	// CertificateReason is a bex extension (no Render equivalent): cert-manager's
	// own explanation of why TLS issuance has not completed. omitempty keeps an
	// issued domain's response byte-identical to the pre-w3/m85 shape.
	CertificateReason string `json:"certificateReason,omitempty"`
	// DNSRecord is a bex extension (no Render REST equivalent — Render surfaces the
	// record in the dashboard, not the API): the record the tenant must create to
	// point this domain at the service. A safe superset, w5/m10.
	DNSRecord renderDNSRecord `json:"dnsRecord"`
	// ChallengeRecord is a wildcard domain's `_acme-challenge` CNAME (w4/m326),
	// a bex extension like DNSRecord; absent for a concrete host.
	ChallengeRecord *renderDNSRecord `json:"challengeRecord,omitempty"`
	// EdgeAddresses is an apex domain's A-record fallback for a registrar
	// without ALIAS, ANAME or CNAME flattening: the one committed edge address
	// (w4/740), a bex extension like DNSRecord where Render prints
	// `216.24.57.1` in its dashboard and docs. Absent for a subdomain.
	EdgeAddresses []string `json:"edgeAddresses,omitempty"`
	// Server is Render's owning-service object {id, name} (w4/389).
	Server renderServer `json:"server"`
}

// renderServer is Render's customDomain.server: the owning service.
type renderServer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// renderDNSRecord is the wire shape of a DNSRecordView (the DNS record to create).
type renderDNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// customDomainWithCursor is the list-item envelope (matches Render's list shape).
type customDomainWithCursor struct {
	CustomDomain renderCustomDomain `json:"customDomain"`
	Cursor       string             `json:"cursor"`
}

func domainPublicSuffix(name string) string {
	suffix, _ := publicsuffix.PublicSuffix(name)
	return suffix
}

func toRenderCustomDomain(d DomainView) renderCustomDomain {
	return renderCustomDomain{
		ID:                 d.ID,
		Name:               d.Name,
		DomainType:         d.DomainType,
		PublicSuffix:       cmp.Or(d.PublicSuffix, domainPublicSuffix(d.Name)),
		VerificationStatus: d.VerificationStatus,
		VerificationReason: d.VerificationReason,
		CreatedAt:          d.CreatedAt,
		CertificateStatus:  d.CertificateStatus,
		ServerStatus:       d.ServerStatus,
		RedirectForName:    d.RedirectForName,
		CertificateReason:  d.CertificateReason,
		DNSRecord:          renderDNSRecord(d.DNSRecord),
		ChallengeRecord:    (*renderDNSRecord)(d.ChallengeRecord),
		EdgeAddresses:      d.EdgeAddresses,
		Server:             renderServer{ID: d.ServiceID, Name: d.ServiceName},
	}
}

func toCustomDomainList(domains []DomainView) []customDomainWithCursor {
	out := make([]customDomainWithCursor, 0, len(domains))
	for _, d := range domains {
		out = append(out, customDomainWithCursor{CustomDomain: toRenderCustomDomain(d), Cursor: d.Name})
	}
	return out
}
