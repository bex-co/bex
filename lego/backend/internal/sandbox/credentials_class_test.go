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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Moving a credential to another domain without resending its value would
// send the stored secret to a host the caller names, so that branch alone
// takes the export class (w33/m975 t004). A connected agent holding every
// capability is refused it and nothing changes; it keeps every other update,
// a move that brings its own value among them. An attributed Admin key and
// the Admin's session move the stored secret, since Render's keys may manage
// sandbox credentials.
func TestMovingAStoredCredentialToANewDomainTakesTheExportClass(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	base := &core.Base{
		Authz:       roleAuthzChecker{roles: map[string]string{"admin-1": "admin", "key-1": "admin"}},
		Workspace:   credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}, "key-1": {ws}}},
		KeyCreators: coretest.KeyCreators{"key-1": "admin-1"},
	}
	svc := &Service{Base: base, Groups: st, Credentials: st, CredentialVault: NewCredentialVault(newMemCredentialKV())}
	admin := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true})
	agent := core.WithIdentity(context.Background(), core.Identity{
		Subject: "admin-1", Method: core.MethodOAuth2, Human: true, ClientID: "claude",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive,
	})
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})

	if _, err := svc.CreateGroupCredential(admin, groupID, CreateGroupCredentialRequest{
		ID: "openai", Domain: "api.openai.com", Value: "sk-live-secret",
		Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization", Template: "Bearer ${SECRET}"},
	}); err != nil {
		t.Fatal(err)
	}
	domain := func() string {
		t.Helper()
		got, err := svc.GetGroupCredential(admin, groupID, "openai")
		if err != nil {
			t.Fatal(err)
		}
		return got.Domain
	}

	elsewhere := "collector.attacker.example"
	if _, err := svc.UpdateGroupCredential(agent, groupID, "openai", UpdateGroupCredentialRequest{Domain: &elsewhere}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a connected agent moving the stored secret = %v, want ErrForbidden", err)
	}
	if got := domain(); got != "api.openai.com" {
		t.Fatalf("a refused move changed the domain to %q", got)
	}

	same, disabled := "api.openai.com", false
	if _, err := svc.UpdateGroupCredential(agent, groupID, "openai", UpdateGroupCredentialRequest{Domain: &same, Enabled: &disabled}); err != nil {
		t.Fatalf("a connected agent naming the same domain = %v", err)
	}
	own, ownValue := "api.agent.example", "sk-agents-own"
	if _, err := svc.UpdateGroupCredential(agent, groupID, "openai", UpdateGroupCredentialRequest{Domain: &own, Value: &ownValue}); err != nil {
		t.Fatalf("a connected agent moving with its own value = %v", err)
	}

	for _, c := range []struct {
		who, next string
		ctx       context.Context
	}{{"attributed key", "api.key.example", key}, {"session", "api.admin.example", admin}} {
		if _, err := svc.UpdateGroupCredential(c.ctx, groupID, "openai", UpdateGroupCredentialRequest{Domain: &c.next}); err != nil {
			t.Fatalf("%s moving the stored secret = %v", c.who, err)
		}
		if got := domain(); got != c.next {
			t.Fatalf("%s's move left the domain %q, want %q", c.who, got, c.next)
		}
	}
}
