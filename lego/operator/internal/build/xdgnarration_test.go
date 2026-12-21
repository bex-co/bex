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
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// --- w8/429: a cached native build names its cache before its versions ---

// nativePodLog runs a native S3-cached build pod's phases in the pod's order
// and returns the build log they write together: cache-check against the rig's
// store, the clone against repo, cache-restore against the rig's store, the
// resolve phase's narration as cmd/native-resolve ends it, and the buildkit
// phase's own script, with its wrapper and log display, against a fake
// BuildKit printing transcript. It also returns the buildkit phase's exit
// status.
func nativePodLog(t *testing.T, o Options, cache *cacheScriptRig, narration, transcript string, env ...string) (string, int) {
	t.Helper()
	spec := s3Spec(o)
	order := phaseNames(&spec)
	phases := []string{cacheCheckPhase, clonePhase, cacheRestorePhase, nativeResolveContainer, buildkitPhase}
	for i := 1; i < len(phases); i++ {
		if slices.Index(order, phases[i-1]) < 0 || slices.Index(order, phases[i-1]) > slices.Index(order, phases[i]) {
			t.Fatalf("the pod no longer runs %v in that order: %v", phases, order)
		}
	}

	checked, err := cache.run(cachePhaseIn(&spec, cacheCheckPhase))
	if err != nil {
		t.Fatalf("cache-check: %v\n%s", err, checked)
	}
	cloned, code := runClone(t, o, t.TempDir())
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, cloned)
	}
	restored, err := cache.run(cachePhaseIn(&spec, cacheRestorePhase))
	if err != nil {
		t.Fatalf("cache-restore: %v\n%s", err, restored)
	}

	dir := t.TempDir()
	native, output, bin := filepath.Join(dir, "native"), filepath.Join(dir, "output"), filepath.Join(dir, "bin")
	writeFile(t, filepath.Join(native, "Dockerfile"), "# syntax=docker/dockerfile:1.7\nFROM "+wrapperBase+"\nCOPY . .\n")
	writeFile(t, filepath.Join(output, ".keep"), "")
	// The push beside BuildKit has ended (fakeTimeout).
	pushState := filepath.Join(dir, "push-state")
	if err := os.MkdirAll(pushState, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(pushState, filepath.Base(pushAliveFile)), 0o644); err != nil {
		t.Fatal(err)
	}
	retarget := strings.NewReplacer("/native/", native+"/", xdgInMount, cache.xin, xdgOutMount, cache.xout,
		cacheInMount, cache.in, cacheOutMount, cache.out, "/tmp/bex-", dir+"/bex-",
		"/dev/termination-log", filepath.Join(dir, "termination-log"), outputMount+"/", output+"/", pushStateMount+"/", pushState+"/")

	resolver := containerByName(spec.InitContainers, nativeResolveContainer)
	var resolved bytes.Buffer
	SayNativeNarration(narration, true, retarget.Replace(envValue(resolver.Env, NativeCacheTransferEnv)),
		retarget.Replace(NativeNarrationFile), &resolved)

	bk := cachePhaseIn(&spec, buildkitPhase)
	script := retarget.Replace(scriptOf(t, bk))
	if !strings.Contains(script, "bex_run buildctl-daemonless.sh") {
		t.Fatal("the buildkit phase no longer runs buildctl-daemonless.sh")
	}
	// buildctl-daemonless.sh starts the daemon and runs $BUILDCTL against it.
	script = "bex_fake_daemonless() { $BUILDCTL --addr=unix:///run/buildkit/buildkitd.sock \"$@\"; }\n" +
		strings.Replace(script, "bex_run buildctl-daemonless.sh", "bex_run bex_fake_daemonless", 1)
	writeFile(t, filepath.Join(dir, "transcript"), transcript)
	for name, body := range map[string]string{"buildctl": fakeBuildctl, "timeout": fakeTimeout} {
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", append([]string{"-eu", "-c", script, bk.Name}, bk.Args...)...)
	cmd.Env = append([]string{"PATH=" + bin + ":/usr/bin:/bin:/usr/sbin:/sbin", "FAKE_BUILDCTL_LOG=" + filepath.Join(dir, "calls"),
		"FAKE_XDG_OUT=" + cache.xout, "FAKE_TRANSCRIPT=" + filepath.Join(dir, "transcript")}, env...)
	values := expandedBuildValues(bk.Env)
	for _, e := range bk.Env {
		if e.ValueFrom == nil {
			cmd.Env = append(cmd.Env, e.Name+"="+retarget.Replace(values[e.Name]))
		}
	}
	built, err := cmd.CombinedOutput()
	exit := 0
	if err != nil {
		ee, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			t.Fatal(err)
		}
		exit = ee.ExitCode()
	}
	return checked + cloned + restored + resolved.String() + string(built), exit
}

