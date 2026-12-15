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
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const suffixManifest = `
envVarGroups:
  - name: shared
    envVars:
      - {key: A, value: b}
databases:
  - name: main-db
services:
  - type: web
    name: api
    runtime: image
    image: {url: docker.io/library/nginx:1.27}
    envVars:
      - fromGroup: shared
      - key: DATABASE_URL
        fromDatabase: {name: main-db, property: connectionString}
      - key: CACHE_URL
        fromService: {type: keyvalue, name: cache, property: connectionString}
      - fromGroup: existing-group
      - key: LEGACY_URL
        fromDatabase: {name: legacy-db, property: connectionString}
  - type: keyvalue
    name: cache
    ipAllowList: []
ungrouped:
  services:
    - type: worker
      name: loose
      runtime: image
      image: {url: docker.io/library/nginx:1.27}
projects:
  - name: shop
    environments:
      - name: production
        services:
          - type: worker
            name: jobs
            runtime: image
            image: {url: docker.io/library/nginx:1.27}
            envVars:
              - key: API_HOST
                fromService: {type: web, name: api, property: host}
`

// w2/m261: create_new renames every managed resource — root, ungrouped and
// project environment lists, Key Value included — and every reference to one,
// and leaves projects, environments and undeclared targets alone.
func TestSuffixRenamesEveryResourceAndReference(t *testing.T) {
	source, ir, problems := compileBlueprintIRFor(suffixManifest, "p9vq")
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	var names []string
	for _, r := range ir.Resources {
		names = append(names, r.Name)
		if r.Project != "" && (r.Project != "shop" || r.Environment != "production") {
			t.Errorf("%s grouped under %s/%s, want shop/production unsuffixed", r.Name, r.Project, r.Environment)
		}
	}
	slices.Sort(names)
	want := []string{"api-p9vq", "cache-p9vq", "jobs-p9vq", "loose-p9vq", "main-db-p9vq", "shared-p9vq"}
	if !slices.Equal(names, want) {
		t.Fatalf("resources = %v, want %v", names, want)
	}
	doc, _ := json.Marshal(source.Value)
	for _, ref := range []string{`"fromGroup":"shared-p9vq"`, `"name":"main-db-p9vq","property":"connectionString"`, `"name":"cache-p9vq"`, `"name":"api-p9vq","property":"host"`} {
		if !strings.Contains(string(doc), ref) {
			t.Errorf("references missing %s in %s", ref, doc)
		}
	}
	// A reference to a resource the file does not declare names an existing
	// workspace resource and keeps its name.
	for _, ref := range []string{`"fromGroup":"existing-group"`, `"name":"legacy-db"`} {
		if !strings.Contains(string(doc), ref) {
			t.Errorf("undeclared reference renamed: want %s in %s", ref, doc)
		}
	}
	// Source locations still point at the customer's YAML.
	if _, ok := source.Locations["#/services/0/name"]; !ok {
		t.Error("locations lost the authored service path")
	}
}

func TestSuffixEmptyIsTheAdoptCompile(t *testing.T) {
	_, plain, _ := CompileBlueprintIR(suffixManifest)
	_, none, _ := compileBlueprintIRFor(suffixManifest, "")
	if len(plain.Resources) != len(none.Resources) {
		t.Fatalf("resources %d vs %d", len(plain.Resources), len(none.Resources))
	}
	for i := range plain.Resources {
		if plain.Resources[i].Name != none.Resources[i].Name {
			t.Errorf("resource %d = %q, want the authored name %q", i, none.Resources[i].Name, plain.Resources[i].Name)
		}
	}
	// And the full stack parse resolves the suffixed references.
	if _, _, err := compileStack(DeployRequest{Manifest: suffixManifest, resourceSuffix: "p9vq"}); err != nil {
		t.Fatalf("compileStack with a suffix: %v", err)
	}
}

