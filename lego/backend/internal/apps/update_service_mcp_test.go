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
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// update_service_mcp_test.go covers the w1/m71 fold: eighteen per-field MCP
// setters collapsed into one patch-shaped tool. The risk the fold introduces is
// not "does a field still write" — each field reaches the verb it always did —
// it is that ONE call now carries many fields, so a bug can write a field the
// caller never mentioned. Every test here is aimed at that.

// populatedService returns a Dockerfile-built repo service with every folded
// setting already carrying a distinctive value, so "unchanged" is observable
// rather than vacuously empty.
func populatedService(t *testing.T) (*Service, *appv1alpha1.App) {
	t.Helper()
	a := dockerRepoApp("web")
	a.Spec.DisplayName = "Original Label"
	a.Spec.Branch = "main"
	a.Spec.RootDir = "services/api"
	// A build command no Dockerfile build runs, as one stored before
	// w33/m972 refused it: only a clear writes this field now.
	a.Spec.BuildCommand = "make build"
	a.Spec.StartCommand = "bin/original"
	a.Spec.DockerfilePath = "docker/Dockerfile"
	a.Spec.HealthCheckPath = "/healthz"
	a.Spec.PreDeployCommand = "bin/migrate"
	delay := int32(45)
	a.Spec.MaxShutdownDelaySeconds = &delay
	a.Spec.AutoDeploy = true
	a.Spec.BuildFilter = &appv1alpha1.BuildFilterSpec{Paths: []string{"services/**"}}
	a.Spec.NotifyOnFail = "notify"
	a.Spec.NotificationsToSend = "failure"
	a.Spec.PreviewNotificationsEnabled = "false"
	a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: false, URI: "https://status.example.com/original"}
	a.Spec.Hosts = []string{"api.example.com"} // lets subdomainPolicy=disabled validate
	a.Spec.SubdomainPolicy = appv1alpha1.SubdomainPolicyEnabled
	a.Spec.IPAllowListEntries = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Tier = "starter" // maintenanceMode is a paid-plan web-service setting
	// No RegistryCredentialID here: binding one needs a credential store, and
	// registry-credential reach through update_service is covered by
	// TestMCPDockerBuildRegistryCredentialCreateUpdateAndEcho, which wires one.
	svc, _ := newService(nil, a)
	return svc, a
}

