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

package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// TestOutOfRangeEnvVarAndSecretFileLimitsRejectedOnGraphQLAndMCP pins that
// list_env_vars / envVars and list_secret_files / secretFiles reject explicit
// out-of-range limits (<= 0 or > 100) consistently with REST's OpenAPI
// limitParam validator, while omitted limit keeps the complete list and 1..100
// pages as requested.
func TestOutOfRangeEnvVarAndSecretFileLimitsRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := newService(newFakeSecretStore(), sampleApp("web"))
	ctx := context.Background()
	if _, err := svc.SetEnvVars(ctx, "web", []EnvVarView{
		{Key: "A", Value: "1", ValueSet: true},
		{Key: "B", Value: "2", ValueSet: true},
		{Key: "C", Value: "3", ValueSet: true},
	}); err != nil {
		t.Fatalf("seed env vars: %v", err)
	}
	seedSecretFiles(t, svc, "web", "a.pem", "b.pem", "c.pem")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		for _, tc := range []struct {
			name string
			gql  string
			tool string
		}{
			{"envVars", fmt.Sprintf(`{ envVars(serviceId: "web", limit: %d) { envVar { key } } }`, bad), "list_env_vars"},
			{"secretFiles", fmt.Sprintf(`{ secretFiles(serviceId: "web", limit: %d) { secretFile { name } } }`, bad), "list_secret_files"},
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
				t.Errorf("GraphQL %s limit=%d errors = %v, want %q", tc.name, bad, res.Errors, coretest.LimitRefusal(bad))
			}

			mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      tc.tool,
				Arguments: map[string]any{"serviceId": "web", "limit": bad},
			})
			if err != nil {
				t.Fatalf("MCP %s limit=%d transport err: %v", tc.tool, bad, err)
			}
			raw, _ := json.Marshal(mcpRes.Content)
			if !mcpRes.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
				t.Errorf("MCP %s limit=%d isErr=%v content=%s, want %q", tc.tool, bad, mcpRes.IsError, raw, coretest.LimitRefusal(bad))
			}
		}
	}

	// Omitted returns the complete list; valid 1 and 100 succeed, and a zero
	// is every row, as REST reads it (w6/m1164).
	for _, tc := range []struct {
		field string
		gql   string
		tool  string
		args  map[string]any
		want  int
	}{
		{"envVars", `{ envVars(serviceId: "web") { envVar { key } } }`, "list_env_vars", map[string]any{"serviceId": "web"}, 3},
		{"envVars", `{ envVars(serviceId: "web", limit: 1) { envVar { key } } }`, "list_env_vars", map[string]any{"serviceId": "web", "limit": 1}, 1},
		{"envVars", `{ envVars(serviceId: "web", limit: 100) { envVar { key } } }`, "list_env_vars", map[string]any{"serviceId": "web", "limit": 100}, 3},
		{"secretFiles", `{ secretFiles(serviceId: "web") { secretFile { name } } }`, "list_secret_files", map[string]any{"serviceId": "web"}, 3},
		{"secretFiles", `{ secretFiles(serviceId: "web", limit: 1) { secretFile { name } } }`, "list_secret_files", map[string]any{"serviceId": "web", "limit": 1}, 1},
		{"secretFiles", `{ secretFiles(serviceId: "web", limit: 100) { secretFile { name } } }`, "list_secret_files", map[string]any{"serviceId": "web", "limit": 100}, 3},
		{"envVars", `{ envVars(serviceId: "web", limit: 0) { envVar { key } } }`, "list_env_vars", map[string]any{"serviceId": "web", "limit": 0}, 3},
		{"secretFiles", `{ secretFiles(serviceId: "web", limit: 0) { secretFile { name } } }`, "list_secret_files", map[string]any{"serviceId": "web", "limit": 0}, 3},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", tc.gql, res.Errors)
		}
		if got := len(res.Data.(map[string]any)[tc.field].([]any)); got != tc.want {
			t.Errorf("GraphQL %s = %d, want %d", tc.gql, got, tc.want)
		}

		mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil || mcpRes.IsError {
			t.Fatalf("MCP %s(%v): %v isErr=%v", tc.tool, tc.args, err, mcpRes != nil && mcpRes.IsError)
		}
		payload, _ := json.Marshal(mcpRes.StructuredContent)
		if tc.tool == "list_env_vars" {
			var out envVarsResult
			if err := json.Unmarshal(payload, &out); err != nil {
				t.Fatalf("decode %s: %v", tc.tool, err)
			}
			if len(out.EnvVars) != tc.want {
				t.Errorf("MCP %s(%v) = %d, want %d", tc.tool, tc.args, len(out.EnvVars), tc.want)
			}
		} else {
			var out secretFilesResult
			if err := json.Unmarshal(payload, &out); err != nil {
				t.Fatalf("decode %s: %v", tc.tool, err)
			}
			if len(out.SecretFiles) != tc.want {
				t.Errorf("MCP %s(%v) = %d, want %d", tc.tool, tc.args, len(out.SecretFiles), tc.want)
			}
		}
	}
}
