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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// fileMissingFetcher is a repository whose branch resolves and whose Blueprint
// file GitHub answers 404 for, at any commit.
func fileMissingFetcher() *pinnedRepoFetcher {
	return &pinnedRepoFetcher{branch: "main", path: "elsewhere.yaml"}
}

// blueprintSyncHistoryText is Blueprint bpID's sync history as surface answers
// it.
func blueprintSyncHistoryText(t *testing.T, svc *Service, ctx context.Context, surface, bpID string) string {
	t.Helper()
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+bpID+"/syncs", nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST history = %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	case "GraphQL":
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, VariableValues: map[string]any{"id": bpID},
			RequestString: `query($id:String!) { blueprintSyncs(id:$id) { commitId state errorMessage } }`})
		if len(out.Errors) != 0 {
			t.Fatalf("GraphQL history = %v", out.Errors)
		}
		raw, err := json.Marshal(out.Data)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	default:
		res, err := blueprintMCPSession(t, svc, ctx).CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: map[string]any{"id": bpID}})
		if err != nil || res.IsError {
			t.Fatalf("MCP history = %s", mcpAppsCallText(res, err))
		}
		return mcpResultText(res)
	}
}

// w34-routine/575: a sync pinned to a commit read "not found on the branch",
// where the file may well be. GitHub answers the same 404 for a repository it
// does not show, so a pinned sync of one bex lost access to names the
// repository, as an unpinned sync's branch lookup does.
func TestSyncBlueprintSaysWhereTheFileIsMissing(t *testing.T) {
	const (
		onBranch = "The Blueprint file was not found on the branch."
		atCommit = "The Blueprint file was not found at the pinned commit."
	)
	notVisible := fmt.Errorf("%w: repository is not accessible", core.ErrBadRequest)
	pinned := map[string]any{"commitId": reviewedCommitA, "path": CanonicalBlueprintFilename}
	for _, tc := range []struct {
		name        string
		args        map[string]any
		validateErr error
		reason      BlueprintPreviewReason
		want        string
	}{
		{name: "pinned", args: pinned, reason: BlueprintFetchFileNotFound, want: atCommit},
		{name: "unpinned", reason: BlueprintFetchFileNotFound, want: onBranch},
		{name: "pinned, repository not visible", args: pinned, validateErr: notVisible,
			reason: BlueprintFetchRepoNotFound, want: "Repository not found, or bex's GitHub app cannot access it."},
	} {
		for _, surface := range blueprintSurfaceNames {
			t.Run(tc.name+", "+surface, func(t *testing.T) {
				svc, fs, ctx := movedBranchBlueprint()
				svc.GitFetcher = fileMissingFetcher()
				svc.GitHub = &fakeCloneTokens{defaultBranch: "main", validateErr: tc.validateErr}
				if got := syncSurfaces.call(t, svc, ctx, surface, "blp-1", tc.args); !strings.Contains(got, tc.want) {
					t.Errorf("sync = %q, want %q", got, tc.want)
				}
				if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].FailureReason != string(tc.reason) {
					t.Fatalf("recorded %+v, want one run failed for %s", fs.insertedSyncs, tc.reason)
				}
				// The fake's own run id is not one REST answers.
				fs.insertedSyncs[0].ID = ids.New(ids.BlueprintSync)
				fs.syncsToReturn = fs.insertedSyncs
				if got, want := blueprintSyncHistoryText(t, svc, ctx, surface, "blp-1"), string(tc.reason)+": "+tc.want; !strings.Contains(got, want) {
					t.Errorf("history = %s, want %q", got, want)
				}
			})
		}
	}
}

// An approval reads the file at the commit its plan was made from, so it
// answers for that commit too.
func TestApproveBlueprintSaysTheFileIsMissingAtThePlannedCommit(t *testing.T) {
	svc, ctx, bpID, _ := blueprintWithAWaitingPlan(t)
	svc.GitFetcher = fileMissingFetcher()
	_, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", "", nil)
	if err == nil || coded(t, err) != string(BlueprintFetchFileNotFound) || err.Error() != "The Blueprint file was not found at the pinned commit." {
		t.Errorf("approve = %v, want the file missing at the pinned commit", err)
	}
}

// A rate limit met while asking whether bex can see the repository is what the
// pinned sync answers, with the time to retry after.
func TestPinnedSyncKeepsTheRepositoryLookupsRetryAfter(t *testing.T) {
	svc, _, ctx := movedBranchBlueprint()
	svc.GitFetcher = fileMissingFetcher()
	svc.GitHub = &fakeCloneTokens{validateErr: core.NewUnavailableError(github.CodeGitHubRateLimited,
		"GitHub is rate-limiting bex right now.", map[string]any{"retryAfterSeconds": 90})}
	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", &ReviewedBlueprintSource{Path: CanonicalBlueprintFilename, CommitID: reviewedCommitA})
	if code := coded(t, err); code != string(BlueprintFetchRateLimited) {
		t.Fatalf("sync = %v, want %s", err, BlueprintFetchRateLimited)
	}
	var refusal *core.CodedError
	if errors.As(err, &refusal); refusal.Params["retryAfterSeconds"] != 90 {
		t.Errorf("params = %v, want the lookup's retryAfterSeconds", refusal.Params)
	}
}
