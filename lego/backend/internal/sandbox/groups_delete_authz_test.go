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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type staticProtectionStore struct {
	statuses map[string]string
	err      error
}

func (s staticProtectionStore) GetEnvironmentProtectedStatus(_ context.Context, envID string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if status, ok := s.statuses[ids.EnvironmentStorageID(envID)]; ok {
		return status, nil
	}
	if status, ok := s.statuses[envID]; ok {
		return status, nil
	}
	return core.ProtectedStatusUnprotected, nil
}

type staticKeyGrants struct {
	grants map[string]core.KeyGrant
	err    error
}

func (g staticKeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	if g.err != nil {
		return core.KeyGrant{}, g.err
	}
	if grant, ok := g.grants[clientID]; ok {
		return grant, nil
	}
	return core.KeyGrant{All: true}, nil
}

type staticKeyCreators struct {
	creators map[string]string
}

func (c staticKeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	if u, ok := c.creators[clientID]; ok {
		return u, true, nil
	}
	return "", false, nil
}

// guardedMemCredStore extends memCredStore with MarkSandboxGroupDeletingGuarded
// and an optional beforeLock hook so unit tests can simulate a concurrent
// credential insert or protected-environment move racing between preflight and
// the group's FOR UPDATE row lock.
type guardedMemCredStore struct {
	*memCredStore
	beforeLock func()
	listErr    error
}

func (m *guardedMemCredStore) ListSandboxGroupCredentials(ctx context.Context, workspaceID, groupID string) ([]store.SandboxCredential, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.memCredStore.ListSandboxGroupCredentials(ctx, workspaceID, groupID)
}

func (m *guardedMemCredStore) MarkSandboxGroupDeletingGuarded(
	ctx context.Context,
	workspaceID, id string,
	guard func(ctx context.Context, g store.SandboxGroup, hasCredentials bool) error,
) (store.SandboxGroup, error) {
	if m.beforeLock != nil {
		m.beforeLock()
	}
	m.mu.Lock()
	g, ok := m.groups[id]
	hasCreds := len(m.creds[id]) > 0
	m.mu.Unlock()
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	if guard != nil {
		if err := guard(ctx, g, hasCreds); err != nil {
			return store.SandboxGroup{}, err
		}
	}
	if g.IsDefault {
		return store.SandboxGroup{}, store.ErrSandboxGroupIsDefault
	}
	return g, nil
}

func grantFor(specs ...string) core.KeyGrant {
	grants := make([]core.KeyGrantEntry, 0, len(specs))
	for _, s := range specs {
		var p, l string
		for i := range len(s) {
			if s[i] == ':' {
				p, l = s[:i], s[i+1:]
				break
			}
		}
		grants = append(grants, core.KeyGrantEntry{Permission: p, Level: core.KeyLevel(l)})
	}
	return core.KeyGrant{Grants: grants}
}

func apiKeyCtx(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:  clientID,
		ClientID: clientID,
		Method:   core.MethodOAuth2,
	})
}

func sessionCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject,
		Method:  core.MethodSession,
	})
}

func allowedAuditCount(audit *credAuditSpy) int {
	n := 0
	for _, ev := range audit.events {
		if ev.Outcome == "allowed" {
			n++
		}
	}
	return n
}

