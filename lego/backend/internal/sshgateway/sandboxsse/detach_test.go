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
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w1/223: when the client of a sandbox exec goes, the gateway reads the
// command's output on to its end, so a command that writes on reaches its
// end and its log, within a bound of detached streams per replica; a
// revocation and the session cap still end it.

// pipeLines is what a command's output pipes hold unread: about 128 KiB of
// 100-byte lines, where a command stalled on the mock cluster's runc pods once
// its kubectl exec was cut (w1/m757 t002).
const pipeLines = 1280

// pipedCommand is a sandbox command behind its exec stream, as a container
// runtime runs one. Each line goes into the command's stdout or stderr pipe,
// which holds pipeLines lines unread, and then to the sandbox's log, as the
// exec wrapper's tee writes the stream before the log copy. The runtime reads
// the pipes into the exec stream until the stream ends (its context), and
// then keeps them open, so a command that writes on past what they hold
// blocks there, and so does its log copy.
type pipedCommand struct {
	before, after int
	clientGone    <-chan struct{}
	pipe          chan pipedLine
	abandon       chan struct{}
	ended         chan struct{}
	logged        atomic.Int64
}

type pipedLine struct {
	stderr bool
	data   []byte
}

// newPipedCommand writes before lines, waits for clientGone, then writes
// after lines more, alternating stdout and stderr.
func newPipedCommand(t *testing.T, before, after int, clientGone <-chan struct{}) *pipedCommand {
	c := &pipedCommand{
		before: before, after: after, clientGone: clientGone,
		pipe: make(chan pipedLine, pipeLines), abandon: make(chan struct{}), ended: make(chan struct{}),
	}
	t.Cleanup(func() { close(c.abandon) })
	return c
}

func (c *pipedCommand) Execute(ctx context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, _ io.Reader, stdout, stderr io.Writer) (int, error) {
	go c.run()
	for {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case line, ok := <-c.pipe:
			if !ok {
				return 0, nil
			}
			w := stdout
			if line.stderr {
				w = stderr
			}
			_, _ = w.Write(line.data)
		}
	}
}

func (c *pipedCommand) run() {
	defer close(c.pipe)
	for i := range c.before + c.after {
		if i == c.before {
			select {
			case <-c.clientGone:
			case <-c.abandon:
				return
			}
		}
		select {
		case c.pipe <- pipedLine{stderr: i%2 == 1, data: fmt.Appendf(nil, "%099d\n", i)}:
		case <-c.abandon:
			return
		}
		c.logged.Add(1)
	}
	close(c.ended)
}

// leaveExec opens an exec with a fresh ticket, reads its stream up to its
// first output event when output is set, and then goes, as a CLI the user
// interrupted does.
func leaveExec(t *testing.T, url string, secret []byte, output bool) {
	t.Helper()
	leaveExecAs(t, url, secret, sandboxexec.Claims{
		Subject: "id-a", SandboxID: "os-1", Namespace: "tea-a-sandbox", Workspace: "tea-a",
		Command: []string{"/bin/sh", "-c", "make"},
	}, output)
}

func leaveExecAs(t *testing.T, url string, secret []byte, claims sandboxexec.Claims, output bool) {
	t.Helper()
	claims.ExpiresAt = time.Now().Add(time.Minute).Unix()
	tok, err := sandboxexec.Mint(secret, claims)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	req.Header.Set(sandboxexec.TicketHeader, tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exec = %d, want 200", resp.StatusCode)
	}
	for lines := bufio.NewScanner(resp.Body); output; {
		if !lines.Scan() {
			t.Fatalf("the stream ended before any output: %v", lines.Err())
		}
		output = lines.Text() != "event: output"
	}
}

// waitFor fails the test unless done holds within a few seconds.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func detachedEnded(t *testing.T, registry *prometheus.Registry, result string) float64 {
	t.Helper()
	return gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_detached_sandbox_streams_total", map[string]string{"result": result})
}

func TestACommandWritesOnToItsEndAfterItsClientLeft(t *testing.T) {
	// 100-byte lines: about 5 MB after the client left, 39 times what the
	// pipes hold.
	const before, after = 10, 50_000
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	gone := make(chan struct{})
	cmd := newPipedCommand(t, before, after, gone)
	gw := &Server{Secret: secret, Executor: cmd, Metrics: sshgateway.NewMetrics(registry), SessionTimeout: time.Minute}
	handler := gw.Handler()
	// The command writes on once the gateway has seen its client go.
	var seen sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		context.AfterFunc(r.Context(), func() { seen.Do(func() { close(gone) }) })
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()

	leaveExec(t, srv.URL, secret, true)
	select {
	case <-cmd.ended:
	case <-time.After(30 * time.Second):
		t.Fatalf("the command stalled after %d of %d lines once its client left: nobody read its exec stream", cmd.logged.Load(), before+after)
	}
	if got := cmd.logged.Load(); got != before+after {
		t.Fatalf("the log holds %d lines, want all %d the command wrote", got, before+after)
	}
	waitFor(t, "the detached stream to end with its command", func() bool { return detachedEnded(t, registry, "completed") == 1 })
	if got := sandboxStreams(t, registry, "detached"); got != 0 {
		t.Fatalf("active_sandbox_streams{detached} after the command ended = %v, want 0", got)
	}
	// Its session was counted once, as closed, when its client left.
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "closed"}); got != 1 {
		t.Fatalf("sessions_total{closed} = %v, want 1", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "completed"}); got != 0 {
		t.Fatalf("sessions_total{completed} = %v, want 0: a detached stream counts only in detached_sandbox_streams_total", got)
	}
}

