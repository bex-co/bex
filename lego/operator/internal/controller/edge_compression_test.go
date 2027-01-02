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
	"cmp"
	"context"
	"mime"
	"os"
	"slices"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	networkingv1 "k8s.io/api/networking/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A public web service's route compresses its responses at the edge, as
// Render's load balancer does (w8/m83): one App-owned Traefik compress
// Middleware (gzip from 48 bytes, compressible types only, no event stream,
// each on the list of the server of Render's edge that encodes it, w8-routine/568)
// sits after the access layers and before the WebSocket meter. Unexposing the
// service removes it with its Ingress.
func TestWebServiceEdgeCompressionProjection(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("edge", nil, appv1alpha1.TypeWebService)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "edge", Namespace: "default"}
	middleware := func(name string) (*unstructured.Unstructured, error) {
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		return o, cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, o)
	}
	reconcileTwice(t, r, nn)

	mw, err := middleware("edge-compress")
	if err != nil {
		t.Fatalf("compress: %v", err)
	}
	if owners := mw.GetOwnerReferences(); len(owners) != 1 || owners[0].Name != "edge" || owners[0].Controller == nil || !*owners[0].Controller {
		t.Errorf("compress owners = %+v, want the App as controller", owners)
	}
	encodings, _, _ := unstructured.NestedStringSlice(mw.Object, "spec", "compress", "encodings")
	contentTypes, _, _ := unstructured.NestedStringSlice(mw.Object, "spec", "compress", "includedContentTypes")
	if !slices.Equal(encodings, []string{"gzip"}) {
		t.Errorf("compress encodings = %v, want gzip alone", encodings)
	}
	encoders := map[string]string{}
	for _, contentType := range contentTypes {
		mediaType, params, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != strings.ToLower(mediaType) {
			t.Fatalf("compress type %q: %v", contentType, err)
		}
		if _, listed := encoders[mediaType]; listed {
			t.Errorf("compress lists %s twice", mediaType)
		}
		encoders[mediaType] = cmp.Or(params["encoder"], "both")
	}
	for mediaType, want := range map[string]string{
		"text/html": "both", "application/json": "both", "image/svg+xml": "both", "text/markdown": "both",
		"text/csv": "proxy", "text/vtt": "proxy", "application/atom+xml": "proxy",
		"font/ttf": "cloudflare", "image/x-icon": "cloudflare", "application/vnd.api+json": "cloudflare", "application/xhtml+xml": "cloudflare",
		"application/ld+json": "cloudflare", "application/wasm": "cloudflare", "text/x-component": "cloudflare",
		"image/png": "", "font/woff": "", "font/woff2": "", "text/event-stream": "", "application/octet-stream": "",
		"application/problem+json": "", "application/graphql-response+json": "", "application/x-ndjson": "",
	} {
		if got := encoders[mediaType]; got != want {
			t.Errorf("compress has %s encoded by %q, want %q", mediaType, got, want)
		}
	}
	// w8/403: Render's 48-byte gzip floor, not Traefik's 1 KiB default.
	if floor, found, _ := unstructured.NestedInt64(mw.Object, "spec", "compress", "minResponseBodyBytes"); !found || floor != 48 {
		t.Errorf("compress minResponseBodyBytes = %d (set %v), want 48", floor, found)
	}

	ing := &networkingv1.Ingress{}
	if err := cl.Get(ctx, nn, ing); err != nil {
		t.Fatal(err)
	}
	want := "default-edge-compress@kubernetescrd,default-edge-ws-egress@kubernetescrd,default-edge-origin-server@kubernetescrd"
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != want {
		t.Fatalf("router middlewares = %q, want %q", got, want)
	}

	updateApp(t, cl, nn, func(a *appv1alpha1.App) { a.Spec.Expose = false })
	reconcileOnce(t, r, nn)
	if _, err := middleware("edge-compress"); !apierrors.IsNotFound(err) {
		t.Errorf("compress after unexposing: %v, want removed", err)
	}
}