func TestDeleteGroupCredentialsAndProtectedEnvironmentGates(t *testing.T) {
	ws := ids.New(ids.Workspace)
	defaultGroupID := ids.New(ids.SandboxGroup)
	protectedEnvID := ids.EnvironmentStorageID(ids.New(ids.Environment))
	unprotectedEnvID := ids.EnvironmentStorageID(ids.New(ids.Environment))

	newHarness := func(t *testing.T) (*Service, *guardedMemCredStore, *memCredentialKV, *credAuditSpy, *staticProtectionStore, *staticKeyGrants) {
		t.Helper()
		mem := newMemCredStore(ws, defaultGroupID)
		st := &guardedMemCredStore{memCredStore: mem}
		kv := newMemCredentialKV()
		audit := &credAuditSpy{}
		prot := &staticProtectionStore{
			statuses: map[string]string{
				protectedEnvID:   core.ProtectedStatusProtected,
				unprotectedEnvID: core.ProtectedStatusUnprotected,
			},
		}
		grants := &staticKeyGrants{
			grants: map[string]core.KeyGrant{
				"key-admin-sbg-only":    grantFor("sandboxes:read_write"),
				"key-admin-sbg-creds":   grantFor("sandboxes:read_write", "sandbox_credentials:write"),
				"key-admin-all":         {All: true},
				"key-dev-sbg-only":      grantFor("sandboxes:read_write"),
				"key-dev-sbg-creds":     grantFor("sandboxes:read_write", "sandbox_credentials:write"),
				"key-admin-sbg-ro-only": grantFor("sandboxes:read"),
			},
		}
		creators := staticKeyCreators{
			creators: map[string]string{
				"key-admin-sbg-only":    "admin-1",
				"key-admin-sbg-creds":   "admin-1",
				"key-admin-all":         "admin-1",
				"key-dev-sbg-only":      "dev-1",
				"key-dev-sbg-creds":     "dev-1",
				"key-admin-sbg-ro-only": "admin-1",
			},
		}
		base := &core.Base{
			Authz: roleAuthzChecker{roles: map[string]string{
				"viewer-1":              "viewer",
				"dev-1":                 "developer",
				"admin-1":               "admin",
				"key-admin-sbg-only":    "admin",
				"key-admin-sbg-creds":   "admin",
				"key-admin-all":         "admin",
				"key-dev-sbg-only":      "admin",
				"key-dev-sbg-creds":     "admin",
				"key-admin-sbg-ro-only": "admin",
			}},
			Workspace: credWorkspaceResolver{members: map[string][]string{
				"viewer-1":              {ws},
				"dev-1":                 {ws},
				"admin-1":               {ws},
				"key-admin-sbg-only":    {ws},
				"key-admin-sbg-creds":   {ws},
				"key-admin-all":         {ws},
				"key-dev-sbg-only":      {ws},
				"key-dev-sbg-creds":     {ws},
				"key-admin-sbg-ro-only": {ws},
			}},
			KeyGrants:   grants,
			KeyCreators: creators,
			Audit:       audit,
		}
		svc := &Service{
			Base:            base,
			Groups:          st,
			Credentials:     st,
			CredentialVault: NewCredentialVault(kv),
			Protection:      prot,
		}
		return svc, st, kv, audit, prot, grants
	}

	addGroup := func(st *guardedMemCredStore, envID string) string {
		gid := ids.New(ids.SandboxGroup)
		st.mu.Lock()
		defer st.mu.Unlock()
		st.groups[gid] = store.SandboxGroup{
			ID:               gid,
			WorkspaceID:      ws,
			Name:             "grp-" + gid[len(gid)-6:],
			Region:           "oregon",
			EnvironmentID:    envID,
			ConcurrencyLimit: 100,
		}
		st.salts[gid] = []byte("0123456789abcdef0123456789abcdef")
		st.creds[gid] = map[string]*memCredRecord{}
		return gid
	}

	seedCred := func(t *testing.T, svc *Service, gid string) {
		t.Helper()
		_, err := svc.CreateGroupCredential(sessionCtx("admin-1"), gid, CreateGroupCredentialRequest{
			ID:        "cred-1",
			Domain:    "api.example.invalid",
			Value:     "secret-val",
			Injection: &GroupCredentialInjection{Type: "header", Name: "Authorization"},
		})
		if err != nil {
			t.Fatalf("seed credential: %v", err)
		}
	}

	t.Run("unprotected empty group succeeds for Developer and sandboxes:read_write-only key", func(t *testing.T) {
		svc, st, _, _, _, _ := newHarness(t)
		g1 := addGroup(st, "")
		g2 := addGroup(st, unprotectedEnvID)
		g3 := addGroup(st, "")

		if err := svc.DeleteGroup(sessionCtx("dev-1"), g1); err != nil {
			t.Fatalf("Developer delete empty unprotected group = %v, want nil", err)
		}
		if err := svc.DeleteGroup(apiKeyCtx("key-admin-sbg-only"), g2); err != nil {
			t.Fatalf("sandboxes:read_write key delete empty unprotected group = %v, want nil", err)
		}
		if err := svc.DeleteGroup(apiKeyCtx("key-dev-sbg-only"), g3); err != nil {
			t.Fatalf("dev sandboxes:read_write key delete empty unprotected group = %v, want nil", err)
		}
	})

	t.Run("group with credentials refused for non-Admin Developer and sandboxes:read_write-only key", func(t *testing.T) {
		svc, st, kv, audit, _, _ := newHarness(t)
		gid := addGroup(st, "")
		seedCred(t, svc, gid)
		audit.events = nil

		// Non-Admin Developer session -> 403 forbidden.
		err := svc.DeleteGroup(sessionCtx("dev-1"), gid)
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Developer delete group with cred = %v, want ErrForbidden", err)
		}

		// Admin's sandboxes:read_write-only key -> 403 api_key_permission_denied naming sandboxes.credentials.
		err = svc.DeleteGroup(apiKeyCtx("key-admin-sbg-only"), gid)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("sbg-only key delete group with cred = %v, want %s", err, core.KeyPermissionDeniedCode)
		}
		req, _ := coded.Params["required"].([]string)
		if !slices.Equal(req, []string{string(core.KeySandboxesCredentials)}) {
			t.Fatalf("required grants = %v, want [%s]", req, core.KeySandboxesCredentials)
		}

		// Developer's key WITH sandbox_credentials:write still blocked by creator Admin ceiling.
		err = svc.DeleteGroup(apiKeyCtx("key-dev-sbg-creds"), gid)
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("dev key with cred grant delete group with cred = %v, want ErrForbidden", err)
		}

		// Zero false "allowed" audit rows emitted on refusals.
		if got := allowedAuditCount(audit); got != 0 {
			t.Fatalf("refused deletes emitted %d allowed audit rows, want 0", got)
		}

		// Group, credential metadata, and OpenBao secret all remain intact.
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group disappeared after refused deletes: %v", err)
		}
		if creds, err := st.ListSandboxGroupCredentials(context.Background(), ws, gid); err != nil || len(creds) != 1 {
			t.Fatalf("credentials after refused deletes = %d, %v, want 1", len(creds), err)
		}
		if len(kv.data) == 0 {
			t.Fatal("OpenBao secret was purged despite refused deletes")
		}
	})

	t.Run("group with credentials succeeds for Admin with session, All key, or sandboxes:rw + sandbox_credentials:write", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			ctx  context.Context
		}{
			{"admin session", sessionCtx("admin-1")},
			{"admin All key", apiKeyCtx("key-admin-all")},
			{"admin sbg+creds key", apiKeyCtx("key-admin-sbg-creds")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc, st, kv, _, _, _ := newHarness(t)
				gid := addGroup(st, "")
				seedCred(t, svc, gid)

				if err := svc.DeleteGroup(tc.ctx, gid); err != nil {
					t.Fatalf("DeleteGroup(%s) = %v, want nil", tc.name, err)
				}
				if _, err := st.SandboxGroup(context.Background(), ws, gid); !errors.Is(err, store.ErrNotFound) {
					t.Fatalf("group still exists after Admin delete: %v", err)
				}
				if len(kv.data) != 0 {
					t.Fatalf("OpenBao still holds %d keys after Admin delete", len(kv.data))
				}
			})
		}
	})

	t.Run("protected environment group refused for non-Admin Developer and succeeds for Admin", func(t *testing.T) {
		svc, st, _, audit, _, _ := newHarness(t)
		gid := addGroup(st, protectedEnvID)
		audit.events = nil

		err := svc.DeleteGroup(sessionCtx("dev-1"), gid)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode {
			t.Fatalf("Developer delete protected-env group = %v, want %s", err, core.ProtectedPlacementCode)
		}
		if got := coded.Params["environmentId"]; got != ids.EnvironmentPublicID(protectedEnvID) {
			t.Fatalf("environmentId param = %v, want %s", got, ids.EnvironmentPublicID(protectedEnvID))
		}
		if got := allowedAuditCount(audit); got != 0 {
			t.Fatalf("refused protected delete emitted %d allowed audit rows, want 0", got)
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group disappeared after protected-env refusal: %v", err)
		}

		// Admin with sandboxes:read_write-only key can delete an empty protected-env group.
		if err := svc.DeleteGroup(apiKeyCtx("key-admin-sbg-only"), gid); err != nil {
			t.Fatalf("Admin sbg-only key delete empty protected-env group = %v, want nil", err)
		}
	})

	t.Run("protected environment group with credentials enforces both gates", func(t *testing.T) {
		svc, st, _, _, _, _ := newHarness(t)
		gid := addGroup(st, protectedEnvID)
		seedCred(t, svc, gid)

		// Developer gets PROTECTED_ENVIRONMENT_ADMIN_REQUIRED.
		err := svc.DeleteGroup(sessionCtx("dev-1"), gid)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode {
			t.Fatalf("Developer delete protected-env group with cred = %v, want %s", err, core.ProtectedPlacementCode)
		}

		// Admin without sandbox_credentials:write gets api_key_permission_denied.
		err = svc.DeleteGroup(apiKeyCtx("key-admin-sbg-only"), gid)
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("Admin sbg-only delete protected-env group with cred = %v, want %s", err, core.KeyPermissionDeniedCode)
		}

		// Admin with sandbox_credentials:write succeeds.
		if err := svc.DeleteGroup(apiKeyCtx("key-admin-sbg-creds"), gid); err != nil {
			t.Fatalf("Admin sbg+creds delete protected-env group with cred = %v, want nil", err)
		}
	})

	t.Run("fail closed on protection store, credential list, and key-grant store errors", func(t *testing.T) {
		// Protection store outage.
		svc, st, _, _, prot, _ := newHarness(t)
		gid := addGroup(st, protectedEnvID)
		prot.err = errors.New("protection store down")
		if err := svc.DeleteGroup(sessionCtx("admin-1"), gid); err == nil {
			t.Fatal("DeleteGroup succeeded despite protection store error")
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group deleted despite protection store error: %v", err)
		}

		// Credential listing outage.
		svc, st, _, _, _, _ = newHarness(t)
		gid = addGroup(st, "")
		st.listErr = errors.New("db down")
		if err := svc.DeleteGroup(sessionCtx("admin-1"), gid); err == nil {
			t.Fatal("DeleteGroup succeeded despite credential listing error")
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group deleted despite credential listing error: %v", err)
		}

		// Key-grant store outage when group has credentials.
		svc, st, _, _, _, grants := newHarness(t)
		gid = addGroup(st, "")
		seedCred(t, svc, gid)
		grants.err = errors.New("grant store down")
		if err := svc.DeleteGroup(apiKeyCtx("key-admin-sbg-creds"), gid); err == nil {
			t.Fatal("DeleteGroup succeeded despite grant store outage")
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group deleted despite grant store outage: %v", err)
		}
	})

	t.Run("TOCTOU guard catches concurrent credential insert and move into protected environment under lock", func(t *testing.T) {
		// Concurrent credential created between preflight and row lock.
		svc, st, _, _, _, _ := newHarness(t)
		gid := addGroup(st, "")
		raced := false
		st.beforeLock = func() {
			if raced {
				return
			}
			raced = true
			seedCred(t, svc, gid)
		}
		err := svc.DeleteGroup(apiKeyCtx("key-admin-sbg-only"), gid)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("raced credential insert = %v, want %s", err, core.KeyPermissionDeniedCode)
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group deleted despite raced credential insert: %v", err)
		}

		// Concurrent move into a protected environment between preflight and row lock.
		svc, st, _, _, _, _ = newHarness(t)
		gid = addGroup(st, "")
		st.beforeLock = func() {
			st.mu.Lock()
			g := st.groups[gid]
			g.EnvironmentID = protectedEnvID
			st.groups[gid] = g
			st.mu.Unlock()
		}
		err = svc.DeleteGroup(sessionCtx("dev-1"), gid)
		if !errors.As(err, &coded) || coded.Code != core.ProtectedPlacementCode {
			t.Fatalf("raced protected-env move = %v, want %s", err, core.ProtectedPlacementCode)
		}
		if _, err := st.SandboxGroup(context.Background(), ws, gid); err != nil {
			t.Fatalf("group deleted despite raced protected-env move: %v", err)
		}
	})
}
