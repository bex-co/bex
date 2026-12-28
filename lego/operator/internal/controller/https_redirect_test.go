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
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m118: Render redirects every HTTP request to HTTPS. A web service's
// Ingress leads its middleware chain with an owned instance of the edge
// plugin's redirect, which sends Render's codes (w8/357) — Traefik applies
// the chain to the plain-HTTP router and its TLS sibling alike, and passes a
// request already on https through. A cluster that turns the redirect off
// (BEX_HTTPS_REDIRECT=false) loses the middleware.
func TestWebServiceIngressRedirectsHTTPToHTTPS(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("plain", nil, appv1alpha1.TypeWebService)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "plain", Namespace: "default"}
	pass := func() {
		t.Helper()
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
	redirect := func() (*unstructured.Unstructured, error) {
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		return o, cl.Get(ctx, types.NamespacedName{Name: "plain-https", Namespace: "default"}, o)
	}
	chain := func() string {
		t.Helper()
		ing := &networkingv1.Ingress{}
		if err := cl.Get(ctx, nn, ing); err != nil {
			t.Fatalf("Ingress: %v", err)
		}
		return ing.Annotations[traefikRouterMiddlewaresAnnotation]
	}

	pass()
	pass()
	mw, err := redirect()
	if err != nil {
		t.Fatalf("the HTTPS redirect middleware was not created: %v", err)
	}
	if spec, _, _ := unstructured.NestedMap(mw.Object, "spec"); !reflect.DeepEqual(spec, map[string]any{
		"plugin": map[string]any{"bexClientIPHeaders": map[string]any{"httpsRedirect": true, "workspace": "default"}},
	}) {
		t.Errorf("redirect spec = %v, want only the edge plugin's httpsRedirect instance, in the App's workspace", spec)
	}
	if owners := mw.GetOwnerReferences(); len(owners) != 1 || owners[0].Name != "plain" || owners[0].Controller == nil || !*owners[0].Controller {
		t.Errorf("owners = %+v, want the App as controller", owners)
	}
	if got := chain(); !strings.HasPrefix(got, "default-plain-https@kubernetescrd,") {
		t.Errorf("middleware chain = %q, want the redirect first", got)
	}

	r.HTTPSRedirect = false
	pass()
	if _, err := redirect(); !apierrors.IsNotFound(err) {
		t.Errorf("turned off, the redirect must go, got %v", err)
	}
	if got := chain(); strings.Contains(got, "-https@") {
		t.Errorf("turned off, the chain still redirects: %q", got)
	}
}

// The Ingress writer adds the redirect whatever chain its caller passes — the
// activator route of a hibernated service passes none — and a service that
// stops serving hosts drops the redirect with its Ingress.
func TestEveryAppIngressRedirectsAndDropsTheRedirectWithItsHosts(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("sleepy", nil, appv1alpha1.TypeWebService)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true}
	ctx := context.Background()
	hosts := []string{"sleepy.onbex.co"}

	if err := r.reconcileIngress(ctx, app, hosts, "activator", 8080, nil); err != nil {
		t.Fatal(err)
	}
	ing := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: "sleepy", Namespace: "default"}, ing); err != nil {
		t.Fatal(err)
	}
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != "default-sleepy-https@kubernetescrd" {
		t.Errorf("activator route chain = %q, want just the redirect", got)
	}

	if err := r.reconcileIngress(ctx, app, nil, "activator", 8080, nil); err != nil {
		t.Fatal(err)
	}
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "sleepy-https", Namespace: "default"}, o); !apierrors.IsNotFound(err) {
		t.Errorf("with no hosts the redirect must go, got %v", err)
	}
}

