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
	"strings"
	"testing"
)

// w5/m143: inputs Render's own Deploy-to-Render templates use but its
// published schema forbids — unquoted booleans as env values, capitalized
// plan names, a bare `envVars:` — validate, as on Render.
func TestBlueprintAcceptsRenderTemplateSpellings(t *testing.T) {
	stack := compileNumericEnvStack(t, `services:
  - type: web
    name: web
    runtime: go
    repo: https://github.com/bex-co/bex
    plan: Starter
    buildCommand: go build -o app .
    startCommand: ./app
    envVars:
      - key: DISABLE_SIGNUP
        value: true
      - key: TELEMETRY
        value: false
      - key: QUOTED
        value: "true"
  - type: worker
    name: worker
    runtime: go
    repo: https://github.com/bex-co/bex
    plan: free
    buildCommand: go build -o app .
    startCommand: ./app
    envVars:
`)
	if len(stack.services) != 2 {
		t.Fatalf("services = %d", len(stack.services))
	}
	web := stack.services[0]
	got := map[string]string{}
	for _, e := range web.req.Env {
		got[e.Name] = e.Value
	}
	for k, v := range map[string]string{"DISABLE_SIGNUP": "true", "TELEMETRY": "false", "QUOTED": "true"} {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if web.req.Plan != "starter" {
		t.Errorf("plan = %q, want starter", web.req.Plan)
	}
	if len(stack.services[1].req.Env) != 0 {
		t.Errorf("bare envVars = %+v, want none", stack.services[1].req.Env)
	}
}

// Render reads an unquoted true or false as its text wherever its schema
// wants a string: Render's app factory synced static sites with `buildCommand:
// true` for 19 days, and a third-party static site serves its `value: true`
// header (w8-routine/469). The text is the one authored, as go-yaml keeps it
// for a string field; a field typed boolean keeps the boolean.
func TestBlueprintBooleanInAStringFieldIsItsText(t *testing.T) {
	manifest := `services:
  - type: web
    name: site
    runtime: static
    repo: https://github.com/bex-co/bex
    buildCommand: true
    staticPublishPath: .
    autoDeploy: true
    headers:
      - path: /*
        name: Access-Control-Allow-Credentials
        value: true
      - path: /*
        name: X-Spelled
        value: True
  - type: web
    name: web
    runtime: go
    repo: https://github.com/bex-co/bex
    plan: free
    buildCommand: go build -o app .
    startCommand: false
    afterFirstDeployCommand: true
    autoDeploy: false
`
	source, problems := CompileBlueprintSource(manifest)
	if len(problems) != 0 {
		t.Fatalf("compiler refused: %+v", problems)
	}
	services := source.Value.(map[string]any)["services"].([]any)
	site, web := services[0].(map[string]any), services[1].(map[string]any)
	headers := site["headers"].([]any)
	for name, tc := range map[string]struct{ got, want any }{
		"site buildCommand":   {site["buildCommand"], "true"},
		"web startCommand":    {web["startCommand"], "false"},
		"web hook (an alias)": {web["initialDeployHook"], "true"},
		"first header value":  {headers[0].(map[string]any)["value"], "true"},
		"second header value": {headers[1].(map[string]any)["value"], "True"},
		"site autoDeploy":     {site["autoDeploy"], true},
		"web autoDeploy":      {web["autoDeploy"], false},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %#v, want %#v", name, tc.got, tc.want)
		}
	}

	stack := compileNumericEnvStack(t, manifest)
	static, server := stack.services[0].req, stack.services[1].req
	if static.BuildCommand != "true" || server.StartCommand != "false" {
		t.Errorf("build command %q, start command %q, want true and false", static.BuildCommand, server.StartCommand)
	}
	if len(static.Headers) != 2 || static.Headers[0].Value != "true" || static.Headers[1].Value != "True" {
		t.Errorf("headers = %+v, want values true and True", static.Headers)
	}
	if static.AutoDeploy == nil || !*static.AutoDeploy {
		t.Errorf("autoDeploy = %v, want true", static.AutoDeploy)
	}
}

// A boolean in an enum string field becomes its text too, which the enum
// then refuses with its own message; a boolean where the schema wants
// neither a string nor a boolean keeps its type error.
func TestBlueprintBooleanTextStillMeetsTheFieldsSchema(t *testing.T) {
	_, problems := CompileBlueprintSource(`services:
  - type: web
    name: web
    runtime: true
    repo: https://github.com/bex-co/bex
    plan: free
    buildCommand: go build -o app .
    startCommand: ./app
    numInstances: true
`)
	got := map[string]string{}
	for _, problem := range problems {
		got[problem.Path] = problem.Message
	}
	if message := got["#/services/0/runtime"]; !strings.Contains(message, "value must be one of") || !strings.Contains(message, "'go'") {
		t.Errorf("runtime: true reads %q, want the runtime enum's refusal (all: %+v)", message, problems)
	}
	if message := got["#/services/0/numInstances"]; !strings.Contains(message, "got boolean, want integer") {
		t.Errorf("numInstances: true reads %q, want its type refusal (all: %+v)", message, problems)
	}
	if len(problems) != 2 {
		t.Errorf("problems = %+v, want the two", problems)
	}
}

// Render's templates annotate env vars with deploy-time prompt metadata its
// published schema does not list (displayName, description, sensitive,
// required); Render accepts and ignores it, and so does bex. The same key
// elsewhere is still a schema refusal.
func TestBlueprintIgnoresRenderTemplateEnvMetadata(t *testing.T) {
	stack := compileNumericEnvStack(t, numericEnvService(`      - key: OPENAI_API_KEY
        sync: false
        displayName: OpenAI API key
        description: Used for completions
        sensitive: true
        required: true
      - key: MODE
        value: prod
        description: Run mode
`))
	got := map[string]string{}
	for _, e := range stack.services[0].req.Env {
		got[e.Name] = e.Value
	}
	if got["MODE"] != "prod" {
		t.Errorf("env = %+v, want MODE=prod", got)
	}
	if _, _, problems := CompileBlueprintIR(`services:
  - type: web
    name: web
    runtime: go
    repo: https://github.com/bex-co/bex
    plan: free
    description: not a service field
    buildCommand: go build -o app .
    startCommand: ./app
`); len(problems) == 0 {
		t.Fatal("description outside an env var should stay a schema refusal")
	}
}
