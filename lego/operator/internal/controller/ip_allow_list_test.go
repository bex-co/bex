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

// ip_allow_list_test.go pins the HTTP-layer ipAllowList middleware contract
// (w7/m32) for web_service and static_site Apps using a fake client (no envtest
// — the Traefik CRDs are not installed in the envtest environment, just as they
// aren't in TestKeyValueIPAllowListProjection). Covers: middleware creation with
// correct CIDRs, Ingress annotation wiring, middleware deletion on clear, and
// no-op for types without a public Ingress.

import (
	"context"
	"testing"
	"time"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// appWithAllowList builds a minimal web_service App CR for a fake-client
// middleware test.
func appWithAllowList(name string, cidrs []string, typ string) *appv1alpha1.App {
	entries := make([]appv1alpha1.IPAllowEntry, len(cidrs))
	for i, cidr := range cidrs {
		entries[i] = appv1alpha1.IPAllowEntry{CIDR: cidr, Description: "entry description"}
	}
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: appv1alpha1.AppSpec{
			Type:               typ,
			Image:              "nginx:v1",
			Expose:             typ == appv1alpha1.TypeWebService || typ == appv1alpha1.TypeStaticSite,
			IPAllowListEntries: entries,
		},
	}
}

// newIPAllowListScheme registers the minimal types needed for a fake client
// to handle HTTP Middleware + Ingress writes (no envtest, no Traefik CRDs
// installed — only the runtime.Scheme registration matters here).
func newIPAllowListScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(traefikHTTPMiddlewareGVK, &unstructured.Unstructured{})
	return scheme
}

// TestWebServiceIPAllowListMiddlewareProjection drives the full reconcile for a
// web_service App with an ipAllowList: middleware is created with the correct
// sourceRange, the Ingress carries both independent middlewares, and clearing
// the list removes only the allowlist while WebSocket accounting remains.
func TestWebServiceIPAllowListMiddlewareProjection(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("ws-acl", []string{"203.0.113.0/24", "10.0.0.0/8"}, appv1alpha1.TypeWebService)
	app.Labels = map[string]string{labelAppID: "srv-ws-acl"}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{
		Client: cl, Scheme: scheme, Mode: ModeKubernetes,
		BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
	}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "ws-acl", Namespace: "default"}
	mwNN := types.NamespacedName{Name: "ws-acl-ip-allow", Namespace: "default"}
	wsMWNN := types.NamespacedName{Name: "ws-acl-ws-egress", Namespace: "default"}
	ingressNN := types.NamespacedName{Name: "ws-acl", Namespace: "default"}

	reconcile1 := func() {
		t.Helper()
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
	getMW := func() (*unstructured.Unstructured, error) {
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		return o, cl.Get(ctx, mwNN, o)
	}
	getIngress := func() (*networkingv1.Ingress, error) {
		ing := &networkingv1.Ingress{}
		return ing, cl.Get(ctx, ingressNN, ing)
	}

	// --- allowlist set ---
	// Pass 1: adds the finalizer. Pass 2: reconcileKubernetes runs and creates the Middleware.
	reconcile1()
	reconcile1()

	mw, err := getMW()
	if err != nil {
		t.Fatalf("Middleware not created: %v", err)
	}
	ranges, _, _ := unstructured.NestedSlice(mw.Object, "spec", "ipAllowList", "sourceRange")
	if len(ranges) != 2 || ranges[0] != "203.0.113.0/24" || ranges[1] != "10.0.0.0/8" {
		t.Fatalf("Middleware.spec.ipAllowList.sourceRange = %v, want [203.0.113.0/24 10.0.0.0/8]", ranges)
	}
	wsMW := &unstructured.Unstructured{}
	wsMW.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(ctx, wsMWNN, wsMW); err != nil {
		t.Fatalf("WebSocket meter Middleware not created: %v", err)
	}
	plugin, found, err := unstructured.NestedMap(wsMW.Object, "spec", "plugin", "bexWebsocketEgress")
	if err != nil || !found {
		t.Fatalf("WebSocket meter plugin spec missing: found=%v err=%v object=%v", found, err, wsMW.Object)
	}
	if plugin["appId"] != "srv-ws-acl" || plugin["metricsAddr"] != ":9101" {
		t.Fatalf("WebSocket meter plugin = %#v, want stable app id and :9101", plugin)
	}

	ing, err := getIngress()
	if err != nil {
		t.Fatalf("Ingress not created: %v", err)
	}
	wantAnnotation := "default-ws-acl-ip-allow@kubernetescrd,default-ws-acl-compress@kubernetescrd,default-ws-acl-ws-egress@kubernetescrd,default-ws-acl-origin-server@kubernetescrd"
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != wantAnnotation {
		t.Fatalf("Ingress annotation %s = %q, want %q", traefikRouterMiddlewaresAnnotation, got, wantAnnotation)
	}

	// --- clear the allowlist ---
	if err := cl.Get(ctx, nn, app); err != nil {
		t.Fatalf("get app: %v", err)
	}
	app.Spec.SetIPAllowListEntries(nil)
	if err := cl.Update(ctx, app); err != nil {
		t.Fatalf("clear allowlist: %v", err)
	}
	reconcile1()
	passReadGrace(r)
	reconcile1()

	if _, err := getMW(); !apierrors.IsNotFound(err) {
		t.Fatalf("Middleware must be deleted when allowlist is empty, got %v", err)
	}
	ing, err = getIngress()
	if err != nil {
		t.Fatalf("Ingress must survive after allowlist is cleared: %v", err)
	}
	if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != "default-ws-acl-compress@kubernetescrd,default-ws-acl-ws-egress@kubernetescrd,default-ws-acl-origin-server@kubernetescrd" {
		t.Fatalf("Ingress must retain compression and WebSocket accounting after allowlist clear: %v", ing.Annotations)
	}
}

