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

package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// freeAddr returns a currently-free 127.0.0.1 address by binding an ephemeral
// port and immediately releasing it. Good enough for a test that re-binds it a
// moment later.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free port: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("release free port: %v", err)
	}
	return addr
}

// waitUntilServing polls url until it answers or the deadline elapses.
func waitUntilServing(t *testing.T, client *http.Client, url string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never became reachable at %s: %v", url, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// get fetches url and returns the status code and body.
func get(t *testing.T, client *http.Client, url string) (int, string) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s body: %v", url, err)
	}
	return resp.StatusCode, string(body)
}

// TestUntilShutdownExitsOnCancel is the w1/m30 regression guard: it proves
// that once the server is serving, cancelling the context makes UntilShutdown
// RETURN promptly (graceful drain) instead of blocking for the whole grace
// period the way the pre-fix `log.Fatal(ListenAndServe())` did (.pm/w1/019.md).
// Against the old blocking code this test times out at the 5s guard below;
// against the fix it returns in milliseconds. No drain window here — the zero
// Options value is the pre-m52 behavior.
func TestUntilShutdownExitsOnCancel(t *testing.T) {
	addr := freeAddr(t)
	srv := &http.Server{
		Addr:              addr,
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }),
		ReadHeaderTimeout: 2 * time.Second,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- UntilShutdown(ctx, srv, Options{}) }()

	// Wait until the server is actually accepting connections, so the cancel
	// below exercises the shutdown path (not a still-binding server).
	client := &http.Client{Timeout: time.Second}
	waitUntilServing(t, client, "http://"+addr+"/")

	// The server is up and should NOT have returned yet.
	select {
	case err := <-done:
		t.Fatalf("UntilShutdown returned before context cancel: %v", err)
	default:
	}

	// SIGTERM analogue: cancel the context and require a prompt graceful return.
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("graceful shutdown returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown did not return within 5s of context cancel — it is still serving through the grace period")
	}

	// After shutdown the listener is closed: new connections are refused.
	if resp, err := client.Get("http://" + addr + "/"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("server still accepting connections after shutdown")
	}
}

// TestUntilShutdownSurfacesBindError proves the startup-error path: when
// ListenAndServe fails to bind (address already in use), UntilShutdown returns
// that error instead of hanging — this is the branch main() fails fast on
// rather than logging a phantom "listening" line.
func TestUntilShutdownSurfacesBindError(t *testing.T) {
	// Hold a port for the whole test so the server under test can't bind it.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer ln.Close()

	srv := &http.Server{Addr: ln.Addr().String(), ReadHeaderTimeout: 2 * time.Second}
	done := make(chan error, 1)
	go func() { done <- UntilShutdown(context.Background(), srv, Options{}) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected a bind error, got nil")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown hung on a bind failure instead of returning the error")
	}
}

// TestUntilShutdownDrainWindow is the w1/m52 drain-sequence guard: on cancel,
// readiness must flip to 503 immediately while REGULAR requests keep
// succeeding through the drain window — the terminating pod stays a working
// backend for late-routed traffic — and only after the window does the
// listener close. Against a fix-less server (shutdown on cancel), the
// mid-window request fails and this test catches it.
func TestUntilShutdownDrainWindow(t *testing.T) {
	addr := freeAddr(t)
	ready := &Readiness{}
	mux := http.NewServeMux()
	mux.Handle("GET /readyz", ready.Handler())
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("served"))
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 2 * time.Second}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const window = 500 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		done <- UntilShutdown(ctx, srv, Options{Readiness: ready, DrainWindow: window, ShutdownTimeout: 2 * time.Second})
	}()

	client := &http.Client{Timeout: time.Second}
	waitUntilServing(t, client, "http://"+addr+"/")

	// Before the signal: ready and serving.
	if code, _ := get(t, client, "http://"+addr+"/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz before drain = %d, want 200", code)
	}

	// SIGTERM analogue.
	cancel()

	// Mid-window: /readyz must answer 503 while a regular request still
	// succeeds — this succeeding request IS the fix (a late-routed request
	// during endpoint propagation must not hit a closed listener).
	deadline := time.Now().Add(window / 2)
	sawDraining := false
	for time.Now().Before(deadline) {
		code, body := get(t, client, "http://"+addr+"/readyz")
		if code == http.StatusServiceUnavailable && body == "draining" {
			sawDraining = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !sawDraining {
		t.Fatal("/readyz never flipped to 503 draining after cancel")
	}
	if code, body := get(t, client, "http://"+addr+"/"); code != http.StatusOK || body != "served" {
		t.Fatalf("regular request during drain window = %d %q, want 200 served", code, body)
	}

	// After the window the server shuts down cleanly and refuses connections.
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("drain-window shutdown returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown did not return after the drain window elapsed")
	}
	if resp, err := client.Get("http://" + addr + "/"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("server still accepting connections after drain-window shutdown")
	}
}

