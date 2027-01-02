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

package controller

import (
	"context"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func newHostRedirectScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(traefikHTTPMiddlewareGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{
		Group: traefikHTTPMiddlewareGVK.Group, Version: traefikHTTPMiddlewareGVK.Version, Kind: "MiddlewareList",
	}, &unstructured.UnstructuredList{})
	return scheme
}

func TestHostRedirectProjectionMatrix(t *testing.T) {
	cases := []struct {
		name      string
		hosts     []string
		redirects map[string]string
		source    string
		target    string
	}{
		{
			name:      "apex explicitly added redirects www",
			hosts:     []string{"app.onbex.co", "example.com", "www.example.com"},
			redirects: map[string]string{"www.example.com": "example.com"},
			source:    "www.example.com", target: "example.com",
		},
		{
			name:      "www explicitly added redirects apex",
			hosts:     []string{"app.onbex.co", "www.example.com", "example.com"},
			redirects: map[string]string{"example.com": "www.example.com"},
			source:    "example.com", target: "www.example.com",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scheme := newHostRedirectScheme()
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{HostRedirects: tc.redirects},
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
			r := &AppReconciler{Client: cl, Scheme: scheme, ClusterIssuer: "letsencrypt-prod"}
			if err := r.reconcileIngress(context.Background(), app, tc.hosts, "app", 3000, nil); err != nil {
				t.Fatalf("reconcileIngress: %v", err)
			}

			main := &networkingv1.Ingress{}
			if err := cl.Get(context.Background(), types.NamespacedName{Name: "app", Namespace: "default"}, main); err != nil {
				t.Fatalf("get serving Ingress: %v", err)
			}
			for _, rule := range main.Spec.Rules {
				if rule.Host == tc.source {
					t.Fatalf("redirect source %q must not remain on the serving router", tc.source)
				}
			}

			redirectIngress := &networkingv1.Ingress{}
			if err := cl.Get(context.Background(), types.NamespacedName{Name: hostRedirectIngressName("app"), Namespace: "default"}, redirectIngress); err != nil {
				t.Fatalf("get redirect Ingress: %v", err)
			}
			if len(redirectIngress.Spec.Rules) != 1 || redirectIngress.Spec.Rules[0].Host != tc.source {
				t.Fatalf("redirect rules = %+v, want source %q", redirectIngress.Spec.Rules, tc.source)
			}
			if len(redirectIngress.Spec.TLS) != 1 || redirectIngress.Spec.TLS[0].Hosts[0] != tc.source {
				t.Fatalf("redirect TLS = %+v, want certificate for %q", redirectIngress.Spec.TLS, tc.source)
			}
			wantMiddleware := "default-" + hostRedirectResourceName("app", tc.source) + "@kubernetescrd"
			if got := redirectIngress.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantMiddleware {
				t.Fatalf("redirect Ingress middleware annotation = %q, want %q", got, wantMiddleware)
			}

			middleware := &unstructured.Unstructured{}
			middleware.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			if err := cl.Get(context.Background(), types.NamespacedName{
				Name: hostRedirectResourceName("app", tc.source), Namespace: "default",
			}, middleware); err != nil {
				t.Fatalf("get redirect middleware: %v", err)
			}
			got, _, _ := unstructured.NestedMap(middleware.Object, "spec", "redirectRegex")
			if got["replacement"] != "https://"+tc.target+"/${1}" || got["permanent"] != true {
				t.Fatalf("redirectRegex = %v, want permanent redirect to %q preserving suffix", got, tc.target)
			}
		})
	}
}

