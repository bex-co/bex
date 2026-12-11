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

package nativessh

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/crypto/ssh"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// File transfer into a running service (w6/m996): Render's disks page moves a
// disk's files with `scp -s`, which opens the `sftp` subsystem, and plain
// `scp` and `sftp` open it too. The legacy protocol (`scp -O`) is an ordinary
// command, which sshd runs in the user's shell.

const serviceUser = "srv-abcdeabcdeabcdeabcde"

// openSession dials the gateway as serviceUser and opens one session channel.
func openSession(t *testing.T, addr string, clientSigner ssh.Signer) (*ssh.Client, *ssh.Session) {
	t.Helper()
	client, err := dialGateway(addr, serviceUser, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	return client, session
}

// A service instance answers `sftp` with bex's ssh-helper, exec'd directly
// with no shell and no terminal, so a shell-less image serves it too.
func TestServiceSFTPSubsystemExecsTheHelper(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, serviceUser, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	transfer := start(t, client, "sftp")
	if err := transfer.wait(t); err != nil {
		t.Fatalf("sftp on a service instance = %v, want accepted and ended cleanly", err)
	}
	if want := []string{appv1alpha1.SSHHelperPath, "sftp"}; !slices.Equal(executor.Command, want) {
		t.Fatalf("executor argv = %#v, want %#v", executor.Command, want)
	}
	if executor.TTY {
		t.Fatal("the sftp subsystem ran on a terminal")
	}
	if executor.Target.PodName != "web-rs-pod01" || executor.Target.Sandbox {
		t.Fatalf("executor target = %+v, want the resolved service instance", executor.Target)
	}
	if got := transfer.stdout.String(); got != "inside-app\n" {
		t.Fatalf("stdout = %q, want the helper's own stream", got)
	}
}

// Only the sftp subsystem exists: any other name is refused before anything
// reaches Kubernetes, and the channel still runs a command afterwards.
func TestServiceRefusesOtherSubsystems(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	_, session := openSession(t, addr, clientSigner)
	for _, name := range []string{"netconf", "SFTP", "sftp ", "sftp-server"} {
		if err := session.RequestSubsystem(name); err == nil {
			t.Fatalf("subsystem %q unexpectedly accepted", name)
		}
	}
	if executor.Command != nil {
		t.Fatalf("a refused subsystem reached the executor: %#v", executor.Command)
	}
	if output, err := session.CombinedOutput("true"); err != nil || string(output) != "inside-app\n" {
		t.Fatalf("exec after the refused subsystems = %q, %v", output, err)
	}
}

// The legacy SCP protocol runs in the user's shell as the command it is,
// where sshd would run it, so `scp -O` copies where the image has scp and
// shows the image's own error where it has none.
func TestServiceRunsLegacySCPInTheUserShell(t *testing.T) {
	for _, command := range []string{"scp -t /var/data", "/usr/bin/scp -qpf /var/data/file", "scp -r -d -t -- /var/data"} {
		t.Run(command, func(t *testing.T) {
			clientSigner := signer(t)
			executor := &gatewaytest.FakeExecutor{}
			addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
			defer stop()
			_, session := openSession(t, addr, clientSigner)
			if output, err := session.CombinedOutput(command); err != nil || string(output) != "inside-app\n" {
				t.Fatalf("%q = %q, %v; want it run", command, output, err)
			}
			if want := userShellCommand("exec", command); !slices.Equal(executor.Command, want) {
				t.Fatalf("executor argv = %#v, want the user-shell command %#v", executor.Command, want)
			}
		})
	}
}

// An image with no scp answers the legacy protocol with its own shell's
// error and exit status, as sshd passes them on: the gateway adds nothing.
func TestServiceLegacySCPWithoutSCPShowsTheImagesError(t *testing.T) {
	clientSigner := signer(t)
	executor := &stderrExecutor{stderr: "sh: scp: not found\n", code: 127}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	_, session := openSession(t, addr, clientSigner)
	output, err := session.CombinedOutput("scp -t /var/data")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 127 {
		t.Fatalf("legacy scp in an image without scp = %v, want exit 127", err)
	}
	if string(output) != "sh: scp: not found\n" {
		t.Fatalf("output = %q, want the image's own error alone", output)
	}
}

// An agent-session sandbox keeps refusing the legacy protocol (ADR054 D4):
// w6/m996 opens it on service instances only.
func TestSandboxStillRefusesLegacySCP(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	resolver := &gatewaytest.FakeResolver{Target: sandboxTarget()}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, resolver, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "ags-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Run("scp -t /tmp/file"); err == nil {
		t.Fatal("legacy scp on a sandbox unexpectedly accepted")
	}
	if executor.Command != nil {
		t.Fatalf("legacy scp reached a sandbox's executor: %#v", executor.Command)
	}
}

