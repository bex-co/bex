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
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/178: a request from a client that is not a browser is held through the cold
// start and then served by the app, with its method, headers and body; a browser
// keeps the loading page; the hold is bounded.

// holdFixture wires a holding handler to an upstream that stands in for the
// woken App's Service, which "becomes ready" after wakeDelay.
func holdFixture(
	t *testing.T, wakeDelay time.Duration, bound time.Duration,
) (http.Handler, *atomic.Int32, *countingClient) {
	t.Helper()
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseHibernated
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}

	var upstreamHits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Seen-Host", r.Host)
		w.Header().Set("X-Seen-Method", r.Method)
		w.Header().Set("X-Seen-Path", r.URL.RequestURI())
		w.Header().Set("X-Seen-Custom", r.Header.Get("X-Custom"))
		w.Header()["X-Seen-Forwarded"] = r.Header.Values("Forwarded")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(append([]byte("app:"), body...))
	}))
	t.Cleanup(upstream.Close)

	h := newHolder(cl)
	h.bound, h.pollInterval = bound, 10*time.Millisecond
	target, _ := url.Parse(upstream.URL)
	h.target = func(context.Context, *appv1alpha1.App) *url.URL { return target }
	woke := time.Now().Add(wakeDelay)
	h.ready = func(context.Context, *appv1alpha1.App) bool { return time.Now().After(woke) }
	return newHoldingHandler(cl, cache, logr.Discard(), h), &upstreamHits, cl
}

