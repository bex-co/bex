package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// scopeOrderWorkspace is a WorkspaceResolver that records every membership
// probe, so the test can prove the scope gate runs before any of them.
type scopeOrderWorkspace struct {
	memberOf map[string]bool
	probes   *int
}

func (f scopeOrderWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	return "tea-home", true
}

func (f scopeOrderWorkspace) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	*f.probes++
	return f.memberOf[tenantID], nil
}

func mcpScopeOrderRequest(tool, workspaceID string) *mcp.CallToolRequest {
	args, _ := json.Marshal(map[string]string{"workspaceId": workspaceID})
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: tool, Arguments: json.RawMessage(args)}}
}

// TestMCPWorkspaceScopeBeforeMembership pins capability-before-existence on
// the MCP seam: a caller whose scopes do not cover the tool reads the scope
// refusal before any workspace membership lookup runs, and the answer is
// identical whether the named workspace is foreign or nonexistent. REST
// (withScopeClassREST ahead of withCLIWorkspace) and the MCP caller-scoped
// path already order it this way; the workspace path must agree, per the
// IsInsufficientScope contract (a narrowed token reads insufficient_scope,
// never an existence answer).
func TestMCPWorkspaceScopeBeforeMembership(t *testing.T) {
	scopeErr := core.MCPError(core.NewInsufficientScopeError(core.ScopeWrite))
	denyScope := func(context.Context, string, json.RawMessage) error { return scopeErr }
	allowScope := func(context.Context, string, json.RawMessage) error { return nil }

	bind := func(probes *int, checkScope func(context.Context, string, json.RawMessage) error, tool, workspaceID string) (result *mcp.CallToolResult, nextCalled bool) {
		base := &core.Base{Workspace: scopeOrderWorkspace{memberOf: map[string]bool{"tea-home": true}, probes: probes}}
		id := oauthID(core.ScopeRead)
		ctx := core.WithIdentity(context.Background(), id)
		next := func(ctx context.Context, _ string, _ mcp.Request) (mcp.Result, error) {
			nextCalled = true
			return &mcp.CallToolResult{}, nil
		}
		res, err := mcpBindCallWorkspace(ctx, mcpWorkspaceGate{base: base}, "tools/call", mcpScopeOrderRequest(tool, workspaceID), next, checkScope)
		if err != nil {
			t.Fatalf("%s on %s: bind returned error %v, want a tool result", tool, workspaceID, err)
		}
		out, ok := res.(*mcp.CallToolResult)
		if !ok {
			t.Fatalf("%s on %s: bind returned %T, want *mcp.CallToolResult", tool, workspaceID, res)
		}
		return out, nextCalled
	}

	t.Run("narrowed scope naming a foreign workspace reads insufficient_scope", func(t *testing.T) {
		var probes int
		res, nextCalled := bind(&probes, denyScope, "delete_service", "tea-other")
		if nextCalled {
			t.Fatal("handler ran for a scope-denied call")
		}
		if got := mcpText(res); got != scopeErr.Error() {
			t.Fatalf("narrowed scope on foreign workspace = %q, want scope refusal %q", got, scopeErr.Error())
		}
		if probes != 0 {
			t.Fatalf("membership probed %d times before the scope refusal; capability must come first", probes)
		}
	})

	t.Run("foreign and nonexistent workspaces answer identically", func(t *testing.T) {
		var probes int
		foreign, _ := bind(&probes, denyScope, "delete_service", "tea-other")
		var probes2 int
		missing, _ := bind(&probes2, denyScope, "delete_service", "tea-nope")
		if mcpText(foreign) != mcpText(missing) {
			t.Fatalf("foreign = %q, nonexistent = %q: a narrowed token must not distinguish them", mcpText(foreign), mcpText(missing))
		}
	})

	t.Run("narrowed scope naming the caller's own workspace still reads insufficient_scope", func(t *testing.T) {
		var probes int
		res, _ := bind(&probes, denyScope, "delete_service", "tea-home")
		if got := mcpText(res); got != scopeErr.Error() {
			t.Fatalf("narrowed scope on own workspace = %q, want scope refusal %q", got, scopeErr.Error())
		}
	})

	t.Run("covered scope naming a foreign workspace still reads the membership refusal", func(t *testing.T) {
		var probes int
		res, nextCalled := bind(&probes, allowScope, "delete_service", "tea-other")
		if nextCalled {
			t.Fatal("handler ran for a non-member workspace")
		}
		if got := mcpText(res); !strings.Contains(got, "cannot access workspace") {
			t.Fatalf("covered scope on foreign workspace = %q, want the membership refusal", got)
		}
		if probes == 0 {
			t.Fatal("membership was never checked for a covered scope; the gate must stay")
		}
	})

	t.Run("caller-scoped tool agrees: narrowed scope reads insufficient_scope", func(t *testing.T) {
		var probes int
		res, nextCalled := bind(&probes, denyScope, "list_workspaces", "tea-other")
		if nextCalled {
			t.Fatal("handler ran for a scope-denied call")
		}
		if got := mcpText(res); got != scopeErr.Error() {
			t.Fatalf("caller-scoped narrowed scope = %q, want scope refusal %q", got, scopeErr.Error())
		}
	})
}
