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
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/notserving"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Holding a request through a cold start (w8/178). Render delays the first
// request to a spun-down free service until the service is back up and then
// serves it, so a webhook, bot or API client loses nothing; only a browser gets
// a loading page. The activator therefore wakes the workload as before, then —
// for a client that does not accept text/html — holds the request until a ready
// instance exists and reverse-proxies it to the App's ready endpoint. A request still
// unserved at holdBound gets a gateway timeout.

const (
	// holdBound is how long a request may wait for a wake: Render's spin-up
	// "takes about one minute" and "50 seconds or more".
	holdBound = 90 * time.Second
	// holdPollInterval is how often a wake's readiness is read.
	holdPollInterval = 500 * time.Millisecond
	// maxHeldRequests and maxHeldPerApp bound the goroutines, sockets and
	// memory a flood of requests to sleeping hosts can pin; past them the
	// request gets the immediate not-ready answer.
	maxHeldRequests = 256
	maxHeldPerApp   = 64
	// dialRetryInterval spaces connection attempts to a just-ready instance.
	dialRetryInterval = 250 * time.Millisecond
	// connectInterval spaces the connections an App's held requests open, so
	// that a server which queues few connections keeps up (w34-routine/661).
	// With maxHeldPerApp the last request waits 0.64 s more.
	connectInterval = 10 * time.Millisecond
	// targetFresh is how long after a wake its instance's address is used
	// without reading it again.
	targetFresh = time.Second
	// proxyResponseHeaderTimeout is how long a woken App may take to start
	// answering a proxied request: "Render web services allow HTTP responses to
	// take up to 100 minutes", the same 6000s the tenant edge waits for any
	// app's answer to start before it answers Cloudflare's 524 (its
	// responseHeaderTimeout, traefik.values.yaml, w37/063). The edge's wait
	// starts first, so its 524 is what a client meets. It only bounds a silent
	// exchange; its hold slot is released once the wake succeeds (w8/329).
	proxyResponseHeaderTimeout = 100 * time.Minute
)

// holder holds requests for sleeping Apps and proxies them once awake.
type holder struct {
	c            client.Client
	bound        time.Duration
	pollInterval time.Duration
	// target is where a woken App's Service listens; tests point it elsewhere.
	target func(context.Context, *appv1alpha1.App) *url.URL
	// ready decides whether the App can take traffic; tests replace it.
	ready func(ctx context.Context, app *appv1alpha1.App) bool
	// static is the shared static-server, which serves every static site;
	// nil when the activator runs without one (w4/636).
	static *url.URL

	total  chan struct{}
	mu     sync.Mutex
	perApp map[string]int
	gates  map[string]*readyGate
	waking map[string]time.Time
	turns  map[string]*connectTurn
	proxy  *httputil.ReverseProxy
	// responseHeaderTimeout bounds a proxied exchange until the App's response
	// headers arrive; tests shorten it.
	responseHeaderTimeout time.Duration
}

// readyGate is one App's wake in flight: every held request waits on it, and a
// single poller resolves it.
type readyGate struct {
	done   chan struct{}
	target *url.URL
}

// connectTurn lets one App's held requests connect to it one after the other.
type connectTurn struct {
	taken chan struct{} // holds one token while a request has the turn
	users int           // requests that have the turn or wait for it
}

func newHolder(c client.Client) *holder {
	h := &holder{
		c: c, bound: holdBound, pollInterval: holdPollInterval,
		total:  make(chan struct{}, maxHeldRequests),
		perApp: map[string]int{}, gates: map[string]*readyGate{}, waking: map[string]time.Time{},
		turns:                 map[string]*connectTurn{},
		responseHeaderTimeout: proxyResponseHeaderTimeout,
	}
	h.ready = h.deploymentReady
	h.target = h.readyEndpoint
	h.proxy = h.newProxy()
	return h
}

// Mirrors applyClusterIPService and privateServiceProjection. Use the
// published port's name to find its (possibly remapped) backend port.
func primaryPortName(app *appv1alpha1.App) string {
	if app.Spec.HasImagePorts() {
		return "tcp-" + strconv.Itoa(int(app.ServicePort()))
	}
	return "bex-http"
}

// readyEndpoint bypasses the Service VIP. On wake, kube-proxy may still
// route to a serving but terminating pod until its rules catch up. That pod
// accepts the request, then closes it when its drain ends (w7/m1027).
func (h *holder) readyEndpoint(ctx context.Context, app *appv1alpha1.App) *url.URL {
	var slices discoveryv1.EndpointSliceList
	if err := h.c.List(ctx, &slices, client.InNamespace(app.Namespace), client.MatchingLabels{
		discoveryv1.LabelServiceName: app.Name,
	}); err != nil {
		return nil
	}
	name := primaryPortName(app)
	for _, slice := range slices.Items {
		for _, port := range slice.Ports {
			if ptr.Deref(port.Name, "") != name || port.Port == nil {
				continue
			}
			for _, ep := range slice.Endpoints {
				if len(ep.Addresses) == 0 || !ptr.Deref(ep.Conditions.Ready, false) || ptr.Deref(ep.Conditions.Terminating, false) {
					continue
				}
				return &url.URL{Scheme: "http", Host: net.JoinHostPort(ep.Addresses[0], strconv.Itoa(int(*port.Port)))}
			}
		}
	}
	return nil
}

