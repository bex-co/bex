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

package build

import (
	"context"
	"os"
	"time"
)

// resolveNativeBuild runs the resolve phase with no service creation date, the
// shape most native-version fixtures use. Unit tests resolve offline against
// registry-faithful fake metadata. A generated-image test
// (BEX_BUILDKIT_INTEGRATION=1) builds the recipe for real, so it resolves
// against what Docker Hub actually serves. The default Python line (w8/174)
// and uv's default (w8/328) still vary by creation date; the exact-created
// tests drive those through ResolveNativeBuildExact.
func resolveNativeBuild(runtime, bundlePath, dockerfilePath, sourceDir string) ([]NativeChoice, error) {
	return ResolveNativeBuildExact(context.Background(), fixtureResolver(), time.Time{}, runtime, bundlePath, dockerfilePath, sourceDir, "")
}

// resolveNativeBuildOf is resolveNativeBuild for o's runtime and build
// command, as nativeVersionResolver hands them to the resolve phase.
func resolveNativeBuildOf(o Options, bundlePath, dockerfilePath, sourceDir string) ([]NativeChoice, error) {
	return ResolveNativeBuildExact(context.Background(), fixtureResolver(), time.Time{}, nativeRuntime(o), bundlePath, dockerfilePath, sourceDir, o.BuildCommand)
}

func fixtureResolver() ExactImageResolver {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "1" {
		return NewDockerHubResolver()
	}
	return &fakeExact{}
}
