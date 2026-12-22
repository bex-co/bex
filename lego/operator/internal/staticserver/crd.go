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

package staticserver

import (
	"net/textproto"
	"slices"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// The static server watches App through the view below, never through
// lego/types/v1alpha1. The view decodes only the fields a site is served by,
// and the decoder drops the rest of what the API server sends. A binary
// changes with any source edit in a package it links, code it never calls and
// comments included, because the Go build ID hashes every file. So only
// leaving the CRD package unlinked keeps /staticserver byte-identical across a
// CRD edit: the deploy then keeps its image pin, and the replicas keep their
// caches instead of rolling (w37/m1136, as w6/150 did for the SNI proxies).
// TestTheViewReadsTheCRDContract pins every field here to the CRD's, and
// TestTheViewAppliesTheCRDsRules each rule copied below (the hosts, the
// platform hold and the two header rules) to v1alpha1's, so a change there
// fails until it changes here, and that change then rolls the static server,
// as it must.
// TestAnUnrelatedEditLeavesTheStaticServerByteIdentical (cmd/staticserver)
// keeps v1alpha1 out of the binary.

// GroupVersion is the CRD's group and version, v1alpha1.SchemeGroupVersion.
var GroupVersion = schema.GroupVersion{Group: "app.bex.co", Version: "v1alpha1"}

// AddToScheme registers the view under the App kind.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &App{}, &AppList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}

// TypeStaticSite is the service type the static server serves,
// v1alpha1.TypeStaticSite.
const TypeStaticSite = "static_site"

// platformSuspensions are the annotations a platform suspension holds a
// suspended App with, v1alpha1's platformSuspensionAnnotations: a spent
// monthly allowance, a Free service's bandwidth or egress, a crash loop, and
// billing enforcement.
var platformSuspensions = [...]string{
	"app.bex.co/free-hours-suspended",
	"app.bex.co/bandwidth-suspended",
	"app.bex.co/high-egress-suspended",
	"app.bex.co/crashloop-suspended",
	"billing.bex.co/enforcement",
}

// App is an App as the static server serves it.
type App struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec   AppSpec   `json:"spec"`
	Status AppStatus `json:"status,omitzero"`
}

// AppSpec holds the fields of the App's spec a static site is served by.
type AppSpec struct {
	Type            string         `json:"type,omitempty"`
	Host            string         `json:"host,omitempty"`
	Hosts           []string       `json:"hosts,omitempty"`
	Expose          bool           `json:"expose,omitempty"`
	Subdomain       string         `json:"subdomain,omitempty"`
	SubdomainPolicy string         `json:"subdomainPolicy,omitempty"`
	Suspended       bool           `json:"suspended,omitempty"`
	Routes          []StaticRoute  `json:"routes,omitempty"`
	Headers         []StaticHeader `json:"headers,omitempty"`
}

// AppStatus holds the published revision a site serves and its object-key
// prefix.
type AppStatus struct {
	ActiveRevision string `json:"activeRevision,omitempty"`
	StaticPrefix   string `json:"staticPrefix,omitempty"`
}

// StaticRoute is one redirect or rewrite rule, v1alpha1.StaticRoute: Type is
// "redirect" or "rewrite", Source the request path pattern, Destination the
// target path or URL.
type StaticRoute struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// StaticHeader is one custom response-header rule, v1alpha1.StaticHeader:
// Name/Value on responses whose request path matches Path.
type StaticHeader struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AppList is the list the App watch reads.
type AppList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []App `json:"items"`
}

// platformSuspended is v1alpha1's App.PlatformSuspended: a is suspended and
// the platform holds the suspension, whether or not its owner holds it too.
func (a *App) platformSuspended() bool {
	return a.Spec.Suspended && slices.ContainsFunc(platformSuspensions[:], func(key string) bool {
		return a.Annotations[key] != ""
	})
}

