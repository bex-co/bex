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
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// A sandbox run session (w22/m1208) is Render's `session` run operation,
// which both Render SDKs' sandboxes.spawn() open (TypeScript 1.18.0, Python
// 1.17.0): the mint answers GET and a wss uri (ConnectRun), and a WebSocket
// opened there with the subprotocol render.sandbox-exec.v1 and the token as
// its Bearer runs one command with its stdin. The client's first frame names
// the command (`start`); bex-api answers `started` once the gateway runs it,
// and then relays the client's stdin and close_stdin to the gateway's session
// transport and the command's output, exit and errors back, in the frames of
// sandboxexec.SessionFrame. A `signal` frame reaches the command's process
// group through the sandbox's command registry (commandSignal).
//
// When the client goes before the command ends, the command keeps running,
// as a stream's does: the gateway drops its output and closes its stdin a
// minute later (Render's SDKs: "stdin closes after one minute"), and its
// record stays open until the registry reports its end, or a stop
// (stop-sandbox-execution) ends it.
const (
	// ConnectSessionPattern is the session's redeem route, mounted beside
	// ConnectStreamPattern outside the auth gate (internal/api/server.go).
	ConnectSessionPattern = "GET /v1/sandboxes/{id}/runs/{executionId}/session"

	// sessionStartWait bounds the wait for the client's start frame.
	sessionStartWait = 30 * time.Second
	// sessionWriteWait bounds the write of a session's last frame, and of
	// each ping.
	sessionWriteWait = 10 * time.Second
	// sessionGatewayReadLimit bounds one frame from the gateway, whose
	// output frames are at most 256 KiB.
	sessionGatewayReadLimit = 2 << 20
)

// sessionUpgrader upgrades a session, selecting Render's subprotocol.
// Leaving CheckOrigin nil keeps Gorilla's default: Render's clients send no
// Origin, and a browser's must match the API's host. The single-use token
// is the credential either way.
var sessionUpgrader = websocket.Upgrader{Subprotocols: []string{sandboxexec.SessionSubprotocol}}

// sessionDialer opens the gateway's session transport. The gateway answers
// the upgrade on admission, so the handshake is short; no proxy is in the
// way.
var sessionDialer = &websocket.Dialer{
	HandshakeTimeout: 30 * time.Second,
	// A client's writes go out in frames of the write buffer: stdin
	// frames are up to 256 KiB.
	WriteBufferSize: 64 << 10,
	NetDialContext:  (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
}

// errSessionUnsupported answers a session in a sandbox whose commands keep
// no registry entry, an agent session's (w22/m1208 choice 3): no signal could
// reach its command. Render answers 501 for a sandbox that cannot hold a
// session, which its TypeScript SDK raises as SandboxSessionUnsupportedError.
var errSessionUnsupported = &connectStatusError{http.StatusNotImplemented,
	`this sandbox cannot run a session: its commands cannot be signalled; use the "stream" operation`}

// ConnectSessionHandler serves ConnectSessionPattern. Outside the OAuth gate
// it takes no identity from the request: the identity is the token's
// minter, as for the stream redeem. Every refusal it can make before the
// command is known is an HTTP status the SDKs read from the failed upgrade:
// 400 without Render's subprotocol, the stream redeem's 401, 403, 409 and
// 410 for the token, the exec gate's own (403, 404, …) under the minter,
// and 501 for a sandbox that cannot hold a session.
func (s *Service) ConnectSessionHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.execEnabled() || !s.enabled() {
			core.WriteErrStatus(w, http.StatusServiceUnavailable, "sandbox exec is not configured")
			return
		}
		// Judged before the token, so a malformed upgrade spends nothing.
		if !websocket.IsWebSocketUpgrade(r) || !slices.Contains(websocket.Subprotocols(r), sandboxexec.SessionSubprotocol) {
			core.WriteErrStatus(w, http.StatusBadRequest, "a sandbox run session is a WebSocket opened with the subprotocol "+sandboxexec.SessionSubprotocol)
			return
		}
		claims, err := s.openConnectToken(bearerToken(r), ConnectOperationSession, r.PathValue("id"), r.PathValue("executionId"))
		if err == nil {
			err = s.spendConnectToken(r.Context(), claims)
		}
		if err != nil {
			writeConnectError(w, err)
			return
		}
		ctx := core.WithAuditVerb(claims.redeemContext(r.Context()), "sandbox.SessionExec")
		// The minting key's grant and the exec gate again under the minter,
		// as the stream's redeem runs them, and whether the sandbox can hold
		// a session. A suspended sandbox's resume starts here, and the wait
		// for it comes after the upgrade: the Python SDK gives the upgrade
		// ten seconds.
		var raw osSandbox
		if err = s.requireMinterGrant(ctx, claims.Subject, claims.KeyAction); err == nil {
			_, raw, err = s.authorizeExecTarget(withoutResumeWait(ctx), claims.Workspace, claims.SandboxID, nil)
		}
		if err == nil && !s.registersCommands(raw) {
			err = errSessionUnsupported
		}
		if err != nil {
			// The token is spent: its record ends here, its command never ran.
			s.stopExecution(ctx, claims.Workspace, claims.ExecutionID, nil)
			writeConnectError(w, err)
			return
		}
		conn, err := sessionUpgrader.Upgrade(w, r, nil)
		if err != nil {
			// The upgrader answered.
			s.stopExecution(ctx, claims.Workspace, claims.ExecutionID, nil)
			return
		}
		// The gate above recorded the session's one allowed row; the dial
		// below authorizes again and records only a refusal.
		s.serveSession(core.WithDeferredAllowedWriteAudit(withResumeWait(ctx, LongResumeWait)), conn, claims)
	})
}

