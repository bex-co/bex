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
	// 1 GB, all that Free holds: storage never shrinks (w3-routine/294).
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: small + "    diskSizeGB: 1\n"}); err != nil {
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

// shedOtherKindsBlueprint is a stack whose service runs three instances and
// whose Key Value is reachable from outside: what a sync can shed of a kind
// other than Postgres.
const shedOtherKindsBlueprint = `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:alpine}
    plan: starter
    numInstances: 3
  - type: keyvalue
    name: cache
    plan: starter
    maxmemoryPolicy: allkeys-lru
    ipAllowList: [{source: 203.0.113.0/24, description: office}]
`

// TestBlueprintSyncShedsServicesAndKeyValuesUnderBillingEnforcement pins
// w5/230: under billing enforcement a Blueprint sync applies what each kind's
// API lets a workspace shed. A Key Value withdraws its external access
// (keyvalue.DunningHolds) and a service runs fewer instances (Scale), while a
// file that changes the eviction policy, moves a plan in either direction,
// adds an instance or a custom domain, or changes the image, which redeploys
// the service, answers BILLING_ENFORCED, keeps the stored manifest and writes
// nothing.
func TestBlueprintSyncShedsServicesAndKeyValuesUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	blueprints := newFakeBlueprintStore(store.Blueprint{ID: "blp-kinds", TenantID: "tea-a", Manifest: shedOtherKindsBlueprint, Status: "active"})
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	svc.Blueprints = blueprints
	if _, err := svc.SyncBlueprint(ctx, "blp-kinds", "tea-a", shedOtherKindsBlueprint, "", nil); err != nil {
		t.Fatalf("good-standing sync: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	cache := func(t *testing.T) appv1alpha1.KeyValue {
		t.Helper()
		var stores appv1alpha1.KeyValueList
		if err := cl.List(context.Background(), &stores); err != nil || len(stores.Items) != 1 {
			t.Fatalf("key values = %+v, %v; want cache alone", stores.Items, err)
		}
		return stores.Items[0]
	}
	web := func(t *testing.T) appv1alpha1.App {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
			t.Fatalf("apps = %+v, %v; want web alone", apps.Items, err)
		}
		return apps.Items[0]
	}
	if got := cache(t).Spec; !got.Public || got.MaxmemoryPolicy == "" {
		t.Fatalf("seeded key value = %+v, want reachable with an eviction policy", got)
	}
	if got := web(t).Spec.Replicas; got != 3 {
		t.Fatalf("seeded replicas = %d, want 3", got)
	}
	refused := func(t *testing.T, manifest string) {
		t.Helper()
		storedBefore := blueprints.blueprints["blp-kinds"].Manifest
		kvBefore, appBefore := cache(t), web(t)
		if _, err := svc.SyncBlueprint(ctx, "blp-kinds", "tea-a", manifest, "", nil); !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("sync err = %v, want ErrBillingEnforced", err)
		}
		if got := blueprints.blueprints["blp-kinds"].Manifest; got != storedBefore {
			t.Fatalf("refused sync stored manifest %q", got)
		}
		if kvAfter, appAfter := cache(t), web(t); !reflect.DeepEqual(kvAfter.Spec, kvBefore.Spec) || !reflect.DeepEqual(appAfter.Spec, appBefore.Spec) {
			t.Fatalf("refused sync wrote: key value %+v -> %+v, service %+v -> %+v", kvBefore.Spec, kvAfter.Spec, appBefore.Spec, appAfter.Spec)
		}
	}
	applies := func(t *testing.T, manifest string) {
		t.Helper()
		if _, err := svc.SyncBlueprint(ctx, "blp-kinds", "tea-a", manifest, "", nil); err != nil {
			t.Fatalf("shedding sync under enforcement: %v", err)
		}
		if stored := blueprints.blueprints["blp-kinds"].Manifest; stored != manifest {
			t.Fatalf("stored manifest %q, want the shedding file", stored)
		}
	}
	closed := strings.Replace(shedOtherKindsBlueprint, "[{source: 203.0.113.0/24, description: office}]", "[]", 1)
	fewer := strings.Replace(closed, "numInstances: 3", "numInstances: 2", 1)

	t.Run("an eviction policy change is refused", func(t *testing.T) {
		refused(t, strings.Replace(shedOtherKindsBlueprint, "allkeys-lru", "volatile-lru", 1))
	})
	t.Run("withdrawing external access beside an eviction policy change is refused", func(t *testing.T) {
		refused(t, strings.Replace(closed, "allkeys-lru", "volatile-lru", 1))
	})
	t.Run("a Key Value plan change is refused", func(t *testing.T) {
		refused(t, strings.Replace(closed, "plan: starter\n    maxmemoryPolicy", "plan: standard\n    maxmemoryPolicy", 1))
	})
	t.Run("withdrawing a Key Value's external access applies", func(t *testing.T) {
		applies(t, closed)
		if got := cache(t).Spec; got.Public || len(got.IPAllowList) != 0 || got.MaxmemoryPolicy != "allkeys-lru" {
			t.Fatalf("key value = %+v, want unreachable with its eviction policy kept", got)
		}
	})
	t.Run("an added instance is refused", func(t *testing.T) {
		refused(t, strings.Replace(closed, "numInstances: 3", "numInstances: 4", 1))
	})
	t.Run("fewer instances beside an image change, which redeploys, is refused", func(t *testing.T) {
		refused(t, strings.Replace(fewer, "nginx:alpine", "nginx:latest", 1))
	})
	t.Run("fewer instances beside a custom domain is refused", func(t *testing.T) {
		refused(t, strings.Replace(fewer, "numInstances: 2", "numInstances: 2\n    domains: [shop.example.com]", 1))
	})
	t.Run("a service plan upgrade is refused", func(t *testing.T) {
		refused(t, strings.Replace(fewer, "plan: starter\n    numInstances", "plan: standard\n    numInstances", 1))
	})
	t.Run("fewer instances applies", func(t *testing.T) {
		applies(t, fewer)
		if got := web(t).Spec; got.Replicas != 2 || got.Image != "nginx:alpine" || got.Tier != "starter" {
			t.Fatalf("service = replicas %d image %q tier %q, want 2 nginx:alpine starter", got.Replicas, got.Image, got.Tier)
		}
	})
	t.Run("a re-sent file applies", func(t *testing.T) {
		applies(t, fewer)
	})
	t.Run("a service plan downgrade is refused", func(t *testing.T) {
		one := strings.Replace(fewer, "numInstances: 2", "numInstances: 1", 1)
		applies(t, one)
		refused(t, strings.Replace(one, "plan: starter\n    numInstances", "plan: free\n    numInstances", 1))
	})
}

