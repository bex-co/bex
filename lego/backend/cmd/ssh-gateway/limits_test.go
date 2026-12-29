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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/agentattach"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/agentcred"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/modelproxy"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/sandboxbroker"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/webshell"
)

// w22/m623 at the process's wiring: one subject's sandbox exec streams and
// file transfers run past 5 at once on one gateway, while that subject's
// sixth native SSH session or web shell (the session limiter they share) is
// still refused, and sandbox streams leave the session limiter's 100 slots to
// those transports.
func TestSandboxStreamsDoNotSpendSSHSessionSlots(t *testing.T) {
	for _, name := range []string{
		"BEX_SSH_MAX_SESSIONS", "BEX_SSH_MAX_SESSIONS_PER_IDENTITY",
		"BEX_SANDBOX_MAX_STREAMS", "BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY",
		"BEX_SANDBOX_MAX_PLATFORM_STREAMS", "BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY",
		"BEX_SANDBOX_MAX_DETACHED_STREAMS",
	} {
		t.Setenv(name, "")
	}
	sessions, sandbox := gatewayLimits()
	for i := range sshgateway.DefaultSandboxMaxStreams {
		if _, ok := sandbox.Admit(nil, "id-a", false); !ok {
			t.Fatalf("sandbox stream %d of one subject refused within the default pool of %d", i+1, sshgateway.DefaultSandboxMaxStreams)
		}
	}
	if _, ok := sandbox.Admit(nil, "id-b", false); ok {
		t.Fatalf("sandbox stream past the default pool of %d was admitted", sshgateway.DefaultSandboxMaxStreams)
	}
	for i := range 5 {
		if ok, scope := sessions.Acquire("id-a"); !ok {
			t.Fatalf("SSH session %d refused behind %d sandbox streams (%s)", i+1, sshgateway.DefaultSandboxMaxStreams, scope)
		}
	}
	if ok, scope := sessions.Acquire("id-a"); ok || scope != "identity" {
		t.Fatalf("sixth SSH session of one subject: ok=%v scope=%q, want refused by identity", ok, scope)
	}
	for i := range 95 {
		if ok, scope := sessions.Acquire(fmt.Sprintf("id-%d", i)); !ok {
			t.Fatalf("SSH session %d of 100 refused (%s): sandbox streams took the slot", i+6, scope)
		}
	}
	if ok, scope := sessions.Acquire("id-z"); ok || scope != "global" {
		t.Fatalf("SSH session past 100: ok=%v scope=%q, want refused globally", ok, scope)
	}
}

// The bounds are the gateway's knobs: a per-identity bound on sandbox
// streams is opt-in, below the pool it binds first.
func TestSandboxStreamLimitsReadTheirEnvironment(t *testing.T) {
	t.Setenv("BEX_SANDBOX_MAX_STREAMS", "3")
	t.Setenv("BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY", "2")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS", "2")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY", "1")
	t.Setenv("BEX_SANDBOX_MAX_DETACHED_STREAMS", "1")
	_, sandbox := gatewayLimits()
	for range 2 {
		if _, ok := sandbox.Admit(nil, "id-a", false); !ok {
			t.Fatal("a stream within BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY was refused")
		}
	}
	if _, ok := sandbox.Admit(nil, "id-a", false); ok {
		t.Fatal("BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY was not read")
	}
	if _, ok := sandbox.Admit(nil, "id-b", false); !ok {
		t.Fatal("another subject was refused with room in the pool")
	}
	if _, ok := sandbox.Admit(nil, "id-c", false); ok {
		t.Fatal("BEX_SANDBOX_MAX_STREAMS was not read")
	}
	if _, ok := sandbox.Admit(nil, "system:a", true); !ok {
		t.Fatal("the platform pool was refused")
	}
	if _, ok := sandbox.Admit(nil, "system:a", true); ok {
		t.Fatal("BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY was not read")
	}
	if _, ok := sandbox.Admit(nil, "system:b", true); !ok {
		t.Fatal("another platform key was refused with room in its pool")
	}
	if _, ok := sandbox.Admit(nil, "system:c", true); ok {
		t.Fatal("BEX_SANDBOX_MAX_PLATFORM_STREAMS was not read")
	}
	if _, ok := sandbox.Detach(nil); !ok {
		t.Fatal("the detached pool was refused")
	}
	if _, ok := sandbox.Detach(nil); ok {
		t.Fatal("BEX_SANDBOX_MAX_DETACHED_STREAMS was not read")
	}
}

