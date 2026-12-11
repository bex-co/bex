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

package sshhelper

import (
	"bufio"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The helper repeats the gateway's relay constants so it does not link the
// API types; they must stay equal, or every forward is refused.
func TestRelayProtocolMatchesTheGateway(t *testing.T) {
	if RelayReady != appv1alpha1.SSHHelperRelayReady || ExitUsage != appv1alpha1.SSHHelperExitUsage {
		t.Fatalf("helper relay protocol (%#x, exit %d) differs from the gateway's (%#x, exit %d)",
			RelayReady, ExitUsage, appv1alpha1.SSHHelperRelayReady, appv1alpha1.SSHHelperExitUsage)
	}
}

// listen starts a TCP server on 127.0.0.1 that serves each connection with
// serve, and returns its host and port.
func listen(t *testing.T, serve func(net.Conn)) (string, string) {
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
			go serve(conn)
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	return host, port
}

// A relay carries bytes both ways: the client's request reaches the
// destination, its answer comes back after the ready byte, and the client's
// end of input reaches the destination as a half-close, so a server that
// answers once its request ended still answers. Relay returns once the
// destination has finished.
func TestRelayCopiesBothWaysAndPassesTheClientsEOFOn(t *testing.T) {
	host, port := listen(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		request, _ := io.ReadAll(conn) // until the client's half-close
		_, _ = conn.Write(append([]byte("got "), request...))
	})
	conn, err := Dial(host, port)
	if err != nil {
		t.Fatal(err)
	}
	in, toRelay := io.Pipe()
	fromRelay, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- Relay(conn, in, out)
		_ = out.Close()
	}()

	reader := bufio.NewReader(fromRelay)
	if b, err := reader.ReadByte(); err != nil || b != RelayReady {
		t.Fatalf("first byte = %#x, %v, want the ready byte", b, err)
	}
	if _, err := io.WriteString(toRelay, "ping"); err != nil {
		t.Fatal(err)
	}
	_ = toRelay.Close()
	answer, err := io.ReadAll(reader)
	if err != nil || string(answer) != "got ping" {
		t.Fatalf("answer = %q, %v, want %q", answer, err, "got ping")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Relay = %v, want nil once the destination finished", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Relay did not return after the destination closed")
	}
}

// A destination that closes first ends the relay even while the client keeps
// its input open: its answer is complete.
func TestRelayEndsWhenTheDestinationCloses(t *testing.T) {
	host, port := listen(t, func(conn net.Conn) {
		_, _ = io.WriteString(conn, "bye")
		_ = conn.Close()
	})
	conn, err := Dial(host, port)
	if err != nil {
		t.Fatal(err)
	}
	in, client := io.Pipe() // the client stays connected until the test ends
	t.Cleanup(func() { _ = client.Close() })
	fromRelay, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- Relay(conn, in, out)
		_ = out.Close()
	}()
	got, err := io.ReadAll(fromRelay)
	if err != nil || string(got) != string(RelayReady)+"bye" {
		t.Fatalf("stdout = %q, %v", got, err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Relay = %v, want nil once the destination closed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Relay outlived its destination")
	}
}

// A dial that fails says why in sshd's words, which the gateway hands the
// SSH client as the channel's open-failure reason.
func TestDialReportsWhyItFailed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(l.Addr().String())
	_ = l.Close() // nothing listens there now
	if _, err := Dial(host, port); err == nil || DialReason(err) != "Connection refused" {
		t.Fatalf("dial a closed port = %v (%q), want Connection refused", err, DialReason(err))
	}
	if _, err := Dial("no-such-host.invalid", "80"); err == nil || DialReason(err) != "Name or service not known" {
		t.Fatalf("dial an unknown name = %v (%q), want Name or service not known", err, DialReason(err))
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&net.OpError{Op: "dial", Err: &timeoutError{}}, "Connection timed out"},
		{&net.DNSError{Err: "server misbehaving", IsTemporary: true}, "Temporary failure in name resolution"},
		{errors.New("something else"), "Connection failed"},
	} {
		if got := DialReason(tc.err); got != tc.want {
			t.Errorf("DialReason(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }
