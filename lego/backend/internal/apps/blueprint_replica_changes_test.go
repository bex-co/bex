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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const replicaBlueprint = `databases:
  - name: orders
    plan: basic-1gb
    diskSizeGB: 10
    readReplicas: [{name: east}, {name: west}]
`

func TestBlueprintReplicaChanges(t *testing.T) {
	svc, _, ctx, bpID := approvedBlueprint(t, replicaBlueprint)
	for _, tt := range []struct {
		name, replicas string
		want           *BlueprintReplicaChanges
	}{
		{"replace", "[{name: west}, {name: reporting}]", &BlueprintReplicaChanges{Removed: []string{"east"}, Added: []string{"reporting"}}},
		{"rename", "[{name: north}, {name: west}]", &BlueprintReplicaChanges{Removed: []string{"east"}, Added: []string{"north"}}},
		{"replace all", "[{name: south}, {name: north}]", &BlueprintReplicaChanges{Removed: []string{"east", "west"}, Added: []string{"south", "north"}}},
		{"clear", "[]", &BlueprintReplicaChanges{Removed: []string{"east", "west"}}},
		{"add", "[{name: east}, {name: west}, {name: reporting}]", &BlueprintReplicaChanges{Added: []string{"reporting"}}},
		{"reorder", "[{name: west}, {name: east}]", nil},
		{"same", "[{name: east}, {name: west}]", nil},
		{"omit", "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// A disk increase keeps a reviewable action even for unchanged membership.
			manifest := "databases:\n  - name: orders\n    diskSizeGB: 15\n"
			if tt.replicas != "" {
				manifest += "    readReplicas: " + tt.replicas + "\n"
			}
			svc.GitFetcher = fakeBlueprintFetcher{contents: manifest}
			plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			actions := syncActions(t, plan)
			if len(actions) != 1 || actions[0].Operation != BlueprintPlanUpdate || actions[0].Name != "orders" {
				t.Fatalf("expected one database update, got %+v", actions)
			}
			fields := actions[0].ChangedFields
			if len(fields) < 1 || fields[0] != (BlueprintFieldChange{Path: "diskSizeGB", From: "10", To: "15"}) {
				t.Fatalf("missing disk update: %+v", fields)
			}
			if tt.want == nil && tt.name != "reorder" {
				if len(fields) != 1 {
					t.Fatalf("only the disk should change: %+v", fields)
				}
				return
			}
			if len(fields) != 2 || fields[1].Path != "readReplicas" {
				t.Fatalf("expected one readReplicas field, got %+v", fields)
			}
			if !reflect.DeepEqual(fields[1].ReplicaChanges, tt.want) {
				t.Errorf("replica changes = %+v, want %+v", fields[1].ReplicaChanges, tt.want)
			}
		})
	}
}

// A waiting sync and its history must tell the same story after approval
// has replaced the live database spec. Use the public planning envelopes
// and read the same stored action and its state through the sync page query.
func TestBlueprintReplicaChangesSurviveApprovalPG(t *testing.T) {
	svc, _, _, ctx, owner := newRecreatePGService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: replicaBlueprint}
	bp, err := svc.CreateBlueprint(ctx, owner, CreateBlueprintRequest{Repo: "https://github.com/acme/replica-review-" + owner, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		replicas string
		changes  BlueprintReplicaChanges
		live     []appv1alpha1.DatabaseReadReplica
	}{
		{"[{name: west}, {name: reporting}]", BlueprintReplicaChanges{Removed: []string{"east"}, Added: []string{"reporting"}}, []appv1alpha1.DatabaseReadReplica{{Name: "west"}, {Name: "reporting"}}},
		{"[]", BlueprintReplicaChanges{Removed: []string{"west", "reporting"}}, nil},
	} {
		svc.GitFetcher = fakeBlueprintFetcher{contents: "databases:\n  - name: orders\n    readReplicas: " + tc.replicas + "\n"}
		checkActions := func(actions []BlueprintPlanAction) {
			t.Helper()
			if len(actions) != 1 || actions[0].Name != "orders" || actions[0].Operation != BlueprintPlanUpdate || len(actions[0].ChangedFields) != 1 || actions[0].ChangedFields[0].Path != "readReplicas" {
				t.Fatalf("plan = %+v, want one readReplicas change on orders", actions)
			}
			got := actions[0].ChangedFields[0].ReplicaChanges
			if got == nil || !slices.Equal(got.Removed, tc.changes.Removed) || !slices.Equal(got.Added, tc.changes.Added) {
				t.Fatalf("replica changes = %+v, want %+v", got, tc.changes)
			}
		}
		checkSingleBlueprintActionThroughApproval(t, ctx, svc, bp.ID, owner, checkActions)
		var dbs appv1alpha1.DatabaseList
		if err := svc.Client.List(ctx, &dbs); err != nil || len(dbs.Items) != 1 || !slices.Equal(dbs.Items[0].Spec.ReadReplicas, tc.live) {
			t.Fatalf("database replicas after %s: %v (count %d)", tc.replicas, err, len(dbs.Items))
		}
	}
}

