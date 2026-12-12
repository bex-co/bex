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

package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// list_authz_order_test.go pins the apps-list authz invariant: a list read
// authorizes before judging its limit argument, the way the sibling deploy,
// jobs, events, audit, builds, deliveries, env-group, environment, keyvalue,
// project and secrets lists do. An unauthorized caller naming a bad limit
// reads the authz refusal, never the limit's 400 — otherwise the 400/403
// split tells an unauthorized caller the limit was wrong. An authorized
// caller still reads each surface's 400. GraphQL and MCP share the one
// Service list verb, so both adapters authorize first (REST judges nothing
// it refuses: PageParams clamps and Atoi feeds the service's clamp policy).

// denyAllAppsLists refuses every relation on every object: the unauthorized
// caller for these cells.
type denyAllAppsLists struct{}

func (denyAllAppsLists) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func listAuthzIdentityCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})
}

func listAuthzMCPSession(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func mcpAppsCallText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	raw, _ := json.Marshal(res.Content)
	if res.IsError {
		return "isError: " + string(raw)
	}
	return string(raw)
}

// deniedDomainsService is the custom-domain service behind a checker that
// refuses everything.
func deniedDomainsService() *Service {
	svc, _ := newService(nil, sampleApp("web"))
	svc.Authz = denyAllAppsLists{}
	return svc
}

// TestGraphQLCustomDomainsAuthorizeBeforeJudgingLimit is the invariant
// through the customDomains field: denied + bad limit reads forbidden,
// never the limit's 400.
func TestGraphQLCustomDomainsAuthorizeBeforeJudgingLimit(t *testing.T) {
	schema := blueprintSchema(t, deniedDomainsService())
	ctx := listAuthzIdentityCtx()

	for _, bad := range []int{-1, 0, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ customDomains(id: "web", limit: %d) { name } }`, bad),
		})
		if len(res.Errors) == 0 {
			t.Fatalf("denied customDomains(limit: %d): want an error, got none", bad)
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied customDomains(limit: %d) error = %q, want it to name forbidden, not the argument", bad, msg)
		}
	}

	// Control: the same caller with valid arguments is still refused.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{ customDomains(id: "web") { name } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid customDomains = %+v, want a forbidden error", res.Errors)
	}
}

// TestGraphQLDomainCountsAuthorizeBeforeJudgingLimit is the invariant
// through the customDomainCountsByService field.
func TestGraphQLDomainCountsAuthorizeBeforeJudgingLimit(t *testing.T) {
	schema := blueprintSchema(t, deniedDomainsService())
	ctx := listAuthzIdentityCtx()

	for _, bad := range []int{-1, 0, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ customDomainCountsByService(ownerId: "tea-a", limit: %d) { count } }`, bad),
		})
		if len(res.Errors) == 0 {
			t.Fatalf("denied customDomainCountsByService(limit: %d): want an error, got none", bad)
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied customDomainCountsByService(limit: %d) error = %q, want it to name forbidden, not the argument", bad, msg)
		}
	}
}

// deniedSyncsService is the blueprint-syncs service behind a checker that
// refuses everything, with the blueprint seeded so scope resolves.
func deniedSyncsService() *Service {
	fs := newFakeBlueprintStore(store.Blueprint{ID: "bp-1", TenantID: "tea-a", Name: "stack"})
	svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
	svc.Authz = denyAllAppsLists{}
	return svc
}

// TestGraphQLBlueprintSyncsAuthorizeBeforeJudgingLimit is the invariant
// through the blueprintSyncs field.
func TestGraphQLBlueprintSyncsAuthorizeBeforeJudgingLimit(t *testing.T) {
	schema := blueprintSchema(t, deniedSyncsService())
	ctx := listAuthzIdentityCtx()

	for _, bad := range []int{-1, 0, 101} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ blueprintSyncs(id: "bp-1", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 {
			t.Fatalf("denied blueprintSyncs(limit: %d): want an error, got none", bad)
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied blueprintSyncs(limit: %d) error = %q, want it to name forbidden, not the argument", bad, msg)
		}
	}

	// Control: the same caller with valid arguments is still refused.
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{ blueprintSyncs(id: "bp-1") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid blueprintSyncs = %+v, want a forbidden error", res.Errors)
	}
}

