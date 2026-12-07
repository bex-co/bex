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

// Package sandboxsse is the sandbox-exec transport of the isolated SSH
// gateway (w3/m33, docs/render-artifacts/ea-sandbox.md §exec). `render ea
// sandbox exec` POSTs to bex-api, which authorizes can_operate on the
// sandbox, mints a signed sandboxexec ticket binding the exact pod/namespace/
// command, and reverse-proxies to this endpoint. The gateway verifies the
// ticket, runs the command in the sandbox pod via one pods/exec stream, and
// emits the Render CLI's SSE event shape: `data: {"stdout"|"stderr":"…"}`
// output chunks then a terminal `data: {"exit_code":N}`. pods/exec stays
// confined to the gateway process; the ticket's HMAC is the trust (only
// bex-api holds the secret), and the signed argv means the gateway runs
// exactly what bex-api authorized. (The name avoids colliding with
// internal/sandboxexec, the ticket package.)
package sandboxsse

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// Server is the sandbox-exec SSE handler. Share Limits with the sandbox file
// server, and Nonces (and Metrics) with every gateway transport, so the
// stream bounds and exec-ticket single-use hold process-wide, not per feature.
type Server struct {
	// Secret must equal bex-api's BEX_SANDBOX_EXEC_SECRET so the gateway can
	// verify the exec tickets bex-api mints after authorizing can_operate on a
	// sandbox. Empty => the transport is disabled and every request is refused
	// with 503.
	Secret []byte

	Executor    sshgateway.Executor
	Metrics     *sshgateway.Metrics
	Limits      *sshgateway.SandboxStreamLimits
	Nonces      *sshgateway.NonceGuard
	Revalidator sshgateway.Revalidator

	SessionTimeout     time.Duration
	RevalidateInterval time.Duration
	// KeepAlive is the SSE comment interval while a command runs; zero uses
	// keepAliveInterval.
	KeepAlive time.Duration
}

// keepAliveInterval: a command that printed nothing for longer than the
// Render SDK's read timeout was cut off before bex sent one (w32/m284). A
// comment line is ignored by every SSE reader, including the pinned CLI's and
// bex-api's.
const keepAliveInterval = sandboxexec.KeepAliveInterval

func (s *Server) defaults() {
	if s.SessionTimeout <= 0 {
		s.SessionTimeout = 4 * time.Hour
	}
	if s.RevalidateInterval == 0 {
		s.RevalidateInterval = sshgateway.DefaultRevalidateInterval
	}
	if s.KeepAlive <= 0 {
		s.KeepAlive = keepAliveInterval
	}
	if s.Limits == nil {
		s.Limits = sshgateway.NewSandboxStreamLimits(0, 0, 0, 0, 0)
	}
	if s.Nonces == nil {
		s.Nonces = &sshgateway.NonceGuard{}
	}
}

// Enabled reports whether the sandbox-exec transport is configured.
func (s *Server) Enabled() bool { return len(s.Secret) > 0 }

// Handler returns the HTTP handler for the sandbox-exec SSE stream. Mount it
// on the gateway's internal listener (reachable only from bex-api).
func (s *Server) Handler() http.Handler {
	s.defaults()
	return http.HandlerFunc(s.serveSandboxExec)
}

