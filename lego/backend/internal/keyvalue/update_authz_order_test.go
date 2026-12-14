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
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type relationAllowChecker struct {
	allow map[string]bool
}

func (c relationAllowChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return c.allow[relation], nil
}

// TestUpdateKeyValueMCPAuthorizesBeforeAllowListConflict pins w34-routine/182:
// MCP update_key_value passes ipAllowListCidrs through KeyValuePatch so
// updateKeyValue authorizes and fetches the store (fetchToChange) before
// core.ResolveAllowListPatch checks for conflicting allowlist forms.
func TestUpdateKeyValueMCPAuthorizesBeforeAllowListConflict(t *testing.T) {
	ctx := ctxAs("user-a")

	newEnv := func(t *testing.T, authz core.Checker) (*Service, client.Client, *mcp.ClientSession, *webhookAuditSink) {
		t.Helper()
		svc, cl := newService()
		seedKeyValue(t, cl, "red-owned")
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = authz
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		st, ct := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, st, nil); err != nil {
			t.Fatalf("server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return svc, cl, cs, sink
	}

	callTool := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_key_value", Arguments: args})
		if err != nil {
			t.Fatalf("update_key_value transport error: %v", err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}

	conflictArgs := func(id string, dryRun bool) map[string]any {
		args := map[string]any{
			"keyValueId":       id,
			"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
			"ipAllowListCidrs": []string{"1.2.3.4/32"},
		}
		if dryRun {
			args["dryRun"] = true
		}
		return args
	}

	t.Run("denied caller gets FORBIDDEN and denied audit row", func(t *testing.T) {
		_, _, cs, sink := newEnv(t, &fakeChecker{allow: false})
		for _, dryRun := range []bool{false, true} {
			sink.events = nil
			wantVerb := "keyvalue.UpdateKeyValue"
			if dryRun {
				wantVerb = "keyvalue.UpdateKeyValueDryRun"
			}
			isErr, text := callTool(t, cs, conflictArgs("red-owned", dryRun))
			if !isErr || !strings.Contains(text, "FORBIDDEN") {
				t.Errorf("denied dryRun=%v => isErr=%v text=%q, want FORBIDDEN", dryRun, isErr, text)
			}
			foundDenied := false
			for _, ev := range sink.events {
				if ev.Outcome == core.AuditDenied && ev.Verb == wantVerb {
					foundDenied = true
				}
				if ev.Outcome == core.AuditAllowed {
					t.Errorf("denied dryRun=%v emitted AuditAllowed: %+v", dryRun, ev)
				}
			}
			if !foundDenied {
				t.Errorf("denied dryRun=%v: expected denied %s audit row, got %+v", dryRun, wantVerb, sink.events)
			}
		}
	})

	t.Run("viewer denied on real update but sees conflict 400 on dryRun", func(t *testing.T) {
		_, _, cs, sink := newEnv(t, relationAllowChecker{allow: map[string]bool{core.RelCanView: true}})
		isErr, text := callTool(t, cs, conflictArgs("red-owned", false))
		if !isErr || !strings.Contains(text, "FORBIDDEN") {
			t.Errorf("viewer write => isErr=%v text=%q, want FORBIDDEN", isErr, text)
		}
		if len(sink.events) == 0 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != "keyvalue.UpdateKeyValue" {
			t.Errorf("viewer write audit = %+v, want denied keyvalue.UpdateKeyValue", sink.events)
		}

		isErr, text = callTool(t, cs, conflictArgs("red-owned", true))
		if !isErr || !strings.Contains(text, "ipAllowList and ipAllowListCidrs are set to conflicting values") {
			t.Errorf("viewer dryRun => isErr=%v text=%q, want conflict bad request", isErr, text)
		}
	})

	t.Run("authorized caller on nonexistent store gets NOT_FOUND", func(t *testing.T) {
		_, _, cs, _ := newEnv(t, &fakeChecker{allow: true})
		for _, dryRun := range []bool{false, true} {
			isErr, text := callTool(t, cs, conflictArgs("red-00000000000000000000", dryRun))
			if !isErr || !strings.Contains(text, "NOT_FOUND") {
				t.Errorf("nonexistent dryRun=%v => isErr=%v text=%q, want NOT_FOUND", dryRun, isErr, text)
			}
		}
	})

	t.Run("authorized caller on existing store gets conflict 400 with zero allowed audit rows and cidr-only still succeeds", func(t *testing.T) {
		_, cl, cs, sink := newEnv(t, &fakeChecker{allow: true})
		for _, dryRun := range []bool{false, true} {
			sink.events = nil
			isErr, text := callTool(t, cs, conflictArgs("red-owned", dryRun))
			if !isErr || !strings.Contains(text, "ipAllowList and ipAllowListCidrs are set to conflicting values") {
				t.Errorf("authorized conflict dryRun=%v => isErr=%v text=%q, want conflict bad request", dryRun, isErr, text)
			}
			for _, ev := range sink.events {
				if ev.Outcome == core.AuditAllowed {
					t.Errorf("authorized conflict dryRun=%v emitted AuditAllowed: %+v", dryRun, ev)
				}
			}
		}

		// Non-conflicting ipAllowListCidrs alone still resolves and updates the CR.
		isErr, text := callTool(t, cs, map[string]any{
			"keyValueId":       "red-owned",
			"ipAllowListCidrs": []string{"203.0.113.0/24"},
		})
		if isErr {
			t.Fatalf("valid ipAllowListCidrs update failed: %s", text)
		}
		var got appv1alpha1.KeyValue
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "red-owned"}, &got); err != nil {
			t.Fatalf("get updated KeyValue: %v", err)
		}
		if len(got.Spec.IPAllowList) != 1 || got.Spec.IPAllowList[0].CIDR != "203.0.113.0/24" || !got.Spec.Public {
			t.Fatalf("updated spec allowlist = %+v (public=%v), want 203.0.113.0/24 public", got.Spec.IPAllowList, got.Spec.Public)
		}
	})
}