// TestStaticSiteIPAllowListMiddlewareProjection verifies that
// reconcileIPAllowListMiddleware — the same function called for both
// reconcileKubernetes and reconcileStaticSite — creates and removes the HTTP
// Middleware for a static_site App. The full reconcileStaticSite path is tested
// in the envtest Ginkgo suite; here we drive the shared reconcile primitive
// directly to avoid the S3 dependency that would abort reconcileStaticSite
// before reaching the middleware step.
func TestStaticSiteIPAllowListMiddlewareProjection(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("site-acl", []string{"203.0.113.0/24"}, appv1alpha1.TypeStaticSite)
	app.Spec.PublishPath = "dist"
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{
		Client: cl, Scheme: scheme, Mode: ModeKubernetes,
		BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
	}
	ctx := context.Background()
	mwNN := types.NamespacedName{Name: "site-acl-ip-allow", Namespace: "default"}

	getMW := func() (*unstructured.Unstructured, error) {
		o := &unstructured.Unstructured{}
		o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
		return o, cl.Get(ctx, mwNN, o)
	}

	// Phase 1: allowlist set → middleware created.
	mwNames, err := r.reconcileIPAllowListMiddleware(ctx, app)
	if err != nil {
		t.Fatalf("reconcileIPAllowListMiddleware: %v", err)
	}
	if len(mwNames) != 1 || mwNames[0] != "site-acl-ip-allow" {
		t.Fatalf("mwNames = %v, want [site-acl-ip-allow]", mwNames)
	}
	mw, err := getMW()
	if err != nil {
		t.Fatalf("Middleware not created for static_site: %v", err)
	}
	ranges, _, _ := unstructured.NestedSlice(mw.Object, "spec", "ipAllowList", "sourceRange")
	if len(ranges) != 1 || ranges[0] != "203.0.113.0/24" {
		t.Fatalf("Middleware.spec.ipAllowList.sourceRange = %v, want [203.0.113.0/24]", ranges)
	}

	// Phase 2: clear → middleware removed and no names remain.
	app.Spec.SetIPAllowListEntries(nil)
	for range 2 {
		mwNames, err = r.reconcileIPAllowListMiddleware(ctx, app)
		if err != nil {
			t.Fatalf("reconcileIPAllowListMiddleware(clear): %v", err)
		}
		if len(mwNames) != 0 {
			t.Fatalf("cleared mwNames = %v, want empty", mwNames)
		}
		passReadGrace(r)
	}
	if _, err := getMW(); !apierrors.IsNotFound(err) {
		t.Fatalf("Middleware must be deleted when allowlist is empty for static_site, got %v", err)
	}
}

