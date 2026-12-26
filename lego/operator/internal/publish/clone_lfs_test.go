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
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/execution/githubtest"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// clone_lfs_test.go is w41/m12's direct-publish half: a static site published
// straight from its repository gets its Git LFS files, its checkout says
// git's meters as a build's log does (w41/034), above a failure after it
// (w41/038), and a failed download names its cause in this operator's words,
// under git's own lines when the cause is the tenant's (w41/032).

const lfsToken = "ghs_w41m12siteToken"

var lfsAsset = []byte("hero image bytes\n")

// lfsSite runs the direct publish's real clone script against a fake
// github.com answering LFS downloads as lfs, for a site whose public/ holds
// hero.png in Git LFS, with the checkout's time limit at limit. token "" makes
// the repository public. It returns the staged tree, the termination message,
// the exit status and how long the clone ran.
func lfsSite(t *testing.T, repo, token string, lfs githubtest.LFS, limit time.Duration) (out, msg string, code int, took time.Duration) {
	t.Helper()
	s := githubtest.New(t, token, lfs)
	s.Repo(t, "octo/site", map[string]string{"public/index.html": "<h1>site</h1>\n"}, map[string][]byte{"public/hero.png": lfsAsset})
	o := testOptions()
	o.Image, o.Repo, o.Ref, o.PublishPath = "", repo, "main", "public"
	env := s.Env(t)
	if token != "" {
		o.CloneSecret = "site-clone"
		env = append(env, "GIT_AUTH_TOKEN="+token)
	}
	clone := cloneContainer(o)
	clone.Command[2] = strings.ReplaceAll(clone.Command[2], "bex_within "+execution.LimitSeconds(directGitLimit)+" ", "bex_within "+execution.LimitSeconds(limit)+" ")
	start := time.Now()
	out, msg, code = runCloneOf(t, t.TempDir(), clone, env...)
	return out, msg, code, time.Since(start)
}

// A private repository's LFS file is staged with its content, and so is a
// public one's written as a GitHub SSH URL. The checkout ran without the
// fetch's options before: no credential for the one, SSH for the other.
func TestDirectPublishStagesGitLFSFiles(t *testing.T) {
	for name, tc := range map[string]struct{ repo, token string }{
		"private":        {"https://github.com/octo/site", lfsToken},
		"public SSH URL": {"git@github.com:octo/site.git", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, msg, code, _ := lfsSite(t, tc.repo, tc.token, githubtest.Serve, directGitLimit)
			if code != 0 {
				t.Fatalf("clone exit %d: %q", code, msg)
			}
			if got, err := os.ReadFile(filepath.Join(out, "hero.png")); err != nil || !bytes.Equal(got, lfsAsset) {
				t.Fatalf("staged hero.png = %q (%v), want the LFS file's content", got, err)
			}
		})
	}
}

// w41/034: while a site's LFS files download, the direct publish's clone
// writes git's meters as its termination message once it has staged the
// site, as a build's log prints them (w41/025): `Updating files`, then
// `Filtering content`, each one line of git's updates that ends done, with no
// credential or signed link. Ensure reads them back as the checkout's output
// (checkoutSaid), which the deploy log writes between Render's clone lines.
// GIT_PROGRESS_DELAY=0 draws what a download of two seconds or more would; a
// checkout quicker than git's delay draws nothing, and the clone writes
// nothing.
func TestDirectPublishSaysGitsProgressWhileGitLFSFilesDownload(t *testing.T) {
	for _, tc := range []struct {
		name, delay string
		meters      bool
	}{{"drawn", "0", true}, {"under git's delay", "3600", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, o := threeFileSite(t, "", "public")
			root := t.TempDir()
			out, msg, code := runCloneOf(t, root, cloneContainer(o), append(s.Env(t), "GIT_AUTH_TOKEN="+lfsToken, "GIT_PROGRESS_DELAY="+tc.delay)...)
			if code != 0 {
				t.Fatalf("clone exit %d: %q", code, msg)
			}
			if got, err := os.ReadFile(filepath.Join(out, "c.bin")); err != nil || string(got) != "ccc\n" {
				t.Fatalf("staged c.bin = %q (%v), want the LFS file's content", got, err)
			}
			raw, _ := os.ReadFile(filepath.Join(root, "termination-log"))
			if !tc.meters {
				if len(raw) != 0 {
					t.Errorf("a checkout git drew no meter for wrote %q", raw)
				}
				return
			}
			assertThreeFileMeters(t, checkoutSaid(&corev1.ContainerStateTerminated{Message: string(raw)}))
		})
	}
}

