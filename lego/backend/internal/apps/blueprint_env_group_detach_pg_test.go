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
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const envGroupDetachInitialManifest = `envVarGroups:
  - name: shared-cfg
    envVars:
      - key: LOG_LEVEL
        value: info
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
    envVars:
      - fromGroup: shared-cfg
`

const envGroupDetachReplacedManifest = `services:
  - type: web
    name: retained-env
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`

const envGroupOnlyDropInitialManifest = `envVarGroups:
  - name: standalone-cfg
    envVars:
      - key: MODE
        value: prod
services:
  - type: web
    name: steady-api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`

const envGroupOnlyDropAfterManifest = `services:
  - type: web
    name: steady-api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`

func findDetachEnvGroupAction(actions []BlueprintPlanAction, name string) (BlueprintPlanAction, bool) {
	for _, a := range actions {
		if a.Operation == BlueprintPlanDetach && a.Kind == BlueprintResourceEnvVarGroup && a.Name == name {
			return a, true
		}
	}
	return BlueprintPlanAction{}, false
}

func decodeRawPlanActions(t *testing.T, rawPlan any) []BlueprintPlanAction {
	t.Helper()
	encoded, err := json.Marshal(rawPlan)
	if err != nil {
		t.Fatalf("marshal rawPlan: %v", err)
	}
	var wrapper struct {
		Actions []BlueprintPlanAction `json:"actions"`
	}
	if err := json.Unmarshal(encoded, &wrapper); err != nil {
		t.Fatalf("unmarshal rawPlan %s: %v", encoded, err)
	}
	return wrapper.Actions
}

