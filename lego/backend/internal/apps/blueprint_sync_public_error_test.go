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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// pgxLeak is an internal failure as the store returns it: its text names a
// constraint and the database's address, which no caller may read.
var pgxLeak = errors.New(`ERROR: duplicate key value violates unique constraint "apps_tenant_name_key" (SQLSTATE 23505) on 10.96.4.2:5432`)

// w34-routine/330: sync history, read by every Viewer of the Blueprint,
// keeps what REST, GraphQL and MCP answer for a failure: a public refusal's
// message, and "internal error" (or the timeout sentence) for anything else.
func TestSyncHistoryRecordsWhatTheAPIAnswers(t *testing.T) {
	repo := "https://github.com/acme/app"
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"a store error", pgxLeak, "internal error"},
		{"a wrapped Kubernetes error", fmt.Errorf("create service api: %w", errors.New(`Post "https://10.96.0.1:443/apis": connection refused`)), "internal error"},
		{"a deadline", fmt.Errorf("apply: %w", context.DeadlineExceeded), core.RequestTimedOutMessage},
		{"a coded refusal", core.NewPlanLimitError("service quota reached", store.PlanHobby, 1), "service quota reached"},
		{"a bad request", fmt.Errorf("%w: runtime rocket is not supported", core.ErrBadRequest), "bad request: runtime rocket is not supported"},
		{"a busy sync", errBlueprintSyncBusy("another sync is already running for this blueprint; retry after it settles"), "another sync is already running for this blueprint; retry after it settles"},
		// A fetch failure's history line is its reason and the sentence a
		// create answers, built from the caller's own inputs (w2/m97).
		{"a fetch failure", blueprintFetchFailure(blueprintCreateFetchError(github.ErrBranchNotFound, repo)), `branch_not_found: The branch does not exist in this repository.`},
		{"an unreachable host", blueprintFetchFailure(blueprintCreateFetchError(pgxLeak, repo)), string(BlueprintFetchUnavailable) + ": " + blueprintWordingFor(repo).unreachable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := errMsgPtr(tc.err); got == nil || *got != tc.want {
				t.Fatalf("errMsgPtr = %v, want %q", got, tc.want)
			}
		})
	}
	if errMsgPtr(nil) != nil {
		t.Fatal("a success recorded an error message")
	}
}

// actionStateRecorder keeps the last action states a tracker flushed.
type actionStateRecorder struct{ states []BlueprintSyncActionState }

func (r *actionStateRecorder) RecordBlueprintSyncActionStates(_ context.Context, _ string, raw json.RawMessage) error {
	return json.Unmarshal(raw, &r.states)
}

// Each action's reason follows the same rule as the sync's: an action that a
// Kubernetes error failed, and one still running when an internal error ended
// the apply, read "internal error"; a refusal keeps its message.
func TestSyncActionReasonsRecordWhatTheAPIAnswers(t *testing.T) {
	ctx := context.Background()
	rec := &actionStateRecorder{}
	svc := &Service{Blueprints: struct {
		BlueprintStore
		blueprintSyncActionStateRecorder
	}{nil, rec}}
	tracker := svc.newBlueprintSyncActionTracker("bsr-1", []BlueprintPlanAction{
		{Operation: BlueprintPlanCreate, Kind: BlueprintResourceService, Name: "api"},
		{Operation: BlueprintPlanCreate, Kind: BlueprintResourceService, Name: "web"},
		{Operation: BlueprintPlanCreate, Kind: BlueprintResourceEnvironment, Name: "staging", SourcePath: "#/projects/0/environments/0"},
		{Operation: BlueprintPlanCreate, Kind: BlueprintResourceService, Name: "jobs"},
	})
	if tracker == nil {
		t.Fatal("no tracker")
	}
	tracker.fail(ctx, BlueprintResourceService, "api", fmt.Errorf("create service api: %w", pgxLeak))
	tracker.fail(ctx, BlueprintResourceService, "web", core.NewPlanLimitError("service quota reached", store.PlanHobby, 1))
	tracker.failEnvironment(ctx, "#/projects/0/environments/0", "staging", pgxLeak)
	tracker.start(ctx, BlueprintResourceService, "jobs")
	tracker.finish(ctx, pgxLeak)
	got, _ := json.Marshal(rec.states)
	want := `[{"state":"error","message":"internal error"},{"state":"error","message":"service quota reached"},{"state":"error","message":"internal error"},{"state":"error","message":"internal error"}]`
	if string(got) != want {
		t.Fatalf("action states = %s\nwant %s", got, want)
	}
	if strings.Contains(string(got), "10.96") {
		t.Fatal("an action's reason names the database")
	}
}

// failedSyncMessage is the error message of the newest failed sync fs holds.
func failedSyncMessage(t *testing.T, fs *fakeBlueprintStore) string {
	t.Helper()
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for i := len(fs.insertedSyncs) - 1; i >= 0; i-- {
		if run := fs.syncs[fs.insertedSyncs[i].ID]; run.State == store.BlueprintSyncStateError && run.ErrorMessage != nil {
			return *run.ErrorMessage
		}
	}
	t.Fatalf("no failed sync among %+v", fs.insertedSyncs)
	return ""
}

// An automatic sync's failure reaches no caller, only the history, so the
// sentences bex writes for it stay readable there: a branch that moved during
// the fetch, and a source it could not reach after it.
func TestAutomaticSyncHistoryKeepsItsOwnSentences(t *testing.T) {
	t.Run("the branch moved", func(t *testing.T) {
		svc, fs, b, git := orderingBlueprintFixture(t)
		intent := claimOrderingIntent(t, fs, b, shaB, "head-advances")
		git.afterFetch = func() { git.headSHA = strings.Repeat("c", 40) }
		(&BlueprintAutoSyncWorker{Svc: svc}).process(context.Background(), intent)
		if got := failedSyncMessage(t, fs); got != "automatic Blueprint source advanced before apply; retry current branch" {
			t.Fatalf("history = %q", got)
		}
	})
	t.Run("the source became unreachable", func(t *testing.T) {
		svc, fs, b, git := orderingBlueprintFixture(t)
		intent := claimOrderingIntent(t, fs, b, shaA, "source-outage")
		git.afterFetch = func() { git.resolveErr = pgxLeak }
		(&BlueprintAutoSyncWorker{Svc: svc}).process(context.Background(), intent)
		if got, want := failedSyncMessage(t, fs), string(BlueprintFetchUnavailable)+": "+blueprintWordingFor(b.Repo).unreachable; got != want {
			t.Fatalf("history = %q, want %q", got, want)
		}
	})
}
