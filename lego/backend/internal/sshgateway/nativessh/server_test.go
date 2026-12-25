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
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/crypto/ssh"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeConnMetadata struct {
	user string
}

func (m fakeConnMetadata) User() string        { return m.user }
func (fakeConnMetadata) SessionID() []byte     { return nil }
func (fakeConnMetadata) ClientVersion() []byte { return []byte("SSH-2.0-test") }
func (fakeConnMetadata) ServerVersion() []byte { return []byte("SSH-2.0-bex") }
func (fakeConnMetadata) RemoteAddr() net.Addr  { return fakeAddr("remote") }
func (fakeConnMetadata) LocalAddr() net.Addr   { return fakeAddr("local") }

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

func signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func rsaSigner(t *testing.T, algorithms ...string) ssh.Signer {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	base, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	algorithmSigner, ok := base.(ssh.AlgorithmSigner)
	if !ok {
		t.Fatal("RSA signer does not support selectable signature algorithms")
	}
	signer, err := ssh.NewSignerWithAlgorithms(algorithmSigner, algorithms)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func startGateway(t *testing.T, st *gatewaytest.FakeStore, resolver sshgateway.TargetResolver, executor sshgateway.Executor, clientSigner ssh.Signer) (string, context.CancelFunc) {
	return startGatewayConfigured(t, st, resolver, executor, clientSigner, nil)
}

func startGatewayConfigured(t *testing.T, st *gatewaytest.FakeStore, resolver sshgateway.TargetResolver, executor sshgateway.Executor, clientSigner ssh.Signer, configure func(*Server)) (string, context.CancelFunc) {
	t.Helper()
	st.Key = store.SSHKey{Subject: "user-1", Fingerprint: ssh.FingerprintSHA256(clientSigner.PublicKey())}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	server := &Server{Store: st, Apps: resolver, Executor: executor, Signer: signer(t), SessionTimeout: time.Minute}
	if configure != nil {
		configure(server)
	}
	go func() { _ = server.Serve(ctx, listener) }()
	return listener.Addr().String(), func() { cancel(); _ = listener.Close() }
}

func dialGateway(addr, username string, clientSigner ssh.Signer) (*ssh.Client, error) {
	return ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: username, Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
	})
}

func TestGatewayCryptographicPolicyRejectsLegacyRSASHA1(t *testing.T) {
	clientSigner := signer(t)
	config, err := (&Server{
		Store: &gatewaytest.FakeStore{Key: store.SSHKey{
			Subject: "user-1", Fingerprint: ssh.FingerprintSHA256(clientSigner.PublicKey()),
		}},
		Apps: &gatewaytest.FakeResolver{}, Executor: &gatewaytest.FakeExecutor{}, Signer: signer(t),
	}).config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	algorithms := make(map[string]bool, len(config.PublicKeyAuthAlgorithms))
	for _, algorithm := range config.PublicKeyAuthAlgorithms {
		algorithms[algorithm] = true
	}
	if algorithms[ssh.KeyAlgoRSA] {
		t.Fatal("legacy ssh-rsa/SHA-1 authentication must remain disabled")
	}
	for _, required := range []string{
		ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512,
		ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256,
	} {
		if !algorithms[required] {
			t.Fatalf("RSA SHA-2 algorithm %q is missing", required)
		}
	}
}

// TestGatewayKeyExchanges pins the offered list and connects with a client
// limited to each entry: x/crypto drops a name it does not implement without an
// error, so the list alone does not prove an exchange is offered.
func TestGatewayKeyExchanges(t *testing.T) {
	offered := []string{"mlkem768x25519-sha256", "curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256"}
	clientSigner := signer(t)
	var config *ssh.ServerConfig
	addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner, func(s *Server) {
		var err error
		if config, err = s.config(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	defer stop()
	if !slices.Equal(config.KeyExchanges, offered) {
		t.Fatalf("key exchanges = %v, want %v", config.KeyExchanges, offered)
	}
	for _, exchange := range offered {
		t.Run(exchange, func(t *testing.T) {
			client, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
				Config: ssh.Config{KeyExchanges: []string{exchange}},
				User:   "srv-abcdeabcdeabcdeabcde", Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
			})
			if err != nil {
				t.Fatalf("a client that offers only %s: %v", exchange, err)
			}
			_ = client.Close()
		})
	}
}

