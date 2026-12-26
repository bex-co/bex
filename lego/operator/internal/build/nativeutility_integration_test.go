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
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// This opt-in gate runs the actual generator/resolver and independent utility
// consumers. It never changes the production common-base pin or publishes.
// BEX_NATIVE_TEST_COMMON_IMAGE selects one real immutable common foundation.
// Python 3.13/3.14 replay requires BEX_NATIVE_TEST_WHEELHOUSE, an explicitly
// prepared offline wheel cache for pyvips3.2.0, Django5.2.18 and Poetry2.1.3;
// its test-only COPY/pip-config overlay is recorded beside the canonical recipe.
// BEX_NATIVE_TEST_OUTPUT retains recipes, command logs and actual output proofs.
// The original tool replay covers seven Node24 and six primary Python3.13
// cases; this local gate does not replace the 28 two-client hosted fixtures.
func TestNativeUtilityGeneratedImages(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 and BEX_NATIVE_TEST_COMMON_IMAGE to an immutable common image")
	}
	commonImage := nativeUtilityCommonImage(t)
	docker := nativeUtilityDockerConfig(t)
	wheelhouse := os.Getenv("BEX_NATIVE_TEST_WHEELHOUSE")
	prepareWheels := os.Getenv("BEX_NATIVE_TEST_PREPARE_WHEELS") == "1"
	if wheelhouse == "" && !prepareWheels {
		t.Fatal("common Python replay requires an explicit flat BEX_NATIVE_TEST_WHEELHOUSE for Python 3.13 and 3.14 Poetry/fixture dependencies")
	}
	output := t.TempDir()
	if requested := os.Getenv("BEX_NATIVE_TEST_OUTPUT"); requested != "" {
		must(t, os.MkdirAll(requested, 0o700))
		var err error
		output, err = os.MkdirTemp(requested, "native-utilities-")
		must(t, err)
		t.Logf("retained proof directory: %s", output)
	}
	originalCommon := nativeCommonBase
	t.Cleanup(func() { nativeCommonBase = originalCommon })
	files := nativeUtilityFixtureFiles(t)
	addCommonDefaultProofFiles(t, files)
	resolver := NewDockerHubResolver()
	for _, tc := range nativeUtilityCases() {
		t.Run(tc.name, func(t *testing.T) {
			nativeCommonBase = ""
			if tc.supplied {
				nativeCommonBase = commonImage
			}
			o := nativeOptions()
			o.Runtime, o.StaticSite, o.StaticPublishPath = tc.runtime, tc.static, "public"
			o.BuildCommand, o.StartCommand = tc.interpreter+" "+tc.build, tc.interpreter+" "+tc.start
			if tc.static || !tc.supplied || tc.removal != "" {
				o.StartCommand = ""
			}
			env := map[string]string{"NODE_VERSION": "24"}
			if tc.runtime == nativePythonRuntime {
				env = map[string]string{"PYTHON_VERSION": "3.13"}
			}
			if !tc.created.IsZero() {
				env = nil // Genuine creation-date default: no primary version signal.
			}
			bundle, dockerfile, source := writeResolveFixture(t, o, env, files)
			choices, err := ResolveNativeBuildExact(t.Context(), resolver, tc.created, tc.runtime, bundle, dockerfile, source, "")
			must(t, err)
			recipe, err := os.ReadFile(dockerfile)
			must(t, err)
			evidence := filepath.Join(output, tc.name)
			must(t, os.Mkdir(evidence, 0o700))
			must(t, os.WriteFile(filepath.Join(evidence, "Dockerfile.canonical"), recipe, 0o600))
			for _, choice := range choices {
				t.Logf("%s; image=%s", shown(choice.Narration()), choice.Image)
			}
			selection, selectionErr := nativeUtilitySelectionReceipt(choices, tc.expectedPythonVersion)
			must(t, os.WriteFile(filepath.Join(evidence, "resolved-choices.json"), selection, 0o600))
			must(t, selectionErr)
			caseWheels := wheelhouse
			if prepareWheels && tc.runtime == nativePythonRuntime {
				caseWheels = nativeUtilityPrepareWheels(t, docker, recipe, commonImage, bundle, source, evidence)
			}
			recipe, prerequisites, removalProbe := nativeUtilityTestLayers(t, recipe, commonImage, tc, caseWheels, source, evidence)
			must(t, os.WriteFile(dockerfile, recipe, 0o600))
			must(t, os.WriteFile(filepath.Join(evidence, "Dockerfile"), recipe, 0o600))
			must(t, os.Rename(dockerfile, filepath.Join(source, "Dockerfile")))
			tag := fmt.Sprintf("bex-native-utilities-%s:%d-%d", tc.name, os.Getpid(), time.Now().UnixNano())
			t.Cleanup(func() { nativeUtilityCleanup("image", "rm", "-f", tag) })
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Minute)
			defer cancel()
			build := exec.CommandContext(ctx, "docker", docker.buildArgs([]string{"--secret", "id=render-env,src=" + bundle, "-t", tag}, source, true)...)
			build.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
			log, buildErr := build.CombinedOutput()
			must(t, os.WriteFile(filepath.Join(evidence, "build.log"), log, 0o600))
			if tc.removal != "" {
				nativeUtilityRecordOmission(t, tc, log, buildErr, removalProbe, commonImage, evidence)
				return
			}
			if !tc.supplied {
				if buildErr == nil || !strings.Contains(string(log), "pg_restore") || !strings.Contains(string(log), "FileNotFoundError") {
					t.Fatalf("supplier-removed command must fail on pg_restore: %v\n%s", buildErr, log)
				}
				return
			}
			if buildErr != nil {
				t.Fatalf("generated offline build failed: %v\n%s", buildErr, log)
			}
			docker.runImage(t, tc, tag, evidence, prerequisites)
		})
	}
}

