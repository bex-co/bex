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

// egress-fixture provides dependency-free protocol peers for the isolated
// outbound-bandwidth traffic matrix. It is not shipped in a bex image.
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // WebSocket's wire protocol requires SHA-1.
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	websocketKey  = "dGhlIHNhbXBsZSBub25jZQ=="
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: egress-fixture ws-server|ws-client|tls-server|tls-client|pg-server|pg-client ...")
	}
	var err error
	switch os.Args[1] {
	case "ws-server":
		addr := ":8080"
		if len(os.Args) > 2 {
			addr = os.Args[2]
		}
		err = serveWebSocket(addr)
	case "ws-client":
		err = runWebSocketClient(os.Args[2:])
	case "tls-server":
		err = serveTLSFixture(argument(os.Args[2:], 0, ":6380"), false)
	case "tls-client":
		err = runTLSFixtureClient(os.Args[2:], false)
	case "pg-server":
		err = serveTLSFixture(argument(os.Args[2:], 0, ":5432"), true)
	case "pg-client":
		err = runTLSFixtureClient(os.Args[2:], true)
	case "idle":
		for {
			time.Sleep(time.Hour)
		}
	case "public-server":
		err = servePublicFixture(os.Args[2:])
	case "direct-client":
		err = runDirectClient(os.Args[2:])
	case "source-echo":
		err = serveSourceEcho(argument(os.Args[2:], 0, ":18001"))
	case "source-client":
		err = runSourceClient(os.Args[2:])
	case "cap-server":
		err = serveCapEcho(os.Args[2:])
	case "cap-client":
		err = runCapClient(os.Args[2:])
	case "release":
		// release <path>: ends a cap-client --hold <path> in the same Pod (the
		// image has no shell to touch a file with).
		if len(os.Args) != 3 {
			err = errors.New("usage: egress-fixture release <path>")
		} else {
			err = os.WriteFile(os.Args[2], nil, 0o600)
		}
	case "gen-cert":
		err = runGenCert(os.Args[2:])
	case "private-registry":
		err = servePrivateRegistry(os.Args[2:])
	case "registry-check":
		err = runRegistryCheck(os.Args[2:])
	default:
		err = fmt.Errorf("unknown mode %q", os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

func argument(args []string, index int, fallback string) string {
	if len(args) > index {
		return args[index]
	}
	return fallback
}

func serveWebSocket(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/bytes", func(writer http.ResponseWriter, request *http.Request) {
		count, err := strconv.Atoi(request.URL.Query().Get("n"))
		if err != nil || count < 0 || count > 1<<20 {
			http.Error(writer, "invalid n", http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/octet-stream")
		_, _ = writer.Write(bytes.Repeat([]byte{'h'}, count))
	})
	mux.HandleFunc("/ws", func(writer http.ResponseWriter, request *http.Request) {
		if err := websocketServer(writer, request); err != nil {
			log.Printf("websocket: %v", err)
		}
	})
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}

func websocketServer(writer http.ResponseWriter, request *http.Request) error {
	if !strings.EqualFold(request.Header.Get("Upgrade"), "websocket") {
		http.Error(writer, "websocket upgrade required", http.StatusUpgradeRequired)
		return nil
	}
	key := request.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(writer, "missing websocket key", http.StatusBadRequest)
		return nil
	}
	hijacker, ok := writer.(http.Hijacker)
	if !ok {
		return errors.New("HTTP server does not support hijacking")
	}
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return err
	}
	defer conn.Close()
	hash := sha1.Sum([]byte(key + websocketGUID)) //nolint:gosec // WebSocket protocol requirement.
	if _, err := fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(hash[:])); err != nil {
		return err
	}
	if err := rw.Flush(); err != nil {
		return err
	}
	requestPayload, _, err := readFrame(rw.Reader)
	if err != nil {
		return fmt.Errorf("read request frame: %w", err)
	}
	responseBytes, err := strconv.Atoi(request.Header.Get("X-Response-Bytes"))
	if err != nil || responseBytes < 1 || responseBytes > 1<<20 {
		return fmt.Errorf("invalid X-Response-Bytes %q", request.Header.Get("X-Response-Bytes"))
	}
	if _, err := writeFrame(rw.Writer, bytes.Repeat([]byte{'s'}, responseBytes), false); err != nil {
		return err
	}
	if err := rw.Flush(); err != nil {
		return err
	}
	log.Printf("served request_payload=%d response_payload=%d", len(requestPayload), responseBytes)
	return nil
}