func TestGatewayAcceptsRSASHA2AndRejectsRSASHA1OnTheWire(t *testing.T) {
	for _, tc := range []struct {
		name      string
		algorithm string
		wantDial  bool
	}{
		{name: "RSA SHA-256", algorithm: ssh.KeyAlgoRSASHA256, wantDial: true},
		{name: "legacy RSA SHA-1", algorithm: ssh.KeyAlgoRSA, wantDial: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientSigner := rsaSigner(t, tc.algorithm)
			addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner)
			defer stop()
			client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
			if client != nil {
				_ = client.Close()
			}
			if tc.wantDial && err != nil {
				t.Fatalf("RSA SHA-2 authentication failed: %v", err)
			}
			if !tc.wantDial && err == nil {
				t.Fatal("legacy RSA SHA-1 authentication succeeded")
			}
		})
	}
}

func TestKeyDeletedDuringHandshakeIsRecheckedBeforeTargetAuthorization(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{Key: store.SSHKey{
		Subject: "user-1", Fingerprint: ssh.FingerprintSHA256(clientSigner.PublicKey()),
	}}
	resolver := &gatewaytest.FakeResolver{}
	config, err := (&Server{
		Store: st, Apps: resolver, Executor: &gatewaytest.FakeExecutor{}, Signer: signer(t),
	}).config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	metadata := fakeConnMetadata{user: "srv-abcdeabcdeabcdeabcde"}
	permissions, err := config.PublicKeyCallback(metadata, clientSigner.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	st.Missing = true // deletion races after the initial offer was accepted
	if _, err := config.VerifiedPublicKeyCallback(metadata, clientSigner.PublicKey(), permissions, ""); err == nil {
		t.Fatal("deleted key completed signature verification")
	}
	if resolver.Username != "" {
		t.Fatalf("deleted key reached target authorization for %q", resolver.Username)
	}
}

func TestAuthenticatedConnectionWithoutChannelTimesOutAndReleasesLimit(t *testing.T) {
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(
		t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner,
		func(server *Server) {
			server.SessionTimeout = 50 * time.Millisecond
			server.Limits = sshgateway.NewSessionLimiter(1, 0)
		},
	)
	defer stop()

	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- client.Wait() }()
	select {
	case <-waited:
	case <-time.After(time.Second):
		t.Fatal("authenticated connection without a channel outlived session timeout")
	}
	_ = client.Close()

	// The timed-out connection must release the global slot, not merely close
	// its socket while leaving capacity permanently consumed.
	second, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatalf("connection after idle timeout: %v", err)
	}
	_ = second.Close()
}

func TestGatewayPreAuthConnectionCapShedsExcessBeforeHandshake(t *testing.T) {
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(
		t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner,
		func(server *Server) {
			server.MaxPreAuthConns = 1
			server.HandshakeTimeout = 2 * time.Second
		},
	)
	defer stop()

	// Hold the single pre-auth slot with a silent connection that never sends its
	// SSH version string, so it stays inside the handshake until the deadline. An
	// admitted connection receives the server banner; wait for it so the slot is
	// provably held before the second dial.
	hog, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer hog.Close()
	_ = hog.SetReadDeadline(time.Now().Add(time.Second))
	banner := make([]byte, 4)
	if _, err := io.ReadFull(hog, banner); err != nil || string(banner) != "SSH-" {
		t.Fatalf("first connection was not admitted (banner=%q err=%v)", banner, err)
	}

	// A second connection must be shed immediately: accepted then closed with no
	// banner, because the only pre-auth slot is occupied. If the cap were absent,
	// the server would enter ssh.NewServerConn and write its banner here too.
	shed, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer shed.Close()
	_ = shed.SetReadDeadline(time.Now().Add(time.Second))
	n, err := shed.Read(make([]byte, 1))
	if err == nil {
		t.Fatalf("second connection read %d byte(s); expected an immediate close (was not shed)", n)
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		t.Fatal("second connection was held through the handshake window; pre-auth cap did not shed it")
	}
}

