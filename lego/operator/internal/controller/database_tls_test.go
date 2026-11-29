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

package controller

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"maps"
	"math/big"
	"net"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestDatabaseTLSFloorAndSuites (w6/m723): every primary Cluster and read
// replica Cluster projects ssl_min_protocol_version=TLSv1.2,
// ssl_max_protocol_version=TLSv1.3, and Render's TLS 1.2 ECDHE AEAD cipher
// suites plus their ECDHE-ECDSA counterparts; legacy declared spellings are
// dropped while unrelated parameters stay identical; and every Pooler projects
// client_tls_ciphers to the same list without setting client_tls_protocols
// (which CNPG v1.30.1's admission webhook rejects).
func TestDatabaseTLSFloorAndSuites(t *testing.T) {
	const wantCiphers = "ECDHE-RSA-AES128-GCM-SHA256:ECDHE-RSA-CHACHA20-POLY1305:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-ECDSA-AES256-GCM-SHA384"

	declarations := []map[string]string{
		nil,
		{
			"ssl_min_protocol_version": "TLSv1.3",
			"ssl_max_protocol_version": "TLSv1.2",
			"ssl_ciphers":              "ALL",
		},
		{
			" SSL_Min_Protocol_Version ": "TLSv1.1",
			"SSL_MAX_PROTOCOL_VERSION":   "TLSv1.2",
			" Ssl_Ciphers ":              "HIGH:!aNULL",
			"work_mem":                   "8MB",
		},
	}

	plan := tiers.Postgres.Resolve("basic-1gb")
	for _, operand := range []string{"upstream", "bex"} {
		t.Run(operand, func(t *testing.T) {
			if operand == "bex" {
				withBexOperands(t, map[string]string{"18": "ghcr.io/bex-co/bex-operator:18.0-postgres-abc@sha256:0123"})
			}
			var baseline map[string]any
			for _, declared := range declarations {
				spec := cnpgClusterSpec(clusterParams{
					plan:       plan,
					storageGB:  10,
					version:    "18",
					dbname:     "app",
					owner:      "app",
					parameters: declared,
				})
				params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
				if params["ssl_min_protocol_version"] != "TLSv1.2" {
					t.Errorf("declared %v: ssl_min_protocol_version = %v, want TLSv1.2", declared, params["ssl_min_protocol_version"])
				}
				if params["ssl_max_protocol_version"] != "TLSv1.3" {
					t.Errorf("declared %v: ssl_max_protocol_version = %v, want TLSv1.3", declared, params["ssl_max_protocol_version"])
				}
				if params["ssl_ciphers"] != wantCiphers {
					t.Errorf("declared %v: ssl_ciphers = %v, want %q", declared, params["ssl_ciphers"], wantCiphers)
				}
				for name := range params {
					lower := strings.ToLower(strings.TrimSpace(name))
					if postgresTLSParameter(lower) && name != lower {
						t.Errorf("declared %v: legacy spelling %q leaked into postgresql.parameters", declared, name)
					}
				}
				if declared == nil {
					baseline = params
					continue
				}
				want := maps.Clone(baseline)
				if wm := declared["work_mem"]; wm != "" {
					want["work_mem"] = wm
				}
				if !reflect.DeepEqual(params, want) {
					t.Errorf("declared %v: postgresql.parameters = %v, want %v", declared, params, want)
				}
			}
		})
	}

	// Read replica cluster inherits the primary's exact TLS floor, ceiling, and suites.
	baseSpec := cnpgClusterSpec(clusterParams{
		plan:      plan,
		storageGB: 10,
		version:   "18",
		dbname:    "app",
		owner:     "app",
	})
	baseParams, _, _ := unstructured.NestedMap(baseSpec, "postgresql", "parameters")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{
			Plan:         "basic-1gb",
			Public:       true,
			Pooler:       true,
			ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}},
		},
	}
	replicaSpec := readReplicaClusterSpec(db, "a", baseSpec, readReplicaPublicNames(db, "db.example", "a"))
	replicaParams, _, _ := unstructured.NestedMap(replicaSpec, "postgresql", "parameters")
	if !reflect.DeepEqual(replicaParams, baseParams) {
		t.Errorf("replica postgresql.parameters = %v, want primary's %v", replicaParams, baseParams)
	}
	if replicaParams["ssl_min_protocol_version"] != "TLSv1.2" ||
		replicaParams["ssl_max_protocol_version"] != "TLSv1.3" ||
		replicaParams["ssl_ciphers"] != wantCiphers {
		t.Errorf("replica TLS params = (%v, %v, %v)", replicaParams["ssl_min_protocol_version"], replicaParams["ssl_max_protocol_version"], replicaParams["ssl_ciphers"])
	}

	// Primary and replica Poolers project client_tls_ciphers and omit client_tls_protocols.
	for _, cluster := range []string{db.Name, appv1alpha1.ReadReplicaClusterName(db.Name, "a")} {
		poolParams, _, _ := unstructured.NestedMap(poolerSpec(cluster, plan), "pgbouncer", "parameters")
		if poolParams["client_tls_ciphers"] != wantCiphers {
			t.Errorf("pooler %s client_tls_ciphers = %v, want %q", cluster, poolParams["client_tls_ciphers"], wantCiphers)
		}
		if _, has := poolParams["client_tls_protocols"]; has {
			t.Errorf("pooler %s sets client_tls_protocols, which CNPG v1.30.1 rejects", cluster)
		}
	}
}