// An instance started before its service carried the helper has no file at
// SSHHelperPath. The runtime's refusal becomes the fix, on stderr with exit
// status 1, instead of a bare failed subsystem.
func TestServiceSFTPWithoutTheHelperNamesTheRedeploy(t *testing.T) {
	missing := errors.New(`Internal error occurred: error executing command in container: failed to exec in container: ` +
		`failed to start exec "4a1c": OCI runtime exec failed: exec failed: unable to start container process: exec: ` +
		`"/bex-health/ssh-helper": stat /bex-health/ssh-helper: no such file or directory: unknown`)
	for name, tc := range map[string]struct {
		err    error
		code   int
		stderr string
	}{
		"no helper":         {missing, 1, helperMissing},
		"any other failure": {errors.New("error dialing backend: dial tcp 10.0.0.7:10250: connect: connection refused"), 126, "unable to start /bin/sh in this image\n"},
	} {
		t.Run(name, func(t *testing.T) {
			clientSigner := signer(t)
			executor := &gatewaytest.FakeExecutor{Err: tc.err}
			addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
			defer stop()
			client, err := dialGateway(addr, serviceUser, clientSigner)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			transfer := start(t, client, "sftp")
			if err := transfer.wait(t); err != exitStatus(tc.code) {
				t.Fatalf("sftp = %v, want exit status %d", err, tc.code)
			}
			if got := transfer.stderr.String(); got != tc.stderr {
				t.Fatalf("stderr = %q, want %q", got, tc.stderr)
			}
		})
	}
}

// A shell command that fails to start keeps its own message: only an exec of
// the helper itself is read as a missing helper.
func TestHelperNotFoundIsTheHelpersOwnMissingFile(t *testing.T) {
	missing := errors.New(`exec: "/bex-health/ssh-helper": stat /bex-health/ssh-helper: no such file or directory`)
	for _, tc := range []struct {
		command []string
		err     error
		want    bool
	}{
		{serviceSFTPCommand, missing, true},
		{serviceSFTPCommand, errors.New(`exec: "/bex-health/ssh-helper": exec format error`), false},
		{serviceSFTPCommand, errors.New("no such file or directory"), false},
		{userShellCommand("exec", "/bex-health/ssh-helper sftp"), missing, false},
		{nil, missing, false},
	} {
		if got := helperNotFound(tc.command, tc.err); got != tc.want {
			t.Errorf("helperNotFound(%q, %q) = %v, want %v", tc.command, tc.err, got, tc.want)
		}
	}
}

// Each accepted request counts by kind, and an sftp stream's bytes count each
// way: file transfer is told apart from shells on the gateway's own metrics.
func TestChannelRequestsAndSFTPBytesAreCounted(t *testing.T) {
	clientSigner := signer(t)
	registry := prometheus.NewRegistry()
	metrics := sshgateway.NewMetrics(registry)
	executor := &echoExecutor{}
	addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner,
		func(s *Server) { s.Metrics = metrics })
	defer stop()

	run := func(request string, payload []byte, input string) string {
		t.Helper()
		client, err := dialGateway(addr, serviceUser, clientSigner)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		channel, requests, err := client.OpenChannel("session", nil)
		if err != nil {
			t.Fatal(err)
		}
		go ssh.DiscardRequests(requests)
		if ok, err := channel.SendRequest(request, true, payload); err != nil || !ok {
			t.Fatalf("%s refused: %v", request, err)
		}
		_, _ = io.WriteString(channel, input)
		_ = channel.CloseWrite()
		out, _ := io.ReadAll(channel)
		return string(out)
	}
	if out := run("subsystem", ssh.Marshal(struct{ Name string }{"sftp"}), "twelve bytes"); out != "twelve bytes!" {
		t.Fatalf("sftp stream = %q", out)
	}
	run("exec", ssh.Marshal(struct{ Command string }{"scp -t /var/data"}), "")
	run("exec", ssh.Marshal(struct{ Command string }{"ls /var/data"}), "")
	run("shell", nil, "exit\n")

	for kind, want := range map[string]float64{"sftp": 1, "scp": 1, "exec": 1, "shell": 1} {
		if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_channel_requests_total", map[string]string{"kind": kind}); got != want {
			t.Errorf("channel_requests_total{kind=%q} = %v, want %v", kind, got, want)
		}
	}
	for direction, want := range map[string]float64{"to_instance": 12, "from_instance": 13} {
		if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sftp_bytes_total", map[string]string{"direction": direction}); got != want {
			t.Errorf("sftp_bytes_total{direction=%q} = %v, want %v", direction, got, want)
		}
	}
}