// TestLegacyFlatServiceIPAllowListStillProjects proves a pre-w9/m56 App that
// has only spec.ipAllowList continues to enforce exactly the stored CIDRs.
func TestLegacyFlatServiceIPAllowListStillProjects(t *testing.T) {
	scheme := newIPAllowListScheme()
	app := appWithAllowList("legacy-acl", nil, appv1alpha1.TypeWebService)
	app.Spec.IPAllowList = []string{"192.0.2.0/24"}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes}

	names, err := r.reconcileIPAllowListMiddleware(context.Background(), app)
	if err != nil {
		t.Fatalf("reconcile legacy allowlist: %v", err)
	}
	if len(names) != 1 || names[0] != "legacy-acl-ip-allow" {
		t.Fatalf("middleware names = %v, want [legacy-acl-ip-allow]", names)
	}
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(context.Background(), types.NamespacedName{Name: names[0], Namespace: "default"}, o); err != nil {
		t.Fatalf("get legacy middleware: %v", err)
	}
	ranges, _, _ := unstructured.NestedSlice(o.Object, "spec", "ipAllowList", "sourceRange")
	if len(ranges) != 1 || ranges[0] != "192.0.2.0/24" {
		t.Fatalf("legacy middleware ranges = %v, want [192.0.2.0/24]", ranges)
	}
}

// TestBlockedServiceProjectsTheDenyAllRange is the operator's half of w8/m157.
// bex-api saves an explicitly empty inbound list as the single range no
// source matches (Render: "If you delete all rules, Render blocks all inbound
// traffic"), because the spec cannot tell an empty list from an absent one.
// The operator must enforce it like any stored rule: a middleware with that
// range, chained on the Ingress. An absent list still means no middleware.
func TestBlockedServiceProjectsTheDenyAllRange(t *testing.T) {
	const denyAll = "255.255.255.255/32" // bex-api's core.DenyAllCIDR
	scheme := newIPAllowListScheme()
	app := appWithAllowList("blocked", nil, appv1alpha1.TypeWebService)
	app.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: denyAll}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes}

	names, err := r.reconcileIPAllowListMiddleware(context.Background(), app)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(names) != 1 || names[0] != "blocked-ip-allow" {
		t.Fatalf("middleware names = %v, want [blocked-ip-allow]", names)
	}
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
	if err := cl.Get(context.Background(), types.NamespacedName{Name: names[0], Namespace: "default"}, o); err != nil {
		t.Fatalf("get middleware: %v", err)
	}
	ranges, _, _ := unstructured.NestedSlice(o.Object, "spec", "ipAllowList", "sourceRange")
	if len(ranges) != 1 || ranges[0] != denyAll {
		t.Fatalf("middleware ranges = %v, want [%s]", ranges, denyAll)
	}
}

