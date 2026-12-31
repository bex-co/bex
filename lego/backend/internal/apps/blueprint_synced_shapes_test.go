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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
)

// w8-routine/m998: Render's published schema refuses four shapes its server
// syncs, as its public GitHub deployment records show: an unquoted Postgres
// version, an env group with no envVars, an unknown key on an envVars entry or
// in its fromService, and an empty build command on a Docker service.

// atEveryNesting is a file's resources at each place a Blueprint declares
// them: the root, ungrouped and a project's environment. prefix is what the
// path of a resource list there starts with, and lines how many lines are
// above it.
func atEveryNesting(resources string) map[string]struct {
	manifest, prefix string
	lines            int
} {
	indented := func(by string) string {
		return by + strings.ReplaceAll(strings.TrimSuffix(resources, "\n"), "\n", "\n"+by) + "\n"
	}
	type placed = struct {
		manifest, prefix string
		lines            int
	}
	return map[string]placed{
		"root":        {resources, "", 0},
		"ungrouped":   {"ungrouped:\n" + indented("  "), "ungrouped.", 1},
		"environment": {"projects:\n  - name: shop\n    environments:\n      - name: production\n" + indented("        "), "projects[0].environments[0].", 4},
	}
}

const syncedShapeAPI = `services:
  - {type: web, name: api, runtime: image, image: {url: "nginx:1.27"}}
  - type: web
    name: site
    runtime: image
    image: {url: "nginx:1.27"}
    envVars:
      - key: API_URL
        fromService:
          type: web
          name: api
          property: host
`

func TestBlueprintShapesRenderSyncsValidateAtEveryNesting(t *testing.T) {
	type warning struct {
		path, message string
		line          int
	}
	for _, tc := range []struct {
		name, resources string
		warnings        []warning
	}{
		{"an unquoted Postgres version", "databases:\n  - {name: db, plan: basic-256mb, postgresMajorVersion: 16, ipAllowList: []}\n", nil},
		{"an env group with no envVars", "envVarGroups:\n  - name: shared\nservices:\n  - {type: web, name: api, runtime: image, image: {url: \"nginx:1.27\"}, envVars: [{fromGroup: shared}]}\n", nil},
		{"prefix and suffix in fromService", syncedShapeAPI + "          prefix: \"https://\"\n          suffix: /v1\n", []warning{
			{"services[1].envVars[0].fromService.prefix", `"prefix" does nothing here; the variable gets the service's host`, 13},
			{"services[1].envVars[0].fromService.suffix", `"suffix" does nothing here; the variable gets the service's host`, 14},
		}},
		{"transform beside fromService", syncedShapeAPI + "        transform: uppercase\n", []warning{
			{"services[1].envVars[0].transform", `"transform" does nothing here; the variable gets the service's host`, 13},
		}},
		{"an empty build command on Docker", "services:\n  - {type: web, name: api, runtime: docker, repo: https://github.com/bex-co/bex, buildCommand: \"\", startCommand: \"\"}\n", nil},
	} {
		for nesting, file := range atEveryNesting(tc.resources) {
			t.Run(tc.name+"/"+nesting, func(t *testing.T) {
				svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
				v, err := svc.ValidateBlueprint(context.Background(), "", file.manifest, "")
				if err != nil || !v.Valid || v.Plan == nil {
					t.Fatalf("validate = %+v, %v; want valid", v, err)
				}
				if len(v.warnings) != len(tc.warnings) {
					t.Fatalf("warnings = %+v, want %d", v.warnings, len(tc.warnings))
				}
				for i, want := range tc.warnings {
					got := v.warnings[i]
					if got.Error != want.message || got.Path == nil || *got.Path != file.prefix+want.path || got.Line == nil || *got.Line != want.line+file.lines {
						t.Errorf("warning %d = %q at %v, want %q at %s, line %d", i, got.Error, ptrValue(got.Path), want.message, file.prefix+want.path, want.line+file.lines)
					}
				}
			})
		}
	}
}

