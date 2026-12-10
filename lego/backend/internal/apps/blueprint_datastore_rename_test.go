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
	"maps"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m959: a Blueprint's hold on its Postgres and Key Value survived only as
// long as their display names did. After a rename outside the file (REST,
// GraphQL, MCP or the dashboard) the Blueprint stopped listing both, the next
// plan read `create` for each, and approving it left the workspace with a
// second, empty, billed database and Key Value. With free plans the plan
// failed instead, on the one-free rule the renamed originals held. On Render
// the next sync overwrites a change made outside the file
// (render.com/docs/infrastructure-as-code), so it renames them back.

// datastoreManifest declares a Postgres db and a Key Value cache on plans.
func datastoreManifest(dbPlan, kvPlan string) string {
	return "databases:\n  - name: db\n    plan: " + dbPlan + "\n" +
		"services:\n  - type: keyvalue\n    name: cache\n    ipAllowList: []\n    plan: " + kvPlan + "\n"
}

// datastoreBlueprint is an approved Blueprint of manifest.
func datastoreBlueprint(t *testing.T, manifest string) (*Service, *fakeBlueprintStore, context.Context, string) {
	t.Helper()
	svc, st, ctx := newOnboardingService(t, manifest)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	return svc, st, ctx, res.Blueprint.ID
}

// onlyDatabase is the workspace's one Postgres.
func onlyDatabase(t *testing.T, svc *Service) appv1alpha1.Database {
	t.Helper()
	var list appv1alpha1.DatabaseList
	if err := svc.Client.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		var names []string
		for _, d := range list.Items {
			names = append(names, d.Name+"="+d.Spec.Name)
		}
		t.Fatalf("databases = %v, want exactly one", names)
	}
	return list.Items[0]
}

// onlyKeyValue is the workspace's one Key Value.
func onlyKeyValue(t *testing.T, svc *Service) appv1alpha1.KeyValue {
	t.Helper()
	var list appv1alpha1.KeyValueList
	if err := svc.Client.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		var names []string
		for _, kv := range list.Items {
			names = append(names, kv.Name+"="+kv.Spec.Name)
		}
		t.Fatalf("key values = %v, want exactly one", names)
	}
	return list.Items[0]
}

// renameOutside renames obj to name as the datastore's rename verb does: its
// display name changes and its id stays.
func renameOutside(t *testing.T, svc *Service, obj client.Object, name string) {
	t.Helper()
	base := obj.DeepCopyObject().(client.Object)
	switch o := obj.(type) {
	case *appv1alpha1.Database:
		o.Spec.Name = name
	case *appv1alpha1.KeyValue:
		o.Spec.Name = name
	default:
		t.Fatalf("renameOutside(%T)", obj)
	}
	if err := svc.Client.Patch(context.Background(), obj, client.MergeFrom(base)); err != nil {
		t.Fatal(err)
	}
}

// renameBothOutside renames the Blueprint's db and cache outside the file and
// returns their ids.
func renameBothOutside(t *testing.T, svc *Service) (dbID, kvID string) {
	t.Helper()
	db, kv := onlyDatabase(t, svc), onlyKeyValue(t, svc)
	renameOutside(t, svc, &db, "db-renamed")
	renameOutside(t, svc, &kv, "cache-renamed")
	return db.Name, kv.Name
}

// wantNameUpdate fails unless action updates name alone, from live to its
// declared name, on id.
func wantNameUpdate(t *testing.T, action BlueprintPlanAction, id, live string) {
	t.Helper()
	if action.Operation != BlueprintPlanUpdate || action.ResourceID != id || len(action.ChangedFields) != 1 ||
		action.ChangedFields[0].Path != "name" || action.ChangedFields[0].From != live || action.ChangedFields[0].To != action.Name {
		t.Fatalf("renamed %s planned %+v, want an update of name alone from %q on %s", action.Name, action, live, id)
	}
}

