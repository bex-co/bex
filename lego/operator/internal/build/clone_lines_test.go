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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// cloneFixture is a one-commit repository on main and that commit.
func cloneFixture(t *testing.T) (repo, head string) {
	t.Helper()
	repo = t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	must(t, os.WriteFile(filepath.Join(repo, "README"), []byte("hello\n"), 0o644))
	git(t, repo, "add", "README")
	git(t, repo, "commit", "-q", "-m", "first")
	return repo, git(t, repo, "rev-parse", "HEAD")
}

// lineAt is the index of the output line that is exactly want, -1 if none.
func lineAt(out, want string) int {
	return slices.Index(strings.Split(out, "\n"), want)
}

// w6/m771: the clone step opens the build log as Render's does, with
// `==> Cloning from <url>` before it fetches and `==> Checking out commit
// <sha> in branch <branch>` once it has checked out, both in the BuildShell
// form tretta's capture of Render's log API shows. The line names the full
// commit and the branch the service deploys, a pinned commit included.
func TestCloneWritesRendersCloneLines(t *testing.T) {
	repo, head := cloneFixture(t)
	for name, ref := range map[string]string{"branch tip": "main", "pinned commit": head} {
		t.Run(name, func(t *testing.T) {
			o := Options{Builder: BuilderNative, Repo: "file://" + repo, Ref: ref, Branch: "main"}
			out, code := runClone(t, o, t.TempDir(), "GIT_AUTH_TOKEN=tok-m771-never-printed")
			if code != 0 {
				t.Fatalf("clone exited %d:\n%s", code, out)
			}
			cloning := lineAt(out, renderlog.BuildShell.Line(renderlog.CloningFrom(renderlog.CloneURL(o.Repo))))
			checkout := lineAt(out, renderlog.BuildShell.Line(renderlog.CheckingOutCommit(head, "main")))
			if cloning != 0 || checkout != 1 {
				t.Fatalf("Cloning from at line %d and Checking out at line %d, want 0 then 1:\n%q", cloning, checkout, out)
			}
			if strings.Contains(out, "tok-m771-never-printed") || strings.Contains(out, renderlog.LostRepoAccess) {
				t.Errorf("a granted clone printed its token or the lost-access notice:\n%s", out)
			}
		})
	}
}

// A ref the repository does not have still fails as the tenant's own error,
// with `==> Cloning from` already written and no checkout line after it.
func TestCloneThatCannotFetchSaysCloningFromOnly(t *testing.T) {
	repo, _ := cloneFixture(t)
	o := Options{Builder: BuilderNative, Repo: "file://" + repo, Ref: "no-such-branch-m771", Branch: "no-such-branch-m771"}
	out, code := runClone(t, o, t.TempDir())
	if code != ExitTenantError {
		t.Fatalf("clone of a missing ref exited %d, want %d:\n%s", code, ExitTenantError, out)
	}
	if lineAt(out, renderlog.BuildShell.Line(renderlog.CloningFrom(renderlog.CloneURL(o.Repo)))) != 0 {
		t.Errorf("a failed fetch must still open with Cloning from:\n%q", out)
	}
	if strings.Contains(out, "Checking out commit") {
		t.Errorf("a fetch that failed checked nothing out:\n%s", out)
	}
}

// When bex-api found that the workspace's installation no longer grants the
// repository, the clone writes Render's notice first, plain as no capture
// shows its codes, and clones anonymously.
func TestCloneWithALostGrantSaysSoAndClonesAnyway(t *testing.T) {
	repo, head := cloneFixture(t)
	o := Options{Builder: BuilderNative, Repo: "file://" + repo, Ref: "main", Branch: "main"}
	out, code := runClone(t, o, t.TempDir(), "GIT_AUTH_TOKEN=", repoAccessEnv+"="+appv1alpha1.CloneAccessLost)
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, out)
	}
	notice := lineAt(out, renderlog.Plain.Line(renderlog.LostRepoAccess))
	cloning := lineAt(out, renderlog.BuildShell.Line(renderlog.CloningFrom(renderlog.CloneURL(o.Repo))))
	checkout := lineAt(out, renderlog.BuildShell.Line(renderlog.CheckingOutCommit(head, "main")))
	if notice != 0 || cloning != 1 || checkout != 2 {
		t.Fatalf("notice, Cloning from and Checking out at lines %d, %d, %d, want 0, 1, 2:\n%q", notice, cloning, checkout, out)
	}
}

