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
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	corev1 "k8s.io/api/core/v1"
)

// errNoAnswer is a read that got no answer from its registry.
var errNoAnswer = errors.New("i/o timeout")

// w21/m394 t014 (R25-04): a tenant's registry that accepts a connection and
// never answers holds the reconcile worker that reads it for the whole 5 s
// read budget, every attempt, from every App of the tenant. With 2 workers, 14
// such Apps kept both busy and every other tenant's reconcile queued behind
// them.

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newTestGate() (*registryReadGate, *fakeClock) {
	clock := &fakeClock{now: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)}
	g := newRegistryReadGate()
	g.now = clock.Now
	return g, clock
}

func TestRegistryReadGateCapsReadsPerHostAndPerWorkspace(t *testing.T) {
	g, _ := newTestGate()
	releaseA, _, ok := g.acquire("tarpit.example", "ws-1")
	if !ok {
		t.Fatal("first read refused")
	}
	if _, wait, ok := g.acquire("tarpit.example", "ws-2"); ok || wait <= 0 {
		t.Fatalf("a second read of one host = ok %v wait %v, want busy with a retry delay", ok, wait)
	}
	if _, _, ok := g.acquire("other.example", "ws-1"); ok {
		t.Fatal("a second read by one workspace was admitted")
	}
	releaseB, _, ok := g.acquire("other.example", "ws-2")
	if !ok {
		t.Fatal("an unrelated host and workspace was refused")
	}
	releaseA(nil)
	releaseB(nil)
	if _, _, ok := g.acquire("tarpit.example", "ws-1"); !ok {
		t.Fatal("a released host stayed busy")
	}
}

func TestRegistryReadGateBreaksAFailingHostWithBackoff(t *testing.T) {
	g, clock := newTestGate()
	fail := func(host string) {
		t.Helper()
		release, _, ok := g.acquire(host, "ws-"+host)
		if !ok {
			t.Fatalf("read of %s refused", host)
		}
		release(errNoAnswer)
	}
	fail("tarpit.example")
	if _, wait, ok := g.acquire("tarpit.example", "ws-1"); ok || wait != 30*time.Second {
		t.Fatalf("after one failure: ok %v wait %v, want refused for 30s", ok, wait)
	}
	// The healthy registries are untouched by it.
	for _, host := range []string{"registry-1.docker.io", "ghcr.io", "registry.bex"} {
		release, _, ok := g.acquire(host, "ws-"+host)
		if !ok {
			t.Fatalf("%s refused while another host's breaker is open", host)
		}
		release(nil)
	}
	clock.Advance(31 * time.Second)
	fail("tarpit.example")
	if _, wait, ok := g.acquire("tarpit.example", "ws-1"); ok || wait != 60*time.Second {
		t.Fatalf("after two failures: ok %v wait %v, want refused for 60s", ok, wait)
	}
	clock.Advance(61 * time.Second)
	for range 8 {
		fail("tarpit.example")
		clock.Advance(imageRegistryRetryMax + time.Second) // past the window, inside the memory
	}
	fail("tarpit.example")
	if _, wait, _ := g.acquire("tarpit.example", "ws-1"); wait != imageRegistryRetryMax {
		t.Fatalf("breaker window = %v, want it capped at %v", wait, imageRegistryRetryMax)
	}
	// An answer, even a refusal, closes it.
	clock.Advance(imageRegistryRetryMax + time.Second)
	release, _, ok := g.acquire("tarpit.example", "ws-1")
	if !ok {
		t.Fatal("the breaker did not close after its window")
	}
	release(nil)
	if release, _, ok := g.acquire("tarpit.example", "ws-1"); !ok {
		t.Fatal("a host that answered is still broken")
	} else {
		release(nil)
	}
}

