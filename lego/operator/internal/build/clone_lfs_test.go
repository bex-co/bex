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
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/execution/githubtest"
	"github.com/bex-co/bex/lego/types/renderlog"
)

// clone_lfs_test.go is w41/m12. A repository's Git LFS files reach its build
// as Render's clone downloads them: with the clone's credential, over HTTPS,
// within a time limit, and a failed download names its cause. Each test
// clones from a fake github.com (githubtest) under the host's sh and git-lfs.

const lfsToken = "ghs_w41m12lfsToken"

// lfsModel is the LFS file every fixture holds at model.bin.
var lfsModel = []byte("weights the build reads\n")

// lfsFixture is a fake github.com answering LFS downloads as lfs, serving
// octo/app with a README, a Dockerfile and model.bin in Git LFS; token ""
// makes it public.
func lfsFixture(t *testing.T, token string, lfs githubtest.LFS) *githubtest.Server {
	t.Helper()
	s := githubtest.New(t, token, lfs)
	s.Repo(t, "octo/app", map[string]string{"README": "app\n", "Dockerfile": "FROM scratch\n"}, map[string][]byte{"model.bin": lfsModel})
	return s
}

// lfsClone runs the clone step's real script for o against s, with the
// checkout's time limit at limit and extra (NAME=value) over its environment,
// and returns its output, its exit status, the termination message it wrote
// and how long it ran.
func lfsClone(t *testing.T, s *githubtest.Server, o Options, dest string, limit time.Duration, extra ...string) (out string, code int, message string, took time.Duration) {
	t.Helper()
	term := filepath.Join(t.TempDir(), "termination-log")
	env := s.Env(t)
	if o.CloneSecret != "" {
		env = append(env, "GIT_AUTH_TOKEN="+lfsToken)
	}
	rewrite := strings.NewReplacer("/dev/termination-log", term,
		"bex_within "+execution.LimitSeconds(cloneGitLimit)+" ", "bex_within "+execution.LimitSeconds(limit)+" ")
	start := time.Now()
	out, code = runCloneRewritten(t, o, dest, rewrite, append(env, extra...)...)
	written, _ := os.ReadFile(term)
	return out, code, strings.TrimSpace(string(written)), time.Since(start)
}

// A private repository's LFS files reach the checkout with their content, for
// a native build (whose .git the build keeps, w41/m11) and a Dockerfile one,
// and so do a public repository's written as a GitHub SSH URL, whose LFS
// download would otherwise go to SSH. The checkout used to run without the
// fetch's options: git-lfs found no credential for the private one and tried
// SSH for the other, and both exited 128.
func TestCloneDownloadsGitLFSFiles(t *testing.T) {
	for _, tc := range []struct {
		name, repo, token string
		builder           string
	}{
		{"private, native", "https://github.com/octo/app", lfsToken, BuilderNative},
		{"private, Dockerfile", "https://github.com/octo/app.git", lfsToken, BuilderDockerfile},
		{"public SSH URL, native", "git@github.com:octo/app.git", "", BuilderNative},
		{"public SSH URL, Dockerfile", "git@github.com:octo/app.git", "", BuilderDockerfile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := lfsFixture(t, tc.token, githubtest.Serve)
			o := Options{Builder: tc.builder, Repo: tc.repo, Ref: "main"}
			if tc.token != "" {
				o.CloneSecret = "app-clone"
			}
			dest := t.TempDir()
			out, code, message, _ := lfsClone(t, s, o, dest, cloneGitLimit)
			if code != 0 {
				t.Fatalf("clone exit %d (%q):\n%s", code, message, out)
			}
			if got, err := os.ReadFile(filepath.Join(dest, "model.bin")); err != nil || !bytes.Equal(got, lfsModel) {
				t.Fatalf("model.bin = %q (%v), want the LFS file's content", got, err)
			}
			if tc.builder != BuilderNative {
				return
			}
			if _, err := os.Stat(filepath.Join(dest, ".git", "lfs")); !os.IsNotExist(err) {
				t.Errorf("the checkout's .git keeps the LFS cache (%v)", err)
			}
			for name, b := range gitFiles(t, dest) {
				if bytes.Contains(b, []byte(lfsToken)) || bytes.Contains(b, []byte(githubtest.SignedQuery)) {
					t.Errorf(".git/%s holds the clone's credential or a signed link", name)
				}
			}
			if status := git(t, dest, "-c", "filter.lfs.process=git-lfs filter-process", "-c", "filter.lfs.required=true", "status", "--porcelain"); status != "" {
				t.Errorf("git status in the checkout with git-lfs = %q, want it clean", status)
			}
		})
	}
}

