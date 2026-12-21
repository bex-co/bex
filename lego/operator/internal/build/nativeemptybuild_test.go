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
	"strconv"
	"strings"
	"testing"
)

// rendersEmptyBuildLine is Render's line for a build with no command, in the
// form of the `==> Running build command '…'...` it stands in for (w6/m782).
var rendersEmptyBuildLine = rendersShellLine("Empty build command; skipping build")

// nativeRunTranscript is BuildKit's plain progress for o's build command step
// as step 23, with output (lines BuildKit stamps) and then end: "DONE",
// "CACHED", or an exit code the step failed with.
func nativeRunTranscript(o Options, output []string, end string) string {
	script := nativeEnvLoaderPrefix
	if nativeStaticInstalls(o) {
		script += nativeStaticInstallStep
	}
	script += nativePublishCheckStep(o) + o.BuildCommand
	header := `#23 [stage-0 11/12] RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env ["/bin/bash","-c","` +
		strings.ReplaceAll(script, "\n", `\n`) + `"]`
	var b strings.Builder
	b.WriteString("#22 [stage-0 10/12] COPY <<BEX_LOAD_ENV /opt/bex/load-env\n#22 DONE 0.0s\n" + header + "\n")
	if end == "CACHED" {
		return b.String() + "#23 CACHED\n" + nativeAfterCommand
	}
	for _, l := range output {
		b.WriteString("#23 1.204 " + l + "\n")
	}
	if end == "DONE" {
		return b.String() + "#23 DONE 1.3s\n" + nativeAfterCommand
	}
	process := strconv.Quote("/bin/bash -c " + script)
	verdict := " did not complete successfully: exit code: " + end
	b.WriteString("#23 ERROR: process " + process + verdict + "\n------\n > " + strings.TrimPrefix(header, "#23 ") + ":\n")
	for _, l := range output {
		b.WriteString("1.204 " + l + "\n")
	}
	return b.String() + "------\nerror: failed to solve: process " + process + verdict + "\n"
}

// w6/m782: a native service whose build command is empty dispatches its build
// and builds its image with no command, and the image still starts with its
// start command. The
// step runs nothing of the tenant's, and its log reads Render's line where
// `==> Running build command '…'...` would be, then `==> Uploading build...`,
// whether the step ran or BuildKit served it from its cache. A build with a
// command never reads it.
func TestNativeBuildWithAnEmptyCommandSaysSoInPlace(t *testing.T) {
	o := nativeLogOptions("")
	if err := validateNativeOptions(o); err != nil {
		t.Fatalf("a native service with an empty build command: %v", err)
	}
	df := nativeDockerfile(o)
	if !strings.Contains(df, shellJSON(nativeEnvLoaderPrefix)+"\n") || !strings.Contains(df, "\nCMD "+shellJSON(o.StartCommand)+"\n") {
		t.Fatalf("the image must run only bex's loader at build and start with its start command:\n%s", df)
	}
	o.Client = fakeClient()
	if obs, err := EnsureBuild(t.Context(), o); err != nil || obs.Phase == PhaseFailed {
		t.Fatalf("dispatch of a native build with an empty command = %+v, %v", obs, err)
	}
	if out, err := runNativeBuildShell(t, o, prepareNativeEnv(t, o, nil)); err != nil || len(out) != 0 {
		t.Fatalf("the step of an empty command = %v, output %q; want it to run nothing and succeed", err, out)
	}
	for _, end := range []string{"DONE", "CACHED"} {
		log, _, exit := runBuildkit(t, o, nativeRunTranscript(o, nil, end), 0)
		if want := rendersEmptyBuildLine + "\n" + rendersRuntimeLine("Uploading build...") + "\n"; exit != 0 || log != want {
			t.Errorf("%s: exit %d, log:\n%q\nwant:\n%q", end, exit, log, want)
		}
	}
	for _, blank := range []string{" ", "\t\n"} {
		b := nativeLogOptions(blank)
		log, _, _ := runBuildkit(t, b, nativeRunTranscript(b, nil, "DONE"), 0)
		if !strings.HasPrefix(log, rendersEmptyBuildLine+"\n") || strings.Contains(log, "Running build command") {
			t.Errorf("a blank build command %q reads:\n%q", blank, log)
		}
	}
	command := nativeLogOptions("npm run build")
	for _, end := range []string{"DONE", "CACHED", "3"} {
		log, _, _ := runBuildkit(t, command, nativeRunTranscript(command, []string{"built"}, end), 0)
		if strings.Contains(log, "Empty build command") || !strings.HasPrefix(log, rendersShellLine("Running build command 'npm run build'...")) {
			t.Errorf("a build with a command (%s) reads:\n%q", end, log)
		}
	}
}

// A static site pinned to a runtime installs its dependencies first, so
// Render's line follows the install's output: before the publish directory's
// failure when the directory is missing, and before `==> Uploading build...`
// when it is there (Anaxagorius/S.I.R.E.#24).
func TestNativeStaticSiteWithAnEmptyCommandSaysSoAfterItsInstall(t *testing.T) {
	o := publishCheckOptions("dist")
	o.Runtime, o.BuildCommand = "node", ""
	if err := validateNativeOptions(o); err != nil {
		t.Fatalf("a static site with an empty build command: %v", err)
	}
	install := []string{"==> Installing dependencies with npm...", "added 3 packages in 1s"}
	installed := append(append([]string{}, install...), nativeStaticInstallDone)

	missing := append(append([]string{}, installed...), "==> Publish directory dist does not exist!")
	log, message, exit := runBuildkit(t, o, nativeRunTranscript(o, missing, nativePublishCheckExit), 1)
	if want := strings.Join(install, "\n") + "\n" + rendersEmptyBuildLine + "\n==> Publish directory dist does not exist!\n"; exit != ExitTenantError || log != want {
		t.Fatalf("exit %d, log:\n%q\nwant:\n%q", exit, log, want)
	}
	if obs := failedBuildkit(t, o, exit, message); obs.FailedStep != nativePublishStep || obs.Tail != "Publish directory dist does not exist!" {
		t.Errorf("FailedStep, Tail = %q, %q; want %q and Render's sentence", obs.FailedStep, obs.Tail, nativePublishStep)
	}

	log, _, exit = runBuildkit(t, o, nativeRunTranscript(o, installed, "DONE"), 0)
	if want := strings.Join(install, "\n") + "\n" + rendersEmptyBuildLine + "\n" + rendersRuntimeLine("Uploading build...") + "\n"; exit != 0 || log != want {
		t.Fatalf("exit %d, log:\n%q\nwant:\n%q", exit, log, want)
	}
}

// With no command the step runs only bex's preparation, so a failure of it
// names no command: never `error: build command ” exited …`, and the failure
// reason is the build environment's.
func TestNativeBuildWithAnEmptyCommandNamesNoCommandWhenItFails(t *testing.T) {
	o := nativeLogOptions("")
	log, message, exit := runBuildkit(t, o, nativeRunTranscript(o, nil, "1"), 1)
	if exit == 0 || !strings.Contains(log, "==> Preparing the build failed: ") ||
		strings.Contains(log, "build command") || strings.Contains(log, "Empty build command") {
		t.Fatalf("exit %d, log:\n%s", exit, log)
	}
	obs := failedBuildkit(t, o, exit, message)
	if obs.FailedStep != nativeBuildEnvironmentStep || !strings.Contains(obs.Tail, "the build step exited with code 1") ||
		strings.Contains(obs.Tail, "build command") {
		t.Errorf("FailedStep, Tail = %q, %q; want the build environment, naming no command", obs.FailedStep, obs.Tail)
	}
}
