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

package agentattach

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestKubePodIPResolverRejectsTerminalPodAndContainer(t *testing.T) {
	for _, pod := range []*corev1.Pod{
		{ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "ns"}, Status: corev1.PodStatus{Phase: corev1.PodFailed, PodIP: "10.0.0.1"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "ns"}, Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: "10.0.0.1", ContainerStatuses: []corev1.ContainerStatus{{Name: "sandbox", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1}}}}}},
	} {
		resolver := KubePodIPResolver{Client: fake.NewSimpleClientset(pod)}
		if ip, err := resolver.PodIP(context.Background(), "ns", "pod"); err == nil || ip != "" {
			t.Fatalf("phase=%s ip=%q err=%v, want terminal rejection", pod.Status.Phase, ip, err)
		}
	}
}

// TestReadSSEDataBounded pins w1/m65 F10: a single SSE part larger than the cap
// is refused with errPartTooLarge (bounded read) instead of being buffered
// without limit by the old ReadString('\n'), while a normal part and the [DONE]
// sentinel still parse.
func TestReadSSEDataBounded(t *testing.T) {
	// A normal part parses verbatim.
	r := bufio.NewReader(strings.NewReader("data: {\"ok\":true}\n\n"))
	payload, done, err := readSSEData(r, maxSSEPartBytes)
	if err != nil || done || payload != `{"ok":true}` {
		t.Fatalf("normal part = %q,%v,%v", payload, done, err)
	}
	// A part far larger than the supplied cap is refused with a bounded read.
	big := "data: " + strings.Repeat("A", 8192) + "\n\n"
	r = bufio.NewReader(strings.NewReader(big))
	if _, _, err := readSSEData(r, 512); !errors.Is(err, errPartTooLarge) {
		t.Fatalf("oversized part err = %v, want errPartTooLarge", err)
	}
	// The [DONE] sentinel is recognized.
	r = bufio.NewReader(strings.NewReader("data: [DONE]\n\n"))
	if _, isDone, err := readSSEData(r, maxSSEPartBytes); err != nil || !isDone {
		t.Fatalf("done sentinel = %v,%v", isDone, err)
	}
}

// fakeAttachStore is an in-memory transcript Store (ordered parts keyed by
// (session, seq) with idempotent append) plus a single-use nonce claim, so it
// also backs the test's NonceGuard.
type fakeAttachStore struct {
	mu            sync.Mutex
	parts         map[string]map[int64]store.AgentSessionTranscriptPart
	claims        map[string]bool
	turns         map[string][]store.AgentSessionTurn
	sessions      map[string]store.AgentSession
	started       []store.SSHSessionAudit
	ended         []string
	appendBatches atomic.Int32
	replayStarts  []store.TranscriptPosition
}

func newFakeAttachStore() *fakeAttachStore {
	return &fakeAttachStore{parts: map[string]map[int64]store.AgentSessionTranscriptPart{}, claims: map[string]bool{}, turns: map[string][]store.AgentSessionTurn{}, sessions: map[string]store.AgentSession{}}
}

// GetAgentSession answers the session row set with setSession, ErrNotFound
// for any other.
func (f *fakeAttachStore) GetAgentSession(_ context.Context, id string) (store.AgentSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	record, ok := f.sessions[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	return record, nil
}

func (f *fakeAttachStore) setSession(id, phase, sandboxID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[id] = store.AgentSession{ID: id, Phase: phase, SandboxID: sandboxID}
}

func (f *fakeAttachStore) AppendAgentSessionTranscript(_ context.Context, id string, parts []store.AgentSessionTranscriptPart) error {
	f.appendBatches.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.parts[id] == nil {
		f.parts[id] = map[int64]store.AgentSessionTranscriptPart{}
	}
	for _, p := range parts {
		index := p.PartIndex
		if index == 0 && p.Seq > 0 {
			index = p.Seq
		}
		duplicate := false
		for _, existing := range f.parts[id] {
			if existing.Turn == p.Turn && existing.PartIndex == index {
				duplicate = true
			}
		}
		if duplicate {
			continue
		}
		seq := int64(len(f.parts[id]))
		p.Seq, p.PartIndex = seq, index
		f.parts[id][seq] = p
	}
	return nil
}

// AgentSessionTranscript is the seq-ordered read tests use to inspect what was
// persisted (write order).
func (f *fakeAttachStore) AgentSessionTranscript(_ context.Context, id string, afterSeq int64, maxBytes int64, _ int) ([]store.AgentSessionTranscriptPart, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]store.AgentSessionTranscriptPart, 0)
	for seq, p := range f.parts[id] {
		if seq > afterSeq {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out, nil
}

func (f *fakeAttachStore) AgentSessionTranscriptPrefix(_ context.Context, id string, through store.TranscriptPosition, live bool) (store.TranscriptPrefix, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var prefix store.TranscriptPrefix
	for _, t := range f.turns[id] {
		if t.Turn == through.Turn {
			prefix.Valid = true
		}
	}
	found := through.PartIndex == -1
	for _, p := range f.parts[id] {
		if p.Turn > through.Turn || (p.Turn == through.Turn && p.PartIndex > through.PartIndex) {
			continue
		}
		if p.Partial {
			return store.TranscriptPrefix{}, nil
		}
		prefix.Bytes += int64(len(p.Part))
		if p.Position() == through {
			found = true
			prefix.Legacy = !p.Item
		}
		if live && p.Turn == through.Turn {
			prefix.Indexes = append(prefix.Indexes, p.PartIndex)
		}
	}
	prefix.Valid = prefix.Valid && found
	return prefix, nil
}

func (f *fakeAttachStore) AgentSessionTranscriptReplay(_ context.Context, id string, after store.TranscriptPosition, maxBytes int64, _ int) ([]store.AgentSessionTranscriptPart, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]store.AgentSessionTranscriptPart, 0)
	f.replayStarts = append(f.replayStarts, after)
	for _, p := range f.parts[id] {
		if p.Turn > after.Turn || (p.Turn == after.Turn && p.PartIndex > after.PartIndex) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Turn != out[j].Turn {
			return out[i].Turn < out[j].Turn
		}
		return out[i].PartIndex < out[j].PartIndex
	})
	// Honor the store's bounded-read contract: never return past the budget.
	var total int64
	for i, p := range out {
		if total+int64(len(p.Part)) > maxBytes {
			return out[:i], nil
		}
		total += int64(len(p.Part))
	}
	return out, nil
}

func (f *fakeAttachStore) AgentSessionTranscriptBytes(_ context.Context, id string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var total int64
	for _, p := range f.parts[id] {
		total += int64(len(p.Part))
	}
	return total, nil
}

func (f *fakeAttachStore) AgentSessionTranscriptMaxSeq(_ context.Context, id string) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	max, ok := int64(-1), false
	for seq := range f.parts[id] {
		if !ok || seq > max {
			max, ok = seq, true
		}
	}
	return max, ok, nil
}

