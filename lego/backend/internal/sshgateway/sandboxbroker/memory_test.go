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
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

func (l *memoryLedger) held() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total
}

// Each limit holds, and what is given back can be taken again.
func TestMemoryLedgerHoldsEachLimit(t *testing.T) {
	l := memoryLedger{limits: memoryLimits{total: 10, perWorkspace: 7, perSandbox: 5}}
	first, second, other := l.account("tea-1", "u1"), l.account("tea-1", "u2"), l.account("tea-2", "u3")
	take := func(a memoryAccount, n int64, want bool) func() {
		t.Helper()
		release, ok := a.take(n)
		if ok != want {
			t.Fatalf("%s took %d: %t, want %t", a.sandbox, n, ok, want)
		}
		return release
	}
	releases := []func(){take(first, 5, true)}
	take(first, 1, false)  // the sandbox's
	take(second, 3, false) // the workspace's
	releases = append(releases, take(second, 2, true))
	take(other, 4, false) // the replica's
	releases = append(releases, take(other, 3, true))
	for _, release := range releases {
		release()
	}
	if l.total != 0 || len(l.byWorkspace) != 0 || len(l.bySandbox) != 0 {
		t.Fatalf("after every release: total %d, workspaces %v, sandboxes %v", l.total, l.byWorkspace, l.bySandbox)
	}
	take(first, 5, true)
}

// A request that finds no room waits for it, and no longer than its context.
func TestMemoryAwaitWaitsForRoom(t *testing.T) {
	l := memoryLedger{limits: memoryLimits{total: 10, perWorkspace: 10, perSandbox: 10}}
	a := l.account("tea-1", "u1")
	release, ok := a.take(8)
	if !ok {
		t.Fatal("no room in an empty ledger")
	}
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := a.await(short, 5); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("await with no room = %v, want the context's end", err)
	}
	time.AfterFunc(50*time.Millisecond, release)
	if _, err := a.await(t.Context(), 5); err != nil {
		t.Fatalf("await once there is room: %v", err)
	}
}

// The first connections of a sandbox get what net/http gives any connection,
// later ones less, and all of them together leave room for the sandbox's
// requests and for another workspace's sandbox.
func TestH2SharesLeaveRoom(t *testing.T) {
	var l memoryLedger
	defaults := l.limits.orDefault()
	var shares []h2Share
	// One workspace's sandboxes, each opening HTTP/2 connections until it gets
	// no more.
	for sandboxes := range 4 {
		a := l.account("tea-1", fmt.Sprint(sandboxes))
		for {
			a.hold()
			share, _, ok := a.takeH2()
			if !ok {
				break
			}
			if share.memory() > l.held() {
				t.Fatalf("a share of %d bytes is not counted", share.memory())
			}
			if sandboxes == 0 {
				shares = append(shares, share)
			}
		}
		if sandboxes == 0 {
			if _, ok := a.take(defaults.perSandbox / 10); !ok {
				t.Error("connections alone left the sandbox's requests no room")
			}
		}
	}
	if l.held() > defaults.perWorkspace+int64(5*connMemory) {
		t.Errorf("one workspace holds %d MiB, want at most %d", l.held()/mib, defaults.perWorkspace/mib)
	}
	for i, share := range shares[:2] {
		if share.streams != 250 || share.downloadStream != 4*mib || share.header != 1*mib && i == 0 {
			t.Errorf("connection %d gets %+v, want net/http's 250 streams and 4 MiB a stream", i+1, share)
		}
	}
	// 16 busy connections of one sandbox: a coding agent's, its package
	// managers' and its tests'.
	if share := shares[15]; share.streams < 60 || share.downloadStream < 1*mib {
		t.Errorf("connection 16 gets %+v, want 60 streams and 1 MiB a stream", share)
	}
	if len(shares) < 300 {
		t.Errorf("a sandbox holds %d HTTP/2 connections, want 300", len(shares))
	}
	for i, share := range shares {
		if share.streams < 8 || share.uploadStream < 64*kib || share.uploadConn < 64*kib || share.download < 64*kib || share.header < minHeaderBytes {
			t.Fatalf("connection %d gets %+v", i+1, share)
		}
	}
	if share, _, ok := l.account("tea-2", "other").takeH2(); !ok || share.streams != 250 {
		t.Errorf("another workspace's first connection gets %+v, %t", share, ok)
	}
}

