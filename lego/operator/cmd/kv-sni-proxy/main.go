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

// bex-kv-sni-proxy is the TLS/SNI pass-through public front door for managed
// Valkey. Public rediss:// clients keep end-to-end TLS to the existing Valkey
// server while this process owns source allowlists and wire-byte accounting.
package main

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/types/tiers/connlimit"
)

const (
	dialTimeout      = 10 * time.Second
	handshakeTimeout = 10 * time.Second

	// Admission bounds (finding 6); 0 disables a dimension. The pg-sni-proxy
	// mirror: each store's route admits twice its plan's limit, and these
	// protect the process and its other clients (docs/ADR021 § 9). All of one
	// workspace's stores share half the process: 6,144 over three replicas
	// holds every plan up to pro's 5,000, and not pro_plus or pro_max
	// (docs/ADR018, Datastore connection limits by plan).
	defaultMaxConns             = 4096 // BEX_KV_PROXY_MAX_CONNS
	defaultMaxConnsPerWorkspace = 2048 // BEX_KV_PROXY_MAX_CONNS_PER_WORKSPACE
	defaultMaxConnsPerSource    = 0    // BEX_KV_PROXY_MAX_CONNS_PER_SOURCE
	// Connections still in their handshake (PROXY header to SNI) are bounded
	// per network, apart from established ones, so a botnet inside a few
	// networks cannot hold the global cap for the whole handshake deadline. One
	// network is an IPv4 /24 or an IPv6 /64, and 32 of them fill the process.
	defaultMaxHandshakesPerNetwork = 128 // BEX_KV_PROXY_MAX_HANDSHAKES_PER_NETWORK

	// allowListRefusalPort is the port of a public store's stable Service
	// where its kv-internal-proxy answers the sources the store's allow list
	// refuses (w8/m562, controller.KeyValueAllowListRefusalPort).
	allowListRefusalPort = 6381
	// rejectAllowList counts a source a known store's allow list refused in
	// bex_kv_proxy_connections_rejected_total. It is the customer's own rule,
	// not a cap, so the shedding alert leaves it out.
	rejectAllowList = "allowlist"

	// Platform multi-SAN TLS cert/key for regional endpoints
	// (<region>-keyvalue.<BEX_KV_DOMAIN>) and optional upstream CA bundle.
	tlsCertFileEnv    = "BEX_KV_PROXY_TLS_CERT_FILE"
	tlsKeyFileEnv     = "BEX_KV_PROXY_TLS_KEY_FILE"
	upstreamCAFileEnv = "BEX_KV_PROXY_UPSTREAM_CA_FILE"
)

// environment is what main reads, under the names the DaemonSet sets. Of the
// rest, BEX_KV_PROXY_DRAIN_SECONDS bounds the drain a release's SIGTERM
// starts, in whole seconds, and unset or 0 closes every stream at once
// (w6/m515). BEX_KV_PROXY_IDLE_TIMEOUT and BEX_KV_PROXY_MAX_LIFETIME are the
// copy loop's idle and lifetime bounds (Go durations), both unset: a routed
// stream stays open however long it is silent and however old, as on Valkey
// (w6/149). Each is an incident lever, and the drain bound never exceeds a set
// idle timeout.
var environment = sniproxy.Environment{
	Prefix: "BEX_KV_PROXY_", Addr: ":6379", MetricsAddr: ":9093",
	MaxConns: defaultMaxConns, MaxConnsPerWorkspace: defaultMaxConnsPerWorkspace,
	MaxConnsPerSource: defaultMaxConnsPerSource, MaxHandshakesPerNetwork: defaultMaxHandshakesPerNetwork,
}

type kvRoute struct {
	ResourceID string
	ServerName string
	Region     string
	Backend    string
	// Refusal is the same Service's allow-list refusal port (w8/m562).
	Refusal string
	Allow   sniproxy.AllowLayers
	// Workspace is the workspace whose cap the store's connections share
	// (sniproxy.Workspace).
	Workspace string
	// Route and Capacity are the store's admission bucket and its size,
	// twice its plan's connection limit (sniproxy.RouteCapacity).
	Route    string
	Capacity int
}

