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

package keyvalue

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestIPAllowListChangeRecordsItsOwnVerb is w8-routine/433: Render's audit log
// records UpdateIPAllowListEvent when a Key Value's IP allow list changes, and
// bex maps keyvalue.SetIPAllowList onto it. Every entry point delegated to
// UpdateKeyValue, so the only row was the generic keyvalue.UpdateKeyValue,
// which the REST list hides by default. Each surface that changes the rules in
// effect now records one keyvalue.SetIPAllowList row naming the store; an
// unchanged list, a dry run and a refused change record none.
func TestIPAllowListChangeRecordsItsOwnVerb(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	setup := func(t *testing.T) (*Service, *webhookAuditSink) {
		t.Helper()
		svc, _ := newService(availableKeyValue("red-acl", "starter", t0))
		svc.Clock = func() time.Time { return t0.Add(time.Minute) }
		sink := &webhookAuditSink{}
		svc.Audit = sink
		return svc, sink
	}
	rest := func(method, path, body string) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			if rec := serveREST(svc, method, path, body); rec.Code != http.StatusOK {
				t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
			}
		}
	}
	gql := func(query string) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			if res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()}); len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
		}
	}
	mcpCall := func(args map[string]any) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			session := kvMCPSession(t, svc)
			defer session.Close()
			res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_key_value", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP update_key_value %v: err=%v res=%+v", args, err, res)
			}
		}
	}

	changes := []struct {
		name  string
		write func(*testing.T, *Service)
	}{
		{"REST PATCH a new list", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"ipAllowList":[{"cidrBlock":"10.0.0.0/8","description":"private"}]}`)},
		{"REST PATCH clears the list", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"ipAllowList":[]}`)},
		{"REST PATCH on the deprecated redis path", rest(http.MethodPatch, "/v1/redis/red-acl", `{"ipAllowList":[{"cidrBlock":"10.0.0.0/8"}]}`)},
		{"REST PATCH a new description", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"ipAllowList":[{"cidrBlock":"203.0.113.7/32","description":"home"}]}`)},
		{"REST PATCH turns external access off", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"public":false}`)},
		{"REST PUT ip-allow-list", rest(http.MethodPut, "/v1/key-value/red-acl/ip-allow-list", `{"cidrs":["10.1.0.0/16"]}`)},
		{"GraphQL setKeyValueIpAllowList", gql(`mutation { setKeyValueIpAllowList(id: "red-acl", entries: [{cidrBlock: "10.0.0.0/8", description: "private"}]) { id } }`)},
		{"MCP update_key_value", mcpCall(map[string]any{"keyValueId": "red-acl", "ipAllowList": []map[string]any{{"cidrBlock": "10.0.0.0/8", "description": "private"}}})},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			svc, sink := setup(t)
			tc.write(t, svc)
			if len(sink.events) != 1 {
				t.Fatalf("events = %+v, want one %s", sink.events, core.AuditVerbKeyValueIPAllowListChanged)
			}
			ev := sink.events[0]
			if ev.Verb != core.AuditVerbKeyValueIPAllowListChanged || ev.Outcome != core.AuditAllowed ||
				ev.Target != core.KeyValueTarget("red-acl") || ev.TargetName != "cache" {
				t.Fatalf("event = %+v, want an allowed %s naming red-acl (cache)", ev, core.AuditVerbKeyValueIPAllowListChanged)
			}
		})
	}

	unchanged := []struct {
		name  string
		write func(*testing.T, *Service)
	}{
		{"REST PATCH the same list", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"ipAllowList":[{"cidrBlock":"203.0.113.7/32","description":"office"}]}`)},
		{"REST PATCH a dry run", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"dryRun":true,"ipAllowList":[{"cidrBlock":"10.0.0.0/8"}]}`)},
		{"REST PATCH a rename only", rest(http.MethodPatch, "/v1/key-value/red-acl", `{"name":"cache-2"}`)},
	}
	for _, tc := range unchanged {
		t.Run(tc.name, func(t *testing.T) {
			svc, sink := setup(t)
			tc.write(t, svc)
			for _, ev := range sink.events {
				if ev.Verb == core.AuditVerbKeyValueIPAllowListChanged {
					t.Fatalf("recorded %+v for a write that left the rules in effect as they were", ev)
				}
			}
		})
	}

	t.Run("a refused change records no allowed row", func(t *testing.T) {
		kv := availableKeyValue("red-acl", "starter", t0)
		kv.Labels[core.LabelEnvironment] = "env-production"
		svc, _, _ := protectedKeyValueService(kv)
		svc.Authz = denyWorkspaceManage{}
		sink := &webhookAuditSink{}
		svc.Audit = sink
		rules := []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}
		if _, err := svc.SetIPAllowList(ctxAsCaller(), kv.Name, rules); !adminOnlyRefusal(err) {
			t.Fatalf("SetIPAllowList by a non-admin in a protected environment = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditAllowed {
				t.Fatalf("a refused change recorded an allowed row: %+v", ev)
			}
		}
	})

	// The dedicated verb's own authorization names it, so a caller refused
	// there reads UpdateIPAllowListEvent with status error, as a web service's
	// refused apps.SetIPAllowList does.
	t.Run("a denied caller's row names the verb", func(t *testing.T) {
		svc, sink := setup(t)
		svc.Authz = &fakeChecker{allow: false}
		rules := []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}
		if _, err := svc.SetIPAllowList(ctxAsCaller(), "red-acl", rules); !errors.Is(err, core.ErrForbidden) && !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("SetIPAllowList by a denied caller = %v, want forbidden or not found", err)
		}
		if len(sink.events) == 0 {
			t.Fatal("a denied SetIPAllowList recorded no row")
		}
		for _, ev := range sink.events {
			if ev.Verb != core.AuditVerbKeyValueIPAllowListChanged || ev.Outcome != core.AuditDenied {
				t.Fatalf("denied row = %+v, want a denied %s", ev, core.AuditVerbKeyValueIPAllowListChanged)
			}
		}
	})
}