// memoryHarness is a transparent harness whose upstream serves handler, over
// HTTP/2 and HTTP/1.1, and the broker behind it.
func memoryHarness(t *testing.T, limits memoryLimits, handler http.HandlerFunc, tweak ...func(*http.Server)) (*transparentHarness, *Broker) {
	t.Helper()
	upstream := newUpstreamCA(t)
	srv := httptest.NewUnstartedServer(handler)
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{upstream.leaf(t, 1249, []string{"api.example.com"})}}
	for _, f := range tweak {
		f(srv.Config)
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	var b *Broker
	h := newTransparentHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, []sandbox.BrokerCredential{headerCred("c1")}, func(broker *Broker) {
		b = broker
		b.memory.limits = limits
		b.UpstreamRootCAs = upstream.pool
		b.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, srv.Listener.Addr().String())
		}
	})
	return h, b
}

// terminated opens a TLS connection to api.example.com through the broker.
func (h *transparentHarness) terminated(t *testing.T, protos ...string) *tls.Conn {
	t.Helper()
	status, body, raw, br := h.connect(t, "api.example.com:443", envoyHeaders(transparentDst))
	if status != http.StatusOK {
		t.Fatalf("CONNECT = %d %q", status, body)
	}
	cfg := h.clientTLS.Clone()
	cfg.ServerName, cfg.NextProtos = "api.example.com", protos
	conn := tls.Client(&bufferedConn{Conn: raw, r: br}, cfg)
	if err := conn.HandshakeContext(t.Context()); err != nil {
		t.Fatalf("TLS handshake: %v", err)
	}
	return conn
}

func oneConnTransport(conn net.Conn) *http.Transport {
	return &http.Transport{
		ForceAttemptHTTP2: true,
		DialTLSContext:    func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	}
}

func get(t *testing.T, tr *http.Transport, path string) *http.Response {
	t.Helper()
	return send(t, tr, http.MethodGet, path, nil)
}

func send(t *testing.T, tr *http.Transport, method, path string, body io.Reader) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, "https://api.example.com"+path, body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

// leaveRoom takes the room of the harness's sandbox but for n bytes, until
// the returned function gives it back.
func leaveRoom(t *testing.T, b *Broker, n int64) (release func()) {
	t.Helper()
	release, ok := b.memory.account("tea-1", "u1").take(defaultMemoryPerSandbox - b.memory.held() - n)
	if !ok {
		t.Fatal("no room to take")
	}
	return release
}

// waitReleased waits until b's connections have given back what they counted.
func waitReleased(t *testing.T, b *Broker) {
	t.Helper()
	if !waitHeld(b, 0) {
		t.Errorf("%d bytes stay counted once every connection has ended", b.memory.held())
	}
}