// TestNonIngressTypesGetNoIPAllowListMiddleware proves that background_worker
// and cron_job (no public Ingress) never trigger the middleware reconcile —
// the ipAllowList field on their spec is accepted by the CRD but ignored at
// reconcile time.
func TestNonIngressTypesGetNoIPAllowListMiddleware(t *testing.T) {
	for _, typ := range []string{
		appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob,
	} {
		t.Run(typ, func(t *testing.T) {
			scheme := newIPAllowListScheme()
			app := appWithAllowList("no-ingress", []string{"203.0.113.0/24"}, typ)
			if typ == appv1alpha1.TypeCronJob {
				app.Spec.Schedule = "0 * * * *"
			}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			}
			ctx := context.Background()
			nn := types.NamespacedName{Name: "no-ingress", Namespace: "default"}
			mwNN := types.NamespacedName{Name: "no-ingress-ip-allow", Namespace: "default"}

			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
				t.Fatalf("reconcile: %v", err)
			}

			o := &unstructured.Unstructured{}
			o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			if err := cl.Get(ctx, mwNN, o); !apierrors.IsNotFound(err) {
				t.Fatalf("%s with ipAllowList must not create an HTTP Middleware (no public Ingress): got %v", typ, err)
			}
		})
	}
}

// TestIneligibleTypesOwnNoLayerMiddleware pins w9/m388's eligibility rule
// (Render: inbound IP rules cover web services, static sites and datastores,
// not private services, background workers or cron jobs). A projected
// environment or workspace layer on an ineligible App — the fan-outs may carry
// one — creates no Middleware, through the full reconcile and through the
// primitive, and a Middleware left behind from before is removed.
func TestIneligibleTypesOwnNoLayerMiddleware(t *testing.T) {
	for _, typ := range []string{
		appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob,
	} {
		t.Run(typ, func(t *testing.T) {
			scheme := newIPAllowListScheme()
			app := appWithAllowList("ineligible", []string{"203.0.113.0/24"}, typ)
			app.Spec.EnvironmentIPAllowList = []string{"198.51.100.0/24"}
			app.Spec.WorkspaceIPAllowList = []string{"192.0.2.0/24"}
			if typ == appv1alpha1.TypeCronJob {
				app.Spec.Schedule = "0 * * * *"
			}
			stale := &unstructured.Unstructured{}
			stale.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			stale.SetName("ineligible-ip-allow-ws")
			stale.SetNamespace("default")
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, stale).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			}
			ctx := context.Background()
			// Pass 1 adds the finalizer; pass 2 reconciles the workloads.
			for range 2 {
				if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: "ineligible", Namespace: "default"}}); err != nil {
					t.Fatalf("Reconcile: %v", err)
				}
			}
			for range 2 {
				names, err := r.reconcileIPAllowListMiddleware(ctx, app)
				if err != nil {
					t.Fatalf("reconcileIPAllowListMiddleware: %v", err)
				}
				if len(names) != 0 {
					t.Fatalf("%s chains middlewares %v; it has no Ingress to guard", typ, names)
				}
				passReadGrace(r)
			}
			for _, suffix := range []string{"-ip-allow", "-ip-allow-env", "-ip-allow-ws"} {
				o := &unstructured.Unstructured{}
				o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
				if err := cl.Get(ctx, types.NamespacedName{Name: "ineligible" + suffix, Namespace: "default"}, o); !apierrors.IsNotFound(err) {
					t.Errorf("%s owns Middleware ineligible%s (err %v); want none", typ, suffix, err)
				}
			}
		})
	}
}

