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
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
)

// Render's MCP server (render-mcp-server 1ffa7b3, #317) tells an agent whose
// create failed on repository access to check the branch and file and to
// connect the Git provider. bex's Git access is the workspace's GitHub
// connection, so each of the four create tools names that, and none names
// Git Deployment Credentials.
func assertRepoAccessHint(t *testing.T, label, got string) {
	t.Helper()
	for _, want := range []string{"confirm the repository, branch and file exist", "workspace's GitHub connection", "grant the bex GitHub app access"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s => %q, want it to contain %q", label, got, want)
		}
	}
	// The refusal ends in one period before the hint, whether or not its own
	// text ends in one (w34-routine/557).
	refusal, _, found := strings.Cut(got, " "+mcpRepoAccessHint)
	if !found || !strings.HasSuffix(refusal, ".") || strings.HasSuffix(refusal, "..") {
		t.Errorf("%s => %q, want the refusal to end in one period before the hint", label, got)
	}
	if strings.Contains(got, "Git Deployment Credentials") {
		t.Errorf("%s names Git Deployment Credentials: %q", label, got)
	}
}

func TestMCPServiceCreatesNameTheFixForARepositoryTheWorkspaceCannotRead(t *testing.T) {
	notGranted := fmt.Errorf("%w: %s or as public Git; connect its owner and grant repository access, or use a public repository", core.ErrBadRequest, github.RepoNotGrantedMessage)
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"name": "web", "repo": "https://github.com/acme/private", "runtime": "node", "buildCommand": "", "startCommand": "node index.js"},
		"create_cron_job":    {"name": "cron", "repo": "https://github.com/acme/private", "runtime": "node", "buildCommand": "", "startCommand": "node job.js", "schedule": "* * * * *"},
		"create_static_site": {"name": "site", "repo": "https://github.com/acme/private", "buildCommand": "npm run build"},
	} {
		for name, validateErr := range map[string]error{
			"a repository no connection grants": notGranted,
			"an installation GitHub refused":    core.NewBadRequestError(github.CodeGitHubAccessDenied, "bex's GitHub app is not authorized to read this repository. Re-check the installation and its repository access.", nil),
		} {
			svc, cl := newService(nil)
			svc.GitHub = &fakeCloneTokens{validateErr: validateErr}
			res := callMCPTool(t, svc, tool, args)
			got := mcpResultText(res)
			if !res.IsError || !strings.Contains(got, validateErr.Error()) {
				t.Fatalf("%s, %s => %q (error %v), want its own refusal first", tool, name, got, res.IsError)
			}
			assertRepoAccessHint(t, tool+", "+name, got)
			if n := countApps(t, cl); n != 0 {
				t.Errorf("%s, %s created %d services", tool, name, n)
			}
		}
	}
}

func TestMCPServiceCreateLeavesOtherRefusalsWithoutTheHint(t *testing.T) {
	svc, _ := newService(nil)
	svc.GitHub = &fakeCloneTokens{validateErr: core.NewUnavailableError(github.CodeGitHubRateLimited, "GitHub is rate-limiting bex right now. Try again in a few minutes.", nil)}
	res := callMCPTool(t, svc, "create_static_site", map[string]any{"name": "site", "repo": "https://github.com/acme/site", "buildCommand": "npm run build"})
	if got := mcpResultText(res); !res.IsError || strings.Contains(got, "GitHub connection") {
		t.Errorf("a rate limit => %q (error %v), want its refusal with no access hint", got, res.IsError)
	}
}

func TestMCPCreateBlueprintNamesTheFixForARepositoryBranchOrFileItCannotRead(t *testing.T) {
	for name, fetchErr := range map[string]error{
		"repository": fmt.Errorf("%w: %w", github.ErrRepoNotFoundOrNoAccess, &github.APIError{Status: 404}),
		"branch":     fmt.Errorf("%w: %w", github.ErrBranchNotFound, &github.APIError{Status: 404}),
		"file":       &github.APIError{Status: 404},
		"URL":        github.ErrNotOwnerRepoURL,
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, ctx := newOnboardingService(t, onboardingManifest)
			svc.GitFetcher = fakeBlueprintFetcher{err: fetchErr}
			srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			svc.RegisterMCP(srv)
			serverT, clientT := mcp.NewInMemoryTransports()
			if _, err := srv.Connect(ctx, serverT, nil); err != nil {
				t.Fatal(err)
			}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cs.Close()
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_blueprint", Arguments: map[string]any{"repoUrl": "https://github.com/acme/app", "branch": "main"}})
			got := mcpAppsCallText(res, err)
			if err != nil || !res.IsError {
				t.Fatalf("create_blueprint with a %s it cannot read => %q", name, got)
			}
			assertRepoAccessHint(t, "create_blueprint, "+name, got)
		})
	}
}
