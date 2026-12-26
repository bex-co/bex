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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"context"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
)

func execSandboxClient(t *testing.T, owner string) *Client {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/sandboxes/os-1" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(osSandbox{
			ID: "os-1",
			Metadata: map[string]string{
				metadataOwner:         owner,
				metadataWorkspace:     "tea-a",
				metadataRegime:        metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll),
			},
		})
	}))
	t.Cleanup(upstream.Close)
	return NewClient(upstream.URL)
}

func TestStreamExecAuthorizesMintsTicketAndRelaysSSE(t *testing.T) {
	secret := []byte("exec-secret")
	var gotNamespace, gotSandbox string
	var gotCommand []string
	// Stub gateway: verify the ticket bex-api minted, then emit the CLI's SSE.
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotNamespace, gotSandbox, gotCommand = claims.Namespace, claims.SandboxID, claims.Command
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"hi\\n\"}\n\nevent: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	defer gw.Close()

	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	rr := httptest.NewRecorder()
	err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo hi"}, rr, rr.Flush)
	if err != nil {
		t.Fatalf("StreamExec: %v", err)
	}
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("resp code=%d ct=%q", rr.Code, rr.Header().Get("Content-Type"))
	}
	if body := rr.Body.String(); !strings.Contains(body, `"stream":"stdout"`) || !strings.Contains(body, `"exit_code":0`) {
		t.Errorf("relayed body missing events:\n%s", body)
	}
	// bex-api derived the sandbox namespace from the RESOLVED workspace and signed
	// the exact command — the scoping + integrity guarantees.
	if gotNamespace != "tea-a-sandbox" || gotSandbox != "os-1" {
		t.Errorf("ticket namespace/sandbox = %q/%q", gotNamespace, gotSandbox)
	}
	if !slices.Equal(gotCommand, execArgv("echo hi", "")) {
		t.Errorf("signed command = %q", gotCommand)
	}
}

func TestStreamExecUnavailableWhenUnconfigured(t *testing.T) {
	svc := &Service{Base: &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}}}
	rr := httptest.NewRecorder()
	err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo hi"}, rr, rr.Flush)
	if !errors.Is(err, core.ErrSandboxesUnavailable) {
		t.Errorf("unconfigured err = %v, want ErrSandboxesUnavailable", err)
	}
}

func TestStreamExecAuthzRefusalNeverReachesGateway(t *testing.T) {
	gw := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("authz-refused exec must not reach the gateway")
	}))
	defer gw.Close()
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}, Authz: denyChecker{}},
		Client: NewClient("http://unused"),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}
	rr := httptest.NewRecorder()
	if err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo hi"}, rr, rr.Flush); err == nil {
		t.Fatal("expected authz refusal")
	}
}

func TestExecBufferedParsesSSE(t *testing.T) {
	secret := []byte("exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now()); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"hi\\n\"}\n\n" +
			"event: output\ndata: {\"stream\":\"stderr\",\"data\":\"oops\\n\"}\n\n" +
			"event: exit\ndata: {\"exit_code\":7}\n\n"))
	}))
	defer gw.Close()
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	res, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo hi"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "hi\n" || res.Stderr != "oops\n" || res.ExitCode != 7 {
		t.Errorf("buffered result = %+v", res)
	}
}

func TestExecBufferedFailsClosedWithoutExitEvent(t *testing.T) {
	secret := []byte("exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now()); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"partial\"}\n\n"))
	}))
	t.Cleanup(gw.Close)
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	_, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "echo hi"})
	// A 503 that says the stream broke, not that the runtime is
	// unconfigured.
	if !errors.Is(err, core.ErrUnavailable) || !Transient(err) || errors.Is(err, core.ErrSandboxesUnavailable) {
		t.Fatalf("truncated buffered exec = %v, want a transient 503", err)
	}
}

// failingBody yields an exec stream's first event, then fails the way a
// dropped connection does, naming the gateway's internal address.
type failingBody struct{ events io.Reader }

