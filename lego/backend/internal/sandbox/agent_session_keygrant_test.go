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

package sandbox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
)

// w31/168: the generic sandbox exec and file-transfer verbs must not become
// the weaker side door into an agent session's credential-capable sandbox. A
// scoped key with only sandbox_execution (or only sandbox_files) reaches the
// session object's can_view_sensitive through its creator ceiling, so the
// session-bound targets additionally require agents.manage — the grant the
// dedicated session surfaces need.

type staticAPIKeyGrants map[string]core.KeyGrant

func (m staticAPIKeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	g, ok := m[clientID]
	if !ok {
		return core.KeyGrant{}, errors.New("unknown key")
	}
	return g, nil
}

func execOnlyGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
	}}}
}

func execAndAgentsGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
		{Permission: "agents", Level: core.KeyLevelReadWrite},
	}}}
}

func filesAndAgentsGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_files", Level: core.KeyLevelExecute},
		{Permission: "agents", Level: core.KeyLevelReadWrite},
	}}}
}

func keyCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, ClientID: subject, Method: core.MethodOAuth2})
}

func deniedForAgentsManage(t *testing.T, err error) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("err = %v, want api_key_permission_denied", err)
	}
	required, _ := coded.Params["required"].([]string)
	if !slices.Contains(required, string(core.KeyAgentsManage)) {
		t.Fatalf("denial required = %v, want agents.manage", coded.Params["required"])
	}
}

// An exec into a session-bound sandbox under a Sandbox-execution-only key is
// refused before anything is signed, and never reaches the gateway.
func TestExecAgentSessionSandboxRefusesKeyWithoutAgentsManage(t *testing.T) {
	var reached atomic.Bool
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Store(true)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(gw.Close)
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"key-1": "tea-a"}, Authz: adminChecker{}, KeyGrants: execOnlyGrants()},
		Client: agentSessionSandboxClient(t, "key-1"),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}
	rr := httptest.NewRecorder()
	err := svc.StreamExec(keyCtx("key-1"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "cat .env"}, rr, rr.Flush)
	deniedForAgentsManage(t, err)
	if reached.Load() {
		t.Fatal("refused exec reached the gateway")
	}
}

// The same key with agents read_write execs, and the ticket still names
// Sandbox execution — what the gateway holds the stream to.
func TestExecAgentSessionSandboxAllowsKeyWithAgentsManage(t *testing.T) {
	secret := []byte("exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		if claims.AgentSessionID != "ags-one" || claims.KeyAction != string(core.KeySandboxesExec) {
			http.Error(w, "unexpected ticket", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	t.Cleanup(gw.Close)
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"key-1": "tea-a"}, Authz: adminChecker{}, KeyGrants: execAndAgentsGrants()},
		Client: agentSessionSandboxClient(t, "key-1"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	if _, err := svc.ExecBuffered(keyCtx("key-1"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "id"}); err != nil {
		t.Fatalf("exec with agents.manage: %v", err)
	}
}

// A file transfer minted for a session-bound sandbox under a key without
// agents.manage is refused before anything is signed.
func TestFileAgentSessionSandboxRefusesKeyWithoutAgentsManage(t *testing.T) {
	f := newFileConnectFixture(t, "key-1", adminChecker{}, nil)
	f.svc.Base.Workspace.(fakeWorkspace)["key-1"] = "tea-a"
	f.svc.Base.KeyGrants = staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_files", Level: core.KeyLevelExecute},
	}}}
	f.svc.Client = agentSessionSandboxClient(t, "key-1")
	for _, operation := range []string{"upload", "download"} {
		_, err := f.svc.ConnectFile(keyCtx("key-1"), FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-agent", Operation: operation, Path: "/workspace/out.txt"}, f.api.URL)
		deniedForAgentsManage(t, err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("refused file transfer reached the gateway")
	}
}

// The same key with agents read_write mints the transfer.
func TestFileAgentSessionSandboxAllowsKeyWithAgentsManage(t *testing.T) {
	f := newFileConnectFixture(t, "key-1", adminChecker{}, nil)
	f.svc.Base.Workspace.(fakeWorkspace)["key-1"] = "tea-a"
	f.svc.Base.KeyGrants = filesAndAgentsGrants()
	f.svc.Client = agentSessionSandboxClient(t, "key-1")
	if _, err := f.svc.ConnectFile(keyCtx("key-1"), FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-agent", Operation: "download", Path: "/workspace/out.txt"}, f.api.URL); err != nil {
		t.Fatalf("file transfer with agents.manage: %v", err)
	}
}