func runWebSocketClient(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: egress-fixture ws-client <addr> <host> [request-bytes] [response-bytes]")
	}
	requestBytes, responseBytes := 2048, 4096
	var err error
	if len(args) > 2 {
		requestBytes, err = strconv.Atoi(args[2])
		if err != nil {
			return err
		}
	}
	if len(args) > 3 {
		responseBytes, err = strconv.Atoi(args[3])
		if err != nil {
			return err
		}
	}
	conn, err := net.DialTimeout("tcp", args[0], 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\nX-Response-Bytes: %d\r\n\r\n", args[1], websocketKey, responseBytes); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		return fmt.Errorf("read upgrade response: %w", err)
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		return fmt.Errorf("upgrade status: %s", response.Status)
	}
	if response.Header.Get("Sec-WebSocket-Accept") != expectedAccept(websocketKey) {
		return errors.New("invalid Sec-WebSocket-Accept")
	}
	requestWireBytes, err := writeFrame(conn, bytes.Repeat([]byte{'c'}, requestBytes), true)
	if err != nil {
		return err
	}
	payload, responseWireBytes, err := readFrame(reader)
	if err != nil {
		return err
	}
	if len(payload) != responseBytes {
		return fmt.Errorf("response payload: got %d, want %d", len(payload), responseBytes)
	}
	fmt.Printf("request_payload=%d request_wire=%d response_payload=%d response_wire=%d\n", requestBytes, requestWireBytes, responseBytes, responseWireBytes)
	return nil
}

func expectedAccept(key string) string {
	hash := sha1.Sum([]byte(key + websocketGUID)) //nolint:gosec // WebSocket protocol requirement.
	return base64.StdEncoding.EncodeToString(hash[:])
}

func writeFrame(writer io.Writer, payload []byte, masked bool) (int, error) {
	header := []byte{0x82}
	maskBit := byte(0)
	if masked {
		maskBit = 0x80
	}
	switch {
	case len(payload) < 126:
		header = append(header, maskBit|byte(len(payload)))
	case len(payload) <= 65535:
		header = append(header, maskBit|126, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(len(payload)))
	default:
		header = append(header, maskBit|127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(len(payload)))
	}
	body := append([]byte(nil), payload...)
	if masked {
		mask := [4]byte{0x13, 0x37, 0xc0, 0xde}
		header = append(header, mask[:]...)
		for i := range body {
			body[i] ^= mask[i%len(mask)]
		}
	}
	n, err := writer.Write(append(header, body...))
	return n, err
}

func readFrame(reader io.Reader) ([]byte, int, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, 0, err
	}
	length := uint64(header[1] & 0x7f)
	extendedBytes := 0
	switch length {
	case 126:
		encoded := make([]byte, 2)
		if _, err := io.ReadFull(reader, encoded); err != nil {
			return nil, 0, err
		}
		length = uint64(binary.BigEndian.Uint16(encoded))
		extendedBytes = 2
	case 127:
		encoded := make([]byte, 8)
		if _, err := io.ReadFull(reader, encoded); err != nil {
			return nil, 0, err
		}
		length = binary.BigEndian.Uint64(encoded)
		extendedBytes = 8
	}
	if length > 1<<20 {
		return nil, 0, fmt.Errorf("frame length %d exceeds fixture limit", length)
	}
	maskBytes := 0
	var mask [4]byte
	if header[1]&0x80 != 0 {
		if _, err := io.ReadFull(reader, mask[:]); err != nil {
			return nil, 0, err
		}
		maskBytes = len(mask)
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(reader, payload); err != nil {
		return nil, 0, err
	}
	if maskBytes > 0 {
		for i := range payload {
			payload[i] ^= mask[i%len(mask)]
		}
	}
	return payload, 2 + extendedBytes + maskBytes + len(payload), nil
}

