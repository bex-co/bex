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
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestBlueprintPreviewOptOut(t *testing.T) {
	base := "services:\n  - name: api\n    type: web\n    runtime: image\n    image: {url: nginx}\n"
	for _, tc := range []struct {
		name, root, service string
		accepted            bool
	}{
		{"root off", "previews: {generation: off}\n", "", true},
		// Render's Blueprint spec: omitting generation disables previews.
		{"root no generation", "previews: {}\n", "", true},
		{"root expiry only", "previews: {expireAfterDays: 3}\n", "", true},
		{"root off with expiry", "previews: {generation: off, expireAfterDays: 3}\n", "", true},
		{"root false", "previewsEnabled: false\n", "", true},
		{"service off", "", "previews: {generation: off}", true},
		{"service no generation", "", "previews: {}", true},
		{"service false", "", "pullRequestPreviewsEnabled: false", true},
		{"root automatic", "previews: {generation: automatic}\n", "", false},
		{"root manual", "previews: {generation: manual}\n", "", false},
		{"root enabled", "previewsEnabled: true\n", "", false},
		{"service enabled", "", "pullRequestPreviewsEnabled: true", false},
		{"service automatic", "", "previews: {generation: automatic}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := tc.root + base
			if tc.service != "" {
				manifest += "    " + tc.service + "\n"
			}
			_, problems := CompileBlueprintSource(manifest)
			if tc.accepted {
				if len(problems) != 0 {
					t.Fatalf("opt-out refused: %+v", problems)
				}
				return
			}
			problem := findBlueprintProblem(problems, "BLUEPRINT_CAPABILITY_UNSUPPORTED")
			if problem == nil || problem.Line == 0 || problem.Column == 0 || !strings.Contains(problem.Message, "preview") {
				t.Fatalf("missing located refusal: %+v", problems)
			}
		})
	}
}

