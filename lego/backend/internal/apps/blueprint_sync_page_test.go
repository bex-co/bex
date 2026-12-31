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
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The dashboard's Syncs lists the plan waiting for approval where its start
// places it among the first page, newest first, and keeps the page at its
// limit, so the next page's cursor (the last row shown) loses no sync
// (w3/m678).
func TestWithWaitingPlanPlacesThePlanByItsStart(t *testing.T) {
	run := func(id, started string) BlueprintSyncView {
		return BlueprintSyncView{ID: id, StartedAt: "2026-11-26T10:" + started + ":00Z"}
	}
	waiting := run("exe-w", "30")
	ids := func(views []BlueprintSyncView) string {
		out := make([]string, len(views))
		for i, v := range views {
			out[i] = v.ID
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct {
		name  string
		views []BlueprintSyncView
		limit int
		want  string
	}{
		{"no history", nil, 20, "exe-w"},
		{"newest of all", []BlueprintSyncView{run("exe-b", "20"), run("exe-a", "10")}, 20, "exe-w exe-b exe-a"},
		{"between two runs", []BlueprintSyncView{run("exe-c", "40"), run("exe-a", "10")}, 20, "exe-c exe-w exe-a"},
		{"older than a short page", []BlueprintSyncView{run("exe-c", "40")}, 20, "exe-c exe-w"},
		{"pushes a full page's oldest to the next", []BlueprintSyncView{run("exe-c", "40"), run("exe-a", "10")}, 2, "exe-c exe-w"},
		{"older than a full page", []BlueprintSyncView{run("exe-d", "50"), run("exe-c", "40")}, 2, "exe-d exe-c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := ids(tc.views)
			if got := ids(withWaitingPlan(tc.views, waiting, tc.limit)); got != tc.want {
				t.Fatalf("got [%s], want [%s]", got, tc.want)
			}
			if ids(tc.views) != before {
				t.Fatal("the history page was modified in place")
			}
		})
	}
}

// A sync's page shows each planned action in the sync's state while it waits,
// runs or has succeeded, and in no state once it failed: bex records a failed
// sync's error, not which action met it. A failed plan's errors are its
// error notices; any other failed sync's is its message. Its plan's warnings are
// listed apart, but for one it then failed on, which is its error.
func TestBlueprintSyncDetailStatesAndErrors(t *testing.T) {
	svc := &Service{}
	b := store.Blueprint{ID: "blp-x"}
	actions := json.RawMessage(`[{"operation":"create","kind":"service","name":"api"},{"operation":"noop","kind":"service","name":"web"}]`)
	msg := "planning failed: runtime rocket is not supported"
	for _, tc := range []struct {
		state, wantState string
		notices          json.RawMessage
		message          *string
		wantErrors       string
		wantWarnings     string
	}{
		{state: store.BlueprintSyncStateCreated, wantState: "created", wantErrors: ""},
		{state: store.BlueprintSyncStateRunning, wantState: "running", wantErrors: ""},
		{state: store.BlueprintSyncStateSuccess, wantState: "success", wantErrors: ""},
		{state: store.BlueprintSyncStateError, wantState: "", message: &msg, wantErrors: msg},
		{state: store.BlueprintSyncStateError, wantState: "", message: &msg,
			notices:    json.RawMessage(`[{"severity":"warning","message":"w"},{"severity":"error","message":"runtime rocket is not supported","line":4}]`),
			wantErrors: "runtime rocket is not supported", wantWarnings: "w"},
		{state: store.BlueprintSyncStateCreated, wantState: "created",
			notices: json.RawMessage(`[{"severity":"warning","message":"w"},{"severity":"warning","message":"jobs is on Free"}]`), wantWarnings: "w|jobs is on Free"},
		{state: store.BlueprintSyncStateError, wantState: "", message: &msg,
			notices: json.RawMessage(`[{"severity":"warning","message":"w"}]`), wantErrors: msg, wantWarnings: "w"},
		{state: store.BlueprintSyncStateError, wantState: "", message: &msg,
			notices:    json.RawMessage(`[{"severity":"warning","message":"w"},{"severity":"warning","message":"jobs is on Free"},{"severity":"error","message":"jobs is on Free"}]`),
			wantErrors: "jobs is on Free", wantWarnings: "w"},
	} {
		d, err := svc.blueprintSyncDetail(b, store.PlannedBlueprintSync{
			BlueprintSync: store.BlueprintSync{ID: "bsr-1", State: tc.state, ErrorMessage: tc.message},
			PlanActions:   actions, Notices: tc.notices,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(d.ActionStates) != len(d.Actions) || len(d.Actions) != 2 {
			t.Fatalf("%s: %d actions, %d states", tc.state, len(d.Actions), len(d.ActionStates))
		}
		for _, s := range d.ActionStates {
			if s.State != tc.wantState {
				t.Errorf("%s: an action reads %q, want %q", tc.state, s.State, tc.wantState)
			}
		}
		messages := func(notices []BlueprintNotice) string {
			var got []string
			for _, n := range notices {
				got = append(got, n.Message)
			}
			return strings.Join(got, "|")
		}
		if got := messages(d.Errors); got != tc.wantErrors {
			t.Errorf("%s: errors %q, want %q", tc.state, got, tc.wantErrors)
		}
		if got := messages(d.Warnings); got != tc.wantWarnings {
			t.Errorf("%s: warnings %q, want %q", tc.state, got, tc.wantWarnings)
		}
	}
}

// w3/136: when action_states are recorded parallel to plan_actions,
// blueprintSyncDetail returns each action's own state and failure reason,
// normalizing any leftover "running" entry on a settled sync so a crashed
// apply never leaves a permanent spinner.
func TestBlueprintSyncDetailRecordedActionStates(t *testing.T) {
	svc := &Service{}
	b := store.Blueprint{ID: "blp-x"}
	actions := json.RawMessage(`[
		{"operation":"create","kind":"service","name":"api"},
		{"operation":"create","kind":"service","name":"worker"},
		{"operation":"create","kind":"service","name":"cron"}
	]`)
	syncErr := "creating service worker: quota exceeded"
	for _, tc := range []struct {
		name     string
		state    string
		errMsg   *string
		recorded json.RawMessage
		want     []BlueprintSyncActionState
	}{
		{
			name:   "failed at second action",
			state:  store.BlueprintSyncStateError,
			errMsg: &syncErr,
			recorded: json.RawMessage(`[
				{"state":"success"},
				{"state":"error","message":"quota exceeded"},
				{"state":"created"}
			]`),
			want: []BlueprintSyncActionState{
				{State: "success"},
				{State: "error", Message: "quota exceeded"},
				{State: "created"},
			},
		},
		{
			name:  "running shows live progress",
			state: store.BlueprintSyncStateRunning,
			recorded: json.RawMessage(`[
				{"state":"success"},
				{"state":"running"},
				{"state":"created"}
			]`),
			want: []BlueprintSyncActionState{
				{State: "success"},
				{State: "running"},
				{State: "created"},
			},
		},
		{
			name:   "crashed mid-action normalizes running to error",
			state:  store.BlueprintSyncStateError,
			errMsg: &syncErr,
			recorded: json.RawMessage(`[
				{"state":"success"},
				{"state":"running"},
				{"state":"created"}
			]`),
			want: []BlueprintSyncActionState{
				{State: "success"},
				{State: "error", Message: syncErr},
				{State: "created"},
			},
		},
		{
			name:  "succeeded normalizes all to success",
			state: store.BlueprintSyncStateSuccess,
			recorded: json.RawMessage(`[
				{"state":"success"},
				{"state":"running"},
				{"state":"created"}
			]`),
			want: []BlueprintSyncActionState{
				{State: "success"},
				{State: "success"},
				{State: "success"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := svc.blueprintSyncDetail(b, store.PlannedBlueprintSync{
				BlueprintSync: store.BlueprintSync{ID: "bsr-1", State: tc.state, ErrorMessage: tc.errMsg},
				PlanActions:   actions,
				ActionStates:  tc.recorded,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(d.ActionStates) != len(tc.want) {
				t.Fatalf("got %+v, want %+v", d.ActionStates, tc.want)
			}
			for i := range tc.want {
				if d.ActionStates[i] != tc.want[i] {
					t.Errorf("actionStates[%d] = %+v, want %+v", i, d.ActionStates[i], tc.want[i])
				}
			}
		})
	}
}

// w3/143: when planning or syncing a Blueprint fails reading its repository,
// the recorded error sync keeps classifyBlueprintFetchError's code and exposes
// it on GraphQL (blueprintSyncs and blueprintSync) so Resources can tell an
// unreachable repository from a failed deploy or validation error, while REST
// and MCP keep Render's shape without it.
func TestBlueprintSyncFailureReason(t *testing.T) {
	svc, fs, ctx := newOnboardingService(t, onboardingManifest)
	schema := blueprintSchema(t, svc)
	repo := "https://github.com/acme/inaccessible-repo"

	// Create and approve a valid Blueprint first so both PlanBlueprint and
	// SyncBlueprint run against an active Blueprint.
	created, err := svc.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{
		Name:    "repo-access",
		OwnerID: "tea-a",
		Source:  RenderBlueprintSource{Repo: repo},
	})
	if err != nil || created.Blueprint == nil || created.Sync == nil {
		t.Fatalf("create = %+v, %v", created, err)
	}
	bpID := created.Blueprint.ID
	secret := "s3cret"
	manualVars := make([]ManualEnvVar, len(created.Sync.RequiredManualEnvVars))
	for i, v := range created.Sync.RequiredManualEnvVars {
		v.Value = &secret
		manualVars[i] = v
	}
	if _, err := svc.ApproveBlueprint(ctx, bpID, "tea-a", created.Sync.ID, manualVars); err != nil {
		t.Fatalf("approve = %v", err)
	}

	syncListFromInserted := func() {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		fs.syncsToReturn = make([]store.BlueprintSync, 0, len(fs.insertedSyncs))
		for i := len(fs.insertedSyncs) - 1; i >= 0; i-- {
			fs.syncsToReturn = append(fs.syncsToReturn, fs.insertedSyncs[i])
		}
	}

	readGQL := func(syncID string) (listReason, detailReason string) {
		t.Helper()
		syncListFromInserted()
		listOut := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `{ blueprintSyncs(id: "` + bpID + `", ownerId: "tea-a") { id state failureReason } }`,
		})
		if len(listOut.Errors) > 0 {
			t.Fatalf("blueprintSyncs errors: %v", listOut.Errors)
		}
		for _, item := range listOut.Data.(map[string]any)["blueprintSyncs"].([]any) {
			m := item.(map[string]any)
			if m["id"] == syncID {
				listReason, _ = m["failureReason"].(string)
				break
			}
		}
		detailOut := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `{ blueprintSync(id: "` + bpID + `", syncId: "` + syncID + `", ownerId: "tea-a") { id state failureReason } }`,
		})
		if len(detailOut.Errors) > 0 {
			t.Fatalf("blueprintSync errors: %v", detailOut.Errors)
		}
		detail := detailOut.Data.(map[string]any)["blueprintSync"].(map[string]any)
		detailReason, _ = detail["failureReason"].(string)
		return listReason, detailReason
	}

	for _, tc := range []struct {
		name       string
		fetcher    BlueprintFetcher
		wantReason BlueprintPreviewReason
	}{
		{
			name:       "plan repo not found or no access",
			fetcher:    fakeBlueprintFetcher{err: github.ErrRepoNotFoundOrNoAccess},
			wantReason: BlueprintFetchRepoNotFound,
		},
		{
			name:       "plan access denied",
			fetcher:    fakeBlueprintFetcher{err: &github.APIError{Status: http.StatusForbidden}},
			wantReason: BlueprintFetchAccessDenied,
		},
		{
			name:       "plan file not found",
			fetcher:    fakeBlueprintFetcher{err: &github.APIError{Status: http.StatusNotFound}},
			wantReason: BlueprintFetchFileNotFound,
		},
		{
			name:       "plan validation error keeps empty failureReason",
			fetcher:    fakeBlueprintFetcher{contents: "services:\n  - type: web\n    name: api\n    runtime: rocket\n"},
			wantReason: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc.GitFetcher = tc.fetcher
			res, err := svc.PlanBlueprint(ctx, bpID, "tea-a")
			if err != nil || res.PlanningOutcome != PlanningFailed || res.Sync == nil {
				t.Fatalf("PlanBlueprint = %+v, %v; want failed plan sync", res, err)
			}
			listReason, detailReason := readGQL(res.Sync.ID)
			if listReason != string(tc.wantReason) || detailReason != string(tc.wantReason) {
				t.Fatalf("GraphQL failureReason = (list %q, detail %q), want %q", listReason, detailReason, tc.wantReason)
			}
		})
	}

	// SyncBlueprint (failSync) records the fetch failure reason too, and REST/MCP
	// never serialize failureReason on the wire.
	svc.GitFetcher = fakeBlueprintFetcher{err: github.ErrRepoNotFoundOrNoAccess}
	if _, err := svc.SyncBlueprint(ctx, bpID, "tea-a", "", "", nil); err == nil {
		t.Fatal("SyncBlueprint with unreachable repo succeeded, want error")
	}
	syncListFromInserted()
	runs, err := svc.ListBlueprintSyncs(ctx, bpID, "tea-a", "", 10)
	if err != nil || len(runs) == 0 {
		t.Fatalf("ListBlueprintSyncs = %+v, %v", runs, err)
	}
	newest := runs[0]
	if newest.FailureReason != string(BlueprintFetchRepoNotFound) {
		t.Fatalf("failSync newest.FailureReason = %q, want %q", newest.FailureReason, BlueprintFetchRepoNotFound)
	}
	// REST and MCP JSON must omit failureReason (Render's API has no such field).
	if raw, err := json.Marshal(renderSyncsWithCursor([]BlueprintSyncView{newest})); err != nil || strings.Contains(string(raw), "failureReason") {
		t.Fatalf("REST sync JSON leaked failureReason: %s (err=%v)", raw, err)
	}
	if raw, err := json.Marshal(newest); err != nil || strings.Contains(string(raw), "failureReason") {
		t.Fatalf("MCP BlueprintSyncView JSON leaked failureReason: %s (err=%v)", raw, err)
	}
}