// An sftp session holds an exec stream under the per-identity channel limit
// like a shell: a full budget refuses the next one with "channel limit
// reached", and a client that drops mid-transfer frees its slot.
func TestSFTPSessionsHoldTheChannelLimit(t *testing.T) {
	clientSigner := signer(t)
	exec := &countingExecutor{release: make(chan struct{})}
	defer close(exec.release)
	channels := sshgateway.NewChannelLimiter(512, 2)
	addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, exec, clientSigner,
		func(s *Server) { s.ChannelLimits = channels })
	defer stop()

	transfer := func() *ssh.Client {
		t.Helper()
		client, session := openSession(t, addr, clientSigner)
		if err := session.RequestSubsystem("sftp"); err != nil {
			t.Fatal(err)
		}
		return client
	}
	first := transfer()
	transfer()
	waitFor(t, func() bool { return exec.activeNow() == 2 })

	client, err := dialGateway(addr, serviceUser, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.NewSession(); err == nil || !strings.Contains(err.Error(), "channel limit reached") {
		t.Fatalf("a third sftp session = %v, want channel limit reached", err)
	}

	_ = first.Close()
	waitFor(t, func() bool { return exec.activeNow() == 1 })
	waitFor(t, func() bool {
		third, err := client.NewSession()
		if err != nil {
			return false
		}
		return third.RequestSubsystem("sftp") == nil
	})
}

// An sftp session leaves the workspace audit log the same start and end
// shell rows as a shell, with nothing about the files it moved.
func TestSFTPSessionRecordsTheShellRows(t *testing.T) {
	clientSigner := signer(t)
	st, audit := &gatewaytest.FakeStore{}, &gatewaytest.FakeAudit{}
	addr, stop := startGatewayConfigured(t, st, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner,
		func(s *Server) { s.Audit = audit })
	defer stop()
	client, session := openSession(t, addr, clientSigner)
	if err := session.RequestSubsystem("sftp"); err != nil {
		t.Fatal(err)
	}
	_ = session.Wait()
	_ = client.Close()
	waitEnded(t, st)

	rows := waitShellRows(t, audit, 2)
	if len(rows) != 2 || rows[0].Verb != core.AuditVerbStartShell || rows[1].Verb != core.AuditVerbEndShell {
		t.Fatalf("rows = %+v, want one start and one end shell row", rows)
	}
	for _, row := range rows {
		if row.Caller != "user-1" || row.CallerMethod != core.MethodSSH || row.Target != core.ServiceTarget(serviceUser) ||
			row.InstanceID != serviceUser+"-pod01" || row.SourceIP != "127.0.0.1" {
			t.Errorf("%s row = %+v", row.Verb, row)
		}
	}
}

// echoExecutor serves a command by copying its stdin to its stdout and adding
// "!", like a server answering each request.
type echoExecutor struct{}

func (echoExecutor) Execute(_ context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, _ io.Writer) (int, error) {
	_, _ = io.Copy(stdout, stdin)
	_, _ = io.WriteString(stdout, "!")
	return 0, nil
}

// stderrExecutor answers every command with one stderr line and an exit code.
type stderrExecutor struct {
	mu     sync.Mutex
	stderr string
	code   int
}

func (e *stderrExecutor) Execute(_ context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, _ io.Reader, _, stderr io.Writer) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, _ = io.WriteString(stderr, e.stderr)
	return e.code, nil
}