// The three validation surfaces answer alike, and refuse what each shape is
// next to.
func TestBlueprintShapesRenderSyncsOnEverySurface(t *testing.T) {
	svc, _ := versionedBlueprintService()
	docker := "services:\n  - {type: web, name: api, runtime: docker, repo: https://github.com/bex-co/bex, buildCommand: %s}\n"
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		for manifest, valid := range map[string]bool{
			"databases:\n  - {name: db, plan: basic-256mb, postgresMajorVersion: 16}\n":     true,
			"databases:\n  - {name: db, plan: basic-256mb, postgresMajorVersion: 99}\n":     false,
			"databases:\n  - {name: db, plan: basic-256mb, postgresMajorVersion: \"99\"}\n": false,
			"envVarGroups:\n  - name: shared\n":                                             true,
			"envVarGroups:\n  - envVars: []\n":                                              false,
			syncedShapeAPI + "          prefix: \"https://\"\n":                             true,
			syncedShapeAPI + "        transform: uppercase\n":                               true,
			strings.Replace(syncedShapeAPI, "property: host", "proprety: host", 1):          false,
			fmt.Sprintf(docker, `""`):                                                       true,
			fmt.Sprintf(docker, "npm install"):                                              false,
		} {
			t.Run(surface.name, func(t *testing.T) {
				if out := surface.validate(t, manifest); out["valid"] != valid {
					t.Errorf("valid = %v, want %t: %+v\n%s", out["valid"], valid, out, manifest)
				}
			})
		}
	}
}

// A number is the text written wherever the schema wants a string, as go-yaml
// decodes one into a string field, and stays a number elsewhere.
func TestBlueprintNumberInAStringFieldIsItsText(t *testing.T) {
	manifest := `services:
  - type: web
    name: web
    runtime: go
    repo: https://github.com/bex-co/bex
    branch: 0123
    plan: starter
    numInstances: 2
    buildCommand: 3.10
    startCommand: 0x1F
    domains: [1_000]
    envVars:
      - {key: PYTHON_VERSION, value: 3.10}
  - type: web
    name: site
    runtime: static
    repo: https://github.com/bex-co/bex
    staticPublishPath: 08
    headers:
      - {path: /*, name: X-XSS-Protection, value: 0}
      - {path: /*, name: X-Long, value: 123456789012345678901234567890}
databases:
  - {name: db, plan: basic-256mb, postgresMajorVersion: 16, diskSizeGB: 10}
`
	source, problems := CompileBlueprintSource(manifest)
	if len(problems) != 0 {
		t.Fatalf("compiler refused: %+v", problems)
	}
	root := source.Value.(map[string]any)
	at := func(location string) any { return blueprintInstanceAt(root, strings.Split(location, "/")) }
	for location, want := range map[string]any{
		"services/0/branch":                "0123",
		"services/0/buildCommand":          "3.10",
		"services/0/startCommand":          "0x1F",
		"services/0/domains/0":             "1_000",
		"services/0/numInstances":          int64(2),
		"services/0/envVars/0/value":       3.1, // its text is w8-routine/470's question
		"services/1/staticPublishPath":     "08",
		"services/1/headers/0/value":       "0",
		"services/1/headers/1/value":       "123456789012345678901234567890",
		"databases/0/postgresMajorVersion": "16",
		"databases/0/diskSizeGB":           int64(10),
	} {
		if got := at(location); got != want {
			t.Errorf("%s = %#v, want %#v", location, got, want)
		}
	}

	svc, _ := versionedBlueprintService()
	if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: "databases:\n  - {name: db, plan: basic-256mb, postgresMajorVersion: 16}\n"}); err != nil {
		t.Fatal(err)
	}
	if created := (&pushWorkspace{svc: svc}).database(t, "db"); created.Spec.Version != "16" {
		t.Errorf("the sync created a database on version %q, want 16", created.Spec.Version)
	}
}

