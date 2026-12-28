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
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// recreateManifest declares one service with no manual env vars, so approval
// needs no values.
const recreateManifest = `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: docker.io/library/nginx:1.27
`

// apiServerDryRuns gives the fake client's dry-run create the API server's
// last check, which the fake skips: storage refuses a name another object
// still holds — one whose deletion is still finishing included ("object is
// being deleted: … already exists") — after admission passed (w2/m256 t014).
type apiServerDryRuns struct{ client.Client }

func (c apiServerDryRuns) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	var o client.CreateOptions
	o.ApplyOptions(opts)
	if slices.Contains(o.DryRun, metav1.DryRunAll) && obj.GetName() != "" {
		held := obj.DeepCopyObject().(client.Object)
		if err := c.Get(ctx, client.ObjectKeyFromObject(obj), held); err == nil {
			gr := schema.GroupResource{Group: "app.bex.co", Resource: "apps"}
			if !held.GetDeletionTimestamp().IsZero() {
				return apierrors.NewAlreadyExists(gr, "object is being deleted: "+obj.GetName())
			}
			return apierrors.NewAlreadyExists(gr, obj.GetName())
		}
	}
	return c.Client.Create(ctx, obj, opts...)
}

// failingAppLists fails every App list while failing is set: the workspace's
// current resources cannot be read, so a plan cannot be made.
type failingAppLists struct {
	client.Client
	failing *atomic.Bool
}

var errAppListDown = errors.New("apps list unavailable")

func (c failingAppLists) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, apps := list.(*appv1alpha1.AppList); apps && c.failing.Load() {
		return errAppListDown
	}
	return c.Client.List(ctx, list, opts...)
}

// holdAppFinalizer gives the service's App the operator's finalizer, so a
// delete leaves it Terminating while the teardown runs (w3/m81).
func holdAppFinalizer(t *testing.T, ctx context.Context, cl client.Client, key client.ObjectKey) {
	t.Helper()
	a := &appv1alpha1.App{}
	if err := cl.Get(ctx, key, a); err != nil {
		t.Fatal(err)
	}
	controllerutil.AddFinalizer(a, "app.bex.co/finalizer")
	if err := cl.Update(ctx, a); err != nil {
		t.Fatal(err)
	}
}

// releaseAppFinalizer ends the teardown: the App object goes away.
func releaseAppFinalizer(t *testing.T, ctx context.Context, cl client.Client, key client.ObjectKey) {
	t.Helper()
	a := &appv1alpha1.App{}
	if err := cl.Get(ctx, key, a); err != nil {
		t.Fatal(err)
	}
	controllerutil.RemoveFinalizer(a, "app.bex.co/finalizer")
	if err := cl.Update(ctx, a); err != nil {
		t.Fatal(err)
	}
}

// manageAs makes the live resource kind/name of tea-a the Blueprint bpID's, as
// an apply that wrote it leaves it, with its claim and its label: a plan finds
// no changes for a `created` Blueprint only over resources it already manages,
// since one that no Blueprint manages is associated (w36/m950).
func manageAs(t *testing.T, svc *Service, bpID string, kind store.BlueprintClaimKind, name string) {
	t.Helper()
	ctx, bpID := context.Background(), ids.BlueprintStorageID(bpID)
	if err := svc.Blueprints.ClaimBlueprintResource(ctx, "tea-a", kind, name, bpID, ""); err != nil {
		t.Fatal(err)
	}
	snap := &workspaceSnapshot{s: svc, tenantID: "tea-a"}
	services, errServices := snap.services(ctx)
	carriers, errCarriers := snap.buildSources(ctx)
	databases, errDatabases := snap.databases(ctx)
	keyValues, errKeyValues := snap.keyValues(ctx)
	if err := errors.Join(errServices, errCarriers, errDatabases, errKeyValues); err != nil {
		t.Fatal(err)
	}
	live := map[store.BlueprintResourceKey]client.Object{}
	for name, app := range services {
		live[store.BlueprintResourceKey{Kind: store.BlueprintClaimService, Name: name}] = app
	}
	for name, carrier := range carriers {
		live[store.BlueprintResourceKey{Kind: store.BlueprintClaimBuildSource, Name: name}] = carrier
	}
	for i := range databases.Items {
		live[store.BlueprintResourceKey{Kind: store.BlueprintClaimDatabase, Name: databases.Items[i].Spec.Name}] = &databases.Items[i]
	}
	for i := range keyValues.Items {
		live[store.BlueprintResourceKey{Kind: store.BlueprintClaimKeyValue, Name: keyValues.Items[i].Spec.Name}] = &keyValues.Items[i]
	}
	obj := live[store.BlueprintResourceKey{Kind: kind, Name: name}]
	if obj == nil {
		t.Fatalf("no live %s %q", kind, name)
	}
	if err := svc.labelBlueprintOwnership(ctx, bpID, obj); err != nil {
		t.Fatal(err)
	}
}

