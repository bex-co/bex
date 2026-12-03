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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Blueprint schema, as re-pinned on 2026-12-03 (w3/m746), describes
// dockerfilePath, dockerContext and staticPublishPath as "relative to
// rootDir", and dockerContext as defaulting to rootDir; the pin before it said
// "relative to the repo root" for all three. bex already read them that way.
// Each case pins one reading from the file a tenant writes to the App spec the
// build reads: spec.rootDir is where the build runs, spec.dockerfilePath and
// spec.publishPath are kept relative to it, and spec.dockerContext is the
// repository-root path of a context that is not the root directory itself.
//
// The operator's half, which turns that spec into the paths BuildKit reads, is
// pinned in lego/operator/internal/build: TestDockerfileBuildContextIsItsRootDirectory
// (context and Dockerfile directory), TestBuildJobDockerContextMovesOnlyTheContext
// and TestNativeBuildLogNamesAMissingPublishDirectory (the publish directory
// is looked for from the root directory).
func TestBlueprintPathsAreRelativeToRootDir(t *testing.T) {
	const docker = `services:
  - name: api
    type: web
    runtime: docker
    repo: https://github.com/bex/mono
    rootDir: apps/api
`
	for _, tc := range []struct {
		name, manifest, rootDir string
		check                   func(t *testing.T, spec appv1alpha1.AppSpec)
	}{
		{"dockerfilePath", docker + "    dockerfilePath: ./docker/Dockerfile.prod\n", "apps/api", func(t *testing.T, spec appv1alpha1.AppSpec) {
			// Not rebased onto the repository root, and not refused for
			// leaving out the root directory: the build joins the two.
			if spec.DockerfilePath != "./docker/Dockerfile.prod" {
				t.Errorf("spec.dockerfilePath = %q, want the file's own rootDir-relative path", spec.DockerfilePath)
			}
		}},
		{"dockerContext set", docker + "    dockerContext: ./ctx\n", "apps/api", func(t *testing.T, spec appv1alpha1.AppSpec) {
			if spec.DockerContext != "apps/api/ctx" {
				t.Errorf("spec.dockerContext = %q, want apps/api/ctx (the context under the root directory)", spec.DockerContext)
			}
			if got := viewDockerContext(spec); got != "ctx" {
				t.Errorf("the service reads back dockerContext %q, want ctx", got)
			}
		}},
		{"dockerContext omitted", docker, "apps/api", func(t *testing.T, spec appv1alpha1.AppSpec) {
			// Empty is the root directory itself, never the repository root.
			if spec.DockerContext != "" {
				t.Errorf("spec.dockerContext = %q, want empty (the root directory)", spec.DockerContext)
			}
			if got := viewDockerContext(spec); got != "." {
				t.Errorf("the service reads back dockerContext %q, want . (rootDir)", got)
			}
		}},
		{"staticPublishPath", `services:
  - name: site
    type: web
    runtime: static
    repo: https://github.com/bex/mono
    rootDir: apps/web
    buildCommand: npm run build
    staticPublishPath: ./dist
`, "apps/web", func(t *testing.T, spec appv1alpha1.AppSpec) {
			if spec.PublishPath != "./dist" {
				t.Errorf("spec.publishPath = %q, want the file's own rootDir-relative ./dist", spec.PublishPath)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
			v, err := svc.ValidateBlueprint(context.Background(), "", tc.manifest, "")
			if err != nil || !v.Valid {
				t.Fatalf("the Blueprint must validate: validation=%+v err=%v", v, err)
			}
			source, ir, problems := CompileBlueprintIR(tc.manifest)
			if len(problems) > 0 {
				t.Fatalf("compile: %+v", problems)
			}
			st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			spec, err := specFromCreate(st.services[0].req)
			if err != nil {
				t.Fatalf("specFromCreate: %v", err)
			}
			if spec.RootDir != tc.rootDir {
				t.Fatalf("spec.rootDir = %q, want %s", spec.RootDir, tc.rootDir)
			}
			tc.check(t, spec)
		})
	}
}
