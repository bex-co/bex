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
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups/envgroupstest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type mcpBehaviorDeployStore struct {
	deployHookStore
	deploys        int
	lastClearCache bool
}

func (s *mcpBehaviorDeployStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	s.deploys++
	s.lastClearCache = len(clearCache) > 0 && clearCache[0]
	return s.deployHookStore.CreateDeploy(ctx, appID, trigger, image, generation, commit, triggeredBy, clearCache...)
}

func (*mcpBehaviorDeployStore) SetAppImage(context.Context, string, string) error   { return nil }
func (*mcpBehaviorDeployStore) SetAppSuspended(context.Context, string, bool) error { return nil }

// TestMCPComposedInputSchemaValidation exercises w5/m600 end-to-end through
// Server.MCPServer(): the MCP Go SDK's JSON Schema validator must accept valid
// Render calls and documented bex extensions (envVars[].generateValue, runtime
// "image", string/number postgres version, boolean/string clearCache) while
// rejecting invalid enum and union-type arguments cleanly.
func TestMCPComposedInputSchemaValidation(t *testing.T) {
	cl := fakeClient(sampleApp("web"))
	base := &core.Base{Client: cl, Namespace: "default"}
	ds := &mcpBehaviorDeployStore{}
	srv := NewServer(base, Deps{DeployStore: ds})
	cs := mcpSessionAs(t, srv, "user-1")

	callRaw := func(t *testing.T, tool string, args map[string]any) (*mcp.CallToolResult, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res, sb.String()
	}

	t.Run("envVars generateValue passes MCP schema validation on all three create tools", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{
				tool: "create_web_service",
				args: map[string]any{
					"name":    "gen-web",
					"runtime": "image",
					"image":   "nginx:alpine",
					"envVars": []map[string]any{{"key": "SECRET", "generateValue": true}},
					"dryRun":  true,
				},
			},
			{
				tool: "create_cron_job",
				args: map[string]any{
					"name":     "gen-cron",
					"runtime":  "image",
					"image":    "busybox:1.36",
					"schedule": "0 * * * *",
					"envVars":  []map[string]any{{"key": "SECRET", "generateValue": true}},
					"dryRun":   true,
				},
			},
			{
				tool: "create_static_site",
				args: map[string]any{
					"name":         "gen-static",
					"repo":         "https://github.com/acme/site",
					"buildCommand": "",
					"publishPath":  "dist",
					"envVars":      []map[string]any{{"key": "SECRET", "generateValue": true}},
					"dryRun":       true,
				},
			},
		} {
			res, text := callRaw(t, tc.tool, tc.args)
			if res.IsError {
				t.Errorf("%s with generateValue:true failed: %s", tc.tool, text)
			}
		}

		// Neither value nor generateValue, and both at once, must still fail in toEnvVars.
		for _, bad := range []map[string]any{
			{"key": "SECRET"},
			{"key": "SECRET", "value": "a", "generateValue": true},
		} {
			res, text := callRaw(t, "create_web_service", map[string]any{
				"name":    "bad-env-web",
				"runtime": "image",
				"image":   "nginx:alpine",
				"envVars": []map[string]any{bad},
				"dryRun":  true,
			})
			if !res.IsError || !strings.Contains(text, "ENVIRONMENT_VALUE_INPUT_INVALID") {
				t.Errorf("create_web_service envVars=%v => isError=%v text=%q, want ENVIRONMENT_VALUE_INPUT_INVALID", bad, res.IsError, text)
			}
		}
	})

	t.Run("runtime superset accepts image and Render runtimes and rejects unknown", func(t *testing.T) {
		for _, tool := range []string{"create_web_service", "create_cron_job"} {
			baseArgs := func(rt string) map[string]any {
				a := map[string]any{"name": "rt-" + rt, "runtime": rt, "dryRun": true}
				if tool == "create_cron_job" {
					a["schedule"] = "0 * * * *"
				}
				switch rt {
				case "image":
					a["image"] = "nginx:alpine"
				case "node":
					a["repo"] = "https://github.com/acme/app"
					a["buildCommand"] = "npm ci"
					a["startCommand"] = "npm start"
				case "docker":
					a["repo"] = "https://github.com/acme/app"
				}
				return a
			}
			for _, rt := range []string{"image", "node", "docker"} {
				res, text := callRaw(t, tool, baseArgs(rt))
				if res.IsError {
					t.Errorf("%s runtime=%q failed: %s", tool, rt, text)
				}
			}
			// The schema takes any runtime, and the tool relays the REST
			// create's refusal of one it does not take (w6/423).
			cobol := baseArgs("cobol")
			cobol["buildCommand"], cobol["startCommand"] = "", "x"
			const want = "received response code 400: invalid runtime: cobol. valid runtimes are: [docker, elixir, go, node, python, ruby, rust, image]"
			if res, text := callRaw(t, tool, cobol); !res.IsError || text != want {
				t.Errorf("%s runtime=cobol => isError=%v text=%q, want %q", tool, res.IsError, text, want)
			}
		}
	})

	t.Run("create_postgres version union accepts number and string and rejects boolean", func(t *testing.T) {
		for _, v := range []any{16, "16"} {
			res, text := callRaw(t, "create_postgres", map[string]any{
				"name": "pg-ver", "plan": "free", "version": v, "dryRun": true,
			})
			if res.IsError {
				t.Errorf("create_postgres version=%v (%T) failed: %s", v, v, text)
			}
		}
		// Refused by the schema in Render's words (w5/208).
		res, text := callRaw(t, "create_postgres", map[string]any{
			"name": "pg-ver-bad", "plan": "free", "version": true, "dryRun": true,
		})
		if want := "parameter version is not of expected type: float64"; !res.IsError || text != want {
			t.Errorf("create_postgres version=true => isError=%v text=%q, want %q", res.IsError, text, want)
		}
	})

	t.Run("trigger_deploy clearCache union accepts boolean and string and rejects number", func(t *testing.T) {
		// Seed a store-managed repo-backed app so trigger_deploy succeeds cleanly for valid clearCache values.
		repoApp := sampleApp("repo-web")
		repoApp.Labels = map[string]string{core.LabelAppID: "srv-repo-web"}
		repoApp.Spec.Image = ""
		repoApp.Spec.Repo = "https://github.com/acme/repo-web"
		if err := cl.Create(context.Background(), repoApp); err != nil {
			t.Fatalf("seed repo-web: %v", err)
		}
		for _, v := range []any{true, "clear"} {
			ds.lastClearCache = false
			res, text := callRaw(t, "trigger_deploy", map[string]any{
				"serviceId": "repo-web", "clearCache": v,
			})
			if res.IsError || !ds.lastClearCache {
				t.Errorf("trigger_deploy clearCache=%v (%T) => isError=%v clearCache=%v text=%q, want success with clearCache=true", v, v, res.IsError, ds.lastClearCache, text)
			}
		}
		res, text := callRaw(t, "trigger_deploy", map[string]any{
			"serviceId": "repo-web", "clearCache": 123,
		})
		if want := "parameter clearCache is not of expected type: bool"; !res.IsError || text != want {
			t.Errorf("trigger_deploy clearCache=123 => isError=%v text=%q, want %q", res.IsError, text, want)
		}
	})

	// The schema refuses each before the handler runs, in the sentence
	// Render's handler answers (w5/208). A value Render forwards to its REST
	// API reaches the handler, which relays that create's refusal (w6/423).
	t.Run("enum rejections fire at MCP schema validation", func(t *testing.T) {
		for _, tc := range []struct {
			tool string
			args map[string]any
			want string
		}{
			{"list_logs", map[string]any{"resource": []string{"web"}, "direction": "sideways"}, `invalid direction "sideways": must be one of: backward, forward`},
			{"get_metrics", map[string]any{"resourceId": "web", "metricTypes": []string{"cpu_usage"}, "cpuUsageAggregationMethod": "P99"}, "invalid cpuUsageAggregationMethod: P99. Must be one of: AVG, MAX, MIN"},
			{"create_blueprint", map[string]any{"repoUrl": "https://github.com/acme/app", "existingResources": "overwrite"}, "existingResources must be adopt or create_new"},
			{"create_key_value", map[string]any{"name": "kv-bad", "persistenceMode": "aof"}, `received response code 400: invalid persistence mode "aof"`},
		} {
			res, text := callRaw(t, tc.tool, tc.args)
			if !res.IsError || text != tc.want {
				t.Errorf("%s => isError=%v text=%q, want %q", tc.tool, res.IsError, text, tc.want)
			}
		}
	})

	// Ensure dryRun creates wrote no App CRs beyond the two seeded fixtures.
	var list appv1alpha1.AppList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 {
		t.Errorf("apps after dry-run/refused calls = %d, want 2 seeded fixtures", len(list.Items))
	}
}

