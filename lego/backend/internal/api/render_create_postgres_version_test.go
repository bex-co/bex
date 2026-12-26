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
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderMCPCreatePostgresRelaysTheVersionRefusal is Render's live read of
// its MCP create_postgres (2026-12-25, w6/415) and REST create (2026-12-26,
// w6/424) through the composed server. Render's handler forwards the version
// to the REST create, sending none when the call names none (mcp-go applies
// no schema default), and relays the create's refusal: `received response
// code 400: version is required` for none, `… invalid Postgres major version:
// <v>` for one it does not take. It answers after the handler's own
// diskSizeGb checks and the name, and before the region. A call that names a
// version it takes creates. The schema leaves version optional, as Render's
// does, so the refusal is the create's and not the SDK's.
func TestRenderMCPCreatePostgresRelaysTheVersionRefusal(t *testing.T) {
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}
	srv := NewServer(base, Deps{})
	srv.DashboardURL = testDashboardURL
	cs := mcpSessionAs(t, srv, "user-1")
	call := func(args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_postgres", Arguments: args})
		if err != nil {
			t.Fatalf("create_postgres: protocol error: %v", err)
		}
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return res.IsError, text.String()
	}
	with := func(extra ...any) map[string]any {
		out := map[string]any{"name": "pg"}
		for i := 0; i < len(extra); i += 2 {
			out[extra[i].(string)] = extra[i+1]
		}
		return out
	}
	const (
		required = "received response code 400: version is required"
		invalid  = "received response code 400: invalid Postgres major version"
	)
	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"left out", with(), required},
		{"left out, a plan", with("plan", "basic_256mb"), required},
		{"blank", with("version", ""), required},
		{"before the region", with("region", "mars"), required},
		{"before a blank region", with("region", ""), required},
		{"before databaseName", with("databaseName", "bad name!"), required},
		{"unknown", with("version", 1), invalid + ": 1"},
		{"unknown string", with("version", "20"), invalid + ": 20"},
		{"unknown before the region", with("version", 12, "region", "mars"), invalid + ": 12"},
		{"unknown, not repeated", with("version", "16 beta"), invalid},
		// The handler's own checks answer first.
		{"after diskSizeGb's step", with("plan", "basic_256mb", "diskSizeGb", 3), "diskSizeGb can be 0 for the free plan, otherwise it must be either 1, or a multiple of 5"},
		{"after the free plan's disk", with("diskSizeGb", 5), "Free plan does not support custom disk size"},
	} {
		if isError, got := call(tc.args); !isError || got != tc.want {
			t.Errorf("%s: create_postgres %v = %q (isError %v), want %q", tc.name, tc.args, got, isError, tc.want)
		}
	}

	// The name is judged before the version, as Render's create judges it.
	if isError, got := call(map[string]any{"name": ""}); !isError || strings.Contains(got, "version") {
		t.Errorf("create_postgres with a blank name and no version = %q (isError %v), want the name's refusal", got, isError)
	}

	// The refused calls created nothing; one naming a version Render takes
	// creates it.
	databases := func() int {
		t.Helper()
		var list appv1alpha1.DatabaseList
		if err := base.Client.List(context.Background(), &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}
	if n := databases(); n != 0 {
		t.Fatalf("the refused calls left %d databases", n)
	}
	_, got := call(with("version", 16))
	var created map[string]any
	if err := json.Unmarshal([]byte(got), &created); err != nil || created["version"] != "16" {
		t.Fatalf("create_postgres naming 16 = %s, want version 16", got)
	}
	if n := databases(); n != 1 {
		t.Fatalf("databases = %d after one create, want 1", n)
	}

	// tools/list leaves version optional, as Render's tool does.
	for _, tool := range listBexTools(t, fullyWiredServer()).Tools {
		if tool.Name != "create_postgres" {
			continue
		}
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct{ Required []string }
		_ = json.Unmarshal(raw, &schema)
		if slices.Contains(schema.Required, "version") {
			t.Errorf("create_postgres requires version in its schema %v, want it optional as Render's", schema.Required)
		}
	}
}
