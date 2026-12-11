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

package gatewaytest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// ServePipe serves r with h in a new goroutine over an in-memory pipe and
// returns the client's end. h may hijack the connection, as the gateway's
// proxies do to serve CONNECT. Nothing touches the network, so a test can run
// a proxy in a synctest bubble, where an hour passes at once. When h returns
// without hijacking, its end closes, which ends the response it wrote.
func ServePipe(h http.Handler, r *http.Request) net.Conn {
	client, server := net.Pipe()
	w := &pipeWriter{conn: server}
	go func() {
		h.ServeHTTP(w, r)
		if !w.hijacked {
			_ = server.Close()
		}
	}()
	return client
}

type pipeWriter struct {
	conn        net.Conn
	header      http.Header
	wroteHeader bool
	hijacked    bool
}

func (w *pipeWriter) Header() http.Header {
	if w.header == nil {
		w.header = http.Header{}
	}
	return w.header
}

func (w *pipeWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	header := w.Header().Clone()
	header.Del("Content-Length")
	header.Set("Connection", "close")
	_, _ = fmt.Fprintf(w.conn, "HTTP/1.1 %d %s\r\n", status, http.StatusText(status))
	_ = header.Write(w.conn)
	_, _ = io.WriteString(w.conn, "\r\n")
}

func (w *pipeWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.conn.Write(p)
}

func (w *pipeWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return w.conn, bufio.NewReadWriter(bufio.NewReader(w.conn), bufio.NewWriter(w.conn)), nil
}

// SlowDownload answers one HTTP/1.1 request read from conn with a chunked
// body of chunks lines, "chunk-<i>\n", gap apart, as a long download does,
// and closes conn once the client has hung up. The client sends nothing while
// it runs.
func SlowDownload(conn net.Conn, chunks int, gap time.Duration) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	if _, err := http.ReadRequest(reader); err != nil {
		return
	}
	// On an in-memory pipe, two ends that both close at once each wait for
	// the other to read its TLS close_notify.
	defer func() { _, _ = io.Copy(io.Discard, reader) }()
	if _, err := io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n"); err != nil {
		return
	}
	for i := range chunks {
		if i > 0 {
			time.Sleep(gap)
		}
		line := fmt.Sprintf("chunk-%d\n", i)
		if _, err := fmt.Fprintf(conn, "%x\r\n%s\r\n", len(line), line); err != nil {
			return
		}
	}
	_, _ = io.WriteString(conn, "0\r\n\r\n")
}
