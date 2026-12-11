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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// environment_audit_test.go pins w37/m949: Render's audit log accompanies a
// CreateProjectEvent with a CreateEnvironmentEvent and a DeleteProjectEvent
// with DeleteEnvironmentEvents (render.com/docs/audit-logs), so a project
// create records one environment row per environment it made, after the
// project's, and a project delete one per environment it removed, before the
// project's. A refused create or delete records none.

// auditRow is what an allowed audit row tells a reader: the verb (Render's
// event name, through audit/service.go), the target and its name, and the
// relation GraphQL's AuditLog.relation answers.
type auditRow struct{ verb, target, name, relation string }

func (r auditRow) String() string {
	return fmt.Sprintf("%s %s %q (%s)", r.verb, r.target, r.name, r.relation)
}

func allowedRows(sink *auditCaptureSink) []auditRow {
	var out []auditRow
	for _, ev := range sink.allowed() {
		out = append(out, auditRow{ev.Verb, ev.Target, ev.TargetName, ev.Relation})
	}
	return out
}

func assertRows(t *testing.T, what string, got, want []auditRow) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s recorded\n  %v\nwant\n  %v", what, got, want)
	}
}

// environmentAuditStore is inlineEnvStore whose project delete takes the
// project's environments with it, as the store cascade does, or fails with
// deleteErr.
type environmentAuditStore struct {
	*inlineEnvStore
	deleteErr error
}

func newEnvironmentAuditStore() *environmentAuditStore {
	return &environmentAuditStore{inlineEnvStore: &inlineEnvStore{fakeProjectStore: newFakeProjectStore()}}
}

func (s *environmentAuditStore) DeleteProject(ctx context.Context, projectID string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if err := s.fakeProjectStore.DeleteProject(ctx, projectID); err != nil {
		return err
	}
	s.envs = slices.DeleteFunc(s.envs, func(e store.Environment) bool { return e.ProjectID == projectID })
	return nil
}

func newEnvironmentAuditService(st *environmentAuditStore, sink *auditCaptureSink) *Service {
	return &Service{Base: &core.Base{Authz: allowChecker{}, Audit: sink}, Store: st}
}

// projectSurfaces drives the project create and delete verbs through REST,
// GraphQL and MCP the way each adapter calls them.
type projectSurfaces struct {
	t      *testing.T
	ctx    context.Context
	mux    *http.ServeMux
	schema graphql.Schema
	mcp    *mcp.ClientSession
}

func newProjectSurfaces(t *testing.T, svc *Service) *projectSurfaces {
	t.Helper()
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
	return &projectSurfaces{t: t, ctx: ctx, mux: mux, schema: schema, mcp: newMCPClient(t, ctx, svc)}
}

// create makes project name with environments on surface and answers its id;
// MCP's create_project makes exactly one environment, so it takes the first.
func (s *projectSurfaces) create(surface, name string, environments ...string) string {
	s.t.Helper()
	switch surface {
	case "REST":
		var envs []string
		for _, e := range environments {
			envs = append(envs, fmt.Sprintf(`{"name":%q}`, e))
		}
		body := fmt.Sprintf(`{"name":%q,"ownerId":"tea-1","environments":[%s]}`, name, strings.Join(envs, ","))
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/projects", strings.NewReader(body)).WithContext(s.ctx))
		if rec.Code != http.StatusCreated {
			s.t.Fatalf("POST /v1/projects = %d: %s", rec.Code, rec.Body.String())
		}
		return decodeRenderProject(s.t, rec.Body.Bytes()).ID
	case "GraphQL":
		var envs []any
		for _, e := range environments {
			envs = append(envs, map[string]any{"name": e})
		}
		res := graphql.Do(graphql.Params{Schema: s.schema, Context: s.ctx,
			RequestString:  `mutation($name: String!, $envs: [ProjectEnvironmentInput!]) { createProject(ownerId: "tea-1", name: $name, environments: $envs) { id } }`,
			VariableValues: map[string]any{"name": name, "envs": envs}})
		if len(res.Errors) > 0 {
			s.t.Fatalf("createProject: %v", res.Errors)
		}
		return res.Data.(map[string]any)["createProject"].(map[string]any)["id"].(string)
	case "MCP":
		res, err := s.mcp.CallTool(s.ctx, &mcp.CallToolParams{Name: "create_project",
			Arguments: map[string]any{"name": name, "environmentName": environments[0]}})
		if err != nil || res.IsError {
			s.t.Fatalf("create_project: err=%v res=%+v", err, res)
		}
		return res.StructuredContent.(map[string]any)["id"].(string)
	}
	s.t.Fatalf("unknown surface %q", surface)
	return ""
}