// effectiveHosts is v1alpha1's AppSpec.EffectiveHosts for a static site, a
// publicly routable type: spec.host, then the platform host when the App uses
// it, then spec.hosts, each once.
func (s AppSpec) effectiveHosts(name, baseDomain string) []string {
	var hosts []string
	add := func(h string) {
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	add(s.Host)
	if s.usesPlatformHost(baseDomain) {
		add(s.platformSubdomain(name) + "." + baseDomain)
	}
	for _, h := range s.Hosts {
		add(h)
	}
	return hosts
}

// usesPlatformHost is v1alpha1's AppSpec.UsesPlatformHost: exposed, a
// subdomain policy that is not "disabled", and a known base domain.
func (s AppSpec) usesPlatformHost(baseDomain string) bool {
	return s.Expose && baseDomain != "" && s.SubdomainPolicy != "disabled"
}

// platformSubdomain is v1alpha1's AppSpec.PlatformSubdomain: the minted
// subdomain, else name.
func (s AppSpec) platformSubdomain(name string) string {
	if s.Subdomain != "" {
		return s.Subdomain
	}
	return name
}

// wildcardHostFor is v1alpha1's WildcardHostFor: the wildcard custom domain
// that serves host ("*.example.com" for "api.example.com"), or "" for a
// single-label host.
func wildcardHostFor(host string) string {
	_, parent, ok := strings.Cut(host, ".")
	if !ok || parent == "" {
		return ""
	}
	return "*." + parent
}

// reservedStaticHeaders are v1alpha1's: body-framing and hop-by-hop names a
// header rule must never set, which the API refuses and the server skips
// (w4/204).
var reservedStaticHeaders = map[string]struct{}{
	"Content-Length": {}, "Transfer-Encoding": {}, "Connection": {}, "Keep-Alive": {},
	"Upgrade": {}, "Te": {}, "Trailer": {}, "Proxy-Connection": {},
}

// reservedStaticHeader is v1alpha1's ReservedStaticHeader.
func reservedStaticHeader(name string) bool {
	_, reserved := reservedStaticHeaders[textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name))]
	return reserved
}

// crossTenantSetCookie is v1alpha1's CrossTenantSetCookie: a Set-Cookie with
// a Domain attribute, whatever its value, which on shared hosting would scope
// the cookie to sibling tenants (RFC 6265 §5.2: attributes follow the first
// ';', each splits on its first '=', names are trimmed).
func crossTenantSetCookie(name, value string) bool {
	if !strings.EqualFold(strings.TrimSpace(name), "Set-Cookie") {
		return false
	}
	_, attrs, hasAttrs := strings.Cut(value, ";")
	if !hasAttrs {
		return false
	}
	for p := range strings.SplitSeq(attrs, ";") {
		attrName, _, hasEq := strings.Cut(p, "=")
		if hasEq && strings.EqualFold(strings.TrimSpace(attrName), "domain") {
			return true
		}
	}
	return false
}

// DeepCopyObject implements runtime.Object.
func (in *App) DeepCopyObject() runtime.Object {
	out := in.deepCopy()
	return &out
}

func (in *App) deepCopy() App {
	out := *in
	(*metav1.ObjectMeta).DeepCopyInto(&in.ObjectMeta, &out.ObjectMeta)
	out.Spec.Hosts = slices.Clone(in.Spec.Hosts)
	out.Spec.Routes = slices.Clone(in.Spec.Routes)
	out.Spec.Headers = slices.Clone(in.Spec.Headers)
	return out
}

// DeepCopyObject implements runtime.Object.
func (in *AppList) DeepCopyObject() runtime.Object {
	out := *in
	(*metav1.ListMeta).DeepCopyInto(&in.ListMeta, &out.ListMeta)
	out.Items = slices.Clone(in.Items)
	for i := range out.Items {
		out.Items[i] = in.Items[i].deepCopy()
	}
	return &out
}
