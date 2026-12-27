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
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// fakeDomainResolver scripts the lookups the traffic predicate runs. cnames
// holds one record a name, so a longer chain is one entry a hop. A "*.<base>"
// key answers for every name under base that has no entry of its own, as a DNS
// wildcard record does.
type fakeDomainResolver struct {
	cnames map[string]string
	addrs  map[string][]string
	err    error
}

// zoneEntry is m's entry for host, its own or the nearest wildcard's above it.
func zoneEntry[V any](m map[string]V, host string) (V, bool) {
	if v, ok := m[host]; ok {
		return v, true
	}
	for _, parent, ok := strings.Cut(host, "."); ok; _, parent, ok = strings.Cut(parent, ".") {
		if v, ok := m["*."+parent]; ok {
			return v, true
		}
	}
	var zero V
	return zero, false
}

// LookupCNAME answers the end of the chain. Go's resolver may answer the
// first hop instead, which TestTrafficPredicateOverDNS covers.
func (f fakeDomainResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	for range maxCNAMEHops {
		cname, err := f.OwnCNAME(ctx, host)
		if err != nil {
			return "", err
		}
		if cname == "" {
			break
		}
		host = strings.TrimSuffix(cname, ".")
	}
	return host, nil
}

func (f fakeDomainResolver) OwnCNAME(_ context.Context, name string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	cname, _ := zoneEntry(f.cnames, name)
	return cname, nil
}

func (f fakeDomainResolver) LookupHost(_ context.Context, host string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	addrs, _ := zoneEntry(f.addrs, host)
	return addrs, nil
}

func TestTrafficPredicate(t *testing.T) {
	const platform = "web.onbex.co"
	cases := []struct {
		name       string
		host       string
		resolver   fakeDomainResolver
		want       bool
		wantReason string
	}{
		{
			name: "direct CNAME to the platform host bypasses address branch",
			host: "www.example.com",
			resolver: fakeDomainResolver{
				cnames: map[string]string{
					"www.example.com": "web.onbex.co.",
				},
				addrs: map[string][]string{
					"www.example.com": {"49.12.20.236", "2001:db8::1"},
					"web.onbex.co":    {"49.12.20.236"},
				},
			},
			want: true,
		},
		{
			name: "multi-hop chain through the platform host",
			host: "www.example.com",
			resolver: fakeDomainResolver{cnames: map[string]string{
				"www.example.com": "web.onbex.co",
				"web.onbex.co":    "edge.onbex.co",
			}},
			want: true,
		},
		{
			name: "apex flattened to the edge addresses",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: true,
		},
		{
			name: "apex A equal to one edge address among several platform addresses",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236"},
				"web.onbex.co": {"49.12.20.236", "203.0.113.9"},
			}},
			want: true,
		},
		{
			name: "apex A with extra foreign IPv4 rejected",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "198.51.100.9"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want:       false,
			wantReason: verificationReasonConflictingA,
		},
		{
			name: "apex A with leftover AAAA rejected while edge is IPv4-only",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "2001:db8::1"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want:       false,
			wantReason: verificationReasonConflictingAAAA,
		},
		{
			name: "apex A with both foreign A and leftover AAAA rejected",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "198.51.100.9", "2001:db8::1"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want:       false,
			wantReason: verificationReasonConflictingAAndAAAA,
		},
		{
			name: "dual-stack edge accepts matching IPv4 and IPv6",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "2001:0db8::1"},
				"web.onbex.co": {"49.12.20.236", "2001:db8::1"},
			}},
			want: true,
		},
		{
			name: "dual-stack edge rejects foreign AAAA",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "2001:db8::2"},
				"web.onbex.co": {"49.12.20.236", "2001:db8::1"},
			}},
			want:       false,
			wantReason: verificationReasonConflictingExtraAAAA,
		},
		{
			name: "IPv4-mapped IPv6 matching edge verifies via Unmap",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"::ffff:49.12.20.236"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: true,
		},
		{
			name: "IPv4-mapped IPv6 foreign address reports conflicting A, not AAAA",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"49.12.20.236", "::ffff:198.51.100.9"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want:       false,
			wantReason: verificationReasonConflictingA,
		},
		{
			name: "unpointed IPv6-only host returns ordinary empty reason",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"2001:db8::1"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: false,
		},
		{
			name: "unpointed dual-stack host on old provider returns ordinary empty reason",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"198.51.100.9", "2001:db8::1"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: false,
		},
		{
			name: "CNAME to a different service's platform host",
			host: "www.example.com",
			resolver: fakeDomainResolver{cnames: map[string]string{
				"www.example.com": "other.onbex.co",
			}, addrs: map[string][]string{
				"www.example.com": {"198.51.100.7"},
				"web.onbex.co":    {"49.12.20.236"},
			}},
			want: false,
		},
		{
			// Another workspace's wildcard record (*.example.com CNAME
			// other.onbex.co) answers for every name below it, at any depth,
			// with the shared edge addresses (w4/m326).
			name: "a name under another service's wildcard record",
			host: "login.eu.example.com",
			resolver: fakeDomainResolver{cnames: map[string]string{
				"login.eu.example.com": "other.onbex.co",
			}, addrs: map[string][]string{
				"login.eu.example.com": {"49.12.20.236"},
				"web.onbex.co":         {"49.12.20.236"},
			}},
			want: false,
		},
		{
			name: "Cloudflare-proxied record resolves to anycast, not the edge",
			host: "example.com",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"example.com":  {"104.21.62.201", "172.67.138.197"},
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: false,
		},
		{
			name:     "no records at all",
			host:     "www.example.com",
			resolver: fakeDomainResolver{},
			want:     false,
		},
		{
			name:     "resolver error",
			host:     "www.example.com",
			resolver: fakeDomainResolver{err: errors.New("SERVFAIL")},
			want:     false,
		},
		{
			name: "the platform host itself is not a custom domain",
			host: "web.onbex.co",
			resolver: fakeDomainResolver{addrs: map[string][]string{
				"web.onbex.co": {"49.12.20.236"},
			}},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checker := systemDomainTrafficChecker{resolver: tc.resolver}
			if got := checker.PointsAtService(context.Background(), tc.host, platform); got != tc.want {
				t.Errorf("PointsAtService(%q, %q) = %v, want %v", tc.host, platform, got, tc.want)
			}
			gotOK, gotReason := checker.DiagnoseTraffic(context.Background(), tc.host, platform)
			if gotOK != tc.want || gotReason != tc.wantReason {
				t.Errorf("DiagnoseTraffic(%q, %q) = (%v, %q), want (%v, %q)", tc.host, platform, gotOK, gotReason, tc.want, tc.wantReason)
			}
		})
	}
}