// w8/357: the RedirectScheme an earlier operator wrote, with or without its
// projection record, becomes the plugin instance alone. Traefik refuses a
// Middleware that names two kinds, which would take the App's routes down.
func TestAnEarlierRedirectSchemeBecomesThePluginRedirect(t *testing.T) {
	earlier := map[string]any{"redirectScheme": map[string]any{"scheme": "https", "permanent": true}}
	for _, projected := range []string{`{"redirectScheme":{"permanent":true,"scheme":"https"}}`, ""} {
		scheme := newIPAllowListScheme()
		app := appWithAllowList("web", nil, appv1alpha1.TypeWebService)
		mw := &unstructured.Unstructured{Object: map[string]any{"spec": earlier}}
		mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		mw.SetName("web-https")
		mw.SetNamespace("default")
		if projected != "" {
			mw.SetAnnotations(map[string]string{annotationProjectedSpec: projected})
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, mw).Build()
		r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true}
		ctx := context.Background()
		if err := r.reconcileIngress(ctx, app, []string{"web.onbex.co"}, "web", 8080, nil); err != nil {
			t.Fatal(err)
		}
		got := &unstructured.Unstructured{}
		got.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		if err := cl.Get(ctx, types.NamespacedName{Name: "web-https", Namespace: "default"}, got); err != nil {
			t.Fatal(err)
		}
		if spec, _, _ := unstructured.NestedMap(got.Object, "spec"); !reflect.DeepEqual(spec, inWorkspace(httpsRedirectSpec, "default")) {
			t.Errorf("projected %q: spec = %v, want only %v in workspace default", projected, spec, httpsRedirectSpec)
		}
	}
}

// w4/m703: a static site's redirect, on its static-server route or, while
// suspended, its activator route, is the plugin's static-site redirect, and
// the plain one an earlier operator wrote for it becomes that one. A web
// service's stays plain.
func TestAStaticSiteGetsTheStaticSiteRedirect(t *testing.T) {
	for _, tc := range []struct {
		typ, svc string
		want     map[string]any
	}{
		{appv1alpha1.TypeStaticSite, "bex-static-site", staticSiteRedirectSpec},
		{appv1alpha1.TypeStaticSite, "activator", staticSiteRedirectSpec},
		{appv1alpha1.TypeWebService, "site", httpsRedirectSpec},
	} {
		scheme := newIPAllowListScheme()
		app := appWithAllowList("site", nil, tc.typ)
		earlier := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
			"plugin": map[string]any{"bexClientIPHeaders": map[string]any{"httpsRedirect": true}},
		}}}
		earlier.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		earlier.SetName("site-https")
		earlier.SetNamespace("default")
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, earlier).Build()
		r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod", HTTPSRedirect: true}
		ctx := context.Background()
		if err := r.reconcileIngress(ctx, app, []string{"site.onbex.co"}, tc.svc, 8080, nil); err != nil {
			t.Fatal(err)
		}
		got := &unstructured.Unstructured{}
		got.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		if err := cl.Get(ctx, types.NamespacedName{Name: "site-https", Namespace: "default"}, got); err != nil {
			t.Fatal(err)
		}
		if spec, _, _ := unstructured.NestedMap(got.Object, "spec"); !reflect.DeepEqual(spec, inWorkspace(tc.want, "default")) {
			t.Errorf("%s behind %s: spec = %v, want %v in workspace default", tc.typ, tc.svc, spec, tc.want)
		}
	}
}

