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

// bex-activator is the shared public interstitial responder. For an
// auto-hibernated free-tier App it wakes the Deployment and returns 503 with a
// retry hint. For an App in maintenance mode it serves the default or bounded
// custom maintenance page without touching the App or workload.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"golang.org/x/sync/singleflight"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/bex-co/bex/lego/operator/internal/appwatch"
	"github.com/bex-co/bex/lego/operator/internal/notserving"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// annotLastActive aliases the canonical annotation in lego/types (v1alpha1),
// shared with the App controller, which advances it while the App is awake.
const annotLastActive = appv1alpha1.AnnotationLastActive

// annotWakeStarted aliases the canonical annotation in lego/types (v1alpha1),
// which the App controller stamps too. A wake moves the phase on, and the
// activator runs as more than one replica, so a request that arrives during the
// cold start, on this replica or another, reads "a wake is in flight" from this
// stamp rather than from the phase or one process's memory (w8/216).
const annotWakeStarted = appv1alpha1.AnnotationWakeStarted

// wakeWindow is how long after annotWakeStarted a request is treated as joining
// that wake: the hold bound plus the slack the per-process waking entry keeps.
const wakeWindow = holdBound + 30*time.Second

// wakeTimeout bounds the reads and patches that start a wake.
const wakeTimeout = 10 * time.Second

const (
	customPageTimeout = 5 * time.Second
	customPageMaxSize = 1 << 20 // 1 MiB
	maxRedirects      = 5

	// Custom-page snapshot cache (round-11 #4): a maintenance host's custom
	// page is fetched at most once per TTL no matter the public request volume,
	// one fetch is shared by concurrent requests (singleflight), the process
	// holds a bounded number of origin fetches in flight, and a failing origin
	// keeps serving the last good snapshot for a short stale window instead of
	// turning every public request into a fresh 5s timeout. A tenant pointing
	// the page at a slow origin can therefore no longer convert unauthenticated
	// traffic into unbounded activator sockets/goroutines.
	customPageTTL        = 30 * time.Second
	customPageMaxStale   = 10 * time.Minute
	customPageMaxEntries = 256
	customPageMaxFetches = 16

	// Public-server timeouts bound slow-header/slowloris connections so a trickle
	// client cannot hold a goroutine/fd open (codex-security #21).
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 1 << 20 // 1 MiB

	// hostCacheRefresh is the backstop rebuild of the host→App index, which
	// otherwise rebuilds on every App change (internal/appwatch). Requests
	// resolve from the index (O(1)) instead of a cluster-wide App List + linear
	// scan per request (codex-security #7).
	hostCacheRefresh = time.Minute
)

var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(appv1alpha1.AddToScheme(scheme))
}

func main() {
	ctrl.SetLogger(zap.New())
	log := ctrl.Log.WithName("activator")

	cfg := ctrl.GetConfigOrDie()
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		fmt.Fprintf(os.Stderr, "activator: k8s client: %v\n", err)
		os.Exit(1)
	}
	apps, changed, err := appwatch.Start(context.Background(), cfg, scheme, "", &appv1alpha1.App{}, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "activator: %v\n", err)
		os.Exit(1)
	}

	addr := ":8888"
	if v := os.Getenv("BEX_ACTIVATOR_ADDR"); v != "" {
		addr = v
	}
	drainWindow, err := drainWindowFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "activator: %v\n", err)
		os.Exit(1)
	}

	// Build + prime the host→App index once (background-refreshed) so a request
	// flood resolves from memory instead of a cluster-wide App List + linear scan
	// per request (codex-security #7).
	cache := newHostCache(apps, log, os.Getenv("BEX_BASE_DOMAIN"))
	cache.refreshOnce(context.Background())
	go appwatch.Loop(context.Background(), hostCacheRefresh, changed, func() { cache.refreshOnce(context.Background()) })

	hold := newHolder(c)
	hold.static = staticServerURL(
		os.Getenv("BEX_STATIC_SERVER_SERVICE"), os.Getenv("POD_NAMESPACE"), os.Getenv("BEX_STATIC_SERVER_PORT"))
	if err := listenAndDrain(log, addr, tenantMux(newHoldingHandler(c, cache, log, hold)), drainWindow); err != nil {
		fmt.Fprintf(os.Stderr, "activator: %v\n", err)
		os.Exit(1)
	}
}

