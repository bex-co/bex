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

package sshkeys

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// codex round-7 F3 — SSH-key enrollment is durable-credential minting.
//
// The enrolled key binds to the caller's subject with no provenance, and the
// gateway later authenticates it by fingerprint alone — zero dependence on the
// OAuth consent that minted it. A consented third-party client or a machine
// token must therefore not enroll one (AuthorizeMintClass), and the
// can_manage_ssh_keys relation is re-asserted uncached (the round-5 finding-4
// symmetry CreateAPIKey already had) so a just-revoked member cannot ride a
// stale cached positive into a new key.
func TestCreateRequiresMintCredentialClass(t *testing.T) {
	cases := []struct {
		name     string
		id       core.Identity
		platform core.PlatformClientResolver
		want     error // nil = the enrollment succeeds
	}{
		{
			name: "machine client_credentials token",
			id:   core.Identity{Subject: "key-abc", Method: "oauth2", ClientID: "key-abc"},
			want: core.ErrForbidden,
		},
		{
			name:     "third-party OAuth human token",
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
			name: "platform OAuth human token (official CLI)",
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
			name: "direct Kratos session",
			id:   core.Identity{Subject: "user-a", Method: "session"},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &memoryStore{keys: map[string]store.SSHKey{}}
			svc := &Service{Base: &core.Base{PlatformClients: tc.platform}, Store: st}
			ctx := core.WithIdentity(context.Background(), tc.id)

			_, err := svc.Create(ctx, "laptop", publicKey(t))
			if tc.want == nil && err != nil {
				t.Fatalf("enroll => %v, want success", err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("enroll => %v, want %v", err, tc.want)
			}
			if tc.want != nil && len(st.keys) != 0 {
				t.Fatalf("denied credential class enrolled a key anyway: %d keys", len(st.keys))
			}
		})
	}
}

// freshRelationChecker records which relations were re-asserted uncached.
type freshRelationChecker struct{ fresh []string }

func (c *freshRelationChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (c *freshRelationChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	c.fresh = append(c.fresh, relation)
	return true, nil
}

// TestCreateFreshAssertsMembership pins the AuthorizeFresh half of the gate:
// enrollment is a durable-credential issuance verb, so can_manage_ssh_keys is
// consulted uncached even on a checker whose cached Check would say yes.
func TestCreateFreshAssertsMembership(t *testing.T) {
	chk := &freshRelationChecker{}
	svc := &Service{
		Base:  &core.Base{Authz: chk},
		Store: &memoryStore{keys: map[string]store.SSHKey{}},
	}
	if _, err := svc.Create(identity("user-a"), "laptop", publicKey(t)); err != nil {
		t.Fatal(err)
	}
	for _, rel := range chk.fresh {
		if rel == core.RelCanManageSSHKeys {
			return
		}
	}
	t.Errorf("Create never re-asserted %s uncached; fresh relations seen: %v", core.RelCanManageSSHKeys, chk.fresh)
}

type countingStore struct {
	*memoryStore
	lists   int
	deletes int
}

func (c *countingStore) ListSSHKeys(ctx context.Context, subject string) ([]store.SSHKey, error) {
	c.lists++
	return c.memoryStore.ListSSHKeys(ctx, subject)
}

func (c *countingStore) DeleteSSHKey(ctx context.Context, subject, id string) error {
	c.deletes++
	return c.memoryStore.DeleteSSHKey(ctx, subject, id)
}

// w34-routine/046: Delete removes an account-global login credential, so it
// shares Create's AuthorizeMintClass gate — an API key, third-party human
// OAuth token, or gateway identity is refused 403 FORBIDDEN before any ID
// check or store lookup (never silently returning 404 NOT_FOUND under a client
// UUID), while direct Kratos sessions and first-party platform OAuth clients
// still delete their own keys.
func TestDeleteRequiresMintCredentialClass(t *testing.T) {
	cases := []struct {
		name     string
		id       core.Identity
		platform core.PlatformClientResolver
		want     error // nil = deletion succeeds
	}{
		{
			name: "machine API key",
			id:   core.Identity{Subject: "key-abc", Method: core.MethodOAuth2, ClientID: "key-abc"},
			want: core.ErrForbidden,
		},
		{
			name:     "third-party OAuth human token",
			id:       core.Identity{Subject: "user-a", Method: core.MethodOAuth2, ClientID: "dcr-agent-7", Human: true, CanonicalScopes: core.ScopeWrite},
			platform: coretest.PlatformClients{"platform-cli": true},
			want:     core.ErrForbidden,
		},
		{
			name:     "human OAuth token with no resolver wired fails closed",
			id:       core.Identity{Subject: "user-a", Method: core.MethodOAuth2, ClientID: "platform-cli", Human: true, CanonicalScopes: core.ScopeWrite},
			platform: nil,
			want:     core.ErrForbidden,
		},
		{
			name: "gateway S3 key identity",
			id:   core.Identity{Subject: "user-a", Method: core.MethodS3Key, AuditSubject: "oak-1"},
			want: core.ErrForbidden,
		},
		{
			name: "platform OAuth human token (official CLI)",
			id: core.Identity{
				Subject: "user-a", Method: core.MethodOAuth2, ClientID: "platform-cli",
				Human: true, PlatformClient: true, CanonicalScopes: core.ScopeWrite,
			},
			platform: coretest.PlatformClients{"platform-cli": true},
			want:     nil,
		},
		{
			name: "direct Kratos session",
			id:   core.Identity{Subject: "user-a", Method: core.MethodSession},
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &countingStore{memoryStore: &memoryStore{keys: map[string]store.SSHKey{}}}
			seedID := ids.New(ids.SSHKey)
			st.keys[seedID] = store.SSHKey{ID: seedID, Subject: "user-a", Name: "laptop", PublicKey: publicKey(t), Fingerprint: "SHA256:seed"}
			svc := &Service{Base: &core.Base{PlatformClients: tc.platform}, Store: st}
			ctx := core.WithIdentity(context.Background(), tc.id)

			err := svc.Delete(ctx, seedID)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("Delete => %v, want nil", err)
				}
				if len(st.keys) != 0 {
					t.Fatalf("key was not deleted: %+v", st.keys)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("Delete(valid id) => %v, want %v", err, tc.want)
			}
			if err := svc.Delete(ctx, "not-an-ssh-key-id"); !errors.Is(err, tc.want) {
				t.Fatalf("Delete(malformed id) => %v, want %v (must refuse before ID validation)", err, tc.want)
			}
			if st.deletes != 0 || len(st.keys) != 1 {
				t.Fatalf("denied caller touched store: deletes=%d keys=%d", st.deletes, len(st.keys))
			}
		})
	}
}

