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

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/appwatch"
	"github.com/bex-co/bex/lego/operator/internal/notserving"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// newHandler is the activator without request holding: a wake is answered at
// once with the not-ready response. Production serves newHoldingHandler with a
// holder; this test helper keeps the holder out of the fixtures.
func newHandler(c client.Client, cache *hostCache, log logr.Logger) http.Handler {
	return newHoldingHandler(c, cache, log, nil)
}

func maintenanceApp(uri string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "bex-system"},
		Spec: appv1alpha1.AppSpec{
			Expose:          true,
			MaintenanceMode: &appv1alpha1.MaintenanceModeSpec{Enabled: true, URI: uri},
			Hosts:           []string{"custom.example.com"},
		},
		Status: appv1alpha1.AppStatus{
			URL:  "https://web.onbex.co",
			URLs: []string{"https://web.onbex.co", "https://custom.example.com"},
		},
	}
}

func TestMaintenanceHandlerDoesNotWakeOrMutateWorkload(t *testing.T) {
	app := maintenanceApp("")
	zero := int32(0)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "bex-system"},
		Spec:       appsv1.DeploymentSpec{Replicas: &zero},
	}
	cache, cl := primedHostCache(t, app, dep)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://web.onbex.co/arbitrary/path", strings.NewReader("ignored"))
	newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable || !strings.Contains(rr.Body.String(), "currently under maintenance") {
		t.Fatalf("response = %d %q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
	}
	if got := rr.Header().Get(routingHeader); got != "" {
		t.Fatalf("%s = %q, want absent", routingHeader, got)
	}
	if got := rr.Header().Get("Cache-Control"); got != "" {
		t.Fatalf("Cache-Control = %q, want absent", got)
	}
	if got := rr.Header().Get("Retry-After"); got != "" {
		t.Fatalf("Retry-After = %q, want absent", got)
	}
	var got appsv1.Deployment
	if err := cl.Get(context.Background(), clientKey("web"), &got); err != nil {
		t.Fatal(err)
	}
	if got.Spec.Replicas == nil || *got.Spec.Replicas != 0 {
		t.Fatalf("maintenance request woke Deployment: replicas=%v", got.Spec.Replicas)
	}
	var gotApp appv1alpha1.App
	if err := cl.Get(context.Background(), clientKey("web"), &gotApp); err != nil {
		t.Fatal(err)
	}
	if gotApp.Annotations[annotLastActive] != "" {
		t.Fatalf("maintenance request touched last-active: %#v", gotApp.Annotations)
	}
}

