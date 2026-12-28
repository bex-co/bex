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

package events

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// list_authz_order_test.go pins the events-list authz invariant: a service or
// database list read authorizes before judging its filter arguments, the way
// the deploy and jobs lists do. An unauthorized caller naming a bad time
// bound reads forbidden, never the bound's 400 — otherwise the 400/403 split
// tells an unauthorized caller which argument was wrong. An authorized caller
// still reads each argument's 400. The list_events tool and the
// databaseEvents field parsed their bounds first; the service feed's REST and
// GraphQL adapters judged nothing until FilterOf began refusing what REST's
// gate refuses (w2/m1008), and now authorize first through listWith.

// orderService is a service feed over one app "web" in workspace tea-a:
// alice is its member, mallory is outside it.
func orderService() (*Service, *fakeStore) {
	st := &fakeStore{}
	svc := newService(st, sampleApp("web", "srv-1", "tea-a"))
	svc.Workspace = coretest.Members{"alice": {"tea-a"}, "mallory": {"tea-m"}}
	return svc, st
}

// denyAllEvents refuses every relation on every object, independent of the
// caller's identity: the MCP transport carries no Go context identity to the
// handler (unlike the in-process REST and GraphQL drives above), so the
// MCP cells deny through the checker, the way the deploy list's MCP cell does.
type denyAllEvents struct{}

func (denyAllEvents) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// deniedOrderService refuses every relation through the checker, the way the
// deploy list's denied harness does: no Workspace is set, so the app
// resolves and the checker's refusal (forbidden) is what answers.
func deniedOrderService() *Service {
	svc := newService(&fakeStore{}, sampleApp("web", "srv-1", "tea-a"))
	svc.Base.Authz = denyAllEvents{}
	return svc
}

func orderCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

