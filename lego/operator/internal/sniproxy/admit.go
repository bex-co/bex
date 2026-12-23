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

package sniproxy

import (
	"bufio"
	"net"
	"net/netip"
	"time"
)

// Logger is what a connection handler logs through: a logr.Logger, or a
// test's stub.
type Logger interface {
	Info(msg string, keysAndValues ...any)
	Error(err error, msg string, keysAndValues ...any)
}

// Admission is a client connection past its PROXY header that holds a slot of
// its client's per-source cap and one of its network's unfinished handshakes.
type Admission struct {
	// Reader reads the connection from the first byte after its PROXY header.
	Reader *bufio.Reader
	// Source is the real client address: the one a trusted peer's PROXY
	// header names, or the peer's own.
	Source netip.Addr
	// Start is when admission began; the handshake deadline counts from it.
	Start time.Time

	releaseSource, releaseHandshake func()
}

// ReleaseHandshake frees the handshake slot once the client has said what it
// wants. Release frees it too, so a handler may call both.
func (a *Admission) ReleaseHandshake() { a.releaseHandshake() }

// Release frees the handshake slot, then the source slot. A handler defers it.
func (a *Admission) Release() {
	a.releaseHandshake()
	a.releaseSource()
}

// Admit opens one client connection for both SNI proxies' handlers
// (w22/m1217). Its steps keep this order:
//
//  1. The read deadline comes before any read: the first bytes get
//     PreHeaderTimeout, so a client that sends nothing is closed then, and a
//     slowloris connection cannot hold a goroutine and a file descriptor
//     (codex-security #2, R25-12).
//  2. The PROXY header, which only a trusted peer may send, names the real
//     client.
//  3. That client takes a slot of its per-source cap (finding 6), and then
//     one of its network's unfinished handshakes, so stalled handshakes cannot
//     fill the global cap for the whole handshake deadline. Both come before
//     the handler reads its protocol or dials a backend, so a shed
//     connection opens no backend dial.
//
// Admit returns false when the connection is to be closed: why is logged, and
// a cap that sheds it is metered. Otherwise the handler defers Release.
func Admit(conn net.Conn, trusted []netip.Prefix, limiter *Limiter, meter *ByteMeter, log Logger) (*Admission, bool) {
	start := time.Now()
	_ = conn.SetReadDeadline(start.Add(PreHeaderTimeout()))
	reader := bufio.NewReader(conn)
	source, err := ReadProxySource(reader, conn.RemoteAddr(), trusted)
	if err != nil {
		log.Info("invalid PROXY protocol header", "err", err)
		return nil, false
	}
	releaseSource, ok := limiter.AcquireSource(source)
	if !ok {
		meter.Reject(ScopeSource)
		log.Info("connection rejected: per-source limit reached", "source", source.String())
		return nil, false
	}
	releaseHandshake, ok := limiter.AcquireHandshake(source)
	if !ok {
		meter.Reject(ScopeHandshake)
		log.Info("connection rejected: handshake limit reached", "source", source.String())
		releaseSource()
		return nil, false
	}
	return &Admission{
		Reader: reader, Source: source, Start: start,
		releaseSource: releaseSource, releaseHandshake: releaseHandshake,
	}, true
}