// w34-routine/046: List refuses machine API keys and non-human gateway methods
// with 403 SSH_KEYS_PERSON_REQUIRED (never querying ssh_keys by client UUID
// and silently returning []), while human sessions and human OAuth tokens
// (first-party and third-party) still list their own SSH keys.
func TestListRequiresHumanCaller(t *testing.T) {
	cases := []struct {
		name     string
		id       core.Identity
		wantCode string // "" = list succeeds with user-a's key
	}{
		{
			name:     "machine API key",
			id:       core.Identity{Subject: "key-abc", Method: core.MethodOAuth2, ClientID: "key-abc"},
			wantCode: "SSH_KEYS_PERSON_REQUIRED",
		},
		{
			name:     "gateway S3 key identity",
			id:       core.Identity{Subject: "user-a", Method: core.MethodS3Key, AuditSubject: "oak-1"},
			wantCode: "SSH_KEYS_PERSON_REQUIRED",
		},
		{
			name: "direct Kratos session",
			id:   core.Identity{Subject: "user-a", Method: core.MethodSession},
		},
		{
			name: "platform OAuth human token",
			id: core.Identity{
				Subject: "user-a", Method: core.MethodOAuth2, ClientID: "platform-cli",
				Human: true, PlatformClient: true, CanonicalScopes: core.ScopeWrite,
			},
		},
		{
			name: "third-party OAuth human token",
			id: core.Identity{
				Subject: "user-a", Method: core.MethodOAuth2, ClientID: "dcr-agent-7",
				Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &countingStore{memoryStore: &memoryStore{keys: map[string]store.SSHKey{}}}
			seedID := ids.New(ids.SSHKey)
			st.keys[seedID] = store.SSHKey{ID: seedID, Subject: "user-a", Name: "laptop", PublicKey: publicKey(t), Fingerprint: "SHA256:seed"}
			svc := &Service{Base: &core.Base{}, Store: st}
			ctx := core.WithIdentity(context.Background(), tc.id)

			got, err := svc.List(ctx)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("List => %v, want nil", err)
				}
				if len(got) != 1 || got[0].ID != seedID {
					t.Fatalf("List = %+v, want [%s]", got, seedID)
				}
				return
			}
			var coded *core.CodedError
			if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != tc.wantCode {
				t.Fatalf("List => %v, want ErrForbidden with code %q", err, tc.wantCode)
			}
			if st.lists != 0 {
				t.Fatalf("denied caller queried store: lists=%d", st.lists)
			}
			// Even with Store nil, an API key gets 403 SSH_KEYS_PERSON_REQUIRED,
			// not 503 ErrSSHKeysUnavailable.
			noStoreSvc := &Service{Base: &core.Base{}}
			if _, err := noStoreSvc.List(ctx); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("List(nil store) => %v, want ErrForbidden", err)
			}
		})
	}
}
