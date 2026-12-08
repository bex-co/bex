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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func kvPlanManifest(plan string) string {
	return `
services:
  - name: cache
    type: keyvalue
    ipAllowList: []
    plan: ` + plan + `
`
}

// A Blueprint names Render's larger Key Value plans by size or legacy name; a
// paused one is refused with the API's code unless the store already runs it,
// so re-syncing an existing store's own plan keeps working.
func TestBlueprintKeyValueLargePlans(t *testing.T) {
	if !tiers.Valkey.Paused("pro_ultra") {
		t.Skip("pro_ultra is no longer paused")
	}
	svc, cl := newService(nil)
	ctx := context.Background()
	res, err := svc.DeployStack(ctx, DeployRequest{Manifest: kvPlanManifest("10g")})
	if err != nil {
		t.Fatalf("deploy plan 10g: %v", err)
	}
	var kv appv1alpha1.KeyValue
	if err := cl.Get(ctx, key(res.KeyValues[0].ID), &kv); err != nil {
		t.Fatal(err)
	}
	if kv.Spec.Plan != "pro_plus" {
		t.Errorf("10g stored as %q, want pro_plus", kv.Spec.Plan)
	}

	_, err = svc.DeployStack(ctx, DeployRequest{Manifest: kvPlanManifest("40g")})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != keyvalue.InstanceTypeUnavailableCode {
		t.Fatalf("upgrade to paused 40g => %v, want 400 %s", err, keyvalue.InstanceTypeUnavailableCode)
	}
	if err := cl.Get(ctx, key(kv.Name), &kv); err != nil {
		t.Fatal(err)
	}
	if kv.Spec.Plan != "pro_plus" {
		t.Errorf("refused upgrade changed the plan to %q", kv.Spec.Plan)
	}

	// A store already on the paused tier may re-declare it, here in the
	// Blueprint schema's spaced spelling.
	kv.Spec.Plan = "pro_ultra"
	if err := cl.Update(ctx, &kv); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: kvPlanManifest("pro ultra")}); err != nil {
		t.Errorf("re-sync of the store's own paused plan => %v, want nil", err)
	}
}

