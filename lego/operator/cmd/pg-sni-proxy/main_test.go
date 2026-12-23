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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
	"github.com/bex-co/bex/lego/types/tiers"
	"github.com/bex-co/bex/lego/types/tiers/connlimit"
)

// buildClientHello constructs a minimal TLS 1.3-shaped ClientHello record
// containing a single SNI extension for the given hostname. Used to exercise
// the shared SNI parser and TLS record reader paths.
func buildClientHello(sni string) []byte {
	// SNI extension data: list_len(2) + name_type(1) + name_len(2) + name
	sniData := make([]byte, 0, 3+len(sni))
	sniData = append(sniData, 0x00, byte(len(sni)>>8), byte(len(sni)))
	sniData = append(sniData, []byte(sni)...)
	listLen := len(sniData)
	sniExt := make([]byte, 0, 2+len(sniData))
	sniExt = append(sniExt, byte(listLen>>8), byte(listLen))
	sniExt = append(sniExt, sniData...)
	extLen := len(sniExt)
	// Extension: type(2) + len(2) + data
	ext := make([]byte, 0, 4+len(sniExt))
	ext = append(ext, 0x00, 0x00, byte(extLen>>8), byte(extLen))
	ext = append(ext, sniExt...)

	// Extensions block: total_len(2) + extensions
	exts := make([]byte, 0, 2+len(ext))
	exts = append(exts, byte(len(ext)>>8), byte(len(ext)))
	exts = append(exts, ext...)

	// Minimal ClientHello body:
	// legacy_version(2) + random(32) + session_id_len(1) +
	// cipher_suites_len(2) + cipher_suite(2) + comp_methods_len(1) + comp_method(1) + extensions
	chBody := make([]byte, 34, 41+len(exts)) // version + random
	chBody[0] = 0x03
	chBody[1] = 0x03
	chBody = append(chBody, 0x00)       // session_id_len = 0
	chBody = append(chBody, 0x00, 0x02) // cipher_suites_len = 2
	chBody = append(chBody, 0x00, 0x2f) // TLS_RSA_WITH_AES_128_CBC_SHA
	chBody = append(chBody, 0x01, 0x00) // compression_methods: 1 byte, null
	chBody = append(chBody, exts...)

	// Handshake header: type(1) + length(3)
	hsLen := len(chBody)
	hs := make([]byte, 0, 4+len(chBody))
	hs = append(hs, 0x01, byte(hsLen>>16), byte(hsLen>>8), byte(hsLen))
	hs = append(hs, chBody...)

	// TLS record header: content_type(1) + version(2) + length(2)
	rec := make([]byte, 5+len(hs))
	rec[0] = 0x16 // Handshake
	rec[1] = 0x03
	rec[2] = 0x01
	binary.BigEndian.PutUint16(rec[3:5], uint16(len(hs)))
	copy(rec[5:], hs)
	return rec
}

func TestExtractSNI(t *testing.T) {
	tests := []string{
		"mydb.db.bex.co",
		"mydb-pool.db.bex.co",
		"mydb-ro-east.db.bex.co",
	}
	for _, sni := range tests {
		t.Run(sni, func(t *testing.T) {
			record := buildClientHello(sni)
			got, err := sniproxy.ExtractSNI(record)
			if err != nil {
				t.Fatalf("ExtractSNI() error: %v", err)
			}
			if got != sni {
				t.Errorf("ExtractSNI() = %q, want %q", got, sni)
			}
		})
	}
}

func TestExtractSNI_InvalidInputs(t *testing.T) {
	if sni, _ := sniproxy.ExtractSNI([]byte{0x15, 0, 0, 0, 0}); sni != "" {
		t.Error("expected empty SNI for non-handshake record")
	}
	if sni, err := sniproxy.ExtractSNI(nil); err == nil || sni != "" {
		t.Error("expected error for nil record")
	}
}