func TestRegistryReadGateForgetsAHostThatStayedQuiet(t *testing.T) {
	g, clock := newTestGate()
	fail := func() {
		t.Helper()
		release, _, ok := g.acquire("tarpit.example", "ws-1")
		if !ok {
			t.Fatal("read refused")
		}
		release(errNoAnswer)
	}
	fail()
	clock.Advance(31 * time.Second)
	fail()
	clock.Advance(61 * time.Second)
	fail() // three failures in a row: a 120 s window
	// Quiet for longer than the window plus the memory: the next failure is a first one.
	clock.Advance(120*time.Second + registryHostMemory + time.Second)
	fail()
	if _, wait, ok := g.acquire("tarpit.example", "ws-1"); ok || wait != imageRegistryRetry {
		t.Fatalf("after a long quiet: ok %v wait %v, want a fresh %v window", ok, wait, imageRegistryRetry)
	}
}

// A read that bex stops, or that ends where a decoder is needed, says nothing
// about its host: the failures before it stand, and a host without any is
// forgotten.
func TestRegistryReadGateKeepsAHostsRecordThroughAnUnfinishedRead(t *testing.T) {
	noAnswer := registry.NewTransientError(errNoAnswer, 0)
	stopped, stop := context.WithCancel(t.Context())
	stop()
	for name, unfinished := range map[string]struct {
		ctx context.Context
		err error
	}{
		"stopped":         {stopped, noAnswer},
		"needs a decoder": {t.Context(), registry.ErrNeedsLayerDecoder},
	} {
		t.Run(name, func(t *testing.T) {
			g, clock := newTestGate()
			read := func(ctx context.Context, answer error) {
				t.Helper()
				if err := gatedRegistryRead(ctx, g, "tarpit.example", "ws-1", func() error { return answer }); !errors.Is(err, answer) {
					t.Fatalf("err = %v, want the read's own", err)
				}
			}
			read(unfinished.ctx, unfinished.err)
			if len(g.hosts) != 0 {
				t.Errorf("the gate remembers %d hosts after an unfinished read, want none", len(g.hosts))
			}
			read(t.Context(), noAnswer)
			clock.Advance(imageRegistryRetry + time.Second)
			read(unfinished.ctx, unfinished.err)
			read(t.Context(), noAnswer)
			if _, wait, ok := g.acquire("tarpit.example", "ws-1"); ok || wait != 2*imageRegistryRetry {
				t.Fatalf("after two failures around an unfinished read: ok %v wait %v, want refused for %v", ok, wait, 2*imageRegistryRetry)
			}
		})
	}
}

func TestRegistryReadGateForgetsIdleHosts(t *testing.T) {
	g, clock := newTestGate()
	for i := range 2000 {
		release, _, ok := g.acquire(fmt.Sprintf("tarpit-%d.example", i), fmt.Sprintf("ws-%d", i))
		if !ok {
			t.Fatal("refused")
		}
		release(errNoAnswer)
		clock.Advance(time.Second)
	}
	clock.Advance(time.Hour)
	release, _, _ := g.acquire("fresh.example", "ws-fresh")
	release(nil)
	if n := len(g.hosts); n > 600 {
		t.Fatalf("the gate remembers %d hosts, want old failures forgotten", n)
	}
}

func TestPerAppRegistryBackoffDoublesAndResets(t *testing.T) {
	g, _ := newTestGate()
	got := make([]time.Duration, 0, 7)
	for range 7 {
		got = append(got, registry.RetryDelay(g.appFailed("ns/app")))
	}
	want := []time.Duration{30 * time.Second, 60 * time.Second, 120 * time.Second, 240 * time.Second,
		imageRegistryRetryMax, imageRegistryRetryMax, imageRegistryRetryMax}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("delays = %v, want %v", got, want)
		}
	}
	g.appSucceeded("ns/app")
	if d := registry.RetryDelay(g.appFailed("ns/app")); d != imageRegistryRetry {
		t.Fatalf("after a success the delay is %v, want %v", d, imageRegistryRetry)
	}
	if other := registry.RetryDelay(g.appFailed("ns/other")); other != imageRegistryRetry {
		t.Fatalf("another App's first failure = %v", other)
	}
}

// tarpitTransport answers fast.example at once from a real-shaped registry and
// holds every other host's read until release (or the request's own context).
type tarpitTransport struct {
	fast     *http.Client
	release  chan struct{}
	inflight atomic.Int32 // concurrent reads inside the tarpit
	peak     atomic.Int32
	entered  atomic.Int32
}

