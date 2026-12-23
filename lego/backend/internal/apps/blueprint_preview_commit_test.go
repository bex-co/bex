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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

const pinnedCommit = "c4e7c7894f7d9ca660109a2bbc1df50daf13bb88"

// pinnedRepoFetcher is a repository as GitHub shows it to a pinned read: one
// 404 for a missing file, commit or repository, and a branch lookup that tells
// a missing branch from a missing repository.
type pinnedRepoFetcher struct {
	branch   string // the one branch that exists; "" = the repository is not visible
	path     string
	resolved []string
}

func (f *pinnedRepoFetcher) ResolveBlueprintCommit(_ context.Context, _, _, branch string) (string, error) {
	f.resolved = append(f.resolved, branch)
	switch f.branch {
	case "":
		return "", github.ErrRepoNotFoundOrNoAccess
	case branch:
		return testCommitSHA, nil
	}
	return "", github.ErrBranchNotFound
}

func (f *pinnedRepoFetcher) FetchBlueprintFileAtCommit(_ context.Context, _, _, commitSHA, filePath string) (string, error) {
	if f.branch == "" || commitSHA != pinnedCommit || filePath != f.path {
		return "", fmt.Errorf("github: file: %w", &github.APIError{Status: http.StatusNotFound})
	}
	return m125CronManifest, nil
}

// A preview pinned to a commit resolves no branch, so it answers for the
// repository and the branch what a branch read learns on the way
// (w34-routine/279).
func TestPreviewAtCommitSettlesRepositoryAndBranch(t *testing.T) {
	notVisible := fmt.Errorf("%w: repository is not accessible", core.ErrBadRequest)
	rateLimited := core.NewUnavailableError(github.CodeGitHubRateLimited, "GitHub is rate-limiting bex right now.", nil)
	own := store.Blueprint{ID: "blp-own", TenantID: connOwner, Repo: repoBex, Branch: "release", Path: pathCron, Name: "own"}

	for name, tc := range map[string]struct {
		repoBranch   string // pinnedRepoFetcher.branch
		github       *fakeCloneTokens
		branch, path string
		blueprintID  string
		wantBranch   string
		wantReason   BlueprintPreviewReason // "" = found
		wantError    string
		wantResolved int
	}{
		"omitted branch is the repository's default": {
			repoBranch: "main", github: &fakeCloneTokens{defaultBranch: "main"}, path: pathCron, wantBranch: "main"},
		"omitted branch with no default known still reads the commit": {
			repoBranch: "main", github: &fakeCloneTokens{}, path: pathCron},
		"omitted branch on a repository bex cannot see": {
			github: &fakeCloneTokens{validateErr: notVisible}, path: pathCron, wantReason: BlueprintFetchRepoNotFound},
		"omitted branch while GitHub is rate-limiting": {
			repoBranch: "main", github: &fakeCloneTokens{validateErr: rateLimited}, path: pathCron, wantReason: BlueprintFetchRateLimited},
		"missing file is placed at the pinned commit": {
			repoBranch: "main", github: &fakeCloneTokens{}, path: "nope.yaml", wantReason: BlueprintFetchFileNotFound,
			wantError: "The Blueprint file was not found at the pinned commit."},
		"named branch that exists": {
			repoBranch: "main", github: &fakeCloneTokens{}, branch: "main", path: pathCron, wantBranch: "main", wantResolved: 1},
		"named branch that does not exist": {
			repoBranch: "main", github: &fakeCloneTokens{}, branch: "bogus", path: pathCron, wantBranch: "bogus",
			wantReason: BlueprintFetchBranchNotFound, wantResolved: 1},
		"named branch on a repository bex cannot see": {
			github: &fakeCloneTokens{}, branch: "main", path: pathCron, wantBranch: "main",
			wantReason: BlueprintFetchRepoNotFound, wantResolved: 1},
		"existing Blueprint's branch is inherited, deleted or not": {
			repoBranch: "main", github: &fakeCloneTokens{defaultBranch: "main"}, path: pathCron, blueprintID: own.ID, wantBranch: "release"},
		"existing Blueprint's branch passed back is not looked up": {
			repoBranch: "main", github: &fakeCloneTokens{defaultBranch: "main"}, branch: "release", path: pathCron, blueprintID: own.ID, wantBranch: "release"},
		"existing Blueprint whose file is not at the commit": {
			repoBranch: "main", github: &fakeCloneTokens{defaultBranch: "main"}, path: "nope.yaml", blueprintID: own.ID, wantBranch: "release",
			wantReason: BlueprintFetchFileNotFound, wantError: "The Blueprint file was not found at the pinned commit."},
		"existing Blueprint whose repository is gone": {
			github: &fakeCloneTokens{validateErr: notVisible}, path: pathCron, blueprintID: own.ID, wantBranch: "release",
			wantReason: BlueprintFetchRepoNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := connectionService(t)
			fetcher := &pinnedRepoFetcher{branch: tc.repoBranch, path: pathCron}
			svc.GitFetcher, svc.GitHub, svc.Blueprints = fetcher, tc.github, newFakeBlueprintStore(own)
			p, err := svc.previewBlueprintWith(ownershipCtx(), connOwner, repoBex, tc.branch, tc.path,
				blueprintPreviewOptions{ForBlueprintID: tc.blueprintID, CommitID: pinnedCommit})
			if err != nil {
				t.Fatal(err)
			}
			if p.Found != (tc.wantReason == "") || p.Reason != tc.wantReason || p.Branch != tc.wantBranch || p.CommitID != pinnedCommit {
				t.Errorf("preview = found %v, reason %q, branch %q, commit %q; want reason %q on branch %q", p.Found, p.Reason, p.Branch, p.CommitID, tc.wantReason, tc.wantBranch)
			}
			if tc.wantError != "" && p.Error != tc.wantError {
				t.Errorf("error = %q, want %q", p.Error, tc.wantError)
			}
			if strings.Contains(p.Error, `branch ""`) {
				t.Errorf("error names an empty branch: %q", p.Error)
			}
			if len(fetcher.resolved) != tc.wantResolved {
				t.Errorf("branches looked up = %q, want %d", fetcher.resolved, tc.wantResolved)
			}
		})
	}
}

// A preview for an existing Blueprint reads the branch its sync would, not the
// repository's default, unless it names another repository.
func TestPreviewForABlueprintDefaultsToItsBranch(t *testing.T) {
	svc, _ := connectionService(t)
	svc.GitHub = &fakeCloneTokens{defaultBranch: "main"}
	svc.Blueprints = newFakeBlueprintStore(store.Blueprint{ID: "blp-own", TenantID: connOwner, Repo: repoBex, Branch: "release", Path: pathCron, Name: "own"})
	for repo, want := range map[string]string{repoBex: "release", repoBex + ".git": "release", "https://github.com/bex-co/other": "main"} {
		p, err := svc.PreviewBlueprint(ownershipCtx(), connOwner, repo, "", pathCron, "blp-own")
		if err != nil || !p.Found || p.Branch != want {
			t.Errorf("%s: preview = found %v on %q, %v; want %q", repo, p.Found, p.Branch, err, want)
		}
	}
	if _, err := svc.PreviewBlueprint(ownershipCtx(), connOwner, repoBex, "", pathCron, "blp-none"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown Blueprint = %v, want not found", err)
	}
}
