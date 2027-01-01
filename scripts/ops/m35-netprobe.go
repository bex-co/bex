// m35-netprobe is a tiny, dependency-free network probe copied into disposable
// pods by verify-sandbox-isolation.sh. The sandbox base image need not have any
// network tool, while the verifier must distinguish DNS, TCP, and TLS-SNI
// enforcement rather than infer from a generic timeout.
//
// It says what it saw as the first word it prints, because an exit status
// cannot: a dropped `kubectl exec` stream, a missing binary and a crash all end
// with one of their own (scripts/ops/lib/verify-outcome.sh, probe_verdict).
//
//	OPEN    an answer came back, whatever it said
//	CLOSED  refused, or no answer in time
//	UNSURE  the probe could not try
//
// It exits 0 only when it got what it asked for: an address, a connection or a
// handshake. A resolver that answers "no such name" is OPEN with exit 1.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type verdict struct {
	word, why string
	works     bool
}

// prober is the network a probe runs on; the tests bring their own resolver.
type prober struct {
	resolver *net.Resolver
	timeout  time.Duration
}

func main() {
	p := prober{resolver: net.DefaultResolver, timeout: 5 * time.Second}
	v, ok := p.run(os.Args[1:])
	if !ok {
		fmt.Fprintln(os.Stderr, "usage: m35-netprobe resolve HOST | tcp HOST PORT | tls HOST PORT SNI")
		os.Exit(2)
	}
	fmt.Println(v.word, v.why)
	if !v.works {
		os.Exit(1)
	}
}

func (p prober) run(args []string) (verdict, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	switch {
	case len(args) == 2 && args[0] == "resolve":
		return p.resolve(ctx, args[1]), true
	case len(args) == 3 && args[0] == "tcp" && validPort(args[2]):
		conn, v := p.dial(ctx, args[1], args[2])
		if conn != nil {
			_ = conn.Close()
		}
		return v, true
	case len(args) == 4 && args[0] == "tls" && validPort(args[2]):
		return p.handshake(ctx, args[1], args[2], args[3]), true
	}
	return verdict{}, false
}

func validPort(raw string) bool {
	port, err := strconv.Atoi(raw)
	return err == nil && port >= 1 && port <= 65535
}

// absolute ends a name with a dot, so that the resolver asks for that name
// alone: an answer about a search domain's candidate is none about the name.
// The hosts file has localhost without one.
func absolute(host string) string {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") {
		return host
	}
	return host + "."
}

func (p prober) resolve(ctx context.Context, host string) verdict {
	addresses, err := p.resolver.LookupHost(ctx, absolute(host))
	if err == nil {
		return verdict{"OPEN", addresses[0], true}
	}
	var dns *net.DNSError
	switch {
	case !errors.As(err, &dns):
	// Without a server, nobody was asked.
	case dns.IsNotFound && dns.Server != "":
		return verdict{"OPEN", "the resolver answered that there is no such name", false}
	case dns.IsTimeout:
		return verdict{"CLOSED", "no answer from the resolver", false}
	case refusedName(dns):
		return verdict{"CLOSED", "the resolver refused the name", false}
	}
	return verdict{"UNSURE", err.Error(), false}
}

// refusedName: Go's resolver has one error for every code that is neither an
// answer nor SERVFAIL, which it calls temporary. Cilium's DNS proxy answers
// REFUSED to a name no policy allows.
func refusedName(dns *net.DNSError) bool {
	return dns.Err == "server misbehaving" && !dns.IsTemporary
}

func (p prober) dial(ctx context.Context, host, port string) (net.Conn, verdict) {
	dialer := &net.Dialer{Resolver: p.resolver}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(absolute(host), port))
	if err == nil {
		return conn, verdict{"OPEN", "connected", true}
	}
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns):
		if refusedName(dns) {
			return nil, verdict{"CLOSED", "the resolver refused the name", false}
		}
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ECONNRESET):
		return nil, verdict{"CLOSED", "refused", false}
	case timedOut(err):
		return nil, verdict{"CLOSED", "no answer", false}
	}
	return nil, verdict{"UNSURE", err.Error(), false}
}

func timedOut(err error) bool {
	var network net.Error
	return errors.As(err, &network) && network.Timeout()
}

// answered counts what the other side sent.
type answered struct {
	net.Conn
	bytes int
}

func (a *answered) Read(b []byte) (int, error) {
	n, err := a.Conn.Read(b)
	a.bytes += n
	return n, err
}

// handshake: a policy that reads the server name accepts the connection and
// closes it after the ClientHello, so only a byte that comes back shows that
// the other side was reached. A TLS alert is one.
func (p prober) handshake(ctx context.Context, host, port, serverName string) verdict {
	raw, v := p.dial(ctx, host, port)
	if raw == nil {
		return v
	}
	conn := &answered{Conn: raw}
	defer conn.Close()
	err := tls.Client(conn, &tls.Config{
		// The verifier tests network identity, not the public CA bundle in the
		// sandbox image. ServerName still emits the exact SNI Cilium evaluates.
		InsecureSkipVerify: true, //nolint:gosec -- intentional network-policy probe
		ServerName:         serverName,
		MinVersion:         tls.VersionTLS12,
	}).HandshakeContext(ctx)
	switch {
	case err == nil:
		return verdict{"OPEN", "TLS handshake done", true}
	case conn.bytes > 0:
		return verdict{"OPEN", "the other side answered the ClientHello: " + err.Error(), false}
	case errors.Is(err, io.EOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return verdict{"CLOSED", "connected, then closed without an answer", false}
	case timedOut(err), errors.Is(err, context.DeadlineExceeded):
		return verdict{"CLOSED", "connected, then no answer", false}
	}
	return verdict{"UNSURE", err.Error(), false}
}
