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

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

type parsedPGError struct {
	severity         string
	severityNonLocal string
	code             string
	message          string
}

// readPGError reads and validates one PostgreSQL v3 ErrorResponse ('E') frame.
func readPGError(t *testing.T, r io.Reader) parsedPGError {
	t.Helper()
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		t.Fatalf("read ErrorResponse header: %v", err)
	}
	if hdr[0] != 'E' {
		t.Fatalf("message type = %q (0x%02x), want 'E'", hdr[0], hdr[0])
	}
	msgLen := int(binary.BigEndian.Uint32(hdr[1:5]))
	if msgLen < 5 || msgLen > 4096 {
		t.Fatalf("ErrorResponse length = %d, out of range", msgLen)
	}
	body := make([]byte, msgLen-4)
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatalf("read ErrorResponse body: %v", err)
	}
	var out parsedPGError
	pos := 0
	for pos < len(body) {
		fieldType := body[pos]
		pos++
		if fieldType == 0 {
			if pos != len(body) {
				t.Fatalf("trailing %d bytes after ErrorResponse terminator", len(body)-pos)
			}
			return out
		}
		nul := bytes.IndexByte(body[pos:], 0)
		if nul < 0 {
			t.Fatalf("unterminated ErrorResponse field %q", fieldType)
		}
		val := string(body[pos : pos+nul])
		pos += nul + 1
		switch fieldType {
		case 'S':
			out.severity = val
		case 'V':
			out.severityNonLocal = val
		case 'C':
			out.code = val
		case 'M':
			out.message = val
		}
	}
	t.Fatal("ErrorResponse missing terminating NUL byte")
	return out
}

func buildStartupMessage(major, minor uint16, params ...string) []byte {
	var body bytes.Buffer
	for _, s := range params {
		body.WriteString(s)
		body.WriteByte(0)
	}
	body.WriteByte(0)
	total := 8 + body.Len()
	out := make([]byte, 8, total)
	binary.BigEndian.PutUint32(out[0:4], uint32(total))
	binary.BigEndian.PutUint32(out[4:8], uint32(major)<<16|uint32(minor))
	out = append(out, body.Bytes()...)
	return out
}

func buildPGControlRequest(code int32) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint32(buf[0:4], uint32(sslRequestLen))
	binary.BigEndian.PutUint32(buf[4:8], uint32(code))
	return buf
}

func buildSSLRequest() []byte {
	return buildPGControlRequest(sslRequestMagic)
}

func buildGSSENCRequest() []byte {
	return buildPGControlRequest(gssEncRequestMagic)
}

func buildCancelRequest() []byte {
	buf := make([]byte, 16)
	binary.BigEndian.PutUint32(buf[0:4], 16)
	binary.BigEndian.PutUint32(buf[4:8], 80877102)
	binary.BigEndian.PutUint32(buf[8:12], 12345)
	binary.BigEndian.PutUint32(buf[12:16], 67890)
	return buf
}

type refusalTestEdge struct {
	addr         string
	registry     *prometheus.Registry
	backendCount atomic.Int64
	backendData  chan []byte
	noSNITLS     *tls.Config
}

