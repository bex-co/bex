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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

const (
	// annotationRegion is appv1alpha1.AnnotationRegion, kept as a string literal
	// so cmd/kv-sni-proxy stays uncoupled from lego/types/v1alpha1 (w6/150).
	annotationRegion = "app.bex.co/region"
	// legacyRegion is what a store that records no region reads back
	// (datacenters.LegacyRegion): every new store records its region,
	// frankfurt when its create named none (w10/m1020). Kept as a literal,
	// like renderRegions, so no edit of lego/types rolls the proxy (ADR021 §10).
	legacyRegion = "oregon"

	// Pre-auth RESP command bounds matching Valkey's unauthenticated client
	// limits (networking.c and internal/kvinternalauth/proxy.go).
	maxPreAuthCommands = 16
	maxRefusedCommands = 64
	maxPreAuthArgs     = 10
	maxPreAuthArgBytes = 16 << 10

	noAuthReply           = "-NOAUTH Authentication required.\r\n"
	wrongPassReply        = "-WRONGPASS invalid username-password pair or user is disabled.\r\n"
	authArityReply        = "-ERR wrong number of arguments for 'auth' command\r\n"
	helloAuthSyntaxReply  = "-ERR Syntax error in HELLO option 'AUTH'\r\n"
	helloSyntaxReply      = "-ERR Syntax error in HELLO option\r\n"
	allowListRefusalReply = "-Client IP address is not in the allowlist.\r\n"
	maxClientsReply       = "-ERR max number of clients reached\r\n"
	okReply               = "+OK\r\n"
)

var (
	// renderRegions is Render's five logical regions (datacenters.RenderRegions).
	renderRegions = []string{"frankfurt", "ohio", "oregon", "singapore", "virginia"}

	errMalformedCommand = errors.New("kv-sni-proxy: malformed or oversized RESP command")
)

func isRenderRegion(region string) bool {
	return slices.Contains(renderRegions, region)
}

func effectiveRenderRegion(annotations map[string]string) string {
	if region := annotations[annotationRegion]; isRenderRegion(region) {
		return region
	}
	return legacyRegion
}

// regionalTLSConfig holds the hot-reloading platform certificate for
// <region>-keyvalue.<BEX_KV_DOMAIN> and optional root CAs for upstream TLS
// verification against each store's :6380 listener.
type regionalTLSConfig struct {
	certs           *certReloader
	upstreamRootCAs *x509.CertPool
}

func (c *regionalTLSConfig) available() bool {
	return c != nil && c.certs != nil && c.certs.Available()
}

// replayConn wraps a net.Conn so reads first drain buffered/replayed bytes
// before continuing from the underlying connection.
type replayConn struct {
	net.Conn
	r io.Reader
}

