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
	"maps"
	"net/netip"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func capPod(name, namespace string, labels map[string]string, ips ...string) corev1.Pod {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, UID: types.UID("uid-" + name), Labels: labels},
		Status:     corev1.PodStatus{Phase: corev1.PodRunning},
	}
	for _, ip := range ips {
		pod.Status.PodIPs = append(pod.Status.PodIPs, corev1.PodIP{IP: ip})
	}
	return pod
}

// Render caps a Free instance at 800 outbound connections and a paid one at
// 3,000, a sandbox at 4,096 under allow-all and 1,024 under allow-list
// (render.com/docs/outbound-connections). Every Pod the meter attributes
// gets its number from its own labels; nothing it does not attribute is
// capped.
func TestDesiredPodResourcesCapsEachPodByPlanAndPosture(t *testing.T) {
	const ws, sbx = "tea-ws", "tea-ws-sandbox"
	free := map[string]string{appv1alpha1.LabelFreePlan: appv1alpha1.FreePlanValue}
	with := func(base map[string]string, extra map[string]string) map[string]string {
		out := maps.Clone(base)
		maps.Copy(out, extra)
		return out
	}
	app := map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web"}
	sandbox := func(id, posture string) map[string]string {
		labels := map[string]string{PodLabelSandboxID: id}
		if posture != "" {
			labels[appv1alpha1.LabelSandboxEgress] = posture
		}
		return labels
	}
	cases := []struct {
		name string
		pod  corev1.Pod
		want uint32
	}{
		{"free web service", capPod("free", ws, with(app, free), "10.244.0.1"), ConnCapFree},
		{"paid web service", capPod("paid", ws, app, "10.244.0.2"), ConnCapPaid},
		{"a Free-plan label with another value is paid", capPod("odd", ws, with(app, map[string]string{appv1alpha1.LabelFreePlan: "false"}), "10.244.0.3"), ConnCapPaid},
		{"free pre-deploy Job", capPod("pre", ws, with(map[string]string{PodLabelApp: "web", PodLabelEgressAppID: "srv-web"}, free), "10.244.0.4"), ConnCapFree},
		{"paid cron run", capPod("cron", ws, map[string]string{PodLabelApp: "cron", PodLabelEgressAppID: "crn-x"}, "10.244.0.5"), ConnCapPaid},
		{"platform Job naming no service", capPod("publish", ws, map[string]string{PodLabelApp: "static"}, "10.244.0.6"), 0},
		{"allow-all sandbox", capPod("all", sbx, sandbox("sbx-all", appv1alpha1.SandboxEgressAllowAll), "10.244.0.7"), ConnCapSandboxAllowAll},
		{"allow-list sandbox", capPod("list", sbx, sandbox("sbx-list", appv1alpha1.SandboxEgressAllowList), "10.244.0.8"), ConnCapSandboxAllowList},
		{"deny-all sandbox opens nothing and needs no set", capPod("deny", sbx, sandbox("sbx-deny", appv1alpha1.SandboxEgressDenyAll), "10.244.0.9"), 0},
		{"sandbox from before network policies", capPod("legacy", sbx, sandbox("sbx-legacy", ""), "10.244.0.10"), ConnCapSandboxAllowAll},
		{"agent session", capPod("session", sbx, with(sandbox("sbx-agent", appv1alpha1.SandboxEgressAllowAll), map[string]string{PodLabelAgentSession: "ses-1"}), "10.244.0.11"), 0},
		{"sandbox label outside a sandbox namespace", capPod("stray", ws, sandbox("sbx-stray", appv1alpha1.SandboxEgressAllowAll), "10.244.0.12"), 0},
		{"platform Pod", capPod("traefik", "traefik", map[string]string{"app": "traefik"}, "10.244.0.13"), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := desiredPodResources([]corev1.Pod{tc.pod})
			if err != nil {
				t.Fatal(err)
			}
			addr := netip.MustParseAddr(tc.pod.Status.PodIPs[0].IP)
			if got.caps[addr] != tc.want {
				t.Fatalf("cap = %d, want %d", got.caps[addr], tc.want)
			}
			if tc.want == 0 && len(got.caps) != 0 {
				t.Fatalf("caps = %v, want none", got.caps)
			}
		})
	}
}

