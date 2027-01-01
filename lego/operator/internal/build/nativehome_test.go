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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// homeCases is a service of every native runtime, a static site and a build
// source, none of them old enough for nativePuppeteerMoved to matter.
func homeCases() map[string]Options {
	cases := map[string]Options{}
	for runtime := range nativeToolchains {
		o := nativeInitOptions()
		o.Runtime, o.ServiceCreatedAt = runtime, nativePuppeteerMoved
		cases[runtime] = o
	}
	static := cases[nativeNodeRuntime]
	static.StaticSite, static.Runtime, static.StartCommand, static.StaticPublishPath = true, "", "", "dist"
	cases["static"] = static
	source := cases[nativeNodeRuntime]
	source.BuildOnly, source.StartCommand = true, ""
	cases["build source"] = source
	return cases
}

// Every recipe gives the build command and the image Render's home, and npm its
// cache directory, once and after the source copy: the build nodes' ready copy
// and the dependency directories' key are made of the steps before it, so the
// release that moved the home kept both.
func TestNativeRecipeSetsRendersHomeForTheBuildAndTheService(t *testing.T) {
	for name, o := range homeCases() {
		df := nativeDockerfile(o)
		source, build := strings.Index(df, "\n"+nativeSourceCopyLine+"\n"), strings.Index(df, "\n"+nativeEnvRunMount)
		for _, line := range []string{"\nENV HOME=/opt/render\n", "\nCOPY <<'BEX_NPMRC' /usr/local/etc/npmrc\ncache=/opt/render/.cache\nBEX_NPMRC\n"} {
			if at := strings.Index(df, line); source < 0 || at < source || at > build || strings.Count(df, line) != 1 {
				t.Errorf("%s: %q is not once between the source copy and the build command:\n%s", name, line, df)
			}
		}
		// The link is made in the build alone: an image that kept it would have
		// a disk at /root mounted over /opt/render.
		static := o.StaticSite
		if unlinks := strings.Contains(df, "\n[ ! -L /root ] || rm -f /root\n"); unlinks == static {
			t.Errorf("%s: the image loses its link at /root = %v:\n%s", name, unlinks, df)
		}
	}
	// native-init has the same two directories.
	init, err := os.ReadFile(filepath.Join("..", "..", "cmd", "native-init", "roothome.go"))
	must(t, err)
	for _, line := range []string{fmt.Sprintf("\tserviceHome = %q\n", nativeHome), fmt.Sprintf("\trootHome = %q\n", nativeRootHome)} {
		if !strings.Contains(string(init), line) {
			t.Errorf("cmd/native-init/roothome.go lacks %q", line)
		}
	}
	// Without native-init nothing makes the link again, so the image keeps it.
	if df := nativeDockerfile(nativeOptions()); !strings.Contains(df, nativeHomeSaveEOF) || strings.Contains(df, "rm -f /root\n") {
		t.Errorf("an image that starts without native-init has no /root:\n%s", df)
	}
}

// homeRig is a build's directories on this host: home, root beside it, the
// cache mount and the image's own cache directory under it.
type homeRig struct {
	t                       *testing.T
	home, root, mount, kept string
}

func newHomeRig(t *testing.T) *homeRig {
	t.Helper()
	dir := t.TempDir()
	r := &homeRig{t: t, home: filepath.Join(dir, "home"), root: filepath.Join(dir, "root"),
		mount: filepath.Join(dir, "mount"), kept: filepath.Join(dir, "image-cache")}
	for _, d := range []string{r.home, r.mount, r.kept} {
		must(t, os.Mkdir(d, 0o755))
	}
	return r
}

// build runs o's loader and build command as the build's RUN does, with $HOME
// the image's and ~/.cache the mount, then the step after them.
func (r *homeRig) build(o Options, vars ...corev1.EnvVar) string {
	r.t.Helper()
	// "~/.cache" in the build is the mount; the image's own directory is under it.
	if _, err := os.Lstat(filepath.Join(r.home, ".cache")); err != nil {
		must(r.t, os.Symlink(r.mount, filepath.Join(r.home, ".cache")))
	}
	cmd := nativeBuildShell(r.t, o, prepareNativeEnv(r.t, o, vars),
		nativeXDGCacheHome, r.mount, nativeHome, r.home, nativeRootHome+" ", r.root+" ", nativeRootHome+"\n", r.root+"\n")
	cmd.Env = append(cmd.Env, "HOME="+r.home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("build: %v\n%s", err, out)
	}
	r.save(o)
	return string(out)
}

