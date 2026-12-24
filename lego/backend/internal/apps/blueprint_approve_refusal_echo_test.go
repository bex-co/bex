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

package apps

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// approveCanary stands for a secret put in the wrong field of an approval.
const approveCanary = "SECRET_CANARY_7f3a"

// w34-routine/439, 448: approval carries secret values, so a refusal on REST,
// GraphQL or MCP never repeats a string the caller supplied. An entry the
// sync does not require, or one given twice, is named by its index; a
// reviewed syncId that is not a sync id is not repeated at all, where a real
// one still is, with params.reviewedSyncId.
func TestApproveRefusalsRepeatNoCallerText(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, onboardingManifest)
	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "s", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || plan.PlanningOutcome != PlanningPlanned {
		t.Fatalf("create = %+v err=%v, want planned", plan, err)
	}
	bpID, newest := plan.Blueprint.ID, plan.Sync.ID
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := blueprintSchema(t, svc)
	session := blueprintMCPSession(t, svc, ctx)

	// Each surface's refusal as one string: REST's body, GraphQL's message
	// and extensions, MCP's text. "" sends no syncId.
	refusals := func(syncID string, entries []map[string]any) map[string]string {
		t.Helper()
		sent := map[string]any{"manualEnvVars": entries}
		variables := map[string]any{"id": bpID}
		args := map[string]any{"blueprintId": bpID}
		if syncID != "" {
			sent["syncId"], variables["syncId"], args["syncId"] = syncID, syncID, syncID
		}
		body, _ := json.Marshal(sent)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/approve?ownerId=tea-a", strings.NewReader(string(body))).WithContext(ctx))
		vars := []any{}
		for _, e := range entries {
			vars = append(vars, e)
		}
		variables["vars"] = vars
		out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, VariableValues: variables,
			RequestString: `mutation($id:String!, $syncId:String, $vars:[BlueprintManualEnvVarInput]) { approveBlueprint(id:$id, ownerId:"tea-a", syncId:$syncId, manualEnvVars:$vars) { id } }`})
		gql := "approved"
		if len(out.Errors) > 0 {
			ext, _ := json.Marshal(out.Errors[0].Extensions)
			gql = out.Errors[0].Message + " " + string(ext)
		}
		if len(entries) > 0 {
			args["manualEnvVars"] = entries
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "approve_blueprint", Arguments: args})
		if err != nil || !res.IsError {
			t.Fatalf("MCP approve_blueprint = %+v, %v; want a refusal", res, err)
		}
		return map[string]string{"REST": fmt.Sprintf("%d %s", rec.Code, rec.Body), "GraphQL": gql, "MCP": res.Content[0].(*mcp.TextContent).Text}
	}
	entry := func(serviceType, serviceName, key string) map[string]any {
		return map[string]any{"serviceType": serviceType, "serviceName": serviceName, "key": key, "value": "v"}
	}
	expect := func(label string, got map[string]string, want ...string) {
		t.Helper()
		for surface, text := range got {
			if strings.Contains(text, approveCanary) {
				t.Errorf("%s: %s repeats the caller's string: %s", label, surface, text)
			}
			for _, w := range want {
				if !strings.Contains(text, w) {
					t.Errorf("%s: %s = %s, want it to contain %q", label, surface, text, w)
				}
			}
		}
	}

	// MCP's schema takes only Render's service types, so its unknown entry
	// is a web service's.
	unknown := refusals("", []map[string]any{entry("web", "api", "API_TOKEN"), entry(approveCanary, approveCanary, approveCanary)})
	unknown["MCP"] = refusals("", []map[string]any{entry("web", "api", "API_TOKEN"), entry("web", approveCanary, approveCanary)})["MCP"]
	expect("an entry the sync does not require", unknown, "BLUEPRINT_MANUAL_ENV_VAR_UNKNOWN", "manualEnvVars[1] is not an environment variable this sync requires")

	// REST and GraphQL name a repeated entry by its indexes, as MCP's
	// handler does (TestApproveBlueprintMCPRefusesMalformedManualEnvVars).
	repeated := refusals("", []map[string]any{entry("web", "api", "API_TOKEN"), entry("web", "api", "API_TOKEN")})
	expect("a repeated entry", repeated, "manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key")

	notAnID := refusals(approveCanary, nil)
	expect("a syncId that is no sync id", notAnID, "BLUEPRINT_PLAN_CHANGED", "the reviewed sync is no longer this Blueprint's newest plan ("+newest+" is)")
	for surface, text := range notAnID {
		if strings.Contains(text, "reviewedSyncId") {
			t.Errorf("%s names a reviewedSyncId for a string that is no sync id: %s", surface, text)
		}
	}
	replaced := ids.BlueprintSyncPublicID(ids.New(ids.BlueprintSync))
	stale := refusals(replaced, nil)
	expect("a replaced plan's id", stale, "BLUEPRINT_PLAN_CHANGED", "sync "+replaced+" is no longer this Blueprint's newest plan ("+newest+" is)")
	delete(stale, "MCP") // MCP's text carries no params
	expect("a replaced plan's id", stale, `"reviewedSyncId":"`+replaced+`"`)

	if run := st.syncs[ids.BlueprintSyncStorageID(newest)]; run.State != store.BlueprintSyncStateCreated {
		t.Fatalf("a refused approval moved the plan to %s", run.State)
	}
}