func (b failingBody) Read(p []byte) (int, error) {
	if n, err := b.events.Read(p); err != io.EOF {
		return n, err
	}
	return 0, errors.New("read tcp 10.0.4.2:50122->10.0.9.9:8443: connection reset by peer")
}

// TestAFailedExecStreamAnswersWithoutItsCause (w5/123): a stream that breaks
// mid-exec answers a fixed sentence without the read error, whose text names
// internal addresses. It is out of reach for now, never an unconfigured
// runtime.
func TestAFailedExecStreamAnswersWithoutItsCause(t *testing.T) {
	_, err := bufferExec(&http.Response{Body: io.NopCloser(failingBody{strings.NewReader("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"partial\"}\n\n")})})
	if !Transient(err) || errors.Is(err, core.ErrSandboxesUnavailable) ||
		!strings.Contains(err.Error(), "the exec stream broke") || strings.Contains(err.Error(), "10.0") {
		t.Fatalf("broken stream = %v, want a transient fixed sentence without its cause", err)
	}
}

// A canceled caller is not an upstream failure: when the request context
// ends the buffered exec's stream (a disconnect, a shutdown), the read
// error answers the context's own error, never the gateway-unreachable
// sentence a real break meets — the same guard the log tail checks before
// emitting its refusal frame. Both endings (a read error, and a clean EOF
// with no exit event) take it.
func TestCanceledExecStreamAnswersContextError(t *testing.T) {
	canceledResponse := func(body io.Reader) *http.Response {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://gateway.invalid/exec", nil)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{Body: io.NopCloser(body), Request: req}
	}
	t.Run("read error", func(t *testing.T) {
		_, err := bufferExec(canceledResponse(failingBody{strings.NewReader("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"partial\"}\n\n")}))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled stream = %v, want context.Canceled", err)
		}
	})
	t.Run("eof without exit", func(t *testing.T) {
		_, err := bufferExec(canceledResponse(strings.NewReader("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"partial\"}\n\n")))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled stream = %v, want context.Canceled", err)
		}
	})
	t.Run("dial", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		svc := &Service{Base: &core.Base{Namespace: "default"}, Exec: &ExecConfig{Secret: []byte("exec-secret"), GatewayURL: "http://gateway.invalid/exec", Client: http.DefaultClient}}
		if _, err := svc.mintAndDial(ctx, "tea-a", "os-1", "", "", []string{"true"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled dial = %v, want context.Canceled", err)
		}
	})
}

func TestBufferExecMapsTerminalGatewayCodeToNotFound(t *testing.T) {
	// The gateway's real shape since w7/m147 (pinned CLI keys + internal code).
	resp := &http.Response{Body: io.NopCloser(strings.NewReader(
		"event: error\ndata: {\"status\":404,\"message\":\"sandbox is no longer running\",\"error\":\"sandbox is no longer running\",\"code\":\"sandbox_terminated\"}\n\n",
	))}
	_, err := bufferExec(resp)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("terminal SSE err=%v, want ErrNotFound", err)
	}
}

// TestExecBufferedCapsCumulativeOutput pins w1/m65 F8: a command producing more
// than maxExecOutputBytes of combined output is truncated at the cap (with
// Truncated=true) instead of buffering unbounded output that could exhaust the
// shared API pod. Each SSE line stays under the per-line scanner cap; it's the
// NUMBER of lines that the fix bounds.
func TestExecBufferedCapsCumulativeOutput(t *testing.T) {
	secret := []byte("exec-secret")
	chunk := strings.Repeat("x", 700_000) // < 1 MiB per SSE line; several exceed the 2 MiB cumulative cap
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now()); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		for i := 0; i < 6; i++ { // 6 * 700 KB = 4.2 MB of output, well over the 2 MiB cap
			_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"" + chunk + "\"}\n\n"))
			if fl != nil {
				fl.Flush()
			}
		}
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	defer gw.Close()
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	res, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "yes"})
	if err != nil {
		t.Fatalf("ExecBuffered: %v", err)
	}
	if !res.Truncated {
		t.Error("over-cap output must report Truncated=true")
	}
	if total := len(res.Stdout) + len(res.Stderr); total > maxExecOutputBytes {
		t.Errorf("buffered output = %d bytes, exceeds cap %d", total, maxExecOutputBytes)
	} else if total < maxExecOutputBytes/2 {
		t.Errorf("buffered output = %d bytes, suspiciously small (cap not exercised)", total)
	}
}

