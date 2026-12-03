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

package webshell

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w1/m692: a service's Shell reconnects by itself, and every try is a new
// session the gateway authorizes again, never a reused ticket. Once access is
// revoked, the live session ends with `revoked`, which the dashboard does not
// try again. Its ticket is refused before the upgrade if presented again, and
// a new ticket (one minted just before the revocation reached bex-api) is
// refused at connect, with no exec and no session row.
func TestWebSocketReconnectAfterRevocationIsRefused(t *testing.T) {
	st := &gatewaytest.FakeStore{}
	resolver := &gatewaytest.FakeResolver{}
	exec := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 2), Stopped: make(chan error, 2)}
	gw := newWSGateway(t, st, resolver, exec)
	gw.RevalidateInterval = 10 * time.Millisecond
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	claims := shellticket.Claims{Subject: "user-1", ServiceID: "srv-abcdeabcdeabcdeabcde"}
	first, next := mintWS(t, claims), mintWS(t, claims)
	conn, _, err := dialWS(t, srv, first)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	select {
	case <-exec.Started:
	case <-time.After(2 * time.Second):
		t.Fatal("shell exec never started")
	}

	resolver.SetFlip(core.ErrForbidden)
	wantEnd(t, readErrorFrame(t, conn), endRevoked)
	_ = conn.Close()
	waitEndedSessions(t, st, 1)

	if _, resp, err := dialWS(t, srv, first); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the spent ticket again: err=%v resp=%v, want 401 before the upgrade", err, resp)
	}

	again, _, err := dialWS(t, srv, next)
	if err != nil {
		t.Fatalf("dial with a new ticket: %v", err)
	}
	defer again.Close()
	if got := readErrorFrame(t, again); got.Reason != "" || got.Message == "" {
		t.Fatalf("refusal at connect = %+v, want a bare refusal, as for any caller not permitted", got)
	}
	select {
	case <-exec.Started:
		t.Fatal("a shell started after the revocation")
	default:
	}
	if started := st.StartedSessions(); len(started) != 1 {
		t.Fatalf("session rows = %v, want only the first session's", started)
	}
}