// A paused Key Value tier is refused at validation as the apply refuses it:
// the create review must not say valid and price a store the sync then
// rejects. A plan change onto it is refused the same way, while a store
// already running it may re-declare its own plan.
func TestValidateBlueprintRefusesPausedKeyValuePlan(t *testing.T) {
	if !tiers.Valkey.Paused("pro_ultra") {
		t.Skip("pro_ultra is no longer paused")
	}
	svc, cl := newService(nil)
	ctx := context.Background()

	v, err := svc.ValidateBlueprint(ctx, "", kvPlanManifest("40g"), "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || v.Errors[0].Code != keyvalue.InstanceTypeUnavailableCode {
		t.Fatalf("paused create = valid %v errors %+v, want %s", v.Valid, v.Errors, keyvalue.InstanceTypeUnavailableCode)
	}
	if v.EstimatedPricing != nil {
		t.Errorf("an invalid manifest must carry no estimate, got %+v", v.EstimatedPricing)
	}

	res, err := svc.DeployStack(ctx, DeployRequest{Manifest: kvPlanManifest("standard")})
	if err != nil {
		t.Fatalf("deploy standard: %v", err)
	}
	v, err = svc.ValidateBlueprint(ctx, "", kvPlanManifest("40g"), "")
	if err != nil {
		t.Fatalf("ValidateBlueprint upgrade: %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || v.Errors[0].Code != keyvalue.InstanceTypeUnavailableCode {
		t.Fatalf("paused upgrade = valid %v errors %+v, want %s", v.Valid, v.Errors, keyvalue.InstanceTypeUnavailableCode)
	}

	var kv appv1alpha1.KeyValue
	if err := cl.Get(ctx, key(res.KeyValues[0].ID), &kv); err != nil {
		t.Fatal(err)
	}
	kv.Spec.Plan = "pro_ultra"
	if err := cl.Update(ctx, &kv); err != nil {
		t.Fatal(err)
	}
	if v, err := svc.ValidateBlueprint(ctx, "", kvPlanManifest("pro ultra"), ""); err != nil || !v.Valid {
		t.Fatalf("re-declaring the store's own paused plan = valid %v errors %+v err %v", v.Valid, v.Errors, err)
	}
}

// agreement/keyvalue create paused-plan: the action plan refuses a Key Value
// create on a paused tier exactly as the apply refuses it. The preview's
// create path and the plan's update path already run keyvalue.ErrPausedPlan
// (#154); the plan's create path showed a bare Create, so deployStack's plan
// gate — which runs before validate and before any write — let the sync
// through to record the grouping and env-group rows before applyKeyValue
// refused it. The paused check is a pure catalog judgment, so the plan judges
// the apply's exact input, blueprintKeyValueGatePlan on a create (the declared
// plan, or the create default a plan-less entry carries). The second-free
// store limit is judged on the workspace the whole file leaves
// (blueprintFreeKeyValueRefusals): a store the file moves off free frees the
// slot for a create, whatever the file order, and the apply enforces the
// same verdicts per write under the tenant lock.
func TestBlueprintKeyValuePlanRefusesPausedCreate(t *testing.T) {
	if !tiers.Valkey.Paused("pro_ultra") {
		t.Skip("pro_ultra is no longer paused")
	}
	for _, tc := range []struct {
		name string
		plan string
		// wantRefused is the apply's verdict: applyKeyValue refuses a create
		// naming a paused tier with INSTANCE_TYPE_UNAVAILABLE, and a store
		// already on it may re-declare it. The plan must match each cell.
		wantRefused bool
	}{
		{"paused create refused", "pro ultra", true},
		{"unpaused create plans", "starter", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(nil)
			ctx := core.WithWorkspace(context.Background(), "tea-a")
			st, ir, err := compileStack(DeployRequest{Manifest: kvPlanManifest(tc.plan)})
			if err != nil {
				t.Fatalf("compileStack: %v", err)
			}
			plan, available, planErr := svc.blueprintActionPlan(ctx, ir, st, "", svc.newWorkspaceSnapshot(ctx))
			if planErr == nil && !available {
				t.Fatal("blueprintActionPlan unavailable with a client and no env groups")
			}
			// The apply-side oracle on the identical judgment: a create has
			// no store to keep, so the declared plan is the new selection.
			applyErr := keyvalue.ErrPausedPlan(blueprintKeyValueGatePlan(st.keyValues[0], ""), "")
			if (planErr != nil) != (applyErr != nil) {
				t.Fatalf("plan err = %v, apply err = %v; the plan must refuse exactly what the apply refuses",
					planErr, applyErr)
			}
			if !tc.wantRefused {
				if planErr != nil {
					t.Fatalf("plan refused a create the apply allows: %v", planErr)
				}
				if len(plan.Actions) != 1 || plan.Actions[0].Operation != BlueprintPlanCreate {
					t.Fatalf("plan actions = %+v, want the one key-value create", plan.Actions)
				}
				return
			}
			if planErr == nil {
				t.Fatalf("plan showed a create the apply refuses with %v", applyErr)
			}
			var coded *core.CodedError
			if !errors.As(planErr, &coded) || coded.Code != keyvalue.InstanceTypeUnavailableCode {
				t.Fatalf("plan refusal = %v, want the coded %s the apply answers", planErr, keyvalue.InstanceTypeUnavailableCode)
			}
		})
	}
}

