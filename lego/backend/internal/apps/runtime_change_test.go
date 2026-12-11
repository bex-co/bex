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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func nodeApp() *appv1alpha1.App {
	a := sampleApp("web")
	a.Spec.Image = ""
	a.Spec.Repo, a.Spec.Branch = "https://github.com/acme/web", "main"
	a.Spec.Runtime, a.Spec.Builder = "node", "native"
	a.Spec.BuildCommand, a.Spec.StartCommand = "npm ci", "npm start"
	return a
}

// Render lets PATCH serviceDetails.runtime move a service between runtimes
// (w5/m152); bex rebuilds it with the builder the new runtime selects.
func TestRESTRuntimeChangeRebuildsWithTheRuntimesBuilder(t *testing.T) {
	for _, tc := range []struct{ runtime, builder string }{
		{"python", "native"},
		{"docker", "dockerfile"},
	} {
		t.Run(tc.runtime, func(t *testing.T) {
			svc, cl := newService(nil, nodeApp())
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodPatch, "/v1/services/web", `{"serviceDetails":{"runtime":"`+tc.runtime+`"}}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH runtime => %d: %s", rec.Code, rec.Body)
			}
			a := getApp(t, cl, "web")
			if a.Spec.Runtime != tc.runtime || a.Spec.Builder != tc.builder || a.Spec.RestartedAt == "" {
				t.Fatalf("spec = runtime %q builder %q restartedAt %q, want %s/%s and a rebuild", a.Spec.Runtime, a.Spec.Builder, a.Spec.RestartedAt, tc.runtime, tc.builder)
			}
		})
	}
}

func TestRESTRuntimeChangeRefusesWhatCreateRefuses(t *testing.T) {
	docker := nodeApp()
	docker.Spec.Runtime, docker.Spec.Builder, docker.Spec.BuildCommand, docker.Spec.StartCommand = "docker", "dockerfile", "", ""
	image := sampleApp("web")
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		body string
		want string
	}{
		{"docker to node without commands", docker, `{"serviceDetails":{"runtime":"node"}}`, "requires startCommand"},
		{"an image service to docker", image, `{"serviceDetails":{"runtime":"docker"}}`, "requires repo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(nil, tc.app)
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodPatch, "/v1/services/web", tc.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("PATCH => %d %s, want a 400 saying %q", rec.Code, rec.Body, tc.want)
			}
		})
	}
	// The same move succeeds when the PATCH carries the commands.
	svc, cl := newService(nil, docker.DeepCopy())
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := restDo(t, mux, http.MethodPatch, "/v1/services/web",
		`{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`)
	if rec.Code != http.StatusOK || getApp(t, cl, "web").Spec.Runtime != "node" {
		t.Fatalf("docker to node with commands => %d %s", rec.Code, rec.Body)
	}
}

// w33/m973 t001: a service switched from docker to a native runtime keeps no
// Docker settings, as a Blueprint sync already leaves none
// (TestBlueprintSyncOffADockerfileBuildClearsItsSettings) and as Render's read
// model, a oneOf of Docker and native details, cannot show them.

// dockerAppWithSettings is a Dockerfile service with a custom Dockerfile path
// and build context, and a Docker Command a native runtime can start with.
func dockerAppWithSettings() *appv1alpha1.App {
	a := nodeApp()
	a.Spec.Runtime, a.Spec.Builder, a.Spec.BuildCommand = "docker", "dockerfile", ""
	a.Spec.DockerfilePath, a.Spec.DockerContext = "examples/hello/Dockerfile", "examples/hello"
	return a
}

// runtimeSwitches moves service "web" to node through one surface and reports
// the refusal, or "" when the switch was accepted.
var runtimeSwitches = []struct {
	name string
	run  func(t *testing.T, svc *Service) string
}{
	{"REST PATCH", func(t *testing.T, svc *Service) string {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := restDo(t, mux, http.MethodPatch, "/v1/services/web",
			`{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`)
		if rec.Code != http.StatusOK {
			return rec.Body.String()
		}
		return ""
	}},
	{"GraphQL setRuntime", func(t *testing.T, svc *Service) string {
		res := execGQL(t, gqlSchema(t, svc), `mutation { setRuntime(id: "web", runtime: "node") { id } }`, nil)
		if len(res.Errors) > 0 {
			return res.Errors[0].Message
		}
		return ""
	}},
	{"GraphQL setRuntime with commands", func(t *testing.T, svc *Service) string {
		return gqlSetRuntime(t, svc, map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"})
	}},
	{"MCP update_service", func(t *testing.T, svc *Service) string {
		isErr, msg := dockerArgsMCP(t, svc)("update_service", map[string]any{
			"serviceId": "web", "runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start",
		})
		if isErr {
			return msg
		}
		return ""
	}},
}

func TestARuntimeSwitchOffDockerDropsItsDockerSettings(t *testing.T) {
	for _, surface := range runtimeSwitches {
		t.Run(surface.name, func(t *testing.T) {
			svc, cl := newService(nil, dockerAppWithSettings())
			if msg := surface.run(t, svc); msg != "" {
				t.Fatalf("docker to node => %s", msg)
			}
			spec := getApp(t, cl, "web").Spec
			if spec.Runtime != "node" || spec.DockerfilePath != "" || spec.DockerContext != "" {
				t.Fatalf("after the switch: runtime %q, dockerfilePath %q, dockerContext %q; want node with no Docker settings",
					spec.Runtime, spec.DockerfilePath, spec.DockerContext)
			}
			res := execGQL(t, gqlSchema(t, svc), `{ service(id: "web") { dockerfilePath dockerContext } }`, nil)
			if len(res.Errors) > 0 {
				t.Fatal(res.Errors)
			}
			read := res.Data.(map[string]any)["service"].(map[string]any)
			for _, field := range []string{"dockerfilePath", "dockerContext"} {
				if v := read[field]; v != nil && v != "" {
					t.Errorf("GraphQL service reads %s %v on a node service", field, v)
				}
			}

			// A switch back starts from Render's defaults, not the old paths.
			if d := patchToDocker(t, svc, "?dryRun=true"); d["dockerfilePath"] != "./Dockerfile" || d["dockerContext"] != "." {
				t.Fatalf("switch back reads dockerfilePath %v, dockerContext %v; want ./Dockerfile and .", d["dockerfilePath"], d["dockerContext"])
			}
		})
	}
}

// A PATCH that switches docker to a native runtime and clears the Docker
// settings in the same body is accepted: an empty value is a clear, never a
// Docker-only setting. A non-empty one beside the native runtime is still
// refused, and the refusal writes nothing.
func TestARuntimeSwitchOffDockerTakesAClearInTheSamePatch(t *testing.T) {
	for _, tc := range []struct {
		name, extra, want string
	}{
		{"both cleared", `"dockerfilePath":"","dockerContext":""`, ""},
		{"path cleared", `"dockerfilePath":""`, ""},
		{"context cleared", `"dockerContext":""`, ""},
		{"a path kept", `"dockerfilePath":"Dockerfile"`, "dockerfile path only applies to a Dockerfile-built service"},
		{"a context kept", `"dockerContext":"examples"`, "docker context only applies to a Dockerfile-built service"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, dryRun := range []string{"?dryRun=true", ""} {
				svc, cl := newService(nil, dockerAppWithSettings())
				mux := http.NewServeMux()
				svc.RegisterREST(mux)
				rec := restDo(t, mux, http.MethodPatch, "/v1/services/web"+dryRun,
					`{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start",`+tc.extra+`}}}`)
				spec := getApp(t, cl, "web").Spec
				if tc.want != "" {
					if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
						t.Fatalf("PATCH%s => %d %s, want a 400 saying %q", dryRun, rec.Code, rec.Body, tc.want)
					}
					if spec.Runtime != "docker" || spec.DockerfilePath != "examples/hello/Dockerfile" {
						t.Fatalf("a refused PATCH%s wrote %+v", dryRun, spec)
					}
					continue
				}
				if rec.Code != http.StatusOK {
					t.Fatalf("PATCH%s => %d %s, want 200", dryRun, rec.Code, rec.Body)
				}
				if dryRun == "" && (spec.Runtime != "node" || spec.DockerfilePath != "" || spec.DockerContext != "") {
					t.Fatalf("after the switch: %+v", spec)
				}
			}
		})
	}
}

// The other direction is unchanged: native to docker drops the native
// commands and reads Render's Docker defaults.
func TestARuntimeSwitchToDockerReadsTheDefaults(t *testing.T) {
	svc, cl := newService(nil, nodeApp())
	if d := patchToDocker(t, svc, ""); d["dockerfilePath"] != "./Dockerfile" || d["dockerContext"] != "." || d["dockerCommand"] != "" {
		t.Fatalf("docker read = %v, want ./Dockerfile, . and no Docker Command", d)
	}
	if spec := getApp(t, cl, "web").Spec; spec.BuildCommand != "" || spec.StartCommand != "" {
		t.Fatalf("docker kept native commands: build %q start %q", spec.BuildCommand, spec.StartCommand)
	}
}

// patchToDocker PATCHes service "web" to runtime docker, with query appended
// to the path, and returns the answer's envSpecificDetails.
func patchToDocker(t *testing.T, svc *Service, query string) map[string]any {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := restDo(t, mux, http.MethodPatch, "/v1/services/web"+query, `{"serviceDetails":{"runtime":"docker"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH runtime docker%s => %d %s", query, rec.Code, rec.Body)
	}
	var read struct {
		ServiceDetails struct {
			EnvSpecificDetails map[string]any `json:"envSpecificDetails"`
		} `json:"serviceDetails"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil {
		t.Fatal(err)
	}
	return read.ServiceDetails.EnvSpecificDetails
}

// w33/028: Render's runtime change asks for the build and start commands
// unless the new runtime is Docker (native-runtimes, "Changing a service's
// runtime"), and GraphQL setRuntime takes them in the same write.

// dockerAppWithoutCommand is a Dockerfile service with no Docker Command, the
// one a runtime change alone cannot move to a native runtime: it has no start
// command to start with, and as a Docker service it refuses a build command.
func dockerAppWithoutCommand() *appv1alpha1.App {
	a := nodeApp()
	a.Spec.Runtime, a.Spec.Builder, a.Spec.BuildCommand, a.Spec.StartCommand = "docker", "dockerfile", "", ""
	return a
}

// gqlSetRuntime runs setRuntime on service "web" with args and returns the
// first error's message, or "" when it was accepted.
func gqlSetRuntime(t *testing.T, svc *Service, args map[string]any) string {
	t.Helper()
	res := execGQL(t, gqlSchema(t, svc), `mutation($runtime: String!, $buildCommand: String, $startCommand: String) {
		setRuntime(id: "web", runtime: $runtime, buildCommand: $buildCommand, startCommand: $startCommand) { id }
	}`, args)
	if len(res.Errors) > 0 {
		return res.Errors[0].Message
	}
	return ""
}

func TestGraphQLSetRuntimeMovesADockerServiceWithNoCommandToNode(t *testing.T) {
	svc, cl := newService(nil, dockerAppWithoutCommand())
	if msg := gqlSetRuntime(t, svc, map[string]any{"runtime": "node"}); !strings.Contains(msg, "requires startCommand") {
		t.Fatalf("setRuntime(node) alone => %q, want a refusal asking for startCommand", msg)
	}
	res := execGQL(t, gqlSchema(t, svc), `mutation {
		setRuntime(id: "web", runtime: "node", buildCommand: "npm ci", startCommand: "npm start") {
			runtime builder buildCommand startCommand dockerfilePath dockerContext
		}
	}`, nil)
	if len(res.Errors) > 0 {
		t.Fatalf("setRuntime(node) with commands: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["setRuntime"].(map[string]any)
	want := map[string]any{"runtime": "node", "builder": "native", "buildCommand": "npm ci", "startCommand": "npm start"}
	for field, v := range want {
		if got[field] != v {
			t.Errorf("answer's %s = %v, want %v", field, got[field], v)
		}
	}
	spec := getApp(t, cl, "web").Spec
	if spec.Runtime != "node" || spec.Builder != "native" || spec.BuildCommand != "npm ci" || spec.StartCommand != "npm start" {
		t.Fatalf("stored runtime %q builder %q build %q start %q, want node/native with both commands",
			spec.Runtime, spec.Builder, spec.BuildCommand, spec.StartCommand)
	}
	if spec.RestartedAt == "" {
		t.Fatal("the switch did not rebuild the service")
	}
}

// setRuntime judges its commands as REST PATCH judges the same three fields:
// each case is accepted on both surfaces with the same stored build settings,
// or refused on both with the same sentence, the refusal writing nothing.
func TestGraphQLSetRuntimeJudgesItsCommandsAsRESTPatchDoes(t *testing.T) {
	cron := func(a *appv1alpha1.App) *appv1alpha1.App {
		a.Spec.Type, a.Spec.Schedule, a.Spec.Command = appv1alpha1.TypeCronJob, "*/5 * * * *", "./job"
		return a
	}
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		gql  map[string]any
		rest string // serviceDetails
		want string // the refusal, "" when accepted
	}{
		{"docker with no command to node", dockerAppWithoutCommand(),
			map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"},
			`{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}`, ""},
		{"a blank start command", dockerAppWithoutCommand(),
			map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "  "},
			`{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"  "}}`, "requires startCommand"},
		{"node to python", nodeApp(),
			map[string]any{"runtime": "python", "buildCommand": "pip install -r requirements.txt", "startCommand": "gunicorn app:app"},
			`{"runtime":"python","envSpecificDetails":{"buildCommand":"pip install -r requirements.txt","startCommand":"gunicorn app:app"}}`, ""},
		{"node to docker with a Docker Command", nodeApp(),
			map[string]any{"runtime": "docker", "startCommand": "./serve"},
			`{"runtime":"docker","envSpecificDetails":{"dockerCommand":"./serve"}}`, ""},
		{"a build command beside docker", nodeApp(),
			map[string]any{"runtime": "docker", "buildCommand": "make"},
			`{"runtime":"docker","envSpecificDetails":{"buildCommand":"make"}}`, "buildCommand only applies to a native runtime"},
		{"a docker cron to node", cron(dockerAppWithoutCommand()),
			map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "node job.js"},
			`{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"node job.js"}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restSvc, restCl := newService(nil, tc.app.DeepCopy())
			mux := http.NewServeMux()
			restSvc.RegisterREST(mux)
			rec := restDo(t, mux, http.MethodPatch, "/v1/services/web", `{"serviceDetails":`+tc.rest+`}`)
			gqlSvc, gqlCl := newService(nil, tc.app.DeepCopy())
			msg := gqlSetRuntime(t, gqlSvc, tc.gql)

			if tc.want != "" {
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
					t.Fatalf("REST PATCH => %d %s, want a 400 saying %q", rec.Code, rec.Body, tc.want)
				}
				if !strings.Contains(msg, tc.want) {
					t.Fatalf("setRuntime => %q, want a refusal saying %q", msg, tc.want)
				}
				if got := getApp(t, gqlCl, "web").Spec; !buildSettingsEqual(got, tc.app.Spec) || got.RestartedAt != "" {
					t.Fatalf("a refused setRuntime wrote %+v", got)
				}
				return
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("REST PATCH => %d %s, want 200", rec.Code, rec.Body)
			}
			if msg != "" {
				t.Fatalf("setRuntime => %q, want it accepted as REST PATCH was", msg)
			}
			rest, gql := getApp(t, restCl, "web").Spec, getApp(t, gqlCl, "web").Spec
			if !buildSettingsEqual(rest, gql) {
				t.Fatalf("setRuntime stored %+v, REST PATCH %+v", gql, rest)
			}
			if gql.RestartedAt == "" {
				t.Fatal("the accepted change did not rebuild the service")
			}
		})
	}
}

// buildSettingsEqual compares the settings a runtime change and its commands
// write.
func buildSettingsEqual(a, b appv1alpha1.AppSpec) bool {
	return a.Runtime == b.Runtime && a.Builder == b.Builder && a.BuildCommand == b.BuildCommand &&
		a.StartCommand == b.StartCommand && a.Command == b.Command &&
		a.DockerfilePath == b.DockerfilePath && a.DockerContext == b.DockerContext
}

// The change with commands records what REST PATCH records for the same
// fields, the commands and the runtime, and a refusal records neither.
func TestGraphQLSetRuntimeWithCommandsRecordsBothSettings(t *testing.T) {
	sink := &captureAuditSink{}
	svc, _ := newService(nil, dockerAppWithoutCommand())
	svc.Audit = sink
	if msg := gqlSetRuntime(t, svc, map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": " "}); msg == "" {
		t.Fatal("a blank start command was accepted")
	}
	if n, m := sink.countVerb(core.AuditVerbSetCommands), sink.countVerb(core.AuditVerbSetRuntime); n+m != 0 {
		t.Fatalf("a refusal recorded %d command and %d runtime rows, want none", n, m)
	}
	if msg := gqlSetRuntime(t, svc, map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"}); msg != "" {
		t.Fatalf("setRuntime with commands => %q", msg)
	}
	if n, m := sink.countVerb(core.AuditVerbSetCommands), sink.countVerb(core.AuditVerbSetRuntime); n != 1 || m != 1 {
		t.Fatalf("recorded %d command and %d runtime rows, want one of each", n, m)
	}
	// The same change again changes nothing and records nothing.
	if msg := gqlSetRuntime(t, svc, map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"}); msg != "" {
		t.Fatalf("a repeated setRuntime => %q", msg)
	}
	if n := len(sink.events); n != 2 {
		t.Fatalf("a repeated change recorded %d rows in all, want still 2", n)
	}
}
