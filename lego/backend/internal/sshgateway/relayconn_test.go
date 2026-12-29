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

package sshgateway

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/bex-co/bex/lego/types/sockbuf"
)

func linuxOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the socket options are Linux's")
	}
}

func socketOption(t *testing.T, conn net.Conn, level, name int) (value int) {
	t.Helper()
	raw, err := conn.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(raw.Control(func(fd uintptr) {
		value, err = syscall.GetsockoptInt(int(fd), level, name)
	}), err); err != nil {
		t.Fatal(err)
	}
	return value
}

func receiveBuffer(t *testing.T, conn net.Conn) int {
	t.Helper()
	return socketOption(t, conn, syscall.SOL_SOCKET, syscall.SO_RCVBUF)
}

// open counts n more connections of owner as open.
func open(owner RelayOwner, n int) {
	openRelays.Lock()
	defer openRelays.Unlock()
	if openRelays.of[owner] += n; openRelays.of[owner] == 0 {
		delete(openRelays.of, owner)
	}
}

// A tunnel leaves the bytes a paused side has not taken with their sender, on
// both of its sockets and through the layers over them.
func TestARelayBoundsWhatBothSocketsKeepUnsent(t *testing.T) {
	linuxOnly(t)
	const tcpNotsentLowat = 0x19
	client, clientPeer := tcpPair(t)
	upstream, upstreamPeer := tcpPair(t)
	owner := RelayOwner{"tea-one", "sandbox-one"}
	layered := tls.Client(client, &tls.Config{ServerName: "unused.example.com"}) // read and written below TLS
	relayed, dialed := Relay(struct {
		net.Conn
		netConner
	}{client, layered}, owner), Relay(upstream, owner)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Splice(relayed, relayed, dialed, dialed, time.Minute)
	}()
	go func() { _, _ = io.WriteString(upstreamPeer, "hello") }()
	if _, err := io.ReadFull(clientPeer, make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	for name, conn := range map[string]*net.TCPConn{"client": client, "upstream": upstream} {
		if got := socketOption(t, conn, syscall.IPPROTO_TCP, tcpNotsentLowat); got != sockbuf.MaxUnsent {
			t.Errorf("the %s socket keeps up to %d bytes unsent, want %d", name, got, sockbuf.MaxUnsent)
		}
	}
	_ = upstreamPeer.Close()
	<-done
}

type netConner interface{ NetConn() net.Conn }

// A sandbox's first connections keep the buffer the kernel gives any. Past them
// the n-th starts with an n-th of sandboxStartBytes. Closed connections and
// those of another sandbox do not count.
func TestALaterConnectionOfASandboxStartsSmaller(t *testing.T) {
	linuxOnly(t)
	like, _ := tcpPair(t)
	usual := receiveBuffer(t, like)
	one, two := RelayOwner{"tea-one", "sandbox-one"}, RelayOwner{"tea-one", "sandbox-two"}
	starts := func(owner RelayOwner, want int) {
		t.Helper()
		conn, _ := tcpPair(t)
		relayed := Relay(conn, owner)
		if got := receiveBuffer(t, conn); got != want {
			t.Errorf("the connection starts with %d bytes, want %d", got, want)
		}
		_ = relayed.Close()
		_ = relayed.Close() // is given back once
	}
	for _, tc := range []struct{ before, want int }{
		{0, usual},
		{sandboxStartBytes/usual - 1, usual},
		{1023, sandboxStartBytes / 1024},
		{8191, minStartBytes},
	} {
		open(one, tc.before)
		starts(one, tc.want)
		starts(one, tc.want)
		starts(two, usual)
		open(one, -tc.before)
	}
	if len(openRelays.of) != 0 {
		t.Errorf("with every connection closed these still count: %v", openRelays.of)
	}
}