func TestExecEnforcesOwnerAndWorkspaceAdminOverride(t *testing.T) {
	secret := []byte("exec-secret")
	gatewayCalls := 0
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayCalls++
		if _, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now()); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	t.Cleanup(gw.Close)

	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a", "id-admin": "tea-a"},
			Authz:     adminChecker{},
		},
		Client: execSandboxClient(t, "id-b"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}

	rr := httptest.NewRecorder()
	err := svc.StreamExec(identityCtx("id-a"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}, rr, rr.Flush)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-owner exec = %v, want non-enumerating not found", err)
	}
	if gatewayCalls != 0 {
		t.Fatalf("cross-owner exec reached gateway %d time(s)", gatewayCalls)
	}

	rr = httptest.NewRecorder()
	if err := svc.StreamExec(identityCtx("id-admin"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}, rr, rr.Flush); err != nil {
		t.Fatalf("workspace-admin exec: %v", err)
	}
	if gatewayCalls != 1 {
		t.Fatalf("workspace-admin exec reached gateway %d time(s), want 1", gatewayCalls)
	}
}

// The Completer reads a session's driver status file through the gateway exec
// boundary from a system loop with NO caller identity. The gateway rejects an
// empty-subject ticket as malformed (sandboxexec.Verify), so mintAndDial must
// fall back to a stable system subject — otherwise every status read 401s and
// the session strands in `running` forever (the w3/m43 live-E2E failure).
func TestReadSessionStatusMintsSystemSubjectWithoutIdentity(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/sandboxes/os-agent" {
			sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
				metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
			}}
			sb.Status.State = "running" // a live sandbox: the status read must proceed
			_ = json.NewEncoder(w).Encode(sb)
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	secret := []byte("exec-secret")
	var gotSubject string
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			// This is exactly what the pre-fix empty subject produced: reject as the
			// gateway does, so the test fails loudly on regression.
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		gotSubject = claims.Subject
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"{\\\"state\\\":\\\"succeeded\\\"}\"}\n\n"))
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	defer gateway.Close()

	service := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: NewClient(upstream.URL),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gateway.URL, Client: gateway.Client()},
	}
	lifecycle := &AgentSessionLifecycle{service: service}

	// context.Background() carries NO identity — the Completer's exact situation.
	raw, err := lifecycle.ReadSessionStatus(context.Background(), "tea-a", "ags-one", "os-agent")
	if err != nil {
		t.Fatalf("ReadSessionStatus without identity: %v", err)
	}
	if !strings.Contains(raw, `"state":"succeeded"`) {
		t.Fatalf("status content = %q, want the succeeded status", raw)
	}
	if gotSubject != systemExecSubject {
		t.Fatalf("ticket subject = %q, want the system sentinel %q", gotSubject, systemExecSubject)
	}
}

