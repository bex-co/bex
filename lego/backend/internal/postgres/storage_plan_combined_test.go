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
	"fmt"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A storage-size write is judged against the plan floor in effect after the
// write, not the stored one: a plan change that raises the plan's included
// storage is a plan change, not a caller-requested resize (SetPlan neither
// gates nor stamps it). So a combined {plan, diskSizeGB} update must agree
// with the same change made as two calls (plan-only, then disk-only): the
// same verdict, the same end spec, and the same stamp. Every cell below runs
// the real update verbs on every surface that carries both fields.
func TestStorageIncreaseJudgedAgainstPostPatchPlan(t *testing.T) {
	recent := storageRulesNow.Add(-time.Hour).Format(time.RFC3339)
	aged := storageRulesNow.Add(-7 * time.Hour).Format(time.RFC3339)

	for _, tc := range []struct {
		name string
		// stamp on the seeded database (basic-1gb at 5 GB, floor 5 GB), ""
		// for none. The combined call always moves to 1c-2g (floor 10 GB).
		stamp string
		gb    int32
		// wantCode is the refusal code both forms must answer, "" when the
		// update applies. "refused" is a refusal without a code.
		wantCode string
		// wantStamped reports whether the applied call must write a fresh
		// increase stamp.
		wantStamped bool
	}{
		{name: "a request at the new floor is not an increase", stamp: recent, gb: 10},
		{name: "a request at the new floor stamps nothing after the wait", stamp: aged, gb: 10},
		{name: "a request past the new floor still waits", stamp: recent, gb: 15, wantCode: "POSTGRES_STORAGE_INCREASE_TOO_SOON"},
		{name: "a request past the new floor stamps once the wait is over", stamp: aged, gb: 15, wantStamped: true},
		{name: "a request below the new floor is a grow-only refusal", stamp: recent, gb: 8, wantCode: "refused"},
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
				wantSpecStorage := int32(5)
				if tc.gb > 10 {
					wantSpecStorage = tc.gb
				}
				if db.Spec.Plan != "1c-2g" || db.Spec.StorageGB != wantSpecStorage || DatabaseStorageHighWater(db) != tc.gb {
					t.Fatalf("%s spec = %+v (effective %d), want plan 1c-2g spec storage %d effective %d", id, db.Spec, DatabaseStorageHighWater(db), wantSpecStorage, tc.gb)
				}
				stamped := db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] == storageRulesNow.Format(time.RFC3339)
				if stamped != tc.wantStamped {
					t.Fatalf("%s stamped=%v, want %v (annotations %v)", id, stamped, tc.wantStamped, db.Annotations)
				}
			}
		})
	}
}