func TestASyncRenamesItsDatastoresBackInsteadOfCreatingCopies(t *testing.T) {
	for _, plans := range []struct{ name, db, kv string }{
		{"paid", "basic-256mb", "starter"},
		{"free", "free", "free"},
	} {
		t.Run(plans.name, func(t *testing.T) {
			svc, _, ctx, bpID := datastoreBlueprint(t, datastoreManifest(plans.db, plans.kv))
			dbID, kvID := renameBothOutside(t, svc)

			// While renamed, the Blueprint still lists both, by id and live name.
			view, err := svc.GetBlueprintByID(ctx, bpID, "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []BlueprintResource{
				{ID: dbID, Name: "db-renamed", Type: string(BlueprintResourcePostgres)},
				{ID: kvID, Name: "cache-renamed", Type: string(BlueprintResourceKeyValue)},
			} {
				if !slices.Contains(view.Resources, want) {
					t.Errorf("resources %+v do not list %+v", view.Resources, want)
				}
			}

			plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			wantNameUpdate(t, planAction(t, syncActions(t, plan), "db"), dbID, "db-renamed")
			wantNameUpdate(t, planAction(t, syncActions(t, plan), "cache"), kvID, "cache-renamed")

			if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
				t.Fatal(err)
			}
			if db := onlyDatabase(t, svc); db.Name != dbID || db.Spec.Name != "db" {
				t.Fatalf("after the sync the database is %s=%q, want %s=db", db.Name, db.Spec.Name, dbID)
			}
			if kv := onlyKeyValue(t, svc); kv.Name != kvID || kv.Spec.Name != "cache" {
				t.Fatalf("after the sync the key value is %s=%q, want %s=cache", kv.Name, kv.Spec.Name, kvID)
			}
			if again, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || again.PlanningOutcome != PlanningNoChanges {
				t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
			}
		})
	}
}

// Every sync path follows the rename: a manual sync (REST, GraphQL and MCP's
// SyncBlueprint) and a push's auto-sync rename both back too.
func TestEverySyncPathRenamesItsDatastoresBack(t *testing.T) {
	for _, path := range []struct {
		name string
		sync func(ctx context.Context, svc *Service, bpID string)
	}{
		{"manual", func(ctx context.Context, svc *Service, bpID string) {
			if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", "", "", nil); err != nil {
				t.Fatalf("sync: %v", err)
			}
		}},
		{"push", func(ctx context.Context, svc *Service, bpID string) {
			pushTriggeredSync(ctx, svc, "tea-a", ids.BlueprintStorageID(bpID))
		}},
	} {
		t.Run(path.name, func(t *testing.T) {
			svc, _, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
			dbID, kvID := renameBothOutside(t, svc)
			path.sync(ctx, svc, bpID)
			if db := onlyDatabase(t, svc); db.Name != dbID || db.Spec.Name != "db" {
				t.Fatalf("after the sync the database is %s=%q, want %s=db", db.Name, db.Spec.Name, dbID)
			}
			if kv := onlyKeyValue(t, svc); kv.Name != kvID || kv.Spec.Name != "cache" {
				t.Fatalf("after the sync the key value is %s=%q, want %s=cache", kv.Name, kv.Spec.Name, kvID)
			}
		})
	}
}

// A renamed datastore whose declared plan also changed plans one update
// naming name and plan together, and the sync writes both.
func TestASyncRenamesItsDatabaseBackAndWritesItsChangedPlan(t *testing.T) {
	svc, _, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
	db := onlyDatabase(t, svc)
	renameOutside(t, svc, &db, "db-renamed")
	svc.GitFetcher = fakeBlueprintFetcher{contents: datastoreManifest("basic-1gb", "starter")}

	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	action := planAction(t, syncActions(t, plan), "db")
	var paths []string
	for _, c := range action.ChangedFields {
		paths = append(paths, c.Path)
	}
	if action.Operation != BlueprintPlanUpdate || action.ResourceID != db.Name || !slices.Equal(paths, []string{"name", "plan"}) {
		t.Fatalf("renamed database with a changed plan planned %+v, want an update of [name plan] on %s", action, db.Name)
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := onlyDatabase(t, svc); got.Name != db.Name || got.Spec.Name != "db" || got.Spec.Plan != "basic-1gb" {
		t.Fatalf("after the sync the database is %s=%q on %s, want %s=db on basic-1gb", got.Name, got.Spec.Name, got.Spec.Plan, db.Name)
	}
}

// A declared name another datastore took after the rename cannot be given
// back, and adopting that one would leave the Blueprint's own unmanaged: the
// plan and the sync refuse, naming both, and nothing is written.
func TestASyncRefusesWhenItsDatastoresNameWasTakenMeanwhile(t *testing.T) {
	svc, _, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
	db := onlyDatabase(t, svc)
	renameOutside(t, svc, &db, "db-renamed")
	other := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-other", Namespace: db.Namespace, Labels: core.TenantLabels("tea-a")},
		Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-256mb"},
	}
	if err := svc.Client.Create(ctx, other); err != nil {
		t.Fatal(err)
	}

	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if plan.PlanningOutcome != PlanningFailed || len(plan.Notices) == 0 ||
		!strings.Contains(plan.Notices[0].Message, db.Name) || !strings.Contains(plan.Notices[0].Message, other.Name) {
		t.Fatalf("plan = %+v, want a failed plan naming %s and %s", plan, db.Name, other.Name)
	}
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", "", "", nil); err == nil || !strings.Contains(err.Error(), other.Name) {
		t.Fatalf("sync err = %v, want the refusal naming %s", err, other.Name)
	}
	var list appv1alpha1.DatabaseList
	if err := svc.Client.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, d := range list.Items {
		names[d.Name] = d.Spec.Name
	}
	if want := map[string]string{db.Name: "db-renamed", other.Name: "db"}; !maps.Equal(names, want) {
		t.Fatalf("databases after the refusal = %v, want %v", names, want)
	}
}

