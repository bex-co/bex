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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A storage-size write is judged against the size the database has, whatever
// plan the same write moves it onto (w3-routine/298): the plan "does not affect
// storage capacity" (render.com/docs/compute-plans). So a combined {plan,
// diskSizeGB} update must agree with the same change made as two calls
// (plan-only, then disk-only): the same verdict, the same end spec, and the
// same stamp. Every cell below runs the real update verbs on every surface that
// carries both fields.
func TestStorageIncreaseIsJudgedOnTheDatabasesOwnSize(t *testing.T) {
	recent := storageRulesNow.Add(-time.Hour).Format(time.RFC3339)
	aged := storageRulesNow.Add(-7 * time.Hour).Format(time.RFC3339)

	for _, tc := range []struct {
		name string
		// stamp on the seeded database (basic-1gb at 5 GB), "" for none. The
		// combined call always moves to 1c-2g, whose new databases get 10 GB.
		stamp string
		gb    int32
		// wantCode is the refusal code both forms must answer, "" when the
		// update applies. "refused" is a refusal without a code.
		wantCode string
		// wantStamped reports whether the applied call must write a fresh
		// increase stamp.
		wantStamped bool
	}{
		{name: "its own size is not an increase", stamp: recent, gb: 5},
		{name: "its own size stamps nothing after the wait", stamp: aged, gb: 5},
		{name: "the new plan's default is an increase and waits", stamp: recent, gb: 10, wantCode: "POSTGRES_STORAGE_INCREASE_TOO_SOON"},
		{name: "the new plan's default stamps once the wait is over", stamp: aged, gb: 10, wantStamped: true},
		{name: "an increase off the step", stamp: aged, gb: 8, wantCode: "POSTGRES_STORAGE_STEP_INVALID"},
		{name: "less than its size is a grow-only refusal", stamp: recent, gb: 1, wantCode: "refused"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := pgGQLNewService()
			svc.Clock = func() time.Time { return storageRulesNow }
			for _, id := range []string{"rest-both", "mcp-both", "rest-split"} {
				db := seedDatabaseSpec(t, cl, id, appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 5}, false)
				if tc.stamp != "" {
					db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: tc.stamp}
					if err := cl.Update(context.Background(), db); err != nil {
						t.Fatal(err)
					}
				}
			}

			combined := fmt.Sprintf(`{"plan":"1c-2g","diskSizeGB":%d}`, tc.gb)
			restCode, restMessage := restPatchOutcome(t, svc, "rest-both", combined)
			if restMessage != "" && restCode == "" {
				restCode = "refused"
			}
			mcpCode := mcpPatchOutcome(t, svc, map[string]any{"postgresId": "mcp-both", "plan": "1c-2g", "diskSizeGB": tc.gb})
			if restCode != tc.wantCode || mcpCode != tc.wantCode {
				t.Fatalf("codes REST=%q MCP=%q, want %q", restCode, mcpCode, tc.wantCode)
			}

			// The split form (plan-only, then disk-only) must reach the
			// same verdict through the real verbs.
			splitPlanCode, splitPlanMessage := restPatchOutcome(t, svc, "rest-split", `{"plan":"1c-2g"}`)
			if splitPlanMessage != "" && splitPlanCode == "" {
				splitPlanCode = "refused"
			}
			splitCode := splitPlanCode
			if splitPlanCode == "" {
				var msg string
				splitCode, msg = restPatchOutcome(t, svc, "rest-split", fmt.Sprintf(`{"diskSizeGB":%d}`, tc.gb))
				if msg != "" && splitCode == "" {
					splitCode = "refused"
				}
			}
			if splitCode != restCode {
				t.Fatalf("split codes plan=%q disk=%q disagree with combined %q", splitPlanCode, splitCode, restCode)
			}

			if tc.wantCode != "" {
				for _, id := range []string{"rest-both", "mcp-both"} {
					if db := getDatabase(t, cl, id); db.Spec.StorageGB != 5 || db.Spec.Plan != "basic-1gb" {
						t.Fatalf("%s refusal changed the spec to %+v", id, db.Spec)
					}
				}
				// The split form is two calls: the plan half applies, the
				// disk half refuses, leaving the plan moved and storage kept.
				if db := getDatabase(t, cl, "rest-split"); db.Spec.StorageGB != 5 || db.Spec.Plan != "1c-2g" {
					t.Fatalf("rest-split refusal left %+v, want plan 1c-2g storage 5", db.Spec)
				}
				return
			}
			for _, id := range []string{"rest-both", "mcp-both", "rest-split"} {
				db := getDatabase(t, cl, id)
				if db.Spec.Plan != "1c-2g" || db.Spec.StorageGB != tc.gb || DatabaseStorageHighWater(db) != tc.gb {
					t.Fatalf("%s spec = %+v (effective %d), want plan 1c-2g at %d GB", id, db.Spec, DatabaseStorageHighWater(db), tc.gb)
				}
				stamped := db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] == storageRulesNow.Format(time.RFC3339)
				if stamped != tc.wantStamped {
					t.Fatalf("%s stamped=%v, want %v (annotations %v)", id, stamped, tc.wantStamped, db.Annotations)
				}
			}
		})
	}
}

