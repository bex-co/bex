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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildSourceBlueprint is Render's Build Sources Blueprint shape: one git
// source feeding two web services (w3/m270).
const buildSourceBlueprint = `
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: node
      buildCommand: npm ci && npm run build
      envVars:
        - key: NODE_ENV
          value: production
services:
  - type: web
    name: api
    buildSource: mono
    startCommand: node api.js
  - type: web
    name: site
    buildSource: mono
    startCommand: node site.js
`

// TestBlueprintBuildSourcesCompile: every place Render's schema admits a build
// source compiles into a build_source declaration, scoped to its project, and
// a linked service compiles with no source of its own (ADR097 § Blueprints).
func TestBlueprintBuildSourcesCompile(t *testing.T) {
	const entry = "  - name: shared\n    git:\n      repo: https://github.com/bex-co/bex\n      runtime: docker\n"
	for _, tc := range []struct{ name, manifest, project string }{
		{"root", "buildSources:\n" + entry, ""},
		{"ungrouped", "ungrouped:\n  buildSources:\n  " + strings.ReplaceAll(entry, "\n  ", "\n    "), ""},
		{"project", "projects:\n  - name: p\n    buildSources:\n    " + strings.ReplaceAll(entry, "\n  ", "\n      ") + "    environments:\n      - name: prod\n", "p"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := parseBlueprintStackForTest(t, tc.manifest)
			if len(st.buildSources) != 1 {
				t.Fatalf("build sources = %+v, want one", st.buildSources)
			}
			b := st.buildSources[0]
			if b.name != "shared" || b.project != tc.project || b.native || b.svc.req.Repo != "https://github.com/bex-co/bex" ||
				b.svc.req.Type != appv1alpha1.TypeBackgroundWorker || b.svc.req.buildSource == nil {
				t.Fatalf("build source = %+v (req %+v)", b, b.svc.req)
			}
			if _, ok := b.svc.fields["repo"]; !ok {
				t.Fatalf("fields = %v, want git.repo lifted to repo", b.svc.fields)
			}
		})
	}

	st := parseBlueprintStackForTest(t, buildSourceBlueprint)
	if len(st.services) != 2 || len(st.buildSources) != 1 || !st.buildSources[0].native {
		t.Fatalf("stack = %+v", st)
	}
	for _, svc := range st.services {
		if svc.req.blueprintBuildSource != "mono" || svc.req.Repo != "" || svc.req.Runtime != "" {
			t.Fatalf("linked service req = %+v, want buildSource mono and no source of its own", svc.req)
		}
		if _, err := specFromCreate(svc.req); err != nil {
			t.Fatalf("linked service spec: %v", err)
		}
	}
	if env := st.buildSources[0].svc.req.Env; len(env) != 1 || env[0].Name != "NODE_ENV" || env[0].Value != "production" {
		t.Fatalf("build-time env = %+v", env)
	}
}

// The pinned schema refuses a source field beside buildSource, as Render's
// does, and Render's start-command rule holds against a declared source.
func TestBlueprintBuildSourceRefusals(t *testing.T) {
	_, problems := CompileBlueprintSource("services:\n  - type: web\n    name: web\n    buildSource: mono\n    repo: https://github.com/acme/web\n")
	if len(problems) == 0 {
		t.Fatal("repo beside buildSource compiled")
	}
	for name, manifest := range map[string]string{
		"native without start": strings.Replace(buildSourceBlueprint, "    startCommand: node api.js\n", "", 1),
		"docker with start":    strings.Replace(buildSourceBlueprint, "runtime: node", "runtime: docker", 1),
	} {
		t.Run(name, func(t *testing.T) {
			source, ir, problems := CompileBlueprintIR(manifest)
			if len(problems) > 0 {
				t.Fatalf("compile: %+v", problems)
			}
			if _, err := parseCompiledStack(blueprintParseOverrides{}, source, ir); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("parse = %v, want a bad request", err)
			}
		})
	}
}

// One build source feeds two services: the apply creates one carrier and
// links both services to it, and an unchanged re-apply writes nothing.
func TestBlueprintBuildSourceApply(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceBlueprint})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if len(res.BuildSources) != 1 || res.BuildSources[0].Name != "mono" || !strings.HasPrefix(res.BuildSources[0].ID, "bds-") {
		t.Fatalf("applied build sources = %+v", res.BuildSources)
	}
	id := res.BuildSources[0].ID
	carrier := getTenantApp(t, svc.Client, "tea-a", id)
	if !core.IsBuildSource(carrier) || carrier.Spec.DisplayName != "mono" || carrier.Spec.Repo != "https://github.com/acme/mono" ||
		carrier.Spec.Runtime != "node" || len(carrier.Spec.Env) != 1 {
		t.Fatalf("carrier spec = %+v", carrier.Spec)
	}
	for _, name := range []string{"api", "site"} {
		app := getTenantApp(t, svc.Client, "tea-a", name)
		if app.Spec.BuildSource == nil || app.Spec.BuildSource.Name != carrier.Name || app.Spec.Repo != "" || app.Spec.Image != "" {
			t.Fatalf("%s spec = %+v, want linked to %s with no source of its own", name, app.Spec, carrier.Name)
		}
	}
	deploys := len(st.deployCalls)
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceBlueprint}); err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	if len(st.deployCalls) != deploys {
		t.Fatalf("an unchanged re-apply opened %d deploys", len(st.deployCalls)-deploys)
	}
	var list appv1alpha1.AppList
	if err := svc.Client.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	carriers := 0
	for i := range list.Items {
		if core.IsBuildSource(&list.Items[i]) {
			carriers++
		}
	}
	if carriers != 1 {
		t.Fatalf("carriers = %d after a re-apply, want 1", carriers)
	}

	// A changed source rebuilds the carrier; the services keep their link.
	changed := strings.Replace(buildSourceBlueprint, "branch: main", "branch: release", 1)
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: changed}); err != nil {
		t.Fatalf("changed apply: %v", err)
	}
	if got := getTenantApp(t, svc.Client, "tea-a", id); got.Spec.Branch != "release" {
		t.Fatalf("carrier branch = %q, want release", got.Spec.Branch)
	}
	if len(st.deployCalls) != deploys+1 || st.deployCalls[len(st.deployCalls)-1].AppID != id {
		t.Fatalf("deploys after a source change = %+v, want one build of %s", st.deployCalls[deploys:], id)
	}
}

// A service may link a build source the workspace already has, by name; a
// name that is neither declared nor existing is refused before any write.
func TestBlueprintBuildSourceLinksAnExistingSource(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	source, err := svc.CreateBuildSource(ctx, monorepoSource) // named "Mono"
	if err != nil {
		t.Fatal(err)
	}
	manifest := "services:\n  - type: web\n    name: api\n    buildSource: Mono\n    startCommand: node api.js\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if app := getTenantApp(t, svc.Client, "tea-a", "api"); app.Spec.BuildSource == nil || app.Spec.BuildSource.Name != core.CRName("tea-a", source.ID) {
		t.Fatalf("api spec = %+v, want linked to %s", app.Spec, source.ID)
	}

	missing := "services:\n  - type: web\n    name: web\n    buildSource: nope\n    startCommand: node web.js\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: missing}); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "names no build source") {
		t.Fatalf("unknown build source = %v, want a bad request naming it", err)
	}
	var list appv1alpha1.AppList
	if err := svc.Client.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	for i := range list.Items {
		if core.AppPublicName(&list.Items[i]) == "web" {
			t.Fatal("the refused apply created the service")
		}
	}
}

// An existing service a Blueprint now declares with buildSource is linked by
// the sync and rolls out; giving it its own source again unlinks it.
func TestBlueprintBuildSourceLinksAndUnlinksAnExistingService(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	own := "services:\n  - type: web\n    name: api\n    runtime: image\n    image: {url: nginx:1}\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: own}); err != nil {
		t.Fatalf("own source: %v", err)
	}
	// A Docker build source runs no build command (w33/m972).
	linked := strings.Replace(strings.Replace(buildSourceBlueprint, "runtime: node", "runtime: docker", 1), "    startCommand: node api.js\n", "", 1)
	linked = strings.Replace(linked, "      buildCommand: npm ci && npm run build\n", "", 1)
	linked = linked[:strings.Index(linked, "  - type: web\n    name: site")]
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: linked}); err != nil {
		t.Fatalf("link: %v", err)
	}
	app := getTenantApp(t, svc.Client, "tea-a", "api")
	if app.Spec.BuildSource == nil || app.Spec.Image != "" || app.Annotations[appv1alpha1.AnnotationReleaseGeneration] == "" {
		t.Fatalf("api after linking = %+v (annotations %v), want linked and rolled out", app.Spec, app.Annotations)
	}
	if len(st.linked) != 1 {
		t.Fatalf("store links = %v, want one", st.linked)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: own}); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if app := getTenantApp(t, svc.Client, "tea-a", "api"); app.Spec.BuildSource != nil || app.Spec.Image != "nginx:1" {
		t.Fatalf("api after its own source again = %+v, want unlinked", app.Spec)
	}
}

