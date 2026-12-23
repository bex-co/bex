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
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"sync"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

// connCapSetSize bounds each per-source counting set; a node has far fewer
// Pod addresses. opensSetSize bounds the opens sets, which the meter reads
// every jointTick: the kernel sizes a set's hash table by it, and a dump
// walks the whole table. A node's group sandboxes take their addresses from
// its Pod CIDR (a /24 on production).
const (
	connCapSetSize = 65535
	opensSetSize   = 1024
)

func refusedCounterNameFor(label string) string { return "refused_" + label }

func refusedCounterName(limit uint32) string {
	return refusedCounterNameFor(strconv.FormatUint(uint64(limit), 10))
}

// The joint budget's objects (joint.go): the group sandboxes, the ones held
// to their joint cap now, each group sandbox's new connections, and the
// joint refusals' counter.
var refusedJointCounter = refusedCounterNameFor(jointCapLabel)

const jointPriority = -180

func groupsSetName(family string) string { return "groups" + family }
func jointSetName(family string) string  { return "joint" + family }
func opensSetName(family string) string  { return "opens" + family }
func countSetName(family string, limit uint32) string {
	return "conns" + family + "_" + strconv.FormatUint(uint64(limit), 10)
}

// connCapRuleset is the table's content but for its counting state: the
// chains' rules, which depend only on the excluded destinations, and the
// Pod addresses of each cap.
type connCapRuleset struct {
	table    *nftables.Table
	counters map[string]*nftables.CounterObj // by counter name
	// members holds the sets the meter writes: pods<4|6>_<cap>, the Pods held
	// to cap; groups<4|6>, the group sandboxes; joint<4|6>, the group
	// sandboxes at their joint cap.
	members map[string]*nftables.Set
	counts  map[string]*nftables.Set // conns<4|6>_<cap>: open connections per source
	opens   map[string]*nftables.Set // opens<4|6>: new connections per group sandbox
	chains  map[string]*nftables.Chain
}

func newConnCapRuleset() *connCapRuleset {
	table := &nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable}
	rs := &connCapRuleset{
		table:    table,
		counters: map[string]*nftables.CounterObj{},
		members:  map[string]*nftables.Set{},
		counts:   map[string]*nftables.Set{},
		opens:    map[string]*nftables.Set{},
		chains:   map[string]*nftables.Chain{},
	}
	keyType := func(family string) nftables.SetDatatype {
		if family == "6" {
			return nftables.TypeIP6Addr
		}
		return nftables.TypeIPAddr
	}
	for _, limit := range connCaps {
		name := refusedCounterName(limit)
		rs.counters[name] = &nftables.CounterObj{Table: table, Name: name}
		for _, family := range []string{"4", "6"} {
			members := memberSetName(family, limit)
			rs.members[members] = &nftables.Set{Table: table, Name: members, KeyType: keyType(family)}
			counts := countSetName(family, limit)
			rs.counts[counts] = &nftables.Set{Table: table, Name: counts, KeyType: keyType(family), Dynamic: true, Size: connCapSetSize}
		}
	}
	rs.counters[refusedJointCounter] = &nftables.CounterObj{Table: table, Name: refusedJointCounter}
	for _, family := range []string{"4", "6"} {
		for _, name := range []string{groupsSetName(family), jointSetName(family)} {
			rs.members[name] = &nftables.Set{Table: table, Name: name, KeyType: keyType(family)}
		}
		opens := opensSetName(family)
		rs.opens[opens] = &nftables.Set{Table: table, Name: opens, KeyType: keyType(family), Dynamic: true, Size: opensSetSize}
	}
	accept := nftables.ChainPolicyAccept
	base := func(name string, hook *nftables.ChainHook) *nftables.Chain {
		return &nftables.Chain{Table: table, Name: name, Type: nftables.ChainTypeFilter, Hooknum: hook, Priority: nftables.ChainPriorityFilter, Policy: &accept}
	}
	// forward sees a Pod's own connections, routed through the host
	// (bpf.hostLegacyRouting). output sees those Cilium's Envoy opens from the
	// Pod's address after checking an allow-list sandbox's SNI.
	rs.chains["forward"] = base("forward", nftables.ChainHookForward)
	rs.chains["output"] = base("output", nftables.ChainHookOutput)
	// prerouting runs after conntrack (-200) and before Cilium's TPROXY in
	// mangle (-150), so it sees a group sandbox's brokered 443 before Envoy
	// accepts it, untracked, and its other new connections already tracked.
	rs.chains["prerouting"] = base("prerouting", nftables.ChainHookPrerouting)
	rs.chains["prerouting"].Priority = nftables.ChainPriorityRef(jointPriority)
	for _, name := range connCapRegularChains {
		rs.chains[name] = &nftables.Chain{Table: table, Name: name}
	}
	return rs
}

