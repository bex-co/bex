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
	"fmt"
	"maps"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// AccountWorkspaceStore reads memberships and current key bindings.
type AccountWorkspaceStore interface {
	ListTenantsForSubject(ctx context.Context, subject string) ([]store.Tenant, error)
	ClientBindingsOfTenants(ctx context.Context, tenantIDs []string) (map[string]string, error)
}

type accountAPIKey struct {
	Key           APIKey
	WorkspaceID   string
	WorkspaceName string
}

// ListAccountAPIKeys reads a person's own keys across the workspaces where
// they can manage them. The GraphQL metadata type has no credential fields.
func (s *Service) ListAccountAPIKeys(ctx context.Context) ([]accountAPIKey, error) {
	identity, ok := core.IdentityFrom(ctx)
	if ok && identity.IsAPIKey() {
		return nil, core.ErrAPIKeyRefused
	}
	if !ok || identity.Subject == "" || (identity.Method != core.MethodSession && !identity.Human) {
		return nil, core.ErrForbidden
	}
	// A workspace whose keys the caller may not manage is left out below. A
	// token short of the scope is refused instead: an empty list would say the
	// person has no keys.
	if err := s.RequireVerbCapability(ctx, relOwnKeys); err != nil {
		return nil, err
	}
	if s.APIKeys == nil {
		return nil, core.ErrAPIKeysUnavailable
	}
	if s.Binding == nil {
		keys, err := s.ListAPIKeys(ctx, "")
		if err != nil {
			return nil, err
		}
		out := make([]accountAPIKey, 0, len(keys))
		for _, key := range keys {
			out = append(out, accountAPIKey{Key: key})
		}
		return out, nil
	}
	if s.AccountWorkspaces == nil {
		return nil, core.ErrWorkspacesUnavailable
	}
	memberships, err := s.AccountWorkspaces.ListTenantsForSubject(ctx, identity.Subject)
	if err != nil {
		return nil, err
	}
	type workspaceKeys struct {
		name    string
		checked bool
		allowed bool
		grants  map[string]core.KeyGrant
	}
	workspaces := make(map[string]*workspaceKeys, len(memberships))
	workspaceIDs := make([]string, 0, len(memberships))
	for _, workspace := range memberships {
		workspaces[workspace.ID] = &workspaceKeys{name: workspace.Label()}
		workspaceIDs = append(workspaceIDs, workspace.ID)
	}
	out := []accountAPIKey{}
	if len(workspaceIDs) == 0 {
		return out, nil
	}
	bindings, err := s.AccountWorkspaces.ClientBindingsOfTenants(ctx, workspaceIDs)
	if err != nil || len(bindings) == 0 {
		return out, err
	}
	keys, err := ReadKeys(ctx, s.APIKeys, slices.Sorted(maps.Keys(bindings)))
	if err != nil {
		return nil, err
	}
	grantBinder, _ := s.Binding.(KeyGrantBinder)
	for _, key := range keys {
		owner := bindings[key.ID]
		workspace := workspaces[owner]
		if workspace == nil || !mintedByCaller(ctx, key) {
			continue
		}
		if !workspace.checked {
			_, err := s.AuthorizeWorkspaceAs(ctx, "apikeys.ListAccountAPIKeys", relOwnKeys, owner)
			if err != nil && !errors.Is(err, core.ErrForbidden) && !errors.Is(err, core.ErrNotFound) {
				return nil, err
			}
			workspace.checked = true
			workspace.allowed = err == nil
			if workspace.allowed && grantBinder != nil {
				workspace.grants, err = grantBinder.APIKeyGrantsOfTenant(ctx, owner)
				if err != nil {
					return nil, fmt.Errorf("read api key permissions: %w", err)
				}
			}
		}
		if !workspace.allowed {
			continue
		}
		key.Permissions = core.AllKeyGrant()
		// A nil index means grant storage is unavailable. An authoritative
		// index missing the key means it was unbound after the binding read.
		if workspace.grants != nil {
			grant, stillBound := workspace.grants[key.ID]
			if !stillBound {
				continue
			}
			key.Permissions = grant
		}
		out = append(out, accountAPIKey{Key: key, WorkspaceID: owner, WorkspaceName: workspace.name})
	}
	named := make([]APIKey, len(out))
	for i, k := range out {
		named[i] = k.Key
	}
	if err := s.nameCreators(ctx, named); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Key = named[i]
	}
	return out, nil
}
