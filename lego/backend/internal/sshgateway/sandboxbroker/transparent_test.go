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

// The tests in this file pin w4/m1208: the transparent entry serves the TCP
// 443 connections Cilium's Envoy takes from a group sandbox, whatever the
// client does with proxy variables. Envoy's connection comes from the node's
// Cilium internal address and names the Pod and the original destination in
// headers, so the broker honors the headers only from the internal address of
// the node that runs that Pod, takes the SNI as the host, and dials the
// address the sandbox chose.

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/client-go/kubernetes/scheme"
	restfake "k8s.io/client-go/rest/fake"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

const (
	transparentPodIP  = "10.244.1.5"
	transparentNode   = "sandbox-node-a"
	transparentDst    = "93.184.216.34:443"
	transparentOther  = "10.244.1.6"
	transparentPeerIP = "127.0.0.1"
)

// staticInterceptors maps a node's Cilium internal address to the node.
type staticInterceptors map[string]string

func (s staticInterceptors) NodeForAddr(_ context.Context, addr netip.Addr) (string, bool, error) {
	node, ok := s[addr.String()]
	return node, ok, nil
}

type failingInterceptors struct{}

func (failingInterceptors) NodeForAddr(context.Context, netip.Addr) (string, bool, error) {
	return "", false, errors.New("ciliumnodes is forbidden")
}

// transparentHarness is a broker's transparent entry for sandbox sbx-1 on
// sandbox-node-a, reached from 127.0.0.1, which plays that node's Cilium
// proxy unless a test says otherwise. Every dial reaches one loopback TLS
// upstream serving api.example.com (or a raw echo server), and dials records
// the address each dial asked for.
type transparentHarness struct {
	addr      string
	dials     chan string
	clientTLS *tls.Config
	registry  *prometheus.Registry
	upstream  chan http.Header
}

