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
// Pod addresses.
const connCapSetSize = 65535

func refusedCounterName(limit uint32) string {
	return "refused_" + strconv.FormatUint(uint64(limit), 10)
}
func countSetName(family string, limit uint32) string {
	return "conns" + family + "_" + strconv.FormatUint(uint64(limit), 10)
}

// connCapRuleset is the table's content but for its counting state: the
// chains' rules, which depend only on the excluded destinations, and the
// Pod addresses of each cap.
type connCapRuleset struct {
	table    *nftables.Table
	counters map[uint32]*nftables.CounterObj
	members  map[string]*nftables.Set // pods<4|6>_<cap>: the Pods held to cap
	counts   map[string]*nftables.Set // conns<4|6>_<cap>: open connections per source
	chains   map[string]*nftables.Chain
}

func newConnCapRuleset() *connCapRuleset {
	table := &nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable}
	rs := &connCapRuleset{
		table:    table,
		counters: map[uint32]*nftables.CounterObj{},
		members:  map[string]*nftables.Set{},
		counts:   map[string]*nftables.Set{},
		chains:   map[string]*nftables.Chain{},
	}
	for _, limit := range connCaps {
		rs.counters[limit] = &nftables.CounterObj{Table: table, Name: refusedCounterName(limit)}
		for _, family := range []string{"4", "6"} {
			keyType := nftables.TypeIPAddr
			if family == "6" {
				keyType = nftables.TypeIP6Addr
			}
			members := memberSetName(family, limit)
			rs.members[members] = &nftables.Set{Table: table, Name: members, KeyType: keyType}
			counts := countSetName(family, limit)
			rs.counts[counts] = &nftables.Set{Table: table, Name: counts, KeyType: keyType, Dynamic: true, Size: connCapSetSize}
		}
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
	for _, name := range []string{"public4", "public6", "refuse"} {
		rs.chains[name] = &nftables.Chain{Table: table, Name: name}
	}
	return rs
}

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
			append(matchFamily(unix.NFPROTO_IPV4), &expr.Verdict{Kind: expr.VerdictJump, Chain: "public4"}),
			append(matchFamily(unix.NFPROTO_IPV6), &expr.Verdict{Kind: expr.VerdictJump, Chain: "public6"}),
		)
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
	return out
}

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

	mu          sync.Mutex
	ruleset     *connCapRuleset
	excludedKey string
	applied     map[string][]netip.Addr
	podsPerCap  map[uint32]int
}

func newConnCapper() *connCapper {
	return &connCapper{dial: func() (*nftables.Conn, error) { return nftables.New() }}
}

// sync makes the table hold caps (Pod address → cap), for podsPerCap Pods,
// with excluded as the uncounted destinations. It writes the chains only when
// the table is new to this process or excluded changed, and the member sets
// only when they changed; the counting sets are never rewritten.
func (c *connCapper) sync(caps map[netip.Addr]uint32, podsPerCap map[uint32]int, excluded []netip.Prefix) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := prefixesKey(excluded)
	if c.ruleset == nil || key != c.excludedKey {
		if err := c.ensure(excluded); err != nil {
			c.ruleset, c.applied = nil, nil
			return err
		}
		c.excludedKey, c.applied = key, nil
	}
	desired := connCapMembers(caps)
	if c.applied != nil && maps.EqualFunc(desired, c.applied, slices.Equal) {
		c.podsPerCap = podsPerCap
		return nil
	}
	conn, err := c.dial()
	if err != nil {
		return err
	}
	for name, addrs := range desired {
		set := c.ruleset.members[name]
		conn.FlushSet(set)
		if len(addrs) > 0 {
			elements := make([]nftables.SetElement, 0, len(addrs))
			for _, addr := range addrs {
				elements = append(elements, nftables.SetElement{Key: addr.AsSlice()})
			}
			if err := conn.SetAddElements(set, elements); err != nil {
				return err
			}
		}
	}
	if err := conn.Flush(); err != nil {
		c.applied = nil
		return fmt.Errorf("write connection cap members: %w", err)
	}
	c.applied, c.podsPerCap = desired, podsPerCap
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
	for _, limit := range connCaps {
		conn.AddObj(rs.counters[limit])
	}
	for _, sets := range []map[string]*nftables.Set{rs.members, rs.counts} {
		for _, name := range slices.Sorted(maps.Keys(sets)) {
			if err := conn.AddSet(sets[name], nil); err != nil {
				return err
			}
		}
	}
	// Regular chains first, so the base chains' jumps resolve.
	for _, name := range []string{"public4", "public6", "refuse", "forward", "output"} {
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
	c.applied = nil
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
	c.ruleset, c.applied, c.podsPerCap = nil, nil, nil
	conn.DelTable(&nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable})
	if err := conn.Flush(); err != nil && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return nil
}

// refused reads how many new-connection packets each cap refused.
func (c *connCapper) refused() (map[uint32]uint64, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	objects, err := conn.GetNamedObjects(&nftables.Table{Family: nftables.TableFamilyINet, Name: ConnCapTable})
	if err != nil {
		return nil, err
	}
	byName := make(map[string]uint32, len(connCaps))
	for _, limit := range connCaps {
		byName[refusedCounterName(limit)] = limit
	}
	out := map[uint32]uint64{}
	for _, object := range objects {
		named, ok := object.(*nftables.NamedObj)
		if !ok {
			continue
		}
		limit, known := byName[named.Name]
		if counter, isCounter := named.Obj.(*expr.Counter); known && isCounter {
			out[limit] = counter.Packets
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
