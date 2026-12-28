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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/122 (user decision 2026-10-15): a service created without a plan follows
// Render's 0.5c-512mb default, bex's starter, on every type that runs an
// instance; a static site has no plan; an explicit free stays valid where the
// type allows it.
func TestAnOmittedPlanFollowsRendersPaidDefault(t *testing.T) {
	for _, tc := range []struct {
		svcType, plan, want, wantErr string
	}{
		{svcType: appv1alpha1.TypeWebService, want: "starter"},
		{svcType: appv1alpha1.TypeCronJob, want: "starter"},
		{svcType: appv1alpha1.TypeBackgroundWorker, want: "starter"},
		{svcType: appv1alpha1.TypePrivateService, want: "starter"},
		{svcType: appv1alpha1.TypeStaticSite, want: tiers.Compute.Default().ID},
		{svcType: appv1alpha1.TypeWebService, plan: "free", want: "free"},
		{svcType: appv1alpha1.TypeCronJob, plan: "free", wantErr: "requires a paid plan"},
		{svcType: appv1alpha1.TypeWebService, plan: "0.5c-512mb", want: "starter"},
		{svcType: appv1alpha1.TypeBackgroundWorker, plan: "free", wantErr: "requires a paid plan"},
		{svcType: appv1alpha1.TypePrivateService, plan: "free", wantErr: "requires a paid plan"},
	} {
		t.Run(tc.svcType+"/"+tc.plan, func(t *testing.T) {
			got, err := normalizeTierForType(tc.svcType, tc.plan, "")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("normalizeTierForType = %q, %v; want a refusal of %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("normalizeTierForType = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// Every service bex-api creates stores a tier, plan named or not, so no reader
// has to handle a service without one: the dashboard has no such state
// (w27/015). A build source, a service's carrier, stores one too.
func TestEveryCreateStoresATier(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	const repo = "https://github.com/acme/app"
	want := map[string]string{}
	for svcType, tier := range map[string]string{
		"":                               "starter",
		appv1alpha1.TypeWebService:       "starter",
		appv1alpha1.TypePrivateService:   "starter",
		appv1alpha1.TypeBackgroundWorker: "starter",
		appv1alpha1.TypeCronJob:          "starter",
		appv1alpha1.TypeStaticSite:       tiers.Compute.Default().ID,
	} {
		req := CreateRequest{OwnerID: "tea-a", Name: "svc-" + strings.ReplaceAll(cmp.Or(svcType, "untyped"), "_", "-"), Type: svcType, Image: "nginx:1"}
		switch svcType {
		case appv1alpha1.TypeCronJob:
			req.Schedule = "0 3 * * *"
		case appv1alpha1.TypeStaticSite:
			req.Image, req.Repo, req.PublishPath = "", repo, "dist"
		}
		if _, err := svc.Create(ctx, req); err != nil {
			t.Fatalf("Create(%q): %v", svcType, err)
		}
		want[req.Name] = tier
	}
	for name, req := range map[string]CreateBuildSourceRequest{
		"git":   {Git: &BuildSourceGit{RepoURL: repo, Branch: "main", Runtime: "docker"}},
		"image": {Image: &BuildSourceImage{ImageURL: "nginx:1"}},
	} {
		req.OwnerID, req.Name = "tea-a", name
		src, err := svc.CreateBuildSource(ctx, req)
		if err != nil {
			t.Fatalf("CreateBuildSource(%s): %v", name, err)
		}
		want[src.ID] = "starter"
	}

	var stored appv1alpha1.AppList
	if err := svc.Client.List(ctx, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Items) != len(want) {
		t.Fatalf("stored %d App(s), want %d", len(stored.Items), len(want))
	}
	for _, a := range stored.Items {
		if tier, ok := want[core.AppPublicName(&a)]; !ok || a.Spec.Tier != tier {
			t.Errorf("%s (%q) spec.tier = %q, want %q", core.AppPublicName(&a), a.Spec.Type, a.Spec.Tier, tier)
		}
	}
}

// A Blueprint that omits a web service's plan is paid intent: it is priced at
// starter and trips the payment-method gate, the same as an explicit starter.
func TestAPlanLessBlueprintServiceIsPricedAndGatedAsStarter(t *testing.T) {
	manifest := `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
`
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("ValidateBlueprint: %+v, %v", v, err)
	}
	if v.EstimatedPricing == nil || len(v.EstimatedPricing.Lines) != 1 || v.EstimatedPricing.Lines[0].Tier != "starter" {
		t.Fatalf("estimate = %+v, want one starter line", v.EstimatedPricing)
	}
	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatal(err)
	}
	if !stackHasPaidPlan(st) {
		t.Fatal("a plan-less web service did not count as paid intent for the payment-method gate")
	}
}

// Generate used to leave plan out for a free service, because free was the
// default. With the default now paid, that export would re-create the service
// on starter, so a free service must export plan: free and round-trip free.
func TestGenerateBlueprintSaysFreeForAFreeService(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(nil)
	if _, err := svc.Create(ctx, CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1", Plan: "free"}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{"web"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Manifest, "plan: free") {
		t.Fatalf("the export of a free service omits its plan:\n%s", out.Manifest)
	}
	stack := parseBlueprintStackForTest(t, out.Manifest)
	spec, err := specFromCreate(stack.services[0].req)
	if err != nil || spec.Tier != "free" {
		t.Fatalf("the export re-creates tier %q (%v), want free", spec.Tier, err)
	}
}

// A cron left on free before w8/048 keeps running, but no valid Blueprint can
// declare it: the export names the service and the remedy rather than failing
// its own validation as a bex bug.
func TestGenerateBlueprintRefusesALegacyFreeCron(t *testing.T) {
	legacy := cronApp("nightly")
	legacy.Spec.Tier = "free"
	svc, _ := newService(nil, legacy)
	_, err := svc.GenerateBlueprint(context.Background(), GenerateBlueprintRequest{ServiceIDs: []string{"nightly"}})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_GENERATE_PAID_PLAN_REQUIRED" || !errors.Is(err, core.ErrBadRequest) ||
		!strings.Contains(err.Error(), `service "nightly": a cron_job requires a paid plan`) {
		t.Fatalf("GenerateBlueprint(legacy free cron) = %v, want the named paid-plan refusal", err)
	}
}

// w9/m798 (w31/518): MCP create_web_service matches pinned render-mcp-server
// (pkg/service/tools.go:206-210,300-310) by defaulting an omitted plan to
// "free" for web_service (omitted or explicit type), without tripping the
// paid-plan payment-method gate. Paid-only bex extensions (private_service,
// background_worker), explicit plan:"starter", MCP create_cron_job, REST
// POST /v1/services, and GraphQL createService keep defaulting to "starter".
func TestMCPCreateWebServiceDefaultsOmittedPlanToFree(t *testing.T) {
	newMCPClient := func(t *testing.T, svc *Service) (*mcp.ClientSession, func()) {
		t.Helper()
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
			t.Fatalf("server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		return cs, func() { _ = cs.Close() }
	}

	callTool := func(t *testing.T, cs *mcp.ClientSession, ctx context.Context, tool string, args map[string]any) (string, bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s(%v): transport err: %v", tool, args, err)
		}
		var text string
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				text = tc.Text
			}
		}
		if res.IsError {
			return "", true, text
		}
		var out struct {
			Service struct {
				ServiceDetails struct {
					Plan string `json:"plan"`
				} `json:"serviceDetails"`
			} `json:"service"`
		}
		raw, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("%s: marshal structured content: %v", tool, err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s: unmarshal structured content: %v", tool, err)
		}
		return out.Service.ServiceDetails.Plan, false, text
	}

	// Free-default cases on create_web_service (both dryRun:true and real create)
	// resolve "free" and do NOT trip the paid-plan payment-method gate.
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{
			name: "omitted type docker",
			args: map[string]any{"name": "w-docker", "repo": "https://github.com/acme/app", "runtime": "docker"},
		},
		{
			name: "omitted type image",
			args: map[string]any{"name": "w-image", "image": "nginx:1", "runtime": "image"},
		},
		{
			name: "explicit web_service",
			args: map[string]any{"name": "w-explicit", "type": "web_service", "image": "nginx:1", "runtime": "image"},
		},
		{
			name: "whitespace padded web_service and blank plan",
			args: map[string]any{"name": "w-pad", "type": "web_service", "plan": "   ", "image": "nginx:1", "runtime": "image"},
		},
	} {
		for _, dryRun := range []bool{true, false} {
			mode := "real"
			if dryRun {
				mode = "dryRun"
			}
			t.Run("free/"+tc.name+"/"+mode, func(t *testing.T) {
				svc, _ := newTenantService(fakeWorkspace{"identity-a": "tea-a"})
				gate := &rejectingPaymentGate{}
				svc.Payment = gate
				cs, cleanup := newMCPClient(t, svc)
				defer cleanup()

				args := maps.Clone(tc.args)
				args["dryRun"] = dryRun

				// Call through the MCP server directly with a tenant identity so
				// the payment-method gate would fire if the plan resolved paid.
				req, err := (createWebServiceArgs{
					Name:    strArg(args["name"]),
					Type:    strArg(args["type"]),
					Repo:    strPtr(strArg(args["repo"])),
					Image:   strArg(args["image"]),
					Runtime: sp(strArg(args["runtime"])),
					Plan:    strArg(args["plan"]),
					DryRun:  dryRun,
				}).createRequest(paidGateContext())
				if err != nil {
					t.Fatalf("createRequest: %v", err)
				}
				v, err := svc.Create(paidGateContext(), req)
				if err != nil {
					t.Fatalf("svc.Create(%s): unexpected err=%v (gate calls=%v)", tc.name, err, gate.calls)
				}
				if v.Plan != "free" {
					t.Fatalf("svc.Create(%s) plan = %q, want free", tc.name, v.Plan)
				}
				if len(gate.calls) != 0 {
					t.Fatalf("svc.Create(%s) tripped payment gate: %v", tc.name, gate.calls)
				}

				// Also exercise the live MCP tool wire path for non-padded args
				// (schema enum rejects whitespace-padded plan).
				if strArg(args["plan"]) == "" {
					if !dryRun {
						args["name"] = strArg(args["name"]) + "-mcp"
					}
					plan, isErr, errText := callTool(t, cs, context.Background(), "create_web_service", args)
					if isErr {
						t.Fatalf("MCP create_web_service failed: %s", errText)
					}
					if plan != "free" {
						t.Fatalf("MCP create_web_service plan = %q, want free", plan)
					}
				}
			})
		}
	}

	// Paid-default / explicit-starter controls across MCP create_web_service
	// extensions, MCP create_cron_job, REST POST /v1/services, and GraphQL
	// createService: all resolve "starter" and trip the payment gate.
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
	}{
		{
			name: "MCP explicit starter",
			tool: "create_web_service",
			args: map[string]any{"name": "p-starter", "image": "nginx:1", "runtime": "image", "plan": "starter", "dryRun": true},
		},
		{
			name: "MCP private_service omitted plan",
			tool: "create_web_service",
			args: map[string]any{"name": "p-pserv", "type": "private_service", "image": "nginx:1", "runtime": "image", "dryRun": true},
		},
		{
			name: "MCP background_worker omitted plan",
			tool: "create_web_service",
			args: map[string]any{"name": "p-worker", "type": "background_worker", "image": "nginx:1", "runtime": "image", "dryRun": true},
		},
		{
			name: "MCP create_cron_job omitted plan",
			tool: "create_cron_job",
			args: map[string]any{"name": "p-cron", "schedule": "0 * * * *", "image": "nginx:1", "runtime": "image", "dryRun": true},
		},
	} {
		t.Run("starter/"+tc.name, func(t *testing.T) {
			svc, _ := newService(nil)
			cs, cleanup := newMCPClient(t, svc)
			defer cleanup()
			plan, isErr, errText := callTool(t, cs, context.Background(), tc.tool, tc.args)
			if isErr {
				t.Fatalf("%s failed: %s", tc.tool, errText)
			}
			if plan != "starter" {
				t.Fatalf("%s plan = %q, want starter", tc.tool, plan)
			}
		})
	}

	t.Run("starter/REST POST /v1/services omitted plan", func(t *testing.T) {
		svc, _ := newService(nil)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodPost, "/v1/services?dryRun=true", strings.NewReader(`{"name":"rest-web","type":"web_service","image":{"imagePath":"nginx:1"}}`))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /v1/services = %d: %s", rec.Code, rec.Body.String())
		}
		var out struct {
			ServiceDetails struct {
				Plan string `json:"plan"`
			} `json:"serviceDetails"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.ServiceDetails.Plan != "starter" {
			t.Fatalf("REST plan = %q, want starter", out.ServiceDetails.Plan)
		}
	})

	t.Run("starter/GraphQL createService omitted plan", func(t *testing.T) {
		svc, _ := newService(nil)
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: graphql.Fields{"ok": &graphql.Field{Type: graphql.Boolean}}}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       context.Background(),
			RequestString: `mutation { createService(name: "gql-web", image: "nginx:1", dryRun: true) { plan } }`,
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL createService errors: %v", res.Errors)
		}
		got := res.Data.(map[string]any)["createService"].(map[string]any)["plan"]
		if got != "starter" {
			t.Fatalf("GraphQL createService plan = %v, want starter", got)
		}
	})
}

func strArg(v any) string {
	s, _ := v.(string)
	return s
}
