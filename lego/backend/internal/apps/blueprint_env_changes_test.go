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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func initialEnvPlan() string {
	return envWritesWith("{key: UNCHANGED, value: as-before}", "{key: ALREADY, generateValue: true}")
}

func mixedEnvUpdate() string {
	return strings.Replace(envWritesWith(
		"{fromGroup: shared}",
		"{key: TOKEN, generateValue: true}",
		"{key: ADDED, value: new-literal}",
		"{key: UNCHANGED, value: as-before}",
		"{key: ALREADY, generateValue: true}",
	), "value: prod", "value: updated-literal", 1)
}

func TestBlueprintServiceEnvChanges(t *testing.T) {
	svc, _, ctx := newEnvWritesPlanService(t)
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: initialEnvPlan()}); err != nil {
		t.Fatal(err)
	}
	manifest := mixedEnvUpdate()
	for range 2 {
		web, raw := webPlan(ctx, t, svc, manifest)
		if strings.Contains(raw, "new-literal") || strings.Contains(raw, "updated-literal") || strings.Contains(raw, "as-before") {
			t.Fatalf("variable value in validation")
		}
		if web.Message != "adds environment group shared; creates environment variable TOKEN" {
			t.Errorf("message = %q", web.Message)
		}
		assertMixedEnvPlan(t, web)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	if web, _ := webPlan(ctx, t, svc, manifest); web.Operation != BlueprintPlanNoop || len(web.ChangedFields) != 0 {
		t.Fatalf("replan = %+v", web)
	}
}
func assertMixedEnvPlan(t *testing.T, web BlueprintPlanAction) {
	t.Helper()
	c := serviceEnvChanges(t, web)
	if c.Partial || !slices.Equal(c.AddedGroups, []string{"shared"}) || !slices.Equal(c.Created, []string{"ADDED", "TOKEN"}) || !slices.Equal(c.Updated, []string{"APP_ENV"}) || len(c.Released) != 0 {
		t.Fatalf("want one group, two creates and one update, got %+v", c)
	}
}

func serviceEnvChanges(t *testing.T, web BlueprintPlanAction) *BlueprintEnvChanges {
	t.Helper()
	if web.Operation != BlueprintPlanUpdate || len(web.ChangedFields) != 1 || web.ChangedFields[0].Path != "envVars" || web.ChangedFields[0].EnvChanges == nil {
		t.Fatalf("want a service environment update, got %+v", web)
	}
	return web.ChangedFields[0].EnvChanges
}

func TestBlueprintServiceEnvChangesSavedReads(t *testing.T) {
	svc, sec, ctx := storeEnvService(t, "old")
	// Classify the existing key from the literal comparison. A second
	// snapshot could reflect a concurrent edit.
	svc.EnvNames = failingEnvNames{err: core.ErrSecretsStoreFailed}
	svc.EnvironmentKeys = secrets.EnvironmentKeysAccess(sec)
	id, syncID, web := adoptWeb(t, svc, ctx)
	check := func(web BlueprintPlanAction, visible bool) {
		t.Helper()
		data, err := json.Marshal(web)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "NODE_ENV") != visible || strings.Contains(string(data), "production") {
			t.Errorf("visibility = %v, action = %s", visible, data)
		}
	}
	check(web, true)
	if changes := serviceEnvChanges(t, web); !slices.Equal(changes.Updated, []string{"NODE_ENV"}) || len(changes.Created) != 0 {
		t.Errorf("store variable should be updated: %+v", changes)
	}
	read := func(ctx context.Context, visible bool) {
		t.Helper()
		waiting, err := svc.PlannedSync(ctx, id, "tea-a")
		if err != nil || waiting == nil {
			t.Fatalf("waiting = %+v, %v", waiting, err)
		}
		check(planAction(t, waiting.Actions, "web"), visible)
		check(planAction(t, decodeRawPlanActions(t, waiting.RawPlan), "web"), visible)
		if strings.Contains(*waiting.RawPlanJSON, "NODE_ENV") != visible {
			t.Errorf("rawPlanJSON visibility = %v: %s", visible, *waiting.RawPlanJSON)
		}
		detail, err := svc.GetBlueprintSync(ctx, id, "tea-a", syncID)
		if err != nil {
			t.Fatal(err)
		}
		check(planAction(t, detail.Actions, "web"), visible)
	}
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	read(ctx, false)
	svc.Authz = nil
	svc.EnvironmentKeys = func(context.Context, string) error { return core.ErrForbidden }
	read(ctx, false)
	svc.EnvironmentKeys = secrets.EnvironmentKeysAccess(sec)
	svc.KeyGrants = coretest.KeyGrants{"key-reviewer": core.KeyGrantFromEntries([]string{"blueprints:read", "services:read"})}
	restricted := core.WithIdentity(ctx, core.Identity{Subject: "user-a", ClientID: "key-reviewer", Method: core.MethodOAuth2})
	read(restricted, false)
	read(ctx, true)
}

func TestBlueprintServiceEnvChangesReferences(t *testing.T) {
	svc, ctx := newRefsPlanService(t, refsManifest(dbRef("db"), "", ""))
	svc.EnvNames = fakeEnvNames{}
	web, _ := webPlan(ctx, t, svc, refsManifest(dbRef("db2")+keyValueRef("cache"), "", ""))
	if c := serviceEnvChanges(t, web); !slices.Equal(c.Updated, []string{"DATABASE_URL"}) || !slices.Equal(c.Created, []string{"CACHE_URL"}) || c.Partial {
		t.Errorf("retargeted and new references = %+v", c)
	}
	web, _ = webPlan(ctx, t, svc, refsManifest(dbRef("fresh")+keyValueRef("cache"), "", freshDatabase))
	if c := serviceEnvChanges(t, web); !c.Partial || !slices.Equal(c.Created, []string{"CACHE_URL"}) || len(c.Updated) != 0 {
		t.Errorf("pending database = %+v", c)
	}
}

func TestBlueprintServiceEnvChangesRestricted(t *testing.T) {
	svc, sec, ctx := newEnvWritesPlanService(t)
	svc.EnvironmentKeys = func(context.Context, string) error { return core.ErrForbidden }
	manifest := envWritesWith("{key: TOKEN, generateValue: true}")
	web, before := webPlan(ctx, t, svc, manifest)
	if c := serviceEnvChanges(t, web); !c.Partial || len(c.Created)+len(c.Updated) != 0 {
		t.Errorf("hidden seed = %+v", c)
	}
	if _, err := sec.SetEnvVar(ctx, "web", "TOKEN", secrets.EnvVarWrite{Value: "held", ValueSet: true}); err != nil {
		t.Fatal(err)
	}
	if _, after := webPlan(ctx, t, svc, strings.Replace(manifest, "value: prod", "value: differs", 1)); after != before {
		t.Fatalf("the plan reveals a hidden change or stored key: %s vs %s", before, after)
	}
}

func TestBlueprintServiceEnvChangesSurviveApprovalPG(t *testing.T) {
	svc, st, _, ctx, owner := newRecreatePGService(t)
	kv := newMemKV()
	groups := &envgroups.Service{Base: svc.Base, Store: kv, Groups: st}
	sec := &secrets.Service{Base: svc.Base, Store: kv}
	svc.EnvGroups, svc.EnvGroupWritesOwed = groups, envgroups.GroupWritesOwed(groups)
	svc.EnvSeeder, svc.EnvNames, svc.EnvStoreHeld = sec, sec, secrets.BlueprintEnvHeld(sec)
	svc.EnvironmentKeys = secrets.EnvironmentKeysAccess(sec)
	svc.GitFetcher = fakeBlueprintFetcher{contents: initialEnvPlan()}
	bp, err := svc.CreateBlueprint(ctx, owner, CreateBlueprintRequest{Repo: "https://github.com/acme/env-review-" + owner, Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	svc.GitFetcher = fakeBlueprintFetcher{contents: mixedEnvUpdate() + "      - {key: MANUAL, sync: false}\n"}
	id := planBlueprintRESTAndMCP(t, ctx, svc, bp.ID, owner, func(actions []BlueprintPlanAction) {
		assertMixedEnvPlan(t, planAction(t, actions, "web"))
	})
	read := func(state string) {
		t.Helper()
		svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
		limited := blueprintChangesGraphQL(t, ctx, svc, bp.ID, id)
		action := planAction(t, limited.Actions, "web")
		if c := serviceEnvChanges(t, action); !c.Partial || len(c.Created)+len(c.Updated)+len(c.AddedGroups) != 0 || strings.Contains(action.Message, "TOKEN") || strings.Contains(action.Message, "APP_ENV") {
			t.Errorf("restricted sync has precise writes: %+v, %s", c, action.Message)
		}
		svc.Authz = nil
		full := blueprintChangesGraphQL(t, ctx, svc, bp.ID, id)
		assertMixedEnvPlan(t, planAction(t, full.Actions, "web"))
		if len(full.Actions) != len(full.ActionStates) {
			t.Fatalf("action states = %+v", full.ActionStates)
		}
		for i, a := range full.Actions {
			if a.Name == "web" && full.ActionStates[i].State != state {
				t.Errorf("state = %+v, want %s", full.ActionStates[i], state)
			}
		}
	}
	read(store.BlueprintSyncStateCreated)
	if _, err := svc.ApproveBlueprint(ctx, bp.ID, owner, id, nil); err != nil {
		t.Fatal(err)
	}
	read(store.BlueprintSyncStateSuccess)
	if again, err := svc.PlanBlueprint(ctx, bp.ID, owner); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v, %v", again.Sync, err)
	}
}

func TestBlueprintServiceEnvChangesRefusedForMissingReference(t *testing.T) {
	svc, _ := newRefsPlanService(t, refsManifest("", "", ""))
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, refsManifest(dbRef("missing"), "", "")); out["valid"] != false {
				t.Fatalf("missing reference accepted: %+v", out)
			}
		})
	}
}