// TestUpdateServiceReachesEveryFoldedField is the positive half: each folded
// argument, passed alone, reaches the same Service verb its retired set_* tool
// called and lands in the CR spec.
func TestUpdateServiceReachesEveryFoldedField(t *testing.T) {
	tests := []struct {
		name  string
		arg   string
		value any
		check func(spec appv1alpha1.AppSpec) bool
	}{
		{"displayName", "displayName", "Customer API", func(s appv1alpha1.AppSpec) bool { return s.DisplayName == "Customer API" }},
		{"branch", "branch", "release", func(s appv1alpha1.AppSpec) bool { return s.Branch == "release" }},
		{"rootDir", "rootDir", "services/web", func(s appv1alpha1.AppSpec) bool { return s.RootDir == "services/web" }},
		{"buildCommand", "buildCommand", "", func(s appv1alpha1.AppSpec) bool { return s.BuildCommand == "" }},
		{"startCommand", "startCommand", "bin/server", func(s appv1alpha1.AppSpec) bool { return s.StartCommand == "bin/server" }},
		{"dockerfilePath", "dockerfilePath", "docker/Dockerfile.prod", func(s appv1alpha1.AppSpec) bool {
			return s.DockerfilePath == "docker/Dockerfile.prod"
		}},
		{"healthCheckPath", "healthCheckPath", "/livez", func(s appv1alpha1.AppSpec) bool { return s.HealthCheckPath == "/livez" }},
		{"preDeployCommand", "preDeployCommand", "bin/seed", func(s appv1alpha1.AppSpec) bool { return s.PreDeployCommand == "bin/seed" }},
		{"maxShutdownDelaySeconds", "maxShutdownDelaySeconds", 120, func(s appv1alpha1.AppSpec) bool {
			return s.MaxShutdownDelaySeconds != nil && *s.MaxShutdownDelaySeconds == 120
		}},
		{"autoDeploy", "autoDeploy", false, func(s appv1alpha1.AppSpec) bool { return !s.AutoDeploy }},
		{"buildFilter", "buildFilter", map[string]any{"paths": []string{"api/**"}, "ignoredPaths": []string{"docs/**"}}, func(s appv1alpha1.AppSpec) bool {
			return s.BuildFilter != nil && len(s.BuildFilter.Paths) == 1 && s.BuildFilter.Paths[0] == "api/**" &&
				len(s.BuildFilter.IgnoredPaths) == 1 && s.BuildFilter.IgnoredPaths[0] == "docs/**"
		}},
		{"notifyOnFail", "notifyOnFail", "ignore", func(s appv1alpha1.AppSpec) bool { return s.NotifyOnFail == "ignore" }},
		{"notificationsToSend", "notificationsToSend", "all", func(s appv1alpha1.AppSpec) bool { return s.NotificationsToSend == "all" }},
		{"previewNotificationsEnabled", "previewNotificationsEnabled", "false", func(s appv1alpha1.AppSpec) bool {
			return s.PreviewNotificationsEnabled == "false"
		}},
		{"maintenanceMode", "maintenanceMode", map[string]any{"enabled": true, "uri": "https://status.example.com/down"}, func(s appv1alpha1.AppSpec) bool {
			return s.MaintenanceMode != nil && s.MaintenanceMode.Enabled && s.MaintenanceMode.URI == "https://status.example.com/down"
		}},
		{"renderSubdomainPolicy", "renderSubdomainPolicy", "disabled", func(s appv1alpha1.AppSpec) bool {
			return s.SubdomainPolicy == appv1alpha1.SubdomainPolicyDisabled
		}},
		{"ipAllowList", "ipAllowList", []map[string]any{{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}, func(s appv1alpha1.AppSpec) bool {
			return len(s.IPAllowListEntries) == 1 && s.IPAllowListEntries[0].CIDR == "198.51.100.0/24" &&
				s.IPAllowListEntries[0].Description == "vpn"
		}},
		{"autoscaling", "autoscaling", map[string]any{"minInstances": 2, "maxInstances": 5, "targetCPUPercent": 70}, func(s appv1alpha1.AppSpec) bool {
			return s.Autoscaling != nil && s.Autoscaling.Enabled && s.Autoscaling.MinReplicas == 2 && s.Autoscaling.MaxReplicas == 5
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := populatedService(t)
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()

			call("update_service", map[string]any{"serviceId": "web", tc.arg: tc.value})
			spec := getApp(t, svc.Client, "web").Spec
			if !tc.check(spec) {
				t.Fatalf("update_service %s did not reach the spec: %#v", tc.arg, spec)
			}
		})
	}
}

// TestUpdateServiceLeavesOmittedFieldsAlone is the fold's central invariant,
// asserted against a service where every folded field already has a value: a
// one-field call must not clear, default, or rewrite any of the other
// seventeen. Before the fold this could not regress; now it is the whole risk.
func TestUpdateServiceLeavesOmittedFieldsAlone(t *testing.T) {
	svc, before := populatedService(t)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	call("update_service", map[string]any{"serviceId": "web", "displayName": "Renamed"})

	after := getApp(t, svc.Client, "web").Spec
	if after.DisplayName != "Renamed" {
		t.Fatalf("displayName = %q, want Renamed", after.DisplayName)
	}
	checks := []struct {
		field string
		ok    bool
	}{
		{"branch", after.Branch == before.Spec.Branch},
		{"rootDir", after.RootDir == before.Spec.RootDir},
		{"buildCommand", after.BuildCommand == before.Spec.BuildCommand},
		{"startCommand", after.StartCommand == before.Spec.StartCommand},
		{"dockerfilePath", after.DockerfilePath == before.Spec.DockerfilePath},
		{"healthCheckPath", after.HealthCheckPath == before.Spec.HealthCheckPath},
		{"preDeployCommand", after.PreDeployCommand == before.Spec.PreDeployCommand},
		{"maxShutdownDelaySeconds", after.MaxShutdownDelaySeconds != nil && *after.MaxShutdownDelaySeconds == 45},
		{"autoDeploy", after.AutoDeploy},
		{"buildFilter", after.BuildFilter != nil && len(after.BuildFilter.Paths) == 1},
		{"notifyOnFail", after.NotifyOnFail == "notify"},
		{"notificationsToSend", after.NotificationsToSend == "failure"},
		{"previewNotificationsEnabled", after.PreviewNotificationsEnabled == "false"},
		{"maintenanceMode", after.MaintenanceMode != nil && after.MaintenanceMode.URI == "https://status.example.com/original"},
		{"subdomainPolicy", after.SubdomainPolicy == appv1alpha1.SubdomainPolicyEnabled},
		{"ipAllowListEntries", len(after.IPAllowListEntries) == 1 && after.IPAllowListEntries[0].Description == "office"},
	}
	for _, c := range checks {
		if !c.ok {
			t.Errorf("update_service displayName=… changed the omitted %s: %#v", c.field, after)
		}
	}
}

// TestUpdateServiceAppliesEveryFieldInOneCall covers the other direction: a
// multi-field call must apply all of them, not just the first or last op.
func TestUpdateServiceAppliesEveryFieldInOneCall(t *testing.T) {
	svc, _ := populatedService(t)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	call("update_service", map[string]any{
		"serviceId":               "web",
		"displayName":             "Combined",
		"branch":                  "release",
		"buildCommand":            "",
		"startCommand":            "bin/combined",
		"healthCheckPath":         "/ready",
		"maxShutdownDelaySeconds": 90,
		"autoDeploy":              false,
		"notifyOnFail":            "ignore",
	})

	spec := getApp(t, svc.Client, "web").Spec
	if spec.DisplayName != "Combined" || spec.Branch != "release" || spec.BuildCommand != "" ||
		spec.StartCommand != "bin/combined" || spec.HealthCheckPath != "/ready" ||
		spec.MaxShutdownDelaySeconds == nil || *spec.MaxShutdownDelaySeconds != 90 ||
		spec.AutoDeploy || spec.NotifyOnFail != "ignore" {
		t.Fatalf("combined update_service left a field unapplied: %#v", spec)
	}
}

// TestUpdateServiceEmptyValuesStillClear pins the second half of the pointer
// contract: absent leaves alone, but an explicitly empty value still clears,
// which is how every retired setter cleared a field. An empty ipAllowList is
// applied too, and what it means is "block every source" (w8/m157).
func TestUpdateServiceEmptyValuesStillClear(t *testing.T) {
	svc, _ := populatedService(t)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	call("update_service", map[string]any{
		"serviceId":        "web",
		"buildCommand":     "",
		"preDeployCommand": "",
		"healthCheckPath":  "",
		"ipAllowList":      []map[string]any{},
	})

	spec := getApp(t, svc.Client, "web").Spec
	if spec.BuildCommand != "" || spec.PreDeployCommand != "" || spec.HealthCheckPath != "" || !core.ServiceBlocksAll(spec.IPAllowListEntries) {
		t.Fatalf("empty arguments did not clear their fields: %#v", spec)
	}
	// …while a field that was not mentioned in the same call is untouched.
	if spec.StartCommand != "bin/original" {
		t.Fatalf("clearing other fields also cleared startCommand: %q", spec.StartCommand)
	}
}

// TestUpdateServiceBuildTriggeringFieldsStillTriggerABuild guards the
// behaviour the fold could most easily lose: rootDir and dockerfilePath do not
// merely write, they bump restartedAt so the service rebuilds. buildFilter
// deliberately does not (it only changes which FUTURE pushes deploy).
func TestUpdateServiceBuildTriggeringFieldsStillTriggerABuild(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        map[string]any
		wantRebuild bool
	}{
		{"rootDir rebuilds", map[string]any{"rootDir": "services/other"}, true},
		{"dockerfilePath rebuilds", map[string]any{"dockerfilePath": "docker/Dockerfile.ci"}, true},
		{"buildFilter does not", map[string]any{"buildFilter": map[string]any{"paths": []string{"api/**"}}}, false},
		{"displayName does not", map[string]any{"displayName": "Just A Label"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := populatedService(t)
			call, cleanup := appsMCPClient(t, svc)
			defer cleanup()

			if got := getApp(t, svc.Client, "web").Spec.RestartedAt; got != "" {
				t.Fatalf("fixture already carries restartedAt %q", got)
			}
			args := map[string]any{"serviceId": "web"}
			for k, v := range tc.args {
				args[k] = v
			}
			call("update_service", args)

			restartedAt := getApp(t, svc.Client, "web").Spec.RestartedAt
			if tc.wantRebuild && restartedAt == "" {
				t.Fatalf("update_service %v did not trigger a build (restartedAt empty)", tc.args)
			}
			if !tc.wantRebuild && restartedAt != "" {
				t.Fatalf("update_service %v triggered a build it should not have (restartedAt %q)", tc.args, restartedAt)
			}
		})
	}
}