func (r *homeRig) save(o Options) {
	r.t.Helper()
	step := nativeHomeSave(o)
	_, body, _ := strings.Cut(step, "\n")
	body = strings.NewReplacer(nativeXDGCacheHome, r.kept, nativeHomeCacheDir, r.mount, nativeRootHome+" ", r.root+" ", nativeRootHome+"\n", r.root+"\n").
		Replace(body[:strings.LastIndex(body, nativeHomeSaveEOF)])
	if out, err := exec.Command("sh", "-c", body).CombinedOutput(); err != nil || len(out) != 0 {
		r.t.Fatalf("the step after the build command: %v, printed %q", err, out)
	}
}

// While the build command runs, /root is the home, with what the image had in
// it: a command that installs under ~ and runs the program by /root's path
// works, and so does one that writes /root and reads ~. A shell whose $HOME is
// its own, such as this test's, is left alone.
func TestNativeBuildsRootIsItsHome(t *testing.T) {
	gnuUserland(t)
	o := nativeInitOptions()
	o.ServiceCreatedAt = nativePuppeteerMoved
	r := newHomeRig(t)
	writeFile(t, filepath.Join(r.root, ".profile"), "stock")
	must(t, os.Mkdir(filepath.Join(r.root, ".ssh"), 0o700))
	writeFile(t, filepath.Join(r.home, "project", "src", "app.js"), "source")
	o.BuildCommand = `set -o errexit
mkdir -p ~/.local/bin && printf '#!/bin/sh\necho ran' > ~/.local/bin/uv && chmod +x ~/.local/bin/uv
` + r.root + `/.local/bin/uv; echo //registry/:_authToken=x > ` + r.root + `/.npmrc; cat ~/.npmrc ~/.profile; cd /tmp; cd $HOME/project/src; cat app.js`
	if out := r.build(o); out != "ran\n//registry/:_authToken=x\nstocksource" {
		t.Errorf("the build command saw %q", out)
	}
	if info, err := os.Stat(filepath.Join(r.home, ".ssh")); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the image's .ssh moved as %v, %v", info, err)
	}
	if info, err := os.Stat(r.home); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("the home took root's private mode: %v, %v", info, err)
	}
	if _, err := os.Lstat(r.root); err == nil {
		t.Error("the image keeps the link at /root")
	}

	other := newHomeRig(t)
	writeFile(t, filepath.Join(other.root, "mine"), "keep")
	o.BuildCommand = "true"
	cmd := nativeBuildShell(t, o, prepareNativeEnv(t, o, nil), nativeRootHome+" ", other.root+" ", nativeRootHome+"\n", other.root+"\n")
	if out, err := cmd.CombinedOutput(); err != nil || readOrEmpty(filepath.Join(other.root, "mine")) != "keep" {
		t.Errorf("a shell that is no build moved its /root: %v %s", err, out)
	}
}

// A service's own HOME reaches its build command, from a literal or a Secret.
func TestAServicesOwnHomeWinsInTheBuild(t *testing.T) {
	gnuUserland(t)
	for _, literal := range []bool{true, false} {
		o := nativeInitOptions()
		o.BuildCommand = `printf '%s' "$HOME"`
		own := []corev1.EnvVar{{Name: "HOME", Value: "/srv/own"}}
		o.BuildEnv = nil
		if literal {
			o.BuildEnv, own = own, nil
		}
		if out := newHomeRig(t).build(o, own...); out != "/srv/own" {
			t.Errorf("literal=%v: the command's HOME = %q", literal, out)
		}
	}
}