// tenantMux routes every path on the public listener to handler. It is its own
// ServeMux, never http.DefaultServeMux: net/http/pprof and expvar, which the
// activator links through controller-runtime and the Prometheus client,
// register /debug/pprof/ and /debug/vars there, so until w6/m485 every
// sleeping, suspended, maintenance or unclaimed host answered them with the
// activator's own profiles and memory statistics.
func tenantMux(handler http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	return mux
}

// newHoldingHandler holds a non-browser request that triggers or joins a wake
// until the App can serve it (w8/178); hold nil answers every wake at once.
func newHoldingHandler(c client.Client, cache *hostCache, log logr.Logger, hold *holder) http.Handler {
	var wakeGroup singleflight.Group
	// Every path — /healthz included — belongs to the tenant: no path is
	// answered before host resolution, maintenance, suspension, or wake. The
	// platform readiness probe is a TCP check on this port (w4/m162).
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := requestHost(r.Host)
		ctx := r.Context()
		app, ok := cache.lookup(host)
		// The platform-host fallback route sends every unclaimed platform host
		// here (w4/m235 t008). A host no public App owns, including a private
		// service's or worker's would-be platform host, answers Render's 404 and
		// never reaches the wake path below.
		if !ok || !app.Spec.PubliclyRoutable() {
			log.Info("no routed app found for host", "host", host)
			setRouting(w, routingNoServer)
			writeUnknownHostResponse(w, r)
			return
		}

		// Maintenance routing is a public interstitial only. Do not touch the App,
		// Deployment, or wake annotations: its workload remains exactly as it was.
		// Render's default maintenance response carries no X-Render-Routing header
		// and no Cache-Control header (w9/146, captured on
		// maintenance-mode-example.onrender.com).
		if app.Spec.MaintenanceMode != nil && app.Spec.MaintenanceMode.Enabled {
			serveMaintenance(w, r, app, cache.claims)
			return
		}

		// A manually suspended service is a deliberate owner action, not an
		// outage and not a sleep. It answers here — with the same URL and the
		// same certificate — so a browser, an uptime monitor or a webhook
		// sender reads "suspended" instead of Traefik's raw "no available
		// server" (w1/094 pass 13, w2/m98). Like the maintenance branch above
		// it returns BEFORE the wake path: no replica patch and no last-active
		// write, because waking a service its owner suspended would undo the
		// suspension. Checked after maintenance so an owner who set a
		// maintenance page still gets that page.
		if app.Spec.Suspended {
			notserving.WriteSuspended(w, r, notserving.SuspendedOptions{
				Platform:   app.PlatformSuspended(),
				StaticSite: app.Spec.Type == appv1alpha1.TypeStaticSite,
			})
			return
		}

		// A public App that has never served — whether its first release is
		// still building/starting (w4/m235), failed (w1/m179), or was canceled
		// (w1/132) — has no release to wake into. Render answers "Your service
		// has never had a successful deploy" with 502 Bad Gateway tagged
		// X-Render-Routing: no-deploy and no Retry-After (w9/m789,
		// docs/render-artifacts/no-deploy-response.md). A hibernated App always
		// served once, so it wakes even if its status lost the revision.
		if app.Status.ActiveRevision == "" && app.Status.Phase != appv1alpha1.PhaseHibernated {
			writeNoDeployResponse(w, r)
			return
		}
		// An unsuspended static site has no workload to wake. It reaches here
		// only while its route moves to the static-server, after its first
		// publish or on resume (w4/m235 t008).
		if app.Spec.Type == appv1alpha1.TypeStaticSite {
			// A site that has served (a resume, or the handover after a
			// publish) gets its own response from the static-server, which
			// sees the resumed spec within seconds (w4/636).
			if app.Status.ActiveRevision != "" && hold != nil && hold.static != nil {
				hold.proxyTo(w, r, proxyTarget{url: hold.static, deadline: time.Now().Add(hold.bound)})
				return
			}
			writeNoDeployResponse(w, r)
			return
		}

		// A crawler's robots.txt must not spin a sleeping free service up: Render
		// answers it with a disallow-all file while the service is spun down and
		// the request never reaches the service (w8/185). Once the service is
		// waking or awake the path reaches the app as any other does.
		if isRobotsRequest(r) && asleep(ctx, c, app) {
			writeRobotsResponse(w, r)
			return
		}

		key := app.Namespace + "/" + app.Name
		// Whether this request joins a wake is decided first from the App as
		// cached: hibernated, started within the wake window by the operator or by
		// a request to any replica (w8/216), or woken by this process. The tag is
		// set only on the answer below: a held request is the App's own response
		// once it wakes.
		waking := wakeInFlight(app, time.Now()) || (hold != nil && hold.wakingHere(key))
		// An awake App that can already serve reaches here only while its
		// route moves back from the activator: maintenance just turned off, a
		// resume, a scale-up from zero. Serve it the app's own response now —
		// no wake, no last-active or replica patch, no error response (w4/603).
		if hold != nil && !waking {
			if target := hold.readyTarget(ctx, app); target != nil {
				hold.proxyTo(w, r, proxyTarget{url: target, app: app, deadline: time.Now().Add(hold.bound)})
				return
			}
		}
		// Coalesce concurrent wake requests per App so a retry flood issues one
		// last-active patch + scale-up instead of N. The wake is for all of them,
		// so it goes on when the request that started it leaves.
		woke, _, _ := wakeGroup.Do(key, func() (any, error) {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), wakeTimeout)
			defer cancel()
			started := wakeApp(logf.IntoContext(ctx, log), c, app, host)
			if started && hold != nil {
				hold.markWaking(key) // a real cold start, not the readiness hold of an awake App
			}
			// The patch read the App back, so this also sees a wake that began
			// after the cached copy: its stamp precedes its scale-up.
			return started || wakeInFlight(app, time.Now()), nil
		})
		waking = waking || woke.(bool)
		// A client that is not a browser has no loading page to poll, so its
		// request is held through the cold start and then served (w8/178).
		if hold != nil && waking && !acceptsHTML(r.Header.Values("Accept")) && hold.serve(w, r, app, key) {
			return
		}
		// An awake App failing its health check (the readiness hold) is no wake.
		if !waking {
			writeNoDeployResponse(w, r)
			return
		}
		setRouting(w, routingWake)
		writeWakeResponse(w, r)
	})
}