func TestHeldRequestIsServedByTheWokenApp(t *testing.T) {
	h, hits, cl := holdFixture(t, 150*time.Millisecond, 5*time.Second)
	req := httptest.NewRequest(http.MethodPost, "https://sleeping.onbex.co/hooks/x?a=1", strings.NewReader("payload"))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Custom", "kept")
	req.Header.Set("Forwarded", "for=203.0.113.9;host=proxy.example")
	rr := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusAccepted || rr.Body.String() != "app:payload" {
		t.Fatalf("response = %d %q, want the app's own", rr.Code, rr.Body.String())
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Fatalf("answered after %v, want it held until the wake", time.Since(start))
	}
	for header, want := range map[string]string{
		"X-Seen-Host": "sleeping.onbex.co", "X-Seen-Method": "POST", "X-Seen-Path": "/hooks/x?a=1", "X-Seen-Custom": "kept",
		"X-Seen-Forwarded": "for=203.0.113.9;host=proxy.example",
	} {
		if got := rr.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := rr.Header().Get(routingHeader); got != "" {
		t.Errorf("the app's own response carries %s: %q (w8/213)", routingHeader, got)
	}
	if hits.Load() != 1 {
		t.Errorf("upstream saw %d requests, want exactly 1", hits.Load())
	}
	if cl.patches.Load() == 0 {
		t.Error("the held request did not wake the workload")
	}
}

func TestConcurrentHeldRequestsShareOneWake(t *testing.T) {
	h, hits, cl := holdFixture(t, 150*time.Millisecond, 5*time.Second)
	const n = 5
	// The first request's patch waits until all have asked for the wake: run
	// one after another, each starts a wake of its own (w6/442).
	var once sync.Once
	cl.beforePatch = func(context.Context) { once.Do(func() { awaitSharing(t, n) }) }
	done := make(chan *httptest.ResponseRecorder, n)
	for range n {
		go func() {
			req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			done <- rr
		}()
	}
	for range n {
		if rr := <-done; rr.Code != http.StatusAccepted {
			t.Fatalf("held request = %d %s", rr.Code, rr.Body.String())
		}
	}
	if hits.Load() != n {
		t.Errorf("upstream saw %d requests, want %d", hits.Load(), n)
	}
	// The coalesced wake patches the App and its Deployment once each, not once per request.
	if p := cl.patches.Load(); p != 2 {
		t.Errorf("%d patches for %d concurrent requests, want 2; the wake must coalesce", p, n)
	}
}

// awaitSharing returns once n requests share a call: the one that runs it and
// those that wait for it.
func awaitSharing(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for goroutinesIn("singleflight.(*Group).Do(") < n {
		if time.Now().After(deadline) {
			t.Errorf("not all of %d requests shared the call within 30 s", n)
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// goroutinesIn counts the goroutines with call on their stack.
func goroutinesIn(call string) int {
	stacks := make([]byte, 1<<20)
	return strings.Count(string(stacks[:runtime.Stack(stacks, true)]), call)
}

// A wake is for every request that waits for it: when the request that started
// it leaves, the service still wakes and serves the others.
func TestAWakeGoesOnWhenTheRequestThatStartedItLeaves(t *testing.T) {
	app, dep := sleepingApp()
	cache, base := primedHostCache(t, app, dep)
	startInstance(t, base, app.Name, 0)
	cl := &countingClient{Client: base}
	h := newHolder(cl)
	h.bound, h.pollInterval = 2*time.Second, 10*time.Millisecond
	handler := newHoldingHandler(cl, cache, logr.Discard(), h)

	first, leave := context.WithCancel(t.Context())
	defer leave()
	started := make(chan struct{})
	var once sync.Once
	cl.beforePatch = func(ctx context.Context) {
		once.Do(func() {
			if _, bounded := ctx.Deadline(); !bounded {
				t.Error("the wake has no deadline")
			}
			close(started)
			awaitSharing(t, 2)
			leave()
		})
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { handler.ServeHTTP(httptest.NewRecorder(), jsonGet("/").WithContext(first)) })
	<-started

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, jsonGet("/"))
	if rr.Code != http.StatusOK || rr.Body.String() != "app:" {
		t.Fatalf("the request that stayed = %d %q, want it served by the woken app", rr.Code, rr.Body.String())
	}
}

func TestBrowsersKeepTheLoadingPage(t *testing.T) {
	h, hits, _ := holdFixture(t, 0, 5*time.Second)
	req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusServiceUnavailable || !strings.Contains(rr.Body.String(), "Application loading") {
		t.Fatalf("browser response = %d %q, want the loading page", rr.Code, rr.Body.String())
	}
	if hits.Load() != 0 {
		t.Errorf("a browser request reached the app %d times", hits.Load())
	}
}

func TestHoldIsBoundedAndAnswersAGatewayTimeout(t *testing.T) {
	h, hits, _ := holdFixture(t, time.Hour, 200*time.Millisecond)
	req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
	rr := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rr, req)
	if tag := rr.Header().Get(routingHeader); rr.Code != http.StatusGatewayTimeout || tag != routingWake {
		t.Fatalf("response = %d %q tagged %q, want 504 tagged %s", rr.Code, rr.Body.String(), tag, routingWake)
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("held for %v, want about the 200ms bound", elapsed)
	}
	if hits.Load() != 0 {
		t.Errorf("the app was reached %d times despite never becoming ready", hits.Load())
	}
}

// The hold applies to a wake only; an awake App the readiness hold routes here
// answers 502 no-deploy immediately without holding (w9/m789).
func TestAwakeUnreadyServiceIsNotHeld(t *testing.T) {
	app, dep := unreadyApp(appv1alpha1.PhaseDeploying)
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}
	h := newHolder(cl)
	h.bound = 5 * time.Second
	handler := newHoldingHandler(cl, cache, logr.Discard(), h)

	req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
	req.Header.Set("Accept", "application/json")
	rr := httptest.NewRecorder()
	start := time.Now()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadGateway || time.Since(start) > time.Second {
		t.Fatalf("awake-but-unready response = %d after %v, want an immediate 502", rr.Code, time.Since(start))
	}
	// An awake App failing its health check is not a pending wake.
	if got := rr.Header().Get(routingHeader); got != routingNoDeploy {
		t.Errorf("%s = %q, want %q", routingHeader, got, routingNoDeploy)
	}
	if got := rr.Header().Get("Retry-After"); got != "" {
		t.Errorf("Retry-After = %q, want absent", got)
	}
}

func TestHeldRequestLimitShedsToTheImmediateAnswer(t *testing.T) {
	h, _, cl := holdFixture(t, time.Hour, 5*time.Second)
	hold := newHolder(cl)
	for range maxHeldPerApp {
		release, ok := hold.admit("bex-system/sleeping")
		if !ok {
			t.Fatal("admit refused under the limit")
		}
		defer release()
	}
	if _, ok := hold.admit("bex-system/sleeping"); ok {
		t.Fatal("admit accepted past the per-App limit")
	}
	_ = h
}

// A held request reaches the port the App's Service publishes: an image-port
// App's image network, not the container default (w4/m243 t009).
func TestHeldRequestTargetsThePublishedServicePort(t *testing.T) {
	image := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "nginx", Namespace: "tea-a"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1},
		Status: appv1alpha1.AppStatus{ServingNetwork: &appv1alpha1.ImageNetworkStatus{
			Image: "nginx@sha256:x", Revision: "rev-1", PrimaryPort: 8080, Ports: []int32{8080},
		}},
	}
	if got := primaryPortName(image); got != "tcp-8080" {
		t.Fatalf("image-port target = %q, want the published 8080", got)
	}
	configured := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Port: 3000},
	}
	if got := primaryPortName(configured); got != "bex-http" {
		t.Fatalf("configured target = %q, want the configured listener", got)
	}
}