func serveTLSFixture(addr string, postgres bool) error {
	certificate, err := selfSignedCertificate()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	for {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return acceptErr
		}
		go func() {
			if err := handleTLSFixture(conn, certificate, postgres); err != nil {
				log.Printf("TLS fixture: %v", err)
			}
		}()
	}
}

func handleTLSFixture(conn net.Conn, certificate tls.Certificate, postgres bool) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if postgres {
		var preamble [8]byte
		if _, err := io.ReadFull(conn, preamble[:]); err != nil {
			return err
		}
		if binary.BigEndian.Uint32(preamble[0:4]) != 8 || binary.BigEndian.Uint32(preamble[4:8]) != 80877103 {
			return errors.New("invalid PostgreSQL SSLRequest")
		}
		if _, err := conn.Write([]byte{'S'}); err != nil {
			return err
		}
	}
	tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13})
	if err := tlsConn.Handshake(); err != nil {
		return err
	}
	var lengths [8]byte
	if _, err := io.ReadFull(tlsConn, lengths[:]); err != nil {
		return err
	}
	requestBytes := binary.BigEndian.Uint32(lengths[0:4])
	responseBytes := binary.BigEndian.Uint32(lengths[4:8])
	if requestBytes > 1<<20 || responseBytes > 1<<20 {
		return errors.New("fixture payload exceeds 1 MiB")
	}
	if _, err := io.CopyN(io.Discard, tlsConn, int64(requestBytes)); err != nil {
		return err
	}
	if _, err := tlsConn.Write(bytes.Repeat([]byte{'d'}, int(responseBytes))); err != nil {
		return err
	}
	return tlsConn.CloseWrite()
}

func runTLSFixtureClient(args []string, postgres bool) error {
	if len(args) < 2 {
		return errors.New("usage: egress-fixture tls-client|pg-client <addr> <sni> [request-bytes] [response-bytes]")
	}
	requestBytes, responseBytes := 65536, 4096
	var err error
	if len(args) > 2 {
		requestBytes, err = strconv.Atoi(args[2])
		if err != nil {
			return err
		}
	}
	if len(args) > 3 {
		responseBytes, err = strconv.Atoi(args[3])
		if err != nil {
			return err
		}
	}
	conn, err := net.DialTimeout("tcp", args[0], 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if postgres {
		var preamble [8]byte
		binary.BigEndian.PutUint32(preamble[0:4], 8)
		binary.BigEndian.PutUint32(preamble[4:8], 80877103)
		if _, err := conn.Write(preamble[:]); err != nil {
			return err
		}
		var response [1]byte
		if _, err := io.ReadFull(conn, response[:]); err != nil {
			return err
		}
		if response[0] != 'S' {
			return fmt.Errorf("PostgreSQL proxy declined TLS: %q", response[0])
		}
	}
	tlsConn := tls.Client(conn, &tls.Config{
		ServerName: args[1], MinVersion: tls.VersionTLS13,
		InsecureSkipVerify: true, //nolint:gosec // Ephemeral self-signed live fixture.
	})
	if err := tlsConn.Handshake(); err != nil {
		return err
	}
	var lengths [8]byte
	binary.BigEndian.PutUint32(lengths[0:4], uint32(requestBytes))
	binary.BigEndian.PutUint32(lengths[4:8], uint32(responseBytes))
	if _, err := tlsConn.Write(append(lengths[:], bytes.Repeat([]byte{'c'}, requestBytes)...)); err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, tlsConn, int64(responseBytes)); err != nil {
		return err
	}
	fmt.Printf("request_payload=%d response_payload=%d tls=1 postgres_preamble=%t\n", requestBytes, responseBytes, postgres)
	return nil
}

