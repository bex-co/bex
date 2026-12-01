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
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m732: Render's recover-postgres plan "Cannot be a lower tier plan than
// the original database". A recovery naming a plan below the source's answers
// 400 RECOVERY_PLAN_BELOW_SOURCE with the lowest plan it may choose, with the
// same code and message on every surface, before the payment gate or any
// write; the source's plan, a higher one, and none at all still recover.
func TestRecoverRefusesAPlanBelowTheSourcesOnEverySurface(t *testing.T) {
	const want = "plan basic-1gb is a lower tier than the source database's plan 1c-2g; choose 1c-2g or a higher plan"
	for _, surface := range []string{"REST", "REST /recover", "GraphQL", "MCP"} {
		t.Run(surface, func(t *testing.T) {
			// basic_1gb is Render's spelling: the floor reads the canonical id.
			for _, plan := range []string{"basic-1gb", "basic_1gb"} {
				svc, _ := backedUpSource(t, "1c-2g")
				gate := &rejectingPaymentGate{}
				svc.Payment = gate
				code, message := recoverPlanOnSurface(t, svc, surface, plan)
				if code != "RECOVERY_PLAN_BELOW_SOURCE" || message != want {
					t.Errorf("plan %q => %q %q, want RECOVERY_PLAN_BELOW_SOURCE %q", plan, code, message, want)
				}
				if copies := recoveredPlans(t, svc.Client); len(gate.calls) != 0 || len(copies) != 0 {
					t.Errorf("a refused plan reached the payment gate (%v) or created copies on %v", gate.calls, copies)
				}
			}
		})
	}

	for _, plan := range []string{"", "1c-2g", "pro-4gb", "basic-4gb", "2c-4g"} {
		svc, _ := backedUpSource(t, "1c-2g")
		svc.Payment = &switchablePaymentGate{bound: true}
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: plan}); err != nil {
			t.Errorf("plan %q of a 1c-2g source => %v, want it recovered", plan, err)
		}
	}
}

// The refusal names the lowest plan the source allows, which is the source's
// own plan for a catalog plan; an unknown plan still reads the catalog's
// choices rather than the floor; and a source on a plan the price sheet no
// longer lists has no floor at all.
func TestRecoveryPlanFloorEdges(t *testing.T) {
	t.Run("unknown plan reads the catalog error", func(t *testing.T) {
		svc, _ := backedUpSource(t, "basic-4gb")
		_, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "basic_512mb"})
		if err == nil || errorCode(err) != "" || !strings.Contains(err.Error(), "plan must be one of free|basic-256mb") {
			t.Fatalf("unknown plan => %v, want the catalog's plan choices", err)
		}
	})

	t.Run("a retired source plan has no floor", func(t *testing.T) {
		svc, _ := backedUpSource(t, "retired-plan-x")
		svc.Payment = &switchablePaymentGate{bound: true}
		if _, err := svc.Recover(ctxAs("user-a"), "dpg-src", RecoverRequest{Name: "restored", Plan: "basic-256mb"}); err != nil {
			t.Fatalf("recovery of a retired-plan source onto basic-256mb => %v, want it recovered", err)
		}
	})

	t.Run("the floor across the legacy and flexible names", func(t *testing.T) {
		for source, refused := range map[string][]string{
			"basic-256mb": {"free"},
			"basic-1gb":   {"free", "basic-256mb"},
			"1c-2g":       {"free", "basic-256mb", "basic-1gb"},
			"pro-4gb":     {"free", "basic-256mb", "basic-1gb", "1c-2g"},
			"basic-4gb":   {"free", "basic-256mb", "basic-1gb", "1c-2g", "pro-4gb"},
		} {
			got := recoveryPlans(source)
			for _, plan := range tiers.Postgres.IDs() {
				if slices.Contains(refused, plan) == slices.Contains(got, plan) {
					t.Errorf("recoveryPlans(%s) = %v: %s should be refused=%v", source, got, plan, slices.Contains(refused, plan))
				}
			}
			if len(got) == 0 || got[0] != source {
				t.Errorf("recoveryPlans(%s) = %v, want it to start at the source's plan", source, got)
			}
		}
	})
}

