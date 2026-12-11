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

// The tests in this file pin w8-routine/444: the passthrough tunnel, which
// carries every HTTPS connection to a host with no credential, ends only when
// a side closes it or nothing has moved either way for the idle timeout, as
// direct egress would let the connection run.

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// slowDownload streams chunks of an HTTP/1.1 response, gap apart, and stops
// when the client goes away, as a real server does: Go's net/http cancels the
// request when the client half-closes its side.
func slowDownload(chunks int, gap time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		for i := range chunks {
			if _, err := fmt.Fprintf(w, "chunk-%d\n", i); err != nil {
				return
			}
			_ = rc.Flush()
			select {
			case <-time.After(gap):
			case <-r.Context().Done():
				return
			}
		}
	})
}

// download fetches the slow download through the broker as a sandbox HTTP/1.1
// client does: after its request it sends nothing while the body arrives.
func download(t *testing.T, h *forwardHarness) (int, time.Duration) {
	t.Helper()
	start := time.Now()
	resp, err := h.h1Client().Get("https://api.example.com/download")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("download cut after %s with %d chunks: %v", time.Since(start), strings.Count(string(body), "chunk-"), err)
	}
	return strings.Count(string(body), "chunk-"), time.Since(start)
}

// A one-way download that runs past the idle timeout arrives whole. With an
// idle timeout per direction, the silent client side half-closed the upstream
// at 250 ms, the server took that as the client leaving, and the body ended
// cleanly with only the first chunks.
func TestBrokerPassthroughDownloadOutlastsTheIdleTimeout(t *testing.T) {
	h := newForwardHarness(t, slowDownload(8, 150*time.Millisecond), false, nil, func(b *Broker) {
		b.IdleTimeout = 250 * time.Millisecond
	})
	if got, took := download(t, h); got != 8 {
		t.Fatalf("download ended after %s with %d of 8 chunks", took, got)
	}
}

// The tunnel has no lifetime of its own: MaxDuration bounds a terminated
// (credentialed) connection, never the passthrough, which the sandbox's own
// lifetime bounds.
func TestBrokerPassthroughHasNoLifetimeOfItsOwn(t *testing.T) {
	h := newForwardHarness(t, slowDownload(8, 150*time.Millisecond), false, nil, func(b *Broker) {
		b.MaxDuration = 300 * time.Millisecond
	})
	if got, took := download(t, h); got != 8 {
		t.Fatalf("download ended after %s with %d of 8 chunks", took, got)
	}
}

// A tunnel on which nothing moves either way still closes after the idle
// timeout.
func TestBrokerPassthroughClosesWhenNothingMovesEitherWay(t *testing.T) {
	h := newForwardHarness(t, slowDownload(1, 0), false, nil, func(b *Broker) {
		b.IdleTimeout = 250 * time.Millisecond
	})
	tc, err := h.tunnel(t)
	if err != nil {
		t.Fatalf("handshake through the tunnel: %v", err)
	}
	_ = tc.SetReadDeadline(time.Now().Add(5 * time.Second))
	start := time.Now()
	_, err = tc.Read(make([]byte, 1))
	if waited := time.Since(start); err == nil || waited > 3*time.Second {
		t.Fatalf("a silent tunnel stayed open %s (err=%v)", waited, err)
	}
}
