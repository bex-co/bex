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
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Splice relays a tunnel both ways: what clientReader returns (the client's
// bytes, after any already buffered) to upstream, and what upstreamReader
// returns to client. It ends when the upstream's side ends, when either side
// fails, or once nothing has moved either way for idle (IdleWatch). A client
// that finishes sending half-closes the upstream, so the response can still
// drain. The tunnel has no lifetime of its own; a caller that wants one
// closes the connections. A side that pauses holds back the other's sender
// (BoundUnsent) and loses nothing.
func Splice(client net.Conn, clientReader io.Reader, upstream net.Conn, upstreamReader io.Reader, idle time.Duration) {
	BoundUnsent(client)
	BoundUnsent(upstream)
	closeBoth := func() {
		_ = client.Close()
		_ = upstream.Close()
	}
	watch := WatchIdle(idle, closeBoth)
	defer watch.Stop()
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_, err := io.Copy(upstream, watch.Reader(clientReader))
		if closer, ok := upstream.(interface{ CloseWrite() error }); ok && err == nil {
			_ = closer.CloseWrite()
			return
		}
		closeBoth()
	}()
	_, _ = io.Copy(client, watch.Reader(upstreamReader))
	closeBoth()
	<-sent
}

// maxUnsent is about how many bytes a relayed connection leaves waiting in the
// gateway's kernel memory for a peer that has paused; the rest stays with its
// sender. It is no cap on the send buffer, which still grows with what is in
// flight, so a distant peer keeps its throughput. The database proxies do the
// same (docs/ADR009-postgresql-management.md § Memory for what a proxy admits).
const maxUnsent = 32 << 10

// tcpNotsentLowat is Linux's TCP_NOTSENT_LOWAT, which package syscall lacks.
const tcpNotsentLowat = 0x19

// BoundUnsent applies maxUnsent to the TCP socket under conn, through the
// layers over it that have a NetConn method. A conn with no TCP socket, such
// as a test's pipe, is left as it is.
func BoundUnsent(conn net.Conn) {
	for runtime.GOOS == "linux" {
		switch c := conn.(type) {
		case *net.TCPConn:
			if raw, err := c.SyscallConn(); err == nil {
				_ = raw.Control(func(fd uintptr) {
					_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpNotsentLowat, maxUnsent)
				})
			}
			return
		case interface{ NetConn() net.Conn }:
			conn = c.NetConn()
		default:
			return
		}
	}
}

// IdleWatch ends a relayed byte stream once nothing has moved either way for
// its idle timeout. The gateway's outbound proxies copy each direction in its
// own goroutine. A deadline per direction would end a one-way download whose
// client sends nothing after its request (w8-routine/444), so both
// directions report to one watch instead. A peer that stops reading stalls
// the copy writing to it, so a stalled stream goes idle too.
type IdleWatch struct {
	idle   time.Duration
	expire func()
	start  time.Time
	// last is when bytes last moved, as time since start (monotonic).
	last atomic.Int64

	mu      sync.Mutex
	timer   *time.Timer
	stopped bool
}

// WatchIdle calls expire once nothing has touched the watch for idle.
func WatchIdle(idle time.Duration, expire func()) *IdleWatch {
	w := &IdleWatch{idle: idle, expire: expire, start: time.Now()}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.timer = time.AfterFunc(idle, w.check)
	return w
}

// Touch records that bytes moved.
func (w *IdleWatch) Touch() { w.last.Store(int64(time.Since(w.start))) }

// Reader returns r, touching the watch on every read that returns bytes.
func (w *IdleWatch) Reader(r io.Reader) io.Reader { return touchingReader{r: r, w: w} }

// Stop ends the watch without calling expire.
func (w *IdleWatch) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	w.timer.Stop()
}

func (w *IdleWatch) check() {
	w.mu.Lock()
	if w.stopped {
		w.mu.Unlock()
		return
	}
	if quiet := time.Since(w.start) - time.Duration(w.last.Load()); quiet < w.idle {
		w.timer.Reset(w.idle - quiet)
		w.mu.Unlock()
		return
	}
	w.stopped = true
	w.mu.Unlock()
	w.expire()
}

type touchingReader struct {
	r io.Reader
	w *IdleWatch
}

func (t touchingReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if n > 0 {
		t.w.Touch()
	}
	return n, err
}
