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

package logforward

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bex-co/bex/lego/types/netutil"
)

// Dialer opens a connection to a destination endpoint.
type Dialer func(ctx context.Context, endpoint string) (net.Conn, error)

// DialTLS is the production dialer: TLS over TCP to host:port, resolving the
// host and refusing, at this dial, any non-public address (ADR129 D3). It
// verifies the endpoint's certificate against the system roots.
func DialTLS(timeout time.Duration) Dialer {
	dial := netutil.SafeDialContext(timeout)
	return func(ctx context.Context, endpoint string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(endpoint)
		if err != nil {
			return nil, err
		}
		raw, err := dial(ctx, "tcp", endpoint)
		if err != nil {
			return nil, err
		}
		conn := tls.Client(raw, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		hs, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := conn.HandshakeContext(hs); err != nil {
			_ = raw.Close()
			return nil, err
		}
		return conn, nil
	}
}

// Spec names a destination: a workspace's endpoint and the token sent with
// every line. The workspace is part of the destination: two workspaces that
// name the same endpoint get a sender each, so neither one's lines or backlog
// reach or hold up the other's.
type Spec struct {
	Workspace string
	Endpoint  string
	Token     string
}

// key identifies a destination without keeping its token in a map key.
func (s Spec) key() string {
	sum := sha256.Sum256([]byte(s.Token))
	return s.Workspace + "|" + s.Endpoint + "|" + hex.EncodeToString(sum[:6])
}

// Options tune a Sender.
type Options struct {
	// Buffer bounds the lines waiting for a slow or down destination; past
	// it the oldest line is dropped and counted.
	Buffer int
	// WriteTimeout bounds one write.
	WriteTimeout time.Duration
	// MinBackoff and MaxBackoff bound the wait between dials.
	MinBackoff, MaxBackoff time.Duration
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// HTTP posts to a Datadog or Loggly intake (https.go); nil is
	// NewHTTPClient.
	HTTP *http.Client
}

func (o Options) withDefaults() Options {
	if o.Buffer <= 0 {
		o.Buffer = 10000
	}
	if o.WriteTimeout <= 0 {
		o.WriteTimeout = 10 * time.Second
	}
	if o.MinBackoff <= 0 {
		o.MinBackoff = time.Second
	}
	if o.MaxBackoff <= 0 {
		o.MaxBackoff = time.Minute
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

type queued struct {
	msg []byte
	at  time.Time
}

// Sender delivers framed lines to one destination over one TLS connection,
// from a bounded queue: a destination that is down or slow costs only its own
// queue, and the oldest line is dropped, and counted, past the bound
// (ADR129 D5). Delivery is at most once: a line that fails to write after a
// reconnect is dropped and counted, never replayed.
type Sender struct {
	spec Spec
	prov *provider // nil for a syslog destination
	dial Dialer
	opt  Options
	m    *Metrics

	mu      sync.Mutex
	queue   []queued
	wake    chan struct{}
	failing atomic.Bool
	closed  bool
	stop    chan struct{}
	done    chan struct{}
}

// NewSender starts a sender for spec; Close stops it.
func NewSender(spec Spec, dial Dialer, opt Options, m *Metrics) *Sender {
	s := &Sender{spec: spec, prov: providerOf(spec.Endpoint), dial: dial, opt: opt.withDefaults(), m: m, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	if s.prov != nil && s.opt.HTTP == nil {
		s.opt.HTTP = NewHTTPClient(10 * time.Second)
	}
	go s.run()
	return s
}

// Enqueue queues an encoded message (Encode) for delivery, dropping the
// oldest queued line when the buffer is full. It never blocks.
func (s *Sender) Enqueue(msg []byte) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if len(s.queue) >= s.opt.Buffer {
		s.queue = s.queue[1:]
		s.m.dropped("overflow")
	}
	s.queue = append(s.queue, queued{msg: msg, at: s.opt.Now()})
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Failing reports whether the last dial or write to the destination failed.
func (s *Sender) Failing() bool { return s.failing.Load() }

// OldestAge is the age of the oldest line waiting, zero when none is.
func (s *Sender) OldestAge() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		return 0
	}
	return s.opt.Now().Sub(s.queue[0].at)
}

// Close stops the sender. Lines still queued are dropped and counted.
func (s *Sender) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	n := len(s.queue)
	s.queue = nil
	s.mu.Unlock()
	for range n {
		s.m.dropped("closed")
	}
	close(s.stop)
	<-s.done
}

// putBackBatch returns an undelivered batch to the head of the queue; lines
// past the bound, the oldest of them, are dropped and counted.
func (s *Sender) putBackBatch(batch []queued) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(append(make([]queued, 0, len(batch)+len(s.queue)), batch...), s.queue...)
	for len(s.queue) > s.opt.Buffer {
		s.queue = s.queue[1:]
		s.m.dropped("overflow")
	}
}

// takeBatch removes up to the provider's line and byte limits from the head
// of the queue; at least one line is always taken when any is waiting.
func (s *Sender) takeBatch() []queued {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, size := 0, 0
	for n < len(s.queue) && n < s.prov.maxLines {
		if size += len(s.queue[n].msg) + 1; n > 0 && size > s.prov.maxBytes {
			break
		}
		n++
	}
	batch := append([]queued(nil), s.queue[:n]...)
	s.queue = s.queue[n:]
	return batch
}

// putBack returns a line to the head of the queue after a failed dial, unless
// the queue has filled meanwhile, when it is the oldest and so the one dropped.
func (s *Sender) putBack(q queued) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) >= s.opt.Buffer {
		s.m.dropped("overflow")
		return
	}
	s.queue = append([]queued{q}, s.queue...)
}

func (s *Sender) take() (queued, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		return queued{}, false
	}
	q := s.queue[0]
	s.queue = s.queue[1:]
	return q, true
}

func (s *Sender) run() {
	defer close(s.done)
	if s.prov != nil {
		s.runHTTPS()
		return
	}
	var conn net.Conn
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()
	backoff := s.opt.MinBackoff
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.stop
		cancel()
	}()
	for {
		select {
		case <-s.wake:
		case <-s.stop:
			return
		}
		for {
			q, ok := s.take()
			if !ok {
				break
			}
			if conn == nil {
				c, err := s.dial(ctx, s.spec.Endpoint)
				if err != nil {
					s.m.failure(errReason(err))
					s.failing.Store(true)
					// The line waits in the bounded queue; lines keep queueing
					// meanwhile and the oldest drop past the bound.
					s.putBack(q)
					if !s.sleep(backoff) {
						return
					}
					if backoff *= 2; backoff > s.opt.MaxBackoff {
						backoff = s.opt.MaxBackoff
					}
					continue
				}
				conn, backoff = c, s.opt.MinBackoff
			}
			_ = conn.SetWriteDeadline(s.opt.Now().Add(s.opt.WriteTimeout))
			if _, err := conn.Write(Frame(q.msg)); err != nil {
				s.m.failure("write")
				s.failing.Store(true)
				s.m.dropped("write")
				_ = conn.Close()
				conn = nil
				continue
			}
			s.failing.Store(false)
			s.m.sentLine()
		}
	}
}

// sleep waits d or until Close; it reports whether the sender still runs.
func (s *Sender) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-s.stop:
		return false
	}
}

// errReason is the bounded label of a dial failure.
func errReason(err error) string {
	switch {
	case errors.Is(err, netutil.ErrBlockedAddress):
		return "blocked_address"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		return "tls"
	}
	return "dial"
}
