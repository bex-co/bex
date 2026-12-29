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
	"errors"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/bex-co/bex/lego/types/sockbuf"
)

// What the kernel holds for the relayed connections of this process
// (docs/ADR122-sandbox-credential-brokering.md D6 item 8, Tunnels).
const (
	// relayBufferBytes is how much their receive buffers may grow by, all
	// together, and relayBufferShare the part of one workspace.
	relayBufferBytes = 256 << 20
	relayBufferShare = 128 << 20
	// The n-th open connection of a sandbox starts with an n-th of
	// sandboxStartBytes: at most what the kernel gives any, 128 KiB, and at least
	// minStartBytes.
	sandboxStartBytes = 64 << 20
	minStartBytes     = 16 << 10
)

var relayBuffers = sockbuf.NewBudget(relayBufferBytes, relayBufferShare)

// RelayOwner is whom a relayed connection counts for: a sandbox and its
// workspace.
type RelayOwner struct {
	Workspace, Sandbox string
}

// openRelays counts each sandbox's open connections.
var openRelays = struct {
	sync.Mutex
	of map[RelayOwner]int
}{of: map[RelayOwner]int{}}

// RelayConn is one side of a relayed connection. It keeps small what a peer that
// has paused leaves in the kernel's memory: about sockbuf.MaxUnsent bytes wait to
// be sent to it, and what it sends waits in a receive buffer that grows within
// relayBuffers. Past its first 512 open connections, two of which are a tunnel, a
// sandbox's connections start with a smaller buffer.
type RelayConn struct {
	*sockbuf.Conn
	owner RelayOwner
	// apart is the socket of a connection that started small (Write).
	apart  syscall.RawConn
	closed atomic.Bool
}

// Relay returns owner's conn as one side of a relay. From here on conn is read
// and closed only through it.
func Relay(conn net.Conn, owner RelayOwner) *RelayConn {
	openRelays.Lock()
	openRelays.of[owner]++
	n := openRelays.of[owner]
	openRelays.Unlock()
	sockbuf.BoundUnsent(conn)
	c := &RelayConn{owner: owner}
	if socket := tcpSocket(conn); socket != nil && startWith(socket, max(minStartBytes, sandboxStartBytes/n)) {
		c.apart = socket
	}
	c.Conn = relayBuffers.Conn(conn, owner.Workspace)
	return c
}

func (c *RelayConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if c.closed.Load() {
		c.Release() // the read may have taken more after Close gave it back
	}
	return n, err
}

// Write writes to the connection. The kernel adds what is written to the last
// segment it still holds, up to 64 KiB, before it looks at how much is unsent.
// On a connection that started small each write is a segment of its own, so less
// waits for a peer that has paused.
func (c *RelayConn) Write(p []byte) (written int, err error) {
	if c.apart == nil {
		return c.Conn.Write(p)
	}
	for written < len(p) && err == nil {
		var n int
		var sent error
		err = c.apart.Write(func(fd uintptr) bool {
			n, sent = syscall.SendmsgN(int(fd), p[written:], nil, nil, syscall.MSG_EOR)
			return !errors.Is(sent, syscall.EAGAIN) // false waits for room
		})
		if err == nil && !errors.Is(sent, syscall.EINTR) {
			err = os.NewSyscallError("sendmsg", sent)
		}
		written += max(n, 0)
	}
	return written, err
}

// Close closes the connection and gives back what it counted for. It may be
// called more than once, and while a Read is under way.
func (c *RelayConn) Close() error {
	err := c.NetConn().Close()
	if c.closed.Swap(true) {
		return err
	}
	c.Release()
	openRelays.Lock()
	defer openRelays.Unlock()
	if openRelays.of[c.owner]--; openRelays.of[c.owner] == 0 {
		delete(openRelays.of, c.owner)
	}
	return err
}

// CloseWrite tells the peer that nothing more is coming. A connection that
// cannot say so without closing is closed.
func (c *RelayConn) CloseWrite() error {
	if half, ok := c.NetConn().(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return c.Close()
}

// NetConn returns the connection c was made of.
func (c *RelayConn) NetConn() net.Conn { return c.Conn.Conn }

// soBufLock is Linux's SO_BUF_LOCK, which package syscall lacks.
const soBufLock = 0x48

// startWith makes a longer receive buffer bytes long, which the kernel then
// sizes as it does any other, and reports whether it did. Before Linux 5.14 the
// buffer would never grow again, so there it is left as it is.
func startWith(socket syscall.RawConn, bytes int) (done bool) {
	_ = socket.Control(func(fd uintptr) {
		s := int(fd)
		if has, err := syscall.GetsockoptInt(s, syscall.SOL_SOCKET, syscall.SO_RCVBUF); err != nil || has <= bytes {
			return
		}
		if syscall.SetsockoptInt(s, syscall.SOL_SOCKET, soBufLock, 0) != nil {
			return
		}
		// The kernel doubles the size, and no longer changes it until it is
		// unlocked again.
		_ = syscall.SetsockoptInt(s, syscall.SOL_SOCKET, syscall.SO_RCVBUF, bytes/2)
		_ = syscall.SetsockoptInt(s, syscall.SOL_SOCKET, soBufLock, 0)
		done = true
	})
	return done
}

// tcpSocket is the TCP socket under conn on Linux, through the layers over it
// that have a NetConn method, or nil. sockbuf has the same walk and keeps it to
// itself: a change to that package restarts the database proxies.
func tcpSocket(conn net.Conn) syscall.RawConn {
	for runtime.GOOS == "linux" {
		switch c := conn.(type) {
		case *net.TCPConn:
			raw, err := c.SyscallConn()
			if err != nil {
				return nil
			}
			return raw
		case interface{ NetConn() net.Conn }:
			conn = c.NetConn()
		default:
			return nil
		}
	}
	return nil
}
