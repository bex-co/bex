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
	"context"
	"slices"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func traefikTestIngress(name, backend string, hosts ...string) *networkingv1.Ingress {
	class := traefikIngressClass
	pathType := networkingv1.PathTypePrefix
	ingress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &class},
	}
	for _, host := range hosts {
		ingress.Spec.Rules = append(ingress.Spec.Rules, networkingv1.IngressRule{
			Host: host,
			IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{
					Path:     "/",
					PathType: &pathType,
					Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{
						Name: backend,
					}},
				}},
			}},
		})
	}
	return ingress
}

func TestTraefikRouterNamesUseIngressIdentityNotBackendService(t *testing.T) {
	ingress := traefikTestIngress("tea-one-static", "shared-static-server", "site.onbex.co", "www.example.com")
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	want := []string{
		"default-tea-one-static-site-onbex-co@kubernetes",
		"default-tea-one-static-www-example-com@kubernetes",
		"web-default-tea-one-static-site-onbex-co@kubernetes",
		"web-default-tea-one-static-www-example-com@kubernetes",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("router names: got %v, want %v", names, want)
	}
}

// The operator always writes spec.tls for its Ingresses, and Traefik v3 mints
// a `websecure-` TLS sibling router per TLS-covered host — the router that
// carries the real HTTPS bytes (w1/m51/t001 ground truth; missing it was
// w1/035's everything-undercounts bug).
func TestTraefikRouterNamesIncludeTheWebsecureTLSSibling(t *testing.T) {
	ingress := traefikTestIngress("tea-one-static", "shared-static-server", "site.onbex.co", "www.example.com")
	ingress.Spec.TLS = []networkingv1.IngressTLS{
		{Hosts: []string{"site.onbex.co"}},
		{Hosts: []string{"www.example.com"}},
	}
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	want := []string{
		"default-tea-one-static-site-onbex-co@kubernetes",
		"default-tea-one-static-www-example-com@kubernetes",
		"web-default-tea-one-static-site-onbex-co@kubernetes",
		"web-default-tea-one-static-www-example-com@kubernetes",
		"websecure-default-tea-one-static-site-onbex-co@kubernetes",
		"websecure-default-tea-one-static-www-example-com@kubernetes",
	}
	if len(names) != len(want) {
		t.Fatalf("router names: got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("router names: got %v, want %v", names, want)
		}
	}
}

// A host outside spec.tls has no TLS sibling — Traefik only splits routers it
// gives TLS config to.
func TestTraefikRouterNamesSiblingOnlyForTLSCoveredHosts(t *testing.T) {
	ingress := traefikTestIngress("web", "web", "secure.onbex.co", "plain.onbex.co")
	ingress.Spec.TLS = []networkingv1.IngressTLS{{Hosts: []string{"secure.onbex.co"}}}
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	want := []string{
		"default-web-plain-onbex-co@kubernetes",
		"default-web-secure-onbex-co@kubernetes",
		"web-default-web-plain-onbex-co@kubernetes",
		"web-default-web-secure-onbex-co@kubernetes",
		"websecure-default-web-secure-onbex-co@kubernetes",
	}
	if len(names) != len(want) {
		t.Fatalf("router names: got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("router names: got %v, want %v", names, want)
		}
	}
}

// Both entrypoints carry http.middlewares (w8/m123), so Traefik v3.7.17's
// applyModel splits each multi-entrypoint router into `web-<key>` and
// `websecure-<key>`; the live kind matrix saw plain HTTP bytes only on
// `web-default-ws-egress-fixture-ws-test@kubernetes` (block-eden-mono w1/069).
func TestTraefikRouterNamesIncludeTheWebEntrypointRouter(t *testing.T) {
	ingress := traefikTestIngress("ws-egress-fixture", "ws-egress-fixture", "ws.test")
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	if !slices.Contains(names, "web-default-ws-egress-fixture-ws-test@kubernetes") {
		t.Fatalf("router names %v miss the web entrypoint router", names)
	}
	if !slices.Contains(names, "default-ws-egress-fixture-ws-test@kubernetes") {
		t.Fatalf("router names %v dropped the pre-split router name", names)
	}
}

// The sibling derives from the FINAL key — collision hash included.
func TestTraefikRouterNamesSiblingDerivesFromCollisionHashedKey(t *testing.T) {
	ingress := traefikTestIngress("web", "web", "foo.bar", "foo-bar")
	ingress.Spec.TLS = []networkingv1.IngressTLS{{Hosts: []string{"foo.bar", "foo-bar"}}}
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	want := []string{
		"default-web-foo-bar-beb37b712c8473ef7afa@kubernetes",
		"default-web-foo-bar-ef6c149f61f9c8903f31@kubernetes",
		"web-default-web-foo-bar-beb37b712c8473ef7afa@kubernetes",
		"web-default-web-foo-bar-ef6c149f61f9c8903f31@kubernetes",
		"websecure-default-web-foo-bar-beb37b712c8473ef7afa@kubernetes",
		"websecure-default-web-foo-bar-ef6c149f61f9c8903f31@kubernetes",
	}
	if len(names) != len(want) {
		t.Fatalf("collision siblings: got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("collision siblings: got %v, want %v", names, want)
		}
	}
}