func TestRESTPreviewOptOut(t *testing.T) {
	for _, tc := range []struct {
		details  string
		accepted bool
	}{
		{`"previews":{"generation":"off"}`, true},
		{`"previews":{"generation":"off","expireAfterDays":3}`, true},
		// Render's schema defaults generation to "off"; Render's Terraform
		// provider sends {} for every service with no previews block
		// (w9/m472 t001).
		{`"previews":{}`, true},
		{`"pullRequestPreviewsEnabled":"no"`, true},
		{`"previews":{"generation":"automatic"}`, false},
		{`"previews":{"generation":"manual"}`, false},
		{`"pullRequestPreviewsEnabled":"yes"`, false},
		{`"previews":false`, false},
		{`"previews":"no"`, false},
		{`"previews":{"generation":"off","numInstances":2}`, false},
		{`"previews":{"generation":"off","expireAfterDays":0}`, false},
		{`"previews":{"numInstances":2}`, false},
		{`"previews":{"generation":null}`, false},
	} {
		for _, method := range []string{http.MethodPost, http.MethodPatch} {
			t.Run(method+tc.details, func(t *testing.T) {
				original := sampleApp("web")
				svc, cl := newService(nil, original)
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				path := "/v1/services/web"
				body := fmt.Sprintf(`{"serviceDetails":{%s}}`, tc.details)
				if method == http.MethodPost {
					path = "/v1/services"
					body = fmt.Sprintf(`{"name":"new","type":"web_service","image":{"imagePath":"nginx"},"serviceDetails":{%s}}`, tc.details)
				}
				rec := httptest.NewRecorder()
				validated(t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
				if tc.accepted {
					if rec.Code < 200 || rec.Code >= 300 {
						t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
					}
					if method == http.MethodPatch && !reflect.DeepEqual(original.Spec, getApp(t, cl, "web").Spec) {
						t.Fatal("opt-out changed service spec")
					}
				} else if rec.Code != http.StatusBadRequest {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
				}
			})
		}
	}
}

// previewValueManifest declares a previewValue on an env group entry and on a
// service entry; {{root}} and {{service}} take the preview settings under test.
const previewValueManifest = `{{root}}envVarGroups:
  - name: shared
    envVars:
      - key: MODE
        value: prod
        previewValue: preview
services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx}
{{service}}    envVars:
      - fromGroup: shared
      - key: API_URL
        value: https://api.example.com
        previewValue: https://preview-api.example.com
`

func previewValueBlueprint(root, service string) string {
	if service != "" {
		service = "    " + service + "\n"
	}
	return strings.NewReplacer("{{root}}", root, "{{service}}", service).Replace(previewValueManifest)
}

// Render applies previewValue only in preview environments, so a Blueprint
// that enables none accepts it with no effect, recorded for a warning notice;
// one that enables previews refuses it beside the toggle, so preview intent
// is never silently dropped (w32/032).
func TestBlueprintPreviewValueWithoutPreviews(t *testing.T) {
	inert := []string{"#/envVarGroups/0/envVars/0/previewValue", "#/services/0/envVars/1/previewValue"}
	for _, tc := range []struct {
		name, root, service string
		enabled             bool
	}{
		{"no preview settings", "", "", false},
		{"root off", "previews: {generation: off}\n", "", false},
		{"root off with expiry", "previews: {generation: off, expireAfterDays: 3}\n", "", false},
		{"root false", "previewsEnabled: false\n", "", false},
		{"service off", "", "previews: {generation: off}", false},
		{"service false", "", "pullRequestPreviewsEnabled: false", false},
		{"root automatic", "previews: {generation: automatic}\n", "", true},
		{"root manual", "previews: {generation: manual}\n", "", true},
		{"root enabled", "previewsEnabled: true\n", "", true},
		{"service enabled", "", "pullRequestPreviewsEnabled: true", true},
		{"service automatic", "", "previews: {generation: automatic}", true},
		{"root off but service enabled", "previews: {generation: off}\n", "pullRequestPreviewsEnabled: true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, problems := CompileBlueprintSource(previewValueBlueprint(tc.root, tc.service))
			if !tc.enabled {
				if len(problems) != 0 {
					t.Fatalf("previewValue refused without previews: %+v", problems)
				}
				if !reflect.DeepEqual(source.inertPreviewFields, inert) {
					t.Fatalf("inert preview fields = %v, want %v", source.inertPreviewFields, inert)
				}
				return
			}
			for _, path := range inert {
				problem := findBlueprintProblemAtPath(problems, path)
				if problem == nil || problem.Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" || problem.Line == 0 || problem.Column == 0 ||
					!strings.Contains(problem.Message, "previewValue is not available on bex") {
					t.Errorf("previewValue at %s = %+v, want a located refusal; all = %+v", path, problem, problems)
				}
			}
			if len(source.inertPreviewFields) != 0 {
				t.Errorf("inert preview fields = %v, want none in a file that enables previews", source.inertPreviewFields)
			}
		})
	}
}

