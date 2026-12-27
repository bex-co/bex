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
	"maps"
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

// TestRenderMCPServiceCreateToolsRelayAnEmptyName is the same for the service
// create tools (w6/438). Render's handlers forward an empty name to the REST
// service create, whose `Name must not be empty` they relay as `received
// response code 400: Name must not be empty`. The relay is read from the pin's
// source and the REST create, not called on Render: no argument of these tools
// is judged after the name, so nothing would keep a call whose name passed
// from creating a service. It answers after a missing repo and an env var with
// an empty key (TestRenderMCPServiceCreateToolsRelayAMissingSource), the
// environment (TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords
// has one that names nothing) and the instance count, and before the secret
// files. A name left out answers the handler's `required parameter not
// present: name`, and one of spaces keeps bex's words.
func TestRenderMCPServiceCreateToolsRelayAnEmptyName(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default"}
	srv := NewServer(base, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")
	const (
		empty    = "received response code 400: Name must not be empty"
		leftOut  = "required parameter not present: name"
		mistyped = "parameter name is not of expected type: string"
		blankEnv = "bad request: environmentId must name an environment; leave it out to create it in none"
		spaces   = "RESOURCE_NAME_INVALID: name must be a non-empty label without leading or trailing spaces"
	)
	const repo = "https://github.com/acme/app"
	for tool, creates := range map[string]map[string]any{
		"create_web_service": {"repo": repo, "runtime": "node", "buildCommand": "", "startCommand": "npm start"},
		"create_cron_job":    {"repo": repo, "runtime": "docker", "schedule": "0 * * * *"},
		"create_static_site": {"repo": repo, "buildCommand": "npm run build"},
	} {
		for _, call := range []struct {
			name string
			more map[string]any
			want string
		}{
			{"empty", map[string]any{"name": ""}, empty},
			{"dry run", map[string]any{"name": "", "dryRun": true}, empty},
			{"before the secret files", map[string]any{"name": "", "secretFiles": []any{map[string]any{"name": "", "content": "x"}}}, empty},
			{"after a blank environment", map[string]any{"name": "", "environmentId": ""}, blankEnv},
			{"left out", nil, leftOut},
			{"mistyped", map[string]any{"name": 7}, mistyped},
			{"spaces", map[string]any{"name": " "}, spaces},
		} {
			args := maps.Clone(creates)
			maps.Copy(args, call.more)
			if isError, got := callResult(t, cs, tool, args); !isError || got != call.want {
				t.Errorf("%s: %s %v = %q (isError %v), want %q", call.name, tool, args, got, isError, call.want)
			}
		}
	}
	// replicas is bex's own argument, of this tool alone.
	args := map[string]any{"name": "", "repo": repo, "runtime": "docker", "replicas": 0}
	if isError, got := callResult(t, cs, "create_web_service", args); !isError || got != "bad request: replicas must be 1-100" {
		t.Errorf("after the instance count: create_web_service %v = %q (isError %v)", args, got, isError)
	}

	var services appv1alpha1.AppList
	if err := base.Client.List(context.Background(), &services); err != nil || len(services.Items) != 0 {
		t.Fatalf("the refused calls left %d services (%v)", len(services.Items), err)
	}
}