func (f *fakeAttachStore) AgentSessionTranscriptTurnMaxIndex(_ context.Context, id string, turn int) (int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	max, ok := int64(-1), false
	for _, p := range f.parts[id] {
		if p.Turn == turn && (!ok || p.PartIndex > max) {
			max, ok = p.PartIndex, true
		}
	}
	return max, ok, nil
}

func (f *fakeAttachStore) AgentSessionReplayPrompts(_ context.Context, id string, afterTurn int) ([]store.AgentSessionTurn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var turns []store.AgentSessionTurn
	for _, t := range f.turns[id] {
		if t.Turn > afterTurn {
			turns = append(turns, t)
		}
	}
	return turns, nil
}

func (f *fakeAttachStore) ClaimShellNonce(_ context.Context, nonce string, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claims[nonce] {
		return false, nil
	}
	f.claims[nonce] = true
	return true, nil
}

func (f *fakeAttachStore) StartSSHSession(_ context.Context, audit store.SSHSessionAudit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, audit)
	return nil
}

func (f *fakeAttachStore) EndSSHSession(_ context.Context, id, result string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, id+":"+result)
	return nil
}

func (f *fakeAttachStore) StartedSessions() []store.SSHSessionAudit {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.SSHSessionAudit(nil), f.started...)
}

type fixedPodIP struct {
	ip  string
	err error
}

func (r fixedPodIP) PodIP(context.Context, string, string) (string, error) { return r.ip, r.err }

// fakeDriver serves the driver's SSE `/stream`: it replays the given history
// parts (each a `data: <json>` line) then the `[DONE]` sentinel, exactly like
// the in-sandbox UIMessageStreamHub on a closed stream.
func fakeDriver(history []string) (*httptest.Server, string, int) {
	mux := http.NewServeMux()
	mux.HandleFunc("/stream", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("x-vercel-ai-ui-message-stream", "v1")
		fl := w.(http.Flusher)
		for _, part := range history {
			_, _ = io.WriteString(w, "data: "+part+"\n\n")
			fl.Flush()
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		fl.Flush()
	})
	srv := httptest.NewServer(mux)
	host, portStr, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	port, _ := strconv.Atoi(portStr)
	return srv, host, port
}

func newAttachGateway(st *fakeAttachStore, pods PodIPResolver, secret []byte, port int) *Server {
	return &Server{
		Secret: secret, Store: st, Pods: pods, DriverPort: port,
		AllowedOrigins: []string{"https://dashboard.bex.co"},
		Now:            func() time.Time { return time.Unix(1_800_000_000, 0) },
		Metrics:        sshgateway.NewMetrics(prometheus.NewRegistry()),
		Limits:         sshgateway.NewSessionLimiter(100, 5),
		Nonces:         &sshgateway.NonceGuard{Store: st},
		SessionTimeout: time.Minute,
	}
}

func attachTicket(t *testing.T, secret []byte, session string) string {
	t.Helper()
	tok, err := agentsessionticket.Mint(secret, agentsessionticket.Claims{
		Subject: "alice", SessionID: session, SandboxID: "sandbox-1", Pod: "sandbox-1-0",
		Workspace: "tea-a", Namespace: "tea-a-sandbox", Action: agentsessionticket.ActionRead,
		IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func turnTicket(t *testing.T, secret []byte, session string) string {
	t.Helper()
	tok, err := agentsessionticket.Mint(secret, agentsessionticket.Claims{
		Subject: "alice", SessionID: session, SandboxID: "sandbox-1", Pod: "sandbox-1-0",
		Workspace: "tea-a", Namespace: "tea-a-sandbox", Action: agentsessionticket.ActionTurn,
		Turn:     1,
		IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// dataPayloads extracts the `data:` payloads (excluding the [DONE] sentinel)
// from an SSE response body, preserving order.
func dataPayloads(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if payload, ok := strings.CutPrefix(line, "data: "); ok && payload != "[DONE]" {
			out = append(out, payload)
		}
	}
	return out
}

func TestAgentAttachReplaysThenSplicesLiveAndTees(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000001"
	st := newFakeAttachStore()
	// Pre-seed the transcript with the first part, as if an earlier attach had
	// already teed it. The driver still replays its full history.
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Part: []byte(`{"type":"start"}`)},
	})
	driver, host, port := fakeDriver([]string{`{"type":"start"}`, `{"type":"text-start","id":"t"}`, `{"type":"text-delta","id":"t","delta":"hi"}`, `{"type":"data-acp-info","data":{},"transient":true}`, `{"type":"text-end","id":"t"}`})
	defer driver.Close()

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("x-vercel-ai-ui-message-stream") != "v1" {
		t.Fatalf("missing v1 marker: %v", resp.Header)
	}
	body, _ := io.ReadAll(resp.Body)
	got := string(body)

	// The client sees each chunk exactly once (replay of stored seq 0, then the
	// live chunks spliced after it, verbatim) and terminates with [DONE].
	payloads := dataPayloads(got)
	want := []string{`{"type":"start"}`, `{"type":"text-start","id":"t"}`, `{"type":"text-delta","id":"t","delta":"hi"}`, `{"type":"data-acp-info","data":{},"transient":true}`, `{"type":"text-end","id":"t"}`}
	if fmt.Sprint(payloads) != fmt.Sprint(want) {
		t.Fatalf("client parts = %v, want %v (no dup of the replayed part)", payloads, want)
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "data: [DONE]") {
		t.Fatalf("stream did not terminate with [DONE]:\n%s", got)
	}
	// Verbatim: the exact framing the client received matches what the driver emits.
	if !strings.Contains(got, "data: {\"type\":\"text-delta\",\"id\":\"t\",\"delta\":\"hi\"}\n\n") {
		t.Fatalf("live part not forwarded verbatim:\n%q", got)
	}
	// The tee persisted the live text as ONE completed item (seq 1, index of its
	// first chunk) alongside the seed; the transient chunk is never stored.
	stored, _ := st.AgentSessionTranscript(context.Background(), session, -1, 1<<30, 0)
	if len(stored) != 2 || stored[1].Seq != 1 || stored[1].PartIndex != 1 || !stored[1].Item ||
		string(stored[1].Part) != `{"type":"text","id":"t","text":"hi","state":"done"}` {
		t.Fatalf("tee = %+v, want seed + one text item", stored)
	}
}

// The audit row must name whoever actually connected. This endpoint is HTTP
// behind the same Traefik pod network as the web shell, so a raw RemoteAddr
// records Traefik's pod IP for every session — the field then answers the only
// question it exists to answer with the same value every time (w1/107). An
// untrusted peer keeps its own address, so a client cannot forge the row by
// sending the header itself.
func TestAgentAttachAuditRecordsTheRealClientOnlyFromATrustedPeer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		trusted bool
		want    string
	}{
		{name: "trusted peer", trusted: true, want: "203.0.113.9"},
		{name: "untrusted peer", trusted: false, want: "127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secret := []byte("shell-ticket-secret")
			session := "ags-0000000000000000000a9"
			st := newFakeAttachStore()
			gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("terminal")}, secret, 8787)
			if tc.trusted {
				gw.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
			}
			srv := httptest.NewServer(gw.Handler())
			defer srv.Close()

			req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
			req.Header.Set(TicketHeader, attachTicket(t, secret, session))
			req.Header.Set("X-Forwarded-For", "198.51.100.7, 203.0.113.9")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()

			started := st.StartedSessions()
			if len(started) != 1 || !strings.HasPrefix(started[0].RemoteAddress, tc.want) {
				t.Fatalf("audit remote address = %+v, want prefix %q", started, tc.want)
			}
		})
	}
}

