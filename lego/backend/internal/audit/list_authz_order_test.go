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

package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// list_authz_order_test.go pins the audit-log authz invariant: a list read
// authorizes before judging its filter arguments, the way the deploy, jobs,
// events and metrics lists do. An unauthorized caller naming a bad time
// bound, direction or includeBexEvents reads the authz refusal, never the
// argument's 400 — otherwise the refusal split tells an unauthorized caller
// which argument was wrong. An authorized caller still reads each argument's
// 400. REST and GraphQL share the Service verbs, so both adapters authorize
// first, for the workspace log and the organization log alike. The one
// exception is a window REST does not read, which Render refuses before the
// owner and which is the same whichever workspace is named (w6/451, api
// TestRenderAuditLogListsReadRendersWindow).

// denyAllAudit refuses every relation on every object: the unauthorized
// caller for these cells.
type denyAllAudit struct{}

func (denyAllAudit) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// deniedAuditHarness mounts the audit-log surfaces with every relation
// refused.
func deniedAuditHarness(t *testing.T) *http.ServeMux {
	t.Helper()
	svc := &Service{Base: &core.Base{Authz: denyAllAudit{}}, Store: &fakeStore{}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return mux
}

func deniedAuditSchema(t *testing.T) graphql.Schema {
	t.Helper()
	svc := &Service{Base: &core.Base{Authz: denyAllAudit{}}, Store: &fakeStore{}}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func getDeniedAudit(t *testing.T, mux *http.ServeMux, target string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	mux.ServeHTTP(rec, req.WithContext(auditCtx()))
	return rec.Code
}

// TestRESTAuditLogsAuthorizeBeforeJudgingFilter is the invariant through both
// real REST verbs: denied + bad argument => the authz refusal, never 400.
func TestRESTAuditLogsAuthorizeBeforeJudgingFilter(t *testing.T) {
	mux := deniedAuditHarness(t)

	ownerBadArgs := []string{
		"/v1/owners/tea-owner/audit-logs?startTime=yesterday",
		"/v1/owners/tea-owner/audit-logs?endTime=1699999999",
		"/v1/owners/tea-owner/audit-logs?includeBexEvents=maybe",
	}
	for _, path := range ownerBadArgs {
		if code := getDeniedAudit(t, mux, path); code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400, want the authz refusal, not the argument's", path)
		}
	}
	// An org the caller is not in answers the same refusal with or without
	// a bad bound, never the bound's 400.
	orgBadArgs := []string{
		"/v1/organizations/org-1/audit-logs?startTime=yesterday",
	}
	for _, path := range orgBadArgs {
		if code := getDeniedAudit(t, mux, path); code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400, want the authz refusal, not the argument's", path)
		}
	}
	// Control: the same caller with valid arguments is still refused.
	for _, path := range []string{"/v1/owners/tea-owner/audit-logs", "/v1/organizations/org-1/audit-logs"} {
		if code := getDeniedAudit(t, mux, path); code < 400 {
			t.Errorf("denied GET %s = %d, want a refusal", path, code)
		}
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	_, muxOK, _ := filterHarness(t)
	for _, path := range ownerBadArgs {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		muxOK.ServeHTTP(rec, req.WithContext(auditCtx()))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
}

// TestGraphQLAuditLogsAuthorizeBeforeJudgingFilter is the same invariant
// through both GraphQL fields.
func TestGraphQLAuditLogsAuthorizeBeforeJudgingFilter(t *testing.T) {
	schema := deniedAuditSchema(t)
	do := func(query string) string {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: auditCtx(), RequestString: query})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}

	ownerBad := []string{
		`{ auditLogs(ownerId:"tea-owner", startTime:"yesterday") { id } }`,
	}
	for _, q := range ownerBad {
		msg := do(q)
		if msg == "" {
			t.Fatalf("denied %s: want an error, got none", q)
		}
		if strings.Contains(msg, "startTime") || strings.Contains(msg, "direction") {
			t.Errorf("denied %s error = %q, want the authz refusal, not the argument's", q, msg)
		}
	}
	orgBad := `{ organizationAuditLogs(organizationId:"org-1", startTime:"yesterday") { id } }`
	if msg := do(orgBad); msg == "" {
		t.Fatalf("denied %s: want an error, got none", orgBad)
	} else if strings.Contains(msg, "startTime") {
		t.Errorf("denied %s error = %q, want the authz refusal, not the argument's", orgBad, msg)
	}
	// Control: the same caller with valid arguments is still refused.
	if msg := do(`{ auditLogs(ownerId:"tea-owner") { id } }`); msg == "" {
		t.Error("denied valid auditLogs: want an error, got none")
	}
	if msg := do(`{ organizationAuditLogs(organizationId:"org-1") { id } }`); msg == "" {
		t.Error("denied valid organizationAuditLogs: want an error, got none")
	}

	// Control: an authorized caller still reads the argument's 400.
	_, _, schemaOK := filterHarness(t)
	res := graphql.Do(graphql.Params{
		Schema:        schemaOK,
		Context:       auditCtx(),
		RequestString: `{ auditLogs(ownerId:"tea-owner", startTime:"yesterday") { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "startTime") {
		t.Errorf("authorized auditLogs(bad startTime) = %+v, want the bound's 400", res.Errors)
	}
}