// connCapRegularChains are the table's regular chains, written before the
// base chains so their jumps resolve.
var connCapRegularChains = []string{"public4", "public6", "refuse", "joint", "opens"}

// rules renders every chain's rules. Each new connection a host hook sees is
// counted against its source address in every cap's counting set, a
// connection to an excluded (private) destination excepted; the count is the
// kernel's conntrack (nf_conncount), so a closed connection stops counting.
// Only a source in a cap's member set is refused once its count passes that
// cap. Counting does not depend on membership, so a Pod that moves to another
// cap, or a meter restart that empties the member sets, keeps every count.
func (rs *connCapRuleset) rules(excluded []netip.Prefix) map[string][][]expr.Any {
	out := map[string][][]expr.Any{}
	for _, prefix := range minimalPrefixes(excluded) {
		chain := "public4"
		if prefix.Addr().Is6() {
			chain = "public6"
		}
		out[chain] = append(out[chain], append(matchDestination(prefix), &expr.Verdict{Kind: expr.VerdictAccept}))
	}
	// A refused TCP connection is reset, so its client fails at once; any
	// other flow is answered administratively prohibited.
	out["refuse"] = [][]expr.Any{
		{
			&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1},
			&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_TCP}},
			&expr.Reject{Type: unix.NFT_REJECT_TCP_RST},
		},
		{&expr.Reject{Type: unix.NFT_REJECT_ICMPX_UNREACH, Code: unix.NFT_REJECT_ICMPX_ADMIN_PROHIBITED}},
	}
	for _, hook := range []string{"forward", "output"} {
		// A connection Envoy opens is the host's own: a reset would be
		// addressed to the Pod, not to Envoy's socket, so output drops it and
		// Envoy closes the Pod's connection when its connect times out.
		refuse := &expr.Verdict{Kind: expr.VerdictJump, Chain: "refuse"}
		if hook == "output" {
			refuse = &expr.Verdict{Kind: expr.VerdictDrop}
		}
		rules := make([][]expr.Any, 0, 3+2*len(connCaps))
		rules = append(rules,
			[]expr.Any{
				&expr.Ct{Register: 1, Key: expr.CtKeySTATE},
				&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4,
					Mask: binaryutil.NativeEndian.PutUint32(expr.CtStateBitNEW), Xor: binaryutil.NativeEndian.PutUint32(0)},
				&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: binaryutil.NativeEndian.PutUint32(0)},
				&expr.Verdict{Kind: expr.VerdictReturn},
			},
		)
		rules = append(rules, publicJumps()...)
		for _, family := range []string{"4", "6"} {
			for _, limit := range connCaps {
				counts, members := rs.counts[countSetName(family, limit)], rs.members[memberSetName(family, limit)]
				rule := append(matchFamily(familyProto(family)), loadSource(family),
					&expr.Dynset{SrcRegKey: 1, SetName: counts.Name, SetID: counts.ID, Operation: unix.NFT_DYNSET_OP_ADD,
						Exprs: []expr.Any{&expr.Connlimit{Count: limit, Flags: expr.NFT_CONNLIMIT_F_INV}}},
					&expr.Lookup{SourceRegister: 1, SetName: members.Name, SetID: members.ID},
					&expr.Objref{Type: int(nftables.ObjTypeCounter), Name: refusedCounterName(limit)},
					refuse)
				rules = append(rules, rule)
			}
		}
		out[hook] = rules
	}
	rs.jointRules(out)
	return out
}