// w5/m856 t002 (w34-routine/444): a new Free Key Value declaring durable
// persistence (snapshot or journal-snapshot) is refused in blueprintActionPlan
// (both live-client and clientless paths) before any sibling env group,
// database, service, or Blueprint row is written.
func TestBlueprintPlanRefusesDurableFreeKeyValueCreateBeforeWrites(t *testing.T) {
	const wantCode = "KEY_VALUE_FREE_IN_MEMORY"
	for _, mode := range []string{"snapshot", "journal-snapshot"} {
		t.Run(mode, func(t *testing.T) {
			manifest := fmt.Sprintf(`envVarGroups:
  - name: sibling-evg
    envVars:
      - key: LEAK_CHECK
        value: nope
databases:
  - name: sibling-db
    plan: free
services:
  - type: web
    name: sibling-web
    runtime: image
    image:
      url: docker.io/library/nginx:alpine
    plan: free
  - type: keyvalue
    name: bad-free-kv
    plan: free
    persistenceMode: %s
    ipAllowList: []
`, mode)

			// 1. Live-client blueprintActionPlan + ValidateBlueprint on REST, GraphQL and MCP.
			svc, cl := newService(nil)
			svc.Workspace = coretest.Workspaces{core.DefaultTenant}
			groupStore := wireTestEnvGroups(svc)
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "owner", Method: "session"})

			st, ir, err := compileStack(DeployRequest{Manifest: manifest})
			if err != nil {
				t.Fatalf("compileStack: %v", err)
			}
			if _, _, err := svc.blueprintActionPlan(ctx, ir, st, "", svc.newWorkspaceSnapshot(ctx)); err == nil {
				t.Fatal("blueprintActionPlan(live): want KEY_VALUE_FREE_IN_MEMORY, got nil")
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != wantCode {
					t.Fatalf("blueprintActionPlan(live) = %v, want %s", err, wantCode)
				}
			}

			// Clientless fallback refuses the same create.
			clientless := &Service{Base: &core.Base{}}
			if _, _, err := clientless.blueprintActionPlan(ctx, ir, st, "", nil); err == nil {
				t.Fatal("blueprintActionPlan(clientless): want KEY_VALUE_FREE_IN_MEMORY, got nil")
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != wantCode {
					t.Fatalf("blueprintActionPlan(clientless) = %v, want %s", err, wantCode)
				}
			}

			// Validate across REST, GraphQL and MCP reports KEY_VALUE_FREE_IN_MEMORY at persistenceMode.
			assertValidateCodeAcrossSurfaces(t, svc, ctx, manifest, wantCode, "services[1].persistenceMode")

			// 2. DeployStack refuses with KEY_VALUE_FREE_IN_MEMORY and writes zero siblings.
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err == nil {
				t.Fatal("DeployStack: want error, got nil")
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != wantCode {
					t.Fatalf("DeployStack = %v, want %s", err, wantCode)
				}
			}
			assertZeroResourcesWritten(t, cl, groupStore, core.DefaultTenant)

			// 3. CreateBlueprint refuses with KEY_VALUE_FREE_IN_MEMORY and writes zero rows or siblings.
			fs := newFakeBlueprintStore()
			svcCreate, clCreate := newService(nil)
			svcCreate.Workspace = fakeWorkspace{"id-a": "tea-a"}
			createGroupStore := wireTestEnvGroups(svcCreate)
			svcCreate.Blueprints = fs
			svcCreate.GitFetcher = multiPathFetcher{byPath: map[string]string{"render.yaml": manifest}}
			if _, err := svcCreate.CreateBlueprint(ownershipCtx(), connOwner, CreateBlueprintRequest{
				Repo: repoBex, Branch: "main", Path: "render.yaml", Name: "durable-free-kv",
			}); err == nil {
				t.Fatal("CreateBlueprint: want error, got nil")
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != wantCode {
					t.Fatalf("CreateBlueprint = %v, want %s", err, wantCode)
				}
			}
			if len(fs.blueprints) != 0 {
				t.Fatalf("refused CreateBlueprint admitted %d blueprint row(s)", len(fs.blueprints))
			}
			assertZeroResourcesWritten(t, clCreate, createGroupStore, "tea-a")

			// 4. SyncBlueprint refuses with KEY_VALUE_FREE_IN_MEMORY and writes zero new siblings.
			seedManifest := `services:
  - type: keyvalue
    name: seed-kv
    plan: starter
    ipAllowList: []
`
			syncStore := newFakeBlueprintStore()
			syncFetcher := multiPathFetcher{byPath: map[string]string{"render.yaml": seedManifest}}
			svcSync, clSync := newService(nil)
			svcSync.Workspace = fakeWorkspace{"id-a": "tea-a"}
			syncGroupStore := wireTestEnvGroups(svcSync)
			svcSync.Blueprints = syncStore
			svcSync.GitFetcher = syncFetcher
			bp, err := svcSync.CreateBlueprint(ownershipCtx(), connOwner, CreateBlueprintRequest{
				Repo: repoBex, Branch: "main", Path: "render.yaml", Name: "sync-durable-free",
			})
			if err != nil {
				t.Fatalf("seed CreateBlueprint: %v", err)
			}
			syncFetcher.byPath["render.yaml"] = manifest
			if _, err := svcSync.SyncBlueprint(ownershipCtx(), bp.ID, connOwner, "", "", nil); err == nil {
				t.Fatal("SyncBlueprint: want error, got nil")
			} else {
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != wantCode {
					t.Fatalf("SyncBlueprint = %v, want %s", err, wantCode)
				}
			}
			// Only the seed starter KeyValue exists; zero env groups, databases, apps, or new KVs were written.
			var appList appv1alpha1.AppList
			if err := clSync.List(ctx, &appList); err != nil || len(appList.Items) != 0 {
				t.Fatalf("SyncBlueprint leaked apps = %d (err %v)", len(appList.Items), err)
			}
			var dbList appv1alpha1.DatabaseList
			if err := clSync.List(ctx, &dbList); err != nil || len(dbList.Items) != 0 {
				t.Fatalf("SyncBlueprint leaked databases = %d (err %v)", len(dbList.Items), err)
			}
			var kvList appv1alpha1.KeyValueList
			if err := clSync.List(ctx, &kvList); err != nil || len(kvList.Items) != 1 || kvList.Items[0].Spec.Name != "seed-kv" {
				t.Fatalf("SyncBlueprint leaked key values = %+v (err %v)", kvList.Items, err)
			}
			if list, err := syncGroupStore.ListEnvGroups(ctx, "tea-a"); err != nil || len(list) != 0 {
				t.Fatalf("SyncBlueprint leaked env groups = %+v (err %v)", list, err)
			}
		})
	}
}