func newTransparentHarness(t *testing.T, policy sandbox.NetworkPolicy, creds []sandbox.BrokerCredential, tweak func(*Broker)) *transparentHarness {
	t.Helper()
	h := &transparentHarness{dials: make(chan string, 256), upstream: make(chan http.Header, 16)}
	ca := newUpstreamCA(t)
	tlsUpstream := ca.startServer(t, 1208, []string{"api.example.com"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.upstream <- r.Header.Clone()
		_, _ = io.WriteString(w, "ok "+r.URL.RequestURI())
	}), false)
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = echo.Close() })
	go func() {
		for {
			c, acceptErr := echo.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	b, clientTLS := testBroker(t, ca, creds, func(ctx context.Context, network, address string) (net.Conn, error) {
		h.dials <- address
		target := echo.Addr().String()
		if len(creds) > 0 {
			target = tlsUpstream.Listener.Addr().String()
		}
		var d net.Dialer
		return d.DialContext(ctx, network, target)
	})
	pod := SandboxPod{Namespace: "tea-1-sandbox", Workspace: "tea-1", Name: "sbx-1-0", UID: "u1", SandboxID: "sbx-1", GroupID: "sbg-1", NodeName: transparentNode}
	other := pod
	other.Name, other.UID, other.SandboxID = "sbx-2-0", "u2", "sbx-2"
	b.Pods = staticPodResolver{transparentPodIP: pod, transparentOther: other, transparentPeerIP: pod}
	b.API = &staticLookupClient{resp: sandbox.BrokerLookupResponse{
		WorkspaceID: "tea-1", SandboxID: "sbx-1", SandboxGroupID: "sbg-1", NetworkPolicy: policy, Credentials: creds,
	}}
	b.Interceptors = staticInterceptors{transparentPeerIP: transparentNode}
	// The resolver answers another address than the one the sandbox chose:
	// the transparent entry must dial the original destination.
	b.Resolver = staticResolver{"api.example.com": {netip.MustParseAddr("93.184.216.99")}}
	b.Nodes = gatewaytest.StaticNodes{netip.MustParsePrefix(nodeExternalIP + "/32")}
	h.registry = prometheus.NewRegistry()
	b.Metrics = sshgateway.NewMetrics(h.registry)
	if tweak != nil {
		tweak(b)
	}
	srv := httptest.NewServer(b.TransparentHandler())
	t.Cleanup(srv.Close)
	h.addr, h.clientTLS = srv.Listener.Addr().String(), clientTLS
	return h
}

// connect sends the CONNECT Envoy sends for a redirected connection: authority
// is "<SNI>:443" ("-:443" with no SNI), and headers maps each header to its
// value, an empty value leaving the header out.
func (h *transparentHarness) connect(t *testing.T, authority string, headers map[string]string) (int, string, net.Conn, *bufio.Reader) {
	t.Helper()
	raw, err := net.DialTimeout("tcp", h.addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	var req strings.Builder
	fmt.Fprintf(&req, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", authority, authority)
	for name, value := range headers {
		if value != "" {
			fmt.Fprintf(&req, "%s: %s\r\n", name, value)
		}
	}
	req.WriteString("\r\n")
	if _, err := io.WriteString(raw, req.String()); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	br := bufio.NewReader(raw)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("CONNECT %s: %v", authority, err)
	}
	var body string
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		body = strings.TrimSpace(string(b))
	}
	_ = raw.SetDeadline(time.Time{})
	return resp.StatusCode, body, raw, br
}

// envoyHeaders are the headers Envoy adds for sandbox transparentPodIP's
// connection to dst.
func envoyHeaders(dst string) map[string]string {
	return map[string]string{headerSandboxAddr: transparentPodIP + ":40312", headerOriginalDst: dst}
}

func (h *transparentHarness) dialed(t *testing.T) string {
	t.Helper()
	select {
	case addr := <-h.dials:
		return addr
	case <-time.After(5 * time.Second):
		t.Fatal("the broker dialed nothing")
		return ""
	}
}

func (h *transparentHarness) noDial(t *testing.T) {
	t.Helper()
	select {
	case addr := <-h.dials:
		t.Fatalf("the broker dialed %s", addr)
	default:
	}
}

// requests is the broker's request count for one entry and outcome, once it
// reaches want or five seconds pass. The broker counts a request after it has
// written the response, so a client holding the response may read the count
// before the broker records it.
func (h *transparentHarness) requests(t *testing.T, entry, outcome string, want float64) float64 {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		n := h.requestCount(t, entry, outcome)
		if n >= want || time.Now().After(deadline) {
			return n
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// requestCount is the broker's request count for one entry and outcome now.
func (h *transparentHarness) requestCount(t *testing.T, entry, outcome string) float64 {
	t.Helper()
	return requestCount(t, h.registry, entry, outcome)
}

// requestCount is the count registry holds of a broker's requests for one
// entry and outcome.
func requestCount(t *testing.T, registry *prometheus.Registry, entry, outcome string) float64 {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() != "bex_ssh_gateway_sandbox_broker_requests_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["entry"] == entry && labels["outcome"] == outcome {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// A client that ignores the proxy gets the credential: the SNI is the host the
// credential matches, the Broker CA's leaf answers its handshake, and the
// request reaches the address the sandbox connected to, not another answer for
// the name.
func TestTransparentInjectsForTheSNIHostAtTheOriginalDestination(t *testing.T) {
	h := newTransparentHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, []sandbox.BrokerCredential{headerCred("c1")}, nil)
	status, body, raw, br := h.connect(t, "api.example.com:443", envoyHeaders(transparentDst))
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d %q, want 200", status, body)
	}
	cfg := h.clientTLS.Clone()
	cfg.ServerName = "api.example.com"
	tc := tls.Client(&bufferedConn{Conn: raw, r: br}, cfg)
	_ = tc.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(tc, "GET /v1/user?x=1 HTTP/1.1\r\nHost: api.example.com\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("request through the tunnel: %v", err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(tc), nil)
	if err != nil {
		t.Fatalf("response through the tunnel: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(got) != "ok /v1/user?x=1" {
		t.Fatalf("response = %d %q", resp.StatusCode, got)
	}
	if token := (<-h.upstream).Get("X-Qa-Token"); token != "Bearer fixture-c1" {
		t.Fatalf("upstream X-Qa-Token = %q, want the credential", token)
	}
	if addr := h.dialed(t); addr != transparentDst {
		t.Fatalf("dialed %s, want the original destination %s", addr, transparentDst)
	}
	if n := h.requests(t, entryTransparent, outcomeInjected, 1); n != 1 {
		t.Fatalf("transparent injected requests = %v, want 1", n)
	}
}

// The headers name a Pod, and only the Cilium proxy of the node that runs it
// may name it: a sandbox Pod that reaches the port itself, another node's
// proxy, and a connection with the headers missing or malformed are refused
// before anything is dialed.
func TestTransparentTrustsTheHeadersOnlyFromThePodsNodeProxy(t *testing.T) {
	allowAll := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}
	cases := []struct {
		name    string
		tweak   func(*Broker)
		headers map[string]string
		status  int
	}{
		{"a sandbox Pod naming another", func(b *Broker) { b.Interceptors = staticInterceptors{} },
			map[string]string{headerSandboxAddr: transparentOther + ":1", headerOriginalDst: transparentDst}, http.StatusForbidden},
		{"another node's proxy", func(b *Broker) { b.Interceptors = staticInterceptors{transparentPeerIP: "sandbox-node-b"} },
			envoyHeaders(transparentDst), http.StatusForbidden},
		{"no sandbox address", nil, map[string]string{headerOriginalDst: transparentDst}, http.StatusForbidden},
		{"a sandbox address that is no Pod's", nil, map[string]string{headerSandboxAddr: "10.244.9.9:1", headerOriginalDst: transparentDst}, http.StatusForbidden},
		{"a malformed sandbox address", nil, map[string]string{headerSandboxAddr: transparentPodIP, headerOriginalDst: transparentDst}, http.StatusForbidden},
		{"no original destination", nil, map[string]string{headerSandboxAddr: transparentPodIP + ":1"}, http.StatusForbidden},
		{"an original destination off 443", nil, envoyHeaders("93.184.216.34:8443"), http.StatusForbidden},
		{"node addresses unknown", func(b *Broker) { b.Interceptors = failingInterceptors{} }, envoyHeaders(transparentDst), http.StatusServiceUnavailable},
		{"no interceptor list", func(b *Broker) { b.Interceptors = nil }, envoyHeaders(transparentDst), http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTransparentHarness(t, allowAll, nil, tc.tweak)
			if status, body, _, _ := h.connect(t, "api.example.com:443", tc.headers); status != tc.status {
				t.Fatalf("CONNECT = %d %q, want %d", status, body, tc.status)
			}
			h.noDial(t)
		})
	}
}

// The proxy entry never reads the headers: a sandbox naming another Pod there
// is bound to its own source address, as before.
func TestProxyEntryIgnoresTheTransparentHeaders(t *testing.T) {
	var asked []string
	b, _ := testBroker(t, newUpstreamCA(t), nil, nil)
	b.Pods = podResolverFunc(func(ip string) (SandboxPod, error) {
		asked = append(asked, ip)
		return SandboxPod{}, ErrPodForbidden
	})
	srv := httptest.NewServer(b.Handler())
	t.Cleanup(srv.Close)
	h := &transparentHarness{addr: srv.Listener.Addr().String()}
	headers := map[string]string{headerSandboxAddr: transparentOther + ":1", headerOriginalDst: transparentDst}
	if status, _, _, _ := h.connect(t, "api.example.com:443", headers); status != http.StatusForbidden || len(asked) != 1 || asked[0] != transparentPeerIP {
		t.Fatalf("proxy CONNECT = %d, resolved %v, want 403 for the source address %s", status, asked, transparentPeerIP)
	}
}

type podResolverFunc func(ip string) (SandboxPod, error)

func (f podResolverFunc) ResolveSandboxPod(_ context.Context, ip string) (SandboxPod, error) {
	return f(ip)
}

// A connection whose ClientHello names no server reaches the broker as
// "-:443". It is a connection to the address itself, as a literal-IP CONNECT
// is: passed through under allow-all, refused under allow-list.
func TestTransparentWithoutSNI(t *testing.T) {
	h := newTransparentHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, nil, nil)
	status, body, raw, br := h.connect(t, "-:443", envoyHeaders(transparentDst))
	if status != http.StatusOK {
		t.Fatalf("allow-all CONNECT -:443 = %d %q, want 200", status, body)
	}
	if addr := h.dialed(t); addr != transparentDst {
		t.Fatalf("dialed %s, want %s", addr, transparentDst)
	}
	if _, err := io.WriteString(raw, "ping"); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(br, got); err != nil || string(got) != "ping" {
		t.Fatalf("tunnel echoed %q, %v", got, err)
	}
	if n := h.requests(t, entryTransparent, outcomePassthrough, 1); n != 1 {
		t.Fatalf("transparent passthrough requests = %v, want 1", n)
	}

	list := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowList, Rules: []sandbox.NetworkPolicyRule{{Domain: "api.example.com"}}}
	h = newTransparentHarness(t, list, nil, nil)
	if status, body, _, _ := h.connect(t, "-:443", envoyHeaders(transparentDst)); status != http.StatusForbidden {
		t.Fatalf("allow-list CONNECT -:443 = %d %q, want 403", status, body)
	}
	h.noDial(t)
}

