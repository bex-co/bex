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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// clone_git_test.go is w41/m11. A native build command runs in a depth-1
// checkout of the deployed commit, as Render's does, and the .git it sees
// names nothing of the build: no credential, no pod.

// credentialedRepo is a two-commit repository served under a credentialed
// GitHub URL, as an App's repository URL may still be stored, through an
// insteadOf the clone's own transport leaves alone. It returns the URL, the
// env that serves it, and the head commit.
func credentialedRepo(t *testing.T) (url string, env []string, head string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "app")
	must(t, os.MkdirAll(filepath.Join(repo, "src"), 0o755))
	git(t, repo, "init", "-q", "-b", "main")
	must(t, os.WriteFile(filepath.Join(repo, "src", "index.js"), []byte("first\n"), 0o644))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "first")
	must(t, os.WriteFile(filepath.Join(repo, "src", "index.js"), []byte("second\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(repo, "Dockerfile"), []byte("FROM scratch\n"), 0o644))
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "second")
	url = "https://x-access-token:" + cloneTestToken + "@github.com/octo/app.git"
	return url, []string{"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_1=url.file://" + repo + ".insteadOf", "GIT_CONFIG_VALUE_1=" + url,
		// The reflog's identity, which a pod's would carry as its hostname.
		"GIT_COMMITTER_NAME=" + clonePodName, "GIT_COMMITTER_EMAIL=root@" + clonePodName,
	}, git(t, repo, "rev-parse", "HEAD")
}

const (
	cloneTestToken = "ghs_w41m11cloneToken"
	clonePodName   = "bld-tea-w41m11fixture-gen-7-x2k9q"
)

// gitFiles is every file under dir/.git with its bytes.
func gitFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	root := filepath.Join(dir, ".git")
	must(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		files[rel] = b
		return err
	}))
	return files
}

func TestNativeCloneLeavesACleanDepthOneGit(t *testing.T) {
	url, env, head := credentialedRepo(t)
	o := Options{Builder: BuilderNative, Repo: url, Ref: "main"}
	dest := t.TempDir()
	if out, code := runClone(t, o, dest, env...); code != 0 {
		t.Fatalf("clone exit %d:\n%s", code, out)
	}
	for _, check := range []struct{ args, want string }{
		{"rev-parse HEAD", head},
		{"rev-parse --is-shallow-repository", "true"},
		{"rev-list --count HEAD", "1"},
		{"status --porcelain", ""},
		// The repository as Render's clone line names it.
		{"remote get-url origin", "https://github.com/octo/app"},
	} {
		if got := git(t, dest, strings.Fields(check.args)...); got != check.want {
			t.Errorf("git %s = %q, want %q", check.args, got, check.want)
		}
	}
	for name, b := range gitFiles(t, dest) {
		for _, private := range []string{cloneTestToken, "x-access-token", clonePodName, "w41m11fixture"} {
			if bytes.Contains(b, []byte(private)) {
				t.Errorf(".git/%s holds %q", name, private)
			}
		}
		if strings.HasPrefix(name, "hooks/") || strings.HasPrefix(name, "logs/") || name == "FETCH_HEAD" {
			t.Errorf(".git/%s is still there", name)
		}
	}
}

// Two clones of one commit, made at different times, leave the same .git,
// so a rebuild of that commit keeps the build command's cached layer, whose
// key holds the mounted .git (nativeGitMount).
func TestNativeClonesOfOneCommitLeaveTheSameGit(t *testing.T) {
	url, env, _ := credentialedRepo(t)
	o := Options{Builder: BuilderNative, Repo: url, Ref: "main"}
	clones := make([]map[string][]byte, 0, 2)
	for i := range 2 {
		if i > 0 {
			time.Sleep(1100 * time.Millisecond) // a file time of its own
		}
		dest := t.TempDir()
		if out, code := runClone(t, o, dest, env...); code != 0 {
			t.Fatalf("clone %d exit %d:\n%s", i, code, out)
		}
		clones = append(clones, gitFiles(t, dest))
	}
	for name, b := range clones[0] {
		if other, ok := clones[1][name]; !ok || !bytes.Equal(b, other) {
			t.Errorf(".git/%s differs between two clones of one commit", name)
		}
	}
	if len(clones[0]) != len(clones[1]) {
		t.Errorf("two clones of one commit hold %d and %d files under .git", len(clones[0]), len(clones[1]))
	}
}