// A woken App that is ready but never reachable on its port (a dial that
// fails until the bound) is a wake timeout, not a bare bad gateway.
func TestUnreachableWokenAppAnswersAWakeTimeout(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	dead, _ := url.Parse(closed.URL)
	closed.Close()
	rr := httptest.NewRecorder()
	unreachableFixture(t, dead).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil))
	if rr.Code != http.StatusGatewayTimeout || !strings.Contains(rr.Body.String(), "did not wake in time") {
		t.Fatalf("response = %d %q, want the wake timeout", rr.Code, rr.Body.String())
	}
}

func unreachableFixture(t *testing.T, target *url.URL) http.Handler {
	t.Helper()
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseHibernated
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}
	h := newHolder(cl)
	h.bound, h.pollInterval = 300*time.Millisecond, 10*time.Millisecond
	h.target = func(context.Context, *appv1alpha1.App) *url.URL { return target }
	h.ready = func(context.Context, *appv1alpha1.App) bool { return true }
	return newHoldingHandler(cl, cache, logr.Discard(), h)
}

// startInstance stands in for the cluster behind a wake: once the App's
// Deployment is scaled up, its instance is ready after boot and its address is
// published, so the handler under test finds it as it does in production.
func startInstance(t *testing.T, cl client.Client, name string, boot time.Duration) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, "app:"+string(body))
	}))
	t.Cleanup(upstream.Close)
	addr := upstream.Listener.Addr().(*net.TCPAddr)
	go func() {
		ctx := t.Context()
		dep := &appsv1.Deployment{}
		for ptrValue(dep.Spec.Replicas, 0) < 1 {
			if ctx.Err() != nil || cl.Get(ctx, clientKey(name), dep) != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(boot)
		_ = cl.Create(ctx, &discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: dep.Namespace, Labels: map[string]string{
				discoveryv1.LabelServiceName: name,
			}},
			AddressType: discoveryv1.AddressTypeIPv4,
			Ports:       []discoveryv1.EndpointPort{{Name: new("bex-http"), Port: new(int32(addr.Port))}},
			Endpoints: []discoveryv1.Endpoint{{
				Addresses: []string{addr.IP.String()}, Conditions: discoveryv1.EndpointConditions{Ready: new(true)},
			}},
		})
		dep.Status.ReadyReplicas = 1
		_ = cl.Status().Update(ctx, dep)
	}()
}