// jointRules renders the joint budget's chains (joint.go). prerouting sends a
// joint member's packets to joint and a group sandbox's to opens. joint
// refuses a new connection to a public destination: a tracked one is reset,
// as in forward; a brokered SYN, which conntrack does not track, is dropped,
// because a reset sent from here never reaches the sandbox (Cilium's
// datapath claims replies on a connection it redirected to its proxy), so
// the client's connect times out. opens counts each group sandbox's new
// connections to public destinations, a tracked one once at its first packet
// (its conntrack entry is not yet confirmed) and a brokered one per SYN.
func (rs *connCapRuleset) jointRules(out map[string][][]expr.Any) {
	for _, family := range []string{"4", "6"} {
		for _, to := range []struct{ set, chain string }{{jointSetName(family), "joint"}, {groupsSetName(family), "opens"}} {
			set := rs.members[to.set]
			out["prerouting"] = append(out["prerouting"], append(matchFamily(familyProto(family)), loadSource(family),
				&expr.Lookup{SourceRegister: 1, SetName: set.Name, SetID: set.ID},
				&expr.Verdict{Kind: expr.VerdictJump, Chain: to.chain}))
		}
	}
	refused := &expr.Objref{Type: int(nftables.ObjTypeCounter), Name: refusedJointCounter}
	out["joint"] = append(publicJumps(),
		append(ctState(expr.CtStateBitNEW), refused, &expr.Verdict{Kind: expr.VerdictJump, Chain: "refuse"}),
		append(append(ctState(expr.CtStateBitUNTRACKED), tcpSYN()...), refused, &expr.Verdict{Kind: expr.VerdictDrop}),
	)
	out["opens"] = publicJumps()
	for _, first := range [][]expr.Any{
		append(ctState(expr.CtStateBitNEW), ctUnconfirmed()...),
		append(ctState(expr.CtStateBitUNTRACKED), tcpSYN()...),
	} {
		for _, family := range []string{"4", "6"} {
			opens := rs.opens[opensSetName(family)]
			out["opens"] = append(out["opens"], append(append(slices.Clone(first), matchFamily(familyProto(family))...), loadSource(family),
				&expr.Dynset{SrcRegKey: 1, SetName: opens.Name, SetID: opens.ID, Operation: unix.NFT_DYNSET_OP_UPDATE,
					Exprs: []expr.Any{&expr.Counter{}}}))
		}
	}
}

// publicJumps sends a packet to the chain that accepts it at once when its
// destination is in the private network.
func publicJumps() [][]expr.Any {
	return [][]expr.Any{
		append(matchFamily(unix.NFPROTO_IPV4), &expr.Verdict{Kind: expr.VerdictJump, Chain: "public4"}),
		append(matchFamily(unix.NFPROTO_IPV6), &expr.Verdict{Kind: expr.VerdictJump, Chain: "public6"}),
	}
}

// ctState matches a packet whose conntrack state has bit.
func ctState(bit uint32) []expr.Any {
	return []expr.Any{
		&expr.Ct{Register: 1, Key: expr.CtKeySTATE},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4,
			Mask: binaryutil.NativeEndian.PutUint32(bit), Xor: binaryutil.NativeEndian.PutUint32(0)},
		&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: binaryutil.NativeEndian.PutUint32(0)},
	}
}

// ctUnconfirmed matches a connection's first packet: conntrack confirms its
// entry once that packet leaves the stack, so a retransmission of it is not
// counted again.
func ctUnconfirmed() []expr.Any {
	return []expr.Any{
		&expr.Ct{Register: 1, Key: expr.CtKeySTATUS},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4,
			Mask: binaryutil.NativeEndian.PutUint32(ipsConfirmed), Xor: binaryutil.NativeEndian.PutUint32(0)},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: binaryutil.NativeEndian.PutUint32(0)},
	}
}

// tcpSYN matches a TCP packet with SYN set and ACK clear: a connection's
// first packet, or its retransmission.
func tcpSYN() []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{unix.IPPROTO_TCP}},
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 13, Len: 1},
		&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 1, Mask: []byte{tcpFlagSYN | tcpFlagACK}, Xor: []byte{0}},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{tcpFlagSYN}},
	}
}

const (
	tcpFlagSYN   = 0x02
	tcpFlagACK   = 0x10
	ipsConfirmed = 1 << 3 // IPS_CONFIRMED, linux/netfilter/nf_conntrack_common.h
)