// A connection that started smaller gets a longer buffer from the kernel once it
// moves bytes, within relayBuffers. Its Close gives that back: one connection
// after another grows, which together would take several times what there is.
func TestASmallStartGrowsWithinTheBudgetAndGivesItBack(t *testing.T) {
	linuxOnly(t)
	before := relayBuffers
	t.Cleanup(func() { relayBuffers = before })
	crowded, other := RelayOwner{"tea-one", "sandbox-one"}, RelayOwner{"tea-one", "sandbox-two"}
	open(crowded, 1023)
	defer open(crowded, -1023)

	// moved returns the buffer's size at the start, and once size bytes or enough
	// to make it four times that have been read.
	moved := func(owner RelayOwner, size int) (started, ended int) {
		near, far := tcpPair(t)
		defer far.Close()
		relayed := Relay(near, owner)
		defer relayed.Close()
		go func() {
			sent := make([]byte, 256<<10)
			for {
				if _, err := far.Write(sent); err != nil {
					return
				}
			}
		}()
		block := make([]byte, 256<<10)
		started = receiveBuffer(t, near)
		_ = relayed.SetReadDeadline(time.Now().Add(20 * time.Second))
		for ended = started; size > 0 && ended < 4*started; size -= len(block) {
			if _, err := io.ReadFull(relayed, block); err != nil {
				t.Fatal(err)
			}
			ended = receiveBuffer(t, near)
		}
		return started, ended
	}

	relayBuffers = sockbuf.NewBudget(8<<20, 8<<20)
	for i := range 40 {
		if started, ended := moved(crowded, 1<<30); ended < 4*started {
			t.Fatalf("connection %d started with %d bytes and has %d", i+1, started, ended)
		}
	}
	relayBuffers = sockbuf.NewBudget(0, 0)
	if started, ended := moved(other, 64<<20); ended != started {
		t.Errorf("with nothing left the buffer went from %d to %d bytes", started, ended)
	}
}

// What a connection that started smaller is written arrives as it was, however
// long its peer pauses. Less of it waits here than one segment of the kernel's
// takes, and a write that waits ends with its deadline or with the connection.
func TestASmallStartKeepsLittleUnsent(t *testing.T) {
	linuxOnly(t)
	const siocoutqnsd = 0x894B // Linux's SIOCOUTQNSD: the bytes not sent yet
	owner := RelayOwner{"tea-one", "sandbox-one"}
	open(owner, 8191)
	defer open(owner, -8191)
	near, far := tcpPair(t)
	relayed := Relay(near, owner)
	defer relayed.Close()
	// The kernel's segments grow to half the peer's window, at most 64 KiB.
	if err := far.SetReadBuffer(1 << 20); err != nil {
		t.Fatal(err)
	}

	sent, piece := bytes.NewBuffer(nil), make([]byte, 8<<10)
	random := rand.NewChaCha8([32]byte{})
	_ = relayed.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	for {
		_, _ = random.Read(piece)
		n, err := relayed.Write(piece)
		sent.Write(piece[:n])
		if errors.Is(err, os.ErrDeadlineExceeded) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	var unsent int32
	raw, err := near.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Control(func(fd uintptr) {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, siocoutqnsd, uintptr(unsafe.Pointer(&unsent))); errno != 0 {
			t.Error(errno)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if most := int32(sockbuf.MaxUnsent + len(piece)); unsent == 0 || unsent > most {
		t.Errorf("%d bytes wait for the paused peer, want some and at most %d", unsent, most)
	}

	_ = relayed.SetWriteDeadline(time.Time{})
	rest := make([]byte, 1<<20)
	_, _ = random.Read(rest)
	go func() {
		_, _ = relayed.Write(rest)
		_ = relayed.CloseWrite()
	}()
	got, err := io.ReadAll(far)
	if want := append(sent.Bytes(), rest...); err != nil || !bytes.Equal(got, want) {
		t.Errorf("the peer read %d bytes, %v, want the %d written", len(got), err, len(want))
	}
	_ = relayed.Close()
	if _, err := relayed.Write(piece); !errors.Is(err, net.ErrClosed) {
		t.Errorf("a write after Close: %v, want net.ErrClosed", err)
	}
}