func plannedActions(res BlueprintPlanResult) string {
	if res.Sync == nil {
		return ""
	}
	parts := make([]string, 0, len(res.Sync.Actions))
	for _, a := range res.Sync.Actions {
		parts = append(parts, string(a.Operation)+" "+string(a.Kind)+" "+a.Name)
	}
	return strings.Join(parts, ", ")
}

// recreatedDuringTeardown connects a Blueprint, applies it, disconnects it,
// deletes its service with the App's finalizer held, and connects the
// Blueprint again: the new plan creates the service while its old App is
// still being torn down. It returns the new Blueprint's id and the App key.
func recreatedDuringTeardown(t *testing.T) (*Service, *fakeBlueprintStore, context.Context, string, client.ObjectKey) {
	t.Helper()
	svc, st, ctx := newOnboardingService(t, recreateManifest)
	// The production 500: the plan's dry-run create of the re-created App
	// met the deleted App's name, still held by its teardown.
	svc.Client = apiServerDryRuns{svc.Client}
	req := RenderCreateBlueprintRequest{Name: "qa-bp", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}}
	first, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, first.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	key := appKey(t, svc, "api")
	holdAppFinalizer(t, ctx, svc.Client, key)

	if err := svc.DisconnectBlueprint(ctx, first.Blueprint.ID, "tea-a"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "api"); err != nil {
		t.Fatalf("delete the service: %v", err)
	}
	if _, err := svc.Get(ctx, "api"); err == nil {
		t.Fatal("the deleted service still reads; the test needs it gone from GET")
	}

	again, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	// A new Blueprint with its own id: the deleted one's row is not revived
	// (w8/m153).
	if again.Blueprint.ID == first.Blueprint.ID {
		t.Fatalf("re-create reused the deleted Blueprint's row %s", first.Blueprint.ID)
	}
	if again.PlanningOutcome != PlanningPlanned || plannedActions(again) != "create service api" {
		t.Fatalf("re-create plan = %s %q, want planned with create service api", again.PlanningOutcome, plannedActions(again))
	}
	if again.Blueprint.Status != store.BlueprintStatusCreated {
		t.Fatalf("re-created status = %q, want created", again.Blueprint.Status)
	}
	return svc, st, ctx, again.Blueprint.ID, key
}

func TestRecreatedBlueprintPlansADeletedServiceAsCreate(t *testing.T) {
	svc, st, ctx, againID, key := recreatedDuringTeardown(t)
	// Approving while the deleted App still tears down re-creates the service
	// at once, as on Render, under its own App object beside the old one
	// (w2/m365); the old App finishes on its own.
	approved, err := svc.ApproveBlueprint(ctx, againID, "tea-a", "", nil)
	if err != nil {
		t.Fatalf("approve during the teardown = %v, want the service re-created at once", err)
	}
	if approved.State != store.BlueprintSyncStateSuccess {
		t.Fatalf("approved = %+v, want success", approved)
	}
	deleting, live := liveAndDeleting(t, svc.Client, "api")
	if len(live) != 1 || deleting != 1 || !strings.HasPrefix(live[0].Name, key.Name+"-") {
		t.Fatalf("api Apps: live %v, %d deleting; want a new %s-xxxx beside the old %s", live, deleting, key.Name, key.Name)
	}
	if b := st.blueprints[ids.BlueprintStorageID(againID)]; b.Status != store.BlueprintStatusInSync {
		t.Errorf("status after approval = %q, want in_sync", b.Status)
	}
	// The old App's teardown then finishes without touching the new one.
	releaseAppFinalizer(t, ctx, svc.Client, key)
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: key.Namespace, Name: live[0].Name}, &appv1alpha1.App{}); err != nil {
		t.Fatalf("the re-created App after the old teardown: %v", err)
	}
}

