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

// Package coretest holds test doubles for core's seams that every feature's
// tests share (the sshgateway/gatewaytest precedent).
package coretest

import (
	"context"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Members is a core.WorkspaceResolver keyed by subject: each subject belongs to
// the listed workspaces, the first being their default.
type Members map[string][]string

func (m Members) Tenant(ctx context.Context, id core.Identity) (string, bool) {
	return Workspaces(m[id.Subject]).Tenant(ctx, id)
}

func (m Members) IsMember(ctx context.Context, id core.Identity, workspaceID string) (bool, error) {
	return Workspaces(m[id.Subject]).IsMember(ctx, id, workspaceID)
}

// Workspaces is Members for tests where every caller belongs to the same
// workspaces, the first being the default.
type Workspaces []string

func (w Workspaces) Tenant(context.Context, core.Identity) (string, bool) {
	if len(w) == 0 {
		return "", false
	}
	return w[0], true
}

func (w Workspaces) IsMember(_ context.Context, _ core.Identity, workspaceID string) (bool, error) {
	return slices.Contains(w, workspaceID), nil
}

// KeyCreators is a core.KeyCreatorResolver from a fixed map: a client id in it
// is a bex API key minted by the mapped subject ("" for a key with no stamp);
// any other id is not a key.
type KeyCreators map[string]string

func (k KeyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	creator, ok := k[clientID]
	return creator, ok, nil
}

// UserIDs is a core.UserIDLookup from a fixed map of identity subject to the
// own- id minted for it; a subject not in it has none.
type UserIDs map[string]string

func (u UserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, subject := range subjects {
		if own, ok := u[subject]; ok {
			out[subject] = own
		}
	}
	return out, nil
}

// PlatformClients is a core.PlatformClientResolver from a fixed set of client
// ids, for the AuthorizeMintClass tests.
type PlatformClients map[string]bool

func (p PlatformClients) IsPlatformClient(_ context.Context, clientID string) (bool, error) {
	return p[clientID], nil
}

func (p PlatformClients) IsPlatformClientFresh(ctx context.Context, clientID string) (bool, error) {
	return p.IsPlatformClient(ctx, clientID)
}

// KeyGrants is a core.KeyGrantResolver from a fixed map: a client id in it
// carries that grant; any other key acts with All.
type KeyGrants map[string]core.KeyGrant

func (k KeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	if g, ok := k[clientID]; ok {
		return g, nil
	}
	return core.AllKeyGrant(), nil
}

// KeyGrantsFunc is a core.KeyGrantResolver over a function, for a test that
// changes the grant or the store's answer between calls.
type KeyGrantsFunc func(ctx context.Context, clientID string) (core.KeyGrant, error)

func (f KeyGrantsFunc) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	return f(ctx, clientID)
}