// TestReadinessHandler pins the probe contract both probes are configured
// against: 200 "ok" before StartDraining, 503 "draining" after, idempotent, and
// 503 "starting" while a process waits for what it needs to serve.
func TestReadinessHandler(t *testing.T) {
	ready := &Readiness{}
	srv := &http.Server{Addr: freeAddr(t), Handler: ready.Handler(), ReadHeaderTimeout: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- UntilShutdown(ctx, srv, Options{}) }()
	client := &http.Client{Timeout: time.Second}
	url := "http://" + srv.Addr + "/"
	waitUntilServing(t, client, url)

	if code, body := get(t, client, url); code != http.StatusOK || body != "ok" {
		t.Fatalf("before draining = %d %q, want 200 ok", code, body)
	}
	ready.StartWaiting()
	if code, body := get(t, client, url); code != http.StatusServiceUnavailable || body != "starting" {
		t.Fatalf("while waiting = %d %q, want 503 starting", code, body)
	}
	ready.Started()
	if code, body := get(t, client, url); code != http.StatusOK || body != "ok" {
		t.Fatalf("once started = %d %q, want 200 ok", code, body)
	}
	ready.StartDraining()
	ready.StartDraining() // idempotent
	ready.Started()       // a start that ends after SIGTERM makes nothing Ready
	if code, body := get(t, client, url); code != http.StatusServiceUnavailable || body != "draining" {
		t.Fatalf("after draining = %d %q, want 503 draining", code, body)
	}
	cancel()
	<-done
}

// tickStream is a handler for the held-stream tests: it holds its request in
// streams, writes "tick N" every interval until it has written ticks, then
// "exit". At streams' bound it writes "ended: <cause>" instead and returns.
func tickStream(streams *Streams, ticks int, interval time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, release := streams.Hold(r.Context())
		defer release()
		flush := func() { _ = http.NewResponseController(w).Flush() }
		w.WriteHeader(http.StatusOK)
		flush()
		for i := 1; i <= ticks; i++ {
			select {
			case <-ctx.Done():
				_, _ = fmt.Fprintf(w, "ended: %v\n", context.Cause(ctx))
				flush()
				return
			case <-time.After(interval):
			}
			_, _ = fmt.Fprintf(w, "tick %d\n", i)
			flush()
		}
		_, _ = io.WriteString(w, "exit\n")
		flush()
	}
}