// waitHeld waits until b counts at most n bytes, and reports whether it does.
func waitHeld(b *Broker, n int64) bool {
	for range 500 {
		if b.memory.held() <= n {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func okHandler(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }

// The headers of an HTTP/1.1 request are bounded, by net/http's server's 1 MiB
// and by the sandbox's room, and one of ordinary size passes.
func TestH1RequestHeadersAreBounded(t *testing.T) {
	for name, tc := range map[string]struct {
		limits memoryLimits
		size   int64
		want   int
	}{
		"ordinary":      {size: 100 * kib, want: http.StatusOK},
		"past 1 MiB":    {size: 2 * mib, want: http.StatusRequestHeaderFieldsTooLarge},
		"past its room": {limits: memoryLimits{perSandbox: 512 * kib}, size: 400 * kib, want: http.StatusRequestHeaderFieldsTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			h, b := memoryHarness(t, tc.limits, okHandler)
			conn := h.terminated(t, "http/1.1")
			go func() {
				_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: api.example.com\r\n")
				line := "X-Filler: " + strings.Repeat("a", 4000) + "\r\n"
				for sent := int64(0); sent < tc.size; sent += int64(len(line)) {
					if _, err := io.WriteString(conn, line); err != nil {
						return
					}
				}
				_, _ = io.WriteString(conn, "\r\n")
			}()
			_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.want {
				t.Errorf("%d bytes of headers: %s, want %d", tc.size, resp.Status, tc.want)
			}
			body, _ := io.ReadAll(resp.Body)
			if refused := strings.HasPrefix(string(body), "bex sandbox broker:"); refused != (tc.want != http.StatusOK) {
				t.Errorf("%d bytes of headers: answered %q", tc.size, body)
			}
			_ = conn.NetConn().Close()
			waitReleased(t, b)
		})
	}
}

// An HTTP/2 request's headers count against the sandbox's room too, and the
// connection serves the next request.
func TestH2RequestHeadersAreCounted(t *testing.T) {
	h, b := memoryHarness(t, memoryLimits{}, okHandler)
	conn := h.terminated(t, "h2")
	tr := oneConnTransport(conn)
	if resp := get(t, tr, "/"); resp.StatusCode != http.StatusOK { // reads the connection's SETTINGS
		t.Fatalf("the first request: %s", resp.Status)
	}
	taken := leaveRoom(t, b, 100*kib)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.example.com/", nil)
	req.Header.Set("X-Filler", strings.Repeat("a", 200<<10))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("headers past the sandbox's room: %s, want 431", resp.Status)
	}
	_ = resp.Body.Close()
	taken()
	if resp := get(t, tr, "/"); resp.StatusCode != http.StatusOK {
		t.Errorf("the next request: %s", resp.Status)
	}
	_ = conn.NetConn().Close()
	waitReleased(t, b)
}

// So do a response's.
func TestResponseHeadersAreCounted(t *testing.T) {
	for _, proto := range []string{"h2", "http/1.1"} {
		t.Run(proto, func(t *testing.T) {
			h, b := memoryHarness(t, memoryLimits{}, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/long" {
					w.Header().Set("X-Filler", strings.Repeat("a", 200<<10))
				}
				okHandler(w, r)
			})
			conn := h.terminated(t, proto)
			tr := oneConnTransport(conn)
			_, _ = io.Copy(io.Discard, get(t, tr, "/").Body)
			idle := b.memory.held()
			resp := get(t, tr, "/long")
			_, _ = io.Copy(io.Discard, resp.Body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("with room: %s", resp.Status)
			}
			// The client reads the response's end before the broker gives its
			// headers back, and room measured in between grows by them.
			if !waitHeld(b, idle) {
				t.Fatalf("%d bytes stay counted after the response, want %d", b.memory.held(), idle)
			}
			defer leaveRoom(t, b, 100*kib)()
			if resp := get(t, tr, "/long"); resp.StatusCode != http.StatusBadGateway {
				t.Errorf("headers past the sandbox's room: %s, want 502", resp.Status)
			}
		})
	}
}

// An HTTP/2 upload waits for room and is then served whole.
func TestH2UploadWaitsForRoom(t *testing.T) {
	h, b := memoryHarness(t, memoryLimits{}, func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprint(w, n)
	})
	conn := h.terminated(t, "h2")
	tr := oneConnTransport(conn)
	_ = get(t, tr, "/")
	taken := leaveRoom(t, b, 100*kib)
	start := time.Now()
	time.AfterFunc(300*time.Millisecond, taken)
	// A reader of unknown length.
	resp := send(t, tr, http.MethodPost, "/", io.LimitReader(strings.NewReader(strings.Repeat("a", 1<<20)), 1<<20))
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "1048576" {
		t.Errorf("upload: %s %q", resp.Status, body)
	}
	if waited := time.Since(start); waited < 300*time.Millisecond {
		t.Errorf("the upload was sent after %s, before there was room", waited)
	}
	_ = conn.NetConn().Close()
	waitReleased(t, b)
}