func TestHostRedirectRemovalAndExplicitBothServeDirectly(t *testing.T) {
	scheme := newHostRedirectScheme()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "app", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{HostRedirects: map[string]string{"www.example.com": "example.com"}},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme}
	ctx := context.Background()
	hosts := []string{"example.com", "www.example.com"}
	if err := r.reconcileIngress(ctx, app, hosts, "app", 3000, nil); err != nil {
		t.Fatal(err)
	}

	// Explicitly claiming the auto-added sibling clears HostRedirects. Both
	// hosts move onto the plain serving Ingress and redirect artifacts disappear.
	app.Spec.HostRedirects = nil
	if err := r.reconcileIngress(ctx, app, hosts, "app", 3000, nil); err != nil {
		t.Fatal(err)
	}
	main := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: "app", Namespace: "default"}, main); err != nil {
		t.Fatal(err)
	}
	if len(main.Spec.Rules) != 2 {
		t.Fatalf("explicit-both serving rules = %d, want 2", len(main.Spec.Rules))
	}
	staleIngress := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("app"), Namespace: "default"}, staleIngress); !apierrors.IsNotFound(err) {
		t.Fatalf("redirect Ingress must be removed, got %v", err)
	}
	staleMiddleware := &unstructured.Unstructured{}
	staleMiddleware.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectResourceName("app", "www.example.com"), Namespace: "default"}, staleMiddleware); !apierrors.IsNotFound(err) {
		t.Fatalf("redirect Middleware must be removed, got %v", err)
	}

	// A verified redirecting sibling whose canonical target is not yet in hosts
	// (e.g. target still pending DNS verification) stays exclusively on the
	// redirect Ingress and never falls back to serving the app directly.
	app.Spec.HostRedirects = map[string]string{
		"www.example.com":   "example.com",
		"self.example.com":  "self.example.com", // malformed self-redirect ignored
		"empty.example.com": "",                 // malformed empty target ignored
	}
	if err := r.reconcileIngress(ctx, app, []string{"app.onbex.co", "www.example.com", "self.example.com", "empty.example.com"}, "app", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "app", Namespace: "default"}, main); err != nil {
		t.Fatal(err)
	}
	for _, rule := range main.Spec.Rules {
		if rule.Host == "www.example.com" {
			t.Fatalf("half-verified redirecting sibling www.example.com must not serve directly on main Ingress: %+v", main.Spec.Rules)
		}
	}
	redirectIngress := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("app"), Namespace: "default"}, redirectIngress); err != nil {
		t.Fatalf("half-verified redirecting sibling must keep redirect Ingress: %v", err)
	}
	if len(redirectIngress.Spec.Rules) != 1 || redirectIngress.Spec.Rules[0].Host != "www.example.com" {
		t.Fatalf("half-verified redirect rules = %+v, want [www.example.com]", redirectIngress.Spec.Rules)
	}

	// Deleting the canonical target cascades removal of the redirecting sibling
	// from hosts and HostRedirects, removing the redirect Ingress and Middleware.
	app.Spec.HostRedirects = nil
	if err := r.reconcileIngress(ctx, app, []string{"app.onbex.co"}, "app", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("app"), Namespace: "default"}, staleIngress); !apierrors.IsNotFound(err) {
		t.Fatalf("redirect Ingress must be removed after cascade delete, got %v", err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectResourceName("app", "www.example.com"), Namespace: "default"}, staleMiddleware); !apierrors.IsNotFound(err) {
		t.Fatalf("redirect Middleware must be removed after cascade delete, got %v", err)
	}
}

