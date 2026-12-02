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

// mcp_create_spelling_test.go — create_key_value's input-schema enums admit
// the same spelling family the Service accepts (w31/376).
//
// The Service (CreateKeyValue, UpdateKeyValue, setPlan, KeyValuePatch, REST,
// GraphQL, MCP update_key_value, Blueprint) accepts Render's Blueprint space
// plan spellings ("pro plus") via CanonicalID and either separator for
// maxmemoryPolicy/persistenceMode via renderToCRD. create_key_value's PropEnum
// schema must admit that same family instead of rejecting it before the verb
// runs. Paused tiers stay refused downstream by name and unknown plans stay
// UnknownPlanError on every surface.

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// kvTestServer wires a Service to an in-memory MCP client that returns the
// raw result (instead of kvMCPCall's fatal-on-error) so a spelling matrix
// can name the cell that the schema refused.
func kvTestServer(t *testing.T, svc *Service) func(name string, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := ctxAs("user-a")
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return func(name string, args map[string]any) (*mcp.CallToolResult, error) {
		t.Helper()
		return cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	}
}

// kvSpellingCells is the create/update agreement matrix: every plan the
// Service accepts, in every spelling it accepts, with the hyphenated and
// underscore setting spellings crossed.
var kvSpellingCells = []struct {
	plan            string
	wantPlan        string
	maxmemoryPolicy string
	persistenceMode string
}{
	{"starter", "starter", "allkeys_lru", "journal_snapshot"},
	{"pro_plus", "pro_plus", "allkeys_lru", "journal_snapshot"},
	{"pro plus", "pro_plus", "allkeys_lru", "journal_snapshot"},
	{"10g", "pro_plus", "allkeys_lru", "journal_snapshot"},
	{"starter", "starter", "allkeys-lru", "journal-snapshot"},
	{"pro_plus", "pro_plus", "allkeys-lru", "journal-snapshot"},
	{"pro plus", "pro_plus", "allkeys-lru", "journal-snapshot"},
	{"10g", "pro_plus", "allkeys-lru", "journal-snapshot"},
}

// TestMCPCreateKeyValueAcceptsServiceSpellings calls the real create_key_value
// tool for every matrix cell, dry-run so nothing is written: each must answer
// the same preview the Service's own dry-run does.
func TestMCPCreateKeyValueAcceptsServiceSpellings(t *testing.T) {
	for _, cell := range kvSpellingCells {
		svc, cl := newService()
		svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
		svc.Owners = fixedOwnerResolver{"tea-a": resourcemeta.Owner{ID: "tea-a", Name: "Acme", Email: "a@acme.test", Type: "team"}}
		svc.Metadata = resourcemeta.Config{Region: "fsn1", DashboardBaseURL: "https://dashboard.bex.co"}
		call := kvTestServer(t, svc)
		res, err := call("create_key_value", map[string]any{
			"name":            "kv-spelled",
			"plan":            cell.plan,
			"maxmemoryPolicy": cell.maxmemoryPolicy,
			"persistenceMode": cell.persistenceMode,
			"dryRun":          true,
		})
		if err != nil {
			t.Errorf("plan %q settings (%q, %q): CallTool err = %v (the schema refused before the verb ran)",
				cell.plan, cell.maxmemoryPolicy, cell.persistenceMode, err)
			continue
		}
		if res.IsError {
			t.Errorf("plan %q settings (%q, %q): tool error %s, want the %q preview",
				cell.plan, cell.maxmemoryPolicy, cell.persistenceMode, rendertest.MCPText(t, res), cell.wantPlan)
			continue
		}
		var body map[string]any
		rendertest.DecodeMCPText(t, res, &body)
		options, _ := body["options"].(map[string]any)
		gotPlan := stringOf(body["plan"])
		if gotPlan != cell.wantPlan {
			t.Errorf("plan %q: preview plan = %q, want the CanonicalID spelling %q", cell.plan, gotPlan, cell.wantPlan)
		}
		if got, want := stringOf(options["maxmemoryPolicy"]), "allkeys_lru"; got != want {
			t.Errorf("plan %q maxmemoryPolicy %q: preview = %q, want %q", cell.plan, cell.maxmemoryPolicy, got, want)
		}
		if got, want := stringOf(options["persistenceMode"]), "journal_snapshot"; got != want {
			t.Errorf("plan %q persistenceMode %q: preview = %q, want %q", cell.plan, cell.persistenceMode, got, want)
		}
		if n := countKeyValues(t, cl); n != 0 {
			t.Fatalf("dry-run must not create a CR, got %d KeyValue(s)", n)
		}
	}
}

