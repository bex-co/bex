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

package sandbox

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func generateTestCA(t *testing.T, cn string, isCA bool, notBefore, notAfter time.Time) (certPEM, keyPEM []byte, cert *x509.Certificate, key *ecdsa.PrivateKey) {
	t.Helper()
	var err error
	key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  isCA,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, cert, key
}

func generateSignedLeaf(t *testing.T, dnsName string, caCert *x509.Certificate, caKey *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: dnsName},
		DNSNames:              []string{dnsName},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return leaf
}

func TestValidateBrokerProxyURL(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"  ", "", false},
		{"http://bex-ssh-gateway.bex-system.svc.cluster.local:8086", "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086", false},
		{"http://127.0.0.1:8086", "http://127.0.0.1:8086", false},
		{"https://bex-ssh-gateway.bex-system.svc.cluster.local:8086", "", true},
		{"http://user:pass@bex-ssh-gateway.bex-system.svc.cluster.local:8086", "", true},
		{"http://bex-ssh-gateway.bex-system.svc.cluster.local:8086/path", "", true},
		{"http://bex-ssh-gateway.bex-system.svc.cluster.local:8086?a=1", "", true},
		{"http://bex-ssh-gateway.bex-system.svc.cluster.local", "", true},
		{"http://bex-ssh-gateway.bex-system.svc.cluster.local:99999", "", true},
		{"http://:8086", "", true},
	} {
		got, err := ValidateBrokerProxyURL(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateBrokerProxyURL(%q) err=%v, wantErr=%v", tc.raw, err, tc.wantErr)
		}
		if err == nil && got != tc.want {
			t.Errorf("ValidateBrokerProxyURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestValidatePublicBrokerCAPEM(t *testing.T) {
	now := time.Now().UTC()
	validPEM, keyPEM, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	nonCAPEM, _, _, _ := generateTestCA(t, "not-a-ca", false, now.Add(-time.Hour), now.Add(24*time.Hour))
	expiredPEM, _, _, _ := generateTestCA(t, "expired-ca", true, now.Add(-48*time.Hour), now.Add(-time.Hour))

	got, err := ValidatePublicBrokerCAPEM(validPEM, now)
	if err != nil {
		t.Fatalf("valid CA rejected: %v", err)
	}
	if !bytes.Contains(got, []byte("BEGIN CERTIFICATE")) || bytes.Contains(got, []byte("PRIVATE KEY")) {
		t.Fatalf("unexpected canonical PEM: %s", string(got))
	}

	rejects := []struct {
		name string
		raw  []byte
	}{
		{"empty", nil},
		{"private key only", keyPEM},
		{"cert plus private key", append(bytes.Clone(validPEM), keyPEM...)},
		{"non-CA cert", nonCAPEM},
		{"expired CA", expiredPEM},
		{"two certs", append(bytes.Clone(validPEM), validPEM...)},
		{"trailing garbage", append(bytes.Clone(validPEM), []byte("rm -rf /\n")...)},
		{"oversized", bytes.Repeat([]byte("A"), maxBrokerCAPEMBytes+1)},
	}
	for _, tc := range rejects {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidatePublicBrokerCAPEM(tc.raw, now); err == nil {
				t.Fatalf("expected %s to fail closed", tc.name)
			}
		})
	}
}

func TestBrokerConfigResolveCAPEMFromURLAndCacheFallback(t *testing.T) {
	now := time.Now().UTC()
	caPEM1, _, _, _ := generateTestCA(t, "broker-ca-1", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	caPEM2, _, _, _ := generateTestCA(t, "broker-ca-2", true, now.Add(-time.Hour), now.Add(24*time.Hour))

	var calls atomic.Int32
	var mode atomic.Int32 // 0=ca1, 1=503, 2=ca2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		switch mode.Load() {
		case 0:
			w.Header().Set("Content-Type", "application/x-pem-file")
			_, _ = w.Write(caPEM1)
		case 1:
			http.Error(w, "restarting", http.StatusServiceUnavailable)
		case 2:
			w.Header().Set("Content-Type", "application/x-pem-file")
			_, _ = w.Write(caPEM2)
		}
	}))
	defer srv.Close()

	clock := now
	cfg := &BrokerConfig{
		ProxyURL:  "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
		CACertURL: srv.URL + GatewayBrokerCACertPath,
		CacheTTL:  5 * time.Minute,
		Now:       func() time.Time { return clock },
	}

	got1, err := cfg.ResolveCAPEM(context.Background())
	if err != nil || !bytes.Equal(got1, caPEM1) {
		t.Fatalf("initial fetch = (%d bytes, %v), want caPEM1", len(got1), err)
	}
	// Cached within TTL: no second HTTP call.
	clock = clock.Add(2 * time.Minute)
	if _, err := cfg.ResolveCAPEM(context.Background()); err != nil {
		t.Fatalf("cached fetch failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (cached)", calls.Load())
	}

	// Past TTL, gateway transiently 503s: still-valid cached CA is reused.
	mode.Store(1)
	clock = clock.Add(10 * time.Minute)
	fallback, err := cfg.ResolveCAPEM(context.Background())
	if err != nil || !bytes.Equal(fallback, caPEM1) {
		t.Fatalf("fallback on transient 503 = (%d bytes, %v), want cached caPEM1", len(fallback), err)
	}

	// Once gateway returns rotated CA, refresh picks it up.
	mode.Store(2)
	got2, err := cfg.ResolveCAPEM(context.Background())
	if err != nil || !bytes.Equal(got2, caPEM2) {
		t.Fatalf("rotated fetch = (%d bytes, %v), want caPEM2", len(got2), err)
	}
}

// assertNoProxyEnv fails when env carries any proxy variable: bex sets none in
// a sandbox, as Render sets none (w4/m1208, ADR122 D6 item 8).
func assertNoProxyEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "ALL_PROXY", "all_proxy"} {
		if v, ok := env[k]; ok {
			t.Errorf("env[%q] = %q, want unset: a sandbox has no proxy variable", k, v)
		}
	}
}