// openSSLToGoCipherSuite maps the OpenSSL TLS 1.2 cipher names PostgreSQL and
// PgBouncer accept to Go's crypto/tls suite IDs.
var openSSLToGoCipherSuite = map[string]uint16{
	"ECDHE-RSA-AES128-GCM-SHA256":   tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
	"ECDHE-RSA-CHACHA20-POLY1305":   tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
	"ECDHE-RSA-AES256-GCM-SHA384":   tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
	"ECDHE-ECDSA-AES128-GCM-SHA256": tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
	"ECDHE-ECDSA-CHACHA20-POLY1305": tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
	"ECDHE-ECDSA-AES256-GCM-SHA384": tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
}

func parseProjectedTLSVersion(t *testing.T, v any) uint16 {
	t.Helper()
	switch v {
	case "TLSv1.2":
		return tls.VersionTLS12
	case "TLSv1.3":
		return tls.VersionTLS13
	default:
		t.Fatalf("unexpected projected TLS protocol version %v", v)
		return 0
	}
}

func parseProjectedCipherSuites(t *testing.T, raw any) []uint16 {
	t.Helper()
	s, ok := raw.(string)
	if !ok || s == "" {
		t.Fatalf("projected cipher list = %v, want non-empty string", raw)
	}
	parts := strings.Split(s, ":")
	ids := make([]uint16, 0, len(parts))
	for _, name := range parts {
		id, known := openSSLToGoCipherSuite[name]
		if !known {
			t.Fatalf("projected OpenSSL cipher %q is not in the expected ECDHE AEAD set", name)
		}
		ids = append(ids, id)
	}
	return ids
}