// ReadSessionTranscript (ADR051) harvests the driver's session log over the same
// pods/exec boundary as ReadSessionStatus (a `tail` of the log file), under the
// system subject with no caller identity. The log streams to the caller line by
// line (w4/677): a line split across output events arrives whole, stderr is
// not log, and a last line without its newline still arrives.
func TestReadSessionTranscriptHarvestsLogOverExecBoundary(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/sandboxes/os-agent" {
			sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
				metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
			}}
			sb.Status.State = "running"
			_ = json.NewEncoder(w).Encode(sb)
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	secret := []byte("exec-secret")
	var gotSubject, gotCommand string
	logLine := `{"at":"t","type":"ui-message","part":{"type":"text","text":"hi"}}`
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		gotSubject = claims.Subject
		if len(claims.Command) == 3 {
			gotCommand = claims.Command[2] // the `tail … session.jsonl` shell line
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range []map[string]string{
			{"stream": "stdout", "data": logLine[:10]},
			{"stream": "stderr", "data": "tail: noise\n"},
			{"stream": "stdout", "data": logLine[10:] + "\n" + logLine[:20]},
			{"stream": "stdout", "data": logLine[20:]},
		} {
			out, _ := json.Marshal(ev)
			fmt.Fprintf(w, "event: output\ndata: %s\n\n", out)
		}
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	defer gateway.Close()

	service := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: NewClient(upstream.URL),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gateway.URL, Client: gateway.Client()},
	}
	lifecycle := &AgentSessionLifecycle{service: service}

	var lines []string
	size, err := lifecycle.ReadSessionTranscript(context.Background(), "tea-a", "ags-one", "os-agent",
		func(line []byte) { lines = append(lines, string(line)) })
	if err != nil {
		t.Fatalf("ReadSessionTranscript: %v", err)
	}
	if !slices.Equal(lines, []string{logLine, logLine}) || size != int64(2*len(logLine)+1) {
		t.Fatalf("harvested lines = %q (size %d), want the driver log line twice", lines, size)
	}
	if gotSubject != systemExecSubject {
		t.Fatalf("ticket subject = %q, want %q", gotSubject, systemExecSubject)
	}
	if !strings.Contains(gotCommand, agentSessionLogPath) {
		t.Fatalf("exec command = %q, want a read of %q", gotCommand, agentSessionLogPath)
	}
}

// The harvest streams a full 16 MiB driver log without holding it (w4/677):
// while the lines arrive, the heap grows by the read buffers, not by the log.
func TestReadSessionTranscriptStreamsTheLogWithoutHoldingIt(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
			metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
			metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
		}}
		sb.Status.State = "running"
		_ = json.NewEncoder(w).Encode(sb)
	}))
	defer upstream.Close()
	line := fmt.Sprintf(`{"turn":1,"partIndex":0,"part":{"type":"text-delta","id":"t","delta":%q}}`, strings.Repeat("x", 400))
	var log strings.Builder
	for log.Len()+len(line) < maxTranscriptLogBytes {
		log.WriteString(line + "\n")
	}
	logSize, wantLines := log.Len(), log.Len()/(len(line)+1)
	var body bytes.Buffer
	for rest := log.String(); rest != ""; {
		n := min(len(rest), 32<<10)
		out, _ := json.Marshal(map[string]string{"stream": "stdout", "data": rest[:n]})
		fmt.Fprintf(&body, "event: output\ndata: %s\n\n", out)
		rest = rest[n:]
	}
	body.WriteString("event: exit\ndata: {\"exit_code\":0}\n\n")
	log.Reset()
	secret := []byte("exec-secret")
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write(body.Bytes())
	}))
	defer gateway.Close()
	lifecycle := &AgentSessionLifecycle{service: &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: NewClient(upstream.URL),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gateway.URL, Client: gateway.Client()},
	}}

	liveHeap := func() int64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	base, peak, lines := liveHeap(), int64(0), 0
	size, err := lifecycle.ReadSessionTranscript(context.Background(), "tea-a", "ags-one", "os-agent", func(got []byte) {
		if string(got) != line {
			t.Fatalf("line %d = %.80q, want the log line", lines, got)
		}
		if lines++; lines%1000 == 0 {
			peak = max(peak, liveHeap()-base)
		}
	})
	if err != nil || size != int64(logSize) || lines != wantLines {
		t.Fatalf("ReadSessionTranscript = %d bytes in %d lines, %v; want %d bytes in %d lines", size, lines, err, logSize, wantLines)
	}
	if peak > 4<<20 {
		t.Fatalf("streaming a %d-byte log held %d more bytes at its peak, want only the read buffers", logSize, peak)
	}
}

