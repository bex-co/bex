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
	"reflect"
	"strings"
	"testing"
)

const compilerValidBlueprint = `
services:
  - type: web
    name: api
    runtime: image
    image:
      url: nginx:1.27
`

// Render's Blueprint spec: autoDeployTrigger "has no effect for services that
// deploy a prebuilt Docker image", so every valid value (and the deprecated
// autoDeploy) compiles on one; an invalid enum keeps its schema error (w8/405).
func TestBlueprintCompilerImageAutoDeployPolicy(t *testing.T) {
	for _, kind := range []string{"web", "pserv", "worker", "cron"} {
		for _, tc := range []struct {
			field string
			valid bool
		}{
			{"", true}, {"autoDeploy: false", true}, {"autoDeployTrigger: off", true},
			{"autoDeploy: true", true}, {"autoDeployTrigger: commit", true},
			{"autoDeployTrigger: checksPass", true}, {"autoDeployTrigger: invalid", false},
		} {
			t.Run(kind+"/"+tc.field, func(t *testing.T) {
				raw := "services:\n  - type: " + kind + "\n    name: image\n    runtime: image\n    image: {url: nginx:1.27}\n"
				if kind == "cron" {
					raw += "    schedule: '* * * * *'\n"
				}
				if tc.field != "" {
					raw += "    " + tc.field + "\n"
				}
				_, problems := CompileBlueprintSource(raw)
				if (len(problems) == 0) != tc.valid {
					t.Fatalf("valid=%v, problems=%+v", tc.valid, problems)
				}
			})
		}
	}
}

func TestBlueprintCompilerAcceptsReviewedRenderBlueprint(t *testing.T) {
	source, problems := CompileBlueprintSource(compilerValidBlueprint)
	if len(problems) != 0 {
		t.Fatalf("CompileBlueprintSource(valid) problems = %+v", problems)
	}
	if source == nil || source.Value == nil {
		t.Fatal("CompileBlueprintSource(valid) returned no source value")
	}
	location, ok := source.Locations["#/services/0/image/url"]
	if !ok || location.Line == 0 || location.Column == 0 {
		t.Fatalf("image URL location = %+v, present=%v", location, ok)
	}
}