// Under allow-list the SNI is what the list is matched against, as Cilium's
// serverNames does: a listed name passes at the original destination, and
// another name is refused.
func TestTransparentAllowListMatchesTheSNI(t *testing.T) {
	list := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowList, Rules: []sandbox.NetworkPolicyRule{{Domain: "api.example.com"}}}
	h := newTransparentHarness(t, list, nil, nil)
	if status, body, _, _ := h.connect(t, "api.example.com:443", envoyHeaders(transparentDst)); status != http.StatusOK {
		t.Fatalf("listed CONNECT = %d %q, want 200", status, body)
	}
	if addr := h.dialed(t); addr != transparentDst {
		t.Fatalf("dialed %s, want %s", addr, transparentDst)
	}
	if status, body, _, _ := h.connect(t, "other.example.com:443", envoyHeaders(transparentDst)); status != http.StatusForbidden {
		t.Fatalf("unlisted CONNECT = %d %q, want 403", status, body)
	}
	h.noDial(t)
}

// The SSRF floor holds on the original destination: a private address or a
// node's is refused whatever the SNI says.
func TestTransparentFloorHoldsOnTheOriginalDestination(t *testing.T) {
	h := newTransparentHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, nil, nil)
	for _, dst := range []string{"10.0.0.7:443", nodeExternalIP + ":443", "169.254.169.254:443"} {
		status, body, _, _ := h.connect(t, "api.example.com:443", envoyHeaders(dst))
		if status != http.StatusForbidden || !strings.Contains(body, "blocked by security policy") {
			t.Fatalf("CONNECT to %s = %d %q, want 403 blocked by security policy", dst, status, body)
		}
	}
	h.noDial(t)
}

