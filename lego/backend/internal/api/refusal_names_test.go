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
	"maps"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// refusalWords is what a refusal says, without the code or the "bad request"
// a surface puts before it.
func refusalWords(o contractOutcome) string {
	text := o.detail
	var body struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(o.raw), &body) == nil && body.Message != "" {
		text = body.Message
	}
	if code, rest, ok := strings.Cut(text, ": "); ok && code == strings.ToUpper(code) {
		text = rest
	}
	return refusalSentence(text)
}

// A create, a scale and an environment write refuse an argument by the name the
// call sent it as, and a list's entry by its index or by its key once that
// passed the key rule, so a call that sends many knows which to correct
// (w34-routine/604, ADR006 § "A refusal names the field"). The whole sentence is
// compared, so none repeats a refused name, which can be a pasted secret.
func TestCreateScaleAndEnvironmentRefusalsNameTheArgument(t *testing.T) {
	c := newContractHarness(t)
	for name, spec := range map[string]appv1alpha1.AppSpec{
		"small":   {Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "free", Replicas: 1},
		"nightly": {Type: appv1alpha1.TypeCronJob, Image: "busybox:1", Tier: "starter", Schedule: "0 0 * * *", Command: "true"},
	} {
		app := sampleApp(name)
		app.Labels = map[string]string{core.LabelAppID: ids.New(ids.Service), core.LabelServiceName: name, core.LabelTenant: "tea-cli"}
		app.Spec = spec
		if err := c.base.Client.Create(context.Background(), app); err != nil {
			t.Fatal(err)
		}
	}
	group := c.envGroup()

	const pasted = "sk_live_pasted secret"
	type m = map[string]any
	with := func(base m, extra m) m {
		out := maps.Clone(base)
		maps.Copy(out, extra)
		return out
	}
	tool := func(name string, args m) func() contractOutcome {
		return func() contractOutcome { return c.tool(name, args) }
	}
	rest := func(method, path string, body any) func() contractOutcome {
		return func() contractOutcome { return c.rest(method, path, body) }
	}
	gql := func(query string, variables m) func() contractOutcome {
		return func() contractOutcome { return c.gql(query, variables) }
	}

	web := m{"name": "new", "runtime": "image", "image": "nginx:1", "dryRun": true}
	cron := m{"name": "new", "runtime": "image", "image": "busybox:1", "schedule": "0 0 * * *", "command": "true", "dryRun": true}
	site := m{"name": "new", "repo": "https://github.com/acme/site", "buildCommand": "", "dryRun": true}
	restWeb := m{"type": "web_service", "name": "new", "ownerId": "tea-cli", "image": m{"ownerId": "tea-cli", "imagePath": "nginx:1"}, "serviceDetails": m{"runtime": "image", "plan": "free"}}
	const (
		restCreate   = "/v1/services?dryRun=true"
		gqlWeb       = `ownerId:"tea-cli", name:"new", type:"web_service", image:"nginx:1", plan:"free", dryRun:true`
		gqlCreateEnv = `mutation($e: [EnvVarInput]) { createService(` + gqlWeb + `, envVars:$e) { id } }`
	)
	patchGQL := func(service string) string {
		if service != "" {
			return `mutation($e: [EnvironmentEnvVarPatchInput!], $f: [EnvironmentSecretFilePatchInput!]) { patchServiceEnvironment(serviceId:"` + service + `", saveMode:"save_only", envVars:$e, secretFiles:$f) { rolledOut } }`
		}
		return `mutation($e: [EnvGroupVarPatchInput!], $f: [EnvGroupSecretFilePatchInput!]) { patchEnvGroupEnvironment(id:"` + group + `", saveMode:"save_only", envVars:$e, secretFiles:$f) { revision } }`
	}

	badKey := []any{m{"key": "GOOD", "value": "1"}, m{"key": pasted, "value": "x"}}
	badFile := []any{m{"name": "good.txt", "content": "1"}, m{"name": pasted, "content": "x"}}
	noValue := []any{m{"key": "A", "value": "1"}, m{"key": "B"}}
	badFrom := []any{m{"key": "GOOD", "value": "1"}, m{"key": "NEW", "fromKey": pasted}}
	badFileFrom := []any{m{"name": "good.txt", "content": "1"}, m{"name": "new.txt", "fromName": pasted}}

	capWant := " must be 1 on the free plan"
	keyWant := "envVars[1].key: invalid environment variable name: use " + core.EnvKeyRule
	// The REST service create and the tools that relay it state Render's rule
	// (w7/m1100).
	createKeyWant := resourcemeta.ServiceCreateEnvKeyInvalid().Error()
	fileWant := "secretFiles[1].name: invalid secret file name: use " + core.SecretFileNameRule
	fromWant := strings.Replace(keyWant, "].key", "].fromKey", 1)
	fileFromWant := strings.Replace(fileWant, "].name", "].fromName", 1)
	valueWant := `environment variable "B": provide exactly one of value or generateValue`
	listWant := " applies only to web services and static sites; a cron_job has no public endpoint to restrict"
	office := []any{"203.0.113.0/24"}
	officeEntries := []any{m{"cidrBlock": "203.0.113.0/24", "description": "office"}}

	for _, tc := range []struct {
		name string
		send func() contractOutcome
		want string
	}{
		{"create_web_service replicas", tool("create_web_service", with(web, m{"plan": "free", "replicas": 2})), "replicas" + capWant},
		{"createService replicas", gql(`mutation { createService(`+gqlWeb+`, replicas:2) { id } }`, nil), "replicas" + capWant},
		{"POST /v1/services numInstances", rest("POST", restCreate, with(restWeb, m{"serviceDetails": m{"runtime": "image", "plan": "free", "numInstances": 2}})), "numInstances" + capWant},
		{"scale_service", tool("scale_service", m{"serviceId": "small", "numInstances": 2}), "numInstances" + capWant},
		{"scaleService", gql(`mutation { scaleService(id:"small", numInstances:2) { id } }`, nil), "numInstances" + capWant},
		{"POST scale", rest("POST", "/v1/services/small/scale", m{"numInstances": 2}), "numInstances" + capWant},

		{"create_web_service key", tool("create_web_service", with(web, m{"envVars": badKey})), "received response code 400: " + createKeyWant},
		{"create_cron_job key", tool("create_cron_job", with(cron, m{"envVars": badKey})), "received response code 400: " + createKeyWant},
		{"create_static_site key", tool("create_static_site", with(site, m{"envVars": badKey})), "received response code 400: " + createKeyWant},
		{"create_env_group key", tool("create_env_group", m{"name": "new", "envVars": badKey}), keyWant},
		{"update_env_vars key", tool("update_env_vars", m{"serviceId": "web", "envVars": badKey}), keyWant},
		{"patch_service_environment key", tool("patch_service_environment", m{"serviceId": "web", "saveMode": "save_only", "envVars": badKey}), keyWant},
		{"patch_service_environment one key at a revision", tool("patch_service_environment", m{"serviceId": "web", "saveMode": "save_only", "expectedEnvRevision": "r", "envVars": badKey[1:]}),
			strings.Replace(keyWant, "[1]", "[0]", 1)},
		{"patch_env_group_environment key", tool("patch_env_group_environment", m{"id": group, "saveMode": "save_only", "envVars": badKey}), keyWant},
		{"createService key", gql(gqlCreateEnv, m{"e": badKey}), keyWant},
		{"POST /v1/services key", rest("POST", restCreate, with(restWeb, m{"envVars": badKey})), createKeyWant},
		{"patchServiceEnvironment key", gql(patchGQL("web"), m{"e": badKey}), keyWant},
		{"PATCH environment key", rest("PATCH", "/v1/services/web/environment", m{"saveMode": "save_only", "envVars": badKey}), keyWant},
		{"patchEnvGroupEnvironment key", gql(patchGQL(""), m{"e": badKey}), keyWant},
		// The tool merges repeated keys before it patches; the index is still the
		// one the call sent.
		{"update_environment_variables key after a repeated one", tool("update_environment_variables", m{"serviceId": "web", "deploy": false,
			"envVars": []any{m{"key": "A", "value": "1"}, m{"key": "A", "value": "2"}, m{"key": pasted, "value": "x"}}}), strings.Replace(keyWant, "[1]", "[2]", 1)},

		{"patch_service_environment fromKey", tool("patch_service_environment", m{"serviceId": "web", "saveMode": "save_only", "envVars": badFrom}), fromWant},
		{"patchEnvGroupEnvironment fromKey", gql(patchGQL(""), m{"e": badFrom}), fromWant},
		{"patch_env_group_environment fromName", tool("patch_env_group_environment", m{"id": group, "saveMode": "save_only", "secretFiles": badFileFrom}), fileFromWant},

		{"create_web_service file", tool("create_web_service", with(web, m{"secretFiles": badFile})), fileWant},
		{"create_env_group file", tool("create_env_group", m{"name": "new", "secretFiles": badFile}), fileWant},
		{"patch_service_environment file", tool("patch_service_environment", m{"serviceId": "web", "saveMode": "save_only", "secretFiles": badFile}), fileWant},
		{"patch_env_group_environment file", tool("patch_env_group_environment", m{"id": group, "saveMode": "save_only", "secretFiles": badFile}), fileWant},
		{"createEnvGroup file", gql(`mutation($f: [EnvGroupSecretFileInput!]) { createEnvGroup(name:"new", ownerId:"tea-cli", secretFiles:$f) { id } }`, m{"f": badFile}), fileWant},
		{"POST /v1/env-groups file", rest("POST", "/v1/env-groups", m{"name": "new", "ownerId": "tea-cli", "secretFiles": badFile}), fileWant},
		{"patchServiceEnvironment file", gql(patchGQL("web"), m{"f": badFile}), fileWant},
		{"PATCH environment file", rest("PATCH", "/v1/services/web/environment", m{"saveMode": "save_only", "secretFiles": badFile}), fileWant},

		{"create_web_service value", tool("create_web_service", with(web, m{"envVars": noValue})), valueWant},
		{"create_cron_job value", tool("create_cron_job", with(cron, m{"envVars": noValue})), valueWant},
		{"create_static_site value", tool("create_static_site", with(site, m{"envVars": noValue})), valueWant},
		{"create_env_group value", tool("create_env_group", m{"name": "new", "envVars": noValue}), valueWant},
		{"update_env_vars value", tool("update_env_vars", m{"serviceId": "web", "envVars": noValue}), valueWant},
		{"patch_service_environment value", tool("patch_service_environment", m{"serviceId": "web", "saveMode": "save_only", "envVars": noValue}), valueWant},
		{"createService value", gql(gqlCreateEnv, m{"e": noValue}), valueWant},
		// The request schema refuses this one first, at the entry's path.
		{"POST /v1/services value", rest("POST", restCreate, with(restWeb, m{"envVars": noValue})), "invalid request body at /envVars/1"},
		{"PATCH environment value", rest("PATCH", "/v1/services/web/environment", m{"saveMode": "save_only", "envVars": noValue}), valueWant},

		{"create_env_group serviceIds", tool("create_env_group", m{"name": "new", "serviceIds": []any{"web", ""}}), "serviceIds[1] must be a service id"},
		{"createEnvGroup serviceIds", gql(`mutation { createEnvGroup(name:"new", ownerId:"tea-cli", serviceIds:[""]) { id } }`, nil), "serviceIds[0] must be a service id"},
		{"POST /v1/env-groups serviceIds", rest("POST", "/v1/env-groups", m{"name": "new", "ownerId": "tea-cli", "serviceIds": []any{""}}), "serviceIds[0] must be a service id"},

		{"create_project blank environment", tool("create_project", m{"name": "new", "environmentName": " "}), "environmentName: must not be blank"},
		{"create_project long environment", tool("create_project", m{"name": "new", "environmentName": strings.Repeat("a", 101)}), "environmentName must be at most 100 Unicode code points"},
		// REST and GraphQL take a list of environments, and name the entry at its
		// path.
		{"createProject environment", gql(`mutation { createProject(ownerId:"tea-cli", name:"new", environments:[{name:""}]) { id } }`, nil), "invalid request body at /environments/0/name"},
		{"POST /v1/projects environment", rest("POST", "/v1/projects", m{"ownerId": "tea-cli", "name": "new", "environments": []any{m{"name": ""}}}), "invalid request body at /environments/0/name"},

		{"create_static_site repo", tool("create_static_site", m{"name": "new", "buildCommand": "", "dryRun": true}), "received response code 400: repo is required when using service type: static_site"},
		{"createService static repo", gql(`mutation { createService(ownerId:"tea-cli", name:"new", type:"static_site", publishPath:"dist", dryRun:true) { id } }`, nil), "repo is required"},
		{"POST /v1/services static repo", rest("POST", restCreate, m{"type": "static_site", "name": "new", "ownerId": "tea-cli", "serviceDetails": m{"publishPath": "dist"}}), "repo is required when using service type: static_site"},

		{"update_service ipAllowListCidrs", tool("update_service", m{"serviceId": "nightly", "ipAllowListCidrs": office}), "ipAllowListCidrs" + listWant},
		{"update_service ipAllowListCidrs dry run", tool("update_service", m{"serviceId": "nightly", "ipAllowListCidrs": office, "dryRun": true}), "ipAllowListCidrs" + listWant},
		{"update_service ipAllowList", tool("update_service", m{"serviceId": "nightly", "ipAllowList": officeEntries}), "ipAllowList" + listWant},
		{"setServiceIpAllowList cidrs", gql(`mutation { setServiceIpAllowList(id:"nightly", cidrs:["203.0.113.0/24"]) { id } }`, nil), "cidrs" + listWant},
		{"setServiceIpAllowList entries", gql(`mutation($e: [IPAllowListEntryInput!]) { setServiceIpAllowList(id:"nightly", entries:$e) { id } }`, m{"e": officeEntries}), "entries" + listWant},
		{"PATCH ipAllowList", rest("PATCH", "/v1/services/nightly", m{"serviceDetails": m{"ipAllowList": officeEntries}}), "ipAllowList" + listWant},
		{"create_web_service ipAllowListEntries", tool("create_web_service", with(web, m{"type": "private_service", "ipAllowListEntries": officeEntries})),
			"ipAllowListEntries" + strings.Replace(listWant, "cron_job", "private_service", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.t = t
			before := c.snapshot()
			got := tc.send()
			if !got.refused || refusalWords(got) != tc.want {
				t.Errorf("refused %t %q, want %q\n%s", got.refused, refusalWords(got), tc.want, got.raw)
			}
			if strings.Contains(got.raw, "sk_live") {
				t.Errorf("the refusal repeats the name sent: %s", got.raw)
			}
			if after := c.snapshot(); !maps.EqualFunc(before, after, maps.Equal) {
				t.Errorf("the refusal changed the store:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
}

// TestAKeyWithALeadingDigitIsRefusedOnACreateAlone is w7/m1100: Render's
// service create takes no such key, nor a single "_" (w7/116), and a service
// that already has one still saves it, on every write that sends the list
// again.
func TestAKeyWithALeadingDigitIsRefusedOnACreateAlone(t *testing.T) {
	for _, key := range []string{"1A", "_"} {
		c := newContractHarness(t)
		envVars := []any{map[string]any{"key": key, "value": "x"}}
		for name, got := range map[string]contractOutcome{
			"PATCH environment": c.rest("PATCH", "/v1/services/web/environment", map[string]any{"saveMode": "save_only", "envVars": envVars}),
			"update_env_vars":   c.tool("update_env_vars", map[string]any{"serviceId": "web", "envVars": envVars}),
			"PUT env-vars":      c.rest("PUT", "/v1/services/web/env-vars", envVars),
		} {
			if got.refused {
				t.Errorf("%s with the key %s was refused: %s", name, key, got.raw)
			}
		}
		create := map[string]any{"type": "web_service", "name": "new", "ownerId": "tea-cli", "envVars": envVars,
			"image": map[string]any{"imagePath": "nginx:1", "ownerId": "tea-cli"}, "serviceDetails": map[string]any{"runtime": "image"}}
		if got := c.rest("POST", "/v1/services?dryRun=true", create); !got.refused || refusalWords(got) != resourcemeta.ServiceCreateEnvKeyInvalid().Error() {
			t.Errorf("POST /v1/services with the key %s answered %s, want Render's refusal", key, got.raw)
		}
	}
}
