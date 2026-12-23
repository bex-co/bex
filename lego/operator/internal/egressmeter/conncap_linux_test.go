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
	"flag"
	"fmt"
	"maps"
	"math/bits"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/mdlayher/netlink"
	"golang.org/x/sys/unix"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/conncap.golden")

// describe renders a rule's expressions in nft's words, closely enough for a
// reader to check the rule set against ADR022 § Outbound connection caps.
func describe(exprs []expr.Any) string {
	var parts []string
	var loaded string // what register 1 holds, for the comparisons that follow
	for _, e := range exprs {
		switch e := e.(type) {
		case *expr.Meta:
			loaded = map[expr.MetaKey]string{expr.MetaKeyNFPROTO: "meta nfproto", expr.MetaKeyL4PROTO: "meta l4proto"}[e.Key]
			parts = append(parts, loaded)
		case *expr.Ct:
			loaded = map[expr.CtKey]string{expr.CtKeySTATE: "ct state", expr.CtKeySTATUS: "ct status"}[e.Key]
			parts = append(parts, loaded)
		case *expr.Payload:
			loaded = map[uint32]string{12: "ip saddr", 16: "ip daddr", 8: "ip6 saddr", 24: "ip6 daddr"}[e.Offset]
			if e.Base == expr.PayloadBaseTransportHeader && e.Offset == 13 {
				loaded = "tcp flags"
			}
			parts = append(parts, loaded)
		case *expr.Bitwise:
			named := map[string]map[string]string{
				"ct state": {
					string(binaryutil.NativeEndian.PutUint32(expr.CtStateBitNEW)):       "& new",
					string(binaryutil.NativeEndian.PutUint32(expr.CtStateBitUNTRACKED)): "& untracked",
				},
				"ct status": {string(binaryutil.NativeEndian.PutUint32(ipsConfirmed)): "& confirmed"},
				"tcp flags": {string([]byte{tcpFlagSYN | tcpFlagACK}): "& (syn | ack)"},
			}
			if name, ok := named[loaded][string(e.Mask)]; ok {
				parts = append(parts, name)
				continue
			}
			ones := 0
			for _, b := range e.Mask {
				ones += bits.OnesCount8(b)
			}
			parts = append(parts, fmt.Sprintf("/%d", ones))
		case *expr.Cmp:
			switch {
			case loaded == "meta nfproto":
				parts = append(parts, map[byte]string{unix.NFPROTO_IPV4: "ipv4", unix.NFPROTO_IPV6: "ipv6"}[e.Data[0]])
			case loaded == "meta l4proto":
				parts = append(parts, map[byte]string{unix.IPPROTO_TCP: "tcp"}[e.Data[0]])
			case len(e.Data) == 4 && (loaded == "ct state" || loaded == "ct status"):
				op := map[expr.CmpOp]string{expr.CmpOpEq: "==", expr.CmpOpNeq: "!="}[e.Op]
				parts = append(parts, fmt.Sprintf("%s %d", op, binaryutil.NativeEndian.Uint32(e.Data)))
			case loaded == "tcp flags":
				parts = append(parts, map[byte]string{tcpFlagSYN: "== syn"}[e.Data[0]])
			default:
				addr, _ := netip.AddrFromSlice(e.Data)
				parts = append(parts, addr.String())
			}
		case *expr.Dynset:
			op := map[uint32]string{unix.NFT_DYNSET_OP_ADD: "add", unix.NFT_DYNSET_OP_UPDATE: "update"}[e.Operation]
			switch stateful := e.Exprs[0].(type) {
			case *expr.Connlimit:
				over := ""
				if stateful.Flags&expr.NFT_CONNLIMIT_F_INV != 0 {
					over = "over "
				}
				parts = append(parts, fmt.Sprintf("%s @%s { %s ct count %s%d }", op, e.SetName, loaded, over, stateful.Count))
			case *expr.Counter:
				parts = append(parts, fmt.Sprintf("%s @%s { %s counter }", op, e.SetName, loaded))
			}
		case *expr.Lookup:
			parts = append(parts, loaded+" @"+e.SetName)
		case *expr.Objref:
			parts = append(parts, "counter name "+e.Name)
		case *expr.Reject:
			parts = append(parts, map[uint32]string{unix.NFT_REJECT_TCP_RST: "reject with tcp reset", unix.NFT_REJECT_ICMPX_UNREACH: "reject with icmpx admin-prohibited"}[e.Type])
		case *expr.Verdict:
			parts = append(parts, map[expr.VerdictKind]string{expr.VerdictAccept: "accept", expr.VerdictDrop: "drop", expr.VerdictReturn: "return", expr.VerdictJump: "jump " + e.Chain}[e.Kind])
		default:
			parts = append(parts, fmt.Sprintf("%T", e))
		}
	}
	return strings.Join(parts, " ")
}

