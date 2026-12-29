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
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"golang.org/x/sys/unix"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const testRegionalSecretPass = "super-secret-kv-password-12345678"

type recordingLogger struct {
	mu      sync.Mutex
	entries []string
}

func (l *recordingLogger) Info(msg string, kvs ...any) {
	l.record(msg, kvs...)
}

func (l *recordingLogger) Error(err error, msg string, kvs ...any) {
	l.record(fmt.Sprintf("%s err=%v", msg, err), kvs...)
}

func (l *recordingLogger) record(msg string, kvs ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	b.WriteString(msg)
	for _, kv := range kvs {
		fmt.Fprintf(&b, " %v", kv)
	}
	l.entries = append(l.entries, b.String())
}

func (l *recordingLogger) contains(needle string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		if strings.Contains(e, needle) {
			return true
		}
	}
	return false
}

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pool *x509.CertPool
	pem  []byte
}

func newTestCA(t *testing.T) *testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "bex-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)
	return &testCA{cert: cert, key: key, pool: pool, pem: caPEM}
}

func (ca *testCA) issue(
	t *testing.T, cn string, serial int64, dnsNames ...string,
) (tls.Certificate, []byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return pair, certPEM, keyPEM
}

type mockValkeyTLSBackend struct {
	addr         string
	accepted     atomic.Int64
	lastAuthWire sync.Mutex
	seenAuths    []string
}

func startMockValkeyTLSBackend(
	t *testing.T, cert tls.Certificate, expectedUser string,
) *mockValkeyTLSBackend {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	m := &mockValkeyTLSBackend{addr: ln.Addr().String()}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			m.accepted.Add(1)
			go m.serveConn(conn, expectedUser, testRegionalSecretPass)
		}
	}()
	return m
}

func (m *mockValkeyTLSBackend) serveConn(c net.Conn, expectedUser, expectedPass string) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	authed := false
	for {
		var raw bytes.Buffer
		args, empty, err := readPreAuthRESPCommand(r, &raw)
		if err != nil {
			return
		}
		if empty {
			continue
		}
		switch strings.ToUpper(string(args[0])) {
		case "AUTH":
			m.recordAuth(raw.String())
			if len(args) == 3 && string(args[1]) == expectedUser && string(args[2]) == expectedPass {
				authed = true
				_, _ = io.WriteString(c, "+OK\r\n")
			} else {
				_, _ = io.WriteString(c, wrongPassReply)
			}
		case "HELLO":
			m.recordAuth(raw.String())
			user, _, hasAuth := parseHelloAuth(args)
			pass := ""
			for i := 2; i+2 < len(args); i++ {
				if strings.EqualFold(string(args[i]), "AUTH") {
					pass = string(args[i+2])
					break
				}
			}
			if hasAuth && user == expectedUser && pass == expectedPass {
				authed = true
				_, _ = io.WriteString(c, "+HELLO-OK\r\n")
			} else {
				_, _ = io.WriteString(c, wrongPassReply)
			}
		case "PING":
			if !authed {
				_, _ = io.WriteString(c, noAuthReply)
				continue
			}
			_, _ = io.WriteString(c, "+PONG\r\n")
		case "ECHO":
			if !authed || len(args) < 2 {
				_, _ = io.WriteString(c, noAuthReply)
				continue
			}
			_, _ = fmt.Fprintf(c, "$%d\r\n%s\r\n", len(args[1]), args[1])
		case "QUIT":
			_, _ = io.WriteString(c, "+OK\r\n")
			return
		default:
			_, _ = io.WriteString(c, "-ERR unknown command\r\n")
		}
	}
}

func (m *mockValkeyTLSBackend) recordAuth(wire string) {
	m.lastAuthWire.Lock()
	m.seenAuths = append(m.seenAuths, wire)
	m.lastAuthWire.Unlock()
}

func respCmd(parts ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(parts))
	for _, p := range parts {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(p), p)
	}
	return b.String()
}

type regionalFixture struct {
	t             *testing.T
	ca            *testCA
	router        *kvRouter
	registry      *prometheus.Registry
	logger        *recordingLogger
	limiter       *sniproxy.Limiter
	edge          *countingListener
	edgeAddr      string
	backendOne    *mockValkeyTLSBackend
	backendFra    *mockValkeyTLSBackend
	backendBadSAN *mockValkeyTLSBackend
}

