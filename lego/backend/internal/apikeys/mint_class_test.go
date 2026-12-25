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

package apikeys

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// codex round-7 F3 — minting an API key is reserved for direct human callers.
//
// The relation gates (can_manage_keys, checked fresh) say WHO may manage keys
// but nothing about the credential the request rides on. That let two classes
// mint an independent Hydra client that no longer depends on its parent: a
// compromised API key (client_credentials, legitimately holds can_manage_keys
// as a workspace developer) could self-replicate before revocation, and a
// consented third-party OAuth client could mint a key that persists after its
// consent is revoked. AuthorizeMintClass closes both: only a Kratos session or
// a human token from a bex-provisioned client (official CLI, bex-mobile) may
// mint.
func TestCreateAPIKeyRequiresMintCredentialClass(t *testing.T) {
	cases := []struct {
		name     string
		id       core.Identity
		platform core.PlatformClientResolver
		want     error // nil = the mint succeeds
	}{
		{
			name: "machine client_credentials token cannot self-replicate",
			id:   core.Identity{Subject: "key-abc", Method: "oauth2", ClientID: "key-abc"},
			want: core.ErrForbidden,
		},
		{
			name:     "third-party OAuth human token cannot persist past its consent",
			id:       core.Identity{Subject: "user-a", Method: "oauth2", ClientID: "dcr-agent-7", Human: true},
			platform: coretest.PlatformClients{"platform-cli": true},
			want:     core.ErrForbidden,
		},
		{
			name:     "human OAuth token with no resolver wired fails closed",
			id:       core.Identity{Subject: "user-a", Method: "oauth2", ClientID: "platform-cli", Human: true},
			platform: nil,
			want:     core.ErrForbidden,
		},
		{
			name: "platform OAuth human token (official CLI) may mint",
			id: core.Identity{
				Subject: "user-a", Method: "oauth2", ClientID: "platform-cli",
				Human: true, PlatformClient: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeSensitive + " " + core.ScopeWrite,
			},
			platform: coretest.PlatformClients{"platform-cli": true},
			want:     nil,
		},
		{
			name: "platform OAuth human token without bex.sensitive",
			id: core.Identity{
				Subject: "user-a", Method: "oauth2", ClientID: "platform-cli",
				Human: true, PlatformClient: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
			},
			platform: coretest.PlatformClients{"platform-cli": true},
			want:     core.ErrForbidden,
		},
		{
			name: "direct Kratos session may mint",
			id:   core.Identity{Subject: "user-a", Method: "session"},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeKeyStore()
			svc := &Service{Base: &core.Base{Namespace: "default", PlatformClients: tc.platform}, APIKeys: store} // Binding nil — the legacy unbound mint path
			ctx := core.WithIdentity(context.Background(), tc.id)

			_, err := svc.CreateAPIKey(ctx, "", "agent", nil)
			if tc.want == nil && err != nil {
				t.Fatalf("mint => %v, want success", err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("mint => %v, want %v", err, tc.want)
			}
			if tc.want != nil && len(store.keys) != 0 {
				t.Fatalf("denied credential class minted a Hydra client anyway: %d keys", len(store.keys))
			}
		})
	}
}

// Revoking a key takes the class minting one does (w34-routine/258): a person
// in a session or a client bex provisioned revokes it, a connected app or
// another key does not, and a key still revokes itself.
func TestRevokeAPIKeyRequiresMintCredentialClass(t *testing.T) {
	platform := coretest.PlatformClients{"platform-cli": true}
	oauthHuman := func(client string) core.Identity {
		return core.Identity{Subject: "user-a", Method: "oauth2", ClientID: client, Human: true, CanonicalScopes: core.ScopeWrite}
	}
	for _, tc := range []struct {
		name string
		id   core.Identity
		want error // nil = the revoke succeeds
	}{
		{"direct Kratos session", core.Identity{Subject: "user-a", Method: "session"}, nil},
		{"platform OAuth human token (official CLI)", oauthHuman("platform-cli"), nil},
		{"the key itself", core.Identity{Subject: "key-a", Method: "oauth2", ClientID: "key-a"}, nil},
		{"another API key", core.Identity{Subject: "key-b", Method: "oauth2", ClientID: "key-b"}, core.ErrForbidden},
		{"connected app, on a key its person minted", oauthHuman("dcr-agent-7"), core.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeKeyStore()
			store.keys["key-a"] = APIKey{ID: "key-a", CreatedBy: "user-a"}
			svc := &Service{Base: &core.Base{Namespace: "default", PlatformClients: platform}, APIKeys: store}

			err := svc.RevokeAPIKey(core.WithIdentity(context.Background(), tc.id), "", "key-a")
			if !errors.Is(err, tc.want) {
				t.Fatalf("revoke => %v, want %v", err, tc.want)
			}
			if _, kept := store.keys["key-a"]; kept != (tc.want != nil) {
				t.Fatalf("key kept = %v after revoke => %v", kept, err)
			}
		})
	}
}

// staleThenFreshPlatformResolver answers true from the cached path and false
// from the fresh path — the post-revocation window AuthorizeMintClass must
// close (codex round-16 #4).
type staleThenFreshPlatformResolver struct{}

func (staleThenFreshPlatformResolver) IsPlatformClient(context.Context, string) (bool, error) {
	return true, nil
}
func (staleThenFreshPlatformResolver) IsPlatformClientFresh(context.Context, string) (bool, error) {
	return false, nil
}

func TestCreateAPIKeyUsesFreshPlatformClientClassification(t *testing.T) {
	store := newFakeKeyStore()
	svc := &Service{
		Base:    &core.Base{Namespace: "default", PlatformClients: staleThenFreshPlatformResolver{}},
		APIKeys: store,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "user-a", Method: "oauth2", ClientID: "was-platform", Human: true,
	})
	_, err := svc.CreateAPIKey(ctx, "", "agent", nil)
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stale-positive mint => %v, want ErrForbidden", err)
	}
	if len(store.keys) != 0 {
		t.Fatalf("stale platform classification minted a key: %d", len(store.keys))
	}
}