// w3-routine/259: a build whose deploy log already opened with the clone (the
// direct static publish that handed it the release) writes neither the
// lost-access notice nor Cloning from again, and its Job says so.
func TestCloneNarratedElsewhereOpensWithTheCheckout(t *testing.T) {
	repo, head := cloneFixture(t)
	o := Options{Builder: BuilderNative, Repo: "file://" + repo, Ref: "main", Branch: "main", CloneNarrated: true}
	out, code := runClone(t, o, t.TempDir(), "GIT_AUTH_TOKEN=", repoAccessEnv+"="+appv1alpha1.CloneAccessLost)
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, out)
	}
	if lineAt(out, renderlog.BuildShell.Line(renderlog.CheckingOutCommit(head, "main"))) != 0 {
		t.Errorf("the clone must open with Checking out commit:\n%q", out)
	}
	if strings.Contains(out, "Cloning from") || strings.Contains(out, renderlog.LostRepoAccess) {
		t.Errorf("the clone repeated a line the deploy log already holds:\n%q", out)
	}
	for _, narrated := range []bool{true, false} {
		o := Options{Builder: BuilderNative, Repo: "https://github.com/octo/app", Name: "web", AppUID: "uid-1", Registry: "zot.test:5000",
			Revision: "gen-1", Namespace: "default", StaticSite: true, CloneNarrated: narrated}
		job := BuildJob(o, o.ImageRef())
		if got := cloneHasEnv(job, cloneNarratedEnv); got != narrated || !cloneWritesLines(job) {
			t.Errorf("a Job built with CloneNarrated=%v reads narrated=%v, writes lines=%v", narrated, got, cloneWritesLines(job))
		}
	}
}

// The clone step names the repository it was given in its display form only,
// with no credential, takes the branch from Options.Branch (the default branch
// when none is given), and reads the lost-access verdict from the clone
// Secret's optional key, so a Secret without it clones as before.
func TestCloneContainerCarriesTheLinesInputs(t *testing.T) {
	o := Options{Repo: "https://x-access-token:token@github.com/octo/app.git", Ref: "abc123", Branch: "release", CloneSecret: "web-clone"}
	env := map[string]corev1.EnvVar{}
	for _, e := range buildCloneContainer(o, defaultGitImage).Env {
		env[e.Name] = e
	}
	if got := env[cloneURLEnv].Value; got != "https://github.com/octo/app" {
		t.Errorf("%s = %q, want the address without its credential", cloneURLEnv, got)
	}
	if got := env[cloneBranchEnv].Value; got != "release" {
		t.Errorf("%s = %q, want release", cloneBranchEnv, got)
	}
	access := env[repoAccessEnv].ValueFrom
	if access == nil || access.SecretKeyRef == nil || access.SecretKeyRef.Name != "web-clone" ||
		access.SecretKeyRef.Key != appv1alpha1.CloneSecretAccessKey || access.SecretKeyRef.Optional == nil || !*access.SecretKeyRef.Optional {
		t.Errorf("%s = %+v, want the clone Secret's optional %q key", repoAccessEnv, access, appv1alpha1.CloneSecretAccessKey)
	}
	o.Branch, o.CloneSecret = "", ""
	env = map[string]corev1.EnvVar{}
	for _, e := range buildCloneContainer(o, defaultGitImage).Env {
		env[e.Name] = e
	}
	if got := env[cloneBranchEnv].Value; got != appv1alpha1.DefaultBranch {
		t.Errorf("%s with no branch = %q, want %q", cloneBranchEnv, got, appv1alpha1.DefaultBranch)
	}
	if _, ok := env[repoAccessEnv]; ok {
		t.Error("a public clone has no clone Secret to read a verdict from")
	}
}

// A build Job this operator makes writes the clone lines, so the reconciler
// records it for the release; one an older operator made does not.
func TestCloneWritesLinesReadsTheJob(t *testing.T) {
	o := Options{Builder: BuilderDockerfile, Repo: "https://github.com/octo/app", Ref: "main", Branch: "main",
		Name: "web", AppUID: "uid-1", Registry: "zot.test:5000", Revision: "gen-1", Namespace: "default"}
	job := BuildJob(o, o.ImageRef())
	if !cloneWritesLines(job) {
		t.Fatal("a Job this operator built must report that its clone writes the lines")
	}
	for i := range job.Spec.Template.Spec.InitContainers {
		c := &job.Spec.Template.Spec.InitContainers[i]
		c.Env = slices.DeleteFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == cloneURLEnv })
	}
	if cloneWritesLines(job) {
		t.Error("a Job whose clone was not given the display address writes no lines")
	}
}
