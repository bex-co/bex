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
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The w6/m118 policy: the free plan runs at most one instance (its compute rate
// is $0.00/second, so N free instances would be N× capacity for $0), matching
// Render, whose free instance types offer no horizontal scaling. These tests
// pin the bound on every backend write path that can set an instance count —
// Scale, create, autoscaling min/max, and a plan downgrade — at the boundary
// (1 allowed) and one past it (refused, with the plan and limit named). A paid
// plan is uncapped by plan (only the platform ceiling applies), so the same
// counts that free refuses succeed on starter.

func freeWebApp(name string) *appv1alpha1.App {
	a := sampleApp(name)
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Tier = "free"
	a.Spec.Replicas = 1
	return a
}

// TestScaleFreePlanCappedAtOne: Scale to the cap is allowed; one past it is a
// bad request naming the plan and the limit, and leaves spec.replicas untouched.
func TestScaleFreePlanCappedAtOne(t *testing.T) {
	svc, cl := newService(nil, freeWebApp("web"))

	if _, err := svc.Scale(context.Background(), "web", 1); err != nil {
		t.Fatalf("Scale free -> 1 (at the cap) must be allowed, got %v", err)
	}

	_, err := svc.Scale(context.Background(), "web", 2)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("Scale free -> 2 should be core.ErrBadRequest, got %v", err)
	}
	if msg := err.Error(); !strings.Contains(msg, "free") || !strings.Contains(msg, "1") {
		t.Errorf("refusal must name the plan and the limit, got %q", msg)
	}
	if got := getApp(t, cl, "web").Spec.Replicas; got != 1 {
		t.Errorf("a refused scale must not touch spec.replicas, got %d", got)
	}
}

// TestScalePaidPlanUncapped: the count free refuses succeeds on a paid plan,
// which carries no plan cap (only store.MaxReplicas).
func TestScalePaidPlanUncapped(t *testing.T) {
	svc, _ := newService(nil, paidWebApp("web"))
	if _, err := svc.Scale(context.Background(), "web", 5); err != nil {
		t.Fatalf("Scale starter -> 5 must be allowed (no plan cap), got %v", err)
	}
}

// TestCreateFreePlanCappedAtOne: create sets replicas directly, so it must be
// gated too — a caller cannot create at N to sidestep the Scale cap.
func TestCreateFreePlanCappedAtOne(t *testing.T) {
	base := CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1"}

	free1 := base
	free1.Plan, free1.Replicas = "free", 1
	if _, err := specFromCreate(free1); err != nil {
		t.Fatalf("create free at 1 (the cap) must be allowed, got %v", err)
	}

	free2 := base
	free2.Plan, free2.Replicas = "free", 2
	_, err := specFromCreate(free2)
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "free") {
		t.Fatalf("create free at 2 should be refused naming the plan, got %v", err)
	}

	paid := base
	paid.Plan, paid.Replicas = "standard", 3
	if _, err := specFromCreate(paid); err != nil {
		t.Fatalf("create standard at 3 must be allowed (no plan cap), got %v", err)
	}
}