func TestBlueprintReplicaChangesRefusedOnIneligiblePlan(t *testing.T) {
	svc, _ := newService(nil)
	const invalid = `databases:
  - name: orders
    plan: free
    readReplicas: [{name: east}]
`
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, invalid); out["valid"] != false {
				t.Fatalf("unexpected validation of a free database with a replica: %+v", out)
			}
		})
	}
}

// planBlueprintRESTAndMCP checks both rawPlan projections. The second
// plan supersedes the first, so its ID is the one a reviewer can approve.
func planBlueprintRESTAndMCP(t *testing.T, ctx context.Context, svc *Service, bpID, owner string, checkActions func([]BlueprintPlanAction)) string {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	session := blueprintMCPSession(t, svc, ctx)
	checkPlan := func(raw []byte) string {
		t.Helper()
		var plan BlueprintPlanResult
		if err := json.Unmarshal(raw, &plan); err != nil || plan.Sync == nil || plan.PlanningOutcome != PlanningPlanned {
			t.Fatalf("plan: %s, %v", raw, err)
		}
		checkActions(decodeRawPlanActions(t, plan.Sync.RawPlan))
		return plan.Sync.ID
	}
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/syncs?ownerId="+owner, nil).WithContext(ctx))
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("REST plan: %d %s", rec.Code, rec.Body)
	}
	checkPlan(rec.Body.Bytes())
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "plan_blueprint", Arguments: map[string]any{"blueprintId": bpID}})
	if err != nil || res.IsError {
		t.Fatalf("MCP plan: %v, %v", res, err)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	return checkPlan(raw)
}

func blueprintChangesGraphQL(t *testing.T, ctx context.Context, svc *Service, bpID, id string) BlueprintSyncDetail {
	t.Helper()
	schema := blueprintSchema(t, svc)
	out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: fmt.Sprintf(`{blueprintSync(id:%q,syncId:%q){
    actions{operation kind name resourceId serviceType message changedFields{
      path from to maintenanceUriChange{from to}
      diskChange{from{name mountPath sizeGB} to{name mountPath sizeGB}}
      replicaChanges{removed added} envChanges{addedGroups created updated released partial}
    }}
    actionStates{state}
   }}`, bpID, id)})
	if len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	raw, err := json.Marshal(out.Data.(map[string]any)["blueprintSync"])
	if err != nil {
		t.Fatal(err)
	}
	var detail BlueprintSyncDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatal(err)
	}
	return detail
}

func checkSingleBlueprintActionThroughApproval(t *testing.T, ctx context.Context, svc *Service, bpID, owner string, checkActions func([]BlueprintPlanAction)) {
	t.Helper()
	id := planBlueprintRESTAndMCP(t, ctx, svc, bpID, owner, checkActions)
	read := func(state string) {
		t.Helper()
		detail := blueprintChangesGraphQL(t, ctx, svc, bpID, id)
		checkActions(detail.Actions)
		if len(detail.ActionStates) != 1 || detail.ActionStates[0].State != state {
			t.Fatalf("states = %+v, want one %s", detail.ActionStates, state)
		}
	}
	read(store.BlueprintSyncStateCreated)
	if _, err := svc.ApproveBlueprint(ctx, bpID, owner, id, nil); err != nil {
		t.Fatal(err)
	}
	read(store.BlueprintSyncStateSuccess)
}