// sessionFrameIn is one frame the client sent.
type sessionFrameIn struct {
	kind int
	data []byte
}

// serveSession runs one session on its upgraded connection: the start frame,
// the command through the gateway, and the relay until the command ends or
// the client goes.
func (s *Service) serveSession(ctx context.Context, conn *websocket.Conn, claims connectClaims) {
	// net/http cancels the request's context as soon as a read finds the
	// client gone, ahead of client.gone: the loop could then take that for a
	// shutdown and drop the signal the client sent just before. client.gone
	// says the client left, and holdStream ends the context at a shutdown.
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	client := &sessionClient{conn: conn, gone: make(chan struct{})}
	defer func() { _ = conn.Close() }()
	conn.SetReadLimit(sandboxexec.SessionReadLimit)
	// The pings keep the proxies in front of bex-api from closing an idle
	// session; the client's library answers them.
	defer sandboxexec.SessionKeepAlive(conn, sandboxexec.KeepAliveInterval, sessionWriteWait, client.leave)()
	ws, executionID := claims.Workspace, claims.ExecutionID

	command, err := client.readStart()
	if err == nil {
		err = bindConnectCommand(&claims, command)
	}
	if err != nil {
		s.stopExecution(ctx, ws, executionID, nil)
		client.fail(err)
		return
	}
	s.recordRedeemedCommand(ctx, claims)

	// Up to eight stdin frames (2 MiB of Render's) wait for the command
	// while the client's next frames are still read, so a signal is not
	// held up behind stdin the command does not read.
	stdin, signals, stopReading := make(chan sessionFrameIn, 8), make(chan string, 16), make(chan struct{})
	defer close(stopReading)
	go client.readFrames(stdin, signals, stopReading)
	gone := client.gone

	ctx, unhold := s.holdStream(ctx)
	defer unhold()
	// A client that goes while the command is still being started (a resume
	// can take minutes) ends the start, as a stream's does.
	dialCtx, cancelDial := context.WithCancel(ctx)
	go func() {
		select {
		case <-gone:
			cancelDial()
		case <-dialCtx.Done():
		}
	}()
	var gateway *websocket.Conn
	release, target, err := s.openGateway(dialCtx, claims.execRequest(), sessionArgv, func(ctx context.Context, ticket string) (func(), error) {
		c, err := s.dialSessionGateway(ctx, ticket)
		if err != nil {
			return nil, err
		}
		gateway = c
		return func() { _ = c.Close() }, nil
	})
	cancelDial()
	var coded *core.CodedError
	switch {
	case errors.As(err, &coded) && coded.Code == CodeSandboxExecutionStopped:
		// A stop came first, and its record stands. Render's SDKs read a
		// command that ended before it started as an exit with no started
		// frame (their process id stays empty).
		client.end(mustJSON(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameExit, ExitCode: new(-1)}))
		return
	case err != nil:
		s.stopExecution(ctx, ws, executionID, nil)
		client.fail(err)
		return
	}
	defer release()
	defer func() { _ = gateway.Close() }()
	defer s.keepExecutionAlive(ctx, ws, executionID)()
	run := s.startSessionRun(ctx, target, client, gateway)
	defer close(run.signals)
	if client.send(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameStarted, ExecutionID: executionID}) != nil {
		// The client went: the command runs on, as after any drop.
		return
	}
	inputDone, ended := make(chan struct{}), make(chan []byte, 1)
	go run.relayInput(stdin, inputDone)
	go run.relayOutput(ended)
	for {
		select {
		case name := <-signals:
			run.signal(name)
		case <-gone:
			// What the client sent before it went still counts: a client
			// that closes sends its SIGKILL first, and its stdin still
			// reaches the command, for as long as sessionWriteWait allows.
			for len(signals) > 0 {
				run.signal(<-signals)
			}
			_ = conn.Close()
			flushed := time.AfterFunc(sessionWriteWait, func() { _ = gateway.Close() })
			<-inputDone
			flushed.Stop()
			// The command runs on. Closing the gateway's side drops its
			// output and starts its stdin's one-minute grace; the record
			// stays open for the registry to close at the command's end.
			_ = gateway.Close()
			return
		case last := <-ended:
			run.finish(ctx, last)
			return
		case <-ctx.Done():
			// bex-api's shutdown passed its stream bound: the command runs on,
			// as after a drop, and the client is told why its session ended.
			_ = gateway.Close()
			message := "bex-api closed this session; the command may still be running in the sandbox"
			if errors.Is(context.Cause(ctx), serve.ErrShutdown) {
				message = serverShutdownEvent.Message
			}
			client.end(sessionError(message, ""))
			return
		}
	}
}

