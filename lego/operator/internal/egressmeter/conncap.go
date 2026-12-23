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

package egressmeter

import (
	"cmp"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's outbound connection caps (render.com/docs/outbound-connections,
// w41/m8, ADR022 § Outbound connection caps): how many connections to the
// internet one service instance or one sandbox may hold open at once.
const (
	ConnCapFree             uint32 = 800
	ConnCapPaid             uint32 = 3000
	ConnCapSandboxAllowAll  uint32 = 4096
	ConnCapSandboxAllowList uint32 = 1024

	// ConnCapTable is the node's nftables table (family inet) that holds the
	// caps. The meter owns it alone.
	ConnCapTable = "bex_egress_conn_cap"
)

// connCaps lists the caps the table holds, in rule order.
var connCaps = []uint32{ConnCapFree, ConnCapPaid, ConnCapSandboxAllowAll, ConnCapSandboxAllowList}

// podConnCap is the outbound connection cap of a Pod the meter attributes to
// appID, or 0 for none. An App Pod (web, private service, worker, cron run,
// pre-deploy Job) has Render's Free cap when it carries the Free-plan label
// and the paid cap otherwise; a /v1/sandboxes sandbox has its network
// policy's, and a deny-all sandbox, which opens nothing, needs none. A
// sandbox created before Render's network policies (no egress label) has the
// allow-all number, the posture Render gives a sandbox created without one.
// Agent sessions, builds and platform Pods have no appID and no cap.
func podConnCap(pod *corev1.Pod, appID string) uint32 {
	switch {
	case appID == "":
		return 0
	case appID == SandboxEgressAppID:
		switch pod.Labels[appv1alpha1.LabelSandboxEgress] {
		case appv1alpha1.SandboxEgressAllowList:
			return ConnCapSandboxAllowList
		case appv1alpha1.SandboxEgressDenyAll:
			return 0
		default:
			return ConnCapSandboxAllowAll
		}
	case pod.Labels[appv1alpha1.LabelFreePlan] == appv1alpha1.FreePlanValue:
		return ConnCapFree
	default:
		return ConnCapPaid
	}
}

func memberSetName(family string, limit uint32) string {
	return "pods" + family + "_" + strconv.FormatUint(uint64(limit), 10)
}

// jointCapLabel is the cap label of the joint budget's refusals and Pods
// (joint.go), beside each cap's number.
const jointCapLabel = "joint"

// connCapLabels lists the metrics' cap labels: each cap's number, then the
// joint budget's.
func connCapLabels() []string {
	labels := make([]string, 0, len(connCaps)+1)
	for _, limit := range connCaps {
		labels = append(labels, strconv.FormatUint(uint64(limit), 10))
	}
	return append(labels, jointCapLabel)
}

// splitFamilies sorts addrs into "4" and "6", both always present, so a
// write empties a family's set that holds none.
func splitFamilies(addrs []netip.Addr) map[string][]netip.Addr {
	out := map[string][]netip.Addr{"4": nil, "6": nil}
	for _, addr := range addrs {
		family := "4"
		if addr.Is6() {
			family = "6"
		}
		out[family] = append(out[family], addr)
	}
	for family := range out {
		slices.SortFunc(out[family], netip.Addr.Compare)
	}
	return out
}

// groupMembers is the groups4 and groups6 sets' addresses: every address of
// every group sandbox.
func groupMembers(groups []groupSandbox) map[string][]netip.Addr {
	var addrs []netip.Addr
	for _, group := range groups {
		addrs = append(addrs, group.addrs...)
	}
	out := map[string][]netip.Addr{}
	for family, members := range splitFamilies(addrs) {
		out["groups"+family] = members
	}
	return out
}

// minimalPrefixes drops every prefix another one already covers and sorts
// the rest, so the excluded rules are few and their order is stable.
func minimalPrefixes(prefixes []netip.Prefix) []netip.Prefix {
	sorted := make([]netip.Prefix, 0, len(prefixes))
	for _, prefix := range prefixes {
		sorted = append(sorted, prefix.Masked())
	}
	// Wider prefixes first, so a covering prefix is kept before what it covers.
	slices.SortFunc(sorted, func(a, b netip.Prefix) int {
		return cmp.Or(a.Bits()-b.Bits(), a.Addr().Compare(b.Addr()))
	})
	var out []netip.Prefix
	for _, prefix := range sorted {
		if !slices.ContainsFunc(out, func(kept netip.Prefix) bool { return kept.Contains(prefix.Addr()) && kept.Bits() <= prefix.Bits() }) {
			out = append(out, prefix)
		}
	}
	slices.SortFunc(out, func(a, b netip.Prefix) int {
		return cmp.Or(a.Addr().Compare(b.Addr()), a.Bits()-b.Bits())
	})
	return out
}

// connCapMembers groups the capped Pod addresses into their member sets.
func connCapMembers(caps map[netip.Addr]uint32) map[string][]netip.Addr {
	out := map[string][]netip.Addr{}
	for _, limit := range connCaps {
		out[memberSetName("4", limit)] = nil
		out[memberSetName("6", limit)] = nil
	}
	for addr, limit := range caps {
		family := "4"
		if addr.Is6() {
			family = "6"
		}
		name := memberSetName(family, limit)
		if _, known := out[name]; known {
			out[name] = append(out[name], addr)
		}
	}
	for name := range out {
		slices.SortFunc(out[name], netip.Addr.Compare)
	}
	return out
}

// prefixesKey identifies an excluded list whatever its order and overlaps.
func prefixesKey(prefixes []netip.Prefix) string {
	parts := make([]string, 0, len(prefixes))
	for _, prefix := range minimalPrefixes(prefixes) {
		parts = append(parts, prefix.String())
	}
	return strings.Join(parts, ",")
}