func TestStoredServiceEnvFilteringKeepsWhatTheSyncReplaces(t *testing.T) {
	svc, _ := newService(nil)
	svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: "session"})
	for _, tc := range []struct {
		replaced BlueprintFieldChange
		message  string
	}{
		{BlueprintFieldChange{Path: "image", From: "nginx:1.24", To: "nginx:1.27"}, "replaces the running image nginx:1.24 with the declared nginx:1.27"},
		{BlueprintFieldChange{Path: "image", From: "nginx:1.24", To: "nginx:1.27"}, "replaces the image nginx:1.24, which is still rolling out, with the declared nginx:1.27"},
		{BlueprintFieldChange{Path: "build", From: "bld-1", To: "bld-2"}, "replaces the running build bld-1 with bld-2"},
		{BlueprintFieldChange{Path: "build", From: "bld-1", To: "bld-2"}, "replaces the build bld-1, which is still rolling out, with bld-2"},
		{BlueprintFieldChange{Path: "commit", From: "1a2b3c4d5e6f", To: "main"}, "replaces the running commit 1a2b3c4 with the latest commit on main"},
		{BlueprintFieldChange{Path: "commit", From: "1a2b3c4d5e6f", To: "main"}, "replaces the commit 1a2b3c4, which is still rolling out, with the latest commit on main"},
	} {
		actions := []BlueprintPlanAction{{
			Kind: BlueprintResourceService, Operation: BlueprintPlanUpdate,
			ChangedFields: []BlueprintFieldChange{{Path: "envVars"}, tc.replaced},
			Message:       "creates environment variable TOKEN; " + tc.message,
		}}
		svc.filterStoredServiceEnv(ctx, actions)
		if msg := actions[0].Message; strings.Contains(msg, "TOKEN") || !strings.Contains(msg, tc.message) {
			t.Errorf("expected a hidden legacy seed and a visible %s replacement, got %q", tc.replaced.Path, msg)
		}
	}
}

func TestBlueprintServiceEnvChangesValidation(t *testing.T) {
	groups := newFakeEnvGroups()
	seeds := &fakeSeeder{}
	svc, _ := newBlueprintEnvService(groups, seeds)
	svc.EnvGroupWritesOwed, svc.EnvNames = groups.writesOwed, seeds
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: initialEnvPlan()}); err != nil {
		t.Fatal(err)
	}
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			validate := func() BlueprintPlanAction {
				t.Helper()
				out := surface.validate(t, mixedEnvUpdate())
				if out["valid"] != true {
					t.Fatalf("invalid plan: %+v", out)
				}
				return planAction(t, decodeRawPlanActions(t, out["plan"]), "web")
			}
			assertMixedEnvPlan(t, validate())
			svc.EnvironmentKeys = func(context.Context, string) error { return core.ErrForbidden }
			defer func() { svc.EnvironmentKeys = nil }()
			if c := serviceEnvChanges(t, validate()); !c.Partial || len(c.Created)+len(c.Updated)+len(c.AddedGroups) != 0 {
				t.Errorf("restricted validation reveals writes: %+v", c)
			}
		})
	}
}
