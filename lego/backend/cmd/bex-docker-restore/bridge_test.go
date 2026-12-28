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
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// docker0 is the address docker0 has, "" for none and for no docker0.
func docker0(t *testing.T) string {
	t.Helper()
	addresses, err := bridgeAddresses()
	must(t, err)
	var out []string
	for _, address := range addresses {
		out = append(out, address.String())
	}
	return strings.Join(out, " ")
}

// ownNetwork gives the test a network of its own, on a thread that ends with it.
func ownNetwork(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()
	must(t, syscall.Unshare(syscall.CLONE_NEWNET))
}

func TestBridgeHasOnlyTheAddressDockerStartsWith(t *testing.T) {
	p := newSandbox(t)
	ownNetwork(t)

	for _, bip := range []string{"10.212.0.1/24", "10.213.4.1/16", "10.213.4.1/16"} {
		must(t, p.bridge(bip, false))
		if got := docker0(t); got != bip {
			t.Fatalf("docker0 has %q, want %s", got, bip)
		}
	}
	for _, bip := range []string{"nonsense", "10.214.0.1", "fd00::1/64"} {
		must(t, p.bridge(bip, false))
		if got := docker0(t); got != "10.213.4.1/16" {
			t.Fatalf("docker0 has %q after %s, which is not for this program to judge", got, bip)
		}
	}
}

func TestFixedCIDRChangesTheBridgeOnlyWhenDockerWould(t *testing.T) {
	record := func(address string) string {
		return `{"AddressIPv4":"10.9.0.1/16","BridgeIfaceCreator":2,"BridgeName":"br-0123456789ab","ID":"a"}` + "\x00" +
			`{"AddressIPv4":"` + address + `","BridgeIfaceCreator":2,"BridgeName":"docker0","ID":"b"}`
	}
	for _, c := range []struct{ name, has, recorded, cidr, want string }{
		{"another range", "172.17.0.1/16", "172.17.0.1/16", "10.212.0.0/24", "10.212.0.1/24"},
		{"not the first address of a range", "172.17.0.1/16", "", "10.212.0.130/25", "10.212.0.129/25"},
		{"a range in the bridge's own", "172.17.0.1/16", "172.17.0.1/16", "172.17.5.0/24", "172.17.0.1/16"},
		{"the bridge's own range", "10.212.0.7/24", "10.212.0.7/24", "10.212.0.0/24", "10.212.0.7/24"},
		{"a wider range than the bridge's own", "10.212.0.1/24", "10.212.0.1/24", "10.212.0.0/16", "10.212.0.1/16"},
		{"Docker's first start", "", "", "10.212.0.0/24", "10.212.0.1/24"},
		{"another range after a resume", "", "172.17.0.1/16", "10.212.0.0/24", "10.212.0.1/24"},
		{"another network's range after a resume", "", "172.17.0.1/16", "10.9.5.0/24", "10.9.5.1/24"},
		{"a range in the bridge's own after a resume", "", "172.17.0.1/16", "172.17.5.0/24", ""},
		{"one address", "172.17.0.1/16", "", "10.212.0.1/32", "172.17.0.1/16"},
		{"nonsense", "172.17.0.1/16", "", "nonsense", "172.17.0.1/16"},
		{"an IPv6 range", "172.17.0.1/16", "", "fd00::/64", "172.17.0.1/16"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newSandbox(t)
			ownNetwork(t)
			if c.has != "" {
				must(t, p.bridge(c.has, false))
			}
			if c.recorded != "" {
				must(t, os.MkdirAll(p.volume+"/network/files", 0o755),
					os.WriteFile(p.volume+"/network/files/local-kv.db", []byte(record(c.recorded)), 0o644))
			}
			must(t, p.fixedCIDR(c.cidr, false))
			if got := docker0(t); got != c.want {
				t.Fatalf("docker0 has %q, want %q", got, c.want)
			}
		})
	}
}

// A container that live-restore keeps loses its network when docker0 goes.
func TestBridgeStaysUnderWhatRuns(t *testing.T) {
	p := newSandbox(t)
	ownNetwork(t)
	const address = "10.213.4.1/16"
	program := p.proc + "/41"
	for name, change := range map[string]func(bool) error{
		"bip":        func(stops bool) error { return p.bridge("10.214.0.1/24", stops) },
		"fixed-cidr": func(stops bool) error { return p.fixedCIDR("10.214.0.0/24", stops) },
	} {
		for _, c := range []struct {
			runs  string
			stops bool
			want  string
		}{
			{"/usr/bin/dockerd.distrib", false, address},
			{"/usr/bin/dockerd.distrib", true, address},
			{"/usr/bin/containerd-shim-runc-v2", false, address},
			{"/usr/bin/containerd-shim-runc-v2", true, "10.214.0.1/24"},
		} {
			must(t, p.bridge(address, false), os.Mkdir(program, 0o755), os.Symlink(c.runs, program+"/exe"), change(c.stops))
			if got := docker0(t); got != c.want {
				t.Fatalf("%s: docker0 has %q while %s runs, want %s when Docker stops containers is %v", name, got, c.runs, c.want, c.stops)
			}
			must(t, os.RemoveAll(program))
		}
	}
}