// What a build leaves in ~/.cache stays in the build cache, as on Render, except
// what the service's own settings name under /root/.cache and, for a service
// created before the home moved, Puppeteer's browser. Those ship, and the next
// build starts without them, as it did before, so old browsers do not pile up
// in the image.
func TestNativeBuildShipsWhatAServiceReadsFromItsOldCache(t *testing.T) {
	gnuUserland(t)
	older, newer := nativePuppeteerMoved.Add(-time.Second), nativePuppeteerMoved
	for name, tc := range map[string]struct {
		created      time.Time
		build, start string
		vars         []corev1.EnvVar
		ships        []string
	}{
		"a new service":                        {created: newer},
		"an older service":                     {created: older, ships: []string{"puppeteer"}},
		"a service of unknown age":             {ships: []string{"puppeteer"}},
		"an older one with its own directory":  {created: older, vars: []corev1.EnvVar{{Name: "PUPPETEER_CACHE_DIR", Value: "/opt/render/project/puppeteer"}}},
		"an older one with an empty directory": {created: older, vars: []corev1.EnvVar{{Name: "PUPPETEER_CACHE_DIR"}}, ships: []string{"puppeteer"}},
		"a variable":                           {created: newer, vars: []corev1.EnvVar{{Name: "PLAYWRIGHT_BROWSERS_PATH", Value: "/root/.cache/ms-playwright"}}, ships: []string{"ms-playwright"}},
		"a variable that names a file in it":   {created: newer, vars: []corev1.EnvVar{{Name: "CHROME", Value: "/root/.cache/puppeteer/chrome/chrome"}}, ships: []string{"puppeteer"}},
		"a variable that names all of it":      {created: newer, vars: []corev1.EnvVar{{Name: "XDG_CACHE_HOME", Value: "/root/.cache"}}, ships: []string{"ms-playwright", "pip", "puppeteer"}},
		"a variable that climbs out of it":     {created: newer, vars: []corev1.EnvVar{{Name: "X", Value: "/root/.cache/../.ssh"}}},
		"a variable with another home":         {created: newer, vars: []corev1.EnvVar{{Name: "X", Value: "/opt/render/.cache/pip"}}},
		"the start command":                    {created: newer, start: "PLAYWRIGHT_BROWSERS_PATH=/root/.cache/ms-playwright node .", ships: []string{"ms-playwright"}},
		"the build command":                    {created: newer, build: "ls /root/.cache/pip/ >/dev/null 2>&1; rm -rf /root/.cache;", ships: []string{"pip"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newHomeRig(t)
			for _, dir := range []string{"ms-playwright", "pip", "puppeteer"} {
				writeFile(t, filepath.Join(r.mount, dir, "chrome"), dir)
			}
			o := nativeInitOptions()
			o.ServiceCreatedAt, o.BuildEnv, o.BuildCommand, o.StartCommand = tc.created, nil, "true", "node ."
			if tc.build != "" {
				// The text is what the recipe reads; the shell here must not run it.
				o.BuildCommand = "true # " + tc.build
			}
			if tc.start != "" {
				o.StartCommand = tc.start
			}
			r.build(o, tc.vars...)
			left := []string{"ms-playwright", "pip", "puppeteer"}
			if !slices.Contains(tc.ships, "pip") || len(tc.ships) == 1 { // all of it also stays in the cache
				left = slices.DeleteFunc(left, func(dir string) bool { return slices.Contains(tc.ships, dir) })
			}
			for dir, want := range map[string][]string{r.kept: tc.ships, r.mount: left} {
				entries, err := os.ReadDir(dir)
				must(t, err)
				var got []string
				for _, entry := range entries {
					got = append(got, entry.Name())
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s holds %v, want %v", filepath.Base(dir), got, want)
				}
			}
			for _, dir := range tc.ships {
				if got := readOrEmpty(filepath.Join(r.kept, dir, "chrome")); got != dir {
					t.Errorf("%s shipped as %q", dir, got)
				}
			}
		})
	}
	static := homeCases()["static"]
	static.ServiceCreatedAt = older
	if df := nativeDockerfile(static); strings.Contains(df, nativeHomeKeepFile) || strings.Contains(df, nativeHomeSaveEOF) {
		t.Errorf("a static site, whose image never runs, keeps browsers in it:\n%s", df)
	}
}

