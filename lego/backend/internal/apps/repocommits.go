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
	"log"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CommitLister lists a branch's newest commits, newest first, through the
// workspace's GitHub connection or anonymously for a public GitHub
// repository. github.Service's DeployCommitSource satisfies it. A repository
// it cannot list answers core.ErrRepoCommitsUnlistable, and a branch with no
// history an empty list.
type CommitLister interface {
	RecentCommits(ctx context.Context, workspaceID, repoURL, branch string, n int) ([]store.CommitInfo, error)
}

// The bounds of RepoCommits' num: Render's picker reads 10, and GitHub pages
// at most 100.
const (
	defaultRepoCommits = 10
	maxRepoCommits     = 100
)

// RepoCommits is Render's `server.repo.commits(branch, num)`, the list its
// Deploy a specific commit picker opens on (w2/m861): branch's newest num
// commits in the service's repository, newest first. A Viewer may read it,
// as they may read the service's deploys and their commits; a scoped API key
// needs git.view, as for the other repository reads. Under
// core.WithBuildSources, name may be a git build source: Render's
// `artifactSource.buildConfig.repoNode.repo.commits`, which its Build a
// specific commit picker (10) and a build's Commits tab (25) read (w2/m862).
func (s *Service) RepoCommits(ctx context.Context, name, branch string, num int) ([]core.GitCommit, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	if err := s.RequireKeyGrant(ctx, core.KeyGitView); err != nil {
		return nil, err
	}
	if err := commitPickerSource(a); err != nil {
		return nil, err
	}
	if num < 1 || num > maxRepoCommits {
		return nil, fmt.Errorf("%w: num must be between 1 and %d", core.ErrBadRequest, maxRepoCommits)
	}
	if branch = strings.TrimSpace(branch); !store.ValidGitRef(branch) {
		return nil, fmt.Errorf("%w: branch must be a Git branch name", core.ErrBadRequest)
	}
	if s.CommitList == nil {
		return nil, core.ErrRepoCommitsUnlistable
	}
	infos, err := s.CommitList.RecentCommits(ctx, s.AppWorkspace(ctx, a), a.Spec.Repo, branch, num)
	if err != nil {
		return nil, err
	}
	commits := make([]core.GitCommit, 0, len(infos))
	for _, c := range infos {
		commits = append(commits, core.NewGitCommit(a.Spec.Repo, c.Hash, c.Message, c.AuthorAt))
	}
	return commits, nil
}

// RepoCommit is Render's `server.repo.commit(ref)`, the picker's lookup of a
// commit its list does not hold: ref is a short or full SHA, a branch or a
// tag of the service's repository, on any branch. It answers nil when the
// repository has no such ref, which the picker shows as "No commit matches";
// an error is a failed read, which it offers to retry. It needs what
// RepoCommits needs. Under core.WithBuildSources, name may be a git build
// source (Render's `artifactSourceRepoCommit`, w2/m862).
func (s *Service) RepoCommit(ctx context.Context, name, ref string) (*core.GitCommit, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return nil, err
	}
	if err := s.RequireKeyGrant(ctx, core.KeyGitView); err != nil {
		return nil, err
	}
	if err := commitPickerSource(a); err != nil {
		return nil, err
	}
	if ref = strings.TrimSpace(ref); !store.ValidGitRef(ref) || s.Commits == nil {
		return nil, nil
	}
	info, ok, err := s.Commits.ResolveCommit(ctx, s.AppWorkspace(ctx, a), a.Spec.Repo, ref)
	if errors.Is(err, store.ErrCommitNotFound) || (err == nil && !ok) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	commit := core.NewGitCommit(a.Spec.Repo, info.Hash, info.Message, info.AuthorAt)
	return &commit, nil
}

// RepoEmpty is Render's `server.isGithubRepoEmpty` (w4/m995): whether the
// service's Git repository has no commits, so nothing can deploy yet. A Viewer
// may read it, as they may read the service; a scoped API key needs git.view,
// as for RepoCommits, checked here rather than at document admission because
// the field rides every Server query and its resolver answers a failed read
// as not empty. A service with no Git repository of its own, or a resolver
// that cannot say, is not empty.
func (s *Service) RepoEmpty(ctx context.Context, name string) (bool, error) {
	a, err := s.AuthorizeApp(ctx, core.RelCanView, name)
	if err != nil {
		return false, err
	}
	if err := s.RequireKeyGrant(ctx, core.KeyGitView); err != nil {
		return false, err
	}
	// A service that has served a release was built from a commit: its pages
	// poll this field, so they spend no GitHub read on it.
	if releaseServed(a) {
		return false, nil
	}
	// So was one with a deploy opened from a commit of this repository, which
	// may still be building. GitHub's own answer can lag it by minutes: a page's
	// read is kept, longest without a connection (w4/865). A failed lookup
	// leaves the question to GitHub.
	if appID := store.ManagedAppID(a.Labels); s.Store != nil && appID != "" {
		if opened, err := s.Store.HasDeployFromRepo(ctx, appID, a.Spec.Repo); err != nil {
			log.Printf("apps: deploys of %s from its repository: %v", a.Name, err)
		} else if opened {
			return false, nil
		}
	}
	return core.AppRepoEmpty(ctx, s.Commits, s.AppWorkspace(ctx, a), a), nil
}

// commitPickerSource refuses, by name, a service Render offers no Deploy a
// specific commit for: one that deploys a Build Source's builds, an image or
// a cron job's schedule, and an image-backed build source, which Render
// offers no Build a specific commit for. A build source answers only under
// core.WithBuildSources: AuthorizeApp answers not found for it otherwise.
func commitPickerSource(a *appv1alpha1.App) error {
	switch {
	case core.IsImageBuildSource(a):
		return fmt.Errorf("%w: this build source builds from an image, not a Git repository", core.ErrBadRequest)
	case a.Spec.BuildSource != nil:
		return fmt.Errorf("%w: this service deploys its Build Source's builds; deploy a specific build instead", core.ErrBadRequest)
	case a.Spec.Repo == "":
		return fmt.Errorf("%w: this service deploys an image, not a Git repository", core.ErrBadRequest)
	case a.Spec.Type == appv1alpha1.TypeCronJob:
		return fmt.Errorf("%w: deploying a specific commit is not supported for cron jobs", core.ErrBadRequest)
	}
	return nil
}
