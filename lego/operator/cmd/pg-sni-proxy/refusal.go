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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

const (
	gssEncRequestMagic   = int32(80877104) // 0x04D21630 — PostgreSQL GSSENCRequest magic
	gssDeclineByte       = byte('N')       // server replies 'N' to decline GSSAPI encryption
	startupMajorVersion  = uint16(3)
	maxStartupMessageLen = 10000 // PostgreSQL MAX_STARTUP_PACKET_LENGTH

	// rejectTLSRequired and rejectNoSNI count client protocol refusals in
	// bex_pg_proxy_connections_rejected_total. They are invalid client
	// openings, not capacity shedding, so DatastoreProxyShedding leaves them
	// out (matching kv-sni-proxy's reason="allowlist").
	rejectTLSRequired = "tls_required"
	rejectNoSNI       = "no_sni"

	errSeverityFatal  = "FATAL"
	errCodeAuthSpec   = "28000"
	errMsgTLSRequired = "SSL/TLS required"
	errMsgNoSNI       = "No SNI information found"
)

var (
	pgErrorTLSRequired = encodePGError(errSeverityFatal, errCodeAuthSpec, errMsgTLSRequired)
	pgErrorNoSNI       = encodePGError(errSeverityFatal, errCodeAuthSpec, errMsgNoSNI)
)

// encodePGError encodes a PostgreSQL v3 ErrorResponse ('E') with localized and
// non-localized severity, SQLSTATE code, and primary message.
func encodePGError(severity, code, message string) []byte {
	bodyLen := (1 + len(severity) + 1) + // 'S' + severity + NUL
		(1 + len(severity) + 1) + // 'V' + severity + NUL
		(1 + len(code) + 1) + // 'C' + code + NUL
		(1 + len(message) + 1) + // 'M' + message + NUL
		1 // terminating NUL
	buf := make([]byte, 0, 1+4+bodyLen)
	buf = append(buf, 'E')
	buf = binary.BigEndian.AppendUint32(buf, uint32(4+bodyLen))
	buf = append(buf, 'S')
	buf = append(buf, severity...)
	buf = append(buf, 0)
	buf = append(buf, 'V')
	buf = append(buf, severity...)
	buf = append(buf, 0)
	buf = append(buf, 'C')
	buf = append(buf, code...)
	buf = append(buf, 0)
	buf = append(buf, 'M')
	buf = append(buf, message...)
	buf = append(buf, 0)
	buf = append(buf, 0)
	return buf
}

type infoLogger interface {
	Info(msg string, keysAndValues ...any)
}

func isPGControlRequest(peek [8]byte, code int32) bool {
	return int32(binary.BigEndian.Uint32(peek[0:4])) == sslRequestLen &&
		int32(binary.BigEndian.Uint32(peek[4:8])) == code
}

func isSSLRequest(peek [8]byte) bool {
	return isPGControlRequest(peek, sslRequestMagic)
}

func isGSSENCRequest(peek [8]byte) bool {
	return isPGControlRequest(peek, gssEncRequestMagic)
}

// isStartupHeader reports whether peek is the 8-byte header of a bounded
// PostgreSQL protocol 3.x StartupMessage (length 8..10,000, major version 3).
// SSLRequest (1234.5679), GSSENCRequest (1234.5680), CancelRequest (1234.5678),
// TLS records (byte 0 = 0x16 → length > 369M) and oversized packets all return false.
func isStartupHeader(peek [8]byte) (int, bool) {
	length := binary.BigEndian.Uint32(peek[0:4])
	version := binary.BigEndian.Uint32(peek[4:8])
	if length < 8 || length > maxStartupMessageLen {
		return 0, false
	}
	if uint16(version>>16) != startupMajorVersion {
		return 0, false
	}
	return int(length), true
}

func drainStartupBody(r io.Reader, msgLen int) error {
	rem := int64(msgLen - 8)
	if rem <= 0 {
		return nil
	}
	_, err := io.CopyN(io.Discard, r, rem)
	return err
}

// newNoSNITLSConfig generates an in-memory self-signed ECDSA P-256 certificate
// used solely to complete the TLS handshake on a connection whose ClientHello
// carried no SNI (so no database was named) and send PostgreSQL's
// "FATAL: No SNI information found" ErrorResponse. Never written to disk.
func newNoSNITLSConfig() (*tls.Config, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ECDSA P-256 key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("generate certificate serial: %w", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "bex-pg-sni-proxy"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("create self-signed certificate: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{der},
			PrivateKey:  key,
		}},
		MinVersion: tls.VersionTLS12,
		// Direct-TLS PostgreSQL 17+ clients (sslnegotiation=direct) require
		// ALPN "postgresql"; preamble clients offer no ALPN and ignore this.
		NextProtos: []string{"postgresql"},
	}, nil
}

// replayConn wraps a net.Conn so its first reads replay an already-buffered
// ClientHello record and any remaining bytes in the bufio.Reader.
type replayConn struct {
	net.Conn
	r io.Reader
}

func (c *replayConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

// refuseTLSRequired drains the remainder of a plaintext StartupMessage within
// the handshake deadline, counts the refusal, and replies with Render's
// "FATAL: SSL/TLS required" ErrorResponse.
func refuseTLSRequired(
	conn net.Conn,
	reader io.Reader,
	meter *sniproxy.ByteMeter,
	source netip.Addr,
	msgLen int,
	log infoLogger,
) {
	if err := drainStartupBody(reader, msgLen); err != nil {
		return
	}
	meter.Reject(rejectTLSRequired)
	log.Info("connection refused: TLS required", "source", source.String())
	_, _ = conn.Write(pgErrorTLSRequired)
}

// refuseNoSNI completes a TLS handshake for a ClientHello that named no server,
// reads and drains its StartupMessage within the handshake deadline, and
// replies with Render's "FATAL: No SNI information found" ErrorResponse. Like
// refuseTLSRequired, it counts the refusal only once the opening is drained,
// so a failed handshake or a stalled StartupMessage counts nothing.
func refuseNoSNI(
	conn net.Conn,
	reader io.Reader,
	clientHello []byte,
	tlsCfg *tls.Config,
	meter *sniproxy.ByteMeter,
	source netip.Addr,
	log infoLogger,
) {
	if tlsCfg == nil {
		return
	}
	replay := &replayConn{
		Conn: conn,
		r:    io.MultiReader(bytes.NewReader(clientHello), reader),
	}
	tlsConn := tls.Server(replay, tlsCfg)
	if err := tlsConn.Handshake(); err != nil {
		log.Info("no-SNI refusal TLS handshake failed", "err", err)
		return
	}
	var header [8]byte
	if _, err := io.ReadFull(tlsConn, header[:]); err != nil {
		return
	}
	msgLen, ok := isStartupHeader(header)
	if !ok {
		return
	}
	if err := drainStartupBody(tlsConn, msgLen); err != nil {
		return
	}
	meter.Reject(rejectNoSNI)
	log.Info("connection refused: no SNI in ClientHello", "source", source.String())
	if _, err := tlsConn.Write(pgErrorNoSNI); err != nil {
		return
	}
	_ = tlsConn.Close()
}
