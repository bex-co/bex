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
	"fmt"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// bridgeAddresses is what docker0 has, "" for nothing and for no docker0.
func bridgeAddresses(t *testing.T) string {
	t.Helper()
	index, err := linkIndex(defaultBridge)
	if err != nil {
		return ""
	}
	table, err := syscall.NetlinkRIB(syscall.RTM_GETADDR, syscall.AF_INET)
	must(t, err)
	messages, err := syscall.ParseNetlinkMessage(table)
	must(t, err)
	var out []string
	for _, message := range messages {
		if message.Header.Type != syscall.RTM_NEWADDR || binary.NativeEndian.Uint32(message.Data[4:]) != index {
			continue
		}
		attributes, err := syscall.ParseNetlinkRouteAttr(&message)
		must(t, err)
		for _, attribute := range attributes {
			if address, ok := netip.AddrFromSlice(attribute.Value); ok && attribute.Attr.Type == syscall.IFA_LOCAL {
				out = append(out, fmt.Sprintf("%s/%d", address, message.Data[1]))
			}
		}
	}
	return strings.Join(out, " ")
}

func TestBridgeHasOnlyTheAddressDockerStartsWith(t *testing.T) {
	p := newSandbox(t)
	// A network of its own, on a thread that ends with this test.
	runtime.LockOSThread()
	must(t, syscall.Unshare(syscall.CLONE_NEWNET))

	for _, bip := range []string{"10.212.0.1/24", "10.213.4.1/16", "10.213.4.1/16"} {
		must(t, p.bridge(bip))
		if got := bridgeAddresses(t); got != bip {
			t.Fatalf("docker0 has %q, want %s", got, bip)
		}
	}
	for _, bip := range []string{"nonsense", "10.214.0.1", "fd00::1/64"} {
		must(t, p.bridge(bip))
		if got := bridgeAddresses(t); got != "10.213.4.1/16" {
			t.Fatalf("docker0 has %q after %s, which is not for this program to judge", got, bip)
		}
	}
	// A daemon that runs, or a container that outlives its own.
	for _, program := range []string{"/usr/bin/dockerd.distrib", "/usr/bin/containerd-shim-runc-v2"} {
		must(t, os.Mkdir(p.proc+"/41", 0o755), os.Symlink(program, p.proc+"/41/exe"), p.bridge("10.214.0.1/24"))
		if got := bridgeAddresses(t); got != "10.213.4.1/16" {
			t.Fatalf("docker0 has %q, changed while %s runs", got, program)
		}
		must(t, os.RemoveAll(p.proc+"/41"))
	}
}
