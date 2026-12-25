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
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blankCreates are the creates that take a repository, branch or project a
// caller may leave out, each beside the others it needs. op is a GraphQL
// mutation, a REST route or an MCP tool, and with sets the argument.
var blankCreates = []struct {
	op, argument, refusal string
	args                  map[string]any
	with                  func(args map[string]any, value string)
	// madeOn is the branch the resource tracks without the argument.
	madeOn string
}{
	{op: "GraphQL createService", argument: "branch", madeOn: "trunk",
		refusal: "branch must name the branch to deploy; leave it out to deploy the repository's default branch",
		args:    map[string]any{"name": "web", "type": "web_service", "repo": "https://github.com/acme/app", "runtime": "node", "buildCommand": "", "startCommand": "node ."}},
	{op: "GraphQL createBuildSource", argument: "projectId", madeOn: "trunk", refusal: blankBuildSourceProject,
		args: map[string]any{"ownerId": "tea-a", "name": "Mono", "git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "node"}}},
	{op: "GraphQL createBuildSource", argument: "git.branch", madeOn: "trunk", refusal: blankBuildSourceBranch, with: setGitBranch,
		args: map[string]any{"ownerId": "tea-a", "name": "Mono", "git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "node"}}},
	{op: "create_build_source", argument: "projectId", madeOn: "trunk", refusal: blankBuildSourceProject,
		args: map[string]any{"name": "Mono", "git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "node"}}},
	{op: "create_build_source", argument: "git.branch", madeOn: "trunk", refusal: blankBuildSourceBranch, with: setGitBranch,
		args: map[string]any{"name": "Mono", "git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "node"}}},
	{op: "POST /v1/blueprints/deploy", argument: "repo", madeOn: "release", args: map[string]any{"bexYaml": blankCreateManifest},
		refusal: "repo must name the repository to deploy; leave it out to deploy the one in bexYaml"},
	{op: "POST /v1/blueprints/deploy", argument: "branch", madeOn: "release", args: map[string]any{"bexYaml": blankCreateManifest},
		refusal: "branch must name the branch to deploy; leave it out to deploy the one in bexYaml"},
	{op: "deploy", argument: "repo", madeOn: "release", args: map[string]any{"bexYaml": blankCreateManifest},
		refusal: "repo must name the repository to deploy; leave it out to deploy the one in bexYaml"},
	{op: "deploy", argument: "branch", madeOn: "release", args: map[string]any{"bexYaml": blankCreateManifest},
		refusal: "branch must name the branch to deploy; leave it out to deploy the one in bexYaml"},
}

const (
	blankBuildSourceProject = "projectId must name the project to scope the build source to; leave it out to scope it to none"
	blankBuildSourceBranch  = "git.branch must name the branch to build; leave it out to build the repository's default branch"
	blankCreateManifest     = `services:
  - type: web
    name: web
    runtime: node
    repo: https://github.com/acme/app
    branch: release
    buildCommand: npm ci
    startCommand: node .
`
)

func setGitBranch(args map[string]any, branch string) {
	git := maps.Clone(args["git"].(map[string]any))
	git["branch"] = branch
	args["git"] = git
}

// blankCreateHarness sends a create and lists what the workspace holds, on a
// server whose repositories have the default branch trunk.
func blankCreateHarness(t *testing.T) (send func(op string, args map[string]any) string, made func() []appv1alpha1.App) {
	t.Helper()
	svc, _, ctx := newBuildSourceService(t)
	svc.GitHub = &fakeCloneTokens{defaultBranch: "trunk"}
	session := listAuthzMCPSession(t, ctx, svc)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	send = func(op string, args map[string]any) string {
		t.Helper()
		if mutation, ok := strings.CutPrefix(op, "GraphQL "); ok {
			if _, err := svc.GraphQLMutation()[mutation].Resolve(graphql.ResolveParams{Context: ctx, Args: args}); err != nil {
				return err.Error()
			}
			return ""
		}
		if method, path, ok := strings.Cut(op, " "); ok {
			body, _ := json.Marshal(args)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(body)).WithContext(ctx))
			if rec.Code != http.StatusOK {
				return rec.Body.String()
			}
			return ""
		}
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: op, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			return ""
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	made = func() []appv1alpha1.App {
		t.Helper()
		var list appv1alpha1.AppList
		if err := svc.Client.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
	return send, made
}

// w34-routine/622: a caller whose variable is empty sends "". Read as left
// out, the create took the default branch, the Blueprint's repository or no
// project, and was answered as done.
func TestCreatesRefuseABlankRepositoryBranchOrProject(t *testing.T) {
	for _, tc := range blankCreates {
		t.Run(tc.op+"/"+tc.argument, func(t *testing.T) {
			send, made := blankCreateHarness(t)
			for _, blank := range []string{"", "   "} {
				args := maps.Clone(tc.args)
				if tc.with != nil {
					tc.with(args, blank)
				} else {
					args[tc.argument] = blank
				}
				if got := send(tc.op, args); !strings.Contains(got, tc.refusal) {
					t.Errorf("%s %q = %q, want %s", tc.argument, blank, got, tc.refusal)
				}
			}
			if got := made(); len(got) != 0 {
				t.Errorf("a refused create left %d resources", len(got))
			}
			if got := send(tc.op, tc.args); got != "" {
				t.Fatalf("without %s: %s", tc.argument, got)
			}
			if got := made(); len(got) != 1 || got[0].Spec.Branch != tc.madeOn {
				t.Errorf("without %s = %+v, want one resource on %s", tc.argument, got, tc.madeOn)
			}
		})
	}
}

// Render's three create tools say of branch "If left empty, this will fall back
// to the default branch of the repository" (render-mcp-server@7466ded
// pkg/service/tools.go), so an empty one is not refused here.
func TestAnEmptyBranchOnRendersCreateToolsIsTheDefaultBranch(t *testing.T) {
	const repo = "https://github.com/acme/app"
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"name": "web", "repo": repo, "runtime": "node", "buildCommand": "", "startCommand": "node ."},
		"create_static_site": {"name": "site", "repo": repo, "buildCommand": ""},
		"create_cron_job":    {"name": "job", "repo": repo, "runtime": "node", "buildCommand": "", "startCommand": "node .", "schedule": "0 * * * *"},
	} {
		t.Run(tool, func(t *testing.T) {
			send, made := blankCreateHarness(t)
			args["branch"] = ""
			if got := send(tool, args); got != "" {
				t.Fatalf("branch \"\" = %s", got)
			}
			if got := made(); len(got) != 1 || got[0].Spec.Branch != "trunk" {
				t.Errorf("branch \"\" made %+v, want one service on trunk", got)
			}
		})
	}
}