// The plan names the build source and both links before the apply, and
// nothing after it.
func TestBlueprintBuildSourcePlan(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	plan := func() map[string]BlueprintPlanOperation {
		t.Helper()
		v, err := svc.ValidateBlueprint(ctx, "tea-a", buildSourceBlueprint, "")
		if err != nil || !v.Valid || v.Plan == nil {
			t.Fatalf("validate = %+v, %v", v, err)
		}
		ops := map[string]BlueprintPlanOperation{}
		for _, a := range v.Plan.Actions {
			ops[string(a.Kind)+"/"+a.Name] = a.Operation
		}
		return ops
	}
	before := plan()
	if before["build_source/mono"] != BlueprintPlanCreate || before["service/api"] != BlueprintPlanCreate || before["service/site"] != BlueprintPlanCreate {
		t.Fatalf("plan before = %v", before)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceBlueprint}); err != nil {
		t.Fatal(err)
	}
	for key, op := range plan() {
		if op != BlueprintPlanNoop {
			t.Errorf("after apply %s = %s, want noop", key, op)
		}
	}
	changed := strings.Replace(buildSourceBlueprint, "branch: main", "branch: release", 1)
	v, err := svc.ValidateBlueprint(ctx, "tea-a", changed, "")
	if err != nil || v.Plan == nil {
		t.Fatalf("validate changed = %+v, %v", v, err)
	}
	for _, a := range v.Plan.Actions {
		if a.Kind == BlueprintResourceBuildSource && (a.Operation != BlueprintPlanUpdate || len(a.ChangedFields) != 1 || a.ChangedFields[0].Path != "git.branch") {
			t.Fatalf("changed build source action = %+v, want an update of git.branch", a)
		}
	}
}

// A file that stops linking an existing service unlinks it and points it back
// at the Blueprint's own repository, an entry with no source of its own
// inheriting that repo at parse. The sync changes the spec, so the plan has to
// name the field that did it: buildSource, the declaration whose omission
// unlinks, is no policy row and so was in no probe list, and the plan reported
// an update with no changed fields beside it.
func TestBlueprintServicePlanNamesAnUnlinkedBuildSource(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	if _, err := svc.CreateBuildSource(ctx, monorepoSource); err != nil {
		t.Fatal(err)
	}
	const linked = "services:\n  - type: web\n    name: api\n    buildSource: Mono\n    startCommand: node api.js\n"
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: linked}); err != nil {
		t.Fatalf("linking apply: %v", err)
	}
	if app := getTenantApp(t, svc.Client, "tea-a", "api"); app.Spec.BuildSource == nil {
		t.Fatalf("api spec = %+v, want it linked before the unlink is planned", app.Spec)
	}

	// The entry keeps no source of its own: as a sync parses it in the
	// Blueprint's repository, it builds that repository.
	// runtime: docker is the schema's required spelling and the build the
	// linked service already had, so it is the one declared field that does
	// not move; the link's removal and the inherited repo are the change.
	const manifest = "services:\n  - type: web\n    name: api\n    runtime: docker\n"
	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("CompileBlueprintIR() problems = %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{repo: monorepoSource.Git.RepoURL, branch: "main", containing: true}, source, ir)
	if err != nil {
		t.Fatalf("parseCompiledStack: %v", err)
	}
	if _, declared := st.services[0].fields["repo"]; declared {
		t.Fatal("the entry declares no repo; the Blueprint's is inherited")
	}

	plan, available, err := svc.blueprintActionPlan(ctx, ir, st, "", svc.newWorkspaceSnapshot(ctx))
	if err != nil || !available {
		t.Fatalf("blueprintActionPlan = %v, %v", available, err)
	}
	api := planAction(t, plan.Actions, "api")
	if api.Operation != BlueprintPlanUpdate || !slices.Equal(fieldPaths(api.ChangedFields), []string{"buildSource"}) {
		t.Fatalf("api plan = %+v %v, want an update of buildSource alone", api.Operation, fieldPaths(api.ChangedFields))
	}
}

// Generate Blueprint exports a linked service as buildSource and its build
// source under buildSources, and the export re-applies as a no-op.
func TestGenerateBlueprintExportsBuildSources(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceBlueprint}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{"api", "site"}})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	for _, want := range []string{"buildSources:", "name: mono", "repo: https://github.com/acme/mono", "runtime: node", "buildSource: mono", "NODE_ENV"} {
		if !strings.Contains(out.Manifest, want) {
			t.Errorf("export lacks %q:\n%s", want, out.Manifest)
		}
	}
	if strings.Count(out.Manifest, "name: mono") != 1 {
		t.Errorf("the shared build source is exported more than once:\n%s", out.Manifest)
	}
	deploys := len(st.deployCalls)
	v, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate export = %+v, %v", v, err)
	}
	for _, a := range v.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			t.Errorf("export re-plans %s %s as %s %v", a.Kind, a.Name, a.Operation, a.ChangedFields)
		}
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: out.Manifest}); err != nil {
		t.Fatalf("re-apply export: %v", err)
	}
	if len(st.deployCalls) != deploys {
		t.Fatalf("re-applying the export opened %d deploys", len(st.deployCalls)-deploys)
	}
}

// A Blueprint claims the build sources it declares: another Blueprint naming
// the same one is refused with the takeover phrase, and a file that stops
// declaring it releases the claim (the carrier keeps running).
func TestBlueprintBuildSourceOwnership(t *testing.T) {
	const manifest = `buildSources:
  - name: shared
    image: {url: nginx:1}
services:
  - name: web
    type: web
    buildSource: shared
`
	svc, fs := ownershipService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifest, sha: "abc1234"}
	ctx := ownershipCtx()
	a, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/a", Branch: "main"})
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	carrierOwner := func() string {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := svc.Client.List(ctx, &apps); err != nil {
			t.Fatal(err)
		}
		for i := range apps.Items {
			if core.IsBuildSource(&apps.Items[i]) {
				return apps.Items[i].Labels[core.LabelBlueprint]
			}
		}
		t.Fatal("no carrier")
		return ""
	}
	if owner := carrierOwner(); owner != a.ID {
		t.Fatalf("carrier owner = %q, want %q", owner, a.ID)
	}
	if owner, _ := fs.GetBlueprintResourceOwner(ctx, "tea-a", "build_source", "shared"); owner != a.ID {
		t.Fatalf("claim owner = %q, want %q", owner, a.ID)
	}
	view, err := svc.GetBlueprintByID(ctx, a.ID, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, r := range view.Resources {
		listed = listed || (r.Type == "build_source" && r.Name == "shared" && strings.HasPrefix(r.ID, "bds-"))
	}
	if !listed {
		t.Fatalf("resources = %+v, want the build source listed as build_source", view.Resources)
	}

	_, err = svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/b", Branch: "main"})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_RESOURCE_CONFLICT" {
		t.Fatalf("B create = %v, want BLUEPRINT_RESOURCE_CONFLICT", err)
	}

	svc.GitFetcher = fakeBlueprintFetcher{contents: ownershipManifest, sha: "def5678"}
	if _, err := svc.SyncBlueprint(ctx, a.ID, "tea-a", "", "", nil); err != nil {
		t.Fatalf("sync without the build source: %v", err)
	}
	if owner, _ := fs.GetBlueprintResourceOwner(ctx, "tea-a", "build_source", "shared"); owner != "" {
		t.Fatalf("claim after the file stopped declaring it = %q, want released", owner)
	}
	if owner := carrierOwner(); owner != "" {
		t.Fatalf("carrier marker after release = %q, want none", owner)
	}
}

// A field the file stops declaring is planned too: an omitted buildFilter
// clears, as on a service, and the plan names it.
func TestBlueprintBuildSourcePlanNamesAnOmittedField(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	filtered := strings.Replace(buildSourceBlueprint, "      envVars:\n", "      buildFilter:\n        paths: [\"api/**\"]\n      envVars:\n", 1)
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: filtered}); err != nil {
		t.Fatal(err)
	}
	v, err := svc.ValidateBlueprint(ctx, "tea-a", buildSourceBlueprint, "")
	if err != nil || v.Plan == nil {
		t.Fatalf("validate = %+v, %v", v, err)
	}
	for _, a := range v.Plan.Actions {
		if a.Kind == BlueprintResourceBuildSource && (a.Operation != BlueprintPlanUpdate || len(a.ChangedFields) != 1 || a.ChangedFields[0].Path != "git.buildFilter") {
			t.Fatalf("build source action = %+v, want an update of git.buildFilter", a)
		}
	}
}

// A project that declares only build sources applies (Render's 2026-10
// schema): its build sources are scoped to it, and a missing project is
// created for them. A project with neither is still refused (w3/m275).
func TestBlueprintBuildSourcesOnlyProject(t *testing.T) {
	const manifest = `projects:
  - name: p
    buildSources:
      - name: mono
        image: {url: nginx:1}
`
	requireOneProblem(t, "projects:\n  - name: p\n", "BLUEPRINT_PROJECT_ENVIRONMENTS_REQUIRED", "#/projects/0", "at least one environment")

	svc, st, ctx := newBuildSourceService(t)
	groups := &blueprintGroupingTestStore{recordingStore: st.recordingStore, projects: []store.Project{{ID: "prj-a", TenantID: "tea-a", Name: "p"}}}
	svc.BlueprintGroups = groups
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	if len(res.BuildSources) != 1 || st.rows[res.BuildSources[0].ID].ScopeProjectID != "prj-a" {
		t.Fatalf("build sources = %+v, want mono scoped to prj-a", res.BuildSources)
	}

	assignments := map[string]core.EnvironmentAssignment{}
	if err := svc.applyBlueprintSourceProjects(core.WithWorkspace(ctx, "tea-a"), []string{"fresh"}, assignments); err != nil {
		t.Fatal(err)
	}
	created := assignments[blueprintGroupingKey("fresh", "")].ProjectID
	if created == "" || len(groups.projects) != 2 || groups.projects[1].Name != "fresh" || groups.projects[1].ID != created {
		t.Fatalf("projects = %+v, assignment %q; want fresh created and assigned", groups.projects, created)
	}
}