// w34-routine/657: a deploy moves the phase of a service that still sleeps, so
// a request that finds its Deployment at zero starts a wake whatever the phase:
// a browser gets the loading page, any other client is held and served by the
// instance its request started, and the next request joins the same wake.
func TestARequestToAServiceAsleepUnderADeployWakesIt(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{
		appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying, appv1alpha1.PhaseRunning, appv1alpha1.PhaseFailed,
	} {
		for _, browserFirst := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, browser first %v", phase, browserFirst), func(t *testing.T) {
				app, dep := sleepingApp()
				app.Status.Phase = phase
				cache, cl := primedHostCache(t, app, dep)
				startInstance(t, cl, app.Name, 100*time.Millisecond)
				h := newHolder(cl)
				h.bound, h.pollInterval = 5*time.Second, 10*time.Millisecond
				handler := newHoldingHandler(cl, cache, logr.Discard(), h)

				browser := func() {
					t.Helper()
					req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
					req.Header.Set("Accept", "text/html,application/xhtml+xml")
					rr := httptest.NewRecorder()
					handler.ServeHTTP(rr, req)
					if tag := rr.Header().Get(routingHeader); rr.Code != http.StatusServiceUnavailable || tag != routingWake ||
						rr.Header().Get("Retry-After") != "5" || !strings.Contains(rr.Body.String(), "Application loading") {
						t.Fatalf("browser = %d tagged %q, want the loading page tagged %s", rr.Code, tag, routingWake)
					}
				}
				if browserFirst {
					browser()
					browser() // the Deployment is up now, and its instance is not ready
				}
				hook := httptest.NewRequest(http.MethodPost, "https://sleeping.onbex.co/hook", strings.NewReader("payload"))
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, hook)
				tag := rr.Header().Get(routingHeader)
				if rr.Code != http.StatusOK || rr.Body.String() != "app:payload" || tag != "" {
					t.Fatalf("webhook = %d %q tagged %q, want it held and served by the app", rr.Code, rr.Body.String(), tag)
				}
				stored := &appv1alpha1.App{}
				if err := cl.Get(t.Context(), clientKey("sleeping"), stored); err != nil {
					t.Fatal(err)
				}
				if !wakeInFlight(&appv1alpha1.App{ObjectMeta: stored.ObjectMeta}, time.Now()) {
					t.Errorf("no wake stamped for the other replicas: %v", stored.Annotations)
				}
			})
		}
	}
}

// w34-routine/657: a wake another replica or the operator has just started is
// joined although this replica's cached App does not show it yet: its stamp was
// written before the Deployment was scaled up.
func TestAWakeTheCachedAppDoesNotShowYetIsJoined(t *testing.T) {
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseDeploying
	cache, cl := primedHostCache(t, app, dep)
	stamp := time.Now().Add(-3 * time.Second).UTC().Format(time.RFC3339)
	stored := &appv1alpha1.App{}
	if err := cl.Get(t.Context(), clientKey("sleeping"), stored); err != nil {
		t.Fatal(err)
	}
	stored.Annotations = map[string]string{annotWakeStarted: stamp}
	if err := cl.Update(t.Context(), stored); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(t.Context(), clientKey("sleeping"), dep); err != nil {
		t.Fatal(err)
	}
	dep.Spec.Replicas = new(int32(1))
	if err := cl.Update(t.Context(), dep); err != nil {
		t.Fatal(err)
	}
	startInstance(t, cl, app.Name, 100*time.Millisecond)
	h := newHolder(cl)
	h.bound, h.pollInterval = 5*time.Second, 10*time.Millisecond

	rr := httptest.NewRecorder()
	newHoldingHandler(cl, cache, logr.Discard(), h).ServeHTTP(rr, jsonGet("/"))
	if rr.Code != http.StatusOK || rr.Body.String() != "app:" {
		t.Fatalf("response = %d %q, want it held and served by the app", rr.Code, rr.Body.String())
	}
	if err := cl.Get(t.Context(), clientKey("sleeping"), stored); err != nil {
		t.Fatal(err)
	}
	if got := stored.Annotations[annotWakeStarted]; got != stamp {
		t.Errorf("joining the wake moved its stamp from %s to %s", stamp, got)
	}
}