// An accepted previewValue changes nothing the apply writes: each entry keeps
// its own value. Validate stays valid and holds one warning per previewValue,
// in source order, which a plan reports as Render's warning notices (w32/032).
func TestBlueprintPreviewValueAppliesTheEntryValue(t *testing.T) {
	manifest := previewValueBlueprint("", "")
	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) != 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(st.envGroups) != 1 || !reflect.DeepEqual(st.envGroups[0].literals, map[string]string{"MODE": "prod"}) {
		t.Errorf("env groups = %+v, want MODE=prod", st.envGroups)
	}
	if len(st.services) != 1 || len(st.services[0].req.Env) != 1 || st.services[0].req.Env[0].Name != "API_URL" ||
		st.services[0].req.Env[0].Value != "https://api.example.com" {
		t.Errorf("service env = %+v, want API_URL=https://api.example.com", st.services)
	}

	want := []struct {
		path string
		line int
	}{{"envVarGroups[0].envVars[0].previewValue", 6}, {"services[0].envVars[1].previewValue", 16}}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	svc.EnvGroups = newFakeEnvGroups()
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || len(validation.warnings) != len(want) {
		t.Fatalf("validation = %+v, %v; want valid with %d warnings", validation, err, len(want))
	}
	for i, w := range want {
		got := validation.warnings[i]
		if got.Path == nil || *got.Path != w.path || got.Line == nil || *got.Line != w.line ||
			got.Error != "previewValue has no effect: this Blueprint creates no preview environments" {
			t.Errorf("warning %d = %+v, want %s at line %d", i, got, w.path, w.line)
		}
	}

	planner, _, ctx := newOnboardingService(t, manifest)
	planner.EnvGroups = newFakeEnvGroups()
	res, err := planner.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.PlanningOutcome != PlanningPlanned || len(res.Notices) != len(want) {
		t.Fatalf("plan = %+v, want planned with %d notices", res, len(want))
	}
	for i, w := range want {
		n := res.Notices[i]
		if n.Severity != "warning" || n.Path == nil || !strings.HasSuffix(*n.Path, w.path) || n.Line == nil || *n.Line != w.line {
			t.Errorf("notice %d = %+v, want a warning at %s, line %d", i, n, w.path, w.line)
		}
	}
}

// previewSizingManifest sizes previews on a Postgres database
// (previewPlan, previewDiskSizeGB), a web service (the deprecated
// previewPlan), a worker (previews.plan, previews.numInstances) and a Key
// Value instance (previewPlan). {{root}} and {{service}} take the preview
// settings under test, and {{jobs}} the worker's previews object.
const previewSizingManifest = `{{root}}databases:
  - name: data
    previewPlan: basic-1gb
    previewDiskSizeGB: 20
services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx}
{{service}}    previewPlan: starter
  - name: jobs
    type: worker
    runtime: image
    image: {url: nginx}
    plan: starter
    previews: {{jobs}}
  - name: cache
    type: keyvalue
    ipAllowList: []
    previewPlan: standard
`

func previewSizingBlueprint(root, service, jobs string) string {
	if service != "" {
		service = "    " + service + "\n"
	}
	if jobs == "" {
		jobs = "{plan: standard, numInstances: 2}"
	}
	return strings.NewReplacer("{{root}}", root, "{{service}}", service, "{{jobs}}", jobs).Replace(previewSizingManifest)
}

// previewSizingFields are the preview sizes previewSizingManifest declares,
// in source order, and previewSizingNames the names their messages use.
var (
	previewSizingFields = []string{
		"#/databases/0/previewPlan", "#/databases/0/previewDiskSizeGB", "#/services/0/previewPlan",
		"#/services/1/previews/plan", "#/services/1/previews/numInstances", "#/services/2/previewPlan",
	}
	previewSizingNames = []string{"previewPlan", "previewDiskSizeGB", "previewPlan", "previews.plan", "previews.numInstances", "previewPlan"}
)

