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
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/m751: attachDeployEnds loads pre_deploy_exit_code, pre_deploy_oom_killed,
// and the 30-minute timeout (DeployReasonPreDeployWindowExceeded) onto both
// pre_deploy_ended facts and pre_deploy_failed deploy_ended rows in List and
// Get, carries cancel_reason on superseded pre_deploy_ended facts, and leaves
// pre-0332 null rows empty without fabricating a zero exit code.
func TestPGPreDeployEndReasonsAttachToListAndGet(t *testing.T) {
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

	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("predeploy-end-reason-%d", time.Now().UnixNano()), PlanHobby, "test-predeploy-end-reason")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()

	exit2, exit137 := int32(2), int32(137)
	finished := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	windowExceeded := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonPreDeployWindowExceeded,
		appv1alpha1.DeployReasonParam{Name: "minutes", Value: "30"})

	sameEnd := func(a, b DeployEnd) bool {
		if a.OOMKilled != b.OOMKilled || a.TimedOutSeconds != b.TimedOutSeconds || a.EvictionReason != b.EvictionReason {
			return false
		}
		if (a.ExitCode == nil) != (b.ExitCode == nil) {
			return false
		}
		return a.ExitCode == nil || *a.ExitCode == *b.ExitCode
	}

	for _, tc := range []struct {
		name         string
		run          *DeployPreDeployRun
		closeStatus  string
		failReason   string
		cancelReason string
		factStatus   string
		wantPreEnd   DeployEnd
		wantCancel   string
	}{
		{
			name:        "non-zero exit",
			run:         &DeployPreDeployRun{FinishedAt: &finished, ExitCode: &exit2},
			closeStatus: DeployPreDeployFailed,
			failReason:  "the pre-deploy command exited with code 2",
			factStatus:  EventStatusFailed,
			wantPreEnd:  DeployEnd{ExitCode: &exit2},
		},
		{
			name:        "oom killed",
			run:         &DeployPreDeployRun{FinishedAt: &finished, ExitCode: &exit137, OOMKilled: true},
			closeStatus: DeployPreDeployFailed,
			failReason:  "the pre-deploy command ran out of memory (exit code 137)",
			factStatus:  EventStatusFailed,
			wantPreEnd:  DeployEnd{ExitCode: &exit137, OOMKilled: true},
		},
		{
			name:        "30-minute timeout",
			run:         &DeployPreDeployRun{FinishedAt: &finished},
			closeStatus: DeployPreDeployFailed,
			failReason:  windowExceeded,
			factStatus:  EventStatusFailed,
			wantPreEnd:  DeployEnd{TimedOutSeconds: 1800},
		},
		{
			name:         "superseded cancel",
			closeStatus:  DeployCanceled,
			cancelReason: "Superseded by dep-replacement",
			factStatus:   EventStatusCanceled,
			wantCancel:   "Superseded by dep-replacement",
		},
		{
			name:        "legacy pre-0332 null columns",
			closeStatus: DeployPreDeployFailed,
			failReason:  "pre-deploy failed",
			factStatus:  EventStatusFailed,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, err := st.CreateApp(ctx, App{
				TenantID: ten.ID, Name: fmt.Sprintf("pd-%d", time.Now().UnixNano()),
				Image: "nginx:1.25", Type: "web_service", Branch: "main", Port: 80, Replicas: 1, Tier: "standard",
			})
			if err != nil {
				t.Fatal(err)
			}
			if ok, err := st.TransitionDeploy(ctx, app.FirstDeployID, DeployPreDeployInProgress, RanImage{}, "", "", "", nil); err != nil || !ok {
				t.Fatalf("transition to pre_deploy_in_progress = (%v, %v)", ok, err)
			}
			if tc.run != nil {
				if err := st.SetDeployPreDeployRun(ctx, app.FirstDeployID, *tc.run); err != nil {
					t.Fatalf("SetDeployPreDeployRun: %v", err)
				}
			}
			if ok, err := st.TransitionDeploy(ctx, app.FirstDeployID, tc.closeStatus, RanImage{}, tc.failReason, "", tc.cancelReason, nil); err != nil || !ok {
				t.Fatalf("close deploy %s = (%v, %v)", tc.closeStatus, ok, err)
			}
			if _, err := st.InsertServiceEventFact(ctx, ServiceEventFact{
				SourceKey: "deploy:" + app.FirstDeployID + ":pre_deploy_ended",
				AppID:     app.ID,
				Type:      EventFactPreDeployEnded,
				At:        finished,
				DeployID:  app.FirstDeployID,
				Status:    tc.factStatus,
			}); err != nil {
				t.Fatalf("InsertServiceEventFact: %v", err)
			}

			page, err := st.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
				Phases:    []string{EventPhaseEnded},
				FactTypes: []string{string(EventFactPreDeployEnded)},
				Limit:     10,
			})
			if err != nil {
				t.Fatalf("ListServiceEvents: %v", err)
			}
			if len(page) != 2 {
				t.Fatalf("ListServiceEvents returned %d rows, want 2 (pre_deploy_ended + deploy_ended): %+v", len(page), page)
			}

			var factRow, deployRow *ServiceEventRow
			for i := range page {
				switch page[i].Source {
				case EventSourceFact:
					factRow = &page[i]
				case EventSourceDeploy:
					deployRow = &page[i]
				}
			}
			if factRow == nil || deployRow == nil {
				t.Fatalf("missing expected rows: fact=%v deploy=%v", factRow, deployRow)
			}

			// Verify pre_deploy_ended fact on List and Get.
			if !sameEnd(factRow.PreDeployEnd, tc.wantPreEnd) || factRow.CancelReason != tc.wantCancel {
				t.Errorf("List pre_deploy_ended = PreDeployEnd:%+v CancelReason:%q, want %+v / %q",
					factRow.PreDeployEnd, factRow.CancelReason, tc.wantPreEnd, tc.wantCancel)
			}
			gotFact, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, factRow.Key))
			if err != nil {
				t.Fatalf("GetServiceEvent(fact): %v", err)
			}
			if !sameEnd(gotFact.Event.PreDeployEnd, tc.wantPreEnd) || gotFact.Event.CancelReason != tc.wantCancel {
				t.Errorf("Get pre_deploy_ended = PreDeployEnd:%+v CancelReason:%q, want %+v / %q",
					gotFact.Event.PreDeployEnd, gotFact.Event.CancelReason, tc.wantPreEnd, tc.wantCancel)
			}

			// Verify deploy_ended row on List and Get.
			wantDeployPreEnd := DeployEnd{}
			if tc.closeStatus == DeployPreDeployFailed {
				wantDeployPreEnd = tc.wantPreEnd
			}
			if !sameEnd(deployRow.PreDeployEnd, wantDeployPreEnd) {
				t.Errorf("List deploy_ended PreDeployEnd = %+v, want %+v", deployRow.PreDeployEnd, wantDeployPreEnd)
			}
			gotDeploy, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, deployRow.Key))
			if err != nil {
				t.Fatalf("GetServiceEvent(deploy): %v", err)
			}
			if !sameEnd(gotDeploy.Event.PreDeployEnd, wantDeployPreEnd) {
				t.Errorf("Get deploy_ended PreDeployEnd = %+v, want %+v", gotDeploy.Event.PreDeployEnd, wantDeployPreEnd)
			}
		})
	}
}