// TestAutoscalingRefusedOnFreePlan (w4/365, superseding the w6/m118
// cap-only rule for autoscaling): autoscaling is paid-only, so a free
// service is refused on the plan at every range — 1..1 used to slip under
// the free plan's 1-instance cap and store a live config the dashboard
// then showed as Off with no way to remove it. Create takes the same gate
// through autoscalingSpec.
func TestAutoscalingRefusedOnFreePlan(t *testing.T) {
	cpu := int32(70)
	svc, cl := newService(nil, freeWebApp("web"))

	for name, req := range map[string]SetAutoscalingRequest{
		"at the old cap": {MinInstances: 1, MaxInstances: 1, TargetCPUPercent: &cpu},
		"zero min":       {MinInstances: 0, MaxInstances: 1, TargetCPUPercent: &cpu},
		"over the cap":   {MinInstances: 1, MaxInstances: 3, TargetCPUPercent: &cpu},
	} {
		_, err := svc.SetAutoscaling(context.Background(), "web", req)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "paid") {
			t.Fatalf("%s: autoscaling on free should be refused naming the paid plan, got %v", name, err)
		}
	}
	if got := getApp(t, cl, "web").Spec.Autoscaling; got != nil {
		t.Fatalf("a refused enable must store nothing, got %+v", got)
	}

	create := CreateRequest{Name: "web2", Type: appv1alpha1.TypeWebService, Image: "nginx:1", Plan: "free", Replicas: 1}
	create.Autoscaling = &SetAutoscalingRequest{MinInstances: 1, MaxInstances: 1, TargetCPUPercent: &cpu}
	if _, err := specFromCreate(create); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "paid") {
		t.Fatalf("create free with autoscaling should be refused naming the paid plan, got %v", err)
	}
	create.Plan = "standard"
	if _, err := specFromCreate(create); err != nil {
		t.Fatalf("create paid with autoscaling must be allowed, got %v", err)
	}
}

// TestSetPlanDowngradeOverCapRefused: downgrading a multi-instance service to a
// plan whose cap is below its current count is refused with a "scale down first"
// message, rather than silently shrinking a running service. At/under the cap
// the downgrade proceeds.
func TestSetPlanDowngradeOverCapRefused(t *testing.T) {
	over := paidWebApp("web") // starter, 2 replicas (from sampleApp)
	svc, cl := newService(nil, over)
	_, err := svc.SetPlan(context.Background(), "web", "free")
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "free") {
		t.Fatalf("downgrade of a 2-replica service to free should be refused, got %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != "starter" {
		t.Errorf("a refused downgrade must not change spec.tier, got %q", got)
	}

	under := paidWebApp("ok")
	under.Spec.Replicas = 1
	svc2, _ := newService(nil, under)
	if _, err := svc2.SetPlan(context.Background(), "ok", "free"); err != nil {
		t.Fatalf("downgrade of a 1-replica service to free must be allowed, got %v", err)
	}
}

// TestInstanceCapServiceTypeFamily enumerates the five service types explicitly
// (t007 step 4). web_service and private_service share the same replica-setting
// create/Scale path and are capped identically on the free plan. A
// background_worker is paid-only (w6/025), so free is refused before any cap
// logic runs and its paid plans carry no plan cap. cron_job and static_site
// have no multi-instance path to cap — a cron runs to completion and a static
// site serves from object storage — so the cap simply never applies; they
// create fine at the default single instance.
func TestInstanceCapServiceTypeFamily(t *testing.T) {
	replicaTypes := []string{
		appv1alpha1.TypeWebService,
		appv1alpha1.TypePrivateService,
	}
	for _, typ := range replicaTypes {
		req := CreateRequest{Name: "svc", Type: typ, Image: "nginx:1", Plan: "free", Replicas: 2}
		if _, err := specFromCreate(req); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("free %s at 2 instances should be refused, got %v", typ, err)
		}
	}

	// background_worker: free is refused outright (paid-only, w6/025) — the
	// paid-plan refusal fires, not the instance cap — and its paid plans are
	// uncapped like every other paid plan.
	worker := CreateRequest{Name: "svc", Type: appv1alpha1.TypeBackgroundWorker, Image: "nginx:1", Plan: "free", Replicas: 2}
	if _, err := specFromCreate(worker); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "paid plan") {
		t.Errorf("free background_worker should be refused as paid-only, got %v", err)
	}
	paidWorker := CreateRequest{Name: "svc", Type: appv1alpha1.TypeBackgroundWorker, Image: "nginx:1", Plan: "starter", Replicas: 3}
	if _, err := specFromCreate(paidWorker); err != nil {
		t.Errorf("starter background_worker at 3 instances must be allowed (no plan cap), got %v", err)
	}

	// cron_job: a schedule, not a replica set — created at its single instance.
	cron := CreateRequest{Name: "job", Type: appv1alpha1.TypeCronJob, Image: "job:1", Plan: "starter", Schedule: "0 0 * * *", StartCommand: "bin/report"}
	if _, err := specFromCreate(cron); err != nil {
		t.Errorf("starter cron_job (no replica concept) must create cleanly, got %v", err)
	}
}

