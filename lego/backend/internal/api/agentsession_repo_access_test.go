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

package api

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w9-routine/175: a server with a GitHub App asks the workspace's connections
// about a session's repository, at its create and after its clone failed.
// Without the wiring both would silently accept every repository.
func TestServerAsksTheWorkspacesConnectionsAboutASessionsRepository(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{
		GitHubClient: callbackGitHubClient{},
		GitHubStore: &callbackGitHubStore{connections: map[string]store.GitConnection{
			"tea-a": {WorkspaceID: "tea-a", InstallationID: 7, AccountLogin: "octo"},
		}},
	})
	for name, access := range map[string]agentsessions.RepoAccess{
		"the create":       srv.AgentSessions.Repos,
		"the failed clone": srv.AgentSessionCompleter.Repos,
	} {
		if access == nil {
			t.Fatalf("%s asks nobody", name)
		}
		for repo, want := range map[string]bool{"octo/api": true, "elsewhere/api": false} {
			if got, err := access.Reaches(context.Background(), "tea-a", repo); err != nil || got != want {
				t.Errorf("%s: Reaches(%s) = %v, %v; want %v", name, repo, got, err, want)
			}
		}
	}

	// A server with no GitHub App has nobody to ask, and a nil interface says so.
	bare := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	if bare.AgentSessions.Repos != nil || bare.AgentSessionCompleter.Repos != nil {
		t.Error("a server with no GitHub App still asks about repositories")
	}
}
