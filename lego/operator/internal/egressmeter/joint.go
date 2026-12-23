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
	"bytes"
	"encoding/binary"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// A group sandbox's joint budget (w41/m10, ADR022 § Outbound connection
// caps). Render counts every connection of a sandbox against one number. On
// bex a group sandbox's TCP 443 goes through the credential broker, which the
// node's conntrack never sees (Cilium marks traffic to its proxy NOTRACK), so
// the table's per-source count and the broker's own cap each see one leg.
//
// A full read counts both legs on the node: the brokered one as
// cilium-envoy's sockets whose peer is the sandbox, the tracked one as the
// sandbox's conntrack entries. It walks two kernel tables, so it runs only
// when needed. The table counts each group sandbox's new connections
// (opens4/opens6), which costs a read of one small set every jointTick. The
// open connections at the last full read plus the new ones since bound the
// sandbox's count from above; while that bound reaches the cap the sandbox
// is in the joint set, which refuses its next connection on every port.
//
// A full read runs when a sandbox not in the set reaches its bound, or has an
// address no read has counted, at most every jointReadMinGap; every
// jointMemberReadEvery while a sandbox is in the set, so one that closed some
// leaves it (Render says a closed connection "might continue to count toward
// this limit for a few minutes"); and every jointRefreshEvery regardless. So
// a burst passes the cap by what it opens in one tick, and a sandbox opening
// thousands a second near its cap can be refused a little early, which is
// Render's "some attempts might time out even before the sandbox reaches its
// … limit". Each leg's own exact bound stays.
const (
	jointTick            = 50 * time.Millisecond
	jointReadMinGap      = 250 * time.Millisecond
	jointMemberReadEvery = time.Second
	jointRefreshEvery    = 10 * time.Second
)

// groupSandbox is one sandbox Pod in a sandbox group: its addresses and its
// cap, the posture's number.
type groupSandbox struct {
	addrs []netip.Addr
	cap   uint32
}

// jointCounts is one full read of a node's group sandboxes: open connections
// per sandbox address, through the broker and tracked by conntrack.
type jointCounts struct {
	brokered map[netip.Addr]int
	tracked  map[netip.Addr]int
}

// jointBudget keeps the node's joint set current from the meter's last pass.
type jointBudget struct {
	// read is the full read, opens the new connections each group sandbox
	// address has started since the table was made, and write sets the joint
	// set's addresses. Without read and opens (BEX_EGRESS_JOINT_BUDGET=off)
	// the joint set is kept empty.
	read  func(groups []groupSandbox, excluded []netip.Prefix) (jointCounts, error)
	opens func() (map[netip.Addr]uint64, error)
	write func(members []netip.Addr) error

	mu       sync.Mutex
	groups   []groupSandbox
	excluded []netip.Prefix

	// The loop's own state, touched only by step.
	base      map[netip.Addr]int    // open connections at the last full read
	baseOpens map[netip.Addr]uint64 // opens sampled just before it
	members   []netip.Addr          // the joint set as last written, sorted
	lastRead  time.Time
	lastOK    time.Time // last step that read what it needed

	groupCount  atomic.Int64 // group sandboxes on the node, as last observed
	pods        atomic.Int64 // group sandboxes in the joint set
	readSeconds atomic.Int64 // the last full read's duration, in nanoseconds
}

// observe takes a pass's group sandboxes and private network.
func (j *jointBudget) observe(groups []groupSandbox, excluded []netip.Prefix) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.groups, j.excluded = groups, excluded
	if j.read != nil {
		j.groupCount.Store(int64(len(groups)))
	}
}

// step runs one tick at now. The joint set is written from the bound before
// any full read, so a burst is refused while the read walks the kernel's
// tables, then written again from what the read found. A read that fails
// keeps the joint set as it was for jointMemberReadEvery after the last good
// tick, then empties it: the budget fails open, as the caps do.
func (j *jointBudget) step(now time.Time) error {
	j.mu.Lock()
	groups, excluded := j.groups, j.excluded
	j.mu.Unlock()
	err := j.tick(now, groups, excluded)
	if err != nil && now.Sub(j.lastOK) > jointMemberReadEvery {
		_ = j.commit(nil, 0)
	}
	if err == nil {
		j.lastOK = now
	}
	return err
}

