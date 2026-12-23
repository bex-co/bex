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
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"syscall"

	"golang.org/x/sys/unix"
)

// Numbers x/sys does not carry: linux/inet_diag.h and
// linux/netfilter/nfnetlink_conntrack.h.
const (
	inetDiagReqBytecode = 1
	inetDiagBCSEq       = 11
	ipctnlMsgCtGet      = 1
)

// jointReader reads both legs of the node's group sandboxes. The meter runs
// in the node's network namespace, where cilium-envoy's sockets and the
// conntrack table are. Each read is one sock_diag dump and one conntrack
// dump per address family the sandboxes use, whatever their number: a dump
// walks the kernel's whole table, so one per sandbox would cost a walk each.
// Replies are parsed in place in one reused buffer.
type jointReader struct {
	buf []byte
	// socket opens a netlink socket; a test opens it in its own network
	// namespace.
	socket func(protocol int) (int, error)
	fds    map[int]int // an open, bound socket per protocol, kept between reads
	seq    uint32
}

func newJointReader() *jointReader {
	return &jointReader{buf: make([]byte, 1<<20), socket: func(protocol int) (int, error) {
		return unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, protocol)
	}}
}

// opens reads how many new connections each group sandbox address has
// started since the table was made: the counter of each element of opens4
// and opens6, a dump of a few elements.
func (r *jointReader) opens() (map[netip.Addr]uint64, error) {
	out := map[netip.Addr]uint64{}
	for _, family := range []string{"4", "6"} {
		encoder := []byte{unix.NFPROTO_INET, unix.NFNETLINK_V0, 0, 0}
		encoder = appendStringAttr(encoder, nftaSetElemListTable, ConnCapTable)
		encoder = appendStringAttr(encoder, nftaSetElemListSet, opensSetName(family))
		err := r.dump(unix.NETLINK_NETFILTER, unix.NFNL_SUBSYS_NFTABLES<<8|unix.NFT_MSG_GETSETELEM, encoder, func(msg []byte) {
			if len(msg) < 4 {
				return
			}
			eachAttr(msg[4:], func(kind uint16, value []byte) {
				if kind == nftaSetElemListElements {
					eachAttr(value, func(kind uint16, element []byte) {
						if kind == nftaListElem {
							if addr, packets, ok := opensElement(element); ok {
								out[addr] = packets
							}
						}
					})
				}
			})
		})
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", opensSetName(family), err)
		}
	}
	return out, nil
}

// appendStringAttr appends a NUL-terminated string attribute, padded.
func appendStringAttr(b []byte, kind uint16, value string) []byte {
	length := 4 + len(value) + 1
	b = binary.NativeEndian.AppendUint16(b, uint16(length))
	b = binary.NativeEndian.AppendUint16(b, kind)
	b = append(b, value...)
	b = append(b, 0)
	for range (length+3)&^3 - length {
		b = append(b, 0)
	}
	return b
}

func (r *jointReader) read(groups []groupSandbox, excluded []netip.Prefix) (jointCounts, error) {
	peers := map[netip.Addr]bool{}
	var families []uint8
	for _, group := range groups {
		for _, addr := range group.addrs {
			peers[addr] = true
			family := uint8(unix.AF_INET)
			if addr.Is6() {
				family = unix.AF_INET6
			}
			if !slices.Contains(families, family) {
				families = append(families, family)
			}
		}
	}
	counts := jointCounts{brokered: map[netip.Addr]int{}, tracked: map[netip.Addr]int{}}
	for _, family := range families {
		err := r.dump(unix.NETLINK_INET_DIAG, unix.SOCK_DIAG_BY_FAMILY, brokeredSocketsRequest(family), func(msg []byte) {
			if peer, ok := brokeredSocket(msg, peers, excluded); ok {
				counts.brokered[peer]++
			}
		})
		if err != nil {
			return jointCounts{}, fmt.Errorf("dump TCP sockets (family %d): %w", family, err)
		}
		// struct nfgenmsg: family, NFNETLINK_V0, res_id 0.
		request := []byte{family, unix.NFNETLINK_V0, 0, 0}
		err = r.dump(unix.NETLINK_NETFILTER, unix.NFNL_SUBSYS_CTNETLINK<<8|ipctnlMsgCtGet, request, func(msg []byte) {
			if len(msg) < 4 {
				return
			}
			if src, ok := trackedFlow(msg[4:], excluded); ok && peers[src] {
				counts.tracked[src]++
			}
		})
		if err != nil {
			return jointCounts{}, fmt.Errorf("dump conntrack (family %d): %w", family, err)
		}
	}
	return counts, nil
}

