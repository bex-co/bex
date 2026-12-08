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

package store

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m750: initial_deploy_hook_started and initial_deploy_hook_ended satisfy
// Postgres's CHECK constraint (migration 0381), index into service_event_index,
// filter cleanly via ListServiceEvents(FactTypes), and hydrate identically via
// GetServiceEvent.
func TestPGInitialDeployHookEventsListAndHydrate(t *testing.T) {
	ctx := context.Background()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	rec := &Reconciler{Store: st}

	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("init-hook-%d", time.Now().UnixNano()), PlanHobby, "test-init-hook")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()

	startedAt := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(12 * time.Second)

	for _, tc := range []struct {
		name       string
		hookStatus string
		wantStatus string
	}{
		{"ok", appv1alpha1.PreDeploySucceeded, EventStatusSucceeded},
		{"fail", appv1alpha1.PreDeployFailed, EventStatusFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: "hook-" + tc.name, Image: "nginx:1.25", Type: "web_service",
				Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
			})
			if err != nil {
				t.Fatal(err)
			}
			// Running pass, terminal pass, and duplicate replay.
			hook := &appv1alpha1.PreDeployStatus{
				Job:        "predeploy-hook-gen-1-hook",
				Generation: 1,
				Status:     appv1alpha1.PreDeployRunning,
				StartedAt:  startedAt.Format(time.RFC3339),
			}
			rec.recordInitialDeployHookFacts(ctx, app.ID, hook)
			hook.Status = tc.hookStatus
			hook.FinishedAt = finishedAt.Format(time.RFC3339)
			rec.recordInitialDeployHookFacts(ctx, app.ID, hook)
			rec.recordInitialDeployHookFacts(ctx, app.ID, hook)

			page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
				FactTypes: []string{string(EventFactInitialDeployHookStarted), string(EventFactInitialDeployHookEnded)},
				Limit:     10,
			})
			if err != nil {
				t.Fatalf("ListServiceEvents: %v", err)
			}
			if len(page) != 2 {
				t.Fatalf("got %d rows, want 2: %+v", len(page), page)
			}
			// Newest first: ended at finishedAt, started at startedAt.
			ended, started := page[0], page[1]
			if ended.FactType != string(EventFactInitialDeployHookEnded) || ended.DeployID != app.FirstDeployID || ended.FactStatus != tc.wantStatus || !ended.At.Equal(finishedAt) {
				t.Errorf("ended row = %+v, want type=%s deploy=%s status=%s at=%s", ended, EventFactInitialDeployHookEnded, app.FirstDeployID, tc.wantStatus, finishedAt)
			}
			if started.FactType != string(EventFactInitialDeployHookStarted) || started.DeployID != app.FirstDeployID || started.FactStatus != "" || !started.At.Equal(startedAt) {
				t.Errorf("started row = %+v, want type=%s deploy=%s status=\"\" at=%s", started, EventFactInitialDeployHookStarted, app.FirstDeployID, startedAt)
			}

			// Single-type filter returns only the requested type.
			onlyStarted, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
				FactTypes: []string{string(EventFactInitialDeployHookStarted)},
				Limit:     10,
			})
			if err != nil || len(onlyStarted) != 1 || onlyStarted[0].FactType != string(EventFactInitialDeployHookStarted) {
				t.Fatalf("single-type filter = %+v, %v", onlyStarted, err)
			}

			// Both rows are indexed in service_event_index and hydrate identically.
			for _, row := range page {
				eventID := ids.Derive(ids.Event, row.Key)
				workspaces, err := st.ServiceEventWorkspaces(ctx, eventID)
				if err != nil || !slices.Contains(workspaces, ten.ID) {
					t.Fatalf("ServiceEventWorkspaces(%s) = %v, %v (want %s)", eventID, workspaces, err, ten.ID)
				}
				lookup, err := st.GetServiceEvent(ctx, ten.ID, eventID)
				if err != nil {
					t.Fatalf("GetServiceEvent(%s): %v", eventID, err)
				}
				if lookup.Event.Key != row.Key || lookup.Event.FactType != row.FactType || lookup.Event.DeployID != row.DeployID || lookup.Event.FactStatus != row.FactStatus || !lookup.Event.At.Equal(row.At) {
					t.Errorf("hydrated %+v != listed %+v", lookup.Event, row)
				}
			}
		})
	}
}