func (j *jointBudget) tick(now time.Time, groups []groupSandbox, excluded []netip.Prefix) error {
	if len(groups) == 0 || j.read == nil {
		j.base, j.baseOpens = nil, nil
		return j.commit(nil, 0)
	}
	opens, err := j.opens()
	if err != nil {
		return err
	}
	crossing, unread, held := false, false, false
	for _, group := range groups {
		for _, addr := range group.addrs {
			// A counter below its sample means the table was made again.
			if _, read := j.base[addr]; !read || opens[addr] < j.baseOpens[addr] {
				unread = true
			}
		}
		if _, member := slices.BinarySearchFunc(j.members, group.addrs[0], netip.Addr.Compare); member {
			held = true
		} else if j.bound(group, opens) >= int(group.cap) {
			crossing = true
		}
	}
	if err := j.commit(j.boundMembers(groups, opens)); err != nil {
		return err
	}
	since := now.Sub(j.lastRead)
	due := since >= jointRefreshEvery || (held && since >= jointMemberReadEvery) || ((crossing || unread) && since >= jointReadMinGap)
	if !due {
		return nil
	}
	start := time.Now()
	counts, err := j.read(groups, excluded)
	if err != nil {
		return err
	}
	j.readSeconds.Store(int64(time.Since(start)))
	j.base = map[netip.Addr]int{}
	for _, group := range groups {
		for _, addr := range group.addrs {
			j.base[addr] = counts.brokered[addr] + counts.tracked[addr]
		}
	}
	j.baseOpens, j.lastRead = opens, now
	return j.commit(j.boundMembers(groups, opens))
}

// boundMembers lists, sorted, the addresses of every group sandbox whose
// bound reaches its cap, and how many sandboxes that is.
func (j *jointBudget) boundMembers(groups []groupSandbox, opens map[netip.Addr]uint64) ([]netip.Addr, int) {
	var members []netip.Addr
	pods := 0
	for _, group := range groups {
		if j.bound(group, opens) >= int(group.cap) {
			members = append(members, group.addrs...)
			pods++
		}
	}
	slices.SortFunc(members, netip.Addr.Compare)
	return members, pods
}

// commit writes the joint set when it changed.
func (j *jointBudget) commit(members []netip.Addr, pods int) error {
	if err := j.write(members); err != nil {
		return err
	}
	j.members = members
	j.pods.Store(int64(pods))
	return nil
}

// bound is an upper bound on group's open connections: those the last full
// read found plus every new one started since. A counter below its sample
// (the table was made again) counts from zero.
func (j *jointBudget) bound(group groupSandbox, opens map[netip.Addr]uint64) int {
	total := 0
	for _, addr := range group.addrs {
		started := opens[addr]
		if before := j.baseOpens[addr]; started >= before {
			started -= before
		}
		total += j.base[addr] + int(started)
	}
	return total
}

// excludedAddr reports whether addr is in the private network.
func excludedAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	return slices.ContainsFunc(prefixes, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
}

// Linux's numbers, which the parsers below read on any build.
const (
	linuxAFInet  = 2
	linuxAFInet6 = 10

	// TCP socket states (include/net/tcp_states.h).
	tcpTimeWait = 6
	tcpClose    = 7
	tcpListen   = 10

	// conntrack's TCP states (nf_conntrack_tcp.h).
	ctTCPTimeWait = 7
	ctTCPClose    = 8

	// ctnetlink attributes (linux/netfilter/nfnetlink_conntrack.h).
	ctaTupleOrig        = 1
	ctaProtoinfo        = 4
	ctaTupleIP          = 1
	ctaTupleProto       = 2
	ctaIPv4Src          = 1
	ctaIPv4Dst          = 2
	ctaIPv6Src          = 3
	ctaIPv6Dst          = 4
	ctaProtoNum         = 1
	ctaProtoinfoTCP     = 1
	ctaProtoinfoTCPStat = 1

	unixIPProtoTCP = 6
	inetDiagMsgLen = 72 // sizeof(struct inet_diag_msg)

	// nf_tables set element dumps (linux/netfilter/nf_tables.h).
	nftaSetElemListTable    = 1
	nftaSetElemListSet      = 2
	nftaSetElemListElements = 3
	nftaListElem            = 1
	nftaSetElemKey          = 1
	nftaSetElemExpr         = 7
	nftaSetElemExpressions  = 11
	nftaDataValue           = 1
	nftaExprName            = 1
	nftaExprData            = 2
	nftaCounterPackets      = 2
	brokeredPort            = 443
)