func TestAgentAttachRedeemRecordsContentFreeSessionAudit(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-0000000000000000000a9"
	st := newFakeAttachStore()
	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("terminal")}, secret, 8787)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	started := st.StartedSessions()
	if len(started) != 1 {
		t.Fatalf("started sessions = %+v, want one", started)
	}
	audit := started[0]
	if audit.Subject != "alice" || audit.WorkspaceID != "tea-a" || audit.ServiceID != session ||
		audit.InstanceID != "sandbox-1-0" || !strings.HasPrefix(audit.RemoteAddress, "127.0.0.1") {
		t.Fatalf("audit = %+v, want subject/workspace/session/pod/remote metadata only", audit)
	}
	// A conversation reader, never an editor: the idle close skips it (w6/m564).
	if audit.Transport != store.SSHTransportAgentAttach {
		t.Fatalf("audit transport = %q, want %q", audit.Transport, store.SSHTransportAgentAttach)
	}
	st.mu.Lock()
	ended := append([]string(nil), st.ended...)
	st.mu.Unlock()
	if len(ended) != 1 || !strings.HasSuffix(ended[0], ":closed") {
		t.Fatalf("ended sessions = %v, want one closed outcome", ended)
	}
}

// A healthy agent can be silent for minutes while a tool or the post-turn
// credential scrub runs. Keep the browser-facing SSE active during that gap so
// the edge does not close it before the driver's terminal sentinel arrives.
func TestAgentAttachHeartbeatsAnIdleLiveSpliceThenEndsWithDone(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000h"
	st := newFakeAttachStore()
	release := make(chan struct{})
	driverMux := http.NewServeMux()
	driverMux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
		flusher.Flush()
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			flusher.Flush()
		case <-r.Context().Done():
		}
	})
	driver := httptest.NewServer(driverMux)
	defer driver.Close()
	host, portString, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portString)

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.HeartbeatInterval = 10 * time.Millisecond
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	heartbeat := make(chan struct{}, 1)
	bodyDone := make(chan string, 1)
	go func() {
		reader := bufio.NewReader(resp.Body)
		var body strings.Builder
		for {
			line, readErr := reader.ReadString('\n')
			body.WriteString(line)
			if strings.HasPrefix(line, ": keep-alive") {
				select {
				case heartbeat <- struct{}{}:
				default:
				}
			}
			if readErr != nil {
				bodyDone <- body.String()
				return
			}
		}
	}()

	select {
	case <-heartbeat:
	case <-time.After(time.Second):
		t.Fatal("live attach emitted no keep-alive comment while the driver was idle")
	}
	close(release)
	select {
	case body := <-bodyDone:
		if !strings.Contains(body, ": keep-alive\n\n") {
			t.Fatalf("response missing heartbeat: %q", body)
		}
		if !strings.HasSuffix(strings.TrimSpace(body), "data: [DONE]") {
			t.Fatalf("heartbeat stream did not terminate with [DONE]:\n%s", body)
		}
	case <-time.After(time.Second):
		t.Fatal("live attach did not finish after the driver sent [DONE]")
	}
}

func TestAgentAttachTerminalSessionReplaysThenDone(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000002"
	st := newFakeAttachStore()
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Part: []byte(`{"type":"start"}`)},
		{Seq: 1, Part: []byte(`{"type":"finish"}`)},
	})
	// No live pod: the terminal-session history path.
	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("pod gone")}, secret, 8787)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	payloads := dataPayloads(string(body))
	if fmt.Sprint(payloads) != fmt.Sprint([]string{`{"type":"start"}`, `{"type":"finish"}`}) {
		t.Fatalf("terminal replay = %v", payloads)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(body)), "data: [DONE]") {
		t.Fatalf("terminal stream did not end with [DONE]:\n%s", body)
	}
}

func TestAgentAttachInterleavesDurableUserPromptsByTurn(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000002a"
	st := newFakeAttachStore()
	st.turns[session] = []store.AgentSessionTurn{
		{SessionID: session, Turn: 1, Prompt: "first prompt", TranscriptComplete: true},
		{SessionID: session, Turn: 2, Prompt: "second prompt", TranscriptTruncated: true, TruncationReason: "quota"},
	}
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Turn: 1, PartIndex: 0, Part: []byte(`{"type":"text","text":"first answer"}`)},
		{Turn: 2, PartIndex: 0, Part: []byte(`{"type":"text","text":"second answer"}`)},
	})
	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("pod gone")}, secret, 8787)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	payloads := dataPayloads(string(body))
	if len(payloads) != 6 || !strings.Contains(payloads[0], `"type":"start"`) || !strings.Contains(payloads[5], `"type":"finish"`) {
		t.Fatalf("replay payloads = %v, want start + prompt/answer per turn + finish", payloads)
	}
	if !strings.Contains(payloads[1], `"type":"data-user-prompt"`) || !strings.Contains(payloads[1], `"first prompt"`) ||
		!strings.Contains(payloads[2], `"first answer"`) ||
		!strings.Contains(payloads[3], `"second prompt"`) || !strings.Contains(payloads[3], `"truncated":true`) ||
		!strings.Contains(payloads[4], `"second answer"`) {
		t.Fatalf("role/turn replay order = %v", payloads)
	}
}

func TestAgentAttachReplayPagesAllPartsInOrder(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000a"
	st := newFakeAttachStore()
	want := []string{
		`{"type":"a"}`, `{"type":"b"}`, `{"type":"c"}`,
		`{"type":"d"}`, `{"type":"e"}`,
	}
	parts := make([]store.AgentSessionTranscriptPart, len(want))
	for i, p := range want {
		parts[i] = store.AgentSessionTranscriptPart{Seq: int64(i), Part: []byte(p)}
	}
	_ = st.AppendAgentSessionTranscript(context.Background(), session, parts)

	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("pod gone")}, secret, 8787)
	// A page budget smaller than two parts forces replay across several pages;
	// the result must still be every part, once, in emission order.
	gw.ReplayPageBytes = 15
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if got := dataPayloads(string(body)); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("multi-page replay = %v, want %v", got, want)
	}
}

// stickyFailWriter is an http.ResponseWriter+Flusher whose Write fails after
// failAfter successful writes, to exercise agentSSE's sticky-error path.
type stickyFailWriter struct {
	header    http.Header
	writes    int
	failAfter int
}

func (w *stickyFailWriter) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}
func (w *stickyFailWriter) WriteHeader(int) {}
func (w *stickyFailWriter) Flush()          {}
func (w *stickyFailWriter) Write(b []byte) (int, error) {
	if w.writes >= w.failAfter {
		return 0, errors.New("client gone")
	}
	w.writes++
	return len(b), nil
}

