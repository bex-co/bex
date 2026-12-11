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

// The tests in this file pin w8-routine/449: a CONNECT's port is part of the
// sandbox's networkPolicy. allow-all passes any port, as Render's "any
// destination using any protocol" and direct egress do; allow-list keeps 443,
// as direct egress does under it. The SSRF floor, the cluster's node addresses
// included, holds on every port.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

const nodeExternalIP = "95.217.0.10"

// portHarness is a broker for sandbox sbx-1 under policy whose every dial
// reaches one loopback echo server. dials records the address each dial asked
// for, which is the destination the broker checked.
type portHarness struct {
	addr  string
	dials chan string
}

func newPortHarness(t *testing.T, policy sandbox.NetworkPolicy, nodes NodeAddrs) *portHarness {
	t.Helper()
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

	h := &portHarness{dials: make(chan string, 64)}
	b, _ := testBroker(t, newUpstreamCA(t), nil, func(ctx context.Context, network, address string) (net.Conn, error) {
		h.dials <- address
		var d net.Dialer
		return d.DialContext(ctx, network, echo.Addr().String())
	})
	b.API = &staticLookupClient{resp: sandbox.BrokerLookupResponse{
		WorkspaceID: "tea-1", SandboxID: "sbx-1", SandboxGroupID: "sbg-1", NetworkPolicy: policy,
	}}
	b.Nodes = nodes
	b.Resolver = staticResolver{
		"api.example.com":         {netip.MustParseAddr("93.184.216.34")},
		"private.example.com":     {netip.MustParseAddr("10.0.0.7")},
		"custom-deny.example.com": {netip.MustParseAddr("203.0.114.5")},
		"node.example.com":        {netip.MustParseAddr(nodeExternalIP)},
	}
	b.DenyPrefixes = []netip.Prefix{netip.MustParsePrefix("203.0.114.0/24")}
	srv := httptest.NewServer(b.Handler())
	t.Cleanup(srv.Close)
	h.addr = srv.Listener.Addr().String()
	return h
}

// connect sends CONNECT target as a sandbox client using HTTPS_PROXY does and
// returns the broker's answer, its body for a refusal, and the tunnel.
func (h *portHarness) connect(t *testing.T, target string) (int, string, io.ReadWriter) {
	t.Helper()
	raw, err := net.DialTimeout("tcp", h.addr, 5*time.Second)
	if err != nil {
		t.Fatalf("dial broker: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(raw, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	br := bufio.NewReader(raw)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("CONNECT %s: %v", target, err)
	}
	var body string
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		body = strings.TrimSpace(string(b))
	}
	return resp.StatusCode, body, &bufferedConn{Conn: raw, r: br}
}

// noDial fails the test if the broker dialed anything.
func (h *portHarness) noDial(t *testing.T, target string) {
	t.Helper()
	select {
	case addr := <-h.dials:
		t.Fatalf("CONNECT %s dialed %s", target, addr)
	default:
	}
}

// Under allow-all, a CONNECT to a port other than 443 relays bytes both ways
// to the checked address on that port. The old broker refused every port but
// 443 before reading the policy: `403 destination port not allowed`.
func TestBrokerAllowAllRelaysAnyPort(t *testing.T) {
	h := newPortHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, staticNodes{})
	for _, port := range []int{8443, 1012, 9243, 22, 80, 1, 65535, 443} {
		target := fmt.Sprintf("api.example.com:%d", port)
		code, body, tunnel := h.connect(t, target)
		if code != http.StatusOK {
			t.Fatalf("CONNECT %s = %d %q, want 200", target, code, body)
		}
		if got, want := <-h.dials, fmt.Sprintf("93.184.216.34:%d", port); got != want {
			t.Fatalf("CONNECT %s dialed %s, want %s", target, got, want)
		}
		msg := fmt.Sprintf("bytes for port %d", port)
		if _, err := io.WriteString(tunnel, msg); err != nil {
			t.Fatalf("write through %s: %v", target, err)
		}
		got := make([]byte, len(msg))
		if _, err := io.ReadFull(tunnel, got); err != nil || string(got) != msg {
			t.Fatalf("relay through %s = %q (%v), want %q", target, got, err, msg)
		}
	}
}

// allow-list keeps port 443 for a listed domain, as direct egress does.
func TestBrokerAllowListKeepsPort443(t *testing.T) {
	h := newPortHarness(t, sandbox.NetworkPolicy{
		Default: sandbox.NetworkPolicyAllowList,
		Rules:   []sandbox.NetworkPolicyRule{{Domain: "api.example.com", Protocol: sandbox.NetworkPolicyProtocolHTTPS}},
	}, staticNodes{})
	for _, target := range []string{"api.example.com:8443", "api.example.com:80", "api.example.com:1012"} {
		code, body, _ := h.connect(t, target)
		if code != http.StatusForbidden || !strings.Contains(body, "networkPolicy") {
			t.Fatalf("allow-list CONNECT %s = %d %q, want 403 from the networkPolicy", target, code, body)
		}
		h.noDial(t, target)
	}
	if code, body, _ := h.connect(t, "api.example.com:443"); code != http.StatusOK {
		t.Fatalf("allow-list CONNECT to a listed domain on 443 = %d %q, want 200", code, body)
	}
}

