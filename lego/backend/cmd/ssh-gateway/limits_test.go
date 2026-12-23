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
	"errors"
	"fmt"
	"net"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/sandboxbroker"
)

// w22/m623 at the process's wiring: one subject's sandbox exec streams and
// file transfers run past 5 at once on one gateway, while that subject's
// sixth native SSH session or web shell (the session limiter they share) is
// still refused, and sandbox streams leave the session limiter's 100 slots to
// those transports.
func TestSandboxStreamsDoNotSpendSSHSessionSlots(t *testing.T) {
	for _, name := range []string{
		"BEX_SSH_MAX_SESSIONS", "BEX_SSH_MAX_SESSIONS_PER_IDENTITY",
		"BEX_SANDBOX_MAX_STREAMS", "BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY",
		"BEX_SANDBOX_MAX_PLATFORM_STREAMS", "BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY",
		"BEX_SANDBOX_MAX_DETACHED_STREAMS",
	} {
		t.Setenv(name, "")
	}
	sessions, sandbox := gatewayLimits()
	for i := range sshgateway.DefaultSandboxMaxStreams {
		if _, ok := sandbox.Admit(nil, "id-a", false); !ok {
			t.Fatalf("sandbox stream %d of one subject refused within the default pool of %d", i+1, sshgateway.DefaultSandboxMaxStreams)
		}
	}
	if _, ok := sandbox.Admit(nil, "id-b", false); ok {
		t.Fatalf("sandbox stream past the default pool of %d was admitted", sshgateway.DefaultSandboxMaxStreams)
	}
	for i := range 5 {
		if ok, scope := sessions.Acquire("id-a"); !ok {
			t.Fatalf("SSH session %d refused behind %d sandbox streams (%s)", i+1, sshgateway.DefaultSandboxMaxStreams, scope)
		}
	}
	if ok, scope := sessions.Acquire("id-a"); ok || scope != "identity" {
		t.Fatalf("sixth SSH session of one subject: ok=%v scope=%q, want refused by identity", ok, scope)
	}
	for i := range 95 {
		if ok, scope := sessions.Acquire(fmt.Sprintf("id-%d", i)); !ok {
			t.Fatalf("SSH session %d of 100 refused (%s): sandbox streams took the slot", i+6, scope)
		}
	}
	if ok, scope := sessions.Acquire("id-z"); ok || scope != "global" {
		t.Fatalf("SSH session past 100: ok=%v scope=%q, want refused globally", ok, scope)
	}
}

// The bounds are the gateway's knobs: a per-identity bound on sandbox
// streams is opt-in, below the pool it binds first.
func TestSandboxStreamLimitsReadTheirEnvironment(t *testing.T) {
	t.Setenv("BEX_SANDBOX_MAX_STREAMS", "3")
	t.Setenv("BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY", "2")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS", "2")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY", "1")
	t.Setenv("BEX_SANDBOX_MAX_DETACHED_STREAMS", "1")
	_, sandbox := gatewayLimits()
	for range 2 {
		if _, ok := sandbox.Admit(nil, "id-a", false); !ok {
			t.Fatal("a stream within BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY was refused")
		}
	}
	if _, ok := sandbox.Admit(nil, "id-a", false); ok {
		t.Fatal("BEX_SANDBOX_MAX_STREAMS_PER_IDENTITY was not read")
	}
	if _, ok := sandbox.Admit(nil, "id-b", false); !ok {
		t.Fatal("another subject was refused with room in the pool")
	}
	if _, ok := sandbox.Admit(nil, "id-c", false); ok {
		t.Fatal("BEX_SANDBOX_MAX_STREAMS was not read")
	}
	if _, ok := sandbox.Admit(nil, "system:a", true); !ok {
		t.Fatal("the platform pool was refused")
	}
	if _, ok := sandbox.Admit(nil, "system:a", true); ok {
		t.Fatal("BEX_SANDBOX_MAX_PLATFORM_STREAMS_PER_KEY was not read")
	}
	if _, ok := sandbox.Admit(nil, "system:b", true); !ok {
		t.Fatal("another platform key was refused with room in its pool")
	}
	if _, ok := sandbox.Admit(nil, "system:c", true); ok {
		t.Fatal("BEX_SANDBOX_MAX_PLATFORM_STREAMS was not read")
	}
	if _, ok := sandbox.Detach(nil); !ok {
		t.Fatal("the detached pool was refused")
	}
	if _, ok := sandbox.Detach(nil); ok {
		t.Fatal("BEX_SANDBOX_MAX_DETACHED_STREAMS was not read")
	}
}

