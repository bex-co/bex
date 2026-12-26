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
	"net/http"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m1206: a push whose file lists GitHub cut, or a force push that dropped
// commits, still deploys the services and syncs the Blueprints it changed.

const (
	pushRepo   = "https://github.com/octo/mono"
	pushKey    = "gh-key"
	pushBefore = shaB
	zeroSHA    = "0000000000000000000000000000000000000000"
)

// recordingPushFiles is a PushFileLister that records each compare.
type recordingPushFiles struct {
	files []string
	err   error
	asked []string
}

func (f *recordingPushFiles) ChangedFiles(_ context.Context, installationID int64, repoURL, base, head string) ([]string, error) {
	f.asked = append(f.asked, fmt.Sprintf("%d %s %s...%s", installationID, repoURL, base, head))
	return f.files, f.err
}

// pushDelivery is a push's body: after is shaA, and each entry of commits is
// one commit modifying its files.
type pushDelivery struct {
	before       string
	forced       bool
	installation int64
	message      string
	commits      [][]string
}

func (d pushDelivery) body(t *testing.T) []byte {
	t.Helper()
	commits := make([]map[string]any, len(d.commits))
	for i, files := range d.commits {
		commits[i] = map[string]any{"added": []string{}, "removed": []string{}, "modified": files}
	}
	body, err := json.Marshal(map[string]any{
		"ref": "refs/heads/main", "before": d.before, "after": shaA, "forced": d.forced,
		"installation": map[string]int64{"id": d.installation},
		"repository":   map[string]string{"clone_url": pushRepo + ".git", "html_url": pushRepo},
		"head_commit":  map[string]string{"id": shaA, "message": d.message},
		"commits":      commits,
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// files names n files under dir.
func files(dir string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s/%d.md", dir, i)
	}
	return out
}

// eachFile is one commit per file.
func eachFile(paths []string) [][]string {
	out := make([][]string, len(paths))
	for i, p := range paths {
		out[i] = []string{p}
	}
	return out
}

// filteredApp is a service tracking pushRepo that a docs-only push leaves
// alone: by its Root Directory, or by Build Filters including only its code.
func filteredApp(name, trigger string, byFilter bool) *appv1alpha1.App {
	a := autoDeployApp(name, pushRepo)
	a.Labels = map[string]string{store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-" + name}
	a.Spec.RootDir = "services/" + name
	if byFilter {
		a.Spec.RootDir = ""
		a.Spec.BuildFilter = &appv1alpha1.BuildFilterSpec{Paths: []string{"services/" + name + "/**"}}
	}
	if trigger == checksPassTrigger {
		a.Spec.AutoDeployTrigger = checksPassTrigger
	}
	return a
}

// pushOutcome is what one delivery did to the service named api.
type pushOutcome struct {
	deployed bool   // deployed, or awaits its checks on a checksPass service
	ignored  string // the commit_ignored reason recorded, "" for none
}

// deliverPush posts body to a webhook holding apps, signed by the GitHub App
// unless manual, and reads what it did to api.
func deliverPush(t *testing.T, files PushFileLister, manual bool, body []byte, apps ...*appv1alpha1.App) (pushOutcome, *GitWebhook) {
	t.Helper()
	svc, cl := newService(nil, apps...)
	writer := &recordingFactWriter{}
	svc.EventFacts = writer
	h := &GitWebhook{Svc: svc, GitHubSecret: pushKey, Secret: "manual-key", PushFiles: files}
	key := pushKey
	if manual {
		key = "manual-key"
	}
	if rec := postPush(t, h, key, "push", body); rec.Code != http.StatusOK {
		t.Fatalf("push => %d: %s", rec.Code, rec.Body)
	}
	api := getApp(t, cl, "api")
	var out pushOutcome
	out.deployed = api.Spec.RestartedAt != "" || api.Annotations[annotChecksPendingCommit] == shaA
	for _, fact := range writer.facts {
		if fact.AppID == "srv-api" && fact.Type == store.EventFactCommitIgnored {
			out.ignored = fact.ReasonCode
		}
	}
	return out, h
}

// TestCutFileListNeverIgnoresAPush (w2/m1206/t001, w2/150): GitHub lists at
// most 3,000 files per commit and 1,000 commits per push, so a push at either
// cap deploys a service its listed files would leave alone, with no GitHub
// request; one under both caps is judged by its files as before.
func TestCutFileListNeverIgnoresAPush(t *testing.T) {
	split := func(paths []string) [][]string { return [][]string{paths} }
	for _, c := range []struct {
		name    string
		commits [][]string
		deploys bool
	}{
		{"one commit listing 3,000 files", split(files("docs", 3000)), true},
		{"one commit listing 2,999 files", split(files("docs", 2999)), false},
		{"1,000 commits", eachFile(files("docs", 1000)), true},
		{"999 commits", eachFile(files("docs", 999)), false},
	} {
		for _, trigger := range []string{"commit", checksPassTrigger} {
			for _, byFilter := range []bool{false, true} {
				want := store.EventReasonRootDirectory
				if byFilter {
					want = store.EventReasonBuildFilter
				}
				t.Run(fmt.Sprintf("%s %s %s", c.name, trigger, want), func(t *testing.T) {
					lister := &recordingPushFiles{}
					got, _ := deliverPush(t, lister, false, pushDelivery{before: pushBefore, installation: 7, message: "docs", commits: c.commits}.body(t),
						filteredApp("api", trigger, byFilter))
					if c.deploys && (!got.deployed || got.ignored != "") {
						t.Errorf("got %+v, want a deploy: GitHub may have left the service's files out", got)
					}
					if !c.deploys && (got.deployed || got.ignored != want) {
						t.Errorf("got %+v, want commit_ignored %s", got, want)
					}
					if len(lister.asked) != 0 {
						t.Errorf("asked GitHub %v, want no request", lister.asked)
					}
				})
			}
		}
	}
}

// The cap counts every file a commit lists, added, removed and modified.
func TestCutFileListCountsEveryKindOfChange(t *testing.T) {
	ev := pushEvent{}
	ev.Commits = make([]struct {
		Added    []string `json:"added"`
		Removed  []string `json:"removed"`
		Modified []string `json:"modified"`
	}, 1)
	ev.Commits[0].Added, ev.Commits[0].Removed, ev.Commits[0].Modified = files("a", 1000), files("r", 1000), files("m", 999)
	if ev.listsCut() {
		t.Fatal("2,999 files across the three lists read as cut")
	}
	ev.Commits[0].Modified = files("m", 1000)
	if !ev.listsCut() {
		t.Fatal("3,000 files across the three lists read as complete")
	}
}

// A skip phrase still skips a push whose lists GitHub cut, and a forced one,
// with no GitHub request.
func TestSkipPhraseSkipsACutOrForcedPush(t *testing.T) {
	for name, d := range map[string]pushDelivery{
		"cut":    {before: pushBefore, installation: 7, commits: [][]string{files("services/api", 3000)}},
		"forced": {before: pushBefore, forced: true, installation: 7, commits: [][]string{{"docs/x.md"}}},
	} {
		t.Run(name, func(t *testing.T) {
			d.message = "chore: tidy [skip render]"
			lister := &recordingPushFiles{files: []string{"services/api/main.go"}}
			got, _ := deliverPush(t, lister, false, d.body(t), filteredApp("api", "commit", false))
			if got.deployed || got.ignored != store.EventReasonSkipPhrase {
				t.Errorf("got %+v, want commit_ignored skip_phrase", got)
			}
			if len(lister.asked) != 0 {
				t.Errorf("asked GitHub %v, want no request", lister.asked)
			}
		})
	}
}

// TestForcePushCountsTheFilesItDropped (w2/m1206/t002): a force push's
// commits are only the ones it added, so a service its listed files leave
// alone is judged with the files of the commits it dropped too, read once
// from GitHub's compare of after...before through the delivering
// installation, and deploys when GitHub cannot list them.
func TestForcePushCountsTheFilesItDropped(t *testing.T) {
	amendedDocs := pushDelivery{before: pushBefore, forced: true, installation: 7, message: "docs: fix a typo", commits: [][]string{{"docs/readme.md"}}}
	for _, c := range []struct {
		name    string
		dropped []string
		err     error
		trigger string
		deploys bool
	}{
		{name: "a dropped commit under the Root Directory", dropped: []string{"services/api/main.go"}, deploys: true},
		{name: "a dropped commit under the Root Directory, checksPass", dropped: []string{"services/api/main.go"}, trigger: checksPassTrigger, deploys: true},
		{name: "an amended docs-only commit", dropped: []string{"docs/readme.md"}},
		{name: "an amended docs-only commit, checksPass", dropped: []string{"docs/readme.md"}, trigger: checksPassTrigger},
		{name: "a dropped rename out of the Root Directory", dropped: []string{"docs/moved.go", "services/api/moved.go"}, deploys: true},
		{name: "GitHub's 300-file limit", err: errors.New("github: compare listed as many files as it lists at most"), deploys: true},
		{name: "a commit GitHub does not show", err: &github.APIError{Status: http.StatusNotFound}, deploys: true},
		{name: "a timeout", err: context.DeadlineExceeded, deploys: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			lister := &recordingPushFiles{files: c.dropped, err: c.err}
			got, _ := deliverPush(t, lister, false, amendedDocs.body(t), filteredApp("api", c.trigger, false))
			if c.deploys && (!got.deployed || got.ignored != "") {
				t.Errorf("got %+v, want a deploy", got)
			}
			if !c.deploys && (got.deployed || got.ignored != store.EventReasonRootDirectory) {
				t.Errorf("got %+v, want commit_ignored root_directory", got)
			}
			want := []string{"7 " + pushRepo + ".git " + shaA + "..." + pushBefore}
			if !slices.Equal(lister.asked, want) {
				t.Errorf("asked GitHub %v, want %v: what the push dropped, through its installation", lister.asked, want)
			}
		})
	}
}

// One compare serves every service of the delivery, and a push that is not
// forced, a new branch and a delivery the GitHub App did not sign make none.
func TestForcePushComparesOncePerDelivery(t *testing.T) {
	services := func() []*appv1alpha1.App {
		apps := []*appv1alpha1.App{filteredApp("api", checksPassTrigger, false)}
		for i := range 9 {
			apps = append(apps, filteredApp(fmt.Sprintf("svc%d", i), "commit", i%2 == 0))
		}
		return apps
	}
	docs := [][]string{{"docs/readme.md"}}
	for _, c := range []struct {
		name     string
		delivery pushDelivery
		manual   bool
		asks     int
		deploys  bool
	}{
		{name: "a force push", delivery: pushDelivery{before: pushBefore, forced: true, installation: 7, commits: docs}, asks: 1},
		{name: "an ordinary push", delivery: pushDelivery{before: pushBefore, installation: 7, commits: docs}},
		{name: "a new branch", delivery: pushDelivery{before: zeroSHA, forced: true, installation: 7, commits: docs}},
		{name: "a manual webhook's force push", delivery: pushDelivery{before: pushBefore, forced: true, installation: 7, commits: docs}, manual: true, deploys: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			lister := &recordingPushFiles{files: []string{"docs/old.md"}}
			got, _ := deliverPush(t, lister, c.manual, c.delivery.body(t), services()...)
			if len(lister.asked) != c.asks {
				t.Errorf("asked GitHub %d times (%v), want %d", len(lister.asked), lister.asked, c.asks)
			}
			if got.deployed != c.deploys {
				t.Errorf("got %+v, want deployed=%v", got, c.deploys)
			}
		})
	}
}

// fetchesAtCommit is a BlueprintFetcher reading each commit's one file:
// contents by commit, an error by commit, and 404 for any other commit.
type fetchesAtCommit struct {
	contents map[string]string
	errs     map[string]error
	reads    *[]string
}

func (f fetchesAtCommit) ResolveBlueprintCommit(context.Context, string, string, string) (string, error) {
	return "", errors.New("fetchesAtCommit: no branch reads")
}

func (f fetchesAtCommit) FetchBlueprintFileAtCommit(_ context.Context, workspaceID, repo, sha, filePath string) (string, error) {
	*f.reads = append(*f.reads, fmt.Sprintf("%s %s %s@%s", workspaceID, repo, filePath, sha))
	if err := f.errs[sha]; err != nil {
		return "", err
	}
	if contents, ok := f.contents[sha]; ok {
		return contents, nil
	}
	return "", fmt.Errorf("github: file: %w", &github.APIError{Status: http.StatusNotFound})
}

// TestBlueprintSyncsWhenItsFileChangedUnlisted (w2/m1206/t003): when a push's
// lists cannot be trusted and leave the Blueprint's file out, the file is
// read at before and at after, and the Blueprint syncs when the two differ,
// it is missing at only one of them, or either read fails.
func TestBlueprintSyncsWhenItsFileChangedUnlisted(t *testing.T) {
	const v1, v2 = "services: []\n", "services:\n  - name: web\n"
	unavailable := map[string]error{pushBefore: &github.APIError{Status: http.StatusBadGateway}}
	for _, c := range []struct {
		name     string
		contents map[string]string
		errs     map[string]error
		syncs    bool
	}{
		{name: "changed", contents: map[string]string{pushBefore: v1, shaA: v2}, syncs: true},
		{name: "the same", contents: map[string]string{pushBefore: v1, shaA: v1}},
		{name: "a failed read", contents: map[string]string{shaA: v1}, errs: unavailable, syncs: true},
		{name: "added", contents: map[string]string{shaA: v1}, syncs: true},
		{name: "deleted", contents: map[string]string{pushBefore: v1}, syncs: true},
		{name: "missing at both"},
	} {
		for kind, d := range map[string]pushDelivery{
			"cut list":      {before: pushBefore, commits: [][]string{files("docs", 3000)}},
			"1,000 commits": {before: pushBefore, commits: eachFile(files("docs", 1000))},
			"force push":    {before: pushBefore, forced: true, installation: 7, commits: [][]string{{"docs/readme.md"}}},
		} {
			t.Run(kind+" "+c.name, func(t *testing.T) {
				var reads []string
				intents := deliverBlueprintPush(t, d.body(t), fetchesAtCommit{contents: c.contents, errs: c.errs, reads: &reads})
				if c.syncs != (intents == 1) {
					t.Errorf("intents = %d, want sync=%v", intents, c.syncs)
				}
				want := []string{"tea-a " + pushRepo + " infra/render.yaml@" + pushBefore, "tea-a " + pushRepo + " infra/render.yaml@" + shaA}
				if !slices.Equal(reads, want) {
					t.Errorf("read %v, want %v", reads, want)
				}
			})
		}
	}
}

// A push that lists the Blueprint's file syncs it, and an ordinary push that
// does not list it does not, both without reading it.
func TestBlueprintSyncReadsNoFileForTrustedLists(t *testing.T) {
	for _, c := range []struct {
		name     string
		delivery pushDelivery
		syncs    bool
	}{
		{name: "a cut list naming the file", delivery: pushDelivery{before: pushBefore, commits: [][]string{append(files("docs", 2999), "infra/render.yaml")}}, syncs: true},
		{name: "a force push naming the file", delivery: pushDelivery{before: pushBefore, forced: true, installation: 7, commits: [][]string{{"infra/render.yaml"}}}, syncs: true},
		{name: "an ordinary push", delivery: pushDelivery{before: pushBefore, commits: [][]string{{"docs/readme.md"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var reads []string
			intents := deliverBlueprintPush(t, c.delivery.body(t), fetchesAtCommit{reads: &reads})
			if c.syncs != (intents == 1) {
				t.Errorf("intents = %d, want sync=%v", intents, c.syncs)
			}
			if len(reads) != 0 {
				t.Errorf("read %v, want no read", reads)
			}
		})
	}
}

// deliverBlueprintPush posts a GitHub App-signed body to a webhook whose one
// Blueprint auto-syncs infra/render.yaml from pushRepo, and counts the sync
// intents it enqueued.
func deliverBlueprintPush(t *testing.T, body []byte, fetcher BlueprintFetcher) int {
	t.Helper()
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-infra", TenantID: "tea-a", Name: "infra", Repo: pushRepo, Branch: "main",
		Path: "infra/render.yaml", AutoSync: true, Status: store.BlueprintStatusInSync,
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Blueprints: fs, GitFetcher: fetcher}
	h := &GitWebhook{Svc: svc, GitHubSecret: pushKey, PushFiles: &recordingPushFiles{}}
	if rec := postPush(t, h, pushKey, "push", body); rec.Code != http.StatusOK {
		t.Fatalf("push => %d: %s", rec.Code, rec.Body)
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, intent := range fs.autoSyncIntents {
		if intent.BlueprintID != "blp-infra" || intent.CommitSHA != shaA || intent.Path != "infra/render.yaml" {
			t.Errorf("intent = %+v, want blp-infra at %s", intent, shaA)
		}
	}
	return len(fs.autoSyncIntents)
}

// A Blueprint path the sync would refuse is not read: the Blueprint syncs and
// the sync reports the path.
func TestBlueprintChangedReadsNoRefusedPath(t *testing.T) {
	var reads []string
	c := &pushChanges{cut: true, before: pushBefore, after: shaA, listed: []string{"docs/readme.md"}}
	b := store.Blueprint{TenantID: "tea-a", Repo: pushRepo, Path: "../secrets.yaml"}
	if !c.blueprintChanged(context.Background(), fetchesAtCommit{reads: &reads}, b) || len(reads) != 0 {
		t.Fatalf("a refused path: synced=false or read %v, want a sync with no read", reads)
	}
}