// Render tags a response its edge gives in place of the service with
// X-Render-Routing (w8/213), which tells "the platform has no server for this"
// from the app's own 404, 502 or 503. Only platform answers carry it; a request
// the activator proxies to the App never does.
const (
	routingHeader        = notserving.RoutingHeader
	routingNoDeploy      = "no-deploy"
	routingNoServer      = "no-server"
	routingSuspend       = notserving.RoutingSuspend
	routingSuspendByUser = notserving.RoutingSuspendByUser
	routingWake          = "hibernate-pending-wake"
)

func setRouting(w http.ResponseWriter, value string) { w.Header().Set(routingHeader, value) }

// robotsDisallowAll is Render's standard answer for a spun-down service.
const robotsDisallowAll = "User-agent: *\nDisallow: /\n"

// isRobotsRequest reports a GET or HEAD for exactly /robots.txt (any query).
func isRobotsRequest(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/robots.txt"
}

// writeRobotsResponse answers a sleeping service's robots.txt without waking it.
func writeRobotsResponse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	notserving.WriteBody(w, r, http.StatusOK, "text/plain; charset=utf-8", robotsDisallowAll)
}

// wakeInFlight reports whether the App, as read, is asleep by its phase or began
// to start within wakeWindow.
func wakeInFlight(app *appv1alpha1.App, now time.Time) bool {
	if app.Status.Phase == appv1alpha1.PhaseHibernated {
		return true
	}
	started, err := time.Parse(time.RFC3339, app.Annotations[annotWakeStarted])
	return err == nil && now.Sub(started) < wakeWindow
}

// asleep reports an App that is spun down. Its phase says so until a deploy
// moves it to Building or Deploying over a service that still sleeps; from then
// on only its Deployment does (w34-routine/657).
func asleep(ctx context.Context, c client.Client, app *appv1alpha1.App) bool {
	if app.Status.Phase == appv1alpha1.PhaseHibernated {
		return true
	}
	_, atZero := deploymentAtZero(ctx, c, app)
	return atZero
}

// deploymentAtZero reads the App's Deployment and reports whether it is scaled
// to zero.
func deploymentAtZero(ctx context.Context, c client.Client, app *appv1alpha1.App) (*appsv1.Deployment, bool) {
	dep := &appsv1.Deployment{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(app), dep); err != nil {
		return nil, false
	}
	return dep, ptr.Deref(dep.Spec.Replicas, 1) < 1
}

