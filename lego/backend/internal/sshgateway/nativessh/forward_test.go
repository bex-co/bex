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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/crypto/ssh"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Local forwarding into a running service (w6/m997): `ssh -L` and
// `render ssh … -- -L` open a direct-tcpip channel per forwarded connection,
// and the gateway relays it through bex's ssh-helper inside the instance.

// relayExecutor plays the instance: `ssh-helper relay HOST PORT` dials from
// "inside" it (here, the test process) and copies bytes as the helper does,
// and any other command is a shell that echoes its input. Closing kill ends
// every relay with exit 137, as the instance's pod being deleted would.
type relayExecutor struct {
	kill chan struct{}
	// missing is an instance whose release predates the helper; sftpOnly one
	// whose helper predates relay (w6/m996's), which exits with its usage.
	missing, sftpOnly bool

	mu       sync.Mutex
	commands [][]string
	targets  []apps.SSHInstanceTarget
	relays   int
}

func newRelayExecutor() *relayExecutor { return &relayExecutor{kill: make(chan struct{})} }

func (e *relayExecutor) relayCommands() [][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var relays [][]string
	for _, command := range e.commands {
		if len(command) > 1 && command[1] == "relay" {
			relays = append(relays, command)
		}
	}
	return relays
}

func (e *relayExecutor) execs() ([][]string, []apps.SSHInstanceTarget) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.commands), slices.Clone(e.targets)
}

func (e *relayExecutor) activeRelays() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.relays
}

func (e *relayExecutor) Execute(ctx context.Context, target apps.SSHInstanceTarget, command []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	e.mu.Lock()
	e.commands = append(e.commands, slices.Clone(command))
	e.targets = append(e.targets, target)
	e.mu.Unlock()
	if command[0] != appv1alpha1.SSHHelperPath {
		return (&gatewaytest.EchoExecutor{}).Execute(ctx, target, command, false, nil, stdin, stdout, stderr)
	}
	switch {
	case e.missing:
		return 126, fmt.Errorf(`exec: "%s": stat %s: no such file or directory`, appv1alpha1.SSHHelperPath, appv1alpha1.SSHHelperPath)
	case e.sftpOnly:
		_, _ = io.WriteString(stderr, "usage: ssh-helper sftp\n")
		return appv1alpha1.SSHHelperExitUsage, nil
	}
	conn, err := net.Dial("tcp", net.JoinHostPort(command[2], command[3]))
	if err != nil {
		_, _ = io.WriteString(stderr, "Connection refused\n")
		return 1, nil
	}
	defer conn.Close()
	e.mu.Lock()
	e.relays++
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.relays--
		e.mu.Unlock()
	}()
	if _, err := stdout.Write([]byte{appv1alpha1.SSHHelperRelayReady}); err != nil {
		return 1, nil
	}
	go func() {
		_, _ = io.Copy(conn, stdin)
		_ = conn.(*net.TCPConn).CloseWrite()
	}()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(stdout, conn)
		close(done)
	}()
	select {
	case <-done:
		return 0, nil
	case <-e.kill:
		return 137, nil
	case <-ctx.Done():
		return 126, ctx.Err()
	}
}

// echoServer is a destination inside the instance: it answers each line with
// "echo: " and the line, and keeps each connection until its client closes.
func echoServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				lines := bufio.NewScanner(conn)
				for lines.Scan() {
					if _, err := fmt.Fprintf(conn, "echo: %s\n", lines.Text()); err != nil {
						return
					}
				}
			}()
		}
	}()
	return l.Addr().String()
}

// roundTrip sends line over a forwarded connection and reads its answer.
func roundTrip(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := fmt.Fprintln(conn, line); err != nil {
		t.Fatalf("write %q: %v", line, err)
	}
	answer, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || answer != "echo: "+line+"\n" {
		t.Fatalf("answer to %q = %q, %v", line, answer, err)
	}
	_ = conn.SetDeadline(time.Time{})
}

// waitEndedWith waits for the gateway to record one ended session with result.
func waitEndedWith(t *testing.T, st *gatewaytest.FakeStore, result string) {
	t.Helper()
	waitFor(t, func() bool {
		ended := st.EndedSessions()
		return len(ended) == 1 && endsWith(ended[0], ":"+result)
	})
}

