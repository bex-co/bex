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

// bex-pg-sni-proxy is the Postgres-aware SNI front-door for external
// managed-database connections. Traefik's TCP/SNI routing reads hostname from
// the TLS ClientHello, but the libpq default (preamble-mode) sends a cleartext
// SSLRequest BEFORE the TLS ClientHello — so Traefik can't route it.
//
// The proxy sits on :5432, handles the SSLRequest negotiation, peeks at the
// TLS ClientHello to extract the SNI hostname, and dials the correct CNPG
// backend directly. Direct-TLS clients (PG 17+ sslnegotiation=direct) are also
// handled transparently. See docs/ADR009-postgresql-management.md.
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/types/env"
	"github.com/bex-co/bex/lego/types/tiers/connlimit"
)

const (
	sslRequestMagic = int32(80877103) // 0x04D2162F — PostgreSQL SSLRequest magic
	sslRequestLen   = int32(8)
	sslByte         = byte('S') // server replies 'S' to accept SSL

	defaultAddr        = ":5432"
	defaultMetricsAddr = ":9092"
	dialTimeout        = 10 * time.Second

	// Admission bounds (finding 6); 0 disables a dimension. Each
	// route admits twice its server's own limit (sniproxy.RouteCapacity), so
	// these protect the process only, sized so no tenant within its plan
	// reaches them (w6/m457, docs/ADR009-postgresql-management.md § External
	// connection admission). The global cap covers this replica's share of the
	// edge load balancer, which admits 10,000 connections across three
	// replicas. No per-source cap by default: one client host may hold its
	// datastores' whole limits, as on Render.
	defaultMaxConns          = 4096 // BEX_PROXY_MAX_CONNS
	defaultMaxConnsPerSource = 0    // BEX_PROXY_MAX_CONNS_PER_SOURCE
	// Connections still in their handshake (PROXY header to SNI) are bounded
	// per network, apart from established ones, so a botnet inside a few
	// networks cannot hold the global cap for the whole handshake deadline. One
	// network is an IPv4 /24 or an IPv6 /64, and 32 of them fill the process.
	defaultMaxHandshakesPerNetwork = 128 // BEX_PROXY_MAX_HANDSHAKES_PER_NETWORK

	// drainSecondsEnv bounds the drain a release's SIGTERM starts, in whole
	// seconds; unset or 0 closes every stream at once (w6/m515).
	drainSecondsEnv = "BEX_PROXY_DRAIN_SECONDS"
	// idleTimeoutEnv and maxLifetimeEnv are the copy loop's idle and lifetime
	// bounds (Go durations), both unset: a routed stream stays open however
	// long it is silent and however old, as on PostgreSQL (w6/149). Each is an
	// incident lever, and the drain bound never exceeds a set idle timeout.
	idleTimeoutEnv = "BEX_PROXY_IDLE_TIMEOUT"
	maxLifetimeEnv = "BEX_PROXY_MAX_LIFETIME"
)

// handshakeTimeoutNanos bounds the PROXY/TLS preamble and protocol refusals so
// a slow- or no-byte connection cannot pin a goroutine + file descriptor
// indefinitely (the sibling kv-sni-proxy sets the same control). Cleared once
// SNI is resolved. Atomic so tests can shorten it without racing active handlers.
var handshakeTimeoutNanos atomic.Int64

func init() {
	handshakeTimeoutNanos.Store(int64(10 * time.Second))
}

func currentHandshakeTimeout() time.Duration {
	return time.Duration(handshakeTimeoutNanos.Load())
}

// backendSSLReplyTimeout bounds the wait for the backend's one-byte answer to
// the proxy's SSLRequest. A variable so a test can shorten it.
var backendSSLReplyTimeout = dialTimeout

var scheme = runtime.NewScheme()

// The scheme holds sniproxy's routing views, never lego/types/v1alpha1, so a
// CRD edit leaves this binary byte-identical and rolls no pod (w6/150). Routes
// are sized from tiers/connlimit, never tiers, so a catalog edit does neither
// (w6/154).
func init() {
	utilruntime.Must(sniproxy.AddToScheme(scheme))
}

