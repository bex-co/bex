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
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Local forwarding into a running service (w6/m997): `ssh -L` and
// `render ssh … -- -L`, the example in render.com/docs/cli-reference § ssh,
// open a `direct-tcpip` channel for every connection to the forwarded local
// port. The gateway execs bex's ssh-helper as `relay HOST PORT` in the
// instance's app container, which connects from inside the instance, so a
// forward reaches exactly what the instance itself reaches (its own ports,
// its workspace's private services) under the same network policy, as sshd's
// `AllowTcpForwarding yes` and `PermitOpen any` would from inside it.

// directTCPIP is a `direct-tcpip` channel's open payload (RFC 4254 § 7.2):
// where the client asks to connect, and where on its side the connection came
// from. golang.org/x/crypto/ssh exports no type for it.
type directTCPIP struct {
	Host       string
	Port       uint32
	OriginHost string
	OriginPort uint32
}

// maxForwardHost is the longest destination host a forward may name: a DNS
// name has at most 253 characters, and an IPv6 literal far fewer.
const maxForwardHost = 255

// parseDirectTCPIP reads a `direct-tcpip` open. ok is false for a payload
// that is not one, or that names no host, a host with anything but printable
// ASCII (a name or an address has nothing else), or a port TCP does not have.
func parseDirectTCPIP(payload []byte) (dest directTCPIP, ok bool) {
	if ssh.Unmarshal(payload, &dest) != nil || dest.Port == 0 || dest.Port > 65535 ||
		dest.Host == "" || len(dest.Host) > maxForwardHost {
		return directTCPIP{}, false
	}
	for i := 0; i < len(dest.Host); i++ {
		if dest.Host[i] <= ' ' || dest.Host[i] > '~' {
			return directTCPIP{}, false
		}
	}
	return dest, true
}

// address is the destination as host:port, an IPv6 literal bracketed.
func (d directTCPIP) address() string {
	return net.JoinHostPort(d.Host, strconv.FormatUint(uint64(d.Port), 10))
}

// relayCommand is the helper's argv for dest: exec'd directly, with no shell,
// so the destination is two argv values and never shell text.
func relayCommand(dest directTCPIP) []string {
	return []string{appv1alpha1.SSHHelperPath, "relay", dest.Host, strconv.FormatUint(uint64(dest.Port), 10)}
}

// relayOpenTimeout bounds how long a channel open waits for its relay to
// connect: the pods/exec start plus the helper's own dial timeout (10 s).
const relayOpenTimeout = 30 * time.Second

// relayHelperMissing is the open-failure reason a forward to an instance
// started before its service carried the relay gets: the fix, not a bare
// refusal, as file transfer's helperMissing says.
const relayHelperMissing = "this instance runs a release from before port forwarding; redeploy the service to forward ports"

// maxRelayReason bounds the helper's reason the client is shown.
const maxRelayReason = 200

// relayRefusal is the reason a relay that never connected refuses its channel
// with: the helper's own line for a dial it reported (sshd's words, such as
// "Connection refused"), the redeploy message where the instance has no relay
// (no helper, or w6/m996's sftp-only one, which exits with its usage status),
// and "Connection timed out" when the open outlasted relayOpenTimeout.
func relayRefusal(command []string, code int, err error, stderr string, timedOut bool) (reason, result string) {
	switch {
	case timedOut:
		return "Connection timed out", sshgateway.ForwardConnectFailed
	case err != nil && helperNotFound(command, err),
		err == nil && code == appv1alpha1.SSHHelperExitUsage:
		return relayHelperMissing, sshgateway.ForwardHelperMissing
	case err == nil && code != 0:
		if line := printableLine(stderr, maxRelayReason); line != "" {
			return line, sshgateway.ForwardConnectFailed
		}
	}
	return "Connection failed", sshgateway.ForwardConnectFailed
}

// printableLine is text's first line, trimmed, with everything but printable
// ASCII dropped and at most limit bytes kept: what reaches an SSH client's
// terminal from inside an instance is plain text.
func printableLine(text string, limit int) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return -1
		}
		return r
	}, line)
	line = strings.TrimSpace(line)
	if len(line) > limit {
		line = line[:limit]
	}
	return line
}

// headBuffer keeps the first max bytes written to it and accepts the rest
// without keeping them, so a relay's stderr is read in full but held small.
type headBuffer struct {
	mu  sync.Mutex
	max int
	buf bytes.Buffer
}