func (tp *tarpitTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "fast.example" {
		return tp.fast.Transport.RoundTrip(r)
	}
	now := tp.inflight.Add(1)
	defer tp.inflight.Add(-1)
	tp.entered.Add(1)
	for {
		peak := tp.peak.Load()
		if now <= peak || tp.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	select {
	case <-tp.release:
	case <-r.Context().Done():
	}
	return nil, errors.New("tarpit: no answer")
}

func tarpitApp(workspace, name, image string) *appv1alpha1.App {
	app := webImageApp(1)
	app.Namespace, app.Name, app.Spec.Image = workspace, name, image
	app.UID = types.UID("uid-" + name)
	return app
}

// With two workers, a tenant whose registry never answers must leave a worker
// for everyone else: each call returns at once instead of waiting in the
// tarpit, and an unrelated tenant's read goes through while it is held.
func TestTarpitRegistryCannotHoldEveryWorker(t *testing.T) {
	tp := &tarpitTransport{fast: imageConfigRegistry(t, `"80/tcp":{}`), release: make(chan struct{})}
	r := &AppReconciler{HTTPClient: &http.Client{Transport: tp}, MaxConcurrentReconciles: 2}

	var wg sync.WaitGroup
	var busy atomic.Int32
	for i := range 10 {
		app := tarpitApp("ws-attacker", fmt.Sprintf("t%d", i), fmt.Sprintf("tarpit-%d.example/img:1", i%2))
		wg.Go(func() {
			_, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image)
			if _, turnedAway := errors.AsType[*registryBusyError](err); turnedAway {
				busy.Add(1)
			}
		})
	}
	NewWithT(t).Eventually(func() bool { return tp.entered.Load() > 0 }, 5*time.Second, 2*time.Millisecond).
		Should(BeTrue(), "no read reached the tarpit")
	// Let every other call finish: before the change each one waits inside.
	time.Sleep(300 * time.Millisecond)
	if peak := tp.peak.Load(); peak > 1 {
		t.Fatalf("%d reads sat in the tarpit at once, want at most 1 for one workspace", peak)
	}

	other := tarpitApp("ws-other", "healthy", "fast.example/img:1")
	start := time.Now()
	if _, port, err := r.resolveImageNetwork(t.Context(), other, other.Spec.Image); err != nil || port == 0 {
		t.Fatalf("an unrelated tenant's read while the tarpit is held = port %d, %v", port, err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("the unrelated read took %v", time.Since(start))
	}
	close(tp.release)
	wg.Wait()
	if got := busy.Load(); got < 8 {
		t.Fatalf("%d of 10 attacker reads came back as an immediate busy answer, want at least 8", got)
	}
}

// A tenant that holds several hosts is still one workspace: its second host
// does not get a second concurrent read.
func TestOneWorkspaceCannotReadSeveralTarpitsAtOnce(t *testing.T) {
	tp := &tarpitTransport{fast: imageConfigRegistry(t, `"80/tcp":{}`), release: make(chan struct{})}
	r := &AppReconciler{HTTPClient: &http.Client{Transport: tp}, MaxConcurrentReconciles: 2}
	var wg sync.WaitGroup
	for i := range 6 {
		app := tarpitApp("ws-attacker", fmt.Sprintf("m%d", i), fmt.Sprintf("many-%d.example/img:1", i))
		wg.Go(func() { _, _, _ = r.resolveImageNetwork(t.Context(), app, app.Spec.Image) })
	}
	time.Sleep(300 * time.Millisecond)
	if peak := tp.peak.Load(); peak > 1 {
		t.Fatalf("one workspace had %d reads inside tarpits at once, want 1", peak)
	}
	close(tp.release)
	wg.Wait()
}

// The platform's own reads and Docker Hub are not another tenant's problem: a
// broken host's breaker never touches them.
func TestFailingTenantHostDoesNotDelayDockerHubOrGHCR(t *testing.T) {
	tp := &tarpitTransport{fast: imageConfigRegistry(t, `"80/tcp":{}`), release: make(chan struct{})}
	close(tp.release) // the tarpit answers (with an error) at once, so its host trips the breaker
	r := &AppReconciler{HTTPClient: &http.Client{Transport: tp}, MaxConcurrentReconciles: 2}
	bad := tarpitApp("ws-a", "bad", "tarpit.example/img:1")
	if _, _, err := r.resolveImageNetwork(t.Context(), bad, bad.Spec.Image); err == nil {
		t.Fatal("a failing host resolved")
	}
	before := tp.entered.Load()
	again := tarpitApp("ws-b", "bad2", "tarpit.example/img:1")
	_, _, err := r.resolveImageNetwork(t.Context(), again, again.Spec.Image)
	var busy *registryBusyError
	if !errors.As(err, &busy) || busy.retryAfter <= 0 {
		t.Fatalf("a failing host's next read = %v, want a busy answer with a retry delay", err)
	}
	if tp.entered.Load() != before {
		t.Fatal("the open breaker still let a read reach the failing host")
	}
	for _, host := range []string{"fast.example"} {
		app := tarpitApp("ws-c", "ok-"+host, host+"/img:1")
		if _, _, err := r.resolveImageNetwork(t.Context(), app, app.Spec.Image); err != nil {
			t.Fatalf("%s read after a failing host = %v", host, err)
		}
	}
}

// imageRegistryWait backs a failing App off, doubling, and a busy answer is a
// short retry that does not count as a failure.
func TestImageRegistryWaitBacksOffPerApp(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := webImageApp(1)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme}
	transient := func() error {
		return registry.NewTransientError(errors.New("registry timeout"), 0)
	}
	got := make([]time.Duration, 0, 5)
	for range 5 {
		res, waiting := r.imageRegistryWait(t.Context(), app, transient())
		if !waiting {
			t.Fatal("a transient failure did not wait")
		}
		got = append(got, res.RequeueAfter)
	}
	want := []time.Duration{30 * time.Second, 60 * time.Second, 120 * time.Second, 240 * time.Second, imageRegistryRetryMax}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("requeues = %v, want %v", got, want)
		}
	}
	// A busy answer retries soon and leaves the failure count alone.
	res, waiting := r.imageRegistryWait(t.Context(), app, &registryBusyError{retryAfter: 5 * time.Second})
	if !waiting || res.RequeueAfter < 5*time.Second || res.RequeueAfter > 10*time.Second {
		t.Fatalf("busy = %v waiting %v, want about 5s", res.RequeueAfter, waiting)
	}
	if res, _ := r.imageRegistryWait(t.Context(), app, transient()); res.RequeueAfter != imageRegistryRetryMax {
		t.Fatalf("a busy answer reset the failure count: next requeue %v", res.RequeueAfter)
	}
	ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || app.Status.Phase != appv1alpha1.PhaseDeploying {
		t.Fatalf("phase %q ready %+v, want Deploying with a waiting reason", app.Status.Phase, ready)
	}
	// A read that answered, successfully or with a refusal, starts the App over.
	for name, err := range map[string]error{"success": nil, "refusal": &registry.RefusedError{Status: http.StatusNotFound}} {
		if res, waiting := r.imageRegistryWait(t.Context(), app, err); waiting {
			t.Fatalf("%s waited %v", name, res.RequeueAfter)
		}
		if res, _ := r.imageRegistryWait(t.Context(), app, transient()); res.RequeueAfter != imageRegistryRetry {
			t.Fatalf("after a %s the next requeue = %v, want %v", name, res.RequeueAfter, imageRegistryRetry)
		}
	}
}