// threeFileSite is a private repository on the fake github.com whose public/
// holds index.html and three files in Git LFS, and Options publishing it with
// rootDir and publishPath.
func threeFileSite(t *testing.T, rootDir, publishPath string) (*githubtest.Server, Options) {
	t.Helper()
	s := githubtest.New(t, lfsToken, githubtest.Serve)
	s.Repo(t, "octo/site", map[string]string{"public/index.html": "<h1>site</h1>\n"},
		map[string][]byte{"public/a.bin": []byte("a\n"), "public/b.bin": []byte("bb\n"), "public/c.bin": []byte("ccc\n")})
	o := testOptions()
	o.Image, o.Repo, o.Ref, o.RootDir, o.PublishPath, o.CloneSecret = "", "https://github.com/octo/site", "main", rootDir, publishPath, "site-clone"
	return s, o
}

// assertThreeFileMeters fails unless said, the checkout's output of a
// threeFileSite, is git's two meters, one line of updates each that ends
// done, the last counting all three files, with no credential or signed link.
func assertThreeFileMeters(t *testing.T, said string) {
	t.Helper()
	lines := strings.Split(said, "\n")
	if len(lines) != 2 {
		t.Fatalf("the checkout's output is %q; want git's two meters, one line each", said)
	}
	for i, title := range []string{"Updating files", "Filtering content"} {
		updates := strings.Split(lines[i], "\r")
		for _, update := range updates {
			if !strings.HasPrefix(update, title+": ") {
				t.Errorf("line %d holds %q, not one of %s's updates:\n%q", i, update, title, said)
			}
		}
		if len(updates) < 2 || !strings.HasSuffix(lines[i], ", done.") {
			t.Errorf("%s is %q; want its updates in one line that ends done", title, lines[i])
		}
	}
	if last := lines[1][strings.LastIndex(lines[1], "\r")+1:]; !strings.HasPrefix(last, "Filtering content: 100% (3/3), ") {
		t.Errorf("the meter's last update is %q, want all three files", last)
	}
	if strings.Contains(said, lfsToken) || strings.Contains(said, githubtest.SignedQuery) {
		t.Errorf("the checkout's output holds the clone's credential or a signed link:\n%s", said)
	}
}

// w41/038: a direct publish that fails after its checkout writes its failure,
// then checkedOutMark and git's meters from the checkout, as a build's log
// shows them above its failure. The failure reason reads as it did with no
// meters, and Ensure reads the meters as the checkout's output, which the
// deploy log writes between Render's clone lines.
func TestDirectPublishSaysGitsMetersAboveAFailureAfterItsCheckout(t *testing.T) {
	for _, tc := range []struct {
		name, rootDir, publishPath string
		failure                    string
	}{
		{"missing publish directory", "", "nope", "Publish directory nope does not exist!"},
		{"missing root directory", "gone", "public", renderlog.MissingRootDirectory("gone") + "\n" + renderlog.RootDirectoryCdFailure("gone")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, o := threeFileSite(t, tc.rootDir, tc.publishPath)
			_, msg, code := runCloneOf(t, t.TempDir(), cloneContainer(o), append(s.Env(t), "GIT_AUTH_TOKEN="+lfsToken, "GIT_PROGRESS_DELAY=0")...)
			failure, _, marked := strings.Cut(msg, checkedOutMark)
			if code != missingDirectoryExit || failure != tc.failure || !marked {
				t.Fatalf("clone exit %d, message %q; want exit %d with %q, then the checkout's mark", code, msg, missingDirectoryExit, tc.failure)
			}
			obs := failedPublishObservation(t, cloneStep, int32(code), msg)
			if !obs.UserError || obs.Message != appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, tc.failure) {
				t.Errorf("observation = %+v, want the publish step's failure in Render's lines alone", obs)
			}
			assertThreeFileMeters(t, obs.CheckoutOutput)
		})
	}
}