func selfSignedCertificate() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return tls.Certificate{}, err
	}
	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "egress-matrix.invalid"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"*.db.bex.co", "*.kv.bex.co"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

func servePublicFixture(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: egress-fixture public-server <addr>")
	}
	tcpListener, err := net.Listen("tcp", args[0])
	if err != nil {
		return err
	}
	udpAddr, err := net.ResolveUDPAddr("udp", args[0])
	if err != nil {
		return err
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return err
	}
	go func() {
		buffer := make([]byte, 65535)
		for {
			n, peer, readErr := udpConn.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			if n >= 4 {
				responseBytes := int(binary.BigEndian.Uint32(buffer[:4]))
				if responseBytes <= 65507 {
					_, _ = udpConn.WriteToUDP(bytes.Repeat([]byte{'r'}, responseBytes), peer)
				}
			}
		}
	}()
	for {
		conn, acceptErr := tcpListener.Accept()
		if acceptErr != nil {
			return acceptErr
		}
		go func() {
			defer conn.Close()
			var lengths [8]byte
			if _, err := io.ReadFull(conn, lengths[:]); err != nil {
				return
			}
			requestBytes := binary.BigEndian.Uint32(lengths[0:4])
			responseBytes := binary.BigEndian.Uint32(lengths[4:8])
			if requestBytes > 1<<20 || responseBytes > 1<<20 {
				return
			}
			if _, err := io.CopyN(io.Discard, conn, int64(requestBytes)); err != nil {
				return
			}
			_, _ = conn.Write(bytes.Repeat([]byte{'r'}, int(responseBytes)))
		}()
	}
}

func runDirectClient(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: egress-fixture direct-client <tcp|udp> <addr> [request-bytes] [response-bytes]")
	}
	requestBytes, responseBytes := 4096, 1024
	var err error
	if len(args) > 2 {
		requestBytes, err = strconv.Atoi(args[2])
		if err != nil {
			return err
		}
	}
	if len(args) > 3 {
		responseBytes, err = strconv.Atoi(args[3])
		if err != nil {
			return err
		}
	}
	if args[0] == "udp" && requestBytes+4 > 65507 {
		return errors.New("UDP request exceeds one datagram")
	}
	conn, err := net.DialTimeout(args[0], args[1], 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var lengths [8]byte
	binary.BigEndian.PutUint32(lengths[0:4], uint32(requestBytes))
	binary.BigEndian.PutUint32(lengths[4:8], uint32(responseBytes))
	if args[0] == "udp" {
		payload := append(lengths[4:8], bytes.Repeat([]byte{'q'}, requestBytes)...)
		if _, err := conn.Write(payload); err != nil {
			return err
		}
	} else if _, err := conn.Write(append(lengths[:], bytes.Repeat([]byte{'q'}, requestBytes)...)); err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, conn, int64(responseBytes)); err != nil {
		return err
	}
	fmt.Printf("protocol=%s request_payload=%d response_payload=%d\n", args[0], requestBytes, responseBytes)
	return nil
}

// serveSourceEcho answers every TCP connection with the address it arrived
// from, so the egress-gateway matrix reads which address a pod's traffic left
// the cluster from at a peer it controls, never a third-party echo service.
func serveSourceEcho(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	for {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return acceptErr
		}
		host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		_, _ = fmt.Fprintln(conn, host)
		_ = conn.Close()
	}
}

// runSourceClient prints the address a source-echo peer saw, once per attempt:
// `source-client <addr> [attempts] [interval-ms]`. Each attempt prints
// `<unix-ms> ok <address>` or `<unix-ms> err <reason>`; one attempt (the
// default) exits non-zero on failure, so a refused connection fails the step.
func runSourceClient(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: egress-fixture source-client <addr> [attempts] [interval-ms]")
	}
	attempts, interval := 1, 100
	var err error
	if len(args) > 1 {
		if attempts, err = strconv.Atoi(args[1]); err != nil {
			return err
		}
	}
	if len(args) > 2 {
		if interval, err = strconv.Atoi(args[2]); err != nil {
			return err
		}
	}
	var last error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(interval) * time.Millisecond)
		}
		source, readErr := readSource(args[0])
		now := time.Now().UnixMilli()
		if readErr != nil {
			last = readErr
			fmt.Printf("%d err %v\n", now, readErr)
			continue
		}
		last = nil
		fmt.Printf("%d ok %s\n", now, source)
	}
	if attempts == 1 {
		return last
	}
	return nil
}

