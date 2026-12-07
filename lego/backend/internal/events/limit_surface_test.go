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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the explicit-zero limit contract of the service
// event list on all three surfaces. An omitted limit keeps the default page,
// but an explicit limit=0 is a degenerate page size and floors at one item
// everywhere — REST's `?limit=0` through core.PageParams.
//
// The GraphQL and MCP adapters used to be presence-blind: filterFromArgs and
// the tool handlers passed a bare int into FilterOf, whose pageLimit reads 0
// as absent and answered the default page, disagreeing with filterFromQuery
// on the same input despite its comment claiming the twins cannot page
// differently.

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
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_service_events", Arguments: args})
	if err != nil || result.IsError {
		t.Fatalf("list_service_events(%v): %v isErr=%v", args, err, result != nil && result.IsError)
	}
	var out listServiceEventsResult
	payload, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_service_events(%v): %v", args, err)
	}
	return len(out.Events)
}

func TestExplicitZeroLimitAgreesOnEverySurface(t *testing.T) {
	ctx := limitCtx()
	if got := countRESTEvents(t, limitFixture(), ctx, "/v1/services/web/events?limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d events, want the 1-item floor", got)
	}
	if got := countGraphQLEvents(t, limitFixture(), ctx, `, limit: 0`); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d events, want the 1-item floor", got)
	}
	if got := countMCPEvents(t, limitFixture(), ctx, map[string]any{"serviceId": "web", "limit": 0}); got != 1 {
		t.Errorf("MCP limit 0 returned %d events, want the 1-item floor", got)
	}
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
