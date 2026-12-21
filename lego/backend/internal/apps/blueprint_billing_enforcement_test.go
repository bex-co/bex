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
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// enforcingBillingGate refuses every mutation for the named workspace, standing
// in for a Stripe dunning lifecycle in the enforced/recovering state.
type enforcingBillingGate struct {
	enforced string
	calls    []string
}

func (g *enforcingBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	if workspaceID == g.enforced {
		return core.ErrBillingEnforced
	}
	return nil
}

// freeBlueprintStack is an all-free service + database stack: only a gate that
// ignores plans (dunning enforcement, ADR075 D7's all-plans card) can refuse it.
const freeBlueprintStack = `services:
  - name: free-web
    type: web
    runtime: image
    image: {url: nginx:alpine}
    plan: free
databases:
  - name: free-db
    plan: free
`

// TestBlueprintApplyIsRefusedUnderBillingEnforcement is the regression test for
// the security-audit run-1 finding: the Blueprint apply path once called only
// the payment-method half of the paid-intent gate (requireStackBilling ->
// RequirePaymentMethod) and never RequireBillingMutation, so a workspace under
// dunning enforcement could provision unlimited new resources via render.yaml.
//
// It uses a FREE manifest on purpose: dunning enforcement blocks ALL mutations
// regardless of plan, so a free stack is refused only when RequireBillingMutation
// is consulted. Against the pre-fix code (early return when no paid plan) the
// free stack is written and this test fails — which is exactly the proof.
func TestBlueprintApplyIsRefusedUnderBillingEnforcement(t *testing.T) {

	t.Run("deploy create refused, nothing written", func(t *testing.T) {
		svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate

		_, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: freeBlueprintStack})
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("enforced Blueprint deploy err = %v, want ErrBillingEnforced", err)
		}
		var apps appv1alpha1.AppList
		var databases appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &apps); err != nil {
			t.Fatal(err)
		}
		if err := cl.List(context.Background(), &databases); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) != 0 || len(databases.Items) != 0 {
			t.Fatalf("enforced Blueprint deploy wrote apps=%d databases=%d (billing bypass)", len(apps.Items), len(databases.Items))
		}
	})

	t.Run("sync refused, manifest not replaced", func(t *testing.T) {
		const originalManifest = `services:
  - name: free-web
    type: web
    runtime: image
    image: {url: nginx:alpine}
    plan: free
`
		blueprints := newFakeBlueprintStore(store.Blueprint{
			ID: "blp-enforced", TenantID: "tea-a", Manifest: originalManifest, Status: "active",
		})
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
		svc.Blueprints = blueprints

		_, err := svc.SyncBlueprint(paidGateContext(), "blp-enforced", "tea-a", freeBlueprintStack, "", nil)
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("enforced Blueprint sync err = %v, want ErrBillingEnforced", err)
		}
		if got := blueprints.blueprints["blp-enforced"].Manifest; got != originalManifest {
			t.Fatalf("enforced Blueprint sync persisted replacement manifest %q", got)
		}
	})

	t.Run("good standing still applies", func(t *testing.T) {
		svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		// Enforcing a DIFFERENT workspace: tea-a is in good standing.
		svc.Billing = &enforcingBillingGate{enforced: "tea-other"}

		if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: freeBlueprintStack}); err != nil {
			t.Fatalf("good-standing Blueprint deploy: %v", err)
		}
		var apps appv1alpha1.AppList
		if err := cl.List(context.Background(), &apps); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) == 0 {
			t.Fatal("good-standing Blueprint deploy wrote no Apps")
		}
	})
}