// Go stamps a binary built in a submodule checkout with the parent's commit:
// its VCS step runs git status and git log in the parent's .git, where the
// submodule reads as a directory of the checkout, and -buildvcs=true fails a
// build whose VCS information it cannot read.
func TestGoStampsABuildInASubmoduleCheckout(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go unavailable")
	}
	parent := submoduleFixture(t, "lib", func(string) string { return "../child" })
	must(t, os.WriteFile(filepath.Join(parent, "go.mod"), []byte("module example.com/w41m11\n\ngo 1.22\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(parent, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644))
	git(t, parent, "add", "go.mod", "main.go")
	git(t, parent, "commit", "-q", "-m", "go")
	head := git(t, parent, "rev-parse", "HEAD")
	dest := t.TempDir()
	if out, code := runClone(t, nativeCloneOptions(parent), dest); code != 0 {
		t.Fatalf("clone exit %d:\n%s", code, out)
	}
	build := exec.Command(gobin, "build", "-buildvcs=true", "-o", "app", ".")
	build.Dir, build.Env = dest, append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build in the checkout: %v\n%s", err, out)
	}
	stamp := exec.Command(gobin, "version", "-m", "app")
	stamp.Dir = dest
	out, err := stamp.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "vcs.revision="+head) || !strings.Contains(string(out), "vcs.modified=false") {
		t.Fatalf("go version -m: %v\n%s\nwant vcs.revision=%s, unmodified", err, out, head)
	}
}

// A Dockerfile build's context keeps what it held: no .git (Render's Docker
// builds are unmeasured, docs/ADR018/services-lifecycle.md).
func TestDockerfileCloneStillRemovesGit(t *testing.T) {
	url, env, _ := credentialedRepo(t)
	dest := t.TempDir()
	if out, code := runClone(t, Options{Builder: BuilderDockerfile, Repo: url, Ref: "main"}, dest, env...); code != 0 {
		t.Fatalf("clone exit %d:\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(dest, ".git")); !os.IsNotExist(err) {
		t.Errorf("a Dockerfile build's checkout keeps .git (%v)", err)
	}
}

// A static site publishing its root directory, whose build's source carries
// the checkout's .git, with a command that copied .git into its output and a
// submodule's gitfile: the carrier holds every other file and no .git.
func TestTheCarrierLeavesGitMetadataOut(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	o := carrierOptions(".")
	end, carried := nativeStaticCarrier(o)
	if !carried {
		t.Fatal("publish path . kept the whole image")
	}
	tmp := t.TempDir()
	workdir, out := filepath.Join(tmp, "whole"), filepath.Join(tmp, "out")
	for name, body := range map[string]string{
		"index.html": "i", ".gitignore": "x", ".github/workflow.yml": "w", ".git/HEAD": "ref: refs/heads/main\n",
		".git/objects/pack/pack-1.pack": "PACK", "public/.git/config": "[core]\n", "vendor/theme/.git": "gitdir: x\n",
		"vendor/theme/style.css": "s",
	} {
		writeFile(t, filepath.Join(workdir, filepath.FromSlash(name)), body)
	}
	cmd := exec.Command("bash", "-c", strings.ReplaceAll(stagingScript(t, end), nativeStaticOutDir, out))
	cmd.Dir = workdir
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("staging: %v\n%s", err, said)
	}
	var staged []string
	carrier := out + nativeSourceDir(o)
	must(t, filepath.WalkDir(carrier, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(carrier, path)
			staged = append(staged, filepath.ToSlash(rel))
		}
		return err
	}))
	slices.Sort(staged)
	if want := []string{".github/workflow.yml", ".gitignore", "index.html", "vendor/theme/style.css"}; !slices.Equal(staged, want) {
		t.Errorf("the carrier holds %q, want %q", staged, want)
	}
}

