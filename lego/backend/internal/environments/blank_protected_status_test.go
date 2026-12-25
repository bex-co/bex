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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w34-routine/622: a caller whose variable is empty sends protectedStatus "".
// Read as left out, it made an unprotected environment and was answered as
// done. On REST, Render's schema refuses one before the service sees it.
func TestCreateRefusesABlankProtectedStatus(t *testing.T) {
	const refusal = `protectedStatus must be "protected" or "unprotected"; leave it out to create an unprotected environment`
	surfaces := map[string]func(*testing.T, *Service, map[string]any) string{
		"GraphQL": func(_ *testing.T, svc *Service, args map[string]any) string {
			if _, err := svc.GraphQLMutation()["createEnvironment"].Resolve(graphql.ResolveParams{Context: ctxAs("user-a"), Args: args}); err != nil {
				return err.Error()
			}
			return ""
		},
		"MCP": func(t *testing.T, svc *Service, args map[string]any) string {
			ctx := ctxAs("user-a")
			res, err := newMCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "create_environment", Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError {
				return ""
			}
			return res.Content[0].(*mcp.TextContent).Text
		},
	}
	for surface, create := range surfaces {
		t.Run(surface, func(t *testing.T) {
			svc, st, _ := developerService(t)
			for _, blank := range []string{"", "   "} {
				if got := create(t, svc, map[string]any{"name": "prod", "projectId": "prj-1", "protectedStatus": blank}); !strings.Contains(got, refusal) {
					t.Errorf("protectedStatus %q = %q, want %s", blank, got, refusal)
				}
			}
			if len(st.envs) != 0 {
				t.Errorf("a refused create left %+v", st.envs)
			}
			if got := create(t, svc, map[string]any{"name": "prod", "projectId": "prj-1"}); got != "" || len(st.envs) != 1 {
				t.Errorf("without protectedStatus = %q and %d environments, want one", got, len(st.envs))
			}
		})
	}
}