// The text still meets the field's schema, and a number where the schema wants
// no string keeps its refusal, the one for a number JSON cannot spell included.
func TestBlueprintNumberTextStillMeetsTheFieldsSchema(t *testing.T) {
	version := func(value string) []BlueprintSourceProblem {
		_, problems := CompileBlueprintSource("databases:\n  - {name: db, postgresMajorVersion: " + value + "}\n")
		return problems
	}
	unquoted, quoted := version("99"), version(`"99"`)
	if len(unquoted) != 1 || !strings.Contains(unquoted[0].Message, "value must be one of") || !slices.Equal(unquoted, quoted) {
		t.Errorf("99 is refused with %+v, want the enum's refusal %+v", unquoted, quoted)
	}
	for value, want := range map[string]string{
		`"2"`:  "got string, want integer",
		"0x2":  "Blueprint numbers must use JSON decimal syntax",
		"08":   "Blueprint contains an invalid integer",
		".inf": "Blueprint numbers must be finite JSON numbers",
	} {
		_, problems := CompileBlueprintSource("services:\n  - {type: web, name: web, runtime: docker, numInstances: " + value + "}\n")
		if len(problems) != 1 || problems[0].Path != "#/services/0/numInstances" || !strings.Contains(problems[0].Message, want) || problems[0].Line != 2 {
			t.Errorf("numInstances: %s is refused with %+v, want %q at the field", value, problems, want)
		}
	}
	// An env value's own number rules stand.
	if _, problems := CompileBlueprintSource(numericEnvService("      - {key: A, value: 0x2}\n")); len(problems) != 1 || !strings.Contains(problems[0].Message, "JSON decimal syntax") {
		t.Errorf("an env value 0x2 is refused with %+v", problems)
	}
}

// A group that is only a name is the group `envVars: []` declares: a sync
// creates it empty and leaves the variables it is given afterwards.
func TestBlueprintEnvGroupWithoutEnvVarsIsEmpty(t *testing.T) {
	requireOneProblem(t, "envVarGroups:\n  - envVars: []\n", "BLUEPRINT_SCHEMA_INVALID", "#/envVarGroups/0", "missing property 'name'")
	const service = "services:\n  - {name: app, type: web, runtime: image, image: {url: nginx:1}, envVars: [{fromGroup: shared}]}\n"
	for name, group := range map[string]string{
		"no envVars":    "envVarGroups:\n  - name: shared\n",
		"empty envVars": "envVarGroups:\n  - {name: shared, envVars: []}\n",
		"bare envVars":  "envVarGroups:\n  - name: shared\n    envVars:\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			groups := w.svc.EnvGroups.(*envgroups.Service)
			w.mustSyncAsAdmin(t, group+service)
			ids, err := groups.GroupIDsByName(asMember("admin"))
			if err != nil || ids["shared"] == "" {
				t.Fatalf("groups = %v, %v; want shared", ids, err)
			}
			if linked, err := groups.LinkedGroupNames(asMember("admin"), w.app(t, "app")); err != nil || !slices.Equal(linked, []string{"shared"}) {
				t.Fatalf("app is linked to %v, %v; want shared", linked, err)
			}
			if _, err := groups.SetEnvGroupVar(asMember("admin"), ids["shared"], "KEY", "kept"); err != nil {
				t.Fatal(err)
			}
			w.mustSyncAsAdmin(t, group+service)
			if value, found, err := groups.GroupEnvValue(asMember("admin"), "shared", "KEY"); err != nil || !found || value != "kept" {
				t.Errorf("after a second sync KEY = %q, %t, %v; want kept", value, found, err)
			}
		})
	}
}

