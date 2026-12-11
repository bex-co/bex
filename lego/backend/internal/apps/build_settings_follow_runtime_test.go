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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m972: a service stores only the build and start settings its runtime
// reads. Only a native build runs a build command (the operator's
// BuilderNative), a static site takes no Docker settings whatever it builds
// with, and Render's MCP create tools never send the other runtime's
// arguments.

const buildCommandNotRun = "buildCommand only applies to a native runtime; a Dockerfile or buildpack build runs no build command"

// settingsSurface writes one setting on service "web" through one transport
// and reports the refusal text, or "" when it was accepted.
type settingsSurface struct {
	name  string
	write func(t *testing.T, svc *Service, field, value string) string
}

// restPatchField sends field inside envSpecificDetails, as Render's CLI and
// API clients do.
func restPatchField(t *testing.T, svc *Service, field, value string) string {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	body, _ := json.Marshal(map[string]any{"serviceDetails": map[string]any{"envSpecificDetails": map[string]any{field: value}}})
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web", strings.NewReader(string(body))))
	if rec.Code == http.StatusOK {
		return ""
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("REST PATCH %s => %d, want 200 or 400: %s", field, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// gqlSetters are the scalar GraphQL mutations for each field.
var gqlSetters = map[string]string{
	"buildCommand":   `mutation($v: String!) { setBuildCommand(id: "web", command: $v) { id } }`,
	"dockerContext":  `mutation($v: String!) { setDockerContext(id: "web", dockerContext: $v) { id } }`,
	"dockerfilePath": `mutation($v: String!) { setDockerfilePath(id: "web", dockerfilePath: $v) { id } }`,
}

func gqlSetField(t *testing.T, svc *Service, field, value string) string {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: gqlSchema(t, svc), Context: context.Background(),
		RequestString: gqlSetters[field], VariableValues: map[string]any{"v": value}})
	if len(res.Errors) == 0 {
		return ""
	}
	return res.Errors[0].Message
}

func mcpUpdateField(t *testing.T, svc *Service, field, value string) string {
	t.Helper()
	isErr, msg := dockerArgsMCP(t, svc)("update_service", map[string]any{"serviceId": "web", field: value})
	if !isErr {
		return ""
	}
	return msg
}

var settingsSurfaces = []settingsSurface{
	{"REST PATCH", restPatchField},
	{"GraphQL", gqlSetField},
	{"MCP update_service", mcpUpdateField},
}

// Every update surface refuses a build command on a service whose build runs
// none, with one sentence, and stores nothing; a clear is still accepted.
func TestABuildCommandIsRefusedWhereNoBuildRunsIt(t *testing.T) {
	ctx := context.Background()
	repo := "https://github.com/acme/app"
	for _, base := range []CreateRequest{
		{Name: "web", Repo: repo, Runtime: "docker"},
		{Name: "web", Repo: repo, Builder: "dockerfile"},
		{Name: "web", Repo: repo},
		{Name: "web", Repo: repo, Builder: "buildpack"},
		{Name: "web", Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *", Plan: "starter", Repo: repo, Runtime: "docker"},
	} {
		build := base.Runtime + base.Builder + "/" + base.Type
		for _, surface := range settingsSurfaces {
			t.Run(build+"/"+surface.name, func(t *testing.T) {
				svc, cl := newService(nil)
				if _, err := svc.Create(ctx, base); err != nil {
					t.Fatalf("create: %v", err)
				}
				before := getApp(t, cl, "web").Spec
				if msg := surface.write(t, svc, "buildCommand", "make"); !strings.Contains(msg, buildCommandNotRun) {
					t.Fatalf("buildCommand make => %q, want the refusal %q", msg, buildCommandNotRun)
				}
				if after := getApp(t, cl, "web").Spec; after.BuildCommand != "" || after.RestartedAt != before.RestartedAt {
					t.Fatalf("a refused build command was stored: %+v", after)
				}
				// A buildpack service's REST read names no Render runtime, a
				// divergence rendertest records for retrieve-service only, so
				// its clear is checked on the other surfaces.
				if base.Builder == buildBuildpack && surface.name == "REST PATCH" {
					return
				}
				if msg := surface.write(t, svc, "buildCommand", ""); msg != "" {
					t.Fatalf("clearing the build command => %q, want it accepted", msg)
				}
			})
		}
	}

	// A native build runs its build command, on every surface.
	for _, surface := range settingsSurfaces {
		svc, cl := newService(nil)
		if _, err := svc.Create(ctx, CreateRequest{Name: "web", Repo: repo, Runtime: "node", StartCommand: "npm start"}); err != nil {
			t.Fatal(err)
		}
		if msg := surface.write(t, svc, "buildCommand", "npm ci"); msg != "" {
			t.Fatalf("%s: a native build command => %q, want it stored", surface.name, msg)
		}
		if got := getApp(t, cl, "web").Spec.BuildCommand; got != "npm ci" {
			t.Fatalf("%s: native buildCommand = %q, want npm ci", surface.name, got)
		}
	}
}

// A PATCH that changes the runtime judges the build command against the
// runtime it moves to, whichever order the fields arrive in.
func TestAPatchJudgesTheBuildCommandAgainstItsNewRuntime(t *testing.T) {
	ctx := context.Background()
	repo := "https://github.com/acme/app"
	patch := func(t *testing.T, svc *Service, body string) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web", strings.NewReader(body)))
		return rec
	}

	svc, cl := newService(nil)
	if _, err := svc.Create(ctx, CreateRequest{Name: "web", Repo: repo, Runtime: "node", BuildCommand: "npm ci", StartCommand: "npm start"}); err != nil {
		t.Fatal(err)
	}
	rec := patch(t, svc, `{"serviceDetails":{"runtime":"docker","envSpecificDetails":{"buildCommand":"make"}}}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), buildCommandNotRun) {
		t.Fatalf("node → docker with a build command => %d %s, want the 400", rec.Code, rec.Body)
	}
	if spec := getApp(t, cl, "web").Spec; spec.Runtime != "node" || spec.BuildCommand != "npm ci" {
		t.Fatalf("the refused PATCH wrote: %+v", spec)
	}

	svc, cl = newService(nil)
	if _, err := svc.Create(ctx, CreateRequest{Name: "web", Repo: repo, Runtime: "docker"}); err != nil {
		t.Fatal(err)
	}
	rec = patch(t, svc, `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("docker → node with its commands => %d %s, want 200", rec.Code, rec.Body)
	}
	if spec := getApp(t, cl, "web").Spec; spec.Runtime != "node" || spec.BuildCommand != "npm ci" || spec.StartCommand != "npm start" {
		t.Fatalf("docker → node stored %+v", spec)
	}
}

// A static site refuses a Docker context and a Dockerfile path on every
// surface, with or without a build, and still exports as a Blueprint on
// every surface afterwards.
func TestAStaticSiteRefusesDockerSettingsAndStillExports(t *testing.T) {
	ctx := context.Background()
	for _, base := range []CreateRequest{
		{Name: "web", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site", PublishPath: "."},
		{Name: "web", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site", PublishPath: "dist", BuildCommand: "npm run build"},
	} {
		for _, surface := range settingsSurfaces {
			t.Run(surface.name+"/build "+base.BuildCommand, func(t *testing.T) {
				svc, cl := newService(nil)
				if _, err := svc.Create(ctx, base); err != nil {
					t.Fatalf("create: %v", err)
				}
				for field, setting := range map[string]string{"dockerContext": "docker context", "dockerfilePath": "dockerfile path"} {
					want := setting + " is not applicable to a static_site"
					if msg := surface.write(t, svc, field, "sub"); !strings.Contains(msg, want) {
						t.Fatalf("%s => %q, want the refusal %q", field, msg, want)
					}
				}
				if spec := getApp(t, cl, "web").Spec; spec.DockerContext != "" || spec.DockerfilePath != "" {
					t.Fatalf("a refused Docker setting was stored: %+v", spec)
				}
				generateOnEverySurface(t, svc, "web")
			})
		}
	}

	// A Dockerfile build still takes both.
	svc, cl := newService(nil, dockerRepoApp("web"))
	for _, field := range []string{"dockerContext", "dockerfilePath"} {
		if msg := mcpUpdateField(t, svc, field, "sub"); msg != "" {
			t.Fatalf("Docker service %s => %q, want it stored", field, msg)
		}
	}
	if spec := getApp(t, cl, "web").Spec; spec.DockerContext != "sub" || spec.DockerfilePath != "sub" {
		t.Fatalf("Docker service settings = %+v", spec)
	}
}

// A static site that stored Docker settings before w33/m972 refused them
// exports without them: render.yaml's static entry has no Docker fields.
func TestALegacyStaticSiteDockerSettingExports(t *testing.T) {
	ctx := context.Background()
	svc, cl := newService(nil)
	if _, err := svc.Create(ctx, CreateRequest{Name: "web", Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/acme/site", PublishPath: "."}); err != nil {
		t.Fatal(err)
	}
	app := getApp(t, cl, "web")
	app.Spec.DockerfilePath, app.Spec.DockerContext = "Dockerfile.site", "site" // as an older update could store them
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	manifest := generateOnEverySurface(t, svc, "web")
	if strings.Contains(manifest, "dockerfilePath") || strings.Contains(manifest, "dockerContext") {
		t.Fatalf("a static site exported Docker settings:\n%s", manifest)
	}
}

// generateOnEverySurface exports id through REST, GraphQL and MCP, requires
// the same valid manifest from each, and returns it.
func generateOnEverySurface(t *testing.T, svc *Service, id string) string {
	t.Helper()
	ctx := context.Background()
	want, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{id}})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	if v, err := svc.ValidateBlueprint(ctx, "", want.Manifest, ""); err != nil || !v.Valid {
		t.Fatalf("the export does not validate: %+v %v\n%s", v, err, want.Manifest)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/generate", strings.NewReader(`{"serviceIds":["`+id+`"]}`)))
	var restOut GenerateBlueprintResult
	if err := json.Unmarshal(rec.Body.Bytes(), &restOut); rec.Code != http.StatusOK || err != nil || restOut.Manifest != want.Manifest {
		t.Fatalf("REST generate => %d (err %v): %s", rec.Code, err, rec.Body)
	}

	res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString:  `query($ids: [String]) { generateBlueprint(serviceIds: $ids) { manifest } }`,
		VariableValues: map[string]any{"ids": []any{id}}})
	if len(res.Errors) > 0 || res.Data.(map[string]any)["generateBlueprint"].(map[string]any)["manifest"] != want.Manifest {
		t.Fatalf("GraphQL generate: errors %v", res.Errors)
	}

	isErr, msg := dockerArgsMCP(t, svc)("generate_blueprint", map[string]any{"serviceIds": []string{id}})
	if isErr || !strings.Contains(msg, `"manifest"`) {
		t.Fatalf("MCP generate_blueprint => isError=%v %s", isErr, msg)
	}
	return want.Manifest
}

// storedCommands are the build and start settings a create stores.
type storedCommands struct{ build, start, command, dockerfilePath, dockerContext string }

// MCP create_web_service and create_cron_job read the other runtime's
// arguments as Render's tool does: runtime docker never stores a build
// command or turns startCommand into the Docker Command, and a native runtime
// stores none of the Docker arguments (render-mcp-server@11c519d
// validatedWebServiceRuntimeDetails).
func TestMCPCreateReadsOnlyItsRuntimesArguments(t *testing.T) {
	repo := "https://github.com/acme/app"
	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       storedCommands
	}{
		{"docker web with native commands", "create_web_service",
			map[string]any{"runtime": "docker", "buildCommand": "npm ci", "startCommand": "npm start"},
			storedCommands{}},
		{"docker web with dockerCommand beside startCommand", "create_web_service",
			map[string]any{"runtime": "docker", "dockerCommand": "bin/server", "startCommand": "npm start"},
			storedCommands{start: "bin/server"}},
		{"docker cron with native commands", "create_cron_job",
			map[string]any{"runtime": "docker", "schedule": "0 * * * *", "buildCommand": "npm ci", "startCommand": "node job.js"},
			storedCommands{}},
		{"docker cron keeps bex's command", "create_cron_job",
			map[string]any{"runtime": "docker", "schedule": "0 * * * *", "startCommand": "node job.js", "command": "bin/job"},
			storedCommands{command: "bin/job"}},
		{"native web with Docker arguments", "create_web_service",
			map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start",
				"dockerfilePath": "Dockerfile.prod", "dockerContext": "sub", "dockerCommand": "bin/server"},
			storedCommands{build: "npm ci", start: "npm start"}},
		{"native cron with Docker arguments", "create_cron_job",
			map[string]any{"runtime": "python", "schedule": "0 * * * *", "buildCommand": "pip install -r requirements.txt", "startCommand": "python job.py",
				"dockerfilePath": "Dockerfile.prod", "dockerContext": "sub", "dockerCommand": "bin/job"},
			storedCommands{build: "pip install -r requirements.txt", start: "python job.py"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{"name": "svc", "repo": repo}
			for k, v := range tc.args {
				args[k] = v
			}
			svc, cl := newService(nil)
			call := dockerArgsMCP(t, svc)
			args["dryRun"] = true
			if isErr, msg := call(tc.tool, args); isErr {
				t.Fatalf("dry run refused a call Render's tool accepts: %s", msg)
			}
			if n := countApps(t, cl); n != 0 {
				t.Fatalf("the dry run wrote %d App(s)", n)
			}
			delete(args, "dryRun")
			if isErr, msg := call(tc.tool, args); isErr {
				t.Fatalf("refused a call Render's tool accepts: %s", msg)
			}
			spec := getApp(t, cl, "svc").Spec
			got := storedCommands{build: spec.BuildCommand, start: spec.StartCommand, command: spec.Command,
				dockerfilePath: spec.DockerfilePath, dockerContext: spec.DockerContext}
			if got != tc.want {
				t.Fatalf("stored %+v, want %+v", got, tc.want)
			}
		})
	}

	// bex's runtime image keeps reading startCommand as the image's command.
	svc, cl := newService(nil)
	if isErr, msg := dockerArgsMCP(t, svc)("create_web_service", map[string]any{
		"name": "img", "runtime": "image", "image": "nginx:1.27", "startCommand": "nginx -g 'daemon off;'",
	}); isErr {
		t.Fatalf("image create refused: %s", msg)
	}
	if got := getApp(t, cl, "img").Spec.StartCommand; got != "nginx -g 'daemon off;'" {
		t.Fatalf("image startCommand = %q, want the image's command", got)
	}
}

