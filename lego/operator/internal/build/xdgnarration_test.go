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
// resolve phase's narration (and pip, a static site's Python lines for its
// requirements.txt) as cmd/native-resolve ends it, and the buildkit phase's
// own script, with its wrapper and log display, against a fake BuildKit
// printing transcript. It also returns the buildkit phase's exit status.
func nativePodLog(t *testing.T, o Options, cache *cacheScriptRig, narration, pip, transcript string, env ...string) (string, int) {
	t.Helper()
	return nativePodLogIn(t, t.TempDir(), o, cache, narration, pip, transcript, env...)
}

// podToolchain is the Dockerfile nativePodLogIn's builds have, up to their
// source.
const podToolchain = "# syntax=docker/dockerfile:1.7\nFROM " + wrapperBase + "\n"

// nativePodLogIn is nativePodLog with the buildkit phase's volumes and state
// in dir, where a test can put a ready copy (dir/native-ready) first.
func nativePodLogIn(t *testing.T, dir string, o Options, cache *cacheScriptRig, narration, pip, transcript string, env ...string) (string, int) {
	t.Helper()
	spec := s3Spec(o)
	order := phaseNames(&spec)
	before, after := cacheCheckPhase, cacheRestorePhase
	if o.SkipCacheImport {
		before, after = "", cachePurgePhase
	}
	phases := slices.DeleteFunc([]string{before, clonePhase, after, nativeResolveContainer, buildkitPhase}, func(p string) bool { return p == "" })
	for i := 1; i < len(phases); i++ {
		if slices.Index(order, phases[i-1]) < 0 || slices.Index(order, phases[i-1]) > slices.Index(order, phases[i]) {
			t.Fatalf("the pod no longer runs %v in that order: %v", phases, order)
		}
	}

	var checked string
	var err error
	if before != "" {
		if checked, err = cache.run(cachePhaseIn(&spec, before)); err != nil {
			t.Fatalf("%s: %v\n%s", before, err, checked)
		}
	}
	cloned, code := runClone(t, o, t.TempDir())
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, cloned)
	}
	restored, err := cache.run(cachePhaseIn(&spec, after))
	if err != nil {
		t.Fatalf("%s: %v\n%s", after, err, restored)
	}

	native, output, bin := filepath.Join(dir, "native"), filepath.Join(dir, "output"), filepath.Join(dir, "bin")
	writeFile(t, filepath.Join(native, "Dockerfile"), podToolchain+nativeSourceAddLine+"\n")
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
		"/dev/termination-log", filepath.Join(dir, "termination-log"), outputMount+"/", output+"/", pushStateMount+"/", pushState+"/",
		nativeReadyMount, filepath.Join(dir, "native-ready"), buildkitState, filepath.Join(dir, "buildkit"))

	resolver := containerByName(spec.InitContainers, nativeResolveContainer)
	var resolved bytes.Buffer
	SayNativeNarration(narration, pip, true, retarget.Replace(envValue(resolver.Env, NativeInstallNarrationEnv)),
		retarget.Replace(envValue(resolver.Env, NativeCacheTransferEnv)), retarget.Replace(NativeNarrationFile), &resolved)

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
		"FAKE_XDG_OUT=" + cache.xout, "FAKE_CACHE_OUT=" + cache.out, "FAKE_TRANSCRIPT=" + filepath.Join(dir, "transcript"), "FAKE_STATE=" + filepath.Join(dir, "buildkit")}, env...)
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
			log, exit := nativePodLog(t, o, cache, narration, "", nativeTranscript(o.BuildCommand, ""))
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
	log, exit := nativePodLog(t, o, cache, nodeNarration(t)+lookup, "", nativeTranscript(o.BuildCommand, "boom"), "FAKE_BUILD_RC=1")
	if exit != ExitTenantError {
		t.Fatalf("exit %d, want the tenant's %d:\n%s", exit, ExitTenantError, log)
	}
	if downloaded, looked := strings.Index(shown(log), "==> Downloaded "), strings.Index(log, lookup); downloaded < 0 || looked < downloaded {
		t.Errorf("the lookup line is not after the cache's line:\n%s", log)
	}
}

