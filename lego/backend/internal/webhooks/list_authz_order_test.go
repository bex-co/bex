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

package webhooks

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestListAuthorizesOwnersBeforeTheOwnerFilterLimit pins the webhook list
// authz invariant for its owner filter: ListPage authorizes each named
// workspace before judging how many distinct ownerIds the request named, the
// way the deliveries reads authorize before judging their arguments. An
// unauthorized caller naming more distinct owners than the cap reads the
// authz refusal, never the owner-filter limit's 400; an authorized caller
// still reads that 400.
func TestListAuthorizesOwnersBeforeTheOwnerFilterLimit(t *testing.T) {
	query := make([]string, 0, 101)
	for i := range 101 {
		query = append(query, "ownerId="+fmt.Sprintf("tea-owner-%d", i))
	}
	target := "/v1/webhooks?" + strings.Join(query, "&")

	denied, _ := newTestService()
	denied.Base.Authz = denyAllWebhooks{}
	if rec := webhookREST(t, denied, http.MethodGet, target, ""); rec.Code == http.StatusBadRequest {
		t.Errorf("denied REST list(101 owners) = 400 %s, want the authz refusal, not the owner-filter limit's", rec.Body)
	} else if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied REST list(101 owners) = %d %s, want 403 or 404", rec.Code, rec.Body)
	}

	open, _ := newTestService()
	if rec := webhookREST(t, open, http.MethodGet, target, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized REST list(101 owners) = %d %s, want the owner-filter limit's 400", rec.Code, rec.Body)
	} else if body := rec.Body.String(); !strings.Contains(body, "ownerId accepts at most 100 distinct values") {
		t.Errorf("authorized REST list(101 owners) body = %q, want the owner-filter limit refusal", body)
	}
	// Control: repeated spellings of the same owner count once, so 101
	// mentions of one workspace still list.
	repeated := "/v1/webhooks?" + strings.Join([]string{
		strings.Repeat("ownerId=tea-only&", 100) + "ownerId=tea-only",
	}, "&")
	if rec := webhookREST(t, open, http.MethodGet, repeated, ""); rec.Code != http.StatusOK {
		t.Errorf("authorized REST list(one owner, 101 mentions) = %d %s, want 200", rec.Code, rec.Body)
	}
}

// TestListsRefuseACallerWithNoAccessBeforeTheLimit is w22/125: REST, GraphQL
// and MCP list webhooks in one order. A caller with no access reads the
// refusal whatever limit it sends, and a caller who may read still reads
// GraphQL's limit refusal. REST's handler pages a limit out of range at the
// nearest bound (Render's request gate refuses it before the handler), and
// MCP's list takes no limit.
func TestListsRefuseACallerWithNoAccessBeforeTheLimit(t *testing.T) {
	ctx := context.Background()
	endpoints := func(svc *Service, args string) string {
		t.Helper()
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ webhookEndpoints(` + args + `) { id } }`})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}

	denied, _ := newTestService()
	denied.Base.Authz = denyAllWebhooks{}
	for _, limit := range []string{"-1", "0", "101"} {
		if rec := webhookREST(t, denied, http.MethodGet, "/v1/webhooks?limit="+limit, ""); rec.Code != http.StatusForbidden {
			t.Errorf("denied REST list(limit=%s) = %d %s, want 403", limit, rec.Code, rec.Body)
		}
		if msg := endpoints(denied, "limit: "+limit); msg != "forbidden" {
			t.Errorf("denied webhookEndpoints(limit: %s) error = %q, want forbidden, not the limit's", limit, msg)
		}
	}
	res, err := webhookMCPClient(t, ctx, denied).CallTool(ctx, &mcp.CallToolParams{Name: "list_webhook_endpoints", Arguments: map[string]any{}})
	if msg := mcpCallText(res, err); !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_webhook_endpoints = %q, want forbidden", msg)
	}

	open, _ := newTestService()
	for limit, want := range map[string]string{
		"-1": "bad request: invalid limit: negative", "0": "bad request: limit must be greater than 0", "101": "bad request: invalid limit: too large",
	} {
		if msg := endpoints(open, "limit: "+limit); msg != want {
			t.Errorf("authorized webhookEndpoints(limit: %s) error = %q, want the limit's refusal", limit, msg)
		}
		if rec := webhookREST(t, open, http.MethodGet, "/v1/webhooks?limit="+limit, ""); rec.Code != http.StatusOK {
			t.Errorf("authorized REST list(limit=%s) = %d %s, want 200", limit, rec.Code, rec.Body)
		}
	}
	if msg := endpoints(open, "limit: 1"); msg != "" {
		t.Errorf("authorized webhookEndpoints(limit: 1) error = %q, want none", msg)
	}
}
