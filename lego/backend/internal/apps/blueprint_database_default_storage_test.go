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
	"fmt"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Blueprint reference, blueprint-spec § diskSizeGB (read 2026-12-28),
// of an entry that names no size: "For a new database, Render sets the disk size
// based on plan", and "For an existing database, Render retains the current disk
// size". Storage is billed and never shrinks, so both halves are pinned here
// (w3-routine/294).

// defaultStorageByPlan is Render's table on bex's plans, with the monthly price
// of a new database at that size.
var defaultStorageByPlan = map[string]struct {
	storageGB int32
	monthly   string
}{
	"free":        {1, "0.00"},
	"basic-256mb": {15, "7.35"},
	"basic-1gb":   {15, "16.45"},
	"1c-2g":       {100, "49.00"},
	"pro-4gb":     {100, "59.50"},
	"basic-4gb":   {15, "55.65"},
}

// sizelessDatabase is a file whose one database, db, names no diskSizeGB.
func sizelessDatabase(plan, more string) string {
	manifest := "databases:\n  - name: db\n"
	if plan != "" {
		manifest += "    plan: " + plan + "\n"
	}
	return manifest + more
}

func TestANewBlueprintDatabaseWithoutASizeGetsRendersDefault(t *testing.T) {
	plans := map[string]string{"": "basic-256mb"} // the file's spelling -> the plan
	for _, id := range tiers.Postgres.IDs() {
		plans[id] = id
		plans[tiers.PostgresSpecID(id)] = id
	}
	for spelling, plan := range plans {
		t.Run("plan="+spelling, func(t *testing.T) {
			want, ok := defaultStorageByPlan[plan]
			if !ok {
				t.Fatalf("plan %q has no size in Render's table here: add it", plan)
			}
			svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
			manifest := sizelessDatabase(spelling, "")
			est := estimateOf(t, svc, manifest)
			if est.TotalUSD != want.monthly {
				t.Errorf("estimate = %+v, want %s a month", est, want.monthly)
			}
			for _, line := range est.Lines {
				if line.StorageGB != want.storageGB {
					t.Errorf("line = %+v, want %d GB", line, want.storageGB)
				}
			}
			if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: manifest}); err != nil {
				t.Fatal(err)
			}
			if got := onlyDatabase(t, svc).Spec; got.Plan != plan || got.StorageGB != want.storageGB {
				t.Errorf("created %s with %d GB, want %s with %d GB", got.Plan, got.StorageGB, plan, want.storageGB)
			}
		})
	}
}

// Render's own example database: read replicas need 10 GB, and 0.5c-1g without
// a diskSizeGB has 15 (blueprint-spec § databases, "elephant").
func TestANewBlueprintDatabaseWithReplicasNeedsNoSize(t *testing.T) {
	svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	manifest := sizelessDatabase("0.5c-1g", "    readReplicas:\n      - name: db-replica\n")
	if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	if got := onlyDatabase(t, svc).Spec; got.StorageGB != 15 || len(got.ReadReplicas) != 1 {
		t.Errorf("created %+v, want 15 GB and one replica", got)
	}
}

func TestASyncWithoutASizeNeverResizesAnExistingDatabase(t *testing.T) {
	sizes := []struct {
		name            string
		spec, allocated int32
	}{
		// Every shape a stored size takes: none (created before a create
		// stored one), a small one, one the operator grew.
		{"unset", 0, 0},
		{"unset and allocated", 0, 1},
		{"1 GB", 1, 1},
		{"5 GB", 5, 5},
		{"autoscaled past the default", 1, 150},
	}
	for _, plan := range tiers.Postgres.IDs() {
		for _, size := range sizes {
			if plan == "free" && max(size.spec, size.allocated) > 1 {
				continue // Free is fixed at 1 GB
			}
			for _, declared := range []string{"", plan} {
				t.Run(fmt.Sprintf("%s %s plan=%s", plan, size.name, declared), func(t *testing.T) {
					live := &appv1alpha1.Database{
						ObjectMeta: metav1.ObjectMeta{Name: "dpg-kept", Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a"}},
						Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: plan, StorageGB: size.spec},
						Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: size.allocated},
					}
					svc := &Service{Base: &core.Base{Client: fakeClient(live), Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}}
					kept := tiers.Postgres.EffectiveStorageGB(plan, size.spec, size.allocated)
					before := onlyDatabase(t, svc)

					// Nothing else in the file changes the database: no
					// planned change, the kept size priced, nothing written.
					same := sizelessDatabase(declared, "")
					v, err := svc.ValidateBlueprint(paidGateContext(), "", same, "")
					if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 || len(v.Plan.Actions[0].ChangedFields) != 0 || v.Plan.Actions[0].Operation == BlueprintPlanUpdate {
						t.Fatalf("validate = %+v, %v; want no planned change", v, err)
					}
					for _, line := range v.EstimatedPricing.Lines {
						if line.StorageGB != kept {
							t.Errorf("priced at %d GB, want the %d GB it has", line.StorageGB, kept)
						}
					}
					if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: same}); err != nil {
						t.Fatal(err)
					}
					if after := onlyDatabase(t, svc); !reflect.DeepEqual(after, before) {
						t.Fatalf("the sync wrote the database:\n before: %+v\n  after: %+v", before, after)
					}

					// A sync that does write it leaves the size alone.
					write := sizelessDatabase(declared, "    ipAllowList: [{source: 203.0.113.0/24, description: office}]\n")
					if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: write}); err != nil {
						t.Fatal(err)
					}
					after := onlyDatabase(t, svc)
					if len(after.Spec.IPAllowList) != 1 {
						t.Fatalf("the sync did not write its change: %+v", after.Spec)
					}
					if after.Spec.StorageGB != size.spec || after.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] != "" {
						t.Errorf("the sync set %d GB (%v), want the stored %d GB", after.Spec.StorageGB, after.Annotations, size.spec)
					}
				})
			}
		}
	}
}