func TestBlueprintCompilerRejectsPrebuiltImageBuildInputsAtTheirSourcePaths(t *testing.T) {
	_, problems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    repo: https://github.com/bex-co/api
    branch: main
    rootDir: cmd/api
    buildFilter: {paths: [cmd/api/**]}
    buildCommand: go build ./cmd/api
    dockerfilePath: Dockerfile
    autoDeploy: true
    autoDeployTrigger: commit
`)
	want := map[string]bool{
		"#/services/0/repo":           false,
		"#/services/0/branch":         false,
		"#/services/0/rootDir":        false,
		"#/services/0/buildFilter":    false,
		"#/services/0/buildCommand":   false,
		"#/services/0/dockerfilePath": false,
	}
	for _, problem := range problems {
		if problem.Code == "BLUEPRINT_CAPABILITY_INCOMPATIBLE" {
			if _, ok := want[problem.Path]; ok {
				want[problem.Path] = true
			}
		}
		// Auto-Deploy has no effect on an image service (w8/405), so it is
		// not one of the incompatible build inputs.
		if problem.Path == "#/services/0/autoDeploy" || problem.Path == "#/services/0/autoDeployTrigger" {
			t.Errorf("Auto-Deploy refused beside image: %+v", problem)
		}
	}
	for path, found := range want {
		if !found {
			t.Errorf("missing prebuilt-image incompatibility at %s: %+v", path, problems)
		}
	}
	for _, problem := range problems {
		if problem.Path == "#/services/0/buildCommand" && problem.Code == "BLUEPRINT_CAPABILITY_INCOMPATIBLE" && !strings.Contains(problem.Message, "prebuilt image services") {
			t.Fatalf("buildCommand should have exactly the prebuilt-image diagnosis, got %+v", problems)
		}
	}
}

// A static site (runtime: static) has no prebuilt-image path (ADR029; w8/m32).
// The schema alone cannot refuse it — the shared runtime enum lets a
// `runtime: static` + image entry validate as a serverService — so the
// capability walk anchors the incompatibility on the image field itself.
func TestBlueprintCompilerRejectsPrebuiltImageOnStaticSite(t *testing.T) {
	_, problems := CompileBlueprintSource(`
services:
  - type: web
    name: site
    runtime: static
    repo: https://github.com/bex-co/site
    staticPublishPath: dist
    image: {url: nginx:1.27}
`)
	problem := findBlueprintProblem(problems, "BLUEPRINT_CAPABILITY_INCOMPATIBLE")
	if problem == nil || problem.Path != "#/services/0/image" {
		t.Fatalf("CompileBlueprintSource() problems = %+v, want incompatibility at #/services/0/image", problems)
	}
	if !strings.Contains(problem.Message, "a static site builds from a Git repo") {
		t.Fatalf("static+image problem message = %q, want the static-image diagnosis", problem.Message)
	}
	// The site's own repo must not be flagged as an image-incompatible field —
	// it is the required source for a static site.
	for _, p := range problems {
		if p.Path == "#/services/0/repo" {
			t.Fatalf("repo flagged on a static site: %+v", problems)
		}
	}
}

func TestBlueprintCompilerRejectsRuntimeIncompatibleBuildCommands(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
		path     string
	}{
		{
			name: "Dockerfile build command",
			manifest: `services:
  - {type: web, name: api, runtime: docker, repo: https://github.com/bex-co/api, buildCommand: go build ./cmd/api}
`,
			path: "#/services/0/buildCommand",
		},
		{
			name: "native docker command",
			manifest: `services:
  - {type: web, name: api, runtime: node, repo: https://github.com/bex-co/api, dockerCommand: npm start}
`,
			path: "#/services/0/dockerCommand",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := CompileBlueprintSource(tc.manifest)
			problem := findBlueprintProblem(problems, "BLUEPRINT_CAPABILITY_INCOMPATIBLE")
			if problem == nil || problem.Path != tc.path {
				t.Fatalf("CompileBlueprintSource() problems = %+v, want incompatibility at %s", problems, tc.path)
			}
		})
	}
}

// w5/080: a prebuilt image's command is a container command, as REST, GraphQL
// and MCP accept it, and Render's own schema allows it on any server service.
func TestBlueprintCompilerAcceptsAnImageDockerCommand(t *testing.T) {
	for _, manifest := range []string{
		`services:
  - {type: web, name: api, runtime: image, image: {url: nginx:1.27}, dockerCommand: nginx -g 'daemon off;'}
`,
		`services:
  - {type: cron, name: nightly, runtime: image, image: {url: busybox:1.36}, schedule: '0 2 * * *', dockerCommand: echo hi}
`,
	} {
		if _, problems := CompileBlueprintSource(manifest); len(problems) != 0 {
			t.Errorf("CompileBlueprintSource(%q) problems = %+v, want an image dockerCommand accepted", manifest, problems)
		}
	}
}

func TestBlueprintCompilerRejectsDuplicateKeysBeforeSchema(t *testing.T) {
	_, problems := CompileBlueprintSource(`
services: []
services: []
`)
	problem := findBlueprintProblem(problems, "BLUEPRINT_DUPLICATE_KEY")
	if problem == nil {
		t.Fatalf("duplicate-key problems = %+v", problems)
	}
	if problem.Path != "#/services" || problem.Line != 3 || problem.Column != 1 {
		t.Fatalf("duplicate-key problem = %+v", *problem)
	}
}

func TestBlueprintCompilerRejectsUnknownFieldsWithLocation(t *testing.T) {
	_, problems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    notARealRenderField: true
`)
	problem := findBlueprintProblem(problems, "BLUEPRINT_SCHEMA_INVALID")
	if problem == nil {
		t.Fatalf("unknown-field problems = %+v", problems)
	}
	// The key the refusal names, not its value (w4/632).
	if problem.Path != "#/services/0/notARealRenderField" || problem.Line != 7 || problem.Column != 5 {
		t.Fatalf("unknown-field location = %+v", *problem)
	}
	if !strings.Contains(problem.Message, "notARealRenderField") {
		t.Fatalf("unknown-field message = %q", problem.Message)
	}
}

func TestBlueprintCompilerAcceptsOnlyStructuredXBexExtension(t *testing.T) {
	manifest := `
x-bex:
  builder: auto
services:
  - type: web
    name: api
    runtime: docker
    repo: https://github.com/acme/api
    x-bex:
      builder: dockerfile
`
	if _, problems := CompileBlueprintSource(manifest); len(problems) != 0 {
		t.Fatalf("x-bex problems = %+v", problems)
	}
	source, problems := CompileBlueprintSource(manifest)
	if len(problems) != 0 {
		t.Fatalf("x-bex source problems = %+v", problems)
	}
	ir, irProblems := NormalizeBlueprintIR(source)
	if len(irProblems) != 0 || len(ir.Resources) != 1 {
		t.Fatalf("x-bex normalization = resources %#v problems %+v", ir.Resources, irProblems)
	}
	if builder, ok := BlueprintExtensionBuilder(ir.Resources[0]); !ok || builder != "dockerfile" {
		t.Fatalf("x-bex builder = %q, %v", builder, ok)
	}

	_, problems = CompileBlueprintSource(strings.Replace(manifest, "builder: auto", "unknown: true", 1))
	if findBlueprintProblem(problems, "BLUEPRINT_SCHEMA_INVALID") == nil {
		t.Fatalf("unknown x-bex problems = %+v", problems)
	}
}

// A previewValue in a Blueprint that enables no preview environment is
// accepted with no effect; previews_test.go covers the files that enable them
// (w32/032).
func TestBlueprintCompilerAcceptsPreviewOnlyEnvValueWithoutPreviews(t *testing.T) {
	source, problems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    envVars:
      - key: API_URL
        value: https://api.example.com
        previewValue: https://preview-api.example.com
`)
	if len(problems) != 0 || len(source.inertPreviewFields) != 1 || source.inertPreviewFields[0] != "#/services/0/envVars/0/previewValue" {
		t.Fatalf("previewValue problems = %+v, inert = %v; want accepted and recorded", problems, source.inertPreviewFields)
	}
}

func TestBlueprintCompilerRejectsUnsupportedRenderCapabilitiesAtSourcePath(t *testing.T) {
	t.Parallel()
	_, problems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    pullRequestPreviewsEnabled: true
`)
	problem := findBlueprintProblem(problems, "BLUEPRINT_CAPABILITY_UNSUPPORTED")
	if problem == nil || problem.Path != "#/services/0/pullRequestPreviewsEnabled" {
		t.Fatalf("pull request previews problem = %+v; all = %+v", problem, problems)
	}

	_, problems = CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    builder: dockerfile
`)
	problem = findBlueprintProblem(problems, "BLUEPRINT_EXTENSION_REQUIRED")
	if problem == nil || problem.Path != "#/services/0/builder" {
		t.Fatalf("legacy builder problem = %+v; all = %+v", problem, problems)
	}
}

func TestBlueprintCompilerEnforcesCapabilityRegistryAtNestedPaths(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		manifest string
		path     string
	}{
		"nested database preview plan": {
			manifest: `previews: {generation: automatic}
projects:
  - name: product
    environments:
      - name: production
        databases:
          - name: data
            previewPlan: basic-256mb
`,
			path: "#/projects/0/environments/0/databases/0/previewPlan",
		},
		"unsupported postgres version": {
			manifest: `databases:
  - name: data
    postgresMajorVersion: "12"
`,
			path: "#/databases/0/postgresMajorVersion",
		},
		"cron pre-deploy command": {
			manifest: `services:
  - type: cron
    name: nightly
    runtime: image
    image: {url: nginx:1.27}
    schedule: "0 0 * * *"
    preDeployCommand: ./migrate
`,
			path: "#/services/0/preDeployCommand",
		},
		"static pre-deploy command": {
			manifest: `services:
  - type: web
    name: site
    runtime: static
    repo: https://github.com/bex/site
    staticPublishPath: dist
    preDeployCommand: ./migrate
`,
			path: "#/services/0/preDeployCommand",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, problems := CompileBlueprintSource(tc.manifest)
			problem := findBlueprintProblemAtPath(problems, tc.path)
			if problem == nil || problem.Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" {
				t.Fatalf("CompileBlueprintSource() problems = %+v, want unsupported path %s", problems, tc.path)
			}
		})
	}

	// A `disk` block used to be rejected here (ADR018's stateless-first
	// non-goal). ADR082 D7 made it a translated handler, so the same manifest
	// must now COMPILE — the fail-closed case is the eligibility refusal, which
	// is a bad-request with a reason rather than an unsupported field.
	t.Run("persistent disk now compiles", func(t *testing.T) {
		_, problems := CompileBlueprintSource(`services:
  - type: web
    name: api
    plan: starter
    runtime: image
    image: {url: nginx:1.27}
    disk: {name: data, mountPath: /var/data, sizeGB: 10}
`)
		if problem := findBlueprintProblem(problems, "BLUEPRINT_CAPABILITY_UNSUPPORTED"); problem != nil {
			t.Fatalf("disk still refused as unsupported: %+v", problem)
		}
	})
}

func TestBlueprintCapabilityStateControlsRuntimeRefusal(t *testing.T) {
	t.Parallel()
	unsupported := &BlueprintCapabilityRegistry{Fields: map[string]BlueprintCapability{
		"#/definitions/serverService/properties/disk": {State: BlueprintCapabilityUnsupported},
	}}
	if !blueprintCapabilityUnsupported(unsupported, "#/definitions/serverService/properties/disk") {
		t.Fatal("unsupported registry field did not refuse the capability")
	}
	unsupported.Fields["#/definitions/serverService/properties/disk"] = BlueprintCapability{State: BlueprintCapabilityTranslated}
	if blueprintCapabilityUnsupported(unsupported, "#/definitions/serverService/properties/disk") {
		t.Fatal("translated registry field still refused the capability")
	}

	enums := &BlueprintCapabilityRegistry{EnumValues: map[string]map[string]BlueprintCapability{
		"#/definitions/autoDeployTrigger/enum": {`"checksPass"`: {State: BlueprintCapabilityUnsupported}},
	}}
	if !blueprintEnumCapabilityUnsupported(enums, "#/definitions/autoDeployTrigger/enum", `"checksPass"`) {
		t.Fatal("unsupported enum did not refuse the capability")
	}
}

func TestBlueprintServiceCapabilityContextUsesDeclarationKind(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		value map[string]any
		want  string
	}{
		{name: "key value", value: map[string]any{"type": "keyvalue"}, want: "redisServer"},
		{name: "cron", value: map[string]any{"type": "cron"}, want: "cronService"},
		{name: "static", value: map[string]any{"runtime": "static"}, want: "staticService"},
		{name: "server", value: map[string]any{"type": "web"}, want: "serverService"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(blueprintServiceCapabilityContext(tc.value).kind); got != tc.want {
				t.Errorf("blueprintServiceCapabilityContext() = %q, want %q", got, tc.want)
			}
		})
	}
}

// A preview size is refused beside a toggle that enables previews, at its own
// path; previews_test.go covers the files that enable none, which accept it
// (w4/810).
func TestBlueprintCompilerRejectsPreviewPlansAndEnabling(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ manifest, path string }{
		"service preview plan": {`previews: {generation: automatic}
services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx}
    previewPlan: free
`, "#/services/0/previewPlan"},
		"key-value preview plan": {`previews: {generation: manual}
services:
  - name: cache
    type: keyvalue
    ipAllowList: []
    previewPlan: free
`, "#/services/0/previewPlan"},
		"preview toggle true": {`services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx}
    pullRequestPreviewsEnabled: true
`, "#/services/0/pullRequestPreviewsEnabled"},
	} {
		t.Run(name, func(t *testing.T) {
			_, problems := CompileBlueprintSource(tc.manifest)
			problem := findBlueprintProblemAtPath(problems, tc.path)
			if problem == nil || problem.Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" {
				t.Fatalf("CompileBlueprintSource() problems = %#v, want a preview capability refusal at %s", problems, tc.path)
			}
			if problem.Line == 0 || problem.Column == 0 {
				t.Errorf("preview refusal = %#v, want a source location", problem)
			}
		})
	}
}

func TestBlueprintCompilerAcceptsRootVersionAsGrammarMetadata(t *testing.T) {
	_, problems := CompileBlueprintSource(`
version: "1"
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
`)
	if len(problems) != 0 {
		t.Fatalf("version metadata problems = %+v", problems)
	}
}

func TestBlueprintCompilerRejectsAmbiguousYAMLValues(t *testing.T) {
	_, timestampProblems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    branch: 2026-08-02
`)
	if findBlueprintProblem(timestampProblems, "BLUEPRINT_YAML_SCALAR") == nil {
		t.Fatalf("timestamp problems = %+v", timestampProblems)
	}
}

func TestBlueprintCompilerReportsSeveralIndependentSchemaProblems(t *testing.T) {
	_, problems := CompileBlueprintSource(`
services:
  - type: web
    name: api
    runtime: image
    image: {url: nginx:1.27}
    notARealRenderField: true
databases:
  - name: data
    connectionPool: not-a-pool
`)
	if got := len(problems); got < 2 {
		t.Fatalf("schema problems = %+v, want at least two independent errors", problems)
	}
}

func findBlueprintProblem(problems []BlueprintSourceProblem, code string) *BlueprintSourceProblem {
	for i := range problems {
		if problems[i].Code == code {
			return &problems[i]
		}
	}
	return nil
}

// codex r7 #9 — the byte cap must refuse an oversized manifest BEFORE
// yaml.Decode materializes the node graph (compact flow YAML amplifies
// ~100× into yaml.Node structs, so the walk budgets alone run too late).
func TestBlueprintCompilerCapsManifestBytesBeforeDecode(t *testing.T) {
	over := "k: " + strings.Repeat("x", blueprintMaxManifestBytes)
	_, problems := parseBlueprintSource(over)
	if p := findBlueprintProblem(problems, "BLUEPRINT_YAML_TOO_LARGE"); p == nil {
		t.Fatalf("over-cap manifest problems = %+v, want BLUEPRINT_YAML_TOO_LARGE", problems)
	}

	// A manifest at exactly the cap, within every walk budget, still parses:
	// two large-but-legal scalars padded to precisely the byte limit.
	var at strings.Builder
	at.WriteString("a: " + strings.Repeat("x", blueprintMaxScalarBytes-1) + "\n")
	pad := blueprintMaxManifestBytes - at.Len() - len("b: ")
	if pad <= 0 || pad >= blueprintMaxScalarBytes {
		t.Fatalf("fixture pad = %d, want within (0, scalar budget)", pad)
	}
	at.WriteString("b: " + strings.Repeat("x", pad))
	if at.Len() != blueprintMaxManifestBytes {
		t.Fatalf("fixture size = %d, want exactly %d", at.Len(), blueprintMaxManifestBytes)
	}
	if _, problems := parseBlueprintSource(at.String()); len(problems) != 0 {
		t.Fatalf("at-cap manifest problems = %+v", problems)
	}
}

func TestBlueprintCompilerEnforcesStructuralBudgets(t *testing.T) {
	// Deeper than blueprintMaxDepth: 110 levels of single-key mappings.
	var deep strings.Builder
	for i := 0; i < 110; i++ {
		deep.WriteString(strings.Repeat("  ", i))
		deep.WriteString("k:\n")
	}
	deep.WriteString(strings.Repeat("  ", 110))
	deep.WriteString(`"leaf"`)

	// More than blueprintMaxNodes: key-heavy mappings (each entry costs a key
	// node and a value node) while staying under the locations budget.
	var nodes strings.Builder
	nodes.WriteString("root:\n")
	for i := 0; i < 10_000; i++ {
		fmt.Fprintf(&nodes, "  k%d: {a: 1, b: 2, c: 3, d: 4, e: 5}\n", i)
	}

	// More than blueprintMaxLocations: keyless nested sequences, so value
	// nodes (each with a locations entry) outnumber the locations budget
	// while total nodes stay under blueprintMaxNodes.
	var locations strings.Builder
	for i := 0; i < 7_500; i++ {
		locations.WriteString("- [0, 0, 0, 0, 0, 0, 0, 0, 0, 0]\n")
	}

	// More than blueprintMaxCollectionEntries in one sequence.
	var collection strings.Builder
	for i := 0; i < blueprintMaxCollectionEntries+1; i++ {
		collection.WriteString("- x\n")
	}

	// Longer than blueprintMaxScalarBytes.
	scalar := "k: " + strings.Repeat("x", blueprintMaxScalarBytes+1)

	for _, tc := range []struct {
		name     string
		manifest string
		code     string
	}{
		{"depth", deep.String(), "BLUEPRINT_YAML_DEPTH"},
		{"nodes", nodes.String(), "BLUEPRINT_YAML_NODES"},
		{"locations", locations.String(), "BLUEPRINT_YAML_LOCATIONS"},
		{"collection entries", collection.String(), "BLUEPRINT_YAML_COLLECTION"},
		{"scalar length", scalar, "BLUEPRINT_YAML_SCALAR_SIZE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, problems := CompileBlueprintSource(tc.manifest)
			problem := findBlueprintProblem(problems, tc.code)
			if problem == nil {
				t.Fatalf("CompileBlueprintSource() problems = %+v, want %s", problems, tc.code)
			}
			if problem.Path == "" || problem.Line == 0 {
				t.Errorf("budget problem = %+v, want source path and location", problem)
			}
		})
	}
}

func TestBlueprintCompilerAcceptsDocumentNearStructuralBudgets(t *testing.T) {
	// Deepest accepted nesting: exactly blueprintMaxDepth levels.
	var deep strings.Builder
	for i := 0; i < blueprintMaxDepth; i++ {
		deep.WriteString(strings.Repeat("  ", i))
		deep.WriteString("k:\n")
	}
	deep.WriteString(strings.Repeat("  ", blueprintMaxDepth))
	deep.WriteString(`"leaf"`)
	if _, problems := parseBlueprintSource(deep.String()); len(problems) != 0 {
		t.Fatalf("nesting at the depth budget problems = %+v", problems)
	}

	// Largest accepted collection: exactly blueprintMaxCollectionEntries.
	var collection strings.Builder
	for i := 0; i < blueprintMaxCollectionEntries; i++ {
		collection.WriteString("- x\n")
	}
	if _, problems := parseBlueprintSource(collection.String()); len(problems) != 0 {
		t.Fatalf("collection at the entry budget problems = %+v", problems)
	}

	// Longest accepted scalar: exactly blueprintMaxScalarBytes.
	scalar := "k: " + strings.Repeat("x", blueprintMaxScalarBytes)
	if _, problems := parseBlueprintSource(scalar); len(problems) != 0 {
		t.Fatalf("scalar at the length budget problems = %+v", problems)
	}

	// Breadth just under the node and locations budgets: 6800 sequences of 10
	// items => 74,801 located value nodes (budget 75,000).
	var wide strings.Builder
	for i := 0; i < 6_800; i++ {
		wide.WriteString("- [0, 0, 0, 0, 0, 0, 0, 0, 0, 0]\n")
	}
	if _, problems := parseBlueprintSource(wide.String()); len(problems) != 0 {
		t.Fatalf("breadth just under the node/location budgets problems = %+v", problems)
	}

	// A large realistic Blueprint well under every budget compiles clean.
	var blueprint strings.Builder
	blueprint.WriteString("services:\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&blueprint, "  - type: web\n    name: api-%d\n    runtime: image\n    image: {url: nginx:1.27}\n", i)
	}
	if _, problems := CompileBlueprintSource(blueprint.String()); len(problems) != 0 {
		t.Fatalf("500-service Blueprint problems = %+v", problems)
	}
}

func TestBlueprintCompilerCapsAggregateResourceDeclarations(t *testing.T) {
	var blueprint strings.Builder
	blueprint.WriteString("services:\n")
	for i := 0; i < blueprintMaxResources+1; i++ {
		fmt.Fprintf(&blueprint, "  - type: web\n    name: api-%d\n    runtime: image\n    image: {url: nginx:1.27}\n", i)
	}

	_, problems := CompileBlueprintSource(blueprint.String())
	problem := findBlueprintProblem(problems, "BLUEPRINT_RESOURCE_COUNT")
	if problem == nil {
		t.Fatalf("over-cap Blueprint problems = %+v, want BLUEPRINT_RESOURCE_COUNT", problems)
	}
	if problem.Path != "#/services" || problem.Line == 0 {
		t.Fatalf("resource-count problem = %+v, want source collection path and location", problem)
	}
}

// Aliases resolve to their anchored node, as in any YAML parser (w8/156): the
// shared envVars block compiles to the same value, errors point into the
// anchor, and an alias bomb dies on the node budget, not on the alias.
func TestBlueprintCompilerResolvesYAMLAliases(t *testing.T) {
	source, problems := CompileBlueprintSource(`
services:
  - type: web
    name: a1
    runtime: image
    image: {url: nginx:1.27}
    plan: free
    envVars: &shared
      - key: LOG_LEVEL
        value: info
  - type: web
    name: a2
    runtime: image
    image: {url: nginx:1.27}
    plan: free
    envVars: *shared
`)
	if len(problems) != 0 {
		t.Fatalf("problems = %+v", problems)
	}
	services := source.Value.(map[string]any)["services"].([]any)
	if !reflect.DeepEqual(services[0].(map[string]any)["envVars"], services[1].(map[string]any)["envVars"]) {
		t.Fatalf("aliased envVars differ: %+v", services)
	}
	if loc := source.Locations["#/services/1/envVars"]; loc.Line != 8 {
		t.Fatalf("aliased block location = %+v, want the anchor's line 8 (the alias is on line 17)", loc)
	}

	var bomb strings.Builder
	bomb.WriteString("a: &a [x, x, x, x, x, x, x, x, x, x]\n")
	prev := "a"
	for i := 0; i < 8; i++ {
		name := string(rune('b' + i))
		fmt.Fprintf(&bomb, "%s: &%s [%s]\n", name, name, strings.TrimSuffix(strings.Repeat("*"+prev+", ", 10), ", "))
		prev = name
	}
	_, bombProblems := CompileBlueprintSource(bomb.String())
	if findBlueprintProblem(bombProblems, "BLUEPRINT_YAML_NODES") == nil && findBlueprintProblem(bombProblems, "BLUEPRINT_YAML_LOCATIONS") == nil {
		t.Fatalf("alias bomb problems = %+v", bombProblems)
	}
	if findBlueprintProblem(bombProblems, "BLUEPRINT_YAML_ALIAS") != nil {
		t.Fatalf("alias bomb was refused as an alias: %+v", bombProblems)
	}
}