// A plain sync of an in-sync Blueprint re-creates a service deleted since its
// last sync, through the same current-state resolution the plan uses.
func TestBlueprintSyncRecreatesADeletedService(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, recreateManifest)
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "s", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, "api"); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.PlanBlueprint(ctx, res.Blueprint.ID, "tea-a")
	if err != nil || plannedActions(plan) != "create service api" {
		t.Fatalf("plan after the delete = %q err=%v, want create service api", plannedActions(plan), err)
	}
	if _, err := svc.SyncBlueprint(ctx, res.Blueprint.ID, "tea-a", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.Client.Get(ctx, appKey(t, svc, "api"), &appv1alpha1.App{}); err != nil {
		t.Fatalf("sync did not re-create api: %v", err)
	}
}

// w36/m950 (w34-routine/447): a re-created Blueprint whose resources still
// match its file, left to no Blueprint by the disconnect, plans Render's
// association of each ("Associate web service api with this Blueprint") and
// waits for approval, where it used to settle no_changes with nothing
// claimed. Approve claims and labels the service and opens no deploy; the
// Blueprint then lists it, a second Blueprint naming it is refused, and its
// next plan finds no changes.
func TestReCreatedBlueprintPlansTheAssociationOfItsResources(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, recreateManifest)
	rec := &recordingStore{}
	svc.Store = rec
	req := RenderCreateBlueprintRequest{Name: "qa-bp", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}}
	first, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApproveBlueprint(ctx, first.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.DisconnectBlueprint(ctx, first.Blueprint.ID, "tea-a"); err != nil {
		t.Fatal(err)
	}
	before := getTenantApp(t, svc.Client, "tea-a", "api")
	creates, deploys := len(rec.appCreates), len(rec.deployCalls)

	again, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if again.PlanningOutcome != PlanningPlanned || plannedActions(again) != "associate service api" || again.Blueprint.Status != store.BlueprintStatusCreated {
		t.Fatalf("re-create = %s %q status %q, want planned associate service api, created", again.PlanningOutcome, plannedActions(again), again.Blueprint.Status)
	}
	if action := again.Sync.Actions[0]; action.ResourceID == "" || len(action.ChangedFields) != 0 {
		t.Fatalf("association = %+v, want the service's id and no changed field", action)
	}
	bpID := ids.BlueprintStorageID(again.Blueprint.ID)
	if owner := st.claims[claimKey("tea-a", store.BlueprintClaimService, "api")]; owner != "" {
		t.Fatalf("the plan claimed api for %q before approval", owner)
	}

	approved, err := svc.ApproveBlueprint(ctx, again.Blueprint.ID, "tea-a", again.Sync.ID, nil)
	if err != nil || approved.ID != again.Sync.ID || approved.State != store.BlueprintSyncStateSuccess {
		t.Fatalf("approve = %+v err=%v, want the association applied", approved, err)
	}
	if len(rec.appCreates) != creates || len(rec.deployCalls) != deploys {
		t.Errorf("the association created %d services and opened %d deploys, want none", len(rec.appCreates)-creates, len(rec.deployCalls)-deploys)
	}
	after := getTenantApp(t, svc.Client, "tea-a", "api")
	if owner := st.claims[claimKey("tea-a", store.BlueprintClaimService, "api")]; owner != bpID || after.Labels[core.LabelBlueprint] != bpID {
		t.Fatalf("api claimed by %q, labelled %q; want both %q", owner, after.Labels[core.LabelBlueprint], bpID)
	}
	if after.Generation != before.Generation || after.Spec.RestartedAt != before.Spec.RestartedAt || !reflect.DeepEqual(after.Spec, before.Spec) {
		t.Errorf("the association changed api: generation %d -> %d, spec %+v -> %+v", before.Generation, after.Generation, before.Spec, after.Spec)
	}
	read, err := svc.GetBlueprintByID(ctx, again.Blueprint.ID, "tea-a")
	if err != nil || len(read.Resources) != 1 || read.Resources[0].Name != "api" || read.Status != store.BlueprintStatusInSync {
		t.Fatalf("get_blueprint = status %q resources %+v err=%v, want in_sync listing api", read.Status, read.Resources, err)
	}
	if page, err := svc.GetBlueprintSync(ctx, again.Blueprint.ID, "tea-a", again.Sync.ID); err != nil || len(page.ActionStates) != 1 || page.ActionStates[0].State != store.BlueprintSyncStateSuccess {
		t.Fatalf("sync page = %+v %+v err=%v, want the association succeeded", page.Actions, page.ActionStates, err)
	}

	req.Name = "qa-bp-2"
	second, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil || second.PlanningOutcome != PlanningFailed || len(second.Notices) != 1 || !strings.Contains(second.Notices[0].Message, again.Blueprint.ID) {
		t.Fatalf("a second Blueprint over api = %s %+v err=%v, want a failed plan naming %s", second.PlanningOutcome, second.Notices, err, again.Blueprint.ID)
	}
	replanned, err := svc.PlanBlueprint(ctx, again.Blueprint.ID, "tea-a")
	if err != nil || replanned.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan of the associated Blueprint = %+v err=%v, want no_changes", replanned, err)
	}
}