// arrowLines is the log's `==>` lines with Render's codes removed.
func arrowLines(log string) []string {
	var lines []string
	for line := range strings.SplitSeq(shown(log), "\n") {
		if strings.HasPrefix(line, "==> ") {
			lines = append(lines, line)
		}
	}
	return lines
}

// cachedNativeOptions is a native Node build with BEX_BUILD_CACHE=s3 and a
// resolve phase, cloning the local repository repo.
func cachedNativeOptions(repo string) Options {
	o := xdgOpts()
	o.Repo, o.Ref, o.Branch, o.NativeResolverImage = "file://"+repo, "main", "main", "bex:resolver"
	return o
}

// nodeNarration is the resolve phase's narration for a Node service with no
// version signal, as cmd/native-resolve prints it.
func nodeNarration(t *testing.T) string {
	t.Helper()
	choice, err := ResolveNativeVersion(nativeNodeRuntime, nil, func(string) ([]byte, bool) { return nil, false })
	if err != nil {
		t.Fatal(err)
	}
	return choice.NarrationIn(NativeWorkdir, time.Time{}) + "\n"
}

// Render's log opens a cached build with `==> Downloading cache...` before
// `==> Cloning from` (w6/222), then `==> Checking out commit`, then
// `==> Downloaded … Extraction took …`, then the runtime's version and docs
// lines, then `==> Running build command '…'...` (ivanseibel/tretta's capture
// of Render's log API; w8/429). A first build has no cache line, and opens
// with `==> Cloning from`.
func TestACachedNativeBuildLogsTheCacheBeforeItsVersions(t *testing.T) {
	repo, head := cloneFixture(t)
	o := cachedNativeOptions(repo)
	narration := nodeNarration(t)
	command := "Running build command '" + o.BuildCommand + "'..."
	for _, tc := range []struct {
		name   string
		cached bool
		want   []string // the log's `==>` lines from its first, each by its start
	}{
		{"a restored cache", true, []string{"Downloading cache...", "Cloning from ", "Checking out commit " + head, "Downloaded ",
			"Using Node.js version ", "Docs on specifying a Node.js version", command}},
		{"a first build", false, []string{"Cloning from ", "Checking out commit " + head,
			"Using Node.js version ", "Docs on specifying a Node.js version", command}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newCacheScriptRig(t)
			if tc.cached {
				spec := s3Spec(o)
				cache.writeLayout(cache.out)
				writeFile(t, filepath.Join(cache.xout, xdgCacheObject), "archive bytes")
				if out, err := cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
					t.Fatalf("an earlier build's cache-save: %v\n%s", err, out)
				}
			}
			log, exit := nativePodLog(t, o, cache, narration, nativeTranscript(o.BuildCommand, ""))
			if exit != 0 {
				t.Fatalf("buildkit phase exited %d:\n%s", exit, log)
			}
			lines := arrowLines(log)
			if len(lines) < len(tc.want) {
				t.Fatalf("the log's lines are %q, want them to open with %q", lines, tc.want)
			}
			for i, want := range tc.want {
				if !strings.HasPrefix(lines[i], "==> "+want) {
					t.Fatalf("line %d is %q, want %q; the log's lines:\n%s", i, lines[i], "==> "+want, strings.Join(lines, "\n"))
				}
			}
			if n := strings.Count(log, narration); n != 1 {
				t.Errorf("the narration is in the log %d times:\n%s", n, log)
			}
			if strings.Contains(log, nativeNarrationLine) {
				t.Errorf("the wrapper's marker reached the log:\n%s", log)
			}
		})
	}
}

