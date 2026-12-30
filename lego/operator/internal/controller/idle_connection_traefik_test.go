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
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"golang.org/x/net/http2"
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