// A read the controller itself cancelled (a shutdown, a requeue) is not the
// registry's failure: it must not open the host's breaker.
func TestACancelledReadDoesNotOpenTheBreaker(t *testing.T) {
	tp := &tarpitTransport{fast: imageConfigRegistry(t, `"80/tcp":{}`), release: make(chan struct{})}
	r := &AppReconciler{HTTPClient: &http.Client{Transport: tp}}
	ctx, cancel := context.WithCancel(t.Context())
	app := tarpitApp("ws-a", "cancelled", "tarpit.example/img:1")
	done := make(chan error, 1)
	go func() {
		_, _, err := r.resolveImageNetwork(ctx, app, app.Spec.Image)
		done <- err
	}()
	NewWithT(t).Eventually(func() bool { return tp.entered.Load() > 0 }, 5*time.Second, 2*time.Millisecond).
		Should(BeTrue(), "the read never reached the tarpit")
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled read resolved")
	}
	if release, wait, ok := r.registryReads().acquire("tarpit.example", "ws-b"); !ok {
		t.Fatalf("the host is closed for %v after a read this process cancelled", wait)
	} else {
		release(nil)
	}
}

// A registry wait ends once it has lasted the rollout budget from its own
// start, whether the registry failed the read or the gate turned it away; a
// refusal, a success or a wait that is another release's never expires it, and
// neither does a release that started long before its wait did: a git-built
// image's release starts before its build (w4/692).
func TestRegistryWaitExpiresAtTheRolloutBudget(t *testing.T) {
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	budget := registryWaitBound
	transient := registry.NewTransientError(errors.New("connection refused"), 0)
	busy := &registryBusyError{host: "docker.io", retryAfter: time.Minute}
	app := func(gen int64) *appv1alpha1.App {
		a := webImageApp(1)
		a.Status.ReleaseGeneration = 3
		a.Status.RegistryWait = &appv1alpha1.RegistryWaitStatus{Generation: gen, Since: metav1.NewTime(start)}
		return a
	}
	builtLong := app(3)
	builtLong.Status.ReleaseStart = &appv1alpha1.ReleaseStart{Generation: 3, StartedAt: start.Add(-2 * budget).Format(time.RFC3339)}
	for _, tc := range []struct {
		name    string
		app     *appv1alpha1.App
		err     error
		elapsed time.Duration
		want    bool
	}{
		{"a failed read within the budget", app(3), transient, budget - time.Second, false},
		{"a failed read at the budget", app(3), transient, budget, true},
		{"a turned-away read past the budget", app(3), busy, budget + time.Minute, true},
		{"a credential not active yet at the budget", app(3), errRegistryCredentialPending, budget, true},
		{"an unread credential within the budget", app(3), &clusterReadError{errNoAnswer}, budget - time.Second, false},
		{"an unread credential at the budget", app(3), &clusterReadError{errNoAnswer}, budget, true},
		{"an unusable image past the budget", app(3), &registry.UnusableImageError{Platform: "linux/amd64"}, 2 * budget, false},
		{"a refusal past the budget", app(3), &registry.RefusedError{Status: http.StatusNotFound}, 2 * budget, false},
		{"a success past the budget", app(3), nil, 2 * budget, false},
		{"another release's wait", app(2), transient, 2 * budget, false},
		{"no wait yet", func() *appv1alpha1.App { a := app(3); a.Status.RegistryWait = nil; return a }(), transient, 2 * budget, false},
		{"a release that started a build ago", builtLong, transient, time.Minute, false},
	} {
		if got := registryWaitExpired(tc.app, tc.err, start.Add(tc.elapsed)); got != tc.want {
			t.Errorf("%s: expired = %v, want %v", tc.name, got, tc.want)
		}
	}
	err := registryUnreachableError(app(3), "ghcr.io/acme/web:v1", transient)
	if imageMetadataFailureReason(err) != appv1alpha1.ReasonImagePullFailed {
		t.Errorf("reason = %q, want %q", imageMetadataFailureReason(err), appv1alpha1.ReasonImagePullFailed)
	}
	if want := "The registry ghcr.io did not answer the read of the image ghcr.io/acme/web:v1 for 15 minutes"; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("message = %q, want it to open %q", err.Error(), want)
	}
}