func startRefusalEdge(t *testing.T, limiter *sniproxy.Limiter, trusted []netip.Prefix) *refusalTestEdge {
	t.Helper()
	noSNITLS, err := newNoSNITLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backendLn.Close() })

	edge := &refusalTestEdge{
		registry:    prometheus.NewRegistry(),
		backendData: make(chan []byte, 8),
		noSNITLS:    noSNITLS,
	}
	go func() {
		for {
			c, err := backendLn.Accept()
			if err != nil {
				return
			}
			edge.backendCount.Add(1)
			go func(conn net.Conn) {
				defer func() { _ = conn.Close() }()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				var peek [8]byte
				if _, err := io.ReadFull(conn, peek[:]); err != nil {
					return
				}
				var received []byte
				if isSSLRequest(peek) {
					received = append(received, peek[:]...)
					if _, err := conn.Write([]byte{sslByte}); err != nil {
						return
					}
					rec, err := sniproxy.ReadTLSRecord(conn, nil)
					if err != nil {
						return
					}
					received = append(received, rec...)
				} else {
					rec, err := sniproxy.ReadTLSRecord(conn, peek[:])
					if err != nil {
						return
					}
					received = append(received, rec...)
				}
				edge.backendData <- received
				_, _ = conn.Write([]byte("ROUTED-OK"))
			}(c)
		}
	}()

	router := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "tenant-ns"},
		Spec: sniproxy.DatabaseSpec{
			Public:      true,
			IPAllowList: []sniproxy.IPAllowEntry{{CIDR: "127.0.0.1/32"}, {CIDR: "203.0.113.0/24"}},
		},
	}
	if err := router.set(db); err != nil {
		t.Fatal(err)
	}
	router.mu.Lock()
	for _, routes := range router.hosts {
		for i := range routes {
			routes[i].backend = backendLn.Addr().String()
		}
	}
	router.mu.Unlock()

	meter := sniproxy.NewByteMeter(edge.registry, "pg_proxy", "postgres")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		sniproxy.Serve(ctx, ln, limiter, meter, sniproxy.Drain{}, func(conn net.Conn) {
			handleConn(conn, router, meter, trusted, limiter, noSNITLS, 0, 0, testLogger{})
		}, nil)
	}()
	t.Cleanup(func() {
		cancel()
		_ = ln.Close()
		<-served
	})
	edge.addr = ln.Addr().String()
	return edge
}

func shortenHandshakeTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	prev := handshakeTimeoutNanos.Swap(int64(d))
	t.Cleanup(func() { handshakeTimeoutNanos.Store(prev) })
}

func TestPlaintextStartupMessageReadsSSLRequired(t *testing.T) {
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)

	for _, tc := range []struct {
		name    string
		startup []byte
	}{
		{"v3.0 with params", buildStartupMessage(3, 0, "user", "app", "database", "app")},
		{"v3.2 with params", buildStartupMessage(3, 2, "user", "app", "database", "app")},
		{"minimal 8-byte v3.0", func() []byte {
			b := make([]byte, 8)
			binary.BigEndian.PutUint32(b[0:4], 8)
			binary.BigEndian.PutUint32(b[4:8], 3<<16)
			return b
		}()},
		{"exact max-length 10000-byte v3.0", func() []byte {
			b := make([]byte, maxStartupMessageLen)
			binary.BigEndian.PutUint32(b[0:4], maxStartupMessageLen)
			binary.BigEndian.PutUint32(b[4:8], 3<<16)
			return b
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := net.Dial("tcp", edge.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := conn.Write(tc.startup); err != nil {
				t.Fatal(err)
			}
			pgErr := readPGError(t, conn)
			if pgErr.severity != "FATAL" || pgErr.severityNonLocal != "FATAL" ||
				pgErr.code != "28000" || pgErr.message != "SSL/TLS required" {
				t.Fatalf("got ErrorResponse %+v, want FATAL/28000/SSL/TLS required", pgErr)
			}
			rest, err := io.ReadAll(conn)
			if err != nil || len(rest) != 0 {
				t.Fatalf("after ErrorResponse: read %q (%v), want clean EOF", rest, err)
			}
		})
	}

	if got := rejectedCount(t, edge.registry, rejectTLSRequired); got != 4 {
		t.Fatalf("tls_required rejections = %v, want 4", got)
	}
	if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 0 {
		t.Fatalf("no_sni rejections = %v, want 0", got)
	}
	if n := edge.backendCount.Load(); n != 0 {
		t.Fatalf("backend saw %d connections, want 0", n)
	}
}

func dialAndDeclineGSS(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(buildGSSENCRequest()); err != nil {
		t.Fatal(err)
	}
	var resp [1]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil || resp[0] != gssDeclineByte {
		t.Fatalf("GSSENCRequest reply = %q (%v), want 'N'", resp, err)
	}
	return conn
}

func expectRoutedOK(t *testing.T, conn net.Conn) {
	t.Helper()
	reply := make([]byte, len("ROUTED-OK"))
	if _, err := io.ReadFull(conn, reply); err != nil || string(reply) != "ROUTED-OK" {
		t.Fatalf("backend reply = %q (%v), want ROUTED-OK", reply, err)
	}
}