// A build source's envVars take a service's forms (w3/m275): generateValue is
// seeded once into the carrier's store, fromGroup links the group to the
// carrier, fromDatabase becomes a secret-ref build env var; only a reference
// to a service, which builds after it, is refused.
func TestBlueprintBuildSourceEnvForms(t *testing.T) {
	const manifest = `envVarGroups:
  - name: shared
    envVars:
      - key: FLAG
        value: "1"
databases:
  - name: db
    plan: free
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      envVars:
        - key: TOKEN
          generateValue: true
        - fromGroup: shared
        - key: DATABASE_URL
          fromDatabase: {name: db, property: connectionString}
`
	svc, _, ctx := newBuildSourceService(t)
	groups, seeder := newFakeEnvGroups(), &fakeSeeder{}
	svc.EnvGroups, svc.EnvSeeder = groups, seeder
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	id := res.BuildSources[0].ID
	carrier := getTenantApp(t, svc.Client, "tea-a", id)
	ref := stackServiceRef(carrier)
	if !slices.Contains(groups.links, "shared->"+ref) {
		t.Errorf("group links = %v, want shared linked to %s", groups.links, ref)
	}
	if len(seeder.seeds) != 1 || seeder.seeds[0].service != ref || !slices.Equal(seeder.seeds[0].generates, []string{"TOKEN"}) {
		t.Errorf("seeds = %+v, want TOKEN generated once on %s", seeder.seeds, ref)
	}
	var dbEnv *appv1alpha1.EnvVar
	for i := range carrier.Spec.Env {
		if carrier.Spec.Env[i].Name == "DATABASE_URL" {
			dbEnv = &carrier.Spec.Env[i]
		}
	}
	if dbEnv == nil || dbEnv.ValueFrom == nil || dbEnv.ValueFrom.SecretKeyRef == nil {
		t.Fatalf("carrier env = %+v, want DATABASE_URL from the database's Secret", carrier.Spec.Env)
	}

	refused := strings.Replace(manifest, "fromDatabase: {name: db, property: connectionString}", "fromService: {type: web, name: api, property: host}", 1)
	source, ir, problems := CompileBlueprintIR(refused)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	if _, err := parseCompiledStack(blueprintParseOverrides{}, source, ir); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "builds before the services") {
		t.Fatalf("fromService a service = %v, want a named refusal", err)
	}
}

// cronBuildSourceBlueprint is Render's 2026-11-13 cronService.buildSource: a
// cron job with no runtime of its own runs the build source's image on its
// schedule (w3/m367).
const cronBuildSourceBlueprint = `
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: node
      buildCommand: npm ci && npm run build
services:
  - type: cron
    name: nightly
    buildSource: mono
    schedule: "0 3 * * *"
    startCommand: node jobs/nightly.js
`

func TestBlueprintCronBuildSource(t *testing.T) {
	st := parseBlueprintStackForTest(t, cronBuildSourceBlueprint)
	if len(st.services) != 1 || len(st.buildSources) != 1 {
		t.Fatalf("stack = %+v", st)
	}
	cron := st.services[0]
	if cron.req.Type != appv1alpha1.TypeCronJob || cron.req.blueprintBuildSource != "mono" || cron.req.Repo != "" || cron.req.Runtime != "" {
		t.Fatalf("cron req = %+v, want a cron linked to mono with no source of its own", cron.req)
	}

	svc, _, ctx := newBuildSourceService(t)
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: cronBuildSourceBlueprint})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	carrier := getTenantApp(t, svc.Client, "tea-a", res.BuildSources[0].ID)
	app := getTenantApp(t, svc.Client, "tea-a", "nightly")
	if app.Spec.Type != appv1alpha1.TypeCronJob || app.Spec.BuildSource == nil || app.Spec.BuildSource.Name != carrier.Name ||
		app.Spec.Schedule != "0 3 * * *" || app.Spec.Repo != "" || app.Spec.Image != "" {
		t.Fatalf("cron spec = %+v, want the schedule, linked to %s, no source of its own", app.Spec, carrier.Name)
	}

	// Render's allOf refuses each source field beside a cron's buildSource;
	// without buildSource a cron still needs its runtime.
	for _, field := range []string{"runtime: node", "repo: https://github.com/acme/other", "branch: main", "image:\n      url: docker.io/library/busybox:1.36",
		"buildCommand: make", "buildFilter:\n      paths: [src/**]", "dockerContext: .", "dockerfilePath: ./Dockerfile", "rootDir: jobs", "registryCredential:\n      fromRegistryCreds:\n        name: creds"} {
		manifest := strings.Replace(cronBuildSourceBlueprint, "    buildSource: mono\n", "    buildSource: mono\n    "+field+"\n", 1)
		if _, problems := CompileBlueprintSource(manifest); len(problems) == 0 {
			t.Errorf("%q beside a cron's buildSource compiled", strings.SplitN(field, ":", 2)[0])
		}
	}
	if _, problems := CompileBlueprintSource("services:\n  - type: cron\n    name: nightly\n    schedule: \"0 3 * * *\"\n    repo: https://github.com/acme/mono\n    startCommand: node x.js\n"); len(problems) == 0 {
		t.Error("a cron with neither runtime nor buildSource compiled")
	}
	// rootDir joined the fields refused beside a server's buildSource.
	if _, problems := CompileBlueprintSource("services:\n  - type: web\n    name: web\n    buildSource: mono\n    rootDir: api\n    startCommand: node api.js\n"); len(problems) == 0 {
		t.Error("rootDir beside a web service's buildSource compiled")
	}
}

// A cron job linked to a build source exports buildSource and no source of its
// own, and its export validates as a no-op plan (w3/m367).
func TestGenerateBlueprintExportsACronBuildSource(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: cronBuildSourceBlueprint}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{"nightly"}})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	for _, want := range []string{"type: cron", "buildSource: mono", "schedule: 0 3 * * *", "name: mono"} {
		if !strings.Contains(strings.ReplaceAll(out.Manifest, `"`, ""), want) {
			t.Errorf("export lacks %q:\n%s", want, out.Manifest)
		}
	}
	v, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate export = %+v, %v", v, err)
	}
	for _, a := range v.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			t.Errorf("export re-plans %s %s as %s %v", a.Kind, a.Name, a.Operation, a.ChangedFields)
		}
	}
}

// w3/069: Render's schema lets a service linked to a build source set
// dockerCommand. A Docker or image source runs it as the service's container
// command, and the export writes it back as dockerCommand, re-planning as a
// no-op. These are the two Blueprints the w3/m367 closeout saw refused.
func TestBlueprintLinkedServiceTakesADockerCommand(t *testing.T) {
	const imageWeb = `buildSources:
  - name: s
    image:
      url: docker.io/library/busybox:1.36.1
services:
  - type: web
    name: web
    buildSource: s
    dockerCommand: httpd -f -p 10000
`
	const dockerCron = `buildSources:
  - name: s
    git:
      repo: https://github.com/acme/jobs
      runtime: docker
services:
  - type: cron
    name: job
    buildSource: s
    schedule: "0 3 * * *"
    dockerCommand: echo hi
`
	for name, tc := range map[string]struct{ manifest, service, command string }{
		"web on an image source":      {imageWeb, "web", "httpd -f -p 10000"},
		"cron on a Docker git source": {dockerCron, "job", "echo hi"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, problems := CompileBlueprintSource(tc.manifest); len(problems) > 0 {
				t.Fatalf("compile: %+v", problems)
			}
			svc, _, ctx := newBuildSourceService(t)
			ctx = core.WithWorkspace(ctx, "tea-a")
			if v, err := svc.ValidateBlueprint(ctx, "tea-a", tc.manifest, ""); err != nil || !v.Valid {
				t.Fatalf("validate = %+v, %v", v, err)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			app := getTenantApp(t, svc.Client, "tea-a", tc.service)
			command := app.Spec.StartCommand
			if app.Spec.Type == appv1alpha1.TypeCronJob {
				command = cronCommand(app.Spec)
			}
			if app.Spec.BuildSource == nil || command != tc.command {
				t.Fatalf("spec = %+v, want linked and running %q", app.Spec, tc.command)
			}

			out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{tc.service}})
			if err != nil {
				t.Fatalf("GenerateBlueprint: %v", err)
			}
			if !strings.Contains(out.Manifest, "dockerCommand: "+tc.command) || strings.Contains(out.Manifest, "startCommand") {
				t.Fatalf("export does not write the command as dockerCommand:\n%s", out.Manifest)
			}
			v, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
			if err != nil || !v.Valid || v.Plan == nil {
				t.Fatalf("validate export = %+v, %v", v, err)
			}
			for _, a := range v.Plan.Actions {
				if a.Operation != BlueprintPlanNoop {
					t.Errorf("export re-plans %s %s as %s %v", a.Kind, a.Name, a.Operation, a.ChangedFields)
				}
			}
		})
	}
}