// A plan change is no new database: neither the new plan's default nor any floor
// comes with it, in the plan review, the price or the sync (w3-routine/298). A
// file that names the 1 GB the database has reads the same.
func TestAPlanChangeKeepsTheDatabasesSize(t *testing.T) {
	for _, plan := range tiers.Postgres.IDs() {
		if plan == "free" || plan == "basic-256mb" {
			continue
		}
		for _, size := range []struct{ spec, allocated int32 }{{1, 0}, {1, 1}, {0, 1}} {
			for _, declared := range []string{"", "    diskSizeGB: 1\n"} {
				t.Run(fmt.Sprintf("%s %+v %s", plan, size, strings.TrimSpace(declared)), func(t *testing.T) {
					live := &appv1alpha1.Database{
						ObjectMeta: metav1.ObjectMeta{Name: "dpg-moved", Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a"}},
						Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-256mb", StorageGB: size.spec},
						Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: size.allocated},
					}
					svc := &Service{Base: &core.Base{Client: fakeClient(live), Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}}
					moved := sizelessDatabase(plan, declared)
					v, err := svc.ValidateBlueprint(paidGateContext(), "", moved, "")
					if err != nil || !v.Valid || len(v.Plan.Actions) != 1 || !reflect.DeepEqual(fieldPaths(v.Plan.Actions[0].ChangedFields), []string{"plan"}) {
						t.Fatalf("validate = %+v, %v; want the plan as the only change", v, err)
					}
					if len(v.EstimatedPricing.Lines) != 1 || v.EstimatedPricing.Lines[0].StorageGB != 1 {
						t.Errorf("priced %+v, want one line with the 1 GB it has", v.EstimatedPricing.Lines)
					}
					if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: moved}); err != nil {
						t.Fatal(err)
					}
					got := onlyDatabase(t, svc)
					if got.Spec.Plan != plan || got.Spec.StorageGB != size.spec || got.Annotations[appv1alpha1.AnnotationStorageIncreasedAt] != "" {
						t.Errorf("synced to %+v (%v), want %s with the stored %d GB", got.Spec, got.Annotations, plan, size.spec)
					}
				})
			}
		}
	}
}

// A new database may be 1 GB on any plan, and the next sync changes nothing.
func TestANewBlueprintDatabaseIsTheSizeItNames(t *testing.T) {
	for _, plan := range tiers.Postgres.IDs() {
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		manifest := sizelessDatabase(plan, "    diskSizeGB: 1\n")
		for _, line := range estimateOf(t, svc, manifest).Lines {
			if line.StorageGB != 1 {
				t.Errorf("%s: priced at %d GB, want 1", plan, line.StorageGB)
			}
		}
		if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("%s: %v", plan, err)
		}
		if got := onlyDatabase(t, svc).Spec.StorageGB; got != 1 {
			t.Errorf("%s: created with %d GB, want 1", plan, got)
		}
		v, err := svc.ValidateBlueprint(paidGateContext(), "", manifest, "")
		if err != nil || !v.Valid || len(v.Plan.Actions) != 1 || len(v.Plan.Actions[0].ChangedFields) != 0 {
			t.Errorf("%s: the next sync = %+v, %v; want no change", plan, v, err)
		}
	}
}

// A Blueprint's own later sync, the one auto-sync runs, keeps a database it
// created before it stored a size.
func TestABlueprintsSyncKeepsADatabaseItCreatedSmaller(t *testing.T) {
	svc, _ := ownershipService(t)
	ctx := ownershipCtx()
	svc.GitFetcher = fakeBlueprintFetcher{contents: sizelessDatabase("1c-2g", "")}
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/kept", Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	db := onlyDatabase(t, svc)
	db.Spec.StorageGB = 0
	if err := svc.Client.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: sizelessDatabase("1c-2g", "    connectionPool: pgbouncer\n")}
	if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := onlyDatabase(t, svc).Spec; !got.Pooler || got.StorageGB != 0 {
		t.Errorf("after the sync: pooler %v, %d GB stored; want the pooler and no stored size", got.Pooler, got.StorageGB)
	}
}