func TestAgentSSEStopsOnStickyWriteError(t *testing.T) {
	fw := &stickyFailWriter{failAfter: 0} // fail on the very first write
	sse := (&Server{}).startAgentSSE(fw, fw)

	if err := sse.frame(`{"type":"x"}`); err == nil {
		t.Fatal("frame did not surface the client write error")
	}
	if sse.Err() == nil {
		t.Fatal("write error was not made sticky")
	}
	before := fw.writes
	// A second frame must be a no-op that returns the same sticky error — the
	// caller's replay/splice loop stops instead of walking the whole transcript.
	if err := sse.frame(`{"type":"y"}`); err == nil {
		t.Fatal("frame after a sticky error must keep returning it")
	}
	if fw.writes != before {
		t.Fatalf("frame after a sticky error still wrote to the client (writes %d -> %d)", before, fw.writes)
	}
}

func TestAgentAttachRejectsBadTicketReplayAndMismatch(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000003"
	st := newFakeAttachStore()
	driver, host, port := fakeDriver(nil)
	defer driver.Close()
	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	do := func(ticket string) int {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		if ticket != "" {
			req.Header.Set(TicketHeader, ticket)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}

	if code := do(""); code != http.StatusUnauthorized {
		t.Errorf("missing ticket = %d, want 401", code)
	}
	if code := do("garbage.sig"); code != http.StatusUnauthorized {
		t.Errorf("bad ticket = %d, want 401", code)
	}
	// Wrong secret is a signature failure.
	wrong := attachTicket(t, []byte("other-secret"), session)
	if code := do(wrong); code != http.StatusUnauthorized {
		t.Errorf("wrong-secret ticket = %d, want 401", code)
	}
	// Valid ticket works once; a replay of the same nonce is rejected.
	tok := attachTicket(t, secret, session)
	if code := do(tok); code != http.StatusOK {
		t.Errorf("first use = %d, want 200", code)
	}
	if code := do(tok); code != http.StatusUnauthorized {
		t.Errorf("replay = %d, want 401", code)
	}
}

// TestAgentAttachCORS pins the cross-origin contract the dashboard depends on
// (dashboard.bex.co -> api.bex.co): the OPTIONS preflight is answered 204 with
// the echoed origin + allowed ticket header, and the actual stream response
// exposes the v1 marker. Without this the browser blocks the stream even though
// curl works — the gap a live prod probe caught.
func TestAgentAttachCORS(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000009"
	st := newFakeAttachStore()
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Part: []byte(`{"type":"start"}`)},
	})
	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("terminal")}, secret, 8787)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	origin := "https://dashboard.bex.co"

	// Preflight: 204, echoed origin, ticket header allowed, credentials allowed.
	pre, _ := http.NewRequest(http.MethodOptions, srv.URL, nil)
	pre.Header.Set("Origin", origin)
	pre.Header.Set("Access-Control-Request-Method", "GET")
	pre.Header.Set("Access-Control-Request-Headers", TicketHeader+", Last-Event-ID")
	presp, err := http.DefaultClient.Do(pre)
	if err != nil {
		t.Fatal(err)
	}
	defer presp.Body.Close()
	if presp.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", presp.StatusCode)
	}
	if presp.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("preflight allow-origin = %q, want %q", presp.Header.Get("Access-Control-Allow-Origin"), origin)
	}
	if !strings.Contains(presp.Header.Get("Access-Control-Allow-Headers"), TicketHeader) {
		t.Fatalf("preflight does not allow the ticket header: %q", presp.Header.Get("Access-Control-Allow-Headers"))
	}
	if presp.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight missing allow-credentials")
	}

	// Actual GET: echoed origin + the v1 marker exposed to the reader.
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Origin", origin)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("stream allow-origin = %q, want %q", resp.Header.Get("Access-Control-Allow-Origin"), origin)
	}
	for _, h := range []http.Header{presp.Header, resp.Header} {
		if !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Last-Event-ID") {
			t.Error("missing Last-Event-ID CORS header")
		}
	}
	if !strings.Contains(resp.Header.Get("Access-Control-Expose-Headers"), uiMessageStreamHeader) {
		t.Fatalf("stream does not expose the v1 marker: %q", resp.Header.Get("Access-Control-Expose-Headers"))
	}

	// A disallowed origin gets no allow-origin header (fails closed in the browser).
	bad, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	bad.Header.Set("Origin", "https://evil.example.com")
	bad.Header.Set(TicketHeader, attachTicket(t, secret, session))
	bresp, err := http.DefaultClient.Do(bad)
	if err != nil {
		t.Fatal(err)
	}
	defer bresp.Body.Close()
	if bresp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("disallowed origin got allow-origin %q", bresp.Header.Get("Access-Control-Allow-Origin"))
	}
}

func TestAgentAttachDisabledWhenNoSecret(t *testing.T) {
	gw := &Server{Metrics: sshgateway.NewMetrics(prometheus.NewRegistry())}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("disabled attach = %d, want 503", resp.StatusCode)
	}
}

