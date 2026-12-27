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
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// sandbox_test.go: the sandbox drawer's Shell (w8-routine/m991). Its ticket
// names the sandbox in its workspace; the gateway opens it through the
// resolver `ssh <sandbox-id>@ssh.bex.co` uses, presenting the ticket as its
// proof, and holds the sandbox while the shell is open.

type sandboxShellGateway struct {
	srv      *httptest.Server
	asker    *gatewaytest.Sandboxes
	exec     *gatewaytest.FakeExecutor
	apps     *gatewaytest.FakeResolver
	resolver *sshgateway.SandboxResolver
}

func newSandboxShellGateway(t *testing.T, configure func(*Server)) *sandboxShellGateway {
	t.Helper()
	g := &sandboxShellGateway{asker: &gatewaytest.Sandboxes{}, exec: &gatewaytest.FakeExecutor{}, apps: &gatewaytest.FakeResolver{}}
	g.resolver = &sshgateway.SandboxResolver{Asker: g.asker}
	server := newWSGateway(t, &gatewaytest.FakeStore{}, g.apps, g.exec)
	server.Sandboxes = g.resolver
	if configure != nil {
		configure(server)
	}
	g.srv = httptest.NewServer(server.Handler())
	t.Cleanup(g.srv.Close)
	return g
}

func drain(conn *websocket.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

// The shell opens on the sandbox's pod with a terminal, where `sandboxes
// exec` commands start, as the ticket's subject with the ticket as the
// proof (which binds the sandbox's workspace) and the browser's address; it
// is held, and the hold ends with it. A service resolver is never asked.
func TestSandboxTicketOpensTheSandboxsShell(t *testing.T) {
	g := newSandboxShellGateway(t, nil)
	sbx := ids.New(ids.Sandbox)
	g.asker.Running(sbx, "tea-a", "os-1")
	token := mintWS(t, shellticket.Claims{Subject: "user-1", SandboxID: sbx, WorkspaceID: "tea-a"})
	conn, _, err := dialWS(t, g.srv, token)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","cols":80,"rows":24}`)); err != nil {
		t.Fatal(err)
	}
	drain(conn)
	target := apps.SSHInstanceTarget{ID: sbx, ServiceID: sbx, OwnerID: "tea-a", Namespace: "tea-a-sandbox", PodName: "os-1-0", Container: "sandbox", HostedSandbox: true}
	if g.exec.Target != target || !g.exec.TTY || !slices.Equal(g.exec.Command, sshgateway.HostedSandboxCommand(target, "login")) {
		t.Fatalf("executor got %+v tty=%v %q", g.exec.Target, g.exec.TTY, g.exec.Command)
	}
	asked := g.asker.Asked()
	if len(asked) == 0 || !asked[0].Wake || asked[0].Ticket != token || asked[0].Subject != "user-1" || asked[0].Fingerprint != "" || asked[0].SourceIP == "" {
		t.Fatalf("questions = %+v", asked)
	}
	if g.apps.Username != "" {
		t.Fatalf("a sandbox ticket reached the service resolver as %q", g.apps.Username)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(g.asker.Holds()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the shell ended with no closing touch of its sandbox")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if hold := g.asker.Holds()[0]; hold.SubstrateID != "os-1" || hold.Ticket != token {
		t.Fatalf("hold = %+v", hold)
	}
}

// A service ticket never reaches the sandbox resolver, and a sandbox ticket
// never reaches anything else; one that names another workspace's sandbox is
// refused as bex-api refuses it, and a gateway without the resolver refuses
// every sandbox ticket.
func TestSandboxAndServiceTicketsReachOnlyTheirOwnResolver(t *testing.T) {
	g := newSandboxShellGateway(t, nil)
	service := mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: ids.New(ids.Sandbox)})
	conn, _, err := dialWS(t, g.srv, service)
	if err != nil {
		t.Fatal(err)
	}
	drain(conn)
	conn.Close()
	if len(g.asker.Asked()) != 0 {
		t.Fatalf("a service ticket naming an sbx- id reached the sandbox resolver: %+v", g.asker.Asked())
	}

	// A second gateway, on whose executor no shell has run.
	g = newSandboxShellGateway(t, nil)
	foreign := ids.New(ids.Sandbox)
	conn, _, err = dialWS(t, g.srv, mintWS(t, shellticket.Claims{Subject: "user-1", SandboxID: foreign, WorkspaceID: "tea-b"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := readErrorFrame(t, conn); got.Message != "sandbox "+foreign+" not found" {
		t.Fatalf("another workspace's sandbox = %+v", got)
	}
	conn.Close()
	if g.exec.Command != nil {
		t.Fatalf("a refused sandbox ticket ran %q", g.exec.Command)
	}

	bare := newSandboxShellGateway(t, func(s *Server) { s.Sandboxes = nil })
	conn, _, err = dialWS(t, bare.srv, mintWS(t, shellticket.Claims{Subject: "user-1", SandboxID: foreign, WorkspaceID: "tea-a"}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got := readErrorFrame(t, conn); !strings.Contains(got.Message, "can't be opened") {
		t.Fatalf("no sandbox resolver = %+v", got)
	}
	if bare.apps.Username != "" {
		t.Fatalf("a sandbox ticket reached the service resolver as %q", bare.apps.Username)
	}
}

// A revalidation that reads the sandbox no longer running ends the shell as
// a stopped sandbox, without asking to resume it.
func TestSandboxShellEndsWhenTheSandboxStops(t *testing.T) {
	g := newSandboxShellGateway(t, func(s *Server) { s.RevalidateInterval = 5 * time.Millisecond })
	g.exec.Block = true
	g.exec.Started = make(chan struct{}, 1)
	sbx := ids.New(ids.Sandbox)
	g.asker.Running(sbx, "tea-a", "os-1")
	conn, _, err := dialWS(t, g.srv, mintWS(t, shellticket.Claims{Subject: "user-1", SandboxID: sbx, WorkspaceID: "tea-a"}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-g.exec.Started:
	case <-time.After(3 * time.Second):
		t.Fatal("the shell never started")
	}
	before := len(g.asker.Asked())
	g.asker.Set(sbx, agentsession.SandboxSSHResponse{SandboxID: sbx, Refusal: agentsession.SandboxSSHRefused, Code: "sandbox_not_running", Message: "sandbox " + sbx + " is suspended"})
	if got := readErrorFrame(t, conn); got.Reason != endInstanceGone || got.Message != "the sandbox stopped running" {
		t.Fatalf("end = %+v, want the sandbox stopped", got)
	}
	for _, q := range g.asker.Asked()[before:] {
		if q.Wake {
			t.Fatal("a revalidation asked to resume the sandbox")
		}
	}
}