func TestGSSENCRequestDeclinesAndContinues(t *testing.T) {
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)

	t.Run("followed by SSLRequest routes to backend", func(t *testing.T) {
		conn := dialAndDeclineGSS(t, edge.addr)
		if _, err := conn.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var resp [1]byte
		if _, err := io.ReadFull(conn, resp[:]); err != nil || resp[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v), want 'S'", resp, err)
		}
		hello := buildClientHello("mydb.db.bex.co")
		if _, err := conn.Write(hello); err != nil {
			t.Fatal(err)
		}
		expectRoutedOK(t, conn)
		got := <-edge.backendData
		want := append(buildSSLRequest(), hello...)
		if !bytes.Equal(got, want) {
			t.Fatalf("backend received %d bytes, want SSLRequest + ClientHello (%d bytes)", len(got), len(want))
		}
	})

	t.Run("followed by direct TLS routes by SNI", func(t *testing.T) {
		conn := dialAndDeclineGSS(t, edge.addr)
		hello := buildClientHello("mydb.db.bex.co")
		if _, err := conn.Write(hello); err != nil {
			t.Fatal(err)
		}
		expectRoutedOK(t, conn)
		got := <-edge.backendData
		if !bytes.Equal(got, hello) {
			t.Fatalf("backend received %d bytes, want direct ClientHello (%d bytes)", len(got), len(hello))
		}
	})

	t.Run("followed by plaintext StartupMessage reads SSL required", func(t *testing.T) {
		conn := dialAndDeclineGSS(t, edge.addr)
		if _, err := conn.Write(buildStartupMessage(3, 0, "user", "app")); err != nil {
			t.Fatal(err)
		}
		pgErr := readPGError(t, conn)
		if pgErr.code != "28000" || pgErr.message != "SSL/TLS required" {
			t.Fatalf("got ErrorResponse %+v, want 28000 / SSL/TLS required", pgErr)
		}
	})

	t.Run("second GSSENCRequest closes with no reply", func(t *testing.T) {
		conn := dialAndDeclineGSS(t, edge.addr)
		if _, err := conn.Write(buildGSSENCRequest()); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(conn)
		if err != nil || len(got) != 0 {
			t.Fatalf("second GSSENCRequest read %q (%v), want bare close", got, err)
		}
	})

	t.Run("followed by no-SNI TLS reads No SNI information found", func(t *testing.T) {
		conn := dialAndDeclineGSS(t, edge.addr)
		if _, err := conn.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var resp [1]byte
		if _, err := io.ReadFull(conn, resp[:]); err != nil || resp[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v), want 'S'", resp, err)
		}
		tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec
		if err := tlsConn.Handshake(); err != nil {
			t.Fatalf("TLS handshake: %v", err)
		}
		if _, err := tlsConn.Write(buildStartupMessage(3, 0, "user", "app")); err != nil {
			t.Fatal(err)
		}
		pgErr := readPGError(t, tlsConn)
		if pgErr.severity != "FATAL" || pgErr.code != "28000" || pgErr.message != "No SNI information found" {
			t.Fatalf("got ErrorResponse %+v, want FATAL/28000/No SNI information found", pgErr)
		}
		if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 1 {
			t.Fatalf("no_sni rejections = %v, want 1", got)
		}
		if got := rejectedCount(t, edge.registry, rejectTLSRequired); got != 1 {
			t.Fatalf("tls_required rejections = %v, want 1", got)
		}
	})
}