// wakeApp patches last-active and scales the Deployment to 1 so the operator
// stops auto-hibernating and the workload can come back. It reports whether it
// found the App asleep, by its phase or its Deployment, and so started a wake:
// it then stamps annotWakeStarted before the scale-up, so every replica knows a
// wake is in flight. app is left as the patch read it back.
func wakeApp(ctx context.Context, c client.Client, app *appv1alpha1.App, host string) bool {
	log := logf.FromContext(ctx)
	dep, atZero := deploymentAtZero(ctx, c, app)
	started := atZero || app.Status.Phase == appv1alpha1.PhaseHibernated
	// Touch last-active so the operator's shouldAutoHibernate returns false on
	// the next reconcile, allowing the Ingress to switch back to the app.
	base := app.DeepCopy()
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	app.Annotations[annotLastActive] = now
	if started {
		app.Annotations[annotWakeStarted] = now
	}
	if err := c.Patch(ctx, app, client.MergeFrom(base)); err != nil {
		log.Error(err, "patching last-active annotation", "app", app.Name)
	}
	if atZero {
		base := dep.DeepCopy()
		dep.Spec.Replicas = new(int32(1))
		if err := c.Patch(ctx, dep, client.MergeFrom(base)); err != nil {
			log.Error(err, "patching deployment replicas", "app", app.Name)
		}
	}
	log.Info("waking app", "app", app.Name, "host", host)
	return started
}

// writeWakeResponse answers a browser request (or a shed non-browser request)
// for a sleeping App that is waking from hibernation: 503 with Retry-After: 5
// and Cache-Control: no-store.
func writeWakeResponse(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "5")
	w.Header().Set("Cache-Control", "no-store")
	if acceptsHTML(r.Header.Values("Accept")) {
		notserving.WriteHTMLPage(w, r, http.StatusServiceUnavailable, wakePage)
		return
	}
	notserving.WriteBody(w, r, http.StatusServiceUnavailable, "application/json",
		`{"error":"service not ready","retryAfter":5}`)
}

// writeUnknownHostResponse answers a host no public service owns as Render's
// edge answers a host it routes nowhere (w8/320, captured 2026-11-13): 404
// text/plain "Not Found" with nosniff, whatever the client accepts, and no
// cache directive.
func writeUnknownHostResponse(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(unknownHostText)))
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, unknownHostText)
	}
}

const unknownHostText = "Not Found\n"

// writeNoDeployResponse answers a service with no instance able to serve — a
// first deploy in progress, a failed or canceled first release, or an awake
// service failing its health check on the readiness hold — with Render's 502
// tagged X-Render-Routing: no-deploy and no Retry-After (w9/m789,
// docs/render-artifacts/no-deploy-response.md).
func writeNoDeployResponse(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Del("Retry-After")
	h.Set(routingHeader, routingNoDeploy)
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(noDeployText)))
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusBadGateway)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, noDeployText)
	}
}

const noDeployText = "Bad Gateway\n"

// acceptsHTML requires an explicit, non-zero text/html media range. Browsers
// send one; API clients that omit Accept or send only */* keep the historical
// JSON response instead of unexpectedly receiving a document.
func acceptsHTML(values []string) bool {
	return notserving.AcceptsMedia(values, "text/html")
}

func serveMaintenance(w http.ResponseWriter, r *http.Request, app *appv1alpha1.App, platformHost func(string) bool) {
	fetch := maintenancePages.fetcher(platformHost)
	serveMaintenanceWithFetcher(w, r, app, fetch)
}

// errCustomPageFetchBusy means every custom-page fetch slot is taken. The
// fetcher serves a stale snapshot when it has one; otherwise the responder
// answers the default maintenance page.
var errCustomPageFetchBusy = errors.New("custom maintenance page fetch capacity reached")

// maintenancePages is the process-wide custom-page snapshot cache shared by
// every maintenance request (round-11 #4).
var maintenancePages = newCustomPageCache()

// customPageEntry is one cached origin snapshot. ok=false marks a fetch
// failure, which is never cached — the stale window serves the previous good
// entry instead.
type customPageEntry struct {
	body        []byte
	contentType string
	status      int
	fetchedAt   time.Time
}

