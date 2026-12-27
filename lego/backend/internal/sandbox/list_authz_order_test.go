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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The sandbox list reads authorize before judging the limit, like the sibling
// lists (jobs, events, deploys): an unauthorized caller naming limit=0 reads
// the authz refusal, never the limit's 400. REST is lenient-first
// (PageParams clamps) and already refuses first; GraphQL and MCP judged the
// limit before the service verb authorized.

const sandboxListGroupID = "sbg-00000000000000000010"

func groupImageSnapshotLimitService() *Service {
	svc := groupLimitService()
	svc.Groups.(*fakeGroupStore).groups[sandboxListGroupID] = store.SandboxGroup{
		ID: sandboxListGroupID, WorkspaceID: "tea-a", Name: "images-group", ConcurrencyLimit: 2,
	}
	now := time.Now().UTC().Truncate(time.Second)
	svc.Images = &Images{Store: fakeImageLimitStore{rows: []store.SandboxBuild{
		{ID: "sbb-1", WorkspaceID: "tea-a", SandboxGroupID: sandboxListGroupID, Name: "img-a", Status: store.SandboxBuildSucceeded, CreatedAt: now},
	}}}
	svc.Snapshots = &Snapshots{Store: fakeSnapshotLimitStore{rows: []store.SandboxSnapshot{
		{ID: "snp-1", WorkspaceID: "tea-a", SandboxGroupID: sandboxListGroupID, SourceSandboxID: "sbx-1", Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(DefaultPlan), RequestedAt: now},
	}}}
	return svc
}

func assertAuthzRefusal(t *testing.T, surface, text string) {
	t.Helper()
	if strings.Contains(text, "limit must be") {
		t.Errorf("%s: denied caller read the limit's 400 (%s), want the authz refusal", surface, text)
	}
	if !strings.Contains(strings.ToLower(text), "forbidden") && !strings.Contains(text, "FORBIDDEN") && !strings.Contains(strings.ToLower(text), "not found") {
		t.Errorf("%s: denied caller read %q, want an authz refusal (forbidden/not found)", surface, text)
	}
}

