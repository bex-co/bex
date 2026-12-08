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

package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type deleteAuthzGroupStore struct {
	sandbox.GroupStore
	sandbox.CredentialStore
	mu     sync.Mutex
	groups map[string]store.SandboxGroup
	creds  map[string]map[string]store.SandboxCredential
}

func newDeleteAuthzGroupStore() *deleteAuthzGroupStore {
	return &deleteAuthzGroupStore{
		groups: map[string]store.SandboxGroup{},
		creds:  map[string]map[string]store.SandboxCredential{},
	}
}

func (m *deleteAuthzGroupStore) addGroup(ws, name, envID string, isDefault bool) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := ids.New(ids.SandboxGroup)
	now := time.Now().UTC()
	m.groups[id] = store.SandboxGroup{
		ID:               id,
		WorkspaceID:      ws,
		Name:             name,
		Region:           store.SandboxGroupRegion,
		EnvironmentID:    envID,
		IsDefault:        isDefault,
		ConcurrencyLimit: 100,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.creds[id] = map[string]store.SandboxCredential{}
	return id
}

func (m *deleteAuthzGroupStore) hasGroup(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.groups[id]
	return ok
}

func (m *deleteAuthzGroupStore) SandboxGroup(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}

func (m *deleteAuthzGroupStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}

func (m *deleteAuthzGroupStore) MarkSandboxGroupDeleting(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	if g.IsDefault {
		return store.SandboxGroup{}, store.ErrSandboxGroupIsDefault
	}
	return g, nil
}

func (m *deleteAuthzGroupStore) DeleteSandboxGroup(_ context.Context, workspaceID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if g, ok := m.groups[id]; ok && g.WorkspaceID == workspaceID {
		delete(m.groups, id)
		delete(m.creds, id)
	}
	return nil
}

func (m *deleteAuthzGroupStore) SandboxGroupMembers(context.Context, string) (map[string]store.SandboxGroupMember, error) {
	return map[string]store.SandboxGroupMember{}, nil
}

func (m *deleteAuthzGroupStore) CreateSandboxGroupCredential(
	ctx context.Context, workspaceID, groupID, credID string, prepare store.SandboxCredentialPrepareCreateFn,
) (store.SandboxCredential, string, error) {
	salt := []byte("0123456789abcdef0123456789abcdef")
	prep, err := prepare(ctx, salt)
	if err != nil {
		return store.SandboxCredential{}, "", err
	}
	if prep.OnBeforeCommit != nil {
		if err := prep.OnBeforeCommit(ctx, prep.SecretRef, false); err != nil {
			return store.SandboxCredential{}, "", err
		}
	}
	now := time.Now().UTC()
	c := store.SandboxCredential{
		ID:               credID,
		WorkspaceID:      workspaceID,
		SandboxGroupID:   groupID,
		Config:           prep.Config,
		CurrentSecretRef: prep.SecretRef,
		CurrentVersion: store.SandboxCredentialVersion{
			ID:          1,
			UpdatedAt:   now,
			UpdatedBy:   prep.UpdatedBy,
			Fingerprint: prep.Fingerprint,
			SecretRef:   prep.SecretRef,
			SecretBytes: prep.SecretBytes,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.creds[groupID] == nil {
		m.creds[groupID] = map[string]store.SandboxCredential{}
	}
	m.creds[groupID][credID] = c
	return c, prep.SecretRef, nil
}

func (m *deleteAuthzGroupStore) ListSandboxGroupCredentials(_ context.Context, workspaceID, groupID string) ([]store.SandboxCredential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]store.SandboxCredential, 0, len(m.creds[groupID]))
	for _, c := range m.creds[groupID] {
		if c.WorkspaceID == workspaceID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *deleteAuthzGroupStore) ListSandboxGroupCredentialSecretRefs(_ context.Context, workspaceID, groupID string) ([]store.SandboxCredentialSecretRefEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.SandboxCredentialSecretRefEntry
	for _, c := range m.creds[groupID] {
		if c.WorkspaceID == workspaceID {
			out = append(out, store.SandboxCredentialSecretRefEntry{
				SandboxGroupID: groupID,
				CredentialID:   c.ID,
				SecretRef:      c.CurrentSecretRef,
			})
		}
	}
	return out, nil
}

type roleCheckMap map[string]string

func (r roleCheckMap) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	role := r[strings.TrimPrefix(subject, "user:")]
	switch relation {
	case core.RelCanView:
		return role == "viewer" || role == "developer" || role == "admin", nil
	case core.RelCanCreate:
		return role == "developer" || role == "admin", nil
	case core.RelCanManage:
		return role == "admin", nil
	default:
		return false, nil
	}
}