// TestRouterResolveWorkspaceLayer pins w9/m388: the workspace layer is a third
// AND. A source the database's own rules and its environment admit is refused
// once the workspace's rules leave it out, on every hostname variant; the
// deny-all placeholder an empty workspace rule list projects refuses
// everyone; clearing the layer restores the route.
func TestRouterResolveWorkspaceLayer(t *testing.T) {
	r := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: "mydb", Namespace: "tenant-ns",
		},
		Spec: sniproxy.DatabaseSpec{
			Public: true, Pooler: true,
			ReadReplicas:           []sniproxy.DatabaseReadReplica{{Name: "east"}},
			IPAllowList:            []sniproxy.IPAllowEntry{{CIDR: "203.0.113.0/24"}},
			EnvironmentIPAllowList: []string{"203.0.113.0/28"},
			WorkspaceIPAllowList:   []string{"198.51.100.0/24"},
		},
	}
	source := netip.MustParseAddr("203.0.113.9")
	set := func() {
		t.Helper()
		if err := r.Set(db); err != nil {
			t.Fatal(err)
		}
	}
	set()
	for _, sni := range []string{"mydb.db.bex.co", "mydb-pool.db.bex.co", "mydb-ro-east.db.bex.co"} {
		if _, ok := r.resolve(sni, source); ok {
			t.Errorf("resolve(%s) admitted a source the workspace layer refuses", sni)
		}
	}
	db.Spec.WorkspaceIPAllowList = []string{"203.0.113.8/29"}
	set()
	if _, ok := r.resolve("mydb.db.bex.co", source); !ok {
		t.Error("a source every layer admits did not resolve")
	}
	db.Spec.WorkspaceIPAllowList = []string{"255.255.255.255/32"}
	set()
	if _, ok := r.resolve("mydb.db.bex.co", source); ok {
		t.Error("the workspace deny-all placeholder admitted a source")
	}
	db.Spec.WorkspaceIPAllowList = nil
	set()
	if _, ok := r.resolve("mydb.db.bex.co", source); !ok {
		t.Error("clearing the workspace layer did not restore the route")
	}
	db.Spec.WorkspaceIPAllowList = []string{"broken"}
	if err := r.Set(db); err == nil || r.Healthy() {
		t.Error("an invalid workspace allowlist must fail source health")
	}
	if _, ok := r.resolve("mydb.db.bex.co", source); ok {
		t.Error("a database with an invalid workspace layer still routes")
	}
}