// A datastore dropped from the file while renamed is detached by its id
// under its live name: the plan says so, and approving it keeps the
// datastore and ends the Blueprint's management of it.
func TestASyncDetachesADroppedRenamedDatastoreByItsID(t *testing.T) {
	svc, st, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
	db := onlyDatabase(t, svc)
	renameOutside(t, svc, &db, "db-renamed")
	svc.GitFetcher = fakeBlueprintFetcher{contents: "services:\n  - type: keyvalue\n    name: cache\n    ipAllowList: []\n    plan: starter\n"}

	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	detach := planAction(t, syncActions(t, plan), "db-renamed")
	if detach.Operation != BlueprintPlanDetach || detach.Kind != BlueprintResourcePostgres || detach.ResourceID != db.Name {
		t.Fatalf("dropped renamed database planned %+v, want a detach of %s", detach, db.Name)
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	kept := onlyDatabase(t, svc)
	if kept.Name != db.Name || kept.Spec.Name != "db-renamed" || kept.Labels[core.LabelBlueprint] != "" {
		t.Fatalf("after the detach the database is %s=%q labelled %q, want %s=db-renamed with no Blueprint", kept.Name, kept.Spec.Name, kept.Labels[core.LabelBlueprint], db.Name)
	}
	claims, err := st.ListBlueprintResourceClaims(ctx, "tea-a", ids.BlueprintStorageID(bpID))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claims {
		if c.Kind == store.BlueprintClaimDatabase {
			t.Fatalf("after the detach the Blueprint still claims %+v", c)
		}
	}
	if again, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}

// A datastore renamed outside the file whose entry omits plan is priced on
// the plan it keeps, as the sync leaves it, never on the create default.
func TestARenamedDatabaseIsPricedOnItsKeptPlan(t *testing.T) {
	svc, _, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
	db := onlyDatabase(t, svc)
	renameOutside(t, svc, &db, "db-renamed")
	planless := "databases:\n  - name: db\n" +
		"services:\n  - type: keyvalue\n    name: cache\n    ipAllowList: []\n    plan: starter\n"

	v, err := svc.ValidateBlueprint(ctx, "tea-a", planless, bpID)
	if err != nil || !v.Valid || v.EstimatedPricing == nil {
		t.Fatalf("validate = %+v err=%v, want valid with an estimate", v, err)
	}
	wantNameUpdate(t, planAction(t, v.Plan.Actions, "db"), db.Name, "db-renamed")
	var tier string
	for _, line := range v.EstimatedPricing.Lines {
		if line.Name == "db" {
			tier = line.Tier
		}
	}
	if tier != "basic-256mb" {
		t.Fatalf("estimate lines %+v price db on %q, want its kept basic-256mb", v.EstimatedPricing.Lines, tier)
	}
}

// A claim recorded before claims carried ids still resolves by name, and
// the next plan records its id even when the sync changes nothing, so a
// rename after it is followed.
func TestAClaimWithoutAnIDLearnsItAtTheNextPlan(t *testing.T) {
	svc, st, ctx, bpID := datastoreBlueprint(t, datastoreManifest("basic-256mb", "starter"))
	st.mu.Lock()
	st.claimIDs = nil
	st.mu.Unlock()
	db, kv := onlyDatabase(t, svc), onlyKeyValue(t, svc)

	view, err := svc.GetBlueprintByID(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []BlueprintResource{
		{ID: db.Name, Name: "db", Type: string(BlueprintResourcePostgres)},
		{ID: kv.Name, Name: "cache", Type: string(BlueprintResourceKeyValue)},
	} {
		if !slices.Contains(view.Resources, want) {
			t.Errorf("resources %+v do not list %+v", view.Resources, want)
		}
	}
	if plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || plan.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("plan = %+v err=%v, want no_changes", plan, err)
	}

	dbID, kvID := renameBothOutside(t, svc)
	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	wantNameUpdate(t, planAction(t, syncActions(t, plan), "db"), dbID, "db-renamed")
	wantNameUpdate(t, planAction(t, syncActions(t, plan), "cache"), kvID, "cache-renamed")
}
