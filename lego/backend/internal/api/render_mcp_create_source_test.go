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
// name, and so does one that breaks Render's rule. A repo sent empty, or one
// that is no URL, answers where one left out does. Each row names its read.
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
		relay      = "received response code 400: "
		noNode     = relay + "repo is required when using runtime: node"
		noDocker   = relay + "repo is required when using runtime: docker"
		noStatic   = relay + "repo is required when using service type: static_site"
		noImage    = relay + "image is required when using the image runtime"
		badKey     = relay + "environment variable keys must consist of alphabetic characters, digits, '_', '-', or '.', must not start with a digit, and must not be a single '.'"
		badRepo    = relay + "passed in repository URL is invalid or unfetchable"
		formats    = ". Accepted formats are: https://github.com/{namespace}/{repository}, https://gitlab.com/{namespace}/{repository}, https://bitbucket.org/{namespace}/{repository}, or https://cursor.com/codebase/{namespace}/{repository}. You may pass in a branch in the branch field. If the repository is private, the workspace's GitHub connection may not have access to it. Before retrying, confirm the repository, branch and file exist, then ask the user to connect the repository's owner under the workspace's GitHub connection and grant the bex GitHub app access to this repository."
		unreadable = "parameter envVars is not of expected type"
		noKey      = relay + "empty environment variable key"
		neither    = "bad request: one of repo or image is required"
		blankEnv   = "bad request: environmentId must name an environment; leave it out to create it in none"
		instances  = "bad request: replicas must be 1-100"
		rootDir    = `rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got "/". Omit it to use the repository root`
		mars       = relay + "invalid region: mars. valid regions are: [oregon, frankfurt, ohio, singapore, virginia]"
		cobol      = relay + "invalid runtime: cobol. valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
		bogus      = relay + "invalid autoDeploy: bogus. Valid values are: [yes, no]"
		repo       = "https://github.com/acme/app"
	)
	native := map[string]any{"name": "w", "runtime": "node", "buildCommand": "", "startCommand": "npm start"}
	docker := map[string]any{"name": "w", "runtime": "docker"}
	cron := with(native, "schedule", "0 * * * *")
	static := map[string]any{"name": "s", "buildCommand": "npm run build"}
	keyed := func(key string) []any { return []any{map[string]any{"key": key, "value": "x"}} }
	emptyKey, noKeySent := keyed(""), []any{map[string]any{"value": "x"}}

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		want       string
		source     string
	}{
		{"native", "create_web_service", native, noNode, readW6423},
		{"docker", "create_web_service", docker, noDocker, readW6423},
		{"runtime in any case", "create_web_service", with(native, "runtime", "Node"), noNode, readW6423},
		{"private service", "create_web_service", with(docker, "type", "private_service"), noDocker, bexRuleW6436},
		{"cron", "create_cron_job", cron, noNode, readW6436},
		{"cron docker", "create_cron_job", with(docker, "schedule", "0 * * * *"), noDocker, readW6436},
		{"static site", "create_static_site", static, noStatic, readW6436},
		// bex's image runtime, and an image beside a runtime that builds a
		// repo, which stands in for none.
		{"image", "create_web_service", with(docker, "runtime", "image"), noImage, bexRuleW6436},
		{"image blank", "create_web_service", with(docker, "runtime", "image", "image", " "), noImage, bexRuleW6436},
		{"cron image", "create_cron_job", with(docker, "runtime", "image", "schedule", "0 * * * *"), noImage, bexRuleW6436},
		{"image beside docker", "create_web_service", with(docker, "image", "nginx:1"), noDocker, bexRuleW6436},

		// After what the handler checks and what the create judges first.
		{"after a native command", "create_web_service", map[string]any{"name": "w", "runtime": "node"}, "required parameter not present: buildCommand", readW6423},
		{"after rootDir", "create_web_service", with(native, "rootDir", "/"), rootDir, readW6423},
		{"after autoDeploy", "create_web_service", with(native, "autoDeploy", "bogus"), bogus, readW6423},
		{"after the region", "create_web_service", with(native, "region", "mars"), mars, readW6423},
		{"after the runtime", "create_web_service", with(native, "runtime", "cobol"), cobol, readW6423},
		{"cron after the runtime", "create_cron_job", with(cron, "runtime", "cobol"), cobol, readW6423},
		{"static site after rootDir", "create_static_site", with(static, "rootDir", "/"), rootDir, readW6423},
		{"static site after autoDeploy", "create_static_site", with(static, "autoDeploy", "bogus"), bogus, readW6423},

		// Before what the create judges after it.
		{"before the environment", "create_web_service", with(native, "environmentId", ""), noNode, bexRuleW6436},
		{"before an environment that names nothing", "create_web_service", with(native, "environmentId", "evm-c0000000000000000000"), noNode, bexRuleW6436},
		{"before the instance count", "create_web_service", with(native, "replicas", 0), noNode, bexRuleW6436},
		{"before the env vars", "create_web_service", with(native, "envVars", emptyKey), noNode, readW6436},
		{"before the name", "create_web_service", with(native, "name", ""), noNode, readW6436},
		{"cron before the environment", "create_cron_job", with(cron, "environmentId", ""), noNode, bexRuleW6436},
		{"cron before the env vars", "create_cron_job", with(cron, "envVars", emptyKey), noNode, readW6436},
		{"cron before the name", "create_cron_job", with(cron, "name", ""), noNode, readW6436},
		{"static site before the environment", "create_static_site", with(static, "environmentId", ""), noStatic, bexRuleW6436},
		{"static site before the env vars", "create_static_site", with(static, "envVars", emptyKey), noStatic, readW6436},
		{"static site before the name", "create_static_site", with(static, "name", ""), noStatic, readW6436},
		{"empty key", "create_web_service", with(native, "repo", repo, "envVars", emptyKey), noKey, readW6437},
		{"empty key before the environment", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "environmentId", ""), noKey, bexRuleW6437},
		{"empty key before the instance count", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "replicas", 0), noKey, bexRuleW6437},
		{"empty key before the name", "create_web_service", with(native, "repo", repo, "envVars", emptyKey, "name", ""), noKey, readW6437},
		{"cron empty key", "create_cron_job", with(cron, "repo", repo, "envVars", emptyKey, "name", "", "environmentId", ""), noKey, readW6437},
		{"static site empty key", "create_static_site", with(static, "repo", repo, "envVars", emptyKey, "name", "", "environmentId", ""), noKey, readW6437},
		// A key that breaks Render's rule, in the empty key's place. One only
		// bex refuses keeps bex's words there, and one left out is no list
		// Render's handler can read (its source, pkg/validate/params.go
		// EnvVars at 7466ded).
		{"malformed key", "create_web_service", with(native, "repo", repo, "envVars", keyed("1 BAD=KEY"), "environmentId", "", "replicas", 0, "name", ""), badKey, inferredW6437},
		{"leading digit", "create_web_service", with(docker, "repo", repo, "envVars", keyed("1A")), badKey, inferredW6437},
		{"cron malformed key", "create_cron_job", with(cron, "repo", repo, "envVars", keyed("1A"), "name", ""), badKey, inferredW6437},
		{"static site malformed key", "create_static_site", with(static, "repo", repo, "envVars", keyed("A=B"), "name", ""), badKey, inferredW6437},
		{"malformed key after the repo", "create_web_service", with(native, "envVars", keyed("1A")), noNode, inferredW6437},
		{"a key only bex refuses", "create_web_service", with(native, "repo", repo, "envVars", keyed("..A")), "ENVIRONMENT_VARIABLE_INVALID: envVars[0].key: invalid environment variable name: must not start with '..'", bexRuleW7M1100},
		{"key left out", "create_web_service", with(native, "repo", repo, "envVars", noKeySent), unreadable, readW7M1100},
		{"cron key left out", "create_cron_job", with(cron, "repo", repo, "envVars", noKeySent), unreadable, readW7M1100},
		{"static site key left out", "create_static_site", with(static, "repo", repo, "envVars", noKeySent), unreadable, readW7M1100},

		// A repo sent empty, or one that is no URL, in the missing one's place,
		// with bex's repository hint where Render's server adds its own.
		{"repo empty", "create_web_service", with(docker, "repo", "", "envVars", emptyKey, "name", ""), badRepo + ": " + formats, readW6436},
		{"repo no URL", "create_web_service", with(docker, "repo", "not-a-url", "envVars", emptyKey, "name", ""), badRepo + ": https://not-a-url" + formats, readW6436},
		{"static site repo empty", "create_static_site", with(static, "repo", "", "envVars", emptyKey, "name", ""), badRepo + ": " + formats, readW6436},
		{"static site repo no URL", "create_static_site", with(static, "repo", "not-a-url"), badRepo + ": https://not-a-url" + formats, inferredW6436},
		{"cron repo empty", "create_cron_job", with(cron, "repo", ""), badRepo + ": " + formats, inferredW6436},
		{"cron repo no URL", "create_cron_job", with(cron, "repo", "not-a-url", "environmentId", ""), badRepo + ": https://not-a-url" + formats, inferredW6436},
		{"repo with a secret", "create_web_service", with(docker, "repo", "ghp_Secret"), badRepo + formats, inferredW6436},
		{"repo empty after autoDeploy", "create_web_service", with(native, "repo", "", "autoDeploy", "bogus"), bogus, readW6436},
		{"repo empty after the region", "create_web_service", with(native, "repo", "", "region", "mars"), mars, readW6436},
		{"repo empty after the runtime", "create_web_service", with(native, "repo", "", "runtime", "cobol"), cobol, readW6436},
		{"a URL bex does not take", "create_web_service", with(docker, "repo", "git@gitlab.com:acme/app.git"), badRepo + formats, inferredW7116},
		{"another Git host", "create_web_service", with(docker, "repo", "https://codeberg.org/acme/app"), badRepo + formats, inferredW7116},
		{"another Git host beside a builder", "create_web_service", map[string]any{"name": "w", "builder": "dockerfile", "repo": "https://codeberg.org/acme/app"}, badRepo + formats, bexRuleW7125},
		{"cron GitHub SSH URL", "create_cron_job", with(cron, "repo", "git@github.com:acme/app.git"), badRepo + formats, inferredW7116},
		{"static site on another Git host", "create_static_site", with(static, "repo", "https://example.com/acme/app"), badRepo + formats, inferredW7116},
		{"a folder page", "create_static_site", with(static, "repo", repo+"/tree/main"), badRepo + formats, inferredW7116},
		{"a key of one underscore", "create_web_service", with(docker, "repo", repo, "envVars", keyed("_")), badKey, inferredW7116},
		{"builder beside an empty repo", "create_web_service", map[string]any{"name": "w", "builder": "dockerfile", "repo": ""}, neither, bexRuleW7M1100},

		{"a repo then the environment", "create_web_service", with(native, "repo", repo, "environmentId", ""), blankEnv, bexRuleW6436},
		{"a repo then the instance count", "create_web_service", with(native, "repo", repo, "replicas", 0), instances, bexRuleW6436},
		{"a repo then a static site's environment", "create_static_site", with(static, "repo", repo, "environmentId", ""), blankEnv, bexRuleW6436},

		// Without a runtime, bex's stand-ins keep Create's own answers.
		{"builder", "create_web_service", map[string]any{"name": "w", "builder": "dockerfile"}, neither, bexRuleW6436},
		{"build source", "create_web_service", map[string]any{"name": "w", "buildSourceId": "bds-c0000000000000000000"}, "bad request: buildSourceId names no build source in this workspace", bexRuleW6436},
		{"build source beside a runtime", "create_web_service", with(docker, "buildSourceId", "bds-c0000000000000000000"), "bad request: runtime cannot be set with buildSourceId; the build source provides it", bexRuleW6436},
	} {
		checkRefusalSource(t, tc.name, tc.source)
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
		{"create_static_site", with(static, "repo", "github.com/acme/app")},
	} {
		if isError, got := callResult(t, cs, tc.tool, with(tc.args, "dryRun", true)); isError {
			t.Errorf("%s %v = %q, want the create", tc.tool, tc.args, got)
		}
	}
}