func (b *headBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := b.max - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (b *headBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// serveForward serves one `direct-tcpip` channel on target. It starts the
// relay and accepts the channel only once the relay has connected, so a
// connection that fails refuses the channel with its reason, as sshd's open
// failure does (`channel 2: open failed: connect failed: Connection
// refused`). Then it copies the channel and the relay into each other until
// the destination finishes, the client closes the channel, or ctx ends (the
// connection, its access, or its instance), and logs one line naming the
// service, the instance, the key, the destination, the bytes each way and
// the duration, never a byte of what was carried.
//
// The end it returns is abnormal when the relay's exec failed, or the relay
// was killed by a signal, while neither its client nor ctx ended it: the
// instance may have stopped, which the connection then checks at once. A
// relay that reports a refused connection, or exits because its destination
// reset, ran on a live instance.
func (s *Server) serveForward(ctx context.Context, newChannel ssh.NewChannel, dest directTCPIP, target apps.SSHInstanceTarget, fingerprint string) channelEnd {
	execCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	command := relayCommand(dest)
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	stderr := &headBuffer{max: 4 * maxRelayReason}
	type exit struct {
		code int
		err  error
	}
	exited := make(chan exit, 1)
	go func() {
		code, err := s.Executor.Execute(execCtx, target, command, false, nil, stdinR, stdoutW, stderr)
		_ = stdoutW.Close()
		_ = stdinR.Close()
		exited <- exit{code, err}
	}()

	opening := time.AfterFunc(relayOpenTimeout, cancel)
	var ready [1]byte
	_, readErr := io.ReadFull(stdoutR, ready[:])
	timedOut := !opening.Stop()
	if readErr != nil || ready[0] != appv1alpha1.SSHHelperRelayReady {
		_ = stdinW.Close()
		cancel()
		e := <-exited
		reason, result := relayRefusal(command, e.code, e.err, stderr.String(), timedOut)
		_ = newChannel.Reject(ssh.ConnectionFailed, reason)
		s.Metrics.ForwardedChannel(result)
		if ctx.Err() == nil {
			log.Printf("ssh gateway: forward refused (service=%s instance=%s key=%s destination=%q reason=%q)",
				target.ServiceID, target.ID, fingerprint, dest.address(), reason)
		}
		return channelEnd{abnormal: e.err != nil && result != sshgateway.ForwardHelperMissing && ctx.Err() == nil}
	}
	channel, requests, err := newChannel.Accept()
	if err != nil {
		_ = stdinW.Close()
		cancel()
		<-exited
		return channelEnd{}
	}
	s.Metrics.ForwardedChannel(sshgateway.ForwardOpened)
	s.Metrics.ChannelOpened()
	defer s.Metrics.ChannelClosed()
	started := time.Now()

	// The client closing the channel ends the relay, since nothing could reach
	// it anymore; ctx ending closes the channel, so a write the client stopped
	// reading never holds the connection's end.
	var clientClosed atomic.Bool
	go func() {
		ssh.DiscardRequests(requests)
		clientClosed.Store(true)
		cancel()
	}()
	stopClosing := context.AfterFunc(execCtx, func() { _ = channel.Close() })
	defer stopClosing()

	var counts transferCounts
	go func() {
		_, _ = io.Copy(stdinW, countingReader{r: channel, n: &counts.in})
		_ = stdinW.Close() // the client's EOF, which the relay passes on as a half-close
	}()
	_, _ = io.Copy(countingWriter{w: channel, n: &counts.out}, stdoutR)
	_ = stdoutR.Close() // a relay still writing to a client that is gone fails rather than blocks
	e := <-exited
	// Read before the gateway closes the channel, which the client answers.
	clientLeft := clientClosed.Load()
	_ = channel.CloseWrite()
	_ = channel.Close()

	in, out := counts.in.Load(), counts.out.Load()
	s.Metrics.ForwardedBytes(in, out)
	log.Printf("ssh gateway: forward ended (service=%s instance=%s key=%s destination=%q bytes_in=%d bytes_out=%d duration=%s)",
		target.ServiceID, target.ID, fingerprint, dest.address(), in, out, time.Since(started).Round(time.Millisecond))
	killed := e.err != nil || e.code > 128
	return channelEnd{abnormal: killed && !clientLeft && ctx.Err() == nil}
}