// The execution gate: a Node service and a Python one, built by the pinned
// BuildKit from the recipe and run. Opt-in: needs a privileged Docker daemon
// and pulls the pinned toolchain images and an npm package.
func TestNativeImageHomeDirectory(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	withoutCommonBase(t)
	// What the build and the service both print. ssh asks the password file for
	// its home and not $HOME.
	const report = `echo "home=$HOME npm=$(npm config get cache) tool=$(/root/.local/bin/tool) ssh=$(ssh -G bexhost | sed -n 's/^hostname //p')"`
	for _, runtime := range []string{nativeNodeRuntime, nativePythonRuntime} {
		t.Run(runtime, func(t *testing.T) {
			o := nativeInitOptions()
			o.Runtime, o.RuntimeEnvSecret, o.ServiceCreatedAt = runtime, "", nativePuppeteerMoved.Add(-time.Hour)
			o.BuildEnv = []corev1.EnvVar{{Name: "PLAYWRIGHT_BROWSERS_PATH", Value: "/root/.cache/ms-playwright"}}
			o.BuildCommand = `set -o errexit
mkdir -p ~/.local/bin ~/.ssh ~/.cache/puppeteer ~/.cache/pip /root/.cache/ms-playwright
printf '#!/bin/sh\necho ran' > ~/.local/bin/tool && chmod +x ~/.local/bin/tool
printf 'Host bexhost\n  HostName from-home.example\n' > ~/.ssh/config
echo chrome > ~/.cache/puppeteer/chrome; echo firefox > "$PLAYWRIGHT_BROWSERS_PATH/firefox"; echo wheel > ~/.cache/pip/wheel
cd /tmp
cd $HOME/project/src
npm install --no-audit --no-fund is-odd@3.0.1
test -d ~/.cache/_cacache
sh report.sh > build.txt`
			o.StartCommand = "sh start.sh"
			files := map[string]string{"package.json": `{"name":"home","version":"1.0.0"}`, "report.sh": report, "start.sh": `cache=$(ls -A ~/.cache | tr '\n' ' '); sh report.sh; cat build.txt; cat ~/.cache/puppeteer/chrome /root/.cache/ms-playwright/firefox; echo "cache: ${cache}npm: $(ls -d ~/.npm 2>/dev/null) disk: $(cat ~/data/kept 2>/dev/null) source: $(ls ~/project/src 2>/dev/null | head -1)"; echo listening; exec sleep 60`, "disk.sh": `echo "home=$HOME $(cat ~/kept) $(ls /opt/render/project/src | head -1)"; echo listening; exec sleep 60`}
			image := buildRepositoryImage(t, o, files, nil)
			const seen = "npm=/opt/render/.cache tool=ran ssh=from-home.example\n"
			const built = "home=/opt/render " + seen

			disk := t.TempDir()
			writeFile(t, filepath.Join(disk, "kept"), "on the disk")
			for i, tc := range []struct {
				name, want string
				flags      []string
			}{
				{"the service", built + built + "chrome\nfirefox\ncache: ms-playwright puppeteer npm:  disk:  source: build.txt\n", nil},
				{"its own HOME", "home=/tmp " + seen + built, []string{"-e", "HOME=/tmp"}},
				{"a disk under /root", "home=/root " + seen + built + "chrome\nfirefox\ncache: ms-playwright puppeteer npm:  disk: on the disk source: build.txt\n", []string{"-v", disk + ":/root/data"}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					logs := runUntilListening(t, image, fmt.Sprintf("bex-home-%s-%d-%d", runtime, i, os.Getpid()), tc.flags)()
					if !strings.Contains(logs, tc.want) {
						t.Errorf("the service printed\n%s\nwant\n%s", logs, tc.want)
					}
				})
			}
			// A disk at /root is the home, and does not cover the source.
			logs := runUntilListening(t, image, fmt.Sprintf("bex-home-%s-disk-%d", runtime, os.Getpid()), []string{"-v", disk + ":/root"},
				"/bin/bash", "-c", "sh disk.sh")()
			if !strings.Contains(logs, "home=/root on the disk build.txt\n") {
				t.Errorf("with a disk at /root the service printed\n%s", logs)
			}
			if entries, _ := os.ReadDir(disk); len(entries) != 1 {
				t.Errorf("the start wrote %v to the customer's disk", entries)
			}
		})
	}
}
