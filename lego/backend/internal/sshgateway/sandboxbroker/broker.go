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

package sandboxbroker

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

const (
	defaultIdleTimeout         = 5 * time.Minute
	defaultDialTimeout         = 10 * time.Second
	defaultTLSHandshakeTimeout = 10 * time.Second
	// serverFirstGrace is how long a transparent connection Envoy read no
	// host for waits for its client's first bytes before the broker dials its
	// destination anyway, so that a server that speaks first is heard
	// (serveUnnamed). A TLS client's ClientHello is already waiting in Envoy
	// when the tunnel opens, so it arrives well within it and its connection
	// is decided without a dial it would not use.
	serverFirstGrace = 100 * time.Millisecond
	// uploadPatience is how long an HTTP/2 request with a body waits for room
	// in its sandbox's memory.
	uploadPatience = 30 * time.Second
	// allowListHelloTimeout is how long an allow-list sandbox's proxy tunnel
	// waits for its ClientHello, as long as its direct connection does
	// (sandbox-https's listener_filters_timeout,
	// deploy/gitops/base/sandbox-credential-broker.yaml).
	allowListHelloTimeout = 15 * time.Second

	outcomeInjected    = "injected"
	outcomePassthrough = "passthrough"
	outcomeDenied      = "denied"
	outcomeError       = "error"
)

// LookupClient fetches a verified sandbox Pod's networkPolicy and enabled group
// credentials from bex-api's internal :8091 broker lookup route.
// *sandbox.BrokerLookupClient satisfies it.
type LookupClient interface {
	Lookup(ctx context.Context, req sandbox.BrokerLookupRequest) (sandbox.BrokerLookupResponse, error)
}

// Broker is the Pod-bound outbound HTTPS credential broker for /v1/sandboxes
// Pods (w2/m534, docs/ADR122-sandbox-credential-brokering.md).
//
// Security invariants:
//   - Identity comes strictly from direct TCP source Pod IP + immutable sandbox
//     labels (`app.bex.co/regime=sandbox`, `bex.co/sandbox-id`,
//     `bex.co/sandbox-group`, non-terminating, `bex.co/agent-session` absent).
//     Caller-supplied `Proxy-Authorization` headers are never trusted.
//   - A CONNECT's port is part of the sandbox's networkPolicy: any port under
//     allow-all, as direct egress allows (w8-routine/449), and 443 only under
//     allow-list. Plain HTTP requests and non-443 ports never receive
//     injected credentials.
//   - An allow-list sandbox's bytes leave only as TLS to a server name on its
//     list, whichever entry they came through.
//   - The SSRF floor refuses, on every port, private and reserved ranges and
//     every address of the cluster's nodes, the host and remote-node floor
//     direct sandbox egress has.
//   - Uncredentialed hosts pass through raw TCP/TLS unmodified (real upstream
//     server certificate preserved).
//   - Credentialed hosts on port 443 terminate TLS with a short-lived exact-host
//     Broker CA leaf cert, reject SNI and Host smuggling, inject the single
//     winning credential on matching (method, path), forward over verified
//     public-root TLS to the resolve-once SSRF-checked IP, and return 3xx
//     responses unfollowed. TRACE and TRACK get no credential, and a
//     response's status text and headers reach the sandbox without the
//     injected secret.
//   - Zero secret bytes ever enter logs, error bodies, or metrics.
type Broker struct {
	Pods PodResolver
	API  LookupClient
	CA   *CA
	// Nodes lists the cluster's node addresses, which the broker never dials.
	Nodes   sshgateway.NodeAddrs
	Metrics *sshgateway.Metrics
	// Limits bound the proxy entry's connections in this replica.
	Limits ConnLimits

	// Interceptors names the node a transparent connection's peer is the
	// Cilium proxy of; nil leaves the transparent entry unavailable.
	Interceptors Interceptors
	// TransparentLimits bound the transparent entry's connections in this
	// replica, apart from Limits: every connection a group sandbox makes on
	// TCP 443 crosses it, not only a proxy client's. A sandbox Pod's own cap
	// is TransparentPodCaps' for its networkPolicy, whatever PerPod says.
	TransparentLimits ConnLimits
	// TransparentPodCaps are a sandbox Pod's concurrent transparent
	// connections by its networkPolicy; a zero cap uses Render's
	// (DefaultTransparentMaxConnsAllowAll, DefaultTransparentMaxConnsAllowList).
	TransparentPodCaps TransparentPodCaps

	// Resolver and Dial are seams; nil uses net.DefaultResolver and net.Dialer.
	// The proxy resolves once and dials the verified public IP directly.
	Resolver Resolver
	Dial     func(ctx context.Context, network, address string) (net.Conn, error)

	// DenyPrefixes adds deployment-specific cluster CIDRs to the SSRF floor.
	DenyPrefixes []netip.Prefix

	// IdleTimeout ends a relayed byte stream (the passthrough tunnel, an
	// upgraded WebSocket) once nothing has moved either way for it, and
	// bounds each read and write of a terminated connection; zero uses 5m.
	// Neither the tunnel nor a terminated connection has a lifetime of its
	// own, as direct egress has none (w8-routine/444, w8-routine/445): a
	// request lives until the sandbox or the upstream ends it.
	IdleTimeout time.Duration
	// ServerFirstGrace is serverFirstGrace unless set; a seam, so that a test
	// decides which comes first, its client's bytes or the grace.
	ServerFirstGrace time.Duration

	// UpstreamRootCAs overrides system roots for upstream TLS verification
	// (nil in production uses OS system roots; tests inject a loopback root CA).
	UpstreamRootCAs *x509.CertPool
	// Logf overrides log.Printf for secret-free operational logging.
	Logf func(format string, args ...any)

	proxyConns, transparentConns connCounter
	// memory counts what both entries' connections may hold.
	memory memoryLedger
}

// Enabled reports whether all required broker dependencies are wired.
func (b *Broker) Enabled() bool {
	return b != nil && b.Pods != nil && b.API != nil && b.CA != nil && b.Nodes != nil
}

// Handler serves the broker listener (CONNECT + GET /healthz).
func (b *Broker) Handler() http.Handler { return http.HandlerFunc(b.serve) }

// TransparentHandler serves the transparent entry (CONNECT + GET /healthz):
// the sandbox connections Cilium's Envoy took from TCP 443 (w4/m1208).
func (b *Broker) TransparentHandler() http.Handler { return http.HandlerFunc(b.serveTransparent) }

// The entry a connection arrived through, the label that tells them apart in
// the requests metric.
const (
	entryProxy       = "proxy"
	entryTransparent = "transparent"
)

// The headers Cilium's Envoy adds to the CONNECT it opens for a redirected
// sandbox connection (deploy/gitops/base/sandbox-credential-broker.yaml): the
// sandbox Pod's own address, and the address the sandbox connected to.
const (
	headerSandboxAddr = "X-Bex-Sandbox-Addr"
	headerOriginalDst = "X-Bex-Original-Dst"
)

// noSNIHost is what Envoy writes for the %REQUESTED_SERVER_NAME% of a
// connection whose ClientHello names no server (or that is not TLS).
const noSNIHost = "-"