// A build source stores a build command only for a native runtime: create and
// update refuse one beside docker, and a switch to docker drops the one its
// native build ran, as a service's runtime change does.
func TestABuildSourceStoresABuildCommandOnlyForANativeRuntime(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	docker := CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Git: &BuildSourceGit{
		RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker", BuildCommand: "make",
	}}
	if _, err := svc.CreateBuildSource(ctx, docker); err == nil || !strings.Contains(err.Error(), buildCommandNotRun) {
		t.Fatalf("docker build source with a build command = %v, want the refusal", err)
	}

	native, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	toDocker := "docker"
	switched, err := svc.UpdateBuildSource(ctx, native.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{Runtime: &toDocker}})
	if err != nil {
		t.Fatalf("switch to docker: %v", err)
	}
	if switched.Git.BuildCommand != "" {
		t.Fatalf("a Docker build source kept the native build command %q", switched.Git.BuildCommand)
	}
	build := "make"
	if _, err := svc.UpdateBuildSource(ctx, native.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{BuildCommand: &build}}); err == nil ||
		!strings.Contains(err.Error(), buildCommandNotRun) {
		t.Fatalf("build command on a Docker build source = %v, want the refusal", err)
	}
	if got, err := svc.GetBuildSource(ctx, native.ID); err != nil || got.Git.BuildCommand != "" {
		t.Fatalf("after the refusal: %+v %v", got.Git, err)
	}
}
