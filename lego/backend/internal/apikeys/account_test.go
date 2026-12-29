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
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type accountTestStore struct {
	members  map[string][]store.Tenant
	bindings map[string]string
}

func (s accountTestStore) ListTenantsForSubject(_ context.Context, subject string) ([]store.Tenant, error) {
	return s.members[subject], nil
}

func (s accountTestStore) ClientBindingsOfTenants(_ context.Context, workspaceIDs []string) (map[string]string, error) {
	result := make(map[string]string)
	for key, owner := range s.bindings {
		if slices.Contains(workspaceIDs, owner) {
			result[key] = owner
		}
	}
	return result, nil
}

type accountKeysWithoutGrantStorage struct{ *grantBinder }

func (accountKeysWithoutGrantStorage) APIKeyGrantsOfTenant(context.Context, string) (map[string]core.KeyGrant, error) {
	return nil, nil
}

type accountKeyChecker struct{}

func (accountKeyChecker) Check(_ context.Context, subject, relation, object string) (bool, error) {
	return subject == "user:person" && relation == relOwnKeys &&
		(object == core.WorkspaceObject("tea-a") || object == core.WorkspaceObject("tea-b")), nil
}

func TestAccountAPIKeysUseCallerAndWorkspaceBindings(t *testing.T) {
	keys := newFakeKeyStore()
	binder := newGrantBinder()
	for _, entry := range []struct{ id, creator, owner string }{
		{"own-a", "person", "tea-a"},
		{"own-b", "person", "tea-b"},
		{"other-a", "other", "tea-a"},
		{"unbound", "person", ""},
		{"former", "person", "tea-former"},
		{"denied", "person", "tea-denied"},
		{"revoked-b", "person", "tea-b"},
	} {
		keys.keys[entry.id] = APIKey{ID: entry.id, CreatedBy: entry.creator}
		if entry.owner != "" {
			binder.bound[entry.id] = entry.owner
		}
		if entry.id != "revoked-b" {
			binder.grants[entry.id] = core.KeyGrantFromEntries([]string{"services:read"})
		}
	}
	svc := &Service{
		Base:    &core.Base{Namespace: "default", Workspace: coretest.Members{"person": {"tea-a", "tea-b"}}, Authz: accountKeyChecker{}},
		APIKeys: keys, Binding: binder,
		AccountWorkspaces: accountTestStore{
			members: map[string][]store.Tenant{
				"person": {
					{ID: "tea-a", DisplayName: "Workspace A"},
					{ID: "tea-b", DisplayName: "Workspace B"},
					{ID: "tea-denied", DisplayName: "Denied workspace"},
				},
			},
			bindings: binder.bound,
		},
	}
	ctx := asPerson("person")
	got, err := svc.ListAccountAPIKeys(ctx)
	if err != nil || len(got) != 2 {
		t.Fatalf("account inventory: got %d entries, error %v", len(got), err)
	}
	expected := map[string][2]string{"own-a": {"tea-a", "Workspace A"}, "own-b": {"tea-b", "Workspace B"}}
	for _, row := range got {
		if want, ok := expected[row.Key.ID]; !ok || want != [2]string{row.WorkspaceID, row.WorkspaceName} {
			t.Errorf("unexpected inventory binding for key %s: %s, %s", row.Key.ID, row.WorkspaceID, row.WorkspaceName)
		}
		if row.Key.Permissions.All || !row.Key.Permissions.Allows(core.KeyServicesView) {
			t.Errorf("key %s lost its scoped permissions", row.Key.ID)
		}
		delete(expected, row.Key.ID)
	}
	if len(expected) != 0 {
		t.Errorf("missing keys: %v", expected)
	}

	// An OAuth token without the scope is told so. An empty list would say the
	// person has no keys, whether or not they are in a workspace.
	oauth := func(subject string, scopes ...string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: subject, Method: core.MethodOAuth2, Human: true, CanonicalScopes: strings.Join(scopes, " "),
		})
	}
	for _, subject := range []string{"person", "in-no-workspace"} {
		if got, err := svc.ListAccountAPIKeys(oauth(subject, core.ScopeRead)); !core.IsInsufficientScope(err) || got != nil {
			t.Fatalf("account inventory of %s for a bex.read token: got %d entries, error %v", subject, len(got), err)
		}
	}
	if got, err := svc.ListAccountAPIKeys(oauth("person", core.ScopeRead, core.ScopeWrite)); err != nil || len(got) != 2 {
		t.Fatalf("account inventory for a bex.read and bex.write token: got %d entries, error %v", len(got), err)
	}

	delete(binder.bound, "revoked-b")
	svc.Binding = accountKeysWithoutGrantStorage{binder}
	got, err = svc.ListAccountAPIKeys(ctx)
	if err != nil || len(got) != 2 || !got[0].Key.Permissions.All || !got[1].Key.Permissions.All {
		t.Fatalf("bound keys without grant storage should read as All: got %d entries, error %v", len(got), err)
	}

	bearer := core.WithIdentity(context.Background(), core.Identity{Subject: "person", Method: core.MethodOAuth2})
	if _, err := svc.ListAccountAPIKeys(bearer); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("machine credential read: %v, want forbidden", err)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query", Fields: svc.GraphQLQuery(),
	})})
	if err != nil {
		t.Fatal(err)
	}
	safe := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: "{ accountApiKeys { workspaceId workspaceName apiKey { id } } }"})
	if len(safe.Errors) != 0 {
		t.Fatalf("read account metadata: %v", safe.Errors)
	}
	forbidden := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: "{ accountApiKeys { apiKey { secret key } } }"})
	if len(forbidden.Errors) != 2 {
		t.Fatalf("metadata schema must reject both credential fields: %v", forbidden.Errors)
	}
}