// A wildcard's _acme-challenge delegation holds when its CNAME chain ends at
// the service's own target (w4/m326).
func TestDelegatesChallengeFollowsTheChain(t *testing.T) {
	const name, target = "_acme-challenge.example.com", "web.acme.bexdns.example"
	for _, tc := range []struct {
		label    string
		resolver fakeDomainResolver
		want     bool
	}{
		{"delegated", fakeDomainResolver{cnames: map[string]string{name: target + "."}}, true},
		{"delegated to another service", fakeDomainResolver{cnames: map[string]string{name: "other.acme.bexdns.example"}}, false},
		{"not delegated", fakeDomainResolver{}, false},
		{"resolver error", fakeDomainResolver{err: errors.New("SERVFAIL")}, false},
	} {
		checker := systemDomainTrafficChecker{resolver: tc.resolver}
		if got := checker.DelegatesChallenge(context.Background(), name, target); got != tc.want {
			t.Errorf("%s: DelegatesChallenge = %v, want %v", tc.label, got, tc.want)
		}
	}
}

// CNAMEsToService is the traffic predicate's CNAME branch alone: an answer
// of edge addresses, which PointsAtService accepts, is no proof (w4/m326).
func TestCNAMEProofRefusesAddresses(t *testing.T) {
	const platform = "web.onbex.co"
	edge := []string{"49.12.20.236"}
	for _, tc := range []struct {
		label, host   string
		resolver      fakeDomainResolver
		cname, points bool
	}{
		{"direct CNAME", "api.example.com", fakeDomainResolver{cnames: map[string]string{"api.example.com": platform + "."}}, true, true},
		{"chain through the platform host", "api.example.com", fakeDomainResolver{cnames: map[string]string{
			"api.example.com": platform, platform: "edge.onbex.co",
		}}, true, true},
		{"a * CNAME answering for the name", "x.example.com", fakeDomainResolver{cnames: map[string]string{"*.example.com": platform}}, true, true},
		{"edge addresses", "api.example.com", fakeDomainResolver{addrs: map[string][]string{"api.example.com": edge, platform: edge}}, false, true},
		{"a * record answering with edge addresses", "x.example.com", fakeDomainResolver{addrs: map[string][]string{"*.example.com": edge, platform: edge}}, false, true},
		{"CNAME to another service", "api.example.com", fakeDomainResolver{
			cnames: map[string]string{"api.example.com": "other.onbex.co"},
			addrs:  map[string][]string{"api.example.com": edge, platform: edge},
		}, false, false},
	} {
		checker := systemDomainTrafficChecker{resolver: tc.resolver}
		if got := checker.CNAMEsToService(context.Background(), tc.host, platform); got != tc.cname {
			t.Errorf("%s: CNAMEsToService = %v, want %v", tc.label, got, tc.cname)
		}
		if got := checker.PointsAtService(context.Background(), tc.host, platform); got != tc.points {
			t.Errorf("%s: PointsAtService = %v, want %v", tc.label, got, tc.points)
		}
	}
}