// A submodule's LFS files come in with the parent's credential: git
// submodule update passes the clone's options down (they worked before
// w41/m12; this pins it). A submodule's stalled download ends within the
// clone's time limit too, and is retried.
func TestCloneDownloadsAPrivateSubmodulesGitLFSFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		lfs  githubtest.LFS
	}{{"served", githubtest.Serve}, {"stalled", githubtest.Stalled}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := githubtest.New(t, lfsToken, tc.lfs)
			lib := s.Repo(t, "octo/lib", map[string]string{"LICENSE": "lib\n"}, map[string][]byte{"data/table.bin": lfsModel})
			s.Repo(t, "octo/app", map[string]string{"README": "app\n"}, nil, githubtest.Submodule{Path: "lib", URL: "https://github.com/octo/lib", Commit: lib})
			dest := t.TempDir()
			o := Options{Builder: BuilderNative, Repo: "https://github.com/octo/app", Ref: "main", CloneSecret: "app-clone"}
			limit := cloneGitLimit
			if tc.lfs == githubtest.Stalled {
				limit = 3 * time.Second
			}
			out, code, message, took := lfsClone(t, s, o, dest, limit)
			if tc.lfs == githubtest.Stalled {
				if code != ExitTransient || !strings.Contains(message, "operation timed out") || took > limit+20*time.Second {
					t.Errorf("exit %d after %s, message %q; want ExitTransient at the limit\n%s", code, took, message, out)
				}
				return
			}
			if code != 0 {
				t.Fatalf("clone exit %d (%q):\n%s", code, message, out)
			}
			if got, err := os.ReadFile(filepath.Join(dest, "lib", "data", "table.bin")); err != nil || !bytes.Equal(got, lfsModel) {
				t.Fatalf("lib/data/table.bin = %q (%v), want the submodule's LFS file", got, err)
			}
		})
	}
}