// TestEnvironmentIPAllowListChaining pins w4/m28's layered composition: an App
// carrying BOTH its own ipAllowList and an environment-projected
// environmentIPAllowList renders two middlewares, and the Ingress annotation
// chains them (comma-joined — Traefik ANDs a chain, so a source must pass
// every layer: Render's every-applicable-rule intersection). Table-driven over
// the layer combinations.
func TestEnvironmentIPAllowListChaining(t *testing.T) {
	const tail = "default-chain-acl-compress@kubernetescrd,default-chain-acl-ws-egress@kubernetescrd,default-chain-acl-origin-server@kubernetescrd"
	cases := []struct {
		name         string
		own, env, ws []string
		wantAnnot    string
		wantOwnMW    bool
		wantEnvMW    bool
		wantWsMW     bool
	}{
		{"both layers chain", []string{"10.0.0.0/8"}, []string{"203.0.113.0/24"}, nil,
			"default-chain-acl-ip-allow@kubernetescrd,default-chain-acl-ip-allow-env@kubernetescrd," + tail, true, true, false},
		{"own only", []string{"10.0.0.0/8"}, nil, nil,
			"default-chain-acl-ip-allow@kubernetescrd," + tail, true, false, false},
		{"env only", nil, []string{"203.0.113.0/24"}, nil,
			"default-chain-acl-ip-allow-env@kubernetescrd," + tail, false, true, false},
		{"env deny-all placeholder", nil, []string{"255.255.255.255/32"}, nil,
			"default-chain-acl-ip-allow-env@kubernetescrd," + tail, false, true, false},
		{"no layers", nil, nil, nil, tail, false, false, false},
		// w9/m388: the workspace layer is a third chained middleware, after
		// the service and environment layers, so a source the other two admit
		// is still refused when the workspace's rules leave it out.
		{"all three layers chain", []string{"10.0.0.0/8"}, []string{"203.0.113.0/24"}, []string{"198.51.100.0/24"},
			"default-chain-acl-ip-allow@kubernetescrd,default-chain-acl-ip-allow-env@kubernetescrd,default-chain-acl-ip-allow-ws@kubernetescrd," + tail, true, true, true},
		{"workspace only", nil, nil, []string{"198.51.100.0/24"},
			"default-chain-acl-ip-allow-ws@kubernetescrd," + tail, false, false, true},
		{"workspace deny-all placeholder", nil, []string{"203.0.113.0/24"}, []string{"255.255.255.255/32"},
			"default-chain-acl-ip-allow-env@kubernetescrd,default-chain-acl-ip-allow-ws@kubernetescrd," + tail, false, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scheme := newIPAllowListScheme()
			app := appWithAllowList("chain-acl", tc.own, appv1alpha1.TypeWebService)
			app.Spec.EnvironmentIPAllowList = tc.env
			app.Spec.WorkspaceIPAllowList = tc.ws
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			}
			ctx := context.Background()
			// Pass 1 adds the finalizer; pass 2 reconciles the workloads.
			for range 2 {
				if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: "chain-acl", Namespace: "default"}}); err != nil {
					t.Fatalf("Reconcile: %v", err)
				}
			}

			getMW := func(name string) error {
				o := &unstructured.Unstructured{}
				o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
				return cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, o)
			}
			if err := getMW("chain-acl-ip-allow"); (err == nil) != tc.wantOwnMW {
				t.Errorf("own middleware present=%v, want %v (err %v)", err == nil, tc.wantOwnMW, err)
			}
			if err := getMW("chain-acl-ip-allow-env"); (err == nil) != tc.wantEnvMW {
				t.Errorf("env middleware present=%v, want %v (err %v)", err == nil, tc.wantEnvMW, err)
			}
			if err := getMW("chain-acl-ip-allow-ws"); (err == nil) != tc.wantWsMW {
				t.Errorf("workspace middleware present=%v, want %v (err %v)", err == nil, tc.wantWsMW, err)
			}
			ing := &networkingv1.Ingress{}
			if err := cl.Get(ctx, types.NamespacedName{Name: "chain-acl", Namespace: "default"}, ing); err != nil {
				t.Fatalf("Ingress: %v", err)
			}
			if got := ing.Annotations[traefikRouterMiddlewaresAnnotation]; got != tc.wantAnnot {
				t.Errorf("annotation = %q, want %q", got, tc.wantAnnot)
			}
		})
	}
}

