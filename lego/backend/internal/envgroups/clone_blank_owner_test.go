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

package envgroups

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// cloneSurfaces are the calls that clone group gid, with the destination
// argument each surface has: a string, or nil for null. sent false leaves it
// out. Each answers its refusal, "" for a clone that was made.
var cloneSurfaces = []struct {
	name, refusal string
	clone         func(t *testing.T, svc *Service, gid string, sent bool, destination any) string
}{
	{"REST", "ownerId must name the workspace to clone into; leave it out to clone into your default workspace",
		func(t *testing.T, svc *Service, gid string, sent bool, destination any) string {
			body := map[string]any{"name": "copy"}
			if sent {
				body["ownerId"] = destination
			}
			raw, _ := json.Marshal(body)
			if rec := serveREST(svc, http.MethodPost, "/v1/env-groups/"+gid+"/clone", string(raw)); rec.Code != http.StatusCreated {
				return rec.Body.String()
			}
			return ""
		}},
	{"GraphQL", "ownerId must name the workspace to clone into; leave it out to clone into your default workspace",
		func(t *testing.T, svc *Service, gid string, sent bool, destination any) string {
			args := map[string]any{"id": gid, "name": "copy"}
			if sent {
				args["ownerId"] = destination
			}
			if _, err := svc.GraphQLMutation()["cloneEnvGroup"].Resolve(graphql.ResolveParams{Context: testCtx(), Args: args}); err != nil {
				return err.Error()
			}
			return ""
		}},
	{"MCP", "targetWorkspaceId must name the workspace to clone into; leave it out to clone into the source group's workspace",
		func(t *testing.T, svc *Service, gid string, sent bool, destination any) string {
			srv := mcp.NewServer(&mcp.Implementation{Name: "bex", Version: "0"}, nil)
			svc.RegisterMCP(srv)
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			if _, err := srv.Connect(testCtx(), serverTransport, nil); err != nil {
				t.Fatal(err)
			}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(testCtx(), clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cs.Close() })
			args := map[string]any{"id": gid, "name": "copy"}
			if sent {
				args["targetWorkspaceId"] = destination
			}
			res, err := cs.CallTool(testCtx(), &mcp.CallToolParams{Name: "clone_env_group", Arguments: args})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError {
				return ""
			}
			return res.Content[0].(*mcp.TextContent).Text
		}},
}

// w34-routine/619: a caller whose variable is empty sends a blank destination.
// Read as left out, the clone copied the source's secrets into a workspace the
// caller had not named, and was answered as made.
func TestCloneRefusesABlankDestination(t *testing.T) {
	for _, surface := range cloneSurfaces {
		for name, tc := range map[string]struct {
			sent        bool
			destination any
			groups      int
		}{
			"empty":    {true, "", 1},
			"spaces":   {true, "   ", 1},
			"left out": {false, nil, 2},
			"null":     {true, nil, 2}, // MCP's input schema refuses a null
		} {
			if surface.name == "MCP" && name == "null" {
				continue
			}
			t.Run(surface.name+"/"+name, func(t *testing.T) {
				svc := newService(newFakeStore())
				source, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "source", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "secret", ValueSet: true}}})
				if err != nil {
					t.Fatal(err)
				}
				text := surface.clone(t, svc, source.ID, tc.sent, tc.destination)
				if refused := tc.groups == 1; refused != strings.Contains(text, surface.refusal) || !refused && text != "" {
					t.Errorf("destination %v (sent %v) = %q", tc.destination, tc.sent, text)
				}
				groups, err := svc.fakeGroups().ListEnvGroups(testCtx(), source.OwnerID)
				if err != nil || len(groups) != tc.groups {
					t.Errorf("%d groups (%v), want %d", len(groups), err, tc.groups)
				}
			})
		}
	}
}