// R25-12 (w21/074): the pre-auth per-source cap counts an IPv6 client under its
// /64. The source comes from a PROXY header a trusted edge sends, so three
// addresses of one /64 share a cap of two and another /64 does not.
func TestGatewayPreAuthPerSourceCapCountsAnIPv6ClientOnItsSlash64(t *testing.T) {
	clientSigner := signer(t)
	addr, stop := startGatewayConfigured(
		t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner,
		func(server *Server) {
			server.MaxPreAuthConns = 64
			server.MaxPreAuthConnsPerSource = 2
			server.HandshakeTimeout = 2 * time.Second
			server.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
		},
	)
	defer stop()

	// dial opens a connection that claims src through a PROXY header and says
	// nothing else, so it stays in the handshake and holds its pre-auth slot.
	dial := func(src string) net.Conn {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if _, err := fmt.Fprintf(conn, "PROXY TCP6 %s 2001:db8::1 40000 22\r\n", src); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	admitted := func(conn net.Conn) bool {
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		banner := make([]byte, 4)
		_, err := io.ReadFull(conn, banner)
		return err == nil && string(banner) == "SSH-"
	}

	for _, src := range []string{"2001:db8:1:2::1", "2001:db8:1:2::2"} {
		if !admitted(dial(src)) {
			t.Fatalf("a connection under the cap from %s was not admitted", src)
		}
	}
	if admitted(dial("2001:db8:1:2:ffff::9")) {
		t.Fatal("a third address of the same /64 was admitted: rotating addresses dodges the pre-auth cap")
	}
	if !admitted(dial("2001:db8:1:3::1")) {
		t.Fatal("a different /64 was shed")
	}
}

func TestGatewayExecPropagatesIdentityOutputExitAndAudit(t *testing.T) {
	clientSigner := signer(t)
	st, resolver, executor := &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{Code: 7}
	addr, stop := startGateway(t, st, resolver, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	output, err := session.CombinedOutput("printf private-command")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 7 {
		t.Fatalf("exec error = %v, want SSH exit 7", err)
	}
	if string(output) != "inside-app\n" || resolver.Subject != "user-1" || resolver.Username != "srv-abcdeabcdeabcdeabcde-pod01" {
		t.Fatalf("output/identity/target = %q %q %q", output, resolver.Subject, resolver.Username)
	}
	if !slices.Equal(executor.Command, userShellCommand("exec", "printf private-command")) {
		t.Fatalf("exec command = %#v", executor.Command)
	}
	// The session ends when the client closes the transport (w6/096).
	_ = client.Close()
	waitEnded(t, st)
	started, ended := st.StartedSessions(), st.EndedSessions()
	if len(started) != 1 || started[0].Subject != "user-1" || started[0].ServiceID == "" || len(ended) != 1 {
		t.Fatalf("audit start/end = %+v / %+v", started, ended)
	}
	if started[0].Transport != store.SSHTransportSSH {
		t.Fatalf("audit transport = %q, want %q", started[0].Transport, store.SSHTransportSSH)
	}
}

// w6/096: a finished exec leaves the transport to the client. The server
// closing it first reset the connection at the edge proxy and dropped the
// tail of the output still in flight (1 MB arrived as 368 KB).
func TestGatewayWaitsForTheClientToCloseAfterExec(t *testing.T) {
	clientSigner := signer(t)
	st, resolver, executor := &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, st, resolver, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.CombinedOutput("true"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	// Still open: a second channel is refused by the single-session rule,
	// not lost to a closed transport.
	if _, err := client.NewSession(); err == nil || !strings.Contains(err.Error(), "only one session channel") {
		t.Fatalf("second channel after exec: %v, want the single-session refusal on a live transport", err)
	}
	if len(st.EndedSessions()) != 0 {
		t.Fatal("session audit ended before the client closed the transport")
	}
	_ = client.Close()
	waitEnded(t, st)
}

// waitEnded waits for the gateway to record one ended session.
func waitEnded(t *testing.T, st *gatewaytest.FakeStore) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(st.EndedSessions()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(st.EndedSessions()) != 1 {
		t.Fatal("session audit did not end once the client closed the transport")
	}
}

type alternatingResolver struct {
	bareCalls int
	targets   [2]apps.SSHInstanceTarget
}

func (r *alternatingResolver) ResolveSSHSession(_ context.Context, username string) (apps.SSHInstanceTarget, error) {
	for _, target := range r.targets {
		if username == target.ID {
			return target, nil
		}
	}
	target := r.targets[r.bareCalls%len(r.targets)]
	r.bareCalls++
	return target, nil
}

func TestGatewayAuditInstanceMatchesExecWithAlternatingResolver(t *testing.T) {
	clientSigner := signer(t)
	resolver := &alternatingResolver{targets: [2]apps.SSHInstanceTarget{
		{
			ID: "srv-abcdeabcdeabcdeabcde-pod01", ServiceID: "srv-abcdeabcdeabcdeabcde",
			OwnerID: "tea-workspace", Namespace: "default", PodName: "web-rs-pod01", Container: core.AppContainer,
		},
		{
			ID: "srv-abcdeabcdeabcdeabcde-pod02", ServiceID: "srv-abcdeabcdeabcdeabcde",
			OwnerID: "tea-workspace", Namespace: "default", PodName: "web-rs-pod02", Container: core.AppContainer,
		},
	}}
	st := &gatewaytest.FakeStore{}
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, st, resolver, executor, clientSigner)
	defer stop()

	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.CombinedOutput("true"); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()

	started := st.StartedSessions()
	if len(started) != 1 {
		t.Fatalf("started sessions = %+v, want one", started)
	}
	if started[0].InstanceID != executor.Target.ID || started[0].InstanceID != resolver.targets[0].ID {
		t.Fatalf("audit instance %q != exec instance %q (initial %q)", started[0].InstanceID, executor.Target.ID, resolver.targets[0].ID)
	}
	if resolver.bareCalls != 1 {
		t.Fatalf("bare service resolved %d times, want only auth-time selection", resolver.bareCalls)
	}
}

func TestGatewayPTYResizeAndShell(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde-pod01", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, _ := client.NewSession()
	if err := session.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	if err := session.WindowChange(40, 120); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
	if !executor.TTY || len(executor.Sizes) != 2 || executor.Sizes[0].Width != 80 || executor.Sizes[1].Width != 120 {
		t.Fatalf("tty/sizes = %v %+v", executor.TTY, executor.Sizes)
	}
}

func TestGatewayRejectsTerminalDimensionsThatWouldOverflowKubernetes(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.RequestPty("xterm", 24, 70000, ssh.TerminalModes{}); err == nil {
		t.Fatal("oversized PTY width was accepted")
	}
	if len(executor.Command) != 0 {
		t.Fatalf("oversized PTY reached executor: %#v", executor.Command)
	}
}

// `ssh -tt srv-… 'echo ok' </dev/null` has no local terminal, so its pty-req
// is 0×0. OpenSSH's sshd accepts it and runs the command on a 0×0 terminal
// (w4/768); the gateway runs it on a terminal, and a 0 size, from the pty-req
// or a later window-change, never reaches Kubernetes.
func TestGatewayRunsZeroSizePTYFromClientWithNoTerminal(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.RequestPty("xterm-256color", 0, 0, ssh.TerminalModes{}); err != nil {
		t.Fatalf("0×0 PTY refused: %v", err)
	}
	var stdout strings.Builder
	session.Stdout = &stdout
	if err := session.Start("echo ok"); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{0, 0}, {24, 0}, {24, 80}, {40, 120}} {
		if err := session.WindowChange(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
	if !executor.TTY || stdout.String() != "inside-app\n" {
		t.Fatalf("tty/output = %v %q, want a terminal session's output", executor.TTY, stdout.String())
	}
	want := []remotecommand.TerminalSize{{Width: 80, Height: 24}, {Width: 120, Height: 40}}
	if !slices.Equal(executor.Sizes, want) {
		t.Fatalf("sizes = %+v, want %+v: a 0 dimension must not reach Kubernetes", executor.Sizes, want)
	}
}

// stdinEOFExecutor reports whether the program's stdin reached EOF while it
// ran: "stdin closed" when it did, "ok" when the program finished first.
type stdinEOFExecutor struct{}

func (stdinEOFExecutor) Execute(ctx context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, _ io.Writer) (int, error) {
	closed := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, stdin)
		close(closed)
	}()
	select {
	case <-closed:
		_, _ = io.WriteString(stdout, "stdin closed\n")
	case <-time.After(200 * time.Millisecond):
		_, _ = io.WriteString(stdout, "ok\n")
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	return 0, nil
}

// `ssh -tt srv-… 'echo ok' </dev/null` sends EOF as soon as the command
// starts. OpenSSH's sshd never passes it to a program on a terminal, and a
// Kubernetes exec on a terminal loses the program's output once its stdin
// closes, so the gateway holds a terminal session's stdin open (w4/768). A
// session without a terminal still passes EOF on, as sshd's pipes do.
func TestGatewayHoldsTerminalStdinOpenAfterClientEOF(t *testing.T) {
	clientSigner := signer(t)
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, stdinEOFExecutor{}, clientSigner)
	defer stop()
	for name, tc := range map[string]struct {
		tty  bool
		want string
	}{
		"terminal":    {true, "ok\n"},
		"no terminal": {false, "stdin closed\n"},
	} {
		t.Run(name, func(t *testing.T) {
			client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			session, err := client.NewSession()
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if tc.tty {
				if err := session.RequestPty("xterm", 0, 0, ssh.TerminalModes{}); err != nil {
					t.Fatal(err)
				}
			}
			session.Stdin = strings.NewReader("")
			output, err := session.Output("echo ok")
			if err != nil {
				t.Fatal(err)
			}
			if string(output) != tc.want {
				t.Fatalf("output = %q, want %q", output, tc.want)
			}
		})
	}
}

func TestTerminalSize(t *testing.T) {
	for _, tc := range []struct {
		columns, rows uint32
		want          *remotecommand.TerminalSize
		ok            bool
	}{
		{0, 0, nil, true},
		{80, 0, nil, true},
		{0, 24, nil, true},
		{80, 24, &remotecommand.TerminalSize{Width: 80, Height: 24}, true},
		{65535, 65535, &remotecommand.TerminalSize{Width: 65535, Height: 65535}, true},
		{65536, 24, nil, false},
		{80, 65536, nil, false},
		{0, 65536, nil, false},
	} {
		got, ok := terminalSize(tc.columns, tc.rows)
		if ok != tc.ok || (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("terminalSize(%d, %d) = %+v, %v; want %+v, %v", tc.columns, tc.rows, got, ok, tc.want, tc.ok)
		}
	}
}

func TestGatewayShelllessImageReturnsBoundedExit126(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{Err: errors.New("container exec failed: executable file not found")}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	output, err := session.CombinedOutput("true")
	var exitErr *ssh.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitStatus() != 126 {
		t.Fatalf("shellless exec error = %v, want SSH exit 126", err)
	}
	if got := string(output); got != "unable to start /bin/sh in this image\n" {
		t.Fatalf("shellless output = %q", got)
	}
}

func TestGatewayRejectsDeletedKeyAndForbiddenTarget(t *testing.T) {
	clientSigner := signer(t)
	for name, tc := range map[string]struct {
		st       *gatewaytest.FakeStore
		resolver *gatewaytest.FakeResolver
	}{
		"deleted key": {&gatewaytest.FakeStore{Missing: true}, &gatewaytest.FakeResolver{}},
		"forbidden":   {&gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{Err: core.ErrForbidden}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, stop := startGateway(t, tc.st, tc.resolver, &gatewaytest.FakeExecutor{}, clientSigner)
			defer stop()
			if client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner); err == nil {
				client.Close()
				t.Fatal("authentication unexpectedly succeeded")
			}
		})
	}
	// Forwarding (direct-tcpip, w6/m997) and what stays refused: forward_test.go.
}

