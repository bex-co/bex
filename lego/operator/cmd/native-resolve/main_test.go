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

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

// Render's runtime form for the Node.js version and docs lines, as
// ivanseibel/tretta's capture of Render's log API has them (w32/m576).
const (
	rendersOpen  = "\x1b[34;1m==>\x1b[0;22m \x1b[1m"
	rendersClose = "\x1b[22m"
	// nodeDocs names bex's page where Render's line names Render's (w3-routine/357).
	nodeDocs = rendersOpen +
		"Docs on specifying a Node.js version: https://bex.co/docs/platform/native-runtimes#pin-a-version" + rendersClose
)

// stubExact answers every tag with one digest, so no test reaches the registry.
type stubExact struct{}

func (stubExact) ResolveTag(context.Context, string, string) (string, bool, error) {
	return "sha256:0000000000000000000000000000000000000000000000000000000000000001", true, nil
}

func (stubExact) ListTags(context.Context, string, string) ([]string, error) { return nil, nil }

func (stubExact) FindTag(context.Context, string, string, *regexp.Regexp) (string, error) {
	return "", nil
}

func (stubExact) NodeSourceDigest(context.Context, string) (string, error) {
	return "", fmt.Errorf("no Node source metadata fixture")
}

// ImageMetadata answers as the registry does for an official runtime image:
// its version environment and Debian history. The common base reads it for
// every selected primary; a line tag (node:24-bookworm) carries a patch of
// its line.
func (stubExact) ImageMetadata(_ context.Context, image string) (env, history []string, err error) {
	ref, _, _ := strings.Cut(image, "@")
	repo, tag, _ := strings.Cut(ref, ":")
	key := map[string]string{"node": "NODE_VERSION", "python": "PYTHON_VERSION", "ruby": "RUBY_VERSION"}[repo]
	if key == "" {
		return nil, nil, fmt.Errorf("no metadata fixture for %s", image)
	}
	version, _, _ := strings.Cut(tag, "-")
	for strings.Count(version, ".") < 2 {
		version += ".0"
	}
	return []string{key + "=" + version, "PATH=/usr/local/bin:/usr/bin"},
		[]string{"# debian.sh --arch 'amd64' out/ 'bookworm' '@1749513600'"}, nil
}

// runStub is run with a registry that has every tag (stubExact).
func runStub(t *testing.T, now time.Time,
	runtime, sourceDir, projectDir, bundle, dockerfile, buildCommand string,
	quietDefaultNode bool, stdout, pip, stderr io.Writer) int {
	t.Helper()
	return run(t.Context(), stubExact{}, time.Time{}, now, runtime, sourceDir, projectDir,
		bundle, dockerfile, buildCommand, quietDefaultNode, stdout, pip, stderr)
}

// limitedExact is a Docker Hub that still refuses when the build's wait is over.
type limitedExact struct{ stubExact }

func (limitedExact) ResolveTag(_ context.Context, repo, tag string) (string, bool, error) {
	return "", false, fmt.Errorf("look up a release: %w", &build.RateLimitedError{What: repo + ":" + tag})
}

// A release only Docker Hub has, which it would not serve, ends the build at
// once as the platform's failure. The line the phase ends on is the one the
// operator reads the deploy's reason from.
func TestRunEndsTheBuildOnDockerHubsLimit(t *testing.T) {
	dir := t.TempDir()
	bundle, dockerfile := filepath.Join(dir, "render-env"), filepath.Join(dir, "Dockerfile")
	pinned := "NODE_VERSION=" + base64.StdEncoding.EncodeToString([]byte("25.8.1")) + "\n"
	if err := os.WriteFile(bundle, []byte(pinned), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := run(t.Context(), limitedExact{}, time.Time{}, time.Time{}, "node", dir, build.NativeWorkdir,
		bundle, dockerfile, "", false, &out, io.Discard, &errOut)
	const want = "==> Docker Hub still rate-limits the read of node:25.8.1-bookworm (HTTP 429)\n"
	if code != build.ExitWaited || errOut.String() != want || out.Len() != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q; want exit %d and %q", code, &errOut, &out, build.ExitWaited, want)
	}
}