// The sweep alone — no Verify call — promotes a claim whose traffic record
// has landed, projects it, and records exactly one verified event; a
// never-pointed claim stays unverified with bounded attempts.
func TestDomainVerificationSweepPromotesWithoutAClick(t *testing.T) {
	svc, claims, sink := auditedDomainService(t)
	worker := &DomainVerificationWorker{Svc: svc}
	ctx := context.Background()
	for _, host := range []string{"app.example.com", "never.example.com"} {
		if _, err := svc.AddDomain(ctx, "web", host); err != nil {
			t.Fatalf("AddDomain(%s): %v", host, err)
		}
	}
	svc.DomainTraffic = domainTrafficFunc(func(_ context.Context, host, _ string) bool {
		return host == "app.example.com"
	})

	if err := worker.tick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}
	promoted, err := claims.GetDomainClaim(ctx, "srv-1", "app.example.com")
	if err != nil || promoted.ClaimState != "verified" {
		t.Fatalf("pointed claim after sweep = %+v err=%v, want verified", promoted, err)
	}
	// auditedDomainService's client is behind newService; fetch through ListDomains.
	views, err := svc.ListDomains(ctx, "web")
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	byName := map[string]DomainView{}
	for _, v := range views {
		byName[v.Name] = v
	}
	if byName["app.example.com"].VerificationStatus != "verified" {
		t.Fatalf("sweep-promoted view = %+v", byName["app.example.com"])
	}
	if byName["never.example.com"].VerificationStatus != "unverified" {
		t.Fatalf("never-pointed view = %+v, want unverified", byName["never.example.com"])
	}
	if n := sink.countVerb(core.AuditVerbVerifyDomain); n != 1 {
		t.Fatalf("sweep recorded %d verification events, want exactly 1", n)
	}
	never, err := claims.GetDomainClaim(ctx, "srv-1", "never.example.com")
	if err != nil || never.VerificationAttempts != 1 {
		t.Fatalf("never-pointed attempts = %+v err=%v, want 1 recorded attempt", never, err)
	}

	// A second tick is a no-op for the verified claim (no second event) and
	// keeps the unpointed one unverified.
	if err := worker.tick(ctx); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if n := sink.countVerb(core.AuditVerbVerifyDomain); n != 1 {
		t.Fatalf("second tick recorded %d events total, want still 1", n)
	}
	if hosts := servingHosts(t, svc); !slices.Equal(hosts, []string{"app.example.com"}) {
		t.Fatalf("serving hosts = %v, want only the pointed domain", hosts)
	}
}