func TestRouterResolve(t *testing.T) {
	r := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: "mydb", Namespace: "tenant-ns",
		},
		Spec: sniproxy.DatabaseSpec{
			Public: true, Pooler: true,
			ReadReplicas:           []sniproxy.DatabaseReadReplica{{Name: "east"}, {Name: "reader-a"}, {Name: "Reports_EU"}},
			IPAllowList:            []sniproxy.IPAllowEntry{{CIDR: "203.0.113.0/24"}},
			EnvironmentIPAllowList: []string{"203.0.113.0/28"},
		},
	}
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	// A name admitted before 2026-10-19 that forms no DNS label routes under
	// its digest and is still metered under its id.
	legacy := sniproxy.ReadReplicaServiceName("mydb", "Reports_EU")
	legacyPool := sniproxy.ReadReplicaPoolerName("mydb", "Reports_EU")

	tests := []struct {
		sni    string
		want   string
		wantOk bool
		// metered is the id the route's egress counts under (w6/261).
		metered string
	}{
		{"mydb.db.bex.co", "mydb-rw.tenant-ns.svc.cluster.local:5432", true, "mydb"},
		{"mydb-pool.db.bex.co", "mydb-pooler.tenant-ns.svc.cluster.local:5432", true, "mydb"},
		// Each replica's own instance and its own PgBouncer (w6/m467), never
		// a Service it shares with another replica or the HA standby, and
		// each meters under the replica's own id, as Render gives each
		// replica its own bandwidth.
		{"mydb-ro-east.db.bex.co", "mydb-ro-east.tenant-ns.svc.cluster.local:5432", true, "mydb-ro-east"},
		{"mydb-ro-reader-a.db.bex.co", "mydb-ro-reader-a.tenant-ns.svc.cluster.local:5432", true, "mydb-ro-reader-a"},
		{"mydb-rp-east.db.bex.co", "mydb-rp-east.tenant-ns.svc.cluster.local:5432", true, "mydb-ro-east"},
		{"mydb-rp-reader-a.db.bex.co", "mydb-rp-reader-a.tenant-ns.svc.cluster.local:5432", true, "mydb-ro-reader-a"},
		{legacy + ".db.bex.co", legacy + ".tenant-ns.svc.cluster.local:5432", true, "mydb-ro-Reports_EU"},
		{legacyPool + ".db.bex.co", legacyPool + ".tenant-ns.svc.cluster.local:5432", true, "mydb-ro-Reports_EU"},
		// The shared labels of w6/m458 are gone.
		{"mydb-pool-ro.db.bex.co", "", false, ""},
		{"mydb-ro.db.bex.co", "", false, ""},
		{"unknown.db.bex.co", "", false, ""},
		{"mydb.wrong.domain", "", false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.sni, func(t *testing.T) {
			got, ok := r.resolve(tt.sni, netip.MustParseAddr("203.0.113.9"))
			if ok != tt.wantOk {
				t.Fatalf("resolve(%q) ok = %v, want %v", tt.sni, ok, tt.wantOk)
			}
			if got.Backend != tt.want {
				t.Errorf("resolve(%q) backend = %q, want %q", tt.sni, got.Backend, tt.want)
			}
			if got.Metered != tt.metered {
				t.Errorf("resolve(%q) Metered = %q, want %q", tt.sni, got.Metered, tt.metered)
			}
		})
	}

	// Deletion removes the entry.
	r.Delete("mydb")
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("203.0.113.9")); ok {
		t.Error("expected resolve to fail after delete")
	}
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("198.51.100.9")); ok {
		t.Error("non-allowlisted source resolved")
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("203.0.113.20")); ok {
		t.Error("source outside the environment allowlist resolved")
	}
	db.Spec.IPAllowList = append(db.Spec.IPAllowList, sniproxy.IPAllowEntry{CIDR: "2001:db8::/32"})
	db.Spec.EnvironmentIPAllowList = append(db.Spec.EnvironmentIPAllowList, "2001:db8:1::/48")
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		if !tt.wantOk {
			continue
		}
		for _, source := range []struct {
			ip   string
			want bool
		}{
			{"2001:db8:1::9", true},
			{"2001:db8:2::9", false},
			{"2001:db9::9", false},
		} {
			if _, ok := r.resolve(tt.sni, netip.MustParseAddr(source.ip)); ok != source.want {
				t.Errorf("resolve(%s, %s) = %v, want %v", tt.sni, source.ip, ok, source.want)
			}
		}
	}
	// Explicit clears disable publication. Preserve the empty-layer meaning
	// for legacy public CRs, including their inherited environment restriction.
	db.Spec.IPAllowList = nil
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("203.0.113.20")); ok {
		t.Error("empty resource layer bypassed the environment allowlist")
	}
	db.Spec.EnvironmentIPAllowList = nil
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("198.51.100.9")); !ok {
		t.Error("legacy public/empty resource lost its unrestricted route")
	}
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("203.0.113.9")); !ok {
		t.Error("clearing the workspace layer did not restore the route")
	}
	db.Spec.WorkspaceIPAllowList = []string{"broken"}
	if err := r.Set(db); err == nil {
		t.Error("an invalid workspace allowlist must fail source health")
	}
	db.Spec.WorkspaceIPAllowList = nil
	db.Spec.IPAllowList = []sniproxy.IPAllowEntry{{CIDR: "broken"}}
	if err := r.Set(db); err == nil {
		t.Error("invalid allowlist must fail source health")
	}
	valid := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "valid", Namespace: "ns"},
		Spec:       sniproxy.DatabaseSpec{Public: true},
	}
	if err := r.Set(valid); err != nil {
		t.Fatal(err)
	}
	if r.Healthy() {
		t.Error("a later valid reconcile masked another Database's invalid route")
	}
	r.Delete(db.Name)
	if !r.Healthy() {
		t.Error("deleting the invalid Database did not restore source health")
	}
}