// waitDisconnected waits for the gateway to close client's connection, and
// fails with why when it does not within 2 s.
func waitDisconnected(t *testing.T, client *ssh.Client, why string) {
	t.Helper()
	waited := make(chan error, 1)
	go func() { waited <- client.Wait() }()
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal(why)
	}
}

// openError is the refusal a channel open got, or nil.
func openError(err error) *ssh.OpenChannelError {
	var open *ssh.OpenChannelError
	if errors.As(err, &open) {
		return open
	}
	return nil
}

func startForwardGateway(t *testing.T, st *gatewaytest.FakeStore, resolver sshgateway.TargetResolver, executor sshgateway.Executor, configure func(*Server)) (*ssh.Client, ssh.Signer) {
	t.Helper()
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(t, st, resolver, executor, clientSigner, configure)
	t.Cleanup(stop)
	client, err := dialGateway(addr, serviceUser, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, clientSigner
}

// `render ssh srv-… -- -L 5432:localhost:5432` opens the shell and forwards
// beside it: each forwarded connection is the helper's relay to the requested
// host and port on the resolved instance, with no shell and no terminal.
func TestForwardsBesideTheSessionRelayFromTheInstance(t *testing.T) {
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, nil)
	destination := echoServer(t)

	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	shellIn, _ := session.StdinPipe()
	shellOut, _ := session.StdoutPipe()
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	var forwards []net.Conn
	for range 2 {
		conn, err := client.Dial("tcp", destination)
		if err != nil {
			t.Fatalf("forward beside the session: %v", err)
		}
		defer conn.Close()
		forwards = append(forwards, conn)
	}
	roundTrip(t, forwards[0], "first")
	roundTrip(t, forwards[1], "second")

	host, port, _ := net.SplitHostPort(destination)
	want := []string{appv1alpha1.SSHHelperPath, "relay", host, port}
	relays := executor.relayCommands()
	if len(relays) != 2 || !slices.Equal(relays[0], want) || !slices.Equal(relays[1], want) {
		t.Fatalf("relay argv = %q, want two of %q", relays, want)
	}
	_, targets := executor.execs()
	for _, target := range targets {
		if target.PodName != "web-rs-pod01" || target.Sandbox {
			t.Fatalf("exec target = %+v, want the service instance", target)
		}
	}
	// The shell kept running all along.
	if _, err := io.WriteString(shellIn, "still here\n"); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(shellOut).ReadString('\n')
	if err != nil || line != "still here\n" {
		t.Fatalf("shell after the forwards = %q, %v", line, err)
	}
}

// `ssh -N -L` opens no session: the connection serves forwards alone, and
// stays up while none is open, until its client closes it.
func TestForwardOnlyConnectionStaysUpBetweenForwards(t *testing.T) {
	executor := newRelayExecutor()
	st := &gatewaytest.FakeStore{}
	client, _ := startForwardGateway(t, st, &gatewaytest.FakeResolver{}, executor, func(s *Server) {
		s.SessionTimeout = 50 * time.Millisecond // bounds only the wait for a first channel
	})
	destination := echoServer(t)

	for i := range 3 {
		conn, err := client.Dial("tcp", destination)
		if err != nil {
			t.Fatalf("forward %d: %v", i, err)
		}
		roundTrip(t, conn, "hello "+strconv.Itoa(i))
		_ = conn.Close()
		waitFor(t, func() bool { return executor.activeRelays() == 0 })
		time.Sleep(100 * time.Millisecond) // idle, past the session timeout
	}
	if ended := st.EndedSessions(); len(ended) != 0 {
		t.Fatalf("an idle tunnel ended: %v", ended)
	}
	_ = client.Close()
	waitEnded(t, st)
}

// A connection with no channel yet is still bounded by the session timeout:
// a tunnel whose first forward never came ends like a shell that never opened.
func TestForwardOnlyConnectionWithoutAChannelStillTimesOut(t *testing.T) {
	st := &gatewaytest.FakeStore{}
	client, _ := startForwardGateway(t, st, &gatewaytest.FakeResolver{}, newRelayExecutor(), func(s *Server) {
		s.SessionTimeout = 50 * time.Millisecond
	})
	waitDisconnected(t, client, "a connection that opened nothing outlived the session timeout")
}

