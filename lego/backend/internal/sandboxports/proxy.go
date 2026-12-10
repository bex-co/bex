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

// Package sandboxports is the sandbox-ports edge (w22/m937,
// docs/ADR104-sandbox-render-parity.md § Ports and public URLs): it serves an
// exposed sandbox port at https://<sandboxId>--<port>.<domain>, HTTP and
// WebSocket, unauthenticated, as Render serves
// https://{SANDBOX_ID}--{PORT_NUMBER}.onrender.run.
//
// Traefik terminates TLS and routes only that host shape here. For each request
// the edge asks bex-api where the host goes (Resolver), answers 404 for a port
// that serves nothing and 503 for a sandbox that is not running, and forwards
// everything else to the sandbox pod's address and port. It never records
// activity and never resumes a sandbox: a request to a URL leaves the idle
// timeout where it was, as on Render.
//
// Every open request and WebSocket is held against its sandbox port. Run
// re-asks bex-api about each held port every watch interval and ends the ones
// whose port was hidden or whose sandbox stopped running, so a hide closes the
// port's open connections, as Render's ports.hide does.
package sandboxports

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
)

const (
	// defaultCacheTTL is how long one resolve answers the requests for its
	// port. A port hidden or a sandbox suspended in that window still serves
	// a new request for at most this long; open ones are ended by Run.
	defaultCacheTTL = 2 * time.Second
	// defaultWatchInterval is how often Run re-asks about each held port.
	// With a resolve's few milliseconds, a hide ends the port's open
	// connections within about this, inside the 5 s ADR104 allows.
	defaultWatchInterval = 2 * time.Second
	// watchParallelism bounds the re-asks one watch pass runs at once.
	watchParallelism = 16
	// dialTimeout bounds the connect to a sandbox pod.
	dialTimeout = 5 * time.Second
	// idleConnsPerPod keeps a busy sandbox port's connections for reuse; the
	// default 2 would re-dial on every burst. maxIdleConns bounds them across
	// every sandbox.
	idleConnsPerPod = 16
	maxIdleConns    = 1024
)

// The sentences the edge answers with itself. Render documents the 503 and
// not its body; the 404 and 502 are bex's.
const (
	notExposedBody  = "This sandbox port is not exposed.\n"
	notRunningBody  = "This sandbox is not running.\n"
	unavailableBody = "This sandbox port cannot be reached right now. Try again shortly.\n"
	noListenerBody  = "Nothing in the sandbox answered on this port. Bind the process to 0.0.0.0 on the exposed port.\n"
)

type portKey struct {
	sandbox string
	port    int
}

func (k portKey) String() string { return k.sandbox + ":" + strconv.Itoa(k.port) }

// answer is one resolve as the cache keeps it: a target, or a port that serves
// nothing. A failed resolve is not an answer and is never cached.
type answer struct {
	target     sandboxhost.Target
	notExposed bool
}

func (a answer) serves() bool { return !a.notExposed && a.target.Serves() }

// held is one open request or WebSocket on a sandbox port.
type held struct {
	podIP  string
	cancel context.CancelFunc
}

// Proxy is the edge's public handler.
type Proxy struct {
	Resolver Resolver
	// Transport carries requests to sandbox pods; nil uses one with a dial
	// timeout and no other bound (a WebSocket or a stream lives as long as
	// its two ends do).
	Transport http.RoundTripper
	Metrics   *Metrics
	// CacheTTL and WatchInterval default to 2 s each.
	CacheTTL      time.Duration
	WatchInterval time.Duration
	Now           func() time.Time

	once      sync.Once
	transport http.RoundTripper
	cache     *core.TTLCache[answer]

	mu   sync.Mutex
	open map[portKey]map[*held]struct{}
}