// Exercise the actual TCP/TLS forwarding boundary for every PostgreSQL name.
// The controlled TLS peer echoes a probe; datastore authentication and SQL are
// separately covered by live acceptance. A rejected route must close before
// TLS completes, while the same backend and certificate remain usable. Each
// name's egress counts under its id: the Postgres's for its own and its
// pooler's host, the replica's for both of the replica's (w6/261).
func TestPublicAccessWithdrawalClosesDatabaseTLSRoutes(t *testing.T) {
	hosts := []string{"mydb.db.bex.co", "mydb-pool.db.bex.co", "mydb-ro-east.db.bex.co", "mydb-rp-east.db.bex.co"}
	certificate, roots := databaseTestCertificate(t, hosts)
	backend, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	backendDone := make(chan struct{})
	go func() {
		defer close(backendDone)
		for {
			conn, err := backend.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			request := make([]byte, len("probe\n"))
			if _, err := io.ReadFull(conn, request); err == nil && string(request) == "probe\n" {
				_, _ = conn.Write([]byte("42\n"))
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = backend.Close()
		select {
		case <-backendDone:
		case <-time.After(5 * time.Second):
			t.Error("TLS backend did not stop")
		}
	})
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = proxy.Close() }()
	router := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "default"},
		Spec: sniproxy.DatabaseSpec{
			Public: true, Pooler: true,
			ReadReplicas: []sniproxy.DatabaseReadReplica{{Name: "east"}},
			IPAllowList:  []sniproxy.IPAllowEntry{{CIDR: "127.0.0.1/32"}},
		},
	}
	apply := func() {
		t.Helper()
		if err := router.Set(db); err != nil {
			t.Fatal(err)
		}
		// Substitute the hermetic backend for cluster DNS without changing
		// route membership or allowlist admission built by router.set.
		router.mu.Lock()
		for _, routes := range router.hosts {
			for i := range routes {
				routes[i].backend = backend.Addr().String()
			}
		}
		router.mu.Unlock()
	}
	registry := prometheus.NewRegistry()
	meter := sniproxy.NewByteMeter(registry, "pg_proxy", "postgres")
	probe := func(host string, throughProxy, wantAllowed bool) {
		t.Helper()
		address := backend.Addr().String()
		var handled chan struct{}
		if throughProxy {
			address = proxy.Addr().String()
			handled = make(chan struct{})
			go func() {
				defer close(handled)
				conn, err := proxy.Accept()
				if err == nil {
					handleConn(conn, router, meter, nil, sniproxy.NewLimiter(0, 0), nil, 0, 0, testLogger{})
				}
			}()
		}
		raw, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = raw.Close()
			if handled != nil {
				select {
				case <-handled:
				case <-time.After(5 * time.Second):
					t.Error("proxy connection did not stop")
				}
			}
		}()
		_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
		client := tls.Client(raw, &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12})
		err = client.Handshake()
		if !wantAllowed {
			if err == nil {
				t.Fatalf("%s completed TLS after external access was cleared", host)
			}
			if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				t.Fatalf("%s timed out instead of closing the withdrawn route: %v", host, err)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s TLS handshake: %v", host, err)
		}
		if _, err := client.Write([]byte("probe\n")); err != nil {
			t.Fatal(err)
		}
		response := make([]byte, len("42\n"))
		if _, err := io.ReadFull(client, response); err != nil || string(response) != "42\n" {
			t.Fatalf("%s transport response = %q, error %v", host, response, err)
		}
	}
	apply()
	metered := map[string]string{
		"mydb.db.bex.co": "mydb", "mydb-pool.db.bex.co": "mydb",
		"mydb-ro-east.db.bex.co": "mydb-ro-east", "mydb-rp-east.db.bex.co": "mydb-ro-east",
	}
	for _, host := range hosts {
		before := meteredEgress(t, registry)
		probe(host, true, true)
		onlyGrew(t, host, before, meteredEgress(t, registry), metered[host])
	}
	onlyGrew(t, "every host", nil, meteredEgress(t, registry), "mydb", "mydb-ro-east")
	db.Spec.Public = false
	db.Spec.IPAllowList = nil
	apply()
	for _, host := range hosts {
		probe(host, true, false)
		probe(host, false, true)
	}
	db.Spec.Public = true
	db.Spec.IPAllowList = []sniproxy.IPAllowEntry{{CIDR: "127.0.0.1/32"}}
	apply()
	for _, host := range hosts {
		probe(host, true, true)
	}
}

