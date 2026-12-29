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
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/sandboxsse"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// sessionBox is the sandbox behind the real gateway's pods/exec seam. Its
// commands are tiny programs named by their command line, and it answers
// bex-api's registry scripts (probe, signal, stop) as the sandbox's
// registry would.
type sessionBox struct {
	mu        sync.Mutex
	argv      [][]string
	signals   []string // "<execution id> <SIGNAME>", as the registry was asked
	running   map[string]chan int
	exits     map[string][2]int // execution id → exit code, signal number
	shellLog  bool              // the registry's exit log has no signal field (the shell fallback)
	stdinEOF  chan string
	commandUp chan string
	gone      bool
}

func newSessionBox() *sessionBox {
	return &sessionBox{running: map[string]chan int{}, exits: map[string][2]int{}, stdinEOF: make(chan string, 8), commandUp: make(chan string, 8)}
}

func (b *sessionBox) Execute(ctx context.Context, _ apps.SSHInstanceTarget, argv []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	b.mu.Lock()
	if b.gone {
		b.mu.Unlock()
		return 126, sshgateway.ErrTargetTerminated
	}
	switch argv[2] {
	case commandProbe:
		report := b.report(argv[5:])
		b.mu.Unlock()
		_, _ = io.WriteString(stdout, report)
		return 0, nil
	case commandSignal:
		id, signal := argv[7], argv[5]
		b.signals = append(b.signals, id+" SIG"+signal)
		if ch := b.running[id]; ch != nil {
			select {
			case ch <- slices.Index(linuxSignals[:], "SIG"+signal):
			default:
			}
		}
		b.mu.Unlock()
		return 0, nil
	case commandStop:
		// SIGTERM, then the probe's report once the command ended.
		id := argv[7]
		if ch := b.running[id]; ch != nil {
			select {
			case ch <- 15:
			default:
			}
		}
		b.mu.Unlock()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			b.mu.Lock()
			_, ended := b.exits[id]
			b.mu.Unlock()
			if ended {
				break
			}
		}
		b.mu.Lock()
		report := b.report([]string{id})
		b.mu.Unlock()
		_, _ = io.WriteString(stdout, report)
		return 0, nil
	}
	b.argv = append(b.argv, slices.Clone(argv))
	id := path.Base(argv[7])
	signals := make(chan int, 1)
	b.running[id] = signals
	b.mu.Unlock()
	b.commandUp <- id
	code, signal := b.run(ctx, argv[len(argv)-1], stdin, stdout, stderr, signals)
	b.mu.Lock()
	b.exits[id] = [2]int{code, signal}
	delete(b.running, id)
	b.mu.Unlock()
	return code, nil
}

// run is one program: `cat` echoes stdin to stdout, `cat >&2` to stderr;
// `sleep` waits for a signal and dies of it; `trap` exits 143 by itself at
// SIGTERM; `exit 143` exits 143 at once.
func (b *sessionBox) run(ctx context.Context, command string, stdin io.Reader, stdout, stderr io.Writer, signals <-chan int) (int, int) {
	switch command {
	case "cat", "cat >&2":
		out := stdout
		if command == "cat >&2" {
			out = stderr
		}
		if stdin != nil { // a stream's command has none
			_, _ = io.Copy(out, stdin)
		}
		b.stdinEOF <- command
		return 0, 0
	case "sleep", "trap":
		select {
		case n := <-signals:
			if command == "trap" && n == 15 {
				return 143, 0
			}
			return 128 + n, n
		case <-ctx.Done():
			return 137, 9
		}
	case "exit 143":
		return 143, 0
	}
	_, _ = io.WriteString(stderr, "sh: unknown command")
	return 127, 0
}

// report is the registry's report on ids, as the probe prints it. The
// caller holds b.mu.
func (b *sessionBox) report(ids []string) string {
	var report strings.Builder
	for _, id := range ids {
		if exit, ok := b.exits[id]; ok {
			fmt.Fprintf(&report, "exited %s %d %d", id, exit[0], time.Now().Unix())
			if !b.shellLog {
				fmt.Fprintf(&report, " %d", exit[1])
			}
			report.WriteString("\n")
		} else if b.running[id] != nil {
			fmt.Fprintf(&report, "running %s\n", id)
		}
	}
	return report.String()
}

