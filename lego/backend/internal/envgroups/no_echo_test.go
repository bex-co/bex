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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// noEchoMarker stands for a secret pasted into an id list.
const noEchoMarker = "SECRET-MARKER-7f3a"

// A serviceIds entry that names no service is refused by its index, never by
// its value, on the verb, REST, GraphQL and MCP (w34-routine/443).
func TestCreateEnvGroupNamesTheServiceIDsEntryNotItsValue(t *testing.T) {
	svc := newService(newFakeStore(), sampleApp("web"))
	_, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web", noEchoMarker}})
	if !errors.Is(err, core.ErrNotFound) || !strings.Contains(err.Error(), "serviceIds[1]") || strings.Contains(err.Error(), noEchoMarker) {
		t.Errorf("CreateEnvGroup = %v, want a 404 naming serviceIds[1] without the value", err)
	}

	rec := serveREST(svc, http.MethodPost, "/v1/env-groups", `{"name":"shared","serviceIds":["`+noEchoMarker+`"]}`)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), noEchoMarker) {
		t.Errorf("REST create = %d %s, want a 404 without the value", rec.Code, rec.Body)
	}

	res := graphql.Do(graphql.Params{Schema: *envGroupSchema(t, svc), Context: testCtx(),
		RequestString: `mutation { createEnvGroup(name: "shared", serviceIds: ["` + noEchoMarker + `"]) { id } }`})
	raw, _ := json.Marshal(res.Errors)
	if len(res.Errors) == 0 || strings.Contains(string(raw), noEchoMarker) {
		t.Errorf("GraphQL create errors = %s, want one without the value", raw)
	}

	result, err := mcpSession(t, svc).CallTool(testCtx(), &mcp.CallToolParams{Name: "create_env_group",
		Arguments: map[string]any{"name": "shared", "serviceIds": []string{noEchoMarker}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(result.Content)
	if !result.IsError || strings.Contains(string(raw), noEchoMarker) {
		t.Errorf("MCP create = %s, want an error without the value", raw)
	}
}

// An envGroups id a service create names that is no group of the workspace
// is refused by its index, never by its value (w34-routine/443).
func TestInitialEnvGroupIDNamesTheEntryNotItsValue(t *testing.T) {
	ctx := core.WithIdentity(testCtx(), core.Identity{Subject: "owner", Method: "session"})
	svc := newService(newFakeStore())
	svc.Workspace = coretest.Members{"owner": {"tea-a"}}
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", OwnerID: "tea-a"})
	if err != nil {
		t.Fatal(err)
	}
	actCtx := core.WithWorkspace(ctx, "tea-a")
	refs := []string{group.ID, noEchoMarker}
	for name, err := range map[string]error{
		"CheckInitialEnvGroupIDs": svc.CheckInitialEnvGroupIDs(actCtx, refs, ownedApp("web", "tea-a")),
		"WithInitialEnvGroupIDs":  svc.WithInitialEnvGroupIDs(actCtx, refs, ownedApp("web", "tea-a"), func() error { return nil }, nil),
	} {
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "envGroups[1]") || strings.Contains(fmt.Sprint(err), noEchoMarker) {
			t.Errorf("%s = %v, want a 400 naming envGroups[1] without the value", name, err)
		}
	}
}