// w3/069: a native build source still takes startCommand only, and a Docker
// or image one no startCommand. Each refusal is located at the field at fault,
// whether the Blueprint declares the source, the workspace already has it, or
// the service already exists.
func TestBlueprintLinkedCommandRefusalsNameTheirField(t *testing.T) {
	nativeDocker := strings.Replace(buildSourceBlueprint, "    startCommand: node api.js\n", "    dockerCommand: node api.js\n", 1)
	imageStart := "buildSources:\n  - name: s\n    image:\n      url: docker.io/library/busybox:1.36.1\n" +
		"services:\n  - type: cron\n    name: job\n    buildSource: s\n    schedule: \"0 3 * * *\"\n    startCommand: echo hi\n"
	existingNative := "services:\n  - type: web\n    name: api\n    buildSource: Mono\n    dockerCommand: node api.js\n"
	for name, tc := range map[string]struct {
		manifest, path string
		existing       bool
	}{
		"dockerCommand on a declared native source":  {manifest: nativeDocker, path: "services[0].dockerCommand"},
		"startCommand on a declared image source":    {manifest: imageStart, path: "services[0].startCommand"},
		"dockerCommand on a workspace native source": {manifest: existingNative, path: "services[0].dockerCommand"},
		"dockerCommand linking an existing service":  {manifest: existingNative, path: "services[0].dockerCommand", existing: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, ctx := newBuildSourceService(t)
			ctx = core.WithWorkspace(ctx, "tea-a")
			if _, err := svc.CreateBuildSource(ctx, monorepoSource); err != nil { // "Mono", node
				t.Fatal(err)
			}
			if tc.existing {
				if _, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "api", Type: appv1alpha1.TypeWebService, Image: "nginx:1"}); err != nil {
					t.Fatal(err)
				}
			}
			v, err := svc.ValidateBlueprint(ctx, "tea-a", tc.manifest, "")
			if err != nil {
				t.Fatal(err)
			}
			if v.Valid || len(v.Errors) != 1 || v.Errors[0].Path == nil || *v.Errors[0].Path != tc.path ||
				v.Errors[0].Code != "BUILD_SOURCE_COMMAND_INCOMPATIBLE" {
				t.Fatalf("validate = %+v, want one BUILD_SOURCE_COMMAND_INCOMPATIBLE at %s", v.Errors, tc.path)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest}); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("DeployStack = %v, want a bad request", err)
			}
		})
	}
}

// w34-routine/300: a new service linking a workspace image build source with
// a startCommand is refused by validate and by the apply before its first
// write: the file's env group used to be created first and left behind.
func TestBlueprintLinkedCommandRefusalWritesNothing(t *testing.T) {
	const manifest = `envVarGroups:
  - name: orphan
    envVars:
      - {key: ORPHAN, value: leaked}
services:
  - type: web
    name: web
    plan: free
    buildSource: img
    startCommand: echo should-be-refused
`
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	groups := newFakeEnvGroups()
	svc.EnvGroups = groups
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "img", Image: &BuildSourceImage{ImageURL: "ghcr.io/traefik/whoami:latest"}}); err != nil {
		t.Fatal(err)
	}
	v, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
	if err != nil || v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != "BUILD_SOURCE_COMMAND_INCOMPATIBLE" {
		t.Fatalf("validate = %+v, %v; want one BUILD_SOURCE_COMMAND_INCOMPATIBLE", v.Errors, err)
	}
	_, err = svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
	var c *core.CodedError
	if !errors.As(err, &c) || c.Code != "BUILD_SOURCE_COMMAND_INCOMPATIBLE" {
		t.Fatalf("DeployStack = %v, want BUILD_SOURCE_COMMAND_INCOMPATIBLE", err)
	}
	if len(groups.applied) != 0 {
		t.Fatalf("the refused apply wrote env groups %v", groups.applied)
	}
}

// w36/m837 t001, w10/m1020: buildSources[].git.region threads through parse,
// apply, region-immutability checks, and generate_blueprint round-trips, and
// a service links a git build source whatever region each names.
func TestBlueprintBuildSourceGitRegionLifecycle(t *testing.T) {
	const matchingFrankfurt = `buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
      region: frankfurt
services:
  - type: web
    name: api
    region: frankfurt
    buildSource: mono
`
	svc, st, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")

	// 1. Matching non-default region validates, applies with region frankfurt,
	//    and round-trips through generate_blueprint cleanly.
	v, err := svc.ValidateBlueprint(ctx, "tea-a", matchingFrankfurt, "")
	if err != nil || !v.Valid {
		t.Fatalf("validate matching frankfurt = %+v, %v", v, err)
	}
	res, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: matchingFrankfurt})
	if err != nil {
		t.Fatalf("DeployStack(matching frankfurt): %v", err)
	}
	carrier := getTenantApp(t, svc.Client, "tea-a", res.BuildSources[0].ID)
	if got := resourcemeta.ResourceRegion(carrier); got != "frankfurt" {
		t.Fatalf("carrier region = %q, want frankfurt", got)
	}
	apiApp := getTenantApp(t, svc.Client, "tea-a", "api")
	if got := resourcemeta.ResourceRegion(apiApp); got != "frankfurt" {
		t.Fatalf("service region = %q, want frankfurt", got)
	}
	if apiApp.Spec.BuildSource == nil || apiApp.Spec.BuildSource.Name != carrier.Name {
		t.Fatalf("api buildSource = %+v, want %s", apiApp.Spec.BuildSource, carrier.Name)
	}

	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{"api"}})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	if !strings.Contains(out.Manifest, "region: frankfurt") {
		t.Fatalf("generated manifest omits frankfurt region:\n%s", out.Manifest)
	}
	// Verify git.region specifically (not only services[0].region).
	if strings.Count(out.Manifest, "region: frankfurt") < 2 {
		t.Fatalf("expected both buildSources[0].git.region and services[0].region to be frankfurt:\n%s", out.Manifest)
	}
	deploysBefore := len(st.deployCalls)
	vRoundTrip, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
	if err != nil || !vRoundTrip.Valid || vRoundTrip.Plan == nil {
		t.Fatalf("validate generated round-trip = %+v, %v", vRoundTrip, err)
	}
	for _, a := range vRoundTrip.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			t.Errorf("round-trip action %s/%s = %s %v, want noop", a.Kind, a.Name, a.Operation, a.ChangedFields)
		}
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: out.Manifest}); err != nil {
		t.Fatalf("re-apply generated manifest: %v", err)
	}
	if len(st.deployCalls) != deploysBefore {
		t.Fatalf("re-apply opened %d deploys, want 0", len(st.deployCalls)-deploysBefore)
	}

	// 2. Re-declaring an existing Git build source with a different git.region
	//    is refused before any write; omitting git.region stays allowed.
	drifted := strings.Replace(matchingFrankfurt, "      region: frankfurt\n", "      region: oregon\n", 1)
	vDrift, err := svc.ValidateBlueprint(ctx, "tea-a", drifted, "")
	if err != nil {
		t.Fatalf("validate drift: %v", err)
	}
	if vDrift.Valid || len(vDrift.Errors) == 0 || !strings.Contains(vDrift.Errors[0].Error, "cannot be changed") {
		t.Fatalf("expected git.region immutability refusal, got %+v", vDrift)
	}
	omittedRegion := strings.Replace(matchingFrankfurt, "      region: frankfurt\n", "", 1)
	if vOmitted, err := svc.ValidateBlueprint(ctx, "tea-a", omittedRegion, ""); err != nil || !vOmitted.Valid {
		t.Fatalf("omitting git.region on existing frankfurt carrier = %+v, %v", vOmitted, err)
	}

	// 3. A newly declared Git build source and a linked service in different
	//    regions validate and apply: the service links the source, and each
	//    reads back its own region.
	for name, tc := range map[string]struct {
		manifest                string
		sourceRegion, webRegion string
	}{
		"explicit regions (frankfurt source, oregon service)": {sourceRegion: "frankfurt", webRegion: "oregon", manifest: `buildSources:
  - name: fresh-bds
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      region: frankfurt
services:
  - type: web
    name: fresh-web
    region: oregon
    buildSource: fresh-bds
`},
		"defaulted buildSource vs explicit service (ohio)": {sourceRegion: resourcemeta.DefaultRegion, webRegion: "ohio", manifest: `buildSources:
  - name: fresh-bds
    git:
      repo: https://github.com/acme/mono
      runtime: docker
services:
  - type: web
    name: fresh-web
    region: ohio
    buildSource: fresh-bds
`},
	} {
		t.Run(name, func(t *testing.T) {
			freshSvc, _, freshCtx := newBuildSourceService(t)
			freshCtx = core.WithWorkspace(freshCtx, "tea-a")
			v, err := freshSvc.ValidateBlueprint(freshCtx, "tea-a", tc.manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("ValidateBlueprint = %+v, %v; want valid", v, err)
			}
			res, err := freshSvc.DeployStack(freshCtx, DeployRequest{OwnerID: "tea-a", Manifest: tc.manifest})
			if err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			carrier := getTenantApp(t, freshSvc.Client, "tea-a", res.BuildSources[0].ID)
			web := getTenantApp(t, freshSvc.Client, "tea-a", "fresh-web")
			if web.Spec.BuildSource == nil || web.Spec.BuildSource.Name != carrier.Name {
				t.Fatalf("fresh-web buildSource = %+v, want %s", web.Spec.BuildSource, carrier.Name)
			}
			if got := resourcemeta.ResourceRegion(carrier); got != tc.sourceRegion {
				t.Fatalf("carrier region = %q, want %q", got, tc.sourceRegion)
			}
			if got := resourcemeta.ResourceRegion(web); got != tc.webRegion {
				t.Fatalf("fresh-web region = %q, want %q", got, tc.webRegion)
			}
		})
	}

	// 4. Image-backed build sources remain region-independent: linking a
	//    frankfurt service succeeds and generate_blueprint omits region on image.
	const imageFrankfurt = `buildSources:
  - name: img-src
    image:
      url: docker.io/library/nginx:1.27
services:
  - type: web
    name: img-web
    region: frankfurt
    buildSource: img-src
`
	imgSvc, _, imgCtx := newBuildSourceService(t)
	imgCtx = core.WithWorkspace(imgCtx, "tea-a")
	if v, err := imgSvc.ValidateBlueprint(imgCtx, "tea-a", imageFrankfurt, ""); err != nil || !v.Valid {
		t.Fatalf("validate image build source + frankfurt service = %+v, %v", v, err)
	}
	if _, err := imgSvc.DeployStack(imgCtx, DeployRequest{OwnerID: "tea-a", Manifest: imageFrankfurt}); err != nil {
		t.Fatalf("DeployStack(image + frankfurt): %v", err)
	}
	imgExport, err := imgSvc.GenerateBlueprint(imgCtx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{"img-web"}})
	if err != nil {
		t.Fatalf("GenerateBlueprint(image): %v", err)
	}
	if strings.Count(imgExport.Manifest, "region:") != 1 {
		t.Fatalf("expected only services[0].region and no region on image buildSource:\n%s", imgExport.Manifest)
	}

	// 5. Redeclaring the image source as git records the git.region it names,
	//    whatever region the image source recorded at its create and the
	//    linked service names (w10/m1020).
	const gitOregon = `buildSources:
  - name: img-src
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      region: oregon
services:
  - type: web
    name: img-web
    region: frankfurt
    buildSource: img-src
`
	if v, err := imgSvc.ValidateBlueprint(imgCtx, "tea-a", gitOregon, ""); err != nil || !v.Valid {
		t.Fatalf("validate image->git in oregon = %+v, %v", v, err)
	}
	switched, err := imgSvc.DeployStack(imgCtx, DeployRequest{OwnerID: "tea-a", Manifest: gitOregon})
	if err != nil {
		t.Fatalf("DeployStack(image->git in oregon): %v", err)
	}
	switchedCarrier := getTenantApp(t, imgSvc.Client, "tea-a", switched.BuildSources[0].ID)
	if switchedCarrier.Spec.Image != "" || resourcemeta.ResourceRegion(switchedCarrier) != "oregon" {
		t.Fatalf("switched carrier = image %q in %q, want git in oregon", switchedCarrier.Spec.Image, resourcemeta.ResourceRegion(switchedCarrier))
	}
	imgWeb := getTenantApp(t, imgSvc.Client, "tea-a", "img-web")
	if imgWeb.Spec.BuildSource == nil || imgWeb.Spec.BuildSource.Name != switchedCarrier.Name || resourcemeta.ResourceRegion(imgWeb) != "frankfurt" {
		t.Fatalf("img-web = %+v in %q, want linked to %s in frankfurt", imgWeb.Spec.BuildSource, resourcemeta.ResourceRegion(imgWeb), switchedCarrier.Name)
	}
}

