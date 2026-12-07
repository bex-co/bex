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
	"regexp"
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

func TestHostRedirectChainsInboundIPAllowListsBeforeRedirectRegex(t *testing.T) {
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
			var deleteOrderErr error
			deletedMiddlewares := []string{}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithInterceptorFuncs(interceptor.Funcs{
				Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					if obj.GetObjectKind().GroupVersionKind() == traefikHTTPMiddlewareGVK {
						mwRef := traefikMiddlewareRef(obj.GetNamespace(), obj.GetName())
						deletedMiddlewares = append(deletedMiddlewares, obj.GetName())
						for _, ingName := range []string{app.Name, hostRedirectIngressName(app.Name)} {
							ing := &networkingv1.Ingress{}
							if err := c.Get(ctx, types.NamespacedName{Name: ingName, Namespace: app.Namespace}, ing); err == nil {
								if strings.Contains(ing.Annotations[traefikRouterMiddlewaresAnnotation], mwRef) {
									deleteOrderErr = apierrors.NewBadRequest("middleware " + obj.GetName() + " deleted while still referenced by Ingress " + ingName)
								}
							}
						}
					}
					return c.Delete(ctx, obj, opts...)
				},
			}).Build()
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
				"default-svc-env-ip-allow@kubernetescrd",
				"default-svc-ws-ip-allow@kubernetescrd",
				"default-" + hostRedirectResourceName("svc", "www.alt.example.com") + "@kubernetescrd",
				"default-" + hostRedirectResourceName("svc", "www.example.com") + "@kubernetescrd",
			}, ",")
			if got := redirectIng.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantRedirectChain {
				t.Fatalf("redirect Ingress middlewares = %q, want %q", got, wantRedirectChain)
			}

			// Serving Ingress still leads with HTTPSRedirect followed by IP allowlists.
			servingIng := &networkingv1.Ingress{}
			if err := cl.Get(ctx, types.NamespacedName{Name: "svc", Namespace: "default"}, servingIng); err != nil {
				t.Fatalf("get serving Ingress: %v", err)
			}
			wantServingPrefix := "default-svc-https@kubernetescrd,default-svc-ip-allow@kubernetescrd,default-svc-env-ip-allow@kubernetescrd,default-svc-ws-ip-allow@kubernetescrd,"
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
			if err := tc.reconcile(ctx, r, app, hosts); err != nil {
				t.Fatalf("reconcile phase 2: %v", err)
			}
			if deleteOrderErr != nil {
				t.Fatal(deleteOrderErr)
			}
			if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("svc"), Namespace: "default"}, redirectIng); err != nil {
				t.Fatalf("get redirect Ingress after clear: %v", err)
			}
			wantCleared := "default-" + hostRedirectResourceName("svc", "www.example.com") + "@kubernetescrd"
			if got := redirectIng.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantCleared {
				t.Fatalf("cleared redirect Ingress middlewares = %q, want %q", got, wantCleared)
			}
			for _, mwName := range []string{"svc-ip-allow", "svc-env-ip-allow", "svc-ws-ip-allow", hostRedirectResourceName("svc", "www.alt.example.com")} {
				mw := &unstructured.Unstructured{}
				mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
				if err := cl.Get(ctx, types.NamespacedName{Name: mwName, Namespace: "default"}, mw); !apierrors.IsNotFound(err) {
					t.Errorf("Middleware %q should be deleted after rule removal, got %v", mwName, err)
				}
			}
			if len(deletedMiddlewares) < 4 {
				t.Fatalf("expected 4 middleware deletions observed by interceptor, got %v", deletedMiddlewares)
			}

			// Phase 3 (static site): suspending with active IP rules leaves no stale refs on redirect Ingress.
			if tc.appType == appv1alpha1.TypeStaticSite {
				app.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}}
				if err := tc.reconcile(ctx, r, app, hosts); err != nil {
					t.Fatalf("reconcile re-enable allowlist: %v", err)
				}
				app.Spec.Suspended = true
				if err := tc.reconcile(ctx, r, app, hosts); err != nil {
					t.Fatalf("reconcile suspended static site: %v", err)
				}
				if err := cl.Get(ctx, types.NamespacedName{Name: hostRedirectIngressName("svc"), Namespace: "default"}, redirectIng); err != nil {
					t.Fatalf("get suspended redirect Ingress: %v", err)
				}
				if got := redirectIng.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantCleared {
					t.Fatalf("suspended static redirect Ingress middlewares = %q, want %q", got, wantCleared)
				}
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