// delete deletes project id on surface: REST's is Render's delete once empty,
// GraphQL's and MCP's the cascading one.
func (s *projectSurfaces) delete(surface, id string) {
	s.t.Helper()
	switch surface {
	case "REST":
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/v1/projects/"+id, nil).WithContext(s.ctx))
		if rec.Code != http.StatusNoContent {
			s.t.Fatalf("DELETE /v1/projects/%s = %d: %s", id, rec.Code, rec.Body.String())
		}
	case "GraphQL":
		res := graphql.Do(graphql.Params{Schema: s.schema, Context: s.ctx,
			RequestString: `mutation($id: String!) { deleteProject(id: $id) }`, VariableValues: map[string]any{"id": id}})
		if len(res.Errors) > 0 {
			s.t.Fatalf("deleteProject: %v", res.Errors)
		}
	case "MCP":
		res, err := s.mcp.CallTool(s.ctx, &mcp.CallToolParams{Name: "delete_project", Arguments: map[string]any{"id": id}})
		if err != nil || res.IsError {
			s.t.Fatalf("delete_project: err=%v res=%+v", err, res)
		}
	default:
		s.t.Fatalf("unknown surface %q", surface)
	}
}

// environmentRows is the row each of the project's environments records on
// create (environments.Create) or delete (environments.Delete), named by its
// public evm- id and its name, in the order the project made them.
func environmentRows(st *environmentAuditStore, projectID, verb string) []auditRow {
	var out []auditRow
	for _, e := range st.envs {
		if e.ProjectID == projectID {
			out = append(out, auditRow{verb, core.EnvironmentTarget(ids.EnvironmentPublicID(e.ID)), e.Name, core.RelCanCreate})
		}
	}
	return out
}

func TestProjectCreateAndDeleteRecordTheirEnvironmentsOnEverySurface(t *testing.T) {
	for _, tc := range []struct {
		surface      string
		environments []string
		deleteVerb   string
	}{
		{"REST", []string{"Production", "Staging"}, "projects.DeleteIfEmpty"},
		{"GraphQL", []string{"Production", "Staging"}, "projects.Delete"},
		{"MCP", []string{"Production"}, "projects.Delete"},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			st := newEnvironmentAuditStore()
			sink := &auditCaptureSink{}
			surfaces := newProjectSurfaces(t, newEnvironmentAuditService(st, sink))

			id := surfaces.create(tc.surface, "web-stack", tc.environments...)
			envRows := environmentRows(st, id, "environments.Create")
			if len(envRows) != len(tc.environments) {
				t.Fatalf("create made environments %+v, want %v", st.envs, tc.environments)
			}
			for i, row := range envRows {
				if !strings.HasPrefix(row.target, "environment:evm-") || row.name != tc.environments[i] {
					t.Fatalf("environment row %d = %v, want environment:evm-… named %q", i, row, tc.environments[i])
				}
			}
			project := auditRow{"projects.CreateWithEnvironments", core.ProjectTarget(id), "web-stack", core.RelCanCreate}
			assertRows(t, tc.surface+" create", allowedRows(sink), append([]auditRow{project}, envRows...))

			sink.events = nil
			envRows = environmentRows(st, id, "environments.Delete")
			surfaces.delete(tc.surface, id)
			project = auditRow{tc.deleteVerb, core.ProjectTarget(id), "web-stack", core.RelCanCreate}
			assertRows(t, tc.surface+" delete", allowedRows(sink), append(envRows, project))
		})
	}
}

