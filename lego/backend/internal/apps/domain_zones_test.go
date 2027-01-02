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
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Lookups do not apply a claim's rule, so a public suffix stored before it can
// still be removed.
func TestAStoredPublicSuffixCanStillBeDeleted(t *testing.T) {
	svc, cl := newService(nil, appWithHosts("web", "github.io"))
	if err := svc.DeleteDomain(context.Background(), "web", "github.io"); err != nil {
		t.Fatalf("DeleteDomain: %v", err)
	}
	if hosts := getApp(t, cl, "web").Spec.Hosts; len(hosts) != 0 {
		t.Fatalf("spec.hosts = %v, want the stored suffix removed", hosts)
	}
}

// The CNAME is named below the registrable domain, the zone its owner
// manages, whatever the suffix or the stored spelling. Stripping two labels
// named www.example.co.uk's "www.example".
func TestDNSRecordNameIsRelativeToTheRegistrableDomain(t *testing.T) {
	for host, want := range map[string]string{
		"www.example.co.uk":   "www",
		"shop.example.com.au": "shop",
		"WWW.Example.COM.":    "www",
	} {
		got := dnsRecordFor(host, "subdomain", "web.onbex.co")
		if got.Type != "CNAME" || got.Name != want || got.Value != "web.onbex.co" {
			t.Errorf("dnsRecordFor(%q) = %+v, want {CNAME %s web.onbex.co}", host, got, want)
		}
		if canonical := normalizeHostname(host); got.Name+"."+dnsZone(canonical) != canonical {
			t.Errorf("%q: CNAME %q is not named in its registrable zone", host, got.Name)
		}
	}
}

// A host too long for "<app>-tls-<host>" is verified once the Secret the
// operator issues it into exists. bex-api truncated the name the operator
// hashes, so such a host stayed pending after its certificate was issued.
func TestALongHostIsVerifiedOnceItsSecretExists(t *testing.T) {
	label := strings.Repeat("a", 63)
	host := label + "." + label + "." + label + "." + strings.Repeat("b", 52) + ".com"
	a := appWithHosts("web", host)
	a.Spec.Host = "web.onbex.co"
	secret := tlsSecret("default", appv1alpha1.TLSSecretName("web", false, host))
	if len("web-tls-"+host) <= 253 || strings.Contains(secret.Name, host) {
		t.Fatalf("host %d chars: not long enough to need the hashed name %q", len(host), secret.Name)
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(a, secret), Namespace: "default"}}

	d, err := svc.GetDomain(context.Background(), "web", host)
	if err != nil {
		t.Fatalf("GetDomain: %v", err)
	}
	if d.CertificateStatus != "verified" {
		t.Fatalf("certificateStatus = %q, want verified: its TLS Secret %s exists", d.CertificateStatus, secret.Name)
	}
}

// A wildcard is not reported issued on the certificate of the concrete host
// its "wildcard" label spells. Both hosts read one Secret, so a
// "*.example.com" whose certificate was never ordered read verified.
func TestAWildcardIsNotVerifiedOnItsWildcardLabelsCertificate(t *testing.T) {
	a := appWithHosts("web", "wildcard.example.com", "*.example.com")
	a.Spec.Host = "web.onbex.co"
	secret := tlsSecret("default", a.Spec.TLSSecretNameFor(a.Name, "", "wildcard.example.com"))
	svc := &Service{Base: &core.Base{Client: fakeClient(a, secret), Namespace: "default"}}

	for host, want := range map[string]string{"wildcard.example.com": "verified", "*.example.com": "pending"} {
		d, err := svc.GetDomain(context.Background(), "web", host)
		if err != nil {
			t.Fatalf("GetDomain(%s): %v", host, err)
		}
		if d.CertificateStatus != want {
			t.Errorf("%s certificateStatus = %q, want %q: only %s exists", host, d.CertificateStatus, want, secret.Name)
		}
	}
}

// BEX_RESERVED_DOMAINS replaces the zones reserved around the platform hosts.
// A self-hoster with the dashboard at bex.acme.com reserves that subtree and
// can claim the rest of acme.com; the platform hosts stay reserved. Unset, the
// dashboard's whole registrable domain stays reserved.
func TestReservedDomainsReplaceThePlatformApex(t *testing.T) {
	ctx := context.Background()
	svc, _ := newBaseDomainService("onacme.app", "bex.acme.com", sampleApp("web"))
	svc.PlatformHosts = []string{"api.acme.com"}
	if _, err := svc.AddDomain(ctx, "web", "www.acme.com"); !isReserved(err) {
		t.Fatalf("by default AddDomain(www.acme.com) = %v, want reserved", err)
	}

	svc.ReservedDomains = []string{"bex.acme.com"}
	svc.PlatformHosts = []string{"API.acme.com"} // a configured URL keeps its case
	for _, host := range []string{"bex.acme.com", "admin.bex.acme.com", "api.acme.com"} {
		if _, err := svc.AddDomain(ctx, "web", host); !isReserved(err) {
			t.Errorf("AddDomain(%q) = %v, want reserved", host, err)
		}
	}
	if _, err := svc.AddDomain(ctx, "web", "www.acme.com"); err != nil {
		t.Fatalf("AddDomain(www.acme.com) with the bex subtree reserved = %v, want it added", err)
	}
}

