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

// Command native-resolve is the resolve-native-runtime phase of a native
// build (w8/m51), as a first-party entrypoint of the bex image: it picks the
// toolchain line the service asked for (PYTHON_VERSION, .nvmrc, Gemfile …),
// rewrites the generated Dockerfile's FROM to that line's reviewed pin, adds
// an opted-in Bun companion (w8/m71), and narrates each choice into the build
// log. An unsupported request exits with
// build.ExitTenantError, so the build fails on it by name instead of building
// on the default line.
//
// Environment: BEX_NATIVE_RUNTIME, BEX_NATIVE_SOURCE_DIR (the service's root
// directory in the checkout), BEX_NATIVE_PROJECT_DIR (that directory in the
// image, which the log names a version file under; NativeWorkdir when unset).
// It reads /native/render-env and rewrites /native/Dockerfile, both written by
// the preparer. With BEX_NATIVE_INIT set it also stages the image's
// /native-init there for the build (w8/m88). With BEX_NATIVE_SOURCE_CONTEXT set
// it packs that checkout directory into one archive, which the Dockerfile then
// adds in place of copying the source (build.PackNativeSource, w33/m984). With
// BEX_NATIVE_CACHE_TRANSFER
// naming a file cache-restore left, it leaves its narration in
// /native/narration for the buildkit phase to print after the cache's line
// (w8/429, build.SayNativeNarration). With BEX_NATIVE_INSTALL_NARRATION naming
// a file, a static site's build that installs its dependencies, it leaves its
// narration there instead, for the buildkit phase to print after the
// install's opening line (w41/029), and its Python, Poetry and uv lines
// beside it, to follow the pip install's line (w41/039) or the build
// command's (w41/m16); there BEX_BUILD_COMMAND carries the build command,
// which asks for Python when it runs Python, pip, Poetry or uv (w41/041).
// With BEX_NATIVE_QUIET_DEFAULT_NODE=1 it
// omits the unpinned default Node.js version and docs lines, matching Render's
// no-build static site logs (w6/231).
//
// When Docker Hub rate-limits it, it waits and says so at once
// (build.RegistryWaitBound), leaving the wait's end in build.RegistryWaitFile
// for the buildkit phase, and its length, which the workspace is not billed
// for. It exits build.ExitWaited when the wait ends without the answer, so that
// the Job does not start it again. When it refuses the customer's version, no
// later phase runs to report the length, so it does so itself
// (build.DockerHubResolver.RefusalMessage).
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

func main() {
	exact := build.NewDockerHubResolver()
	exact.WaitAsOneBuild(build.RegistryWaitFile, os.Stdout)
	created, _ := time.Parse(time.RFC3339, os.Getenv(build.NativeServiceCreatedEnv))
	projectDir := cmp.Or(os.Getenv(build.NativeProjectDirEnv), build.NativeWorkdir)
	quietDefaultNode := os.Getenv(build.NativeQuietDefaultNodeEnv) == "1"
	var narration, pip, refusal strings.Builder
	packed := packSource(os.Getenv(build.NativeSourceEnv), build.NativeSourceArchive)
	// A canceled deploy's SIGTERM ends the phase at once, a wait included: Go's
	// own answer to it, which a handler here would only delay.
	code := run(context.Background(), exact, created, time.Now(),
		os.Getenv("BEX_NATIVE_RUNTIME"), os.Getenv("BEX_NATIVE_SOURCE_DIR"), projectDir,
		"/native/render-env", "/native/Dockerfile", os.Getenv(build.NativeBuildCommandEnv), quietDefaultNode,
		&narration, &pip, io.MultiWriter(os.Stderr, &refusal))
	// Last, on the Dockerfile the resolver rewrote.
	if code == 0 && <-packed == nil {
		_ = build.AddNativeSource("/native/Dockerfile")
	}
	var staged error
	if dest := os.Getenv(build.NativeInitEnv); code == 0 && dest != "" {
		if staged = build.StageNativeInit(build.NativeInitBinary, dest); staged != nil {
			code = 1
		}
	}
	code = build.ExitAfterWait(code, build.RegistryWaitFile)
	if code == build.ExitTenantError {
		// Unwritten, the kubelet takes the phase's log for it.
		_ = os.WriteFile(corev1.TerminationMessagePathDefault, []byte(exact.RefusalMessage(refusal.String())), 0o644)
	}
	build.SayNativeNarration(narration.String(), pip.String(), code == 0, os.Getenv(build.NativeInstallNarrationEnv),
		os.Getenv(build.NativeCacheTransferEnv), build.NativeNarrationFile, os.Stdout)
	if staged != nil {
		_, _ = fmt.Fprintf(os.Stderr, "native-resolve: %v\n", staged)
	}
	os.Exit(code)
}

// packSource packs the checkout at dir while the resolver waits for registries.
// A build without the archive copies its source file by file, so a failure is
// the build's time alone and nothing the tenant is told.
func packSource(dir, archive string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- build.PackNativeSource(dir, archive) }()
	return done
}

// run writes the narration to stdout, and a static site's Python, Poetry and
// uv lines to pip (build.NarrateNativeChoices). exact resolves a service's
// exact pinned version to an official image (w8/175).
func run(ctx context.Context, exact build.ExactImageResolver, created, now time.Time,
	runtime, sourceDir, projectDir, bundle, dockerfile, buildCommand string,
	quietDefaultNode bool, stdout, pip, stderr io.Writer) int {
	choices, err := build.ResolveNativeBuildExact(ctx, exact, created, runtime,
		bundle, dockerfile, sourceDir, buildCommand)
	if err == nil {
		err = build.PullNativeImagesFromCopies(dockerfile)
	}
	var unsupported *build.UnsupportedVersionError
	var limited *build.RateLimitedError
	switch {
	case errors.As(err, &unsupported):
		_, _ = fmt.Fprintln(stderr, unsupported.Error())
		return build.ExitTenantError
	case errors.As(err, &limited):
		_, _ = fmt.Fprintln(stderr, "==> "+limited.Error())
		return build.ExitWaited
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "native-resolve: %v\n", err)
		return 1
	}
	narration, pipNarration := build.NarrateNativeChoices(choices, projectDir, now, quietDefaultNode)
	_, _ = io.WriteString(stdout, narration)
	_, _ = io.WriteString(pip, pipNarration)
	return 0
}
