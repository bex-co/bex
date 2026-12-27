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

package api

import (
	"context"
	"maps"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRenderMCPServiceCreateToolsRelayAMissingSource is Render's live read of
// its MCP server's service create tools (2026-12-26 and 2026-12-27, w6/423 and
// w6/436, on calls Render refuses before it writes) through the composed
// server. The handlers forward a call with no repo to the REST create and
// relay its refusal, `received response code 400: repo is required when using
// runtime: node`, a static site naming its type. It answers after rootDir,
// autoDeploy, the region and the runtime, and before the env vars, the
// environment, the instance count and the name. bex's image runtime answers a
// missing image the same way, as its REST create does; a build source, an
// image with no runtime and a builder still stand in for a runtime.
//
// With a repo, an env var with an empty key answers next, `received response
// code 400: empty environment variable key` (2026-12-27, w6/437, on calls that
// also sent an empty name), before the environment, the instance count and the
// name. Any other key bex does not take keeps bex's words.
func TestRenderMCPServiceCreateToolsRelayAMissingSource(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default"}
	srv := NewServer(base, Deps{})
	srv.DashboardURL = testDashboardURL
	cs := mcpSessionAs(t, srv, "user-1")
	with := func(args map[string]any, extra ...any) map[string]any {
		out := maps.Clone(args)
		for i := 0; i < len(extra); i += 2 {
			out[extra[i].(string)] = extra[i+1]
		}
		return out
	}
	const (
		relay     = "received response code 400: "
		noNode    = relay + "repo is required when using runtime: node"
		noDocker  = relay + "repo is required when using runtime: docker"
		noStatic  = relay + "repo is required when using service type: static_site"
		noImage   = relay + "image is required when using the image runtime"
		noKey     = relay + "empty environment variable key"
		neither   = "bad request: one of repo or image is required"
		blankEnv  = "bad request: environmentId must name an environment; leave it out to create it in none"
		instances = "bad request: replicas must be 1-100"
		rootDir   = `rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got "/". Omit it to use the repository root`
		mars      = relay + "invalid region: mars. valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
		cobol     = relay + "invalid runtime: cobol. valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
		bogus     = relay + "invalid autoDeploy: bogus. Valid values are: [yes, no]"
		repo      = "https://github.com/acme/app"
	)
	native := map[string]any{"name": "w", "runtime": "node", "buildCommand": "", "startCommand": "npm start"}
	docker := map[string]any{"name": "w", "runtime": "docker"}
	cron := with(native, "schedule", "0 * * * *")
	static := map[string]any{"name": "s", "buildCommand": "npm run build"}
	emptyKey := []any{map[string]any{"key": "", "value": "x"}}

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string
	}{
		{"native", "create_web_service", native, noNode},
		{"docker", "create_web_service", docker, noDocker},
		{"runtime in any case", "create_web_service", with(native, "runtime", "Node"), noNode},
		{"private service", "create_web_service", with(docker, "type", "private_service"), noDocker},
		{"cron", "create_cron_job", cron, noNode},
		{"cron docker", "create_cron_job", with(docker, "schedule", "0 * * * *"), noDocker},
		{"static site", "create_static_site", static, noStatic},
		// bex's image runtime, and an image beside a runtime that builds a
		// repo, which stands in for none.
		{"image", "create_web_service", with(docker, "runtime", "image"), noImage},
		{"image blank", "create_web_service", with(docker, "runtime", "image", "image", " "), noImage},
		{"cron image", "create_cron_job", with(docker, "runtime", "image", "schedule", "0 * * * *"), noImage},
		{"image beside docker", "create_web_service", with(docker, "image", "nginx:1"), noDocker},

		// After what the handler checks and what the create judges first.
		{"after a native command", "create_web_service", map[string]any{"name": "w", "runtime": "node"}, "required parameter not present: buildCommand"},
		{"after rootDir", "create_web_service", with(native, "rootDir", "/"), rootDir},
		{"after autoDeploy", "create_web_service", with(native, "autoDeploy", "bogus"), bogus},
		{"after the region", "create_web_service", with(native, "region", "mars"), mars},
		{"after the runtime", "create_web_service", with(native, "runtime", "cobol"), cobol},
		{"cron after the runtime", "create_cron_job", with(cron, "runtime", "cobol"), cobol},
		{"static site after rootDir", "create_static_site", with(static, "rootDir", "/"), rootDir},
		{"static site after autoDeploy", "create_static_site", with(static, "autoDeploy", "bogus"), bogus},

		// Before what the create judges after it.
		{"before the environment", "create_web_service", with(native, "environmentId", ""), noNode},
		{"before an environment that names nothing", "create_web_service", with(native, "environmentId", "evm-c0000000000000000000"), noNode},
		{"before the instance count", "create_web_service", with(native, "replicas", 0), noNode},
		{"before the env vars", "create_web_service", with(native, "envVars", emptyKey), noNode},
		{"before the name", "create_web_service", with(native, "name", ""), noNode},
		{"cron before the environment", "create_cron_job", with(cron, "environmentId", ""), noNode},
		{"cron before the env vars", "create_cron_job", with(cron, "envVars", emptyKey), noNode},
		{"cron before the name", "create_cron_job", with(cron, "name", ""), noNode},
		{"static site before the environment", "create_static_site", with(static, "environmentId", ""), noStatic},
		{"static site before the env vars", "create_static_site", with(static, "envVars", emptyKey), noStatic},
		{"static site before the name", "create_static_site", with(static, "name", ""), noStatic},
		{"empty key", "create_web_service", with(native, "repo", repo, "envVars", emptyKey), noKey},
		{"empty key before the environment", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "environmentId", ""), noKey},
		{"empty key before the instance count", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "replicas", 0), noKey},
		{"empty key before the name", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "name", ""), noKey},
		{"cron empty key", "create_cron_job", with(cron, "repo", repo, "envVars", emptyKey, "name", "", "environmentId", ""), noKey},
		{"static site empty key", "create_static_site", with(static, "repo", repo, "envVars", emptyKey, "name", "", "environmentId", ""), noKey},
		{"a key bex does not take", "create_web_service", with(native, "repo", repo, "envVars", []any{map[string]any{"key": "A=B", "value": "x"}}), "ENVIRONMENT_VARIABLE_INVALID: envVars[0].key: invalid environment variable name: use " + core.EnvKeyRule},
		{"a repo then the environment", "create_web_service", with(native, "repo", repo, "environmentId", ""), blankEnv},
		{"a repo then the instance count", "create_web_service", with(native, "repo", repo, "replicas", 0), instances},
		{"a repo then a static site's environment", "create_static_site", with(static, "repo", repo, "environmentId", ""), blankEnv},

		// Without a runtime, bex's stand-ins keep Create's own answers.
		{"builder", "create_web_service", map[string]any{"name": "w", "builder": "dockerfile"}, neither},
		{"build source", "create_web_service", map[string]any{"name": "w", "buildSourceId": "bds-c0000000000000000000"}, "bad request: buildSourceId names no build source in this workspace"},
		{"build source beside a runtime", "create_web_service", with(docker, "buildSourceId", "bds-c0000000000000000000"), "bad request: runtime cannot be set with buildSourceId; the build source provides it"},
	} {
		if isError, got := callResult(t, cs, tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s: %s %v = %q (isError %v), want %q", tc.name, tc.tool, tc.args, got, isError, tc.want)
		}
	}

	var services appv1alpha1.AppList
	if err := base.Client.List(context.Background(), &services); err != nil || len(services.Items) != 0 {
		t.Fatalf("the refused calls left %d services (%v)", len(services.Items), err)
	}

	// A source creates, bex's own among them.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", with(native, "repo", repo)},
		{"create_web_service", map[string]any{"name": "w", "image": "nginx:1"}},
		{"create_web_service", with(docker, "runtime", "image", "image", "nginx:1")},
		{"create_cron_job", with(cron, "repo", repo)},
		{"create_static_site", with(static, "repo", repo)},
	} {
		if isError, got := callResult(t, cs, tc.tool, with(tc.args, "dryRun", true)); isError {
			t.Errorf("%s %v = %q, want the create", tc.tool, tc.args, got)
		}
	}
}