// SayNativeNarration leaves the narration for the buildkit phase only when
// the phase succeeded and either the build installs a static site's
// dependencies (w41/029), which takes it to the install's file, or
// cache-restore left its totals; otherwise the resolve phase prints it, as
// before w8/429. A static site's Python lines for its requirements.txt go to a
// file of their own beside the install's (w41/039), or join the rest wherever
// that goes, never both.
func TestSayNativeNarrationWaitsOnlyForARestoredCache(t *testing.T) {
	const narration = "==> Using Node.js version 24.22.1 (default)\n"
	const python = "==> Using Python version 3.14.2 (default)\n"
	dir := t.TempDir()
	transfer, file, install := filepath.Join(dir, "transfer"), filepath.Join(dir, "narration"), filepath.Join(dir, "install-narration")
	writeFile(t, transfer, "0 13 1\n")
	unwritable := filepath.Join(dir, "absent", "install-narration")
	// A directory where a file would be written makes that one write fail.
	noPip, noInstall := filepath.Join(dir, "no-pip"), filepath.Join(dir, "no-install")
	for _, d := range []string{noPip + nativePipNarrationSuffix, noInstall} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name                    string
		ok                      bool
		install, transfer, file string
		left                    string // the file the narration is left in, or "" when printed now
		apart                   bool   // Python's lines are left in a file of their own
	}{
		{"a restored cache", true, "", transfer, file, file, false},
		{"a first build", true, "", filepath.Join(dir, "absent"), file, "", false},
		{"a build that keeps no cache", true, "", "", file, "", false},
		{"a failed phase", false, "", transfer, file, "", false},
		{"a file that cannot be written", true, "", transfer, filepath.Join(dir, "absent", "narration"), "", false},
		{"a static site's install", true, install, "", file, install, true},
		{"a static site's install after a restored cache", true, install, transfer, file, install, true},
		{"a static site's failed phase", false, install, transfer, file, "", false},
		{"an install file that cannot be written", true, unwritable, "", file, "", false},
		{"an install file that cannot be written after a restored cache", true, unwritable, transfer, file, file, false},
		{"a pip file that cannot be written", true, noPip, "", file, noPip, false},
		{"an install file that cannot be written beside a pip file that can", true, noInstall, "", file, "", false},
	} {
		for _, pip := range []string{"", python} {
			t.Run(tc.name+map[bool]string{true: " with a requirements.txt"}[pip != ""], func(t *testing.T) {
				for _, f := range []string{file, install, install + nativePipNarrationSuffix, noPip, noInstall + nativePipNarrationSuffix} {
					_ = os.Remove(f)
				}
				var stdout bytes.Buffer
				SayNativeNarration(narration, pip, tc.ok, tc.install, tc.transfer, tc.file, &stdout)
				rest, apart := narration+pip, ""
				if tc.apart {
					rest, apart = narration, pip
				}
				for _, f := range []string{file, install, noPip} {
					left, _ := os.ReadFile(f)
					if want := map[bool]string{true: rest}[f == tc.left]; string(left) != want {
						t.Errorf("%s holds %q, want %q", filepath.Base(f), left, want)
					}
				}
				for _, f := range []string{install, noInstall} {
					left, _ := os.ReadFile(f + nativePipNarrationSuffix)
					if want := map[bool]string{true: apart}[f == tc.install]; string(left) != want {
						t.Errorf("%s holds %q, want %q", filepath.Base(f)+nativePipNarrationSuffix, left, want)
					}
				}
				if want := map[bool]string{true: rest}[tc.left == ""]; stdout.String() != want {
					t.Errorf("stdout %q, want %q", stdout.String(), want)
				}
			})
		}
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
// the Node.js version and docs lines, after the install's line (w41/029).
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
		narration, _ := NarrateNativeChoices([]NativeChoice{choice}, NativeWorkdir, time.Time{}, quiet)
		var transcript string
		if strings.TrimSpace(o.BuildCommand) == "" {
			transcript = nativeRunTranscript(o, install, "DONE")
		} else {
			transcript = nativeRunTranscript(o, append(append([]string{}, install...), "built"), "DONE")
		}
		log, exit := nativePodLog(t, o, cache, narration, "", transcript)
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

	// Explicit Node pin on a no-build static site keeps the version and docs
	// lines, after the install's line, where a build command's site has them
	// (w41/029).
	nodeVersion := func(line string) string {
		l, _ := nativeToolchains[nativeNodeRuntime].find(line)
		return l.version
	}
	gotPinned := runCase(t, noBuild, map[string]string{"NODE_VERSION": "22"}, false)
	wantPinned := []string{
		"==> Cloning from file://" + repo,
		"==> Checking out commit " + head + " in branch main",
		"==> Installing dependencies with npm...",
		"==> Using Node.js version " + nodeVersion("22") + " via environment variable NODE_VERSION",
		"==> Docs on specifying a Node.js version: https://bex.co/docs/platform/native-runtimes#pin-a-version",
		"==> Empty build command; skipping build",
		"==> Uploading build...",
	}
	if !slices.Equal(gotPinned, wantPinned) {
		t.Fatalf("pinned no-build static site:\n got: %q\nwant: %q", gotPinned, wantPinned)
	}

	// Static site WITH a build command keeps the default Node.js version and
	// docs lines, after the install's line (w41/029).
	withBuild := noBuild
	withBuild.BuildCommand = "npm run build"
	gotWithBuild := runCase(t, withBuild, nil, false)
	wantWithBuild := []string{
		"==> Cloning from file://" + repo,
		"==> Checking out commit " + head + " in branch main",
		"==> Installing dependencies with npm...",
		"==> Using Node.js version " + nodeVersion("24") + " (default)",
		"==> Docs on specifying a Node.js version: https://bex.co/docs/platform/native-runtimes#pin-a-version",
		"==> Running build command 'npm run build'...",
		"==> Uploading build...",
	}
	if !slices.Equal(gotWithBuild, wantWithBuild) {
		t.Fatalf("static site with build command:\n got: %q\nwant: %q", gotWithBuild, wantWithBuild)
	}
}

