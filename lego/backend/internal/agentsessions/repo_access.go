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

package agentsessions

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A session works only in a repository its workspace has connected, as
// Devin's do. Every create and every automation save asks before it persists
// anything (requireRepoConnected), so REST, GraphQL, MCP, the CLI and the
// dashboard answer alike. A connection removed later fails the clone instead,
// and the Completer asks the same question to say why (cloneFailure).

const (
	// CodeRepoNotConnected refuses a create or an automation whose repository
	// the workspace's GitHub connections do not reach, and is the
	// failureReasonCode of a session whose clone failed because they no longer
	// do.
	CodeRepoNotConnected = "AGENT_SESSION_REPO_NOT_CONNECTED"
	// FailureCodeCloneFailed is the failureReasonCode of a turn whose checkout
	// failed for any other reason. The driver names it
	// (lego/agent-image/driver/src/git-setup.ts).
	FailureCodeCloneFailed = "AGENT_SESSION_CLONE_FAILED"
)

// The words are the same for a repository that is not connected and for one
// that does not exist, so nobody learns from them whether a private repository
// exists.
const (
	repoNotConnectedMessage = "repo is not a repository this workspace has connected; connect its GitHub account, or give the bex GitHub App access to it, in the dashboard under Account Settings → Integrations. For a public repository you can also leave repo out and ask the agent to clone it"
	repoLostReason          = "bex could not clone this session's repository: the workspace's GitHub connections do not reach it any more. Connect it again in the dashboard under Account Settings → Integrations, then try again."
	// cloneFailedReason stands in for the raw text of a driver that reports no
	// code.
	cloneFailedReason = "bex could not clone this session's repository; retry the session, or wait for the next run if an automation started it."
)

// rawGitFailure starts the error of a driver older than FailureCodeCloneFailed:
// the whole command line, the address of the session's Git proxy in it. The
// disk kept from a stopped turn boots the driver it was saved with.
const rawGitFailure = "Command failed: git "

// repoCheckTimeout bounds the question, which a person waits for on a create,
// the serial Completer on a failure, and each automation run: a tick's worth
// of them must stay well inside automationLease while GitHub hangs.
const repoCheckTimeout = 3 * time.Second

// RepoAccess answers whether a workspace's GitHub connections reach a
// repository; agentsession.RepoAccess is the one there is.
type RepoAccess interface {
	Reaches(ctx context.Context, workspaceID, repository string) (bool, error)
}

// repoUnreachable reports that GitHub or the workspace's connections said no.
// With no access source (no GitHub App) or no answer it is false: a GitHub
// outage must not strand a create, and the clone retries for itself.
func repoUnreachable(ctx context.Context, access RepoAccess, workspaceID, repo string) bool {
	if access == nil || repo == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, repoCheckTimeout)
	defer cancel()
	reaches, err := access.Reaches(ctx, workspaceID, repo)
	if err != nil {
		log.Printf("agent-session: repository access unknown (workspace=%s): %v", workspaceID, err)
		return false
	}
	return !reaches
}

// requireRepoConnected refuses a repository the workspace's connections do not
// reach. The refusal names the field and not its value (ADR006).
func (s *Service) requireRepoConnected(ctx context.Context, workspaceID, repo string) error {
	if repoUnreachable(ctx, s.Repos, workspaceID, repo) {
		return core.NewBadRequestError(CodeRepoNotConnected, repoNotConnectedMessage, map[string]any{"field": "repo"})
	}
	return nil
}

// cloneFailure is the reason and code of a turn whose checkout failed, and
// whether it is one. The driver's sentence stands, unless the workspace lost
// the repository or the driver sent git's raw text.
func (c *Completer) cloneFailure(ctx context.Context, record store.AgentSession, report statusReport) (reason, code string, ok bool) {
	raw := report.Code == "" && strings.HasPrefix(report.Error, rawGitFailure)
	switch {
	case record.Repo == "" || report.Code != FailureCodeCloneFailed && !raw:
		return "", "", false
	case repoUnreachable(ctx, c.Repos, record.WorkspaceID, record.Repo):
		return repoLostReason, CodeRepoNotConnected, true
	case raw || strings.TrimSpace(report.Error) == "":
		return cloneFailedReason, FailureCodeCloneFailed, true
	}
	return strings.TrimSpace(report.Error), FailureCodeCloneFailed, true
}