// w8/216: a request that arrives while a wake is already in flight joins it,
// whichever activator replica it lands on. The first request's wake moves the
// phase on, so the follow-up reads the shared wake stamp rather than the phase
// or the first replica's memory: a non-browser request is held and served by
// the app, a browser gets the wake page tagged hibernate-pending-wake, and
// neither is ever tagged no-server.
func TestRequestDuringAWakeOnAnotherReplicaJoinsIt(t *testing.T) {
	for _, first := range []string{"text/html", "application/json"} {
		t.Run("first accepts "+first, func(t *testing.T) {
			app, dep := sleepingApp()
			app.Status.Phase = appv1alpha1.PhaseHibernated
			cacheA, base := primedHostCache(t, app, dep)

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				_, _ = io.WriteString(w, "app")
			}))
			t.Cleanup(upstream.Close)
			target, _ := url.Parse(upstream.URL)
			woke := time.Now().Add(400 * time.Millisecond)
			replica := func(cache *hostCache) http.Handler {
				h := newHolder(base)
				h.bound, h.pollInterval = 5*time.Second, 10*time.Millisecond
				h.target = func(context.Context, *appv1alpha1.App) *url.URL { return target }
				h.ready = func(context.Context, *appv1alpha1.App) bool { return time.Now().After(woke) }
				return newHoldingHandler(base, cache, logr.Discard(), h)
			}

			// Replica A takes the request that finds the App hibernated.
			firstDone := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
				req.Header.Set("Accept", first)
				rr := httptest.NewRecorder()
				replica(cacheA).ServeHTTP(rr, req)
				firstDone <- rr
			}()
			// The operator sees the wake and moves the phase on.
			woken := &appv1alpha1.App{}
			deadline := time.Now().Add(2 * time.Second)
			for {
				if err := base.Get(context.Background(), clientKey("sleeping"), woken); err != nil {
					t.Fatal(err)
				}
				if woken.Annotations[annotWakeStarted] != "" {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the wake never stamped the shared wake-started annotation")
				}
				time.Sleep(5 * time.Millisecond)
			}
			woken.Status.Phase = appv1alpha1.PhaseDeploying
			if err := base.Update(context.Background(), woken); err != nil {
				t.Fatal(err)
			}

			// Replica B has no memory of that wake; it reads the App afresh.
			cacheB := newHostCache(base, logr.Discard(), "onbex.co")
			cacheB.refreshOnce(context.Background())
			b := replica(cacheB)

			html := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
			html.Header.Set("Accept", "text/html")
			page := httptest.NewRecorder()
			b.ServeHTTP(page, html)
			if tag := page.Header().Get(routingHeader); page.Code != http.StatusServiceUnavailable ||
				!strings.Contains(page.Body.String(), "Application loading") || tag != routingWake {
				t.Fatalf("browser during the wake = %d tagged %q, want the wake page tagged %s", page.Code, tag, routingWake)
			}

			api := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
			api.Header.Set("Accept", "application/json")
			held := httptest.NewRecorder()
			b.ServeHTTP(held, api)
			if tag := held.Header().Get(routingHeader); held.Code != http.StatusAccepted ||
				held.Body.String() != "app" || tag != "" {
				t.Fatalf("API client during the wake = %d %q tagged %q, want held and served by the app",
					held.Code, held.Body.String(), tag)
			}

			if rr := <-firstDone; rr.Header().Get(routingHeader) == routingNoServer {
				t.Fatalf("the request that started the wake is tagged %s", routingNoServer)
			}
		})
	}
}

// A wake stamp older than the wake window is not a wake in flight: an awake
// App failing its health check long after it woke gets the immediate 502
// no-deploy answer, and the request does not restamp the wake (w9/m789).
func TestStaleWakeStampIsNotAWakeInFlight(t *testing.T) {
	app, dep := unreadyApp(appv1alpha1.PhaseRunning)
	stale := time.Now().Add(-wakeWindow - time.Minute).UTC().Format(time.RFC3339)
	app.Annotations = map[string]string{annotWakeStarted: stale}
	cache, base := primedHostCache(t, app, dep)
	h := newHolder(base)
	h.bound = 5 * time.Second
	handler := newHoldingHandler(base, cache, logr.Discard(), h)

	req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
	req.Header.Set("Accept", "application/json")
	rr := httptest.NewRecorder()
	start := time.Now()
	handler.ServeHTTP(rr, req)
	if tag := rr.Header().Get(routingHeader); rr.Code != http.StatusBadGateway ||
		time.Since(start) > time.Second || tag != routingNoDeploy {
		t.Fatalf("response = %d tagged %q after %v, want an immediate 502 tagged %s",
			rr.Code, tag, time.Since(start), routingNoDeploy)
	}
	if got := rr.Header().Get("Retry-After"); got != "" {
		t.Errorf("Retry-After = %q, want absent", got)
	}
	stored := &appv1alpha1.App{}
	if err := base.Get(context.Background(), clientKey("sleeping"), stored); err != nil {
		t.Fatal(err)
	}
	if stored.Annotations[annotWakeStarted] != stale {
		t.Error("a request to an awake App restamped the wake")
	}
}