// TestIPAllowListMiddlewareMatchesTCPPeerOnly pins w1/m150's trust boundary:
// every allowlist middleware the operator emits — the service layer
// (`-ip-allow`) and the environment layer (`-ip-allow-env`), on the web_service
// and static_site paths — is `ipAllowList: {sourceRange: [...]}` and nothing
// else. With no ipStrategy, Traefik matches the connection's remote address,
// which the edge sets from the load balancer's PROXY header (trusted only from
// 10.10.0.7/32). An ipStrategy (depth or excludedIPs) would match
// X-Forwarded-For instead — a header the client writes — so any caller could
// name its own address past the allowlist.
func TestIPAllowListMiddlewareMatchesTCPPeerOnly(t *testing.T) {
	for _, typ := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		t.Run(typ, func(t *testing.T) {
			scheme := newIPAllowListScheme()
			app := appWithAllowList("peer-acl", []string{"203.0.113.0/24"}, typ)
			app.Spec.EnvironmentIPAllowList = []string{"198.51.100.0/24"}
			app.Spec.WorkspaceIPAllowList = []string{"192.0.2.0/24"}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).
				WithStatusSubresource(&appv1alpha1.App{}).Build()
			r := &AppReconciler{
				Client: cl, Scheme: scheme, Mode: ModeKubernetes,
				BaseDomain: "onbex.co", ClusterIssuer: "letsencrypt-prod",
			}
			ctx := context.Background()
			if typ == appv1alpha1.TypeWebService {
				// The real web path: Reconcile → reconcileIngressWithMiddlewares.
				// Pass 1 adds the finalizer; pass 2 reconciles the workloads.
				for range 2 {
					if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: "peer-acl", Namespace: "default"}}); err != nil {
						t.Fatalf("Reconcile: %v", err)
					}
				}
			} else {
				// reconcileStaticSite needs S3 before it reaches the middleware
				// step, so drive the primitive it calls (as the static test above).
				app.Spec.PublishPath = "dist"
				if _, err := r.reconcileIPAllowListMiddleware(ctx, app); err != nil {
					t.Fatalf("reconcileIPAllowListMiddleware: %v", err)
				}
			}
			for name, want := range map[string]string{
				"peer-acl-ip-allow":     "203.0.113.0/24",
				"peer-acl-ip-allow-env": "198.51.100.0/24",
				"peer-acl-ip-allow-ws":  "192.0.2.0/24",
			} {
				o := &unstructured.Unstructured{}
				o.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
				if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: "default"}, o); err != nil {
					t.Fatalf("middleware %s: %v", name, err)
				}
				spec, _, _ := unstructured.NestedMap(o.Object, "spec")
				allow, ok := spec["ipAllowList"].(map[string]any)
				if len(spec) != 1 || !ok {
					t.Fatalf("%s spec = %v, want only ipAllowList", name, spec)
				}
				if _, has := allow["ipStrategy"]; has {
					t.Fatalf("%s sets ipAllowList.ipStrategy %v: the match would read X-Forwarded-For, which the client controls", name, allow["ipStrategy"])
				}
				ranges, _ := allow["sourceRange"].([]any)
				if len(allow) != 1 || len(ranges) != 1 || ranges[0] != want {
					t.Fatalf("%s ipAllowList = %v, want exactly {sourceRange: [%s]}", name, allow, want)
				}
			}
		})
	}
}

// passReadGrace lets the time go by in which Traefik may still read that no
// Ingress names a Middleware.
func passReadGrace(r *AppReconciler) {
	r.unnamedMiddlewares.Range(func(key, _ any) bool {
		r.unnamedMiddlewares.Store(key, time.Now().Add(-middlewareReadGrace))
		return true
	})
}

// reconcileIPAllowListMiddleware runs the two halves the reconcile runs around
// its routes: it upserts the active inbound-IP Middlewares, then deletes the
// stale ones.
func (r *AppReconciler) reconcileIPAllowListMiddleware(ctx context.Context, app *appv1alpha1.App) ([]string, error) {
	active, stale, err := r.ensureIPAllowListMiddlewares(ctx, app, app.Name)
	if err != nil {
		return nil, err
	}
	if err := r.deleteOwnedMiddlewares(ctx, app, stale); err != nil {
		return nil, err
	}
	return active, nil
}