// TestMCPCreateStaticSiteDefaultPublishPathComposed covers w5/201 end-to-end
// through Server.MCPServer(): tools/list omits publishPath from required,
// omitting publishPath defaults to "public", and an explicit value is kept.
func TestMCPCreateStaticSiteDefaultPublishPathComposed(t *testing.T) {
	cl := fakeClient()
	base := &core.Base{Client: cl, Namespace: "default"}
	srv := NewServer(base, Deps{})
	cs := mcpSessionAs(t, srv, "user-1")

	toolsRes, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var found bool
	for _, tool := range toolsRes.Tools {
		if tool.Name != "create_static_site" {
			continue
		}
		found = true
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal input schema: %v", err)
		}
		var sch struct {
			Required []string `json:"required"`
		}
		if err := json.Unmarshal(raw, &sch); err != nil {
			t.Fatalf("unmarshal input schema: %v", err)
		}
		if slices.Contains(sch.Required, "publishPath") {
			t.Fatalf("create_static_site input schema still marks publishPath required: %v", sch.Required)
		}
	}
	if !found {
		t.Fatal("create_static_site not found in tools/list")
	}

	for _, tc := range []struct {
		name        string
		args        map[string]any
		wantPublish string
	}{
		{
			name: "omitted",
			args: map[string]any{
				"name":         "composed-static-default",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "npm run build",
			},
			wantPublish: "public",
		},
		{
			name: "explicit",
			args: map[string]any{
				"name":         "composed-static-dist",
				"repo":         "https://github.com/acme/site",
				"buildCommand": "npm run build",
				"publishPath":  "dist",
			},
			wantPublish: "dist",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "create_static_site",
				Arguments: tc.args,
			})
			if err != nil {
				t.Fatalf("protocol error: %v", err)
			}
			var sb strings.Builder
			for _, c := range res.Content {
				if tc, ok := c.(*mcp.TextContent); ok {
					sb.WriteString(tc.Text)
				}
			}
			if res.IsError {
				t.Fatalf("create_static_site failed: %s", sb.String())
			}
			var env struct {
				Service struct {
					ServiceDetails struct {
						PublishPath string `json:"publishPath"`
					} `json:"serviceDetails"`
				} `json:"service"`
			}
			if err := json.Unmarshal([]byte(sb.String()), &env); err != nil {
				t.Fatalf("decode response %q: %v", sb.String(), err)
			}
			if env.Service.ServiceDetails.PublishPath != tc.wantPublish {
				t.Errorf("serviceDetails.publishPath = %q, want %q", env.Service.ServiceDetails.PublishPath, tc.wantPublish)
			}
		})
	}
}