// A sandbox holds Render's "Max concurrent connections per sandbox"
// (render.com/docs/outbound-connections) on its TCP 443, by its networkPolicy:
// 4,096 under allow-all and 1,024 under allow-list, not the proxy's 32 or the
// 128 a replica it had before (w8-routine/m987). The next is refused.
func TestTransparentHoldsRendersConnectionsPerSandbox(t *testing.T) {
	list := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowList, Rules: []sandbox.NetworkPolicyRule{{Domain: "api.example.com"}}}
	for _, tc := range []struct {
		name      string
		policy    sandbox.NetworkPolicy
		authority string
		want      int
	}{
		{"allow-all", sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, transparentDst, 4096},
		{"allow-list", list, "api.example.com:443", 1024},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each tunnel's upstream is one end of a pipe, so holding thousands
			// costs the test two descriptors each.
			h := newTransparentHarness(t, tc.policy, nil, func(b *Broker) {
				b.Dial = func(context.Context, string, string) (net.Conn, error) {
					upstream, held := net.Pipe()
					t.Cleanup(func() { _ = held.Close() })
					return upstream, nil
				}
			})
			for i := range tc.want {
				if status, body, _, _ := h.connect(t, tc.authority, envoyHeaders(transparentDst)); status != http.StatusOK {
					t.Fatalf("concurrent tunnel %d of %d = %d %q, want 200", i+1, tc.want, status, body)
				}
			}
			if status, body, _, _ := h.connect(t, tc.authority, envoyHeaders(transparentDst)); status != http.StatusTooManyRequests {
				t.Fatalf("tunnel %d = %d %q, want 429", tc.want+1, status, body)
			}
		})
	}
}

// One sandbox at its cap leaves another's untouched, and the replica's own
// cap bounds them all.
func TestTransparentCapsArePerPodWithinTheReplicas(t *testing.T) {
	allowAll := sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}
	h := newTransparentHarness(t, allowAll, nil, func(b *Broker) {
		b.TransparentPodCaps = TransparentPodCaps{AllowAll: 2}
		b.TransparentLimits = sshgateway.NewSessionLimiter(3, 2)
	})
	for range 2 {
		if status, body, _, _ := h.connect(t, "-:443", envoyHeaders(transparentDst)); status != http.StatusOK {
			t.Fatalf("CONNECT within the cap = %d %q", status, body)
		}
	}
	if status, _, _, _ := h.connect(t, "-:443", envoyHeaders(transparentDst)); status != http.StatusTooManyRequests {
		t.Fatalf("third concurrent CONNECT from one Pod = %d, want 429", status)
	}
	other := map[string]string{headerSandboxAddr: transparentOther + ":1", headerOriginalDst: transparentDst}
	if status, body, _, _ := h.connect(t, "-:443", other); status != http.StatusOK {
		t.Fatalf("another Pod's CONNECT = %d %q, want 200", status, body)
	}
	if status, _, _, _ := h.connect(t, "-:443", other); status != http.StatusTooManyRequests {
		t.Fatalf("a CONNECT past the replica's cap = %d, want 429", status)
	}
}