// What Render documents none of stays refused, and the session keeps working
// through every refusal: a second session, remote forwarding (`ssh -R`), a
// Unix-socket `-L`, agent and X11 forwarding.
func TestForwardingRefusesWhatRenderDoesNotOffer(t *testing.T) {
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, nil)
	destination := echoServer(t)

	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	shellIn, _ := session.StdinPipe()
	shellOut, _ := session.StdoutPipe()
	if ok, err := session.SendRequest("auth-agent-req@openssh.com", true, nil); ok || err != nil {
		t.Fatalf("agent forwarding = %v, %v, want refused", ok, err)
	}
	if ok, err := session.SendRequest("x11-req", true, ssh.Marshal(struct {
		Single   bool
		Protocol string
		Cookie   string
		Screen   uint32
	}{false, "MIT-MAGIC-COOKIE-1", "00", 0})); ok || err != nil {
		t.Fatalf("X11 forwarding = %v, %v, want refused", ok, err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}

	if _, err := client.NewSession(); err == nil || !strings.Contains(err.Error(), "only one session channel") {
		t.Fatalf("second session = %v, want the single-session refusal", err)
	}
	if ok, _, err := client.SendRequest("tcpip-forward", true, ssh.Marshal(struct {
		Address string
		Port    uint32
	}{"localhost", 8080})); ok || err != nil {
		t.Fatalf("tcpip-forward (ssh -R) = %v, %v, want refused", ok, err)
	}
	for _, kind := range []string{"direct-streamlocal@openssh.com", "forwarded-tcpip", "x11", "auth-agent@openssh.com"} {
		_, _, err := client.OpenChannel(kind, ssh.Marshal(struct {
			Path     string
			Reserved string
			Port     uint32
		}{"/tmp/sock", "", 0}))
		if open := openError(err); open == nil || open.Reason != ssh.UnknownChannelType {
			t.Fatalf("%s channel = %v, want refused as an unknown channel type", kind, err)
		}
	}
	if relays := executor.relayCommands(); len(relays) != 0 {
		t.Fatalf("a refused request reached the instance: %q", relays)
	}

	// The session and forwarding both still work.
	if _, err := io.WriteString(shellIn, "alive\n"); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(shellOut).ReadString('\n'); err != nil || line != "alive\n" {
		t.Fatalf("shell after the refusals = %q, %v", line, err)
	}
	conn, err := client.Dial("tcp", destination)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	roundTrip(t, conn, "after the refusals")
}

// A forward the instance cannot connect fails as sshd's would, with the
// reason, so `ssh -L` prints `open failed: connect failed: Connection
// refused`; the connection and its other forwards go on.
func TestForwardThatCannotConnectIsRefusedWithTheReason(t *testing.T) {
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, nil)
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nowhere := closed.Addr().String()
	_ = closed.Close()

	_, err = client.Dial("tcp", nowhere)
	if open := openError(err); open == nil || open.Reason != ssh.ConnectionFailed || open.Message != "Connection refused" {
		t.Fatalf("forward to a closed port = %v, want connect failed: Connection refused", err)
	}
	conn, err := client.Dial("tcp", echoServer(t))
	if err != nil {
		t.Fatalf("forward after a refused one: %v", err)
	}
	defer conn.Close()
	roundTrip(t, conn, "next")
}

// An instance started before its service carried the relay says how to get
// it, whether it has no helper or w6/m996's sftp-only one.
func TestForwardIntoAnInstanceWithoutTheRelayNamesTheRedeploy(t *testing.T) {
	for name, executor := range map[string]*relayExecutor{
		"no helper":        {missing: true},
		"sftp-only helper": {sftpOnly: true},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, nil)
			_, err := client.Dial("tcp", "127.0.0.1:5432")
			if open := openError(err); open == nil || open.Reason != ssh.ConnectionFailed || open.Message != relayHelperMissing {
				t.Fatalf("forward = %v, want the redeploy message", err)
			}
			if _, err := client.NewSession(); err != nil {
				t.Fatalf("the connection ended after the refusal: %v", err)
			}
		})
	}
}