// What the sandbox has not read of its responses stays with the upstream, past
// the connection's window.
func TestH2UnreadResponsesStayWithTheUpstream(t *testing.T) {
	const streams = 24
	var sent atomic.Int64
	h, b := memoryHarness(t, memoryLimits{}, func(w http.ResponseWriter, _ *http.Request) {
		buf := make([]byte, 32<<10)
		for range 8 * mib / int64(len(buf)) {
			n, err := w.Write(buf)
			if err != nil {
				return
			}
			sent.Add(int64(n))
		}
	})
	conn := h.terminated(t, "h2")
	tr := oneConnTransport(conn)
	// Small next to what is bounded below, and large enough that reading 192 MiB
	// through it takes a loaded machine well under send's 20 seconds.
	tr.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: 16 << 10}
	bodies := make([]io.ReadCloser, streams)
	for i := range bodies {
		bodies[i] = get(t, tr, "/").Body
	}
	last := int64(-1)
	for now := sent.Load(); now != last; now = sent.Load() {
		last = now
		time.Sleep(300 * time.Millisecond)
	}
	// The window, and what net/http and the sockets hold on the way.
	if want := h2ShareOf(h2SandboxMemory).download + 16*mib; last > want {
		t.Errorf("the upstream sent %d MiB to a sandbox that read nothing, want at most %d", last/mib, want/mib)
	}
	// The rest comes once it reads.
	var wg sync.WaitGroup
	for i, body := range bodies {
		wg.Go(func() {
			if n, err := io.Copy(io.Discard, body); n != 8*mib || err != nil {
				t.Errorf("response %d: %d bytes, %v", i, n, err)
			}
		})
	}
	wg.Wait()
	_ = conn.NetConn().Close()
	waitReleased(t, b)
}