// dialSessionGateway opens the gateway's session transport with ticket.
func (s *Service) dialSessionGateway(ctx context.Context, ticket string) (*websocket.Conn, error) {
	target, err := url.Parse(webSocketOrigin(s.Exec.GatewayURL))
	if err != nil {
		return nil, unreachable("the exec gateway's address is not a URL")
	}
	target.Path, target.RawPath, target.RawQuery = sandboxexec.SessionPath, "", ""
	conn, resp, err := sessionDialer.DialContext(ctx, target.String(), http.Header{sandboxexec.TicketHeader: {ticket}})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	switch {
	case err == nil:
		conn.SetReadLimit(sessionGatewayReadLimit)
		return conn, nil
	case resp != nil:
		return nil, gatewayRefusal(resp.StatusCode)
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	return nil, unreachable("the exec gateway did not answer")
}

// sessionRun is a session whose command runs. Only the session's loop
// calls its methods; relayOutput and the signal sender run beside it.
type sessionRun struct {
	svc     *Service
	target  execTarget
	client  *sessionClient
	gateway *websocket.Conn

	// signals is the signal sender's queue, closed when the session ends.
	// Signals go out one at a time, in order, beside the relay: each is a
	// round trip to the sandbox, which must not hold up the stdin behind
	// it. Those queued still go out after the client went, since a client
	// that closes sends its SIGKILL just before; stopSignals ends the
	// sender once the command ended, when none has anything left to reach.
	signals     chan string
	stopSignals context.CancelFunc
	// sent holds the signals this session sent.
	sent map[string]bool
}

func (s *Service) startSessionRun(ctx context.Context, target execTarget, client *sessionClient, gateway *websocket.Conn) *sessionRun {
	signalCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	r := &sessionRun{svc: s, target: target, client: client, gateway: gateway,
		signals: make(chan string, 16), stopSignals: stop, sent: map[string]bool{}}
	go func() {
		defer stop()
		for name := range r.signals {
			if err := s.signalCommand(signalCtx, target.workspace, target.substrateID, target.executionID, name); err != nil && signalCtx.Err() == nil {
				log.Printf("sandbox: signal %s to execution %s: %v", name, target.executionID, err)
			}
		}
	}()
	return r
}

// signal queues one signal for the command's group.
func (r *sessionRun) signal(name string) {
	r.sent[name] = true
	select {
	case r.signals <- name:
	default:
		// A client that floods signals loses the ones past the queue.
	}
}

// relayInput passes the client's stdin and close_stdin frames to the
// gateway as they came, until the client's side ended, then closes done.
// Each write waits for the command to read its stdin, so it runs beside the
// session's loop, which must still see a signal, the command's end and the
// client going.
func (r *sessionRun) relayInput(stdin <-chan sessionFrameIn, done chan<- struct{}) {
	defer close(done)
	for frame := range stdin {
		if r.gateway.WriteMessage(frame.kind, frame.data) != nil {
			return
		}
	}
}

// relayOutput passes the gateway's frames to the client until the last one,
// which it hands to ended unsent: nil when the gateway's side ended without
// one.
func (r *sessionRun) relayOutput(ended chan<- []byte) {
	for {
		kind, data, err := r.gateway.ReadMessage()
		if err != nil {
			ended <- nil
			return
		}
		if kind == websocket.TextMessage {
			var frame sandboxexec.SessionFrame
			if json.Unmarshal(data, &frame) == nil && (frame.Type == sandboxexec.SessionFrameExit || frame.Type == sandboxexec.SessionFrameError) {
				ended <- data
				return
			}
		}
		_ = r.client.write(kind, data)
	}
}

// finish ends a session whose gateway side ended: with the command's exit,
// which closes its record, or with an error.
func (r *sessionRun) finish(ctx context.Context, last []byte) {
	r.stopSignals()
	var frame sandboxexec.SessionFrame
	if last == nil || json.Unmarshal(last, &frame) != nil {
		// As for a stream that ended without the command's exit, the record
		// stays open for the registry to close.
		r.client.end(sessionError("the sandbox's session ended before its command did; the command may still be running in the sandbox", ""))
		return
	}
	if frame.Type != sandboxexec.SessionFrameExit || frame.ExitCode == nil {
		// The gateway's error, passed on as its stream's error event is; the
		// record stays open for the registry, as a stream's does.
		r.client.end(last)
		return
	}
	code, signal := r.exit(ctx, *frame.ExitCode)
	r.svc.stopExecution(ctx, r.target.workspace, r.target.executionID, &code)
	r.client.end(mustJSON(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameExit, ExitCode: &code, Signal: signal}))
}