// Render applies previewPlan, previewDiskSizeGB and a service's previews.plan
// and previews.numInstances only in preview environments, so a Blueprint that
// enables none accepts them with no effect, each recorded for a warning
// notice; one that enables previews refuses each beside the toggle (w4/810).
func TestBlueprintPreviewSizingWithoutPreviews(t *testing.T) {
	for _, tc := range []struct {
		name, root, service, jobs string
		enabled                   bool
	}{
		{"no preview settings", "", "", "", false},
		{"root off", "previews: {generation: off}\n", "", "", false},
		{"root off with expiry", "previews: {generation: off, expireAfterDays: 3}\n", "", "", false},
		{"root false", "previewsEnabled: false\n", "", "", false},
		{"service off", "", "previews: {generation: off}", "", false},
		{"service false", "", "pullRequestPreviewsEnabled: false", "", false},
		{"sizes beside generation off", "", "", "{generation: off, plan: standard, numInstances: 2}", false},
		{"root automatic", "previews: {generation: automatic}\n", "", "", true},
		{"root manual", "previews: {generation: manual}\n", "", "", true},
		{"root enabled", "previewsEnabled: true\n", "", "", true},
		{"service enabled", "", "pullRequestPreviewsEnabled: true", "", true},
		{"service automatic", "", "previews: {generation: automatic}", "", true},
		{"root off but service enabled", "previews: {generation: off}\n", "pullRequestPreviewsEnabled: true", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, problems := CompileBlueprintSource(previewSizingBlueprint(tc.root, tc.service, tc.jobs))
			if !tc.enabled {
				if len(problems) != 0 {
					t.Fatalf("preview sizes refused without previews: %+v", problems)
				}
				if !reflect.DeepEqual(source.inertPreviewFields, previewSizingFields) {
					t.Fatalf("inert preview fields = %v, want %v", source.inertPreviewFields, previewSizingFields)
				}
				return
			}
			for i, path := range previewSizingFields {
				problem := findBlueprintProblemAtPath(problems, path)
				if problem == nil || problem.Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" || problem.Line == 0 || problem.Column == 0 ||
					!strings.HasPrefix(problem.Message, previewSizingNames[i]+" is not available on bex because preview environments are not available") {
					t.Errorf("%s = %+v, want a located refusal; all = %+v", path, problem, problems)
				}
			}
			if len(source.inertPreviewFields) != 0 {
				t.Errorf("inert preview fields = %v, want none in a file that enables previews", source.inertPreviewFields)
			}
		})
	}

	// A service's previews that turns previews on is refused as the toggle,
	// and every other size in the file beside it.
	for _, jobs := range []string{"{generation: automatic, plan: standard, numInstances: 2}", "{generation: manual, numInstances: 2}"} {
		t.Run("worker previews "+jobs, func(t *testing.T) {
			_, problems := CompileBlueprintSource(previewSizingBlueprint("", "", jobs))
			if problem := findBlueprintProblemAtPath(problems, "#/services/1/previews"); problem == nil || problem.Message != "preview environments are not available on bex" {
				t.Errorf("worker previews = %+v, want the toggle refused; all = %+v", problem, problems)
			}
			for _, path := range []string{"#/databases/0/previewPlan", "#/services/2/previewPlan"} {
				if findBlueprintProblemAtPath(problems, path) == nil {
					t.Errorf("%s accepted beside previews that are on; all = %+v", path, problems)
				}
			}
		})
	}
}