// Each further HTTP/2 connection to the upstream counts what it may hold.
func TestFurtherUpstreamConnectionsAreCounted(t *testing.T) {
	const streams = 4
	h, b := memoryHarness(t, memoryLimits{}, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, 8*mib))
	}, func(srv *http.Server) { srv.HTTP2 = &http.HTTP2Config{MaxConcurrentStreams: 1} })
	conn := h.terminated(t, "h2")
	tr := oneConnTransport(conn)
	tr.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: 1024}
	for range streams {
		get(t, tr, "/")
	}
	share := h2ShareOf(h2SandboxMemory)
	want := connMemory + share.memory() + streams*copyBufferBytes + (streams-1)*share.downloadStream
	for range 500 {
		if b.memory.held() >= want {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := b.memory.held(); got < want {
		t.Errorf("%d unread responses on as many upstream connections count %d MiB, want %d", streams, got/mib, want/mib)
	}
	_ = conn.NetConn().Close()
	waitReleased(t, b)
}

// A client learns its connection's share from the SETTINGS the connection
// opens with.
func TestH2ConnectionAnnouncesItsShare(t *testing.T) {
	h, b := memoryHarness(t, memoryLimits{}, okHandler)
	announced := func() map[uint16]uint32 {
		t.Helper()
		conn := h.terminated(t, "h2")
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.WriteString(conn, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00"); err != nil {
			t.Fatal(err)
		}
		head := make([]byte, 9)
		if _, err := io.ReadFull(conn, head); err != nil {
			t.Fatal(err)
		}
		const settingsFrame = 4
		if head[3] != settingsFrame {
			t.Fatalf("the connection opens with frame type %d, want SETTINGS", head[3])
		}
		payload := make([]byte, int(head[0])<<16|int(head[1])<<8|int(head[2]))
		if _, err := io.ReadFull(conn, payload); err != nil {
			t.Fatal(err)
		}
		settings := map[uint16]uint32{}
		for ; len(payload) >= 6; payload = payload[6:] {
			settings[binary.BigEndian.Uint16(payload)] = binary.BigEndian.Uint32(payload[2:])
		}
		return settings
	}
	const maxConcurrentStreams, initialWindowSize = 3, 4
	if got := announced(); got[maxConcurrentStreams] != 250 || got[initialWindowSize] != 512<<10 {
		t.Errorf("a sandbox's first connection announces %v, want 250 streams of 512 KiB", got)
	}
	for range 200 {
		if _, _, ok := b.memory.account("tea-1", "u1").takeH2(); !ok {
			t.Fatal("no room for 200 connections")
		}
	}
	if got := announced(); got[maxConcurrentStreams] != 8 || got[initialWindowSize] != 64<<10 {
		t.Errorf("a sandbox's 202nd connection announces %v, want 8 streams of 64 KiB", got)
	}
}

// A response with no body ends with its headers, as a gRPC error does.
func TestH2EmptyResponseEndsWithItsHeaders(t *testing.T) {
	h, _ := memoryHarness(t, memoryLimits{}, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	// net/http's client reads a length of 0 from END_STREAM on the headers,
	// and -1 from anything that comes after them.
	if resp := get(t, oneConnTransport(h.terminated(t, "h2")), "/"); resp.ContentLength != 0 {
		t.Errorf("ContentLength = %d, want 0", resp.ContentLength)
	}
}

// With no room for another HTTP/2 connection, a client that speaks both gets
// HTTP/1.1 and its requests are served.
func TestNoRoomForH2FallsBackToH1(t *testing.T) {
	h, _ := memoryHarness(t, memoryLimits{perSandbox: 512 * kib}, okHandler)
	conn := h.terminated(t, "h2", "http/1.1")
	if got := conn.ConnectionState().NegotiatedProtocol; got != "http/1.1" {
		t.Fatalf("negotiated %q with no room for HTTP/2", got)
	}
	for range 3 {
		if resp := get(t, oneConnTransport(conn), "/"); resp.StatusCode != http.StatusOK {
			t.Fatalf("GET over HTTP/1.1: %s", resp.Status)
		}
		conn = h.terminated(t, "h2", "http/1.1")
	}
}

// An upstream connection a share does not count takes room as it reads, up to
// its window, waits while there is none, and gives all of it back.
func TestWindowConnCountsWhatItReads(t *testing.T) {
	l := memoryLedger{limits: memoryLimits{total: 1 * mib, perWorkspace: 1 * mib, perSandbox: 1 * mib}}
	a := l.account("tea-1", "u1")
	near, far := net.Pipe()
	c := newWindowConn(t.Context(), near, a, time.Minute)
	defer c.Close()
	buf := make([]byte, 64*kib)
	read := func(n int) error {
		go func() { _, _ = far.Write(make([]byte, n)) }()
		_, err := io.ReadFull(c, buf[:n])
		return err
	}
	if err := read(1000); err != nil || l.held() != 0 {
		t.Fatalf("before count: %v, %d bytes counted", err, l.held())
	}
	c.count(512 * kib)
	for range 16 {
		if err := read(64 << 10); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.held(); got != 512*kib {
		t.Fatalf("after 1 MiB the connection counts %d KiB, want its window's 512", got/kib)
	}

	near, far = net.Pipe()
	second := newWindowConn(t.Context(), near, a, time.Minute)
	second.count(1 * mib)
	taken, _ := a.take(512 * kib)
	done := make(chan error, 1)
	go func() {
		_, err := second.Read(make([]byte, 10))
		done <- err
	}()
	_, _ = far.Write([]byte("0123456789"))
	select {
	case err := <-done:
		t.Fatalf("read with no room returned: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	taken()
	if err := <-done; err != nil {
		t.Fatalf("read once there is room: %v", err)
	}
	_ = second.Close()
	_ = c.Close()
	if l.held() != 0 {
		t.Fatalf("%d bytes stay counted after both closed", l.held())
	}
}

// An upstream connection ends with the sandbox's connection it was opened for,
// though a stream on it is still ending, and gives back what it counted.
func TestWindowConnEndsWithTheSandboxConnection(t *testing.T) {
	var l memoryLedger
	sandboxConn, end := context.WithCancel(t.Context())
	near, far := net.Pipe()
	c := newWindowConn(sandboxConn, near, l.account("tea-1", "u1"), time.Minute)
	c.count(1 * mib)
	go func() { _, _ = far.Write([]byte("hello")) }()
	if _, err := io.ReadFull(c, make([]byte, 5)); err != nil || l.held() == 0 {
		t.Fatalf("read: %v, %d bytes counted", err, l.held())
	}
	end()
	_ = far.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := far.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("the upstream reads %v once the sandbox's connection has ended, want EOF", err)
	}
	if l.held() != 0 {
		t.Fatalf("%d bytes stay counted", l.held())
	}
}

func TestUploadBufferMemory(t *testing.T) {
	for length, want := range map[int64]int64{-1: 512 * kib, 0: 1, 100: 101, 10 * mib: 512 * kib} {
		if got := uploadBufferMemory(length); got != want {
			t.Errorf("uploadBufferMemory(%d) = %d, want %d", length, got, want)
		}
	}
}
