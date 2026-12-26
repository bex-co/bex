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

package api

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderMCPDatastoreCreateToolsRelayABlankName is Render's live read of
// its MCP server's create_postgres and create_key_value (2026-12-26, w6/426,
// on calls Render refuses before it writes) through the composed server.
// Render's handlers read name with validate.RequiredToolParam, which takes an
// empty string, and forward it to the REST create, whose `name is required`
// they relay as `received response code 400: name is required`. It answers
// after every argument the handler checks itself (the plan, diskSizeGb) and
// before what the REST create judges after the name: a Postgres version, a
// Key Value maxmemoryPolicy and persistenceMode, the allow list and the
// region. A name left out answers the handler's `required parameter not
// present: name`, and one that is no string its type refusal. GraphQL keeps
// bex's sentence.
func TestRenderMCPDatastoreCreateToolsRelayABlankName(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"client-1": "tea-cli"}}
	h, srv := serverWith(t, base, Deps{APIKeys: newFakeKeyStore(), Region: "fsn1"})
	cs := mcpSessionAs(t, srv, "user-1")
	call := func(tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return res.IsError, text.String()
	}
	const (
		required = "received response code 400: name is required"
		leftOut  = "required parameter not present: name"
		mistyped = "parameter name is not of expected type: string"
	)
	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string
	}{
		{"postgres", "create_postgres", map[string]any{"name": ""}, required},
		{"postgres before the version", "create_postgres", map[string]any{"name": "", "version": 1}, required},
		{"postgres before the region", "create_postgres", map[string]any{"name": "", "version": 1, "region": "mars"}, required},
		{"postgres before the allow list", "create_postgres", map[string]any{"name": "", "version": 16, "ipAllowList": []any{"bogus"}}, required},
		{"postgres before databaseName", "create_postgres", map[string]any{"name": "", "version": 16, "databaseName": "bad name!"}, required},
		{"postgres after the plan", "create_postgres", map[string]any{"name": "", "plan": "bogus", "region": "mars"}, "invalid Postgres plan: bogus"},
		{"postgres after diskSizeGb's step", "create_postgres", map[string]any{"name": "", "plan": "basic_256mb", "diskSizeGb": 3}, "diskSizeGb can be 0 for the free plan, otherwise it must be either 1, or a multiple of 5"},
		{"postgres after the free plan's disk", "create_postgres", map[string]any{"name": "", "diskSizeGb": 5}, "Free plan does not support custom disk size"},
		{"postgres left out", "create_postgres", map[string]any{"version": 16, "region": "mars"}, leftOut},
		{"postgres mistyped", "create_postgres", map[string]any{"name": 7, "version": 16}, mistyped},
		{"key value", "create_key_value", map[string]any{"name": ""}, required},
		{"key value before the region", "create_key_value", map[string]any{"name": "", "region": "mars"}, required},
		{"key value before the settings", "create_key_value", map[string]any{"name": "", "maxmemoryPolicy": "bogus", "persistenceMode": "bogus", "region": "mars"}, required},
		{"key value before the allow list", "create_key_value", map[string]any{"name": "", "ipAllowList": []any{"bogus"}}, required},
		{"key value after the plan", "create_key_value", map[string]any{"name": "", "plan": "bogus"}, "invalid Key Value plan: bogus"},
		{"key value left out", "create_key_value", map[string]any{"region": "mars"}, leftOut},
		{"key value mistyped", "create_key_value", map[string]any{"name": 7}, mistyped},
	} {
		if isError, got := call(tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s: %s %v = %q (isError %v), want %q", tc.name, tc.tool, tc.args, got, isError, tc.want)
		}
	}

	// The refused calls created nothing.
	var databases appv1alpha1.DatabaseList
	var stores appv1alpha1.KeyValueList
	if err := base.Client.List(context.Background(), &databases); err != nil {
		t.Fatal(err)
	}
	if err := base.Client.List(context.Background(), &stores); err != nil {
		t.Fatal(err)
	}
	if len(databases.Items)+len(stores.Items) != 0 {
		t.Fatalf("the refused calls left %d databases and %d key values", len(databases.Items), len(stores.Items))
	}

	// GraphQL, whose creates share the tools' service methods, keeps bex's
	// sentence.
	checkGraphQLRefusals(t, h, map[string]string{
		`createDatabase(name: "", version: "16", region: "mars")`: "name must be a non-empty label without leading or trailing spaces",
		`createKeyValue(name: "", region: "mars")`:                "name must be a non-empty label without leading or trailing spaces",
	})
}
