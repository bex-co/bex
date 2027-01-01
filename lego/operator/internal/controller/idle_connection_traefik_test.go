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

package controller

import (
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
	"sigs.k8s.io/yaml"
)

// TestIdleHTTP2ConnectionOnTheDeployedTraefik is w8-routine/570's actual-proxy
// gate. On bex's Traefik build, with the 400 s the tenant entrypoints keep an
// idle connection (traefik.values.yaml's respondingTimeouts.idleTimeout) scaled
// down, an HTTP/2 connection with no request on it ends that long after the
// last frame its client sent, a PING, a SETTINGS, an ACK of settings the server
// did not send, a WINDOW_UPDATE and one of an unknown type alike, and with no
// request before them too, as on Render's edge. bex.54 counts from the last
// answer, ends the connection for that ACK, and fails it. Opt-in: needs Docker.
func TestIdleHTTP2ConnectionOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to leave HTTP/2 connections to the deployed Traefik build idle")
	}
	const idle, step = 3 * time.Second, 2 * time.Second
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), edgeTraefikConfig{
		label: "idle-h2", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: append(traefikArgs, "--entryPoints.websecure.transport.respondingTimeouts.idleTimeout="+idle.String()),
	})
	for _, row := range []struct {
		name    string
		request bool
	}{{"after an answer", true}, {"with no request", false}} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			c := h2Dial(t, tlsBase)
			defer func() { _ = c.conn.Close() }()
			_ = c.conn.SetDeadline(time.Now().Add(30 * time.Second))
			if row.request {
				c.request(t, 1, true, "GET", "/")
				c.answer(t, 1, "the first request")
			}
			for _, send := range []func() error{
				func() error { return c.fr.WritePing(false, [8]byte{1}) },
				func() error { return c.fr.WriteSettings() },
				// One more than the server is waiting for, at least.
				func() error { return errors.Join(c.fr.WriteSettingsAck(), c.fr.WriteSettingsAck()) },
				func() error { return c.fr.WriteWindowUpdate(0, 1) },
				func() error { return c.fr.WriteRawFrame(0xbe, 0, 0, []byte("x")) },
			} {
				time.Sleep(step)
				if err := send(); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(step)
			c.request(t, 3, true, "GET", "/")
			c.answer(t, 3, "a request 12 s on") // fails on a GOAWAY
			time.Sleep(step)
			last := time.Now()
			if err := c.fr.WritePing(false, [8]byte{2}); err != nil {
				t.Fatal(err)
			}
			for {
				f, err := c.fr.ReadFrame()
				if err != nil {
					t.Fatalf("%v after the last frame, with no GOAWAY: %v", time.Since(last), err)
				}
				if f, ok := f.(*http2.GoAwayFrame); ok {
					if after := time.Since(last); f.ErrCode != http2.ErrCodeNo || after < idle || after > idle+time.Second {
						t.Fatalf("GOAWAY %v %v after the last frame, want NO_ERROR after %v", f.ErrCode, after, idle)
					}
					return
				}
			}
		})
	}
}

// TestHTTP2StreamsOnTheDeployedTraefik: with the flags the chart passes bex's
// Traefik build (traefik.values.yaml's additionalArguments), each tenant
// entrypoint announces that a connection may have 256 streams, as Render's
// edge does. Without http2.maxConcurrentStreams among them it announces
// Traefik's 250, and this fails. Opt-in: needs Docker.
func TestHTTP2StreamsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the HTTP/2 settings of the deployed Traefik build")
	}
	raw, err := os.ReadFile("../../../../deploy/gitops/base/values/traefik.values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		AdditionalArguments []string `json:"additionalArguments"`
	}
	if err := yaml.Unmarshal(raw, &values); err != nil {
		t.Fatal(err)
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), edgeTraefikConfig{
		label: "streams-h2", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: append(traefikArgs, values.AdditionalArguments...),
	})
	for _, ep := range []struct {
		name string
		dial func(t *testing.T) net.Conn
	}{
		{"websecure", func(t *testing.T) net.Conn { return h2DialRaw(t, tlsBase) }},
		// HTTP/2 with no TLS, by prior knowledge.
		{"web", func(t *testing.T) net.Conn { return rawDial(t, strings.TrimPrefix(base, "http://"), false) }},
	} {
		t.Run(ep.name, func(t *testing.T) {
			c := h2Start(t, ep.dial(t))
			defer func() { _ = c.conn.Close() }()
			f, err := c.fr.ReadFrame()
			if err != nil {
				t.Fatal(err)
			}
			settings, ok := f.(*http2.SettingsFrame)
			if !ok {
				t.Fatalf("the edge's first frame is %v, want its SETTINGS", f)
			}
			if got, _ := settings.Value(http2.SettingMaxConcurrentStreams); got != 256 {
				t.Errorf("a connection may have %d streams, want Render's 256", got)
			}
		})
	}
}