// w22/035: the internal sandbox-exec HTTP listener holds one TCP connection per
// active caller and platform stream, so its pre-parser admission cap must sit
// above both pools with headroom (and follow BEX_SANDBOX_MAX_STREAMS when raised
// further) rather than shedding at the 128 default before SandboxStreamLimits
// can admit or return 429.
func TestSandboxExecListenerCapCoversStreamPools(t *testing.T) {
	for _, name := range []string{
		"BEX_SANDBOX_MAX_STREAMS",
		"BEX_SANDBOX_MAX_PLATFORM_STREAMS",
		"BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS",
	} {
		t.Setenv(name, "")
	}
	global, perSource := auxListenerCaps("sandbox-exec")
	minNeeded := sshgateway.DefaultSandboxMaxStreams + sshgateway.DefaultSandboxMaxPlatformStreams
	if global != 512 || perSource != 512 || global <= minNeeded {
		t.Fatalf("default sandbox-exec caps = (%d, %d), want (512, 512) > %d", global, perSource, minNeeded)
	}

	t.Setenv("BEX_SANDBOX_MAX_STREAMS", "600")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS", "40")
	global, perSource = auxListenerCaps("sandbox-exec")
	if want := 600 + 40 + 64; global != want || perSource != want {
		t.Fatalf("raised sandbox-exec caps = (%d, %d), want (%d, %d)", global, perSource, want, want)
	}

	t.Setenv("BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS", "750")
	global, perSource = auxListenerCaps("sandbox-exec")
	if global != 750 || perSource != 750 {
		t.Fatalf("explicit BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS caps = (%d, %d), want (750, 750)", global, perSource)
	}
}

// w4/m1208: every connection to the broker's transparent entry comes from a
// node's Cilium proxy, one source for all of that node's sandboxes. The
// listener's source cap is therefore its global cap, which sits above the
// broker's own transparent limiter so a sandbox meets the broker's per-Pod
// 429, never a node-wide shed at the proxy's 64 a source.
func TestSandboxBrokerTransparentListenerCaps(t *testing.T) {
	for _, name := range []string{"BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS", "BEX_SANDBOX_BROKER_TRANSPARENT_MAX_PREAUTH_CONNS"} {
		t.Setenv(name, "")
	}
	global, perSource := auxListenerCaps("sandbox credential broker transparent")
	if want := sandboxbroker.DefaultTransparentMaxConns + 64; global != want || perSource != want {
		t.Fatalf("default transparent caps = (%d, %d), want (%d, %d)", global, perSource, want, want)
	}
	if _, proxySource := auxListenerCaps("sandbox credential broker"); perSource <= proxySource {
		t.Fatalf("transparent source cap %d is not above the proxy's %d", perSource, proxySource)
	}
	t.Setenv("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS", "2000")
	if global, perSource = auxListenerCaps("sandbox credential broker transparent"); global != 2064 || perSource != 2064 {
		t.Fatalf("raised transparent caps = (%d, %d), want (2064, 2064)", global, perSource)
	}
}

// A peer that stops taking what it is sent is dropped after the bound, by a
// timeout set on the listener alone, so a sandbox that ended without closing
// its connection does not hold a model exchange open.
func TestModelListenerDropsAPeerThatStopsAcknowledging(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TCP_USER_TIMEOUT is Linux only")
	}
	listener, err := listenPeerTimeout(t.Context(), "127.0.0.1:0", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	peer, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close() // it never reads
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	chunk := make([]byte, 1<<20)
	for err == nil {
		_, err = conn.Write(chunk)
	}
	if !errors.Is(err, syscall.ETIMEDOUT) {
		t.Fatalf("write to a silent peer ended with %v, want the connection timed out", err)
	}
}