func renderRuleset(excluded []netip.Prefix) string {
	rules := newConnCapRuleset().rules(excluded)
	var b strings.Builder
	for _, chain := range []string{"forward", "output", "prerouting", "joint", "opens", "public4", "public6", "refuse"} {
		fmt.Fprintf(&b, "chain %s\n", chain)
		for _, rule := range rules[chain] {
			fmt.Fprintf(&b, "  %s\n", describe(rule))
		}
	}
	return b.String()
}

// The rule set: only a new connection is counted, never one to the private
// network; every source is counted against every cap, and only a member of a
// cap's set is refused once over it, with a reset on forward and a drop on
// output. In prerouting a joint member's new connection to a public
// destination is refused, a tracked one reset and a brokered (untracked) SYN
// dropped, and a group sandbox's new connections are counted once each.
func TestConnCapRulesetMatchesGolden(t *testing.T) {
	excluded, err := parsePrefixes([]string{"10.244.0.0/16", "10.96.0.0/12", "203.0.113.7/32"})
	if err != nil {
		t.Fatal(err)
	}
	got := renderRuleset(excluded)
	path := filepath.Join("testdata", "conncap.golden")
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("rule set drifted from %s (go test -run TestConnCapRulesetMatchesGolden -update):\n%s", path, got)
	}
}

// recordingDial answers every netlink request as nftables would for a write
// and records each batch's message types, so a test can see what a sync sent.
type recordingDial struct {
	batches [][]string
}

func (r *recordingDial) dial() (*nftables.Conn, error) {
	var batch []string
	return nftables.New(nftables.WithTestDial(func(req []netlink.Message) ([]netlink.Message, error) {
		for _, msg := range req {
			switch msg.Header.Type {
			case unix.NFNL_MSG_BATCH_BEGIN:
				batch = make([]string, 0, len(req))
			case unix.NFNL_MSG_BATCH_END:
				r.batches = append(r.batches, batch)
			default:
				batch = append(batch, nftMessageName(msg.Header.Type&0xff))
			}
		}
		return req, nil
	}))
}

func nftMessageName(kind netlink.HeaderType) string {
	switch kind {
	case unix.NFT_MSG_NEWTABLE:
		return "table"
	case unix.NFT_MSG_DELTABLE:
		return "deltable"
	case unix.NFT_MSG_NEWCHAIN:
		return "chain"
	case unix.NFT_MSG_DELRULE:
		return "flushchain"
	case unix.NFT_MSG_NEWRULE:
		return "rule"
	case unix.NFT_MSG_NEWSET:
		return "set"
	case unix.NFT_MSG_NEWSETELEM:
		return "elements"
	case unix.NFT_MSG_DELSETELEM:
		return "flushset"
	case unix.NFT_MSG_NEWOBJ:
		return "counter"
	}
	return fmt.Sprintf("msg-%d", kind)
}

func count(batch []string, kind string) int {
	return len(slices.DeleteFunc(slices.Clone(batch), func(k string) bool { return k != kind }))
}