// TestHTTP2FrameCutShortOnTheDeployedTraefik is w8-routine/574's actual-proxy
// gate. On bex's Traefik build, with the 15 s the tenant entrypoints give a
// request's silence (traefik.values.yaml's readGapTimeout) scaled down, a client
// that stops in the middle of a frame, or of its greeting, reads GOAWAY
// PROTOCOL_ERROR twice that after its last byte, or after the last answer, and
// one whose header block does not end has its stream reset after the 15 s
// first, as on Render's edge. A PING and a body's DATA frame whose bytes keep
// coming are read however slow they are. bex.57 waits for the idle timeout,
// resets the slow body, closes on the greeting, and fails it. Opt-in: needs
// Docker.
func TestHTTP2FrameCutShortOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to cut HTTP/2 frames short on the deployed Traefik build")
	}
	const gap, slow = 2 * time.Second, 500 * time.Millisecond
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/late" {
			time.Sleep(3 * gap)
		}
		body, _ := io.ReadAll(req.Body)
		rw.Header().Set("X-Body", string(body))
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "cut-h2", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: append(traefikArgs, "--entryPoints.websecure.transport.respondingTimeouts.readGapTimeout="+gap.String()),
	})
	frame := func(write func(*http2.Framer) error) []byte {
		var buf bytes.Buffer
		if err := write(http2.NewFramer(&buf, nil)); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	ping := frame(func(fr *http2.Framer) error { return fr.WritePing(false, [8]byte{1}) })
	// send writes b, a byte each slow when it is slow, and returns when the last went out.
	send := func(t *testing.T, c h2Conn, b []byte, slowly bool) time.Time {
		t.Helper()
		step := len(b)
		if slowly {
			step = 1
		}
		for ; len(b) > 0; b = b[step:] {
			if slowly {
				time.Sleep(slow)
			}
			if _, err := c.conn.Write(b[:step]); err != nil {
				t.Fatal(err)
			}
		}
		return time.Now()
	}
	// ends reads until a frame ends stream, or the connection when it is 0,
	// with PROTOCOL_ERROR, which is due wait after from. The server's clock may
	// be ahead of from, which can be when the client read a frame of its.
	ends := func(t *testing.T, c h2Conn, stream uint32, from time.Time, wait time.Duration) time.Time {
		t.Helper()
		for {
			f, err := c.fr.ReadFrame()
			after := time.Since(from)
			if err != nil {
				t.Fatalf("%v after the last byte, with no frame that says why: %v", after, err)
			}
			var code http2.ErrCode
			switch f := f.(type) {
			case *http2.RSTStreamFrame:
				code = f.ErrCode
			case *http2.GoAwayFrame:
				code = f.ErrCode
			default:
				continue
			}
			if f.Header().StreamID != stream || code != http2.ErrCodeProtocol || after < wait-gap/10 || after > wait+time.Second {
				t.Fatalf("%v (%v) after %v, want PROTOCOL_ERROR on stream %d after %v", f, code, after, stream, wait)
			}
			return time.Now()
		}
	}
	for _, row := range []struct {
		name string
		read func(t *testing.T, c h2Conn)
	}{
		{"half a frame's header", func(t *testing.T, c h2Conn) {
			ends(t, c, 0, send(t, c, ping[:5], false), 2*gap)
		}},
		{"a slow PING, and then a part of one", func(t *testing.T, c h2Conn) {
			send(t, c, ping, true) // longer than a frame's silence may be
			for {
				f, err := c.fr.ReadFrame()
				if err != nil {
					t.Fatalf("a PING of %v: %v", time.Duration(len(ping))*slow, err)
				}
				if f, ok := f.(*http2.PingFrame); ok && f.IsAck() {
					break
				}
			}
			ends(t, c, 0, send(t, c, ping[:12], false), 2*gap)
		}},
		{"no CONTINUATION", func(t *testing.T, c h2Conn) {
			sent := send(t, c, frame(func(fr *http2.Framer) error { return fr.WriteHeaders(http2.HeadersFrameParam{StreamID: 3}) }), false)
			ends(t, c, 0, ends(t, c, 3, sent, gap), 2*gap)
		}},
		{"a slow body", func(t *testing.T, c h2Conn) {
			c.request(t, 3, false, "POST", "/")
			data := frame(func(fr *http2.Framer) error { return fr.WriteData(3, true, []byte("0123456")) })
			send(t, c, data[:9], false)
			send(t, c, data[9:], true)
			fields := c.answer(t, 3, "a DATA frame a byte at a time")
			if !slices.Contains(fields, hpack.HeaderField{Name: "x-body", Value: "0123456"}) {
				t.Errorf("the app did not read the body: %v", fields)
			}
		}},
		{"an answer on its way", func(t *testing.T, c h2Conn) {
			c.request(t, 3, true, "GET", "/late")
			send(t, c, ping[:5], false)
			c.answer(t, 3, "an answer later than a frame's silence") // fails on a GOAWAY
			ends(t, c, 0, time.Now(), 2*gap)
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			c := h2Dial(t, tlsBase)
			defer func() { _ = c.conn.Close() }()
			_ = c.conn.SetDeadline(time.Now().Add(30 * time.Second))
			c.request(t, 1, true, "GET", "/")
			c.answer(t, 1, "the first request")
			row.read(t, c)
		})
	}
	t.Run("a preface with no SETTINGS", func(t *testing.T) {
		t.Parallel()
		conn := h2DialRaw(t, tlsBase)
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		c := h2Conn{conn, http2.NewFramer(conn, conn)}
		ends(t, c, 0, send(t, c, []byte(http2.ClientPreface), false), 2*gap)
	})
}