func nativeUtilityTestLayers(t *testing.T, recipe []byte, common string, tc nativeUtilityCase, wheelhouse, source, evidence string) ([]byte, bool, string) {
	t.Helper()
	prerequisites := common != "" && tc.runtime == nativePythonRuntime
	if prerequisites {
		copyNativeUtilityWheels(t, wheelhouse, source, evidence)
		overlay, err := afterNativeBase(string(recipe), common, "COPY .bex-test-wheels/ /opt/bex-test-wheels/\nENV PIP_NO_INDEX=1 PIP_FIND_LINKS=/opt/bex-test-wheels\n")
		must(t, err)
		recipe = []byte(overlay)
	}
	probe := ""
	if tc.removal != "" {
		// A unique test-only RUN key requires fresh controls instead of a
		// cached layer whose original stdout would no longer be available.
		probe = fmt.Sprintf("%s-%d", tc.name, time.Now().UnixNano())
		overlay, err := afterNativeBase(string(recipe), common, nativeUtilityRemovalLayer(tc.removal, probe))
		must(t, err)
		recipe = []byte(overlay)
	}
	return recipe, prerequisites, probe
}

func nativeUtilityRecordOmission(t *testing.T, tc nativeUtilityCase, log []byte, buildErr error, probe, common, evidence string) {
	t.Helper()
	if buildErr == nil || !nativeUtilityRemovalFailedAtOriginalCommand(string(log), probe, tc.wantFailure) {
		t.Fatalf("independent %s omission must reach the original command after healthy controls: %v\n%s", tc.removal, buildErr, log)
	}
	receipt, err := json.MarshalIndent(map[string]any{"case": tc.name, "removed_supplier": tc.removal, "fresh_stdout_probe": probe, "healthy_independent_prerequisites_observed": true, "original_command_expected_failure_observed": true, "expected_failure": tc.wantFailure, "common_base": common, "scope": "test-only removal layer; no runtime or hosted acceptance"}, "", "  ")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(evidence, "omission-receipt.json"), receipt, 0o600))
}

func TestNativeOriginalReplayHTTPOracles(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("python3 is required for the retained original HTTP-oracle controls")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "testdata/native-utilities/original-cases_test.py", "-v")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("offline original HTTP-oracle controls: %v\n%s", err, output)
	}
}

type nativeUtilityCase struct {
	name, runtime, interpreter, build, start string
	expectedPythonVersion                    string
	removal, wantFailure                     string
	static, supplied                         bool
	created                                  time.Time
}