// kvRouter maps each public store's name to its route, kept up to date by
// sniproxy.Watcher. Routes are sized from tiers/connlimit, never tiers, so a
// catalog edit leaves this binary byte-identical and rolls no pod (w6/154).
type kvRouter struct {
	sniproxy.RouteHealth
	mu       sync.RWMutex
	domain   string
	table    map[string]kvRoute
	private  map[string]string // store name -> effective Render region (for allowlist refusal on regional edge)
	regional *regionalTLSConfig
}

func newRouter(domain string) *kvRouter {
	// DNS names match case-insensitively, so Set's EqualFold install and
	// resolve's match agree on every casing of BEX_KV_DOMAIN.
	return &kvRouter{
		domain:  sniproxy.Hostname(domain),
		table:   map[string]kvRoute{},
		private: map[string]string{},
	}
}

// Set routes a public store whose external host is under the domain, and
// drops the route of one that is not, or whose allow list is malformed, which
// it records as such.
func (r *kvRouter) Set(kv *sniproxy.KeyValue) error {
	return r.Record(kv.Name, r.apply(kv))
}

func (r *kvRouter) apply(kv *sniproxy.KeyValue) error {
	if r.domain == "" {
		r.drop(kv.Name)
		return nil
	}
	region := effectiveRenderRegion(kv.Annotations)
	expectedHost := kv.Name + "." + r.domain
	if !kv.Spec.Public || !strings.EqualFold(kv.Status.ExternalHost, expectedHost) {
		r.mu.Lock()
		delete(r.table, kv.Name)
		if !kv.Spec.Public {
			r.private[kv.Name] = region
		} else {
			delete(r.private, kv.Name)
		}
		r.mu.Unlock()
		return nil
	}
	// Backend is the KeyValue's ClusterIP Service: its A record is the stable
	// VIP, so CoreDNS caching cannot hand a dial a restarted pod's old IP or a
	// cached NXDOMAIN (w1/m166 — it did while the Service was headless).
	service := fmt.Sprintf("%s.%s.svc.cluster.local", kv.Name, kv.Namespace)
	route := kvRoute{
		ResourceID: kv.Name,
		ServerName: strings.ToLower(expectedHost),
		Region:     region,
		Backend:    service + ":6380",
		Refusal:    fmt.Sprintf("%s:%d", service, allowListRefusalPort),
		Workspace:  sniproxy.Workspace(kv),
		Route:      kv.Namespace + "/" + kv.Name,
		Capacity:   sniproxy.RouteCapacity(connlimit.Valkey.Resolve(kv.Spec.Plan)),
	}
	allow, err := sniproxy.ParseAllowList(
		kv.Spec.IPAllowList, kv.Spec.EnvironmentIPAllowList, kv.Spec.WorkspaceIPAllowList)
	if err != nil {
		r.drop(kv.Name)
		return err
	}
	route.Allow = allow
	r.mu.Lock()
	r.table[kv.Name] = route
	delete(r.private, kv.Name)
	r.mu.Unlock()
	return nil
}

// Delete drops a store that is gone.
func (r *kvRouter) Delete(name string) {
	r.drop(name)
	r.Forget(name)
}

// drop removes one store's route, public or private.
func (r *kvRouter) drop(name string) {
	r.mu.Lock()
	delete(r.table, name)
	delete(r.private, name)
	r.mu.Unlock()
}

// admission is what a ClientHello's name and the client's source resolve to.
type admission int

const (
	// unrouted: no public store has the name. The client is closed after its
	// ClientHello, before any handshake.
	unrouted admission = iota
	// admitted: the store's allow list admits the source, which is relayed
	// to the store.
	admitted
	// refused: a public store has the name and its allow list refuses the
	// source, which is relayed to the store's refusal port (w8/m562).
	refused
)

func (r *kvRouter) resolve(sni string, source netip.Addr) (kvRoute, admission) {
	base, ok := strings.CutSuffix(sniproxy.Hostname(sni), "."+r.domain)
	if !ok || base == "" || strings.Contains(base, ".") {
		return kvRoute{}, unrouted
	}
	r.mu.RLock()
	route, ok := r.table[base]
	r.mu.RUnlock()
	if !ok {
		return kvRoute{}, unrouted
	}
	if !route.Allow.Admits(source) {
		return route, refused
	}
	return route, admitted
}

func (r *kvRouter) resolveRegional(username, requestedRegion string, source netip.Addr) (kvRoute, admission) {
	if username == "" {
		return kvRoute{}, unrouted
	}
	r.mu.RLock()
	route, ok := r.table[username]
	privRegion, isPriv := r.private[username]
	r.mu.RUnlock()
	if ok {
		if requestedRegion != "" && route.Region != requestedRegion {
			return kvRoute{}, unrouted
		}
		if !route.Allow.Admits(source) {
			return route, refused
		}
		return route, admitted
	}
	if isPriv {
		if requestedRegion != "" && privRegion != requestedRegion {
			return kvRoute{}, unrouted
		}
		return kvRoute{ResourceID: username, Region: privRegion}, refused
	}
	return kvRoute{}, unrouted
}

// proxy is what main read from the environment and built from it.
type proxy struct {
	sniproxy.Config
	router  *kvRouter
	limiter *sniproxy.Limiter
}

// process sets up the KeyValue watcher on mgr and returns the process main
// runs, which opens no listener until every KeyValue has its route (w1/196).
func (p *proxy) process(mgr manager.Manager, logger logr.Logger) (*sniproxy.Process, error) {
	registry := prometheus.NewRegistry()
	meter := sniproxy.NewByteMeter(registry, "kv_proxy", "key_value")
	loaded, err := sniproxy.Watch[sniproxy.KeyValue](mgr, p.router, meter)
	if err != nil {
		return nil, fmt.Errorf("set up the KeyValue watcher: %w", err)
	}
	return &sniproxy.Process{
		Manager: mgr, Routes: &sniproxy.KeyValueList{}, Loaded: loaded,
		Addr: p.Addr, MetricsAddr: p.MetricsAddr,
		Limiter: p.limiter, Meter: meter, Gatherer: registry,
		DrainTimeout: p.DrainTimeout, Log: logger,
		Handle: func(conn net.Conn) {
			handleConn(conn, p.router, meter, p.TrustedProxyCIDRs, p.limiter, p.Idle, p.MaxLifetime, logger)
		},
	}, nil
}

func main() {
	ctrl.SetLogger(zap.New())
	logger := ctrl.Log.WithName("kv-sni-proxy")
	domain := os.Getenv("BEX_KV_DOMAIN")
	if domain == "" {
		logger.Info("BEX_KV_DOMAIN is unset; proxy has no public routes")
	}
	cfg, ok := environment.Load(logger)
	if !ok {
		os.Exit(1)
	}
	upstreamRootCAs, err := loadUpstreamRootCAs(os.Getenv(upstreamCAFileEnv))
	if err != nil {
		logger.Error(err, "invalid upstream CA file")
		os.Exit(1)
	}
	router := newRouter(domain)
	if certs := newCertReloader(os.Getenv(tlsCertFileEnv), os.Getenv(tlsKeyFileEnv)); certs != nil {
		router.regional = &regionalTLSConfig{certs: certs, upstreamRootCAs: upstreamRootCAs}
	}
	mgr, err := sniproxy.NewManager(ctrl.GetConfigOrDie())
	if err != nil {
		logger.Error(err, "create manager")
		os.Exit(1)
	}
	process, err := (&proxy{Config: cfg, router: router, limiter: cfg.NewLimiter()}).process(mgr, logger)
	if err != nil {
		logger.Error(err, "set up the proxy")
		os.Exit(1)
	}
	// controller-runtime exits at once on a second signal.
	if err := process.Run(ctrl.SetupSignalHandler()); err != nil {
		logger.Error(err, "proxy stopped")
		os.Exit(1)
	}
}

func handleConn(
	conn net.Conn,
	router *kvRouter,
	meter *sniproxy.ByteMeter,
	trustedProxyCIDRs []netip.Prefix,
	limiter *sniproxy.Limiter,
	idle, maxLifetime time.Duration,
	logger sniproxy.Logger,
) {
	defer func() { _ = conn.Close() }()
	// The first bytes get the short PreHeaderTimeout; once they arrive the
	// handshake has handshakeTimeout from accept.
	admitted, ok := sniproxy.Admit(conn, trustedProxyCIDRs, limiter, meter, logger)
	if !ok {
		return
	}
	defer admitted.Release()
	reader, source := admitted.Reader, admitted.Source

	if _, err := reader.Peek(1); err != nil {
		return
	}
	deadline := admitted.Start.Add(handshakeTimeout)
	_ = conn.SetReadDeadline(deadline)
	record, err := sniproxy.ReadTLSRecord(reader, nil)
	if err != nil {
		logger.Info("TLS ClientHello read failed", "err", err)
		return
	}
	sni, err := sniproxy.ExtractSNI(record)
	if err != nil {
		logger.Info("TLS ClientHello has no usable SNI", "err", err)
		return
	}
	mode, requestedRegion := router.classifySNI(sni, router.regional.available())
	switch mode {
	case sniRegional:
		handleRegionalConn(conn, reader, record, requestedRegion, source, deadline,
			router, meter, limiter, admitted.ReleaseHandshake, idle, maxLifetime, router.regional, logger)
		return
	case sniInvalid:
		if sni == "" {
			logger.Info("TLS ClientHello has no usable SNI", "err", err)
		} else {
			logger.Info("no allowed route", "sni", sni)
		}
		return
	}
	route, verdict := router.resolve(sni, source)
	switch verdict {
	case unrouted:
		logger.Info("no allowed route", "sni", sni)
		return
	case refused:
		// The refused client keeps its handshake slot for its whole life,
		// which ends handshakeTimeout after accept, and takes no route slot.
		meter.Reject(rejectAllowList)
		logger.Info("connection refused by the allow list", "resource", route.ResourceID, "source", source.String())
		refuseAllowList(conn, reader, record, route, deadline, logger)
		return
	}
	admitted.ReleaseHandshake()
	_ = conn.SetReadDeadline(time.Time{})
	// The store's route admits twice its plan's limit, so the client past the
	// limit reaches kv-internal-proxy and reads Valkey's refusal (w6/m457).
	releaseRoute, shed := limiter.AcquireRoute(route.Workspace, route.Route, route.Capacity)
	if shed != "" {
		meter.Reject(shed)
		logger.Info("connection rejected: at capacity", "reason", shed,
			"resource", route.ResourceID, "capacity", route.Capacity, "workspace", route.Workspace)
		return
	}
	defer releaseRoute()
	backend, err := net.DialTimeout("tcp", route.Backend, dialTimeout)
	if err != nil {
		logger.Error(err, "dial backend", "resource", route.ResourceID)
		return
	}
	defer func() { _ = backend.Close() }()
	if _, err := backend.Write(record); err != nil {
		logger.Error(err, "forward TLS ClientHello", "resource", route.ResourceID)
		return
	}
	// No idle or lifetime bound by default (w6/149): the stream ends when the
	// client, the edge load balancer or Valkey ends it.
	sniproxy.CopyBidirectional(conn, backend, meter, route.Workspace, route.ResourceID, "key_value", idle, maxLifetime)
}

// refuseAllowList relays a client the store's allow list refuses to the
// store's refusal port, where its kv-internal-proxy ends TLS with the store's
// certificate and answers each command with Render's "Client IP address is
// not in the allowlist.", never dialing Valkey (w8/m562). Both sides end at
// deadline. The bytes are no use of the store, so none is metered as its
// egress. A dial that fails (a store whose held proxy template has no refusal
// listener yet, or whose Service still selects Valkey, which never listens on
// the port) closes the client, as every refused client was closed before.
func refuseAllowList(
	conn net.Conn, buffered io.Reader, hello []byte, route kvRoute, deadline time.Time,
	logger interface {
		Info(msg string, keysAndValues ...any)
	},
) {
	refusal, err := (&net.Dialer{Deadline: deadline}).Dial("tcp", route.Refusal)
	if err != nil {
		logger.Info("allow-list refusal unreachable", "resource", route.ResourceID, "err", err)
		return
	}
	defer func() { _ = refusal.Close() }()
	if conn.SetDeadline(deadline) != nil || refusal.SetDeadline(deadline) != nil {
		return
	}
	if _, err := refusal.Write(hello); err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A client that half-closes after its last command still reads the
		// replies to it.
		if _, err := io.Copy(refusal, buffered); err == nil {
			if tcp, ok := refusal.(*net.TCPConn); ok {
				_ = tcp.CloseWrite()
				return
			}
		}
		_ = refusal.Close()
	}()
	_, _ = io.Copy(conn, refusal)
	_ = conn.Close()
	_ = refusal.Close()
	<-done
}
