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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// predeploy_test.go covers App.spec.preDeployCommand (Render's Pre-Deploy
// Command, w1/m33) threaded + readable identically across bex.yml, REST,
// GraphQL, and MCP, plus the SetPreDeployCommand update verb — the same
// field-threading depth rootdir_test.go applies to spec.rootDir.

func TestRESTCreateThreadsPreDeployCommandAndReadsItBack(t *testing.T) {
	svc, cl := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := `{"type":"web_service","name":"web","repo":"https://github.com/x/mono","preDeployCommand":"npm run migrate","serviceDetails":{"runtime":"docker"}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create => 201, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "npm run migrate" {
		t.Fatalf("spec.preDeployCommand = %q, want npm run migrate", got)
	}

	// Read-back: Render nests it under serviceDetails.preDeployCommand.
	rec = httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web", nil))
	var out struct {
		ServiceDetails struct {
			PreDeployCommand string `json:"preDeployCommand"`
		} `json:"serviceDetails"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ServiceDetails.PreDeployCommand != "npm run migrate" {
		t.Errorf("GET response = %s, want serviceDetails.preDeployCommand npm run migrate", rec.Body)
	}
}

func TestRESTCreateAcceptsPreDeployUnderServiceDetails(t *testing.T) {
	svc, cl := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Render-faithful nesting; top-level absent, so the nested value wins.
	body := `{"type":"web_service","name":"web","repo":"https://github.com/x/mono","serviceDetails":{"runtime":"docker","preDeployCommand":"rails db:migrate"}}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create => 201, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "rails db:migrate" {
		t.Errorf("serviceDetails.preDeployCommand not threaded: spec.preDeployCommand = %q", got)
	}
}

func TestGraphQLCreateAndReadPreDeployCommand(t *testing.T) {
	svc, cl := newService(nil)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { createService(name: "web", repo: "https://github.com/x/mono", preDeployCommand: "npm run migrate") { preDeployCommand } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("createService: %v", res.Errors)
	}
	if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "npm run migrate" {
		t.Errorf("createService did not thread preDeployCommand onto the spec: got %q", got)
	}

	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ server(id: "web") { preDeployCommand } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("server query: %v", res.Errors)
	}
	srv := res.Data.(map[string]any)["server"].(map[string]any)
	if srv["preDeployCommand"] != "npm run migrate" {
		t.Errorf("server.preDeployCommand = %+v, want npm run migrate", srv["preDeployCommand"])
	}
}

func TestMCPCreateWebServiceThreadsPreDeployCommand(t *testing.T) {
	req := createWebServiceArgs{Name: "w", Repo: strPtr("https://github.com/x/mono"), PreDeployCommand: "npm run migrate"}.toCreateRequest()
	if req.PreDeployCommand != "npm run migrate" {
		t.Errorf("create_web_service preDeployCommand not threaded: %+v", req)
	}
}

func TestDeployManifestThreadsPreDeployCommand(t *testing.T) {
	svc, cl := newService(nil)
	manifest := "services:\n  - name: hello\n    type: web\n    runtime: docker\n    repo: https://github.com/x/mono\n    preDeployCommand: npm run migrate\n"
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if got := getApp(t, cl, "hello").Spec.PreDeployCommand; got != "npm run migrate" {
		t.Errorf("bex.yml preDeployCommand not threaded: spec.preDeployCommand = %q", got)
	}
}

// paidRepoApp is a Git-backed web service on a paid plan: a pre-deploy command
// is a paid-plan feature (w8/m131).
func paidRepoApp(name string) *appv1alpha1.App {
	a := repoApp(name, "https://github.com/x/mono", "main")
	a.Spec.Tier = "starter"
	return a
}

// paidPreDeployApp is a one-instance Starter web service "web" running
// command before each deploy: a move to Free fits its instance cap.
func paidPreDeployApp(command string) *appv1alpha1.App {
	a := paidRepoApp("web")
	a.Spec.Replicas = 1
	a.Spec.PreDeployCommand = command
	return a
}

// --- SetPreDeployCommand (update-after-create) ---

func TestSetPreDeployCommandSetsAndClears(t *testing.T) {
	svc, cl := newService(nil, paidRepoApp("web"))

	v, err := svc.SetPreDeployCommand(context.Background(), "web", "  npm run migrate  ")
	if err != nil {
		t.Fatalf("SetPreDeployCommand: %v", err)
	}
	// Nonblank command text is stored verbatim, padding included (w8/m68).
	if v.PreDeployCommand != "  npm run migrate  " {
		t.Errorf("view PreDeployCommand = %q, want the exact command", v.PreDeployCommand)
	}
	if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "  npm run migrate  " {
		t.Errorf("spec.preDeployCommand = %q, want the exact command", got)
	}

	// Empty and whitespace-only clear the step.
	for _, blank := range []string{"", " \t "} {
		if _, err := svc.SetPreDeployCommand(context.Background(), "web", "npm run migrate"); err != nil {
			t.Fatalf("SetPreDeployCommand: %v", err)
		}
		if _, err := svc.SetPreDeployCommand(context.Background(), "web", blank); err != nil {
			t.Fatalf("SetPreDeployCommand(%q): %v", blank, err)
		}
		if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "" {
			t.Errorf("SetPreDeployCommand(%q): spec.preDeployCommand = %q, want empty (cleared)", blank, got)
		}
	}
}

func TestSetPreDeployCommandRejectsCronAndStatic(t *testing.T) {
	svc, cl := newService(nil, cronApp("nightly"))
	if _, err := svc.SetPreDeployCommand(context.Background(), "nightly", "npm run migrate"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("SetPreDeployCommand on a cron_job should be core.ErrBadRequest, got %v", err)
	}
	if got := getApp(t, cl, "nightly").Spec.PreDeployCommand; got != "" {
		t.Errorf("a rejected SetPreDeployCommand must not touch the spec, got %q", got)
	}
}

func TestRESTPatchServicePreDeployCommand(t *testing.T) {
	svc, cl := newService(nil, paidRepoApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{"preDeployCommand":"npm run migrate"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH preDeployCommand => 200, got %d: %s", rec.Code, rec.Body)
	}
	if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "npm run migrate" {
		t.Errorf("PATCH did not set spec.preDeployCommand, got %q", got)
	}
}

// A pre-deploy command is a paid-plan feature, as on Render (w8/m131): every
// writer refuses a command on the free tier with one message, clearing is
// allowed on any plan, a paid service must clear the command before moving to
// free (in the same PATCH too), and a legacy free service that already carries
// a command keeps accepting unrelated writes.
func TestPreDeployCommandIsAPaidPlanFeature(t *testing.T) {
	const refused = "preDeployCommand is available only for paid web services, private services, and background workers"
	ctx := context.Background()
	freeApp := func() *appv1alpha1.App {
		a := repoApp("web", "https://github.com/x/mono", "main")
		a.Spec.Tier, a.Spec.Replicas = "free", 1
		return a
	}

	t.Run("create on free is refused and creates nothing", func(t *testing.T) {
		svc, cl := newService(nil)
		_, err := svc.Create(ctx, CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Repo: "https://github.com/x/mono", Plan: "free", PreDeployCommand: "echo x"})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), refused) {
			t.Fatalf("Create = %v, want a 400 naming the paid-plan rule", err)
		}
		var apps appv1alpha1.AppList
		if err := cl.List(ctx, &apps); err != nil || len(apps.Items) != 0 {
			t.Fatalf("refused create left %d Apps (%v)", len(apps.Items), err)
		}
		if _, err := svc.Create(ctx, CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Repo: "https://github.com/x/mono", Plan: "starter", PreDeployCommand: "echo x"}); err != nil {
			t.Fatalf("Create on starter: %v", err)
		}
	})

	t.Run("update on free is refused, clearing is allowed", func(t *testing.T) {
		svc, cl := newService(nil, freeApp())
		if _, err := svc.SetPreDeployCommand(ctx, "web", "echo x"); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), refused) {
			t.Fatalf("SetPreDeployCommand = %v, want the paid-plan refusal", err)
		}
		if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "" {
			t.Fatalf("refused write stored %q", got)
		}
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{PreDeployCommand: new("echo x")}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("ApplyServicePatch on free = %v, want a 400", err)
		}
	})

	t.Run("legacy free command: unrelated write succeeds, clearing succeeds", func(t *testing.T) {
		a := freeApp()
		a.Spec.PreDeployCommand = "echo legacy"
		svc, cl := newService(nil, a)
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: new("free"), HealthCheckPath: new("/up")}); err != nil {
			t.Fatalf("unrelated write on a legacy free service: %v", err)
		}
		if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "echo legacy" {
			t.Fatalf("command = %q, want the legacy command kept", got)
		}
		if _, err := svc.SetPreDeployCommand(ctx, "web", ""); err != nil {
			t.Fatalf("clearing on free: %v", err)
		}
	})

	// Render's plan change to Free disables the command instead of refusing
	// the move (w4/762); the clear is the command's own recorded change.
	downgradeService := func() (*Service, client.Client, *captureAuditSink) {
		svc, cl := newService(nil, paidPreDeployApp("echo x"))
		sink := &captureAuditSink{}
		svc.Audit = sink
		return svc, cl, sink
	}
	t.Run("a downgrade clears the command and records the clear", func(t *testing.T) {
		svc, cl, sink := downgradeService()
		v, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: new("free")})
		if err != nil {
			t.Fatalf("downgrade with a command: %v", err)
		}
		got := getApp(t, cl, "web").Spec
		if got.Tier != "free" || got.PreDeployCommand != "" || v.PreDeployCommand != "" {
			t.Fatalf("after the downgrade: tier %q command %q (view %q), want free with no command", got.Tier, got.PreDeployCommand, v.PreDeployCommand)
		}
		if n, m := sink.countVerb(core.AuditVerbSetPlan), sink.countVerb(core.AuditVerbSetPreDeployCommand); n != 1 || m != 1 {
			t.Fatalf("recorded %d plan_changed and %d pre_deploy_command_changed rows, want one each", n, m)
		}
	})
	t.Run("clear + downgrade in one PATCH records the clear once", func(t *testing.T) {
		svc, cl, sink := downgradeService()
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: new("free"), PreDeployCommand: new(""), PreDeployBeforeFreeDowngrade: true}); err != nil {
			t.Fatalf("clear + downgrade in one PATCH: %v", err)
		}
		got := getApp(t, cl, "web").Spec
		if got.Tier != "free" || got.PreDeployCommand != "" {
			t.Fatalf("after clear + downgrade: tier %q command %q", got.Tier, got.PreDeployCommand)
		}
		if n := sink.countVerb(core.AuditVerbSetPreDeployCommand); n != 1 {
			t.Fatalf("recorded the clear %d times, want once", n)
		}
	})
	t.Run("set + downgrade in one PATCH is refused and writes nothing", func(t *testing.T) {
		svc, cl, _ := downgradeService()
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: new("free"), PreDeployCommand: new("echo y"), PreDeployBeforeFreeDowngrade: true}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), refused) {
			t.Fatalf("set + downgrade = %v, want the paid-plan refusal", err)
		}
		got := getApp(t, cl, "web").Spec
		if got.Tier != "starter" || got.PreDeployCommand != "echo x" {
			t.Fatalf("refused patch wrote tier %q command %q", got.Tier, got.PreDeployCommand)
		}
	})
	t.Run("a dry-run answers with the command gone and writes nothing", func(t *testing.T) {
		svc, cl, sink := downgradeService()
		v, err := svc.SetPlanDryRun(ctx, "web", "free")
		if err != nil {
			t.Fatalf("dry-run downgrade: %v", err)
		}
		if v.Plan != "free" || v.PreDeployCommand != "" {
			t.Fatalf("dry-run view: plan %q command %q, want free with no command", v.Plan, v.PreDeployCommand)
		}
		if got := getApp(t, cl, "web").Spec; got.Tier != "starter" || got.PreDeployCommand != "echo x" {
			t.Fatalf("dry-run wrote tier %q command %q", got.Tier, got.PreDeployCommand)
		}
		if n := sink.countVerb(core.AuditVerbSetPreDeployCommand); n != 0 {
			t.Fatalf("dry-run recorded %d pre-deploy changes", n)
		}
	})
	t.Run("an upgrade keeps the command", func(t *testing.T) {
		svc, cl, sink := downgradeService()
		if _, err := svc.SetPlan(ctx, "web", "standard"); err != nil {
			t.Fatalf("upgrade: %v", err)
		}
		if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "echo x" {
			t.Fatalf("upgrade left command %q, want it kept", got)
		}
		if n := sink.countVerb(core.AuditVerbSetPreDeployCommand); n != 0 {
			t.Fatalf("upgrade recorded %d pre-deploy changes", n)
		}
	})

	t.Run("set + upgrade in one PATCH validates against the final plan", func(t *testing.T) {
		svc, cl := newService(nil, freeApp())
		if _, err := svc.ApplyServicePatch(ctx, "web", ServicePatch{Plan: new("starter"), PreDeployCommand: new("echo x"), PreDeployBeforeFreeDowngrade: true}); err != nil {
			t.Fatalf("upgrade + set: %v", err)
		}
		if got := getApp(t, cl, "web").Spec.PreDeployCommand; got != "echo x" {
			t.Fatalf("command = %q", got)
		}
	})

	t.Run("blueprint refuses it at the field and accepts it on starter", func(t *testing.T) {
		svc := workspaceValidator(t)
		doc := func(plan string) string {
			return "services:\n  - {type: web, name: a, runtime: image, image: {url: nginx:1.27}, plan: " + plan + ", preDeployCommand: echo migrate}\n"
		}
		v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc("free"), "")
		if err != nil || v.Valid || len(v.Errors) != 1 || v.Errors[0].Path == nil || *v.Errors[0].Path != "services[0].preDeployCommand" || !strings.Contains(v.Errors[0].Error, refused) {
			t.Fatalf("free = %+v (%v), want one refusal at services[0].preDeployCommand", v, err)
		}
		if v, err := svc.ValidateBlueprint(ownershipCtx(), connOwner, doc("starter"), ""); err != nil || !v.Valid {
			t.Fatalf("starter = %+v (%v), want valid", v, err)
		}
	})
}

// A Blueprint sync that moves a paid service to Free clears a stored
// pre-deploy command the manifest omits, as SetPlan does on the same move
// (w4/762): after the sync the service matches its manifest (free, no
// command), the plan names the clear beside the plan change, and a re-sync
// plans nothing. A free service carrying a paid-plan command is an end state
// every other writer refuses, and the operator would keep running the step.
// A legacy free service's own command is untouched: only a paid service
// moving down loses it.
func TestBlueprintDowngradeToFreeClearsPreDeployCommand(t *testing.T) {
	const paid = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: starter\n    preDeployCommand: npm run migrate\n"
	const free = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: free\n"
	svc, cl := newService(&recordingStore{})
	ctx := context.Background()
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: paid}); err != nil {
		t.Fatalf("deploy paid: %v", err)
	}
	if got := getApp(t, cl, "web").Spec; got.Tier != "starter" || got.PreDeployCommand != "npm run migrate" {
		t.Fatalf("paid spec = tier %q command %q, want starter with the command", got.Tier, got.PreDeployCommand)
	}
	svc.Client = fakeClient(serializedBlueprintApp(t, manage(getApp(t, cl, "web"), "srv-1")))

	// The plan names the command clear beside the plan change.
	v, err := svc.ValidateBlueprint(ctx, "", free, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate free = %+v (%v), want a valid plan", v, err)
	}
	if len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanUpdate {
		t.Fatalf("plan = %+v, want one update", v.Plan.Actions)
	}
	var paths []string
	for _, field := range v.Plan.Actions[0].ChangedFields {
		paths = append(paths, field.Path)
	}
	if len(paths) != 2 || paths[0] != "plan" || paths[1] != "preDeployCommand" {
		t.Errorf("planned fields = %v, want [plan preDeployCommand]", paths)
	}

	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: free}); err != nil {
		t.Fatalf("sync to free: %v", err)
	}
	converged := true
	if got := getApp(t, svc.Client, "web").Spec; got.Tier != "free" || got.PreDeployCommand != "" {
		t.Errorf("after the sync: tier %q command %q, want free with no command", got.Tier, got.PreDeployCommand)
		converged = false
	}

	// Converged: a re-sync plans nothing.
	if converged {
		svc.Client = fakeClient(serializedBlueprintApp(t, getApp(t, svc.Client, "web")))
		assertEmptyEnvironmentPlan(t, svc, free, "web", false)
	}
}

// A move to Free succeeds on every surface that changes a plan and reads back
// no command, as Render's plan change disables it (w4/762): GraphQL's
// updateServicePlan (the dashboard's Compute page), REST's PATCH and MCP's
// update_service.
func TestFreeDowngradeClearsPreDeployOnEverySurface(t *testing.T) {
	cleared := func(t *testing.T, cl client.Client) {
		t.Helper()
		if got := getApp(t, cl, "web").Spec; got.Tier != "free" || got.PreDeployCommand != "" {
			t.Fatalf("after the move: tier %q command %q, want free with no command", got.Tier, got.PreDeployCommand)
		}
	}

	t.Run("graphql updateServicePlan", func(t *testing.T) {
		svc, cl := newService(nil, paidPreDeployApp("npm run migrate"))
		data := gqlDo(t, mustSchema(t, svc), `mutation { updateServicePlan(id: "web", plan: "free") { plan preDeployCommand } }`)
		got := data["updateServicePlan"].(map[string]any)
		if got["plan"] != "free" || got["preDeployCommand"] != "" {
			t.Fatalf("updateServicePlan = %+v, want plan free and no command", got)
		}
		cleared(t, cl)
	})

	t.Run("rest PATCH", func(t *testing.T) {
		svc, cl := newService(nil, paidPreDeployApp("npm run migrate"))
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{"serviceDetails":{"plan":"free"}}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH plan free => 200, got %d: %s", rec.Code, rec.Body)
		}
		var out struct {
			ServiceDetails struct {
				PreDeployCommand *string `json:"preDeployCommand"`
			} `json:"serviceDetails"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || (out.ServiceDetails.PreDeployCommand != nil && *out.ServiceDetails.PreDeployCommand != "") {
			t.Fatalf("PATCH response = %s, want no serviceDetails.preDeployCommand", rec.Body)
		}
		cleared(t, cl)
	})

	t.Run("mcp update_service", func(t *testing.T) {
		svc, cl := newService(nil, paidPreDeployApp("npm run migrate"))
		res := callMCPTool(t, svc, "update_service", map[string]any{"serviceId": "web", "plan": "free"})
		if res.IsError {
			t.Fatalf("update_service plan free: %s", mcpResultText(res))
		}
		cleared(t, cl)
	})
}