// Each ignored key's warning says what the variable gets without it, and never
// a value.
func TestBlueprintIgnoredKeyWarningsSayWhatTheVariableGets(t *testing.T) {
	const manifest = `envVarGroups:
  - name: shared
    envVars:
      - {key: MODE, value: prod, scope: runtime}
databases:
  - {name: db, plan: basic-256mb}
services:
  - {type: keyvalue, name: cache, plan: starter, ipAllowList: []}
  - {type: web, name: api, runtime: image, image: {url: "nginx:1.27"}, envVars: [{key: TOKEN, value: t}]}
  - type: web
    name: site
    runtime: image
    image: {url: "nginx:1.27"}
    envVars:
      - {key: A, fromSecret: {name: vault, issued: 2024-02-01}}
      - {key: B, value: s3cret, "scope: x": 1}
      - {key: C, generateValue: true, length: 32}
      - {key: D, sync: false, placeholder: sk-…}
      - {key: E, fromDatabase: {name: db, property: connectionString}, transform: x}
      - {key: F, fromService: {type: web, name: api, envVarKey: TOKEN, default: x}}
      - {key: G, fromService: {type: keyvalue, name: cache, property: connectionString, value: x}}
      - {fromGroup: shared, prefix: APP_}
      - {key: H, value: v, description: a prompt, displayName: H, sensitive: true, required: true}
`
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("validate = %+v, %v; want valid", v, err)
	}
	var got []string
	for _, w := range v.warnings {
		got = append(got, fmt.Sprintf("%d %s", *w.Line, w.Error))
	}
	want := []string{
		`4 "scope" does nothing here; the variable gets its declared value`,
		`15 "fromSecret" does nothing here; the variable is set to an empty value`,
		`16 "scope: x" does nothing here; the variable gets its declared value`,
		`17 "length" does nothing here; the variable gets a generated value`,
		`18 "placeholder" does nothing here; the entry is read without it`,
		`19 "transform" does nothing here; the variable gets the database's connectionString`,
		`20 "default" does nothing here; the variable gets the service's "TOKEN"`,
		`21 "value" does nothing here; the variable gets the Key Value instance's connectionString`,
		`22 "prefix" does nothing here; the entry links the environment group`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("warnings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The variable gets what it gets without the ignored keys: the service's plain
// host.
func TestBlueprintIgnoredKeyChangesNoValue(t *testing.T) {
	value := func(manifest string) string {
		w := newPushWorkspace(t)
		w.mustSyncAsAdmin(t, manifest)
		for _, env := range w.app(t, "site").Spec.Env {
			if env.Name == "API_URL" {
				return env.Value
			}
		}
		t.Fatalf("site has no API_URL:\n%s", manifest)
		return ""
	}
	plain := value(syncedShapeAPI)
	if !strings.HasPrefix(plain, "api") || strings.ContainsAny(plain, ":/") {
		t.Fatalf("API_URL = %q, want a plain host", plain)
	}
	if got := value(syncedShapeAPI + "          prefix: \"https://\"\n          suffix: /v1\n        transform: uppercase\n"); got != plain {
		t.Errorf("with ignored keys API_URL = %q, want %q", got, plain)
	}
}

// A created Blueprint's plan carries the warnings as its notices.
func TestBlueprintIgnoredKeyIsAPlanNotice(t *testing.T) {
	svc, _, ctx := newOnboardingService(t, syncedShapeAPI+"          prefix: \"https://\"\n")
	res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
	if err != nil || res.PlanningOutcome != PlanningPlanned || len(res.Notices) != 1 {
		t.Fatalf("plan = %+v, %v; want planned with one notice", res, err)
	}
	if n := res.Notices[0]; n.Severity != "warning" || n.Path == nil || *n.Path != "services[1].envVars[0].fromService.prefix" ||
		n.Line == nil || *n.Line != 13 || n.Column == nil || *n.Column != 11 {
		t.Errorf("notice = %+v, want a warning at the key", n)
	}
}

// The preview answers the warnings on every surface, and the page of a planned
// sync lists them (w8-routine/601): while the plan waits and once it applied, to
// a reader who may read the file, since a warning can name a variable.
func TestBlueprintIgnoredKeyWarnsOnThePreviewAndTheSyncsPage(t *testing.T) {
	for name, tc := range map[string]struct{ file, want string }{
		"an ignored key": {syncedShapeAPI + "          prefix: \"https://\"\n",
			`[map[column:11 line:13 message:"prefix" does nothing here; the variable gets the service's host path:services[1].envVars[0].fromService.prefix severity:warning]]`},
		"no warning": {syncedShapeAPI, "[]"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, tc.file)
			schema := blueprintSchema(t, svc)
			read := func(query string, field ...string) string {
				t.Helper()
				out := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
				if len(out.Errors) > 0 {
					t.Fatalf("%s: %v", query, out.Errors)
				}
				got := out.Data
				for _, f := range field {
					got = got.(map[string]any)[f]
				}
				return fmt.Sprint(got)
			}
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/preview",
				strings.NewReader(`{"ownerId":"tea-a","repo":"https://github.com/a/app","branch":"main"}`)).WithContext(ctx))
			tool, err := blueprintMCPSession(t, svc, ctx).CallTool(ctx, &mcp.CallToolParams{Name: "preview_blueprint", Arguments: map[string]any{"repo": "https://github.com/a/app", "branch": "main"}})
			if err != nil || tool.IsError {
				t.Fatalf("preview_blueprint = %+v, %v", tool, err)
			}
			structured, _ := json.Marshal(tool.StructuredContent)
			for surface, raw := range map[string][]byte{"REST": rec.Body.Bytes(), "MCP": structured} {
				var preview struct {
					Found   bool             `json:"found"`
					Notices []map[string]any `json:"notices"`
				}
				if err := json.Unmarshal(raw, &preview); err != nil || !preview.Found || fmt.Sprint(preview.Notices) != tc.want {
					t.Errorf("the %s preview = %s, %v; want the notices %s", surface, raw, err, tc.want)
				}
			}
			if got := read(`{ blueprintPreview(repo:"https://github.com/a/app", branch:"main", ownerId:"tea-a") { notices { severity message path line column } } }`,
				"blueprintPreview", "notices"); got != tc.want {
				t.Errorf("the GraphQL preview warns %s, want %s", got, tc.want)
			}
			res, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "stack", OwnerID: "tea-a", Source: RenderBlueprintSource{Repo: "https://github.com/a/app"}})
			if err != nil || res.Sync == nil {
				t.Fatalf("plan = %+v, %v", res, err)
			}
			page := func() string {
				t.Helper()
				return read(fmt.Sprintf(`{ blueprintSync(id:%q, syncId:%q, ownerId:"tea-a") { warnings { severity message path line column } } }`, res.Blueprint.ID, res.Sync.ID), "blueprintSync", "warnings")
			}
			if got := page(); got != tc.want {
				t.Errorf("the waiting plan's page warns %s, want %s", got, tc.want)
			}
			svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
			if got := page(); got != "[]" {
				t.Errorf("a reader without the file reads %s, want no warning", got)
			}
			svc.Authz = nil
			if _, err := svc.ApproveBlueprint(ctx, res.Blueprint.ID, "tea-a", res.Sync.ID, nil); err != nil {
				t.Fatal(err)
			}
			if got := page(); got != tc.want {
				t.Errorf("the applied sync's page warns %s, want %s", got, tc.want)
			}
		})
	}
}