func readSource(addr string) (string, error) {
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// runGenCert writes a self-signed CA cert plus leaf cert/key valid for ipSAN
// (and optional DNS SANs): `gen-cert <ip> <out-dir>`.
func runGenCert(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: egress-fixture gen-cert <ip> <out-dir>")
	}
	ip := net.ParseIP(args[0])
	if ip == nil {
		return fmt.Errorf("invalid IP SAN %q", args[0])
	}
	outDir := args[1]
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caSerial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return err
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          caSerial,
		Subject:               pkix.Name{CommonName: "egress-matrix-registry-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leafSerial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: leafSerial,
		Subject:      pkix.Name{CommonName: args[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{ip},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caTmpl, &leafKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	leafKeyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outDir+"/ca.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(outDir+"/server.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), 0o644); err != nil {
		return err
	}
	return os.WriteFile(outDir+"/server.key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: leafKeyDER}), 0o600)
}

// servePrivateRegistry serves an HTTPS OCI Distribution v2 registry holding
// acme/private-app:v1 (built dynamically from this binary so pulled pods run
// cleanly on either arm64 or amd64). Every request must arrive from allowIP
// AND carry the expected Basic credential; every allow/deny logs the observed
// peer IP so verify-egress-gateway.sh can assert exact source IPs and ADR022
// credential isolation.
//
// Usage: private-registry <addr> <allow-ip> <user:pass> <cert-file> <key-file>
func servePrivateRegistry(args []string) error {
	if len(args) < 5 {
		return errors.New("usage: egress-fixture private-registry <addr> <allow-ip> <user:pass> <cert-file> <key-file>")
	}
	addr, allowIP, wantCred, certFile, keyFile := args[0], args[1], args[2], args[3], args[4]
	wantUser, wantPass, ok := strings.Cut(wantCred, ":")
	if !ok || wantUser == "" {
		return errors.New("credential must be user:pass")
	}

	layerBytes, diffID, err := buildFixtureLayer()
	if err != nil {
		return fmt.Errorf("build fixture layer: %w", err)
	}
	layerDigest := sha256Digest(layerBytes)

	cfgObj := map[string]any{
		"architecture": runtime.GOARCH,
		"os":           "linux",
		"config": map[string]any{
			"Entrypoint": []string{"/egress-fixture"},
		},
		"rootfs": map[string]any{
			"type":     "layers",
			"diff_ids": []string{diffID},
		},
	}
	cfgBytes, err := json.Marshal(cfgObj)
	if err != nil {
		return err
	}
	cfgDigest := sha256Digest(cfgBytes)

	manifestObj := map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{
			"mediaType": "application/vnd.oci.image.config.v1+json",
			"size":      len(cfgBytes),
			"digest":    cfgDigest,
		},
		"layers": []map[string]any{
			{
				"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip",
				"size":      len(layerBytes),
				"digest":    layerDigest,
			},
		},
	}
	manifestBytes, err := json.Marshal(manifestObj)
	if err != nil {
		return err
	}
	manifestDigest := sha256Digest(manifestBytes)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		peerIP, _, _ := net.SplitHostPort(r.RemoteAddr)
		if peerIP != allowIP {
			fmt.Printf("DENY_IP %s %s %s\n", peerIP, r.Method, r.URL.Path)
			http.Error(w, "source IP not in allowlist", http.StatusForbidden)
			return
		}
		user, pass, hasAuth := r.BasicAuth()
		if !hasAuth {
			fmt.Printf("CHALLENGE %s %s %s\n", peerIP, r.Method, r.URL.Path)
			w.Header().Set("WWW-Authenticate", `Basic realm="egress-matrix"`)
			w.Header().Set("Docker-Distribution-Api-Version", "registry/2.0")
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if user != wantUser || pass != wantPass {
			fmt.Printf("DENY_AUTH %s %s %s\n", peerIP, r.Method, r.URL.Path)
			http.Error(w, "invalid credentials", http.StatusForbidden)
			return
		}
		fmt.Printf("ALLOW %s %s %s\n", peerIP, r.Method, r.URL.Path)
		w.Header().Set("Docker-Distribution-Api-Version", "registry/2.0")

		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/acme/private-app/manifests/v1", "/v2/acme/private-app/manifests/" + manifestDigest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			w.Header().Set("Docker-Content-Digest", manifestDigest)
			w.Header().Set("Content-Length", strconv.Itoa(len(manifestBytes)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(manifestBytes)
			}
		case "/v2/acme/private-app/blobs/" + cfgDigest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.config.v1+json")
			w.Header().Set("Docker-Content-Digest", cfgDigest)
			w.Header().Set("Content-Length", strconv.Itoa(len(cfgBytes)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(cfgBytes)
			}
		case "/v2/acme/private-app/blobs/" + layerDigest:
			w.Header().Set("Content-Type", "application/vnd.oci.image.layer.v1.tar+gzip")
			w.Header().Set("Docker-Content-Digest", layerDigest)
			w.Header().Set("Content-Length", strconv.Itoa(len(layerBytes)))
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead {
				_, _ = w.Write(layerBytes)
			}
		default:
			http.NotFound(w, r)
		}
	})

	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("READY %s manifest=%s\n", addr, manifestDigest)
	return srv.ServeTLS(ln, "", "")
}

func buildFixtureLayer() (gzipBytes []byte, diffID string, err error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	exeBytes, err := os.ReadFile(exePath)
	if err != nil {
		return nil, "", err
	}
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	if err := tw.WriteHeader(&tar.Header{
		Name: "egress-fixture",
		Mode: 0o755,
		Size: int64(len(exeBytes)),
	}); err != nil {
		return nil, "", err
	}
	if _, err := tw.Write(exeBytes); err != nil {
		return nil, "", err
	}
	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	diffID = sha256Digest(tarBuf.Bytes())
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(tarBuf.Bytes()); err != nil {
		return nil, "", err
	}
	if err := gw.Close(); err != nil {
		return nil, "", err
	}
	return gzBuf.Bytes(), diffID, nil
}

func sha256Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// runRegistryCheck performs an HTTPS manifest read against the private
// registry fixture with optional HTTP CONNECT proxy:
// `registry-check <url> <user:pass> <ca-file> [proxy-url]`.
func runRegistryCheck(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: egress-fixture registry-check <url> <user:pass> <ca-file> [proxy-url]")
	}
	targetURL, cred, caFile := args[0], args[1], args[2]
	user, pass, ok := strings.Cut(cred, ":")
	if !ok {
		return errors.New("credential must be user:pass")
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return errors.New("invalid CA PEM")
	}
	tr := &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}
	if len(args) > 3 && args[3] != "" {
		proxyURL, err := url.Parse(args[3])
		if err != nil {
			return err
		}
		tr.Proxy = http.ProxyURL(proxyURL)
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(user, pass)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("registry answered status %d", resp.StatusCode)
	}
	fmt.Printf("ok %d %s\n", resp.StatusCode, resp.Header.Get("Docker-Content-Digest"))
	return nil
}