// The bound is on the listener the model proxy really uses, and on no other.
func TestOnlyTheModelListenerHasAPeerTimeout(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TCP_USER_TIMEOUT is Linux only")
	}
	for name, want := range map[string]time.Duration{"agent model proxy": modelPeerTimeout, "agent git proxy": 0} {
		listener, err := listenAux(t.Context(), name, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		raw, err := listener.(*net.TCPListener).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		var got int
		if ctlErr := raw.Control(func(fd uintptr) {
			got, err = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout)
		}); ctlErr != nil || err != nil {
			t.Fatal(ctlErr, err)
		}
		if time.Duration(got)*time.Millisecond != want {
			t.Errorf("%s: peer timeout %d ms, want %s", name, got, want)
		}
	}
}

// auxListener is one auxiliary listener, served as main serves it.
type auxListener struct {
	*admissionListener
	name  string
	drain func(context.Context) error
}

func serveNamedAux(t *testing.T, name string, handler http.Handler) auxListener {
	t.Helper()
	sessionCtx, end := context.WithCancel(context.Background())
	inner, err := listenAux(sessionCtx, name, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	global, perSource := auxListenerCaps(name)
	admission := newAdmissionListener(inner, global, perSource, sshgateway.NewMetrics(prometheus.NewRegistry())).(*admissionListener)
	drain := serveAux(name, name, admission, handler, sessionCtx, func() {})
	t.Cleanup(func() {
		end()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = drain(ctx)
	})
	return auxListener{admissionListener: admission, name: name, drain: drain}
}

func (a auxListener) addr() string { return a.Addr().String() }

// held is how many of the listener's places are taken.
func (l *admissionListener) held() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active
}

// waitHeld waits until want places are taken and returns how long that took: a
// connection's end takes a moment to reach the listener.
func (a auxListener) waitHeld(t *testing.T, want int) time.Duration {
	t.Helper()
	start := time.Now()
	for a.held() != want {
		if time.Since(start) > 3*time.Second {
			t.Fatalf("%s: %d places held, want %d", a.name, a.held(), want)
		}
		time.Sleep(time.Millisecond)
	}
	return time.Since(start)
}

// dialFrom connects to addr as the source ip, until the test ends.
func dialFrom(t *testing.T, ip, addr string) net.Conn {
	t.Helper()
	dialer := net.Dialer{Timeout: 2 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}}
	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// answer sends one request on conn and returns the status it is answered with,
// or an error when the listener closed the connection instead.
func answer(conn net.Conn, request string) (int, error) {
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		return 0, err
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0, err
	}
	_, err = io.Copy(io.Discard, response.Body)
	return response.StatusCode, errors.Join(err, response.Body.Close())
}

const healthRequest = "GET /healthz HTTP/1.1\r\nHost: test\r\n\r\n"

func agentModelMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST "+agentsession.ModelProxyPath, (&modelproxy.Broker{}).Handler())
	return mux
}

// edgeRoute is a request that its listener's real handler refuses for want of
// a ticket.
type edgeRoute struct {
	mux          *http.ServeMux
	method, path string
}

// edgeRoutes are the two listeners behind the platform edge.
func edgeRoutes() map[string]edgeRoute {
	shell := http.NewServeMux()
	shell.Handle("GET /shell", (&webshell.Server{TicketSecret: []byte("test"), Metrics: sshgateway.NewMetrics(prometheus.NewRegistry())}).Handler())
	attach := http.NewServeMux()
	attach.Handle("POST /v1/agent-sessions/{id}/stream", (&agentattach.Server{
		Secret:  []byte("test"),
		Store:   struct{ agentattach.Store }{},
		Pods:    struct{ agentattach.PodIPResolver }{},
		Metrics: sshgateway.NewMetrics(prometheus.NewRegistry()),
	}).Handler())
	return map[string]edgeRoute{
		"web shell":    {shell, http.MethodGet, "/shell"},
		"agent attach": {attach, http.MethodPost, "/v1/agent-sessions/ags-test/stream"},
	}
}