// nativeUtilityCases lists the utility cohort. A supplied case builds on the
// common image; supplier-removed builds the same Node recipe on the official
// image, which has no PostgreSQL clients.
func nativeUtilityCases() []nativeUtilityCase {
	// runtime is the primary the omitted milestone's original case runs on.
	omissions := []struct{ name, mid, failure, runtime string }{
		{"jq", "98", "jq: command not found", nativeNodeRuntime},
		{"rsync", "98", "rsync: command not found", nativeNodeRuntime},
		{"pandoc", "93", "pandoc: command not found", nativeNodeRuntime},
		{"sqlite3", "94", "sqlite3: command not found", nativePythonRuntime},
		{"libvips", "95", "cannot load library 'libvips.so.42'", nativePythonRuntime},
		{"gettext", "96", "Can't find msgfmt. Make sure you have GNU gettext tools 0.19 or newer installed.", nativePythonRuntime},
		{"ghostscript", "97", "gs: command not found", nativePythonRuntime},
		{"typescript", "99", "tsc: command not found", nativeNodeRuntime},
		{"swig", "100", "swig: command not found", nativePythonRuntime},
		{"webpack", "101", "webpack: command not found", nativeNodeRuntime},
		{"pigz", "102", "pigz: command not found", nativePythonRuntime},
		{"python-metadata", "103", "No module named 'setuptools'", nativeNodeRuntime},
		{"python-pip", "103", "No module named pip", nativeNodeRuntime},
		{"python-headers", "103", "Python.h: No such file or directory", nativeNodeRuntime},
		{"zip", "107", "Error: spawnSync zip ENOENT", nativeNodeRuntime},
	}
	cases := make([]nativeUtilityCase, 0, 5+len(omissions))
	cases = append(cases,
		nativeUtilityCase{name: "supplier-removed", runtime: nativeNodeRuntime, interpreter: "/usr/bin/python3", build: "utility-check.py build"},
		nativeUtilityCase{name: "node-compute", runtime: nativeNodeRuntime, interpreter: "/usr/bin/python3", build: "utility-check.py build && /usr/bin/python3 original-cases.py build node", start: "utility-check.py runtime && /usr/bin/python3 original-cases.py runtime node", supplied: true},
		nativeUtilityCase{name: "node-static", runtime: nativeNodeRuntime, interpreter: "/usr/bin/python3", build: "utility-check.py build", static: true, supplied: true},
		nativeUtilityCase{name: "python313-original", runtime: nativePythonRuntime, interpreter: "/usr/local/bin/python3", build: "original-cases.py build python", start: "original-cases.py runtime python", supplied: true},
		// check-runtime.py probes every Node in the image for the
		// CVE-2026-111497 Brotli fix, so the case is created where Render's
		// dated defaults are Python 3.14.8 and Node 24.22.1, the 24 line's
		// first fixed release (w1/135): its 24.21.0 row before 2026-10-21
		// predates the fix (TestNativeUtilityExactDefaultCaseHasAFixedNode).
		nativeUtilityCase{name: "python3148-default", runtime: nativePythonRuntime, interpreter: "/usr/local/bin/python3", build: "check-runtime.py build 3.14.8", start: "check-runtime.py runtime 3.14.8", expectedPythonVersion: "3.14.8", supplied: true, created: renderNodeDefault20261021.Add(time.Second)},
	)
	for _, omitted := range omissions {
		// original-cases.py's mode is the runtime name, and its Python mode
		// insists on the primary's /usr/local interpreter.
		interpreter := "/usr/bin/python3"
		if omitted.runtime == nativePythonRuntime {
			interpreter = "/usr/local/bin/python3"
		}
		cases = append(cases, nativeUtilityCase{name: "missing-" + omitted.name, runtime: omitted.runtime, interpreter: interpreter, build: "original-cases.py build " + omitted.runtime + " " + omitted.mid, supplied: true, removal: omitted.name, wantFailure: omitted.failure})
	}
	return cases
}