// TestHTTP2ClientWithNoWindowOnTheDeployedTraefik is w8-routine/578's
// actual-proxy gate. On bex's Traefik build, with the 60 s an answer waits for a
// window, four times the tenant entrypoints' readGapTimeout, scaled down, a
// client that opens no window for the rest of an answer has its stream reset
// with PROTOCOL_ERROR that long after the last byte that went out, or that the
// app sent, whether the stream's window is shut or the connection's, and the
// app's connection ends with it, as on Render's edge; the connection serves on.
// bex.62 holds each stream open, and fails it. Opt-in: needs Docker.
func TestHTTP2ClientWithNoWindowOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to stop reading HTTP/2 answers of the deployed Traefik build")
	}
	const gap, stall = time.Second, 4 * time.Second
	const pieces = 6
	sent, ended := make(chan time.Time, 1), make(chan time.Time, 1)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/big":
			_, _ = rw.Write(make([]byte, 1<<20))
		case "/stream":
			for range pieces {
				_, _ = io.WriteString(rw, "a piece of it")
				_ = http.NewResponseController(rw).Flush()
				time.Sleep(gap)
			}
			sent <- time.Now().Add(-gap)
			<-req.Context().Done()
			ended <- time.Now()
		default:
			_, _ = rw.Write(make([]byte, 2000))
		}
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "window-h2", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: append(traefikArgs, "--entryPoints.websecure.transport.respondingTimeouts.readGapTimeout="+gap.String()),
	})
	for _, row := range []struct {
		name, path string
		window     uint32 // the client's for a stream
		bytes      int    // what comes ahead of the reset
	}{
		{"a stream's window", "/", 100, 100},
		{"no window at all", "/", 0, 0},
		{"the connection's window", "/big", 1 << 21, 65535},
		{"the edge's own answer", "/%zz", 0, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			c := h2Dial(t, tlsBase)
			defer func() { _ = c.conn.Close() }()
			c.setWindow(t, row.window)
			_ = c.conn.SetWriteDeadline(time.Now().Add(time.Minute))
			asked := time.Now() // ahead of the edge's clock, where a loaded host reads last well behind it
			c.request(t, 3, true, "GET", row.path)
			n, last, reset := c.untilReset(t, stall/2)
			if n != row.bytes || reset {
				t.Fatalf("%d bytes came, a reset %v; want %d and none yet", n, reset, row.bytes)
			}
			if err := c.fr.WritePing(false, [8]byte{1}); err != nil {
				t.Fatal(err)
			}
			if row.window == 100 { // a byte more, and its time again
				asked = time.Now()
				if err := c.fr.WriteWindowUpdate(3, 1); err != nil {
					t.Fatal(err)
				}
				if n, last, reset = c.untilReset(t, stall/2+gap); n != 1 || reset {
					t.Fatalf("%d bytes came for a window of 1, a reset %v", n, reset)
				}
			}
			n, _, reset = c.untilReset(t, 2*stall)
			if after := time.Since(last); n != 0 || !reset || time.Since(asked) < stall || after > stall+gap {
				t.Fatalf("%d bytes more, a reset %v %v after the last and %v after it was asked for, want one after %v", n, reset, after, time.Since(asked), stall)
			}
			if err := c.fr.WriteWindowUpdate(0, 1<<20); err != nil {
				t.Fatal(err)
			}
			c.setWindow(t, 1<<20)
			_ = c.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
			c.request(t, 5, true, "GET", "/")
			c.answer(t, 5, "a request after the reset")
		})
	}
	t.Run("an app that keeps sending", func(t *testing.T) {
		t.Parallel()
		c := h2Dial(t, tlsBase)
		defer func() { _ = c.conn.Close() }()
		c.setWindow(t, 1)
		c.request(t, 3, true, "GET", "/stream")
		n, _, reset := c.untilReset(t, pieces*gap+2*stall)
		if n != 1 || !reset {
			t.Fatalf("%d bytes came, a reset %v; want 1 and one", n, reset)
		}
		if after := time.Since(<-sent); after < stall-gap/5 || after > stall+gap {
			t.Errorf("reset %v after the app's last piece, want %v", after, stall)
		}
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the app's connection stayed open")
		}
	})
}