// w34-routine/528: MCP approve_blueprint refuses an empty serviceName or key,
// and an entry repeating an earlier one's resource and key, with the pinned
// Render MCP server's own sentence (render-mcp-server@b9c331b
// pkg/blueprint/approve.go:53-66), whatever the entry names and before the
// Blueprint is read, so a missing Blueprint answers the same. An empty value
// is still a value.
func TestApproveBlueprintMCPRefusesMalformedManualEnvVars(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, onboardingManifest)
	plan, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "s", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || plan.PlanningOutcome != PlanningPlanned {
		t.Fatalf("create = %+v err=%v, want planned", plan, err)
	}
	session := blueprintMCPSession(t, svc, ctx)
	approve := func(bpID string, entries ...map[string]any) (bool, string) {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "approve_blueprint", Arguments: map[string]any{"blueprintId": bpID, "manualEnvVars": entries}})
		if err != nil {
			t.Fatal(err)
		}
		return res.IsError, res.Content[0].(*mcp.TextContent).Text
	}
	entry := func(serviceType, serviceName, key, value string) map[string]any {
		return map[string]any{"serviceType": serviceType, "serviceName": serviceName, "key": key, "value": value}
	}
	required := entry("web", "api", "API_TOKEN", "s3cret")
	for _, tc := range []struct {
		name    string
		entries []map[string]any
		want    string
	}{
		{"empty serviceName", []map[string]any{required, entry("web", "", approveCanary, "v")}, "manualEnvVars[1].serviceName cannot be empty"},
		{"empty key", []map[string]any{entry("web", approveCanary, "", "v")}, "manualEnvVars[0].key cannot be empty"},
		{"repeated entry", []map[string]any{required, entry("worker", "api", "API_TOKEN", "v"), entry("web", "api", "API_TOKEN", "other")}, "manualEnvVars[2] duplicates manualEnvVars[0] for the same resource and key"},
		{"repeated unknown entry", []map[string]any{entry("web", approveCanary, approveCanary, "a"), entry("web", approveCanary, approveCanary, "b")}, "manualEnvVars[1] duplicates manualEnvVars[0] for the same resource and key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, bpID := range []string{plan.Blueprint.ID, "exs-00000000000000000000"} {
				if refused, text := approve(bpID, tc.entries...); !refused || text != tc.want {
					t.Errorf("approve_blueprint(%s) = %v %q, want %q", bpID, refused, text, tc.want)
				}
			}
		})
	}
	if refused, text := approve(plan.Blueprint.ID, entry("web", "api", "API_TOKEN", "")); refused {
		t.Fatalf("approve_blueprint with an empty value = %q, want it approved", text)
	}
}
