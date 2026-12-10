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

// blueprint_associate_test.go is w36/m950: adopting existing resources plans
// Render's "Associate <type> <name> with this Blueprint" (its Capture*
// actions) for each one no Blueprint manages, the apply then claims, labels
// and lists them without a deploy, and `deploy` with `repo` registers a
// Blueprint that owns what it deployed (w34-routine/304, 447, 310, 312).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// associateManifest declares one resource of each kind a Blueprint claims.
const associateManifest = `buildSources:
  - name: shared
    image: {url: nginx:1}
envVarGroups:
  - name: settings
    envVars:
      - {key: LOG_LEVEL, value: info}
services:
  - name: web
    type: web
    buildSource: shared
  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
  - type: keyvalue
    name: cache
    plan: free
    ipAllowList: []
databases:
  - name: orders
    plan: free
`

// associateClaims is every resource of associateManifest a Blueprint claims,
// by claim kind.
var associateClaims = []struct {
	kind store.BlueprintClaimKind
	name string
}{
	{store.BlueprintClaimBuildSource, "shared"},
	{store.BlueprintClaimService, "web"},
	{store.BlueprintClaimService, "api"},
	{store.BlueprintClaimKeyValue, "cache"},
	{store.BlueprintClaimDatabase, "orders"},
}

// associateService is an onboarding service over associateManifest, with the
// real env-groups service so a plan reads whether a group's values change.
func associateService(t *testing.T) (*Service, *fakeBlueprintStore, context.Context) {
	t.Helper()
	svc, st, ctx := newOnboardingService(t, associateManifest)
	groups := &envgroups.Service{Base: svc.Base, Store: newMemKV(), Groups: envgroupstest.New()}
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	svc.EnvGroupRename = envgroups.GroupRename(groups)
	return svc, st, ctx
}

// unmanagedService is associateService whose resources a plain DeployStack
// (no Blueprint) already made, so none is managed.
func unmanagedService(t *testing.T) (*Service, *fakeBlueprintStore, context.Context) {
	t.Helper()
	svc, st, ctx := associateService(t)
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: associateManifest}); err != nil {
		t.Fatalf("deploy the unmanaged resources: %v", err)
	}
	return svc, st, ctx
}

// operations is each action's operation by kind/name.
func operations(actions []BlueprintPlanAction) map[string]BlueprintPlanOperation {
	ops := map[string]BlueprintPlanOperation{}
	for _, a := range actions {
		ops[string(a.Kind)+"/"+a.Name] = a.Operation
	}
	return ops
}

var associateResources = []string{"build_source/shared", "env_var_group/settings", "service/web", "service/api", "key_value/cache", "postgres/orders"}

// Every kind a Blueprint manages, existing and matching the file with no
// Blueprint managing it, plans `associate`; the plan waits for approval, and
// approving it claims and labels each one, records the env group, opens no
// deploy, and leaves the Blueprint listing them all. Its next plan finds no
// changes.
func TestAdoptingUnmanagedResourcesPlansAnAssociationForEachKind(t *testing.T) {
	svc, st, ctx := unmanagedService(t)
	before := map[string]*appv1alpha1.App{"web": getTenantApp(t, svc.Client, "tea-a", "web"), "api": getTenantApp(t, svc.Client, "tea-a", "api")}

	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "adopt", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || res.PlanningOutcome != PlanningPlanned {
		t.Fatalf("create = %+v err=%v, want planned", res, err)
	}
	ops := operations(res.Sync.Actions)
	for _, key := range associateResources {
		if ops[key] != BlueprintPlanAssociate {
			t.Errorf("%s planned %q, want associate (all: %v)", key, ops[key], ops)
		}
	}
	if len(ops) != len(associateResources) {
		t.Errorf("plan = %v, want only the six associations", ops)
	}
	for _, a := range res.Sync.Actions {
		if a.ResourceID == "" || len(a.ChangedFields) != 0 || a.Associate {
			t.Errorf("association %+v, want its resource's id, no changed field and no update flag", a)
		}
	}

	// REST and MCP answer the plan as rawPlan, GraphQL as typed actions.
	if raw := *res.Sync.RawPlanJSON; strings.Count(raw, `"operation":"associate"`) != len(associateResources) {
		t.Errorf("rawPlan = %s, want %d associations", raw, len(associateResources))
	}
	out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString: fmt.Sprintf(`{ blueprintPlannedSync(id:%q, ownerId:"tea-a") { actions { operation associate } } }`, res.Blueprint.ID)})
	if len(out.Errors) != 0 {
		t.Fatalf("blueprintPlannedSync: %v", out.Errors)
	}
	gqlActions, _ := out.Data.(map[string]any)["blueprintPlannedSync"].(map[string]any)["actions"].([]any)
	for _, a := range gqlActions {
		if action := a.(map[string]any); action["operation"] != "associate" || action["associate"] != false {
			t.Errorf("GraphQL action %v, want operation associate", action)
		}
	}
	if len(gqlActions) != len(associateResources) {
		t.Errorf("GraphQL lists %d actions, want %d", len(gqlActions), len(associateResources))
	}

	bpID := ids.BlueprintStorageID(res.Blueprint.ID)
	if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", res.Sync.ID, nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	for name, app := range before {
		after := getTenantApp(t, svc.Client, "tea-a", name)
		if after.Generation != app.Generation || after.Spec.RestartedAt != app.Spec.RestartedAt || !reflect.DeepEqual(after.Spec, app.Spec) {
			t.Errorf("approving the association of %s changed it: generation %d -> %d, spec %+v -> %+v", name, app.Generation, after.Generation, app.Spec, after.Spec)
		}
	}
	for _, c := range associateClaims {
		if owner := st.claims[claimKey("tea-a", c.kind, c.name)]; owner != bpID {
			t.Errorf("%s %q claimed by %q, want %s", c.kind, c.name, owner, bpID)
		}
	}
	if groups, _ := st.BlueprintEnvGroupClaims(ctx, "tea-a", bpID); groups["settings"] == "" {
		t.Errorf("env group claims = %v, want settings", groups)
	}
	for _, name := range []string{"web", "api"} {
		if owner := appOwner(t, svc, name); owner != bpID {
			t.Errorf("service %s labelled %q, want %s", name, owner, bpID)
		}
	}
	view, err := svc.GetBlueprintByID(ctx, res.Blueprint.ID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, r := range view.Resources {
		listed = append(listed, r.Name)
	}
	slices.Sort(listed)
	if want := []string{"api", "cache", "orders", "settings", "shared", "web"}; !slices.Equal(listed, want) {
		t.Errorf("get_blueprint lists %v, want %v", listed, want)
	}
	again, err := svc.PlanBlueprint(ctx, res.Blueprint.ID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes once the Blueprint manages them", again, err)
	}
	// An env group the Blueprint never applied is not listed, whatever its
	// name (w34-routine/312).
	if err := st.RecordBlueprintEnvGroupClaims(ctx, "tea-a", bpID, nil); err != nil {
		t.Fatal(err)
	}
	if view, err := svc.GetBlueprintByID(ctx, res.Blueprint.ID, "tea-a"); err != nil || slices.ContainsFunc(view.Resources, func(r BlueprintResource) bool { return r.Name == "settings" }) {
		t.Fatalf("get_blueprint without the env group's claim lists %+v err=%v, want no settings", view.Resources, err)
	}
}