// The refusal's "lowest plan" is the first plan recoveryPlans allows, which is
// the cheapest only while the catalog's ladder rises in price; a tier added
// out of order would name the wrong plan.
func TestThePostgresLadderRisesInPrice(t *testing.T) {
	ids := tiers.Postgres.IDs()
	for i := 1; i < len(ids); i++ {
		if atLeast, listed := pricing.Default.PostgresTierAtLeast(ids[i], ids[i-1]); !atLeast || !listed {
			t.Errorf("Postgres tier %s is cheaper than %s before it, or unpriced", ids[i], ids[i-1])
		}
	}
}

// recovery-info names the plans a recovery may choose on GraphQL and MCP (a
// Bex extension the restore dialog lists), Render's REST route keeps its two
// fields, and a database without backups names none.
func TestRecoveryInfoListsTheRecoveryPlansOnEverySurface(t *testing.T) {
	svc, _, _ := pitrSource(t, pitrPlans{plan: "pro"}, pitrAgo(30*pitrDay), pitrAgo(9*time.Hour))
	want := []any{"basic-1gb", "1c-2g", "pro-4gb", "basic-4gb"}
	rest, gql, mcpOut := recoveryInfoOnEverySurface(t, svc)
	if !reflect.DeepEqual(gql["recoveryPlans"], want) || !reflect.DeepEqual(mcpOut["recoveryPlans"], want) {
		t.Errorf("recoveryPlans = GraphQL %v, MCP %v; want %v", gql["recoveryPlans"], mcpOut["recoveryPlans"], want)
	}
	if _, carried := rest["recoveryPlans"]; carried {
		t.Errorf("Render's REST recovery info carries the extension: %v", rest)
	}

	none, cl := newServicePostgresResources()
	seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{Plan: "basic-1gb"}, false)
	if info, err := none.RecoveryInfo(context.Background(), "dpg-src"); err != nil || info.RecoveryPlans != nil {
		t.Errorf("a database without backups lists plans %v (%v), want none", info.RecoveryPlans, err)
	}
}

// recoverPlanOnSurface asks for a recovery of dpg-src onto plan on one surface
// and answers the refusal's code and message.
func recoverPlanOnSurface(t *testing.T, svc *Service, surface, plan string) (code, message string) {
	t.Helper()
	rest := func(path, body string) (string, string) {
		res := serveREST(svc, http.MethodPost, path, body)
		var out struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("%s with plan %q answered %d %s, want 400", path, plan, res.Code, res.Body)
		}
		return out.Code, out.Message
	}
	switch surface {
	case "REST":
		return rest("/v1/postgres/dpg-src/recovery", `{"restoreName":"restored","plan":"`+plan+`"}`)
	case "REST /recover":
		return rest("/v1/postgres/dpg-src/recover", `{"name":"restored","plan":"`+plan+`"}`)
	case "GraphQL":
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			VariableValues: map[string]any{"p": plan},
			RequestString:  `mutation($p:String) { recoverDatabase(id:"dpg-src", name:"restored", plan:$p) { id } }`})
		if len(res.Errors) != 1 {
			t.Fatalf("GraphQL recover errors = %v, want one", res.Errors)
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return code, res.Errors[0].Message
	case "MCP":
		session, cleanup := pgMCPSession(t, svc)
		defer cleanup()
		res, err := session.CallTool(ctxAs("user-a"), &mcp.CallToolParams{Name: "recover_postgres",
			Arguments: map[string]any{"postgresId": "dpg-src", "name": "restored", "plan": plan}})
		if err != nil {
			t.Fatal(err)
		}
		code := admissionMCPErrorCode(t, res)
		text := res.Content[0].(*mcp.TextContent).Text
		return code, strings.TrimPrefix(text, code+": ")
	}
	t.Fatalf("unknown surface %q", surface)
	return "", ""
}