func TestGatewayRejectsUnsupportedRequestsBeforeExec(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Setenv("SHOULD_NOT_REACH_APP", "secret"); err == nil {
		t.Fatal("environment request unexpectedly accepted")
	}
	if err := session.RequestSubsystem("netconf"); err == nil {
		t.Fatal("a subsystem other than sftp unexpectedly accepted")
	}
	output, err := session.CombinedOutput("true")
	if err != nil || string(output) != "inside-app\n" {
		t.Fatalf("valid exec after rejected requests = %q, %v", output, err)
	}
	if !slices.Equal(executor.Command, userShellCommand("exec", "true")) {
		t.Fatalf("executor received unexpected command: %#v", executor.Command)
	}
}

func TestSCPCommandClassifierDoesNotBlockOrdinaryShellCommands(t *testing.T) {
	for _, command := range []string{
		"echo scp -t /tmp",
		"scp --help",
		"my-scp -t /tmp",
		"scp /tmp/a /tmp/b",
		// An option's value is not a mode flag, however it is spelled: the
		// attached and separate forms of one invocation must agree (w4/768
		// follow-up). Before the option-argument fix the attached form was
		// refused while the separate form ran.
		"scp -oBatchMode=yes /tmp/a host:/tmp/b",
		"scp -o BatchMode=yes /tmp/a host:/tmp/b",
		"scp -oStrictHostKeyChecking=no -r src/ host:dst/",
		"scp -o StrictHostKeyChecking=no -r src/ host:dst/",
		"scp -c aes256-gcm /tmp/a host:/tmp/b",
		"scp -P 2222 /tmp/a host:/tmp/b",
		"scp -i ~/.ssh/id_ed25519 /tmp/a host:/tmp/b",
	} {
		if isSCPProtocolCommand(command) {
			t.Fatalf("ordinary command %q classified as SCP protocol", command)
		}
	}
}

