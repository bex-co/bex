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
// sandbox credentials. A platform client's token passes the class and needs
// bex.sensitive for the move, and for nothing else here.
func TestMovingAStoredCredentialToANewDomainTakesTheExportClass(t *testing.T) {
	ws := ids.New(ids.Workspace)
	groupID := ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	base := &core.Base{
		Authz:       roleAuthzChecker{roles: map[string]string{"admin-1": "admin", "key-1": "admin"}},
		Workspace:   credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}, "key-1": {ws}}},
		KeyCreators: coretest.KeyCreators{"key-1": "admin-1"}, PlatformClients: coretest.PlatformClients{core.MobileClientID: true},
	}
	svc := &Service{Base: base, Groups: st, Credentials: st, CredentialVault: NewCredentialVault(newMemCredentialKV())}
	admin := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true})
	agent := core.WithIdentity(context.Background(), core.Identity{
		Subject: "admin-1", Method: core.MethodOAuth2, Human: true, ClientID: "claude",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive,
	})
	readWrite := core.WithIdentity(context.Background(), core.Identity{
		Subject: "admin-1", Method: core.MethodOAuth2, Human: true, ClientID: core.MobileClientID,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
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

	for _, c := range []struct {
		who, own, code string
		ctx            context.Context
	}{
		{"a connected agent", "api.agent.example", "", agent},
		{"a platform token without bex.sensitive", "api.platform.example", core.InsufficientScopeCode, readWrite},
	} {
		before, elsewhere := domain(), "api.elsewhere.example"
		_, err := svc.UpdateGroupCredential(c.ctx, groupID, "openai", UpdateGroupCredentialRequest{Domain: &elsewhere})
		var coded *core.CodedError
		if !errors.Is(err, core.ErrForbidden) || c.code != "" && (!errors.As(err, &coded) || coded.Code != c.code) {
			t.Fatalf("%s moving the stored secret = %v, want ErrForbidden %s", c.who, err, c.code)
		}
		if got := domain(); got != before {
			t.Fatalf("%s's refused move changed the domain to %q", c.who, got)
		}
		disabled := false
		if _, err := svc.UpdateGroupCredential(c.ctx, groupID, "openai", UpdateGroupCredentialRequest{Domain: &before, Enabled: &disabled}); err != nil {
			t.Fatalf("%s naming the same domain = %v", c.who, err)
		}
		ownValue := "sk-its-own"
		if _, err := svc.UpdateGroupCredential(c.ctx, groupID, "openai", UpdateGroupCredentialRequest{Domain: &c.own, Value: &ownValue}); err != nil {
			t.Fatalf("%s moving with its own value = %v", c.who, err)
		}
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
