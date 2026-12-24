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
	"encoding/binary"
	"encoding/hex"
	"errors"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeNode stands in for the kernel: the open connections a full read finds,
// the new-connection counters, and every write of the joint set.
type fakeNode struct {
	brokered, tracked map[netip.Addr]int
	opens             map[netip.Addr]uint64
	readErr, opensErr error
	reads             int
	calls             []string // "read" and "write <n members>", in order
	written           []netip.Addr
}

func (n *fakeNode) budget() *jointBudget {
	return &jointBudget{
		read: func([]groupSandbox, []netip.Prefix) (jointCounts, error) {
			n.reads++
			n.calls = append(n.calls, "read")
			return jointCounts{brokered: n.brokered, tracked: n.tracked}, n.readErr
		},
		// A fresh map each read, as the reader returns.
		opens: func() (map[netip.Addr]uint64, error) { return maps.Clone(n.opens), n.opensErr },
		write: func(members []netip.Addr) error {
			if !slices.Equal(members, n.written) {
				n.calls = append(n.calls, "write")
			}
			n.written = slices.Clone(members)
			return nil
		},
	}
}

var (
	sbxA = netip.MustParseAddr("10.244.0.7")
	sbxB = netip.MustParseAddr("10.244.0.8")
)

func allowAll(addrs ...netip.Addr) groupSandbox {
	return groupSandbox{addrs: addrs, cap: ConnCapSandboxAllowAll}
}