func (b *Broker) serve(w http.ResponseWriter, r *http.Request) {
	if !b.connectRequest(w, r, entryProxy) {
		return
	}
	sourceIP, err := sshgateway.RemoteIP(r.RemoteAddr)
	if err != nil {
		b.Metrics.SandboxBrokerRequest(entryProxy, outcomeDenied)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// Authenticate strictly by direct source Pod IP + immutable labels. The
	// Pod also says which workspace the connection counts against; until it is
	// read, the listener's bound for one source holds.
	pod, err := b.Pods.ResolveSandboxPod(r.Context(), sourceIP)
	if err != nil {
		b.Metrics.SandboxBrokerRequest(entryProxy, outcomeDenied)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	limits := b.Limits.or(ConnLimits{DefaultMaxConns, DefaultMaxConnsPerWorkspace, DefaultMaxConnsPerPod})
	release, ok := b.admit(w, entryProxy, &b.proxyConns, limits, pod, sourceIP)
	if !ok {
		return
	}
	defer release()

	rawHost, rawPort, err := net.SplitHostPort(r.Host)
	if err != nil {
		b.Metrics.SandboxBrokerRequest(entryProxy, outcomeDenied)
		http.Error(w, "bex sandbox broker: CONNECT requires host:port", http.StatusBadRequest)
		return
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port <= 0 || port > 65535 {
		b.Metrics.SandboxBrokerRequest(entryProxy, outcomeDenied)
		http.Error(w, "bex sandbox broker: destination port not allowed", http.StatusForbidden)
		return
	}
	lookupReq, lookup, ok := b.lookup(w, r, entryProxy, pod)
	if !ok {
		return
	}
	b.forward(w, r, entryProxy, lookupReq, lookup, rawHost, port, netip.AddrPort{})
}

// serveTransparent serves a sandbox connection to a public address on TCP 443
// that Cilium's Envoy on the sandbox's node took from the datapath, whatever
// the client did with proxy variables (ADR122 D6, w4/m1208). Envoy tunnels it
// here as CONNECT and names the sandbox Pod's address and the original
// destination in headers. An allow-list sandbox's listener reads the SNI
// first, which Cilium's serverNames check needs, and names it as the CONNECT
// host; an allow-all sandbox's reads nothing and names the address
// (serveUnnamed, w8-routine/m987). Its TCP peer is that node's Cilium internal
// address, never the Pod's, so the Pod's address is taken from the header only
// when the peer is the internal address of the node that runs the Pod. Cilium
// carries the sandbox's identity on Envoy's connection, so the gateway's
// ingress policy admits it exactly as it admits the sandbox itself, and a
// sandbox's own policy never admits this port.
func (b *Broker) serveTransparent(w http.ResponseWriter, r *http.Request) {
	if !b.connectRequest(w, r, entryTransparent) {
		return
	}
	deny := func(status int, msg string) {
		b.Metrics.SandboxBrokerRequest(entryTransparent, outcomeDenied)
		http.Error(w, msg, status)
	}
	if b.Interceptors == nil {
		b.Metrics.SandboxBrokerRequest(entryTransparent, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusServiceUnavailable)
		return
	}
	peerIP, err := sshgateway.RemoteIP(r.RemoteAddr)
	if err != nil {
		deny(http.StatusForbidden, "forbidden")
		return
	}
	peer, err := netip.ParseAddr(peerIP)
	if err != nil {
		deny(http.StatusForbidden, "forbidden")
		return
	}
	node, ok, err := b.Interceptors.NodeForAddr(r.Context(), peer)
	if err != nil {
		b.logf("sandbox broker: node internal addresses unavailable: %s", scrubErrorCause(err))
		b.Metrics.SandboxBrokerRequest(entryTransparent, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusServiceUnavailable)
		return
	}
	if !ok {
		deny(http.StatusForbidden, "forbidden")
		return
	}
	sandboxAddr, err := netip.ParseAddrPort(r.Header.Get(headerSandboxAddr))
	if err != nil {
		deny(http.StatusForbidden, "forbidden")
		return
	}
	originalDst, err := netip.ParseAddrPort(r.Header.Get(headerOriginalDst))
	if err != nil || originalDst.Port() != 443 {
		deny(http.StatusForbidden, "bex sandbox broker: destination port not allowed")
		return
	}
	originalDst = netip.AddrPortFrom(originalDst.Addr().Unmap(), originalDst.Port())
	rawHost, rawPort, err := net.SplitHostPort(r.Host)
	if err != nil || rawPort != "443" {
		deny(http.StatusBadRequest, "bex sandbox broker: CONNECT requires host:443")
		return
	}
	sourceIP := sandboxAddr.Addr().Unmap().String()
	pod, err := b.Pods.ResolveSandboxPod(r.Context(), sourceIP)
	if err != nil || pod.NodeName != node {
		deny(http.StatusForbidden, "forbidden")
		return
	}
	lookupReq, lookup, ok := b.lookup(w, r, entryTransparent, pod)
	if !ok {
		return
	}
	// The sandbox's cap is Render's for its networkPolicy. Envoy hashes a
	// sandbox's connections to one replica, so this replica holds all of them.
	limits := b.TransparentLimits.or(ConnLimits{Total: DefaultTransparentMaxConns, PerWorkspace: DefaultTransparentMaxConnsPerWorkspace})
	limits.PerPod = b.TransparentPodCaps.forPolicy(lookup.NetworkPolicy)
	release, ok := b.admit(w, entryTransparent, &b.transparentConns, limits, pod, sourceIP)
	if !ok {
		return
	}
	defer release()

	// A connection that names no usable host is a connection to the address
	// itself, as a literal-IP CONNECT is.
	if rawHost == noSNIHost || NormalizeHost(rawHost) == "" {
		rawHost = originalDst.Addr().String()
	}
	b.forward(w, r, entryTransparent, lookupReq, lookup, rawHost, 443, originalDst)
}

// admit counts a verified sandbox's connection against its entry's limits and
// returns its release, or answers the CONNECT itself when one has no room.
func (b *Broker) admit(w http.ResponseWriter, entry string, conns *connCounter, limits ConnLimits, pod SandboxPod, podIP string) (release func(), ok bool) {
	releaseConn, full := conns.acquire(limits, pod.Workspace, podIP)
	if releaseConn != nil {
		releaseMemory := b.memory.account(pod.Workspace, pod.UID).hold()
		return func() {
			releaseMemory()
			releaseConn()
		}, true
	}
	scope := "sandbox_broker_"
	if entry == entryTransparent {
		scope = "sandbox_broker_transparent_"
	}
	b.Metrics.LimitRejected(scope + full)
	b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
	http.Error(w, "too many concurrent broker connections", http.StatusTooManyRequests)
	return nil, false
}

// connectRequest answers what every entry answers alike: the health check, an
// unwired broker, and anything but CONNECT. It reports whether the request is
// a CONNECT to serve.
func (b *Broker) connectRequest(w http.ResponseWriter, r *http.Request, entry string) bool {
	if r.Method == http.MethodGet && !r.URL.IsAbs() && r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		return false
	}
	if !b.Enabled() {
		b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusServiceUnavailable)
		return false
	}
	// HTTPS CONNECT only: plain HTTP requests are never injected or relayed.
	if r.Method != http.MethodConnect {
		b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
		http.Error(w, "bex sandbox broker: HTTPS CONNECT required", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

// lookup fetches a verified sandbox Pod's networkPolicy and its group's
// credentials from bex-api, answering the CONNECT itself when it cannot.
func (b *Broker) lookup(w http.ResponseWriter, r *http.Request, entry string, pod SandboxPod) (sandbox.BrokerLookupRequest, sandbox.BrokerLookupResponse, bool) {
	req := sandbox.BrokerLookupRequest{
		WorkspaceID:    pod.Workspace,
		SandboxID:      pod.SandboxID,
		SandboxGroupID: pod.GroupID,
		PodName:        pod.Name,
		PodUID:         pod.UID,
	}
	resp, err := b.API.Lookup(r.Context(), req)
	if err != nil {
		if errors.Is(err, sandbox.ErrBrokerForbidden) {
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
			http.Error(w, "forbidden", http.StatusForbidden)
			return req, resp, false
		}
		b.logf("sandbox broker: lookup unavailable (sandbox=%s): %s", pod.SandboxID, scrubErrorCause(err))
		b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusServiceUnavailable)
		return req, resp, false
	}
	return req, resp, true
}

// forward serves a CONNECT from a verified sandbox Pod to rawHost:port with
// the sandbox's networkPolicy, the SSRF floor and the group's credentials. A
// proxy client's host is resolved here, once; a transparent connection is
// dialed at originalDst, the address the sandbox chose, after the same floor,
// and rawHost (its SNI) is the host the policy and the credentials match.
func (b *Broker) forward(w http.ResponseWriter, r *http.Request, entry string, lookupReq sandbox.BrokerLookupRequest, lookup sandbox.BrokerLookupResponse, rawHost string, port int, originalDst netip.AddrPort) {
	// Enforce sandbox networkPolicy BEFORE DNS resolution or dialing.
	normHost := NormalizeHost(rawHost)
	_, literalErr := netip.ParseAddr(strings.Trim(normHost, "[]"))
	isLiteral := literalErr == nil
	if !b.policyAllowsConnect(lookup.NetworkPolicy, normHost, port, isLiteral) {
		b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
		http.Error(w, "bex sandbox broker: destination denied by sandbox networkPolicy", http.StatusForbidden)
		return
	}

	// Resolve-once SSRF enforcement BEFORE dialing, with the nodes' addresses
	// in the floor.
	nodes, err := b.Nodes.NodePrefixes(r.Context())
	if err != nil {
		b.logf("sandbox broker: node addresses unavailable (sandbox=%s): %s", lookupReq.SandboxID, scrubErrorCause(err))
		b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusServiceUnavailable)
		return
	}
	guard := SSRFGuard{Resolver: b.Resolver, DenyPrefixes: append(slices.Clip(b.DenyPrefixes), nodes...)}
	var (
		checkedAddrs  []netip.AddrPort
		canonicalHost string
		literalIP     bool
	)
	if originalDst.IsValid() {
		checkedAddrs, _, _, err = guard.ResolveAndCheck(r.Context(), originalDst.Addr().String(), int(originalDst.Port()))
		literalIP = isLiteral
		if !literalIP {
			canonicalHost = normHost
		}
	} else {
		checkedAddrs, canonicalHost, literalIP, err = guard.ResolveAndCheck(r.Context(), rawHost, port)
	}
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidTarget):
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
			http.Error(w, "bex sandbox broker: invalid destination", http.StatusBadRequest)
		case errors.Is(err, ErrSSRFBlocked):
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
			http.Error(w, "bex sandbox broker: destination blocked by security policy", http.StatusForbidden)
		default:
			b.Metrics.SandboxBrokerRequest(entry, outcomeError)
			http.Error(w, "bex sandbox broker: could not resolve destination", http.StatusBadGateway)
		}
		return
	}

	// Selective MITM: ONLY on HTTPS port 443 for a validated public DNS host
	// that currently has an enabled group credential. Everything else passes
	// through raw TCP/TLS untouched.
	if port == 443 && !literalIP && HasCredentialForHost(lookup.Credentials, canonicalHost) {
		b.serveMITM(w, r, entry, lookupReq, canonicalHost, checkedAddrs)
		return
	}
	// A transparent connection to an address: Envoy read no host for it.
	if originalDst.IsValid() && literalIP {
		b.serveUnnamed(w, r, entry, lookupReq, lookup.Credentials, checkedAddrs)
		return
	}
	// A transparent connection's host is its TLS server name. A proxy
	// client's is what its CONNECT says, so an allow-list reads the name too.
	var serverNames *sandbox.NetworkPolicy
	if !originalDst.IsValid() && lookup.NetworkPolicy.Default != sandbox.NetworkPolicyAllowAll {
		serverNames = &lookup.NetworkPolicy
	}
	b.servePassthrough(w, r, entry, relayOwner(lookupReq), checkedAddrs, serverNames)
}