// TestMCPListEventsAuthorizesBeforeJudgingTimeBounds is the invariant through
// the list_events tool: a denied caller naming a bad startTime reads the
// authz refusal, not the bound's 400.
func TestMCPListEventsAuthorizesBeforeJudgingTimeBounds(t *testing.T) {
	svc := deniedOrderService()
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	svc.RegisterMCP(server)
	client, serverT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, client, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	call := func(args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_events", Arguments: args})
		if err != nil {
			return err.Error()
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		if res.IsError {
			return "isError: " + sb.String()
		}
		return sb.String()
	}

	if msg := call(map[string]any{"serviceId": "web", "startTime": "yesterday"}); !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_events(bad startTime) = %q, want it to name forbidden, not the argument", msg)
	}
	// Control: the same caller with valid arguments is still refused.
	if msg := call(map[string]any{"serviceId": "web"}); !strings.Contains(msg, "forbidden") {
		t.Errorf("denied valid list_events = %q, want forbidden", msg)
	}

	// Control: an authorized caller still reads the bound's 400. Authz is
	// unenforced here (nil checker, as in limit_surface_test.go), so the
	// rejection under test can only come from the bound's own guard.
	allowed := newService(&fakeStore{}, sampleApp("web", "srv-1", "tea-a"))
	allowedServer := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	allowed.RegisterMCP(allowedServer)
	allowedClient, allowedT := mcp.NewInMemoryTransports()
	if _, err := allowedServer.Connect(ctx, allowedClient, nil); err != nil {
		t.Fatal(err)
	}
	allowedCS, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, allowedT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = allowedCS.Close() })
	res, err := allowedCS.CallTool(ctx, &mcp.CallToolParams{Name: "list_events", Arguments: map[string]any{"serviceId": "web", "startTime": "yesterday"}})
	if err != nil {
		t.Fatalf("authorized list_events(bad startTime) transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("authorized list_events(bad startTime) succeeded, want the bound's 400")
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if !strings.Contains(sb.String(), "startTime") {
		t.Errorf("authorized list_events(bad startTime) = %q, want the bound's 400", sb.String())
	}
}

// TestServiceEventsAuthorizeBeforeJudgingArguments is the invariant through
// REST, GraphQL serviceEvents and MCP list_events: a caller
// outside the workspace naming a bad bound, type or limit reads the authz
// refusal, and a member reads the argument's 400. list_events' event type is
// the exception: Render's tool refuses one before it looks the service up
// (w6/453), so a caller outside the workspace reads its refusal, the same for
// a service that exists and one that does not.
func TestServiceEventsAuthorizeBeforeJudgingArguments(t *testing.T) {
	svc, _ := orderService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	drive := func(subject, path string) int {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(orderCtx(subject)))
		return rec.Code
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := func(subject, args string) string {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: orderCtx(subject),
			RequestString: `{ serviceEvents(serviceId: "web"` + args + `) { id } }`})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}
	for _, bad := range []struct{ query, args, refusal string }{
		{"startTime=yesterday", `, startTime: "yesterday"`, "invalid filter parameter: could not parse input yesterday for field startTime"},
		{"type=not_a_type", `, type: "not_a_type"`, "event type is invalid"},
		{"limit=-1", `, limit: -1`, "bad request: "},
	} {
		if code := drive("mallory", "/v1/services/web/events?"+bad.query); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("denied GET events?%s = %d, want 403 or 404", bad.query, code)
		}
		if code := drive("alice", "/v1/services/web/events?"+bad.query); code != http.StatusBadRequest {
			t.Errorf("member GET events?%s = %d, want the argument's 400", bad.query, code)
		}
		if msg := gql("mallory", bad.args); !strings.Contains(msg, "forbidden") && !strings.Contains(msg, "not found") {
			t.Errorf("denied serviceEvents(%s) = %q, want the authz refusal", bad.args, msg)
		}
		if msg := gql("alice", bad.args); !strings.HasPrefix(msg, bad.refusal) {
			t.Errorf("member serviceEvents(%s) = %q, want the argument's 400", bad.args, msg)
		}
	}
	if code := drive("alice", "/v1/services/web/events"); code != http.StatusOK {
		t.Errorf("authorized GET events = %d, want 200", code)
	}

	// MCP, denied through the checker as in the test above, with each bad
	// argument in list_events' own spelling.
	denied := deniedOrderService()
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	denied.RegisterMCP(server)
	client, serverT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := server.Connect(ctx, client, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	refusal := func(args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_events", Arguments: args})
		if err != nil || !res.IsError {
			t.Fatalf("denied list_events(%v) = %+v, %v; want a refusal", args, res, err)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	for _, args := range []map[string]any{{"startTime": "yesterday"}, {"limit": -1}, {"cursor": "zzz"},
		{"startTime": "yesterday", "eventTypes": []string{"not_a_type"}}} {
		args["serviceId"] = "web"
		if text := refusal(args); !strings.Contains(text, "forbidden") {
			t.Errorf("denied list_events(%v) = %q, want forbidden, not the argument", args, text)
		}
	}
	for _, service := range []string{"web", "no-such-service"} {
		if text := refusal(map[string]any{"serviceId": service, "eventTypes": []string{"not_a_type"}}); text != "received response code 400: event type is invalid" {
			t.Errorf("denied list_events of %s naming an unknown type = %q, want the type's refusal", service, text)
		}
	}
}

// TestGraphQLDatabaseEventsAuthorizesBeforeJudgingTimeBounds is the invariant
// through the databaseEvents field: a denied caller naming a bad after reads
// the authz refusal, not the bound's 400.
func TestGraphQLDatabaseEventsAuthorizesBeforeJudgingTimeBounds(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{}
	svc := newService(st, db)
	svc.Workspace = coretest.Members{"alice": {"tea-a"}, "mallory": {"tea-m"}}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	do := func(subject, args string) []gqlerrors.FormattedError {
		t.Helper()
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       orderCtx(subject),
			RequestString: `{ databaseEvents(databaseId: "` + db.Name + `"` + args + `) { hasMore } }`,
		})
		return res.Errors
	}

	errs := do("mallory", `, after: "yesterday"`)
	if len(errs) == 0 {
		t.Fatal("denied databaseEvents(bad after): want an error, got none")
	}
	if msg := errs[0].Message; !strings.Contains(msg, "forbidden") {
		t.Errorf("denied databaseEvents(bad after) error = %q, want it to name forbidden, not the argument", msg)
	}
	// Control: the same caller with valid arguments is still refused.
	errs = do("mallory", "")
	if len(errs) == 0 || !strings.Contains(errs[0].Message, "forbidden") {
		t.Errorf("denied valid databaseEvents = %+v, want a forbidden error", errs)
	}
	// Control: an authorized caller still reads the bound's 400.
	errs = do("alice", `, after: "yesterday"`)
	if len(errs) == 0 || !strings.Contains(errs[0].Message, "after") {
		t.Errorf("authorized databaseEvents(bad after) = %+v, want the bound's 400", errs)
	}
}