// w4/755, w9/147: every suspended static site and every suspended web service
// (owner or platform) drops Rndr-Id on HTTPS via dropRndrID on <app>-https and
// omits originServer so it carries no X-Render-Origin-Server, while any
// maintenance-mode service keeps Rndr-Id and originServer, and resume restores
// both.
func TestSuspendedRoutesSelectRndrIDAndOriginServer(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name             string
		typ              string
		suspended        bool
		maintenance      bool
		annotations      map[string]string
		wantRedirectSpec map[string]any
		wantOriginServer bool
	}{
		{
			name:             "running web service",
			typ:              appv1alpha1.TypeWebService,
			wantRedirectSpec: httpsRedirectSpec,
			wantOriginServer: true,
		},
		{
			name:             "owner-suspended web service",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			wantRedirectSpec: suspendedWebRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "owner-suspended web service with maintenance mode",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			maintenance:      true,
			wantRedirectSpec: httpsRedirectSpec,
			wantOriginServer: true,
		},
		{
			name:             "free-hours-suspended web service",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			annotations:      map[string]string{appv1alpha1.AnnotationFreeHoursSuspended: "2026-11"},
			wantRedirectSpec: suspendedWebRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "bandwidth-suspended web service",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			annotations:      map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"},
			wantRedirectSpec: suspendedWebRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "crashloop-suspended web service",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			annotations:      map[string]string{appv1alpha1.AnnotationCrashLoopSuspended: "2026-11-29T00:00:00Z"},
			wantRedirectSpec: suspendedWebRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "billing-enforcement-suspended web service",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			annotations:      map[string]string{appv1alpha1.AnnotationBillingEnforcement: "tea-1:3"},
			wantRedirectSpec: suspendedWebRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "platform-suspended web service with maintenance mode",
			typ:              appv1alpha1.TypeWebService,
			suspended:        true,
			maintenance:      true,
			annotations:      map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"},
			wantRedirectSpec: httpsRedirectSpec,
			wantOriginServer: true,
		},
		{
			name:             "running static site",
			typ:              appv1alpha1.TypeStaticSite,
			wantRedirectSpec: staticSiteRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "owner-suspended static site",
			typ:              appv1alpha1.TypeStaticSite,
			suspended:        true,
			wantRedirectSpec: suspendedStaticSiteRedirectSpec,
			wantOriginServer: false,
		},
		{
			name:             "platform-suspended static site",
			typ:              appv1alpha1.TypeStaticSite,
			suspended:        true,
			annotations:      map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"},
			wantRedirectSpec: suspendedStaticSiteRedirectSpec,
			wantOriginServer: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := newIPAllowListScheme()
			app := appWithAllowList("svc", nil, tc.typ)
			app.Spec.Suspended = tc.suspended
			app.Annotations = tc.annotations
			if tc.maintenance {
				app.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
				HTTPSRedirect: true, ActivatorService: "bex-activator", ActivatorPort: 8888,
				StaticServerService: "bex-static-server", StaticServerPort: 8080,
			}
			hosts := []string{"svc.onbex.co"}
			if tc.typ == appv1alpha1.TypeStaticSite {
				if reason, err := r.convergeStaticRouting(ctx, app, hosts); err != nil {
					t.Fatalf("convergeStaticRouting (%s): %v", reason, err)
				}
			} else {
				if reason, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, "svc", 8080); err != nil {
					t.Fatalf("reconcileIngressWithMiddlewares (%s): %v", reason, err)
				}
			}

			redir := &unstructured.Unstructured{}
			redir.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			if err := cl.Get(ctx, types.NamespacedName{Name: "svc-https", Namespace: "default"}, redir); err != nil {
				t.Fatalf("get redirect middleware: %v", err)
			}
			// The workspace takes the room the redirect's held bodies need (w37/m1148).
			if spec, _, _ := unstructured.NestedMap(redir.Object, "spec"); !reflect.DeepEqual(spec, inWorkspace(tc.wantRedirectSpec, "default")) {
				t.Errorf("redirect spec = %v, want %v in workspace default", spec, tc.wantRedirectSpec)
			}

			ing := &networkingv1.Ingress{}
			if err := cl.Get(ctx, types.NamespacedName{Name: "svc", Namespace: "default"}, ing); err != nil {
				t.Fatalf("get Ingress: %v", err)
			}
			chain := ing.Annotations[traefikRouterMiddlewaresAnnotation]
			hasOriginInChain := strings.Contains(chain, "default-svc-origin-server@kubernetescrd")
			if hasOriginInChain != tc.wantOriginServer {
				t.Errorf("Ingress chain = %q, want origin-server=%v", chain, tc.wantOriginServer)
			}

			origin := &unstructured.Unstructured{}
			origin.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			err := cl.Get(ctx, types.NamespacedName{Name: "svc-origin-server", Namespace: "default"}, origin)
			if static := tc.typ == appv1alpha1.TypeStaticSite; static && !apierrors.IsNotFound(err) {
				t.Errorf("a static site's origin-server middleware err = %v, want NotFound", err)
			} else if !static && err != nil {
				t.Errorf("origin-server middleware missing: %v", err)
			}
		})
	}
}