// TestBlueprintApplyHonorsAllPlansCardGate pins w5/072: with PaymentAllPlans
// (BEX_REQUIRE_PAYMENT_METHOD=all, production), ADR075 D7 requires a bound card
// for every create and every Blueprint apply, free plans included. The stack
// gate once asked for the card only when a resource was paid, so a cardless
// workspace created free services and databases through a Blueprint.
func TestBlueprintApplyHonorsAllPlansCardGate(t *testing.T) {
	written := func(t *testing.T, cl client.Client) int {
		t.Helper()
		var apps appv1alpha1.AppList
		var databases appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &apps); err != nil {
			t.Fatal(err)
		}
		if err := cl.List(context.Background(), &databases); err != nil {
			t.Fatal(err)
		}
		return len(apps.Items) + len(databases.Items)
	}

	t.Run("cardless deploy refused, nothing written", func(t *testing.T) {
		svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		gate := &rejectingPaymentGate{}
		svc.Payment, svc.PaymentAllPlans = gate, true
		_, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: freeBlueprintStack})
		if !errors.Is(err, core.ErrPaymentRequired) || len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Fatalf("all-mode free Blueprint deploy err=%v gate=%v, want ErrPaymentRequired for tea-a", err, gate.calls)
		}
		if n := written(t, cl); n != 0 {
			t.Fatalf("cardless Blueprint deploy wrote %d resources", n)
		}
	})

	t.Run("cardless sync refused, manifest not replaced", func(t *testing.T) {
		const original = "services:\n  - name: free-web\n    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n    plan: free\n"
		blueprints := newFakeBlueprintStore(store.Blueprint{ID: "blp-cardless", TenantID: "tea-a", Manifest: original, Status: "active"})
		svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		svc.Payment, svc.PaymentAllPlans = &rejectingPaymentGate{}, true
		svc.Blueprints = blueprints
		if _, err := svc.SyncBlueprint(paidGateContext(), "blp-cardless", "tea-a", freeBlueprintStack, "", nil); !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("all-mode free Blueprint sync err = %v, want ErrPaymentRequired", err)
		}
		if got := blueprints.blueprints["blp-cardless"].Manifest; got != original {
			t.Fatalf("cardless Blueprint sync persisted replacement manifest %q", got)
		}
	})

	t.Run("cardless Blueprint connect refused", func(t *testing.T) {
		svc, _ := connectionService(t)
		gate := &rejectingPaymentGate{}
		svc.Payment, svc.PaymentAllPlans = gate, true
		_, err := svc.CreateBlueprint(ownershipCtx(), connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite, Name: "bpA"})
		if !errors.Is(err, core.ErrPaymentRequired) || len(gate.calls) == 0 {
			t.Fatalf("all-mode Blueprint connect err=%v gate=%v, want ErrPaymentRequired", err, gate.calls)
		}
	})

	t.Run("bound workspace applies", func(t *testing.T) {
		svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
		gate := &acceptingPaymentGate{}
		svc.Payment, svc.PaymentAllPlans = gate, true
		if _, err := svc.DeployStack(paidGateContext(), DeployRequest{Manifest: freeBlueprintStack}); err != nil {
			t.Fatalf("bound all-mode Blueprint deploy: %v", err)
		}
		if n := written(t, cl); gate.calls == 0 || n == 0 {
			t.Fatalf("bound all-mode deploy consulted gate %d times and wrote %d resources", gate.calls, n)
		}
	})

}

// shedBlueprint is a stack whose Postgres pays for every add-on a sync can
// shed: high availability, disk autoscaling and two read replicas.
const shedBlueprint = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:alpine}
    plan: starter
databases:
  - name: orders
    plan: 1c-2g
    highAvailability:
      enabled: true
    storageAutoscalingEnabled: true
    readReplicas: [{name: east}, {name: west}]
