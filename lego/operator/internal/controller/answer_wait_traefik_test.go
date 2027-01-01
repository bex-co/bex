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
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// answerWait stands for the 6,000 s the tenant edge waits for an app's
// answer to start (traefik.values.yaml's
// serversTransport.forwardingTimeouts.responseHeaderTimeout), scaled down.
const answerWait = 2 * time.Second

// edgeOriginTimeoutCase is Cloudflare's error 524, which Render's hosts
// answer when an app has started no answer within 100 minutes, with the
// 520's header, read on a disposable Free web service on 2026-12-27
// (w37/063, docs/render-artifacts/slow-uploads.md § The wait for an answer).
var edgeOriginTimeoutCase = edgeRefusalCase{code: 524, body: "error code: 524\n", want: edgeOriginErrorCase.want}

// TestAnswerWaitOnTheDeployedTraefik is w37/063's actual-proxy gate. On
// bex's Traefik build, with the entrypoints, the default ServersTransport's
// wait and a web service's chain as in production, the wait scaled down to
// answerWait: an app that never answers gets Cloudflare's 524 once the wait
// has run out, with Cloudflare's header alone, over HTTP/1.1 and HTTP/2; an
// app that answers just before it is passed on whole; and an answer that has
// started, a stream that then stays silent for three times the wait, an
// upload that takes longer than the wait, held by the edge until it is
// whole, and a WebSocket silent past it keep no bound. bex.28 fails it: an
// empty 502 for the app that never answers. Opt-in: needs Docker.
func TestAnswerWaitOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the answer wait of the deployed Traefik build")
	}
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true, false)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	traefikArgs = append(traefikArgs, fmt.Sprintf("--serversTransport.forwardingTimeouts.responseHeaderTimeout=%s", answerWait))
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, answerWaitOrigin(t)), edgeTraefikConfig{
		label: "answer-wait", chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: "/", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	insecure := &tls.Config{InsecureSkipVerify: true}
	for _, ep := range []struct {
		name string
		rt   *http.Transport
	}{
		{"HTTP/1.1", &http.Transport{TLSClientConfig: insecure, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}},
		{"HTTP/2", &http.Transport{TLSClientConfig: insecure, ForceAttemptHTTP2: true}},
	} {
		t.Cleanup(ep.rt.CloseIdleConnections)
		t.Run(ep.name, func(t *testing.T) {
			checkOriginTimeout(t, ep.rt, tlsBase)
			checkAnswersKeepNoWait(t, ep.rt, tlsBase)
		})
	}
	t.Run("the 524's order", func(t *testing.T) { checkOriginTimeoutOrder(t, tlsBase) })
	t.Run("a WebSocket", func(t *testing.T) { checkWebSocketKeepsNoWait(t, tlsBase) })
}

// answerLate is what answerWaitOrigin's /late answers.
var answerLate = strings.Repeat("late ", 1000)

// answerWaitOrigin is the app behind the edge: /hang never answers, /late
// answers just before the wait runs out, /stream sends its header and then
// nothing for three waits, /upload answers once it has read the body, and
// /ws answers an upgrade and then sends nothing for three waits.
func answerWaitOrigin(t *testing.T) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/hang":
			select {
			case <-req.Context().Done():
			case <-time.After(15 * time.Second):
			}
		case "/late":
			time.Sleep(answerWait * 3 / 4)
			rw.Header().Set("Content-Type", "application/octet-stream")
			_, _ = io.WriteString(rw, answerLate)
		case "/stream":
			rw.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(rw, "data: start\n\n")
			_ = http.NewResponseController(rw).Flush()
			time.Sleep(3 * answerWait)
			_, _ = io.WriteString(rw, "data: end\n\n")
		case "/upload":
			n, _ := io.Copy(io.Discard, req.Body)
			_, _ = io.WriteString(rw, strconv.FormatInt(n, 10))
		case "/ws":
			conn, buf, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
			_ = buf.Flush()
			time.Sleep(3 * answerWait)
			_, _ = buf.WriteString("hello after the wait")
			_ = buf.Flush()
		}
	})
}

// checkOriginTimeout: an app that never answers gets Cloudflare's 524 once
// the wait has run out, with Cloudflare's header alone: no header of
// Render's proxy or the app, such as X-Render-Origin-Server or
// Cf-Cache-Status.
func checkOriginTimeout(t *testing.T, rt http.RoundTripper, tlsBase string) {
	t.Helper()
	start := time.Now()
	resp, body := edgeTargetRoundTrip(t, rt, http.MethodGet, tlsBase, "/hang", nil, nil)
	if took := time.Since(start); took < answerWait || took > answerWait+3*time.Second {
		t.Errorf("an app that never answers: answered after %v, want the wait of %v", took, answerWait)
	}
	wantEdgeRefusal(t, resp, body, edgeOriginTimeoutCase)
	if resp.ProtoMajor == 1 && (resp.Status != "524 <none>" || resp.Close) {
		t.Errorf("an app that never answers reads %q, close %v, want %q on a kept connection", resp.Status, resp.Close, "524 <none>")
	}
	for name := range resp.Header {
		if _, ok := edgeOriginTimeoutCase.want[name]; !ok && !slices.Contains([]string{"Server", "Date", "Connection"}, name) {
			t.Errorf("the 524 carries %s %q", name, resp.Header.Values(name))
		}
	}
}