func (c *replayConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

// NetConn is the connection under c, as tls.Conn's is, so the relay reaches
// the stream's TCP socket.
func (c *replayConn) NetConn() net.Conn { return c.Conn }

type sniMode int

const (
	sniInvalid sniMode = iota
	sniPassthrough
	sniRegional
)

func (r *kvRouter) classifySNI(sni string, regionalAvailable bool) (sniMode, string) {
	lower := sniproxy.Hostname(sni)
	if lower == "" {
		if regionalAvailable {
			return sniRegional, ""
		}
		return sniInvalid, ""
	}
	if r.domain == "" {
		return sniInvalid, ""
	}
	base, ok := strings.CutSuffix(lower, "."+r.domain)
	if !ok || base == "" || strings.Contains(base, ".") {
		return sniInvalid, ""
	}
	if region, isReg := strings.CutSuffix(base, "-keyvalue"); isReg && isRenderRegion(region) {
		if regionalAvailable {
			return sniRegional, region
		}
		return sniInvalid, ""
	}
	return sniPassthrough, ""
}

// handleRegionalConn terminates TLS with the platform multi-SAN certificate,
// reads bounded pre-auth RESP commands until AUTH / HELLO ... AUTH identifies
// the target store, enforces region match and the store's IP allowlist, and
// relays the session over verified TLS to the store's :6380 listener.
func handleRegionalConn(
	conn net.Conn,
	reader *bufio.Reader,
	record []byte,
	requestedRegion string,
	source netip.Addr,
	deadline time.Time,
	router *kvRouter,
	meter *sniproxy.ByteMeter,
	limiter *sniproxy.Limiter,
	releaseHandshake func(),
	idle, maxLifetime time.Duration,
	regional *regionalTLSConfig,
	logger sniproxy.Logger,
) {
	tlsServer := tls.Server(&replayConn{
		Conn: conn,
		r:    io.MultiReader(bytes.NewReader(record), reader),
	}, regional.certs.TLSConfig())
	if err := tlsServer.SetDeadline(deadline); err != nil {
		return
	}
	if err := tlsServer.Handshake(); err != nil {
		logger.Info("regional TLS handshake failed", "region", requestedRegion, "err", err)
		return
	}
	defer func() { _ = tlsServer.Close() }()

	cmdReader := bufio.NewReaderSize(tlsServer, maxPreAuthArgBytes+2)
	var raw bytes.Buffer
	var (
		route   kvRoute
		verdict admission
		routed  bool
	)

	for range maxPreAuthCommands {
		raw.Reset()
		args, empty, err := readPreAuthRESPCommand(cmdReader, &raw)
		if err != nil {
			clear(raw.Bytes())
			return
		}
		if empty {
			continue
		}
		username, reply, quit := classifyPreAuthCommand(args)
		clearArgs(args)
		if reply != "" {
			clear(raw.Bytes())
			if _, err := io.WriteString(tlsServer, reply); err != nil || quit {
				return
			}
			continue
		}
		route, verdict = router.resolveRegional(username, requestedRegion, source)
		if verdict == unrouted {
			clear(raw.Bytes())
			logger.Info("regional auth failed: unknown route", "region", requestedRegion)
			if _, err := io.WriteString(tlsServer, wrongPassReply); err != nil {
				return
			}
			continue
		}
		routed = true
		break
	}

	if !routed {
		clear(raw.Bytes())
		return
	}

	if verdict == refused {
		clear(raw.Bytes())
		meter.Reject(rejectAllowList)
		logger.Info("connection refused by the allow list", "resource", route.ResourceID, "source", source.String())
		if _, err := io.WriteString(tlsServer, allowListRefusalReply); err != nil {
			return
		}
		answerAllowListRefusals(tlsServer, cmdReader)
		return
	}

	releaseHandshake()
	_ = tlsServer.SetDeadline(time.Time{})
	_ = conn.SetDeadline(time.Time{})

	releaseRoute, shed := limiter.AcquireRoute(route.Workspace, route.Route, route.Capacity)
	if shed != "" {
		clear(raw.Bytes())
		meter.Reject(shed)
		logger.Info("connection rejected: at capacity", "reason", shed,
			"resource", route.ResourceID, "capacity", route.Capacity, "workspace", route.Workspace)
		_ = tlsServer.SetWriteDeadline(time.Now().Add(handshakeTimeout))
		_, _ = io.WriteString(tlsServer, maxClientsReply)
		return
	}
	defer releaseRoute()

	upstreamCfg := &tls.Config{
		ServerName: route.ServerName,
		RootCAs:    regional.upstreamRootCAs,
		MinVersion: tls.VersionTLS12,
	}
	backend, err := tls.DialWithDialer(&net.Dialer{Timeout: dialTimeout}, "tcp", route.Backend, upstreamCfg)
	if err != nil {
		clear(raw.Bytes())
		logger.Error(err, "dial TLS backend", "resource", route.ResourceID)
		return
	}
	defer func() { _ = backend.Close() }()

	_, writeErr := backend.Write(raw.Bytes())
	clear(raw.Bytes())
	if writeErr != nil {
		logger.Error(writeErr, "forward opening auth", "resource", route.ResourceID)
		return
	}

	clientConn := &replayConn{Conn: tlsServer, r: cmdReader}
	sniproxy.CopyBidirectional(clientConn, backend, meter,
		route.Workspace, route.ResourceID, "key_value", idle, maxLifetime)
}

// answerAllowListRefusals answers subsequent commands sent on an already
// allowlist-refused connection (for example, valkey-cli following its refused
// AUTH with the requested command) with Render's refusal, never dialing any
// backend and bounded by maxRefusedCommands and the existing deadline.
func answerAllowListRefusals(conn net.Conn, reader *bufio.Reader) {
	for range maxRefusedCommands {
		_, empty, err := readPreAuthRESPCommand(reader, nil)
		if err != nil {
			return
		}
		if empty {
			continue
		}
		if _, err := io.WriteString(conn, allowListRefusalReply); err != nil {
			return
		}
	}
}

// classifyPreAuthCommand inspects a pre-auth RESP command and returns either a
// username to route (reply == ""), an immediate RESP error/OK reply, or quit.
func classifyPreAuthCommand(args [][]byte) (username, reply string, quit bool) {
	switch strings.ToUpper(string(args[0])) {
	case "QUIT":
		return "", okReply, true
	case "AUTH":
		switch len(args) {
		case 3:
			return string(args[1]), "", false
		case 2:
			return "", wrongPassReply, false
		default:
			return "", authArityReply, false
		}
	case "HELLO":
		user, replyErr, hasAuth := parseHelloAuth(args)
		if replyErr != "" {
			return "", replyErr, false
		}
		if !hasAuth {
			return "", noAuthReply, false
		}
		return user, "", false
	default:
		return "", noAuthReply, false
	}
}

// parseHelloAuth extracts the username from HELLO [protover [AUTH user pass] [SETNAME name]].
// Returns (username, "", true) when AUTH is present, ("", "", false) when HELLO
// has no AUTH option, or ("", respError, false) on syntax error.
func parseHelloAuth(args [][]byte) (username, replyErr string, hasAuth bool) {
	if len(args) < 2 {
		return "", "", false
	}
	for i := 2; i < len(args); {
		switch {
		case bytes.EqualFold(args[i], []byte("AUTH")):
			if i+2 >= len(args) {
				return "", helloAuthSyntaxReply, false
			}
			username = string(args[i+1])
			hasAuth = true
			i += 3
		case bytes.EqualFold(args[i], []byte("SETNAME")):
			if i+1 >= len(args) {
				return "", helloSyntaxReply, false
			}
			i += 2
		default:
			return "", helloSyntaxReply, false
		}
	}
	return username, "", hasAuth
}

func clearArgs(args [][]byte) {
	for i := range args {
		clear(args[i])
	}
}

// readPreAuthRESPCommand reads one RESP multibulk or inline command within
// Valkey's unauthenticated bounds (maxPreAuthArgs, maxPreAuthArgBytes).
// When raw is non-nil, every consumed byte is written to raw so AUTH / HELLO
// can be replayed verbatim to the upstream store.
// When raw is nil (the allowlist-refusal loop), bulk payloads are discarded
// without allocating.
func readPreAuthRESPCommand(reader *bufio.Reader, raw *bytes.Buffer) (args [][]byte, empty bool, err error) {
	line, err := readPreAuthLine(reader, raw)
	if err != nil {
		return nil, false, err
	}
	if len(line) == 0 || line[0] != '*' {
		if raw == nil {
			return nil, len(bytes.TrimSpace(line)) == 0, nil
		}
		parsed, err := splitInlineArgs(line)
		return parsed, len(parsed) == 0, err
	}
	argc, err := strconv.Atoi(string(line[1:]))
	if err != nil || argc > maxPreAuthArgs {
		return nil, false, errMalformedCommand
	}
	if argc <= 0 {
		return nil, true, nil
	}
	if raw != nil {
		args = make([][]byte, 0, argc)
	}
	for range argc {
		head, err := readPreAuthLine(reader, raw)
		if err != nil {
			return nil, false, err
		}
		length, bulk := bytes.CutPrefix(head, []byte("$"))
		size, err := strconv.Atoi(string(length))
		if !bulk || err != nil || size < 0 || size > maxPreAuthArgBytes {
			return nil, false, errMalformedCommand
		}
		if raw == nil {
			if _, err := reader.Discard(size); err != nil {
				return nil, false, err
			}
			var end [2]byte
			if _, err := io.ReadFull(reader, end[:]); err != nil {
				return nil, false, err
			}
			if string(end[:]) != "\r\n" {
				return nil, false, errMalformedCommand
			}
			continue
		}
		buf := make([]byte, size+2)
		n, err := io.ReadFull(reader, buf)
		raw.Write(buf[:n])
		if err != nil {
			clear(buf)
			return nil, false, err
		}
		if string(buf[size:]) != "\r\n" {
			clear(buf)
			return nil, false, errMalformedCommand
		}
		args = append(args, buf[:size])
	}
	return args, false, nil
}

func readPreAuthLine(reader *bufio.Reader, raw *bytes.Buffer) ([]byte, error) {
	line, err := reader.ReadSlice('\n')
	if raw != nil {
		raw.Write(line)
	}
	if errors.Is(err, bufio.ErrBufferFull) {
		return nil, errMalformedCommand
	}
	if err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(line[:len(line)-1], []byte("\r")), nil
}

func isInlineSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f'
}