// A resource this Blueprint manages plans noop, one another Blueprint manages
// is not associated, one that also changes keeps its update and carries the
// association, and a create_new Blueprint's suffixed copies are creates.
func TestAnAssociationIsPlannedOnlyForAResourceNoBlueprintManages(t *testing.T) {
	svc, st, ctx := unmanagedService(t)
	st.blueprints["blp-self"] = store.Blueprint{ID: "blp-self", TenantID: "tea-a", Name: "self", Repo: "https://github.com/a/app", Branch: "main"}
	st.blueprints["blp-copy"] = store.Blueprint{ID: "blp-copy", TenantID: "tea-a", Name: "copy", Repo: "https://github.com/a/app", Branch: "main", ResourceSuffix: "abcd"}
	plan := func(manifest, bpID string) []BlueprintPlanAction {
		t.Helper()
		v, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, bpID)
		if err != nil || !v.Valid || v.Plan == nil || v.Plan.Mode != "current_state" {
			t.Fatalf("validate as %q = %+v err=%v", bpID, v, err)
		}
		return v.Plan.Actions
	}
	// Managed by blp-self, but for the Postgres another Blueprint manages
	// and the env group blp-self never applied.
	for _, c := range associateClaims {
		owner := "blp-self"
		if c.name == "orders" {
			owner = "blp-other"
		}
		if err := st.ClaimBlueprintResource(ctx, "tea-a", c.kind, c.name, owner, ""); err != nil {
			t.Fatal(err)
		}
	}
	ops := operations(plan(associateManifest, "blp-self"))
	want := map[string]BlueprintPlanOperation{
		"build_source/shared": BlueprintPlanNoop, "service/web": BlueprintPlanNoop, "service/api": BlueprintPlanNoop,
		"key_value/cache": BlueprintPlanNoop, "postgres/orders": BlueprintPlanNoop, "env_var_group/settings": BlueprintPlanAssociate,
	}
	for key, op := range want {
		if ops[key] != op {
			t.Errorf("as blp-self, %s planned %q, want %q", key, ops[key], op)
		}
	}
	settings, err := svc.EnvGroups.GroupIDsByName(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordBlueprintEnvGroupClaims(ctx, "tea-a", "blp-self", map[string]string{"settings": settings["settings"]}); err != nil {
		t.Fatal(err)
	}
	if op := operations(plan(associateManifest, "blp-self"))["env_var_group/settings"]; op != BlueprintPlanNoop {
		t.Errorf("an env group blp-self applied planned %q, want noop", op)
	}

	// A bare validate is a Blueprint not created yet: what blp-self manages
	// is not unmanaged, so it is not associated either.
	if op := operations(plan(associateManifest, ""))["service/api"]; op != BlueprintPlanNoop {
		t.Errorf("a bare validate planned api %q, which blp-self manages; want noop", op)
	}
	if err := st.ReleaseBlueprintResourceClaims(ctx, "tea-a", "blp-self"); err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(associateManifest, "image: {url: nginx:1}\n  - type: keyvalue", "image: {url: nginx:2}\n  - type: keyvalue", 1)
	for _, a := range plan(changed, "blp-self") {
		if a.Kind != BlueprintResourceService || a.Name != "api" {
			continue
		}
		if a.Operation != BlueprintPlanUpdate || !a.Associate || len(a.ChangedFields) == 0 {
			t.Errorf("a changed unmanaged api planned %+v, want an update that also associates", a)
		}
		if raw, _ := json.Marshal(a); !strings.Contains(string(raw), `"operation":"update"`) || !strings.Contains(string(raw), `"associate":true`) {
			t.Errorf("the update's wire form %s, want operation update with associate true", raw)
		}
	}

	// The copy of api, not the database: the workspace's one free Postgres
	// is taken.
	for _, a := range plan("services:\n  - name: api\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n", "blp-copy") {
		if a.Operation == BlueprintPlanAssociate || a.Associate {
			t.Errorf("a create_new Blueprint planned %+v, want its own copies created", a)
		}
	}
}

