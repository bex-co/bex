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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m1205: a checksPass commit whose checks pass after the branch moved on
// to a push the service ignored still deploys, and never over a newer commit.

var (
	shaBase = strings.Repeat("0", 39) + "1"
	shaC    = strings.Repeat("c", 40)
	shaD    = strings.Repeat("d", 40)
	shaE    = strings.Repeat("e", 40)
)

// gitHistory is one repository's commit graph: parents names each commit's
// parents and head is the tracked branch's tip. It resolves every ref to the
// tip (a CommitResolver) and relates two commits by walking parents, as
// GitHub's compare does (a CommitAncestry), failing as GitHub's 404 does for
// a commit the repository does not have. compareErr makes every relation
// unanswerable.
type gitHistory struct {
	mu         sync.Mutex
	head       string
	known      map[string]bool
	parents    map[string][]string
	compareErr error
	compares   int
}

// newHistory is a branch whose commits are chain, oldest first.
func newHistory(chain ...string) *gitHistory {
	g := &gitHistory{known: map[string]bool{}, parents: map[string][]string{}}
	for _, sha := range chain {
		g.push(sha)
	}
	return g
}

// commit adds sha, a commit with the given parents, without moving the tip.
func (g *gitHistory) commit(sha string, parents ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.known[sha] = true
	for _, p := range parents {
		if p != "" {
			g.parents[sha] = append(g.parents[sha], p)
		}
	}
}

// push adds sha on top of the tip and moves the tip to it.
func (g *gitHistory) push(sha string) {
	g.forcePush(sha, g.head)
}

// forcePush moves the tip to sha, a commit with the given parents.
func (g *gitHistory) forcePush(sha string, parents ...string) {
	g.commit(sha, parents...)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.head = sha
}

func (g *gitHistory) ResolveCommit(context.Context, string, string, string) (store.CommitInfo, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return store.CommitInfo{Hash: g.head}, g.head != "", nil
}

func (g *gitHistory) CommitContains(_ context.Context, _, _, commit, ancestor string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.compares++
	if g.compareErr != nil {
		return false, g.compareErr
	}
	if !g.known[commit] || !g.known[ancestor] {
		return false, fmt.Errorf("compare %s...%s: 404 Not Found", ancestor, commit)
	}
	seen := map[string]bool{}
	for walk := []string{commit}; len(walk) > 0; {
		sha := walk[0]
		walk = walk[1:]
		if sha == ancestor {
			return true, nil
		}
		if !seen[sha] {
			seen[sha] = true
			walk = append(walk, g.parents[sha]...)
		}
	}
	return false, nil
}

// withHistory gives svc the repository's branch tip and commit graph.
func withHistory(svc *Service, g *gitHistory) {
	svc.Commits, svc.Ancestry = g, g
}