// Every listener that sandboxes dial gives one Pod a share of its places, not
// all of them, and a listener with no caps of its own does too. The share
// leaves room for the 20 connections a busy sandbox opens. The broker's
// transparent entry is the exception (TestSandboxBrokerTransparentListenerCaps).
func TestASandboxGetsAShareOfAListenersPlaces(t *testing.T) {
	for _, name := range []string{
		"BEX_AGENT_GIT_MAX_PREAUTH_CONNS", "BEX_AGENT_GIT_MAX_PREAUTH_CONNS_PER_SOURCE",
		"BEX_AGENT_MODEL_MAX_PREAUTH_CONNS", "BEX_AGENT_MODEL_MAX_PREAUTH_CONNS_PER_SOURCE",
		"BEX_AGENT_EGRESS_MAX_PREAUTH_CONNS", "BEX_AGENT_EGRESS_MAX_PREAUTH_CONNS_PER_SOURCE",
		"BEX_SANDBOX_BROKER_MAX_PREAUTH_CONNS", "BEX_SANDBOX_BROKER_MAX_PREAUTH_CONNS_PER_SOURCE",
	} {
		t.Setenv(name, "")
	}
	for _, name := range []string{"agent git proxy", "agent model proxy", "agent egress proxy", "sandbox credential broker", "a listener without caps of its own"} {
		if global, perSource := auxListenerCaps(name); perSource > global/2 || perSource < 32 {
			t.Errorf("%s: one source may take %d of %d places, want 32 or more and at most half", name, perSource, global)
		}
	}
}

// One source that holds its share of the agent Git or model listener leaves
// the next source served.
func TestAgentListenersServeASecondSource(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dialing from 127.0.0.2 needs Linux's loopback range")
	}
	for name, mux := range map[string]*http.ServeMux{
		"agent git proxy":   newCredentialMux(&agentcred.Broker{}),
		"agent model proxy": agentModelMux(),
	} {
		aux := serveNamedAux(t, name, mux)
		global, perSource := auxListenerCaps(name)
		served := 0
		for range global {
			if status, err := answer(dialFrom(t, "127.0.0.2", aux.addr()), healthRequest); err == nil && status == http.StatusOK {
				served++ // and the connection stays open, idle
			}
		}
		if served != perSource {
			t.Errorf("%s: one source got %d connections, want its share of %d", name, served, perSource)
		}
		if status, err := answer(dialFrom(t, "127.0.0.3", aux.addr()), healthRequest); err != nil || status != http.StatusOK {
			t.Errorf("%s: a second source got status %d, %v beside the first; want 200", name, status, err)
		}
	}
}

// brokerPods places sandbox Pods by address: the third number is the
// workspace, the last one the Pod.
type brokerPods struct{}

func (brokerPods) ResolveSandboxPod(_ context.Context, ip string) (sandboxbroker.SandboxPod, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return sandboxbroker.SandboxPod{}, err
	}
	workspace := fmt.Sprintf("tea-%d", addr.As4()[2])
	return sandboxbroker.SandboxPod{
		Namespace: workspace + "-sandbox", Workspace: workspace, Name: ip, UID: ip,
		SandboxID: "sbx-" + ip, GroupID: "sbg-" + workspace, NodeName: "node-a",
	}, nil
}

// brokerAllowAll answers every sandbox an allow-all policy and no credential.
type brokerAllowAll struct{}

func (brokerAllowAll) Lookup(context.Context, sandbox.BrokerLookupRequest) (sandbox.BrokerLookupResponse, error) {
	return sandbox.BrokerLookupResponse{NetworkPolicy: sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}}, nil
}

// brokerNode places every peer on the node the Pods run on.
type brokerNode struct{}

func (brokerNode) NodeForAddr(context.Context, netip.Addr) (string, bool, error) {
	return "node-a", true, nil
}

