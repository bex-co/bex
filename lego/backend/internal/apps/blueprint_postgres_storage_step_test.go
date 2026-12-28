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
	"errors"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintTestNow is the fixed clock the Blueprint database tests apply with.
var blueprintTestNow = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

// A Blueprint sync is a manual storage write, held to Render's contract as the
// API is (w2/m317): an increase is a multiple of 5 GB, at most once every 6
// hours, and an unchanged size keeps syncing whatever it is.
func TestBlueprintDatabaseStorageIncreaseFollowsRenderRules(t *testing.T) {
	disk := map[string]BlueprintField{"diskSizeGB": {}}
	paid := func(storageGB int32, annotations map[string]string) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "default", Annotations: annotations},
			Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-256mb", StorageGB: storageGB},
		}
	}
	conflictOn := func(t *testing.T, err error, want string) {
		t.Helper()
		var conflict *BlueprintFieldConflictError
		if !errors.As(err, &conflict) || conflict.Path != "diskSizeGB" || !strings.Contains(conflict.Message, want) {
			t.Fatalf("err = %v, want a diskSizeGB conflict naming %q", err, want)
		}
	}

	t.Run("a 5 GB step is applied and stamped", func(t *testing.T) {
		db := paid(10, nil)
		changed, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: 15}, disk, blueprintTestNow)
		if err != nil || !changed || db.Spec.StorageGB != 15 {
			t.Fatalf("changed=%v err=%v storage=%d", changed, err, db.Spec.StorageGB)
		}
		if got := db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt]; got != "2026-11-10T12:00:00Z" {
			t.Fatalf("storage-increased-at = %q", got)
		}
	})

	t.Run("an off-step increase is a conflict and writes nothing", func(t *testing.T) {
		db := paid(10, nil)
		_, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: 12}, disk, blueprintTestNow)
		conflictOn(t, err, "multiple of 5 GB")
		if db.Spec.StorageGB != 10 || db.Annotations != nil {
			t.Fatalf("refusal mutated the database: %+v", db)
		}
	})

	t.Run("an increase within 6 hours of the last is a conflict naming when it opens", func(t *testing.T) {
		for _, stamp := range []string{appv1alpha1.AnnotationStorageIncreasedAt, appv1alpha1.AnnotationDiskAutoscaleAt} {
			last := blueprintTestNow.Add(-5*time.Hour - 59*time.Minute).Format(time.RFC3339)
			db := paid(10, map[string]string{stamp: last})
			_, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: 15}, disk, blueprintTestNow)
			conflictOn(t, err, "2026-11-10T12:01:00Z")
			if db.Spec.StorageGB != 10 {
				t.Fatalf("%s: a refused increase changed storage to %d", stamp, db.Spec.StorageGB)
			}
		}
	})

	t.Run("an increase 6 hours after the last is applied", func(t *testing.T) {
		db := paid(10, map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: blueprintTestNow.Add(-6 * time.Hour).Format(time.RFC3339)})
		if _, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: 15}, disk, blueprintTestNow); err != nil || db.Spec.StorageGB != 15 {
			t.Fatalf("err=%v storage=%d", err, db.Spec.StorageGB)
		}
	})

	t.Run("an unchanged legacy size keeps syncing", func(t *testing.T) {
		recent := map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: blueprintTestNow.Add(-time.Hour).Format(time.RFC3339)}
		db := paid(7, recent)
		if _, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: 7}, disk, blueprintTestNow); err != nil || db.Spec.StorageGB != 7 {
			t.Fatalf("err=%v storage=%d", err, db.Spec.StorageGB)
		}
	})
}

