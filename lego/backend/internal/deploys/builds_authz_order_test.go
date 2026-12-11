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

package deploys

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// builds_authz_order_test.go pins the build-list authz invariant: a build
// source's builds read authorizes before judging the limit, the way the
// deploy list does. An unauthorized caller naming a bad limit reads the
// authz refusal, never the limit's 400. The REST read parses its limit
// leniently, so it authorized first all along; GraphQL and MCP judged it
// first. All three adapters share the one Service list verb, so all three
// authorize first now.

// denyAllBuilds refuses every relation on every object: the unauthorized
// caller for these cells.
type denyAllBuilds struct{}

func (denyAllBuilds) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func deniedBuildsService() *Service {
	svc, _ := newService(newFakeStore(), sampleBuildSource("bds-git", "https://github.com/acme/web"))
	svc.Base.Authz = denyAllBuilds{}
	return svc
}

// TestBuildsListsAuthorizeBeforeJudgingLimit is the invariant through GraphQL
// and MCP: denied + bad limit => the authz refusal, never the limit's 400.
// The REST arm already authorizes first (PageParams never refuses), and is
// pinned here so a future guard cannot move ahead of it.
func TestBuildsListsAuthorizeBeforeJudgingLimit(t *testing.T) {
	denied := deniedBuildsService()
	drive := newRESTHarness(t, denied)
	schema := testSchema(t, denied)
	cs := newMCPSession(t, denied)
	ctx := context.Background()

	if rec := drive(http.MethodGet, "/v1/build-sources/bds-git/builds?limit=1000000"); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied REST builds = %d, want 403 or 404", rec.Code)
	}

	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{ builds(buildSourceId: "bds-git", limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 {
		t.Fatal("denied builds(limit: -1): want an error, got none")
	}
	if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
		t.Errorf("denied builds(limit: -1) error = %q, want it to name forbidden, not the argument", msg)
	}

	mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_source_builds", Arguments: map[string]any{"buildSourceId": "bds-git", "limit": -1}})
	msg := mcpCallText(mcpRes, err)
	if !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_build_source_builds(limit -1) = %q, want it to name forbidden, not the argument", msg)
	}

	// Control: the same caller with valid arguments is still refused.
	res = graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `{ builds(buildSourceId: "bds-git") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid builds = %+v, want a forbidden error", res.Errors)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	svc, _ := newService(newFakeStore(), sampleBuildSource("bds-git", "https://github.com/acme/web"))
	okSchema := testSchema(t, svc)
	res = graphql.Do(graphql.Params{
		Schema:        okSchema,
		Context:       ctx,
		RequestString: `{ builds(buildSourceId: "bds-git", limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "limit must be an integer between 1 and 100") {
		t.Errorf("authorized builds(limit: -1) = %+v, want the limit's 400", res.Errors)
	}
	okCS := newMCPSession(t, svc)
	mcpRes, err = okCS.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_source_builds", Arguments: map[string]any{"buildSourceId": "bds-git", "limit": -1}})
	if msg := mcpCallText(mcpRes, err); !strings.Contains(msg, "limit must be an integer between 1 and 100") {
		t.Errorf("authorized list_build_source_builds(limit -1) = %q, want the limit's 400", msg)
	}
}

// mcpCallText is shared with the deploy-list order test in this package.