// testSandboxBroker is a broker whose every tunnel stays open.
func testSandboxBroker(t *testing.T) *sandboxbroker.Broker {
	t.Helper()
	certPath, keyPath := writeBrokerCA(t)
	ca, err := sandboxbroker.LoadCA(certPath, keyPath, sandboxbroker.CAOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return &sandboxbroker.Broker{
		Pods: brokerPods{}, API: brokerAllowAll{}, CA: ca, Nodes: gatewaytest.StaticNodes{},
		Interceptors: brokerNode{}, Metrics: sshgateway.NewMetrics(prometheus.NewRegistry()),
		Dial: func(context.Context, string, string) (net.Conn, error) {
			upstream, held := net.Pipe()
			t.Cleanup(func() { _ = held.Close() })
			return upstream, nil
		},
	}
}

// openTunnel asks for a tunnel on conn and returns the status it is answered
// with, or an error when the listener closed the connection instead.
func openTunnel(conn net.Conn, headers string) (int, error) {
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, "CONNECT 93.184.216.34:443 HTTP/1.1\r\nHost: 93.184.216.34:443\r\n"+headers+"\r\n"); err != nil {
		return 0, err
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
	if err != nil {
		return 0, err
	}
	return response.StatusCode, nil
}

// What bounds a socket reaches the one under an auxiliary listener's
// connection.
func TestAdmittedConnGivesItsSocket(t *testing.T) {
	near, far := net.Pipe()
	defer far.Close()
	var conn net.Conn = &admittedConn{Conn: near, release: func() {}}
	defer conn.Close()
	if under, ok := conn.(interface{ NetConn() net.Conn }); !ok || under.NetConn() != near {
		t.Fatal("an accepted connection does not give the one it wraps")
	}
}

// On the broker's proxy entry, with its own limits, the sandboxes of one
// workspace hold every connection they can, tunnels and idle ones alike, and
// another workspace's sandbox still opens all of its tunnels.
func TestSandboxBrokerProxyServesASecondWorkspace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("dialing from 127.0.1.1 needs Linux's loopback range")
	}
	for _, name := range []string{"BEX_SANDBOX_BROKER_MAX_PREAUTH_CONNS", "BEX_SANDBOX_BROKER_MAX_PREAUTH_CONNS_PER_SOURCE"} {
		t.Setenv(name, "")
	}
	const entry = "sandbox credential broker"
	aux := serveNamedAux(t, entry, testSandboxBroker(t).Handler())
	_, perSource := auxListenerCaps(entry)
	const perPod, perWorkspace = sandboxbroker.DefaultMaxConnsPerPod, sandboxbroker.DefaultMaxConnsPerWorkspace
	pods, tunnels := 2*perWorkspace/perPod, 0
	for pod := range pods {
		ip := fmt.Sprintf("127.0.1.%d", pod+1)
		for range perSource - perPod {
			dialFrom(t, ip, aux.addr())
		}
		for range perPod {
			if status, err := openTunnel(dialFrom(t, ip, aux.addr()), ""); err != nil {
				t.Fatalf("sandbox %d of %d: %v", pod+1, pods, err)
			} else if status == http.StatusOK {
				tunnels++
			}
		}
	}
	if tunnels != perWorkspace {
		t.Errorf("one workspace opened %d tunnels, want its %d", tunnels, perWorkspace)
	}
	for i := range perPod {
		if status, err := openTunnel(dialFrom(t, "127.0.2.1", aux.addr()), ""); err != nil || status != http.StatusOK {
			t.Fatalf("tunnel %d of a second workspace: status %d, %v; want 200", i+1, status, err)
		}
	}
}

// The transparent entry does the same for the connections of a node's proxy,
// one source for every sandbox. A refused connection keeps no place of the
// listener.
func TestSandboxBrokerTransparentServesASecondWorkspace(t *testing.T) {
	const entry, perPod, perWorkspace, total = "sandbox credential broker transparent", 8, 16, 24
	t.Setenv("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_PREAUTH_CONNS", "")
	t.Setenv("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS", fmt.Sprint(total))
	broker := testSandboxBroker(t)
	broker.TransparentLimits = sandboxbroker.ConnLimits{Total: total, PerWorkspace: perWorkspace}
	broker.TransparentPodCaps = sandboxbroker.TransparentPodCaps{AllowAll: perPod}
	aux := serveNamedAux(t, entry, broker.TransparentHandler())
	open := func(pod string) map[int]int {
		t.Helper()
		statuses := map[int]int{}
		for range perPod {
			status, err := openTunnel(dialFrom(t, "127.0.0.1", aux.addr()),
				"X-Bex-Sandbox-Addr: "+pod+":40000\r\nX-Bex-Original-Dst: 93.184.216.34:443\r\n")
			if err != nil {
				t.Fatalf("%s: %v", pod, err)
			}
			statuses[status]++
		}
		return statuses
	}
	for pod, want := range []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests, http.StatusTooManyRequests} {
		if got := open(fmt.Sprintf("10.244.1.%d", pod+1)); got[want] != perPod {
			t.Errorf("sandbox %d of the first workspace: %v, want %d times %d", pod+1, got, perPod, want)
		}
	}
	aux.waitHeld(t, perWorkspace)
	if got := open("10.244.2.1"); got[http.StatusOK] != perPod {
		t.Errorf("a second workspace's sandbox: %v, want %d times 200", got, perPod)
	}
	aux.waitHeld(t, total)
}