// Accepted preview sizes change nothing the apply writes: the database keeps
// its own plan and disk, the worker its plan and one instance. Validate stays
// valid with one warning per size, in source order, which a plan on REST,
// GraphQL and MCP reports as Render's warning notices; approving creates the
// resources and a re-plan finds no changes (w4/810).
func TestBlueprintPreviewSizingChangesNothing(t *testing.T) {
	manifest := previewSizingBlueprint("", "", "")
	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) != 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(st.databases) != 1 || st.databases[0].spec.Plan != blueprintDatabaseDefaultPlan || st.databases[0].spec.StorageGB == 20 {
		t.Errorf("database = %+v, want its own default plan and disk", st.databases)
	}
	for _, s := range st.services {
		if s.req.Name == "jobs" && (s.req.Plan != "starter" || s.req.Replicas > 1) {
			t.Errorf("worker = plan %q, %d replicas; want starter and one", s.req.Plan, s.req.Replicas)
		}
	}

	want := []struct {
		path, message string
		line          int
	}{
		{"databases[0].previewPlan", "previewPlan", 3},
		{"databases[0].previewDiskSizeGB", "previewDiskSizeGB", 4},
		{"services[0].previewPlan", "previewPlan", 10},
		{"services[1].previews.plan", "previews.plan", 16},
		{"services[1].previews.numInstances", "previews.numInstances", 16},
		{"services[2].previewPlan", "previewPlan", 20},
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || len(validation.warnings) != len(want) {
		t.Fatalf("validation = %+v, %v; want valid with %d warnings", validation, err, len(want))
	}
	for i, w := range want {
		got := validation.warnings[i]
		if got.Path == nil || *got.Path != w.path || got.Line == nil || *got.Line != w.line ||
			got.Error != w.message+" has no effect: this Blueprint creates no preview environments" {
			t.Errorf("warning %d = %+v, want %q at %s, line %d", i, got, w.message, w.path, w.line)
		}
	}
	assertNotices := func(t *testing.T, notices []BlueprintNotice) {
		t.Helper()
		if len(notices) != len(want) {
			t.Fatalf("notices = %+v, want %d warnings", notices, len(want))
		}
		for i, w := range want {
			n := notices[i]
			if n.Severity != "warning" || n.Path == nil || *n.Path != w.path || n.Line == nil || *n.Line != w.line ||
				n.Message != w.message+" has no effect: this Blueprint creates no preview environments" {
				t.Errorf("notice %d = %+v, want a warning at %s, line %d", i, n, w.path, w.line)
			}
		}
	}

	t.Run("REST", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		req := httptest.NewRequest(http.MethodPost, "/v1/blueprints",
			strings.NewReader(`{"name":"stack","ownerId":"tea-a","source":{"repo":"https://github.com/a/app"}}`)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var res BlueprintPlanResult
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.PlanningOutcome != PlanningPlanned {
			t.Fatalf("POST /v1/blueprints = %d %s", rec.Code, rec.Body)
		}
		assertNotices(t, res.Notices)
		previewSizingApplies(t, ctx, svc, res.Blueprint.ID)
	})
	t.Run("GraphQL", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, RequestString: `mutation {
			createPlannedBlueprint(name:"stack", repo:"https://github.com/a/app", ownerId:"tea-a") {
				blueprint { id } planningOutcome notices { severity message path line column }
			} }`})
		if len(out.Errors) > 0 {
			t.Fatal(out.Errors)
		}
		var res struct {
			CreatePlannedBlueprint BlueprintPlanResult `json:"createPlannedBlueprint"`
		}
		raw, _ := json.Marshal(out.Data)
		if err := json.Unmarshal(raw, &res); err != nil || res.CreatePlannedBlueprint.PlanningOutcome != PlanningPlanned {
			t.Fatalf("createPlannedBlueprint = %s err=%v", raw, err)
		}
		assertNotices(t, res.CreatePlannedBlueprint.Notices)
		previewSizingApplies(t, ctx, svc, res.CreatePlannedBlueprint.Blueprint.ID)
	})
	t.Run("MCP", func(t *testing.T) {
		svc, _, ctx := newOnboardingService(t, manifest)
		server := mcp.NewServer(&mcp.Implementation{Name: "w4-810", Version: "0"}, nil)
		svc.RegisterMCP(server)
		a, b := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, a, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "w4-810", Version: "0"}, nil).Connect(ctx, b, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		created, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "create_blueprint",
			Arguments: map[string]any{"repoUrl": "https://github.com/a/app", "name": "stack", "existingResources": "adopt"}})
		if err != nil || created.IsError {
			t.Fatalf("create_blueprint = %+v err=%v", created, err)
		}
		var res BlueprintPlanResult
		raw, _ := json.Marshal(created.StructuredContent)
		if err := json.Unmarshal(raw, &res); err != nil || res.PlanningOutcome != PlanningPlanned {
			t.Fatalf("create_blueprint = %s err=%v", raw, err)
		}
		assertNotices(t, res.Notices)
		previewSizingApplies(t, ctx, svc, res.Blueprint.ID)
	})
}

