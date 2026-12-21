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
	"fmt"
	"testing"
)

// Render's MCP server (render-mcp-server 01fc094, #318) trims a create tool's
// rootDir and refuses one that is then empty or absolute, and refuses a
// create_web_service healthCheckPath that does not start with "/", "" included.
// Each refusal is Render's sentence and creates nothing.
func TestMCPCreateToolsRefuseRootDirAsRenderDoes(t *testing.T) {
	create := map[string]map[string]any{
		"create_web_service": {"name": "web", "repo": "https://github.com/acme/mono", "runtime": "node", "buildCommand": "", "startCommand": "node index.js"},
		"create_cron_job":    {"name": "cron", "repo": "https://github.com/acme/mono", "runtime": "node", "buildCommand": "", "startCommand": "node job.js", "schedule": "* * * * *", "command": "echo ok"},
		"create_static_site": {"name": "site", "repo": "https://github.com/acme/site", "buildCommand": "npm run build"},
	}
	refusal := func(got string) string {
		return fmt.Sprintf("rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got %q. Omit it to use the repository root", got)
	}
	for tool, base := range create {
		for _, tc := range []struct{ in, got string }{{"", ""}, {"   ", ""}, {" /backend", "/backend"}, {"/", "/"}} {
			svc, cl := newService(nil)
			args := map[string]any{"rootDir": tc.in}
			for k, v := range base {
				args[k] = v
			}
			res := callMCPTool(t, svc, tool, args)
			if !res.IsError || mcpResultText(res) != refusal(tc.got) {
				t.Errorf("%s rootDir %q => %q (error %v), want %q", tool, tc.in, mcpResultText(res), res.IsError, refusal(tc.got))
			}
			if got := countApps(t, cl); got != 0 {
				t.Errorf("%s rootDir %q created %d services, want none", tool, tc.in, got)
			}
		}
		svc, cl := newService(nil)
		args := map[string]any{"rootDir": " backend "}
		for k, v := range base {
			args[k] = v
		}
		if res := callMCPTool(t, svc, tool, args); res.IsError {
			t.Fatalf("%s rootDir \" backend \" => %s", tool, mcpResultText(res))
		}
		if got := getApp(t, cl, base["name"].(string)).Spec.RootDir; got != "backend" {
			t.Errorf("%s stored rootDir %q, want backend", tool, got)
		}
	}
}

func TestMCPCreateWebServiceRefusesHealthCheckPathAsRenderDoes(t *testing.T) {
	base := map[string]any{"name": "web", "image": "nginx:1", "runtime": "image"}
	with := func(path string) map[string]any {
		args := map[string]any{"healthCheckPath": path}
		for k, v := range base {
			args[k] = v
		}
		return args
	}
	for _, in := range []string{"", "healthz", " /healthz"} {
		svc, cl := newService(nil)
		want := fmt.Sprintf("healthCheckPath must start with '/', for example '/healthz'; got %q. Omit it to create the service without a health check", in)
		res := callMCPTool(t, svc, "create_web_service", with(in))
		if !res.IsError || mcpResultText(res) != want {
			t.Errorf("healthCheckPath %q => %q (error %v), want %q", in, mcpResultText(res), res.IsError, want)
		}
		if got := countApps(t, cl); got != 0 {
			t.Errorf("healthCheckPath %q created %d services, want none", in, got)
		}
	}
	svc, cl := newService(nil)
	if res := callMCPTool(t, svc, "create_web_service", with("/healthz")); res.IsError {
		t.Fatalf("healthCheckPath /healthz => %s", mcpResultText(res))
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "/healthz" {
		t.Errorf("stored healthCheckPath %q, want /healthz", got)
	}
	// Omitted: no path is stored, the default TCP check.
	svc, cl = newService(nil)
	if res := callMCPTool(t, svc, "create_web_service", base); res.IsError {
		t.Fatalf("no healthCheckPath => %s", mcpResultText(res))
	}
	if got := getApp(t, cl, "web").Spec.HealthCheckPath; got != "" {
		t.Errorf("omitted healthCheckPath stored %q", got)
	}
}

// Render's dockerfilePath and dockerContext are relative to rootDir (#318's
// descriptions): a create stores the trimmed rootDir, keeps dockerfilePath as
// the build reads it under rootDir, stores the context joined to rootDir and
// reads it back relative to it.
func TestMCPCreateDockerPathsResolveUnderTrimmedRootDir(t *testing.T) {
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"name": "web"},
		"create_cron_job":    {"name": "web", "schedule": "0 * * * *"},
	} {
		for k, v := range map[string]any{"repo": "https://github.com/acme/mono", "runtime": "docker", "rootDir": " backend ", "dockerfilePath": "docker/Dockerfile.prod", "dockerContext": "ctx"} {
			args[k] = v
		}
		svc, cl := newService(nil)
		if res := callMCPTool(t, svc, tool, args); res.IsError {
			t.Fatalf("%s => %s", tool, mcpResultText(res))
		}
		spec := getApp(t, cl, "web").Spec
		if spec.RootDir != "backend" || spec.DockerfilePath != "docker/Dockerfile.prod" || spec.DockerContext != "backend/ctx" {
			t.Errorf("%s stored rootDir %q, dockerfilePath %q, dockerContext %q; want backend, docker/Dockerfile.prod, backend/ctx", tool, spec.RootDir, spec.DockerfilePath, spec.DockerContext)
		}
		if got := viewDockerContext(spec); got != "ctx" {
			t.Errorf("%s reads dockerContext back as %q, want ctx", tool, got)
		}
	}
}