// exit is how the session's command ended, as Render's exit frame reads
// it: exit code -1 and the signal's name when a signal ended it, else its
// exit code. The gateway sees a signal death as the shell reports it,
// 128+n, so for such a code the registry's exit log is read. Under the
// session's helper contract (v2) it names the signal, or says none ended
// the command (`exit 143`). The shell's log cannot tell, so there a code of
// 128 plus a signal this session sent reads as that signal.
func (r *sessionRun) exit(ctx context.Context, code int) (int, string) {
	if code <= 128 || code > 128+maxLinuxSignal {
		return code, ""
	}
	report, err := r.svc.probeCommands(ctx, r.target.workspace, r.target.substrateID, []string{r.target.executionID})
	if err == nil {
		for _, e := range report.exited {
			switch {
			case e.signal > 0:
				return -1, linuxSignalName(e.signal)
			case e.signal == 0:
				return e.code, ""
			}
		}
	}
	if name := linuxSignalName(code - 128); r.sent[name] {
		return -1, name
	}
	return code, ""
}

// sessionClient is the client's side of a session. Its writes are
// serialized: the relayed output, the started frame and the last frame come
// from different goroutines.
type sessionClient struct {
	conn  *websocket.Conn
	mu    sync.Mutex
	ended bool
	// gone closes once the client's side ended.
	gone      chan struct{}
	leaveOnce sync.Once
}

