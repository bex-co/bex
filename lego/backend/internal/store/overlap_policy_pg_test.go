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

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/653: under Render's Override policy a deploy behind one in progress
// starts at once (no latest-pending row, no deferred Restart), and the
// projector labels the workspace's Apps so the operator holds nothing; Wait,
// the default, still queues.
func TestPGOverridePolicyStartsTheNewDeployAtOnce(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, executing := deferredRestartApp(t, st)
	if policies, err := st.OverlappingDeployPolicies(ctx, []string{row.TenantID, "tea-absent"}); err != nil || len(policies) != 1 || policies[row.TenantID] != OverlapWait {
		t.Fatalf("default policies = %v (err %v), want wait for the workspace and nothing for an absent one", policies, err)
	}
	if err := st.SetOverlappingDeployPolicy(ctx, row.TenantID, OverlapOverride); err != nil {
		t.Fatal(err)
	}
	if err := st.SetOverlappingDeployPolicy(ctx, row.TenantID, "newest"); err == nil {
		t.Fatal("an unknown policy was stored")
	}
	if policies, err := st.OverlappingDeployPolicies(ctx, []string{row.TenantID}); err != nil || policies[row.TenantID] != OverlapOverride {
		t.Fatalf("policies after the set = %v (err %v), want override", policies, err)
	}

	started, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", executing.Generation+1, CommitInfo{}, "")
	if err != nil || started.Status != DeployCreated || started.OverlapPending {
		t.Fatalf("deploy behind one in progress under Override = %+v (err %v), want started", started, err)
	}
	if ended, _ := st.GetDeploy(ctx, row.ID, executing.ID); ended.Status != DeployCanceled || SupersedingDeployID(ended.CancelReason) != started.ID {
		t.Fatalf("deploy in progress under Override = %s (%q), want canceled, superseded by %s", ended.Status, ended.CancelReason, started.ID)
	}
	if _, deferred, err := st.CreateDeferredDeploy(ctx, Deploy{AppID: row.ID, Trigger: TriggerRestart}, DeferredRequest{}); err != nil || deferred {
		t.Fatalf("restart under Override: deferred=%v err=%v, want it to run at once", deferred, err)
	}
	desired, err := st.ListDesiredApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range desired {
		if d.ID != row.ID {
			continue
		}
		var app appv1alpha1.App
		stampLabels(&app, d, "test", false)
		if app.Labels[appv1alpha1.LabelOverlappingDeployPolicy] != appv1alpha1.OverlappingDeployPolicyOverride {
			t.Fatalf("Override App labels = %v, want the policy label", app.Labels)
		}
		d.OverlappingDeployPolicy = OverlapWait
		if !stampLabels(&app, d, "test", false) || app.Labels[appv1alpha1.LabelOverlappingDeployPolicy] != "" {
			t.Fatalf("back to Wait: labels = %v, want the policy label removed", app.Labels)
		}
	}

	if err := st.SetOverlappingDeployPolicy(ctx, row.TenantID, OverlapWait); err != nil {
		t.Fatal(err)
	}
	queued, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", started.Generation+1, CommitInfo{}, "")
	if err != nil || queued.Status != DeployQueued {
		t.Fatalf("deploy behind one in progress under Wait = %+v (err %v), want queued", queued, err)
	}
}

// w6/297: a Build Source build lists a service in queuedServices when
// AppWaitsForActiveDeploy holds, which the trigger reads after planning the
// service's deploy on the build: a deploy of the service is in progress and
// its workspace keeps Wait. Under Override, or with nothing in progress, the
// service deploys, and the build's own awaiting-build row is not a deploy in
// progress.
func TestPGAppWaitsForActiveDeployReadsThePolicyNotTheBuildsOwnRow(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, executing := deferredRestartApp(t, st)
	waits := func() bool {
		t.Helper()
		w, err := st.AppWaitsForActiveDeploy(ctx, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	planned, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-w6-297", CommitInfo{}, "")
	if err != nil || !planned.AwaitingBuild || !IsOpenDeployStatus(planned.Status) {
		t.Fatalf("planned = %+v (err %v), want an open awaiting-build row", planned, err)
	}
	if !waits() {
		t.Fatalf("deploy %s in progress under Wait: want the service to wait", executing.ID)
	}
	if err := st.SetOverlappingDeployPolicy(ctx, row.TenantID, OverlapOverride); err != nil {
		t.Fatal(err)
	}
	if waits() {
		t.Fatal("under Override: want no wait, the new deploy replaces the one in progress")
	}
	if err := st.SetOverlappingDeployPolicy(ctx, row.TenantID, OverlapWait); err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, executing.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if waits() {
		t.Fatal("only the build's own awaiting row is open: want no wait")
	}
	if _, err := st.AppWaitsForActiveDeploy(ctx, "app-absent"); err == nil {
		t.Fatal("an absent service: want an error, not a verdict")
	}
}