// InterruptSessionTurn (ADR047 D12) writes the sentinel the driver watches, as
// one exec command over the same system-subject boundary the status read uses:
// the turn's number goes into the file beside the status file, whole.
func TestInterruptSessionTurnWritesTheSentinelOverExecBoundary(t *testing.T) {
	state := "running"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/sandboxes/os-agent" {
			sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
				metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
			}}
			sb.Status.State = state
			_ = json.NewEncoder(w).Encode(sb)
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	secret := []byte("exec-secret")
	var gotSubject string
	var gotArgv []string
	exit := 0
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		gotSubject, gotArgv = claims.Subject, claims.Command
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: exit\ndata: {\"exit_code\":%d}\n\n", exit)
	}))
	defer gateway.Close()

	service := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: NewClient(upstream.URL),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gateway.URL, Client: gateway.Client()},
	}
	lifecycle := &AgentSessionLifecycle{service: service}

	if err := lifecycle.InterruptSessionTurn(context.Background(), "tea-a", "ags-one", "os-agent", 7); err != nil {
		t.Fatalf("InterruptSessionTurn: %v", err)
	}
	if gotSubject != systemExecSubject {
		t.Fatalf("ticket subject = %q, want %q", gotSubject, systemExecSubject)
	}
	want := "printf %d 7 > /var/run/bex-agent/interrupt.tmp && mv -f /var/run/bex-agent/interrupt.tmp /var/run/bex-agent/interrupt"
	if len(gotArgv) != 3 || gotArgv[2] != want {
		t.Fatalf("exec argv = %q, want the sentinel write %q", gotArgv, want)
	}
	// A write that fails is an error, not a silent no-op.
	exit = 1
	if err := lifecycle.InterruptSessionTurn(context.Background(), "tea-a", "ags-one", "os-agent", 7); err == nil {
		t.Fatal("a failed sentinel write reported success")
	}
	// A sandbox that is gone, or bound to another session, is NotFound.
	exit = 0
	if err := lifecycle.InterruptSessionTurn(context.Background(), "tea-a", "ags-other", "os-agent", 7); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a sandbox bound to another session = %v, want NotFound", err)
	}
	state = "terminated"
	if err := lifecycle.InterruptSessionTurn(context.Background(), "tea-a", "ags-one", "os-agent", 7); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a terminated sandbox = %v, want NotFound", err)
	}
}

// contributorChecker models a workspace contributor: they hold can_operate /
// can_view_logs but NOT can_create or can_view_sensitive — the exact role gap
// round-13 #1 and round-16 #7 close (caller-selected sandbox commands are
// create-like; agent-session sandboxes additionally require can_view_sensitive).
type contributorChecker struct{}

func (contributorChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	switch relation {
	case core.RelCanCreate, core.RelCanViewSensitive, core.RelCanManage:
		return false, nil
	default:
		return true, nil
	}
}

func agentSessionSandboxClient(t *testing.T, owner string) *Client {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/sandboxes/os-agent" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(osSandbox{
			ID: "os-agent",
			Metadata: map[string]string{
				metadataOwner:             owner,
				metadataWorkspace:         "tea-a",
				metadataRegime:            metadataSandboxRegime,
				metadataNetworkPolicy:     string(NetworkPolicyDenyAll),
				agentsession.LabelSession: "ags-one",
			},
		})
	}))
	t.Cleanup(upstream.Close)
	return NewClient(upstream.URL)
}