// A malformed destination never reaches the instance.
func TestParseDirectTCPIP(t *testing.T) {
	payload := func(host string, port uint32) []byte {
		return ssh.Marshal(directTCPIP{Host: host, Port: port, OriginHost: "127.0.0.1", OriginPort: 50000})
	}
	for _, tc := range []struct {
		name    string
		payload []byte
		want    directTCPIP
		ok      bool
	}{
		{"a name", payload("localhost", 5432), directTCPIP{"localhost", 5432, "127.0.0.1", 50000}, true},
		{"a private service's internal name", payload("api-x7k2", 10000), directTCPIP{"api-x7k2", 10000, "127.0.0.1", 50000}, true},
		{"an IPv6 literal", payload("::1", 8080), directTCPIP{"::1", 8080, "127.0.0.1", 50000}, true},
		{"the highest port", payload("db", 65535), directTCPIP{"db", 65535, "127.0.0.1", 50000}, true},
		{"port 0", payload("localhost", 0), directTCPIP{}, false},
		{"a port TCP has not", payload("localhost", 65536), directTCPIP{}, false},
		{"no host", payload("", 80), directTCPIP{}, false},
		{"a space", payload("local host", 80), directTCPIP{}, false},
		{"a control character", payload("local\nhost", 80), directTCPIP{}, false},
		{"not ASCII", payload("lócalhost", 80), directTCPIP{}, false},
		{"too long", payload(strings.Repeat("a", maxForwardHost+1), 80), directTCPIP{}, false},
		{"truncated", payload("localhost", 80)[:10], directTCPIP{}, false},
		{"empty", nil, directTCPIP{}, false},
	} {
		got, ok := parseDirectTCPIP(tc.payload)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: parse = %+v, %v, want %+v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	if got := (directTCPIP{Host: "::1", Port: 8080}).address(); got != "[::1]:8080" {
		t.Errorf("address = %q", got)
	}
}

// The gateway refuses a malformed open as a connect failure, before any
// check or exec, and the connection goes on.
func TestMalformedForwardIsRefusedBeforeTheInstance(t *testing.T) {
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, nil)
	_, _, err := client.OpenChannel("direct-tcpip", []byte("not a payload"))
	if open := openError(err); open == nil || open.Reason != ssh.ConnectionFailed {
		t.Fatalf("malformed direct-tcpip = %v, want a connect failure", err)
	}
	if commands, _ := executor.execs(); len(commands) != 0 {
		t.Fatalf("a malformed forward reached the instance: %q", commands)
	}
	if _, err := client.NewSession(); err != nil {
		t.Fatalf("the connection ended after the refusal: %v", err)
	}
}

// Every forward is reauthorized before it opens: a key deleted after the
// connection authenticated refuses the next forward and ends the tunnel.
func TestRevokedKeyRefusesTheNextForward(t *testing.T) {
	st := &gatewaytest.FakeStore{}
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, st, &gatewaytest.FakeResolver{}, executor, nil)
	destination := echoServer(t)
	first, err := client.Dial("tcp", destination)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, first, "before")

	st.SetFailKeyLookups(true)
	if _, err := client.Dial("tcp", destination); err == nil {
		t.Fatal("a forward opened after the key was deleted")
	}
	waitEndedWith(t, st, "revoked")
	if len(executor.relayCommands()) != 1 {
		t.Fatalf("relays = %q, want only the one opened before the revocation", executor.relayCommands())
	}
}

// A revocation while a forward carries data ends it at the next tick, with
// no new channel to carry the check.
func TestRevocationEndsALiveForward(t *testing.T) {
	st := &gatewaytest.FakeStore{}
	resolver := &gatewaytest.FakeResolver{}
	client, _ := startForwardGateway(t, st, resolver, newRelayExecutor(), func(s *Server) {
		s.RevalidateInterval = 10 * time.Millisecond
	})
	conn, err := client.Dial("tcp", echoServer(t))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, conn, "before")
	resolver.SetFlip(core.ErrForbidden)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadAll(conn); err != nil {
		t.Fatalf("the revoked forward did not close: %v", err)
	}
	waitEndedWith(t, st, "revoked")
}