// onlyGrew checks that what host's connections served grew the egress of the
// ids want, sorted, and of no other id.
func onlyGrew(t *testing.T, host string, before, after map[string]float64, want ...string) {
	t.Helper()
	var grew []string
	for id, served := range after {
		if served > before[id] {
			grew = append(grew, id)
		}
	}
	slices.Sort(grew)
	if !slices.Equal(grew, want) {
		t.Errorf("%s grew the egress of %v (%v → %v), want only %v's", host, grew, before, after, want)
	}
}

// meteredEgress is each resource_id's postgres egress on registry.
func meteredEgress(t *testing.T, registry *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, family := range families {
		if family.GetName() != "bex_pg_proxy_egress_bytes_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "resource_id" {
					out[label.GetValue()] = metric.GetCounter().GetValue()
				}
			}
		}
	}
	return out
}

type testLogger struct{}

func (testLogger) Info(string, ...any)         {}
func (testLogger) Error(error, string, ...any) {}

func databaseTestCertificate(t *testing.T, hosts []string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: hosts,
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}

// TestRouterHostnameIndexIsExact pins codex-security round 12, finding 9: the
// precomputed hostname index must track the route table exactly — variants
// disappear when the route is deleted or re-set without them, a re-set replaces
// (never duplicates) a database's variants, and a degenerate label claimed by
// two databases falls through to the surviving claim. Unknown labels then cost
// one map miss instead of an O(databases) scan under the read lock.
func TestRouterHostnameIndexIsExact(t *testing.T) {
	r := newRouter("db.bex.co")
	route := func(name string, pooler bool, replicas ...string) *sniproxy.Database {
		spec := sniproxy.DatabaseSpec{Public: true, Pooler: pooler}
		for _, rep := range replicas {
			spec.ReadReplicas = append(spec.ReadReplicas, sniproxy.DatabaseReadReplica{Name: rep})
		}
		return &sniproxy.Database{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "ns-" + name},
			Spec:       spec,
		}
	}
	src := netip.MustParseAddr("10.0.0.1")

	if err := r.Set(route("mydb", true, "east")); err != nil {
		t.Fatal(err)
	}
	// Re-set WITHOUT pooler or replicas: the -pool and -ro- labels must be gone,
	// not linger from the previous reconcile.
	if err := r.Set(route("mydb", false)); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb-pool.db.bex.co", src); ok {
		t.Error("-pool label survived a re-set that disabled the pooler")
	}
	if _, ok := r.resolve("mydb-ro-east.db.bex.co", src); ok {
		t.Error("-ro-<replica> label survived a re-set that dropped the replica")
	}
	if _, ok := r.resolve("mydb-rp-east.db.bex.co", src); ok {
		t.Error("-rp-<replica> label survived a re-set that disabled the pooler")
	}
	// Removing one replica leaves the other's labels: each is its own route.
	if err := r.Set(route("mydb", true, "east", "west")); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(route("mydb", true, "west")); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"mydb-ro-east", "mydb-rp-east"} {
		if _, ok := r.resolve(gone+".db.bex.co", src); ok {
			t.Errorf("%s resolved after the replica was removed", gone)
		}
	}
	for _, kept := range []string{"mydb-ro-west", "mydb-rp-west"} {
		if got, ok := r.resolve(kept+".db.bex.co", src); !ok || got.Backend != kept+".ns-mydb.svc.cluster.local:5432" {
			t.Errorf("%s = %+v, %v after the other replica was removed", kept, got, ok)
		}
	}
	// Pooled without replicas: there is no replica PgBouncer to route to.
	if err := r.Set(route("mydb", true)); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb-rp-west.db.bex.co", src); ok {
		t.Error("-rp-<replica> label resolved for a database without read replicas")
	}
	if _, ok := r.resolve("mydb-pool.db.bex.co", src); !ok {
		t.Error("-pool label missing for a pooled database")
	}
	if err := r.Set(route("mydb", false)); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", src); !ok {
		t.Error("rw label missing after re-set")
	}

	// Deleting one database leaves a DIFFERENT database's claim to the same
	// degenerate label intact (db "x" with pooler vs a database named "x-pool").
	if err := r.Set(route("x", true)); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(route("x-pool", false)); err != nil {
		t.Fatal(err)
	}
	got, ok := r.resolve("x-pool.db.bex.co", src)
	if !ok || got.Backend != "x-pooler.ns-x.svc.cluster.local:5432" {
		t.Fatalf("degenerate label = %v ok=%v, want x's pooler route first", got.Backend, ok)
	}
	r.Delete("x")
	got, ok = r.resolve("x-pool.db.bex.co", src)
	if !ok || got.Backend != "x-pool-rw.ns-x-pool.svc.cluster.local:5432" {
		t.Fatalf("degenerate label after delete = %v ok=%v, want x-pool's own rw route", got.Backend, ok)
	}
	if len(r.hosts["x-pool"]) != 1 {
		t.Fatalf("x-pool label candidates = %v, want only x-pool's own", r.hosts["x-pool"])
	}

	// A deleted database leaves no label residue at all.
	r.Delete("mydb")
	if len(r.hosts) != 1 { // only "x-pool" remains
		t.Fatalf("host index after deletes = %v, want only [x-pool]", r.hosts)
	}
}

