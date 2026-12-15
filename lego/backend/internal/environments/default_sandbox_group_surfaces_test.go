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
	"encoding/json"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Adding the workspace's default sandbox group to an environment answers 409
// default_sandbox_group_not_allowed_in_environment on REST and on GraphQL's
// moveEnvironmentResources (and so on the sandbox group move, which calls the
// same verb), changing nothing; a non-default group still moves
// (round 14, w2/m1156).
func TestDefaultSandboxGroupIsRefusedOnRESTAndGraphQL(t *testing.T) {
	f := newSandboxGroupFixture(t)
	def, other := f.groups.add("tea-a"), f.groups.add("tea-a")
	f.groups.setDefault(def)
	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)

	rec := doREST(t, mux, http.MethodPost, "/v1/environments/"+f.staging+"/resources", `{"resourceIds":["`+def+`"]}`)
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusConflict ||
		body.Code != core.DefaultSandboxGroupNotAllowedInEnvironmentCode ||
		body.Message != "The resources include the workspace's default sandbox group, which can't be in an environment. Set another group as the default first." {
		t.Fatalf("REST add of the default group = %d %s, want 409 %s", rec.Code, rec.Body, core.DefaultSandboxGroupNotAllowedInEnvironmentCode)
	}
	if f.groups.in(def) != "" {
		t.Fatalf("the refused add placed the group in %q", f.groups.in(def))
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: f.svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	move := func(group string) *graphql.Result {
		return graphql.Do(graphql.Params{
			Schema: schema, Context: ctxAs("user-a"),
			RequestString:  `mutation($e: String!, $g: String!) { moveEnvironmentResources(environmentId: $e, resourceIds: [$g]) { id } }`,
			VariableValues: map[string]any{"e": f.staging, "g": group},
		})
	}
	res := move(def)
	if len(res.Errors) != 1 || res.Errors[0].Extensions["errorCode"] != core.DefaultSandboxGroupNotAllowedInEnvironmentCode {
		t.Fatalf("GraphQL move of the default group = %+v, want errorCode %s", res.Errors, core.DefaultSandboxGroupNotAllowedInEnvironmentCode)
	}
	if res := move(other); len(res.Errors) != 0 || f.groups.in(other) != f.staging {
		t.Fatalf("GraphQL move of a non-default group = %v, in %q", res.Errors, f.groups.in(other))
	}
}
