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

package logs

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestALiveTailEndsWhenBexAPIGoesAway is w8-routine/446's log-tail half: when
// a terminating bex-api closes its listener (GoingAway), a WebSocket tail gets
// close code 1001, which the pinned Render CLI answers by reconnecting, to a
// new replica by then, and an SSE tail's response ends, which EventSource
// answers the same way. The pod may then stay up for an hour holding sandbox
// command streams; without this the tails would stay on it.
func TestALiveTailEndsWhenBexAPIGoesAway(t *testing.T) {
	goingAway := make(chan struct{})
	svc := &Service{GoingAway: goingAway}
	follow := func(ctx context.Context, emit func(LogEntry) error, _ func() error) error {
		if err := emit(LogEntry{Timestamp: "2026-12-11T07:49:00Z", Message: "first"}); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if websocket.IsWebSocketUpgrade(r) {
			svc.subscribeWebSocket(w, r, follow)
			return
		}
		svc.subscribeStream(w, r, follow)
	}))
	t.Cleanup(srv.Close)

	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial the WebSocket tail: %v", err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, msg, err := ws.ReadMessage(); err != nil || !strings.Contains(string(msg), "first") {
		t.Fatalf("WebSocket tail's first line = %q, %v", msg, err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Accept", "text/event-stream")
	client := &http.Client{Timeout: 5 * time.Second}
	sse, err := client.Do(req)
	if err != nil {
		t.Fatalf("open the SSE tail: %v", err)
	}
	t.Cleanup(func() { _ = sse.Body.Close() })
	lines := bufio.NewReader(sse.Body)
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("SSE tail ended before its first line: %v", err)
		}
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "first") {
			break
		}
	}

	close(goingAway)

	_, _, err = ws.ReadMessage()
	var closeErr *websocket.CloseError
	if !errors.As(err, &closeErr) || closeErr.Code != websocket.CloseGoingAway {
		t.Fatalf("WebSocket tail after GoingAway: %v, want close %d", err, websocket.CloseGoingAway)
	}
	if closeErr.Text != closeGoingAwayReason {
		t.Errorf("close reason = %q, want %q", closeErr.Text, closeGoingAwayReason)
	}
	rest, err := io.ReadAll(lines)
	if err != nil {
		t.Fatalf("SSE tail after GoingAway: %v, want its response to end cleanly", err)
	}
	if strings.Contains(string(rest), "event: error") {
		t.Fatalf("SSE tail after GoingAway sent %q; a reconnect needs no error", rest)
	}
}
