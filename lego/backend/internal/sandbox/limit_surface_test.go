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
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the pagination limit contract of sandbox
// executions, groups, images, and snapshots across GraphQL and MCP (matching
// REST's OpenAPI limitParam 1..100 check): omitted keeps the default page,
// valid 1..100 pages as asked, and out-of-range values (<= 0 or > 100) fail
// with ErrBadRequest (and CodeInvalidLimit on groups, images, and snapshots).

func seedThreeExecutions(f *connectFixture) {
	rows := []store.SandboxExecution{}
	for _, id := range []string{"exe-1", "exe-2", "exe-3"} {
		rows = append(rows, store.SandboxExecution{
			ID: id, WorkspaceID: "tea-a", SandboxID: "os-1",
			Type: "runs", Operation: "sync", Subject: "id-a",
			StartedAt: time.Now().UTC().Truncate(time.Second),
		})
	}
	f.svc.Executions = &fakeExecutions{rows: rows}
}

func countRESTExecutions(t *testing.T, f *connectFixture, query string) int {
	t.Helper()
	var out []ExecutionEnvelope
	if code := getJSON(t, f.api.URL+"/v1/sandboxes/os-1/execs"+query, &out); code != 200 {
		t.Fatalf("GET execs%s: status %d (%v)", query, code, out)
	}
	return len(out)
}