// A refusal that a misspelled key explains names the key.
func TestBlueprintRefusalNamesAMisspelledEnvKey(t *testing.T) {
	for _, tc := range []struct{ name, entry, message string }{
		{"property", "{key: A, fromService: {type: web, name: web, proprety: host}}", `envVars["A"]: fromService needs a property (host, port, hostport) or an envVarKey; unknown key "proprety"`},
		{"fromService's name", "{key: A, fromService: {type: web, nmae: web, property: host}}", `missing property 'name'; unknown key "nmae"`},
		{"key", "{kye: A, value: v, scope: x}", `missing property 'key'; unknown keys "kye", "scope"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
			manifest := numericEnvService("      - " + tc.entry + "\n")
			v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
			if err != nil || v.Valid || len(v.Errors) != 1 {
				t.Fatalf("validate = %+v, %v; want one refusal", v, err)
			}
			if e := v.Errors[0]; !strings.HasSuffix(e.Error, tc.message) || e.Path == nil || !strings.HasPrefix(*e.Path, "services[0].envVars[0]") {
				t.Errorf("refusal %q at %v, want %q at the entry", e.Error, ptrValue(e.Path), tc.message)
			}
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err == nil || !strings.HasSuffix(err.Error(), tc.message) {
				t.Errorf("a sync answers %v, want %q", err, tc.message)
			}
		})
	}
}

// Only an envVars entry and its fromService ignore an unknown key, and only one
// no form of entry has: every other object stays closed.
func TestBlueprintUnknownKeysElsewhereAreRefused(t *testing.T) {
	const service = "services:\n  - {type: web, name: web, runtime: docker, "
	const static = "services:\n  - {type: web, name: site, runtime: static, repo: https://github.com/bex-co/bex, staticPublishPath: ., "
	for name, tc := range map[string]struct{ manifest, path, key string }{
		"a service":                 {service + "prefix: x}\n", "#/services/0/prefix", "prefix"},
		"a static site's plan":      {static + "plan: free}\n", "#/services/0/plan", "plan"},
		"a route":                   {static + "routes: [{type: redirect, source: /a, destination: /b, status: 301}]}\n", "#/services/0/routes/0/status", "status"},
		"a header":                  {static + "headers: [{path: /*, name: X, value: y, prefix: z}]}\n", "#/services/0/headers/0/prefix", "prefix"},
		"fromDatabase":              {service + "envVars: [{key: A, fromDatabase: {name: db, property: host, prefix: x}}]}\n", "#/services/0/envVars/0/fromDatabase/prefix", "prefix"},
		"an env group":              {"envVarGroups:\n  - {name: g, envVars: [], prefix: x}\n", "#/envVarGroups/0/prefix", "prefix"},
		"a build source's entry":    {"buildSources:\n  - {name: b, git: {repo: https://github.com/bex-co/bex, runtime: node, envVars: [{key: A, value: b, prefix: x}]}}\n", "#/buildSources/0/git/envVars/0/prefix", "prefix"},
		"value beside fromService":  {service + "envVars: [{key: A, value: x, fromService: {type: web, name: web, property: host}}]}\n", "#/services/0/envVars/0/value", "value"},
		"fromGroup in an env group": {"envVarGroups:\n  - {name: g, envVars: [{key: A, value: b, fromGroup: h}]}\n", "#/envVarGroups/0/envVars/0/fromGroup", "fromGroup"},
	} {
		t.Run(name, func(t *testing.T) {
			requireOneProblem(t, tc.manifest, "BLUEPRINT_SCHEMA_INVALID", tc.path, "additional properties '"+tc.key+"' not allowed")
		})
	}
	requireOneProblem(t, service+"envVars: [{key: A, value: x, scope: a, scope: b}]}\n", "BLUEPRINT_DUPLICATE_KEY", "#/services/0/envVars/0/scope", `duplicate key "scope"`)
}

// The keys an entry reads are the pinned schema's, so a re-pin that adds one is
// never ignored.
func TestBlueprintEnvKeysAreTheSchemas(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(blueprintEnvKeys().entry)), []string{"fromDatabase", "fromGroup", "fromService", "generateValue", "key", "previewValue", "sync", "value"}; !slices.Equal(got, want) {
		t.Errorf("an entry reads %v, want %v", got, want)
	}
	if got, want := slices.Sorted(maps.Keys(blueprintEnvKeys().fromService)), []string{"envVarKey", "name", "property", "type"}; !slices.Equal(got, want) {
		t.Errorf("fromService reads %v, want %v", got, want)
	}
}

func TestBlueprintIgnoredKeyWarningsAreListedUpToALimit(t *testing.T) {
	warned := func(n int) []BlueprintValidationError {
		source, problems := CompileBlueprintSource(blueprintOf(1, func(int) string { return listOf("envVars", n, "{key: A, value: b, scope: c}") }))
		if len(problems) != 0 {
			t.Fatal(problems[0])
		}
		return blueprintIgnoredKeyWarnings(source)
	}
	if got := warned(blueprintMaxProblems); len(got) != blueprintMaxProblems || got[blueprintMaxProblems-1].Path == nil {
		t.Errorf("%d ignored keys give %d warnings", blueprintMaxProblems, len(got))
	}
	if got := warned(blueprintMaxProblems + 1); len(got) != blueprintMaxProblems+1 || got[blueprintMaxProblems].Error != "only the first 100 of 101 keys that do nothing are listed" {
		t.Errorf("%d ignored keys give %d warnings, last %+v", blueprintMaxProblems+1, len(got), got[len(got)-1])
	}
}

// A field the service's build strategy does not read is left out when empty,
// and refused with a value.
func TestBlueprintEmptyFieldTheBuildDoesNotRead(t *testing.T) {
	const (
		docker = "type: web, name: api, runtime: docker, repo: https://github.com/bex-co/bex"
		image  = `type: web, name: api, runtime: image, image: {url: "nginx:1.27"}`
		native = "type: web, name: api, runtime: go, repo: https://github.com/bex-co/bex, startCommand: ./app, buildCommand: go build"
	)
	for _, tc := range []struct{ name, service, field string }{
		{"buildCommand on Docker", docker, "buildCommand"},
		{"buildCommand under the env alias", strings.Replace(docker, "runtime:", "env:", 1), "buildCommand"},
		{"buildCommand on a buildpack build", docker + ", x-bex: {builder: buildpack}", "buildCommand"},
		{"buildCommand on an image", image, "buildCommand"},
		{"dockerfilePath on an image", image, "dockerfilePath"},
		{"dockerContext on an image", image, "dockerContext"},
		{"dockerCommand on a native runtime", native, "dockerCommand"},
		{"dockerfilePath on a native runtime", native, "dockerfilePath"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := func(value string) string {
				return "services:\n  - {" + tc.service + ", " + tc.field + ": " + value + "}\n"
			}
			for _, empty := range []string{`""`, "null"} {
				source, problems := CompileBlueprintSource(file(empty))
				if len(problems) != 0 {
					t.Fatalf("%s: %s is refused: %+v", tc.field, empty, problems)
				}
				if value, declared := blueprintInstanceAt(source.Value, []string{"services", "0"}).(map[string]any)[tc.field]; declared {
					t.Errorf("%s: %s is still declared as %#v", tc.field, empty, value)
				}
			}
			requireOneProblem(t, file("npm install"), "BLUEPRINT_CAPABILITY_INCOMPATIBLE", "#/services/0/"+tc.field, tc.field)
		})
	}
	// Where the build reads it, an empty one is a declared value.
	source, problems := CompileBlueprintSource("services:\n  - {type: web, name: site, runtime: static, repo: https://github.com/bex-co/bex, staticPublishPath: ., buildCommand: \"\"}\n  - {type: web, name: api, runtime: docker, repo: https://github.com/bex-co/bex, dockerCommand: \"\"}\n")
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	for i, field := range []string{"buildCommand", "dockerCommand"} {
		if value, declared := blueprintInstanceAt(source.Value, []string{"services", fmt.Sprint(i)}).(map[string]any)[field]; !declared || value != "" {
			t.Errorf("services[%d].%s = %#v, declared %t; want the empty value kept", i, field, value, declared)
		}
	}
	requireRefused(t, "buildSources:\n  - {name: b, git: {repo: https://github.com/bex-co/bex, runtime: docker}}\nservices:\n  - {type: web, name: api, buildSource: b, buildCommand: \"\"}\n", "#/services/0/buildCommand")
}

func requireRefused(t *testing.T, manifest, path string) {
	t.Helper()
	if _, problems := CompileBlueprintSource(manifest); !slices.ContainsFunc(problems, func(p BlueprintSourceProblem) bool { return p.Path == path }) {
		t.Errorf("problems = %+v, want one at %s", problems, path)
	}
}

// A second plan of a Docker service with an empty build and start command reads
// no change.
func TestBlueprintEmptyBuildCommandPlansNoChange(t *testing.T) {
	const manifest = "services:\n  - {type: web, name: api, runtime: docker, repo: https://github.com/bex-co/bex, buildCommand: \"\", startCommand: \"\"}\n"
	w := newPushWorkspace(t)
	w.mustSyncAsAdmin(t, manifest)
	v, err := w.svc.ValidateBlueprint(asMember("admin"), "tea-a", manifest, pushTestBlueprint)
	if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 {
		t.Fatalf("validate = %+v, %v; want a plan of one service", v, err)
	}
	if action := v.Plan.Actions[0]; action.Operation != BlueprintPlanNoop || len(action.ChangedFields) != 0 {
		t.Errorf("the second plan is %+v, want no change", action)
	}
}