// TestMCPRequiredNullRefusalsDoNotMutateState verifies w9/m797 (w31/406,
// w31/504): sending explicit null to destructive replace-all tools refuses at
// schema validation without wiping live data, update_environment_variables
// with deploy: null refuses without triggering a deploy, and create_*.envVars:
// null remains accepted (matching Render's pkg/validate/params.go:95).
func TestMCPRequiredNullRefusalsDoNotMutateState(t *testing.T) {
	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelTenant: "tea-ws"}
	site := sampleApp("site")
	site.Labels = map[string]string{core.LabelTenant: "tea-ws"}
	site.Spec.Type = appv1alpha1.TypeStaticSite
	site.Spec.Image = ""
	site.Spec.Repo = "https://github.com/acme/site"
	site.Spec.PublishPath = "dist"
	site.Spec.Routes = []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}}
	site.Spec.Headers = []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Test", Value: "keep"}}

	cl := fakeClient(web, site)
	base := &core.Base{Client: cl, Namespace: "default", Workspace: fakeWorkspace{"user-1": "tea-ws"}}
	ds := &mcpBehaviorDeployStore{}
	srv := NewServer(base, Deps{
		DeployStore:    ds,
		Secrets:        newMemSecretStore(),
		EnvGroupsStore: envgroupstest.New(),
	})
	cs := mcpSessionAs(t, srv, "user-1")

	call := func(t *testing.T, tool string, args map[string]any) (*mcp.CallToolResult, string) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: protocol error: %v", tool, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res, sb.String()
	}

	// Seed a web env var and an env group with a variable.
	if res, text := call(t, "update_env_vars", map[string]any{
		"serviceId": "web",
		"envVars":   []map[string]any{{"key": "KEEP", "value": "v1"}},
	}); res.IsError {
		t.Fatalf("seed update_env_vars: %s", text)
	}
	res, text := call(t, "create_env_group", map[string]any{
		"name":    "shared-grp",
		"envVars": []map[string]any{{"key": "GRP_KEY", "value": "g1"}},
	})
	if res.IsError {
		t.Fatalf("seed create_env_group: %s", text)
	}
	var createdGroup struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(text), &createdGroup); err != nil || createdGroup.ID == "" {
		t.Fatalf("decode create_env_group %q: %v", text, err)
	}

	// Destructive replace-all tools must reject explicit null without wiping data.
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"update_env_vars", map[string]any{"serviceId": "web", "envVars": nil}, `want "array"`},
		{"update_env_group_vars", map[string]any{"id": createdGroup.ID, "envVars": nil}, `want "array"`},
		{"update_static_routes", map[string]any{"serviceId": "site", "routes": nil}, `want "array"`},
		{"update_static_routes", map[string]any{"serviceId": "site"}, `missing properties: ["routes"]`},
		{"update_static_routes", map[string]any{"serviceId": "site", "routes": []any{nil}}, `want "object"`},
		{"update_static_headers", map[string]any{"serviceId": "site", "headers": nil}, `want "array"`},
		{"update_static_headers", map[string]any{"serviceId": "site"}, `missing properties: ["headers"]`},
		{"update_static_headers", map[string]any{"serviceId": "site", "headers": []any{nil}}, `want "object"`},
		{"update_environment_variables", map[string]any{"serviceId": "web", "envVars": []map[string]any{{"key": "NEW", "value": "v2"}}, "deploy": nil}, "parameter deploy is not of expected type: bool"},
	} {
		res, text := call(t, tc.tool, tc.args)
		if !res.IsError || !strings.Contains(text, tc.want) {
			t.Errorf("%s(null) => isError=%v text=%q, want error containing %q", tc.tool, res.IsError, text, tc.want)
		}
	}

	// Verify none of the seeded state was wiped and no deploy was triggered.
	if res, text := call(t, "get_env_var", map[string]any{"serviceId": "web", "key": "KEEP"}); res.IsError || !strings.Contains(text, `"v1"`) {
		t.Errorf("web KEEP env var after null calls = isError=%v %s, want v1 preserved", res.IsError, text)
	}
	if res, text := call(t, "get_env_var", map[string]any{"serviceId": "web", "key": "NEW"}); !res.IsError {
		t.Errorf("update_environment_variables(deploy: null) unexpectedly wrote NEW: %s", text)
	}
	if ds.deploys != 0 {
		t.Errorf("deploys triggered = %d, want 0", ds.deploys)
	}
	if res, text := call(t, "get_env_group", map[string]any{"id": createdGroup.ID}); res.IsError || !strings.Contains(text, `"GRP_KEY"`) {
		t.Errorf("env group after null update_env_group_vars = isError=%v %s, want GRP_KEY preserved", res.IsError, text)
	}
	var gotSite appv1alpha1.App
	if err := cl.Get(context.Background(), types.NamespacedName{Namespace: "default", Name: "site"}, &gotSite); err != nil {
		t.Fatalf("get site: %v", err)
	}
	if len(gotSite.Spec.Routes) != 1 || gotSite.Spec.Routes[0].Source != "/old" {
		t.Errorf("site routes after null update_static_routes = %+v, want /old preserved", gotSite.Spec.Routes)
	}
	if len(gotSite.Spec.Headers) != 1 || gotSite.Spec.Headers[0].Name != "X-Test" {
		t.Errorf("site headers after null update_static_headers = %+v, want X-Test preserved", gotSite.Spec.Headers)
	}

	// create_*.envVars: null stays accepted per upstream pkg/validate/params.go:95.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"create_web_service", map[string]any{"name": "null-env-web", "runtime": "image", "image": "nginx:alpine", "envVars": nil, "dryRun": true}},
		{"create_static_site", map[string]any{"name": "null-env-site", "repo": "https://github.com/acme/site", "buildCommand": "", "publishPath": "dist", "envVars": nil, "dryRun": true}},
		{"create_cron_job", map[string]any{"name": "null-env-cron", "runtime": "image", "image": "busybox:1.36", "schedule": "0 * * * *", "envVars": nil, "dryRun": true}},
	} {
		if res, text := call(t, tc.tool, tc.args); res.IsError {
			t.Errorf("%s(envVars: null) failed: %s", tc.tool, text)
		}
	}
}
