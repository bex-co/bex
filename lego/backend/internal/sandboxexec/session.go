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

package sandboxexec

import (
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// A sandbox run session (w22/m1208) is Render's `session` run operation: a
// WebSocket with the subprotocol render.sandbox-exec.v1 that carries one
// command's stdin, stdin close and signals in, and its output, exit and
// errors out. Render publishes the frames only in its SDKs' clients
// (render-oss/sdk typescript/v1.18.0 src/sandboxes/process.ts and
// python/v1.17.0 render/sandbox/process.py, read 2026-12-22):
//
//   - a text frame is one JSON object with a `type`: the client sends
//     {"type":"start","command":…} once, then {"type":"close_stdin"} and
//     {"type":"signal","signal":"SIGTERM"}; the server answers
//     {"type":"started","execution_id":"exe-…"}, and ends with
//     {"type":"exit","exit_code":N} (with "signal" and exit_code -1 when a
//     signal ended the command) or {"type":"error","message":…};
//   - a binary frame is one byte naming the stream, then its bytes: 0x00
//     stdin from the client, 0x01 stdout and 0x02 stderr from the server.
//
// bex-api speaks these frames to the client, and the gateway speaks the same
// frames to bex-api on its internal session transport, so bex-api relays
// stdin and output unchanged.
const (
	// SessionSubprotocol is the WebSocket subprotocol a session is opened with.
	SessionSubprotocol = "render.sandbox-exec.v1"
	// SessionPath is the gateway's session transport on its internal exec
	// listener, beside the exec SSE stream.
	SessionPath = "/sandbox-session"

	SessionStdin  byte = 0x00
	SessionStdout byte = 0x01
	SessionStderr byte = 0x02

	// SessionMaxStdin is the most stdin one frame may carry: Render's SDKs
	// keep each frame at 256 KiB, "below the sandbox's 1 MiB limit". A larger
	// frame closes the connection with 1009.
	SessionMaxStdin = 1 << 20
	// SessionReadLimit is the largest frame a session reads: the stdin limit
	// and its stream byte.
	SessionReadLimit = SessionMaxStdin + 1
)

// The text frames' types.
const (
	SessionFrameStart      = "start"
	SessionFrameStarted    = "started"
	SessionFrameCloseStdin = "close_stdin"
	SessionFrameSignal     = "signal"
	SessionFrameExit       = "exit"
	SessionFrameError      = "error"
)

// SessionFrame is one text frame of a session. ExitCode is a pointer so an
// exit frame always carries its code, 0 included.
type SessionFrame struct {
	Type        string `json:"type"`
	Command     string `json:"command,omitempty"`
	ExecutionID string `json:"execution_id,omitempty"`
	Signal      string `json:"signal,omitempty"`
	ExitCode    *int   `json:"exit_code,omitempty"`
	Message     string `json:"message,omitempty"`
	// Code rides an error frame the gateway sends when its exec stream's
	// error event has one (ErrorCodeTargetTerminated, …). Render's clients
	// ignore fields they do not know.
	Code string `json:"code,omitempty"`
}

// SessionSignals are the signals a session's `signal` frame may name, the
// ones both SDKs send. They reach the command's whole process group.
var SessionSignals = []string{"SIGHUP", "SIGINT", "SIGQUIT", "SIGKILL", "SIGTERM", "SIGUSR1", "SIGUSR2"}

// SessionKeepAlive pings conn every interval, each ping bounded by wait,
// until stop is called. A ping that fails other than by its deadline means
// the connection is gone, and broken is called once: a side blocked on
// stdin the command does not read reads nothing, so only a write can see
// its peer go. A ping that times out waits behind output its peer reads
// slowly, which is back-pressure, not a loss.
func SessionKeepAlive(conn *websocket.Conn, interval, wait time.Duration, broken func()) (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(wait))
				if ne, ok := err.(net.Error); err != nil && !(ok && ne.Timeout()) {
					broken()
					return
				}
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}