// Forwards past the per-connection cap are refused with ResourceShortage, the
// open ones keep flowing, and closing one frees its place.
func TestForwardsPastTheCapAreRefusedAndOthersKeepFlowing(t *testing.T) {
	registry := prometheus.NewRegistry()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, newRelayExecutor(), func(s *Server) {
		s.MaxForwardsPerConn = 2
		s.Metrics = sshgateway.NewMetrics(registry)
	})
	destination := echoServer(t)
	var open []net.Conn
	for range 2 {
		conn, err := client.Dial("tcp", destination)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		open = append(open, conn)
	}
	_, err := client.Dial("tcp", destination)
	if refused := openError(err); refused == nil || refused.Reason != ssh.ResourceShortage || refused.Message != "channel limit reached" {
		t.Fatalf("third forward = %v, want ResourceShortage", err)
	}
	roundTrip(t, open[0], "first")
	roundTrip(t, open[1], "second")

	_ = open[0].Close()
	waitFor(t, func() bool {
		conn, err := client.Dial("tcp", destination)
		if err != nil {
			return false
		}
		defer conn.Close()
		roundTrip(t, conn, "third")
		return true
	})
	for result, want := range map[string]float64{sshgateway.ForwardOpened: 3, sshgateway.ForwardLimit: 1} {
		if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_forwarded_channels_total", map[string]string{"result": result}); got < want {
			t.Errorf("forwarded_channels_total{result=%q} = %v, want at least %v", result, got, want)
		}
	}
}

// Each forward holds an exec stream under the identity's channel limit, and a
// client that drops its connection abruptly frees every one of them.
func TestForwardsHoldTheChannelLimitUntilTheirClientLeaves(t *testing.T) {
	channels := sshgateway.NewChannelLimiter(512, 2)
	executor := newRelayExecutor()
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner,
		func(s *Server) { s.ChannelLimits = channels })
	defer stop()
	destination := echoServer(t)
	dial := func() *ssh.Client {
		t.Helper()
		client, err := dialGateway(addr, serviceUser, clientSigner)
		if err != nil {
			t.Fatal(err)
		}
		return client
	}

	first := dial()
	for range 2 {
		conn, err := first.Dial("tcp", destination)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, conn, "held")
	}
	second := dial()
	defer second.Close()
	if _, err := second.Dial("tcp", destination); openError(err) == nil || openError(err).Reason != ssh.ResourceShortage {
		t.Fatalf("a third stream for the identity = %v, want ResourceShortage", err)
	}

	_ = first.Close() // abruptly, with both forwards open
	waitFor(t, func() bool { return executor.activeRelays() == 0 })
	waitFor(t, func() bool {
		conn, err := second.Dial("tcp", destination)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
}

// A restart or a deploy stops the instance: its relays are cut, and the client
// sees each forward close and then the connection, at once rather than at the
// next revalidation tick.
func TestTunnelEndsWithItsInstance(t *testing.T) {
	serving := gatewaytest.NewServingApp(t)
	st := &gatewaytest.FakeStore{}
	executor := newRelayExecutor()
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(t, st, serving.Resolver, executor, clientSigner, func(s *Server) {
		s.RevalidateInterval = time.Hour
	})
	defer stop()
	client, err := dialGateway(addr, gatewaytest.ServingAppID, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	conn, err := client.Dial("tcp", echoServer(t))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, conn, "before the restart")

	serving.DeletePod(t)
	close(executor.kill)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadAll(conn); err != nil {
		t.Fatalf("the forward did not close with its instance: %v", err)
	}
	waitDisconnected(t, client, "the connection outlived its instance")
	waitEndedWith(t, st, "revoked")
}

// An `ssh -N` tunnel with no forwarded connection open when its instance stops
// ends at the next revalidation tick: it is attached to that instance, and
// never moves to another replica.
func TestIdleTunnelEndsWhenItsInstanceStops(t *testing.T) {
	serving := gatewaytest.NewServingApp(t)
	st := &gatewaytest.FakeStore{}
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(t, st, serving.Resolver, newRelayExecutor(), clientSigner, func(s *Server) {
		s.RevalidateInterval = 10 * time.Millisecond
	})
	defer stop()
	client, err := dialGateway(addr, gatewaytest.ServingAppID, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	conn, err := client.Dial("tcp", echoServer(t))
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, conn, "once")
	_ = conn.Close()
	time.Sleep(50 * time.Millisecond) // idle, several ticks
	if ended := st.EndedSessions(); len(ended) != 0 {
		t.Fatalf("the idle tunnel ended while its instance ran: %v", ended)
	}

	serving.DeletePod(t)
	waitDisconnected(t, client, "the idle tunnel outlived its instance")
}

// Once attached, a connection never moves to another replica: when its
// instance is gone but another is Ready, the next forward is refused and the
// connection ends, where a connection with no channel yet still takes the
// other replica.
func TestAttachedConnectionNeverMovesToAnotherReplica(t *testing.T) {
	resolver := &replicaResolver{live: map[string]bool{"srv-abcdeabcdeabcdeabcde-pod01": true, "srv-abcdeabcdeabcdeabcde-pod02": true}}
	st := &gatewaytest.FakeStore{}
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, st, resolver, executor, nil)
	destination := echoServer(t)
	conn, err := client.Dial("tcp", destination)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, conn, "on pod01")
	_ = conn.Close()

	resolver.stop("srv-abcdeabcdeabcdeabcde-pod01")
	if _, err := client.Dial("tcp", destination); err == nil {
		t.Fatal("a forward moved to another replica")
	}
	waitEndedWith(t, st, "revoked")
	_, targets := executor.execs()
	for _, target := range targets {
		if target.PodName != "web-rs-pod01" {
			t.Fatalf("an exec ran on %s", target.PodName)
		}
	}
}

