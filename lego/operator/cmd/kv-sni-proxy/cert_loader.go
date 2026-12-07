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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

const defaultCertReloadInterval = time.Second

// certReloader serves a mounted TLS key pair and picks up cert-manager renewals
// (and late Secret projection on first deploy) without restarting the proxy.
// If a renewal write fails transiently, the last valid certificate stays active.
type certReloader struct {
	certFile       string
	keyFile        string
	reloadInterval time.Duration
	now            func() time.Time

	mu        sync.RWMutex
	lastCheck time.Time
	certBytes []byte
	keyBytes  []byte
	cert      *tls.Certificate
}

func newCertReloader(certFile, keyFile string) *certReloader {
	if certFile == "" || keyFile == "" {
		return nil
	}
	r := &certReloader{
		certFile:       certFile,
		keyFile:        keyFile,
		reloadInterval: defaultCertReloadInterval,
		now:            time.Now,
	}
	_, _ = r.load(true)
	return r
}

// Available reports whether a valid certificate is currently loaded or can be
// loaded from disk right now.
func (r *certReloader) Available() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	loaded := r.cert != nil
	r.mu.RUnlock()
	if loaded {
		return true
	}
	cert, err := r.load(true)
	return err == nil && cert != nil
}

// GetCertificate implements tls.Config.GetCertificate with periodic file reload.
func (r *certReloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if r == nil {
		return nil, errors.New("regional TLS certificate is not configured")
	}
	return r.load(false)
}

func (r *certReloader) TLSConfig() *tls.Config {
	if r == nil {
		return nil
	}
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: r.GetCertificate,
	}
}

func (r *certReloader) load(force bool) (*tls.Certificate, error) {
	now := r.now()
	r.mu.RLock()
	if !force && r.cert != nil && r.reloadInterval > 0 {
		if elapsed := now.Sub(r.lastCheck); elapsed >= 0 && elapsed < r.reloadInterval {
			cert := r.cert
			r.mu.RUnlock()
			return cert, nil
		}
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	now = r.now()
	if !force && r.cert != nil && r.reloadInterval > 0 {
		if elapsed := now.Sub(r.lastCheck); elapsed >= 0 && elapsed < r.reloadInterval {
			return r.cert, nil
		}
	}

	certPEM, err := os.ReadFile(r.certFile)
	if err != nil {
		if r.cert != nil {
			return r.cert, nil
		}
		return nil, fmt.Errorf("read TLS certificate: %w", err)
	}
	keyPEM, err := os.ReadFile(r.keyFile)
	if err != nil {
		if r.cert != nil {
			return r.cert, nil
		}
		return nil, fmt.Errorf("read TLS key: %w", err)
	}
	if r.cert != nil && bytes.Equal(certPEM, r.certBytes) && bytes.Equal(keyPEM, r.keyBytes) {
		r.lastCheck = now
		return r.cert, nil
	}
	parsed, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		if r.cert != nil {
			return r.cert, nil
		}
		return nil, fmt.Errorf("parse TLS key pair: %w", err)
	}
	r.cert = &parsed
	r.certBytes = certPEM
	r.keyBytes = keyPEM
	r.lastCheck = now
	return r.cert, nil
}

// loadUpstreamRootCAs loads an optional PEM CA bundle layered over the system
// root pool for verifying upstream Key Value store certificates on :6380.
// An empty path returns (nil, nil), leaving Go's default system roots active.
func loadUpstreamRootCAs(caFile string) (*x509.CertPool, error) {
	if caFile == "" {
		return nil, nil
	}
	pemBytes, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read upstream CA file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("parse upstream CA file %s: no certificates found", caFile)
	}
	return pool, nil
}