// A detached stream gives up its caller slot, so commands whose clients left
// never refuse a caller's next command; it holds a detached slot until its
// command ends.
func TestADetachedExecGivesUpItsCallerSlot(t *testing.T) {
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	exec := &holdExecutor{release: make(chan struct{})}
	gw := &Server{
		Secret: secret, Executor: exec, Metrics: sshgateway.NewMetrics(registry),
		Limits: sshgateway.NewSandboxStreamLimits(1, 0, 0, 0, 0), SessionTimeout: time.Minute,
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	leaveExec(t, srv.URL, secret, false)
	// The stream takes its detached slot before its handler returns and frees
	// the caller one, so the two gauges settle a moment apart.
	waitFor(t, "the exec to detach and give up its caller slot", func() bool {
		return sandboxStreams(t, registry, "detached") == 1 && sandboxStreams(t, registry, "caller") == 0
	})
	if resp := openExec(t, srv.URL, secret, "id-a"); resp.StatusCode != http.StatusOK {
		t.Fatalf("the caller's next command beside a detached one = %d, want 200 from a pool of 1", resp.StatusCode)
	}
	close(exec.release)
	waitFor(t, "both execs to end", func() bool {
		return detachedEnded(t, registry, "completed") == 1 && sandboxStreams(t, registry, "detached") == 0
	})
	if got := exec.ended.Load(); got != 0 {
		t.Fatalf("%d execs were ended before their command, want none", got)
	}
}

// Past the replica's bound, an exec whose client left is ended, as before
// w1/223, and the refusal is counted.
func TestDetachedExecsAreBoundedPerReplica(t *testing.T) {
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	exec := &holdExecutor{release: make(chan struct{})}
	gw := &Server{
		Secret: secret, Executor: exec, Metrics: sshgateway.NewMetrics(registry),
		Limits: sshgateway.NewSandboxStreamLimits(0, 0, 0, 0, 1), SessionTimeout: time.Minute,
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	defer close(exec.release)

	leaveExec(t, srv.URL, secret, false)
	waitFor(t, "the first exec to detach", func() bool { return sandboxStreams(t, registry, "detached") == 1 })
	leaveExec(t, srv.URL, secret, false)
	waitFor(t, "the second exec to end", func() bool { return exec.ended.Load() == 1 })
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_limit_rejections_total", map[string]string{"scope": "sandbox_detached"}); got != 1 {
		t.Fatalf("limit_rejections_total{sandbox_detached} = %v, want 1", got)
	}
	if got := sandboxStreams(t, registry, "detached"); got != 1 {
		t.Fatalf("active_sandbox_streams{detached} = %v, want the first exec's 1", got)
	}
	waitFor(t, "both sessions to close", func() bool {
		return gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "closed"}) == 2
	})
}

// A revocation ends a detached exec, as it ends one whose client is there.
func TestARevocationEndsADetachedExec(t *testing.T) {
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	exec := &holdExecutor{release: make(chan struct{})}
	defer close(exec.release)
	var revoked atomic.Bool
	gw := &Server{
		Secret: secret, Executor: exec, Metrics: sshgateway.NewMetrics(registry),
		Revalidator:    &flipRevalidator{deny: revoked.Load},
		SessionTimeout: time.Minute, RevalidateInterval: 20 * time.Millisecond,
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	leaveExec(t, srv.URL, secret, false)
	waitFor(t, "the exec to detach", func() bool { return sandboxStreams(t, registry, "detached") == 1 })
	revoked.Store(true)
	waitFor(t, "the revocation to end the detached exec", func() bool { return detachedEnded(t, registry, "revoked") == 1 })
	if got := exec.ended.Load(); got != 1 {
		t.Fatalf("execs ended by their context = %d, want 1", got)
	}
	if got := sandboxStreams(t, registry, "detached"); got != 0 {
		t.Fatalf("active_sandbox_streams{detached} after the revocation = %v, want 0", got)
	}
}

// The session cap ends a detached exec, as it ends one whose client is there.
func TestTheSessionCapEndsADetachedExec(t *testing.T) {
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	exec := &holdExecutor{release: make(chan struct{})}
	defer close(exec.release)
	gw := &Server{
		Secret: secret, Executor: exec, Metrics: sshgateway.NewMetrics(registry),
		SessionTimeout: 300 * time.Millisecond,
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	leaveExec(t, srv.URL, secret, false)
	waitFor(t, "the session cap to end the detached exec", func() bool { return detachedEnded(t, registry, "timed_out") == 1 })
	if got := exec.ended.Load(); got != 1 {
		t.Fatalf("execs ended by their context = %d, want 1", got)
	}
	for _, result := range []string{"completed", "revoked", "failed"} {
		if got := detachedEnded(t, registry, result); got != 0 {
			t.Fatalf("detached_sandbox_streams_total{%s} = %v, want 0", result, got)
		}
	}
}
