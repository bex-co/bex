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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func generateTestCert(
	t *testing.T, cn string, serial int64, dnsNames ...string,
) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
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
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

func TestCertReloaderLoadsAndHotReloadsAcrossSymlinkSwap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Mimic Kubernetes Secret volume projection: ..data -> ..v1, tls.crt -> ..data/tls.crt.
	v1Dir := filepath.Join(dir, "..v1")
	v2Dir := filepath.Join(dir, "..v2")
	if err := os.MkdirAll(v1Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(v2Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cert1, key1 := generateTestCert(t, "v1", 101, "oregon-keyvalue.kv.bex.co")
	cert2, key2 := generateTestCert(t, "v2", 202, "oregon-keyvalue.kv.bex.co")
	if err := os.WriteFile(filepath.Join(v1Dir, "tls.crt"), cert1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v1Dir, "tls.key"), key1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2Dir, "tls.crt"), cert2, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v2Dir, "tls.key"), key2, 0o600); err != nil {
		t.Fatal(err)
	}
	dataLink := filepath.Join(dir, "..data")
	if err := os.Symlink(v1Dir, dataLink); err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "tls.crt")
	keyPath := filepath.Join(dir, "tls.key")
	if err := os.Symlink(filepath.Join("..data", "tls.crt"), certPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..data", "tls.key"), keyPath); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	reloader := newCertReloader(certPath, keyPath)
	reloader.now = func() time.Time { return now }
	reloader.reloadInterval = time.Second
	reloader.lastCheck = now

	if !reloader.Available() {
		t.Fatal("reloader not available after initial load")
	}
	got1, err := reloader.GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("GetCertificate v1: %v", err)
	}
	leaf1, err := x509.ParseCertificate(got1.Certificate[0])
	if err != nil || leaf1.SerialNumber.Int64() != 101 {
		t.Fatalf("v1 serial = %v (err=%v), want 101", leaf1.SerialNumber, err)
	}

	// Atomically swap ..data -> ..v2 (cert-manager renewal).
	tmpLink := filepath.Join(dir, "..data_tmp")
	if err := os.Symlink(v2Dir, tmpLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmpLink, dataLink); err != nil {
		t.Fatal(err)
	}

	// Before reloadInterval elapses, cached cert stays active.
	gotCached, err := reloader.GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("GetCertificate cached: %v", err)
	}
	leafCached, _ := x509.ParseCertificate(gotCached.Certificate[0])
	if leafCached.SerialNumber.Int64() != 101 {
		t.Fatalf("cached serial = %v, want 101 before interval", leafCached.SerialNumber)
	}

	// Once reloadInterval elapses, renewed cert is served without restart.
	now = now.Add(2 * time.Second)
	got2, err := reloader.GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("GetCertificate v2: %v", err)
	}
	leaf2, err := x509.ParseCertificate(got2.Certificate[0])
	if err != nil || leaf2.SerialNumber.Int64() != 202 {
		t.Fatalf("v2 serial = %v (err=%v), want 202", leaf2.SerialNumber, err)
	}
}

func TestCertReloaderMissingStartupThenLateMountAndCorruptFallback(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	certPath := filepath.Join(dir, "tls.crt")
	keyPath := filepath.Join(dir, "tls.key")

	reloader := newCertReloader(certPath, keyPath)
	reloader.reloadInterval = 0
	if reloader.Available() {
		t.Fatal("expected unavailable when files do not exist yet")
	}

	cert1, key1 := generateTestCert(t, "late", 303, "frankfurt-keyvalue.kv.bex.co")
	if err := os.WriteFile(certPath, cert1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, key1, 0o600); err != nil {
		t.Fatal(err)
	}
	if !reloader.Available() {
		t.Fatal("expected available once files appear")
	}

	// Corrupt key on disk; reloader must keep serving the last valid cert.
	if err := os.WriteFile(keyPath, []byte("not-a-pem-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := reloader.GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("expected fallback to cached cert on corrupt update, got %v", err)
	}
	leaf, _ := x509.ParseCertificate(got.Certificate[0])
	if leaf.SerialNumber.Int64() != 303 {
		t.Fatalf("fallback serial = %v, want 303", leaf.SerialNumber)
	}
}

func TestLoadUpstreamRootCAs(t *testing.T) {
	t.Parallel()
	if pool, err := loadUpstreamRootCAs(""); err != nil || pool != nil {
		t.Fatalf("empty path = (%v, %v), want (nil, nil)", pool, err)
	}
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.crt")
	if err := os.WriteFile(badPath, []byte("not a cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadUpstreamRootCAs(badPath); err == nil {
		t.Fatal("expected error for invalid PEM")
	}
	certPEM, _ := generateTestCert(t, "ca", 404)
	goodPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(goodPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	pool, err := loadUpstreamRootCAs(goodPath)
	if err != nil || pool == nil {
		t.Fatalf("valid CA = (%v, %v), want non-nil pool", pool, err)
	}
}
