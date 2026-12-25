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

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// CommitResolver resolves a repo ref (branch, tag, or SHA) to the exact
// commit it points at, via a GitHub connection or anonymous public lookup —
// github.Service's DeployCommitSource satisfies it, the CloneTokenSource
// precedent (w9/001). nil on the Service ⇒ deploy rows this package opens
// (the create-path first deploy, the blueprint redeploy) carry no commit
// metadata.
type CommitResolver interface {
	// ResolveCommit returns the resolved commit, or ok=false (nil err) when
	// there is nothing to resolve (no connection, repo not in the grant, a
	// host that cannot say), or store.ErrCommitNotFound when the repository's
	// host answers that it has no such ref (w8/280, w8/345). Commit metadata is
	// provenance, never load-bearing — callers treat a non-nil err like
	// ok=false instead of failing the deploy.
	ResolveCommit(ctx context.Context, workspaceID, repoURL, ref string) (store.CommitInfo, bool, error)
}

// CommitAncestry answers how two commits of a repository relate (w2/m1205):
// github.Service's DeployCommitSource satisfies it. nil on the Service ⇒ a
// checksPass service orders rival commits by the branch tip alone.
type CommitAncestry interface {
	// CommitContains reports whether commit is ancestor or has it in its
	// history, both named by SHA, in workspaceID's view of repoURL. A non-nil
	// error means it cannot say: no connection, a commit the host does not
	// show, a rate limit or a timeout.
	CommitContains(ctx context.Context, workspaceID, repoURL, commit, ancestor string) (bool, error)
}

// resolveDeployCommit resolves repo@ref for a deploy row this package is
// about to open — best-effort by design (w9/001): a missing resolver, an
// image-backed app, or any resolution failure returns the zero CommitInfo
// and the deploy proceeds without commit metadata (omitted, not faked). ref
// defaults to "main", the operator's own Branch fallback (app_controller.go).
func (s *Service) resolveDeployCommit(ctx context.Context, workspaceID, repo, ref string) store.CommitInfo {
	if s.Commits == nil || repo == "" {
		return store.CommitInfo{}
	}
	if ref == "" {
		ref = appv1alpha1.DefaultBranch
	}
	commit, ok, err := s.Commits.ResolveCommit(ctx, workspaceID, repo, ref)
	if err != nil || !ok {
		return store.CommitInfo{}
	}
	return commit
}