// policyAllowsConnect is the sandbox's networkPolicy for a CONNECT, its port
// included. allow-all admits any host and port, as Render's "any destination
// using any protocol" and direct egress do; allow-list admits only a listed
// domain on 443, as direct egress does under it (w32/m283).
func (b *Broker) policyAllowsConnect(policy sandbox.NetworkPolicy, host string, port int, isLiteralIP bool) bool {
	switch policy.Default {
	case sandbox.NetworkPolicyAllowAll:
		return true
	case sandbox.NetworkPolicyAllowList:
		if port != 443 || isLiteralIP {
			return false
		}
		return AllowsDestination(policy, host)
	default:
		return false
	}
}

// relayOwner is the sandbox a verified lookup was made for.
func relayOwner(req sandbox.BrokerLookupRequest) sshgateway.RelayOwner {
	return sshgateway.RelayOwner{Workspace: req.WorkspaceID, Sandbox: req.PodUID}
}

// establish takes a CONNECT's connection over from net/http, to be relayed for
// owner, and tells the client that its tunnel is open. The reader is the
// client's side of the tunnel. The caller closes the connection.
func (b *Broker) establish(w http.ResponseWriter, entry string, owner sshgateway.RelayOwner) (client *sshgateway.RelayConn, fromClient io.Reader, ok bool) {
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		http.Error(w, "bex sandbox broker unavailable", http.StatusInternalServerError)
		return nil, nil, false
	}
	client = sshgateway.Relay(conn, owner)
	_ = client.SetDeadline(time.Time{})
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		_ = client.Close()
		return nil, nil, false
	}
	return client, sshgateway.HijackedReader(client, buffered.Reader), true
}