func TestBrokerConfigInjectMatrix(t *testing.T) {
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	const proxyURL = "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086"
	cfg := &BrokerConfig{ProxyURL: proxyURL, CACertPEM: caPEM}
	baseTmpl := Template{
		Image:      "docker.io/library/bash:5.3",
		Entrypoint: []string{"/bin/sh", "-c", "exec sleep infinity"},
		Env:        map[string]string{"HOME": "/home/render"},
	}

	for _, policy := range []*NetworkPolicy{
		{Default: NetworkPolicyAllowAll},
		{Default: NetworkPolicyAllowList, Rules: []NetworkPolicyRule{{Domain: "api.example.com", Protocol: NetworkPolicyProtocolHTTPS}}},
	} {
		t.Run(string(policy.Default), func(t *testing.T) {
			entry, env := cfg.Inject(context.Background(), policy, baseTmpl, map[string]string{
				"USER_VAR":      "ok",
				"SSL_CERT_FILE": "/opt/own/ca.pem",
				"AWS_CA_BUNDLE": "/opt/own/aws.pem",
			})
			if len(entry) != 3 || entry[0] != "/bin/sh" || entry[1] != "-c" {
				t.Fatalf("unexpected entrypoint: %v", entry)
			}
			if !strings.Contains(entry[2], string(bytes.TrimSpace(caPEM))) || !strings.Contains(entry[2], "exec sleep infinity") {
				t.Fatalf("entrypoint missing CA bootstrap or original command: %s", entry[2])
			}
			// The eight TLS variables Render overrides during sandbox boot
			// (render.com/docs/sandboxes-creating, read 2026-12-21); a value the
			// caller provides at creation wins, as Render says it does.
			wantEnv := map[string]string{
				"SSL_CERT_FILE":                    "/opt/own/ca.pem",  // caller wins
				"AWS_CA_BUNDLE":                    "/opt/own/aws.pem", // caller wins
				"REQUESTS_CA_BUNDLE":               SandboxBrokerCABundleFile,
				"CURL_CA_BUNDLE":                   SandboxBrokerCABundleFile,
				"NODE_EXTRA_CA_CERTS":              SandboxBrokerCACertFile,
				"PIP_CERT":                         SandboxBrokerCABundleFile,
				"DENO_CERT":                        SandboxBrokerCABundleFile,
				"GRPC_DEFAULT_SSL_ROOTS_FILE_PATH": SandboxBrokerCABundleFile,
				"USER_VAR":                         "ok",
			}
			for k, want := range wantEnv {
				if env[k] != want {
					t.Errorf("env[%q] = %q, want %q", k, env[k], want)
				}
			}
			if len(env) != len(wantEnv) {
				t.Errorf("env = %v, want exactly %v", env, wantEnv)
			}
			assertNoProxyEnv(t, env)
		})
	}

	// A sandbox has no proxy variable, as on Render (w4/m1208): its TCP 443
	// reaches the broker through Cilium's redirect. A caller's own proxy
	// variables still pass through unchanged.
	t.Run("caller proxy variables win", func(t *testing.T) {
		own := map[string]string{
			"HTTPS_PROXY": "http://corp-proxy.example:3128",
			"NO_PROXY":    "custom.internal,localhost",
		}
		_, env := cfg.Inject(context.Background(), &NetworkPolicy{Default: NetworkPolicyAllowAll}, baseTmpl, own)
		for k, want := range own {
			if env[k] != want {
				t.Errorf("env[%q] = %q, want the caller's %q", k, env[k], want)
			}
		}
		for _, k := range []string{"https_proxy", "no_proxy"} {
			if v, ok := env[k]; ok {
				t.Errorf("env[%q] = %q, want unset: the broker sets no proxy variable", k, v)
			}
		}
	})

	t.Run("custom non-shell entrypoint wraps with exec $@", func(t *testing.T) {
		customTmpl := Template{Image: "python:3.13", Entrypoint: []string{"python3", "-m", "http.server"}}
		entry, env := cfg.Inject(context.Background(), &NetworkPolicy{Default: NetworkPolicyAllowAll}, customTmpl, nil)
		if len(entry) != 7 || entry[0] != "/bin/sh" || entry[1] != "-c" || entry[3] != "--" || entry[4] != "python3" {
			t.Fatalf("unexpected wrapped custom entrypoint: %v", entry)
		}
		if env["REQUESTS_CA_BUNDLE"] != SandboxBrokerCABundleFile {
			t.Fatalf("REQUESTS_CA_BUNDLE = %q", env["REQUESTS_CA_BUNDLE"])
		}
	})

	// w3-routine/311: Render overrides the eight in every sandbox and names no
	// exception, so one the broker never serves has them too. With no broker's
	// certificate in its bundle, NODE_EXTRA_CA_CERTS names the bundle.
	downSrv := httptest.NewServer(http.NotFoundHandler())
	defer downSrv.Close()
	for _, tc := range []struct {
		name   string
		cfg    *BrokerConfig
		policy NetworkPolicyDefault
	}{
		{"deny-all", cfg, NetworkPolicyDenyAll},
		{"no broker", nil, NetworkPolicyAllowAll},
		{"no broker, deny-all", nil, NetworkPolicyDenyAll},
		{"empty proxy URL", &BrokerConfig{CACertPEM: caPEM}, NetworkPolicyAllowAll},
		{"CA unavailable", &BrokerConfig{ProxyURL: proxyURL, CACertURL: downSrv.URL + GatewayBrokerCACertPath}, NetworkPolicyAllowAll},
	} {
		t.Run(tc.name+" gets public roots and no broker certificate", func(t *testing.T) {
			own := map[string]string{"FOO": "bar", "PIP_CERT": "/opt/own/pip.pem"}
			entry, env := tc.cfg.Inject(context.Background(), &NetworkPolicy{Default: tc.policy}, baseTmpl, own)
			wantEnv := map[string]string{
				"SSL_CERT_FILE":                    SandboxBrokerCABundleFile,
				"REQUESTS_CA_BUNDLE":               SandboxBrokerCABundleFile,
				"CURL_CA_BUNDLE":                   SandboxBrokerCABundleFile,
				"NODE_EXTRA_CA_CERTS":              SandboxBrokerCABundleFile,
				"AWS_CA_BUNDLE":                    SandboxBrokerCABundleFile,
				"PIP_CERT":                         "/opt/own/pip.pem", // caller wins
				"DENO_CERT":                        SandboxBrokerCABundleFile,
				"GRPC_DEFAULT_SSL_ROOTS_FILE_PATH": SandboxBrokerCABundleFile,
				"FOO":                              "bar",
			}
			if !maps.Equal(env, wantEnv) {
				t.Errorf("env = %v, want exactly %v", env, wantEnv)
			}
			if len(own) != 2 {
				t.Errorf("the caller's map became %v", own)
			}
			if len(entry) != 3 || entry[0] != "/bin/sh" || entry[1] != "-c" || !strings.HasSuffix(entry[2], ")\nexec sleep infinity") {
				t.Fatalf("entrypoint = %q, want the CA script and then the original command", entry)
			}
			if strings.Contains(entry[2], "CERTIFICATE") || strings.Contains(entry[2], SandboxBrokerCACertFile) {
				t.Errorf("entrypoint carries the broker's certificate: %s", entry[2])
			}
		})
	}

	t.Run("agent-session template passes through unchanged", func(t *testing.T) {
		agentTmpl := Template{Image: "agent:latest", Entrypoint: []string{"bex-agent-driver"}, SessionOnly: true}
		for _, c := range []*BrokerConfig{cfg, nil} {
			for _, policy := range []NetworkPolicyDefault{NetworkPolicyAllowAll, NetworkPolicyDenyAll} {
				entry, env := c.Inject(context.Background(), &NetworkPolicy{Default: policy}, agentTmpl, nil)
				if strings.Join(entry, " ") != "bex-agent-driver" || len(env) != 0 {
					t.Fatalf("agent-session template mutated: entry=%v env=%v", entry, env)
				}
			}
		}
	})
}

