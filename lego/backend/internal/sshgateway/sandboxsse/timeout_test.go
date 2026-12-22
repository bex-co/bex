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

package sandboxsse

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// The session cap ends an exec whose client is still there the same way it
// ends a detached one (timed_out, TestTheSessionCapEndsADetachedExec): the
// client is told its command reached its time limit, not that the exec
// failed to start, and the stream counts as timed_out, not failed.
func TestSessionCapNamesItselfToAClientStillThere(t *testing.T) {
	secret := []byte("exec-secret")
	registry := prometheus.NewRegistry()
	exec := &holdExecutor{release: make(chan struct{})}
	defer close(exec.release)
	gw := &Server{
		Secret: secret, Executor: exec, Metrics: sshgateway.NewMetrics(registry),
		SessionTimeout: 300 * time.Millisecond,
	}
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	resp := openExec(t, srv.URL, secret, "subject-1")
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, `"code":"exec_timed_out"`) ||
		!strings.Contains(text, `"status":504`) ||
		!strings.Contains(text, "time limit") {
		t.Fatalf("session-cap error event = %s, want an exec_timed_out 504 naming the time limit", text)
	}
	if strings.Contains(text, "failed to start") {
		t.Fatalf("session-cap error event = %s, want no start-failure wording", text)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "timed_out"}); got != 1 {
		t.Fatalf("sessions_total{timed_out} = %v, want 1", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_sessions_total", map[string]string{"result": "failed"}); got != 0 {
		t.Fatalf("sessions_total{failed} = %v, want 0", got)
	}
	if got := detachedEnded(t, registry, "timed_out"); got != 0 {
		t.Fatalf("detached_sandbox_streams_total{timed_out} = %v, want 0: the client never left", got)
	}
}
