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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// w4/m741: a variable a connected Blueprint declares can be changed outside it,
// as on Render: "You can still make changes to a Blueprint-managed resource via
// other mechanisms (the Render Dashboard, the Render CLI, and so on). However,
// if any such changes conflict with Blueprint-defined configuration, the next
// Blueprint sync overwrites them"
// (https://render.com/docs/infrastructure-as-code). The write moves the
// variable off spec.Env (secrets' move), the plan names the overwrite, and the
// sync puts the file's value back.

// webEnvPlan is the plan action for web when the file is planned against the
// Blueprint's services.
func webEnvPlan(t *testing.T, svc *Service, bpID, manifest string) BlueprintPlanAction {
	t.Helper()
	v, err := svc.ValidateBlueprint(ownershipCtx(), "tea-a", manifest, bpID)
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate = %+v, %v; want a valid plan", v, err)
	}
	for _, action := range v.Plan.Actions {
		if action.Kind == BlueprintResourceService && action.Name == "web" {
			return action
		}
	}
	t.Fatalf("no action for web in %+v", v.Plan.Actions)
	return BlueprintPlanAction{}
}

func changesEnvVars(action BlueprintPlanAction) bool {
	return slices.ContainsFunc(action.ChangedFields, func(c BlueprintFieldChange) bool { return c.Path == "envVars" })
}

// webEnv reads web's variables as every surface lists them.
func webEnv(t *testing.T, sec *secrets.Service) map[string]secrets.EnvVarView {
	t.Helper()
	list, err := sec.ListEnvVars(ownershipCtx(), "web")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	out := map[string]secrets.EnvVarView{}
	for _, v := range list {
		out[v.Key] = v
	}
	return out
}

func TestTheNextSyncPutsBackAVariableChangedOutsideTheBlueprint(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(ctx context.Context, sec *secrets.Service) error
	}{
		{"edit", func(ctx context.Context, sec *secrets.Service) error {
			_, err := sec.SetEnvVar(ctx, "web", "MESSAGE", secrets.EnvVarWrite{Value: "edited"})
			return err
		}},
		{"delete", func(ctx context.Context, sec *secrets.Service) error {
			return sec.DeleteEnvVar(ctx, "web", "MESSAGE")
		}},
		{"replace the whole set", func(ctx context.Context, sec *secrets.Service) error {
			_, err := sec.SetEnvVars(ctx, "web", []secrets.EnvVarView{{Key: "OTHER", Value: "o"}})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, sec := disconnectEnvService(t)
			ctx := ownershipCtx()
			bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/a", Branch: "main"})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if action := webEnvPlan(t, svc, bp.ID, ownershipEnvManifest); action.Operation != BlueprintPlanNoop {
				t.Fatalf("before the outside change web plans %+v, want a no-op", action)
			}
			if err := tc.act(ctx, sec); err != nil {
				t.Fatalf("%s outside the Blueprint: %v", tc.name, err)
			}
			if v, listed := webEnv(t, sec)["MESSAGE"]; tc.name == "edit" && (!listed || v.Value != "edited") {
				t.Fatalf("after the edit MESSAGE = %+v, want the edited value", v)
			} else if tc.name != "edit" && listed {
				t.Fatalf("after the %s MESSAGE is still listed: %+v", tc.name, v)
			}

			// The plan says the sync overwrites the change.
			if action := webEnvPlan(t, svc, bp.ID, ownershipEnvManifest); action.Operation != BlueprintPlanUpdate || !changesEnvVars(action) {
				t.Fatalf("after the outside change web plans %+v, want an envVars update", action)
			}

			if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", ownershipEnvManifest, "", nil); err != nil {
				t.Fatalf("sync: %v", err)
			}
			got := webEnv(t, sec)
			for key, want := range map[string]string{"MESSAGE": "hi", "KEEPME": "1"} {
				if got[key].Value != want || got[key].ManagedBy != core.ManagedByBlueprint {
					t.Errorf("after the sync %s = %+v, want the file's %q, the Blueprint's", key, got[key], want)
				}
			}
			spec := map[string]string{}
			for _, item := range serviceApp(t, svc, "web").Spec.Env {
				spec[item.Name] = item.Value
			}
			if spec["MESSAGE"] != "hi" || spec["KEEPME"] != "1" {
				t.Errorf("after the sync spec.Env = %v, want the file's values, which the container reads before the store", spec)
			}
			if action := webEnvPlan(t, svc, bp.ID, ownershipEnvManifest); action.Operation != BlueprintPlanNoop {
				t.Errorf("after the sync web plans %+v, want a no-op", action)
			}
		})
	}
}

// A variable the file no longer declares is the service's own, as Render keeps
// it: the sync leaves the value it was given outside the Blueprint.
func TestASyncThatNoLongerDeclaresAVariableKeepsItsOutsideValue(t *testing.T) {
	svc, sec := disconnectEnvService(t)
	ctx := ownershipCtx()
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/a", Branch: "main"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := sec.SetEnvVar(ctx, "web", "MESSAGE", secrets.EnvVarWrite{Value: "edited"}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	dropped := strings.Replace(ownershipEnvManifest, "      - key: MESSAGE\n        value: hi\n", "", 1)
	if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", dropped, "", nil); err != nil {
		t.Fatalf("sync without MESSAGE: %v", err)
	}
	if got := webEnv(t, sec)["MESSAGE"]; got.Value != "edited" || got.ManagedBy != "" {
		t.Errorf("after a sync that no longer declares it MESSAGE = %+v, want the outside value, no longer the Blueprint's", got)
	}
}

func TestSavingABlueprintValueKeepsThePlanAtNoChanges(t *testing.T) {
	svc, sec := disconnectEnvService(t)
	ctx := ownershipCtx()
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/a", Branch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"single", "replace", "sparse", "compare and set"} {
		t.Run(method, func(t *testing.T) {
			listed := webEnv(t, sec)
			switch method {
			case "single":
				_, err = sec.SetEnvVar(ctx, "web", "KEEPME", secrets.EnvVarWrite{Value: "1"})
			case "replace":
				_, err = sec.SetEnvVars(ctx, "web", []secrets.EnvVarView{{Key: "MESSAGE", Value: "hi"}, {Key: "KEEPME", Value: "1"}})
			default:
				patch := secrets.EnvironmentPatch{
					SaveMode: secrets.SaveModeOnly,
					EnvVars:  []secrets.EnvVarPatch{{Key: "KEEPME", Value: "1", ValueSet: true}},
				}
				if method == "compare and set" {
					current, readErr := sec.EnvVarValue(ctx, "web", "KEEPME")
					if readErr != nil {
						t.Fatal(readErr)
					}
					patch.ExpectedEnvRevision = &current.Revision
				}
				_, err = sec.PatchEnvironment(ctx, "web", patch)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := webEnv(t, sec)["KEEPME"]; got.Revision != listed["KEEPME"].Revision {
				t.Errorf("revision changed from %q to %q", listed["KEEPME"].Revision, got.Revision)
			}
			plan, err := svc.PlanBlueprint(ctx, bp.ID, "tea-a")
			if err != nil || plan.PlanningOutcome != PlanningNoChanges {
				t.Fatalf("PlanBlueprint = %+v, %v; want no_changes", plan, err)
			}
		})
	}
}