// A pass that changes nothing writes nothing; a new Pod rewrites only the
// member sets, never a rule or a counting set; a new node address rewrites
// the rules, never the counting sets' elements.
func TestConnCapperWritesOnlyWhatChanged(t *testing.T) {
	recorder := &recordingDial{}
	capper := &connCapper{dial: recorder.dial}
	excluded := make([]netip.Prefix, 0, 2)
	excluded = append(excluded, netip.MustParsePrefix("10.0.0.0/8"))
	caps := map[netip.Addr]uint32{netip.MustParseAddr("10.244.0.5"): ConnCapPaid}

	if err := capper.sync(caps, map[uint32]int{ConnCapPaid: 1}, nil, excluded); err != nil {
		t.Fatal(err)
	}
	if len(recorder.batches) != 2 {
		t.Fatalf("first sync sent %d batches, want the table then its members", len(recorder.batches))
	}
	table, members := recorder.batches[0], recorder.batches[1]
	// Per family: a member and a counting set per cap, and the groups,
	// joint and opens sets; a counter per cap and the joint one.
	if count(table, "set") != 4*len(connCaps)+6 || count(table, "counter") != len(connCaps)+1 || count(table, "chain") != 8 || count(table, "rule") == 0 {
		t.Fatalf("table batch = %v", table)
	}
	if count(table, "elements") != 0 || count(table, "deltable") != 0 {
		t.Fatalf("table batch wrote set elements or deleted the table: %v", table)
	}
	if count(members, "flushset") != 2*len(connCaps)+2 || count(members, "elements") != 1 || count(members, "rule") != 0 {
		t.Fatalf("member batch = %v", members)
	}

	if err := capper.sync(caps, map[uint32]int{ConnCapPaid: 1}, nil, excluded); err != nil {
		t.Fatal(err)
	}
	if len(recorder.batches) != 2 {
		t.Fatalf("an unchanged pass sent %v", recorder.batches[2:])
	}

	caps[netip.MustParseAddr("10.244.0.6")] = ConnCapFree
	if err := capper.sync(caps, map[uint32]int{ConnCapPaid: 1, ConnCapFree: 1}, nil, excluded); err != nil {
		t.Fatal(err)
	}
	if len(recorder.batches) != 3 || count(recorder.batches[2], "rule") != 0 || count(recorder.batches[2], "elements") != 2 {
		t.Fatalf("a new Pod sent %v", recorder.batches[2:])
	}
	if got := capper.pods(); got[ConnCapFree] != 1 || got[ConnCapPaid] != 1 || got[ConnCapSandboxAllowAll] != 0 {
		t.Fatalf("Pods per cap = %v", got)
	}

	excluded = append(excluded, netip.MustParsePrefix("203.0.113.7/32"))
	if err := capper.sync(caps, map[uint32]int{ConnCapPaid: 1, ConnCapFree: 1}, nil, excluded); err != nil {
		t.Fatal(err)
	}
	rewrite := recorder.batches[3:]
	if len(rewrite) != 2 || count(rewrite[0], "rule") == 0 || count(rewrite[0], "flushchain") != 8 || count(rewrite[0], "deltable") != 0 {
		t.Fatalf("a new excluded prefix sent %v", rewrite)
	}
}

// A group sandbox is written to the groups sets with its cap's; the joint set
// is written only when its members change, and again after the table is
// rewritten, which may have replaced it.
func TestConnCapperWritesTheJointSetOnlyWhenItChanges(t *testing.T) {
	recorder := &recordingDial{}
	capper := &connCapper{dial: recorder.dial}
	excluded := make([]netip.Prefix, 0, 2)
	excluded = append(excluded, netip.MustParsePrefix("10.0.0.0/8"))
	group := netip.MustParseAddr("10.244.0.7")
	caps := map[netip.Addr]uint32{group: ConnCapSandboxAllowAll}
	groups := []groupSandbox{{addrs: []netip.Addr{group}, cap: ConnCapSandboxAllowAll}}
	if err := capper.sync(caps, map[uint32]int{ConnCapSandboxAllowAll: 1}, groups, excluded); err != nil {
		t.Fatal(err)
	}
	if len(recorder.batches) != 2 || count(recorder.batches[1], "elements") != 2 {
		t.Fatalf("a group sandbox sent %v, want its cap's and the groups set's elements", recorder.batches[1:])
	}

	// Its first write, a write of the same members (none), a member joining
	// twice.
	for _, members := range [][]netip.Addr{nil, nil, {group}, {group}} {
		if err := capper.syncJoint(members); err != nil {
			t.Fatal(err)
		}
	}
	if joint := recorder.batches[2:]; len(joint) != 2 || count(joint[0], "flushset") != 2 || count(joint[1], "elements") != 1 || count(joint[1], "rule") != 0 {
		t.Fatalf("the joint writes sent %v, want one empty write and one member", joint)
	}

	if err := capper.sync(caps, map[uint32]int{ConnCapSandboxAllowAll: 1}, groups, append(excluded, netip.MustParsePrefix("203.0.113.7/32"))); err != nil {
		t.Fatal(err)
	}
	if err := capper.syncJoint([]netip.Addr{group}); err != nil {
		t.Fatal(err)
	}
	if len(recorder.batches) != 7 || count(recorder.batches[6], "elements") != 1 {
		t.Fatalf("after a table rewrite the joint set was not written again: %v", recorder.batches[4:])
	}
}