// dump sends one NLM_F_DUMP request on protocol's socket and calls each with
// every reply's payload until the dump is done. The socket stays open for
// the next read, and is closed after a failure, so a dump cut short never
// leaves replies for the next one.
func (r *jointReader) dump(protocol int, kind uint16, payload []byte, each func([]byte)) error {
	fd, err := r.open(protocol)
	if err != nil {
		return err
	}
	if err := r.exchange(fd, kind, payload, each); err != nil {
		_ = unix.Close(fd)
		delete(r.fds, protocol)
		return err
	}
	return nil
}

func (r *jointReader) open(protocol int) (int, error) {
	if fd, ok := r.fds[protocol]; ok {
		return fd, nil
	}
	fd, err := r.socket(protocol)
	if err != nil {
		return -1, err
	}
	// A dump that stops answering fails its read instead of holding the
	// loop, and the next read opens a new socket.
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 5}); err != nil {
		_ = unix.Close(fd)
		return -1, err
	}
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		_ = unix.Close(fd)
		return -1, err
	}
	if r.fds == nil {
		r.fds = map[int]int{}
	}
	r.fds[protocol] = fd
	return fd, nil
}

func (r *jointReader) exchange(fd int, kind uint16, payload []byte, each func([]byte)) error {
	r.seq++
	seq := r.seq
	request := make([]byte, unix.NLMSG_HDRLEN, unix.NLMSG_HDRLEN+len(payload))
	binary.NativeEndian.PutUint32(request[0:4], uint32(unix.NLMSG_HDRLEN+len(payload)))
	binary.NativeEndian.PutUint16(request[4:6], kind)
	binary.NativeEndian.PutUint16(request[6:8], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	binary.NativeEndian.PutUint32(request[8:12], seq)
	request = append(request, payload...)
	if err := unix.Sendto(fd, request, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return err
	}
	for {
		n, _, err := unix.Recvfrom(fd, r.buf, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		for b := r.buf[:n]; len(b) >= unix.NLMSG_HDRLEN; {
			length := int(binary.NativeEndian.Uint32(b[0:4]))
			if length < unix.NLMSG_HDRLEN || length > len(b) {
				return errors.New("malformed netlink reply")
			}
			msg := b[unix.NLMSG_HDRLEN:length]
			if binary.NativeEndian.Uint32(b[8:12]) == seq {
				switch binary.NativeEndian.Uint16(b[4:6]) {
				case unix.NLMSG_DONE:
					return nil
				case unix.NLMSG_ERROR:
					if len(msg) >= 4 {
						if errno := int32(binary.NativeEndian.Uint32(msg[0:4])); errno != 0 {
							return syscall.Errno(-errno)
						}
					}
					return nil
				default:
					each(msg)
				}
			}
			b = b[min(len(b), (length+unix.NLMSG_ALIGNTO-1)&^(unix.NLMSG_ALIGNTO-1)):]
		}
	}
}

// brokeredSocketsRequest asks for the TCP sockets of one address family that
// are open (every state but LISTEN, TIME_WAIT and CLOSE) with local port 443:
// struct inet_diag_req_v2, then INET_DIAG_REQ_BYTECODE "sport == 443".
func brokeredSocketsRequest(family uint8) []byte {
	request := make([]byte, 56, 56+12) // sizeof(struct inet_diag_req_v2)
	request[0], request[1] = family, unix.IPPROTO_TCP
	states := uint32(0xfff) &^ (1<<tcpTimeWait | 1<<tcpClose | 1<<tcpListen)
	states |= 1 << 12 // TCP_NEW_SYN_RECV: a connection the listener has not accepted yet
	binary.NativeEndian.PutUint32(request[4:8], states)
	// struct nlattr, then two struct inet_diag_bc_op: INET_DIAG_BC_S_EQ,
	// jumping 8 bytes (to the end, a match) when the local port equals the
	// next op's `no`, and 12 (past the end, no match) otherwise.
	attr := make([]byte, 12)
	binary.NativeEndian.PutUint16(attr[0:2], 12)
	binary.NativeEndian.PutUint16(attr[2:4], inetDiagReqBytecode)
	attr[4], attr[5] = inetDiagBCSEq, 8
	binary.NativeEndian.PutUint16(attr[6:8], 12)
	binary.NativeEndian.PutUint16(attr[10:12], brokeredPort)
	return append(request, attr...)
}