// customPageCache bounds the custom-page origin fan-out (round-11 #4): per-URI
// singleflight + TTL snapshots, a process-wide cap on concurrent origin
// fetches, a bounded entry map, and stale-on-error serving. All SSRF/redirect
// validation stays in validateCustomPageURL/fetchOrigin — the cache sits above
// it and stores only validated, size-bounded bytes.
type customPageCache struct {
	ttl        time.Duration
	maxStale   time.Duration
	maxEntries int
	fetchSem   chan struct{}
	inflight   singleflight.Group
	transport  *http.Transport // pooled across requests (was: fresh per request)

	mu      sync.Mutex
	entries map[string]customPageEntry
	// now and origin are injectable seams for tests.
	now    func() time.Time
	origin func(context.Context, *appv1alpha1.App, *url.URL, func(string) bool) (*http.Response, error)
}

func newCustomPageCache() *customPageCache {
	c := &customPageCache{
		ttl:        customPageTTL,
		maxStale:   customPageMaxStale,
		maxEntries: customPageMaxEntries,
		fetchSem:   make(chan struct{}, customPageMaxFetches),
		transport: &http.Transport{
			ForceAttemptHTTP2:     true,
			ResponseHeaderTimeout: customPageTimeout,
			TLSHandshakeTimeout:   customPageTimeout,
			DialContext:           netutil.SafeDialContext(customPageTimeout),
		},
		entries: map[string]customPageEntry{},
		now:     time.Now,
	}
	c.origin = c.fetchOrigin
	return c
}

// fetcher returns the fetch func serveMaintenanceWithFetcher consumes. Cache
// hits synthesize an *http.Response over the snapshot, so the size cap and
// status mapping in the responder stay exactly as they were.
func (c *customPageCache) fetcher(
	platformHost func(string) bool,
) func(context.Context, *appv1alpha1.App, string) (*http.Response, error) {
	return func(ctx context.Context, app *appv1alpha1.App, rawURI string) (*http.Response, error) {
		u, err := validateCustomPageURL(rawURI, app, platformHost)
		if err != nil {
			return nil, err
		}
		key := u.String()
		if e, ok := c.snapshot(key); ok {
			return e.response(), nil
		}
		v, err, _ := c.inflight.Do(key, func() (any, error) {
			// Another goroutine may have refreshed the entry while this caller
			// waited on the flight group.
			if e, ok := c.snapshot(key); ok {
				return e, nil
			}
			// Never wait for a slot: while every fetch is busy, a caller falls
			// back to the stale snapshot below, or to the default page, at once
			// instead of queueing behind other tenants' slow URLs.
			select {
			case c.fetchSem <- struct{}{}:
			default:
				return customPageEntry{}, errCustomPageFetchBusy
			}
			defer func() { <-c.fetchSem }()
			// The fetch is for every visitor who waits for it, so it goes on when
			// the one who started it leaves. The bound covers reading the body.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), customPageTimeout)
			defer cancel()
			resp, err := c.origin(ctx, app, u, platformHost)
			if err != nil {
				return customPageEntry{}, err
			}
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(io.LimitReader(resp.Body, customPageMaxSize+1))
			if err != nil || len(body) > customPageMaxSize {
				return customPageEntry{}, errors.New("custom page oversized or unreadable")
			}
			e := customPageEntry{
				body:        body,
				contentType: resp.Header.Get("Content-Type"),
				status:      resp.StatusCode,
				fetchedAt:   c.now(),
			}
			c.store(key, e)
			return e, nil
		})
		if err != nil {
			// Origin failed: serve the last good snapshot while it is younger
			// than TTL+maxStale, so a flapping origin does not flap every
			// public request.
			if e, ok := c.staleSnapshot(key); ok {
				return e.response(), nil
			}
			return nil, err
		}
		return v.(customPageEntry).response(), nil
	}
}

// snapshot returns the cached entry when one exists and is younger than ttl.
func (c *customPageCache) snapshot(key string) (customPageEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || c.now().Sub(e.fetchedAt) > c.ttl {
		return customPageEntry{}, false
	}
	return e, true
}

// staleSnapshot returns the cached entry however old, up to ttl+maxStale.
func (c *customPageCache) staleSnapshot(key string) (customPageEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || c.now().Sub(e.fetchedAt) > c.ttl+c.maxStale {
		return customPageEntry{}, false
	}
	return e, true
}