func newRegionalFixture(t *testing.T) *regionalFixture {
	t.Helper()
	ca := newTestCA(t)
	_, platCertPEM, platKeyPEM := ca.issue(t, "platform-kv-regional", 10,
		"frankfurt-keyvalue.kv.bex.co",
		"ohio-keyvalue.kv.bex.co",
		"oregon-keyvalue.kv.bex.co",
		"singapore-keyvalue.kv.bex.co",
		"virginia-keyvalue.kv.bex.co",
	)
	dir := t.TempDir()
	certPath := filepath.Join(dir, "tls.crt")
	keyPath := filepath.Join(dir, "tls.key")
	if err := os.WriteFile(certPath, platCertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, platKeyPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	storeCert, _, _ := ca.issue(t, "red-one-store", 20, "red-one.kv.bex.co")
	backendOne := startMockValkeyTLSBackend(t, storeCert, "red-one")

	storeFraCert, _, _ := ca.issue(t, "red-fra-store", 21, "red-fra.kv.bex.co")
	backendFra := startMockValkeyTLSBackend(t, storeFraCert, "red-fra")

	storeTwoCert, _, _ := ca.issue(t, "red-two-store", 23, "red-two.kv.bex.co")
	backendTwo := startMockValkeyTLSBackend(t, storeTwoCert, "red-two")

	wrongSANStoreCert, _, _ := ca.issue(t, "red-badsan-store", 22, "red-other.kv.bex.co")
	backendBadSAN := startMockValkeyTLSBackend(t, wrongSANStoreCert, "red-badsan")

	router := newRouter("kv.bex.co")
	router.regional = &regionalTLSConfig{
		certs:           newCertReloader(certPath, keyPath),
		upstreamRootCAs: ca.pool,
	}
	addPublic := func(name, namespace, region, backendAddr string) {
		kv := &sniproxy.KeyValue{}
		kv.Name, kv.Namespace = name, namespace
		if region != "" {
			kv.Annotations = map[string]string{annotationRegion: region}
		}
		kv.Spec.Public, kv.Spec.Plan = true, "free"
		kv.Spec.IPAllowList = []sniproxy.IPAllowEntry{{CIDR: "203.0.113.0/24"}}
		kv.Status.ExternalHost = name + ".kv.bex.co"
		if err := router.Set(kv); err != nil {
			t.Fatal(err)
		}
		r := router.table[name]
		r.Backend = backendAddr
		router.table[name] = r
	}
	addPublic("red-one", "tea-one", "", backendOne.addr)
	addPublic("red-fra", "tea-one", "frankfurt", backendFra.addr)
	addPublic("red-badsan", "tea-one", "oregon", backendBadSAN.addr)
	addPublic("red-two", "tea-two", "ohio", backendTwo.addr)

	privKV := &sniproxy.KeyValue{}
	privKV.Name, privKV.Namespace = "red-priv", "tea-one"
	privKV.Spec.Public = false
	if err := router.Set(privKV); err != nil {
		t.Fatal(err)
	}

	registry := prometheus.NewRegistry()
	meter := sniproxy.NewByteMeter(registry, "kv_proxy", "key_value")
	limiter := sniproxy.NewLimiter(64, 0)
	limiter.SetHandshakeLimit(64)
	logger := &recordingLogger{}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	edge := listen(t)
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	go sniproxy.Serve(ctx, edge, limiter, meter, sniproxy.Drain{}, func(conn net.Conn) {
		handleConn(conn, router, meter, trusted, limiter, 0, 0, logger)
	}, nil)

	return &regionalFixture{
		t:             t,
		ca:            ca,
		router:        router,
		registry:      registry,
		logger:        logger,
		limiter:       limiter,
		edge:          edge,
		edgeAddr:      edge.Addr().String(),
		backendOne:    backendOne,
		backendFra:    backendFra,
		backendBadSAN: backendBadSAN,
	}
}

func (f *regionalFixture) dialTLS(source, serverName string, skipVerify bool) *tls.Conn {
	f.t.Helper()
	raw, err := net.Dial("tcp", f.edgeAddr)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() { _ = raw.Close() })
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(raw, "PROXY TCP4 %s 203.0.113.1 40000 6379\r\n", source); err != nil {
		f.t.Fatal(err)
	}
	client := tls.Client(raw, &tls.Config{
		RootCAs:            f.ca.pool,
		ServerName:         serverName,
		InsecureSkipVerify: skipVerify,
		MinVersion:         tls.VersionTLS12,
	})
	if err := client.Handshake(); err != nil {
		f.t.Fatalf("TLS handshake (sni=%q): %v", serverName, err)
	}
	return client
}