// dbRouter maps `<dbname>` → `<namespace>` for all Database CRs in the cluster.
// SNI hostname `<dbname>.<domain>` is resolved at connection time. The router is
// kept up-to-date by a controller-runtime reconciler watching Database events.
type dbRouter struct {
	mu     sync.RWMutex
	domain string                    // BEX_DB_DOMAIN, e.g. "db.bex.co"
	table  map[string]dbRoutingEntry // dbname → exact public routing intent
	// hosts maps every public hostname VARIANT (rw, -pool, -ro-<replica>,
	// -rp-<replica>) to the routes that can serve it, each with its backend
	// precomputed. resolve() is then an O(1) map hit per unauthenticated
	// handshake instead of an O(global database count) table scan under the
	// read lock — an unknown-SNI flood used to pay the full scan before
	// route-scoped admission applied (codex-security round 12, finding 9; the
	// sibling kv-sni-proxy always resolved this way). A slice per key keeps the
	// (rare, degenerate) case
	// where two databases claim the same host label — e.g. "x" with pooler and
	// a database literally named "x-pool" — falling through like the scan did.
	hosts   map[string][]hostRoute
	invalid map[string]bool // malformed CRs keep global source health false
}

type dbRoutingEntry struct {
	namespace string
	pooler    bool
	replicas  map[string]bool
	allow     sniproxy.AllowLayers
	// maxConnections is the plan's PostgreSQL max_connections, which the
	// primary and every replica run.
	maxConnections int32
}

// hostRoute is one precomputed resolution of a public hostname label.
type hostRoute struct {
	db       string // owning database name (allowlist identity)
	backend  string // resolved backend address
	key      string // admission bucket: namespace, database and label
	capacity int    // connections the route admits at once
}

type dbRoute struct {
	Database string
	Backend  string
	// Route and Capacity are the admission bucket and its size: twice the
	// limit of the server behind this hostname (sniproxy.RouteCapacity).
	Route    string
	Capacity int
}

func newRouter(domain string) *dbRouter {
	return &dbRouter{
		domain:  strings.ToLower(strings.TrimSuffix(domain, ".")),
		table:   make(map[string]dbRoutingEntry),
		hosts:   make(map[string][]hostRoute),
		invalid: make(map[string]bool),
	}
}

func (r *dbRouter) set(db *sniproxy.Database) error {
	if !db.Spec.Public || r.domain == "" {
		r.delete(db.Name)
		return nil
	}
	entry := dbRoutingEntry{
		namespace: db.Namespace, pooler: db.Spec.Pooler, replicas: map[string]bool{},
		maxConnections: connlimit.Postgres.Resolve(db.Spec.Plan),
	}
	for _, replica := range db.Spec.ReadReplicas {
		entry.replicas[replica.Name] = true
	}
	allow, err := sniproxy.ParseAllowList(
		db.Spec.IPAllowList, db.Spec.EnvironmentIPAllowList, db.Spec.WorkspaceIPAllowList)
	if err != nil {
		r.mu.Lock()
		r.deleteLocked(db.Name)
		r.invalid[db.Name] = true
		r.mu.Unlock()
		return err
	}
	entry.allow = allow
	r.mu.Lock()
	defer r.mu.Unlock()
	r.table[db.Name] = entry
	delete(r.invalid, db.Name)
	r.indexLocked(db.Name, entry)
	return nil
}