// w41/025: while a repository's LFS files download, the build log shows git's
// own meter for them between Render's clone lines, as Render's log does
// (community.render.com thread 794, 2021-02: `Filtering content:  66% (2/3)`,
// `Filtering content: 100% (3/3)` and `Filtering content: 100% (3/3), 75.05
// MiB | 50.26 MiB/s, done.` under one timestamp). It is one line, each update
// git drew ending in a carriage return, after git's `Updating files` meter,
// which git draws under the same switch. GIT_PROGRESS_DELAY=0 draws what a
// download of two seconds or more would. A buildpack build's source Job runs
// the same clone (w41/m14).
func TestCloneLogsGitsProgressWhileGitLFSFilesDownload(t *testing.T) {
	for _, builder := range []string{BuilderNative, BuilderDockerfile, BuilderBuildpack} {
		t.Run(builder, func(t *testing.T) {
			t.Parallel()
			s := githubtest.New(t, lfsToken, githubtest.Serve)
			head := s.Repo(t, "octo/app", map[string]string{"README": "app\n", "Dockerfile": "FROM scratch\n"},
				map[string][]byte{"a.bin": []byte("a\n"), "b.bin": []byte("bb\n"), "c.bin": []byte("ccc\n")})
			o := Options{Builder: builder, Repo: "https://github.com/octo/app", Ref: "main", CloneSecret: "app-clone"}
			out, code, message, _ := lfsClone(t, s, o, t.TempDir(), cloneGitLimit, "GIT_PROGRESS_DELAY=0")
			if code != 0 {
				t.Fatalf("clone exit %d (%q):\n%s", code, message, out)
			}
			lines := strings.Split(out, "\n")
			meter := func(title string) int {
				at := -1
				for i, line := range lines {
					if !strings.HasPrefix(line, title+": ") {
						continue
					}
					updates := strings.Split(line, "\r")
					for _, update := range updates {
						if !strings.HasPrefix(update, title+": ") {
							t.Errorf("%s line holds %q, not one of its updates:\n%q", title, update, line)
						}
					}
					if at >= 0 || len(updates) < 2 || !strings.HasSuffix(line, ", done.") {
						t.Errorf("%s at lines %d and %d, %d updates; want one line of updates that ends done:\n%q", title, at, i, len(updates), out)
					}
					at = i
				}
				return at
			}
			cloning := lineAt(out, renderlog.BuildShell.Line(renderlog.CloningFrom(renderlog.CloneURL(o.Repo))))
			updating, filtering := meter("Updating files"), meter("Filtering content")
			checkout := lineAt(out, renderlog.BuildShell.Line(renderlog.CheckingOutCommit(head, "main")))
			if cloning < 0 || updating <= cloning || filtering <= updating || checkout <= filtering {
				t.Fatalf("Cloning from at line %d, Updating files %d, Filtering content %d, Checking out %d; want them in that order:\n%q",
					cloning, updating, filtering, checkout, out)
			}
			if last := lines[filtering][strings.LastIndex(lines[filtering], "\r")+1:]; !strings.HasPrefix(last, "Filtering content: 100% (3/3), ") {
				t.Errorf("the meter's last update is %q, want all three files", last)
			}
			if strings.Contains(out, lfsToken) || strings.Contains(out, githubtest.SignedQuery) {
				t.Errorf("the log holds the clone's credential or a signed link:\n%s", out)
			}
		})
	}
}

// A checkout that fails without an LFS download failing keeps git's own words
// as the failure reason, less git's progress meters, which would otherwise
// open it: git draws them before a late failure, such as an index it cannot
// write on a full disk. A git that fails each checkout so stands in for one.
func TestCloneFailsACheckoutInGitsWordsWithoutItsProgress(t *testing.T) {
	repo, _ := cloneFixture(t)
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stub := "#!/bin/sh\nfor arg; do\n  [ \"$arg\" != checkout ] || {\n" +
		"    printf 'Updating files:  50%% (1/2)\\rUpdating files: 100%% (2/2)\\rUpdating files: 100%% (2/2), done.\\n' >&2\n" +
		"    echo 'fatal: unable to write new index file' >&2\n    exit 128\n  }\ndone\nexec '" + gitPath + "' \"$@\"\n"
	must(t, os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755))
	term := filepath.Join(t.TempDir(), "termination-log")
	o := Options{Builder: BuilderNative, Repo: "file://" + repo, Ref: "main"}
	out, code := runCloneRewritten(t, o, t.TempDir(), strings.NewReplacer("/dev/termination-log", term),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	written, _ := os.ReadFile(term)
	if message := strings.TrimSpace(string(written)); code != 128 || message != "fatal: unable to write new index file" {
		t.Errorf("exit %d, message %q; want 128 and git's error alone\n%s", code, message, out)
	}
	if !strings.Contains(out, "fatal: unable to write new index file") || strings.Contains(out, "Updating files") {
		t.Errorf("the log lost git's error or kept its meter:\n%q", out)
	}
}