// Keep lookup fallbacks before any prerequisite fetch or generated build; the
// final in-image version/loader/extension checks remain independent evidence.
func nativeUtilitySelectionReceipt(choices []NativeChoice, expectedPython string) ([]byte, error) {
	selected := make([]map[string]any, 0, len(choices))
	for _, choice := range choices {
		versions := []string{}
		for _, entry := range choice.imageEnv {
			if strings.HasPrefix(entry, "PYTHON_VERSION=") || strings.HasPrefix(entry, "NODE_VERSION=") || strings.HasPrefix(entry, "RUBY_VERSION=") {
				versions = append(versions, entry)
			}
		}
		selected = append(selected, map[string]any{"label": choice.Label, "line": choice.Line, "image": choice.Image,
			"source": choice.Source, "requested_exact": choice.Exact, "primary_image": choice.primaryImage,
			"runtime_environment": versions, "narration": shown(choice.Narration())})
	}
	var selectionErr error
	if expectedPython != "" {
		if len(choices) == 0 {
			selectionErr = fmt.Errorf("exact-default qualification requires Python %s; resolver returned no primary", expectedPython)
		} else {
			version, err := commonImageVariable(choices[0].imageEnv, "PYTHON_VERSION")
			if err != nil || version != expectedPython {
				selectionErr = fmt.Errorf("exact-default qualification requires Python %s; resolved line %s with PYTHON_VERSION=%q: %s", expectedPython, choices[0].Line, version, shown(choices[0].Narration()))
			}
		}
	}
	record := map[string]any{"choices": selected, "expected_python_version": expectedPython,
		"exact_default_precondition_applicable": expectedPython != "", "selection_precondition_passed": selectionErr == nil,
		"scope": "resolved image metadata and selection only; not generated-runtime or qualification success"}
	if selectionErr != nil {
		record["selection_error"] = selectionErr.Error()
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), selectionErr
}

func nativeUtilityRemovalFailedAtOriginalCommand(log, name, expected string) bool {
	// Require actual plain-progress stdout, not the echoed Dockerfile RUN
	// instruction or a preflight failure which happens to name the same tool.
	ready := regexp.MustCompile(`(?m)^#[0-9]+ [0-9.]+ BEX_SUPPLIER_REMOVAL_READY ` + regexp.QuoteMeta(name) + `$`)
	at := ready.FindStringIndex(log)
	return at != nil && strings.Contains(log[at[1]:], expected)
}

func TestNativeUtilityOmissionEvidenceRequiresActualReadyStdout(t *testing.T) {
	const probe = "missing-jq-123"
	const failure = "jq: command not found"
	for _, tc := range []struct {
		name, log string
		want      bool
	}{
		{"actual original failure", "#24 0.277 BEX_SUPPLIER_REMOVAL_READY " + probe + "\n#31 0.15 jq: command not found\n", true},
		{"Dockerfile echo is not stdout", "#24 [7/9] RUN jq --version && echo BEX_SUPPLIER_REMOVAL_READY " + probe + "\n#24 0.1 jq: command not found\n", false},
		{"unrelated later failure", "#24 0.277 BEX_SUPPLIER_REMOVAL_READY " + probe + "\n#31 0.15 No module named pip\n", false},
		{"another probe cannot qualify", "#24 0.277 BEX_SUPPLIER_REMOVAL_READY missing-jq-122\n#31 0.15 jq: command not found\n", false},
		{"earlier error cannot qualify", "#20 0.1 jq: command not found\n#24 0.277 BEX_SUPPLIER_REMOVAL_READY " + probe + "\n#31 0.15 unrelated error\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeUtilityRemovalFailedAtOriginalCommand(tc.log, probe, failure); got != tc.want {
				t.Fatalf("accepted unrelated or non-executed omission evidence: got %v, want %v", got, tc.want)
			}
		})
	}
}

// The cohort only runs on CI's published image, so an omission named in the
// table but missing from the removal switch would first panic there.
func TestNativeUtilityOmissionsHaveRemovalLayers(t *testing.T) {
	for _, tc := range nativeUtilityCases() {
		if tc.removal != "" {
			nativeUtilityRemovalLayer(tc.removal, tc.name)
		}
	}
}

