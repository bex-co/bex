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

package store

import (
	"encoding/json"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// datastore_reachability_test.go guards leg 2 of the w7/m77 defect (ADR043 D8):
// a tenant namespace is default-deny, and its only in-cluster allow is
// same-namespace, so an App could not reach a managed Postgres/Key Value that
// lived anywhere else — every datastore ClusterIP is RFC1918, which
// allow-internet-egress explicitly excepts.
//
// Unlike legs 1 and 3 (internal/apps/datastore_namespace_test.go) this leg has
// no independent failing unit test: it is a consequence of placement, not a
// separate code path. What it needs instead is a guard that co-location stays
// SUFFICIENT — because the fix rests entirely on that. If a future change
// narrowed allow-same-namespace (say, to an app-label selector), links would
// break again with the same invisible timeout, and only this test would notice.

// egressAllowed evaluates the generated policy set the way Kubernetes does for
// the dimensions these policies actually use: a destination is permitted if ANY
// policy's egress rule matches it (NetworkPolicies are additive), where a rule
// matches on same-namespace pod peers, namespace-name peers, or an ipBlock with
// exceptions. Ports are checked only when a rule constrains them.
//
// It deliberately models the generated output rather than restating the
// intended behavior — a test that asserted "allow-same-namespace exists" would
// pass even if that policy stopped granting egress.
func egressAllowed(policies []*networkingv1.NetworkPolicy, dest destination) bool {
	for _, p := range policies {
		if !hasEgressType(p) {
			continue
		}
		for _, rule := range p.Spec.Egress {
			if !portMatches(rule, dest.port) {
				continue
			}
			for _, peer := range rule.To {
				if peerMatches(peer, dest) {
					return true
				}
			}
		}
	}
	return false
}

// destination describes where a tenant pod is trying to reach: the namespace
// the workload sits in, its ClusterIP, and the port.
type destination struct {
	namespace string
	ip        string
	port      int32
	// sameNamespaceAsSource is true when the destination pod shares the
	// source pod's namespace — what a bare PodSelector peer means.
	sameNamespaceAsSource bool
}

func hasEgressType(p *networkingv1.NetworkPolicy) bool {
	for _, t := range p.Spec.PolicyTypes {
		if t == networkingv1.PolicyTypeEgress {
			return true
		}
	}
	return false
}

func portMatches(rule networkingv1.NetworkPolicyEgressRule, port int32) bool {
	if len(rule.Ports) == 0 {
		return true // unconstrained
	}
	for _, p := range rule.Ports {
		if p.Port != nil && p.Port.IntVal == port {
			return true
		}
	}
	return false
}

func peerMatches(peer networkingv1.NetworkPolicyPeer, dest destination) bool {
	switch {
	case peer.IPBlock != nil:
		return ipBlockMatches(peer.IPBlock, dest.ip)
	case peer.NamespaceSelector != nil:
		// The generated policies select namespaces only by their name label.
		return peer.NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"] == dest.namespace
	case peer.PodSelector != nil:
		// A bare PodSelector peer means "pods in this policy's own namespace".
		return dest.sameNamespaceAsSource
	}
	return false
}

func ipBlockMatches(block *networkingv1.IPBlock, ip string) bool {
	addr := net.ParseIP(ip)
	if addr == nil {
		return false
	}
	_, cidr, err := net.ParseCIDR(block.CIDR)
	if err != nil || !cidr.Contains(addr) {
		return false
	}
	for _, ex := range block.Except {
		if _, exCIDR, err := net.ParseCIDR(ex); err == nil && exCIDR.Contains(addr) {
			return false
		}
	}
	return true
}

// TestHostingAllowSetMakesCoLocatedDatastoresReachable is the load-bearing
// assertion behind ADR043 D8: co-locating a datastore with its App is what
// makes the link work, so the allow set must actually permit that traffic.
func TestHostingAllowSetMakesCoLocatedDatastoresReachable(t *testing.T) {
	const ws = "tea-reach"
	policies := allowNetworkPolicies(WorkspaceNamespace(ws), RegimeHosting, nil)

	for _, tc := range []struct {
		what string
		port int32
	}{
		{"Postgres", 5432},
		{"Valkey", 6379},
		{"Valkey TLS", 6380},
		{"pgbouncer pooler", 6432},
	} {
		dest := destination{
			namespace:             WorkspaceNamespace(ws),
			ip:                    "10.43.0.17", // a cluster ClusterIP: RFC1918
			port:                  tc.port,
			sameNamespaceAsSource: true,
		}
		if !egressAllowed(policies, dest) {
			t.Errorf("a co-located %s (:%d) is NOT reachable from its own workspace's App pods — ADR043 D8's fix rests on this path being open",
				tc.what, tc.port)
		}
	}
}

// TestHostingAllowSetDeniesDatastoresInAnotherNamespace records WHY the fix is
// co-location rather than a cross-namespace allow: nothing in the hosting set
// reaches an in-cluster workload outside the namespace, because every
// ClusterIP is RFC1918 and allow-internet-egress excepts exactly those ranges.
//
// This is the shape of the production failure (`Connection timed out` against
// a datastore in the shared namespace), pinned so a future reader does not
// "fix" it by punching a cross-namespace hole — that would re-open tenant
// east-west reachability, which ADR043 D3 exists to close.
func TestHostingAllowSetDeniesDatastoresInAnotherNamespace(t *testing.T) {
	policies := allowNetworkPolicies(WorkspaceNamespace("tea-reach"), RegimeHosting, nil)

	dest := destination{
		namespace:             "default", // where datastores wrongly lived
		ip:                    "10.43.0.17",
		port:                  5432,
		sameNamespaceAsSource: false,
	}
	if egressAllowed(policies, dest) {
		t.Error("egress to an out-of-namespace datastore is allowed; the tenant east-west boundary (ADR043 D3) has been widened")
	}
}

// platformPod is a pod outside the hosting namespace, as a NetworkPolicy sees
// it.
type platformPod struct {
	namespace string
	labels    map[string]string
}

// ingressAllowed is egressAllowed's inbound twin: whether the generated policy
// set admits from to a TCP port of the hosting pod that carries to. Same
// additive semantics, same deliberate modeling of the generated output. Only a
// namespace peer can take a pod of another namespace.
func ingressAllowed(t *testing.T, policies []*networkingv1.NetworkPolicy, from platformPod, to map[string]string, port int) bool {
	t.Helper()
	for _, p := range policies {
		if !selects(t, p.Spec.PodSelector, to) {
			continue
		}
		for _, rule := range p.Spec.Ingress {
			if onPort(rule.Ports, port) && slices.ContainsFunc(rule.From, func(peer networkingv1.NetworkPolicyPeer) bool {
				return peer.NamespaceSelector != nil &&
					selects(t, *peer.NamespaceSelector, map[string]string{corev1.LabelMetadataName: from.namespace}) &&
					(peer.PodSelector == nil || selects(t, *peer.PodSelector, from.labels))
			}) {
				return true
			}
		}
	}
	return false
}

// hostingPods are the kinds of pod a hosting namespace runs, labeled as the
// operator and CNPG label them, and datastorePods those of a datastore.
var (
	hostingPods = map[string]map[string]string{
		"app":             {core.PodLabelApp: "srv-web"},
		"postgres":        {core.PodLabelCNPGCluster: "dpg-a", core.PodLabelCNPGInstanceRole: core.CNPGPrimaryRole},
		"standby":         {core.PodLabelCNPGCluster: "dpg-a", core.PodLabelCNPGInstanceRole: core.CNPGReplicaRole},
		"pooler":          {"cnpg.io/poolerName": "dpg-a-pooler"},
		"key value":       {core.PodLabelKeyValue: "red-a"},
		"key value front": {"app.bex.co/keyvalue-internal-proxy": "red-a"},
	}
	datastorePods = []string{"postgres", "standby", "pooler", "key value", "key value front"}
)

// platformPods are the platform's pods, labeled as production renders them.
var platformPods = map[string]platformPod{
	"activator":     {"bex-system", map[string]string{"app.bex.co/component": "activator"}},
	"bex-api":       {"bex-system", map[string]string{"app.kubernetes.io/name": "bex-api"}},
	"kv-sni-proxy":  {"bex-system", map[string]string{"app.bex.co/component": "kv-sni-proxy"}},
	"log-forwarder": {"bex-system", map[string]string{"app.bex.co/component": "log-forwarder"}},
	"objectgw":      {"bex-system", map[string]string{"app.bex.co/component": "objectgw"}},
	"operator":      {"bex-system", map[string]string{"control-plane": "controller-manager"}},
	"pg-sni-proxy":  {"bex-system", map[string]string{"app.bex.co/component": "pg-sni-proxy"}},
	"s3gw":          {"bex-system", map[string]string{"app.bex.co/component": "s3gw"}},
	"sandbox-ports": {"bex-system", map[string]string{"app.kubernetes.io/name": "bex-sandbox-ports"}},
	"ssh-gateway":   {"bex-system", map[string]string{"app.kubernetes.io/component": "ssh-gateway", "app.kubernetes.io/name": "bex-ssh-gateway"}},
	"barman-cloud":  {"cnpg-system", map[string]string{"app": "barman-cloud"}},
	"cnpg":          {"cnpg-system", map[string]string{"app.kubernetes.io/name": "cloudnative-pg"}},
	"alertmanager":  {"monitoring", map[string]string{"app.kubernetes.io/name": "alertmanager", "app.kubernetes.io/instance": "prometheus"}},
	"grafana":       {"monitoring", map[string]string{"app.kubernetes.io/name": "grafana"}},
	"loki":          {"monitoring", map[string]string{"app.kubernetes.io/name": "loki"}},
	"prometheus":    {"monitoring", map[string]string{"app.kubernetes.io/component": "server", "app.kubernetes.io/name": "prometheus"}},
	"traefik":       {"traefik", map[string]string{"app.kubernetes.io/name": "traefik"}},
}

// hostingPorts are the ports the platform dials on a hosting pod, Valkey's own
// (6379) and an App's.
var hostingPorts = []int{5432, 6379, 6380, 6381, 8000, 9121, 9127, 9187, 10000}

// TestPlatformReachIntoHosting pins ADR043 D8.3: which platform pods reach
// which pods of a hosting namespace, and on which ports. Every pair not listed
// is refused.
//
// A missing entry cuts a path a customer depends on. Without the CNPG operator
// every new Postgres stalls in bootstrap (w7/m33); the SNI proxies are the
// public database access; Prometheus feeds the metrics API and the disk
// autoscaler.
func TestPlatformReachIntoHosting(t *testing.T) {
	everyPod := slices.Collect(maps.Keys(hostingPods))
	want := map[string]struct {
		pods  []string
		ports []int
	}{
		"activator":    {[]string{"app"}, hostingPorts},
		"bex-api":      {datastorePods, []int{5432}},
		"kv-sni-proxy": {datastorePods, []int{6380, 6381}},
		"operator":     {everyPod, hostingPorts},
		"pg-sni-proxy": {datastorePods, []int{5432}},
		"cnpg":         {datastorePods, []int{8000}},
		"prometheus":   {datastorePods, []int{9187, 9127, 9121}},
		"traefik":      {everyPod, hostingPorts},
	}
	policies := allowNetworkPolicies(WorkspaceNamespace("tea-control"), RegimeHosting, nil)
	for caller, from := range platformPods {
		for pod, to := range hostingPods {
			for _, port := range hostingPorts {
				wanted := slices.Contains(want[caller].pods, pod) && slices.Contains(want[caller].ports, port)
				if got := ingressAllowed(t, policies, from, to, port); got != wanted {
					t.Errorf("%s -> %s :%d admitted = %v, want %v", caller, pod, port, got, wanted)
				}
			}
		}
	}
}

// TestHostingDoesNotAdmitArbitraryNamespaces is the counterweight: D8.3 admits
// named platform pods, by namespace and label together. Another tenant's pod is
// the case that matters, whatever labels it carries: that is the boundary
// ADR043 D3 exists to hold.
func TestHostingDoesNotAdmitArbitraryNamespaces(t *testing.T) {
	policies := allowNetworkPolicies(WorkspaceNamespace("tea-control"), RegimeHosting, nil)
	for _, namespace := range []string{WorkspaceNamespace("tea-other"), "tea-other-sandbox", "default", "bex-build", "kube-system"} {
		for caller, platform := range platformPods {
			for pod, to := range hostingPods {
				for _, port := range hostingPorts {
					if ingressAllowed(t, policies, platformPod{namespace, platform.labels}, to, port) {
						t.Errorf("a pod in %q labeled as %s reaches %s :%d", namespace, caller, pod, port)
					}
				}
			}
		}
	}
}

// TestHostingPlatformIngressGolden keeps the file that
// scripts/gitops-checks/hosting-namespaces-admit-platform-callers.sh compares
// with production's rendered workloads and scrape jobs: each policy of a
// hosting namespace that admits a pod of another namespace, one a line.
func TestHostingPlatformIngressGolden(t *testing.T) {
	var got strings.Builder
	for _, p := range allowNetworkPolicies(WorkspaceNamespace("tea-golden"), RegimeHosting, nil) {
		if !slices.ContainsFunc(p.Spec.Ingress, func(rule networkingv1.NetworkPolicyIngressRule) bool {
			return slices.ContainsFunc(rule.From, func(peer networkingv1.NetworkPolicyPeer) bool { return peer.NamespaceSelector != nil })
		}) {
			continue
		}
		line, err := json.Marshal(map[string]any{"name": p.Name, "podSelector": p.Spec.PodSelector, "ingress": p.Spec.Ingress})
		if err != nil {
			t.Fatal(err)
		}
		got.Write(append(line, '\n'))
	}
	const path = "testdata/hosting_platform_ingress.golden.jsonl"
	if want, err := os.ReadFile(path); err != nil || string(want) != got.String() {
		t.Errorf("%s does not hold the policies bex-api writes (%v). If the change is meant, write this to it and run the check above:\n%s", path, err, got.String())
	}
}

// TestSandboxRegimeGainsNoDatastoreAllow guards the regime split (ADR043 D2):
// the sandbox namespace is sealed, and a policy added for hosting must not leak
// into it. bex-api creating any allow there is rejected by admission anyway
// (D6), so a leak would surface as a failing reconcile, not a quiet hole — but
// failing here is far cheaper than failing in the cluster.
func TestSandboxRegimeGainsNoDatastoreAllow(t *testing.T) {
	if got := allowNetworkPolicies(SandboxNamespace("tea-control"), RegimeSandbox, nil); len(got) != 0 {
		t.Errorf("sandbox regime generated %d allow policies, want 0", len(got))
	}
}

// TestInternetEgressStillExceptsPrivateRanges pins the mechanism the previous
// test depends on. Without the RFC1918 exceptions, allow-internet-egress would
// silently grant every in-cluster destination and the boundary would be gone
// while both tests above still passed.
func TestInternetEgressStillExceptsPrivateRanges(t *testing.T) {
	policies := allowNetworkPolicies(WorkspaceNamespace("tea-reach"), RegimeHosting, nil)

	for _, ip := range []string{"10.43.0.17", "172.16.5.4", "192.168.1.9", "100.64.0.3", "169.254.169.254"} {
		dest := destination{namespace: "elsewhere", ip: ip, port: 443}
		if egressAllowed(policies, dest) {
			t.Errorf("private/link-local address %s is reachable via the internet-egress allow", ip)
		}
	}
	// The complement: a genuinely public address must still be reachable, or
	// this policy would be a blanket deny and the exceptions untested.
	if !egressAllowed(policies, destination{namespace: "internet", ip: "93.184.216.34", port: 443}) {
		t.Error("public internet egress is denied; the allow no longer functions")
	}
}