// The environment rows name each environment as POST /v1/environments would:
// by its trimmed name, and against can_manage when it carries an ACL, which
// is what its create was authorized against.
func TestProjectCreateNamesEachEnvironmentAsItsOwnCreateWould(t *testing.T) {
	st := newEnvironmentAuditStore()
	sink := &auditCaptureSink{}
	svc := newEnvironmentAuditService(st, sink)
	v, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "web-stack", []EnvironmentInput{
		{Name: "  Production  ", ProtectedStatus: core.ProtectedStatusProtected},
		{Name: "Preview"},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertRows(t, "create", allowedRows(sink), []auditRow{
		{"projects.CreateWithEnvironments", core.ProjectTarget(v.ID), "web-stack", core.RelCanCreate},
		{"environments.Create", core.EnvironmentTarget(v.EnvironmentIDs[0]), "Production", core.RelCanManage},
		{"environments.Create", core.EnvironmentTarget(v.EnvironmentIDs[1]), "Preview", core.RelCanCreate},
	})
}

func TestRefusedProjectCreateRecordsNoEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name         string
		project      string
		environments []EnvironmentInput
		maxGroupings int
	}{
		{"blank environment name", "next", []EnvironmentInput{{Name: "Production"}, {Name: "  "}}, 0},
		{"taken project name", "taken", []EnvironmentInput{{Name: "Production"}}, 0},
		{"duplicate environment name", "next", []EnvironmentInput{{Name: "Production"}, {Name: "Production"}}, 0},
		{"over the project quota", "next", []EnvironmentInput{{Name: "Production"}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(store.Project{ID: "prj-taken", TenantID: "tea-1", Name: "taken"}), envs: map[string][]string{}}
			sink := &auditCaptureSink{}
			svc := &Service{Base: &core.Base{Authz: allowChecker{}, Audit: sink}, Store: st, MaxGroupings: tc.maxGroupings}
			if _, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", tc.project, tc.environments); err == nil {
				t.Fatal("create succeeded, want it refused")
			}
			assertRows(t, "a refused create", allowedRows(sink), nil)
		})
	}
}

func TestRefusedProjectDeleteRecordsNoEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name      string
		occupied  bool
		deleteErr error
		wantErr   error
	}{
		// Render's delete answers 409 for a project whose environments hold
		// anything (w8/188).
		{name: "not empty", occupied: true, wantErr: core.ErrConflict},
		{name: "holds the default sandbox group", deleteErr: store.ErrContainsDefaultSandboxGroup, wantErr: core.ErrConflict},
		{name: "store cascade fails", deleteErr: errors.New("connection reset")},
	} {
		for _, verb := range []string{"Delete", "DeleteIfEmpty"} {
			if tc.occupied && verb == "Delete" {
				continue // the cascading delete deletes what the project holds
			}
			t.Run(tc.name+"/"+verb, func(t *testing.T) {
				st := newEnvironmentAuditStore()
				sink := &auditCaptureSink{}
				svc := newEnvironmentAuditService(st, sink)
				v, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "web-stack", []EnvironmentInput{{Name: "Production"}, {Name: "Staging"}})
				if err != nil {
					t.Fatal(err)
				}
				if tc.occupied {
					st.services[v.ID] = []string{"web"}
				}
				st.deleteErr = tc.deleteErr
				sink.events = nil

				del := svc.Delete
				if verb == "DeleteIfEmpty" {
					del = svc.DeleteIfEmpty
				}
				err = del(ctxAs("user-a"), v.ID)
				if err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
					t.Fatalf("%s = %v, want refused (%v)", verb, err, tc.wantErr)
				}
				assertRows(t, "a refused delete", allowedRows(sink), nil)
			})
		}
	}
}
