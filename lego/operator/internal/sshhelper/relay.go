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
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
	"time"
)

// The relay's side of the gateway's protocol, v1alpha1.SSHHelperRelayReady
// and v1alpha1.SSHHelperExitUsage (w6/m997). They are repeated here because
// the helper stays a small static binary that does not link the API types;
// TestRelayProtocolMatchesTheGateway keeps the two in step.
const RelayReady byte = 0x06

// ExitUsage is the exit status for arguments the helper does not know.
const ExitUsage = 2

// DialTimeout bounds how long a relay waits for its destination to answer.
// sshd waits for the kernel's connect timeout, about two minutes on Linux;
// the gateway holds the client's channel open while this runs, so a forward
// to an address nothing answers fails sooner, with the same reason.
const DialTimeout = 10 * time.Second

// Dial opens the TCP connection a `direct-tcpip` channel asks for, from inside
// the instance, as sshd's connect for `ssh -L` does: it reaches exactly what
// the instance itself reaches, its own ports, the workspace's private services
// and the internet, under the instance's network policy.
func Dial(host, port string) (net.Conn, error) {
	return net.DialTimeout("tcp", net.JoinHostPort(host, port), DialTimeout)
}

// DialReason is the reason a failed Dial gives the SSH client, in the words
// sshd's open failure carries for the same failure (strerror, or
// getaddrinfo's message for a name), so `ssh -L` prints `connect failed:
// Connection refused` as it would against sshd.
func DialReason(err error) string {
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "Name or service not known"
	case errors.As(err, &dns):
		return "Temporary failure in name resolution"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "Connection timed out"
	}
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		text := errno.Error()
		return strings.ToUpper(text[:1]) + text[1:]
	}
	return "Connection failed"
}

// Relay copies bytes between conn and the gateway's stream: in is what the
// SSH client sends, and out is what it receives, starting with RelayReady.
// The client's end of input is passed on as a half-close, as sshd passes a
// channel EOF on, so a request-then-read client still gets its answer. Relay
// returns once the destination stops sending, which is when its answer is
// complete; the gateway then closes the channel.
func Relay(conn net.Conn, in io.Reader, out io.Writer) error {
	defer func() { _ = conn.Close() }()
	if _, err := out.Write([]byte{RelayReady}); err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(conn, in)
		if half, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
	}()
	_, err := io.Copy(out, conn)
	return err
}