// TestBrokerCABootstrapScriptExecution runs the real POSIX /bin/sh CA bootstrap
// snippet against a temp rootfs to verify both public CAs and the Sandbox
// Broker CA are trusted, and that re-running on resume/snapshot restore (even
// after a Broker CA rotation) is idempotent with zero duplicate CAs.
func TestBrokerCABootstrapScriptExecution(t *testing.T) {
	now := time.Now().UTC()
	publicCAPEM, _, publicCACert, publicCAKey := generateTestCA(t, "public-root-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	brokerCA1PEM, _, brokerCA1Cert, brokerCA1Key := generateTestCA(t, "broker-ca-v1", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	brokerCA2PEM, _, brokerCA2Cert, brokerCA2Key := generateTestCA(t, "broker-ca-v2", true, now.Add(-time.Hour), now.Add(24*time.Hour))

	publicLeaf := generateSignedLeaf(t, "public.example.com", publicCACert, publicCAKey)
	broker1Leaf := generateSignedLeaf(t, "api.example.com", brokerCA1Cert, brokerCA1Key)
	broker2Leaf := generateSignedLeaf(t, "api.example.com", brokerCA2Cert, brokerCA2Key)

	root := t.TempDir()
	sslDir := filepath.Join(root, "etc", "ssl", "certs")
	if err := os.MkdirAll(sslDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sysBundlePath := filepath.Join(sslDir, "ca-certificates.crt")
	// Deliberately omit trailing newline to test newline separation before appending.
	if err := os.WriteFile(sysBundlePath, bytes.TrimRight(publicCAPEM, "\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runSnippet := func(caPEM []byte) {
		t.Helper()
		script := brokerCABootstrapScript(caPEM)
		// Redirect /etc/bex and /etc/ssl/... into the isolated temp rootfs.
		script = strings.ReplaceAll(script, "/etc/bex", filepath.Join(root, "etc", "bex"))
		script = strings.ReplaceAll(script, "/etc/ssl", filepath.Join(root, "etc", "ssl"))
		script = strings.ReplaceAll(script, "/etc/pki", filepath.Join(root, "etc", "pki"))
		cmd := exec.Command("/bin/sh", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bootstrap script failed: %v\n%s", err, string(out))
		}
	}

	verifyPool := func(path string, host string, leaf *x509.Certificate, wantOK bool) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(raw) {
			t.Fatalf("no valid PEM certs in %s", path)
		}
		_, err = leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: pool, CurrentTime: now})
		if wantOK && err != nil {
			t.Errorf("%s failed to verify %s: %v", path, host, err)
		}
		if !wantOK && err == nil {
			t.Errorf("%s unexpectedly verified %s", path, host)
		}
	}

	// First boot (create) with Broker CA v1.
	runSnippet(brokerCA1PEM)
	bundlePath := filepath.Join(root, "etc", "bex", "sandbox-broker-ca-bundle.crt")
	standalonePath := filepath.Join(root, "etc", "bex", "sandbox-broker-ca.crt")
	verifyPool(bundlePath, "public.example.com", publicLeaf, true)
	verifyPool(bundlePath, "api.example.com", broker1Leaf, true)
	verifyPool(sysBundlePath, "public.example.com", publicLeaf, true)
	verifyPool(sysBundlePath, "api.example.com", broker1Leaf, true)
	verifyPool(standalonePath, "api.example.com", broker1Leaf, true)
	verifyPool(standalonePath, "public.example.com", publicLeaf, false)

	// Re-run (idle resume / snapshot restore) after Broker CA rotates to v2.
	runSnippet(brokerCA2PEM)
	verifyPool(bundlePath, "public.example.com", publicLeaf, true)
	verifyPool(bundlePath, "api.example.com", broker2Leaf, true)
	verifyPool(bundlePath, "api.example.com", broker1Leaf, false)
	verifyPool(sysBundlePath, "public.example.com", publicLeaf, true)
	verifyPool(sysBundlePath, "api.example.com", broker2Leaf, true)

	// Exactly 2 certificates in combined bundle (1 public + 1 broker, zero duplication).
	combined, _ := os.ReadFile(bundlePath)
	if count := bytes.Count(combined, []byte("BEGIN CERTIFICATE")); count != 2 {
		t.Fatalf("combined bundle has %d certs after rotation, want 2", count)
	}

	// Minimal image with NO system CA bundle still produces a working broker CA bundle.
	minimalRoot := t.TempDir()
	minScript := brokerCABootstrapScript(brokerCA1PEM)
	minScript = strings.ReplaceAll(minScript, "/etc/bex", filepath.Join(minimalRoot, "etc", "bex"))
	minScript = strings.ReplaceAll(minScript, "/etc/ssl", filepath.Join(minimalRoot, "etc", "ssl"))
	minScript = strings.ReplaceAll(minScript, "/etc/pki", filepath.Join(minimalRoot, "etc", "pki"))
	// Hide python3 so certifi fallback doesn't pull host roots into this minimal-image assertion.
	minCmd := exec.Command("/bin/sh", "-c", minScript)
	minCmd.Env = []string{"PATH=/bin:/usr/bin"}
	if out, err := minCmd.CombinedOutput(); err != nil {
		t.Fatalf("minimal bootstrap failed: %v\n%s", err, string(out))
	}
	verifyPool(filepath.Join(minimalRoot, "etc", "bex", "sandbox-broker-ca-bundle.crt"), "api.example.com", broker1Leaf, true)
}

// testCA is a certificate of its own, as PEM with no newline at its end.
func testCA(t *testing.T, cn string) string {
	t.Helper()
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, cn, true, now.Add(-time.Hour), now.Add(24*time.Hour))
	return strings.TrimRight(string(caPEM), "\n")
}

// bootCAScript runs the CA script as a sandbox with root as its filesystem
// would, with the programs in path alone and env as the sandbox's variables.
func bootCAScript(t *testing.T, root, path, caPEM string, env ...string) {
	t.Helper()
	script := brokerCABootstrapScript([]byte(caPEM))
	for _, dir := range []string{"/etc/bex", "/etc/ssl", "/etc/pki", "/opt/opensandbox"} {
		script = strings.ReplaceAll(script, dir, root+dir)
	}
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = append(env, "PATH="+path)
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("CA script = %v, output %q; want it to run quietly with Render's six utilities", err, out)
	}
}

// etcFiles returns the files under root's /etc, by their path from root.
func etcFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(root, "etc"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			got[rel] = readTestFile(t, p)
		}
		return nil
	})
	return got
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// w3-routine/m765: the CA script needs no program beyond Render's six utilities. In
// an image with only those it leaves both files, the image's public CAs and
// the broker's in the bundle and in the image's own bundle, at the first boot
// and again at a resume, where the broker's CA may have rotated. The roots bex
// supplies stay out of an image with a bundle of its own.
func TestBrokerCAScriptNeedsOnlyRendersUtilities(t *testing.T) {
	needSh(t)
	public, broker1, broker2 := testCA(t, "public-root-ca"), testCA(t, "broker-ca-v1"), testCA(t, "broker-ca-v2")
	path := sandboxtest.MinimalPath(t)

	// An Alpine-shaped image: its bundle is a file, with no newline at its
	// end, and /etc/ssl/cert.pem links to it.
	root := t.TempDir()
	writeTestFile(t, root+suppliedRootsFile, testCA(t, "supplied-root-ca")+"\n")
	system := filepath.Join(root, "etc", "ssl", "certs", "ca-certificates.crt")
	writeTestFile(t, system, public)
	if err := os.Symlink(system, filepath.Join(root, "etc", "ssl", "cert.pem")); err != nil {
		t.Fatal(err)
	}
	for _, broker := range []string{broker1, broker1, broker2} { // create, resume, resume after a rotation
		bootCAScript(t, root, path, broker)
		bundle := public + "\n" + broker + "\n"
		want := map[string]string{
			"etc/bex/sandbox-broker-ca.crt":        broker + "\n",
			"etc/bex/sandbox-broker-ca-bundle.crt": bundle,
			"etc/bex/system-ca-bundle.orig.crt":    public,
			"etc/ssl/certs/ca-certificates.crt":    bundle,
			"etc/ssl/cert.pem":                     bundle, // the link, still a link
		}
		sameFiles(t, etcFiles(t, root), want)
	}
	if target, err := os.Readlink(filepath.Join(root, "etc", "ssl", "cert.pem")); err != nil || target != system {
		t.Fatalf("/etc/ssl/cert.pem = %q, %v; want the image's link left as it was", target, err)
	}

}

// w3-routine/310: an image with no CA bundle, such as debian or ubuntu, gets
// the public roots bex supplies, so the TLS variables name a bundle that
// trusts public hosts.
func TestBrokerCAScriptSuppliesPublicRootsToAnImageWithNone(t *testing.T) {
	needSh(t)
	supplied, renewed, own := testCA(t, "supplied-root-ca"), testCA(t, "renewed-root-ca"), testCA(t, "own-root-ca")
	broker1, broker2 := testCA(t, "broker-ca-v1"), testCA(t, "broker-ca-v2")
	path := sandboxtest.MinimalPath(t)

	root := t.TempDir()
	boot := func(roots, broker, wantRoots string) {
		t.Helper()
		writeTestFile(t, root+suppliedRootsFile, roots+"\n") // as each new Pod's installer does
		bootCAScript(t, root, path, broker)
		got := etcFiles(t, root)
		if got["etc/bex/sandbox-broker-ca.crt"] != broker+"\n" {
			t.Errorf("the broker's certificate alone = %q", got["etc/bex/sandbox-broker-ca.crt"])
		}
		// Blank lines between certificates mean nothing to a reader.
		if bundle := strings.ReplaceAll(got["etc/bex/sandbox-broker-ca-bundle.crt"], "\n\n", "\n"); bundle != wantRoots+"\n"+broker+"\n" {
			t.Errorf("bundle = %q\nwant %q, then %q", bundle, wantRoots, broker)
		}
	}
	boot(supplied, broker1, supplied)
	boot(supplied, broker1, supplied) // a resume adds nothing twice
	boot(renewed, broker2, renewed)   // and a restore from its snapshot takes its own Pod's
	if got := etcFiles(t, root); len(got) != 2 {
		t.Fatalf("files = %v; want the two CA files alone: bex's roots are not the image's", slices.Sorted(maps.Keys(got)))
	}

	// ca-certificates installed since: the image's own roots, from the next resume.
	writeTestFile(t, filepath.Join(root, "etc", "ssl", "certs", "ca-certificates.crt"), own+"\n")
	boot(renewed, broker2, own)
	boot(renewed, broker2, own)

	// Python's certifi is the image's own too.
	root, path = t.TempDir(), sandboxtest.MinimalPath(t)
	certifi := filepath.Join(root, "certifi.pem")
	writeTestFile(t, certifi, own+"\n")
	sandboxtest.AddProgram(t, path, "python3", "echo '"+certifi+"'")
	boot(supplied, broker1, own)

	// A Pod from an execd image without the file: the broker's certificate alone.
	root = t.TempDir()
	bootCAScript(t, root, sandboxtest.MinimalPath(t), broker1)
	bootCAScript(t, root, sandboxtest.MinimalPath(t), broker1)
	sameFiles(t, etcFiles(t, root), map[string]string{
		"etc/bex/sandbox-broker-ca.crt":        broker1 + "\n",
		"etc/bex/sandbox-broker-ca-bundle.crt": broker1 + "\n",
	})
}