func wireTestEnvGroups(svc *Service) *envgroupstest.Groups {
	groupStore := envgroupstest.New()
	groups := &envgroups.Service{Base: svc.Base, Store: newMemKV(), Groups: groupStore}
	svc.EnvGroups = groups
	svc.EnvGroupWritesOwed = envgroups.GroupWritesOwed(groups)
	return groupStore
}

func assertZeroResourcesWritten(t *testing.T, cl client.Client, groupStore *envgroupstest.Groups, tenantID string) {
	t.Helper()
	ctx := context.Background()
	var appList appv1alpha1.AppList
	if err := cl.List(ctx, &appList); err != nil || len(appList.Items) != 0 {
		t.Fatalf("leaked apps = %d (err %v)", len(appList.Items), err)
	}
	var dbList appv1alpha1.DatabaseList
	if err := cl.List(ctx, &dbList); err != nil || len(dbList.Items) != 0 {
		t.Fatalf("leaked databases = %d (err %v)", len(dbList.Items), err)
	}
	var kvList appv1alpha1.KeyValueList
	if err := cl.List(ctx, &kvList); err != nil || len(kvList.Items) != 0 {
		t.Fatalf("leaked key values = %d (err %v)", len(kvList.Items), err)
	}
	if list, err := groupStore.ListEnvGroups(ctx, tenantID); err != nil || len(list) != 0 {
		t.Fatalf("leaked env groups = %+v (err %v)", list, err)
	}
}

