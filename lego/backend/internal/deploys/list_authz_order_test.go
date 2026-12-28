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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// list_authz_order_test.go pins the deploy-list authz invariant: a list read
// authorizes before judging its filter arguments, like the metrics surface
// does (resolve the scope first, judge arguments second). An unauthorized
// caller naming a bad limit or time bound reads 403/404, never the
// argument's 400 — otherwise the 400/403 split tells an unauthorized caller
// which argument was wrong. An authorized caller still reads each argument's
// 400. REST, GraphQL and MCP share the one Service.List verb, so all three
// adapters authorize first. The list_deploys tool then answers its cursor's and
// its limit's refusal in Render's order, before the service (w6/477, ADR018
// § API contract).

// denyAllDeploys refuses every relation on every object: the unauthorized
// caller for these cells.
type denyAllDeploys struct{}

func (denyAllDeploys) Check(_ context.Context, _, _, _ string) (bool, error) {
	return false, nil
}

func deniedListService(ds DeployStore) *Service {
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	svc.Base.Authz = denyAllDeploys{}
	return svc
}

// TestRESTDeployListAuthorizesBeforeJudgingFilter is the invariant through
// the real REST verb: denied + bad argument => 403/404, never 400.
func TestRESTDeployListAuthorizesBeforeJudgingFilter(t *testing.T) {
	newDenied := func(t *testing.T) func(string, string) int {
		t.Helper()
		ds := newFakeStore()
		seedHistory(ds)
		drive := newRESTHarness(t, deniedListService(ds))
		return func(method, path string) int {
			return drive(method, path).Code
		}
	}

	badArgPaths := []string{
		"/v1/services/web/deploys?limit=abc",
		"/v1/services/web/deploys?limit=-1",
		"/v1/services/web/deploys?createdBefore=yesterday",
		"/v1/services/web/deploys?finishedAfter=1699999999",
	}
	for _, path := range badArgPaths {
		if code := newDenied(t)(http.MethodGet, path); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("denied GET %s = %d, want 403 or 404", path, code)
		}
	}
	// Control: the same caller with valid arguments is still refused.
	if code := newDenied(t)(http.MethodGet, "/v1/services/web/deploys"); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("denied valid list = %d, want 403 or 404", code)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	drive := newRESTHarness(t, svc)
	for _, path := range badArgPaths {
		if rec := drive(http.MethodGet, path); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body)
		}
	}
	if rec := drive(http.MethodGet, "/v1/services/web/deploys"); rec.Code != http.StatusOK {
		t.Errorf("authorized valid list = %d %s, want 200", rec.Code, rec.Body)
	}
}

// TestGraphQLDeploysAuthorizesBeforeJudgingFilter is the same invariant
// through the real GraphQL field.
func TestGraphQLDeploysAuthorizesBeforeJudgingFilter(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	schema := testSchema(t, deniedListService(ds))
	ctx := context.Background()

	for _, q := range []string{
		`{ deploys(serviceId: "web", limit: -1) { id } }`,
		`{ deploys(serviceId: "web", createdBefore: "yesterday") { id } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 {
			t.Fatalf("denied %s: want an error, got none", q)
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied %s error = %q, want it to name forbidden, not the argument", q, msg)
		}
	}

	// Control: the same caller with valid arguments is still refused.
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ deploys(serviceId: "web") { id } }`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid deploys = %+v, want a forbidden error", res.Errors)
	}
}

// TestMCPListDeploysAuthorizesBeforeJudgingFilter is the same invariant
// through the real list_deploys tool. The status and the times are bex's own
// arguments and wait for the authorization; the cursor and the limit, which
// Render's list judges before it looks the service up, answer their refusal
// once the denial is recorded, the same for a service that exists and one that
// does not, so it tells the caller nothing (w6/477).
func TestMCPListDeploysAuthorizesBeforeJudgingFilter(t *testing.T) {
	ds := newFakeStore()
	seedHistory(ds)
	svc := deniedListService(ds)
	sink := &deployHookAuditSink{}
	svc.Audit = sink
	cs := newMCPSession(t, svc)
	ctx := context.Background()

	for _, bad := range []struct {
		args    map[string]any
		refusal string
	}{
		{map[string]any{}, "forbidden"},
		{map[string]any{"createdBefore": "yesterday"}, "forbidden"},
		{map[string]any{"finishedAfter": "1699999999"}, "forbidden"},
		{map[string]any{"status": []string{"bogus"}}, "forbidden"},
		{map[string]any{"limit": -1}, "received response code 400: invalid limit: negative"},
		{map[string]any{"limit": 500}, "received response code 400: invalid limit: too large"},
		{map[string]any{"cursor": "zzz"}, "received response code 400: invalid cursor"},
	} {
		for _, service := range []string{"web", "no-such-service"} {
			bad.args["serviceId"], sink.events = service, nil
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_deploys", Arguments: bad.args})
			if msg := mcpCallText(res, err); !strings.HasPrefix(msg, "isError: ") || !strings.Contains(msg, bad.refusal) {
				t.Errorf("denied list_deploys(%v) = %q, want %q", bad.args, msg, bad.refusal)
			}
			if len(sink.events) != 1 || sink.events[0].Verb != "deploys.List" || sink.events[0].Outcome != core.AuditDenied {
				t.Errorf("denied list_deploys(%v) recorded %+v, want deploys.List denied once", bad.args, sink.events)
			}
		}
	}
}

// TestDeployListNonexistentServiceBeforeJudgingFilter pins w34-routine/172:
// an authorized caller listing deploys for a nonexistent service ID with bad
// timestamps or limit receives 404 / NOT_FOUND across REST, GraphQL, and MCP,
// but for MCP's limit, which Render's tool judges first (w6/477).
func TestDeployListNonexistentServiceBeforeJudgingFilter(t *testing.T) {
	const missingID = "srv-00000000000000000000"
	ds := newFakeStore()
	seedHistory(ds)
	svc, _ := newService(ds, sampleApp("web", "srv-1"))

	drive := newRESTHarness(t, svc)
	for _, qs := range []string{"?createdAfter=not-a-date", "?limit=-1"} {
		if rec := drive(http.MethodGet, "/v1/services/"+missingID+"/deploys"+qs); rec.Code != http.StatusNotFound {
			t.Errorf("nonexistent REST deploys(%s) = %d %s, want 404", qs, rec.Code, rec.Body)
		}
	}

	schema := testSchema(t, svc)
	for _, q := range []string{
		`{ deploys(serviceId: "` + missingID + `", createdAfter: "not-a-date") { id } }`,
		`{ deploys(serviceId: "` + missingID + `", limit: -1) { id } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
		if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "not found") {
			t.Errorf("nonexistent GQL %s = %+v, want not found", q, res.Errors)
		}
	}

	cs := newMCPSession(t, svc)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_deploys", Arguments: map[string]any{"serviceId": missingID, "createdAfter": "not-a-date"}})
	if msg, want := mcpCallText(res, err), "isError: received response code 404: not found: service "+missingID; msg != want {
		t.Errorf("nonexistent MCP list_deploys = %q, want %q", msg, want)
	}
}

// mcpCallText renders whatever a tool call answered — transport error,
// tool error result, or payload — as one string for assertions.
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