// leave marks the client's side ended.
func (c *sessionClient) leave() { c.leaveOnce.Do(func() { close(c.gone) }) }

// errSessionEnded refuses a write after the session's last frame.
var errSessionEnded = errors.New("sandbox run session ended")

func (c *sessionClient) write(kind int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended {
		return errSessionEnded
	}
	return c.conn.WriteMessage(kind, data)
}

func (c *sessionClient) send(frame sandboxexec.SessionFrame) error {
	return c.write(websocket.TextMessage, mustJSON(frame))
}

// end sends the session's last frame and closes it normally.
func (c *sessionClient) end(last []byte) {
	// A relayed write stuck on a client that stopped reading holds the
	// lock: the deadline frees it.
	_ = c.conn.NetConn().SetWriteDeadline(time.Now().Add(sessionWriteWait))
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended {
		return
	}
	c.ended = true
	_ = c.conn.SetWriteDeadline(time.Now().Add(sessionWriteWait))
	if c.conn.WriteMessage(websocket.TextMessage, last) == nil {
		_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(sessionWriteWait))
	}
}

// fail ends the session with err as an error frame, worded as the stream's
// error event is.
func (c *sessionClient) fail(err error) {
	var se *connectStatusError
	if errors.As(err, &se) {
		c.end(sessionError(se.msg, ""))
		return
	}
	_, message, code := core.ErrorReply(err)
	c.end(sessionError(message, code))
}

func sessionError(message, code string) []byte {
	return mustJSON(sandboxexec.SessionFrame{Type: sandboxexec.SessionFrameError, Message: message, Code: code})
}

// readStart reads the client's first frame, which must be start with a
// command.
func (c *sessionClient) readStart() (string, error) {
	_ = c.conn.SetReadDeadline(time.Now().Add(sessionStartWait))
	kind, data, err := c.conn.ReadMessage()
	_ = c.conn.SetReadDeadline(time.Time{})
	if err != nil {
		return "", &connectStatusError{http.StatusBadRequest, "the session's start frame never came"}
	}
	var start sandboxexec.SessionFrame
	if kind != websocket.TextMessage || json.Unmarshal(data, &start) != nil || start.Type != sandboxexec.SessionFrameStart || start.Command == "" {
		return "", &connectStatusError{http.StatusBadRequest, `a session's first frame is {"type":"start","command":…} naming the command to run`}
	}
	return start.Command, nil
}

// readFrames reads the client's frames until its side ends, then closes
// stdin and marks it gone. Stdin and close_stdin frames go to stdin in
// order, and the signals Render's SDKs send to signals; any other frame is
// ignored (choice 4). A signal passes the stdin queued ahead of it, though
// not what waits in the connection behind a full queue.
func (c *sessionClient) readFrames(stdin chan<- sessionFrameIn, signals chan<- string, stop <-chan struct{}) {
	defer c.leave()
	defer close(stdin)
	for {
		kind, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		forGateway, signal := readSessionFrame(kind, data)
		switch {
		case signal != "":
			select {
			case signals <- signal:
			default:
				// A client that floods signals loses the ones past the queue.
			}
		case forGateway:
			select {
			case stdin <- sessionFrameIn{kind, data}:
			case <-stop:
				return
			case <-c.gone:
				return
			}
		}
	}
}

// readSessionFrame says what one client frame is: stdin or close_stdin for
// the gateway, or a signal the session sends.
func readSessionFrame(kind int, data []byte) (forGateway bool, signal string) {
	if kind == websocket.BinaryMessage {
		return len(data) > 1 && data[0] == sandboxexec.SessionStdin, ""
	}
	var in sandboxexec.SessionFrame
	if kind != websocket.TextMessage || json.Unmarshal(data, &in) != nil {
		return false, ""
	}
	switch {
	case in.Type == sandboxexec.SessionFrameCloseStdin:
		return true, ""
	case in.Type == sandboxexec.SessionFrameSignal && slices.Contains(sandboxexec.SessionSignals, in.Signal):
		return false, in.Signal
	}
	return false, ""
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}