// A declared size is judged against the plan floor the sync leaves the
// database on, exactly as the API's combined plan-and-disk update judges it:
// reaching the new floor is not an increase (no wait, no stamp), passing it
// still waits and stamps, and asking below it is a grow-only refusal. The
// live database below is basic-1gb (5 GB floor) at 5 GB, moving to 1c-2g
// (10 GB floor).
func TestBlueprintDatabaseStorageJudgedAgainstPostSyncPlan(t *testing.T) {
	recent := blueprintTestNow.Add(-time.Hour).Format(time.RFC3339)
	aged := blueprintTestNow.Add(-7 * time.Hour).Format(time.RFC3339)
	live := func(stamp string) *appv1alpha1.Database {
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "default"},
			Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-1gb", StorageGB: 5},
		}
		if stamp != "" {
			db.Annotations = map[string]string{appv1alpha1.AnnotationStorageIncreasedAt: stamp}
		}
		return db
	}
	fields := map[string]BlueprintField{"plan": {}, "diskSizeGB": {}}
	conflictOn := func(t *testing.T, err error, want string) {
		t.Helper()
		var conflict *BlueprintFieldConflictError
		if !errors.As(err, &conflict) || conflict.Path != "diskSizeGB" || !strings.Contains(conflict.Message, want) {
			t.Fatalf("err = %v, want a diskSizeGB conflict naming %q", err, want)
		}
	}

	t.Run("reaching the new floor applies without waiting or stamping", func(t *testing.T) {
		db := live(recent)
		changed, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 10}, fields, blueprintTestNow)
		if err != nil || !changed {
			t.Fatalf("changed=%v err=%v", changed, err)
		}
		if db.Spec.Plan != "1c-2g" || db.Spec.StorageGB != 5 || postgres.DatabaseStorageHighWater(db) != 10 {
			t.Fatalf("spec = %+v (effective %d), want plan 1c-2g spec storage 5 effective 10", db.Spec, postgres.DatabaseStorageHighWater(db))
		}
		if got := db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt]; got != recent {
			t.Fatalf("reaching the floor stamped %q, want the seed stamp %q", got, recent)
		}
		again, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 10}, fields, blueprintTestNow)
		if err != nil || again {
			t.Fatalf("re-apply changed=%v err=%v, want a no-op", again, err)
		}
	})

	t.Run("reaching the new floor stamps nothing after the wait", func(t *testing.T) {
		db := live(aged)
		changed, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 10}, fields, blueprintTestNow)
		if err != nil || !changed {
			t.Fatalf("changed=%v err=%v", changed, err)
		}
		if got := db.Annotations[appv1alpha1.AnnotationStorageIncreasedAt]; got != aged {
			t.Fatalf("storage-increased-at = %q, want the seed stamp %q (no fresh stamp)", got, aged)
		}
	})

	t.Run("passing the new floor still waits", func(t *testing.T) {
		db := live(recent)
		_, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 15}, fields, blueprintTestNow)
		conflictOn(t, err, blueprintTestNow.Add(5*time.Hour).Format(time.RFC3339))
		if db.Spec.Plan != "basic-1gb" || db.Spec.StorageGB != 5 {
			t.Fatalf("refusal mutated the spec to %+v", db.Spec)
		}
	})

	t.Run("asking below the new floor is a grow-only refusal", func(t *testing.T) {
		db := live(recent)
		_, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{Plan: "1c-2g", StorageGB: 8}, fields, blueprintTestNow)
		conflictOn(t, err, "cannot shrink")
		if db.Spec.Plan != "basic-1gb" || db.Spec.StorageGB != 5 {
			t.Fatalf("refusal mutated the spec to %+v", db.Spec)
		}
	})

	t.Run("declaring effective default or autoscaled diskSizeGB when spec.storageGB is unset or lower is a no-op", func(t *testing.T) {
		diskOnly := map[string]BlueprintField{"diskSizeGB": {}}
		for _, tc := range []struct {
			name      string
			plan      string
			specGB    int32
			allocGB   int32
			declareGB int32
		}{
			{"free default 1 GB", "free", 0, 0, 1},
			{"basic-1gb floor 5 GB", "basic-1gb", 0, 0, 5},
			{"1c-2g floor 10 GB", "1c-2g", 0, 0, 10},
			{"autoscaled high-water 20 GB", "basic-1gb", 10, 20, 20},
		} {
			t.Run(tc.name, func(t *testing.T) {
				db := &appv1alpha1.Database{
					ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "default"},
					Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: tc.plan, StorageGB: tc.specGB},
					Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: tc.allocGB},
				}
				changed, err := ApplyBlueprintDatabaseSpec(db, appv1alpha1.DatabaseSpec{StorageGB: tc.declareGB}, diskOnly, blueprintTestNow)
				if err != nil || changed {
					t.Fatalf("changed=%v err=%v, want no-op", changed, err)
				}
				if db.Spec.StorageGB != tc.specGB {
					t.Fatalf("spec.storageGB = %d, want unchanged %d", db.Spec.StorageGB, tc.specGB)
				}
			})
		}
	})
}