// TestUpdateServiceAutoscalingKeepsItsDisableCounterpart: the patch tool
// enables/updates autoscaling, and disable_autoscaling — a delete verb, not a
// setter — still turns it off. The PUT/DELETE split REST has survives the fold.
func TestUpdateServiceAutoscalingKeepsItsDisableCounterpart(t *testing.T) {
	svc, _ := populatedService(t)
	call, cleanup := appsMCPClient(t, svc)
	defer cleanup()

	call("update_service", map[string]any{
		"serviceId":   "web",
		"autoscaling": map[string]any{"minInstances": 2, "maxInstances": 6, "targetCPUPercent": 65},
	})
	if as := getApp(t, svc.Client, "web").Spec.Autoscaling; as == nil || !as.Enabled || as.MaxReplicas != 6 {
		t.Fatalf("update_service autoscaling = %#v", as)
	}
	// The enable call answers with the service, and the autoscaling view still
	// has its own reader.
	if view := call("get_autoscaling", map[string]any{"serviceId": "web"}); view["enabled"] != true {
		t.Fatalf("get_autoscaling after update_service = %#v", view)
	}
	call("disable_autoscaling", map[string]any{"serviceId": "web"})
	if as := getApp(t, svc.Client, "web").Spec.Autoscaling; as != nil && as.Enabled {
		t.Fatalf("disable_autoscaling left autoscaling enabled: %#v", as)
	}
}