// w36/m837 t002: buildSources[].git.envVars with sync:false are included in
// syncFalseVars and requiredManualEnvVars, accepted by DeployStack and
// ApproveBlueprint (including disambiguation when a service and a build source
// share a name), and seeded onto the carrier.
func TestBlueprintBuildSourceSyncFalseManualEnvVars(t *testing.T) {
	const manifest = `buildSources:
  - name: shared
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
      envVars:
        - key: SHARED_SECRET
          sync: false
        - key: BUILD_ONLY_SECRET
          sync: false
services:
  - type: web
    name: shared
    buildSource: shared
    envVars:
      - key: SHARED_SECRET
        sync: false
`
	// 1. ValidateBlueprint reports both build-source and service sync:false keys
	//    in plan.SyncFalseVars and plan.RequiredManualEnvVars with serviceType "buildSource".
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	seeder := &fakeSeeder{}
	svc.EnvSeeder = seeder

	v, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("ValidateBlueprint = %+v, %v", v, err)
	}
	for _, wantKey := range []string{"SHARED_SECRET", "BUILD_ONLY_SECRET"} {
		if !slices.Contains(v.Plan.SyncFalseVars, wantKey) {
			t.Errorf("plan.SyncFalseVars = %v, want %q", v.Plan.SyncFalseVars, wantKey)
		}
	}
	wantRequired := []ManualEnvVar{
		{ServiceType: "buildSource", ServiceName: "shared", Key: "SHARED_SECRET"},
		{ServiceType: "buildSource", ServiceName: "shared", Key: "BUILD_ONLY_SECRET"},
		{ServiceType: "web", ServiceName: "shared", Key: "SHARED_SECRET"},
	}
	if !slices.Equal(v.Plan.RequiredManualEnvVars, wantRequired) {
		t.Fatalf("plan.RequiredManualEnvVars = %+v, want %+v", v.Plan.RequiredManualEnvVars, wantRequired)
	}

	// 2. DeployStack accepts kind-qualified, resource-qualified, and bare
	//    envVarValues for build sources, routes distinct values to same-named
	//    service vs build source, and still rejects unknown keys.
	if _, err := svc.DeployStack(ctx, DeployRequest{
		OwnerID:      "tea-a",
		Manifest:     manifest,
		EnvVarValues: map[string]string{"NOT_A_PROMPT": "x"},
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("DeployStack(unknown envVarValues) = %v, want bad request", err)
	}
	res, err := svc.DeployStack(ctx, DeployRequest{
		OwnerID:  "tea-a",
		Manifest: manifest,
		EnvVarValues: map[string]string{
			BlueprintBuildSourceEnvVarValueKey("shared", "SHARED_SECRET"): "from-build-source",
			BlueprintServiceEnvVarValueKey("shared", "SHARED_SECRET"):     "from-service",
			"BUILD_ONLY_SECRET": "bare-build-secret",
		},
	})
	if err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	carrier := getTenantApp(t, svc.Client, "tea-a", res.BuildSources[0].ID)
	serviceApp := getTenantApp(t, svc.Client, "tea-a", "shared")
	seededByRef := map[string]map[string]string{}
	for _, seed := range seeder.seeds {
		seededByRef[seed.service] = seed.literals
	}
	if got := seededByRef[stackServiceRef(carrier)]; got["SHARED_SECRET"] != "from-build-source" || got["BUILD_ONLY_SECRET"] != "bare-build-secret" {
		t.Fatalf("carrier seeded literals = %v, want build-source values", got)
	}
	if got := seededByRef[stackServiceRef(serviceApp)]; got["SHARED_SECRET"] != "from-service" || got["BUILD_ONLY_SECRET"] != "" {
		t.Fatalf("service seeded literals = %v, want service-only SHARED_SECRET=from-service", got)
	}

	// A direct deploy's manualEnvVars tell the two apart too, and its result
	// names what neither was given (w34-routine/634).
	partSvc, _, partCtx := newBuildSourceService(t)
	partSeeder := &fakeSeeder{}
	partSvc.EnvSeeder = partSeeder
	fromPart := "from-manual-env-vars"
	part, err := partSvc.DeployStack(partCtx, DeployRequest{OwnerID: "tea-a", Manifest: manifest, ManualEnvVars: []ManualEnvVar{
		{ServiceType: "buildSource", ServiceName: "shared", Key: "SHARED_SECRET", Value: &fromPart},
	}})
	if err != nil {
		t.Fatalf("DeployStack(manualEnvVars): %v", err)
	}
	if want := wantRequired[1:]; !slices.Equal(part.RequiredManualEnvVars, want) {
		t.Errorf("RequiredManualEnvVars = %+v, want %+v", part.RequiredManualEnvVars, want)
	}
	partCarrier := stackServiceRef(getTenantApp(t, partSvc.Client, "tea-a", part.BuildSources[0].ID))
	for _, seed := range partSeeder.seeds {
		if want := (map[string]string{"SHARED_SECRET": fromPart}); seed.service != partCarrier || !maps.Equal(seed.literals, want) {
			t.Errorf("seeded %s with %v, want only the build source %s with %v", seed.service, seed.literals, partCarrier, want)
		}
	}
	if len(partSeeder.seeds) == 0 {
		t.Error("the build source was seeded with nothing")
	}

	// 3. CreatePlannedBlueprint -> ApproveBlueprint round-trip with same-named
	//    service and build source routes each secret without collision, and a
	//    follow-up PlanBlueprint omits manual env vars for the now-existing build source.
	onbSvc, _ := ownershipService(t)
	onbSeeder := &fakeSeeder{}
	onbSvc.EnvSeeder = onbSeeder
	onbSvc.GitFetcher = fakeBlueprintFetcher{contents: manifest, sha: strings.Repeat("a", 40)}
	onbCtx := ownershipCtx()

	branch := "main"
	planned, err := onbSvc.CreatePlannedBlueprint(onbCtx, RenderCreateBlueprintRequest{
		OwnerID: "tea-a",
		Name:    "bs-manual-env",
		Source:  RenderBlueprintSource{Repo: "https://github.com/acme/mono", Branch: &branch},
	})
	if err != nil {
		t.Fatalf("CreatePlannedBlueprint: %v", err)
	}
	if planned.PlanningOutcome != PlanningPlanned || planned.Sync == nil {
		t.Fatalf("planned = %+v", planned)
	}
	if !slices.Equal(planned.Sync.RequiredManualEnvVars, wantRequired) {
		t.Fatalf("planned.Sync.RequiredManualEnvVars = %+v, want %+v", planned.Sync.RequiredManualEnvVars, wantRequired)
	}

	bdsShared := "approve-bds-shared"
	bdsOnly := "approve-bds-only"
	svcShared := "approve-svc-shared"
	if _, err := onbSvc.ApproveBlueprint(onbCtx, planned.Blueprint.ID, "tea-a", planned.Sync.ID, []ManualEnvVar{
		{ServiceType: "buildSource", ServiceName: "shared", Key: "SHARED_SECRET", Value: &bdsShared},
		{ServiceType: "buildSource", ServiceName: "shared", Key: "BUILD_ONLY_SECRET", Value: &bdsOnly},
		{ServiceType: "web", ServiceName: "shared", Key: "SHARED_SECRET", Value: &svcShared},
	}); err != nil {
		t.Fatalf("ApproveBlueprint: %v", err)
	}
	onbSeeded := map[string]map[string]string{}
	for _, seed := range onbSeeder.seeds {
		onbSeeded[seed.service] = seed.literals
	}
	var apps appv1alpha1.AppList
	if err := onbSvc.Client.List(onbCtx, &apps); err != nil {
		t.Fatal(err)
	}
	var onbCarrier, onbWeb *appv1alpha1.App
	for i := range apps.Items {
		a := &apps.Items[i]
		if core.IsBuildSource(a) {
			onbCarrier = a
		} else {
			onbWeb = a
		}
	}
	if onbCarrier == nil || onbWeb == nil {
		t.Fatalf("expected both carrier and web service after approve, got %d apps", len(apps.Items))
	}
	if got := onbSeeded[stackServiceRef(onbCarrier)]; got["SHARED_SECRET"] != bdsShared || got["BUILD_ONLY_SECRET"] != bdsOnly {
		t.Fatalf("approved carrier seeded literals = %v, want %q and %q", got, bdsShared, bdsOnly)
	}
	if got := onbSeeded[stackServiceRef(onbWeb)]; got["SHARED_SECRET"] != svcShared {
		t.Fatalf("approved service seeded literals = %v, want %q", got, svcShared)
	}

	// Follow-up plan updating the existing build source does not re-prompt for
	// its already-created sync:false keys.
	onbSvc.GitFetcher = fakeBlueprintFetcher{
		contents: strings.Replace(manifest, "branch: main", "branch: release", 1),
		sha:      strings.Repeat("b", 40),
	}
	replan, err := onbSvc.PlanBlueprint(onbCtx, planned.Blueprint.ID, "tea-a")
	if err != nil {
		t.Fatalf("PlanBlueprint: %v", err)
	}
	if replan.PlanningOutcome != PlanningPlanned || replan.Sync == nil || len(replan.Sync.RequiredManualEnvVars) != 0 {
		t.Fatalf("replan = %+v (sync %+v), want planned with 0 required manual env vars", replan, replan.Sync)
	}
}