func TestTraefikRouterNamesPinNormalizedCollisionHashes(t *testing.T) {
	ingress := traefikTestIngress("web", "web", "foo.bar", "foo-bar")
	names, err := TraefikRouterNamesForIngress(ingress)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	want := []string{
		"default-web-foo-bar-beb37b712c8473ef7afa@kubernetes",
		"default-web-foo-bar-ef6c149f61f9c8903f31@kubernetes",
		"web-default-web-foo-bar-beb37b712c8473ef7afa@kubernetes",
		"web-default-web-foo-bar-ef6c149f61f9c8903f31@kubernetes",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("collision names: got %v, want pinned Traefik names %v", names, want)
	}
}

func TestTraefikRouterNamesDistinguishPrivateZeroFromMissingPublicIngress(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	base := &Base{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Namespace: "default"}

	private := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "worker", Namespace: "default"}}
	names, err := base.TraefikRouterNames(context.Background(), private)
	if err != nil || len(names) != 0 {
		t.Fatalf("private App: got names=%v err=%v, want successful empty", names, err)
	}

	runningPublic := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Host: "web.example.com"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
	}
	if _, err := base.TraefikRouterNames(context.Background(), runningPublic); err == nil || !strings.Contains(err.Error(), "expected Ingress") {
		t.Fatalf("Running public App missing Ingress: got %v, want unresolved error", err)
	}

	// Exposed, but with the subdomain disabled and no custom domain left, the
	// operator keeps no Ingress: zero egress, not a missing Ingress (w5/112).
	for _, spec := range []appv1alpha1.AppSpec{
		{Expose: true, SubdomainPolicy: appv1alpha1.SubdomainPolicyDisabled},
		{Type: appv1alpha1.TypeStaticSite, Expose: true, SubdomainPolicy: appv1alpha1.SubdomainPolicyDisabled},
	} {
		noHosts := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web-unlisted", Namespace: "default"},
			Spec:       spec,
			Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
		}
		names, err = base.TraefikRouterNames(context.Background(), noHosts)
		if err != nil || len(names) != 0 {
			t.Fatalf("Running %q App without public hosts: got names=%v err=%v, want successful empty", spec.Type, names, err)
		}
	}

	failedPublic := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web-failed", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Expose: true},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseFailed},
	}
	names, err = base.TraefikRouterNames(context.Background(), failedPublic)
	if err != nil || len(names) != 0 {
		t.Fatalf("Failed public App missing Ingress: got names=%v err=%v, want successful empty", names, err)
	}
}

func TestTraefikRouterNamesRejectCrossIngressNormalizedCollision(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	requested := traefikTestIngress("web", "web", "api-x.example.com")
	other := traefikTestIngress("web-api", "web-api", "x.example.com")
	base := &Base{
		Client:    fake.NewClientBuilder().WithScheme(scheme).WithObjects(requested, other).Build(),
		Namespace: "default",
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Host: "api-x.example.com"},
	}
	if _, err := base.TraefikRouterNames(context.Background(), app); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("cross-Ingress normalized collision: got %v, want ambiguity error", err)
	}
}

// The operator writes a route's path twice when another Ingress produces its
// router key (App "web" serving "api.example.com" beside App "web-api"
// serving "example.com"). The names are the ones Traefik v3.7.17 listed for
// that Ingress on a kind cluster, and the two Apps' routers stop being
// ambiguous.
func TestTraefikRouterNamesFollowARouteWrittenTwice(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const ns = "tea-d0000000000000000000"
	web := traefikTestIngress(ns+"-web", ns+"-web", "api.example.com")
	web.Namespace = ns
	paths := &web.Spec.Rules[0].HTTP.Paths
	*paths = append(*paths, *(*paths)[0].DeepCopy())
	webAPI := traefikTestIngress(ns+"-web-api", ns+"-web-api", "example.com")
	webAPI.Namespace = ns

	names, err := TraefikRouterNamesForIngress(web)
	if err != nil {
		t.Fatalf("TraefikRouterNamesForIngress: %v", err)
	}
	const key = ns + "-" + ns + "-web-api-example-com-2e61dec151f63c79add1"
	if want := []string{key + "@kubernetes", "web-" + key + "@kubernetes"}; !slices.Equal(names, want) {
		t.Fatalf("router names: got %v, want %v", names, want)
	}

	base := &Base{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(web, webAPI).Build(), Namespace: ns}
	for _, app := range []string{ns + "-web", ns + "-web-api"} {
		if _, err := base.TraefikRouterNames(context.Background(), &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: app, Namespace: ns}}); err != nil {
			t.Errorf("%s: %v", app, err)
		}
	}
}

