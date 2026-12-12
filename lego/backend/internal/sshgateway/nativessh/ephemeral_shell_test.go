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

package nativessh

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// w6/m1000 t003: a login as `<shellId>.<srv-id>` reaches the ephemeral
// instance's pod, and the instance is deleted the moment the connection ends.

type recordingEnder struct {
	mu    sync.Mutex
	ended []apps.SSHInstanceTarget
}

func (r *recordingEnder) EndEphemeralShell(_ context.Context, target apps.SSHInstanceTarget) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = append(r.ended, target)
	return nil
}

func (r *recordingEnder) Ended() []apps.SSHInstanceTarget {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]apps.SSHInstanceTarget(nil), r.ended...)
}

func TestEphemeralShellLoginExecsInItsPodAndDeletesItOnClose(t *testing.T) {
	const username = "shl-abcdeabcdeabcdeabcde.srv-abcdeabcdeabcdeabcde"
	clientSigner := signer(t)
	st, executor := &gatewaytest.FakeStore{}, &gatewaytest.FakeExecutor{}
	resolver := &gatewaytest.FakeResolver{Target: apps.SSHInstanceTarget{
		ID: username, ServiceID: "srv-abcdeabcdeabcdeabcde", OwnerID: "tea-workspace", Namespace: "tea-workspace",
		PodName: "shl-abcdeabcdeabcdeabcde-x7k2p", Container: core.AppContainer, Ephemeral: true,
	}}
	ender := &recordingEnder{}
	addr, stop := startGatewayConfigured(t, st, resolver, executor, clientSigner, func(s *Server) { s.Shells = ender })
	defer stop()

	client, err := dialGateway(addr, username, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.CombinedOutput("ps"); err != nil {
		t.Fatal(err)
	}
	if resolver.Username != username || executor.Target.PodName != "shl-abcdeabcdeabcdeabcde-x7k2p" || executor.Target.Namespace != "tea-workspace" {
		t.Fatalf("resolved %q and exec'd in %+v, want the shell's pod", resolver.Username, executor.Target)
	}
	if len(ender.Ended()) != 0 {
		t.Fatal("the instance was deleted while its connection was open")
	}
	_ = client.Close()
	waitEnded(t, st)
	deadline := time.Now().Add(5 * time.Second)
	for len(ender.Ended()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := ender.Ended()
	if len(got) != 1 || got[0].ID != username || !got[0].Ephemeral {
		t.Fatalf("ended instances = %+v, want the shell deleted once its connection closed", got)
	}
	// Its connection is what bex-api bills: the session row names the shell.
	if started := st.StartedSessions(); len(started) != 1 || started[0].InstanceID != username || started[0].ServiceID != "srv-abcdeabcdeabcdeabcde" {
		t.Fatalf("audit start = %+v, want the shell's username as the instance", started)
	}
}

func TestServiceLoginDeletesNothing(t *testing.T) {
	clientSigner := signer(t)
	st := &gatewaytest.FakeStore{}
	ender := &recordingEnder{}
	addr, stop := startGatewayConfigured(t, st, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{}, clientSigner, func(s *Server) { s.Shells = ender })
	defer stop()
	client, err := dialGateway(addr, "srv-abcdeabcdeabcdeabcde", clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.CombinedOutput("true"); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	waitEnded(t, st)
	time.Sleep(50 * time.Millisecond)
	if got := ender.Ended(); len(got) != 0 {
		t.Fatalf("a service instance login ended %+v", got)
	}
}
