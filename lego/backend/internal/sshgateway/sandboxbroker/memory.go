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
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

const (
	kib int64 = 1 << 10
	mib int64 = 1 << 20
)

// The memory this replica's sandbox connections may hold, over both entries
// (ADR122 D6 item 8, Memory). The gateway's limit has to cover Total beside
// its SSH and exec sessions and its sockets.
const (
	defaultMemoryTotal        = 1280 * mib
	defaultMemoryPerWorkspace = 896 * mib
	defaultMemoryPerSandbox   = 768 * mib
)

const (
	// connMemory is one connection with one request at a time: its
	// goroutines, its TLS state and copy buffers on both sides. Every admitted
	// connection counts for it, and none is refused for it: ConnLimits bound
	// their number.
	connMemory = 96 * kib
	// h2StreamMemory is one HTTP/2 request in flight, its smallest copy buffer
	// included.
	h2StreamMemory = 32 * kib
	// freeHeaderBytes of a request's or a response's headers are part of the
	// two above. Longer ones count for their whole size.
	freeHeaderBytes = 8 * kib
	// h2SandboxMemory is what a sandbox's first HTTP/2 connection may hold;
	// its n-th gets an n-th of it (h2ShareOf).
	h2SandboxMemory = 96 * mib
	// h1HeaderMemory does the same for the response headers of its HTTP/1.1
	// connections.
	h1HeaderMemory = 64 * mib

	maxHeaderBytes  = 1 * mib // what net/http's server takes
	minHeaderBytes  = 64 * kib
	minH1RespHeader = 32 * kib

	copyBufferBytes    = 32 * kib
	minCopyBufferBytes = 4 * kib
)

// memoryLimits bound a memoryLedger; a zero field uses the default.
type memoryLimits struct {
	total, perWorkspace, perSandbox int64
}

func (l memoryLimits) orDefault() memoryLimits {
	if l.total == 0 {
		l.total = defaultMemoryTotal
	}
	if l.perWorkspace == 0 {
		l.perWorkspace = defaultMemoryPerWorkspace
	}
	if l.perSandbox == 0 {
		l.perSandbox = defaultMemoryPerSandbox
	}
	return l
}

// memoryLedger counts what this replica's sandbox connections may hold in its
// memory at most, so that a sandbox or a workspace at its own bound leaves room
// for the others. It counts a bound before it is given out, never what is in
// use. Its zero value is ready.
type memoryLedger struct {
	limits memoryLimits

	mu          sync.Mutex
	total       int64
	byWorkspace map[string]int64
	bySandbox   map[string]*sandboxMemory
}

// sandboxMemory is one sandbox Pod's part of the ledger.
type sandboxMemory struct {
	held int64
	// h1 and h2 are its terminated connections by protocol.
	h1, h2 int
}

// memoryAccount is the ledger as one sandbox's connections use it.
type memoryAccount struct {
	ledger             *memoryLedger
	workspace, sandbox string
}

func (l *memoryLedger) account(workspace, podUID string) memoryAccount {
	return memoryAccount{ledger: l, workspace: workspace, sandbox: podUID}
}

// owner is the account's sandbox as its relayed connections name it.
func (a memoryAccount) owner() sshgateway.RelayOwner {
	return sshgateway.RelayOwner{Workspace: a.workspace, Sandbox: a.sandbox}
}

// add moves n bytes and the connection counts. The caller holds the lock.
func (a memoryAccount) add(n int64, h1, h2 int) {
	l := a.ledger
	if l.byWorkspace == nil {
		l.byWorkspace, l.bySandbox = map[string]int64{}, map[string]*sandboxMemory{}
	}
	s := l.bySandbox[a.sandbox]
	if s == nil {
		s = &sandboxMemory{}
		l.bySandbox[a.sandbox] = s
	}
	l.total += n
	l.byWorkspace[a.workspace] += n
	s.held += n
	s.h1 += h1
	s.h2 += h2
	if l.byWorkspace[a.workspace] == 0 {
		delete(l.byWorkspace, a.workspace)
	}
	if *s == (sandboxMemory{}) {
		delete(l.bySandbox, a.sandbox)
	}
}

// room is what the sandbox may still take, and its part so far. A connection's
// share, which it keeps for as long as it is open, leaves an eighth of each
// limit to what requests take. The caller holds the lock.
func (a memoryAccount) room(forShare bool) (int64, sandboxMemory) {
	l, limits := a.ledger, a.ledger.limits.orDefault()
	var s sandboxMemory
	if held := l.bySandbox[a.sandbox]; held != nil {
		s = *held
	}
	left := func(limit, held int64) int64 {
		if forShare {
			limit -= limit / 8
		}
		return limit - held
	}
	return max(0, min(left(limits.perSandbox, s.held), left(limits.perWorkspace, l.byWorkspace[a.workspace]), left(limits.total, l.total))), s
}

