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

package sandboxbroker

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// TestDialAnyFallsThroughCheckedAddresses: the preferred checked address
// refuses, the next accepts, and the connection is the second's; every
// address refusing fails the dial. The recorded attempts prove both
// addresses were tried, in order, and no other address was.
func TestDialAnyFallsThroughCheckedAddresses(t *testing.T) {
	owner := sshgateway.RelayOwner{Workspace: "tea-1", Sandbox: "sbx-1"}
	addrs := []netip.AddrPort{
		netip.MustParseAddrPort("93.184.216.34:443"),
		netip.MustParseAddrPort("93.184.216.35:443"),
	}

	var dialed []string
	broker := &Broker{Dial: func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		if address == addrs[1].String() {
			server, client := net.Pipe()
			_ = server
			return client, nil
		}
		return nil, errors.New("connection refused")
	}}
	conn, err := broker.dialAny(context.Background(), owner, addrs)
	if err != nil {
		t.Fatalf("dialAny = %v; want the second checked address's connection", err)
	}
	conn.Close()
	if !slices.Equal(dialed, []string{addrs[0].String(), addrs[1].String()}) {
		t.Errorf("dialed = %v, want both checked addresses in order", dialed)
	}

	dialed = nil
	broker.Dial = func(_ context.Context, _, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		return nil, errors.New("connection refused")
	}
	if _, err := broker.dialAny(context.Background(), owner, addrs); err == nil {
		t.Fatal("dialAny succeeded though every checked address refused")
	}
	if !slices.Equal(dialed, []string{addrs[0].String(), addrs[1].String()}) {
		t.Errorf("all-refused dialed = %v, want both checked addresses in order", dialed)
	}
}