// w4/m326 t012: an App's wildcard custom domains and www/apex redirect hosts
// have Ingresses of their own beside its serving one. Their routers are the
// App's traffic too, metered and charted with it — a wildcard-only App has no
// serving Ingress at all — but only the Ingresses the App controls: another
// App may be named like the child a redirect Ingress was until 2027-01-02
// ("web-host-redirects"), which an App not yet moved still has.
func TestTraefikRouterNamesIncludeTheAppsChildIngresses(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := networkingv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	isController := true
	ownedBy := func(owner string, ing *networkingv1.Ingress) *networkingv1.Ingress {
		ing.OwnerReferences = []metav1.OwnerReference{{APIVersion: "app.bex.co/v1alpha1", Kind: "App", Name: owner, UID: types.UID("uid-" + owner), Controller: &isController}}
		return ing
	}
	app := func(name string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", UID: types.UID("uid-" + name)},
			Spec:       appv1alpha1.AppSpec{Hosts: []string{"*.example.com"}},
			Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning},
		}
	}
	serving := ownedBy("web", traefikTestIngress("web", "web", "web.example.com"))
	redirects := ownedBy("web", traefikTestIngress("web.host-redirects", "web", "www.web.example.com"))
	prior := ownedBy("web", traefikTestIngress("web-host-redirects", "web", "www.web.example.com"))
	wildcard := ownedBy("web", traefikTestIngress("web.wildcard", "web", "*.example.com"))
	base := &Base{
		Client:    fake.NewClientBuilder().WithScheme(scheme).WithObjects(serving, redirects, wildcard).Build(),
		Namespace: "default",
	}
	names, err := base.TraefikRouterNames(context.Background(), app("web"))
	if err != nil {
		t.Fatalf("App with children: %v", err)
	}
	var want []string
	for _, ing := range []*networkingv1.Ingress{serving, redirects, wildcard} {
		routers, _ := TraefikRouterNamesForIngress(ing)
		want = append(want, routers...)
	}
	if !slices.Equal(names, slices.Sorted(slices.Values(want))) {
		t.Fatalf("routers = %v, want the serving, redirect and wildcard Ingresses' %v", names, want)
	}

	// A redirect Ingress not yet moved off its prior name is the App's too, and
	// its routers have the names the moved one's have.
	base.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(serving, prior, wildcard).Build()
	if before, err := base.TraefikRouterNames(context.Background(), app("web")); err != nil || !slices.Equal(before, names) {
		t.Fatalf("routers under the redirect Ingress's prior name = %v, %v, want %v", before, err, names)
	}

	// Every host those routers serve, for the request-log recorder (w6/501).
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	base.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(serving, redirects, wildcard, app("web")).Build()
	hosts, err := base.RoutedHosts(context.Background(), "default", "web")
	if want := []string{"*.example.com", "web.example.com", "www.web.example.com"}; err != nil || !slices.Equal(hosts, want) {
		t.Fatalf("hosts = %v, %v, want %v", hosts, err, want)
	}
	if hosts, err := base.RoutedHosts(context.Background(), "default", "gone"); err != nil || len(hosts) != 0 {
		t.Fatalf("hosts of a deleted App = %v, %v, want none", hosts, err)
	}

	// The App named like web's prior redirect child has no Ingress of its own:
	// it meters none of web's routers.
	base.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(serving, prior, wildcard).Build()
	names, err = base.TraefikRouterNames(context.Background(), app("web-host-redirects"))
	if err == nil || len(names) != 0 {
		t.Fatalf("an App named like another's child: names=%v err=%v, want no routers of web's", names, err)
	}

	// A wildcard-only App, beside an unowned Ingress named like its child.
	foreign := traefikTestIngress("solo-host-redirects", "solo-host-redirects", "other.example.com")
	soloWildcard := ownedBy("solo", traefikTestIngress("solo.wildcard", "solo", "*.solo.example.com"))
	base = &Base{
		Client:    fake.NewClientBuilder().WithScheme(scheme).WithObjects(foreign, soloWildcard).Build(),
		Namespace: "default",
	}
	names, err = base.TraefikRouterNames(context.Background(), app("solo"))
	if err != nil {
		t.Fatalf("wildcard-only App: %v", err)
	}
	if routers, _ := TraefikRouterNamesForIngress(soloWildcard); !slices.Equal(names, routers) {
		t.Fatalf("routers = %v, want only the App's own wildcard Ingress's %v", names, routers)
	}
}
