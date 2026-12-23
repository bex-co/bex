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

package sniproxy

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

// routesPoll is how often a starting proxy lists its cache to see whether every
// resource has its route.
const routesPoll = 100 * time.Millisecond

var (
	errManagerExited = errors.New("the controller manager exited, so the routing table no longer follows the API server")
	errNotApplied    = errors.New("not applied yet")
)

// NewManager builds a proxy's controller manager on cfg. Its scheme holds the
// routing views alone, never lego/types/v1alpha1, so a CRD edit leaves the
// proxy's binary byte-identical and rolls no pod (w6/150). Process runs the
// Prometheus listener, so controller-runtime's own is off, and every replica
// routes, so none is elected.
func NewManager(cfg *rest.Config) (manager.Manager, error) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		return nil, err
	}
	return manager.New(cfg, manager.Options{
		Scheme:         scheme,
		Metrics:        metricsserver.Options{BindAddress: "0"},
		LeaderElection: false,
	})
}

// Loaded is the first load of a proxy's routing table (w1/196). The reconciler
// reports each resource it has applied, and a starting proxy opens no listener
// until every resource its cache lists has been applied: a synced cache is not
// a loaded table, because the reconciler adds routes one resource at a time
// after the sync. The zero value is ready to use.
type Loaded struct {
	mu      sync.Mutex
	applied map[types.NamespacedName]bool
	done    bool
}

// Applied records that the reconciler has applied key's resource to the
// routing table: its route was set or removed, or the resource was refused as
// malformed, which leaves it unrouted. Once the table has loaded, it records
// nothing.
func (l *Loaded) Applied(key types.NamespacedName) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	if l.applied == nil {
		l.applied = map[types.NamespacedName]bool{}
	}
	l.applied[key] = true
}

// covers reports whether every item of list has been applied. Once it has,
// the table has loaded for good, and the keys are dropped.
func (l *Loaded) covers(list client.ObjectList) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if meta.EachListItem(list, func(item runtime.Object) error {
		if obj, ok := item.(client.Object); ok && l.applied[client.ObjectKeyFromObject(obj)] {
			return nil
		}
		return errNotApplied
	}) != nil {
		return false
	}
	l.done, l.applied = true, nil
	return true
}

// await returns once every resource of list's kind that mgr's cache lists has
// been applied, or once ctx ends. A resource deleted meanwhile leaves the list,
// so it is never waited for.
func (l *Loaded) await(ctx context.Context, mgr manager.Manager, list client.ObjectList) {
	// The manager's readiness check on its cache waits, without a bound, for
	// every informer the cache holds when the check begins. A List before then
	// would add the routed kind's informer, and a list the API server never
	// answers would hold the manager there for good, short of the controller's
	// sync timeout that ends it. Elected closes after the cache's check.
	select {
	case <-mgr.Elected():
	case <-ctx.Done():
		return
	}
	_ = wait.PollUntilContextCancel(ctx, routesPoll, true, func(ctx context.Context) (bool, error) {
		// Until the informer has synced, List fails or blocks, and the
		// controller's sync timeout bounds both by ending the manager.
		if err := mgr.GetCache().List(ctx, list, client.UnsafeDisableDeepCopy); err != nil {
			return false, nil
		}
		return l.covers(list), nil
	})
}

// Process is one SNI proxy's life: the controller manager whose reconciler
// keeps the routing table, the client listener, and the Prometheus listener
// that the DaemonSet's readiness probe reads.
type Process struct {
	Manager manager.Manager
	// Routes is an empty list of the kind the reconciler routes, and Loaded is
	// where the reconciler reports each resource it has applied.
	Routes client.ObjectList
	Loaded *Loaded
	// Addr is the client listener's address, MetricsAddr the Prometheus one's.
	Addr, MetricsAddr string
	// Listen opens Addr and MetricsAddr once every route has loaded. When nil,
	// net.Listen is used.
	Listen  func(network, address string) (net.Listener, error)
	Limiter *Limiter
	Meter   *ByteMeter
	// Gatherer is the registry Meter was registered with.
	Gatherer prometheus.Gatherer
	// DrainTimeout bounds the drain the first signal starts (w6/m515).
	DrainTimeout time.Duration
	// Handle owns one accepted client connection.
	Handle func(net.Conn)
	Log    logr.Logger
}