func (p *Proxy) init() {
	p.once.Do(func() {
		p.transport = p.Transport
		if p.transport == nil {
			t := http.DefaultTransport.(*http.Transport).Clone()
			t.Proxy = nil
			t.DialContext = (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext
			t.MaxIdleConnsPerHost = idleConnsPerPod
			t.MaxIdleConns = maxIdleConns
			p.transport = t
		}
		p.cache = core.NewTTLCache[answer]()
		p.cache.Now = p.Now
		p.open = map[portKey]map[*held]struct{}{}
	})
}

func (p *Proxy) cacheTTL() time.Duration {
	if p.CacheTTL > 0 {
		return p.CacheTTL
	}
	return defaultCacheTTL
}

func (p *Proxy) watchInterval() time.Duration {
	if p.WatchInterval > 0 {
		return p.WatchInterval
	}
	return defaultWatchInterval
}

// ServeHTTP answers one request for a sandbox port's host.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.init()
	sandboxID, port, ok := sandboxhost.ParseHost(r.Host)
	if !ok || port == sandboxhost.ExecdPort {
		p.refuse(w, http.StatusNotFound, notExposedBody, resultNotExposed)
		return
	}
	key := portKey{sandboxID, port}
	a, err := p.lookup(r.Context(), key)
	switch {
	case err != nil:
		if r.Context().Err() == nil {
			log.Printf("sandbox-ports: resolve %s: %v", key, err)
		}
		p.refuse(w, http.StatusServiceUnavailable, unavailableBody, resultUnavailable)
		return
	case a.notExposed:
		p.refuse(w, http.StatusNotFound, notExposedBody, resultNotExposed)
		return
	case !a.target.Serves():
		p.refuse(w, http.StatusServiceUnavailable, notRunningBody, resultNotRunning)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	release := p.hold(key, a.target.PodIP, cancel)
	defer release()
	p.reverseProxy(a.target.PodIP, port).ServeHTTP(w, r.WithContext(ctx))
}

func (p *Proxy) refuse(w http.ResponseWriter, code int, body string, result requestResult) {
	p.Metrics.answered(result)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}

// reverseProxy forwards to one pod port. The sandbox sees the public host and
// the visitor's address, as a process behind Render's URL would.
func (p *Proxy) reverseProxy(podIP string, port int) *httputil.ReverseProxy {
	upstream := &url.URL{Scheme: "http", Host: net.JoinHostPort(podIP, strconv.Itoa(port))}
	return &httputil.ReverseProxy{
		Transport: p.transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(upstream)
			pr.Out.Host = pr.In.Host
			// Traefik put the visitor first in X-Forwarded-For; keep it and
			// add Traefik, as a chain of proxies does.
			if prior := pr.In.Header.Values("X-Forwarded-For"); len(prior) > 0 {
				pr.Out.Header["X-Forwarded-For"] = append([]string(nil), prior...)
			}
			pr.SetXForwarded()
			// Only HTTPS reaches the edge: the route's plain-HTTP twin
			// redirects before it gets here.
			pr.Out.Header.Set("X-Forwarded-Proto", "https")
		},
		// Runs for a WebSocket's 101 too, and never when the pod did not
		// answer, so a 502 is not also counted as a forward.
		ModifyResponse: func(*http.Response) error {
			p.Metrics.forwarded()
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() != nil {
				// The edge ended the request (a hide or a suspend) or the
				// visitor left: there is no one to answer.
				return
			}
			p.refuse(w, http.StatusBadGateway, noListenerBody, resultNoListener)
		},
	}
}

// lookup is the cached resolve: concurrent requests for one port share one
// resolve, and a failed resolve is never cached.
func (p *Proxy) lookup(ctx context.Context, key portKey) (answer, error) {
	return p.cache.Load(ctx, key.String(), p.cacheTTL(), func(ctx context.Context) (answer, error) {
		target, err := p.Resolver.Resolve(ctx, key.sandbox, key.port)
		if errors.Is(err, ErrNotExposed) {
			return answer{notExposed: true}, nil
		}
		return answer{target: target}, err
	})
}

// hold registers an open request on a port until release.
func (p *Proxy) hold(key portKey, podIP string, cancel context.CancelFunc) (release func()) {
	h := &held{podIP: podIP, cancel: cancel}
	p.mu.Lock()
	if p.open[key] == nil {
		p.open[key] = map[*held]struct{}{}
	}
	p.open[key][h] = struct{}{}
	p.mu.Unlock()
	p.Metrics.opened()
	return func() {
		p.mu.Lock()
		if set := p.open[key]; set != nil {
			delete(set, h)
			if len(set) == 0 {
				delete(p.open, key)
			}
		}
		p.mu.Unlock()
		p.Metrics.closed()
	}
}

// Run re-asks about every held port each watch interval until ctx ends.
func (p *Proxy) Run(ctx context.Context) {
	p.init()
	ticker := time.NewTicker(p.watchInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.recheck(ctx)
		}
	}
}

// recheck re-asks bex-api about every held port, past the cache, and ends what
// no longer serves: every open request of a port that was hidden or whose
// sandbox stopped running, and those still on a pod the sandbox left. A
// resolve that fails ends nothing: a bex-api restart must not cut every
// visitor off.
func (p *Proxy) recheck(ctx context.Context) {
	p.init()
	p.mu.Lock()
	keys := make([]portKey, 0, len(p.open))
	for k := range p.open {
		keys = append(keys, k)
	}
	p.mu.Unlock()

	sem := make(chan struct{}, watchParallelism)
	var wg sync.WaitGroup
	for _, key := range keys {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			// Dropping the entry makes the lookup ask afresh, sharing the
			// resolve with any request that misses meanwhile.
			p.cache.Delete(key.String())
			if a, err := p.lookup(ctx, key); err == nil {
				p.endStale(key, a)
			}
		}()
	}
	wg.Wait()
}

// endStale cancels the port's open requests that the new answer no longer
// serves.
func (p *Proxy) endStale(key portKey, a answer) {
	serves := a.serves()
	p.mu.Lock()
	var ended []*held
	for h := range p.open[key] {
		if !serves || h.podIP != a.target.PodIP {
			ended = append(ended, h)
		}
	}
	p.mu.Unlock()
	for _, h := range ended {
		h.cancel()
	}
	p.Metrics.ended(len(ended))
}