// TestMCPAppsListsAuthorizeBeforeJudgingLimit is the same invariant through
// the list_custom_domains and list_blueprint_syncs tools.
func TestMCPAppsListsAuthorizeBeforeJudgingLimit(t *testing.T) {
	ctx := listAuthzIdentityCtx()

	for _, tc := range []struct {
		svc  *Service
		tool string
		args func(bad int) map[string]any
	}{
		{deniedDomainsService(), "list_custom_domains", func(bad int) map[string]any {
			return map[string]any{"serviceId": "web", "limit": bad}
		}},
		{deniedSyncsService(), "list_blueprint_syncs", func(bad int) map[string]any {
			return map[string]any{"id": "bp-1", "limit": bad}
		}},
	} {
		cs := listAuthzMCPSession(t, ctx, tc.svc)
		for _, bad := range []int{-1, 0, 101} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args(bad)})
			if msg := mcpAppsCallText(res, err); !strings.Contains(msg, "forbidden") {
				t.Errorf("denied %s(limit %d) = %q, want it to name forbidden, not the argument", tc.tool, bad, msg)
			}
		}
	}
}

// TestAuthorizedAppsListsStillJudgeLimit pins the reorder changes nothing
// past authorization: an authorized caller still reads each surface's 400
// for a bad limit.
func TestAuthorizedAppsListsStillJudgeLimit(t *testing.T) {
	const wantMsg = "limit must be an integer between 1 and 100"
	ctx := listAuthzIdentityCtx()

	svc, _ := newService(nil, sampleApp("web"))
	schema := blueprintSchema(t, svc)
	for _, q := range []string{
		`{ customDomains(id: "web", limit: -1) { name } }`,
		`{ customDomainCountsByService(ownerId: "tea-a", limit: 101) { count } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, wantMsg) {
			t.Errorf("authorized %s errors = %v, want %q", q, res.Errors, wantMsg)
		}
	}
	cs := listAuthzMCPSession(t, ctx, svc)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_custom_domains",
		Arguments: map[string]any{"serviceId": "web", "limit": -1},
	})
	if msg := mcpAppsCallText(res, err); !strings.Contains(msg, wantMsg) {
		t.Errorf("authorized list_custom_domains(limit -1) = %q, want %q", msg, wantMsg)
	}

	syncsSvc := newBlueprintService(
		newFakeBlueprintStore(store.Blueprint{ID: "bp-1", TenantID: "tea-a", Name: "stack"}),
		fakeWorkspace{"user-a": "tea-a"},
	)
	syncsSchema := blueprintSchema(t, syncsSvc)
	res2 := graphql.Do(graphql.Params{
		Schema:        syncsSchema,
		Context:       ctx,
		RequestString: `{ blueprintSyncs(id: "bp-1", limit: -1) { id } }`,
	})
	if len(res2.Errors) == 0 || !strings.Contains(res2.Errors[0].Message, wantMsg) {
		t.Errorf("authorized blueprintSyncs(limit: -1) errors = %v, want %q", res2.Errors, wantMsg)
	}
	cs2 := listAuthzMCPSession(t, ctx, syncsSvc)
	res3, err := cs2.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_blueprint_syncs",
		Arguments: map[string]any{"id": "bp-1", "limit": -1},
	})
	if msg := mcpAppsCallText(res3, err); !strings.Contains(msg, wantMsg) {
		t.Errorf("authorized list_blueprint_syncs(limit -1) = %q, want %q", msg, wantMsg)
	}
}