func countGraphQLExecutions(t *testing.T, f *connectFixture, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
		RequestString: `{ sandboxExecutions(id: "os-1"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	execs, ok := res.Data.(map[string]any)["sandboxExecutions"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(execs)
}

func countMCPExecutions(t *testing.T, f *connectFixture, args map[string]any) int {
	t.Helper()
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	f.svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandbox_executions", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_sandbox_executions(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out listExecutionsResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_sandbox_executions(%v): %v", args, err)
	}
	return len(out.Executions)
}

func TestOutOfRangeExecutionLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	f := newConnectFixture(t, "id-a", nil)
	seedThreeExecutions(f)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	f.svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	for _, bad := range []int{-5, -1, 0, 101, 500} {
		wantMsg := sandboxListLimitRefusal(bad)
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ sandboxExecutions(id: "os-1", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, wantMsg) {
			t.Errorf("GraphQL sandboxExecutions limit=%d errors = %v, want %q", bad, res.Errors, wantMsg)
		}

		mcpRes, err := client.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_sandbox_executions",
			Arguments: map[string]any{"id": "os-1", "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP list_sandbox_executions limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(mcpRes.Content)
		if !mcpRes.IsError || !strings.Contains(string(raw), wantMsg) {
			t.Errorf("MCP list_sandbox_executions limit=%d isErr=%v content=%s, want %q", bad, mcpRes.IsError, raw, wantMsg)
		}
	}

	if got := countGraphQLExecutions(t, f, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d executions, want 1", got)
	}
	if got := countMCPExecutions(t, f, map[string]any{"id": "os-1", "limit": 1}); got != 1 {
		t.Errorf("MCP limit 1 returned %d executions, want 1", got)
	}
	if got := countGraphQLExecutions(t, f, `, limit: 100`); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d executions, want 3", got)
	}
	if got := countMCPExecutions(t, f, map[string]any{"id": "os-1", "limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d executions, want 3", got)
	}
}

func TestOmittedExecutionLimitKeepsTheDefaultPage(t *testing.T) {
	f := newConnectFixture(t, "id-a", nil)
	seedThreeExecutions(f)
	if got := countRESTExecutions(t, f, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d executions, want all 3 in the default page", got)
	}
	if got := countGraphQLExecutions(t, f, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d executions, want all 3 in the default page", got)
	}
	if got := countMCPExecutions(t, f, map[string]any{"id": "os-1"}); got != 3 {
		t.Errorf("MCP omitted limit returned %d executions, want all 3 in the default page", got)
	}
}

// limit_surface_groups_test.go pins the same explicit-zero contract for the
// sandbox group list: its GraphQL and MCP adapters used the same
// presence-blind reads and disagreed with REST's `?limit=0` on the same
// input. The group verb pages in memory, so the fake store answers every row
// and the page sizes under test are the adapters'.

func groupLimitService() *Service {
	return &Service{
		Base: &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Groups: &fakeGroupStore{groups: map[string]store.SandboxGroup{
			"sbg-1": {ID: "sbg-1", WorkspaceID: "tea-a", Name: "one", ConcurrencyLimit: 2},
			"sbg-2": {ID: "sbg-2", WorkspaceID: "tea-a", Name: "two", ConcurrencyLimit: 2},
			"sbg-3": {ID: "sbg-3", WorkspaceID: "tea-a", Name: "three", ConcurrencyLimit: 2},
		}},
	}
}

func countRESTGroups(t *testing.T, svc *Service, query string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/sandbox-groups?ownerId=tea-a"+query, nil).WithContext(identityCtx("id-a"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET groups%s: status %d (%s)", query, rec.Code, rec.Body.String())
	}
	var page []GroupEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode groups%s: %v (%s)", query, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLGroups(t *testing.T, svc *Service, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
		RequestString: `{ sandboxGroups` + limitClause + ` { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	groups, ok := res.Data.(map[string]any)["sandboxGroups"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(groups)
}

func countMCPGroups(t *testing.T, svc *Service, args map[string]any) int {
	t.Helper()
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandbox_groups", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_sandbox_groups(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out listGroupsResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_sandbox_groups(%v): %v", args, err)
	}
	return len(out.SandboxGroups)
}

type fakeImageLimitStore struct {
	ImageStore
	rows []store.SandboxBuild
}

func (f fakeImageLimitStore) SandboxBuilds(_ context.Context, _, _, _ string, _ []string) ([]store.SandboxBuild, error) {
	return f.rows, nil
}

type fakeSnapshotLimitStore struct {
	SnapshotStore
	rows []store.SandboxSnapshot
}

func (f fakeSnapshotLimitStore) SandboxSnapshots(_ context.Context, _, _, _ string, _ []string, _ time.Time) ([]store.SandboxSnapshot, error) {
	return f.rows, nil
}

func TestOutOfRangeGroupImageSnapshotLimitsRejectedOnGraphQLAndMCP(t *testing.T) {
	const groupID = "sbg-00000000000000000001"
	svc := groupLimitService()
	svc.Groups.(*fakeGroupStore).groups[groupID] = store.SandboxGroup{ID: groupID, WorkspaceID: "tea-a", Name: "images-group", ConcurrencyLimit: 2}
	now := time.Now().UTC().Truncate(time.Second)
	svc.Images = &Images{Store: fakeImageLimitStore{rows: []store.SandboxBuild{
		{ID: "sbb-1", WorkspaceID: "tea-a", SandboxGroupID: groupID, Name: "img-a", Status: store.SandboxBuildSucceeded, CreatedAt: now},
		{ID: "sbb-2", WorkspaceID: "tea-a", SandboxGroupID: groupID, Name: "img-b", Status: store.SandboxBuildSucceeded, CreatedAt: now},
		{ID: "sbb-3", WorkspaceID: "tea-a", SandboxGroupID: groupID, Name: "img-c", Status: store.SandboxBuildSucceeded, CreatedAt: now},
	}}}
	svc.Snapshots = &Snapshots{Store: fakeSnapshotLimitStore{rows: []store.SandboxSnapshot{
		{ID: "snp-1", WorkspaceID: "tea-a", SandboxGroupID: groupID, SourceSandboxID: "sbx-1", Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(DefaultPlan), RequestedAt: now},
		{ID: "snp-2", WorkspaceID: "tea-a", SandboxGroupID: groupID, SourceSandboxID: "sbx-1", Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(DefaultPlan), RequestedAt: now},
		{ID: "snp-3", WorkspaceID: "tea-a", SandboxGroupID: groupID, SourceSandboxID: "sbx-1", Kind: store.SandboxSnapshotFilesystem, Status: store.SandboxSnapshotAvailable, Plan: string(DefaultPlan), RequestedAt: now},
	}}}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	for _, bad := range []int{-5, -1, 0, 101, 500} {
		for _, tc := range []struct {
			name    string
			gql     string
			tool    string
			args    map[string]any
			wantMsg string
		}{
			{
				name:    "groups",
				wantMsg: sandboxListLimitRefusal(bad),
				gql:     fmt.Sprintf(`{ sandboxGroups(limit: %d) { id } }`, bad),
				tool:    "list_sandbox_groups",
				args:    map[string]any{"limit": bad},
			},
			{
				name:    "images",
				wantMsg: fmt.Sprintf(`invalid limit "%d": must be between 1 and 100`, bad),
				gql:     fmt.Sprintf(`{ sandboxImages(sandboxGroupId: %q, limit: %d) { id } }`, groupID, bad),
				tool:    "list_sandbox_images",
				args:    map[string]any{"sandboxGroupId": groupID, "limit": bad},
			},
			{
				name:    "snapshots",
				wantMsg: fmt.Sprintf(`invalid limit "%d": must be between 1 and 100`, bad),
				gql:     fmt.Sprintf(`{ sandboxSnapshots(sandboxGroupId: %q, limit: %d) { id } }`, groupID, bad),
				tool:    "list_sandbox_snapshots",
				args:    map[string]any{"sandboxGroupId": groupID, "limit": bad},
			},
		} {
			wantMsg := tc.wantMsg
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, wantMsg) {
				t.Errorf("GraphQL %s limit=%d errors = %v, want %q", tc.name, bad, res.Errors, wantMsg)
			} else if ext := res.Errors[0].Extensions; ext == nil || ext["code"] != CodeInvalidLimit {
				t.Errorf("GraphQL %s limit=%d extensions = %v, want code=%q", tc.name, bad, ext, CodeInvalidLimit)
			}

			mcpRes, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("MCP %s limit=%d transport err: %v", tc.tool, bad, err)
			}
			raw, _ := json.Marshal(mcpRes.Content)
			gotText := string(raw)
			quoted, _ := json.Marshal(wantMsg) // the content is JSON, so its quotes are escaped
			if !mcpRes.IsError || !strings.Contains(gotText, string(quoted[1:len(quoted)-1])) || !strings.Contains(gotText, CodeInvalidLimit) {
				t.Errorf("MCP %s limit=%d isErr=%v content=%s, want %q + %q", tc.tool, bad, mcpRes.IsError, raw, CodeInvalidLimit, wantMsg)
			}
		}
	}

	// Valid limits 1, 100 and omitted keep working for groups, images, and snapshots.
	if got := countGraphQLGroups(t, svc, "(limit: 1)"); got != 1 {
		t.Errorf("GraphQL groups limit: 1 returned %d, want 1", got)
	}
	if got := countMCPGroups(t, svc, map[string]any{"limit": 1}); got != 1 {
		t.Errorf("MCP groups limit 1 returned %d, want 1", got)
	}
	for _, q := range []struct {
		field string
		query string
		want  int
	}{
		{"sandboxImages", fmt.Sprintf(`{ sandboxImages(sandboxGroupId: %q) { id } }`, groupID), 3},
		{"sandboxImages", fmt.Sprintf(`{ sandboxImages(sandboxGroupId: %q, limit: 1) { id } }`, groupID), 1},
		{"sandboxImages", fmt.Sprintf(`{ sandboxImages(sandboxGroupId: %q, limit: 100) { id } }`, groupID), 3},
		{"sandboxSnapshots", fmt.Sprintf(`{ sandboxSnapshots(sandboxGroupId: %q) { id } }`, groupID), 3},
		{"sandboxSnapshots", fmt.Sprintf(`{ sandboxSnapshots(sandboxGroupId: %q, limit: 1) { id } }`, groupID), 1},
		{"sandboxSnapshots", fmt.Sprintf(`{ sandboxSnapshots(sandboxGroupId: %q, limit: 100) { id } }`, groupID), 3},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q.query})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", q.query, res.Errors)
		}
		if got := len(res.Data.(map[string]any)[q.field].([]any)); got != q.want {
			t.Errorf("GraphQL %s = %d, want %d", q.query, got, q.want)
		}
	}
	for _, tc := range []struct {
		tool string
		args map[string]any
		want int
	}{
		{"list_sandbox_images", map[string]any{"sandboxGroupId": groupID}, 3},
		{"list_sandbox_images", map[string]any{"sandboxGroupId": groupID, "limit": 1}, 1},
		{"list_sandbox_images", map[string]any{"sandboxGroupId": groupID, "limit": 100}, 3},
		{"list_sandbox_snapshots", map[string]any{"sandboxGroupId": groupID}, 3},
		{"list_sandbox_snapshots", map[string]any{"sandboxGroupId": groupID, "limit": 1}, 1},
		{"list_sandbox_snapshots", map[string]any{"sandboxGroupId": groupID, "limit": 100}, 3},
	} {
		mcpRes, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil || mcpRes.IsError {
			t.Fatalf("MCP %s(%v): %v isErr=%v", tc.tool, tc.args, err, mcpRes != nil && mcpRes.IsError)
		}
		payload, _ := json.Marshal(mcpRes.StructuredContent)
		if tc.tool == "list_sandbox_images" {
			var out listImagesResult
			if err := json.Unmarshal(payload, &out); err != nil {
				t.Fatalf("decode %s: %v", tc.tool, err)
			}
			if len(out.SandboxImages) != tc.want {
				t.Errorf("MCP %s(%v) = %d, want %d", tc.tool, tc.args, len(out.SandboxImages), tc.want)
			}
		} else {
			var out listSnapshotsResult
			if err := json.Unmarshal(payload, &out); err != nil {
				t.Fatalf("decode %s: %v", tc.tool, err)
			}
			if len(out.SandboxSnapshots) != tc.want {
				t.Errorf("MCP %s(%v) = %d, want %d", tc.tool, tc.args, len(out.SandboxSnapshots), tc.want)
			}
		}
	}
}

