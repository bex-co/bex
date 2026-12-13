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

package postgres

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

// TestMCPCreatePostgresDiskSizeAsRendersServer pins w2/m1037 t005:
// create_postgres refuses a free plan's disk size and a size that is neither 1
// nor a multiple of 5 in the words render-oss/render-mcp-server
// (pkg/validate/params.go, pkg/postgres/tools.go) uses, before admission, and
// creates nothing on a refusal.
func TestMCPCreatePostgresDiskSizeAsRendersServer(t *testing.T) {
	const stepSentence = "diskSizeGb can be 0 for the free plan, otherwise it must be either 1, or a multiple of 5"
	const freeSentence = "Free plan does not support custom disk size"
	for _, tc := range []struct {
		name    string
		plan    any // nil omits the argument
		size    any
		refusal string
	}{
		{name: "free with 0", plan: "free", size: 0},
		{name: "free with 1", plan: "free", size: 1, refusal: freeSentence},
		{name: "free with 5", plan: "free", size: 5, refusal: freeSentence},
		{name: "free with 3 reads the step first", plan: "free", size: 3, refusal: stepSentence},
		{name: "omitted plan is free", size: 1, refusal: freeSentence},
		{name: "paid with 1", plan: "basic_256mb", size: 1},
		{name: "paid with 3", plan: "basic_256mb", size: 3, refusal: stepSentence},
		{name: "paid with 5", plan: "basic_256mb", size: 5},
		{name: "paid with 7", plan: "basic_256mb", size: 7, refusal: stepSentence},
		{name: "legacy diskSizeGB on free", plan: "free", size: 1, refusal: freeSentence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService()
			svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
			svc.Owners = fixedOwnerResolver{"tea-a": resourcemeta.Owner{ID: "tea-a", Name: "Acme", Email: "a@acme.test", Type: "team"}}
			svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}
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

			args := map[string]any{"name": "pg-disk", "version": "17"}
			if tc.plan != nil {
				args["plan"] = tc.plan
			}
			key := "diskSizeGb"
			if tc.name == "legacy diskSizeGB on free" {
				key = "diskSizeGB"
			}
			args[key] = tc.size
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_postgres", Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			list, err := svc.ListPostgres(ctx, "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			if tc.refusal == "" {
				if res.IsError || len(list) != 1 {
					t.Fatalf("result = %+v, databases = %d; want a created database", res, len(list))
				}
				return
			}
			if !res.IsError || rendertest.MCPText(t, res) != tc.refusal {
				t.Errorf("result = %+v, want the error %q", res, tc.refusal)
			}
			if len(list) != 0 {
				t.Errorf("a refused create left %d databases", len(list))
			}
		})
	}
}