func TestHostRedirectChainsInboundIPAllowListsBeforeTheRedirect(t *testing.T) {
	for _, tc := range []struct {
		name      string
		appType   string
		reconcile func(ctx context.Context, r *AppReconciler, app *appv1alpha1.App, hosts []string) error
	}{
		{
			name:    "web service",
			appType: appv1alpha1.TypeWebService,
			reconcile: func(ctx context.Context, r *AppReconciler, app *appv1alpha1.App, hosts []string) error {
				_, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, app.Name, 3000)
				return err
			},
		},
		{
			name:    "static site",
			appType: appv1alpha1.TypeStaticSite,
			reconcile: func(ctx context.Context, r *AppReconciler, app *appv1alpha1.App, hosts []string) error {
				_, err := r.convergeStaticRouting(ctx, app, hosts)
				return err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := newHostRedirectScheme()
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "svc", Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Type:                   tc.appType,
					Expose:                 true,
					Hosts:                  []string{"example.com", "www.example.com", "alt.example.com", "www.alt.example.com"},
					HostRedirects:          map[string]string{"www.example.com": "example.com", "www.alt.example.com": "alt.example.com"},
					IPAllowListEntries:     []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}},
					EnvironmentIPAllowList: []string{"198.51.100.0/24"},
					WorkspaceIPAllowList:   []string{"192.0.2.0/24"},
				},
			}
			writes := &middlewareWrites{}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithInterceptorFuncs(writes.funcs()).Build()
			r := &AppReconciler{
				Client:              cl,
				Scheme:              scheme,
				BaseDomain:          "onbex.co",
				ClusterIssuer:       "letsencrypt-prod",
				HTTPSRedirect:       true,
				StaticServerService: "bex-static-server",
				StaticServerPort:    8080,
				ActivatorService:    "bex-activator",
				ActivatorPort:       8888,
			}
			hosts := []string{"svc.onbex.co", "example.com", "www.example.com", "alt.example.com", "www.alt.example.com"}

			// Phase 1: all three IP allowlist layers + HTTPSRedirect active.
			if err := tc.reconcile(ctx, r, app, hosts); err != nil {
				t.Fatalf("reconcile phase 1: %v", err)
			}
			redirectIng := &networkingv1.Ingress{}
			if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("svc"), Namespace: "default"}, redirectIng); err != nil {
				t.Fatalf("get redirect Ingress: %v", err)
			}
			wantRedirectChain := strings.Join([]string{
				"default-svc-ip-allow@kubernetescrd",
				"default-svc-ip-allow-env@kubernetescrd",
				"default-svc-ip-allow-ws@kubernetescrd",
				"default-svc-host-redirects@kubernetescrd",
			}, ",")
			if got := redirectIng.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantRedirectChain {
				t.Fatalf("redirect Ingress middlewares = %q, want %q", got, wantRedirectChain)
			}
			// A static site's redirect reads its CDN's cache status (w4/m966).
			pluginMiddleware := &unstructured.Unstructured{}
			pluginMiddleware.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			if err := cl.Get(ctx, types.NamespacedName{Name: "svc-host-redirects", Namespace: "default"}, pluginMiddleware); err != nil {
				t.Fatalf("get plugin Middleware: %v", err)
			}
			staticSite, _, _ := unstructured.NestedBool(pluginMiddleware.Object, "spec", traefikPluginKey, clientIPHeadersPluginKey, "staticSite")
			if staticSite != (tc.appType == appv1alpha1.TypeStaticSite) {
				t.Fatalf("plugin Middleware staticSite = %v for a %s", staticSite, tc.appType)
			}

			// Serving Ingress still leads with HTTPSRedirect followed by IP allowlists.
			servingIng := &networkingv1.Ingress{}
			if err := cl.Get(ctx, types.NamespacedName{Name: "svc", Namespace: "default"}, servingIng); err != nil {
				t.Fatalf("get serving Ingress: %v", err)
			}
			wantServingPrefix := "default-svc-https@kubernetescrd,default-svc-ip-allow@kubernetescrd,default-svc-ip-allow-env@kubernetescrd,default-svc-ip-allow-ws@kubernetescrd,"
			if got := servingIng.Annotations[traefikRouterMiddlewaresAnnotation]; !strings.HasPrefix(got, wantServingPrefix) {
				t.Fatalf("serving Ingress middlewares = %q, want prefix %q", got, wantServingPrefix)
			}

			// Phase 2: remove all inbound IP rules and one redirect pair.
			// Interceptor proves Ingress refs are removed before any Middleware CR delete.
			app.Spec.SetIPAllowListEntries(nil)
			app.Spec.EnvironmentIPAllowList = nil
			app.Spec.WorkspaceIPAllowList = nil
			app.Spec.HostRedirects = map[string]string{"www.example.com": "example.com"}
			hosts = []string{"svc.onbex.co", "example.com", "www.example.com"}
			for range 2 {
				if err := tc.reconcile(ctx, r, app, hosts); err != nil {
					t.Fatalf("reconcile phase 2: %v", err)
				}
				passReadGrace(r)
			}
			if writes.orderErr != nil {
				t.Fatal(writes.orderErr)
			}
			if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("svc"), Namespace: "default"}, redirectIng); err != nil {
				t.Fatalf("get redirect Ingress after clear: %v", err)
			}
			wantCleared := "default-svc-host-redirects@kubernetescrd"
			if got := redirectIng.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantCleared {
				t.Fatalf("cleared redirect Ingress middlewares = %q, want %q", got, wantCleared)
			}
			for _, mwName := range []string{"svc-ip-allow", "svc-ip-allow-env", "svc-ip-allow-ws"} {
				mw := &unstructured.Unstructured{}
				mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
				if err := cl.Get(ctx, types.NamespacedName{Name: mwName, Namespace: "default"}, mw); !apierrors.IsNotFound(err) {
					t.Errorf("Middleware %q should be deleted after rule removal, got %v", mwName, err)
				}
			}
			if len(writes.deleted) < 3 {
				t.Fatalf("expected 3 middleware deletions observed by interceptor, got %v", writes.deleted)
			}
		})
	}
}