// The ops workspace (BEX_OPS_WORKSPACE) is the operator's own, so its services
// may claim a host only a reserved zone holds: the operator's sites on bex.co.
// Every other workspace is still refused there. The platform hosts, the
// `*.<base>` namespace, the sandbox-ports domain and wildcards stay reserved
// for the ops workspace too, and its apex add pairs no www sibling out of the
// zone, on AddDomain as on the CR path's sibling pruning.
func TestTheOpsWorkspaceMayClaimHostsOnlyAReservedZoneHolds(t *testing.T) {
	ctx := context.Background()
	inWorkspace := func(name, workspace string) *appv1alpha1.App {
		a := sampleApp(name)
		a.Labels = map[string]string{core.LabelTenant: workspace}
		return a
	}
	svc, cl := newBaseDomainService("onbex.co", "dashboard.bex.co", inWorkspace("site", "tea-ops"), inWorkspace("web", "tea-other"))
	svc.PlatformHosts = []string{"api.bex.co", "ssh.bex.co"}
	svc.SandboxPortsDomain = "onbex.run"
	svc.ACMEDelegationZone = "verify.bexdns.com"
	if _, err := svc.AddDomain(ctx, "site", "forum.bex.co"); !isReserved(err) {
		t.Fatalf("with no ops workspace AddDomain(forum.bex.co) = %v, want reserved", err)
	}

	svc.OpsWorkspace = "tea-ops"
	for _, host := range []string{"forum.bex.co", "bex.co"} {
		if _, err := svc.AddDomain(ctx, "site", host); err != nil {
			t.Errorf("ops workspace AddDomain(%q) = %v, want it added", host, err)
		}
	}
	site := getApp(t, cl, "site")
	if slices.Contains(site.Spec.Hosts, "www.bex.co") || site.Spec.HostRedirects["www.bex.co"] != "" {
		t.Errorf("adding bex.co paired www.bex.co out of the reserved zone: %+v", site.Spec)
	}
	for _, host := range []string{"news.bex.co", "www.bex.co"} {
		if _, err := svc.AddDomain(ctx, "web", host); !isReserved(err) {
			t.Errorf("another workspace's AddDomain(%q) = %v, want reserved", host, err)
		}
	}
	for _, host := range []string{"dashboard.bex.co", "api.bex.co", "ssh.bex.co", "onbex.co", "other.onbex.co", "onbex.run", "x.onbex.run"} {
		if _, err := svc.AddDomain(ctx, "site", host); !isReserved(err) {
			t.Errorf("ops workspace AddDomain(%q) = %v, want reserved", host, err)
		}
	}
	if _, err := svc.AddDomain(ctx, "site", "*.bex.co"); err == nil {
		t.Errorf("ops workspace AddDomain(*.bex.co) succeeded, want the wildcard refused")
	}

	declared := inWorkspace("blueprint", "tea-ops")
	declared.Spec.Hosts = []string{"status2.bex.co"}
	if err := svc.checkHostsClaimable(ctx, declared, true, true); err != nil {
		t.Errorf("ops workspace declaring status2.bex.co = %v, want it claimable", err)
	}
	declared.Labels[core.LabelTenant] = "tea-other"
	if err := svc.checkHostsClaimable(ctx, declared, true, true); !isReserved(err) {
		t.Errorf("another workspace declaring status2.bex.co = %v, want reserved", err)
	}
	spec := appv1alpha1.AppSpec{Hosts: []string{"bex.co", "www.bex.co"}, HostRedirects: map[string]string{"www.bex.co": "bex.co"}}
	svc.pruneUnpairableSiblings(&spec, "")
	if !slices.Equal(spec.Hosts, []string{"bex.co"}) || spec.HostRedirects != nil {
		t.Errorf("pruning kept the www.bex.co sibling: %+v", spec)
	}
}