// servePassthrough relays the connection to addr as the bytes it is. With
// serverNames, nothing reaches addr until the client has sent a TLS
// ClientHello whose server name that policy allows, and a client that sends
// anything else is hung up on: what Cilium's serverNames asks of an allow-list
// sandbox's direct connection (sessionegress.RenderSandboxPolicy). Like it,
// this takes any listed name, not only the CONNECT's, and sees nothing inside
// the TLS session, a request's Host included.
func (b *Broker) servePassthrough(w http.ResponseWriter, r *http.Request, entry string, owner sshgateway.RelayOwner, addrs []netip.AddrPort, serverNames *sandbox.NetworkPolicy) {
	upstream, err := b.dialAny(r.Context(), owner, addrs)
	if err != nil {
		b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		http.Error(w, "bex sandbox broker: upstream connection failed", http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	client, clientStream, ok := b.establish(w, entry, owner)
	if !ok {
		return
	}
	defer client.Close()
	if serverNames != nil {
		var host string
		host, clientStream = readClientHello(client, clientStream, allowListHelloTimeout)
		if !AllowsDestination(*serverNames, host) {
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
			return
		}
	}
	b.Metrics.SandboxBrokerRequest(entry, outcomePassthrough)
	// No lifetime of its own, as over direct egress (w8-routine/444): when
	// the sandbox ends, its side stops reading and the tunnel goes idle.
	sshgateway.Splice(client, clientStream, upstream, upstream, b.idleTimeout())
}

func (b *Broker) serveMITM(w http.ResponseWriter, r *http.Request, entry string, lookupReq sandbox.BrokerLookupRequest, connectHost string, checkedAddrs []netip.AddrPort) {
	client, clientStream, ok := b.establish(w, entry, relayOwner(lookupReq))
	if !ok {
		return
	}
	defer client.Close()
	b.terminate(r.Context(), client, clientStream, entry, lookupReq, connectHost, checkedAddrs)
}

// terminate ends a sandbox's TLS to connectHost with the Broker CA's leaf
// and forwards its requests to checkedAddrs, injecting the winning credential.
// clientReader is the sandbox's side of the established tunnel, client the
// connection it reads.
func (b *Broker) terminate(ctx context.Context, client *sshgateway.RelayConn, clientReader io.Reader, entry string, lookupReq sandbox.BrokerLookupRequest, connectHost string, checkedAddrs []netip.AddrPort) {
	account := b.memory.account(lookupReq.WorkspaceID, lookupReq.PodUID)
	var (
		sniMismatch  bool
		share        h2Share
		releaseShare func()
	)
	defer func() {
		if releaseShare != nil {
			releaseShare()
		}
	}()
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			if hello.ServerName != "" && NormalizeHost(hello.ServerName) != connectHost {
				sniMismatch = true
				return nil, errors.New("sni host mismatch")
			}
			leaf, certErr := b.CA.CertForHost(connectHost)
			if certErr != nil {
				return nil, certErr
			}
			protos := mitmNextProtos
			if slices.Contains(hello.SupportedProtos, "h2") {
				var room bool
				if share, releaseShare, room = account.takeH2(); !room {
					// The client still has HTTP/1.1, one request at a time.
					b.Metrics.LimitRejected("sandbox_broker_memory_h2")
					protos = mitmNextProtos[1:]
				}
			}
			return &tls.Config{
				MinVersion:   tls.VersionTLS12,
				NextProtos:   protos,
				Certificates: []tls.Certificate{*leaf},
			}, nil
		},
	}

	baseConn := &bufferedConn{Conn: client, r: clientReader}
	tlsConn := tls.Server(baseConn, tlsCfg)
	defer tlsConn.Close()

	_ = tlsConn.SetDeadline(time.Now().Add(defaultTLSHandshakeTimeout))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		if sniMismatch {
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
		} else {
			b.Metrics.SandboxBrokerRequest(entry, outcomeError)
		}
		return
	}
	_ = tlsConn.SetDeadline(time.Time{})

	m := &mitmConn{b: b, entry: entry, lookupReq: lookupReq, connectHost: connectHost, account: account}
	if tlsConn.ConnectionState().NegotiatedProtocol == "h2" {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		m.transport = b.upstreamH2Transport(ctx, connectHost, checkedAddrs, share, account)
		defer m.transport.CloseIdleConnections()
		m.serveH2(ctx, tlsConn, share)
		return
	}
	if releaseShare != nil {
		releaseShare()
	}
	respHeader, releaseH1 := account.takeH1()
	releaseShare = releaseH1
	m.transport = b.upstreamTransport(account.owner(), connectHost, checkedAddrs, respHeader)
	defer m.transport.CloseIdleConnections()

	headers := &headerReader{r: tlsConn, account: account}
	defer headers.release()
	br := bufio.NewReader(headers)
	idle := b.idleTimeout()
	for {
		_ = tlsConn.SetReadDeadline(time.Now().Add(idle))
		headers.begin()
		inReq, err := http.ReadRequest(br)
		headers.end()
		if errors.Is(err, errHeaderTooLarge) {
			b.Metrics.LimitRejected("sandbox_broker_memory_headers")
			b.Metrics.SandboxBrokerRequest(entry, outcomeDenied)
			headers.release()
			writeSimpleError(tlsConn, http.StatusRequestHeaderFieldsTooLarge, "bex sandbox broker: request headers too large")
			// Closing with bytes unread resets the connection, and the answer
			// with it.
			_ = tlsConn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			_, _ = io.Copy(io.Discard, tlsConn)
			return
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				b.Metrics.SandboxBrokerRequest(entry, outcomeError)
				writeSimpleError(tlsConn, http.StatusBadRequest, "bex sandbox broker: malformed HTTP request")
			}
			return
		}
		_ = tlsConn.SetReadDeadline(time.Time{})

		if !m.serveH1(ctx, tlsConn, br, inReq) {
			return
		}
	}
}

// serveUnnamed serves a transparent connection Envoy read no host for: every
// TCP 443 connection of an allow-all sandbox, whose listener opens the tunnel
// before the client sends anything, so a client that waits before it speaks
// and a protocol whose server speaks first pass as over direct egress
// (w8-routine/m987, ADR122 D6 item 8). With no credential in the group it
// passes through. Otherwise the first bytes decide. A ClientHello naming a
// host with a credential is terminated as serveMITM terminates one, however
// long the client waited to send it; a server that speaks first, a client
// that sends anything else and a ClientHello for another host pass through
// with every byte read so far. The destination is dialed once the client has
// been silent for serverFirstGrace, so a server's greeting arrives then.
func (b *Broker) serveUnnamed(w http.ResponseWriter, r *http.Request, entry string, lookupReq sandbox.BrokerLookupRequest, creds []sandbox.BrokerCredential, addrs []netip.AddrPort) {
	if len(creds) == 0 {
		b.servePassthrough(w, r, entry, relayOwner(lookupReq), addrs, nil)
		return
	}
	client, clientStream, ok := b.establish(w, entry, relayOwner(lookupReq))
	if !ok {
		return
	}
	defer client.Close()
	idle := b.idleTimeout()
	fromClient := readFirst(clientStream)
	var (
		upstream     *sshgateway.RelayConn
		fromUpstream *firstRead
		upstreamDone <-chan struct{}
	)
	defer func() {
		if upstream != nil {
			_ = upstream.Close()
		}
	}()
	dial := func() bool {
		conn, err := b.dialAny(r.Context(), relayOwner(lookupReq), addrs)
		if err != nil {
			b.Metrics.SandboxBrokerRequest(entry, outcomeError)
			return false
		}
		upstream = conn
		fromUpstream = readFirst(upstream)
		upstreamDone = fromUpstream.done
		return true
	}
	grace := time.NewTimer(cmp.Or(b.ServerFirstGrace, serverFirstGrace))
	defer grace.Stop()
	quiet := time.NewTimer(idle)
	defer quiet.Stop()
	clientFirst := false
	for waiting := true; waiting; {
		select {
		case <-fromClient.done:
			clientFirst, waiting = true, false
		case <-grace.C:
			if !dial() {
				return
			}
		case <-upstreamDone:
			// The server spoke (or hung up) first: what the client sends now
			// answers it, and passes through.
			waiting = false
		case <-quiet.C:
			return
		}
	}

	clientStream = fromClient
	if clientFirst && !fromUpstream.spoke() && fromClient.startsTLSHandshake() {
		var host string
		host, clientStream = readClientHello(client, fromClient, defaultTLSHandshakeTimeout)
		if HasCredentialForHost(creds, host) && !fromUpstream.spoke() {
			if upstream != nil {
				_ = upstream.Close()
				upstream = nil
			}
			b.terminate(r.Context(), client, clientStream, entry, lookupReq, host, addrs)
			return
		}
	}
	// The upstream is read only through fromUpstream, which holds its first
	// read: a second reader of the connection would lose what it took.
	if upstream == nil && !dial() {
		return
	}
	b.Metrics.SandboxBrokerRequest(entry, outcomePassthrough)
	sshgateway.Splice(client, clientStream, upstream, fromUpstream, idle)
}

// firstReadSize bounds firstRead's one read: a TLS record's largest.
const firstReadSize = 16<<10 + 5

