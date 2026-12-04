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

package webshell

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w1/174: an exec stream that fails for a cause no other end names says why,
// as Render's Shell does: the image has no /bin/sh, the stream broke after
// the shell wrote output, or the shell never started.

// failingExecutor plays an exec stream that fails: it writes output first,
// when it has any, then returns err.
type failingExecutor struct {
	output string
	err    error
}

func (f failingExecutor) Execute(_ context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, _ io.Reader, stdout, _ io.Writer) (int, error) {
	if f.output != "" {
		_, _ = io.WriteString(stdout, f.output)
	}
	return 126, f.err
}

// What containerd and Docker say when the image has no /bin/sh, as the
// kubelet's exec status carries it.
const (
	containerdNoShell = `Internal error occurred: error executing command in container: failed to exec in container: failed to start exec "4f1c": OCI runtime exec failed: exec failed: unable to start container process: exec: "/bin/sh": stat /bin/sh: no such file or directory: unknown`
	dockerNoShell     = `OCI runtime exec failed: exec failed: container_linux.go:380: starting container process caused: exec: "/bin/sh": executable file not found in $PATH: unknown`
	streamBroke       = "error reading from error stream: read tcp 10.0.0.4:43210->10.0.0.9:10250: read: connection reset by peer"
)

// shellFrames runs one service shell on exec and returns the output it wrote
// and the error frame it ended with.
func shellFrames(t *testing.T, exec failingExecutor) (string, serverControl) {
	t.Helper()
	st := &gatewaytest.FakeStore{}
	srv := httptest.NewServer(newWSGateway(t, st, &gatewaytest.FakeResolver{}, exec).Handler())
	defer srv.Close()
	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: "srv-abcdeabcdeabcdeabcde"}))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var output strings.Builder
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("connection closed without an error frame: %v", err)
		}
		if mt == websocket.BinaryMessage {
			output.Write(data)
			continue
		}
		var ctrl serverControl
		if json.Unmarshal(data, &ctrl) == nil && ctrl.Type == "error" {
			if ended := waitEndedSessions(t, st, 1); len(ended) != 1 || !strings.HasSuffix(ended[0], ":failed") {
				t.Fatalf("session audit result = %v, want one entry ending :failed", ended)
			}
			return output.String(), ctrl
		}
	}
}

func TestWebSocketExecFailureSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		exec   failingExecutor
		reason string
	}{
		"no /bin/sh, as containerd says it":   {failingExecutor{err: errors.New(containerdNoShell)}, endNoShell},
		"no /bin/sh, as Docker says it":       {failingExecutor{err: errors.New(dockerNoShell)}, endNoShell},
		"no /bin/sh, its quotes JSON-escaped": {failingExecutor{err: errors.New(`exec: \"/bin/sh\": executable file not found in $PATH`)}, endNoShell},
		"no /bin/sh, after output":            {failingExecutor{output: "warning\r\n", err: errors.New(containerdNoShell)}, endNoShell},
		"a failure after output":              {failingExecutor{output: "$ ", err: errors.New(streamBroke)}, endStreamLost},
		"a failure before output":             {failingExecutor{err: errors.New(streamBroke)}, endStartFailed},
		"another shell missing":               {failingExecutor{err: errors.New(`exec: "/bin/bash": executable file not found in $PATH`)}, endStartFailed},
	} {
		t.Run(name, func(t *testing.T) {
			output, frame := shellFrames(t, tc.exec)
			wantEnd(t, frame, tc.reason)
			if output != tc.exec.output {
				t.Fatalf("output = %q, want %q", output, tc.exec.output)
			}
			// Only the class reaches the browser, never the Kubernetes error.
			for _, leak := range []string{"OCI", "10250", "PATH", "/bin/bash"} {
				if strings.Contains(frame.Message, leak) {
					t.Fatalf("error frame %+v carries the executor's error (%q)", frame, leak)
				}
			}
		})
	}
}

// An agent session's Terminal reads any reason as a named end, so its exec
// failures keep the bare frame it always had, now with the class's sentence.
func TestTerminalExecFailureKeepsItsBareFrame(t *testing.T) {
	for name, tc := range map[string]struct {
		exec   failingExecutor
		reason string
	}{
		"a failure after output":  {failingExecutor{output: "$ ", err: errors.New(streamBroke)}, endStreamLost},
		"a failure before output": {failingExecutor{err: errors.New(streamBroke)}, endStartFailed},
	} {
		t.Run(name, func(t *testing.T) {
			g := newTerminalGateway(t, func(s *Server) { s.Executor = tc.exec })
			conn := g.open(t, "alice", g.session(agentsessions.PhaseCompleted, "os-up"))
			frame := wantControl(t, conn, "error")
			if frame.Reason != "" || frame.Message != endMessages[tc.reason] {
				t.Fatalf("error frame = %+v, want no reason and %q", frame, endMessages[tc.reason])
			}
		})
	}
}