// brokeredSocket reads one sock_diag reply (struct inet_diag_msg): whether it
// is a socket cilium-envoy accepted for a group sandbox's brokered 443, and
// that sandbox's address. Cilium hands the connection to Envoy transparently,
// so the socket's local address is the sandbox's original destination, on
// port 443, and its peer is the sandbox. A connection Cilium did not redirect
// has no such socket on the node; kubelet's probes have a node address as
// their local one. A closed socket no longer counts, as conntrack stops
// counting a closed connection.
func brokeredSocket(msg []byte, peers map[netip.Addr]bool, excluded []netip.Prefix) (netip.Addr, bool) {
	if len(msg) < inetDiagMsgLen {
		return netip.Addr{}, false
	}
	switch msg[1] {
	case tcpTimeWait, tcpClose, tcpListen:
		return netip.Addr{}, false
	}
	if binary.BigEndian.Uint16(msg[4:6]) != brokeredPort {
		return netip.Addr{}, false
	}
	var local, peer netip.Addr
	switch msg[0] {
	case linuxAFInet:
		local, peer = netip.AddrFrom4([4]byte(msg[8:12])), netip.AddrFrom4([4]byte(msg[24:28]))
	case linuxAFInet6:
		local, peer = netip.AddrFrom16([16]byte(msg[8:24])).Unmap(), netip.AddrFrom16([16]byte(msg[24:40])).Unmap()
	default:
		return netip.Addr{}, false
	}
	if !peers[peer] || excludedAddr(excluded, local) {
		return netip.Addr{}, false
	}
	return peer, true
}

// trackedFlow reads one ctnetlink reply (after its nfgenmsg header): the
// flow's original source, and whether the table's per-source count counts it,
// that is whether it goes to a public destination and, for TCP, is not yet in
// TIME_WAIT or CLOSE, which nf_conncount skips.
func trackedFlow(attrs []byte, excluded []netip.Prefix) (netip.Addr, bool) {
	var src, dst netip.Addr
	var proto, state uint8
	hasState := false
	eachAttr(attrs, func(kind uint16, value []byte) {
		switch kind {
		case ctaTupleOrig:
			eachAttr(value, func(kind uint16, value []byte) {
				switch kind {
				case ctaTupleIP:
					eachAttr(value, func(kind uint16, value []byte) {
						addr, _ := netip.AddrFromSlice(value)
						switch kind {
						case ctaIPv4Src, ctaIPv6Src:
							src = addr.Unmap()
						case ctaIPv4Dst, ctaIPv6Dst:
							dst = addr.Unmap()
						}
					})
				case ctaTupleProto:
					eachAttr(value, func(kind uint16, value []byte) {
						if kind == ctaProtoNum && len(value) == 1 {
							proto = value[0]
						}
					})
				}
			})
		case ctaProtoinfo:
			eachAttr(value, func(kind uint16, value []byte) {
				if kind == ctaProtoinfoTCP {
					eachAttr(value, func(kind uint16, value []byte) {
						if kind == ctaProtoinfoTCPStat && len(value) == 1 {
							state, hasState = value[0], true
						}
					})
				}
			})
		}
	})
	if !src.IsValid() || !dst.IsValid() || excludedAddr(excluded, dst) {
		return src, false
	}
	return src, proto != unixIPProtoTCP || !hasState || (state != ctTCPTimeWait && state != ctTCPClose)
}

// opensElement reads one set element: its address key and its counter's
// packets.
func opensElement(element []byte) (netip.Addr, uint64, bool) {
	var addr netip.Addr
	var packets uint64
	counted := false
	counter := func(expression []byte) {
		isCounter, data := false, []byte(nil)
		eachAttr(expression, func(kind uint16, value []byte) {
			switch kind {
			case nftaExprName:
				isCounter = bytes.Equal(bytes.TrimRight(value, "\x00"), []byte("counter"))
			case nftaExprData:
				data = value
			}
		})
		if isCounter {
			eachAttr(data, func(kind uint16, value []byte) {
				if kind == nftaCounterPackets && len(value) == 8 {
					packets, counted = binary.BigEndian.Uint64(value), true
				}
			})
		}
	}
	eachAttr(element, func(kind uint16, value []byte) {
		switch kind {
		case nftaSetElemKey:
			eachAttr(value, func(kind uint16, value []byte) {
				if kind == nftaDataValue {
					addr, _ = netip.AddrFromSlice(value)
				}
			})
		case nftaSetElemExpr:
			counter(value)
		case nftaSetElemExpressions:
			eachAttr(value, func(kind uint16, value []byte) {
				if kind == nftaListElem {
					counter(value)
				}
			})
		}
	})
	return addr.Unmap(), packets, addr.IsValid() && counted
}

// eachAttr calls f with the type (flags masked) and value of each netlink
// attribute in b, stopping at the first malformed one.
func eachAttr(b []byte, f func(kind uint16, value []byte)) {
	for len(b) >= 4 {
		length := int(binary.NativeEndian.Uint16(b[0:2]))
		if length < 4 || length > len(b) {
			return
		}
		f(binary.NativeEndian.Uint16(b[2:4])&0x3fff, b[4:length])
		b = b[min(len(b), (length+3)&^3):]
	}
}