// checkAnswersKeepNoWait: an answer that starts just before the wait runs
// out is passed on whole, and a stream silent past the wait after its
// header and an upload longer than the wait, held by the edge until it is
// whole, are not cut.
func checkAnswersKeepNoWait(t *testing.T, rt http.RoundTripper, tlsBase string) {
	t.Helper()
	resp, body := edgeTargetRoundTrip(t, rt, http.MethodGet, tlsBase, "/late", nil, nil)
	if resp.StatusCode != http.StatusOK || string(body) != answerLate || resp.Header.Get("Rndr-Id") == "" {
		t.Errorf("an answer that starts within the wait: %d with %d bytes and Rndr-Id %q, want 200 with all %d",
			resp.StatusCode, len(body), resp.Header.Get("Rndr-Id"), len(answerLate))
	}
	resp, body = edgeTargetRoundTrip(t, rt, http.MethodGet, tlsBase, "/stream", nil, nil)
	if resp.StatusCode != http.StatusOK || string(body) != "data: start\n\ndata: end\n\n" {
		t.Errorf("a stream silent past the wait: %d %q, want 200 and the whole stream", resp.StatusCode, body)
	}
	pr, pw := io.Pipe()
	go func() {
		for range 3 {
			_, _ = pw.Write([]byte("chunk"))
			time.Sleep(answerWait)
		}
		_ = pw.Close()
	}()
	u, _ := url.Parse(tlsBase + "/upload")
	resp, body = sendToEdge(t, rt, &http.Request{Method: http.MethodPost, URL: u, Header: http.Header{}, Body: pr})
	if resp.StatusCode != http.StatusOK || string(body) != "15" {
		t.Errorf("an upload longer than the wait: %d %q, want 200 and the 15 bytes sent", resp.StatusCode, body)
	}
}

// checkOriginTimeoutOrder: Render's 524 reads its header in the 520's order
// over both protocols, echoes a request's Connection: close, and keeps an
// HTTP/1.0 connection that asks for keep-alive, serving the next request.
func checkOriginTimeoutOrder(t *testing.T, tlsBase string) {
	t.Helper()
	coded := []string{"Date", "Content-Type", "Content-Length", "Connection", "Cache-Control", "Expires", "Referrer-Policy", "X-Frame-Options", "Server", "CF-RAY"}
	answers, closed := keepAliveExchange(t, tlsBase, "GET /hang HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
	if len(answers) != 1 || answers[0].status != "HTTP/1.1 524 <none>" || !slices.Equal(answers[0].names, coded) ||
		!slices.Equal(answers[0].connection, []string{"close"}) || !closed {
		t.Errorf("over HTTP/1.1 with Connection: close: %+v, closed %v, want the 524 in the order %q, closed", answers, closed, coded)
	}
	answers, _ = keepAliveExchange(t, tlsBase, "GET /hang HTTP/1.0\r\nHost: probe.onbex.co\r\nConnection: keep-alive\r\n\r\n",
		"GET /late HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n\r\n")
	if len(answers) != 2 || answers[0].status != "HTTP/1.1 524 <none>" || !slices.Equal(answers[0].connection, []string{"keep-alive"}) ||
		answers[1].status != "HTTP/1.1 200 OK" {
		t.Errorf("HTTP/1.0 with keep-alive: %+v, want the 524 with Connection: keep-alive, then the next request served", answers)
	}
	h2 := []string{":status", "date", "content-type", "content-length", "cache-control", "expires", "referrer-policy", "x-frame-options", "server", "cf-ray"}
	if got := h2HeaderNames(t, tlsBase, http.MethodGet, "/hang"); !slices.Equal(got, h2) {
		t.Errorf("over HTTP/2:\n got %q\nwant %q", got, h2)
	}
}

// checkWebSocketKeepsNoWait: a WebSocket whose app answered its 101 is not
// cut however long it then stays silent.
func checkWebSocketKeepsNoWait(t *testing.T, tlsBase string) {
	t.Helper()
	conn, err := tls.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"), &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(6 * answerWait))
	_, _ = io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n")
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("upgrade: %v %v, want 101", resp, err)
	}
	got := make([]byte, len("hello after the wait"))
	if _, err := io.ReadFull(br, got); err != nil || string(got) != "hello after the wait" {
		t.Errorf("after the 101 read %q (%v), want the app's bytes three waits later", got, err)
	}
}