// The classifier parses scp's options the way getopt does: a single-letter
// mode flag (-t sink, -f source) is protocol wherever it stands among the
// leading options, while an option that takes an argument (-c -D -F -i -J
// -l -o -P -S) consumes its value attached or separate, so a t or f inside
// that value never counts.
func TestSCPCommandClassifierParsesOptionArguments(t *testing.T) {
	// Every single-letter flag is protocol exactly for the two mode flags.
	for r := 'a'; r <= 'z'; r++ {
		command := "scp -" + string(r) + " /tmp/a host:/tmp/b"
		if got := isSCPProtocolCommand(command); got != (r == 't' || r == 'f') {
			t.Errorf("isSCPProtocolCommand(%q) = %v, want %v", command, got, r == 't' || r == 'f')
		}
	}
	// A mode flag clustered with booleans is still protocol (`scp -vt` is a
	// verbose sink), while an argument-taking flag consumes its attached
	// value (`-ct` names cipher "t", it is not sink mode).
	if !isSCPProtocolCommand("scp -vt /tmp/file") {
		t.Error(`isSCPProtocolCommand("scp -vt /tmp/file") = false, want true`)
	}
	if isSCPProtocolCommand("scp -ct /tmp/a host:/tmp/b") {
		t.Error(`isSCPProtocolCommand("scp -ct /tmp/a host:/tmp/b") = true, want false`)
	}
	// Attached and separate spellings of an option argument agree, and a
	// separate argument is consumed even when it starts with a dash.
	for _, flag := range []string{"c", "F", "i", "l", "o", "P", "S"} {
		for _, command := range []string{
			"scp -" + flag + "value /tmp/a host:/tmp/b",
			"scp -" + flag + " value /tmp/a host:/tmp/b",
		} {
			if isSCPProtocolCommand(command) {
				t.Errorf("ordinary command %q classified as SCP protocol", command)
			}
		}
	}
	if isSCPProtocolCommand("scp -o -t /tmp/a host:/tmp/b") {
		t.Error(`isSCPProtocolCommand("scp -o -t /tmp/a host:/tmp/b") = true, want false (the -t is -o's value)`)
	}
	// Boolean flags clustered before an argument-taking flag follow the same
	// getopt rule: the argument-taking flag consumes the rest of the cluster
	// or the next field.
	for _, command := range []string{
		"scp -voBatchMode=yes /tmp/a host:/tmp/b",
		"scp -ro -t /tmp/a host:/tmp/b",
		"scp -vct /tmp/a host:/tmp/b",
		"scp -vc -t /tmp/a host:/tmp/b",
		"scp -Xbuffer=65536 /tmp/a host:/tmp/b",
	} {
		if isSCPProtocolCommand(command) {
			t.Errorf("ordinary clustered command %q classified as SCP protocol", command)
		}
	}
}

