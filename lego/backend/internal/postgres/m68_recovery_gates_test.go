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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m68 F5 — recovery is a create, and pays a create's price.
//
// Recover provisions a NEW managed Postgres on a caller-selected (or inherited)
// plan. It was written as its own create path and reached Client.Create with
// neither RequirePaymentMethod nor RequireBillingMutation, while CreatePostgres
// and SetPlan enforce both for the identical resource cost — so a developer
// could provision paid capacity in a workspace whose billing state should have
// refused it, and could do so repeatedly.
//
// This is the third entry in what TestPaidIntentGuardCoversPostgresCreateAndBothPlanUpdatePaths
// calls the create-and-plan-update set. It is here rather than folded into that
// test because recovery's preconditions differ (a backed-up source instance).

// refusingBillingGate refuses every mutation, standing in for a workspace whose
// billing state is enforced (unpaid invoice, suspended contract).
type refusingBillingGate struct{ calls []string }

func (g *refusingBillingGate) CheckBillingMutationAllowed(_ context.Context, workspaceID string) error {
	g.calls = append(g.calls, workspaceID)
	return core.ErrBillingEnforced
}

// backedUpSource is a Ready, backed-up Database owned by tea-a — the only shape
// Recover accepts as a source.
func backedUpSource(t *testing.T, plan string) (*Service, *appv1alpha1.Database) {
	t.Helper()
	svc, cl := newServicePostgresResources()
	src := seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{Name: "orders", Plan: plan}, true)
	// The PITR window is established: these tests pin the billing gates, and
	// since w6/m117 Recover refuses before ever reaching them when the source
	// has no restore point.
	seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-08-01T00:00:00Z", "2026-08-02T00:00:00Z")
	src.Labels = map[string]string{core.LabelTenant: "tea-a", core.LabelWorkspace: "tea-a"}
	if err := cl.Update(context.Background(), src); err != nil {
		t.Fatalf("label source: %v", err)
	}
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	return svc, src
}

func TestRecoveryEnforcesPaymentMethodForPaidPlans(t *testing.T) {
	t.Run("caller-selected paid plan", func(t *testing.T) {
		svc, _ := backedUpSource(t, "free")
		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "basic-256mb"})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("paid recovery err=%v, want ErrPaymentRequired", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Fatalf("payment gate calls=%v, want one for the source's workspace", gate.calls)
		}
	})

	t.Run("plan INHERITED from a paid source", func(t *testing.T) {
		// The inherited case is the one a plan-only reading of the code misses:
		// omitting `plan` does not make the recovery free, it makes it cost
		// whatever the source costs.
		svc, _ := backedUpSource(t, "basic-256mb")
		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("inherited-paid recovery err=%v, want ErrPaymentRequired", err)
		}
	})

	t.Run("a paid source refuses the free plan before the paid gate", func(t *testing.T) {
		// Render's recover-postgres plan "Cannot be a lower tier plan than the
		// original database" (w6/m732): a basic-256mb source never recovers
		// onto free, as w31/313's live repro did, and the refusal names the
		// lowest plan it may choose before any gate or write.
		svc, _ := backedUpSource(t, "basic-256mb")
		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "free"})
		if errorCode(err) != "RECOVERY_PLAN_BELOW_SOURCE" || !strings.Contains(err.Error(), "choose basic-256mb or a higher plan") {
			t.Fatalf("free recovery of a basic-256mb source => %v, want RECOVERY_PLAN_BELOW_SOURCE naming basic-256mb", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("a refused recovery consulted the paid gate: %v", gate.calls)
		}
		var databases appv1alpha1.DatabaseList
		if err := svc.Client.List(context.Background(), &databases); err != nil || len(databases.Items) != 1 {
			t.Fatalf("a refused recovery left %d databases (%v), want the source alone", len(databases.Items), err)
		}
	})

	t.Run("free plan does not consult the paid gate", func(t *testing.T) {
		// Only a source on free may recover onto free: one downgraded to free
		// whose backups the operator has not yet turned off.
		svc, _ := backedUpSource(t, "free")
		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "free"}); errorCode(err) != core.FreeInstanceLimitCode {
			t.Fatalf("free recovery of a free source => %v, want the one-free rule's refusal", err)
		}
		if len(gate.calls) != 0 {
			t.Fatalf("free recovery consulted the paid gate: %v", gate.calls)
		}
	})
}

func TestRecoveryIsRefusedDuringABillingMutationLock(t *testing.T) {
	// Unlike the payment gate, this one applies on EVERY plan: a locked
	// workspace may not provision at all, free or not.
	for _, plan := range []string{"free", "basic-256mb"} {
		svc, _ := backedUpSource(t, plan)
		gate := &refusingBillingGate{}
		svc.Billing = gate

		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Errorf("recovery on %s during a billing lock => %v, want ErrBillingEnforced", plan, err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Errorf("billing gate calls=%v, want one for the source's workspace", gate.calls)
		}
	}
}