// The whole phase, as the binary runs it, for a service with no version setting
// and Docker Hub refusing everything: it asks for nothing, and nothing in the
// Dockerfile is left there for BuildKit (w8-routine/m1004). The build package
// walks every date of every default table.
func TestRunNeedsNothingOfDockerHubForADefaultRuntime(t *testing.T) {
	var asked atomic.Int32
	hub := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer hub.Close()
	exact := &build.DockerHubResolver{Client: hub.Client(),
		AuthURL: hub.URL, RegistryURL: hub.URL, HubURL: hub.URL, NodeDistURL: hub.URL}
	held, err := os.ReadFile("../../internal/build/native-images.json")
	if err != nil {
		t.Fatal(err)
	}
	// A phase that did ask would wait on the real clock.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	pulled := regexp.MustCompile(`(?m)(?:^FROM |from=)(\S+@sha256:\S+)`)
	day := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, time.UTC) }
	for runtime, image := range map[string]string{ // the line the preparer's Dockerfile starts from
		"node": "node:24-bookworm", "python": "python:3.13-bookworm", "ruby": "ruby:3.4-bookworm",
		"go": "golang:1.27-bookworm", "rust": "rust:1-bookworm", "elixir": "elixir:1.18",
	} {
		from := regexp.MustCompile(regexp.QuoteMeta(image) + `@sha256:[0-9a-f]{64}`).FindString(string(held))
		for _, created := range []time.Time{day(time.June, 5), day(time.October, 25), day(time.December, 31)} {
			dir := t.TempDir()
			bundle, dockerfile := filepath.Join(dir, "render-env"), filepath.Join(dir, "Dockerfile")
			prepared := "# syntax=x\nFROM " + from + "\nCOPY . .\n"
			if err := errors.Join(os.WriteFile(bundle, nil, 0o600),
				os.WriteFile(dockerfile, []byte(prepared), 0o600)); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			code := run(ctx, exact, created, created, runtime, dir, build.NativeWorkdir, bundle, dockerfile, "",
				false, &out, io.Discard, &errOut)
			if code != 0 || asked.Load() != 0 {
				t.Fatalf("%s created %s: exit %d after %d requests: %s%s",
					runtime, created.Format(time.DateOnly), code, asked.Load(), &out, &errOut)
			}
			resolved, err := os.ReadFile(dockerfile)
			if err != nil {
				t.Fatal(err)
			}
			images := pulled.FindAllStringSubmatch(string(resolved), -1)
			if len(images) == 0 {
				t.Errorf("%s: no image in\n%s", runtime, resolved)
			}
			for _, m := range images {
				if !strings.HasPrefix(m[1], "ghcr.io/") {
					t.Errorf("%s created %s: BuildKit pulls %s", runtime, created.Format(time.DateOnly), m[1])
				}
			}
		}
	}
}

