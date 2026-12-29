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

package sockbuf

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// tcpPair returns the two ends of one loopback TCP connection.
func tcpPair(t *testing.T) (near, far net.Conn) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the socket options are Linux's")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	far, err = net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	near, err = ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = near.Close(); _ = far.Close() })
	return near, far
}

func TestBoundUnsentReachesTheSocketUnderTLS(t *testing.T) {
	near, _ := tcpPair(t)
	BoundUnsent(tls.Client(near, &tls.Config{ServerName: "unused.example.com"}))
	raw, err := near.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var bound int
	var optErr error
	if err := raw.Control(func(fd uintptr) {
		bound, optErr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpNotsentLowat)
	}); err != nil || optErr != nil {
		t.Fatal(err, optErr)
	}
	if bound != MaxUnsent {
		t.Fatalf("the socket leaves up to %d bytes waiting, want %d", bound, MaxUnsent)
	}
}

// pump sends bytes from far to conn, which reads them as a relay does, and
// fails unless they arrive as they were sent. It ends early once done says so.
func pump(t *testing.T, conn *Conn, far net.Conn, size int, done func() bool) {
	t.Helper()
	block := make([]byte, 256<<10)
	for i := range block {
		block[i] = byte(i % 251)
	}
	stop := make(chan struct{})
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for n := 0; n < size; n += len(block) {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := far.Write(block); err != nil {
				return
			}
		}
		_ = far.(*net.TCPConn).CloseWrite()
	}()
	defer func() {
		close(stop)
		_ = far.Close()
		<-sent
	}()
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	got := make([]byte, 0, len(block))
	for total := 0; total < size && !done(); total += len(got) {
		n, err := io.ReadFull(conn, got[:len(block)])
		got = got[:n]
		if err != nil {
			t.Fatalf("after %d bytes: %v", total+n, err)
		}
		if !bytes.Equal(got, block) {
			t.Fatalf("the bytes after %d differ from those sent", total)
		}
	}
}

func TestABufferGrowsWithinTheBudgetAndGivesItBack(t *testing.T) {
	near, far := tcpPair(t)
	b := NewBudget(1<<30, 1<<30)
	conn := b.Conn(near, "tea-one")
	start := conn.bufferSize()
	pump(t, conn, far, 1<<30, func() bool { return conn.taken > 0 })
	if conn.taken == 0 {
		t.Fatalf("the buffer is still %d bytes: the kernel no longer sizes it", start)
	}
	if grown := conn.size - start; b.taken != grown || b.by["tea-one"] != grown {
		t.Errorf("the budget counts %d bytes, %d of them the owner's, for a buffer that grew by %d", b.taken, b.by["tea-one"], grown)
	}
	conn.Release()
	conn.Release()
	if b.taken != 0 || len(b.by) != 0 || len(b.conns) != 0 {
		t.Errorf("after the release the budget still counts %d bytes, %v and %d connections", b.taken, b.by, len(b.conns))
	}
}

func TestWithoutBudgetABufferKeepsItsSizeAndEveryByteArrives(t *testing.T) {
	near, far := tcpPair(t)
	b := NewBudget(0, 0)
	conn := b.Conn(near, "tea-one")
	pump(t, conn, far, 64<<20, func() bool { return false })
	if size := conn.bufferSize(); size != conn.start {
		t.Errorf("the buffer went from %d to %d bytes", conn.start, size)
	}
	if !conn.fixed.Load() {
		t.Error("the kernel never grew the buffer, so nothing was checked")
	}
	if b.taken != 0 {
		t.Errorf("the budget counts %d bytes", b.taken)
	}
}

// grow is what Read does once the kernel has given conn's buffer more bytes. It
// reports whether the buffer may go on growing.
func grow(conn *Conn, more int64) bool {
	conn.budget.grew(conn, conn.start+conn.taken+more)
	return !conn.fixed.Load()
}

// over is how much conn's buffer is over its starting size, by the kernel's
// word and by the budget's.
func over(conn *Conn) (buffer, counted int64) { return conn.bufferSize() - conn.start, conn.taken }