// An ordinary scp invocation with automation options reaches the executor
// through the real session path — the refusal gate must not stop it.
func TestGatewayRunsOrdinarySCPWithOptions(t *testing.T) {
	const command = "scp -oBatchMode=yes /tmp/a host:/tmp/b"
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Run(command); err != nil {
		t.Fatalf("ordinary scp command unexpectedly refused: %v", err)
	}
	if !slices.Equal(executor.Command, userShellCommand("exec", command)) {
		t.Fatalf("executor received unexpected command: %#v", executor.Command)
	}
}

func TestGatewayRejectsAdditionalSessionWhileFirstIsRunning(t *testing.T) {
	clientSigner := signer(t)
	executor := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
	addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, executor, clientSigner)
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	first, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start("hold"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-executor.Started:
	case <-time.After(time.Second):
		t.Fatal("first exec did not start")
	}
	secondResult := make(chan error, 1)
	go func() {
		second, err := client.NewSession()
		if second != nil {
			_ = second.Close()
		}
		secondResult <- err
	}()
	select {
	case err := <-secondResult:
		if err == nil {
			t.Fatal("second session channel unexpectedly accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("second session channel was queued instead of rejected")
	}
	_ = client.Close()
	select {
	case <-executor.Stopped:
	case <-time.After(time.Second):
		t.Fatal("closing the connection did not cancel the first exec")
	}
}

func TestGatewayCancelsExecOnTimeoutAndDisconnect(t *testing.T) {
	for _, tc := range []struct {
		name       string
		user       string
		target     apps.SSHInstanceTarget
		timeout    time.Duration
		disconnect bool
	}{
		// The cap still bounds an agent-session connection (ADR054 D6).
		{name: "agent session timeout", user: "ags-abcdeabcdeabcdeabcde", target: sandboxTarget(), timeout: 40 * time.Millisecond},
		{name: "client disconnect", user: "srv-abcdeabcdeabcdeabcde", timeout: time.Minute, disconnect: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientSigner := signer(t)
			executor := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
			addr, stop := startGatewayConfigured(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{Target: tc.target}, executor, clientSigner, func(server *Server) {
				server.SessionTimeout = tc.timeout
			})
			defer stop()
			client := startHeldExec(t, addr, tc.user, clientSigner, executor)
			if tc.disconnect {
				_ = client.Close()
			}
			select {
			case err := <-executor.Stopped:
				if err == nil {
					t.Fatal("executor stopped without context cancellation")
				}
			case <-time.After(time.Second):
				t.Fatal("executor was not cancelled")
			}
			_ = client.Close()
		})
	}
}