// replicaResolver serves two replicas of one service; a bare service id
// takes the first live one, and a stopped instance is gone.
type replicaResolver struct {
	mu   sync.Mutex
	live map[string]bool
}

func (r *replicaResolver) stop(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.live[id] = false
}

func (r *replicaResolver) ResolveSSHSession(_ context.Context, username string) (apps.SSHInstanceTarget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, pod := range []string{"pod01", "pod02"} {
		id := serviceUser + "-" + pod
		if (username == id || username == serviceUser) && r.live[id] {
			return apps.SSHInstanceTarget{
				ID: id, ServiceID: serviceUser, OwnerID: "tea-workspace", Namespace: "default",
				PodName: "web-rs-" + pod, Container: core.AppContainer,
			}, nil
		}
	}
	return apps.SSHInstanceTarget{}, fmt.Errorf("instance gone: %w", core.ErrNotFound)
}

// Each forward is logged once with the service, the instance, the key, the
// destination, the bytes each way and the duration, and counted, never with a
// byte of what it carried.
func TestForwardIsLoggedAndCountedWithoutItsContent(t *testing.T) {
	logged := captureLog(t)
	registry := prometheus.NewRegistry()
	executor := newRelayExecutor()
	client, clientSigner := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, func(s *Server) {
		s.Metrics = sshgateway.NewMetrics(registry)
	})
	destination := echoServer(t)
	conn, err := client.Dial("tcp", destination)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, conn, "secret-payload") // 15 bytes in, 21 out
	_ = conn.Close()
	waitFor(t, func() bool { return strings.Contains(logged.String(), "forward ended") })

	out := logged.String()
	for _, want := range []string{
		"service=srv-abcdeabcdeabcdeabcde", "instance=srv-abcdeabcdeabcdeabcde-pod01",
		"key=" + ssh.FingerprintSHA256(clientSigner.PublicKey()), fmt.Sprintf("destination=%q", destination),
		"bytes_in=15", "bytes_out=21", "duration=",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q lacks %q", out, want)
		}
	}
	if strings.Contains(out, "secret-payload") {
		t.Fatalf("the log carries forwarded content: %q", out)
	}
	for direction, want := range map[string]float64{"to_instance": 15, "from_instance": 21} {
		if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_forwarded_bytes_total", map[string]string{"direction": direction}); got != want {
			t.Errorf("forwarded_bytes_total{direction=%q} = %v, want %v", direction, got, want)
		}
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_forwarded_channels_total", map[string]string{"result": sshgateway.ForwardOpened}); got != 1 {
		t.Errorf("forwarded_channels_total{result=opened} = %v, want 1", got)
	}
}