func readReplyLine(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	s, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	return s
}

func writeOrFatal(t *testing.T, w io.Writer, s string) {
	t.Helper()
	if _, err := io.WriteString(w, s); err != nil {
		t.Fatal(err)
	}
}

func TestAnnotationRegionMatchesCRDContract(t *testing.T) {
	if annotationRegion != appv1alpha1.AnnotationRegion {
		t.Fatalf("annotationRegion = %q, want %q", annotationRegion, appv1alpha1.AnnotationRegion)
	}
}

// TestRegionalRegionsMatchDatacenters pins the proxy's literal copies of
// datacenters.RenderRegions and datacenters.LegacyRegion (regional.go): the
// proxy stays uncoupled from lego/types so no edit there rolls it (ADR021
// §10), but effectiveRenderRegion must still agree with
// datacenters.EffectiveRegion on every region and on a store that records
// none, or a renamed region routes to the wrong regional endpoint.
func TestRegionalRegionsMatchDatacenters(t *testing.T) {
	if !slices.Equal(renderRegions, datacenters.RenderRegions) {
		t.Fatalf("renderRegions = %v, want datacenters.RenderRegions %v", renderRegions, datacenters.RenderRegions)
	}
	if legacyRegion != datacenters.LegacyRegion {
		t.Fatalf("legacyRegion = %q, want datacenters.LegacyRegion %q", legacyRegion, datacenters.LegacyRegion)
	}
	for _, region := range append(slices.Clone(datacenters.RenderRegions), "", "fsn1", "local-capd") {
		got := effectiveRenderRegion(map[string]string{annotationRegion: region})
		if want := datacenters.EffectiveRegion(region); got != want {
			t.Errorf("effectiveRenderRegion(%q) = %q, want datacenters.EffectiveRegion %q", region, got, want)
		}
	}
}

func TestRegionalAuthAndPassthroughProtocols(t *testing.T) {
	t.Parallel()
	f := newRegionalFixture(t)

	t.Run("RESP2 multibulk AUTH + pipelined PING", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		if cn := c.ConnectionState().PeerCertificates[0].Subject.CommonName; cn != "platform-kv-regional" {
			t.Fatalf("peer cert CN = %q, want platform-kv-regional", cn)
		}
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass)+respCmd("PING"))
		r := bufio.NewReader(c)
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("AUTH reply = %q, want +OK", got)
		}
		if got := readReplyLine(t, r); got != "+PONG\r\n" {
			t.Fatalf("pipelined PING reply = %q, want +PONG", got)
		}
		_ = c.Close()
	})

	t.Run("RESP3 HELLO 3 SETNAME AUTH case-insensitive SNI", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "FRANKFURT-KEYVALUE.KV.BEX.CO", false)
		writeOrFatal(t, c, respCmd("HELLO", "3", "SETNAME", "client", "AUTH", "red-fra", testRegionalSecretPass))
		r := bufio.NewReader(c)
		if got := readReplyLine(t, r); got != "+HELLO-OK\r\n" {
			t.Fatalf("HELLO reply = %q, want +HELLO-OK", got)
		}
		writeOrFatal(t, c, respCmd("PING"))
		if got := readReplyLine(t, r); got != "+PONG\r\n" {
			t.Fatalf("PING reply = %q, want +PONG", got)
		}
		_ = c.Close()
	})

	t.Run("inline quoted AUTH", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		writeOrFatal(t, c, fmt.Sprintf("auth \"red-one\" \"%s\"\r\n", testRegionalSecretPass))
		r := bufio.NewReader(c)
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("inline AUTH reply = %q, want +OK", got)
		}
		_ = c.Close()
	})

	t.Run("no-SNI TLS client routes by username", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "", true)
		if cn := c.ConnectionState().PeerCertificates[0].Subject.CommonName; cn != "platform-kv-regional" {
			t.Fatalf("peer cert CN = %q, want platform-kv-regional", cn)
		}
		writeOrFatal(t, c, respCmd("AUTH", "red-fra", testRegionalSecretPass))
		r := bufio.NewReader(c)
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("no-SNI AUTH reply = %q, want +OK", got)
		}
		_ = c.Close()
	})

	t.Run("legacy per-store SNI keeps end-to-end TLS passthrough", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "red-one.kv.bex.co", false)
		if cn := c.ConnectionState().PeerCertificates[0].Subject.CommonName; cn != "red-one-store" {
			t.Fatalf("passthrough peer cert CN = %q, want red-one-store", cn)
		}
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass))
		r := bufio.NewReader(c)
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("passthrough AUTH reply = %q, want +OK", got)
		}
		_ = c.Close()
	})

	t.Run("non-auth first commands get -NOAUTH then AUTH succeeds", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		for _, cmd := range []string{respCmd("PING"), "GET foo\r\n", respCmd("HELLO", "3")} {
			writeOrFatal(t, c, cmd)
			if got := readReplyLine(t, r); got != noAuthReply {
				t.Fatalf("cmd %q reply = %q, want %q", cmd, got, noAuthReply)
			}
		}
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("subsequent AUTH reply = %q, want +OK", got)
		}
		_ = c.Close()
	})
}