func TestCancelOversizedSlowAndGarbageCloseWithoutReply(t *testing.T) {
	shortenHandshakeTimeout(t, 250*time.Millisecond)
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)

	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{"CancelRequest", buildCancelRequest()},
		{"garbage header", []byte("GET / HTTP/1.1\r\n")},
		{"protocol v2 startup", buildStartupMessage(2, 0, "user", "app")},
		{"oversized StartupMessage", func() []byte {
			b := make([]byte, 8)
			binary.BigEndian.PutUint32(b[0:4], maxStartupMessageLen+1)
			binary.BigEndian.PutUint32(b[4:8], 3<<16)
			return b
		}()},
		{"length below 8", func() []byte {
			b := make([]byte, 8)
			binary.BigEndian.PutUint32(b[0:4], 4)
			binary.BigEndian.PutUint32(b[4:8], 3<<16)
			return b
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := net.Dial("tcp", edge.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := conn.Write(tc.payload); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(conn)
			if err != nil || len(got) != 0 {
				t.Fatalf("%s read %q (%v), want bare close", tc.name, got, err)
			}
		})
	}

	t.Run("slow StartupMessage cut at deadline with no reply", func(t *testing.T) {
		conn, err := net.Dial("tcp", edge.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		// Declare 200 bytes but send only the 8-byte header and stall.
		hdr := make([]byte, 8)
		binary.BigEndian.PutUint32(hdr[0:4], 200)
		binary.BigEndian.PutUint32(hdr[4:8], 3<<16)
		start := time.Now()
		if _, err := conn.Write(hdr); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(conn)
		elapsed := time.Since(start)
		if err != nil || len(got) != 0 {
			t.Fatalf("slow StartupMessage read %q (%v), want bare close", got, err)
		}
		if elapsed < 150*time.Millisecond || elapsed > 2*time.Second {
			t.Fatalf("slow StartupMessage closed after %v, want near 250ms deadline", elapsed)
		}
	})

	if got := rejectedCount(t, edge.registry, rejectTLSRequired); got != 0 {
		t.Fatalf("tls_required rejections = %v, want 0", got)
	}
	if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 0 {
		t.Fatalf("no_sni rejections = %v, want 0", got)
	}
}

func assertNoSNIRefusal(t *testing.T, addr string, directTLS bool, maxVersion uint16) {
	t.Helper()
	raw, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	_ = raw.SetDeadline(time.Now().Add(3 * time.Second))

	if !directTLS {
		if _, err := raw.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var resp [1]byte
		if _, err := io.ReadFull(raw, resp[:]); err != nil || resp[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v), want 'S'", resp, err)
		}
	}

	cfg := &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // self-signed no-SNI proxy certificate
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         maxVersion,
	}
	if directTLS {
		cfg.NextProtos = []string{"postgresql"}
	}
	tlsConn := tls.Client(raw, cfg)
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("no-SNI TLS handshake failed: %v", err)
	}
	state := tlsConn.ConnectionState()
	if directTLS && state.NegotiatedProtocol != "postgresql" {
		t.Fatalf("NegotiatedProtocol = %q, want postgresql", state.NegotiatedProtocol)
	}
	if len(state.PeerCertificates) != 1 {
		t.Fatalf("peer cert count = %d, want 1", len(state.PeerCertificates))
	}
	cert := state.PeerCertificates[0]
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		t.Fatalf("cert public key = %T, want ECDSA P-256", cert.PublicKey)
	}
	if cert.Subject.CommonName != "bex-pg-sni-proxy" || len(cert.DNSNames) != 0 {
		t.Fatalf("cert subject=%q DNSNames=%v, want proxy-only cert", cert.Subject.CommonName, cert.DNSNames)
	}

	if _, err := tlsConn.Write(buildStartupMessage(3, 0, "user", "app", "database", "app")); err != nil {
		t.Fatal(err)
	}
	pgErr := readPGError(t, tlsConn)
	if pgErr.severity != "FATAL" || pgErr.severityNonLocal != "FATAL" ||
		pgErr.code != "28000" || pgErr.message != "No SNI information found" {
		t.Fatalf("got ErrorResponse %+v, want FATAL/28000/No SNI information found", pgErr)
	}
	rest, err := io.ReadAll(tlsConn)
	if err != nil || len(rest) != 0 {
		t.Fatalf("after ErrorResponse: read %q (%v), want clean TLS close", rest, err)
	}
}