// w5/m856 t003 (w34-routine/400): moving a paid Key Value to free always reads
// KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED, never FREE_INSTANCE_LIMIT, whether the
// workspace already holds a Free Key Value (Case A) or the Blueprint also
// declares a new Free Key Value in either file order (Case B).
func TestBlueprintKeyValuePaidToFreeDowngradeNeverReadsFreeSlotLimit(t *testing.T) {
	t.Run("case A: workspace already holds a free store", func(t *testing.T) {
		svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		ctx := paidGateContext()
		for _, kv := range []*appv1alpha1.KeyValue{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "red-free-holder", Namespace: "default", Labels: core.TenantLabels("tea-a")},
				Spec:       appv1alpha1.KeyValueSpec{Name: "existing-free", Plan: core.FreePlanID, PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "red-starter", Namespace: "default", Labels: core.TenantLabels("tea-a")},
				Spec:       appv1alpha1.KeyValueSpec{Name: "paid-kv", Plan: "starter"},
			},
		} {
			if err := cl.Create(ctx, kv); err != nil {
				t.Fatal(err)
			}
		}

		manifest := keyValuesBlueprint("paid-kv", "free")
		assertValidateCodeAcrossSurfaces(t, svc, ctx, manifest, keyvalue.PlanDowngradeUnsupportedCode, "services[0].plan")

		_, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != keyvalue.PlanDowngradeUnsupportedCode {
			t.Fatalf("DeployStack = %v, want %s", err, keyvalue.PlanDowngradeUnsupportedCode)
		}
		wantKeyValuePlans(t, svc, map[string]string{"existing-free": "free", "paid-kv": "starter"})
	})

	for _, tc := range []struct {
		name     string
		manifest string
		wantPath string
	}{
		{
			name:     "case B: new free store first, paid-to-free downgrade second",
			manifest: keyValuesBlueprint("new-free-kv", "free", "paid-kv", "free"),
			wantPath: "services[1].plan",
		},
		{
			name:     "case B reversed: paid-to-free downgrade first, new free store second",
			manifest: keyValuesBlueprint("paid-kv", "free", "new-free-kv", "free"),
			wantPath: "services[0].plan",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
			ctx := paidGateContext()
			if err := cl.Create(ctx, &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-starter", Namespace: "default", Labels: core.TenantLabels("tea-a")},
				Spec:       appv1alpha1.KeyValueSpec{Name: "paid-kv", Plan: "starter"},
			}); err != nil {
				t.Fatal(err)
			}

			assertValidateCodeAcrossSurfaces(t, svc, ctx, tc.manifest, keyvalue.PlanDowngradeUnsupportedCode, tc.wantPath)

			_, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.manifest})
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != keyvalue.PlanDowngradeUnsupportedCode {
				t.Fatalf("DeployStack = %v, want %s", err, keyvalue.PlanDowngradeUnsupportedCode)
			}
			// Neither the downgrade nor the sibling create was written.
			wantKeyValuePlans(t, svc, map[string]string{"paid-kv": "starter"})
		})
	}
}