func selfSignedTestCert(t *testing.T, keyType string) tls.Certificate {
	t.Helper()
	var priv, pub any
	var err error
	switch keyType {
	case "rsa":
		var k *rsa.PrivateKey
		k, err = rsa.GenerateKey(rand.Reader, 2048)
		priv, pub = k, &k.PublicKey
	case "ecdsa":
		var k *ecdsa.PrivateKey
		k, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		priv, pub = k, &k.PublicKey
	default:
		t.Fatalf("unsupported keyType %q", keyType)
	}
	if err != nil {
		t.Fatalf("generate %s key: %v", keyType, err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "dpg-test.db.bex.co"},
		DNSNames:     []string{"dpg-test.db.bex.co"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatalf("create %s cert: %v", keyType, err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}
}

func runTLSHandshake(serverCfg, clientCfg *tls.Config) (tls.ConnectionState, error, error) {
	cConn, sConn := net.Pipe()
	defer func() { _ = cConn.Close() }()
	defer func() { _ = sConn.Close() }()

	srv := tls.Server(sConn, serverCfg)
	cli := tls.Client(cConn, clientCfg)

	srvErrCh := make(chan error, 1)
	go func() {
		err := srv.Handshake()
		_ = sConn.Close()
		srvErrCh <- err
	}()
	cliErr := cli.Handshake()
	state := cli.ConnectionState()
	_ = cConn.Close()
	return state, cliErr, <-srvErrCh
}

// TestDatabaseTLSHandshakeFromProjectedSpec (w6/m723 t007): a Go TLS 1.2 client
// limited to any projected ECDHE AEAD suite completes a handshake against a
// server configured directly from cnpgClusterSpec / poolerSpec (RSA cert with
// Render's ECDHE-RSA suites, ECDSA cert with their ECDHE-ECDSA counterparts),
// TLS 1.3 still succeeds, and TLS 1.1 and CBC suites are refused.
func TestDatabaseTLSHandshakeFromProjectedSpec(t *testing.T) {
	plan := tiers.Postgres.Resolve("basic-1gb")
	spec := cnpgClusterSpec(clusterParams{
		plan:      plan,
		storageGB: 10,
		version:   "18",
		dbname:    "app",
		owner:     "app",
	})
	params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
	minVer := parseProjectedTLSVersion(t, params["ssl_min_protocol_version"])
	maxVer := parseProjectedTLSVersion(t, params["ssl_max_protocol_version"])
	clusterSuites := parseProjectedCipherSuites(t, params["ssl_ciphers"])

	poolParams, _, _ := unstructured.NestedMap(poolerSpec("dpg-test", plan), "pgbouncer", "parameters")
	poolSuites := parseProjectedCipherSuites(t, poolParams["client_tls_ciphers"])
	if !slices.Equal(poolSuites, clusterSuites) {
		t.Fatalf("pooler suites %v != cluster suites %v", poolSuites, clusterSuites)
	}

	rsaCert := selfSignedTestCert(t, "rsa")
	ecdsaCert := selfSignedTestCert(t, "ecdsa")

	serverFor := func(cert tls.Certificate) *tls.Config {
		return &tls.Config{
			MinVersion:   minVer,
			MaxVersion:   maxVer,
			CipherSuites: clusterSuites,
			Certificates: []tls.Certificate{cert},
		}
	}

	acceptedCases := []struct {
		name  string
		cert  tls.Certificate
		suite uint16
	}{
		{"rsa/AES128-GCM", rsaCert, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
		{"rsa/CHACHA20", rsaCert, tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256},
		{"rsa/AES256-GCM", rsaCert, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		{"ecdsa/AES128-GCM", ecdsaCert, tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
		{"ecdsa/CHACHA20", ecdsaCert, tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256},
		{"ecdsa/AES256-GCM", ecdsaCert, tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384},
	}
	for _, tc := range acceptedCases {
		t.Run("accept/"+tc.name, func(t *testing.T) {
			state, cliErr, srvErr := runTLSHandshake(serverFor(tc.cert), &tls.Config{
				ServerName:         "dpg-test.db.bex.co",
				InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral test cert
				MinVersion:         tls.VersionTLS12,
				MaxVersion:         tls.VersionTLS12,
				CipherSuites:       []uint16{tc.suite},
			})
			if cliErr != nil || srvErr != nil {
				t.Fatalf("TLS 1.2 handshake with %s failed: client=%v server=%v", tc.name, cliErr, srvErr)
			}
			if state.Version != tls.VersionTLS12 || state.CipherSuite != tc.suite {
				t.Errorf("negotiated version=%x suite=%x, want TLS1.2 (%x) and %x",
					state.Version, state.CipherSuite, tls.VersionTLS12, tc.suite)
			}
		})
	}

	t.Run("accept/tls13", func(t *testing.T) {
		state, cliErr, srvErr := runTLSHandshake(serverFor(rsaCert), &tls.Config{
			ServerName:         "dpg-test.db.bex.co",
			InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral test cert
			MinVersion:         tls.VersionTLS13,
			MaxVersion:         tls.VersionTLS13,
		})
		if cliErr != nil || srvErr != nil {
			t.Fatalf("TLS 1.3 handshake failed: client=%v server=%v", cliErr, srvErr)
		}
		if state.Version != tls.VersionTLS13 {
			t.Errorf("negotiated version=%x, want TLS 1.3 (%x)", state.Version, tls.VersionTLS13)
		}
	})

	refusedCBC := []struct {
		name  string
		cert  tls.Certificate
		suite uint16
	}{
		{"rsa/AES128-CBC-SHA", rsaCert, tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA},
		{"rsa/AES128-CBC-SHA256", rsaCert, tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA256},
		{"ecdsa/AES128-CBC-SHA", ecdsaCert, tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA},
		{"ecdsa/AES128-CBC-SHA256", ecdsaCert, tls.TLS_ECDHE_ECDSA_WITH_AES_128_CBC_SHA256},
	}
	for _, tc := range refusedCBC {
		t.Run("refuse-cbc/"+tc.name, func(t *testing.T) {
			_, cliErr, srvErr := runTLSHandshake(serverFor(tc.cert), &tls.Config{
				ServerName:         "dpg-test.db.bex.co",
				InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral test cert
				MinVersion:         tls.VersionTLS12,
				MaxVersion:         tls.VersionTLS12,
				CipherSuites:       []uint16{tc.suite},
			})
			if cliErr == nil || srvErr == nil {
				t.Fatalf("CBC suite %s should be refused, got client=%v server=%v", tc.name, cliErr, srvErr)
			}
		})
	}

	t.Run("refuse-tls11", func(t *testing.T) {
		_, cliErr, srvErr := runTLSHandshake(serverFor(rsaCert), &tls.Config{
			ServerName:         "dpg-test.db.bex.co",
			InsecureSkipVerify: true, //nolint:gosec // self-signed ephemeral test cert
			MinVersion:         tls.VersionTLS11,
			MaxVersion:         tls.VersionTLS11,
		})
		if cliErr == nil || srvErr == nil {
			t.Fatalf("TLS 1.1 should be refused, got client=%v server=%v", cliErr, srvErr)
		}
	})
}

// TestDatabaseTLSCiphersMatchADR009 (w6/m723 t007): fail if the projected TLS
// floor, ceiling, or OpenSSL cipher list drifts from ADR009 § TLS protocol
// floor and cipher suites, or if the projected RSA/ECDSA OpenSSL names drift
// from Render's documented TLS 1.2 IANA suites recorded there.
func TestDatabaseTLSCiphersMatchADR009(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/ADR009-postgresql-management.md")
	if err != nil {
		t.Fatalf("read ADR009: %v", err)
	}
	doc := string(raw)
	const heading = "### TLS protocol floor and cipher suites"
	_, section, ok := strings.Cut(doc, heading)
	if !ok {
		t.Fatalf("ADR009 missing %q section", heading)
	}
	section, _, _ = strings.Cut(section, "\n### ")

	extractSetting := func(key string) string {
		re := regexp.MustCompile("`" + regexp.QuoteMeta(key) + `\s*=\s*([^` + "`" + `]+)` + "`")
		m := re.FindStringSubmatch(section)
		if len(m) != 2 {
			t.Fatalf("ADR009 TLS section missing `%s = ...`", key)
		}
		return strings.TrimSpace(m[1])
	}

	plan := tiers.Postgres.Resolve("basic-1gb")
	spec := cnpgClusterSpec(clusterParams{
		plan:      plan,
		storageGB: 10,
		version:   "18",
		dbname:    "app",
		owner:     "app",
	})
	params, _, _ := unstructured.NestedMap(spec, "postgresql", "parameters")
	poolParams, _, _ := unstructured.NestedMap(poolerSpec("dpg-test", plan), "pgbouncer", "parameters")

	for _, key := range []string{"ssl_min_protocol_version", "ssl_max_protocol_version", "ssl_ciphers"} {
		adrVal := extractSetting(key)
		if got := params[key]; got != adrVal {
			t.Errorf("projected %s = %v, ADR009 records %q", key, got, adrVal)
		}
	}
	if got, want := poolParams["client_tls_ciphers"], extractSetting("ssl_ciphers"); got != want {
		t.Errorf("projected pooler client_tls_ciphers = %v, ADR009 records %q", got, want)
	}

	// Cross-check the Render TLS 1.2 IANA suites listed in ADR009 against the
	// projected OpenSSL list (each Render ECDHE-RSA suite plus its ECDSA pair).
	ianaLineRe := regexp.MustCompile(`(?m)^-\s+\*\*TLS 1\.2:\*\*\s+(.+)$`)
	m := ianaLineRe.FindStringSubmatch(section)
	if len(m) != 2 {
		t.Fatalf("ADR009 TLS section missing '**TLS 1.2:**' IANA suite line")
	}
	codeRe := regexp.MustCompile("`([^`]+)`")
	ianaMatches := codeRe.FindAllStringSubmatch(m[1], -1)
	if len(ianaMatches) == 0 {
		t.Fatalf("ADR009 TLS 1.2 line has no backticked IANA suites: %q", m[1])
	}
	ianaToOpenSSL := map[string][2]string{
		"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256":       {"ECDHE-RSA-AES128-GCM-SHA256", "ECDHE-ECDSA-AES128-GCM-SHA256"},
		"TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256": {"ECDHE-RSA-CHACHA20-POLY1305", "ECDHE-ECDSA-CHACHA20-POLY1305"},
		"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384":       {"ECDHE-RSA-AES256-GCM-SHA384", "ECDHE-ECDSA-AES256-GCM-SHA384"},
	}
	wantRSA := make([]string, 0, len(ianaMatches)*2)
	wantECDSA := make([]string, 0, len(ianaMatches))
	for _, im := range ianaMatches {
		pair, ok := ianaToOpenSSL[im[1]]
		if !ok {
			t.Fatalf("ADR009 lists unmapped Render TLS 1.2 IANA suite %q", im[1])
		}
		wantRSA = append(wantRSA, pair[0])
		wantECDSA = append(wantECDSA, pair[1])
	}
	wantAll := append(wantRSA, wantECDSA...)
	gotAll := strings.Split(params["ssl_ciphers"].(string), ":")
	if !slices.Equal(gotAll, wantAll) {
		t.Errorf("projected ssl_ciphers suites = %v, derived from ADR009 IANA list = %v", gotAll, wantAll)
	}
}