// deny-all refuses every port.
func TestBrokerDenyAllRefusesEveryPort(t *testing.T) {
	h := newPortHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyDenyAll}, staticNodes{})
	for _, target := range []string{"api.example.com:443", "api.example.com:8443"} {
		if code, body, _ := h.connect(t, target); code != http.StatusForbidden {
			t.Fatalf("deny-all CONNECT %s = %d %q, want 403", target, code, body)
		}
		h.noDial(t, target)
	}
}

// The SSRF floor holds on every port under allow-all: private and metadata
// addresses, a deployment's denied prefix, cluster names, and every address of
// the cluster's nodes, by name or literal, which direct egress refuses as
// Cilium's host and remote-node entities.
func TestBrokerFloorHoldsOnEveryPort(t *testing.T) {
	nodes := staticNodes{netip.MustParsePrefix(nodeExternalIP + "/32"), netip.MustParsePrefix("10.0.1.5/32")}
	h := newPortHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, nodes)
	for _, target := range []string{
		"private.example.com:8443",
		"10.0.0.7:22",
		"169.254.169.254:80",
		"127.0.0.1:8086",
		"custom-deny.example.com:9243",
		"bex-api.bex-system.svc.cluster.local:8091",
		"node.example.com:9091",
		nodeExternalIP + ":10250",
		nodeExternalIP + ":443",
		"[::ffff:" + nodeExternalIP + "]:9091",
	} {
		code, body, _ := h.connect(t, target)
		if code != http.StatusForbidden || !strings.Contains(body, "security policy") {
			t.Fatalf("CONNECT %s = %d %q, want 403 from the SSRF floor", target, code, body)
		}
		h.noDial(t, target)
	}
}

type failingNodes struct{}

func (failingNodes) NodePrefixes(context.Context) ([]netip.Prefix, error) {
	return nil, errors.New("nodes is forbidden")
}

// Without the nodes' addresses the broker cannot tell a node from a public
// host, so it refuses instead of dialing.
func TestBrokerRefusesWhenNodeAddressesAreUnknown(t *testing.T) {
	h := newPortHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, failingNodes{})
	for _, target := range []string{"api.example.com:443", "api.example.com:8443"} {
		if code, body, _ := h.connect(t, target); code != http.StatusServiceUnavailable {
			t.Fatalf("CONNECT %s without node addresses = %d %q, want 503", target, code, body)
		}
		h.noDial(t, target)
	}
}

func testNode(name string, addrs ...corev1.NodeAddress) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Addresses: addrs}}
}

// KubeNodeAddrs lists every node's IP addresses, internal and external, reuses
// one list for its TTL, and returns an error rather than a stale list.
func TestKubeNodeAddrs(t *testing.T) {
	ctx := context.Background()
	client := fake.NewSimpleClientset(
		testNode("n1",
			corev1.NodeAddress{Type: corev1.NodeInternalIP, Address: "10.0.1.5"},
			corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: nodeExternalIP},
			corev1.NodeAddress{Type: corev1.NodeHostName, Address: "n1"},
		),
		testNode("n2", corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "2a01:4f8:c0c:1::1"}),
	)
	now := time.Unix(1_800_000_000, 0)
	k := &KubeNodeAddrs{Client: client, Now: func() time.Time { return now }}
	lists := func() int {
		n := 0
		for _, a := range client.Actions() {
			if a.GetVerb() == "list" && a.GetResource().Resource == "nodes" {
				n++
			}
		}
		return n
	}
	addrs := func() string {
		t.Helper()
		got, err := k.NodePrefixes(ctx)
		if err != nil {
			t.Fatalf("NodePrefixes: %v", err)
		}
		s := make([]string, len(got))
		for i, p := range got {
			s[i] = p.String()
		}
		slices.Sort(s)
		return strings.Join(s, ",")
	}

	want := "10.0.1.5/32,2a01:4f8:c0c:1::1/128," + nodeExternalIP + "/32"
	if got := addrs(); got != want {
		t.Fatalf("NodePrefixes = %s, want %s", got, want)
	}

	// A node that joins within the TTL is listed at the next refresh.
	if _, err := client.CoreV1().Nodes().Create(ctx, testNode("n3", corev1.NodeAddress{Type: corev1.NodeExternalIP, Address: "95.217.0.11"}), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(29 * time.Second)
	if got := addrs(); got != want || lists() != 1 {
		t.Fatalf("within the TTL: NodePrefixes = %s after %d lists, want %s after 1", got, lists(), want)
	}
	now = now.Add(2 * time.Second)
	if got := addrs(); got != want+",95.217.0.11/32" || lists() != 2 {
		t.Fatalf("past the TTL: NodePrefixes = %s after %d lists, want n3 added after 2", got, lists())
	}

	// A failed refresh is an error, never the stale list.
	client.PrependReactor("list", "nodes", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("nodes is forbidden")
	})
	now = now.Add(time.Minute)
	if got, err := k.NodePrefixes(ctx); err == nil {
		t.Fatalf("failed refresh = %v, want an error", got)
	}
}
