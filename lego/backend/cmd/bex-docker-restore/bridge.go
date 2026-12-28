//go:build linux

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

package main

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

const (
	defaultBridge = "docker0"
	iflaInfoKind  = 1 // IFLA_INFO_KIND, which package syscall does not have
)

// bridge makes docker0 anew with the address Docker is about to be started
// with (`bip`), so that Docker finds nothing to change on it (w9-routine/183).
//
// When the address is another one than last time, Docker takes the old one off
// docker0. gVisor does that, but answers "operation not supported", because
// the request also names the broadcast address, and the daemon ends. Deleting
// docker0 is not enough: Docker makes it again with the old address, from the
// record of its networks in its data, before it reads the new setting. With
// another address in place that step fails, which Docker logs and passes over.
//
// While a container runs, docker0 stays as it is: a daemon started with
// live-restore keeps that container, and the old address, on any machine. stops
// says that this one does not, so it stops the container before it looks at
// docker0 (w9-routine/187).
func (p places) bridge(bip string, stops bool) error {
	address, err := netip.ParsePrefix(bip)
	if err != nil || !address.Addr().Is4() {
		return nil // Docker says what is wrong with it
	}
	if p.runs("dockerd") || !stops && p.runs("containerd-shim") {
		return nil
	}
	name := netlinkAttribute(syscall.IFLA_IFNAME, []byte(defaultBridge+"\x00"))
	link := append(make([]byte, syscall.SizeofIfInfomsg), name...)
	if err := netlinkRequest(syscall.RTM_DELLINK, 0, link); err != nil && !errors.Is(err, syscall.ENODEV) {
		return err
	}
	link = append(link, netlinkAttribute(syscall.IFLA_LINKINFO, netlinkAttribute(iflaInfoKind, []byte("bridge")))...)
	if err := netlinkRequest(syscall.RTM_NEWLINK, syscall.NLM_F_CREATE|syscall.NLM_F_EXCL, link); err != nil {
		return err
	}
	index, err := linkIndex(defaultBridge)
	if err != nil {
		return err
	}
	body := binary.NativeEndian.AppendUint32([]byte{syscall.AF_INET, byte(address.Bits()), 0, 0}, index)
	return netlinkRequest(syscall.RTM_NEWADDR, syscall.NLM_F_CREATE|syscall.NLM_F_EXCL,
		append(body, netlinkAttribute(syscall.IFA_LOCAL, address.Addr().AsSlice())...))
}

// fixedCIDR does the same for a `fixed-cidr` with no `bip`. Docker keeps an
// address whose range holds the new one, and otherwise gives docker0 the first
// address of the new one (w9-routine/187).
func (p places) fixedCIDR(cidr string, stops bool) error {
	pool, err := netip.ParsePrefix(cidr)
	if err != nil {
		return nil // Docker says what is wrong with it
	}
	pool = pool.Masked()
	first := pool.Addr().Next()
	if !pool.Contains(first) {
		return nil
	}
	addresses, err := bridgeAddresses()
	if err != nil {
		return err
	}
	if len(addresses) == 0 {
		addresses = p.recordedAddresses()
	}
	for _, address := range addresses {
		if address.Bits() <= pool.Bits() && address.Contains(pool.Addr()) {
			return nil
		}
	}
	return p.bridge(netip.PrefixFrom(first, pool.Bits()).String(), stops)
}

// bridgeAddresses is what docker0 has: nothing when there is no docker0.
func bridgeAddresses() ([]netip.Prefix, error) {
	index, err := linkIndex(defaultBridge)
	if err != nil || index == 0 {
		return nil, err
	}
	table, err := syscall.NetlinkRIB(syscall.RTM_GETADDR, syscall.AF_INET)
	if err != nil {
		return nil, err
	}
	messages, err := syscall.ParseNetlinkMessage(table)
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for _, message := range messages {
		if message.Header.Type != syscall.RTM_NEWADDR || binary.NativeEndian.Uint32(message.Data[4:]) != index {
			continue
		}
		attributes, err := syscall.ParseNetlinkRouteAttr(&message)
		if err != nil {
			return nil, err
		}
		for _, attribute := range attributes {
			if address, ok := netip.AddrFromSlice(attribute.Value); ok && attribute.Attr.Type == syscall.IFA_LOCAL {
				out = append(out, netip.PrefixFrom(address, int(message.Data[1])))
			}
		}
	}
	return out, nil
}