func (b *sessionBox) commands() [][]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.argv)
}

func (b *sessionBox) set(change func(*sessionBox)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(b)
}

func (b *sessionBox) askedSignals() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.signals)
}

// sessionFixture is bex-api with its session route and the real gateway's
// session transport, over sessionBox.
type sessionFixture struct {
	svc   *Service
	api   *httptest.Server
	box   *sessionBox
	execs *fakeExecutions
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	box := newSessionBox()
	f := sessionFixtureOver(t, box)
	f.box = box
	return f
}

// sessionFixtureOver is the fixture with executor as its sandbox.
func sessionFixtureOver(t *testing.T, executor sshgateway.Executor) *sessionFixture {
	t.Helper()
	secret := []byte("exec-secret")
	gw := &sandboxsse.Server{
		Executor: executor, Secret: secret,
		Metrics:           sshgateway.NewMetrics(prometheus.NewRegistry()),
		SessionTimeout:    time.Minute,
		SessionStdinGrace: 200 * time.Millisecond,
	}
	gwMux := http.NewServeMux()
	gwMux.Handle(sandboxexec.SessionPath, gw.SessionHandler())
	gwMux.Handle("/", gw.Handler())
	gateway := httptest.NewServer(gwMux)
	t.Cleanup(gateway.Close)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		meta := map[string]string{
			metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
			metadataNetworkPolicy: string(NetworkPolicyDenyAll),
		}
		switch r.URL.Path {
		case "/sandboxes/os-1":
		case "/sandboxes/os-agent":
			meta[metadataAgentSession] = "ags-1"
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(osSandbox{ID: strings.TrimPrefix(r.URL.Path, "/sandboxes/"), Metadata: meta})
	}))
	t.Cleanup(upstream.Close)

	execs := &fakeExecutions{}
	svc := &Service{
		Base:       &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}, Clock: time.Now},
		Client:     NewClient(upstream.URL),
		Exec:       &ExecConfig{Secret: secret, GatewayURL: gateway.URL, Client: gateway.Client(), TTL: 60 * time.Second},
		Executions: execs,
	}
	gated := http.NewServeMux()
	svc.RegisterREST(gated)
	root := http.NewServeMux()
	root.Handle("/v1/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gated.ServeHTTP(w, r.WithContext(identityCtx("id-a")))
	}))
	root.Handle(ConnectStreamPattern, svc.ConnectStreamHandler())
	root.Handle(ConnectSessionPattern, svc.ConnectSessionHandler())
	api := httptest.NewServer(root)
	t.Cleanup(api.Close)
	return &sessionFixture{svc: svc, api: api, execs: execs}
}

type mintedRun struct {
	Method, URI, Token, ExecutionID string
}