// A declared initialDeployHook owns the hook field only. Adding a hook to a
// service with a real regular command keeps the command — an omitted
// preDeployCommand is preserved (BlueprintPreserveOnOmission) — and the plan
// names just the hook. A hook declared beside a paid-to-Free move still lets
// the move clear the command, and the plan names the clear beside the hook
// and the plan change. A service created when the hook was injected as its
// pre-deploy command (w8/m63) still migrates: declaring the hook moves the
// injected text out of the slot, and the plan names that move.
func TestBlueprintDeclaringAHookKeepsTheRegularCommand(t *testing.T) {
	const paidWithCommand = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: starter\n    preDeployCommand: npm run migrate\n"
	const hookOnly = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: starter\n    initialDeployHook: echo setup\n"
	const hookDowngrade = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: free\n    initialDeployHook: echo setup\n"

	deployPaid := func(t *testing.T) (*Service, context.Context) {
		t.Helper()
		svc, _ := newService(&recordingStore{})
		ctx := context.Background()
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: paidWithCommand}); err != nil {
			t.Fatalf("deploy paid with command: %v", err)
		}
		svc.Client = fakeClient(serializedBlueprintApp(t, manage(getApp(t, svc.Client, "web"), "srv-1")))
		return svc, ctx
	}
	planPaths := func(t *testing.T, svc *Service, ctx context.Context, manifest string) []string {
		t.Helper()
		v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
		if err != nil || !v.Valid || v.Plan == nil {
			t.Fatalf("validate = %+v (%v), want a valid plan", v, err)
		}
		var paths []string
		for _, field := range v.Plan.Actions[0].ChangedFields {
			paths = append(paths, field.Path)
		}
		return paths
	}

	t.Run("hook only keeps the command and plans only the hook", func(t *testing.T) {
		svc, ctx := deployPaid(t)
		if paths := planPaths(t, svc, ctx, hookOnly); len(paths) != 1 || paths[0] != "initialDeployHook" {
			t.Fatalf("planned fields = %v, want [initialDeployHook]", paths)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: hookOnly}); err != nil {
			t.Fatalf("sync hook only: %v", err)
		}
		if got := getApp(t, svc.Client, "web").Spec; got.Tier != "starter" || got.PreDeployCommand != "npm run migrate" || got.InitialDeployHook != "echo setup" {
			t.Fatalf("after hook-only sync: tier %q command %q hook %q, want starter with the command kept and the hook set",
				got.Tier, got.PreDeployCommand, got.InitialDeployHook)
		}
		svc.Client = fakeClient(serializedBlueprintApp(t, getApp(t, svc.Client, "web")))
		assertEmptyEnvironmentPlan(t, svc, hookOnly, "web", false)
	})

	t.Run("hook plus downgrade clears the command and plans the clear", func(t *testing.T) {
		svc, ctx := deployPaid(t)
		if paths := planPaths(t, svc, ctx, hookDowngrade); len(paths) != 3 || paths[0] != "initialDeployHook" || paths[1] != "plan" || paths[2] != "preDeployCommand" {
			t.Fatalf("planned fields = %v, want [initialDeployHook plan preDeployCommand]", paths)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: hookDowngrade}); err != nil {
			t.Fatalf("sync hook downgrade: %v", err)
		}
		if got := getApp(t, svc.Client, "web").Spec; got.Tier != "free" || got.PreDeployCommand != "" || got.InitialDeployHook != "echo setup" {
			t.Fatalf("after hook downgrade: tier %q command %q hook %q, want free with no command and the hook set",
				got.Tier, got.PreDeployCommand, got.InitialDeployHook)
		}
	})

	t.Run("legacy injected hook moves out and plans the move", func(t *testing.T) {
		svc, _ := newService(&recordingStore{})
		ctx := context.Background()
		const injected = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: starter\n    preDeployCommand: echo setup\n"
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: injected}); err != nil {
			t.Fatalf("deploy injected: %v", err)
		}
		svc.Client = fakeClient(serializedBlueprintApp(t, manage(getApp(t, svc.Client, "web"), "srv-1")))
		const hookTakesOver = "services:\n  - name: web\n    type: web\n    runtime: image\n    image:\n      url: docker.io/library/nginx:1\n    plan: starter\n    initialDeployHook: echo setup\n"
		if paths := planPaths(t, svc, ctx, hookTakesOver); len(paths) != 2 || paths[0] != "initialDeployHook" || paths[1] != "preDeployCommand" {
			t.Fatalf("planned fields = %v, want [initialDeployHook preDeployCommand]", paths)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: hookTakesOver}); err != nil {
			t.Fatalf("sync hook takes over: %v", err)
		}
		if got := getApp(t, svc.Client, "web").Spec; got.PreDeployCommand != "" || got.InitialDeployHook != "echo setup" {
			t.Fatalf("after takeover: command %q hook %q, want the slot freed and the hook set",
				got.PreDeployCommand, got.InitialDeployHook)
		}
	})
}