var bridgeRecord = regexp.MustCompile(`"AddressIPv4":"([^"]+)"[^{}]*"BridgeName":"` + defaultBridge + `"`)

// recordedAddresses is what Docker makes docker0 with when it is gone, as after
// a resume: the JSON in the record of its networks. The file can still hold a
// record that Docker has replaced. At worst Docker then ends once, as it did.
func (p places) recordedAddresses() []netip.Prefix {
	data, _ := os.ReadFile(filepath.Join(p.volume, "network/files/local-kv.db"))
	var out []netip.Prefix
	for _, record := range bridgeRecord.FindAllSubmatch(data, -1) {
		if address, err := netip.ParsePrefix(string(record[1])); err == nil {
			out = append(out, address)
		}
	}
	return out
}

// netlinkAttribute is a netlink attribute, padded for the next one.
func netlinkAttribute(kind uint16, value []byte) []byte {
	out := binary.NativeEndian.AppendUint16(nil, uint16(syscall.SizeofRtAttr+len(value)))
	out = append(binary.NativeEndian.AppendUint16(out, kind), value...)
	for len(out)%syscall.RTA_ALIGNTO != 0 {
		out = append(out, 0)
	}
	return out
}

// netlinkRequest has the kernel change the sandbox's network, and returns its answer.
func netlinkRequest(kind, flags uint16, body []byte) error {
	socket, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(socket) }()
	message := binary.NativeEndian.AppendUint32(nil, uint32(syscall.NLMSG_HDRLEN+len(body)))
	message = binary.NativeEndian.AppendUint16(message, kind)
	message = binary.NativeEndian.AppendUint16(message, flags|syscall.NLM_F_REQUEST|syscall.NLM_F_ACK)
	message = append(message, make([]byte, 8)...) // its number and sender: there is one
	if err := syscall.Sendto(socket, append(message, body...), 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	answer, size := make([]byte, 8192), 0
	if err := retry(func() (err error) {
		size, _, err = syscall.Recvfrom(socket, answer, 0)
		return err
	}); err != nil {
		return err
	}
	messages, err := syscall.ParseNetlinkMessage(answer[:size])
	if err != nil {
		return err
	}
	if len(messages) != 1 || messages[0].Header.Type != syscall.NLMSG_ERROR || len(messages[0].Data) < 4 {
		return errors.New("the network gave no answer")
	}
	if code := int32(binary.NativeEndian.Uint32(messages[0].Data)); code != 0 {
		return syscall.Errno(-code)
	}
	return nil
}

// linkIndex is the number of the network device name, 0 when there is none.
func linkIndex(name string) (uint32, error) {
	table, err := syscall.NetlinkRIB(syscall.RTM_GETLINK, syscall.AF_UNSPEC)
	if err != nil {
		return 0, err
	}
	links, err := syscall.ParseNetlinkMessage(table)
	if err != nil {
		return 0, err
	}
	for _, link := range links {
		if link.Header.Type != syscall.RTM_NEWLINK {
			continue
		}
		attributes, err := syscall.ParseNetlinkRouteAttr(&link)
		if err != nil {
			return 0, err
		}
		for _, attribute := range attributes {
			if attribute.Attr.Type == syscall.IFLA_IFNAME && string(attribute.Value) == name+"\x00" {
				return binary.NativeEndian.Uint32(link.Data[4:]), nil
			}
		}
	}
	return 0, nil
}