// w6/222: a bad ref on a cached native build still fails in the clone
// (ExitTenantError) without ever downloading the layer cache or XDG archive,
// and a cached build with a lost GitHub grant prints `Downloading cache...`,
// then the lost-access notice, then `Cloning from`, matching Render's order.
func TestABadRefOnACachedNativeBuildFailsWithoutDownloadingTheCache(t *testing.T) {
	repo, _ := cloneFixture(t)
	o := cachedNativeOptions(repo)
	o.Ref, o.Branch = "no-such-branch-w6-222", "no-such-branch-w6-222"
	spec := s3Spec(o)

	cache := newCacheScriptRig(t)
	cache.writeLayout(cache.out)
	writeFile(t, filepath.Join(cache.xout, xdgCacheObject), "archive bytes")
	if out, err := cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
		t.Fatalf("cache-save: %v\n%s", err, out)
	}

	checked, err := cache.run(cachePhaseIn(&spec, cacheCheckPhase))
	if err != nil {
		t.Fatalf("cache-check: %v\n%s", err, checked)
	}
	for _, call := range cache.calls() {
		if !strings.HasPrefix(call, "ls ") {
			t.Errorf("cache-check must only list the store, never download: %q", call)
		}
	}
	cloned, code := runClone(t, o, t.TempDir(), "GIT_AUTH_TOKEN=", repoAccessEnv+"=lost")
	if code != ExitTenantError {
		t.Fatalf("bad-ref clone exited %d, want ExitTenantError (%d):\n%s", code, ExitTenantError, cloned)
	}
	lines := arrowLines(checked + cloned)
	want := []string{
		"==> Downloading cache...",
		"==> It looks like we don't have access to your repo, but we'll try to clone it anyway.",
		"==> Cloning from ",
	}
	if len(lines) < len(want) {
		t.Fatalf("lines = %q, want at least %q", lines, want)
	}
	for i, prefix := range want {
		if !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("line %d = %q, want prefix %q", i, lines[i], prefix)
		}
	}
}

// The display prints the narration, not the wrapper, so a narration that
// quotes a registry's error (`Could not look up …`) never reaches the
// transcript whose tail classifies a failure: a build command that fails
// after it is still the tenant's, not a transient fault to retry.
func TestADeferredNarrationNeverClassifiesAFailure(t *testing.T) {
	repo, _ := cloneFixture(t)
	o := cachedNativeOptions(repo)
	cache := newCacheScriptRig(t)
	spec := s3Spec(o)
	cache.writeLayout(cache.out)
	writeFile(t, filepath.Join(cache.xout, xdgCacheObject), "archive bytes")
	if out, err := cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
		t.Fatalf("cache-save: %v\n%s", err, out)
	}
	lookup := "==> Could not look up node:22.1.0 (Get \"https://registry-1.docker.io/v2/\": dial tcp: i/o timeout); using the reviewed Node 22 image\n"
	log, exit := nativePodLog(t, o, cache, nodeNarration(t)+lookup, nativeTranscript(o.BuildCommand, "boom"), "FAKE_BUILD_RC=1")
	if exit != ExitTenantError {
		t.Fatalf("exit %d, want the tenant's %d:\n%s", exit, ExitTenantError, log)
	}
	if downloaded, looked := strings.Index(shown(log), "==> Downloaded "), strings.Index(log, lookup); downloaded < 0 || looked < downloaded {
		t.Errorf("the lookup line is not after the cache's line:\n%s", log)
	}
}