// Moving a database to another plan moves its compute alone: it keeps its size
// on every surface, whether the size was stored or only allocated, and the move
// is no storage increase, so it neither stamps nor records one (w3-routine/298).
func TestAPlanChangeKeepsTheStorageSize(t *testing.T) {
	const setPlan = `mutation($id:String!, $plan:String!) { updateDatabasePlan(id:$id, plan:$plan) { id } }`
	for _, plan := range tiers.Postgres.IDs() {
		if plan == "free" || plan == "basic-256mb" {
			continue
		}
		for _, stored := range []int32{0, 1} {
			t.Run(fmt.Sprintf("%s with %d GB stored", plan, stored), func(t *testing.T) {
				svc, cl := pgGQLNewService()
				sink := &webhookAuditSink{}
				svc.Audit = sink
				ids := []string{"rest-plan", "gql-plan", "mcp-plan"}
				for _, id := range ids {
					db := seedDatabaseSpec(t, cl, id, appv1alpha1.DatabaseSpec{Plan: "basic-256mb", StorageGB: stored}, false)
					db.Status.AllocatedStorageGB = 1
					if err := cl.Update(context.Background(), db); err != nil {
						t.Fatal(err)
					}
				}
				restCode, restMessage := restPatchOutcome(t, svc, "rest-plan", fmt.Sprintf(`{"plan":%q}`, plan))
				gqlCode, gqlMessage := gqlSetterOutcome(t, svc, setPlan, map[string]any{"id": "gql-plan", "plan": plan})
				mcpCode := mcpPatchOutcome(t, svc, map[string]any{"postgresId": "mcp-plan", "plan": plan})
				if restCode+restMessage+gqlCode+gqlMessage+mcpCode != "" {
					t.Fatalf("refused: REST %q %q, GraphQL %q %q, MCP %q", restCode, restMessage, gqlCode, gqlMessage, mcpCode)
				}
				for _, id := range ids {
					db := getDatabase(t, cl, id)
					if db.Spec.Plan != plan || db.Spec.StorageGB != stored || db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] != "" {
						t.Errorf("%s stored %+v (%v), want %s with %d GB stored", id, db.Spec, db.Annotations, plan, stored)
					}
					var view PostgresView
					w := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, "")
					if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || view.DiskSizeGB != 1 {
						t.Errorf("%s reads %d GB (%v), want 1", id, view.DiskSizeGB, err)
					}
				}
				if len(sink.events) != len(ids) {
					t.Errorf("events = %+v, want one per plan change", sink.events)
				}
				for _, event := range sink.events {
					if event.Verb != core.AuditVerbPostgresPlanChanged {
						t.Errorf("event %s, want only plan changes", event.Verb)
					}
				}
			})
		}
	}
}

// A create stores the size it is made with, on every surface: the one it names,
// 1 GB on any plan included, or the plan's own. A later plan change or a new
// default then has nothing to raise.
func TestACreateStoresTheDatabasesSize(t *testing.T) {
	for _, plan := range tiers.Postgres.IDs() {
		for _, surface := range []string{"REST", "GraphQL", "MCP"} {
			for _, named := range []int32{0, 1} {
				if plan == "free" && named != 0 {
					continue // create_postgres takes no size for Free, as Render's
				}
				svc, cl := pgGQLNewService()
				id, code := admissionCreateCall(t, svc, surface, CreatePostgresRequest{Name: "sized", Plan: plan, Version: ptrTo("16"), DiskSizeGB: named})
				if code != "" {
					t.Fatalf("%s create of %s with %d GB: %s", surface, plan, named, code)
				}
				want := named
				if named == 0 {
					want = tiers.Postgres.Resolve(plan).StorageGB
				}
				if got := getDatabase(t, cl, id).Spec.StorageGB; got != want {
					t.Errorf("%s create of %s naming %d GB stored %d GB, want %d", surface, plan, named, got, want)
				}
			}
		}
	}
}