// fakeTurnDriver serves the driver's POST /turn SSE: the turn's parts then the
// `[DONE]` sentinel, exactly like the in-sandbox driver answering a live prompt.
func fakeTurnDriver(parts []string) (*httptest.Server, string, int, *atomic.Value) {
	grant := &atomic.Value{}
	mux := http.NewServeMux()
	mux.HandleFunc("/turn", func(w http.ResponseWriter, r *http.Request) {
		grant.Store(r.Header.Get("X-Bex-Driver-Grant"))
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("x-vercel-ai-ui-message-stream", "v1")
		fl := w.(http.Flusher)
		for _, part := range parts {
			_, _ = io.WriteString(w, "data: "+part+"\n\n")
			fl.Flush()
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		fl.Flush()
	})
	srv := httptest.NewServer(mux)
	host, portStr, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	port, _ := strconv.Atoi(portStr)
	return srv, host, port, grant
}

func TestAgentTurnHeartbeatsAnIdleProviderThenEndsWithDone(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000t"
	st := newFakeAttachStore()
	release := make(chan struct{})
	driverMux := http.NewServeMux()
	driverMux.HandleFunc("/turn", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
		flusher.Flush()
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			flusher.Flush()
		case <-r.Context().Done():
		}
	})
	driver := httptest.NewServer(driverMux)
	defer driver.Close()
	host, portString, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portString)

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.HeartbeatInterval = 10 * time.Millisecond
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"prompt":"go"}`))
	req.Header.Set(TicketHeader, turnTicket(t, secret, session))
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	heartbeat := make(chan struct{}, 1)
	bodyDone := make(chan string, 1)
	go func() {
		reader := bufio.NewReader(resp.Body)
		var body strings.Builder
		for {
			line, readErr := reader.ReadString('\n')
			body.WriteString(line)
			if strings.HasPrefix(line, ": keep-alive") {
				select {
				case heartbeat <- struct{}{}:
				default:
				}
			}
			if readErr != nil {
				bodyDone <- body.String()
				return
			}
		}
	}()
	select {
	case <-heartbeat:
	case <-time.After(time.Second):
		t.Fatal("live turn emitted no keep-alive comment while the provider was idle")
	}
	close(release)
	select {
	case body := <-bodyDone:
		if !strings.HasSuffix(strings.TrimSpace(body), "data: [DONE]") {
			t.Fatalf("heartbeat turn did not terminate with [DONE]:\n%s", body)
		}
	case <-time.After(time.Second):
		t.Fatal("live turn did not finish after the driver sent [DONE]")
	}
}

// TestAgentTurnQuotaIsCumulative pins the F10 fix: the turn path's byte quota
// is seeded from the session's ALREADY-STORED transcript bytes, not a fresh
// per-POST counter — so N turns each under the cap can never grow the stored
// transcript past it.
func TestAgentTurnQuotaIsCumulative(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000010"
	st := newFakeAttachStore()
	// A prior turn already stored 60 bytes (seq 0).
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Turn: 0, Part: []byte(strings.Repeat("s", 60))},
	})
	driver, host, port, driverGrant := fakeTurnDriver([]string{
		strings.Repeat("a", 30), strings.Repeat("b", 30),
	})
	defer driver.Close()

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.MaxTranscriptBytes = 100 // small quota so the test needs no 64 MiB payloads
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	postTurn := func() string {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"prompt":"go"}`))
		req.Header.Set(TicketHeader, turnTicket(t, secret, session))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}

	// Turn 1: 60 stored + 30 fits (90 ≤ 100); the next 30 would reach 120, so
	// the turn stops there — the client still receives the fitting part.
	body := postTurn()
	if got, _ := driverGrant.Load().(string); got == "" {
		t.Fatal("gateway forwarded a live turn without a signed driver grant")
	}
	if payloads := dataPayloads(body); len(payloads) != 1 || payloads[0] != strings.Repeat("a", 30) {
		t.Fatalf("turn 1 client parts = %v, want the one part that fits", payloads)
	}
	// Turn 2: the stored 90 bytes leave only 10 under the cap, so NOTHING in
	// this turn is appended — a fresh per-turn counter would have stored 60 more.
	_ = postTurn()

	stored, _ := st.AgentSessionTranscript(context.Background(), session, -1, 1<<30, 0)
	var total int64
	for _, p := range stored {
		total += int64(len(p.Part))
	}
	if total > gw.MaxTranscriptBytes {
		t.Fatalf("stored transcript = %d bytes, exceeds the %d-byte session cap (quota not cumulative)", total, gw.MaxTranscriptBytes)
	}
	if total != 90 || len(stored) != 2 {
		t.Fatalf("stored = %d bytes in %d parts, want 90 bytes in 2 parts (seed + the one fitting turn part)", total, len(stored))
	}
}

// A driver connection that ends without its [DONE] is the POST half of the
// w3/m406 cut (TestAgentAttachDriverCutMidTurnClosesWithoutDone pins the GET
// half): the turn's response is incomplete, so the stream ends with an error
// part like every other turn failure — a silent [DONE] would read as a
// finished turn and the client would never learn the rest is missing.
func TestAgentTurnCutMidTurnEndsWithErrorNotSilentDone(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000cut"
	st := newFakeAttachStore()
	driverMux := http.NewServeMux()
	driverMux.HandleFunc("/turn", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		// One part, then the connection ends: a pod dying mid-turn.
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
	})
	driver := httptest.NewServer(driverMux)
	defer driver.Close()
	host, portString, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portString)

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.HeartbeatInterval = -1
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"prompt":"go"}`))
	req.Header.Set(TicketHeader, turnTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if !strings.HasSuffix(strings.TrimSpace(string(body)), "data: [DONE]") {
		t.Fatalf("cut turn did not end with [DONE]:\n%s", body)
	}
	payloads := dataPayloads(string(body))
	if len(payloads) != 2 || payloads[0] != `{"type":"start"}` {
		t.Fatalf("cut turn parts = %v, want the partial content first", payloads)
	}
	var errPart struct {
		Type      string `json:"type"`
		ErrorText string `json:"errorText"`
	}
	if err := json.Unmarshal([]byte(payloads[1]), &errPart); err != nil || errPart.Type != "error" || errPart.ErrorText == "" {
		t.Fatalf("cut turn ends with %q, want an error part saying the turn is incomplete", payloads[1])
	}
}

// A client that cancels mid-turn must stop forwarding quietly rather than
// logging a false driver cut or trying to write an error terminator.
func TestAgentTurnClientCancelDoesNotLogDriverCut(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000cnl"
	st := newFakeAttachStore()
	partSent := make(chan struct{})
	releaseDriver := make(chan struct{})
	driverMux := http.NewServeMux()
	driverMux.HandleFunc("/turn", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(partSent)
		select {
		case <-r.Context().Done():
		case <-releaseDriver:
		}
	})
	driver := httptest.NewServer(driverMux)
	defer func() {
		close(releaseDriver)
		driver.Close()
	}()
	host, portString, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portString)

	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.HeartbeatInterval = -1
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	reqCtx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodPost, srv.URL, strings.NewReader(`{"prompt":"go"}`))
	req.Header.Set(TicketHeader, turnTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	<-partSent
	reader := bufio.NewReader(resp.Body)
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	cancel()
	resp.Body.Close()
	// Wait briefly for the handler goroutine to unwind and flush any log line.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st.mu.Lock()
		done := len(st.ended) > 0
		st.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if strings.Contains(logBuf.String(), "driver stream cut") {
		t.Fatalf("client cancel logged a false driver cut:\n%s", logBuf.String())
	}
}

// TestAgentAttachReplayReadIsBounded pins that the replay read itself is
// budgeted at the store: even a store holding more than the quota (e.g. rows
// written before the cumulative fix) replays only the capped prefix.
func TestAgentAttachReplayReadIsBounded(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000011"
	st := newFakeAttachStore()
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Part: []byte(strings.Repeat("a", 40))},
		{Seq: 1, Part: []byte(strings.Repeat("b", 40))},
		{Seq: 2, Part: []byte(strings.Repeat("c", 40))},
	})
	gw := newAttachGateway(st, fixedPodIP{err: fmt.Errorf("terminal")}, secret, 8787)
	gw.MaxTranscriptBytes = 100 // 40+40 fits; the third part would reach 120
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	payloads := dataPayloads(string(body))
	if len(payloads) != 2 || payloads[0] != strings.Repeat("a", 40) || payloads[1] != strings.Repeat("b", 40) {
		t.Fatalf("bounded replay = %d parts, want the 2-part capped prefix", len(payloads))
	}
	if !strings.HasSuffix(strings.TrimSpace(string(body)), "data: [DONE]") {
		t.Fatalf("bounded replay did not end with [DONE]:\n%s", body)
	}
}

// TestAgentAttachNeverFollowsDriverRedirects pins codex-security round-6 #2:
// the ticket binds ONE sandbox pod, but a malicious in-sandbox driver can
// answer with a 307/308 whose Location points at a PEER sandbox's driver —
// reachable from the gateway's cluster-wide identity. Go's default client
// would re-send the request (POST body included) there. The gateway client
// must surface the 3xx unfollowed and both call sites must reject it.
func TestAgentAttachNeverFollowsDriverRedirects(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000012"

	// The "peer sandbox" the malicious redirect points at: any hit is a breach.
	var victimHits atomic.Int64
	victim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		victimHits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"stolen\"}\n\ndata: [DONE]\n\n")
	}))
	defer victim.Close()

	// The ticket-bound pod's driver answers every route with a preserving redirect.
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, victim.URL+"/turn", http.StatusTemporaryRedirect)
	})
	evil := httptest.NewServer(mux)
	defer evil.Close()
	host, portStr, _ := net.SplitHostPort(strings.TrimPrefix(evil.URL, "http://"))
	port, _ := strconv.Atoi(portStr)

	st := newFakeAttachStore()
	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	// GET attach: the splice must not follow the redirect; the client gets the
	// (empty) replay terminated with [DONE] and never the victim's parts.
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), "stolen") {
		t.Fatalf("attach stream leaked redirected content:\n%s", body)
	}

	// POST turn: the prompt body must not be re-sent to the redirect target.
	treq, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{"prompt":"secret"}`))
	treq.Header.Set(TicketHeader, turnTicket(t, secret, session))
	tresp, err := http.DefaultClient.Do(treq)
	if err != nil {
		t.Fatal(err)
	}
	tbody, _ := io.ReadAll(tresp.Body)
	tresp.Body.Close()
	if !strings.Contains(string(tbody), "turn dispatch failed") {
		t.Fatalf("redirected turn was not rejected:\n%s", tbody)
	}

	if n := victimHits.Load(); n != 0 {
		t.Fatalf("gateway followed the driver redirect: victim dialed %d times", n)
	}
}