// SayNativeNarration leaves the narration for the buildkit phase only when
// cache-restore left its totals and the phase succeeded; otherwise the
// resolve phase prints it, as before w8/429.
func TestSayNativeNarrationWaitsOnlyForARestoredCache(t *testing.T) {
	const narration = "==> Using Node.js version 24.22.1 (default)\n"
	dir := t.TempDir()
	transfer, file := filepath.Join(dir, "transfer"), filepath.Join(dir, "narration")
	writeFile(t, transfer, "0 13 1\n")
	for _, tc := range []struct {
		name           string
		ok             bool
		transfer, file string
		deferred       bool
	}{
		{"a restored cache", true, transfer, file, true},
		{"a first build", true, filepath.Join(dir, "absent"), file, false},
		{"a build that keeps no cache", true, "", file, false},
		{"a failed phase", false, transfer, file, false},
		{"a file that cannot be written", true, transfer, filepath.Join(dir, "absent", "narration"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(file)
			var stdout bytes.Buffer
			SayNativeNarration(narration, tc.ok, tc.transfer, tc.file, &stdout)
			left, _ := os.ReadFile(file)
			if tc.deferred && (stdout.Len() != 0 || string(left) != narration) {
				t.Errorf("stdout %q, file %q; want the narration left in the file alone", stdout.String(), left)
			}
			if !tc.deferred && (stdout.String() != narration || len(left) != 0) {
				t.Errorf("stdout %q, file %q; want the narration printed now", stdout.String(), left)
			}
		})
	}
}

// Only a build that may restore $XDG_CACHE_HOME tells the resolve phase where
// cache-restore leaves its totals, and that phase reads them read-only.
func TestTheResolvePhaseSeesOnlyWhetherTheCacheWasRestored(t *testing.T) {
	cached := cachedNativeOptions(t.TempDir())
	clear := cached
	clear.SkipCacheImport = true
	registry := cached
	registry.CacheStore = CacheStore{}
	for name, o := range map[string]Options{"a restoring build": cached, "a clear-cache rebuild": clear, "the registry cache": registry} {
		spec := s3Spec(o)
		resolver := containerByName(spec.InitContainers, nativeResolveContainer)
		mount := mountByName(resolver.VolumeMounts, xdgInVolume)
		transfer := envValue(resolver.Env, NativeCacheTransferEnv)
		if o.SkipCacheImport || !o.xdgCache() {
			if mount != nil || transfer != "" {
				t.Errorf("%s: the resolve phase mounts %+v and reads %q, want neither", name, mount, transfer)
			}
			continue
		}
		if mount == nil || !mount.ReadOnly || mount.MountPath != xdgInMount || transfer != xdgTransfer {
			t.Errorf("%s: mount %+v, %s=%q; want %s read-only and %s", name, mount, NativeCacheTransferEnv, transfer, xdgInMount, xdgTransfer)
		}
		if !strings.Contains(scriptOf(t, cachePhaseIn(&spec, cacheRestorePhase)), "> "+xdgTransfer+"\n") ||
			!strings.Contains(xdgSeed, "[ -f "+xdgTransfer+" ]") {
			t.Errorf("%s: cache-restore and the wrapper no longer meet at %s", name, xdgTransfer)
		}
	}
}

