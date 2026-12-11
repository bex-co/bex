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

package sandbox

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// tickingGateway is a stub exec gateway whose command prints "tick N" every
// interval and exits 0 after ticks, or runs until bex-api hangs up when ticks
// is 0.
func tickingGateway(t *testing.T, ticks int, interval time.Duration) *httptest.Server {
	t.Helper()
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flush := func() { _ = http.NewResponseController(w).Flush() }
		flush()
		for i := 1; ticks == 0 || i <= ticks; i++ {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(interval):
			}
			_, _ = fmt.Fprintf(w, "event: output\ndata: {\"stream\":\"stdout\",\"data\":\"tick %d\\n\"}\n\n", i)
			flush()
		}
		_, _ = io.WriteString(w, "event: exit\ndata: {\"exit_code\":0}\n\n")
		flush()
	}))
	t.Cleanup(gw.Close)
	return gw
}

// execAcrossShutdown serves one sandbox exec through StreamExec on a server
// run by serve.UntilShutdown, with the stream holds wired as bex-api wires
// them, and cancels the server's context (bex-api's SIGTERM) once the stream
// is open. It returns the exec's whole SSE body and how long after the
// SIGTERM it ended. The server is closed when UntilShutdown returns, as
// bex-api's process exits then.
func execAcrossShutdown(t *testing.T, gw *httptest.Server, opts serve.Options) (string, time.Duration) {
	t.Helper()
	streams := &serve.Streams{}
	opts.Streams = streams
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: []byte("exec-secret"), GatewayURL: gw.URL, Client: gw.Client(), Streams: streams},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /exec", func(w http.ResponseWriter, r *http.Request) {
		ctx := core.WithIdentity(r.Context(), core.Identity{Subject: "id-a", Method: "session"})
		flush := func() { _ = http.NewResponseController(w).Flush() }
		if err := svc.StreamExec(ctx, ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "tick"}, w, flush); err != nil {
			core.WriteErr(w, err)
		}
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 2 * time.Second}
	ctx, sigterm := context.WithCancel(context.Background())
	t.Cleanup(sigterm)
	done := make(chan error, 1)
	go func() {
		err := serve.UntilShutdown(ctx, srv, opts)
		_ = srv.Close()
		done <- err
	}()
	t.Cleanup(func() { <-done })

	var resp *http.Response
	for deadline := time.Now().Add(5 * time.Second); ; {
		resp, err = http.Post("http://"+addr+"/exec", "application/json", nil)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("exec never reached the server: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exec answered %d", resp.StatusCode)
	}
	start := time.Now()
	sigterm()
	body, err := io.ReadAll(resp.Body)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("exec stream cut %s after SIGTERM: %v; it ends %q", took.Round(time.Millisecond), err, string(body[max(0, len(body)-120):]))
	}
	return string(body), took
}

// TestAnExecOpenAtShutdownRunsToItsExit is w8-routine/446's definition of
// done, scaled down: an exec stream open when bex-api gets SIGTERM delivers
// its last line and its exit event after the drain window and the in-flight
// budget (25 s in production, 250 ms here). Before, the process exited at the
// budget with the stream open, and the pinned CLI printed "stream error:
// stream ID 3; INTERNAL_ERROR" and exited 1 while the command ran on.
func TestAnExecOpenAtShutdownRunsToItsExit(t *testing.T) {
	const ticks, interval = 10, 100 * time.Millisecond
	body, took := execAcrossShutdown(t, tickingGateway(t, ticks, interval), serve.Options{
		DrainWindow:     50 * time.Millisecond,
		ShutdownTimeout: 200 * time.Millisecond,
		StreamTimeout:   time.Minute,
	})
	if !strings.Contains(body, fmt.Sprintf(`"data":"tick %d\n"`, ticks)) || !strings.HasSuffix(body, "event: exit\ndata: {\"exit_code\":0}\n\n") {
		t.Fatalf("exec stream = %q, want its last tick and its exit", body)
	}
	if took < 250*time.Millisecond {
		t.Fatalf("exec ended %s after SIGTERM, inside the old budget: the test proves nothing", took)
	}
}