// The actual-proxy gate runs the Traefik production runs: its image is the
// base values' `image` pin (w8/m145), so a Traefik bump cannot leave the
// gate measuring the previous release or build.
func TestEdgeTraefikImageIsTheDeployedPin(t *testing.T) {
	values, err := os.ReadFile("../../../../deploy/gitops/base/values/traefik.values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	registry, rest, _ := strings.Cut(edgeTraefikImage, "/")
	repository, tag, _ := strings.Cut(rest, ":")
	for _, line := range []string{"  registry: " + registry, "  repository: " + repository, "  tag: " + tag} {
		if !strings.Contains(string(values), "\n"+line+"\n") {
			t.Fatalf("edgeTraefikImage %q is not the image pinned in traefik.values.yaml: no %q", edgeTraefikImage, line)
		}
	}
}

// w8/321: a web service's route ends with the edge plugin's origin-server
// instance, which moves the app's Server header to X-Render-Origin-Server.
// A static site's route never carries one, as Render's static sites carry no
// such header.
func TestOriginServerMiddlewareIsWebServiceOnly(t *testing.T) {
	scheme := newIPAllowListScheme()
	web := appWithAllowList("osweb", nil, appv1alpha1.TypeWebService)
	static := appWithAllowList("osstatic", nil, appv1alpha1.TypeStaticSite)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(web, static).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	for _, app := range []*appv1alpha1.App{web, static} {
		if _, err := r.reconcileIngressWithMiddlewares(ctx, app, []string{app.Name + ".onbex.co"}, app.Name, 8080); err != nil {
			t.Fatalf("%s: %v", app.Name, err)
		}
	}
	mw := &unstructured.Unstructured{}
	mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "osweb-origin-server", Namespace: "default"}, mw); err != nil {
		t.Fatal(err)
	}
	enabled, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "originServer")
	if owners := mw.GetOwnerReferences(); !enabled || len(owners) != 1 || owners[0].Name != "osweb" {
		t.Fatalf("origin-server middleware = %v owners %+v, want the plugin's originServer instance owned by the App", mw.Object["spec"], owners)
	}
	if fallback, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "noDeploy"); !fallback {
		t.Fatal("direct web route lacks the no-endpoint fallback")
	}
	ing := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: "osweb", Namespace: "default"}, ing); err != nil {
		t.Fatal(err)
	}
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; !strings.HasSuffix(got, ",default-osweb-origin-server@kubernetescrd") {
		t.Fatalf("web service middlewares = %q, want the origin-server instance last", got)
	}
	if _, err := r.reconcileIngressWithMiddlewares(ctx, web, []string{"osweb.onbex.co"}, "activator", 8888); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "osweb-origin-server", Namespace: "default"}, mw); err != nil {
		t.Fatal(err)
	}
	if fallback, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "noDeploy"); !fallback {
		t.Fatal("switching to the activator dropped the fallback while Traefik can still use the direct Ingress")
	}
	// w8-routine/m1006: the plugin gives the service's pages early hints on its
	// own routes, the edge cache's among them, and none on a maintenance page's.
	for _, route := range []struct {
		svc                             string
		maintenance, noDeploy, hasCache bool
	}{
		{edgeCacheTierName(web.Name), false, false, true},
		{"maintenance", true, false, false},
		{web.Name, false, true, false},
	} {
		web.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: route.maintenance}
		if _, err := r.reconcileIngressWithMiddlewares(ctx, web, []string{"osweb.onbex.co"}, route.svc, 8080); err != nil {
			t.Fatal(err)
		}
		if err := cl.Get(ctx, types.NamespacedName{Name: "osweb-origin-server", Namespace: "default"}, mw); err != nil {
			t.Fatal(err)
		}
		noDeploy, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "noDeploy")
		hasCache, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "edgeCache")
		if noDeploy != route.noDeploy || hasCache != route.hasCache {
			t.Errorf("the route to %s: noDeploy %v, edgeCache %v, want %v, %v", route.svc, noDeploy, hasCache, route.noDeploy, route.hasCache)
		}
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "osstatic-origin-server", Namespace: "default"}, mw); !apierrors.IsNotFound(err) {
		t.Fatalf("static site origin-server middleware: %v, want none", err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "osstatic", Namespace: "default"}, ing); err != nil {
		t.Fatal(err)
	}
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; strings.Contains(got, "origin-server") {
		t.Fatalf("static site middlewares = %q, want no origin-server instance", got)
	}
}

// w8/363: a static site's route to the static server ends with the edge
// plugin's static-site instance, which marks a request whose client sent no
// Accept-Encoding. It follows the site's hosts, and a web service's route
// never carries one.
func TestStaticSiteMarkerMiddlewareIsStaticSiteOnly(t *testing.T) {
	scheme := newIPAllowListScheme()
	web := appWithAllowList("mkweb", nil, appv1alpha1.TypeWebService)
	static := appWithAllowList("mkstatic", []string{"203.0.113.0/24"}, appv1alpha1.TypeStaticSite)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(web, static).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co",
		ClusterIssuer: "letsencrypt-prod", StaticServerService: "bex-static-server", HTTPSRedirect: true}
	ctx := context.Background()
	if _, err := r.reconcileIngressWithMiddlewares(ctx, web, []string{"mkweb.onbex.co"}, "mkweb", 8080); err != nil {
		t.Fatal(err)
	}
	if reason, err := r.convergeStaticRouting(ctx, static, []string{"mkstatic.onbex.co"}); err != nil {
		t.Fatalf("%s: %v", reason, err)
	}
	mw := &unstructured.Unstructured{}
	mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	marker := types.NamespacedName{Name: "mkstatic-static-site", Namespace: "default"}
	if err := cl.Get(ctx, marker, mw); err != nil {
		t.Fatal(err)
	}
	enabled, _, _ := unstructured.NestedBool(mw.Object, "spec", "plugin", "bexClientIPHeaders", "staticSite")
	if owners := mw.GetOwnerReferences(); !enabled || len(owners) != 1 || owners[0].Name != "mkstatic" {
		t.Fatalf("static-site middleware = %v owners %+v, want the plugin's staticSite instance owned by the App", mw.Object["spec"], owners)
	}
	ing := &networkingv1.Ingress{}
	if err := cl.Get(ctx, types.NamespacedName{Name: "mkstatic", Namespace: "default"}, ing); err != nil {
		t.Fatal(err)
	}
	want := "default-mkstatic-https@kubernetescrd,default-mkstatic-ip-allow@kubernetescrd,default-mkstatic-static-site@kubernetescrd"
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != want {
		t.Fatalf("static site middlewares = %q, want %q", got, want)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "mkweb-static-site", Namespace: "default"}, mw); !apierrors.IsNotFound(err) {
		t.Fatalf("web service static-site middleware: %v, want none", err)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "mkweb", Namespace: "default"}, ing); err != nil {
		t.Fatal(err)
	}
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; strings.Contains(got, "static-site") {
		t.Fatalf("web service middlewares = %q, want no static-site instance", got)
	}
	for range 2 {
		if _, err := r.convergeStaticRouting(ctx, static, nil); err != nil {
			t.Fatal(err)
		}
		passReadGrace(r)
	}
	if err := cl.Get(ctx, marker, mw); !apierrors.IsNotFound(err) {
		t.Fatalf("static-site middleware with no hosts: %v, want it removed", err)
	}
}
