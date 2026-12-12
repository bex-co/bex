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
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w6/m1001: a cron job's Shell opens a temporary instance. Its ticket names
// the instance bex-api started; the gateway waits for it, attaches, and
// deletes it when the terminal closes, whether or not it ever ran.

const (
	cronService = "srv-abcdeabcdeabcdeabcde"
	cronShell   = "shl-abcdeabcdeabcdeabcde"
)

// instanceResolver answers "still starting" until it is told the pod runs.
type instanceResolver struct {
	mu        sync.Mutex
	pod       string
	usernames []string
	target    apps.SSHInstanceTarget
}

func (r *instanceResolver) run(pod string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pod = pod
}

func (r *instanceResolver) ResolveSSHSession(_ context.Context, username string) (apps.SSHInstanceTarget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usernames = append(r.usernames, username)
	target := r.target
	target.ID, target.Ephemeral = username, true
	if r.pod == "" {
		return apps.SSHInstanceTarget{}, &apps.ShellStarting{Target: target}
	}
	target.PodName = r.pod
	return target, nil
}

type endedShells struct {
	mu    sync.Mutex
	ended []apps.SSHInstanceTarget
	done  chan struct{}
}

func (e *endedShells) EndEphemeralShell(_ context.Context, target apps.SSHInstanceTarget) error {
	e.mu.Lock()
	e.ended = append(e.ended, target)
	e.mu.Unlock()
	select {
	case e.done <- struct{}{}:
	default:
	}
	return nil
}

func (e *endedShells) wait(t *testing.T) apps.SSHInstanceTarget {
	t.Helper()
	select {
	case <-e.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the temporary instance was never deleted")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.ended) != 1 {
		t.Fatalf("deleted %d instances, want 1", len(e.ended))
	}
	return e.ended[0]
}

func cronGateway(t *testing.T, resolver *instanceResolver, ends *endedShells, exec *gatewaytest.FakeExecutor) *httptest.Server {
	t.Helper()
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, resolver, exec)
	gw.RevalidateInterval = -1
	gw.wakePollInterval = 5 * time.Millisecond
	gw.Shells = ends
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func TestCronJobShellWaitsForTheInstanceAttachesAndDeletesItOnClose(t *testing.T) {
	resolver := &instanceResolver{target: apps.SSHInstanceTarget{ServiceID: cronService, Namespace: "tenant"}}
	ends := &endedShells{done: make(chan struct{}, 1)}
	exec := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
	srv := cronGateway(t, resolver, ends, exec)

	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	wantControl(t, conn, "starting")
	select {
	case <-exec.Started:
		t.Fatal("a shell ran before the instance did")
	case <-time.After(50 * time.Millisecond):
	}
	resolver.run(cronShell + "-pod")
	wantControl(t, conn, "ready")
	select {
	case <-exec.Started:
	case <-time.After(3 * time.Second):
		t.Fatal("the shell never attached")
	}
	if exec.Target.PodName != cronShell+"-pod" {
		t.Fatalf("attached to %+v, want the temporary instance's pod", exec.Target)
	}
	if resolver.usernames[0] != cronShell+"."+cronService {
		t.Fatalf("resolved %q, want <shellId>.<serviceId>", resolver.usernames[0])
	}

	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	_ = conn.Close()
	if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "tenant" {
		t.Fatalf("deleted %+v, want the temporary instance", got)
	}
}

func TestCronJobShellLeavingWhileTheInstanceStartsStillDeletesIt(t *testing.T) {
	resolver := &instanceResolver{target: apps.SSHInstanceTarget{ServiceID: cronService, Namespace: "tenant"}}
	ends := &endedShells{done: make(chan struct{}, 1)}
	srv := cronGateway(t, resolver, ends, &gatewaytest.FakeExecutor{})

	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	wantControl(t, conn, "starting")
	_ = conn.Close() // the tab closed before the instance ran
	if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "tenant" {
		t.Fatalf("deleted %+v, want the instance that never ran", got)
	}
}

func TestCronJobShellRefusedByTheResolverDeletesNothingItCannotName(t *testing.T) {
	resolver := &gatewaytest.FakeResolver{Err: core.ErrForbidden}
	ends := &endedShells{done: make(chan struct{}, 1)}
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, resolver, &gatewaytest.FakeExecutor{})
	gw.Shells = ends
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	readErrorFrame(t, conn)
	if resolver.Username != cronShell+"."+cronService {
		t.Fatalf("resolved %q", resolver.Username)
	}
	ends.mu.Lock()
	defer ends.mu.Unlock()
	if len(ends.ended) != 0 {
		t.Fatalf("deleted %+v for a refused resolution", ends.ended)
	}
}