// Each failed LFS download names its cause as the clone step's termination
// message, the deploy's failure reason. What a retry cannot change is the
// tenant's (ExitTenantError, which fails the Job at once); a network fault is
// retried (ExitTransient). The log keeps git's own smudge error, as Render's
// does, and neither holds the signed link the download was given nor the
// clone's credential.
func TestCloneNamesTheCauseOfAFailedGitLFSDownload(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lfs      githubtest.LFS
		code     int
		said, in string
	}{
		{"over the quota", githubtest.OverQuota, ExitTenantError,
			"could not download the repository's Git LFS files: GitHub says the repository is over its Git LFS data quota", "over its data quota"},
		{"missing object", githubtest.Missing, ExitTenantError,
			`could not download the repository's Git LFS files: a file this commit stores in Git LFS does not exist on GitHub: "model.bin"`, "Object does not exist on the server"},
		{"network fault", githubtest.Unreachable, ExitTransient,
			"could not download the repository's Git LFS files: the connection to GitHub failed", "smudge filter lfs failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := lfsFixture(t, lfsToken, tc.lfs)
			o := Options{Builder: BuilderNative, Repo: "https://github.com/octo/app", Ref: "main", CloneSecret: "app-clone"}
			out, code, message, _ := lfsClone(t, s, o, t.TempDir(), cloneGitLimit)
			if code != tc.code || message != tc.said {
				t.Errorf("exit %d, message %q; want %d, %q\n%s", code, message, tc.code, tc.said, out)
			}
			if !strings.Contains(out, tc.in) || !strings.HasSuffix(strings.TrimSpace(out), tc.said) {
				t.Errorf("the log lost git's own error %q or the cause last:\n%s", tc.in, out)
			}
			for _, private := range []string{lfsToken, githubtest.SignedQuery, "X-Amz"} {
				if strings.Contains(out+message, private) {
					t.Errorf("the log or the message holds %q:\n%s\n%s", private, out, message)
				}
			}
		})
	}
}

// A credential LFS always refuses and a download that stalls end within the
// checkout's time limit, not at the Job's deadline. git-lfs 3.7.0, the clone
// image's, asked for the credential again after each 401, 1,090 times in 8
// seconds, until the limit stopped it; the helper now answers nothing once
// the credential is refused, so that fails at once as refused access, the
// tenant's. A stalled download was still retrying after 75 seconds; the
// limit stops it, and a stall, the network's, is retried.
func TestCloneEndsAGitLFSDownloadWithinItsTimeLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lfs   githubtest.LFS
		limit time.Duration
		code  int
		said  string
	}{
		{"stalled download", githubtest.Stalled, 3 * time.Second, ExitTransient, "could not download the repository's Git LFS files: the download did not finish within " +
			strconv.Itoa(int(cloneGitLimit/time.Minute)) + " minutes"},
		// Well before a limit a loaded machine cannot reach by accident.
		{"refused credential", githubtest.Refused, time.Minute, ExitTenantError,
			"could not download the repository's Git LFS files: GitHub refused access to them — check that bex still has access to the repository"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := lfsFixture(t, lfsToken, tc.lfs)
			o := Options{Builder: BuilderDockerfile, Repo: "https://github.com/octo/app", Ref: "main", CloneSecret: "app-clone"}
			out, code, message, took := lfsClone(t, s, o, t.TempDir(), tc.limit)
			// git-lfs's own stall timeout is 30 s; a refused credential ends
			// long before its limit, asking at most three times.
			if code != tc.code || message != tc.said || tc.lfs == githubtest.Stalled && took > tc.limit+20*time.Second {
				t.Errorf("exit %d after %s, message %q; want %d, %q within the limit\n%s", code, took, message, tc.code, tc.said, out)
			}
			if n := s.BatchRequests.Load(); tc.lfs == githubtest.Refused && n > 3 {
				t.Errorf("git-lfs asked %d times with a refused credential", n)
			}
			if strings.Contains(out+message, githubtest.SignedQuery) {
				t.Errorf("the log or the message holds the signed link:\n%s\n%s", out, message)
			}
		})
	}
}