// w3/152 on real Postgres: when a Blueprint's file stops declaring a managed
// environment group (whether alongside other changes or as the only change),
// REST, GraphQL and MCP plans list a detach action for the environment group,
// approving the plan writes a detachment note naming it and drops its claim
// without deleting the group, and re-planning returns no_changes.
func TestBlueprintEnvGroupDetachPlanAndApprovePG(t *testing.T) {
	svc, st, _, ctx, wsID := newRecreatePGService(t)
	groups := &envgroups.Service{Base: svc.Base, Store: newMemKV(), Groups: st}
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	svc.EnvGroupRename = envgroups.GroupRename(groups)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := blueprintSchema(t, svc)
	session := blueprintMCPSession(t, svc, ctx)
	repo := "https://github.com/acme/evg-detach-" + wsID

	// 1. Create and approve a Blueprint managing shared-cfg + api.
	svc.GitFetcher = fakeBlueprintFetcher{contents: envGroupDetachInitialManifest}
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name:    "evg-detach-bp",
		OwnerID: wsID,
		Source:  RenderBlueprintSource{Repo: repo},
	})
	if err != nil || created.PlanningOutcome != PlanningPlanned || created.Blueprint == nil || created.Sync == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	bpID := created.Blueprint.ID
	if _, err := svc.ApproveBlueprint(ctx, bpID, wsID, created.Sync.ID, nil); err != nil {
		t.Fatalf("initial approve: %v", err)
	}
	listedGroups, err := groups.ListEnvGroups(ctx, "")
	if err != nil || len(listedGroups) != 1 || listedGroups[0].Name != "shared-cfg" {
		t.Fatalf("initial env groups = %+v, %v", listedGroups, err)
	}
	evgID := listedGroups[0].ID

	// Confirm the Blueprint initially lists the env group and holds its claim.
	bpBefore, err := svc.GetBlueprintByID(ctx, bpID, wsID)
	if err != nil {
		t.Fatalf("GetBlueprintByID before: %v", err)
	}
	if !slices.ContainsFunc(bpBefore.Resources, func(r BlueprintResource) bool {
		return r.ID == evgID && r.Name == "shared-cfg" && r.Type == "environment_group"
	}) {
		t.Fatalf("Blueprint resources before = %+v, want shared-cfg (%s)", bpBefore.Resources, evgID)
	}

	// 2. Replace the file with one that drops shared-cfg (and api), then plan
	// via REST (OpenAPI-validated), GraphQL and MCP.
	svc.GitFetcher = fakeBlueprintFetcher{contents: envGroupDetachReplacedManifest}

	// REST POST /v1/blueprints/{id}/syncs
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/syncs?ownerId="+wsID, nil).WithContext(ctx))
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("REST plan = %d %s", rec.Code, rec.Body.String())
	}
	var restPlan BlueprintPlanResult
	if err := json.Unmarshal(rec.Body.Bytes(), &restPlan); err != nil {
		t.Fatalf("decode REST plan: %v", err)
	}
	if restPlan.PlanningOutcome != PlanningPlanned || restPlan.Sync == nil {
		t.Fatalf("REST plan outcome = %+v, want planned", restPlan)
	}
	restActions := decodeRawPlanActions(t, restPlan.Sync.RawPlan)
	restDetach, ok := findDetachEnvGroupAction(restActions, "shared-cfg")
	if !ok || restDetach.ResourceID != evgID || restDetach.Message == "" {
		t.Fatalf("REST rawPlan actions = %+v, want detach env_var_group shared-cfg (%s)", restActions, evgID)
	}

	// MCP plan_blueprint
	mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "plan_blueprint",
		Arguments: map[string]any{"blueprintId": bpID},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP plan_blueprint = %+v, %v", mcpRes, err)
	}
	mcpRaw, _ := json.Marshal(mcpRes.StructuredContent)
	var mcpPlan BlueprintPlanResult
	if err := json.Unmarshal(mcpRaw, &mcpPlan); err != nil {
		t.Fatalf("decode MCP plan: %v", err)
	}
	if mcpPlan.PlanningOutcome != PlanningPlanned || mcpPlan.Sync == nil {
		t.Fatalf("MCP plan = %+v, want planned", mcpPlan)
	}
	mcpActions := decodeRawPlanActions(t, mcpPlan.Sync.RawPlan)
	mcpDetach, ok := findDetachEnvGroupAction(mcpActions, "shared-cfg")
	if !ok || mcpDetach.ResourceID != evgID {
		t.Fatalf("MCP rawPlan actions = %+v, want detach env_var_group shared-cfg (%s)", mcpActions, evgID)
	}

	// GraphQL planBlueprintSync + blueprintSync (the sync page's read)
	gqlPlan := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: ctx,
		RequestString: fmt.Sprintf(`mutation { planBlueprintSync(id:%q, ownerId:%q) {
			planningOutcome
			sync { id state actions { operation kind name resourceId message } }
		} }`, bpID, wsID),
	})
	if len(gqlPlan.Errors) > 0 {
		t.Fatalf("GraphQL planBlueprintSync errors: %v", gqlPlan.Errors)
	}
	gqlPlanData := gqlPlan.Data.(map[string]any)["planBlueprintSync"].(map[string]any)
	if gqlPlanData["planningOutcome"] != PlanningPlanned {
		t.Fatalf("GraphQL planBlueprintSync outcome = %v, want planned", gqlPlanData)
	}
	gqlSync := gqlPlanData["sync"].(map[string]any)
	plannedSyncID := gqlSync["id"].(string)
	encodedGQLActions, _ := json.Marshal(gqlSync["actions"])
	var gqlActions []BlueprintPlanAction
	if err := json.Unmarshal(encodedGQLActions, &gqlActions); err != nil {
		t.Fatalf("decode GraphQL actions: %v", err)
	}
	gqlDetach, ok := findDetachEnvGroupAction(gqlActions, "shared-cfg")
	if !ok || gqlDetach.ResourceID != evgID {
		t.Fatalf("GraphQL planBlueprintSync actions = %+v, want detach env_var_group shared-cfg (%s)", gqlActions, evgID)
	}

	// 3. Approve the planned sync via REST (OpenAPI-validated) and inspect
	// the sync detail (action + actionState + detachment note) and live state.
	rec = httptest.NewRecorder()
	approveReq := httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/approve?ownerId="+wsID, strings.NewReader(`{"syncId":"`+plannedSyncID+`"}`)).WithContext(ctx)
	approveReq.Header.Set("Content-Type", "application/json")
	validated(t, mux).ServeHTTP(rec, approveReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST approve = %d %s", rec.Code, rec.Body.String())
	}

	// GraphQL blueprintSync reads the approved sync's action, success state, and note.
	detailRes := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: ctx,
		RequestString: fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q, ownerId:%q) {
			id state note
			actions { operation kind name resourceId }
			actionStates { state message }
		} }`, bpID, plannedSyncID, wsID),
	})
	if len(detailRes.Errors) > 0 {
		t.Fatalf("GraphQL blueprintSync errors: %v", detailRes.Errors)
	}
	detail := detailRes.Data.(map[string]any)["blueprintSync"].(map[string]any)
	if detail["state"] != store.BlueprintSyncStateSuccess {
		t.Fatalf("approved sync state = %v, want success", detail["state"])
	}
	note, _ := detail["note"].(string)
	wantNoteFrag := fmt.Sprintf(`environment_group "shared-cfg" (%s)`, evgID)
	if !strings.Contains(note, "Detached from this blueprint:") || !strings.Contains(note, wantNoteFrag) || !strings.Contains(note, `web_service "api"`) {
		t.Fatalf("approved sync note = %q, want %q and api detachment", note, wantNoteFrag)
	}
	rawDetailActions, _ := json.Marshal(detail["actions"])
	var detailActions []BlueprintPlanAction
	if err := json.Unmarshal(rawDetailActions, &detailActions); err != nil {
		t.Fatalf("decode blueprintSync actions: %v", err)
	}
	if det, ok := findDetachEnvGroupAction(detailActions, "shared-cfg"); !ok || det.ResourceID != evgID {
		t.Fatalf("approved blueprintSync actions = %+v, want detach env_var_group shared-cfg (%s)", detailActions, evgID)
	}
	for i, rawState := range detail["actionStates"].([]any) {
		stMap := rawState.(map[string]any)
		if stMap["state"] != store.BlueprintSyncStateSuccess {
			t.Fatalf("actionStates[%d] = %v, want success", i, stMap)
		}
	}

	// Blueprint resources no longer include shared-cfg, the env-group claim is
	// gone, and the env group itself still exists in Postgres.
	bpAfter, err := svc.GetBlueprintByID(ctx, bpID, wsID)
	if err != nil {
		t.Fatalf("GetBlueprintByID after: %v", err)
	}
	if slices.ContainsFunc(bpAfter.Resources, func(r BlueprintResource) bool { return r.ID == evgID }) {
		t.Fatalf("Blueprint resources after = %+v, must not include detached %s", bpAfter.Resources, evgID)
	}
	claimsAfter, err := st.BlueprintEnvGroupClaims(ctx, wsID, ids.BlueprintStorageID(bpID))
	if err != nil || len(claimsAfter) != 0 {
		t.Fatalf("env-group claims after = %+v, %v; want empty", claimsAfter, err)
	}
	surviving, err := groups.GetEnvGroup(ctx, evgID)
	if err != nil || surviving.ID != evgID || surviving.Name != "shared-cfg" {
		t.Fatalf("detached env group = %+v, %v; want surviving shared-cfg", surviving, err)
	}

	// Re-planning the same file returns no_changes (no repeated detach).
	again, err := svc.PlanBlueprint(ctx, bpID, wsID)
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v, %v; want no_changes", again, err)
	}

	// 4. Dropping ONLY a managed environment group (no service changes) must
	// still plan a detach rather than returning no_changes.
	svc.GitFetcher = fakeBlueprintFetcher{contents: envGroupOnlyDropInitialManifest}
	onlyCreated, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name:    "evg-only-drop-bp",
		OwnerID: wsID,
		Source:  RenderBlueprintSource{Repo: repo + "-only"},
	})
	if err != nil || onlyCreated.Blueprint == nil || onlyCreated.Sync == nil {
		t.Fatalf("only-drop create = %+v, %v", onlyCreated, err)
	}
	onlyBPID := onlyCreated.Blueprint.ID
	if _, err := svc.ApproveBlueprint(ctx, onlyBPID, wsID, onlyCreated.Sync.ID, nil); err != nil {
		t.Fatalf("only-drop initial approve: %v", err)
	}
	allGroups, err := groups.ListEnvGroups(ctx, "")
	if err != nil {
		t.Fatalf("ListEnvGroups: %v", err)
	}
	var standaloneID string
	for _, g := range allGroups {
		if g.Name == "standalone-cfg" {
			standaloneID = g.ID
		}
	}
	if standaloneID == "" {
		t.Fatalf("standalone-cfg not created: %+v", allGroups)
	}

	svc.GitFetcher = fakeBlueprintFetcher{contents: envGroupOnlyDropAfterManifest}
	onlyPlan, err := svc.PlanBlueprint(ctx, onlyBPID, wsID)
	if err != nil || onlyPlan.PlanningOutcome != PlanningPlanned || onlyPlan.Sync == nil {
		t.Fatalf("only-drop plan = %+v, %v; want planned", onlyPlan, err)
	}
	if det, ok := findDetachEnvGroupAction(onlyPlan.Sync.Actions, "standalone-cfg"); !ok || det.ResourceID != standaloneID {
		t.Fatalf("only-drop actions = %+v, want detach env_var_group standalone-cfg (%s)", onlyPlan.Sync.Actions, standaloneID)
	}
	if _, err := svc.ApproveBlueprint(ctx, onlyBPID, wsID, onlyPlan.Sync.ID, nil); err != nil {
		t.Fatalf("only-drop approve: %v", err)
	}
	onlyDetail, err := svc.GetBlueprintSync(ctx, onlyBPID, wsID, onlyPlan.Sync.ID)
	if err != nil {
		t.Fatalf("only-drop GetBlueprintSync: %v", err)
	}
	wantOnlyFrag := fmt.Sprintf(`environment_group "standalone-cfg" (%s)`, standaloneID)
	if !strings.Contains(onlyDetail.Note, wantOnlyFrag) {
		t.Fatalf("only-drop note = %q, want %q", onlyDetail.Note, wantOnlyFrag)
	}
	if again, err := svc.PlanBlueprint(ctx, onlyBPID, wsID); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("only-drop re-plan = %+v, %v; want no_changes", again, err)
	}
}