// inNewNetNS runs f with an nftables connection to a fresh network
// namespace, and a netlink socket opener for it, so the kernel test never
// touches the host's tables. It needs root (CAP_SYS_ADMIN and CAP_NET_ADMIN),
// which a developer's container or a privileged CI job has, and is skipped
// otherwise.
func inNewNetNS(t *testing.T, f func(dial func() (*nftables.Conn, error), socket func(protocol int) (int, error))) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root to create a network namespace")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	original, err := os.Open("/proc/thread-self/ns/net")
	if err != nil {
		t.Skipf("no network namespace support: %v", err)
	}
	defer func() { _ = original.Close() }()
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		t.Skipf("cannot create a network namespace: %v", err)
	}
	created, openErr := os.Open("/proc/thread-self/ns/net")
	if err := unix.Setns(int(original.Fd()), unix.CLONE_NEWNET); err != nil {
		t.Fatalf("return to the original network namespace: %v", err)
	}
	if openErr != nil {
		t.Fatal(openErr)
	}
	defer func() { _ = created.Close() }()
	socket := func(protocol int) (int, error) {
		// A socket belongs to the namespace it was opened in.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := unix.Setns(int(created.Fd()), unix.CLONE_NEWNET); err != nil {
			return -1, err
		}
		fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, protocol)
		if restore := unix.Setns(int(original.Fd()), unix.CLONE_NEWNET); restore != nil {
			t.Fatalf("return to the original network namespace: %v", restore)
		}
		return fd, err
	}
	f(func() (*nftables.Conn, error) { return nftables.New(nftables.WithNetNSFd(int(created.Fd()))) }, socket)
}

// Against the kernel: the table is created once and rewritten in place, its
// counting sets survive a rewrite, a release empties only the member sets,
// and remove deletes it.
func TestConnCapperProgramsTheKernel(t *testing.T) {
	inNewNetNS(t, func(dial func() (*nftables.Conn, error), _ func(int) (int, error)) {
		capper := &connCapper{dial: dial}
		excluded := make([]netip.Prefix, 0, 2)
		excluded = append(excluded, netip.MustParsePrefix("10.0.0.0/8"))
		caps := map[netip.Addr]uint32{
			netip.MustParseAddr("10.244.0.5"): ConnCapPaid,
			netip.MustParseAddr("fd00::5"):    ConnCapSandboxAllowList,
		}
		if err := capper.sync(caps, map[uint32]int{ConnCapPaid: 1, ConnCapSandboxAllowList: 1}, nil, excluded); err != nil {
			t.Fatal(err)
		}
		conn, err := dial()
		if err != nil {
			t.Fatal(err)
		}
		table := &nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable}
		members := func(name string) []string {
			set, err := conn.GetSetByName(table, name)
			if err != nil {
				t.Fatalf("set %s: %v", name, err)
			}
			elements, err := conn.GetSetElements(set)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]string, 0, len(elements))
			for _, element := range elements {
				addr, _ := netip.AddrFromSlice(element.Key)
				out = append(out, addr.String())
			}
			return out
		}
		if got := members("pods4_3000"); !slices.Equal(got, []string{"10.244.0.5"}) {
			t.Fatalf("pods4_3000 = %v", got)
		}
		if got := members("pods6_1024"); !slices.Equal(got, []string{"fd00::5"}) {
			t.Fatalf("pods6_1024 = %v", got)
		}
		rulesIn := func(chain string) int {
			rules, err := conn.GetRules(table, &nftables.Chain{Name: chain, Table: table})
			if err != nil {
				t.Fatal(err)
			}
			return len(rules)
		}
		forward := rulesIn("forward")
		if want := 3 + 2*len(connCaps); forward != want {
			t.Fatalf("forward has %d rules, want %d", forward, want)
		}

		// A second process on the node rewrites the rules in place.
		again := &connCapper{dial: dial}
		if err := again.sync(caps, nil, nil, append(excluded, netip.MustParsePrefix("203.0.113.0/24"))); err != nil {
			t.Fatal(err)
		}
		if rulesIn("forward") != forward || rulesIn("public4") != 2 {
			t.Fatalf("rewrite left forward %d and public4 %d rules", rulesIn("forward"), rulesIn("public4"))
		}
		refused, err := again.refused()
		if err != nil {
			t.Fatal(err)
		}
		if want := map[string]uint64{"800": 0, "3000": 0, "4096": 0, "1024": 0, "joint": 0}; !maps.Equal(refused, want) {
			t.Fatalf("refused = %v", refused)
		}

		if err := again.release(); err != nil {
			t.Fatal(err)
		}
		if got := members("pods4_3000"); len(got) != 0 {
			t.Fatalf("release left pods4_3000 = %v", got)
		}
		if _, err := conn.GetSetByName(table, "conns4_3000"); err != nil {
			t.Fatalf("release removed the counting set: %v", err)
		}

		if err := again.remove(); err != nil {
			t.Fatal(err)
		}
		tables, err := conn.ListTablesOfFamily(nftables.TableFamilyINet)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(tables, func(t *nftables.Table) bool { return t.Name == ConnCapTable }) {
			t.Fatal("remove left the table")
		}
		if err := again.remove(); err != nil {
			t.Fatalf("removing an absent table: %v", err)
		}
	})
}