// startHeldExec opens a session on client and starts a command the blocking
// executor holds until its context ends.
func startHeldExec(t *testing.T, addr, user string, clientSigner ssh.Signer, executor *gatewaytest.FakeExecutor) *ssh.Client {
	t.Helper()
	client, err := dialGateway(addr, user, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return holdExec(t, client, executor)
}

func holdExec(t *testing.T, client *ssh.Client, executor *gatewaytest.FakeExecutor) *ssh.Client {
	t.Helper()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Start("hold"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-executor.Started:
	case <-time.After(time.Second):
		t.Fatal("exec did not start")
	}
	return client
}

// A service shell has no time limit, as on Render (w6/174): it runs past
// SessionTimeout, which bounds only the wait for it, and a client answering
// the gateway's keepalives keeps it. It ends when the client leaves.
//
// The test waits on the events it means, not on wall-clock margins (w6/402):
// the timeout passing, then keepalives the client answered and revalidation
// ticks the gateway ran after it. The gateway's clocks are set wide enough
// that a loaded host's scheduling cannot decide the result: an answer gets
// keepaliveMisses intervals to arrive, and the first channel sessionTimeout.
func TestServiceShellOutlivesTheSessionTimeout(t *testing.T) {
	const sessionTimeout = 100 * time.Millisecond
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	registry := prometheus.NewRegistry()
	executor := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
	addr, stop := startGatewayConfigured(t, st, &gatewaytest.FakeResolver{}, executor, clientSigner, func(server *Server) {
		server.Metrics = sshgateway.NewMetrics(registry)
		server.SessionTimeout = sessionTimeout
		server.KeepaliveInterval = 100 * time.Millisecond
		server.RevalidateInterval = 10 * time.Millisecond
	})
	defer stop()
	client, keepalives := dialAnsweringKeepalives(t, addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	holdExec(t, client, executor)
	revalidations := func() float64 {
		return gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_channel_reauthorizations_total", map[string]string{"result": "accepted"})
	}

	// The gateway set the session's deadline before it started the exec, so
	// the deadline has passed once sessionTimeout has from here. Past it, the
	// gateway asks the client twice more and revalidates twice more while the
	// shell runs: it asks again only once the client answered, so its second
	// ask means the first was answered after the deadline.
	timedOut := time.After(sessionTimeout)
	past, asked, revalidated := false, int64(0), float64(0)
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	giveUp := time.After(10 * time.Second)
	for !past || keepalives.Load() < asked+2 || revalidations() < revalidated+2 {
		select {
		case err := <-executor.Stopped:
			t.Fatalf("the service shell ended (%v), want it running past the session timeout", err)
		case <-timedOut:
			past, asked, revalidated = true, keepalives.Load(), revalidations()
		case <-poll.C:
		case <-giveUp:
			t.Fatalf("past the session timeout the gateway asked %d keepalives and ran %v revalidations, want 2 of each",
				keepalives.Load()-asked, revalidations()-revalidated)
		}
	}
	if ended := st.EndedSessions(); len(ended) != 0 {
		t.Fatalf("session audit ended = %v while the shell runs", ended)
	}

	_ = client.Close()
	select {
	case <-executor.Stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the connection did not end the shell")
	}
}

// dialAnsweringKeepalives connects as user with a client that answers the
// gateway's keepalives with a failure, as OpenSSH does, and counts the ones
// it was asked.
func dialAnsweringKeepalives(t *testing.T, addr, user string, clientSigner ssh.Signer) (*ssh.Client, *atomic.Int64) {
	t.Helper()
	raw, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn, channels, requests, err := ssh.NewClientConn(raw, addr, &ssh.ClientConfig{
		User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
	})
	if err != nil {
		_ = raw.Close()
		t.Fatal(err)
	}
	var asked atomic.Int64
	go func() {
		for request := range requests {
			if request.Type == keepaliveRequest {
				asked.Add(1)
			}
			if request.WantReply {
				_ = request.Reply(false, nil)
			}
		}
	}()
	client := ssh.NewClient(conn, channels, nil)
	t.Cleanup(func() { _ = client.Close() })
	return client, &asked
}

// A client that stops answering the gateway's keepalives (one that vanished
// without closing its connection) loses its connection, its shell and its
// session slot, though a service shell has no time limit (w6/174).
func TestKeepaliveClosesAConnectionWhoseClientStoppedAnswering(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	executor := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
	addr, stop := startGatewayConfigured(t, st, &gatewaytest.FakeResolver{}, executor, clientSigner, func(server *Server) {
		server.KeepaliveInterval = 20 * time.Millisecond
		server.Limits = sshgateway.NewSessionLimiter(1, 0)
	})
	defer stop()

	raw, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn, channels, _, err := ssh.NewClientConn(raw, addr, &ssh.ClientConfig{
		User: "srv-abcdeabcdeabcdeabcde", Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	// nil requests: the client never reads, so never answers, the gateway's
	// keepalives, as one that went away would not.
	silent := ssh.NewClient(conn, channels, nil)
	defer silent.Close()
	holdExec(t, silent, executor)

	select {
	case <-executor.Stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the shell of a client that stopped answering kept running")
	}
	waitFor(t, func() bool { return len(st.EndedSessions()) == 1 })

	// The only slot is free again: a client that answers opens a channel,
	// which a connection over the session limit never gets to.
	waitFor(t, func() bool {
		again, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
		if err != nil {
			return false
		}
		defer again.Close()
		session, err := again.NewSession()
		if err != nil {
			return false
		}
		_ = session.Close()
		return true
	})
}

// TestServeConnHonorsPROXYHeaderFromTrustedPeer proves w4/029.md #10's fix: a
// PROXY v1 header from a peer inside TrustedProxies (standing in for
// Traefik's ssh entrypoint forwarding a real client via
// lego/operator/config/ssh/ingressroutetcp.yaml's proxyProtocol) makes the
// session audit record the ORIGINAL client, not the immediate TCP peer.
func TestServeConnHonorsPROXYHeaderFromTrustedPeer(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	addr, stop := startGatewayConfigured(t, st, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner, func(server *Server) {
		server.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	})
	defer stop()

	raw, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Write([]byte("PROXY TCP4 203.0.113.9 127.0.0.1 49152 22\r\n")); err != nil {
		t.Fatal(err)
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(raw, addr, &ssh.ClientConfig{
		User: "srv-abcdeabcdeabcdeabcde", Auth: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	_ = session.Close()

	time.Sleep(20 * time.Millisecond)
	started := st.StartedSessions()
	if len(started) != 1 || !strings.HasPrefix(started[0].RemoteAddress, "203.0.113.9:") {
		t.Fatalf("started sessions = %+v, want RemoteAddress from the PROXY header", started)
	}
}

// TestServeConnKeepsImmediatePeerWithoutTrustedProxies proves the default
// (unconfigured TrustedProxies) behavior is unchanged: a raw PROXY-shaped
// prefix is treated as opaque SSH banner bytes, not parsed, so the connection
// fails exactly as it would against any pre-proxyproto gateway.
func TestServeConnKeepsImmediatePeerWithoutTrustedProxies(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	addr, stop := startGateway(t, st, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner)
	defer stop()

	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	_ = session.Close()

	time.Sleep(20 * time.Millisecond)
	started := st.StartedSessions()
	if len(started) != 1 || strings.HasPrefix(started[0].RemoteAddress, "203.0.113.9:") {
		t.Fatalf("started sessions = %+v, want the immediate 127.0.0.1 peer", started)
	}
	if !strings.HasPrefix(started[0].RemoteAddress, "127.0.0.1:") {
		t.Fatalf("started sessions = %+v, want the immediate 127.0.0.1 peer", started)
	}
}
