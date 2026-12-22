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

package secrets

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
)

// enforcedBilling refuses every mutation in one workspace.
type enforcedBilling struct{ workspace string }

func (g enforcedBilling) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	if workspaceID == g.workspace {
		return core.ErrBillingEnforced
	}
	return nil
}

// enforcedService is trackedService in a workspace under billing enforcement,
// its tracker gated as the composition root gates it.
func enforcedService(t *testing.T, repo bool) (*Service, *recordingDeploys) {
	t.Helper()
	app := managedApp("web")
	app.Labels[core.LabelTenant] = "tea-late"
	if repo {
		app.Spec.Repo, app.Spec.Image = "https://github.com/acme/web", ""
	}
	rec := &recordingDeploys{}
	svc := newService(newFakeSecretStore(), app)
	svc.Billing = enforcedBilling{workspace: "tea-late"}
	svc.Rollout = &rollout.Tracker{Store: rec, RequireBillingMutation: svc.RequireBillingMutation}
	return svc, rec
}

// w22/m1211 (w34-routine/357): an environment "Save and deploy" or "Save,
// rebuild, and deploy" in a workspace under billing enforcement stages like
// Save only and names the refusal in rolloutError, as a suspended service's
// does: the save stands, no deploy row opens, nothing is rebuilt.
func TestADeployingSaveUnderBillingEnforcementStagesAndSaysWhy(t *testing.T) {
	for _, mode := range []SaveMode{SaveModeDeploy, SaveModeRebuild} {
		t.Run(string(mode), func(t *testing.T) {
			svc, rec := enforcedService(t, mode == SaveModeRebuild)
			rebuilt := 0
			svc.RebuildService = func(context.Context, string) (string, json.RawMessage, error) { rebuilt++; return "", nil, nil }
			result, err := svc.PatchEnvironment(context.Background(), "web", EnvironmentPatch{
				SaveMode: mode,
				EnvVars:  []EnvVarPatch{{Key: "GREETING", Value: "hello"}},
			})
			if err != nil {
				t.Fatalf("PatchEnvironment: %v", err)
			}
			if result.RolledOut || result.RolloutError != core.BillingEnforcedMessage || result.DeployID != "" || rebuilt != 0 || len(rec.rows) != 0 {
				t.Fatalf("result %+v (rebuilt %d, rows %d), want staged naming billing enforcement", result, rebuilt, len(rec.rows))
			}
			if svc.Store.(*fakeSecretStore).m[envPath("web")]["GREETING"] != "hello" {
				t.Fatal("the save did not stand")
			}
			if got := getApp(t, svc.Client, "web"); got.Spec.RestartedAt != "" {
				t.Fatalf("a held save bumped restartedAt to %q", got.Spec.RestartedAt)
			}
		})
	}
}

// A write with no field to say the change waits (a single variable set over
// GraphQL or MCP, which rolls at once) is refused with BILLING_ENFORCED and
// saves nothing; Render's REST verb, which saves only, still saves.
func TestARollingSingleWriteUnderBillingEnforcementIsRefused(t *testing.T) {
	svc, rec := enforcedService(t, false)
	_, err := svc.SetEnvVar(context.Background(), "web", "GREETING", EnvVarWrite{Value: "hello"})
	if !errors.Is(err, core.ErrBillingEnforced) || len(rec.rows) != 0 {
		t.Fatalf("a rolling SetEnvVar under enforcement = %v (rows %d), want BILLING_ENFORCED and no row", err, len(rec.rows))
	}
	if _, saved := svc.Store.(*fakeSecretStore).m[envPath("web")]["GREETING"]; saved {
		t.Fatal("a refused write left its value in the store")
	}
	if _, err := svc.SetEnvVar(WithStagedWrite(context.Background()), "web", "GREETING", EnvVarWrite{Value: "hello"}); err != nil {
		t.Fatalf("a staged SetEnvVar under enforcement = %v, want it saved", err)
	}
	if svc.Store.(*fakeSecretStore).m[envPath("web")]["GREETING"] != "hello" || len(rec.rows) != 0 {
		t.Fatalf("a staged write under enforcement did not save, or opened a row")
	}
}

// Each adapter projects the result itself, so the held answer is checked on
// REST, GraphQL and MCP.
func TestTheBillingHeldSaveAnswersAlikeOnEverySurface(t *testing.T) {
	for _, surface := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			svc, rec := enforcedService(t, false)
			result := environmentPatchSurfaceCall(t, svc, surface)(map[string]any{
				"saveMode": string(SaveModeDeploy), "envVars": []map[string]any{{"key": "TOKEN", "value": "staged"}},
			})
			if result["rolledOut"] != false || result["rolloutError"] != core.BillingEnforcedMessage || len(rec.rows) != 0 {
				t.Fatalf("%s answered %#v (rows %d), want rolledOut false naming billing enforcement", surface, result, len(rec.rows))
			}
		})
	}
}