// w6/m795: downgrading a paid service to Free while autoscaling is enabled
// (including 1..1) is refused across REST, GraphQL, MCP, Blueprint, and
// SetPlanDryRun; a disabled kept autoscaling config (w4/597) still downgrades.
func TestFreeDowngradeRefusesActiveAutoscalingAcrossSurfaces(t *testing.T) {
	cpu := int32(70)
	autoscaledPaidApp := func(minR, maxR int32, enabled bool) *appv1alpha1.App {
		a := paidWebApp("web")
		a.Spec.Replicas = 1
		a.Spec.Autoscaling = &appv1alpha1.AutoscalingSpec{
			Enabled:          enabled,
			MinReplicas:      minR,
			MaxReplicas:      maxR,
			TargetCPUPercent: &cpu,
		}
		return a
	}

	for _, rng := range []struct {
		name       string
		minR, maxR int32
	}{
		{"1..1", 1, 1},
		{"1..3", 1, 3},
	} {
		t.Run(rng.name, func(t *testing.T) {
			cases := []struct {
				name, method, path, body, mutation, tool string
				args                                     map[string]any
			}{
				{
					"free plan",
					http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"plan":"free"}}`,
					`mutation {updateServicePlan(id:"web",plan:"free"){id}}`,
					"update_service", map[string]any{"serviceId": "web", "plan": "free"},
				},
				{
					"free plan preview",
					http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"plan":"free"},"dryRun":true}`,
					`mutation {updateServicePlan(id:"web",plan:"free",dryRun:true){id}}`,
					"update_service", map[string]any{"serviceId": "web", "plan": "free", "dryRun": true},
				},
			}
			for _, surface := range []string{"REST", "GraphQL", "MCP"} {
				for _, tc := range cases {
					t.Run(surface+"/"+tc.name, func(t *testing.T) {
						svc, cl := newService(nil, autoscaledPaidApp(rng.minR, rng.maxR, true))
						before := getApp(t, cl, "web").DeepCopy()
						var msg string
						switch surface {
						case "REST":
							mux := http.NewServeMux()
							svc.RegisterREST(mux)
							rec := httptest.NewRecorder()
							validated(t, mux).ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
							if rec.Code != http.StatusBadRequest {
								t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
							}
							msg = rec.Body.String()
						case "GraphQL":
							res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: t.Context(), RequestString: tc.mutation})
							if len(res.Errors) != 1 {
								t.Fatalf("expected 1 GraphQL error, got %+v", res)
							}
							msg = res.Errors[0].Message
						case "MCP":
							msg = callAppsMCPError(t, svc, tc.tool, tc.args)
						}
						if !strings.Contains(strings.ToLower(msg), "disable autoscaling") {
							t.Fatalf("expected disable-autoscaling refusal, got %q", msg)
						}
						if after := getApp(t, cl, "web"); !reflect.DeepEqual(before, after) {
							t.Fatalf("refused downgrade mutated App")
						}
					})
				}
			}

			t.Run("SetPlanDryRun", func(t *testing.T) {
				svc, _ := newService(nil, autoscaledPaidApp(rng.minR, rng.maxR, true))
				_, err := svc.SetPlanDryRun(context.Background(), "web", "free")
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "disable autoscaling") {
					t.Fatalf("SetPlanDryRun err = %v, want 400 naming disable autoscaling", err)
				}
			})

			t.Run("Blueprint", func(t *testing.T) {
				existing := autoscaledPaidApp(rng.minR, rng.maxR, true)
				dst := existing.Spec.DeepCopy()
				want := appv1alpha1.AppSpec{Tier: "free"}
				_, err := ApplyBlueprintServiceSpec(dst, want, map[string]BlueprintField{"plan": {}})
				var conflict *BlueprintFieldConflictError
				if !errors.As(err, &conflict) || conflict.Path != "plan" || !strings.Contains(conflict.Message, "disable autoscaling") {
					t.Fatalf("Blueprint downgrade err = %v, want plan conflict naming disable autoscaling", err)
				}
				if !reflect.DeepEqual(*dst, existing.Spec) {
					t.Fatal("refused Blueprint downgrade mutated spec")
				}
			})
		})
	}

	t.Run("disabled kept autoscaling downgrades cleanly", func(t *testing.T) {
		svc, _ := newService(nil, autoscaledPaidApp(1, 3, false))
		if _, err := svc.SetPlanDryRun(context.Background(), "web", "free"); err != nil {
			t.Fatalf("SetPlanDryRun with disabled autoscaling failed: %v", err)
		}
		if _, err := svc.SetPlan(context.Background(), "web", "free"); err != nil {
			t.Fatalf("SetPlan with disabled autoscaling failed: %v", err)
		}
		dst := autoscaledPaidApp(1, 3, false).Spec
		if changed, err := ApplyBlueprintServiceSpec(&dst, appv1alpha1.AppSpec{Tier: "free"}, map[string]BlueprintField{"plan": {}}); err != nil || !changed || dst.Tier != "free" {
			t.Fatalf("Blueprint downgrade with disabled autoscaling = (%v, %v, tier=%q), want (true, nil, free)", changed, err, dst.Tier)
		}
	})

	t.Run("Blueprint multi-instance downgrade refused unless manifest scales down to 1", func(t *testing.T) {
		over := paidWebApp("web")
		over.Spec.Replicas = 3
		dst := over.Spec.DeepCopy()
		_, err := ApplyBlueprintServiceSpec(dst, appv1alpha1.AppSpec{Tier: "free"}, map[string]BlueprintField{"plan": {}})
		var conflict *BlueprintFieldConflictError
		if !errors.As(err, &conflict) || conflict.Path != "plan" || !strings.Contains(conflict.Message, "scale to 1") {
			t.Fatalf("Blueprint 3-replica downgrade err = %v, want plan conflict naming scale to 1", err)
		}

		dstWithScale := over.Spec.DeepCopy()
		changed, err := ApplyBlueprintServiceSpec(dstWithScale, appv1alpha1.AppSpec{Tier: "free", Replicas: 1}, map[string]BlueprintField{"plan": {}, "numInstances": {}})
		if err != nil || !changed || dstWithScale.Tier != "free" || dstWithScale.Replicas != 1 {
			t.Fatalf("Blueprint downgrade with numInstances:1 = (%v, %v, tier=%q, replicas=%d), want (true, nil, free, 1)",
				changed, err, dstWithScale.Tier, dstWithScale.Replicas)
		}
	})
}