func TestWakeHandlerNegotiatesContentAndAlwaysWakes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		accept   string
		wantType string
		wantBody string
	}{
		{
			name:     "browser gets polling interstitial",
			accept:   "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			wantType: "text/html; charset=utf-8",
			wantBody: "Application loading",
		},
		{
			name:     "API gets retryable JSON",
			accept:   "application/json",
			wantType: "application/json",
			wantBody: `{"error":"service not ready","retryAfter":5}`,
		},
		{
			name:     "wildcard stays on API default",
			accept:   "*/*",
			wantType: "application/json",
			wantBody: `{"error":"service not ready","retryAfter":5}`,
		},
		{
			name:     "explicit HTML refusal stays on API default",
			accept:   "text/html;q=0,*/*;q=0.8",
			wantType: "application/json",
			wantBody: `{"error":"service not ready","retryAfter":5}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zero := int32(0)
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
				Spec:       appv1alpha1.AppSpec{Expose: true},
				Status: appv1alpha1.AppStatus{
					URL:            "https://sleeping.onbex.co",
					Phase:          appv1alpha1.PhaseHibernated,
					ActiveRevision: "rev-1",
				},
			}
			dep := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
				Spec:       appsv1.DeploymentSpec{Replicas: &zero},
			}
			cache, cl := primedHostCache(t, app, dep)

			req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/ready", nil)
			req.Header.Set("Accept", tc.accept)
			rr := httptest.NewRecorder()
			newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

			if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Retry-After") != "5" {
				t.Fatalf("response = %d, Retry-After %q", rr.Code, rr.Header().Get("Retry-After"))
			}
			if got := rr.Header().Get(routingHeader); got != routingWake {
				t.Fatalf("%s = %q, want %q", routingHeader, got, routingWake)
			}
			if got := rr.Header().Get("Content-Type"); got != tc.wantType {
				t.Fatalf("Content-Type = %q, want %q", got, tc.wantType)
			}
			if got := rr.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			if !strings.Contains(rr.Body.String(), tc.wantBody) {
				t.Fatalf("body = %q, want substring %q", rr.Body.String(), tc.wantBody)
			}
			if tc.wantType == "text/html; charset=utf-8" {
				for _, want := range []string{
					"probeIntervalMs = 5000",
					"fallbackReloadMs = 45000",
					"method: \"HEAD\"",
				} {
					if !strings.Contains(rr.Body.String(), want) {
						t.Errorf("wake page missing %q", want)
					}
				}
			}

			var gotDep appsv1.Deployment
			if err := cl.Get(context.Background(), clientKey("sleeping"), &gotDep); err != nil {
				t.Fatal(err)
			}
			if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 1 {
				t.Fatalf("wake replicas = %v, want 1", gotDep.Spec.Replicas)
			}
			var gotApp appv1alpha1.App
			if err := cl.Get(context.Background(), clientKey("sleeping"), &gotApp); err != nil {
				t.Fatal(err)
			}
			if gotApp.Annotations[annotLastActive] == "" {
				t.Fatalf("wake did not stamp %s: %#v", annotLastActive, gotApp.Annotations)
			}
		})
	}
}

func TestWakeHTMLHeadHasNoBody(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodHead, "https://sleeping.onbex.co/", nil)
	req.Header.Set("Accept", "text/html")
	writeWakeResponse(rr, req)
	if rr.Code != http.StatusServiceUnavailable || rr.Body.Len() != 0 {
		t.Fatalf("HEAD response = %d %q", rr.Code, rr.Body.String())
	}
}

func TestMaintenanceHandlerCoversPlatformAndCustomHostsOnEveryMethod(t *testing.T) {
	app := maintenanceApp("")
	cache, cl := primedHostCache(t, app)
	handler := newHandler(cl, cache, logr.Discard())

	for _, tc := range []struct {
		host   string
		method string
		path   string
	}{
		{host: "web.onbex.co", method: http.MethodGet, path: "/"},
		{host: "custom.example.com", method: http.MethodPost, path: "/api/orders"},
		{host: "web.onbex.co", method: http.MethodPut, path: "/deep/path?x=1"},
		{host: "custom.example.com", method: http.MethodDelete, path: "/anything"},
	} {
		t.Run(tc.method+" "+tc.host+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "https://"+tc.host+tc.path, nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusServiceUnavailable || !strings.Contains(rr.Body.String(), "currently under maintenance") {
				t.Fatalf("response = %d %q", rr.Code, rr.Body.String())
			}
		})
	}
}

// TestDefaultMaintenancePageMatchesRender pins w9/146: Render's default
// maintenance page (maintenance-mode-example.onrender.com) answers 503
// text/html; charset=utf-8 with no X-Render-Routing, no Cache-Control, and no
// Retry-After across methods and Accept headers, empty body on HEAD, and exact
// title/h1/paragraph/footer copy — including when custom-page fetch capacity
// falls back to the default page.
func TestDefaultMaintenancePageMatchesRender(t *testing.T) {
	app := maintenanceApp("")
	cache, cl := primedHostCache(t, app)
	handler := newHandler(cl, cache, logr.Discard())

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, accept := range []string{"text/html", "application/json", "*/*", ""} {
			t.Run(method+" "+accept, func(t *testing.T) {
				req := httptest.NewRequest(method, "https://web.onbex.co/", nil)
				if accept != "" {
					req.Header.Set("Accept", accept)
				}
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, req)

				if rr.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", rr.Code)
				}
				if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
				}
				if got := rr.Header().Get("Content-Length"); got != strconv.Itoa(len(maintenancePage)) {
					t.Fatalf("Content-Length = %q, want %d", got, len(maintenancePage))
				}
				if got := rr.Header().Get(routingHeader); got != "" {
					t.Fatalf("%s = %q, want absent", routingHeader, got)
				}
				if got := rr.Header().Get("Cache-Control"); got != "" {
					t.Fatalf("Cache-Control = %q, want absent", got)
				}
				if got := rr.Header().Get("Retry-After"); got != "" {
					t.Fatalf("Retry-After = %q, want absent", got)
				}
				if method == http.MethodHead {
					if rr.Body.Len() != 0 {
						t.Fatalf("HEAD body len = %d, want 0", rr.Body.Len())
					}
					return
				}
				body := rr.Body.String()
				if body != maintenancePage {
					t.Fatalf("body != maintenancePage: got %q", body)
				}
				for _, want := range []string{
					"<title>Under Maintenance</title>",
					"<h1>This site is currently under maintenance.</h1>",
					"<p>The site’s owner will restore access as soon as maintenance is finished. Please check back soon.</p>",
					"<footer>",
					`Powered by <a href="https://bex.co">bex</a>`,
					"</footer>",
				} {
					if !strings.Contains(body, want) {
						t.Errorf("default maintenance page missing %q", want)
					}
				}
			})
		}
	}

	// Custom-page fetch capacity fallback also serves the default page without
	// Cache-Control or X-Render-Routing and honors HEAD.
	busyApp := maintenanceApp("https://status.example.com/page")
	busyFetch := func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
		return nil, errCustomPageFetchBusy
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rr := httptest.NewRecorder()
		serveMaintenanceWithFetcher(rr, httptest.NewRequest(method, "https://web.onbex.co/", nil), busyApp, busyFetch)
		if rr.Code != http.StatusServiceUnavailable ||
			rr.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
			rr.Header().Get("Cache-Control") != "" ||
			rr.Header().Get(routingHeader) != "" {
			t.Fatalf("busy fallback %s = %d headers=%v", method, rr.Code, rr.Header())
		}
		if method == http.MethodHead && rr.Body.Len() != 0 {
			t.Fatalf("busy fallback HEAD body len = %d, want 0", rr.Body.Len())
		}
		if method == http.MethodGet && rr.Body.String() != maintenancePage {
			t.Fatalf("busy fallback GET body != maintenancePage")
		}
	}
}

func TestCustomMaintenancePageSuccessAndOriginError(t *testing.T) {
	app := maintenanceApp("https://status.example.com/page")
	for _, tc := range []struct {
		name       string
		originCode int
		wantCode   int
	}{
		{name: "success becomes maintenance 503", originCode: http.StatusOK, wantCode: http.StatusServiceUnavailable},
		{name: "origin error passes through", originCode: http.StatusTeapot, wantCode: http.StatusTeapot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetch := func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
				return &http.Response{
					StatusCode: tc.originCode,
					Header:     http.Header{"Content-Type": []string{"text/html"}},
					Body:       io.NopCloser(strings.NewReader("custom body")),
				}, nil
			}
			rr := httptest.NewRecorder()
			serveMaintenanceWithFetcher(rr, httptest.NewRequest(http.MethodGet, "/anything", nil), app, fetch)
			if rr.Code != tc.wantCode || rr.Body.String() != "custom body" ||
				rr.Header().Get("Content-Type") != "text/html" ||
				rr.Header().Get("Cache-Control") != "no-store" ||
				rr.Header().Get(routingHeader) != "" {
				t.Fatalf("response = %d %q %#v", rr.Code, rr.Body.String(), rr.Header())
			}
		})
	}

	rr := httptest.NewRecorder()
	serveMaintenanceWithFetcher(rr, httptest.NewRequest(http.MethodGet, "/", nil), app,
		func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
			return nil, errors.New("timeout")
		})
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("fetch failure status = %d", rr.Code)
	}
}

func TestCustomMaintenancePageHeadAndSizeLimit(t *testing.T) {
	app := maintenanceApp("https://status.example.com/page")
	fetchBody := func(body string) func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
		return func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/plain"}},
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}
	}

	head := httptest.NewRecorder()
	headReq := httptest.NewRequest(http.MethodHead, "/any", nil)
	serveMaintenanceWithFetcher(head, headReq, app, fetchBody("must not be written"))
	if head.Code != http.StatusServiceUnavailable || head.Body.Len() != 0 {
		t.Fatalf("HEAD response = %d %q", head.Code, head.Body.String())
	}

	oversized := httptest.NewRecorder()
	oversizedReq := httptest.NewRequest(http.MethodGet, "/", nil)
	oversizedBody := fetchBody(strings.Repeat("x", customPageMaxSize+1))
	serveMaintenanceWithFetcher(oversized, oversizedReq, app, oversizedBody)
	if oversized.Code != http.StatusBadGateway || !strings.Contains(oversized.Body.String(), "unavailable") {
		t.Fatalf("oversized response = %d %q", oversized.Code, oversized.Body.String())
	}
}

func TestMaintenanceURLSafety(t *testing.T) {
	app := maintenanceApp("")
	for _, raw := range []string{
		"/relative",
		"ftp://example.com/page",
		"https://user:password@status.example.com/page",
		"https://web.onbex.co/page",
		"https://custom.example.com/page",
	} {
		if _, err := validateCustomPageURL(raw, app, nil); err == nil {
			t.Errorf("validateCustomPageURL(%q) succeeded", raw)
		}
	}
	for _, raw := range []string{"https://status.example.com/page", "http://status.example.com"} {
		if _, err := validateCustomPageURL(raw, app, nil); err != nil {
			t.Errorf("validateCustomPageURL(%q): %v", raw, err)
		}
	}
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "169.254.1.1", "::1"} {
		if !netutil.UnsafeOriginIP(net.ParseIP(raw)) {
			t.Errorf("netutil.UnsafeOriginIP(%s) = false", raw)
		}
	}
	dial := netutil.SafeDialContext(customPageTimeout)
	_, err := dial(context.Background(), "tcp", "127.0.0.1:80")
	if err == nil || !strings.Contains(err.Error(), "blocked address") {
		t.Fatalf("netutil.SafeDialContext(loopback) error = %v", err)
	}
}

func TestMaintenanceURLRejectsNonPublicHostsBeforeFetch(t *testing.T) {
	app := maintenanceApp("")
	badURIs := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:8090/healthz",
		"http://[::1]/maint",
		"http://[::ffff:10.0.0.1]/maint",
		"http://localhost/maint",
		"http://kubernetes.default.svc/api",
		"http://kubernetes.default.svc.cluster.local/api",
		"https://printer.local/maint",
		"https://metadata.google.internal/computeMetadata/v1/",
		"http://router.lan/maint",
		"http://nas.home.arpa/maint",
		"http://./",
	}

	c := newCustomPageCache()
	// Saturate fetchSem to prove non-public URIs are refused before acquiring a
	// slot (so they never return errCustomPageFetchBusy or consume shared slots).
	for range cap(c.fetchSem) {
		c.fetchSem <- struct{}{}
	}
	var originCalls atomic.Int32
	c.origin = func(_ context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		originCalls.Add(1)
		return nil, errors.New("origin must not be called")
	}
	fetch := c.fetcher(nil)
	policy := customPageRedirectPolicy(app, nil)
	via := []*http.Request{httptest.NewRequest(http.MethodGet, "https://status.example.com/maintenance.html", nil)}

	for _, raw := range badURIs {
		if _, err := validateCustomPageURL(raw, app, nil); err == nil {
			t.Errorf("validateCustomPageURL(%q) succeeded, want rejection", raw)
		}
		_, err := fetch(context.Background(), app, raw)
		if err == nil {
			t.Errorf("customPageCache.fetcher(%q) succeeded, want rejection", raw)
		} else if errors.Is(err, errCustomPageFetchBusy) {
			t.Errorf("customPageCache.fetcher(%q) reached fetchSem before validation", raw)
		}
		if err := policy(httptest.NewRequest(http.MethodGet, raw, nil), via); err == nil {
			t.Errorf("customPageRedirectPolicy(%q) succeeded, want rejection", raw)
		}
	}
	if got := originCalls.Load(); got != 0 {
		t.Fatalf("origin was called %d times for non-public URIs, want 0", got)
	}
	if _, err := validateCustomPageURL("https://status.example.com/maintenance.html", app, nil); err != nil {
		t.Errorf("validateCustomPageURL(public) = %v, want nil", err)
	}
}

func TestMaintenanceRedirectPolicyRejectsSelfAndLongChains(t *testing.T) {
	app := maintenanceApp("")
	policy := customPageRedirectPolicy(app, nil)
	self := httptest.NewRequest(http.MethodGet, "https://web.onbex.co/redirected", nil)
	selfVia := []*http.Request{httptest.NewRequest(http.MethodGet, "https://status.example.com", nil)}
	if err := policy(self, selfVia); err == nil || !strings.Contains(err.Error(), "this service") {
		t.Fatalf("redirect-to-self error = %v", err)
	}

	external := httptest.NewRequest(http.MethodGet, "https://status.example.com/final", nil)
	via := make([]*http.Request, maxRedirects+1)
	for i := range via {
		via[i] = httptest.NewRequest(http.MethodGet, "https://status.example.com/hop", nil)
	}
	if err := policy(external, via); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("long redirect chain error = %v", err)
	}
}

// TestMaintenanceURLRejectsOtherAppHosts is the cross-service recursion guard:
// a custom maintenance page URL whose host belongs to ANY App routed through
// the platform — not just the App itself — must be refused, so two services
// cannot point their maintenance pages at each other and close an amplifying
// synchronous-fetch cycle through this shared activator. The denylist is the
// host cache's cluster-wide host map, so it covers Apps in every workspace's
// namespace.
func TestMaintenanceURLRejectsOtherAppHosts(t *testing.T) {
	appA := maintenanceApp("")
	appB := &appv1alpha1.App{ // another workspace's namespace
		ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: "tenant-b"},
		Spec:       appv1alpha1.AppSpec{Expose: true, Hosts: []string{"b.example.com"}},
		Status:     appv1alpha1.AppStatus{URL: "https://other.onbex.co", ActiveRevision: "rev-1"},
	}
	cache, _ := primedHostCache(t, appA, appB)

	for _, raw := range []string{
		"https://b.example.com/page",  // B's custom host (the A->B half of a cycle)
		"https://B.Example.com/page",  // case variant of the same host
		"https://b.example.com./page", // trailing-dot spelling of the same host
		"https://other.onbex.co/page", // B's platform host
	} {
		if _, err := validateCustomPageURL(raw, appA, cache.claims); err == nil {
			t.Errorf("validateCustomPageURL(%q) succeeded — cross-service cycle admitted", raw)
		}
	}
	// A genuinely external page is still allowed.
	if _, err := validateCustomPageURL("https://status.example.com/page", appA, cache.claims); err != nil {
		t.Errorf("external maintenance page rejected: %v", err)
	}

	// End to end: A in maintenance mode pointing at B's host must answer 502
	// from validation, never a live fetch.
	cyclic := maintenanceApp("https://b.example.com/page")
	cache, cl := primedHostCache(t, cyclic, appB)
	handler := newHandler(cl, cache, logr.Discard())
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://web.onbex.co/", nil))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("cyclic maintenance page response = %d, want 502 (rejected before fetch)", rr.Code)
	}
}

func TestHostCacheCoversEverySpecHost(t *testing.T) {
	app := maintenanceApp("")
	app.Spec.Host = "legacy.example.com"
	cache, _ := primedHostCache(t, app)
	for _, host := range []string{"web.onbex.co", "custom.example.com", "legacy.example.com"} {
		got, ok := cache.lookup(host)
		if !ok || got == nil || got.Name != "web" {
			t.Fatalf("cache.lookup(%q) = %+v, ok=%v", host, got, ok)
		}
	}
	// An unknown host does not resolve, and lookup never hits the API.
	if got, ok := cache.lookup("unknown.example.com"); ok || got != nil {
		t.Fatalf("cache.lookup(unknown) = %+v, ok=%v; want not found", got, ok)
	}
}

// sleepingApp is a hibernated (replicas 0) App reachable on several hosts, so a
// lookup for any of them resolves to the same cached object — the exact shape
// that let the pre-fix code hand a shared *App to concurrent wake goroutines.
func sleepingApp() (*appv1alpha1.App, *appsv1.Deployment) {
	zero := int32(0)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Expose: true, Hosts: []string{"a.onbex.co", "b.onbex.co"}},
		Status: appv1alpha1.AppStatus{
			URL:            "https://sleeping.onbex.co",
			URLs:           []string{"https://sleeping.onbex.co", "https://a.onbex.co", "https://b.onbex.co"},
			Phase:          appv1alpha1.PhaseHibernated,
			ActiveRevision: "rev-1",
		},
	}
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
		Spec:       appsv1.DeploymentSpec{Replicas: &zero},
	}
	return app, dep
}

// unreadyApp is sleepingApp's awake sibling: it runs one instance, which is not
// ready.
func unreadyApp(phase appv1alpha1.AppPhase) (*appv1alpha1.App, *appsv1.Deployment) {
	app, dep := sleepingApp()
	app.Status.Phase = phase
	dep.Spec.Replicas = new(int32(1))
	return app, dep
}

// TestWakeUnderConcurrentRequestsIsRaceFree floods the same sleeping App from
// many goroutines at once. Pre-fix, hostCache.lookup handed every request the
// cache-owned *App and wakeApp mutated its annotations map directly, so this
// raced ("concurrent map writes", a fatal crash of the single replica). It must
// now run clean under -race and still wake the workload.
func TestWakeUnderConcurrentRequestsIsRaceFree(t *testing.T) {
	app, dep := sleepingApp()
	cache, cl := primedHostCache(t, app, dep)
	handler := newHandler(cl, cache, logr.Discard())

	hosts := []string{"sleeping.onbex.co", "a.onbex.co", "b.onbex.co"}
	var wg sync.WaitGroup
	for i := range 300 {
		host := hosts[i%len(hosts)]
		wg.Go(func() {
			req := httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil)
			req.Host = host
			handler.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
	wg.Wait()

	var gotDep appsv1.Deployment
	if err := cl.Get(context.Background(), clientKey("sleeping"), &gotDep); err != nil {
		t.Fatal(err)
	}
	if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 1 {
		t.Fatalf("wake replicas = %v, want 1", gotDep.Spec.Replicas)
	}
}

// blockingClient counts App/Deployment patches and holds the App patch open until
// released, so a test can force many concurrent wakes to overlap inside one
// singleflight window and prove they coalesce into a single patch.
type blockingClient struct {
	client.Client
	appPatches  atomic.Int64
	depPatches  atomic.Int64
	entered     chan struct{} // closed when the leader is inside the App patch
	release     chan struct{} // the leader blocks here until the test closes it
	enteredOnce sync.Once
}

func (b *blockingClient) Patch(
	ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption,
) error {
	switch obj.(type) {
	case *appv1alpha1.App:
		b.appPatches.Add(1)
		b.enteredOnce.Do(func() { close(b.entered) })
		<-b.release
	case *appsv1.Deployment:
		b.depPatches.Add(1)
	}
	return b.Client.Patch(ctx, obj, patch, opts...)
}

// TestWakeCoalescesConcurrentRequestsIntoOnePatch asserts the singleflight seam:
// N simultaneous requests to one sleeping App issue exactly one last-active patch
// and one scale-up, not N (finding 5 — otherwise an unauthenticated flood
// stampedes the API server).
func TestWakeCoalescesConcurrentRequestsIntoOnePatch(t *testing.T) {
	app, dep := sleepingApp()
	cache, base := primedHostCache(t, app, dep)
	bc := &blockingClient{Client: base, entered: make(chan struct{}), release: make(chan struct{})}
	handler := newHandler(bc, cache, logr.Discard())

	const n = 64
	var reached, done sync.WaitGroup
	reached.Add(n)
	done.Add(n)
	for range n {
		go func() {
			defer done.Done()
			req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
			reached.Done()
			handler.ServeHTTP(httptest.NewRecorder(), req)
		}()
	}

	reached.Wait() // every goroutine is about to enter the handler
	<-bc.entered   // the leader is inside the App patch, holding the flight open
	// The leader holds the singleflight entry open, so every other request can
	// only join it as a waiter. A brief settle covers the sub-microsecond gap
	// between reached.Done and singleflight.Do for the stragglers.
	time.Sleep(100 * time.Millisecond)
	close(bc.release) // the leader completes; waiters share its result
	done.Wait()

	if got := bc.appPatches.Load(); got != 1 {
		t.Fatalf("app patches = %d, want exactly 1 (coalesced)", got)
	}
	if got := bc.depPatches.Load(); got != 1 {
		t.Fatalf("deployment patches = %d, want exactly 1 (coalesced)", got)
	}
	var gotApp appv1alpha1.App
	if err := base.Get(context.Background(), clientKey("sleeping"), &gotApp); err != nil {
		t.Fatal(err)
	}
	if gotApp.Annotations[annotLastActive] == "" {
		t.Fatal("coalesced wake did not stamp last-active")
	}
}

// primedHostCache builds a hostCache over a fake client preloaded with objs and
// refreshes it once, mirroring how main primes the cache before serving.
func primedHostCache(t *testing.T, objs ...client.Object) (*hostCache, client.Client) {
	t.Helper()
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	cache := newHostCache(cl, logr.Discard(), "onbex.co")
	cache.refreshOnce(context.Background())
	return cache, cl
}

func clientKey(name string) client.ObjectKey {
	return client.ObjectKey{Name: name, Namespace: "bex-system"}
}

// TestCustomPageCacheBoundsOriginFanOut (round-11 #4): public request volume
// must not translate into origin-fetch volume — within the TTL every request
// for one URI is served from the snapshot and concurrent requests share one
// in-flight fetch; after the TTL the next request refreshes it; a failing
// origin keeps serving the last good snapshot inside the stale window.
func TestCustomPageCacheBoundsOriginFanOut(t *testing.T) {
	app := maintenanceApp("https://status.example.com/page")
	c := newCustomPageCache()
	c.ttl = 30 * time.Second
	c.maxStale = time.Minute
	fetches := 0
	c.origin = func(_ context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		fetches++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader("page v1")),
		}, nil
	}
	fetch := c.fetcher(nil)

	var wg sync.WaitGroup
	for range 50 { // a concurrent flood for one URI
		wg.Go(func() {
			resp, err := fetch(context.Background(), app, app.Spec.MaintenanceMode.URI)
			if err != nil {
				t.Error(err)
				return
			}
			body, _ := io.ReadAll(resp.Body)
			if string(body) != "page v1" {
				t.Errorf("body = %q", body)
			}
		})
	}
	wg.Wait()
	if fetches != 1 {
		t.Fatalf("50 concurrent requests caused %d origin fetches, want 1 (singleflight + TTL)", fetches)
	}

	// Past the TTL the next request refetches (and sees the new body).
	clock := time.Now().Add(time.Minute)
	c.now = func() time.Time { return clock }
	c.origin = func(_ context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		fetches++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader("page v2")),
		}, nil
	}
	resp, err := fetch(context.Background(), app, app.Spec.MaintenanceMode.URI)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "page v2" || fetches != 2 {
		t.Fatalf("expired snapshot was not refreshed: body=%q fetches=%d", body, fetches)
	}

	// Origin now fails: within ttl+maxStale the stale good snapshot serves.
	clock = time.Now().Add(2 * time.Minute)
	c.origin = func(_ context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		fetches++
		return nil, errors.New("origin down")
	}
	resp, err = fetch(context.Background(), app, app.Spec.MaintenanceMode.URI)
	if err != nil {
		t.Fatalf("stale snapshot not served on origin failure: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	if string(body) != "page v2" {
		t.Fatalf("stale body = %q", body)
	}

	// Beyond the stale window the failure surfaces again (502 path).
	clock = time.Now().Add(10 * time.Minute)
	if _, err := fetch(context.Background(), app, app.Spec.MaintenanceMode.URI); err == nil {
		t.Fatal("beyond the stale window an origin failure must surface")
	}
}

// TestCustomPageCacheBoundsConcurrentOriginFetches: the process-wide semaphore
// caps concurrent origin fetches regardless of request concurrency — 64
// DISTINCT slow URIs may be requested at once, but at most
// customPageMaxFetches reach the origin simultaneously. A caller that finds
// every slot taken does not queue: it gets errCustomPageFetchBusy at once
// (w21/m394 t012), and every other call succeeds.
func TestCustomPageCacheBoundsConcurrentOriginFetches(t *testing.T) {
	c := newCustomPageCache()
	c.ttl = time.Hour // snapshots never expire inside the test
	var inflight, maxInflight atomic.Int32
	c.origin = func(_ context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		cur := inflight.Add(1)
		for {
			old := maxInflight.Load()
			if cur <= old || maxInflight.CompareAndSwap(old, cur) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		inflight.Add(-1)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader("slow page")),
		}, nil
	}
	fetch := c.fetcher(nil)

	var wg sync.WaitGroup
	for i := range 64 {
		app := maintenanceApp("https://status.example.com/page-" + strconv.Itoa(i))
		wg.Go(func() {
			_, err := fetch(context.Background(), app, app.Spec.MaintenanceMode.URI)
			if err != nil && !errors.Is(err, errCustomPageFetchBusy) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := maxInflight.Load(); got > customPageMaxFetches {
		t.Fatalf("max concurrent origin fetches = %d, want <= %d", got, customPageMaxFetches)
	}
	if got := maxInflight.Load(); got < 2 {
		t.Fatalf("max concurrent origin fetches = %d; the flood never overlapped, test proves nothing", got)
	}
}

// contextBody is a response body that, like net/http's, cannot be read once the
// context of its request has ended.
type contextBody struct {
	io.Reader
	ctx context.Context
}

func (b contextBody) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	return b.Reader.Read(p)
}

// A page fetch is for every visitor who waits for it: when the visitor who
// started it leaves, the others still get the page.
func TestAMaintenancePageFetchGoesOnWhenTheVisitorWhoStartedItLeaves(t *testing.T) {
	app := maintenanceApp("https://status.example.com/page")
	c := newCustomPageCache()
	first, leave := context.WithCancel(t.Context())
	defer leave()
	started := make(chan struct{})
	c.origin = func(ctx context.Context, _ *appv1alpha1.App, _ *url.URL, _ func(string) bool) (*http.Response, error) {
		if _, bounded := ctx.Deadline(); !bounded {
			t.Error("the fetch has no deadline")
		}
		close(started)
		awaitSharing(t, 2)
		leave()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(contextBody{strings.NewReader("custom page"), ctx}),
		}, nil
	}
	visit := func(ctx context.Context) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "https://web.onbex.co/", nil).WithContext(ctx)
		serveMaintenanceWithFetcher(rr, req, app, c.fetcher(nil))
		return rr
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { visit(first) })
	<-started

	if rr := visit(t.Context()); rr.Code != http.StatusServiceUnavailable || rr.Body.String() != "custom page" {
		t.Fatalf("the visitor who stayed got %d %q, want the owner's page", rr.Code, rr.Body.String())
	}
}

// suspendedApp is a manually suspended web App parked at zero replicas, keeping
// its public host and certificate — the w2/m98 shape.
func suspendedApp() (*appv1alpha1.App, *appsv1.Deployment) {
	zero := int32(0)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "suspended", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Expose: true, Suspended: true},
		Status:     appv1alpha1.AppStatus{URL: "https://suspended.onbex.co"},
	}
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "suspended", Namespace: "bex-system"},
		Spec:       appsv1.DeploymentSpec{Replicas: &zero},
	}
	return app, dep
}

// countingClient records every Patch without blocking, so a test can assert an
// exact count of zero. As a real client does, and the fake one does not, it
// refuses a Patch whose context has ended.
type countingClient struct {
	client.Client
	patches     atomic.Int64
	beforePatch func(context.Context) // when set, runs before each Patch
}

func (c *countingClient) Patch(
	ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption,
) error {
	c.patches.Add(1)
	if c.beforePatch != nil {
		c.beforePatch(ctx)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

// TestSuspendedHandlerNegotiatesContentAndNeverWakes is the w2/m98 contract: a
// suspended service's public host answers 503 with a bex body in the format the
// TestSuspendedHandlerServesRendersHTMLAndNeverWakes pins w9/m788: a suspended
// service answers every method and Accept header with Render's exact 256-byte
// "Service Suspended" HTML page (empty body on HEAD), 503, X-Render-Routing:
// suspend-by-user, CF-Cache-Status: DYNAMIC, no Retry-After, no Cache-Control —
// and issues no patch at all, so the App stays at zero replicas and last-active
// never advances.
func TestSuspendedHandlerServesRendersHTMLAndNeverWakes(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, tc := range []struct {
			name   string
			accept string
		}{
			{name: "browser Accept", accept: "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"},
			{name: "JSON Accept", accept: "application/json"},
			{name: "no Accept", accept: ""},
			{name: "wildcard Accept", accept: "*/*"},
		} {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				app, dep := suspendedApp()
				cache, base := primedHostCache(t, app, dep)
				cl := &countingClient{Client: base}

				req := httptest.NewRequest(method, "https://suspended.onbex.co/anything", nil)
				if tc.accept != "" {
					req.Header.Set("Accept", tc.accept)
				}
				rr := httptest.NewRecorder()
				newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

				if rr.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", rr.Code)
				}
				if got := rr.Header().Get("Retry-After"); got != "" {
					t.Fatalf("Retry-After = %q, want absent", got)
				}
				if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
				}
				if got := rr.Header().Get("Content-Length"); got != "256" {
					t.Fatalf("Content-Length = %q, want 256", got)
				}
				if got := rr.Header().Get("Cache-Control"); got != "" {
					t.Fatalf("Cache-Control = %q, want absent", got)
				}
				if got := rr.Header().Get(routingHeader); got != routingSuspendByUser {
					t.Fatalf("%s = %q, want %q", routingHeader, got, routingSuspendByUser)
				}
				if got := rr.Header().Get("Cf-Cache-Status"); got != "DYNAMIC" {
					t.Fatalf("Cf-Cache-Status = %q, want DYNAMIC", got)
				}
				wantBody := notserving.SuspendedPage
				if method == http.MethodHead {
					wantBody = ""
				}
				if rr.Body.String() != wantBody {
					t.Fatalf("body = %q, want %q", rr.Body.String(), wantBody)
				}

				if n := cl.patches.Load(); n != 0 {
					t.Fatalf("suspended request issued %d patches, want 0", n)
				}
				var gotDep appsv1.Deployment
				if err := base.Get(context.Background(), clientKey("suspended"), &gotDep); err != nil {
					t.Fatal(err)
				}
				if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 0 {
					t.Fatalf("suspended request scaled the Deployment: replicas=%v", gotDep.Spec.Replicas)
				}
				var gotApp appv1alpha1.App
				if err := base.Get(context.Background(), clientKey("suspended"), &gotApp); err != nil {
					t.Fatal(err)
				}
				if gotApp.Annotations[annotLastActive] != "" {
					t.Fatalf("suspended request touched %s: %#v", annotLastActive, gotApp.Annotations)
				}
			})
		}
	}
}

// w4/160, w9/m788: a suspended static site is routed here too, and gets
// Render's exact suspended HTML page (with static-site BYPASS on GET/HEAD)
// without depending on a Deployment.
func TestSuspendedStaticSiteGetsTheSuspendedResponse(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Expose: true, Suspended: true},
		Status:     appv1alpha1.AppStatus{URL: "https://site.onbex.co"},
	}
	cache, base := primedHostCache(t, app)
	cl := &countingClient{Client: base}

	req := httptest.NewRequest(http.MethodGet, "https://site.onbex.co/index.html", nil)
	req.Header.Set("Accept", "application/json")
	rr := httptest.NewRecorder()
	newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable ||
		rr.Header().Get("Retry-After") != "" ||
		rr.Header().Get("Cache-Control") != "" {
		t.Fatalf("status %d, Retry-After %q, Cache-Control %q; want 503 with neither",
			rr.Code, rr.Header().Get("Retry-After"), rr.Header().Get("Cache-Control"))
	}
	if rr.Header().Get("Content-Type") != "text/html; charset=utf-8" || rr.Header().Get("Content-Length") != "256" {
		t.Fatalf("Content-Type=%q Content-Length=%q, want html 256",
			rr.Header().Get("Content-Type"), rr.Header().Get("Content-Length"))
	}
	if rr.Header().Get("Cf-Cache-Status") != "BYPASS" || rr.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("Cf-Cache-Status=%q Vary=%q, want BYPASS Accept-Encoding",
			rr.Header().Get("Cf-Cache-Status"), rr.Header().Get("Vary"))
	}
	if body := rr.Body.String(); body != notserving.SuspendedPage {
		t.Fatalf("body = %q, want %q", body, notserving.SuspendedPage)
	}
	if cl.patches.Load() != 0 {
		t.Fatalf("a suspended site must not be woken: %d patches", cl.patches.Load())
	}
}

func TestSuspendedHTMLHeadHasNoBody(t *testing.T) {
	for _, accept := range []string{"text/html", "application/json", "*/*", ""} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodHead, "https://suspended.onbex.co/", nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		notserving.WriteSuspended(rr, req, notserving.SuspendedOptions{})
		if rr.Code != http.StatusServiceUnavailable || rr.Body.Len() != 0 {
			t.Fatalf("HEAD (Accept %q) = %d %q", accept, rr.Code, rr.Body.String())
		}
		if rr.Header().Get("Content-Length") != "256" || rr.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Fatalf("HEAD (Accept %q) Content-Length=%q Content-Type=%q",
				accept, rr.Header().Get("Content-Length"), rr.Header().Get("Content-Type"))
		}
		if rr.Header().Get("Retry-After") != "" || rr.Header().Get("Cache-Control") != "" {
			t.Fatalf("HEAD (Accept %q) carried Retry-After=%q Cache-Control=%q",
				accept, rr.Header().Get("Retry-After"), rr.Header().Get("Cache-Control"))
		}
	}
}

// TestMaintenanceWinsOverSuspended pins the ordering the operator's
// ingressBackend also uses: an owner who set a maintenance page gets that page
// even while the service is suspended, and still nothing is woken.
func TestMaintenanceWinsOverSuspended(t *testing.T) {
	app, dep := suspendedApp()
	app.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://suspended.onbex.co/", nil)
	req.Header.Set("Accept", "text/html")
	newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

	if !strings.Contains(rr.Body.String(), "currently under maintenance") {
		t.Fatalf("suspended+maintenance served %q, want the maintenance page", rr.Body.String())
	}
	if n := cl.patches.Load(); n != 0 {
		t.Fatalf("maintenance request issued %d patches, want 0", n)
	}
}

// healthPaths are the tenant-path spellings the activator once answered with
// an empty 200 before any routing decision (w4/m162): exact, with a query,
// percent-encoded (it decodes to /healthz), and the trailing-slash control
// that was always routed. None is reserved: platform readiness is a TCP probe.
var healthPaths = []string{"/healthz", "/healthz?qa=r52", "/health%7a", "/healthz/"}

// TestHealthPathsFollowTheSuspendedContract: a suspended web service or static
// site answers its health paths exactly as it answers "/" — 503, Render's
// suspended HTML page (no body on HEAD), no Retry-After or Cache-Control — and
// nothing is woken.
func TestHealthPathsFollowTheSuspendedContract(t *testing.T) {
	static := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Expose: true, Suspended: true},
		Status:     appv1alpha1.AppStatus{URL: "https://site.onbex.co"},
	}
	web, dep := suspendedApp()
	cache, base := primedHostCache(t, web, dep, static)
	cl := &countingClient{Client: base}
	handler := newHandler(cl, cache, logr.Discard())

	for _, host := range []string{"suspended.onbex.co", "site.onbex.co"} {
		for _, path := range healthPaths {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				t.Run(method+" "+host+path, func(t *testing.T) {
					req := httptest.NewRequest(method, "https://"+host+path, nil)
					req.Header.Set("Accept", "application/json")
					rr := httptest.NewRecorder()
					handler.ServeHTTP(rr, req)

					if rr.Code != http.StatusServiceUnavailable {
						t.Fatalf("status = %d, want 503", rr.Code)
					}
					if got := rr.Header().Get("Retry-After"); got != "" {
						t.Fatalf("Retry-After = %q, want absent", got)
					}
					if got := rr.Header().Get("Cache-Control"); got != "" {
						t.Fatalf("Cache-Control = %q, want absent", got)
					}
					if got := rr.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
						t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", got)
					}
					if got := rr.Header().Get("Content-Length"); got != "256" {
						t.Fatalf("Content-Length = %q, want 256", got)
					}
					want := notserving.SuspendedPage
					if method == http.MethodHead {
						want = ""
					}
					if got := rr.Body.String(); got != want {
						t.Fatalf("body = %q, want %q", got, want)
					}
				})
			}
		}
	}

	if n := cl.patches.Load(); n != 0 {
		t.Fatalf("suspended health requests issued %d patches, want 0", n)
	}
	var gotDep appsv1.Deployment
	if err := base.Get(context.Background(), clientKey("suspended"), &gotDep); err != nil {
		t.Fatal(err)
	}
	if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 0 {
		t.Fatalf("suspended health request scaled the Deployment: replicas=%v", gotDep.Spec.Replicas)
	}
}

// TestHealthPathsWakeASleepingApp: a request to only a health path, on the
// platform or a custom host, starts the ordinary wake — bounded retryable 503,
// last-active stamped, Deployment scaled to one — instead of an empty 200 that
// leaves the service at zero.
func TestHealthPathsWakeASleepingApp(t *testing.T) {
	for _, host := range []string{"sleeping.onbex.co", "a.onbex.co"} {
		for _, path := range healthPaths {
			t.Run(host+path, func(t *testing.T) {
				app, dep := sleepingApp()
				cache, cl := primedHostCache(t, app, dep)

				req := httptest.NewRequest(http.MethodGet, "https://"+host+path, nil)
				req.Header.Set("Accept", "application/json")
				rr := httptest.NewRecorder()
				newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

				if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Retry-After") != "5" {
					t.Fatalf("response = %d, Retry-After %q; want 503 with 5", rr.Code, rr.Header().Get("Retry-After"))
				}
				if got := rr.Body.String(); got != `{"error":"service not ready","retryAfter":5}` {
					t.Fatalf("body = %q", got)
				}
				var gotDep appsv1.Deployment
				if err := cl.Get(context.Background(), clientKey("sleeping"), &gotDep); err != nil {
					t.Fatal(err)
				}
				if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 1 {
					t.Fatalf("wake replicas = %v, want 1", gotDep.Spec.Replicas)
				}
				var gotApp appv1alpha1.App
				if err := cl.Get(context.Background(), clientKey("sleeping"), &gotApp); err != nil {
					t.Fatal(err)
				}
				if gotApp.Annotations[annotLastActive] == "" {
					t.Fatalf("wake did not stamp %s", annotLastActive)
				}
			})
		}
	}
}

// TestHealthPathsOnMaintenanceAndUnknownHosts: maintenance still wins without
// a wake on platform and custom hosts, and an unknown host answers Render's
// plain-text 404 (w4/m235 t008, w8/320) — no health path short-circuits
// either.
func TestHealthPathsOnMaintenanceAndUnknownHosts(t *testing.T) {
	app := maintenanceApp("")
	cache, base := primedHostCache(t, app)
	cl := &countingClient{Client: base}
	handler := newHandler(cl, cache, logr.Discard())

	for _, path := range healthPaths {
		for _, host := range []string{"web.onbex.co", "custom.example.com"} {
			t.Run("maintenance "+host+path, func(t *testing.T) {
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://"+host+path, nil))
				if rr.Code != http.StatusServiceUnavailable || !strings.Contains(rr.Body.String(), "currently under maintenance") {
					t.Fatalf("response = %d %q", rr.Code, rr.Body.String())
				}
			})
		}
		t.Run("unknown host"+path, func(t *testing.T) {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://nobody.onbex.co"+path, nil))
			if rr.Code != http.StatusNotFound || rr.Body.String() != unknownHostText {
				t.Fatalf("response = %d %q", rr.Code, rr.Body.String())
			}
		})
	}
	if n := cl.patches.Load(); n != 0 {
		t.Fatalf("maintenance health requests issued %d patches, want 0", n)
	}
}

// The tenant listener reserves no debug path (w6/m485): pprof and expvar,
// which the activator links, register on http.DefaultServeMux, which it served
// until then, so any host routed here answered with the activator's profiles.
func TestTenantListenerServesNoDebugPath(t *testing.T) {
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseHibernated
	cache, base := primedHostCache(t, app, dep)
	handler := tenantMux(newHandler(base, cache, logr.Discard()))
	paths := []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/goroutine?debug=2", "/debug/vars"}
	for _, path := range paths {
		t.Run("unknown host "+path, func(t *testing.T) {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://nobody.onbex.co"+path, nil))
			if rr.Code != http.StatusNotFound || rr.Body.String() != unknownHostText {
				t.Fatalf("response = %d %.80q, want the unknown-host 404", rr.Code, rr.Body.String())
			}
		})
		t.Run("sleeping app "+path, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co"+path, nil)
			req.Header.Set("Accept", "application/json")
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusServiceUnavailable || rr.Header().Get(routingHeader) != routingWake {
				t.Fatalf("response = %d %.80q, want the wake answer", rr.Code, rr.Body.String())
			}
		})
	}
}

// TestAwakeUnreadyServiceAnswersNoDeploy is w4/211 + w9/m789: an awake Free
// service whose health check fails while on the readiness hold (not in a cold
// wake) answers Render's 502 with X-Render-Routing: no-deploy and no
// Retry-After, never "hibernated" or a wake 503, and keeps its replicas.
func TestAwakeUnreadyServiceAnswersNoDeploy(t *testing.T) {
	one := int32(1)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Expose: true},
		Status: appv1alpha1.AppStatus{
			URL: "https://sleeping.onbex.co", Phase: appv1alpha1.PhaseDeploying, ActiveRevision: "rev-1",
		},
	}
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "sleeping", Namespace: "bex-system"},
		Spec:       appsv1.DeploymentSpec{Replicas: &one},
	}
	cache, cl := primedHostCache(t, app, dep)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req := httptest.NewRequest(method, "https://sleeping.onbex.co/", nil)
		req.Header.Set("Accept", "application/json")
		rr := httptest.NewRecorder()
		newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)
		if rr.Code != http.StatusBadGateway || rr.Header().Get("Retry-After") != "" {
			t.Fatalf("%s = %d, Retry-After %q; want 502 with no Retry-After", method, rr.Code, rr.Header().Get("Retry-After"))
		}
		if got := rr.Header().Get(routingHeader); got != routingNoDeploy {
			t.Fatalf("%s %s = %q, want %q", method, routingHeader, got, routingNoDeploy)
		}
		want := noDeployText
		if method == http.MethodHead {
			want = ""
		}
		if got := rr.Body.String(); got != want || strings.Contains(got, "hibernated") {
			t.Fatalf("%s body = %q, want %q", method, got, want)
		}
	}
	var gotDep appsv1.Deployment
	if err := cl.Get(context.Background(), clientKey("sleeping"), &gotDep); err != nil {
		t.Fatal(err)
	}
	if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 1 {
		t.Fatalf("awake replicas = %v, want 1", gotDep.Spec.Replicas)
	}
}

// TestFailedFirstReleaseIsNeverWoken is the w1/m179 + w9/m789 contract: a first
// release that never served and settled Failed or Canceled is stopped at zero,
// so a request answers 502 with X-Render-Routing: no-deploy, no Retry-After,
// and issues no patch — waking it would only start the failed pod for the
// operator to stop again. A release that served still wakes its workload when
// scaled to zero, whatever its phase, and is answered as any wake is
// (w34-routine/657), so the no-patch guard is the never-served shape alone.
func TestFailedFirstReleaseIsNeverWoken(t *testing.T) {
	zero := int32(0)
	for _, tc := range []struct {
		name      string
		active    string
		phase     appv1alpha1.AppPhase
		wantWakes bool
	}{
		{name: "never served, failed", phase: appv1alpha1.PhaseFailed, wantWakes: false},
		{name: "never served, canceled (w1/132)", phase: appv1alpha1.PhaseCanceled, wantWakes: false},
		{name: "a release served", active: "rev-1", phase: appv1alpha1.PhaseFailed, wantWakes: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "failed", Namespace: "bex-system"},
				Spec:       appv1alpha1.AppSpec{Expose: true},
				Status: appv1alpha1.AppStatus{
					URL: "https://failed.onbex.co", Phase: tc.phase, ActiveRevision: tc.active,
				},
			}
			dep := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: "failed", Namespace: "bex-system"},
				Spec:       appsv1.DeploymentSpec{Replicas: &zero},
			}
			cache, base := primedHostCache(t, app, dep)
			cl := &countingClient{Client: base}

			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "https://failed.onbex.co/", nil)
			newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

			if woke := cl.patches.Load() > 0; woke != tc.wantWakes {
				t.Fatalf("patches = %d, want wake=%v", cl.patches.Load(), tc.wantWakes)
			}
			wantCode, wantTag, wantRetry := http.StatusBadGateway, routingNoDeploy, ""
			if tc.wantWakes {
				wantCode, wantTag, wantRetry = http.StatusServiceUnavailable, routingWake, "5"
			}
			tag, retry := rr.Header().Get(routingHeader), rr.Header().Get("Retry-After")
			if rr.Code != wantCode || tag != wantTag || retry != wantRetry {
				t.Fatalf("= %d tagged %q Retry-After %q, want %d tagged %q Retry-After %q",
					rr.Code, tag, retry, wantCode, wantTag, wantRetry)
			}
		})
	}
}

// firstDeployApp is a public web service created moments ago: no status yet
// but its phase, so its platform host is known only from its spec (w4/m235).
func firstDeployApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "srv-new", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Expose: true, Subdomain: "first"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseBuilding},
	}
}

func firstDeployRequest() *http.Request {
	return httptest.NewRequest(http.MethodGet, "https://first.onbex.co/", nil)
}

// TestFirstDeployAnswersNoDeployAndNeverWakes is w9/m789: a public host whose
// first release has not served answers Render's 502 with X-Render-Routing:
// no-deploy and no Retry-After for every Accept header, and wakes nothing. Its
// platform host resolves from the spec, so it never meets 404 no-server.
func TestFirstDeployAnswersNoDeployAndNeverWakes(t *testing.T) {
	cl := &countingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(firstDeployApp()).Build()}
	cache := newHostCache(cl, logr.Discard(), "onbex.co")
	cache.refreshOnce(context.Background())
	for _, accept := range []string{
		"text/html,application/xhtml+xml",
		"application/json",
		"*/*",
		"",
	} {
		req := httptest.NewRequest(http.MethodGet, "https://first.onbex.co/", nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		rr := httptest.NewRecorder()
		newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)
		if rr.Code != http.StatusBadGateway ||
			rr.Header().Get(routingHeader) != routingNoDeploy ||
			rr.Header().Get("Retry-After") != "" ||
			rr.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
			rr.Body.String() != noDeployText {
			t.Errorf("Accept %q = %d routing %q Retry-After %q %q: %q",
				accept, rr.Code, rr.Header().Get(routingHeader), rr.Header().Get("Retry-After"),
				rr.Header().Get("Content-Type"), rr.Body.String())
		}
	}
	if cl.patches.Load() != 0 {
		t.Fatalf("a first deploy was woken: %d patches", cl.patches.Load())
	}
}

// TestFirstDeployYieldsToEveryOwnerChoice: maintenance and suspension keep
// their 503 answers; every never-served state (building, starting, failed,
// canceled, and static handover without static-server) answers 502 no-deploy
// without waking anything.
func TestFirstDeployYieldsToEveryOwnerChoice(t *testing.T) {
	for _, tc := range []struct {
		name        string
		mutate      func(*appv1alpha1.App)
		wantCode    int
		wantRouting string
		body        string
	}{
		{"building", func(*appv1alpha1.App) {}, http.StatusBadGateway, routingNoDeploy, noDeployText},
		{"first pod starting", func(a *appv1alpha1.App) {
			a.Status.Phase = appv1alpha1.PhaseDeploying
		}, http.StatusBadGateway, routingNoDeploy, noDeployText},
		{"static handover", func(a *appv1alpha1.App) {
			a.Spec.Type, a.Status.ActiveRevision = appv1alpha1.TypeStaticSite, "rev-1"
		}, http.StatusBadGateway, routingNoDeploy, noDeployText},
		{"suspended", func(a *appv1alpha1.App) { a.Spec.Suspended = true },
			http.StatusServiceUnavailable, routingSuspendByUser, notserving.SuspendedPage},
		{"failed first release", func(a *appv1alpha1.App) {
			a.Status.Phase = appv1alpha1.PhaseFailed
		}, http.StatusBadGateway, routingNoDeploy, noDeployText},
		{"canceled first release", func(a *appv1alpha1.App) {
			a.Status.Phase = appv1alpha1.PhaseCanceled
		}, http.StatusBadGateway, routingNoDeploy, noDeployText},
		{"maintenance", func(a *appv1alpha1.App) {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		}, http.StatusServiceUnavailable, "", "under maintenance"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := firstDeployApp()
			tc.mutate(app)
			cl := &countingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()}
			cache := newHostCache(cl, logr.Discard(), "onbex.co")
			cache.refreshOnce(context.Background())
			rr := httptest.NewRecorder()
			newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, firstDeployRequest())
			if rr.Code != tc.wantCode || rr.Header().Get(routingHeader) != tc.wantRouting ||
				rr.Header().Get("Retry-After") != "" || !strings.Contains(rr.Body.String(), tc.body) {
				t.Fatalf("= %d routing %q Retry-After %q: %q",
					rr.Code, rr.Header().Get(routingHeader), rr.Header().Get("Retry-After"), rr.Body.String())
			}
			if cl.patches.Load() != 0 {
				t.Fatalf("woke the App: %d patches", cl.patches.Load())
			}
		})
	}
}

// TestHostCacheRebuildsOnAnAppChange: the index rebuilds when the App cache
// signals a change, not only on the backstop tick, so a service created after
// the activator started resolves at once.
func TestHostCacheRebuildsOnAnAppChange(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(scheme).Build()
	cache := newHostCache(cl, logr.Discard(), "onbex.co")
	cache.refreshOnce(context.Background())
	ctx := t.Context()
	changed := make(chan struct{}, 1)
	go appwatch.Loop(ctx, hostCacheRefresh, changed, func() { cache.refreshOnce(ctx) })
	if err := cl.Create(ctx, firstDeployApp()); err != nil {
		t.Fatal(err)
	}
	changed <- struct{}{}
	deadline := time.Now().Add(5 * time.Second)
	for !cache.claims("first.onbex.co") {
		if time.Now().After(deadline) {
			t.Fatal("the new host did not resolve before the backstop tick")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestAHibernatedAppWithoutARevisionStillWakes: auto-hibernation needs a
// served release, so a hibernated App whose status lost its revision (a
// restore, a recreated CR) is woken, never told its first deploy is running.
func TestAHibernatedAppWithoutARevisionStillWakes(t *testing.T) {
	zero := int32(0)
	app := firstDeployApp()
	app.Status.Phase = appv1alpha1.PhaseHibernated
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace},
		Spec:       appsv1.DeploymentSpec{Replicas: &zero},
	}
	base := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, dep).Build()
	cl := &countingClient{Client: base}
	cache := newHostCache(cl, logr.Discard(), "onbex.co")
	cache.refreshOnce(context.Background())
	rr := httptest.NewRecorder()
	newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, firstDeployRequest())
	if rr.Header().Get("Retry-After") != "5" || cl.patches.Load() == 0 {
		t.Fatalf("= %d Retry-After %q, patches %d; want the wake path",
			rr.Code, rr.Header().Get("Retry-After"), cl.patches.Load())
	}
}

// w8/185: Render answers a spun-down free service's /robots.txt with a
// disallow-all file and never wakes it; once the service is awake or waking,
// the path is like any other, and every other path still wakes. A deploy that
// runs over a sleeping service moves its phase, not the service
// (w34-routine/657).
func TestRobotsTxtOfASleepingServiceDoesNotWakeIt(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{
		appv1alpha1.PhaseHibernated, appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying,
	} {
		for _, target := range []string{"sleeping.onbex.co/robots.txt", "a.onbex.co/robots.txt?x=1"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				t.Run(string(phase)+" "+target+" "+method, func(t *testing.T) {
					app, dep := sleepingApp()
					app.Status.Phase = phase
					cache, base := primedHostCache(t, app, dep)
					cl := &countingClient{Client: base}

					rr := httptest.NewRecorder()
					newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, httptest.NewRequest(method, "https://"+target, nil))

					if rr.Code != http.StatusOK || !strings.HasPrefix(rr.Header().Get("Content-Type"), "text/plain") {
						t.Fatalf("response = %d %q", rr.Code, rr.Header().Get("Content-Type"))
					}
					wantBody := "User-agent: *\nDisallow: /\n"
					if method == http.MethodHead {
						wantBody = ""
					}
					if rr.Body.String() != wantBody {
						t.Fatalf("body = %q, want %q", rr.Body.String(), wantBody)
					}
					if n := cl.patches.Load(); n != 0 {
						t.Fatalf("robots.txt issued %d patches, want 0 (no wake, no last-active)", n)
					}
				})
			}
		}
	}
}

func TestRobotsTxtExceptionIsOnlyForTheSleepingGetPath(t *testing.T) {
	for _, tc := range []struct {
		name, method, target string
		phase                appv1alpha1.AppPhase
		waking               bool
	}{
		{"waking service", http.MethodGet, "/robots.txt", appv1alpha1.PhaseDeploying, true},
		{"other path", http.MethodGet, "/robots.txt/x", appv1alpha1.PhaseHibernated, false},
		{"nested robots", http.MethodGet, "/a/robots.txt", appv1alpha1.PhaseHibernated, false},
		{"POST", http.MethodPost, "/robots.txt", appv1alpha1.PhaseHibernated, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, dep := sleepingApp()
			app.Status.Phase = tc.phase
			if tc.waking {
				dep.Spec.Replicas = new(int32(1))
				app.Annotations = map[string]string{annotWakeStarted: time.Now().UTC().Format(time.RFC3339)}
			}
			cache, base := primedHostCache(t, app, dep)
			cl := &countingClient{Client: base}

			rr := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, "https://sleeping.onbex.co"+tc.target, nil)
			req.Header.Set("Accept", "application/json")
			newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)

			if rr.Code != http.StatusServiceUnavailable || cl.patches.Load() == 0 {
				t.Fatalf("response = %d with %d patches; want the ordinary wake", rr.Code, cl.patches.Load())
			}
		})
	}
}

// The platform-host fallback route reaches here for any platform host
// (w4/m235 t008): a private service's would-be host answers Render's plain-text
// 404 (w8/320) and is never woken, and a never-served public App answers 502
// no-deploy (w9/m789).
func TestFallbackHostsNeverWakeANonPublicApp(t *testing.T) {
	private := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "db-proxy", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Host: "db-proxy.onbex.co"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseHibernated, ActiveRevision: "rev-1"},
	}
	fresh := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "fresh", Namespace: "bex-system"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Host: "fresh.onbex.co"},
	}
	cache, base := primedHostCache(t, private, fresh)
	cl := &countingClient{Client: base}
	handler := newHandler(cl, cache, logr.Discard())

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://db-proxy.onbex.co/", nil))
	if rr.Code != http.StatusNotFound || rr.Body.String() != unknownHostText {
		t.Fatalf("private host = %d %q, want the unknown-host 404", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://fresh.onbex.co/", nil))
	if rr.Code != http.StatusBadGateway ||
		rr.Header().Get(routingHeader) != routingNoDeploy ||
		rr.Body.String() != noDeployText {
		t.Fatalf("new public host = %d routing %q %q, want 502 no-deploy",
			rr.Code, rr.Header().Get(routingHeader), rr.Body.String())
	}
	if n := cl.patches.Load(); n != 0 {
		t.Fatalf("fallback requests issued %d patches, want 0", n)
	}
}

// TestPlatformResponsesCarryRenderRouting pins w8/213 and w9/m789: every answer
// the activator gives in place of the service names why, as Render's edge does
// with X-Render-Routing, in every format.
func TestPlatformResponsesCarryRenderRouting(t *testing.T) {
	hibernated, hibernatedDep := sleepingApp()
	hibernated.Status.Phase = appv1alpha1.PhaseHibernated
	awakeUnready, awakeUnreadyDep := unreadyApp(appv1alpha1.PhaseDeploying)
	asleepBuilding, asleepBuildingDep := sleepingApp()
	asleepBuilding.Status.Phase = appv1alpha1.PhaseBuilding
	failedFirst := firstDeployApp()
	failedFirst.Status.Phase = appv1alpha1.PhaseFailed
	canceledFirst := firstDeployApp()
	canceledFirst.Status.Phase = appv1alpha1.PhaseCanceled
	suspended, suspendedDep := suspendedApp()
	platformSuspended, platformSuspendedDep := suspendedApp()
	platformSuspended.Name = "billing-suspended"
	platformSuspended.Spec.Host = "billing-suspended.onbex.co"
	platformSuspended.Annotations = map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"}
	platformSuspendedDep.Name = platformSuspended.Name
	for _, tc := range []struct {
		name string
		objs []client.Object
		host string
		path string
		want string
	}{
		{"unknown host", nil, "nobody.onbex.co", "/", routingNoServer},
		{"owner suspended", []client.Object{suspended, suspendedDep}, "suspended.onbex.co", "/", routingSuspendByUser},
		{
			"platform suspended", []client.Object{platformSuspended, platformSuspendedDep},
			"billing-suspended.onbex.co", "/", routingSuspend,
		},
		{"hibernated wake", []client.Object{hibernated, hibernatedDep}, "sleeping.onbex.co", "/", routingWake},
		{
			"asleep while a deploy builds", []client.Object{asleepBuilding, asleepBuildingDep},
			"sleeping.onbex.co", "/", routingWake,
		},
		{"awake unready", []client.Object{awakeUnready, awakeUnreadyDep}, "sleeping.onbex.co", "/", routingNoDeploy},
		{"maintenance is untagged", []client.Object{maintenanceApp("")}, "web.onbex.co", "/", ""},
		{"first deploy", []client.Object{firstDeployApp()}, "first.onbex.co", "/", routingNoDeploy},
		{"failed first release", []client.Object{failedFirst}, "first.onbex.co", "/", routingNoDeploy},
		{"canceled first release", []client.Object{canceledFirst}, "first.onbex.co", "/", routingNoDeploy},
		{"robots.txt is untagged", []client.Object{hibernated, hibernatedDep}, "sleeping.onbex.co", "/robots.txt", ""},
	} {
		for _, accept := range []string{"text/html", "application/json", ""} {
			t.Run(tc.name+" "+accept, func(t *testing.T) {
				cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.objs...).Build()
				cache := newHostCache(cl, logr.Discard(), "onbex.co")
				cache.refreshOnce(context.Background())
				req := httptest.NewRequest(http.MethodGet, "https://"+tc.host+tc.path, nil)
				if accept != "" {
					req.Header.Set("Accept", accept)
				}
				rr := httptest.NewRecorder()
				newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, req)
				if got := rr.Header().Get(routingHeader); got != tc.want {
					t.Fatalf("%d response %s = %q, want %q", rr.Code, routingHeader, got, tc.want)
				}
			})
		}
	}
}

// TestSuspendedResponsesCarryRendersHeaders pins w4/755 and w9/m788: an
// owner-suspended web service answers 503 with x-render-routing:
// suspend-by-user, cf-cache-status: DYNAMIC, and Render's 256-byte owner HTML
// page; an owner-suspended static site answers the same page with
// cf-cache-status: BYPASS and Vary: Accept-Encoding to GET/HEAD (DYNAMIC
// otherwise); any platform suspension (free hours, bandwidth, crash loop,
// billing enforcement — alone or combined with a user hold) answers 503 with
// x-render-routing: suspend, cf-cache-status: DYNAMIC, and Render's 243-byte
// platform HTML page for every method, with no Retry-After or Cache-Control.
func TestSuspendedResponsesCarryRendersHeaders(t *testing.T) {
	for _, svcType := range []string{appv1alpha1.TypeWebService, appv1alpha1.TypeStaticSite} {
		isStatic := svcType == appv1alpha1.TypeStaticSite
		ownerGetCache := "DYNAMIC"
		if isStatic {
			ownerGetCache = "BYPASS"
		}
		for _, tc := range []struct {
			name        string
			annotations map[string]string
			method      string
			wantRouting string
			wantCache   string
			wantPage    string
		}{
			{"owner GET", nil, http.MethodGet, routingSuspendByUser, ownerGetCache, notserving.SuspendedPage},
			{"owner HEAD", nil, http.MethodHead, routingSuspendByUser, ownerGetCache, notserving.SuspendedPage},
			{"owner POST", nil, http.MethodPost, routingSuspendByUser, "DYNAMIC", notserving.SuspendedPage},
			{"owner PUT", nil, http.MethodPut, routingSuspendByUser, "DYNAMIC", notserving.SuspendedPage},
			{
				"free-hours GET",
				map[string]string{appv1alpha1.AnnotationFreeHoursSuspended: "2026-11"},
				http.MethodGet, routingSuspend, "DYNAMIC", notserving.PlatformSuspendedPage,
			},
			{
				"bandwidth GET",
				map[string]string{appv1alpha1.AnnotationBandwidthSuspended: "2026-11"},
				http.MethodGet, routingSuspend, "DYNAMIC", notserving.PlatformSuspendedPage,
			},
			{
				"crashloop HEAD",
				map[string]string{appv1alpha1.AnnotationCrashLoopSuspended: "2026-11-29T00:00:00Z"},
				http.MethodHead, routingSuspend, "DYNAMIC", notserving.PlatformSuspendedPage,
			},
			{
				"billing-enforcement POST",
				map[string]string{appv1alpha1.AnnotationBillingEnforcement: "tea-1:2"},
				http.MethodPost, routingSuspend, "DYNAMIC", notserving.PlatformSuspendedPage,
			},
			{
				"user plus platform hold GET",
				map[string]string{
					appv1alpha1.AnnotationUserSuspended:      "2026-12-05T00:00:00Z",
					appv1alpha1.AnnotationFreeHoursSuspended: "2026-12",
				},
				http.MethodGet, routingSuspend, "DYNAMIC", notserving.PlatformSuspendedPage,
			},
		} {
			t.Run(svcType+" "+tc.name, func(t *testing.T) {
				app := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{
						Name:        "svc",
						Namespace:   "tea-a",
						Annotations: tc.annotations,
					},
					Spec: appv1alpha1.AppSpec{
						Type:      svcType,
						Host:      "svc.onbex.co",
						Suspended: true,
					},
				}
				cache, base := primedHostCache(t, app)
				cl := &countingClient{Client: base}
				rr := httptest.NewRecorder()
				newHandler(cl, cache, logr.Discard()).ServeHTTP(rr, httptest.NewRequest(tc.method, "https://svc.onbex.co/", nil))
				if rr.Code != http.StatusServiceUnavailable {
					t.Fatalf("status = %d, want 503", rr.Code)
				}
				if got := rr.Header().Get(routingHeader); got != tc.wantRouting {
					t.Errorf("%s = %q, want %q", routingHeader, got, tc.wantRouting)
				}
				if got := rr.Header().Get("Cf-Cache-Status"); got != tc.wantCache {
					t.Errorf("Cf-Cache-Status = %q, want %q", got, tc.wantCache)
				}
				if got := rr.Header().Get("Retry-After"); got != "" {
					t.Errorf("Retry-After = %q, want absent", got)
				}
				if got := rr.Header().Get("Cache-Control"); got != "" {
					t.Errorf("Cache-Control = %q, want absent", got)
				}
				wantBody := tc.wantPage
				if tc.method == http.MethodHead {
					wantBody = ""
				}
				if got := rr.Body.String(); got != wantBody {
					t.Errorf("body = %q, want %q", got, wantBody)
				}
				if cl.patches.Load() != 0 {
					t.Errorf("suspended request issued %d patches, want 0", cl.patches.Load())
				}
			})
		}
	}
}

// TestDeletingAppAnswersAsUnknownHost is w4/516: once an App carries a
// deletionTimestamp (its finalizer still running), its hosts answer the unknown
// host's 404 no-server, and no request wakes it, holds, or claims its hosts.
func TestDeletingAppAnswersAsUnknownHost(t *testing.T) {
	deleting := func(app *appv1alpha1.App) *appv1alpha1.App {
		now := metav1.Now()
		app.DeletionTimestamp = &now
		app.Finalizers = []string{"app.bex.co/finalizer"}
		return app
	}
	sleeping, sleepingDep := sleepingApp()
	suspended, suspendedDep := suspendedApp()
	static := firstDeployApp()
	static.Spec.Type = appv1alpha1.TypeStaticSite
	for _, tc := range []struct {
		name string
		host string
		objs []client.Object
	}{
		{"sleeping web", "sleeping.onbex.co", []client.Object{deleting(sleeping), sleepingDep}},
		{"suspended", "suspended.onbex.co", []client.Object{deleting(suspended), suspendedDep}},
		{"maintenance", "custom.example.com", []client.Object{deleting(maintenanceApp(""))}},
		{"static site", "first.onbex.co", []client.Object{deleting(static)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl := &countingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.objs...).Build()}
			cache := newHostCache(cl, logr.Discard(), "onbex.co")
			cache.refreshOnce(context.Background())
			if cache.claims(tc.host) {
				t.Errorf("a deleting App still claims %s", tc.host)
			}
			for _, accept := range []string{"application/json", ""} {
				req := httptest.NewRequest(http.MethodGet, "https://"+tc.host+"/", nil)
				if accept != "" {
					req.Header.Set("Accept", accept)
				}
				rr := httptest.NewRecorder()
				newHoldingHandler(cl, cache, logr.Discard(), newHolder(cl)).ServeHTTP(rr, req)
				retry, routing := rr.Header().Get("Retry-After"), rr.Header().Get(routingHeader)
				if rr.Code != http.StatusNotFound || retry != "" || routing != routingNoServer {
					t.Errorf("Accept %q = %d Retry-After %q routing %q: %q, want the unknown host's 404",
						accept, rr.Code, retry, routing, rr.Body.String())
				}
			}
			if got := cl.patches.Load(); got != 0 {
				t.Fatalf("a deleting App was written: %d patches", got)
			}
		})
	}
}

// A wildcard custom domain serves every name one label below it, and a name
// another App claims stays that App's (w4/m326).
func TestHostCacheServesAWildcardBelowItsOwnHosts(t *testing.T) {
	wild := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "wild", Namespace: "bex-system"},
		Spec: appv1alpha1.AppSpec{Hosts: []string{"*.example.com"}}}
	api := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "bex-system"},
		Spec: appv1alpha1.AppSpec{Hosts: []string{"api.example.com"}}}
	cache, _ := primedHostCache(t, wild, api)
	for host, want := range map[string]string{
		"tenant1.example.com":      "wild",
		"Tenant2.Example.com:443":  "wild",
		"api.example.com":          "api",
		"example.com":              "",
		"deep.tenant1.example.com": "",
	} {
		got := ""
		if app, ok := cache.lookup(host); ok {
			got = app.Name
		}
		if got != want {
			t.Errorf("lookup(%q) = %q, want %q", host, got, want)
		}
		if cache.claims(host) != (want != "") {
			t.Errorf("claims(%q) = %v", host, cache.claims(host))
		}
	}
}

// w8/320: Render answers a host it routes nowhere with the same plain-text
// 404 whatever the client accepts (captured 2026-11-13 on a nonexistent
// onrender.com host): text/plain "Not Found", nosniff, no cache directive, no
// page and no JSON.
func TestAnUnknownHostAnswersRendersPlainNotFound(t *testing.T) {
	cache, base := primedHostCache(t)
	handler := newHandler(base, cache, logr.Discard())
	for _, accept := range []string{"", "text/html,application/xhtml+xml,*/*;q=0.8", "application/json"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			req := httptest.NewRequest(method, "https://nobody.onbex.co/a?b=1", nil)
			if accept != "" {
				req.Header.Set("Accept", accept)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			want := unknownHostText
			if method == http.MethodHead {
				want = ""
			}
			hdr := rr.Header()
			if rr.Code != http.StatusNotFound || rr.Body.String() != want || hdr.Get("Content-Length") != "10" ||
				hdr.Get("Content-Type") != "text/plain; charset=utf-8" || hdr.Get("X-Content-Type-Options") != "nosniff" ||
				hdr.Get("X-Render-Routing") != "no-server" || hdr.Get("Cache-Control") != "" {
				t.Fatalf("%s Accept %q => %d %q %v, want Render's plain 404", method, accept, rr.Code, rr.Body.String(), hdr)
			}
		}
	}
}

// TestNoDeployResponseMatrix pins w9/m789 across GET, HEAD, and POST and every
// Accept header variant for all no-serving-instance states: failed first
// deploy, canceled first deploy, first deploy in progress (web service and
// static site), and an awake App failing its health check (!waking readiness
// hold).
func TestNoDeployResponseMatrix(t *testing.T) {
	one := int32(1)
	newAwakeUnready := func() ([]client.Object, string) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "unready", Namespace: "bex-system"},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Expose: true, Subdomain: "unready"},
			Status: appv1alpha1.AppStatus{
				URL:            "https://unready.onbex.co",
				Phase:          appv1alpha1.PhaseRunning,
				ActiveRevision: "rev-1",
			},
		}
		dep := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "unready", Namespace: "bex-system"},
			Spec:       appsv1.DeploymentSpec{Replicas: &one},
			Status:     appsv1.DeploymentStatus{ReadyReplicas: 0},
		}
		return []client.Object{app, dep}, "unready.onbex.co"
	}
	cases := []struct {
		name      string
		build     func() ([]client.Object, string)
		noPatches bool
	}{
		{
			name: "failed first deploy",
			build: func() ([]client.Object, string) {
				app := firstDeployApp()
				app.Status.Phase = appv1alpha1.PhaseFailed
				return []client.Object{app}, "first.onbex.co"
			},
			noPatches: true,
		},
		{
			name: "canceled first deploy",
			build: func() ([]client.Object, string) {
				app := firstDeployApp()
				app.Status.Phase = appv1alpha1.PhaseCanceled
				return []client.Object{app}, "first.onbex.co"
			},
			noPatches: true,
		},
		{
			name: "first deploy in progress (web)",
			build: func() ([]client.Object, string) {
				return []client.Object{firstDeployApp()}, "first.onbex.co"
			},
			noPatches: true,
		},
		{
			name: "first deploy in progress (static)",
			build: func() ([]client.Object, string) {
				app := firstDeployApp()
				app.Spec.Type = appv1alpha1.TypeStaticSite
				return []client.Object{app}, "first.onbex.co"
			},
			noPatches: true,
		},
		{
			name:      "awake readiness hold (!waking)",
			build:     newAwakeUnready,
			noPatches: false,
		},
	}

	methods := []string{http.MethodGet, http.MethodHead, http.MethodPost}
	accepts := []string{"text/html", "application/json", "*/*", ""}
	wantLen := strconv.Itoa(len(noDeployText))

	for _, tc := range cases {
		for _, method := range methods {
			for _, accept := range accepts {
				t.Run(tc.name+"/"+method+"/Accept="+accept, func(t *testing.T) {
					objs, host := tc.build()
					base := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
					cl := &countingClient{Client: base}
					cache := newHostCache(cl, logr.Discard(), "onbex.co")
					cache.refreshOnce(context.Background())

					h := newHolder(cl)
					h.bound = 5 * time.Second
					handler := newHoldingHandler(cl, cache, logr.Discard(), h)

					req := httptest.NewRequest(method, "https://"+host+"/probe", nil)
					if accept != "" {
						req.Header.Set("Accept", accept)
					}
					rr := httptest.NewRecorder()
					handler.ServeHTTP(rr, req)

					hdr := rr.Header()
					if rr.Code != http.StatusBadGateway {
						t.Fatalf("status = %d, want 502", rr.Code)
					}
					if got := hdr.Get(routingHeader); got != routingNoDeploy {
						t.Errorf("%s = %q, want %q", routingHeader, got, routingNoDeploy)
					}
					if got := hdr.Get("Retry-After"); got != "" {
						t.Errorf("Retry-After = %q, want absent", got)
					}
					if got := hdr.Get("Cache-Control"); got != "no-store" {
						t.Errorf("Cache-Control = %q, want no-store", got)
					}
					if got := hdr.Get("Content-Type"); got != "text/plain; charset=utf-8" {
						t.Errorf("Content-Type = %q, want text/plain; charset=utf-8", got)
					}
					if got := hdr.Get("Content-Length"); got != wantLen {
						t.Errorf("Content-Length = %q, want %q", got, wantLen)
					}
					if got := hdr.Get("X-Content-Type-Options"); got != "nosniff" {
						t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
					}
					wantBody := noDeployText
					if method == http.MethodHead {
						wantBody = ""
					}
					if got := rr.Body.String(); got != wantBody {
						t.Errorf("body = %q, want %q", got, wantBody)
					}
					if tc.noPatches {
						if n := cl.patches.Load(); n != 0 {
							t.Errorf("never-served request issued %d patches, want 0", n)
						}
					} else {
						var gotApp appv1alpha1.App
						if err := base.Get(context.Background(), clientKey("unready"), &gotApp); err != nil {
							t.Fatal(err)
						}
						if got := gotApp.Annotations[annotWakeStarted]; got != "" {
							t.Errorf("awake readiness hold stamped %s = %q", annotWakeStarted, got)
						}
						var gotDep appsv1.Deployment
						if err := base.Get(context.Background(), clientKey("unready"), &gotDep); err != nil {
							t.Fatal(err)
						}
						if gotDep.Spec.Replicas == nil || *gotDep.Spec.Replicas != 1 {
							t.Errorf("awake readiness hold changed replicas to %v, want 1", gotDep.Spec.Replicas)
						}
					}
				})
			}
		}
	}
}
