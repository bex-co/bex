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
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w1/310: a client leaves as soon as it reads its program's exit status, so
// the gateway can learn that the connection is gone before it takes the
// session's own end. The session's end decides the result either way.

// heldExecutor is a program that runs until release closes, whatever its
// context says, and then exits 0. ctxDone closes when its context ends.
type heldExecutor struct {
	started, ctxDone, release chan struct{}
}

func newHeldExecutor() *heldExecutor {
	return &heldExecutor{started: make(chan struct{}), ctxDone: make(chan struct{}), release: make(chan struct{})}
}

func (e *heldExecutor) Execute(ctx context.Context, _ apps.SSHInstanceTarget, _ []string, _ bool, _ remotecommand.TerminalSizeQueue, _ io.Reader, _, _ io.Writer) (int, error) {
	close(e.started)
	go func() {
		<-ctx.Done()
		close(e.ctxDone)
	}()
	<-e.release
	return 0, nil
}

// servedService is serveService over one real session channel, with the
// connection's channel stream in the test's hands: closing channels is the
// client leaving, at the moment the test picks.
type servedService struct {
	channels chan ssh.NewChannel
	result   chan string
}

func serveOneSession(t *testing.T, server *Server) *servedService {
	t.Helper()
	clientSigner := signer(t)
	fingerprint := ssh.FingerprintSHA256(clientSigner.PublicKey())
	server.Store = &gatewaytest.FakeStore{Key: store.SSHKey{Subject: "user-1", Fingerprint: fingerprint}}
	server.Signer = signer(t)
	server.defaults()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	sessions := make(chan ssh.NewChannel, 1)
	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		config := &ssh.ServerConfig{NoClientAuth: true}
		config.AddHostKey(server.Signer)
		_, channels, requests, err := ssh.NewServerConn(raw, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for channel := range channels {
			sessions <- channel
		}
	}()
	client, err := dialGateway(listener.Addr().String(), "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	served := &servedService{channels: make(chan ssh.NewChannel, 2), result: make(chan string, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		result, _ := server.serveService(ctx, ctx, served.channels, "user-1", fingerprint, "srv-abcdeabcdeabcdeabcde", &connectionTarget{}, true)
		served.result <- result
	}()
	go func() {
		select {
		case channel := <-sessions:
			served.channels <- channel
		case <-ctx.Done():
		}
	}()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Start("true"); err != nil {
		t.Fatal(err)
	}
	return served
}

func (s *servedService) wantResult(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-s.result:
		if got != want {
			t.Fatalf("session result = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the connection did not end once its client left")
	}
}

func receive(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestClientLeavingBeforeTheGatewaySeesACleanExitReadsCompleted(t *testing.T) {
	exec := newHeldExecutor()
	served := serveOneSession(t, &Server{Apps: &gatewaytest.FakeResolver{}, Executor: exec, RevalidateInterval: -1})
	receive(t, exec.started, "the program to start")

	close(served.channels)
	// The gateway took the departure: it stopped the program's context.
	receive(t, exec.ctxDone, "the gateway to see the client leave")
	close(exec.release)
	served.wantResult(t, "completed")
}

func TestClientLeavingMidProgramReadsFailed(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	exec := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1)}
	addr, stop := startGateway(t, st, &gatewaytest.FakeResolver{}, exec, clientSigner)
	defer stop()
	sh := openShell(t, addr, clientSigner)
	receive(t, exec.Started, "the program to start")

	_ = sh.client.Close()
	waitEndedWith(t, st, "failed")
}

// A client that leaves without a request ran nothing, so nothing completed.
// Closing only the unused channel keeps the connection, as any ended session
// does, and the result is the same whichever the gateway sees first.
func TestClientLeavingBeforeAnyRequestReadsFailed(t *testing.T) {
	for name, closeChannelFirst := range map[string]bool{"disconnects": false, "closes the channel, then disconnects": true} {
		t.Run(name, func(t *testing.T) {
			clientSigner := signer(t)
			st := &gatewaytest.FakeStore{}
			addr, stop := startGateway(t, st, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner)
			defer stop()
			client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			channel, requests, err := client.OpenChannel("session", nil)
			if err != nil {
				t.Fatal(err)
			}
			if closeChannelFirst {
				_ = channel.Close()
				for range requests { // ends once the gateway closed its side
				}
				time.Sleep(50 * time.Millisecond)
				if _, err := client.NewSession(); err == nil || !strings.Contains(err.Error(), "only one session channel") {
					t.Fatalf("second channel after an unused one: %v, want the single-session refusal on a live transport", err)
				}
			}
			_ = client.Close()
			waitEndedWith(t, st, "failed")
		})
	}
}

// busyChannel keeps the gateway's loop in Reject until until closes, so what
// happens meanwhile is all waiting when the loop looks again.
type busyChannel struct {
	until <-chan struct{}
}

func (busyChannel) Accept() (ssh.Channel, <-chan *ssh.Request, error) { panic("not accepted") }
func (busyChannel) ChannelType() string                               { return "x11" }
func (busyChannel) ExtraData() []byte                                 { return nil }
func (c busyChannel) Reject(ssh.RejectionReason, string) error {
	<-c.until
	return nil
}

// The gateway finds the revocation and the departure together and picks one at
// random, so several rounds cover both.
func TestClientLeavingARevokedSessionReadsRevoked(t *testing.T) {
	for range 12 {
		exec := newHeldExecutor()
		resolver := &gatewaytest.FakeResolver{}
		served := serveOneSession(t, &Server{Apps: resolver, Executor: exec, RevalidateInterval: 5 * time.Millisecond})
		receive(t, exec.started, "the program to start")

		served.channels <- busyChannel{until: exec.ctxDone}
		close(served.channels)
		resolver.SetFlip(core.ErrForbidden)
		receive(t, exec.ctxDone, "the revocation")
		close(exec.release)
		served.wantResult(t, "revoked")
	}
}