// serveCapEcho echoes on every address it is given, in TLS when the client
// starts a handshake and in plain TCP otherwise, and holds every connection
// open until its client closes it: the internet end of the connection-cap
// matrix (w41/m8).
func serveCapEcho(addrs []string) error {
	if len(addrs) == 0 {
		return errors.New("usage: egress-fixture cap-server <addr>...")
	}
	certificate, err := selfSignedCertificate()
	if err != nil {
		return err
	}
	config := &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	errs := make(chan error, len(addrs))
	for _, addr := range addrs {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					errs <- err
					return
				}
				go func() {
					defer conn.Close()
					reader := bufio.NewReader(conn)
					first, err := reader.Peek(1)
					if err != nil {
						return
					}
					var stream io.ReadWriter = struct {
						io.Reader
						io.Writer
					}{reader, conn}
					if first[0] == 0x16 { // a TLS handshake record
						stream = tls.Server(&peekedConn{Conn: conn, reader: reader}, config)
					}
					_, _ = io.Copy(stream, stream)
				}()
			}
		}()
	}
	return <-errs
}

type peekedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

// capTarget is one destination of runCapClient: tcp:<host:port> for plain
// TCP, tls:<name>:<port> for TLS with that name as SNI (resolved once, as an
// allow-list sandbox resolves through its DNS filter).
type capTarget struct {
	label, network, addr, sni string
}