// w4/603: right after maintenance turns off, the route still points at the
// activator for up to a reconcile. A Running App with a ready instance gets its
// own response at once, for a browser too, and nothing is patched.
func TestReadyAppBehindALaggingRouteIsServedAtOnce(t *testing.T) {
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseRunning
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "app:"+r.Host)
	}))
	t.Cleanup(upstream.Close)
	h := newHolder(cl)
	target, _ := url.Parse(upstream.URL)
	h.target = func(context.Context, *appv1alpha1.App) *url.URL { return target }
	h.ready = func(context.Context, *appv1alpha1.App) bool { return true }
	handler := newHoldingHandler(cl, cache, logr.Discard(), h)

	for _, accept := range []string{"application/json", "text/html"} {
		req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
		req.Header.Set("Accept", accept)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || rr.Body.String() != "app:sleeping.onbex.co" {
			t.Fatalf("Accept %s: response = %d %q, want the app's own 200", accept, rr.Code, rr.Body.String())
		}
		if tag := rr.Header().Get(routingHeader); tag != "" {
			t.Errorf("Accept %s: %s = %q on the app's own response", accept, routingHeader, tag)
		}
	}
	if n := cl.patches.Load(); n != 0 {
		t.Errorf("serving a ready App patched %d objects, want none", n)
	}
}

// w33/048: "After you disable your onrender.com subdomain, all requests to it
// receive a 404 response. These requests do not reach your service"
// (render.com/docs/custom-domains). Status still names the host here, as it
// does until the rollout that the change starts has ended.
func TestATurnedOffSubdomainNeverReachesTheService(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{
		appv1alpha1.PhaseRunning, appv1alpha1.PhaseDeploying, appv1alpha1.PhaseHibernated,
	} {
		t.Run(string(phase), func(t *testing.T) {
			app, dep := sleepingApp()
			app.Status.Phase = phase
			app.Spec.SubdomainPolicy = appv1alpha1.SubdomainPolicyDisabled
			cache, base := primedHostCache(t, app, dep)
			cl := &countingClient{Client: base}
			h := newHolder(cl)
			h.bound, h.pollInterval = 200*time.Millisecond, 10*time.Millisecond
			h.ready = func(context.Context, *appv1alpha1.App) bool { return true }
			h.target = func(context.Context, *appv1alpha1.App) *url.URL {
				t.Error("the request was sent on to the service")
				return nil
			}
			handler := newHoldingHandler(cl, cache, logr.Discard(), h)

			for _, accept := range []string{"application/json", "text/html"} {
				req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
				req.Header.Set("Accept", accept)
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, req)
				if tag := rr.Header().Get(routingHeader); rr.Code != http.StatusNotFound ||
					tag != routingNoServer || rr.Body.String() != unknownHostText {
					t.Errorf("Accept %s: response = %d tagged %q %q, want the %s 404",
						accept, rr.Code, tag, rr.Body.String(), routingNoServer)
				}
			}
			if n := cl.patches.Load(); n != 0 {
				t.Errorf("requests to a turned-off subdomain patched %d objects, want none", n)
			}
		})
	}
}

// A hibernated App still wakes even when a stale Deployment reads ready.
func TestHibernatedAppStillWakesWhenReadyReadsTrue(t *testing.T) {
	app, dep := sleepingApp()
	app.Status.Phase = appv1alpha1.PhaseHibernated
	cache, base := primedHostCache(t, app, dep)
	cl := &countingClient{Client: base}
	h := newHolder(cl)
	h.ready = func(context.Context, *appv1alpha1.App) bool { return true }
	handler := newHoldingHandler(cl, cache, logr.Discard(), h)

	req := httptest.NewRequest(http.MethodGet, "https://sleeping.onbex.co/", nil)
	req.Header.Set("Accept", "text/html")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if cl.patches.Load() == 0 {
		t.Fatal("a hibernated App was not woken")
	}
}