func TestNoSNIClientReadsRenderFatalAndCertProperties(t *testing.T) {
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)

	for _, tc := range []struct {
		name       string
		directTLS  bool
		maxVersion uint16
	}{
		{"preamble TLS 1.3", false, tls.VersionTLS13},
		{"preamble TLS 1.2", false, tls.VersionTLS12},
		{"direct TLS 1.3 with ALPN", true, tls.VersionTLS13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertNoSNIRefusal(t, edge.addr, tc.directTLS, tc.maxVersion)
		})
	}

	if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 3 {
		t.Fatalf("no_sni rejections = %v, want 3", got)
	}
	if n := edge.backendCount.Load(); n != 0 {
		t.Fatalf("no-SNI path dialed backend %d times, want 0", n)
	}

	t.Run("known SNI still relays", func(t *testing.T) {
		conn, err := net.Dial("tcp", edge.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := conn.Write(buildClientHello("mydb.db.bex.co")); err != nil {
			t.Fatal(err)
		}
		expectRoutedOK(t, conn)
		<-edge.backendData
	})

	t.Run("unknown SNI closes without reply", func(t *testing.T) {
		conn, err := net.Dial("tcp", edge.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := conn.Write(buildClientHello("unknown.db.bex.co")); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(conn)
		if err != nil || len(got) != 0 {
			t.Fatalf("unknown SNI read %q (%v), want bare close", got, err)
		}
		if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 3 {
			t.Fatalf("unknown SNI incremented no_sni: %v", got)
		}
	})
}

func TestNoSNIHoldsHandshakeSlotAndRespectsDeadline(t *testing.T) {
	t.Run("holds handshake slot until reply and sheds second client in network", func(t *testing.T) {
		limiter := sniproxy.NewLimiter(0, 0)
		limiter.SetHandshakeLimit(1)
		trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
		edge := startRefusalEdge(t, limiter, trusted)

		dialFrom := func(src string) net.Conn {
			c, err := net.Dial("tcp", edge.addr)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close() })
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := fmt.Fprintf(c, "PROXY TCP4 %s 203.0.113.1 40000 5432\r\n", src); err != nil {
				t.Fatal(err)
			}
			return c
		}

		// Client 1 completes TLS with no SNI, then pauses before sending StartupMessage.
		raw1 := dialFrom("198.51.100.10")
		if _, err := raw1.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var s [1]byte
		if _, err := io.ReadFull(raw1, s[:]); err != nil || s[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v)", s, err)
		}
		tls1 := tls.Client(raw1, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec
		if err := tls1.Handshake(); err != nil {
			t.Fatalf("client 1 TLS handshake: %v", err)
		}

		// Client 2 from the same /24 is shed at the handshake cap before any TLS.
		raw2 := dialFrom("198.51.100.11")
		got2, err := io.ReadAll(raw2)
		if err != nil || len(got2) != 0 {
			t.Fatalf("second client in network read %q (%v), want shed before TLS", got2, err)
		}
		if got := rejectedCount(t, edge.registry, sniproxy.ScopeHandshake); got != 1 {
			t.Fatalf("handshake rejections = %v, want 1", got)
		}
		// Client 1's handshake is done but its StartupMessage is still unsent:
		// the refusal is not composed yet, so nothing is counted.
		if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 0 {
			t.Fatalf("no_sni rejections = %v, want 0 (client 1 not yet refused)", got)
		}

		// A client from another /24 still routes to the backend.
		other := dialFrom("203.0.113.9")
		if _, err := other.Write(buildClientHello("mydb.db.bex.co")); err != nil {
			t.Fatal(err)
		}
		okReply := make([]byte, len("ROUTED-OK"))
		if _, err := io.ReadFull(other, okReply); err != nil || string(okReply) != "ROUTED-OK" {
			t.Fatalf("other network reply = %q (%v), want ROUTED-OK", okReply, err)
		}
		<-edge.backendData

		// Finish client 1: sends StartupMessage, reads FATAL, frees the slot.
		if _, err := tls1.Write(buildStartupMessage(3, 0, "user", "app")); err != nil {
			t.Fatal(err)
		}
		pgErr := readPGError(t, tls1)
		if pgErr.message != "No SNI information found" {
			t.Fatalf("client 1 error = %+v", pgErr)
		}
		_, _ = io.ReadAll(tls1)
		// Client 1 drained its StartupMessage and read the FATAL: exactly one
		// refusal is counted, and the shed client 2 never is.
		if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 1 {
			t.Fatalf("no_sni rejections = %v, want 1 (only client 1)", got)
		}

		// Now the /24's handshake slot is free again.
		for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			raw3 := dialFrom("198.51.100.12")
			_, _ = raw3.Write(buildSSLRequest())
			var b [1]byte
			if _, err := io.ReadFull(raw3, b[:]); err == nil && b[0] == sslByte {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("handshake slot was not released after no-SNI refusal ended")
			}
		}
	})
}