func parseCapTarget(raw string) (capTarget, error) {
	kind, rest, ok := strings.Cut(raw, ":")
	if !ok || (kind != "tcp" && kind != "tls") {
		return capTarget{}, fmt.Errorf("target %q: want tcp:<host:port> or tls:<name:port>", raw)
	}
	target := capTarget{label: raw, network: kind, addr: rest}
	if kind == "tls" {
		host, port, err := net.SplitHostPort(rest)
		if err != nil {
			return capTarget{}, err
		}
		addrs, err := net.LookupHost(host + ".")
		if err != nil {
			return capTarget{}, err
		}
		chosen := addrs[0]
		for _, addr := range addrs {
			if ip := net.ParseIP(addr); ip != nil && ip.To4() != nil {
				chosen = addr
				break
			}
		}
		target.sni, target.addr = host, net.JoinHostPort(chosen, port)
	}
	return target, nil
}

func (t capTarget) dial(timeout time.Duration) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", t.addr, timeout)
	if err != nil || t.network == "tcp" {
		return conn, err
	}
	tlsConn := tls.Client(conn, &tls.Config{ServerName: t.sni, InsecureSkipVerify: true}) //nolint:gosec // a matrix peer's self-signed certificate
	_ = tlsConn.SetDeadline(time.Now().Add(timeout))
	if err := tlsConn.Handshake(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = tlsConn.SetDeadline(time.Time{})
	return tlsConn, nil
}

// echoOnce sends one line on conn and reads it back.
func echoOnce(conn net.Conn, line string) error {
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	defer func() { _ = conn.SetDeadline(time.Time{}) }()
	if _, err := io.WriteString(conn, line); err != nil {
		return err
	}
	got := make([]byte, len(line))
	if _, err := io.ReadFull(conn, got); err != nil {
		return err
	}
	if string(got) != line {
		return fmt.Errorf("echo %q, want %q", got, line)
	}
	return nil
}