// w22/m831: the background sweep refuses conflicting AAAA and foreign A
// records, persists their verificationReason, promotes clean edge IPv4 and
// direct CNAME hosts, clears the reason upon recovery, and never demotes
// already-verified claims.
func TestDomainVerificationSweepRefusesConflictsAndRecovers(t *testing.T) {
	svc, claims, _ := auditedDomainService(t)
	svc.BaseDomain = "onbex.co"
	resolver := &fakeDomainResolver{
		cnames: map[string]string{
			"cname.example.com": "web.onbex.co.",
		},
		addrs: map[string][]string{
			"web.onbex.co":        {"49.12.20.236"},
			"clean.example.com":   {"49.12.20.236"},
			"aaaa.example.com":    {"49.12.20.236", "2001:db8::1"},
			"extra-a.example.com": {"49.12.20.236", "198.51.100.9"},
		},
	}
	svc.DomainTraffic = systemDomainTrafficChecker{resolver: resolver}
	worker := &DomainVerificationWorker{Svc: svc}
	ctx := context.Background()

	for _, host := range []string{"clean.example.com", "cname.example.com", "aaaa.example.com", "extra-a.example.com"} {
		if _, err := svc.AddDomain(ctx, "web", host); err != nil {
			t.Fatalf("AddDomain(%s): %v", host, err)
		}
	}

	if err := worker.tick(ctx); err != nil {
		t.Fatalf("first tick: %v", err)
	}
	for _, host := range []string{"clean.example.com", "cname.example.com"} {
		got, err := claims.GetDomainClaim(ctx, "srv-1", host)
		if err != nil || got.ClaimState != "verified" || got.VerificationReason != "" {
			t.Fatalf("%s after tick 1 = %+v err=%v, want verified + empty reason", host, got, err)
		}
	}
	if got, err := claims.GetDomainClaim(ctx, "srv-1", "aaaa.example.com"); err != nil || got.ClaimState != "pending" || got.VerificationReason != verificationReasonConflictingAAAA {
		t.Fatalf("aaaa.example.com after tick 1 = %+v err=%v, want pending + AAAA reason", got, err)
	}
	if got, err := claims.GetDomainClaim(ctx, "srv-1", "extra-a.example.com"); err != nil || got.ClaimState != "pending" || got.VerificationReason != verificationReasonConflictingA {
		t.Fatalf("extra-a.example.com after tick 1 = %+v err=%v, want pending + A reason", got, err)
	}
	hosts := servingHosts(t, svc)
	if slices.Contains(hosts, "aaaa.example.com") || slices.Contains(hosts, "extra-a.example.com") {
		t.Fatalf("conflicting hosts entered serving spec: %v", hosts)
	}

	// Removing conflicting records lets the next sweep promote them and clear
	// verificationReason; adding an AAAA to an already-verified claim never demotes it.
	resolver.addrs["aaaa.example.com"] = []string{"49.12.20.236"}
	resolver.addrs["extra-a.example.com"] = []string{"49.12.20.236"}
	resolver.addrs["clean.example.com"] = []string{"49.12.20.236", "2001:db8::99"}

	if err := worker.tick(ctx); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	for _, host := range []string{"clean.example.com", "cname.example.com", "aaaa.example.com", "extra-a.example.com"} {
		got, err := claims.GetDomainClaim(ctx, "srv-1", host)
		if err != nil || got.ClaimState != "verified" || got.VerificationReason != "" {
			t.Fatalf("%s after tick 2 = %+v err=%v, want verified + empty reason", host, got, err)
		}
	}
	if view, err := svc.VerifyDomain(ctx, "web", "clean.example.com"); err != nil || view.VerificationStatus != "verified" || view.VerificationReason != "" {
		t.Fatalf("already-verified claim after manual Verify = %+v err=%v, must stay verified with no reason", view, err)
	}
}

func TestBoundVerificationReasonUTF8(t *testing.T) {
	short := "  Conflicting AAAA record  "
	if got := boundVerificationReason(short); got != "Conflicting AAAA record" {
		t.Fatalf("boundVerificationReason(short) = %q", got)
	}
	// Multi-byte runes crossing the 256-byte cap must truncate on a valid UTF-8 boundary.
	long := strings.Repeat("é", 200) // 400 bytes
	got := boundVerificationReason(long)
	if len(got) > maxVerificationReasonLen || len(got) == 0 {
		t.Fatalf("len(boundVerificationReason(long)) = %d, want (0, %d]", len(got), maxVerificationReasonLen)
	}
	if !strings.HasPrefix(long, got) {
		t.Fatalf("truncated string is not a clean UTF-8 prefix: %q", got)
	}
}

func servingHosts(t *testing.T, svc *Service) []string {
	t.Helper()
	// The projected serving spec is what ListDesiredApps would emit; through
	// the service surface, the verified claim's projection shows on the App
	// the sweep patched. Read it back through the fake client the fixture
	// built: GetDomain's view only proves state, so check the CR directly.
	app, err := svc.GetApp(context.Background(), core.RelCanView, "web")
	if err != nil {
		t.Fatalf("GetApp: %v", err)
	}
	return app.Spec.Hosts
}