func (c *customPageCache) store(key string, e customPageEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.maxEntries {
		// Bound the map by dropping the oldest entry (distinct URIs track
		// maintenance-enabled Apps; 256 covers them with headroom).
		var oldestKey string
		var oldest time.Time
		first := true
		for k, v := range c.entries {
			if first || v.fetchedAt.Before(oldest) {
				oldestKey, oldest, first = k, v.fetchedAt, false
			}
		}
		if !first {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = e
}

// fetchOrigin performs the actual origin fetch on the shared pooled transport.
func (c *customPageCache) fetchOrigin(
	ctx context.Context,
	app *appv1alpha1.App,
	u *url.URL,
	platformHost func(string) bool,
) (*http.Response, error) {
	hc := &http.Client{
		Transport:     c.transport,
		Timeout:       customPageTimeout,
		CheckRedirect: customPageRedirectPolicy(app, platformHost),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "bex-maintenance-responder/1.0")
	return hc.Do(req)
}

// response materializes the cached snapshot as the *http.Response shape the
// responder consumes.
func (e customPageEntry) response() *http.Response {
	header := http.Header{}
	if e.contentType != "" {
		header.Set("Content-Type", e.contentType)
	}
	return &http.Response{
		StatusCode: e.status,
		Header:     header,
		Body:       io.NopCloser(bytes.NewReader(e.body)),
	}
}

// writeDefaultMaintenancePage writes Render's default maintenance response
// (w9/146, captured on maintenance-mode-example.onrender.com): 503 HTML with
// no X-Render-Routing and no Cache-Control, and an empty body on HEAD.
func writeDefaultMaintenancePage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Del("Cache-Control")
	h.Del("Retry-After")
	h.Del(routingHeader)
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(maintenancePage)))
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, maintenancePage)
	}
}

func serveMaintenanceWithFetcher(
	w http.ResponseWriter,
	r *http.Request,
	app *appv1alpha1.App,
	fetch func(context.Context, *appv1alpha1.App, string) (*http.Response, error),
) {
	if app.Spec.MaintenanceMode.URI == "" {
		writeDefaultMaintenancePage(w, r)
		return
	}

	resp, err := fetch(r.Context(), app, app.Spec.MaintenanceMode.URI)
	if errors.Is(err, errCustomPageFetchBusy) {
		writeDefaultMaintenancePage(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		http.Error(w, "custom maintenance page unavailable", http.StatusBadGateway)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, customPageMaxSize+1))
	if err != nil || len(body) > customPageMaxSize {
		http.Error(w, "custom maintenance page unavailable", http.StatusBadGateway)
		return
	}
	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	status := resp.StatusCode
	if status >= 200 && status < 400 {
		status = http.StatusServiceUnavailable
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func customPageRedirectPolicy(
	app *appv1alpha1.App, platformHost func(string) bool,
) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errors.New("too many redirects")
		}
		_, err := validateCustomPageURL(req.URL.String(), app, platformHost)
		return err
	}
}

func validateCustomPageURL(rawURI string, app *appv1alpha1.App, platformHost func(string) bool) (*url.URL, error) {
	u, err := url.Parse(rawURI)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("maintenance uri must be an absolute HTTP(S) URL")
	}
	if u.User != nil {
		return nil, errors.New("maintenance uri must not contain credentials")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, errors.New("maintenance uri must be an absolute HTTP(S) URL")
	}
	if netutil.UnsafeOriginHost(host) {
		return nil, errors.New("maintenance uri must be a publicly accessible URL")
	}
	for owned := range appHosts(app) {
		if host == owned {
			return nil, errors.New("maintenance uri must not point to this service")
		}
	}
	// Cross-service recursion guard (defense in depth — the activator does not
	// trust backend validation): every custom-page fetch is a synchronous
	// public request answered by this shared activator, so a URI whose host is
	// routed to ANY App on the platform — not just this one — can close an
	// amplifying fetch cycle between two services pointing at each other.
	if platformHost != nil && platformHost(host) {
		return nil, errors.New("maintenance uri must not point to a platform-routed host")
	}
	return u, nil
}

// appHosts is every host the App names, in its spec or its status.
func appHosts(app *appv1alpha1.App) map[string]struct{} {
	hosts := specHosts(app, "")
	maps.Copy(hosts, statusHosts(app))
	return hosts
}