// firstRead reads r once in the background, so that whichever side of a
// connection speaks first can be waited for, and then reads as r does: Read
// returns that first read's bytes and error before it reads r again.
type firstRead struct {
	r    io.Reader
	done chan struct{}
	// n is the first read's count, head its first byte, buf what Read has
	// not returned of it.
	n    int
	head byte
	buf  []byte
	err  error
}

func readFirst(r io.Reader) *firstRead {
	f := &firstRead{r: r, done: make(chan struct{})}
	go func() {
		defer close(f.done)
		buf := make([]byte, firstReadSize)
		f.n, f.err = r.Read(buf)
		f.buf = buf[:f.n]
		if f.n > 0 {
			f.head = buf[0]
		}
	}()
	return f
}

// spoke reports whether the first read has returned bytes. A nil firstRead,
// a side never dialed, has not.
func (f *firstRead) spoke() bool {
	if f == nil {
		return false
	}
	select {
	case <-f.done:
		return f.n > 0
	default:
		return false
	}
}

// startsTLSHandshake reports whether the first read began a TLS handshake
// record, as every ClientHello does. Call it once done is closed.
func (f *firstRead) startsTLSHandshake() bool {
	const recordTypeHandshake = 22
	return f.n > 0 && f.head == recordTypeHandshake
}

func (f *firstRead) Read(p []byte) (int, error) {
	<-f.done
	if len(f.buf) > 0 {
		n := copy(p, f.buf)
		f.buf = f.buf[n:]
		if len(f.buf) == 0 {
			f.buf = nil // the connection outlives the read buffer
		}
		return n, nil
	}
	if f.err != nil {
		return 0, f.err
	}
	return f.r.Read(p)
}

// errHelloRead ends the handshake clientHelloHost runs once it has the hello.
var errHelloRead = errors.New("sandbox broker: client hello read")

// readClientHello is clientHelloHost waiting at most wait for the ClientHello
// of conn, whose byte stream r is. The reader it returns is that stream from
// its start, the bytes already read included.
func readClientHello(conn net.Conn, r io.Reader, wait time.Duration) (string, io.Reader) {
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	host, read := clientHelloHost(conn, r)
	_ = conn.SetReadDeadline(time.Time{})
	return host, io.MultiReader(bytes.NewReader(read), r)
}

// clientHelloHost reads a TLS ClientHello from r, the byte stream of conn,
// and returns the host its server_name names (NormalizeHost's form; "" with
// none, or when the bytes are no ClientHello) with every byte it read, which
// the path that serves the connection replays. Go's TLS server parses it, and
// nothing is written to conn.
func clientHelloHost(conn net.Conn, r io.Reader) (string, []byte) {
	var (
		read bytes.Buffer
		host string
	)
	hello := tls.Server(&helloConn{Conn: conn, r: io.TeeReader(r, &read)}, &tls.Config{
		GetConfigForClient: func(info *tls.ClientHelloInfo) (*tls.Config, error) {
			host = NormalizeHost(info.ServerName)
			return nil, errHelloRead
		},
	})
	_ = hello.Handshake()
	return host, read.Bytes()
}

// helloConn is conn read through r, discarding what is written to it: the
// alert a TLS server sends when its handshake ends early.
type helloConn struct {
	net.Conn
	r io.Reader
}

func (c *helloConn) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *helloConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *helloConn) Close() error                { return nil }

// mitmNextProtos are the ALPN protocols a terminated connection offers: h2
// first, so gRPC and other h2-only clients complete their handshake.
var mitmNextProtos = []string{"h2", "http/1.1"}

// upstreamTransport forwards one terminated HTTP/1.1 connection's requests to
// the resolve-once checked addresses. It bounds the time to response headers by
// nothing but the request's own life, which lasts until the sandbox ends it
// (w8-routine/m970, w8-routine/445).
func (b *Broker) upstreamTransport(owner sshgateway.RelayOwner, connectHost string, checkedAddrs []netip.AddrPort, respHeader int64) *http.Transport {
	return &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return b.dialAny(ctx, owner, checkedAddrs)
		},
		TLSClientConfig: &tls.Config{
			ServerName: connectHost,
			MinVersion: tls.VersionTLS12,
			RootCAs:    b.UpstreamRootCAs,
		},
		DisableCompression:     true,
		MaxConnsPerHost:        DefaultMaxConnsPerPod,
		MaxResponseHeaderBytes: respHeader,
	}
}

// upstreamH2Transport is upstreamTransport for a terminated HTTP/2 connection:
// h2-capable, falling back to HTTP/1.1 when the upstream does not offer h2.
// Against an HTTP/1.1 upstream each stream dials its own connection, so share
// caps them. share counts one connection's response window; each further
// HTTP/2 connection to the upstream counts its own (windowConn). Its
// connections end with sandboxConn: a transport closes only the idle ones, and
// a stream may still be ending when the sandbox's connection has.
func (b *Broker) upstreamH2Transport(sandboxConn context.Context, connectHost string, checkedAddrs []netip.AddrPort, share h2Share, account memoryAccount) *http.Transport {
	t := b.upstreamTransport(account.owner(), connectHost, checkedAddrs, share.header)
	t.MaxConnsPerHost = share.upstreamConns
	t.ForceAttemptHTTP2 = true
	t.HTTP2 = &http.HTTP2Config{
		MaxReceiveBufferPerConnection: int(share.download),
		MaxReceiveBufferPerStream:     int(share.downloadStream),
	}
	tlsCfg := t.TLSClientConfig
	tlsCfg.NextProtos = mitmNextProtos
	var first atomic.Bool
	t.DialTLSContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		raw, err := b.dialAny(ctx, account.owner(), checkedAddrs)
		if err != nil {
			return nil, err
		}
		conn := newWindowConn(sandboxConn, raw, account, b.idleTimeout())
		tlsConn := tls.Client(conn, tlsCfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, err
		}
		if tlsConn.ConnectionState().NegotiatedProtocol == "h2" && !first.CompareAndSwap(false, true) {
			conn.count(share.download)
		}
		return tlsConn, nil
	}
	return t
}

// mitmConn is one selectively terminated TLS connection to a credentialed
// host and the upstream transport its requests share.
type mitmConn struct {
	b           *Broker
	entry       string
	lookupReq   sandbox.BrokerLookupRequest
	connectHost string
	account     memoryAccount
	transport   *http.Transport
}

// mitmRefusal is the broker's own answer to a request it does not forward.
type mitmRefusal struct {
	status  int
	msg     string
	outcome string
}