// TestUpdateServiceRejectsInvalidValues: validation still happens per verb, and
// a rejected op fails the call — the caller gets the error instead of a
// half-applied patch silently reporting success.
func TestUpdateServiceRejectsInvalidValues(t *testing.T) {
	svc, _ := populatedService(t)
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_service",
		Arguments: map[string]any{
			"serviceId":               "web",
			"maxShutdownDelaySeconds": 9000, // outside the 1-300 range
		},
	})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("out-of-range maxShutdownDelaySeconds should be a tool error: %#v", res)
	}
	if got := getApp(t, svc.Client, "web").Spec.MaxShutdownDelaySeconds; got == nil || *got != 45 {
		t.Fatalf("rejected update still wrote maxShutdownDelaySeconds: %v", got)
	}
}

// TestUpdateServiceMatchesRESTPatchFieldForField is the adapter-parity check the
// fold has to keep true: MCP no longer has one tool per field, so the question
// "does MCP still reach what REST reaches" stops being obvious. For each folded
// setting it applies the change through update_service and through
// PATCH /v1/services/{id} on two identical fixtures and requires the resulting
// CR spec to be identical — same value, same field, same side effects. A
// dry-run case requires the same preview and no write on either; a refused
// case requires the same refusal and no write on either. Which settings each
// surface carries is not listed here: TestServicePatchFieldsReachBothSurfaces
// derives it from apps.ServicePatch.
func TestUpdateServiceMatchesRESTPatchFieldForField(t *testing.T) {
	tests := []struct {
		name     string
		mcpArgs  map[string]any
		restBody string
		dryRun   bool
		refusal  string
	}{
		{name: "displayName", mcpArgs: map[string]any{"displayName": "Customer API"}, restBody: `{"name":"Customer API"}`},
		{name: "repo", mcpArgs: map[string]any{"repo": "https://github.com/acme/next", "branch": "release"}, restBody: `{"repo":"https://github.com/acme/next","branch":"release"}`},
		{name: "image", mcpArgs: map[string]any{"image": "nginx:stable"}, restBody: `{"image":{"imagePath":"nginx:stable"}}`},
		{name: "rootDir", mcpArgs: map[string]any{"rootDir": "services/web"}, restBody: `{"rootDir":"services/web"}`},
		{name: "buildCommand", mcpArgs: map[string]any{"buildCommand": ""}, restBody: `{"serviceDetails":{"envSpecificDetails":{"buildCommand":""}}}`},
		{name: "startCommand", mcpArgs: map[string]any{"startCommand": "bin/server"}, restBody: `{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"bin/server"}}}`},
		{name: "dockerfilePath", mcpArgs: map[string]any{"dockerfilePath": "docker/Dockerfile.prod"}, restBody: `{"serviceDetails":{"envSpecificDetails":{"dockerfilePath":"docker/Dockerfile.prod"}}}`},
		{name: "healthCheckPath", mcpArgs: map[string]any{"healthCheckPath": "/livez"}, restBody: `{"serviceDetails":{"healthCheckPath":"/livez"}}`},
		{name: "preDeployCommand", mcpArgs: map[string]any{"preDeployCommand": "bin/seed"}, restBody: `{"serviceDetails":{"preDeployCommand":"bin/seed"}}`},
		{name: "maxShutdownDelaySeconds", mcpArgs: map[string]any{"maxShutdownDelaySeconds": 120}, restBody: `{"serviceDetails":{"maxShutdownDelaySeconds":120}}`},
		{name: "autoDeploy", mcpArgs: map[string]any{"autoDeploy": false}, restBody: `{"autoDeploy":"no"}`},
		{name: "notifyOnFail", mcpArgs: map[string]any{"notifyOnFail": "ignore"}, restBody: `{"notifyOnFail":"ignore"}`},
		{name: "cacheProfile", mcpArgs: map[string]any{"cacheProfile": "origin-controlled"}, restBody: `{"serviceDetails":{"cache":{"profile":"origin-controlled"}}}`},
		{name: "renderSubdomainPolicy", mcpArgs: map[string]any{"renderSubdomainPolicy": "disabled"}, restBody: `{"renderSubdomainPolicy":"disabled"}`},
		{name: "ipAllowList", mcpArgs: map[string]any{"ipAllowList": []map[string]any{{"cidrBlock": "198.51.100.0/24", "description": "vpn"}}},
			restBody: `{"serviceDetails":{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}}`},
		// Render's runtime change (w33/m973): docker to a native runtime with
		// its commands, alone where the stored command can start it, previewed,
		// echoed, and each refusal.
		{name: "runtime with commands", mcpArgs: map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"},
			restBody: `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`},
		{name: "runtime alone", mcpArgs: map[string]any{"runtime": "python"}, restBody: `{"serviceDetails":{"runtime":"python"}}`},
		{name: "runtime dryRun", mcpArgs: map[string]any{"runtime": "node", "buildCommand": "npm ci", "startCommand": "npm start"},
			restBody: `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"npm ci","startCommand":"npm start"}}}`, dryRun: true},
		{name: "runtime echo", mcpArgs: map[string]any{"runtime": "docker"}, restBody: `{"serviceDetails":{"runtime":"docker"}}`},
		{name: "runtime without a start command", mcpArgs: map[string]any{"runtime": "node", "startCommand": ""},
			restBody: `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"startCommand":""}}}`, refusal: "native runtime node requires startCommand"},
		{name: "runtime image on a repo", mcpArgs: map[string]any{"runtime": "image"},
			restBody: `{"serviceDetails":{"runtime":"image"}}`, refusal: "runtime image requires image and no repo"},
		{name: "runtime with a Dockerfile path", mcpArgs: map[string]any{"runtime": "node", "dockerfilePath": "Dockerfile"},
			restBody: `{"serviceDetails":{"runtime":"node","envSpecificDetails":{"dockerfilePath":"Dockerfile"}}}`, refusal: "dockerfile path only applies to a Dockerfile-built service"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mcpSvc, fixture := populatedService(t)
			args := map[string]any{"serviceId": "web"}
			for k, v := range tc.mcpArgs {
				args[k] = v
			}
			if tc.dryRun {
				args["dryRun"] = true
			}
			mcpRefusal, mcpAnswer := updateServiceAnswer(t, mcpSvc, args)
			viaMCP := getApp(t, mcpSvc.Client, "web").Spec

			restSvc, _ := populatedService(t)
			mux := http.NewServeMux()
			restSvc.RegisterREST(mux)
			path := "/v1/services/web"
			if tc.dryRun {
				path += "?dryRun=true"
			}
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest("PATCH", path, strings.NewReader(tc.restBody)))
			viaREST := getApp(t, restSvc.Client, "web").Spec

			if tc.refusal != "" {
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.refusal) {
					t.Fatalf("REST PATCH %s => %d %s, want a 400 saying %q", tc.restBody, rec.Code, rec.Body, tc.refusal)
				}
				var restErr struct{ Message string }
				if err := json.Unmarshal(rec.Body.Bytes(), &restErr); err != nil || mcpRefusal != restErr.Message {
					t.Fatalf("MCP refused with %q, REST with %q", mcpRefusal, restErr.Message)
				}
			} else {
				if rec.Code != http.StatusOK {
					t.Fatalf("REST PATCH %s => %d: %s", tc.restBody, rec.Code, rec.Body)
				}
				if mcpRefusal != "" {
					t.Fatalf("MCP update_service %v => %s", tc.mcpArgs, mcpRefusal)
				}
			}
			if tc.dryRun {
				var restAnswer map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &restAnswer); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(mcpAnswer["serviceDetails"], restAnswer["serviceDetails"]) {
					t.Errorf("dry-run previews differ:\n  MCP:  %v\n  REST: %v", mcpAnswer["serviceDetails"], restAnswer["serviceDetails"])
				}
			}
			if (tc.dryRun || tc.refusal != "") && !reflect.DeepEqual(viaMCP, fixture.Spec) {
				t.Errorf("a dry run or refusal wrote the service: %+v", viaMCP)
			}

			// restartedAt is a timestamp; compare its emptiness (did this field
			// trigger a build?) rather than the instant.
			mcpRebuilt, restRebuilt := viaMCP.RestartedAt != "", viaREST.RestartedAt != ""
			viaMCP.RestartedAt, viaREST.RestartedAt = "", ""
			if mcpRebuilt != restRebuilt {
				t.Errorf("build trigger differs: MCP rebuilt=%v, REST rebuilt=%v", mcpRebuilt, restRebuilt)
			}
			if !reflect.DeepEqual(viaMCP, viaREST) {
				mcpJSON, _ := json.Marshal(viaMCP)
				restJSON, _ := json.Marshal(viaREST)
				t.Errorf("MCP and REST disagree on %s:\n  MCP:  %s\n  REST: %s", tc.name, mcpJSON, restJSON)
			}
		})
	}
}