// Run starts the manager, and opens the client listener and then the
// Prometheus one only once every resource the API server lists has its route
// (w1/196). Until then the pod is not Ready, so in a roll the node's old pod
// keeps serving: maxUnavailable 0 stops it only once the new one is Ready. The
// first SIGTERM or SIGINT ends stopping, which stops the manager, freezing the
// table, and starts the drain (w6/m515).
//
// Run returns nil after a drain, and when stopping ends before the routes have
// loaded. It returns an error, on which the proxy exits non-zero, when the
// manager exits on its own: before the routes have loaded, which is how a
// cache that cannot sync ends (the controller's sync timeout, 2 min), or
// afterwards, which would leave the table frozen.
func (p *Process) Run(stopping context.Context) error {
	// An empty table is healthy; the reconciler keeps the gauge from here on.
	p.Meter.SetHealthy(true)
	exited := make(chan error, 1)
	go func() { exited <- p.Manager.Start(stopping) }()
	if err := p.awaitRoutes(stopping, exited); err != nil || stopping.Err() != nil {
		return err
	}
	listen := p.Listen
	if listen == nil {
		listen = net.Listen
	}
	ln, err := listen("tcp", p.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", p.Addr, err)
	}
	metricsLn, err := listen("tcp", p.MetricsAddr)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("listen on %s: %w", p.MetricsAddr, err)
	}
	// ctx is the hard stop, for a manager or metrics listener that fails on
	// its own.
	ctx, hardStop := context.WithCancelCause(context.Background())
	defer hardStop(nil)
	metrics := &http.Server{Handler: p.Meter.Handler(p.Gatherer), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := metrics.Serve(metricsLn); !errors.Is(err, http.ErrServerClosed) {
			hardStop(fmt.Errorf("metrics listener: %w", err))
		}
	}()
	defer func() { _ = metrics.Close() }()
	go HardStopOnManagerExit(stopping, exited, func() { hardStop(errManagerExited) }, func(err error) {
		p.Log.Error(err, "manager exited")
	})
	p.Log.Info("routes loaded, accepting clients", "addr", p.Addr)

	// Serve admits each connection through the global cap BEFORE dispatching a
	// handler goroutine, shedding overload at accept time (finding 6), and
	// returns once a drain's last stream has ended.
	drain := Drain{Start: stopping.Done(), Timeout: p.DrainTimeout}
	Serve(ctx, ln, p.Limiter, p.Meter, drain, p.Handle, func(err error) {
		p.Log.Error(err, "accept error")
	})
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	// A drained process exits just after a Prometheus scrape, which reads the
	// bytes its last streams and the bound's closes counted (w6/151).
	p.Log.Info("drained", "scraped", p.Meter.AwaitFinalScrape(FinalScrapeWait))
	return nil
}

// awaitRoutes returns once every resource the manager's cache lists has been
// applied, or once stopping ends, and returns an error if the manager exits
// first.
func (p *Process) awaitRoutes(stopping context.Context, exited <-chan error) error {
	loading, stopLoading := context.WithCancel(stopping)
	defer stopLoading()
	loaded := make(chan struct{})
	go func() {
		defer close(loaded)
		p.Loaded.await(loading, p.Manager, p.Routes)
	}()
	select {
	case <-loaded:
		return nil
	case err := <-exited:
		if stopping.Err() != nil {
			return nil
		}
		return fmt.Errorf("the controller manager exited before every route loaded: %w",
			cmp.Or(err, errors.New("it returned no error")))
	}
}