// w41/029: a static site's build that installs its dependencies names its
// Node.js version where Render's log does, after the install's opening line
// and before the manager's output: `==> Installing dependencies with pnpm...`,
// then `==> Using Node.js version 22.16.0 (default)` and the docs line
// (Roman-De-Las-Heras/Portfolio#19, after a restored cache's line;
// failagainfailbetter/beatflow#4), and npm's the same
// (Dmengine/multivendorBackendAPI#16, dukens11-create/Flupflap#8). The
// install step's real output, run with stand-in managers, goes through the
// whole pod. A step that opens with another line (SKIP_INSTALL_DEPS=true,
// Bundler alone), a cached step, an install that ends the build and a
// failure before the step still name the versions once, before what
// follows, as the resolve phase did.
//
// A static site's Python lines, and its Poetry's, follow the pip install's
// line, after any install before it, as Render's static image prints a
// runtime's lines when it is first run (w41/039). A step that ends without
// that line (a pyproject.toml site, SKIP_INSTALL_DEPS=true) names them after
// the build command's line, where the command first runs Python (w41/m16). A
// cached step and a failure before the step name them with the rest; an
// install that ends the build before pip does not name them.
func TestAStaticSiteNamesItsNodeVersionAfterTheInstallLine(t *testing.T) {
	if exec.Command("bash", "-c", "type mapfile").Run() != nil {
		t.Skip("needs bash 4 or later, as every toolchain image has")
	}
	repo, head := cloneFixture(t)
	script := filepath.Join(t.TempDir(), "install-deps")
	writeFile(t, script, nativeStaticInstallScript)
	// installed is the install step's output in a tree of files, each tool a
	// stand-in that says it ran and exits with status.
	installed := func(t *testing.T, status string, env []string, files ...string) []string {
		t.Helper()
		stubs, src := t.TempDir(), t.TempDir()
		for _, tool := range []string{"npm", "yarn", "pnpm", "bundle"} {
			if err := os.WriteFile(filepath.Join(stubs, tool), []byte("#!/bin/sh\necho '"+tool+" ran'\nexit "+status+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range files {
			writeFile(t, filepath.Join(src, name), "{}")
		}
		cmd := exec.Command("bash", script)
		cmd.Dir, cmd.Env = src, append([]string{"PATH=" + stubs + ":/usr/bin:/bin"}, env...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != (status == "0") {
			t.Fatalf("install step = %v, want its tools' status %s:\n%s", err, status, out)
		}
		return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	}
	narration := nodeNarration(t)
	using, docs := "==> Using Node.js version ", "==> Docs on specifying a Node.js version: https://bex.co/docs/platform/native-runtimes#pin-a-version"
	python, err := ResolveNativeVersion(nativePythonRuntime, nil, func(string) ([]byte, bool) { return nil, false })
	if err != nil {
		t.Fatal(err)
	}
	poetry, err := ResolveNativePoetry(nil)
	if err != nil {
		t.Fatal(err)
	}
	python.pip, poetry.pip = true, true
	_, pipNarration := NarrateNativeChoices([]NativeChoice{python, poetry}, NativeWorkdir, time.Time{}, false)
	pyUsing := "==> Using Python version "
	py := []string{pyUsing, "==> Docs on specifying a Python version: https://bex.co/docs/platform/native-runtimes#pin-a-version",
		"==> Using Poetry version 2.1.3 (default)", "==> Docs on specifying a Poetry version: https://bex.co/docs/platform/native-runtimes#pin-a-version"}
	pipLine, pipRan := nativeStaticInstallOpening+nativeStaticPipInstall+"...", "pip ran"
	checkout := []string{"==> Cloning from file://" + repo, "==> Checking out commit " + head + " in branch main"}
	warm := []string{"==> Downloading cache...", checkout[0], checkout[1], "==> Downloaded "}
	command := "==> Running build command 'npm run build'..."
	uploading := "==> Uploading build..."
	npm, pnpm, yarn := []string{"package.json", "package-lock.json"}, []string{"package.json", "pnpm-lock.yaml"}, []string{"package.json", "yarn.lock"}
	// npmThen is the npm install's output, then more lines from the step.
	npmThen := func(status string, lines ...string) []string {
		out := installed(t, status, nil, npm...)
		return append(out[:len(out)-1], lines...)
	}
	for _, tc := range []struct {
		name   string
		warm   bool
		output []string // the step's output, before the command's
		end    string   // how the step ends (nativeRunTranscript), or "" for a failure before it
		want   []string // the log's lines from the first, each by its start: `==>` lines and the tools' own
		fails  bool     // the phase fails
		pip    bool     // the site asks for Python, which the resolve phase narrates apart with its Poetry
	}{
		{name: "npm", output: installed(t, "0", nil, npm...), end: "DONE",
			want: append(checkout, "==> Installing dependencies with npm...", using, docs, "npm ran", command, "built", uploading)},
		{name: "pnpm after a restored cache", warm: true, output: installed(t, "0", nil, pnpm...), end: "DONE",
			want: append(warm, "==> Installing dependencies with pnpm...", using, docs, "pnpm ran", command, "built", uploading)},
		{name: "Yarn", output: installed(t, "0", nil, yarn...), end: "DONE",
			want: append(checkout, "==> Installing dependencies with Yarn...", using, docs, "yarn ran", command, "built", uploading)},
		{name: "SKIP_INSTALL_DEPS=true", output: installed(t, "0", []string{"SKIP_INSTALL_DEPS=true"}, npm...), end: "DONE",
			want: append(checkout, using, docs, "==> Skipping dependency installation (SKIP_INSTALL_DEPS=true)", command, "built", uploading)},
		{name: "Bundler alone", output: installed(t, "0", nil, "Gemfile"), end: "DONE",
			want: append(checkout, using, docs, "==> Installing dependencies with bundler...", "bundle ran", command, "built", uploading)},
		{name: "pip alone", pip: true, output: []string{pipLine, pipRan, nativeStaticInstallDone}, end: "DONE",
			want: slices.Concat(checkout, []string{using, docs, pipLine}, py, []string{pipRan, command, "built", uploading})},
		{name: "pip after npm", pip: true, output: npmThen("0", pipLine, pipRan, nativeStaticInstallDone), end: "DONE",
			want: slices.Concat(checkout, []string{"==> Installing dependencies with npm...", using, docs, "npm ran", pipLine}, py, []string{pipRan, command, "built", uploading})},
		{name: "pip after Bundler", pip: true, output: []string{"==> Installing dependencies with bundler...", "bundle ran", pipLine, pipRan, nativeStaticInstallDone}, end: "DONE",
			want: slices.Concat(checkout, []string{using, docs, "==> Installing dependencies with bundler...", "bundle ran", pipLine}, py, []string{pipRan, command, "built", uploading})},
		{name: "a pyproject.toml site", pip: true, output: installed(t, "0", nil, "pyproject.toml"), end: "DONE",
			want: slices.Concat(checkout, []string{using, docs, command}, py, []string{"built", uploading})},
		{name: "a pyproject.toml site after npm", pip: true, output: installed(t, "0", nil, "package.json", "package-lock.json", "pyproject.toml"), end: "DONE",
			want: slices.Concat(checkout, []string{"==> Installing dependencies with npm...", using, docs, "npm ran", command}, py, []string{"built", uploading})},
		{name: "SKIP_INSTALL_DEPS=true beside a requirements.txt", pip: true, output: installed(t, "0", []string{"SKIP_INSTALL_DEPS=true"}, npm...), end: "DONE",
			want: slices.Concat(checkout, []string{using, docs, "==> Skipping dependency installation (SKIP_INSTALL_DEPS=true)", command}, py, []string{"built", uploading})},
		{name: "a failed pip install after npm", pip: true, output: npmThen("0", pipLine, pipRan, nativeStaticInstallFailed), end: "1", fails: true,
			want: slices.Concat(checkout, []string{"==> Installing dependencies with npm...", using, docs, "npm ran", pipLine}, py, []string{pipRan})},
		{name: "an npm install that ends the build before pip", pip: true, output: installed(t, "1", nil, npm...), end: "1", fails: true,
			want: append(checkout, "==> Installing dependencies with npm...", using, docs, "npm ran")},
		{name: "a cached step beside a requirements.txt", pip: true, end: "CACHED",
			want: slices.Concat(checkout, []string{using, docs}, py, []string{command, "==> Reusing the cached result", uploading})},
		{name: "a failure before the step beside a requirements.txt", pip: true, fails: true,
			want: slices.Concat(checkout, []string{using, docs}, py, []string{"==> Preparing the build failed: digest mismatch", "==> error: failed to solve: digest mismatch"})},
		{name: "a cached step", end: "CACHED",
			want: append(checkout, using, docs, command, "==> Reusing the cached result", uploading)},
		{name: "an install that ends the build", output: installed(t, "1", nil, npm...), end: "1", fails: true,
			want: append(checkout, "==> Installing dependencies with npm...", using, docs, "npm ran")},
		{name: "a failure before the step", fails: true,
			want: append(checkout, using, docs, "==> Preparing the build failed: digest mismatch", "==> error: failed to solve: digest mismatch")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := cachedNativeOptions(repo)
			o.StaticSite, o.Runtime, o.StartCommand, o.BuildCommand, o.StaticPublishPath = true, "", "", "npm run build", "dist"
			if !nativeStaticInstalls(o) {
				t.Fatal("the site no longer installs its dependencies")
			}
			cache := newCacheScriptRig(t)
			if tc.warm {
				spec := s3Spec(o)
				cache.writeLayout(cache.out)
				writeFile(t, filepath.Join(cache.xout, xdgCacheObject), "archive bytes")
				if out, err := cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
					t.Fatalf("an earlier build's cache-save: %v\n%s", err, out)
				}
			}
			transcript := hugoDigestMismatch + "\n"
			if tc.end != "" {
				output := tc.output
				if tc.end == "DONE" {
					output = append(slices.Clone(output), "built")
				}
				transcript = nativeRunTranscript(o, output, tc.end)
			}
			var env []string
			if tc.fails {
				env = append(env, "FAKE_BUILD_RC=1")
			}
			pip := ""
			if tc.pip {
				pip = pipNarration
			}
			log, exit := nativePodLog(t, o, cache, narration, pip, transcript, env...)
			if (exit != 0) != tc.fails {
				t.Fatalf("exit %d, want a failure: %v:\n%s", exit, tc.fails, log)
			}
			var got []string
			for line := range strings.SplitSeq(shown(log), "\n") {
				if strings.HasPrefix(line, "==> ") || strings.HasSuffix(line, " ran") || line == "built" {
					got = append(got, line)
				}
			}
			if len(got) != len(tc.want) {
				t.Fatalf("the log's lines are\n%q\nwant them to start with\n%q", got, tc.want)
			}
			for i, want := range tc.want {
				if !strings.HasPrefix(got[i], want) {
					t.Fatalf("line %d is %q, want %q; the log's lines:\n%s", i, got[i], want, strings.Join(got, "\n"))
				}
			}
			if n := strings.Count(log, narration); n != 1 {
				t.Errorf("the narration is in the log %d times:\n%s", n, log)
			}
			if want := map[bool]int{true: 1}[slices.Contains(tc.want, pyUsing)]; tc.pip && strings.Count(log, pipNarration) != want {
				t.Errorf("Python's narration is in the log %d times, want %d:\n%s", strings.Count(log, pipNarration), want, log)
			}
		})
	}

	// A service installs nothing first, and its resolve phase is told of no
	// install to wait for.
	service := cachedNativeOptions(repo)
	spec := s3Spec(service)
	if got := envValue(containerByName(spec.InitContainers, nativeResolveContainer).Env, NativeInstallNarrationEnv); got != "" {
		t.Errorf("a service's resolve phase leaves its narration for an install, in %q", got)
	}
}