// Forwarding is a service instance's: an agent-session sandbox stays without
// it (w1/145), on its multi-channel path and with that path off alike.
func TestSandboxConnectionsStillRefuseForwarding(t *testing.T) {
	for name, maxChannels := range map[string]int{"multi-channel": 4, "single-channel": 0} {
		t.Run(name, func(t *testing.T) {
			executor := newRelayExecutor()
			clientSigner := signer(t)
			addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{Target: sandboxTarget()}, executor, clientSigner,
				func(s *Server) { s.MaxChannelsPerConn = maxChannels })
			defer stop()
			client, err := dialGateway(addr, "ags-abcdeabcdeabcdeabcde", clientSigner)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_, err = client.Dial("tcp", "127.0.0.1:5432")
			if open := openError(err); open == nil || open.Reason != ssh.UnknownChannelType {
				t.Fatalf("forward into a sandbox = %v, want unsupported", err)
			}
			if commands, _ := executor.execs(); len(commands) != 0 {
				t.Fatalf("a sandbox forward reached the exec: %q", commands)
			}
		})
	}
}

// relayRefusal maps how a relay that never connected ended to the client's
// reason and the metric's result.
func TestRelayRefusal(t *testing.T) {
	command := relayCommand(directTCPIP{Host: "db", Port: 5432})
	missing := fmt.Errorf(`exec: "%s": stat %s: no such file or directory`, appv1alpha1.SSHHelperPath, appv1alpha1.SSHHelperPath)
	for _, tc := range []struct {
		name           string
		code           int
		err            error
		stderr         string
		timedOut       bool
		reason, result string
	}{
		{"a refused dial", 1, nil, "Connection refused\n", false, "Connection refused", sshgateway.ForwardConnectFailed},
		{"an unknown name", 1, nil, "Name or service not known\n", false, "Name or service not known", sshgateway.ForwardConnectFailed},
		{"a reason with control characters", 1, nil, "evil\x1b[2Jtext\r\nsecond line", false, "evil[2Jtext", sshgateway.ForwardConnectFailed},
		{"a failure with no reason", 1, nil, "", false, "Connection failed", sshgateway.ForwardConnectFailed},
		{"no helper", 126, missing, "", false, relayHelperMissing, sshgateway.ForwardHelperMissing},
		{"an sftp-only helper", appv1alpha1.SSHHelperExitUsage, nil, "usage: ssh-helper sftp\n", false, relayHelperMissing, sshgateway.ForwardHelperMissing},
		{"an exec that failed otherwise", 126, errors.New("container not found"), "", false, "Connection failed", sshgateway.ForwardConnectFailed},
		{"an open that outlasted its bound", 126, context.Canceled, "", true, "Connection timed out", sshgateway.ForwardConnectFailed},
	} {
		reason, result := relayRefusal(command, tc.code, tc.err, tc.stderr, tc.timedOut)
		if reason != tc.reason || result != tc.result {
			t.Errorf("%s: refusal = %q, %q, want %q, %q", tc.name, reason, result, tc.reason, tc.result)
		}
	}
	if got := printableLine(strings.Repeat("x", 300), maxRelayReason); len(got) != maxRelayReason {
		t.Errorf("a long reason kept %d bytes, want %d", len(got), maxRelayReason)
	}
}

// A forward whose destination finished, or whose client closed it, ran on a
// live instance: it costs no check beyond the one that opened it. One the
// instance killed is checked at once (TestTunnelEndsWithItsInstance).
func TestForwardThatEndsCleanlyCostsNoExtraCheck(t *testing.T) {
	registry := prometheus.NewRegistry()
	executor := newRelayExecutor()
	client, _ := startForwardGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, func(s *Server) {
		s.Metrics = sshgateway.NewMetrics(registry)
		s.RevalidateInterval = time.Hour
	})
	destination := echoServer(t)
	for range 3 {
		conn, err := client.Dial("tcp", destination)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip(t, conn, "clean")
		_ = conn.Close()
		waitFor(t, func() bool { return executor.activeRelays() == 0 })
	}
	time.Sleep(50 * time.Millisecond)
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_channel_reauthorizations_total", map[string]string{"result": "accepted"}); got != 3 {
		t.Fatalf("reauthorizations = %v, want 3, one per forward opened", got)
	}
}