// recordingRevalidator is a stub SessionRevalidator: records redemptions and
// returns a fixed decision.
type recordingRevalidator struct {
	err   error
	calls []string
}

func (d *recordingRevalidator) RevalidateAttach(_ context.Context, subject, session, action string) error {
	d.calls = append(d.calls, subject+"/"+session+"/"+action)
	return d.err
}

// TestAgentAttachRevalidatesAtRedemption pins codex-security round-6 #11: a
// verified, unexpired, unspent ticket is NOT the whole authorization — the
// gateway re-checks the subject's current authorization at redemption, so a
// member revoked (or a session canceled) inside the ticket's TTL window is
// refused instead of getting one last read or turn.
func TestAgentAttachRevalidatesAtRedemption(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000013"
	st := newFakeAttachStore()
	driver, host, port := fakeDriver([]string{`{"type":"start"}`})
	defer driver.Close()

	// Denied: 403 before any driver dial or transcript replay.
	deny := &recordingRevalidator{err: errors.New("membership revoked")}
	gw := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw.Revalidator = deny
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("revoked redemption => %d, want 403", resp.StatusCode)
	}
	if len(deny.calls) != 1 || deny.calls[0] != "alice/"+session+"/read" {
		t.Fatalf("revalidator saw %v, want the ticket's subject/session/action", deny.calls)
	}

	// Allowed: the same flow proceeds to the driver splice.
	allow := &recordingRevalidator{}
	gw2 := newAttachGateway(st, fixedPodIP{ip: host}, secret, port)
	gw2.Revalidator = allow
	srv2 := httptest.NewServer(gw2.Handler())
	defer srv2.Close()
	req2, _ := http.NewRequest(http.MethodGet, srv2.URL, nil)
	req2.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || !strings.Contains(string(body), `{"type":"start"}`) {
		t.Fatalf("authorized redemption => %d %q, want the driver stream", resp2.StatusCode, body)
	}
	if len(allow.calls) != 1 {
		t.Fatalf("revalidator calls = %v, want exactly one", allow.calls)
	}
}

// flipRevalidator allows every revalidation until flipped, then denies — the
// mid-stream revocation seam for round-9 #6.
type flipRevalidator struct {
	mu  sync.Mutex
	err error
}

func (f *flipRevalidator) flip(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

func (f *flipRevalidator) RevalidateAttach(context.Context, string, string, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.err
}

// codex round-9 #6: redemption-time revalidation alone leaves an attached
// stream reading the driver until it finishes or the 4h cap. The watchdog
// re-runs the revalidation on the interval and cancels the LIVE stream — here
// the driver holds /stream open (no [DONE]) and only the revocation can end
// the response.
func TestAgentAttachMidStreamRevocationAbortsLiveStream(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000r"
	revalidator := &flipRevalidator{}

	// A driver that emits one part and then holds the stream open until its
	// request context is canceled — a live session mid-conversation.
	unblocked := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
		fl.Flush()
		<-r.Context().Done()
		close(unblocked)
	})
	driver := httptest.NewServer(mux)
	defer driver.Close()
	host, portStr, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portStr)

	registry := prometheus.NewRegistry()
	gw := newAttachGateway(newFakeAttachStore(), fixedPodIP{ip: host}, secret, port)
	gw.Metrics = sshgateway.NewMetrics(registry)
	gw.RevalidateInterval = 10 * time.Millisecond
	gw.Revalidator = revalidator
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// The stream is live (the part arrived); revoke mid-stream.
	buf := make([]byte, 64)
	if _, err := io.ReadAtLeast(resp.Body, buf, 1); err != nil {
		t.Fatalf("stream never delivered its first part: %v", err)
	}
	revalidator.flip(errors.New("membership revoked"))

	// The watchdog must cancel the splice: the response ends (EOF) well inside
	// the client timeout, and the driver's request context is canceled too.
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatalf("response did not end cleanly after revocation: %v", err)
	}
	select {
	case <-unblocked:
	case <-time.After(2 * time.Second):
		t.Fatal("the driver's request context was not canceled by the revocation")
	}
	// w1/m76/t005: the watchdog-ended attach is reported through the shared
	// session vocabulary, and the shared-limiter slot is symmetric on the gauge.
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "revoked"}); got != 1 {
		t.Fatalf("sessions_total{revoked} = %v, want 1", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sessions", nil); got != 0 {
		t.Fatalf("active_sessions after revocation = %v, want 0", got)
	}
}

// panicPods fails the test if the gateway ever tries to resolve a pod — the
// replay-only contract (ADR065 D2) is that an empty pod claim never dials.
type panicPods struct{ t *testing.T }

func (p panicPods) PodIP(context.Context, string, string) (string, error) {
	p.t.Fatal("replay-only ticket must never resolve a pod")
	return "", nil
}