// mint asks for a run connect token, with command when it is not empty.
func (f *sessionFixture) mint(t *testing.T, sandboxID, operation, command string) mintedRun {
	t.Helper()
	body := "{}"
	if command != "" {
		body = fmt.Sprintf(`{"command":%q}`, command)
	}
	resp, err := http.Post(f.api.URL+"/v1/sandboxes/"+sandboxID+"/runs/"+operation+"/token?ownerId=tea-a", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Method      string `json:"method"`
		URI         string `json:"uri"`
		Token       string `json:"token"`
		ExecutionID string `json:"executionId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("mint %s = %d %v", operation, resp.StatusCode, err)
	}
	return mintedRun(out)
}

// dial opens a session as Render's SDKs do: the minted uri, the subprotocol
// and the token as the Bearer. It returns the connection, or the status of
// the refused upgrade and its body.
func dial(t *testing.T, uri, token string, subprotocols ...string) (*websocket.Conn, int, string) {
	t.Helper()
	if subprotocols == nil {
		subprotocols = []string{sandboxexec.SessionSubprotocol}
	}
	dialer := websocket.Dialer{Subprotocols: subprotocols, HandshakeTimeout: 10 * time.Second}
	conn, resp, err := dialer.Dial(uri, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		if resp == nil {
			t.Fatalf("dial %s: %v", uri, err)
		}
		body, _ := io.ReadAll(resp.Body)
		return nil, resp.StatusCode, string(body)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	return conn, http.StatusSwitchingProtocols, ""
}

func (f *sessionFixture) open(t *testing.T, run mintedRun) *websocket.Conn {
	t.Helper()
	conn, status, body := dial(t, run.URI, run.Token)
	if conn == nil {
		t.Fatalf("session upgrade = %d %s", status, body)
	}
	return conn
}

func sendJSON(t *testing.T, conn *websocket.Conn, frame string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
		t.Fatal(err)
	}
}

func sendStdin(t *testing.T, conn *websocket.Conn, data string) {
	t.Helper()
	if err := conn.WriteMessage(websocket.BinaryMessage, append([]byte{sandboxexec.SessionStdin}, data...)); err != nil {
		t.Fatal(err)
	}
}

// next reads the session's next frame: a text frame decoded, or a binary
// one as its stream byte and bytes.
func next(t *testing.T, conn *websocket.Conn) (sandboxexec.SessionFrame, []byte) {
	t.Helper()
	kind, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if kind == websocket.BinaryMessage {
		return sandboxexec.SessionFrame{}, data
	}
	var frame sandboxexec.SessionFrame
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("frame %q: %v", data, err)
	}
	return frame, nil
}

// started sends start and reads the started frame, returning its id.
func started(t *testing.T, conn *websocket.Conn, command string) string {
	t.Helper()
	sendJSON(t, conn, fmt.Sprintf(`{"type":"start","command":%q}`, command))
	frame, raw := next(t, conn)
	if frame.Type != sandboxexec.SessionFrameStarted || frame.ExecutionID == "" {
		t.Fatalf("first frame = %+v %q, want started", frame, raw)
	}
	return frame.ExecutionID
}

// exitOf reads frames to the last, which must be an exit, and the normal
// close after it.
func exitOf(t *testing.T, conn *websocket.Conn) sandboxexec.SessionFrame {
	t.Helper()
	for {
		frame, raw := next(t, conn)
		if raw != nil {
			continue
		}
		if frame.Type != sandboxexec.SessionFrameExit || frame.ExitCode == nil {
			t.Fatalf("last frame = %+v, want exit", frame)
		}
		var closed *websocket.CloseError
		if _, _, err := conn.ReadMessage(); !errors.As(err, &closed) || closed.Code != websocket.CloseNormalClosure {
			t.Fatalf("after the exit = %v, want a normal close", err)
		}
		return frame
	}
}

func (f *sessionFixture) record(t *testing.T, id string) store.SandboxExecution {
	t.Helper()
	for _, r := range f.execs.snapshot() {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no record of %s", id)
	return store.SandboxExecution{}
}

// Render's mint for a session answers GET and the WebSocket form of the bex
// API's own host, and records a run whose operation is session.
func TestConnectRunMintsASessionOnTheAPIsWebSocketHost(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "")
	want := webSocketOrigin(f.api.URL) + "/v1/sandboxes/os-1/runs/" + run.ExecutionID + "/session"
	if run.Method != http.MethodGet || run.URI != want {
		t.Fatalf("mint = %s %s, want GET %s", run.Method, run.URI, want)
	}
	if r := f.record(t, run.ExecutionID); r.Operation != ConnectOperationSession || r.Type != ExecutionTypeRuns || r.StoppedAt != nil {
		t.Fatalf("record = %+v, want an open session run", r)
	}
	f.svc.Exec.PublicURL = "https://api.bex.example"
	if run := f.mint(t, "os-1", ConnectOperationSession, "cat"); !strings.HasPrefix(run.URI, "wss://api.bex.example/v1/sandboxes/os-1/runs/exe-") {
		t.Fatalf("uri = %s, want the public API's wss origin", run.URI)
	}
	if run := f.mint(t, "os-1", ConnectOperationStream, "cat"); run.Method != http.MethodPost || !strings.HasPrefix(run.URI, "https://api.bex.example/") || !strings.HasSuffix(run.URI, "/stream") {
		t.Fatalf("stream mint = %s %s, want POST on https", run.Method, run.URI)
	}
	if len(f.box.commands()) != 0 {
		t.Fatal("a mint ran something")
	}
}

// The frames @renderinc/sdk 1.18.0's SandboxProcess sends (process.ts): start
// on open, stdin in 0x00 frames of at most 256 KiB, signal, close_stdin; it
// reads started, 0x01/0x02 output and exit. bex-api relays them through the
// gateway byte for byte, sends the signal to the registry, ignores a frame
// it does not know, and the record reads the command, its operation and its
// exit.
func TestARenderSDKSessionRunsACommandWithItsStdin(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "")
	conn := f.open(t, run)
	if conn.Subprotocol() != sandboxexec.SessionSubprotocol {
		t.Fatalf("subprotocol = %q", conn.Subprotocol())
	}
	if id := started(t, conn, "cat"); id != run.ExecutionID {
		t.Fatalf("started %s, want the minted %s", id, run.ExecutionID)
	}
	<-f.box.commandUp // started comes once the gateway took the command, which may not have run yet
	if argv := f.box.commands()[0]; argv[5] != sessionHelperContract || argv[len(argv)-1] != "cat" {
		t.Fatalf("argv = %q, want the session helper contract and the start frame's command", argv)
	}
	sendStdin(t, conn, "hello ")
	big := strings.Repeat("x", 300<<10)
	sendStdin(t, conn, big[:256<<10])
	sendStdin(t, conn, big[256<<10:])
	var out []byte
	for len(out) < len("hello ")+len(big) {
		_, raw := next(t, conn)
		if len(raw) < 2 || raw[0] != sandboxexec.SessionStdout {
			t.Fatalf("frame %q, want stdout", raw[:min(len(raw), 8)])
		}
		out = append(out, raw[1:]...)
	}
	if string(out) != "hello "+big {
		t.Fatalf("stdout = %d bytes that differ from the stdin", len(out))
	}
	sendJSON(t, conn, `{"type":"resize","cols":80}`)
	sendJSON(t, conn, `{"type":"signal","signal":"SIGUSR1"}`) // `cat` here ignores it
	var signals []string
	for deadline := time.Now().Add(5 * time.Second); len(signals) == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		signals = f.box.askedSignals()
	}
	if want := []string{run.ExecutionID + " SIGUSR1"}; !slices.Equal(signals, want) {
		t.Fatalf("signals = %v, want %v", signals, want)
	}
	sendJSON(t, conn, `{"type":"close_stdin"}`)
	if exit := exitOf(t, conn); *exit.ExitCode != 0 || exit.Signal != "" {
		t.Fatalf("exit = %+v, want 0", exit)
	}
	r := f.record(t, run.ExecutionID)
	if r.Command != "cat" || r.Operation != ConnectOperationSession || r.StoppedAt == nil || r.ExitCode == nil || *r.ExitCode != 0 {
		t.Fatalf("record = %+v, want session cat ended 0", r)
	}
}

// stderr keeps its own stream byte through both hops.
func TestASessionKeepsStderrApart(t *testing.T) {
	f := newSessionFixture(t)
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, "cat >&2"))
	started(t, conn, "cat >&2")
	sendStdin(t, conn, "oops")
	if _, raw := next(t, conn); string(raw) != "\x02oops" {
		t.Fatalf("frame = %q, want stderr", raw)
	}
	sendJSON(t, conn, `{"type":"close_stdin"}`)
	exitOf(t, conn)
}

// A signal frame reaches the command through the sandbox's registry, and a
// command a signal ended reads as Render's: exit code -1 and the signal's
// name, on the frame and the record.
func TestASessionSignalEndsTheCommandAsRenderReportsIt(t *testing.T) {
	for _, signal := range sandboxexec.SessionSignals {
		t.Run(signal, func(t *testing.T) {
			f := newSessionFixture(t)
			run := f.mint(t, "os-1", ConnectOperationSession, "sleep")
			conn := f.open(t, run)
			started(t, conn, "sleep")
			<-f.box.commandUp // a signal to a command not yet running is dropped
			sendJSON(t, conn, fmt.Sprintf(`{"type":"signal","signal":%q}`, signal))
			if exit := exitOf(t, conn); *exit.ExitCode != -1 || exit.Signal != signal {
				t.Fatalf("exit = %d %q, want -1 %s", *exit.ExitCode, exit.Signal, signal)
			}
			if got := f.box.askedSignals(); !slices.Equal(got, []string{run.ExecutionID + " " + signal}) {
				t.Fatalf("signals = %v, want %s to %s", got, signal, run.ExecutionID)
			}
			if r := f.record(t, run.ExecutionID); r.ExitCode == nil || *r.ExitCode != -1 {
				t.Fatalf("record exit = %v, want -1", r.ExitCode)
			}
		})
	}
}

// Exit 143 is not SIGTERM: a command that exits 143 by itself, even at a
// SIGTERM it handled, reads 143 with no signal, as the session helper logs
// it. Where the registry's log cannot tell (the shell fallback), 128 plus a
// signal the session sent reads as that signal, and nothing else does.
func TestASessionTellsExit143FromSIGTERM(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		shellLog      bool
		signal        string
		wantCode      int
		wantSignal    string
	}{
		{"exits 143 by itself", "exit 143", false, "", 143, ""},
		{"handles SIGTERM with exit 143", "trap", false, "SIGTERM", 143, ""},
		{"dies of SIGTERM", "sleep", false, "SIGTERM", -1, "SIGTERM"},
		{"shell log: exits 143 unsignalled", "exit 143", true, "", 143, ""},
		{"shell log: dies of the signal it was sent", "sleep", true, "SIGTERM", -1, "SIGTERM"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t)
			f.box.set(func(b *sessionBox) { b.shellLog = tc.shellLog })
			run := f.mint(t, "os-1", ConnectOperationSession, tc.command)
			conn := f.open(t, run)
			started(t, conn, tc.command)
			if tc.signal != "" {
				<-f.box.commandUp
				sendJSON(t, conn, fmt.Sprintf(`{"type":"signal","signal":%q}`, tc.signal))
			}
			if exit := exitOf(t, conn); *exit.ExitCode != tc.wantCode || exit.Signal != tc.wantSignal {
				t.Fatalf("exit = %d %q, want %d %q", *exit.ExitCode, exit.Signal, tc.wantCode, tc.wantSignal)
			}
			if r := f.record(t, run.ExecutionID); r.ExitCode == nil || *r.ExitCode != tc.wantCode {
				t.Fatalf("record exit = %v, want %d", r.ExitCode, tc.wantCode)
			}
		})
	}
}

// Frames the session does not know, and signals outside Render's seven,
// are ignored (w22/m1208 choice 4): the command runs on, and of the signals
// only the one Render's SDKs send reaches the registry.
func TestASessionIgnoresUnknownFramesAndSignals(t *testing.T) {
	f := newSessionFixture(t)
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, "cat"))
	id := started(t, conn, "cat")
	for _, frame := range []string{`{"type":"signal","signal":"SIGSTOP"}`, `{"type":"signal","signal":"TERM"}`, `{"type":"resize"}`, `not json`} {
		sendJSON(t, conn, frame)
	}
	sendStdin(t, conn, "still here")
	if _, raw := next(t, conn); string(raw) != "\x01still here" {
		t.Fatalf("frame = %q, want the command still echoing", raw)
	}
	// Signals go out in order, so once the last one sent (which `cat`
	// ignores) reached the registry, any before it would have too.
	sendJSON(t, conn, `{"type":"signal","signal":"SIGUSR1"}`)
	var got []string
	for deadline := time.Now().Add(5 * time.Second); len(got) == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		got = f.box.askedSignals()
	}
	if want := []string{id + " SIGUSR1"}; !slices.Equal(got, want) {
		t.Fatalf("signals = %v, want %v", got, want)
	}
	sendJSON(t, conn, `{"type":"close_stdin"}`)
	exitOf(t, conn)
}

// A client that goes first leaves its command running (Render: "If the
// connection drops, the command keeps running … and stdin closes after one
// minute"): the record stays open for the registry to close, and the
// command's stdin closes after the gateway's grace. SDK close() sends its
// SIGKILL just before it goes, and that signal still reaches the command.
func TestASessionClientThatGoesLeavesTheCommandRunning(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "cat")
	conn := f.open(t, run)
	started(t, conn, "cat")
	<-f.box.commandUp
	_ = conn.Close()
	select {
	case <-f.box.stdinEOF:
	case <-time.After(5 * time.Second):
		t.Fatal("the command's stdin never closed after its client went")
	}
	time.Sleep(50 * time.Millisecond)
	if r := f.record(t, run.ExecutionID); r.StoppedAt != nil {
		t.Fatalf("record = %+v, want it open for the registry to close", r)
	}

	// Many times over: the read that finds the client gone also ends the
	// request's context, and the signal must win whichever is seen first.
	for range 30 {
		run = f.mint(t, "os-1", ConnectOperationSession, "sleep")
		conn = f.open(t, run)
		started(t, conn, "sleep")
		<-f.box.commandUp
		sendJSON(t, conn, `{"type":"signal","signal":"SIGKILL"}`)
		_ = conn.Close()
		for deadline := time.Now().Add(5 * time.Second); !slices.Contains(f.box.askedSignals(), run.ExecutionID+" SIGKILL"); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("signals = %v, want the closing SIGKILL", f.box.askedSignals())
			}
		}
	}
}

// A token is judged before the upgrade, and a refusal is an HTTP status the
// SDKs read from the failed upgrade. A token minted for another operation
// is refused unspent, as one offered without Render's subprotocol is.
func TestASessionTokenIsJudgedBeforeTheUpgrade(t *testing.T) {
	f := newSessionFixture(t)
	session := f.mint(t, "os-1", ConnectOperationSession, "cat")
	stream := f.mint(t, "os-1", ConnectOperationStream, "cat")
	streamOnSession := webSocketOrigin(strings.TrimSuffix(stream.URI, "/stream") + "/session")
	sessionOnStream := "http" + strings.TrimPrefix(strings.TrimSuffix(session.URI, "/session")+"/stream", "ws")

	for _, tc := range []struct {
		name, uri, token string
		subprotocols     []string
		want             int
	}{
		{"no subprotocol", session.URI, session.Token, []string{}, http.StatusBadRequest},
		{"another subprotocol", session.URI, session.Token, []string{"render.sandbox-exec.v2"}, http.StatusBadRequest},
		{"a stream's token", streamOnSession, stream.Token, nil, http.StatusForbidden},
		{"no token", session.URI, "", nil, http.StatusUnauthorized},
		{"an OAuth access token", session.URI, "rnd_" + strings.Repeat("a", 32), nil, http.StatusUnauthorized},
		{"another run's token", strings.Replace(session.URI, session.ExecutionID, stream.ExecutionID, 1), session.Token, nil, http.StatusForbidden},
	} {
		if conn, status, body := dial(t, tc.uri, tc.token, tc.subprotocols...); conn != nil || status != tc.want {
			t.Errorf("%s = %d %s, want %d", tc.name, status, body, tc.want)
		}
	}
	// The session token was spent by none of those.
	req, _ := http.NewRequest(http.MethodPost, sessionOnStream, strings.NewReader(`{"command":"cat"}`))
	req.Header.Set("Authorization", "Bearer "+session.Token)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a session's token on the stream route = %v %v, want 403", resp, err)
	}
	conn := f.open(t, session)
	started(t, conn, "cat")
	sendJSON(t, conn, `{"type":"close_stdin"}`)
	exitOf(t, conn)
	if _, status, _ := dial(t, session.URI, session.Token); status != http.StatusConflict {
		t.Fatalf("a used token = %d, want 409", status)
	}
	// Nor was the stream's: it still runs its command.
	resp, err := http.DefaultClient.Do(func() *http.Request {
		req, _ := http.NewRequest(http.MethodPost, stream.URI, strings.NewReader(`{"command":"cat"}`))
		req.Header.Set("Authorization", "Bearer "+stream.Token)
		return req
	}())
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("the stream's own redeem = %v %v, want 200", resp, err)
	}
	_ = resp.Body.Close()
}

// An expired token is gone (410), as the stream's is.
func TestAnExpiredSessionTokenIsGone(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "cat")
	f.svc.Clock = func() time.Time { return time.Now().Add(2 * connectTokenMaxTTL) }
	if _, status, _ := dial(t, run.URI, run.Token); status != http.StatusGone {
		t.Fatalf("expired = %d, want 410", status)
	}
}

// A sandbox whose commands keep no registry entry cannot hold a session:
// an agent session's sandbox, or any while executions are not recorded.
// The upgrade answers 501, which the TypeScript SDK raises as
// SandboxSessionUnsupportedError, and the record closes: its command never
// ran.
func TestASessionInASandboxWithoutACommandRegistryIs501(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-agent", ConnectOperationSession, "cat")
	if _, status, body := dial(t, run.URI, run.Token); status != http.StatusNotImplemented || !strings.Contains(body, `"id":"not_implemented"`) || !strings.Contains(body, `use the \"stream\" operation`) {
		t.Fatalf("agent session sandbox = %d %s, want 501 naming the stream operation", status, body)
	}
	if r := f.record(t, run.ExecutionID); r.StoppedAt == nil || r.ExitCode != nil {
		t.Fatalf("record = %+v, want closed with no exit", r)
	}
	if len(f.box.commands()) != 0 {
		t.Fatal("an unsupported session ran something")
	}
}