// TestClientThatDoesNotReadOnTheDeployedTraefik is w8-routine/582's actual-proxy
// gate. On bex's Traefik build, with the 120 s a client may take nothing of what
// an HTTP/2 connection has for it, eight times the tenant entrypoints'
// readGapTimeout, scaled down, one that opened its windows and reads nothing
// loses the connection that long after it last took a byte, with no GOAWAY, and
// the app's connection ends with it, as on Render's edge. One that reads slowly
// keeps it, and so does one over HTTP/1.1 that reads nothing. bex.64 holds both
// connections, and fails it. Opt-in: needs Docker.
func TestClientThatDoesNotReadOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to stop reading connections of the deployed Traefik build")
	}
	const gap, wait = 500 * time.Millisecond, 4 * time.Second
	ended := map[string]chan time.Time{"/silent": make(chan time.Time, 1), "/slow": make(chan time.Time, 1), "/http1": make(chan time.Time, 1)}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if over := ended[req.URL.Path]; over != nil {
			_, _ = rw.Write(make([]byte, 64<<20)) // more than the sockets on the way hold
			over <- time.Now()
		}
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "unread", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: append(dockerArgs, "-p", "127.0.0.1::8444"), traefikArgs: append(traefikArgs, "--entryPoints.websecure.transport.respondingTimeouts.readGapTimeout="+gap.String()),
	})
	dial := unreadDialer(t, fmt.Sprintf("bex-unread-it-%d", os.Getpid()), "8444", "127.0.0.1:8443")
	// ask requests path on an HTTP/2 connection with windows wider than the
	// answer, and returns its socket.
	ask := func(t *testing.T, path string) net.Conn {
		t.Helper()
		c := h2Start(t, h2Handshake(t, dial(t)))
		t.Cleanup(func() { _ = c.conn.Close() })
		_ = c.conn.SetDeadline(time.Now().Add(time.Minute))
		socket := c.conn.(*tls.Conn).NetConn()
		c.setWindow(t, 1<<30)
		if err := c.fr.WriteWindowUpdate(0, 1<<30); err != nil {
			t.Fatal(err)
		}
		c.request(t, 1, true, "GET", path)
		return socket
	}
	// ends expects the app's side of path to end wait after from.
	ends := func(t *testing.T, path string, from time.Time) {
		t.Helper()
		select {
		case at := <-ended[path]:
			// The kernel tells the server of what is read in steps of its own.
			if after := at.Sub(from); after < wait/2 || after > wait+3*gap {
				t.Errorf("the app's connection ended %v after its client last read, want %v", after, wait)
			}
		case <-time.After(3 * wait):
			t.Fatal("the app's connection stayed open")
		}
	}
	t.Run("reads nothing", func(t *testing.T) {
		t.Parallel()
		socket := ask(t, "/silent")
		ends(t, "/silent", time.Now())
		if n, _ := io.Copy(io.Discard, socket); n >= 64<<20 {
			t.Errorf("%d bytes came, want what the sockets held", n)
		}
	})
	t.Run("reads slowly", func(t *testing.T) {
		t.Parallel()
		socket := ask(t, "/slow")
		// So slowly that no write of Traefik's goes on within wait: the kernel
		// has one go on once a third of its buffer, 200 KiB here, is free.
		for start := time.Now(); time.Since(start) < 3*wait; time.Sleep(gap) {
			if _, err := io.ReadFull(socket, make([]byte, 8<<10)); err != nil {
				t.Fatalf("the connection ended %v on: %v", time.Since(start), err)
			}
			select {
			case <-ended["/slow"]:
				t.Fatalf("the app's connection ended %v on", time.Since(start))
			default:
			}
		}
		ends(t, "/slow", time.Now())
	})
	t.Run("reads nothing over HTTP/1.1", func(t *testing.T) {
		t.Parallel()
		conn := dial(t)
		defer func() { _ = conn.Close() }()
		client := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, ServerName: "probe.onbex.co"})
		if _, err := io.WriteString(client, "GET /http1 HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ended["/http1"]:
			t.Error("the app's connection ended")
		case <-time.After(3 * wait):
		}
	})
}