// MCP `deploy` / REST `POST /v1/blueprints/deploy` with repo registers a
// Blueprint that owns what the deploy wrote: its read lists each kind, each is
// claimed, and a deploy with another repo naming one of them is refused before
// it writes anything (w34-routine/310).
func TestADeployWithRepoRegistersABlueprintThatOwnsWhatItDeployed(t *testing.T) {
	svc, st, ctx := associateService(t)
	if _, err := svc.DeployStack(ctx, DeployRequest{Repo: "https://github.com/a/app", Branch: "main", Manifest: associateManifest}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	var registered []store.Blueprint
	for _, b := range st.blueprints {
		registered = append(registered, b)
	}
	if len(registered) != 1 {
		t.Fatalf("registered %d Blueprints, want one", len(registered))
	}
	bpID := registered[0].ID
	for _, c := range associateClaims {
		if owner := st.claims[claimKey("tea-a", c.kind, c.name)]; owner != bpID {
			t.Errorf("%s %q claimed by %q, want %s", c.kind, c.name, owner, bpID)
		}
	}
	view, err := svc.GetBlueprintByID(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, r := range view.Resources {
		kinds[r.Type] = true
	}
	if len(view.Resources) != 6 || !kinds["web_service"] || !kinds["postgres"] || !kinds["key_value"] || !kinds["environment_group"] || !kinds["build_source"] {
		t.Fatalf("get_blueprint lists %+v, want the services, Postgres, Key Value, env group and build source the deploy made", view.Resources)
	}
	// The same deploy again keeps the same Blueprint and its claims.
	if _, err := svc.DeployStack(ctx, DeployRequest{Repo: "https://github.com/a/app", Branch: "main", Manifest: associateManifest}); err != nil {
		t.Fatalf("re-deploy: %v", err)
	}

	other := strings.Replace(associateManifest, "services:\n", "services:\n  - name: extra\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n", 1)
	_, err = svc.DeployStack(ctx, DeployRequest{Repo: "https://github.com/a/other", Branch: "main", Manifest: other})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_RESOURCE_CONFLICT" || coded.Params["owningBlueprintId"] != ids.BlueprintPublicID(bpID) {
		t.Fatalf("a deploy of another repo over the same resources = %v, want BLUEPRINT_RESOURCE_CONFLICT naming %s", err, bpID)
	}
	services, err := svc.newWorkspaceSnapshot(ctx).services(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if services["extra"] != nil {
		t.Fatal("the refused deploy created service extra: the refusal came after a write")
	}
	if len(st.blueprints) != 1 {
		t.Errorf("the refused deploy registered a Blueprint: %d rows", len(st.blueprints))
	}
}

// A Blueprint lists the env group it applied under the name it has now, and
// not a group that only has its declared name (w34-routine/312).
func TestABlueprintListsItsEnvGroupUnderItsCurrentName(t *testing.T) {
	svc, groups, ctx, bpID := renamedGroupBlueprint(t)
	original := onlyGroup(t, groups, ctx)
	if _, err := groups.RenameEnvGroup(ctx, original.ID, "renamed-outside"); err != nil {
		t.Fatal(err)
	}
	listedGroups := func() []BlueprintResource {
		t.Helper()
		view, err := svc.GetBlueprintByID(ctx, bpID, "tea-a")
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(view.Resources, func(r BlueprintResource) bool { return r.Type != "environment_group" })
	}
	if got := listedGroups(); len(got) != 1 || got[0].ID != original.ID || got[0].Name != "renamed-outside" {
		t.Fatalf("env groups listed = %+v, want %s under renamed-outside", got, original.ID)
	}
	// A group created outside the file under the declared name is not the
	// Blueprint's.
	impostor, err := groups.CreateEnvGroup(ctx, envgroups.CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	if got := listedGroups(); len(got) != 1 || got[0].ID != original.ID {
		t.Fatalf("env groups listed beside %s = %+v, want only the Blueprint's %s", impostor.ID, got, original.ID)
	}
}