// w4/755, w9/147, w8-routine/542: a web service's route drops origin-server
// and compress while the service is suspended (owner or platform) and takes
// them back on resume. The Middlewares themselves stay throughout: Traefik
// answers 404 on a route that names one it has not read yet, so a resume that
// created it broke the host for a moment (w34-routine/657).
func TestSuspendedWebServiceTransitionRestoresItsChain(t *testing.T) {
	ctx := context.Background()
	scheme := newIPAllowListScheme()
	app := appWithAllowList("web", nil, appv1alpha1.TypeWebService)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
	r := &AppReconciler{
		Client: cl, Scheme: scheme, Mode: ModeKubernetes,
		BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
		HTTPSRedirect: true,
	}
	hosts := []string{"web.onbex.co"}
	assertState := func(wantRedirect map[string]any, serving bool) {
		t.Helper()
		if reason, err := r.reconcileIngressWithMiddlewares(ctx, app, hosts, "web", 8080); err != nil {
			t.Fatalf("reconcile (%s): %v", reason, err)
		}
		redir := &unstructured.Unstructured{}
		redir.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		if err := cl.Get(ctx, types.NamespacedName{Name: "web-https", Namespace: "default"}, redir); err != nil {
			t.Fatal(err)
		}
		if spec, _, _ := unstructured.NestedMap(redir.Object, "spec"); !reflect.DeepEqual(spec, inWorkspace(wantRedirect, "default")) {
			t.Fatalf("redirect spec = %v, want %v in workspace default", spec, wantRedirect)
		}
		for _, name := range []string{"web-origin-server", "web-compress"} {
			mw := &unstructured.Unstructured{}
			mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, mw); err != nil {
				t.Fatalf("%s missing: %v", name, err)
			}
		}
		ing := &networkingv1.Ingress{}
		if err := cl.Get(ctx, types.NamespacedName{Name: "web", Namespace: "default"}, ing); err != nil {
			t.Fatal(err)
		}
		chain := ing.Annotations[traefikRouterMiddlewaresAnnotation]
		if strings.Contains(chain, "default-web-origin-server@kubernetescrd") != serving ||
			strings.Contains(chain, "default-web-compress@kubernetescrd") != serving {
			t.Fatalf("Ingress chain = %q, want origin-server and compress=%v", chain, serving)
		}
	}

	assertState(httpsRedirectSpec, true)
	app.Spec.Suspended = true
	assertState(suspendedWebRedirectSpec, false)
	app.Spec.Suspended = false
	assertState(httpsRedirectSpec, true)
	app.Spec.Suspended = true
	app.Annotations = map[string]string{appv1alpha1.AnnotationFreeHoursSuspended: "2026-11"}
	assertState(suspendedWebRedirectSpec, false)
	app.Spec.Suspended = false
	app.Annotations = nil
	assertState(httpsRedirectSpec, true)
}

// w37/m1148: every App's redirect names its workspace, whose share of the
// edge pod's room the bodies it holds take; the shared specs stay as they
// are.
func TestRedirectNamesTheAppsWorkspace(t *testing.T) {
	for _, app := range []*appv1alpha1.App{
		{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-one"}, Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService}},
		{ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "tea-two"}, Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Suspended: true}},
	} {
		spec := httpsRedirectSpecFor(app)
		config := spec[traefikPluginKey].(map[string]any)[clientIPHeadersPluginKey].(map[string]any)
		if config["workspace"] != app.Namespace || config[pluginHTTPSRedirect] != true {
			t.Errorf("%s: redirect config %v, want httpsRedirect in workspace %s", app.Name, config, app.Namespace)
		}
	}
	for _, shared := range []map[string]any{httpsRedirectSpec, staticSiteRedirectSpec, suspendedWebRedirectSpec, suspendedStaticSiteRedirectSpec} {
		if _, named := shared[traefikPluginKey].(map[string]any)[clientIPHeadersPluginKey].(map[string]any)["workspace"]; named {
			t.Errorf("a shared redirect spec took a workspace: %v", shared)
		}
	}
}
