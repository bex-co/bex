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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the limit contract of the service event list on
// all three surfaces. An omitted limit keeps the default page, an explicit
// zero reads the first 1000 (core.ZeroFirstThousand, w6/m1164), and any other one outside
// Render's limitParam (1-100) is refused everywhere, as REST's request gate
// refuses `?limit=-1` (w2/m1008). GraphQL and MCP used to floor 0 at one item
// and clamp 101 to 100.

// pagingFakeStore is the shared fake with the production store's limit
// behavior: the verb pushes Filter.Limit down to the store, and the store
// answers at most that many rows (mapping a non-positive limit to the
// default page, as PGStore.ListServiceEvents does). The shared fake answers
// every row regardless, which would hide the page sizes under test.
type pagingFakeStore struct {
	fakeStore
}

func (f *pagingFakeStore) ListServiceEvents(ctx context.Context, appID, ownerWorkspace string, fil store.ServiceEventFilter) ([]store.ServiceEventRow, error) {
	rows, err := f.fakeStore.ListServiceEvents(ctx, appID, ownerWorkspace, fil)
	if err != nil {
		return nil, err
	}
	limit := fil.Limit
	if limit < 1 {
		limit = core.DefaultPageLimit
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func limitFixture() *Service {
	rows := []store.ServiceEventRow{
		{Key: "dep-a:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-a", Status: store.DeployLive},
		{Key: "dep-b:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-b", Status: store.DeployLive},
		{Key: "dep-c:ended", At: now, Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, DeployID: "dep-c", Status: store.DeployLive},
	}
	return newService(&pagingFakeStore{fakeStore{rows: rows}}, sampleApp("web", "srv-1", "tea-a"))
}

func limitCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "kratos-alice", Method: "session", Human: true})
}

func countRESTEvents(t *testing.T, svc *Service, ctx context.Context, path string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d (%s)", path, rec.Code, rec.Body.String())
	}
	var page []eventWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode %s: %v (%s)", path, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLEvents(t *testing.T, svc *Service, ctx context.Context, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ serviceEvents(serviceId: "web"` + limitClause + `) { cursor } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	events, ok := res.Data.(map[string]any)["serviceEvents"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(events)
}

func countMCPEvents(t *testing.T, svc *Service, ctx context.Context, args map[string]any) int {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_events", Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("list_events(%v): %v isErr=%v", args, err, result != nil && result.IsError)
	}
	// list_events answers Render's text: the event array, then its cursor.
	var out []renderEvent
	if err := json.NewDecoder(strings.NewReader(result.Content[0].(*mcp.TextContent).Text)).Decode(&out); err != nil {
		t.Fatalf("decode list_events(%v): %v", args, err)
	}
	return len(out)
}

func TestOutOfRangeLimitIsRefusedOnEverySurface(t *testing.T) {
	ctx := limitCtx()
	for _, limit := range []int{-1, 101} {
		n := strconv.Itoa(limit)
		want := "bad request: " + coretest.LimitRefusal(limit)
		mux := http.NewServeMux()
		limitFixture().RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/events?limit="+n, nil).WithContext(ctx))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("REST ?limit=%d = %d %s, want 400 %q", limit, rec.Code, rec.Body, want)
		}
		if got := graphQLEventsError(t, limitFixture(), ctx, `, limit: `+n); got != want {
			t.Errorf("GraphQL limit: %d = %q, want %q", limit, got, want)
		}
		// list_events relays the sentence as Render's tool does (w6/453).
		relayed := "received response code 400: " + coretest.LimitRefusal(limit)
		if got := mcpEventsError(t, limitFixture(), ctx, "list_events", map[string]any{"serviceId": "web", "limit": limit}); got != relayed {
			t.Errorf("MCP list_events limit %d = %q, want %q", limit, got, relayed)
		}
	}
	// Both ends of the range are served.
	if got := countGraphQLEvents(t, limitFixture(), ctx, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d events, want 1", got)
	}
	if got := countMCPEvents(t, limitFixture(), ctx, map[string]any{"serviceId": "web", "limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d events, want all 3", got)
	}
	// A zero reads every event up to the first 1000, as REST does.
	if got := countGraphQLEvents(t, limitFixture(), ctx, `, limit: 0`); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d events, want all 3", got)
	}
	if got := countMCPEvents(t, limitFixture(), ctx, map[string]any{"serviceId": "web", "limit": 0}); got != 3 {
		t.Errorf("MCP limit 0 returned %d events, want all 3", got)
	}
}

// graphQLEventsError is serviceEvents' one error for args, "" when it has none.
func graphQLEventsError(t *testing.T, svc *Service, ctx context.Context, args string) string {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ serviceEvents(serviceId: "web"` + args + `) { cursor } }`})
	if len(res.Errors) != 1 {
		return fmt.Sprintf("%d errors: %v", len(res.Errors), res.Errors)
	}
	return res.Errors[0].Message
}

// mcpEventsError is tool's refusal for args, or what it answered instead.
func mcpEventsError(t *testing.T, svc *Service, ctx context.Context, tool string, args map[string]any) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "events", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "events", Version: "0"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "protocol error: " + err.Error()
	}
	text := ""
	for _, c := range result.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	if !result.IsError {
		return "no error: " + text
	}
	return text
}

func TestOmittedLimitKeepsTheDefaultPage(t *testing.T) {
	ctx := limitCtx()
	if got := countRESTEvents(t, limitFixture(), ctx, "/v1/services/web/events"); got != 3 {
		t.Errorf("REST omitted limit returned %d events, want all 3 in the default page", got)
	}
	if got := countGraphQLEvents(t, limitFixture(), ctx, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d events, want all 3 in the default page", got)
	}
	if got := countMCPEvents(t, limitFixture(), ctx, map[string]any{"serviceId": "web"}); got != 3 {
		t.Errorf("MCP omitted limit returned %d events, want all 3 in the default page", got)
	}
}
