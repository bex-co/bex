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

package core

import (
	"context"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// GitCommit is Render's dashboard `GitCommit` as its `commitFields` fragment
// reads it: the full SHA as id, the whole message, the short id the picker
// shows and the commit's web page (w2/m861), and the commit's time a Build
// Source build's Commits tab shows (w2/m862); nil when the host gave none.
type GitCommit struct {
	ID        string
	ShortID   string
	Message   string
	URL       string
	CreatedAt *time.Time
}

// shortCommitIDLength is how many leading hex digits a GitCommit's ShortID
// keeps, the length bex's deploy pages show a commit at.
const shortCommitIDLength = 7

// ShortCommitID is sha as bex's deploy pages show it.
func ShortCommitID(sha string) string {
	return sha[:min(len(sha), shortCommitIDLength)]
}

// NewGitCommit renders sha, message and time of repo's commit as a GitCommit.
func NewGitCommit(repo, sha, message string, createdAt *time.Time) GitCommit {
	return GitCommit{ID: sha, ShortID: ShortCommitID(sha), Message: message, URL: CommitURL(repo, sha), CreatedAt: createdAt}
}

// CodeRepoCommitsUnlistable is the code of the refusal a service's commit list
// answers when its repository's host has no list bex reads: the dashboard
// then keeps a typed-SHA field instead of Render's picker (w2/m861).
const CodeRepoCommitsUnlistable = "REPO_COMMITS_UNLISTABLE"

// ErrRepoCommitsUnlistable is that refusal.
var ErrRepoCommitsUnlistable error = NewBadRequestError(CodeRepoCommitsUnlistable,
	"bex can list the commits of a GitHub repository only; enter the commit's SHA", nil)

// RepoEmptyChecker is the optional seam a commit resolver offers: whether a
// service's Git repository has no commits (Render's `isGithubRepoEmpty`,
// w4/m995). A repository it cannot read, or on a host it cannot ask, is not
// empty: false with the error, so a deploy opens as it always has.
type RepoEmptyChecker interface {
	RepoEmpty(ctx context.Context, workspaceID, repoURL string) (bool, error)
}

type repoEmptyReadCtxKey struct{}

// WithRepoEmptyPageRead marks a RepoEmpty read made for a page that polls it:
// the answer may be a few seconds old, or minutes for a repository bex reads
// anonymously. A deploy or a create asks without it and always reads fresh,
// so a first push is never refused as empty.
func WithRepoEmptyPageRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, repoEmptyReadCtxKey{}, true)
}

// RepoEmptyPageRead reports whether ctx came through WithRepoEmptyPageRead.
func RepoEmptyPageRead(ctx context.Context) bool {
	page, _ := ctx.Value(repoEmptyReadCtxKey{}).(bool)
	return page
}

// AppRepoEmpty asks resolver, when it is a RepoEmptyChecker, whether a's own
// Git repository, read through workspace's connection, has no commits. A
// service with no repository of its own, a resolver that cannot say and a
// failed read are not empty, so a deploy opens as it always has.
func AppRepoEmpty(ctx context.Context, resolver any, workspace string, a *appv1alpha1.App) bool {
	checker, ok := resolver.(RepoEmptyChecker)
	if !ok || a.Spec.Repo == "" || a.Spec.BuildSource != nil || IsBuildSource(a) {
		return false
	}
	empty, err := checker.RepoEmpty(ctx, workspace, a.Spec.Repo)
	return err == nil && empty
}

// CodeRepoEmpty is the code of the refusal a deploy of an empty repository
// answers.
const CodeRepoEmpty = "repo_empty"

// RepoEmptyDeployMessage is Render's refusal of a deploy of an empty
// repository, which its dashboard matches as /git repository is empty/.
const RepoEmptyDeployMessage = "Your service could not be deployed because the Git repository is empty. Make a commit before retrying."

// ErrRepoEmpty is that refusal: 400 (Render publishes no status for it).
var ErrRepoEmpty error = NewBadRequestError(CodeRepoEmpty, RepoEmptyDeployMessage, nil)

// RepoCommitReader is the seam apps' Service GraphQL type nests a service's
// commit reads through, Render's `server.repo.commits(branch, num)` and
// `server.repo.commit(ref)`; the apps Service satisfies it. Its BuildSource
// type reads a git build source's the same way, with the bds- id under
// WithBuildSources (Render's `artifactSource.buildConfig.repoNode.repo`,
// w2/m862). Like
// OutboundIPReader it lives in the kernel so the shared, stateless Service
// type resolves it from the request context the composition root injects.
// RepoCommit answers nil, with no error, when the repository has no such ref.
type RepoCommitReader interface {
	RepoCommits(ctx context.Context, service, branch string, num int) ([]GitCommit, error)
	RepoCommit(ctx context.Context, service, ref string) (*GitCommit, error)
	// RepoEmpty is Render's `server.isGithubRepoEmpty` (w4/m995).
	RepoEmpty(ctx context.Context, service string) (bool, error)
}

type repoCommitReaderCtxKey struct{}

// WithRepoCommits returns ctx carrying the commit reader, the composition
// root's setter (see WithOutboundIPs).
func WithRepoCommits(ctx context.Context, r RepoCommitReader) context.Context {
	return context.WithValue(ctx, repoCommitReaderCtxKey{}, r)
}

// RepoCommitsFrom returns the commit reader the root attached (false when
// none is wired; the field then reports ErrUnavailable).
func RepoCommitsFrom(ctx context.Context) (RepoCommitReader, bool) {
	r, ok := ctx.Value(repoCommitReaderCtxKey{}).(RepoCommitReader)
	return r, ok && r != nil
}
