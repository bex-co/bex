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

// w5/m114, w1/232, w37/024: deploy_ended carries EventReasonSuperseded only
// when cancel_reason was written by a supersede (DeployReasonSupersededByNewer
// or DeployReasonSupersededBy). Every other cancel reason the deploy code
// writes — user cancel, current or legacy suspend, restart cancel, canceled
// along with a newer cancel, wait timeouts, deleted service, deferred-deploy
// and build-fanout refusals, and malformed strings — keeps its cancelReason and
// carries no reason code on both ListServiceEvents and GetServiceEvent.
func TestPGSuspendCanceledDeployIsNotReportedSuperseded(t *testing.T) {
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
	ten, err := st.CreateWorkspace(ctx, fmt.Sprintf("suspend-cancel-%d", time.Now().UnixNano()), PlanHobby, "test-suspend-cancel")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.DeleteTenant(ctx, ten.ID) }()
	row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "nginx:1", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}

	type cancelCase struct {
		name     string
		reason   string
		wantCode string
	}
	cases := []cancelCase{
		{"superseded by newer release", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonSupersededByNewer), EventReasonSuperseded},
		{"superseded by deploy id", supersededByReason("dep-00000000000000000001"), EventReasonSuperseded},
		{"user cancel", "", ""},
		{"suspend cancel", suspendCancelReason, ""},
		{"legacy suspend cancel", appv1alpha1.LegacyCanceledSuspendedReason, ""},
		{"restart cancel", restartCanceledReason("dep-00000000000000000002"), ""},
		{"canceled along with deploy", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongWith, deployParam("dep-00000000000000000003")), ""},
		{"canceled along with newer", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonCanceledAlongNewer), ""},
		{"service gone", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartServiceGone), ""},
		{"restart wait timed out", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonRestartWaitTimedOut, appv1alpha1.DeployReasonParam{Name: "wait", Value: "3h0m0s"}), ""},
		{"deploy wait timed out", appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonDeployWaitTimedOut, appv1alpha1.DeployReasonParam{Name: "wait", Value: "3h0m0s"}), ""},
		{"deferred deploy could not run", `the deploy could not run: conflict: service "web" is suspended`, ""},
		{"deferred restart could not run", `the restart could not run: conflict: service "web" is suspended`, ""},
		{"deferred rollback could not run", `the rollback could not run: conflict: service "web" is suspended`, ""},
		{"build trigger failed", "the build trigger failed", ""},
		{"planned service deleted", "the service was deleted", ""},
		{"planned service suspended", "the service is suspended", ""},
		{"planned service unlinked", "the service was unlinked from the build source", ""},
		{"carrier build canceled", "build bld-00000000000000000001 was canceled", ""},
		{"near-miss trailing text", "Superseded by dep-x, and more", ""},
		{"near-miss empty id", "Superseded by dep-", ""},
		{"near-miss non-deploy text", "Superseded by something else", ""},
	}

	byDeploy := map[string]cancelCase{}
	for i, tc := range cases {
		d, err := st.CreateDeploy(ctx, row.ID, "api", "nginx:1", int64(i+1), CommitInfo{}, "dana")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE deploys SET status = $2, cancel_reason = $3, overlap_pending = false, finished_at = now() WHERE id = $1`,
			d.ID, DeployCanceled, tc.reason); err != nil {
			t.Fatal(err)
		}
		byDeploy[d.ID] = tc
	}
	events, err := st.ListServiceEvents(ctx, row.ID, ten.ID, ServiceEventFilter{Limit: 100, Phases: []string{EventPhaseEnded}})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, e := range events {
		tc, ok := byDeploy[e.DeployID]
		if !ok || e.Source != EventSourceDeploy {
			continue
		}
		seen++
		if e.CancelReason != tc.reason || e.ReasonCode != tc.wantCode {
			t.Errorf("List deploy_ended (%s) for %q: cancelReason=%q reasonCode=%q, want %q / %q",
				tc.name, tc.reason, e.CancelReason, e.ReasonCode, tc.reason, tc.wantCode)
		}
		got, err := st.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, e.Key))
		if err != nil {
			t.Fatal(err)
		}
		if got.Event.CancelReason != tc.reason || got.Event.ReasonCode != tc.wantCode {
			t.Errorf("Get deploy_ended %s (%s) for %q: cancelReason=%q reasonCode=%q, want %q / %q",
				e.Key, tc.name, tc.reason, got.Event.CancelReason, got.Event.ReasonCode, tc.reason, tc.wantCode)
		}
	}
	if seen != len(cases) {
		t.Fatalf("saw %d deploy_ended rows, want %d: %+v", seen, len(cases), events)
	}
}