// serveH1 processes one HTTP/1.1 request inside a selectively terminated TLS
// connection. Returns true if the connection may be kept alive.
func (m *mitmConn) serveH1(ctx context.Context, tlsConn net.Conn, br *bufio.Reader, inReq *http.Request) bool {
	defer inReq.Body.Close()
	b := m.b

	// The request has no lifetime of its own, as over direct egress: it
	// lives until the sandbox hangs up (w8-routine/445).
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	hangup := &hangupWatch{conn: tlsConn, br: br, cancel: cancel}
	defer hangup.stop()
	if inReq.Body == http.NoBody {
		hangup.start()
	} else {
		inReq.Body = &eofHook{ReadCloser: inReq.Body, onEOF: hangup.start}
	}
	outReq, cred, refusal := m.upstreamRequest(reqCtx, inReq)
	if refusal != nil {
		b.Metrics.SandboxBrokerRequest(m.entry, refusal.outcome)
		writeSimpleError(tlsConn, refusal.status, refusal.msg)
		return false
	}
	injected := cred != nil

	// RoundTrip NEVER follows HTTP redirects; 3xx responses return to the
	// sandbox unfollowed so injected secrets can never leak to a redirected
	// host.
	resp, err := m.transport.RoundTrip(outReq)
	if err != nil {
		m.logRoundTripFailure(err)
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
		writeSimpleError(tlsConn, http.StatusBadGateway, "bex sandbox broker: upstream request failed")
		return false
	}
	defer resp.Body.Close()
	releaseHeaders, ok := m.takeResponseHeaders(resp)
	if !ok {
		writeSimpleError(tlsConn, http.StatusBadGateway, "bex sandbox broker: upstream response headers too large")
		return false
	}
	defer releaseHeaders()
	if injected {
		scrubResponse(resp, *cred)
	}

	if resp.StatusCode == http.StatusSwitchingProtocols {
		// The stream reads the sandbox from here on.
		hangup.stop()
		m.relayUpgrade(tlsConn, br, outReq, resp, injected)
		return false
	}

	sshgateway.RemoveHopHeaders(resp.Header)
	resp.Request = outReq
	closeAfter := inReq.Close || resp.Close || !inReq.ProtoAtLeast(1, 1) || (resp.ContentLength < 0 && len(resp.TransferEncoding) == 0)
	if closeAfter {
		resp.Close = true
		resp.Header.Set("Connection", "close")
	}

	// Each write, not the whole response, is bounded by the idle timeout, so a
	// response streamed for longer than it still reaches the sandbox.
	writeErr := resp.Write(idleWriter{conn: tlsConn, idle: b.idleTimeout()})
	_ = tlsConn.SetWriteDeadline(time.Time{})
	if writeErr != nil {
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
		return false
	}
	b.Metrics.SandboxBrokerRequest(m.entry, injectionOutcome(injected))
	return !closeAfter
}

// upstreamRequest validates inReq, re-checks the live lookup, and returns the
// request to forward with the winning credential (if any) injected, and that
// credential. h1 and h2 requests share it, so both get the same checks,
// matching and injection.
func (m *mitmConn) upstreamRequest(ctx context.Context, inReq *http.Request) (*http.Request, *sandbox.BrokerCredential, *mitmRefusal) {
	b := m.b
	if inReq.Method == http.MethodConnect {
		return nil, nil, &mitmRefusal{http.StatusMethodNotAllowed, "bex sandbox broker: nested CONNECT not allowed", outcomeDenied}
	}
	if inReq.URL.Opaque != "" {
		return nil, nil, &mitmRefusal{http.StatusBadRequest, "bex sandbox broker: opaque request target not allowed", outcomeDenied}
	}
	if len(inReq.TransferEncoding) > 1 || (len(inReq.TransferEncoding) == 1 && !strings.EqualFold(inReq.TransferEncoding[0], "chunked")) {
		return nil, nil, &mitmRefusal{http.StatusBadRequest, "bex sandbox broker: unsupported transfer encoding", outcomeDenied}
	}

	// Enforce Host == negotiated CONNECT/SNI hostname (blocks Host smuggling).
	if !hostMatchesConnect(inReq.Host, m.connectHost) {
		return nil, nil, &mitmRefusal{http.StatusMisdirectedRequest, "bex sandbox broker: Host header does not match TLS target", outcomeDenied}
	}
	if inReq.URL.IsAbs() && !hostMatchesConnect(inReq.URL.Host, m.connectHost) {
		return nil, nil, &mitmRefusal{http.StatusMisdirectedRequest, "bex sandbox broker: request target does not match TLS target", outcomeDenied}
	}

	// Re-check live lookup (served from <=5s in-memory cache) so credential
	// disable/delete/update/restore or sandbox termination cuts off promptly
	// even over a reused keep-alive TLS connection.
	fresh, err := b.API.Lookup(ctx, m.lookupReq)
	if err != nil {
		if errors.Is(err, sandbox.ErrBrokerForbidden) {
			return nil, nil, &mitmRefusal{http.StatusForbidden, "forbidden", outcomeDenied}
		}
		b.logf("sandbox broker: refresh lookup failed (sandbox=%s): %s", m.lookupReq.SandboxID, scrubErrorCause(err))
		return nil, nil, &mitmRefusal{http.StatusServiceUnavailable, "bex sandbox broker unavailable", outcomeError}
	}
	if !b.policyAllowsConnect(fresh.NetworkPolicy, m.connectHost, 443, false) {
		return nil, nil, &mitmRefusal{http.StatusForbidden, "bex sandbox broker: destination denied by sandbox networkPolicy", outcomeDenied}
	}

	outURL := *inReq.URL
	outURL.Scheme = "https"
	outURL.Host = m.connectHost
	outURL.User = nil
	outURL.Fragment = ""

	outReq := inReq.Clone(ctx)
	outReq.URL = &outURL
	outReq.RequestURI = ""
	outReq.Host = m.connectHost
	outReq.Body = inReq.Body
	if inReq.ContentLength == 0 {
		// An h2 request whose HEADERS frame ends the stream has a non-nil empty
		// Body, which net/http's client sends as a body of unknown length: an
		// empty DATA frame over h2, chunked over HTTP/1.1 (w22/091).
		outReq.Body = http.NoBody
	}
	outReq.ContentLength = inReq.ContentLength
	outReq.TransferEncoding = slices.Clone(inReq.TransferEncoding)
	upgrade := sshgateway.UpgradeType(inReq.Header)
	sshgateway.RemoveHopHeaders(outReq.Header)
	if upgrade != "" {
		// A WebSocket handshake keeps its upgrade, the one hop-by-hop
		// exchange the broker relays end to end (relayUpgrade).
		outReq.Header.Set("Connection", "Upgrade")
		outReq.Header.Set("Upgrade", upgrade)
	}
	if inReq.ProtoMajor >= 2 && strings.EqualFold(strings.TrimSpace(inReq.Header.Get("Te")), "trailers") {
		// gRPC's `te: trailers` is the one TE value HTTP/2 allows.
		outReq.Header.Set("Te", "trailers")
	}

	matched := m.matchCredential(fresh.Credentials, outReq)
	if matched == nil {
		return outReq, nil, nil
	}
	if err := Inject(outReq, *matched); err != nil {
		b.logf("sandbox broker: injection failed (sandbox=%s): %s", m.lookupReq.SandboxID, scrubErrorCause(err))
		return nil, nil, &mitmRefusal{http.StatusBadGateway, "bex sandbox broker: credential injection failed", outcomeError}
	}
	return outReq, matched, nil
}

// matchCredential selects the credential to inject into outReq. A path the
// broker cannot match safely (hasAmbiguousRequestPath: a dot segment, a
// backslash or an empty segment) is forwarded as written: only a credential
// with no path filter, which covers every path on the host, can match it, so
// no normalization can pull a path-restricted secret onto a path its pattern
// did not mean (ADR123 F3, w8-routine/m970).
func (m *mitmConn) matchCredential(creds []sandbox.BrokerCredential, outReq *http.Request) *sandbox.BrokerCredential {
	ambiguous := hasAmbiguousRequestPath(outReq.URL)
	candidates := creds
	if ambiguous {
		candidates = slices.DeleteFunc(slices.Clone(creds), func(c sandbox.BrokerCredential) bool { return len(c.Paths) > 0 })
	}
	matched, overlap := matchCredentialPaths(candidates, m.connectHost, outReq.Method, outReq.URL.Path, outReq.URL.EscapedPath())
	if overlap {
		m.b.Metrics.SandboxBrokerOverlap()
	}
	if ambiguous && matched == nil {
		if skipped, _ := matchCredentialPaths(creds, m.connectHost, outReq.Method, outReq.URL.Path, outReq.URL.EscapedPath()); skipped != nil {
			m.b.logf("sandbox broker: ambiguous request path forwarded without credential %s (sandbox=%s)", skipped.ID, m.lookupReq.SandboxID)
		}
	}
	return matched
}