func nativeUtilityRemovalLayer(removed, name string) string {
	const pythonControls = `/usr/bin/python3 -c 'import setuptools' && /usr/bin/python3 -m pip --version && /usr/bin/python3-config --includes && test -f /usr/include/python3.11/Python.h`
	var command string
	switch removed {
	case "jq":
		// Only the program goes; libjq and Oniguruma stay, and so does rsync, so
		// the original build fails at its jq step, before any manifest exists.
		command = `jq --version && rsync --version && rm /usr/bin/jq && test ! -e /usr/bin/jq && hash -r && ! command -v jq && test -e "$(dpkg -L libjq1 | grep '/libjq\.so\.1$')" && test -e "$(dpkg -L libonig5 | grep '/libonig\.so\.5$')" && rsync --version`
	case "rsync":
		// jq stays, so the original build writes its manifest and then fails at
		// the copy, as the second historical stage did.
		command = "jq --version && rsync --version && rm /usr/bin/rsync && test ! -e /usr/bin/rsync && hash -r && ! command -v rsync && jq --version"
	case "pandoc":
		// The packaged data must survive, so the original command fails on the
		// missing program alone. dash caches command paths, hence hash -r.
		command = "pandoc --version && rm /usr/bin/pandoc && test ! -e /usr/bin/pandoc && hash -r && ! command -v pandoc && test -f /usr/share/pandoc/data/abbreviations"
	case "sqlite3":
		// Only the program goes: the shared libsqlite3 must still answer SQL,
		// so the original command fails on the missing CLI alone.
		command = `sqlite3 -version && rm /usr/bin/sqlite3 && test ! -e /usr/bin/sqlite3 && hash -r && ! command -v sqlite3 && /usr/bin/python3 -c 'import sqlite3; print(sqlite3.connect(":memory:").execute("SELECT sqlite_version()").fetchone()[0])'`
	case "libvips":
		// Only the shared library goes; the tools' packages, headers and
		// pkg-config stay, so PyVips fails on the missing libvips.so.42 alone.
		command = `vips --version && rm $(dpkg -L libvips42 | grep '/libvips\.so\.42') && ldconfig && ! ldconfig -p | grep -q 'libvips\.so\.42' && /usr/bin/python3 -c 'import ctypes.util; assert ctypes.util.find_library("vips") is None' && test -f /usr/include/vips/vips.h && pkg-config --exists vips`
	case "gettext":
		// The four programs the original probe locates go; their libraries,
		// msgunfmt, gettext-base and the ITS data stay, so Django's
		// compilemessages fails on the missing msgfmt alone.
		command = "msgfmt --version && rm /usr/bin/msgfmt /usr/bin/msgmerge /usr/bin/msguniq /usr/bin/xgettext && hash -r && ! command -v msgfmt && ! command -v msgmerge && ! command -v msguniq && ! command -v xgettext && msgunfmt --version && envsubst --version && test -f /usr/share/gettext-0.21/its/metainfo.its"
	case "ghostscript":
		// Only the program goes; libgs, its init resources and the URW fonts
		// stay, so the original render fails on the missing gs alone.
		command = `gs --version && rm /usr/bin/gs && test ! -e /usr/bin/gs && hash -r && ! command -v gs && ldconfig -p | grep -q 'libgs\.so\.10' && test -f "$(dpkg -L libgs10-common | grep '/Resource/Init/gs_init\.ps$')" && test -f /usr/share/fonts/type1/urw-base35/NimbusSans-Regular.t1`
	case "typescript":
		// Only the /usr/bin/tsc wrapper goes; the private Node, the compiler
		// package and its platform binary with the standard library stay, so
		// the original build fails at its tsc step, after the before proof.
		command = `tsc --version && rm /usr/bin/tsc && test ! -e /usr/bin/tsc && hash -r && ! command -v tsc && /opt/bex/native-node-tools/node /opt/bex/native-node-tools/node_modules/typescript/bin/tsc --version && test -f /opt/bex/native-node-tools/node_modules/@typescript/typescript-linux-*/lib/lib.es2022.d.ts`
	case "swig":
		// Only the /usr/bin/swig link goes; swig4.0, its library and gcc stay,
		// so the original build fails at its swig step, after the before proof.
		command = `swig -version && rm /usr/bin/swig && test ! -e /usr/bin/swig && hash -r && ! command -v swig && swig4.0 -version | grep -q 'SWIG Version 4\.1\.0' && test -f "$(swig4.0 -swiglib)/python/python.swg" && gcc --version`
	case "webpack":
		// Only the /usr/bin/webpack wrapper goes; the private Node, webpack and
		// its CLI stay, so the original build fails at its webpack step, after
		// the before proof.
		command = `webpack --version && rm /usr/bin/webpack && test ! -e /usr/bin/webpack && hash -r && ! command -v webpack && /opt/bex/native-node-tools/node /opt/bex/native-node-tools/node_modules/webpack/bin/webpack.js --version && test -f /opt/bex/native-node-tools/node_modules/webpack-cli/bin/cli.js`
	case "pigz":
		// Only the pigz name goes; its unpigz hard link, zlib and gzip stay,
		// so the original build fails at its pigz step, after the before proof.
		command = `pigz --version && rm /usr/bin/pigz && test ! -e /usr/bin/pigz && hash -r && ! command -v pigz && printf 'zlib stays\n' | gzip -c | unpigz -c | grep -qx 'zlib stays' && ldconfig -p | grep -q 'libz\.so\.1'`
	case "python-metadata":
		command = pythonControls + " && rm -r /usr/lib/python3/dist-packages/setuptools && test ! -e /usr/lib/python3/dist-packages/setuptools && /usr/bin/python3 -m pip --version && test -f /usr/include/python3.11/Python.h"
	case "python-pip":
		command = pythonControls + " && rm -r /usr/lib/python3/dist-packages/pip && test ! -e /usr/lib/python3/dist-packages/pip && /usr/bin/python3 -c 'import setuptools' && test -f /usr/include/python3.11/Python.h"
	case "python-headers":
		command = pythonControls + " && rm -r /usr/include/python3.11 && test ! -e /usr/include/python3.11 && /usr/bin/python3 -c 'import setuptools' && /usr/bin/python3 -m pip --version"
	case "zip":
		// Only the zip program goes; unzip, zipinfo, the package's other tools
		// and libbz2 stay, so the original build fails at its first archive,
		// after the before proof.
		command = `zip -v >/dev/null && rm /usr/bin/zip && test ! -e /usr/bin/zip && hash -r && ! command -v zip && unzip -v | head -1 | grep -q '^UnZip 6\.00 ' && test -x /usr/bin/zipinfo && test -x /usr/bin/zipnote && test -x /usr/bin/zipcloak && test -x /usr/bin/zipsplit && ldconfig -p | grep -q 'libbz2\.so\.1\.0'`
	default:
		panic("unknown test-only native supplier removal")
	}
	return "RUN --network=none " + command + " && echo BEX_SUPPLIER_REMOVAL_READY " + name + "\n"
}