// indexLocked (re)builds the hostname-variant index for one database. The
// caller holds the write lock. Each read replica is its own instance with its
// own PgBouncer (w6/m467), and each public label is named after, and routes
// to, the Service behind it: <db>-ro-<replica> to the replica's instance,
// <db>-rp-<replica> to its pooler (sniproxy.ReadReplicaServiceName,
// ReadReplicaPoolerName). Each label is its own admission bucket, sized from
// the server behind it: the plan's max_connections for the primary and each
// replica (Render limits each replica like its primary), PgBouncer's client
// limit for every pooler.
func (r *dbRouter) indexLocked(name string, entry dbRoutingEntry) {
	r.dropIndexLocked(name)
	add := func(label, service string, limit int32) {
		r.hosts[label] = append(r.hosts[label], hostRoute{
			db:       name,
			backend:  fmt.Sprintf("%s.%s.svc.cluster.local:5432", service, entry.namespace),
			key:      entry.namespace + "/" + name + "/" + label,
			capacity: sniproxy.RouteCapacity(limit),
		})
	}
	add(name, name+"-rw", entry.maxConnections)
	if entry.pooler {
		add(name+"-pool", name+"-pooler", connlimit.PostgresPoolerMaxClientConn)
	}
	for replica := range entry.replicas {
		service := sniproxy.ReadReplicaServiceName(name, replica)
		add(service, service, entry.maxConnections)
		if entry.pooler {
			pooler := sniproxy.ReadReplicaPoolerName(name, replica)
			add(pooler, pooler, connlimit.PostgresPoolerMaxClientConn)
		}
	}
}

// dropIndexLocked removes name's variants from the hostname index, preserving
// other databases' claims to the same labels. The caller holds the write lock.
func (r *dbRouter) dropIndexLocked(name string) {
	for label, routes := range r.hosts {
		kept := routes[:0]
		for _, rt := range routes {
			if rt.db != name {
				kept = append(kept, rt)
			}
		}
		if len(kept) == 0 {
			delete(r.hosts, label)
		} else {
			r.hosts[label] = kept
		}
	}
}

func (r *dbRouter) delete(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleteLocked(name)
}

// deleteLocked drops one database's route and hostname variants. The caller
// holds the write lock.
func (r *dbRouter) deleteLocked(name string) {
	delete(r.table, name)
	delete(r.invalid, name)
	r.dropIndexLocked(name)
}

func (r *dbRouter) healthy() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.invalid) == 0
}

