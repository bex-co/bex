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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/026: REST PATCH reads envSpecificDetails by the service's build.
// Render's envSpecificDetailsPATCH is a oneOf of dockerDetailsPATCH
// (dockerCommand) and nativeEnvironmentDetailsPATCH (startCommand), and its
// CLI and Terraform provider send the member the service's runtime reads. bex
// folded both keys into one start command, so dockerCommand rewrote a native
// service's start command, startCommand rewrote a Docker or image service's
// Docker Command, and of two values one was silently dropped.

const (
	dockerCommandRefused = "dockerCommand is only supported for docker and image runtimes"
	startCommandRefused  = "startCommand is only supported for native runtimes"
)

// envPatch serves one PATCH /v1/services/web behind the Render request gate.
func envPatch(t *testing.T, svc *Service, query, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web"+query, strings.NewReader(body)))
	return rec
}

// envPatchCreate creates service "web" from req.
func envPatchCreate(t *testing.T, req CreateRequest) (*Service, func() appv1alpha1.AppSpec) {
	t.Helper()
	svc, cl := newService(nil)
	req.Name = "web"
	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("create %+v: %v", req, err)
	}
	return svc, func() appv1alpha1.AppSpec { return getApp(t, cl, "web").Spec }
}

const envPatchRepo = "https://github.com/acme/app"

var (
	envNativeWeb  = CreateRequest{Repo: envPatchRepo, Runtime: "node", BuildCommand: "npm ci", StartCommand: "node server.js"}
	envDockerWeb  = CreateRequest{Repo: envPatchRepo, Runtime: "docker", StartCommand: "./server"}
	envImageWeb   = CreateRequest{Image: "docker.io/library/nginx:1.27", StartCommand: "nginx -g 'daemon off;'"}
	envBuildpack  = CreateRequest{Repo: envPatchRepo, Builder: buildBuildpack}
	envDockerCron = CreateRequest{Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *", Plan: "starter", Repo: envPatchRepo, Runtime: "docker", StartCommand: "./job"}
	envImageCron  = CreateRequest{Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *", Plan: "starter", Image: "docker.io/library/busybox:1.36", StartCommand: "echo hi"}
	envNativeCron = CreateRequest{Type: appv1alpha1.TypeCronJob, Schedule: "0 * * * *", Plan: "starter", Repo: envPatchRepo, Runtime: "go", StartCommand: "./job"}
)

// Each refused body answers 400 with its one sentence, live and as a dry
// run, and leaves the service as it was.
func TestRESTPatchRefusesTheCommandKeyTheBuildDoesNotRead(t *testing.T) {
	both := `{"serviceDetails":{"envSpecificDetails":{"startCommand":"node a.js","dockerCommand":"node b.js"}}}`
	for _, tc := range []struct {
		name, body, want string
		create           CreateRequest
	}{
		{"dockerCommand on a native service", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"echo from-docker"}}}`, dockerCommandRefused, envNativeWeb},
		{"dockerCommand on a buildpack service", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"echo from-docker"}}}`, dockerCommandRefused, envBuildpack},
		{"dockerCommand on a native cron", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"./job other"}}}`, dockerCommandRefused, envNativeCron},
		{"startCommand on a Docker service", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"echo start-on-docker"}}}`, startCommandRefused, envDockerWeb},
		{"startCommand on an image service", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"echo start-on-image"}}}`, startCommandRefused, envImageWeb},
		{"both keys on a native service", both, "cannot set both dockerCommand and startCommand", envNativeWeb},
		{"both keys on a Docker service", both, "cannot set both dockerCommand and startCommand", envDockerWeb},
		{"both keys on an image service", both, "cannot set both dockerCommand and startCommand", envImageWeb},
		{"both keys on a Docker cron", both, "cannot set both dockerCommand and startCommand", envDockerCron},
		{"a top-level and a nested buildCommand that disagree", `{"serviceDetails":{"buildCommand":"echo top","envSpecificDetails":{"buildCommand":"echo nested"}}}`,
			"serviceDetails.buildCommand conflicts with serviceDetails.envSpecificDetails.buildCommand", envNativeWeb},
		// A runtime switch in the same PATCH judges by the runtime it moves to.
		{"startCommand with a switch to docker", `{"serviceDetails":{"runtime":"docker","envSpecificDetails":{"startCommand":"./server"}}}`, startCommandRefused, envNativeWeb},
		{"dockerCommand with a switch to node", `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","dockerCommand":"npm start"}}}`, dockerCommandRefused, envDockerWeb},
	} {
		for _, query := range []string{"", "?dryRun=true"} {
			t.Run(tc.name+query, func(t *testing.T) {
				svc, spec := envPatchCreate(t, tc.create)
				before := spec()
				rec := envPatch(t, svc, query, tc.body)
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
					t.Fatalf("PATCH %s => %d %s, want 400 %q", tc.body, rec.Code, rec.Body, tc.want)
				}
				if after := spec(); after.StartCommand != before.StartCommand || after.Command != before.Command ||
					after.BuildCommand != before.BuildCommand || after.Runtime != before.Runtime {
					t.Errorf("the refused PATCH wrote start %q command %q build %q runtime %q, want %q %q %q %q",
						after.StartCommand, after.Command, after.BuildCommand, after.Runtime,
						before.StartCommand, before.Command, before.BuildCommand, before.Runtime)
				}
			})
		}
	}
}

