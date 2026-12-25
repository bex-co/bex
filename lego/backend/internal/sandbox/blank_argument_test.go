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

package sandbox

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// blankCreateArguments are the arguments of a create that name something which
// exists, with the refusal a blank one reads.
var blankCreateArguments = []struct{ arg, code, refusal string }{
	{"sandboxGroupId", CodeInvalidSandboxGroupID, "sandboxGroupId must name the group to create the sandbox in; leave it out to use the workspace's default group"},
	{"buildId", CodeSandboxImageInvalid, "buildId must name the image to start from; leave it out to start from the template's"},
	{"buildName", CodeSandboxImageInvalid, "buildName must name the image to start from; leave it out to start from the template's"},
	{"snapshotId", CodeInvalidSnapshotID, "snapshotId must name the snapshot to start from; leave it out to start from an image"},
	{"snapshotName", CodeInvalidSnapshotName, "snapshotName must name the snapshot to start from; leave it out to start from an image"},
}

// w34-routine/619: a caller whose variable is empty sends snapshotId "". Read
// as left out, it got a sandbox from the base image, without the snapshot's
// files, or one in the default group with that group's credentials.
func TestCreateRefusesABlankGroupImageOrSnapshot(t *testing.T) {
	for _, tc := range blankCreateArguments {
		for _, blank := range []string{"", "   "} {
			t.Run("GraphQL/"+tc.arg+"/"+blank, func(t *testing.T) {
				svc := refusingUpstream(t) // a create that goes on fails the test
				res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, svc).schema, Context: callerCtx(), VariableValues: map[string]any{"v": blank},
					RequestString: `mutation($v: String) { createSandbox(template: "node", ` + tc.arg + `: $v) { id } }`})
				if len(res.Errors) != 1 || res.Errors[0].Message != tc.refusal || res.Errors[0].Extensions["code"] != tc.code {
					t.Errorf("%s %q = %v, want %s: %s", tc.arg, blank, res.Errors, tc.code, tc.refusal)
				}
			})
			t.Run("MCP/"+tc.arg+"/"+blank, func(t *testing.T) {
				res, err := mcpClient(t, refusingUpstream(t)).CallTool(callerCtx(), &mcp.CallToolParams{
					Name: "spawn_sandbox", Arguments: map[string]any{"template": "node", tc.arg: blank}})
				if err != nil {
					t.Fatal(err)
				}
				if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || text != tc.code+": "+tc.refusal {
					t.Errorf("%s %q = %q, want %s: %s", tc.arg, blank, text, tc.code, tc.refusal)
				}
			})
		}
	}
}

// A null on GraphQL is an argument left out: the create goes on.
func TestCreateReadsANullGroupImageOrSnapshotAsLeftOut(t *testing.T) {
	for _, tc := range blankCreateArguments {
		t.Run(tc.arg, func(t *testing.T) {
			var image string
			svc := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
				var got createRequest
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Errorf("decode create body: %v", err)
				}
				image = got.Image.URI
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Creating"}}`))
			})
			res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, svc).schema, Context: callerCtx(), VariableValues: map[string]any{"v": nil},
				RequestString: `mutation($v: String) { createSandbox(template: "node", ` + tc.arg + `: $v) { id } }`})
			if len(res.Errors) != 0 || image != "node:20" {
				t.Errorf("%s null = %v from image %q, want the template's node:20", tc.arg, res.Errors, image)
			}
		})
	}
}