func TestPermittedRecoveryStillCreatesTheIntendedInstance(t *testing.T) {
	// The gates must not change what a permitted recovery produces.
	svc, src := backedUpSource(t, "basic-256mb")
	svc.Payment = &switchablePaymentGate{bound: true}

	out, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{
		Name:       "restored",
		TargetTime: new("2026-08-10T00:00:00Z"),
	})
	if err != nil {
		t.Fatalf("permitted recovery => %v", err)
	}
	if out.Name != "restored" || out.Plan != "basic-256mb" {
		t.Fatalf("view = %+v, want the inherited plan under the new name", out)
	}

	var created appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), clientKey(out.ID), &created); err != nil {
		t.Fatalf("get recovered db: %v", err)
	}
	if created.Spec.Recovery == nil ||
		created.Spec.Recovery.SourceDatabase != src.Name ||
		created.Spec.Recovery.TargetTime != "2026-08-10T00:00:00Z" {
		t.Fatalf("recovery spec = %+v, want the source + PITR target preserved", created.Spec.Recovery)
	}
	if created.Labels[core.LabelTenant] != "tea-a" {
		t.Fatalf("recovered db labels = %v, want the source's workspace", created.Labels)
	}
}

// TestRecoveryValidatesOnlyCallerSuppliedPlanAndVersion pins the boundary the
// gates sit behind. Validating the RESOLVED values instead would refuse to
// recover an instance whose plan has since left the catalog, or whose version is
// empty because it takes the operator's default — a real instance, unrecoverable.
func TestRecoveryValidatesOnlyCallerSuppliedPlanAndVersion(t *testing.T) {
	t.Run("caller-supplied garbage is refused", func(t *testing.T) {
		svc, _ := backedUpSource(t, "free")
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "r", Plan: "not-a-plan"}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("bogus plan => %v, want ErrBadRequest", err)
		}
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "r", Version: "99"}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("bogus version => %v, want ErrBadRequest", err)
		}
	})

	t.Run("an inherited empty version still recovers", func(t *testing.T) {
		svc, _ := backedUpSource(t, "basic-256mb") // seeded with no Version at all
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"}); err != nil {
			t.Fatalf("recovery of a default-version instance => %v, want success", err)
		}
	})
}

// A recovery onto the free plan is a free create: beside the workspace's free
// database it is refused with FREE_INSTANCE_LIMIT and writes nothing, as
// CreatePostgres refuses it. Only a free source still recovers onto free
// (w6/m732's floor refuses free for every paid one): one downgraded to free
// whose backups the operator has not yet turned off, which is itself the
// workspace's free database.
func TestARecoveryOntoFreeBesideAFreeDatabaseIsRefused(t *testing.T) {
	svc, _ := backedUpSource(t, core.FreePlanID)
	_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
	if errorCode(err) != core.FreeInstanceLimitCode || !strings.Contains(err.Error(), "(orders)") {
		t.Fatalf("free recovery beside a free database = %v, want FREE_INSTANCE_LIMIT naming orders", err)
	}
	var databases appv1alpha1.DatabaseList
	if err := svc.Client.List(context.Background(), &databases); err != nil || len(databases.Items) != 1 {
		t.Fatalf("a refused recovery left %d databases (%v), want the source alone", len(databases.Items), err)
	}
	if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "basic-256mb"}); err != nil {
		t.Fatalf("a recovery onto a paid plan => %v, want success", err)
	}
}