// The gate remembers that bex's proxy stopped a host's last read, for the Apps
// whose own reads it turns away, until a read of that host ends otherwise.
func TestABusyReadSaysWhetherTheProxyStoppedTheLastOne(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)}
	g := newRegistryReadGate()
	g.now = clock.Now
	read := func(err error) error {
		return gatedRegistryRead(t.Context(), g, "ghcr.io", "ws-1", func() error { return err })
	}
	atProxy := registry.NewTransientError(fmt.Errorf("get: %w", netutil.ErrProxyAtCapacity), 0)
	for _, tc := range []struct {
		failure error
		want    bool
	}{{atProxy, true}, {registry.NewTransientError(errNoAnswer, 0), false}, {atProxy, true}} {
		if err := read(tc.failure); !errors.Is(err, tc.failure) {
			t.Fatalf("the gate turned away a read past its window: %v", err)
		}
		busy, ok := errors.AsType[*registryBusyError](read(nil))
		if !ok || busy.atProxy != tc.want {
			t.Errorf("after %v: busy = %+v, want atProxy %v", tc.failure, busy, tc.want)
		}
		clock.Advance(imageRegistryRetryMax)
	}
	if err := read(nil); err != nil || g.stoppedAtProxy("ghcr.io") {
		t.Errorf("after an answered read: err = %v, stoppedAtProxy = %v", err, g.stoppedAtProxy("ghcr.io"))
	}
}