func TestOmittedGroupLimitKeepsTheDefaultPage(t *testing.T) {
	svc := groupLimitService()
	if got := countRESTGroups(t, svc, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d groups, want all 3 in the default page", got)
	}
	if got := countGraphQLGroups(t, svc, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d groups, want all 3 in the default page", got)
	}
	if got := countMCPGroups(t, svc, map[string]any{}); got != 3 {
		t.Errorf("MCP omitted limit returned %d groups, want all 3 in the default page", got)
	}
}

// TestSpawnSandboxArgumentsStateTheirLimits holds the literal numbers in
// spawn_sandbox's argument descriptions to the constants its validation
// enforces: an agent reads only the description (w34-routine/564).
func TestSpawnSandboxArgumentsStateTheirLimits(t *testing.T) {
	listed, err := mcpClient(t, &Service{}).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var schema struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	for _, tool := range listed.Tools {
		if tool.Name != "spawn_sandbox" {
			continue
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
	}
	for argument, stated := range map[string][]string{
		"timeoutSeconds":     {"0 for no timeout", fmt.Sprintf("%d to %d", minSandboxTimeout, maxSandboxTimeout), fmt.Sprintf("Default %d", defaultSandboxTimeout)},
		"idleTimeoutSeconds": {"0 to never suspend", fmt.Sprintf("%d to %d", minIdleTimeout, maxIdleTimeout), fmt.Sprintf("Default %d", defaultIdleTimeout)},
		"plan":               append(planNames(), "Default "+string(DefaultPlan)),
		"name":               {fmt.Sprintf("at most %d characters", maxSandboxName), "Names are not unique"},
		"env":                {fmt.Sprintf("at most %d,", maxSandboxEnvVars), fmt.Sprintf("%d KB", maxSandboxEnvBytes/1024)},
		"exposedPorts":       {fmt.Sprintf("at most %d,", MaxExposedPorts)},
		"region":             {"has no effect"},
		"template":           {"default base"},
	} {
		description := schema.Properties[argument].Description
		for _, want := range stated {
			if !strings.Contains(description, want) {
				t.Errorf("spawn_sandbox %s = %q, want it to state %q", argument, description, want)
			}
		}
	}
}

// sandboxListLimitRefusal is what Render's sandbox, execution and group lists
// answer a limit n outside 1 to 100 with (read live 2026-12-23, w6/361): a
// zero in their own words, anything else as every list does.
func sandboxListLimitRefusal(n int) string {
	if n == 0 {
		return "invalid limit: must be at least 1"
	}
	return coretest.LimitRefusal(n)
}