// The domain public sandbox URLs are served from is reserved when it is a
// domain of its own (w22/059): its wildcard reaches the shared edge, so a claim
// at or under it would serve beside sandbox URLs. BEX_RESERVED_DOMAINS, which
// replaces the platform zones, does not release it. Left at the base domain or
// under it, the base domain's rule holds alone and an App keeps its own host.
func TestTheSandboxPortsDomainIsReserved(t *testing.T) {
	ctx := context.Background()
	app := sampleApp("web")
	app.Spec.Subdomain = "web-x1"
	svc, _ := newBaseDomainService("onbex.co", "dashboard.bex.co", app)
	svc.ReservedDomains = []string{"bex.co"}
	if _, err := svc.AddDomain(ctx, "web", "shop.onbex.run"); err != nil {
		t.Fatalf("with no sandbox ports domain AddDomain(shop.onbex.run) = %v, want it added", err)
	}

	svc.SandboxPortsDomain = " OnBex.Run. " // a configured value keeps its case and dot
	for _, host := range []string{"onbex.run", "sbx-d5a0e0ivqc7c73bhh0f0--8080.onbex.run", "app.onbex.run", "a.b.onbex.run"} {
		if _, err := svc.AddDomain(ctx, "web", host); !isReserved(err) {
			t.Errorf("AddDomain(%q) = %v, want reserved", host, err)
		}
	}
	for _, host := range []string{"onbex.run.example.com", "myonbex.run"} {
		if _, err := svc.AddDomain(ctx, "web", host); err != nil {
			t.Errorf("AddDomain(%q) = %v, want it added: it is not under the sandbox ports domain", host, err)
		}
	}

	for _, zone := range []string{"onbex.co", "ports.onbex.co"} {
		svc.SandboxPortsDomain = zone
		if svc.reservedHost("web-x1.onbex.co", "web-x1.onbex.co") {
			t.Errorf("sandbox ports domain %s: the App's own platform host is reserved", zone)
		}
		if !svc.reservedHost("web-x1.onbex.co", "x.ports.onbex.co") {
			t.Errorf("sandbox ports domain %s: x.ports.onbex.co is claimable", zone)
		}
	}
}

// The ACME delegation zone holds only the TXT records of wildcard certificate
// challenges (ADR005), so no service claims a name in it: not its apex, a
// name under it or a wildcard there, in the ops workspace as in every other.
// Only the configured zone is reserved, not its registrable domain, and a
// name that merely ends in the zone's letters stays claimable.
func TestTheACMEDelegationZoneIsReserved(t *testing.T) {
	ctx := context.Background()
	site := sampleApp("site")
	site.Labels = map[string]string{core.LabelTenant: "tea-ops"}
	svc, _ := newBaseDomainService("onbex.co", "dashboard.bex.co", sampleApp("web"), site)
	svc.ACMEDelegationZone, svc.OpsWorkspace = "verify.bexdns.com", "tea-ops"
	for _, app := range []string{"web", "site"} {
		for _, host := range []string{"verify.bexdns.com", "web-x1.verify.bexdns.com", "*.verify.bexdns.com", "*.x.verify.bexdns.com"} {
			if _, err := svc.AddDomain(ctx, app, host); !isReserved(err) {
				t.Errorf("%s AddDomain(%q) = %v, want reserved", app, host, err)
			}
		}
	}
	for _, host := range []string{"bexdns.com", "*.wild.bexdns.com", "myverify.bexdns.com"} {
		if _, err := svc.AddDomain(ctx, "web", host); isReserved(err) {
			t.Errorf("AddDomain(%q) = %v, want it added", host, err)
		}
	}
}

// The first host the operator serves, a custom primary or the first custom
// host of a service whose platform subdomain is off, has its certificate in
// the legacy "<app>-tls". bex-api looked for "<app>-tls-<host>", and such a
// domain stayed pending.
func TestTheFirstEffectiveHostIsVerifiedFromTheLegacySecret(t *testing.T) {
	ctx := context.Background()
	disabled := appWithHosts("web", "www.example.com")
	disabled.Spec.Type, disabled.Spec.Expose = appv1alpha1.TypeWebService, true
	disabled.Spec.SubdomainPolicy = appv1alpha1.SubdomainPolicyDisabled
	svc := &Service{Base: &core.Base{Client: fakeClient(disabled, tlsSecret("default", "web-tls")), Namespace: "default"}, BaseDomain: "onbex.co"}
	if d, err := svc.GetDomain(ctx, "web", "www.example.com"); err != nil || d.CertificateStatus != "verified" {
		t.Errorf("subdomain off: GetDomain = %+v, %v, want cert verified from web-tls", d, err)
	}

	primary := appWithHosts("web", "example.com")
	primary.Spec.Type, primary.Spec.Expose, primary.Spec.Host = appv1alpha1.TypeWebService, true, "www.example.com"
	cl := fakeClient(primary, tlsSecret("default", "web-tls"))
	if ready, err := domainCertificateReady(ctx, cl, primary, "onbex.co", "www.example.com", time.Now()); err != nil || !ready {
		t.Errorf("custom primary: ready = %v, %v, want ready from web-tls", ready, err)
	}
}

func isReserved(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == "CUSTOM_DOMAIN_RESERVED"
}
