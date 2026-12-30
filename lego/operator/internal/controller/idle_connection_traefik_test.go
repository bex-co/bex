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
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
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
