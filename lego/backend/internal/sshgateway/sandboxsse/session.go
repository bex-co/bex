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
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// The session transport (w22/m1208) runs the command of a sandbox run
// session, Render's `session` run operation. bex-api opens a WebSocket here
// with the exec ticket it minted, once its client sent the command, and
// relays the frames between that client and this transport unchanged: the
// transport speaks render.sandbox-exec.v1's stdin, close_stdin, output, exit
// and error frames (sandboxexec.SessionFrame). bex-api answers `start`
// itself, since the ticket binds the command, and sends signals through the
// sandbox's command registry, which needs no gateway change.
//
// It admits a ticket as the SSE stream does, and runs the command the same
// way, but with stdin attached (still no TTY). When bex-api's side goes
// before the command ends, the command keeps running as a detached stream's
// does: its output is dropped, and its stdin closes one minute later, as
// Render's SDKs document ("stdin closes after one minute").

// sessionStdinGrace is how long a command whose session dropped keeps its
// stdin open.
const sessionStdinGrace = time.Minute

// sessionWriteWait bounds the write of a session's last frame and its close.
const sessionWriteWait = 10 * time.Second

// sessionOutputFrame is the most output one frame carries: the Python SDK
// reads frames of at most 1 MiB (its websockets client's default), and a
// command's output arrives in reads far smaller.
const sessionOutputFrame = 256 << 10

// sessionUpgrader upgrades bex-api's session. The listener is internal and
// the ticket is the credential, so no origin is checked.
var sessionUpgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// SessionHandler returns the HTTP handler for the session transport. Mount
// it at sandboxexec.SessionPath on the gateway's internal exec listener.
func (s *Server) SessionHandler() http.Handler {
	s.defaults()
	return http.HandlerFunc(s.serveSandboxSession)
}

func (s *Server) serveSandboxSession(w http.ResponseWriter, r *http.Request) {
	if !s.Enabled() {
		http.Error(w, "sandbox exec not configured", http.StatusServiceUnavailable)
		return
	}
	claims, end, ok := s.admit(w, r)
	if !ok {
		return
	}
	result := "closed"
	defer func() { end(result) }()
	conn, err := sessionUpgrader.Upgrade(w, r, nil)
	if err != nil {
		result = "failed"
		return
	}
	defer func() { _ = conn.Close() }()
	conn.SetReadLimit(sandboxexec.SessionReadLimit)

	execCtx, timedCtx, cancelExec := s.execContext(r, claims)
	stdin, stdinWriter := io.Pipe()
	// Closing the pipe also frees the executor's stdin copy, which would
	// otherwise wait on it after the command ended.
	cancel := func() { cancelExec(); _ = stdinWriter.Close() }
	detached := false
	defer func() {
		if !detached {
			cancel()
		}
	}()

	// bex-api's side is gone once its connection ends: read, or, while a
	// stdin write waits for the command, seen by a failed write.
	gone := make(chan struct{})
	var goneOnce sync.Once
	leave := func() { goneOnce.Do(func() { close(gone) }) }
	out := &sessionWriter{conn: conn, broken: leave}
	defer sandboxexec.SessionKeepAlive(conn, s.KeepAlive, sessionWriteWait, leave)()
	ran := make(chan execOutcome, 1)
	go func() {
		code, err := s.Executor.Execute(execCtx, execTarget(claims), claims.Command, false, nil, stdin, out.stream(sandboxexec.SessionStdout), out.stream(sandboxexec.SessionStderr))
		ran <- execOutcome{code, err}
	}()
	go func() {
		defer leave()
		readSessionInput(conn, stdinWriter)
	}()

	select {
	case o := <-ran:
		var failure *errorEvent
		result, failure = s.outcome(claims, o, execCtx, timedCtx)
		if failure != nil {
			out.end(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameError, Message: failure.Message, Code: failure.Code})
			return
		}
		code := sshgateway.ClampExit(o.code)
		out.end(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameExit, ExitCode: &code})
	case <-gone:
		// bex-api's side went while the command runs: its output is dropped
		// from here, its stdin closes after the grace, and it is read on to
		// its end if the replica has room for it.
		_ = conn.Close()
		out.drop()
		time.AfterFunc(s.SessionStdinGrace, func() { _ = stdinWriter.Close() })
		detached = s.detachOrEnd(claims, ran, execCtx, timedCtx, cancel)
	}
}

// readSessionInput passes bex-api's stdin frames to the command, and closes
// its stdin at close_stdin, until the connection ends. Another frame is
// ignored. A write waits for the command to read it, so a command that does
// not read its stdin slows its session's sender down instead of growing a
// buffer here.
func readSessionInput(conn *websocket.Conn, stdin *io.PipeWriter) {
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		switch kind {
		case websocket.BinaryMessage:
			if len(data) > 1 && data[0] == sandboxexec.SessionStdin {
				_, _ = stdin.Write(data[1:])
			}
		case websocket.TextMessage:
			var frame sandboxexec.SessionFrame
			if json.Unmarshal(data, &frame) == nil && frame.Type == sandboxexec.SessionFrameCloseStdin {
				_ = stdin.Close()
			}
		}
	}
}

// sessionWriter serializes a session's writes: the command's two output
// streams and the last frame. Once the session ended or dropped, writes are
// dropped: an executor ended by its context may return while a copy still
// writes, and a command must never block on output nobody reads. A failed
// output write calls broken.
type sessionWriter struct {
	conn   *websocket.Conn
	broken func()
	mu     sync.Mutex
	closed bool
}

// stream returns the writer of one output stream, each write sent as binary
// frames of its stream byte and the bytes as they came.
func (w *sessionWriter) stream(prefix byte) io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		w.output(prefix, p)
		return len(p), nil
	})
}

func (w *sessionWriter) output(prefix byte, p []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for len(p) > 0 && !w.closed {
		n := min(len(p), sessionOutputFrame)
		frame := append(make([]byte, 0, n+1), prefix)
		if err := w.conn.WriteMessage(websocket.BinaryMessage, append(frame, p[:n]...)); err != nil {
			w.closed = true
			w.broken()
		}
		p = p[n:]
	}
}

// drop discards every later write.
func (w *sessionWriter) drop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
}

// end sends the session's last frame and closes it normally. Output written
// after it is dropped.
func (w *sessionWriter) end(frame sandboxexec.SessionFrame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	data, err := json.Marshal(frame)
	if err != nil {
		return
	}
	_ = w.conn.SetWriteDeadline(time.Now().Add(sessionWriteWait))
	if w.conn.WriteMessage(websocket.TextMessage, data) == nil {
		_ = w.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(sessionWriteWait))
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