func TestSandboxListsAuthorizeBeforeJudgingLimit(t *testing.T) {
	svc := groupImageSnapshotLimitService()
	svc.Authz = denyAll{}
	execSvc := func() *Service {
		f := newConnectFixture(t, "id-a", nil)
		seedThreeExecutions(f)
		f.svc.Authz = denyAll{}
		return f.svc
	}()

	gqlSchema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := identityCtx("id-a")

	for _, tc := range []struct{ name, query string }{
		{"GraphQL sandboxGroups", `{ sandboxGroups(limit: 0) { id } }`},
		{"GraphQL sandboxImages", fmt.Sprintf(`{ sandboxImages(sandboxGroupId: %q, limit: 0) { id } }`, sandboxListGroupID)},
		{"GraphQL sandboxSnapshots", fmt.Sprintf(`{ sandboxSnapshots(sandboxGroupId: %q, limit: 0) { id } }`, sandboxListGroupID)},
	} {
		res := graphql.Do(graphql.Params{Schema: gqlSchema, Context: ctx, RequestString: tc.query})
		if len(res.Errors) == 0 {
			t.Errorf("%s: denied caller read data %v, want the authz refusal", tc.name, res.Data)
			continue
		}
		assertAuthzRefusal(t, tc.name, res.Errors[0].Message)
	}

	execSchema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: execSvc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	rows := &executionAuditRows{}
	execSvc.Audit = rows
	res := graphql.Do(graphql.Params{Schema: execSchema, Context: ctx, RequestString: `{ sandboxExecutions(id: "os-1", limit: 0) { id } }`})
	if len(res.Errors) == 0 {
		t.Errorf("GraphQL sandboxExecutions: denied caller read data %v, want the authz refusal", res.Data)
	} else {
		assertAuthzRefusal(t, "GraphQL sandboxExecutions", res.Errors[0].Message)
	}
	rows.mu.Lock()
	if len(rows.events) != 1 || rows.events[0].Verb != "sandbox.ListExecutions" || rows.events[0].Outcome != core.AuditDenied {
		t.Errorf("sandboxExecutions denied+bad-limit recorded %+v, want one denied sandbox.ListExecutions", rows.events)
	}
	rows.mu.Unlock()

	// MCP twins of the same reads.
	mcpCall := func(s *Service, name string, args map[string]any) string {
		t.Helper()
		server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
		s.RegisterMCP(server)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = client.Close() }()
		mcpRes, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s transport err: %v", name, err)
		}
		raw, _ := json.Marshal(mcpRes.Content)
		if !mcpRes.IsError {
			t.Errorf("MCP %s: denied caller read success (%s), want the authz refusal", name, raw)
		}
		return string(raw)
	}
	assertAuthzRefusal(t, "MCP list_sandbox_groups", mcpCall(svc, "list_sandbox_groups", map[string]any{"limit": 0}))
	assertAuthzRefusal(t, "MCP list_sandbox_images", mcpCall(svc, "list_sandbox_images", map[string]any{"sandboxGroupId": sandboxListGroupID, "limit": 0}))
	assertAuthzRefusal(t, "MCP list_sandbox_snapshots", mcpCall(svc, "list_sandbox_snapshots", map[string]any{"sandboxGroupId": sandboxListGroupID, "limit": 0}))
	assertAuthzRefusal(t, "MCP list_sandbox_executions", mcpCall(execSvc, "list_sandbox_executions", map[string]any{"id": "os-1", "limit": 0}))

	// The dashboard group-page fields judge a time argument in the adapter;
	// they resolve (and authorize) first too.
	for _, tc := range []struct{ name, query string }{
		{"GraphQL sandboxesForGroup", fmt.Sprintf(`{ sandboxesForGroup(input: {sandboxGroupId: %q, createdAfter: "garbage"}) { hasMore } }`, sandboxListGroupID)},
		{"GraphQL sandboxGroupRuns", fmt.Sprintf(`{ sandboxGroupRuns(sandboxGroupId: %q, endedAfter: "garbage") { total } }`, sandboxListGroupID)},
		{"GraphQL sandboxSnapshotsForGroup", fmt.Sprintf(`{ sandboxSnapshotsForGroup(input: {sandboxGroupId: %q, createdAfter: "garbage"}) { hasMore } }`, sandboxListGroupID)},
	} {
		res := graphql.Do(graphql.Params{Schema: gqlSchema, Context: ctx, RequestString: tc.query})
		if len(res.Errors) == 0 {
			t.Errorf("%s: denied caller read data %v, want the authz refusal", tc.name, res.Data)
			continue
		}
		assertAuthzRefusal(t, tc.name, res.Errors[0].Message)
		if strings.Contains(res.Errors[0].Message, "garbage") || strings.Contains(res.Errors[0].Message, "parsing time") {
			t.Errorf("%s: denied caller read the time argument's 400 (%s), want the authz refusal", tc.name, res.Errors[0].Message)
		}
	}
	res = graphql.Do(graphql.Params{Schema: execSchema, Context: ctx, RequestString: `{ sandboxEvents(sandboxId: "os-1", before: "garbage") { hasMore } }`})
	if len(res.Errors) == 0 {
		t.Errorf("GraphQL sandboxEvents: denied caller read data %v, want the authz refusal", res.Data)
	} else {
		assertAuthzRefusal(t, "GraphQL sandboxEvents", res.Errors[0].Message)
		if strings.Contains(res.Errors[0].Message, "garbage") || strings.Contains(res.Errors[0].Message, "parsing time") {
			t.Errorf("GraphQL sandboxEvents: denied caller read the time argument's 400 (%s), want the authz refusal", res.Errors[0].Message)
		}
	}

	// REST controls: lenient-first already, pinned as-is.
	restDenied := func(s *Service, path string) {
		t.Helper()
		mux := http.NewServeMux()
		s.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("REST %s: denied caller read status %d (%s), want 403", path, rec.Code, rec.Body.String())
		}
	}
	restDenied(svc, "/v1/sandbox-groups?ownerId=tea-a&limit=0")
	restDenied(svc, "/v1/sandbox-groups/"+sandboxListGroupID+"/builds?limit=0")
	restDenied(svc, "/v1/sandbox-groups/"+sandboxListGroupID+"/snapshots?ownerId=tea-a&limit=0")
	restDenied(execSvc, "/v1/sandboxes/os-1/execs?limit=0")

	// Authorized controls keep the limit's 400 (also pinned by
	// limit_surface_test.go; restated here so this cell's other half is
	// proved in one run).
	allowed := groupImageSnapshotLimitService()
	allowedSchema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: allowed.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res = graphql.Do(graphql.Params{Schema: allowedSchema, Context: ctx, RequestString: `{ sandboxGroups(limit: 0) { id } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "invalid limit: must be at least 1") {
		t.Errorf("authorized GraphQL sandboxGroups limit=0 errors = %v, want the limit's 400", res.Errors)
	}

	// Authorized caller on nonexistent group/sandbox IDs with malformed timestamps
	// still gets NOT_FOUND before timeArg runs across all four group-page queries.
	emptyOS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sandboxes" || r.URL.Path == "/v1/sandboxes" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[],"pagination":{"hasNextPage":false}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(emptyOS.Close)
	allowed.Client = NewClient(emptyOS.URL)
	allowedSchema, err = graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: allowed.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	const missingGroup = "sbg-00000000000000000000"
	const missingSandbox = "sbx-00000000000000000000"
	for _, tc := range []struct {
		name  string
		query string
	}{
		{"GraphQL sandboxesForGroup nonexistent", fmt.Sprintf(`{ sandboxesForGroup(input: {sandboxGroupId: %q, createdAfter: "not-a-date"}) { hasMore } }`, missingGroup)},
		{"GraphQL sandboxGroupRuns nonexistent", fmt.Sprintf(`{ sandboxGroupRuns(sandboxGroupId: %q, endedAfter: "not-a-date") { total } }`, missingGroup)},
		{"GraphQL sandboxSnapshotsForGroup nonexistent", fmt.Sprintf(`{ sandboxSnapshotsForGroup(input: {sandboxGroupId: %q, createdAfter: "not-a-date"}) { hasMore } }`, missingGroup)},
		{"GraphQL sandboxEvents nonexistent", fmt.Sprintf(`{ sandboxEvents(sandboxId: %q, before: "not-a-date") { hasMore } }`, missingSandbox)},
	} {
		res := graphql.Do(graphql.Params{Schema: allowedSchema, Context: ctx, RequestString: tc.query})
		if len(res.Errors) == 0 {
			t.Errorf("%s: got data %v, want NOT_FOUND", tc.name, res.Data)
			continue
		}
		msg := res.Errors[0].Message
		if strings.Contains(msg, "not-a-date") || strings.Contains(msg, "RFC3339") || !strings.Contains(strings.ToLower(msg), "not found") {
			t.Errorf("%s: got %q, want not-found before timestamp parsing", tc.name, msg)
		}
	}
}

type ownWorkspaceOnlyChecker struct{ workspace string }

func (c ownWorkspaceOnlyChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return object == core.WorkspaceObject(c.workspace), nil
}

// TestSandboxListAuthorizesBeforeJudgingFilters pins w34-routine/182:
// listFilteredRules (behind GET /v1/sandboxes, GraphQL Query.sandboxes, and
// MCP list_sandboxes) authorizes core.RelCanView under "sandbox.List" before
// parseStatusFilter, validateGroupID, or requireGroups so unauthorized callers
// receive 403 FORBIDDEN, and foreign ownerIds Render's 404 (w6/m1173), with a
// denied audit row, rather than a 400 naming a bad status or sandboxGroupId.
func TestSandboxListAuthorizesBeforeJudgingFilters(t *testing.T) {
	newSvc := func(authz core.Checker) (*Service, *executionAuditRows) {
		svc := groupImageSnapshotLimitService()
		rows := &executionAuditRows{}
		svc.Audit = rows
		svc.Authz = authz
		return svc, rows
	}
	assertDeniedListAudit := func(t *testing.T, rows *executionAuditRows, label string) {
		t.Helper()
		rows.mu.Lock()
		defer rows.mu.Unlock()
		if len(rows.events) != 1 || rows.events[0].Verb != "sandbox.List" || rows.events[0].Outcome != core.AuditDenied {
			t.Errorf("%s: audit events = %+v, want one denied sandbox.List row", label, rows.events)
		}
		rows.events = nil
	}

	ctx := identityCtx("id-a")

	t.Run("denied caller gets 403 and denied audit row across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, rows := newSvc(denyAll{})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
		if err != nil {
			t.Fatal(err)
		}

		// REST
		for _, path := range []string{
			"/v1/sandboxes?ownerId=tea-a&status=bogus",
			"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=not-a-group",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("REST %s: status=%d body=%s, want 403", path, rec.Code, rec.Body.String())
			}
			assertDeniedListAudit(t, rows, "REST "+path)
		}

		// GraphQL
		for _, tc := range []struct{ name, query string }{
			{"bad status", `{ sandboxes(ownerId: "tea-a", status: ["bogus"]) { id } }`},
			{"bad sandboxGroupId", `{ sandboxes(ownerId: "tea-a", sandboxGroupId: "not-a-group") { id } }`},
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.query})
			if len(res.Errors) == 0 {
				t.Errorf("GraphQL sandboxes (%s): got data %v, want FORBIDDEN", tc.name, res.Data)
				continue
			}
			assertAuthzRefusal(t, "GraphQL sandboxes "+tc.name, res.Errors[0].Message)
			assertDeniedListAudit(t, rows, "GraphQL sandboxes "+tc.name)
		}

		// MCP
		server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		for _, tc := range []struct {
			name string
			args map[string]any
		}{
			{"bad status", map[string]any{"status": []string{"bogus"}}},
			{"bad sandboxGroupId", map[string]any{"sandboxGroupId": "not-a-group"}},
		} {
			res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandboxes", Arguments: tc.args})
			if err != nil {
				t.Fatalf("MCP list_sandboxes (%s) transport err: %v", tc.name, err)
			}
			raw, _ := json.Marshal(res.Content)
			if !res.IsError {
				t.Errorf("MCP list_sandboxes (%s): got success %s, want FORBIDDEN", tc.name, raw)
				continue
			}
			assertAuthzRefusal(t, "MCP list_sandboxes "+tc.name, string(raw))
			assertDeniedListAudit(t, rows, "MCP list_sandboxes "+tc.name)
		}
	})

	t.Run("foreign ownerId reads not found before bad status or sandboxGroupId on REST and GraphQL", func(t *testing.T) {
		svc, rows := newSvc(ownWorkspaceOnlyChecker{workspace: "tea-a"})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range []string{
			"/v1/sandboxes?ownerId=tea-00000000000000000000&status=bogus",
			"/v1/sandboxes?ownerId=tea-00000000000000000000&sandboxGroupId=not-a-group",
		} {
			req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("REST %s: status=%d body=%s, want 404", path, rec.Code, rec.Body.String())
			}
			assertDeniedListAudit(t, rows, "REST foreign "+path)
		}

		for _, tc := range []struct{ name, query string }{
			{"bad status", `{ sandboxes(ownerId: "tea-00000000000000000000", status: ["bogus"]) { id } }`},
			{"bad sandboxGroupId", `{ sandboxes(ownerId: "tea-00000000000000000000", sandboxGroupId: "not-a-group") { id } }`},
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.query})
			if len(res.Errors) == 0 {
				t.Errorf("GraphQL foreign sandboxes (%s): got data %v, want NOT_FOUND", tc.name, res.Data)
				continue
			}
			if res.Errors[0].Message != "not found" {
				t.Errorf("GraphQL foreign sandboxes (%s) = %q, want not found", tc.name, res.Errors[0].Message)
			}
			assertDeniedListAudit(t, rows, "GraphQL foreign sandboxes "+tc.name)
		}
	})

	t.Run("authorized caller still receives filter 400 errors across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, _ := newSvc(ownWorkspaceOnlyChecker{workspace: "tea-a"})
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
		if err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct{ path, wantCode string }{
			{"/v1/sandboxes?ownerId=tea-a&status=bogus", "SANDBOX_STATUS_INVALID"},
			{"/v1/sandboxes?ownerId=tea-a&sandboxGroupId=not-a-group", CodeInvalidSandboxGroupID},
		} {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil).WithContext(ctx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Errorf("authorized REST %s: status=%d body=%s, want 400 with %s", tc.path, rec.Code, rec.Body.String(), tc.wantCode)
			}
		}

		for _, tc := range []struct{ query, wantCode string }{
			{`{ sandboxes(ownerId: "tea-a", status: ["bogus"]) { id } }`, "SANDBOX_STATUS_INVALID"},
			{`{ sandboxes(ownerId: "tea-a", sandboxGroupId: "not-a-group") { id } }`, CodeInvalidSandboxGroupID},
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.query})
			raw, _ := json.Marshal(res.Errors)
			if len(res.Errors) == 0 || !strings.Contains(string(raw), tc.wantCode) {
				t.Errorf("authorized GraphQL %s: errors=%s, want %s", tc.query, raw, tc.wantCode)
			}
		}

		server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		for _, tc := range []struct {
			args     map[string]any
			wantCode string
		}{
			{map[string]any{"status": []string{"bogus"}}, "SANDBOX_STATUS_INVALID"},
			{map[string]any{"sandboxGroupId": "not-a-group"}, CodeInvalidSandboxGroupID},
		} {
			res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandboxes", Arguments: tc.args})
			if err != nil {
				t.Fatalf("authorized MCP list_sandboxes %v transport err: %v", tc.args, err)
			}
			raw, _ := json.Marshal(res.Content)
			if !res.IsError || !strings.Contains(string(raw), tc.wantCode) {
				t.Errorf("authorized MCP list_sandboxes %v: isErr=%v content=%s, want %s", tc.args, res.IsError, raw, tc.wantCode)
			}
		}
	})
}