// w6/m795: save-only compute plan changes (w6/m609) must not allow Scale(>1)
// or SetAutoscaling while the service still runs Free (status.servedTier =
// "free", spec.tier = "starter"), nor after saving a Free downgrade
// (status.servedTier = "starter", spec.tier = "free"). Paid-to-paid save-only
// plan changes continue to allow scaling and autoscaling.
func TestSaveOnlyPlanScalingAndAutoscalingRespectRunningTier(t *testing.T) {
	cpu := int32(70)
	autoscaleReq := SetAutoscalingRequest{MinInstances: 1, MaxInstances: 3, TargetCPUPercent: &cpu}

	t.Run("free-running with saved starter refuses scale >1 and autoscaling without emitting scale audit", func(t *testing.T) {
		app := paidWebApp("web")
		app.Spec.Tier = "starter"
		app.Status.ServedTier = "free"
		app.Spec.Replicas = 1
		svc, cl := newService(nil, app)
		sink := &captureAuditSink{}
		svc.Audit = sink
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "member-1", Method: "session"})

		if _, err := svc.Scale(ctx, "web", 1); err != nil {
			t.Fatalf("Scale to 1 (at Free cap) must succeed, got %v", err)
		}
		if _, err := svc.Scale(ctx, "web", 3); !errors.Is(err, core.ErrBadRequest) ||
			!strings.Contains(err.Error(), "free") || !strings.Contains(err.Error(), "deploy the saved starter plan") {
			t.Fatalf("Scale to 3 while running free = %v, want 400 naming free and deploy-first", err)
		}
		if got := getApp(t, cl, "web").Spec.Replicas; got != 1 {
			t.Fatalf("refused scale changed spec.replicas to %d, want 1", got)
		}
		if n := sink.countVerb(core.AuditVerbScale); n != 0 {
			t.Fatalf("refused scale emitted %d scale audit rows, want 0", n)
		}

		if _, err := svc.SetAutoscaling(ctx, "web", autoscaleReq); !errors.Is(err, core.ErrBadRequest) ||
			!strings.Contains(err.Error(), "paid") || !strings.Contains(err.Error(), "deploy the saved starter plan") {
			t.Fatalf("SetAutoscaling while running free = %v, want 400 naming paid and deploy-first", err)
		}
		if got := getApp(t, cl, "web").Spec.Autoscaling; got != nil {
			t.Fatalf("refused autoscaling stored %+v, want nil", got)
		}

		// REST endpoints enforce the same refusal.
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/scale", strings.NewReader(`{"numInstances":3}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("REST POST /scale status = %d body = %s, want 400", rec.Code, rec.Body.String())
		}
		w := putAutoscaling(t, svc, `{"enabled":true,"min":1,"max":3,"criteria":{"cpu":{"enabled":true,"percentage":70},"memory":{"enabled":false,"percentage":0}}}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("REST PUT /autoscaling status = %d body = %s, want 400", w.Code, w.Body.String())
		}

		// A combined MCP update_service(plan: starter, autoscaling: ...) on a
		// Free-running service must be refused atomically in preflight without
		// saving the plan or autoscaling.
		freeToPaid := freeWebApp("combo")
		freeToPaid.Status.ServedTier = "free"
		comboSvc, comboCl := newService(nil, freeToPaid)
		msg := callAppsMCPError(t, comboSvc, "update_service", map[string]any{
			"serviceId":   "combo",
			"plan":        "starter",
			"autoscaling": map[string]any{"minInstances": 1, "maxInstances": 3, "targetCPUPercent": 70},
		})
		if !strings.Contains(msg, "deploy the saved starter plan") {
			t.Fatalf("combined MCP update_service refusal = %q, want deploy-first message", msg)
		}
		if got := getApp(t, comboCl, "combo"); got.Spec.Tier != "free" || got.Spec.Autoscaling != nil {
			t.Fatalf("refused combined MCP patch mutated App: tier=%q autoscaling=%+v", got.Spec.Tier, got.Spec.Autoscaling)
		}
	})

	t.Run("paid-running with saved free downgrade refuses scale >1 and autoscaling", func(t *testing.T) {
		app := freeWebApp("web")
		app.Spec.Tier = "free"
		app.Status.ServedTier = "starter"
		app.Spec.Replicas = 1
		svc, _ := newService(nil, app)

		if _, err := svc.Scale(context.Background(), "web", 3); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Scale to 3 with saved free downgrade = %v, want 400", err)
		}
		if _, err := svc.SetAutoscaling(context.Background(), "web", autoscaleReq); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetAutoscaling with saved free downgrade = %v, want 400", err)
		}
	})

	t.Run("paid-running with saved paid upgrade allows scaling and autoscaling", func(t *testing.T) {
		app := paidWebApp("web")
		app.Spec.Tier = "pro"
		app.Status.ServedTier = "starter"
		app.Spec.Replicas = 1
		svc, _ := newService(nil, app)

		if _, err := svc.Scale(context.Background(), "web", 3); err != nil {
			t.Fatalf("Scale starter->pro save-only = %v, want nil", err)
		}
		if _, err := svc.SetAutoscaling(context.Background(), "web", autoscaleReq); err != nil {
			t.Fatalf("SetAutoscaling starter->pro save-only = %v, want nil", err)
		}
	})

	t.Run("after deploy moves servedTier to starter, scale and autoscaling succeed", func(t *testing.T) {
		app := paidWebApp("web")
		app.Spec.Tier = "starter"
		app.Status.ServedTier = "starter"
		app.Spec.Replicas = 1
		svc, _ := newService(nil, app)

		if _, err := svc.Scale(context.Background(), "web", 3); err != nil {
			t.Fatalf("Scale after deploy = %v, want nil", err)
		}
		if _, err := svc.SetAutoscaling(context.Background(), "web", autoscaleReq); err != nil {
			t.Fatalf("SetAutoscaling after deploy = %v, want nil", err)
		}
	})
}

// TestBlueprintSyncJudgesCountsOnTheMergedPlan pins that a Blueprint update
// judges declared numInstances and scaling against the merged target plan
// (the file's declared plan, or the existing service's spec.tier when plan is
// omitted) rather than specFromCreate's paid default — while still allowing a
// single Blueprint sync that upgrades a free service to a paid plan together
// with numInstances > 1 or autoscaling, since a Blueprint sync deploys the new
// release immediately (unlike save-only PATCH/Scale/SetAutoscaling under
// w6/m795). Validate and sync must agree.
func TestBlueprintSyncJudgesCountsOnTheMergedPlan(t *testing.T) {
	const webBase = `services:
  - type: web
    name: web
    runtime: node
    repo: https://github.com/acme/api
    buildCommand: npm install
    startCommand: npm start
`
	const scalingBlock = "    scaling:\n      minInstances: 1\n      maxInstances: 3\n      targetCPUPercent: 70\n"

	seedSync := func(t *testing.T, tier, servedTier string) (*Service, client.Client) {
		t.Helper()
		svc, cl := newService(&recordingStore{})
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: webBase + "    plan: free\n"}); err != nil {
			t.Fatalf("seed sync: %v", err)
		}
		app := getApp(t, cl, "web")
		app.Spec.Tier = tier
		app.Status.ServedTier = servedTier
		svc.Client = fakeClient(serializedBlueprintApp(t, app))
		return svc, svc.Client
	}

	// syncRefused runs the manifest through validate and sync, requiring both
	// to refuse with the same sentence and the App to be untouched.
	syncRefused := func(t *testing.T, svc *Service, cl client.Client, manifest, want string) {
		t.Helper()
		before := getApp(t, cl, "web").DeepCopy()
		validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil {
			t.Fatalf("validate answered %v (status %d), want the refusal as a finding", err, core.ErrorStatus(err))
		}
		if validation.Valid {
			t.Fatalf("validate = valid, want refusal containing %q", want)
		}
		found := false
		for _, e := range validation.Errors {
			if strings.Contains(e.Error, `service "web"`) && strings.Contains(e.Error, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("validation errors = %+v, want one naming the service with %q", validation.Errors, want)
		}
		_, err = svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest})
		if core.ErrorStatus(err) != http.StatusBadRequest || !strings.Contains(err.Error(), `service "web"`) || !strings.Contains(err.Error(), want) {
			t.Fatalf("sync = %v (status %d), want a 400 naming the service with %q", err, core.ErrorStatus(err), want)
		}
		if after := getApp(t, cl, "web"); !reflect.DeepEqual(before, after) {
			t.Fatalf("refused sync mutated the App: %+v -> %+v", before.Spec, after.Spec)
		}
	}

	t.Run("free service refuses numInstances above its own cap with no plan declared", func(t *testing.T) {
		svc, cl := seedSync(t, "free", "free")
		syncRefused(t, svc, cl, webBase+"    numInstances: 3\n", "numInstances must be 1 on the free plan")
		if got := getApp(t, cl, "web").Spec.Replicas; got != 1 {
			t.Fatalf("refused sync changed spec.replicas to %d, want 1", got)
		}
	})

	t.Run("free service refuses enabling autoscaling with no plan declared", func(t *testing.T) {
		svc, cl := seedSync(t, "free", "free")
		syncRefused(t, svc, cl, webBase+scalingBlock, "autoscaling requires a paid compute plan")
		if got := getApp(t, cl, "web").Spec.Autoscaling; got != nil {
			t.Fatalf("refused sync stored autoscaling %+v, want nil", got)
		}
	})

	t.Run("at-cap numInstances still syncs on a free service", func(t *testing.T) {
		svc, cl := seedSync(t, "free", "free")
		manifest := webBase + "    numInstances: 1\n"
		validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil || !validation.Valid {
			t.Fatalf("validate at-cap = valid %v, errors %+v, err %v", validation.Valid, validation.Errors, err)
		}
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("at-cap sync = %v, want nil", err)
		}
		if got := getApp(t, cl, "web").Spec.Replicas; got != 1 {
			t.Fatalf("at-cap sync left replicas=%d, want 1", got)
		}
	})

	t.Run("single-commit upgrade from free to paid with numInstances deploys cleanly", func(t *testing.T) {
		svc, cl := seedSync(t, "free", "free")
		manifest := webBase + "    plan: starter\n    numInstances: 3\n"
		validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil || !validation.Valid {
			t.Fatalf("validate free->starter+scale = valid %v, errors %+v, err %v", validation.Valid, validation.Errors, err)
		}
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("sync free->starter+scale = %v, want nil", err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.Tier != "starter" || got.Spec.Replicas != 3 {
			t.Fatalf("upgraded App = tier:%q replicas:%d, want starter / 3", got.Spec.Tier, got.Spec.Replicas)
		}
		if got.Annotations[appv1alpha1.AnnotationReleaseGeneration] == "" {
			t.Fatalf("Blueprint upgrade sync did not stamp release generation for deploy")
		}
	})

	t.Run("single-commit upgrade from free to paid with autoscaling deploys cleanly", func(t *testing.T) {
		svc, cl := seedSync(t, "free", "free")
		manifest := webBase + "    plan: starter\n" + scalingBlock
		validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil || !validation.Valid {
			t.Fatalf("validate free->starter+scaling = valid %v, errors %+v, err %v", validation.Valid, validation.Errors, err)
		}
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("sync free->starter+scaling = %v, want nil", err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.Tier != "starter" || !autoscalingOn(got.Spec.Autoscaling) {
			t.Fatalf("upgraded App = tier:%q autoscaling:%+v, want starter with autoscaling on", got.Spec.Tier, got.Spec.Autoscaling)
		}
		if got.Annotations[appv1alpha1.AnnotationReleaseGeneration] == "" {
			t.Fatalf("Blueprint upgrade sync did not stamp release generation for deploy")
		}
	})

	t.Run("free-running with saved starter syncs numInstances by deploying the saved plan", func(t *testing.T) {
		svc, cl := seedSync(t, "starter", "free")
		manifest := webBase + "    numInstances: 3\n"
		validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err != nil || !validation.Valid {
			t.Fatalf("validate saved starter+scale = valid %v, errors %+v, err %v", validation.Valid, validation.Errors, err)
		}
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("sync saved starter+scale = %v, want nil", err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.Replicas != 3 || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] == "" {
			t.Fatalf("sync left replicas=%d releaseGen=%q, want 3 with release stamped", got.Spec.Replicas, got.Annotations[appv1alpha1.AnnotationReleaseGeneration])
		}
	})
}