// w22/035: the internal sandbox-exec HTTP listener holds one TCP connection per
// active caller and platform stream, so its pre-parser admission cap must sit
// above both pools with headroom (and follow BEX_SANDBOX_MAX_STREAMS when raised
// further) rather than shedding at the 128 default before SandboxStreamLimits
// can admit or return 429.
func TestSandboxExecListenerCapCoversStreamPools(t *testing.T) {
	for _, name := range []string{
		"BEX_SANDBOX_MAX_STREAMS",
		"BEX_SANDBOX_MAX_PLATFORM_STREAMS",
		"BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS",
	} {
		t.Setenv(name, "")
	}
	global, perSource := auxListenerCaps("sandbox-exec")
	minNeeded := sshgateway.DefaultSandboxMaxStreams + sshgateway.DefaultSandboxMaxPlatformStreams
	if global != 512 || perSource != 512 || global <= minNeeded {
		t.Fatalf("default sandbox-exec caps = (%d, %d), want (512, 512) > %d", global, perSource, minNeeded)
	}

	t.Setenv("BEX_SANDBOX_MAX_STREAMS", "600")
	t.Setenv("BEX_SANDBOX_MAX_PLATFORM_STREAMS", "40")
	global, perSource = auxListenerCaps("sandbox-exec")
	if want := 600 + 40 + 64; global != want || perSource != want {
		t.Fatalf("raised sandbox-exec caps = (%d, %d), want (%d, %d)", global, perSource, want, want)
	}

	t.Setenv("BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS", "750")
	global, perSource = auxListenerCaps("sandbox-exec")
	if global != 750 || perSource != 750 {
		t.Fatalf("explicit BEX_SANDBOX_EXEC_MAX_PREAUTH_CONNS caps = (%d, %d), want (750, 750)", global, perSource)
	}
}

// w4/m1208: every connection to the broker's transparent entry comes from a
// node's Cilium proxy, one source for all of that node's sandboxes. The
// listener's source cap is therefore its global cap, which sits above the
// broker's own transparent limiter so a sandbox meets the broker's per-Pod
// 429, never a node-wide shed at the proxy's 64 a source.
func TestSandboxBrokerTransparentListenerCaps(t *testing.T) {
	for _, name := range []string{"BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS", "BEX_SANDBOX_BROKER_TRANSPARENT_MAX_PREAUTH_CONNS"} {
		t.Setenv(name, "")
	}
	global, perSource := auxListenerCaps("sandbox credential broker transparent")
	if want := sandboxbroker.DefaultTransparentMaxConns + 64; global != want || perSource != want {
		t.Fatalf("default transparent caps = (%d, %d), want (%d, %d)", global, perSource, want, want)
	}
	if _, proxySource := auxListenerCaps("sandbox credential broker"); perSource <= proxySource {
		t.Fatalf("transparent source cap %d is not above the proxy's %d", perSource, proxySource)
	}
	t.Setenv("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS", "2000")
	if global, perSource = auxListenerCaps("sandbox credential broker transparent"); global != 2064 || perSource != 2064 {
		t.Fatalf("raised transparent caps = (%d, %d), want (2064, 2064)", global, perSource)
	}
}

// A peer that stops taking what it is sent is dropped after the bound, by a
// timeout set on the listener alone, so a sandbox that ended without closing
// its connection does not hold a model exchange open.
func TestModelListenerDropsAPeerThatStopsAcknowledging(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TCP_USER_TIMEOUT is Linux only")
	}
	listener, err := listenPeerTimeout(t.Context(), "127.0.0.1:0", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	peer, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close() // it never reads
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	chunk := make([]byte, 1<<20)
	for err == nil {
		_, err = conn.Write(chunk)
	}
	if !errors.Is(err, syscall.ETIMEDOUT) {
		t.Fatalf("write to a silent peer ended with %v, want the connection timed out", err)
	}
}

// The bound is on the listener the model proxy really uses, and on no other.
func TestOnlyTheModelListenerHasAPeerTimeout(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TCP_USER_TIMEOUT is Linux only")
	}
	for name, want := range map[string]time.Duration{"agent model proxy": modelPeerTimeout, "agent git proxy": 0} {
		listener, err := listenAux(t.Context(), name, "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		raw, err := listener.(*net.TCPListener).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		var got int
		if ctlErr := raw.Control(func(fd uintptr) {
			got, err = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpUserTimeout)
		}); ctlErr != nil || err != nil {
			t.Fatal(ctlErr, err)
		}
		if time.Duration(got)*time.Millisecond != want {
			t.Errorf("%s: peer timeout %d ms, want %s", name, got, want)
		}
	}
}
