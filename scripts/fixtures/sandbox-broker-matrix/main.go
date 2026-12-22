// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// sandbox-broker-fixture provides the peers of the transparent credential
// broker matrix (scripts/verify-sandbox-transparent-broker.sh, w4/m1208): an
// HTTPS "internet" host that echoes what it received, and a stand-in for
// bex-api's internal broker lookup route. It is not shipped in a bex image.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: sandbox-broker-fixture gen-cert|https-echo|banner|lookup|connect-log ...")
	}
	var err error
	switch os.Args[1] {
	case "gen-cert":
		err = genCert(os.Args[2:])
	case "https-echo":
		err = serveHTTPSEcho(os.Args[2:])
	case "banner":
		err = serveBanner(os.Args[2:])
	case "lookup":
		err = serveLookup(os.Args[2:])
	case "connect-log":
		err = serveConnectLog(os.Args[2:])
	default:
		err = fmt.Errorf("unknown mode %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

// genCert writes a CA and a leaf signed by it, valid for every SAN given (a
// DNS name or an IP): `gen-cert <out-dir> <ca-name> <san>...`. The files are
// ca.crt, ca.key, tls.crt and tls.key.
func genCert(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: gen-cert <out-dir> <ca-name> <san>...")
	}
	dir, caName, sans := args[0], args[1], args[2:]
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	ca := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: caName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	// The parsed CA carries the subject key id Go generated, so the leaf gets
	// the authority key id Python 3.13's strict verification requires.
	if ca, err = x509.ParseCertificate(caDER); err != nil {
		return err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leaf := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: sans[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, san := range sans {
		if ip := net.ParseIP(san); ip != nil {
			leaf.IPAddresses = append(leaf.IPAddresses, ip)
		} else {
			leaf.DNSNames = append(leaf.DNSNames, san)
		}
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	for name, block := range map[string]*pem.Block{
		"ca.crt":  {Type: "CERTIFICATE", Bytes: caDER},
		"ca.key":  ecKeyBlock(caKey),
		"tls.crt": {Type: "CERTIFICATE", Bytes: leafDER},
		"tls.key": ecKeyBlock(leafKey),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		panic(err)
	}
	return n
}

func ecKeyBlock(key *ecdsa.PrivateKey) *pem.Block {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		panic(err)
	}
	return &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}
}

// echo is what https-echo answers: the request as the destination saw it.
type echo struct {
	Method  string              `json:"method"`
	URI     string              `json:"uri"`
	Host    string              `json:"host"`
	SNI     string              `json:"sni"`
	Peer    string              `json:"peer"`
	Headers map[string][]string `json:"headers"`
}

// serveHTTPSEcho answers every request with its own method, request URI
// (query included), Host, SNI, TCP peer and headers as JSON, on each address
// of a comma-separated list: `https-echo <addr>[,<addr>...] <cert> <key>`.
func serveHTTPSEcho(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: https-echo <addr>[,<addr>...] <cert> <key>")
	}
	server := &http.Server{
		// It bounds the TLS handshake too, so a client that waits 16 s before
		// its ClientHello still meets the server (w8-routine/m987).
		ReadHeaderTimeout: 30 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sni := ""
			if r.TLS != nil {
				sni = r.TLS.ServerName
			}
			body := echo{Method: r.Method, URI: r.RequestURI, Host: r.Host, SNI: sni, Peer: r.RemoteAddr, Headers: r.Header}
			line, _ := json.Marshal(body)
			log.Printf("echo %s", line)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(append(line, '\n'))
		}),
	}
	addrs := strings.Split(args[0], ",")
	errs := make(chan error, len(addrs))
	for _, addr := range addrs {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		go func() { errs <- server.ServeTLS(listener, args[1], args[2]) }()
	}
	return <-errs
}

// serveBanner is a server that speaks first, as SSH does: it greets each
// connection with "SSH-2.0-fixture\r\n" at once, then echoes what it reads.
// `banner <addr>`.
func serveBanner(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: banner <addr>")
	}
	listener, err := net.Listen("tcp", args[0])
	if err != nil {
		return err
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			if _, err := io.WriteString(conn, "SSH-2.0-fixture\r\n"); err != nil {
				return
			}
			_, _ = io.Copy(conn, conn)
		}()
	}
}

// serveLookup stands in for bex-api's internal broker lookup route
// (POST /internal/sandbox-broker/lookup on :8091): every sandbox the broker
// resolved is answered with the networkPolicy its bex.co/egress label names
// and the group's credentials from a JSON file. `lookup <addr> <creds.json>`.
// The broker signs its request; this stand-in does not check the signature,
// since the matrix tests the data plane, not the lookup's authentication.
func serveLookup(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: lookup <addr> <response.json>")
	}
	responses, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	// response.json maps a sandbox id to its lookup response.
	var bySandbox map[string]json.RawMessage
	if err := json.Unmarshal(responses, &bySandbox); err != nil {
		return err
	}
	server := &http.Server{
		Addr:              args[0],
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				SandboxID string `json:"sandboxId"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			response, ok := bySandbox[req.SandboxID]
			log.Printf("lookup %s %s known=%t", r.URL.Path, req.SandboxID, ok)
			if !ok {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(response)
		}),
	}
	return server.ListenAndServe()
}

// serveConnectLog is a stand-in broker: it logs each CONNECT's authority, its
// headers and the TCP peer it came from, then tunnels to the authority, or to
// the address in X-Bex-Original-Dst when the authority has no host.
// `connect-log <addr>`.
func serveConnectLog(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: connect-log <addr>")
	}
	server := &http.Server{
		Addr:              args[0],
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			line, _ := json.Marshal(map[string]any{"method": r.Method, "authority": r.Host, "peer": r.RemoteAddr, "headers": r.Header})
			log.Printf("connect %s", line)
			if r.Method != http.MethodConnect {
				http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
				return
			}
			target := r.Host
			if host, _, err := net.SplitHostPort(target); err != nil || host == "" || host == "-" {
				target = r.Header.Get("X-Bex-Original-Dst")
			}
			upstream, err := net.DialTimeout("tcp", target, 5*time.Second)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer upstream.Close()
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			conn, buf, err := hijacker.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			done := make(chan struct{}, 2)
			go func() { _, _ = io.Copy(upstream, buf); done <- struct{}{} }()
			go func() { _, _ = io.Copy(conn, upstream); done <- struct{}{} }()
			<-done
		}),
	}
	return server.ListenAndServe()
}