// A registry wait that expires on a 429 fails as Render's "Rate limited (429
// error)" with its remedies, and one that expires on a read bex's own proxy
// stopped as the platform's failure (w27/014), whether the last read was that
// one or one the gate turned away after it; any other wait still fails as
// unreachable, and all fail under ImagePullFailed (w4/m669).
func TestAnExpiredRegistryWaitNamesItsLastRead(t *testing.T) {
	const image = "docker.io/library/nginx:1.27"
	throttled := registry.NewTransientError(errors.New("rate limited"), 0)
	throttled.Status = http.StatusTooManyRequests
	refused := registry.NewTransientError(errors.New("connection refused"), 0)
	atProxy := registry.NewTransientError(&url.Error{Op: "Get", URL: "https://docker.io/v2/", Err: &net.OpError{Op: "proxyconnect", Net: "tcp",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}}}, 0)
	timedOut := registry.NewTransientError(&url.Error{Op: "Get", URL: "https://docker.io/v2/", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}}, 0)
	busy := &registryBusyError{host: "docker.io", retryAfter: time.Minute}
	// after is an App whose wait recorded reads that ended in errs, in order.
	after := func(errs ...error) *appv1alpha1.App {
		a := webImageApp(1)
		a.Status.Phase = appv1alpha1.PhaseDeploying
		for _, err := range errs {
			reason, msg := registryWaitStall(a, err)
			a.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: msg}}
		}
		return a
	}
	const rateLimited = "The registry docker.io rate-limited the pull of the image " + image + " (HTTP 429). Wait for the rate limit to reset, " +
		"use a registry credential for an account with a higher rate limit, or mirror the image to another registry"
	const unreachable = "The registry docker.io did not answer the read of the image " + image + " for 15 minutes. " +
		"Wait and deploy again, or check the registry provider's status page"
	const platform = "The image " + image + " could not be pulled because of an internal system error, not a problem with your code or settings. Deploy again to retry"
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		err  error
		want string
	}{
		{"the last read answered 429", after(refused), throttled, rateLimited},
		{"a read turned away after a 429", after(throttled), busy, rateLimited},
		{"the last read was refused a connection after a 429", after(throttled), refused, unreachable},
		{"a read turned away after an unanswered one", after(refused), busy, unreachable},
		{"the last read could not reach bex's proxy", after(refused), atProxy, platform},
		{"a read turned away after one that could not reach bex's proxy", after(atProxy), busy, platform},
		{"two reads turned away after it", after(atProxy, busy), busy, platform},
		{"every read turned away while bex's proxy is down", after(), &registryBusyError{host: "docker.io", retryAfter: time.Minute, atProxy: true}, platform},
		{"the registry timed out after bex's proxy came back", after(atProxy), timedOut, unreachable},
		{"a read turned away after the registry timed out", after(timedOut), busy, unreachable},
		{"the credential could not be read from the cluster", after(throttled), &clusterReadError{errNoAnswer}, platform},
		{"the registry timed out once the credential was read", after(&clusterReadError{errNoAnswer}), timedOut, unreachable},
	} {
		err := registryUnreachableError(tc.app, image, tc.err)
		if err.Error() != tc.want {
			t.Errorf("%s: message = %q, want %q", tc.name, err.Error(), tc.want)
		}
		if got := imageMetadataFailureReason(err); got != appv1alpha1.ReasonImagePullFailed {
			t.Errorf("%s: reason = %q, want %q", tc.name, got, appv1alpha1.ReasonImagePullFailed)
		}
		if code, _, ok := appv1alpha1.ParseDeployReason(err.Error()); !ok {
			t.Errorf("%s: %q parses as no deploy reason, so the dashboard cannot word it (code %q)", tc.name, err.Error(), code)
		}
	}
}

