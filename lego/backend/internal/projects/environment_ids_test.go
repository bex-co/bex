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

package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// inlineEnvStore is a fake ProjectStore that mints distinct project/environment
// ids, supports RunGroupingTx (for CreateWithEnvironments), and lists each
// project's environments via ListEnvironmentsForProjects.
type inlineEnvStore struct {
	*fakeProjectStore
	nextProj int
	envs     []store.Environment
}

func (s *inlineEnvStore) CreateProject(_ context.Context, tenantID, name string) (store.Project, error) {
	for _, existing := range s.projects {
		if existing.TenantID == tenantID && existing.Name == name {
			return store.Project{}, fmt.Errorf("project: %w", store.ErrConflict)
		}
	}
	s.nextProj++
	now := time.Date(2026, 12, 6, 12, 0, s.nextProj, 0, time.UTC)
	p := store.Project{ID: fmt.Sprintf("prj-inline-%d", s.nextProj), TenantID: tenantID, Name: name, CreatedAt: now, UpdatedAt: now}
	s.projects[p.ID] = p
	return p, nil
}

func (s *inlineEnvStore) ListEnvironmentsForProjects(_ context.Context, projectIDs []string) ([]store.Environment, error) {
	var out []store.Environment
	for _, e := range s.envs {
		if slices.Contains(projectIDs, e.ProjectID) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *inlineEnvStore) RunGroupingTx(_ context.Context, fn func(store.GroupingStore) error) error {
	return fn(inlineEnvGroupingStore{s})
}

type inlineEnvGroupingStore struct{ s *inlineEnvStore }

func (g inlineEnvGroupingStore) ListProjects(ctx context.Context, tenantID string) ([]store.Project, error) {
	return g.s.ListProjects(ctx, tenantID)
}

func (g inlineEnvGroupingStore) CreateProject(ctx context.Context, tenantID, name string) (store.Project, error) {
	return g.s.CreateProject(ctx, tenantID, name)
}

func (g inlineEnvGroupingStore) ListEnvironments(_ context.Context, projectID string) ([]store.Environment, error) {
	return g.s.ListEnvironmentsForProjects(context.Background(), []string{projectID})
}

func (g inlineEnvGroupingStore) CreateEnvironment(_ context.Context, projectID, tenantID, name string) (store.Environment, error) {
	e := store.Environment{
		ID:        ids.EnvironmentStorageID(ids.New(ids.Environment)),
		ProjectID: projectID,
		TenantID:  tenantID,
		Name:      name,
	}
	g.s.envs = append(g.s.envs, e)
	return e, nil
}

func (inlineEnvGroupingStore) SetEnvironmentACL(context.Context, string, string, bool, []core.IPAllowListEntry) error {
	return nil
}

func (inlineEnvGroupingStore) UpdateEnvironmentACL(context.Context, string, store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	return store.Environment{}, store.Environment{}, nil
}

func (inlineEnvGroupingStore) WorkspacePlan(context.Context, string) (string, error) { return "", nil }

func (g inlineEnvGroupingStore) CountWorkspaceGroupings(ctx context.Context, tenantID string) (int, int, error) {
	ps, err := g.s.ListProjects(ctx, tenantID)
	return len(ps), len(g.s.envs), err
}

// w31/058: ProjectView.EnvironmentIDs is populated uniformly so REST, GraphQL,
// and MCP (create_project, get_project, list_projects, update_project) all
// return identical non-null environmentIds arrays, including the inline
// environment created by create_project(environmentName).
func TestProjectEnvironmentIDsConsistentAcrossRESTGraphQLAndMCP(t *testing.T) {
	legacy := store.Project{ID: "prj-legacy", TenantID: "tea-1", Name: "no-env"}
	st := &inlineEnvStore{fakeProjectStore: newFakeProjectStore(legacy)}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	ctx := core.WithWorkspace(ctxAs("user-a"), "tea-1")
	client := newMCPClient(t, ctx, svc)

	callMCP := func(name string, args map[string]any) (ProjectView, map[string]json.RawMessage) {
		t.Helper()
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("MCP %s(%v): err=%v res=%+v", name, args, err, res)
		}
		rawBytes, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structuredContent: %v", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rawBytes, &raw); err != nil {
			t.Fatalf("decode raw %s: %v", name, err)
		}
		var view ProjectView
		if err := json.Unmarshal(rawBytes, &view); err != nil {
			t.Fatalf("decode view %s: %v", name, err)
		}
		return view, raw
	}

	restGet := func(id string) renderProject {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/projects/"+id, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/projects/%s = %d: %s", id, rec.Code, rec.Body.String())
		}
		return decodeRenderProject(t, rec.Body.Bytes())
	}

	execGQL := func(query string, vars map[string]any) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, VariableValues: vars, Context: ctx})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", query, res.Errors)
		}
		data, _ := res.Data.(map[string]any)
		return data
	}

	// 1. MCP create_project with environmentName returns the new evm- id directly.
	created, rawCreated := callMCP("create_project", map[string]any{"name": "with-env", "environmentName": "dev"})
	if len(created.EnvironmentIDs) != 1 || created.EnvironmentIDs[0] != ids.EnvironmentPublicID(st.envs[0].ID) {
		t.Fatalf("create_project(environmentName) environmentIds = %v, want [%s]", created.EnvironmentIDs, ids.EnvironmentPublicID(st.envs[0].ID))
	}
	if _, hasKey := rawCreated["environmentIds"]; !hasKey {
		t.Fatalf("create_project omitted environmentIds key: %v", rawCreated)
	}

	// 2. Each create surface rejects a project lacking a first environment.
	for _, body := range []string{
		`{"name":"rejected","ownerId":"tea-1"}`,
		`{"name":"rejected","ownerId":"tea-1","environments":[]}`,
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body))
		mux.ServeHTTP(rec, req.WithContext(ctx))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "environments") {
			t.Fatalf("REST create %s returned %d: %s", body, rec.Code, rec.Body.String())
		}
	}
	for _, args := range []string{"", ", environments: []"} {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: `mutation {
			createProject(ownerId: "tea-1", name: "rejected"` + args + `) { id }
		}`, Context: ctx})
		if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, "environments") {
			t.Fatalf("GraphQL create with args %q returned %+v", args, res)
		}
	}
	for _, tc := range []struct {
		args  map[string]any
		field string
	}{
		{map[string]any{"name": "rejected"}, "environmentName"},
		{map[string]any{"name": "rejected", "environmentName": ""}, "environmentName: must not be blank"},
	} {
		res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "create_project", Arguments: tc.args})
		if err == nil && (res == nil || !res.IsError) {
			t.Fatalf("MCP create with args %v returned %+v", tc.args, res)
		}
		message := fmt.Sprint(err)
		if err == nil {
			body, marshalErr := json.Marshal(res.Content)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			message = string(body)
		}
		if !strings.Contains(message, tc.field) {
			t.Fatalf("MCP create with args %v did not name %q: %s", tc.args, tc.field, message)
		}
	}
	if len(st.projects) != 2 {
		t.Fatalf("rejected creates changed stored projects: %v", st.projects)
	}

	// A project created before the requirement remains visible.
	emptyProj, rawEmpty := callMCP("get_project", map[string]any{"id": legacy.ID})
	if string(rawEmpty["environmentIds"]) != "[]" || len(emptyProj.EnvironmentIDs) != 0 {
		t.Fatalf("legacy project environmentIds = %s, want []", rawEmpty["environmentIds"])
	}

	// 3. MCP get_project and update_project match REST GET /v1/projects/{id}.
	restWithEnv := restGet(created.ID)
	gotMCP, _ := callMCP("get_project", map[string]any{"id": created.ID})
	if !slices.Equal(gotMCP.EnvironmentIDs, restWithEnv.EnvironmentIDs) {
		t.Fatalf("MCP get_project environmentIds = %v, REST = %v", gotMCP.EnvironmentIDs, restWithEnv.EnvironmentIDs)
	}
	updatedMCP, _ := callMCP("update_project", map[string]any{"id": created.ID, "name": "with-env-renamed"})
	if !slices.Equal(updatedMCP.EnvironmentIDs, restWithEnv.EnvironmentIDs) {
		t.Fatalf("MCP update_project environmentIds = %v, REST = %v", updatedMCP.EnvironmentIDs, restWithEnv.EnvironmentIDs)
	}

	// 4. MCP list_projects includes environmentIds for every project.
	listRes, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects"})
	if err != nil || listRes.IsError {
		t.Fatalf("list_projects: err=%v res=%+v", err, listRes)
	}
	tc, ok := listRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("list_projects content = %#v", listRes.Content)
	}
	var listed []ProjectView
	if err := json.Unmarshal([]byte(tc.Text), &listed); err != nil {
		t.Fatalf("decode list_projects: %v (text=%s)", err, tc.Text)
	}
	byID := map[string][]string{}
	for _, p := range listed {
		byID[p.ID] = p.EnvironmentIDs
	}
	if !slices.Equal(byID[created.ID], restWithEnv.EnvironmentIDs) || byID[emptyProj.ID] == nil || len(byID[emptyProj.ID]) != 0 {
		t.Fatalf("list_projects environmentIds = %#v, want %s=%v and %s=[]", byID, created.ID, restWithEnv.EnvironmentIDs, emptyProj.ID)
	}

	// 5. GraphQL createProject, project, projects, and renameProject all return environmentIds.
	gqlCreated := execGQL(
		`mutation { createProject(ownerId: "tea-1", name: "gql-proj", environments: [{name: "prod"}]) { id environmentIds } }`,
		nil,
	)["createProject"].(map[string]any)
	gqlID := gqlCreated["id"].(string)
	gqlEnvIDs := toStringSlice(t, gqlCreated["environmentIds"])
	restGQL := restGet(gqlID)
	if !slices.Equal(gqlEnvIDs, restGQL.EnvironmentIDs) || len(gqlEnvIDs) != 1 {
		t.Fatalf("GraphQL createProject environmentIds = %v, REST = %v", gqlEnvIDs, restGQL.EnvironmentIDs)
	}

	gqlGot := execGQL(
		`query($id: String!) { project(id: $id) { id environmentIds } }`,
		map[string]any{"id": gqlID},
	)["project"].(map[string]any)
	if got := toStringSlice(t, gqlGot["environmentIds"]); !slices.Equal(got, restGQL.EnvironmentIDs) {
		t.Fatalf("GraphQL project environmentIds = %v, REST = %v", got, restGQL.EnvironmentIDs)
	}

	gqlEmpty := execGQL(
		`query($id: String!) { project(id: $id) { id environmentIds } }`,
		map[string]any{"id": emptyProj.ID},
	)["project"].(map[string]any)
	if got := toStringSlice(t, gqlEmpty["environmentIds"]); len(got) != 0 {
		t.Fatalf("GraphQL empty project environmentIds = %v, want []", got)
	}

	gqlListed := execGQL(
		`query { projects(ownerId: "tea-1") { id environmentIds } }`,
		nil,
	)["projects"].([]any)
	gqlByID := map[string][]string{}
	for _, item := range gqlListed {
		m := item.(map[string]any)
		gqlByID[m["id"].(string)] = toStringSlice(t, m["environmentIds"])
	}
	if !slices.Equal(gqlByID[gqlID], restGQL.EnvironmentIDs) || !slices.Equal(gqlByID[created.ID], restWithEnv.EnvironmentIDs) {
		t.Fatalf("GraphQL projects environmentIds = %#v", gqlByID)
	}
}

func toStringSlice(t *testing.T, v any) []string {
	t.Helper()
	raw, ok := v.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T (%#v)", v, v)
	}
	out := make([]string, len(raw))
	for i, item := range raw {
		out[i] = item.(string)
	}
	return out
}