// resolve maps an SNI hostname to a backend TCP address.
// Supported patterns (every backend on port 5432; the port the client dialed
// at the edge never matters, only the SNI):
//   - <dbname>.<domain>           → <dbname>-rw.<ns>.svc.cluster.local:5432
//   - <dbname>-pool.<domain>      → <dbname>-pooler.<ns>.svc.cluster.local:5432
//   - <dbname>-ro-<rep>.<domain>  → <dbname>-ro-<rep>.<ns>.svc.cluster.local:5432
//   - <dbname>-rp-<rep>.<domain>  → <dbname>-rp-<rep>.<ns>.svc.cluster.local:5432
func (r *dbRouter) resolve(sni string, source netip.Addr) (dbRoute, bool) {
	if r.domain == "" {
		return dbRoute{}, false
	}
	base, ok := strings.CutSuffix(strings.ToLower(strings.TrimSuffix(sni, ".")), "."+r.domain)
	if !ok {
		return dbRoute{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	// round 12, finding 9: one map hit, not a table scan. Unknown labels — the
	// pre-authentication flood shape — resolve in O(1); allowlists (round-5
	// finding 15) are still scanned only for the matched route, and a name the
	// source can't use still falls through to a differently-keyed claim.
	for _, rt := range r.hosts[base] {
		entry, ok := r.table[rt.db]
		if !ok {
			continue
		}
		if !entry.allow.Admits(source) {
			continue
		}
		return dbRoute{Database: rt.db, Backend: rt.backend, Route: rt.key, Capacity: rt.capacity}, true
	}
	return dbRoute{}, false
}

// dbWatcher is a controller-runtime reconciler that keeps dbRouter in sync with
// Database CRs. It does no patching — read only. Runs in every namespace.
type dbWatcher struct {
	client.Client
	router *dbRouter
	meter  *sniproxy.ByteMeter
}

func (w *dbWatcher) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	var db sniproxy.Database
	if err := w.Get(ctx, req.NamespacedName, &db); err != nil {
		if apierrors.IsNotFound(err) {
			w.router.delete(req.Name)
			w.meter.SetHealthy(w.router.healthy())
		}
		return reconcile.Result{}, client.IgnoreNotFound(err)
	}
	if !db.DeletionTimestamp.IsZero() {
		w.router.delete(db.Name)
	} else if err := w.router.set(&db); err != nil {
		w.meter.SetHealthy(w.router.healthy())
		return reconcile.Result{}, err
	}
	w.meter.SetHealthy(w.router.healthy())
	return reconcile.Result{}, nil
}

func main() {
	ctrl.SetLogger(zap.New())
	log := ctrl.Log.WithName("pg-sni-proxy")

	addr := env.Or("BEX_PROXY_ADDR", defaultAddr)
	domain := os.Getenv("BEX_DB_DOMAIN")
	if domain == "" {
		log.Info("BEX_DB_DOMAIN is unset — proxy will refuse all connections (no routing table)")
	}
	trustedProxyCIDRs, err := sniproxy.ParseTrustedProxyCIDRs(os.Getenv("BEX_PROXY_PROTOCOL_TRUSTED_CIDRS"))
	if err != nil {
		log.Error(err, "invalid BEX_PROXY_PROTOCOL_TRUSTED_CIDRS")
		os.Exit(1)
	}
	limiter := sniproxy.NewLimiter(
		sniproxy.EnvInt(log, "BEX_PROXY_MAX_CONNS", defaultMaxConns),
		sniproxy.EnvInt(log, "BEX_PROXY_MAX_CONNS_PER_SOURCE", defaultMaxConnsPerSource),
	)
	limiter.SetHandshakeLimit(
		sniproxy.EnvInt(log, "BEX_PROXY_MAX_HANDSHAKES_PER_NETWORK", defaultMaxHandshakesPerNetwork),
	)
	idleTimeout, maxLifetime := sniproxy.StreamBounds(log, idleTimeoutEnv, maxLifetimeEnv)
	drainTimeout, err := sniproxy.DrainSeconds(drainSecondsEnv)
	if err != nil {
		log.Error(err, "invalid drain bound")
		os.Exit(1)
	}

	router := newRouter(domain)
	noSNITLS, err := newNoSNITLSConfig()
	if err != nil {
		log.Error(err, "failed to generate no-SNI self-signed certificate")
		os.Exit(1)
	}
	registry := prometheus.NewRegistry()
	meter := sniproxy.NewByteMeter(registry, "pg_proxy", "postgres")

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		// Dedicated plaintext Prometheus listener below; disable controller-runtime's.
		Metrics:        metricsserver.Options{BindAddress: "0"},
		LeaderElection: false,
	})
	if err != nil {
		log.Error(err, "unable to create manager")
		os.Exit(1)
	}

	if err := ctrl.NewControllerManagedBy(mgr).
		For(&sniproxy.Database{}).
		Complete(&dbWatcher{Client: mgr.GetClient(), router: router, meter: meter}); err != nil {
		log.Error(err, "unable to set up Database watcher")
		os.Exit(1)
	}

	// The first SIGTERM or SIGINT ends stopping: the manager stops, which
	// freezes the routing table, and the listener drains (w6/m515).
	// controller-runtime exits at once on a second signal. ctx is the hard
	// stop, for a manager or metrics listener that fails on its own.
	stopping := ctrl.SetupSignalHandler()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start the manager (and its cache) in the background.
	mgrErrCh := make(chan error, 1)
	go func() { mgrErrCh <- mgr.Start(stopping) }()

	// Wait for the cache to sync before accepting connections, so the first
	// connection doesn't race with the initial list.
	if !mgr.GetCache().WaitForCacheSync(stopping) {
		log.Error(fmt.Errorf("cache sync timed out"), "failed to sync Database cache")
		os.Exit(1)
	}
	meter.SetHealthy(true)
	metricsAddr := env.Or("BEX_PROXY_METRICS_ADDR", defaultMetricsAddr)
	metricsServer := &http.Server{
		Addr: metricsAddr, Handler: meter.Handler(registry),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error(err, "metrics listener failed", "addr", metricsAddr)
			cancel()
		}
	}()
	defer func() { _ = metricsServer.Close() }()
	log.Info("cache synced, starting TCP listener", "addr", addr)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Error(err, "failed to listen", "addr", addr)
		os.Exit(1)
	}
	go sniproxy.HardStopOnManagerExit(stopping, mgrErrCh, cancel, func(err error) {
		log.Error(err, "manager exited")
	})

	// Serve admits each connection through the global cap BEFORE dispatching a
	// handler goroutine, shedding overload at accept time (finding 6), and
	// returns once a drain's last stream has ended.
	drain := sniproxy.Drain{Start: stopping.Done(), Timeout: drainTimeout}
	sniproxy.Serve(ctx, ln, limiter, meter, drain, func(conn net.Conn) {
		handleConn(conn, router, meter, trustedProxyCIDRs, limiter, noSNITLS, idleTimeout, maxLifetime, log)
	}, func(err error) {
		log.Error(err, "accept error")
	})
	// A drained process exits just after a Prometheus scrape, which reads the
	// bytes its last streams and the bound's closes counted (w6/151). A hard
	// stop exits at once.
	if ctx.Err() == nil {
		log.Info("drained", "scraped", meter.AwaitFinalScrape(sniproxy.FinalScrapeWait))
	}
}