// startStream serves h under UntilShutdown with opts, opens one GET on it and
// waits for its headers. It returns the open response, the cancel that stands
// for SIGTERM, and UntilShutdown's result. When UntilShutdown returns, the
// server is closed, as bex-api's process exits then and cuts what is still
// open.
func startStream(t *testing.T, h http.Handler, opts Options) (*http.Response, context.CancelFunc, <-chan error) {
	t.Helper()
	addr := freeAddr(t)
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 2 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		err := UntilShutdown(ctx, srv, opts)
		_ = srv.Close()
		done <- err
	}()
	client := &http.Client{}
	waitUntilServing(t, &http.Client{Timeout: time.Second}, "http://"+addr+"/healthz")
	resp, err := client.Get("http://" + addr + "/stream")
	if err != nil {
		t.Fatalf("GET stream: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp, cancel, done
}

// tail is the end of a stream body, for a failure message.
func tail(body []byte) string {
	return string(body[max(0, len(body)-80):])
}

// streamMux serves stream at /stream and 200 elsewhere, so waitUntilServing
// never opens a stream.
func streamMux(stream http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/stream", stream)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

// TestUntilShutdownHoldsAStreamPastTheInFlightBudget is w8-routine/446's guard,
// scaled down: a held stream open at SIGTERM keeps writing past the drain
// window and the in-flight budget, to its last line, and UntilShutdown returns
// once it has ended, well inside its bound. Before, Shutdown gave it the
// budget (25 s in bex-api, 250 ms here) and the process exited with it open:
// the client read about two ticks and then a cut.
func TestUntilShutdownHoldsAStreamPastTheInFlightBudget(t *testing.T) {
	streams := &Streams{}
	const ticks, interval = 12, 100 * time.Millisecond
	resp, cancel, done := startStream(t, streamMux(tickStream(streams, ticks, interval)), Options{
		DrainWindow:     50 * time.Millisecond,
		ShutdownTimeout: 200 * time.Millisecond,
		Streams:         streams,
		StreamTimeout:   time.Minute,
	})
	sigterm := time.Now()
	cancel()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("stream cut %s after SIGTERM: %v; read %q", time.Since(sigterm).Round(time.Millisecond), err, tail(body))
	}
	want := ""
	for i := 1; i <= ticks; i++ {
		want += fmt.Sprintf("tick %d\n", i)
	}
	want += "exit\n"
	if string(body) != want {
		t.Fatalf("stream body ends %q, want every tick and exit", tail(body))
	}
	if took := time.Since(sigterm); took < 250*time.Millisecond+interval {
		t.Fatalf("stream ended %s after SIGTERM, inside the old budget: the test proves nothing", took)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("UntilShutdown after the held stream ended = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown did not return once the held stream ended")
	}
	if streams.Open() != 0 {
		t.Fatalf("streams.Open() = %d after the stream ended", streams.Open())
	}
}

// TestUntilShutdownEndsHeldStreamsAtTheirBound: a held stream that outlives
// StreamTimeout has its context ended with ErrShutdown, so it can tell its
// client why, and UntilShutdown then returns a deadline error.
func TestUntilShutdownEndsHeldStreamsAtTheirBound(t *testing.T) {
	streams := &Streams{}
	resp, cancel, done := startStream(t, streamMux(tickStream(streams, 1000, 50*time.Millisecond)), Options{
		ShutdownTimeout: 100 * time.Millisecond,
		Streams:         streams,
		StreamTimeout:   600 * time.Millisecond,
	})
	sigterm := time.Now()
	cancel()

	body, err := io.ReadAll(resp.Body)
	took := time.Since(sigterm)
	if err != nil {
		t.Fatalf("stream cut %s after SIGTERM: %v; read %q", took.Round(time.Millisecond), err, tail(body))
	}
	if !strings.HasSuffix(string(body), "ended: "+ErrShutdown.Error()+"\n") {
		t.Fatalf("stream body ends %q, want it to end with the shutdown cause", tail(body))
	}
	if took < 600*time.Millisecond || took > 3*time.Second {
		t.Fatalf("held stream ended %s after SIGTERM, want at its 600ms bound", took)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("UntilShutdown at the stream bound = %v, want a deadline error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown did not return after the held stream ended at its bound")
	}
}

// TestAStreamEndedAtItsBoundFinishesItsResponse is w5/223's guard: a held
// stream ended at its bound releases its hold before net/http has finished
// its response (StreamExec's deferred release runs before the handler returns
// and the chunked terminator is written). UntilShutdown lets that response
// finish before it cuts the server, so the client reads the whole stream
// instead of "unexpected EOF". Before, UntilShutdown returned the moment the
// last hold was released and the process exit cut the response.
func TestAStreamEndedAtItsBoundFinishesItsResponse(t *testing.T) {
	streams := &Streams{}
	const finishing = 300 * time.Millisecond
	stream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, release := streams.Hold(r.Context())
		flush := func() { _ = http.NewResponseController(w).Flush() }
		w.WriteHeader(http.StatusOK)
		flush()
		<-ctx.Done()
		_, _ = fmt.Fprintf(w, "ended: %v\n", context.Cause(ctx))
		flush()
		release()
		time.Sleep(finishing)
	})
	resp, cancel, done := startStream(t, streamMux(stream), Options{
		ShutdownTimeout: 100 * time.Millisecond,
		Streams:         streams,
		StreamTimeout:   300 * time.Millisecond,
	})
	sigterm := time.Now()
	cancel()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("stream cut %s after SIGTERM: %v; read %q", time.Since(sigterm).Round(time.Millisecond), err, tail(body))
	}
	if want := "ended: " + ErrShutdown.Error() + "\n"; string(body) != want {
		t.Fatalf("stream body = %q, want %q", body, want)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("UntilShutdown after a stream ended at its bound = %v, want a deadline error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown did not return after the stream ended at its bound finished")
	}
}

// TestUntilShutdownCutsAnUnheldRequestAtTheBudget: a slow request that is not
// held still gets only ShutdownTimeout, Streams or not, so a pod with no
// command stream open exits as soon as before.
func TestUntilShutdownCutsAnUnheldRequestAtTheBudget(t *testing.T) {
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	_, cancel, done := startStream(t, streamMux(slow), Options{
		ShutdownTimeout: 200 * time.Millisecond,
		Streams:         &Streams{},
		StreamTimeout:   time.Minute,
	})
	sigterm := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("UntilShutdown with an unheld request open = %v, want a deadline error", err)
		}
		if took := time.Since(sigterm); took > 3*time.Second {
			t.Fatalf("UntilShutdown returned %s after SIGTERM, want about the 200ms budget", took)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UntilShutdown waited on an unheld request past its budget")
	}
}

// TestNilStreamsHoldsNothing: a nil *Streams hands ctx back unchanged.
func TestNilStreamsHoldsNothing(t *testing.T) {
	var streams *Streams
	ctx := context.Background()
	held, release := streams.Hold(ctx)
	release()
	if held != ctx {
		t.Fatal("a nil Streams changed the context")
	}
}