// TestAnExecStillOpenAtTheStreamBoundSaysWhyItEnds: an exec still running at
// bex-api's stream bound ends with an error event the pinned CLI prints
// ("sandbox exec stream error status 503: …"), not a cut stream.
func TestAnExecStillOpenAtTheStreamBoundSaysWhyItEnds(t *testing.T) {
	body, took := execAcrossShutdown(t, tickingGateway(t, 0, 50*time.Millisecond), serve.Options{
		ShutdownTimeout: 100 * time.Millisecond,
		StreamTimeout:   500 * time.Millisecond,
	})
	want := `event: error` + "\n" + `data: {"status":503,"message":"bex-api restarted and closed this stream at its one-hour limit; the command may still be running in the sandbox"`
	if !strings.Contains(body, want) {
		t.Fatalf("exec stream at the bound ends %q, want the shutdown error event", body[max(0, len(body)-200):])
	}
	if took < 500*time.Millisecond {
		t.Fatalf("exec ended %s after SIGTERM, before its 500ms bound", took)
	}
}

// heldWhileRunning starts run, waits until the stub gateway behind it is
// midway, and reports how many streams are held then and once run returns.
func heldWhileRunning(t *testing.T, streams *serve.Streams, midway <-chan struct{}, finish chan<- struct{}, run func()) (during, after int) {
	t.Helper()
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		run()
	}()
	select {
	case <-midway:
	case <-time.After(5 * time.Second):
		t.Fatal("the gateway never saw the request")
	}
	during = streams.Open()
	close(finish)
	<-ran
	for deadline := time.Now().Add(5 * time.Second); streams.Open() > 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	return during, streams.Open()
}

// TestASandboxCopyIsHeldWhileItRuns: a `sandboxes copy` transfer counts as a
// held stream for as long as it runs, so bex-api's shutdown waits for it as
// for an exec (w8-routine/446).
func TestASandboxCopyIsHeldWhileItRuns(t *testing.T) {
	midway, finish := make(chan struct{}), make(chan struct{})
	f := newFileConnectFixture(t, "id-a", nil, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, "part one,")
		_ = http.NewResponseController(w).Flush()
		close(midway)
		<-finish
		_, _ = io.WriteString(w, "part two")
	})
	streams := &serve.Streams{}
	f.svc.Exec.Streams = streams
	token := f.mint(t, "download", "/workspace/out.txt")
	var got []byte
	during, after := heldWhileRunning(t, streams, midway, finish, func() {
		got, _ = io.ReadAll(redeemFile(t, token, nil).Body)
	})
	if during != 1 || after != 0 {
		t.Fatalf("held streams during the download = %d, after = %d; want 1 and 0", during, after)
	}
	if string(got) != "part one,part two" {
		t.Fatalf("download = %q", got)
	}
}

// TestABufferedExecIsHeldWhileItRuns: MCP sandbox_exec takes the same gateway
// path as the CLI's stream and is held the same way (w8-routine/446).
func TestABufferedExecIsHeldWhileItRuns(t *testing.T) {
	midway, finish := make(chan struct{}), make(chan struct{})
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: output\ndata: {\"stream\":\"stdout\",\"data\":\"one\\n\"}\n\n")
		_ = http.NewResponseController(w).Flush()
		close(midway)
		<-finish
		_, _ = io.WriteString(w, "event: exit\ndata: {\"exit_code\":0}\n\n")
	}))
	t.Cleanup(gw.Close)
	streams := &serve.Streams{}
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: []byte("exec-secret"), GatewayURL: gw.URL, Client: gw.Client(), Streams: streams},
	}
	var res ExecResult
	var err error
	during, after := heldWhileRunning(t, streams, midway, finish, func() {
		res, err = svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo one"})
	})
	if during != 1 || after != 0 {
		t.Fatalf("held streams during the exec = %d, after = %d; want 1 and 0", during, after)
	}
	if err != nil || res.Stdout != "one\n" || res.ExitCode != 0 {
		t.Fatalf("ExecBuffered = %+v, %v", res, err)
	}
}
