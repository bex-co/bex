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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/317: Render's Blueprint spec says moving a definition into
// `ungrouped` "removes it from its current environment", while root-level
// definitions "keep their currently assigned environment"
// (render.com/docs/blueprint-spec). An env group under
// ungrouped.envVarGroups planned noop and stayed in its environment, and one
// ungrouped beside its linked service was left behind with a link bex
// otherwise refuses. Over the real env-groups service, its placements and
// links, as the composition root wires it.

// sharedGroupOnly is the shared group with nothing linking it.
const sharedGroupOnly = `envVarGroups:
  - name: shared
    envVars:
      - {key: LOG_LEVEL, value: info}
`

// ungroupedFromStaging is the plan's environment change for a group or
// service ungrouped out of shop/staging.
var ungroupedFromStaging = BlueprintFieldChange{Path: "environment", From: "shop / staging", To: "ungrouped"}

// An environment-scoped group declared under ungrouped.envVarGroups validates
// as an update of its environment alone, on every surface's shared
// validation and on the plan a sync records; the sync leaves it at workspace
// scope, and the same file then plans no change, as a group already at
// workspace scope does.
func TestASyncUngroupsAnEnvGroup(t *testing.T) {
	svc, groups, gst, ctx, bpID := groupedBlueprint(t, groupedResources(sharedGroupOnly, "shop", "staging"))
	original := onlyGroup(t, groups, ctx)
	if original.EnvironmentID != groupEnvironment(t, gst, "staging") {
		t.Fatalf("fixture group is in %q, want shop/staging", original.EnvironmentID)
	}
	ungrouped := groupedResources(sharedGroupOnly, "", "")
	if !strings.Contains(ungrouped, "ungrouped:\n  envVarGroups:") {
		t.Fatalf("fixture does not declare the group under ungrouped:\n%s", ungrouped)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: ungrouped}

	v, err := svc.ValidateBlueprint(ctx, "tea-a", ungrouped, bpID)
	if err != nil || !v.Valid || v.Plan == nil || v.Plan.Mode != "current_state" {
		t.Fatalf("validate = %+v err=%v, want a current-state plan", v, err)
	}
	action := planAction(t, v.Plan.Actions, "shared")
	if action.Operation != BlueprintPlanUpdate || action.ResourceID != original.ID ||
		!slices.Equal(action.ChangedFields, []BlueprintFieldChange{ungroupedFromStaging}) {
		t.Fatalf("ungrouped group validated as %+v, want an update of environment alone on %s", action, original.ID)
	}
	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if got := planAction(t, syncActions(t, plan), "shared"); !slices.Equal(got.ChangedFields, action.ChangedFields) {
		t.Fatalf("the sync's plan names %+v, validation %+v", got.ChangedFields, action.ChangedFields)
	}

	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := onlyGroup(t, groups, ctx); got.ID != original.ID || got.EnvironmentID != "" {
		t.Fatalf("after the sync the group is %s in %q, want %s at workspace scope", got.ID, got.EnvironmentID, original.ID)
	}
	if again, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan of a group already at workspace scope = %+v err=%v, want no_changes", again, err)
	}
}

// A root-level envVarGroups entry keeps the environment the group has: the
// same group declared there plans no change and a sync leaves it in place.
func TestATopLevelEnvGroupKeepsItsEnvironment(t *testing.T) {
	svc, groups, gst, ctx, bpID := groupedBlueprint(t, groupedResources(sharedGroupOnly, "shop", "staging"))
	staging := groupEnvironment(t, gst, "staging")
	topLevel := groupedResources("", "shop", "staging") + sharedGroupOnly
	svc.GitFetcher = fakeBlueprintFetcher{contents: topLevel}

	v, err := svc.ValidateBlueprint(ctx, "tea-a", topLevel, bpID)
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate = %+v err=%v, want a valid plan", v, err)
	}
	if got := plannedUpdates(v.Plan.Actions); got != "" {
		t.Fatalf("a top-level group planned %q, want no change", got)
	}
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", topLevel, "", nil); err != nil {
		t.Fatal(err)
	}
	if got := onlyGroup(t, groups, ctx); got.EnvironmentID != staging {
		t.Fatalf("after the sync the top-level group is in %q, want shop/staging", got.EnvironmentID)
	}
}