func checkedPushBody(t *testing.T, sha, message string, paths ...string) []byte {
	t.Helper()
	ev := newPush(checksRepo, paths)
	ev.After, ev.HeadCommit.ID, ev.HeadCommit.Message = sha, sha, message
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func passing() []github.CheckRun { return []github.CheckRun{run("completed", "success")} }

// TestCheckedCommitBehindAnIgnoredPushDeploys (DoD 1): push A passes the
// filters and waits, push B is ignored and becomes the tip, and A's passing
// checks deploy A's own commit, through the suite webhook and through the
// recovery worker alike.
func TestCheckedCommitBehindAnIgnoredPushDeploys(t *testing.T) {
	const code, docs = "services/api/main.go", "docs/README.md"
	for _, ignored := range []struct {
		name    string
		spec    func(*appv1alpha1.AppSpec)
		message string
		paths   []string
	}{
		{"build filters", func(s *appv1alpha1.AppSpec) {
			s.BuildFilter = &appv1alpha1.BuildFilterSpec{Paths: []string{"services/api/**"}}
		}, "docs: typo", []string{docs}},
		{"root directory", func(s *appv1alpha1.AppSpec) { s.RootDir = "services/api" }, "docs: typo", []string{docs}},
		{"skip phrase", func(*appv1alpha1.AppSpec) {}, "fix: later [skip render]", []string{code}},
	} {
		for _, path := range []string{"webhook", "worker"} {
			t.Run(ignored.name+"/"+path, func(t *testing.T) {
				a := checksApp("api", checksRepo, "")
				ignored.spec(&a.Spec)
				svc, cl := newService(nil, a)
				history := newHistory(shaBase)
				withHistory(svc, history)
				checks := &fakeChecks{permitted: true, runs: []github.CheckRun{run("in_progress", "")}}
				svc.Checks = checks
				h := &GitWebhook{Svc: svc, GitHubSecret: "gh-key"}

				history.push(shaA)
				postPush(t, h, "gh-key", "push", checkedPushBody(t, shaA, "feat: ship", code))
				history.push(shaB)
				postPush(t, h, "gh-key", "push", checkedPushBody(t, shaB, ignored.message, ignored.paths...))
				if got := getApp(t, cl, "api"); got.Annotations[annotChecksPendingCommit] != shaA || got.Spec.RestartedAt != "" {
					t.Fatalf("before A's checks pass: awaited %q, restartedAt %q; want A waiting", got.Annotations[annotChecksPendingCommit], got.Spec.RestartedAt)
				}

				checks.runs = passing()
				if path == "webhook" {
					postPush(t, h, "gh-key", "check_suite", checkSuiteBody(t, checksRepo, "main", shaA, "completed"))
				} else if err := (&CheckedDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
					t.Fatal(err)
				}
				got := getApp(t, cl, "api")
				if got.Spec.BuildCommit != shaA || got.Spec.RestartedAt == "" || got.Annotations[annotChecksPendingCommit] != "" {
					t.Fatalf("after A's checks pass: buildCommit %q, restartedAt %q, awaited %q; want A itself deployed, not the ignored tip",
						got.Spec.BuildCommit, got.Spec.RestartedAt, got.Annotations[annotChecksPendingCommit])
				}
			})
		}
	}
}

// TestCheckedCommitRerunToSuccessDeploysBehindAnIgnoredPush (DoD 1): A's
// check fails, B is ignored, A's check is re-run and passes: A deploys.
func TestCheckedCommitRerunToSuccessDeploysBehindAnIgnoredPush(t *testing.T) {
	svc, cl := newService(nil, checksApp("api", checksRepo, ""))
	history := newHistory(shaBase)
	withHistory(svc, history)
	checks := &fakeChecks{permitted: true, runs: []github.CheckRun{run("in_progress", "")}}
	svc.Checks = checks
	h := &GitWebhook{Svc: svc, GitHubSecret: "gh-key"}

	history.push(shaA)
	postPush(t, h, "gh-key", "push", checkedPushBody(t, shaA, "feat: ship", "main.go"))
	checks.runs = []github.CheckRun{run("completed", "failure")}
	postPush(t, h, "gh-key", "check_suite", checkSuiteBody(t, checksRepo, "main", shaA, "completed"))
	history.push(shaB)
	postPush(t, h, "gh-key", "push", checkedPushBody(t, shaB, "chore: notes [skip render]", "main.go"))
	if got := getApp(t, cl, "api"); got.Spec.RestartedAt != "" || got.Annotations[annotChecksPendingCommit] != shaA {
		t.Fatalf("after A failed and B was ignored: restartedAt %q, awaited %q; want A still waiting", got.Spec.RestartedAt, got.Annotations[annotChecksPendingCommit])
	}

	checks.runs = passing()
	postPush(t, h, "gh-key", "check_suite", checkSuiteBody(t, checksRepo, "main", shaA, "completed"))
	if got := getApp(t, cl, "api"); got.Spec.BuildCommit != shaA || got.Spec.RestartedAt == "" {
		t.Fatalf("after A's re-run passed: buildCommit %q, restartedAt %q; want A deployed", got.Spec.BuildCommit, got.Spec.RestartedAt)
	}
}

// TestCheckedCommitBehindTheTipNeverRollsBackPastIt (DoD 2): with the branch
// at B, which holds A, A's passing checks settle A without a deploy when the
// service already requests or has queued A or a commit holding A.
func TestCheckedCommitBehindTheTipNeverRollsBackPastIt(t *testing.T) {
	for _, c := range []struct {
		name     string
		running  string
		deploys  []store.Deploy
		deployed bool
	}{
		{name: "B deployed by hand", running: shaB},
		{name: "A deployed by hand", running: shaA},
		{name: "B's deploy still waiting", running: shaBase, deploys: []store.Deploy{{ID: "dep-b", Commit: shaB, Status: store.DeployQueued, Deferred: true}}},
		{name: "B's deploy building", running: shaBase, deploys: []store.Deploy{{ID: "dep-b", Commit: shaB, Status: store.DeployBuildInProgress, Generation: 3}}},
		{name: "an open deploy of another repository is not a rival", running: shaBase, deploys: []store.Deploy{{ID: "dep-x", Commit: shaE, Repo: "https://github.com/x/other", Status: store.DeployBuildInProgress}}, deployed: true},
		{name: "an older commit running", running: shaBase, deployed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := checksApp("api", checksRepo, shaA)
			a.Spec.BuildCommit = c.running
			a.Labels = map[string]string{core.LabelAppID: "srv-check"}
			svc, cl := newService(&recordingStore{liveDeploys: c.deploys}, a)
			history := newHistory(shaBase, shaA, shaB)
			withHistory(svc, history)
			svc.Checks = &fakeChecks{permitted: true, runs: passing()}
			if err := (&CheckedDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			got := getApp(t, cl, "api")
			if got.Annotations[annotChecksPendingCommit] != "" {
				t.Fatalf("A is still awaited; want it settled")
			}
			if c.deployed {
				if got.Spec.BuildCommit != shaA || got.Spec.RestartedAt == "" {
					t.Fatalf("buildCommit %q, restartedAt %q; want A deployed", got.Spec.BuildCommit, got.Spec.RestartedAt)
				}
				return
			}
			if got.Spec.BuildCommit != c.running || got.Spec.RestartedAt != "" {
				t.Fatalf("buildCommit %q, restartedAt %q; want the service left on %s", got.Spec.BuildCommit, got.Spec.RestartedAt, c.running)
			}
		})
	}
}

// TestCheckedLateDeliveryNeverReplacesTheDeployedTip (DoD 2, 3): B was
// accepted and deployed, then GitHub delivers the older push A late, already
// checked: A is accepted into the empty slot but never deploys over B.
func TestCheckedLateDeliveryNeverReplacesTheDeployedTip(t *testing.T) {
	a := checksApp("api", checksRepo, "")
	a.Spec.BuildCommit = shaB
	svc, cl := newService(nil, a)
	withHistory(svc, newHistory(shaBase, shaA, shaB))
	svc.Checks = &fakeChecks{permitted: true, runs: passing()}
	h := &GitWebhook{Svc: svc, GitHubSecret: "gh-key"}
	postPush(t, h, "gh-key", "push", checkedPushBody(t, shaA, "feat: ship", "main.go"))
	got := getApp(t, cl, "api")
	if got.Spec.BuildCommit != shaB || got.Spec.RestartedAt != "" || got.Annotations[annotChecksPendingCommit] != "" {
		t.Fatalf("buildCommit %q, restartedAt %q, awaited %q; want B left running and A settled", got.Spec.BuildCommit, got.Spec.RestartedAt, got.Annotations[annotChecksPendingCommit])
	}
}

// TestCheckedCommitForcePushedAwayIsDiscarded (DoD 2): a force push that
// removed A from the branch settles A without a deploy.
func TestCheckedCommitForcePushedAwayIsDiscarded(t *testing.T) {
	svc, cl := newService(nil, checksApp("api", checksRepo, shaA))
	history := newHistory(shaBase, shaA)
	history.forcePush(shaC, shaBase)
	history.push(shaD)
	withHistory(svc, history)
	svc.Checks = &fakeChecks{permitted: true, runs: passing()}
	if err := (&CheckedDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := getApp(t, cl, "api")
	if got.Spec.RestartedAt != "" || got.Annotations[annotChecksPendingCommit] != "" {
		t.Fatalf("restartedAt %q, awaited %q; want A discarded without a deploy", got.Spec.RestartedAt, got.Annotations[annotChecksPendingCommit])
	}
}

// TestCheckedCommitWaitsWhileGitHubCannotSay (DoD 4): when GitHub cannot say
// how the tip and A relate, A keeps waiting, and the next recovery pass
// deploys it.
func TestCheckedCommitWaitsWhileGitHubCannotSay(t *testing.T) {
	for _, failing := range []string{"the tip and A", "the running commit and A"} {
		t.Run(failing, func(t *testing.T) {
			a := checksApp("api", checksRepo, shaA)
			a.Spec.BuildCommit = shaBase
			svc, cl := newService(nil, a)
			history := newHistory(shaBase, shaA, shaB)
			withHistory(svc, history)
			svc.Checks = &fakeChecks{permitted: true, runs: passing()}
			outage := errors.New("GitHub compare timed out")
			if failing == "the tip and A" {
				history.compareErr = outage
			} else {
				svc.Ancestry = failingAfter{history, 1, outage}
			}
			if _, err := svc.dispatchCheckedCommit(context.Background(), getApp(t, cl, "api"), store.CommitInfo{Hash: shaA}); !errors.Is(err, outage) {
				t.Fatalf("dispatch => %v, want GitHub's failure returned", err)
			}
			if got := getApp(t, cl, "api"); got.Annotations[annotChecksPendingCommit] != shaA || got.Spec.RestartedAt != "" {
				t.Fatalf("awaited %q, restartedAt %q; want A still waiting", got.Annotations[annotChecksPendingCommit], got.Spec.RestartedAt)
			}
			history.compareErr = nil
			svc.Ancestry = history
			if err := (&CheckedDeployWorker{Svc: svc}).tick(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "api"); got.Spec.BuildCommit != shaA || got.Spec.RestartedAt == "" {
				t.Fatalf("buildCommit %q, restartedAt %q; want the next pass to deploy A", got.Spec.BuildCommit, got.Spec.RestartedAt)
			}
		})
	}
}

// failingAfter answers its first ok relations from the history, then fails.
type failingAfter struct {
	*gitHistory
	ok  int
	err error
}

func (f failingAfter) CommitContains(ctx context.Context, ws, repo, commit, ancestor string) (bool, error) {
	if f.compares >= f.ok {
		return false, f.err
	}
	return f.gitHistory.CommitContains(ctx, ws, repo, commit, ancestor)
}

// TestCheckedAcceptanceBehindAnIgnoredTip (DoD 3): with A waiting, a
// deployable push C replaces it even when an ignored push D is already the
// tip; an older push delivered late never replaces a newer one; a force push
// replaces whatever the branch dropped.
func TestCheckedAcceptanceBehindAnIgnoredTip(t *testing.T) {
	for _, c := range []struct {
		name     string
		pending  string
		history  func() *gitHistory
		incoming string
		want     string
	}{
		{name: "newer push behind an ignored tip", pending: shaA, history: func() *gitHistory { return newHistory(shaBase, shaA, shaC, shaD) }, incoming: shaC, want: shaC},
		{name: "older push delivered late", pending: shaC, history: func() *gitHistory { return newHistory(shaBase, shaA, shaC, shaD) }, incoming: shaA, want: shaC},
		{name: "older push delivered late at the tip's parent", pending: shaC, history: func() *gitHistory { return newHistory(shaBase, shaA, shaC) }, incoming: shaA, want: shaC},
		{name: "force push to an unrelated tip", pending: shaA, history: func() *gitHistory {
			g := newHistory(shaBase, shaA)
			g.forcePush(shaE)
			return g
		}, incoming: shaE, want: shaE},
		{name: "force push behind an ignored tip", pending: shaA, history: func() *gitHistory {
			g := newHistory(shaBase, shaA)
			g.forcePush(shaC, shaBase)
			g.push(shaD)
			return g
		}, incoming: shaC, want: shaC},
		{name: "a push the branch dropped", pending: shaA, history: func() *gitHistory {
			g := newHistory(shaBase, shaA, shaD)
			g.commit(shaC, shaA)
			return g
		}, incoming: shaC, want: shaA},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, cl := newService(nil, checksApp("api", checksRepo, ""))
			withHistory(svc, c.history())
			h := &GitWebhook{Svc: svc}
			if err := h.awaitChecks(context.Background(), getApp(t, cl, "api"), store.CommitInfo{Hash: c.pending}); err != nil {
				t.Fatal(err)
			}
			if err := h.awaitChecks(context.Background(), getApp(t, cl, "api"), store.CommitInfo{Hash: c.incoming}); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "api").Annotations[annotChecksPendingCommit]; got != c.want {
				t.Fatalf("awaited commit = %q, want %q", got, c.want)
			}
		})
	}
}