// unreadDialer runs testdata/creditrelay in the network of container, on its
// published port, and returns a dialer whose connections to edge, the
// container's own address of it, take from it only what is read. Docker's
// proxy on a published port takes megabytes for a client that reads none, in
// steps, and a host of Docker Desktop's has no route to the container itself.
func unreadDialer(t *testing.T, container, port, edge string) func(t *testing.T) net.Conn {
	t.Helper()
	arch, err := exec.Command("docker", "version", "--format", "{{.Server.Arch}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	build := exec.Command("go", "build", "-o", dir+"/creditrelay", "./testdata/creditrelay")
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+strings.TrimSpace(string(arch)), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the relay: %v\n%s", err, out)
	}
	name := strings.Replace(container, "-it-", "-relay-it-", 1) // a name scripts/edge-tests.sh removes too
	if out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "--network", "container:"+container, "-v", dir+":/relay:ro",
		"--entrypoint", "/relay/creditrelay", edgeTraefikRunImage(), ":"+port, edge).CombinedOutput(); err != nil {
		t.Fatalf("start the relay: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	// Docker's proxy takes a connection before the relay listens.
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		out, _ := exec.Command("docker", "logs", name).CombinedOutput()
		if strings.Contains(string(out), "listening") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the relay does not listen: %s", out)
		}
	}
	addr := publishedAddr(t, container, port)
	return func(t *testing.T) net.Conn {
		t.Helper()
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		return &creditConn{Conn: conn}
	}
}

// creditConn is a connection through testdata/creditrelay, which reads from the
// edge what Read has asked for and no more.
type creditConn struct {
	net.Conn
	asked int // bytes asked for that have not come
}

func (c *creditConn) Read(p []byte) (int, error) {
	if len(p) > 0 && c.asked == 0 {
		if _, err := c.Conn.Write(binary.BigEndian.AppendUint32([]byte{'r'}, uint32(len(p)))); err != nil {
			return 0, err
		}
		c.asked = len(p)
	}
	n, err := c.Conn.Read(p[:min(len(p), c.asked)])
	c.asked -= n
	return n, err
}

func (c *creditConn) Write(p []byte) (int, error) {
	if _, err := c.Conn.Write(append(binary.BigEndian.AppendUint32([]byte{'w'}, uint32(len(p))), p...)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// setWindow gives each stream of the client's a window of n bytes.
func (c h2Conn) setWindow(t *testing.T, n uint32) {
	t.Helper()
	if err := c.fr.WriteSettings(http2.Setting{ID: http2.SettingInitialWindowSize, Val: n}); err != nil {
		t.Fatal(err)
	}
}

// untilReset reads the one answer on its way for as long as wait, or to its
// reset with PROTOCOL_ERROR, and returns the bytes that came and when the last
// did.
func (c h2Conn) untilReset(t *testing.T, wait time.Duration) (n int, last time.Time, reset bool) {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(wait))
	for {
		f, err := c.fr.ReadFrame()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return n, last, false
		}
		if err != nil {
			t.Fatalf("after %d bytes: %v", n, err)
		}
		switch f := f.(type) {
		case *http2.MetaHeadersFrame:
			last = time.Now()
		case *http2.DataFrame:
			n, last = n+len(f.Data()), time.Now()
		case *http2.RSTStreamFrame:
			if f.ErrCode != http2.ErrCodeProtocol {
				t.Fatalf("%v (%v), want PROTOCOL_ERROR", f, f.ErrCode)
			}
			return n, last, true
		}
	}
}