// middlewareWrites records the Middlewares a test's client creates and
// deletes, and a delete of one that an Ingress still names.
type middlewareWrites struct {
	created, deleted []string
	orderErr         error
}

func (w *middlewareWrites) funcs() interceptor.Funcs {
	return interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if obj.GetObjectKind().GroupVersionKind() == traefikHTTPMiddlewareGVK {
				w.created = append(w.created, obj.GetName())
			}
			return c.Create(ctx, obj, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if obj.GetObjectKind().GroupVersionKind() == traefikHTTPMiddlewareGVK {
				w.deleted = append(w.deleted, obj.GetName())
				ingresses := &networkingv1.IngressList{}
				if err := c.List(ctx, ingresses, client.InNamespace(obj.GetNamespace())); err != nil {
					return err
				}
				for _, ing := range ingresses.Items {
					if strings.Contains(ing.Annotations[traefikRouterMiddlewaresAnnotation], traefikMiddlewareRef(obj.GetNamespace(), obj.GetName())) {
						w.orderErr = apierrors.NewBadRequest("middleware " + obj.GetName() + " deleted while still referenced by Ingress " + ing.Name)
					}
				}
			}
			return c.Delete(ctx, obj, opts...)
		},
	}
}

// A static site's serving and redirect Ingresses name the same IP rules while
// it is suspended as while it runs, whichever backend answers for it, and
// follow a change to them. A suspend and a resume create no Middleware, which
// Traefik could read after the Ingress that names it.
func TestSuspendedStaticSiteKeepsItsIPRules(t *testing.T) {
	for _, tc := range []struct {
		name, activator, suspendedBackend string
	}{
		{"activator", "bex-activator", activatorAliasName("svc")},
		{"no activator", "", staticServerAliasName("svc")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			scheme := newHostRedirectScheme()
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "svc", Namespace: "default"},
				Spec: appv1alpha1.AppSpec{
					Type:                   appv1alpha1.TypeStaticSite,
					Expose:                 true,
					Hosts:                  []string{"example.com", "www.example.com"},
					HostRedirects:          map[string]string{"www.example.com": "example.com"},
					IPAllowListEntries:     []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}},
					EnvironmentIPAllowList: []string{"198.51.100.0/24"},
					WorkspaceIPAllowList:   []string{"192.0.2.0/24"},
				},
			}
			writes := &middlewareWrites{}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithInterceptorFuncs(writes.funcs()).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true,
				StaticServerService: "bex-static-server", StaticServerPort: 8080,
				ActivatorService: tc.activator, ActivatorPort: 8888,
			}
			converge := func(step, backend string, ipRules []string, marker ...string) {
				t.Helper()
				if reason, err := r.convergeStaticRouting(ctx, app, []string{"svc.onbex.co", "example.com", "www.example.com"}); err != nil {
					t.Fatalf("%s: %s: %v", step, reason, err)
				}
				for name, chain := range map[string][]string{
					"svc":                          slices.Concat([]string{"svc-https"}, ipRules, marker),
					hostRedirectIngressName("svc"): slices.Concat(ipRules, []string{"svc-host-redirects"}),
				} {
					ing := &networkingv1.Ingress{}
					if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, ing); err != nil {
						t.Fatalf("%s: get Ingress %s: %v", step, name, err)
					}
					if got := ing.Spec.Rules[0].HTTP.Paths[0].Backend.Service.Name; got != backend {
						t.Errorf("%s: Ingress %s leads to %q, want %q", step, name, got, backend)
					}
					for i := range chain {
						chain[i] = traefikMiddlewareRef("default", chain[i])
					}
					if got, want := ing.Annotations[traefikRouterMiddlewaresAnnotation], strings.Join(chain, ","); got != want {
						t.Errorf("%s: Ingress %s middlewares = %q, want %q", step, name, got, want)
					}
				}
			}
			converge("running", staticServerAliasName("svc"), []string{"svc-ip-allow", "svc-ip-allow-env", "svc-ip-allow-ws"}, "svc-static-site")

			writes.created = nil
			app.Spec.Suspended = true
			converge("suspended", tc.suspendedBackend, []string{"svc-ip-allow", "svc-ip-allow-env", "svc-ip-allow-ws"})
			app.Spec.EnvironmentIPAllowList = nil
			for range 2 {
				converge("rule cleared while suspended", tc.suspendedBackend, []string{"svc-ip-allow", "svc-ip-allow-ws"})
				passReadGrace(r)
			}
			if want := []string{"svc-ip-allow-env"}; !slices.Equal(writes.deleted, want) {
				t.Errorf("Middlewares deleted = %v, want %v", writes.deleted, want)
			}
			if writes.orderErr != nil {
				t.Error(writes.orderErr)
			}
			app.Spec.Suspended = false
			converge("resumed", staticServerAliasName("svc"), []string{"svc-ip-allow", "svc-ip-allow-ws"}, "svc-static-site")
			if len(writes.created) != 0 {
				t.Errorf("Middlewares created by a suspend and a resume = %v, want none", writes.created)
			}
		})
	}
}

