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

import "context"

// GitCommit is Render's dashboard `GitCommit` as its `commitFields` fragment
// reads it: the full SHA as id, the whole message, the short id the picker
// shows and the commit's web page (w2/m861).
type GitCommit struct {
	ID      string
	ShortID string
	Message string
	URL     string
}

// shortCommitIDLength is how many leading hex digits a GitCommit's ShortID
// keeps, the length bex's deploy pages show a commit at.
const shortCommitIDLength = 7

// NewGitCommit renders sha and message of repo's commit as a GitCommit.
func NewGitCommit(repo, sha, message string) GitCommit {
	short := sha
	if len(short) > shortCommitIDLength {
		short = short[:shortCommitIDLength]
	}
	return GitCommit{ID: sha, ShortID: short, Message: message, URL: CommitURL(repo, sha)}
}

// CodeRepoCommitsUnlistable is the code of the refusal a service's commit list
// answers when its repository's host has no list bex reads: the dashboard
// then keeps a typed-SHA field instead of Render's picker (w2/m861).
const CodeRepoCommitsUnlistable = "REPO_COMMITS_UNLISTABLE"

// ErrRepoCommitsUnlistable is that refusal.
var ErrRepoCommitsUnlistable error = NewBadRequestError(CodeRepoCommitsUnlistable,
	"bex can list the commits of a GitHub repository only; enter the commit's SHA", nil)

// RepoCommitReader is the seam apps' Service GraphQL type nests a service's
// commit reads through, Render's `server.repo.commits(branch, num)` and
// `server.repo.commit(ref)`; the apps Service satisfies it. Like
// OutboundIPReader it lives in the kernel so the shared, stateless Service
// type resolves it from the request context the composition root injects.
// RepoCommit answers nil, with no error, when the repository has no such ref.
type RepoCommitReader interface {
	RepoCommits(ctx context.Context, service, branch string, num int) ([]GitCommit, error)
	RepoCommit(ctx context.Context, service, ref string) (*GitCommit, error)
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