// w4/636: a static site that has served and reaches the activator unsuspended
// (a resume, or the handover after a publish) gets the static-server's own
// response for its host, not the first-deploy page; nothing is patched.
func TestServedStaticSiteIsProxiedToTheStaticServer(t *testing.T) {
	app := firstDeployApp()
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Status.Phase, app.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-1"
	cl := &countingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()}
	cache := newHostCache(cl, logr.Discard(), "onbex.co")
	cache.refreshOnce(context.Background())

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "site:"+r.Host+r.URL.Path)
	}))
	t.Cleanup(upstream.Close)
	h := newHolder(cl)
	h.static, _ = url.Parse(upstream.URL)
	handler := newHoldingHandler(cl, cache, logr.Discard(), h)

	for _, accept := range []string{"text/html", "application/json"} {
		req := httptest.NewRequest(http.MethodGet, "https://first.onbex.co/about", nil)
		req.Header.Set("Accept", accept)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || rr.Body.String() != "site:first.onbex.co/about" {
			t.Fatalf("Accept %s: response = %d %q, want the site's own page", accept, rr.Code, rr.Body.String())
		}
	}
	if cl.patches.Load() != 0 {
		t.Errorf("serving a static site patched %d objects", cl.patches.Load())
	}

	// A site that never served answers 502 no-deploy (w9/m789).
	app.Status.ActiveRevision = ""
	cl2 := &countingClient{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()}
	cache2 := newHostCache(cl2, logr.Discard(), "onbex.co")
	cache2.refreshOnce(context.Background())
	rr := httptest.NewRecorder()
	newHoldingHandler(cl2, cache2, logr.Discard(), h).ServeHTTP(rr, firstDeployRequest())
	if rr.Code != http.StatusBadGateway ||
		rr.Header().Get(routingHeader) != routingNoDeploy ||
		rr.Header().Get("Retry-After") != "" ||
		rr.Body.String() != noDeployText {
		t.Fatalf("never-served site = %d routing %q Retry-After %q %q, want 502 no-deploy",
			rr.Code, rr.Header().Get(routingHeader), rr.Header().Get("Retry-After"), rr.Body.String())
	}
}

func TestStaticServerURL(t *testing.T) {
	const wantStatic = "http://bex-static-server.bex-system.svc:8080"
	if u := staticServerURL("bex-static-server", "bex-system", ""); u == nil || u.String() != wantStatic {
		t.Fatalf("static-server URL = %v", u)
	}
	if staticServerURL("", "bex-system", "8080") != nil {
		t.Fatal("an unset service must leave no static-server")
	}
}

// On wake, kube-proxy can still send a ClusterIP dial to the only serving
// endpoint it knew about: the previous pod, partway through preStop (w7/m1027).
func TestHeldRequestBypassesDrainingPod(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Host)
	}))
	defer upstream.Close()
	app, dep := sleepingApp()
	dep.Status.ReadyReplicas = 1
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.PortMode = appv1alpha1.PortModeWebImageV1
	app.Status.ServingNetwork = &appv1alpha1.ImageNetworkStatus{
		PrimaryPort: 8080, Ports: []int32{8080, 9000}, Revision: "rev-1", Image: "test",
	}
	addr := upstream.Listener.Addr().(*net.TCPAddr)
	slice := &discoveryv1.EndpointSlice{
		ObjectMeta: metav1.ObjectMeta{Name: "wake", Namespace: app.Namespace, Labels: map[string]string{
			discoveryv1.LabelServiceName: app.Name,
		}},
		AddressType: discoveryv1.AddressTypeIPv4,
		Ports: []discoveryv1.EndpointPort{
			{Name: new("tcp-9000"), Port: new(int32(9000))},
			{Name: new("tcp-8080"), Port: new(int32(addr.Port))},
		},
		Endpoints: []discoveryv1.Endpoint{
			{Addresses: []string{"127.0.0.2"}, Conditions: discoveryv1.EndpointConditions{
				Ready: new(true), Terminating: new(true),
			}},
			{Addresses: []string{"127.0.0.3"}, Conditions: discoveryv1.EndpointConditions{Ready: new(false)}},
			{Addresses: []string{addr.IP.String()}, Conditions: discoveryv1.EndpointConditions{Ready: new(true)}},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(dep, slice).Build()
	h := newHolder(cl)
	h.bound = time.Second
	rr := httptest.NewRecorder()
	h.serve(rr, jsonGet("/"), app, app.Namespace+"/"+app.Name)
	if rr.Code != http.StatusOK || rr.Body.String() != "sleeping.onbex.co" {
		t.Fatalf("held response = %d %q, want the ready endpoint's answer", rr.Code, rr.Body.String())
	}

	slice.Endpoints = slice.Endpoints[:2]
	if err := cl.Update(t.Context(), slice); err != nil {
		t.Fatal(err)
	}
	if target := h.readyTarget(t.Context(), app); target != nil {
		t.Fatalf("deployment still ready but only unready or draining endpoints remain: got %v", target)
	}
}
