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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/types/toolchains"
)

// uvProbeProject is a real uv project and its lockfile (uv 0.12, one pinned
// pure-Python dependency), so the execution gate runs an actual uv sync/run.
const (
	uvProbePyproject = `[project]
name = "bex-uv-probe"
version = "0.1.0"
requires-python = ">=3.11"
dependencies = ["six==1.17.0"]
`
	uvProbeLock = `version = 1
revision = 3
requires-python = ">=3.11"

[[package]]
name = "bex-uv-probe"
version = "0.1.0"
source = { virtual = "." }
dependencies = [
    { name = "six" },
]

[package.metadata]
requires-dist = [{ name = "six", specifier = "==1.17.0" }]

[[package]]
name = "six"
version = "1.17.0"
source = { registry = "https://pypi.org/simple" }
sdist = { url = "https://files.pythonhosted.org/packages/94/e7/b2c673351809dca68a0e064b6af791aa332cf192da575fd474ed7d6f16a2/six-1.17.0.tar.gz", hash = "sha256:ff70335d468e7eb6ec65b95b99d3a2836546063f63acc5171de367e834932a81", size = 34031, upload-time = "2024-12-04T17:35:28.174Z" }
wheels = [
    { url = "https://files.pythonhosted.org/packages/b7/ce/149a00dd41f10bc29e5921b496af8b574d8413afcd5e30dfa0ed46c2cc5e/six-1.17.0-py2.py3-none-any.whl", hash = "sha256:4721f391ed90541fddacab5acf947aa0d3dc7d27b2e1e8eda2be8970586c3274", size = 11050, upload-time = "2024-12-04T17:35:26.475Z" },
]
`
)

