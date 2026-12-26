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

// A cancel reason quoting build output with NUL or invalid UTF-8 must still
// close its row: cancel_reason is a text column Postgres refuses those bytes
// in (SQLSTATE 22021), so the write drops them first (core.BoundText), as
// failure_reason already does (#616). The fan-out paths pass an error's own
// text here (a trigger failure, a deferred deploy that could not run), and a
// refused UPDATE would leave the row awaiting or queued on every pass.
func TestPGCancelReasonsAreStorable(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, _ := deferredRestartApp(t, st)
	bad := "build failed: bad\x00out\xffput"

	planned, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-0000000000000000000c", CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := st.CancelAwaitingBuildDeploy(ctx, planned.ID, bad, DeployCanceler{}); err != nil || !won {
		t.Fatalf("cancel awaiting: won=%v err=%v", won, err)
	}
	if got := canceledByOf(t, st, row.ID, planned.ID); got.Status != DeployCanceled || got.CancelReason != "build failed: badoutput" {
		t.Fatalf("canceled awaiting = %q reason %q, want the NUL and invalid byte dropped", got.Status, got.CancelReason)
	}

	waiting, _, err := st.CreateDeferredDeploy(ctx, Deploy{AppID: row.ID, Trigger: TriggerRestart}, DeferredRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if won, err := st.CancelDeferredDeploy(ctx, waiting.ID, bad, DeployCanceler{}); err != nil || !won {
		t.Fatalf("cancel deferred: won=%v err=%v", won, err)
	}
	if got := canceledByOf(t, st, row.ID, waiting.ID); got.Status != DeployCanceled || got.CancelReason != "build failed: badoutput" {
		t.Fatalf("canceled deferred = %q reason %q, want the NUL and invalid byte dropped", got.Status, got.CancelReason)
	}
}

// The build fan-out close writes failure_reason and cancel_reason in one
// UPDATE; both take the same bounding, so a carrier build's failed or
// canceled close lands however its caller's text quoted its output.
func TestPGCloseBuildAwaitingDeploysReasonsAreStorable(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, _ := deferredRestartApp(t, st)

	failed, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-0000000000000000000d", CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	n, err := st.CloseBuildAwaitingDeploys(ctx, "bld-0000000000000000000d", DeployBuildFailed, "bad\x00failure\xff", "")
	if err != nil || n != 1 {
		t.Fatalf("close failed build: n=%v err=%v", n, err)
	}
	if got := canceledByOf(t, st, row.ID, failed.ID); got.Status != DeployBuildFailed || got.FailureReason != "badfailure" {
		t.Fatalf("closed failed = %q failure %q, want the NUL and invalid byte dropped", got.Status, got.FailureReason)
	}

	canceled, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-0000000000000000000e", CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	n, err = st.CloseBuildAwaitingDeploys(ctx, "bld-0000000000000000000e", DeployCanceled, "", "bad\x00cancel\xff")
	if err != nil || n != 1 {
		t.Fatalf("close canceled build: n=%v err=%v", n, err)
	}
	if got := canceledByOf(t, st, row.ID, canceled.ID); got.Status != DeployCanceled || got.CancelReason != "badcancel" {
		t.Fatalf("closed canceled = %q reason %q, want the NUL and invalid byte dropped", got.Status, got.CancelReason)
	}
}