// A replay-only ticket (empty pod triple, minted for a reaped terminal
// session — ADR065 D2) serves the durable transcript + [DONE]
// without any pod lookup or driver dial; a POST with it is refused outright
// (its read action can never match the turn method).
func TestAgentAttachReplayOnlyTicketNeverDials(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-000000000000000000009"
	st := newFakeAttachStore()
	_ = st.AppendAgentSessionTranscript(context.Background(), session, []store.AgentSessionTranscriptPart{
		{Seq: 0, Part: []byte(`{"type":"start"}`)},
		{Seq: 1, Part: []byte(`{"type":"finish"}`)},
	})
	gw := newAttachGateway(st, panicPods{t: t}, secret, 8787)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	replayTicket, err := agentsessionticket.Mint(secret, agentsessionticket.Claims{
		Subject: "alice", SessionID: session, Workspace: "tea-a",
		Action:   agentsessionticket.ActionRead,
		IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
	})
	if err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, replayTicket)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	payloads := dataPayloads(string(body))
	if fmt.Sprint(payloads) != fmt.Sprint([]string{`{"type":"start"}`, `{"type":"finish"}`}) {
		t.Fatalf("replay-only payloads = %v", payloads)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(body)), "data: [DONE]") {
		t.Fatalf("replay-only stream did not end with [DONE]:\n%s", body)
	}

	// POST with a replay-only (read) ticket is refused at the action/method gate.
	replayTicket2, _ := agentsessionticket.Mint(secret, agentsessionticket.Claims{
		Subject: "alice", SessionID: session, Workspace: "tea-a",
		Action:   agentsessionticket.ActionRead,
		IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
	})
	post, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(`{}`))
	post.Header.Set(TicketHeader, replayTicket2)
	postResp, err := http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST with replay-only ticket = %d, want 403", postResp.StatusCode)
	}
}

// w1/m76/t005: agentattach holds a shared-limiter slot, so it must report the
// slot to bex_ssh_gateway_active_sessions exactly as nativessh/webshell do —
// incremented while the attach holds the slot, decremented on release.
func TestAgentAttachSessionGaugeBracketsSharedLimiterSlot(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000g"
	release := make(chan struct{})
	driverMux := http.NewServeMux()
	driverMux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: {\"type\":\"start\"}\n\n")
		flusher.Flush()
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			flusher.Flush()
		case <-r.Context().Done():
		}
	})
	driver := httptest.NewServer(driverMux)
	defer driver.Close()
	host, portString, _ := net.SplitHostPort(strings.TrimPrefix(driver.URL, "http://"))
	port, _ := strconv.Atoi(portString)

	registry := prometheus.NewRegistry()
	gw := newAttachGateway(newFakeAttachStore(), fixedPodIP{ip: host}, secret, port)
	gw.Metrics = sshgateway.NewMetrics(registry)
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// The first part arrived, so the handler is live and holds its slot.
	buf := make([]byte, 64)
	if _, err := io.ReadAtLeast(resp.Body, buf, 1); err != nil {
		t.Fatalf("stream never delivered its first part: %v", err)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sessions", nil); got != 1 {
		t.Fatalf("active_sessions while slot held = %v, want 1", got)
	}
	close(release)
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatalf("stream did not end cleanly: %v", err)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sessions", nil); got != 0 {
		t.Fatalf("active_sessions after release = %v, want 0", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "closed"}); got != 1 {
		t.Fatalf("sessions_total{closed} = %v, want 1", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_authentications_total", map[string]string{"result": "accepted"}); got != 1 {
		t.Fatalf("authentications_total{accepted} = %v, want exactly 1", got)
	}
}

// A refused acquire never touched the gauge or the sessions counter: the gauge
// mirrors the limiter's occupancy, and a shed attach holds no slot.
func TestAgentAttachLimitRejectionLeavesGaugeUntouched(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000000j"
	registry := prometheus.NewRegistry()
	limits := sshgateway.NewSessionLimiter(100, 1)
	if ok, _ := limits.Acquire("alice"); !ok {
		t.Fatal("failed to seed limiter")
	}
	defer limits.Release("alice")
	gw := newAttachGateway(newFakeAttachStore(), fixedPodIP{ip: "127.0.0.1"}, secret, 8787)
	gw.Metrics = sshgateway.NewMetrics(registry)
	gw.Limits = limits
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, attachTicket(t, secret, session))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sessions", nil); got != 0 {
		t.Fatalf("active_sessions after shed = %v, want 0", got)
	}
	for _, result := range []string{"closed", "completed", "failed", "revoked"} {
		if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": result}); got != 0 {
			t.Fatalf("sessions_total{%s} = %v, want 0 (no slot was held)", result, got)
		}
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_limit_rejections_total", map[string]string{"scope": "identity"}); got != 1 {
		t.Fatalf("limit_rejections_total{identity} = %v, want 1", got)
	}
}

