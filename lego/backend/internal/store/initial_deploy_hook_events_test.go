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
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRecordInitialDeployHookFactsTransitionsAndIdempotency(t *testing.T) {
	ctx := context.Background()
	startedAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(15 * time.Second)
	retryStartedAt := startedAt.Add(5 * time.Minute)
	retryFinishedAt := retryStartedAt.Add(20 * time.Second)

	t.Run("running then succeeded is idempotent", func(t *testing.T) {
		rec, st, _ := newTestReconciler(t)
		ten, err := st.CreateTenant(ctx, "acme", "free")
		if err != nil {
			t.Fatal(err)
		}
		row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		deployID, err := st.DeployIDByGeneration(ctx, row.ID, 1)
		if err != nil || deployID == "" {
			t.Fatalf("DeployIDByGeneration(1) = %q, %v", deployID, err)
		}
		cr := &appv1alpha1.App{
			Status: appv1alpha1.AppStatus{
				Phase: appv1alpha1.PhaseRunning,
				InitialDeployHook: &appv1alpha1.PreDeployStatus{
					Job:        "predeploy-web-gen-1-hook",
					Generation: 1,
					Status:     appv1alpha1.PreDeployRunning,
					StartedAt:  startedAt.Format(time.RFC3339),
				},
			},
		}

		// Running records only initial_deploy_hook_started (even with no open deploys).
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		startKey := "deploy:" + deployID + ":initial_deploy_hook_started"
		endKey := "deploy:" + deployID + ":initial_deploy_hook_ended"
		gotStart, ok := st.eventFacts[startKey]
		if !ok {
			t.Fatalf("missing started fact %q; facts=%v", startKey, st.eventFacts)
		}
		if gotStart.Type != EventFactInitialDeployHookStarted || gotStart.DeployID != deployID || !gotStart.At.Equal(startedAt) || gotStart.Status != "" {
			t.Fatalf("started fact = %+v, want type=%s deploy=%s at=%s status=\"\"", gotStart, EventFactInitialDeployHookStarted, deployID, startedAt)
		}
		if _, ok := st.eventFacts[endKey]; ok {
			t.Fatalf("unexpected ended fact while running: %+v", st.eventFacts[endKey])
		}

		// Transition to Succeeded records initial_deploy_hook_ended with status succeeded.
		cr.Status.InitialDeployHook.Status = appv1alpha1.PreDeploySucceeded
		cr.Status.InitialDeployHook.FinishedAt = finishedAt.Format(time.RFC3339)
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		gotEnd, ok := st.eventFacts[endKey]
		if !ok {
			t.Fatalf("missing ended fact %q; facts=%v", endKey, st.eventFacts)
		}
		if gotEnd.Type != EventFactInitialDeployHookEnded || gotEnd.DeployID != deployID || !gotEnd.At.Equal(finishedAt) || gotEnd.Status != EventStatusSucceeded {
			t.Fatalf("ended fact = %+v, want type=%s deploy=%s at=%s status=%s", gotEnd, EventFactInitialDeployHookEnded, deployID, finishedAt, EventStatusSucceeded)
		}

		// Repeated reconciles are idempotent and preserve the first timestamps.
		beforeCount := len(st.eventFacts)
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		if len(st.eventFacts) != beforeCount {
			t.Fatalf("repeated reconciles changed fact count from %d to %d", beforeCount, len(st.eventFacts))
		}
	})

	t.Run("failed hook and retry on next generation record distinct deploy facts", func(t *testing.T) {
		rec, st, _ := newTestReconciler(t)
		ten, err := st.CreateTenant(ctx, "acme", "free")
		if err != nil {
			t.Fatal(err)
		}
		row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		firstDeploy, err := st.DeployIDByGeneration(ctx, row.ID, 1)
		if err != nil || firstDeploy == "" {
			t.Fatalf("DeployIDByGeneration(1) = %q, %v", firstDeploy, err)
		}
		if _, err := st.CloseDeploy(ctx, firstDeploy, DeployLive, "img:1"); err != nil {
			t.Fatal(err)
		}
		cr := &appv1alpha1.App{
			Status: appv1alpha1.AppStatus{
				Phase: appv1alpha1.PhaseRunning,
				InitialDeployHook: &appv1alpha1.PreDeployStatus{
					Job:        "predeploy-web-gen-1-hook",
					Generation: 1,
					Status:     appv1alpha1.PreDeployFailed,
					StartedAt:  startedAt.Format(time.RFC3339),
					FinishedAt: finishedAt.Format(time.RFC3339),
				},
			},
		}
		// Fast-finish: observing Failed directly still records both started and ended.
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		start1 := st.eventFacts["deploy:"+firstDeploy+":initial_deploy_hook_started"]
		end1 := st.eventFacts["deploy:"+firstDeploy+":initial_deploy_hook_ended"]
		if start1.Type != EventFactInitialDeployHookStarted || start1.DeployID != firstDeploy || !start1.At.Equal(startedAt) {
			t.Fatalf("first started fact = %+v", start1)
		}
		if end1.Type != EventFactInitialDeployHookEnded || end1.DeployID != firstDeploy || end1.Status != EventStatusFailed || !end1.At.Equal(finishedAt) {
			t.Fatalf("first ended fact = %+v", end1)
		}

		// Next release (generation 2) retries the hook and succeeds.
		second, err := st.CreateDeploy(ctx, row.ID, TriggerManual, "img:2", 2, CommitInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		cr.Status.InitialDeployHook = &appv1alpha1.PreDeployStatus{
			Job:        "predeploy-web-gen-2-hook",
			Generation: 2,
			Status:     appv1alpha1.PreDeploySucceeded,
			StartedAt:  retryStartedAt.Format(time.RFC3339),
			FinishedAt: retryFinishedAt.Format(time.RFC3339),
		}
		rec.recordObservations(ctx, DesiredApp{App: row}, cr, nil)
		start2 := st.eventFacts["deploy:"+second.ID+":initial_deploy_hook_started"]
		end2 := st.eventFacts["deploy:"+second.ID+":initial_deploy_hook_ended"]
		if start2.Type != EventFactInitialDeployHookStarted || start2.DeployID != second.ID || !start2.At.Equal(retryStartedAt) {
			t.Fatalf("retry started fact = %+v", start2)
		}
		if end2.Type != EventFactInitialDeployHookEnded || end2.DeployID != second.ID || end2.Status != EventStatusSucceeded || !end2.At.Equal(retryFinishedAt) {
			t.Fatalf("retry ended fact = %+v", end2)
		}
	})

	t.Run("nil hook, zero generation, unknown status, and unresolvable generation are no-ops", func(t *testing.T) {
		rec, st, _ := newTestReconciler(t)
		ten, err := st.CreateTenant(ctx, "acme", "free")
		if err != nil {
			t.Fatal(err)
		}
		row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		for _, hook := range []*appv1alpha1.PreDeployStatus{
			nil,
			{Generation: 0, Status: appv1alpha1.PreDeployRunning, StartedAt: startedAt.Format(time.RFC3339)},
			{Generation: 1, Status: "Pending", StartedAt: startedAt.Format(time.RFC3339)},
			{Generation: 99, Status: appv1alpha1.PreDeploySucceeded, StartedAt: startedAt.Format(time.RFC3339), FinishedAt: finishedAt.Format(time.RFC3339)},
		} {
			rec.recordInitialDeployHookFacts(ctx, row.ID, hook)
		}
		if len(st.eventFacts) != 0 {
			t.Fatalf("expected no facts recorded, got %+v", st.eventFacts)
		}
	})
}

func TestValidateInitialDeployHookEventFacts(t *testing.T) {
	base := ServiceEventFact{
		SourceKey: "deploy:dep-1:initial_deploy_hook_started",
		AppID:     "srv-1",
		Type:      EventFactInitialDeployHookStarted,
		DeployID:  "dep-1",
	}
	if err := validateServiceEventFact(base); err != nil {
		t.Fatalf("started without status: %v", err)
	}
	badStarted := base
	badStarted.Status = EventStatusSucceeded
	if err := validateServiceEventFact(badStarted); err == nil {
		t.Fatalf("started with status should be rejected")
	}

	ended := ServiceEventFact{
		SourceKey: "deploy:dep-1:initial_deploy_hook_ended",
		AppID:     "srv-1",
		Type:      EventFactInitialDeployHookEnded,
		DeployID:  "dep-1",
	}
	if err := validateServiceEventFact(ended); err == nil {
		t.Fatalf("ended without status should be rejected")
	}
	for _, status := range []string{EventStatusSucceeded, EventStatusFailed} {
		okEnded := ended
		okEnded.Status = status
		if err := validateServiceEventFact(okEnded); err != nil {
			t.Fatalf("ended with status %q: %v", status, err)
		}
	}
}