// TestExecAgentSessionSandboxRequiresViewSensitive (round-13 #1 + round-16 #7):
// a contributor (can_operate only) must not exec arbitrary commands into any
// sandbox — create-like command selection requires can_create, and a
// session-bound sandbox additionally requires can_view_sensitive.
func TestExecAgentSessionSandboxRequiresViewSensitive(t *testing.T) {
	gw := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("contributor exec must never reach the gateway")
	}))
	t.Cleanup(gw.Close)

	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a"},
			Authz:     contributorChecker{},
		},
		Client: agentSessionSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}
	rr := httptest.NewRecorder()
	err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "cat .env"}, rr, rr.Flush)
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("contributor exec into agent sandbox = %v, want ErrForbidden", err)
	}

	// The same caller on an ordinary owned sandbox is also refused: Command is
	// executable selection (round-16 #7), not a lifecycle verb.
	ordinary := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a"},
			Authz:     contributorChecker{},
		},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}
	if _, err := ordinary.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("contributor exec on ordinary sandbox = %v, want ErrForbidden", err)
	}
}

// A developer (can_view_sensitive) exec-ing their own agent-session sandbox
// stays allowed, and the minted ticket now carries the agent-session binding so
// the gateway can re-require the relation at redemption and while the stream is
// live (round-13 #1/#3 defense in depth).
func TestExecAgentSessionSandboxSignsSessionClaimForDeveloper(t *testing.T) {
	secret := []byte("exec-secret")
	var gotAgentSession string
	var gotCommand []string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		gotAgentSession = claims.AgentSessionID
		gotCommand = claims.Command
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	t.Cleanup(gw.Close)

	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}, Authz: adminChecker{}},
		Client: agentSessionSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	if _, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "id"}); err != nil {
		t.Fatalf("developer exec into own agent sandbox: %v", err)
	}
	if gotAgentSession != "ags-one" {
		t.Fatalf("ticket agent-session claim = %q, want ags-one", gotAgentSession)
	}
	// An agent session's command starts in its checkout, the image's working
	// directory, not in $HOME (w32/m348 t004).
	if want := agentExecArgv("id"); !slices.Equal(gotCommand, want) {
		t.Fatalf("agent-session argv = %q, want %q", gotCommand, want)
	}
}

// A sandbox whose OpenSandbox state is terminal/errored (its pod exited) can
// never report a success status; ReadSessionStatus must surface NotFound so the
// Completer finalizes the session as failed instead of exec-ing into a dead pod
// forever (w3/m43 crash-leg stranding). An errored one is probed once for how
// its container ended (reachability_test.go); an unknown state is not
// terminal.
func TestReadSessionStatusFailsClosedOnTerminalSandbox(t *testing.T) {
	for _, state := range []string{"terminated", "Deleted"} {
		t.Run("state="+state, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/sandboxes/os-agent" {
					sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
						metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
						metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
					}}
					sb.Status.State = state
					_ = json.NewEncoder(w).Encode(sb)
					return
				}
				http.NotFound(w, r)
			}))
			defer upstream.Close()
			gateway := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("a terminal sandbox must never be exec'd")
			}))
			defer gateway.Close()

			service := &Service{
				Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
				Client: NewClient(upstream.URL),
				Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gateway.URL, Client: gateway.Client()},
			}
			lifecycle := &AgentSessionLifecycle{service: service}
			_, err := lifecycle.ReadSessionStatus(context.Background(), "tea-a", "ags-one", "os-agent")
			if !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("terminal-state read err = %v, want ErrNotFound", err)
			}
		})
	}
}