// updateServiceAnswer calls update_service and returns its refusal ("" when
// it was accepted) and its structured answer.
func updateServiceAnswer(t *testing.T, svc *Service, args map[string]any) (string, map[string]any) {
	t.Helper()
	ctx := context.Background()
	res, err := m836MCPClient(t, ctx, svc).CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: args})
	if err != nil {
		t.Fatalf("update_service: %v", err)
	}
	if res.IsError {
		var text strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text.WriteString(tc.Text)
			}
		}
		return text.String(), nil
	}
	out := map[string]any{}
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &out)
	return "", out
}

// --- w1/m74: the second fold (per-field update_* tools) ---

// TestUpdateServiceCarriesTheSecondFoldsFields covers what update_service_plan,
// update_idle_timeout, update_publish_path and update_cron_job used to own. Each
// is asserted alone, because the risk the fold adds is a field being written
// when the caller did not ask for it.
func TestUpdateServiceCarriesTheSecondFoldsFields(t *testing.T) {
	t.Run("idleTTLSeconds", func(t *testing.T) {
		svc, _ := populatedService(t)
		app := getApp(t, svc.Client, "web")
		app.Spec.Tier = "free"
		app.Spec.IdleTTLSeconds = 900 // a window an older bex stored
		if err := svc.Client.Update(context.Background(), app); err != nil {
			t.Fatalf("set free tier: %v", err)
		}
		call, cleanup := appsMCPClient(t, svc)
		defer cleanup()
		// Only 0 is accepted since w1/m1124, and it clears the stored window.
		call("update_service", map[string]any{"serviceId": "web", "idleTTLSeconds": 0})
		if got := getApp(t, svc.Client, "web").Spec.IdleTTLSeconds; got != 0 {
			t.Fatalf("idleTTLSeconds = %d, want 0", got)
		}
	})

	t.Run("plan", func(t *testing.T) {
		svc, _ := populatedService(t)
		call, cleanup := appsMCPClient(t, svc)
		defer cleanup()
		call("update_service", map[string]any{"serviceId": "web", "plan": "standard"})
		if got := getApp(t, svc.Client, "web").Spec.Tier; got != "standard" {
			t.Fatalf("plan = %q, want standard", got)
		}
	})

	t.Run("publishPath", func(t *testing.T) {
		a := repoApp("site", "https://github.com/x/site", "main")
		a.Spec.Type = "static_site"
		a.Spec.PublishPath = "dist"
		svc, _ := newService(nil, a)
		call, cleanup := appsMCPClient(t, svc)
		defer cleanup()
		call("update_service", map[string]any{"serviceId": "site", "publishPath": "build"})
		if got := getApp(t, svc.Client, "site").Spec.PublishPath; got != "build" {
			t.Fatalf("publishPath = %q, want build", got)
		}
	})

	t.Run("cron schedule and command", func(t *testing.T) {
		svc, _ := newService(nil, cronApp("nightly"))
		call, cleanup := appsMCPClient(t, svc)
		defer cleanup()
		call("update_service", map[string]any{"serviceId": "nightly", "schedule": "0 6 * * *", "command": "node daily.js"})
		spec := getApp(t, svc.Client, "nightly").Spec
		if spec.Schedule != "0 6 * * *" || spec.Command != "node daily.js" {
			t.Fatalf("cron fields = %q / %q", spec.Schedule, spec.Command)
		}
		// Changing only the schedule leaves the command alone — the pair shares
		// one verb, which is exactly where a fold can lose a field.
		call("update_service", map[string]any{"serviceId": "nightly", "schedule": "30 7 * * *"})
		spec = getApp(t, svc.Client, "nightly").Spec
		if spec.Schedule != "30 7 * * *" || spec.Command != "node daily.js" {
			t.Fatalf("schedule-only update disturbed the command: %q / %q", spec.Schedule, spec.Command)
		}
	})
}