func TestRegionalSecurityBoundariesAndRefusals(t *testing.T) {
	t.Parallel()
	f := newRegionalFixture(t)

	t.Run("disallowed IP gets Render allowlist refusal without upstream dial", func(t *testing.T) {
		beforeAccepts := f.backendOne.accepted.Load()
		beforeRejects := counterValue(
			t, f.registry, "bex_kv_proxy_connections_rejected_total", "reason", rejectAllowList,
		)
		c := f.dialTLS(refusedSrc, "oregon-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != allowListRefusalReply {
			t.Fatalf("refused AUTH reply = %q, want %q", got, allowListRefusalReply)
		}
		writeOrFatal(t, c, respCmd("PING"))
		if got := readReplyLine(t, r); got != allowListRefusalReply {
			t.Fatalf("refused follow-up reply = %q, want %q", got, allowListRefusalReply)
		}
		_ = c.Close()
		if f.backendOne.accepted.Load() != beforeAccepts {
			t.Fatalf("refused IP dialed backend: accepts %d -> %d", beforeAccepts, f.backendOne.accepted.Load())
		}
		after := counterValue(
			t, f.registry, "bex_kv_proxy_connections_rejected_total", "reason", rejectAllowList,
		)
		if after != beforeRejects+1 {
			t.Fatalf("allowlist reject counter = %v, want %v", after, beforeRejects+1)
		}
	})

	t.Run("private store gets Render allowlist refusal without upstream dial", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		writeOrFatal(t, c, respCmd("AUTH", "red-priv", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != allowListRefusalReply {
			t.Fatalf("private store AUTH reply = %q, want %q", got, allowListRefusalReply)
		}
		_ = c.Close()
	})

	t.Run("wrong region SNI and unknown username get WRONGPASS without upstream dial", func(t *testing.T) {
		beforeOne := f.backendOne.accepted.Load()
		c := f.dialTLS(admittedSrc, "frankfurt-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != wrongPassReply {
			t.Fatalf("wrong region reply = %q, want %q", got, wrongPassReply)
		}
		writeOrFatal(t, c, respCmd("AUTH", "red-missing", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != wrongPassReply {
			t.Fatalf("unknown user reply = %q, want %q", got, wrongPassReply)
		}
		_ = c.Close()
		if f.backendOne.accepted.Load() != beforeOne {
			t.Fatal("wrong-region auth dialed backend")
		}
	})

	t.Run("upstream TLS certificate hostname mismatch fails closed", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		writeOrFatal(t, c, respCmd("AUTH", "red-badsan", testRegionalSecretPass))
		buf := make([]byte, 64)
		if n, err := c.Read(buf); err == nil {
			t.Fatalf("expected closed connection on bad upstream SAN, got %q", buf[:n])
		}
	})

	t.Run("oversized and malformed frames are closed without dialing backend", func(t *testing.T) {
		before := f.backendOne.accepted.Load()
		tooManyArgs := respCmd("PING", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10")
		tooLargeArg := respCmd("PING", strings.Repeat("a", maxPreAuthArgBytes+1))
		for _, payload := range []string{
			strings.Repeat("A", maxPreAuthArgBytes+100) + "\r\n",
			tooManyArgs,
			tooLargeArg,
			"*1\r\nnot-a-bulk\r\n",
		} {
			c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
			_, _ = io.WriteString(c, payload)
			buf := make([]byte, 64)
			if n, err := c.Read(buf); err == nil {
				t.Fatalf("payload %q: expected close, got %q", payload[:min(20, len(payload))], buf[:n])
			}
		}
		if f.backendOne.accepted.Load() != before {
			t.Fatal("malformed/oversized frame dialed backend")
		}
	})

	t.Run("AUTH arity, 1-arg AUTH, HELLO syntax error, and QUIT replies", func(t *testing.T) {
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		for _, tc := range []struct {
			cmd, want string
		}{
			{respCmd("AUTH", "only-password"), wrongPassReply},
			{respCmd("AUTH"), authArityReply},
			{respCmd("HELLO", "3", "AUTH", "red-one"), helloAuthSyntaxReply},
			{respCmd("HELLO", "3", "BOGUS"), helloSyntaxReply},
			{respCmd("QUIT"), okReply},
		} {
			writeOrFatal(t, c, tc.cmd)
			if got := readReplyLine(t, r); got != tc.want {
				t.Fatalf("cmd %q = %q, want %q", tc.cmd, got, tc.want)
			}
		}
		_ = c.Close()
	})

	t.Run("password never appears in proxy logs", func(t *testing.T) {
		if f.logger.contains(testRegionalSecretPass) {
			t.Fatal("secret password leaked into proxy logs")
		}
	})
}

func TestRegionalAdmissionAndEgressMetering(t *testing.T) {
	t.Parallel()
	f := newRegionalFixture(t)

	t.Run("egress metering counts regional backend->client bytes", func(t *testing.T) {
		const egressBytes = "bex_kv_proxy_egress_bytes_total"
		before := counterValue(t, f.registry, egressBytes, "resource_id", "red-one")
		c := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
		r := bufio.NewReader(c)
		writeOrFatal(t, c, respCmd("AUTH", "red-one", testRegionalSecretPass))
		if got := readReplyLine(t, r); got != "+OK\r\n" {
			t.Fatalf("AUTH reply = %q", got)
		}
		payload := strings.Repeat("x", 1024)
		writeOrFatal(t, c, respCmd("ECHO", payload))
		_ = readReplyLine(t, r)
		_ = readReplyLine(t, r)
		_ = c.Close()
		// A client can read the TLS bytes before the proxy records its write.
		deadline := time.Now().Add(5 * time.Second)
		for {
			delta := counterValue(t, f.registry, egressBytes, "resource_id", "red-one") - before
			if delta >= float64(len(payload)) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("egress delta = %v, want >= %d", delta, len(payload))
			}
			time.Sleep(5 * time.Millisecond)
		}
	})

	t.Run("route admission capacity limits regional connections", func(t *testing.T) {
		r := f.router.table["red-fra"]
		r.Capacity = 1
		f.router.table["red-fra"] = r

		c1 := f.dialTLS(admittedSrc, "frankfurt-keyvalue.kv.bex.co", false)
		r1 := bufio.NewReader(c1)
		writeOrFatal(t, c1, respCmd("AUTH", "red-fra", testRegionalSecretPass))
		if got := readReplyLine(t, r1); got != "+OK\r\n" {
			t.Fatalf("c1 AUTH = %q", got)
		}

		c2 := f.dialTLS(admittedSrc, "frankfurt-keyvalue.kv.bex.co", false)
		r2 := bufio.NewReader(c2)
		writeOrFatal(t, c2, respCmd("AUTH", "red-fra", testRegionalSecretPass))
		if got := readReplyLine(t, r2); got != maxClientsReply {
			t.Fatalf("c2 over-capacity reply = %q, want %q", got, maxClientsReply)
		}
		_ = c2.Close()
		_ = c1.Close()
	})
}

func counterValue(t *testing.T, reg *prometheus.Registry, metricName, labelName, labelVal string) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != metricName {
			continue
		}
		for _, m := range f.GetMetric() {
			if hasLabel(m, labelName, labelVal) {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func hasLabel(m *dto.Metric, k, v string) bool {
	for _, lp := range m.GetLabel() {
		if lp.GetName() == k && lp.GetValue() == v {
			return true
		}
	}
	return false
}

// authenticate signs client in to store over the regional endpoint and returns
// the first line it reads back.
func (f *regionalFixture) authenticate(client *tls.Conn, store string) string {
	f.t.Helper()
	writeOrFatal(f.t, client, respCmd("AUTH", store, testRegionalSecretPass))
	return readReplyLine(f.t, bufio.NewReader(client))
}

// TestAWorkspaceAtItsCapReadsValkeysRefusal: one workspace's stores share its
// cap, whether a client dials the store's own hostname or the regional one.
// Past it a regional client, whose TLS ends here, reads Valkey's own refusal,
// a store's own hostname closes, and another workspace's client is relayed.
func TestAWorkspaceAtItsCapReadsValkeysRefusal(t *testing.T) {
	t.Parallel()
	f := newRegionalFixture(t)
	f.limiter.SetWorkspaceLimit(3)

	for _, one := range []struct{ host, store string }{
		{"oregon-keyvalue", "red-one"}, {"frankfurt-keyvalue", "red-fra"}, {"red-one", "red-one"},
	} {
		client := f.dialTLS(admittedSrc, one.host+".kv.bex.co", false)
		if got := f.authenticate(client, one.store); got != "+OK\r\n" {
			t.Fatalf("%s to %s, within the workspace's 3, read %q", one.host, one.store, got)
		}
	}

	refused := f.dialTLS(admittedSrc, "frankfurt-keyvalue.kv.bex.co", false)
	if got := f.authenticate(refused, "red-fra"); got != maxClientsReply {
		t.Fatalf("the workspace's fourth client read %q, want %q", got, maxClientsReply)
	}
	raw, err := net.Dial("tcp", f.edgeAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
	writeOrFatal(t, raw, fmt.Sprintf("PROXY TCP4 %s 203.0.113.1 40000 6379\r\n", admittedSrc))
	shed := tls.Client(raw, &tls.Config{RootCAs: f.ca.pool, ServerName: "red-one.kv.bex.co"})
	if err := shed.Handshake(); err == nil {
		t.Fatal("a store's own hostname completed TLS past its workspace's cap")
	}
	if got := rejectedCount(t, f.registry, sniproxy.ScopeWorkspace); got != 2 {
		t.Fatalf("workspace rejections = %v, want 2", got)
	}

	other := f.dialTLS(admittedSrc, "ohio-keyvalue.kv.bex.co", false)
	if got := f.authenticate(other, "red-two"); got != "+OK\r\n" {
		t.Fatalf("another workspace's client read %q", got)
	}
}

// TestARegionalStreamBoundsWhatWaitsForItsClient: the relay's bound on what
// waits for a client that has stopped reading reaches the TCP socket under the
// TLS that ends here (sniproxy.CopyBidirectional).
func TestARegionalStreamBoundsWhatWaitsForItsClient(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("sockbuf sets Linux's socket options only")
	}
	t.Parallel()
	f := newRegionalFixture(t)
	client := f.dialTLS(admittedSrc, "oregon-keyvalue.kv.bex.co", false)
	if got := f.authenticate(client, "red-one"); got != "+OK\r\n" {
		t.Fatalf("AUTH read %q", got)
	}
	raw, err := f.edge.latest.Load().SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var limit int
	var optErr error
	if err := raw.Control(func(fd uintptr) {
		limit, optErr = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT)
	}); err != nil || optErr != nil {
		t.Fatal(err, optErr)
	}
	if limit <= 0 || limit > 64*1024 {
		t.Fatalf("a regional stream leaves up to %d bytes waiting for its client, want at most 64 KiB", limit)
	}
}