// Render's protected-environment Admin rule restricts delete, suspend/resume,
// maintenance mode, shell, env vars, credentials and IP rules — not
// preDeployCommand or plan changes (w8/187, render.com/docs/projects,
// TestProtectedMemberSettingsNeedNeitherPhraseNorAdmin). Pin that {plan:"free"}
// and {plan:"free", preDeployCommand:""} agree for a Developer in a protected
// environment across REST, GraphQL and MCP, while toggling maintenance mode
// alongside a Free downgrade still refuses with PROTECTED_ENVIRONMENT_ADMIN_REQUIRED.
func TestFreeDowngradeInProtectedEnvironmentFollowsRenderAdminRule(t *testing.T) {
	protectedPaidApp := func(maint bool) *appv1alpha1.App {
		a := inProtectedEnvironment(managedApp("web", "srv-1"))
		a.Spec.Replicas = 1
		a.Spec.Tier = "starter"
		a.Spec.PreDeployCommand = "npm run migrate"
		if maint {
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
		}
		return a
	}

	for _, tc := range []struct {
		name    string
		surface func(t *testing.T, svc *Service) error
	}{
		{
			name: "rest PATCH plan free",
			surface: func(t *testing.T, svc *Service) error {
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{"serviceDetails":{"plan":"free"}}`)).WithContext(ctxAs("dev-1"))
				validated(t, mux).ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					return errors.New(rec.Body.String())
				}
				return nil
			},
		},
		{
			name: "rest PATCH plan free with explicit preDeployCommand clear",
			surface: func(t *testing.T, svc *Service) error {
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := httptest.NewRecorder()
				req := httptest.NewRequest("PATCH", "/v1/services/web", strings.NewReader(`{"serviceDetails":{"plan":"free","preDeployCommand":""}}`)).WithContext(ctxAs("dev-1"))
				validated(t, mux).ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					return errors.New(rec.Body.String())
				}
				return nil
			},
		},
		{
			name: "graphql updateServicePlan",
			surface: func(t *testing.T, svc *Service) error {
				res := graphql.Do(graphql.Params{
					Schema:        mustSchema(t, svc),
					Context:       ctxAs("dev-1"),
					RequestString: `mutation { updateServicePlan(id: "web", plan: "free") { plan preDeployCommand } }`,
				})
				if len(res.Errors) > 0 {
					return errors.New(res.Errors[0].Message)
				}
				return nil
			},
		},
		{
			name: "mcp update_service plan free",
			surface: func(t *testing.T, svc *Service) error {
				srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
				srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
					return func(c context.Context, method string, req mcp.Request) (mcp.Result, error) {
						return next(ctxAs("dev-1"), method, req)
					}
				})
				svc.RegisterMCP(srv)
				serverT, clientT := mcp.NewInMemoryTransports()
				if _, err := srv.Connect(context.Background(), serverT, nil); err != nil {
					t.Fatalf("server connect: %v", err)
				}
				cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
				if err != nil {
					t.Fatalf("client connect: %v", err)
				}
				defer cs.Close()
				for _, args := range []map[string]any{
					{"serviceId": "web", "plan": "free", "dryRun": true},
					{"serviceId": "web", "plan": "free"},
				} {
					res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_service", Arguments: args})
					if err != nil {
						t.Fatalf("update_service: %v", err)
					}
					if res.IsError {
						return errors.New(mcpResultText(res))
					}
				}
				return nil
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
			svc, cl := newService(rec, protectedPaidApp(false))
			asNonAdmin(svc)
			if err := tc.surface(t, svc); err != nil {
				t.Fatalf("Developer free downgrade in protected environment: %v", err)
			}
			if got := getApp(t, cl, "web").Spec; got.Tier != "free" || got.PreDeployCommand != "" {
				t.Fatalf("spec = tier:%q preDeploy:%q, want free with cleared preDeployCommand", got.Tier, got.PreDeployCommand)
			}
		})
	}

	t.Run("free downgrade cannot bypass Admin-only maintenance mode toggle", func(t *testing.T) {
		rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
		svc, cl := newService(rec, protectedPaidApp(true))
		asNonAdmin(svc)

		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		httpRec := httptest.NewRecorder()
		req := httptest.NewRequest("PATCH", "/v1/services/web",
			strings.NewReader(`{"serviceDetails":{"plan":"free","maintenanceMode":{"enabled":false,"uri":""}}}`)).WithContext(ctxAs("dev-1"))
		validated(t, mux).ServeHTTP(httpRec, req)
		if httpRec.Code != http.StatusForbidden {
			t.Fatalf("Developer turning maintenance mode off with plan free => %d (%s), want 403", httpRec.Code, httpRec.Body)
		}
		if got := getApp(t, cl, "web").Spec; got.Tier != "starter" || got.MaintenanceMode == nil || !got.MaintenanceMode.Enabled {
			t.Fatalf("refused downgrade mutated spec: tier=%q maint=%+v", got.Tier, got.MaintenanceMode)
		}
	})
}
