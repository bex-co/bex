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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprintSurfaces calls one Blueprint verb on REST, GraphQL or MCP with args
// as they are: a blank one, a null one and one left out stay apart. It answers
// the refusal, or "" for a call that went through. (MCP's input schemas refuse
// a null, so the tests send none there.)
type blueprintSurfaces struct {
	path, mutation, tool, idArg string // the verb's name on each surface, and MCP's id argument
}

var (
	approveSurfaces = blueprintSurfaces{path: "approve", mutation: "approveBlueprint", tool: "approve_blueprint", idArg: "blueprintId"}
	syncSurfaces    = blueprintSurfaces{path: "sync", mutation: "syncBlueprint", tool: "sync_blueprint", idArg: "id"}
)

var blueprintSurfaceNames = []string{"REST", "GraphQL", "MCP"}

func (v blueprintSurfaces) call(t *testing.T, svc *Service, ctx context.Context, surface, bpID string, args map[string]any) string {
	t.Helper()
	switch surface {
	case "REST":
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		body, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/"+bpID+"/"+v.path, strings.NewReader(string(body))).WithContext(ctx))
		if rec.Code == http.StatusOK {
			return ""
		}
		return fmt.Sprintf("%d %s", rec.Code, rec.Body)
	case "GraphQL":
		declared, passed := "$id:String!", "id:$id"
		for name := range args {
			declared, passed = declared+", $"+name+":String", passed+", "+name+":$"+name
		}
		variables := maps.Clone(args)
		if variables == nil {
			variables = map[string]any{}
		}
		variables["id"] = bpID
		out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx, VariableValues: variables,
			RequestString: fmt.Sprintf("mutation(%s) { %s(%s) { __typename } }", declared, v.mutation, passed)})
		if len(out.Errors) == 0 {
			return ""
		}
		return out.Errors[0].Message
	default:
		sent := map[string]any{v.idArg: bpID}
		maps.Copy(sent, args)
		res, err := blueprintMCPSession(t, svc, ctx).CallTool(ctx, &mcp.CallToolParams{Name: v.tool, Arguments: sent})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			return ""
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
}

// w34-routine/572: an agent whose variable is empty sends syncId "". Read as
// left out, it approved whichever plan was newest, which nobody reviewed.
func TestApproveBlueprintRefusesABlankSyncID(t *testing.T) {
	svc, ctx, bpID, waiting := blueprintWithAWaitingPlan(t)
	sink := &captureAuditSink{}
	svc.Audit = sink
	for _, surface := range blueprintSurfaceNames {
		for _, blank := range []string{"", "   "} {
			got := approveSurfaces.call(t, svc, ctx, surface, bpID, map[string]any{"syncId": blank})
			if !strings.Contains(got, "syncId must name the plan that was reviewed; leave it out to approve the newest plan") {
				t.Errorf("%s approve with syncId %q = %q, want a refusal naming syncId", surface, blank, got)
			}
		}
	}
	if len(sink.events) != 0 {
		t.Errorf("refused approvals recorded %+v, want no audit row", sink.events)
	}
	// The plan still waits and its service was not created; approving with no
	// syncId applies it, as before.
	assertApprovesTheWaitingPlan(t, ctx, svc, bpID, waiting)
}

// Without the argument, or with REST's and GraphQL's null, the newest plan is
// approved on every surface.
func TestApproveBlueprintWithNoSyncIDApprovesTheNewestPlan(t *testing.T) {
	for _, surface := range blueprintSurfaceNames {
		for name, args := range map[string]map[string]any{"left out": {}, "null": {"syncId": nil}} {
			if surface == "MCP" && name == "null" {
				continue
			}
			svc, ctx, bpID, waiting := blueprintWithAWaitingPlan(t)
			if got := approveSurfaces.call(t, svc, ctx, surface, bpID, args); got != "" {
				t.Errorf("%s approve with syncId %s refused: %s", surface, name, got)
				continue
			}
			run := svc.Blueprints.(*fakeBlueprintStore).syncs[ids.BlueprintSyncStorageID(waiting.Sync.ID)]
			if run.State != store.BlueprintSyncStateSuccess {
				t.Errorf("%s approve with syncId %s left the plan %s, want it applied", surface, name, run.State)
			}
		}
	}
}

