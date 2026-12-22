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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// readCountingKeyStore counts registry reads, to verify boundKey makes none on
// empty/invalid IDs.
type readCountingKeyStore struct {
	reads int
}

func (s *readCountingKeyStore) Create(context.Context, string, string, core.SignIn) (APIKey, error) {
	return APIKey{}, nil
}

func (s *readCountingKeyStore) List(context.Context) ([]APIKey, error) {
	s.reads++
	return nil, nil
}

func (s *readCountingKeyStore) Get(context.Context, string) (APIKey, error) {
	s.reads++
	return APIKey{}, core.ErrNotFound
}

func (s *readCountingKeyStore) Delete(context.Context, string) error {
	return core.ErrNotFound
}

func (s *readCountingKeyStore) Touch(context.Context, string, time.Time) error {
	return nil
}

func (s *readCountingKeyStore) KeyOwner(context.Context, string) (string, bool) {
	return "", false
}

// TestEmptyAPIKeyIDDoesNotHitHydraListClients pins w34-routine/027: calling
// revoke_api_key / revokeApiKey / update_api_key_permissions /
// updateApiKeyPermissions (or hydraAPIKeys methods directly) with id "" (or
// "." / "..") must never issue GET /admin/clients/ against Hydra's list-clients
// endpoint, must return ErrNotFound for an authorized workspace Admin and
// ErrForbidden for non-admins, and must never surface a 500-class internal
// error.
func TestEmptyAPIKeyIDDoesNotHitHydraListClients(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	// Emulate Ory Hydra's admin API: GET /admin/clients and GET /admin/clients/
	// return 200 OK with a JSON array of clients (which fails struct unmarshal
	// into hydraClient if erroneously hit for a single-key lookup).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && (r.URL.Path == "/admin/clients" || r.URL.Path == "/admin/clients/" || r.URL.Path == "/admin/clients/."):
			_ = json.NewEncoder(w).Encode([]hydraClient{
				{ClientID: "existing-key", Metadata: map[string]any{apiKeyMarker: true}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	assertZeroHydraRequests := func(t *testing.T) {
		t.Helper()
		mu.Lock()
		got := append([]string(nil), requests...)
		requests = nil
		mu.Unlock()
		if len(got) > 0 {
			t.Fatalf("expected zero Hydra HTTP requests, got %v", got)
		}
	}

	invalidIDs := []string{"", ".", ".."}

	t.Run("hydra_store_direct", func(t *testing.T) {
		store := NewHydraAPIKeys(srv.URL)
		owners := store.(interface {
			KeyOwner(context.Context, string) (string, bool)
		})
		creators := store.(interface {
			KeyCreator(context.Context, string) (string, core.SignIn, bool, error)
		})
		ctx := context.Background()

		for _, id := range invalidIDs {
			if _, err := store.Get(ctx, id); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("Get(%q) = %v, want core.ErrNotFound", id, err)
			}
			if err := store.Delete(ctx, id); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("Delete(%q) = %v, want core.ErrNotFound", id, err)
			}
			if err := store.Touch(ctx, id, time.Now()); err != nil {
				t.Errorf("Touch(%q) = %v, want nil no-op", id, err)
			}
			if owner, ok := owners.KeyOwner(ctx, id); owner != "" || ok {
				t.Errorf("KeyOwner(%q) = (%q, %v), want (\"\", false)", id, owner, ok)
			}
			if creator, signIn, isKey, err := creators.KeyCreator(ctx, id); creator != "" || signIn != core.SignInUnrecorded || isKey || err != nil {
				t.Errorf("KeyCreator(%q) = (%q, %q, %v, %v), want zero/nil", id, creator, signIn, isKey, err)
			}
		}
		assertZeroHydraRequests(t)
	})

	newHydraService := func(withBinder bool) *Service {
		roles := memberRoles()
		members := fakeWorkspace{}
		for subject := range roles {
			members[subject] = "tea-a"
		}
		var binder KeyBinder
		if withBinder {
			binder = newGrantBinder()
		}
		return &Service{
			Base:    &core.Base{Namespace: "default", Workspace: members, Authz: roles},
			APIKeys: NewHydraAPIKeys(srv.URL),
			Binding: binder,
		}
	}

	t.Run("service_revoke_and_update_permissions_bound", func(t *testing.T) {
		svc := newHydraService(true)
		for _, id := range invalidIDs {
			if err := svc.RevokeAPIKey(asPerson("boss"), "tea-a", id); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("admin RevokeAPIKey(%q) = %v, want core.ErrNotFound", id, err)
			}
			if _, err := svc.UpdateAPIKeyPermissions(asPerson("boss"), "tea-a", id, core.KeyGrant{All: true}); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("admin UpdateAPIKeyPermissions(%q) = %v, want core.ErrNotFound", id, err)
			}
			for _, subject := range []string{"dev", "viewer", "stranger"} {
				if err := svc.RevokeAPIKey(asPerson(subject), "tea-a", id); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("%s RevokeAPIKey(%q) = %v, want core.ErrForbidden", subject, id, err)
				}
				if _, err := svc.UpdateAPIKeyPermissions(asPerson(subject), "tea-a", id, core.KeyGrant{All: true}); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("%s UpdateAPIKeyPermissions(%q) = %v, want core.ErrForbidden", subject, id, err)
				}
			}
		}
		assertZeroHydraRequests(t)
	})

	t.Run("service_revoke_unbound", func(t *testing.T) {
		svc := newHydraService(false)
		for _, id := range invalidIDs {
			if err := svc.RevokeAPIKey(asPerson("boss"), "tea-a", id); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("unbound admin RevokeAPIKey(%q) = %v, want core.ErrNotFound", id, err)
			}
			if err := svc.RevokeAPIKey(asPerson("dev"), "tea-a", id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("unbound dev RevokeAPIKey(%q) = %v, want core.ErrForbidden", id, err)
			}
		}
		assertZeroHydraRequests(t)
	})

	t.Run("service_skips_the_store", func(t *testing.T) {
		roles := memberRoles()
		members := fakeWorkspace{}
		for subject := range roles {
			members[subject] = "tea-a"
		}
		counting := &readCountingKeyStore{}
		svc := &Service{
			Base:    &core.Base{Namespace: "default", Workspace: members, Authz: roles},
			APIKeys: counting,
			Binding: newGrantBinder(),
		}
		for _, id := range invalidIDs {
			if err := svc.RevokeAPIKey(asPerson("boss"), "tea-a", id); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("admin RevokeAPIKey(%q) = %v, want core.ErrNotFound", id, err)
			}
			if _, err := svc.UpdateAPIKeyPermissions(asPerson("boss"), "tea-a", id, core.KeyGrant{All: true}); !errors.Is(err, core.ErrNotFound) {
				t.Errorf("admin UpdateAPIKeyPermissions(%q) = %v, want core.ErrNotFound", id, err)
			}
			if err := svc.RevokeAPIKey(asPerson("dev"), "tea-a", id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("dev RevokeAPIKey(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.UpdateAPIKeyPermissions(asPerson("dev"), "tea-a", id, core.KeyGrant{All: true}); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("dev UpdateAPIKeyPermissions(%q) = %v, want core.ErrForbidden", id, err)
			}
		}
		if counting.reads != 0 {
			t.Fatalf("the store was read %d times, want 0", counting.reads)
		}
	})

	t.Run("mcp_and_graphql_surfaces", func(t *testing.T) {
		svc := newHydraService(true)

		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}

		callMCP := func(t *testing.T, ctx context.Context, tool string, args map[string]any) string {
			t.Helper()
			server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			svc.RegisterMCP(server)
			serverT, clientT := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, serverT, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = session.Close() }()

			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Fatalf("MCP %s transport err: %v", tool, err)
			}
			if !res.IsError || len(res.Content) == 0 {
				t.Fatalf("MCP %s expected tool error, got %+v", tool, res)
			}
			tc, ok := res.Content[0].(*mcp.TextContent)
			if !ok {
				t.Fatalf("MCP %s expected TextContent, got %T", tool, res.Content[0])
			}
			return tc.Text
		}

		for _, tc := range []struct {
			name        string
			subject     string
			wantErr     error
			wantMCPCode string
		}{
			{name: "admin", subject: "boss", wantErr: core.ErrNotFound, wantMCPCode: "NOT_FOUND:"},
			{name: "developer", subject: "dev", wantErr: core.ErrForbidden, wantMCPCode: "FORBIDDEN:"},
		} {
			ctx := core.WithWorkspace(asPerson(tc.subject), "tea-a")

			// MCP revoke_api_key
			got := callMCP(t, ctx, "revoke_api_key", map[string]any{"keyId": ""})
			if !strings.HasPrefix(got, tc.wantMCPCode) {
				t.Errorf("%s MCP revoke_api_key(\"\") = %q, want prefix %q", tc.name, got, tc.wantMCPCode)
			}

			// MCP update_api_key_permissions
			got = callMCP(t, ctx, "update_api_key_permissions", map[string]any{
				"keyId":       "",
				"permissions": map[string]any{"all": true},
			})
			if !strings.HasPrefix(got, tc.wantMCPCode) {
				t.Errorf("%s MCP update_api_key_permissions(\"\") = %q, want prefix %q", tc.name, got, tc.wantMCPCode)
			}

			unwrapGQLErr := func(res *graphql.Result) error {
				if len(res.Errors) != 1 {
					return nil
				}
				orig := res.Errors[0].OriginalError()
				if wrapped, ok := orig.(*gqlerrors.Error); ok {
					return wrapped.OriginalError
				}
				return orig
			}

			// GraphQL revokeApiKey
			res := graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `mutation { revokeApiKey(id: "", ownerId: "tea-a") }`,
				Context:       ctx,
			})
			if !errors.Is(unwrapGQLErr(res), tc.wantErr) {
				t.Errorf("%s GraphQL revokeApiKey(\"\") errors = %+v, want %v", tc.name, res.Errors, tc.wantErr)
			}

			// GraphQL updateApiKeyPermissions
			res = graphql.Do(graphql.Params{
				Schema:        schema,
				RequestString: `mutation { updateApiKeyPermissions(id: "", ownerId: "tea-a", permissions: {all: true}) { id } }`,
				Context:       ctx,
			})
			if !errors.Is(unwrapGQLErr(res), tc.wantErr) {
				t.Errorf("%s GraphQL updateApiKeyPermissions(\"\") errors = %+v, want %v", tc.name, res.Errors, tc.wantErr)
			}
		}
		assertZeroHydraRequests(t)
	})
}
