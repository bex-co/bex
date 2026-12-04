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
)

// w1/m762: each of the three writes that close a deploy at a caller's request
// records who asked in the same statement, and only when its close wins.

var (
	byAlice = DeployCanceler{Subject: "kratos-alice"}
	byKey   = DeployCanceler{Subject: "key-client", APIKey: true}
)

func canceledByOf(t *testing.T, st *PGStore, appID, id string) Deploy {
	t.Helper()
	d, err := st.GetDeploy(context.Background(), appID, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A release's cancel records the caller; a second cancel, and a cancel of a
// deploy the reconciler already closed, record nothing.
func TestPGCancelDeployRecordsWhoAsked(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	if won, err := st.CancelDeploy(ctx, first.ID, byAlice); err != nil || !won {
		t.Fatalf("cancel: won=%v err=%v", won, err)
	}
	got := canceledByOf(t, st, row.ID, first.ID)
	if got.Status != DeployCanceled || got.CanceledBy != byAlice || got.CancelReason != "" || got.FinishedAt == nil {
		t.Fatalf("canceled = %q by %+v (reason %q), want canceled by Alice", got.Status, got.CanceledBy, got.CancelReason)
	}
	if won, _ := st.CancelDeploy(ctx, first.ID, byKey); won {
		t.Error("a second cancel landed")
	}
	if got := canceledByOf(t, st, row.ID, first.ID); got.CanceledBy != byAlice {
		t.Errorf("a lost cancel rewrote the canceler: %+v", got.CanceledBy)
	}
	// Deleting the canceler's account leaves the cancel naming nobody.
	if err := st.CleanupAccountSubject(ctx, byAlice.Subject, "deleted-account-m762"); err != nil {
		t.Fatal(err)
	}
	if got := canceledByOf(t, st, row.ID, first.ID); got.CanceledBy.Subject != "deleted-account-m762" {
		t.Errorf("after the canceler's account deletion: %+v, want the deleted marker", got.CanceledBy)
	}

	// The reconciler closes the next deploy live first: the cancel loses.
	next, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", first.Generation+1, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, next.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if won, err := st.CancelDeploy(ctx, next.ID, byAlice); err != nil || won {
		t.Fatalf("cancel after the reconciler: won=%v err=%v, want a no-op", won, err)
	}
	if got := canceledByOf(t, st, row.ID, next.ID); got.Status != DeployLive || got.CanceledBy != (DeployCanceler{}) {
		t.Errorf("live deploy = %q by %+v, want live with no canceler", got.Status, got.CanceledBy)
	}
}

// A deferred deploy's cancel records an API key's client with the flag set; a
// cancel after its promotion records nothing, and a supersede names nobody.
func TestPGCancelDeferredDeployRecordsWhoAsked(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, executing := deferredRestartApp(t, st)
	waiting, _, err := st.CreateDeferredDeploy(ctx, Deploy{AppID: row.ID, Trigger: TriggerRestart}, DeferredRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if won, err := st.CancelDeferredDeploy(ctx, waiting.ID, "", byKey); err != nil || !won {
		t.Fatalf("cancel: won=%v err=%v", won, err)
	}
	if got := canceledByOf(t, st, row.ID, waiting.ID); got.Status != DeployCanceled || got.CanceledBy != byKey {
		t.Fatalf("canceled = %q by %+v, want canceled by the key", got.Status, got.CanceledBy)
	}

	replaced, _, err := st.CreateDeferredDeploy(ctx, Deploy{AppID: row.ID, Trigger: TriggerRestart}, DeferredRequest{})
	if err != nil {
		t.Fatal(err)
	}
	push, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, "", executing.Generation+1, CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	got := canceledByOf(t, st, row.ID, replaced.ID)
	if got.CancelReason != supersededByReason(push.ID) || got.CanceledBy != (DeployCanceler{}) {
		t.Errorf("superseded = %q by %+v, want superseded by %s with no canceler", got.CancelReason, got.CanceledBy, push.ID)
	}
	if won, _ := st.CancelDeferredDeploy(ctx, replaced.ID, "", byAlice); won {
		t.Error("a cancel of a closed deferred deploy landed")
	}
	if got := canceledByOf(t, st, row.ID, replaced.ID); got.CanceledBy != (DeployCanceler{}) {
		t.Errorf("a lost cancel recorded %+v", got.CanceledBy)
	}
}

// A deploy waiting on its build records the canceler, here an API key; one its
// build already promoted records nothing.
func TestPGCancelAwaitingBuildDeployRecordsWhoAsked(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	planned, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-0000000000000000000a", CommitInfo{}, "kratos-alice")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := st.CancelAwaitingBuildDeploy(ctx, planned.ID, "", byKey); err != nil || !won {
		t.Fatalf("cancel: won=%v err=%v", won, err)
	}
	if got := canceledByOf(t, st, row.ID, planned.ID); got.Status != DeployCanceled || got.CanceledBy != byKey {
		t.Fatalf("canceled = %q by %+v, want canceled by the key", got.Status, got.CanceledBy)
	}

	if _, err := st.TransitionDeploy(ctx, first.ID, DeployLive, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	built, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-0000000000000000000b", CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDeploy(WithAwaitingBuildDeploy(ctx, built.ID), row.ID, TriggerAPI, "img:2", first.Generation+1, CommitInfo{BuildID: "bld-0000000000000000000b"}, ""); err != nil {
		t.Fatalf("promote: %v", err)
	}
	if won, err := st.CancelAwaitingBuildDeploy(ctx, built.ID, "", byAlice); err != nil || won {
		t.Fatalf("cancel after promotion: won=%v err=%v, want a no-op", won, err)
	}
	if got := canceledByOf(t, st, row.ID, built.ID); got.CanceledBy != (DeployCanceler{}) {
		t.Errorf("a lost cancel recorded %+v", got.CanceledBy)
	}
}

// The events feed carries the canceler on the canceled deploy's ended row
// only, read with its end in one read (attachDeployEnds).
func TestPGServiceEventsCarryTheCancelerOnDeployEnded(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	if won, err := st.CancelDeploy(ctx, first.ID, byKey); err != nil || !won {
		t.Fatalf("cancel: won=%v err=%v", won, err)
	}
	rows, err := st.ListServiceEvents(ctx, row.ID, row.TenantID, ServiceEventFilter{Phases: []string{EventPhaseStarted, EventPhaseEnded}})
	if err != nil {
		t.Fatal(err)
	}
	phases := map[string]DeployCanceler{}
	for _, r := range rows {
		if r.DeployID == first.ID {
			phases[r.Phase] = r.CanceledBy
		}
	}
	if len(phases) != 2 || phases[EventPhaseEnded] != byKey || phases[EventPhaseStarted] != (DeployCanceler{}) {
		t.Errorf("canceler by phase = %+v, want the key on the ended row only", phases)
	}
}