// runCapClient holds <count> connections spread across the targets, each one
// echoing once, then reports whether one of the next few is refused (and how
// many opened past <count> first), whether every held connection still
// echoes, how many of <free> closed ones open again, whether one of the next
// few after those is refused, and which of the --private targets open while
// the cap is held. "A few" is 5% of <count>, at least 5: the kernel's count
// can trail a burst of hundreds of connections (ADR022).
//
// With --hold <path> it keeps the connections it holds after reporting, until
// `egress-fixture release <path>` creates the file (or 20 minutes pass), then
// echoes once more on each and reports how many answered on a second line
// ({"hold_echo": n}): another Pod's connections can be opened beside them
// (w41/019).
//
//	cap-client <count> <free> <target>... [--private <target>...] [--hold <path>]
func runCapClient(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: egress-fixture cap-client <count> <free> <target>... [--private <target>...] [--hold <path>]")
	}
	var hold string
	if i := slices.Index(args, "--hold"); i >= 0 {
		if i+1 >= len(args) {
			return errors.New("cap-client: --hold needs a path")
		}
		hold = args[i+1]
		args = slices.Delete(slices.Clone(args), i, i+2)
	}
	count, err := strconv.Atoi(args[0])
	if err != nil {
		return err
	}
	free, err := strconv.Atoi(args[1])
	if err != nil {
		return err
	}
	var targets, private []capTarget
	list := &targets
	for _, raw := range args[2:] {
		if raw == "--private" {
			list = &private
			continue
		}
		target, err := parseCapTarget(raw)
		if err != nil {
			return err
		}
		*list = append(*list, target)
	}
	type result struct {
		Held           int      `json:"held"`
		OpenErrors     []string `json:"open_errors"`
		NextRefused    bool     `json:"next_refused"`
		NextError      string   `json:"next_error"`
		PastCount      int      `json:"past_count"`
		HeldEcho       int      `json:"held_echo"`
		Reopened       int      `json:"reopened"`
		AfterRefused   bool     `json:"after_reopen_refused"`
		PrivateOpened  []string `json:"private_opened"`
		PrivateRefused []string `json:"private_refused"`
		Seconds        float64  `json:"seconds"`
	}
	var out result
	start := time.Now()
	held := make([]net.Conn, count)
	errs := make([]error, count)
	gate := make(chan struct{}, 256)
	done := make(chan int, count)
	for i := range count {
		go func() {
			gate <- struct{}{}
			defer func() { <-gate }()
			conn, err := targets[i%len(targets)].dial(20 * time.Second)
			if err == nil {
				if err = echoOnce(conn, fmt.Sprintf("open %d\n", i)); err != nil {
					_ = conn.Close()
					conn = nil
				}
			}
			held[i], errs[i] = conn, err
			done <- i
		}()
	}
	for range count {
		<-done
	}
	var open []net.Conn
	seen := map[string]bool{}
	for i, conn := range held {
		if conn != nil {
			open = append(open, conn)
		} else if msg := errs[i].Error(); !seen[msg] && len(out.OpenErrors) < 3 {
			seen[msg] = true
			out.OpenErrors = append(out.OpenErrors, msg)
		}
	}
	out.Held = len(open)
	slack := max(5, count/20)
	// tryPast opens up to slack more, each held until one is refused, then
	// closes them.
	tryPast := func() (refused bool, opened int, msg string) {
		var extra []net.Conn
		defer func() {
			for _, conn := range extra {
				_ = conn.Close()
			}
		}()
		for range slack {
			conn, err := targets[0].dial(10 * time.Second)
			if err != nil {
				return true, len(extra), err.Error()
			}
			extra = append(extra, conn)
		}
		return false, len(extra), ""
	}
	out.NextRefused, out.PastCount, out.NextError = tryPast()
	for i, conn := range open {
		if echoOnce(conn, fmt.Sprintf("held %d\n", i)) == nil {
			out.HeldEcho++
		}
	}
	for _, target := range private {
		if conn, err := target.dial(5 * time.Second); err != nil {
			out.PrivateRefused = append(out.PrivateRefused, target.label+": "+err.Error())
		} else {
			out.PrivateOpened = append(out.PrivateOpened, target.label)
			_ = conn.Close()
		}
	}
	free = min(free, len(open))
	for _, conn := range open[:free] {
		_ = conn.Close()
	}
	time.Sleep(time.Second)
	for i := range free {
		conn, err := targets[i%len(targets)].dial(10 * time.Second)
		if err == nil {
			open[i] = conn
			out.Reopened++
		}
	}
	out.AfterRefused, _, _ = tryPast()
	defer func() {
		for _, conn := range open {
			_ = conn.Close()
		}
	}()
	out.Seconds = time.Since(start).Round(100 * time.Millisecond).Seconds()
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil || hold == "" {
		return err
	}
	for deadline := time.Now().Add(20 * time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(hold); err == nil {
			break
		}
	}
	var after struct {
		HoldEcho int `json:"hold_echo"`
	}
	for i, conn := range open {
		if echoOnce(conn, fmt.Sprintf("hold %d\n", i)) == nil {
			after.HoldEcho++
		}
	}
	return json.NewEncoder(os.Stdout).Encode(after)
}
