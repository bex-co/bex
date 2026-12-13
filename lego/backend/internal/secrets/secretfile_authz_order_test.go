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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// secretfile_authz_order_test.go pins the authorize-before-judging
// contract for the single secret-file write: the REST and GraphQL
// adapters judged the content's presence (400 "needs content") before
// SetSecretFile authorized, so a caller the verb would refuse read the
// 400 instead of the authz refusal — and the refusal recorded no audit
// row. An authorized caller still reads "needs content" unchanged. MCP
// passes content straight to the verb, so it needs no head.
func TestSecretFileWriteAuthorizesBeforeJudgingContent(t *testing.T) {
	const path = "/v1/services/web/secret-files/config"
	const mutation = `mutation { setSecretFile(serviceId: "web", name: "config") }`

	sink := &recordingAuditSink{}
	denied := auditedService(false, sink)
	ctx := auditCtx()

	if rec := serveRESTContext(ctx, denied, http.MethodPut, path, `{}`); rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), "needs content") {
		t.Errorf("denied REST write with no content = %d %s, want the authz refusal, not the content 400", rec.Code, rec.Body.String())
	}
	// Control: the same denied caller with content is still refused.
	if rec := serveRESTContext(ctx, denied, http.MethodPut, path, `{"content":"x"}`); rec.Code < 400 {
		t.Errorf("denied REST write with content = %d, want a refusal", rec.Code)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: denied.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: denied.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: mutation})
	if len(res.Errors) == 0 {
		t.Fatal("denied GraphQL setSecretFile with no content: want an error, got none")
	}
	if msg := res.Errors[0].Message; strings.Contains(msg, "needs content") || !strings.Contains(msg, "forbidden") {
		t.Errorf("denied GraphQL setSecretFile error = %q, want forbidden, not the content 400", msg)
	}

	// Every denial above records exactly one row, under the verb's name.
	if len(sink.events) != 3 {
		t.Fatalf("recorded %d audit events, want exactly 3: %+v", len(sink.events), sink.events)
	}
	for _, ev := range sink.events {
		if ev.Verb != core.AuditVerbSetSecretFile || ev.Outcome != core.AuditDenied {
			t.Errorf("recorded %s %s, want a denied %s", ev.Outcome, ev.Verb, core.AuditVerbSetSecretFile)
		}
	}

	// Controls: an authorized caller still reads "needs content".
	allowed := newService(newFakeSecretStore(), sampleApp("web"))
	if rec := serveREST(allowed, http.MethodPut, path, `{}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "needs content") {
		t.Errorf("authorized REST write with no content = %d %s, want 400 needs content", rec.Code, rec.Body.String())
	}
	allowedSchema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: allowed.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: allowed.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res = graphql.Do(graphql.Params{Schema: allowedSchema, Context: auditCtx(), RequestString: mutation})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "needs content") {
		t.Errorf("authorized GraphQL setSecretFile errors = %v, want needs content", res.Errors)
	}
}