func (s *Server) serveSandboxExec(w http.ResponseWriter, r *http.Request) {
	if !s.Enabled() {
		http.Error(w, "sandbox exec not configured", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	claims, err := sandboxexec.Verify(s.Secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
	if err != nil {
		s.Metrics.Authentication("rejected_key")
		http.Error(w, "invalid ticket", http.StatusUnauthorized)
		return
	}
	if !s.Nonces.Consume(r.Context(), claims.Nonce, claims.NonceExpiry(), time.Now()) {
		s.Metrics.Authentication("rejected_key")
		http.Error(w, "ticket already used", http.StatusUnauthorized)
		return
	}

	// The sandbox stream bound (w22/m623), not the SSH session limiter: bex-api
	// answers this 429 with its own 429 and Retry-After.
	end, admitted := s.Limits.Admit(s.Metrics, claims.Subject, sandboxexec.PlatformSubject(claims.Subject))
	if !admitted {
		http.Error(w, "sandbox stream limit reached", http.StatusTooManyRequests)
		return
	}
	result := "closed"
	defer func() { end(result) }()

	// Redemption-time reauthorization (round-13 #3): the ticket froze bex-api's
	// mint-time decision; re-run it here as the ticket's subject so a revocation
	// inside the ticket's TTL+skew window is effective at the gateway too (the
	// agentattach redemption pattern, round-6 #11). Refused before the SSE
	// headers so the CLI sees a clean HTTP status.
	if s.Revalidator != nil {
		if err := s.Revalidator.RevalidateExec(r.Context(), claims); err != nil {
			s.Metrics.Authentication("rejected_target")
			result = "failed"
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	s.Metrics.Authentication("accepted")

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	sse := &sseWriter{w: w, flusher: flusher}
	// Live-stream revalidation (round-13 #3): without this watchdog an admitted
	// exec ran to its disconnect or the 4h cap, so a membership/role revocation
	// only took effect at the NEXT admission — the exact gap web shell, native
	// SSH, and agent attach closed in round-9 #6. The watchdog re-runs the same
	// redemption check every interval and cancels the exec context on refusal;
	// a canceled execCtx under an unexpired timedCtx is unambiguously revoked.
	// The exec does not end with the request: when the client goes, the stream
	// may be read on to the command's end (detach, w1/223).
	timedCtx, cancelTimeout := context.WithTimeout(context.WithoutCancel(r.Context()), s.SessionTimeout)
	execCtx, cancelExec := sshgateway.WithRevalidation(timedCtx, s.RevalidateInterval, func(c context.Context) error {
		if s.Revalidator == nil {
			return nil
		}
		return s.Revalidator.RevalidateExec(c, claims)
	})
	cancel := func() { cancelExec(); cancelTimeout() }
	detached := false
	defer func() {
		if !detached {
			cancel()
		}
	}()

	target := apps.SSHInstanceTarget{
		PodName:   claims.PodName(),
		Namespace: claims.Namespace,
		Container: sandboxexec.SandboxContainer,
		ServiceID: claims.SandboxID,
		OwnerID:   claims.Workspace,
	}
	// No TTY: separate stdout/stderr so each maps to its own SSE output stream; no
	// stdin — `ea sandbox exec` runs one non-interactive command.
	stopKeepAlive := sse.keepAlive(r.Context(), s.KeepAlive)
	defer stopKeepAlive()
	stdout, stderr := sse.stream("stdout"), sse.stream("stderr")
	ran := make(chan execOutcome, 1)
	go func() {
		code, err := s.Executor.Execute(execCtx, target, claims.Command, false, nil, nil, stdout, stderr)
		ran <- execOutcome{code, err}
	}()
	var out execOutcome
	select {
	case out = <-ran:
	case <-r.Context().Done():
		// The client left while the command runs: its output is dropped from
		// here, and the stream is read on if the replica has room for it.
		stopKeepAlive()
		stdout.flush()
		stderr.flush()
		if detached = s.detach(claims, ran, execCtx, timedCtx, cancel); !detached {
			cancel()
			<-ran
		}
		return
	}
	stopKeepAlive()
	stdout.flush()
	stderr.flush()
	code, err := out.code, out.err
	switch {
	case err != nil && errors.Is(err, sshgateway.ErrTargetTerminated):
		log.Printf("sandbox exec target terminal (sandbox=%s)", claims.SandboxID)
		result = "failed"
		event := newErrorEvent(http.StatusNotFound, "sandbox is no longer running", sandboxexec.ErrorCodeTargetTerminated)
		var terminated *sshgateway.TargetTerminatedError
		if errors.As(err, &terminated) {
			event.TerminatedReason, event.TerminatedExitCode = terminated.Reason, terminated.ExitCode
		}
		sse.emit("error", event)
	case err != nil && errors.Is(err, sshgateway.ErrTargetNotReady):
		// A Pod on a NotReady or unreachable node still reads Running; its own
		// code keeps bex-api from reading a node stall as a broken sandbox.
		log.Printf("sandbox exec target not ready (sandbox=%s): %v", claims.SandboxID, err)
		result = "failed"
		sse.emit("error", newErrorEvent(http.StatusServiceUnavailable, "sandbox is not reachable right now: its pod is not ready", sandboxexec.ErrorCodeTargetUnavailable))
	case err != nil && execCtx.Err() != nil && timedCtx.Err() == nil:
		// The watchdog ended the stream (revocation), not the client or the cap.
		// Reported through the session vocabulary (result="revoked"), like the
		// other transports — this exchange's authentications_total increment was
		// already spent on "accepted" at admission (w1/m76/t005).
		log.Printf("sandbox exec revoked mid-stream (sandbox=%s subject=%s): %v", claims.SandboxID, claims.Subject, err)
		result = "revoked"
		sse.emit("error", newErrorEvent(http.StatusForbidden, "access was revoked during this exec", ""))
	case err != nil:
		log.Printf("sandbox exec stream failed (sandbox=%s): %v", claims.SandboxID, err)
		result = "failed"
		sse.emit("error", newErrorEvent(http.StatusServiceUnavailable, "exec failed to start in this sandbox", ""))
	default:
		result = "completed"
		sse.emit("exit", newExitEvent(sshgateway.ClampExit(code)))
	}
}

// execOutcome is what one Executor.Execute call returned.
type execOutcome struct {
	code int
	err  error
}

// detach reads an exec whose client left on to the command's end, dropping
// its output, and reports true; the exec is then its own and ends with the
// command, a revocation or the session cap (w1/223). Render keeps a command
// running after its client disconnects, and the exec wrapper copies its
// output to the sandbox's log (w1/m757), but a container runtime stops
// reading a command's output once nobody reads its exec stream, and keeps
// the pipes open: past what they hold, about 128 KiB on runc, the command
// blocks. The stream gives up its caller slot (the handler's end) for one in
// the detached pool. When that pool is full detach reports false, and the
// exec is the handler's to end, as before.
func (s *Server) detach(claims sandboxexec.Claims, ran <-chan execOutcome, execCtx, timedCtx context.Context, cancel func()) bool {
	end, ok := s.Limits.Detach(s.Metrics)
	if !ok {
		return false
	}
	go func() {
		defer cancel()
		out := <-ran
		result := "completed"
		switch {
		case out.err == nil:
		case timedCtx.Err() != nil:
			result = "timed_out"
		case execCtx.Err() != nil:
			log.Printf("sandbox exec revoked after its client left (sandbox=%s subject=%s): %v", claims.SandboxID, claims.Subject, out.err)
			result = "revoked"
		default:
			log.Printf("sandbox exec stream failed after its client left (sandbox=%s): %v", claims.SandboxID, out.err)
			result = "failed"
		}
		end(result)
	}()
	return true
}

// The Render CLI reads the SSE `event:` line to discriminate, then unmarshals
// the `data:` JSON (render-oss/cli pkg/sandbox/sse.go, identical from v2.21.0
// through the v2.27.0 pin): `event: output` carries {stream, data},
// `event: exit` carries {exit_code}, and `event: error` carries
// {status, message}, which the CLI reports as
// `sandbox exec stream error status N: message`. Before w7/m147 bex emitted
// {exitCode} and {error, code} instead, so a failing command decoded as exit 0
// and an error as `status 0: `. The pinned keys are now authoritative; the
// old keys ride along for ONE release so a bex-api reader
// (sandbox.bufferExecWithLimit) that rolls out apart from the gateway still
// decodes either shape — drop LegacyExitCode and Error once every deployed
// bex-api reads the pinned keys (they are additive, so the CLI ignores them).
type outputEvent struct {
	Stream string `json:"stream"` // "stdout" | "stderr"
	Data   string `json:"data"`
}
type exitEvent struct {
	ExitCode       int `json:"exit_code"`
	LegacyExitCode int `json:"exitCode"`
}
type errorEvent = sandboxexec.ErrorEvent

func newExitEvent(code int) exitEvent {
	return exitEvent{ExitCode: code, LegacyExitCode: code}
}

// newErrorEvent carries one message under both keys and an HTTP-ish status
// the CLI prints: 404 for a terminated target, 403 for revoked access, 503
// when the target is not ready or the exec could not start.
func newErrorEvent(status int, msg, code string) errorEvent {
	return sandboxexec.NewErrorEvent(status, msg, code)
}

// sseWriter serializes SSE writes to one HTTP response (output chunks and the
// terminal event can otherwise interleave mid-line).
type sseWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
	mu      sync.Mutex
}

// stream returns the writer for one output stream ("stdout" or "stderr").
func (s *sseWriter) stream(kind string) *sseStream { return &sseStream{sse: s, kind: kind} }

// emit writes one SSE event: an `event:` name line then a `data:` JSON line.
func (s *sseWriter) emit(event string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.w.Write([]byte("event: "))
	_, _ = s.w.Write([]byte(event))
	_, _ = s.w.Write([]byte("\ndata: "))
	_, _ = s.w.Write(data)
	_, _ = s.w.Write([]byte("\n\n"))
	s.flusher.Flush()
}

// keepAlive writes an SSE comment every interval until the request ends or
// the returned stop is called. stop is idempotent and waits for the writer, so
// no comment follows the terminal event.
func (s *sseWriter) keepAlive(ctx context.Context, interval time.Duration) (stop func()) {
	done, exited := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(exited)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.mu.Lock()
				_, _ = s.w.Write([]byte(": keep-alive\n\n"))
				s.flusher.Flush()
				s.mu.Unlock()
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(done) })
		<-exited
	}
}

// sseStream emits one stream's writes as output events. Each event's data is
// a JSON string, which cannot hold part of a UTF-8 character: json.Marshal
// replaces either half of one a write boundary split with U+FFFD, and a pipe
// splits them wherever its writes fall (w32/021; Render: "Write each chunk as
// received to preserve the original output"). So a write's trailing partial
// character waits in carry for the next write. The lock is there because an
// executor ended by its context may return while a copy still writes.
type sseStream struct {
	sse    *sseWriter
	kind   string
	mu     sync.Mutex
	carry  []byte
	closed bool
}

func (s *sseStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return len(p), nil
	}
	data := p
	if len(s.carry) > 0 {
		data = append(s.carry, p...)
	}
	whole := completeUTF8(data)
	if whole > 0 {
		s.sse.emit("output", outputEvent{Stream: s.kind, Data: string(data[:whole])})
	}
	s.carry = append(s.carry[:0], data[whole:]...)
	return len(p), nil
}

// flush emits what the stream held back once its output has ended, and drops
// any later write, which would follow the terminal event. A character still
// incomplete then was invalid in the output itself.
func (s *sseStream) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if len(s.carry) > 0 {
		s.sse.emit("output", outputEvent{Stream: s.kind, Data: string(s.carry)})
		s.carry = nil
	}
}

// completeUTF8 is the length of p up to its last whole character: a trailing
// sequence whose lead byte announces more bytes than follow it is held back.
// Invalid bytes count as whole, so at most 3 bytes are ever held.
func completeUTF8(p []byte) int {
	for i := 1; i < utf8.UTFMax && i <= len(p); i++ {
		if start := len(p) - i; utf8.RuneStart(p[start]) {
			if utf8.FullRune(p[start:]) {
				return len(p)
			}
			return start
		}
	}
	return len(p)
}
