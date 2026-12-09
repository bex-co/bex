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

package github

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// maxBranchesNamed caps the names one BranchesNamed read answers. Render's
// dashboard asks about at most 20: the prefixes of a …/tree/<ref> link's
// first 20 segments.
const maxBranchesNamed = 20

// BranchesNamed answers which of names are branches of repoURL, each in the
// repository's own spelling: Render's GitRepo.branchesNamed(names) (w2/m863).
// Render's dashboard asks it before it saves a typed branch, with the name and
// its lower-case, upper-case and capitalized spellings (gitRepoBranchesNamed),
// and to read a pasted …/tree/<ref> link, with the ref's prefixes
// (gitRepoRefBranches). Developer and up, like ListBranches.
//
// One read of the repository's Git advertisement, the request a clone's
// discovery makes, answers every name: through the workspace's connection for
// the repository's GitHub account, else anonymously. When a GitHub
// advertisement is past its size bound, a connected repository is asked branch
// by branch instead.
//
// readable=false: bex cannot read the repository's branches, so a form keeps
// the typed name as before. That is a repository GitHub does not show bex, a
// URL that names no Git repository, a public GitHub advertisement past its
// bound, and any answer from another host but a readable advertisement: an
// outage at someone else's Git host never holds a save, as it never refuses
// a create (publicGitDefaultBranch). A non-nil error is a GitHub read that
// gave no answer and may answer when tried again.
func (s *Service) BranchesNamed(ctx context.Context, ownerID, repoURL string, names []string) (found []string, readable bool, err error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, repoReadRelation); err != nil {
		return nil, false, err
	}
	if len(names) > maxBranchesNamed {
		return nil, false, fmt.Errorf("%w: names: at most %d", core.ErrBadRequest, maxBranchesNamed)
	}
	if owner, repo, ok := githubOwnerRepo(repoURL); ok {
		return s.githubBranchesNamed(ctx, owner, repo, names)
	}
	endpoint, ok := publicGitAdvertisementURL(repoURL)
	if !ok {
		return nil, false, nil
	}
	branches, err := advertisedBranches(s.getPublicGitAdvertisement(ctx, endpoint))
	if err != nil {
		return nil, false, nil
	}
	return branchesAmong(branches, names), true, nil
}

// githubBranchesNamed is BranchesNamed for a github.com repository.
func (s *Service) githubBranchesNamed(ctx context.Context, owner, repo string, names []string) ([]string, bool, error) {
	token := ""
	if s.configured() {
		var err error
		if token, err = s.connectionToken(ctx, s.WorkspaceOrDefault(ctx), owner); err != nil {
			// A connection that cannot mint still leaves a public
			// repository readable.
			log.Printf("github: branches of %s/%s are read anonymously: %v", owner, repo, err)
			token = ""
		}
	}
	var branches []string
	var err error
	if token == "" {
		branches, err = advertisedBranches(s.getPublicGitAdvertisement(ctx, githubPublicAdvertisementURL(owner, repo)))
	} else {
		branches, err = s.GitHub.AdvertisedBranches(ctx, token, owner, repo)
	}
	switch {
	case err == nil:
		return branchesAmong(branches, names), true, nil
	case errors.Is(err, ErrRepoNotFoundOrNoAccess):
		return nil, false, nil
	case errors.Is(err, errAdvertisementTooLarge) && token != "":
		return s.branchesNamedByAPI(ctx, token, owner, repo, names)
	case errors.Is(err, errAdvertisementTooLarge):
		// Asking anonymously branch by branch would spend GitHub's 60
		// requests an hour per IP, which every workspace shares (w6/185).
		return nil, false, nil
	}
	return nil, false, classifyRepoCheckError(err, token != "")
}

// branchesNamedByAPI asks GitHub's branch info endpoint for each name, the
// connected repository's way past an advertisement's bound.
func (s *Service) branchesNamedByAPI(ctx context.Context, token, owner, repo string, names []string) ([]string, bool, error) {
	found := []string{}
	for _, name := range uniqueBranchNames(names) {
		branch, err := s.GitHub.GetBranch(ctx, token, owner, repo, name)
		if err == nil {
			if !slices.Contains(found, branch) {
				found = append(found, branch)
			}
			continue
		}
		switch err = classifyBlueprintCommitLookup(err); {
		case errors.Is(err, ErrBranchNotFound):
		case errors.Is(err, ErrRepoNotFoundOrNoAccess):
			return nil, false, nil
		default:
			return nil, false, classifyRepoCheckError(err, true)
		}
	}
	return found, true, nil
}

// branchesAmong is the names that are branches, each once, in the order asked.
func branchesAmong(branches, names []string) []string {
	have := make(map[string]bool, len(branches))
	for _, branch := range branches {
		have[branch] = true
	}
	found := []string{}
	for _, name := range uniqueBranchNames(names) {
		if have[name] {
			found = append(found, name)
		}
	}
	return found
}

// uniqueBranchNames is names without repeats or any name Git refuses for a
// ref, which no repository can have as a branch.
func uniqueBranchNames(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if len(name) <= 1024 && core.ValidGitRefName(name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