// The plan and the real apply judge a declared diskSizeGB against the plan
// the sync leaves the database on, exactly as the API's combined plan-and-disk
// update does — not against the current plan's floor. Reaching the new
// (smaller) floor on a plan downgrade applies; asking below the current
// size still refuses on both paths and writes nothing.
func TestBlueprintDatabaseApplyJudgesDeclaredSizeAgainstPostSyncPlan(t *testing.T) {
	liveDB := func(plan string, storageGB int32) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name: "dpg-test", Namespace: "default",
				Labels: map[string]string{core.LabelTenant: "tea-a"},
			},
			Spec: appv1alpha1.DatabaseSpec{Name: "db", Plan: plan, Version: "16", StorageGB: storageGB},
		}
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	apply := func(t *testing.T, live *appv1alpha1.Database, want appv1alpha1.DatabaseSpec, fields map[string]BlueprintField) (*appv1alpha1.Database, error) {
		t.Helper()
		svc := &Service{Base: &core.Base{
			Client:    fakeClient(live.DeepCopy()),
			Namespace: "default",
			Workspace: fakeWorkspace{"id-a": "tea-a"},
			Clock:     func() time.Time { return blueprintTestNow },
		}}
		_, err := svc.applyDatabase(ctx, parsedDatabase{name: "db", spec: want, fields: fields}, core.EnvironmentAssignment{}, []appv1alpha1.Database{*live.DeepCopy()})
		var got appv1alpha1.Database
		if getErr := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-test"}, &got); getErr != nil {
			t.Fatalf("get applied database: %v", getErr)
		}
		return &got, err
	}

	fields := map[string]BlueprintField{"plan": {}, "diskSizeGB": {}}
	want := appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-1gb", StorageGB: 5}

	// Preview: ApplyBlueprintDatabaseSpec accepts reaching the new floor.
	probe := liveDB("1c-2g", 0)
	changed, err := ApplyBlueprintDatabaseSpec(probe, want, fields, blueprintTestNow)
	if err != nil || !changed || probe.Spec.Plan != "basic-1gb" {
		t.Fatalf("preview: changed=%v err=%v plan=%q, want the downgrade to basic-1gb", changed, err, probe.Spec.Plan)
	}

	// The real apply verb agrees: 5 GB is the new plan's floor, not a shrink
	// below the old plan's 10 GB floor.
	got, err := apply(t, liveDB("1c-2g", 0), want, fields)
	if err != nil {
		t.Fatalf("apply refused a size at the post-sync floor: %v", err)
	}
	if got.Spec.Plan != "basic-1gb" || postgres.DatabaseStorageHighWater(got) != 5 {
		t.Fatalf("applied plan=%q effective storage=%d, want basic-1gb at 5 GB", got.Spec.Plan, postgres.DatabaseStorageHighWater(got))
	}

	// Control: a declared size below the current size still refuses on the
	// real apply path and writes nothing.
	shrinkFields := map[string]BlueprintField{"diskSizeGB": {}}
	got, err = apply(t, liveDB("basic-1gb", 10), appv1alpha1.DatabaseSpec{Name: "db", StorageGB: 5}, shrinkFields)
	if err == nil {
		t.Fatalf("apply allowed shrinking 10 GB to 5 GB")
	}
	if got.Spec.Plan != "basic-1gb" || got.Spec.StorageGB != 10 {
		t.Fatalf("refused shrink wrote plan=%q storage=%d, want unchanged basic-1gb/10", got.Spec.Plan, got.Spec.StorageGB)
	}
}

// A new Blueprint database takes Render's create sizes: 1 GB or a multiple of
// 5 GB. Render's default for a plan (diskSizeGB omitted) is always one of them.
func TestBlueprintDatabaseCreateStorageStep(t *testing.T) {
	for _, tc := range []struct {
		manifest string
		refused  bool
	}{
		{"databases:\n  - name: odd\n    plan: basic-256mb\n    diskSizeGB: 7\n", true},
		{"databases:\n  - name: step\n    plan: basic-256mb\n    diskSizeGB: 15\n", false},
		{"databases:\n  - name: one\n    plan: free\n    diskSizeGB: 1\n", false},
		{"databases:\n  - name: default\n    plan: basic-256mb\n", false},
	} {
		parsed, err := parseStack(DeployRequest{Manifest: tc.manifest})
		if err != nil {
			t.Fatalf("%q: %v", tc.manifest, err)
		}
		err = checkBlueprintDatabaseCreates(parsed)
		if refused := err != nil; refused != tc.refused {
			t.Fatalf("%q: err=%v, want refused=%v", tc.manifest, err, tc.refused)
		}
		if tc.refused && !strings.Contains(err.Error(), "multiple of 5 GB") {
			t.Fatalf("%q: refusal %v does not name the step", tc.manifest, err)
		}
	}
}