func (h *holder) readyTarget(ctx context.Context, app *appv1alpha1.App) *url.URL {
	if !h.ready(ctx, app) {
		return nil
	}
	return h.target(ctx, app)
}

func (h *holder) deploymentReady(ctx context.Context, app *appv1alpha1.App) bool {
	dep := &appsv1.Deployment{}
	if err := h.c.Get(ctx, client.ObjectKey{Name: app.Name, Namespace: app.Namespace}, dep); err != nil {
		return false
	}
	return dep.Status.ReadyReplicas >= 1
}

type proxyTarget struct {
	url      *url.URL
	app      *appv1alpha1.App // nil for the shared static server
	deadline time.Time
	// connected, if set, is called once the dial has ended, either way.
	connected func()
}

// forwardedHeaders are the forwarding headers the trusted ingress sets, and the
// caller's Forwarded, which it passes on as Render's edge does.
var forwardedHeaders = []string{
	"Forwarded", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-Port", "X-Real-Ip",
}

// newProxy builds the reverse proxy to a woken App. The public host, and the
// forwardedHeaders, reach the App unchanged. A connection refused while the
// Service's endpoint propagates is retried until the request's hold deadline;
// nothing has been sent by then, so a request with a body is safe to retry.
// Every request has a connection of its own: an App may close one it has
// answered on without saying so, and the next request sent on it would be lost,
// or sent again by the transport.
func (h *holder) newProxy() *httputil.ReverseProxy {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(pr.In.Context().Value(targetKey{}).(proxyTarget).url)
			pr.Out.Host = pr.In.Host
			for _, name := range forwardedHeaders {
				if v := pr.In.Header.Values(name); len(v) > 0 {
					pr.Out.Header[name] = v
				}
			}
		},
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				target := ctx.Value(targetKey{}).(proxyTarget)
				if target.connected != nil {
					defer target.connected()
				}
				for {
					conn, err := dialer.DialContext(ctx, network, addr)
					if err == nil {
						return conn, nil
					}
					if ctx.Err() != nil || !time.Now().Add(dialRetryInterval).Before(target.deadline) {
						return nil, err
					}
					select {
					case <-ctx.Done():
						return nil, err
					case <-time.After(dialRetryInterval):
					}
					// A released pod IP can be reused. Never keep retrying
					// that address once it leaves this Service.
					if target.app != nil {
						check, cancel := context.WithDeadline(ctx, target.deadline)
						current := h.target(check, target.app)
						cancel()
						if current == nil || current.Host != addr {
							return nil, err
						}
					}
				}
			},
			MaxIdleConnsPerHost:   -1,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: h.responseHeaderTimeout,
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			// Dialing is retried until the hold bound, so a dial failure here
			// means the woken App never became reachable in time: the same
			// answer as a wait that ran out (w4/m243 t009).
			var opErr *net.OpError
			if errors.As(err, &opErr) && opErr.Op == "dial" {
				writeWakeTimeout(w, &http.Request{Method: http.MethodGet})
				return
			}
			setRouting(w, routingNoServer)
			notserving.WriteBody(w, &http.Request{Method: http.MethodGet}, http.StatusBadGateway,
				"application/json", `{"error":"bad gateway"}`)
		},
	}
}

type targetKey struct{}

// wakingHere reports whether a wake this process started is still in flight. It
// backs the shared annotWakeStarted stamp for the moment before this replica's
// App cache has seen it, or when the stamp's patch failed.
func (h *holder) wakingHere(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	until, ok := h.waking[key]
	if ok && time.Now().After(until) {
		delete(h.waking, key)
		return false
	}
	return ok
}

// markWaking records a wake in flight until the gate resolves.
func (h *holder) markWaking(key string) {
	h.mu.Lock()
	h.waking[key] = time.Now().Add(h.bound + 30*time.Second)
	h.mu.Unlock()
}

// admit reserves a held-request slot; false means shed with the immediate answer.
func (h *holder) admit(key string) (release func(), ok bool) {
	select {
	case h.total <- struct{}{}:
	default:
		return nil, false
	}
	h.mu.Lock()
	if h.perApp[key] >= maxHeldPerApp {
		h.mu.Unlock()
		<-h.total
		return nil, false
	}
	h.perApp[key]++
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		h.perApp[key]--
		if h.perApp[key] <= 0 {
			delete(h.perApp, key)
		}
		h.mu.Unlock()
		<-h.total
	}, true
}