// TestMCPCreateKeyValueAgreesWithServiceUpdate pins the two directions
// together: the update path (MCP update_key_value, no schema enum) already
// accepts the family, so create must too — the same dry-run preview on both
// tools for a space plan with hyphenated settings.
func TestMCPCreateKeyValueAgreesWithServiceUpdate(t *testing.T) {
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	svc.Owners = fixedOwnerResolver{"tea-a": resourcemeta.Owner{ID: "tea-a", Name: "Acme", Email: "a@acme.test", Type: "team"}}
	svc.Metadata = resourcemeta.Config{Region: "fsn1", DashboardBaseURL: "https://dashboard.bex.co"}
	seedKeyValue(t, cl, "kv-spelled")
	// The seeded store carries no ownership; the MCP caller acts as user-a of
	// workspace tea-a, so label it theirs the way a real create would.
	var seeded appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "kv-spelled"}, &seeded); err != nil {
		t.Fatal(err)
	}
	seeded.Labels = core.TenantLabels("tea-a")
	if err := cl.Update(context.Background(), &seeded); err != nil {
		t.Fatal(err)
	}
	call := kvTestServer(t, svc)
	updated, err := call("update_key_value", map[string]any{
		"keyValueId": "kv-spelled", "plan": "pro plus",
		"maxmemoryPolicy": "allkeys-lru", "persistenceMode": "journal-snapshot",
		"dryRun": true,
	})
	if err != nil {
		t.Fatalf("update_key_value: CallTool err = %v", err)
	}
	if updated.IsError {
		t.Fatalf("update_key_value: tool error %s (the agreement baseline itself fails)", rendertest.MCPText(t, updated))
	}
	var updateBody map[string]any
	rendertest.DecodeMCPText(t, updated, &updateBody)
	created, err := call("create_key_value", map[string]any{
		"name": "kv-spelled-new", "plan": "pro plus",
		"maxmemoryPolicy": "allkeys-lru", "persistenceMode": "journal-snapshot",
		"dryRun": true,
	})
	if err != nil {
		t.Fatalf("create_key_value: CallTool err = %v (the schema refused before the verb ran)", err)
	}
	if created.IsError {
		t.Fatalf("create_key_value: tool error %s, want the update preview", rendertest.MCPText(t, created))
	}
	var createBody map[string]any
	rendertest.DecodeMCPText(t, created, &createBody)
	// The two tools answer different shapes — create returns Render's nested
	// detail (options object), update the flat preview view — so the agreement
	// compares values, not envelopes. The flat update view carries the stored
	// (hyphenated) spelling; the nested create view carries Render's wire
	// (underscore) spelling. Normalize both before comparing so the agreement
	// is on values.
	for _, key := range []string{"plan", "maxmemoryPolicy", "persistenceMode"} {
		if got, want := wireSpelling(createOpt(createBody, key)), wireSpelling(updateOpt(updateBody, key)); got != want {
			t.Errorf("create and update previews disagree on %q: create=%q update=%q", key, got, want)
		}
	}
}

func stringOf(v any) string {
	s, _ := v.(string)
	return s
}

// wireSpelling normalizes a spelling to Render's wire separator so a stored
// (hyphenated) value and a wire (underscore) value compare equal.
func wireSpelling(s string) string {
	return strings.ReplaceAll(s, "-", "_")
}

// createOpt reads a preview value off create_key_value's nested Render
// detail; updateOpt off update_key_value's flat preview view.
func createOpt(body map[string]any, key string) string {
	if key == "plan" {
		return stringOf(body["plan"])
	}
	opts, _ := body["options"].(map[string]any)
	return stringOf(opts[key])
}

func updateOpt(body map[string]any, key string) string {
	return stringOf(body[key])
}