func TestRedirectRegexPreservesPathAndQueryCapture(t *testing.T) {
	spec := redirectRegexHTTPMiddlewareSpec("www.example.com", "example.com")
	redirect := spec["redirectRegex"].(map[string]any)
	rx := regexp.MustCompile(redirect["regex"].(string))
	replacement := redirect["replacement"].(string)

	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{
			name: "lowercase deep path and percent-encoded query",
			in:   "https://www.example.com/a/b?x=one%20two&y=3",
			want: "https://example.com/a/b?x=one%20two&y=3",
		},
		{
			name: "uppercase host preserves path and query casing",
			in:   "https://WWW.EXAMPLE.COM/Foo/Bar?Key=One%20Two&y=3",
			want: "https://example.com/Foo/Bar?Key=One%20Two&y=3",
		},
		{
			name: "mixed-case scheme and host",
			in:   "HtTp://WwW.ExAmPlE.CoM/CasePath?A=B",
			want: "https://example.com/CasePath?A=B",
		},
		{
			name: "explicit https port 443",
			in:   "https://www.example.com:443/a/b?x=one%20two",
			want: "https://example.com/a/b?x=one%20two",
		},
		{
			name: "explicit http port 80 with uppercase host",
			in:   "http://WWW.EXAMPLE.COM:80/a/b?x=1",
			want: "https://example.com/a/b?x=1",
		},
		{
			name: "root slash",
			in:   "https://www.example.com/",
			want: "https://example.com/",
		},
		{
			name: "bare host without trailing slash",
			in:   "https://www.example.com",
			want: "https://example.com/",
		},
		{
			name: "bare host with explicit port",
			in:   "https://WWW.EXAMPLE.COM:443",
			want: "https://example.com/",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !rx.MatchString(tc.in) {
				t.Fatalf("regex %q did not match %q", redirect["regex"], tc.in)
			}
			if got := rx.ReplaceAllString(tc.in, replacement); got != tc.want {
				t.Fatalf("redirect replacement(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	for _, nonMatch := range []string{
		"https://www.example.com.evil.com/a",
		"https://www.example.com-evil.com/a",
		"https://example.com/a",
		"https://www.example.com:443foo/a",
	} {
		if rx.MatchString(nonMatch) {
			t.Errorf("regex %q unexpectedly matched foreign host %q", redirect["regex"], nonMatch)
		}
	}
}

// w4/m966, w4/846: with the HTTPS redirect on, the redirect Ingress names
// the edge plugin's redirect for every sibling and no RedirectRegex, so a
// plain-HTTP request goes to HTTPS on its own host and an HTTPS one to the
// canonical host with Render's codes. An App the operator wrote with the
// RedirectRegex fallback loses it, and each RedirectRegex goes only once the
// Ingress no longer names it. The serving Ingress never names the plugin's.
// It follows the pairs, and goes when the redirect is turned off, leaving
// the RedirectRegex alone, or when the last pair goes.
func TestHostRedirectsLeadWithThePluginRedirect(t *testing.T) {
	ctx := context.Background()
	scheme := newHostRedirectScheme()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "svc", Namespace: "default"},
		Spec: appv1alpha1.AppSpec{HostRedirects: map[string]string{
			"www.example.com": "example.com", "example.org": "www.example.org",
		}},
	}
	ref := func(name string) string { return "default-" + name + "@kubernetescrd" }
	// The operator before w4/846 chained a RedirectRegex per sibling behind
	// the plugin's redirect.
	objects := make([]client.Object, 0, len(app.Spec.HostRedirects)+2)
	for source, target := range app.Spec.HostRedirects {
		mw := &unstructured.Unstructured{}
		mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		mw.SetName(hostRedirectResourceName("svc", source))
		mw.SetNamespace("default")
		mw.SetLabels(map[string]string{labelHostRedirectOwner: "svc"})
		mw.Object["spec"] = redirectRegexHTTPMiddlewareSpec(source, target)
		objects = append(objects, mw)
	}
	before := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{
		Name: hostRedirectIngressName("svc"), Namespace: "default",
		Labels: map[string]string{labelHostRedirectOwner: "svc"},
		Annotations: map[string]string{traefikRouterMiddlewaresAnnotation: strings.Join([]string{
			ref("svc-host-redirects"),
			ref(hostRedirectResourceName("svc", "example.org")),
			ref(hostRedirectResourceName("svc", "www.example.com")),
		}, ",")},
	}}
	var deleteOrderErr error
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(objects, app, before)...).WithInterceptorFuncs(interceptor.Funcs{
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if obj.GetObjectKind().GroupVersionKind() == traefikHTTPMiddlewareGVK {
				ing := &networkingv1.Ingress{}
				if err := c.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("svc"), Namespace: "default"}, ing); err == nil &&
					strings.Contains(ing.Annotations[traefikRouterMiddlewaresAnnotation], traefikMiddlewareRef("default", obj.GetName())) {
					deleteOrderErr = apierrors.NewBadRequest("middleware " + obj.GetName() + " deleted while the redirect Ingress still names it")
				}
			}
			return c.Delete(ctx, obj, opts...)
		},
	}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true}
	hosts := []string{"svc.onbex.co", "example.com", "www.example.com", "www.example.org", "example.org"}
	owned := func(t *testing.T) []string {
		t.Helper()
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(schema.GroupVersionKind{Group: traefikHTTPMiddlewareGVK.Group, Version: traefikHTTPMiddlewareGVK.Version, Kind: "MiddlewareList"})
		if err := cl.List(ctx, list, client.InNamespace("default"), client.MatchingLabels{labelHostRedirectOwner: "svc"}); err != nil {
			t.Fatalf("list redirect Middlewares: %v", err)
		}
		names := make([]string, 0, len(list.Items))
		for _, item := range list.Items {
			names = append(names, item.GetName())
		}
		slices.Sort(names)
		return names
	}
	chain := func(t *testing.T, ingress string) string {
		t.Helper()
		ing := &networkingv1.Ingress{}
		if err := cl.Get(ctx, types.NamespacedName{Name: ingress, Namespace: "default"}, ing); err != nil {
			t.Fatalf("get Ingress %s: %v", ingress, err)
		}
		return ing.Annotations[traefikRouterMiddlewaresAnnotation]
	}
	plugin := func(t *testing.T) (map[string]any, error) {
		t.Helper()
		mw := &unstructured.Unstructured{}
		mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		if err := cl.Get(ctx, types.NamespacedName{Name: "svc-host-redirects", Namespace: "default"}, mw); err != nil {
			return nil, err
		}
		if mw.GetLabels()[labelHostRedirectOwner] != "svc" {
			t.Errorf("plugin Middleware labels = %v, want the host-redirect owner", mw.GetLabels())
		}
		config, _, _ := unstructured.NestedMap(mw.Object, "spec", traefikPluginKey, clientIPHeadersPluginKey)
		return config, nil
	}

	if err := r.reconcileIngress(ctx, app, hosts, "svc", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if got := chain(t, hostRedirectIngressName("svc")); got != ref("svc-host-redirects") {
		t.Fatalf("redirect Ingress middlewares = %q, want the plugin's redirect alone", got)
	}
	if got := owned(t); !reflect.DeepEqual(got, []string{"svc-host-redirects"}) {
		t.Fatalf("redirect Middlewares = %v, want the plugin's alone, the RedirectRegex fallbacks deleted", got)
	}
	if deleteOrderErr != nil {
		t.Fatal(deleteOrderErr)
	}
	if got := chain(t, "svc"); got != ref("svc-https") {
		t.Fatalf("serving Ingress middlewares = %q, want only the serving redirect", got)
	}
	config, err := plugin(t)
	if err != nil {
		t.Fatalf("get plugin Middleware: %v", err)
	}
	wantConfig := map[string]any{"httpsRedirect": true, "redirectHosts": map[string]any{"www.example.com": "example.com", "example.org": "www.example.org"}}
	if !reflect.DeepEqual(config, wantConfig) {
		t.Fatalf("plugin config = %v, want %v", config, wantConfig)
	}

	// One pair made explicit: the plugin names only the other.
	app.Spec.HostRedirects = map[string]string{"www.example.com": "example.com"}
	if err := r.reconcileIngress(ctx, app, hosts, "svc", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if config, err = plugin(t); err != nil || !reflect.DeepEqual(config["redirectHosts"], map[string]any{"www.example.com": "example.com"}) {
		t.Fatalf("plugin config after one pair went = %v (%v), want only www.example.com", config, err)
	}

	// BEX_HTTPS_REDIRECT=false: a cluster that may not load the plugin keeps
	// the RedirectRegex alone.
	r.HTTPSRedirect = false
	if err := r.reconcileIngress(ctx, app, hosts, "svc", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if got := chain(t, hostRedirectIngressName("svc")); got != ref(hostRedirectResourceName("svc", "www.example.com")) {
		t.Fatalf("redirect Ingress middlewares with the redirect off = %q, want the RedirectRegex alone", got)
	}
	if _, err := plugin(t); !apierrors.IsNotFound(err) {
		t.Fatalf("plugin Middleware with the redirect off: %v, want it deleted", err)
	}

	r.HTTPSRedirect = true
	if err := r.reconcileIngress(ctx, app, hosts, "svc", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if got := owned(t); !reflect.DeepEqual(got, []string{"svc-host-redirects"}) {
		t.Fatalf("redirect Middlewares with the redirect back on = %v, want the plugin's alone", got)
	}
	app.Spec.HostRedirects = nil
	if err := r.reconcileIngress(ctx, app, hosts, "svc", 3000, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin(t); !apierrors.IsNotFound(err) {
		t.Fatalf("plugin Middleware with no pair left: %v, want it deleted", err)
	}
	if deleteOrderErr != nil {
		t.Fatal(deleteOrderErr)
	}
}