func TestAConnectionTakesAtMostAQuarterOfWhatIsLeft(t *testing.T) {
	const unit = 16 << 10
	b := NewBudget(1<<30, 16*unit)
	open := func(owner string) *Conn {
		near, _ := tcpPair(t)
		return b.Conn(near, owner)
	}

	first, second, other := open("tea-one"), open("tea-one"), open("tea-two")
	if !grow(first, 4*unit) {
		t.Fatal("a quarter of an owner's share was refused")
	}
	// A quarter of the 12 units left is 3.
	if grow(second, 4*unit) {
		t.Error("a connection took more than a quarter of what its owner had left")
	}
	if buffer, counted := over(second); buffer != 3*unit || counted != 3*unit {
		t.Errorf("it has %d bytes over its start and %d counted, want the quarter, %d", buffer, counted, 3*unit)
	}
	if grow(second, 1) {
		t.Error("a buffer whose size is fixed grew again")
	}
	if !grow(other, 4*unit) {
		t.Error("what one owner had taken was missing from another's share")
	}
	first.Release()
	if third := open("tea-one"); !grow(third, 3*unit) {
		t.Error("what a connection released was not there for the next")
	}
}

func TestTheOwnersTogetherStayWithinTheBudget(t *testing.T) {
	const unit = 16 << 10
	b := NewBudget(8*unit, 8*unit)
	var taken int64
	for _, owner := range []string{"tea-one", "tea-two", "tea-three", "tea-four", "tea-five", "tea-six"} {
		near, _ := tcpPair(t)
		conn := b.Conn(near, owner)
		grow(conn, 8*unit)
		buffer, _ := over(conn)
		taken += buffer
	}
	if taken > 8*unit || taken < 6*unit {
		t.Errorf("six owners' buffers grew by %d bytes, want most of the budget's %d and no more", taken, 8*unit)
	}
}

func TestAnIdleConnectionGivesItsShareToOneInUse(t *testing.T) {
	const unit = 64 << 10
	b := NewBudget(4*unit, 4*unit)
	open := func() *Conn {
		near, _ := tcpPair(t)
		return b.Conn(near, "tea-one")
	}
	idle := open()
	if !grow(idle, unit) {
		t.Fatal("the budget is smaller than it was made")
	}
	if early := open(); grow(early, unit) {
		t.Error("a connection that is not idle gave its share away")
	}
	b = NewBudget(4*unit, 4*unit)
	idle = open()
	grow(idle, unit)
	idle.waiting.Store(int64(time.Since(epoch) - 2*idleAfter))
	if inUse := open(); !grow(inUse, unit) {
		t.Error("a connection in use was refused while an idle one held a share")
	}
	if buffer, counted := over(idle); buffer != 0 || counted != 0 {
		t.Errorf("the idle connection still has %d bytes over its start, %d counted", buffer, counted)
	}
}

func TestOnlyAReadThatWaitsIsIdle(t *testing.T) {
	near, far := tcpPair(t)
	conn := NewBudget(1<<20, 1<<20).Conn(near, "tea-one")
	conn.size++ // as after the kernel grew the buffer
	read := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		read <- err
	}()
	for deadline := time.Now().Add(5 * time.Second); conn.waiting.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("a waiting read is not marked")
		}
	}
	if now := time.Since(epoch); conn.idle(now) || !conn.idle(now+2*idleAfter) {
		t.Error("a read is idle before it has waited idleAfter, or not after it")
	}
	if _, err := far.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := <-read; err != nil {
		t.Fatal(err)
	}
	if conn.idle(time.Since(epoch) + 2*idleAfter) {
		t.Error("a connection is idle with no read waiting")
	}
}

// A connection with no TCP socket, such as a test's pipe, is only passed on.
func TestAConnWithoutASocketIsLeftAsItIs(t *testing.T) {
	near, far := net.Pipe()
	defer func() { _ = near.Close(); _ = far.Close() }()
	BoundUnsent(near)
	conn := NewBudget(0, 0).Conn(near, "tea-one")
	defer conn.Release()
	go func() { _, _ = far.Write([]byte("hello")) }()
	got := make([]byte, 5)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hello" {
		t.Fatalf("read %q, %v", got, err)
	}
}