// A Pod's every address carries its cap, the Pods are counted once each per
// cap, and a terminal Pod, whose address may already be another Pod's, holds
// none.
func TestDesiredPodResourcesCountsCappedPodsOnceAcrossAddresses(t *testing.T) {
	pods := make([]corev1.Pod, 0, 5)
	pods = append(pods,
		capPod("dual", "tea-ws-sandbox", map[string]string{PodLabelSandboxID: "sbx-dual", appv1alpha1.LabelSandboxEgress: appv1alpha1.SandboxEgressAllowList}, "10.244.0.20", "fd00::20"),
		capPod("web-a", "tea-ws", map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web"}, "10.244.0.21"),
		capPod("web-b", "tea-ws", map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web"}, "10.244.0.22"),
		capPod("pending", "tea-ws", map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web"}),
	)
	done := capPod("done", "tea-ws", map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web", appv1alpha1.LabelFreePlan: appv1alpha1.FreePlanValue}, "10.244.0.23")
	done.Status.Phase = corev1.PodSucceeded
	pods = append(pods, done)
	got, err := desiredPodResources(pods)
	if err != nil {
		t.Fatal(err)
	}
	want := map[netip.Addr]uint32{
		netip.MustParseAddr("10.244.0.20"): ConnCapSandboxAllowList,
		netip.MustParseAddr("fd00::20"):    ConnCapSandboxAllowList,
		netip.MustParseAddr("10.244.0.21"): ConnCapPaid,
		netip.MustParseAddr("10.244.0.22"): ConnCapPaid,
	}
	if !maps.Equal(got.caps, want) {
		t.Fatalf("caps = %v, want %v", got.caps, want)
	}
	if wantPods := map[uint32]int{ConnCapSandboxAllowList: 1, ConnCapPaid: 2}; !maps.Equal(got.capPods, wantPods) {
		t.Fatalf("Pods per cap = %v, want %v", got.capPods, wantPods)
	}
}

// Every member set is listed even when empty, so a sync empties the set of a
// cap whose last Pod went away, and each address lands in its family's set.
func TestConnCapMembersListsEverySetByFamilyAndCap(t *testing.T) {
	got := connCapMembers(map[netip.Addr]uint32{
		netip.MustParseAddr("10.244.0.9"): ConnCapPaid,
		netip.MustParseAddr("10.244.0.1"): ConnCapPaid,
		netip.MustParseAddr("fd00::1"):    ConnCapFree,
	})
	if len(got) != 2*len(connCaps) {
		t.Fatalf("member sets = %d, want %d: %v", len(got), 2*len(connCaps), slices.Sorted(maps.Keys(got)))
	}
	if want := []netip.Addr{netip.MustParseAddr("10.244.0.1"), netip.MustParseAddr("10.244.0.9")}; !slices.Equal(got["pods4_3000"], want) {
		t.Fatalf("pods4_3000 = %v, want %v sorted", got["pods4_3000"], want)
	}
	if want := []netip.Addr{netip.MustParseAddr("fd00::1")}; !slices.Equal(got["pods6_800"], want) {
		t.Fatalf("pods6_800 = %v, want %v", got["pods6_800"], want)
	}
	for _, name := range []string{"pods4_800", "pods4_4096", "pods4_1024", "pods6_3000"} {
		if got[name] != nil {
			t.Fatalf("%s = %v, want empty", name, got[name])
		}
	}
}

// The caps' private network is the meter's: the same built-in and configured
// ranges, reduced to the prefixes nothing else covers, so a rule set never
// repeats a destination.
func TestMinimalPrefixesKeepsOnlyUncoveredPrefixes(t *testing.T) {
	raws := []string{"10.244.0.0/16", "10.0.0.0/8", "10.96.0.0/12", "203.0.113.7/32", "203.0.113.0/24", "198.51.100.9/24", "fd00::/8", "fc00::/7", "2a01:4f8::1/128"}
	in := make([]netip.Prefix, 0, len(raws))
	for _, raw := range raws {
		in = append(in, netip.MustParsePrefix(raw))
	}
	got := make([]string, 0, len(in))
	for _, prefix := range minimalPrefixes(in) {
		got = append(got, prefix.String())
	}
	want := []string{"10.0.0.0/8", "198.51.100.0/24", "203.0.113.0/24", "2a01:4f8::1/128", "fc00::/7"}
	if !slices.Equal(got, want) {
		t.Fatalf("minimal prefixes = %v, want %v", got, want)
	}
	reversed := slices.Clone(in)
	slices.Reverse(reversed)
	if prefixesKey(in) != prefixesKey(reversed) {
		t.Fatal("prefixesKey depends on the order the prefixes arrive in")
	}
}