// Render's one number counts both legs: 4,095 open across the broker and
// conntrack leave the sandbox out of the joint set, the 4,096th puts it in,
// and closing one lets it out again at the next read for a member.
func TestJointBudgetHoldsBothLegsToOneCap(t *testing.T) {
	node := &fakeNode{brokered: map[netip.Addr]int{sbxA: 2048}, tracked: map[netip.Addr]int{sbxA: 2047}, opens: map[netip.Addr]uint64{}}
	budget := node.budget()
	budget.observe([]groupSandbox{allowAll(sbxA), allowAll(sbxB)}, nil)
	start := time.Unix(1000, 0)
	if err := budget.step(start); err != nil {
		t.Fatal(err)
	}
	if len(node.written) != 0 || budget.pods.Load() != 0 {
		t.Fatalf("at 4,095 the joint set holds %v", node.written)
	}

	// One more connection on either leg, counted by the next read.
	node.tracked[sbxA] = 2048
	if err := budget.step(start.Add(jointRefreshEvery)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(node.written, []netip.Addr{sbxA}) || budget.pods.Load() != 1 {
		t.Fatalf("at 4,096 the joint set holds %v, want %s", node.written, sbxA)
	}

	// A member is read again within jointMemberReadEvery: one closed, it leaves.
	node.brokered[sbxA] = 2047
	reads := node.reads
	if err := budget.step(start.Add(jointRefreshEvery + jointMemberReadEvery)); err != nil {
		t.Fatal(err)
	}
	if node.reads != reads+1 || len(node.written) != 0 {
		t.Fatalf("after closing one: %d reads, joint set %v", node.reads-reads, node.written)
	}
}

// Between full reads every new connection counts against the bound, so a
// burst is refused at its next tick without waiting for a read, and the set
// is written before the read the crossing starts.
func TestJointBudgetRefusesABurstBeforeReading(t *testing.T) {
	node := &fakeNode{brokered: map[netip.Addr]int{sbxA: 2048}, tracked: map[netip.Addr]int{sbxA: 1952}, opens: map[netip.Addr]uint64{sbxA: 10_000}}
	budget := node.budget()
	budget.observe([]groupSandbox{allowAll(sbxA)}, nil)
	start := time.Unix(1000, 0)
	if err := budget.step(start); err != nil {
		t.Fatal(err)
	}
	// 95 new connections within the minimum gap: 4,095, no read.
	node.opens[sbxA] += 95
	if err := budget.step(start.Add(jointTick)); err != nil {
		t.Fatal(err)
	}
	if node.reads != 1 || len(node.written) != 0 {
		t.Fatalf("at a bound of 4,095: %d reads, joint set %v", node.reads, node.written)
	}
	// The 96th: refused on this tick, still without a read.
	node.opens[sbxA]++
	if err := budget.step(start.Add(2 * jointTick)); err != nil {
		t.Fatal(err)
	}
	if node.reads != 1 || !slices.Equal(node.written, []netip.Addr{sbxA}) {
		t.Fatalf("at a bound of 4,096: %d reads, joint set %v", node.reads, node.written)
	}

	// Another sandbox's bound crosses once the gap has passed: its write
	// comes first, then the read, which finds 50 of the first's closed.
	other := &fakeNode{brokered: map[netip.Addr]int{sbxA: 2048}, tracked: map[netip.Addr]int{sbxA: 1952}, opens: map[netip.Addr]uint64{sbxA: 0}}
	budget = other.budget()
	budget.observe([]groupSandbox{allowAll(sbxA)}, nil)
	if err := budget.step(start); err != nil {
		t.Fatal(err)
	}
	other.opens[sbxA] = 96
	other.tracked[sbxA] = 1998 // 96 opened, 50 of all closed: 4,046
	other.calls = nil
	if err := budget.step(start.Add(jointReadMinGap)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"write", "read", "write"}; !slices.Equal(other.calls, want) {
		t.Fatalf("calls = %v, want %v: refuse first, then read and correct", other.calls, want)
	}
	if len(other.written) != 0 {
		t.Fatalf("after the read found 4,046 the joint set holds %v", other.written)
	}
}

// A sandbox's addresses share its one budget, and an allow-list group
// sandbox is held to 1,024.
func TestJointBudgetSumsASandboxsAddressesAgainstItsPosture(t *testing.T) {
	v6 := netip.MustParseAddr("fd00::7")
	node := &fakeNode{
		brokered: map[netip.Addr]int{sbxA: 2000, sbxB: 1000},
		tracked:  map[netip.Addr]int{v6: 2096, sbxB: 23},
		opens:    map[netip.Addr]uint64{},
	}
	budget := node.budget()
	budget.observe([]groupSandbox{allowAll(sbxA, v6), {addrs: []netip.Addr{sbxB}, cap: ConnCapSandboxAllowList}}, nil)
	if err := budget.step(time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	if want := []netip.Addr{sbxA, v6}; !slices.Equal(node.written, want) {
		t.Fatalf("joint set = %v, want %v (the dual-stack sandbox at 4,096, the allow-list one at 1,023)", node.written, want)
	}
}

// A read that fails keeps the joint set for jointMemberReadEvery after the
// last good tick, then empties it: the budget fails open.
func TestJointBudgetFailsOpen(t *testing.T) {
	node := &fakeNode{brokered: map[netip.Addr]int{sbxA: 4096}, tracked: map[netip.Addr]int{}, opens: map[netip.Addr]uint64{}}
	budget := node.budget()
	budget.observe([]groupSandbox{allowAll(sbxA)}, nil)
	start := time.Unix(1000, 0)
	if err := budget.step(start); err != nil || len(node.written) != 1 {
		t.Fatalf("first step: %v, joint set %v", err, node.written)
	}
	node.opensErr = errors.New("netlink: no buffer space")
	if err := budget.step(start.Add(jointTick)); err == nil || len(node.written) != 1 {
		t.Fatalf("a failed read at once: %v, joint set %v", err, node.written)
	}
	if err := budget.step(start.Add(jointMemberReadEvery + jointTick)); err == nil || len(node.written) != 0 || budget.pods.Load() != 0 {
		t.Fatalf("still failing past the interval: %v, joint set %v", err, node.written)
	}
	node.opensErr = nil
	if err := budget.step(start.Add(2 * jointMemberReadEvery)); err != nil || len(node.written) != 1 {
		t.Fatalf("reading again: %v, joint set %v", err, node.written)
	}
}

// BEX_EGRESS_JOINT_BUDGET=off keeps the joint set empty, even one an earlier
// meter left, and reports no sandbox held to it.
func TestJointBudgetOffKeepsTheSetEmpty(t *testing.T) {
	var written [][]netip.Addr
	budget := &jointBudget{write: func(members []netip.Addr) error { written = append(written, members); return nil }}
	budget.observe([]groupSandbox{allowAll(sbxA)}, nil)
	if err := budget.step(time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	if len(written) != 1 || written[0] != nil || budget.groupCount.Load() != 0 {
		t.Fatalf("writes = %v, groups held = %d", written, budget.groupCount.Load())
	}
}

// A counter below its sample means the table was made again: the next read
// comes at the minimum gap, and until then the bound counts from zero.
func TestJointBudgetReadsAgainAfterTheCountersReset(t *testing.T) {
	node := &fakeNode{brokered: map[netip.Addr]int{sbxA: 100}, tracked: map[netip.Addr]int{}, opens: map[netip.Addr]uint64{sbxA: 5000}}
	budget := node.budget()
	budget.observe([]groupSandbox{allowAll(sbxA)}, nil)
	start := time.Unix(1000, 0)
	if err := budget.step(start); err != nil {
		t.Fatal(err)
	}
	node.opens[sbxA] = 3
	if got := budget.bound(allowAll(sbxA), node.opens); got != 103 {
		t.Fatalf("bound after a reset = %d, want 103", got)
	}
	if err := budget.step(start.Add(jointReadMinGap)); err != nil || node.reads != 2 {
		t.Fatalf("after a reset: %v, %d reads, want a second", err, node.reads)
	}
}

// inetDiagMsg builds one struct inet_diag_msg as sock_diag returns it.
func inetDiagMsg(family, state byte, local netip.AddrPort, peer netip.AddrPort) []byte {
	msg := make([]byte, inetDiagMsgLen)
	msg[0], msg[1] = family, state
	binary.BigEndian.PutUint16(msg[4:6], local.Port())
	binary.BigEndian.PutUint16(msg[6:8], peer.Port())
	if family == linuxAFInet {
		copy(msg[8:12], local.Addr().AsSlice())
		copy(msg[24:28], peer.Addr().AsSlice())
	} else {
		copy(msg[8:24], local.Addr().AsSlice())
		copy(msg[24:40], peer.Addr().AsSlice())
	}
	return msg
}

// A brokered connection is a socket cilium-envoy accepted transparently: its
// local address is the sandbox's public destination on 443 and its peer the
// sandbox. A probe, another Pod's socket, a closed one and one to the
// private network are not.
func TestBrokeredSocketCountsOnlyAGroupSandboxsBrokeredLegs(t *testing.T) {
	peers := map[netip.Addr]bool{sbxA: true}
	excluded, err := parsePrefixes([]string{"10.244.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	public := netip.MustParseAddrPort("9.9.9.9:443")
	sandbox := netip.AddrPortFrom(sbxA, 40000)
	const established, timeWait, closeWait = 1, tcpTimeWait, 8
	cases := []struct {
		name string
		msg  []byte
		want bool
	}{
		{"brokered, established", inetDiagMsg(linuxAFInet, established, public, sandbox), true},
		{"brokered, half closed by the sandbox", inetDiagMsg(linuxAFInet, closeWait, public, sandbox), true},
		{"brokered, on a dual-stack socket", inetDiagMsg(linuxAFInet6, established, netip.AddrPortFrom(netip.AddrFrom16(public.Addr().As16()), 443), netip.AddrPortFrom(netip.AddrFrom16(sbxA.As16()), 40000)), true},
		{"closed: TIME_WAIT", inetDiagMsg(linuxAFInet, timeWait, public, sandbox), false},
		{"kubelet's probe from the node", inetDiagMsg(linuxAFInet, established, netip.MustParseAddrPort("172.18.0.3:51000"), netip.AddrPortFrom(sbxA, 8080)), false},
		{"another Pod's brokered leg", inetDiagMsg(linuxAFInet, established, public, netip.AddrPortFrom(sbxB, 40000)), false},
		{"to the private network", inetDiagMsg(linuxAFInet, established, netip.MustParseAddrPort("10.244.1.9:443"), sandbox), false},
		{"another local port", inetDiagMsg(linuxAFInet, established, netip.MustParseAddrPort("9.9.9.9:8443"), sandbox), false},
		{"truncated", inetDiagMsg(linuxAFInet, established, public, sandbox)[:40], false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			peer, ok := brokeredSocket(tc.msg, peers, excluded)
			if ok != tc.want || (ok && peer != sbxA) {
				t.Fatalf("brokeredSocket = %s, %v; want %v", peer, ok, tc.want)
			}
		})
	}
}

// attr encodes one netlink attribute, nested when it holds others.
func attr(kind uint16, value ...[]byte) []byte {
	payload := slices.Concat(value...)
	out := binary.NativeEndian.AppendUint16(nil, uint16(4+len(payload)))
	out = binary.NativeEndian.AppendUint16(out, kind)
	out = append(out, payload...)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

// conntrackEntry builds a ctnetlink reply's attributes for one flow.
func conntrackEntry(src, dst string, proto byte, tcpState int) []byte {
	ip := func(kind uint16, s string) []byte { return attr(kind, netip.MustParseAddr(s).AsSlice()) }
	srcKind, dstKind := uint16(ctaIPv4Src), uint16(ctaIPv4Dst)
	if strings.Contains(src, ":") {
		srcKind, dstKind = ctaIPv6Src, ctaIPv6Dst
	}
	out := attr(ctaTupleOrig|0x8000, attr(ctaTupleIP|0x8000, ip(srcKind, src), ip(dstKind, dst)), attr(ctaTupleProto|0x8000, attr(ctaProtoNum, []byte{proto})))
	if tcpState >= 0 {
		out = append(out, attr(ctaProtoinfo|0x8000, attr(ctaProtoinfoTCP|0x8000, attr(ctaProtoinfoTCPStat, []byte{byte(tcpState)})))...)
	}
	return out
}

// A tracked connection counts as nf_conncount counts it: to a public
// destination, and for TCP until TIME_WAIT or CLOSE.
func TestTrackedFlowCountsWhatTheTablesCountCounts(t *testing.T) {
	excluded, err := parsePrefixes([]string{"10.96.0.0/12"})
	if err != nil {
		t.Fatal(err)
	}
	const established = 3
	cases := []struct {
		name  string
		attrs []byte
		want  bool
	}{
		{"TCP established", conntrackEntry("10.244.0.7", "9.9.9.9", 6, established), true},
		{"TCP SYN sent", conntrackEntry("10.244.0.7", "9.9.9.9", 6, 1), true},
		{"TCP TIME_WAIT", conntrackEntry("10.244.0.7", "9.9.9.9", 6, ctTCPTimeWait), false},
		{"TCP CLOSE", conntrackEntry("10.244.0.7", "9.9.9.9", 6, ctTCPClose), false},
		{"UDP", conntrackEntry("10.244.0.7", "8.8.8.8", 17, -1), true},
		{"IPv6", conntrackEntry("fd00::7", "2a01:4f8::1", 6, established), true},
		{"cluster DNS", conntrackEntry("10.244.0.7", "10.96.0.10", 17, -1), false},
		{"a node", conntrackEntry("10.244.0.7", "172.18.0.2", 6, established), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, ok := trackedFlow(tc.attrs, excluded)
			if ok != tc.want || !src.IsValid() {
				t.Fatalf("trackedFlow = %s, %v; want %v", src, ok, tc.want)
			}
		})
	}
	if _, ok := trackedFlow([]byte{8, 0, 1}, excluded); ok {
		t.Fatal("a malformed reply counted")
	}
}

// The reader parses an element of opens4 as the kernel dumps it: this is an
// NFTA_SET_ELEM_LIST_ELEMENTS element captured from a kind node (Linux 7.0)
// holding 10.244.0.112 with 47,132 packets counted.
func TestOpensElementReadsTheKernelsDump(t *testing.T) {
	raw, err := hex.DecodeString(strings.Join([]string{
		"0c000100", "08000100", "0af40070", // NFTA_SET_ELEM_KEY { NFTA_DATA_VALUE 10.244.0.112 }
		"2c000700", "0c000100", "636f756e74657200", // NFTA_SET_ELEM_EXPR { NFTA_EXPR_NAME "counter"
		"1c000200", "0c000100", "00000000002b2690", // NFTA_EXPR_DATA { NFTA_COUNTER_BYTES
		"0c000200", "000000000000b81c", // NFTA_COUNTER_PACKETS 47,132 } }
	}, ""))
	if err != nil {
		t.Fatal(err)
	}
	addr, packets, ok := opensElement(raw)
	if !ok || addr != netip.MustParseAddr("10.244.0.112") || packets != 47132 {
		t.Fatalf("opensElement = %s, %d, %v", addr, packets, ok)
	}
	// The same counter under NFTA_SET_ELEM_EXPRESSIONS, as a set with more
	// than one expression is dumped.
	key := attr(nftaSetElemKey|0x8000, attr(nftaDataValue, sbxA.AsSlice()))
	counter := attr(nftaListElem|0x8000, attr(nftaExprName, []byte("counter\x00")),
		attr(nftaExprData|0x8000, attr(nftaCounterPackets|0x4000, binary.BigEndian.AppendUint64(nil, 7))))
	addr, packets, ok = opensElement(slices.Concat(key, attr(nftaSetElemExpressions|0x8000, counter)))
	if !ok || addr != sbxA || packets != 7 {
		t.Fatalf("opensElement with expressions = %s, %d, %v", addr, packets, ok)
	}
	if _, _, ok := opensElement(key); ok {
		t.Fatal("an element without a counter was read")
	}
}

// The sandboxes summed are exactly those the credential broker redirect and
// a group allow-list policy send to the broker: a sandbox Pod in a sandbox
// group, unless bex-api stamped its 443 direct (w8-routine/m989), which the
// redirect skips. Outside a group an allow-list sandbox's HTTPS is already
// tracked from its own address, so it is never summed; an agent session and a
// deny-all sandbox have no budget.
func TestDesiredPodResourcesListsGroupSandboxes(t *testing.T) {
	const sbx = "tea-ws-sandbox"
	labels := func(egress string, extra ...string) map[string]string {
		out := map[string]string{PodLabelSandboxID: "sbx-" + egress, appv1alpha1.LabelSandboxEgress: egress}
		for i := 0; i+1 < len(extra); i += 2 {
			out[extra[i]] = extra[i+1]
		}
		return out
	}
	group := appv1alpha1.LabelSandboxGroup
	pods := []corev1.Pod{
		capPod("all", sbx, labels(appv1alpha1.SandboxEgressAllowAll, group, "sbg-1"), "10.244.0.1", "fd00::1"),
		capPod("list", sbx, labels(appv1alpha1.SandboxEgressAllowList, group, "sbg-1"), "10.244.0.2"),
		capPod("lone", sbx, labels(appv1alpha1.SandboxEgressAllowList), "10.244.0.3"),
		capPod("deny", sbx, labels(appv1alpha1.SandboxEgressDenyAll, group, "sbg-1"), "10.244.0.4"),
		capPod("agent", sbx, labels(appv1alpha1.SandboxEgressAllowAll, group, "sbg-1", PodLabelAgentSession, "ses-1"), "10.244.0.5"),
		capPod("web", "tea-ws", map[string]string{PodLabelApp: "web", PodLabelAppID: "srv-web", group: "sbg-1"}, "10.244.0.6"),
		capPod("direct", sbx, labels(appv1alpha1.SandboxEgressAllowAll, group, "sbg-2", appv1alpha1.LabelSandboxHTTPS, appv1alpha1.SandboxHTTPSDirect), "10.244.0.7"),
		capPod("brokered", sbx, labels(appv1alpha1.SandboxEgressAllowAll, group, "sbg-1", appv1alpha1.LabelSandboxHTTPS, appv1alpha1.SandboxHTTPSBrokered), "10.244.0.8"),
	}
	got, err := desiredPodResources(pods)
	if err != nil {
		t.Fatal(err)
	}
	want := []groupSandbox{
		{addrs: []netip.Addr{netip.MustParseAddr("10.244.0.1"), netip.MustParseAddr("fd00::1")}, cap: ConnCapSandboxAllowAll},
		{addrs: []netip.Addr{netip.MustParseAddr("10.244.0.2")}, cap: ConnCapSandboxAllowList},
		{addrs: []netip.Addr{netip.MustParseAddr("10.244.0.8")}, cap: ConnCapSandboxAllowAll},
	}
	if !slices.EqualFunc(got.groups, want, func(a, b groupSandbox) bool { return a.cap == b.cap && slices.Equal(a.addrs, b.addrs) }) {
		t.Fatalf("groups = %v, want %v", got.groups, want)
	}
}

// The groups sets hold every group sandbox address by family, both sets
// always present, so a sync empties the one a family no longer uses.
func TestGroupMembersSplitsByFamily(t *testing.T) {
	got := groupMembers([]groupSandbox{allowAll(sbxB, netip.MustParseAddr("fd00::8")), allowAll(sbxA)})
	if !slices.Equal(got["groups4"], []netip.Addr{sbxA, sbxB}) || !slices.Equal(got["groups6"], []netip.Addr{netip.MustParseAddr("fd00::8")}) {
		t.Fatalf("groupMembers = %v", got)
	}
	if got := groupMembers(nil); len(got) != 2 || got["groups4"] != nil || got["groups6"] != nil {
		t.Fatalf("groupMembers(nil) = %v, want both sets empty", got)
	}
}