// w36/m837 t004: existingResources: create_new suffixes buildSources at root,
// under ungrouped, and under projects[].buildSources, rewrites services[].buildSource
// targeting declared build sources, and leaves undeclared workspace buildSource
// references untouched.
func TestSuffixRenamesBuildSourcesAndReferences(t *testing.T) {
	const manifest = `buildSources:
  - name: root-bds
    image: {url: docker.io/library/nginx:1.27}
services:
  - type: web
    name: api
    buildSource: root-bds
  - type: web
    name: external-consumer
    buildSource: workspace-bds
ungrouped:
  buildSources:
    - name: loose-bds
      image: {url: docker.io/library/nginx:1.27}
  services:
    - type: worker
      name: loose-worker
      buildSource: loose-bds
projects:
  - name: shop
    buildSources:
      - name: shop-bds
        image: {url: docker.io/library/nginx:1.27}
    environments:
      - name: production
        services:
          - type: worker
            name: shop-worker
            buildSource: shop-bds
`
	source, ir, problems := compileBlueprintIRFor(manifest, "a61i")
	if len(problems) > 0 {
		t.Fatalf("compileBlueprintIRFor: %+v", problems)
	}
	var buildSourceNames []string
	for _, r := range ir.Resources {
		if r.Kind == BlueprintResourceBuildSource {
			buildSourceNames = append(buildSourceNames, r.Name)
			if r.Project != "" && r.Project != "shop" {
				t.Errorf("buildSource %s project = %q, want unsuffixed shop", r.Name, r.Project)
			}
		}
	}
	slices.Sort(buildSourceNames)
	want := []string{"loose-bds-a61i", "root-bds-a61i", "shop-bds-a61i"}
	if !slices.Equal(buildSourceNames, want) {
		t.Fatalf("buildSources = %v, want %v", buildSourceNames, want)
	}
	doc, _ := json.Marshal(source.Value)
	for _, wantRef := range []string{
		`"buildSource":"root-bds-a61i"`,
		`"buildSource":"loose-bds-a61i"`,
		`"buildSource":"shop-bds-a61i"`,
		`"buildSource":"workspace-bds"`,
	} {
		if !strings.Contains(string(doc), wantRef) {
			t.Errorf("expected %s in suffixed doc %s", wantRef, doc)
		}
	}
	if _, _, err := compileStack(DeployRequest{Manifest: manifest, resourceSuffix: "a61i"}); err != nil {
		t.Fatalf("compileStack(suffix): %v", err)
	}
}

// A service and a Key Value can share a name. Both references
// below name "cache", but only a declared target is copied.
const (
	suffixWeb = "  - {name: cache, type: web, runtime: image, image: {url: nginx:1.27}}\n"
	suffixKV  = "  - {name: cache, type: keyvalue, ipAllowList: []}\n"
)

func suffixReferenceManifest(targets string) string {
	return "services:\n" + targets + `  - name: consumer
    type: web
    runtime: image
    image: {url: nginx:1.27}
    envVars:` + hostRefTo("cache") + keyValueRef("cache")
}