func familyProto(family string) byte {
	if family == "6" {
		return unix.NFPROTO_IPV6
	}
	return unix.NFPROTO_IPV4
}

func matchFamily(proto byte) []expr.Any {
	return []expr.Any{
		&expr.Meta{Key: expr.MetaKeyNFPROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{proto}},
	}
}

// loadSource loads the IPv4 or IPv6 source address into register 1.
func loadSource(family string) expr.Any {
	if family == "6" {
		return &expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: 8, Len: 16}
	}
	return &expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: 12, Len: 4}
}

// matchDestination matches a destination address inside prefix. It checks
// the family again, as nft itself would, so `nft list` prints the rule as
// `ip daddr <prefix>`.
func matchDestination(prefix netip.Prefix) []expr.Any {
	proto, offset, length := byte(unix.NFPROTO_IPV4), uint32(16), uint32(4)
	if prefix.Addr().Is6() {
		proto, offset, length = unix.NFPROTO_IPV6, 24, 16
	}
	out := append(matchFamily(proto), &expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: offset, Len: length})
	if prefix.Bits() < prefix.Addr().BitLen() {
		mask := make([]byte, length)
		for i := range prefix.Bits() {
			mask[i/8] |= 0x80 >> (i % 8)
		}
		out = append(out, &expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: length, Mask: mask, Xor: make([]byte, length)})
	}
	return append(out, &expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: prefix.Masked().Addr().AsSlice()})
}

// connCapper programs the node's table. Its failures never touch byte
// metering: they show on their own metrics.
type connCapper struct {
	dial func() (*nftables.Conn, error)

	mu           sync.Mutex
	ruleset      *connCapRuleset
	excludedKey  string
	applied      map[string][]netip.Addr
	appliedJoint []netip.Addr // the joint set as written, while jointWritten
	jointWritten bool
	podsPerCap   map[uint32]int
}

func newConnCapper() *connCapper {
	return &connCapper{dial: func() (*nftables.Conn, error) { return nftables.New() }}
}

// sync makes the table hold caps (Pod address → cap), for podsPerCap Pods,
// and groups as the group sandboxes, with excluded as the uncounted
// destinations. It writes the chains only when the table is new to this
// process or excluded changed, and the member sets only when they changed;
// the counting sets are never rewritten. The joint set is syncJoint's.
func (c *connCapper) sync(caps map[netip.Addr]uint32, podsPerCap map[uint32]int, groups []groupSandbox, excluded []netip.Prefix) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := prefixesKey(excluded)
	if c.ruleset == nil || key != c.excludedKey {
		if err := c.ensure(excluded); err != nil {
			c.ruleset, c.applied, c.jointWritten = nil, nil, false
			return err
		}
		c.excludedKey, c.applied, c.jointWritten = key, nil, false
	}
	desired := connCapMembers(caps)
	maps.Copy(desired, groupMembers(groups))
	if c.applied != nil && maps.EqualFunc(desired, c.applied, slices.Equal) {
		c.podsPerCap = podsPerCap
		return nil
	}
	conn, err := c.dial()
	if err != nil {
		return err
	}
	for name, addrs := range desired {
		if err := replaceElements(conn, c.ruleset.members[name], addrs); err != nil {
			return err
		}
	}
	if err := conn.Flush(); err != nil {
		c.applied = nil
		return fmt.Errorf("write connection cap members: %w", err)
	}
	c.applied, c.podsPerCap = desired, podsPerCap
	return nil
}

// replaceElements queues set's elements to become addrs.
func replaceElements(conn *nftables.Conn, set *nftables.Set, addrs []netip.Addr) error {
	conn.FlushSet(set)
	if len(addrs) == 0 {
		return nil
	}
	elements := make([]nftables.SetElement, 0, len(addrs))
	for _, addr := range addrs {
		elements = append(elements, nftables.SetElement{Key: addr.AsSlice()})
	}
	return conn.SetAddElements(set, elements)
}