type mapKeyCreators map[string]string

func (m mapKeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	if u, ok := m[clientID]; ok {
		return u, true, nil
	}
	return "", false, nil
}

type protectionAppStore struct {
	apps.IntentStore
	protected map[string]string
}

func (p protectionAppStore) GetEnvironmentProtectedStatus(_ context.Context, envID string) (string, error) {
	if s, ok := p.protected[ids.EnvironmentStorageID(envID)]; ok {
		return s, nil
	}
	if s, ok := p.protected[envID]; ok {
		return s, nil
	}
	return core.ProtectedStatusUnprotected, nil
}

// TestDeleteSandboxGroupAuthzAcrossRESTGraphQLAndMCP pins w34-routine/082 across
// REST DELETE /v1/sandbox-groups/{sandboxGroupId}, GraphQL deleteSandboxGroup,
// and MCP delete_sandbox_group.
func TestDeleteSandboxGroupAuthzAcrossRESTGraphQLAndMCP(t *testing.T) {
	protectedEnvPub := ids.New(ids.Environment)
	protectedEnvStorage := ids.EnvironmentStorageID(protectedEnvPub)

	groups := newDeleteAuthzGroupStore()
	groups.addGroup("tea-a", "default-group", "", true)
	secretStore := newMemSecretStore()
	grants := &grantStore{grants: map[string]core.KeyGrant{}}

	adminSession := core.Identity{Subject: "admin-human", Method: core.MethodSession}
	devSession := core.Identity{Subject: "dev-human", Method: core.MethodSession}
	adminSbgOnly := keyOf("key-admin-sbg-only")
	adminSbgCreds := keyOf("key-admin-sbg-creds")
	devSbgCreds := keyOf("key-dev-sbg-creds")

	grants.set(adminSbgOnly.Subject, grantOf("sandboxes:read_write"))
	grants.set(adminSbgCreds.Subject, grantOf("sandboxes:read_write", "sandbox_credentials:write"))
	grants.set(devSbgCreds.Subject, grantOf("sandboxes:read_write", "sandbox_credentials:write"))

	base := &core.Base{
		Client:    fakeClient(),
		Namespace: "default",
		Authz: roleCheckMap{
			"admin-human":         "admin",
			"dev-human":           "developer",
			adminSbgOnly.Subject:  "admin",
			adminSbgCreds.Subject: "admin",
			devSbgCreds.Subject:   "admin",
		},
		Workspace: twoWorkspaceResolver{},
		KeyGrants: grants,
		KeyCreators: mapKeyCreators{
			adminSbgOnly.Subject:  "admin-human",
			adminSbgCreds.Subject: "admin-human",
			devSbgCreds.Subject:   "dev-human",
		},
	}
	srv := NewServer(base, Deps{
		Store:              protectionAppStore{protected: map[string]string{protectedEnvStorage: core.ProtectedStatusProtected}},
		Secrets:            secretStore,
		SandboxClient:      sandbox.NewClient("http://127.0.0.1:1"),
		SandboxGroups:      groups,
		SandboxCredentials: groups,
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema

	seedCred := func(t *testing.T, gid string) {
		t.Helper()
		ctx := core.WithIdentity(context.Background(), adminSession)
		if _, err := srv.Sandbox.CreateGroupCredential(ctx, gid, sandbox.CreateGroupCredentialRequest{
			ID:        "qa-cred-1",
			Domain:    "api.example.invalid",
			Value:     "dummy-secret-value",
			Injection: &sandbox.GroupCredentialInjection{Type: "header", Name: "Authorization"},
		}); err != nil {
			t.Fatalf("seed cred on %s: %v", gid, err)
		}
	}

	gqlDelete := func(id core.Identity, gid string) map[string]any {
		return graphqlDo(t, srv, id, fmt.Sprintf(`mutation { deleteSandboxGroup(ownerId: "tea-a", id: %q) }`, gid))
	}

	t.Run("unprotected empty group succeeds for Developer and sandboxes:read_write-only key across all 3 surfaces", func(t *testing.T) {
		for _, actor := range []struct {
			name string
			id   core.Identity
		}{
			{"developer session", devSession},
			{"sandboxes:read_write-only key", adminSbgOnly},
		} {
			gREST := groups.addGroup("tea-a", "empty-rest-"+actor.name, "", false)
			gGQL := groups.addGroup("tea-a", "empty-gql-"+actor.name, "", false)
			gMCP := groups.addGroup("tea-a", "empty-mcp-"+actor.name, "", false)

			if st, b := restAs(t, srv, actor.id, http.MethodDelete, "/v1/sandbox-groups/"+gREST, ""); st != http.StatusNoContent {
				t.Fatalf("REST %s = %d %v, want 204", actor.name, st, b)
			}
			if out := gqlDelete(actor.id, gGQL); out["errors"] != nil {
				t.Fatalf("GQL %s = %v, want no errors", actor.name, out)
			}
			if res := mcpCall(t, srv, actor.id, "delete_sandbox_group", map[string]any{"id": gMCP}); res.IsError {
				t.Fatalf("MCP %s isError = %q", actor.name, mcpText(res))
			}
			for _, gid := range []string{gREST, gGQL, gMCP} {
				if groups.hasGroup(gid) {
					t.Fatalf("group %s survived allowed delete by %s", gid, actor.name)
				}
			}
		}
	})

	t.Run("group with credentials refused for sandboxes:read_write-only key across REST, GraphQL, and MCP", func(t *testing.T) {
		gid := groups.addGroup("tea-a", "with-cred-key-refusal", "", false)
		seedCred(t, gid)
		want := []string{string(core.KeySandboxesCredentials)}

		st, b := restAs(t, srv, adminSbgOnly, http.MethodDelete, "/v1/sandbox-groups/"+gid, "")
		if !grantRefused(st, b) || !slices.Equal(restRequiredGrants(b), want) {
			t.Errorf("REST sbg-only = %d %v (required=%v), want 403 %v", st, b, restRequiredGrants(b), want)
		}
		out := gqlDelete(adminSbgOnly, gid)
		if graphqlCode(out) != core.KeyPermissionDeniedCode || !slices.Equal(graphqlRequiredGrants(out), want) {
			t.Errorf("GQL sbg-only = %v (required=%v), want %s %v", out, graphqlRequiredGrants(out), core.KeyPermissionDeniedCode, want)
		}
		res := mcpCall(t, srv, adminSbgOnly, "delete_sandbox_group", map[string]any{"id": gid})
		if !res.IsError || !strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) {
			t.Errorf("MCP sbg-only = isError=%v %q, want %s", res.IsError, mcpText(res), core.KeyPermissionDeniedCode)
		}

		if !groups.hasGroup(gid) {
			t.Fatal("group was deleted despite missing sandboxes.credentials")
		}
		if creds, _ := groups.ListSandboxGroupCredentials(context.Background(), "tea-a", gid); len(creds) != 1 {
			t.Fatalf("credentials = %d, want 1 intact", len(creds))
		}
	})

	t.Run("group with credentials refused for Developer session and Developer key across REST, GraphQL, and MCP", func(t *testing.T) {
		gid := groups.addGroup("tea-a", "with-cred-dev-refusal", "", false)
		seedCred(t, gid)

		for _, actor := range []struct {
			name string
			id   core.Identity
		}{
			{"developer session", devSession},
			{"developer key with sandbox_credentials:write", devSbgCreds},
		} {
			if st, b := restAs(t, srv, actor.id, http.MethodDelete, "/v1/sandbox-groups/"+gid, ""); st != http.StatusForbidden {
				t.Errorf("REST %s = %d %v, want 403", actor.name, st, b)
			}
			if out := gqlDelete(actor.id, gid); graphqlCode(out) != "FORBIDDEN" {
				t.Errorf("GQL %s = %v, want FORBIDDEN", actor.name, out)
			}
			if res := mcpCall(t, srv, actor.id, "delete_sandbox_group", map[string]any{"id": gid}); !res.IsError {
				t.Errorf("MCP %s succeeded (%q), want error", actor.name, mcpText(res))
			}
		}

		if !groups.hasGroup(gid) {
			t.Fatal("group was deleted despite non-Admin Developer refusal")
		}
		if creds, _ := groups.ListSandboxGroupCredentials(context.Background(), "tea-a", gid); len(creds) != 1 {
			t.Fatalf("credentials = %d, want 1 intact", len(creds))
		}
	})

	t.Run("group with credentials succeeds for Admin holding sandboxes:rw + sandbox_credentials:write across all 3 surfaces", func(t *testing.T) {
		gREST := groups.addGroup("tea-a", "with-cred-ok-rest", "", false)
		gGQL := groups.addGroup("tea-a", "with-cred-ok-gql", "", false)
		gMCP := groups.addGroup("tea-a", "with-cred-ok-mcp", "", false)
		seedCred(t, gREST)
		seedCred(t, gGQL)
		seedCred(t, gMCP)

		if st, b := restAs(t, srv, adminSbgCreds, http.MethodDelete, "/v1/sandbox-groups/"+gREST, ""); st != http.StatusNoContent {
			t.Fatalf("REST admin sbg+creds = %d %v, want 204", st, b)
		}
		if out := gqlDelete(adminSbgCreds, gGQL); out["errors"] != nil {
			t.Fatalf("GQL admin sbg+creds = %v, want no errors", out)
		}
		if res := mcpCall(t, srv, adminSbgCreds, "delete_sandbox_group", map[string]any{"id": gMCP}); res.IsError {
			t.Fatalf("MCP admin sbg+creds isError = %q", mcpText(res))
		}
		for _, gid := range []string{gREST, gGQL, gMCP} {
			if groups.hasGroup(gid) {
				t.Fatalf("group %s survived Admin delete", gid)
			}
		}
	})

	t.Run("protected environment group refused for Developer and succeeds for Admin across REST, GraphQL, and MCP", func(t *testing.T) {
		gProt := groups.addGroup("tea-a", "prot-env-group", protectedEnvStorage, false)

		if st, b := restAs(t, srv, devSession, http.MethodDelete, "/v1/sandbox-groups/"+gProt, ""); st != http.StatusForbidden {
			t.Errorf("REST Developer protected env = %d %v, want 403", st, b)
		}
		if out := gqlDelete(devSession, gProt); graphqlCode(out) != core.ProtectedPlacementCode {
			t.Errorf("GQL Developer protected env = %v, want %s", out, core.ProtectedPlacementCode)
		}
		if res := mcpCall(t, srv, devSession, "delete_sandbox_group", map[string]any{"id": gProt}); !res.IsError || !strings.Contains(mcpText(res), core.ProtectedPlacementCode) {
			t.Errorf("MCP Developer protected env = isError=%v %q, want %s", res.IsError, mcpText(res), core.ProtectedPlacementCode)
		}
		if !groups.hasGroup(gProt) {
			t.Fatal("protected-environment group disappeared after Developer refusal")
		}

		// Admin succeeds on all three surfaces.
		gProtGQL := groups.addGroup("tea-a", "prot-env-group-gql", protectedEnvStorage, false)
		gProtMCP := groups.addGroup("tea-a", "prot-env-group-mcp", protectedEnvStorage, false)
		if st, b := restAs(t, srv, adminSession, http.MethodDelete, "/v1/sandbox-groups/"+gProt, ""); st != http.StatusNoContent {
			t.Fatalf("REST Admin protected env = %d %v, want 204", st, b)
		}
		if out := gqlDelete(adminSession, gProtGQL); out["errors"] != nil {
			t.Fatalf("GQL Admin protected env = %v, want no errors", out)
		}
		if res := mcpCall(t, srv, adminSession, "delete_sandbox_group", map[string]any{"id": gProtMCP}); res.IsError {
			t.Fatalf("MCP Admin protected env isError = %q", mcpText(res))
		}
	})
}