// Refusal precedence on a downgrade onto a paused tier (w5/m856 follow-up):
// a Blueprint move that is both a plan downgrade and a move onto a paused
// tier reports KEY_VALUE_PLAN_DOWNGRADE_UNSUPPORTED on every path — the
// direct API (setPlan and updateKeyValue judge the downgrade first, before
// the paused refusal whose advice is to choose a smaller plan), the plan,
// and validate. applyKeyValue judged the paused tier first, so a sync whose
// live store sat on a larger paused plan the plan gate did not judge (a
// grandfathered 50g, or a direct-API upgrade between the sync's plan and its
// apply, which re-reads the workspace) answered INSTANCE_TYPE_UNAVAILABLE
// where the approved plan answered the downgrade.
func TestBlueprintKeyValueDowngradeBeatsPausedOnApply(t *testing.T) {
	if !tiers.Valkey.Paused("pro_ultra") || !tiers.Valkey.Paused("50g") {
		t.Skip("paused-tier catalog changed")
	}
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	ctx := paidGateContext()
	if err := cl.Create(ctx, &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-flagship", Namespace: "default", Labels: core.TenantLabels("tea-a")},
		Spec:       appv1alpha1.KeyValueSpec{Name: "flagship-kv", Plan: "50g"},
	}); err != nil {
		t.Fatal(err)
	}

	manifest := keyValuesBlueprint("flagship-kv", "pro ultra")
	assertValidateCodeAcrossSurfaces(t, svc, ctx, manifest, keyvalue.PlanDowngradeUnsupportedCode, "services[0].plan")

	// The apply-side oracle on the identical judgment: applyKeyValue is the
	// verb deployParsedStack runs per store on a freshly read workspace, so
	// it can observe a live plan the plan gate never judged.
	st, _, err := compileStack(DeployRequest{Manifest: manifest})
	if err != nil {
		t.Fatalf("compileStack: %v", err)
	}
	var live appv1alpha1.KeyValueList
	if err := cl.List(ctx, &live); err != nil {
		t.Fatal(err)
	}
	_, applyErr := svc.applyKeyValue(ctx, st.keyValues[0], core.EnvironmentAssignment{}, live.Items)
	var coded *core.CodedError
	if !errors.As(applyErr, &coded) || coded.Code != keyvalue.PlanDowngradeUnsupportedCode {
		t.Fatalf("applyKeyValue = %v, want %s", applyErr, keyvalue.PlanDowngradeUnsupportedCode)
	}
}

func assertValidateCodeAcrossSurfaces(t *testing.T, svc *Service, ctx context.Context, manifest, wantCode, wantPath string) {
	t.Helper()
	// Service
	v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != wantCode {
		t.Fatalf("ValidateBlueprint = valid:%v errors:%+v, want 1 error with code %s", v.Valid, v.Errors, wantCode)
	}
	if v.Errors[0].Path == nil || *v.Errors[0].Path != wantPath {
		t.Errorf("ValidateBlueprint path = %v, want %s", v.Errors[0].Path, wantPath)
	}

	// REST
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(fmt.Sprintf(`{"bexYaml":%q}`, manifest))).WithContext(ctx)
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST validate => %d: %s", rec.Code, rec.Body)
	}
	var rest BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatalf("REST unmarshal: %v (%s)", err, rec.Body)
	}
	if rest.Valid || len(rest.Errors) != 1 || rest.Errors[0].Code != wantCode {
		t.Fatalf("REST validate = valid:%v errors:%+v, want %s", rest.Valid, rest.Errors, wantCode)
	}
	if rest.Errors[0].Path == nil || *rest.Errors[0].Path != wantPath {
		t.Errorf("REST path = %v, want %s", rest.Errors[0].Path, wantPath)
	}

	// GraphQL
	res := graphql.Do(graphql.Params{
		Schema:        blueprintSchema(t, svc),
		Context:       ctx,
		RequestString: fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { valid errorDetails { code path } } }`, manifest),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL validate: %v", res.Errors)
	}
	gqlVal := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)
	details, _ := gqlVal["errorDetails"].([]any)
	if gqlVal["valid"] != false || len(details) != 1 || details[0].(map[string]any)["code"] != wantCode {
		t.Fatalf("GraphQL validate = %+v, want %s", gqlVal, wantCode)
	}
	if details[0].(map[string]any)["path"] != wantPath {
		t.Errorf("GraphQL path = %v, want %s", details[0].(map[string]any)["path"], wantPath)
	}

	// MCP
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()
	mcpOut := call("validate_bex_yml", map[string]any{"bexYaml": manifest})
	mcpErrors, _ := mcpOut["errors"].([]any)
	if mcpOut["valid"] != false || len(mcpErrors) != 1 || mcpErrors[0].(map[string]any)["code"] != wantCode {
		t.Fatalf("MCP validate = %+v, want %s", mcpOut, wantCode)
	}
	if mcpErrors[0].(map[string]any)["path"] != wantPath {
		t.Errorf("MCP path = %v, want %s", mcpErrors[0].(map[string]any)["path"], wantPath)
	}
}