func TestTrustedProxySourceRoutesDatabaseAllowlist(t *testing.T) {
	router := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name: "mydb", Namespace: "tenant-ns",
		},
		Spec: sniproxy.DatabaseSpec{
			Public:                 true,
			IPAllowList:            []sniproxy.IPAllowEntry{{CIDR: "203.0.113.9/32"}},
			EnvironmentIPAllowList: []string{"203.0.113.0/24"},
		},
	}
	if err := router.Set(db); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(strings.NewReader("PROXY TCP4 203.0.113.9 49.12.20.236 49152 5432\r\n"))
	source, err := sniproxy.ReadProxySource(
		reader,
		&net.TCPAddr{IP: net.ParseIP("10.10.0.7"), Port: 32123},
		[]netip.Prefix{netip.MustParsePrefix("10.10.0.7/32")},
	)
	if err != nil {
		t.Fatal(err)
	}
	route, ok := router.resolve("mydb.db.bex.co", source)
	if !ok {
		t.Fatalf("trusted original source %s did not pass both allowlist layers", source)
	}
	if route.Route != "tenant-ns/mydb/mydb" || route.Capacity != 200 {
		t.Fatalf("admission = %q (%d), want tenant-ns/mydb/mydb at twice free's 100", route.Route, route.Capacity)
	}
}