// Against the kernel: the joint budget's sets and chains load, a group
// sandbox lands in groups4 and, at its budget, in joint4, the reader dumps
// the opens sets, and a release empties groups4 and joint4.
func TestConnCapperProgramsTheJointBudget(t *testing.T) {
	inNewNetNS(t, func(dial func() (*nftables.Conn, error), socket func(int) (int, error)) {
		capper := &connCapper{dial: dial}
		group := netip.MustParseAddr("10.244.0.7")
		groups := []groupSandbox{{addrs: []netip.Addr{group}, cap: ConnCapSandboxAllowAll}}
		caps := map[netip.Addr]uint32{group: ConnCapSandboxAllowAll}
		if err := capper.sync(caps, map[uint32]int{ConnCapSandboxAllowAll: 1}, groups, []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}); err != nil {
			t.Fatal(err)
		}
		if err := capper.syncJoint([]netip.Addr{group}); err != nil {
			t.Fatal(err)
		}
		conn, err := dial()
		if err != nil {
			t.Fatal(err)
		}
		table := &nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable}
		holds := func(name string) []netip.Addr {
			set, err := conn.GetSetByName(table, name)
			if err != nil {
				t.Fatalf("set %s: %v", name, err)
			}
			elements, err := conn.GetSetElements(set)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]netip.Addr, 0, len(elements))
			for _, element := range elements {
				addr, _ := netip.AddrFromSlice(element.Key)
				out = append(out, addr)
			}
			return out
		}
		for _, name := range []string{"groups4", "joint4"} {
			if got := holds(name); !slices.Equal(got, []netip.Addr{group}) {
				t.Fatalf("%s = %v, want %s", name, got, group)
			}
		}
		for chain, want := range map[string]int{"prerouting": 4, "joint": 4, "opens": 6} {
			rules, err := conn.GetRules(table, &nftables.Chain{Name: chain, Table: table})
			if err != nil || len(rules) != want {
				t.Fatalf("chain %s has %d rules (%v), want %d", chain, len(rules), err, want)
			}
		}
		reader := newJointReader()
		reader.socket = socket
		if opens, err := reader.opens(); err != nil || len(opens) != 0 {
			t.Fatalf("opens = %v, %v; want none read without error", opens, err)
		}
		if err := capper.release(); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"groups4", "joint4"} {
			if got := holds(name); len(got) != 0 {
				t.Fatalf("release left %s = %v", name, got)
			}
		}
	})
}