// wait returns the ready endpoint, or nil when the bound or request ends.
// One poller per App serves every waiter.
func (h *holder) wait(ctx context.Context, app *appv1alpha1.App, key string) *url.URL {
	h.mu.Lock()
	g, running := h.gates[key]
	if !running {
		g = &readyGate{done: make(chan struct{})}
		h.gates[key] = g
		go h.poll(app.DeepCopy(), key, g)
	}
	h.mu.Unlock()
	select {
	case <-g.done:
		return g.target
	case <-ctx.Done():
		return nil
	}
}

func (h *holder) poll(app *appv1alpha1.App, key string, g *readyGate) {
	ctx, cancel := context.WithTimeout(context.Background(), h.bound)
	defer cancel()
	tick := time.NewTicker(h.pollInterval)
	defer tick.Stop()
	for {
		if g.target = h.readyTarget(ctx, app); g.target != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
			continue
		}
		break
	}
	h.mu.Lock()
	delete(h.gates, key)
	delete(h.waking, key)
	h.mu.Unlock()
	close(g.done)
}

// takeTurn waits until r may connect to its App, in order of arrival, and
// returns the function that passes the turn on, or nil when ctx ends first.
//
// Held requests that all connect at once overflow the listen queue of a server
// that keeps it short (5 in Python's http.server). Linux then answers with SYN
// cookies: a connection opens, and is reset once its request is sent. The App
// never saw that request, but it cannot be told from one the App was handling,
// so it cannot be sent again. Opened one at a time, a connection that finds the
// queue full stays unopened until the App has caught up, and nothing is lost.
func (h *holder) takeTurn(ctx context.Context, key string) (pass func()) {
	h.mu.Lock()
	t := h.turns[key]
	if t == nil {
		t = &connectTurn{taken: make(chan struct{}, 1)}
		h.turns[key] = t
	}
	t.users++
	h.mu.Unlock()
	leave := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if t.users--; t.users == 0 {
			delete(h.turns, key)
		}
	}
	select {
	case t.taken <- struct{}{}:
		return sync.OnceFunc(func() {
			time.AfterFunc(connectInterval, func() {
				<-t.taken
				leave()
			})
		})
	case <-ctx.Done():
		leave()
		return nil
	}
}

// serve holds r until app is ready and proxies it, answering a gateway timeout
// at the bound. It reports false, having written nothing, when the request was
// shed by the held-request limits, so the caller gives the immediate answer.
func (h *holder) serve(w http.ResponseWriter, r *http.Request, app *appv1alpha1.App, key string) bool {
	release, ok := h.admit(key)
	if !ok {
		return false
	}
	// The slot covers the wait for the wake, not the connection and exchange that
	// follow: an App that accepts nothing, or accepts a request and never answers,
	// or a long upgrade or stream, must not keep a slot that other Apps' cold
	// starts need (w21/m394 t012).
	release = sync.OnceFunc(release)
	defer release()
	// The held request outlives the server's header/body/write deadlines.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	start := time.Now()
	waitCtx, cancel := context.WithTimeout(r.Context(), h.bound)
	defer cancel()
	target := h.wait(waitCtx, app, key)
	if target != nil {
		release()
		woke := time.Now()
		if pass := h.takeTurn(waitCtx, key); pass != nil {
			defer pass()
			// The instance may have been replaced while the request waited.
			if time.Since(woke) > targetFresh {
				target = h.wait(waitCtx, app, key)
			}
			if target != nil {
				h.proxyTo(w, r, proxyTarget{url: target, app: app, deadline: start.Add(h.bound), connected: pass})
				return true
			}
		}
	}
	if r.Context().Err() == nil {
		writeWakeTimeout(w, r)
	}
	return true
}

// staticServerURL is the shared static-server's in-cluster address, or nil
// when service is unset.
func staticServerURL(service, namespace, port string) *url.URL {
	if service == "" || namespace == "" {
		return nil
	}
	if port == "" {
		port = "8080"
	}
	return &url.URL{Scheme: "http", Host: net.JoinHostPort(service+"."+namespace+".svc", port)}
}

func (h *holder) proxyTo(w http.ResponseWriter, r *http.Request, target proxyTarget) {
	ctx := context.WithValue(r.Context(), targetKey{}, target)
	h.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// writeWakeTimeout answers a held request whose App did not wake within the
// hold bound.
func writeWakeTimeout(w http.ResponseWriter, r *http.Request) {
	setRouting(w, routingWake)
	notserving.WriteBody(w, r, http.StatusGatewayTimeout, "application/json",
		`{"error":"service did not wake in time","retryAfter":5}`)
}
