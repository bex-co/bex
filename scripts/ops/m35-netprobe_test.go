package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

// Run by scripts/ops/m35-netprobe.test.sh: the file stands outside every Go module.

const (
	rcodeServFail = 2
	rcodeNXDomain = 3
	rcodeRefused  = 5
)

// resolverAnswering is a resolver whose server answers every question with
// rcode, or with 192.0.2.7 for 0, or not at all for -1. asked gets each name.
func resolverAnswering(t *testing.T, rcode int, asked chan<- string) *net.Resolver {
	t.Helper()
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	go func() {
		buffer := make([]byte, 1500)
		for {
			n, from, err := server.ReadFrom(buffer)
			if err != nil {
				return
			}
			question := buffer[12:n]
			var labels []string
			end := 0
			for question[end] != 0 {
				labels = append(labels, string(question[end+1:end+1+int(question[end])]))
				end += 1 + int(question[end])
			}
			select {
			case asked <- strings.Join(labels, "."):
			default:
			}
			if rcode < 0 {
				continue
			}
			end += 5 // the root label, the type and the class
			reply := append([]byte{}, buffer[:2]...)
			reply = append(reply, 0x81, 0x80|byte(rcode), 0, 1, 0, 0, 0, 0, 0, 0)
			reply = append(reply, question[:end]...)
			if isA := binary.BigEndian.Uint16(question[end-4:]) == 1; rcode == 0 && isA {
				reply[7] = 1
				reply = append(reply, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 192, 0, 2, 7)
			}
			_, _ = server.WriteTo(reply, from)
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}}
}

// listen serves each connection with handle and returns the port.
func listen(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(conn)
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

func closedPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	_ = listener.Close()
	return port
}

func selfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func readHello(conn net.Conn) { _, _ = conn.Read(make([]byte, 4096)) }

func TestVerdicts(t *testing.T) {
	certificate := selfSigned(t)
	serve := listen(t, func(conn net.Conn) {
		_ = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}}).Handshake()
	})
	// A server that knows no such name says so in an alert: it was reached.
	alert := listen(t, func(conn net.Conn) {
		_ = tls.Server(conn, &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			return nil, io.ErrUnexpectedEOF
		}}).Handshake()
		_ = conn.Close()
	})
	notTLS := listen(t, func(conn net.Conn) { _, _ = conn.Write([]byte("SSH-2.0-x\r\n")) })
	// What a policy that reads the server name does to one it does not allow.
	cut := listen(t, func(conn net.Conn) { readHello(conn); _ = conn.Close() })
	reset := listen(t, func(conn net.Conn) { _ = conn.(*net.TCPConn).SetLinger(0); _ = conn.Close() })
	silent := listen(t, func(conn net.Conn) { readHello(conn) })
	nobody := closedPort(t)

	for _, c := range []struct {
		name  string
		rcode int
		args  string
		word  string
		works bool
	}{
		{"an open port", 0, "tcp 127.0.0.1 " + serve, "OPEN", true},
		{"a closed port", 0, "tcp 127.0.0.1 " + nobody, "CLOSED", false},
		{"no route", 0, "tcp 255.255.255.255 80", "UNSURE", false},
		{"a handshake", 0, "tls 127.0.0.1 " + serve + " a.test", "OPEN", true},
		{"a TLS alert", 0, "tls 127.0.0.1 " + alert + " a.test", "OPEN", false},
		{"a server that speaks no TLS", 0, "tls 127.0.0.1 " + notTLS + " a.test", "OPEN", false},
		{"a closed port under TLS", 0, "tls 127.0.0.1 " + nobody + " a.test", "CLOSED", false},
		{"a connection closed after the ClientHello", 0, "tls 127.0.0.1 " + cut + " a.test", "CLOSED", false},
		{"a connection reset", 0, "tls 127.0.0.1 " + reset + " a.test", "CLOSED", false},
		{"a connection left silent", 0, "tls 127.0.0.1 " + silent + " a.test", "CLOSED", false},
		{"a name", 0, "resolve a.test", "OPEN", true},
		{"a name from the hosts file", rcodeRefused, "resolve localhost", "OPEN", true},
		// The question was carried, so a policy did not stop it.
		{"a name that does not exist", rcodeNXDomain, "resolve a.test", "OPEN", false},
		{"a refused name", rcodeRefused, "resolve a.test", "CLOSED", false},
		{"a resolver that does not answer", -1, "resolve a.test", "CLOSED", false},
		// The resolver's own trouble says nothing about a policy.
		{"a resolver in trouble", rcodeServFail, "resolve a.test", "UNSURE", false},
		{"a host by a refused name", rcodeRefused, "tls a.test 443 a.test", "CLOSED", false},
		// No connection was tried.
		{"a host that does not exist", rcodeNXDomain, "tls a.test 443 a.test", "UNSURE", false},
		{"a host by a name nobody answers", -1, "tls a.test 443 a.test", "UNSURE", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			timeout := time.Minute // so that a busy machine changes no verdict
			if c.rcode < 0 || strings.Contains(c.args, silent) {
				timeout = time.Second
			}
			p := prober{resolver: resolverAnswering(t, c.rcode, nil), timeout: timeout}
			got, ok := p.run(strings.Fields(c.args))
			if !ok || got.word != c.word || got.works != c.works || got.why == "" {
				t.Errorf("%s: got %+v (understood: %v), want %s, works: %v", c.args, got, ok, c.word, c.works)
			}
		})
	}
}

// An answer about a search domain's candidate is none about the name. A name
// without a dot stays as it is, because the hosts file has localhost so.
func TestOnlyTheNameItselfIsAsked(t *testing.T) {
	for host, want := range map[string]string{
		"a.test": "a.test.", "a.test.": "a.test.", "192.0.2.7": "192.0.2.7", "::1": "::1", "localhost": "localhost",
	} {
		if got := absolute(host); got != want {
			t.Errorf("absolute(%q) = %q, want %q", host, got, want)
		}
	}
	asked := make(chan string, 16)
	p := prober{resolver: resolverAnswering(t, rcodeNXDomain, asked), timeout: time.Minute}
	p.run([]string{"resolve", "a.test"})
	p.run([]string{"tcp", "a.test", "80"})
	if len(asked) == 0 {
		t.Error("the resolver was never asked")
	}
	for range len(asked) {
		if name := <-asked; name != "a.test" {
			t.Errorf("asked for %q, want only \"a.test\"", name)
		}
	}
}

func TestUnusableArgumentsAreNoVerdict(t *testing.T) {
	p := prober{resolver: net.DefaultResolver, timeout: time.Second}
	for _, args := range []string{"", "tcp", "tcp 127.0.0.1", "tcp 127.0.0.1 x", "tcp 127.0.0.1 0", "tls 127.0.0.1 443", "udp 127.0.0.1 53", "resolve"} {
		if v, ok := p.run(strings.Fields(args)); ok {
			t.Errorf("%q gave %+v, want the usage", args, v)
		}
	}
}