func TestSuffixMatchesFromServiceByKind(t *testing.T) {
	const nested = `
projects:
  - name: shop
    environments:
      - name: production
        services:
          - {name: cache, type: redis, ipAllowList: []}
`
	for _, tc := range []struct{ name, manifest, suffix, web, kv string }{
		{"external Key Value", suffixReferenceManifest(suffixWeb), "copy", "cache-copy", "cache"},
		{"external redis", strings.ReplaceAll(suffixReferenceManifest(suffixWeb), "keyvalue", "redis"), "copy", "cache-copy", "cache"},
		{"external web", suffixReferenceManifest(suffixKV), "copy", "cache", "cache-copy"},
		{"both declared", suffixReferenceManifest(suffixWeb + suffixKV), "copy", "cache-copy", "cache-copy"},
		{"nested redis declaration", suffixReferenceManifest(suffixWeb) + nested, "copy", "cache-copy", "cache-copy"},
		{"redis reference", strings.Replace(suffixReferenceManifest(suffixKV), "type: keyvalue, property:", "type: redis, property:", 1), "copy", "cache", "cache-copy"},
		{"adopt", suffixReferenceManifest(suffixWeb + suffixKV), "", "cache", "cache"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stack, _, err := compileStack(DeployRequest{Manifest: tc.manifest, resourceSuffix: tc.suffix})
			if err != nil {
				t.Fatal(err)
			}
			name := "consumer"
			if tc.suffix != "" {
				name += "-" + tc.suffix
			}
			consumer, ok := parsedBlueprintService(stack, name)
			if !ok || len(consumer.hostRefs) != 1 || len(consumer.kvRefs) != 1 {
				t.Fatalf("missing consumer references")
			}
			if got := consumer.hostRefs[0].target; got != tc.web {
				t.Errorf("web target = %q, want %q", got, tc.web)
			}
			if got := consumer.kvRefs[0].FromService.Name; got != tc.kv {
				t.Errorf("Key Value target = %q, want %q", got, tc.kv)
			}
		})
	}
}

func TestSuffixMissingExternalTargetRefusesBeforeWrites(t *testing.T) {
	for _, tc := range []struct{ declaration, want string }{
		{suffixWeb, `unknown Key Value "cache"`},
		{suffixKV, `unknown service "cache"`},
	} {
		t.Run(tc.want, func(t *testing.T) {
			w := newRefusedApplyWorkspace(t)
			before := w.state(t)
			_, err := w.svc.DeployStack(w.ctx, DeployRequest{OwnerID: "tea-a", Manifest: suffixReferenceManifest(tc.declaration), resourceSuffix: "copy"})
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("deploy error = %v, want %s", err, tc.want)
			}
			if got := w.state(t); got != before {
				t.Fatalf("workspace changed on refusal: %s -> %s", before, got)
			}
		})
	}
}

func TestSuffixResolvesExternalWorkspaceTarget(t *testing.T) {
	for _, tc := range []struct{ name, declaration string }{
		{"Key Value", suffixWeb},
		{"web", suffixKV},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx := newRefsPlanService(t, "services:\n"+suffixWeb)
			_, err := svc.DeployStack(ctx, DeployRequest{Manifest: suffixReferenceManifest(tc.declaration), resourceSuffix: "copy"})
			if err != nil {
				t.Fatal(err)
			}
			env := getApp(t, svc.Client, "consumer-copy").Spec.Env
			if tc.declaration == suffixWeb {
				if got := findEnv(t, env, "CACHE_URL").ValueFrom; got == nil || got.SecretKeyRef == nil || got.SecretKeyRef.Name != "red-cache" {
					t.Errorf("Key Value target = %+v, want red-cache", got)
				}
			} else if got := findEnv(t, env, "API_HOST").Value; got != "cache" {
				t.Errorf("web host = %q, want cache", got)
			}
		})
	}
}

func TestSuffixKeepsServiceTypeChecksAndPromptNames(t *testing.T) {
	manifest := strings.Replace(suffixReferenceManifest(suffixWeb), "type: web, property: host", "type: worker, property: port", 1)
	_, _, err := compileStack(DeployRequest{Manifest: manifest, resourceSuffix: "copy"})
	if err == nil || !strings.Contains(err.Error(), `fromService.type "worker" does not match "cache-copy"`) {
		t.Fatalf("wrong service type: %v", err)
	}

	// A Key Value's display name may fold to the service's prompt key.
	source, _, problems := compileBlueprintIRFor("services:\n"+suffixWeb+strings.Replace(suffixKV, "cache", "Cache", 1), "copy")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if got := source.declaredServiceNames["cache-copy"]; got != "cache" {
		t.Fatalf("prompt name = %q, want cache", got)
	}
}
