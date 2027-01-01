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

package netutil

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"
)

// TestSafeDialFuncTriesNextCheckedAddress: a guarded dial behaves as an
// ordinary dialer over the addresses it checked. The first resolved address
// refuses the connection and the second accepts, so the dial succeeds;
// when every checked address refuses, the dial fails with the dial error,
// not ErrBlockedAddress. Both subtests resolve once (lookups == 1): the
// checked list is the only list ever dialled.
func TestSafeDialFuncTriesNextCheckedAddress(t *testing.T) {
	allowLoopback := func(net.IP) bool { return false }

	t.Run("second address accepts", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.2:0")
		if err != nil {
			t.Fatalf("listen on 127.0.0.2: %v", err)
		}
		defer func() { _ = ln.Close() }()
		accepted := make(chan struct{}, 1)
		go func() {
			conn, err := ln.Accept()
			if err == nil {
				accepted <- struct{}{}
				_ = conn.Close()
			}
		}()
		lookups := 0
		lookup := func(context.Context, string) ([]net.IPAddr, error) {
			lookups++
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}, {IP: net.ParseIP("127.0.0.2")}}, nil
		}
		dial := safeDialFunc(2*time.Second, allowLoopback, lookup)
		port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		conn, err := dial(context.Background(), "tcp", "example.test:"+port)
		if err != nil {
			t.Fatalf("dial = %v; want the connection the second checked address accepts", err)
		}
		_ = conn.Close()
		select {
		case <-accepted:
		case <-time.After(2 * time.Second):
			t.Fatal("the listening address never accepted")
		}
		if lookups != 1 {
			t.Errorf("resolver consulted %d times, want 1", lookups)
		}
	})

	t.Run("every address refuses", func(t *testing.T) {
		lookup := func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}, {IP: net.ParseIP("127.0.0.2")}}, nil
		}
		dial := safeDialFunc(500*time.Millisecond, allowLoopback, lookup)
		_, err := dial(context.Background(), "tcp", "example.test:1")
		if err == nil {
			t.Fatal("dial succeeded though no checked address accepts")
		}
		if errors.Is(err, ErrBlockedAddress) {
			t.Errorf("dial error = %v; want the connection refusal, not a block", err)
		}
	})
}
