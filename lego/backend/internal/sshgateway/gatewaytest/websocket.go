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
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// WebSocketAccept is the Sec-WebSocket-Accept a WebSocketEcho answers with.
const WebSocketAccept = "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="

// WebSocketEcho is an upstream for the gateway's outbound proxies: it answers
// a WebSocket handshake with 101 and then echoes every byte, and answers
// /refuse with 400. It records each handshake it accepted.
type WebSocketEcho struct {
	mu   sync.Mutex
	seen []*http.Request
}

func (u *WebSocketEcho) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/refuse" {
		http.Error(w, "upgrade refused", http.StatusBadRequest)
		return
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || !strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		http.Error(w, "not a websocket handshake", http.StatusNotFound)
		return
	}
	u.mu.Lock()
	u.seen = append(u.seen, r.Clone(context.Background()))
	u.mu.Unlock()
	conn, brw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	// Bounded, so a proxy that never relays the stream fails its test rather
	// than holding the test server's shutdown open.
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+WebSocketAccept+"\r\n\r\n")
	_, _ = io.Copy(conn, brw)
}

// Handshakes returns the handshakes accepted so far, in order.
func (u *WebSocketEcho) Handshakes() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.seen...)
}
