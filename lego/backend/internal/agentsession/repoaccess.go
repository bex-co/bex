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

package agentsession

import (
	"context"
	"errors"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// RepoAccess answers whether a workspace's GitHub connections reach a
// repository. It takes the two steps a session's clone takes for its
// credential (Minter.installationToken): the workspace's connection for the
// repository's owner, then a token GitHub narrows to that one repository. It
// asks for read access alone, because GitHub refuses a permission the
// installation lacks with the same 422 as a repository it was not given.
//
// Reading the repository instead would answer wrongly: any installation's
// token reads every public repository, also one it cannot mint a clone
// credential for.
type RepoAccess struct {
	GitHub interface {
		MintRepositoryReadToken(ctx context.Context, installationID int64, repository string) (github.InstallationToken, error)
	}
	Connections ConnectionStore
}

// Reaches is false when no connection of workspaceID serves repository,
// whether or not it exists; an error is no answer.
func (a RepoAccess) Reaches(ctx context.Context, workspaceID, repository string) (bool, error) {
	connection, _, name, err := ownerConnection(ctx, a.Connections, workspaceID, repository)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = a.GitHub.MintRepositoryReadToken(ctx, connection.InstallationID, name)
	if github.RepositoryRefused(err) {
		return false, nil
	}
	return err == nil, err
}