// previewSizingApplies approves a planned previewSizingManifest, checks the
// apply wrote what the file sizes for the resources themselves, and re-plans
// it to no changes.
func previewSizingApplies(t *testing.T, ctx context.Context, svc *Service, blueprintID string) {
	t.Helper()
	if _, err := svc.ApproveBlueprint(ctx, blueprintID, "tea-a", "", nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	var databases appv1alpha1.DatabaseList
	if err := svc.Client.List(ctx, &databases); err != nil || len(databases.Items) != 1 || databases.Items[0].Spec.Plan != blueprintDatabaseDefaultPlan {
		t.Fatalf("databases = %+v err=%v, want one on %s", databases.Items, err, blueprintDatabaseDefaultPlan)
	}
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil {
		t.Fatal(err)
	}
	for _, app := range apps.Items {
		if core.AppPublicName(&app) == "jobs" && (app.Spec.Tier != "starter" || app.Spec.Replicas > 1) {
			t.Errorf("worker = tier %q, %d replicas; want starter and one", app.Spec.Tier, app.Spec.Replicas)
		}
	}
	again, err := svc.PlanBlueprint(ctx, blueprintID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}

// Validate answers valid on REST (the multipart request the pinned CLI's
// blueprints validate sends), GraphQL and MCP for a file that sizes previews
// it does not enable, and invalid on all three for the same file with
// previews turned on (w4/810).
func TestBlueprintPreviewSizingValidatesOnEverySurface(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, previewSizingBlueprint("", "", "")); out["valid"] != true {
				t.Errorf("sizes without previews = %+v, want valid", out)
			}
			out := surface.validate(t, previewSizingBlueprint("previews: {generation: automatic}\n", "", ""))
			if out["valid"] != false {
				t.Errorf("sizes beside previews that are on = %+v, want invalid", out)
			}
			if surface.name != "GraphQL" && !strings.Contains(fmt.Sprint(out["errors"]), "path:databases[0].previewPlan") {
				t.Errorf("errors = %v, want one at databases[0].previewPlan", out["errors"])
			}
		})
	}
}

// previewsExpiryBlueprint declares Render's deprecated root
// previewsExpireAfterDays on its first line; root and service take the
// preview settings under test.
func previewsExpiryBlueprint(root, service string) string {
	manifest := "previewsExpireAfterDays: 3\n" + root + "services:\n  - name: api\n    type: web\n    runtime: image\n    image: {url: nginx}\n"
	if service != "" {
		manifest += "    " + service + "\n"
	}
	return manifest
}

// Render's pinned schema keeps the root previewsExpireAfterDays as the
// deprecated spelling of previews.expireAfterDays, which only retains preview
// environments, so a Blueprint that enables none accepts it with no effect,
// recorded for a warning notice; one that enables previews refuses it beside
// the toggle (w4/816).
func TestBlueprintPreviewsExpireAfterDaysWithoutPreviews(t *testing.T) {
	for _, tc := range []struct {
		name, root, service string
		enabled             bool
	}{
		{"no preview settings", "", "", false},
		{"root off", "previews: {generation: off}\n", "", false},
		{"root off with expiry", "previews: {generation: off, expireAfterDays: 3}\n", "", false},
		{"root false", "previewsEnabled: false\n", "", false},
		{"service off", "", "previews: {generation: off}", false},
		{"service false", "", "pullRequestPreviewsEnabled: false", false},
		{"root automatic", "previews: {generation: automatic}\n", "", true},
		{"root manual", "previews: {generation: manual}\n", "", true},
		{"root enabled", "previewsEnabled: true\n", "", true},
		{"service enabled", "", "pullRequestPreviewsEnabled: true", true},
		{"service automatic", "", "previews: {generation: automatic}", true},
		{"root off but service enabled", "previews: {generation: off}\n", "pullRequestPreviewsEnabled: true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, problems := CompileBlueprintSource(previewsExpiryBlueprint(tc.root, tc.service))
			if !tc.enabled {
				if len(problems) != 0 {
					t.Fatalf("previewsExpireAfterDays refused without previews: %+v", problems)
				}
				if want := []string{"#/previewsExpireAfterDays"}; !reflect.DeepEqual(source.inertPreviewFields, want) {
					t.Fatalf("inert preview fields = %v, want %v", source.inertPreviewFields, want)
				}
				return
			}
			problem := findBlueprintProblemAtPath(problems, "#/previewsExpireAfterDays")
			if problem == nil || problem.Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" || problem.Line != 1 || problem.Column == 0 ||
				!strings.HasPrefix(problem.Message, "previewsExpireAfterDays is not available on bex because preview environments are not available") {
				t.Errorf("previewsExpireAfterDays = %+v, want a located refusal; all = %+v", problem, problems)
			}
			if len(source.inertPreviewFields) != 0 {
				t.Errorf("inert preview fields = %v, want none in a file that enables previews", source.inertPreviewFields)
			}
		})
	}
}