// specHosts are the hosts the App's spec claims, with its platform host when
// baseDomain is known.
func specHosts(app *appv1alpha1.App, baseDomain string) map[string]struct{} {
	hosts := make(map[string]struct{})
	addHost(hosts, app.Spec.Host)
	for _, host := range app.Spec.Hosts {
		addHost(hosts, host)
	}
	if baseDomain != "" {
		for _, host := range app.Spec.EffectiveHosts(app.Name, baseDomain) {
			hosts[requestHost(host)] = struct{}{}
		}
	}
	return hosts
}

// statusHosts are the hosts the operator last recorded for the App: what it
// served at its last Running pass, which a spec edit may have since dropped.
func statusHosts(app *appv1alpha1.App) map[string]struct{} {
	hosts := make(map[string]struct{})
	addHost(hosts, app.Status.URL)
	for _, value := range app.Status.URLs {
		addHost(hosts, value)
	}
	return hosts
}

func addHost(hosts map[string]struct{}, value string) {
	if u, err := url.Parse(value); err == nil && u.Hostname() != "" {
		hosts[strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))] = struct{}{}
		return
	}
	if host := requestHost(value); host != "" {
		hosts[host] = struct{}{}
	}
}

func requestHost(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	return strings.ToLower(strings.TrimSuffix(value, "."))
}

// hostCache is a host→App index that lets the public handler route a request
// with an O(1) map lookup instead of a cluster-wide App List + linear scan per
// request (codex-security #7). It rebuilds from a watch-backed App cache on
// every App change, so a new service's host is known before its first route
// reaches here (w4/m235); a failed refresh keeps serving the last good map
// rather than emptying it.
type hostCache struct {
	client client.Reader
	log    logr.Logger
	// baseDomain lets the index name an App's platform host from its spec,
	// before the operator has written any status (w4/m235).
	baseDomain string
	mu         sync.RWMutex
	byHost     map[string]*appv1alpha1.App
}

func newHostCache(c client.Reader, log logr.Logger, baseDomain string) *hostCache {
	return &hostCache{client: c, log: log, baseDomain: baseDomain, byHost: map[string]*appv1alpha1.App{}}
}

// refreshOnce rebuilds the host→App map from one cluster-wide List. On error it
// leaves the existing map in place (stale-but-useful) and logs.
func (h *hostCache) refreshOnce(ctx context.Context) {
	var list appv1alpha1.AppList
	// Shared with the watch cache, never mutated: lookup hands out a DeepCopy.
	if err := h.client.List(ctx, &list, client.UnsafeDisableDeepCopy); err != nil {
		h.log.Error(err, "refreshing app host cache")
		return
	}
	next := hostIndex(list.Items, h.baseDomain)
	h.mu.Lock()
	h.byHost = next
	h.mu.Unlock()
}

// hostIndex maps each host to the App that serves it. A host an App's spec
// claims beats one only its status records: a spec edit made while the App is
// parked changes the spec at once and status only at its next Running pass, so
// a stale status host must never take a host from the App that now claims it
// (w21/m394 t011, R25-01). Within a tier the oldest App wins, then the lowest
// namespace/name, so a host two Apps claim resolves the same way on every
// rebuild whatever order the informer cache lists them in.
func hostIndex(items []appv1alpha1.App, baseDomain string) map[string]*appv1alpha1.App {
	apps := make([]*appv1alpha1.App, 0, len(items))
	for i := range items {
		// A deleted App lingers under its finalizer while the operator reclaims
		// its artifacts. It is gone for the public: its hosts answer as unknown
		// (404 no-server) and nothing wakes it (w4/516).
		if items[i].DeletionTimestamp.IsZero() {
			apps = append(apps, &items[i])
		}
	}
	slices.SortFunc(apps, func(a, b *appv1alpha1.App) int {
		return cmp.Or(
			a.CreationTimestamp.Compare(b.CreationTimestamp.Time),
			strings.Compare(a.Namespace, b.Namespace),
			strings.Compare(a.Name, b.Name),
		)
	})
	next := make(map[string]*appv1alpha1.App, len(apps))
	claim := func(hosts map[string]struct{}, app *appv1alpha1.App) {
		for host := range hosts {
			if _, taken := next[host]; !taken {
				next[host] = app
			}
		}
	}
	for _, app := range apps {
		claim(specHosts(app, baseDomain), app)
	}
	for _, app := range apps {
		claim(statusHosts(app), app)
	}
	return next
}