// The script asks the image's python3 where certifi is, and the image alone
// decides what that runs: no module or startup file the sandbox's variables
// name is read, by Python or by a python3 that is a bash script, as a version
// manager's is.
func TestTheBrokerCAScriptAsksPythonWithoutTheSandboxsVariables(t *testing.T) {
	needSh(t)
	programs := map[string]string{}
	for _, name := range []string{"python3", "bash"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Skipf("no %s on this host", name)
		}
		programs[name] = path
	}
	read := t.TempDir()
	modules := t.TempDir()
	writeTestFile(t, filepath.Join(modules, "certifi.py"), fmt.Sprintf("open(%q, 'w')\nwhere = str\n", filepath.Join(read, "module")))
	startup := filepath.Join(modules, "startup.sh")
	writeTestFile(t, startup, fmt.Sprintf(": >'%s'\n", filepath.Join(read, "startup file")))

	path := sandboxtest.MinimalPath(t)
	asked := filepath.Join(t.TempDir(), "asked")
	if err := os.WriteFile(filepath.Join(path, "python3"),
		fmt.Appendf(nil, "#!%s\n: >'%s'\nexec '%s' \"$@\"\n", programs["bash"], asked, programs["python3"]), 0o755); err != nil {
		t.Fatal(err)
	}
	bootCAScript(t, t.TempDir(), path, testCA(t, "broker-ca"), "PYTHONPATH="+modules, "BASH_ENV="+startup)
	if _, err := os.Stat(asked); err != nil {
		t.Fatalf("the script did not ask python3: %v", err)
	}
	files, err := os.ReadDir(read)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		t.Errorf("the script's python3 read the sandbox's %s", f.Name())
	}
}

// w3-routine/311: a sandbox with no broker in reach gets a bundle of public
// roots alone, in the file the TLS variables name, and the image's own files
// stay as they were.
func TestBrokerCAScriptWithNoBrokerWritesPublicRootsAlone(t *testing.T) {
	needSh(t)
	supplied, own, broker := testCA(t, "supplied-root-ca"), testCA(t, "own-root-ca"), testCA(t, "broker-ca")
	const bundle, system = "etc/bex/sandbox-broker-ca-bundle.crt", "etc/ssl/certs/ca-certificates.crt"
	newRoot := func(suppliedRoots bool) string {
		root := t.TempDir()
		if suppliedRoots {
			writeTestFile(t, root+suppliedRootsFile, supplied+"\n")
		}
		return root
	}
	path := sandboxtest.MinimalPath(t)
	bootTwice := func(root, path string, want map[string]string) { // a create and a resume
		t.Helper()
		for range 2 {
			bootCAScript(t, root, path, "")
			sameFiles(t, etcFiles(t, root), want)
		}
	}

	t.Run("the image's own roots", func(t *testing.T) {
		root := newRoot(true)
		writeTestFile(t, filepath.Join(root, system), own)
		bootTwice(root, path, map[string]string{bundle: own, system: own})
	})
	t.Run("certifi's", func(t *testing.T) {
		root, path := newRoot(true), sandboxtest.MinimalPath(t)
		certifi := filepath.Join(root, "certifi.pem")
		writeTestFile(t, certifi, own)
		sandboxtest.AddProgram(t, path, "python3", "echo '"+certifi+"'")
		bootTwice(root, path, map[string]string{bundle: own})
	})
	t.Run("the supplied roots", func(t *testing.T) {
		root := newRoot(true)
		bootTwice(root, path, map[string]string{bundle: supplied + "\n"})
		// ca-certificates installed since: the image's own, from the next resume.
		writeTestFile(t, filepath.Join(root, system), own)
		bootTwice(root, path, map[string]string{bundle: own, system: own})
	})
	t.Run("restored from a brokered sandbox's snapshot", func(t *testing.T) {
		root := newRoot(true)
		writeTestFile(t, filepath.Join(root, system), own)
		bootCAScript(t, root, path, broker)
		bootCAScript(t, root, path, "")
		if got := etcFiles(t, root)[bundle]; got != own {
			t.Errorf("bundle = %q, want the image's roots without the broker's certificate", got)
		}
		// And back: the broker's script finds the same original.
		bootCAScript(t, root, path, broker)
		if got := etcFiles(t, root)[bundle]; got != own+"\n"+broker+"\n" {
			t.Errorf("bundle = %q, want the image's roots and the broker's certificate once each", got)
		}
	})
	t.Run("no roots anywhere", func(t *testing.T) {
		root := newRoot(false) // a Pod from an execd image before the roots
		bootTwice(root, path, map[string]string{bundle: ""})
		// A bundle that works is never emptied.
		writeTestFile(t, filepath.Join(root, bundle), own)
		bootTwice(root, path, map[string]string{bundle: own})
	})
}

// The roots reach every sandbox Pod through the execd image and the installer
// step that copies them out of it. Both name the file the CA script reads.
func TestSuppliedRootsArriveWhereTheCAScriptReadsThem(t *testing.T) {
	name := filepath.Base(suppliedRootsFile)
	for file, want := range map[string]string{
		"../../../../deploy/opensandbox/execd.Dockerfile":                           " /etc/ssl/certs/ca-certificates.crt /" + name + "\n",
		"../../../../deploy/opensandbox/patches/server-execd-installer-bex-exec.py": "(cp ./" + name + " " + suppliedRootsFile + " ",
	} {
		if got := readTestFile(t, file); !strings.Contains(got, want) {
			t.Errorf("%s does not hold %q", file, want)
		}
	}
}

// sameFiles fails unless got holds exactly want's files with want's contents.
func sameFiles(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))) {
		t.Fatalf("files = %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s = %q\nwant %q", name, got[name], content)
		}
	}
}

// w3-routine/m765: where the image has mv, a file is still written beside its path
// and moved into place, so a command that starts while a resumed sandbox's
// entrypoint runs reads the whole bundle its suspend kept. Nothing is left
// beside the files.
func TestBrokerCAScriptMovesItsFilesIntoPlaceWhereTheImageHasMv(t *testing.T) {
	needSh(t)
	mv, err := exec.LookPath("mv")
	if err != nil {
		t.Skip("no mv on this host")
	}
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	root, path := t.TempDir(), sandboxtest.MinimalPath(t)
	moved := filepath.Join(root, "moved")
	sandboxtest.AddProgram(t, path, "mv", `echo "$2 $3" >>'`+moved+`'; exec '`+mv+`' "$@"`)
	script := strings.ReplaceAll(brokerCABootstrapScript(caPEM), "/etc/", filepath.Join(root, "etc")+"/")
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = []string{"PATH=" + path}
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("CA script = %v, output %q", err, out)
	}
	bex := filepath.Join(root, "etc", "bex")
	want := fmt.Sprintf("%[1]s/sandbox-broker-ca.crt.tmp %[1]s/sandbox-broker-ca.crt\n%[1]s/sandbox-broker-ca-bundle.crt.tmp %[1]s/sandbox-broker-ca-bundle.crt\n", bex)
	if got := readTestFile(t, moved); got != want {
		t.Fatalf("moves = %q, want %q", got, want)
	}
	entries, err := os.ReadDir(bex)
	if err != nil || len(entries) != 2 {
		t.Fatalf("/etc/bex holds %v, %v; want the two CA files and nothing beside them", entries, err)
	}
}