// The first frame must be start; a token bound to a command runs only that
// command. Either refusal is an error frame, and the record closes unrun.
func TestASessionRunsOnlyTheCommandItWasMintedFor(t *testing.T) {
	for _, tc := range []struct{ name, minted, first, want string }{
		{"stdin before start", "", "\x00hi", "start"},
		{"start without a command", "", `{"type":"start"}`, "start"},
		{"another command", "cat", `{"type":"start","command":"sleep"}`, "does not match the one this connect token was minted for"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t)
			run := f.mint(t, "os-1", ConnectOperationSession, tc.minted)
			conn := f.open(t, run)
			kind := websocket.TextMessage
			if tc.first[0] == 0 {
				kind = websocket.BinaryMessage
			}
			if err := conn.WriteMessage(kind, []byte(tc.first)); err != nil {
				t.Fatal(err)
			}
			if frame, _ := next(t, conn); frame.Type != sandboxexec.SessionFrameError || !strings.Contains(frame.Message, tc.want) {
				t.Fatalf("frame = %+v, want an error naming %q", frame, tc.want)
			}
			if r := f.record(t, run.ExecutionID); r.StoppedAt == nil || len(f.box.commands()) != 0 {
				t.Fatalf("record = %+v, argv %v: want closed and nothing run", r, f.box.commands())
			}
		})
	}
}