// w34/006: Render's API spells a recovery's plan basic_256mb, pro_4gb or
// 1c-4g. The recovered copy's spec.plan is the catalog id on every surface,
// because the CRD's enum refuses the alias (production answered 500 with the
// CR rejected); an unknown plan is still a 400 and creates nothing.
func TestRecoveryWritesTheCanonicalPlanForARenderAliasOnEverySurface(t *testing.T) {
	recoverWithPlan := func(t *testing.T, svc *Service, surface, plan string) (ok bool) {
		t.Helper()
		rest := func(path, body string, created int) bool {
			res := serveREST(svc, http.MethodPost, path, body)
			if res.Code != created && res.Code != http.StatusBadRequest {
				t.Fatalf("%s with plan %q answered %d %s", path, plan, res.Code, res.Body)
			}
			return res.Code == created
		}
		switch surface {
		case "REST": // Render's endpoint answers 200
			return rest("/v1/postgres/dpg-src/recovery", `{"restoreName":"restored","plan":"`+plan+`"}`, http.StatusOK)
		case "REST /recover": // bex's native alias answers 201
			return rest("/v1/postgres/dpg-src/recover", `{"name":"restored","plan":"`+plan+`"}`, http.StatusCreated)
		case "GraphQL":
			schema, err := pgGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
				VariableValues: map[string]any{"p": plan},
				RequestString:  `mutation($p:String) { recoverDatabase(id:"dpg-src", name:"restored", plan:$p) { id } }`})
			return len(res.Errors) == 0
		case "MCP":
			session, cleanup := pgMCPSession(t, svc)
			defer cleanup()
			res, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{Name: "recover_postgres",
				Arguments: map[string]any{"postgresId": "dpg-src", "name": "restored", "plan": plan}})
			if err != nil {
				t.Fatal(err)
			}
			return !res.IsError
		}
		t.Fatalf("unknown surface %q", surface)
		return false
	}
	for _, surface := range []string{"REST", "REST /recover", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			for alias, want := range map[string]string{"basic_256mb": "basic-256mb", "pro_4gb": "pro-4gb", "1c-4g": "pro-4gb", "basic-1gb": "basic-1gb"} {
				svc, _ := backedUpSource(t, "basic-256mb")
				svc.Payment = &switchablePaymentGate{bound: true}
				if !recoverWithPlan(t, svc, surface, alias) {
					t.Errorf("recovery naming %q was refused", alias)
					continue
				}
				if got := recoveredPlans(t, svc.Client); len(got) != 1 || got[0] != want {
					t.Errorf("recovery naming %q wrote copies on plans %q, want one on %q", alias, got, want)
				}
			}

			svc, _ := backedUpSource(t, "basic-256mb")
			svc.Payment = &switchablePaymentGate{bound: true}
			if recoverWithPlan(t, svc, surface, "basic_512mb") {
				t.Errorf("recovery naming an unknown plan was accepted")
			}
			if got := recoveredPlans(t, svc.Client); len(got) != 0 {
				t.Errorf("a refused recovery created %d copies", len(got))
			}
		})
	}
}

// recoveredPlans is the spec.plan of every recovered copy.
func recoveredPlans(t *testing.T, cl client.Client) []string {
	t.Helper()
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	var plans []string
	for _, d := range list.Items {
		if d.Spec.Recovery != nil {
			plans = append(plans, d.Spec.Plan)
		}
	}
	return plans
}

func clientKey(name string) client.ObjectKey {
	return client.ObjectKey{Name: name, Namespace: "default"}
}

// TestRecoveryRefusesMismatchedMajorVersionOnEverySurface (w36/m840): physical
// PITR can only restore onto the source database's PostgreSQL major version.
// Supplying a different version is refused with 400 POSTGRES_RECOVERY_VERSION_MISMATCH
// across MCP, native REST /recover, and GraphQL without creating a CR or
// consulting billing gates, while omitting version or passing the matching
// major succeeds.
func TestRecoveryRefusesMismatchedMajorVersionOnEverySurface(t *testing.T) {
	setup := func(t *testing.T, srcVer string) *Service {
		t.Helper()
		svc, src := backedUpSource(t, "basic-256mb")
		src.Spec.Version = srcVer
		src.Status.CurrentVersion = srcVer
		if err := svc.Client.Update(context.Background(), src); err != nil {
			t.Fatal(err)
		}
		svc.Payment = &switchablePaymentGate{bound: true}
		return svc
	}

	t.Run("direct service rejects mismatch before billing and accepts match or omitted", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			srcVer  string
			reqVer  string
			wantErr bool
		}{
			{"18 to 16 refused", "18", "16", true},
			{"16 to 18 refused", "16", "18", true},
			{"18 to 18 accepted", "18", "18", false},
			{"18 omitted accepted", "18", "", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				svc := setup(t, tc.srcVer)
				if tc.wantErr {
					// Payment gate would fail if reached; mismatch must refuse first.
					svc.Payment = &switchablePaymentGate{bound: false}
				}
				got, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Version: tc.reqVer})
				if tc.wantErr {
					if !errors.Is(err, core.ErrBadRequest) || errorCode(err) != PostgresRecoveryVersionMismatchCode {
						t.Fatalf("Recover(src=%s, req=%s) = %v, want 400 %s", tc.srcVer, tc.reqVer, err, PostgresRecoveryVersionMismatchCode)
					}
					if n := len(recoveredPlans(t, svc.Client)); n != 0 {
						t.Fatalf("refused recovery created %d CRs", n)
					}
					return
				}
				if err != nil {
					t.Fatalf("Recover(src=%s, req=%s) = %v, want success", tc.srcVer, tc.reqVer, err)
				}
				if got.Version != tc.srcVer {
					t.Fatalf("recovered version = %q, want %q", got.Version, tc.srcVer)
				}
			})
		}
	})

	t.Run("MCP, REST /recover, and GraphQL all refuse mismatched version", func(t *testing.T) {
		// REST /recover
		svc := setup(t, "18")
		res := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-src/recover", `{"name":"restored","version":"16"}`)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), PostgresRecoveryVersionMismatchCode) {
			t.Fatalf("REST /recover mismatch => %d %s, want 400 %s", res.Code, res.Body, PostgresRecoveryVersionMismatchCode)
		}
		if n := len(recoveredPlans(t, svc.Client)); n != 0 {
			t.Fatalf("REST /recover mismatch created %d CRs", n)
		}

		// GraphQL recoverDatabase
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAs("user-a"),
			RequestString: `mutation { recoverDatabase(id:"dpg-src", name:"restored", version:"16") { id } }`,
		})
		if len(gqlRes.Errors) == 0 || !strings.Contains(gqlRes.Errors[0].Message, "PostgreSQL version (18)") {
			t.Fatalf("GraphQL recoverDatabase mismatch errors = %v, want version mismatch error", gqlRes.Errors)
		}
		if n := len(recoveredPlans(t, svc.Client)); n != 0 {
			t.Fatalf("GraphQL mismatch created %d CRs", n)
		}

		// MCP recover_postgres
		session, cleanup := pgMCPSession(t, svc)
		defer cleanup()
		mcpRes, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{
			Name:      "recover_postgres",
			Arguments: map[string]any{"postgresId": "dpg-src", "name": "restored", "version": "16"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !mcpRes.IsError {
			t.Fatalf("MCP recover_postgres mismatch succeeded, want error")
		}
		if n := len(recoveredPlans(t, svc.Client)); n != 0 {
			t.Fatalf("MCP mismatch created %d CRs", n)
		}
	})
}