// Whether a session's sandbox runs decides whether an editor's wake may replace
// it, so a sandbox is down only when the runtime says so: a state bex does not
// know, a runtime that does not answer and a failed save's sandbox that runs on
// are not that.
func TestAgentSessionSandboxUp(t *testing.T) {
	const down, up, unsaid = "down", "up", "unsaid"
	for name, tc := range map[string]struct {
		state, reason string
		code          int
		want          string
	}{
		"running":                            {state: "Running", want: up},
		"runs on after a save failed":        {state: "Running", reason: osReasonPauseFailed, want: up},
		"creating":                           {state: "Pending", want: up},
		"resuming":                           {state: "Resuming", want: up},
		"being paused for its save":          {state: "Pausing", want: down},
		"paused for its save":                {state: "Paused", want: down},
		"its container ended":                {state: "Failed", want: down},
		"terminated":                         {state: "Terminated", want: down},
		"gone":                               {code: http.StatusNotFound, want: down},
		"a state bex does not know":          {state: "Migrating", want: unsaid},
		"the runtime fails to answer for it": {code: http.StatusInternalServerError, want: unsaid},
	} {
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.code != 0 {
					http.Error(w, "{}", tc.code)
					return
				}
				sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
					metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
					metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
				}}
				sb.Status.State, sb.Status.Reason = tc.state, tc.reason
				_ = json.NewEncoder(w).Encode(sb)
			}))
			defer upstream.Close()
			lifecycle := &AgentSessionLifecycle{service: &Service{
				Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
				Client: NewClient(upstream.URL),
				Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: "http://gateway.invalid"},
			}}
			isUp, err := lifecycle.AgentSessionSandboxUp(context.Background(), "tea-a", "ags-one", "os-agent")
			got := down
			if isUp {
				got = up
			}
			if err != nil {
				got = unsaid
			}
			if got != tc.want || (err != nil && isUp) {
				t.Fatalf("up = %t / %v, want %s", isUp, err, tc.want)
			}
		})
	}
}

// deadlineRecorder is a ResponseWriter whose connection deadlines are
// observable: http.ResponseController finds SetWriteDeadline on it.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
	headerAt  int // len(deadlines) when the status was written
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.deadlines = append(d.deadlines, t)
	return nil
}

func (d *deadlineRecorder) WriteHeader(code int) {
	d.headerAt = len(d.deadlines)
	d.ResponseRecorder.WriteHeader(code)
}

// w8/m151: allowLongResume's 210 s write deadline only has to outlast a
// resume. Once the gateway accepts, the stream lifts it, so an exec runs as
// long as its command does instead of dying 210 s in, printing or not.
func TestStreamExecLiftsTheResumeWriteDeadlineOnceTheGatewayAccepts(t *testing.T) {
	secret := []byte("exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":6}\n\n"))
	}))
	defer gw.Close()
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	r := allowLongResume(w, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(callerCtx()))
	if len(w.deadlines) != 1 || time.Until(w.deadlines[0]) < LongResumeWait {
		t.Fatalf("allowLongResume set %v, want one deadline past the resume wait", w.deadlines)
	}
	if err := svc.StreamExec(r.Context(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "long"}, w, w.Flush); err != nil {
		t.Fatalf("StreamExec: %v", err)
	}
	if len(w.deadlines) != 2 || !w.deadlines[1].IsZero() || w.headerAt != 1 {
		t.Fatalf("deadlines %v (header written after %d), want the resume deadline lifted after the gateway accepted", w.deadlines, w.headerAt)
	}
	if !strings.Contains(w.Body.String(), `"exit_code":6`) {
		t.Errorf("exit event not relayed: %s", w.Body.String())
	}

	// A refused dial keeps the deadline: nothing streams, and the error is an
	// ordinary HTTP answer.
	refused := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: "http://127.0.0.1:1", Client: gw.Client()},
	}
	w2 := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	r2 := allowLongResume(w2, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(callerCtx()))
	_ = refused.StreamExec(r2.Context(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "long"}, w2, w2.Flush)
	if len(w2.deadlines) != 1 {
		t.Fatalf("a refused dial changed the deadline: %v", w2.deadlines)
	}
}