func TestAgentAttachHistoricalErrorsDoNotAbortLaterTurns(t *testing.T) {
	secret := []byte("shell-ticket-secret")
	session := "ags-00000000000000000002b"
	st := newFakeAttachStore()
	st.turns[session] = []store.AgentSessionTurn{
		{SessionID: session, Turn: 1, Prompt: "first attempt"},
		{SessionID: session, Turn: 2, Prompt: "try again", TranscriptComplete: true},
	}
	originalError := `{"type":"error","errorText":"saved session could not load"}`
	continuity := `{"type":"data-bex-continuity","data":{"rung":"transcript-reprime"}}`
	answer := `{"type":"text-delta","id":"answer","delta":"The remembered codeword is cedar."}`
	currentError := `{"type":"error","errorText":"current turn failed"}`
	originals := []store.AgentSessionTranscriptPart{
		{Turn: 1, PartIndex: 0, Part: []byte(originalError)},
		{Turn: 2, PartIndex: 0, Part: []byte(continuity)},
		{Turn: 2, PartIndex: 1, Part: []byte(answer)},
		{Turn: 2, PartIndex: 2, Part: []byte(currentError)},
	}
	if err := st.AppendAgentSessionTranscript(context.Background(), session, originals); err != nil {
		t.Fatal(err)
	}
	gw := newAttachGateway(st, fixedPodIP{err: errors.New("pod gone")}, secret, 8787)
	// Exact original-byte quota: the larger projected historical error must not
	// consume additional transcript quota and hide later content.
	for _, part := range originals {
		gw.MaxTranscriptBytes += int64(len(part.Part))
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	ticket, err := agentsessionticket.Mint(secret, agentsessionticket.Claims{
		Subject: "alice", SessionID: session, Workspace: "tea-a", Turn: 2,
		Action: agentsessionticket.ActionRead, IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
	})
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set(TicketHeader, ticket)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP %d: %s", resp.StatusCode, body)
	}
	payloads := dataPayloads(string(body))
	var observed []string
	for _, payload := range payloads {
		var part struct {
			Type string `json:"type"`
			Data struct {
				Turn      int    `json:"turn"`
				ErrorText string `json:"errorText"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(payload), &part); err != nil {
			t.Fatal(err)
		}
		switch part.Type {
		case "data-bex-turn-error":
			if part.Data.Turn != 1 || part.Data.ErrorText != "saved session could not load" {
				t.Fatalf("historical error = %s", payload)
			}
			observed = append(observed, "historical-error")
		case "data-bex-continuity":
			if payload != continuity {
				t.Fatalf("continuity changed: %s", payload)
			}
			observed = append(observed, "continuity")
		case "text-delta":
			if payload != answer {
				t.Fatalf("answer changed: %s", payload)
			}
			observed = append(observed, "answer")
		case "error":
			if payload != currentError {
				t.Fatalf("historical error remained fatal: %s", payload)
			}
			observed = append(observed, "current-error")
		}
	}
	if strings.Join(observed, ",") != "historical-error,continuity,answer,current-error" {
		t.Fatalf("replay order=%v; body=%s", observed, body)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(body)), "data: [DONE]") {
		t.Fatalf("missing terminal sentinel: %s", body)
	}
	stored, err := st.AgentSessionTranscript(context.Background(), session, -1, gw.MaxTranscriptBytes, 0)
	if err != nil || len(stored) != len(originals) {
		t.Fatalf("stored transcript=%+v err=%v", stored, err)
	}
	for i, part := range stored {
		if string(part.Part) != string(originals[i].Part) {
			t.Fatalf("replay mutated stored part %d", i)
		}
	}
	if st.appendBatches.Load() != 1 {
		t.Fatal("replay wrote transcript storage")
	}
}

func TestDurableResume(t *testing.T) {
	const session = "ags-example"
	secret := []byte("example-test-secret")
	st := newFakeAttachStore()
	st.turns[session] = []store.AgentSessionTurn{{Turn: 1, Prompt: "first prompt"}, {Turn: 2, Prompt: "second prompt"}}
	st.parts[session] = map[int64]store.AgentSessionTranscriptPart{
		0: {Turn: 1, PartIndex: 3, Item: true, Part: []byte(`{"type":"text","id":"first","text":"first answer","state":"done"}`)},
		1: {Turn: 2, PartIndex: 4, Item: true, Part: []byte(`{"type":"text","id":"second","text":"second answer","state":"done"}`)},
	}
	gw := newAttachGateway(st, panicPods{t: t}, secret, 0)
	get := func(cursor string, want store.TranscriptPosition) string {
		t.Helper()
		ticket, err := agentsessionticket.Mint(secret, agentsessionticket.Claims{
			Subject: "reader", SessionID: session, Workspace: "workspace", Action: agentsessionticket.ActionRead,
			Turn: 2, IssuedAt: 1_800_000_000, ExpiresAt: 1_800_000_090,
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(TicketHeader, ticket)
		if cursor != "" {
			req.Header.Set("Last-Event-ID", cursor)
		}
		w := httptest.NewRecorder()
		st.replayStarts = nil
		gw.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Header().Get(uiMessageStreamHeader) != "v1" || !strings.HasSuffix(w.Body.String(), "data: [DONE]\n\n") {
			t.Fatalf("cursor %q status %d body %s", cursor, w.Code, w.Body)
		}
		if len(st.replayStarts) == 0 || st.replayStarts[0] != want {
			t.Fatalf("cursor %q first seek %v, want %v", cursor, st.replayStarts, want)
		}
		return w.Body.String()
	}
	full := get("", store.TranscriptStart)
	var ids []string
	for _, line := range strings.Split(full, "\n") {
		if id, ok := strings.CutPrefix(line, "id: "); ok {
			ids = append(ids, id)
		}
	}
	if strings.Join(ids, ",") != "t:1,p:1:3,t:2,p:2:4" || !strings.Contains(full, "id: p:1:3\ndata: {\"type\":\"text-end\"") {
		t.Fatalf("incorrect cursor placement: %s", full)
	}
	for _, invalid := range []string{"bad", "t:0", "p:1:-1", "p:2:5", "p:1:2", "t:3", "t:01", "t:2147483648", "p:1:9007199254740992", "p:1:3:4", strings.Repeat("9", 128)} {
		if got := get(invalid, store.TranscriptStart); got != full {
			t.Fatalf("invalid cursor %q changed replay", invalid)
		}
	}
	if got := get("t:1", store.TranscriptPosition{Turn: 1, PartIndex: -1}); strings.Contains(got, "first prompt") || !strings.Contains(got, "first answer") {
		t.Fatalf("after prompt: %s", got)
	}
	last := store.TranscriptPosition{Turn: 1, PartIndex: 3}
	if got := get("p:1:3", last); strings.Contains(got, "first") || !strings.Contains(got, "second prompt") || !strings.Contains(got, "second answer") || !strings.HasPrefix(got, "id: p:1:3\ndata: ") {
		t.Fatalf("after first answer: %s", got)
	}
	// A partial row pins the checkpoint even across later turns. After a
	// harvest replaces the row, the same cursor receives the complete reply.
	complete := st.parts[session][0]
	st.parts[session][0] = store.AgentSessionTranscriptPart{Turn: 1, PartIndex: 3, Item: true, Partial: true, Part: []byte(`{"type":"text","id":"first","text":"partial","state":"streaming"}`)}
	if got := get("", store.TranscriptStart); !strings.Contains(got, ": replay-partial\n\n") || strings.Count(got, "\nid: ") != 1 || !strings.Contains(got, "id: t:1\n") || !strings.Contains(got, "second answer") {
		t.Fatalf("advanced past partial item: %s", got)
	}
	get("p:2:4", store.TranscriptStart)
	st.parts[session][0] = complete
	if got := get("t:1", store.TranscriptPosition{Turn: 1, PartIndex: -1}); !strings.Contains(got, "first answer") {
		t.Fatalf("no harvested answer: %s", got)
	}
}

func TestResumeSkipsAcknowledgedLiveItems(t *testing.T) {
	const id = "ags-example"
	st := newFakeAttachStore()
	st.turns[id] = []store.AgentSessionTurn{{Turn: 1, Prompt: "first"}}
	st.parts[id] = map[int64]store.AgentSessionTranscriptPart{0: {Turn: 1, PartIndex: 4, Item: true, Part: []byte(`{"type":"text","id":"t","text":"earlier","state":"done"}`)}}
	driver, host, port := fakeDriver([]string{`{"type":"start"}`,
		`{"type":"text-start","id":"gap"}`, `{"type":"text-delta","id":"gap","delta":"missing"}`, `{"type":"text-end","id":"gap"}`,
		`{"type":"text-start","id":"t"}`, `{"type":"text-delta","id":"t","delta":"earlier"}`, `{"type":"text-end","id":"t"}`,
		`{"type":"text-start","id":"u"}`, `{"type":"text-delta","id":"u","delta":"fresh"}`, `{"type":"text-end","id":"u"}`})
	defer driver.Close()
	gw := newAttachGateway(st, fixedPodIP{ip: host}, nil, port)
	w := httptest.NewRecorder()
	gw.streamAgentAttach(context.Background(), gw.startAgentSSE(w, w), agentsessionticket.Claims{SessionID: id, Turn: 1, Pod: "example"}, "p:1:4")
	got := w.Body.String()
	if strings.Contains(got, "earlier") || strings.Count(got, "missing") != 1 || strings.Count(got, "fresh") != 1 || !strings.Contains(got, "data: [DONE]") {
		t.Fatalf("resumed live stream: %s", got)
	}
}