`

// TestBlueprintSyncShedsPostgresAddOnsUnderBillingEnforcement pins w5/229: a
// workspace under billing enforcement sheds a Postgres's paid add-ons by
// Blueprint sync, as it can through REST, GraphQL and MCP (w5/m1058), while a
// file that adds anything billed, or changes anything else, still answers
// BILLING_ENFORCED, keeps the stored manifest and writes nothing.
func TestBlueprintSyncShedsPostgresAddOnsUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	blueprints := newFakeBlueprintStore(store.Blueprint{ID: "blp-shed", TenantID: "tea-a", Manifest: shedBlueprint, Status: "active"})
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	svc.Blueprints = blueprints
	if _, err := svc.SyncBlueprint(ctx, "blp-shed", "tea-a", shedBlueprint, "", nil); err != nil {
		t.Fatalf("good-standing sync: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	orders := func(t *testing.T) appv1alpha1.Database {
		t.Helper()
		var databases appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &databases); err != nil || len(databases.Items) != 1 {
			t.Fatalf("databases = %+v, %v; want orders alone", databases.Items, err)
		}
		return databases.Items[0]
	}
	web := func(t *testing.T) appv1alpha1.App {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
			t.Fatalf("apps = %+v, %v; want web alone", apps.Items, err)
		}
		return apps.Items[0]
	}
	refused := func(t *testing.T, manifest string) {
		t.Helper()
		storedBefore := blueprints.blueprints["blp-shed"].Manifest
		dbBefore, appBefore := orders(t), web(t)
		if _, err := svc.SyncBlueprint(ctx, "blp-shed", "tea-a", manifest, "", nil); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("sync err = %v, want ErrBillingEnforced", err)
		}
		if got := blueprints.blueprints["blp-shed"].Manifest; got != storedBefore {
			t.Fatalf("refused sync stored manifest %q", got)
		}
		if dbAfter, appAfter := orders(t), web(t); !reflect.DeepEqual(dbAfter.Spec, dbBefore.Spec) || !reflect.DeepEqual(appAfter.Spec, appBefore.Spec) {
			t.Fatalf("refused sync wrote: database %+v -> %+v, service %+v -> %+v", dbBefore.Spec, dbAfter.Spec, appBefore.Spec, appAfter.Spec)
		}
	}
	shed := strings.NewReplacer(
		"highAvailability:\n      enabled: true", "highAvailability:\n      enabled: false",
		"storageAutoscalingEnabled: true", "storageAutoscalingEnabled: false",
		"[{name: east}, {name: west}]", "[{name: east}]",
	).Replace(shedBlueprint)

	t.Run("the same file with one added replica is refused", func(t *testing.T) {
		refused(t, strings.Replace(shed, "[{name: east}]", "[{name: east}, {name: north}]", 1))
	})
	t.Run("a renamed replica is refused", func(t *testing.T) {
		refused(t, strings.Replace(shed, "[{name: east}]", "[{name: north}]", 1))
	})
	t.Run("shedding beside a service change is refused", func(t *testing.T) {
		refused(t, strings.Replace(shed, "nginx:alpine", "nginx:latest", 1))
	})
	t.Run("a paid plan change is refused", func(t *testing.T) {
		refused(t, strings.Replace(shed, "plan: 1c-2g", "plan: 2c-4g", 1))
	})
	t.Run("turning HA off, autoscaling off and dropping a replica applies", func(t *testing.T) {
		if _, err := svc.SyncBlueprint(ctx, "blp-shed", "tea-a", shed, "", nil); err != nil {
			t.Fatalf("shedding sync under enforcement: %v", err)
		}
		got := orders(t).Spec
		if got.HighAvailability || got.DiskAutoscaling || len(got.ReadReplicas) != 1 || got.ReadReplicas[0].Name != "east" || got.Plan != "1c-2g" {
			t.Fatalf("shed spec = %+v, want HA and autoscaling off, east alone, on 1c-2g", got)
		}
		if stored := blueprints.blueprints["blp-shed"].Manifest; stored != shed {
			t.Fatalf("stored manifest %q, want the shedding file", stored)
		}
	})
	t.Run("a re-sent file applies", func(t *testing.T) {
		if _, err := svc.SyncBlueprint(ctx, "blp-shed", "tea-a", shed, "", nil); err != nil {
			t.Fatalf("unchanged sync under enforcement: %v", err)
		}
	})
	t.Run("turning HA back on is refused", func(t *testing.T) {
		refused(t, shedBlueprint)
	})
	t.Run("dropping every replica applies", func(t *testing.T) {
		if _, err := svc.SyncBlueprint(ctx, "blp-shed", "tea-a", strings.Replace(shed, "[{name: east}]", "[]", 1), "", nil); err != nil {
			t.Fatalf("dropping every replica under enforcement: %v", err)
		}
		if got := orders(t).Spec.ReadReplicas; len(got) != 0 {
			t.Fatalf("replicas = %+v, want none", got)
		}
	})
}

// TestBlueprintDeployShedsUnderBillingEnforcement: a direct stack deploy
// (POST /v1/blueprints/deploy, MCP deploy, GraphQL deployStack) shares the
// sync's gate: shedding a Postgres's replicas applies under enforcement, and
// adding one is refused without a write.
func TestBlueprintDeployShedsUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	const twoReplicas = "databases:\n  - name: orders\n    plan: basic-1gb\n    diskSizeGB: 10\n    readReplicas: [{name: east}, {name: west}]\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: twoReplicas}); err != nil {
		t.Fatalf("good-standing deploy: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	replicas := func() []appv1alpha1.DatabaseReadReplica {
		var databases appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &databases); err != nil || len(databases.Items) != 1 {
			t.Fatalf("databases = %+v, %v", databases.Items, err)
		}
		return databases.Items[0].Spec.ReadReplicas
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(twoReplicas, "{name: west}", "{name: west}, {name: north}", 1)}); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("adding a replica under enforcement: err = %v, want ErrBillingEnforced", err)
	}
	if got := replicas(); len(got) != 2 {
		t.Fatalf("refused deploy wrote replicas %+v", got)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(twoReplicas, "{name: east}, {name: west}", "{name: west}", 1)}); err != nil {
		t.Fatalf("dropping a replica under enforcement: %v", err)
	}
	if got := replicas(); len(got) != 1 || got[0].Name != "west" {
		t.Fatalf("replicas = %+v, want west alone", got)
	}
}

// TestBlueprintDeployMovesPostgresOntoFreeUnderBillingEnforcement: a move
// onto free sheds a paid plan, so a stack making it applies under
// enforcement, as the API's plan change does (w5/m1058); a move to another
// paid plan, even a larger one, is refused.
func TestBlueprintDeployMovesPostgresOntoFreeUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	const small = "databases:\n  - name: cache\n    plan: basic-256mb\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: small}); err != nil {
		t.Fatalf("good-standing deploy: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	plan := func() string {
		var databases appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &databases); err != nil || len(databases.Items) != 1 {
			t.Fatalf("databases = %+v, %v", databases.Items, err)
		}
		return databases.Items[0].Spec.Plan
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(small, "basic-256mb", "basic-1gb", 1)}); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("a paid plan change under enforcement: err = %v, want ErrBillingEnforced", err)
	}
	if got := plan(); got != "basic-256mb" {
		t.Fatalf("refused deploy moved the plan to %q", got)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(small, "basic-256mb", "free", 1)}); err != nil {
		t.Fatalf("moving onto free under enforcement: %v", err)
	}
	if got := plan(); got != "free" {
		t.Fatalf("plan = %q, want free", got)
	}
}