// A long download's meters pass what the clone writes, since git draws an
// update each second and each percent: the clone writes their end, and
// checkoutSaid starts it at a whole update, so the last meter keeps its
// title and its done. A failure after the checkout keeps its whole sentence
// within the same bound, and its meters lose what does not fit after it
// (w41/038). A git that prints 400 updates of each before its real checkout
// stands in for one.
func TestDirectPublishKeepsTheEndOfALongMeter(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	meter := func(title, rate string) string {
		var b strings.Builder
		for i := 1; i < 400; i++ {
			fmt.Fprintf(&b, "%s: %3d%% (%d/400)%s\r", title, i/4, i, rate)
		}
		fmt.Fprintf(&b, "%s: 100%% (400/400)%s, done.\n", title, rate)
		return b.String()
	}
	bin := t.TempDir()
	meters := filepath.Join(bin, "meters")
	if err := os.WriteFile(meters, []byte(meter("Updating files", "")+meter("Filtering content", ", 1.50 MiB | 750.00 KiB/s")), 0o644); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nfor arg; do\n  [ \"$arg\" != checkout ] || cat '" + meters + "' >&2\ndone\nexec '" + gitPath + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	s := githubtest.New(t, "", githubtest.Serve)
	s.Repo(t, "octo/site", map[string]string{"public/index.html": "<h1>site</h1>\n"}, nil)
	whole := regexp.MustCompile(`^Filtering content: +[0-9]+% \([0-9]+/400\), 1\.50 MiB \| 750\.00 KiB/s(, done\.)?$`)
	for _, tc := range []struct {
		publishPath, failure string
		code                 int
	}{{"public", "", 0}, {"nope", "Publish directory nope does not exist!", missingDirectoryExit}} {
		o := testOptions()
		o.Image, o.Repo, o.Ref, o.PublishPath = "", "https://github.com/octo/site", "main", tc.publishPath
		root := t.TempDir()
		_, msg, code := runCloneOf(t, root, cloneContainer(o), append(s.Env(t), "GIT_PROGRESS_DELAY=3600",
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))...)
		if code != tc.code {
			t.Fatalf("%s: clone exit %d (%q), want %d", tc.publishPath, code, msg, tc.code)
		}
		raw, _ := os.ReadFile(filepath.Join(root, "termination-log"))
		if len(raw) != checkoutOutputBytes {
			t.Fatalf("%s: the clone wrote %d bytes; want %d, the end of git's output filling what its failure leaves", tc.publishPath, len(raw), checkoutOutputBytes)
		}
		if failure, _, _ := strings.Cut(string(raw), checkedOutMark); tc.failure != "" && failure != tc.failure {
			t.Fatalf("%s: the message opens %q; want the whole failure %q", tc.publishPath, failure, tc.failure)
		}
		said := checkoutSaid(&corev1.ContainerStateTerminated{ExitCode: int32(code), Message: string(raw)})
		if strings.Contains(said, "\n") || !strings.HasSuffix(said, "Filtering content: 100% (400/400), 1.50 MiB | 750.00 KiB/s, done.") {
			t.Fatalf("%s: the checkout's output is %q; want the end of the Filtering content meter alone", tc.publishPath, said)
		}
		for update := range strings.SplitSeq(said, "\r") {
			if !whole.MatchString(update) {
				t.Fatalf("%s: the checkout's output holds %q, not a whole update:\n%q", tc.publishPath, update, said)
			}
		}
	}
}

