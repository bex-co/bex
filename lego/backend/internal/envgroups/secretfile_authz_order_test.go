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

package envgroups

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// secretfile_authz_order_test.go pins the authorize-before-judging
// contract for the single environment-group secret-file write: the REST
// and GraphQL adapters judged the content's presence (400 "needs
// content") before SetEnvGroupFile authorized, so a caller the verb
// would refuse read the 400 instead of the authz refusal. An authorized
// caller still reads "needs content" unchanged. MCP passes content
// straight to the verb, so it needs no head.
func TestEnvGroupSecretFileWriteAuthorizesBeforeJudgingContent(t *testing.T) {
	denied := deniedListService()
	path := "/v1/env-groups/evg-denied/secret-files/config"

	if rec := serveREST(denied, http.MethodPut, path, `{}`); rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), "needs content") {
		t.Errorf("denied REST write with no content = %d %s, want the authz refusal, not the content 400", rec.Code, rec.Body.String())
	}
	// Control: the same denied caller with content is still refused.
	if rec := serveREST(denied, http.MethodPut, path, `{"content":"x"}`); rec.Code < 400 {
		t.Errorf("denied REST write with content = %d, want a refusal", rec.Code)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: denied.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: denied.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       testCtx(),
		RequestString: `mutation { setEnvGroupSecretFile(id: "evg-denied", name: "config") }`,
	})
	if len(res.Errors) == 0 {
		t.Fatal("denied GraphQL setEnvGroupSecretFile with no content: want an error, got none")
	}
	if msg := res.Errors[0].Message; strings.Contains(msg, "needs content") || !strings.Contains(msg, "forbidden") {
		t.Errorf("denied GraphQL setEnvGroupSecretFile error = %q, want forbidden, not the content 400", msg)
	}

	// Controls: an authorized caller still reads "needs content".
	allowed := newService(newFakeStore())
	rec := serveREST(allowed, http.MethodPost, "/v1/env-groups", `{"name":"shared"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group = %d %s, want 201", rec.Code, rec.Body.String())
	}
	var g EnvGroupView
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	if rec := serveREST(allowed, http.MethodPut, fmt.Sprintf("/v1/env-groups/%s/secret-files/config", g.ID), `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "needs content") {
		t.Errorf("authorized REST write with no content = %d %s, want 400 needs content", rec.Code, rec.Body.String())
	}
	allowedSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: allowed.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: allowed.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res = graphql.Do(graphql.Params{
		Schema:        allowedSchema,
		Context:       testCtx(),
		RequestString: fmt.Sprintf(`mutation { setEnvGroupSecretFile(id: %q, name: "config") }`, g.ID),
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "needs content") {
		t.Errorf("authorized GraphQL setEnvGroupSecretFile errors = %v, want needs content", res.Errors)
	}
}