// w6/231: a handed-over static site with no build command and no explicit Node
// version pin logs `==> Installing dependencies with npm...` directly after
// `==> Checking out commit … in branch main` (or after `==> Downloaded …` when
// cached), with no Node.js version or docs lines, matching Render's
// Anaxagorius/S.I.R.E.#24 and Ali5829511/N-M#17/#19/#22. A static site with a
// build command, or a no-build static site with an explicit Node pin, keeps
// the Node.js version and docs lines.
func TestNoBuildStaticSiteOmitsDefaultNodeLinesBetweenCheckoutAndInstall(t *testing.T) {
	repo, head := cloneFixture(t)
	install := []string{"==> Installing dependencies with npm...", "added 3 packages, and audited 4 packages in 1s", nativeStaticInstallDone}

	runCase := func(t *testing.T, o Options, env map[string]string, warm bool) []string {
		t.Helper()
		cache := newCacheScriptRig(t)
		spec := s3Spec(o)
		if warm {
			cache.writeLayout(cache.out)
			writeFile(t, filepath.Join(cache.xout, xdgCacheObject), "archive bytes")
			if out, err := cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
				t.Fatalf("cache-save: %v\n%s", err, out)
			}
		}
		choice, err := ResolveNativeVersion(nativeRuntime(o), env, func(string) ([]byte, bool) { return nil, false })
		if err != nil {
			t.Fatal(err)
		}
		resolver := containerByName(spec.InitContainers, nativeResolveContainer)
		quiet := envValue(resolver.Env, NativeQuietDefaultNodeEnv) == "1"
		narration := NarrateNativeChoices([]NativeChoice{choice}, NativeWorkdir, time.Time{}, quiet)
		var transcript string
		if strings.TrimSpace(o.BuildCommand) == "" {
			transcript = nativeRunTranscript(o, install, "DONE")
		} else {
			transcript = nativeRunTranscript(o, append(append([]string{}, install...), "built"), "DONE")
		}
		log, exit := nativePodLog(t, o, cache, narration, transcript)
		if exit != 0 {
			t.Fatalf("exit %d:\n%s", exit, log)
		}
		return arrowLines(log)
	}

	// Cold unpinned no-build static site: Cloning → Checking out → Installing → Empty build → Uploading.
	noBuild := cachedNativeOptions(repo)
	noBuild.StaticSite, noBuild.Runtime, noBuild.BuildCommand, noBuild.StartCommand, noBuild.StaticPublishPath = true, "", "", "", "dist"
	wantCold := []string{
		"==> Cloning from file://" + repo,
		"==> Checking out commit " + head + " in branch main",
		"==> Installing dependencies with npm...",
		"==> Empty build command; skipping build",
		"==> Uploading build...",
	}
	if got := runCase(t, noBuild, nil, false); !slices.Equal(got, wantCold) {
		t.Fatalf("cold unpinned no-build static site:\n got: %q\nwant: %q", got, wantCold)
	}

	// Warm (cached) unpinned no-build static site: still no Node.js lines after Downloaded.
	gotWarm := runCase(t, noBuild, nil, true)
	if len(gotWarm) != 7 || gotWarm[0] != "==> Downloading cache..." ||
		gotWarm[1] != "==> Cloning from file://"+repo ||
		gotWarm[2] != "==> Checking out commit "+head+" in branch main" ||
		!strings.HasPrefix(gotWarm[3], "==> Downloaded ") ||
		gotWarm[4] != "==> Installing dependencies with npm..." ||
		gotWarm[5] != "==> Empty build command; skipping build" ||
		gotWarm[6] != "==> Uploading build..." {
		t.Fatalf("warm unpinned no-build static site:\n got: %q", gotWarm)
	}

	// Explicit Node pin on a no-build static site keeps the version and docs lines.
	nodeVersion := func(line string) string {
		l, _ := nativeToolchains[nativeNodeRuntime].find(line)
		return l.version
	}
	gotPinned := runCase(t, noBuild, map[string]string{"NODE_VERSION": "22"}, false)
	wantPinned := []string{
		"==> Cloning from file://" + repo,
		"==> Checking out commit " + head + " in branch main",
		"==> Using Node.js version " + nodeVersion("22") + " via environment variable NODE_VERSION",
		"==> Docs on specifying a Node.js version: https://render.com/docs/node-version",
		"==> Installing dependencies with npm...",
		"==> Empty build command; skipping build",
		"==> Uploading build...",
	}
	if !slices.Equal(gotPinned, wantPinned) {
		t.Fatalf("pinned no-build static site:\n got: %q\nwant: %q", gotPinned, wantPinned)
	}

	// Static site WITH a build command keeps the default Node.js version and docs lines.
	withBuild := noBuild
	withBuild.BuildCommand = "npm run build"
	gotWithBuild := runCase(t, withBuild, nil, false)
	wantWithBuild := []string{
		"==> Cloning from file://" + repo,
		"==> Checking out commit " + head + " in branch main",
		"==> Using Node.js version " + nodeVersion("24") + " (default)",
		"==> Docs on specifying a Node.js version: https://render.com/docs/node-version",
		"==> Installing dependencies with npm...",
		"==> Running build command 'npm run build'...",
		"==> Uploading build...",
	}
	if !slices.Equal(gotWithBuild, wantWithBuild) {
		t.Fatalf("static site with build command:\n got: %q\nwant: %q", gotWithBuild, wantWithBuild)
	}
}
