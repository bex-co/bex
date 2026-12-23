//go:build !linux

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
	"net/netip"
)

// connCapper is nftables-only: the meter's image is Linux. Elsewhere (a
// developer's laptop running the unit tests) the caps are unavailable.
type connCapper struct{}

var errConnCapsUnsupported = errors.New("outbound connection caps need Linux nftables")

func newConnCapper() *connCapper { return &connCapper{} }

func (*connCapper) sync(map[netip.Addr]uint32, map[uint32]int, []groupSandbox, []netip.Prefix) error {
	return errConnCapsUnsupported
}
func (*connCapper) syncJoint([]netip.Addr) error        { return errConnCapsUnsupported }
func (*connCapper) release() error                      { return nil }
func (*connCapper) remove() error                       { return nil }
func (*connCapper) refused() (map[string]uint64, error) { return nil, errConnCapsUnsupported }
func (*connCapper) pods() map[uint32]int                { return nil }

// jointReader reads cilium-envoy's sockets and the conntrack table, Linux
// only.
type jointReader struct{}

func newJointReader() *jointReader { return &jointReader{} }

func (*jointReader) read([]groupSandbox, []netip.Prefix) (jointCounts, error) {
	return jointCounts{}, errConnCapsUnsupported
}

func (*jointReader) opens() (map[netip.Addr]uint64, error) { return nil, errConnCapsUnsupported }