const ciliumNodesJSON = `{"items":[
 {"metadata":{"name":"sandbox-node-a"},"spec":{"addresses":[{"type":"InternalIP","ip":"10.0.0.4"},{"type":"CiliumInternalIP","ip":"10.244.1.90"}]}},
 {"metadata":{"name":"sandbox-node-b"},"spec":{"addresses":[{"type":"CiliumInternalIP","ip":"10.244.2.17"}]}}]}`

// KubeCiliumInternalAddrs places only CiliumInternalIP addresses, caches the
// list for its TTL, and lists again on a miss once a few seconds have passed,
// so a new node's first connections are not refused for the whole TTL.
func TestKubeCiliumInternalAddrs(t *testing.T) {
	var (
		calls int
		path  string
		fail  bool
	)
	client := &restfake.RESTClient{
		NegotiatedSerializer: scheme.Codecs.WithoutConversion(),
		Client: restfake.CreateHTTPClient(func(req *http.Request) (*http.Response, error) {
			calls++
			path = req.URL.Path
			if fail {
				return &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(ciliumNodesJSON))}, nil
		}),
	}
	now := time.Unix(1_800_000_000, 0)
	k := &KubeCiliumInternalAddrs{REST: client, Now: func() time.Time { return now }}
	ctx := context.Background()

	node, ok, err := k.NodeForAddr(ctx, netip.MustParseAddr("10.244.1.90"))
	if err != nil || !ok || node != "sandbox-node-a" || path != ciliumNodesPath {
		t.Fatalf("NodeForAddr(10.244.1.90) = %q %t %v (path %s)", node, ok, err, path)
	}
	if _, ok, _ := k.NodeForAddr(ctx, netip.MustParseAddr("10.0.0.4")); ok {
		t.Fatal("a node's InternalIP is not its Cilium internal address")
	}
	if node, ok, _ := k.NodeForAddr(ctx, netip.MustParseAddr("::ffff:10.244.2.17")); !ok || node != "sandbox-node-b" {
		t.Fatalf("an IPv4-mapped address = %q %t", node, ok)
	}
	if calls != 1 {
		t.Fatalf("listed %d times within the miss gap, want 1", calls)
	}
	now = now.Add(interceptorMissRefresh)
	if _, ok, _ := k.NodeForAddr(ctx, netip.MustParseAddr("10.244.1.90")); !ok || calls != 1 {
		t.Fatalf("a hit within the TTL listed again (%d lists)", calls)
	}
	if _, ok, _ := k.NodeForAddr(ctx, netip.MustParseAddr("10.244.3.1")); ok || calls != 2 {
		t.Fatalf("a miss after the gap = %t with %d lists, want a second list", ok, calls)
	}
	fail = true
	now = now.Add(defaultInterceptorsTTL)
	if _, _, err := k.NodeForAddr(ctx, netip.MustParseAddr("10.244.1.90")); err == nil {
		t.Fatal("a failed list after the TTL answered from the stale map")
	}
}

// Connections that need a fresh CiliumNode list share one: while it is in
// flight none of them lists again, so a failing API server costs each of them
// one list rather than queueing them behind each other's, and a caller that
// goes away stops waiting.
func TestKubeCiliumInternalAddrsSharesOneList(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	client := &restfake.RESTClient{
		NegotiatedSerializer: scheme.Codecs.WithoutConversion(),
		Client: restfake.CreateHTTPClient(func(*http.Request) (*http.Response, error) {
			calls.Add(1)
			<-release
			return &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		}),
	}
	k := &KubeCiliumInternalAddrs{REST: client}
	addr := netip.MustParseAddr("10.244.1.90")
	const callers = 16
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := k.NodeForAddr(context.Background(), addr)
			errs <- err
		}()
	}
	for deadline := time.Now().Add(5 * time.Second); calls.Load() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("no list started")
		}
		time.Sleep(time.Millisecond)
	}

	// While the list hangs, a caller whose connection goes away returns.
	ctx, cancel := context.WithCancel(context.Background())
	gone := make(chan error, 1)
	go func() {
		_, _, err := k.NodeForAddr(ctx, addr)
		gone <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-gone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("a cancelled caller = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled caller kept waiting for the list")
	}

	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err == nil {
			t.Error("a failed list answered without an error")
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d concurrent callers listed %d times, want 1", callers, n)
	}
}