func TestRunNarratesOrRefusesAsTenantError(t *testing.T) {
	dir := t.TempDir()
	dockerfile := filepath.Join(dir, "Dockerfile")
	bundle := filepath.Join(dir, "render-env")
	// The real python default base, as the preparer writes it.
	base := "# syntax=docker/dockerfile:1.7\n" +
		"FROM python:3.13-bookworm@sha256:13fd93ea124518ab0c504b2eabd13e11d22706a958c82c0091b0399f22c2f82f\n" +
		"RUN true\n"
	write := func(env string) {
		if err := os.WriteFile(dockerfile, []byte(base), 0o600); err != nil {
			t.Fatal(err)
		}
		line := "PYTHON_VERSION=" + base64.StdEncoding.EncodeToString([]byte(env)) + "\n"
		if err := os.WriteFile(bundle, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write("3.11.9")
	var out, errOut bytes.Buffer
	if code := runStub(t, time.Time{}, "python", dir, build.NativeWorkdir, bundle, dockerfile, "",
		false, &out, io.Discard, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	const wantPython = "==> Using Python version 3.11.9 via environment variable PYTHON_VERSION\n" +
		"==> Docs on specifying a Python version: https://bex.co/docs/platform/native-runtimes#pin-a-version\n" +
		"==> Using Poetry version 2.1.3 (default)\n" +
		"==> Docs on specifying a Poetry version: https://bex.co/docs/platform/native-runtimes#pin-a-version\n" +
		rendersOpen + "Using Node.js version 24.24.0 (default)" + rendersClose + "\n" +
		nodeDocs
	if got := strings.TrimSpace(out.String()); got != wantPython {
		t.Errorf("narration = %q", got)
	}

	write("2.7.18")
	out.Reset()
	errOut.Reset()
	code := runStub(t, time.Time{}, "python", dir, build.NativeWorkdir, bundle, dockerfile, "",
		false, &out, io.Discard, &errOut)
	if code != build.ExitTenantError {
		t.Fatalf("unsupported exit = %d, want ExitTenantError", code)
	}
	const want = "PYTHON_VERSION=2.7.18 is not a supported Python version; " +
		"supported Python lines are 3.7, 3.8, 3.9, 3.10, 3.11, 3.12, 3.13, 3.14"
	if !strings.Contains(errOut.String(), want) {
		t.Errorf("refusal = %q", errOut.String())
	}
	if got, _ := os.ReadFile(dockerfile); string(got) != base {
		t.Error("a refused request must leave the Dockerfile untouched")
	}
}

// A static site's build command reaches the resolve phase: one that runs
// Poetry gives the site Python and Poetry, narrated apart for the log to print
// where the command first runs them, and one that runs neither gives it none
// (w41/041).
func TestRunReadsAStaticSitesBuildCommand(t *testing.T) {
	for command, want := range map[string]string{
		"cd docs && poetry install --no-root && poetry run mkdocs build": "==> Using Python version 3.13.",
		"npm run build": "",
	} {
		dir := t.TempDir()
		dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
		// The static install step's COPY is what marks a static site's build.
		base := "# syntax=docker/dockerfile:1.7\n" +
			"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
			"COPY --chmod=0755 <<'BEX_INSTALL_DEPS' /opt/bex/install-deps\n#!/bin/bash\nBEX_INSTALL_DEPS\n" +
			"RUN true\n"
		files := map[string]string{"Dockerfile": base, "render-env": "", "docs/pyproject.toml": "[project]\n"}
		for name, content := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var out, pip, errOut bytes.Buffer
		if code := runStub(t, time.Time{}, "node", dir, build.NativeWorkdir, bundle, dockerfile, command,
			false, &out, &pip, &errOut); code != 0 {
			t.Fatalf("%q: exit %d: %s", command, code, errOut.String())
		}
		got := pip.String()
		withPoetry := strings.HasPrefix(got, want) && strings.Contains(got, "\n==> Using Poetry version 2.1.3 (default)\n")
		if want == "" && got != "" || want != "" && !withPoetry {
			t.Errorf("%q: Python's narration = %q, want it to start %q", command, got, want)
		}
		if strings.Contains(out.String(), "Python") {
			t.Errorf("%q: Python is narrated with the other versions: %q", command, out.String())
		}
	}
}

// An opted-in Bun narrates its own line after the primary toolchain (w8/m71).
func TestRunNarratesAnOptedInBun(t *testing.T) {
	dir := t.TempDir()
	dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
	base := "# syntax=docker/dockerfile:1.7\n" +
		"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
		"RUN true\n"
	if err := os.WriteFile(dockerfile, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	env := "BUN_VERSION=" + base64.StdEncoding.EncodeToString([]byte("1.3.4")) + "\n"
	if err := os.WriteFile(bundle, []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := runStub(t, time.Time{}, "node", dir, build.NativeWorkdir, bundle, dockerfile, "",
		false, &out, io.Discard, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	const want = rendersOpen + "Using Node.js version 24.24.0 (default)" + rendersClose + "\n" +
		nodeDocs + "\n" +
		"==> Using Bun 1.3.4 (from BUN_VERSION=1.3.4)\n" +
		"==> Docs on specifying a Bun version: https://bex.co/docs/platform/native-runtimes#pin-a-version"
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("narration = %q", got)
	}
}

// A version file is named by its path in the image, under the service's root
// directory, as Render's log names it (w9/139): Render's "…/backend/.python-version".
func TestRunNamesAVersionFileUnderTheProjectDir(t *testing.T) {
	dir := t.TempDir()
	dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
	base := "# syntax=docker/dockerfile:1.7\n" +
		"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
		"RUN true\n"
	for name, content := range map[string]string{"Dockerfile": base, "render-env": "", ".nvmrc": "22\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	projectDir := build.NativeWorkdir + "/apps/web"
	if code := runStub(t, time.Time{}, "node", dir, projectDir, bundle, dockerfile, "",
		false, &out, io.Discard, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	const want = rendersOpen + "Using Node.js version 22.24.0 via /opt/render/project/src/apps/web/.nvmrc" +
		rendersClose + "\n" +
		nodeDocs
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("narration = %q, want %q", got, want)
	}
}

// A Node range is echoed as the service wrote it before the version line, and
// Render's docs line follows it, as Render's log reads (w9/141):
// "==> Requesting Node.js version >=22.12.0".
func TestRunEchoesANodeRangeBeforeItsVersion(t *testing.T) {
	dir := t.TempDir()
	dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
	base := "# syntax=docker/dockerfile:1.7\n" +
		"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
		"RUN true\n"
	const pkg = `{"engines":{"node":">=22.12.0 <23"}}`
	for name, content := range map[string]string{"Dockerfile": base, "render-env": "", "package.json": pkg} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := runStub(t, time.Time{}, "node", dir, build.NativeWorkdir, bundle, dockerfile, "",
		false, &out, io.Discard, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	const want = "==> Requesting Node.js version >=22.12.0 <23\n" +
		rendersOpen + "Using Node.js version 22.24.0 via /opt/render/project/src/package.json" + rendersClose + "\n" +
		nodeDocs
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("narration = %q, want %q", got, want)
	}
}

// A Node release whose line has reached its end of life by the build's date
// is followed by Render's three end-of-life lines, in yellow, before the docs
// line, naming the version the build installs as the version line does; a
// maintained release has none (w6/220). The 18.18.0 log is
// grimtear/DashboardManager#1's, 2025-12-03.
func TestRunWarnsOfANodeReleasePastItsEndOfLife(t *testing.T) {
	const warnOpen = "\x1b[33;1m==>\x1b[0;22m \x1b[1m"
	using := func(version string) string {
		return rendersOpen + "Using Node.js version " + version + " via /opt/render/project/src/.node-version" +
			rendersClose + "\n"
	}
	ended := func(version string) string {
		return using(version) +
			warnOpen + "Node.js version " + version + " has reached end-of-life." + rendersClose + "\n" +
			warnOpen + "Upgrade to a maintained version to receive important security updates." + rendersClose + "\n" +
			warnOpen + "Information on maintained Node.js versions: https://nodejs.org/en/about/previous-releases" +
			rendersClose + "\n" + nodeDocs
	}
	built := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ request, want string }{
		{"18.18.0", ended("18.18.0")},
		{"25.8.1", ended("25.8.1")}, // a release no reviewed line carries (w8/398)
		{"22", using("22.24.0") + nodeDocs},
	} {
		t.Run(tc.request, func(t *testing.T) {
			dir := t.TempDir()
			dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
			base := "# syntax=docker/dockerfile:1.7\n" +
				"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
				"RUN true\n"
			repo := map[string]string{"Dockerfile": base, "render-env": "", ".node-version": tc.request + "\n"}
			for name, content := range repo {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out, errOut bytes.Buffer
			if code := runStub(t, built, "node", dir, build.NativeWorkdir, bundle, dockerfile, "",
				false, &out, io.Discard, &errOut); code != 0 {
				t.Fatalf("exit %d: %s", code, errOut.String())
			}
			if got := strings.TrimSpace(out.String()); got != tc.want {
				t.Errorf("narration = %q, want %q", got, tc.want)
			}
		})
	}
}

// w6/231: an unpinned no-build static site (BEX_NATIVE_QUIET_DEFAULT_NODE=1)
// omits the default Node.js version and docs lines, matching Render's
// Anaxagorius/S.I.R.E.#24 and Ali5829511/N-M#17/#19/#22, while preserving them
// whenever Node is explicitly pinned (NODE_VERSION, .node-version, .nvmrc,
// package.json engines.node) or quiet is off, and preserving companion lines.
func TestRunOmitsDefaultNodeNarrationWhenQuiet(t *testing.T) {
	base := "# syntax=docker/dockerfile:1.7\n" +
		"FROM node:24-bookworm@sha256:94e2ee3f505eff24c7ce2b866a6df9285f9652c42c9beefd1070ec3effc13e1f\n" +
		"RUN true\n"

	for _, tc := range []struct {
		name      string
		quiet     bool
		env       map[string]string
		files     map[string]string
		wantExact string
		wantHas   []string
	}{
		{
			name:      "unpinned package.json with quiet suppresses default Node lines",
			quiet:     true,
			files:     map[string]string{"package.json": `{"name":"site","dependencies":{"react":"^19.0.0"}}`},
			wantExact: "",
		},
		{
			name:  "unpinned package.json without quiet keeps default Node lines",
			quiet: false,
			files: map[string]string{"package.json": `{"name":"site"}`},
			wantExact: rendersOpen + "Using Node.js version 24.24.0 (default)" + rendersClose + "\n" +
				nodeDocs + "\n",
		},
		{
			name:  "NODE_VERSION pin stays narrated under quiet",
			quiet: true,
			env:   map[string]string{"NODE_VERSION": "22"},
			files: map[string]string{"package.json": `{"name":"site"}`},
			wantExact: rendersOpen +
				"Using Node.js version 22.24.0 via environment variable NODE_VERSION" +
				rendersClose + "\n" + nodeDocs + "\n",
		},
		{
			name:  ".nvmrc pin stays narrated under quiet",
			quiet: true,
			files: map[string]string{"package.json": `{"name":"site"}`, ".nvmrc": "22\n"},
			wantExact: rendersOpen + "Using Node.js version 22.24.0 via /opt/render/project/src/.nvmrc" + rendersClose + "\n" +
				nodeDocs + "\n",
		},
		{
			name:  "package.json engines.node stays narrated under quiet",
			quiet: true,
			files: map[string]string{"package.json": `{"engines":{"node":">=22.12.0 <23"}}`},
			wantExact: "==> Requesting Node.js version >=22.12.0 <23\n" +
				rendersOpen + "Using Node.js version 22.24.0 via /opt/render/project/src/package.json" + rendersClose + "\n" +
				nodeDocs + "\n",
		},
		{
			name:  "unpinned Node with bun.lock omits Node but keeps Bun narration",
			quiet: true,
			files: map[string]string{"package.json": `{"name":"site"}`, "bun.lock": "{}\n"},
			wantHas: []string{
				"==> Using Bun version ",
				"==> Docs on specifying a Bun version: https://bex.co/docs/platform/native-runtimes#pin-a-version",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dockerfile, bundle := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env")
			if err := os.WriteFile(dockerfile, []byte(base), 0o600); err != nil {
				t.Fatal(err)
			}
			var envBuf strings.Builder
			for k, v := range tc.env {
				envBuf.WriteString(k + "=" + base64.StdEncoding.EncodeToString([]byte(v)) + "\n")
			}
			if err := os.WriteFile(bundle, []byte(envBuf.String()), 0o600); err != nil {
				t.Fatal(err)
			}
			for name, content := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out, errOut bytes.Buffer
			if code := runStub(t, time.Time{}, "node", dir, build.NativeWorkdir, bundle, dockerfile, "",
				tc.quiet, &out, io.Discard, &errOut); code != 0 {
				t.Fatalf("exit %d: %s", code, errOut.String())
			}
			if tc.wantHas != nil {
				got := out.String()
				if strings.Contains(got, "Node.js") {
					t.Errorf("unexpected Node.js narration:\n%q", got)
				}
				for _, want := range tc.wantHas {
					if !strings.Contains(got, want) {
						t.Errorf("narration %q missing %q", got, want)
					}
				}
				return
			}
			if got := out.String(); got != tc.wantExact {
				t.Errorf("narration = %q, want %q", got, tc.wantExact)
			}
		})
	}
}