// A service and the group that links it, ungrouped together: the plan names
// both moves, the sync takes the service out first and then the group, and
// both end at workspace scope with the link intact. Until w34-routine/317
// the plan refused the service's move, reading the group as left behind.
func TestASyncUngroupsAnEnvGroupWithItsService(t *testing.T) {
	svc, groups, _, ctx, bpID := groupedBlueprint(t, groupedResources(groupedEnvGroupResources, "shop", "staging"))
	original := onlyGroup(t, groups, ctx)
	svc.GitFetcher = fakeBlueprintFetcher{contents: groupedResources(groupedEnvGroupResources, "", "")}

	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if plan.PlanningOutcome != PlanningPlanned {
		t.Fatalf("plan = %+v, want the moves planned", plan)
	}
	actions := syncActions(t, plan)
	if got := planAction(t, actions, "shared"); !slices.Equal(got.ChangedFields, []BlueprintFieldChange{ungroupedFromStaging}) {
		t.Fatalf("the group planned %+v, want %+v", got.ChangedFields, ungroupedFromStaging)
	}
	if got := changedPaths(planAction(t, actions, "web")); !slices.Equal(got, []string{"environment", "project"}) {
		t.Fatalf("the service planned %q, want [environment project]", got)
	}

	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil); err != nil {
		t.Fatal(err)
	}
	if got := onlyGroup(t, groups, ctx); got.ID != original.ID || got.EnvironmentID != "" {
		t.Fatalf("after the sync the group is %s in %q, want %s at workspace scope", got.ID, got.EnvironmentID, original.ID)
	}
	web := &appv1alpha1.App{}
	if err := svc.Client.Get(ctx, appKey(t, svc, "web"), web); err != nil {
		t.Fatal(err)
	}
	if env := web.Labels[core.LabelEnvironment]; env != "" {
		t.Fatalf("after the sync web is in %q, want no environment", env)
	}
	if got := webGroupSecrets(t, svc, ctx); len(got) != 1 || got[0] != original.ID+"-env" {
		t.Fatalf("after the sync web links %v, want only %s", got, original.ID)
	}
	if again, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}

// groupUngroupedServiceLeftBehind ungroups shared while web, which links it,
// stays in staging: Render refuses a group's move out of an environment
// while a linked service stays there (w1/191).
const groupUngroupedServiceLeftBehind = `projects:
  - name: shop
    environments:
      - name: staging
        services:
          - name: web
            type: web
            runtime: image
            image: {url: nginx:1}
            envVars:
              - fromGroup: shared
      - name: production
ungrouped:
  envVarGroups:
    - name: shared
      envVars:
        - {key: LOG_LEVEL, value: info}
`

// The plan refuses ungrouping a group a service the file leaves in its
// environment still links, with the apply's code and words, instead of
// promising a move the sync then fails; nothing moves.
func TestASyncRefusesUngroupingAnEnvGroupItsServiceHolds(t *testing.T) {
	svc, groups, gst, ctx, bpID := groupedBlueprint(t, groupedResources(groupedEnvGroupResources, "shop", "staging"))
	staging := groupEnvironment(t, gst, "staging")

	v, err := svc.ValidateBlueprint(ctx, "tea-a", groupUngroupedServiceLeftBehind, bpID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != core.CodeEnvGroupMoveLinkedServices ||
		!strings.Contains(v.Errors[0].Error, "cannot move env group out of environment with linked services") {
		t.Fatalf("validate = valid=%v errors=%+v, want the apply's %s refusal", v.Valid, v.Errors, core.CodeEnvGroupMoveLinkedServices)
	}
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", groupUngroupedServiceLeftBehind, "", nil); err == nil {
		t.Fatal("sync of the refused move succeeded")
	}
	if got := onlyGroup(t, groups, ctx); got.EnvironmentID != staging {
		t.Fatalf("after the refusal the group is in %q, want shop/staging", got.EnvironmentID)
	}
}

// Ungrouping is leaving an environment: out of a protected one it needs an
// Admin, as Render's protected environments require (w3/m281). A non-Admin's
// plan and validation refuse it, its sync fails, and the group stays.
func TestASyncRefusesUngroupingAnEnvGroupOutOfAProtectedEnvironment(t *testing.T) {
	svc, groups, gst, ctx, bpID := groupedBlueprint(t, groupedResources(sharedGroupOnly, "shop", "staging"))
	for i := range gst.environments {
		if gst.environments[i].Name == "staging" {
			gst.environments[i].ProtectedStatus = core.ProtectedStatusProtected
		}
	}
	staging := groupEnvironment(t, gst, "staging")
	asNonAdmin(svc)
	ungrouped := groupedResources(sharedGroupOnly, "", "")
	svc.GitFetcher = fakeBlueprintFetcher{contents: ungrouped}

	plan, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if plan.PlanningOutcome != PlanningFailed || len(plan.Notices) == 0 || !strings.Contains(plan.Notices[0].Message, "Admins") {
		t.Fatalf("plan = %+v, want the protected-placement refusal", plan)
	}
	if v, err := svc.ValidateBlueprint(ctx, "tea-a", ungrouped, bpID); err != nil || v.Valid {
		t.Fatalf("validate = %+v err=%v, want the protected-placement refusal", v, err)
	}
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", ungrouped, "", nil); err == nil {
		t.Fatal("a non-Admin's sync ungrouped the group out of a protected environment")
	}
	if got := onlyGroup(t, groups, ctx); got.EnvironmentID != staging {
		t.Fatalf("after the refusal the group is in %q, want shop/staging", got.EnvironmentID)
	}

	asAdmin(svc)
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", ungrouped, "", nil); err != nil {
		t.Fatalf("an Admin's sync: %v", err)
	}
	if got := onlyGroup(t, groups, ctx); got.EnvironmentID != "" {
		t.Fatalf("after an Admin's sync the group is in %q, want workspace scope", got.EnvironmentID)
	}
}
