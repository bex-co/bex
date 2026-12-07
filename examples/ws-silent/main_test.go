package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// dialStatus dials and returns the handshake's HTTP status, or 101 on success.
func dialStatus(t *testing.T, srv *httptest.Server, query string) (*websocket.Conn, int) {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ws"+query, nil)
	if err != nil {
		if !errors.Is(err, websocket.ErrBadHandshake) || resp == nil {
			t.Fatalf("dial %q: %v", query, err)
		}
		return nil, resp.StatusCode
	}
	return conn, http.StatusSwitchingProtocols
}

// dial opens a WebSocket to the test server with the given query.
func dial(t *testing.T, srv *httptest.Server, query string) *websocket.Conn {
	t.Helper()
	conn, status := dialStatus(t, srv, query)
	if status != http.StatusSwitchingProtocols {
		t.Fatalf("dial %q: status %d, want 101", query, status)
	}
	return conn
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition never held")
}

// Silent mode: the client's frames arrive and are counted, and the server
// writes nothing back — not even a control frame, since the client sends no
// ping.
func TestSilentModeReceivesAndNeverWrites(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()
	conn := dial(t, srv, "")
	defer conn.Close()
	for range 3 {
		if err := conn.WriteMessage(websocket.TextMessage, []byte("hi")); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, func() bool { return st.ClientMessages.Load() == 3 })

	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, msg, err := conn.ReadMessage(); err == nil {
		t.Fatalf("silent server sent %q", msg)
	}
	if st.ServerMessages.Load() != 0 || st.ServerPongs.Load() != 0 {
		t.Fatalf("silent server wrote frames: %+v", st.snapshot(time.Now()))
	}
}

// The server-sending control writes on its own schedule with no client input.
func TestSendModeIsTheServerSendingControl(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()
	conn := dial(t, srv, "?mode=send&every=20ms")
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, msg, err := conn.ReadMessage(); err != nil || string(msg) != "server tick" {
		t.Fatalf("send mode: %q, %v", msg, err)
	}
	if st.ClientMessages.Load() != 0 {
		t.Fatalf("the control counted client traffic it never received")
	}
}

// A client ping is answered with a pong — server→client control traffic — and
// both are counted, so it can never hide inside a "silent" result.
func TestControlFramesAreCountedApart(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()
	conn := dial(t, srv, "")
	defer conn.Close()
	if err := conn.WriteControl(websocket.PingMessage, []byte("p"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	go func() { _, _, _ = conn.ReadMessage() }() // processes the pong
	eventually(t, func() bool { return st.ServerPongs.Load() == 1 })
	if st.ClientPings.Load() != 1 || st.ClientMessages.Load() != 0 || st.ServerMessages.Load() != 0 {
		t.Fatalf("control frames leaked into application counters: %+v", st.snapshot(time.Now()))
	}
}

// An interval below the floor is refused before the upgrade, so one request
// cannot turn the control into a busy write loop; the floor itself is served.
func TestSendModeRefusesAnIntervalBelowTheFloor(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()
	for _, every := range []string{"1ns", "9ms"} {
		if _, status := dialStatus(t, srv, "?mode=send&every="+every); status != http.StatusBadRequest {
			t.Fatalf("every=%s: status %d, want 400", every, status)
		}
	}
	if st.Connections.Load() != 0 {
		t.Fatalf("a refused interval was upgraded: %+v", st.snapshot(time.Now()))
	}
	conn, status := dialStatus(t, srv, "?mode=send&every=10ms")
	if status != http.StatusSwitchingProtocols {
		t.Fatalf("every=10ms: status %d, want 101", status)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, msg, err := conn.ReadMessage(); err != nil || string(msg) != "server tick" {
		t.Fatalf("every=10ms: %q, %v", msg, err)
	}
}

// A client message up to the limit is counted; one byte more closes the
// connection with 1009 and is never counted.
func TestClientFramesAreBoundedAt64KiB(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()

	conn := dial(t, srv, "")
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, bytes.Repeat([]byte("a"), maxFrameBytes)); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return st.ClientMessages.Load() == 1 })

	if err := conn.WriteMessage(websocket.BinaryMessage, bytes.Repeat([]byte("a"), maxFrameBytes+1)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := conn.ReadMessage()
	if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Fatalf("oversized frame: %v, want close 1009", err)
	}
	if st.ClientMessages.Load() != 1 {
		t.Fatalf("an oversized frame was counted: %+v", st.snapshot(time.Now()))
	}
}

// At most maxConns WebSockets are served at once; the next is refused with 503
// before the upgrade, and a freed slot serves a new one.
func TestConnectionsAreCapped(t *testing.T) {
	st := &stats{}
	srv := httptest.NewServer(newServer(st, time.Now()))
	defer srv.Close()
	conns := make([]*websocket.Conn, 0, maxConns)
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	for range maxConns {
		conns = append(conns, dial(t, srv, ""))
	}
	if _, status := dialStatus(t, srv, ""); status != http.StatusServiceUnavailable {
		t.Fatalf("connection %d: status %d, want 503", maxConns+1, status)
	}
	conns[0].Close()
	conns = conns[1:]
	eventually(t, func() bool {
		c, status := dialStatus(t, srv, "")
		if status == http.StatusSwitchingProtocols {
			conns = append(conns, c)
			return true
		}
		return false
	})
}