// The edge pools the connections a listener leaves open. A request it
// forwarded and the listener answered holds no place afterwards.
func TestEdgeListenersKeepNoPlaceForAnAnsweredRequest(t *testing.T) {
	const requests = 128
	for name, route := range edgeRoutes() {
		aux := serveNamedAux(t, name, route.mux)
		target, err := url.Parse("http://" + aux.addr())
		if err != nil {
			t.Fatal(err)
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		transport := &http.Transport{MaxIdleConnsPerHost: 200} // as Traefik's
		proxy.Transport = transport
		t.Cleanup(transport.CloseIdleConnections)
		edge := httptest.NewServer(proxy)
		t.Cleanup(edge.Close)

		// The bodies end together, so the edge has every request in flight on
		// a connection of its own.
		bodiesEnd := make(chan struct{})
		var started, answered sync.WaitGroup
		started.Add(requests)
		for range requests {
			answered.Go(func() {
				body, end := io.Pipe()
				go func() {
					started.Done()
					<-bodiesEnd
					_ = end.Close()
				}()
				request, err := http.NewRequest(route.method, edge.URL+route.path, body)
				if err != nil {
					t.Error(err)
					return
				}
				response, err := edge.Client().Do(request)
				if err != nil {
					t.Error(err)
					return
				}
				defer response.Body.Close()
				if response.StatusCode != http.StatusUnauthorized {
					t.Errorf("%s: status %d, want 401", name, response.StatusCode)
				}
			})
		}
		started.Wait()
		time.Sleep(200 * time.Millisecond)
		close(bodiesEnd)
		answered.Wait()
		aux.waitHeld(t, 0)
	}
}

// A request is answered without its whole body, and its place is free as soon
// as the edge has the answer: net/http keeps such a connection for another
// half second.
func TestEdgeListenersFreeAPlaceWithTheAnswer(t *testing.T) {
	for name, route := range edgeRoutes() {
		aux := serveNamedAux(t, name, route.mux)
		for body, length := range map[string]int64{"small": 10, "large": 300_000, "of unknown length": -1} {
			var edge http.Transport
			// The best of three: a loaded machine can stall one.
			fastest := time.Hour
			for range 3 {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				t.Cleanup(cancel)
				unfinished, end := io.Pipe()
				context.AfterFunc(ctx, func() { _ = end.CloseWithError(ctx.Err()) }) // RoundTrip waits for its body's reader
				request, err := http.NewRequestWithContext(ctx, route.method, "http://"+aux.addr()+route.path, unfinished)
				if err != nil {
					t.Fatal(err)
				}
				request.ContentLength = length
				response, err := edge.RoundTrip(request)
				if err != nil {
					t.Fatalf("%s, a body %s: no answer before it ended: %v", name, body, err)
				}
				_, _ = io.Copy(io.Discard, response.Body)
				_ = response.Body.Close()
				if response.StatusCode != http.StatusUnauthorized {
					t.Fatalf("%s, a body %s: status %d, want 401", name, body, response.StatusCode)
				}
				fastest = min(fastest, aux.waitHeld(t, 0))
			}
			if fastest > 100*time.Millisecond {
				t.Errorf("%s, a body %s: the place was free %s after the answer, want within 100ms", name, body, fastest)
			}
		}
	}
}

// What the edge's listeners carry outlives the request that opened it: a shell
// and an event stream each hold one place until they end, a whole turn body
// arrives first, and a drain waits for both.
func TestEdgeListenerCarriesAShellAndAStream(t *testing.T) {
	const turnBytes = 256 << 10
	finish := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /shell", func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			kind, message, err := conn.ReadMessage()
			if err != nil || conn.WriteMessage(kind, message) != nil {
				return
			}
		}
	})
	mux.HandleFunc("POST /stream", func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprintf(w, "%d\n", n)
		w.(http.Flusher).Flush()
		<-finish
		_, _ = io.WriteString(w, "last\n")
	})
	aux := serveNamedAux(t, "web shell", mux)
	openShell := func() *websocket.Conn {
		t.Helper()
		shell, response, err := websocket.DefaultDialer.Dial("ws://"+aux.addr()+"/shell", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return shell
	}
	echo := func(shell *websocket.Conn) {
		t.Helper()
		_ = shell.SetReadDeadline(time.Now().Add(2 * time.Second))
		if err := shell.WriteMessage(websocket.TextMessage, []byte("ls")); err != nil {
			t.Fatal(err)
		}
		if _, message, err := shell.ReadMessage(); err != nil || string(message) != "ls" {
			t.Fatalf("shell echo = %q, %v", message, err)
		}
	}

	shell := openShell()
	echo(shell)
	aux.waitHeld(t, 1)
	_ = shell.Close()
	aux.waitHeld(t, 0)

	shell = openShell()
	defer shell.Close()
	response, err := http.Post("http://"+aux.addr()+"/stream", "application/json", strings.NewReader(strings.Repeat("x", turnBytes)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	stream := bufio.NewReader(response.Body)
	if line, err := stream.ReadString('\n'); err != nil || line != fmt.Sprintln(turnBytes) {
		t.Fatalf("first event = %q, %v; want the body's %d bytes", line, err, turnBytes)
	}
	aux.waitHeld(t, 2)

	drained := asyncDrain(aux.drain, context.Background())
	waitDialable(t, aux.addr(), false)
	echo(shell)
	close(finish)
	if rest, err := io.ReadAll(stream); err != nil || string(rest) != "last\n" {
		t.Fatalf("rest of the stream = %q, %v", rest, err)
	}
	select {
	case err := <-drained:
		t.Fatalf("drain returned %v with a shell open", err)
	case <-time.After(50 * time.Millisecond):
	}
	_ = shell.Close()
	select {
	case err := <-drained:
		if err != nil {
			t.Fatalf("drain = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("drain did not return after the shell closed")
	}
}

// net/http half-closes a connection and then closes it. The place goes back
// once, with the half-close, and the client's side stays readable until the
// close.
func TestAnAdmittedConnectionGivesItsPlaceBackOnce(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener := newAdmissionListener(inner, 2, 2, sshgateway.NewMetrics(prometheus.NewRegistry())).(*admissionListener)
	defer listener.Close()
	held := func(want int) {
		t.Helper()
		if got := listener.held(); got != want {
			t.Fatalf("%d places held, want %d", got, want)
		}
	}
	accept := func() (client, server net.Conn) {
		t.Helper()
		client = dialFrom(t, "127.0.0.1", inner.Addr().String())
		server, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		return client, server
	}
	client, server := accept()
	_, other := accept()
	defer other.Close()
	held(2)

	if err := server.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	held(1)
	deadline := time.Now().Add(2 * time.Second)
	_, _ = client.SetReadDeadline(deadline), server.SetReadDeadline(deadline)
	if _, err := client.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("the client read %v after the half-close, want EOF", err)
	}
	if _, err := io.WriteString(client, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Read(make([]byte, 1)); err != nil {
		t.Fatalf("the client's side after the half-close: %v", err)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	held(1)
}

// The listeners whose clients send small headers refuse large ones, so a place
// never holds more than the bound.
func TestListenersBoundARequestsHeaders(t *testing.T) {
	handlers := map[string]http.Handler{
		"agent git proxy":                       newCredentialMux(&agentcred.Broker{}),
		"agent model proxy":                     agentModelMux(),
		"sandbox credential broker":             (&sandboxbroker.Broker{}).Handler(),
		"sandbox credential broker transparent": (&sandboxbroker.Broker{}).TransparentHandler(),
	}
	for name, route := range edgeRoutes() {
		handlers[name] = route.mux
	}
	for name, handler := range handlers {
		aux := serveNamedAux(t, name, handler)
		for size, want := range map[int]int{32 << 10: http.StatusOK, 80 << 10: http.StatusRequestHeaderFieldsTooLarge} {
			request := strings.Replace(healthRequest, "\r\n\r\n", "\r\nX-Large: "+strings.Repeat("a", size)+"\r\n\r\n", 1)
			status, err := answer(dialFrom(t, "127.0.0.1", aux.addr()), request)
			if err != nil || status != want {
				t.Errorf("%s: %d bytes of headers got status %d, %v; want %d", name, size, status, err, want)
			}
		}
	}
}