type quotaCreateErrorClient struct {
	client.Client
	err error
}

func (c quotaCreateErrorClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	if _, ok := obj.(*appv1alpha1.Database); ok {
		return c.err
	}
	return c.Client.Create(ctx, obj, opts...)
}

// TestRecoveryMapsResourceQuotaAndEmitsPostgresCreated (w36/m840): Recover
// delegates CR creation to CreateResource so ResourceQuota rejections become
// 400 WORKSPACE_RESOURCE_LIMIT, and successful recoveries emit Render's
// postgres_created event/webhook.
func TestRecoveryMapsResourceQuotaAndEmitsPostgresCreated(t *testing.T) {
	t.Run("ResourceQuota error maps to 400 WORKSPACE_RESOURCE_LIMIT", func(t *testing.T) {
		svc, _ := backedUpSource(t, "basic-256mb")
		svc.Payment = &switchablePaymentGate{bound: true}
		sink := &webhookAuditSink{}
		svc.Audit = sink
		quotaErr := apierrors.NewForbidden(
			schema.GroupResource{Group: "app.bex.co", Resource: "databases"},
			"dpg-over-cap",
			fmt.Errorf("exceeded quota: tenant-quota, requested: %s=1, used: %s=10, limited: %s=10",
				store.DatabasesQuotaCountKey, store.DatabasesQuotaCountKey, store.DatabasesQuotaCountKey),
		)
		svc.Client = quotaCreateErrorClient{Client: svc.Client, err: quotaErr}

		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
		if !errors.Is(err, core.ErrBadRequest) || errorCode(err) != core.WorkspaceResourceLimitCode {
			t.Fatalf("Recover over quota = %v, want 400 %s", err, core.WorkspaceResourceLimitCode)
		}
		for _, ev := range sink.events {
			if ev.Verb == core.AuditVerbPostgresCreated {
				t.Fatalf("failed Recover emitted %s event: %+v", core.AuditVerbPostgresCreated, ev)
			}
		}
	})

	t.Run("successful recovery emits postgres_created event", func(t *testing.T) {
		svc, _ := backedUpSource(t, "basic-256mb")
		svc.Payment = &switchablePaymentGate{bound: true}
		sink := &webhookAuditSink{}
		svc.Audit = sink

		view, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored"})
		if err != nil {
			t.Fatalf("Recover = %v", err)
		}
		var created []core.AuditEvent
		for _, ev := range sink.events {
			if ev.Verb == core.AuditVerbPostgresCreated {
				created = append(created, ev)
			}
		}
		if len(created) != 1 {
			t.Fatalf("postgres_created events = %d (%+v), want 1", len(created), sink.events)
		}
		ev := created[0]
		if ev.Target != core.DatabaseTarget(view.ID) || ev.TargetName != "restored" {
			t.Fatalf("event = %+v, want target=%s targetName=restored", ev, core.DatabaseTarget(view.ID))
		}
	})
}