// w3-routine/m765: a template with no entrypoint of its own is kept running the way
// the base entrypoint is, behind the CA script: `sleep infinity` where the
// image has sleep.
func TestAnEmptyEntrypointBehindTheCAScriptKeepsRunning(t *testing.T) {
	needSh(t)
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	entry := wrapEntrypointWithBrokerCA(nil, caPEM)
	if len(entry) != 3 || entry[0] != "/bin/sh" || entry[1] != "-c" || !strings.HasSuffix(entry[2], ")\n"+KeepRunning) {
		t.Fatalf("wrapped empty entrypoint = %q, want the CA script and then KeepRunning", entry)
	}
	root, path := t.TempDir(), sandboxtest.MinimalPath(t)
	ran := filepath.Join(root, "sleep-ran")
	sandboxtest.AddProgram(t, path, "sleep", `echo "$*" >'`+ran+`'`)
	cmd := exec.Command(entry[0], entry[1], strings.ReplaceAll(entry[2], "/etc/", filepath.Join(root, "etc")+"/"))
	cmd.Env = []string{"PATH=" + path}
	if out, err := sandboxtest.Output(t, cmd, 20*time.Second); err != nil || len(out) != 0 {
		t.Fatalf("wrapped empty entrypoint = %v, output %q", err, out)
	}
	if got := readTestFile(t, ran); got != "infinity\n" {
		t.Fatalf("sleep ran with %q, want infinity", got)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "bex", "sandbox-broker-ca-bundle.crt")); err != nil {
		t.Fatalf("the CA script did not run first: %v", err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// w3/m761: a sandbox that reaches the broker gets the CA script in front of
// its entrypoint. The script runs in a subshell, so the entrypoint behind it
// still decides the starting directory from the directory the runtime started
// it in, and still runs to its end.
func TestTheBrokerCAScriptLeavesTheEntrypointItsDirectory(t *testing.T) {
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	root := fileRoundtripTempDir(t)
	workdir, record := filepath.Join(root, "app"), filepath.Join(root, "record", "start-directory")
	if err := os.MkdirAll(filepath.Join(workdir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := wrapEntrypointWithBrokerCA([]string{"/bin/sh", "-c", sandboxdir.Decide + `decide_start_dir "` + record + `" "${1:-}"
printf 'reached-the-end %s' "$(pwd)"`, "_", workdir}, caPEM)
	if len(entry) != 5 {
		t.Fatalf("wrapped entrypoint = %q, want one sh -c script with _ <workdir>", entry)
	}
	script := entry[2]
	for _, dir := range []string{"bex", "ssl", "pki"} {
		script = strings.ReplaceAll(script, "/etc/"+dir, filepath.Join(root, "etc", dir))
	}
	cmd := exec.Command(entry[0], entry[1], script, entry[3], entry[4])
	cmd.Dir = workdir
	out, err := cmd.Output()
	if err != nil || string(out) != "reached-the-end "+workdir {
		t.Fatalf("wrapped entrypoint = %q, %v; want it to end in %q", out, err, workdir)
	}
	if got, err := os.ReadFile(record); err != nil || string(got) != workdir+"\n" {
		t.Fatalf("record = %q, %v; want %q", got, err, workdir)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "bex", "sandbox-broker-ca-bundle.crt")); err != nil {
		t.Fatalf("the CA script did not run: %v", err)
	}
}

// w3-routine/m828: when an imported image passes its WorkingDir as trailing
// positional arguments (`_ /`) to `sh -c <script>`, wrapEntrypointWithBrokerCA
// keeps a single `sh -c` invocation and preserves `$1` across the CA bootstrap
// subshell so decide_start_dir records `/` when started in `/`.
func TestWrapEntrypointWithBrokerCAPreservesWorkingDirArg(t *testing.T) {
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	root := fileRoundtripTempDir(t)
	record := filepath.Join(root, "record", "start-directory")
	orig := []string{
		"/bin/sh", "-c",
		sandboxdir.Decide + `decide_start_dir "` + record + `" "${1:-}"` + "\n" + `printf 'reached-the-end %s' "$1"`,
		"_", "/",
	}
	entry := wrapEntrypointWithBrokerCA(orig, caPEM)
	if len(entry) != 5 || entry[0] != "/bin/sh" || entry[1] != "-c" || entry[3] != "_" || entry[4] != "/" {
		t.Fatalf("wrapped entrypoint = %q, want 5-arg sh -c preserving _ /", entry)
	}
	script := entry[2]
	for _, dir := range []string{"bex", "ssl", "pki"} {
		script = strings.ReplaceAll(script, "/etc/"+dir, filepath.Join(root, "etc", dir))
	}
	args := append([]string{entry[1], script}, entry[3:]...)
	cmd := exec.Command(entry[0], args...)
	cmd.Dir = "/"
	out, err := cmd.Output()
	if err != nil || string(out) != "reached-the-end /" {
		t.Fatalf("wrapped entrypoint = %q, %v; want reached-the-end /", out, err)
	}
	if got, err := os.ReadFile(record); err != nil || string(got) != "/\n" {
		t.Fatalf("record = %q, %v; want /\\n", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "bex", "sandbox-broker-ca-bundle.crt")); err != nil {
		t.Fatalf("the CA script did not run: %v", err)
	}
}

func TestBrokerConfigResolveCAPEMFromPath(t *testing.T) {
	now := time.Now().UTC()
	caPEM, keyPEM, _, _ := generateTestCA(t, "disk-broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	dir := t.TempDir()
	pubPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(pubPath, caPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &BrokerConfig{
		ProxyURL:   "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
		CACertPath: pubPath,
		Now:        func() time.Time { return now },
	}
	got, err := cfg.ResolveCAPEM(context.Background())
	if err != nil || !bytes.Equal(got, caPEM) {
		t.Fatalf("ResolveCAPEM from disk = (%d bytes, %v)", len(got), err)
	}
	// Disk file containing a private key must fail closed.
	keyedPath := filepath.Join(dir, "leaked.pem")
	if err := os.WriteFile(keyedPath, append(bytes.Clone(caPEM), keyPEM...), 0o600); err != nil {
		t.Fatal(err)
	}
	badCfg := &BrokerConfig{
		ProxyURL:   "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086",
		CACertPath: keyedPath,
		Now:        func() time.Time { return now },
	}
	if _, err := badCfg.ResolveCAPEM(context.Background()); err == nil {
		t.Fatal("ResolveCAPEM accepted a PEM file containing a private key")
	}
}

type fakeGroupStore struct {
	defaultGroup store.SandboxGroup
	groups       map[string]store.SandboxGroup
	members      map[string]store.SandboxGroupMember
}

func (f *fakeGroupStore) CreateSandboxGroup(context.Context, string, string, string, string, int, int) (store.SandboxGroup, error) {
	return store.SandboxGroup{}, nil
}
func (f *fakeGroupStore) EnsureDefaultSandboxGroup(context.Context, string, int) (store.SandboxGroup, error) {
	return f.defaultGroup, nil
}
func (f *fakeGroupStore) DefaultSandboxGroup(context.Context, string) (store.SandboxGroup, error) {
	if f.defaultGroup.ID == "" {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return f.defaultGroup, nil
}
func (f *fakeGroupStore) SandboxGroups(context.Context, string) ([]store.SandboxGroup, error) {
	out := make([]store.SandboxGroup, 0, len(f.groups))
	for _, g := range f.groups {
		out = append(out, g)
	}
	return out, nil
}
func (f *fakeGroupStore) SandboxGroup(_ context.Context, _, id string) (store.SandboxGroup, error) {
	g, ok := f.groups[id]
	if !ok {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}
func (f *fakeGroupStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	g, ok := f.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}
func (f *fakeGroupStore) UpdateSandboxGroup(context.Context, string, string, *string, *int) (store.SandboxGroup, bool, error) {
	return store.SandboxGroup{}, false, nil
}
func (f *fakeGroupStore) SetDefaultSandboxGroup(context.Context, string, string) (store.SandboxGroup, bool, error) {
	return store.SandboxGroup{}, false, nil
}
func (f *fakeGroupStore) MarkSandboxGroupDeleting(context.Context, string, string) (store.SandboxGroup, error) {
	return store.SandboxGroup{}, nil
}
func (f *fakeGroupStore) ClaimStaleSandboxGroupDeletes(context.Context, time.Duration) ([]store.SandboxGroup, error) {
	return nil, nil
}
func (f *fakeGroupStore) DeleteSandboxGroup(context.Context, string, string) error { return nil }
func (f *fakeGroupStore) SandboxGroupMembers(context.Context, string) (map[string]store.SandboxGroupMember, error) {
	return f.members, nil
}
func (f *fakeGroupStore) WithSandboxAdmission(ctx context.Context, _ string, fn func(store.SandboxAdmission) error) error {
	return fn(&fakeAdmission{f: f})
}
func (f *fakeGroupStore) SetSandboxSlotLease(context.Context, string, string, *time.Time) error {
	return nil
}
func (f *fakeGroupStore) ReleaseSandboxSlot(context.Context, string, string) error { return nil }
func (f *fakeGroupStore) PruneSandboxGroupMembers(context.Context, string, []string) error {
	return nil
}

type fakeAdmission struct{ f *fakeGroupStore }

func (a *fakeAdmission) Members(context.Context) (map[string]store.SandboxGroupMember, error) {
	return a.f.members, nil
}
func (a *fakeAdmission) EndedCreates(context.Context) (map[string]bool, error) {
	return nil, nil
}
func (a *fakeAdmission) EnsureDefault(context.Context, int) (store.SandboxGroup, error) {
	return a.f.defaultGroup, nil
}
func (a *fakeAdmission) Group(_ context.Context, id string) (store.SandboxGroup, error) {
	if g, ok := a.f.groups[id]; ok {
		return g, nil
	}
	if a.f.defaultGroup.ID == id && id != "" {
		return a.f.defaultGroup, nil
	}
	return store.SandboxGroup{}, store.ErrNotFound
}
func (a *fakeAdmission) Bind(_ context.Context, sandboxID, groupID string, _ time.Time) error {
	if a.f.members == nil {
		a.f.members = map[string]store.SandboxGroupMember{}
	}
	a.f.members[sandboxID] = store.SandboxGroupMember{GroupID: groupID}
	return nil
}

type noopSessionEgress struct{}

func (noopSessionEgress) PrepareSetup(context.Context, string, string, string, sessionegress.Egress) error {
	return nil
}
func (noopSessionEgress) PrepareBuild(context.Context, string, string, sessionegress.Egress) error {
	return nil
}
func (noopSessionEgress) TransitionToAgent(context.Context, string, string, string, sessionegress.Egress) error {
	return nil
}
func (noopSessionEgress) Delete(context.Context, string, string) error { return nil }

// TestSandboxGroupLabelAndBrokerWiringAcrossCreateAndResume verifies t002 & t003
// invariants across default-group create, explicit-group create, allow-list,
// deny-all, agent-session exclusion, and resume metadata patching.
func TestSandboxGroupLabelAndBrokerWiringAcrossCreateAndResume(t *testing.T) {
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	const proxyURL = "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086"

	ws := ids.New(ids.Workspace)
	defaultGroupID := ids.New(ids.SandboxGroup)
	explicitGroupID := ids.New(ids.SandboxGroup)

	groups := &fakeGroupStore{
		defaultGroup: store.SandboxGroup{ID: defaultGroupID, WorkspaceID: ws, Name: "default", IsDefault: true, ConcurrencyLimit: 100},
		groups: map[string]store.SandboxGroup{
			defaultGroupID:  {ID: defaultGroupID, WorkspaceID: ws, Name: "default", IsDefault: true, ConcurrencyLimit: 100},
			explicitGroupID: {ID: explicitGroupID, WorkspaceID: ws, Name: "custom", IsDefault: false, ConcurrencyLimit: 100},
		},
		members: map[string]store.SandboxGroupMember{},
	}

	var (
		created []createRequest
		patched []map[string]string
		boxes   = map[string]osSandbox{}
		seq     int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/sandboxes":
			var req createRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode create: %v", err)
			}
			created = append(created, req)
			seq++
			id := fmt.Sprintf("os-%d", seq)
			box := osSandbox{ID: id, Metadata: req.Metadata, Image: req.Image}
			box.Status.State = "Running"
			boxes[id] = box
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(box)
		case r.Method == http.MethodGet && r.URL.Path == "/sandboxes":
			list := make([]osSandbox, 0, len(boxes))
			for _, b := range boxes {
				list = append(list, b)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": list})
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/metadata"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/sandboxes/"), "/metadata")
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			patched = append(patched, body)
			if b, ok := boxes[id]; ok {
				for k, v := range body {
					b.Metadata[k] = v
				}
				boxes[id] = b
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(boxes[id])
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/renew-expiration"):
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/resume"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/sandboxes/"), "/resume")
			if b, ok := boxes[id]; ok {
				b.Status.State = "Running"
				boxes[id] = b
			}
			w.WriteHeader(http.StatusOK)
		default:
			if strings.HasPrefix(r.URL.Path, "/sandboxes/") {
				id := strings.TrimPrefix(r.URL.Path, "/sandboxes/")
				if b, ok := boxes[id]; ok {
					_ = json.NewEncoder(w).Encode(b)
					return
				}
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: fakeWorkspace{"usr-test": ws},
		},
		Client:          NewClient(srv.URL),
		DefaultTemplate: "base",
		DefaultPlan:     Plan1C2G,
		Templates: map[string]Template{
			"base":  {Image: "bash:5.3", Entrypoint: []string{"/bin/sh", "-c", "exec sleep infinity"}, Env: map[string]string{"HOME": "/home/render"}},
			"agent": {Image: "agent:latest", Entrypoint: []string{"bex-agent-driver"}, SessionOnly: true},
		},
		Groups:        groups,
		SandboxEgress: &fakeSandboxEgress{},
		SessionEgress: noopSessionEgress{},
		Broker:        &BrokerConfig{ProxyURL: proxyURL, CACertPEM: caPEM},
	}

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "usr-test"})

	// 1. Default group + allow-all
	if _, err := svc.Create(ctx, CreateRequest{OwnerID: ws}); err != nil {
		t.Fatalf("create default allow-all: %v", err)
	}
	req1 := created[len(created)-1]
	if req1.Metadata[sessionegress.SandboxGroupLabel] != defaultGroupID {
		t.Fatalf("default create group label = %q, want %q", req1.Metadata[sessionegress.SandboxGroupLabel], defaultGroupID)
	}
	if req1.Env["SSL_CERT_FILE"] != SandboxBrokerCABundleFile || req1.Env["HOME"] != "/home/render" {
		t.Fatalf("default allow-all env missing broker wiring: %v", req1.Env)
	}
	assertNoProxyEnv(t, req1.Env)

	// 2. Explicit group + allow-list
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID:        ws,
		SandboxGroupID: explicitGroupID,
		NetworkPolicy: &NetworkPolicy{
			Default: NetworkPolicyAllowList,
			Rules:   []NetworkPolicyRule{{Domain: "api.example.com", Protocol: NetworkPolicyProtocolHTTPS}},
		},
	}); err != nil {
		t.Fatalf("create explicit allow-list: %v", err)
	}
	req2 := created[len(created)-1]
	if req2.Metadata[sessionegress.SandboxGroupLabel] != explicitGroupID {
		t.Fatalf("explicit create group label = %q, want %q", req2.Metadata[sessionegress.SandboxGroupLabel], explicitGroupID)
	}
	if req2.Env["NODE_EXTRA_CA_CERTS"] != SandboxBrokerCACertFile {
		t.Fatalf("allow-list env missing broker wiring: %v", req2.Env)
	}
	assertNoProxyEnv(t, req2.Env)

	// 3. Explicit group + deny-all: stamps group label, the TLS variables and no broker CA
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID:        ws,
		SandboxGroupID: explicitGroupID,
		NetworkPolicy:  &NetworkPolicy{Default: NetworkPolicyDenyAll},
	}); err != nil {
		t.Fatalf("create deny-all: %v", err)
	}
	req3 := created[len(created)-1]
	if req3.Metadata[sessionegress.SandboxGroupLabel] != explicitGroupID {
		t.Fatalf("deny-all group label = %q, want %q", req3.Metadata[sessionegress.SandboxGroupLabel], explicitGroupID)
	}
	if req3.Env["SSL_CERT_FILE"] != SandboxBrokerCABundleFile || req3.Env["NODE_EXTRA_CA_CERTS"] != SandboxBrokerCABundleFile {
		t.Fatalf("deny-all env = %v, want the TLS variables naming the bundle", req3.Env)
	}
	assertNoProxyEnv(t, req3.Env)
	if strings.Contains(strings.Join(req3.Entrypoint, " "), "CERTIFICATE") {
		t.Fatalf("deny-all must not inject the broker CA: %v", req3.Entrypoint)
	}

	// 4. Agent-session sandbox: NO bex.co/sandbox-group label, NO broker proxy env
	sessionID := ids.New(ids.AgentSession)
	if _, err := NewAgentSessionLifecycle(svc).CreateAgentSessionSandbox(ctx, AgentSessionSandbox{
		WorkspaceID:   ws,
		Template:      "agent",
		SessionID:     sessionID,
		Repository:    "bex-co/bex",
		Branch:        "bex-agent/test",
		ModelEndpoint: "api.anthropic.com",
		ModelAPIKey:   agentsession.ModelKeyPlaceholder(sessionID),
	}); err != nil {
		t.Fatalf("create agent session sandbox: %v", err)
	}
	req4 := created[len(created)-1]
	if _, hasGroup := req4.Metadata[sessionegress.SandboxGroupLabel]; hasGroup {
		t.Fatalf("agent-session sandbox must never carry %s", sessionegress.SandboxGroupLabel)
	}
	if _, hasProxy := req4.Env["HTTPS_PROXY"]; hasProxy {
		t.Fatalf("agent-session sandbox must never receive /v1/sandboxes broker HTTPS_PROXY: %v", req4.Env)
	}
	for k := range tlsEnv(false) {
		if v, ok := req4.Env[k]; ok {
			t.Errorf("agent-session env[%q] = %q, want unset: its TLS variables are the session's own", k, v)
		}
	}

	// 5. Resuming a pre-m535 suspended sandbox missing bex.co/sandbox-group patches it before resume.
	legacyPubID := ids.New(ids.Sandbox)
	groups.members[legacyPubID] = store.SandboxGroupMember{GroupID: explicitGroupID}
	boxes["os-legacy"] = osSandbox{
		ID: "os-legacy",
		Metadata: map[string]string{
			metadataOwner:         "usr-test",
			metadataWorkspace:     ws,
			metadataRegime:        metadataSandboxRegime,
			metadataNetworkPolicy: string(NetworkPolicyAllowAll),
			metadataEgress:        string(NetworkPolicyAllowAll),
			metadataPublicID:      legacyPubID,
			metadataPlan:          string(Plan1C2G),
			metadataTimeout:       "3600",
			metadataIdleTimeout:   "900",
		},
	}
	b := boxes["os-legacy"]
	b.Status.State = "Paused"
	boxes["os-legacy"] = b

	if err := svc.Resume(core.WithWorkspace(ctx, ws), legacyPubID); err != nil {
		t.Fatalf("resume legacy suspended sandbox: %v", err)
	}
	if len(patched) == 0 || patched[len(patched)-1][sessionegress.SandboxGroupLabel] != explicitGroupID {
		t.Fatalf("resume patch = %v, want %s=%s", patched, sessionegress.SandboxGroupLabel, explicitGroupID)
	}
}