// movedBranchBlueprint is a Blueprint whose branch moved from reviewedCommitA
// to movedCommitB since its file was reviewed.
func movedBranchBlueprint() (*Service, *fakeBlueprintStore, context.Context) {
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: manifestAtA,
		Status: "active", Name: "app",
	})
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"user-a": "tea-a"}},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
		GitFetcher: &advancingBlueprintFetcher{headSHA: movedCommitB, byCommit: map[string]string{
			reviewedCommitA: manifestAtA, movedCommitB: manifestAtB,
		}},
	}
	return svc, fs, core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
}

// w34-routine/572: a blank commitId, path, repo or bexYaml applied the
// branch's newest commit, as if the caller had pinned nothing.
func TestSyncBlueprintRefusesABlankSourceArgument(t *testing.T) {
	svc, fs, ctx := movedBranchBlueprint()
	sink := &captureAuditSink{}
	svc.Audit = sink
	for _, tc := range []struct {
		field, want string
		with        map[string]any // the call's other arguments
	}{
		{field: "commitId", want: "commitId must name the commit that was reviewed"},
		{field: "commitId", want: "commitId must name the commit that was reviewed", with: map[string]any{"path": CanonicalBlueprintFilename}},
		{field: "commitId", want: "commitId must name the commit that was reviewed", with: map[string]any{"bexYaml": manifestAtB}},
		{field: "path", want: "path must name the Blueprint file that was reviewed"},
		{field: "path", want: "path must name the Blueprint file that was reviewed", with: map[string]any{"commitId": reviewedCommitA}},
		{field: "repo", want: "repo must name the repository that was reviewed"},
		{field: "repo", want: "repo must name the repository that was reviewed", with: map[string]any{"commitId": reviewedCommitA, "path": CanonicalBlueprintFilename}},
		{field: "bexYaml", want: "bexYaml must hold the Blueprint file to apply"},
		{field: "bexYaml", want: "bexYaml must hold the Blueprint file to apply", with: map[string]any{"commitId": reviewedCommitA, "path": CanonicalBlueprintFilename}},
	} {
		for _, surface := range blueprintSurfaceNames {
			for _, blank := range []string{"", "   "} {
				args := map[string]any{tc.field: blank}
				maps.Copy(args, tc.with)
				if got := syncSurfaces.call(t, svc, ctx, surface, "blp-1", args); !strings.Contains(got, tc.want) {
					t.Errorf("%s sync with %v = %q, want a refusal containing %q", surface, args, got, tc.want)
				}
			}
		}
	}
	if len(fs.insertedSyncs) != 0 {
		t.Errorf("refused syncs recorded %+v, want none", fs.insertedSyncs)
	}
	for _, name := range []string{"whoami-a", "whoami-b"} {
		if _, live := liveAndDeleting(t, svc.Client, name); len(live) != 0 {
			t.Errorf("a refused sync created %s", name)
		}
	}
	if len(sink.events) != 0 {
		t.Errorf("refused syncs recorded %+v, want no audit row", sink.events)
	}
}

// Without the arguments, or with them null, a sync takes the branch's newest
// commit on every surface.
func TestSyncBlueprintWithNoSourceArgumentSyncsTheNewestCommit(t *testing.T) {
	none := map[string]any{"commitId": nil, "path": nil, "repo": nil, "bexYaml": nil}
	for _, surface := range blueprintSurfaceNames {
		for name, args := range map[string]map[string]any{"left out": {}, "null": none} {
			if surface == "MCP" && name == "null" {
				continue
			}
			svc, fs, ctx := movedBranchBlueprint()
			if got := syncSurfaces.call(t, svc, ctx, surface, "blp-1", args); got != "" {
				t.Errorf("%s sync with its source %s refused: %s", surface, name, got)
				continue
			}
			if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].CommitID != movedCommitB {
				t.Errorf("%s sync with its source %s recorded %+v, want one of %s", surface, name, fs.insertedSyncs, movedCommitB)
			}
		}
	}
}
