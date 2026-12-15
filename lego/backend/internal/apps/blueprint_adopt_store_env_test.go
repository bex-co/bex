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

// w8-routine/439: a service whose variables were set through the dashboard,
// CLI, API or MCP keeps them in its env store, never on spec.Env, where a
// Blueprint sync writes the file's literals. Adopting it with a file that
// describes it exactly planned an envVars update, and approving that rebuilt
// and redeployed the unchanged service. The plan and the sync now compare a
// declared literal with the store too: an equal one is no change, so the
// adoption is Render's association alone and opens no deploy, while a value
// that differs is still an update the sync writes.

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
)

// storeEnvManifest describes web as it was made, with NODE_ENV as a literal.
const storeEnvManifest = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
    envVars:
      - key: NODE_ENV
        value: production
`

// storeEnvService is an onboarding service over storeEnvManifest whose web a
// plain DeployStack (no Blueprint) made without variables, NODE_ENV then set
// to stored through the env-vars API, as `bex services create --env-var`
// leaves it: in the store, none on spec.Env.
func storeEnvService(t *testing.T, stored string) (*Service, *secrets.Service, context.Context) {
	t.Helper()
	svc, _, ctx := newOnboardingService(t, storeEnvManifest)
	sec := &secrets.Service{Base: svc.Base, Store: newMemKV()}
	svc.EnvStoreHeld = secrets.BlueprintEnvHeld(sec)
	bare := storeEnvManifest[:strings.Index(storeEnvManifest, "    envVars:")]
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: bare}); err != nil {
		t.Fatalf("deploy the unmanaged service: %v", err)
	}
	if _, err := sec.SetEnvVar(ctx, "web", "NODE_ENV", secrets.EnvVarWrite{Value: stored}); err != nil {
		t.Fatalf("set NODE_ENV through the API: %v", err)
	}
	if env := getTenantApp(t, svc.Client, "tea-a", "web").Spec.Env; len(env) != 0 {
		t.Fatalf("spec.Env = %+v, want the API's variable in the store only", env)
	}
	return svc, sec, ctx
}

// adoptWeb creates the adopting Blueprint and returns its id, planned sync and
// web's action.
func adoptWeb(t *testing.T, svc *Service, ctx context.Context) (string, string, BlueprintPlanAction) {
	t.Helper()
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "adopt", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || res.PlanningOutcome != PlanningPlanned || res.Sync == nil {
		t.Fatalf("create = %+v err=%v, want a planned sync", res, err)
	}
	for _, a := range res.Sync.Actions {
		if a.Kind == BlueprintResourceService && a.Name == "web" {
			return res.Blueprint.ID, res.Sync.ID, a
		}
	}
	t.Fatalf("no action for web in %+v", res.Sync.Actions)
	return "", "", BlueprintPlanAction{}
}

// nodeEnv is NODE_ENV as every env-vars surface lists it.
func nodeEnv(t *testing.T, sec *secrets.Service, ctx context.Context) secrets.EnvVarView {
	t.Helper()
	list, err := sec.ListEnvVars(ctx, "web")
	if err != nil {
		t.Fatalf("list env vars: %v", err)
	}
	for _, v := range list {
		if v.Key == "NODE_ENV" {
			return v
		}
	}
	t.Fatalf("NODE_ENV is not listed: %+v", list)
	return secrets.EnvVarView{}
}

func TestAdoptingAServiceWhoseStoredVariableMatchesTheFileIsAnAssociationAlone(t *testing.T) {
	svc, sec, ctx := storeEnvService(t, "production")
	before := getTenantApp(t, svc.Client, "tea-a", "web")

	bpID, syncID, action := adoptWeb(t, svc, ctx)
	if action.Operation != BlueprintPlanAssociate || action.Associate || len(action.ChangedFields) != 0 {
		t.Fatalf("web planned %+v, want an association with no changed field", action)
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", syncID, nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	after := getTenantApp(t, svc.Client, "tea-a", "web")
	if !reflect.DeepEqual(after.Spec, before.Spec) || after.Generation != before.Generation {
		t.Errorf("approving the association changed web, which redeploys it: generation %d -> %d, spec %+v -> %+v",
			before.Generation, after.Generation, before.Spec, after.Spec)
	}
	if got := after.Annotations[core.AnnotationBlueprintEnv]; got != "NODE_ENV" {
		t.Errorf("%s = %q, want NODE_ENV recorded as the file's", core.AnnotationBlueprintEnv, got)
	}
	if v := nodeEnv(t, sec, ctx); v.Value != "production" || v.ManagedBy != core.ManagedByBlueprint {
		t.Errorf("NODE_ENV = %+v, want production, managed by the Blueprint", v)
	}
	if again, err := svc.PlanBlueprint(ctx, bpID, "tea-a"); err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Errorf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}

func TestAdoptingAServiceWhoseStoredVariableDiffersStillUpdatesIt(t *testing.T) {
	svc, sec, ctx := storeEnvService(t, "development")

	bpID, syncID, action := adoptWeb(t, svc, ctx)
	if action.Operation != BlueprintPlanUpdate || !action.Associate || !changesEnvVars(action) {
		t.Fatalf("web planned %+v, want an envVars update that also associates", action)
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", syncID, nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if env := getTenantApp(t, svc.Client, "tea-a", "web").Spec.Env; len(env) != 1 || env[0].Name != "NODE_ENV" || env[0].Value != "production" {
		t.Errorf("spec.Env = %+v, want the file's NODE_ENV=production, which wins over the store", env)
	}
	if v := nodeEnv(t, sec, ctx); v.Value != "production" || v.ManagedBy != core.ManagedByBlueprint {
		t.Errorf("NODE_ENV = %+v, want the file's production, managed by the Blueprint", v)
	}
}

// A plan whose caller may not read the service's values cannot tell, so the
// literal stays an envVars update, as before: an equal value is not revealed.
func TestAPlanThatCannotReadTheStoreKeepsTheEnvVarsUpdate(t *testing.T) {
	svc, _, ctx := storeEnvService(t, "production")
	svc.EnvStoreHeld = func(context.Context, string, map[string]string) (map[string]bool, map[string]bool, error) {
		return nil, nil, core.ErrForbidden
	}
	if _, _, action := adoptWeb(t, svc, ctx); action.Operation != BlueprintPlanUpdate || !changesEnvVars(action) {
		t.Fatalf("web planned %+v, want the envVars update a plan that cannot compare keeps", action)
	}
}
