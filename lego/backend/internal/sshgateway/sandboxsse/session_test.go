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

package sandboxsse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// stdinExecutor is a command that reads its stdin: it echoes each read to
// stdout, and at the end of its stdin writes how many bytes it read to
// stderr and exits 3. eof receives the moment its stdin ended, how much it
// read, and whether its context had already ended then. With hold, it reads
// nothing until hold closes.
type stdinExecutor struct {
	eof  chan stdinEnd
	err  error
	hold chan struct{}
}

type stdinEnd struct {
	at        time.Time
	read      int64
	cancelled bool
}

func newStdinExecutor() *stdinExecutor { return &stdinExecutor{eof: make(chan stdinEnd, 1)} }

func (e *stdinExecutor) Execute(ctx context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if e.err != nil {
		return 126, e.err
	}
	if e.hold != nil {
		<-e.hold
	}
	if stdin == nil { // the exec stream's command has none
		stdin = strings.NewReader("")
	}
	n, _ := io.Copy(stdout, stdin)
	e.eof <- stdinEnd{time.Now(), n, ctx.Err() != nil}
	_, _ = fmt.Fprintf(stderr, "read %d", n)
	return 3, nil
}

func sessionGateway(t *testing.T, exec sshgateway.Executor, grace time.Duration) (string, []byte) {
	t.Helper()
	secret := []byte("exec-secret")
	gw := newSandboxExecGateway(exec, secret)
	gw.SessionStdinGrace = grace
	gw.KeepAlive = 50 * time.Millisecond
	srv := httptest.NewServer(gw.SessionHandler())
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + sandboxexec.SessionPath, secret
}