// TestCheckedAcceptanceRetriesWhenGitHubCannotSay (DoD 3): a push behind the
// tip that GitHub cannot relate is refused for redelivery, and A stays.
func TestCheckedAcceptanceRetriesWhenGitHubCannotSay(t *testing.T) {
	svc, cl := newService(nil, checksApp("api", checksRepo, shaA))
	history := newHistory(shaBase, shaA, shaC, shaD)
	history.compareErr = errors.New("GitHub rate limited")
	withHistory(svc, history)
	h := &GitWebhook{Svc: svc}
	if err := h.awaitChecks(context.Background(), getApp(t, cl, "api"), store.CommitInfo{Hash: shaC}); err == nil {
		t.Fatal("awaitChecks accepted or dropped C silently; want GitHub's failure returned for redelivery")
	}
	if got := getApp(t, cl, "api").Annotations[annotChecksPendingCommit]; got != shaA {
		t.Fatalf("awaited commit = %q, want A kept", got)
	}
}

// TestCheckedAcceptanceReplacesAPendingCommitOfAnotherSource: a commit still
// awaited from a repository the service no longer builds holds back no push,
// though GitHub cannot relate it to this repository's commits.
func TestCheckedAcceptanceReplacesAPendingCommitOfAnotherSource(t *testing.T) {
	a := checksApp("api", checksRepo, shaA)
	stale, err := json.Marshal(checkedSource{Repo: "https://github.com/x/old", Branch: "main", Commit: store.CommitInfo{Hash: shaA}})
	if err != nil {
		t.Fatal(err)
	}
	a.Annotations[annotChecksPendingSource] = string(stale)
	svc, cl := newService(nil, a)
	withHistory(svc, newHistory(shaBase, shaC, shaD))
	h := &GitWebhook{Svc: svc}
	if err := h.awaitChecks(context.Background(), getApp(t, cl, "api"), store.CommitInfo{Hash: shaC}); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "api").Annotations[annotChecksPendingCommit]; got != shaC {
		t.Fatalf("awaited commit = %q, want C in place of the other repository's A", got)
	}
}