// TestRouterCarriesEachRoutesCapacityFromThePlan pins w6/m457: every public
// hostname of a database is its own admission bucket, sized at twice the limit
// of the server behind it. The primary and each replica take the plan's
// max_connections (every plan, so a tier added later is admitted by its own
// figure); every pooler, the primary's and each replica's own (w6/m467), takes
// PgBouncer's client limit. A plan change reaches the route on the next watch
// event. The proxy reads the figure from tiers/connlimit and the operator from
// tiers (w6/154), so every plan either names is checked against the operator's.
func TestRouterCarriesEachRoutesCapacityFromThePlan(t *testing.T) {
	source := netip.MustParseAddr("203.0.113.9")
	plans := append(tiers.Postgres.IDs(), connlimit.Postgres.Plans()...)
	for _, plan := range append(plans, "", "unknown-plan") {
		router := newRouter("db.bex.co")
		db := &sniproxy.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "tenant-ns"},
			Spec: sniproxy.DatabaseSpec{
				Public: true, Plan: plan, Pooler: true,
				ReadReplicas: []sniproxy.DatabaseReadReplica{{Name: "r1"}, {Name: "r2"}},
			},
		}
		if err := router.Set(db); err != nil {
			t.Fatal(err)
		}
		server := sniproxy.RouteCapacity(tiers.Postgres.Resolve(plan).MaxConnections)
		want := map[string]dbRoute{
			"mydb":       {Route: "tenant-ns/mydb/mydb", Capacity: server},
			"mydb-pool":  {Route: "tenant-ns/mydb/mydb-pool", Capacity: 60000},
			"mydb-ro-r1": {Route: "tenant-ns/mydb/mydb-ro-r1", Capacity: server},
			"mydb-ro-r2": {Route: "tenant-ns/mydb/mydb-ro-r2", Capacity: server},
			"mydb-rp-r1": {Route: "tenant-ns/mydb/mydb-rp-r1", Capacity: 60000},
			"mydb-rp-r2": {Route: "tenant-ns/mydb/mydb-rp-r2", Capacity: 60000},
		}
		for label, w := range want {
			route, ok := router.resolve(label+".db.bex.co", source)
			if !ok {
				t.Fatalf("plan %q: %s did not resolve", plan, label)
			}
			if route.Route != w.Route || route.Capacity != w.Capacity {
				t.Errorf("plan %q: %s admits %q (%d), want %q (%d)", plan, label, route.Route, route.Capacity, w.Route, w.Capacity)
			}
		}
		if plan == "basic-256mb" && server != 200 {
			t.Errorf("basic-256mb's primary admits %d, want twice Render's 100", server)
		}
	}
}

// TestARenamedReplicaKeepsItsHostsAndMeter (w6/m1160): a replica renamed
// from "a" to "b" keeps "a" as its key, and pg-sni-proxy routes its two
// labels and meters its egress under the key, as the operator names the
// Services behind them; the new name routes nowhere.
func TestARenamedReplicaKeepsItsHostsAndMeter(t *testing.T) {
	source := netip.MustParseAddr("203.0.113.9")
	router := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "tenant-ns"},
		Spec: sniproxy.DatabaseSpec{
			Public: true, Pooler: true,
			ReadReplicas: []sniproxy.DatabaseReadReplica{{Name: "b", Key: "a"}},
		},
	}
	if err := router.Set(db); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"mydb-ro-a", "mydb-rp-a"} {
		route, ok := router.resolve(label+".db.bex.co", source)
		if !ok {
			t.Fatalf("%s did not resolve", label)
		}
		if want := "tenant-ns/mydb/" + label; route.Route != want || route.Metered != "mydb-ro-a" ||
			route.Backend != label+".tenant-ns.svc.cluster.local:5432" {
			t.Errorf("%s = %+v, want route %q metered as mydb-ro-a to its own Service", label, route, want)
		}
	}
	for _, label := range []string{"mydb-ro-b", "mydb-rp-b"} {
		if route, ok := router.resolve(label+".db.bex.co", source); ok {
			t.Errorf("the replica's new name %s routes to %+v", label, route)
		}
	}
}

func TestReadTLSRecord_DirectTLS(t *testing.T) {
	// Simulate the direct-TLS path: first 8 bytes already peeked, rest from reader.
	record := buildClientHello("test.db.bex.co")
	initial := record[:8]
	rest := record[8:]

	got, err := sniproxy.ReadTLSRecord(bytes.NewReader(rest), initial)
	if err != nil {
		t.Fatalf("ReadTLSRecord() error: %v", err)
	}
	if !bytes.Equal(got, record) {
		t.Errorf("ReadTLSRecord() = %d bytes, want %d", len(got), len(record))
	}

	sni, err := sniproxy.ExtractSNI(got)
	if err != nil {
		t.Fatalf("ExtractSNI() after ReadTLSRecord: %v", err)
	}
	if sni != "test.db.bex.co" {
		t.Errorf("SNI from reassembled record = %q, want %q", sni, "test.db.bex.co")
	}
}