// nativeUtilityCommonImage is the real immutable common image a generated-image
// gate builds on, from BEX_NATIVE_TEST_COMMON_IMAGE.
func nativeUtilityCommonImage(t *testing.T) string {
	t.Helper()
	common := os.Getenv("BEX_NATIVE_TEST_COMMON_IMAGE")
	ref, digest, pinned := strings.Cut(common, "@")
	if !pinned || ref == "" || !digestPattern.MatchString(digest) {
		t.Fatal("BEX_NATIVE_TEST_COMMON_IMAGE must name a real immutable common image")
	}
	return common
}

func addCommonDefaultProofFiles(t *testing.T, files map[string]string) {
	t.Helper()
	deploy := filepath.Join("..", "..", "..", "..", "deploy")
	for _, path := range []string{"native-common/check-runtime.py", "native-base/check-primary-python.py", "native-base/check-brotli.py"} {
		content, err := os.ReadFile(filepath.Join(deploy, path))
		must(t, err)
		files[filepath.Base(path)] = string(content)
	}
}

func copyNativeUtilityWheels(t *testing.T, wheelhouse, source, evidence string) {
	t.Helper()
	entries, err := os.ReadDir(wheelhouse)
	must(t, err)
	if len(entries) == 0 {
		t.Fatal("test wheelhouse is empty")
	}
	target := filepath.Join(source, ".bex-test-wheels")
	must(t, os.Mkdir(target, 0o700))
	total := int64(0)
	records := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		must(t, err)
		total += info.Size()
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".whl") || info.Size() <= 0 || total > 128<<20 {
			t.Fatal("test wheelhouse must contain only regular wheels totalling at most 128MiB")
		}
		data, err := os.ReadFile(filepath.Join(wheelhouse, entry.Name()))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(target, entry.Name()), data, 0o600))
		records = append(records, map[string]any{"filename": entry.Name(), "bytes": len(data), "sha256": fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	manifest, err := json.MarshalIndent(map[string]any{"scope": "test-only offline prerequisites; no production common-image payload", "files": records}, "", "  ")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(evidence, "test-wheelhouse.json"), manifest, 0o600))
}

func nativeUtilityFixtureFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	must(t, filepath.WalkDir("testdata/native-utilities", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("fixture must not contain a symlink: %s", path)
		}
		relative, err := filepath.Rel("testdata/native-utilities", path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil {
			files[relative] = string(content)
		}
		return err
	}))
	for name, source := range map[string]string{"pg18.dump.b64": "archive.dump.b64", "pg18-rows.txt": "rows.txt"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "native-base", "testdata", source))
		must(t, err)
		files[name] = string(content)
	}
	return files
}