// A session whose sandbox is gone ends with the gateway's error frame.
func TestASessionInAGoneSandboxEndsWithAnErrorFrame(t *testing.T) {
	f := newSessionFixture(t)
	f.box.set(func(b *sessionBox) { b.gone = true })
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, "cat"))
	started(t, conn, "cat")
	if frame, _ := next(t, conn); frame.Type != sandboxexec.SessionFrameError || frame.Message != "sandbox is no longer running" {
		t.Fatalf("frame = %+v, want the gateway's error", frame)
	}
}

// stop-sandbox-execution ends a session's command with SIGTERM: the client
// reads the exit of the signal that ended it, as after its own SIGTERM, and
// the record closes once, with -1.
func TestAStopEndsASessionsCommandWithItsSignalsExit(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "")
	conn := f.open(t, run)
	started(t, conn, "sleep")
	<-f.box.commandUp
	if err := f.svc.StopExecution(callerCtx(), "os-1", run.ExecutionID); err != nil {
		t.Fatal(err)
	}
	if exit := exitOf(t, conn); *exit.ExitCode != -1 || exit.Signal != "SIGTERM" {
		t.Fatalf("exit = %d %q, want -1 SIGTERM", *exit.ExitCode, exit.Signal)
	}
	if rec := f.record(t, run.ExecutionID); rec.StoppedAt == nil || rec.ExitCode == nil || *rec.ExitCode != -1 {
		t.Fatalf("record = %+v, want closed with -1", rec)
	}
}