// A native Python build adds uv as Render does (w8/m81): a uv.lock in the
// service's root directory opts in, empty or not, and UV_VERSION then picks an
// exact release; without the lockfile nothing changes and UV_VERSION is not
// read, even when it would be refused. The default follows the service's
// creation date as Render's uv-version table does (w8/328, w3/m636), and an
// unknown age keeps legacyUVVersion.
func TestResolveNativeUV(t *testing.T) {
	newService := toolchains.RenderDefaults20261103.Add(time.Hour)
	for _, tc := range []struct {
		name, request    string
		created          time.Time
		files            map[string]string // nil: no lockfile
		found            bool
		version, source  string
		wantErrSubstring string
	}{
		{name: "no lockfile"},
		{name: "no lockfile ignores UV_VERSION", request: "0.11.3"},
		{name: "no lockfile ignores an unusable UV_VERSION", request: "latest"},
		{name: "lockfile default, unknown age", files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: legacyUVVersion, source: "uv.lock"},
		// Each row of Render's table from bex's first service on, at its
		// boundary and inside it. The literals pin Render's captured
		// defaults, so the constants cannot drift silently.
		{name: "lockfile default, created when bex's first service could be", created: on2026(time.June, 5), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.10.2", source: "uv.lock"},
		{name: "lockfile default, created just before 2026-09-09", created: renderUVDefault20260909.Add(-time.Hour), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.10.2", source: "uv.lock"},
		{name: "lockfile default, created at 2026-09-09", created: renderUVDefault20260909, files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.12.10", source: "uv.lock"},
		{name: "lockfile default, created 2026-09-20", created: on2026(time.September, 20), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.12.10", source: "uv.lock"},
		{name: "lockfile default, created at 2026-10-12", created: toolchains.RenderDefaults20261012, files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.12.24", source: "uv.lock"},
		{name: "lockfile default, created 2026-10-20", created: on2026(time.October, 20), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.12.24", source: "uv.lock"},
		{name: "lockfile default, created just before 2026-11-03", created: toolchains.RenderDefaults20261103.Add(-time.Hour), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.12.24", source: "uv.lock"},
		{name: "lockfile default, created at 2026-11-03", created: toolchains.RenderDefaults20261103, files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.13.7", source: "uv.lock"},
		{name: "lockfile default, created 2026-11-05", created: on2026(time.November, 5), files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: "0.13.7", source: "uv.lock"},
		{name: "lockfile default, new service", created: newService, files: map[string]string{"uv.lock": uvProbeLock}, found: true, version: defaultUVVersion, source: "uv.lock"},
		{name: "empty lockfile", created: newService, files: map[string]string{"uv.lock": ""}, found: true, version: defaultUVVersion, source: "uv.lock"},
		{name: "exact override on a new service", created: newService, files: map[string]string{"uv.lock": uvProbeLock}, request: "0.12.10", found: true, version: "0.12.10", source: "UV_VERSION=0.12.10"},
		{name: "exact override", files: map[string]string{"uv.lock": uvProbeLock}, request: "0.12.10", found: true, version: "0.12.10", source: "UV_VERSION=0.12.10"},
		{name: "v-prefixed override", files: map[string]string{"uv.lock": uvProbeLock}, request: " v0.11.3 ", found: true, version: "0.11.3", source: "UV_VERSION=v0.11.3"},
		{name: "range", files: map[string]string{"uv.lock": uvProbeLock}, request: ">=0.12", wantErrSubstring: "UV_VERSION=>=0.12 is not a supported uv version; set an exact uv release such as " + defaultUVVersion},
		{name: "minor only", files: map[string]string{"uv.lock": uvProbeLock}, request: "0.12", wantErrSubstring: "UV_VERSION=0.12 is not a supported uv version"},
		{name: "latest", files: map[string]string{"uv.lock": uvProbeLock}, request: "latest", wantErrSubstring: "UV_VERSION=latest is not a supported uv version"},
		{name: "shell text", files: map[string]string{"uv.lock": uvProbeLock}, request: "0.12.10; curl x", wantErrSubstring: "UV_VERSION=0.12.10; curl x is not a supported uv version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"PYTHON_VERSION": "3.12"}
			if tc.request != "" {
				env["UV_VERSION"] = tc.request
			}
			choice, found, err := ResolveNativeUV(tc.created, env, files(tc.files))
			if tc.wantErrSubstring != "" {
				var unsupported *UnsupportedVersionError
				if !errors.As(err, &unsupported) || !strings.Contains(err.Error(), tc.wantErrSubstring) || found {
					t.Fatalf("ResolveNativeUV = %+v, %v, %v; want a tenant error containing %q", choice, found, err, tc.wantErrSubstring)
				}
				return
			}
			if err != nil || found != tc.found {
				t.Fatalf("ResolveNativeUV = %+v, found %v, %v; want found %v", choice, found, err, tc.found)
			}
			if found && (choice.Label != "uv" || choice.Line != tc.version || choice.Source != tc.source || choice.Image != "") {
				t.Errorf("choice = %+v, want uv %s from %q", choice, tc.version, tc.source)
			}
		})
	}
	choice, _, _ := ResolveNativeUV(newService, nil, func(string) ([]byte, bool) { return nil, true })
	// uv.lock opts in without naming a version: Render's line says its
	// default (w9/139).
	if got := shown(choice.Narration()); got != "==> Using uv version 0.13.7 (default)"+uvDocs {
		t.Errorf("narration = %q", got)
	}
}

// The uv install lands between the selected Python's FROM and the
// source/build, on every Python line, beside Poetry and the JavaScript tools;
// the lockfile is read at the service's root directory, not the checkout's; a
// refused request leaves the Dockerfile alone; other runtimes never gain uv.
func TestResolveNativeBuildAddsUVToPythonUVProjects(t *testing.T) {
	o := nativeOptions()
	o.Runtime = "python"
	const install = "RUN /usr/local/bin/python -m venv /opt/bex/uv && /opt/bex/uv/bin/pip install --no-cache-dir --disable-pip-version-check --no-input uv==0.12.10" +
		" && mkdir -p /opt/render/project/uv/bin && ln -s /opt/bex/uv/bin/uv /usr/local/bin/uv && ln -s /opt/bex/uv/bin/uv /opt/render/project/uv/bin/uv" +
		" && ln -s /opt/bex/uv/bin/uvx /usr/local/bin/uvx && ln -s /opt/bex/uv/bin/uvx /opt/render/project/uv/bin/uvx\n"
	for _, line := range nativeToolchains["python"].lines {
		bundle, dockerfile, src := writeResolveFixture(t, o, map[string]string{"PYTHON_VERSION": line.line, "UV_VERSION": "0.12.10"}, map[string]string{"uv.lock": uvProbeLock})
		choices, err := resolveNativeBuild("python", bundle, dockerfile, src)
		if err != nil || len(choices) != 4 || choices[0].Line != line.line || choices[1].Label != "Poetry" || choices[2].Label != "uv" || choices[2].Line != "0.12.10" || choices[3].Label != "Node" {
			t.Fatalf("python %s choices = %+v, %v; want Python, Poetry, uv, Node", line.line, choices, err)
		}
		df, _ := os.ReadFile(dockerfile)
		from := strings.Index(string(df), "\nFROM "+expectedNativeBase(line.image)+"\n")
		uv := strings.Index(string(df), "\n"+install)
		source, build := strings.Index(string(df), "\nCOPY . .\n"), strings.Index(string(df), "\nRUN --mount=type=secret")
		if from < 0 || uv < from || source < uv || build < source || !strings.Contains(string(df), "poetry==") {
			t.Fatalf("python %s: uv is not installed between FROM and the source/build beside Poetry:\n%s", line.line, df)
		}
	}

	// The uv step is the cache input: identical inputs resolve byte for byte,
	// and a version change changes only that step, which follows Poetry's.
	resolved := func(version string) string {
		bundle, dockerfile, src := writeResolveFixture(t, o, map[string]string{"UV_VERSION": version}, map[string]string{"uv.lock": uvProbeLock})
		if _, err := resolveNativeBuild("python", bundle, dockerfile, src); err != nil {
			t.Fatal(err)
		}
		df, _ := os.ReadFile(dockerfile)
		return string(df)
	}
	first, again, other := resolved("0.12.10"), resolved("0.12.10"), resolved("0.11.3")
	if first != again || strings.Replace(first, "uv==0.12.10", "uv==0.11.3", 1) != other {
		t.Fatalf("resolution is not a stable cache input:\n%s\n---\n%s", first, other)
	}
	if strings.Index(first, "/opt/bex/uv/bin/pip") < strings.Index(first, "/opt/bex/poetry/bin/pip") {
		t.Fatalf("uv's step does not follow Poetry's:\n%s", first)
	}

	// Without the lockfile the Dockerfile is exactly what it was before uv.
	bundle, dockerfile, src := writeResolveFixture(t, o, map[string]string{"UV_VERSION": "0.12.10"}, map[string]string{"requirements.txt": "six==1.17.0\n"})
	choices, err := resolveNativeBuild("python", bundle, dockerfile, src)
	if err != nil || len(choices) != 3 {
		t.Fatalf("no-lock choices = %+v, %v; want Python, Poetry, Node", choices, err)
	}
	if df, _ := os.ReadFile(dockerfile); strings.Contains(string(df), "/opt/bex/uv") {
		t.Fatalf("a project without uv.lock gained uv:\n%s", df)
	}

	// The resolver reads the service's root directory: a lockfile elsewhere in
	// the checkout does not opt the service in, and one in its rootDir does.
	for _, tc := range []struct {
		lockAt string
		want   bool
	}{{"apps/web/uv.lock", true}, {"uv.lock", false}} {
		bundle, dockerfile, checkout := writeResolveFixture(t, o, nil, nil)
		root := filepath.Join(checkout, "apps", "web")
		must(t, os.MkdirAll(root, 0o755))
		must(t, os.WriteFile(filepath.Join(checkout, tc.lockAt), []byte(uvProbeLock), 0o644))
		choices, err := resolveNativeBuild("python", bundle, dockerfile, root)
		if got := err == nil && len(choices) == 4 && choices[2].Label == "uv"; got != tc.want {
			t.Errorf("lockfile at %s: choices = %+v, %v; want uv %v", tc.lockAt, choices, err, tc.want)
		}
	}

	bundle, dockerfile, src = writeResolveFixture(t, o, map[string]string{"UV_VERSION": "latest"}, map[string]string{"uv.lock": uvProbeLock})
	before, _ := os.ReadFile(dockerfile)
	var unsupported *UnsupportedVersionError
	if _, err := resolveNativeBuild("python", bundle, dockerfile, src); !errors.As(err, &unsupported) {
		t.Fatalf("unsupported UV_VERSION = %v, want a tenant UnsupportedVersionError", err)
	}
	if after, _ := os.ReadFile(dockerfile); string(after) != string(before) {
		t.Error("a refused uv request rewrote the Dockerfile")
	}

	for _, runtime := range []string{"node", "ruby"} {
		o.Runtime = runtime
		bundle, dockerfile, src := writeResolveFixture(t, o, map[string]string{"UV_VERSION": "0.12.10"}, map[string]string{"uv.lock": uvProbeLock})
		if _, err := resolveNativeBuild(runtime, bundle, dockerfile, src); err != nil {
			t.Fatalf("%s: %v", runtime, err)
		}
		if df, _ := os.ReadFile(dockerfile); strings.Contains(string(df), "/opt/bex/uv") {
			t.Fatalf("%s build gained uv:\n%s", runtime, df)
		}
	}
}

// Poetry and uv answer at Render's own directories as well as by name, on a
// Python service and on a static site, and a static site whose command names
// those paths gets them (w41/042). Each directory holds only the tool's own
// commands and stays off PATH, so a bare name and a build that puts the
// directory first both run what they ran before.
func TestNativePythonToolsAnswerAtRendersDirectories(t *testing.T) {
	service := nativeOptions()
	service.Runtime = nativePythonRuntime
	static := staticPythonOptions()
	static.BuildCommand = "/opt/render/project/poetry/bin/poetry install --no-root && /opt/render/project/uv/bin/uv run mkdocs build"
	for name, c := range map[string]struct {
		o     Options
		files map[string]string
	}{
		"Python service": {service, map[string]string{"uv.lock": uvProbeLock}},
		"static site":    {static, map[string]string{"package.json": "{}"}},
	} {
		df, _ := resolveFixture(t, c.o, nil, c.files)
		for pkg, commands := range map[string][]string{"poetry": {"poetry"}, "uv": {"uv", "uvx"}} {
			layer, render := resolvedPythonToolLayer(t, df, pkg), nativeRenderToolBin(pkg)
			if !strings.Contains(layer, " && mkdir -p "+render+" && ") || strings.Count(layer, render+"/") != len(commands) {
				t.Errorf("%s: %s's step does not make %s and link its commands alone into it: %s", name, pkg, render, layer)
			}
			for _, command := range commands {
				for _, link := range []string{"/usr/local/bin/" + command, render + "/" + command} {
					if !strings.Contains(layer, " && ln -s /opt/bex/"+pkg+"/bin/"+command+" "+link) {
						t.Errorf("%s: %s is not linked at %s: %s", name, command, link, layer)
					}
				}
			}
			for line := range strings.SplitSeq(df, "\n") {
				if strings.HasPrefix(line, "ENV ") && strings.Contains(line, render) {
					t.Errorf("%s: %s is on the image's environment: %s", name, render, line)
				}
			}
		}
	}
}

// TestNativeImageRunsUV is w8/m81's execution gate: for a Python 3.12
// root-lock project, the authored build runs uv and a real `uv sync --locked`,
// and the started image runs `uv run` against the synced environment, both on
// the selected Python with the requested (or default) uv; uvx is on PATH, the
// application's own interpreter cannot import uv, and Poetry, Node and an
// opted-in Bun are still there. Poetry and uv answer at Render's directories
// too, which hold nothing else (w41/042).
// Opt-in: needs Docker and network for PyPI.
func TestNativeImageRunsUV(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	node24, _ := nativeToolchains[nativeNodeRuntime].find("24")
	for _, tc := range []struct {
		name, request, want string
		bun                 bool
	}{
		{"override-with-bun", "0.11.3", "0.11.3", true},
		{"default", "", legacyUVVersion, false}, // ResolveNativeBuild knows no creation time
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = "python"
			probe := `uv run python -c 'import importlib.util,platform,six; print("app-python=" + platform.python_version() + " six=" + six.__version__ + " app-imports-uv=" + str(importlib.util.find_spec("uv") is not None))'`
			o.BuildCommand = `uv --version > built.txt && uvx --version >> built.txt && uv sync --locked && ` + probe + ` >> built.txt`
			o.StartCommand = `echo "runtime $(uv --version)"; ` + probe + `; echo "poetry $(poetry --version)"; echo "node $(node --version)";` +
				` echo "bun $(bun --version 2>/dev/null || echo absent)"; echo "built $(cat built.txt | tr '\n' ' ')";` +
				// Render's directories answer too, hold only the tools'
				// commands, and leave python and pip to the virtualenv
				// when a build puts them first on PATH (w41/042).
				` echo "render $(/opt/render/project/poetry/bin/poetry --version) $(/opt/render/project/uv/bin/uv --version) $(/opt/render/project/uv/bin/uvx --version)";` +
				` echo render-dirs $(ls /opt/render/project/poetry/bin) $(ls /opt/render/project/uv/bin);` +
				` echo "first-on-path $(export PATH=/opt/render/project/poetry/bin:/opt/render/project/uv/bin:$PATH; command -v python pip | tr '\n' ' ')"`
			env := map[string]string{"PYTHON_VERSION": "3.12"}
			if tc.request != "" {
				env["UV_VERSION"] = tc.request
			}
			wantBun := "bun absent"
			if tc.bun {
				env["BUN_VERSION"] = "1.3"
				bun, _ := nativeBun.find("1.3")
				wantBun = "bun " + bun.version
			}
			tag := buildResolvedImage(t, o, env, map[string]string{"pyproject.toml": uvProbePyproject, "uv.lock": uvProbeLock},
				fmt.Sprintf("bex-native-uv-it-%s:%d", tc.name, os.Getpid()))
			out, err := exec.Command("docker", "run", "--rm", "--network", "none", tag).CombinedOutput()
			py312, _ := nativeToolchains["python"].find("3.12")
			app := "app-python=" + py312.version + " six=1.17.0 app-imports-uv=False"
			for _, want := range []string{
				"runtime uv " + tc.want,
				app,
				"poetry Poetry (version " + defaultPoetryVersion + ")",
				"node v" + node24.version,
				wantBun,
				"built uv " + tc.want,
				"uvx " + tc.want,
				"render Poetry (version " + defaultPoetryVersion + ") uv " + tc.want,
				"render-dirs poetry uv uvx\n",
				"first-on-path " + nativePythonVenv + "/bin/python " + nativePythonVenv + "/bin/pip \n",
			} {
				if err != nil || !strings.Contains(string(out), want) {
					t.Fatalf("run = %v\n%s; want %q", err, out, want)
				}
			}
			if strings.Count(string(out), app) != 2 {
				t.Fatalf("run =\n%s; want the synced app environment at build and at runtime", out)
			}
		})
	}
}
