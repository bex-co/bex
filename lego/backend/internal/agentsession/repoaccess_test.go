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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type readMinter struct {
	err    error
	minted []string
}

func (m *readMinter) MintRepositoryReadToken(_ context.Context, installationID int64, repository string) (github.InstallationToken, error) {
	m.minted = append(m.minted, repository)
	if installationID != 42 {
		return github.InstallationToken{}, errors.New("wrong installation")
	}
	return github.InstallationToken{Token: "t"}, m.err
}

// The answer is the clone credential's own. A repository outside the
// installation and one that does not exist read alike, and what GitHub could
// not say is an error, never a no.
func TestRepoAccessAnswersAsTheCloneWould(t *testing.T) {
	for name, tc := range map[string]struct {
		repo    string
		err     error
		reaches bool
		fails   bool
		mints   int
	}{
		"granted":                         {repo: "Octo/Repo", reaches: true, mints: 1},
		"no connection for the owner":     {repo: "mallory/repo"},
		"not in the grant, or no such":    {repo: "octo/secret", err: &github.APIError{Status: 422}, mints: 1},
		"the installation is gone":        {repo: "octo/repo", err: &github.APIError{Status: 404}, mints: 1},
		"the installation is suspended":   {repo: "octo/repo", err: &github.APIError{Status: 403}, mints: 1},
		"GitHub limits bex":               {repo: "octo/repo", err: &github.APIError{Status: 403, RateLimited: true}, fails: true, mints: 1},
		"GitHub refuses bex's own key":    {repo: "octo/repo", err: &github.APIError{Status: 401}, fails: true, mints: 1},
		"GitHub is down":                  {repo: "octo/repo", err: &github.APIError{Status: 502}, fails: true, mints: 1},
		"GitHub cannot be reached at all": {repo: "octo/repo", err: errors.New("dial tcp"), fails: true, mints: 1},
	} {
		t.Run(name, func(t *testing.T) {
			gh := &readMinter{err: tc.err}
			access := RepoAccess{GitHub: gh, Connections: fakeConnections{row: store.GitConnection{AccountLogin: "Octo", InstallationID: 42}}}
			reaches, err := access.Reaches(context.Background(), "tea-a", tc.repo)
			if reaches != tc.reaches || (err != nil) != tc.fails || len(gh.minted) != tc.mints {
				t.Fatalf("reaches = %v, %v after minting %v; want %v, error %v after %d", reaches, err, gh.minted, tc.reaches, tc.fails, tc.mints)
			}
			// A token narrowed to one repository names it without its owner.
			if tc.reaches && gh.minted[0] != "repo" {
				t.Fatalf("minted for %q", gh.minted[0])
			}
		})
	}
}