// TestStalledNoSNIHandshakeCountsNoRefusal pins that a no-SNI connection cut
// at the handshake deadline counts no refusal: nothing was drained, so no
// FATAL was composed — mirroring its tls_required sibling.
func TestStalledNoSNIHandshakeCountsNoRefusal(t *testing.T) {
	shortenHandshakeTimeout(t, 250*time.Millisecond)
	edge := startRefusalEdge(t, sniproxy.NewLimiter(0, 0), nil)

	raw, err := net.Dial("tcp", edge.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := raw.Write(buildSSLRequest()); err != nil {
		t.Fatal(err)
	}
	var s [1]byte
	if _, err := io.ReadFull(raw, s[:]); err != nil || s[0] != sslByte {
		t.Fatalf("SSLRequest reply = %q (%v)", s, err)
	}
	tlsConn := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec
	start := time.Now()
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("TLS handshake: %v", err)
	}
	// Never send StartupMessage: proxy must close at handshakeTimeout with no reply.
	got, err := io.ReadAll(tlsConn)
	elapsed := time.Since(start)
	if len(got) != 0 {
		t.Fatalf("stalled no-SNI client read %q, want no reply", got)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatalf("client timed out before proxy cut the stalled no-SNI connection")
	}
	if elapsed < 150*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("stalled no-SNI closed after %v, want near 250ms deadline", elapsed)
	}
	// The stalled handshake never drained a StartupMessage, so no refusal
	// was composed: like its tls_required sibling, it must count nothing.
	if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 0 {
		t.Fatalf("stalled no-SNI no_sni rejections = %v, want 0", got)
	}
}

func TestNoSNIBadStartupAndTLSVersionCloseWithoutReply(t *testing.T) {
	shortenHandshakeTimeout(t, 250*time.Millisecond)
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)

	dialNoSNITLS := func(t *testing.T) *tls.Conn {
		t.Helper()
		raw, err := net.Dial("tcp", edge.addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = raw.Close() })
		_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := raw.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var s [1]byte
		if _, err := io.ReadFull(raw, s[:]); err != nil || s[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v)", s, err)
		}
		tlsConn := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec
		if err := tlsConn.Handshake(); err != nil {
			t.Fatalf("TLS handshake: %v", err)
		}
		return tlsConn
	}

	t.Run("oversized StartupMessage inside no-SNI TLS closes with no reply", func(t *testing.T) {
		tlsConn := dialNoSNITLS(t)
		hdr := make([]byte, 8)
		binary.BigEndian.PutUint32(hdr[0:4], maxStartupMessageLen+1)
		binary.BigEndian.PutUint32(hdr[4:8], 3<<16)
		if _, err := tlsConn.Write(hdr); err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(tlsConn)
		if len(got) != 0 {
			t.Fatalf("oversized no-SNI StartupMessage read %q, want no reply", got)
		}
	})

	t.Run("CancelRequest inside no-SNI TLS closes with no reply", func(t *testing.T) {
		tlsConn := dialNoSNITLS(t)
		if _, err := tlsConn.Write(buildCancelRequest()); err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(tlsConn)
		if len(got) != 0 {
			t.Fatalf("CancelRequest inside no-SNI TLS read %q, want no reply", got)
		}
	})

	t.Run("slow StartupMessage body inside no-SNI TLS cut at deadline with no reply", func(t *testing.T) {
		tlsConn := dialNoSNITLS(t)
		hdr := make([]byte, 8)
		binary.BigEndian.PutUint32(hdr[0:4], 200)
		binary.BigEndian.PutUint32(hdr[4:8], 3<<16)
		start := time.Now()
		if _, err := tlsConn.Write(hdr); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(tlsConn)
		elapsed := time.Since(start)
		if len(got) != 0 {
			t.Fatalf("slow no-SNI StartupMessage read %q, want no reply", got)
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			t.Fatalf("client timed out before proxy cut slow no-SNI StartupMessage")
		}
		if elapsed < 100*time.Millisecond || elapsed > 2*time.Second {
			t.Fatalf("slow no-SNI StartupMessage closed after %v, want near 250ms deadline", elapsed)
		}
	})

	t.Run("TLS 1.1 no-SNI client is refused during handshake", func(t *testing.T) {
		raw, err := net.Dial("tcp", edge.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = raw.Close() }()
		_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := raw.Write(buildSSLRequest()); err != nil {
			t.Fatal(err)
		}
		var s [1]byte
		if _, err := io.ReadFull(raw, s[:]); err != nil || s[0] != sslByte {
			t.Fatalf("SSLRequest reply = %q (%v)", s, err)
		}
		tlsConn := tls.Client(raw, &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // testing protocol floor rejection
			MinVersion:         tls.VersionTLS11,
			MaxVersion:         tls.VersionTLS11,
		})
		if err := tlsConn.Handshake(); err == nil {
			t.Fatal("TLS 1.1 no-SNI handshake succeeded, want protocol version error")
		}
	})
}