// Only an omitted diskSizeGB takes the default: an empty or zero one is refused
// for a new and an existing database alike, so neither can stand for a size.
func TestAnEmptyOrZeroDiskSizeIsRefused(t *testing.T) {
	for _, value := range []string{"", " null", " 0"} {
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		manifest := sizelessDatabase("basic-1gb", "    diskSizeGB:"+value+"\n")
		v, err := svc.ValidateBlueprint(paidGateContext(), "", manifest, "")
		if err != nil || v.Valid || len(v.Errors) != 1 || ptrValue(v.Errors[0].Path) != "databases[0].diskSizeGB" {
			t.Errorf("diskSizeGB:%s: validate = %+v, %v; want it refused at the field", value, v, err)
		}
	}
}

// Generate Blueprint writes the size a database has whenever a new database from
// the entry would get another, so the file makes the same one here and on Render.
func TestAGeneratedBlueprintMakesADatabaseOfTheSameSize(t *testing.T) {
	for _, tc := range []struct {
		plan            string
		spec, allocated int32
		size            int32
		written         bool
	}{
		{plan: "free", size: 1},
		{plan: "basic-256mb", size: 1, written: true}, // a create that named no size
		{plan: "basic-256mb", spec: 1, allocated: 1, size: 1, written: true},
		{plan: "basic-256mb", spec: 1, allocated: 5, size: 5, written: true}, // autoscaled
		{plan: "basic-256mb", spec: 15, allocated: 15, size: 15},
		{plan: "basic-1gb", size: 5, written: true},
		{plan: "basic-1gb", spec: 100, size: 100, written: true},
		{plan: "1c-2g", spec: 15, size: 15, written: true},
		{plan: "1c-2g", spec: 100, size: 100},
	} {
		t.Run(fmt.Sprintf("%s %d GB", tc.plan, tc.size), func(t *testing.T) {
			live := &appv1alpha1.Database{
				ObjectMeta: metav1.ObjectMeta{Name: "dpg-source", Namespace: "tea-a", Labels: map[string]string{core.LabelTenant: "tea-a"}},
				Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: tc.plan, Version: "18", StorageGB: tc.spec},
				Status:     appv1alpha1.DatabaseStatus{AllocatedStorageGB: tc.allocated},
			}
			source := &Service{Base: &core.Base{Client: fakeClient(live), Namespace: "default", Workspace: fakeWorkspace{"identity-a": "tea-a"}}}
			out, err := source.GenerateBlueprint(paidGateContext(), GenerateBlueprintRequest{PostgresIDs: []string{"dpg-source"}})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out.Manifest, fmt.Sprintf("diskSizeGB: %d\n", tc.size)); got != tc.written || strings.Contains(out.Manifest, "diskSizeGB") != tc.written {
				t.Errorf("diskSizeGB written = %v, want %v:\n%s", got, tc.written, out.Manifest)
			}
			// Against its source it changes nothing.
			if v, err := source.ValidateBlueprint(paidGateContext(), "", out.Manifest, ""); err != nil || !v.Valid || len(v.Plan.Actions) != 1 || len(v.Plan.Actions[0].ChangedFields) != 0 {
				t.Errorf("validate beside its source = %+v, %v; want no change", v, err)
			}
			// In an empty workspace it makes the size it came from.
			copied, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
			for _, line := range estimateOf(t, copied, out.Manifest).Lines {
				if line.StorageGB != tc.size {
					t.Errorf("the copy is priced at %d GB, want %d", line.StorageGB, tc.size)
				}
			}
			if _, err := copied.DeployStack(paidGateContext(), DeployRequest{Manifest: out.Manifest}); err != nil {
				t.Fatal(err)
			}
			if got := onlyDatabase(t, copied).Spec.StorageGB; got != tc.size {
				t.Errorf("the copy is created with %d GB, want %d", got, tc.size)
			}
		})
	}
}

// A Free database that grew past 1 GB before Free's storage was fixed exports no
// size: a new Free database cannot have it.
func TestAGeneratedBlueprintLeavesOutAGrownFreeDatabasesSize(t *testing.T) {
	entry := generateDatabaseEntry(&appv1alpha1.Database{
		Spec:   appv1alpha1.DatabaseSpec{Name: "db", Plan: "free"},
		Status: appv1alpha1.DatabaseStatus{AllocatedStorageGB: 5},
	})
	if size, written := entry["diskSizeGB"]; written {
		t.Errorf("diskSizeGB: %v written for a Free database, want it left out", size)
	}
}