// A stop that came before the session's command started is an exit with no
// started frame, which Render's SDKs read as a command that never ran.
func TestASessionStoppedBeforeItsCommandStartedExitsUnstarted(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "cat")
	conn := f.open(t, run)
	if err := f.svc.StopExecution(callerCtx(), "os-1", run.ExecutionID); err != nil {
		t.Fatal(err)
	}
	sendJSON(t, conn, `{"type":"start","command":"cat"}`)
	if exit := exitOf(t, conn); *exit.ExitCode != -1 {
		t.Fatalf("exit = %+v, want -1", exit)
	}
	if len(f.box.commands()) != 0 {
		t.Fatal("a stopped session ran its command")
	}
}

// A session's record reads the same on REST, GraphQL and MCP: operation
// session, the start frame's command, and the exit, -1 for a signal death.
func TestASessionsRecordReadsTheSameOnEverySurface(t *testing.T) {
	f := newSessionFixture(t)
	run := f.mint(t, "os-1", ConnectOperationSession, "")
	conn := f.open(t, run)
	started(t, conn, "sleep")
	<-f.box.commandUp
	sendJSON(t, conn, `{"type":"signal","signal":"SIGINT"}`)
	exitOf(t, conn)
	want := `"operation":"session"`

	resp, err := http.Get(f.api.URL + "/v1/sandboxes/os-1/execs/" + run.ExecutionID + "?ownerId=tea-a")
	if err != nil {
		t.Fatal(err)
	}
	rest, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
		RequestString: `{ sandboxExecutions(id: "os-1", ownerId: "tea-a") { id operation command exitCode } }`})
	gql, _ := json.Marshal(res.Data)

	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	f.svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	out, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandbox_executions", Arguments: map[string]any{"id": "os-1", "ownerId": "tea-a"}})
	if err != nil {
		t.Fatal(err)
	}
	mcpOut, _ := json.Marshal(out.StructuredContent)

	for surface, body := range map[string]string{"REST": string(rest), "GraphQL": string(gql), "MCP": string(mcpOut)} {
		if !strings.Contains(body, want) || !strings.Contains(body, `"command":"sleep"`) || !strings.Contains(body, `"exitCode":-1`) {
			t.Errorf("%s = %s, want the session with its command and exit -1", surface, body)
		}
	}
}