// Render's exec contract (w32/m348): the command is one string, passed to
// `bash -c` (Render SDK 1.8.0 `SandboxClient.exec`) in a new shell in the
// sandbox's starting directory (render.com/docs/sandboxes-executing, read
// 2026-12-03). bex must hand the string over untouched, as ONE argument:
// splitting it on spaces, or quoting it again, would change what runs.
func TestExecHandsTheCommandStringToTheWrapperAsOneUntouchedArgument(t *testing.T) {
	secret := []byte("exec-secret")
	var gotCommand []string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotCommand = claims.Command
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":3}\n\n"))
	}))
	defer gw.Close()
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Client: execSandboxClient(t, "id-a"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	const command = `ls /tmp | wc -l && echo "a  b" > /tmp/out; cat < /tmp/out; exit 3`
	res, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: command})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if len(gotCommand) == 0 || gotCommand[len(gotCommand)-1] != command {
		t.Errorf("argv = %q: the command must arrive as one untouched last argument", gotCommand)
	}
	// A nonzero exit is data the caller reads, never an error (the SDK does not
	// raise on one, per the same page).
	if res.ExitCode != 3 {
		t.Errorf("exit code = %d, want 3 returned as data", res.ExitCode)
	}
}

// execWorkspaceSensitiveChecker allows cached Check for everything and fresh
// RelCanCreate, but denies fresh RelCanViewSensitive — modeling a caller whose
// sensitive access is missing or just revoked while a positive cache entry is
// still warm.
type execWorkspaceSensitiveChecker struct{}

func (execWorkspaceSensitiveChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}
func (execWorkspaceSensitiveChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanViewSensitive, nil
}

// w33/m1061 (t001): authorizeExecTarget enforces fresh workspace
// RelCanViewSensitive (and therefore bex.sensitive on delegated OAuth tokens)
// even on non-agent sandboxes before reaching OpenSandbox or the gateway.
func TestExecRequiresFreshWorkspaceViewSensitive(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("refused exec must not query OpenSandbox")
	}))
	t.Cleanup(upstream.Close)
	gw := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("refused exec must not reach gateway")
	}))
	t.Cleanup(gw.Close)

	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a"},
			Authz:     execWorkspaceSensitiveChecker{},
		},
		Client: NewClient(upstream.URL),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}

	// 1. Fresh RelCanViewSensitive denied on a non-agent sandbox.
	if _, err := svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ExecBuffered without fresh RelCanViewSensitive = %v, want ErrForbidden", err)
	}
	rr := httptest.NewRecorder()
	if err := svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}, rr, rr.Flush); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("StreamExec without fresh RelCanViewSensitive = %v, want ErrForbidden", err)
	}
	if _, err := svc.ConnectRun(callerCtx(), ConnectRequest{OwnerID: "tea-a", SandboxID: "os-1", Operation: ConnectOperationStream, Command: "id"}, "https://api.example.com"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ConnectRun without fresh RelCanViewSensitive = %v, want ErrForbidden", err)
	}

	// 2. Delegated human OAuth token holding only bex.write (no bex.sensitive)
	// fails with insufficient_token_scope before touching OpenSandbox even when
	// OpenFGA allows everything.
	svc.Authz = adminChecker{}
	writeOnly := core.WithIdentity(context.Background(), core.Identity{
		Subject: "id-a", Method: core.MethodOAuth2, ClientID: "dcr-client", Human: true,
		CanonicalScopes: core.ScopeWrite,
	})
	if _, err := svc.ExecBuffered(writeOnly, ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "id"}); codeOf(err) != core.InsufficientScopeCode {
		t.Fatalf("ExecBuffered with bex.write only = %v, want %s", err, core.InsufficientScopeCode)
	}
	if _, err := svc.ConnectRun(writeOnly, ConnectRequest{OwnerID: "tea-a", SandboxID: "os-1", Operation: ConnectOperationStream, Command: "id"}, "https://api.example.com"); codeOf(err) != core.InsufficientScopeCode {
		t.Fatalf("ConnectRun with bex.write only = %v, want %s", err, core.InsufficientScopeCode)
	}
}