// Each failed LFS download names its cause in this operator's words. What a
// retry cannot change is the tenant's source (userSourceExit, which the pod
// failure policy fails at once), and the message says git's own lines above
// the sentence, as a build's log shows them (w41/032): this step's stderr
// reaches no log, so the deploy log writes them from the failure reason. A
// network fault or the time limit is the platform's, which the Job's second
// attempt retries, and says the sentence alone. No message holds a carriage
// return or a blank line of git's, the signed link the download was given or
// the clone's credential.
func TestDirectPublishNamesTheCauseOfAFailedGitLFSDownload(t *testing.T) {
	const head = "could not download the repository's Git LFS files: "
	for _, tc := range []struct {
		name string
		lfs  githubtest.LFS
		code int
		said string
		git  []string // git's own lines above the sentence, in order
	}{
		{"over the quota", githubtest.OverQuota, userSourceExit, head + "GitHub says the repository is over its Git LFS data quota",
			[]string{"Error downloading object: public/hero.png (", "This repository is over its data quota", "fatal: public/hero.png: smudge filter lfs failed"}},
		{"missing object", githubtest.Missing, userSourceExit, head + `a file this commit stores in Git LFS does not exist on GitHub: "public/hero.png"`,
			[]string{"Error downloading object: public/hero.png (", "Object does not exist on the server", "fatal: public/hero.png: smudge filter lfs failed"}},
		{"refused credential", githubtest.Refused, userSourceExit, head + "GitHub refused access to them — check that bex still has access to the repository",
			[]string{"Error downloading object: public/hero.png (", "Git credentials for https://github.com/octo/site not found", "fatal: public/hero.png: smudge filter lfs failed"}},
		{"network fault", githubtest.Unreachable, 128, head + "the connection to GitHub failed", nil},
		{"stalled download", githubtest.Stalled, 124, head + "the download did not finish within " + strconv.Itoa(int(directGitLimit/time.Minute)) + " minutes", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			limit := directGitLimit
			if tc.lfs == githubtest.Stalled {
				limit = 3 * time.Second
			}
			_, msg, code, took := lfsSite(t, "https://github.com/octo/site", lfsToken, tc.lfs, limit)
			// git-lfs's own stall timeout is 30 s.
			if code != tc.code || tc.lfs == githubtest.Stalled && took > limit+20*time.Second {
				t.Errorf("exit %d after %s, message %q; want %d", code, took, msg, tc.code)
			}
			git, ok := strings.CutSuffix(msg, tc.said)
			if !ok || tc.git == nil && git != "" {
				t.Fatalf("message %q; want it to end with %q, alone for a platform fault", msg, tc.said)
			}
			rest := git
			for _, line := range tc.git {
				i := strings.Index(rest, line)
				if i < 0 {
					t.Fatalf("message %q lost git's %q above the sentence, or has it out of order", msg, line)
				}
				rest = rest[i+len(line):]
			}
			for _, kept := range []string{"\r", "\n\n", lfsToken, githubtest.SignedQuery, "X-Amz"} {
				if strings.Contains(msg, kept) {
					t.Errorf("message holds %q:\n%s", kept, msg)
				}
			}
		})
	}
}

// A failure of the tenant's own source fails the direct publish's Job at
// once, as a hand-over does, and is never read as one: from its pod, or with
// the pod swept, from the exit code Kubernetes names in the Job's condition.
func TestDirectPublishRunsATenantSourceFailureOnce(t *testing.T) {
	ctx := context.Background()
	o := testOptions()
	o.Image, o.Repo = "", "https://github.com/bex-co/site"
	rules := PublishJob(o).Spec.PodFailurePolicy.Rules
	if !slices.ContainsFunc(rules, func(r batchv1.PodFailurePolicyRule) bool {
		return r.Action == batchv1.PodFailurePolicyActionFailJob && *r.OnExitCodes.ContainerName == cloneStep &&
			r.OnExitCodes.Operator == batchv1.PodFailurePolicyOnExitCodesOpIn && slices.Contains(r.OnExitCodes.Values, userSourceExit) &&
			slices.IsSorted(r.OnExitCodes.Values) // the API server refuses them unordered
	}) {
		t.Fatalf("pod failure policy %+v retries a failure of the tenant's source", rules)
	}
	const said = "could not download the repository's Git LFS files: GitHub says the repository is over its Git LFS data quota"
	for _, tc := range []struct {
		name, revision, condition string
		pod                       bool
		want                      Phase
	}{
		{"pod", "rev-5", "", true, PhaseFailed},
		{"swept, source", "rev-6", "Container clone for pod bex-system/x failed with exit code 66 matching FailJob rule at index 0", false, PhaseFailed},
		{"swept, hand-over", "rev-7", "Container clone for pod bex-system/x failed with exit code 67 matching FailJob rule at index 0", false, PhaseHandedOver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := o
			o.Revision = tc.revision
			cl := fake.NewClientBuilder().Build()
			o.Client = cl
			if _, err := Ensure(ctx, o); err != nil {
				t.Fatalf("Ensure: %v", err)
			}
			job := &batchv1.Job{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
				t.Fatalf("get dispatched Job: %v", err)
			}
			if tc.pod {
				addJobPod(t, cl, job, "failed", "node-1", &corev1.ContainerStatus{
					Name: cloneStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: userSourceExit, Message: said}},
				})
			}
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy, Message: tc.condition}}
			if err := cl.Status().Update(ctx, job); err != nil {
				t.Fatalf("fail Job: %v", err)
			}
			obs, err := Ensure(ctx, o)
			if err != nil || obs.Phase != tc.want {
				t.Fatalf("Ensure = %+v, %v; want %s", obs, err, tc.want)
			}
			if tc.pod && (!obs.UserError || obs.Message != said) {
				t.Errorf("Ensure = %+v; want the clone's own words as the tenant's source", obs)
			}
		})
	}
}
