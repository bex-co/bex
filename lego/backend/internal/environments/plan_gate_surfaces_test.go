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

package environments

import (
	"context"
	"errors"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w41/m3: where REST answers Render's 403, GraphQL and MCP answer a Hobby
// workspace's protection or isolation with the coded PLAN_FEATURE_REQUIRED
// refusal (GraphQL extensions, MCP's code prefix), params.feature naming
// which, and write nothing.
func TestEnvironmentPlanRefusalsAreCodedOnGraphQLAndMCP(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
	ctx := ctxAs("user-a")
	e, err := svc.Create(ctx, "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	const (
		protection = "protectedStatus: protected environments require the Pro plan or higher; this workspace is on Hobby"
		isolation  = "networkIsolationEnabled: network-isolated environments require the Pro plan or higher; this workspace is on Hobby"
	)
	mutation := svc.GraphQLMutation()
	for _, tc := range []struct {
		field, feature, message string
		args                    map[string]any
	}{
		{"createEnvironment", "environmentProtection", protection, map[string]any{"name": "prod", "projectId": "prj-1", "protectedStatus": "protected"}},
		{"createEnvironment", "networkIsolation", isolation, map[string]any{"name": "prod", "projectId": "prj-1", "networkIsolationEnabled": true}},
		{"updateEnvironment", "environmentProtection", protection, map[string]any{"id": e.ID, "protectedStatus": "protected"}},
		{"updateEnvironment", "networkIsolation", isolation, map[string]any{"id": e.ID, "networkIsolationEnabled": true}},
		{"setEnvironmentACL", "environmentProtection", protection, map[string]any{"id": e.ID, "protectedStatus": "protected", "networkIsolationEnabled": false, "ipAllowList": []any{"0.0.0.0/0", "::/0"}}},
	} {
		_, err := mutation[tc.field].Resolve(graphql.ResolveParams{Context: ctx, Args: tc.args})
		var coded *core.CodedError
		if !errors.As(err, &coded) || !errors.Is(err, core.ErrForbidden) || err.Error() != tc.message ||
			coded.Extensions()["code"] != core.PlanFeatureRequiredCode || coded.Extensions()["feature"] != tc.feature {
			t.Errorf("GraphQL %s %v = %v, want PLAN_FEATURE_REQUIRED %s", tc.field, tc.args, err, tc.feature)
		}
	}

	for _, tc := range []struct {
		tool, message string
		args          map[string]any
	}{
		{"create_environment", protection, map[string]any{"name": "prod", "projectId": "prj-1", "protectedStatus": "protected"}},
		{"create_environment", isolation, map[string]any{"name": "prod", "projectId": "prj-1", "networkIsolationEnabled": true}},
		{"update_environment", protection, map[string]any{"id": e.ID, "protectedStatus": "protected"}},
		{"update_environment", isolation, map[string]any{"id": e.ID, "networkIsolationEnabled": true}},
	} {
		res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		want := core.PlanFeatureRequiredCode + ": " + tc.message
		if text, _ := res.Content[0].(*mcp.TextContent); !res.IsError || text == nil || text.Text != want {
			t.Errorf("MCP %s %v = %+v, want %q", tc.tool, tc.args, res.Content, want)
		}
	}

	envs, err := st.ListEnvironments(ctx, "prj-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(envs) != 1 || envs[0].ProtectedStatus != ProtectedStatusUnprotected || envs[0].NetworkIsolationEnabled {
		t.Fatalf("refused writes left %+v", envs)
	}
}