// TestBlueprintDeployScalesDownUnderBillingEnforcement: a direct stack
// deploy shares the sync's gate for services too: fewer instances apply
// under enforcement, more are refused without a write.
func TestBlueprintDeployScalesDownUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	const three = "services:\n  - name: web\n    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n    plan: starter\n    numInstances: 3\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: three}); err != nil {
		t.Fatalf("good-standing deploy: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	replicas := func() int32 {
		var apps appv1alpha1.AppList
		if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
			t.Fatalf("apps = %+v, %v", apps.Items, err)
		}
		return apps.Items[0].Spec.Replicas
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(three, "numInstances: 3", "numInstances: 5", 1)}); !errors.Is(err, core.ErrBillingEnforced) {
		t.Fatalf("more instances under enforcement: err = %v, want ErrBillingEnforced", err)
	}
	if got := replicas(); got != 3 {
		t.Fatalf("refused deploy wrote replicas %d", got)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: strings.Replace(three, "numInstances: 3", "numInstances: 1", 1)}); err != nil {
		t.Fatalf("fewer instances under enforcement: %v", err)
	}
	if got := replicas(); got != 1 {
		t.Fatalf("replicas = %d, want 1", got)
	}
}

// TestBlueprintDeployServiceDiskAndAutoscalingUnderBillingEnforcement: under
// enforcement a stack deploy that grows or renames a service's disk, or turns
// a service's autoscaling on or changes it, is refused as the API's
// UpdateDisk and autoscaling settings are, and writes nothing.
func TestBlueprintDeployServiceDiskAndAutoscalingUnderBillingEnforcement(t *testing.T) {
	ctx := paidGateContext()
	svc, cl := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
	const image = "    type: web\n    runtime: image\n    image: {url: nginx:alpine}\n    plan: starter\n"
	const stack = "services:\n" +
		"  - name: web\n" + image + "    scaling: {minInstances: 1, maxInstances: 3, targetCPUPercent: 60}\n" +
		"  - name: api\n" + image +
		"  - name: files\n" + image + "    disk: {name: data, mountPath: /data, sizeGB: 10}\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: stack}); err != nil {
		t.Fatalf("good-standing deploy: %v", err)
	}
	svc.Billing = &enforcingBillingGate{enforced: "tea-a"}
	specs := func(t *testing.T) []appv1alpha1.AppSpec {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 3 {
			t.Fatalf("apps = %+v, %v", apps.Items, err)
		}
		out := make([]appv1alpha1.AppSpec, 0, len(apps.Items))
		for _, a := range apps.Items {
			out = append(out, a.Spec)
		}
		return out
	}
	for _, step := range []struct{ name, manifest string }{
		{"a disk grow", strings.Replace(stack, "sizeGB: 10", "sizeGB: 20", 1)},
		{"a disk rename", strings.Replace(stack, "name: data", "name: files-data", 1)},
		{"a changed autoscaling", strings.Replace(stack, "maxInstances: 3", "maxInstances: 5", 1)},
		{"autoscaling turned on", strings.Replace(stack, "name: api\n"+image, "name: api\n"+image+"    scaling: {minInstances: 1, maxInstances: 2, targetCPUPercent: 70}\n", 1)},
	} {
		t.Run(step.name+" is refused", func(t *testing.T) {
			before := specs(t)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: step.manifest}); !errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("err = %v, want ErrBillingEnforced", err)
			}
			if after := specs(t); !reflect.DeepEqual(after, before) {
				t.Fatalf("refused deploy wrote %+v -> %+v", before, after)
			}
		})
	}
	t.Run("the unchanged file applies", func(t *testing.T) {
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: stack}); err != nil {
			t.Fatalf("unchanged deploy under enforcement: %v", err)
		}
	})
}