// takeResponseHeaders counts resp's headers against the sandbox's memory, or
// ends the response when there is no room for them.
func (m *mitmConn) takeResponseHeaders(resp *http.Response) (release func(), ok bool) {
	release, ok = m.account.takeHeaders(resp.Header, 0)
	if !ok {
		_ = resp.Body.Close()
		resp.Header = nil
		m.b.Metrics.LimitRejected("sandbox_broker_memory_headers")
		m.b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
	}
	return release, ok
}

func (m *mitmConn) logRoundTripFailure(err error) {
	// Never log err.Error() directly: *url.Error contains outReq.URL, which
	// may carry an injected query-parameter secret.
	m.b.logf("sandbox broker: upstream roundtrip failed (sandbox=%s): %s", m.lookupReq.SandboxID, scrubErrorCause(err))
}

func injectionOutcome(injected bool) string {
	if injected {
		return outcomeInjected
	}
	return outcomePassthrough
}

// relayUpgrade answers an upgrade request the upstream accepted with 101 and
// then copies bytes both ways between the sandbox and the upstream until
// either side closes or the stream is idle in both directions for the idle
// timeout. The stream owns the connection.
func (m *mitmConn) relayUpgrade(tlsConn net.Conn, br *bufio.Reader, outReq *http.Request, resp *http.Response, injected bool) {
	b := m.b
	want := outReq.Header.Get("Upgrade")
	got := resp.Header.Get("Upgrade")
	upstream, ok := resp.Body.(io.ReadWriteCloser)
	if want == "" || !strings.EqualFold(want, got) || !ok {
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
		writeSimpleError(tlsConn, http.StatusBadGateway, "bex sandbox broker: upstream switched to an unrequested protocol")
		return
	}
	defer upstream.Close()

	if _, err := io.WriteString(idleWriter{conn: tlsConn, idle: b.idleTimeout()}, sshgateway.SwitchingProtocolsHead(resp.Header)); err != nil {
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
		return
	}
	_ = tlsConn.SetWriteDeadline(time.Time{})
	b.Metrics.SandboxBrokerRequest(m.entry, injectionOutcome(injected))
	pipeUpgraded(tlsConn, br, upstream, b.idleTimeout())
}

// pipeUpgraded copies bytes both ways between the sandbox connection (read
// through clientReader, which may hold bytes already buffered after the
// handshake) and an upgraded upstream stream. Both close when either
// direction ends or nothing has been read in either direction for idle.
func pipeUpgraded(client net.Conn, clientReader io.Reader, upstream io.ReadWriteCloser, idle time.Duration) {
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = client.Close()
			_ = upstream.Close()
		})
	}
	watch := sshgateway.WatchIdle(idle, closeBoth)
	defer watch.Stop()
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_, _ = io.Copy(upstream, watch.Reader(clientReader))
		closeBoth()
	}()
	_, _ = io.Copy(client, watch.Reader(upstream))
	closeBoth()
	<-sent
}

// serveH2 serves an h2-negotiated terminated connection with net/http's own
// HTTP/2 server. Every stream goes through upstreamRequest like an HTTP/1.1
// request; responses stream back with their trailers (gRPC's grpc-status).
// share bounds what the connection has in flight.
func (m *mitmConn) serveH2(ctx context.Context, tlsConn *tls.Conn, share h2Share) {
	idle := m.b.idleTimeout()
	ln := newOneConnListener(tlsConn)
	srv := &http.Server{
		Handler:        http.HandlerFunc(m.serveH2Stream),
		IdleTimeout:    idle,
		MaxHeaderBytes: int(share.header),
		HTTP2: &http.HTTP2Config{
			WriteByteTimeout:              idle,
			MaxConcurrentStreams:          share.streams,
			MaxReceiveBufferPerConnection: int(share.uploadConn),
			MaxReceiveBufferPerStream:     int(share.uploadStream),
		},
		BaseContext: func(net.Listener) context.Context { return ctx },
		ConnState: func(_ net.Conn, state http.ConnState) {
			if state == http.StateClosed || state == http.StateHijacked {
				ln.finish()
			}
		},
		ErrorLog: log.New(logfWriter(m.b.logf), "sandbox broker: h2: ", 0),
	}
	// Serve returns once Accept reports the connection finished.
	_ = srv.Serve(ln)
}

func (m *mitmConn) serveH2Stream(w http.ResponseWriter, inReq *http.Request) {
	b := m.b
	releaseRequest, ok := m.account.takeHeaders(inReq.Header, len(inReq.RequestURI))
	if !ok {
		b.Metrics.LimitRejected("sandbox_broker_memory_headers")
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeDenied)
		// net/http keeps the request until the client has read the answer.
		clear(inReq.Header)
		inReq.RequestURI, inReq.URL = "", &url.URL{}
		http.Error(w, "bex sandbox broker: request headers too large", http.StatusRequestHeaderFieldsTooLarge)
		return
	}
	defer releaseRequest()
	if inReq.ContentLength != 0 {
		ctx, cancel := context.WithTimeout(inReq.Context(), uploadPatience)
		releaseBuffer, err := m.account.await(ctx, uploadBufferMemory(inReq.ContentLength))
		cancel()
		if err != nil {
			b.Metrics.LimitRejected("sandbox_broker_memory_uploads")
			b.Metrics.SandboxBrokerRequest(m.entry, outcomeDenied)
			http.Error(w, "bex sandbox broker: too many uploads at once", http.StatusServiceUnavailable)
			return
		}
		defer releaseBuffer()
	}
	// A stream lives until the sandbox resets it or its connection ends,
	// which cancels inReq's context (w8-routine/445).
	outReq, cred, refusal := m.upstreamRequest(inReq.Context(), inReq)
	if refusal != nil {
		b.Metrics.SandboxBrokerRequest(m.entry, refusal.outcome)
		http.Error(w, refusal.msg, refusal.status)
		return
	}
	injected := cred != nil
	resp, err := m.transport.RoundTrip(outReq)
	if err != nil {
		m.logRoundTripFailure(err)
		b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
		http.Error(w, "bex sandbox broker: upstream request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	releaseHeaders, ok := m.takeResponseHeaders(resp)
	if !ok {
		http.Error(w, "bex sandbox broker: upstream response headers too large", http.StatusBadGateway)
		return
	}
	defer releaseHeaders()
	if injected {
		scrubResponse(resp, *cred)
	}

	sshgateway.RemoveHopHeaders(resp.Header)
	maps.Copy(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	rc := http.NewResponseController(w)
	if resp.ContentLength != 0 && resp.Body != http.NoBody {
		// The body may be long in coming, or wait for the sandbox to read
		// another. An empty one ends with its headers, which gRPC needs.
		_ = rc.Flush()
	}
	size, releaseCopyBuffer := m.account.takeCopyBuffer()
	defer releaseCopyBuffer()
	buf := make([]byte, size)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
				return
			}
			_ = rc.Flush()
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			// Abort the stream rather than end it cleanly: a cut body must not
			// read as complete (no trailers, no END_STREAM).
			b.Metrics.SandboxBrokerRequest(m.entry, outcomeError)
			panic(http.ErrAbortHandler)
		}
	}
	for k, vv := range resp.Trailer {
		w.Header()[http.TrailerPrefix+k] = vv
	}
	b.Metrics.SandboxBrokerRequest(m.entry, injectionOutcome(injected))
}