// lease counts n bytes and the connections until the returned function, to be
// called once, gives them back. The caller holds the lock.
func (a memoryAccount) lease(n int64, h1, h2 int) (release func()) {
	a.add(n, h1, h2)
	return func() {
		a.ledger.mu.Lock()
		defer a.ledger.mu.Unlock()
		a.add(-n, -h1, -h2)
	}
}

// hold counts an admitted connection's connMemory, whether or not there is
// room for it.
func (a memoryAccount) hold() (release func()) {
	a.ledger.mu.Lock()
	defer a.ledger.mu.Unlock()
	return a.lease(connMemory, 0, 0)
}

// take counts n bytes, or reports that there is no room for them.
func (a memoryAccount) take(n int64) (release func(), ok bool) {
	a.ledger.mu.Lock()
	defer a.ledger.mu.Unlock()
	if room, _ := a.room(false); n > room {
		return nil, false
	}
	return a.lease(n, 0, 0), true
}

// await is take that waits for room until ctx ends. It looks less and less
// often, since every request of a sandbox may be waiting.
func (a memoryAccount) await(ctx context.Context, n int64) (release func(), err error) {
	for wait := minRoomPoll; ; wait = min(2*wait, maxRoomPoll) {
		if release, ok := a.take(n); ok {
			return release, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

const (
	minRoomPoll = 20 * time.Millisecond
	maxRoomPoll = time.Second
)

// takeCopyBuffer counts a response's copy buffer: 32 KiB, or 4 when the room
// left is for connections and requests.
func (a memoryAccount) takeCopyBuffer() (size int64, release func()) {
	a.ledger.mu.Lock()
	defer a.ledger.mu.Unlock()
	if room, _ := a.room(true); room < copyBufferBytes {
		return minCopyBufferBytes, func() {}
	}
	return copyBufferBytes, a.lease(copyBufferBytes, 0, 0)
}

// takeHeaders is take for a message's headers, of which freeHeaderBytes are
// already counted.
func (a memoryAccount) takeHeaders(h http.Header, line int) (release func(), ok bool) {
	n := int64(line)
	for k, vv := range h {
		for _, v := range vv {
			n += int64(len(k)+len(v)) + 32
		}
	}
	if n <= freeHeaderBytes {
		return func() {}, true
	}
	return a.take(n)
}

// takeH1 counts a terminated HTTP/1.1 connection and returns how many bytes of
// response headers it takes: 1 MiB, and less once the sandbox holds more than
// 64 of them.
func (a memoryAccount) takeH1() (respHeader int64, release func()) {
	a.ledger.mu.Lock()
	defer a.ledger.mu.Unlock()
	room, s := a.room(true)
	respHeader = min(maxHeaderBytes, h1HeaderMemory/int64(s.h1+1), room)
	if respHeader <= minH1RespHeader {
		return minH1RespHeader, a.lease(0, 1, 0)
	}
	return respHeader, a.lease(respHeader, 1, 0)
}

// takeH2 counts a terminated HTTP/2 connection's share, or reports that there
// is no room for the smallest one.
func (a memoryAccount) takeH2() (share h2Share, release func(), ok bool) {
	a.ledger.mu.Lock()
	defer a.ledger.mu.Unlock()
	room, s := a.room(true)
	share = h2ShareOf(min(h2SandboxMemory/int64(s.h2+1), room/2))
	if share.memory() > room {
		return h2Share{}, nil, false
	}
	return share, a.lease(share.memory(), 0, 1), true
}

// h2Share is what one terminated HTTP/2 connection may have in flight. A
// client waits at each of these bounds, or opens another connection: it learns
// streams and the upload windows from the connection's SETTINGS, and the
// upstream learns the download windows from its own.
type h2Share struct {
	streams int
	// uploadConn and uploadStream bound the request bytes the upstream has not
	// taken yet, download and downloadStream the response bytes the sandbox has
	// not taken yet, for the whole connection and for one stream.
	uploadConn, uploadStream int64
	download, downloadStream int64
	// upstreamConns bounds the connections to the upstream at once. One of
	// HTTP/2 carries many streams, one of HTTP/1.1 a request.
	upstreamConns int
	// header bounds a request's and a response's headers.
	header int64
}

// h2ShareOf divides memory. A sandbox's first connections get net/http's own
// 250 streams and 4 MiB response window for a stream, so that a download
// from a distant host is as fast as it was without a bound.
func h2ShareOf(memory int64) h2Share {
	const h1ConnMemory = 128 * kib
	forResponses := memory * 2 / 3
	download := clamp(forResponses, 64*kib, 32*mib)
	upload := clamp(memory/64, 64*kib, 1*mib)
	return h2Share{
		streams:    int(clamp(memory/3/h2StreamMemory, 8, 250)),
		uploadConn: upload,
		// A client may send 64 KiB before it reads the SETTINGS.
		uploadStream:   max(64*kib, upload/2),
		download:       download,
		downloadStream: min(4*mib, download/4),
		upstreamConns:  int(clamp(forResponses/h1ConnMemory, 2, DefaultMaxConnsPerPod)),
		header:         clamp(memory/96, minHeaderBytes, maxHeaderBytes),
	}
}

// uploadBufferMemory is what net/http's HTTP/2 client holds for as long as it
// sends one request body: a buffer of the upstream's largest frame, at most
// 512 KiB, or of the body when that is shorter.
func uploadBufferMemory(contentLength int64) int64 {
	const largest = 512 * kib
	if contentLength < 0 {
		return largest
	}
	return min(contentLength+1, largest)
}

func clamp(n, low, high int64) int64 { return min(max(n, low), high) }

// memory is the most the share's connection holds.
func (s h2Share) memory() int64 {
	return int64(s.streams)*h2StreamMemory + s.uploadConn + s.download + s.header
}

// errHeaderTooLarge ends an HTTP/1.1 request whose headers pass
// maxHeaderBytes, or the room the sandbox has left.
var errHeaderTooLarge = errors.New("sandbox broker: request headers too large")

// headerReader bounds what the headers of a connection's HTTP/1.1 requests
// hold, which http.ReadRequest does not. Between begin and end it counts what
// is read; a body passes uncounted.
type headerReader struct {
	r       io.Reader
	account memoryAccount

	counting bool
	read     int64
	counted  int64
	leases   []func()
}

func (h *headerReader) begin() {
	h.release()
	h.counting, h.read, h.counted = true, 0, freeHeaderBytes
}

func (h *headerReader) end() { h.counting = false }

// release gives back what the last request's headers counted for.
func (h *headerReader) release() {
	for _, release := range h.leases {
		release()
	}
	h.leases = nil
}

func (h *headerReader) Read(p []byte) (int, error) {
	if !h.counting {
		return h.r.Read(p)
	}
	if h.read >= maxHeaderBytes {
		return 0, errHeaderTooLarge
	}
	n, err := h.r.Read(p)
	h.read += int64(n)
	if h.read > h.counted {
		// Twice as much: a long line is copied once it is complete.
		release, ok := h.account.take(2 * h.counted)
		if !ok {
			return 0, errHeaderTooLarge
		}
		h.leases = append(h.leases, release)
		h.counted *= 2
	}
	return n, err
}

// windowConn is an HTTP/2 connection to an upstream that its share does not
// count. It can hold no more response bytes than it has read, up to its
// window, so it counts them as it reads, and waits while there is no room.
type windowConn struct {
	net.Conn
	account memoryAccount
	// patience is how long a read waits for room, after which it fails.
	patience time.Duration
	// open ends when the connection is closed.
	open  context.Context
	close context.CancelFunc

	mu sync.Mutex
	// window is what the connection may hold; at 0 nothing is counted.
	window, read, held int64
	leases             []func()
}

// windowStep is how much a windowConn counts at once.
const windowStep = 256 * kib

// newWindowConn returns conn as one that is closed when ctx ends.
func newWindowConn(ctx context.Context, conn net.Conn, account memoryAccount, patience time.Duration) *windowConn {
	c := &windowConn{Conn: conn, account: account, patience: patience}
	c.open, c.close = context.WithCancel(ctx)
	context.AfterFunc(c.open, func() { _ = c.Close() })
	return c
}

// count makes the connection count up to window bytes from here on.
func (c *windowConn) count(window int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.window = window
}

func (c *windowConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read += int64(n)
	for c.held < min(c.window, c.read) {
		step := min(windowStep, c.window-c.held)
		c.mu.Unlock()
		ctx, cancel := context.WithTimeout(c.open, c.patience)
		release, roomErr := c.account.await(ctx, step)
		cancel()
		c.mu.Lock()
		if roomErr != nil {
			return 0, roomErr
		}
		c.held += step
		c.leases = append(c.leases, release)
		if c.open.Err() != nil {
			c.releaseLocked()
		}
	}
	return n, err
}

func (c *windowConn) releaseLocked() {
	for _, release := range c.leases {
		release()
	}
	c.leases = nil
}

func (c *windowConn) Close() error {
	c.close()
	c.mu.Lock()
	c.releaseLocked()
	c.mu.Unlock()
	return c.Conn.Close()
}