// The key the build reads is stored where it always was, a runtime switch
// carries the new runtime's key, and a cron's command keeps both keys
// (w9/m165).
func TestRESTPatchStoresTheCommandKeyTheBuildReads(t *testing.T) {
	for _, tc := range []struct {
		name, body         string
		create             CreateRequest
		start, cmd, rtWant string // start "" leaves a cron's start command unchecked
	}{
		{"startCommand on a native service", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"node b.js"}}}`, envNativeWeb, "node b.js", "", "node"},
		{"dockerCommand on a Docker service", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"./server --v"}}}`, envDockerWeb, "./server --v", "", "docker"},
		{"dockerCommand on an image service", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"nginx -T"}}}`, envImageWeb, "nginx -T", "", ""},
		{"dockerCommand on a Docker cron", `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"./job b"}}}`, envDockerCron, "", "./job b", "docker"},
		{"startCommand on a Docker cron", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"./job c"}}}`, envDockerCron, "", "./job c", "docker"},
		{"startCommand on an image cron", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"echo c"}}}`, envImageCron, "", "echo c", ""},
		{"startCommand on a native cron", `{"serviceDetails":{"envSpecificDetails":{"startCommand":"./job n"}}}`, envNativeCron, "", "./job n", "go"},
		{"agreeing build commands", `{"serviceDetails":{"buildCommand":"yarn","envSpecificDetails":{"buildCommand":"yarn"}}}`, envNativeWeb, "node server.js", "", "node"},
		{"node to docker with dockerCommand", `{"serviceDetails":{"runtime":"docker","envSpecificDetails":{"dockerCommand":"./server"}}}`, envNativeWeb, "./server", "", "docker"},
		{"docker to node with startCommand", `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`, envDockerWeb, "npm start", "", "node"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, spec := envPatchCreate(t, tc.create)
			if rec := envPatch(t, svc, "", tc.body); rec.Code != http.StatusOK {
				t.Fatalf("PATCH %s => %d %s, want 200", tc.body, rec.Code, rec.Body)
			}
			got := spec()
			if tc.start != "" && got.StartCommand != tc.start {
				t.Errorf("spec start %q, want %q", got.StartCommand, tc.start)
			}
			if got.Command != tc.cmd || got.Runtime != tc.rtWant {
				t.Errorf("spec command %q runtime %q, want %q %q", got.Command, got.Runtime, tc.cmd, tc.rtWant)
			}
		})
	}

	// A buildpack service takes startCommand. Its REST read names no Render
	// runtime (rendertest records that divergence for retrieve-service only),
	// so the accepted write is driven through the patch the REST body maps to.
	svc, spec := envPatchCreate(t, envBuildpack)
	start := "bin/web"
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{StartCommand: &start, StartCommandKey: startCommandKeyNative}); err != nil {
		t.Fatalf("startCommand on a buildpack service: %v", err)
	}
	if got := spec().StartCommand; got != start {
		t.Errorf("buildpack start command = %q, want %q", got, start)
	}
}

// MCP update_service has one flat startCommand, which every runtime reads
// (the Docker Command on a Docker or image service): no key to judge.
func TestMCPUpdateServiceStartCommandFollowsEveryRuntime(t *testing.T) {
	for _, create := range []CreateRequest{envNativeWeb, envDockerWeb, envImageWeb} {
		t.Run(create.Runtime+create.Image, func(t *testing.T) {
			svc, spec := envPatchCreate(t, create)
			if res := callMCPTool(t, svc, "update_service", map[string]any{"serviceId": "web", "startCommand": "run --flat"}); res.IsError {
				t.Fatalf("update_service startCommand: %s", mcpResultText(res))
			}
			if got := spec().StartCommand; got != "run --flat" {
				t.Errorf("start command = %q, want run --flat", got)
			}
		})
	}
}