// oneConnListener hands one already-terminated connection to http.Server.Serve
// and then blocks Accept until that connection is finished, so Serve returns
// when the connection does.
type oneConnListener struct {
	conn     net.Conn
	accepted atomic.Bool
	done     chan struct{}
	doneOnce sync.Once
}

func newOneConnListener(conn net.Conn) *oneConnListener {
	return &oneConnListener{conn: conn, done: make(chan struct{})}
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	if l.accepted.CompareAndSwap(false, true) {
		return l.conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *oneConnListener) finish()        { l.doneOnce.Do(func() { close(l.done) }) }
func (l *oneConnListener) Close() error   { return nil }
func (l *oneConnListener) Addr() net.Addr { return l.conn.LocalAddr() }

// logfWriter adapts Broker.logf for http.Server.ErrorLog.
type logfWriter func(format string, args ...any)

func (f logfWriter) Write(p []byte) (int, error) {
	f("%s", strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// idleWriter bounds each write to the sandbox by the idle timeout instead of
// the whole response, so a response streamed for longer than idle survives
// while a sandbox that stops reading cannot hold the connection forever.
type idleWriter struct {
	conn net.Conn
	idle time.Duration
}

func (w idleWriter) Write(p []byte) (int, error) {
	_ = w.conn.SetWriteDeadline(time.Now().Add(w.idle))
	return w.conn.Write(p)
}

// hangupWatch ends an HTTP/1.1 request whose sandbox hangs up while it is in
// flight, as net/http's server does for its own requests. Once the request
// body has been read, nothing else reads the sandbox's side until the
// response is written, so without the watch a request whose upstream stays
// silent would outlive its sandbox. start reads ahead one byte: a failed read
// (the sandbox closed its side, or the kernel's keep-alive gave up on a peer
// that vanished) cancels the request, and a byte that arrives (a pipelined
// request) stays buffered in br for the next ReadRequest. stop ends the read
// and must return before anything else reads br.
type hangupWatch struct {
	conn   net.Conn
	br     *bufio.Reader
	cancel context.CancelFunc

	mu      sync.Mutex
	stopped bool
	done    chan struct{}
}

func (w *hangupWatch) start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || w.done != nil {
		return
	}
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		_, err := w.br.Peek(1)
		w.mu.Lock()
		hungUp := err != nil && !w.stopped
		w.mu.Unlock()
		if hungUp {
			w.cancel()
		}
	}()
}

func (w *hangupWatch) stop() {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	w.stopped = true
	done := w.done
	w.mu.Unlock()
	if done == nil {
		return
	}
	// A deadline in the past ends the read; bufio hands its timeout to
	// Peek and keeps nothing of it, and crypto/tls does not keep a timeout.
	_ = w.conn.SetReadDeadline(time.Unix(1, 0))
	<-done
	_ = w.conn.SetReadDeadline(time.Time{})
}

// eofHook calls onEOF once its body has been read to the end.
type eofHook struct {
	io.ReadCloser
	onEOF func()
}

func (h *eofHook) Read(p []byte) (int, error) {
	n, err := h.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		h.onEOF()
	}
	return n, err
}

func hostMatchesConnect(headerHost, connectHost string) bool {
	headerHost = strings.TrimSpace(headerHost)
	if headerHost == "" {
		return false
	}
	h, p, err := net.SplitHostPort(headerHost)
	if err == nil {
		if p != "443" {
			return false
		}
		return NormalizeHost(h) == connectHost
	}
	// Reject malformed host:port (colon without valid host:port split).
	if strings.Contains(headerHost, ":") {
		return false
	}
	return NormalizeHost(headerHost) == connectHost
}

// hasAmbiguousRequestPath reports non-canonical request paths that could cause
// a parser differential between broker path matching and upstream routing:
// dot segments (`.` / `..`), backslashes and empty segments (`//`) (ADR123
// F3). It reads the decoded path, so the percent-encoded forms (`%2e`, `%5c`,
// `%2f`) count too. Such a request is forwarded unchanged, and no
// path-restricted credential matches it (mitmConn.matchCredential).
func hasAmbiguousRequestPath(u *url.URL) bool {
	if u == nil {
		return true
	}
	if strings.Contains(u.Path, "\\") || strings.Contains(u.Path, "//") {
		return true
	}
	for seg := range strings.SplitSeq(u.Path, "/") {
		if isDotSegment(seg) {
			return true
		}
	}
	return false
}

// isDotSegment reports whether a decoded path segment is `.` or `..`, with or
// without a suffix that starts at `?`, `#` or `;`: servers differ on whether
// that suffix is part of the segment's name.
func isDotSegment(seg string) bool {
	if i := strings.IndexAny(seg, "?#;"); i >= 0 {
		seg = seg[:i]
	}
	return seg == "." || seg == ".."
}

func writeSimpleError(conn net.Conn, status int, msg string) {
	body := msg + "\n"
	resp := &http.Response{
		StatusCode:    status,
		Status:        strconv.Itoa(status) + " " + http.StatusText(status),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Connection": {"close"}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Close:         true,
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = resp.Write(conn)
	_ = conn.SetWriteDeadline(time.Time{})
}

// scrubErrorCause extracts a secret-free cause description from err. It strips
// *url.Error.URL so query-parameter credentials can never appear in logs.
func scrubErrorCause(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Op + ": " + scrubErrorCause(ue.Err)
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, sandbox.ErrBrokerUnavailable):
		return "broker_unavailable"
	case errors.Is(err, sandbox.ErrBrokerForbidden):
		return "broker_forbidden"
	case errors.Is(err, ErrSSRFBlocked):
		return "ssrf_blocked"
	case errors.Is(err, ErrDNSLookupFailed):
		return "dns_failed"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "network_timeout"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return "net_" + opErr.Op + "_failed"
	}
	var x509Unknown x509.UnknownAuthorityError
	if errors.As(err, &x509Unknown) {
		return "upstream_tls_unknown_authority"
	}
	var x509Host x509.HostnameError
	if errors.As(err, &x509Host) {
		return "upstream_tls_hostname_mismatch"
	}
	var x509Invalid x509.CertificateInvalidError
	if errors.As(err, &x509Invalid) {
		return "upstream_tls_invalid_cert"
	}
	return "internal_error"
}

// dialAny connects to the first checked address that accepts, in order:
// the preferred address ResolveAndCheck put first, then the rest of the
// checked answer. A refused preferred address does not refuse a destination
// the other checked addresses serve.
func (b *Broker) dialAny(ctx context.Context, owner sshgateway.RelayOwner, addrs []netip.AddrPort) (*sshgateway.RelayConn, error) {
	var errs []error
	for _, addr := range addrs {
		conn, err := b.dial(ctx, owner, addr)
		if err == nil {
			return conn, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

// dial connects to addr for owner.
func (b *Broker) dial(ctx context.Context, owner sshgateway.RelayOwner, addr netip.AddrPort) (*sshgateway.RelayConn, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultDialTimeout)
	defer cancel()
	dial := b.Dial
	if dial == nil {
		dial = new(net.Dialer).DialContext
	}
	conn, err := dial(ctx, "tcp", addr.String())
	if err != nil {
		return nil, err
	}
	return sshgateway.Relay(conn, owner), nil
}

func (b *Broker) idleTimeout() time.Duration {
	if b.IdleTimeout > 0 {
		return b.IdleTimeout
	}
	return defaultIdleTimeout
}

func (b *Broker) logf(format string, args ...any) {
	if b.Logf != nil {
		b.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

type bufferedConn struct {
	net.Conn
	r io.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }
