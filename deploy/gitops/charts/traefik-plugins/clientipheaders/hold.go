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

package bex_client_ip_headers

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The hold. Render's edge, Cloudflare, hands an app a request only once its
// whole body has arrived (w8-routine/525, w37/m1148,
// docs/render-artifacts/slow-uploads.md): the app saw nothing of a 5000 MiB
// upload still on its way, nor of a 1 KiB every 5 s trickle that took
// 6,235 s, nor of an upload its client gave up on, and then read the whole
// body at once, framed by a Content-Length even when the client sent it
// chunked, with no Expect: the edge answers 100 Continue itself. One byte
// past 5000 MiB gets Cloudflare's 413 page once that much has come
// (captured 2026-12-26).
//
// The httpsRedirect instance that leads every tenant host's route holds an
// HTTPS request's body so (holdBody): up to maxHeldBody of it in memory, as
// it arrives, and the rest in a file on the edge pod's scratch volume. The
// room is bounded per edge pod, in memory and on disk, and a workspace
// takes at most a quarter of each, so one workspace's uploads cannot fill an
// edge pod for the others. A body that would pass its workspace's share or
// the pod's room goes on to the app with what is held and the rest as it
// arrives, framed as it was sent, as every body did before the hold. A
// client that goes silent is cut by the entrypoint's readGapTimeout (bex's
// net/http) and one that goes away fails the read; either way the request
// reaches no app and gets no answer.
const (
	// maxHeldBody is the most of one body held in memory.
	maxHeldBody = 8 << 20
	// maxHeldBodies is the most of all bodies an edge pod holds in memory at
	// once.
	maxHeldBodies = 256 << 20
	// holdStep is the most of a body the edge makes room for in memory at a
	// time, so a body takes memory only as it arrives.
	holdStep = 64 << 10
	// holdDiskStep is the same on disk.
	holdDiskStep = 1 << 20
	// holdMaxBody is the largest body Render's edge passes on: 5000 MiB
	// passed and one byte more got the 413 (captured 2026-12-26).
	holdMaxBody = 5000 << 20
	// holdDir is the edge pods' scratch volume, whose sizeLimit is above
	// holdPodDisk so the hold never fills it (base/values/traefik.values.yaml).
	holdDir = "/var/lib/bex-hold"
	// holdPodDisk is the most of all bodies an edge pod holds on disk at
	// once.
	holdPodDisk = 2 << 30
	// holdShare: a workspace holds at most 1/holdShare of each room.
	holdShare = 4
	// holdMetricsAddr serves the hold's gauges to Prometheus.
	holdMetricsAddr = ":9102"
)

// holdLimits are the hold's bounds: the constants above, which the
// BEX_EDGE_HOLD_* variables replace only for the edge's image test
// (scripts/test_edge_upload.py), since it cannot send 5000 MiB. Production
// sets none. They are read as the plugin loads, never by New, so a New
// cannot replace bounds or rooms already in use (or a test's).
type holdLimits struct {
	dir            string
	maxBody, share int64
}

var holdLimit = holdLimits{
	dir:     holdEnvDir(),
	maxBody: holdEnv("BEX_EDGE_HOLD_MAX_BODY", holdMaxBody),
	share:   holdEnv("BEX_EDGE_HOLD_SHARE", holdShare),
}

// holdPool is one room: what an edge pod holds now, in all and per
// workspace.
type holdPool struct {
	mu          sync.Mutex
	limit       int64
	used        int64
	byWorkspace map[string]int64
}

// take reserves n bytes for workspace, and reports whether both the pod's
// room and the workspace's share of it had them.
func (p *holdPool) take(workspace string, n, share int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used+n > p.limit || p.byWorkspace[workspace]+n > p.limit/share {
		return false
	}
	p.used += n
	p.byWorkspace[workspace] += n
	return true
}

// give returns n bytes workspace reserved.
func (p *holdPool) give(workspace string, n int64) {
	if n <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used -= n
	if left := p.byWorkspace[workspace] - n; left > 0 {
		p.byWorkspace[workspace] = left
	} else {
		delete(p.byWorkspace, workspace)
	}
}

func (p *holdPool) held() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.used
}

// The edge pod's rooms and counters: every instance of the plugin shares
// them.
var (
	holdMemory    = &holdPool{limit: maxHeldBodies, byWorkspace: map[string]int64{}}
	holdDisk      = &holdPool{limit: holdEnv("BEX_EDGE_HOLD_POD_DISK", holdPodDisk), byWorkspace: map[string]int64{}}
	holdOverflows atomic.Int64 // bodies passed on before they were whole
	holdRefusals  atomic.Int64 // bodies past maxBody
	holdOnce      sync.Once
)

// startHold serves the gauges, once.
func startHold() {
	holdOnce.Do(func() {
		if listener, err := net.Listen("tcp", holdMetricsAddr); err == nil {
			go serveHoldMetrics(listener)
		}
	})
}

func holdEnvDir() string {
	if v := os.Getenv("BEX_EDGE_HOLD_DIR"); v != "" {
		return v
	}
	return holdDir
}

func holdEnv(name string, fallback int64) int64 {
	if n, err := strconv.ParseInt(os.Getenv(name), 10, 64); err == nil && n > 0 {
		return n
	}
	return fallback
}

// heldBody is the room one request holds, given back once it is answered.
type heldBody struct {
	workspace    string
	memory, disk int64
	file         *os.File
}

func (b *heldBody) release() {
	if b.file != nil {
		_ = b.file.Close()
	}
	holdMemory.give(b.workspace, b.memory)
	holdDisk.give(b.workspace, b.disk)
}

// discardBody reads body to its end and discards it, holding none of it,
// before an answer of the edge's own that Render's edge gives only once the
// body has arrived: port 80's redirect and the 405 to a method Cloudflare
// does not pass came 0.31 s and 0.28 s after the last byte of 16 MiB sent
// over 4 s, and the redirect 0.99 s after the last byte of 128 MiB over
// 11 s (captured 2026-12-27, w8-routine/545). It stops a byte past
// holdLimit.maxBody, the largest body the hold passes on, and Go's server
// then ends the connection after the answer.
func discardBody(body io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, holdLimit.maxBody+1))
}

// holdBody reads r's body before r passes on, in workspace's share of the
// edge pod's room. A client that waits for "100 Continue" has it at once,
// from bex's Traefik build as soon as the request has been read
// (w8-routine/534), or from Go's server on this first read, and none over
// HTTP/2 (noHTTP2Continue), and the app gets no Expect, whatever its value.
// X-Request-Start names the moment r passes on, as Render's proxy stamps it
// once the edge has held the body (3.2 s after the header, for a body sent
// 3 s after it, w8-routine/525). It reports false when it answered r
// itself, for a body past holdLimit.maxBody or one that did not arrive;
// otherwise it returns what gives the room back once r is answered.
func holdBody(w http.ResponseWriter, r *http.Request, workspace string) (release func(), ok bool) {
	delete(r.Header, "Expect")
	if r.Body == nil || r.ContentLength == 0 {
		return func() {}, true
	}
	noHTTP2Continue(r)
	l := holdLimit
	// Cloudflare reads up to its limit before it refuses, whatever length
	// the client declared; such a body is never kept.
	if r.ContentLength > l.maxBody {
		if _, err := io.CopyN(io.Discard, r.Body, l.maxBody+1); err != nil {
			unarrived(w, r)
			return nil, false
		}
		tooLarge(w, r)
		return nil, false
	}
	b := &heldBody{workspace: workspace}
	var parts []io.Reader
	var held int64
	ended := false
	for !ended && held < maxHeldBody {
		size := int64(holdStep)
		if r.ContentLength >= 0 && r.ContentLength-held < size {
			size = r.ContentLength - held + 1 // the rest, and a byte to read its end
		}
		if size > maxHeldBody-held {
			size = maxHeldBody - held
		}
		if !holdMemory.take(workspace, size, l.share) {
			break
		}
		buf := make([]byte, size)
		n, err := fill(r.Body, buf)
		holdMemory.give(workspace, size-int64(n))
		b.memory += int64(n)
		parts = append(parts, bytes.NewReader(buf[:n]))
		held += int64(n)
		ended = err == io.EOF
		if err != nil && !ended {
			b.release()
			unarrived(w, r)
			return nil, false
		}
	}
	if !ended {
		var answered bool
		parts, held, ended, answered = holdOnDisk(w, r, b, parts, held)
		if answered {
			b.release()
			return nil, false
		}
	}
	if ended {
		r.ContentLength = held
		r.TransferEncoding = nil
		r.Body = io.NopCloser(io.MultiReader(parts...))
	} else {
		holdOverflows.Add(1)
		r.Body = io.NopCloser(io.MultiReader(append(parts, r.Body)...))
	}
	r.Header.Set("X-Request-Start", strconv.FormatInt(time.Now().UnixMicro(), 10))
	return b.release, true
}

// holdOnDisk holds the rest of r's body in a file on the scratch volume,
// after the held parts. It returns the parts to pass on and their length,
// whether the body ended in them, and whether it answered r itself instead.
// When the room or the volume runs out first, the parts are what is held,
// and the rest of the body follows them as it arrives.
func holdOnDisk(w http.ResponseWriter, r *http.Request, b *heldBody, parts []io.Reader, held int64) ([]io.Reader, int64, bool, bool) {
	l := holdLimit
	file, err := os.CreateTemp(l.dir, "body-")
	if err != nil {
		return parts, held, false, false
	}
	// Unlinked at once: its space comes back when it closes, even if
	// Traefik stops first.
	_ = os.Remove(file.Name())
	b.file = file
	var onDisk int64
	ended := false
	for !ended {
		size := int64(holdDiskStep)
		if r.ContentLength >= 0 && r.ContentLength-held < size {
			size = r.ContentLength - held + 1
		}
		if !holdDisk.take(b.workspace, size, l.share) {
			break
		}
		n, err := io.CopyN(file, r.Body, size)
		holdDisk.give(b.workspace, size-n)
		b.disk += n
		held += n
		onDisk += n
		if held > l.maxBody {
			tooLarge(w, r)
			return nil, 0, false, true
		}
		ended = err == io.EOF
		if err != nil && !ended {
			if _, failed := err.(*os.PathError); failed {
				// The volume failed, and what was read for it is lost.
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(http.StatusBadGateway)
			} else {
				unarrived(w, r)
			}
			return nil, 0, false, true
		}
	}
	if onDisk > 0 {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusBadGateway)
			return nil, 0, false, true
		}
		parts = append(parts, io.LimitReader(file, onDisk))
	}
	return parts, held, ended, false
}

// fill reads body into buf until buf is full or a read fails, and returns
// the bytes read and the read's error, io.EOF at the body's end. io.ReadFull
// would report a body that ended early and one cut short alike, as
// io.ErrUnexpectedEOF.
func fill(body io.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := body.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// unarrived ends a request whose body did not arrive: its client went
// silent past the entrypoint's readGapTimeout, which already closed its
// connection or reset its stream, or went away. It reaches no app, the
// status is Traefik's for a client that went away, and no request log
// lists it, as Render's lists none.
func unarrived(w http.ResponseWriter, r *http.Request) {
	r.Header.Set(edgeRefusalHeader, "1")
	h := w.Header()
	h.Del("Rndr-Id")
	h.Set("Content-Length", "0")
	w.WriteHeader(499)
}

// tooLargeBody is Cloudflare's 413 page, 167 bytes, each line ending in
// CRLF, byte for byte as Render's edge sent it (captured 2026-12-26).
const tooLargeBody = "<html>\r\n<head><title>413 Payload Too Large</title></head>\r\n<body>\r\n" +
	"<center><h1>413 Payload Too Large</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"

// tooLarge answers a body past holdLimit.maxBody as Render's edge did: the
// 413 page, never cached, with the request's ray, no Rndr-Id and no
// cf-cache-status, and the connection closed. No request log lists it.
func tooLarge(w http.ResponseWriter, r *http.Request) {
	holdRefusals.Add(1)
	r.Header.Set(edgeRefusalHeader, "1")
	h := w.Header()
	h.Del("Rndr-Id")
	h.Del("Cf-Cache-Status")
	h.Set("Cf-Ray", r.Header.Get("Cf-Ray"))
	if r.ProtoMajor == 1 {
		h.Set("Connection", "close")
	}
	refuse(w, http.StatusRequestEntityTooLarge, "text/html; charset=UTF-8", tooLargeBody)
}

func serveHoldMetrics(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go serveHoldMetricsConnection(conn)
	}
}

func serveHoldMetricsConnection(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(io.LimitReader(conn, 8*1024))
	requestLine, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	for {
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			return
		}
		if line == "\r\n" {
			break
		}
	}
	if !strings.HasPrefix(requestLine, "GET /metrics ") {
		body := "not found\n"
		_, _ = conn.Write([]byte("HTTP/1.1 404 Not Found\r\nContent-Type: text/plain\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body))
		return
	}
	body := holdMetricsBody()
	_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: text/plain; version=0.0.4\r\nContent-Length: " + strconv.Itoa(len(body)) + "\r\nConnection: close\r\n\r\n" + body))
}

func holdMetricsBody() string {
	var b strings.Builder
	b.WriteString("# HELP bex_edge_hold_bytes Request body bytes the edge pod holds now, before their apps get them.\n")
	b.WriteString("# TYPE bex_edge_hold_bytes gauge\n")
	b.WriteString("bex_edge_hold_bytes{store=\"memory\"} " + strconv.FormatInt(holdMemory.held(), 10) + "\n")
	b.WriteString("bex_edge_hold_bytes{store=\"disk\"} " + strconv.FormatInt(holdDisk.held(), 10) + "\n")
	b.WriteString("# HELP bex_edge_hold_limit_bytes The edge pod's room for held request bodies.\n")
	b.WriteString("# TYPE bex_edge_hold_limit_bytes gauge\n")
	b.WriteString("bex_edge_hold_limit_bytes{store=\"memory\"} " + strconv.FormatInt(holdMemory.limit, 10) + "\n")
	b.WriteString("bex_edge_hold_limit_bytes{store=\"disk\"} " + strconv.FormatInt(holdDisk.limit, 10) + "\n")
	b.WriteString("# HELP bex_edge_hold_overflows_total Request bodies passed on to their app before they were whole, because the room ran out.\n")
	b.WriteString("# TYPE bex_edge_hold_overflows_total counter\n")
	b.WriteString("bex_edge_hold_overflows_total " + strconv.FormatInt(holdOverflows.Load(), 10) + "\n")
	b.WriteString("# HELP bex_edge_hold_refusals_total Request bodies answered 413 for passing the largest body the edge passes on.\n")
	b.WriteString("# TYPE bex_edge_hold_refusals_total counter\n")
	b.WriteString("bex_edge_hold_refusals_total " + strconv.FormatInt(holdRefusals.Load(), 10) + "\n")
	return b.String()
}