// TestUpdateServiceDryRunChecksTheWholePatch pins update_service's dry-run to
// PATCH /v1/services/{id}'s (w5/m116): every field is checked and previewed,
// and nothing is written. Before, a dry-run could only preview a plan, so MCP
// refused the other fields rather than drop them silently as REST did.
func TestUpdateServiceDryRunChecksTheWholePatch(t *testing.T) {
	svc, _ := populatedService(t)
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	// A dry-run plan change previews and writes nothing.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: map[string]any{
		"serviceId": "web", "plan": "standard", "dryRun": true,
	}})
	if err != nil || res.IsError {
		t.Fatalf("dry-run plan preview: err=%v isError=%v", err, res != nil && res.IsError)
	}
	if got := getApp(t, svc.Client, "web").Spec.Tier; got == "standard" {
		t.Fatalf("dry run wrote the plan: %q", got)
	}

	// A dry run carrying another field previews it too, and still writes nothing.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: map[string]any{
		"serviceId": "web", "plan": "standard", "dryRun": true, "startCommand": "bin/other",
	}})
	if err != nil || res.IsError {
		t.Fatalf("dry-run with startCommand: err=%v isError=%v", err, res != nil && res.IsError)
	}
	var preview struct {
		ServiceDetails struct {
			EnvSpecificDetails map[string]any `json:"envSpecificDetails"`
		} `json:"serviceDetails"`
	}
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if details := preview.ServiceDetails.EnvSpecificDetails; details["startCommand"] != "bin/other" && details["dockerCommand"] != "bin/other" {
		t.Fatalf("preview command = %#v, want the proposed bin/other", details)
	}
	if got := getApp(t, svc.Client, "web").Spec.StartCommand; got != "bin/original" {
		t.Fatalf("dry run wrote startCommand: %q", got)
	}

	// An invalid field fails the dry-run exactly as it fails the real call.
	for _, dryRun := range []bool{true, false} {
		res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: map[string]any{
			"serviceId": "web", "dryRun": dryRun, "notifyOnFail": "sometimes",
		}})
		if err != nil || !res.IsError {
			t.Fatalf("dryRun=%v with an invalid notifyOnFail: err=%v isError=%v, want a refusal", dryRun, err, res != nil && res.IsError)
		}
	}

	// A dry run with no plan at all is a read-only reflect, as REST does.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: map[string]any{
		"serviceId": "web", "dryRun": true,
	}})
	if err != nil || res.IsError {
		t.Fatalf("bare dry run should reflect current state: err=%v isError=%v", err, res != nil && res.IsError)
	}
}