// w36/m837 t003: externally renaming a Blueprint-managed build source keeps it
// listed in GET /v1/blueprints/{id}, GraphQL Query.blueprint, and MCP
// get_blueprint under its live display name.
func TestBlueprintExternallyRenamedBuildSourceReportsLiveNameAcrossSurfaces(t *testing.T) {
	const manifest = `buildSources:
  - name: shared
    image: {url: nginx:1}
services:
  - name: web
    type: web
    buildSource: shared
`
	svc, _ := ownershipService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifest, sha: strings.Repeat("a", 40)}
	ctx := ownershipCtx()
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/a", Branch: "main"})
	if err != nil {
		t.Fatalf("CreateBlueprint: %v", err)
	}
	var carrierID string
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil {
		t.Fatal(err)
	}
	for i := range apps.Items {
		if core.IsBuildSource(&apps.Items[i]) {
			carrierID = core.AppPublicID(&apps.Items[i])
		}
	}
	if carrierID == "" {
		t.Fatal("missing managed build source carrier")
	}

	renamed := "shared-live-name"
	if _, err := svc.UpdateBuildSource(ctx, carrierID, UpdateBuildSourceRequest{Name: &renamed}); err != nil {
		t.Fatalf("UpdateBuildSource: %v", err)
	}

	assertListed := func(surface string, resources []BlueprintResource) {
		t.Helper()
		for _, r := range resources {
			if r.ID == carrierID {
				if r.Name != renamed || r.Type != string(BlueprintResourceBuildSource) {
					t.Errorf("%s: build source resource = %+v, want name=%q type=%q", surface, r, renamed, BlueprintResourceBuildSource)
				}
				return
			}
		}
		t.Errorf("%s: resources = %+v, missing renamed build source %s", surface, resources, carrierID)
	}

	// 1. Direct service read
	view, err := svc.GetBlueprintByID(ctx, bp.ID, "tea-a")
	if err != nil {
		t.Fatalf("GetBlueprintByID: %v", err)
	}
	assertListed("service", view.Resources)

	// 2. REST GET /v1/blueprints/{id}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+ids.BlueprintPublicID(bp.ID)+"?ownerId=tea-a", nil).WithContext(ctx)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("REST GET /v1/blueprints = %d %s", rec.Code, rec.Body.String())
	}
	var restBody struct {
		Resources []BlueprintResource `json:"resources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
		t.Fatalf("REST unmarshal: %v", err)
	}
	assertListed("REST", restBody.Resources)

	// 3. GraphQL Query.blueprint
	gqlRes := graphql.Do(graphql.Params{
		Schema:        blueprintSchema(t, svc),
		Context:       ctx,
		RequestString: `query($id: String!, $o: String!) { blueprint(id: $id, ownerId: $o) { resources { id name type } } }`,
		VariableValues: map[string]any{
			"id": ids.BlueprintPublicID(bp.ID),
			"o":  "tea-a",
		},
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL blueprint errors: %v", gqlRes.Errors)
	}
	rawGQL, _ := json.Marshal(gqlRes.Data.(map[string]any)["blueprint"].(map[string]any)["resources"])
	var gqlResources []BlueprintResource
	if err := json.Unmarshal(rawGQL, &gqlResources); err != nil {
		t.Fatalf("GraphQL unmarshal: %v", err)
	}
	assertListed("GraphQL", gqlResources)

	// 4. MCP get_blueprint
	cs := blueprintMCPSession(t, svc, ctx)
	mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_blueprint",
		Arguments: map[string]any{
			"workspaceId": "tea-a",
			"blueprintId": ids.BlueprintPublicID(bp.ID),
		},
	})
	if err != nil {
		t.Fatalf("MCP get_blueprint: %v", err)
	}
	if mcpRes.IsError {
		t.Fatalf("MCP get_blueprint error: %s", mcpResultText(mcpRes))
	}
	rawMCP, _ := json.Marshal(mcpRes.StructuredContent)
	var mcpBody struct {
		Resources []BlueprintResource `json:"resources"`
	}
	if err := json.Unmarshal(rawMCP, &mcpBody); err != nil {
		t.Fatalf("MCP unmarshal: %v", err)
	}
	assertListed("MCP", mcpBody.Resources)
}

// w36/m837 t004: create_new Blueprints isolate buildSources with distinct
// suffixes (zero BLUEPRINT_RESOURCE_CONFLICT), and PreviewBlueprint reports
// colliding workspace build sources in matchedResources.
func TestBlueprintCreateNewIsolatesBuildSourcesAndPreviewReportsMatches(t *testing.T) {
	const manifest = `buildSources:
  - name: qa-bs
    image:
      url: docker.io/library/nginx:1.27
services:
  - type: web
    name: qa-web
    plan: free
    buildSource: qa-bs
`
	svc, fs := ownershipService(t)
	svc.GitFetcher = fakeBlueprintFetcher{contents: manifest, sha: strings.Repeat("a", 40)}
	ctx := ownershipCtx()
	branch := "main"
	createNew := store.BlueprintExistingCreateNew

	// Two create_new Blueprints from the same manifest plan and approve cleanly
	// with distinct suffixed build sources and linked services.
	var suffixes []string
	for _, bpName := range []string{"bp-one", "bp-two"} {
		planned, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
			OwnerID:           "tea-a",
			Name:              bpName,
			Source:            RenderBlueprintSource{Repo: "https://github.com/acme/mono", Branch: &branch},
			ExistingResources: &createNew,
		})
		if err != nil {
			t.Fatalf("CreatePlannedBlueprint(%s): %v", bpName, err)
		}
		if planned.PlanningOutcome != PlanningPlanned || planned.Sync == nil {
			t.Fatalf("%s planned = %+v", bpName, planned)
		}
		suffix := fs.blueprints[ids.BlueprintStorageID(planned.Blueprint.ID)].ResourceSuffix
		if suffix == "" {
			t.Fatalf("%s missing resourceSuffix", bpName)
		}
		suffixes = append(suffixes, suffix)
		var sawBS, sawSvc bool
		for _, a := range planned.Sync.Actions {
			if a.Kind == BlueprintResourceBuildSource && a.Name == "qa-bs-"+suffix && a.Operation == BlueprintPlanCreate {
				sawBS = true
			}
			if a.Kind == BlueprintResourceService && a.Name == "qa-web-"+suffix && a.BuildSource == "qa-bs-"+suffix && a.Operation == BlueprintPlanCreate {
				sawSvc = true
			}
		}
		if !sawBS || !sawSvc {
			t.Fatalf("%s plan actions = %+v, want suffixed qa-bs-%s and qa-web-%s", bpName, planned.Sync.Actions, suffix, suffix)
		}
		if _, err := svc.ApproveBlueprint(ctx, planned.Blueprint.ID, "tea-a", planned.Sync.ID, nil); err != nil {
			t.Fatalf("ApproveBlueprint(%s): %v", bpName, err)
		}
	}
	if suffixes[0] == suffixes[1] {
		t.Fatalf("expected distinct suffixes, got %v", suffixes)
	}

	// PreviewBlueprint reports existing workspace build source "qa-bs" in matchedResources.
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a",
		Name:    "qa-bs",
		Image:   &BuildSourceImage{ImageURL: "docker.io/library/nginx:1.27"},
	}); err != nil {
		t.Fatalf("CreateBuildSource: %v", err)
	}
	preview, err := svc.PreviewBlueprint(ctx, "tea-a", "https://github.com/acme/mono", "main", "", "")
	if err != nil {
		t.Fatalf("PreviewBlueprint: %v", err)
	}
	wantMatch := BlueprintResourceRef{Kind: string(BlueprintResourceBuildSource), Name: "qa-bs"}
	if !slices.Contains(preview.MatchedResources, wantMatch) {
		t.Fatalf("preview.MatchedResources = %+v, want %+v", preview.MatchedResources, wantMatch)
	}
}

type buildSourceCeilingStore struct {
	*buildSourceStore
	plan     string
	existing int
}

func (s *buildSourceCeilingStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	return store.Tenant{ID: id, Plan: s.plan}, nil
}

func (s *buildSourceCeilingStore) CountBuildSourcesForTenant(_ context.Context, _ string) (int, error) {
	return s.existing, nil
}

// w36/m837 t004: previewStackCreates and previewBuildSourceCeiling refuse
// manifests exceeding BUILD_SOURCE_LIMIT at validate/plan before any write,
// while still allowing updates to existing build sources at the ceiling.
func TestBlueprintPreviewBuildSourceCeiling(t *testing.T) {
	makeManifest := func(n int) string {
		var b strings.Builder
		b.WriteString("buildSources:\n")
		for i := range n {
			fmt.Fprintf(&b, "  - name: bs-%02d\n    image:\n      url: docker.io/library/nginx:1.27\n", i)
		}
		return b.String()
	}

	// 1. 26 new buildSources on an empty workspace -> BUILD_SOURCE_LIMIT at buildSources[25].
	svc, bsStore, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	ceilingStore := &buildSourceCeilingStore{buildSourceStore: bsStore, plan: store.PlanScale, existing: 0}
	svc.Store = ceilingStore
	v, err := svc.ValidateBlueprint(ctx, "tea-a", makeManifest(26), "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(26): %v", err)
	}
	if v.Valid || len(v.Errors) != 1 || v.Errors[0].Code != BuildSourceLimitCode ||
		v.Errors[0].Path == nil || *v.Errors[0].Path != "buildSources[25]" {
		t.Fatalf("validate(26) = %+v, want single %s at buildSources[25]", v, BuildSourceLimitCode)
	}

	// 2. Workspace at 25/25 + 1 new buildSource -> BUILD_SOURCE_LIMIT at buildSources[0].
	ceilingStore.existing = 25
	vAtCap, err := svc.ValidateBlueprint(ctx, "tea-a", makeManifest(1), "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(1 at cap): %v", err)
	}
	if vAtCap.Valid || len(vAtCap.Errors) != 1 || vAtCap.Errors[0].Code != BuildSourceLimitCode ||
		vAtCap.Errors[0].Path == nil || *vAtCap.Errors[0].Path != "buildSources[0]" {
		t.Fatalf("validate(1 at cap) = %+v, want single %s at buildSources[0]", vAtCap, BuildSourceLimitCode)
	}

	// 3. Workspace at 25/25 updating an existing buildSource -> valid: true.
	ceilingStore.existing = 0
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: makeManifest(1)}); err != nil {
		t.Fatalf("seed bs-00: %v", err)
	}
	ceilingStore.existing = 25
	updated := strings.Replace(makeManifest(1), "nginx:1.27", "nginx:1.28", 1)
	vUpdate, err := svc.ValidateBlueprint(ctx, "tea-a", updated, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(update at cap): %v", err)
	}
	if !vUpdate.Valid {
		t.Fatalf("updating existing buildSource at ceiling should be valid, got %+v", vUpdate.Errors)
	}
}

type staticKeyGrants struct {
	grant core.KeyGrant
}

func (g staticKeyGrants) APIKeyGrant(_ context.Context, _ string) (core.KeyGrant, error) {
	return g.grant, nil
}

// w36/m837 t004: Blueprint apply enforces buildsources.manage and
// buildsources.env.set dynamically across DeployStack, CreateBlueprint,
// SyncBlueprint, and ApproveBlueprint, while keeping service-only Blueprints
// working under scoped keys without build-source grants.
func TestBlueprintApplyScopedKeyEnforcesBuildSourceGrants(t *testing.T) {
	base8 := []string{
		"blueprints:read_write", "services:read_write", "services_env:write",
		"postgres:read_write", "key_value:read_write",
		"env_groups:read_write", "env_group_values:write", "projects:read_write",
	}
	keyCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-bp8", Method: core.MethodOAuth2}),
		"tea-a",
	)
	const (
		serviceOnlyYAML = `services:
  - type: web
    name: plain-web
    runtime: image
    image: {url: docker.io/library/nginx:1.27}
`
		buildSourceNoEnvYAML = `buildSources:
  - name: scoped-bds
    image: {url: docker.io/library/nginx:1.27}
`
		buildSourceWithEnvYAML = `buildSources:
  - name: scoped-bds-env
    git:
      repo: https://github.com/acme/mono
      branch: main
      runtime: docker
      envVars:
        - key: BUILD_SECRET
          value: injected
`
		linkOnlyYAML = `services:
  - type: web
    name: linked-web
    buildSource: existing-bds
`
	)

	assertKeyDenied := func(t *testing.T, label string, err error, wantActions ...core.KeyAction) {
		t.Helper()
		var coded *core.CodedError
		if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("%s: err = %v, want 403 %s", label, err, core.KeyPermissionDeniedCode)
		}
		got, _ := coded.Params["required"].([]string)
		for _, want := range wantActions {
			if !slices.Contains(got, string(want)) {
				t.Errorf("%s: required = %v, want %q", label, got, want)
			}
		}
	}

	// 1. Key with base8 (no build_sources grants):
	//    - service-only Blueprint succeeds;
	//    - buildSources (no env) refused on DeployStack, CreateBlueprint, SyncBlueprint, ApproveBlueprint;
	//    - buildSources (with env) requires both buildsources.manage and buildsources.env.set;
	//    - linking an existing build source requires buildsources.manage.
	svc, _ := ownershipService(t)
	svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries(base8)}
	if _, err := svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: serviceOnlyYAML}); err != nil {
		t.Fatalf("service-only Blueprint with base8 key: %v", err)
	}
	_, err := svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceNoEnvYAML})
	assertKeyDenied(t, "DeployStack(buildSource no env)", err, core.KeyBuildSourcesManage)

	_, err = svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceWithEnvYAML})
	assertKeyDenied(t, "DeployStack(buildSource with env)", err, core.KeyBuildSourcesManage, core.KeyBuildSourcesEnvSet)

	_, err = svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: linkOnlyYAML})
	assertKeyDenied(t, "DeployStack(link only)", err, core.KeyBuildSourcesManage)

	svc.GitFetcher = fakeBlueprintFetcher{contents: buildSourceWithEnvYAML, sha: strings.Repeat("a", 40)}
	_, err = svc.CreateBlueprint(keyCtx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/mono", Branch: "main"})
	assertKeyDenied(t, "CreateBlueprint(buildSource with env)", err, core.KeyBuildSourcesManage, core.KeyBuildSourcesEnvSet)

	// Planned blueprint creation refuses base8 without git:read (w34-routine/066);
	// once created by a human session, ApproveBlueprint still refuses base8 with
	// missing buildsources write grants.
	branch := "main"
	_, err = svc.CreatePlannedBlueprint(keyCtx, RenderCreateBlueprintRequest{
		OwnerID: "tea-a",
		Name:    "scoped-approve-bp",
		Source:  RenderBlueprintSource{Repo: "https://github.com/acme/mono", Branch: &branch},
	})
	assertKeyDenied(t, "CreatePlannedBlueprint(missing git.view)", err, core.KeyGitView)
	humanCtx := core.WithWorkspace(
		core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: core.MethodSession, Human: true}),
		"tea-a",
	)
	planned, err := svc.CreatePlannedBlueprint(humanCtx, RenderCreateBlueprintRequest{
		OwnerID: "tea-a",
		Name:    "scoped-approve-bp",
		Source:  RenderBlueprintSource{Repo: "https://github.com/acme/mono", Branch: &branch},
	})
	if err != nil || planned.Sync == nil {
		t.Fatalf("CreatePlannedBlueprint: %+v, %v", planned, err)
	}
	_, err = svc.ApproveBlueprint(keyCtx, planned.Blueprint.ID, "tea-a", planned.Sync.ID, nil)
	assertKeyDenied(t, "ApproveBlueprint(buildSource with env)", err, core.KeyBuildSourcesManage, core.KeyBuildSourcesEnvSet)

	// An already-active Blueprint (created with service-only YAML) also refuses
	// SyncBlueprint when a new manifest introduces buildSources.
	svc.GitFetcher = fakeBlueprintFetcher{contents: serviceOnlyYAML, sha: strings.Repeat("b", 40)}
	activeBP, err := svc.CreateBlueprint(keyCtx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/active", Branch: "main"})
	if err != nil {
		t.Fatalf("CreateBlueprint(serviceOnly): %v", err)
	}
	_, err = svc.SyncBlueprint(keyCtx, activeBP.ID, "tea-a", buildSourceWithEnvYAML, "", nil)
	assertKeyDenied(t, "SyncBlueprint(buildSource with env)", err, core.KeyBuildSourcesManage, core.KeyBuildSourcesEnvSet)

	// Confirm zero build sources were created by any refused apply.
	var apps appv1alpha1.AppList
	if err := svc.Client.List(keyCtx, &apps); err != nil {
		t.Fatal(err)
	}
	for i := range apps.Items {
		if core.IsBuildSource(&apps.Items[i]) {
			t.Fatalf("refused scoped-key apply created build source %s", core.AppPublicID(&apps.Items[i]))
		}
	}

	// 2. Key with build_sources:read_write (without build_source_env:write):
	//    buildSource without env succeeds; buildSource with env is refused for buildsources.env.set.
	svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries(append(slices.Clone(base8), "build_sources:read_write"))}
	if _, err := svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceNoEnvYAML}); err != nil {
		t.Fatalf("DeployStack(buildSource no env) with build_sources:read_write: %v", err)
	}
	_, err = svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceWithEnvYAML})
	assertKeyDenied(t, "DeployStack(buildSource with env, missing env grant)", err, core.KeyBuildSourcesEnvSet)

	// 3. Key with both build_sources:read_write and build_source_env:write succeeds.
	svc.KeyGrants = staticKeyGrants{grant: core.KeyGrantFromEntries(append(slices.Clone(base8), "build_sources:read_write", "build_source_env:write"))}
	if _, err := svc.DeployStack(keyCtx, DeployRequest{OwnerID: "tea-a", Manifest: buildSourceWithEnvYAML}); err != nil {
		t.Fatalf("DeployStack(buildSource with env) with full grants: %v", err)
	}
}

// w36/m837 t007, w10/m1020: cross-surface agreement across REST, GraphQL,
// and MCP that a service links a git build source in another region and on
// sync:false plan reporting, plus legacy (pre-annotation) renamed
// build-source carrier resolution.
func TestBlueprintBuildSourceCrossSurfaceParityAndLegacyRename(t *testing.T) {
	const crossRegionYAML = `buildSources:
  - name: bds-fr
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      region: frankfurt
services:
  - type: web
    name: web-or
    region: oregon
    buildSource: bds-fr
`
	const syncFalseYAML = `buildSources:
  - name: bds-sf
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      envVars:
        - key: BUILD_SECRET
          sync: false
services:
  - type: web
    name: web-sf
    buildSource: bds-sf
`
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")

	// REST POST /v1/blueprints/validate
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restValidate := func(manifest string) BlueprintValidation {
		t.Helper()
		rec := httptest.NewRecorder()
		body := fmt.Sprintf(`{"ownerId":"tea-a","bexYaml":%q}`, manifest)
		req := httptest.NewRequest(http.MethodPost, "/v1/blueprints/validate", strings.NewReader(body)).WithContext(ctx)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST validate = %d %s", rec.Code, rec.Body.String())
		}
		var out BlueprintValidation
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("REST unmarshal: %v", err)
		}
		return out
	}
	if v := restValidate(crossRegionYAML); !v.Valid || len(v.Errors) != 0 {
		t.Fatalf("REST oregon service on a frankfurt source = %+v, want valid", v)
	}
	if v := restValidate(syncFalseYAML); !v.Valid || v.Plan == nil || !slices.Contains(v.Plan.SyncFalseVars, "BUILD_SECRET") {
		t.Fatalf("REST sync:false = %+v, want BUILD_SECRET in syncFalseVars", v)
	}

	// GraphQL Query.validateBlueprint
	schema := blueprintSchema(t, svc)
	gqlValidate := func(manifest string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: `query($o: String!, $y: String!) {
				validateBlueprint(ownerId: $o, bexYaml: $y) {
					valid
					errors
					plan { syncFalseVars requiredManualEnvVars { serviceType serviceName key } }
				}
			}`,
			VariableValues: map[string]any{"o": "tea-a", "y": manifest},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL validate errors: %v", res.Errors)
		}
		return res.Data.(map[string]any)["validateBlueprint"].(map[string]any)
	}
	if got := gqlValidate(crossRegionYAML); got["valid"] != true {
		t.Fatalf("GraphQL oregon service on a frankfurt source = %+v, want valid=true", got)
	}
	if got := gqlValidate(syncFalseYAML); got["valid"] != true {
		t.Fatalf("GraphQL sync:false = %+v, want valid=true", got)
	} else {
		plan := got["plan"].(map[string]any)
		rawSF, _ := json.Marshal(plan["syncFalseVars"])
		if !strings.Contains(string(rawSF), `"BUILD_SECRET"`) {
			t.Fatalf("GraphQL syncFalseVars = %s, want BUILD_SECRET", rawSF)
		}
		rawReq, _ := json.Marshal(plan["requiredManualEnvVars"])
		if !strings.Contains(string(rawReq), `"buildSource"`) || !strings.Contains(string(rawReq), `"BUILD_SECRET"`) {
			t.Fatalf("GraphQL requiredManualEnvVars = %s, want buildSource/BUILD_SECRET", rawReq)
		}
	}

	// MCP validate_bex_yml
	cs := blueprintMCPSession(t, svc, ctx)
	mcpValidate := func(manifest string) BlueprintValidation {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "validate_bex_yml",
			Arguments: map[string]any{"bexYaml": manifest},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP validate_bex_yml = %v (isError=%v, text=%q)", err, res != nil && res.IsError, mcpResultText(res))
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out BlueprintValidation
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("MCP unmarshal: %v", err)
		}
		return out
	}
	if v := mcpValidate(crossRegionYAML); !v.Valid || len(v.Errors) != 0 {
		t.Fatalf("MCP oregon service on a frankfurt source = %+v, want valid", v)
	}
	if v := mcpValidate(syncFalseYAML); !v.Valid || v.Plan == nil || !slices.Contains(v.Plan.SyncFalseVars, "BUILD_SECRET") {
		t.Fatalf("MCP sync:false = %+v, want BUILD_SECRET in syncFalseVars", v)
	}

	// Legacy carrier (stamped before annotationBlueprintBuildSourceName existed)
	// still resolves under its live display name after an external rename.
	ownSvc, _ := ownershipService(t)
	ownSvc.GitFetcher = fakeBlueprintFetcher{
		contents: "buildSources:\n  - name: legacy-bds\n    image: {url: nginx:1}\n",
		sha:      strings.Repeat("a", 40),
	}
	ownCtx := ownershipCtx()
	bp, err := ownSvc.CreateBlueprint(ownCtx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/legacy", Branch: "main"})
	if err != nil {
		t.Fatalf("CreateBlueprint(legacy): %v", err)
	}
	var apps appv1alpha1.AppList
	if err := ownSvc.Client.List(ownCtx, &apps); err != nil {
		t.Fatal(err)
	}
	var carrier *appv1alpha1.App
	for i := range apps.Items {
		if core.IsBuildSource(&apps.Items[i]) {
			carrier = &apps.Items[i]
		}
	}
	if carrier == nil {
		t.Fatal("missing legacy carrier")
	}
	delete(carrier.Annotations, annotationBlueprintBuildSourceName)
	carrier.Spec.DisplayName = "legacy-bds-renamed"
	if err := ownSvc.Client.Update(ownCtx, carrier); err != nil {
		t.Fatalf("simulate legacy carrier rename: %v", err)
	}
	view, err := ownSvc.GetBlueprintByID(ownCtx, bp.ID, "tea-a")
	if err != nil {
		t.Fatalf("GetBlueprintByID(legacy): %v", err)
	}
	if len(view.Resources) != 1 || view.Resources[0].Name != "legacy-bds-renamed" || view.Resources[0].ID != core.AppPublicID(carrier) {
		t.Fatalf("legacy renamed resources = %+v, want legacy-bds-renamed (%s)", view.Resources, core.AppPublicID(carrier))
	}
}

// w36/m952 t002 (w34-routine/307): an existing build source's plan probed its
// literal build variables alone, while its apply also resolves fromDatabase
// and Key Value references onto the carrier, links its fromGroup groups and
// seeds its generateValue and sync: false keys. Each of those plans an update
// of git.envVars now, which the apply then writes, so the same file afterwards
// plans no change.
func TestBlueprintBuildSourcePlanListsTheEnvWritesItsApplyMakes(t *testing.T) {
	const base = `envVarGroups:
  - name: shared
    envVars: [{key: FLAG, value: "1"}]
databases:
  - name: db
    plan: free
services:
  - type: keyvalue
    name: cache
    plan: free
    ipAllowList: []
buildSources:
  - name: mono
    git:
      repo: https://github.com/acme/mono
      runtime: docker
      envVars:
        - {key: NODE_ENV, value: production}`
	with := func(entries ...string) string {
		out := base
		for _, e := range entries {
			out += "\n        - " + e
		}
		return out + "\n"
	}
	cases := []struct{ name, planned, message string }{
		{name: "adds fromDatabase", planned: with("{key: DATABASE_URL, fromDatabase: {name: db, property: connectionString}}")},
		{name: "adds a Key Value reference", planned: with("{key: CACHE_URL, fromService: {name: cache, type: keyvalue, property: connectionString}}")},
		{name: "adds fromDatabase to a database the sync creates", planned: strings.Replace(with("{key: DATABASE_URL, fromDatabase: {name: fresh, property: connectionString}}"), "databases:\n", "databases:\n  - name: fresh\n    plan: basic-256mb\n", 1)},
		{name: "links an env group", planned: with("{fromGroup: shared}"), message: "adds environment group shared"},
		{name: "mints a generateValue key", planned: with("{key: TOKEN, generateValue: true}"), message: "creates environment variable TOKEN"},
		{name: "seeds a sync: false value", planned: with("{key: SEEDED, value: once, sync: false}"), message: "creates environment variable SEEDED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, ctx := newBuildSourceService(t)
			groups, seeder := newFakeEnvGroups(), &fakeSeeder{}
			svc.EnvGroups, svc.EnvGroupWritesOwed, svc.EnvSeeder, svc.EnvNames = groups, groups.writesOwed, seeder, seeder
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: with()}); err != nil {
				t.Fatalf("first apply: %v", err)
			}
			mono := func() BlueprintPlanAction {
				t.Helper()
				v, err := svc.ValidateBlueprint(ctx, "tea-a", tc.planned, "")
				if err != nil || !v.Valid || v.Plan == nil {
					t.Fatalf("validate = %+v, %v", v, err)
				}
				return planAction(t, v.Plan.Actions, "mono")
			}
			if a := mono(); a.Operation != BlueprintPlanUpdate || len(a.ChangedFields) != 1 || a.ChangedFields[0].Path != "git.envVars" || a.Message != tc.message {
				t.Fatalf("build source plan = %+v, want an update of git.envVars saying %q", a, tc.message)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: tc.planned}); err != nil {
				t.Fatalf("apply: %v", err)
			}
			if a := mono(); a.Operation != BlueprintPlanNoop || len(a.ChangedFields) != 0 || a.Message != "" {
				t.Fatalf("re-plan of the applied file = %+v, want no change", a)
			}
		})
	}
}