// An accepted previewsExpireAfterDays changes nothing: validate answers valid
// on REST (the pinned CLI's multipart), GraphQL and MCP, invalid on all three
// beside previews that are on; a plan carries one located warning, approving
// it creates the service, and a re-plan finds no changes (w4/816).
func TestBlueprintPreviewsExpireAfterDaysChangesNothing(t *testing.T) {
	manifest := previewsExpiryBlueprint("", "")
	const warning = "previewsExpireAfterDays has no effect: this Blueprint creates no preview environments"
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || len(validation.warnings) != 1 {
		t.Fatalf("validation = %+v, %v; want valid with one warning", validation, err)
	}
	if got := validation.warnings[0]; got.Path == nil || *got.Path != "previewsExpireAfterDays" || got.Line == nil || *got.Line != 1 || got.Error != warning {
		t.Errorf("warning = %+v, want %q at previewsExpireAfterDays, line 1", got, warning)
	}

	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			if out := surface.validate(t, manifest); out["valid"] != true {
				t.Errorf("previewsExpireAfterDays without previews = %+v, want valid", out)
			}
			out := surface.validate(t, previewsExpiryBlueprint("previews: {generation: automatic}\n", ""))
			if out["valid"] != false {
				t.Errorf("previewsExpireAfterDays beside previews that are on = %+v, want invalid", out)
			}
			if surface.name != "GraphQL" && !strings.Contains(fmt.Sprint(out["errors"]), "path:previewsExpireAfterDays") {
				t.Errorf("errors = %v, want one at previewsExpireAfterDays", out["errors"])
			}
		})
	}

	planner, _, ctx := newOnboardingService(t, manifest)
	res, err := planner.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || res.PlanningOutcome != PlanningPlanned || len(res.Notices) != 1 {
		t.Fatalf("plan = %+v err=%v, want planned with one notice", res, err)
	}
	if n := res.Notices[0]; n.Severity != "warning" || n.Path == nil || *n.Path != "previewsExpireAfterDays" || n.Line == nil || *n.Line != 1 || n.Message != warning {
		t.Errorf("notice = %+v, want a warning at previewsExpireAfterDays, line 1", n)
	}
	if _, err := planner.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", "", nil); err != nil {
		t.Fatalf("approve: %v", err)
	}
	var apps appv1alpha1.AppList
	if err := planner.Client.List(ctx, &apps); err != nil || len(apps.Items) != 1 || core.AppPublicName(&apps.Items[0]) != "api" {
		t.Fatalf("apps = %+v err=%v, want api", apps.Items, err)
	}
	again, err := planner.PlanBlueprint(ctx, res.Blueprint.ID, "tea-a")
	if err != nil || again.PlanningOutcome != PlanningNoChanges {
		t.Fatalf("re-plan = %+v err=%v, want no_changes", again, err)
	}
}
