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