func sessionTicket(t *testing.T, secret []byte) string {
	t.Helper()
	tok, err := sandboxexec.Mint(secret, sandboxexec.Claims{
		Subject: "id-a", SandboxID: "os-1", Namespace: "tea-a-sandbox", Workspace: "tea-a",
		Command: []string{"/bin/sh", "-c", "cat"}, ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// dialSession opens a session as bex-api does, failing the test unless the
// gateway upgrades.
func dialSession(t *testing.T, url, ticket string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(url, http.Header{sandboxexec.TicketHeader: {ticket}})
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("session dial = %d %v", status, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	return conn
}

func stdinFrame(data []byte) []byte { return append([]byte{sandboxexec.SessionStdin}, data...) }

// readOutput reads binary frames until want bytes of one stream came, and
// fails on a frame of the other stream or a text frame.
func readOutput(t *testing.T, conn *websocket.Conn, stream byte, want int) []byte {
	t.Helper()
	var got []byte
	for len(got) < want {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read output after %d of %d bytes: %v", len(got), want, err)
		}
		if kind != websocket.BinaryMessage || len(data) < 2 || data[0] != stream {
			t.Fatalf("frame %d %q, want output of stream %d", kind, data, stream)
		}
		got = append(got, data[1:]...)
	}
	return got
}

// readFrame reads the next text frame.
func readFrame(t *testing.T, conn *websocket.Conn) sandboxexec.SessionFrame {
	t.Helper()
	kind, data, err := conn.ReadMessage()
	if err != nil || kind != websocket.TextMessage {
		t.Fatalf("read frame = %d %q %v, want a text frame", kind, data, err)
	}
	var frame sandboxexec.SessionFrame
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("frame %q: %v", data, err)
	}
	return frame
}

// The session's frames are Render's: stdin in, stdout and stderr out under
// their own stream bytes, close_stdin ends the command's stdin, and the exit
// frame and a normal close end the session. Stdin of 300 KiB in the SDK's
// 256 KiB frames reaches the command whole.
func TestASessionCarriesStdinAndOutputInRenderFrames(t *testing.T) {
	exec := newStdinExecutor()
	url, secret := sessionGateway(t, exec, 0)
	conn := dialSession(t, url, sessionTicket(t, secret))

	if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame([]byte("hello"))); err != nil {
		t.Fatal(err)
	}
	if got := readOutput(t, conn, sandboxexec.SessionStdout, 5); string(got) != "hello" {
		t.Fatalf("stdout = %q, want the stdin echoed", got)
	}
	big := bytes.Repeat([]byte("0123456789abcdef"), 300<<10/16)
	for chunk := range slices.Chunk(big, 256<<10) {
		if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if got := readOutput(t, conn, sandboxexec.SessionStdout, len(big)); !bytes.Equal(got, big) {
		t.Fatalf("stdout carried %d bytes that differ from the %d sent", len(got), len(big))
	}
	// Frames the session does not know, and a stdin frame with no bytes,
	// change nothing.
	_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","rows":3}`))
	_ = conn.WriteMessage(websocket.BinaryMessage, []byte{sandboxexec.SessionStdin})
	_ = conn.WriteMessage(websocket.BinaryMessage, []byte{sandboxexec.SessionStdout, 'x'})
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"close_stdin"}`)); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("read %d", 5+len(big))
	if got := readOutput(t, conn, sandboxexec.SessionStderr, len(want)); string(got) != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
	if frame := readFrame(t, conn); frame.Type != sandboxexec.SessionFrameExit || frame.ExitCode == nil || *frame.ExitCode != 3 {
		t.Fatalf("last frame = %+v, want exit 3", frame)
	}
	var closed *websocket.CloseError
	if _, _, err := conn.ReadMessage(); !errors.As(err, &closed) || closed.Code != websocket.CloseNormalClosure {
		t.Fatalf("after the exit = %v, want a normal close", err)
	}
}

// A command whose session dropped runs on, and its stdin closes after the
// grace (Render: one minute), neither at once nor never.
func TestADroppedSessionClosesItsCommandsStdinAfterTheGrace(t *testing.T) {
	const grace = 300 * time.Millisecond
	exec := newStdinExecutor()
	url, secret := sessionGateway(t, exec, grace)
	conn := dialSession(t, url, sessionTicket(t, secret))
	if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame([]byte("x"))); err != nil {
		t.Fatal(err)
	}
	readOutput(t, conn, sandboxexec.SessionStdout, 1)
	dropped := time.Now()
	_ = conn.NetConn().Close()
	select {
	case end := <-exec.eof:
		if waited := end.at.Sub(dropped); waited < grace-50*time.Millisecond {
			t.Fatalf("stdin closed %s after the drop, want after the %s grace", waited, grace)
		}
		if end.cancelled {
			t.Fatal("the command was ended with its session, want it to run on")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stdin never closed after the session dropped")
	}
}

// bex-api's side is seen to go even while the command reads no stdin: the
// stdin write then waits and nothing reads the connection, but a ping
// fails. The stdin closes after the grace, as after any drop, with the
// frame the command never took.
func TestADroppedSessionClosesStdinTheCommandIsNotReading(t *testing.T) {
	const grace = 100 * time.Millisecond
	exec := newStdinExecutor()
	exec.hold = make(chan struct{})
	url, secret := sessionGateway(t, exec, grace)
	conn := dialSession(t, url, sessionTicket(t, secret))
	if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame([]byte("unread"))); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	_ = conn.NetConn().Close()
	// Two pings see the drop, and the grace follows it.
	time.Sleep(time.Second)
	close(exec.hold)
	select {
	case end := <-exec.eof:
		if end.read != 0 {
			t.Fatalf("the command read %d bytes of stdin a second after its session dropped, want its stdin closed by then", end.read)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stdin never closed after the session dropped")
	}
}

// A stdin frame over 1 MiB closes the session with 1009; one of exactly
// 1 MiB is the command's.
func TestASessionRefusesAStdinFrameOverAMebibyte(t *testing.T) {
	exec := newStdinExecutor()
	url, secret := sessionGateway(t, exec, 0)
	conn := dialSession(t, url, sessionTicket(t, secret))
	if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame(make([]byte, sandboxexec.SessionMaxStdin))); err != nil {
		t.Fatal(err)
	}
	readOutput(t, conn, sandboxexec.SessionStdout, sandboxexec.SessionMaxStdin)

	conn = dialSession(t, url, sessionTicket(t, secret))
	if err := conn.WriteMessage(websocket.BinaryMessage, stdinFrame(make([]byte, sandboxexec.SessionMaxStdin+1))); err != nil {
		t.Fatal(err)
	}
	var closed *websocket.CloseError
	for {
		_, _, err := conn.ReadMessage()
		if err == nil {
			continue
		}
		if !errors.As(err, &closed) || closed.Code != websocket.CloseMessageTooBig {
			t.Fatalf("an oversized stdin frame = %v, want close 1009", err)
		}
		break
	}
}

// A sandbox that is gone answers Render's error frame, with the code bex-api
// reads.
func TestASessionInAGoneSandboxEndsWithAnErrorFrame(t *testing.T) {
	exec := newStdinExecutor()
	exec.err = sshgateway.ErrTargetTerminated
	url, secret := sessionGateway(t, exec, 0)
	conn := dialSession(t, url, sessionTicket(t, secret))
	frame := readFrame(t, conn)
	if frame.Type != sandboxexec.SessionFrameError || frame.Message != "sandbox is no longer running" || frame.Code != sandboxexec.ErrorCodeTargetTerminated {
		t.Fatalf("frame = %+v, want the terminated error", frame)
	}
}

// A ticket is refused before the upgrade: none, a forged one, a used one; a
// gateway without a secret serves no session.
func TestASessionTicketIsRefusedBeforeTheUpgrade(t *testing.T) {
	url, secret := sessionGateway(t, newStdinExecutor(), 0)
	status := func(ticket string) int {
		header := http.Header{}
		if ticket != "" {
			header.Set(sandboxexec.TicketHeader, ticket)
		}
		conn, resp, err := websocket.DefaultDialer.Dial(url, header)
		if err == nil {
			_ = conn.Close()
			return http.StatusSwitchingProtocols
		}
		if resp == nil {
			t.Fatal(err)
		}
		return resp.StatusCode
	}
	tok := sessionTicket(t, secret)
	for name, tc := range map[string]struct {
		ticket string
		want   int
	}{"no ticket": {"", 401}, "forged": {"garbage.sig", 401}} {
		if got := status(tc.ticket); got != tc.want {
			t.Errorf("%s = %d, want %d", name, got, tc.want)
		}
	}
	if got := status(tok); got != http.StatusSwitchingProtocols {
		t.Fatalf("first use = %d, want the upgrade", got)
	}
	if got := status(tok); got != http.StatusUnauthorized {
		t.Errorf("replay = %d, want 401", got)
	}

	off := httptest.NewServer((&Server{Executor: newStdinExecutor()}).SessionHandler())
	defer off.Close()
	_, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(off.URL, "http"), http.Header{sandboxexec.TicketHeader: {tok}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("a gateway without a secret = %v %v, want 503", resp, err)
	}
}