// A session is audited once, as the credential that minted its token, as a
// stream's command is (w9/102): the gate before the upgrade records the
// row, and the dial's second pass records none.
func TestASessionIsAuditedOnceAsItsTokensMinter(t *testing.T) {
	f := newSessionFixture(t)
	spy := &auditSpy{}
	f.svc.Audit = spy
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, ""))
	started(t, conn, "cat")
	sendJSON(t, conn, `{"type":"close_stdin"}`)
	exitOf(t, conn)
	got := spy.callers()
	if len(got) != 2 || got[0].verb != "sandbox.ConnectRun" || got[1] != (auditCaller{"sandbox.SessionExec", got[0].caller, got[0].method}) {
		t.Fatalf("audit rows (verb, caller, method) = %v, want the mint's and one sandbox.SessionExec as its minter", got)
	}
}

// heldConn is bex-api's connection to the gateway, whose writes wait while
// held, as they do once a command that reads no stdin filled the buffers
// between them.
type heldConn struct {
	net.Conn
	held    *atomic.Bool
	release <-chan struct{}
}

func (c heldConn) Write(p []byte) (int, error) {
	if c.held.Load() {
		<-c.release
	}
	return c.Conn.Write(p)
}

// A signal is not held up behind stdin the command does not read: the
// stdin waits for the command, and the signal sent after it still ends the
// command.
func TestASessionSignalPassesStdinTheCommandDoesNotRead(t *testing.T) {
	f := newSessionFixture(t)
	var held atomic.Bool
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	plain := sessionDialer
	t.Cleanup(func() { sessionDialer = plain })
	dialer := *plain
	dialer.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := plain.NetDialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return heldConn{c, &held, release}, nil
	}
	sessionDialer = &dialer
	conn := f.open(t, f.mint(t, "os-1", ConnectOperationSession, ""))
	started(t, conn, "sleep")
	<-f.box.commandUp
	held.Store(true)
	sendStdin(t, conn, "never read")
	sendJSON(t, conn, `{"type":"signal","signal":"SIGTERM"}`)
	if exit := exitOf(t, conn); *exit.ExitCode != -1 || exit.Signal != "SIGTERM" {
		t.Fatalf("exit = %d %q, want -1 SIGTERM", *exit.ExitCode, exit.Signal)
	}
}
