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
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// credentialMoveFixture is a sandbox group with one Admin, who calls as
// themselves, through an attributed key, and through apps.
type credentialMoveFixture struct {
	svc     *Service
	st      *memCredStore
	groupID string

	session, key context.Context
	agent        context.Context // a connected app holding every capability
	readWrite    context.Context // a client bex provisioned, without bex.sensitive
	cli          context.Context // the same with it, as the CLI's sign-in has
}

func newCredentialMoveFixture() credentialMoveFixture {
	ws, groupID := ids.New(ids.Workspace), ids.New(ids.SandboxGroup)
	st := newMemCredStore(ws, groupID)
	base := &core.Base{
		Authz:       roleAuthzChecker{roles: map[string]string{"admin-1": "admin", "key-1": "admin"}},
		Workspace:   credWorkspaceResolver{members: map[string][]string{"admin-1": {ws}, "key-1": {ws}}},
		KeyCreators: coretest.KeyCreators{"key-1": "admin-1"}, PlatformClients: coretest.PlatformClients{core.MobileClientID: true},
	}
	token := func(client string, scopes ...string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "admin-1", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: strings.Join(scopes, " "),
		})
	}
	return credentialMoveFixture{
		svc: &Service{Base: base, Groups: st, Credentials: st, CredentialVault: NewCredentialVault(newMemCredentialKV())},
		st:  st, groupID: groupID,
		session:   core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: core.MethodSession, Human: true}),
		key:       core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2}),
		agent:     token("claude", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive),
		readWrite: token(core.MobileClientID, core.ScopeRead, core.ScopeWrite),
		cli:       token(core.MobileClientID, core.ScopeRead, core.ScopeWrite, core.ScopeSensitive),
	}
}

// Moving a credential to another domain without resending its value would
// send the stored secret to a host the caller names, so that branch alone
// takes the export class (w33/m975 t004). A connected agent holding every
// capability is refused it and nothing changes; it keeps every other update,
// a move that brings its own value among them. An attributed Admin key and
// the Admin's session move the stored secret, since Render's keys may manage
// sandbox credentials. A platform client's token passes the class and needs
// bex.sensitive for the move, and for nothing else here.
func TestMovingAStoredCredentialToANewDomainTakesTheExportClass(t *testing.T) {
	f := newCredentialMoveFixture()
	svc, groupID := f.svc, f.groupID
	admin, agent, readWrite, key := f.session, f.agent, f.readWrite, f.key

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

// A restore that sends a credential's stored secret to another domain asks
// what the same move by an update asks, and a refused one changes nothing. The
// answer is the same whatever value the credential has had since. Every caller
// restores a version that keeps the secret where it is.
func TestRestoringAStoredSecretToAnotherDomainAsksWhatMovingItAsks(t *testing.T) {
	f := newCredentialMoveFixture()
	const old, current = "api.old.example", "api.current.example"
	for i, c := range []struct {
		who     string
		ctx     context.Context
		refused bool
		code    string
	}{
		{"a connected agent", f.agent, true, "FORBIDDEN"},
		{"a platform token without bex.sensitive", f.readWrite, true, core.InsufficientScopeCode},
		{"a platform token with it", f.cli, false, ""},
		{"an attributed key", f.key, false, ""},
		{"a session", f.session, false, ""},
	} {
		t.Run(c.who, func(t *testing.T) {
			id := fmt.Sprintf("cred-%d", i)
			if _, err := f.svc.CreateGroupCredential(f.session, f.groupID, CreateGroupCredentialRequest{
				ID: id, Domain: old, Value: "stored", Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization"},
			}); err != nil {
				t.Fatal(err)
			}
			update := func(ctx context.Context, req UpdateGroupCredentialRequest) {
				t.Helper()
				if _, err := f.svc.UpdateGroupCredential(ctx, f.groupID, id, req); err != nil {
					t.Fatal(err)
				}
			}
			// restore restores a version and checks the answer against the
			// credential the store then holds.
			restore := func(version int64, refused bool) {
				t.Helper()
				before := f.st.creds[f.groupID][id].cred
				_, err := f.svc.RestoreGroupCredential(c.ctx, f.groupID, id, version)
				after := f.st.creds[f.groupID][id].cred
				if !refused {
					if err != nil || after.CurrentVersion.RestoredFromVersionID == nil || *after.CurrentVersion.RestoredFromVersionID != version {
						t.Fatalf("restore of version %d = %v, current version %+v", version, err, after.CurrentVersion)
					}
					return
				}
				var coded *core.CodedError
				if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != c.code {
					t.Fatalf("restore of version %d = %v, want ErrForbidden %s", version, err, c.code)
				}
				if after.CurrentVersion.ID != before.CurrentVersion.ID || after.Config.Domain != before.Config.Domain || after.CurrentSecretRef != before.CurrentSecretRef {
					t.Fatalf("a refused restore of version %d left %+v, was %+v", version, after, before)
				}
			}
			update(f.session, UpdateGroupCredentialRequest{Domain: ptr(current)}) // version 2
			restore(1, c.refused)

			update(f.session, UpdateGroupCredentialRequest{Domain: ptr(current), Enabled: ptr(false)})
			restore(2, false)

			update(c.ctx, UpdateGroupCredentialRequest{Domain: ptr(old), Value: ptr("its-own")})
			restore(1, c.refused)
		})
	}
}