// The execution gate: the pinned Git image clones a repository, and a Go, a
// Node and a Python service and a static site publishing its root directory
// build from that checkout with the Job's own BuildKit arguments. Each
// build command reads the deployed commit and a shallow repository from git;
// the Go build stamps the commit with the service's secret file linked into
// its root directory; Node writes git config; Python's command removes .git,
// as Render's debugging guide has one do. A service's image keeps the .git
// its command left, and the static site's carrier holds none. Opt-in: needs
// Docker, pulls the pinned toolchain images.
func TestNativeBuildCommandRunsInTheCheckout(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to clone and build in the pinned images")
	}
	withoutCommonBase(t)
	const goRepo = "/opt/render/project/go/src/github.com/example/app"
	gitChecks := func(head string) string {
		return `test "$(git rev-parse HEAD)" = ` + head + ` && test "$(git rev-parse --is-shallow-repository)" = true && test -z "$(git status --porcelain --untracked-files=no)"`
	}
	for _, tc := range []struct {
		name, runtime, workdir string
		static                 bool
		files                  map[string]string
		build                  func(head string) string
		secret, keepsGit       bool
	}{
		{name: "go", runtime: "go", workdir: goRepo + "/cmd/api", secret: true, keepsGit: true,
			files: map[string]string{
				"go.mod":          "module example.com/w41m11\n\ngo 1.22\n",
				"cmd/api/main.go": "package main\n\nfunc main() {}\n",
			},
			build: func(head string) string {
				return gitChecks(head) + ` && go build -o app . && go version -m app | grep -F vcs.revision=` + head + ` && test "$(readlink api.env)" = /etc/secrets/api.env`
			}},
		{name: "node", runtime: "node", workdir: NativeWorkdir, keepsGit: true,
			files: map[string]string{"package.json": `{"name":"w41m11","version":"1.0.0"}`},
			build: func(head string) string {
				return gitChecks(head) + ` && git config core.hooksPath .husky && node -e "process.stdout.write(require('child_process').execSync('git rev-parse HEAD'))" > rev.txt && test "$(cat rev.txt)" = ` + head
			}},
		{name: "python", runtime: "python", workdir: NativeWorkdir,
			files: map[string]string{"requirements.txt": "\n"},
			build: func(head string) string {
				return gitChecks(head) + ` && python -c "import subprocess,sys; sys.exit(subprocess.check_output(['git','rev-parse','HEAD']).decode().strip() != '` + head + `')" && rm -rf .git tests/`
			}},
		{name: "static site", runtime: "node", workdir: NativeWorkdir, static: true,
			files: map[string]string{"index.html": "<h1>w41m11</h1>\n"},
			build: func(head string) string { return gitChecks(head) + ` && git rev-parse HEAD > commit.txt` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := filepath.Join(t.TempDir(), "app")
			must(t, os.MkdirAll(repo, 0o755))
			git(t, repo, "init", "-q", "-b", "main")
			must(t, os.WriteFile(filepath.Join(repo, "README"), []byte("older\n"), 0o644))
			git(t, repo, "add", ".")
			git(t, repo, "commit", "-q", "-m", "older")
			for name, content := range tc.files {
				must(t, os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o755))
				must(t, os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644))
			}
			git(t, repo, "add", ".")
			git(t, repo, "commit", "-q", "-m", "deployed")
			head := git(t, repo, "rev-parse", "HEAD")

			o := nativeInitOptions()
			o.Runtime, o.BuildEnv, o.RuntimeEnvSecret = tc.runtime, nil, ""
			o.BuildCommand, o.StartCommand = tc.build(head), "sleep 1"
			if tc.runtime == "go" {
				o.RootDir = "cmd/api"
			}
			if tc.secret {
				o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{"api.env"}
			}
			if tc.static {
				o.StaticSite, o.StartCommand, o.StaticPublishPath = true, "", "."
			}
			clone := o
			clone.Repo, clone.Ref = "file://"+repo, "main"
			src := t.TempDir()
			if out, code := runClone(t, clone, src); code != 0 {
				t.Fatalf("clone exit %d:\n%s", code, out)
			}
			var secrets map[string]string
			if tc.secret {
				secrets = map[string]string{"api.env": "SECRET=1"}
			}
			image := buildCheckoutImage(t, o, src, secrets)
			check := "cd " + tc.workdir + " && test ! -e .git/logs && test ! -e " + NativeWorkdir + "/.git && test ! -e " + goRepo + "/.git"
			if tc.keepsGit {
				// The service runs git against the commit it was built from.
				check = "cd " + tc.workdir + " && test \"$(git rev-parse HEAD)\" = " + head + " && test \"$(git rev-parse --is-shallow-repository)\" = true"
			}
			if tc.static {
				check += " && test -f index.html && test -f commit.txt && test -z \"$(find / -xdev -name .git)\""
			}
			if out, err := exec.Command("docker", "run", "--rm", "--entrypoint", "/bin/sh", image, "-c", check).CombinedOutput(); err != nil {
				t.Errorf("image layout: %v\n%s", err, out)
			}
		})
	}
}