// handleConn handles one incoming client connection:
//  1. Detects PostgreSQL SSLRequest preamble vs direct TLS.
//  2. Buffers the TLS ClientHello and extracts the SNI hostname.
//  3. Dials the matching CNPG backend.
//  4. Re-negotiates SSL with the backend (for preamble-mode clients).
//  5. Splices the connection bidirectionally.
func handleConn(
	conn net.Conn,
	router *dbRouter,
	meter *sniproxy.ByteMeter,
	trustedProxyCIDRs []netip.Prefix,
	limiter *sniproxy.Limiter,
	noSNITLS *tls.Config,
	idle, maxLifetime time.Duration,
	log interface {
		Info(msg string, keysAndValues ...any)
		Error(err error, msg string, keysAndValues ...any)
	},
) {
	defer func() { _ = conn.Close() }()
	// Bound the handshake reads (PROXY preamble + SSLRequest peek + TLS
	// ClientHello) so a slowloris connection can't hold this goroutine and fd
	// open (codex-security #2). The first bytes get the short PreHeaderTimeout;
	// once they arrive the handshake has handshakeTimeout from accept. Cleared
	// once SNI is resolved, before relay.
	start := time.Now()
	_ = conn.SetReadDeadline(start.Add(sniproxy.PreHeaderTimeout()))
	reader := bufio.NewReader(conn)
	source, err := sniproxy.ReadProxySource(reader, conn.RemoteAddr(), trustedProxyCIDRs)
	if err != nil {
		log.Info("invalid PROXY protocol header", "err", err)
		return
	}

	// Per-source admission (finding 6): one client IP can't monopolize the proxy.
	// Applied here — after the real source is resolved from any PROXY header —
	// and BEFORE dialing the backend, so a shed connection opens no backend dial.
	releaseSource, ok := limiter.AcquireSource(source)
	if !ok {
		meter.Reject("source")
		log.Info("connection rejected: per-source limit reached", "source", source.String())
		return
	}
	defer releaseSource()

	// Handshake admission: a connection that has not said what it wants counts
	// against its network's share of unfinished handshakes, so stalled ones
	// cannot fill the global cap for the whole handshake deadline.
	releaseHandshake, ok := limiter.AcquireHandshake(source)
	if !ok {
		meter.Reject(sniproxy.ScopeHandshake)
		log.Info("connection rejected: handshake limit reached", "source", source.String())
		return
	}
	defer releaseHandshake()

	// Peek at the first 8 bytes to dispatch GSSENCRequest, SSLRequest,
	// direct TLS, or a plaintext StartupMessage.
	var peek [8]byte
	if _, err := io.ReadFull(reader, peek[:]); err != nil {
		return
	}
	_ = conn.SetDeadline(start.Add(currentHandshakeTimeout()))

	// Accept at most one GSSENCRequest per connection, answer 'N', and
	// dispatch the client's follow-up opening on the same connection.
	if isGSSENCRequest(peek) {
		if _, err := conn.Write([]byte{gssDeclineByte}); err != nil {
			return
		}
		if _, err := io.ReadFull(reader, peek[:]); err != nil {
			return
		}
	}

	msgLen := int32(binary.BigEndian.Uint32(peek[0:4]))
	msgCode := int32(binary.BigEndian.Uint32(peek[4:8]))
	isSSLRequest := msgLen == sslRequestLen && msgCode == sslRequestMagic
	isDirectTLS := peek[0] == sniproxy.TLSHandshakeType

	if !isSSLRequest && !isDirectTLS {
		if startupLen, ok := isStartupHeader(peek); ok {
			refuseTLSRequired(conn, reader, meter, source, startupLen, log)
			return
		}
		log.Info("unknown protocol header, closing", "byte0", fmt.Sprintf("%02x", peek[0]))
		return
	}

	if isSSLRequest {
		// Tell the client we support SSL, then read its TLS ClientHello.
		if _, err := conn.Write([]byte{sslByte}); err != nil {
			return
		}
	}

	// initial holds bytes already peeked that belong to the TLS record.
	var initial []byte
	if isDirectTLS {
		initial = peek[:] // first 8 bytes are the start of the TLS record
	}

	clientHello, err := sniproxy.ReadTLSRecord(reader, initial)
	if err != nil {
		log.Info("failed to read TLS ClientHello", "err", err)
		return
	}

	sni, err := sniproxy.ExtractSNI(clientHello)
	if err != nil {
		log.Info("invalid TLS ClientHello", "err", err)
		return
	}
	if sni == "" {
		meter.Reject(rejectNoSNI)
		log.Info("connection refused: no SNI in ClientHello", "source", source.String())
		refuseNoSNI(conn, reader, clientHello, noSNITLS, log)
		return
	}
	// Handshake consumed — free its slot and clear the deadline so backend
	// reads/relaying are governed only by the upstream proxy's own timeouts,
	// not this bound.
	releaseHandshake()
	_ = conn.SetDeadline(time.Time{})

	route, ok := router.resolve(sni, source)
	if !ok {
		log.Info("no route for SNI", "sni", sni)
		return
	}
	// The route admits twice its server's limit, so the client past the
	// limit reaches PostgreSQL and reads its refusal (w6/m457).
	releaseRoute, ok := limiter.AcquireRoute(route.Route, route.Capacity)
	if !ok {
		meter.Reject(sniproxy.ScopeResource)
		log.Info("connection rejected: route at capacity", "route", route.Route, "capacity", route.Capacity)
		return
	}
	defer releaseRoute()

	back, err := net.DialTimeout("tcp", route.Backend, dialTimeout)
	if err != nil {
		log.Error(err, "dial backend failed", "backend", route.Backend)
		return
	}
	defer func() { _ = back.Close() }()

	if isSSLRequest {
		// Replicate the SSLRequest/S handshake with the backend so it upgrades
		// to TLS before we forward the ClientHello.
		if _, err := back.Write(peek[:]); err != nil {
			return
		}
		// The client's deadline was cleared above, so bound the backend's
		// one-byte answer here: a backend that accepts and never answers must
		// not pin the global, source and route slots after the client leaves.
		_ = back.SetReadDeadline(time.Now().Add(backendSSLReplyTimeout))
		var resp [1]byte
		if _, err := io.ReadFull(back, resp[:]); err != nil {
			return
		}
		_ = back.SetReadDeadline(time.Time{})
		if resp[0] != sslByte {
			log.Info("backend declined SSL", "response", resp[0])
			return
		}
	}

	// Forward the buffered TLS ClientHello to the backend; the TLS handshake
	// continues transparently (the proxy is not a TLS terminator).
	if _, err := back.Write(clientHello); err != nil {
		return
	}

	// Splice the two sides bidirectionally. The TLS session is end-to-end between
	// the client and CNPG — the proxy never sees the plaintext. No idle or
	// lifetime bound by default (w6/149): the stream ends when the client, the
	// edge load balancer or PostgreSQL ends it.
	sniproxy.CopyBidirectional(conn, back, meter, route.Database, "postgres", idle, maxLifetime)
}