// claims reports whether host (canonicalized) is routed to ANY App in the
// current host map — the platform-wide denylist the maintenance-page fetch
// path validates against, so two services cannot point their custom
// maintenance pages at each other through this shared activator. Unlike
// lookup it returns no App (the fetch path only needs membership), so no
// DeepCopy is taken.
func (h *hostCache) claims(host string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.servingApp(requestHost(host))
	return ok
}

// servingApp is the App serving host: the one that claims it, or else the
// one whose wildcard custom domain covers it (w4/m326). Callers hold h.mu.
func (h *hostCache) servingApp(host string) (*appv1alpha1.App, bool) {
	if app, ok := h.byHost[host]; ok {
		return app, true
	}
	app, ok := h.byHost[appv1alpha1.WildcardHostFor(host)]
	return app, ok
}

// lookup returns the App that owns host (canonicalized), or ok=false. It never
// hits the API — the public request path is List-free (codex-security #7). It
// returns a private DeepCopy, never the cache-owned pointer: the wake path
// mutates annotations, the same *App is shared across concurrent requests (an App
// with multiple hosts resolves to one object), and refreshOnce swaps the map
// underneath. Handing out the shared pointer let concurrent wakes race on the
// same annotations map — a fatal "concurrent map writes" crash (finding 5).
func (h *hostCache) lookup(host string) (*appv1alpha1.App, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	app, ok := h.servingApp(requestHost(host))
	if !ok {
		return nil, false
	}
	return app.DeepCopy(), true
}

const maintenancePage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Under Maintenance</title>
  <style>
    *{margin:0;padding:0;box-sizing:border-box}
    :root{--text-strong:#0d0d0d;--text-primary:#272727;--text-secondary:#6b6b6b;--page-primary:#fff}
    @media (prefers-color-scheme: dark){
      :root{color-scheme:dark;--text-strong:#fff;--text-primary:#f0f0f0;--text-secondary:#c7c7c7;--page-primary:#0d0d0d}
    }
    body{font-family:system-ui,-apple-system,sans-serif;display:flex;flex-direction:column;text-align:center;
      min-height:100vh;padding:0 1rem;background:var(--page-primary);color:var(--text-strong)}
    .site-content{margin:auto;max-width:36rem}
    header{margin:1.5rem 0}
    h1{font-size:1.75rem;font-weight:400;line-height:2rem}
    main p{color:var(--text-primary);font-size:.875rem;line-height:1.25rem}
    footer{padding:1.75rem 0;color:var(--text-secondary);font-size:.875rem;line-height:1.25rem}
    a{color:inherit;font-weight:600;text-decoration:none}
  </style>
</head>
<body>
  <div class="site-content">
    <header>
      <h1>This site is currently under maintenance.</h1>
    </header>
    <main>
      <p>The site’s owner will restore access as soon as maintenance is finished. Please check back soon.</p>
    </main>
  </div>
  <footer>
    <div>Powered by <a href="https://bex.co">bex</a></div>
  </footer>
</body>
</html>`

const wakePage = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>bex &mdash; Application loading</title>
  <style>
    body{font-family:system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;margin:0;
      background:#111827;color:#f9fafb}
    main{max-width:36rem;padding:2rem;text-align:center}h1{font-size:1.75rem;margin-bottom:.75rem}
    p{color:#d1d5db;line-height:1.6}.s{display:inline-block;width:24px;height:24px;
      border:3px solid #4b5563;border-top-color:#f9fafb;border-radius:50%;animation:spin 1s linear infinite}
    @keyframes spin{to{transform:rotate(360deg)}}
  </style>
</head>
<body><main><div class="s" aria-hidden="true"></div><h1>Application loading</h1>
<p>Incoming HTTP request detected. This service is waking up and will be ready shortly.</p>
<p><small>Checking again every 5 seconds&hellip;</small></p></main>
<script>
  const probeIntervalMs = 5000;
  const fallbackReloadMs = 45000;
  async function testIfServerIsUp() {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 4000);
    try {
      const response = await fetch(window.location.href, {
        method: "HEAD", cache: "no-store", signal: controller.signal
      });
      if (response.status !== 503) window.location.replace(window.location.href);
    } catch (_) {
      // A cold workload can remain unreachable between probes.
    } finally {
      clearTimeout(timeout);
    }
  }
  setInterval(testIfServerIsUp, probeIntervalMs);
  setTimeout(() => window.location.reload(), fallbackReloadMs);
</script></body>
</html>`