// syncJoint makes the joint sets hold members (joint.go), writing only a
// change. Before the table exists it can only hold none.
func (c *connCapper) syncJoint(members []netip.Addr) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jointWritten && slices.Equal(members, c.appliedJoint) {
		return nil
	}
	if c.ruleset == nil {
		if len(members) == 0 {
			return nil
		}
		return errors.New("connection cap table not written yet")
	}
	conn, err := c.dial()
	if err != nil {
		return err
	}
	for family, addrs := range splitFamilies(members) {
		if err := replaceElements(conn, c.ruleset.members[jointSetName(family)], addrs); err != nil {
			return err
		}
	}
	if err := conn.Flush(); err != nil {
		c.jointWritten = false
		return fmt.Errorf("write joint connection budget: %w", err)
	}
	c.appliedJoint, c.jointWritten = slices.Clone(members), true
	return nil
}

// ensure creates the table, its counters, sets and chains when missing and
// rewrites the chains' rules, in one transaction. A table an older meter
// left with other set definitions is replaced, which forgets its counts once.
func (c *connCapper) ensure(excluded []netip.Prefix) error {
	err := c.write(excluded, false)
	if err == nil {
		return nil
	}
	if replaceErr := c.write(excluded, true); replaceErr != nil {
		return fmt.Errorf("write connection cap table: %w (replacing it: %w)", err, replaceErr)
	}
	return nil
}

func (c *connCapper) write(excluded []netip.Prefix, replace bool) error {
	conn, err := c.dial()
	if err != nil {
		return err
	}
	rs := newConnCapRuleset()
	if replace {
		conn.AddTable(rs.table)
		conn.DelTable(rs.table)
	}
	conn.AddTable(rs.table)
	for _, name := range slices.Sorted(maps.Keys(rs.counters)) {
		conn.AddObj(rs.counters[name])
	}
	for _, sets := range []map[string]*nftables.Set{rs.members, rs.counts, rs.opens} {
		for _, name := range slices.Sorted(maps.Keys(sets)) {
			if err := conn.AddSet(sets[name], nil); err != nil {
				return err
			}
		}
	}
	// Regular chains first, so the base chains' jumps resolve.
	for _, name := range append(slices.Clone(connCapRegularChains), "forward", "output", "prerouting") {
		conn.AddChain(rs.chains[name])
		conn.FlushChain(rs.chains[name])
	}
	for name, rules := range rs.rules(excluded) {
		for _, exprs := range rules {
			conn.AddRule(&nftables.Rule{Table: rs.table, Chain: rs.chains[name], Exprs: exprs})
		}
	}
	if err := conn.Flush(); err != nil {
		return err
	}
	c.ruleset = rs
	return nil
}

// release empties the member sets, so nothing is refused while no meter
// keeps them current, and keeps the counts for the next meter on this node.
func (c *connCapper) release() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ruleset == nil {
		return nil
	}
	conn, err := c.dial()
	if err != nil {
		return err
	}
	for _, set := range c.ruleset.members {
		conn.FlushSet(set)
	}
	c.applied, c.jointWritten = nil, false
	return conn.Flush()
}

// remove deletes the table, for a node whose meter runs with the caps off.
func (c *connCapper) remove() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	conn, err := c.dial()
	if err != nil {
		return err
	}
	c.ruleset, c.applied, c.podsPerCap, c.jointWritten = nil, nil, nil, false
	conn.DelTable(&nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable})
	if err := conn.Flush(); err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return nil
}

// refused reads how many new-connection packets each cap refused, by the
// metric's cap label: the cap's number, or "joint" for the joint budget.
func (c *connCapper) refused() (map[string]uint64, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	objects, err := conn.GetNamedObjects(&nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable})
	if err != nil {
		return nil, err
	}
	byName := make(map[string]string, len(connCaps)+1)
	for _, label := range connCapLabels() {
		byName[refusedCounterNameFor(label)] = label
	}
	out := map[string]uint64{}
	for _, object := range objects {
		named, ok := object.(*nftables.NamedObj)
		if !ok {
			continue
		}
		label, known := byName[named.Name]
		if counter, isCounter := named.Obj.(*expr.Counter); known && isCounter {
			out[label] = counter.Packets
		}
	}
	if len(out) == 0 {
		return nil, errors.New("connection cap counters unavailable")
	}
	return out, nil
}

// pods is how many Pods each cap holds, as last written. The map is replaced,
// never changed, so the caller may read it unlocked.
func (c *connCapper) pods() map[uint32]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.podsPerCap
}