// TestUpdateServiceMCPAuthorizesBeforeAdapterValidation pins w34-routine/182:
// MCP update_service authorizes and resolves the target service before
// surfacing adapter-level validation errors (invalid/conflicting
// autoDeployTrigger, conflicting ipAllowList/ipAllowListCidrs) so unauthorized
// callers receive FORBIDDEN (with a denied audit row) and nonexistent targets
// receive NOT_FOUND, while authorized callers on an existing service still
// receive 400 bad request with zero allowed audit rows and zero mutations.
func TestUpdateServiceMCPAuthorizesBeforeAdapterValidation(t *testing.T) {
	ctx := listAuthzIdentityCtx()

	newEnv := func(t *testing.T, authz core.Checker) (*Service, *mcp.ClientSession, *captureAuditSink) {
		t.Helper()
		svc, _ := populatedService(t)
		sink := &captureAuditSink{}
		svc.Audit = sink
		svc.Authz = authz
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		st, ct := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, st, nil); err != nil {
			t.Fatalf("server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return svc, cs, sink
	}

	callTool := func(t *testing.T, cs *mcp.ClientSession, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "update_service", Arguments: args})
		if err != nil {
			t.Fatalf("update_service transport error: %v", err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}

	badCases := []struct {
		name      string
		extraArgs map[string]any
		wantErr   string
	}{
		{
			name:      "bogus autoDeployTrigger",
			extraArgs: map[string]any{"autoDeployTrigger": "bogus"},
			wantErr:   "autoDeployTrigger",
		},
		{
			name:      "both autoDeploy and autoDeployTrigger",
			extraArgs: map[string]any{"autoDeploy": true, "autoDeployTrigger": "commit"},
			wantErr:   "autoDeploy",
		},
		{
			name: "conflicting allowlist",
			extraArgs: map[string]any{
				"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
				"ipAllowListCidrs": []string{"1.2.3.4/32"},
			},
			wantErr: "ipAllowList and ipAllowListCidrs are set to conflicting values",
		},
	}

	buildArgs := func(serviceID string, dryRun bool, extra map[string]any) map[string]any {
		out := map[string]any{"serviceId": serviceID}
		if dryRun {
			out["dryRun"] = true
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	t.Run("denied caller gets FORBIDDEN and denied audit row", func(t *testing.T) {
		_, cs, sink := newEnv(t, denyAllAppsLists{})
		for _, dryRun := range []bool{false, true} {
			wantVerb := "apps.ApplyServicePatch"
			if dryRun {
				wantVerb = "apps.ApplyServicePatchDryRun"
			}
			for _, tc := range badCases {
				sink.events = nil
				isErr, text := callTool(t, cs, buildArgs("web", dryRun, tc.extraArgs))
				if !isErr || !strings.Contains(text, "FORBIDDEN") {
					t.Errorf("denied dryRun=%v %s => isErr=%v text=%q, want FORBIDDEN", dryRun, tc.name, isErr, text)
				}
				foundDenied := false
				for _, ev := range sink.events {
					if ev.Outcome == core.AuditDenied && ev.Verb == wantVerb {
						foundDenied = true
					}
					if ev.Outcome == core.AuditAllowed {
						t.Errorf("denied dryRun=%v %s emitted AuditAllowed: %+v", dryRun, tc.name, ev)
					}
				}
				if !foundDenied {
					t.Errorf("denied dryRun=%v %s: expected denied %s audit row, got %+v", dryRun, tc.name, wantVerb, sink.events)
				}
			}
		}
	})

	t.Run("viewer denied on real update but sees 400 on dryRun", func(t *testing.T) {
		_, cs, sink := newEnv(t, &relationChecker{allow: map[string]bool{core.RelCanView: true}})
		for _, tc := range badCases {
			sink.events = nil
			isErr, text := callTool(t, cs, buildArgs("web", false, tc.extraArgs))
			if !isErr || !strings.Contains(text, "FORBIDDEN") {
				t.Errorf("viewer write %s => isErr=%v text=%q, want FORBIDDEN", tc.name, isErr, text)
			}
			if len(sink.events) == 0 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != "apps.ApplyServicePatch" {
				t.Errorf("viewer write %s audit = %+v, want denied apps.ApplyServicePatch", tc.name, sink.events)
			}

			isErr, text = callTool(t, cs, buildArgs("web", true, tc.extraArgs))
			if !isErr || !strings.Contains(text, tc.wantErr) {
				t.Errorf("viewer dryRun %s => isErr=%v text=%q, want %q", tc.name, isErr, text, tc.wantErr)
			}
		}
	})

	t.Run("authorized caller on nonexistent service gets NOT_FOUND", func(t *testing.T) {
		_, cs, _ := newEnv(t, nil)
		for _, dryRun := range []bool{false, true} {
			for _, tc := range badCases {
				isErr, text := callTool(t, cs, buildArgs("srv-00000000000000000000", dryRun, tc.extraArgs))
				if !isErr || !strings.Contains(text, "NOT_FOUND") {
					t.Errorf("nonexistent dryRun=%v %s => isErr=%v text=%q, want NOT_FOUND", dryRun, tc.name, isErr, text)
				}
			}
		}
	})

	t.Run("authorized caller on existing service still gets 400 with zero allowed audit rows", func(t *testing.T) {
		svc, cs, sink := newEnv(t, nil)
		before := getApp(t, svc.Client, "web").Spec
		for _, dryRun := range []bool{false, true} {
			for _, tc := range badCases {
				sink.events = nil
				isErr, text := callTool(t, cs, buildArgs("web", dryRun, tc.extraArgs))
				if !isErr || !strings.Contains(text, tc.wantErr) {
					t.Errorf("authorized dryRun=%v %s => isErr=%v text=%q, want %q", dryRun, tc.name, isErr, text, tc.wantErr)
				}
				for _, ev := range sink.events {
					if ev.Outcome == core.AuditAllowed {
						t.Errorf("authorized refused dryRun=%v %s emitted AuditAllowed: %+v", dryRun, tc.name, ev)
					}
				}
			}
		}
		if after := getApp(t, svc.Client, "web").Spec; !reflect.DeepEqual(before, after) {
			t.Errorf("refused update_service mutated CR spec")
		}
	})
}