// splitInlineArgs tokenizes a Redis/Valkey inline command line (unquoted,
// double-quoted, and single-quoted tokens) within maxPreAuthArgs.
func splitInlineArgs(line []byte) ([][]byte, error) {
	var args [][]byte
	for i := 0; i < len(line); {
		for i < len(line) && isInlineSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			break
		}
		if len(args) >= maxPreAuthArgs {
			return nil, errMalformedCommand
		}
		var (
			arg []byte
			err error
		)
		switch line[i] {
		case '"':
			arg, i, err = parseDoubleQuotedArg(line, i+1)
		case '\'':
			arg, i, err = parseSingleQuotedArg(line, i+1)
		default:
			arg, i, err = parseUnquotedArg(line, i)
		}
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	return args, nil
}

func parseDoubleQuotedArg(line []byte, i int) ([]byte, int, error) {
	arg := []byte{}
	for i < len(line) {
		if line[i] == '"' {
			i++
			if i < len(line) && !isInlineSpace(line[i]) {
				return nil, 0, errMalformedCommand
			}
			return arg, i, nil
		}
		if line[i] != '\\' {
			arg = append(arg, line[i])
			i++
			continue
		}
		i++
		if i >= len(line) {
			return nil, 0, errMalformedCommand
		}
		if line[i] == 'x' && i+2 < len(line) {
			if v, err := strconv.ParseUint(string(line[i+1:i+3]), 16, 8); err == nil {
				arg = append(arg, byte(v))
				i += 3
				continue
			}
		}
		switch line[i] {
		case 'n':
			arg = append(arg, '\n')
		case 'r':
			arg = append(arg, '\r')
		case 't':
			arg = append(arg, '\t')
		case 'b':
			arg = append(arg, '\b')
		case 'a':
			arg = append(arg, '\a')
		default:
			arg = append(arg, line[i])
		}
		i++
	}
	return nil, 0, errMalformedCommand
}

func parseSingleQuotedArg(line []byte, i int) ([]byte, int, error) {
	arg := []byte{}
	for i < len(line) {
		if line[i] == '\'' {
			i++
			if i < len(line) && !isInlineSpace(line[i]) {
				return nil, 0, errMalformedCommand
			}
			return arg, i, nil
		}
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '\'' {
			arg = append(arg, '\'')
			i += 2
			continue
		}
		arg = append(arg, line[i])
		i++
	}
	return nil, 0, errMalformedCommand
}

func parseUnquotedArg(line []byte, i int) ([]byte, int, error) {
	start := i
	for i < len(line) && !isInlineSpace(line[i]) {
		if line[i] == '"' || line[i] == '\'' {
			return nil, 0, errMalformedCommand
		}
		i++
	}
	return append([]byte(nil), line[start:i]...), i, nil
}
