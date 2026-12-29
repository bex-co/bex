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

// plan_spelling_agreement_test.go — every entry surface that names a compute
// plan accepts the same spelling family (w31/377).
//
// The catalog's spelling family is: bex tier ids ("pro-plus"), Render's
// underscore legacy names ("pro_plus"), Render's Blueprint space spellings
// ("pro plus"), and Render's spec-based ids ("4c-8g"). Create (REST, GraphQL,
// MCP, Blueprint) resolves them all through normalizeTierForType; a plan
// update (REST PATCH, GraphQL updateService/updateServicePlan, MCP
// update_service, settings PATCH) must resolve the same family through
// checkPlanPolicy instead of refusing bex ids and space spellings as unknown and a
// paused tier's hyphenated id as unknown instead of INSTANCE_TYPE_UNAVAILABLE.
// MCP create tools advertise the same family in their input-schema enums.

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// planSpellingCell is one row of the create/update agreement matrix: wantTier
// names the accepted tier id, wantCode the refusal code ("" accepts).
var planSpellingCells = []struct {
	plan     string
	wantTier string
	wantCode string
}{
	{"starter", "starter", ""},
	{"standard", "standard", ""},
	{"pro_plus", "pro-plus", ""},
	{"pro-plus", "pro-plus", ""},
	{"pro plus", "pro-plus", ""},
	{"4c-8g", "pro-plus", ""},
	{"pro_max", "pro-max", ""},
	{"pro-max", "pro-max", ""},
	{"pro max", "pro-max", ""},
	{"pro-ultra", "pro-ultra", InstanceTypeUnavailableCode},
	{"pro_ultra", "pro-ultra", InstanceTypeUnavailableCode},
	{"pro ultra", "pro-ultra", InstanceTypeUnavailableCode},
	{"8c-32g", "pro-ultra", InstanceTypeUnavailableCode},
	{"gold", "", "bad-request"},
}

// refusalCode maps a plan-resolution error to its stable code family:
// INSTANCE_TYPE_UNAVAILABLE for a paused tier, "bad-request" for an unknown
// plan, "" for nil.
func refusalCode(err error) string {
	if err == nil {
		return ""
	}
	var coded *core.CodedError
	if errors.As(err, &coded) && coded.Code == InstanceTypeUnavailableCode {
		return InstanceTypeUnavailableCode
	}
	if errors.Is(err, core.ErrBadRequest) {
		return "bad-request"
	}
	return "other: " + err.Error()
}

// TestPlanSpellingsAgreeCreateAndUpdate pins the invariant: for every catalog
// spelling, the create-time resolver and the update-time check accept the
// same tier or refuse with the same code.
func TestPlanSpellingsAgreeCreateAndUpdate(t *testing.T) {
	requirePausedProUltra(t)
	for _, cell := range planSpellingCells {
		createTier, createErr := normalizeTierForType(appv1alpha1.TypeWebService, cell.plan, "")
		updateTier, updateErr := checkPlanOnSeeded(t, cell.plan)
		if refusalCode(createErr) != cell.wantCode {
			t.Errorf("create(%q) code = %q (%v), want %q", cell.plan, refusalCode(createErr), createErr, cell.wantCode)
		}
		if refusalCode(updateErr) != cell.wantCode {
			t.Errorf("update(%q) code = %q (%v), want %q", cell.plan, refusalCode(updateErr), updateErr, cell.wantCode)
		}
		if cell.wantCode == "" && (createTier != cell.wantTier || updateTier != cell.wantTier) {
			t.Errorf("plan %q: create tier = %q, update tier = %q, want both %q",
				cell.plan, createTier, updateTier, cell.wantTier)
		}
		if refusalCode(createErr) != refusalCode(updateErr) {
			t.Errorf("plan %q: create and update disagree: %v vs %v", cell.plan, createErr, updateErr)
		}
		if updateErr != nil && updateTier != "starter" {
			t.Errorf("plan %q: a refused update wrote spec.tier = %q", cell.plan, updateTier)
		}
	}
}

// checkPlanOnSeeded runs the real SetPlan verb against a starter service and
// returns the spec tier it left behind: the newly written id on success, the
// untouched seed on refusal. Each cell seeds and mutates its own service.
func checkPlanOnSeeded(t *testing.T, plan string) (string, error) {
	t.Helper()
	svc, cl := newService(nil)
	seedAppWithPlan(t, cl, "web", "starter")
	_, err := svc.SetPlan(context.Background(), "web", plan)
	return getApp(t, cl, "web").Spec.Tier, err
}

// TestSetPlanRefusesEmptyPlan pins the one deliberate create/update
// asymmetry: an omitted create plan defaults the tier, but an explicit empty
// plan on update stays a 400 rather than silently moving the service.
func TestSetPlanRefusesEmptyPlan(t *testing.T) {
	svc, cl := newService(nil)
	seedAppWithPlan(t, cl, "web", "starter")
	if _, err := svc.SetPlan(context.Background(), "web", ""); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("SetPlan(\"\") = %v, want core.ErrBadRequest", err)
	}
	if got := getApp(t, cl, "web").Spec.Tier; got != "starter" {
		t.Errorf("a refused empty plan wrote spec.tier = %q", got)
	}
}

// TestMCPPlanSpellingsAgreeWithService pins the MCP surface of the same
// invariant through the real tools: update_service (no input-schema plan
// enum, so the Service verdict is the whole answer) and create_web_service
// (whose schema enum must admit the family first) answer a space spelling
// and a bex id exactly as the Service does, dry-run so nothing is written.
func TestMCPPlanSpellingsAgreeWithService(t *testing.T) {
	requirePausedProUltra(t)
	svc, cl := newService(nil)
	seedAppWithPlan(t, cl, "web", "starter")
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	call := func(tool string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s(%v): CallTool err = %v (the schema refused before the verb ran)", tool, args, err)
		}
		return res
	}
	for _, plan := range []string{"pro plus", "pro-plus"} {
		res := call("update_service", map[string]any{"serviceId": "web", "plan": plan, "dryRun": true})
		if res.IsError {
			t.Errorf("update_service(plan=%q, dryRun) = error %s, want the pro-plus preview", plan, mcpResultText(res))
		}
		res = call("create_web_service", map[string]any{
			"name": "spelled", "image": "nginx:1", "runtime": "image",
			"buildCommand": "", "startCommand": "", "plan": plan, "dryRun": true,
		})
		if res.IsError {
			t.Errorf("create_web_service(plan=%q, dryRun) = error %s, want the pro-plus preview", plan, mcpResultText(res))
		}
	}
	if n := countApps(t, cl); n != 1 {
		t.Errorf("dry-run MCP calls wrote %d App(s), want exactly the seeded one", n)
	}
}
