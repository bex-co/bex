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

package jobs

import (
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// list_authz_order_test.go pins the jobs-list authz invariant: a list read
// authorizes before judging its filter arguments, the way the deploy and
// metrics lists do. An unauthorized caller naming a bad limit or time bound
// reads 403/404, never the argument's 400 — otherwise the 400/403 split
// tells an unauthorized caller which argument was wrong. An authorized caller
// still reads each argument's 400. REST, GraphQL and MCP share the one
// Service list verb, so all three adapters authorize first.

// deniedListService is the jobs Service behind an authz checker that refuses
// every relation: the unauthorized caller for these cells.
func deniedListService() (*Service, *recordingJobStore) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Image: "web:v1"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(client.Object(app)).Build()
	st := &recordingJobStore{}
	svc := &Service{Base: &core.Base{Authz: denyAllChecker{}, Client: cl, Namespace: "default"}, Store: st}
	return svc, st
}

// TestRESTJobsListAuthorizesBeforeJudgingFilter is the invariant through the
// real REST verb: denied + bad argument => 403/404, never 400.
func TestRESTJobsListAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc, _ := deniedListService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	badArgPaths := []string{
		"/v1/services/web/jobs?limit=abc",
		"/v1/services/web/jobs?limit=-1",
		"/v1/services/web/jobs?createdBefore=yesterday",
		"/v1/services/web/jobs?status=bogus",
	}
	for _, path := range badArgPaths {
		rec := getJobs(t, mux, path)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("denied GET %s = %d (%s), want 403 or 404", path, rec.Code, rec.Body.String())
		}
	}

	// Control: the same caller with valid arguments is still refused.
	if rec := getJobs(t, mux, "/v1/services/web/jobs"); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied valid list = %d, want 403 or 404", rec.Code)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	_, muxOK := filterHarness(t)
	for _, path := range badArgPaths {
		if rec := getJobs(t, muxOK, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	if rec := getJobs(t, muxOK, "/v1/services/web/jobs"); rec.Code != http.StatusOK {
		t.Errorf("authorized valid list = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestGraphQLJobsListAuthorizesBeforeJudgingFilter is the same invariant
// through the jobs query: a denied caller naming a bad limit reads the
// authz refusal, not the limit's 400.
func TestGraphQLJobsListAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc, _ := deniedListService()
	schema := gqlSchema(t, svc)

	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       identityCtx(),
		RequestString: `{ jobs(serviceId: "web", limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 {
		t.Fatal("denied jobs(limit: -1): want an error, got none")
	}
	if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
		t.Errorf("denied jobs(limit: -1) error = %q, want it to name forbidden, not the argument", msg)
	}

	// Control: the same caller with valid arguments is still refused.
	res = graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       identityCtx(),
		RequestString: `{ jobs(serviceId: "web") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid jobs = %+v, want a forbidden error", res.Errors)
	}
}

// TestMCPListJobsAuthorizesBeforeJudgingFilter is the same invariant through
// the list_jobs tool.
func TestMCPListJobsAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc, _ := deniedListService()
	cs := mcpSession(t, svc)

	res, err := cs.CallTool(identityCtx(), &mcp.CallToolParams{
		Name:      "list_jobs",
		Arguments: map[string]any{"serviceId": "web", "limit": -1},
	})
	msg := mcpCallText(res, err)
	if !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_jobs(limit -1) = %q, want it to name forbidden, not the argument", msg)
	}
}

// mcpCallText renders whatever a tool call answered — transport error, tool
// error result, or payload — as one string for assertions.
func mcpCallText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	if res.IsError {
		return "isError: " + sb.String()
	}
	return sb.String()
}