// The wait's start is its first failed or turned-away read, written to status
// so a fresh reconciler (a manager restart) keeps it; no requeue sleeps past
// the bound, a newer release starts its own wait and an answer ends it
// (w4/692).
func TestImageRegistryWaitRecordsItsStart(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := webImageApp(1)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithStatusSubresource(app).Build()
	clock := &fakeClock{now: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}
	reconciler := func() *AppReconciler {
		r := &AppReconciler{Client: cl, Scheme: scheme}
		r.registryReads().now = clock.Now
		return r
	}
	transient := func() error { return registry.NewTransientError(errors.New("connection refused"), 0) }
	wait := func(r *AppReconciler, err error) (time.Duration, bool) {
		t.Helper()
		res, waiting := r.imageRegistryWait(t.Context(), app, err)
		return res.RequeueAfter, waiting
	}

	r := reconciler()
	if _, waiting := wait(r, transient()); !waiting {
		t.Fatal("the first failure did not wait")
	}
	began := clock.now
	stored := &appv1alpha1.App{}
	if err := cl.Get(t.Context(), types.NamespacedName{Name: app.Name, Namespace: app.Namespace}, stored); err != nil ||
		stored.Status.RegistryWait == nil || stored.Status.RegistryWait.Generation != 1 || !stored.Status.RegistryWait.Since.Time.Equal(began) {
		t.Fatalf("stored registryWait = %+v (%v), want generation 1 since %v", stored.Status.RegistryWait, err, began)
	}

	// After a restart the wait keeps its start, and the requeue stops at the
	// bound: a failure two minutes before it backs off 30s, a busy answer
	// 30s before it requeues at the bound, not a minute later.
	clock.Advance(registryWaitBound - 2*time.Minute)
	r = reconciler()
	if requeue, waiting := wait(r, transient()); !waiting || requeue != imageRegistryRetry || !app.Status.RegistryWait.Since.Time.Equal(began) {
		t.Fatalf("after a restart: requeue %v waiting %v since %v, want a %v wait since %v", requeue, waiting, app.Status.RegistryWait.Since, imageRegistryRetry, began)
	}
	clock.Advance(90 * time.Second)
	if requeue, waiting := wait(r, &registryBusyError{retryAfter: time.Minute}); !waiting || requeue != 30*time.Second {
		t.Fatalf("a busy answer 30s before the bound requeued %v (waiting %v), want 30s", requeue, waiting)
	}
	clock.Advance(30 * time.Second)
	if !registryWaitExpired(app, transient(), clock.now) {
		t.Fatal("the wait did not expire at the bound")
	}

	// A newer release waits afresh; an answer ends the wait.
	app.Status.ReleaseGeneration = 2
	if _, waiting := wait(r, transient()); !waiting || app.Status.RegistryWait.Generation != 2 || registryWaitExpired(app, transient(), clock.now) {
		t.Fatalf("a newer release did not start its own wait: %+v", app.Status.RegistryWait)
	}
	if _, waiting := wait(r, nil); waiting || app.Status.RegistryWait != nil {
		t.Fatalf("an answered read left the wait: waiting %v, %+v", waiting, app.Status.RegistryWait)
	}
}
