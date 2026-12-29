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

// Package sockbuf bounds what relayed TCP connections leave in the pod's
// kernel memory for a peer that has paused, without slowing one that reads
// (docs/ADR009-postgresql-management.md § Memory for what a proxy admits). The
// kernel options are Linux's; elsewhere nothing is bounded.
package sockbuf

import (
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// MaxUnsent is about how many bytes BoundUnsent leaves waiting for a peer that
// has paused; the rest stays with its sender.
const MaxUnsent = 32 << 10

// tcpNotsentLowat is Linux's TCP_NOTSENT_LOWAT, which package syscall lacks.
const tcpNotsentLowat = 0x19

// BoundUnsent applies MaxUnsent to the TCP socket under conn, through the
// layers over it that have a NetConn method, as tls.Conn has. It is no cap on
// the send buffer, which still grows with what is in flight, so a distant peer
// keeps its throughput. A conn with no TCP socket, such as a test's pipe, is
// left as it is.
func BoundUnsent(conn net.Conn) {
	if raw := socket(conn); raw != nil {
		_ = raw.Control(func(fd uintptr) {
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpNotsentLowat, MaxUnsent)
		})
	}
}

// Budget is how much the receive buffers of the connections read through it may
// grow by, all together, over the size each starts at. The kernel grows a
// buffer with what its reader takes, to 6 MiB, and never shrinks it, so a
// connection whose reader then stops holds that much. Within the budget the
// kernel sizes every buffer as it would without one. With nothing left, a
// buffer keeps the size it starts at.
type Budget struct {
	bytes, share int64

	mu    sync.Mutex
	taken int64
	by    map[string]int64   // taken, by owner
	conns map[*Conn]struct{} // those that have taken some
}

// NewBudget returns a budget of bytes, of which the connections of one owner
// take at most share.
func NewBudget(bytes, share int64) *Budget {
	return &Budget{bytes: bytes, share: share, by: map[string]int64{}, conns: map[*Conn]struct{}{}}
}

// Conn returns owner's conn with its receive buffer's growth counted against b
// from here on. Call its Release once nothing reads it any more.
func (b *Budget) Conn(conn net.Conn, owner string) *Conn {
	c := &Conn{Conn: conn, budget: b, owner: owner, socket: socket(conn)}
	c.start = c.bufferSize()
	c.size = c.start
	return c
}

// grew counts what c's buffer has grown by, now that it has size bytes. When
// that is more than c may take, grew first takes back what idle connections
// hold and have no use for. If it still is, c's buffer is fixed at what it may
// have.
func (b *Budget) grew(c *Conn, size int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c.fixed.Load() {
		return
	}
	more := size - c.start - c.taken
	now := time.Since(epoch)
	for other := range b.conns {
		if more <= b.room(c.owner) {
			break
		}
		if other.idle(now) && (other.owner == c.owner || b.bytes-b.taken < b.share-b.by[c.owner]) {
			b.fix(other, 0)
		}
	}
	if room := b.room(c.owner); more > room {
		b.fix(c, c.taken+room)
		return
	}
	b.count(c, more)
}

// room is how much one connection of owner may take now: a quarter of what is
// left, so that the first few do not leave the next ones nothing.
func (b *Budget) room(owner string) int64 {
	return min(b.bytes-b.taken, b.share-b.by[owner]) / 4
}

func (b *Budget) count(c *Conn, bytes int64) {
	c.taken += bytes
	b.taken += bytes
	b.by[c.owner] += bytes
	if b.by[c.owner] == 0 {
		delete(b.by, c.owner)
	}
	if c.taken > 0 {
		b.conns[c] = struct{}{}
	} else {
		delete(b.conns, c)
	}
}

// fix sets c's buffer to its starting size and keep more bytes, or as near that
// as the kernel's rmem_max lets a program ask for. The kernel no longer grows a
// buffer whose size a program has set.
func (b *Budget) fix(c *Conn, keep int64) {
	size := int(c.start+keep) / 2 // the kernel doubles it
	_ = c.socket.Control(func(fd uintptr) {
		_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, size)
	})
	c.fixed.Store(true)
	b.count(c, min(max(c.bufferSize()-c.start, 0), keep)-c.taken)
}

// Conn is a connection whose receive buffer grows within a Budget. One
// goroutine at a time may call Read and Release.
type Conn struct {
	net.Conn
	budget *Budget
	owner  string
	socket syscall.RawConn // nil: no TCP socket
	start  int64           // the buffer's size when the budget took it on

	size    int64        // the buffer's size when Read last looked
	unseen  int64        // bytes read since then
	waiting atomic.Int64 // when the Read under way began, after epoch; 0 for none
	fixed   atomic.Bool  // the kernel no longer grows the buffer
	taken   int64        // of the budget, under its mu
}

// epoch is what Conn.waiting counts from.
var epoch = time.Now()

// idleAfter is how long a connection has had nothing to read before its share
// of the budget may go to another.
const idleAfter = time.Second

func (c *Conn) idle(now time.Duration) bool {
	since := c.waiting.Load()
	return since != 0 && now-time.Duration(since) > idleAfter
}

// Read reads from the connection. The kernel grows a buffer only for a reader
// that takes a good part of it at a time, so the size is looked at once every
// sixteenth of the buffer, which costs a bulk transfer next to nothing.
func (c *Conn) Read(p []byte) (int, error) {
	if c.socket == nil {
		return c.Conn.Read(p)
	}
	if c.size > c.start {
		c.waiting.Store(int64(time.Since(epoch)))
	}
	n, err := c.Conn.Read(p)
	c.waiting.Store(0)
	if c.unseen += int64(n); c.unseen >= c.size/16 && !c.fixed.Load() {
		c.unseen = 0
		if size := c.bufferSize(); size > c.size {
			c.size = size
			c.budget.grew(c, size)
		}
	}
	return n, err
}

func (c *Conn) bufferSize() int64 {
	var size int
	if c.socket != nil {
		_ = c.socket.Control(func(fd uintptr) {
			size, _ = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF)
		})
	}
	return int64(size)
}

// Release gives the budget back what the connection has taken of it.
func (c *Conn) Release() {
	c.budget.mu.Lock()
	defer c.budget.mu.Unlock()
	c.budget.count(c, -c.taken)
}

// socket is the TCP socket under conn, or nil.
func socket(conn net.Conn) syscall.RawConn {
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