// w2/m256 t014: a create whose plan cannot be made is all-or-nothing, also
// when it follows a deleted Blueprint on the same source: the deleted row is
// left as it was, the failed create leaves no row of its own, and the retry is
// a new Blueprint (w8/m153; the deleted row used to be revived and restored).
func TestCreateAfterADeleteWhosePlanFailsLeavesOnlyTheDeletedRow(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, recreateManifest)
	failing := &atomic.Bool{}
	svc.Client = failingAppLists{Client: svc.Client, failing: failing}
	req := RenderCreateBlueprintRequest{Name: "qa-bp", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}}
	first, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DisconnectBlueprint(ctx, first.Blueprint.ID, "tea-a"); err != nil {
		t.Fatal(err)
	}
	id := ids.BlueprintStorageID(first.Blueprint.ID)
	before := st.blueprints[id]

	failing.Store(true)
	req.Name = "qa-bp-2"
	if _, err := svc.CreatePlannedBlueprint(ctx, req); !errors.Is(err, errAppListDown) {
		t.Fatalf("re-create while the workspace is unreadable: err = %v, want %v", err, errAppListDown)
	}
	if got := st.blueprints[id]; got.Status != "disconnected" || got.Name != before.Name || len(st.blueprints) != 1 {
		t.Fatalf("after the failed re-create: %d rows, the deleted one %q %q; want only it, still disconnected %q",
			len(st.blueprints), got.Status, got.Name, before.Name)
	}

	failing.Store(false)
	again, err := svc.CreatePlannedBlueprint(ctx, req)
	if err != nil {
		t.Fatalf("retrying the re-create: %v", err)
	}
	if again.Blueprint.ID == first.Blueprint.ID || again.PlanningOutcome != PlanningPlanned || again.Blueprint.Name != "qa-bp-2" {
		t.Fatalf("retry = %s %s %q, want a new Blueprint planned as qa-bp-2", again.Blueprint.ID, again.PlanningOutcome, again.Blueprint.Name)
	}
	if got := st.blueprints[id]; got.Status != "disconnected" || got.Name != before.Name {
		t.Fatalf("the retry changed the deleted row: %q %q", got.Status, got.Name)
	}
}

// A first create whose plan cannot be made leaves no row at all.
func TestCreateWhosePlanFailsLeavesNoRow(t *testing.T) {
	svc, st, ctx := newOnboardingService(t, recreateManifest)
	failing := &atomic.Bool{}
	failing.Store(true)
	svc.Client = failingAppLists{Client: svc.Client, failing: failing}
	req := RenderCreateBlueprintRequest{Name: "qa-bp", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}}
	if _, err := svc.CreatePlannedBlueprint(ctx, req); !errors.Is(err, errAppListDown) {
		t.Fatalf("create: err = %v, want %v", err, errAppListDown)
	}
	if len(st.blueprints) != 0 {
		t.Fatalf("the failed create left %d Blueprint rows", len(st.blueprints))
	}
	failing.Store(false)
	if res, err := svc.CreatePlannedBlueprint(ctx, req); err != nil || res.PlanningOutcome != PlanningPlanned {
		t.Fatalf("retry = %+v err=%v, want planned", res, err)
	}
}