func TestReadTLSRecord_FreshStart(t *testing.T) {
	// Simulate the SSLRequest path: no bytes pre-peeked, read from scratch.
	record := buildClientHello("fresh.db.bex.co")

	got, err := sniproxy.ReadTLSRecord(bytes.NewReader(record), nil)
	if err != nil {
		t.Fatalf("ReadTLSRecord() error: %v", err)
	}
	if !bytes.Equal(got, record) {
		t.Errorf("ReadTLSRecord() bytes mismatch: got %d, want %d", len(got), len(record))
	}
}

func TestRouterResolve_EmptyDomain(t *testing.T) {
	r := newRouter("")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "ns"},
		Spec:       sniproxy.DatabaseSpec{Public: true},
	}
	if err := r.Set(db); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.resolve("mydb.db.bex.co", netip.MustParseAddr("1.1.1.1")); ok {
		t.Error("resolve should fail when domain is empty")
	}
}

// w21/m394 t017 (R25-13): the client's read deadline is cleared once its SNI is
// resolved, and the proxy then waited for the backend's answer to its SSLRequest
// with no deadline of its own. A backend that accepts the connection and never
// answers pinned the global, source and route slots for ever, after the client
// had gone.
func TestStalledBackendSSLReplyReleasesTheSlots(t *testing.T) {
	stalled, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan struct{}, 1)
	var held []net.Conn
	var heldMu sync.Mutex
	go func() {
		for {
			conn, err := stalled.Accept()
			if err != nil {
				return
			}
			heldMu.Lock()
			held = append(held, conn)
			heldMu.Unlock()
			select {
			case accepted <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(func() {
		_ = stalled.Close()
		heldMu.Lock()
		defer heldMu.Unlock()
		for _, conn := range held {
			_ = conn.Close()
		}
	})

	router := newRouter("db.bex.co")
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "default"},
		Spec:       sniproxy.DatabaseSpec{Public: true, IPAllowList: []sniproxy.IPAllowEntry{{CIDR: "127.0.0.1/32"}}},
	}
	if err := router.Set(db); err != nil {
		t.Fatal(err)
	}
	router.mu.Lock()
	for _, routes := range router.hosts {
		for i := range routes {
			routes[i].backend = stalled.Addr().String()
		}
	}
	router.mu.Unlock()

	previous := backendSSLReplyTimeout
	backendSSLReplyTimeout = 300 * time.Millisecond
	t.Cleanup(func() { backendSSLReplyTimeout = previous })

	limiter := sniproxy.NewLimiter(2, 2)
	meter := sniproxy.NewByteMeter(prometheus.NewRegistry(), "pg_proxy", "postgres")
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		conn, err := proxy.Accept()
		if err == nil {
			handleConn(conn, router, meter, nil, limiter, nil, 0, 0, testLogger{})
		}
	}()

	client, err := net.Dial("tcp", proxy.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	sslRequest := make([]byte, 8)
	binary.BigEndian.PutUint32(sslRequest[0:4], uint32(sslRequestLen))
	binary.BigEndian.PutUint32(sslRequest[4:8], uint32(sslRequestMagic))
	if _, err := client.Write(sslRequest); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 1)
	if _, err := io.ReadFull(client, reply); err != nil || reply[0] != sslByte {
		t.Fatalf("proxy's SSLRequest answer = %v, %v", reply, err)
	}
	if _, err := client.Write(buildClientHello("mydb.db.bex.co")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("the proxy never dialled the stalled backend")
	}
	_ = client.Close() // the client leaves; the backend still says nothing

	select {
	case <-handled:
	case <-time.After(3 * time.Second):
		t.Fatal("the connection still holds its slots long after the backend failed to answer the SSLRequest")
	}
	// Every slot is free again.
	for range 2 {
		if _, ok := limiter.AcquireGlobal(); !ok {
			t.Fatal("a global slot is still held")
		}
	}
	if _, ok := limiter.AcquireRoute("default/mydb/mydb", 1); !ok {
		t.Fatal("the route's slot is still held")
	}
}