func TestAllowlistRefusalClosesWithoutReplyOrProtocolMetric(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), trusted)

	conn, err := net.Dial("tcp", edge.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := fmt.Fprintf(conn, "PROXY TCP4 198.51.100.42 203.0.113.1 40001 5432\r\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(buildClientHello("mydb.db.bex.co")); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(conn)
	if err != nil || len(got) != 0 {
		t.Fatalf("allowlist-denied client read %q (%v), want bare close", got, err)
	}
	if n := edge.backendCount.Load(); n != 0 {
		t.Fatalf("allowlist-denied client dialed backend %d times, want 0", n)
	}
	if got := rejectedCount(t, edge.registry, rejectTLSRequired); got != 0 {
		t.Fatalf("tls_required rejections = %v, want 0", got)
	}
	if got := rejectedCount(t, edge.registry, rejectNoSNI); got != 0 {
		t.Fatalf("no_sni rejections = %v, want 0", got)
	}
}

// TestPsqlReadsRenderMessages exercises the real libpq client when psql is
// installed on the host, verifying the exact stderr users see.
func TestPsqlReadsRenderMessages(t *testing.T) {
	psqlPath, err := exec.LookPath("psql")
	if err != nil {
		t.Skip("psql not on PATH")
	}
	edge := startRefusalEdge(t, sniproxy.NewLimiter(defaultMaxConns, 0), nil)
	host, port, err := net.SplitHostPort(edge.addr)
	if err != nil {
		t.Fatal(err)
	}

	run := func(connStr string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, psqlPath, connStr)
		out, _ := cmd.CombinedOutput()
		return string(out)
	}

	t.Run("sslmode=disable", func(t *testing.T) {
		out := run(fmt.Sprintf("host=%s port=%s user=app dbname=app sslmode=disable", host, port))
		if !strings.Contains(out, "FATAL:  SSL/TLS required") {
			t.Fatalf("psql sslmode=disable output:\n%s\nwant FATAL:  SSL/TLS required", out)
		}
	})

	t.Run("IP with sslmode=require", func(t *testing.T) {
		out := run(fmt.Sprintf("host=%s port=%s user=app dbname=app sslmode=require", host, port))
		if !strings.Contains(out, "FATAL:  No SNI information found") {
			t.Fatalf("psql sslmode=require output:\n%s\nwant FATAL:  No SNI information found", out)
		}
	})

	t.Run("IP with default sslmode=prefer", func(t *testing.T) {
		out := run(fmt.Sprintf("host=%s port=%s user=app dbname=app sslmode=prefer", host, port))
		if !strings.Contains(out, "FATAL:  No SNI information found") ||
			!strings.Contains(out, "FATAL:  SSL/TLS required") {
			t.Fatalf("psql sslmode=prefer output:\n%s\nwant both No SNI information found and SSL/TLS required", out)
		}
	})
}
