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

package publish

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func fixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=qa", "GIT_AUTHOR_EMAIL=qa@example.com",
		"GIT_COMMITTER_NAME=qa", "GIT_COMMITTER_EMAIL=qa@example.com", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixtureRepo makes a one-commit repository at dir on branch, holding files
// (path → content).
func fixtureRepo(t *testing.T, dir, branch string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fixtureGit(t, dir, "init", "-q", "-b", branch)
	fixtureGit(t, dir, "add", ".")
	fixtureGit(t, dir, "commit", "-q", "-m", "fixture")
}

// directPublish runs the direct publish's real clone script for a parent
// whose site/theme is a submodule pinned behind the child's tip at url, with
// extra as runCloneOf takes it, and returns the staged tree, the termination
// message and the exit status.
func directPublish(t *testing.T, url func(root string) string, extra ...string) (out, msg string, code int) {
	t.Helper()
	root := t.TempDir()
	child, parent := filepath.Join(root, "child"), filepath.Join(root, "parent")
	for _, d := range []string{child, filepath.Join(parent, "site")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fixtureGit(t, child, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(child, "theme.css"), []byte("pinned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, child, "add", ".")
	fixtureGit(t, child, "commit", "-q", "-m", "pinned")
	pinned := fixtureGit(t, child, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(child, "theme.css"), []byte("tip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, child, "commit", "-q", "-am", "tip")
	fixtureGit(t, parent, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(parent, "site", "index.html"), []byte("site\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, parent, "config", "--file", ".gitmodules", "submodule.theme.path", "site/theme")
	fixtureGit(t, parent, "config", "--file", ".gitmodules", "submodule.theme.url", url(root))
	fixtureGit(t, parent, "update-index", "--add", "--cacheinfo", "160000,"+pinned+",site/theme")
	fixtureGit(t, parent, "add", ".gitmodules", "site/index.html")
	fixtureGit(t, parent, "commit", "-q", "-m", "parent")

	o := testOptions()
	o.Image, o.Repo, o.Ref, o.PublishPath = "", "file://"+parent, "main", "site"
	return runCloneOf(t, root, cloneContainer(o), extra...)
}

// runClone runs the direct publish's real clone script for o under root and
// returns the staged tree, the termination message and the exit status.
func runClone(t *testing.T, root string, o Options) (out, msg string, code int) {
	t.Helper()
	return runCloneOf(t, root, cloneContainer(o))
}

// runCloneOf is runClone for a clone container already built. extra is
// NAME=value pairs for the variables the container takes from a Secret, and
// for reaching a fake GitHub.
func runCloneOf(t *testing.T, root string, clone corev1.Container, extra ...string) (out, msg string, code int) {
	t.Helper()
	work := filepath.Join(root, "work")
	out = filepath.Join(root, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	term := filepath.Join(root, "termination-log")
	// The clone keeps bex_within's status at a fixed /tmp path, private to
	// each pod; parallel runs on one host get their own.
	script := strings.NewReplacer("/work", work, outMount, out, "/dev/termination-log", term,
		"/tmp/bex-", filepath.Join(root, "bex-")).Replace(clone.Command[2])
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always")
	for _, e := range clone.Env {
		if e.ValueFrom == nil {
			cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
		}
	}
	cmd.Env = append(cmd.Env, extra...)
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	raw, _ := os.ReadFile(term)
	return out, strings.TrimSpace(string(raw)), code
}

// w8/m89: a static site published straight from its repository gets the
// submodules its publish directory holds, at the commit the parent pins.
func TestDirectPublishIncludesPinnedSubmodules(t *testing.T) {
	out, msg, code := directPublish(t, func(string) string { return "../child" })
	theme, err := os.ReadFile(filepath.Join(out, "theme", "theme.css"))
	if code != 0 || err != nil || string(theme) != "pinned\n" {
		t.Fatalf("exit %d (%q), theme.css %q (%v); want the pinned child file staged", code, msg, theme, err)
	}
	if _, err := os.Stat(filepath.Join(out, "theme", ".git")); !os.IsNotExist(err) {
		t.Errorf("the submodule's gitfile was staged for upload: %v", err)
	}
}

// A submodule that cannot be fetched fails the build as the tenant's source
// (w32/028), in this operator's words, naming it, and stages nothing. It
// comes after the parent's checkout, so the message marks that and says
// git's meter from it (w41/038), which Ensure reads as the checkout's output,
// and the reason stays the sentence alone. GIT_PROGRESS_DELAY=0 draws what a
// checkout of two seconds or more would. The locale is one git has
// translations for, and its words stay the English ones on a host that has
// them (w8-routine/622).
func TestDirectPublishFailsOnAnUnreachableSubmodule(t *testing.T) {
	out, msg, code := directPublish(t, func(root string) string { return "file://" + filepath.Join(root, "missing") },
		"GIT_PROGRESS_DELAY=0", "LC_ALL=", "LC_MESSAGES=", "LANG=zh_CN.UTF-8", "LANGUAGE=zh_CN")
	entries, _ := os.ReadDir(out)
	const want = `could not fetch the submodule "site/theme" — check that its repository exists and that bex has access to it`
	failure, _, marked := strings.Cut(msg, checkedOutMark)
	if code != userSourceExit || failure != want || !marked || len(entries) != 0 {
		t.Fatalf("exit %d, message %q, staged %v; want a named failure, the checkout's mark and nothing staged", code, msg, entries)
	}
	obs := failedPublishObservation(t, cloneStep, int32(code), msg)
	if !obs.UserError || obs.Message != want {
		t.Errorf("observation = %+v, want the bare sentence flagged as a user error", obs)
	}
	if said := obs.CheckoutOutput; !strings.HasPrefix(said, "Updating files: ") || !strings.HasSuffix(said, ", done.") || strings.Contains(said, "\n") {
		t.Errorf("the checkout's output is %q; want the parent checkout's Updating files meter, ending done", said)
	}
}

// w4/565: a site published from the repository root stages its files, never
// the repository's .git directory, which the static server would serve.
func TestDirectPublishOfTheRepositoryRootLeavesGitMetadataOut(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureRepo(t, repo, "master", map[string]string{"README": "Hello World!\n", ".gitignore": "x\n", "docs/index.html": "docs\n"})

	for _, publishPath := range []string{"", "."} {
		o := testOptions()
		o.Image, o.Repo, o.Ref, o.PublishPath = "", "file://"+repo, "master", publishPath
		run := filepath.Join(root, "run"+publishPath)
		if err := os.MkdirAll(run, 0o755); err != nil {
			t.Fatal(err)
		}
		out, msg, code := runClone(t, run, o)
		if code != 0 {
			t.Fatalf("publish path %q: exit %d (%q)", publishPath, code, msg)
		}
		if _, err := os.Stat(filepath.Join(out, ".git")); !os.IsNotExist(err) {
			t.Errorf("publish path %q staged the repository's .git for upload: %v", publishPath, err)
		}
		for _, name := range []string{"README", ".gitignore", "docs/index.html"} {
			if _, err := os.Stat(filepath.Join(out, name)); err != nil {
				t.Errorf("publish path %q did not stage %s: %v", publishPath, name, err)
			}
		}
	}
}

// w32/028: a direct publish of a branch, commit or repository that cannot be
// fetched is the tenant's own source, as on a repo build (w7/m82). The real
// clone script exits userSourceExit, so the observation fails the build with
// the script's own sentence; git's 128 used to close the deploy update_failed.
func TestDirectPublishOfAnUnfetchableRefIsAUserSourceError(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureRepo(t, repo, "main", map[string]string{"index.html": "site\n"})

	for _, tc := range []struct{ name, repo, ref string }{
		{"missing branch", "file://" + repo, "no-such-branch-b97f"},
		{"missing commit", "file://" + repo, "0123456789abcdef0123456789abcdef01234567"},
		{"unreadable repository", "file://" + filepath.Join(root, "gone"), "main"},
	} {
		o := testOptions()
		o.Image, o.Repo, o.Ref, o.PublishPath = "", tc.repo, tc.ref, "."
		run := filepath.Join(root, strings.ReplaceAll(tc.name, " ", "-"))
		if err := os.MkdirAll(run, 0o755); err != nil {
			t.Fatal(err)
		}
		_, msg, code := runClone(t, run, o)
		want := `could not fetch "` + tc.ref + `" from this service's repository — check that the branch or commit exists and that bex still has access to the repo`
		if code != userSourceExit || msg != want {
			t.Errorf("%s: exit %d, message %q; want exit %d with %q", tc.name, code, msg, userSourceExit, want)
			continue
		}
		if obs := failedPublishObservation(t, cloneStep, int32(code), msg); !obs.UserError || obs.Message != want {
			t.Errorf("%s: observation = %+v, want the bare sentence flagged as a user error", tc.name, obs)
		}
	}
}

// w8/395: a direct publish whose publish directory does not exist fails in
// Render's sentence, naming the path as configured, not joined to the root
// directory, and reads as the publish step's build failure. w6/219: a root
// directory that does not exist, or is a file, fails in Render's line and its
// native builder's, as a static site's log on Render reads
// (wbdream10-cpu/master7#3), with no bex sentence. Each comes after the
// checkout, so its message marks that (checkedOutMark, w41/038), and the
// failure reason reads the lines above the mark alone.
func TestDirectPublishOfAMissingPublishDirectoryFailsInRendersWords(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureRepo(t, repo, "main", map[string]string{"site/index.html": "site\n"})

	for _, tc := range []struct {
		name, rootDir, publishPath string
		code                       int
		msg                        string
	}{
		{"missing publish directory", "site", "nope", missingDirectoryExit, "Publish directory nope does not exist!"},
		{"missing publish directory at the root", "", "./nope", missingDirectoryExit, "Publish directory ./nope does not exist!"},
		{"missing root directory", "gone", "dist", missingDirectoryExit,
			`Root directory "gone" does not exist. Verify the Root Directory configured in your service settings.` + "\n" +
				"builder.sh: line 51: cd: /opt/render/project/src/gone: No such file or directory"},
		{"root directory that is a file", "site/index.html", ".", missingDirectoryExit,
			`Root directory "site/index.html" does not exist. Verify the Root Directory configured in your service settings.` + "\n" +
				"builder.sh: line 51: cd: /opt/render/project/src/site/index.html: No such file or directory"},
	} {
		o := testOptions()
		o.Image, o.Repo, o.Ref, o.RootDir, o.PublishPath = "", "file://"+repo, "main", tc.rootDir, tc.publishPath
		run := filepath.Join(root, strings.ReplaceAll(tc.name, " ", "-"))
		if err := os.MkdirAll(run, 0o755); err != nil {
			t.Fatal(err)
		}
		_, msg, code := runClone(t, run, o)
		failure, _, marked := strings.Cut(msg, checkedOutMark)
		if code != tc.code || failure != tc.msg || !marked {
			t.Errorf("%s: exit %d, message %q; want exit %d with %q, then the checkout's mark", tc.name, code, msg, tc.code, tc.msg)
		}
		if obs := failedPublishObservation(t, cloneStep, int32(code), msg); !obs.UserError || obs.Message != appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, tc.msg) {
			t.Errorf("%s: observation = %+v, want the publish step's failure in Render's lines alone", tc.name, obs)
		}
	}
}

// w8/395: the extract step, the backstop for a build that left no publish
// directory, fails in the same sentence and exit, before the steps it
// stages for (an init container) or beside them (w37/m1147), which then
// read the site as not staged.
func TestExtractOfAMissingPublishDirectoryFailsInRendersWords(t *testing.T) {
	for _, beside := range []bool{false, true} {
		root := t.TempDir()
		term, out, staged := filepath.Join(root, "termination-log"), filepath.Join(root, "out"), filepath.Join(root, "staged")
		if err := os.Mkdir(staged, 0o755); err != nil {
			t.Fatal(err)
		}
		o := testOptions()
		o.PublishPath = "nope"
		extract := extractContainer(o, beside)
		script := strings.NewReplacer(outMount, out, "/dev/termination-log", term, stagedMount, staged).Replace(extract.Command[2])
		waited := make(chan error, 2)
		if beside {
			for _, signal := range []string{stagedForVariants, stagedForUpload} {
				go func() {
					waited <- stagesignal.Await(context.Background(), strings.Replace(signal, stagedMount, staged, 1), time.Minute)
				}()
			}
		}
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir, cmd.Env = root, os.Environ()
		for _, e := range extract.Env {
			cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
		}
		var exit *exec.ExitError
		if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != missingDirectoryExit {
			t.Fatalf("beside %v: extract = %v, want exit %d", beside, err, missingDirectoryExit)
		}
		if raw, _ := os.ReadFile(term); strings.TrimSpace(string(raw)) != "Publish directory nope does not exist!" {
			t.Fatalf("beside %v: termination message = %q, want Render's sentence", beside, raw)
		}
		if beside {
			for range 2 {
				if err := <-waited; !errors.Is(err, stagesignal.ErrNotStaged) {
					t.Errorf("a step beside the extract read %v, want stagesignal.ErrNotStaged", err)
				}
			}
		}
	}
}

// w41/m11: a native build's source carries the checkout's .git, so a site
// whose command copies its root directory into the directory it publishes,
// or that publishes an ancestor of it from an image that is no carrier, has
// .git there. The extract step stages the site without any .git, a directory
// or a submodule's gitfile, at any depth, and with every other file.
func TestExtractLeavesGitMetadataOutOfTheUpload(t *testing.T) {
	root := t.TempDir()
	site, out := filepath.Join(root, "site"), filepath.Join(root, "out")
	for name, content := range map[string]string{
		"index.html": "site\n", ".gitignore": "x\n", ".git/HEAD": "ref: refs/heads/main\n",
		".git/objects/pack/pack-1.pack": "PACK", "public/.git/config": "[core]\n", "vendor/theme/.git": "gitdir: ../../.git/modules/theme\n",
		"vendor/theme/style.css": "body{}\n", "docs/.github/workflow.yml": "on: push\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(site, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(site, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	o := testOptions()
	o.PublishPath = site
	extract := extractContainer(o, false)
	cmd := exec.Command("sh", "-c", strings.NewReplacer(outMount, out, "/dev/termination-log", filepath.Join(root, "term")).Replace(extract.Command[2]))
	cmd.Env = append(os.Environ(), "PUBLISH_PATH="+site)
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("extract: %v\n%s", err, log)
	}
	var staged []string
	if err := filepath.WalkDir(out, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(out, path)
			staged = append(staged, rel)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(staged)
	if want := []string{".gitignore", "docs/.github/workflow.yml", "index.html", "vendor/theme/style.css"}; !slices.Equal(staged, want) {
		t.Errorf("staged %q, want %q", staged, want)
	}
}

// w6/223: when a static site's installation lost access to its repository,
// mintCloneSecret writes an empty token into the clone Secret. The direct
// publish's clone script skips the credential helper when GIT_AUTH_TOKEN is
// empty and still clones and stages a public repository.
func TestDirectPublishWithEmptyTokenClonesAnonymously(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureRepo(t, repo, "main", map[string]string{"site/index.html": "public-site\n"})

	o := testOptions()
	o.Image, o.Repo, o.Ref, o.PublishPath, o.CloneSecret = "", "file://"+repo, "main", "site", "web-clone"
	clone := cloneContainer(o)
	script := clone.Command[len(clone.Command)-1]
	if !strings.Contains(script, `if [ -n "${GIT_AUTH_TOKEN:-}" ]; then set -- "$@" -c `) {
		t.Fatalf("clone script must guard the credential helper on non-empty GIT_AUTH_TOKEN:\n%s", script)
	}
	out, msg, code := runClone(t, root, o)
	if code != 0 || msg != "" {
		t.Fatalf("anonymous clone exited %d with %q, want 0", code, msg)
	}
	got, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil || string(got) != "public-site\n" {
		t.Fatalf("staged index.html = %q (%v), want public-site", got, err)
	}
}

// fixtureLinkedRepo is fixtureRepo with committed symbolic links besides the
// files (link path → target, as the link stores it).
func fixtureLinkedRepo(t *testing.T, dir string, files, links map[string]string) {
	t.Helper()
	for name, target := range links {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	fixtureRepo(t, dir, "main", files)
}

// directPublishFrom runs the direct publish's clone script for a fresh
// checkout of repo with rootDir and publishPath, in its own run directory.
func directPublishFrom(t *testing.T, repo, rootDir, publishPath string) (out, msg string, code int) {
	t.Helper()
	o := testOptions()
	o.Image, o.Repo, o.Ref, o.RootDir, o.PublishPath = "", "file://"+repo, "main", rootDir, publishPath
	return runClone(t, t.TempDir(), o)
}

// assertStagedNothing fails unless the publish staged no file for upload.
func assertStagedNothing(t *testing.T, name, out string) {
	t.Helper()
	if entries, err := os.ReadDir(out); err != nil || len(entries) != 0 {
		t.Errorf("%s: staged %v (%v); want nothing staged", name, entries, err)
	}
}

// A direct publish stages only the repository's own files: a publish
// directory that resolves outside the checkout, through a committed link at
// any step of its path, fails as the tenant's source, in the sentence a
// source build gives the same link (w21/m411), and stages nothing.
func TestDirectPublishRefusesPublishPathLinkOutOfRepo(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "site", "index.html"), []byte("not the repository's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	fixtureLinkedRepo(t, repo, map[string]string{"index.html": "site\n", "web/index.html": "web\n"}, map[string]string{
		"dist":     outside,
		"web/dist": filepath.Join(outside, "site"),
		"up":       "..",
		"nested":   "web/../up",
	})

	for _, tc := range []struct{ name, rootDir, publishPath string }{
		{"absolute link", "", "dist"},
		{"link above the checkout", "", "up"},
		{"link to a link above the checkout", "", "nested"},
		{"link as a parent of the publish directory", "", "dist/site"},
		{"link under the root directory", "web", "dist"},
	} {
		out, msg, code := directPublishFrom(t, repo, tc.rootDir, tc.publishPath)
		want := `the publish directory "` + tc.publishPath + `" is a link that leaves the repository`
		if failure, _, marked := strings.Cut(msg, checkedOutMark); code != userSourceExit || failure != want || !marked {
			t.Errorf("%s: exit %d, message %q; want exit %d with %q", tc.name, code, msg, userSourceExit, want)
		}
		assertStagedNothing(t, tc.name, out)
		if obs := failedPublishObservation(t, cloneStep, int32(code), msg); !obs.UserError || obs.Message != want {
			t.Errorf("%s: observation = %+v, want the bare sentence flagged as a user error", tc.name, obs)
		}
	}
}

// A root directory that resolves outside the checkout fails the same way,
// before its contents decide anything (a dependency manifest there would
// otherwise hand the release over to a build).
func TestDirectPublishRefusesRootDirLinkOutOfRepo(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(outside, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"package.json", "public/index.html"} {
		if err := os.WriteFile(filepath.Join(outside, name), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo := filepath.Join(root, "repo")
	fixtureLinkedRepo(t, repo, map[string]string{"index.html": "site\n"}, map[string]string{"app": outside, "up": ".."})

	for _, tc := range []struct{ name, rootDir, publishPath string }{
		{"absolute link", "app", "public"},
		{"absolute link publishing the root", "app", "."},
		{"link above the checkout", "up", "."},
	} {
		out, msg, code := directPublishFrom(t, repo, tc.rootDir, tc.publishPath)
		want := `the root directory "` + tc.rootDir + `" is a link that leaves the repository`
		if failure, _, marked := strings.Cut(msg, checkedOutMark); code != userSourceExit || failure != want || !marked {
			t.Errorf("%s: exit %d, message %q; want exit %d with %q", tc.name, code, msg, userSourceExit, want)
		}
		assertStagedNothing(t, tc.name, out)
	}
}

// Links that stay inside the checkout publish as before: a publish directory
// or root directory that names another directory of the repository.
func TestDirectPublishFollowsLinkInsideRepo(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureLinkedRepo(t, repo, map[string]string{"dist/index.html": "dist\n", "packages/web/build/index.html": "web\n"}, map[string]string{
		"public":              "dist",
		"web":                 "packages/web",
		"web-out":             "./packages/../packages/web/build",
		"packages/web/public": "build",
	})

	for _, tc := range []struct{ name, rootDir, publishPath, want string }{
		{"publish directory link", "", "public", "dist\n"},
		{"root directory link", "web", "build", "web\n"},
		{"publish directory link under a root directory link", "web", "public", "web\n"},
		{"link through a parent inside the repository", "", "web-out", "web\n"},
	} {
		out, msg, code := directPublishFrom(t, repo, tc.rootDir, tc.publishPath)
		got, err := os.ReadFile(filepath.Join(out, "index.html"))
		if code != 0 || err != nil || string(got) != tc.want {
			t.Errorf("%s: exit %d (%q), index.html %q (%v); want %q staged", tc.name, code, msg, got, err, tc.want)
		}
	}
}
